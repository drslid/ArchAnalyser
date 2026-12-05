// Package analyze turns the raw collected graph into an architecture: it resolves references
// (DNS names, IPs, IAM resource patterns, keys, secrets), computes network reachability from
// security groups, guesses programs and environments, builds end-to-end flows and runs checks.
package analyze

import (
	"strings"

	"archanalyser/internal/collect"
	"archanalyser/internal/graph"
)

// Resolve rewrites placeholder references into links between real resources and returns
// the cleaned nodes and edges. Referenced resources that were not collected become stubs.
func Resolve(nodes []*graph.Node, edges []graph.Edge) ([]*graph.Node, []graph.Edge) {
	byID := map[string]*graph.Node{}
	for _, n := range nodes {
		byID[n.ID] = n
	}

	// Load balancers answer on their DNS name.
	for _, n := range nodes {
		if dns, _ := n.Props["dns"].(string); dns != "" && strings.HasSuffix(n.Type, "load-balancer") {
			h := collect.HostID(dns)
			if _, ok := byID[h]; !ok {
				byID[h] = &graph.Node{ID: h, Type: "net:host", Name: dns}
			}
			edges = append(edges, graph.Edge{From: h, To: n.ID, Kind: graph.Alias})
		}
	}

	// IP targets -> ECS task or network interface owning the IP.
	ipOwner := map[string]string{}
	for _, n := range nodes {
		switch n.Type {
		case "ecs:task":
			for _, ip := range strSlice(n.Props["ips"]) {
				ipOwner[n.Region+":"+ip] = n.ID
			}
		case "ec2:network-interface":
			for _, ip := range strSlice(n.Props["privateIps"]) {
				if _, taken := ipOwner[n.Region+":"+ip]; !taken {
					ipOwner[n.Region+":"+ip] = n.ID
				}
			}
		}
	}

	// KMS keys can be referenced by ARN, key id or alias.
	keyRef := map[string]string{}
	for _, n := range nodes {
		if n.Type != "kms:key" {
			continue
		}
		if id, _ := n.Props["keyId"].(string); id != "" {
			keyRef[id] = n.ID
		}
		for _, a := range strSlice(n.Props["aliases"]) {
			keyRef[a] = n.ID
			keyRef["arn:aws:kms:"+n.Region+":"+n.Account+":"+a] = n.ID
		}
	}

	var secrets []*graph.Node
	for _, n := range nodes {
		if n.Type == "secretsmanager:secret" {
			secrets = append(secrets, n)
		}
	}

	resolveTarget := func(e graph.Edge) []string {
		to := e.To
		switch {
		case strings.HasPrefix(to, "ip:"):
			rest := strings.TrimPrefix(to, "ip:")
			if owner, ok := ipOwner[rest]; ok {
				return []string{owner}
			}
			return []string{to}
		case e.Kind == graph.EncryptBy:
			if k, ok := keyRef[to]; ok {
				return []string{k}
			}
			if k, ok := keyRef[lastAfter(to, "/")]; ok && !strings.Contains(to, ":alias/") {
				return []string{k}
			}
			return []string{to}
		case e.Kind == graph.SecretRef && strings.Contains(to, ":secretsmanager:"):
			if _, ok := byID[to]; ok {
				return []string{to}
			}
			for _, s := range secrets {
				if strings.HasPrefix(s.ID, to+"-") || s.ID == to {
					return []string{s.ID}
				}
			}
			return []string{to}
		case strings.HasPrefix(to, "pattern:"):
			return matchPattern(strings.TrimPrefix(to, "pattern:"), nodes)
		}
		return []string{to}
	}

	var out []graph.Edge
	seen := map[string]bool{}
	for _, e := range edges {
		for _, to := range resolveTarget(e) {
			e2 := e
			e2.To = to
			key := e2.From + "\x00" + e2.To + "\x00" + e2.Kind + "\x00" + e2.Label
			if seen[key] || e2.From == e2.To {
				continue
			}
			seen[key] = true
			out = append(out, e2)
		}
	}

	// Stubs for everything referenced but not collected (other account, missing permission…).
	for _, e := range out {
		for _, id := range []string{e.From, e.To} {
			if _, ok := byID[id]; ok {
				continue
			}
			byID[id] = stub(id)
		}
	}
	// Drop IP placeholders that were resolved and no longer referenced.
	used := map[string]bool{}
	for _, e := range out {
		used[e.From], used[e.To] = true, true
	}
	res := make([]*graph.Node, 0, len(byID))
	for id, n := range byID {
		if strings.HasPrefix(id, "ip:") && !used[id] {
			continue
		}
		res = append(res, n)
	}
	return res, out
}

func stub(id string) *graph.Node {
	n := &graph.Node{ID: id, Type: "unknown", Name: id, Props: map[string]any{"stub": true}}
	switch {
	case strings.HasPrefix(id, "pattern:"):
		n.Type, n.Name = "aws:external", strings.TrimPrefix(id, "pattern:")
	case strings.HasPrefix(id, "service:"):
		n.Type, n.Name = "aws:service-principal", strings.TrimPrefix(id, "service:")
	case strings.HasPrefix(id, "arn:"):
		parts := strings.SplitN(id, ":", 6)
		if len(parts) == 6 {
			n.Region, n.Account = parts[3], parts[4]
			n.Type, n.Name = StubType(id)
		}
	}
	return n
}

