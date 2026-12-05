package server

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"net/http"
	"net/mail"
	"os"
	"path/filepath"
	"strings"
	"time"

	"archanalyser/internal/export"
	"archanalyser/internal/graph"
	"archanalyser/internal/i18n"
	"archanalyser/internal/mailer"
	"archanalyser/internal/report"
	"archanalyser/internal/store"
	"archanalyser/internal/view"
)

// exportInput is what the client sends to build a document with the diagram it drew.
type exportInput struct {
	view.Scope
	Level   int      `json:"level"`
	Lang    string   `json:"lang"`
	Diagram string   `json:"diagram"` // PNG, base64 (optional)
	Days    int      `json:"days"`    // share links
	To      []string `json:"to"`      // e-mails
	Message string   `json:"message"`
	Formats []string `json:"formats"`
	ScanID  string   `json:"scanId"`
}

const maxDiagram = 12 << 20

// decodeDiagram checks that the uploaded image is a PNG of a sensible size.
func decodeDiagram(b64 string) ([]byte, error) {
	if b64 == "" {
		return nil, nil
	}
	b64 = strings.TrimPrefix(b64, "data:image/png;base64,")
	data, err := base64.StdEncoding.DecodeString(b64)
	if err != nil || len(data) > maxDiagram {
		return nil, errors.New("invalid diagram image")
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 20000 || cfg.Height > 20000 || cfg.Width*cfg.Height > 100_000_000 {
		return nil, errors.New("the diagram must be a PNG image of at most 20000 x 20000 pixels")
	}
	return data, nil
}

func decodeLarge(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxDiagram*4/3+(1<<20))
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		badRequest(w, "invalid JSON body")
		return false
	}
	return true
}

func scopeOf(g *graph.Scan, sp view.Scope) map[string]bool {
	if sp.Kind == "" || sp.Kind == "all" {
		return nil
	}
	m, _ := view.Scoped(g, sp)
	return m
}

var exportTypes = map[string][2]string{
	"xlsx": {"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", "xlsx"},
	"md":   {"text/markdown; charset=utf-8", "md"},
	"html": {"text/html; charset=utf-8", "html"},
	"json": {"application/json; charset=utf-8", "json"},
	"docx": {"application/vnd.openxmlformats-officedocument.wordprocessingml.document", "docx"},
}

// render builds one export document.
func (s *Server) render(format string, g *graph.Scan, sp view.Scope, level int, meta export.Meta) ([]byte, error) {
	scope := scopeOf(g, sp)
	var buf bytes.Buffer
	var err error
	switch format {
	case "xlsx":
		err = export.XLSX(&buf, g, scope, meta)
	case "md":
		if level < 1 || level > 3 {
			level = 1
		}
		err = export.Markdown(&buf, g, scope, view.Build(g, view.Options{Level: level, Scope: sp}), meta)
	case "html":
		err = export.HTML(&buf, g, scope, meta)
	case "json":
		err = report.JSON(&buf, export.Subset(g, scope))
	default:
		return nil, errors.New("unknown format")
	}
	return buf.Bytes(), err
}

func (s *Server) exportMeta(p *store.Project, g *graph.Scan, sp view.Scope, lang string) export.Meta {
	return export.Meta{Project: p.Name, Scope: export.ScopeLabel(g, sp), Lang: lang, Version: s.Version, Generated: time.Now()}
}

func writeDownload(w http.ResponseWriter, format, name string, data []byte) {
	t := exportTypes[format]
	w.Header().Set("Content-Type", t[0])
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, name))
	w.Header().Set("Cache-Control", "no-store")
	if format == "html" {
		w.Header().Set("Content-Security-Policy", docCSP)
	}
	w.Write(data)
}

// docCSP: the HTML document has no script and no external resource.
const docCSP = "default-src 'none'; img-src data:; style-src 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'"

