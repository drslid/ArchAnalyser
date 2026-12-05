package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"archanalyser/internal/ai"
	"archanalyser/internal/diff"
	"archanalyser/internal/export"
	"archanalyser/internal/graph"
	"archanalyser/internal/i18n"
	"archanalyser/internal/store"
	"archanalyser/internal/tables"
	"archanalyser/internal/view"
)

var languageNames = map[string]string{"en": "English", "fr": "French", "it": "Italian", "de": "German", "es": "Spanish", "ar": "Arabic", "ru": "Russian", "pt": "Portuguese", "zh": "Chinese (simplified)"}

func systemPrompt(project, scope, lang string, g *graph.Scan) string {
	account := ""
	if len(g.Accounts) > 0 {
		account = g.Accounts[0].ID
		if g.Accounts[0].Alias != "" {
			account += " (" + g.Accounts[0].Alias + ")"
		}
	}
	if scope == "" {
		scope = "the whole account"
	}
	return fmt.Sprintf(`You are the architecture assistant of ArchAnalyser, a read-only AWS inventory tool used by software architects.
You answer questions about one scan of the AWS account %s (project %q, scanned %s), currently focused on %s.

Use the tools to look things up: never invent a resource, a relation, a port or a setting. Cite resource names exactly.
The data is metadata only: no secret values and no environment variable values were read (only their names).
"Programs" are applications detected from names and tags, "environments" are INT, REC, PROD and so on.
Links: traffic (DNS, CloudFront, load balancer rules, target groups), network (security groups allowing a source),
IAM access (what a role's policies allow), events (triggers), configuration (certificates, keys, logs).

Answer in %s, concisely, in Markdown. When asked to write a document (architecture description, DAT, review),
use headings such as Context, Components, Flows, Network and security, Data, Observability, Risks and recommendations,
and base every statement on tool results. Point out what you could not verify.`, account, project, g.StartedAt.UTC().Format("2006-01-02"), scope, languageNames[lang])
}

func jsonOut(v any) (string, error) {
	b, err := json.Marshal(v)
	return string(b), err
}

func obj(props map[string]any, required ...string) map[string]any {
	m := map[string]any{"type": "object", "properties": props}
	if len(required) > 0 {
		m["required"] = required
	}
	return m
}

func str(desc string) map[string]any { return map[string]any{"type": "string", "description": desc} }

