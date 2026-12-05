package diff

import (
	"testing"
	"time"

	"archanalyser/internal/analyze"
	"archanalyser/internal/graph"
)

func node(id, typ, name, program, env string, props map[string]any) *graph.Node {
	return &graph.Node{ID: id, Type: typ, Name: name, Program: program, Env: env, Props: props}
}

func TestScans(t *testing.T) {
	a := &graph.Scan{StartedAt: time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC),
		Nodes: []*graph.Node{
			node("svc", "ecs:service", "shop-api", "shop", "PROD", map[string]any{"launchType": "FARGATE", "running": 2.0, "cpu": "256", "runningTasks": 2.0}),
			node("old", "s3:bucket", "shop-old", "shop", "PROD", nil),
			node("db", "rds:instance", "shop-db", "shop", "PROD", map[string]any{"engine": "postgres", "version": "15"}),
			node("cert", "acm:certificate", "shop.example.com", "shop", "PROD", nil),
			node("task-1", "ecs:task", "1", "shop", "PROD", nil),
		},
		Edges: []graph.Edge{{From: "svc", To: "old", Kind: graph.CanAccess}, {From: "svc", To: "task-1", Kind: graph.CanAccess}},
		Findings: []graph.Finding{{Check: "database-public", Severity: "high", Resource: "db", Detail: "x"},
			{Check: "certificate-expiring", Severity: "low", Resource: "cert", Detail: "Expires in 10 day(s)"}},
	}
	b := &graph.Scan{StartedAt: time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC),
		Nodes: []*graph.Node{
			node("svc", "ecs:service", "shop-api", "shop", "PROD", map[string]any{"launchType": "FARGATE", "running": 4.0, "cpu": "512", "runningTasks": 4.0}),
			node("new", "s3:bucket", "shop-media", "shop", "PROD", nil),
			node("db", "rds:instance", "shop-db", "shop", "PROD", map[string]any{"engine": "postgres", "version": "15"}),
			node("cert", "acm:certificate", "shop.example.com", "shop", "PROD", nil),
			node("task-2", "ecs:task", "2", "shop", "PROD", nil),
		},
		Edges: []graph.Edge{{From: "svc", To: "new", Kind: graph.CanAccess}, {From: "svc", To: "task-2", Kind: graph.CanAccess}},
		Findings: []graph.Finding{{Check: "no-waf", Severity: "medium", Resource: "svc", Detail: "y"},
			{Check: "certificate-expiring", Severity: "low", Resource: "cert", Detail: "Expires in 9 day(s)"}},
	}
	r := Scans(a, b, nil)
	if len(r.Added) != 1 || r.Added[0].B != "new" || len(r.Removed) != 1 || r.Removed[0].A != "old" || r.Same != 2 {
		t.Fatalf("added %v removed %v same %d", r.Added, r.Removed, r.Same)
	}
	if len(r.Changed) != 1 || len(r.Changed[0].Changes) != 1 || r.Changed[0].Changes[0].Key != "cpu" {
		t.Fatalf("only cpu must change (running is volatile): %+v", r.Changed)
	}
	if len(r.Changed[0].Links) != 2 || r.Changed[0].Links[0] != "+ can-access new" || r.Changed[0].Links[1] != "- can-access old" {
		t.Fatalf("links (tasks ignored): %v", r.Changed[0].Links)
	}
	if len(r.New) != 1 || len(r.Resolved) != 1 || r.Names["new"] != "shop-media" {
		t.Fatalf("findings (day counts ignored) new %v resolved %v names %v", r.New, r.Resolved, r.Names)
	}
}

func TestEnvs(t *testing.T) {
	s := &graph.Scan{Nodes: []*graph.Node{
		node("a1", "ecs:service", "shop-int-api", "shop", "INT", map[string]any{"launchType": "FARGATE", "desired": 1.0, "clusterArn": "arn:int", "image": "repo/shop-int-api:1.2",
			"webAcl": "arn:aws:wafv2:us-east-1:111111111111:global/webacl/shop-int-acl/f25a267e-61ef-45b6", "securityGroups": []any{"sg-0123456789abcdef0"}}),
		node("b1", "ecs:service", "shop-prod-api", "shop", "PROD", map[string]any{"launchType": "FARGATE", "desired": 3.0, "clusterArn": "arn:prod", "image": "repo/shop-prod-api:1.2",
			"webAcl": "arn:aws:wafv2:us-east-1:111111111111:global/webacl/shop-prod-acl/4e8c4a66-3938-4168", "securityGroups": []any{"sg-0fedcba9876543210"}}),
		node("a2", "rds:instance", "shop-int-db", "shop", "INT", map[string]any{"multiAz": false}),
		node("b2", "rds:instance", "shop-prod-db", "shop", "PROD", map[string]any{"multiAz": true}),
		node("b3", "wafv2:web-acl", "shop-prod-waf", "shop", "PROD", nil),
		node("a4", "sqs:queue", "shop-int-debug", "shop", "INT", nil),
		node("x", "s3:bucket", "other-prod", "other", "PROD", nil),
	}, Edges: []graph.Edge{
		{From: "a1", To: "a2", Kind: graph.ReachesSG},
		{From: "b1", To: "b2", Kind: graph.ReachesSG},
		{From: "b1", To: "x", Kind: graph.CanAccess},
	}}
	r := Envs(s, "shop", "INT", "PROD", nil)
	if len(r.Added) != 1 || r.Added[0].Name != "shop-prod-waf" || len(r.Removed) != 1 || r.Removed[0].Name != "shop-int-debug" {
		t.Fatalf("added %v removed %v", r.Added, r.Removed)
	}
	byName := map[string]Item{}
	for _, it := range r.Changed {
		byName[it.Name] = it
	}
	api := byName["shop-int-api"]
	if len(api.Changes) != 1 || api.Changes[0].Key != "desired" || api.Changes[0].A != "1" || api.Changes[0].B != "3" {
		t.Fatalf("api changes (identifiers and env words must be ignored): %+v", api.Changes)
	}
	if len(api.Links) != 1 || api.Links[0] != "+ can-access s3:bucket other-{env}" {
		t.Fatalf("api links: %v", api.Links)
	}
	if db := byName["shop-int-db"]; len(db.Changes) != 1 || db.Changes[0].Key != "multiAz" {
		t.Fatalf("db changes: %+v", db.Changes)
	}
}

func TestEnvKey(t *testing.T) {
	ew := analyze.EnvWord
	if envKey("Shop-INT-api.int", "INT", ew) != "shop-{env}-api.{env}" || envKey("interface-int2", "INT", ew) != "interface-{env}" {
		t.Fatalf("%q %q", envKey("Shop-INT-api.int", "INT", ew), envKey("interface-int2", "INT", ew))
	}
	// custom vocabulary: "homol" stands for an environment named HML
	cl := analyze.NewClassifier(&analyze.Conventions{Envs: []analyze.EnvDef{{Name: "HML", Aliases: []string{"homol"}}, {Name: "PROD", Aliases: []string{"prd"}}}}, "")
	if got := envKey("shop-homol-api", "HML", cl.EnvWord); got != "shop-{env}-api" {
		t.Fatalf("custom: %q", got)
	}
}
