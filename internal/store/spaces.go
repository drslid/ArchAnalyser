package store

import (
	"encoding/json"
	"strings"
)

// Space groups projects, connections and members (a team or an entity).
type Space struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	CreatedBy   string `json:"createdBy"`
	CreatedAt   string `json:"createdAt"`
	Projects    int    `json:"projects"`
	Members     int    `json:"members"`
}

// CreateSpace inserts a space and adds its creator as member.
func (s *Store) CreateSpace(sp *Space) error {
	sp.ID, sp.CreatedAt = NewID(), Now()
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`INSERT INTO spaces (id, name, description, created_by, created_at) VALUES (?, ?, ?, ?, ?)`,
		sp.ID, sp.Name, sp.Description, sp.CreatedBy, sp.CreatedAt); err != nil {
		return err
	}
	if sp.CreatedBy != "" {
		if _, err := tx.Exec(`INSERT INTO space_members (space_id, user_id) VALUES (?, ?)`, sp.ID, sp.CreatedBy); err != nil {
			return err
		}
	}
	return tx.Commit()
}

const spaceCols = `s.id, s.name, s.description, s.created_by, s.created_at,
	(SELECT COUNT(*) FROM projects p WHERE p.space_id = s.id), (SELECT COUNT(*) FROM space_members m WHERE m.space_id = s.id)`

func scanSpace(row interface{ Scan(...any) error }) (*Space, error) {
	sp := &Space{}
	if err := row.Scan(&sp.ID, &sp.Name, &sp.Description, &sp.CreatedBy, &sp.CreatedAt, &sp.Projects, &sp.Members); err != nil {
		return nil, notFound(err)
	}
	return sp, nil
}