// handleExport downloads a document of a scan (GET, without diagram).
func (s *Server) handleExport(w http.ResponseWriter, r *http.Request, a *Auth) {
	format := r.PathValue("format")
	if _, ok := exportTypes[format]; !ok {
		notFound(w)
		return
	}
	sc, p := s.scan(w, a, r.PathValue("id"), false)
	if sc == nil {
		return
	}
	g := s.loadScan(w, sc)
	if g == nil {
		return
	}
	q := r.URL.Query()
	sp := scopeFromQuery(r)
	level := 1
	fmt.Sscanf(q.Get("level"), "%d", &level)
	meta := s.exportMeta(p, g, sp, i18n.Pick(q.Get("lang"), a.User.Lang))
	data, err := s.render(format, g, sp, level, meta)
	if err != nil {
		serverError(w, err)
		return
	}
	s.audit(r, a, "export."+format, p.Name, sc.ID+" "+meta.Scope)
	writeDownload(w, format, export.FileName(p.Name, meta.Scope, g.StartedAt, exportTypes[format][1]), data)
}

// handleExportDocument returns the HTML document with the diagram drawn by the explorer (print, download, copy).
func (s *Server) handleExportDocument(w http.ResponseWriter, r *http.Request, a *Auth) {
	sc, p := s.scan(w, a, r.PathValue("id"), false)
	if sc == nil {
		return
	}
	var in exportInput
	if !decodeLarge(w, r, &in) {
		return
	}
	diagram, err := decodeDiagram(in.Diagram)
	if err != nil {
		badRequest(w, err.Error())
		return
	}
	g := s.loadScan(w, sc)
	if g == nil {
		return
	}
	meta := s.exportMeta(p, g, in.Scope, i18n.Pick(in.Lang, a.User.Lang))
	meta.Diagram = diagram
	data, err := s.render("html", g, in.Scope, in.Level, meta)
	if err != nil {
		serverError(w, err)
		return
	}
	s.audit(r, a, "export.document", p.Name, sc.ID+" "+meta.Scope)
	writeDownload(w, "html", export.FileName(p.Name, meta.Scope, g.StartedAt, "html"), data)
}

// handleExportDossier downloads the architecture dossier of a scope, as a Word document or an
// HTML page, with the diagram drawn by the explorer when given.
func (s *Server) handleExportDossier(w http.ResponseWriter, r *http.Request, a *Auth) {
	sc, p := s.scan(w, a, r.PathValue("id"), false)
	if sc == nil {
		return
	}
	var in struct {
		exportInput
		Format string `json:"format"`
	}
	if !decodeLarge(w, r, &in) {
		return
	}
	if in.Format != "docx" && in.Format != "html" {
		badRequest(w, "format is docx or html")
		return
	}
	diagram, err := decodeDiagram(in.Diagram)
	if err != nil {
		badRequest(w, err.Error())
		return
	}
	g := s.loadScan(w, sc)
	if g == nil {
		return
	}
	meta := s.exportMeta(p, g, in.Scope, i18n.Pick(in.Lang, a.User.Lang))
	meta.Diagram = diagram
	var buf bytes.Buffer
	if in.Format == "docx" {
		err = export.DossierDOCX(&buf, g, scopeOf(g, in.Scope), meta)
	} else {
		err = export.DossierHTML(&buf, g, scopeOf(g, in.Scope), meta)
	}
	if err != nil {
		serverError(w, err)
		return
	}
	s.audit(r, a, "export.dossier", p.Name, sc.ID+" "+meta.Scope+" "+in.Format)
	writeDownload(w, in.Format, export.FileName(p.Name, "dossier "+meta.Scope, g.StartedAt, in.Format), buf.Bytes())
}

// Share links.

type shareView struct {
	Scope view.Scope `json:"scope"`
	Level int        `json:"level"`
	Label string     `json:"label"`
	Image bool       `json:"image"`
}

