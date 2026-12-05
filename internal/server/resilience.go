package server

import (
	"encoding/csv"
	"net/http"
	"strconv"
	"strings"

	"archanalyser/internal/analyze"
)

// handleResilience reports the redundancy of the components of a scope and the recovery indicators
// the scan holds (backup retention, Multi-AZ, replicas). It never states an RTO or an RPO.
func (s *Server) handleResilience(w http.ResponseWriter, r *http.Request, a *Auth) {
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
	res := analyze.Resilience(g, recommendScope(g, scopeFromQuery(r)))
	if format != "csv" {
		writeJSON(w, http.StatusOK, map[string]any{"scannedAt": g.FinishedAt, "resilience": res})
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="resilience.csv"`)
	w.Write([]byte("\ufeff"))
	cw := csv.NewWriter(w)
	cw.Write([]string{"verdict", "type", "name", "resource", "region", "program", "environment", "zones", "zones_basis", "reason", "backup_days", "multi_az", "members"})
	for _, c := range res.Components {
		days, multi, members := "", "", ""
		if c.BackupDays != nil {
			days = strconv.Itoa(*c.BackupDays)
		}
		if c.MultiAZ != nil {
			multi = strconv.FormatBool(*c.MultiAZ)
		}
		if c.Members != nil {
			members = strconv.Itoa(*c.Members)
		}
		cw.Write([]string{c.Verdict, c.Type, noFormula(c.Name), noFormula(c.ID), c.Region, noFormula(c.Program), noFormula(c.Env),
			strings.Join(c.AZs, " "), c.AZBasis, c.Reason, days, multi, members})
	}
	cw.Flush()
}
