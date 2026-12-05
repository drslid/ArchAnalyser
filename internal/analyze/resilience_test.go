package analyze

import (
	"testing"

	"archanalyser/internal/graph"
)

func TestResilience(t *testing.T) {
	const reg = "eu-west-1"
	a := func(svc, res string) string { return "arn:aws:" + svc + ":" + reg + ":123456789012:" + res }
	subnet := func(id, az string) *graph.Node {
		n := &graph.Node{ID: a("ec2", "subnet/"+id), Type: "ec2:subnet", Name: id, Region: reg, Props: map[string]any{"az": az}}
		if az == "" {
			n.Props = map[string]any{}
		}
		return n
	}
	in := func(from, sub string) graph.Edge {
		return graph.Edge{From: from, To: a("ec2", "subnet/"+sub), Kind: graph.InSubnet}
	}
	has := func(from, to string) graph.Edge { return graph.Edge{From: from, To: to, Kind: graph.Contains} }

	lbTwo, lbOne, lbBlind := a("elasticloadbalancing", "loadbalancer/app/two/1"), a("elasticloadbalancing", "loadbalancer/app/one/2"), a("elasticloadbalancing", "loadbalancer/app/blind/3")
	svcSpread, svcOneAZ, svcSolo, svcNoTasks, svcBlind := a("ecs", "service/c/spread"), a("ecs", "service/c/oneaz"), a("ecs", "service/c/solo"), a("ecs", "service/c/notasks"), a("ecs", "service/c/blind")
	task := func(id, az, status string) *graph.Node {
		return &graph.Node{ID: a("ecs", "task/c/"+id), Type: "ecs:task", Name: id, Region: reg, Props: map[string]any{"az": az, "status": status}}
	}
	dbMulti, dbSingle, dbUnknown := a("rds", "db:multi"), a("rds", "db:single"), a("rds", "db:unknown")
	clWriter, clReader, clSolo, clEmpty := a("rds", "cluster:pair"), a("rds", "cluster:solo"), a("rds", "cluster:solo2"), a("rds", "cluster:empty")
	asg := a("autoscaling", "autoScalingGroup:1:autoScalingGroupName/web")
	nodes := []*graph.Node{
		subnet("a", "eu-west-1a"), subnet("b", "eu-west-1b"), subnet("x", ""),
		{ID: lbTwo, Type: "elbv2:load-balancer", Name: "two", Region: reg, Program: "shop", Env: "PROD"},
		{ID: lbOne, Type: "elbv2:load-balancer", Name: "one", Region: reg, Program: "shop", Env: "INT"},
		{ID: lbBlind, Type: "elbv2:load-balancer", Name: "blind", Region: reg},
		{ID: svcSpread, Type: "ecs:service", Name: "spread", Region: reg, Program: "shop", Env: "PROD", Props: map[string]any{"desired": float64(2), "running": float64(2)}},
		{ID: svcOneAZ, Type: "ecs:service", Name: "oneaz", Region: reg, Program: "shop", Env: "PROD", Props: map[string]any{"desired": float64(3)}},
		{ID: svcSolo, Type: "ecs:service", Name: "solo", Region: reg, Program: "shop", Env: "PROD", Props: map[string]any{"desired": float64(1)}},
		{ID: svcNoTasks, Type: "ecs:service", Name: "notasks", Region: reg, Props: map[string]any{"desired": float64(2)}},
		{ID: svcBlind, Type: "ecs:service", Name: "svc-blind", Region: reg},
		task("t1", "eu-west-1a", "RUNNING"), task("t2", "eu-west-1b", "RUNNING"),
		task("t3", "eu-west-1a", "RUNNING"), task("t4", "eu-west-1a", "RUNNING"), task("t5", "eu-west-1b", "STOPPED"),
		{ID: dbMulti, Type: "rds:instance", Name: "multi", Region: reg, Program: "shop", Env: "PROD", Props: map[string]any{"multiAz": true, "backupRetention": float64(7), "engine": "postgres"}},
		{ID: dbSingle, Type: "rds:instance", Name: "single", Region: reg, Program: "shop", Env: "INT", Props: map[string]any{"multiAz": false, "backupRetention": float64(0), "engine": "postgres"}},
		{ID: dbUnknown, Type: "rds:instance", Name: "unknown", Region: reg, Props: map[string]any{"engine": "postgres"}},
		{ID: clWriter, Type: "rds:cluster", Name: "pair", Region: reg, Props: map[string]any{"multiAz": false, "backupRetention": float64(14)}},
		{ID: a("rds", "db:pair-1"), Type: "rds:instance", Name: "pair-1", Region: reg, Props: map[string]any{"multiAz": false}},
		{ID: a("rds", "db:pair-2"), Type: "rds:instance", Name: "pair-2", Region: reg, Props: map[string]any{"multiAz": false}},
		{ID: clReader, Type: "rds:cluster", Name: "single-cluster", Region: reg, Props: map[string]any{"multiAz": false, "backupRetention": float64(1)}},
		{ID: a("rds", "db:solo-1"), Type: "rds:instance", Name: "solo-1", Region: reg, Props: map[string]any{"multiAz": false}},
		{ID: clSolo, Type: "rds:cluster", Name: "multiaz-cluster", Region: reg, Props: map[string]any{"multiAz": true}},
		{ID: clEmpty, Type: "rds:cluster", Name: "empty", Region: reg, Props: map[string]any{"multiAz": false}},
		{ID: a("ec2", "instance/i-lone"), Type: "ec2:instance", Name: "lone", Region: reg, Props: map[string]any{"state": "running"}},
		{ID: a("ec2", "instance/i-grouped"), Type: "ec2:instance", Name: "grouped", Region: reg},
		{ID: a("ec2", "instance/i-grouped2"), Type: "ec2:instance", Name: "grouped2", Region: reg},
		{ID: a("ec2", "instance/i-gone"), Type: "ec2:instance", Name: "gone", Region: reg, Props: map[string]any{"state": "terminated"}},
		{ID: asg, Type: "autoscaling:group", Name: "web", Region: reg, Props: map[string]any{"desired": float64(2)}},
		{ID: a("lambda", "function:vpc"), Type: "lambda:function", Name: "vpc", Region: reg},
		{ID: a("lambda", "function:vpc2"), Type: "lambda:function", Name: "vpc2", Region: reg},
		{ID: a("lambda", "function:plain"), Type: "lambda:function", Name: "plain", Region: reg},
		{ID: a("elasticfilesystem", "file-system/fs-1"), Type: "efs:file-system", Name: "shared", Region: reg},
		{ID: a("elasticache", "cluster:redis-001"), Type: "elasticache:cluster", Name: "redis-001", Region: reg, Props: map[string]any{"replicationGroup": "redis"}},
		{ID: a("elasticache", "cluster:redis-002"), Type: "elasticache:cluster", Name: "redis-002", Region: reg, Props: map[string]any{"replicationGroup": "redis"}},
		{ID: a("elasticache", "cluster:cache"), Type: "elasticache:cluster", Name: "cache", Region: reg, Props: map[string]any{"nodes": float64(3)}},
		{ID: a("elasticache", "cluster:solo-001"), Type: "elasticache:cluster", Name: "solo-001", Region: reg, Props: map[string]any{"replicationGroup": "solo-cache"}},
		{ID: a("ec2", "vpc-endpoint/vpce-1"), Type: "ec2:vpc-endpoint", Name: "vpce-1", Region: reg, Props: map[string]any{"endpointType": "Interface"}},
		{ID: a("ec2", "vpc-endpoint/vpce-2"), Type: "ec2:vpc-endpoint", Name: "vpce-2", Region: reg, Props: map[string]any{"endpointType": "Gateway"}},
		{ID: a("sqs", "queue"), Type: "sqs:queue", Name: "queue", Region: reg, Props: map[string]any{"stub": true}},
		{ID: a("rds", "db:partner"), Type: "rds:instance", Name: "partner", Region: reg, Props: map[string]any{"stub": true}},
	}
	edges := []graph.Edge{
		in(lbTwo, "a"), in(lbTwo, "b"), in(lbOne, "a"), in(lbBlind, "x"),
		in(svcNoTasks, "a"), in(svcNoTasks, "b"), in(svcBlind, "a"),
		has(svcSpread, a("ecs", "task/c/t1")), has(svcSpread, a("ecs", "task/c/t2")),
		has(svcOneAZ, a("ecs", "task/c/t3")), has(svcOneAZ, a("ecs", "task/c/t4")), has(svcOneAZ, a("ecs", "task/c/t5")),
		has(clWriter, a("rds", "db:pair-1")), has(clWriter, a("rds", "db:pair-2")), has(clReader, a("rds", "db:solo-1")),
		has(asg, a("ec2", "instance/i-grouped")), has(asg, a("ec2", "instance/i-grouped2")), in(asg, "a"), in(asg, "b"),
		in(a("ec2", "instance/i-grouped"), "a"), in(a("ec2", "instance/i-grouped2"), "b"),
		in(a("ec2", "instance/i-lone"), "a"),
		in(a("lambda", "function:vpc"), "a"), in(a("lambda", "function:vpc"), "b"), in(a("lambda", "function:vpc2"), "a"),
		in(a("elasticfilesystem", "file-system/fs-1"), "b"),
		in(a("ec2", "vpc-endpoint/vpce-1"), "a"), in(a("ec2", "vpc-endpoint/vpce-1"), "b"),
	}
	flows := []graph.Flow{
		{Entry: lbOne, Program: "shop", Env: "INT", Hops: []graph.Hop{{Node: lbOne}, {Node: svcSpread, Via: graph.RoutesTo}}, Deps: []graph.Hop{{Node: dbSingle}, {Node: a("s3", "bucket")}}},
		{Entry: lbTwo, Program: "shop", Env: "PROD", Hops: []graph.Hop{{Node: lbTwo}, {Node: svcSpread}}, Deps: []graph.Hop{{Node: dbMulti}}},
		{Entry: lbBlind, Hops: []graph.Hop{{Node: lbBlind}}},
	}
	s := &graph.Scan{Nodes: nodes, Edges: edges, Flows: flows}

	r := Resilience(s, nil)
	rows := map[string]ResilienceRow{}
	for _, c := range r.Components {
		rows[c.Name] = c
	}
	want := map[string][2]string{
		"two": {Redundant, "lb-zones"}, "one": {SPOF, "lb-one-zone"}, "blind": {NoData, "no-az"},
		"spread": {Redundant, "scale-spread"}, "oneaz": {SPOF, "scale-one-az"}, "solo": {SPOF, "scale-one"},
		"notasks": {Redundant, "subnets-spread"},
		"multi":   {Redundant, "db-multi-az"}, "single": {SPOF, "db-single-az"}, "unknown": {NoData, "db-unknown"},
		"pair": {Redundant, "db-members"}, "single-cluster": {SPOF, "db-cluster-single"}, "svc-blind": {NoData, "no-az"}, "multiaz-cluster": {Redundant, "db-multi-az"}, "empty": {NoData, "db-no-members"},
		"lone": {SPOF, "ec2-single"}, "web": {Redundant, "scale-spread"},
		"vpc": {Redundant, "subnets-spread"}, "vpc2": {SPOF, "subnets-one"}, "shared": {SPOF, "subnets-one"},
		"redis": {Redundant, "cache-replicas"}, "cache": {SPOF, "cache-no-replica"}, "solo-cache": {SPOF, "cache-no-replica"},
		"vpce-1": {Redundant, "subnets-spread"},
	}
	for name, w := range want {
		got, ok := rows[name]
		if !ok {
			t.Errorf("%s: no row", name)
			continue
		}
		if got.Verdict != w[0] || got.Code != w[1] || got.Reason == "" {
			t.Errorf("%s: %s/%s (%s), want %s/%s", name, got.Verdict, got.Code, got.Reason, w[0], w[1])
		}
	}
	for _, name := range []string{"plain", "gone", "grouped", "grouped2", "pair-1", "solo-1", "vpce-2", "queue", "partner", "redis-001", "redis-002"} {
		if _, ok := rows[name]; ok {
			t.Errorf("%s must not be a component of its own", name)
		}
	}
	if len(r.Components) != len(want) {
		t.Errorf("components = %d, want %d", len(r.Components), len(want))
	}

	if g := rows["oneaz"]; len(g.AZs) != 1 || g.AZs[0] != "eu-west-1a" || g.AZBasis != "placement" {
		t.Errorf("oneaz zones: %v (%s); a stopped task must not count", g.AZs, g.AZBasis)
	}
	if g := rows["notasks"]; len(g.AZs) != 2 || g.AZBasis != "subnets" {
		t.Errorf("notasks zones: %v (%s)", g.AZs, g.AZBasis)
	}
	if g := rows["multi"]; g.BackupDays == nil || *g.BackupDays != 7 || g.MultiAZ == nil || !*g.MultiAZ {
		t.Errorf("multi indicators: %+v", g)
	}
	if g := rows["single"]; g.BackupDays == nil || *g.BackupDays != 0 {
		t.Errorf("single must report 0 days of backups: %+v", g)
	}
	if g := rows["unknown"]; g.BackupDays != nil || g.MultiAZ != nil {
		t.Errorf("unread indicators must stay absent: %+v", g)
	}
	if g := rows["pair"]; g.Members == nil || *g.Members != 2 || g.BackupDays == nil || *g.BackupDays != 14 {
		t.Errorf("pair: %+v", g)
	}
	if g := rows["redis"]; g.Members == nil || *g.Members != 2 {
		t.Errorf("redis: %+v", g)
	}

	// summary per program and environment
	var prodShop *ResilienceGroup
	for i := range r.Groups {
		if r.Groups[i].Program == "shop" && r.Groups[i].Env == "PROD" {
			prodShop = &r.Groups[i]
		}
	}
	if prodShop == nil || prodShop.Components != 5 || prodShop.Redundant != 3 || prodShop.SPOF != 2 || prodShop.Percent != 60 {
		t.Errorf("shop/PROD: %+v", prodShop)
	}

	// flows: the INT flow goes through a one-zone load balancer and a single-AZ database
	if r.FlowsAssessed != 2 || len(r.Flows) != 1 || r.Flows[0].Entry != lbOne || len(r.Flows[0].SPOFs) != 2 || r.Flows[0].EntryName != "one" {
		t.Errorf("flows: assessed %d, %+v", r.FlowsAssessed, r.Flows)
	}

	scoped := Resilience(s, map[string]bool{lbTwo: true, dbSingle: true})
	if len(scoped.Components) != 2 || scoped.SPOF != 1 || scoped.Redundant != 1 || len(scoped.Flows) != 0 {
		t.Errorf("scope: %+v", scoped)
	}
}
