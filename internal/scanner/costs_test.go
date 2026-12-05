package scanner

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/costexplorer"
	cetypes "github.com/aws/aws-sdk-go-v2/service/costexplorer/types"
	"github.com/aws/smithy-go"
)

type fakeCE struct {
	calls []*costexplorer.GetCostAndUsageInput
	pages []*costexplorer.GetCostAndUsageOutput
	err   error
}

func (f *fakeCE) GetCostAndUsage(_ context.Context, in *costexplorer.GetCostAndUsageInput, _ ...func(*costexplorer.Options)) (*costexplorer.GetCostAndUsageOutput, error) {
	cp := *in
	f.calls = append(f.calls, &cp)
	if f.err != nil {
		return nil, f.err
	}
	out := f.pages[0]
	f.pages = f.pages[1:]
	return out, nil
}

func group(amount string, keys ...string) cetypes.Group {
	return cetypes.Group{Keys: keys, Metrics: map[string]cetypes.MetricValue{"UnblendedCost": {Amount: aws.String(amount), Unit: aws.String("USD")}}}
}

func month(start string, estimated bool, groups ...cetypes.Group) cetypes.ResultByTime {
	return cetypes.ResultByTime{TimePeriod: &cetypes.DateInterval{Start: aws.String(start)}, Estimated: estimated, Groups: groups}
}

func TestCostReport(t *testing.T) {
	now := time.Date(2026, 11, 27, 15, 0, 0, 0, time.UTC)
	f := &fakeCE{pages: []*costexplorer.GetCostAndUsageOutput{
		{ResultsByTime: []cetypes.ResultByTime{
			month("2026-09-01", false, group("10.5", "app$shop", "Amazon Relational Database Service"), group("2", "app$shop", "Amazon Elastic Container Service")),
			month("2026-10-01", false, group("12", "app$shop", "Amazon Relational Database Service")),
		}, NextPageToken: aws.String("p2")},
		{ResultsByTime: []cetypes.ResultByTime{
			month("2026-10-01", false, group("3.25", "app$", "AWS Key Management Service")),
			month("2026-11-01", true, group("8", "app$shop", "Amazon Relational Database Service"), group("0", "app$shop", "Tax")),
		}},
	}}
	rep, err := costReport(context.Background(), f, "123456789012", "app", now)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.calls) != 2 || rep.Requests != 2 || aws.ToString(f.calls[1].NextPageToken) != "p2" {
		t.Fatalf("pages: %d calls, %d requests", len(f.calls), rep.Requests)
	}
	in := f.calls[0]
	if aws.ToString(in.TimePeriod.Start) != "2026-09-01" || aws.ToString(in.TimePeriod.End) != "2026-11-27" || in.Granularity != cetypes.GranularityMonthly {
		t.Errorf("period: %s %s %s", aws.ToString(in.TimePeriod.Start), aws.ToString(in.TimePeriod.End), in.Granularity)
	}
	if len(in.GroupBy) != 2 || aws.ToString(in.GroupBy[0].Key) != "app" || in.GroupBy[0].Type != cetypes.GroupDefinitionTypeTag || aws.ToString(in.GroupBy[1].Key) != "SERVICE" {
		t.Errorf("group by: %+v", in.GroupBy)
	}
	if in.Filter == nil || in.Filter.Dimensions == nil || in.Filter.Dimensions.Key != cetypes.DimensionLinkedAccount || in.Filter.Dimensions.Values[0] != "123456789012" {
		t.Errorf("filter: %+v", in.Filter)
	}
	if len(rep.Months) != 3 || rep.Months[0] != "2026-09" || rep.Months[2] != "2026-11" || !rep.Estimated || rep.Currency != "USD" {
		t.Fatalf("months: %+v estimated %v", rep.Months, rep.Estimated)
	}
	if len(rep.Programs) != 2 || rep.Programs[0].Name != "shop" || rep.Programs[1].Name != "" {
		t.Fatalf("programs: %+v", rep.Programs)
	}
	shop := rep.Programs[0]
	if shop.Total != 32.5 || shop.Months[0] != 12.5 || shop.Months[1] != 12 || shop.Months[2] != 8 {
		t.Errorf("shop: %+v", shop)
	}
	if len(shop.Services) != 2 || shop.Services[0].Name != "Amazon Relational Database Service" || shop.Services[0].Total != 30.5 {
		t.Errorf("services: %+v", shop.Services)
	}
	if rep.Total != 35.75 {
		t.Errorf("total: %v", rep.Total)
	}

	// no program tag: services only; no account filter without an account number
	f = &fakeCE{pages: []*costexplorer.GetCostAndUsageOutput{{ResultsByTime: []cetypes.ResultByTime{
		month("2026-11-01", true, group("4", "Amazon Simple Storage Service")),
	}}}}
	rep, err = costReport(context.Background(), f, "", "", now)
	if err != nil || len(f.calls[0].GroupBy) != 1 || f.calls[0].Filter != nil || len(rep.Programs) != 1 || rep.Programs[0].Services[0].Total != 4 {
		t.Fatalf("services only: %v %+v", err, rep)
	}

	// paid requests are bounded
	f = &fakeCE{}
	for range maxCostPages + 2 {
		f.pages = append(f.pages, &costexplorer.GetCostAndUsageOutput{NextPageToken: aws.String("more")})
	}
	if rep, err = costReport(context.Background(), f, "", "app", now); err != nil || len(f.calls) != maxCostPages || !rep.Truncated {
		t.Fatalf("bounded: %v %d calls", err, len(f.calls))
	}

	for code, want := range map[string]string{"AccessDeniedException": "costs_denied", "DataUnavailableException": "costs_unavailable", "LimitExceededException": "aws_error"} {
		_, err := costReport(context.Background(), &fakeCE{err: &smithy.GenericAPIError{Code: code, Message: "no"}}, "", "app", now)
		var ce *CostError
		if !errors.As(err, &ce) || ce.Code != want {
			t.Errorf("%s: %v", code, err)
		}
	}
}
