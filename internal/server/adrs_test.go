package server

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"archanalyser/internal/store"
)

// keyClient calls the API as a user with a personal API key.
type keyClient struct {
	t    *testing.T
	base string
	key  string
}

// raw returns the status, the headers and the body of a call.
func (k keyClient) raw(method, path string, body any) (int, http.Header, string) {
	k.t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, k.base+path, rd)
	req.Header.Set("Authorization", "Bearer "+k.key)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		k.t.Fatal(err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, resp.Header, string(data)
}

func (k keyClient) do(method, path string, body any, out any) int {
	k.t.Helper()
	code, _, data := k.raw(method, path, body)
	if out != nil {
		json.Unmarshal([]byte(data), out)
	}
	return code
}

func (k keyClient) text(path string) (int, string) {
	k.t.Helper()
	code, _, data := k.raw("GET", path, nil)
	return code, data
}

func userClient(t *testing.T, srv *Server, ts *httptest.Server, email, role string, spaces ...string) keyClient {
	t.Helper()
	u := &store.User{Email: email, Name: strings.Split(email, "@")[0], Role: role}
	if err := srv.Store.CreateUser(u); err != nil {
		t.Fatal(err)
	}
	for _, sp := range spaces {
		srv.Store.AddMember(sp, u.ID)
	}
	key, _, err := srv.Store.CreateAPIKey(u.ID, "test", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	return keyClient{t: t, base: ts.URL, key: key}
}

func TestDecisions(t *testing.T) {
	srv, ts := setup(t)
	admin := adminClient(t, srv, ts.URL)
	p := shopProject(t, admin, "Shop")
	other := shopProject(t, admin, "Other")
	reader := userClient(t, srv, ts, "reader@example.com", "reader", p.SpaceID)
	architect := userClient(t, srv, ts, "arch@example.com", "architect", p.SpaceID)
	stranger := userClient(t, srv, ts, "stranger@example.com", "architect", other.SpaceID)
	support := userClient(t, srv, ts, "support@example.com", "support")
	base := "/api/projects/" + p.ID + "/adrs"

	var list struct{ Adrs []adrView }
	if code := admin.do("GET", base, nil, &list); code != 200 || list.Adrs == nil || len(list.Adrs) != 0 {
		t.Fatalf("empty list: %d %+v", code, list)
	}

	in := map[string]any{"title": "  Use Aurora  ", "status": "accepted", "decidedOn": "2026-03-01", "context": "Why", "decision": "Aurora PostgreSQL", "consequences": "Cost",
		"resourceIds": []string{"arn:aws:rds:eu-west-1:1:cluster:shop", "arn:aws:rds:eu-west-1:1:cluster:shop", "arn:aws:ecs:eu-west-1:1:service/c/api"}}
	var first adrView
	if code := architect.do("POST", base, in, &first); code != 201 || first.Number != 1 || first.Title != "Use Aurora" || len(first.ResourceIDs) != 2 || first.CreatedByName != "arch" || first.ProjectID != p.ID {
		t.Fatalf("architect creates: %d %+v", code, first)
	}
	var second adrView
	if code := admin.do("POST", base, map[string]any{"title": "Queue orders", "resourceIds": []string{"arn:aws:sqs:eu-west-1:1:orders"}}, &second); code != 201 || second.Number != 2 || second.Status != "proposed" {
		t.Fatalf("admin creates: %d %+v", code, second)
	}

	// readers, support and architects of the space read; only architects and administrators write
	for name, c := range map[string]keyClient{"reader": reader, "architect": architect, "support": support} {
		if code := c.do("GET", base, nil, nil); code != 200 {
			t.Errorf("%s cannot read: %d", name, code)
		}
	}
	if code := stranger.do("GET", base, nil, nil); code != 404 {
		t.Errorf("a member of another space reads: %d", code)
	}
	target := "/api/adrs/" + first.ID
	for name, want := range map[string]int{"reader": 403, "support": 403, "stranger": 404} {
		c := map[string]keyClient{"reader": reader, "support": support, "stranger": stranger}[name]
		if code := c.do("POST", base, in, nil); code != want {
			t.Errorf("%s creates: %d", name, code)
		}
		if code := c.do("PUT", target, in, nil); code != want {
			t.Errorf("%s updates: %d", name, code)
		}
		if code := c.do("DELETE", target, nil, nil); code != want {
			t.Errorf("%s deletes: %d", name, code)
		}
	}

	// linking to a resource
	var linked struct{ Adrs []adrView }
	if code := reader.do("GET", base+"?resource=arn:aws:sqs:eu-west-1:1:orders", nil, &linked); code != 200 || len(linked.Adrs) != 1 || linked.Adrs[0].ID != second.ID {
		t.Fatalf("linked to the queue: %d %+v", code, linked)
	}
	reader.do("GET", base+"?resource=nothing", nil, &linked)
	if len(linked.Adrs) != 0 {
		t.Fatalf("linked to nothing: %+v", linked)
	}
	if code := reader.do("GET", base+"?resource="+strings.Repeat("x", 2049), nil, nil); code != 400 {
		t.Errorf("long resource filter: %d", code)
	}

	// validation
	long := func(n int) string { return strings.Repeat("é", n) }
	tooMany := make([]string, 51)
	for i := range tooMany {
		tooMany[i] = strings.Repeat("a", i+1)
	}
	invalid := map[string]map[string]any{
		"no title":                 {"title": "  "},
		"long title":               {"title": long(201)},
		"multi-line title":         {"title": "a\nb"},
		"long context":             {"title": "t", "context": long(20001)},
		"long decision":            {"title": "t", "decision": long(20001)},
		"long consequences":        {"title": "t", "consequences": long(20001)},
		"status":                   {"title": "t", "status": "approved"},
		"date":                     {"title": "t", "decidedOn": "01/03/2026"},
		"too many links":           {"title": "t", "resourceIds": tooMany},
		"long link":                {"title": "t", "resourceIds": []string{long(2049)}},
		"empty link":               {"title": "t", "resourceIds": []string{" "}},
		"superseded by nobody":     {"title": "t", "status": "superseded", "supersededBy": "nope"},
		"superseded by while open": {"title": "t", "status": "accepted", "supersededBy": second.ID},
		"superseded by itself":     {"title": "t", "status": "superseded", "supersededBy": first.ID},
	}
	for name, bad := range invalid {
		if code := architect.do("PUT", target, bad, nil); code != 400 {
			t.Errorf("%s accepted on update: %d", name, code)
		}
		if name != "superseded by itself" {
			if code := architect.do("POST", base, bad, nil); code != 400 {
				t.Errorf("%s accepted on creation: %d", name, code)
			}
		}
	}
	if code := architect.do("POST", base, map[string]any{"title": long(200), "context": long(20000), "resourceIds": []string{long(2048)}}, nil); code != 201 {
		t.Errorf("limits are inclusive: %d", code)
	}
	if code := architect.do("POST", base, "not an object", nil); code != 400 {
		t.Errorf("bad body: %d", code)
	}
	var replaced adrView
	if code := architect.do("POST", base, map[string]any{"title": "Older", "status": "superseded", "supersededBy": second.ID}, &replaced); code != 201 || replaced.SupersededBy != second.ID {
		t.Errorf("a new record that is already superseded: %d %+v", code, replaced)
	}
	var foreign adrView
	admin.do("POST", "/api/projects/"+other.ID+"/adrs", map[string]any{"title": "Elsewhere"}, &foreign)
	if code := architect.do("PUT", target, map[string]any{"title": "t", "status": "superseded", "supersededBy": foreign.ID}, nil); code != 400 {
		t.Errorf("superseded by a record of another project: %d", code)
	}

	// update and supersession
	var updated adrView
	up := map[string]any{"title": "Use Aurora Serverless", "status": "superseded", "supersededBy": second.ID, "decision": "changed", "resourceIds": []string{}}
	if code := architect.do("PUT", target, up, &updated); code != 200 || updated.Number != 1 || updated.SupersededBy != second.ID || len(updated.ResourceIDs) != 0 || updated.CreatedAt != first.CreatedAt {
		t.Fatalf("update: %d %+v", code, updated)
	}
	cycle := map[string]any{"title": "back", "status": "superseded", "supersededBy": first.ID}
	if code := architect.do("PUT", "/api/adrs/"+second.ID, cycle, nil); code != 400 {
		t.Errorf("supersession cycle: %d", code)
	}

	// one Markdown file for the whole project
	code, header, md := reader.raw("GET", base+".md", nil)
	if code != 200 || !strings.HasPrefix(header.Get("Content-Type"), "text/markdown") || !strings.Contains(header.Get("Content-Disposition"), "shop-decisions.md") {
		t.Fatalf("markdown: %d %v", code, header)
	}
	for _, want := range []string{"# Architecture decision records: Shop", "## ADR-0001: Use Aurora Serverless", "- Status: superseded", "- Superseded by: ADR-0002", "## ADR-0002: Queue orders", "- Resources: `arn:aws:sqs:eu-west-1:1:orders`", "### Decision outcome\n\nchanged"} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown without %q:\n%s", want, md)
		}
	}
	if strings.Index(md, "ADR-0001") > strings.Index(md, "ADR-0002") {
		t.Error("markdown is not in number order")
	}

	// delete: the number is not given again, the supersession link goes
	if code := architect.do("DELETE", "/api/adrs/"+second.ID, nil, nil); code != 200 {
		t.Fatalf("delete: %d", code)
	}
	if code := architect.do("DELETE", "/api/adrs/"+second.ID, nil, nil); code != 404 {
		t.Errorf("delete twice: %d", code)
	}
	var third adrView
	architect.do("POST", base, map[string]any{"title": "Third"}, &third)
	reader.do("GET", base, nil, &list)
	if third.Number != 5 || len(list.Adrs) != 4 || list.Adrs[0].SupersededBy != "" {
		t.Errorf("after delete: %d %+v", third.Number, list.Adrs)
	}

	// every write is audited, and the export; the reads are not
	entries, _, _ := srv.Store.ListAudit(store.AuditFilter{Limit: 100})
	seen := map[string]int{}
	for _, e := range entries {
		seen[e.Action]++
		if e.Action == "adr.created" && e.Detail == "ADR-0001 Use Aurora (accepted)" && e.Email != "arch@example.com" {
			t.Errorf("author of the audit entry: %+v", e)
		}
	}
	if seen["adr.created"] != 6 || seen["adr.updated"] != 1 || seen["adr.deleted"] != 1 || seen["export.decisions"] != 1 {
		t.Errorf("audit: %v", seen)
	}
}

