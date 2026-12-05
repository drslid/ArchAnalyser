package analyze

import (
	"fmt"
	"strings"
	"testing"

	"archanalyser/internal/graph"
)

func c4Fixture() (*graph.Scan, map[string]bool) {
	const acc = "111111111111"
	arn := func(svc, res string) string { return "arn:aws:" + svc + ":eu-west-1:" + acc + ":" + res }
	n := func(id, typ, name, program string, props map[string]any) *graph.Node {
		return &graph.Node{ID: id, Type: typ, Name: name, Region: "eu-west-1", Account: acc, Program: program, Env: "PROD", Props: props}
	}
	e := func(from, to, kind, label string) graph.Edge {
		return graph.Edge{From: from, To: to, Kind: kind, Label: label}
	}

	lb, listener, tg := arn("elasticloadbalancing", "loadbalancer/app/shop-alb/1"), arn("elasticloadbalancing", "listener/1"), arn("elasticloadbalancing", "targetgroup/shop/2")
	svc, td, role := arn("ecs", "service/c/shop-api"), arn("ecs", "task-definition/shop-api:1"), arn("iam", "role/shop-api")
	db, crmDB, crmSvc := arn("rds", "db:shop-db"), arn("rds", "db:crm-db"), arn("ecs", "service/c/crm-api")
	bucket, key, secret := arn("s3", "shop-assets"), arn("kms", "key/1"), arn("secretsmanager", "secret:shop")
	queue, fn := arn("sqs", "shop-orders"), arn("lambda", "function:shop-worker")
	partner := "arn:aws:s3:::partner-bucket"
	subnetA, subnetB := arn("ec2", "subnet/a"), arn("ec2", "subnet/b")

	nodes := []*graph.Node{
		{ID: "internet", Type: "net:internet", Name: "Internet"},
		n("host", "net:host", "shop.example.com", "shop", nil),
		n(lb, "elbv2:load-balancer", "shop-alb", "shop", map[string]any{"scheme": "internet-facing", "lbType": "application"}),
		n(listener, "elbv2:listener", "443", "shop", nil),
		n(tg, "elbv2:target-group", "shop", "shop", nil),
		n(svc, "ecs:service", "shop-api", "shop", map[string]any{"launchType": "FARGATE", "desired": float64(2)}),
		n(arn("ecs", "task/c/t1"), "ecs:task", "t1", "shop", map[string]any{"az": "eu-west-1a", "status": "RUNNING"}),
		n(arn("ecs", "task/c/t2"), "ecs:task", "t2", "shop", map[string]any{"az": "eu-west-1b", "status": "RUNNING"}),
		n(td, "ecs:task-definition", "shop-api:1", "shop", nil),
		n(role, "iam:role", "shop-api", "shop", nil),
		n(db, "rds:instance", "shop-db", "shop", map[string]any{"engine": "postgres"}),
		n(bucket, "s3:bucket", "shop-assets", "shop", nil),
		n(key, "kms:key", "shop-key", "", nil), // no program: a shared resource the scope reaches
		n(secret, "secretsmanager:secret", "shop-secret", "shop", nil),
		n(queue, "sqs:queue", "shop-orders", "shop", nil),
		n(fn, "lambda:function", "shop-worker", "shop", map[string]any{"runtime": "python3.12"}),
		n(crmSvc, "ecs:service", "crm-api", "crm", nil),
		n(crmDB, "rds:instance", "crm-db", "crm", map[string]any{"engine": "mysql"}),
		n(arn("sqs", "unrelated"), "sqs:queue", "unrelated", "", nil),
		n(subnetA, "ec2:subnet", "a", "shop", map[string]any{"az": "eu-west-1a"}),
		n(subnetB, "ec2:subnet", "b", "shop", map[string]any{"az": "eu-west-1b"}),
		{ID: partner, Type: "s3:bucket", Name: "partner-bucket", Account: "999999999999", Props: map[string]any{"stub": true}},
	}
	edges := []graph.Edge{
		e("internet", lb, graph.ReachesSG, "tcp/443"),
		e("host", lb, graph.Alias, ""),
		e(lb, listener, graph.Contains, ""),
		e(listener, tg, graph.RoutesTo, ""),
		e(tg, svc, graph.Targets, "8080"),
		e(svc, arn("ecs", "task/c/t1"), graph.Contains, ""),
		e(svc, arn("ecs", "task/c/t2"), graph.Contains, ""),
		e(svc, td, graph.Runs, ""),
		e(td, role, graph.Assumes, "task role"),
		e(td, role, graph.Assumes, "execution role"),
		e(role, bucket, graph.CanAccess, "s3:GetObject"),
		e(role, partner, graph.CanAccess, "s3:PutObject"),
		e(role, "pattern:arn:aws:logs:*", graph.CanAccess, "logs:*"),
		e(td, secret, graph.SecretRef, "DB_PASSWORD"),
		e(svc, db, graph.ReachesSG, "tcp/5432"),
		e(svc, crmDB, graph.ReachesSG, "tcp/3306"),
		e(crmSvc, db, graph.ReachesSG, "tcp/5432"),
		e(bucket, key, graph.EncryptBy, ""),
		e(queue, fn, graph.Triggers, "event source"),
		e(svc, subnetA, graph.InSubnet, ""),
	}
	nodes = append(nodes, &graph.Node{ID: "pattern:arn:aws:logs:*", Type: "aws:external", Name: "arn:aws:logs:*"})
	// many functions of one family: merged into one element
	for i := range 10 {
		id := arn("lambda", fmt.Sprintf("function:shop-jobs-%02d", i))
		nodes = append(nodes, n(id, "lambda:function", fmt.Sprintf("shop-jobs-%02d", i), "shop", map[string]any{"runtime": "nodejs20.x"}))
	}
	// more resources than the listing keeps
	for i := range 30 {
		id := arn("s3", fmt.Sprintf("logs-%03d", i))
		nodes = append(nodes, n(id, "s3:bucket", fmt.Sprintf("logs-%03d", i), "shop", nil))
	}
	scan := &graph.Scan{
		Accounts: []graph.Account{{ID: acc}},
		Nodes:    nodes,
		Edges:    edges,
		Flows:    []graph.Flow{{Entry: "host", Program: "shop", Hops: []graph.Hop{{Node: "host"}, {Node: lb, Via: graph.Alias}, {Node: svc}}}},
	}
	scope := map[string]bool{}
	for _, x := range nodes {
		if x.Program == "shop" {
			scope[x.ID] = true
		}
	}
	return scan, scope
}

