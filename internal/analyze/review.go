package analyze

import (
	"sort"
	"strings"

	"archanalyser/internal/graph"
)

// Review summarises a classification for the user to check: what was found, what is missing,
// and suggestions (words that look like environments, groups of unclassified resources, tag keys).
type Review struct {
	Total         int            `json:"total"` // resources that define applications
	Classified    int            `json:"classified"`
	WithEnv       int            `json:"withEnv"`
	Programs      []ProgramStat  `json:"programs"`
	Envs          []EnvStat      `json:"envs"`
	EnvCandidates []EnvCandidate `json:"envCandidates"`
	Unclassified  []NameGroup    `json:"unclassified"`
	Tags          []TagStat      `json:"tags"`
	Platform      []string       `json:"platform"`
	// RuleHits counts, for each rule of the conventions, the resources it assigns (first match wins).
	RuleHits []int `json:"ruleHits"`
	// GuessedEnv was found in GuessedFrom (the account alias or the project name) and given to
	// the resources that name no environment, because almost none do.
	GuessedEnv  string `json:"guessedEnv,omitempty"`
	GuessedFrom string `json:"guessedFrom,omitempty"`
}

// ProgramStat is one program found.
type ProgramStat struct {
	Name      string         `json:"name"`
	Resources int            `json:"resources"`
	Tagged    int            `json:"tagged"` // resources carrying a program tag
	Envs      map[string]int `json:"envs"`
	Examples  []string       `json:"examples"`
}

// EnvStat is one environment found, with the spellings seen in names.
type EnvStat struct {
	Name      string         `json:"name"`
	Resources int            `json:"resources"`
	Tagged    int            `json:"tagged"`
	Words     map[string]int `json:"words"`
}

// EnvCandidate is an unknown word found where other names carry an environment ("hml" in
// app-hml-api next to app-prd-api).
type EnvCandidate struct {
	Word     string   `json:"word"`
	Count    int      `json:"count"`
	Like     string   `json:"like"`
	Examples []string `json:"examples"`
}

// NameGroup is a group of unclassified resources sharing a meaningful word.
type NameGroup struct {
	Word     string   `json:"word"`
	Count    int      `json:"count"`
	Examples []string `json:"examples"`
}

// TagStat is one tag key found on the resources that define applications.
type TagStat struct {
	Key     string   `json:"key"`
	Count   int      `json:"count"`
	Values  int      `json:"values"`
	Samples []string `json:"samples"`
	Role    string   `json:"role,omitempty"` // program | env: read as such by the conventions
	EnvLike bool     `json:"envLike"`        // most values are environment words
	Auto    bool     `json:"auto,omitempty"` // read as environments without being in the conventions
}

func addExample(list []string, name string) []string {
	if len(list) < 3 {
		list = append(list, name)
	}
	return list
}

