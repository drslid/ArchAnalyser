package analyze

import (
	"testing"

	"archanalyser/internal/graph"
)

func iacArn(svc, region, res string) string {
	return "arn:aws:" + svc + ":" + region + ":123456789012:" + res
}

func TestDetectIaC(t *testing.T) {
	cases := []struct {
		name          string
		tags          map[string]string
		source, stack string
		marker        string
	}{
		{"stack name", map[string]string{"aws:cloudformation:stack-name": "shop-net", "aws:cloudformation:logical-id": "Vpc"}, IacCloudFormation, "shop-net", "aws:cloudformation:stack-name=shop-net"},
		{"stack id only", map[string]string{"aws:cloudformation:stack-id": "arn:aws:cloudformation:eu-west-1:123456789012:stack/shop-db/5d2c"}, IacCloudFormation, "shop-db", "aws:cloudformation:stack-id=arn:aws:cloudformation:eu-west-1:123456789012:stack/shop-db/5d2c"},
		{"cdk beats stack", map[string]string{"aws:cloudformation:stack-name": "ShopStack", "aws:cdk:path": "ShopStack/Queue"}, IacCDK, "ShopStack", "aws:cdk:path=ShopStack/Queue"},
		{"sam", map[string]string{"lambda:createdBy": "SAM", "aws:cloudformation:stack-name": "api"}, IacServerless, "api", "lambda:createdBy=SAM"},
		{"serverless repo", map[string]string{"aws:serverlessrepo:applicationId": "arn:x"}, IacServerless, "", "aws:serverlessrepo:applicationId=arn:x"},
		{"sst", map[string]string{"sst:app": "shop"}, IacServerless, "", "sst:app=shop"},
		{"terraform ManagedBy", map[string]string{"ManagedBy": "Terraform"}, IacTerraform, "", "ManagedBy=Terraform"},
		{"terraform managed-by", map[string]string{"managed-by": "terragrunt"}, IacTerraform, "", "managed-by=terragrunt"},
		{"opentofu provisioner", map[string]string{"Provisioner": "OpenTofu"}, IacTerraform, "", "Provisioner=OpenTofu"},
		{"terraform key", map[string]string{"terraform": "true"}, IacTerraform, "", "terraform=true"},
		{"pulumi", map[string]string{"pulumi:project": "shop"}, IacPulumi, "", "pulumi:project=shop"},
		{"managed by cloudformation", map[string]string{"ManagedBy": "cloudformation"}, IacCloudFormation, "", "ManagedBy=cloudformation"},
		{"service catalog", map[string]string{"aws:servicecatalog:productArn": "arn:y"}, IacOther, "", "aws:servicecatalog:productArn=arn:y"},
		{"declared manual", map[string]string{"ManagedBy": "manual"}, IacDeclaredManual, "", "ManagedBy=manual"},
		{"stack wins over manual", map[string]string{"ManagedBy": "manual", "aws:cloudformation:stack-name": "s"}, IacCloudFormation, "s", "aws:cloudformation:stack-name=s"},
		{"a team is not a tool", map[string]string{"ManagedBy": "platform-team", "Purpose": "terraform-state"}, "", "", ""},
		{"created by a person", map[string]string{"CreatedBy": "alice", "Owner": "bob"}, "", "", ""},
		{"created by a tool", map[string]string{"CreatedBy": "pulumi"}, IacPulumi, "", "CreatedBy=pulumi"},
		{"created by hand is not read", map[string]string{"CreatedBy": "manual"}, "", "", ""},
		{"no tags", nil, "", "", ""},
	}
	for _, c := range cases {
		src, stack, marker := DetectIaC(c.tags)
		if src != c.source || stack != c.stack || marker != c.marker {
			t.Errorf("%s: got (%q, %q, %q), want (%q, %q, %q)", c.name, src, stack, marker, c.source, c.stack, c.marker)
		}
	}
}

