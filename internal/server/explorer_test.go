package server

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"archanalyser/internal/graph"
	"archanalyser/internal/store"
	"archanalyser/internal/totp"
)

// adminClient creates the first administrator (with MFA) and returns a signed-in client.
func adminClient(t *testing.T, srv *Server, base string) *client {
	t.Helper()
	token, err := srv.SetupCode()
	if err != nil {
		t.Fatal(err)
	}
	c := newClient(t, base)
	if code := c.do("POST", "/api/setup", map[string]string{"token": token, "email": "admin@example.com", "password": "correct horse battery"}, nil); code != 200 {
		t.Fatalf("setup: %d", code)
	}
	c.refreshCSRF()
	var enroll struct{ Secret string }
	c.do("POST", "/api/auth/mfa/enroll", nil, &enroll)
	otp, _ := totp.Code(enroll.Secret, time.Now())
	if code := c.do("POST", "/api/auth/mfa/confirm", map[string]string{"code": otp}, nil); code != 200 {
		t.Fatalf("mfa: %d", code)
	}
	return c
}

func explorerScan() *graph.Scan {
	n := func(id, typ, name string, props map[string]any) *graph.Node {
		return &graph.Node{ID: id, Type: typ, Name: name, Region: "eu-central-1", Program: "shop", Env: "PROD", Props: props}
	}
	return &graph.Scan{
		Nodes: []*graph.Node{
			{ID: "internet", Type: "net:internet", Name: "Internet"},
			n("lb", "elbv2:load-balancer", "shop-alb", map[string]any{"scheme": "internet-facing", "lbType": "application"}),
			n("svc", "ecs:service", "shop-api", map[string]any{"launchType": "FARGATE"}),
			n("sg-lb", "ec2:security-group", "shop-alb-sg", map[string]any{"groupId": "sg-1"}),
		},
		Edges: []graph.Edge{
			{From: "lb", To: "svc", Kind: graph.RoutesTo},
			{From: "lb", To: "sg-lb", Kind: graph.HasSG},
			{From: "internet", To: "sg-lb", Kind: graph.Allows, Label: "tcp/443"},
			{From: "internet", To: "lb", Kind: graph.ReachesSG, Label: "tcp/443"},
		},
		Flows: []graph.Flow{{Entry: "lb", Program: "shop", Env: "PROD", Hops: []graph.Hop{{Node: "lb"}, {Node: "svc", Via: graph.RoutesTo}}}},
	}
}

