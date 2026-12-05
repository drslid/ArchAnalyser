package store

import (
	"strings"
	"time"

	"archanalyser/internal/secret"
)

// Roles.
const (
	RoleAdmin     = "admin"
	RoleArchitect = "architect"
	RoleReader    = "reader"
	RoleSupport   = "support"
)

// ValidRole reports whether r is a known role.
func ValidRole(r string) bool {
	return r == RoleAdmin || r == RoleArchitect || r == RoleReader || r == RoleSupport
}

// User is an account. Secrets never leave the server.
type User struct {
	ID           string `json:"id"`
	Email        string `json:"email"`
	Name         string `json:"name"`
	Role         string `json:"role"`
	PasswordHash string `json:"-"`
	TOTPSecret   string `json:"-"`
	TOTPEnabled  bool   `json:"mfa"`
	Lang         string `json:"lang"`
	Theme        string `json:"theme"`
	Disabled     bool   `json:"disabled"`
	FailedLogins int    `json:"-"`
	LockedUntil  string `json:"-"`
	NotifyScans  bool   `json:"notifyScans"`
	CreatedAt    string `json:"createdAt"`
	LastLogin    string `json:"lastLogin"`
	Pending      bool   `json:"pending"` // invited, no password yet
	// last use of the interface, of the REST API with a key and of the MCP server (to 5 minutes)
	LastWeb string `json:"lastWeb"`
	LastAPI string `json:"lastApi"`
	LastMCP string `json:"lastMcp"`
}

const userCols = `id, email, name, role, password_hash, totp_secret, totp_enabled, lang, theme, disabled, failed_logins, locked_until, notify_scans, created_at, last_login, last_web, last_api, last_mcp`

func scanUser(row interface{ Scan(...any) error }) (*User, error) {
	u := &User{}
	err := row.Scan(&u.ID, &u.Email, &u.Name, &u.Role, &u.PasswordHash, &u.TOTPSecret, &u.TOTPEnabled, &u.Lang, &u.Theme,
		&u.Disabled, &u.FailedLogins, &u.LockedUntil, &u.NotifyScans, &u.CreatedAt, &u.LastLogin, &u.LastWeb, &u.LastAPI, &u.LastMCP)
	if err != nil {
		return nil, notFound(err)
	}
	u.Pending = u.PasswordHash == ""
	return u, nil
}

// CountUsers returns the number of accounts.
func (s *Store) CountUsers() (int, error) {
	var n int
	err := s.DB.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&n)
	return n, err
}

// CreateUser inserts an account.
func (s *Store) CreateUser(u *User) error {
	u.ID, u.CreatedAt = NewID(), Now()
	u.Email = strings.TrimSpace(strings.ToLower(u.Email))
	_, err := s.DB.Exec(`INSERT INTO users (id, email, name, role, password_hash, lang, notify_scans, created_at) VALUES (?, ?, ?, ?, ?, ?, 1, ?)`,
		u.ID, u.Email, u.Name, u.Role, u.PasswordHash, u.Lang, u.CreatedAt)
	return err
}

// GetUser loads an account by ID.
func (s *Store) GetUser(id string) (*User, error) {
	return scanUser(s.DB.QueryRow(`SELECT `+userCols+` FROM users WHERE id = ?`, id))
}

// GetUserByEmail loads an account by e-mail.
func (s *Store) GetUserByEmail(email string) (*User, error) {
	return scanUser(s.DB.QueryRow(`SELECT `+userCols+` FROM users WHERE email = ?`, strings.TrimSpace(strings.ToLower(email))))
}

