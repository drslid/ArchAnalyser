package analyze

import (
	"testing"

	"archanalyser/internal/graph"
)

func controlOf(t *testing.T, res []FrameworkResult, fw, id string) ControlResult {
	t.Helper()
	for _, f := range res {
		if f.ID != fw {
			continue
		}
		for _, c := range f.Controls {
			if c.ID == id {
				return c
			}
		}
	}
	t.Fatalf("control %s/%s not found", fw, id)
	return ControlResult{}
}

func TestCompliance(t *testing.T) {
	s := &graph.Scan{
		Nodes: []*graph.Node{
			{ID: "sg-web", Type: "ec2:security-group"},
			{ID: "sg-ssh", Type: "ec2:security-group"},
			{ID: "db", Type: "rds:instance"},
		},
		Findings: []graph.Finding{
			{Check: "open-to-internet", Severity: "medium", Resource: "sg-web", Detail: "tcp/443 open to 0.0.0.0/0 or ::/0, used by 1 resource(s)"},
			{Check: "open-to-internet", Severity: "high", Resource: "sg-ssh", Detail: "tcp/20-30 open to 0.0.0.0/0 or ::/0, used by 1 resource(s)"},
			{Check: "database-unencrypted", Severity: "medium", Resource: "db", Detail: "Storage not encrypted"},
		},
	}
	res := Compliance(s, nil)
	if c := controlOf(t, res, "cis", "EC2.53"); c.Status != StatusFailed || len(c.Findings) != 1 || c.Findings[0].Resource != "sg-ssh" {
		t.Errorf("EC2.53 should fail only for the rule covering port 22: %+v", c)
	}
	if c := controlOf(t, res, "cis", "RDS.3"); c.Status != StatusFailed {
		t.Errorf("RDS.3 = %s, want failed", c.Status)
	}
	if c := controlOf(t, res, "cis", "RDS.2"); c.Status != StatusPassed || c.Resources != 1 {
		t.Errorf("RDS.2 = %+v, want passed on 1 database", c)
	}
	if c := controlOf(t, res, "cis", "S3.1"); c.Status != StatusNotApplicable {
		t.Errorf("S3.1 = %s: no bucket was seen, it must not pass", c.Status)
	}
	if c := controlOf(t, res, "dora", "Art. 8"); c.Status != StatusPassed || c.Resources != 3 {
		t.Errorf("Art. 8 = %+v, want passed on 3 resources", c)
	}

	scoped := Compliance(s, map[string]bool{"sg-web": true})
	if c := controlOf(t, scoped, "cis", "EC2.53"); c.Status != StatusPassed || c.Resources != 1 {
		t.Errorf("scoped EC2.53 = %+v, want passed on the one group in scope", c)
	}
	if c := controlOf(t, scoped, "cis", "RDS.3"); c.Status != StatusNotApplicable {
		t.Errorf("scoped RDS.3 = %s, want not applicable", c.Status)
	}
}
