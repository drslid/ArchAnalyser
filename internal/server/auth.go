package server

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"

	"archanalyser/internal/i18n"
	"archanalyser/internal/mailer"
	"archanalyser/internal/secret"
	"archanalyser/internal/store"
	"archanalyser/internal/totp"
)

const cookieName = "aa_session"

// Auth is the authenticated caller.
type Auth struct {
	User    *store.User
	Session *store.Session
	Token   string // session cookie value ("" for API keys)
	APIKey  bool
}

// Can reports whether the caller has one of the roles.
func (a *Auth) Can(roles ...string) bool {
	for _, r := range roles {
		if a.User.Role == r {
			return true
		}
	}
	return false
}

type handler func(w http.ResponseWriter, r *http.Request, a *Auth)

// dummyHash makes unknown e-mails cost the same as wrong passwords.
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("archanalyser-timing"), 12)

// mfaRequired tells whether the policy forces MFA for a role.
func (s *Server) mfaRequired(role string) bool {
	switch s.Settings().Security.MFA {
	case "all":
		return true
	case "admins":
		return role == store.RoleAdmin
	}
	return false
}

// authenticate resolves the caller; full=false accepts sessions still waiting for the second factor.
func (s *Server) authenticate(r *http.Request, full bool) (*Auth, string) {
	if h := r.Header.Get("Authorization"); strings.HasPrefix(h, "Bearer aak_") {
		u, err := s.Store.UserByAPIKey(strings.TrimPrefix(h, "Bearer "))
		if err != nil || u.Disabled {
			return nil, "unauthorized"
		}
		a := &Auth{User: u, APIKey: true}
		s.touch(r, a)
		return a, ""
	}
	c, err := r.Cookie(cookieName)
	if err != nil || c.Value == "" {
		return nil, "unauthorized"
	}
	sess, err := s.Store.GetSession(c.Value)
	if err != nil {
		return nil, "unauthorized"
	}
	u, err := s.Store.GetUser(sess.UserID)
	if err != nil || u.Disabled {
		return nil, "unauthorized"
	}
	a := &Auth{User: u, Session: sess, Token: c.Value}
	if full && !sess.MFAOK {
		return a, "mfa_required"
	}
	if sess.MFAOK {
		s.touch(r, a)
	}
	return a, ""
}

// touch records the channel a user works through (web, api, mcp), at most every 5 minutes.
func (s *Server) touch(r *http.Request, a *Auth) {
	channel := "web"
	switch {
	case strings.HasPrefix(r.URL.Path, "/mcp"):
		channel = "mcp"
	case a.APIKey:
		channel = "api"
	}
	key := a.User.ID + "|" + channel
	if last, ok := s.activity.Load(key); ok && time.Since(last.(time.Time)) < 5*time.Minute {
		return
	}
	s.activity.Store(key, time.Now())
	s.Store.TouchUser(a.User.ID, channel)
}

// checkCSRF protects cookie-authenticated writes.
func checkCSRF(r *http.Request, a *Auth) bool {
	if a.APIKey || r.Method == http.MethodGet || r.Method == http.MethodHead {
		return true
	}
	return a.Session != nil && secret.Hash(r.Header.Get("X-CSRF-Token")) == secret.Hash(a.Session.CSRF)
}

// user requires a fully signed-in caller with one of the roles (none: any role).
func (s *Server) user(h handler, roles ...string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		a, code := s.authenticate(r, true)
		if code != "" {
			writeError(w, http.StatusUnauthorized, code, "authentication required")
			return
		}
		if !checkCSRF(r, a) {
			writeError(w, http.StatusForbidden, "csrf", "missing or invalid CSRF token")
			return
		}
		if len(roles) > 0 && !a.Can(roles...) {
			forbidden(w)
			return
		}
		h(w, r, a)
	}
}

// partial accepts sessions waiting for the second factor (MFA steps only).
func (s *Server) partial(h handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		a, code := s.authenticate(r, false)
		if code != "" || a.APIKey {
			writeError(w, http.StatusUnauthorized, "unauthorized", "authentication required")
			return
		}
		if !checkCSRF(r, a) {
			writeError(w, http.StatusForbidden, "csrf", "missing or invalid CSRF token")
			return
		}
		h(w, r, a)
	}
}

