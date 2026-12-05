package server

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"

	"archanalyser/internal/graph"
	"archanalyser/internal/store"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// finishedScan stores g as a finished scan of the project.
func finishedScan(t *testing.T, srv *Server, p *store.Project, g *graph.Scan) *store.Scan {
	t.Helper()
	sc := &store.Scan{ProjectID: p.ID, ConnectionID: p.ConnectionID, StartedBy: "test"}
	if err := srv.Store.CreateScan(sc); err != nil {
		t.Fatal(err)
	}
	if err := srv.Runner.Save(sc.ID, g); err != nil {
		t.Fatal(err)
	}
	srv.Store.ScanFinished(sc.ID, store.ScanDone, "", map[string]any{"resources": len(g.Nodes)})
	return sc
}

func shopProject(t *testing.T, admin *client, name string) *store.Project {
	t.Helper()
	var sp store.Space
	admin.do("POST", "/api/spaces", map[string]string{"name": name}, &sp)
	var conn map[string]any
	admin.do("POST", "/api/spaces/"+sp.ID+"/connections", map[string]string{"name": "PROD", "method": "role", "regions": "all"}, &conn)
	p := &store.Project{}
	if code := admin.do("POST", "/api/spaces/"+sp.ID+"/projects", map[string]any{"name": name, "connectionId": conn["id"]}, p); code != 201 {
		t.Fatalf("project: %d", code)
	}
	return p
}

func TestCompare(t *testing.T) {
	srv, ts := setup(t)
	admin := adminClient(t, srv, ts.URL)
	p := shopProject(t, admin, "Shop")
	old := finishedScan(t, srv, p, explorerScan())

	g := explorerScan()
	g.Nodes[2].Props = map[string]any{"launchType": "EC2"}
	g.Nodes = append(g.Nodes,
		&graph.Node{ID: "db", Type: "rds:db-instance", Name: "shop-db", Region: "eu-central-1", Program: "shop", Env: "PROD"},
		&graph.Node{ID: "lb-int", Type: "elbv2:load-balancer", Name: "shop-int-alb", Region: "eu-central-1", Program: "shop", Env: "INT", Props: map[string]any{"scheme": "internal", "lbType": "application"}},
	)
	g.Findings = []graph.Finding{{Check: "sg.open", Severity: "high", Resource: "sg-lb", Detail: "open to the internet"}}
	cur := finishedScan(t, srv, p, g)

	var d struct {
		Added, Removed, Changed []struct {
			Name    string
			Changes []struct{ Key string }
		}
		NewFindings []struct{ Check string }
	}
	if code := admin.do("GET", "/api/scans/"+cur.ID+"/diff?with="+old.ID, nil, &d); code != 200 {
		t.Fatalf("diff: %d", code)
	}
	if len(d.Added) != 2 || len(d.Removed) != 0 || len(d.Changed) != 1 || d.Changed[0].Name != "shop-api" || len(d.NewFindings) != 1 {
		t.Fatalf("diff: %+v", d)
	}
	other := finishedScan(t, srv, shopProject(t, admin, "Other"), explorerScan())
	for path, want := range map[string]int{
		"/diff": 400, "/diff?with=nope": 404, "/diff?with=" + other.ID: 400,
		"/envdiff?program=shop&a=INT&b=INT": 400, "/envdiff?program=shop&a=INT": 400,
	} {
		if code := admin.do("GET", "/api/scans/"+cur.ID+path, nil, nil); code != want {
			t.Errorf("GET %s: %d, want %d", path, code, want)
		}
	}
	var e struct {
		Kind           string
		Added, Removed []struct{ Name string }
	}
	if code := admin.do("GET", "/api/scans/"+cur.ID+"/envdiff?program=shop&a=INT&b=PROD", nil, &e); code != 200 || e.Kind != "envs" || len(e.Removed) == 0 {
		t.Fatalf("envdiff: %d %+v", code, e)
	}

	prev, err := srv.previousScan(cur)
	if err != nil || prev.ID != old.ID {
		t.Fatalf("previous scan: %v %v", prev, err)
	}
	if _, err := srv.previousScan(old); err == nil {
		t.Fatal("the first scan has no previous scan")
	}
}

// mockOpenAI answers like the Chat Completions API: first a tool call, then a text.
type mockOpenAI struct {
	mu       sync.Mutex
	requests []map[string]any
}

