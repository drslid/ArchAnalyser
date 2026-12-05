package analyze

import (
	"path"
	"sort"
	"strings"

	"archanalyser/internal/graph"
)

var computeTypes = map[string]bool{
	"ecs:service": true, "lambda:function": true, "ec2:instance": true, "autoscaling:group": true, "eks:cluster": true, "ecs:task": true,
}

var dataTypes = map[string]bool{
	"rds:instance": true, "rds:cluster": true, "dynamodb:table": true, "s3:bucket": true, "sqs:queue": true, "sns:topic": true,
	"elasticache:cluster": true, "efs:file-system": true, "secretsmanager:secret": true, "ssm:parameter": true, "kms:key": true,
}

// AWS-generated names are entry points only when nothing friendlier points to the resource.
func generatedName(h string) bool {
	for _, s := range []string{".cloudfront.net", ".elb.amazonaws.com", ".execute-api.", ".rds.amazonaws.com", ".amazonaws.com", ".on.aws"} {
		if strings.Contains(h, s) {
			return true
		}
	}
	return false
}

func hostRules(cond string) []string {
	var hosts []string
	for _, part := range strings.Split(cond, " & ") {
		if v, ok := strings.CutPrefix(part, "host-header "); ok {
			hosts = append(hosts, strings.Split(v, ",")...)
		}
	}
	return hosts
}

func hostMatches(patterns []string, host string) bool {
	for _, p := range patterns {
		if ok, _ := path.Match(strings.ToLower(p), host); ok || strings.EqualFold(p, host) {
			return true
		}
	}
	return false
}

// Flows builds the paths from each entry point (public name, CloudFront, internet-facing load
// balancer, API) down to the compute that serves it, plus what that compute reaches.
func Flows(nodes []*graph.Node, edges []graph.Edge) []graph.Flow {
	byID := map[string]*graph.Node{}
	for _, n := range nodes {
		byID[n.ID] = n
	}
	out := map[string][]graph.Edge{}
	in := map[string][]graph.Edge{}
	for _, e := range edges {
		out[e.From] = append(out[e.From], e)
		in[e.To] = append(in[e.To], e)
	}

	// Entry points.
	var entries []string
	aliased := map[string]bool{} // resources reachable from a friendly name
	for _, n := range nodes {
		if n.Type != "net:host" || generatedName(n.Name) {
			continue
		}
		hasIn := false
		for _, e := range in[n.ID] {
			if e.Kind == graph.Alias {
				hasIn = true
			}
		}
		for _, e := range out[n.ID] {
			if e.Kind == graph.Alias && !hasIn {
				entries = append(entries, n.ID)
				aliased[e.To] = true
				break
			}
		}
	}
	for _, n := range nodes {
		switch {
		case n.Type == "cloudfront:distribution" && !aliased[n.ID]:
			entries = append(entries, n.ID)
		case n.Type == "elbv2:load-balancer" && n.Props["scheme"] == "internet-facing" && !aliased[n.ID]:
			fromCF := false
			for _, e := range in[n.ID] {
				if e.Kind == graph.Alias {
					for _, e2 := range in[e.From] {
						if e2.Kind == graph.RoutesTo {
							fromCF = true
						}
					}
				}
			}
			if !fromCF {
				entries = append(entries, n.ID)
			}
		case (n.Type == "apigateway:rest-api" || n.Type == "apigateway:http-api") && !aliased[n.ID]:
			entries = append(entries, n.ID)
		}
	}
	sort.Strings(entries)

	var flows []graph.Flow
	for _, entry := range entries {
		host := ""
		if n := byID[entry]; n != nil && n.Type == "net:host" {
			host = n.Name
		}
		var walk func(id string, hops []graph.Hop, seen map[string]bool, depth int)
		walk = func(id string, hops []graph.Hop, seen map[string]bool, depth int) {
			n := byID[id]
			if n == nil || depth > 16 {
				return
			}
			if computeTypes[n.Type] || dataTypes[n.Type] || (n.Type == "net:host" && len(out[id]) == 0 && depth > 0) {
				f := graph.Flow{Entry: entry, Hops: hops}
				if computeTypes[n.Type] {
					f.Deps = dependencies(id, byID, out)
				}
				f.Program, f.Env = n.Program, n.Env
				flows = append(flows, f)
				return
			}
			next := nextHops(n, out[id], host, byID)
			if len(next) == 0 && depth > 0 {
				flows = append(flows, graph.Flow{Entry: entry, Hops: hops, Program: n.Program, Env: n.Env})
				return
			}
			for _, e := range next {
				if seen[e.To] {
					continue
				}
				seen[e.To] = true
				walk(e.To, append(append([]graph.Hop(nil), hops...), graph.Hop{Node: e.To, Via: e.Kind, Label: e.Label}), seen, depth+1)
				delete(seen, e.To)
			}
		}
		walk(entry, []graph.Hop{{Node: entry}}, map[string]bool{entry: true}, 0)
	}
	return flows
}

