// Package server exposes the web interface and the JSON API.
package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"archanalyser/internal/scanner"
	"archanalyser/internal/secret"
	"archanalyser/internal/store"
)

// Server holds the application state.
type Server struct {
	Store   *store.Store
	Box     *secret.Box
	Runner  *scanner.Runner
	Version string
	UI      fs.FS // built front end (nil: API only)
	// Changelog is the release history in Markdown, shown in the help page.
	Changelog string

	// TrustedProxies is the number of reverse proxies whose X-Forwarded-For entries are trusted.
	TrustedProxies int

	mux      *http.ServeMux
	limiter  *limiter
	costMu   sync.Mutex // one Cost Explorer read at a time: no duplicate paid requests
	mu       sync.RWMutex
	settings Settings
	enroll   sync.Map // session hash -> *pendingEnroll
	identity identityCache
	activity sync.Map // user ID|channel -> time of the last recorded use
	// orgLookup reads an AWS organization through a connection (replaced in tests).
	orgLookup func(context.Context, *store.Connection) (*scanner.Organization, error)
}

// New builds the server and its routes.
func New(st *store.Store, box *secret.Box, runner *scanner.Runner, version string, ui fs.FS) (*Server, error) {
	s := &Server{Store: st, Box: box, Runner: runner, Version: version, UI: ui, mux: http.NewServeMux(), limiter: newLimiter()}
	if runner != nil {
		s.orgLookup = runner.Organization
	}
	if v := os.Getenv("ARCHANALYSER_TRUSTED_PROXIES"); v != "" {
		s.TrustedProxies, _ = strconv.Atoi(v)
	}
	if err := s.loadSettings(); err != nil {
		return nil, err
	}
	runner.Policy = func() scanner.Policy {
		set := s.Settings()
		return scanner.Policy{AllowProfiles: set.Security.AllowProfiles, AllowServer: set.Security.AllowServerIdentity}
	}
	runner.Workers = func() int { return s.Settings().Scans.Workers }
	runner.OnFinish = s.scanFinished
	s.routes()
	return s, nil
}

// Handler returns the root HTTP handler.
func (s *Server) Handler() http.Handler {
	return s.recoverer(s.headers(s.mux))
}

// Maintenance purges expired sessions, old audit entries and old scans every hour.
func (s *Server) Maintenance(ctx context.Context) {
	tick := time.NewTicker(time.Hour)
	defer tick.Stop()
	for {
		s.Store.PurgeExpired()
		set := s.Settings()
		if set.Audit.RetentionDays > 0 {
			if n, _ := s.Store.PurgeAudit(time.Now().AddDate(0, 0, -set.Audit.RetentionDays)); n > 0 {
				slog.Info("audit entries purged", "count", n)
			}
		}
		if n := s.Runner.Purge(set.Scans.RetentionDays); n > 0 {
			slog.Info("old scans purged", "count", n)
			s.Store.Audit(store.AuditEntry{Action: "scan.purged", Detail: fmt.Sprintf("%d scans older than %d days", n, set.Scans.RetentionDays)})
		}
		s.limiter.cleanup()
		s.cleanShareImages()
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// SetupCode creates the first-start code while no account exists ("" afterwards); a new code replaces the previous one.
func (s *Server) SetupCode() (string, error) {
	n, err := s.Store.CountUsers()
	if err != nil || n > 0 {
		return "", err
	}
	code := secret.Code()
	return code, s.Store.SaveToken(store.TokenSetup, "", code, 24*time.Hour)
}

func (s *Server) headers(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data: blob:; style-src 'self' 'unsafe-inline'; script-src 'self'; "+
			"connect-src 'self'; font-src 'self' data:; worker-src 'self' blob:; frame-ancestors 'none'; base-uri 'self'; form-action 'self'; object-src 'none'")
		if s.secure(r) {
			h.Set("Strict-Transport-Security", "max-age=31536000")
		}
		if strings.HasPrefix(r.URL.Path, "/api/") {
			h.Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				if v == http.ErrAbortHandler {
					panic(v)
				}
				slog.Error("panic", "path", r.URL.Path, "error", v)
				writeError(w, http.StatusInternalServerError, "internal", "internal error")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// secure tells whether the client reached us over HTTPS.
func (s *Server) secure(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	if s.TrustedProxies > 0 && strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
		return true
	}
	return strings.HasPrefix(s.Settings().General.PublicURL, "https://")
}

// clientIP returns the caller address, honouring trusted proxies.
func (s *Server) clientIP(r *http.Request) string {
	if s.TrustedProxies > 0 {
		var hops []string
		for _, v := range r.Header.Values("X-Forwarded-For") {
			for _, p := range strings.Split(v, ",") {
				if p = strings.TrimSpace(p); p != "" {
					hops = append(hops, p)
				}
			}
		}
		if i := len(hops) - s.TrustedProxies; i >= 0 && i < len(hops) {
			return hops[i]
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// baseURL is the public address used in e-mails and links.
func (s *Server) baseURL(r *http.Request) string {
	if u := s.Settings().General.PublicURL; u != "" {
		return strings.TrimRight(u, "/")
	}
	scheme := "http"
	if s.secure(r) {
		scheme = "https"
	}
	host := r.Host
	if s.TrustedProxies > 0 && r.Header.Get("X-Forwarded-Host") != "" {
		host = r.Header.Get("X-Forwarded-Host")
	}
	return scheme + "://" + host
}

type apiError struct {
	Error string `json:"error"`
	Code  string `json:"code"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, apiError{Error: msg, Code: code})
}

func badRequest(w http.ResponseWriter, msg string) {
	writeError(w, http.StatusBadRequest, "invalid", msg)
}
func forbidden(w http.ResponseWriter) { writeError(w, http.StatusForbidden, "forbidden", "forbidden") }
func notFound(w http.ResponseWriter)  { writeError(w, http.StatusNotFound, "not_found", "not found") }

func serverError(w http.ResponseWriter, err error) {
	slog.Error("request failed", "error", err)
	writeError(w, http.StatusInternalServerError, "internal", "internal error")
}

// storeError maps store errors to responses.
func storeError(w http.ResponseWriter, err error) {
	if errors.Is(err, store.ErrNotFound) {
		notFound(w)
		return
	}
	serverError(w, err)
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 2<<20)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(v); err != nil {
		badRequest(w, "invalid JSON body")
		return false
	}
	return true
}

// limiter is a small per-key fixed-window rate limiter.
type limiter struct {
	mu   sync.Mutex
	hits map[string]*window
}

type window struct {
	start time.Time
	n     int
}

func newLimiter() *limiter { return &limiter{hits: map[string]*window{}} }

// allow counts one hit for key and reports whether it stays under max per period.
func (l *limiter) allow(key string, max int, period time.Duration) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	w, ok := l.hits[key]
	if !ok || time.Since(w.start) > period {
		w = &window{start: time.Now()}
		l.hits[key] = w
	}
	w.n++
	return w.n <= max
}

func (l *limiter) cleanup() {
	l.mu.Lock()
	defer l.mu.Unlock()
	for k, w := range l.hits {
		if time.Since(w.start) > time.Hour {
			delete(l.hits, k)
		}
	}
}
