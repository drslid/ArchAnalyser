package scanner

import (
	"context"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudfront"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
	"github.com/aws/aws-sdk-go-v2/service/ecs"
	elbv2 "github.com/aws/aws-sdk-go-v2/service/elasticloadbalancingv2"
	"github.com/aws/aws-sdk-go-v2/service/iam"
	"github.com/aws/aws-sdk-go-v2/service/lambda"
	"github.com/aws/aws-sdk-go-v2/service/rds"
	"github.com/aws/aws-sdk-go-v2/service/route53"

	"archanalyser/internal/awsx"
	"archanalyser/internal/catalog"
	"archanalyser/internal/engine"
	"archanalyser/internal/store"
)

// Probe is the outcome of one sample read call.
type Probe struct {
	Action  string `json:"action"`
	OK      bool   `json:"ok"`
	Denied  bool   `json:"denied"`
	Error   string `json:"error,omitempty"`
	Feature string `json:"feature"`
	Text    string `json:"text"`
}

// TestResult is returned by a connection test.
type TestResult struct {
	Account string  `json:"account"`
	Caller  string  `json:"caller"`
	Region  string  `json:"region"`
	Error   string  `json:"error,omitempty"`
	Probes  []Probe `json:"probes"`
	Denied  int     `json:"denied"`
}

// Test checks a connection: identity, then a few cheap read calls of the main services.
func (r *Runner) Test(ctx context.Context, c *store.Connection, lang string) TestResult {
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	res := TestResult{Probes: []Probe{}}
	cfg, err := r.Config(ctx, c, nil)
	if err != nil {
		res.Error = CleanError(err)
		return res
	}
	if regions := SplitRegions(c.Regions); regions[0] != "all" {
		cfg.Region = regions[0]
	}
	res.Region = cfg.Region
	res.Account, res.Caller, err = engine.Identify(ctx, cfg)
	if err != nil {
		res.Error = CleanError(err)
		return res
	}
	probes := []struct {
		action string
		call   func() error
	}{
		{"ec2:DescribeVpcs", func() error {
			_, err := ec2.NewFromConfig(cfg).DescribeVpcs(ctx, &ec2.DescribeVpcsInput{MaxResults: aws.Int32(5)})
			return err
		}},
		{"elasticloadbalancing:DescribeLoadBalancers", func() error {
			_, err := elbv2.NewFromConfig(cfg).DescribeLoadBalancers(ctx, &elbv2.DescribeLoadBalancersInput{PageSize: aws.Int32(1)})
			return err
		}},
		{"ecs:ListClusters", func() error {
			_, err := ecs.NewFromConfig(cfg).ListClusters(ctx, &ecs.ListClustersInput{MaxResults: aws.Int32(1)})
			return err
		}},
		{"lambda:ListFunctions", func() error {
			_, err := lambda.NewFromConfig(cfg).ListFunctions(ctx, &lambda.ListFunctionsInput{MaxItems: aws.Int32(1)})
			return err
		}},
		{"rds:DescribeDBInstances", func() error {
			_, err := rds.NewFromConfig(cfg).DescribeDBInstances(ctx, &rds.DescribeDBInstancesInput{MaxRecords: aws.Int32(20)})
			return err
		}},
		{"iam:ListAccountAliases", func() error {
			_, err := iam.NewFromConfig(cfg).ListAccountAliases(ctx, &iam.ListAccountAliasesInput{})
			return err
		}},
		{"cloudfront:ListDistributions", func() error {
			_, err := cloudfront.NewFromConfig(cfg).ListDistributions(ctx, &cloudfront.ListDistributionsInput{MaxItems: aws.Int32(1)})
			return err
		}},
		{"route53:ListHostedZones", func() error {
			_, err := route53.NewFromConfig(cfg).ListHostedZones(ctx, &route53.ListHostedZonesInput{MaxItems: aws.Int32(1)})
			return err
		}},
	}
	for _, p := range probes {
		pr := Probe{Action: p.action}
		pr.Feature, pr.Text = catalog.Describe(p.action, lang)
		if err := p.call(); err != nil {
			pr.Denied = awsx.IsDenied(err)
			pr.Error = CleanError(err)
			if pr.Denied {
				res.Denied++
			}
		} else {
			pr.OK = true
		}
		res.Probes = append(res.Probes, pr)
	}
	return res
}
