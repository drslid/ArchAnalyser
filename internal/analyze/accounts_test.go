package analyze

import (
	"encoding/json"
	"testing"
	"time"

	"archanalyser/internal/graph"
)

func accountScan(id, alias string, at time.Time, nodes []*graph.Node, edges []graph.Edge, findings ...graph.Finding) *graph.Scan {
	return &graph.Scan{
		FinishedAt: at,
		Accounts:   []graph.Account{{ID: id, Alias: alias, Regions: []string{"eu-west-3", "eu-central-1"}}},
		Nodes:      nodes, Edges: edges, Findings: findings,
	}
}

func accountOf(t *testing.T, m *AccountsMap, id string) AccountNode {
	t.Helper()
	for _, a := range m.Accounts {
		if a.ID == id {
			return a
		}
	}
	t.Fatalf("account %s not in the map: %+v", id, m.Accounts)
	return AccountNode{}
}

func linkOf(m *AccountsMap, from, to string) *AccountLink {
	for i, l := range m.Links {
		if l.From == from && l.To == to {
			return &m.Links[i]
		}
	}
	return nil
}

func TestAccounts(t *testing.T) {
	t0 := time.Date(2026, 1, 2, 3, 0, 0, 0, time.UTC)
	const shop, data, ext, idle = "111111111111", "222222222222", "333333333333", "444444444444"
	fn := "arn:aws:lambda:eu-west-3:" + shop + ":function:api"
	svc := "arn:aws:ecs:eu-west-3:" + shop + ":service/shop"
	roleData := "arn:aws:iam::" + data + ":role/reader"
	bucket := "arn:aws:s3:::logs" // no account in an S3 ARN: never foreign
	topicExt := "arn:aws:sns:eu-west-3:" + ext + ":alerts"
	keyShop := "arn:aws:kms:eu-west-3:" + shop + ":key/k"
	stub := func(id, typ, name string) *graph.Node {
		return &graph.Node{ID: id, Type: typ, Name: name, Props: map[string]any{"stub": true}}
	}
	shopScan := accountScan(shop, "shop-prod", t0, []*graph.Node{
		{ID: fn, Type: "lambda:function", Name: "api", Account: shop},
		{ID: svc, Type: "ecs:service", Name: "shop", Account: shop},
		{ID: "account:" + shop, Type: "aws:account", Name: "shop-prod", Account: shop},
		{ID: roleData, Type: "iam:role", Name: "reader", Account: data, Props: map[string]any{"stub": true}},
		stub(topicExt, "sns:topic", "alerts"),
		stub(bucket, "s3:bucket", "logs"),
		{ID: "net:internet", Type: "net:internet", Name: "Internet"},
	}, []graph.Edge{
		{From: fn, To: roleData, Kind: graph.Assumes},
		{From: svc, To: roleData, Kind: graph.CanAccess, Label: "s3:GetObject"},
		{From: fn, To: topicExt, Kind: graph.Triggers},
		{From: fn, To: bucket, Kind: graph.LogsTo},
		{From: "net:internet", To: fn, Kind: graph.RoutesTo},
		{From: fn, To: svc, Kind: graph.Triggers}, // same account
	}, graph.Finding{Severity: "high"}, graph.Finding{Severity: "low"}, graph.Finding{Severity: "low"})
	dataScan := accountScan(data, "", t0, []*graph.Node{
		{ID: "db", Type: "rds:instance", Name: "db", Account: data},
		stub(keyShop, "kms:key", "k"),
	}, []graph.Edge{{From: "db", To: keyShop, Kind: graph.EncryptBy}})
	older := accountScan(data, "old-alias", t0.Add(-time.Hour), []*graph.Node{{ID: "x", Type: "ec2:instance", Account: data}, {ID: "y", Type: "ec2:instance", Account: data}}, nil)

	in := []AccountScan{
		{ProjectID: "p3", ProjectName: "Data bis", Env: "PROD", Scan: older},
		{ProjectID: "p2", ProjectName: "Data", Scan: dataScan},
		{ProjectID: "p1", ProjectName: "Shop", Env: "PROD", Scan: shopScan},
		{ProjectID: "p4", ProjectName: "Idle", Account: idle},
		{ProjectID: "p5", ProjectName: "Never scanned"},
		{ProjectID: "p6", ProjectName: "Empty", Scan: &graph.Scan{}},
	}
	m := Accounts(in)

	if len(m.Accounts) != 4 {
		t.Fatalf("accounts: %+v", m.Accounts)
	}
	s := accountOf(t, m, shop)
	if !s.InSpace || !s.Scanned || s.Name != "shop-prod" || s.Resources != 2 || s.Findings.High != 1 || s.Findings.Low != 2 || len(s.Regions) != 2 || s.Regions[0] != "eu-central-1" || s.LastScan == nil {
		t.Errorf("shop: %+v", s)
	}
	d := accountOf(t, m, data)
	if len(d.Projects) != 2 || d.Projects[0].Name != "Data" || d.Resources != 1 || d.Alias != "" {
		t.Errorf("an account scanned twice is merged and described by its newest scan: %+v", d)
	}
	if e := accountOf(t, m, ext); e.InSpace || e.Scanned || len(e.Projects) != 0 || e.LinksIn != 1 {
		t.Errorf("referenced account: %+v", e)
	}
	if i := accountOf(t, m, idle); !i.InSpace || i.Scanned || i.Name != "Idle" || len(i.Projects) != 1 || i.Projects[0].Scanned {
		t.Errorf("account of a project that was never scanned: %+v", i)
	}
	if len(m.Unscanned) != 3 || m.Unscanned[0].Name != "Empty" {
		t.Errorf("unscanned: %+v", m.Unscanned)
	}

	l := linkOf(m, shop, data)
	if l == nil || l.Count != 2 || l.Kinds[RelAccess] != 2 || len(l.Examples) != 2 {
		t.Fatalf("shop -> data: %+v", l)
	}
	if ex := l.Examples[0]; ex.Kind != graph.Assumes || ex.SourceName != "api" || ex.TargetName != "reader" {
		t.Errorf("example: %+v", ex)
	}
	if l := linkOf(m, shop, ext); l == nil || l.Count != 1 || l.Kinds[RelEvent] != 1 {
		t.Errorf("shop -> external: %+v", l)
	}
	if l := linkOf(m, data, shop); l == nil || l.Count != 1 || l.Kinds[RelConfig] != 1 {
		t.Errorf("data -> shop: %+v", l)
	}
	if len(m.Links) != 3 {
		t.Errorf("links: %+v", m.Links)
	}
	if s.LinksOut != 3 || s.LinksIn != 1 {
		t.Errorf("shop relations out/in: %d/%d", s.LinksOut, s.LinksIn)
	}
	if m.Accounts[len(m.Accounts)-1].ID != ext {
		t.Errorf("accounts of the space come first: %+v", m.Accounts)
	}

	a, _ := json.Marshal(m)
	for i := 1; i < len(in); i++ {
		shuffled := append(append([]AccountScan(nil), in[i:]...), in[:i]...)
		if b, _ := json.Marshal(Accounts(shuffled)); string(a) != string(b) {
			t.Fatalf("the map depends on the order of the projects:\n%s\n%s", a, b)
		}
	}
}

