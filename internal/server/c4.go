package server

import (
	"net/http"
	"strconv"
	"strings"

	"archanalyser/internal/analyze"
	"archanalyser/internal/graph"
	"archanalyser/internal/view"
)

// handleC4 draws the C4 views the scan allows: level 1, the system context of a scope, and level 2,
// its containers. Level 3 (components) is not derived: AWS metadata does not describe the code
// inside a container. format=mermaid returns the view as Mermaid C4 text.
func (s *Server) handleC4(w http.ResponseWriter, r *http.Request, a *Auth) {
	sc, p := s.scan(w, a, r.PathValue("id"), false)
	if sc == nil {
		return
	}
	level := 1
	if v := r.URL.Query().Get("level"); v != "" {
		l, err := strconv.Atoi(v)
		if err != nil || (l != 1 && l != 2) {
			badRequest(w, "level is 1 (system context) or 2 (containers); components cannot be derived from AWS metadata")
			return
		}
		level = l
	}
	format := r.URL.Query().Get("format")
	if format != "" && format != "json" && format != "mermaid" {
		badRequest(w, "format is json or mermaid")
		return
	}
	g, _ := s.loadScanWith(w, sc)
	if g == nil {
		return
	}
	sp := scopeFromQuery(r)
	system := c4System(g, sp, p.Name)
	if system == "" {
		system = p.Name
	}
	m := analyze.C4(g, recommendScope(g, sp), level, system)
	if format == "mermaid" {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Write([]byte(analyze.C4Mermaid(m)))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"scannedAt": g.FinishedAt, "c4": m})
}

// c4System names the system of a scope: the program (and environment), or what selects it.
func c4System(g *graph.Scan, sp view.Scope, project string) string {
	switch sp.Kind {
	case "program":
		if sp.Env != "" {
			return sp.Program + " (" + sp.Env + ")"
		}
		return sp.Program
	case "entry":
		for _, n := range g.Nodes {
			if n.ID == sp.Entry && n.Name != "" {
				return n.Name
			}
		}
		return sp.Entry
	case "vpc":
		return strings.Join(sp.VPCs(), ", ")
	case "tag":
		if sp.TagValue != "" {
			return sp.TagKey + "=" + sp.TagValue
		}
		return sp.TagKey
	case "keyword":
		return sp.Keywords
	}
	return project
}

type mcpC4 struct {
	ScanID  string `json:"scan_id" jsonschema:"scan ID"`
	Program string `json:"program,omitempty" jsonschema:"the system: limit to one program (see archanalyser_get_outline)"`
	Env     string `json:"env,omitempty" jsonschema:"with program: limit to one environment"`
	Level   int    `json:"level,omitempty" jsonschema:"1 system context (default) or 2 containers"`
	Format  string `json:"format,omitempty" jsonschema:"json (default) or mermaid (C4 diagram text)"`
}

type mcpDecisions struct {
	ProjectID  string `json:"project_id" jsonschema:"project ID, from archanalyser_list_projects"`
	ResourceID string `json:"resource_id,omitempty" jsonschema:"keep the decisions linked to this resource ID (ARN)"`
}
