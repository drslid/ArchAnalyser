package server

import (
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"archanalyser/internal/analyze"
	"archanalyser/internal/engine"
	"archanalyser/internal/graph"
	"archanalyser/internal/i18n"
	"archanalyser/internal/report"
	"archanalyser/internal/store"
)

func (s *Server) handleStartScan(w http.ResponseWriter, r *http.Request, a *Auth) {
	p := s.project(w, a, r.PathValue("id"), true)
	if p == nil {
		return
	}
	if !s.limiter.allow("scan:"+a.User.ID, 30, time.Hour) {
		writeError(w, http.StatusTooManyRequests, "rate_limited", "too many scans started, wait a little")
		return
	}
	sc, err := s.startScan(p, a.User.ID, "")
	if err != nil {
		switch err.code {
		case "scan_active":
			writeJSON(w, http.StatusConflict, map[string]any{"error": err.msg, "code": err.code, "scan": err.active})
		case "queue_full":
			writeError(w, http.StatusServiceUnavailable, err.code, err.msg)
		case "server":
			serverError(w, errors.New(err.msg))
		default:
			writeError(w, http.StatusBadRequest, err.code, err.msg)
		}
		return
	}
	detail := "connection " + sc.ConnectionID
	if c, err := s.Store.GetConnection(sc.ConnectionID); err == nil {
		detail = "connection " + c.Name
	}
	s.audit(r, a, "scan.started", p.Name, detail)
	writeJSON(w, http.StatusAccepted, sc)
}

// startError explains why a scan could not start.
type startError struct {
	code, msg string
	active    *store.Scan
}

// startScan queues a scan of a project with its connection.
func (s *Server) startScan(p *store.Project, userID, origin string) (*store.Scan, *startError) {
	c, err := s.Store.GetConnection(p.ConnectionID)
	if err != nil {
		return nil, &startError{code: "no_connection", msg: "choose an AWS connection for this project first"}
	}
	if c.Method == store.MethodRole && c.RoleARN == "" {
		return nil, &startError{code: "connection_incomplete", msg: "the connection has no role ARN yet"}
	}
	if active, err := s.Store.ActiveScan(p.ID); err == nil {
		return nil, &startError{code: "scan_active", msg: "a scan is already in progress", active: active}
	}
	sc := &store.Scan{ProjectID: p.ID, ConnectionID: c.ID, StartedBy: userID, Origin: origin}
	if err := s.Store.CreateScan(sc); err != nil {
		return nil, &startError{code: "server", msg: err.Error()}
	}
	if err := s.Runner.Enqueue(sc.ID); err != nil {
		s.Store.ScanFinished(sc.ID, store.ScanFailed, err.Error(), nil)
		return nil, &startError{code: "queue_full", msg: err.Error()}
	}
	return sc, nil
}

// scan loads a scan and checks access to its project.
func (s *Server) scan(w http.ResponseWriter, a *Auth, id string, write bool) (*store.Scan, *store.Project) {
	sc, err := s.Store.GetScan(id)
	if err != nil {
		storeError(w, err)
		return nil, nil
	}
	p := s.project(w, a, sc.ProjectID, write)
	if p == nil {
		return nil, nil
	}
	return sc, p
}

func (s *Server) handleGetScan(w http.ResponseWriter, r *http.Request, a *Auth) {
	sc, p := s.scan(w, a, r.PathValue("id"), false)
	if sc == nil {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"scan": sc, "project": p})
}

