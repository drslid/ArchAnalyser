// Package engine runs a complete scan: collection, analysis and the resulting document.
package engine

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
	"github.com/aws/aws-sdk-go-v2/service/sts"

	"archanalyser/internal/analyze"
	"archanalyser/internal/awsx"
	"archanalyser/internal/collect"
	"archanalyser/internal/graph"
)

// Version is set at build time.
var Version = "dev"

// Progress reports what a running scan is doing.
type Progress struct {
	Phase     string `json:"phase"`
	Done      int64  `json:"done"`
	Total     int64  `json:"total"`
	Current   string `json:"current,omitempty"`
	Resources int    `json:"resources,omitempty"`
}

// Options configures one scan.
type Options struct {
	Regions    []string // empty or ["all"]: every enabled region
	Parallel   int
	OnProgress func(Progress)
}

// Identify returns the account and caller of a config.
func Identify(ctx context.Context, cfg aws.Config) (account, caller string, err error) {
	id, err := sts.NewFromConfig(cfg).GetCallerIdentity(ctx, &sts.GetCallerIdentityInput{})
	if err != nil {
		return "", "", err
	}
	return aws.ToString(id.Account), aws.ToString(id.Arn), nil
}

// Regions resolves "all" to the regions enabled in the account.
func Regions(ctx context.Context, cfg aws.Config, wanted []string) ([]string, error) {
	if len(wanted) > 0 && !(len(wanted) == 1 && (wanted[0] == "all" || wanted[0] == "")) {
		return wanted, nil
	}
	out, err := ec2.NewFromConfig(cfg).DescribeRegions(ctx, &ec2.DescribeRegionsInput{})
	if err != nil {
		return nil, fmt.Errorf("cannot list regions: %w", err)
	}
	var rs []string
	for _, r := range out.Regions {
		rs = append(rs, aws.ToString(r.RegionName))
	}
	sort.Strings(rs)
	return rs, nil
}

// Run scans the account behind cfg. The config must carry the recorder's middleware.
func Run(ctx context.Context, cfg aws.Config, rec *awsx.Recorder, o Options) (*graph.Scan, error) {
	start := time.Now()
	report := func(p Progress) {
		if o.OnProgress != nil {
			o.OnProgress(p)
		}
	}
	report(Progress{Phase: "identify"})
	account, caller, err := Identify(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("cannot identify the account: %w", err)
	}
	regions, err := Regions(ctx, cfg, o.Regions)
	if err != nil {
		return nil, err
	}

	g := graph.New()
	c := collect.NewCtx(account, cfg, g)
	var done atomic.Int64
	total := int64(collect.Count(len(regions)))
	c.Verbose = func(s string) {
		n := done.Add(1)
		report(Progress{Phase: "collect", Done: n, Total: total, Current: strings.TrimPrefix(s, "collect ")})
	}
	collect.Run(ctx, c, regions, o.Parallel)
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	report(Progress{Phase: "analyze", Done: total, Total: total})
	nodes, edges := analyze.Resolve(g.Nodes(), g.Edges())
	edges = append(edges, analyze.Reachability(nodes, edges)...)
	acc := graph.Account{ID: account, Caller: caller, Regions: regions}
	for _, n := range nodes {
		if n.ID == "account:"+account {
			acc.Alias = n.Name
		}
	}
	cl := analyze.NewClassifier(nil, "")
	cl.AccountNames = []string{acc.Alias}
	programs := cl.Classify(nodes, edges)
	flows := analyze.Flows(nodes, edges)
	findings := analyze.Findings(nodes, edges, time.Now())
	sort.Slice(nodes, func(i, j int) bool {
		if nodes[i].Type != nodes[j].Type {
			return nodes[i].Type < nodes[j].Type
		}
		return nodes[i].Name < nodes[j].Name
	})
	s := &graph.Scan{
		Schema: 1, Tool: "archanalyser " + Version, StartedAt: start, FinishedAt: time.Now(), Accounts: []graph.Account{acc},
		Programs: programs, Nodes: nodes, Edges: edges, Calls: rec.Calls(), Findings: findings, Flows: flows, Errors: c.Errors(),
		TagRegions: c.TagRegions(),
	}
	report(Progress{Phase: "done", Done: total, Total: total, Resources: len(nodes)})
	return s, nil
}

// Summary is the small digest stored with a scan.
type Summary struct {
	Account   string         `json:"account"`
	Alias     string         `json:"alias,omitempty"`
	Regions   []string       `json:"regions"`
	Resources int            `json:"resources"`
	Links     int            `json:"links"`
	Flows     int            `json:"flows"`
	Findings  map[string]int `json:"findings"`
	Denied    int            `json:"denied"`
	Errors    int            `json:"errors"`
	Programs  []string       `json:"programs"`
	Envs      []string       `json:"envs"`
	Seconds   int            `json:"seconds"`
}

// Summarize digests a scan.
func Summarize(s *graph.Scan) Summary {
	sum := Summary{Resources: len(s.Nodes), Links: len(s.Edges), Flows: len(s.Flows), Findings: map[string]int{}, Errors: len(s.Errors), Programs: s.Programs}
	if len(s.Accounts) > 0 {
		sum.Account, sum.Alias, sum.Regions = s.Accounts[0].ID, s.Accounts[0].Alias, s.Accounts[0].Regions
	}
	for _, f := range s.Findings {
		sum.Findings[f.Severity]++
	}
	for _, c := range s.Calls {
		if c.Denied > 0 {
			sum.Denied++
		}
	}
	envs := map[string]bool{}
	for _, n := range s.Nodes {
		if n.Env != "" {
			envs[n.Env] = true
		}
	}
	for e := range envs {
		sum.Envs = append(sum.Envs, e)
	}
	sort.Strings(sum.Envs)
	sum.Seconds = int(s.FinishedAt.Sub(s.StartedAt).Seconds())
	return sum
}
