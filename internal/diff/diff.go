// Package diff compares two scans (what changed over time) or two environments of a program in one scan
// (what differs between, say, INT and PROD).
package diff

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"archanalyser/internal/analyze"
	"archanalyser/internal/graph"
	"archanalyser/internal/view"
)

// Change is one property that differs.
type Change struct {
	Key string `json:"key"`
	A   string `json:"a"`
	B   string `json:"b"`
}

// Item is a resource present on one side only, or on both with differences.
type Item struct {
	Type    string   `json:"type"`
	Name    string   `json:"name"`
	A       string   `json:"a,omitempty"` // resource ID on side A
	B       string   `json:"b,omitempty"` // resource ID on side B
	NameB   string   `json:"nameB,omitempty"`
	Changes []Change `json:"changes,omitempty"`
	Links   []string `json:"links,omitempty"` // "+ kind target" only on B, "- kind target" only on A
}

// Result of a comparison.
type Result struct {
	Kind      string            `json:"kind"` // scans | envs
	A         string            `json:"a"`
	B         string            `json:"b"`
	Added     []Item            `json:"added"`   // only in B
	Removed   []Item            `json:"removed"` // only in A
	Changed   []Item            `json:"changed"`
	Same      int               `json:"same"`
	New       []graph.Finding   `json:"newFindings"`      // scans: findings only in B
	Resolved  []graph.Finding   `json:"resolvedFindings"` // scans: findings only in A
	Names     map[string]string `json:"names"`
	Truncated bool              `json:"truncated"`
}

const maxItems = 400

// types whose differences are plumbing rather than architecture
var skipTypes = map[string]bool{"ec2:network-interface": true, "ecs:task": true, "aws:account": true, "net:ip": true}

// volatile properties change between scans without any change of architecture (runtime state, metrics,
// target registrations, classification hints computed by ArchAnalyser itself)
var volatile = map[string]bool{"running": true, "pending": true, "healthy": true, "registered": true, "lastUsed": true, "lastModified": true,
	"updatedAt": true, "lastStatus": true, "state": true, "status": true, "itemCount": true, "size": true, "objects": true,
	"items": true, "sizeBytes": true, "storedBytes": true, "lastAccessed": true, "runningTasks": true, "pendingTasks": true,
	"targets": true, "sharedBy": true}

// day counts in finding details ("Expires in 9 day(s)") change every day
var reDays = regexp.MustCompile(`\d+ day\(s\)`)

// ARNs and AWS resource IDs always differ between environments: only their presence and count are compared
var reResourceID = regexp.MustCompile(`arn:aws[\w-]*:[^\s",\]]+|\b(sg|subnet|vpc|vpce|vol|eni|i|ami|igw|nat|rtb|acl|pl|tgw|lt|eipalloc|fs|fsap|snap|db|cluster)-[0-9a-zA-Z]{8,26}\b`)

// identity properties always differ between environments
var identity = regexp.MustCompile(`(?i)(^|[a-z])(id|ids|arn|arns)$|^(dnsName|domain|endpoint|url|hostedZone|address|ip|privateIp|publicIp|cidr|cidrs|account)$`)

type side struct {
	s     *graph.Scan
	byID  map[string]*graph.Node
	out   map[string][]graph.Edge
	types map[string]string
}

func newSide(s *graph.Scan) *side {
	sd := &side{s: s, byID: map[string]*graph.Node{}, out: map[string][]graph.Edge{}, types: map[string]string{}}
	for _, n := range s.Nodes {
		sd.byID[n.ID] = n
		sd.types[n.ID] = view.Type(n)
	}
	for _, e := range s.Edges {
		sd.out[e.From] = append(sd.out[e.From], e)
	}
	return sd
}

func flatten(prefix string, v any, out map[string]string) {
	switch x := v.(type) {
	case map[string]any:
		for k, vv := range x {
			key := k
			if prefix != "" {
				key = prefix + "." + k
			}
			flatten(key, vv, out)
		}
	case nil:
	default:
		if b, err := json.Marshal(x); err == nil {
			s := string(b)
			if len(s) > 2 && s[0] == '"' {
				s = s[1 : len(s)-1]
			}
			out[prefix] = s
		}
	}
}

func props(n *graph.Node, skip func(key string) bool, norm func(string) string) map[string]string {
	out := map[string]string{}
	flatten("", n.Props, out)
	for k, v := range n.Tags {
		out["tag:"+k] = v
	}
	for k, v := range out {
		last := k[strings.LastIndex(k, ".")+1:]
		if k == "stub" || skip(last) {
			delete(out, k)
			continue
		}
		out[k] = norm(v)
	}
	return out
}

