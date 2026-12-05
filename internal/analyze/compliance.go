package analyze

import (
	"strconv"
	"strings"

	"archanalyser/internal/graph"
)

// control is a requirement of a framework that a read-only scan can check, with the automatic
// checks that fail it. The catalogue only holds what the scan can see: a framework is never
// claimed to be covered as a whole.
type control struct {
	ID     string
	Title  string
	Checks []string // finding checks that fail the control
	Types  []string // node types the control applies to; empty: every resource (inventory)
	// Match narrows the findings of Checks to the ones that fail this control.
	Match func(graph.Finding) bool
}

type framework struct {
	ID, Name, Version string
	Controls          []control
}

// Control statuses.
const (
	StatusFailed        = "failed"
	StatusPassed        = "passed"
	StatusNotApplicable = "not_applicable"
)

// ControlResult is the outcome of one control on a scan.
type ControlResult struct {
	ID        string          `json:"id"`
	Title     string          `json:"title"`
	Status    string          `json:"status"`
	Resources int             `json:"resources"` // resources the control applies to
	Findings  []graph.Finding `json:"findings"`
}

// FrameworkResult is the outcome of a framework on a scan.
type FrameworkResult struct {
	ID       string          `json:"id"`
	Name     string          `json:"name"`
	Version  string          `json:"version"`
	Controls []ControlResult `json:"controls"`
	Failed   int             `json:"failed"`
	Passed   int             `json:"passed"`
	NA       int             `json:"notApplicable"`
}

// adminPortOpen tells whether a finding about a rule open to the Internet covers SSH or RDP.
func adminPortOpen(f graph.Finding) bool {
	label, _, _ := strings.Cut(f.Detail, " ")
	if label == "all" || label == "tcp" || label == "tcp/all" {
		return true
	}
	port, ok := strings.CutPrefix(label, "tcp/")
	if !ok {
		return false
	}
	from, to, isRange := strings.Cut(port, "-")
	lo, err := strconv.Atoi(from)
	if err != nil {
		return false
	}
	hi := lo
	if isRange {
		if hi, err = strconv.Atoi(to); err != nil {
			return false
		}
	}
	return (lo <= 22 && 22 <= hi) || (lo <= 3389 && 3389 <= hi)
}

func notInfo(f graph.Finding) bool { return f.Severity != "info" }