// StubType derives a canonical node type and a name from the ARN of a resource that was not collected
// (other account, missing permission, service-level target…).
func StubType(arn string) (typ, name string) {
	parts := strings.SplitN(arn, ":", 6)
	if len(parts) != 6 {
		return "unknown", arn
	}
	svc, res := parts[2], parts[5]
	seg := firstSegment(res)
	name = lastAfter(res, "/")
	switch {
	case strings.HasPrefix(res, "log-group:"):
		return "logs:log-group", strings.TrimSuffix(strings.TrimPrefix(res, "log-group:"), ":*")
	case svc == "sns":
		return "sns:topic", res
	case svc == "sqs":
		return "sqs:queue", res
	case svc == "s3":
		return "s3:bucket", seg
	case svc == "execute-api" || svc == "apigateway":
		return "apigateway:rest-api", seg
	case svc == "rds" && seg == "db":
		return "rds:instance", lastAfter(res, ":")
	case svc == "rds" && seg == "cluster":
		return "rds:cluster", lastAfter(res, ":")
	case svc == "elasticloadbalancing" && seg == "targetgroup":
		return "elbv2:target-group", strings.Split(strings.TrimPrefix(res, "targetgroup/"), "/")[0]
	case svc == "elasticloadbalancing" && seg == "loadbalancer":
		return "elbv2:load-balancer", strings.Split(strings.TrimPrefix(strings.TrimPrefix(strings.TrimPrefix(res, "loadbalancer/"), "app/"), "net/"), "/")[0]
	case svc == "lambda" && seg == "function":
		return "lambda:function", strings.Split(strings.TrimPrefix(res, "function:"), ":")[0]
	case seg == "" || seg == res && !strings.ContainsAny(res, "/:"):
		// service-level target (EventBridge to Inspector, GuardDuty…)
		if res == "" {
			return "aws:service", svc
		}
		return svc + ":" + "resource", res
	}
	if len(res) > len(seg)+1 {
		name = res[len(seg)+1:]
	}
	return svc + ":" + seg, name
}

func firstSegment(res string) string {
	if i := strings.IndexAny(res, "/:"); i >= 0 {
		return res[:i]
	}
	return res
}

// matchPattern resolves an IAM resource pattern to collected resources.
func matchPattern(pat string, nodes []*graph.Node) []string {
	p := pat
	// Object-level and stream-level ARNs point at their container.
	if strings.HasPrefix(p, "arn:aws:s3:::") {
		if i := strings.Index(p[len("arn:aws:s3:::"):], "/"); i >= 0 {
			p = p[:len("arn:aws:s3:::")+i]
		}
	}
	p = strings.TrimSuffix(p, ":log-stream:*")
	if strings.Contains(p, ":log-group:") && !strings.HasSuffix(p, ":log-group:*") {
		p = strings.TrimSuffix(p, ":*")
	}
	var out []string
	for _, n := range nodes {
		if !strings.HasPrefix(n.ID, "arn:") {
			continue
		}
		if wildcard(p, n.ID) {
			out = append(out, n.ID)
		}
	}
	// No match, or a type-wide grant (all log groups, all tables…): keep the pattern itself.
	if len(out) == 0 || len(out) > 10 {
		return []string{"pattern:" + pat}
	}
	return out
}

func wildcard(pat, s string) bool {
	if !strings.ContainsAny(pat, "*?") {
		return pat == s
	}
	if pat == "" {
		return s == ""
	}
	switch pat[0] {
	case '*':
		for i := 0; i <= len(s); i++ {
			if wildcard(pat[1:], s[i:]) {
				return true
			}
		}
		return false
	case '?':
		return s != "" && wildcard(pat[1:], s[1:])
	default:
		return s != "" && pat[0] == s[0] && wildcard(pat[1:], s[1:])
	}
}

func strSlice(v any) []string {
	switch x := v.(type) {
	case []string:
		return x
	case []any:
		var out []string
		for _, e := range x {
			if s, ok := e.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

func lastAfter(s, sep string) string {
	if i := strings.LastIndex(s, sep); i >= 0 {
		return s[i+len(sep):]
	}
	return s
}

// Reachability adds "reaches" edges between resources whose security groups allow each other,
// and from the Internet to resources exposed by an open rule. This is the network flow matrix.
func Reachability(nodes []*graph.Node, edges []graph.Edge) []graph.Edge {
	members := map[string][]string{} // SG -> resources using it
	kind := map[string]string{}
	for _, n := range nodes {
		kind[n.ID] = n.Type
	}
	for _, e := range edges {
		if e.Kind == graph.HasSG && !strings.HasPrefix(kind[e.From], "ec2:network-interface") {
			members[e.To] = append(members[e.To], e.From)
		}
	}
	var out []graph.Edge
	seen := map[string]bool{}
	add := func(from, to, label string) {
		key := from + "\x00" + to + "\x00" + label
		if from == to || seen[key] {
			return
		}
		seen[key] = true
		out = append(out, graph.Edge{From: from, To: to, Kind: graph.ReachesSG, Label: label})
	}
	for _, e := range edges {
		if e.Kind != graph.Allows {
			continue
		}
		targets := members[e.To]
		switch {
		case e.From == collect.InternetID:
			for _, t := range targets {
				add(collect.InternetID, t, e.Label)
			}
		case kind[e.From] == "ec2:security-group":
			for _, s := range members[e.From] {
				for _, t := range targets {
					add(s, t, e.Label)
				}
			}
		case kind[e.From] == "ec2:prefix-list" || kind[e.From] == "net:cidr":
			for _, t := range targets {
				add(e.From, t, e.Label)
			}
		}
	}
	return out
}
