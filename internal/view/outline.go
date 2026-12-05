package view

import (
	"sort"
	"strings"

	"archanalyser/internal/graph"
)

// Outline lists what a scope can be built from: programs, entry points, VPCs and tags.
type Outline struct {
	Account  graph.Account  `json:"account"`
	Programs []ProgramInfo  `json:"programs"`
	Entries  []EntryInfo    `json:"entries"`
	VPCs     []VPCInfo      `json:"vpcs"`
	Tags     []TagInfo      `json:"tags"`
	Envs     []string       `json:"envs"`
	EnvOrder []string       `json:"envOrder"` // environments of the conventions, in lifecycle order
	Types    map[string]int `json:"types"`
	Findings map[string]int `json:"findings"`
	Denied   int            `json:"denied"`
	Started  string         `json:"startedAt"`
}

// ProgramInfo is a detected program and its environments.
type ProgramInfo struct {
	Name      string         `json:"name"`
	Envs      map[string]int `json:"envs"`
	Resources int            `json:"resources"`
	Flows     int            `json:"flows"`
}

// EntryInfo is an entry point of flows.
type EntryInfo struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Type    string `json:"type"`
	Program string `json:"program,omitempty"`
	Env     string `json:"env,omitempty"`
	Flows   int    `json:"flows"`
}

// VPCInfo is a VPC of the account.
type VPCInfo struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	CIDR      string `json:"cidr"`
	Region    string `json:"region"`
	Resources int    `json:"resources"`
}

// TagInfo is a tag key with its most common values.
type TagInfo struct {
	Key    string         `json:"key"`
	Count  int            `json:"count"`
	Values map[string]int `json:"values"`
}

// BuildOutline summarises a scan for the scope picker.
func BuildOutline(s *graph.Scan) *Outline {
	ix := newIndex(s)
	o := &Outline{Types: map[string]int{}, Findings: map[string]int{}, Programs: []ProgramInfo{}, Entries: []EntryInfo{}, VPCs: []VPCInfo{}, Tags: []TagInfo{}, Envs: []string{}}
	if len(s.Accounts) > 0 {
		o.Account = s.Accounts[0]
	}
	o.Started = s.StartedAt.UTC().Format("2006-01-02T15:04:05Z")
	progs := map[string]*ProgramInfo{}
	envs := map[string]bool{}
	tags := map[string]*TagInfo{}
	vpcCount := map[string]int{}
	for _, n := range s.Nodes {
		t := ix.types[n.ID]
		o.Types[t]++
		if n.Program != "" {
			p := progs[n.Program]
			if p == nil {
				p = &ProgramInfo{Name: n.Program, Envs: map[string]int{}}
				progs[n.Program] = p
			}
			p.Resources++
			if n.Env != "" {
				p.Envs[n.Env]++
			}
		}
		if n.Env != "" {
			envs[n.Env] = true
		}
		for k, v := range n.Tags {
			if strings.HasPrefix(k, "aws:") {
				continue
			}
			ti := tags[k]
			if ti == nil {
				ti = &TagInfo{Key: k, Values: map[string]int{}}
				tags[k] = ti
			}
			ti.Count++
			ti.Values[v]++
		}
		if t != "ec2:vpc" && t != "ec2:subnet" {
			if v := ix.vpcOf(n.ID); v != "" {
				vpcCount[v]++
			}
		}
	}
	entries := map[string]*EntryInfo{}
	for _, f := range s.Flows {
		if p := progs[f.Program]; p != nil {
			p.Flows++
		}
		e := entries[f.Entry]
		if e == nil {
			n := ix.byID[f.Entry]
			name, typ := f.Entry, ""
			if n != nil {
				name, typ = n.Name, ix.types[n.ID]
			}
			e = &EntryInfo{ID: f.Entry, Name: name, Type: typ, Program: f.Program, Env: f.Env}
			entries[f.Entry] = e
		}
		e.Flows++
	}
	for _, p := range progs {
		o.Programs = append(o.Programs, *p)
	}
	sort.Slice(o.Programs, func(i, j int) bool { return o.Programs[i].Name < o.Programs[j].Name })
	for _, e := range entries {
		o.Entries = append(o.Entries, *e)
	}
	sort.Slice(o.Entries, func(i, j int) bool { return o.Entries[i].Name < o.Entries[j].Name })
	for _, n := range s.Nodes {
		if ix.types[n.ID] == "ec2:vpc" {
			o.VPCs = append(o.VPCs, VPCInfo{ID: n.ID, Name: n.Name, CIDR: str(n.Props["cidr"]), Region: n.Region, Resources: vpcCount[n.ID]})
		}
	}
	sort.Slice(o.VPCs, func(i, j int) bool { return o.VPCs[i].Resources > o.VPCs[j].Resources })
	for _, t := range tags {
		if len(t.Values) > 30 {
			// keep the 30 most common values
			type kv struct {
				k string
				v int
			}
			var all []kv
			for k, v := range t.Values {
				all = append(all, kv{k, v})
			}
			sort.Slice(all, func(i, j int) bool { return all[i].v > all[j].v })
			t.Values = map[string]int{}
			for _, x := range all[:30] {
				t.Values[x.k] = x.v
			}
		}
		o.Tags = append(o.Tags, *t)
	}
	sort.Slice(o.Tags, func(i, j int) bool { return o.Tags[i].Count > o.Tags[j].Count })
	if len(o.Tags) > 40 {
		o.Tags = o.Tags[:40]
	}
	for e := range envs {
		o.Envs = append(o.Envs, e)
	}
	sort.Strings(o.Envs)
	for _, f := range s.Findings {
		o.Findings[f.Severity]++
	}
	for _, c := range s.Calls {
		if c.Denied > 0 {
			o.Denied++
		}
	}
	return o
}

