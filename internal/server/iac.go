package server

import (
	"encoding/csv"
	"net/http"

	"archanalyser/internal/analyze"
)

// handleIaC reports which resources of a scope carry evidence of an infrastructure-as-code tool in
// their tags. A resource without marker is not proven to be made by hand, and a resource whose
// tags were not read is "unknown".
func (s *Server) handleIaC(w http.ResponseWriter, r *http.Request, a *Auth) {
	sc, _ := s.scan(w, a, r.PathValue("id"), false)
	if sc == nil {
		return
	}
	format := r.URL.Query().Get("format")
	if format != "" && format != "json" && format != "csv" {
		badRequest(w, "format is json or csv")
		return
	}
	g, _ := s.loadScanWith(w, sc)
	if g == nil {
		return
	}
	res := analyze.IaC(g, recommendScope(g, scopeFromQuery(r)))
	if format != "csv" {
		writeJSON(w, http.StatusOK, map[string]any{"scannedAt": g.FinishedAt, "iac": res})
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="iac.csv"`)
	w.Write([]byte("\ufeff"))
	cw := csv.NewWriter(w)
	cw.Write([]string{"source", "type", "name", "resource", "region", "program", "environment", "stack", "marker"})
	for _, x := range res.Resources {
		cw.Write([]string{x.Source, x.Type, noFormula(x.Name), noFormula(x.ID), x.Region, noFormula(x.Program), noFormula(x.Env), noFormula(x.Stack), noFormula(x.Marker)})
	}
	cw.Flush()
}