// Review describes the classification of nodes (already classified with cl).
func (cl *Classifier) Review(nodes []*graph.Node) *Review {
	r := &Review{Programs: []ProgramStat{}, Envs: []EnvStat{}, EnvCandidates: []EnvCandidate{}, Unclassified: []NameGroup{}, Tags: []TagStat{}, Platform: cl.Platform, RuleHits: make([]int, len(cl.rules)),
		GuessedEnv: cl.GuessedEnv, GuessedFrom: cl.GuessedFrom}
	copy(r.RuleHits, cl.hits)
	if r.Platform == nil {
		r.Platform = []string{}
	}
	envTags := cl.envTagKeys(nodes)
	progs := map[string]*ProgramStat{}
	envs := map[string]*EnvStat{}
	groups := map[string]*NameGroup{}
	platform := map[string]bool{}
	for _, w := range cl.Platform {
		platform[w] = true
	}
	type tagAcc struct {
		count  int
		values map[string]int
	}
	tags := map[string]*tagAcc{}
	var list []*graph.Node
	for _, n := range nodes {
		if anchors[n.Type] {
			list = append(list, n)
		}
	}
	for _, n := range list {
		r.Total++
		hasProgTag := tagValue(n.Tags, cl.programTags) != ""
		hasEnvTag := tagValue(n.Tags, envTags) != ""
		if n.Program != "" {
			r.Classified++
			p := progs[n.Program]
			if p == nil {
				p = &ProgramStat{Name: n.Program, Envs: map[string]int{}, Examples: []string{}}
				progs[n.Program] = p
			}
			p.Resources++
			if hasProgTag {
				p.Tagged++
			}
			if n.Env != "" {
				p.Envs[n.Env]++
			}
			p.Examples = addExample(p.Examples, n.Name)
		}
		if n.Env != "" {
			r.WithEnv++
			e := envs[n.Env]
			if e == nil {
				e = &EnvStat{Name: n.Env, Words: map[string]int{}}
				envs[n.Env] = e
			}
			e.Resources++
			if hasEnvTag {
				e.Tagged++
			} else {
				for _, t := range tokens(n) {
					if cl.EnvWord(t) == n.Env {
						e.Words[t]++
						break
					}
				}
			}
		}
		if n.Program == "" {
			for _, t := range tokens(n) {
				if len(t) > 2 && !digitsRe.MatchString(t) && !randomRe.MatchString(t) && !stopWords[t] && cl.EnvWord(t) == "" && !platform[t] && !cl.ignore[t] {
					g := groups[t]
					if g == nil {
						g = &NameGroup{Word: t, Examples: []string{}}
						groups[t] = g
					}
					g.Count++
					g.Examples = addExample(g.Examples, n.Name)
					break
				}
			}
		}
		for k, v := range n.Tags {
			if strings.HasPrefix(strings.ToLower(k), "aws:") || strings.EqualFold(k, "name") || v == "" {
				continue
			}
			acc := tags[k]
			if acc == nil {
				acc = &tagAcc{values: map[string]int{}}
				tags[k] = acc
			}
			acc.count++
			acc.values[v]++
		}
	}

	// words found in the place of a known environment in otherwise identical names, in at least
	// two different patterns (a word alternating once may just be another application)
	type slotWord struct {
		like     string
		count    int
		slots    int
		examples []string
	}
	slots := map[string]map[string][]string{}
	for _, n := range list {
		toks := tokens(n)
		for i, t := range toks {
			key := n.Type + "|" + strings.Join(toks[:i], "-") + "|" + strings.Join(toks[i+1:], "-")
			if slots[key] == nil {
				slots[key] = map[string][]string{}
			}
			slots[key][t] = append(slots[key][t], n.Name)
		}
	}
	cands := map[string]*slotWord{}
	for _, words := range slots {
		if len(words) < 2 {
			continue
		}
		known := ""
		for w := range words {
			if e := cl.EnvWord(w); e != "" && (known == "" || e < known) {
				known = e
			}
		}
		if known == "" {
			continue
		}
		for w, names := range words {
			if cl.EnvWord(w) != "" || len(w) < 2 || len(w) > 12 || digitsRe.MatchString(w) || stopWords[w] || progs[w] != nil || platform[w] || cl.ignore[w] {
				continue
			}
			c := cands[w]
			if c == nil {
				c = &slotWord{like: known}
				cands[w] = c
			}
			c.count += len(names)
			c.slots++
			for _, nm := range names {
				c.examples = addExample(c.examples, nm)
			}
		}
	}
	for w, c := range cands {
		if c.slots >= 2 {
			r.EnvCandidates = append(r.EnvCandidates, EnvCandidate{Word: w, Count: c.count, Like: c.like, Examples: c.examples})
		}
	}
	sort.Slice(r.EnvCandidates, func(i, j int) bool {
		return r.EnvCandidates[i].Count > r.EnvCandidates[j].Count || r.EnvCandidates[i].Count == r.EnvCandidates[j].Count && r.EnvCandidates[i].Word < r.EnvCandidates[j].Word
	})

	for _, p := range progs {
		r.Programs = append(r.Programs, *p)
	}
	sort.Slice(r.Programs, func(i, j int) bool {
		return r.Programs[i].Resources > r.Programs[j].Resources || r.Programs[i].Resources == r.Programs[j].Resources && r.Programs[i].Name < r.Programs[j].Name
	})
	rank := map[string]int{}
	for i, e := range cl.order {
		rank[e] = i + 1
	}
	for _, e := range envs {
		r.Envs = append(r.Envs, *e)
	}
	sort.Slice(r.Envs, func(i, j int) bool {
		a, b := rank[r.Envs[i].Name], rank[r.Envs[j].Name]
		if a == 0 {
			a = 1 << 20
		}
		if b == 0 {
			b = 1 << 20
		}
		return a < b || a == b && r.Envs[i].Name < r.Envs[j].Name
	})
	for _, g := range groups {
		r.Unclassified = append(r.Unclassified, *g)
	}
	sort.Slice(r.Unclassified, func(i, j int) bool {
		return r.Unclassified[i].Count > r.Unclassified[j].Count || r.Unclassified[i].Count == r.Unclassified[j].Count && r.Unclassified[i].Word < r.Unclassified[j].Word
	})
	if len(r.Unclassified) > 30 {
		r.Unclassified = r.Unclassified[:30]
	}

	role := func(key string, keys []string) bool {
		for _, k := range keys {
			if strings.EqualFold(k, key) {
				return true
			}
		}
		return false
	}
	for k, acc := range tags {
		t := TagStat{Key: k, Count: acc.count, Values: len(acc.values), Samples: []string{}}
		vals := make([]string, 0, len(acc.values))
		envLike := 0
		for v := range acc.values {
			vals = append(vals, v)
			if cl.EnvWord(v) != "" {
				envLike++
			}
		}
		sort.Slice(vals, func(i, j int) bool {
			return acc.values[vals[i]] > acc.values[vals[j]] || acc.values[vals[i]] == acc.values[vals[j]] && vals[i] < vals[j]
		})
		if len(vals) > 5 {
			vals = vals[:5]
		}
		t.Samples = vals
		t.EnvLike = envLike*10 >= len(acc.values)*6
		switch {
		case role(k, cl.programTags):
			t.Role = "program"
		case role(k, cl.envTags):
			t.Role = "env"
		case role(k, envTags):
			t.Role, t.Auto = "env", true
		}
		r.Tags = append(r.Tags, t)
	}
	sort.Slice(r.Tags, func(i, j int) bool {
		return r.Tags[i].Count > r.Tags[j].Count || r.Tags[i].Count == r.Tags[j].Count && r.Tags[i].Key < r.Tags[j].Key
	})
	if len(r.Tags) > 30 {
		r.Tags = r.Tags[:30]
	}
	return r
}
