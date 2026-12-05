package server

import (
	"encoding/csv"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"archanalyser/internal/analyze"
	"archanalyser/internal/graph"
	"archanalyser/internal/store"
)

func TestRecommendations(t *testing.T) {
	srv, ts := setup(t)
	admin := adminClient(t, srv, ts.URL)
	var sp store.Space
	admin.do("POST", "/api/spaces", map[string]string{"name": "Shop"}, &sp)
	var conn map[string]any
	admin.do("POST", "/api/spaces/"+sp.ID+"/connections", map[string]string{"name": "PROD", "method": "role", "regions": "all"}, &conn)
	var p store.Project
	if code := admin.do("POST", "/api/spaces/"+sp.ID+"/projects", map[string]any{"name": "Shop's", "connectionId": conn["id"]}, &p); code != 201 {
		t.Fatalf("project: %d", code)
	}
	sc := &store.Scan{ProjectID: p.ID, ConnectionID: p.ConnectionID, StartedBy: "test"}
	if err := srv.Store.CreateScan(sc); err != nil {
		t.Fatal(err)
	}
	// 25 untagged functions of one program (two CLI calls), one with a formula-like name, one of another program
	g := &graph.Scan{TagRegions: []string{"eu-central-1"}}
	for i := range 25 {
		name := fmt.Sprintf("shop-prod-fn%02d", i)
		if i == 0 {
			name = "=shop-prod-x'y"
		}
		g.Nodes = append(g.Nodes, &graph.Node{ID: "arn:aws:lambda:eu-central-1:123456789012:function:" + name, Type: "lambda:function", Name: name, Region: "eu-central-1"})
	}
	g.Nodes = append(g.Nodes, &graph.Node{ID: "arn:aws:lambda:eu-central-1:123456789012:function:blog-prod-api", Type: "lambda:function", Name: "blog-prod-api", Region: "eu-central-1"})
	g = analyze.Reclassify(g, analyze.NewClassifier(nil, "")) // as the engine does after collection
	if err := srv.Runner.Save(sc.ID, g); err != nil {
		t.Fatal(err)
	}
	srv.Store.ScanFinished(sc.ID, store.ScanDone, "", map[string]any{"resources": len(g.Nodes)})
	// "shop" is on most resources, hence a platform word: rules name the programs
	rules := map[string]any{"rules": []map[string]string{{"match": "shop", "program": "shop"}, {"match": "blog", "program": "blog"}}}
	if code := admin.do("PUT", "/api/spaces/"+sp.ID+"/conventions", rules, nil); code != 200 {
		t.Fatalf("conventions: %d", code)
	}
	base := "/api/scans/" + sc.ID + "/recommendations"

	var rec struct {
		TagsRead           bool
		ProgramKey, EnvKey string
		Total              int
		Suggestions        []struct{ Tags map[string]string }
	}
	if code := admin.do("GET", base, nil, &rec); code != 200 || !rec.TagsRead || rec.Total != 26 || len(rec.Suggestions) != 26 {
		t.Fatalf("recommendations: %d %+v", code, rec)
	}
	if rec.ProgramKey != "Application" || rec.EnvKey != "Environment" || rec.Suggestions[0].Tags["Environment"] != "PROD" {
		t.Fatalf("default keys: %+v", rec)
	}
	if code := admin.do("GET", base+"?kind=program&program=blog", nil, &rec); code != 200 || rec.Total != 1 || rec.Suggestions[0].Tags["Application"] != "blog" {
		t.Fatalf("scoped: %d %+v", code, rec)
	}
	if code := admin.do("GET", base+"?format=xml", nil, nil); code != 400 {
		t.Fatalf("unknown format: %d", code)
	}

	get := func(q string) (string, string) {
		resp, err := admin.http.Get(ts.URL + base + q)
		if err != nil || resp.StatusCode != 200 {
			t.Fatalf("GET %s: %v %v", q, err, resp.StatusCode)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return string(b), resp.Header.Get("Content-Disposition")
	}
	body, disp := get("?format=csv&kind=program&program=shop")
	if !strings.Contains(disp, "attachment") || !strings.Contains(disp, ".csv") {
		t.Fatalf("csv disposition: %q", disp)
	}
	rows, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(body, "\ufeff"))).ReadAll()
	if err != nil || len(rows) != 1+25*2 || rows[0][0] != "arn" {
		t.Fatalf("csv: %v %d %v", err, len(rows), rows[:1])
	}
	for _, r := range rows[1:] {
		if strings.HasPrefix(r[2], "=") || strings.HasPrefix(r[5], "=") {
			t.Fatalf("formula not neutralised: %v", r)
		}
	}

	script, disp := get("?format=sh&kind=program&program=shop")
	if !strings.Contains(disp, ".sh") || !strings.HasPrefix(script, "#!/bin/sh\n") {
		t.Fatalf("script: %q %q", disp, script[:min(len(script), 40)])
	}
	if n := strings.Count(script, "\ntag '"); n != 2 {
		t.Fatalf("25 resources need 2 calls of at most 20, got %d:\n%s", n, script)
	}
	if !strings.Contains(script, `'arn:aws:lambda:eu-central-1:123456789012:function:=shop-prod-x'\''y'`) || !strings.Contains(script, "\ntag 'eu-central-1' ") {
		t.Fatalf("quoting:\n%s", script)
	}
	if !strings.Contains(script, "Shop's") || strings.Contains(script, "blog-prod-api") {
		t.Fatalf("header or scope:\n%s", script)
	}
	entries, _, _ := srv.Store.ListAudit(store.AuditFilter{Limit: 1})
	if len(entries) != 1 || entries[0].Action != "export.tags" {
		t.Fatalf("audit: %+v", entries)
	}

	// a selection: chosen resources and keys only, never a resource outside the suggestions
	post := func(body string) (int, string) {
		req, _ := http.NewRequest("POST", ts.URL+base+"/tags?kind=program&program=shop", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-CSRF-Token", admin.csrf)
		resp, err := admin.http.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}
	one := "arn:aws:lambda:eu-central-1:123456789012:function:shop-prod-fn03"
	code, picked := post(`{"format":"sh","ids":["` + one + `","arn:aws:s3:::not-suggested"],"keys":["Application"]}`)
	if code != 200 || strings.Count(picked, "\ntag '") != 1 || !strings.Contains(picked, "'"+one+"'") || strings.Contains(picked, "not-suggested") || strings.Contains(picked, "Environment") {
		t.Fatalf("selection: %d\n%s", code, picked)
	}
	if code, body := post(`{"format":"csv","keys":["Environment"]}`); code != 200 || strings.Count(body, "\n") != 1+25 || strings.Contains(body, "Application") {
		t.Fatalf("csv selection: %d\n%s", code, body)
	}
	if code, _ := post(`{"format":"sh","ids":[]}`); code != 400 {
		t.Fatalf("empty selection: %d", code)
	}
	if code, _ := post(`{"format":"xml"}`); code != 400 {
		t.Fatalf("unknown format: %d", code)
	}
}

