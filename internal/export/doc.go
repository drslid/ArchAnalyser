package export

import (
	"encoding/base64"
	"fmt"
	"html/template"
	"io"
	"strings"

	"archanalyser/internal/graph"
	"archanalyser/internal/i18n"
	"archanalyser/internal/tables"
)

// docRows limits each table of the HTML document; the workbook has everything.
const docRows = 400

type docTable struct {
	Title   string
	Columns []tables.Column
	Rows    [][]docCell
	More    string
}

type docCell struct {
	Lines []string
	Kind  string
	Sev   string
}

type docMatrix struct {
	Sources []tables.Axis
	Targets []tables.Axis
	Cells   [][]string // [source][target]
}

type docView struct {
	Lang, Dir, Title, Scope, ReadOnly, Generated, Expires string
	L                                                     map[string]string
	Sum                                                   summary
	Findings                                              []string
	Diagram                                               template.URL
	Tables                                                []docTable
	Matrix                                                *docMatrix
}

// HTML writes a self-contained document (no script, no external resource): summary, diagram, tables.
// It prints well (A4 landscape) and is what share links and e-mails carry.
func HTML(w io.Writer, s *graph.Scan, scope map[string]bool, m Meta) error {
	lang := m.Lang
	sum := summarize(Subset(s, scope), m)
	v := docView{Lang: lang, Dir: "ltr", Title: m.Project, Scope: m.scope(), ReadOnly: i18n.T(lang, "x.readOnly"), Generated: sum.Generated, Sum: sum, L: map[string]string{}}
	if v.Title == "" {
		v.Title = "ArchAnalyser"
	}
	if i18n.RTL(lang) {
		v.Dir = "rtl"
	}
	if m.Expires != "" {
		v.Expires = i18n.T(lang, "x.expires", "date", m.Expires)
	}
	for _, k := range []string{"x.scope", "x.account", "x.regions", "x.scanDate", "x.resources", "x.flows", "x.findings", "x.missing", "x.diagram", "x.matrix", "x.matrixHelp", "x.sources", "x.contents"} {
		v.L[strings.TrimPrefix(k, "x.")] = i18n.T(lang, k)
	}
	for _, sev := range []string{"high", "medium", "low", "info"} {
		if n := sum.Findings[sev]; n > 0 {
			v.Findings = append(v.Findings, fmt.Sprintf("%d %s", n, i18n.T(lang, "sev."+sev)))
		}
	}
	if len(m.Diagram) > 0 {
		// the PNG was decoded and checked by the caller: a data URL of it is inert
		v.Diagram = template.URL("data:image/png;base64," + base64.StdEncoding.EncodeToString(m.Diagram)) // nosemgrep: go.lang.security.audit.net.unescaped-data-in-url.unescaped-data-in-url -- base64 of a PNG the caller decoded
	}
	for _, name := range docTables {
		if t := narrow(tables.Build(s, name, lang, scope)); len(t.Rows) > 0 {
			v.Tables = append(v.Tables, docTableOf(t, lang, docRows))
		}
	}
	if mx := tables.SGMatrix(s, scope); len(mx.Targets) > 0 && len(mx.Targets) <= 60 {
		dm := &docMatrix{Sources: mx.Sources, Targets: mx.Targets, Cells: make([][]string, len(mx.Sources))}
		for i := range dm.Cells {
			dm.Cells[i] = make([]string, len(mx.Targets))
		}
		for _, c := range mx.Cells {
			dm.Cells[c.Source][c.Target] = strings.Join(c.Ports, " ")
		}
		v.Matrix = dm
	}
	return docTmpl.Execute(w, v)
}

// docTableOf turns a table into document rows, at most max of them.
func docTableOf(t *tables.Table, lang string, max int) docTable {
	dt := docTable{Title: t.Title, Columns: t.Columns}
	for i, r := range t.Rows {
		if i == max {
			dt.More = i18n.T(lang, "x.more", "n", fmt.Sprint(len(t.Rows)-max))
			break
		}
		row := make([]docCell, len(t.Columns))
		for j, c := range t.Columns {
			val := r[c.Key]
			dc := docCell{Kind: c.Kind}
			if c.Kind == "severity" {
				dc.Sev, val = val, i18n.T(lang, "sev."+val)
			}
			if val != "" {
				dc.Lines = strings.Split(val, "\n")
			}
			row[j] = dc
		}
		dt.Rows = append(dt.Rows, row)
	}
	return dt
}

