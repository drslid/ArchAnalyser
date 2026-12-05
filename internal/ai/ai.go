// Package ai runs a conversation with a language model that may call read-only tools.
// Providers: Amazon Bedrock (Converse API, IAM or Bedrock API key), Anthropic, any OpenAI-compatible
// API (OpenAI, Azure-compatible gateways, vLLM, LM Studio) and Ollama.
package ai

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	v4 "github.com/aws/aws-sdk-go-v2/aws/signer/v4"
	"github.com/aws/aws-sdk-go-v2/config"
)

// Config selects and authenticates the provider.
type Config struct {
	Provider    string // bedrock | anthropic | openai | ollama
	Model       string
	Region      string // Bedrock
	BedrockAuth string // iam | apikey
	BaseURL     string // OpenAI-compatible, Ollama, or a proxy for Anthropic
	APIKey      string
	MaxTokens   int
	HTTP        *http.Client
}

// Message is a turn of the visible conversation.
type Message struct {
	Role    string `json:"role"` // user | assistant
	Content string `json:"content"`
}

// Tool is a function the model may call.
type Tool struct {
	Name        string
	Description string
	Schema      map[string]any // JSON schema of the input object
	Run         func(ctx context.Context, input json.RawMessage) (string, error)
}

// Reply is the model's final answer.
type Reply struct {
	Text   string   `json:"text"`
	Tools  []string `json:"tools"`
	Input  int      `json:"inputTokens"`
	Output int      `json:"outputTokens"`
}

type call struct {
	ID    string
	Name  string
	Input json.RawMessage
}

type result struct {
	ID      string
	Content string
	Error   bool
}

type usage struct{ in, out int }

// provider speaks one API; conversations hold provider-native messages, replayed verbatim
// (some models require their reasoning blocks to be sent back with tool results).
type provider interface {
	send(ctx context.Context, system string, conv []json.RawMessage, tools []Tool) (asst json.RawMessage, text string, calls []call, u usage, err error)
	user(text string) json.RawMessage
	assistant(text string) json.RawMessage
	results(rs []result) []json.RawMessage
}

// MaxRounds bounds the tool calls of one answer.
const MaxRounds = 10

const maxToolOutput = 40000

// Chat answers the last user message of history, calling tools as the model asks.
// On error the returned reply, when not nil, still carries the tokens already used.
func Chat(ctx context.Context, c Config, system string, history []Message, tools []Tool) (*Reply, error) {
	p, err := newProvider(c)
	if err != nil {
		return nil, err
	}
	var conv []json.RawMessage
	for _, m := range history {
		if strings.TrimSpace(m.Content) == "" {
			continue
		}
		if m.Role == "assistant" {
			conv = append(conv, p.assistant(m.Content))
		} else {
			conv = append(conv, p.user(m.Content))
		}
	}
	if len(conv) == 0 {
		return nil, errors.New("empty conversation")
	}
	byName := map[string]Tool{}
	for _, t := range tools {
		byName[t.Name] = t
	}
	reply := &Reply{Tools: []string{}}
	for round := 0; round < MaxRounds; round++ {
		offer := tools
		if round == MaxRounds-1 {
			offer = nil // last round: the model must answer
		}
		asst, text, calls, u, err := p.send(ctx, system, conv, offer)
		if err != nil {
			return reply, err
		}
		reply.Input += u.in
		reply.Output += u.out
		conv = append(conv, asst)
		if len(calls) == 0 {
			reply.Text = strings.TrimSpace(text)
			return reply, nil
		}
		var rs []result
		for _, cl := range calls {
			reply.Tools = append(reply.Tools, cl.Name)
			t, ok := byName[cl.Name]
			if !ok {
				rs = append(rs, result{ID: cl.ID, Content: "unknown tool " + cl.Name, Error: true})
				continue
			}
			out, err := t.Run(ctx, cl.Input)
			if err != nil {
				rs = append(rs, result{ID: cl.ID, Content: "error: " + err.Error(), Error: true})
				continue
			}
			if len(out) > maxToolOutput {
				out = strings.ToValidUTF8(out[:maxToolOutput], "") + "\n… (truncated)"
			}
			rs = append(rs, result{ID: cl.ID, Content: out})
		}
		conv = append(conv, p.results(rs)...)
	}
	return reply, errors.New("the model did not answer after the maximum number of tool calls")
}

