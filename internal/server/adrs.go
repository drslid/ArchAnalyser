package server

import (
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"archanalyser/internal/store"
)

// Limits of an architecture decision record.
const (
	maxADRTitle     = 200
	maxADRText      = 20000
	maxADRResources = 50
	maxADRResource  = 2048
)

type adrInput struct {
	Title        string   `json:"title"`
	Status       string   `json:"status"`
	DecidedOn    string   `json:"decidedOn"`
	Context      string   `json:"context"`
	Decision     string   `json:"decision"`
	Consequences string   `json:"consequences"`
	SupersededBy string   `json:"supersededBy"`
	ResourceIDs  []string `json:"resourceIds"`
}

// adrView is a record with the name of its author.
type adrView struct {
	*store.ADR
	CreatedByName string `json:"createdByName"`
}

func (s *Server) adrViews(list []*store.ADR) []adrView {
	names := map[string]string{}
	out := make([]adrView, 0, len(list))
	for _, a := range list {
		name, ok := names[a.CreatedBy]
		if !ok {
			if u, err := s.Store.GetUser(a.CreatedBy); err == nil {
				name = u.Name
				if name == "" {
					name = u.Email
				}
			}
			names[a.CreatedBy] = name
		}
		out = append(out, adrView{ADR: a, CreatedByName: name})
	}
	return out
}

// adrApply validates an input and copies it into a, the new record or the one to update; it returns
// the reason of a refusal.
func (s *Server) adrApply(in adrInput, a *store.ADR) string {
	in.Title = strings.TrimSpace(in.Title)
	switch n := utf8.RuneCountInString(in.Title); {
	case n == 0:
		return "the title is required"
	case n > maxADRTitle:
		return fmt.Sprintf("the title is %d characters at most", maxADRTitle)
	case strings.ContainsFunc(in.Title, unicode.IsControl):
		return "the title is a single line"
	}
	for name, text := range map[string]string{"context": in.Context, "decision": in.Decision, "consequences": in.Consequences} {
		if utf8.RuneCountInString(text) > maxADRText {
			return fmt.Sprintf("the %s is %d characters at most", name, maxADRText)
		}
	}
	if in.Status == "" {
		in.Status = "proposed"
	}
	valid := false
	for _, st := range store.ADRStatuses {
		valid = valid || st == in.Status
	}
	if !valid {
		return "status is proposed, accepted, rejected, deprecated or superseded"
	}
	if in.DecidedOn != "" {
		if _, err := time.Parse(time.DateOnly, in.DecidedOn); err != nil {
			return "decidedOn is a date like 2026-12-31"
		}
	}
	if len(in.ResourceIDs) > maxADRResources {
		return fmt.Sprintf("%d resources at most", maxADRResources)
	}
	resources := []string{}
	seen := map[string]bool{}
	for _, id := range in.ResourceIDs {
		id = strings.TrimSpace(id)
		switch {
		case id == "" || strings.ContainsFunc(id, unicode.IsControl):
			return "a resource ID is empty or has control characters"
		case utf8.RuneCountInString(id) > maxADRResource:
			return fmt.Sprintf("a resource ID is %d characters at most", maxADRResource)
		case !seen[id]:
			seen[id] = true
			resources = append(resources, id)
		}
	}
	if in.SupersededBy != "" {
		if in.Status != "superseded" {
			return "only a superseded record points to the record that replaces it"
		}
		by, err := s.Store.GetADR(in.SupersededBy)
		if err != nil || by.ProjectID != a.ProjectID || by.ID == a.ID || (a.ID != "" && by.SupersededBy == a.ID) {
			return "supersededBy must be another record of this project that is not superseded by this one"
		}
	}
	a.Title, a.Status, a.DecidedOn, a.Context, a.Decision, a.Consequences = in.Title, in.Status, in.DecidedOn, in.Context, in.Decision, in.Consequences
	a.SupersededBy, a.ResourceIDs = in.SupersededBy, resources
	return ""
}

func adrRef(a *store.ADR) string { return fmt.Sprintf("ADR-%04d", a.Number) }

func adrDetail(a *store.ADR) string {
	title := a.Title
	if utf8.RuneCountInString(title) > 80 {
		title = string([]rune(title)[:79]) + "…"
	}
	return adrRef(a) + " " + title + " (" + a.Status + ")"
}

func (s *Server) handleListADRs(w http.ResponseWriter, r *http.Request, a *Auth) {
	p := s.project(w, a, r.PathValue("id"), false)
	if p == nil {
		return
	}
	resource := r.URL.Query().Get("resource")
	if utf8.RuneCountInString(resource) > maxADRResource {
		badRequest(w, "resource is too long")
		return
	}
	list, err := s.Store.ListADRs(p.ID, resource)
	if err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"adrs": s.adrViews(list)})
}

