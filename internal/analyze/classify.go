package analyze

import (
	"regexp"
	"sort"
	"strings"

	"archanalyser/internal/graph"
)

// Words that describe a technical role rather than an application.
var stopWords = map[string]bool{
	"api": true, "apis": true, "front": true, "frontend": true, "back": true, "backend": true, "web": true, "www": true, "app": true,
	"svc": true, "service": true, "services": true, "alb": true, "nlb": true, "elb": true, "lb": true, "tg": true, "sg": true,
	"cluster": true, "task": true, "td": true, "role": true, "policy": true, "lambda": true, "function": true, "fn": true,
	"bucket": true, "queue": true, "topic": true, "db": true, "rds": true, "postgres": true, "postgresql": true, "mysql": true,
	"aurora": true, "redis": true, "cache": true, "vpc": true, "subnet": true, "private": true, "public": true, "worker": true,
	"cron": true, "job": true, "ecs": true, "ec2": true, "logs": true, "log": true, "group": true, "ecr": true, "repo": true,
	"default": true, "aws": true, "amazonaws": true, "com": true, "net": true, "org": true, "fr": true, "io": true, "eu": true,
	"central": true, "west": true, "east": true, "north": true, "south": true, "us": true, "execution": true, "exec": true,
	"secret": true, "secrets": true, "key": true, "kms": true, "alias": true, "stack": true, "loadb": true, "listener": true,
	"rule": true, "target": true, "instance": true, "assets": true, "static": true, "cdn": true, "dns": true, "go": true,
	"sqs": true, "sns": true, "dlq": true, "s3": true, "cloudfront": true, "waf": true, "acl": true, "sa": true, "tf": true,
	"cdk": true, "cfn": true, "managed": true, "custom": true, "ssm": true, "parameter": true, "params": true, "config": true,
}

var splitRe = regexp.MustCompile(`[^a-zA-Z0-9]+`)
var digitsRe = regexp.MustCompile(`^[0-9]+$`)
var trailingDigits = regexp.MustCompile(`[0-9]+$`)

// Generated identifiers (stack suffixes, hashes) mix letters and digits.
var randomRe = regexp.MustCompile(`^(?:[a-z]*[0-9][a-z0-9]*[a-z][a-z0-9]*|[a-z]+[0-9]+[a-z0-9]*)$`)

// anchors are the resource types that define applications.
var anchors = map[string]bool{
	"ecs:service": true, "lambda:function": true, "apigateway:rest-api": true, "apigateway:http-api": true,
	"elbv2:target-group": true, "cloudfront:distribution": true, "rds:instance": true, "rds:cluster": true,
	"dynamodb:table": true, "s3:bucket": true, "sqs:queue": true, "sns:topic": true, "ec2:instance": true,
	"eks:cluster": true, "ecr:repository": true, "elbv2:load-balancer": true, "ecs:cluster": true,
}

func tokens(n *graph.Node) []string {
	name := n.Name
	if n.Type == "cloudfront:distribution" {
		if al := strSlice(n.Props["aliases"]); len(al) > 0 {
			name = al[0]
		}
	}
	var out []string
	for _, t := range splitRe.Split(name, -1) {
		if t = strings.ToLower(t); t != "" {
			out = append(out, t)
		}
	}
	return out
}

// EnvWord returns the environment a name token stands for with the built-in vocabulary.
func EnvWord(word string) string { return defaultClassifier.EnvWord(word) }

func tagValue(tags map[string]string, keys []string) string {
	for _, k := range keys {
		for tk, tv := range tags {
			if strings.EqualFold(tk, k) && tv != "" {
				return tv
			}
		}
	}
	return ""
}

// Classify sets Program and Env on nodes with the built-in heuristics and returns the programs found.
func Classify(nodes []*graph.Node, edges []graph.Edge) []string {
	return NewClassifier(nil, "").Classify(nodes, edges)
}

// fewEnvs: under 10 % of the resources name an environment, so the account is likely dedicated
// to one environment.
func fewEnvs(nodes []*graph.Node) bool {
	total, with := 0, 0
	for _, n := range nodes {
		if strings.HasPrefix(n.Type, "net:") || n.Type == "aws:account" {
			continue
		}
		total++
		if n.Env != "" {
			with++
		}
	}
	return with*10 < total
}