func TestC4Endpoint(t *testing.T) {
	srv, ts := setup(t)
	admin := adminClient(t, srv, ts.URL)
	p := shopProject(t, admin, "Shop")
	reader := userClient(t, srv, ts, "reader@example.com", "reader", p.SpaceID)
	outsider := userClient(t, srv, ts, "out@example.com", "reader")
	sc := finishedScan(t, srv, p, explorerScan())
	base := "/api/scans/" + sc.ID + "/c4"

	var res struct {
		C4 struct {
			Level     int
			System    string
			Elements  []struct{ Name, Kind, Role string }
			Relations []struct{ Kind, Label string }
		}
	}
	if code := reader.do("GET", base+"?kind=program&program=shop&env=PROD", nil, &res); code != 200 || res.C4.Level != 1 || res.C4.System != "shop (PROD)" || len(res.C4.Elements) < 2 {
		t.Fatalf("level 1: %d %+v", code, res.C4)
	}
	if code := reader.do("GET", base+"?level=2&kind=program&program=shop", nil, &res); code != 200 || res.C4.Level != 2 || len(res.C4.Relations) == 0 {
		t.Fatalf("level 2: %d %+v", code, res.C4)
	}
	roles := map[string]string{}
	for _, e := range res.C4.Elements {
		roles[e.Name] = e.Role
	}
	if roles["shop-alb"] != "entry" || roles["shop-api"] != "compute" || roles["Internet users"] != "person" {
		t.Errorf("elements: %v", roles)
	}
	if code, text := reader.text(base + "?level=2&format=mermaid"); code != 200 || !strings.HasPrefix(text, "C4Container\n") || !strings.Contains(text, "Rel(") {
		t.Errorf("mermaid: %d %q", code, text)
	}
	if code, text := reader.text(base + "?format=mermaid&kind=program&program=shop"); code != 200 || !strings.HasPrefix(text, "C4Context\n") {
		t.Errorf("mermaid level 1: %d %q", code, text)
	}
	if _, header, _ := reader.raw("GET", base+"?format=mermaid", nil); !strings.HasPrefix(header.Get("Content-Type"), "text/plain") {
		t.Errorf("content type: %q", header.Get("Content-Type"))
	}
	for _, bad := range []string{"?level=3", "?level=0", "?level=x", "?format=svg"} {
		if code := reader.do("GET", base+bad, nil, nil); code != 400 {
			t.Errorf("%s accepted: %d", bad, code)
		}
	}
	if code := outsider.do("GET", base, nil, nil); code != 404 {
		t.Errorf("outsider: %d", code)
	}
	unfinished := &store.Scan{ProjectID: p.ID, ConnectionID: p.ConnectionID, StartedBy: "test"}
	srv.Store.CreateScan(unfinished)
	if code := reader.do("GET", "/api/scans/"+unfinished.ID+"/c4", nil, nil); code != http.StatusConflict {
		t.Errorf("unfinished scan: %d", code)
	}
}

