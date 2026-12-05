package server

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/png"
	"io"
	"net/http"
	"strings"
	"testing"

	"archanalyser/internal/store"
)

func tinyPNG(t *testing.T) string {
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 4, 3))); err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(buf.Bytes())
}

func TestExports(t *testing.T) {
	srv, ts := setup(t)
	admin := adminClient(t, srv, ts.URL)
	var sp store.Space
	admin.do("POST", "/api/spaces", map[string]string{"name": "Shop"}, &sp)
	var conn map[string]any
	admin.do("POST", "/api/spaces/"+sp.ID+"/connections", map[string]string{"name": "PROD", "method": "role", "regions": "all"}, &conn)
	var p store.Project
	admin.do("POST", "/api/spaces/"+sp.ID+"/projects", map[string]any{"name": "Shop", "connectionId": conn["id"]}, &p)
	sc := &store.Scan{ProjectID: p.ID, ConnectionID: p.ConnectionID, StartedBy: "test"}
	srv.Store.CreateScan(sc)
	srv.Runner.Save(sc.ID, explorerScan())
	srv.Store.ScanFinished(sc.ID, store.ScanDone, "", map[string]any{"resources": 4})

	get := func(c *client, path string) (*http.Response, string) {
		t.Helper()
		resp, err := c.http.Get(ts.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp, string(b)
	}
	for format, ctype := range map[string]string{"xlsx": "spreadsheetml", "md": "text/markdown", "html": "text/html", "json": "application/json"} {
		resp, body := get(admin, "/api/scans/"+sc.ID+"/export/"+format+"?kind=program&program=shop&level=2")
		if resp.StatusCode != 200 || !strings.Contains(resp.Header.Get("Content-Type"), ctype) || !strings.Contains(resp.Header.Get("Content-Disposition"), `filename="shop-shop.`+format) {
			t.Fatalf("%s: %d %q %q", format, resp.StatusCode, resp.Header.Get("Content-Type"), resp.Header.Get("Content-Disposition"))
		}
		if format == "md" && !strings.Contains(body, "```mermaid") {
			t.Fatal("markdown without diagram")
		}
		if format == "html" && resp.Header.Get("Content-Security-Policy") != docCSP {
			t.Fatal("document served without its strict policy")
		}
	}
	if resp, _ := get(admin, "/api/scans/"+sc.ID+"/export/exe"); resp.StatusCode != 404 {
		t.Fatalf("unknown format: %d", resp.StatusCode)
	}

	var doc string
	if code := admin.do("POST", "/api/scans/"+sc.ID+"/document", map[string]any{"kind": "all", "diagram": "bm90IGEgcG5n"}, nil); code != 400 {
		t.Fatalf("non-PNG diagram accepted: %d", code)
	}
	req, _ := http.NewRequest("POST", ts.URL+"/api/scans/"+sc.ID+"/document", strings.NewReader(`{"kind":"all","diagram":"`+tinyPNG(t)+`"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-CSRF-Token", admin.csrf)
	resp, err := admin.http.Do(req)
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("document: %v %d", err, resp.StatusCode)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	doc = string(b)
	if !strings.Contains(doc, "data:image/png;base64,") || strings.Contains(doc, "<script") {
		t.Fatal("document must embed the diagram and no script")
	}

	// architecture dossier
	if code := admin.do("POST", "/api/scans/"+sc.ID+"/dossier", map[string]any{"kind": "all", "format": "pdf"}, nil); code != 400 {
		t.Fatalf("unknown dossier format: %d", code)
	}
	for format, ctype := range map[string]string{"docx": "wordprocessingml", "html": "text/html"} {
		req, _ := http.NewRequest("POST", ts.URL+"/api/scans/"+sc.ID+"/dossier", strings.NewReader(`{"kind":"program","program":"shop","format":"`+format+`","diagram":"`+tinyPNG(t)+`"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-CSRF-Token", admin.csrf)
		resp, err := admin.http.Do(req)
		if err != nil || resp.StatusCode != 200 {
			t.Fatalf("dossier %s: %v %d", format, err, resp.StatusCode)
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if !strings.Contains(resp.Header.Get("Content-Type"), ctype) || !strings.Contains(resp.Header.Get("Content-Disposition"), "dossier-shop") || len(b) == 0 {
			t.Fatalf("dossier %s: %q %q", format, resp.Header.Get("Content-Type"), resp.Header.Get("Content-Disposition"))
		}
	}

	// share links
	if code := admin.do("POST", "/api/projects/"+p.ID+"/shares", map[string]any{"scanId": sc.ID, "kind": "all", "days": 0}, nil); code != 400 {
		t.Fatalf("share without duration: %d", code)
	}
	var created struct {
		URL   string
		Share struct{ ID string }
	}
	if code := admin.do("POST", "/api/projects/"+p.ID+"/shares", map[string]any{"scanId": sc.ID, "kind": "program", "program": "shop", "days": 7, "diagram": tinyPNG(t)}, &created); code != 201 || !strings.Contains(created.URL, "/s/") {
		t.Fatalf("create share: %d %+v", code, created)
	}
	path := created.URL[strings.Index(created.URL, "/s/"):]
	anon := newClient(t, ts.URL)
	resp, body := get(anon, path)
	if resp.StatusCode != 200 || resp.Header.Get("Content-Security-Policy") != docCSP || resp.Header.Get("Referrer-Policy") != "no-referrer" {
		t.Fatalf("share view: %d %q", resp.StatusCode, resp.Header.Get("Content-Security-Policy"))
	}
	if !strings.Contains(body, "shop-alb") || !strings.Contains(body, "data:image/png;base64,") {
		t.Fatal("shared document misses the resources or the diagram")
	}
	if resp, _ := get(anon, "/s/not-a-token"); resp.StatusCode != 404 {
		t.Fatalf("unknown token: %d", resp.StatusCode)
	}
	var shares []map[string]any
	admin.do("GET", "/api/projects/"+p.ID+"/shares", nil, &shares)
	if len(shares) != 1 || shares[0]["label"] != "shop" || shares[0]["views"].(float64) != 1 {
		t.Fatalf("shares: %v", shares)
	}
	if _, ok := shares[0]["hash"]; ok {
		t.Fatal("token hash listed")
	}
	if code := admin.do("DELETE", "/api/shares/"+created.Share.ID, nil, nil); code != 200 {
		t.Fatalf("revoke: %d", code)
	}
	if resp, _ := get(anon, path); resp.StatusCode != 404 {
		t.Fatalf("revoked link still works: %d", resp.StatusCode)
	}

	// e-mail needs SMTP settings
	if code := admin.do("POST", "/api/scans/"+sc.ID+"/send", map[string]any{"kind": "all", "to": []string{"bob@example.com"}, "formats": []string{"xlsx"}}, nil); code != 409 {
		t.Fatalf("send without mail settings: %d", code)
	}

	// readers can export but not share or send
	var inv struct{ Link string }
	admin.do("POST", "/api/admin/users", map[string]any{"email": "reader@example.com", "role": "reader", "spaces": []string{sp.ID}}, &inv)
	reader := newClient(t, ts.URL)
	reader.do("POST", "/api/auth/password", map[string]string{"token": inv.Link[strings.Index(inv.Link, "#token=")+7:], "kind": "invite", "password": "another good passphrase"}, nil)
	reader.refreshCSRF()
	if resp, _ := get(reader, "/api/scans/"+sc.ID+"/export/xlsx"); resp.StatusCode != 200 {
		t.Fatalf("reader export: %d", resp.StatusCode)
	}
	if code := reader.do("POST", "/api/projects/"+p.ID+"/shares", map[string]any{"scanId": sc.ID, "kind": "all", "days": 1}, nil); code != 403 {
		t.Fatalf("reader shared: %d", code)
	}
	if code := reader.do("POST", "/api/scans/"+sc.ID+"/send", map[string]any{"kind": "all", "to": []string{"x@example.com"}, "formats": []string{"xlsx"}}, nil); code != 403 {
		t.Fatalf("reader sent: %d", code)
	}
}
