package server

import (
	"io/fs"
	"net/http"
	"path"
	"strings"

	"archanalyser/internal/store"
)

func (s *Server) routes() {
	m := s.mux
	admin := []string{store.RoleAdmin}
	staff := []string{store.RoleAdmin, store.RoleSupport}
	writers := []string{store.RoleAdmin, store.RoleArchitect}

	// public
	m.HandleFunc("GET /api/meta", s.handleMeta)
	m.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		if err := s.Store.DB.PingContext(r.Context()); err != nil {
			writeError(w, http.StatusServiceUnavailable, "db", "database unavailable")
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	m.HandleFunc("POST /api/setup", s.handleSetup)
	m.HandleFunc("POST /api/setup/check", s.handleSetupCheck)
	m.HandleFunc("POST /api/auth/login", s.handleLogin)
	m.HandleFunc("POST /api/auth/forgot", s.handleForgot)
	m.HandleFunc("POST /api/auth/token", s.handleInviteCheck)
	m.HandleFunc("POST /api/auth/password", s.handleSetPassword)
	m.HandleFunc("GET /api/auth/me", s.handleMe)

	// sign-in steps
	m.HandleFunc("POST /api/auth/logout", s.partial(s.handleLogout))
	m.HandleFunc("POST /api/auth/mfa", s.partial(s.handleMFA))
	m.HandleFunc("POST /api/auth/mfa/enroll", s.partial(s.handleEnroll))
	m.HandleFunc("POST /api/auth/mfa/confirm", s.partial(s.handleEnrollConfirm))

	// profile
	m.HandleFunc("PUT /api/me", s.user(s.handleUpdateProfile))
	m.HandleFunc("POST /api/me/password", s.user(s.handleChangePassword))
	m.HandleFunc("POST /api/me/mfa/disable", s.user(s.handleDisableMFA))
	m.HandleFunc("GET /api/me/keys", s.user(s.handleListKeys))
	m.HandleFunc("POST /api/me/keys", s.user(s.handleCreateKey))
	m.HandleFunc("DELETE /api/me/keys/{id}", s.user(s.handleDeleteKey))

	// spaces, members, connections, projects
	m.HandleFunc("GET /api/dashboard", s.user(s.handleDashboard))
	m.HandleFunc("GET /api/spaces", s.user(s.handleListSpaces))
	m.HandleFunc("POST /api/spaces", s.user(s.handleCreateSpace, writers...))
	m.HandleFunc("GET /api/spaces/{id}", s.user(s.handleGetSpace))
	m.HandleFunc("PUT /api/spaces/{id}", s.user(s.handleUpdateSpace))
	m.HandleFunc("DELETE /api/spaces/{id}", s.user(s.handleDeleteSpace))
	m.HandleFunc("GET /api/spaces/{id}/members", s.user(s.handleMembers))
	m.HandleFunc("POST /api/spaces/{id}/members", s.user(s.handleAddMember))
	m.HandleFunc("DELETE /api/spaces/{id}/members/{uid}", s.user(s.handleRemoveMember))
	m.HandleFunc("GET /api/spaces/{id}/connections", s.user(s.handleListConnections))
	m.HandleFunc("GET /api/spaces/{id}/conventions", s.user(s.handleGetConventions))
	m.HandleFunc("PUT /api/spaces/{id}/conventions", s.user(s.handlePutConventions))
	m.HandleFunc("GET /api/spaces/{id}/accounts-map", s.user(s.handleAccountsMap))
	m.HandleFunc("POST /api/spaces/{id}/connections", s.user(s.handleCreateConnection))
	m.HandleFunc("POST /api/spaces/{id}/projects", s.user(s.handleCreateProject))
	m.HandleFunc("GET /api/connections", s.user(s.handleAllConnections))
	m.HandleFunc("PUT /api/connections/{id}", s.user(s.handleUpdateConnection))
	m.HandleFunc("DELETE /api/connections/{id}", s.user(s.handleDeleteConnection))
	m.HandleFunc("POST /api/connections/{id}/test", s.user(s.handleTestConnection))
	m.HandleFunc("GET /api/connections/{id}/setup", s.user(s.handleConnectionSetup))
	m.HandleFunc("GET /api/connections/{id}/organization", s.user(s.handleOrganization))
	m.HandleFunc("POST /api/connections/{id}/organization/import", s.user(s.handleOrgImport))
	m.HandleFunc("GET /api/users/lookup", s.user(s.handleLookupUsers, writers...))
	m.HandleFunc("GET /api/projects", s.user(s.handleListProjects))
	m.HandleFunc("GET /api/projects/{id}", s.user(s.handleGetProject))
	m.HandleFunc("PUT /api/projects/{id}", s.user(s.handleUpdateProject))
	m.HandleFunc("DELETE /api/projects/{id}", s.user(s.handleDeleteProject))
	m.HandleFunc("PUT /api/projects/{id}/favorite", s.user(s.handleFavorite))
	m.HandleFunc("POST /api/projects/{id}/scans", s.user(s.handleStartScan))
	m.HandleFunc("GET /api/projects/{id}/schedule", s.user(s.handleGetSchedule))
	m.HandleFunc("PUT /api/projects/{id}/schedule", s.user(s.handlePutSchedule))
	m.HandleFunc("DELETE /api/projects/{id}/schedule", s.user(s.handleDeleteSchedule))
	m.HandleFunc("GET /api/projects/{id}/costs", s.user(s.handleGetCosts))
	m.HandleFunc("POST /api/projects/{id}/costs", s.user(s.handleRefreshCosts))

	// scans
	m.HandleFunc("GET /api/scans/{id}", s.user(s.handleGetScan))
	m.HandleFunc("DELETE /api/scans/{id}", s.user(s.handleDeleteScan))
	m.HandleFunc("GET /api/scans/{id}/scan.json", s.user(s.handleScanJSON))
	m.HandleFunc("GET /api/scans/{id}/report.html", s.user(s.handleScanReport))
	m.HandleFunc("GET /api/scans/{id}/outline", s.user(s.handleOutline))
	m.HandleFunc("GET /api/scans/{id}/view", s.user(s.handleView))
	m.HandleFunc("GET /api/scans/{id}/node", s.user(s.handleNode))
	m.HandleFunc("GET /api/scans/{id}/tables/{name}", s.user(s.handleTable))
	m.HandleFunc("GET /api/scans/{id}/path", s.user(s.handlePath))
	m.HandleFunc("GET /api/scans/{id}/sg-matrix", s.user(s.handleMatrix))
	m.HandleFunc("GET /api/scans/{id}/search", s.user(s.handleSearch))
	m.HandleFunc("GET /api/scans/{id}/diff", s.user(s.handleDiff))
	m.HandleFunc("GET /api/scans/{id}/envdiff", s.user(s.handleEnvDiff))
	m.HandleFunc("GET /api/scans/{id}/review", s.user(s.handleReview))
	m.HandleFunc("POST /api/scans/{id}/review", s.user(s.handleReview))
	m.HandleFunc("GET /api/scans/{id}/recommendations", s.user(s.handleRecommendations))
	m.HandleFunc("GET /api/scans/{id}/compliance", s.user(s.handleCompliance))
	m.HandleFunc("GET /api/scans/{id}/iac", s.user(s.handleIaC))
	m.HandleFunc("GET /api/scans/{id}/resilience", s.user(s.handleResilience))
	m.HandleFunc("GET /api/scans/{id}/c4", s.user(s.handleC4))
	m.HandleFunc("GET /api/projects/{id}/adrs", s.user(s.handleListADRs))
	m.HandleFunc("POST /api/projects/{id}/adrs", s.user(s.handleCreateADR))
	m.HandleFunc("GET /api/projects/{id}/adrs.md", s.user(s.handleADRMarkdown))
	m.HandleFunc("PUT /api/adrs/{id}", s.user(s.handleUpdateADR))
	m.HandleFunc("DELETE /api/adrs/{id}", s.user(s.handleDeleteADR))
	m.HandleFunc("POST /api/scans/{id}/recommendations/tags", s.user(s.handleTagExport))
	m.HandleFunc("GET /api/projects/{id}/layout", s.user(s.handleGetLayout))
	m.HandleFunc("PUT /api/projects/{id}/layout", s.user(s.handlePutLayout))

	// exports, share links and e-mail
	m.HandleFunc("GET /api/scans/{id}/export/{format}", s.user(s.handleExport))
	m.HandleFunc("POST /api/scans/{id}/document", s.user(s.handleExportDocument))
	m.HandleFunc("POST /api/scans/{id}/dossier", s.user(s.handleExportDossier))
	m.HandleFunc("POST /api/scans/{id}/send", s.user(s.handleSendExport))
	m.HandleFunc("GET /api/projects/{id}/shares", s.user(s.handleListShares))
	m.HandleFunc("POST /api/projects/{id}/shares", s.user(s.handleCreateShare))
	m.HandleFunc("DELETE /api/shares/{id}", s.user(s.handleRevokeShare))
	m.HandleFunc("GET /s/{token}", s.handleShareView)

	// assistant, API description and MCP
	m.HandleFunc("POST /api/scans/{id}/chat", s.user(s.handleChat))
	m.HandleFunc("GET /api/openapi.json", s.handleOpenAPI)
	m.HandleFunc("GET /api/changelog", s.user(func(w http.ResponseWriter, r *http.Request, a *Auth) {
		writeJSON(w, http.StatusOK, map[string]string{"version": s.Version, "markdown": s.Changelog})
	}))
	m.Handle("/mcp", s.mcpHandler())

	// administration
	m.HandleFunc("GET /api/admin/users", s.user(s.handleListUsers, staff...))
	m.HandleFunc("POST /api/admin/users", s.user(s.handleCreateUser, admin...))
	m.HandleFunc("PUT /api/admin/users/{id}", s.user(s.handleUpdateUser, admin...))
	m.HandleFunc("DELETE /api/admin/users/{id}", s.user(s.handleDeleteUser, admin...))
	m.HandleFunc("POST /api/admin/users/{id}/reset-mfa", s.user(s.handleResetMFA, staff...))
	m.HandleFunc("POST /api/admin/users/{id}/revoke-sessions", s.user(s.handleRevokeSessions, staff...))
	m.HandleFunc("POST /api/admin/users/{id}/link", s.user(s.handleUserLink, staff...))
	m.HandleFunc("GET /api/admin/settings", s.user(s.handleGetSettings, admin...))
	m.HandleFunc("PUT /api/admin/settings", s.user(s.handlePutSettings, admin...))
	m.HandleFunc("POST /api/admin/settings/test-mail", s.user(s.handleTestMail, admin...))
	m.HandleFunc("POST /api/admin/settings/test-ai", s.user(s.handleTestAI, admin...))
	m.HandleFunc("GET /api/admin/system", s.user(s.handleSystem, admin...))
	m.HandleFunc("GET /api/admin/audit", s.user(s.handleAudit, staff...))
	m.HandleFunc("GET /api/admin/audit.csv", s.user(s.handleAuditCSV, staff...))

	m.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) { notFound(w) })
	m.HandleFunc("/", s.handleUI)
}

