package store

import (
	"encoding/json"
	"strings"
	"time"

	"archanalyser/internal/secret"
)

// Scan statuses.
const (
	ScanQueued  = "queued"
	ScanRunning = "running"
	ScanDone    = "done"
	ScanFailed  = "failed"
)

// Scan is one analysis run of a project.
type Scan struct {
	ID           string          `json:"id"`
	ProjectID    string          `json:"projectId"`
	ConnectionID string          `json:"connectionId"`
	Status       string          `json:"status"`
	Progress     json.RawMessage `json:"progress"`
	StartedBy    string          `json:"startedBy"`
	CreatedAt    string          `json:"createdAt"`
	StartedAt    string          `json:"startedAt"`
	FinishedAt   string          `json:"finishedAt"`
	Error        string          `json:"error"`
	Summary      json.RawMessage `json:"summary"`
	// Origin is "schedule" for the scans started by a schedule, empty when started by hand.
	Origin string `json:"origin,omitempty"`
}

const scanCols = `id, project_id, connection_id, status, progress, started_by, created_at, started_at, finished_at, error, summary, origin`

func scanScan(row interface{ Scan(...any) error }) (*Scan, error) {
	sc := &Scan{}
	var progress, summary string
	if err := row.Scan(&sc.ID, &sc.ProjectID, &sc.ConnectionID, &sc.Status, &progress, &sc.StartedBy, &sc.CreatedAt, &sc.StartedAt, &sc.FinishedAt, &sc.Error, &summary, &sc.Origin); err != nil {
		return nil, notFound(err)
	}
	sc.Progress, sc.Summary = json.RawMessage(progress), json.RawMessage(summary)
	return sc, nil
}