func (s *Server) handleCreateADR(w http.ResponseWriter, r *http.Request, a *Auth) {
	p := s.project(w, a, r.PathValue("id"), true)
	if p == nil {
		return
	}
	var in adrInput
	if !decode(w, r, &in) {
		return
	}
	adr := &store.ADR{ProjectID: p.ID, CreatedBy: a.User.ID}
	if msg := s.adrApply(in, adr); msg != "" {
		badRequest(w, msg)
		return
	}
	if err := s.Store.CreateADR(adr); err != nil {
		storeError(w, err)
		return
	}
	s.audit(r, a, "adr.created", p.Name, adrDetail(adr))
	writeJSON(w, http.StatusCreated, s.adrViews([]*store.ADR{adr})[0])
}

// adr loads a record and checks that the caller may read or write its project.
func (s *Server) adr(w http.ResponseWriter, a *Auth, id string, write bool) (*store.ADR, *store.Project) {
	adr, err := s.Store.GetADR(id)
	if err != nil {
		storeError(w, err)
		return nil, nil
	}
	p := s.project(w, a, adr.ProjectID, write)
	if p == nil {
		return nil, nil
	}
	return adr, p
}

func (s *Server) handleUpdateADR(w http.ResponseWriter, r *http.Request, a *Auth) {
	adr, p := s.adr(w, a, r.PathValue("id"), true)
	if adr == nil {
		return
	}
	var in adrInput
	if !decode(w, r, &in) {
		return
	}
	if msg := s.adrApply(in, adr); msg != "" {
		badRequest(w, msg)
		return
	}
	if err := s.Store.UpdateADR(adr); err != nil {
		storeError(w, err)
		return
	}
	s.audit(r, a, "adr.updated", p.Name, adrDetail(adr))
	writeJSON(w, http.StatusOK, s.adrViews([]*store.ADR{adr})[0])
}

func (s *Server) handleDeleteADR(w http.ResponseWriter, r *http.Request, a *Auth) {
	adr, p := s.adr(w, a, r.PathValue("id"), true)
	if adr == nil {
		return
	}
	if err := s.Store.DeleteADR(adr.ID); err != nil {
		storeError(w, err)
		return
	}
	s.audit(r, a, "adr.deleted", p.Name, adrDetail(adr))
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// handleADRMarkdown exports every record of a project as one MADR-style Markdown file.
func (s *Server) handleADRMarkdown(w http.ResponseWriter, r *http.Request, a *Auth) {
	p := s.project(w, a, r.PathValue("id"), false)
	if p == nil {
		return
	}
	list, err := s.Store.ListADRs(p.ID, "")
	if err != nil {
		serverError(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s-decisions.md"`, safeFile(p.Name)))
	s.audit(r, a, "export.decisions", p.Name, fmt.Sprintf("%d records", len(list)))
	w.Write([]byte(adrMarkdown(p.Name, list)))
}

// adrMarkdown writes the records in the format of MADR (Markdown Architectural Decision Records).
func adrMarkdown(project string, list []*store.ADR) string {
	var b strings.Builder
	oneLine := func(s string) string { return strings.Join(strings.Fields(s), " ") }
	fmt.Fprintf(&b, "# Architecture decision records: %s\n", oneLine(project))
	if len(list) == 0 {
		b.WriteString("\nNo decision recorded.\n")
	}
	byID := map[string]*store.ADR{}
	for _, a := range list {
		byID[a.ID] = a
	}
	section := func(title, text string) {
		if strings.TrimSpace(text) != "" {
			fmt.Fprintf(&b, "\n### %s\n\n%s\n", title, strings.TrimSpace(text))
		}
	}
	for _, a := range list {
		fmt.Fprintf(&b, "\n## %s: %s\n\n- Status: %s\n", adrRef(a), oneLine(a.Title), a.Status)
		if a.DecidedOn != "" {
			fmt.Fprintf(&b, "- Date: %s\n", a.DecidedOn)
		}
		if by := byID[a.SupersededBy]; by != nil {
			fmt.Fprintf(&b, "- Superseded by: %s\n", adrRef(by))
		}
		if len(a.ResourceIDs) > 0 {
			codes := make([]string, len(a.ResourceIDs))
			for i, id := range a.ResourceIDs {
				codes[i] = "`" + strings.ReplaceAll(id, "`", "'") + "`"
			}
			fmt.Fprintf(&b, "- Resources: %s\n", strings.Join(codes, ", "))
		}
		section("Context and problem statement", a.Context)
		section("Decision outcome", a.Decision)
		section("Consequences", a.Consequences)
	}
	return b.String()
}
