package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"archanalyser/internal/scanner"
	"archanalyser/internal/secret"
	"archanalyser/internal/store"
	"archanalyser/internal/totp"
)

type client struct {
	t    *testing.T
	base string
	http *http.Client
	csrf string
}

func newClient(t *testing.T, base string) *client {
	jar, _ := cookiejar.New(nil)
	return &client{t: t, base: base, http: &http.Client{Jar: jar}}
}

func (c *client) do(method, path string, body any, out any) int {
	c.t.Helper()
	var rd *bytes.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	} else {
		rd = bytes.NewReader(nil)
	}
	req, _ := http.NewRequest(method, c.base+path, rd)
	req.Header.Set("Content-Type", "application/json")
	if c.csrf != "" {
		req.Header.Set("X-CSRF-Token", c.csrf)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer resp.Body.Close()
	if out != nil {
		json.NewDecoder(resp.Body).Decode(out)
	}
	return resp.StatusCode
}

func (c *client) refreshCSRF() {
	var me struct {
		CSRF string `json:"csrf"`
	}
	c.do("GET", "/api/auth/me", nil, &me)
	c.csrf = me.CSRF
}

func setup(t *testing.T) (*Server, *httptest.Server) {
	dir := t.TempDir()
	box, _, err := secret.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	srv, err := New(st, box, scanner.New(st, box), "test", nil)
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return srv, ts
}

func TestSetupForcesMFA(t *testing.T) {
	srv, ts := setup(t)
	set := srv.Settings()
	set.Security.MFA = "off"
	if err := srv.saveSettings(set); err != nil {
		t.Fatal(err)
	}
	code, _ := srv.SetupCode()
	var stage struct{ Stage string }
	if st := newClient(t, ts.URL).do("POST", "/api/setup", map[string]string{"token": code, "email": "a@example.com", "password": "correct horse battery"}, &stage); st != 200 || stage.Stage != "mfa-setup" {
		t.Fatalf("the first administrator must set up two-step verification even with the policy off: %d %q", st, stage.Stage)
	}
	if again, _ := srv.SetupCode(); again != "" {
		t.Fatalf("setup code issued after setup: %q", again)
	}
}

