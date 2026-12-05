package store

// CostReport returns the last cost report of a project, as JSON.
func (s *Store) CostReport(projectID string) (string, error) {
	var data string
	err := s.DB.QueryRow(`SELECT data FROM cost_reports WHERE project_id = ?`, projectID).Scan(&data)
	return data, notFound(err)
}

// SaveCostReport replaces the cost report of a project.
func (s *Store) SaveCostReport(projectID, data string) error {
	_, err := s.DB.Exec(`INSERT INTO cost_reports (project_id, fetched_at, data) VALUES (?, ?, ?)
		ON CONFLICT(project_id) DO UPDATE SET fetched_at = excluded.fetched_at, data = excluded.data`, projectID, Now(), data)
	return err
}
