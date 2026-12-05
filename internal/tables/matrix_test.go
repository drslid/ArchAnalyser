package tables

import (
	"testing"

	"archanalyser/internal/graph"
)

func TestSGMatrix(t *testing.T) {
	sg := func(id, name string) *graph.Node {
		return &graph.Node{ID: "arn:sg/" + id, Type: "ec2:security-group", Name: name, Props: map[string]any{"groupId": id}}
	}
	allows := func(from, to, ports string) graph.Edge {
		return graph.Edge{From: from, To: to, Kind: graph.Allows, Label: ports}
	}
	s := &graph.Scan{
		Nodes: []*graph.Node{
			sg("sg-lb", "shop-alb"), sg("sg-api", "shop-api"), sg("sg-db", "shop-db"), sg("sg-unused", "old"),
			{ID: "internet", Type: "net:internet", Name: "Internet"},
			{ID: "cidr:10.0.0.0/16", Type: "net:cidr", Name: "10.0.0.0/16"},
			{ID: "prefix-list:pl-1", Type: "ec2:prefix-list", Name: "cloudfront"},
			{ID: "lb", Type: "elbv2:load-balancer", Name: "lb"},
			{ID: "svc", Type: "ecs:service", Name: "api"},
			{ID: "db", Type: "rds:instance", Name: "db"},
			{ID: "eni", Type: "ec2:network-interface", Name: "eni"},
		},
		Edges: []graph.Edge{
			{From: "lb", To: "arn:sg/sg-lb", Kind: graph.HasSG},
			{From: "svc", To: "arn:sg/sg-api", Kind: graph.HasSG},
			{From: "db", To: "arn:sg/sg-db", Kind: graph.HasSG},
			{From: "eni", To: "arn:sg/sg-unused", Kind: graph.HasSG},
			allows("internet", "arn:sg/sg-lb", "tcp/443"), allows("internet", "arn:sg/sg-lb", "tcp/80"),
			allows("arn:sg/sg-lb", "arn:sg/sg-api", "tcp/8080"), allows("prefix-list:pl-1", "arn:sg/sg-api", "tcp/8080"),
			allows("arn:sg/sg-api", "arn:sg/sg-db", "tcp/5432"), allows("cidr:10.0.0.0/16", "arn:sg/sg-db", "tcp/5432"),
			allows("internet", "arn:sg/sg-unused", "tcp/22"),
		},
	}
	m := SGMatrix(s, nil)
	if len(m.Targets) != 3 {
		t.Fatalf("groups without members must be left out: %+v", m.Targets)
	}
	if m.Sources[0].Kind != "internet" || m.Sources[1].Kind != "cidr" || m.Sources[2].Kind != "prefix-list" || m.Sources[2].Name != "cloudfront" {
		t.Fatalf("rows must start with the Internet, then ranges and prefix lists: %+v", m.Sources)
	}
	cell := func(src, dst string) []string {
		for _, c := range m.Cells {
			if m.Sources[c.Source].Name == src && m.Targets[c.Target].Name == dst {
				return c.Ports
			}
		}
		return nil
	}
	if p := cell("0.0.0.0/0", "shop-alb"); len(p) != 2 || p[0] != "tcp/443" || p[1] != "tcp/80" {
		t.Fatalf("internet -> alb: %v", p)
	}
	if p := cell("shop-api", "shop-db"); len(p) != 1 || p[0] != "tcp/5432" {
		t.Fatalf("api -> db: %v", p)
	}
	scoped := SGMatrix(s, map[string]bool{"db": true})
	if len(scoped.Targets) != 1 || scoped.Targets[0].Name != "shop-db" || len(scoped.Sources) != 2 {
		t.Fatalf("scope must keep the groups of the resources in scope: %+v %+v", scoped.Targets, scoped.Sources)
	}

	// flow matrix: the members of the groups, the ports and the rule that opens them
	s.Nodes = append(s.Nodes, &graph.Node{ID: "svc2", Type: "ecs:service", Name: "worker"}, sg("sg-ext", "partner"))
	s.Edges = append(s.Edges, graph.Edge{From: "svc2", To: "arn:sg/sg-api", Kind: graph.HasSG}, allows("arn:sg/sg-ext", "arn:sg/sg-db", "tcp/5432"))
	fm := Build(s, "flow-matrix", "en", nil)
	row := func(src, dst string) map[string]string {
		for _, r := range fm.Rows {
			if r["source"] == src && r["destination"] == dst {
				return r
			}
		}
		return nil
	}
	if r := row("0.0.0.0/0", "lb"); r == nil || r["sourceType"] != "internet" || r["ports"] != "tcp/443, tcp/80" || r["via"] != "shop-alb" || r["_id"] != "lb" {
		t.Fatalf("internet -> lb: %+v", r)
	}
	if r := row("worker", "db"); r == nil || r["sourceType"] != "ecs:service" || r["via"] != "shop-db ← shop-api" {
		t.Fatalf("every member of the source group: %+v", r)
	}
	if r := row("partner", "db"); r == nil {
		t.Fatalf("a group without members here (another account) stays the source: %+v", fm.Rows)
	}
	if fm.Rows[0]["sourceType"] != "internet" || row("0.0.0.0/0", "eni") != nil || fm.Columns[4].Label != "Ports" {
		t.Fatalf("order, interfaces or labels: %+v", fm.Rows[0])
	}
	if got := Build(s, "flow-matrix", "en", map[string]bool{"lb": true}); len(got.Rows) != 3 {
		t.Fatalf("scope: the flows reaching or leaving lb, got %+v", got.Rows)
	}
}
