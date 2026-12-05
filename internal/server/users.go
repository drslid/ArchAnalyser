package server

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"archanalyser/internal/i18n"
	"archanalyser/internal/store"
)

// Administration of accounts (admin; support may help non-admin users).

func (s *Server) handleListUsers(w http.ResponseWriter, r *http.Request, a *Auth) {
	users, err := s.Store.ListUsers()
	if err != nil {
		serverError(w, err)
		return
	}
	spaces, err := s.Store.UserSpaces()
	if err != nil {
		serverError(w, err)
		return
	}
	type item struct {
		*store.User
		Spaces []store.SpaceRef `json:"spaces"`
	}
	out := make([]item, 0, len(users))
	for _, u := range users {
		sp := spaces[u.ID]
		if sp == nil {
			sp = []store.SpaceRef{}
		}
		out = append(out, item{u, sp})
	}
	writeJSON(w, http.StatusOK, out)
}

// handleLookupUsers lets architects find accounts to add to their spaces.
func (s *Server) handleLookupUsers(w http.ResponseWriter, r *http.Request, a *Auth) {
	q := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	users, err := s.Store.ListUsers()
	if err != nil {
		serverError(w, err)
		return
	}
	type lite struct {
		ID    string `json:"id"`
		Email string `json:"email"`
		Name  string `json:"name"`
		Role  string `json:"role"`
	}
	out := []lite{}
	for _, u := range users {
		if u.Disabled || (q != "" && !strings.Contains(strings.ToLower(u.Email+" "+u.Name), q)) {
			continue
		}
		out = append(out, lite{u.ID, u.Email, u.Name, u.Role})
		if len(out) >= 20 {
			break
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) inviteLink(r *http.Request, a *Auth, u *store.User) (string, bool, error) {
	token, err := s.Store.CreateToken(store.TokenInvite, u.ID, 72*time.Hour)
	if err != nil {
		return "", false, err
	}
	link := s.baseURL(r) + "/invite#token=" + token
	sent := false
	if s.Settings().Mail.Enabled {
		lang := i18n.Pick(u.Lang, s.Settings().General.DefaultLang)
		inviter := a.User.Name
		if inviter == "" {
			inviter = a.User.Email
		}
		sent = s.sendMail(u.Email, s.mail(lang, i18n.T(lang, "invite.subject"), i18n.T(lang, "invite.body", "inviter", inviter, "hours", "72"), link, i18n.T(lang, "open"))) == nil
	}
	return link, sent, nil
}

func (s *Server) handleCreateUser(w http.ResponseWriter, r *http.Request, a *Auth) {
	var in struct {
		Email  string   `json:"email"`
		Name   string   `json:"name"`
		Role   string   `json:"role"`
		Lang   string   `json:"lang"`
		Spaces []string `json:"spaces"`
	}
	if !decode(w, r, &in) {
		return
	}
	if !validEmail(in.Email) {
		badRequest(w, "invalid e-mail")
		return
	}
	if !store.ValidRole(in.Role) {
		badRequest(w, "invalid role")
		return
	}
	if _, err := s.Store.GetUserByEmail(in.Email); err == nil {
		writeError(w, http.StatusConflict, "conflict", "an account already uses this e-mail")
		return
	}
	u := &store.User{Email: in.Email, Name: strings.TrimSpace(in.Name), Role: in.Role, Lang: ""}
	if i18n.Supported(in.Lang) {
		u.Lang = in.Lang
	}
	if err := s.Store.CreateUser(u); err != nil {
		serverError(w, err)
		return
	}
	for _, sp := range in.Spaces {
		if _, err := s.Store.GetSpace(sp); err == nil {
			s.Store.AddMember(sp, u.ID)
		}
	}
	link, sent, err := s.inviteLink(r, a, u)
	if err != nil {
		serverError(w, err)
		return
	}
	s.audit(r, a, "user.invited", u.Email, "role "+u.Role)
	u, _ = s.Store.GetUser(u.ID)
	writeJSON(w, http.StatusCreated, map[string]any{"user": u, "link": link, "sent": sent})
}

// targetUser loads the user of the path and checks what the caller may do with it.
func (s *Server) targetUser(w http.ResponseWriter, r *http.Request, a *Auth) *store.User {
	u, err := s.Store.GetUser(r.PathValue("id"))
	if err != nil {
		storeError(w, err)
		return nil
	}
	// support helps readers and other support agents only: taking over an architect or an administrator would be an escalation
	if a.User.Role == store.RoleSupport && (u.Role == store.RoleAdmin || u.Role == store.RoleArchitect) {
		forbidden(w)
		return nil
	}
	return u
}

func (s *Server) lastAdmin(u *store.User) bool {
	if u.Role != store.RoleAdmin || u.Disabled {
		return false
	}
	n, _ := s.Store.CountAdmins()
	return n <= 1
}

func (s *Server) handleUpdateUser(w http.ResponseWriter, r *http.Request, a *Auth) {
	u := s.targetUser(w, r, a)
	if u == nil {
		return
	}
	var in struct {
		Name     string `json:"name"`
		Role     string `json:"role"`
		Disabled bool   `json:"disabled"`
		// Spaces, when given, replaces the spaces the user is a member of.
		Spaces *[]string `json:"spaces"`
	}
	if !decode(w, r, &in) {
		return
	}
	if !store.ValidRole(in.Role) {
		badRequest(w, "invalid role")
		return
	}
	if (in.Role != store.RoleAdmin || in.Disabled) && s.lastAdmin(u) {
		writeError(w, http.StatusConflict, "last_admin", "the last administrator cannot be demoted or disabled")
		return
	}
	if in.Spaces != nil {
		for _, id := range *in.Spaces {
			if _, err := s.Store.GetSpace(id); err != nil {
				badRequest(w, "unknown space")
				return
			}
		}
	}
	if err := s.Store.UpdateUserAdmin(u.ID, strings.TrimSpace(in.Name), in.Role, in.Disabled); err != nil {
		serverError(w, err)
		return
	}
	if in.Disabled {
		s.Store.DeleteUserSessions(u.ID, "")
	}
	var changes []string
	if in.Spaces != nil {
		if err := s.Store.SetUserSpaces(u.ID, *in.Spaces); err != nil {
			serverError(w, err)
			return
		}
		changes = append(changes, fmt.Sprintf("%d spaces", len(*in.Spaces)))
	}
	if in.Role != u.Role {
		changes = append(changes, "role "+u.Role+" -> "+in.Role)
	}
	if in.Disabled != u.Disabled {
		if in.Disabled {
			changes = append(changes, "disabled")
		} else {
			changes = append(changes, "enabled")
		}
	}
	s.audit(r, a, "user.updated", u.Email, strings.Join(changes, ", "))
	u, _ = s.Store.GetUser(u.ID)
	writeJSON(w, http.StatusOK, u)
}

func (s *Server) handleDeleteUser(w http.ResponseWriter, r *http.Request, a *Auth) {
	u := s.targetUser(w, r, a)
	if u == nil {
		return
	}
	if u.ID == a.User.ID {
		writeError(w, http.StatusConflict, "conflict", "you cannot delete your own account")
		return
	}
	if s.lastAdmin(u) {
		writeError(w, http.StatusConflict, "last_admin", "the last administrator cannot be deleted")
		return
	}
	if err := s.Store.DeleteUser(u.ID); err != nil {
		serverError(w, err)
		return
	}
	s.audit(r, a, "user.deleted", u.Email, "")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleResetMFA(w http.ResponseWriter, r *http.Request, a *Auth) {
	u := s.targetUser(w, r, a)
	if u == nil {
		return
	}
	if err := s.Store.DisableTOTP(u.ID); err != nil {
		serverError(w, err)
		return
	}
	s.Store.DeleteUserSessions(u.ID, "")
	s.audit(r, a, "user.mfa.reset", u.Email, "sessions closed")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleRevokeSessions(w http.ResponseWriter, r *http.Request, a *Auth) {
	u := s.targetUser(w, r, a)
	if u == nil {
		return
	}
	keep := ""
	if u.ID == a.User.ID {
		keep = a.Token
	}
	s.Store.DeleteUserSessions(u.ID, keep)
	s.audit(r, a, "user.sessions.revoked", u.Email, "")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// handleUserLink creates a new invitation (pending account) or a password reset link.
func (s *Server) handleUserLink(w http.ResponseWriter, r *http.Request, a *Auth) {
	u := s.targetUser(w, r, a)
	if u == nil {
		return
	}
	if u.Pending {
		link, sent, err := s.inviteLink(r, a, u)
		if err != nil {
			serverError(w, err)
			return
		}
		s.audit(r, a, "user.invite.resent", u.Email, "")
		writeJSON(w, http.StatusOK, map[string]any{"link": link, "sent": sent, "kind": "invite"})
		return
	}
	token, err := s.Store.CreateToken(store.TokenReset, u.ID, 24*time.Hour)
	if err != nil {
		serverError(w, err)
		return
	}
	link := s.baseURL(r) + "/reset#token=" + token
	sent := false
	if s.Settings().Mail.Enabled {
		lang := i18n.Pick(u.Lang, s.Settings().General.DefaultLang)
		sent = s.sendMail(u.Email, s.mail(lang, i18n.T(lang, "reset.subject"), i18n.T(lang, "reset.body", "hours", "24"), link, i18n.T(lang, "open"))) == nil
	}
	s.audit(r, a, "user.password.reset-link", u.Email, "")
	writeJSON(w, http.StatusOK, map[string]any{"link": link, "sent": sent, "kind": "reset"})
}

// Audit log.

func (s *Server) auditFilter(r *http.Request) store.AuditFilter {
	q := r.URL.Query()
	f := store.AuditFilter{Query: q.Get("q"), Action: q.Get("action"), UserID: q.Get("user"), Role: q.Get("role"), From: q.Get("from"), To: q.Get("to")}
	f.Limit, f.Offset = atoi(q.Get("limit"), 100), atoi(q.Get("offset"), 0)
	return f
}

func atoi(s string, def int) int {
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			return def
		}
		n = n*10 + int(c-'0')
		if n > 1000000 {
			return def
		}
	}
	if s == "" {
		return def
	}
	return n
}

func (s *Server) handleAudit(w http.ResponseWriter, r *http.Request, a *Auth) {
	entries, total, err := s.Store.ListAudit(s.auditFilter(r))
	if err != nil {
		serverError(w, err)
		return
	}
	out := map[string]any{"entries": entries, "total": total}
	if r.URL.Query().Get("facets") == "1" {
		actions, users, err := s.Store.AuditFacets()
		if err != nil {
			serverError(w, err)
			return
		}
		out["facets"] = map[string]any{"actions": actions, "users": users}
	}
	writeJSON(w, http.StatusOK, out)
}

func csvCell(v string) string {
	// neutralise spreadsheet formulas (CSV injection)
	if v != "" && strings.ContainsRune("=+-@\t\r", rune(v[0])) {
		v = "'" + v
	}
	return `"` + strings.ReplaceAll(v, `"`, `""`) + `"`
}

func (s *Server) handleAuditCSV(w http.ResponseWriter, r *http.Request, a *Auth) {
	f := s.auditFilter(r)
	f.Limit, f.Offset = 10000, 0
	entries, _, err := s.Store.ListAudit(f)
	if err != nil {
		serverError(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="archanalyser-audit-`+time.Now().UTC().Format("20060102")+`.csv"`)
	w.Write([]byte("\ufeffdate,user,role,action,target,detail,ip\r\n"))
	for _, e := range entries {
		w.Write([]byte(strings.Join([]string{csvCell(e.At), csvCell(e.Email), csvCell(e.Role), csvCell(e.Action), csvCell(e.Target), csvCell(e.Detail), csvCell(e.IP)}, ",") + "\r\n"))
	}
	s.audit(r, a, "audit.exported", "", "")
}