func compare(a, b map[string]string) []Change {
	var ch []Change
	for k, va := range a {
		if vb, ok := b[k]; !ok || vb != va {
			ch = append(ch, Change{Key: k, A: trim(va), B: trim(b[k])})
		}
	}
	for k, vb := range b {
		if _, ok := a[k]; !ok {
			ch = append(ch, Change{Key: k, A: "", B: trim(vb)})
		}
	}
	sort.Slice(ch, func(i, j int) bool { return ch[i].Key < ch[j].Key })
	return ch
}

func trim(s string) string {
	if len(s) > 300 {
		return strings.ToValidUTF8(s[:297], "") + "…"
	}
	return s
}

func linkDiff(a, b []string) []string {
	in := map[string]int{}
	for _, l := range a {
		in[l] |= 1
	}
	for _, l := range b {
		in[l] |= 2
	}
	var out []string
	for l, w := range in {
		switch w {
		case 1:
			out = append(out, "- "+l)
		case 2:
			out = append(out, "+ "+l)
		}
	}
	sort.Strings(out)
	return out
}

// relations of a resource that matter for architecture, described by a key of the other end.
func (sd *side) links(id string, key func(string) string) []string {
	var out []string
	seen := map[string]bool{}
	for _, e := range sd.out[id] {
		if view.Class(e.Kind) == "structure" && e.Kind != graph.Runs || skipTypes[sd.types[e.To]] {
			continue
		}
		l := e.Kind + " " + key(e.To)
		if !seen[l] {
			seen[l] = true
			out = append(out, l)
		}
	}
	return out
}

func (r *Result) cap() {
	for _, list := range []*[]Item{&r.Added, &r.Removed, &r.Changed} {
		if len(*list) > maxItems {
			*list, r.Truncated = (*list)[:maxItems], true
		}
		sort.SliceStable(*list, func(i, j int) bool {
			if (*list)[i].Type != (*list)[j].Type {
				return (*list)[i].Type < (*list)[j].Type
			}
			return (*list)[i].Name < (*list)[j].Name
		})
	}
}

func name(n *graph.Node) string {
	if n.Name != "" {
		return n.Name
	}
	return n.ID
}

// Scans compares an older scan a with a newer scan b of the same account; scope (IDs, nil for all) limits both.
func Scans(a, b *graph.Scan, scope map[string]bool) *Result {
	r := &Result{Kind: "scans", A: a.StartedAt.UTC().Format("2006-01-02 15:04"), B: b.StartedAt.UTC().Format("2006-01-02 15:04"),
		Added: []Item{}, Removed: []Item{}, Changed: []Item{}, New: []graph.Finding{}, Resolved: []graph.Finding{}, Names: map[string]string{}}
	sa, sb := newSide(a), newSide(b)
	in := func(id string) bool { return scope == nil || scope[id] }
	skip := func(k string) bool { return volatile[k] }
	same := func(s string) string { return s }
	for _, n := range a.Nodes {
		t := sa.types[n.ID]
		if skipTypes[t] || !in(n.ID) {
			continue
		}
		m := sb.byID[n.ID]
		if m == nil {
			r.Removed = append(r.Removed, Item{Type: t, Name: name(n), A: n.ID})
			continue
		}
		it := Item{Type: t, Name: name(n), A: n.ID, B: m.ID}
		it.Changes = compare(props(n, skip, same), props(m, skip, same))
		if name(n) != name(m) {
			it.Changes = append([]Change{{Key: "name", A: name(n), B: name(m)}}, it.Changes...)
		}
		it.Links = linkDiff(sa.links(n.ID, same), sb.links(m.ID, same))
		if len(it.Changes) > 0 || len(it.Links) > 0 {
			r.Changed = append(r.Changed, it)
		} else {
			r.Same++
		}
	}
	for _, n := range b.Nodes {
		t := sb.types[n.ID]
		if skipTypes[t] || sa.byID[n.ID] != nil || !(scope == nil || scope[n.ID] || n.Program != "" && programIn(n.Program, a, scope)) {
			continue
		}
		r.Added = append(r.Added, Item{Type: t, Name: name(n), B: n.ID})
	}
	fkey := func(f graph.Finding) string {
		return f.Check + "\x00" + f.Resource + "\x00" + reDays.ReplaceAllString(f.Detail, "# day(s)")
	}
	fa, fb := map[string]bool{}, map[string]bool{}
	for _, f := range a.Findings {
		fa[fkey(f)] = true
	}
	for _, f := range b.Findings {
		fb[fkey(f)] = true
		if !fa[fkey(f)] && in(f.Resource) {
			r.New = append(r.New, f)
		}
	}
	for _, f := range a.Findings {
		if !fb[fkey(f)] && in(f.Resource) {
			r.Resolved = append(r.Resolved, f)
		}
	}
	for _, list := range [][]Item{r.Removed, r.Changed} {
		for _, it := range list {
			for _, l := range it.Links {
				id := l[strings.LastIndex(l, " ")+1:]
				if n := sa.byID[id]; n != nil {
					r.Names[id] = name(n)
				} else if n := sb.byID[id]; n != nil {
					r.Names[id] = name(n)
				}
			}
		}
	}
	for _, f := range append(append([]graph.Finding{}, r.New...), r.Resolved...) {
		if n := sb.byID[f.Resource]; n != nil {
			r.Names[f.Resource] = name(n)
		} else if n := sa.byID[f.Resource]; n != nil {
			r.Names[f.Resource] = name(n)
		}
	}
	r.cap()
	return r
}

