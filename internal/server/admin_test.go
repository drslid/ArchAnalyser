package server

import (
	"testing"

	"archanalyser/internal/store"
)

func TestAdminUsersSpacesAndAudit(t *testing.T) {
	srv, ts := setup(t)
	admin := signedInAdmin(t, srv, ts)
	var alpha, beta store.Space
	admin.do("POST", "/api/spaces", map[string]string{"name": "Alpha"}, &alpha)
	admin.do("POST", "/api/spaces", map[string]string{"name": "Beta"}, &beta)
	var created struct{ User store.User }
	if code := admin.do("POST", "/api/admin/users", map[string]any{"email": "reader@example.com", "role": "reader", "spaces": []string{alpha.ID}}, &created); code != 201 {
		t.Fatalf("invite: %d", code)
	}

	type item struct {
		ID      string           `json:"id"`
		Email   string           `json:"email"`
		LastWeb string           `json:"lastWeb"`
		Spaces  []store.SpaceRef `json:"spaces"`
	}
	list := func() map[string]item {
		var users []item
		if code := admin.do("GET", "/api/admin/users", nil, &users); code != 200 {
			t.Fatalf("users: %d", code)
		}
		out := map[string]item{}
		for _, u := range users {
			out[u.Email] = u
		}
		return out
	}
	users := list()
	if users["admin@example.com"].LastWeb == "" {
		t.Fatal("the web activity of the administrator is not recorded")
	}
	if sp := users["reader@example.com"].Spaces; len(sp) != 1 || sp[0].Name != "Alpha" {
		t.Fatalf("spaces of the invited user: %+v", sp)
	}

	body := map[string]any{"name": "Rita", "role": "reader", "disabled": false, "spaces": []string{beta.ID}}
	if code := admin.do("PUT", "/api/admin/users/"+created.User.ID, body, nil); code != 200 {
		t.Fatalf("update: %d", code)
	}
	if srv.Store.IsMember(alpha.ID, created.User.ID) || !srv.Store.IsMember(beta.ID, created.User.ID) {
		t.Fatal("spaces not replaced")
	}
	body["spaces"] = []string{"nope"}
	if code := admin.do("PUT", "/api/admin/users/"+created.User.ID, body, nil); code != 400 {
		t.Fatalf("unknown space accepted: %d", code)
	}
	delete(body, "spaces")
	if code := admin.do("PUT", "/api/admin/users/"+created.User.ID, body, nil); code != 200 || !srv.Store.IsMember(beta.ID, created.User.ID) {
		t.Fatalf("spaces changed without being given: %d", code)
	}

	adminID := users["admin@example.com"].ID
	var audit struct {
		Entries []store.AuditEntry `json:"entries"`
		Total   int                `json:"total"`
		Facets  struct {
			Actions []string          `json:"actions"`
			Users   []store.AuditUser `json:"users"`
		} `json:"facets"`
	}
	if code := admin.do("GET", "/api/admin/audit?facets=1&user="+adminID, nil, &audit); code != 200 || audit.Total == 0 {
		t.Fatalf("audit: %d %+v", code, audit)
	}
	for _, e := range audit.Entries {
		if e.UserID != adminID || e.Role != "admin" || e.Name != "Ada" {
			t.Fatalf("entry of another user or without role: %+v", e)
		}
	}
	found := false
	for _, a := range audit.Facets.Actions {
		found = found || a == "user.invited"
	}
	if !found || len(audit.Facets.Users) == 0 || audit.Facets.Users[0].ID != adminID {
		t.Fatalf("facets: %+v", audit.Facets)
	}
	if code := admin.do("GET", "/api/admin/audit?role=reader", nil, &audit); code != 200 || audit.Total != 0 {
		t.Fatalf("role filter: %d %d", code, audit.Total)
	}
}
