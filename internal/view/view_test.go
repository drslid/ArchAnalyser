package view

import (
	"encoding/json"
	"os"
	"testing"

	"archanalyser/internal/graph"
)

func sample() *graph.Scan {
	n := func(id, typ, name string, props map[string]any) *graph.Node {
		return &graph.Node{ID: id, Type: typ, Name: name, Region: "eu-central-1", Props: props, Program: "shop", Env: "PROD"}
	}
	return &graph.Scan{
		Nodes: []*graph.Node{
			{ID: "internet", Type: "net:internet", Name: "Internet"},
			n("host:shop.example.com", "net:host", "shop.example.com", nil),
			n("cf", "cloudfront:distribution", "shop", nil),
			n("host:origin", "net:host", "origin.example.com", nil),
			n("lb", "elbv2:load-balancer", "shop-alb", map[string]any{"scheme": "internet-facing", "lbType": "application"}),
			n("lst", "elbv2:listener", "HTTPS:443", nil),
			n("rule", "elbv2:rule", "#1 path /api/*", map[string]any{"conditions": "path-pattern /api/*"}),
			n("tg", "elbv2:target-group", "shop-api", map[string]any{"healthy": float64(1), "registered": float64(2)}),
			n("svc", "ecs:service", "shop-api", map[string]any{"launchType": "FARGATE", "running": 2, "desired": 2}),
			n("task", "ecs:task", "t1", nil),
			n("td", "ecs:task-definition", "shop-api:3", nil),
			n("role", "iam:role", "shop-api-task", nil),
			n("bucket", "s3:bucket", "shop-media", nil),
			n("db", "rds:instance", "shop-db", map[string]any{"engine": "postgres"}),
			n("vpc", "ec2:vpc", "main", map[string]any{"cidr": "10.0.0.0/16"}),
			n("sub", "ec2:subnet", "private-a", map[string]any{"public": false}),
			n("logs", "s3:bucket", "unrelated-logs", nil),
		},
		Edges: []graph.Edge{
			{From: "host:shop.example.com", To: "cf", Kind: graph.Alias},
			{From: "cf", To: "host:origin", Kind: graph.RoutesTo, Label: "/api/*"},
			{From: "host:origin", To: "lb", Kind: graph.Alias},
			{From: "internet", To: "lb", Kind: graph.ReachesSG, Label: "tcp/443"},
			{From: "lb", To: "lst", Kind: graph.Contains},
			{From: "lst", To: "rule", Kind: graph.Contains},
			{From: "rule", To: "tg", Kind: graph.RoutesTo, Label: "path-pattern /api/*"},
			{From: "tg", To: "task", Kind: graph.Targets, Label: "8080"},
			{From: "svc", To: "task", Kind: graph.Contains},
			{From: "svc", To: "td", Kind: graph.Runs},
			{From: "td", To: "role", Kind: graph.Assumes, Label: "task role"},
			{From: "role", To: "bucket", Kind: graph.CanAccess, Label: "s3:GetObject"},
			{From: "lb", To: "svc", Kind: graph.ReachesSG, Label: "tcp/8080"},
			{From: "svc", To: "db", Kind: graph.ReachesSG, Label: "tcp/5432"},
			{From: "vpc", To: "sub", Kind: graph.Contains},
			{From: "svc", To: "sub", Kind: graph.InSubnet},
			{From: "db", To: "sub", Kind: graph.InSubnet},
		},
		Flows: []graph.Flow{{Entry: "host:shop.example.com", Program: "shop", Env: "PROD", Hops: []graph.Hop{{Node: "host:shop.example.com"}, {Node: "cf"}, {Node: "lb"}, {Node: "svc"}}}},
	}
}

func edge(v *View, src, dst string) *Edge {
	for i := range v.Edges {
		if v.Edges[i].Source == src && v.Edges[i].Target == dst {
			return &v.Edges[i]
		}
	}
	return nil
}