type shareOut struct {
	*store.Share
	Scope view.Scope `json:"scope"`
	Label string     `json:"label"`
	By    string     `json:"by"`
}

func (s *Server) shareImage(id string) string {
	return filepath.Join(s.Store.Dir, "shares", filepath.Base(id)+".png")
}

func (s *Server) handleCreateShare(w http.ResponseWriter, r *http.Request, a *Auth) {
	p := s.project(w, a, r.PathValue("id"), true)
	if p == nil {
		return
	}
	set := s.Settings().Shares
	if !set.Enabled {
		writeError(w, http.StatusForbidden, "shares_disabled", "share links are disabled")
		return
	}
	var in exportInput
	if !decodeLarge(w, r, &in) {
		return
	}
	if in.Days < 1 || in.Days > set.MaxDays {
		badRequest(w, fmt.Sprintf("a share link lasts between 1 and %d days", set.MaxDays))
		return
	}
	diagram, err := decodeDiagram(in.Diagram)
	if err != nil {
		badRequest(w, err.Error())
		return
	}
	sc, err := s.Store.GetScan(in.ScanID)
	if err != nil || sc.ProjectID != p.ID || sc.Status != store.ScanDone {
		badRequest(w, "choose a finished scan of this project")
		return
	}
	g := s.loadScan(w, sc)
	if g == nil {
		return
	}
	lang := i18n.Pick(in.Lang, a.User.Lang)
	label := export.ScopeLabel(g, in.Scope)
	sv, _ := json.Marshal(shareView{Scope: in.Scope, Level: in.Level, Label: label, Image: diagram != nil})
	sh := &store.Share{ScanID: sc.ID, View: sv, Lang: lang, CreatedBy: a.User.ID}
	token, err := s.Store.CreateShare(sh, time.Duration(in.Days)*24*time.Hour)
	if err != nil {
		serverError(w, err)
		return
	}
	if diagram != nil {
		os.MkdirAll(filepath.Dir(s.shareImage(sh.ID)), 0o700)
		if err := os.WriteFile(s.shareImage(sh.ID), diagram, 0o600); err != nil {
			s.Store.RevokeShare(sh.ID)
			serverError(w, err)
			return
		}
	}
	s.audit(r, a, "share.created", p.Name, fmt.Sprintf("%s %s, %d days", sh.ID, label, in.Days))
	writeJSON(w, http.StatusCreated, map[string]any{"share": shareOut{Share: sh, Scope: in.Scope, Label: label, By: a.User.Email}, "url": s.baseURL(r) + "/s/" + token})
}

