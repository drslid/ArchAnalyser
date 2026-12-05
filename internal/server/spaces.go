package server

import (
	"net/http"
	"regexp"
	"strings"
	"time"

	"archanalyser/internal/catalog"
	"archanalyser/internal/secret"
	"archanalyser/internal/store"
)

// space loads a space and checks access: read for members (all spaces for admin and support),
// write for admins and member architects.
func (s *Server) space(w http.ResponseWriter, a *Auth, id string, write bool) *store.Space {
	sp, err := s.Store.GetSpace(id)
	if err != nil {
		storeError(w, err)
		return nil
	}
	if !s.canSpace(a, sp.ID, write) {
		if write && s.canSpace(a, sp.ID, false) {
			forbidden(w)
		} else {
			notFound(w)
		}
		return nil
	}
	return sp
}

func (s *Server) canSpace(a *Auth, spaceID string, write bool) bool {
	switch a.User.Role {
	case store.RoleAdmin:
		return true
	case store.RoleSupport:
		return !write
	case store.RoleArchitect:
		return s.Store.IsMember(spaceID, a.User.ID)
	default:
		return !write && s.Store.IsMember(spaceID, a.User.ID)
	}
}

// spaceIDs lists the spaces readable by the caller.
func (s *Server) spaceIDs(a *Auth) []string {
	spaces, _ := s.Store.ListSpaces(a.User.ID, a.Can(store.RoleAdmin, store.RoleSupport))
	ids := make([]string, 0, len(spaces))
	for _, sp := range spaces {
		ids = append(ids, sp.ID)
	}
	return ids
}

func cleanName(v string, max int) (string, bool) {
	v = strings.TrimSpace(v)
	return v, v != "" && len([]rune(v)) <= max && !strings.ContainsAny(v, "\r\n\t")
}

