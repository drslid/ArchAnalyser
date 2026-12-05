package export

import (
	"encoding/base64"
	"fmt"
	"html/template"
	"io"
	"sort"
	"strings"

	"archanalyser/internal/graph"
	"archanalyser/internal/i18n"
	"archanalyser/internal/tables"
)

// The architecture dossier of a scope, usually a program: context, diagram, flows, security and
// findings, as a self-contained HTML page or a Word document. Both come from the same content.

// dossierRows limits each table of the dossier; the workbook has everything.
const dossierRows = 300

type dossierPart struct {
	N         int
	ID, Title string
	Intro     string
	Facts     [][2]string // label, value
	Diagram   bool
	Tables    []docTable
	Empty     string
}

type dossierView struct {
	Lang, Dir, Title, Subtitle, ReadOnly, Generated string
	Parts                                           []dossierPart
	Diagram                                         template.URL // data URL of the PNG (HTML)
	png                                             []byte
}

func buildDossier(s *graph.Scan, scope map[string]bool, m Meta) dossierView {
	lang := m.Lang
	tr := func(k string) string { return i18n.T(lang, k) }
	sub := Subset(s, scope)
	sum := summarize(sub, m)
	v := dossierView{Lang: lang, Dir: "ltr", Title: tr("x.dossier"), Subtitle: m.scope(), ReadOnly: tr("x.readOnly"), Generated: sum.Generated, png: m.Diagram}
	if m.Project != "" {
		v.Subtitle = m.Project + " · " + v.Subtitle
	}
	if i18n.RTL(lang) {
		v.Dir = "rtl"
	}
	if len(m.Diagram) > 0 {
		// the PNG was decoded and checked by the caller: a data URL of it is inert
		v.Diagram = template.URL("data:image/png;base64," + base64.StdEncoding.EncodeToString(m.Diagram)) // nosemgrep: go.lang.security.audit.net.unescaped-data-in-url.unescaped-data-in-url -- base64 of a PNG the caller decoded
	}
	programs, envs := map[string]bool{}, map[string]bool{}
	for _, n := range sub.Nodes {
		if n.Program != "" {
			programs[n.Program] = true
		}
		if n.Env != "" {
			envs[n.Env] = true
		}
	}
	var findings []string
	for _, sev := range []string{"high", "medium", "low", "info"} {
		if n := sum.Findings[sev]; n > 0 {
			findings = append(findings, fmt.Sprintf("%d %s", n, i18n.T(lang, "sev."+sev)))
		}
	}
	if len(findings) == 0 {
		findings = []string{"0"}
	}
	var facts [][2]string
	for _, f := range [][2]string{
		{tr("x.d.programs"), joinKeys(programs)}, {tr("x.d.envs"), joinKeys(envs)}, {tr("x.account"), sum.Account},
		{tr("x.regions"), sum.Regions}, {tr("x.scanDate"), sum.ScanDate}, {tr("x.resources"), fmt.Sprint(sum.Resources)},
		{tr("x.flows"), fmt.Sprint(sum.Flows)}, {tr("x.findings"), strings.Join(findings, ", ")},
	} {
		if f[1] != "" {
			facts = append(facts, f)
		}
	}
	table := func(name string) []docTable {
		if t := narrow(tables.Build(s, name, lang, scope)); len(t.Rows) > 0 {
			return []docTable{docTableOf(t, lang, dossierRows)}
		}
		return nil
	}
	v.Parts = []dossierPart{
		{ID: "context", Title: tr("x.d.context"), Intro: tr("x.d.contextIntro"), Facts: facts, Tables: append(composition(sub, lang), table("services")...)},
		{ID: "diagram", Title: tr("x.diagram"), Diagram: len(m.Diagram) > 0},
		{ID: "flows", Title: tr("x.flows"), Intro: tr("x.d.flowsIntro"), Tables: table("flows")},
		{ID: "security", Title: tr("x.d.security"), Intro: tr("x.d.securityIntro"), Tables: append(table("flow-matrix"), table("iam-roles")...)},
		{ID: "findings", Title: tr("x.findings"), Intro: tr("x.d.findingsIntro"), Tables: table("findings")},
	}
	for i := range v.Parts {
		p := &v.Parts[i]
		p.N = i + 1
		switch {
		case p.ID == "diagram" && !p.Diagram:
			p.Empty = tr("x.d.noDiagram")
		case p.ID != "diagram" && len(p.Tables) == 0 && len(p.Facts) == 0:
			p.Empty = tr("x.d.none")
		}
	}
	return v
}