// programIn tells whether a program is part of the scope of the older scan (new resources of that program count).
func programIn(program string, a *graph.Scan, scope map[string]bool) bool {
	if scope == nil {
		return true
	}
	for _, n := range a.Nodes {
		if scope[n.ID] && n.Program == program {
			return true
		}
	}
	return false
}

var tokenRe = regexp.MustCompile(`[A-Za-z0-9]+`)

// envKey replaces the tokens naming env in s by a placeholder, so that "shop-int-api" and "shop-prod-api" match.
func envKey(s, env string, envWord func(string) string) string {
	return tokenRe.ReplaceAllStringFunc(s, func(tok string) string {
		if envWord(tok) == env {
			return "{env}"
		}
		return strings.ToLower(tok)
	})
}

// Envs compares two environments of a program in one scan: resources matched by type and by name without
// the environment word, properties compared without identifiers, relations compared by matched names.
// envWord tells the environment a word of a name stands for (nil: the built-in vocabulary).
func Envs(s *graph.Scan, program, envA, envB string, envWord func(string) string) *Result {
	if envWord == nil {
		envWord = analyze.EnvWord
	}
	r := &Result{Kind: "envs", A: envA, B: envB, Added: []Item{}, Removed: []Item{}, Changed: []Item{}, New: []graph.Finding{}, Resolved: []graph.Finding{}, Names: map[string]string{}}
	sd := newSide(s)
	key := func(n *graph.Node, env string) string { return sd.types[n.ID] + "|" + envKey(name(n), env, envWord) }
	other := func(env string) func(string) string {
		return func(id string) string {
			n := sd.byID[id]
			if n == nil {
				return id
			}
			return sd.types[id] + " " + envKey(name(n), env, envWord)
		}
	}
	skip := func(k string) bool { return volatile[k] || identity.MatchString(k) }
	pick := func(env string) map[string]*graph.Node {
		m := map[string]*graph.Node{}
		for _, n := range s.Nodes {
			if n.Program == program && n.Env == env && !skipTypes[sd.types[n.ID]] {
				m[key(n, env)] = n
			}
		}
		return m
	}
	a, b := pick(envA), pick(envB)
	for k, n := range a {
		m := b[k]
		if m == nil {
			r.Removed = append(r.Removed, Item{Type: sd.types[n.ID], Name: name(n), A: n.ID})
			continue
		}
		it := Item{Type: sd.types[n.ID], Name: name(n), NameB: name(m), A: n.ID, B: m.ID}
		normA := func(v string) string { return reResourceID.ReplaceAllString(envKey(v, envA, envWord), "<id>") }
		normB := func(v string) string { return reResourceID.ReplaceAllString(envKey(v, envB, envWord), "<id>") }
		pa, pb := props(n, skip, normA), props(m, skip, normB)
		// show the real values, compare the normalised ones
		for _, c := range compare(pa, pb) {
			ra, rb := rawProp(n, c.Key), rawProp(m, c.Key)
			it.Changes = append(it.Changes, Change{Key: c.Key, A: trim(ra), B: trim(rb)})
		}
		it.Links = linkDiff(sd.links(n.ID, other(envA)), sd.links(m.ID, other(envB)))
		if len(it.Changes) > 0 || len(it.Links) > 0 {
			r.Changed = append(r.Changed, it)
		} else {
			r.Same++
		}
	}
	for k, n := range b {
		if a[k] == nil {
			r.Added = append(r.Added, Item{Type: sd.types[n.ID], Name: name(n), B: n.ID})
		}
	}
	r.cap()
	return r
}

func rawProp(n *graph.Node, key string) string {
	all := map[string]string{}
	flatten("", n.Props, all)
	for k, v := range n.Tags {
		all["tag:"+k] = v
	}
	return all[key]
}

// Summary is a one-line description of a result.
func (r *Result) Summary() string {
	return fmt.Sprintf("%d added, %d removed, %d changed, %d unchanged", len(r.Added), len(r.Removed), len(r.Changed), r.Same)
}