// noMetadata refuses link-local addresses at connection time (after DNS): the assistant URL is set by an administrator,
// but it must not turn the server into a way to read its own cloud credentials from the instance metadata service.
func noMetadata(_, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	ip := net.ParseIP(host)
	if ip == nil || ip.IsLinkLocalUnicast() || ip.Equal(net.ParseIP("fd00:ec2::254")) {
		return errors.New("link-local and instance metadata addresses are refused")
	}
	return nil
}

func newProvider(c Config) (provider, error) {
	if c.Model == "" {
		return nil, errors.New("choose a model in the settings")
	}
	if c.MaxTokens <= 0 {
		c.MaxTokens = 4096
	}
	if c.HTTP == nil {
		c.HTTP = &http.Client{Timeout: 3 * time.Minute, Transport: &http.Transport{
			Proxy:               http.ProxyFromEnvironment,
			DialContext:         (&net.Dialer{Timeout: 30 * time.Second, Control: noMetadata}).DialContext,
			TLSHandshakeTimeout: 10 * time.Second,
			ForceAttemptHTTP2:   true,
		}}
	}
	switch c.Provider {
	case "anthropic":
		if c.APIKey == "" {
			return nil, errors.New("an Anthropic API key is required")
		}
		return &anthropic{c: c}, nil
	case "openai", "ollama":
		if c.BaseURL == "" {
			if c.Provider == "ollama" {
				c.BaseURL = "http://localhost:11434"
			} else {
				c.BaseURL = "https://api.openai.com/v1"
			}
		}
		base := strings.TrimRight(c.BaseURL, "/")
		if c.Provider == "ollama" && !strings.HasSuffix(base, "/v1") {
			base += "/v1" // Ollama's OpenAI-compatible API
		}
		c.BaseURL = base
		if c.Provider == "openai" && c.APIKey == "" && strings.Contains(base, "api.openai.com") {
			return nil, errors.New("an OpenAI API key is required")
		}
		return &openai{c: c}, nil
	case "bedrock", "":
		if c.Region == "" {
			c.Region = "us-east-1"
		}
		if c.BedrockAuth == "apikey" && c.APIKey == "" {
			return nil, errors.New("a Bedrock API key is required")
		}
		return &bedrock{c: c}, nil
	}
	return nil, fmt.Errorf("unknown provider %q", c.Provider)
}

// HTTPError is a refusal of the provider, with its own message.
type HTTPError struct {
	Status int
	Body   string
}

func (e *HTTPError) Error() string {
	msg := e.Body
	var parsed struct {
		Message string `json:"message"`
		Error   any    `json:"error"`
	}
	if json.Unmarshal([]byte(e.Body), &parsed) == nil {
		switch v := parsed.Error.(type) {
		case string:
			msg = v
		case map[string]any:
			if m, ok := v["message"].(string); ok {
				msg = m
			}
		}
		if parsed.Message != "" {
			msg = parsed.Message
		}
	}
	if len(msg) > 400 {
		msg = msg[:400]
	}
	return fmt.Sprintf("the AI provider answered %d: %s", e.Status, msg)
}

