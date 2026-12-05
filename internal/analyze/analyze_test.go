package analyze

import (
	"testing"

	"archanalyser/internal/graph"
)

func TestEnvOf(t *testing.T) {
	for in, want := range map[string]string{"int": "INT", "staging1": "STAGING", "production1": "PROD", "pprod": "PPROD", "docibis": "", "v2": ""} {
		if got := EnvWord(in); got != want {
			t.Errorf("EnvWord(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestClassifyNamesAndPrefixes(t *testing.T) {
	var nodes []*graph.Node
	add := func(typ, name string) *graph.Node {
		n := &graph.Node{ID: typ + "/" + name, Type: typ, Name: name}
		nodes = append(nodes, n)
		return n
	}
	for _, app := range []string{"docibis", "studio", "core", "partner"} {
		for _, env := range []string{"int", "rec"} {
			add("ecs:service", "acme-"+app+"-"+env+"-api")
		}
	}
	bucket := add("s3:bucket", "acme-docibis-data-int")
	secret := add("ssm:parameter", "/acme-docibis-int/database-url")
	random := add("lambda:function", "acme-templates-6isl20b8yrza")
	progs := Classify(nodes, nil)
	if nodes[0].Program != "docibis" || nodes[0].Env != "INT" {
		t.Fatalf("service classified as %q/%q", nodes[0].Program, nodes[0].Env)
	}
	if bucket.Program != "docibis" {
		t.Errorf("bucket program = %q, want docibis", bucket.Program)
	}
	if secret.Program != "docibis" {
		t.Errorf("parameter program = %q, want docibis", secret.Program)
	}
	if random.Program != "templates" {
		t.Errorf("random suffix kept: %q", random.Program)
	}
	want := map[string]bool{"docibis": true, "studio": true, "core": true, "partner": true, "templates": true}
	for _, p := range progs {
		if !want[p] {
			t.Errorf("unexpected program %q", p)
		}
	}
}

func TestMatchPattern(t *testing.T) {
	nodes := []*graph.Node{
		{ID: "arn:aws:s3:::acme-data"},
		{ID: "arn:aws:secretsmanager:eu-central-1:1:secret:db-AbCdEf"},
	}
	if got := matchPattern("arn:aws:s3:::acme-data/*", nodes); len(got) != 1 || got[0] != "arn:aws:s3:::acme-data" {
		t.Errorf("object ARN not mapped to its bucket: %v", got)
	}
	if got := matchPattern("arn:aws:secretsmanager:eu-central-1:1:secret:db-*", nodes); len(got) != 1 {
		t.Errorf("secret wildcard: %v", got)
	}
	if got := matchPattern("arn:aws:s3:::other", nodes); got[0] != "pattern:arn:aws:s3:::other" {
		t.Errorf("unknown resource should stay a pattern: %v", got)
	}
}

func TestListenerHostRules(t *testing.T) {
	lis := &graph.Node{ID: "lis", Type: "elbv2:listener"}
	r1 := &graph.Node{ID: "r1", Type: "elbv2:rule", Props: map[string]any{"conditions": "host-header app.example.com"}}
	r2 := &graph.Node{ID: "r2", Type: "elbv2:rule", Props: map[string]any{"conditions": "host-header other.example.com"}}
	byID := map[string]*graph.Node{"lis": lis, "r1": r1, "r2": r2}
	edges := []graph.Edge{{From: "lis", To: "r1", Kind: graph.Contains}, {From: "lis", To: "r2", Kind: graph.Contains}, {From: "lis", To: "tg-default", Kind: graph.RoutesTo}}
	next := nextHops(lis, edges, "app.example.com", byID)
	if len(next) != 1 || next[0].To != "r1" {
		t.Fatalf("host routing: %+v", next)
	}
	if next := nextHops(lis, edges, "", byID); len(next) != 3 {
		t.Fatalf("without a host every rule and the default apply: %+v", next)
	}
}