// Classify sets Program and Env on nodes from rules, tags, names and links, and returns the programs found.
func (cl *Classifier) Classify(nodes []*graph.Node, edges []graph.Edge) []string {
	envOf := cl.EnvWord
	envTags := cl.envTagKeys(nodes)
	// Tokens shared by a large part of the anchors (e.g. a platform prefix) are not programs.
	freq := map[string]int{}
	tagFreq := map[string]int{}
	nAnchors := 0
	for _, n := range nodes {
		if !anchors[n.Type] {
			continue
		}
		nAnchors++
		seen := map[string]bool{}
		for _, t := range tokens(n) {
			if !seen[t] {
				freq[t]++
				seen[t] = true
			}
		}
		if v := strings.ToLower(tagValue(n.Tags, cl.programTags)); v != "" {
			tagFreq[v]++
		}
	}
	// Only a word on most resources is a platform name; shared prefixes are handled below.
	platform := map[string]bool{}
	for t, f := range freq {
		if nAnchors >= 20 && f*2 >= nAnchors {
			platform[t] = true
		}
	}
	for v, f := range tagFreq {
		if nAnchors >= 20 && f*2 >= nAnchors {
			platform[v] = true
		}
	}
	// The organisation's domain name (e.g. "example" in app.int.example.com) is not a program.
	orgs := map[string]int{}
	for _, n := range nodes {
		if n.Type != "net:host" || generatedName(n.Name) {
			continue
		}
		if labels := strings.Split(n.Name, "."); len(labels) >= 3 {
			orgs[labels[len(labels)-2]]++
		}
	}
	for o, c := range orgs {
		if c >= 3 {
			platform[o] = true
		}
	}
	cl.Platform = sortedKeys(platform)
	for w := range cl.ignore {
		platform[w] = true
	}

	type cand struct {
		n   *graph.Node
		run []string
	}
	var cands []cand
	for _, n := range nodes {
		if strings.HasPrefix(n.Type, "net:") || n.Type == "unknown" || n.Type == "aws:external" {
			continue
		}
		if e := tagValue(n.Tags, envTags); e != "" && !cl.noEnvs {
			if norm := envOf(e); norm != "" {
				n.Env = norm
			} else {
				n.Env = strings.ToUpper(e)
			}
		}
		toks := tokens(n)
		if n.Env == "" && !cl.noEnvs {
			for _, t := range toks {
				if e := envOf(t); e != "" {
					n.Env = e
					break
				}
			}
		}
		source := toks
		if v := strings.ToLower(tagValue(n.Tags, cl.programTags)); v != "" && !platform[v] {
			source = nil // the tag wins over the name, through the same normalisation
			for _, t := range splitRe.Split(v, -1) {
				if t != "" {
					source = append(source, t)
				}
			}
		}
		// Longest run of meaningful consecutive words.
		var best, cur []string
		for _, t := range source {
			keep := len(t) > 2 && !digitsRe.MatchString(t) && !randomRe.MatchString(t) && !stopWords[t] && envOf(t) == "" && !platform[t]
			if keep && freq[t] < 2 && anchors[n.Type] && len(cur) == 0 {
				keep = false // a word seen on a single resource is rarely an application name
			}
			if keep {
				cur = append(cur, t)
				if len(cur) > len(best) {
					best = append([]string(nil), cur...)
				}
			} else {
				cur = nil
			}
		}
		if len(best) > 0 && len(best) <= 4 {
			cands = append(cands, cand{n, best})
		}
	}
	// A prefix followed by many different names is a family prefix ("acme" in acme-core,
	// acme-billing, acme-studio…): drop it so each application keeps its own name.
	for pass := 0; pass < 3; pass++ {
		follow := map[string]map[string]bool{}
		for _, c := range cands {
			for k := 1; k < len(c.run); k++ {
				p := strings.Join(c.run[:k], "-")
				if follow[p] == nil {
					follow[p] = map[string]bool{}
				}
				follow[p][c.run[k]] = true
			}
		}
		changed := false
		for i, c := range cands {
			for k := len(c.run) - 1; k >= 1; k-- {
				if len(follow[strings.Join(c.run[:k], "-")]) >= 3 {
					cands[i].run = c.run[k:]
					changed = true
					break
				}
			}
		}
		if !changed {
			break
		}
	}
	// Applications are named by what serves traffic or runs code; every other resource joins
	// one of those names when its own name contains it (bucket "acme-docs-data" -> "docs").
	apps := map[string]bool{}
	for _, c := range cands {
		if primary[c.n.Type] {
			apps[strings.Join(c.run, "-")] = true
		}
	}
	secondary := map[string]int{}
	for _, c := range cands {
		if !primary[c.n.Type] && anchors[c.n.Type] {
			secondary[strings.Join(c.run, "-")]++
		}
	}
	for _, c := range cands {
		name := strings.Join(c.run, "-")
		switch {
		case primary[c.n.Type]:
			c.n.Program = name
		default:
			if m := longestApp(c.run, apps); m != "" {
				c.n.Program = m
			} else if anchors[c.n.Type] && secondary[name] >= 2 {
				c.n.Program = name
			}
		}
	}

	// renames and merges chosen by the user, then explicit rules, before the neighbours inherit
	cl.hits = make([]int, len(cl.rules))
	for _, n := range nodes {
		if to, ok := cl.renames[strings.ToLower(n.Program)]; ok && n.Program != "" {
			n.Program = to
		}
		if strings.HasPrefix(n.Type, "net:") {
			continue
		}
		cl.applyRules(n)
	}

	propagate(nodes, edges)

	env := cl.accountEnv
	cl.GuessedEnv, cl.GuessedFrom = "", ""
	if env == "" && fewEnvs(nodes) {
		if e, from := cl.EnvIn(append(append([]string(nil), cl.aliases...), cl.AccountNames...)...); e != "" {
			env, cl.GuessedEnv, cl.GuessedFrom = e, e, from
		}
	}
	if env != "" {
		for _, n := range nodes {
			if n.Env == "" && !strings.HasPrefix(n.Type, "net:") && n.Type != "aws:account" {
				n.Env = env
			}
		}
	}

	set := map[string]bool{}
	for _, n := range nodes {
		if n.Program != "" && anchors[n.Type] {
			set[n.Program] = true
		}
	}
	var progs []string
	for p := range set {
		progs = append(progs, p)
	}
	sort.Strings(progs)
	return progs
}