func (m *mockOpenAI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	json.NewDecoder(r.Body).Decode(&body)
	m.mu.Lock()
	m.requests = append(m.requests, body)
	n := len(m.requests)
	m.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer sk-test" {
		w.WriteHeader(http.StatusUnauthorized)
		io.WriteString(w, `{"error":{"message":"bad key"}}`)
		return
	}
	msgs, _ := body["messages"].([]any)
	last, _ := msgs[len(msgs)-1].(map[string]any)
	if _, hasTools := body["tools"]; hasTools && last["role"] == "user" && strings.Contains(last["content"].(string), "load balancer") {
		io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":null,"tool_calls":[{"id":"c1","type":"function","function":{"name":"search_resources","arguments":"{\"query\":\"alb\"}"}}]}}],"usage":{"prompt_tokens":100,"completion_tokens":10}}`)
		return
	}
	text := "It works."
	if last["role"] == "tool" {
		text = "The load balancer is shop-alb."
	}
	json.NewEncoder(w).Encode(map[string]any{
		"choices": []any{map[string]any{"message": map[string]any{"role": "assistant", "content": text}}},
		"usage":   map[string]int{"prompt_tokens": 200 + n, "completion_tokens": 20},
	})
}

func TestAssistant(t *testing.T) {
	srv, ts := setup(t)
	admin := adminClient(t, srv, ts.URL)
	p := shopProject(t, admin, "Shop")
	sc := finishedScan(t, srv, p, explorerScan())
	chat := "/api/scans/" + sc.ID + "/chat"
	ask := map[string]any{"messages": []map[string]string{{"role": "user", "content": "Which load balancer is exposed?"}}, "lang": "en"}

	if code := admin.do("POST", chat, ask, nil); code != http.StatusConflict {
		t.Fatalf("chat with the assistant disabled: %d", code)
	}
	mock := &mockOpenAI{}
	provider := httptest.NewServer(mock)
	defer provider.Close()
	set := srv.Settings()
	set.AI = AISettings{Enabled: true, Provider: "openai", Model: "gpt-test", BaseURL: provider.URL + "/v1", APIKey: "sk-test", MaxTokens: 1024}
	if err := srv.saveSettings(set); err != nil {
		t.Fatal(err)
	}

	for _, bad := range []any{
		map[string]any{"messages": []any{}},
		map[string]any{"messages": []map[string]string{{"role": "assistant", "content": "hello"}}},
		map[string]any{"messages": []map[string]string{{"role": "user", "content": strings.Repeat("x", 20001)}}},
	} {
		if code := admin.do("POST", chat, bad, nil); code != 400 {
			t.Errorf("invalid conversation accepted: %d", code)
		}
	}
	var reply struct {
		Text         string
		Tools        []string
		InputTokens  int
		OutputTokens int
	}
	if code := admin.do("POST", chat, ask, &reply); code != 200 {
		t.Fatalf("chat: %d", code)
	}
	if reply.Text != "The load balancer is shop-alb." || len(reply.Tools) != 1 || reply.Tools[0] != "search_resources" || reply.InputTokens != 302 || reply.OutputTokens != 30 {
		t.Fatalf("reply: %+v", reply)
	}
	// the tool result went back to the model, with the system prompt and the tools
	second := mock.requests[len(mock.requests)-1]
	msgs := second["messages"].([]any)
	system := msgs[0].(map[string]any)["content"].(string)
	tool := msgs[len(msgs)-1].(map[string]any)
	if !strings.Contains(system, "Shop") || tool["role"] != "tool" || !strings.Contains(tool["content"].(string), "shop-alb") || second["max_tokens"] != float64(1024) {
		t.Fatalf("second request: %v", second)
	}
	var test struct{ Text string }
	if code := admin.do("POST", "/api/admin/settings/test-ai", nil, &test); code != 200 || test.Text != "It works." {
		t.Fatalf("test AI: %d %+v", code, test)
	}
	var sys struct {
		AIUsage []struct {
			Provider                  string
			Calls                     int
			InputTokens, OutputTokens int
		}
	}
	admin.do("GET", "/api/admin/system", nil, &sys)
	if len(sys.AIUsage) != 1 || sys.AIUsage[0].Calls != 2 || sys.AIUsage[0].OutputTokens != 50 {
		t.Fatalf("usage: %+v", sys.AIUsage)
	}

	// provider refusals come back as 502 with the provider's message
	set.AI.APIKey = "sk-wrong"
	srv.saveSettings(set)
	var e struct{ Error string }
	if code := admin.do("POST", chat, ask, &e); code != http.StatusBadGateway || !strings.Contains(e.Error, "bad key") {
		t.Fatalf("refusal: %d %+v", code, e)
	}
}

func TestOpenAPICoversRoutes(t *testing.T) {
	_, ts := setup(t)
	resp, err := http.Get(ts.URL + "/api/openapi.json")
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("openapi: %v %v", err, resp.StatusCode)
	}
	var doc struct {
		OpenAPI string                               `json:"openapi"`
		Paths   map[string]map[string]map[string]any `json:"paths"`
	}
	json.NewDecoder(resp.Body).Decode(&doc)
	resp.Body.Close()
	src, err := os.ReadFile("routes.go")
	if err != nil {
		t.Fatal(err)
	}
	// sign-in steps of the web interface, not meant for scripts
	internal := map[string]bool{
		"POST /api/setup": true, "POST /api/setup/check": true, "POST /api/auth/forgot": true, "POST /api/auth/token": true, "POST /api/auth/password": true,
		"POST /api/auth/mfa/enroll": true, "POST /api/auth/mfa/confirm": true, "POST /api/me/password": true, "POST /api/me/mfa/disable": true,
	}
	routes := regexp.MustCompile(`HandleFunc\("(GET|POST|PUT|DELETE) (/api/[^"]+)"`).FindAllStringSubmatch(string(src), -1)
	if len(routes) < 50 {
		t.Fatalf("only %d routes found", len(routes))
	}
	ids := map[string]bool{}
	for _, m := range routes {
		op := doc.Paths[m[2]][strings.ToLower(m[1])]
		if internal[m[1]+" "+m[2]] {
			if op != nil {
				t.Errorf("%s %s is documented", m[1], m[2])
			}
			continue
		}
		if op == nil {
			t.Errorf("%s %s is not documented", m[1], m[2])
			continue
		}
		id := op["operationId"].(string)
		if ids[id] {
			t.Errorf("duplicate operationId %s", id)
		}
		ids[id] = true
	}
	n := 0
	for _, item := range doc.Paths {
		n += len(item)
	}
	if n != len(routes)-len(internal) {
		t.Errorf("%d documented operations for %d routes", n, len(routes)-len(internal))
	}
}