func TestOverviewContractsPaths(t *testing.T) {
	v := Build(sample(), Options{Level: 1})
	ids := map[string]bool{}
	for _, n := range v.Nodes {
		ids[n.ID] = true
	}
	for _, want := range []string{"host:shop.example.com", "cf", "lb", "svc", "bucket", "db", "internet"} {
		if !ids[want] {
			t.Errorf("missing %s", want)
		}
	}
	for _, hidden := range []string{"rule", "tg", "task", "td", "role", "host:origin", "logs", "vpc", "sub"} {
		if ids[hidden] {
			t.Errorf("%s should be hidden at level 1", hidden)
		}
	}
	if e := edge(v, "cf", "lb"); e == nil || e.Class != "traffic" {
		t.Fatalf("cloudfront -> alb through the origin host: %+v", e)
	}
	if e := edge(v, "lb", "svc"); e == nil || e.Class != "traffic" || e.Label != "path-pattern /api/*" {
		t.Fatalf("alb -> service through rule, target group and task: %+v", e)
	}
	if e := edge(v, "svc", "bucket"); e == nil || e.Class != "access" || e.Label != "s3:GetObject" {
		t.Fatalf("service -> bucket through its task role: %+v", e)
	}
	if e := edge(v, "svc", "db"); e == nil || e.Class != "network" {
		t.Fatalf("service -> database by security groups: %+v", e)
	}
	for _, e := range v.Edges {
		if e.Source == "lb" && e.Target == "svc" && e.Class == "network" {
			t.Fatal("network edge duplicated next to the routed one")
		}
	}
}

func TestDetailedLevelGroups(t *testing.T) {
	v := Build(sample(), Options{Level: 2})
	parent := map[string]string{}
	for _, n := range v.Nodes {
		parent[n.ID] = n.Parent
	}
	if parent["svc"] != "vpc:vpc:private" || parent["db"] != "vpc:vpc:private" {
		t.Fatalf("service and database must sit in the private tier: %v", parent)
	}
	if parent["cf"] != "edge" {
		t.Fatalf("cloudfront belongs to the edge: %v", parent)
	}
	if e := edge(v, "tg", "svc"); e == nil {
		t.Fatal("target group -> service expected at level 2")
	}
}

func TestProgramScope(t *testing.T) {
	s := sample()
	s.Nodes[len(s.Nodes)-1].Program = "other"
	v := Build(s, Options{Level: 1, Scope: Scope{Kind: "program", Program: "shop"}})
	for _, n := range v.Nodes {
		if n.ID == "logs" {
			t.Fatal("resource of another program in scope")
		}
	}
}

func TestSearch(t *testing.T) {
	hits := Search(sample(), "SHOP", 20)
	if len(hits) == 0 || hits[0].Name != "shop" {
		t.Fatalf("exact name first: %+v", hits)
	}
	if len(Search(sample(), "  ", 20)) != 0 {
		t.Fatal("empty query must find nothing")
	}
	if hits := Search(sample(), "shop", 2); len(hits) != 2 {
		t.Fatalf("limit not applied: %d", len(hits))
	}
}

// TestRealScan prints view sizes for a real scan file (AA_SCAN_FILE), skipped otherwise.
func TestRealScan(t *testing.T) {
	path := os.Getenv("AA_SCAN_FILE")
	if path == "" {
		t.Skip("set AA_SCAN_FILE")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	s := &graph.Scan{}
	if err := json.Unmarshal(b, s); err != nil {
		t.Fatal(err)
	}
	for _, sc := range []Scope{{Kind: "all"}, {Kind: "program", Program: os.Getenv("AA_PROGRAM")}} {
		for level := 1; level <= 3; level++ {
			v := Build(s, Options{Level: level, Scope: sc})
			classes := map[string]int{}
			for _, e := range v.Edges {
				classes[e.Class]++
			}
			t.Logf("scope=%s/%s level=%d nodes=%d groups=%d edges=%d %v truncated=%v", sc.Kind, sc.Program, level, len(v.Nodes), len(v.Groups), len(v.Edges), classes, v.Truncated)
		}
	}
	o := BuildOutline(s)
	t.Logf("outline: %d programs, %d entries, %d vpcs, %d tags", len(o.Programs), len(o.Entries), len(o.VPCs), len(o.Tags))
}