// nextHops chooses the routing edges to follow from a node, honouring host-based ALB rules.
func nextHops(n *graph.Node, edges []graph.Edge, host string, byID map[string]*graph.Node) []graph.Edge {
	var next []graph.Edge
	switch n.Type {
	case "elbv2:listener":
		var ruleEdges, defaults []graph.Edge
		matched := false
		for _, e := range edges {
			switch {
			case e.Kind == graph.Contains:
				r := byID[e.To]
				if r == nil {
					continue
				}
				hosts := hostRules(asString(r.Props["conditions"]))
				if len(hosts) == 0 || host == "" || hostMatches(hosts, host) {
					ruleEdges = append(ruleEdges, e)
					if len(hosts) > 0 && host != "" {
						matched = true
					}
				}
			case e.Kind == graph.RoutesTo:
				defaults = append(defaults, e)
			}
		}
		next = ruleEdges
		if !matched {
			next = append(next, defaults...)
		}
	case "elbv2:load-balancer", "elb:load-balancer":
		for _, e := range edges {
			if e.Kind == graph.Contains || e.Kind == graph.Targets {
				next = append(next, e)
			}
		}
	default:
		for _, e := range edges {
			switch e.Kind {
			case graph.Alias, graph.RoutesTo, graph.Targets:
				if e.Label == "dead-letter" {
					continue
				}
				next = append(next, e)
			}
		}
	}
	return next
}

// dependencies lists what a compute resource reaches: through security groups (network) and
// through the IAM role of its task definition or function.
func dependencies(id string, byID map[string]*graph.Node, out map[string][]graph.Edge) []graph.Hop {
	var deps []graph.Hop
	seen := map[string]bool{}
	add := func(to, via, label string) {
		n := byID[to]
		if n == nil || (n.Type == "aws:external" && strings.Contains(n.Name, "*")) {
			return // broad grants (e.g. every log group) are not dependencies
		}
		if (dataTypes[n.Type] || computeTypes[n.Type] || n.Type == "aws:external") && !seen[to+via] {
			seen[to+via] = true
			deps = append(deps, graph.Hop{Node: to, Via: via, Label: label})
		}
	}
	for _, e := range out[id] {
		// Functions never accept inbound connections: a shared security group is not a flow.
		if e.Kind == graph.ReachesSG && byID[e.To] != nil && byID[e.To].Type != "lambda:function" && byID[e.To].Type != "ecs:task" {
			add(e.To, e.Kind, e.Label)
		}
	}
	var roles []string
	for _, e := range out[id] {
		if e.Kind == graph.Assumes {
			roles = append(roles, e.To)
		}
		if e.Kind == graph.Runs { // ECS service -> task definition -> roles, secrets
			for _, e2 := range out[e.To] {
				switch e2.Kind {
				case graph.Assumes:
					if e2.Label == "task role" {
						roles = append(roles, e2.To)
					}
				case graph.SecretRef:
					add(e2.To, e2.Kind, e2.Label)
				}
			}
		}
	}
	for _, r := range roles {
		for _, e := range out[r] {
			if e.Kind == graph.CanAccess {
				add(e.To, e.Kind, e.Label)
			}
		}
	}
	sort.Slice(deps, func(i, j int) bool { return deps[i].Node < deps[j].Node })
	return deps
}

func asString(v any) string {
	s, _ := v.(string)
	return s
}