func mcpCall(t *testing.T, url, key string, method string, params any) (int, map[string]any) {
	t.Helper()
	b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	req, _ := http.NewRequest("POST", url, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("Mcp-Protocol-Version", "2025-06-18")
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

func TestMCP(t *testing.T) {
	srv, ts := setup(t)
	admin := adminClient(t, srv, ts.URL)
	p := shopProject(t, admin, "Shop")
	sc := finishedScan(t, srv, p, explorerScan())
	var key struct{ Value string }
	admin.do("POST", "/api/me/keys", map[string]any{"name": "mcp"}, &key)

	if code, _ := mcpCall(t, ts.URL+"/mcp", "", "tools/list", map[string]any{}); code != 401 {
		t.Fatalf("MCP without a key: %d", code)
	}
	// a browser session is not enough: the cookie would be an ambient credential
	if code := admin.do("POST", "/mcp", map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/list"}, nil); code != 401 {
		t.Fatalf("MCP with a session cookie: %d", code)
	}
	code, out := mcpCall(t, ts.URL+"/mcp", key.Value, "initialize", map[string]any{"protocolVersion": "2025-06-18", "capabilities": map[string]any{}, "clientInfo": map[string]any{"name": "test", "version": "1"}})
	if code != 200 || out["result"] == nil {
		t.Fatalf("initialize: %d %v", code, out)
	}
	_, out = mcpCall(t, ts.URL+"/mcp", key.Value, "tools/list", map[string]any{})
	tools, _ := out["result"].(map[string]any)["tools"].([]any)
	names := map[string]bool{}
	for _, tl := range tools {
		names[tl.(map[string]any)["name"].(string)] = true
	}
	for _, want := range []string{"archanalyser_get_c4", "archanalyser_list_decisions", "archanalyser_get_accounts_map"} {
		if !names[want] {
			t.Fatalf("tool %s missing: %v", want, out)
		}
	}
	for _, tl := range tools {
		ann, _ := tl.(map[string]any)["annotations"].(map[string]any)
		if ann["readOnlyHint"] != true {
			t.Errorf("tool not marked read-only: %v", tl)
		}
	}
	text := func(out map[string]any) (string, bool) {
		res, _ := out["result"].(map[string]any)
		content, _ := res["content"].([]any)
		if len(content) == 0 {
			t.Fatalf("no content: %v", out)
		}
		isErr, _ := res["isError"].(bool)
		return content[0].(map[string]any)["text"].(string), isErr
	}
	// costs are read from the stored report only: the tool never pays for a Cost Explorer request
	_, out = mcpCall(t, ts.URL+"/mcp", key.Value, "tools/call", map[string]any{"name": "archanalyser_get_costs", "arguments": map[string]any{"project_id": p.ID}})
	if s, isErr := text(out); isErr || !strings.Contains(s, `"enabled":false`) {
		t.Fatalf("costs: %s", s)
	}
	_, out = mcpCall(t, ts.URL+"/mcp", key.Value, "tools/call", map[string]any{"name": "archanalyser_list_projects", "arguments": map[string]any{}})
	if s, isErr := text(out); isErr || !strings.Contains(s, p.ID) {
		t.Fatalf("list projects: %s", s)
	}
	_, out = mcpCall(t, ts.URL+"/mcp", key.Value, "tools/call", map[string]any{"name": "archanalyser_search", "arguments": map[string]any{"scan_id": sc.ID, "query": "shop-al"}})
	if s, isErr := text(out); isErr || !strings.Contains(s, `"lb"`) {
		t.Fatalf("search: %s", s)
	}
	_, out = mcpCall(t, ts.URL+"/mcp", key.Value, "tools/call", map[string]any{"name": "archanalyser_get_resource", "arguments": map[string]any{"scan_id": sc.ID, "resource_id": "nope"}})
	if _, isErr := text(out); !isErr {
		t.Fatal("unknown resource: no error")
	}
	_, out = mcpCall(t, ts.URL+"/mcp", key.Value, "tools/call", map[string]any{"name": "archanalyser_get_markdown", "arguments": map[string]any{"scan_id": sc.ID, "program": "shop"}})
	if s, isErr := text(out); isErr || !strings.Contains(s, "```mermaid") {
		t.Fatalf("markdown: %.300s", s)
	}
	// the proxied call is audited with the MCP client's address
	entries, _, _ := srv.Store.ListAudit(store.AuditFilter{Limit: 1})
	if len(entries) != 1 || entries[0].Action != "export.md" || entries[0].IP != "127.0.0.1" {
		t.Fatalf("audit of the MCP call: %+v", entries[0])
	}

	// another account's key cannot read the project
	var inv struct{ Link string }
	admin.do("POST", "/api/admin/users", map[string]any{"email": "outsider@example.com", "role": "reader"}, &inv)
	outsider := newClient(t, ts.URL)
	outsider.do("POST", "/api/auth/password", map[string]string{"token": inv.Link[strings.Index(inv.Link, "#token=")+7:], "kind": "invite", "password": "another good passphrase"}, nil)
	outsider.refreshCSRF()
	var okey struct{ Value string }
	if code := outsider.do("POST", "/api/me/keys", map[string]any{"name": "mcp"}, &okey); code != 201 {
		t.Fatalf("outsider key: %d", code)
	}
	_, out = mcpCall(t, ts.URL+"/mcp", okey.Value, "tools/call", map[string]any{"name": "archanalyser_get_outline", "arguments": map[string]any{"scan_id": sc.ID}})
	if _, isErr := text(out); !isErr {
		t.Fatal("outsider read the scan")
	}

	// stdio flavour: the same tools against a remote instance
	for _, bad := range [][2]string{{"http://archanalyser.example.com", key.Value}, {"ftp://x", key.Value}, {"https://archanalyser.example.com", "secret"}} {
		if _, err := RemoteMCP("test", bad[0], bad[1]); err == nil {
			t.Errorf("remote MCP accepted %s", bad[0])
		}
	}
	remote, err := RemoteMCP("test", ts.URL+"/", key.Value)
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	ct, st := mcp.NewInMemoryTransports()
	if _, err := remote.Connect(ctx, st, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()
	res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "archanalyser_get_project", Arguments: map[string]any{"project_id": p.ID}})
	if err != nil || res.IsError || !strings.Contains(res.Content[0].(*mcp.TextContent).Text, sc.ID) {
		t.Fatalf("remote get_project: %v %+v", err, res)
	}
}
