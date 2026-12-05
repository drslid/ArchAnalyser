package analyze

import (
	"sort"
	"strings"

	"archanalyser/internal/graph"
)

// Recommendations are the improvements suggested for a scan: tags to add for ownership and
// maintenance, naming inconsistencies, and the findings grouped by check.
type Recommendations struct {
	TagsRead     bool            `json:"tagsRead"` // the tags of every service were read (tagging API)
	ProgramKey   string          `json:"programKey"`
	EnvKey       string          `json:"envKey"` // "" without environments
	Total        int             `json:"total"`  // resources evaluated
	Unknown      int             `json:"unknown"`
	WithProgram  int             `json:"withProgram"`
	WithEnv      int             `json:"withEnv"`
	Unclassified int             `json:"unclassified"` // missing a program tag, but no program to suggest
	Coverage     []TypeCoverage  `json:"coverage"`
	Suggestions  []TagSuggestion `json:"suggestions"`
	Naming       []NamingIssue   `json:"naming"`
	Findings     []FindingGroup  `json:"findings"`
}

// TypeCoverage counts the resources of one type that carry the program and environment tags.
type TypeCoverage struct {
	Type    string `json:"type"`
	Total   int    `json:"total"`
	Known   int    `json:"known"` // tags read
	Program int    `json:"program"`
	Env     int    `json:"env"`
}

// TagSuggestion is a resource and the tags to add to it.
type TagSuggestion struct {
	ID     string            `json:"id"`
	Type   string            `json:"type"`
	Name   string            `json:"name"`
	Region string            `json:"region"` // region of the tagging call
	Tags   map[string]string `json:"tags"`
}

// NamingIssue is an inconsistency in names: one environment written several ways, one tag key
// written with different cases, or a resource whose environment tag contradicts its name.
type NamingIssue struct {
	Kind     string         `json:"kind"` // spelling | tag-key | conflict
	Env      string         `json:"env,omitempty"`
	Key      string         `json:"key,omitempty"` // tag-key: the most used spelling
	Words    map[string]int `json:"words,omitempty"`
	ID       string         `json:"id,omitempty"`
	Name     string         `json:"name,omitempty"`
	TagEnv   string         `json:"tagEnv,omitempty"`
	NameEnv  string         `json:"nameEnv,omitempty"`
	Examples []string       `json:"examples,omitempty"`
}

// FindingGroup gathers the findings of one check.
type FindingGroup struct {
	Check     string    `json:"check"`
	Severity  string    `json:"severity"`
	Count     int       `json:"count"`
	Resources []NodeRef `json:"resources"`
}

// NodeRef names a resource (with the finding detail in a finding group).
type NodeRef struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Detail string `json:"detail,omitempty"`
}

// ownTags are the types whose collectors read the tags themselves.
var ownTags = map[string]bool{
	"ecs:service": true, "ecs:cluster": true, "s3:bucket": true, "rds:instance": true, "rds:cluster": true,
	"apigateway:rest-api": true, "apigateway:http-api": true, "eks:cluster": true, "ec2:instance": true,
	"elbv2:load-balancer": true, "elbv2:target-group": true,
}

// TagsKnown tells whether the tags of a resource were read (a resource without tags has none).
func TagsKnown(n *graph.Node, tagRegions map[string]bool) bool {
	if ownTags[n.Type] {
		return true
	}
	if n.Region == "" {
		return tagRegions["global"]
	}
	return tagRegions[n.Region]
}

// TagRegion returns the region where a resource is tagged (us-east-1 for global services).
func TagRegion(n *graph.Node) string {
	if parts := strings.SplitN(n.ID, ":", 6); len(parts) == 6 && parts[3] != "" {
		return parts[3]
	}
	if n.Region != "" {
		return n.Region
	}
	return "us-east-1"
}

func hasKey(tags map[string]string, keys []string) bool {
	return tagValue(tags, keys) != ""
}

// usedKey returns the spelling of the most used tag key among keys (case-insensitive), or "".
func usedKey(nodes []*graph.Node, keys []string) string {
	counts := map[string]int{}
	for _, n := range nodes {
		for k, v := range n.Tags {
			if v == "" {
				continue
			}
			for _, want := range keys {
				if strings.EqualFold(k, want) {
					counts[k]++
				}
			}
		}
	}
	best := ""
	for k, c := range counts {
		if best == "" || c > counts[best] || c == counts[best] && k < best {
			best = k
		}
	}
	return best
}

