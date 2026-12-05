package server

// AWS Organizations: an organization connection (management account or delegated administrator)
// lists the member accounts, gives the StackSet that deploys the read-only role in all of them, and
// imports accounts as role connections, with a project each, in one go. The member roles are
// assumed directly by the base identity of the organization connection (its named profile, or the
// server's own identity), never through the organization connection's role.

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"archanalyser/internal/awsx"
	"archanalyser/internal/catalog"
	"archanalyser/internal/engine"
	"archanalyser/internal/scanner"
	"archanalyser/internal/secret"
	"archanalyser/internal/store"
)

// orgBaseProfile is the named profile whose identity assumes the member roles: the profile of the
// organization connection when it uses one, otherwise none (the server's own identity).
func orgBaseProfile(c *store.Connection) string {
	if c.Method == store.MethodRole || c.Method == store.MethodProfile {
		return c.Profile
	}
	return ""
}

// basePrincipal returns the ARN the member roles must trust, or why it is unknown.
func (s *Server) basePrincipal(ctx context.Context, profile string) (string, string) {
	if profile == "" {
		_, arn, idErr := s.serverIdentity(ctx)
		return arn, idErr
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cfg, err := awsx.Load(ctx, awsx.Options{Profile: profile}, nil)
	if err == nil {
		var arn string
		if _, arn, err = engine.Identify(ctx, cfg); err == nil {
			return roleARNFromSession(arn), ""
		}
	}
	return "", "cannot read the identity of the profile " + profile
}

// connAccount is the AWS account a connection reaches, when known.
func connAccount(c *store.Connection) string {
	if c.AccountID != "" {
		return c.AccountID
	}
	if parts := strings.Split(c.RoleARN, ":"); len(parts) > 4 {
		return parts[4]
	}
	return ""
}

// accountConnections maps the AWS accounts already reached in a space to one of their connections.
func (s *Server) accountConnections(spaceID string) (map[string]*store.Connection, error) {
	conns, err := s.Store.ListConnections(spaceID)
	if err != nil {
		return nil, err
	}
	out := map[string]*store.Connection{}
	for _, k := range conns {
		if id := connAccount(k); id != "" && out[id] == nil {
			out[id] = k
		}
	}
	return out, nil
}

func stackSetCLI(principal, externalID, rootID, region string) string {
	return "aws cloudformation activate-organizations-access\n\n" +
		"aws cloudformation create-stack-set --stack-set-name " + catalog.RoleName + " \\\n" +
		"  --template-body file://archanalyser-role.yaml --capabilities CAPABILITY_NAMED_IAM \\\n" +
		"  --permission-model SERVICE_MANAGED --auto-deployment Enabled=true,RetainStacksOnAccountRemoval=false \\\n" +
		"  --parameters ParameterKey=TrustedPrincipal,ParameterValue=" + orPlaceholder(principal, "<principal ARN>") +
		" ParameterKey=ExternalId,ParameterValue=" + externalID + "\n\n" +
		"aws cloudformation create-stack-instances --stack-set-name " + catalog.RoleName + " \\\n" +
		"  --deployment-targets OrganizationalUnitIds=" + orPlaceholder(rootID, "<root ID r-…>") + " --regions " + region
}

// orgFailure reports why the organization could not be read.
func orgFailure(w http.ResponseWriter, err error) {
	var oe *scanner.OrgError
	if errors.As(err, &oe) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": oe.Error(), "code": oe.Code, "managementAccountId": oe.ManagementAccount})
		return
	}
	writeError(w, http.StatusBadGateway, "aws_error", scanner.CleanError(err))
}

// orgAccount is a member account with the connection that already reaches it in the space.
type orgAccount struct {
	scanner.OrgAccount
	Management     bool   `json:"management,omitempty"`
	ConnectionID   string `json:"connectionId,omitempty"`
	ConnectionName string `json:"connectionName,omitempty"`
	// Imported: the connection was created from this organization connection.
	Imported bool `json:"imported,omitempty"`
}

// readOrganization loads the organization behind a writable connection, with its shared External ID.
func (s *Server) readOrganization(w http.ResponseWriter, r *http.Request, a *Auth) (*store.Connection, *scanner.Organization, string) {
	c := s.connection(w, a, r.PathValue("id"), true)
	if c == nil {
		return nil, nil, ""
	}
	if !s.limiter.allow("org:"+c.ID, 20, 10*time.Minute) {
		writeError(w, http.StatusTooManyRequests, "rate_limited", "too many requests, wait a few minutes")
		return nil, nil, ""
	}
	org, err := s.orgLookup(r.Context(), c)
	if err != nil {
		orgFailure(w, err)
		return nil, nil, ""
	}
	ext, err := s.Store.InitOrgExternalID(c.ID, "aa-org-"+secret.Token(24))
	if err != nil {
		serverError(w, err)
		return nil, nil, ""
	}
	return c, org, ext
}

