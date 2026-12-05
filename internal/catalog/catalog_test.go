package catalog

import "testing"

func TestActionFor(t *testing.T) {
	for in, want := range map[[2]string]string{
		{"S3", "ListBuckets"}:                          "s3:ListAllMyBuckets",
		{"Elastic Load Balancing v2", "DescribeRules"}: "elasticloadbalancing:DescribeRules",
		{"ApiGatewayV2", "GetApis"}:                    "apigateway:GET",
		{"CloudWatch Logs", "DescribeLogGroups"}:       "logs:DescribeLogGroups",
	} {
		if got := ActionFor(in[0], in[1]); got != want {
			t.Errorf("ActionFor(%v) = %q, want %q", in, got, want)
		}
	}
}

func TestEveryActionIsExplained(t *testing.T) {
	for a, info := range Actions {
		if info.Text["en"] == "" || info.Text["fr"] == "" || info.Feature == "" {
			t.Errorf("%s lacks an explanation", a)
		}
	}
}

func TestCoveredByManagedPolicies(t *testing.T) {
	if got := CoveredBy("ec2:DescribeSecurityGroups"); len(got) == 0 {
		t.Errorf("ec2:DescribeSecurityGroups should be covered by a managed policy")
	}
	if got := CoveredBy("secretsmanager:GetSecretValue"); len(got) != 0 {
		t.Errorf("reading secret values must not be granted, got %v", got)
	}
}
