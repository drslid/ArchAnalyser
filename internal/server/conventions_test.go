package server

import (
	"testing"

	"archanalyser/internal/store"
)

func TestConventions(t *testing.T) {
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
	if err := srv.Runner.Save(sc.ID, explorerScan()); err != nil {
		t.Fatal(err)
	}
	srv.Store.ScanFinished(sc.ID, store.ScanDone, "", map[string]any{"resources": 4})

	type outline struct {
		Programs []struct {
			Name string
			Envs map[string]int
		}
		EnvOrder []string
	}
	program := func() (string, map[string]int, []string) {
		var o outline
		if code := admin.do("GET", "/api/scans/"+sc.ID+"/outline", nil, &o); code != 200 || len(o.Programs) == 0 {
			t.Fatalf("outline: %d %+v", code, o)
		}
		return o.Programs[0].Name, o.Programs[0].Envs, o.EnvOrder
	}
	name, _, order := program()
	if name != "shop" || len(order) != 13 || order[0] != "DEV" {
		t.Fatalf("built-in classification: %q %v", name, order)
	}

	var got struct {
		Custom   bool
		CanWrite bool
		Defaults struct{ Envs []struct{ Name string } }
	}
	if code := admin.do("GET", "/api/spaces/"+sp.ID+"/conventions", nil, &got); code != 200 || got.Custom || !got.CanWrite || len(got.Defaults.Envs) != 13 {
		t.Fatalf("get conventions: %d %+v", code, got)
	}
	if code := admin.do("PUT", "/api/spaces/"+sp.ID+"/conventions", map[string]any{"rules": []map[string]string{{"match": "shop"}}}, nil); code != 400 {
		t.Fatalf("a rule without program nor environment must be refused: %d", code)
	}
	if code := admin.do("PUT", "/api/spaces/"+sp.ID+"/conventions", map[string]any{"envs": []map[string]any{{"name": "HML", "aliases": []string{"x"}}, {"name": "PROD", "aliases": []string{"x"}}}}, nil); code != 400 {
		t.Fatalf("one word for two environments must be refused: %d", code)
	}
	conv := map[string]any{
		"envs":    []map[string]any{{"name": "HML", "aliases": []string{"homol"}}, {"name": "PROD", "aliases": []string{"prd", "prod"}}},
		"renames": map[string]string{" Shop ": "boutique"},
	}
	if code := admin.do("PUT", "/api/spaces/"+sp.ID+"/conventions", conv, &got); code != 200 || !got.Custom {
		t.Fatalf("put conventions: %d", code)
	}
	var envs map[string]int
	if name, envs, order = program(); name != "boutique" || len(order) != 2 || order[0] != "HML" || len(envs) != 0 {
		t.Fatalf("conventions not applied: %q %v %v", name, order, envs)
	}

	// the account environment fills resources without one; it is kept when a project update omits it
	upd := map[string]any{"name": "Shop", "connectionId": p.ConnectionID, "env": "prd"}
	if code := admin.do("PUT", "/api/projects/"+p.ID, upd, nil); code != 200 {
		t.Fatalf("project env: %d", code)
	}
	if _, envs, _ = program(); envs["PROD"] == 0 {
		t.Fatalf("account environment not applied: %v", envs)
	}
	delete(upd, "env")
	upd["description"] = "updated"
	admin.do("PUT", "/api/projects/"+p.ID, upd, nil)
	if q, _ := srv.Store.GetProject(p.ID); q.Env != "prd" {
		t.Fatalf("env lost on update: %q", q.Env)
	}
	upd["env"] = "bad env!"
	if code := admin.do("PUT", "/api/projects/"+p.ID, upd, nil); code != 400 {
		t.Fatalf("invalid env accepted: %d", code)
	}

	// review: saved conventions with GET, a preview with POST (nothing stored)
	var rv struct {
		Review struct {
			Total    int
			Programs []struct{ Name string }
		}
		EnvOrder []string
		Env      string
	}
	if code := admin.do("GET", "/api/scans/"+sc.ID+"/review", nil, &rv); code != 200 || rv.Review.Total == 0 || rv.Review.Programs[0].Name != "boutique" || rv.Env != "prd" {
		t.Fatalf("review: %d %+v", code, rv)
	}
	if code := admin.do("POST", "/api/scans/"+sc.ID+"/review", map[string]any{"conventions": map[string]any{}, "env": ""}, &rv); code != 200 || rv.Review.Programs[0].Name != "shop" || len(rv.EnvOrder) != 13 {
		t.Fatalf("preview: %d %+v", code, rv)
	}
	if name, _, _ = program(); name != "boutique" {
		t.Fatalf("a preview must not change the saved conventions: %q", name)
	}

	// {} restores the built-in conventions
	if code := admin.do("PUT", "/api/spaces/"+sp.ID+"/conventions", map[string]any{}, &got); code != 200 || got.Custom {
		t.Fatalf("reset: %d %+v", code, got)
	}
	if name, envs, _ = program(); name != "shop" || envs["PROD"] == 0 {
		t.Fatalf("after reset: %q %v", name, envs)
	}
	if n := countAudit(t, srv, "space.conventions"); n != 2 {
		t.Fatalf("audit entries: %d", n)
	}
}

func countAudit(t *testing.T, srv *Server, action string) int {
	t.Helper()
	var n int
	if err := srv.Store.DB.QueryRow(`SELECT COUNT(*) FROM audit WHERE action = ?`, action).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}