func TestIaC(t *testing.T) {
	r1, r2 := "eu-west-1", "eu-central-1"
	vpcDefault := iacArn("ec2", r1, "vpc/vpc-def")
	nodes := []*graph.Node{
		{ID: iacArn("sqs", r1, "orders"), Type: "sqs:queue", Name: "orders", Region: r1, Program: "shop", Env: "PROD", Tags: map[string]string{"aws:cloudformation:stack-name": "shop-orders"}},
		{ID: iacArn("sns", r1, "alerts"), Type: "sns:topic", Name: "alerts", Region: r1, Program: "shop", Env: "PROD", Tags: map[string]string{"ManagedBy": "terraform"}},
		{ID: iacArn("sns", r1, "adhoc"), Type: "sns:topic", Name: "adhoc", Region: r1, Program: "shop", Env: "INT"},
		{ID: iacArn("sns", r1, "declared"), Type: "sns:topic", Name: "declared", Region: r1, Program: "crm", Env: "INT", Tags: map[string]string{"ManagedBy": "manual"}},
		// default VPC and what it holds, default group, ENI, listener, service-linked role, AWS-managed key, service log group
		{ID: vpcDefault, Type: "ec2:vpc", Name: "vpc-def", Region: r1, Props: map[string]any{"default": true, "vpcId": "vpc-def"}},
		{ID: iacArn("ec2", r1, "subnet/subnet-def"), Type: "ec2:subnet", Name: "subnet-def", Region: r1},
		{ID: iacArn("ec2", r1, "security-group/sg-1"), Type: "ec2:security-group", Name: "default", Region: r1, Props: map[string]any{"vpcId": "vpc-own"}},
		{ID: iacArn("ec2", r1, "security-group/sg-2"), Type: "ec2:security-group", Name: "web", Region: r1, Props: map[string]any{"vpcId": "vpc-own"}},
		{ID: iacArn("ec2", r1, "route-table/rtb-main"), Type: "ec2:route-table", Name: "rtb-main", Region: r1, Props: map[string]any{"main": true}},
		{ID: iacArn("ec2", r1, "network-interface/eni-1"), Type: "ec2:network-interface", Name: "eni-1", Region: r1},
		{ID: iacArn("elasticloadbalancing", r1, "listener/app/lb/1/2"), Type: "elbv2:listener", Name: "HTTPS:443", Region: r1},
		{ID: "arn:aws:iam::123456789012:role/aws-service-role/ecs.amazonaws.com/AWSServiceRoleForECS", Type: "iam:role", Name: "AWSServiceRoleForECS", Props: map[string]any{"path": "/aws-service-role/ecs.amazonaws.com/"}},
		{ID: "arn:aws:iam::123456789012:role/app", Type: "iam:role", Name: "app", Props: map[string]any{"path": "/"}, Tags: map[string]string{"pulumi:stack": "prod"}},
		{ID: "arn:aws:iam::123456789012:role/unread", Type: "iam:role", Name: "unread"},
		{ID: iacArn("kms", r1, "key/k1"), Type: "kms:key", Name: "alias/aws/s3", Region: r1, Props: map[string]any{"manager": "AWS"}},
		{ID: iacArn("logs", r1, "log-group:/aws/lambda/fn"), Type: "logs:log-group", Name: "/aws/lambda/fn", Region: r1},
		{ID: "net:internet", Type: "net:internet", Name: "Internet"},
		{ID: iacArn("sqs", r1, "partner"), Type: "sqs:queue", Name: "partner", Region: r1, Props: map[string]any{"stub": true}},
		// tags of this region were not read
		{ID: iacArn("sqs", r2, "unread-queue"), Type: "sqs:queue", Name: "unread-queue", Region: r2, Program: "shop", Env: "PROD"},
		// the tags of an EC2 resource come with its own API, whatever the tagging API read
		{ID: iacArn("ec2", r2, "security-group/sg-3"), Type: "ec2:security-group", Name: "api", Region: r2, Props: map[string]any{"vpcId": "vpc-own"}},
	}
	s := &graph.Scan{
		Nodes:      nodes,
		Edges:      []graph.Edge{{From: vpcDefault, To: iacArn("ec2", r1, "subnet/subnet-def"), Kind: graph.Contains}},
		TagRegions: []string{r1},
	}
	rows := func(r *IacReport) map[string]IacRow {
		m := map[string]IacRow{}
		for _, x := range r.Resources {
			m[x.Name] = x
		}
		return m
	}

	r := IaC(s, nil)
	m := rows(r)
	for _, name := range []string{"vpc-def", "subnet-def", "default", "rtb-main", "eni-1", "HTTPS:443", "AWSServiceRoleForECS", "unread", "alias/aws/s3", "/aws/lambda/fn", "Internet", "partner"} {
		if _, ok := m[name]; ok {
			t.Errorf("%s must not be evaluated", name)
		}
	}
	want := map[string]string{
		"orders": IacCloudFormation, "alerts": IacTerraform, "adhoc": IacNone, "declared": IacDeclaredManual,
		"web": IacNone, "app": IacPulumi, "unread-queue": IacUnknown, "api": IacNone,
	}
	for name, src := range want {
		if got := m[name].Source; got != src {
			t.Errorf("%s: source %q, want %q", name, got, src)
		}
	}
	if m["orders"].Stack != "shop-orders" {
		t.Errorf("stack = %q", m["orders"].Stack)
	}
	if len(r.Resources) != len(want) || r.Total != 7 || r.Unknown != 1 || !r.TagsRead {
		t.Errorf("total %d unknown %d rows %d", r.Total, r.Unknown, len(r.Resources))
	}
	counts := map[string]int{}
	for _, c := range r.Sources {
		counts[c.Source] = c.Count
		if c.Source == IacNone && c.Percent != 42.9 {
			t.Errorf("none = %v%%, want 42.9", c.Percent)
		}
	}
	if counts[IacCloudFormation] != 1 || counts[IacTerraform] != 1 || counts[IacPulumi] != 1 || counts[IacDeclaredManual] != 1 || counts[IacNone] != 3 || counts[IacUnknown] != 1 {
		t.Errorf("counts: %v", counts)
	}
	var shop *IacGroup
	for i := range r.Programs {
		if r.Programs[i].Key == "shop" {
			shop = &r.Programs[i]
		}
	}
	if shop == nil || shop.Total != 3 || shop.IaC != 2 || shop.None != 1 || shop.Unknown != 1 {
		t.Errorf("program shop: %+v", shop)
	}

	// without any tag region read, only the resources whose collector reads the tags themselves count
	s.TagRegions = nil
	r = IaC(s, nil)
	if r.TagsRead || r.Total != 3 || r.Unknown != 5 {
		t.Errorf("no tags read: total %d unknown %d", r.Total, r.Unknown)
	}

	scoped := IaC(&graph.Scan{Nodes: nodes, TagRegions: []string{r1}}, map[string]bool{iacArn("sns", r1, "alerts"): true, iacArn("sns", r1, "adhoc"): true})
	if len(scoped.Resources) != 2 || scoped.Total != 2 {
		t.Errorf("scope: %d resources", len(scoped.Resources))
	}
}
