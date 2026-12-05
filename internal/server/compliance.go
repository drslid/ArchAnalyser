package server

import (
	"encoding/csv"
	"net/http"
	"strconv"

	"archanalyser/internal/analyze"
)

// handleCompliance checks a scope against CIS AWS Foundations, ISO 27001 and DORA, from what the
// scan saw: a control the scan cannot see is not listed, so a framework is never reported as fully met.
func (s *Server) handleCompliance(w http.ResponseWriter, r *http.Request, a *Auth) {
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
	res := analyze.Compliance(g, recommendScope(g, scopeFromQuery(r)))
	if format != "csv" {
		writeJSON(w, http.StatusOK, map[string]any{"scannedAt": g.FinishedAt, "frameworks": res})
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="compliance.csv"`)
	w.Write([]byte("\ufeff"))
	cw := csv.NewWriter(w)
	cw.Write([]string{"framework", "version", "control", "title", "status", "resources", "check", "severity", "resource", "detail"})
	for _, fw := range res {
		for _, c := range fw.Controls {
			base := []string{fw.Name, fw.Version, c.ID, c.Title, c.Status, strconv.Itoa(c.Resources)}
			if len(c.Findings) == 0 {
				cw.Write(append(base, "", "", "", ""))
			}
			for _, f := range c.Findings {
				cw.Write(append(append([]string{}, base...), f.Check, f.Severity, noFormula(f.Resource), noFormula(f.Detail)))
			}
		}
	}
	cw.Flush()
}