func TestExplorer(t *testing.T) {
	srv, ts := setup(t)
	admin := adminClient(t, srv, ts.URL)
	var sp store.Space
	admin.do("POST", "/api/spaces", map[string]string{"name": "Shop"}, &sp)
	var conn map[string]any
	admin.do("POST", "/api/spaces/"+sp.ID+"/connections", map[string]string{"name": "PROD", "method": "role", "regions": "all"}, &conn)
	var p store.Project
	if code := admin.do("POST", "/api/spaces/"+sp.ID+"/projects", map[string]any{"name": "Shop", "connectionId": conn["id"]}, &p); code != 201 {
		t.Fatalf("project: %d", code)
	}
	sc := &store.Scan{ProjectID: p.ID, ConnectionID: p.ConnectionID, StartedBy: "test"}
	if err := srv.Store.CreateScan(sc); err != nil {
		t.Fatal(err)
	}
	if code := admin.do("GET", "/api/scans/"+sc.ID+"/view", nil, nil); code != http.StatusConflict {
		t.Fatalf("view of an unfinished scan: %d", code)
	}
	if err := srv.Runner.Save(sc.ID, explorerScan()); err != nil {
		t.Fatal(err)
	}
	srv.Store.ScanFinished(sc.ID, store.ScanDone, "", map[string]any{"resources": 4})

	base := "/api/scans/" + sc.ID
	var v struct {
		Nodes []struct{ ID string }
		Edges []struct{ Source, Target string }
	}
	if code := admin.do("GET", base+"/view?level=2&kind=program&program=shop", nil, &v); code != 200 || len(v.Nodes) < 2 || len(v.Edges) == 0 {
		t.Fatalf("view: %d %+v", code, v)
	}
	for path, want := range map[string]int{
		"/outline": 200, "/node?node=lb": 200, "/node?node=nope": 404, "/tables/services": 200, "/tables/nope": 404,
		"/sg-matrix?kind=program&program=shop": 200, "/search?q=shop": 200, "/search?q=" + strings.Repeat("x", 201): 400,
		"/path?from=lb&to=svc&port=443": 200, "/path?from=lb&to=svc&port=0": 400, "/path?from=lb&to=svc&port=443&protocol=icmp": 400, "/path?from=lb&to=nope&port=443": 404,
		"/iac": 200, "/iac?kind=program&program=shop": 200, "/iac?format=xml": 400, "/resilience": 200, "/resilience?format=xml": 400,
	} {
		if code := admin.do("GET", base+path, nil, nil); code != want {
			t.Errorf("GET %s: %d, want %d", path, code, want)
		}
	}
	var np struct {
		Reachable bool
		Reason    string
	}
	if admin.do("GET", base+"/path?from=lb&to=svc&port=443", nil, &np); np.Reachable || np.Reason != "no-subnet" {
		t.Errorf("path without subnets: %+v", np)
	}
	var hits struct{ Hits []struct{ ID string } }
	admin.do("GET", base+"/search?q=shop-al", nil, &hits)
	if len(hits.Hits) == 0 || hits.Hits[0].ID != "lb" {
		t.Fatalf("search: %+v", hits)
	}
	var m struct {
		Sources []struct{ Kind string }
		Cells   []struct{ Ports []string }
	}
	admin.do("GET", base+"/sg-matrix", nil, &m)
	if len(m.Sources) != 1 || m.Sources[0].Kind != "internet" || len(m.Cells) != 1 || m.Cells[0].Ports[0] != "tcp/443" {
		t.Fatalf("matrix: %+v", m)
	}
	resp, err := admin.http.Get(ts.URL + base + "/tables/flow-matrix?format=csv&lang=fr")
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("csv: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if !strings.Contains(resp.Header.Get("Content-Disposition"), "-flow-matrix-") || !strings.HasPrefix(string(body), "\ufeffSource,Type de source,Destination") || !strings.Contains(string(body), "0.0.0.0/0") {
		t.Fatalf("csv: %q\n%s", resp.Header.Get("Content-Disposition"), body)
	}

	for name, row := range map[string]string{"resilience": "nodata,elbv2:load-balancer,shop-alb", "iac": "source,type,name,resource,region,program,environment,stack,marker"} {
		resp, err = admin.http.Get(ts.URL + base + "/" + name + "?format=csv")
		if err != nil || resp.StatusCode != 200 {
			t.Fatalf("%s csv: %v", name, err)
		}
		body, _ = io.ReadAll(resp.Body)
		resp.Body.Close()
		if !strings.HasPrefix(string(body), "\ufeff") || !strings.Contains(resp.Header.Get("Content-Disposition"), name+".csv") || !strings.Contains(string(body), row) {
			t.Fatalf("%s csv: %q", name, body)
		}
	}

	// layouts: saved per project and view key, readable by readers, writable by writers only
	lay := "/api/projects/" + p.ID + "/layout?key=l2|program|shop"
	if code := admin.do("PUT", lay, map[string]any{"v": 1, "positions": map[string]any{"lb": map[string]int{"x": 10, "y": 20}}, "notes": []any{}}, nil); code != 200 {
		t.Fatalf("save layout: %d", code)
	}
	var got struct {
		Positions map[string]struct{ X, Y float64 }
	}
	if code := admin.do("GET", lay, nil, &got); code != 200 || got.Positions["lb"].Y != 20 {
		t.Fatalf("load layout: %d %+v", code, got)
	}
	if code := admin.do("PUT", "/api/projects/"+p.ID+"/layout?key=bad%20key", map[string]any{}, nil); code != 400 {
		t.Fatalf("invalid key accepted: %d", code)
	}
	req, _ := http.NewRequest("PUT", ts.URL+lay, strings.NewReader("{not json"))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-CSRF-Token", admin.csrf)
	if resp, err := admin.http.Do(req); err != nil || resp.StatusCode != 400 {
		t.Fatalf("invalid layout accepted: %v %v", err, resp.StatusCode)
	}

	var inv struct{ Link string }
	admin.do("POST", "/api/admin/users", map[string]any{"email": "reader@example.com", "role": "reader", "spaces": []string{sp.ID}}, &inv)
	reader := newClient(t, ts.URL)
	reader.do("POST", "/api/auth/password", map[string]string{"token": inv.Link[strings.Index(inv.Link, "#token=")+7:], "kind": "invite", "password": "another good passphrase"}, nil)
	reader.refreshCSRF()
	if code := reader.do("GET", lay, nil, nil); code != 200 {
		t.Fatalf("reader cannot read the layout: %d", code)
	}
	if code := reader.do("PUT", lay, map[string]any{"positions": map[string]any{}}, nil); code != 403 {
		t.Fatalf("reader saved a layout: %d", code)
	}
	if code := reader.do("GET", base+"/view", nil, nil); code != 200 {
		t.Fatalf("reader cannot see the view: %d", code)
	}
	stranger := newClient(t, ts.URL)
	if code := stranger.do("GET", base+"/view", nil, nil); code != 401 {
		t.Fatalf("anonymous view: %d", code)
	}
}