// CreateScan queues a scan.
func (s *Store) CreateScan(sc *Scan) error {
	sc.ID, sc.CreatedAt, sc.Status = NewID(), Now(), ScanQueued
	sc.Progress, sc.Summary = json.RawMessage(`{}`), json.RawMessage(`{}`)
	_, err := s.DB.Exec(`INSERT INTO scans (id, project_id, connection_id, status, started_by, created_at, origin) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		sc.ID, sc.ProjectID, sc.ConnectionID, sc.Status, sc.StartedBy, sc.CreatedAt, sc.Origin)
	return err
}

// GetScan loads a scan.
func (s *Store) GetScan(id string) (*Scan, error) {
	return scanScan(s.DB.QueryRow(`SELECT `+scanCols+` FROM scans WHERE id = ?`, id))
}

// ListScans lists the scans of a project, newest first.
func (s *Store) ListScans(projectID string, limit int) ([]*Scan, error) {
	rows, err := s.DB.Query(`SELECT `+scanCols+` FROM scans WHERE project_id = ? ORDER BY created_at DESC, rowid DESC LIMIT ?`, projectID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Scan{}
	for rows.Next() {
		sc, err := scanScan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, sc)
	}
	return out, rows.Err()
}

// LastScan returns the newest scan of a project.
func (s *Store) LastScan(projectID string) (*Scan, error) {
	return scanScan(s.DB.QueryRow(`SELECT `+scanCols+` FROM scans WHERE project_id = ? ORDER BY created_at DESC, rowid DESC LIMIT 1`, projectID))
}

// LastDoneScan returns the newest successful scan of a project.
func (s *Store) LastDoneScan(projectID string) (*Scan, error) {
	return scanScan(s.DB.QueryRow(`SELECT `+scanCols+` FROM scans WHERE project_id = ? AND status = 'done' ORDER BY created_at DESC, rowid DESC LIMIT 1`, projectID))
}

// ActiveScan returns the queued or running scan of a project, if any.
func (s *Store) ActiveScan(projectID string) (*Scan, error) {
	return scanScan(s.DB.QueryRow(`SELECT `+scanCols+` FROM scans WHERE project_id = ? AND status IN ('queued', 'running') LIMIT 1`, projectID))
}

// ScanStarted marks a scan as running.
func (s *Store) ScanStarted(id string) error {
	_, err := s.DB.Exec(`UPDATE scans SET status = 'running', started_at = ? WHERE id = ?`, Now(), id)
	return err
}

// ScanProgress stores the progress of a running scan.
func (s *Store) ScanProgress(id string, progress any) error {
	b, _ := json.Marshal(progress)
	_, err := s.DB.Exec(`UPDATE scans SET progress = ? WHERE id = ? AND status = 'running'`, string(b), id)
	return err
}

// ScanFinished records the outcome of a scan.
func (s *Store) ScanFinished(id, status, errMsg string, summary any) error {
	b, _ := json.Marshal(summary)
	if summary == nil {
		b = []byte(`{}`)
	}
	_, err := s.DB.Exec(`UPDATE scans SET status = ?, error = ?, summary = ?, finished_at = ? WHERE id = ?`, status, errMsg, string(b), Now(), id)
	return err
}

// FailInterrupted fails the scans left running by a previous process.
func (s *Store) FailInterrupted() ([]string, error) {
	rows, err := s.DB.Query(`SELECT id FROM scans WHERE status IN ('queued', 'running')`)
	if err != nil {
		return nil, err
	}
	var ids []string
	for rows.Next() {
		var id string
		rows.Scan(&id)
		ids = append(ids, id)
	}
	rows.Close()
	_, err = s.DB.Exec(`UPDATE scans SET status = 'failed', error = 'interrupted by a server restart', finished_at = ? WHERE status IN ('queued', 'running')`, Now())
	return ids, err
}

// DeleteScan removes a scan row.
func (s *Store) DeleteScan(id string) error {
	_, err := s.DB.Exec(`DELETE FROM scans WHERE id = ?`, id)
	return err
}

// ScansBefore lists finished scans older than the given time, keeping the newest of each project.
func (s *Store) ScansBefore(t time.Time) ([]string, error) {
	rows, err := s.DB.Query(`SELECT id FROM scans s WHERE created_at < ? AND status IN ('done', 'failed')
		AND id != COALESCE((SELECT id FROM scans l WHERE l.project_id = s.project_id AND l.status = 'done' ORDER BY created_at DESC, rowid DESC LIMIT 1), '')`,
		t.UTC().Format(time.RFC3339))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		rows.Scan(&id)
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// RecentScans lists the newest scans of the given spaces.
func (s *Store) RecentScans(spaceIDs []string, limit int) ([]*Scan, error) {
	if len(spaceIDs) == 0 {
		return []*Scan{}, nil
	}
	args := []any{}
	for _, id := range spaceIDs {
		args = append(args, id)
	}
	args = append(args, limit)
	rows, err := s.DB.Query(`SELECT `+scanCols+` FROM scans WHERE project_id IN (SELECT id FROM projects WHERE space_id IN (?`+
		strings.Repeat(",?", len(spaceIDs)-1)+`)) ORDER BY created_at DESC, rowid DESC LIMIT ?`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Scan{}
	for rows.Next() {
		sc, err := scanScan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, sc)
	}
	return out, rows.Err()
}

// GetLayout returns the saved positions and notes of a view.
func (s *Store) GetLayout(projectID, viewKey string) (json.RawMessage, error) {
	var data string
	if err := s.DB.QueryRow(`SELECT data FROM layouts WHERE project_id = ? AND view_key = ?`, projectID, viewKey).Scan(&data); err != nil {
		return nil, notFound(err)
	}
	return json.RawMessage(data), nil
}

// SaveLayout stores the positions and notes of a view.
func (s *Store) SaveLayout(projectID, viewKey string, data json.RawMessage, userID string) error {
	_, err := s.DB.Exec(`INSERT INTO layouts (project_id, view_key, data, updated_by, updated_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (project_id, view_key) DO UPDATE SET data = excluded.data, updated_by = excluded.updated_by, updated_at = excluded.updated_at`,
		projectID, viewKey, string(data), userID, Now())
	return err
}

// Share is a read-only link to a view of a scan.
type Share struct {
	ID        string          `json:"id"`
	ScanID    string          `json:"scanId"`
	View      json.RawMessage `json:"view"`
	Lang      string          `json:"lang"`
	CreatedBy string          `json:"createdBy"`
	CreatedAt string          `json:"createdAt"`
	ExpiresAt string          `json:"expiresAt"`
	Revoked   bool            `json:"revoked"`
	Views     int             `json:"views"`
}

const shareCols = `id, scan_id, view, lang, created_by, created_at, expires_at, revoked, views`

func scanShare(row interface{ Scan(...any) error }) (*Share, error) {
	sh := &Share{}
	var view string
	if err := row.Scan(&sh.ID, &sh.ScanID, &view, &sh.Lang, &sh.CreatedBy, &sh.CreatedAt, &sh.ExpiresAt, &sh.Revoked, &sh.Views); err != nil {
		return nil, notFound(err)
	}
	sh.View = json.RawMessage(view)
	return sh, nil
}

// CreateShare stores a share link and returns its token.
func (s *Store) CreateShare(sh *Share, ttl time.Duration) (string, error) {
	token := secret.Token(24)
	sh.ID, sh.CreatedAt = NewID(), Now()
	sh.ExpiresAt = time.Now().Add(ttl).UTC().Format(time.RFC3339)
	if len(sh.View) == 0 {
		sh.View = json.RawMessage(`{}`)
	}
	_, err := s.DB.Exec(`INSERT INTO shares (id, hash, scan_id, view, lang, created_by, created_at, expires_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		sh.ID, secret.Hash(token), sh.ScanID, string(sh.View), sh.Lang, sh.CreatedBy, sh.CreatedAt, sh.ExpiresAt)
	return token, err
}

// ShareByToken resolves a valid share link and counts the view.
func (s *Store) ShareByToken(token string) (*Share, error) {
	sh, err := scanShare(s.DB.QueryRow(`SELECT `+shareCols+` FROM shares WHERE hash = ?`, secret.Hash(token)))
	if err != nil {
		return nil, err
	}
	if t, _ := time.Parse(time.RFC3339, sh.ExpiresAt); sh.Revoked || time.Now().After(t) {
		return nil, ErrNotFound
	}
	s.DB.Exec(`UPDATE shares SET views = views + 1 WHERE id = ?`, sh.ID)
	return sh, nil
}

// ListShares lists the share links of a scan's project.
func (s *Store) ListShares(projectID string) ([]*Share, error) {
	rows, err := s.DB.Query(`SELECT `+shareCols+` FROM shares WHERE scan_id IN (SELECT id FROM scans WHERE project_id = ?) ORDER BY created_at DESC`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Share{}
	for rows.Next() {
		sh, err := scanShare(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, sh)
	}
	return out, rows.Err()
}

// GetShare loads a share by ID.
func (s *Store) GetShare(id string) (*Share, error) {
	return scanShare(s.DB.QueryRow(`SELECT `+shareCols+` FROM shares WHERE id = ?`, id))
}

// RevokeShare disables a share link.
func (s *Store) RevokeShare(id string) error {
	_, err := s.DB.Exec(`UPDATE shares SET revoked = 1 WHERE id = ?`, id)
	return err
}

// ActiveShares returns the IDs of the share links that still work.
func (s *Store) ActiveShares() (map[string]bool, error) {
	rows, err := s.DB.Query(`SELECT id FROM shares WHERE revoked = 0 AND expires_at > ?`, time.Now().UTC().Format(time.RFC3339))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids[id] = true
	}
	return ids, rows.Err()
}

// AuditEntry is one line of the audit log.
type AuditEntry struct {
	ID     int64  `json:"id"`
	At     string `json:"at"`
	UserID string `json:"userId"`
	Email  string `json:"email"`
	Action string `json:"action"`
	Target string `json:"target"`
	Detail string `json:"detail"`
	IP     string `json:"ip"`
	// Name and Role are those of the account today (empty for system entries and deleted accounts).
	Name string `json:"name,omitempty"`
	Role string `json:"role,omitempty"`
}

// Audit appends to the audit log.
func (s *Store) Audit(e AuditEntry) {
	if len(e.Detail) > 2000 {
		e.Detail = e.Detail[:2000]
	}
	s.DB.Exec(`INSERT INTO audit (at, user_id, email, action, target, detail, ip) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		Now(), e.UserID, e.Email, e.Action, e.Target, e.Detail, e.IP)
}

// AuditFilter narrows the audit log.
type AuditFilter struct {
	Query  string
	Action string // prefix: "user." or a whole action
	UserID string
	Role   string
	From   string
	To     string
	Limit  int
	Offset int
}

// ListAudit searches the audit log, newest first.
func (s *Store) ListAudit(f AuditFilter) ([]*AuditEntry, int, error) {
	where := []string{"1 = 1"}
	args := []any{}
	if f.Query != "" {
		where = append(where, "(a.email LIKE ? OR a.target LIKE ? OR a.detail LIKE ? OR a.action LIKE ? OR u.name LIKE ?)")
		q := "%" + f.Query + "%"
		args = append(args, q, q, q, q, q)
	}
	if f.Action != "" {
		where = append(where, "a.action LIKE ?")
		args = append(args, f.Action+"%")
	}
	if f.UserID != "" {
		where = append(where, "a.user_id = ?")
		args = append(args, f.UserID)
	}
	if f.Role != "" {
		where = append(where, "u.role = ?")
		args = append(args, f.Role)
	}
	if f.From != "" {
		where = append(where, "a.at >= ?")
		args = append(args, f.From)
	}
	if f.To != "" {
		where = append(where, "a.at <= ?")
		args = append(args, f.To)
	}
	from := ` FROM audit a LEFT JOIN users u ON u.id = a.user_id WHERE ` + strings.Join(where, " AND ")
	var total int
	if err := s.DB.QueryRow(`SELECT COUNT(*)`+from, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	if f.Limit <= 0 || f.Limit > 10000 {
		f.Limit = 100
	}
	rows, err := s.DB.Query(`SELECT a.id, a.at, a.user_id, a.email, a.action, a.target, a.detail, a.ip, COALESCE(u.name, ''), COALESCE(u.role, '')`+from+` ORDER BY a.id DESC LIMIT ? OFFSET ?`,
		append(args, f.Limit, f.Offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []*AuditEntry{}
	for rows.Next() {
		e := &AuditEntry{}
		if err := rows.Scan(&e.ID, &e.At, &e.UserID, &e.Email, &e.Action, &e.Target, &e.Detail, &e.IP, &e.Name, &e.Role); err != nil {
			return nil, 0, err
		}
		out = append(out, e)
	}
	return out, total, rows.Err()
}

// AuditUser is an account that appears in the audit log.
type AuditUser struct {
	ID    string `json:"id"`
	Email string `json:"email"`
	Name  string `json:"name"`
}

// AuditFacets lists the actions and the accounts present in the audit log.
func (s *Store) AuditFacets() ([]string, []AuditUser, error) {
	actions := []string{}
	rows, err := s.DB.Query(`SELECT DISTINCT action FROM audit ORDER BY action`)
	if err != nil {
		return nil, nil, err
	}
	for rows.Next() {
		var a string
		if err := rows.Scan(&a); err != nil {
			rows.Close()
			return nil, nil, err
		}
		actions = append(actions, a)
	}
	rows.Close()
	users := []AuditUser{}
	rows, err = s.DB.Query(`SELECT a.user_id, MAX(a.email), COALESCE(MAX(u.name), '') FROM audit a LEFT JOIN users u ON u.id = a.user_id
		WHERE a.user_id != '' GROUP BY a.user_id ORDER BY MAX(a.email)`)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var u AuditUser
		if err := rows.Scan(&u.ID, &u.Email, &u.Name); err != nil {
			return nil, nil, err
		}
		users = append(users, u)
	}
	return actions, users, rows.Err()
}

// PurgeAudit deletes entries older than t.
func (s *Store) PurgeAudit(t time.Time) (int64, error) {
	res, err := s.DB.Exec(`DELETE FROM audit WHERE at < ?`, t.UTC().Format(time.RFC3339))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// GetSetting decodes a setting into v; it reports whether the key exists.
func (s *Store) GetSetting(key string, v any) (bool, error) {
	var raw string
	if err := s.DB.QueryRow(`SELECT value FROM settings WHERE key = ?`, key).Scan(&raw); err != nil {
		if notFound(err) == ErrNotFound {
			return false, nil
		}
		return false, err
	}
	return true, json.Unmarshal([]byte(raw), v)
}

// SetSetting stores a setting as JSON.
func (s *Store) SetSetting(key string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = s.DB.Exec(`INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value`, key, string(b))
	return err
}

// AIUsage is one call to an AI provider.
type AIUsage struct {
	At           string `json:"at"`
	UserID       string `json:"userId"`
	Provider     string `json:"provider"`
	Model        string `json:"model"`
	InputTokens  int    `json:"inputTokens"`
	OutputTokens int    `json:"outputTokens"`
	Purpose      string `json:"purpose"`
}

// AddAIUsage records token usage.
func (s *Store) AddAIUsage(u AIUsage) {
	s.DB.Exec(`INSERT INTO ai_usage (at, user_id, provider, model, input_tokens, output_tokens, purpose) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		Now(), u.UserID, u.Provider, u.Model, u.InputTokens, u.OutputTokens, u.Purpose)
}

// AIUsageRow aggregates usage per month, provider and model.
type AIUsageRow struct {
	Month        string `json:"month"`
	Provider     string `json:"provider"`
	Model        string `json:"model"`
	Calls        int    `json:"calls"`
	InputTokens  int    `json:"inputTokens"`
	OutputTokens int    `json:"outputTokens"`
}

// AIUsageSummary returns the usage of the last 12 months.
func (s *Store) AIUsageSummary() ([]*AIUsageRow, error) {
	rows, err := s.DB.Query(`SELECT substr(at, 1, 7) AS m, provider, model, COUNT(*), SUM(input_tokens), SUM(output_tokens) FROM ai_usage
		WHERE at >= ? GROUP BY m, provider, model ORDER BY m DESC, provider, model`, time.Now().AddDate(-1, 0, 0).UTC().Format(time.RFC3339))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*AIUsageRow{}
	for rows.Next() {
		r := &AIUsageRow{}
		if err := rows.Scan(&r.Month, &r.Provider, &r.Model, &r.Calls, &r.InputTokens, &r.OutputTokens); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