func (s *Server) handleListSpaces(w http.ResponseWriter, r *http.Request, a *Auth) {
	spaces, err := s.Store.ListSpaces(a.User.ID, a.Can(store.RoleAdmin, store.RoleSupport))
	if err != nil {
		serverError(w, err)
		return
	}
	type item struct {
		*store.Space
		CanWrite bool `json:"canWrite"`
	}
	out := []item{}
	for _, sp := range spaces {
		out = append(out, item{sp, s.canSpace(a, sp.ID, true)})
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleCreateSpace(w http.ResponseWriter, r *http.Request, a *Auth) {
	var in struct {
		Name        string `json:"name"`
		Description string `json:"description"`
	}
	if !decode(w, r, &in) {
		return
	}
	name, ok := cleanName(in.Name, 80)
	if !ok {
		badRequest(w, "a name (up to 80 characters) is required")
		return
	}
	sp := &store.Space{Name: name, Description: strings.TrimSpace(in.Description), CreatedBy: a.User.ID}
	if err := s.Store.CreateSpace(sp); err != nil {
		serverError(w, err)
		return
	}
	s.audit(r, a, "space.created", sp.Name, "")
	sp, _ = s.Store.GetSpace(sp.ID)
	writeJSON(w, http.StatusCreated, sp)
}

func (s *Server) handleGetSpace(w http.ResponseWriter, r *http.Request, a *Auth) {
	sp := s.space(w, a, r.PathValue("id"), false)
	if sp == nil {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"space": sp, "canWrite": s.canSpace(a, sp.ID, true)})
}

func (s *Server) handleUpdateSpace(w http.ResponseWriter, r *http.Request, a *Auth) {
	sp := s.space(w, a, r.PathValue("id"), true)
	if sp == nil {
		return
	}
	var in struct {
		Name        string `json:"name"`
		Description string `json:"description"`
	}
	if !decode(w, r, &in) {
		return
	}
	name, ok := cleanName(in.Name, 80)
	if !ok {
		badRequest(w, "a name (up to 80 characters) is required")
		return
	}
	if err := s.Store.UpdateSpace(sp.ID, name, strings.TrimSpace(in.Description)); err != nil {
		serverError(w, err)
		return
	}
	s.audit(r, a, "space.updated", name, "")
	sp, _ = s.Store.GetSpace(sp.ID)
	writeJSON(w, http.StatusOK, sp)
}

func (s *Server) handleDeleteSpace(w http.ResponseWriter, r *http.Request, a *Auth) {
	sp := s.space(w, a, r.PathValue("id"), true)
	if sp == nil {
		return
	}
	projects, _ := s.Store.ListProjects([]string{sp.ID}, a.User.ID)
	for _, p := range projects {
		s.deleteProjectScans(p.ID)
	}
	if err := s.Store.DeleteSpace(sp.ID); err != nil {
		serverError(w, err)
		return
	}
	s.audit(r, a, "space.deleted", sp.Name, "")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleMembers(w http.ResponseWriter, r *http.Request, a *Auth) {
	sp := s.space(w, a, r.PathValue("id"), false)
	if sp == nil {
		return
	}
	members, err := s.Store.Members(sp.ID)
	if err != nil {
		serverError(w, err)
		return
	}
	if members == nil {
		members = []*store.User{}
	}
	writeJSON(w, http.StatusOK, members)
}

func (s *Server) handleAddMember(w http.ResponseWriter, r *http.Request, a *Auth) {
	sp := s.space(w, a, r.PathValue("id"), true)
	if sp == nil {
		return
	}
	var in struct {
		UserID string `json:"userId"`
	}
	if !decode(w, r, &in) {
		return
	}
	u, err := s.Store.GetUser(in.UserID)
	if err != nil {
		storeError(w, err)
		return
	}
	if err := s.Store.AddMember(sp.ID, u.ID); err != nil {
		serverError(w, err)
		return
	}
	s.audit(r, a, "space.member.added", sp.Name, u.Email)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleRemoveMember(w http.ResponseWriter, r *http.Request, a *Auth) {
	sp := s.space(w, a, r.PathValue("id"), true)
	if sp == nil {
		return
	}
	u, err := s.Store.GetUser(r.PathValue("uid"))
	if err != nil {
		storeError(w, err)
		return
	}
	if err := s.Store.RemoveMember(sp.ID, u.ID); err != nil {
		serverError(w, err)
		return
	}
	s.audit(r, a, "space.member.removed", sp.Name, u.Email)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// Connections.

var (
	reRoleARN    = regexp.MustCompile(`^arn:aws[a-z-]*:iam::\d{12}:role/[\w+=,.@/-]{1,512}$`)
	reExternalID = regexp.MustCompile(`^[\w+=,.@:/-]+$`)
	reKeyID      = regexp.MustCompile(`^(AKIA|ASIA)[A-Z0-9]{16}$`)
	reProfile    = regexp.MustCompile(`^[\w+=,.@-]{1,128}$`)
	reRegion     = regexp.MustCompile(`^[a-z]{2}(-[a-z]+)+-\d{1,2}$`)
)

func validRegions(v string) (string, bool) {
	v = strings.ReplaceAll(strings.TrimSpace(v), " ", "")
	if v == "" || v == "all" {
		return "all", true
	}
	for _, r := range strings.Split(v, ",") {
		if !reRegion.MatchString(r) {
			return "", false
		}
	}
	return v, true
}

func (s *Server) connectionView(a *Auth, c *store.Connection) *store.Connection {
	out := *c
	out.HasSecret = c.SecretKey != ""
	if !s.canSpace(a, c.SpaceID, true) {
		out.ExternalID = ""
	}
	return &out
}

func (s *Server) handleListConnections(w http.ResponseWriter, r *http.Request, a *Auth) {
	sp := s.space(w, a, r.PathValue("id"), false)
	if sp == nil {
		return
	}
	conns, err := s.Store.ListConnections(sp.ID)
	if err != nil {
		serverError(w, err)
		return
	}
	out := []*store.Connection{}
	for _, c := range conns {
		out = append(out, s.connectionView(a, c))
	}
	writeJSON(w, http.StatusOK, out)
}

type connectionInput struct {
	Name        string `json:"name"`
	Method      string `json:"method"`
	RoleARN     string `json:"roleArn"`
	ExternalID  string `json:"externalId"`
	Profile     string `json:"profile"`
	AccessKeyID string `json:"accessKeyId"`
	SecretKey   string `json:"secretKey"`
	Regions     string `json:"regions"`
	Costs       *bool  `json:"costs"` // nil: unchanged
}

// applyConnection validates the input onto c; it returns an error message.
func (s *Server) applyConnection(in connectionInput, c *store.Connection) string {
	name, ok := cleanName(in.Name, 80)
	if !ok {
		return "a name (up to 80 characters) is required"
	}
	regions, ok := validRegions(in.Regions)
	if !ok {
		return "invalid regions: use 'all' or a comma-separated list such as eu-central-1,eu-west-1"
	}
	set := s.Settings().Security
	c.Name, c.Method, c.Regions = name, in.Method, regions
	if in.Costs != nil {
		c.Costs = *in.Costs
	}
	c.RoleARN, c.Profile, c.AccessKeyID = "", "", ""
	switch in.Method {
	case store.MethodRole:
		if in.RoleARN = strings.TrimSpace(in.RoleARN); in.RoleARN != "" && !reRoleARN.MatchString(in.RoleARN) {
			return "invalid role ARN (arn:aws:iam::123456789012:role/Name)"
		}
		c.RoleARN = in.RoleARN
		if in.RoleARN != "" {
			c.AccountID = strings.Split(in.RoleARN, ":")[4]
		}
		if in.ExternalID = strings.TrimSpace(in.ExternalID); in.ExternalID != "" {
			if !reExternalID.MatchString(in.ExternalID) || len(in.ExternalID) < 2 || len(in.ExternalID) > 1224 {
				return "invalid External ID"
			}
			c.ExternalID = in.ExternalID
		}
		if c.ExternalID == "" {
			c.ExternalID = "aa-" + secret.Token(24)
		}
		if in.Profile = strings.TrimSpace(in.Profile); in.Profile != "" {
			if !set.AllowProfiles || !reProfile.MatchString(in.Profile) {
				return "named profiles are disabled by the administrator"
			}
			c.Profile = in.Profile
		}
		c.SecretKey = ""
	case store.MethodKeys:
		in.AccessKeyID = strings.TrimSpace(in.AccessKeyID)
		if !reKeyID.MatchString(in.AccessKeyID) {
			return "invalid access key ID"
		}
		if strings.HasPrefix(in.AccessKeyID, "ASIA") {
			return "temporary keys (ASIA…) expire: use them with the command line, not in a saved connection"
		}
		c.AccessKeyID = in.AccessKeyID
		if in.SecretKey != "" {
			if len(in.SecretKey) < 20 || len(in.SecretKey) > 128 || strings.ContainsAny(in.SecretKey, " \r\n") {
				return "invalid secret access key"
			}
			sealed, err := s.Box.Seal(in.SecretKey)
			if err != nil {
				return "cannot encrypt the secret key"
			}
			c.SecretKey = sealed
		}
		if c.SecretKey == "" || !strings.HasPrefix(c.SecretKey, "enc:") {
			return "the secret access key is required"
		}
		c.ExternalID = ""
	case store.MethodProfile:
		if !set.AllowProfiles {
			return "named profiles are disabled by the administrator"
		}
		if in.Profile = strings.TrimSpace(in.Profile); !reProfile.MatchString(in.Profile) {
			return "invalid profile name"
		}
		c.Profile, c.SecretKey, c.ExternalID = in.Profile, "", ""
	case store.MethodServer:
		if !set.AllowServerIdentity {
			return "the server identity is disabled by the administrator"
		}
		c.SecretKey, c.ExternalID = "", ""
	default:
		return "invalid method"
	}
	return ""
}

func (s *Server) handleCreateConnection(w http.ResponseWriter, r *http.Request, a *Auth) {
	sp := s.space(w, a, r.PathValue("id"), true)
	if sp == nil {
		return
	}
	var in connectionInput
	if !decode(w, r, &in) {
		return
	}
	c := &store.Connection{SpaceID: sp.ID, CreatedBy: a.User.ID}
	if msg := s.applyConnection(in, c); msg != "" {
		badRequest(w, msg)
		return
	}
	if err := s.Store.CreateConnection(c); err != nil {
		serverError(w, err)
		return
	}
	s.audit(r, a, "connection.created", c.Name, "method "+c.Method+" in space "+sp.Name)
	writeJSON(w, http.StatusCreated, s.connectionView(a, c))
}

// connection loads a connection and checks access to its space.
func (s *Server) connection(w http.ResponseWriter, a *Auth, id string, write bool) *store.Connection {
	c, err := s.Store.GetConnection(id)
	if err != nil {
		storeError(w, err)
		return nil
	}
	if s.space(w, a, c.SpaceID, write) == nil {
		return nil
	}
	return c
}

func (s *Server) handleUpdateConnection(w http.ResponseWriter, r *http.Request, a *Auth) {
	c := s.connection(w, a, r.PathValue("id"), true)
	if c == nil {
		return
	}
	var in connectionInput
	if !decode(w, r, &in) {
		return
	}
	if in.Method != c.Method && in.Method == store.MethodKeys {
		c.SecretKey = ""
	}
	costs := c.Costs
	if msg := s.applyConnection(in, c); msg != "" {
		badRequest(w, msg)
		return
	}
	if err := s.Store.UpdateConnection(c); err != nil {
		serverError(w, err)
		return
	}
	detail := "method " + c.Method
	if c.Costs != costs {
		detail += map[bool]string{true: ", Cost Explorer enabled", false: ", Cost Explorer disabled"}[c.Costs]
	}
	s.audit(r, a, "connection.updated", c.Name, detail)
	writeJSON(w, http.StatusOK, s.connectionView(a, c))
}

func (s *Server) handleDeleteConnection(w http.ResponseWriter, r *http.Request, a *Auth) {
	c := s.connection(w, a, r.PathValue("id"), true)
	if c == nil {
		return
	}
	if n := s.Store.ConnectionInUse(c.ID); n > 0 {
		writeError(w, http.StatusConflict, "in_use", "projects still use this connection")
		return
	}
	if err := s.Store.DeleteConnection(c.ID); err != nil {
		serverError(w, err)
		return
	}
	s.audit(r, a, "connection.deleted", c.Name, "")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleTestConnection(w http.ResponseWriter, r *http.Request, a *Auth) {
	c := s.connection(w, a, r.PathValue("id"), true)
	if c == nil {
		return
	}
	if !s.limiter.allow("test:"+c.ID, 10, 10*time.Minute) {
		writeError(w, http.StatusTooManyRequests, "rate_limited", "too many tests, wait a few minutes")
		return
	}
	res := s.Runner.Test(r.Context(), c, a.User.Lang)
	status := "ok"
	switch {
	case res.Error != "":
		status = "error"
	case res.Denied > 0:
		status = "partial"
	}
	detail := store.Check{Caller: res.Caller, Denied: res.Denied, Error: res.Error}
	if len(detail.Error) > 500 {
		detail.Error = detail.Error[:500] + "…"
	}
	s.Store.SetConnectionCheck(c.ID, status, res.Account, detail)
	s.audit(r, a, "connection.tested", c.Name, status)
	writeJSON(w, http.StatusOK, res)
}

// connectionItem is a connection seen from the connections page.
type connectionItem struct {
	*store.Connection
	SpaceName string       `json:"spaceName"`
	CanWrite  bool         `json:"canWrite"`
	Projects  []projectRef `json:"projects"`
}

type projectRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// handleAllConnections lists the connections of every space the caller can read, with the
// projects that use them.
func (s *Server) handleAllConnections(w http.ResponseWriter, r *http.Request, a *Auth) {
	spaces, err := s.Store.ListSpaces(a.User.ID, a.Can(store.RoleAdmin, store.RoleSupport))
	if err != nil {
		serverError(w, err)
		return
	}
	names := map[string]string{}
	ids := make([]string, 0, len(spaces))
	for _, sp := range spaces {
		names[sp.ID] = sp.Name
		ids = append(ids, sp.ID)
	}
	conns, err := s.Store.ConnectionsOf(ids)
	if err != nil {
		serverError(w, err)
		return
	}
	projects, err := s.Store.ListProjects(ids, a.User.ID)
	if err != nil {
		serverError(w, err)
		return
	}
	users := map[string][]projectRef{}
	for _, p := range projects {
		users[p.ConnectionID] = append(users[p.ConnectionID], projectRef{ID: p.ID, Name: p.Name})
	}
	out := []connectionItem{}
	for _, c := range conns {
		refs := users[c.ID]
		if refs == nil {
			refs = []projectRef{}
		}
		out = append(out, connectionItem{Connection: s.connectionView(a, c), SpaceName: names[c.SpaceID], CanWrite: s.canSpace(a, c.SpaceID, true), Projects: refs})
	}
	writeJSON(w, http.StatusOK, out)
}

// handleConnectionSetup returns what an AWS administrator needs to create the read-only role.
func (s *Server) handleConnectionSetup(w http.ResponseWriter, r *http.Request, a *Auth) {
	c := s.connection(w, a, r.PathValue("id"), true)
	if c == nil {
		return
	}
	account, principal, idErr := s.serverIdentity(r.Context())
	if c.Profile != "" {
		principal = "" // the role is assumed with a profile: its identity is not the server's
	}
	extra := catalog.ExtraActions()
	writeJSON(w, http.StatusOK, map[string]any{
		"externalId": c.ExternalID, "trustedPrincipal": principal, "serverAccount": account, "identityError": idErr,
		"managedPolicies": catalog.ManagedPolicyARNs(), "extraActions": extra,
		"trustPolicy":       catalog.TrustPolicy(principal, c.ExternalID),
		"permissionsPolicy": catalog.PolicyJSON(catalog.AllActions()),
		"cloudformation":    catalog.RoleTemplate(principal, c.ExternalID),
		"cli": "aws cloudformation deploy --stack-name archanalyser-readonly --template-file archanalyser-role.yaml --capabilities CAPABILITY_NAMED_IAM" +
			" --parameter-overrides TrustedPrincipal=" + orPlaceholder(principal, "<principal ARN>") + " ExternalId=" + c.ExternalID,
	})
}

func orPlaceholder(v, p string) string {
	if v == "" {
		return p
	}
	return v
}

// Projects.

func (s *Server) project(w http.ResponseWriter, a *Auth, id string, write bool) *store.Project {
	p, err := s.Store.GetProject(id)
	if err != nil {
		storeError(w, err)
		return nil
	}
	if s.space(w, a, p.SpaceID, write) == nil {
		return nil
	}
	return p
}

type projectInput struct {
	Name         string      `json:"name"`
	Description  string      `json:"description"`
	Tags         []string    `json:"tags"`
	ConnectionID string      `json:"connectionId"`
	Scope        store.Scope `json:"scope"`
	// Env is the environment of the whole account (absent: unchanged, "": none).
	Env *string `json:"env"`
}

func (s *Server) applyProject(in projectInput, p *store.Project) string {
	name, ok := cleanName(in.Name, 100)
	if !ok {
		return "a name (up to 100 characters) is required"
	}
	if in.ConnectionID != "" {
		c, err := s.Store.GetConnection(in.ConnectionID)
		if err != nil || c.SpaceID != p.SpaceID {
			return "the connection must belong to the same space"
		}
	}
	switch in.Scope.Kind {
	case "", "all", "program", "entry", "vpc", "tag", "keyword":
	default:
		return "invalid scope"
	}
	if in.Scope.Kind == "" {
		in.Scope.Kind = "all"
	}
	if len(in.Description) > 2000 {
		return "the description is too long"
	}
	if in.Env != nil {
		env := strings.TrimSpace(*in.Env)
		if !reEnvName.MatchString(env) {
			return "invalid environment name"
		}
		p.Env = env
	}
	p.Name, p.Description, p.Tags, p.ConnectionID, p.Scope = name, strings.TrimSpace(in.Description), in.Tags, in.ConnectionID, in.Scope
	return ""
}

func (s *Server) handleListProjects(w http.ResponseWriter, r *http.Request, a *Auth) {
	ids := s.spaceIDs(a)
	if sp := r.URL.Query().Get("space"); sp != "" {
		if !s.canSpace(a, sp, false) {
			notFound(w)
			return
		}
		ids = []string{sp}
	}
	projects, err := s.Store.ListProjects(ids, a.User.ID)
	if err != nil {
		serverError(w, err)
		return
	}
	if projects == nil {
		projects = []*store.Project{}
	}
	writeJSON(w, http.StatusOK, projects)
}

func (s *Server) handleCreateProject(w http.ResponseWriter, r *http.Request, a *Auth) {
	sp := s.space(w, a, r.PathValue("id"), true)
	if sp == nil {
		return
	}
	var in projectInput
	if !decode(w, r, &in) {
		return
	}
	p := &store.Project{SpaceID: sp.ID, CreatedBy: a.User.ID}
	if msg := s.applyProject(in, p); msg != "" {
		badRequest(w, msg)
		return
	}
	if err := s.Store.CreateProject(p); err != nil {
		serverError(w, err)
		return
	}
	s.audit(r, a, "project.created", p.Name, "in space "+sp.Name)
	p, _ = s.Store.GetProject(p.ID)
	writeJSON(w, http.StatusCreated, p)
}

func (s *Server) handleGetProject(w http.ResponseWriter, r *http.Request, a *Auth) {
	p := s.project(w, a, r.PathValue("id"), false)
	if p == nil {
		return
	}
	scans, _ := s.Store.ListScans(p.ID, 50)
	var conn *store.Connection
	if c, err := s.Store.GetConnection(p.ConnectionID); err == nil {
		conn = s.connectionView(a, c)
	}
	sp, _ := s.Store.GetSpace(p.SpaceID)
	projects, _ := s.Store.ListProjects([]string{p.SpaceID}, a.User.ID)
	for _, q := range projects {
		if q.ID == p.ID {
			p.Favorite = q.Favorite
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"project": p, "space": sp, "connection": conn, "scans": scans, "canWrite": s.canSpace(a, p.SpaceID, true)})
}

func (s *Server) handleUpdateProject(w http.ResponseWriter, r *http.Request, a *Auth) {
	p := s.project(w, a, r.PathValue("id"), true)
	if p == nil {
		return
	}
	var in projectInput
	if !decode(w, r, &in) {
		return
	}
	if msg := s.applyProject(in, p); msg != "" {
		badRequest(w, msg)
		return
	}
	if err := s.Store.UpdateProject(p); err != nil {
		serverError(w, err)
		return
	}
	s.audit(r, a, "project.updated", p.Name, "")
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) deleteProjectScans(projectID string) {
	scans, _ := s.Store.ListScans(projectID, 100000)
	for _, sc := range scans {
		s.Runner.Cancel(sc.ID)
		s.Runner.Delete(sc.ID)
	}
}

func (s *Server) handleDeleteProject(w http.ResponseWriter, r *http.Request, a *Auth) {
	p := s.project(w, a, r.PathValue("id"), true)
	if p == nil {
		return
	}
	s.deleteProjectScans(p.ID)
	if err := s.Store.DeleteProject(p.ID); err != nil {
		serverError(w, err)
		return
	}
	s.audit(r, a, "project.deleted", p.Name, "")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleFavorite(w http.ResponseWriter, r *http.Request, a *Auth) {
	p := s.project(w, a, r.PathValue("id"), false)
	if p == nil {
		return
	}
	var in struct {
		On bool `json:"on"`
	}
	if !decode(w, r, &in) {
		return
	}
	if err := s.Store.SetFavorite(a.User.ID, p.ID, in.On); err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"favorite": in.On})
}