func (s *Server) audit(r *http.Request, a *Auth, action, target, detail string) {
	e := store.AuditEntry{Action: action, Target: target, Detail: detail}
	if r != nil {
		e.IP = s.clientIP(r)
	}
	if a != nil && a.User != nil {
		e.UserID, e.Email = a.User.ID, a.User.Email
		if a.APIKey {
			e.Detail = strings.TrimSpace(e.Detail + " (API key)")
		}
	}
	s.Store.Audit(e)
}

func (s *Server) setCookie(w http.ResponseWriter, r *http.Request, token string, exp time.Time) {
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: token, Path: "/", Expires: exp, HttpOnly: true, Secure: s.secure(r), SameSite: http.SameSiteLaxMode}) // nosemgrep: go.lang.security.audit.net.cookie-missing-secure.cookie-missing-secure -- Secure is set when the request is HTTPS (or comes through a trusted proxy); plain HTTP is only for localhost
}

func (s *Server) clearCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: s.secure(r), SameSite: http.SameSiteLaxMode}) // nosemgrep: go.lang.security.audit.net.cookie-missing-secure.cookie-missing-secure -- Secure is set when the request is HTTPS (or comes through a trusted proxy); plain HTTP is only for localhost
}

func (s *Server) startSession(w http.ResponseWriter, r *http.Request, u *store.User, mfaOK bool) error {
	ttl := time.Duration(s.Settings().Security.SessionHours) * time.Hour
	token, sess, err := s.Store.CreateSession(u.ID, mfaOK, ttl, s.clientIP(r), r.UserAgent())
	if err != nil {
		return err
	}
	s.setCookie(w, r, token, sess.ExpiresAt)
	return nil
}

// stage tells the client what the session still needs.
func (s *Server) stage(a *Auth) string {
	if a.Session != nil && !a.Session.MFAOK {
		if a.User.TOTPEnabled {
			return "mfa"
		}
		return "mfa-setup"
	}
	return "ok"
}

func (s *Server) validPassword(pw, email string) string {
	min := s.Settings().Security.PasswordMinLength
	if utf8.RuneCountInString(pw) < min {
		return "password_short"
	}
	if len(pw) > 200 {
		return "password_long"
	}
	if strings.EqualFold(pw, email) {
		return "password_email"
	}
	return ""
}

func hashPassword(pw string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(pw), 12)
	return string(b), err
}

