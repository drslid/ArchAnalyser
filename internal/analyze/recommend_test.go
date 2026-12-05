package analyze

import (
	"testing"

	"archanalyser/internal/graph"
)

func TestRecommend(t *testing.T) {
	arn := func(svc, res string) string { return "arn:aws:" + svc + ":eu-central-1:123456789012:" + res }
	nodes := []*graph.Node{
		{ID: arn("lambda", "function:shop-prod-api"), Type: "lambda:function", Name: "shop-prod-api", Region: "eu-central-1"},
		{ID: arn("lambda", "function:shop-prd-worker"), Type: "lambda:function", Name: "shop-prd-worker", Region: "eu-central-1"},
		{ID: arn("lambda", "function:shop-prod-cron"), Type: "lambda:function", Name: "shop-prod-cron", Region: "eu-central-1",
			Tags: map[string]string{"Project": "shop", "Environment": "int"}},
		{ID: arn("sqs", "shop-prod-jobs"), Type: "sqs:queue", Name: "shop-prod-jobs", Region: "eu-central-1",
			Tags: map[string]string{"project": "shop"}},
		{ID: arn("dynamodb", "table/shop-prod-orders"), Type: "dynamodb:table", Name: "shop-prod-orders", Region: "eu-west-1"},
		{ID: "arn:aws:cloudfront::123456789012:distribution/E1", Type: "cloudfront:distribution", Name: "E1"},
		{ID: arn("lambda", "function:shop-staging1-api"), Type: "lambda:function", Name: "shop-staging1-api", Region: "eu-central-1"},
		{ID: arn("lambda", "function:shop-staging2-api"), Type: "lambda:function", Name: "shop-staging2-api", Region: "eu-central-1"},
		{ID: arn("lambda", "function:shop-staging-api"), Type: "lambda:function", Name: "shop-staging-api", Region: "eu-central-1"},
		{ID: "arn:aws:lambda:eu-central-1:999999999999:function:partner-fn", Type: "lambda:function", Name: "partner-fn", Region: "eu-central-1", Props: map[string]any{"stub": true}},
	}
	s := &graph.Scan{Nodes: nodes, TagRegions: []string{"eu-central-1", "global"},
		Findings: []graph.Finding{{Check: "no-waf", Severity: "medium", Resource: "arn:aws:cloudfront::123456789012:distribution/E1"}, {Check: "database-public", Severity: "high", Resource: arn("dynamodb", "table/shop-prod-orders")}}}
	cl := NewClassifier(nil, "")
	cl.Classify(nodes, nil)
	r := cl.Recommend(s, nil)

	if !r.TagsRead || r.ProgramKey != "Project" || r.EnvKey != "Environment" {
		t.Fatalf("keys: %+v", r)
	}
	// the DynamoDB table is in a region whose tags were not read: no suggestion, counted as unknown;
	// the stub (another account) is not evaluated
	if r.Total != 9 || r.Unknown != 1 || r.WithProgram != 2 || r.WithEnv != 1 {
		t.Fatalf("counts: total %d unknown %d program %d env %d", r.Total, r.Unknown, r.WithProgram, r.WithEnv)
	}
	byName := map[string]TagSuggestion{}
	for _, sg := range r.Suggestions {
		byName[sg.Name] = sg
	}
	api := byName["shop-prod-api"]
	// "prod": the account writes its environment tags in lower case
	if nodes[0].Program != "shop" || api.Tags["Project"] != "shop" || api.Tags["Environment"] != "prod" || api.Region != "eu-central-1" {
		t.Fatalf("suggestion: %+v (program %q)", api, nodes[0].Program)
	}
	if _, ok := byName["shop-prod-cron"]; ok {
		t.Fatal("a tagged resource needs no suggestion")
	}
	if cf, ok := byName["E1"]; ok && cf.Region != "us-east-1" {
		t.Fatalf("global resources are tagged in us-east-1: %+v", cf)
	}
	var spelling, conflict, key bool
	for _, n := range r.Naming {
		if n.Kind == "spelling" && n.Env == "PROD" && n.Words["prod"] == 4 && n.Words["prd"] == 1 {
			spelling = true
		}
		if n.Kind == "conflict" && n.Name == "shop-prod-cron" && n.TagEnv == "INT" && n.NameEnv == "PROD" {
			conflict = true
		}
		if n.Kind == "tag-key" && n.Words["Project"] == 1 && n.Words["project"] == 1 && len(n.Examples) == 1 {
			key = true
		}
	}
	if !spelling || !conflict || !key {
		t.Fatalf("naming: %+v", r.Naming)
	}
	for _, n := range r.Naming {
		if n.Env == "STAGING" {
			t.Fatalf("numbered environments are not other spellings: %+v", n)
		}
	}
	if len(r.Findings) != 2 || r.Findings[0].Check != "database-public" || r.Findings[0].Resources[0].Name != "shop-prod-orders" {
		t.Fatalf("findings: %+v", r.Findings)
	}

	// scope and custom keys
	cl = NewClassifier(&Conventions{ProgramTags: []string{"app-code"}, EnvTags: []string{"stage"}}, "")
	cl.Classify(nodes, nil)
	r = cl.Recommend(s, map[string]bool{nodes[0].ID: true})
	if r.Total != 1 || r.ProgramKey != "app-code" || r.EnvKey != "stage" || len(r.Suggestions) != 1 {
		t.Fatalf("scoped: %+v", r)
	}
}
