package view

import (
	"testing"

	"archanalyser/internal/graph"
)

func parents(v *View) map[string]string {
	m := map[string]string{}
	for _, n := range v.Nodes {
		m[n.ID] = n.Parent
	}
	return m
}

func TestOverviewContainersAndInternet(t *testing.T) {
	v := Build(sample(), Options{Level: 1})
	p := parents(v)
	if p["svc"] != "vpc:vpc" || p["db"] != "vpc:vpc" {
		t.Fatalf("the overview puts services in their VPC, without subnet tiers: %v", p)
	}
	if p["cf"] != "edge" || p["host:shop.example.com"] != "edge" || p["internet"] != "external" || p["bucket"] != "region:eu-central-1" {
		t.Fatalf("containers: %v", p)
	}
	e := edge(v, "internet", "edge")
	if e == nil || e.Class != "traffic" || e.Kind != "entry" || e.Count != 1 {
		t.Fatalf("one edge from the Internet to the entry points: %+v", e)
	}
	if e := edge(v, "internet", "lb"); e == nil || e.Class != "network" || e.Label != "tcp/443" {
		t.Fatalf("an open security group stays a network edge when the resource is no entry point: %+v", e)
	}
}

func TestInternetEdgeToPublicLoadBalancer(t *testing.T) {
	s := sample()
	// the load balancer is reached directly, not through CloudFront
	var edges []graph.Edge
	for _, e := range s.Edges {
		if e.To != "lb" || e.Kind != graph.Alias {
			edges = append(edges, e)
		}
	}
	s.Edges = edges
	s.Flows = append(s.Flows, graph.Flow{Entry: "lb", Hops: []graph.Hop{{Node: "lb"}, {Node: "svc"}}})
	v := Build(s, Options{Level: 1})
	if e := edge(v, "internet", "lb"); e == nil || e.Class != "traffic" || e.Label != "tcp/443" {
		t.Fatalf("the open security group edge becomes the entry traffic edge, ports kept: %+v", e)
	}
	if e := Build(sample(), Options{Level: 1}); edge(e, "internet", "lb").Class != "network" {
		t.Fatal("behind CloudFront, the load balancer gets no Internet traffic edge")
	}
}

func TestKeywordScope(t *testing.T) {
	if w := (Scope{Keywords: "  Shop-API, x ,shop-api;db"}).Words(); len(w) != 2 || w[0] != "shop-api" || w[1] != "db" {
		t.Fatalf("words: %q", w)
	}
	v := Build(sample(), Options{Level: 1, Scope: Scope{Kind: "keyword", Keywords: "shop-api"}})
	ids := parents(v)
	for _, want := range []string{"svc", "host:shop.example.com", "cf", "lb", "bucket"} {
		if _, ok := ids[want]; !ok {
			t.Errorf("%s missing: the matching service comes with its whole flow and what it reaches", want)
		}
	}
	if _, ok := ids["logs"]; ok {
		t.Error("unrelated resource in a keyword scope")
	}
	if v := Build(sample(), Options{Level: 1, Scope: Scope{Kind: "keyword", Keywords: "nothing-here"}}); len(v.Nodes) != 0 {
		t.Fatalf("no match, no node: %d", len(v.Nodes))
	}
}

func TestSeveralVPCs(t *testing.T) {
	s := sample()
	s.Nodes = append(s.Nodes, &graph.Node{ID: "vpc2", Type: "ec2:vpc", Name: "other", Region: "eu-central-1"},
		&graph.Node{ID: "sub2", Type: "ec2:subnet", Name: "other-a", Region: "eu-central-1"},
		&graph.Node{ID: "fn", Type: "lambda:function", Name: "worker", Region: "eu-central-1"})
	s.Edges = append(s.Edges, graph.Edge{From: "vpc2", To: "sub2", Kind: graph.Contains}, graph.Edge{From: "fn", To: "sub2", Kind: graph.InSubnet})
	v := Build(s, Options{Level: 1, Scope: Scope{Kind: "vpc", VPC: "vpc2, vpc"}})
	ids := parents(v)
	for _, want := range []string{"svc", "fn", "host:shop.example.com", "cf"} {
		if _, ok := ids[want]; !ok {
			t.Errorf("%s missing from two VPCs and the flows that reach them", want)
		}
	}
	if ids["fn"] != "vpc:vpc2" || ids["svc"] != "vpc:vpc" {
		t.Fatalf("each VPC is a container: %v", ids)
	}
}

