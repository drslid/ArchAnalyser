package server

import (
	"context"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/costexplorer"
	cetypes "github.com/aws/aws-sdk-go-v2/service/costexplorer/types"
	"github.com/aws/smithy-go"

	"archanalyser/internal/scanner"
	"archanalyser/internal/store"
)

type fakeCosts struct {
	calls int
	err   error
}

func (f *fakeCosts) GetCostAndUsage(context.Context, *costexplorer.GetCostAndUsageInput, ...func(*costexplorer.Options)) (*costexplorer.GetCostAndUsageOutput, error) {
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	return &costexplorer.GetCostAndUsageOutput{ResultsByTime: []cetypes.ResultByTime{{
		TimePeriod: &cetypes.DateInterval{Start: aws.String(monthStart())},
		Groups: []cetypes.Group{{Keys: []string{"Amazon Simple Storage Service"},
			Metrics: map[string]cetypes.MetricValue{"UnblendedCost": {Amount: aws.String("1.5"), Unit: aws.String("USD")}}}},
	}}}, nil
}

// monthStart is the first day of the previous month, always in the period of a report.
func monthStart() string {
	now := time.Now().UTC()
	return time.Date(now.Year(), now.Month()-1, 1, 0, 0, 0, 0, time.UTC).Format(time.DateOnly)
}

func TestCosts(t *testing.T) {
	srv, ts := setup(t)
	admin := adminClient(t, srv, ts.URL)
	fake := &fakeCosts{}
	srv.Runner.CostClient = func(aws.Config) scanner.CostAPI { return fake }
	var sp store.Space
	admin.do("POST", "/api/spaces", map[string]string{"name": "Shop"}, &sp)
	conn := map[string]any{"name": "PROD", "method": "role", "roleArn": "arn:aws:iam::123456789012:role/ArchAnalyserReadOnly", "regions": "all"}
	var c store.Connection
	admin.do("POST", "/api/spaces/"+sp.ID+"/connections", conn, &c)
	var p store.Project
	if code := admin.do("POST", "/api/spaces/"+sp.ID+"/projects", map[string]any{"name": "Shop", "connectionId": c.ID}, &p); code != 201 {
		t.Fatalf("project: %d", code)
	}
	var view struct {
		Enabled bool
		Report  *scanner.CostReport
	}
	if code := admin.do("GET", "/api/projects/"+p.ID+"/costs", nil, &view); code != 200 || view.Enabled || view.Report != nil {
		t.Fatalf("disabled: %d %+v", code, view)
	}
	if code := admin.do("POST", "/api/projects/"+p.ID+"/costs", nil, nil); code != 409 || fake.calls != 0 {
		t.Fatalf("refresh while disabled: %d, %d calls", code, fake.calls)
	}

	conn["costs"] = true
	if code := admin.do("PUT", "/api/connections/"+c.ID, conn, &c); code != 200 || !c.Costs {
		t.Fatalf("enable: %d %+v", code, c)
	}
	delete(conn, "costs") // a client that does not send the flag keeps it
	if admin.do("PUT", "/api/connections/"+c.ID, conn, &c); !c.Costs {
		t.Fatal("the flag was reset by an update without it")
	}
	if code := admin.do("POST", "/api/projects/"+p.ID+"/costs", nil, &view); code != 200 || view.Report == nil || view.Report.Total != 1.5 || fake.calls != 1 {
		t.Fatalf("refresh: %d %+v, %d calls", code, view.Report, fake.calls)
	}
	if view.Report.Account != "123456789012" || view.Report.TagKey != "" {
		t.Errorf("report: %+v", view.Report)
	}
	// the same day, the stored report is returned without a new paid request
	if code := admin.do("POST", "/api/projects/"+p.ID+"/costs", nil, &view); code != 200 || fake.calls != 1 {
		t.Fatalf("second refresh: %d, %d calls", code, fake.calls)
	}
	if code := admin.do("GET", "/api/projects/"+p.ID+"/costs", nil, &view); code != 200 || !view.Enabled || view.Report == nil {
		t.Fatalf("read: %d %+v", code, view)
	}
	entries, _, _ := srv.Store.ListAudit(store.AuditFilter{Limit: 1})
	if len(entries) != 1 || entries[0].Action != "project.costs" {
		t.Fatalf("audit: %+v", entries)
	}

	// an old report is read again; a refusal is explained
	srv.Store.SaveCostReport(p.ID, `{"fetchedAt":"2020-01-01T00:00:00Z"}`)
	fake.err = &smithy.GenericAPIError{Code: "AccessDeniedException", Message: "not allowed"}
	var e struct{ Code string }
	if code := admin.do("POST", "/api/projects/"+p.ID+"/costs", nil, &e); code != 400 || e.Code != "costs_denied" || fake.calls != 2 {
		t.Fatalf("denied: %d %+v, %d calls", code, e, fake.calls)
	}
}
