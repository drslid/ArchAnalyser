// Package collect reads AWS resources (read-only) into the architecture graph.
package collect

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"

	"github.com/aws/aws-sdk-go-v2/aws"

	"archanalyser/internal/awsx"
	"archanalyser/internal/graph"
)

// Ctx carries what collectors share for one account.
type Ctx struct {
	Account   string
	Partition string
	Home      string // region used for global services
	Base      aws.Config
	G         *graph.Graph

	mu      sync.Mutex
	errs    []string
	roles   map[string]bool // IAM role ARNs referenced by resources, read by the IAM collector
	Verbose func(string)

	tags       map[string]map[string]string // ARN -> tags read with the tagging API
	tagRegions map[string]bool              // regions whose tags were read completely
}

func NewCtx(account string, base aws.Config, g *graph.Graph) *Ctx {
	return &Ctx{Account: account, Partition: "aws", Home: "us-east-1", Base: base, G: g, roles: map[string]bool{},
		tags: map[string]map[string]string{}, tagRegions: map[string]bool{}}
}

// Cfg returns the base config bound to a region.
func (c *Ctx) Cfg(region string) aws.Config {
	cfg := c.Base.Copy()
	cfg.Region = region
	return cfg
}

// ok returns true when err is nil; refused calls are recorded by awsx, other errors are kept.
func (c *Ctx) ok(err error, what, region string) bool {
	if err == nil {
		return true
	}
	if awsx.IsDenied(err) || awsx.IsNotFound(err) {
		return false
	}
	c.mu.Lock()
	c.errs = append(c.errs, fmt.Sprintf("%s (%s): %v", what, region, err))
	c.mu.Unlock()
	return false
}

// Errors returns non-permission errors met during the scan.
func (c *Ctx) Errors() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := append([]string(nil), c.errs...)
	sort.Strings(out)
	return out
}

func (c *Ctx) useRole(arn string) {
	if arn == "" || !strings.Contains(arn, ":role/") {
		return
	}
	c.mu.Lock()
	c.roles[arn] = true
	c.mu.Unlock()
}

func (c *Ctx) usedRoles() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]string, 0, len(c.roles))
	for r := range c.roles {
		out = append(out, r)
	}
	sort.Strings(out)
	return out
}

func (c *Ctx) arn(service, region, resource string) string {
	return fmt.Sprintf("arn:%s:%s:%s:%s:%s", c.Partition, service, region, c.Account, resource)
}

func (c *Ctx) node(id, typ, name, region string, tags map[string]string, props map[string]any) *graph.Node {
	return c.G.Add(&graph.Node{ID: id, Type: typ, Name: name, Account: c.Account, Region: region, Tags: tags, Props: props})
}

func (c *Ctx) log(format string, a ...any) {
	if c.Verbose != nil {
		c.Verbose(fmt.Sprintf(format, a...))
	}
}

type collector struct {
	name   string
	global bool
	run    func(context.Context, *Ctx, string)
}

// Order matters only for readability: linking happens after every collector has finished.
var collectors = []collector{
	{"ec2", false, collectEC2},
	{"elbv2", false, collectELB},
	{"ecs", false, collectECS},
	{"ecr", false, collectECR},
	{"lambda", false, collectLambda},
	{"apigateway", false, collectAPIGateway},
	{"cloudfront", true, collectCloudFront},
	{"wafv2", false, collectWAF},
	{"wafv2-global", true, collectWAFGlobal},
	{"acm", false, collectACM},
	{"acm-global", true, collectACMGlobal},
	{"route53", true, collectRoute53},
	{"rds", false, collectRDS},
	{"dynamodb", false, collectDynamoDB},
	{"s3", true, collectS3},
	{"sqs", false, collectSQS},
	{"sns", false, collectSNS},
	{"elasticache", false, collectElastiCache},
	{"efs", false, collectEFS},
	{"kms", false, collectKMS},
	{"secrets", false, collectSecrets},
	{"logs", false, collectLogs},
	{"cloudwatch", false, collectAlarms},
	{"events", false, collectEvents},
	{"backup", false, collectBackup},
	{"cloudtrail", false, collectCloudTrail},
	{"autoscaling", false, collectAutoScaling},
	{"eks", false, collectEKS},
	{"tags", false, collectTags},
	{"tags-global", true, collectTagsGlobal},
}

// Run executes every collector on every region (global ones once), with bounded parallelism,
// then reads the IAM roles referenced by the collected resources.
func Run(ctx context.Context, c *Ctx, regions []string, parallel int) {
	if parallel < 1 {
		parallel = 8
	}
	sem := make(chan struct{}, parallel)
	var wg sync.WaitGroup
	for _, col := range collectors {
		rs := regions
		if col.global {
			rs = []string{c.Home}
		}
		for _, r := range rs {
			wg.Add(1)
			go func(col collector, r string) {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()
				col.run(ctx, c, r)
				c.log("%s %s", col.name, r)
			}(col, r)
		}
	}
	wg.Wait()
	collectIAMRoles(ctx, c)
	c.applyTags()
}

// Count returns how many collector runs a scan of n regions performs (for progress).
func Count(regions int) int {
	n := 0
	for _, col := range collectors {
		if col.global {
			n++
		} else {
			n += regions
		}
	}
	return n
}

// nameOf returns the Name tag or a fallback.
func nameOf(tags map[string]string, fallback string) string {
	if n := tags["Name"]; n != "" {
		return n
	}
	return fallback
}

func lastPart(s, sep string) string {
	if i := strings.LastIndex(s, sep); i >= 0 {
		return s[i+len(sep):]
	}
	return s
}