func TestFlow(t *testing.T) {
	srv, ts := setup(t)
	token, err := srv.SetupCode()
	if err != nil || !regexp.MustCompile(`^[0-9A-HJKMNP-TV-Z]{4}-[0-9A-HJKMNP-TV-Z]{4}-[0-9A-HJKMNP-TV-Z]{4}$`).MatchString(token) {
		t.Fatalf("setup code %q: %v", token, err)
	}

	admin := newClient(t, ts.URL)
	if code := admin.do("POST", "/api/setup/check", map[string]string{"token": "WRONG-CODE-0000"}, nil); code != 401 {
		t.Fatalf("bad setup code passed the check: %d", code)
	}
	typed := strings.ToLower(strings.ReplaceAll(token, "-", " "))
	if code := admin.do("POST", "/api/setup/check", map[string]string{"token": typed}, nil); code != 204 {
		t.Fatalf("setup code typed in lower case with spaces refused: %d", code)
	}
	if code := admin.do("POST", "/api/setup", map[string]string{"token": "wrong", "email": "a@example.com", "password": "correct horse battery"}, nil); code != 401 {
		t.Fatalf("bad setup token accepted: %d", code)
	}
	if code := admin.do("POST", "/api/setup", map[string]string{"token": token, "email": "a@example.com", "password": "short"}, nil); code != 400 {
		t.Fatalf("weak password accepted: %d", code)
	}
	var stage struct{ Stage string }
	if code := admin.do("POST", "/api/setup", map[string]string{"token": typed, "email": "Admin@Example.com", "name": "Ada", "password": "correct horse battery"}, &stage); code != 200 {
		t.Fatalf("setup: %d", code)
	}
	if stage.Stage != "mfa-setup" {
		t.Fatalf("admins must enrol MFA by default, got %q", stage.Stage)
	}
	if code := admin.do("POST", "/api/setup", map[string]string{"token": token, "email": "b@example.com", "password": "correct horse battery"}, nil); code != 409 {
		t.Fatalf("second setup accepted: %d", code)
	}
	admin.refreshCSRF()
	if code := admin.do("GET", "/api/spaces", nil, nil); code != 401 {
		t.Fatalf("API usable before MFA: %d", code)
	}
	var enroll struct{ Secret, URL string }
	if code := admin.do("POST", "/api/auth/mfa/enroll", nil, &enroll); code != 200 || enroll.Secret == "" {
		t.Fatalf("enroll: %d", code)
	}
	if code := admin.do("POST", "/api/auth/mfa/confirm", map[string]string{"code": "000000"}, nil); code != 400 {
		t.Fatalf("wrong code accepted: %d", code)
	}
	otp, _ := totp.Code(enroll.Secret, time.Now())
	if code := admin.do("POST", "/api/auth/mfa/confirm", map[string]string{"code": otp}, &stage); code != 200 || stage.Stage != "ok" {
		t.Fatalf("confirm: %d %q", code, stage.Stage)
	}

	// CSRF is required for cookie writes
	csrf := admin.csrf
	admin.csrf = ""
	if code := admin.do("POST", "/api/spaces", map[string]string{"name": "Team"}, nil); code != 403 {
		t.Fatalf("write without CSRF accepted: %d", code)
	}
	admin.csrf = csrf

	var sp store.Space
	if code := admin.do("POST", "/api/spaces", map[string]string{"name": "Horizon"}, &sp); code != 201 {
		t.Fatalf("create space: %d", code)
	}
	var conn map[string]any
	if code := admin.do("POST", "/api/spaces/"+sp.ID+"/connections", map[string]string{
		"name": "DEV", "method": "keys", "accessKeyId": "AKIA" + "ABCDEFGHIJKLMNOP", "secretKey": "abcdefghijklmnopqrstuvwxyz" + "0123456789ABCD", "regions": "eu-central-1"}, &conn); code != 201 {
		t.Fatalf("create connection: %d %v", code, conn)
	}
	if _, ok := conn["secretKey"]; ok || conn["hasSecret"] != true {
		t.Fatalf("secret leaked or missing: %v", conn)
	}
	stored, _ := srv.Store.GetConnection(conn["id"].(string))
	if !strings.HasPrefix(stored.SecretKey, "enc:v1:") {
		t.Fatal("secret key not encrypted at rest")
	}
	var role map[string]any
	if code := admin.do("POST", "/api/spaces/"+sp.ID+"/connections", map[string]string{"name": "PROD", "method": "role", "regions": "all"}, &role); code != 201 {
		t.Fatalf("create role connection: %d", code)
	}
	if !strings.HasPrefix(role["externalId"].(string), "aa-") {
		t.Fatalf("external ID not generated: %v", role)
	}
	if code := admin.do("POST", "/api/spaces/"+sp.ID+"/connections", map[string]string{"name": "X", "method": "profile", "profile": "default"}, nil); code != 400 {
		t.Fatalf("profile accepted while disabled: %d", code)
	}
	var p store.Project
	if code := admin.do("POST", "/api/spaces/"+sp.ID+"/projects", map[string]any{"name": "DocIbis", "connectionId": role["id"], "tags": []string{"prod", "prod", " web "}}, &p); code != 201 {
		t.Fatalf("create project: %d", code)
	}
	if len(p.Tags) != 2 {
		t.Fatalf("tags not cleaned: %v", p.Tags)
	}
	if code := admin.do("POST", "/api/projects/"+p.ID+"/scans", nil, nil); code != 400 {
		t.Fatalf("scan started without role ARN: %d", code)
	}

	// invite a reader and sign in as them
	var inv struct {
		Link string
		User store.User
	}
	if code := admin.do("POST", "/api/admin/users", map[string]any{"email": "reader@example.com", "role": "reader", "spaces": []string{sp.ID}}, &inv); code != 201 {
		t.Fatalf("invite: %d", code)
	}
	itoken := inv.Link[strings.Index(inv.Link, "#token=")+7:]
	reader := newClient(t, ts.URL)
	if code := reader.do("POST", "/api/auth/password", map[string]string{"token": itoken, "kind": "invite", "password": "another good passphrase"}, &stage); code != 200 || stage.Stage != "ok" {
		t.Fatalf("accept invite: %d %q", code, stage.Stage)
	}
	if code := reader.do("POST", "/api/auth/password", map[string]string{"token": itoken, "kind": "invite", "password": "another good passphrase"}, nil); code != 404 {
		t.Fatalf("invite token reused: %d", code)
	}
	reader.refreshCSRF()
	var projects []store.Project
	if code := reader.do("GET", "/api/projects", nil, &projects); code != 200 || len(projects) != 1 {
		t.Fatalf("reader projects: %d %d", code, len(projects))
	}
	if code := reader.do("POST", "/api/spaces", map[string]string{"name": "Mine"}, nil); code != 403 {
		t.Fatalf("reader created a space: %d", code)
	}
	if code := reader.do("POST", "/api/projects/"+p.ID+"/scans", nil, nil); code != 403 {
		t.Fatalf("reader started a scan: %d", code)
	}
	var conns []map[string]any
	reader.do("GET", "/api/spaces/"+sp.ID+"/connections", nil, &conns)
	for _, c := range conns {
		if c["externalId"] != "" {
			t.Fatalf("external ID shown to a reader: %v", c)
		}
	}
	// every connection of the readable spaces, with the projects that use them
	type item struct {
		ID, Name, SpaceName, ExternalID string
		CanWrite                        bool
		Projects                        []struct{ ID, Name string }
	}
	for _, who := range []*client{admin, reader} {
		var all []item
		if code := who.do("GET", "/api/connections", nil, &all); code != 200 || len(all) != 2 {
			t.Fatalf("all connections: %d %+v", code, all)
		}
		for _, c := range all {
			if c.SpaceName != "Horizon" || c.CanWrite != (who == admin) || c.Name == "PROD" && (len(c.Projects) != 1 || c.Projects[0].Name != "DocIbis") {
				t.Fatalf("connection item: %+v", c)
			}
			if who == reader && c.ExternalID != "" {
				t.Fatalf("external ID shown to a reader: %+v", c)
			}
		}
	}
	if code := reader.do("GET", "/api/admin/users", nil, nil); code != 403 {
		t.Fatalf("reader listed users: %d", code)
	}

	// lockout after repeated failures
	bad := newClient(t, ts.URL)
	for i := 0; i < 5; i++ {
		bad.do("POST", "/api/auth/login", map[string]string{"email": "reader@example.com", "password": "nope"}, nil)
	}
	var e apiError
	if code := bad.do("POST", "/api/auth/login", map[string]string{"email": "reader@example.com", "password": "another good passphrase"}, &e); code != 401 || e.Code != "locked" {
		t.Fatalf("no lockout: %d %v", code, e)
	}

	// last admin protection
	var users []store.User
	admin.do("GET", "/api/admin/users", nil, &users)
	for _, u := range users {
		if u.Role == "admin" {
			if code := admin.do("PUT", "/api/admin/users/"+u.ID, map[string]any{"name": u.Name, "role": "reader"}, nil); code != 409 {
				t.Fatalf("last admin demoted: %d", code)
			}
		}
	}

	// API key: bearer works without CSRF, value never listed
	var key struct {
		Value string `json:"value"`
	}
	if code := admin.do("POST", "/api/me/keys", map[string]any{"name": "ci"}, &key); code != 201 || !strings.HasPrefix(key.Value, "aak_") {
		t.Fatalf("api key: %d", code)
	}
	req, _ := http.NewRequest("GET", ts.URL+"/api/spaces", nil)
	req.Header.Set("Authorization", "Bearer "+key.Value)
	resp, err := http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("api key rejected: %v %d", err, resp.StatusCode)
	}
	resp.Body.Close()

	// audit trail
	var audit struct {
		Entries []store.AuditEntry
		Total   int
	}
	admin.do("GET", "/api/admin/audit?limit=500", nil, &audit)
	seen := map[string]bool{}
	for _, en := range audit.Entries {
		seen[en.Action] = true
	}
	for _, want := range []string{"setup.done", "user.mfa.enabled", "space.created", "connection.created", "user.invited", "user.invite.accepted", "auth.login.failed"} {
		if !seen[want] {
			t.Errorf("audit misses %s", want)
		}
	}
}