func c4Element(t *testing.T, m *C4Model, name string) C4Element {
	t.Helper()
	for _, e := range m.Elements {
		if e.Name == name {
			return e
		}
	}
	t.Fatalf("no element %q in %v", name, c4Names(m))
	return C4Element{}
}

func c4Names(m *C4Model) []string {
	var out []string
	for _, e := range m.Elements {
		out = append(out, e.Name)
	}
	return out
}

func c4Rel(m *C4Model, from, to, kind string) *C4Relation {
	id := func(name string) string {
		for _, e := range m.Elements {
			if e.Name == name {
				return e.ID
			}
		}
		return ""
	}
	for i, r := range m.Relations {
		if r.From == id(from) && r.To == id(to) && r.Kind == kind {
			return &m.Relations[i]
		}
	}
	return nil
}

func TestC4Containers(t *testing.T) {
	scan, scope := c4Fixture()
	m := C4(scan, scope, 2, "shop")

	svc := c4Element(t, m, "shop-api")
	if svc.Role != C4Compute || svc.Technology != "ECS service · FARGATE" || svc.AZs != 2 || len(svc.Regions) != 1 {
		t.Errorf("service: %+v", svc)
	}
	if !strings.Contains(svc.Description, "2 availability zones") {
		t.Errorf("description: %q", svc.Description)
	}
	if e := c4Element(t, m, "shop-db"); e.Role != C4Data || e.Technology != "RDS · postgres" {
		t.Errorf("database: %+v", e)
	}
	if e := c4Element(t, m, "shop-worker"); e.Technology != "Lambda · python3.12" {
		t.Errorf("function: %+v", e)
	}
	// the siblings of a family are merged; the listing is bounded and counted
	jobs := c4Element(t, m, "shop-jobs-*")
	if jobs.Count != 10 || len(jobs.Resources) != 10 || jobs.Technology != "Lambda · nodejs20.x" {
		t.Errorf("merged functions: %+v", jobs)
	}
	logs := c4Element(t, m, "logs-*")
	if logs.Count != 30 || len(logs.Resources) != c4MaxResources || logs.More != 5 {
		t.Errorf("merged buckets: count %d, listed %d, more %d", logs.Count, len(logs.Resources), logs.More)
	}
	// plumbing is not drawn, a shared resource without program that the scope reaches is added
	for _, hidden := range []string{"shop-api:1", "t1", "shop", "443", "unrelated", "partner-bucket"} {
		for _, name := range c4Names(m) {
			if name == hidden {
				t.Errorf("%q is plumbing or outside of the scope but has an element", hidden)
			}
		}
	}
	if key := c4Element(t, m, "shop-key"); key.Role != C4Identity {
		t.Errorf("key: %+v", key)
	}

	for _, r := range []struct{ from, to, kind, label string }{
		{"shop-alb", "shop-api", "traffic", ":8080"},
		{"shop.example.com", "shop-alb", "traffic", ""},
		{"shop-api", "shop-db", "network", "tcp/5432"},
		{"shop-api", "shop-assets", "access", ""},
		{"shop-api", "shop-secret", "secret", ""},
		{"shop-orders", "shop-worker", "event", ""},
		{"shop-assets", "shop-key", "encryption", ""},
		{"Internet users", "shop-alb", "network", "tcp/443"},
		{"Internet users", "shop.example.com", "traffic", ""},
		{"shop-api", "AWS account 999999999999", "access", ""},
		{"shop-api", "crm · PROD", "network", "tcp/3306"},
		{"crm · PROD", "shop-db", "network", "tcp/5432"},
	} {
		got := c4Rel(m, r.from, r.to, r.kind)
		if got == nil || got.Label != r.label || got.Count != 1 {
			t.Errorf("%s -> %s (%s): %+v", r.from, r.to, r.kind, got)
		}
	}
	if c4Rel(m, "shop-api", "shop-api", "access") != nil || len(m.Relations) != 12 {
		t.Errorf("relations: %+v", m.Relations)
	}
	if m.Resources == 0 || m.Shown == 0 || m.Shown >= m.Resources {
		t.Errorf("counts: %d resources, %d shown", m.Resources, m.Shown)
	}
	for _, e := range m.Elements {
		for _, r := range m.Relations {
			if r.From == e.ID || r.To == e.ID {
				goto linked
			}
		}
		if e.Kind == C4External {
			t.Errorf("external element without relation: %s", e.Name)
		}
	linked:
	}

	text := C4Mermaid(m)
	for _, want := range []string{"C4Container\n", "System_Boundary(boundary, \"shop\")", "ContainerDb(", "ContainerQueue(", "Person(", "System_Ext(", `Rel(`, `"network", "tcp/5432"`, "shop-jobs-* (x10)"} {
		if !strings.Contains(text, want) {
			t.Errorf("Mermaid without %q:\n%s", want, text)
		}
	}
}