func post(ctx context.Context, client *http.Client, u string, headers map[string]string, body any, sign func(*http.Request, []byte) error, out any) error {
	b, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	if sign != nil {
		if err := sign(req, b); err != nil {
			return err
		}
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("the AI provider cannot be reached: %w", err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if resp.StatusCode >= 300 {
		return &HTTPError{Status: resp.StatusCode, Body: string(data)}
	}
	return json.Unmarshal(data, out)
}

func raw(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}

func schemaOf(t Tool) map[string]any {
	if t.Schema != nil {
		return t.Schema
	}
	return map[string]any{"type": "object", "properties": map[string]any{}}
}

// Anthropic Messages API.

type anthropic struct{ c Config }

func (a *anthropic) user(text string) json.RawMessage {
	return raw(map[string]any{"role": "user", "content": text})
}

func (a *anthropic) assistant(text string) json.RawMessage {
	return raw(map[string]any{"role": "assistant", "content": text})
}

func (a *anthropic) results(rs []result) []json.RawMessage {
	var blocks []map[string]any
	for _, r := range rs {
		blocks = append(blocks, map[string]any{"type": "tool_result", "tool_use_id": r.ID, "content": r.Content, "is_error": r.Error})
	}
	return []json.RawMessage{raw(map[string]any{"role": "user", "content": blocks})}
}

func (a *anthropic) send(ctx context.Context, system string, conv []json.RawMessage, tools []Tool) (json.RawMessage, string, []call, usage, error) {
	body := map[string]any{"model": a.c.Model, "max_tokens": a.c.MaxTokens, "system": system, "messages": conv}
	if len(tools) > 0 {
		var ts []map[string]any
		for _, t := range tools {
			ts = append(ts, map[string]any{"name": t.Name, "description": t.Description, "input_schema": schemaOf(t)})
		}
		body["tools"] = ts
	}
	base := "https://api.anthropic.com"
	if a.c.BaseURL != "" {
		base = strings.TrimRight(a.c.BaseURL, "/")
	}
	var out struct {
		Content []json.RawMessage `json:"content"`
		Usage   struct {
			In  int `json:"input_tokens"`
			Out int `json:"output_tokens"`
		} `json:"usage"`
	}
	err := post(ctx, a.c.HTTP, base+"/v1/messages", map[string]string{"x-api-key": a.c.APIKey, "anthropic-version": "2023-06-01"}, body, nil, &out)
	if err != nil {
		return nil, "", nil, usage{}, err
	}
	var text strings.Builder
	var calls []call
	for _, b := range out.Content {
		var blk struct {
			Type  string          `json:"type"`
			Text  string          `json:"text"`
			ID    string          `json:"id"`
			Name  string          `json:"name"`
			Input json.RawMessage `json:"input"`
		}
		json.Unmarshal(b, &blk)
		switch blk.Type {
		case "text":
			text.WriteString(blk.Text)
		case "tool_use":
			calls = append(calls, call{ID: blk.ID, Name: blk.Name, Input: blk.Input})
		}
	}
	return raw(map[string]any{"role": "assistant", "content": out.Content}), text.String(), calls, usage{out.Usage.In, out.Usage.Out}, nil
}

// OpenAI-compatible Chat Completions API (also Ollama).

type openai struct{ c Config }

func (o *openai) user(text string) json.RawMessage {
	return raw(map[string]any{"role": "user", "content": text})
}

func (o *openai) assistant(text string) json.RawMessage {
	return raw(map[string]any{"role": "assistant", "content": text})
}

func (o *openai) results(rs []result) []json.RawMessage {
	var out []json.RawMessage
	for _, r := range rs {
		out = append(out, raw(map[string]any{"role": "tool", "tool_call_id": r.ID, "content": r.Content}))
	}
	return out
}

func (o *openai) send(ctx context.Context, system string, conv []json.RawMessage, tools []Tool) (json.RawMessage, string, []call, usage, error) {
	msgs := append([]json.RawMessage{raw(map[string]any{"role": "system", "content": system})}, conv...)
	body := map[string]any{"model": o.c.Model, "messages": msgs}
	if strings.Contains(o.c.BaseURL, "api.openai.com") {
		body["max_completion_tokens"] = o.c.MaxTokens // newer OpenAI models refuse max_tokens
	} else {
		body["max_tokens"] = o.c.MaxTokens
	}
	if len(tools) > 0 {
		var ts []map[string]any
		for _, t := range tools {
			ts = append(ts, map[string]any{"type": "function", "function": map[string]any{"name": t.Name, "description": t.Description, "parameters": schemaOf(t)}})
		}
		body["tools"] = ts
	}
	headers := map[string]string{}
	if o.c.APIKey != "" {
		headers["Authorization"] = "Bearer " + o.c.APIKey
	}
	var out struct {
		Choices []struct {
			Message json.RawMessage `json:"message"`
		} `json:"choices"`
		Usage struct {
			In  int `json:"prompt_tokens"`
			Out int `json:"completion_tokens"`
		} `json:"usage"`
	}
	if err := post(ctx, o.c.HTTP, o.c.BaseURL+"/chat/completions", headers, body, nil, &out); err != nil {
		return nil, "", nil, usage{}, err
	}
	if len(out.Choices) == 0 {
		return nil, "", nil, usage{}, errors.New("the AI provider returned no answer")
	}
	var msg struct {
		Content   *string `json:"content"`
		ToolCalls []struct {
			ID       string `json:"id"`
			Function struct {
				Name      string `json:"name"`
				Arguments string `json:"arguments"`
			} `json:"function"`
		} `json:"tool_calls"`
	}
	json.Unmarshal(out.Choices[0].Message, &msg)
	var calls []call
	for _, tc := range msg.ToolCalls {
		args := json.RawMessage(tc.Function.Arguments)
		if !json.Valid(args) {
			args = json.RawMessage(`{}`)
		}
		calls = append(calls, call{ID: tc.ID, Name: tc.Function.Name, Input: args})
	}
	text := ""
	if msg.Content != nil {
		text = *msg.Content
	}
	// replay only what the API accepts back
	asst := map[string]any{"role": "assistant", "content": text}
	if len(msg.ToolCalls) > 0 {
		var tcs []map[string]any
		for _, tc := range msg.ToolCalls {
			tcs = append(tcs, map[string]any{"id": tc.ID, "type": "function", "function": map[string]any{"name": tc.Function.Name, "arguments": tc.Function.Arguments}})
		}
		asst["tool_calls"] = tcs
	}
	return raw(asst), text, calls, usage{out.Usage.In, out.Usage.Out}, nil
}

// Amazon Bedrock Converse API, signed with SigV4 (IAM) or a Bedrock API key (bearer).

type bedrock struct {
	c     Config
	creds aws.CredentialsProvider
	once  sync.Once
	err   error
}

// extras remembers, per model, the request option that works: recent Claude models reason by default
// (reasoning tokens are billed as output); some accept thinking disabled, others only a low effort.
var extras sync.Map

var extraChoices = []map[string]any{{"thinking": map[string]any{"type": "disabled"}}, {"output_config": map[string]any{"effort": "low"}}, nil}

func (b *bedrock) user(text string) json.RawMessage {
	return raw(map[string]any{"role": "user", "content": []map[string]any{{"text": text}}})
}

func (b *bedrock) assistant(text string) json.RawMessage {
	return raw(map[string]any{"role": "assistant", "content": []map[string]any{{"text": text}}})
}

func (b *bedrock) results(rs []result) []json.RawMessage {
	var blocks []map[string]any
	for _, r := range rs {
		tr := map[string]any{"toolUseId": r.ID, "content": []map[string]any{{"text": r.Content}}}
		if r.Error {
			tr["status"] = "error"
		}
		blocks = append(blocks, map[string]any{"toolResult": tr})
	}
	return []json.RawMessage{raw(map[string]any{"role": "user", "content": blocks})}
}

func (b *bedrock) signer() (func(*http.Request, []byte) error, map[string]string, error) {
	if b.c.BedrockAuth == "apikey" {
		return nil, map[string]string{"Authorization": "Bearer " + b.c.APIKey}, nil
	}
	b.once.Do(func() {
		cfg, err := config.LoadDefaultConfig(context.Background(), config.WithRegion(b.c.Region))
		b.creds, b.err = cfg.Credentials, err
	})
	if b.err != nil {
		return nil, nil, b.err
	}
	return func(req *http.Request, body []byte) error {
		creds, err := b.creds.Retrieve(req.Context())
		if err != nil {
			return fmt.Errorf("no AWS credentials for Bedrock (server identity): %w", err)
		}
		sum := sha256.Sum256(body)
		return v4.NewSigner().SignHTTP(req.Context(), creds, req, hex.EncodeToString(sum[:]), "bedrock", b.c.Region, time.Now())
	}, nil, nil
}

func (b *bedrock) send(ctx context.Context, system string, conv []json.RawMessage, tools []Tool) (json.RawMessage, string, []call, usage, error) {
	sign, headers, err := b.signer()
	if err != nil {
		return nil, "", nil, usage{}, err
	}
	body := map[string]any{"messages": conv, "system": []map[string]any{{"text": system}}, "inferenceConfig": map[string]any{"maxTokens": b.c.MaxTokens}}
	if len(tools) > 0 {
		var ts []map[string]any
		for _, t := range tools {
			ts = append(ts, map[string]any{"toolSpec": map[string]any{"name": t.Name, "description": t.Description, "inputSchema": map[string]any{"json": schemaOf(t)}}})
		}
		body["toolConfig"] = map[string]any{"tools": ts}
	} else if hasToolBlocks(conv) {
		// the conversation holds tool calls: Bedrock wants the tool list even when none may be called
		body["toolConfig"] = map[string]any{"tools": []map[string]any{{"toolSpec": map[string]any{"name": "none", "description": "No tool is available now: answer.", "inputSchema": map[string]any{"json": map[string]any{"type": "object", "properties": map[string]any{}}}}}}}
	}
	u := fmt.Sprintf("https://bedrock-runtime.%s.amazonaws.com/model/%s/converse", b.c.Region, url.PathEscape(b.c.Model))
	if b.c.BaseURL != "" {
		// VPC endpoint or proxy
		u = strings.TrimRight(b.c.BaseURL, "/") + "/model/" + url.PathEscape(b.c.Model) + "/converse"
	}
	var out struct {
		Output struct {
			Message struct {
				Content []json.RawMessage `json:"content"`
			} `json:"message"`
		} `json:"output"`
		Usage struct {
			In  int `json:"inputTokens"`
			Out int `json:"outputTokens"`
		} `json:"usage"`
	}
	start := 0
	if v, ok := extras.Load(b.c.Model); ok {
		start = v.(int)
	}
	for i := start; i < len(extraChoices); i++ {
		if extraChoices[i] != nil {
			body["additionalModelRequestFields"] = extraChoices[i]
		} else {
			delete(body, "additionalModelRequestFields")
		}
		err = post(ctx, b.c.HTTP, u, headers, body, sign, &out)
		var he *HTTPError
		if err != nil && errors.As(err, &he) && he.Status == http.StatusBadRequest && i < len(extraChoices)-1 && mentionsOption(he.Body) {
			continue // this model refuses this option: try the next one
		}
		if err == nil {
			extras.Store(b.c.Model, i)
		}
		break
	}
	if err != nil {
		return nil, "", nil, usage{}, err
	}
	var text strings.Builder
	var calls []call
	for _, blk := range out.Output.Message.Content {
		var c struct {
			Text    *string `json:"text"`
			ToolUse *struct {
				ID    string          `json:"toolUseId"`
				Name  string          `json:"name"`
				Input json.RawMessage `json:"input"`
			} `json:"toolUse"`
		}
		json.Unmarshal(blk, &c)
		if c.Text != nil {
			text.WriteString(*c.Text)
		}
		if c.ToolUse != nil {
			calls = append(calls, call{ID: c.ToolUse.ID, Name: c.ToolUse.Name, Input: c.ToolUse.Input})
		}
	}
	return raw(map[string]any{"role": "assistant", "content": out.Output.Message.Content}), text.String(), calls, usage{out.Usage.In, out.Usage.Out}, nil
}

func mentionsOption(body string) bool {
	b := strings.ToLower(body)
	return strings.Contains(b, "thinking") || strings.Contains(b, "output_config") || strings.Contains(b, "effort") || strings.Contains(b, "additionalmodelrequestfields") || strings.Contains(b, "extraneous key")
}

func hasToolBlocks(conv []json.RawMessage) bool {
	for _, m := range conv {
		if bytes.Contains(m, []byte(`"toolUse"`)) || bytes.Contains(m, []byte(`"toolResult"`)) {
			return true
		}
	}
	return false
}