// Types whose names define applications.
var primary = map[string]bool{
	"ecs:service": true, "lambda:function": true, "apigateway:rest-api": true, "apigateway:http-api": true,
	"cloudfront:distribution": true, "elbv2:target-group": true, "ec2:instance": true, "eks:cluster": true, "autoscaling:group": true,
}

// longestApp returns the longest contiguous part of run that is a known application name.
func longestApp(run []string, apps map[string]bool) string {
	for size := len(run); size >= 1; size-- {
		for i := 0; i+size <= len(run); i++ {
			if s := strings.Join(run[i:i+size], "-"); apps[s] {
				return s
			}
		}
	}
	return ""
}

// Edges along which a resource belongs to the same application as its neighbour.
var strong = map[string]bool{
	graph.Runs: true, graph.Targets: true, graph.Assumes: true, graph.LogsTo: true, graph.UsesImage: true,
	graph.SecretRef: true, graph.Contains: true, graph.HasSG: true, graph.Monitors: true, graph.Triggers: true,
	graph.RoutesTo: true,
}

// propagate gives unclassified resources the program/env of their only classified neighbours.
func propagate(nodes []*graph.Node, edges []graph.Edge) {
	byID := map[string]*graph.Node{}
	for _, n := range nodes {
		byID[n.ID] = n
	}
	neigh := map[string][]string{}
	for _, e := range edges {
		if !strong[e.Kind] {
			continue
		}
		neigh[e.From] = append(neigh[e.From], e.To)
		neigh[e.To] = append(neigh[e.To], e.From)
	}
	skip := func(n *graph.Node) bool {
		// Shared infrastructure keeps no single program.
		switch n.Type {
		case "ec2:vpc", "ec2:subnet", "ec2:route-table", "elbv2:load-balancer", "elbv2:listener", "kms:key", "net:host", "net:internet", "net:cidr", "unknown":
			return true
		}
		return false
	}
	for round := 0; round < 4; round++ {
		changed := false
		for _, n := range nodes {
			if skip(n) {
				continue
			}
			progs, envs := map[string]bool{}, map[string]bool{}
			for _, m := range neigh[n.ID] {
				if nb := byID[m]; nb != nil {
					if nb.Program != "" {
						progs[nb.Program] = true
					}
					if nb.Env != "" {
						envs[nb.Env] = true
					}
				}
			}
			if n.Program == "" && len(progs) == 1 {
				for p := range progs {
					n.Program = p
				}
				changed = true
			}
			if n.Env == "" && len(envs) == 1 {
				for e := range envs {
					n.Env = e
				}
				changed = true
			}
		}
		if !changed {
			break
		}
	}
	// Shared resources list every program they serve.
	for _, n := range nodes {
		if n.Program != "" || strings.HasPrefix(n.Type, "net:") {
			continue
		}
		progs := map[string]bool{}
		for _, m := range neigh[n.ID] {
			if nb := byID[m]; nb != nil && nb.Program != "" {
				progs[nb.Program] = true
			}
		}
		if len(progs) > 1 {
			var list []string
			for p := range progs {
				list = append(list, p)
			}
			sort.Strings(list)
			if n.Props == nil {
				n.Props = map[string]any{}
			}
			n.Props["sharedBy"] = list
		}
	}
}