func (s *Server) handleMeta(w http.ResponseWriter, r *http.Request) {
	n, _ := s.Store.CountUsers()
	set := s.Settings()
	writeJSON(w, http.StatusOK, map[string]any{
		"version": s.Version, "setupRequired": n == 0, "languages": i18n.Languages, "orgName": set.General.OrgName,
		"defaultLang": set.General.DefaultLang, "mailEnabled": set.Mail.Enabled, "passwordMinLength": set.Security.PasswordMinLength,
	})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	ip := s.clientIP(r)
	if !s.limiter.allow("login:"+ip, 20, 10*time.Minute) {
		writeError(w, http.StatusTooManyRequests, "rate_limited", "too many attempts, try again later")
		return
	}
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !decode(w, r, &in) {
		return
	}
	u, err := s.Store.GetUserByEmail(in.Email)
	if err != nil || u.Disabled || u.PasswordHash == "" {
		bcrypt.CompareHashAndPassword(dummyHash, []byte(in.Password))
		s.Store.Audit(store.AuditEntry{Action: "auth.login.failed", Email: strings.ToLower(strings.TrimSpace(in.Email)), IP: ip, Detail: "unknown or disabled account"})
		writeError(w, http.StatusUnauthorized, "bad_credentials", "wrong e-mail or password")
		return
	}
	if t, err := time.Parse(time.RFC3339, u.LockedUntil); err == nil && time.Now().Before(t) {
		bcrypt.CompareHashAndPassword(dummyHash, []byte(in.Password))
		s.Store.Audit(store.AuditEntry{Action: "auth.login.locked", UserID: u.ID, Email: u.Email, IP: ip})
		writeError(w, http.StatusUnauthorized, "locked", "too many failed attempts: the account is locked for 15 minutes")
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(in.Password)) != nil {
		s.Store.LoginFailed(u.ID, 5, 15*time.Minute)
		s.Store.Audit(store.AuditEntry{Action: "auth.login.failed", UserID: u.ID, Email: u.Email, IP: ip, Detail: "wrong password"})
		writeError(w, http.StatusUnauthorized, "bad_credentials", "wrong e-mail or password")
		return
	}
	mfaOK := !u.TOTPEnabled && !s.mfaRequired(u.Role)
	if mfaOK {
		// with a second factor to come, the failure counter stays until that factor is accepted
		s.Store.LoginOK(u.ID)
	}
	if err := s.startSession(w, r, u, mfaOK); err != nil {
		serverError(w, err)
		return
	}
	a := &Auth{User: u, Session: &store.Session{MFAOK: mfaOK}}
	if mfaOK {
		s.audit(r, a, "auth.login", "", "")
	}
	writeJSON(w, http.StatusOK, map[string]string{"stage": s.stage(a)})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request, a *Auth) {
	if a.Token != "" {
		s.Store.DeleteSession(a.Token)
		s.enroll.Delete(secret.Hash(a.Token))
	}
	s.clearCookie(w, r)
	s.audit(r, a, "auth.logout", "", "")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	a, code := s.authenticate(r, false)
	if code != "" {
		writeError(w, http.StatusUnauthorized, code, "authentication required")
		return
	}
	out := map[string]any{"stage": s.stage(a), "user": a.User}
	if a.Session != nil {
		out["csrf"] = a.Session.CSRF
	}
	if s.stage(a) == "ok" {
		set := s.Settings()
		out["features"] = map[string]any{
			"mail": set.Mail.Enabled, "ai": set.AI.Enabled, "aiProvider": aiProviderLabel(set.AI), "shares": set.Shares.Enabled,
			"profiles": set.Security.AllowProfiles, "serverIdentity": set.Security.AllowServerIdentity,
			"mfaRequired": s.mfaRequired(a.User.Role),
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// handleMFA verifies the second factor of a pending session.
func (s *Server) handleMFA(w http.ResponseWriter, r *http.Request, a *Auth) {
	key := "mfa:" + secret.Hash(a.Token)
	if !s.limiter.allow(key, 5, 15*time.Minute) {
		s.Store.DeleteSession(a.Token)
		s.clearCookie(w, r)
		s.audit(r, a, "auth.mfa.failed", "", "too many attempts: session closed")
		writeError(w, http.StatusUnauthorized, "rate_limited", "too many attempts, sign in again")
		return
	}
	if t, err := time.Parse(time.RFC3339, a.User.LockedUntil); err == nil && time.Now().Before(t) {
		s.Store.DeleteSession(a.Token)
		s.clearCookie(w, r)
		s.audit(r, a, "auth.mfa.failed", "", "account locked: session closed")
		writeError(w, http.StatusUnauthorized, "locked", "too many failed attempts: the account is locked for 15 minutes")
		return
	}
	var in struct {
		Code string `json:"code"`
	}
	if !decode(w, r, &in) {
		return
	}
	sec, err := s.Box.Open(a.User.TOTPSecret)
	step, valid := uint64(0), false
	if err == nil && a.User.TOTPEnabled {
		step, valid = totp.VerifyStep(sec, in.Code, time.Now())
	}
	fresh := false
	if valid {
		if fresh, err = s.Store.UseTOTPStep(a.User.ID, step); err != nil {
			serverError(w, err)
			return
		}
	}
	if !valid || !fresh {
		// wrong codes count against the account, like wrong passwords: signing in again does not give new guesses
		s.Store.LoginFailed(a.User.ID, 5, 15*time.Minute)
		detail := ""
		if valid {
			detail = "code already used"
		}
		s.audit(r, a, "auth.mfa.failed", "", detail)
		writeError(w, http.StatusUnauthorized, "bad_code", "invalid code")
		return
	}
	if err := s.Store.SessionMFAOK(a.Token); err != nil {
		serverError(w, err)
		return
	}
	s.Store.LoginOK(a.User.ID)
	s.audit(r, a, "auth.login", "", "with MFA")
	writeJSON(w, http.StatusOK, map[string]string{"stage": "ok"})
}

type pendingEnroll struct {
	secret       string
	passwordHash string
	expires      time.Time
}

var enrollMu sync.Mutex

// handleEnroll starts a TOTP enrolment (pending sign-in or profile).
func (s *Server) handleEnroll(w http.ResponseWriter, r *http.Request, a *Auth) {
	if a.APIKey {
		forbidden(w)
		return
	}
	if a.User.TOTPEnabled {
		writeError(w, http.StatusConflict, "conflict", "MFA is already enabled")
		return
	}
	enrollMu.Lock()
	defer enrollMu.Unlock()
	p := &pendingEnroll{secret: totp.NewSecret(), passwordHash: a.User.PasswordHash, expires: time.Now().Add(10 * time.Minute)}
	s.enroll.Store(secret.Hash(a.Token), p)
	issuer := "ArchAnalyser"
	if org := s.Settings().General.OrgName; org != "" {
		issuer = "ArchAnalyser " + org
	}
	writeJSON(w, http.StatusOK, map[string]string{"secret": p.secret, "url": totp.URL(issuer, a.User.Email, p.secret)})
}

// handleEnrollConfirm checks the first code and enables MFA atomically.
func (s *Server) handleEnrollConfirm(w http.ResponseWriter, r *http.Request, a *Auth) {
	if !s.limiter.allow("enroll:"+secret.Hash(a.Token), 10, 15*time.Minute) {
		writeError(w, http.StatusTooManyRequests, "rate_limited", "too many attempts")
		return
	}
	var in struct {
		Code string `json:"code"`
	}
	if !decode(w, r, &in) {
		return
	}
	v, ok := s.enroll.Load(secret.Hash(a.Token))
	if !ok || time.Now().After(v.(*pendingEnroll).expires) {
		writeError(w, http.StatusBadRequest, "expired", "the enrolment expired, start again")
		return
	}
	p := v.(*pendingEnroll)
	if !totp.Verify(p.secret, in.Code, time.Now()) {
		writeError(w, http.StatusBadRequest, "bad_code", "invalid code")
		return
	}
	sealed, err := s.Box.Seal(p.secret)
	if err != nil {
		serverError(w, err)
		return
	}
	ok, err = s.Store.EnableTOTP(a.User.ID, sealed, p.passwordHash)
	if err != nil {
		serverError(w, err)
		return
	}
	s.enroll.Delete(secret.Hash(a.Token))
	if !ok {
		writeError(w, http.StatusConflict, "conflict", "the account changed meanwhile, sign in again")
		return
	}
	if a.Session != nil && !a.Session.MFAOK {
		s.Store.SessionMFAOK(a.Token)
		s.Store.LoginOK(a.User.ID)
		s.audit(r, a, "auth.login", "", "with MFA enrolment")
	}
	s.audit(r, a, "user.mfa.enabled", a.User.Email, "")
	writeJSON(w, http.StatusOK, map[string]string{"stage": "ok"})
}

func (s *Server) handleSetup(w http.ResponseWriter, r *http.Request) {
	if !s.limiter.allow("setup:"+s.clientIP(r), 10, 10*time.Minute) {
		writeError(w, http.StatusTooManyRequests, "rate_limited", "too many attempts")
		return
	}
	var in struct {
		Token    string `json:"token"`
		Email    string `json:"email"`
		Name     string `json:"name"`
		Password string `json:"password"`
		Lang     string `json:"lang"`
		OrgName  string `json:"orgName"`
	}
	if !decode(w, r, &in) {
		return
	}
	in.Token = secret.NormalizeCode(in.Token)
	if n, _ := s.Store.CountUsers(); n > 0 {
		writeError(w, http.StatusConflict, "conflict", "the instance is already set up")
		return
	}
	if _, err := s.Store.PeekToken(store.TokenSetup, in.Token); err != nil {
		writeError(w, http.StatusUnauthorized, "bad_token", "invalid or expired setup code: run 'archanalyser admin setup-code' on the server")
		return
	}
	if !validEmail(in.Email) {
		badRequest(w, "invalid e-mail")
		return
	}
	if code := s.validPassword(in.Password, in.Email); code != "" {
		writeError(w, http.StatusBadRequest, code, "password too weak")
		return
	}
	if _, err := s.Store.ConsumeToken(store.TokenSetup, in.Token); err != nil {
		writeError(w, http.StatusUnauthorized, "bad_token", "invalid or expired setup link")
		return
	}
	hash, err := hashPassword(in.Password)
	if err != nil {
		serverError(w, err)
		return
	}
	u := &store.User{Email: in.Email, Name: strings.TrimSpace(in.Name), Role: store.RoleAdmin, PasswordHash: hash, Lang: i18n.Pick(in.Lang)}
	if err := s.Store.CreateUser(u); err != nil {
		serverError(w, err)
		return
	}
	set := s.Settings()
	set.General.DefaultLang = u.Lang
	if in.OrgName != "" {
		set.General.OrgName = strings.TrimSpace(in.OrgName)
	}
	if set.General.PublicURL == "" {
		set.General.PublicURL = s.baseURL(r)
	}
	s.saveSettings(set)
	// the first administrator always sets up two-step verification, whatever the policy
	if err := s.startSession(w, r, u, false); err != nil {
		serverError(w, err)
		return
	}
	s.audit(r, &Auth{User: u}, "setup.done", u.Email, "first administrator created")
	writeJSON(w, http.StatusOK, map[string]string{"stage": s.stage(&Auth{User: u, Session: &store.Session{}})})
}

// handleSetupCheck lets the setup page check the code before it shows the account form.
func (s *Server) handleSetupCheck(w http.ResponseWriter, r *http.Request) {
	if !s.limiter.allow("setup:"+s.clientIP(r), 10, 10*time.Minute) {
		writeError(w, http.StatusTooManyRequests, "rate_limited", "too many attempts")
		return
	}
	var in struct {
		Token string `json:"token"`
	}
	if !decode(w, r, &in) {
		return
	}
	if n, _ := s.Store.CountUsers(); n > 0 {
		writeError(w, http.StatusConflict, "conflict", "the instance is already set up")
		return
	}
	if _, err := s.Store.PeekToken(store.TokenSetup, secret.NormalizeCode(in.Token)); err != nil {
		writeError(w, http.StatusUnauthorized, "bad_token", "invalid or expired setup code")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func validEmail(e string) bool {
	e = strings.TrimSpace(e)
	at := strings.LastIndex(e, "@")
	return at > 0 && at < len(e)-3 && strings.Contains(e[at:], ".") && !strings.ContainsAny(e, " \r\n<>,;\"") && len(e) <= 254
}

func (s *Server) handleInviteCheck(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Token string `json:"token"`
		Kind  string `json:"kind"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.Kind != store.TokenInvite && in.Kind != store.TokenReset {
		badRequest(w, "invalid kind")
		return
	}
	uid, err := s.Store.PeekToken(in.Kind, in.Token)
	if err != nil {
		writeError(w, http.StatusNotFound, "bad_token", "invalid or expired link")
		return
	}
	u, err := s.Store.GetUser(uid)
	if err != nil {
		writeError(w, http.StatusNotFound, "bad_token", "invalid or expired link")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"email": u.Email, "name": u.Name, "lang": u.Lang})
}

// handleSetPassword completes an invitation or a password reset.
func (s *Server) handleSetPassword(w http.ResponseWriter, r *http.Request) {
	if !s.limiter.allow("token:"+s.clientIP(r), 20, 10*time.Minute) {
		writeError(w, http.StatusTooManyRequests, "rate_limited", "too many attempts")
		return
	}
	var in struct {
		Token    string `json:"token"`
		Kind     string `json:"kind"`
		Password string `json:"password"`
		Lang     string `json:"lang"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.Kind != store.TokenInvite && in.Kind != store.TokenReset {
		badRequest(w, "invalid kind")
		return
	}
	uid, err := s.Store.PeekToken(in.Kind, in.Token)
	if err != nil {
		writeError(w, http.StatusNotFound, "bad_token", "invalid or expired link")
		return
	}
	u, err := s.Store.GetUser(uid)
	if err != nil || u.Disabled {
		writeError(w, http.StatusNotFound, "bad_token", "invalid or expired link")
		return
	}
	if code := s.validPassword(in.Password, u.Email); code != "" {
		writeError(w, http.StatusBadRequest, code, "password too weak")
		return
	}
	if _, err := s.Store.ConsumeToken(in.Kind, in.Token); err != nil {
		writeError(w, http.StatusNotFound, "bad_token", "invalid or expired link")
		return
	}
	hash, err := hashPassword(in.Password)
	if err != nil {
		serverError(w, err)
		return
	}
	if err := s.Store.SetPassword(u.ID, hash); err != nil {
		serverError(w, err)
		return
	}
	s.Store.DeleteUserSessions(u.ID, "")
	if in.Kind == store.TokenInvite && in.Lang != "" {
		s.Store.UpdateProfile(u.ID, u.Name, i18n.Pick(in.Lang), u.Theme, u.NotifyScans)
	}
	u.PasswordHash = hash
	action := "user.password.reset"
	if in.Kind == store.TokenInvite {
		action = "user.invite.accepted"
	}
	s.audit(r, &Auth{User: u}, action, u.Email, "")
	mfaOK := !u.TOTPEnabled && !s.mfaRequired(u.Role)
	if err := s.startSession(w, r, u, mfaOK); err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"stage": s.stage(&Auth{User: u, Session: &store.Session{MFAOK: mfaOK}})})
}

func (s *Server) handleForgot(w http.ResponseWriter, r *http.Request) {
	ip := s.clientIP(r)
	if !s.limiter.allow("forgot:"+ip, 5, time.Hour) {
		writeError(w, http.StatusTooManyRequests, "rate_limited", "too many attempts")
		return
	}
	var in struct {
		Email string `json:"email"`
	}
	if !decode(w, r, &in) {
		return
	}
	// Always the same answer: no account enumeration. Links use the configured public URL only,
	// never the Host header (which a caller controls).
	defer writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	set := s.Settings()
	u, err := s.Store.GetUserByEmail(in.Email)
	if err != nil || u.Disabled || u.PasswordHash == "" || !set.Mail.Enabled || set.General.PublicURL == "" {
		return
	}
	if !s.limiter.allow("forgot-user:"+u.ID, 3, time.Hour) {
		return
	}
	token, err := s.Store.CreateToken(store.TokenReset, u.ID, 2*time.Hour)
	if err != nil {
		return
	}
	link := set.General.PublicURL + "/reset#token=" + token
	lang := i18n.Pick(u.Lang, s.Settings().General.DefaultLang)
	go s.sendMail(u.Email, s.mail(lang, i18n.T(lang, "reset.subject"), i18n.T(lang, "reset.body", "hours", "2"), link, i18n.T(lang, "open")))
	s.Store.Audit(store.AuditEntry{Action: "user.password.forgot", UserID: u.ID, Email: u.Email, IP: ip})
}

// mail builds a message with an optional call-to-action link.
func (s *Server) mail(lang, subject, body, link, label string) mailer.Message {
	text := body + "\n"
	if link != "" {
		text += "\n" + link + "\n"
	}
	text += "\n-- \n" + i18n.T(lang, "footer") + "\n"
	dir := "ltr"
	if i18n.RTL(lang) {
		dir = "rtl"
	}
	html := `<!doctype html><html lang="` + lang + `" dir="` + dir + `"><body style="margin:0;padding:24px;background:#f6f8fc;font-family:Arial,Helvetica,sans-serif;color:#1f1f1f">` +
		`<div style="max-width:560px;margin:0 auto;background:#fff;border-radius:16px;padding:28px">` +
		`<div style="font-size:18px;font-weight:700;margin-bottom:16px">ArchAnalyser</div>` +
		`<p style="font-size:15px;line-height:1.5">` + htmlEscape(body) + `</p>`
	if link != "" {
		html += `<p><a href="` + htmlEscape(link) + `" style="display:inline-block;background:#0b57d0;color:#fff;text-decoration:none;padding:10px 20px;border-radius:20px;font-weight:600">` + htmlEscape(label) + `</a></p>` +
			`<p style="font-size:12px;color:#5f6368;word-break:break-all">` + htmlEscape(link) + `</p>`
	}
	html += `<p style="font-size:12px;color:#5f6368;margin-top:24px">` + htmlEscape(i18n.T(lang, "footer")) + `</p></div></body></html>`
	return mailer.Message{Subject: subject, Text: text, HTML: html}
}

func htmlEscape(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&#39;").Replace(s)
}

func (s *Server) sendMail(to string, m mailer.Message) error {
	m.To = to
	err := mailer.Send(s.Settings().Mail, m)
	if err != nil {
		s.Store.Audit(store.AuditEntry{Action: "mail.failed", Target: to, Detail: err.Error()})
	}
	return err
}

// Profile.

func (s *Server) handleUpdateProfile(w http.ResponseWriter, r *http.Request, a *Auth) {
	var in struct {
		Name        string `json:"name"`
		Lang        string `json:"lang"`
		Theme       string `json:"theme"`
		NotifyScans bool   `json:"notifyScans"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.Theme != "light" && in.Theme != "dark" {
		in.Theme = ""
	}
	if !i18n.Supported(in.Lang) {
		in.Lang = ""
	}
	if err := s.Store.UpdateProfile(a.User.ID, strings.TrimSpace(in.Name), in.Lang, in.Theme, in.NotifyScans); err != nil {
		serverError(w, err)
		return
	}
	u, _ := s.Store.GetUser(a.User.ID)
	writeJSON(w, http.StatusOK, u)
}

func (s *Server) handleChangePassword(w http.ResponseWriter, r *http.Request, a *Auth) {
	if a.APIKey {
		forbidden(w)
		return
	}
	if !s.limiter.allow("pw:"+a.User.ID, 10, 15*time.Minute) {
		writeError(w, http.StatusTooManyRequests, "rate_limited", "too many attempts")
		return
	}
	var in struct {
		Current  string `json:"current"`
		Password string `json:"password"`
	}
	if !decode(w, r, &in) {
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(a.User.PasswordHash), []byte(in.Current)) != nil {
		writeError(w, http.StatusBadRequest, "bad_credentials", "wrong current password")
		return
	}
	if code := s.validPassword(in.Password, a.User.Email); code != "" {
		writeError(w, http.StatusBadRequest, code, "password too weak")
		return
	}
	hash, err := hashPassword(in.Password)
	if err != nil {
		serverError(w, err)
		return
	}
	if err := s.Store.SetPassword(a.User.ID, hash); err != nil {
		serverError(w, err)
		return
	}
	s.Store.DeleteUserSessions(a.User.ID, a.Token)
	s.audit(r, a, "user.password.changed", a.User.Email, "other sessions closed")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleDisableMFA(w http.ResponseWriter, r *http.Request, a *Auth) {
	if a.APIKey {
		forbidden(w)
		return
	}
	var in struct {
		Password string `json:"password"`
	}
	if !decode(w, r, &in) {
		return
	}
	if s.mfaRequired(a.User.Role) {
		writeError(w, http.StatusForbidden, "mfa_required", "MFA is required for your role")
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(a.User.PasswordHash), []byte(in.Password)) != nil {
		writeError(w, http.StatusBadRequest, "bad_credentials", "wrong password")
		return
	}
	if err := s.Store.DisableTOTP(a.User.ID); err != nil {
		serverError(w, err)
		return
	}
	s.audit(r, a, "user.mfa.disabled", a.User.Email, "by the user")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleListKeys(w http.ResponseWriter, r *http.Request, a *Auth) {
	keys, err := s.Store.ListAPIKeys(a.User.ID)
	if err != nil {
		serverError(w, err)
		return
	}
	if keys == nil {
		keys = []*store.APIKey{}
	}
	writeJSON(w, http.StatusOK, keys)
}

// maxAPIKeys caps the keys of one account (the profile shows n/max).
const maxAPIKeys = 10

func (s *Server) handleCreateKey(w http.ResponseWriter, r *http.Request, a *Auth) {
	if a.APIKey {
		forbidden(w)
		return
	}
	var in struct {
		Name string `json:"name"`
		Days int    `json:"days"`
	}
	if !decode(w, r, &in) {
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len(in.Name) > 80 {
		badRequest(w, "a name (up to 80 characters) is required")
		return
	}
	if in.Days < 0 || in.Days > 730 {
		badRequest(w, "invalid duration")
		return
	}
	if keys, err := s.Store.ListAPIKeys(a.User.ID); err == nil && len(keys) >= maxAPIKeys {
		writeError(w, http.StatusConflict, "key_limit", fmt.Sprintf("%d keys at most: revoke one first", maxAPIKeys))
		return
	}
	value, k, err := s.Store.CreateAPIKey(a.User.ID, in.Name, time.Duration(in.Days)*24*time.Hour)
	if err != nil {
		serverError(w, err)
		return
	}
	s.audit(r, a, "user.apikey.created", k.Prefix, in.Name)
	writeJSON(w, http.StatusCreated, map[string]any{"key": k, "value": value})
}

func (s *Server) handleDeleteKey(w http.ResponseWriter, r *http.Request, a *Auth) {
	if err := s.Store.DeleteAPIKey(a.User.ID, r.PathValue("id")); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			notFound(w)
			return
		}
		serverError(w, err)
		return
	}
	s.audit(r, a, "user.apikey.revoked", r.PathValue("id"), "")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
