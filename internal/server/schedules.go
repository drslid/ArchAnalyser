package server

// Scheduled scans: a project can be scanned every day or every week at a set hour. When the scan
// ends, the chosen members receive what changed since the previous scan (resources added,
// removed or changed, new and resolved findings), or why it failed.

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"
	_ "time/tzdata" // time zones even without system tzdata (distroless images)

	"archanalyser/internal/diff"
	"archanalyser/internal/engine"
	"archanalyser/internal/graph"
	"archanalyser/internal/i18n"
	"archanalyser/internal/mailer"
	"archanalyser/internal/store"
	"archanalyser/internal/view"
)

func (s *Server) handleGetSchedule(w http.ResponseWriter, r *http.Request, a *Auth) {
	p := s.project(w, a, r.PathValue("id"), false)
	if p == nil {
		return
	}
	set := s.Settings()
	out := map[string]any{"schedule": nil, "mail": set.Mail.Enabled && set.General.PublicURL != ""}
	if sc, err := s.Store.GetSchedule(p.ID); err == nil {
		out["schedule"] = sc
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handlePutSchedule(w http.ResponseWriter, r *http.Request, a *Auth) {
	p := s.project(w, a, r.PathValue("id"), true)
	if p == nil {
		return
	}
	var in struct {
		Freq        string   `json:"freq"`
		Weekday     int      `json:"weekday"`
		Hour        int      `json:"hour"`
		TZ          string   `json:"tz"`
		Recipients  []string `json:"recipients"`
		OnlyChanges bool     `json:"onlyChanges"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.Freq != "daily" && in.Freq != "weekly" {
		badRequest(w, "freq must be daily or weekly")
		return
	}
	if in.Hour < 0 || in.Hour > 23 || in.Weekday < 0 || in.Weekday > 6 {
		badRequest(w, "invalid hour or weekday")
		return
	}
	if in.TZ = strings.TrimSpace(in.TZ); in.TZ == "" {
		in.TZ = "UTC"
	}
	if _, err := time.LoadLocation(in.TZ); err != nil || len(in.TZ) > 64 {
		badRequest(w, "unknown time zone")
		return
	}
	if len(in.Recipients) > 50 {
		badRequest(w, "50 recipients at most")
		return
	}
	recipients := []string{}
	seen := map[string]bool{}
	for _, id := range in.Recipients {
		if seen[id] {
			continue
		}
		seen[id] = true
		// the e-mail describes the architecture: only people who may read the project receive it
		u, err := s.Store.GetUser(id)
		if err != nil || u.Disabled || !s.canSpace(&Auth{User: u}, p.SpaceID, false) {
			badRequest(w, "every recipient must be able to read this project")
			return
		}
		recipients = append(recipients, id)
	}
	sc := &store.Schedule{
		ProjectID: p.ID, Freq: in.Freq, Weekday: in.Weekday, Hour: in.Hour, TZ: in.TZ, Recipients: recipients,
		OnlyChanges: in.OnlyChanges, CreatedBy: a.User.ID,
		NextAt: store.NextRun(in.Freq, in.Weekday, in.Hour, in.TZ, time.Now()).Format(time.RFC3339),
	}
	if err := s.Store.SaveSchedule(sc); err != nil {
		serverError(w, err)
		return
	}
	s.audit(r, a, "schedule.saved", p.Name, describeSchedule(sc))
	saved, err := s.Store.GetSchedule(p.ID)
	if err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func describeSchedule(sc *store.Schedule) string {
	when := fmt.Sprintf("daily at %02d:00 %s", sc.Hour, sc.TZ)
	if sc.Freq == "weekly" {
		when = fmt.Sprintf("weekly on %s at %02d:00 %s", time.Weekday(sc.Weekday), sc.Hour, sc.TZ)
	}
	return fmt.Sprintf("%s, %d recipients", when, len(sc.Recipients))
}

func (s *Server) handleDeleteSchedule(w http.ResponseWriter, r *http.Request, a *Auth) {
	p := s.project(w, a, r.PathValue("id"), true)
	if p == nil {
		return
	}
	if err := s.Store.DeleteSchedule(p.ID); err != nil {
		serverError(w, err)
		return
	}
	s.audit(r, a, "schedule.deleted", p.Name, "")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// Scheduler starts the scheduled scans that are due, every minute.
func (s *Server) Scheduler(ctx context.Context) {
	tick := time.NewTicker(time.Minute)
	defer tick.Stop()
	for {
		s.runSchedules(time.Now())
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// runSchedules starts the due scans. A run missed while the server was stopped happens once, at
// start; a scan already in progress skips the run.
func (s *Server) runSchedules(now time.Time) {
	due, err := s.Store.DueSchedules(now)
	if err != nil {
		slog.Error("schedules", "error", err)
		return
	}
	for _, sc := range due {
		next := store.NextRun(sc.Freq, sc.Weekday, sc.Hour, sc.TZ, now).Format(time.RFC3339)
		if ok, err := s.Store.AdvanceSchedule(sc.ProjectID, sc.NextAt, next); err != nil || !ok {
			continue
		}
		p, err := s.Store.GetProject(sc.ProjectID)
		if err != nil {
			continue
		}
		// scans run on behalf of the author of the schedule, as long as they may start them
		owner, err := s.Store.GetUser(sc.CreatedBy)
		if err != nil || owner.Disabled || !s.canSpace(&Auth{User: owner}, p.SpaceID, true) {
			s.Store.DeleteSchedule(p.ID)
			s.Store.Audit(store.AuditEntry{Action: "schedule.deleted", Target: p.Name, Detail: "its author can no longer start scans in this space"})
			continue
		}
		scan, serr := s.startScan(p, owner.ID, store.OriginSchedule)
		if serr != nil {
			s.Store.Audit(store.AuditEntry{Action: "schedule.skipped", UserID: owner.ID, Target: p.Name, Detail: serr.msg})
			continue
		}
		s.Store.ScheduleStarted(p.ID, scan.ID)
		s.Store.Audit(store.AuditEntry{Action: "scan.started", UserID: owner.ID, Target: p.Name, Detail: "scheduled"})
	}
}

// scanReport is what a scheduled scan found.
type scanReport struct {
	project *store.Project
	scan    *store.Scan
	prev    *store.Scan
	diff    *diff.Result
	sum     *engine.Summary
	tz      string
	failed  bool
}

func (r *scanReport) changes() int {
	if r.diff == nil {
		return 0
	}
	d := r.diff
	return len(d.Added) + len(d.Removed) + len(d.Changed) + len(d.New) + len(d.Resolved)
}

// scheduleReport e-mails the outcome of a scheduled scan to the recipients of the schedule who
// can still read the project.
func (s *Server) scheduleReport(sc *store.Scan, p *store.Project, sum *engine.Summary, runErr error) {
	sched, err := s.Store.GetSchedule(p.ID)
	set := s.Settings()
	if err != nil || !set.Mail.Enabled || set.General.PublicURL == "" {
		return
	}
	var to []*store.User
	for _, id := range sched.Recipients {
		if u, err := s.Store.GetUser(id); err == nil && !u.Disabled && s.canSpace(&Auth{User: u}, p.SpaceID, false) {
			to = append(to, u)
		}
	}
	if len(to) == 0 {
		return
	}
	rep := &scanReport{project: p, scan: sc, sum: sum, tz: sched.TZ, failed: runErr != nil}
	if !rep.failed {
		if rep.prev = s.previousDone(sc); rep.prev != nil {
			cur, _, err1 := s.load(sc)
			old, _, err2 := s.load(rep.prev)
			if err1 == nil && err2 == nil {
				rep.diff = diff.Scans(old, cur, projectScope(p, old, cur))
			}
		}
		if sched.OnlyChanges && rep.diff != nil && rep.changes() == 0 {
			return
		}
	}
	for _, u := range to {
		s.sendMail(u.Email, s.reportMail(i18n.Pick(u.Lang, set.General.DefaultLang), rep, set.General.PublicURL))
	}
}

// previousDone is the newest successful scan of the project before sc.
func (s *Server) previousDone(sc *store.Scan) *store.Scan {
	scans, err := s.Store.ListScans(sc.ProjectID, 200)
	if err != nil {
		return nil
	}
	after := false
	for _, x := range scans {
		if x.ID == sc.ID {
			after = true
			continue
		}
		if after && x.Status == store.ScanDone {
			return x
		}
	}
	return nil
}

// projectScope is the set of resources of the project's default scope in either scan (nil: all).
func projectScope(p *store.Project, a, b *graph.Scan) map[string]bool {
	if p.Scope.Kind == "" || p.Scope.Kind == "all" {
		return nil
	}
	sp := view.Scope{Kind: p.Scope.Kind, Program: p.Scope.Program, Env: p.Scope.Env, Entry: p.Scope.Entry, VPC: p.Scope.VPC, TagKey: p.Scope.TagKey, TagValue: p.Scope.TagValue}
	scope := map[string]bool{}
	for _, g := range []*graph.Scan{a, b} {
		ids, _ := view.Scoped(g, sp)
		for id := range ids {
			scope[id] = true
		}
	}
	return scope
}

type reportSection struct {
	title string
	lines []string
	more  int
}

const reportLines = 15

func section(title string, lines []string) reportSection {
	sec := reportSection{title: title, lines: lines}
	if len(lines) > reportLines {
		sec.lines, sec.more = lines[:reportLines], len(lines)-reportLines
	}
	return sec
}

// reportMail builds the e-mail of a scheduled scan in one language.
func (s *Server) reportMail(lang string, rep *scanReport, base string) mailer.Message {
	p := rep.project
	loc, err := time.LoadLocation(rep.tz)
	if err != nil {
		loc = time.UTC
	}
	date := func(ts string) string {
		t, err := time.Parse(time.RFC3339, ts)
		if err != nil {
			return ts
		}
		return t.In(loc).Format("2006-01-02 15:04") + " (" + loc.String() + ")"
	}
	project := base + "/projects/" + p.ID
	link, label := project, i18n.T(lang, "open")
	var subject, intro string
	var sections []reportSection
	switch {
	case rep.failed:
		subject = i18n.T(lang, "report.subject.failed", "project", p.Name)
		intro = i18n.T(lang, "report.failed", "project", p.Name, "error", rep.scan.Error)
	case rep.diff == nil:
		resources, findings := 0, 0
		if rep.sum != nil {
			resources = rep.sum.Resources
			for _, n := range rep.sum.Findings {
				findings += n
			}
		}
		subject = i18n.T(lang, "report.subject.first", "project", p.Name)
		intro = i18n.T(lang, "report.first", "project", p.Name, "date", date(rep.scan.CreatedAt), "resources", fmt.Sprint(resources), "findings", fmt.Sprint(findings))
		link, label = project+"/explore?scan="+rep.scan.ID, i18n.T(lang, "report.openScan")
	default:
		d := rep.diff
		subject = i18n.T(lang, "report.subject.same", "project", p.Name)
		if rep.changes() > 0 {
			subject = i18n.T(lang, "report.subject.changes", "project", p.Name)
		}
		intro = i18n.T(lang, "report.intro", "project", p.Name, "date", date(rep.scan.CreatedAt), "previous", date(rep.prev.CreatedAt))
		if rep.changes() == 0 {
			intro += "\n" + i18n.T(lang, "report.none")
		}
		item := func(it diff.Item) string { return it.Type + " · " + it.Name }
		changed := func(it diff.Item) string {
			line := item(it)
			switch {
			case len(it.Changes) > 0:
				c := it.Changes[0]
				line += ": " + c.Key + " " + orDash(c.A) + " → " + orDash(c.B)
				if len(it.Changes) > 1 {
					line += fmt.Sprintf(" (+%d)", len(it.Changes)-1)
				}
			case len(it.Links) > 0:
				line += ": " + it.Links[0]
			}
			return line
		}
		finding := func(f graph.Finding) string {
			name := d.Names[f.Resource]
			if name == "" {
				name = f.Resource
			}
			return i18n.T(lang, "sev."+f.Severity) + " · " + f.Check + " · " + name + ": " + f.Detail
		}
		add := func(key string, lines []string) {
			if len(lines) > 0 {
				sections = append(sections, section(i18n.T(lang, key, "n", fmt.Sprint(len(lines))), lines))
			}
		}
		add("report.added", mapLines(d.Added, item))
		add("report.removed", mapLines(d.Removed, item))
		add("report.changed", mapLines(d.Changed, changed))
		add("report.new", mapLines(d.New, finding))
		add("report.resolved", mapLines(d.Resolved, finding))
		link, label = project+"/explore?scan="+rep.scan.ID+"&tab=compare", i18n.T(lang, "report.openCompare")
	}
	footer := i18n.T(lang, "report.footer", "project", p.Name)

	text := intro + "\n"
	dir := "ltr"
	if i18n.RTL(lang) {
		dir = "rtl"
	}
	html := `<!doctype html><html lang="` + lang + `" dir="` + dir + `"><body style="margin:0;padding:24px;background:#f6f8fc;font-family:Arial,Helvetica,sans-serif;color:#1f1f1f">` +
		`<div style="max-width:640px;margin:0 auto;background:#fff;border-radius:16px;padding:28px">` +
		`<div style="font-size:18px;font-weight:700;margin-bottom:16px">ArchAnalyser</div>` +
		`<p style="font-size:15px;line-height:1.5;white-space:pre-line">` + htmlEscape(intro) + `</p>`
	for _, sec := range sections {
		text += "\n" + sec.title + "\n"
		html += `<h3 style="font-size:15px;margin:20px 0 6px">` + htmlEscape(sec.title) + `</h3><ul style="margin:0;padding-inline-start:20px;font-size:13px;line-height:1.5">`
		for _, l := range sec.lines {
			text += "  - " + l + "\n"
			html += `<li style="word-break:break-word">` + htmlEscape(l) + `</li>`
		}
		if sec.more > 0 {
			more := i18n.T(lang, "report.more", "n", fmt.Sprint(sec.more))
			text += "  " + more + "\n"
			html += `<li style="list-style:none;color:#5f6368">` + htmlEscape(more) + `</li>`
		}
		html += `</ul>`
	}
	text += "\n" + link + "\n\n-- \n" + footer + "\n"
	html += `<p style="margin-top:24px"><a href="` + htmlEscape(link) + `" style="display:inline-block;background:#0b57d0;color:#fff;text-decoration:none;padding:10px 20px;border-radius:20px;font-weight:600">` + htmlEscape(label) + `</a></p>` +
		`<p style="font-size:12px;color:#5f6368;margin-top:24px">` + htmlEscape(footer) + `</p></div></body></html>`
	return mailer.Message{Subject: subject, Text: text, HTML: html}
}

func mapLines[T any](items []T, f func(T) string) []string {
	out := make([]string, 0, len(items))
	for _, it := range items {
		out = append(out, f(it))
	}
	return out
}

func orDash(v string) string {
	if v == "" {
		return "—"
	}
	return v
}
