// Package export turns a scan (or the part selected by a scope) into documents: an Excel workbook,
// Markdown with a Mermaid diagram, and a self-contained HTML document for printing, sharing and e-mail.
package export

import (
	"regexp"
	"sort"
	"strings"
	"time"

	"archanalyser/internal/graph"
	"archanalyser/internal/i18n"
	"archanalyser/internal/tables"
	"archanalyser/internal/view"
)

// Meta describes a document.
type Meta struct {
	Project   string
	Scope     string // label of the scope, empty for the whole account
	Lang      string
	Version   string
	Generated time.Time
	Diagram   []byte // PNG drawn by the explorer, optional (HTML document)
	Expires   string // expiry of a share link, optional (HTML document)
}

func (m Meta) scope() string {
	if m.Scope == "" {
		return i18n.T(m.Lang, "x.scopeAll")
	}
	return m.Scope
}

// Subset returns the part of a scan made of the resources in scope (the whole scan when scope is nil).
// Calls are kept: missing permissions concern the whole scan.
func Subset(s *graph.Scan, scope map[string]bool) *graph.Scan {
	if scope == nil {
		return s
	}
	out := *s
	out.Nodes, out.Edges, out.Flows, out.Findings = nil, nil, nil, nil
	progs := map[string]bool{}
	for _, n := range s.Nodes {
		if scope[n.ID] {
			out.Nodes = append(out.Nodes, n)
			if n.Program != "" {
				progs[n.Program] = true
			}
		}
	}
	for _, e := range s.Edges {
		if scope[e.From] && scope[e.To] {
			out.Edges = append(out.Edges, e)
		}
	}
	for _, f := range s.Flows {
		in := scope[f.Entry]
		for _, h := range f.Hops {
			in = in || scope[h.Node]
		}
		if in {
			out.Flows = append(out.Flows, f)
		}
	}
	for _, f := range s.Findings {
		if scope[f.Resource] {
			out.Findings = append(out.Findings, f)
		}
	}
	out.Programs = nil
	for _, p := range s.Programs {
		if progs[p] {
			out.Programs = append(out.Programs, p)
		}
	}
	return &out
}

// ScopeLabel is a short label of a scope, for titles and file names.
func ScopeLabel(s *graph.Scan, sc view.Scope) string {
	switch sc.Kind {
	case "program":
		if sc.Env != "" {
			return sc.Program + " · " + sc.Env
		}
		return sc.Program
	case "vpc":
		var names []string
		for _, id := range sc.VPCs() {
			name := id
			for _, n := range s.Nodes {
				if n.ID == id && n.Name != "" {
					name = n.Name
				}
			}
			names = append(names, name)
		}
		return "VPC " + strings.Join(names, ", ")
	case "entry":
		for _, n := range s.Nodes {
			if n.ID == sc.Entry && n.Name != "" {
				return n.Name
			}
		}
		return strings.TrimPrefix(sc.Entry, "host:")
	case "keyword":
		return "« " + strings.Join(sc.Words(), " ") + " »"
	case "tag":
		if sc.TagValue != "" {
			return sc.TagKey + "=" + sc.TagValue
		}
		return sc.TagKey
	}
	return ""
}

var reFile = regexp.MustCompile(`[^a-z0-9]+`)

// FileName builds a safe file name: project, scope and scan date.
func FileName(project, scope string, date time.Time, ext string) string {
	parts := []string{}
	for _, p := range []string{project, scope} {
		if p = strings.Trim(reFile.ReplaceAllString(strings.ToLower(p), "-"), "-"); p != "" {
			parts = append(parts, p)
		}
	}
	if len(parts) == 0 {
		parts = append(parts, "architecture")
	}
	name := strings.Join(parts, "-")
	if len(name) > 80 {
		name = name[:80]
	}
	if !date.IsZero() {
		name += "-" + date.UTC().Format("2006-01-02")
	}
	return name + "." + ext
}

// Document tables, in reading order; the resource list is only complete in the workbook.
var docTables = []string{"services", "lb-rules", "target-groups", "sg-rules", "iam-roles", "flows", "findings", "permissions"}

// docColumns keeps the essential columns of the wide tables in documents (the workbook has them all).
var docColumns = map[string][]string{
	"services": {"name", "type", "env", "runtime", "tasks", "taskRole", "access", "securityGroups", "entryPoints"},
}

// narrow prepares a table for a document: essential columns, product names instead of type codes.
func narrow(t *tables.Table) *tables.Table {
	if keep, ok := docColumns[t.Name]; ok {
		var cols []tables.Column
		for _, k := range keep {
			for _, c := range t.Columns {
				if c.Key == k {
					cols = append(cols, c)
				}
			}
		}
		t.Columns = cols
	}
	for _, c := range t.Columns {
		if c.Key == "type" {
			for _, r := range t.Rows {
				r["type"] = TypeName(r["type"])
			}
		}
	}
	return t
}

// summary counts what the document covers.
type summary struct {
	Account, Regions, ScanDate, Generated string
	Resources, Flows, Missing             int
	Findings                              map[string]int
}

func summarize(s *graph.Scan, m Meta) summary {
	sum := summary{Findings: map[string]int{}, Resources: len(s.Nodes), Flows: len(s.Flows)}
	var accounts, regions []string
	seen := map[string]bool{}
	for _, a := range s.Accounts {
		label := a.ID
		if a.Alias != "" {
			label += " (" + a.Alias + ")"
		}
		accounts = append(accounts, label)
		for _, r := range a.Regions {
			if !seen[r] {
				seen[r] = true
				regions = append(regions, r)
			}
		}
	}
	sort.Strings(regions)
	sum.Account, sum.Regions = strings.Join(accounts, ", "), strings.Join(regions, ", ")
	if !s.StartedAt.IsZero() {
		sum.ScanDate = s.StartedAt.UTC().Format("2006-01-02 15:04 UTC")
	}
	gen := m.Generated
	if gen.IsZero() {
		gen = time.Now()
	}
	sum.Generated = i18n.T(m.Lang, "x.generated", "date", gen.UTC().Format("2006-01-02 15:04 UTC"))
	for _, f := range s.Findings {
		sum.Findings[f.Severity]++
	}
	sum.Missing = len(tables.Build(s, "permissions", m.Lang, nil).Rows)
	return sum
}
