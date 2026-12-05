package scanner

import (
	"context"
	"errors"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/costexplorer"
	cetypes "github.com/aws/aws-sdk-go-v2/service/costexplorer/types"
	"github.com/aws/smithy-go"

	"archanalyser/internal/awsx"
	"archanalyser/internal/store"
)

// CostAPI is the part of the Cost Explorer client used here.
type CostAPI interface {
	GetCostAndUsage(ctx context.Context, in *costexplorer.GetCostAndUsageInput, opts ...func(*costexplorer.Options)) (*costexplorer.GetCostAndUsageOutput, error)
}

// CostLine is the cost of a program, or of an AWS service within it, month by month.
type CostLine struct {
	Name     string     `json:"name"` // program: empty for resources without the tag
	Total    float64    `json:"total"`
	Months   []float64  `json:"months"`
	Services []CostLine `json:"services,omitempty"`
}

// CostReport is the monthly cost of an account by program tag value and AWS service.
type CostReport struct {
	TagKey    string     `json:"tagKey,omitempty"` // empty: no program tag, by service only
	Account   string     `json:"account,omitempty"`
	Currency  string     `json:"currency"`
	Months    []string   `json:"months"`    // 2026-09
	Estimated bool       `json:"estimated"` // the current month is not closed
	Truncated bool       `json:"truncated"` // more pages than maxCostPages
	Total     float64    `json:"total"`
	Programs  []CostLine `json:"programs"`
	Requests  int        `json:"requests"` // paid Cost Explorer requests
	FetchedAt time.Time  `json:"fetchedAt"`
}

// CostError explains why the costs cannot be read. Code: costs_denied (ce:GetCostAndUsage
// refused), costs_unavailable (Cost Explorer not enabled on the account, or no data yet),
// aws_error.
type CostError struct {
	Code string
	Err  error
}

func (e *CostError) Error() string { return CleanError(e.Err) }

// maxCostPages bounds the paid requests of one report (0.01 USD each).
const maxCostPages = 10

var reAccountID = regexp.MustCompile(`^\d{12}$`)

// Costs reads the cost of the account of a connection over the last three months (the
// current one up to yesterday), by program tag value and AWS service. Every request costs
// 0.01 USD: call it only for connections where costs are enabled.
func (r *Runner) Costs(ctx context.Context, c *store.Connection, tagKey string, now time.Time) (*CostReport, error) {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	cfg, err := r.Config(ctx, c, nil)
	if err != nil {
		return nil, &CostError{Code: "aws_error", Err: err}
	}
	cfg.Region = "us-east-1" // Cost Explorer has a single endpoint
	var api CostAPI = costexplorer.NewFromConfig(cfg)
	if r.CostClient != nil {
		api = r.CostClient(cfg)
	}
	return costReport(ctx, api, c.AccountID, tagKey, now)
}

