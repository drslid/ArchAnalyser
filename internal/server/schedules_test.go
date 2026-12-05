package server

import (
	"strings"
	"testing"
	"time"

	"archanalyser/internal/diff"
	"archanalyser/internal/graph"
	"archanalyser/internal/store"
)

func TestSchedules(t *testing.T) {
	srv, ts := setup(t)
	admin := adminClient(t, srv, ts.URL)
	var me struct{ User store.User }
	admin.do("GET", "/api/auth/me", nil, &me)
	var sp store.Space
	admin.do("POST", "/api/spaces", map[string]string{"name": "Shop"}, &sp)
	var conn map[string]any
	admin.do("POST", "/api/spaces/"+sp.ID+"/connections", map[string]string{"name": "PROD", "method": "role", "roleArn": "arn:aws:iam::123456789012:role/ArchAnalyserReadOnly"}, &conn)
	var p store.Project
	if code := admin.do("POST", "/api/spaces/"+sp.ID+"/projects", map[string]any{"name": "Shop PROD", "connectionId": conn["id"]}, &p); code != 201 {
		t.Fatalf("project: %d", code)
	}
	base := "/api/projects/" + p.ID + "/schedule"

	var got struct {
		Schedule *store.Schedule
		Mail     bool
	}
	if code := admin.do("GET", base, nil, &got); code != 200 || got.Schedule != nil || got.Mail {
		t.Fatalf("no schedule yet: %d %+v", code, got)
	}
	// a reader outside the space cannot receive the report
	outsider := &store.User{Email: "eve@example.com", Name: "Eve", Role: "reader"}
	if err := srv.Store.CreateUser(outsider); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []map[string]any{
		{"freq": "hourly", "hour": 6},
		{"freq": "daily", "hour": 24},
		{"freq": "weekly", "weekday": 7, "hour": 6},
		{"freq": "daily", "hour": 6, "tz": "Mars/Base"},
		{"freq": "daily", "hour": 6, "recipients": []string{outsider.ID}},
		{"freq": "daily", "hour": 6, "recipients": []string{"nobody"}},
	} {
		if code := admin.do("PUT", base, bad, nil); code != 400 {
			t.Errorf("accepted %v: %d", bad, code)
		}
	}
	var sc store.Schedule
	if code := admin.do("PUT", base, map[string]any{"freq": "weekly", "weekday": 1, "hour": 6, "tz": "Europe/Paris", "recipients": []string{me.User.ID, me.User.ID}, "onlyChanges": true}, &sc); code != 200 {
		t.Fatalf("save: %d", code)
	}
	next, err := time.Parse(time.RFC3339, sc.NextAt)
	paris, _ := time.LoadLocation("Europe/Paris")
	if err != nil || !next.After(time.Now()) || next.In(paris).Weekday() != time.Monday || next.In(paris).Hour() != 6 || len(sc.Recipients) != 1 || sc.CreatedBy != me.User.ID {
		t.Fatalf("saved: %+v", sc)
	}

	// a due run starts one scan on behalf of the author, then waits for the next one
	sc.NextAt = time.Now().Add(-time.Minute).UTC().Format(time.RFC3339)
	if err := srv.Store.SaveSchedule(&sc); err != nil {
		t.Fatal(err)
	}
	srv.runSchedules(time.Now())
	srv.runSchedules(time.Now())
	scans, _ := srv.Store.ListScans(p.ID, 10)
	after, _ := srv.Store.GetSchedule(p.ID)
	if len(scans) != 1 || scans[0].Origin != store.OriginSchedule || scans[0].StartedBy != me.User.ID || after.LastScan != scans[0].ID || after.NextAt <= time.Now().UTC().Format(time.RFC3339) {
		t.Fatalf("run: %d scans %+v, schedule %+v", len(scans), scans, after)
	}
	entries, _, _ := srv.Store.ListAudit(store.AuditFilter{Limit: 5})
	found := false
	for _, e := range entries {
		found = found || e.Action == "scan.started" && e.Detail == "scheduled"
	}
	if !found {
		t.Fatalf("audit: %+v", entries)
	}

	// an author who may no longer start scans in the space stops the schedule
	sc.CreatedBy, sc.NextAt = outsider.ID, time.Now().Add(-time.Minute).UTC().Format(time.RFC3339)
	srv.Store.SaveSchedule(&sc)
	srv.runSchedules(time.Now())
	if _, err := srv.Store.GetSchedule(p.ID); err == nil {
		t.Fatal("schedule kept for an author without rights")
	}
	if scans, _ := srv.Store.ListScans(p.ID, 10); len(scans) != 1 {
		t.Fatalf("scan started for an author without rights: %d", len(scans))
	}

	if code := admin.do("PUT", base, map[string]any{"freq": "daily", "hour": 7}, nil); code != 200 {
		t.Fatalf("save again: %d", code)
	}
	if code := admin.do("DELETE", base, nil, nil); code != 200 {
		t.Fatalf("delete: %d", code)
	}
	if admin.do("GET", base, nil, &got); got.Schedule != nil {
		t.Fatal("schedule left after delete")
	}
}

func TestReportMail(t *testing.T) {
	srv, _ := setup(t)
	p := &store.Project{ID: "p1", Name: "Shop <PROD>"}
	prev := &store.Scan{ID: "s1", CreatedAt: "2026-11-26T06:00:00Z"}
	cur := &store.Scan{ID: "s2", CreatedAt: "2026-11-27T06:00:00Z"}
	d := &diff.Result{
		Added:   []diff.Item{{Type: "lambda:function", Name: "<img src=x onerror=alert(1)>"}},
		Changed: []diff.Item{{Type: "ecs:service", Name: "api", Changes: []diff.Change{{Key: "image", A: "v1", B: "v2"}, {Key: "cpu", A: "256", B: "512"}}}},
		New:     []graph.Finding{{Resource: "r1", Severity: "high", Check: "public-bucket", Detail: "open"}},
		Names:   map[string]string{"r1": "data-bucket"},
	}
	for i := range 20 {
		d.Removed = append(d.Removed, diff.Item{Type: "s3:bucket", Name: "old-" + string(rune('a'+i))})
	}
	m := srv.reportMail("en", &scanReport{project: p, scan: cur, prev: prev, diff: d, tz: "Europe/Paris"}, "https://arch.example.com")
	if !strings.Contains(m.Subject, "Shop <PROD>") || strings.Contains(m.HTML, "<img src=x") || !strings.Contains(m.HTML, "&lt;img src=x") {
		t.Fatalf("escaping: %q\n%s", m.Subject, m.HTML)
	}
	for _, want := range []string{"image v1 → v2 (+1)", "data-bucket", "2026-11-27 07:00 (Europe/Paris)", "https://arch.example.com/projects/p1/explore?scan=s2&tab=compare", "5 more"} {
		if !strings.Contains(m.Text, want) {
			t.Errorf("text without %q:\n%s", want, m.Text)
		}
	}
	failed := srv.reportMail("fr", &scanReport{project: p, scan: &store.Scan{ID: "s3", Error: "AccessDenied"}, failed: true, tz: "UTC"}, "https://arch.example.com")
	if !strings.Contains(failed.Text, "AccessDenied") || failed.Subject == m.Subject {
		t.Fatalf("failure mail: %q\n%s", failed.Subject, failed.Text)
	}
}
