package server

import (
	"io"
	"strings"
	"testing"

	"archanalyser/internal/analyze"
	"archanalyser/internal/graph"
	"archanalyser/internal/store"
)

func TestAccountsMap(t *testing.T) {
	srv, ts := setup(t)
	admin := adminClient(t, srv, ts.URL)
	var sp, other store.Space
	admin.do("POST", "/api/spaces", map[string]string{"name": "Org"}, &sp)
	admin.do("POST", "/api/spaces", map[string]string{"name": "Other"}, &other)
	project := func(name, account string) *store.Project {
		t.Helper()
		var conn store.Connection
		admin.do("POST", "/api/spaces/"+sp.ID+"/connections", map[string]string{"name": name, "method": "role", "roleArn": "arn:aws:iam::" + account + ":role/ArchAnalyserReadOnly"}, &conn)
		p := &store.Project{}
		if code := admin.do("POST", "/api/spaces/"+sp.ID+"/projects", map[string]any{"name": name, "connectionId": conn.ID}, p); code != 201 {
			t.Fatalf("project: %d", code)
		}
		return p
	}
	shop := project("Shop", "111111111111")
	project("Data", "222222222222") // never scanned: still an account of the space

	role := "arn:aws:iam::333333333333:role/=cmd"
	finishedScan(t, srv, shop, &graph.Scan{
		Accounts: []graph.Account{{ID: "111111111111", Alias: "shop", Regions: []string{"eu-west-3"}}},
		Nodes: []*graph.Node{
			{ID: "fn", Type: "lambda:function", Name: "api", Account: "111111111111"},
			{ID: role, Type: "iam:role", Name: "=cmd", Account: "333333333333", Props: map[string]any{"stub": true}},
		},
		Edges: []graph.Edge{{From: "fn", To: role, Kind: graph.Assumes}},
	})

	var m struct {
		Space    struct{ ID, Name string }
		Accounts []analyze.AccountNode
		Links    []analyze.AccountLink
		Unscan   []analyze.AccountProject `json:"unscanned"`
	}
	if code := admin.do("GET", "/api/spaces/"+sp.ID+"/accounts-map", nil, &m); code != 200 {
		t.Fatalf("accounts map: %d", code)
	}
	if m.Space.Name != "Org" || len(m.Accounts) != 3 || len(m.Links) != 1 || len(m.Unscan) != 1 || m.Unscan[0].Name != "Data" {
		t.Fatalf("accounts map: %+v", m)
	}
	if l := m.Links[0]; l.From != "111111111111" || l.To != "333333333333" || l.Kinds["access"] != 1 {
		t.Fatalf("link: %+v", l)
	}
	if a := m.Accounts[1]; a.ID != "111111111111" || !a.Scanned || a.Resources != 1 || a.Projects[0].ID != shop.ID {
		t.Fatalf("first account: %+v", a)
	}
	if code := admin.do("GET", "/api/spaces/"+sp.ID+"/accounts-map?format=xml", nil, nil); code != 400 {
		t.Errorf("unknown format: %d", code)
	}
	if code := admin.do("GET", "/api/spaces/nope/accounts-map", nil, nil); code != 404 {
		t.Errorf("unknown space: %d", code)
	}

	resp, err := admin.http.Get(ts.URL + "/api/spaces/" + sp.ID + "/accounts-map?format=csv")
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("csv: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if !strings.Contains(resp.Header.Get("Content-Disposition"), "accounts-map.csv") || !strings.HasPrefix(string(body), "\ufeffsource_account,source_name,target_account,target_name,kind,relations") ||
		!strings.Contains(string(body), "111111111111,shop,333333333333,,access,1") {
		t.Fatalf("csv: %q", body)
	}

	// a member of another space does not see this one
	var inv struct{ Link string }
	if code := admin.do("POST", "/api/admin/users", map[string]any{"email": "reader@example.com", "role": "reader", "spaces": []string{other.ID}}, &inv); code != 201 {
		t.Fatalf("invite: %d", code)
	}
	reader := newClient(t, ts.URL)
	token := inv.Link[strings.Index(inv.Link, "#token=")+7:]
	if code := reader.do("POST", "/api/auth/password", map[string]string{"token": token, "kind": "invite", "password": "another good passphrase"}, nil); code != 200 {
		t.Fatalf("accept invite: %d", code)
	}
	reader.refreshCSRF()
	if code := reader.do("GET", "/api/spaces/"+sp.ID+"/accounts-map", nil, nil); code != 404 {
		t.Fatalf("accounts map of a space the user is not a member of: %d", code)
	}
	if code := reader.do("GET", "/api/spaces/"+other.ID+"/accounts-map", nil, &m); code != 200 || len(m.Accounts) != 0 {
		t.Fatalf("accounts map of an empty space: %d %+v", code, m)
	}

	var key struct{ Value string }
	admin.do("POST", "/api/me/keys", map[string]any{"name": "mcp"}, &key)
	_, out := mcpCall(t, ts.URL+"/mcp", key.Value, "tools/call", map[string]any{"name": "archanalyser_get_accounts_map", "arguments": map[string]any{"space_id": sp.ID}})
	res, _ := out["result"].(map[string]any)
	content, _ := res["content"].([]any)
	if isErr, _ := res["isError"].(bool); isErr || len(content) == 0 || !strings.Contains(content[0].(map[string]any)["text"].(string), "333333333333") {
		t.Fatalf("MCP accounts map: %v", out)
	}
}
