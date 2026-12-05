package analyze

import (
	"testing"

	"archanalyser/internal/graph"
)

func pathScan() *graph.Scan {
	n := func(id, typ string, props map[string]any) *graph.Node {
		return &graph.Node{ID: id, Type: typ, Name: id, Props: props}
	}
	e := func(from, to, kind, label string) graph.Edge {
		return graph.Edge{From: from, To: to, Kind: kind, Label: label}
	}
	acl := func(entries ...map[string]any) map[string]any { return map[string]any{"entries": entries} }
	entry := func(rule int, egress bool, action, ports, cidr string) map[string]any {
		return map[string]any{"rule": float64(rule), "egress": egress, "action": action, "ports": ports, "cidr": cidr}
	}
	return &graph.Scan{
		Nodes: []*graph.Node{
			n("a1", "ec2:subnet", map[string]any{"cidr": "10.0.1.0/24", "vpcId": "vpc-a"}),
			n("a2", "ec2:subnet", map[string]any{"cidr": "10.0.2.0/24", "vpcId": "vpc-a"}),
			n("b1", "ec2:subnet", map[string]any{"cidr": "10.1.1.0/24", "vpcId": "vpc-b"}),
			n("rt-a", "ec2:route-table", map[string]any{"routes": []any{
				map[string]any{"destination": "10.0.0.0/16", "target": "local", "state": "active"},
				map[string]any{"destination": "10.1.0.0/16", "target": "pcx-1", "state": "active"},
				map[string]any{"destination": "0.0.0.0/0", "target": "nat-1", "state": "active"},
			}}),
			n("rt-b", "ec2:route-table", map[string]any{"routes": []any{
				map[string]any{"destination": "10.1.0.0/16", "target": "local", "state": "active"},
				map[string]any{"destination": "10.0.0.0/16", "target": "pcx-1", "state": "active"},
			}}),
			n("arn:ec2:vpc-peering-connection/pcx-1", "ec2:vpc-peering", map[string]any{"status": "active",
				"requester": map[string]any{"vpcId": "vpc-a"}, "accepter": map[string]any{"vpcId": "vpc-b"}}),
			n("acl-a", "ec2:network-acl", acl(entry(100, false, "allow", "all", "0.0.0.0/0"), entry(100, true, "allow", "all", "0.0.0.0/0"))),
			n("acl-b", "ec2:network-acl", acl(
				entry(100, false, "allow", "tcp/5432", "10.0.0.0/16"), entry(32767, false, "deny", "all", "0.0.0.0/0"),
				entry(100, true, "allow", "tcp/1024-65535", "10.0.0.0/16"), entry(32767, true, "deny", "all", "0.0.0.0/0"))),
			n("sg-api", "ec2:security-group", map[string]any{"groupId": "sg-api", "egress": []any{map[string]any{"ports": "all", "sources": []any{"0.0.0.0/0"}}}}),
			n("sg-db", "ec2:security-group", map[string]any{"groupId": "sg-db", "egress": []any{}}),
			n("api", "ecs:service", nil), n("worker", "ecs:service", nil), n("db", "rds:instance", nil), n("bucket", "s3:bucket", nil),
		},
		Edges: []graph.Edge{
			e("rt-a", "a1", graph.AttachedTo, ""), e("rt-a", "a2", graph.AttachedTo, ""), e("rt-b", "b1", graph.AttachedTo, ""),
			e("acl-a", "a1", graph.AttachedTo, ""), e("acl-a", "a2", graph.AttachedTo, ""), e("acl-b", "b1", graph.AttachedTo, ""),
			e("api", "a1", graph.InSubnet, ""), e("worker", "a2", graph.InSubnet, ""), e("db", "b1", graph.InSubnet, ""),
			e("api", "sg-api", graph.HasSG, ""), e("worker", "sg-api", graph.HasSG, ""), e("db", "sg-db", graph.HasSG, ""),
			e("sg-api", "sg-db", graph.Allows, "tcp/5432"),
		},
	}
}

func kinds(p *Path) string {
	out := ""
	for _, s := range p.Steps {
		mark := "+"
		if !s.OK {
			mark = "-"
		}
		out += mark + s.Kind + " "
	}
	return out
}

func TestNetworkPath(t *testing.T) {
	s := pathScan()
	p := NetworkPath(s, "api", "db", "tcp", 5432)
	if !p.Reachable || kinds(p) != "+sg-out +nacl-out +route +peering +route-back +nacl-in +sg-in +return-out +return-in " || p.FromSubnet != "a1" || p.ToSubnet != "b1" {
		t.Fatalf("api -> db:5432 through the peering: %v %s %+v", p.Reachable, kinds(p), p.Steps)
	}
	if p.Steps[2].Rule != "10.1.0.0/16 → pcx-1" || p.Steps[6].Rule != "tcp/5432 ← sg-api" {
		t.Fatalf("rules: %+v", p.Steps)
	}
	// SSH: refused by the ACL of the database subnet, then by its group
	p = NetworkPath(s, "api", "db", "tcp", 22)
	if p.Reachable || kinds(p) != "+sg-out +nacl-out +route +peering +route-back -nacl-in -sg-in +return-out +return-in " || p.Steps[5].Rule != "* deny all 0.0.0.0/0" {
		t.Fatalf("api -> db:22: %s %+v", kinds(p), p.Steps)
	}
	// same VPC: no routing step; the worker's group allows nothing on 8080
	if p = NetworkPath(s, "api", "worker", "tcp", 8080); kinds(p) != "+sg-out +nacl-out +nacl-in -sg-in +return-out +return-in " {
		t.Fatalf("same VPC: %s", kinds(p))
	}
	// no way back: the database VPC does not route to the API VPC
	s.Nodes[4].Props["routes"] = []any{map[string]any{"destination": "10.1.0.0/16", "target": "local", "state": "active"}}
	if p = NetworkPath(s, "api", "db", "tcp", 5432); p.Reachable || kinds(p) != "+sg-out +nacl-out +route +peering -route-back +nacl-in +sg-in +return-out +return-in " {
		t.Fatalf("no route back: %s", kinds(p))
	}
	if p = NetworkPath(s, "api", "bucket", "tcp", 443); p.Reason != "no-subnet" || p.Reachable {
		t.Fatalf("outside a VPC: %+v", p)
	}
}

func TestCovers(t *testing.T) {
	for _, c := range []struct {
		label string
		lo    int
		hi    int
		want  bool
	}{{"all", 22, 22, true}, {"tcp", 22, 22, true}, {"tcp/all", 22, 22, true}, {"tcp/443", 443, 443, true}, {"tcp/443", 80, 80, false},
		{"udp/53", 53, 53, false}, {"tcp/1024-65535", 32768, 60999, true}, {"tcp/32768-60000", 32768, 60999, false}} {
		if got := covers(c.label, "tcp", c.lo, c.hi); got != c.want {
			t.Errorf("covers(%q, %d-%d) = %v", c.label, c.lo, c.hi, got)
		}
	}
}