// composition counts the resources of a scan by type, most numerous first.
func composition(s *graph.Scan, lang string) []docTable {
	counts := map[string]int{}
	for _, n := range s.Nodes {
		if n.Type != "net:internet" {
			counts[TypeName(n.Type)]++
		}
	}
	if len(counts) == 0 {
		return nil
	}
	names := make([]string, 0, len(counts))
	for k := range counts {
		names = append(names, k)
	}
	sort.Slice(names, func(i, j int) bool {
		return counts[names[i]] > counts[names[j]] || counts[names[i]] == counts[names[j]] && names[i] < names[j]
	})
	dt := docTable{Title: i18n.T(lang, "x.d.composition"), Columns: []tables.Column{
		{Key: "type", Label: i18n.T(lang, "x.d.type")}, {Key: "count", Label: i18n.T(lang, "x.d.count"), Kind: "number"},
	}}
	for _, name := range names {
		dt.Rows = append(dt.Rows, []docCell{{Lines: []string{name}}, {Kind: "number", Lines: []string{fmt.Sprint(counts[name])}}})
	}
	return []docTable{dt}
}

func joinKeys(set map[string]bool) string {
	keys := make([]string, 0, len(set))
	for k := range set {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return strings.Join(keys, ", ")
}

// DossierHTML writes the architecture dossier as a self-contained HTML page (no script, no
// external resource), printable on A4 landscape.
func DossierHTML(w io.Writer, s *graph.Scan, scope map[string]bool, m Meta) error {
	return dossierTmpl.Execute(w, buildDossier(s, scope, m))
}

var dossierTmpl = template.Must(template.Must(docTmpl.Clone()).New("dossier").Parse(`<!doctype html>
<html lang="{{.Lang}}" dir="{{.Dir}}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="robots" content="noindex, nofollow">
<title>{{.Title}} · {{.Subtitle}}</title>
<style>{{template "style" .}}
.intro { color: #444746; margin: 0 0 12px; }
.facts { display: grid; grid-template-columns: max-content minmax(0, 1fr); gap: 4px 20px; margin: 0 0 8px; }
.facts dt { color: #444746; } .facts dd { margin: 0; overflow-wrap: anywhere; }
h3 { font-size: 15px; font-weight: 500; margin: 20px 0 8px; }
</style>
</head>
<body>
<main>
<header>
<h1>{{.Title}}</h1>
<div class="scope">{{.Subtitle}}</div>
<div class="note">{{.ReadOnly}}</div>
</header>
{{range .Parts}}
<section id="{{.ID}}"{{if .Diagram}} class="diagram"{{end}}>
<h2>{{.N}}. {{.Title}}</h2>
{{if .Intro}}<p class="intro">{{.Intro}}</p>{{end}}
{{if .Facts}}<dl class="facts">{{range .Facts}}<dt>{{index . 0}}</dt><dd>{{index . 1}}</dd>{{end}}</dl>{{end}}
{{if .Diagram}}<img src="{{$.Diagram}}" alt="{{.Title}}">{{end}}
{{range .Tables}}<h3>{{.Title}}</h3><div class="scroll"><table>
<thead><tr>{{range .Columns}}<th>{{.Label}}</th>{{end}}</tr></thead>
<tbody>{{range .Rows}}<tr>{{range .}}<td class="{{.Kind}}">{{if .Sev}}<span class="sev sev-{{.Sev}}">{{index .Lines 0}}</span>{{else}}{{range $i, $l := .Lines}}{{if $i}}<br>{{end}}{{$l}}{{end}}{{end}}</td>{{end}}</tr>{{end}}</tbody>
</table></div>{{if .More}}<div class="more">{{.More}}</div>{{end}}{{end}}
{{if .Empty}}<p class="more">{{.Empty}}</p>{{end}}
</section>
{{end}}
<footer>{{.Generated}}</footer>
</main>
</body>
</html>
`))