func (s *Server) handleListShares(w http.ResponseWriter, r *http.Request, a *Auth) {
	p := s.project(w, a, r.PathValue("id"), false)
	if p == nil {
		return
	}
	shares, err := s.Store.ListShares(p.ID)
	if err != nil {
		serverError(w, err)
		return
	}
	names := map[string]string{}
	out := []shareOut{}
	for _, sh := range shares {
		var sv shareView
		json.Unmarshal(sh.View, &sv)
		if _, ok := names[sh.CreatedBy]; !ok {
			if u, err := s.Store.GetUser(sh.CreatedBy); err == nil {
				names[sh.CreatedBy] = u.Email
			}
		}
		out = append(out, shareOut{Share: sh, Scope: sv.Scope, Label: sv.Label, By: names[sh.CreatedBy]})
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleRevokeShare(w http.ResponseWriter, r *http.Request, a *Auth) {
	sh, err := s.Store.GetShare(r.PathValue("id"))
	if err != nil {
		notFound(w)
		return
	}
	sc, err := s.Store.GetScan(sh.ScanID)
	if err != nil {
		notFound(w)
		return
	}
	p := s.project(w, a, sc.ProjectID, true)
	if p == nil {
		return
	}
	if err := s.Store.RevokeShare(sh.ID); err != nil {
		serverError(w, err)
		return
	}
	os.Remove(s.shareImage(sh.ID))
	s.audit(r, a, "share.revoked", p.Name, sh.ID)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

const sharePage = `<!doctype html><meta charset="utf-8"><meta name="robots" content="noindex"><title>ArchAnalyser</title>
<body style="font-family:system-ui,sans-serif;color:#1f1f1f;background:#f8fafd;display:grid;place-items:center;min-height:90vh;margin:0">
<div style="text-align:center"><div style="font-size:48px;font-weight:300;color:#747775">%d</div><p>%s</p></div></body>`

// handleShareView serves a share link to anyone holding it: the HTML document, read-only, no script.
func (s *Server) handleShareView(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Content-Security-Policy", docCSP)
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Robots-Tag", "noindex, nofollow")
	h.Set("Cache-Control", "no-store")
	page := func(code int, msg string) {
		h.Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(code)
		fmt.Fprintf(w, sharePage, code, htmlEscape(msg))
	}
	if !s.limiter.allow("share:"+s.clientIP(r), 60, time.Minute) {
		page(http.StatusTooManyRequests, "Too many requests, try again in a minute.")
		return
	}
	if !s.Settings().Shares.Enabled {
		page(http.StatusNotFound, "This link does not exist, has expired or was revoked.")
		return
	}
	sh, err := s.Store.ShareByToken(r.PathValue("token"))
	if err != nil {
		page(http.StatusNotFound, "This link does not exist, has expired or was revoked.")
		return
	}
	sc, err := s.Store.GetScan(sh.ScanID)
	if err != nil {
		page(http.StatusGone, "The scan behind this link was deleted.")
		return
	}
	g, _, err := s.load(sc)
	if err != nil {
		page(http.StatusGone, "The scan behind this link was deleted.")
		return
	}
	p, err := s.Store.GetProject(sc.ProjectID)
	if err != nil {
		page(http.StatusGone, "The project behind this link was deleted.")
		return
	}
	var sv shareView
	json.Unmarshal(sh.View, &sv)
	meta := s.exportMeta(p, g, sv.Scope, sh.Lang)
	if t, err := time.Parse(time.RFC3339, sh.ExpiresAt); err == nil {
		meta.Expires = t.UTC().Format("2006-01-02 15:04 UTC")
	}
	if sv.Image {
		meta.Diagram, _ = os.ReadFile(s.shareImage(sh.ID))
	}
	data, err := s.render("html", g, sv.Scope, sv.Level, meta)
	if err != nil {
		page(http.StatusInternalServerError, "The document could not be built.")
		return
	}
	h.Set("Content-Type", "text/html; charset=utf-8")
	w.Write(data)
}

// E-mail.

func (s *Server) handleSendExport(w http.ResponseWriter, r *http.Request, a *Auth) {
	sc, p := s.scan(w, a, r.PathValue("id"), true)
	if sc == nil {
		return
	}
	if !s.Settings().Mail.Enabled {
		writeError(w, http.StatusConflict, "mail_disabled", "e-mail is not configured")
		return
	}
	var in exportInput
	if !decodeLarge(w, r, &in) {
		return
	}
	var to []string
	seen := map[string]bool{}
	for _, addr := range in.To {
		addr = strings.TrimSpace(addr)
		if addr == "" {
			continue
		}
		parsed, err := mail.ParseAddress(addr)
		if err != nil || strings.ContainsAny(parsed.Address, "\r\n<>,;") || parsed.Address != addr {
			badRequest(w, "invalid recipient: "+addr)
			return
		}
		if !seen[strings.ToLower(addr)] {
			seen[strings.ToLower(addr)] = true
			to = append(to, addr)
		}
	}
	if len(to) == 0 || len(to) > 10 {
		badRequest(w, "give between 1 and 10 recipients")
		return
	}
	if len(in.Message) > 2000 {
		badRequest(w, "the message is too long")
		return
	}
	formats := map[string]bool{}
	for _, f := range in.Formats {
		if f != "xlsx" && f != "html" && f != "md" {
			badRequest(w, "unknown format: "+f)
			return
		}
		formats[f] = true
	}
	if len(formats) == 0 {
		badRequest(w, "choose at least one file")
		return
	}
	diagram, err := decodeDiagram(in.Diagram)
	if err != nil {
		badRequest(w, err.Error())
		return
	}
	if !s.limiter.allow("send:"+a.User.ID, 20, time.Hour) {
		writeError(w, http.StatusTooManyRequests, "rate_limited", "too many e-mails, try again later")
		return
	}
	g := s.loadScan(w, sc)
	if g == nil {
		return
	}
	lang := i18n.Pick(in.Lang, a.User.Lang)
	meta := s.exportMeta(p, g, in.Scope, lang)
	meta.Diagram = diagram
	var files []mailer.Attachment
	for _, f := range []string{"xlsx", "html", "md"} {
		if !formats[f] {
			continue
		}
		data, err := s.render(f, g, in.Scope, in.Level, meta)
		if err != nil {
			serverError(w, err)
			return
		}
		files = append(files, mailer.Attachment{Name: export.FileName(p.Name, meta.Scope, g.StartedAt, exportTypes[f][1]), Type: strings.Split(exportTypes[f][0], ";")[0], Data: data})
	}
	sender := a.User.Name
	if sender == "" {
		sender = a.User.Email
	}
	scope := meta.Scope
	if scope == "" {
		scope = i18n.T(lang, "x.scopeAll")
	}
	date := g.StartedAt.UTC().Format("2006-01-02")
	body := i18n.T(lang, "send.body", "sender", sender, "project", p.Name, "scope", scope, "date", date)
	text := body + "\n\n"
	html := `<div style="font-family:system-ui,sans-serif;font-size:14px;color:#1f1f1f"><p>` + htmlEscape(body) + `</p>`
	if msg := strings.TrimSpace(in.Message); msg != "" {
		text += i18n.T(lang, "send.message", "sender", sender) + "\n" + msg + "\n\n"
		html += `<p style="color:#444746">` + htmlEscape(i18n.T(lang, "send.message", "sender", sender)) + `</p><blockquote style="margin:0 0 16px;padding:8px 12px;border-inline-start:3px solid #c4c7c5;white-space:pre-wrap">` + htmlEscape(msg) + `</blockquote>`
	}
	text += i18n.T(lang, "send.attached") + "\n\n" + i18n.T(lang, "x.readOnly")
	html += `<p>` + htmlEscape(i18n.T(lang, "send.attached")) + `</p><p style="font-size:12px;color:#5f6368">` + htmlEscape(i18n.T(lang, "x.readOnly")) + `</p></div>`
	msg := mailer.Message{Subject: i18n.T(lang, "send.subject", "project", p.Name), Text: text, HTML: html, Attachments: files}
	var failed []string
	for _, addr := range to {
		if err := s.sendMail(addr, msg); err != nil {
			failed = append(failed, addr)
		}
	}
	s.audit(r, a, "export.sent", p.Name, fmt.Sprintf("%s to %s (%s)", scope, strings.Join(to, ", "), strings.Join(in.Formats, ", ")))
	if len(failed) == len(to) {
		writeError(w, http.StatusBadGateway, "mail_failed", "the e-mail could not be sent")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"sent": len(to) - len(failed), "failed": failed})
}

// cleanShareImages removes the images of share links that expired, were revoked or deleted with their scan.
func (s *Server) cleanShareImages() {
	active, err := s.Store.ActiveShares()
	if err != nil {
		return
	}
	dir := filepath.Join(s.Store.Dir, "shares")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if id := strings.TrimSuffix(e.Name(), ".png"); !active[id] {
			os.Remove(filepath.Join(dir, e.Name()))
		}
	}
}