func (s *Server) handleOrganization(w http.ResponseWriter, r *http.Request, a *Auth) {
	c, org, ext := s.readOrganization(w, r, a)
	if c == nil {
		return
	}
	known, err := s.accountConnections(c.SpaceID)
	if err != nil {
		serverError(w, err)
		return
	}
	accounts := make([]orgAccount, 0, len(org.Accounts))
	for _, acc := range org.Accounts {
		item := orgAccount{OrgAccount: acc, Management: acc.ID == org.ManagementAccount}
		if k := known[acc.ID]; k != nil {
			item.ConnectionID, item.ConnectionName, item.Imported = k.ID, k.Name, k.ParentID == c.ID
		}
		accounts = append(accounts, item)
	}
	principal, idErr := s.basePrincipal(r.Context(), orgBaseProfile(c))
	region := "us-east-1" // IAM is global: one Region is enough for the stack instances
	if rs := scanner.SplitRegions(c.Regions); rs[0] != "all" {
		region = rs[0]
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"id": org.ID, "managementAccountId": org.ManagementAccount, "rootId": org.RootID, "accounts": accounts,
		"roleName": catalog.RoleName, "externalId": ext, "trustedPrincipal": principal, "identityError": idErr,
		"cloudformation": catalog.RoleTemplate(principal, ext),
		"cli":            stackSetCLI(principal, ext, org.RootID, region),
	})
}

// orgImported is a member account imported as a connection (and project).
type orgImported struct {
	Connection *store.Connection `json:"connection"`
	ProjectID  string            `json:"projectId,omitempty"`
}

// handleOrgImport creates a role connection, and optionally a project, for each chosen active
// account of the organization that the space does not reach yet.
func (s *Server) handleOrgImport(w http.ResponseWriter, r *http.Request, a *Auth) {
	var in struct {
		Accounts []string `json:"accounts"`
		Regions  string   `json:"regions"`
		Projects bool     `json:"projects"`
	}
	if !decode(w, r, &in) {
		return
	}
	if len(in.Accounts) == 0 || len(in.Accounts) > 1000 {
		badRequest(w, "choose between 1 and 1000 accounts")
		return
	}
	regions, ok := validRegions(in.Regions)
	if !ok {
		badRequest(w, "invalid regions: use 'all' or a comma-separated list such as eu-central-1,eu-west-1")
		return
	}
	c, org, ext := s.readOrganization(w, r, a)
	if c == nil {
		return
	}
	known, err := s.accountConnections(c.SpaceID)
	if err != nil {
		serverError(w, err)
		return
	}
	want := map[string]bool{}
	for _, id := range in.Accounts {
		want[id] = true
	}
	out := []orgImported{}
	for _, acc := range org.Accounts {
		if !want[acc.ID] || acc.State != "ACTIVE" || known[acc.ID] != nil {
			continue
		}
		name, ok := cleanName(acc.Name, 80)
		if !ok {
			name = acc.ID
		}
		mc := &store.Connection{
			SpaceID: c.SpaceID, Name: name, Method: store.MethodRole, AccountID: acc.ID,
			RoleARN:    "arn:" + org.Partition + ":iam::" + acc.ID + ":role/" + catalog.RoleName,
			ExternalID: ext, Profile: orgBaseProfile(c), Regions: regions, CreatedBy: a.User.ID, ParentID: c.ID,
		}
		if err := s.Store.CreateConnection(mc); err != nil {
			serverError(w, err)
			return
		}
		known[acc.ID] = mc
		item := orgImported{Connection: s.connectionView(a, mc)}
		if in.Projects {
			p := &store.Project{SpaceID: c.SpaceID, ConnectionID: mc.ID, Name: name, Scope: store.Scope{Kind: "all"}, CreatedBy: a.User.ID}
			if err := s.Store.CreateProject(p); err != nil {
				serverError(w, err)
				return
			}
			item.ProjectID = p.ID
		}
		out = append(out, item)
	}
	s.audit(r, a, "organization.imported", c.Name, fmt.Sprintf("%d accounts of %s", len(out), org.ID))
	writeJSON(w, http.StatusCreated, out)
}