func TestMCPArchitecture(t *testing.T) {
	srv, ts := setup(t)
	admin := adminClient(t, srv, ts.URL)
	p := shopProject(t, admin, "Shop")
	sc := finishedScan(t, srv, p, explorerScan())
	var adr adrView
	admin.do("POST", "/api/projects/"+p.ID+"/adrs", map[string]any{"title": "Use ECS", "resourceIds": []string{"svc"}}, &adr)
	var key struct{ Value string }
	admin.do("POST", "/api/me/keys", map[string]any{"name": "mcp"}, &key)
	call := func(name string, args map[string]any) string {
		_, out := mcpCall(t, ts.URL+"/mcp", key.Value, "tools/call", map[string]any{"name": name, "arguments": args})
		res, _ := out["result"].(map[string]any)
		content, _ := res["content"].([]any)
		if len(content) == 0 || res["isError"] == true {
			t.Fatalf("%s: %v", name, out)
		}
		return content[0].(map[string]any)["text"].(string)
	}
	if text := call("archanalyser_get_c4", map[string]any{"scan_id": sc.ID, "level": 2, "format": "mermaid"}); !strings.HasPrefix(text, "C4Container") {
		t.Errorf("c4: %q", text)
	}
	if text := call("archanalyser_get_c4", map[string]any{"scan_id": sc.ID, "program": "shop"}); !strings.Contains(text, `"level":1`) {
		t.Errorf("c4 json: %q", text)
	}
	if text := call("archanalyser_list_decisions", map[string]any{"project_id": p.ID, "resource_id": "svc"}); !strings.Contains(text, "Use ECS") {
		t.Errorf("decisions: %q", text)
	}
	if text := call("archanalyser_list_decisions", map[string]any{"project_id": p.ID, "resource_id": "other"}); strings.Contains(text, "Use ECS") {
		t.Errorf("decisions of another resource: %q", text)
	}
}
