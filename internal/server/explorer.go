package server

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"

	"archanalyser/internal/analyze"
	"archanalyser/internal/diff"
	"archanalyser/internal/i18n"
	"archanalyser/internal/store"
	"archanalyser/internal/tables"
	"archanalyser/internal/view"
)

func scopeFromQuery(r *http.Request) view.Scope {
	q := r.URL.Query()
	return view.Scope{Kind: q.Get("kind"), Program: q.Get("program"), Env: q.Get("env"), Entry: q.Get("entry"), VPC: q.Get("vpc"),
		TagKey: q.Get("tagKey"), TagValue: q.Get("tagValue"), Keywords: q.Get("keywords")}
}

func (s *Server) handleOutline(w http.ResponseWriter, r *http.Request, a *Auth) {
	sc, _ := s.scan(w, a, r.PathValue("id"), false)
	if sc == nil {
		return
	}
	g, cl := s.loadScanWith(w, sc)
	if g == nil {
		return
	}
	o := view.BuildOutline(g)
	o.EnvOrder = cl.Order()
	writeJSON(w, http.StatusOK, o)
}

func (s *Server) handleView(w http.ResponseWriter, r *http.Request, a *Auth) {
	sc, _ := s.scan(w, a, r.PathValue("id"), false)
	if sc == nil {
		return
	}
	g := s.loadScan(w, sc)
	if g == nil {
		return
	}
	q := r.URL.Query()
	level, _ := strconv.Atoi(q.Get("level"))
	depth, _ := strconv.Atoi(q.Get("depth"))
	writeJSON(w, http.StatusOK, view.Build(g, view.Options{Level: level, Scope: scopeFromQuery(r), Focus: q.Get("focus"), Depth: depth}))
}

