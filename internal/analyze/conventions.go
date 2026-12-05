package analyze

import (
	"maps"
	"regexp"
	"sort"
	"strings"

	"archanalyser/internal/graph"
)

// Conventions adapt the classification to an organisation: its environment names, the tags it
// uses and its naming. The zero value keeps the built-in heuristics.
type Conventions struct {
	// Envs lists the environments in lifecycle order with the words that stand for them;
	// empty: the built-in list (DEV, INT, REC, PROD…).
	Envs []EnvDef `json:"envs,omitempty"`
	// NoEnvs: names and tags carry no environment (for example one AWS account per environment).
	NoEnvs bool `json:"noEnvs,omitempty"`
	// EnvTags and ProgramTags are the tag keys read first; empty: the built-in keys.
	EnvTags     []string `json:"envTags,omitempty"`
	ProgramTags []string `json:"programTags,omitempty"`
	// Ignore lists words that never name an application (platform or team prefixes).
	Ignore []string `json:"ignore,omitempty"`
	// Renames maps a detected program to the name to show; the same target merges programs,
	// an empty target drops the program.
	Renames map[string]string `json:"renames,omitempty"`
	// Rules assign resources by name, before the heuristics; the first match wins.
	Rules []Rule `json:"rules,omitempty"`
}

// EnvDef is one environment and the words (in names or tag values) that stand for it.
type EnvDef struct {
	Name    string   `json:"name"`
	Aliases []string `json:"aliases,omitempty"`
}

// Rule assigns the resources whose name matches to a program and/or an environment.
// Match is a part of the name, or a pattern where * stands for any text; case is ignored.
// A Fill rule only completes what the detection left empty; the others override it.
type Rule struct {
	Match   string `json:"match"`
	Program string `json:"program,omitempty"`
	Env     string `json:"env,omitempty"`
	Fill    bool   `json:"fill,omitempty"`
}

// DefaultEnvs is the built-in vocabulary, in lifecycle order.
var DefaultEnvs = []EnvDef{
	{Name: "DEV", Aliases: []string{"dev", "develop", "development"}},
	{Name: "SANDBOX", Aliases: []string{"sandbox", "sbx"}},
	{Name: "INT", Aliases: []string{"int", "integ", "integration"}},
	{Name: "TEST", Aliases: []string{"test", "tst"}},
	{Name: "QA", Aliases: []string{"qa"}},
	{Name: "REC", Aliases: []string{"rec", "recette"}},
	{Name: "UAT", Aliases: []string{"uat"}},
	{Name: "STAGING", Aliases: []string{"stg", "stage", "staging"}},
	{Name: "PERF", Aliases: []string{"perf"}},
	{Name: "PREPROD", Aliases: []string{"preprod"}},
	{Name: "PPROD", Aliases: []string{"pprod", "ppd"}},
	{Name: "DEMO", Aliases: []string{"demo"}},
	{Name: "PROD", Aliases: []string{"prod", "prd", "production"}},
}

// DefaultProgramTags and DefaultEnvTags are the tag keys read when the conventions name none.
var (
	DefaultProgramTags = []string{"application", "app", "appname", "project", "program", "product", "service", "component", "workload", "system"}
	DefaultEnvTags     = []string{"environment", "env", "stage", "environmentname"}
)

type rule struct {
	Rule
	re  *regexp.Regexp
	sub string
}

// Classifier classifies resources with the conventions of an organisation.
type Classifier struct {
	envs        map[string]string
	order       []string
	noEnvs      bool
	envTags     []string
	programTags []string
	ignore      map[string]bool
	renames     map[string]string
	rules       []rule
	accountEnv  string
	hits        []int // resources assigned by each rule, set by Classify

	customProgramTags, customEnvTags bool

	// Platform lists the words left out of program names because most resources carry them
	// (platform or organisation names); set by Classify.
	Platform []string

	// AccountNames name the account for the guess below (a project or organization account name);
	// Reclassify adds the account alias.
	AccountNames []string
	aliases      []string
	// GuessedEnv, found in GuessedFrom (one of the account's names), went to the resources that
	// name no environment because almost none do; set by Classify.
	GuessedEnv, GuessedFrom string
}

var defaultClassifier = NewClassifier(nil, "")