const noUI = `<!doctype html><meta charset="utf-8"><title>ArchAnalyser</title>
<body style="font-family:sans-serif;padding:40px"><h1>ArchAnalyser</h1>
<p>The web interface is not built into this binary. Run <code>npm ci &amp;&amp; npm run build</code> in <code>web/</code>, then rebuild.</p></body>`

// handleUI serves the single-page application.
func (s *Server) handleUI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	if s.UI == nil {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write([]byte(noUI))
		return
	}
	p := strings.TrimPrefix(path.Clean(r.URL.Path), "/") // nosemgrep: go.lang.security.filepath-clean-misuse.filepath-clean-misuse -- slash-rooted URL path cleaned with path.Clean and read from an io/fs.FS, which refuses ".."
	if p != "" && p != "index.html" {
		if f, err := fs.Stat(s.UI, p); err == nil && !f.IsDir() {
			if strings.HasPrefix(p, "assets/") {
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			} else {
				w.Header().Set("Cache-Control", "public, max-age=3600")
			}
			http.ServeFileFS(w, r, s.UI, p)
			return
		}
		if strings.HasPrefix(p, "assets/") || path.Ext(p) != "" {
			http.NotFound(w, r)
			return
		}
	}
	index, err := fs.ReadFile(s.UI, "index.html")
	if err != nil {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write([]byte(noUI))
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Write(index)
}
