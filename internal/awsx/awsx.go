// Package awsx loads AWS credentials and records every API call made during a scan,
// so that refused permissions can be reported one by one.
package awsx

import (
	"context"
	"errors"
	"sort"
	"strings"
	"sync"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsmiddleware "github.com/aws/aws-sdk-go-v2/aws/middleware"
	"github.com/aws/aws-sdk-go-v2/aws/retry"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/credentials/stscreds"
	"github.com/aws/aws-sdk-go-v2/service/sts"
	"github.com/aws/smithy-go"
	"github.com/aws/smithy-go/middleware"

	"archanalyser/internal/catalog"
	"archanalyser/internal/graph"
)

// Options selects the identity used to scan an account.
type Options struct {
	Profile         string
	RoleARN         string
	ExternalID      string
	Region          string
	AccessKeyID     string // static keys (optional session token)
	SecretAccessKey string
	SessionToken    string
}

// Load returns a config with adaptive retries, optional role assumption and call recording.
func Load(ctx context.Context, o Options, rec *Recorder) (aws.Config, error) {
	region := o.Region
	if region == "" {
		region = "eu-central-1"
	}
	opts := []func(*config.LoadOptions) error{
		config.WithRegion(region),
		config.WithRetryer(func() aws.Retryer {
			return retry.AddWithMaxAttempts(retry.NewAdaptiveMode(), 10)
		}),
	}
	if o.Profile != "" {
		opts = append(opts, config.WithSharedConfigProfile(o.Profile))
	}
	if o.AccessKeyID != "" {
		opts = append(opts, config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(o.AccessKeyID, o.SecretAccessKey, o.SessionToken)))
	}
	cfg, err := config.LoadDefaultConfig(ctx, opts...)
	if err != nil {
		return cfg, err
	}
	if o.RoleARN != "" {
		prov := stscreds.NewAssumeRoleProvider(sts.NewFromConfig(cfg), o.RoleARN, func(ao *stscreds.AssumeRoleOptions) {
			ao.RoleSessionName = "archanalyser"
			if o.ExternalID != "" {
				ao.ExternalID = aws.String(o.ExternalID)
			}
		})
		cfg.Credentials = aws.NewCredentialsCache(prov)
	}
	if rec != nil {
		cfg.APIOptions = append(cfg.APIOptions, rec.middleware)
	}
	return cfg, nil
}

// Recorder aggregates call outcomes per (action, region).
type Recorder struct {
	mu    sync.Mutex
	calls map[string]*graph.Call
}

func NewRecorder() *Recorder { return &Recorder{calls: map[string]*graph.Call{}} }

func (r *Recorder) middleware(stack *middleware.Stack) error {
	return stack.Initialize.Add(middleware.InitializeMiddlewareFunc("ArchAnalyserRecorder",
		func(ctx context.Context, in middleware.InitializeInput, next middleware.InitializeHandler) (middleware.InitializeOutput, middleware.Metadata, error) {
			out, md, err := next.HandleInitialize(ctx, in)
			r.record(awsmiddleware.GetServiceID(ctx), awsmiddleware.GetOperationName(ctx), awsmiddleware.GetRegion(ctx), err)
			return out, md, err
		}), middleware.After)
}

func (r *Recorder) record(service, op, region string, err error) {
	action := catalog.ActionFor(service, op)
	if catalog.IsGlobal(action) {
		region = ""
	}
	key := action + "|" + region
	r.mu.Lock()
	defer r.mu.Unlock()
	c := r.calls[key]
	if c == nil {
		c = &graph.Call{Service: service, Operation: op, Action: action, Region: region}
		r.calls[key] = c
	}
	switch {
	case err == nil:
		c.OK++
	case IsDenied(err):
		c.Denied++
		c.LastError = shortError(err)
	case IsNotFound(err):
		c.OK++ // the call was allowed; the resource simply has no such configuration
	default:
		c.Failed++
		c.LastError = shortError(err)
	}
}

// Calls returns the aggregated calls sorted by action then region.
func (r *Recorder) Calls() []graph.Call {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]graph.Call, 0, len(r.calls))
	for _, c := range r.calls {
		out = append(out, *c)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Action != out[j].Action {
			return out[i].Action < out[j].Action
		}
		return out[i].Region < out[j].Region
	})
	return out
}

var deniedCodes = map[string]bool{
	"AccessDenied": true, "AccessDeniedException": true, "UnauthorizedOperation": true,
	"UnauthorizedException": true, "AuthorizationError": true, "AuthorizationErrorException": true,
	"Forbidden": true, "ForbiddenException": true, "NotAuthorized": true, "AuthFailure": true,
	"InvalidClientTokenId": true, "UnrecognizedClientException": true, "OptInRequired": true,
}

// IsDenied reports whether err is a permission refusal.
func IsDenied(err error) bool {
	var ae smithy.APIError
	if errors.As(err, &ae) {
		return deniedCodes[ae.ErrorCode()]
	}
	return false
}

// IsNotFound reports "no such configuration" answers (e.g. no encryption on a bucket).
func IsNotFound(err error) bool {
	var ae smithy.APIError
	if !errors.As(err, &ae) {
		return false
	}
	code := ae.ErrorCode()
	return strings.HasPrefix(code, "NoSuch") || strings.HasSuffix(code, "NotFound") ||
		strings.HasSuffix(code, "NotFoundException") || code == "ResourceNotFoundException" ||
		code == "ServerSideEncryptionConfigurationNotFoundError" || code == "NoSuchPublicAccessBlockConfiguration"
}

func shortError(err error) string {
	var ae smithy.APIError
	if errors.As(err, &ae) {
		msg := ae.ErrorMessage()
		if len(msg) > 300 {
			msg = msg[:300]
		}
		return ae.ErrorCode() + ": " + msg
	}
	s := err.Error()
	if len(s) > 300 {
		s = s[:300]
	}
	return s
}