// fakeAWS answers like the AWS CLI: "gone" resources are refused, a "bad" one fails the whole
// call, a "flaky" one fails in a batch but not alone.
const fakeAWS = `#!/bin/sh
echo "$*" >> "$AWS_LOG"
if [ "$1 $2" = "sts get-caller-identity" ]; then echo "${FAKE_ACCOUNT:-123456789012}"; exit 0; fi
shift 2
arns=''
query=''
while [ $# -gt 0 ]; do
  case $1 in
    --query) query=$2; shift 2 ;;
    --resource-arn-list) shift; while [ $# -gt 0 ] && [ "${1#--}" = "$1" ]; do arns="$arns $1"; shift; done ;;
    *) shift 2 ;;
  esac
done
case $arns in *bad*) echo 'An error occurred (InvalidParameterException) when calling the TagResources operation: bad ARN' >&2; exit 254 ;; esac
case $query in
  keys*) out=''; for a in $arns; do case $a in *gone*|*flaky*) out="$out$(printf '\t')$a" ;; esac; done; printf '%s\n' "${out#?}" ;;
  *) case $arns in *gone*) printf 'InvalidParameterException\tResource not found\n' ;; *) echo None ;; esac ;;
esac
`

func TestTagScriptRuns(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "aws"), []byte(fakeAWS), 0o755); err != nil {
		t.Fatal(err)
	}
	rec := &analyze.Recommendations{}
	add := func(name string) {
		rec.Suggestions = append(rec.Suggestions, analyze.TagSuggestion{ID: "arn:aws:lambda:eu-central-1:123456789012:function:" + name, Name: name, Region: "eu-central-1", Tags: map[string]string{"Application": "shop"}})
	}
	for i := range 18 {
		add(fmt.Sprintf("ok%02d", i))
	}
	add("gone")
	add("flaky")
	add("bad")
	add("ok18")
	script := TagScript(rec, "Shop!", "2026-11-27", "123456789012")
	if strings.Contains(script, "Shop!") {
		t.Fatal("! left in a comment: bash history expansion when pasted")
	}
	path := filepath.Join(dir, "tags.sh")
	if err := os.WriteFile(path, []byte(script), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, shell := range []string{"sh", "bash"} {
		if _, err := exec.LookPath(shell); err != nil {
			continue
		}
		t.Run(shell, func(t *testing.T) { checkTagScript(t, shell, dir, path, script) })
	}
}

func checkTagScript(t *testing.T, shell, dir, path, script string) {
	run := func(account string, stdin string, args ...string) (string, int, string) {
		log := filepath.Join(dir, shell+"-calls-"+account)
		cmd := exec.Command(shell, args...)
		cmd.Env = []string{"PATH=" + dir + ":/usr/bin:/bin", "AWS_LOG=" + log, "FAKE_ACCOUNT=" + account}
		cmd.Stdin = strings.NewReader(stdin)
		out, _ := cmd.CombinedOutput()
		calls, _ := os.ReadFile(log)
		return string(out), cmd.ProcessState.ExitCode(), string(calls)
	}

	out, code, _ := run("123456789012", "", path)
	if code != 1 || !strings.Contains(out, "[2/2] eu-central-1, 2 resources") || !strings.Contains(out, "Done: 20 resources tagged, 2 not tagged:") {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	if !strings.Contains(out, "function:gone\n    InvalidParameterException") || !strings.Contains(out, "function:bad\n") || strings.Contains(out, "function:flaky\n") {
		t.Fatalf("failures:\n%s", out)
	}

	out, code, calls := run("999999999999", "", path)
	if code != 2 || !strings.Contains(out, "signed in to account 999999999999") || strings.Contains(calls, "tag-resources") {
		t.Fatalf("other account: exit %d\n%s\n%s", code, out, calls)
	}

	// pasted in a terminal: the script ends, the shell it was pasted in goes on
	out, _, _ = run("123456789012", script+"echo still-here\n")
	if !strings.Contains(out, "Done: 20 resources tagged") || !strings.Contains(out, "still-here") {
		t.Fatalf("pasted:\n%s", out)
	}
}