func TestSettingsSecretsMasked(t *testing.T) {
	srv, _ := setup(t)
	set := srv.Settings()
	set.Mail.Password = "smtp-secret"
	set.AI.APIKey = "ai-secret"
	if err := srv.saveSettings(set); err != nil {
		t.Fatal(err)
	}
	var raw string
	srv.Store.DB.QueryRow(`SELECT value FROM settings WHERE key = 'settings'`).Scan(&raw)
	if strings.Contains(raw, "smtp-secret") || strings.Contains(raw, "ai-secret") {
		t.Fatal("secrets stored in clear")
	}
	if err := srv.loadSettings(); err != nil {
		t.Fatal(err)
	}
	if srv.Settings().Mail.Password != "smtp-secret" {
		t.Fatal("secret not restored")
	}
	rec := httptest.NewRecorder()
	srv.handleGetSettings(rec, httptest.NewRequest("GET", "/", nil), nil)
	if strings.Contains(rec.Body.String(), "secret\"") || strings.Contains(rec.Body.String(), "smtp-secret") {
		t.Fatalf("secret returned: %s", rec.Body.String())
	}
}

func TestRoleARNFromSession(t *testing.T) {
	got := roleARNFromSession("arn:aws:sts::123456789012:assumed-role/ArchRunner/i-0abc")
	if got != "arn:aws:iam::123456789012:role/ArchRunner" {
		t.Fatal(got)
	}
}