var docTmpl = template.Must(template.New("doc").Parse(`<!doctype html>
<html lang="{{.Lang}}" dir="{{.Dir}}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="robots" content="noindex, nofollow">
<title>{{.Title}} · {{.Scope}}</title>
<style>{{block "style" .}}
:root { color-scheme: light; }
* { box-sizing: border-box; }
body { margin: 0; font: 14px/1.5 "Google Sans", Roboto, "Segoe UI", system-ui, -apple-system, "Noto Sans", "Noto Sans Arabic", "PingFang SC", "Microsoft YaHei", sans-serif; color: #1f1f1f; background: #f8fafd; }
main { max-width: 1280px; margin: 0 auto; padding: 32px 24px 48px; }
header h1 { font-size: 28px; font-weight: 400; margin: 0; }
header .scope { color: #444746; margin-top: 4px; font-size: 15px; }
.note { color: #5f6368; font-size: 12px; margin-top: 8px; }
.kpis { display: flex; flex-wrap: wrap; gap: 12px; margin: 24px 0; }
.kpi { background: #fff; border: 1px solid #dde3ea; border-radius: 16px; padding: 12px 18px; min-width: 150px; }
.kpi .label { font-size: 12px; color: #444746; }
.kpi .value { font-size: 20px; font-variant-numeric: tabular-nums; }
section { background: #fff; border: 1px solid #dde3ea; border-radius: 20px; padding: 20px 24px; margin-top: 20px; break-inside: auto; }
h2 { font-size: 18px; font-weight: 500; margin: 0 0 12px; }
.diagram img { width: 100%; height: auto; display: block; border-radius: 8px; }
.scroll { overflow-x: auto; }
table { border-collapse: collapse; width: 100%; font-size: 12px; }
th { text-align: start; font-weight: 500; color: #444746; background: #f0f4f9; padding: 6px 8px; border-bottom: 1px solid #c4c7c5; vertical-align: bottom; }
td { padding: 6px 8px; border-bottom: 1px solid #e3e3e3; vertical-align: top; overflow-wrap: anywhere; min-width: 9ch; max-width: 42ch; }
td.number { text-align: end; font-variant-numeric: tabular-nums; }
td.code, td.mono { font-family: ui-monospace, Menlo, Consolas, "Roboto Mono", monospace; font-size: 11px; }
thead { display: table-header-group; }
tr { break-inside: avoid; }
.sev { display: inline-block; border-radius: 6px; padding: 0 6px; font-weight: 500; }
.sev-high { background: #f9dedc; color: #8c1d18; } .sev-medium { background: #ffe4b3; color: #5c3c00; }
.sev-low { background: #e8eaed; color: #3c4043; } .sev-info { background: #d3e3fd; color: #041e49; }
.more { color: #5f6368; font-size: 12px; margin-top: 8px; }
.matrix th.target { writing-mode: vertical-rl; transform: rotate(180deg); white-space: nowrap; max-height: 180px; }
.matrix td { text-align: center; font-family: ui-monospace, Menlo, Consolas, monospace; font-size: 11px; }
.matrix td.on { background: #d3e3fd; } .matrix tr.internet td.on { background: #f9dedc; }
.matrix th.source { white-space: nowrap; }
footer { color: #5f6368; font-size: 12px; margin-top: 24px; }
@page { size: A4 landscape; margin: 12mm; }
@media print {
  body { background: #fff; }
  main { max-width: none; padding: 0; }
  section { border: 0; padding: 0; margin-top: 18px; border-radius: 0; }
  .kpi { border-color: #c4c7c5; }
  .scroll { overflow: visible; }
  .diagram { break-inside: avoid; }
}
{{end}}</style>
</head>
<body>
<main>
<header>
<h1>{{.Title}}</h1>
<div class="scope">{{.Scope}}{{if .Sum.Account}} · {{.Sum.Account}}{{end}}{{if .Sum.Regions}} · {{.Sum.Regions}}{{end}}</div>
<div class="note">{{.ReadOnly}}{{if .Expires}} {{.Expires}}{{end}}</div>
</header>
<div class="kpis">
<div class="kpi"><div class="label">{{.L.scanDate}}</div><div class="value" style="font-size:15px">{{.Sum.ScanDate}}</div></div>
<div class="kpi"><div class="label">{{.L.resources}}</div><div class="value">{{.Sum.Resources}}</div></div>
<div class="kpi"><div class="label">{{.L.flows}}</div><div class="value">{{.Sum.Flows}}</div></div>
<div class="kpi"><div class="label">{{.L.findings}}</div><div class="value" style="font-size:15px">{{range $i, $f := .Findings}}{{if $i}}, {{end}}{{$f}}{{else}}0{{end}}</div></div>
<div class="kpi"><div class="label">{{.L.missing}}</div><div class="value">{{.Sum.Missing}}</div></div>
</div>
{{if .Diagram}}<section class="diagram"><h2>{{.L.diagram}}</h2><img src="{{.Diagram}}" alt="{{.L.diagram}}"></section>{{end}}
{{range .Tables}}
<section><h2>{{.Title}}</h2><div class="scroll"><table>
<thead><tr>{{range .Columns}}<th>{{.Label}}</th>{{end}}</tr></thead>
<tbody>{{range .Rows}}<tr>{{range .}}<td class="{{.Kind}}">{{if .Sev}}<span class="sev sev-{{.Sev}}">{{index .Lines 0}}</span>{{else}}{{range $i, $l := .Lines}}{{if $i}}<br>{{end}}{{$l}}{{end}}{{end}}</td>{{end}}</tr>{{end}}</tbody>
</table></div>{{if .More}}<div class="more">{{.More}}</div>{{end}}</section>
{{end}}
{{with .Matrix}}<section class="matrix"><h2>{{$.L.matrix}}</h2><p class="more">{{$.L.matrixHelp}}</p><div class="scroll"><table>
<thead><tr><th>{{$.L.sources}}</th>{{range .Targets}}<th class="target">{{.Name}}</th>{{end}}</tr></thead>
<tbody>{{range $i, $s := .Sources}}<tr{{if eq $s.Kind "internet"}} class="internet"{{end}}><th class="source">{{$s.Name}}</th>{{range index $.Matrix.Cells $i}}<td{{if .}} class="on"{{end}}>{{.}}</td>{{end}}</tr>{{end}}</tbody>
</table></div></section>{{end}}
<footer>{{.Generated}}</footer>
</main>
</body>
</html>
`))