func TestServicesLevelSatellites(t *testing.T) {
	s := sample()
	s.Nodes = append(s.Nodes, &graph.Node{ID: "sg", Type: "ec2:security-group", Name: "shop-api-sg", Region: "eu-central-1", Props: map[string]any{"vpcId": "vpc"}})
	s.Edges = append(s.Edges, graph.Edge{From: "svc", To: "sg", Kind: graph.HasSG}, graph.Edge{From: "internet", To: "sg", Kind: graph.Allows, Label: "tcp/8080"})
	v := Build(s, Options{Level: 2})
	if e := edge(v, "svc", "sg"); e == nil || e.Class != "network" || e.Kind != graph.HasSG {
		t.Fatalf("security group drawn next to its service: %+v", e)
	}
	if e := edge(v, "svc", "role"); e == nil || e.Class != "access" || e.Kind != graph.Assumes {
		t.Fatalf("task role drawn next to its service: %+v", e)
	}
	if e := edge(v, "role", "bucket"); e == nil || e.Class != "access" {
		t.Fatalf("what the role reaches: %+v", e)
	}
	if e := edge(v, "internet", "sg"); e == nil || e.Label != "tcp/8080" {
		t.Fatalf("ports open to the Internet on the group: %+v", e)
	}
	if p := parents(v); p["role"] != "region:eu-central-1" {
		t.Fatalf("the role sits in the region of its service: %v", p["role"])
	}
	d := NodeDetail(s, "svc")
	if len(d.Inbound) != 1 || d.Inbound[0].From != "internet" || d.Inbound[0].Ports != "tcp/8080" || d.Inbound[0].GroupName != "shop-api-sg" {
		t.Fatalf("inbound rules of the service: %+v", d.Inbound)
	}
	if v := Build(s, Options{Level: 1}); parents(v)["sg"] != "" {
		t.Fatal("the overview stays without security groups")
	}
}

func TestStubsAndOtherAccounts(t *testing.T) {
	s := sample()
	s.Accounts = []graph.Account{{ID: "111111111111"}}
	s.Nodes = append(s.Nodes,
		&graph.Node{ID: "gone", Type: "ecs:service", Name: "gone", Region: "eu-central-1", Account: "111111111111", Props: map[string]any{"stub": true}},
		&graph.Node{ID: "topic", Type: "sns:topic", Name: "partner-events", Region: "eu-west-1", Account: "999999999999", Props: map[string]any{"stub": true}})
	s.Edges = append(s.Edges, graph.Edge{From: "role", To: "topic", Kind: graph.CanAccess, Label: "sns:Publish"})
	v := Build(s, Options{Level: 1})
	p := parents(v)
	if _, ok := p["gone"]; ok {
		t.Fatal("an isolated reference to a resource that was not collected is noise")
	}
	if p["topic"] != "account:999999999999" {
		t.Fatalf("resource of another account in its own container: %v", p)
	}
	found := false
	for _, g := range v.Groups {
		found = found || g.ID == "account:999999999999" && g.Type == "account"
	}
	if !found {
		t.Fatalf("account container: %+v", v.Groups)
	}
}

func TestEscapedDNSNames(t *testing.T) {
	if got := displayName(&graph.Node{Name: `\052.example.com`}, "net:host"); got != "*.example.com" {
		t.Fatalf("Route 53 escapes decoded: %q", got)
	}
}