// ListSpaces returns all spaces (all=true) or those the user belongs to.
func (s *Store) ListSpaces(userID string, all bool) ([]*Space, error) {
	q := `SELECT ` + spaceCols + ` FROM spaces s`
	args := []any{}
	if !all {
		q += ` WHERE s.id IN (SELECT space_id FROM space_members WHERE user_id = ?)`
		args = append(args, userID)
	}
	rows, err := s.DB.Query(q+` ORDER BY s.name COLLATE NOCASE`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Space
	for rows.Next() {
		sp, err := scanSpace(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, sp)
	}
	return out, rows.Err()
}

// GetSpace loads a space.
func (s *Store) GetSpace(id string) (*Space, error) {
	return scanSpace(s.DB.QueryRow(`SELECT `+spaceCols+` FROM spaces s WHERE s.id = ?`, id))
}

// UpdateSpace renames a space.
func (s *Store) UpdateSpace(id, name, description string) error {
	_, err := s.DB.Exec(`UPDATE spaces SET name = ?, description = ? WHERE id = ?`, name, description, id)
	return err
}

// DeleteSpace removes a space and everything in it.
func (s *Store) DeleteSpace(id string) error {
	_, err := s.DB.Exec(`DELETE FROM spaces WHERE id = ?`, id)
	return err
}

// Conventions returns the naming conventions of a space (JSON, "{}" when none).
func (s *Store) Conventions(spaceID string) (string, error) {
	var c string
	err := s.DB.QueryRow(`SELECT conventions FROM spaces WHERE id = ?`, spaceID).Scan(&c)
	return c, notFound(err)
}

// SetConventions saves the naming conventions of a space.
func (s *Store) SetConventions(spaceID, conventions string) error {
	_, err := s.DB.Exec(`UPDATE spaces SET conventions = ? WHERE id = ?`, conventions, spaceID)
	return err
}

// IsMember reports whether a user belongs to a space.
func (s *Store) IsMember(spaceID, userID string) bool {
	var n int
	s.DB.QueryRow(`SELECT COUNT(*) FROM space_members WHERE space_id = ? AND user_id = ?`, spaceID, userID).Scan(&n)
	return n > 0
}

// Members lists the users of a space.
func (s *Store) Members(spaceID string) ([]*User, error) {
	rows, err := s.DB.Query(`SELECT `+userCols+` FROM users WHERE id IN (SELECT user_id FROM space_members WHERE space_id = ?) ORDER BY email`, spaceID)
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

// AddMember adds a user to a space.
func (s *Store) AddMember(spaceID, userID string) error {
	_, err := s.DB.Exec(`INSERT OR IGNORE INTO space_members (space_id, user_id) VALUES (?, ?)`, spaceID, userID)
	return err
}

// RemoveMember removes a user from a space.
func (s *Store) RemoveMember(spaceID, userID string) error {
	_, err := s.DB.Exec(`DELETE FROM space_members WHERE space_id = ? AND user_id = ?`, spaceID, userID)
	return err
}

// Scope selects what a project shows from a scan.
type Scope struct {
	Kind     string `json:"kind"`               // all | program | entry | vpc | tag
	Program  string `json:"program,omitempty"`  // program name
	Env      string `json:"env,omitempty"`      // environment filter
	Entry    string `json:"entry,omitempty"`    // node ID of an entry point (domain, CloudFront, ALB)
	VPC      string `json:"vpc,omitempty"`      // node ID of a VPC
	TagKey   string `json:"tagKey,omitempty"`   // tag filter
	TagValue string `json:"tagValue,omitempty"` // tag filter
}

// Project is a scope of an AWS connection with its scan history.
type Project struct {
	ID           string   `json:"id"`
	SpaceID      string   `json:"spaceId"`
	ConnectionID string   `json:"connectionId"`
	Name         string   `json:"name"`
	Description  string   `json:"description"`
	Tags         []string `json:"tags"`
	Scope        Scope    `json:"scope"`
	Env          string   `json:"env"` // environment of the whole account, for resources without one
	CreatedBy    string   `json:"createdBy"`
	CreatedAt    string   `json:"createdAt"`
	Favorite     bool     `json:"favorite"`
	LastScan     *Scan    `json:"lastScan,omitempty"`
}

const projectCols = `id, space_id, connection_id, name, description, tags, scope, env, created_by, created_at`

func scanProject(row interface{ Scan(...any) error }) (*Project, error) {
	p := &Project{}
	var tags, scope string
	if err := row.Scan(&p.ID, &p.SpaceID, &p.ConnectionID, &p.Name, &p.Description, &tags, &scope, &p.Env, &p.CreatedBy, &p.CreatedAt); err != nil {
		return nil, notFound(err)
	}
	json.Unmarshal([]byte(tags), &p.Tags)
	json.Unmarshal([]byte(scope), &p.Scope)
	if p.Tags == nil {
		p.Tags = []string{}
	}
	if p.Scope.Kind == "" {
		p.Scope.Kind = "all"
	}
	return p, nil
}

func cleanTags(tags []string) string {
	seen := map[string]bool{}
	out := []string{}
	for _, t := range tags {
		t = strings.TrimSpace(t)
		if t != "" && !seen[strings.ToLower(t)] && len(out) < 20 {
			seen[strings.ToLower(t)] = true
			out = append(out, t)
		}
	}
	b, _ := json.Marshal(out)
	return string(b)
}

// CreateProject inserts a project.
func (s *Store) CreateProject(p *Project) error {
	p.ID, p.CreatedAt = NewID(), Now()
	scope, _ := json.Marshal(p.Scope)
	_, err := s.DB.Exec(`INSERT INTO projects (`+projectCols+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		p.ID, p.SpaceID, p.ConnectionID, p.Name, p.Description, cleanTags(p.Tags), string(scope), p.Env, p.CreatedBy, p.CreatedAt)
	return err
}

// UpdateProject saves the editable fields of a project.
func (s *Store) UpdateProject(p *Project) error {
	scope, _ := json.Marshal(p.Scope)
	_, err := s.DB.Exec(`UPDATE projects SET connection_id = ?, name = ?, description = ?, tags = ?, scope = ?, env = ? WHERE id = ?`,
		p.ConnectionID, p.Name, p.Description, cleanTags(p.Tags), string(scope), p.Env, p.ID)
	return err
}

// GetProject loads a project.
func (s *Store) GetProject(id string) (*Project, error) {
	return scanProject(s.DB.QueryRow(`SELECT `+projectCols+` FROM projects WHERE id = ?`, id))
}

// DeleteProject removes a project and its scans.
func (s *Store) DeleteProject(id string) error {
	_, err := s.DB.Exec(`DELETE FROM projects WHERE id = ?`, id)
	return err
}

// ListProjects lists the projects of the given spaces, flagged with the user's favourites and last scan.
func (s *Store) ListProjects(spaceIDs []string, userID string) ([]*Project, error) {
	if len(spaceIDs) == 0 {
		return []*Project{}, nil
	}
	args := []any{}
	for _, id := range spaceIDs {
		args = append(args, id)
	}
	rows, err := s.DB.Query(`SELECT `+projectCols+` FROM projects WHERE space_id IN (?`+strings.Repeat(",?", len(spaceIDs)-1)+`) ORDER BY name COLLATE NOCASE`, args...)
	if err != nil {
		return nil, err
	}
	var out []*Project
	for rows.Next() {
		p, err := scanProject(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, p)
	}
	rows.Close()
	favs := map[string]bool{}
	if frows, err := s.DB.Query(`SELECT project_id FROM favorites WHERE user_id = ?`, userID); err == nil {
		for frows.Next() {
			var id string
			frows.Scan(&id)
			favs[id] = true
		}
		frows.Close()
	}
	for _, p := range out {
		p.Favorite = favs[p.ID]
		if sc, err := s.LastScan(p.ID); err == nil {
			p.LastScan = sc
		}
	}
	return out, nil
}

// SetFavorite stars or unstars a project.
func (s *Store) SetFavorite(userID, projectID string, on bool) error {
	var err error
	if on {
		_, err = s.DB.Exec(`INSERT OR IGNORE INTO favorites (user_id, project_id) VALUES (?, ?)`, userID, projectID)
	} else {
		_, err = s.DB.Exec(`DELETE FROM favorites WHERE user_id = ? AND project_id = ?`, userID, projectID)
	}
	return err
}

// Connection methods.
const (
	MethodRole    = "role"    // assume a role with an External ID
	MethodKeys    = "keys"    // access keys (encrypted)
	MethodProfile = "profile" // named profile of the server
	MethodServer  = "server"  // the server's own identity (instance or task role)
)

// Connection is how ArchAnalyser reaches an AWS account.
type Connection struct {
	ID          string `json:"id"`
	SpaceID     string `json:"spaceId"`
	Name        string `json:"name"`
	Method      string `json:"method"`
	AccountID   string `json:"accountId"`
	RoleARN     string `json:"roleArn"`
	ExternalID  string `json:"externalId"`
	Profile     string `json:"profile"`
	AccessKeyID string `json:"accessKeyId"`
	SecretKey   string `json:"-"`
	HasSecret   bool   `json:"hasSecret"`
	Regions     string `json:"regions"`
	CreatedBy   string `json:"createdBy"`
	CreatedAt   string `json:"createdAt"`
	LastCheck   string `json:"lastCheck"`
	LastStatus  string `json:"lastStatus"`
	LastTest    *Check `json:"lastTest,omitempty"`
	// ParentID is the organization connection a member account was imported from.
	ParentID string `json:"parentId,omitempty"`
	// OrgExternalID is the External ID shared by the member roles of an organization connection.
	OrgExternalID string `json:"-"`
	// Costs allows reading the account costs from Cost Explorer (0.01 USD per request).
	Costs bool `json:"costs"`
}

// Check is the outcome of the last connection test.
type Check struct {
	Caller string `json:"caller,omitempty"`
	Denied int    `json:"denied,omitempty"`
	Error  string `json:"error,omitempty"`
}

const connCols = `id, space_id, name, method, account_id, role_arn, external_id, profile, access_key_id, secret_key, regions, created_by, created_at, last_check, last_status, last_detail, parent_id, org_external_id, costs`

func scanConn(row interface{ Scan(...any) error }) (*Connection, error) {
	c := &Connection{}
	var detail string
	if err := row.Scan(&c.ID, &c.SpaceID, &c.Name, &c.Method, &c.AccountID, &c.RoleARN, &c.ExternalID, &c.Profile, &c.AccessKeyID, &c.SecretKey,
		&c.Regions, &c.CreatedBy, &c.CreatedAt, &c.LastCheck, &c.LastStatus, &detail, &c.ParentID, &c.OrgExternalID, &c.Costs); err != nil {
		return nil, notFound(err)
	}
	c.HasSecret = c.SecretKey != ""
	if detail != "" {
		c.LastTest = &Check{}
		json.Unmarshal([]byte(detail), c.LastTest)
	}
	return c, nil
}

// CreateConnection inserts a connection (SecretKey must already be sealed).
func (s *Store) CreateConnection(c *Connection) error {
	c.ID, c.CreatedAt = NewID(), Now()
	_, err := s.DB.Exec(`INSERT INTO connections (`+connCols+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, '', '', '', ?, '', ?)`,
		c.ID, c.SpaceID, c.Name, c.Method, c.AccountID, c.RoleARN, c.ExternalID, c.Profile, c.AccessKeyID, c.SecretKey, c.Regions, c.CreatedBy, c.CreatedAt, c.ParentID, c.Costs)
	return err
}

// InitOrgExternalID sets the External ID shared by the member roles of an organization connection
// unless it already has one, and returns the stored value.
func (s *Store) InitOrgExternalID(id, value string) (string, error) {
	if _, err := s.DB.Exec(`UPDATE connections SET org_external_id = ? WHERE id = ? AND org_external_id = ''`, value, id); err != nil {
		return "", err
	}
	var v string
	err := s.DB.QueryRow(`SELECT org_external_id FROM connections WHERE id = ?`, id).Scan(&v)
	return v, notFound(err)
}

// UpdateConnection saves a connection (SecretKey must already be sealed).
func (s *Store) UpdateConnection(c *Connection) error {
	_, err := s.DB.Exec(`UPDATE connections SET name = ?, method = ?, account_id = ?, role_arn = ?, external_id = ?, profile = ?, access_key_id = ?, secret_key = ?, regions = ?, costs = ? WHERE id = ?`,
		c.Name, c.Method, c.AccountID, c.RoleARN, c.ExternalID, c.Profile, c.AccessKeyID, c.SecretKey, c.Regions, c.Costs, c.ID)
	return err
}

// SetConnectionCheck records the result of a connection test.
func (s *Store) SetConnectionCheck(id, status, account string, detail Check) error {
	raw, _ := json.Marshal(detail)
	_, err := s.DB.Exec(`UPDATE connections SET last_check = ?, last_status = ?, last_detail = ?, account_id = CASE WHEN ? != '' THEN ? ELSE account_id END WHERE id = ?`,
		Now(), status, string(raw), account, account, id)
	return err
}

// ConnectionsOf lists the connections of the given spaces.
func (s *Store) ConnectionsOf(spaceIDs []string) ([]*Connection, error) {
	out := []*Connection{}
	for _, id := range spaceIDs {
		cs, err := s.ListConnections(id)
		if err != nil {
			return nil, err
		}
		out = append(out, cs...)
	}
	return out, nil
}

// GetConnection loads a connection.
func (s *Store) GetConnection(id string) (*Connection, error) {
	return scanConn(s.DB.QueryRow(`SELECT `+connCols+` FROM connections WHERE id = ?`, id))
}

// ListConnections lists the connections of a space.
func (s *Store) ListConnections(spaceID string) ([]*Connection, error) {
	rows, err := s.DB.Query(`SELECT `+connCols+` FROM connections WHERE space_id = ? ORDER BY name COLLATE NOCASE`, spaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Connection{}
	for rows.Next() {
		c, err := scanConn(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// DeleteConnection removes a connection.
func (s *Store) DeleteConnection(id string) error {
	_, err := s.DB.Exec(`DELETE FROM connections WHERE id = ?`, id)
	return err
}

// ConnectionInUse counts the projects using a connection.
func (s *Store) ConnectionInUse(id string) int {
	var n int
	s.DB.QueryRow(`SELECT COUNT(*) FROM projects WHERE connection_id = ?`, id).Scan(&n)
	return n
}