// Relation is one edge seen from a resource.
type Relation struct {
	Kind      string `json:"kind"`
	Class     string `json:"class"`
	Direction string `json:"direction"` // out | in
	Label     string `json:"label,omitempty"`
	ID        string `json:"id"`
	Name      string `json:"name"`
	Type      string `json:"type"`
}

// Inbound is a rule of one of the security groups of a resource: who may connect, on which ports.
type Inbound struct {
	From      string `json:"from"`
	FromName  string `json:"fromName"`
	FromType  string `json:"fromType"`
	Ports     string `json:"ports"`
	Group     string `json:"group"`
	GroupName string `json:"groupName"`
}

// Detail is everything known about one resource.
type Detail struct {
	Node      *graph.Node       `json:"node"`
	Type      string            `json:"type"`
	Category  string            `json:"category"`
	Relations []Relation        `json:"relations"`
	Inbound   []Inbound         `json:"inbound"`
	Findings  []graph.Finding   `json:"findings"`
	Flows     []graph.Flow      `json:"flows"`
	VPC       string            `json:"vpc,omitempty"`
	Console   string            `json:"console,omitempty"`
	Names     map[string]string `json:"names"` // display names of the resources referenced by flows and findings
}

// NodeDetail returns the detail of a resource.
func NodeDetail(s *graph.Scan, id string) *Detail {
	ix := newIndex(s)
	n := ix.byID[id]
	if n == nil {
		return nil
	}
	d := &Detail{Node: n, Type: ix.types[id], Category: Category(ix.types[id]), Relations: []Relation{}, Inbound: []Inbound{}, Findings: []graph.Finding{}, Flows: []graph.Flow{}}
	d.Inbound = ix.inbound(id)
	rel := func(e graph.Edge, dir, other string) {
		o := ix.byID[other]
		name, typ := other, ""
		if o != nil {
			name, typ = o.Name, ix.types[other]
		}
		d.Relations = append(d.Relations, Relation{Kind: e.Kind, Class: Class(e.Kind), Direction: dir, Label: e.Label, ID: other, Name: name, Type: typ})
	}
	for _, e := range ix.out[id] {
		rel(e, "out", e.To)
	}
	for _, e := range ix.in[id] {
		rel(e, "in", e.From)
	}
	for _, f := range s.Findings {
		if f.Resource == id {
			d.Findings = append(d.Findings, f)
			continue
		}
		for _, r := range f.Related {
			if r == id {
				d.Findings = append(d.Findings, f)
				break
			}
		}
	}
	for _, f := range s.Flows {
		found := f.Entry == id
		for _, h := range append(append([]graph.Hop{}, f.Hops...), f.Deps...) {
			found = found || h.Node == id
		}
		if found && len(d.Flows) < 50 {
			d.Flows = append(d.Flows, f)
		}
	}
	if v := ix.vpcOf(id); v != "" && v != id {
		d.VPC = v
	}
	d.Console = ConsoleURL(n, d.Type)
	var refs []string
	for _, f := range d.Flows {
		refs = append(refs, f.Entry)
		for _, h := range append(append([]graph.Hop{}, f.Hops...), f.Deps...) {
			refs = append(refs, h.Node)
		}
	}
	for _, f := range d.Findings {
		refs = append(refs, f.Resource)
		refs = append(refs, f.Related...)
	}
	if d.VPC != "" {
		refs = append(refs, d.VPC)
	}
	d.Names = Names(s, refs)
	return d
}

// inbound lists the rules of the security groups of a resource (or of a group itself): the
// Internet first, then address ranges and prefix lists, then other groups.
func (ix *index) inbound(id string) []Inbound {
	groups := []string{id}
	if ix.types[id] != "ec2:security-group" {
		groups = nil
		for _, e := range ix.out[id] {
			if e.Kind == graph.HasSG {
				groups = append(groups, e.To)
			}
		}
	}
	out := []Inbound{}
	seen := map[string]bool{}
	for _, g := range groups {
		gname := g
		if n := ix.byID[g]; n != nil {
			gname = n.Name
		}
		for _, e := range ix.in[g] {
			if e.Kind != graph.Allows || seen[g+e.From+e.Label] {
				continue
			}
			seen[g+e.From+e.Label] = true
			name, typ := e.From, ix.types[e.From]
			if n := ix.byID[e.From]; n != nil {
				name = n.Name
			}
			out = append(out, Inbound{From: e.From, FromName: name, FromType: typ, Ports: e.Label, Group: g, GroupName: gname})
		}
	}
	rank := func(t string) int {
		switch t {
		case "net:internet":
			return 0
		case "net:cidr", "net:ip", "ec2:prefix-list":
			return 1
		}
		return 2
	}
	sort.SliceStable(out, func(i, j int) bool {
		if rank(out[i].FromType) != rank(out[j].FromType) {
			return rank(out[i].FromType) < rank(out[j].FromType)
		}
		return out[i].FromName+out[i].Ports < out[j].FromName+out[j].Ports
	})
	return out
}

// Names maps resource IDs to display names (used by the client for flows and relations).
func Names(s *graph.Scan, ids []string) map[string]string {
	ix := newIndex(s)
	out := map[string]string{}
	for _, id := range ids {
		if n := ix.byID[id]; n != nil {
			out[id] = displayName(n, ix.types[id])
		}
	}
	return out
}