func costReport(ctx context.Context, api CostAPI, account, tagKey string, now time.Time) (*CostReport, error) {
	now = now.UTC()
	end := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC) // exclusive
	start := time.Date(now.Year(), now.Month()-2, 1, 0, 0, 0, 0, time.UTC)
	in := &costexplorer.GetCostAndUsageInput{
		TimePeriod:  &cetypes.DateInterval{Start: aws.String(start.Format(time.DateOnly)), End: aws.String(end.Format(time.DateOnly))},
		Granularity: cetypes.GranularityMonthly,
		Metrics:     []string{"UnblendedCost"},
		GroupBy:     []cetypes.GroupDefinition{{Type: cetypes.GroupDefinitionTypeDimension, Key: aws.String("SERVICE")}},
	}
	if tagKey != "" {
		in.GroupBy = append([]cetypes.GroupDefinition{{Type: cetypes.GroupDefinitionTypeTag, Key: aws.String(tagKey)}}, in.GroupBy...)
	}
	// a management account sees the whole organization: keep the connection's account only
	if reAccountID.MatchString(account) {
		in.Filter = &cetypes.Expression{Dimensions: &cetypes.DimensionValues{Key: cetypes.DimensionLinkedAccount, Values: []string{account}}}
	}
	rep := &CostReport{TagKey: tagKey, Account: account, Currency: "USD", Months: []string{}, Programs: []CostLine{}, FetchedAt: now}
	index := map[string]int{}
	for m := start; m.Before(end); m = m.AddDate(0, 1, 0) {
		index[m.Format("2006-01")] = len(rep.Months)
		rep.Months = append(rep.Months, m.Format("2006-01"))
	}
	type cell struct{ program, service string }
	cells := map[cell][]float64{}
	for {
		if rep.Requests == maxCostPages {
			rep.Truncated = true
			break
		}
		out, err := api.GetCostAndUsage(ctx, in)
		rep.Requests++
		if err != nil {
			return nil, costError(err)
		}
		for _, res := range out.ResultsByTime {
			if res.TimePeriod == nil {
				continue
			}
			start := aws.ToString(res.TimePeriod.Start)
			if len(start) < 7 {
				continue
			}
			i, ok := index[start[:7]]
			if !ok {
				continue
			}
			rep.Estimated = rep.Estimated || res.Estimated
			for _, g := range res.Groups {
				var k cell
				switch {
				case tagKey != "" && len(g.Keys) == 2:
					// tag groups read "key$value"; an empty value means "without the tag"
					_, value, _ := strings.Cut(g.Keys[0], "$")
					k = cell{value, g.Keys[1]}
				case tagKey == "" && len(g.Keys) == 1:
					k = cell{"", g.Keys[0]}
				default:
					continue
				}
				m := g.Metrics["UnblendedCost"]
				amount, err := strconv.ParseFloat(aws.ToString(m.Amount), 64)
				if err != nil || amount == 0 {
					continue
				}
				if u := aws.ToString(m.Unit); u != "" {
					rep.Currency = u
				}
				if cells[k] == nil {
					cells[k] = make([]float64, len(rep.Months))
				}
				cells[k][i] += amount
			}
		}
		if aws.ToString(out.NextPageToken) == "" {
			break
		}
		in.NextPageToken = out.NextPageToken
	}
	programs := map[string]*CostLine{}
	for k, months := range cells {
		p := programs[k.program]
		if p == nil {
			p = &CostLine{Name: k.program, Months: make([]float64, len(rep.Months))}
			programs[k.program] = p
		}
		s := CostLine{Name: k.service, Months: months}
		for i, v := range months {
			s.Total += v
			p.Months[i] += v
		}
		p.Total += s.Total
		p.Services = append(p.Services, s)
	}
	for _, p := range programs {
		sortCosts(p.Services)
		rep.Total += p.Total
		rep.Programs = append(rep.Programs, *p)
	}
	sortCosts(rep.Programs)
	rep.Total = cents(rep.Total)
	for i := range rep.Programs {
		roundLine(&rep.Programs[i])
	}
	return rep, nil
}

// sortCosts puts the most expensive first; resources without the program tag last.
func sortCosts(lines []CostLine) {
	sort.Slice(lines, func(i, j int) bool {
		a, b := lines[i], lines[j]
		if (a.Name == "") != (b.Name == "") {
			return b.Name == ""
		}
		return a.Total > b.Total || a.Total == b.Total && a.Name < b.Name
	})
}

func roundLine(l *CostLine) {
	l.Total = cents(l.Total)
	for i, v := range l.Months {
		l.Months[i] = cents(v)
	}
	for i := range l.Services {
		roundLine(&l.Services[i])
	}
}

func cents(v float64) float64 { return math.Round(v*100) / 100 }

func costError(err error) error {
	var ae smithy.APIError
	switch {
	case awsx.IsDenied(err):
		return &CostError{Code: "costs_denied", Err: err}
	case errors.As(err, &ae) && ae.ErrorCode() == "DataUnavailableException":
		return &CostError{Code: "costs_unavailable", Err: err}
	}
	return &CostError{Code: "aws_error", Err: err}
}