func (s *Server) handleNode(w http.ResponseWriter, r *http.Request, a *Auth) {
	sc, _ := s.scan(w, a, r.PathValue("id"), false)
	if sc == nil {
		return
	}
	g := s.loadScan(w, sc)
	if g == nil {
		return
	}
	d := view.NodeDetail(g, r.URL.Query().Get("node"))
	if d == nil {
		notFound(w)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

func (s *Server) handleTable(w http.ResponseWriter, r *http.Request, a *Auth) {
	sc, p := s.scan(w, a, r.PathValue("id"), false)
	if sc == nil {
		return
	}
	g := s.loadScan(w, sc)
	if g == nil {
		return
	}
	lang := i18n.Pick(r.URL.Query().Get("lang"), a.User.Lang)
	var scope map[string]bool
	if sp := scopeFromQuery(r); sp.Kind != "" && sp.Kind != "all" {
		scope, _ = view.Scoped(g, sp)
	}
	t := tables.Build(g, r.PathValue("name"), lang, scope)
	if t == nil {
		notFound(w)
		return
	}
	if r.URL.Query().Get("format") == "csv" {
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s-%s-%s.csv"`, safeFile(p.Name), t.Name, sc.CreatedAt[:10]))
		s.audit(r, a, "export.table", p.Name, sc.ID+" "+t.Name)
		writeTableCSV(w, t)
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func writeTableCSV(w io.Writer, t *tables.Table) {
	w.Write([]byte("\ufeff")) // UTF-8 mark for spreadsheets
	cw := csv.NewWriter(w)
	rec := make([]string, len(t.Columns))
	for i, c := range t.Columns {
		rec[i] = c.Label
	}
	cw.Write(rec)
	for _, row := range t.Rows {
		for i, c := range t.Columns {
			rec[i] = noFormula(row[c.Key])
		}
		cw.Write(rec)
	}
	cw.Flush()
}

// handlePath explains whether a resource may open a connection to another on a port.
func (s *Server) handlePath(w http.ResponseWriter, r *http.Request, a *Auth) {
	sc, _ := s.scan(w, a, r.PathValue("id"), false)
	if sc == nil {
		return
	}
	g := s.loadScan(w, sc)
	if g == nil {
		return
	}
	q := r.URL.Query()
	port, err := strconv.Atoi(q.Get("port"))
	proto := q.Get("protocol")
	if proto == "" {
		proto = "tcp"
	}
	if err != nil || port < 1 || port > 65535 || proto != "tcp" && proto != "udp" {
		badRequest(w, "port is 1-65535 and protocol tcp or udp")
		return
	}
	known := map[string]bool{}
	for _, n := range g.Nodes {
		known[n.ID] = true
	}
	if !known[q.Get("from")] || !known[q.Get("to")] {
		notFound(w)
		return
	}
	writeJSON(w, http.StatusOK, analyze.NetworkPath(g, q.Get("from"), q.Get("to"), proto, port))
}

func (s *Server) handleMatrix(w http.ResponseWriter, r *http.Request, a *Auth) {
	sc, _ := s.scan(w, a, r.PathValue("id"), false)
	if sc == nil {
		return
	}
	g := s.loadScan(w, sc)
	if g == nil {
		return
	}
	var scope map[string]bool
	if sp := scopeFromQuery(r); sp.Kind != "" && sp.Kind != "all" {
		scope, _ = view.Scoped(g, sp)
	}
	writeJSON(w, http.StatusOK, tables.SGMatrix(g, scope))
}

func (s *Server) handleDiff(w http.ResponseWriter, r *http.Request, a *Auth) {
	sc, _ := s.scan(w, a, r.PathValue("id"), false)
	if sc == nil {
		return
	}
	if r.URL.Query().Get("with") == "" {
		badRequest(w, "give the scan to compare with")
		return
	}
	other, _ := s.scan(w, a, r.URL.Query().Get("with"), false)
	if other == nil {
		return
	}
	if other.ProjectID != sc.ProjectID {
		badRequest(w, "compare two scans of the same project")
		return
	}
	gb := s.loadScan(w, sc)
	if gb == nil {
		return
	}
	ga := s.loadScan(w, other)
	if ga == nil {
		return
	}
	var scope map[string]bool
	if sp := scopeFromQuery(r); sp.Kind != "" && sp.Kind != "all" {
		sa, _ := view.Scoped(ga, sp)
		sb, _ := view.Scoped(gb, sp)
		scope = map[string]bool{}
		for id := range sa {
			scope[id] = true
		}
		for id := range sb {
			scope[id] = true
		}
	}
	writeJSON(w, http.StatusOK, diff.Scans(ga, gb, scope))
}

func (s *Server) handleEnvDiff(w http.ResponseWriter, r *http.Request, a *Auth) {
	sc, _ := s.scan(w, a, r.PathValue("id"), false)
	if sc == nil {
		return
	}
	q := r.URL.Query()
	if q.Get("program") == "" || q.Get("a") == "" || q.Get("b") == "" || q.Get("a") == q.Get("b") {
		badRequest(w, "give a program and two different environments")
		return
	}
	g, cl := s.loadScanWith(w, sc)
	if g == nil {
		return
	}
	writeJSON(w, http.StatusOK, diff.Envs(g, q.Get("program"), q.Get("a"), q.Get("b"), cl.EnvWord))
}

func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request, a *Auth) {
	sc, _ := s.scan(w, a, r.PathValue("id"), false)
	if sc == nil {
		return
	}
	q := r.URL.Query().Get("q")
	if len(q) > 200 {
		badRequest(w, "query too long")
		return
	}
	g := s.loadScan(w, sc)
	if g == nil {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"hits": view.Search(g, q, 20)})
}

var reViewKey = regexp.MustCompile(`^[\w.:=|,@/+-]{1,300}$`)

func (s *Server) handleGetLayout(w http.ResponseWriter, r *http.Request, a *Auth) {
	p := s.project(w, a, r.PathValue("id"), false)
	if p == nil {
		return
	}
	key := r.URL.Query().Get("key")
	if !reViewKey.MatchString(key) {
		badRequest(w, "invalid view key")
		return
	}
	data, err := s.Store.GetLayout(p.ID, key)
	if err != nil {
		if err == store.ErrNotFound {
			writeJSON(w, http.StatusOK, map[string]any{})
			return
		}
		serverError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Write(data)
}

func (s *Server) handlePutLayout(w http.ResponseWriter, r *http.Request, a *Auth) {
	p := s.project(w, a, r.PathValue("id"), true)
	if p == nil {
		return
	}
	key := r.URL.Query().Get("key")
	if !reViewKey.MatchString(key) {
		badRequest(w, "invalid view key")
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 2<<20))
	if err != nil || !json.Valid(body) {
		badRequest(w, "invalid layout")
		return
	}
	if err := s.Store.SaveLayout(p.ID, key, body, a.User.ID); err != nil {
		serverError(w, err)
		return
	}
	s.audit(r, a, "project.layout.saved", p.Name, key)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