func (s *Server) handleDeleteScan(w http.ResponseWriter, r *http.Request, a *Auth) {
	sc, p := s.scan(w, a, r.PathValue("id"), true)
	if sc == nil {
		return
	}
	if sc.Status == store.ScanQueued || sc.Status == store.ScanRunning {
		s.Runner.Cancel(sc.ID)
		if sc.Status == store.ScanQueued {
			s.Store.ScanFinished(sc.ID, store.ScanFailed, "cancelled", nil)
		}
		s.audit(r, a, "scan.cancelled", p.Name, sc.ID)
		writeJSON(w, http.StatusOK, map[string]bool{"cancelled": true})
		return
	}
	s.Runner.Delete(sc.ID)
	if err := s.Store.DeleteScan(sc.ID); err != nil {
		serverError(w, err)
		return
	}
	s.audit(r, a, "scan.deleted", p.Name, sc.ID)
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

// loadScan returns the result of a finished scan, classified with the conventions of its project.
func (s *Server) loadScan(w http.ResponseWriter, sc *store.Scan) *graph.Scan {
	g, _ := s.loadScanWith(w, sc)
	return g
}

// loadScanWith is loadScan that also returns the classifier used.
func (s *Server) loadScanWith(w http.ResponseWriter, sc *store.Scan) (*graph.Scan, *analyze.Classifier) {
	if sc.Status != store.ScanDone {
		writeError(w, http.StatusConflict, "not_ready", "the scan is not finished")
		return nil, nil
	}
	g, cl, err := s.load(sc)
	if err != nil {
		if os.IsNotExist(err) {
			writeError(w, http.StatusGone, "purged", "the scan result was deleted")
			return nil, nil
		}
		serverError(w, err)
		return nil, nil
	}
	return g, cl
}

// load reads a scan result classified with the conventions of its project.
func (s *Server) load(sc *store.Scan) (*graph.Scan, *analyze.Classifier, error) {
	cl, key := s.classifier(sc.ProjectID)
	g, err := s.Runner.LoadClassified(sc.ID, key, cl)
	return g, cl, err
}

// conventions returns the conventions saved for a space and their JSON (nil: the built-in ones).
func (s *Server) conventions(spaceID string) (*analyze.Conventions, string) {
	raw, err := s.Store.Conventions(spaceID)
	if err != nil || raw == "" || raw == "{}" {
		return nil, ""
	}
	c := &analyze.Conventions{}
	if json.Unmarshal([]byte(raw), c) != nil {
		return nil, ""
	}
	return c, raw
}

// classifier returns the classifier of a project and a key identifying its conventions ("" when
// the built-in ones apply, as during the scan).
func (s *Server) classifier(projectID string) (*analyze.Classifier, string) {
	p, err := s.Store.GetProject(projectID)
	if err != nil {
		return analyze.NewClassifier(nil, ""), ""
	}
	c, raw := s.conventions(p.SpaceID)
	cl := analyze.NewClassifier(c, p.Env)
	// the project name (an organization account's, often) can give the account's environment
	cl.AccountNames = []string{p.Name}
	if env, _ := cl.EnvIn(p.Name); c == nil && p.Env == "" && env == "" {
		return cl, ""
	}
	sum := sha256.Sum256([]byte(raw + "\x00" + p.Env + "\x00" + p.Name))
	return cl, hex.EncodeToString(sum[:8])
}

func safeFile(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(name) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case b.Len() > 0 && !strings.HasSuffix(b.String(), "-"):
			b.WriteByte('-')
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		out = "scan"
	}
	if len(out) > 60 {
		out = out[:60]
	}
	return out
}

// maxScanJSON bounds the decompressed size sent back: a stored scan is written by the server, so this only
// guards against a corrupted or replaced file.
const maxScanJSON = 4 << 30

// handleScanJSON streams the raw scan document (gzip when accepted).
func (s *Server) handleScanJSON(w http.ResponseWriter, r *http.Request, a *Auth) {
	sc, p := s.scan(w, a, r.PathValue("id"), false)
	if sc == nil {
		return
	}
	if sc.Status != store.ScanDone {
		writeError(w, http.StatusConflict, "not_ready", "the scan is not finished")
		return
	}
	f, err := os.Open(filepath.Join(s.Store.Dir, "scans", filepath.Base(sc.ID)+".json.gz"))
	if err != nil {
		writeError(w, http.StatusGone, "purged", "the scan result was deleted")
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", "application/json")
	if r.URL.Query().Get("download") == "1" {
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s-%s.json"`, safeFile(p.Name), sc.CreatedAt[:10]))
		s.audit(r, a, "export.json", p.Name, sc.ID)
	}
	if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		w.Header().Set("Content-Encoding", "gzip")
		w.Header().Set("Vary", "Accept-Encoding")
		io.Copy(w, f)
		return
	}
	zr, err := gzip.NewReader(f)
	if err != nil {
		serverError(w, err)
		return
	}
	io.Copy(w, io.LimitReader(zr, maxScanJSON)) // nosemgrep: go.lang.security.decompression_bomb.potential-dos-via-decompression-bomb -- capped by maxScanJSON
}

