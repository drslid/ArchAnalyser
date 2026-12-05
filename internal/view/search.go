package view

import (
	"sort"
	"strings"

	"archanalyser/internal/graph"
)

// Hit is a resource found by a search.
type Hit struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Type     string `json:"type"`
	Category string `json:"category"`
	Program  string `json:"program,omitempty"`
	Env      string `json:"env,omitempty"`
}

// Search finds resources by name, identifier or type (case-insensitive), best matches first.
func Search(s *graph.Scan, q string, limit int) []Hit {
	q = strings.ToLower(strings.TrimSpace(q))
	hits := []Hit{}
	if q == "" {
		return hits
	}
	type scored struct {
		hit   Hit
		score int
	}
	var found []scored
	for _, n := range s.Nodes {
		t := Type(n)
		if t == "aws:account" {
			continue
		}
		name := strings.ToLower(n.Name)
		score := -1
		switch {
		case name == q:
			score = 0
		case strings.HasPrefix(name, q):
			score = 1
		case strings.Contains(name, q):
			score = 2
		case strings.Contains(strings.ToLower(n.ID), q):
			score = 3
		case len(q) >= 3 && strings.Contains(t, q):
			score = 4
		}
		if score < 0 {
			continue
		}
		found = append(found, scored{Hit{ID: n.ID, Name: n.Name, Type: t, Category: Category(t), Program: n.Program, Env: n.Env}, score})
	}
	sort.SliceStable(found, func(i, j int) bool {
		a, b := found[i], found[j]
		if a.score != b.score {
			return a.score < b.score
		}
		if pa, pb := priority(a.hit.Type), priority(b.hit.Type); pa != pb {
			return pa < pb
		}
		return a.hit.Name < b.hit.Name
	})
	for i, f := range found {
		if i == limit {
			break
		}
		hits = append(hits, f.hit)
	}
	return hits
}
