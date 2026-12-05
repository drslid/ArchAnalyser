package analyze

import (
	"testing"

	"archanalyser/internal/graph"
)

func services(names ...string) []*graph.Node {
	var nodes []*graph.Node
	for _, n := range names {
		nodes = append(nodes, &graph.Node{ID: "svc/" + n, Type: "ecs:service", Name: n})
	}
	return nodes
}

func TestConventionsEnvironments(t *testing.T) {
	c := &Conventions{Envs: []EnvDef{{Name: "HML", Aliases: []string{"hml", "homol"}}, {Name: "PRD", Aliases: []string{"prd", "prod"}}}}
	nodes := services("acme-billing-hml-api", "acme-billing-prd-api", "acme-orders-homol-api", "acme-orders-int-api")
	cl := NewClassifier(c, "")
	cl.Classify(nodes, nil)
	for i, want := range []string{"HML", "PRD", "HML", ""} {
		if nodes[i].Env != want {
			t.Errorf("%s: env %q, want %q", nodes[i].Name, nodes[i].Env, want)
		}
	}
	if nodes[0].Program != "acme-billing" || nodes[2].Program != "acme-orders" {
		t.Errorf("programs %q %q", nodes[0].Program, nodes[2].Program)
	}
	if got := cl.Order(); len(got) != 2 || got[0] != "HML" {
		t.Errorf("order %v", got)
	}
}

func TestConventionsNoEnvsAndAccount(t *testing.T) {
	nodes := services("acme-billing-int-api", "acme-orders-int-api")
	NewClassifier(&Conventions{NoEnvs: true}, "").Classify(nodes, nil)
	// environment words stay out of program names, but no environment is set
	if nodes[0].Env != "" || nodes[0].Program != "acme-billing" {
		t.Fatalf("without environments: %q/%q", nodes[0].Program, nodes[0].Env)
	}
	nodes = services("billing-api", "orders-int-api")
	NewClassifier(nil, "PROD").Classify(nodes, nil)
	if nodes[0].Env != "PROD" || nodes[1].Env != "INT" {
		t.Fatalf("account environment: %q %q", nodes[0].Env, nodes[1].Env)
	}
}

func TestConventionsIgnoreRenamesRules(t *testing.T) {
	names := []string{"acme-billing-api", "acme-billing-worker", "acme-orders-api", "acme-orders-worker", "legacy-batch-7", "misc-thing"}
	nodes := services(names...)
	NewClassifier(nil, "").Classify(nodes, nil)
	if nodes[0].Program != "acme-billing" {
		t.Fatalf("without conventions the prefix stays: %q", nodes[0].Program)
	}
	nodes = services(names...)
	c := &Conventions{
		Ignore:  []string{"acme"},
		Renames: map[string]string{"billing": "Payments", "orders": "Payments"},
		Rules:   []Rule{{Match: "legacy-*", Program: "legacy", Env: "PROD"}, {Match: "misc", Program: "tools"}},
	}
	NewClassifier(c, "").Classify(nodes, nil)
	for i, want := range []string{"Payments", "Payments", "Payments", "Payments", "legacy", "tools"} {
		if nodes[i].Program != want {
			t.Errorf("%s: program %q, want %q", nodes[i].Name, nodes[i].Program, want)
		}
	}
	if nodes[4].Env != "PROD" {
		t.Errorf("rule environment: %q", nodes[4].Env)
	}
}

func TestFillRules(t *testing.T) {
	nodes := services("acme-billing-prd-api", "acme-billing-api")
	c := &Conventions{Rules: []Rule{
		{Match: "billing", Program: "facturation", Env: "INT", Fill: true},
		{Match: "billing-prd", Program: "billing-prod"},
	}}
	cl := NewClassifier(c, "")
	cl.Classify(nodes, nil)
	// the fill rule has nothing to complete on the first resource: the next rule applies
	if nodes[0].Program != "billing-prod" || nodes[0].Env != "PROD" {
		t.Errorf("override rule: %q %q", nodes[0].Program, nodes[0].Env)
	}
	// on the second one it only completes the missing environment
	if nodes[1].Program != "acme-billing" || nodes[1].Env != "INT" {
		t.Errorf("fill rule: %q %q", nodes[1].Program, nodes[1].Env)
	}
	if r := cl.Review(nodes); len(r.RuleHits) != 2 || r.RuleHits[0] != 1 || r.RuleHits[1] != 1 {
		t.Errorf("rule hits: %v", r.RuleHits)
	}
}