// NewClassifier prepares conventions (nil: built-in heuristics); accountEnv, when set, is the
// environment of every resource that names none (an account dedicated to one environment).
func NewClassifier(c *Conventions, accountEnv string) *Classifier {
	if c == nil {
		c = &Conventions{}
	}
	cl := &Classifier{envs: map[string]string{}, noEnvs: c.NoEnvs, ignore: map[string]bool{}, renames: map[string]string{}, accountEnv: strings.TrimSpace(accountEnv)}
	envs := c.Envs
	if len(envs) == 0 {
		envs = DefaultEnvs
	}
	for _, e := range envs {
		name := strings.TrimSpace(e.Name)
		if name == "" {
			continue
		}
		cl.order = append(cl.order, name)
		cl.envs[strings.ToLower(name)] = name
		for _, a := range e.Aliases {
			if a = strings.ToLower(strings.TrimSpace(a)); a != "" {
				cl.envs[a] = name
			}
		}
	}
	cl.envTags, cl.programTags = c.EnvTags, c.ProgramTags
	cl.customEnvTags, cl.customProgramTags = len(c.EnvTags) > 0, len(c.ProgramTags) > 0
	if len(cl.envTags) == 0 {
		cl.envTags = DefaultEnvTags
	}
	if len(cl.programTags) == 0 {
		cl.programTags = DefaultProgramTags
	}
	for _, w := range c.Ignore {
		if w = strings.ToLower(strings.TrimSpace(w)); w != "" {
			cl.ignore[w] = true
		}
	}
	for from, to := range c.Renames {
		cl.renames[strings.ToLower(strings.TrimSpace(from))] = strings.TrimSpace(to)
	}
	for _, r := range c.Rules {
		m := strings.ToLower(strings.TrimSpace(r.Match))
		if m == "" || (r.Program == "" && r.Env == "") {
			continue
		}
		if e := cl.EnvWord(r.Env); e != "" {
			r.Env = e
		}
		cr := rule{Rule: r}
		if strings.Contains(m, "*") {
			cr.re = regexp.MustCompile("^" + strings.ReplaceAll(regexp.QuoteMeta(m), `\*`, ".*") + "$")
		} else {
			cr.sub = m
		}
		cl.rules = append(cl.rules, cr)
	}
	if e := cl.EnvWord(cl.accountEnv); e != "" {
		cl.accountEnv = e
	}
	return cl
}

// Reclassify returns a copy of a scan classified with cl (programs, environments, flows); the
// scan itself is left untouched, it may be shared.
func Reclassify(s *graph.Scan, cl *Classifier) *graph.Scan {
	out := *s
	out.Nodes = make([]*graph.Node, len(s.Nodes))
	for i, n := range s.Nodes {
		c := *n
		c.Program, c.Env = "", ""
		c.Props = maps.Clone(n.Props)
		delete(c.Props, "sharedBy")
		out.Nodes[i] = &c
	}
	cl.aliases = nil
	for _, a := range s.Accounts {
		cl.aliases = append(cl.aliases, a.Alias)
	}
	out.Programs = cl.Classify(out.Nodes, s.Edges)
	out.Flows = Flows(out.Nodes, s.Edges)
	return &out
}

// Order returns the environments in lifecycle order.
func (cl *Classifier) Order() []string { return cl.order }

// EnvWord returns the environment a word of a name stands for ("rec", "recette" -> "REC"), or "";
// a trailing number is allowed ("staging2").
func (cl *Classifier) EnvWord(word string) string {
	word = strings.ToLower(word)
	if e, ok := cl.envs[word]; ok {
		return e
	}
	if trailingDigits.MatchString(word) {
		if e, ok := cl.envs[trailingDigits.ReplaceAllString(word, "")]; ok {
			return e
		}
	}
	return ""
}

// EnvIn returns the first environment word in the names (an account alias "acme-prod", an
// organization account "Acme Production") and the name it was found in.
func (cl *Classifier) EnvIn(names ...string) (env, from string) {
	for _, name := range names {
		for _, t := range splitRe.Split(name, -1) {
			if e := cl.EnvWord(t); e != "" {
				return e, name
			}
		}
	}
	return "", ""
}

// envTagKeys returns the tag keys read for environments: those of the conventions, else the
// built-in ones and the keys whose values are mostly environment words ("Stage: prod").
func (cl *Classifier) envTagKeys(nodes []*graph.Node) []string {
	if cl.customEnvTags || cl.noEnvs {
		return cl.envTags
	}
	return append(append([]string(nil), cl.envTags...), cl.autoEnvTags(nodes)...)
}

// autoEnvTags lists the keys beyond the built-in ones that carry environment words on at least
// three resources (60 % of their values at least), most used first.
func (cl *Classifier) autoEnvTags(nodes []*graph.Node) []string {
	type stat struct {
		count  int
		values map[string]bool
	}
	keys := map[string]*stat{}
	for _, n := range nodes {
		if strings.HasPrefix(n.Type, "net:") {
			continue
		}
		for k, v := range n.Tags {
			k = strings.ToLower(k)
			if v == "" || strings.HasPrefix(k, "aws:") || hasKey(map[string]string{k: v}, cl.envTags) {
				continue
			}
			if keys[k] == nil {
				keys[k] = &stat{values: map[string]bool{}}
			}
			keys[k].count++
			keys[k].values[strings.ToLower(v)] = true
		}
	}
	var out []string
	for k, s := range keys {
		env := 0
		for v := range s.values {
			if cl.EnvWord(v) != "" {
				env++
			}
		}
		if s.count >= 3 && env*10 >= len(s.values)*6 {
			out = append(out, k)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := keys[out[i]].count, keys[out[j]].count
		return a > b || a == b && out[i] < out[j]
	})
	return out
}