func TestC4Context(t *testing.T) {
	scan, scope := c4Fixture()
	m := C4(scan, scope, 1, `shop "PROD"`)

	sys := c4Element(t, m, `shop "PROD"`)
	if sys.Kind != C4System || sys.Counts[C4Entry] != 2 || sys.Counts[C4Compute] != 12 || sys.Counts[C4Data] != 32 {
		t.Errorf("system: %+v", sys)
	}
	for _, name := range []string{"Internet users", "Amazon S3", "Amazon RDS", "Amazon SQS", "AWS KMS", "AWS Secrets Manager", "crm · PROD", "AWS account 999999999999"} {
		c4Element(t, m, name)
	}
	if e := c4Element(t, m, "Amazon S3"); e.Kind != C4Service || e.Count != 31 || e.Technology != "S3 bucket" {
		t.Errorf("S3: %+v", e)
	}
	for _, r := range []struct{ from, to, kind string }{
		{"Internet users", `shop "PROD"`, "network"},
		{`shop "PROD"`, "Amazon RDS", "network"},
		{`shop "PROD"`, "Amazon S3", "access"},
		{`shop "PROD"`, "crm · PROD", "network"},
		{"crm · PROD", "Amazon RDS", "network"},
		{`shop "PROD"`, "AWS account 999999999999", "access"},
		{"Amazon SQS", `shop "PROD"`, "event"},
	} {
		if c4Rel(m, r.from, r.to, r.kind) == nil {
			t.Errorf("no %s relation %s -> %s in %+v", r.kind, r.from, r.to, m.Relations)
		}
	}
	if text := C4Mermaid(m); !strings.HasPrefix(text, "C4Context\n  title System context: shop 'PROD'\n") || strings.Contains(text, "System_Boundary") {
		t.Errorf("Mermaid:\n%s", text)
	}
}

func TestC4WholeScan(t *testing.T) {
	scan, _ := c4Fixture()
	m := C4(scan, nil, 2, "all")
	if c4Rel(m, "shop-api", "AWS account 999999999999", "access") == nil {
		t.Errorf("the other account is not an external element: %v", c4Names(m))
	}
	for _, e := range m.Elements {
		if e.Name == "partner-bucket" {
			t.Error("a resource of another account is a container")
		}
	}
	// without any scope, the programs are all part of the system
	if c4Rel(m, "crm-api", "shop-db", "network") == nil {
		t.Errorf("relations: %+v", m.Relations)
	}
	empty := C4(&graph.Scan{}, nil, 1, "none")
	if len(empty.Elements) != 1 || empty.Elements[0].Kind != C4System || len(empty.Relations) != 0 {
		t.Errorf("empty scan: %+v", empty)
	}
}