func TestAccountsEdgeCases(t *testing.T) {
	if m := Accounts(nil); len(m.Accounts) != 0 || len(m.Links) != 0 || len(m.Unscanned) != 0 || m.Accounts == nil || m.Links == nil {
		t.Errorf("empty space: %+v", m)
	}
	const own, other = "111111111111", "999999999999"
	// a scan without foreign references has no link
	solo := accountScan(own, "solo", time.Time{}, []*graph.Node{{ID: "a", Account: own}, {ID: "b", Account: own}}, []graph.Edge{{From: "a", To: "b", Kind: graph.RoutesTo}})
	m := Accounts([]AccountScan{{ProjectID: "p", ProjectName: "Solo", Scan: solo}})
	if len(m.Accounts) != 1 || len(m.Links) != 0 || m.Accounts[0].LastScan != nil {
		t.Errorf("solo: %+v", m)
	}
	// a stub of another account that no relation reaches is still a reference
	lone := &graph.Node{ID: "arn:aws:sqs:eu-west-3:" + other + ":q", Type: "sqs:queue", Name: "q", Account: other, Props: map[string]any{"stub": true}}
	solo.Nodes = append(solo.Nodes, lone)
	m = Accounts([]AccountScan{{ProjectID: "p", ProjectName: "Solo", Scan: solo}})
	if l := linkOf(m, own, other); l == nil || l.Count != 1 || l.Examples[0].Kind != "reference" {
		t.Errorf("lone stub: %+v", m.Links)
	}
	// examples are bounded and spread over the categories
	for i := 0; i < 20; i++ {
		solo.Edges = append(solo.Edges, graph.Edge{From: "a", To: lone.ID, Kind: graph.RoutesTo, Label: string(rune('a' + i))})
	}
	solo.Edges = append(solo.Edges, graph.Edge{From: "a", To: lone.ID, Kind: graph.CanAccess})
	m = Accounts([]AccountScan{{ProjectID: "p", ProjectName: "Solo", Scan: solo}})
	l := linkOf(m, own, other)
	if l.Count != 21 || len(l.Examples) != maxLinkExamples || l.Examples[1].Category != RelAccess {
		t.Errorf("examples: %+v", l)
	}
}
