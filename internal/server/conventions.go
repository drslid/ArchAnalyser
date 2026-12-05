package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"

	"archanalyser/internal/analyze"
	"archanalyser/internal/store"
)

var reEnvName = regexp.MustCompile(`^[\w.-]{0,30}$`)

func builtinConventions() map[string]any {
	return map[string]any{"envs": analyze.DefaultEnvs, "envTags": analyze.DefaultEnvTags, "programTags": analyze.DefaultProgramTags}
}

// handleGetConventions returns the naming conventions of a space and the built-in defaults.
func (s *Server) handleGetConventions(w http.ResponseWriter, r *http.Request, a *Auth) {
	sp := s.space(w, a, r.PathValue("id"), false)
	if sp == nil {
		return
	}
	c, _ := s.conventions(sp.ID)
	custom := c != nil
	if c == nil {
		c = &analyze.Conventions{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"conventions": c, "custom": custom, "defaults": builtinConventions(), "canWrite": s.canSpace(a, sp.ID, true)})
}

// handlePutConventions saves the naming conventions of a space; an empty object restores the built-in ones.
func (s *Server) handlePutConventions(w http.ResponseWriter, r *http.Request, a *Auth) {
	sp := s.space(w, a, r.PathValue("id"), true)
	if sp == nil {
		return
	}
	var in analyze.Conventions
	if !decode(w, r, &in) {
		return
	}
	in.Clean()
	if msg := analyze.ValidConventions(&in); msg != "" {
		badRequest(w, msg)
		return
	}
	raw := "{}"
	if !in.IsZero() {
		b, _ := json.Marshal(in)
		raw = string(b)
	}
	if err := s.Store.SetConventions(sp.ID, raw); err != nil {
		serverError(w, err)
		return
	}
	detail := "built-in"
	if !in.IsZero() {
		detail = fmt.Sprintf("%d environments, %d ignored words, %d renames, %d rules", len(in.Envs), len(in.Ignore), len(in.Renames), len(in.Rules))
		if in.NoEnvs {
			detail += ", no environments in names"
		}
	}
	s.audit(r, a, "space.conventions", sp.Name, detail)
	writeJSON(w, http.StatusOK, map[string]any{"conventions": in, "custom": !in.IsZero()})
}

// handleReview describes the classification of a scan for the user to check. POST previews
// conventions and an account environment that are not saved yet.
func (s *Server) handleReview(w http.ResponseWriter, r *http.Request, a *Auth) {
	sc, p := s.scan(w, a, r.PathValue("id"), false)
	if sc == nil {
		return
	}
	if sc.Status != store.ScanDone {
		writeError(w, http.StatusConflict, "not_ready", "the scan is not finished")
		return
	}
	c, _ := s.conventions(p.SpaceID)
	env := p.Env
	if r.Method == http.MethodPost {
		if !s.limiter.allow("review:"+a.User.ID, 600, time.Hour) {
			writeError(w, http.StatusTooManyRequests, "rate_limited", "too many previews, wait a little")
			return
		}
		var in struct {
			Conventions analyze.Conventions `json:"conventions"`
			Env         string              `json:"env"`
		}
		if !decode(w, r, &in) {
			return
		}
		in.Conventions.Clean()
		if msg := analyze.ValidConventions(&in.Conventions); msg != "" {
			badRequest(w, msg)
			return
		}
		if in.Env = strings.TrimSpace(in.Env); !reEnvName.MatchString(in.Env) {
			badRequest(w, "invalid environment name")
			return
		}
		c, env = &in.Conventions, in.Env
	}
	base, err := s.Runner.Load(sc.ID)
	if err != nil {
		if os.IsNotExist(err) {
			writeError(w, http.StatusGone, "purged", "the scan result was deleted")
			return
		}
		serverError(w, err)
		return
	}
	cl := analyze.NewClassifier(c, env)
	cl.AccountNames = []string{p.Name}
	g := analyze.Reclassify(base, cl)
	writeJSON(w, http.StatusOK, map[string]any{"review": cl.Review(g.Nodes), "envOrder": cl.Order(), "env": env})
}