func (s *Server) handleScanReport(w http.ResponseWriter, r *http.Request, a *Auth) {
	sc, p := s.scan(w, a, r.PathValue("id"), false)
	if sc == nil {
		return
	}
	g := s.loadScan(w, sc)
	if g == nil {
		return
	}
	lang := i18n.Pick(r.URL.Query().Get("lang"), a.User.Lang)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	// the report embeds its own inline styles and scripts; the sandbox gives it an opaque origin (no cookies, no API access)
	w.Header().Set("Content-Security-Policy", "sandbox allow-scripts allow-popups allow-downloads; default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; img-src data:; frame-ancestors 'none'")
	if r.URL.Query().Get("download") == "1" {
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s-%s.html"`, safeFile(p.Name), sc.CreatedAt[:10]))
		s.audit(r, a, "export.html", p.Name, sc.ID)
	}
	if err := report.HTML(w, g, lang); err != nil {
		serverError(w, err)
	}
}

func (s *Server) handleDashboard(w http.ResponseWriter, r *http.Request, a *Auth) {
	ids := s.spaceIDs(a)
	projects, err := s.Store.ListProjects(ids, a.User.ID)
	if err != nil {
		serverError(w, err)
		return
	}
	scans, err := s.Store.RecentScans(ids, 12)
	if err != nil {
		serverError(w, err)
		return
	}
	names := map[string]string{}
	for _, p := range projects {
		names[p.ID] = p.Name
	}
	type recent struct {
		*store.Scan
		Project string `json:"project"`
	}
	out := []recent{}
	for _, sc := range scans {
		out = append(out, recent{sc, names[sc.ProjectID]})
	}
	totals := map[string]int{"spaces": len(ids), "projects": len(projects)}
	for _, p := range projects {
		if p.LastScan == nil || p.LastScan.Status != store.ScanDone {
			continue
		}
		var sum engine.Summary
		if json.Unmarshal(p.LastScan.Summary, &sum) == nil {
			totals["resources"] += sum.Resources
			totals["high"] += sum.Findings["high"]
			totals["medium"] += sum.Findings["medium"]
		}
	}
	if projects == nil {
		projects = []*store.Project{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"projects": projects, "scans": out, "totals": totals})
}

// scanFinished notifies the user who started the scan.
func (s *Server) scanFinished(sc *store.Scan, sum *engine.Summary, err error) {
	p, perr := s.Store.GetProject(sc.ProjectID)
	if perr != nil {
		return
	}
	detail := ""
	if sum != nil {
		detail = fmt.Sprintf("%d resources, %d flows, %d s", sum.Resources, sum.Flows, sum.Seconds)
	}
	action := "scan.finished"
	if err != nil {
		action, detail = "scan.failed", sc.Error
	}
	s.Store.Audit(store.AuditEntry{Action: action, UserID: sc.StartedBy, Target: p.Name, Detail: detail})
	if sc.Origin == store.OriginSchedule {
		s.scheduleReport(sc, p, sum, err)
		return
	}
	u, uerr := s.Store.GetUser(sc.StartedBy)
	set := s.Settings()
	if uerr != nil || !u.NotifyScans || u.Disabled || !set.Mail.Enabled || set.General.PublicURL == "" {
		return
	}
	lang := i18n.Pick(u.Lang, set.General.DefaultLang)
	link := set.General.PublicURL + "/projects/" + p.ID
	var m = s.mail(lang, i18n.T(lang, "failed.subject", "project", p.Name), i18n.T(lang, "failed.body", "project", p.Name, "error", sc.Error), link, i18n.T(lang, "open"))
	if err == nil && sum != nil {
		findings := 0
		for _, n := range sum.Findings {
			findings += n
		}
		m = s.mail(lang, i18n.T(lang, "done.subject", "project", p.Name),
			i18n.T(lang, "done.body", "project", p.Name, "resources", fmt.Sprint(sum.Resources), "flows", fmt.Sprint(sum.Flows), "findings", fmt.Sprint(findings)),
			link, i18n.T(lang, "open"))
	}
	s.sendMail(u.Email, m)
}