// tagKeyIssues lists the tag keys written with different cases ("project" and "Project"): AWS
// treats them as different keys in cost allocation, tag policies and tag-based permissions.
func tagKeyIssues(s *graph.Scan, scope map[string]bool) []NamingIssue {
	spellings := map[string]map[string][]string{} // lower-case key -> spelling -> resource names
	for _, n := range s.Nodes {
		if len(n.Tags) == 0 || scope != nil && !scope[n.ID] {
			continue
		}
		if stub, _ := n.Props["stub"].(bool); stub {
			continue
		}
		for k := range n.Tags {
			lk := strings.ToLower(k)
			if spellings[lk] == nil {
				spellings[lk] = map[string][]string{}
			}
			spellings[lk][k] = append(spellings[lk][k], n.Name)
		}
	}
	issues := []NamingIssue{}
	total := map[string]int{}
	for lk, by := range spellings {
		if len(by) < 2 {
			continue
		}
		words := make([]string, 0, len(by))
		for w := range by {
			words = append(words, w)
		}
		sort.Slice(words, func(i, j int) bool {
			return len(by[words[i]]) > len(by[words[j]]) || len(by[words[i]]) == len(by[words[j]]) && words[i] < words[j]
		})
		issue := NamingIssue{Kind: "tag-key", Key: words[0], Words: map[string]int{}}
		for _, w := range words {
			issue.Words[w] = len(by[w])
			total[lk] += len(by[w])
		}
		for _, w := range words[1:] {
			for _, nm := range by[w] {
				if len(issue.Examples) < 4 {
					issue.Examples = append(issue.Examples, nm)
				}
			}
		}
		issues = append(issues, issue)
	}
	sort.Slice(issues, func(i, j int) bool {
		a, b := strings.ToLower(issues[i].Key), strings.ToLower(issues[j].Key)
		return total[a] > total[b] || total[a] == total[b] && a < b
	})
	return issues
}