// scanTools are the read-only functions the assistant may call on one scan.
func (s *Server) scanTools(g *graph.Scan, sc *store.Scan, a *Auth, lang string, sp view.Scope) []ai.Tool {
	scopeArgs := map[string]any{"program": str("program name (optional)"), "env": str("environment of the program (optional)")}
	scopeOf := func(in json.RawMessage) (view.Scope, map[string]bool) {
		var q struct{ Program, Env string }
		json.Unmarshal(in, &q)
		v := sp
		if q.Program != "" {
			v = view.Scope{Kind: "program", Program: q.Program, Env: q.Env}
		}
		if v.Kind == "" || v.Kind == "all" {
			return view.Scope{Kind: "all"}, nil
		}
		m, _ := view.Scoped(g, v)
		return v, m
	}
	return []ai.Tool{
		{Name: "get_outline", Description: "Programs and their environments, entry points, VPCs, tag keys, resource counts by type and findings of the scan.",
			Run: func(context.Context, json.RawMessage) (string, error) {
				o := view.BuildOutline(g)
				if len(o.Entries) > 150 {
					o.Entries = o.Entries[:150]
				}
				return jsonOut(o)
			}},
		{Name: "search_resources", Description: "Find resources by name, identifier or type. Returns up to 20 matches with their IDs.",
			Schema: obj(map[string]any{"query": str("text to look for")}, "query"),
			Run: func(_ context.Context, in json.RawMessage) (string, error) {
				var q struct{ Query string }
				json.Unmarshal(in, &q)
				return jsonOut(view.Search(g, q.Query, 20))
			}},
		{Name: "get_resource", Description: "Everything known about one resource: properties, tags, relations in and out, findings and the flows that cross it.",
			Schema: obj(map[string]any{"id": str("resource ID from search_resources or another tool")}, "id"),
			Run: func(_ context.Context, in json.RawMessage) (string, error) {
				var q struct{ ID string }
				json.Unmarshal(in, &q)
				d := view.NodeDetail(g, q.ID)
				if d == nil {
					return "", errors.New("no resource with this ID")
				}
				if len(d.Relations) > 120 {
					d.Relations = d.Relations[:120]
				}
				if len(d.Flows) > 15 {
					d.Flows = d.Flows[:15]
				}
				return jsonOut(d)
			}},
		{Name: "get_diagram", Description: "The architecture diagram as nodes (with their container: region, VPC, subnet tier) and links (traffic, network, access, event, config). Level 1 is an overview, 2 adds target groups and network gateways, 3 is detailed.",
			Schema: obj(map[string]any{"program": str("program name (optional)"), "env": str("environment (optional)"), "level": map[string]any{"type": "integer", "minimum": 1, "maximum": 3}}),
			Run: func(_ context.Context, in json.RawMessage) (string, error) {
				var q struct{ Level int }
				json.Unmarshal(in, &q)
				v, _ := scopeOf(in)
				vw := view.Build(g, view.Options{Level: q.Level, Scope: v, MaxNodes: 250})
				type n struct{ ID, Type, Name, Sub, Parent, Env string }
				type e struct{ From, To, Class, Label string }
				out := struct {
					Nodes     []n
					Groups    []view.Group
					Links     []e
					Truncated bool
				}{Groups: vw.Groups, Truncated: vw.Truncated}
				for _, x := range vw.Nodes {
					out.Nodes = append(out.Nodes, n{x.ID, x.Type, x.Name, x.Sub, x.Parent, x.Env})
				}
				for _, x := range vw.Edges {
					out.Links = append(out.Links, e{x.Source, x.Target, x.Class, x.Label})
				}
				return jsonOut(out)
			}},
		{Name: "get_table", Description: "A table of the scan: services (with roles, images, network), lb-rules (load balancer listeners and rules), target-groups, sg-rules (security group rules), iam-roles, flows (entry to compute), resources, findings, permissions (refused AWS calls). At most 200 rows.",
			Schema: obj(map[string]any{"name": map[string]any{"type": "string", "enum": tables.Names}, "program": scopeArgs["program"], "env": scopeArgs["env"]}, "name"),
			Run: func(_ context.Context, in json.RawMessage) (string, error) {
				var q struct{ Name string }
				json.Unmarshal(in, &q)
				_, scope := scopeOf(in)
				t := tables.Build(g, q.Name, lang, scope)
				if t == nil {
					return "", errors.New("unknown table")
				}
				total := len(t.Rows)
				if total > 200 {
					t.Rows = t.Rows[:200]
				}
				return jsonOut(map[string]any{"columns": t.Columns, "rows": t.Rows, "total": total})
			}},
		{Name: "get_security_matrix", Description: "Inbound security group matrix: which sources (Internet, address ranges, prefix lists, other groups) may reach which security groups in use, on which ports.",
			Schema: obj(scopeArgs),
			Run: func(_ context.Context, in json.RawMessage) (string, error) {
				_, scope := scopeOf(in)
				return jsonOut(tables.SGMatrix(g, scope))
			}},
		{Name: "get_recommendations", Description: "Improvements for the scope: tag coverage, tags to add to each resource (program, environment), naming inconsistencies, findings grouped by check.",
			Schema: obj(scopeArgs),
			Run: func(_ context.Context, in json.RawMessage) (string, error) {
				v, _ := scopeOf(in)
				cl, _ := s.classifier(sc.ProjectID)
				rec := cl.Recommend(g, recommendScope(g, v))
				if len(rec.Suggestions) > 100 {
					rec.Suggestions = rec.Suggestions[:100]
				}
				return jsonOut(rec)
			}},
		{Name: "compare_environments", Description: "Differences between two environments of a program: resources only in one, settings that differ, links that differ.",
			Schema: obj(map[string]any{"program": str("program name"), "a": str("first environment, e.g. INT"), "b": str("second environment, e.g. PROD")}, "program", "a", "b"),
			Run: func(_ context.Context, in json.RawMessage) (string, error) {
				var q struct{ Program, A, B string }
				json.Unmarshal(in, &q)
				cl, _ := s.classifier(sc.ProjectID)
				return jsonOut(diff.Envs(g, q.Program, q.A, q.B, cl.EnvWord))
			}},
		{Name: "compare_with_previous_scan", Description: "What changed since the previous finished scan of the project: resources added, removed and changed, new and resolved findings.",
			Run: func(context.Context, json.RawMessage) (string, error) {
				prev, err := s.previousScan(sc)
				if err != nil {
					return "", err
				}
				pg, _, err := s.load(prev)
				if err != nil {
					return "", errors.New("the previous scan is no longer stored")
				}
				return jsonOut(diff.Scans(pg, g, nil))
			}},
		{Name: "get_markdown_summary", Description: "A ready-made Markdown summary (key figures, Mermaid diagram, main tables) of the scope; a good start for a document.",
			Schema: obj(scopeArgs),
			Run: func(_ context.Context, in json.RawMessage) (string, error) {
				v, scope := scopeOf(in)
				var b strings.Builder
				err := export.Markdown(&b, g, scope, view.Build(g, view.Options{Level: 1, Scope: v}), export.Meta{Scope: export.ScopeLabel(g, v), Lang: lang})
				return b.String(), err
			}},
	}
}

