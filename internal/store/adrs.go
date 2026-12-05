package store

import "encoding/json"

// ADR statuses.
var ADRStatuses = []string{"proposed", "accepted", "rejected", "deprecated", "superseded"}

// ADR is an architecture decision record: a decision people took about a project, with its
// context and consequences, linked to the resources it concerns.
type ADR struct {
	ID           string   `json:"id"`
	ProjectID    string   `json:"projectId"`
	Number       int      `json:"number"` // per project, never reused
	Title        string   `json:"title"`
	Status       string   `json:"status"`
	DecidedOn    string   `json:"decidedOn"` // YYYY-MM-DD or empty
	Context      string   `json:"context"`
	Decision     string   `json:"decision"`
	Consequences string   `json:"consequences"`
	SupersededBy string   `json:"supersededBy"` // ID of another record of the project, or empty
	ResourceIDs  []string `json:"resourceIds"`
	CreatedBy    string   `json:"createdBy"` // user ID
	CreatedAt    string   `json:"createdAt"`
	UpdatedAt    string   `json:"updatedAt"`
}

const adrCols = `id, project_id, number, title, status, decided_on, context, decision, consequences, COALESCE(superseded_by, ''), resource_ids, created_by, created_at, updated_at`

func scanADR(row interface{ Scan(...any) error }) (*ADR, error) {
	a := &ADR{}
	var res string
	if err := row.Scan(&a.ID, &a.ProjectID, &a.Number, &a.Title, &a.Status, &a.DecidedOn, &a.Context, &a.Decision, &a.Consequences, &a.SupersededBy, &res, &a.CreatedBy, &a.CreatedAt, &a.UpdatedAt); err != nil {
		return nil, notFound(err)
	}
	json.Unmarshal([]byte(res), &a.ResourceIDs)
	if a.ResourceIDs == nil {
		a.ResourceIDs = []string{}
	}
	return a, nil
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// CreateADR stores a record and gives it its ID, its number in the project and its dates.
func (s *Store) CreateADR(a *ADR) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// a counter, not MAX+1: the number of a deleted record is never given again
	if _, err := tx.Exec(`UPDATE projects SET adr_seq = adr_seq + 1 WHERE id = ?`, a.ProjectID); err != nil {
		return err
	}
	if err := tx.QueryRow(`SELECT adr_seq FROM projects WHERE id = ?`, a.ProjectID).Scan(&a.Number); err != nil {
		return notFound(err)
	}
	a.ID, a.CreatedAt = NewID(), Now()
	a.UpdatedAt = a.CreatedAt
	res, _ := json.Marshal(nonNil(a.ResourceIDs))
	if _, err := tx.Exec(`INSERT INTO adrs (id, project_id, number, title, status, decided_on, context, decision, consequences, superseded_by, resource_ids, created_by, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		a.ID, a.ProjectID, a.Number, a.Title, a.Status, a.DecidedOn, a.Context, a.Decision, a.Consequences, nullable(a.SupersededBy), string(res), a.CreatedBy, a.CreatedAt, a.UpdatedAt); err != nil {
		return err
	}
	return tx.Commit()
}

func nonNil(v []string) []string {
	if v == nil {
		return []string{}
	}
	return v
}

// GetADR returns one record.
func (s *Store) GetADR(id string) (*ADR, error) {
	return scanADR(s.DB.QueryRow(`SELECT `+adrCols+` FROM adrs WHERE id = ?`, id))
}

// ListADRs lists the records of a project by number; resource (when not empty) keeps the ones
// linked to that resource.
func (s *Store) ListADRs(projectID, resource string) ([]*ADR, error) {
	q := `SELECT ` + adrCols + ` FROM adrs WHERE project_id = ?`
	args := []any{projectID}
	if resource != "" {
		q += ` AND EXISTS (SELECT 1 FROM json_each(adrs.resource_ids) WHERE value = ?)`
		args = append(args, resource)
	}
	rows, err := s.DB.Query(q+` ORDER BY number`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*ADR{}
	for rows.Next() {
		a, err := scanADR(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// UpdateADR replaces the content of a record; its number, project, author and creation date stay.
func (s *Store) UpdateADR(a *ADR) error {
	res, _ := json.Marshal(nonNil(a.ResourceIDs))
	a.UpdatedAt = Now()
	r, err := s.DB.Exec(`UPDATE adrs SET title = ?, status = ?, decided_on = ?, context = ?, decision = ?, consequences = ?, superseded_by = ?, resource_ids = ?, updated_at = ? WHERE id = ?`,
		a.Title, a.Status, a.DecidedOn, a.Context, a.Decision, a.Consequences, nullable(a.SupersededBy), string(res), a.UpdatedAt, a.ID)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteADR removes a record; the records it superseded stay, without the link.
func (s *Store) DeleteADR(id string) error {
	r, err := s.DB.Exec(`DELETE FROM adrs WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}