// matches tells whether the rule matches a lowercase name.
func (r *rule) matches(name string) bool {
	if r.re != nil {
		return r.re.MatchString(name)
	}
	return strings.Contains(name, r.sub)
}

// applyRules assigns n with the first rule that matches its name and has something to set.
func (cl *Classifier) applyRules(n *graph.Node) {
	name := strings.ToLower(n.Name)
	for i := range cl.rules {
		r := &cl.rules[i]
		if !r.matches(name) {
			continue
		}
		prog := r.Program != "" && (!r.Fill || n.Program == "")
		env := r.Env != "" && (!r.Fill || n.Env == "")
		if !prog && !env {
			continue
		}
		if prog {
			n.Program = r.Program
		}
		if env {
			n.Env = r.Env
		}
		if anchors[n.Type] {
			cl.hits[i]++
		}
		return
	}
}

// Clean trims the user input: blank entries are dropped, ignored words lowercased, duplicates removed.
func (c *Conventions) Clean() {
	words := func(in []string, lower bool) []string {
		seen := map[string]bool{}
		out := []string{}
		for _, w := range in {
			w = strings.TrimSpace(w)
			if lower {
				w = strings.ToLower(w)
			}
			if w != "" && !seen[strings.ToLower(w)] {
				seen[strings.ToLower(w)] = true
				out = append(out, w)
			}
		}
		return out
	}
	envs := []EnvDef{}
	for _, e := range c.Envs {
		if e.Name = strings.TrimSpace(e.Name); e.Name != "" {
			e.Aliases = words(e.Aliases, true)
			envs = append(envs, e)
		}
	}
	c.Envs = envs
	c.EnvTags, c.ProgramTags, c.Ignore = words(c.EnvTags, false), words(c.ProgramTags, false), words(c.Ignore, true)
	renames := map[string]string{}
	for from, to := range c.Renames {
		if from = strings.ToLower(strings.TrimSpace(from)); from != "" {
			renames[from] = strings.TrimSpace(to)
		}
	}
	c.Renames = renames
	rules := []Rule{}
	for _, r := range c.Rules {
		r.Match, r.Program, r.Env = strings.TrimSpace(r.Match), strings.TrimSpace(r.Program), strings.TrimSpace(r.Env)
		if r.Match != "" || r.Program != "" || r.Env != "" {
			rules = append(rules, r)
		}
	}
	c.Rules = rules
}

// IsZero reports whether the conventions keep every built-in heuristic.
func (c *Conventions) IsZero() bool {
	return len(c.Envs) == 0 && !c.NoEnvs && len(c.EnvTags) == 0 && len(c.ProgramTags) == 0 && len(c.Ignore) == 0 && len(c.Renames) == 0 && len(c.Rules) == 0
}

// ValidConventions checks user input and returns a message, or "".
func ValidConventions(c *Conventions) string {
	seen := map[string]string{}
	for _, e := range c.Envs {
		name := strings.TrimSpace(e.Name)
		if name == "" || len(name) > 30 {
			return "an environment needs a name of 1 to 30 characters"
		}
		for _, w := range append([]string{name}, e.Aliases...) {
			w = strings.ToLower(strings.TrimSpace(w))
			if w == "" || len(w) > 30 || strings.ContainsAny(w, " \t") {
				return "aliases are single words of 1 to 30 characters"
			}
			if other, ok := seen[w]; ok && other != name {
				return "the word " + w + " stands for two environments"
			}
			seen[w] = name
		}
	}
	if len(c.Envs) > 40 || len(c.Ignore) > 200 || len(c.Renames) > 500 || len(c.Rules) > 300 || len(c.EnvTags) > 10 || len(c.ProgramTags) > 10 {
		return "too many conventions"
	}
	for _, k := range append(append([]string{}, c.EnvTags...), c.ProgramTags...) {
		if k = strings.TrimSpace(k); k == "" || len(k) > 128 {
			return "tag keys have 1 to 128 characters"
		}
	}
	for _, w := range c.Ignore {
		if w = strings.TrimSpace(w); w == "" || len(w) > 40 || strings.ContainsAny(w, " \t") {
			return "ignored words are single words of 1 to 40 characters"
		}
	}
	for from, to := range c.Renames {
		if strings.TrimSpace(from) == "" || len(from) > 100 || len(to) > 100 {
			return "program names have 1 to 100 characters"
		}
	}
	for _, r := range c.Rules {
		if m := strings.TrimSpace(r.Match); m == "" || len(m) > 120 {
			return "a rule needs a text to match of 1 to 120 characters"
		}
		if r.Program == "" && r.Env == "" {
			return "a rule must set a program or an environment"
		}
		if len(r.Program) > 100 || len(r.Env) > 30 {
			return "program names have up to 100 characters, environments up to 30"
		}
	}
	return ""
}

// sortedKeys returns the keys of a set, sorted.
func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
