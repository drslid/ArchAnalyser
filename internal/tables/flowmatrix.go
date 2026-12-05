package tables

import (
	"fmt"
	"sort"
	"strings"

	"archanalyser/internal/graph"
)

// maxFlowRows caps the matrix: two large groups allowing each other multiply their members.
const maxFlowRows = 5000

// flowMatrix lists who may open a connection to which resource, on which ports: each security
// group rule ("allows" edge) between the members of its source and the members of its group.
func (c *ctx) flowMatrix() *Table {
	t := &Table{Columns: []Column{col("source"), col("sourceType"), col("destination", "ref"), col("destinationType"), col("ports", "code"), col("via", "list")}}
	members := func(sg string) []string {
		var out []string
		for _, u := range c.neighbours(sg, graph.HasSG, "in") {
			if c.types[u] != "ec2:network-interface" {
				out = append(out, u)
			}
		}
		return out
	}
	type pair struct{ src, dst string }
	ports := map[pair]map[string]bool{}
	via := map[pair]map[string]bool{}
	for _, e := range c.s.Edges {
		if e.Kind != graph.Allows || c.types[e.To] != "ec2:security-group" {
			continue
		}
		srcs, rule := []string{e.From}, c.name(e.To)
		if c.types[e.From] == "ec2:security-group" {
			// a group of another account has no members here: the group itself is the source
			if ms := members(e.From); len(ms) > 0 {
				srcs = ms
			}
			rule = c.name(e.To) + " ← " + c.name(e.From)
		}
		for _, s := range srcs {
			for _, d := range members(e.To) {
				if s == d || !c.in_(s) && !c.in_(d) {
					continue
				}
				k := pair{s, d}
				if ports[k] == nil {
					ports[k], via[k] = map[string]bool{}, map[string]bool{}
				}
				ports[k][e.Label] = true
				via[k][rule] = true
			}
		}
	}
	for k, set := range ports {
		name, typ := c.name(k.src), c.types[k.src]
		if n := c.byID[k.src]; n == nil || strings.HasPrefix(typ, "net:") || typ == "ec2:prefix-list" {
			a := source(k.src, n, nil)
			name, typ = a.Name, a.Kind
		}
		t.Rows = append(t.Rows, map[string]string{"_id": k.dst, "source": name, "sourceType": typ, "destination": c.name(k.dst),
			"destinationType": c.types[k.dst], "ports": strings.Join(sorted(set), ", "), "via": strings.Join(sorted(via[k]), "\n")})
	}
	// the Internet and address ranges first: they are what an audit looks at
	rank := map[string]int{"internet": 0, "cidr": 1, "prefix-list": 2}
	sort.SliceStable(t.Rows, func(i, j int) bool {
		a, b := t.Rows[i], t.Rows[j]
		ra, oka := rank[a["sourceType"]]
		rb, okb := rank[b["sourceType"]]
		if !oka {
			ra = 3
		}
		if !okb {
			rb = 3
		}
		if ra != rb {
			return ra < rb
		}
		if a["source"] != b["source"] {
			return a["source"] < b["source"]
		}
		return a["destination"] < b["destination"]
	})
	if len(t.Rows) > maxFlowRows {
		more := len(t.Rows) - maxFlowRows
		t.Rows = append(t.Rows[:maxFlowRows], map[string]string{"source": "…", "via": fmt.Sprintf("+%d", more)})
	}
	return t
}

func sorted(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for v := range set {
		out = append(out, v)
	}
	sort.Strings(out)
	return out
}