func (s *Server) previousScan(sc *store.Scan) (*store.Scan, error) {
	scans, err := s.Store.ListScans(sc.ProjectID, 500)
	if err != nil {
		return nil, err
	}
	// newest first: the previous finished scan is the first one listed after sc
	seen := false
	for _, o := range scans {
		if o.ID == sc.ID {
			seen = true
			continue
		}
		if o.Status == store.ScanDone && (seen || o.CreatedAt < sc.CreatedAt) {
			return o, nil
		}
	}
	return nil, errors.New("there is no earlier finished scan of this project")
}

func aiConfig(set AISettings) ai.Config {
	return ai.Config{Provider: set.Provider, Model: set.Model, Region: set.Region, BedrockAuth: set.BedrockAuth, BaseURL: set.BaseURL, APIKey: set.APIKey, MaxTokens: set.MaxTokens}
}

// aiProviderLabel tells users where their questions go (no secret: provider, region or host).
func aiProviderLabel(set AISettings) string {
	if !set.Enabled {
		return ""
	}
	host := func(def string) string {
		if u, err := url.Parse(set.BaseURL); err == nil && u.Host != "" {
			return u.Host
		}
		return def
	}
	switch set.Provider {
	case "bedrock":
		return "Amazon Bedrock (" + set.Region + ")"
	case "anthropic":
		return "Anthropic (" + host("api.anthropic.com") + ")"
	case "ollama":
		return "Ollama (" + host("localhost:11434") + ")"
	}
	return host("api.openai.com")
}

func (s *Server) addUsage(a *Auth, set AISettings, reply *ai.Reply, purpose string) {
	if reply == nil || reply.Input+reply.Output == 0 {
		return
	}
	s.Store.AddAIUsage(store.AIUsage{UserID: a.User.ID, Provider: set.Provider, Model: set.Model, InputTokens: reply.Input, OutputTokens: reply.Output, Purpose: purpose})
}

func (s *Server) handleChat(w http.ResponseWriter, r *http.Request, a *Auth) {
	sc, p := s.scan(w, a, r.PathValue("id"), false)
	if sc == nil {
		return
	}
	set := s.Settings().AI
	if !set.Enabled {
		writeError(w, http.StatusConflict, "ai_disabled", "the assistant is not enabled")
		return
	}
	var in struct {
		view.Scope
		Messages []ai.Message `json:"messages"`
		Lang     string       `json:"lang"`
	}
	if !decode(w, r, &in) {
		return
	}
	if len(in.Messages) == 0 || len(in.Messages) > 40 || in.Messages[len(in.Messages)-1].Role != "user" {
		badRequest(w, "send the conversation, ending with a question")
		return
	}
	for _, m := range in.Messages {
		if len(m.Content) > 20000 {
			badRequest(w, "a message is too long")
			return
		}
	}
	if !s.limiter.allow("ai:"+a.User.ID, 60, time.Hour) {
		writeError(w, http.StatusTooManyRequests, "rate_limited", "too many questions, try again later")
		return
	}
	g := s.loadScan(w, sc)
	if g == nil {
		return
	}
	lang := i18n.Pick(in.Lang, a.User.Lang)
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Minute)
	defer cancel()
	reply, err := ai.Chat(ctx, aiConfig(set), systemPrompt(p.Name, export.ScopeLabel(g, in.Scope), lang, g), in.Messages, s.scanTools(g, sc, a, lang, in.Scope))
	s.addUsage(a, set, reply, "chat")
	if err != nil {
		s.audit(r, a, "ai.chat", p.Name, "failed: "+err.Error())
		writeError(w, http.StatusBadGateway, "ai_failed", err.Error())
		return
	}
	s.audit(r, a, "ai.chat", p.Name, fmt.Sprintf("%s, %d tool calls, %d+%d tokens", sc.ID, len(reply.Tools), reply.Input, reply.Output))
	writeJSON(w, http.StatusOK, reply)
}

func (s *Server) handleTestAI(w http.ResponseWriter, r *http.Request, a *Auth) {
	set := s.Settings().AI
	ctx, cancel := context.WithTimeout(r.Context(), time.Minute)
	defer cancel()
	reply, err := ai.Chat(ctx, aiConfig(set), "Answer with one short sentence.", []ai.Message{{Role: "user", Content: "Say that the connection works."}}, nil)
	s.addUsage(a, set, reply, "test")
	if err != nil {
		s.audit(r, a, "settings.ai.test", set.Provider, "failed: "+err.Error())
		writeError(w, http.StatusBadGateway, "ai_failed", err.Error())
		return
	}
	s.audit(r, a, "settings.ai.test", set.Provider, "ok")
	writeJSON(w, http.StatusOK, map[string]any{"text": reply.Text, "inputTokens": reply.Input, "outputTokens": reply.Output})
}
