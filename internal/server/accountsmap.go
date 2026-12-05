package server

import (
	"encoding/csv"
	"net/http"
	"os"
	"strconv"

	"archanalyser/internal/analyze"
	"archanalyser/internal/store"
)

type mcpSpace struct {
	SpaceID string `json:"space_id" jsonschema:"space ID, from archanalyser_list_projects"`
}

// accountsMap builds the cross-account picture of a space from the latest finished scan of each of
// its projects. Nothing is collected: a project that was never scanned, or whose result was
// purged, is listed as not scanned.
func (s *Server) accountsMap(sp *store.Space, userID string) (*analyze.AccountsMap, error) {
	projects, err := s.Store.ListProjects([]string{sp.ID}, userID)
	if err != nil {
		return nil, err
	}
	conns, err := s.Store.ListConnections(sp.ID)
	if err != nil {
		return nil, err
	}
	accountOf := map[string]string{}
	for _, c := range conns {
		accountOf[c.ID] = connAccount(c)
	}
	in := make([]analyze.AccountScan, 0, len(projects))
	for _, p := range projects {
		item := analyze.AccountScan{ProjectID: p.ID, ProjectName: p.Name, Env: p.Env, Account: accountOf[p.ConnectionID]}
		if sc, err := s.Store.LastDoneScan(p.ID); err == nil {
			g, err := s.Runner.Load(sc.ID)
			if err != nil && !os.IsNotExist(err) {
				return nil, err
			}
			item.Scan = g
		}
		in = append(in, item)
	}
	return analyze.Accounts(in), nil
}

// handleAccountsMap shows every AWS account of a space and the links between them (format=json or csv).
func (s *Server) handleAccountsMap(w http.ResponseWriter, r *http.Request, a *Auth) {
	sp := s.space(w, a, r.PathValue("id"), false)
	if sp == nil {
		return
	}
	format := r.URL.Query().Get("format")
	if format != "" && format != "json" && format != "csv" {
		badRequest(w, "format is json or csv")
		return
	}
	m, err := s.accountsMap(sp, a.User.ID)
	if err != nil {
		serverError(w, err)
		return
	}
	if format != "csv" {
		writeJSON(w, http.StatusOK, map[string]any{"space": map[string]string{"id": sp.ID, "name": sp.Name}, "accounts": m.Accounts, "links": m.Links, "unscanned": m.Unscanned})
		return
	}
	names := map[string]string{}
	for _, acc := range m.Accounts {
		names[acc.ID] = acc.Name
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="accounts-map.csv"`)
	w.Write([]byte("\ufeff"))
	cw := csv.NewWriter(w)
	cw.Write([]string{"source_account", "source_name", "target_account", "target_name", "kind", "relations"})
	for _, l := range m.Links {
		for _, kind := range []string{analyze.RelTraffic, analyze.RelAccess, analyze.RelEvent, analyze.RelConfig} {
			if n := l.Kinds[kind]; n > 0 {
				cw.Write([]string{noFormula(l.From), noFormula(names[l.From]), noFormula(l.To), noFormula(names[l.To]), kind, strconv.Itoa(n)})
			}
		}
	}
	cw.Flush()
}
