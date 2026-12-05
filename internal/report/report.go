// Package report renders scan results.
package report

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"sort"
	"strings"

	"archanalyser/internal/catalog"
	"archanalyser/internal/graph"
)

//go:embed report.html.tmpl
var reportTmpl string

// Missing is one refused permission, explained.
type Missing struct {
	Action    string
	Regions   string
	Feature   string
	Text      string
	CoveredBy string
	Error     string
}

type flowView struct {
	Program, Env string
	Hops         []string
	Deps         []string
}

type view struct {
	Lang     string
	L        map[string]string
	Scan     *graph.Scan
	Duration string
	Types    [][2]string
	Programs [][3]string
	Flows    []flowView
	Findings []graph.Finding
	Names    map[string]string
	Missing  []Missing
	Policy   string
	Calls    int
	Denied   int
	SevCount map[string]int
}

var labels = map[string]map[string]string{
	"en": {
		"title": "Architecture scan", "account": "Account", "regions": "Regions", "duration": "Duration", "resources": "Resources",
		"links": "Links", "flows": "Flows", "findings": "Findings", "permissions": "Missing permissions", "programs": "Programs and environments",
		"program": "Program", "env": "Environment", "count": "Resources", "path": "Path", "reaches": "Reaches", "severity": "Severity",
		"check": "Check", "resource": "Resource", "detail": "Detail", "action": "IAM action", "what": "What it shows", "covered": "Included in",
		"policy": "Policy granting only the missing actions", "errors": "Other errors", "types": "Resources by type", "none": "None",
		"allgood": "Every call was allowed: the report is complete.", "denied": "refused call(s)", "calls": "API actions used",
	},
	"fr": {
		"title": "Analyse d'architecture", "account": "Compte", "regions": "Régions", "duration": "Durée", "resources": "Ressources",
		"links": "Liens", "flows": "Flux", "findings": "Contrôles", "permissions": "Droits manquants", "programs": "Programmes et environnements",
		"program": "Programme", "env": "Environnement", "count": "Ressources", "path": "Chemin", "reaches": "Atteint", "severity": "Gravité",
		"check": "Contrôle", "resource": "Ressource", "detail": "Détail", "action": "Action IAM", "what": "Ce qu'elle permet de voir", "covered": "Inclus dans",
		"policy": "Politique qui accorde seulement les actions manquantes", "errors": "Autres erreurs", "types": "Ressources par type", "none": "Aucun",
		"allgood": "Tous les appels ont été autorisés : le rapport est complet.", "denied": "appel(s) refusé(s)", "calls": "Actions d'API utilisées",
	},
}

// MissingPermissions explains every refused action.
func MissingPermissions(calls []graph.Call, lang string) []Missing {
	byAction := map[string]*Missing{}
	regions := map[string][]string{}
	for _, c := range calls {
		if c.Denied == 0 {
			continue
		}
		m := byAction[c.Action]
		if m == nil {
			feature, text := catalog.Describe(c.Action, lang)
			m = &Missing{Action: c.Action, Feature: feature, Text: text, CoveredBy: strings.Join(catalog.CoveredBy(c.Action), ", "), Error: c.LastError}
			byAction[c.Action] = m
		}
		if c.Region != "" {
			regions[c.Action] = append(regions[c.Action], c.Region)
		}
	}
	var out []Missing
	for a, m := range byAction {
		sort.Strings(regions[a])
		m.Regions = strings.Join(regions[a], ", ")
		out = append(out, *m)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Action < out[j].Action })
	return out
}

func label(n *graph.Node) string {
	if n == nil {
		return "?"
	}
	short := n.Type
	if i := strings.Index(short, ":"); i >= 0 {
		short = short[i+1:]
	}
	return fmt.Sprintf("%s (%s)", n.Name, short)
}

// HTML writes a self-contained summary report.
func HTML(w io.Writer, s *graph.Scan, lang string) error {
	if labels[lang] == nil {
		lang = "en"
	}
	byID := map[string]*graph.Node{}
	types := map[string]int{}
	progs := map[[2]string]int{}
	known := map[string]bool{}
	for _, p := range s.Programs {
		known[p] = true
	}
	for _, n := range s.Nodes {
		byID[n.ID] = n
		types[n.Type]++
		if known[n.Program] {
			progs[[2]string{n.Program, n.Env}]++
		}
	}
	v := view{Lang: lang, L: labels[lang], Scan: s, Duration: s.FinishedAt.Sub(s.StartedAt).Round(1e9).String(), Names: map[string]string{}, SevCount: map[string]int{}}
	for t, c := range types {
		v.Types = append(v.Types, [2]string{t, fmt.Sprint(c)})
	}
	sort.Slice(v.Types, func(i, j int) bool { return v.Types[i][0] < v.Types[j][0] })
	for k, c := range progs {
		v.Programs = append(v.Programs, [3]string{k[0], k[1], fmt.Sprint(c)})
	}
	sort.Slice(v.Programs, func(i, j int) bool {
		if v.Programs[i][0] != v.Programs[j][0] {
			return v.Programs[i][0] < v.Programs[j][0]
		}
		return v.Programs[i][1] < v.Programs[j][1]
	})
	for _, f := range s.Flows {
		fv := flowView{Program: f.Program, Env: f.Env}
		for i, h := range f.Hops {
			txt := label(byID[h.Node])
			if i > 0 && h.Label != "" {
				txt = "[" + h.Label + "] " + txt
			}
			fv.Hops = append(fv.Hops, txt)
		}
		for _, d := range f.Deps {
			fv.Deps = append(fv.Deps, label(byID[d.Node])+" — "+d.Label)
		}
		v.Flows = append(v.Flows, fv)
	}
	v.Findings = s.Findings
	for _, f := range s.Findings {
		v.SevCount[f.Severity]++
		v.Names[f.Resource] = label(byID[f.Resource])
	}
	for _, c := range s.Calls {
		v.Calls++
		v.Denied += c.Denied
	}
	v.Missing = MissingPermissions(s.Calls, lang)
	if len(v.Missing) > 0 {
		var acts []string
		for _, m := range v.Missing {
			acts = append(acts, m.Action)
		}
		v.Policy = catalog.PolicyJSON(acts)
	}
	t, err := template.New("report").Funcs(template.FuncMap{"join": strings.Join}).Parse(reportTmpl)
	if err != nil {
		return err
	}
	return t.Execute(w, v)
}

// JSON writes the full scan document.
func JSON(w io.Writer, s *graph.Scan) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	return enc.Encode(s)
}
