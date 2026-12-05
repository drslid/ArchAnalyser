package scanner

import (
	"context"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/organizations"
	"github.com/aws/smithy-go"

	"archanalyser/internal/awsx"
	"archanalyser/internal/store"
)

// OrgAccount is a member account of an AWS organization.
type OrgAccount struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	State  string `json:"state"`
	Joined string `json:"joined,omitempty"`
}

// Organization is the AWS organization reached through a connection.
type Organization struct {
	ID                string
	ManagementAccount string
	Partition         string
	RootID            string
	Accounts          []OrgAccount
}

// OrgError explains why the accounts of an organization cannot be listed.
type OrgError struct {
	// Code: org_none (the account is not in an organization), org_denied (DescribeOrganization
	// refused), org_not_management (ListAccounts refused: not the management account or a
	// delegated administrator, or the permission is missing), aws_error.
	Code              string
	ManagementAccount string
	Err               error
}

func (e *OrgError) Error() string { return CleanError(e.Err) }

// Organization lists the accounts of the organization the connection belongs to. Only the
// management account and delegated administrators may list them (organizations:ListAccounts).
func (r *Runner) Organization(ctx context.Context, c *store.Connection) (*Organization, error) {
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	cfg, err := r.Config(ctx, c, nil)
	if err != nil {
		return nil, &OrgError{Code: "aws_error", Err: err}
	}
	oc := organizations.NewFromConfig(cfg)
	d, err := oc.DescribeOrganization(ctx, &organizations.DescribeOrganizationInput{})
	if err != nil {
		var ae smithy.APIError
		switch {
		case errors.As(err, &ae) && ae.ErrorCode() == "AWSOrganizationsNotInUseException":
			return nil, &OrgError{Code: "org_none", Err: err}
		case awsx.IsDenied(err):
			return nil, &OrgError{Code: "org_denied", Err: err}
		}
		return nil, &OrgError{Code: "aws_error", Err: err}
	}
	org := &Organization{
		ID:                aws.ToString(d.Organization.Id),
		ManagementAccount: aws.ToString(d.Organization.MasterAccountId),
		Partition:         "aws",
		Accounts:          []OrgAccount{},
	}
	if parts := strings.Split(aws.ToString(d.Organization.Arn), ":"); len(parts) > 1 && parts[1] != "" {
		org.Partition = parts[1]
	}
	pages := organizations.NewListAccountsPaginator(oc, &organizations.ListAccountsInput{})
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			code := "aws_error"
			if awsx.IsDenied(err) {
				code = "org_not_management"
			}
			return nil, &OrgError{Code: code, ManagementAccount: org.ManagementAccount, Err: err}
		}
		for _, a := range page.Accounts {
			acc := OrgAccount{ID: aws.ToString(a.Id), Name: aws.ToString(a.Name), State: string(a.State)}
			if a.JoinedTimestamp != nil {
				acc.Joined = a.JoinedTimestamp.UTC().Format(time.RFC3339)
			}
			org.Accounts = append(org.Accounts, acc)
		}
	}
	// the root identifies the whole organization as a StackSet deployment target
	if roots, err := oc.ListRoots(ctx, &organizations.ListRootsInput{}); err == nil && len(roots.Roots) > 0 {
		org.RootID = aws.ToString(roots.Roots[0].Id)
	}
	sort.Slice(org.Accounts, func(i, j int) bool {
		return strings.ToLower(org.Accounts[i].Name) < strings.ToLower(org.Accounts[j].Name)
	})
	return org, nil
}
