package server

// Costs, opt-in per AWS connection: the monthly cost of the project's account by program and
// AWS service, from Cost Explorer (ce:GetCostAndUsage, 0.01 USD per request). Reading the
// report never calls AWS; a refresh calls it at most once a day per project.

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"archanalyser/internal/analyze"
	"archanalyser/internal/scanner"
	"archanalyser/internal/store"
)

func (s *Server) handleGetCosts(w http.ResponseWriter, r *http.Request, a *Auth) {
	p := s.project(w, a, r.PathValue("id"), false)
	if p == nil {
		return
	}
	c, err := s.Store.GetConnection(p.ConnectionID)
	if err != nil {
		storeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s.costView(p, c))
}

func (s *Server) costView(p *store.Project, c *store.Connection) map[string]any {
	out := map[string]any{"enabled": c.Costs, "connectionId": c.ID, "connectionName": c.Name, "report": nil}
	if data, err := s.Store.CostReport(p.ID); err == nil {
		out["report"] = json.RawMessage(data)
	}
	return out
}

func (s *Server) handleRefreshCosts(w http.ResponseWriter, r *http.Request, a *Auth) {
	p := s.project(w, a, r.PathValue("id"), true)
	if p == nil {
		return
	}
	c, err := s.Store.GetConnection(p.ConnectionID)
	if err != nil {
		storeError(w, err)
		return
	}
	if !c.Costs {
		writeError(w, http.StatusConflict, "costs_disabled", "costs are not enabled on the AWS connection of this project")
		return
	}
	s.costMu.Lock()
	defer s.costMu.Unlock()
	if data, err := s.Store.CostReport(p.ID); err == nil {
		var old scanner.CostReport
		if json.Unmarshal([]byte(data), &old) == nil && old.FetchedAt.UTC().Format(time.DateOnly) == time.Now().UTC().Format(time.DateOnly) {
			writeJSON(w, http.StatusOK, s.costView(p, c)) // already read today: no new paid request
			return
		}
	}
	if !s.limiter.allow("costs:"+p.ID, 3, 24*time.Hour) {
		writeError(w, http.StatusTooManyRequests, "rate_limited", "costs were already requested several times today for this project")
		return
	}
	rep, err := s.Runner.Costs(r.Context(), c, s.programTagKey(p), time.Now())
	if err != nil {
		var ce *scanner.CostError
		if errors.As(err, &ce) && ce.Code != "aws_error" {
			writeError(w, http.StatusBadRequest, ce.Code, ce.Error())
			return
		}
		writeError(w, http.StatusBadGateway, "aws_error", scanner.CleanError(err))
		return
	}
	raw, _ := json.Marshal(rep)
	if err := s.Store.SaveCostReport(p.ID, string(raw)); err != nil {
		serverError(w, err)
		return
	}
	s.audit(r, a, "project.costs", p.Name, "Cost Explorer: "+strconv.Itoa(rep.Requests)+" request(s)")
	writeJSON(w, http.StatusOK, s.costView(p, c))
}

// programTagKey is the tag key most used for programs in the last scan of the project,
// spelled as in AWS (Cost Explorer keys are case-sensitive); empty when there is none.
func (s *Server) programTagKey(p *store.Project) string {
	sc, err := s.Store.LastDoneScan(p.ID)
	if err != nil {
		return ""
	}
	g, err := s.Runner.Load(sc.ID)
	if err != nil {
		return ""
	}
	c, _ := s.conventions(p.SpaceID)
	cl := analyze.NewClassifier(c, p.Env)
	cl.AccountNames = []string{p.Name}
	for _, t := range cl.Review(analyze.Reclassify(g, cl).Nodes).Tags {
		if t.Role == "program" {
			return t.Key
		}
	}
	return ""
}