var frameworks = []framework{
	{
		ID: "cis", Name: "CIS AWS Foundations Benchmark", Version: "3.0.0",
		// IDs are the AWS Security Hub controls that implement each recommendation.
		Controls: []control{
			{ID: "EC2.53", Title: "Security groups should not allow ingress from 0.0.0.0/0 or ::/0 to remote server administration ports", Checks: []string{"open-to-internet"}, Types: []string{"ec2:security-group"}, Match: adminPortOpen},
			{ID: "S3.1", Title: "S3 buckets should have block public access settings enabled", Checks: []string{"bucket-public-access-not-blocked"}, Types: []string{"s3:bucket"}},
			{ID: "S3.8", Title: "S3 buckets should block public access", Checks: []string{"bucket-public"}, Types: []string{"s3:bucket"}},
			{ID: "RDS.2", Title: "RDS DB instances should prohibit public access", Checks: []string{"database-public"}, Types: []string{"rds:instance"}},
			{ID: "RDS.3", Title: "RDS DB instances should have encryption at rest enabled", Checks: []string{"database-unencrypted"}, Types: []string{"rds:instance"}},
			{ID: "KMS.4", Title: "AWS KMS key rotation should be enabled", Checks: []string{"kms-rotation-disabled"}, Types: []string{"kms:key"}},
		},
	},
	{
		ID: "iso27001", Name: "ISO/IEC 27001", Version: "2022 (Annex A)",
		Controls: []control{
			{ID: "A.8.3", Title: "Information access restriction", Checks: []string{"bucket-public", "bucket-public-access-not-blocked", "function-url-public"}, Types: []string{"s3:bucket", "lambda:function"}},
			{ID: "A.8.9", Title: "Configuration management", Checks: []string{"unused-security-group", "unused-elastic-ip", "orphan-target-group", "unused-certificate"}, Types: []string{"ec2:security-group", "ec2:elastic-ip", "elbv2:target-group", "acm:certificate"}, Match: notInfo},
			{ID: "A.8.13", Title: "Information backup", Checks: []string{"database-no-backup"}, Types: []string{"rds:instance"}},
			{ID: "A.8.14", Title: "Redundancy of information processing facilities", Checks: []string{"ecs-service-degraded", "empty-target-group", "unhealthy-target-group"}, Types: []string{"ecs:service", "elbv2:target-group"}},
			{ID: "A.8.20", Title: "Networks security", Checks: []string{"open-to-internet"}, Types: []string{"ec2:security-group"}, Match: notInfo},
			{ID: "A.8.21", Title: "Security of network services", Checks: []string{"no-waf"}, Types: []string{"cloudfront:distribution", "elbv2:load-balancer"}},
			{ID: "A.8.22", Title: "Segregation of networks", Checks: []string{"database-public"}, Types: []string{"rds:instance"}},
			{ID: "A.8.24", Title: "Use of cryptography", Checks: []string{"database-unencrypted", "certificate-expired", "certificate-expiring", "kms-rotation-disabled"}, Types: []string{"rds:instance", "acm:certificate", "kms:key"}},
		},
	},
	{
		ID: "dora", Name: "DORA (Regulation (EU) 2022/2554)", Version: "2022",
		Controls: []control{
			{ID: "Art. 8", Title: "Identification: inventory of ICT assets and their dependencies"},
			{ID: "Art. 9", Title: "Protection and prevention: network security", Checks: []string{"open-to-internet", "no-waf"}, Types: []string{"ec2:security-group", "cloudfront:distribution", "elbv2:load-balancer"}, Match: notInfo},
			{ID: "Art. 9 (access)", Title: "Protection and prevention: access to data and functions", Checks: []string{"bucket-public", "bucket-public-access-not-blocked", "function-url-public", "database-public"}, Types: []string{"s3:bucket", "lambda:function", "rds:instance"}},
			{ID: "Art. 9 (crypto)", Title: "Protection and prevention: encryption and key management", Checks: []string{"database-unencrypted", "certificate-expired", "certificate-expiring", "kms-rotation-disabled"}, Types: []string{"rds:instance", "acm:certificate", "kms:key"}},
			{ID: "Art. 11", Title: "Response and recovery: continuity of ICT services", Checks: []string{"ecs-service-degraded", "empty-target-group", "unhealthy-target-group"}, Types: []string{"ecs:service", "elbv2:target-group"}},
			{ID: "Art. 12", Title: "Backup and restoration", Checks: []string{"database-no-backup"}, Types: []string{"rds:instance"}},
		},
	},
}

// Compliance checks a scan against the frameworks; scope (nil: everything) restricts the resources.
// A control is not applicable when no resource of its types is in scope, so a status never says
// "passed" for something that was not looked at.
func Compliance(s *graph.Scan, scope map[string]bool) []FrameworkResult {
	count := map[string]int{}
	total := 0
	for _, n := range s.Nodes {
		if scope != nil && !scope[n.ID] {
			continue
		}
		count[n.Type]++
		total++
	}
	var out []FrameworkResult
	for _, fw := range frameworks {
		r := FrameworkResult{ID: fw.ID, Name: fw.Name, Version: fw.Version, Controls: []ControlResult{}}
		for _, c := range fw.Controls {
			cr := ControlResult{ID: c.ID, Title: c.Title, Findings: []graph.Finding{}}
			if len(c.Types) == 0 {
				cr.Resources = total
			}
			for _, t := range c.Types {
				cr.Resources += count[t]
			}
			for _, f := range s.Findings {
				if scope != nil && !scope[f.Resource] {
					continue
				}
				if !contains(c.Checks, f.Check) || (c.Match != nil && !c.Match(f)) {
					continue
				}
				cr.Findings = append(cr.Findings, f)
			}
			switch {
			case len(cr.Findings) > 0:
				cr.Status = StatusFailed
				r.Failed++
			case cr.Resources == 0:
				cr.Status = StatusNotApplicable
				r.NA++
			default:
				cr.Status = StatusPassed
				r.Passed++
			}
			r.Controls = append(r.Controls, cr)
		}
		out = append(out, r)
	}
	return out
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}
