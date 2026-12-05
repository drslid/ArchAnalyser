package server

import (
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"archanalyser/internal/scanner"
	"archanalyser/internal/store"
	"archanalyser/internal/totp"
)

// signedInAdmin creates the first administrator with the setup code, with 2-Step Verification.
func signedInAdmin(t *testing.T, srv *Server, ts *httptest.Server) *client {
	t.Helper()
	token, err := srv.SetupCode()
	if err != nil {
		t.Fatal(err)
	}
	admin := newClient(t, ts.URL)
	if code := admin.do("POST", "/api/setup", map[string]string{"token": token, "email": "admin@example.com", "name": "Ada", "password": "correct horse battery"}, nil); code != 200 {
		t.Fatalf("setup: %d", code)
	}
	admin.refreshCSRF()
	var enroll struct{ Secret string }
	if code := admin.do("POST", "/api/auth/mfa/enroll", nil, &enroll); code != 200 {
		t.Fatalf("enroll: %d", code)
	}
	otp, _ := totp.Code(enroll.Secret, time.Now())
	if code := admin.do("POST", "/api/auth/mfa/confirm", map[string]string{"code": otp}, nil); code != 200 {
		t.Fatalf("confirm: %d", code)
	}
	return admin
}

func TestOrganizationImport(t *testing.T) {
	srv, ts := setup(t)
	admin := signedInAdmin(t, srv, ts)
	var sp store.Space
	if code := admin.do("POST", "/api/spaces", map[string]string{"name": "Org"}, &sp); code != 201 {
		t.Fatalf("space: %d", code)
	}
	var org, shop store.Connection
	admin.do("POST", "/api/spaces/"+sp.ID+"/connections", map[string]string{"name": "Management", "method": "role", "roleArn": "arn:aws:iam::111111111111:role/ArchAnalyserReadOnly"}, &org)
	admin.do("POST", "/api/spaces/"+sp.ID+"/connections", map[string]string{"name": "Shop", "method": "role", "roleArn": "arn:aws:iam::222222222222:role/Manual"}, &shop)
	srv.orgLookup = func(_ context.Context, c *store.Connection) (*scanner.Organization, error) {
		if c.ID != org.ID {
			return nil, &scanner.OrgError{Code: "org_not_management", ManagementAccount: "111111111111", Err: errors.New("AccessDeniedException")}
		}
		return &scanner.Organization{ID: "o-abc", ManagementAccount: "111111111111", Partition: "aws", RootID: "r-ab12", Accounts: []scanner.OrgAccount{
			{ID: "111111111111", Name: "Management", State: "ACTIVE"},
			{ID: "222222222222", Name: "Shop", State: "ACTIVE"},
			{ID: "333333333333", Name: "Data", State: "ACTIVE"},
			{ID: "444444444444", Name: "Old", State: "SUSPENDED"},
		}}, nil
	}

	type account struct {
		ID           string `json:"id"`
		Management   bool   `json:"management"`
		ConnectionID string `json:"connectionId"`
	}
	var got struct {
		ExternalID string    `json:"externalId"`
		CLI        string    `json:"cli"`
		Template   string    `json:"cloudformation"`
		Accounts   []account `json:"accounts"`
	}
	if code := admin.do("GET", "/api/connections/"+org.ID+"/organization", nil, &got); code != 200 || len(got.Accounts) != 4 {
		t.Fatalf("organization: %d %+v", code, got)
	}
	if !strings.HasPrefix(got.ExternalID, "aa-org-") || !strings.Contains(got.CLI, "OrganizationalUnitIds=r-ab12") || !strings.Contains(got.CLI, got.ExternalID) || !strings.Contains(got.Template, "RoleName: ArchAnalyserReadOnly") {
		t.Fatalf("setup: %+v", got)
	}
	if a := got.Accounts[0]; !a.Management || a.ConnectionID != org.ID {
		t.Fatalf("management account: %+v", a)
	}
	if a := got.Accounts[1]; a.ConnectionID != shop.ID {
		t.Fatalf("account already connected: %+v", a)
	}
	if a := got.Accounts[2]; a.ConnectionID != "" {
		t.Fatalf("new account: %+v", a)
	}
	var again struct {
		ExternalID string `json:"externalId"`
	}
	admin.do("GET", "/api/connections/"+org.ID+"/organization", nil, &again)
	if again.ExternalID != got.ExternalID {
		t.Fatalf("External ID changed: %q -> %q", got.ExternalID, again.ExternalID)
	}

	var imported []struct {
		Connection store.Connection `json:"connection"`
		ProjectID  string           `json:"projectId"`
	}
	body := map[string]any{"accounts": []string{"222222222222", "333333333333", "444444444444"}, "regions": "eu-west-1", "projects": true}
	if code := admin.do("POST", "/api/connections/"+org.ID+"/organization/import", body, &imported); code != 201 || len(imported) != 1 {
		t.Fatalf("import: %d %+v", code, imported)
	}
	c := imported[0].Connection
	if c.Name != "Data" || c.Method != "role" || c.RoleARN != "arn:aws:iam::333333333333:role/ArchAnalyserReadOnly" || c.ExternalID != got.ExternalID ||
		c.ParentID != org.ID || c.Regions != "eu-west-1" || c.AccountID != "333333333333" {
		t.Fatalf("member connection: %+v", c)
	}
	p, err := srv.Store.GetProject(imported[0].ProjectID)
	if err != nil || p.ConnectionID != c.ID || p.Name != "Data" {
		t.Fatalf("member project: %v %+v", err, p)
	}
	if code := admin.do("POST", "/api/connections/"+org.ID+"/organization/import", body, &imported); code != 201 || len(imported) != 0 {
		t.Fatalf("second import: %d %+v", code, imported)
	}

	var failure struct{ Code, ManagementAccountID string }
	if code := admin.do("GET", "/api/connections/"+shop.ID+"/organization", nil, &failure); code != 400 || failure.Code != "org_not_management" || failure.ManagementAccountID != "111111111111" {
		t.Fatalf("member account: %d %+v", code, failure)
	}
}
