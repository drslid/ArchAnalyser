package server

import (
	"context"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"archanalyser/internal/awsx"
	"archanalyser/internal/engine"
	"archanalyser/internal/i18n"
	"archanalyser/internal/mailer"
	"archanalyser/internal/store"
)

// Settings is the configuration editable by administrators.
type Settings struct {
	General  GeneralSettings  `json:"general"`
	Security SecuritySettings `json:"security"`
	Scans    ScanSettings     `json:"scans"`
	Mail     mailer.Config    `json:"mail"`
	AI       AISettings       `json:"ai"`
	Audit    AuditSettings    `json:"audit"`
	Shares   ShareSettings    `json:"shares"`
}

// GeneralSettings names the instance.
type GeneralSettings struct {
	PublicURL   string `json:"publicUrl"`
	OrgName     string `json:"orgName"`
	DefaultLang string `json:"defaultLang"`
}

// SecuritySettings controls sign-in and connection methods.
type SecuritySettings struct {
	MFA                 string `json:"mfa"` // off | admins | all
	SessionHours        int    `json:"sessionHours"`
	PasswordMinLength   int    `json:"passwordMinLength"`
	AllowProfiles       bool   `json:"allowProfiles"`
	AllowServerIdentity bool   `json:"allowServerIdentity"`
}

// ScanSettings controls the scan workers and retention.
type ScanSettings struct {
	Workers        int    `json:"workers"`
	RetentionDays  int    `json:"retentionDays"`
	DefaultRegions string `json:"defaultRegions"`
}

// AISettings configures the assistant.
type AISettings struct {
	Enabled     bool   `json:"enabled"`
	Provider    string `json:"provider"` // bedrock | openai | anthropic | ollama
	Model       string `json:"model"`
	Region      string `json:"region"`      // Bedrock
	BedrockAuth string `json:"bedrockAuth"` // iam | apikey
	BaseURL     string `json:"baseUrl"`     // OpenAI-compatible or Ollama
	APIKey      string `json:"apiKey,omitempty"`
	MaxTokens   int    `json:"maxTokens"`
}

// AuditSettings controls the audit log retention.
type AuditSettings struct {
	RetentionDays int `json:"retentionDays"`
}

// ShareSettings controls read-only share links.
type ShareSettings struct {
	Enabled bool `json:"enabled"`
	MaxDays int  `json:"maxDays"`
}

func defaultSettings() Settings {
	return Settings{
		General:  GeneralSettings{PublicURL: os.Getenv("ARCHANALYSER_PUBLIC_URL"), OrgName: "", DefaultLang: "en"},
		Security: SecuritySettings{MFA: "admins", SessionHours: 12, PasswordMinLength: 12, AllowProfiles: os.Getenv("ARCHANALYSER_ALLOW_PROFILES") == "true", AllowServerIdentity: os.Getenv("ARCHANALYSER_ALLOW_SERVER_IDENTITY") == "true"},
		Scans:    ScanSettings{Workers: 2, RetentionDays: 180, DefaultRegions: "all"},
		Mail:     mailer.Config{Port: 587, Security: "starttls", FromName: "ArchAnalyser"},
		AI:       AISettings{Provider: "bedrock", Region: "eu-central-1", BedrockAuth: "iam", MaxTokens: 4096},
		Audit:    AuditSettings{RetentionDays: 365},
		Shares:   ShareSettings{Enabled: true, MaxDays: 30},
	}
}

// secrets lists the sealed fields: getter and setter on a Settings value.
var secrets = map[string]struct {
	get func(*Settings) *string
}{
	"mail.password": {func(s *Settings) *string { return &s.Mail.Password }},
	"ai.apiKey":     {func(s *Settings) *string { return &s.AI.APIKey }},
}

func (s *Server) loadSettings() error {
	set := defaultSettings()
	if _, err := s.Store.GetSetting("settings", &set); err != nil {
		return err
	}
	for _, f := range secrets {
		p := f.get(&set)
		v, err := s.Box.Open(*p)
		if err != nil {
			return err
		}
		*p = v
	}
	if set.Scans.Workers < 1 {
		set.Scans.Workers = 1
	}
	s.mu.Lock()
	s.settings = set
	s.mu.Unlock()
	return nil
}