// ListUsers returns every account.
func (s *Store) ListUsers() ([]*User, error) {
	rows, err := s.DB.Query(`SELECT ` + userCols + ` FROM users ORDER BY email`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*User
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// TouchUser records the use of a channel: web, api or mcp.
func (s *Store) TouchUser(id, channel string) error {
	col := map[string]string{"web": "last_web", "api": "last_api", "mcp": "last_mcp"}[channel]
	if col == "" {
		return nil
	}
	_, err := s.DB.Exec(`UPDATE users SET `+col+` = ? WHERE id = ?`, Now(), id)
	return err
}

// SpaceRef names a space.
type SpaceRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// UserSpaces maps each user to the spaces they are a member of.
func (s *Store) UserSpaces() (map[string][]SpaceRef, error) {
	rows, err := s.DB.Query(`SELECT m.user_id, s.id, s.name FROM space_members m JOIN spaces s ON s.id = m.space_id ORDER BY s.name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]SpaceRef{}
	for rows.Next() {
		var user string
		var sp SpaceRef
		if err := rows.Scan(&user, &sp.ID, &sp.Name); err != nil {
			return nil, err
		}
		out[user] = append(out[user], sp)
	}
	return out, rows.Err()
}

// SetUserSpaces makes the user a member of exactly these spaces.
func (s *Store) SetUserSpaces(userID string, spaceIDs []string) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM space_members WHERE user_id = ?`, userID); err != nil {
		return err
	}
	for _, id := range spaceIDs {
		if _, err := tx.Exec(`INSERT OR IGNORE INTO space_members (space_id, user_id) VALUES (?, ?)`, id, userID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// CountAdmins counts enabled administrators.
func (s *Store) CountAdmins() (int, error) {
	var n int
	err := s.DB.QueryRow(`SELECT COUNT(*) FROM users WHERE role = 'admin' AND disabled = 0`).Scan(&n)
	return n, err
}

// UpdateUserAdmin changes the fields an administrator may edit.
func (s *Store) UpdateUserAdmin(id, name, role string, disabled bool) error {
	_, err := s.DB.Exec(`UPDATE users SET name = ?, role = ?, disabled = ? WHERE id = ?`, name, role, disabled, id)
	return err
}

// UpdateProfile changes the fields a user may edit on their own account.
func (s *Store) UpdateProfile(id, name, lang, theme string, notify bool) error {
	_, err := s.DB.Exec(`UPDATE users SET name = ?, lang = ?, theme = ?, notify_scans = ? WHERE id = ?`, name, lang, theme, notify, id)
	return err
}

// SetPassword stores a new password hash and clears the lockout.
func (s *Store) SetPassword(id, hash string) error {
	_, err := s.DB.Exec(`UPDATE users SET password_hash = ?, failed_logins = 0, locked_until = '' WHERE id = ?`, hash, id)
	return err
}

// EnableTOTP enables MFA only if it is still disabled and the password did not change meanwhile.
func (s *Store) EnableTOTP(id, sealedSecret, passwordHash string) (bool, error) {
	res, err := s.DB.Exec(`UPDATE users SET totp_secret = ?, totp_enabled = 1 WHERE id = ? AND totp_enabled = 0 AND password_hash = ?`, sealedSecret, id, passwordHash)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n == 1, nil
}

// DisableTOTP removes MFA.
func (s *Store) DisableTOTP(id string) error {
	_, err := s.DB.Exec(`UPDATE users SET totp_secret = '', totp_enabled = 0 WHERE id = ?`, id)
	return err
}

// LoginFailed counts a failed attempt and locks the account after max failures.
func (s *Store) LoginFailed(id string, max int, lock time.Duration) error {
	_, err := s.DB.Exec(`UPDATE users SET
		locked_until = CASE WHEN failed_logins + 1 >= ? THEN ? ELSE locked_until END,
		failed_logins = CASE WHEN failed_logins + 1 >= ? THEN 0 ELSE failed_logins + 1 END WHERE id = ?`,
		max, time.Now().Add(lock).UTC().Format(time.RFC3339), max, id)
	return err
}

// LoginOK resets the failure counter.
func (s *Store) LoginOK(id string) error {
	_, err := s.DB.Exec(`UPDATE users SET failed_logins = 0, locked_until = '', last_login = ? WHERE id = ?`, Now(), id)
	return err
}

// UseTOTPStep records the 30-second period of an accepted code and tells whether it was still unused: a code
// (or an older one) cannot be accepted twice.
func (s *Store) UseTOTPStep(id string, step uint64) (bool, error) {
	res, err := s.DB.Exec(`UPDATE users SET totp_last_step = ? WHERE id = ? AND totp_last_step < ?`, int64(step), id, int64(step))
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

// DeleteUser removes an account (sessions, keys and memberships cascade).
func (s *Store) DeleteUser(id string) error {
	_, err := s.DB.Exec(`DELETE FROM users WHERE id = ?`, id)
	return err
}

// Session is a browser login.
type Session struct {
	UserID    string
	MFAOK     bool
	CSRF      string
	ExpiresAt time.Time
}

// CreateSession stores a session and returns its cookie value.
func (s *Store) CreateSession(userID string, mfaOK bool, ttl time.Duration, ip, ua string) (string, *Session, error) {
	token := secret.Token(32)
	sess := &Session{UserID: userID, MFAOK: mfaOK, CSRF: secret.Token(24), ExpiresAt: time.Now().Add(ttl).UTC()}
	if len(ua) > 300 {
		ua = ua[:300]
	}
	_, err := s.DB.Exec(`INSERT INTO sessions (id_hash, user_id, mfa_ok, csrf, created_at, expires_at, ip, user_agent) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		secret.Hash(token), userID, mfaOK, sess.CSRF, Now(), sess.ExpiresAt.Format(time.RFC3339), ip, ua)
	return token, sess, err
}

// GetSession loads a valid session from its cookie value.
func (s *Store) GetSession(token string) (*Session, error) {
	sess := &Session{}
	var exp string
	err := s.DB.QueryRow(`SELECT user_id, mfa_ok, csrf, expires_at FROM sessions WHERE id_hash = ?`, secret.Hash(token)).Scan(&sess.UserID, &sess.MFAOK, &sess.CSRF, &exp)
	if err != nil {
		return nil, notFound(err)
	}
	sess.ExpiresAt, _ = time.Parse(time.RFC3339, exp)
	if time.Now().After(sess.ExpiresAt) {
		s.DeleteSession(token)
		return nil, ErrNotFound
	}
	return sess, nil
}

// SessionMFAOK marks the second factor as verified.
func (s *Store) SessionMFAOK(token string) error {
	_, err := s.DB.Exec(`UPDATE sessions SET mfa_ok = 1 WHERE id_hash = ?`, secret.Hash(token))
	return err
}

// DeleteSession logs out.
func (s *Store) DeleteSession(token string) error {
	_, err := s.DB.Exec(`DELETE FROM sessions WHERE id_hash = ?`, secret.Hash(token))
	return err
}

// DeleteUserSessions logs a user out everywhere, except the given session.
func (s *Store) DeleteUserSessions(userID, keepToken string) error {
	_, err := s.DB.Exec(`DELETE FROM sessions WHERE user_id = ? AND id_hash != ?`, userID, secret.Hash(keepToken))
	return err
}

// Token kinds.
const (
	TokenSetup  = "setup"
	TokenInvite = "invite"
	TokenReset  = "reset"
)

// CreateToken stores a one-time token and returns its value.
func (s *Store) CreateToken(kind, userID string, ttl time.Duration) (string, error) {
	token := secret.Token(32)
	return token, s.SaveToken(kind, userID, token, ttl)
}

// SaveToken stores the hash of a token the caller chose (setup codes). A new token replaces the user's previous one of
// the same kind, and a setup token replaces every other.
func (s *Store) SaveToken(kind, userID, token string, ttl time.Duration) error {
	if kind == TokenSetup {
		if _, err := s.DB.Exec(`DELETE FROM tokens WHERE kind = ?`, kind); err != nil {
			return err
		}
	} else if userID != "" {
		if _, err := s.DB.Exec(`DELETE FROM tokens WHERE kind = ? AND user_id = ?`, kind, userID); err != nil {
			return err
		}
	}
	_, err := s.DB.Exec(`INSERT INTO tokens (hash, kind, user_id, expires_at) VALUES (?, ?, ?, ?)`,
		secret.Hash(token), kind, userID, time.Now().Add(ttl).UTC().Format(time.RFC3339))
	return err
}

// PeekToken checks a token without consuming it.
func (s *Store) PeekToken(kind, token string) (string, error) {
	var userID, exp string
	err := s.DB.QueryRow(`SELECT user_id, expires_at FROM tokens WHERE hash = ? AND kind = ?`, secret.Hash(token), kind).Scan(&userID, &exp)
	if err != nil {
		return "", notFound(err)
	}
	if t, _ := time.Parse(time.RFC3339, exp); time.Now().After(t) {
		return "", ErrNotFound
	}
	return userID, nil
}

// ConsumeToken checks and deletes a token.
func (s *Store) ConsumeToken(kind, token string) (string, error) {
	userID, err := s.PeekToken(kind, token)
	if err != nil {
		return "", err
	}
	res, err := s.DB.Exec(`DELETE FROM tokens WHERE hash = ?`, secret.Hash(token))
	if err != nil {
		return "", err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return "", ErrNotFound
	}
	return userID, nil
}

// APIKey is a personal key for the API, the MCP server and CI.
type APIKey struct {
	ID        string `json:"id"`
	UserID    string `json:"-"`
	Name      string `json:"name"`
	Prefix    string `json:"prefix"`
	CreatedAt string `json:"createdAt"`
	LastUsed  string `json:"lastUsed"`
	ExpiresAt string `json:"expiresAt"`
}

// CreateAPIKey stores a new key and returns its value (shown once).
func (s *Store) CreateAPIKey(userID, name string, ttl time.Duration) (string, *APIKey, error) {
	value := "aak_" + secret.Token(30)
	k := &APIKey{ID: NewID(), UserID: userID, Name: name, Prefix: value[:12], CreatedAt: Now()}
	if ttl > 0 {
		k.ExpiresAt = time.Now().Add(ttl).UTC().Format(time.RFC3339)
	}
	_, err := s.DB.Exec(`INSERT INTO api_keys (id, user_id, name, prefix, hash, created_at, expires_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		k.ID, userID, name, k.Prefix, secret.Hash(value), k.CreatedAt, k.ExpiresAt)
	return value, k, err
}

// ListAPIKeys lists the keys of a user.
func (s *Store) ListAPIKeys(userID string) ([]*APIKey, error) {
	rows, err := s.DB.Query(`SELECT id, user_id, name, prefix, created_at, last_used, expires_at FROM api_keys WHERE user_id = ? ORDER BY created_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*APIKey
	for rows.Next() {
		k := &APIKey{}
		if err := rows.Scan(&k.ID, &k.UserID, &k.Name, &k.Prefix, &k.CreatedAt, &k.LastUsed, &k.ExpiresAt); err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

// DeleteAPIKey revokes a key of a user.
func (s *Store) DeleteAPIKey(userID, id string) error {
	res, err := s.DB.Exec(`DELETE FROM api_keys WHERE id = ? AND user_id = ?`, id, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// UserByAPIKey resolves a key value to its user.
func (s *Store) UserByAPIKey(value string) (*User, error) {
	var id, userID, exp string
	err := s.DB.QueryRow(`SELECT id, user_id, expires_at FROM api_keys WHERE hash = ?`, secret.Hash(value)).Scan(&id, &userID, &exp)
	if err != nil {
		return nil, notFound(err)
	}
	if exp != "" {
		if t, _ := time.Parse(time.RFC3339, exp); time.Now().After(t) {
			return nil, ErrNotFound
		}
	}
	s.DB.Exec(`UPDATE api_keys SET last_used = ? WHERE id = ?`, Now(), id)
	return s.GetUser(userID)
}

// PurgeExpired removes expired sessions and tokens.
func (s *Store) PurgeExpired() {
	now := Now()
	s.DB.Exec(`DELETE FROM sessions WHERE expires_at < ?`, now)
	s.DB.Exec(`DELETE FROM tokens WHERE expires_at < ?`, now)
}