func TestReview(t *testing.T) {
	nodes := services("shop-billing-hml-api", "shop-billing-prd-api", "shop-orders-hml-api", "shop-orders-prd-api", "zz-legacy-tool", "zz-legacy-cron")
	nodes[0].Tags = map[string]string{"Environment": "hml", "Team": "pay"}
	nodes[1].Tags = map[string]string{"Environment": "prd", "Team": "pay"}
	cl := NewClassifier(nil, "")
	cl.Classify(nodes, nil)
	r := cl.Review(nodes)
	if r.Total != 6 || len(r.Programs) == 0 {
		t.Fatalf("review: %+v", r)
	}
	var hml *EnvCandidate
	for i := range r.EnvCandidates {
		if r.EnvCandidates[i].Word == "hml" {
			hml = &r.EnvCandidates[i]
		}
	}
	if hml == nil || hml.Like != "PROD" || hml.Count < 2 {
		t.Fatalf("hml not suggested as an environment: %+v", r.EnvCandidates)
	}
	var env *TagStat
	for i := range r.Tags {
		if r.Tags[i].Key == "Environment" {
			env = &r.Tags[i]
		}
	}
	if env == nil || env.Role != "env" || env.Count != 2 {
		t.Fatalf("tags: %+v", r.Tags)
	}
}

func TestValidConventions(t *testing.T) {
	for _, c := range []Conventions{
		{Envs: []EnvDef{{Name: "INT", Aliases: []string{"int"}}, {Name: "REC", Aliases: []string{"int"}}}},
		{Envs: []EnvDef{{Name: ""}}},
		{Rules: []Rule{{Match: "x"}}},
		{Rules: []Rule{{Program: "x"}}},
	} {
		if ValidConventions(&c) == "" {
			t.Errorf("accepted %+v", c)
		}
	}
	if msg := ValidConventions(&Conventions{Envs: DefaultEnvs, Rules: []Rule{{Match: "a*", Env: "PROD"}}}); msg != "" {
		t.Errorf("refused the defaults: %s", msg)
	}
}

func TestEnvTagsUnderAnyKey(t *testing.T) {
	nodes := services("billing-api", "billing-worker", "orders-api", "orders-worker")
	for i, v := range []string{"prod", "prod", "Dev", "dev"} {
		nodes[i].Tags = map[string]string{"Lifecycle": v, "Owner": "team-a"}
	}
	cl := NewClassifier(nil, "")
	cl.Classify(nodes, nil)
	for i, want := range []string{"PROD", "PROD", "DEV", "DEV"} {
		if nodes[i].Env != want {
			t.Errorf("%s: env %q, want %q", nodes[i].Name, nodes[i].Env, want)
		}
	}
	var stage *TagStat
	for _, tg := range cl.Review(nodes).Tags {
		if tg.Key == "Lifecycle" {
			stage = &tg
		}
	}
	if stage == nil || stage.Role != "env" || !stage.Auto {
		t.Errorf("review of the Lifecycle key: %+v", stage)
	}
	// keys named by the conventions are the only ones read
	nodes = services("billing-api", "billing-worker", "orders-api")
	for _, n := range nodes {
		n.Tags = map[string]string{"Lifecycle": "prod"}
	}
	NewClassifier(&Conventions{EnvTags: []string{"environment"}}, "").Classify(nodes, nil)
	if nodes[0].Env != "" {
		t.Errorf("custom keys: env %q", nodes[0].Env)
	}
}

func TestGuessAccountEnv(t *testing.T) {
	// names carry no environment: the account's alias or project name gives it
	s := &graph.Scan{Accounts: []graph.Account{{ID: "1", Alias: "acme-prd"}}, Nodes: services("billing-api", "orders-api", "orders-worker")}
	cl := NewClassifier(nil, "")
	g := Reclassify(s, cl)
	if g.Nodes[0].Env != "PROD" || cl.GuessedEnv != "PROD" || cl.GuessedFrom != "acme-prd" || cl.Review(g.Nodes).GuessedEnv != "PROD" {
		t.Errorf("alias: env %q, guessed %q from %q", g.Nodes[0].Env, cl.GuessedEnv, cl.GuessedFrom)
	}
	cl = NewClassifier(nil, "")
	cl.AccountNames = []string{"Acme Staging"}
	g = Reclassify(&graph.Scan{Nodes: services("billing-api", "orders-api")}, cl)
	if g.Nodes[1].Env != "STAGING" {
		t.Errorf("organization account name: env %q", g.Nodes[1].Env)
	}
	// names that carry environments keep theirs, and the others none
	cl = NewClassifier(nil, "")
	cl.AccountNames = []string{"Acme Production"}
	g = Reclassify(&graph.Scan{Nodes: services("billing-int-api", "billing-rec-api", "orders-api")}, cl)
	if g.Nodes[2].Env != "" || cl.GuessedEnv != "" {
		t.Errorf("shared account: env %q, guessed %q", g.Nodes[2].Env, cl.GuessedEnv)
	}
	// the environment chosen for the project wins
	cl = NewClassifier(nil, "UAT")
	cl.AccountNames = []string{"Acme Production"}
	g = Reclassify(&graph.Scan{Nodes: services("billing-api")}, cl)
	if g.Nodes[0].Env != "UAT" || cl.GuessedEnv != "" {
		t.Errorf("project env: %q, guessed %q", g.Nodes[0].Env, cl.GuessedEnv)
	}
}