// Settings returns the current settings (secrets in clear, server side only).
func (s *Server) Settings() Settings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.settings
}

func (s *Server) saveSettings(set Settings) error {
	sealed := set
	for _, f := range secrets {
		p := f.get(&sealed)
		v, err := s.Box.Seal(*p)
		if err != nil {
			return err
		}
		*p = v
	}
	if err := s.Store.SetSetting("settings", sealed); err != nil {
		return err
	}
	s.mu.Lock()
	s.settings = set
	s.mu.Unlock()
	return nil
}

type settingsView struct {
	Settings
	SecretsSet map[string]bool `json:"secretsSet"`
}

func (s *Server) handleGetSettings(w http.ResponseWriter, r *http.Request, a *Auth) {
	set := s.Settings()
	view := settingsView{Settings: set, SecretsSet: map[string]bool{}}
	for k, f := range secrets {
		p := f.get(&view.Settings)
		view.SecretsSet[k] = *p != ""
		*p = ""
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) handlePutSettings(w http.ResponseWriter, r *http.Request, a *Auth) {
	var in struct {
		Settings
		Clear []string `json:"clear"`
	}
	if !decode(w, r, &in) {
		return
	}
	old := s.Settings()
	next := in.Settings
	for k, f := range secrets {
		p := f.get(&next)
		cleared := false
		for _, c := range in.Clear {
			cleared = cleared || c == k
		}
		if *p == "" && !cleared {
			*p = *f.get(&old)
		}
	}
	if msg := validateSettings(&next); msg != "" {
		badRequest(w, msg)
		return
	}
	if err := s.saveSettings(next); err != nil {
		serverError(w, err)
		return
	}
	s.audit(r, a, "settings.updated", "", diffSections(old, next))
	s.handleGetSettings(w, r, a)
}

func validateSettings(s *Settings) string {
	s.General.PublicURL = strings.TrimRight(strings.TrimSpace(s.General.PublicURL), "/")
	if u := s.General.PublicURL; u != "" && !strings.HasPrefix(u, "https://") && !strings.HasPrefix(u, "http://") {
		return "the public URL must start with https:// or http://"
	}
	if !i18n.Supported(s.General.DefaultLang) {
		s.General.DefaultLang = "en"
	}
	switch s.Security.MFA {
	case "off", "admins", "all":
	default:
		return "invalid MFA policy"
	}
	if s.Security.SessionHours < 1 || s.Security.SessionHours > 720 {
		return "the session duration must be between 1 and 720 hours"
	}
	if s.Security.PasswordMinLength < 8 || s.Security.PasswordMinLength > 128 {
		return "the minimum password length must be between 8 and 128"
	}
	if s.Scans.Workers < 1 || s.Scans.Workers > 16 {
		return "parallel scans must be between 1 and 16"
	}
	if s.Scans.RetentionDays < 0 || s.Audit.RetentionDays < 0 {
		return "retention cannot be negative"
	}
	if s.Shares.MaxDays < 1 || s.Shares.MaxDays > 365 {
		return "share links must last between 1 and 365 days"
	}
	switch s.Mail.Security {
	case "starttls", "tls", "none":
	default:
		return "invalid SMTP security"
	}
	if s.Mail.Port < 0 || s.Mail.Port > 65535 {
		return "invalid SMTP port"
	}
	switch s.AI.Provider {
	case "bedrock", "openai", "anthropic", "ollama":
	default:
		return "invalid AI provider"
	}
	if s.AI.MaxTokens < 256 || s.AI.MaxTokens > 64000 {
		return "the AI token limit must be between 256 and 64000"
	}
	s.AI.BaseURL = strings.TrimRight(strings.TrimSpace(s.AI.BaseURL), "/")
	if u := s.AI.BaseURL; u != "" && !strings.HasPrefix(u, "https://") && !strings.HasPrefix(u, "http://") {
		return "the AI endpoint must start with https:// or http://"
	}
	return ""
}

func diffSections(a, b Settings) string {
	var changed []string
	if a.General != b.General {
		changed = append(changed, "general")
	}
	if a.Security != b.Security {
		changed = append(changed, "security")
	}
	if a.Scans != b.Scans {
		changed = append(changed, "scans")
	}
	if a.Mail != b.Mail {
		changed = append(changed, "mail")
	}
	if a.AI != b.AI {
		changed = append(changed, "ai")
	}
	if a.Audit != b.Audit {
		changed = append(changed, "audit")
	}
	if a.Shares != b.Shares {
		changed = append(changed, "shares")
	}
	return "sections: " + strings.Join(changed, ", ")
}

func (s *Server) handleTestMail(w http.ResponseWriter, r *http.Request, a *Auth) {
	var in struct {
		To string `json:"to"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.To == "" {
		in.To = a.User.Email
	}
	lang := a.User.Lang
	msg := s.mail(lang, i18n.T(lang, "test.subject"), i18n.T(lang, "test.body"), "", "")
	msg.To = in.To
	err := mailer.Send(s.Settings().Mail, msg)
	if err != nil {
		s.audit(r, a, "settings.mail.test", in.To, "failed: "+err.Error())
		writeError(w, http.StatusBadGateway, "mail_failed", err.Error())
		return
	}
	s.audit(r, a, "settings.mail.test", in.To, "sent")
	writeJSON(w, http.StatusOK, map[string]bool{"sent": true})
}

// identityCache remembers the server's own AWS identity (used to prefill role trust policies).
type identityCache struct {
	mu      sync.Mutex
	at      time.Time
	account string
	arn     string
	err     string
}

func (s *Server) serverIdentity(ctx context.Context) (string, string, string) {
	c := &s.identity
	c.mu.Lock()
	defer c.mu.Unlock()
	if time.Since(c.at) < 10*time.Minute {
		return c.account, c.arn, c.err
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	c.at, c.account, c.arn, c.err = time.Now(), "", "", ""
	cfg, err := awsx.Load(ctx, awsx.Options{}, nil)
	if err == nil {
		c.account, c.arn, err = engine.Identify(ctx, cfg)
	}
	if err != nil {
		c.err = "no AWS identity available on the server"
	}
	c.arn = roleARNFromSession(c.arn)
	return c.account, c.arn, c.err
}

// roleARNFromSession turns arn:aws:sts::123:assumed-role/Name/session into the role ARN.
func roleARNFromSession(arn string) string {
	if !strings.Contains(arn, ":assumed-role/") {
		return arn
	}
	parts := strings.Split(arn, ":")
	if len(parts) < 6 {
		return arn
	}
	res := strings.Split(strings.TrimPrefix(parts[5], "assumed-role/"), "/")
	if len(res) < 1 || res[0] == "" {
		return arn
	}
	return "arn:" + parts[1] + ":iam::" + parts[4] + ":role/" + res[0]
}

func (s *Server) handleSystem(w http.ResponseWriter, r *http.Request, a *Auth) {
	account, arn, idErr := s.serverIdentity(r.Context())
	var dbSize, scanBytes int64
	if fi, err := os.Stat(s.Store.Dir + "/archanalyser.db"); err == nil {
		dbSize = fi.Size()
	}
	if entries, err := os.ReadDir(s.Store.Dir + "/scans"); err == nil {
		for _, e := range entries {
			if fi, err := e.Info(); err == nil {
				scanBytes += fi.Size()
			}
		}
	}
	users, _ := s.Store.CountUsers()
	usage, err := s.Store.AIUsageSummary()
	if err != nil {
		usage = []*store.AIUsageRow{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"version": s.Version, "users": users, "dbBytes": dbSize, "scanBytes": scanBytes,
		"awsAccount": account, "awsIdentity": arn, "awsError": idErr, "trustedProxies": s.TrustedProxies,
		"aiUsage": usage,
	})
}
