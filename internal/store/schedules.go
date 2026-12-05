package store

import (
	"encoding/json"
	"time"
)

// OriginSchedule marks the scans started by a schedule.
const OriginSchedule = "schedule"

// Schedule starts the scans of a project automatically and e-mails what changed.
type Schedule struct {
	ProjectID   string   `json:"projectId"`
	Freq        string   `json:"freq"`    // daily | weekly
	Weekday     int      `json:"weekday"` // 0 Sunday … 6 Saturday (weekly)
	Hour        int      `json:"hour"`    // 0-23 in TZ
	TZ          string   `json:"tz"`
	Recipients  []string `json:"recipients"` // user IDs
	OnlyChanges bool     `json:"onlyChanges"`
	CreatedBy   string   `json:"createdBy"` // scans run on behalf of this user
	NextAt      string   `json:"nextAt"`
	LastAt      string   `json:"lastAt"`
	LastScan    string   `json:"lastScan"`
}

const scheduleCols = `project_id, freq, weekday, hour, tz, recipients, only_changes, created_by, next_at, last_at, last_scan`

func scanSchedule(row interface{ Scan(...any) error }) (*Schedule, error) {
	sc := &Schedule{}
	var rec string
	if err := row.Scan(&sc.ProjectID, &sc.Freq, &sc.Weekday, &sc.Hour, &sc.TZ, &rec, &sc.OnlyChanges, &sc.CreatedBy, &sc.NextAt, &sc.LastAt, &sc.LastScan); err != nil {
		return nil, notFound(err)
	}
	json.Unmarshal([]byte(rec), &sc.Recipients)
	if sc.Recipients == nil {
		sc.Recipients = []string{}
	}
	return sc, nil
}

// GetSchedule returns the schedule of a project.
func (s *Store) GetSchedule(projectID string) (*Schedule, error) {
	return scanSchedule(s.DB.QueryRow(`SELECT `+scheduleCols+` FROM schedules WHERE project_id = ?`, projectID))
}

// SaveSchedule creates or replaces the schedule of a project (the last run is kept).
func (s *Store) SaveSchedule(sc *Schedule) error {
	rec, _ := json.Marshal(sc.Recipients)
	_, err := s.DB.Exec(`INSERT INTO schedules (`+scheduleCols+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, '', '')
		ON CONFLICT(project_id) DO UPDATE SET freq = excluded.freq, weekday = excluded.weekday, hour = excluded.hour, tz = excluded.tz,
		recipients = excluded.recipients, only_changes = excluded.only_changes, created_by = excluded.created_by, next_at = excluded.next_at`,
		sc.ProjectID, sc.Freq, sc.Weekday, sc.Hour, sc.TZ, string(rec), sc.OnlyChanges, sc.CreatedBy, sc.NextAt)
	return err
}

// DeleteSchedule stops the automatic scans of a project.
func (s *Store) DeleteSchedule(projectID string) error {
	_, err := s.DB.Exec(`DELETE FROM schedules WHERE project_id = ?`, projectID)
	return err
}

// DueSchedules lists the schedules whose next run has come.
func (s *Store) DueSchedules(now time.Time) ([]*Schedule, error) {
	rows, err := s.DB.Query(`SELECT `+scheduleCols+` FROM schedules WHERE next_at <= ? ORDER BY next_at`, now.UTC().Format(time.RFC3339))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Schedule
	for rows.Next() {
		sc, err := scanSchedule(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, sc)
	}
	return out, rows.Err()
}

// AdvanceSchedule moves a due schedule to its next run. It reports false when the run was
// already taken (the next run is no longer the one read).
func (s *Store) AdvanceSchedule(projectID, from, next string) (bool, error) {
	res, err := s.DB.Exec(`UPDATE schedules SET next_at = ? WHERE project_id = ? AND next_at = ?`, next, projectID, from)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

// ScheduleStarted records the scan started by a schedule.
func (s *Store) ScheduleStarted(projectID, scanID string) error {
	_, err := s.DB.Exec(`UPDATE schedules SET last_at = ?, last_scan = ? WHERE project_id = ?`, Now(), scanID, projectID)
	return err
}

// NextRun returns the first run strictly after `after`: every day at hour:00 in tz, or every week
// on weekday at hour:00. Unknown time zones count as UTC.
func NextRun(freq string, weekday, hour int, tz string, after time.Time) time.Time {
	loc, err := time.LoadLocation(tz)
	if err != nil {
		loc = time.UTC
	}
	t := after.In(loc)
	next := time.Date(t.Year(), t.Month(), t.Day(), hour, 0, 0, 0, loc)
	for i := 0; i < 9 && (!next.After(t) || (freq == "weekly" && int(next.Weekday()) != weekday)); i++ {
		next = time.Date(next.Year(), next.Month(), next.Day()+1, hour, 0, 0, 0, loc)
	}
	return next.UTC()
}
