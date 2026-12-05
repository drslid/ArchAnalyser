package export

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"

	"archanalyser/internal/graph"
	"archanalyser/internal/view"
)

func sampleScan() *graph.Scan {
	n := func(id, typ, name string, props map[string]any) *graph.Node {
		return &graph.Node{ID: id, Type: typ, Name: name, Region: "eu-central-1", Program: "shop", Env: "PROD", Props: props}
	}
	return &graph.Scan{
		StartedAt: time.Date(2026, 11, 20, 9, 30, 0, 0, time.UTC),
		Accounts:  []graph.Account{{ID: "123456789012", Alias: "shop-prod", Regions: []string{"eu-central-1"}}},
		Programs:  []string{"shop", "other"},
		Nodes: []*graph.Node{
			{ID: "internet", Type: "net:internet", Name: "Internet"},
			n("lb", "elbv2:load-balancer", "shop-alb", map[string]any{"scheme": "internet-facing", "lbType": "application"}),
			n("svc", "ecs:service", "shop-api", map[string]any{"launchType": "FARGATE", "running": 2.0, "desired": 2.0}),
			n("sg", "ec2:security-group", "shop-alb-sg", map[string]any{"groupId": "sg-1"}),
			{ID: "other", Type: "s3:bucket", Name: "other <script>", Program: "other"},
		},
		Edges: []graph.Edge{
			{From: "lb", To: "svc", Kind: graph.RoutesTo, Label: "/api/*"},
			{From: "lb", To: "sg", Kind: graph.HasSG},
			{From: "internet", To: "sg", Kind: graph.Allows, Label: "tcp/443"},
			{From: "internet", To: "lb", Kind: graph.ReachesSG, Label: "tcp/443"},
		},
		Flows:    []graph.Flow{{Entry: "lb", Program: "shop", Env: "PROD", Hops: []graph.Hop{{Node: "lb"}, {Node: "svc", Via: graph.RoutesTo}}}},
		Findings: []graph.Finding{{Check: "no-waf", Severity: "medium", Resource: "lb", Detail: "Internet-facing ALB without WAF"}, {Check: "bucket-public", Severity: "high", Resource: "other", Detail: "x"}},
	}
}

func TestSubset(t *testing.T) {
	s := Subset(sampleScan(), map[string]bool{"lb": true, "svc": true, "sg": true, "internet": true})
	if len(s.Nodes) != 4 || len(s.Findings) != 1 || len(s.Flows) != 1 || len(s.Programs) != 1 {
		t.Fatalf("subset: %d nodes, %d findings, %d flows, programs %v", len(s.Nodes), len(s.Findings), len(s.Flows), s.Programs)
	}
	if full := sampleScan(); Subset(full, nil) != full {
		t.Fatal("nil scope must return the scan itself")
	}
}

func TestXLSX(t *testing.T) {
	var buf bytes.Buffer
	scope := map[string]bool{"lb": true, "svc": true, "sg": true, "internet": true}
	if err := XLSX(&buf, sampleScan(), scope, Meta{Project: "Shop", Scope: "shop", Lang: "fr"}); err != nil {
		t.Fatal(err)
	}
	f, err := excelize.OpenReader(&buf)
	if err != nil {
		t.Fatal(err)
	}
	sheets := f.GetSheetList()
	if sheets[0] != "Synthèse" || len(sheets) != 12 || sheets[5] != "Matrice des flux" {
		t.Fatalf("sheets: %v", sheets)
	}
	for _, sh := range sheets {
		if len([]rune(sh)) > 31 || strings.ContainsAny(sh, `:\/?*[]`) {
			t.Fatalf("invalid sheet name %q", sh)
		}
	}
	rows, _ := f.GetRows("Constats")
	if len(rows) != 2 || rows[1][0] != "Moyenne" {
		t.Fatalf("findings sheet must hold the scoped finding with a translated severity: %v", rows)
	}
	b2, _ := f.GetCellValue("Synthèse", "B3")
	if b2 != "shop" {
		t.Fatalf("scope cell: %q", b2)
	}
	mx, _ := f.GetRows("Matrice des security groups")
	if len(mx) < 2 || mx[1][1] != "tcp/443" {
		t.Fatalf("matrix sheet: %v", mx)
	}
}

func TestSheetName(t *testing.T) {
	used := map[string]bool{}
	a := sheetName("Rules: load/balancer [all] with a very long title indeed", used)
	b := sheetName("Rules: load/balancer [all] with a very long title indeed", used)
	if a == b || len([]rune(a)) > 31 || len([]rune(b)) > 31 || strings.ContainsAny(a+b, `:\/?*[]`) {
		t.Fatalf("names %q %q", a, b)
	}
}

func TestMarkdown(t *testing.T) {
	s := sampleScan()
	v := view.Build(s, view.Options{Level: 1})
	var buf bytes.Buffer
	if err := Markdown(&buf, s, nil, v, Meta{Project: "Shop", Lang: "en"}); err != nil {
		t.Fatal(err)
	}
	md := buf.String()
	for _, want := range []string{"# Shop", "```mermaid\nflowchart LR", "## Findings", "| Medium |", "Whole account"} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown misses %q", want)
		}
	}
	if strings.Contains(md, "<script>") {
		t.Fatal("markup must be escaped in Markdown")
	}
}

func TestMermaidEscapes(t *testing.T) {
	v := &view.View{Nodes: []view.Node{{ID: "a", Type: "s3:bucket", Name: `x"]; click a call evil("`}, {ID: "b", Type: "lambda:function", Name: "b"}},
		Edges: []view.Edge{{ID: "e", Source: "a", Target: "b", Class: "traffic", Label: `"|bad`}}}
	m := Mermaid(v, "en")
	if strings.Contains(m, `x"]`) || strings.Contains(m, `("`) && !strings.Contains(m, "#quot;") {
		t.Fatalf("labels not escaped: %s", m)
	}
}

func TestHTML(t *testing.T) {
	var buf bytes.Buffer
	png := []byte("\x89PNG\r\n\x1a\nfake")
	if err := HTML(&buf, sampleScan(), nil, Meta{Project: "Shop", Lang: "ar", Diagram: png, Expires: "2026-12-01"}); err != nil {
		t.Fatal(err)
	}
	doc := buf.String()
	for _, want := range []string{`dir="rtl"`, `src="data:image/png;base64,`, "other &lt;script&gt;", "sev-high", "2026-12-01"} {
		if !strings.Contains(doc, want) {
			t.Errorf("document misses %q", want)
		}
	}
	if strings.Contains(doc, "<script") {
		t.Fatal("the document must not contain scripts")
	}
}

func TestFileName(t *testing.T) {
	got := FileName("Shop Platform", "checkout · INT", time.Date(2026, 11, 24, 0, 0, 0, 0, time.UTC), "xlsx")
	if got != "shop-platform-checkout-int-2026-11-24.xlsx" {
		t.Fatalf("file name %q", got)
	}
	if FileName("../..", "", time.Time{}, "md") != "architecture.md" {
		t.Fatal("unsafe name not replaced")
	}
}
