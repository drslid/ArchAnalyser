package tables

import (
	"sort"
	"strings"

	"archanalyser/internal/graph"
)

// Axis is a row (traffic source) or a column (security group) of the matrix.
type Axis struct {
	ID      string `json:"id,omitempty"` // resource to open
	Name    string `json:"name"`
	Kind    string `json:"kind"` // sg | cidr | internet | prefix-list
	Sub     string `json:"sub,omitempty"`
	Members int    `json:"members,omitempty"`
}

// Cell lists the ports a source may open on a security group.
type Cell struct {
	Source int      `json:"s"`
	Target int      `json:"t"`
	Ports  []string `json:"ports"`
}

// Matrix is the inbound security group matrix: who may reach which group, on which ports.
type Matrix struct {
	Sources []Axis `json:"sources"`
	Targets []Axis `json:"targets"`
	Cells   []Cell `json:"cells"`
}

// SGMatrix builds the inbound matrix of the security groups used by the resources in scope (all when nil),
// from the "allows" edges of the scan. Groups attached to nothing are left out: their rules open no real path.
func SGMatrix(s *graph.Scan, scope map[string]bool) *Matrix {
	byID := map[string]*graph.Node{}
	for _, n := range s.Nodes {
		byID[n.ID] = n
	}
	members := map[string]int{}
	inScope := map[string]bool{}
	for _, e := range s.Edges {
		if e.Kind != graph.HasSG || byID[e.From] != nil && byID[e.From].Type == "ec2:network-interface" {
			continue
		}
		members[e.To]++
		if scope == nil || scope[e.From] || scope[e.To] {
			inScope[e.To] = true
		}
	}

	m := &Matrix{Sources: []Axis{}, Targets: []Axis{}, Cells: []Cell{}}
	var targets []*graph.Node
	for _, n := range s.Nodes {
		if n.Type == "ec2:security-group" && inScope[n.ID] && members[n.ID] > 0 {
			targets = append(targets, n)
		}
	}
	sort.Slice(targets, func(i, j int) bool { return strings.ToLower(targets[i].Name) < strings.ToLower(targets[j].Name) })
	targetIdx := map[string]int{}
	for i, t := range targets {
		targetIdx[t.ID] = i
		m.Targets = append(m.Targets, Axis{ID: t.ID, Name: t.Name, Kind: "sg", Sub: str(t.Props["groupId"]), Members: members[t.ID]})
	}

	sourceIdx := map[string]int{}
	ports := map[[2]int]map[string]bool{}
	for _, e := range s.Edges {
		ti, ok := targetIdx[e.To]
		if e.Kind != graph.Allows || !ok {
			continue
		}
		si, ok := sourceIdx[e.From]
		if !ok {
			si = len(m.Sources)
			sourceIdx[e.From] = si
			m.Sources = append(m.Sources, source(e.From, byID[e.From], members))
		}
		k := [2]int{si, ti}
		if ports[k] == nil {
			ports[k] = map[string]bool{}
		}
		ports[k][e.Label] = true
	}

	// order the rows: Internet, address ranges, prefix lists, then groups by name
	order := make([]int, len(m.Sources))
	for i := range order {
		order[i] = i
	}
	rank := map[string]int{"internet": 0, "cidr": 1, "prefix-list": 2, "sg": 3}
	sort.SliceStable(order, func(i, j int) bool {
		a, b := m.Sources[order[i]], m.Sources[order[j]]
		if rank[a.Kind] != rank[b.Kind] {
			return rank[a.Kind] < rank[b.Kind]
		}
		return strings.ToLower(a.Name) < strings.ToLower(b.Name)
	})
	newIdx := make([]int, len(order))
	sorted := make([]Axis, len(order))
	for pos, old := range order {
		newIdx[old] = pos
		sorted[pos] = m.Sources[old]
	}
	m.Sources = sorted
	for k, set := range ports {
		c := Cell{Source: newIdx[k[0]], Target: k[1]}
		for p := range set {
			c.Ports = append(c.Ports, p)
		}
		sort.Strings(c.Ports)
		m.Cells = append(m.Cells, c)
	}
	sort.Slice(m.Cells, func(i, j int) bool {
		if m.Cells[i].Source != m.Cells[j].Source {
			return m.Cells[i].Source < m.Cells[j].Source
		}
		return m.Cells[i].Target < m.Cells[j].Target
	})
	return m
}

func source(id string, n *graph.Node, members map[string]int) Axis {
	if n == nil {
		return Axis{Name: id, Kind: "cidr"}
	}
	switch n.Type {
	case "net:internet":
		return Axis{ID: n.ID, Name: "0.0.0.0/0", Kind: "internet"}
	case "ec2:prefix-list":
		return Axis{ID: n.ID, Name: n.Name, Kind: "prefix-list", Sub: strings.TrimPrefix(n.ID, "prefix-list:")}
	case "ec2:security-group":
		sub := str(n.Props["groupId"])
		if n.Account != "" && n.Props["external"] == true {
			sub = n.Account + "/" + n.Name
		}
		return Axis{ID: n.ID, Name: n.Name, Kind: "sg", Sub: sub, Members: members[n.ID]}
	}
	return Axis{ID: n.ID, Name: n.Name, Kind: "cidr"}
}