// Recommend suggests improvements for a scan classified with cl, within scope (nil: everything).
func (cl *Classifier) Recommend(s *graph.Scan, scope map[string]bool) *Recommendations {
	r := &Recommendations{Coverage: []TypeCoverage{}, Suggestions: []TagSuggestion{}, Naming: []NamingIssue{}, Findings: []FindingGroup{}}
	tagRegions := map[string]bool{}
	for _, reg := range s.TagRegions {
		tagRegions[reg] = true
	}
	r.TagsRead = len(tagRegions) > 0
	envTags := cl.envTagKeys(s.Nodes)

	// tag keys: those of the conventions, else the spelling the account already uses, else the usual ones
	r.ProgramKey = usedKey(s.Nodes, cl.programTags)
	if r.ProgramKey == "" {
		r.ProgramKey = "Application"
		if cl.customProgramTags {
			r.ProgramKey = cl.programTags[0]
		}
	}
	if !cl.noEnvs || cl.accountEnv != "" {
		r.EnvKey = usedKey(s.Nodes, envTags)
		if r.EnvKey == "" {
			r.EnvKey = "Environment"
			if cl.customEnvTags {
				r.EnvKey = cl.envTags[0]
			}
		}
	}
	// environment values: the spelling already used in tags ("int" rather than "INT"), else the
	// case most environment tags use
	spelling := map[string]map[string]int{}
	lower, upper := 0, 0
	for _, n := range s.Nodes {
		if v := tagValue(n.Tags, envTags); v != "" {
			if e := cl.EnvWord(v); e != "" {
				if spelling[e] == nil {
					spelling[e] = map[string]int{}
				}
				spelling[e][v]++
				switch v {
				case strings.ToLower(v):
					lower++
				case strings.ToUpper(v):
					upper++
				}
			}
		}
	}
	envValue := func(env string) string {
		best, n := env, 0
		for v, c := range spelling[env] {
			if c > n || c == n && v < best {
				best, n = v, c
			}
		}
		if n == 0 && lower > upper {
			best = strings.ToLower(env)
		}
		return best
	}

	cov := map[string]*TypeCoverage{}
	words := map[string]map[string][]string{} // env -> spelling in names -> resource names
	for _, n := range s.Nodes {
		if !anchors[n.Type] || !strings.HasPrefix(n.ID, "arn:") || scope != nil && !scope[n.ID] {
			continue
		}
		if stub, _ := n.Props["stub"].(bool); stub {
			continue // referenced but not collected (other account, missing permission)
		}
		r.Total++
		c := cov[n.Type]
		if c == nil {
			c = &TypeCoverage{Type: n.Type}
			cov[n.Type] = c
		}
		c.Total++
		// spellings of environments in names, and conflicts with the environment tag
		nameEnv, nameWord := "", ""
		if !cl.noEnvs {
			for _, t := range tokens(n) {
				if e := cl.EnvWord(t); e != "" {
					// numbered instances (staging1, staging2) are not other spellings
					nameEnv, nameWord = e, strings.TrimRight(strings.ToLower(t), "0123456789")
					if nameWord == "" {
						nameWord = strings.ToLower(t)
					}
					break
				}
			}
		}
		if nameEnv != "" {
			if words[nameEnv] == nil {
				words[nameEnv] = map[string][]string{}
			}
			words[nameEnv][nameWord] = append(words[nameEnv][nameWord], n.Name)
		}
		if v := tagValue(n.Tags, envTags); v != "" && nameEnv != "" && !cl.noEnvs {
			if te := cl.EnvWord(v); te != "" && te != nameEnv && len(r.Naming) < 200 {
				r.Naming = append(r.Naming, NamingIssue{Kind: "conflict", ID: n.ID, Name: n.Name, TagEnv: te, NameEnv: nameEnv})
			}
		}

		if !TagsKnown(n, tagRegions) {
			r.Unknown++
			continue
		}
		c.Known++
		hasProg, hasEnv := hasKey(n.Tags, cl.programTags), hasKey(n.Tags, envTags)
		if hasProg {
			r.WithProgram++
			c.Program++
		}
		if hasEnv {
			r.WithEnv++
			c.Env++
		}
		add := map[string]string{}
		if !hasProg {
			if n.Program != "" {
				add[r.ProgramKey] = n.Program
			} else {
				r.Unclassified++
			}
		}
		if !hasEnv && r.EnvKey != "" && n.Env != "" {
			add[r.EnvKey] = envValue(n.Env)
		}
		if len(add) > 0 {
			r.Suggestions = append(r.Suggestions, TagSuggestion{ID: n.ID, Type: n.Type, Name: n.Name, Region: TagRegion(n), Tags: add})
		}
	}
	sort.Slice(r.Suggestions, func(i, j int) bool {
		a, b := r.Suggestions[i], r.Suggestions[j]
		if a.Type != b.Type {
			return a.Type < b.Type
		}
		return a.Name < b.Name
	})
	for _, c := range cov {
		r.Coverage = append(r.Coverage, *c)
	}
	sort.Slice(r.Coverage, func(i, j int) bool {
		return r.Coverage[i].Total > r.Coverage[j].Total || r.Coverage[i].Total == r.Coverage[j].Total && r.Coverage[i].Type < r.Coverage[j].Type
	})

	// one environment written several ways
	envs := make([]string, 0, len(words))
	for e := range words {
		envs = append(envs, e)
	}
	sort.Strings(envs)
	spellings := []NamingIssue{}
	for _, e := range envs {
		if len(words[e]) < 2 {
			continue
		}
		issue := NamingIssue{Kind: "spelling", Env: e, Words: map[string]int{}}
		major := ""
		for w, names := range words[e] {
			issue.Words[w] = len(names)
			if major == "" || len(names) > len(words[e][major]) || len(names) == len(words[e][major]) && w < major {
				major = w
			}
		}
		for w, names := range words[e] {
			if w != major {
				for _, nm := range names {
					if len(issue.Examples) < 4 {
						issue.Examples = append(issue.Examples, nm)
					}
				}
			}
		}
		spellings = append(spellings, issue)
	}
	r.Naming = append(append(tagKeyIssues(s, scope), spellings...), r.Naming...)

	// findings by check, most severe first
	rank := map[string]int{"high": 0, "medium": 1, "low": 2, "info": 3}
	byID := map[string]*graph.Node{}
	for _, n := range s.Nodes {
		byID[n.ID] = n
	}
	groups := map[string]*FindingGroup{}
	for _, f := range s.Findings {
		if scope != nil && !scope[f.Resource] {
			continue
		}
		g := groups[f.Check]
		if g == nil {
			g = &FindingGroup{Check: f.Check, Severity: f.Severity, Resources: []NodeRef{}}
			groups[f.Check] = g
		}
		g.Count++
		if rank[f.Severity] < rank[g.Severity] {
			g.Severity = f.Severity
		}
		if len(g.Resources) < 6 {
			name := f.Resource
			if n := byID[f.Resource]; n != nil && n.Name != "" {
				name = n.Name
			}
			g.Resources = append(g.Resources, NodeRef{ID: f.Resource, Name: name, Detail: f.Detail})
		}
	}
	for _, g := range groups {
		r.Findings = append(r.Findings, *g)
	}
	sort.Slice(r.Findings, func(i, j int) bool {
		a, b := r.Findings[i], r.Findings[j]
		if rank[a.Severity] != rank[b.Severity] {
			return rank[a.Severity] < rank[b.Severity]
		}
		return a.Count > b.Count || a.Count == b.Count && a.Check < b.Check
	})
	return r
}
