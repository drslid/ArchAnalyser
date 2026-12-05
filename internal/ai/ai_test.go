package ai

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func TestNoMetadataDial(t *testing.T) {
	for addr, refused := range map[string]bool{
		"169.254.169.254:80": true,  // EC2 and ECS instance metadata
		"169.254.170.2:80":   true,  // ECS task credentials
		"[fd00:ec2::254]:80": true,  // EC2 metadata over IPv6
		"[fe80::1]:11434":    true,  // link-local
		"127.0.0.1:11434":    false, // a local Ollama stays allowed
		"10.20.0.5:443":      false,
		"[2001:db8::1]:443":  false,
		"52.94.236.248:443":  false,
	} {
		if err := noMetadata("tcp", addr, nil); (err != nil) != refused {
			t.Errorf("%s: refused=%v, err=%v", addr, refused, err)
		}
	}
}

type recorder struct {
	mu   sync.Mutex
	reqs []map[string]any
	hdrs []http.Header
	path []string
}

func (r *recorder) serve(t *testing.T, responses ...func(n int) (int, string)) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		b, _ := io.ReadAll(req.Body)
		var body map[string]any
		json.Unmarshal(b, &body)
		r.mu.Lock()
		n := len(r.reqs)
		r.reqs = append(r.reqs, body)
		r.hdrs = append(r.hdrs, req.Header.Clone())
		r.path = append(r.path, req.URL.Path)
		r.mu.Unlock()
		status, out := responses[min(n, len(responses)-1)](n)
		w.WriteHeader(status)
		io.WriteString(w, out)
	}))
}

func searchTool(calls *[]string) Tool {
	return Tool{Name: "search_resources", Description: "Find resources", Schema: map[string]any{"type": "object", "properties": map[string]any{"query": map[string]any{"type": "string"}}},
		Run: func(_ context.Context, in json.RawMessage) (string, error) {
			var q struct{ Query string }
			json.Unmarshal(in, &q)
			*calls = append(*calls, q.Query)
			return `[{"id":"lb","name":"shop-alb"}]`, nil
		}}
}

func TestAnthropicToolLoop(t *testing.T) {
	rec := &recorder{}
	srv := rec.serve(t,
		func(int) (int, string) {
			return 200, `{"content":[{"type":"text","text":"Let me look."},{"type":"tool_use","id":"t1","name":"search_resources","input":{"query":"alb"}}],"usage":{"input_tokens":10,"output_tokens":5}}`
		},
		func(int) (int, string) {
			return 200, `{"content":[{"type":"text","text":"The entry point is shop-alb."}],"usage":{"input_tokens":20,"output_tokens":7}}`
		})
	defer srv.Close()
	var calls []string
	r, err := Chat(context.Background(), Config{Provider: "anthropic", Model: "claude-x", APIKey: "k", BaseURL: srv.URL}, "system", []Message{{Role: "user", Content: "Where is the entry?"}}, []Tool{searchTool(&calls)})
	if err != nil {
		t.Fatal(err)
	}
	if r.Text != "The entry point is shop-alb." || len(calls) != 1 || calls[0] != "alb" || r.Input != 30 || r.Output != 12 {
		t.Fatalf("reply %+v calls %v", r, calls)
	}
	if rec.hdrs[0].Get("x-api-key") != "k" || rec.path[0] != "/v1/messages" || rec.reqs[0]["system"] != "system" {
		t.Fatalf("request: %v %v", rec.hdrs[0], rec.path[0])
	}
	msgs := rec.reqs[1]["messages"].([]any)
	last := msgs[len(msgs)-1].(map[string]any)["content"].([]any)[0].(map[string]any)
	if last["type"] != "tool_result" || last["tool_use_id"] != "t1" {
		t.Fatalf("tool result not sent back: %v", last)
	}
	// the assistant turn with the tool call is replayed verbatim
	if blocks := msgs[1].(map[string]any)["content"].([]any); len(blocks) != 2 {
		t.Fatalf("assistant turn: %v", msgs[1])
	}
}

func TestOpenAIAndOllama(t *testing.T) {
	rec := &recorder{}
	srv := rec.serve(t,
		func(int) (int, string) {
			return 200, `{"choices":[{"message":{"content":null,"tool_calls":[{"id":"c1","type":"function","function":{"name":"search_resources","arguments":"{\"query\":\"db\"}"}}]}}],"usage":{"prompt_tokens":3,"completion_tokens":2}}`
		},
		func(int) (int, string) {
			return 200, `{"choices":[{"message":{"content":"Found shop-db."}}]}`
		})
	defer srv.Close()
	var calls []string
	r, err := Chat(context.Background(), Config{Provider: "ollama", Model: "llama3", BaseURL: srv.URL}, "sys", []Message{{Role: "user", Content: "db?"}}, []Tool{searchTool(&calls)})
	if err != nil {
		t.Fatal(err)
	}
	if r.Text != "Found shop-db." || calls[0] != "db" || rec.path[0] != "/v1/chat/completions" {
		t.Fatalf("reply %+v calls %v path %v", r, calls, rec.path)
	}
	if rec.hdrs[0].Get("Authorization") != "" {
		t.Fatal("no key must be sent to Ollama")
	}
	msgs := rec.reqs[1]["messages"].([]any)
	if msgs[0].(map[string]any)["role"] != "system" || msgs[len(msgs)-1].(map[string]any)["role"] != "tool" {
		t.Fatalf("messages: %v", msgs)
	}
	if _, ok := rec.reqs[0]["max_tokens"]; !ok {
		t.Fatal("compatible servers get max_tokens")
	}
}

func TestBedrockAPIKeyAndOptionFallback(t *testing.T) {
	extras.Delete("anthropic.claude-test")
	rec := &recorder{}
	srv := rec.serve(t,
		func(int) (int, string) {
			return 400, `{"message":"thinking.type: disabled is not supported for this model; use thinking.type.adaptive and output_config.effort"}`
		},
		func(int) (int, string) {
			return 200, `{"output":{"message":{"role":"assistant","content":[{"reasoningContent":{"reasoningText":{"text":"","signature":"sig"}}},{"toolUse":{"toolUseId":"u1","name":"search_resources","input":{"query":"queue"}}}]}},"usage":{"inputTokens":5,"outputTokens":9}}`
		},
		func(int) (int, string) {
			return 200, `{"output":{"message":{"role":"assistant","content":[{"text":"The queue is shop-jobs."}]}},"usage":{"inputTokens":6,"outputTokens":4}}`
		})
	defer srv.Close()
	var calls []string
	r, err := Chat(context.Background(), Config{Provider: "bedrock", Model: "anthropic.claude-test", Region: "eu-central-1", BedrockAuth: "apikey", APIKey: "bk", BaseURL: srv.URL},
		"sys", []Message{{Role: "user", Content: "queue?"}}, []Tool{searchTool(&calls)})
	if err != nil {
		t.Fatal(err)
	}
	if r.Text != "The queue is shop-jobs." || calls[0] != "queue" {
		t.Fatalf("reply %+v", r)
	}
	if rec.hdrs[0].Get("Authorization") != "Bearer bk" || !strings.HasSuffix(rec.path[0], "/model/anthropic.claude-test/converse") {
		t.Fatalf("auth %q path %q", rec.hdrs[0].Get("Authorization"), rec.path[0])
	}
	first := rec.reqs[0]["additionalModelRequestFields"].(map[string]any)
	second := rec.reqs[1]["additionalModelRequestFields"].(map[string]any)
	if _, ok := first["thinking"]; !ok {
		t.Fatalf("first try disables thinking: %v", first)
	}
	if _, ok := second["output_config"]; !ok {
		t.Fatalf("fallback to a low effort: %v", second)
	}
	// the reasoning block is replayed with the tool result
	msgs := rec.reqs[2]["messages"].([]any)
	if c := msgs[1].(map[string]any)["content"].([]any); len(c) != 2 {
		t.Fatalf("assistant turn not replayed verbatim: %v", msgs[1])
	}
	if v, _ := extras.Load("anthropic.claude-test"); v != 1 {
		t.Fatalf("working option not remembered: %v", v)
	}
}

func TestProviderErrors(t *testing.T) {
	rec := &recorder{}
	srv := rec.serve(t, func(int) (int, string) { return 401, `{"error":{"message":"invalid x-api-key"}}` })
	defer srv.Close()
	_, err := Chat(context.Background(), Config{Provider: "anthropic", Model: "m", APIKey: "bad", BaseURL: srv.URL}, "s", []Message{{Role: "user", Content: "hi"}}, nil)
	if err == nil || !strings.Contains(err.Error(), "401") || !strings.Contains(err.Error(), "invalid x-api-key") {
		t.Fatalf("error %v", err)
	}
	if _, err := Chat(context.Background(), Config{Provider: "openai"}, "s", []Message{{Role: "user", Content: "hi"}}, nil); err == nil {
		t.Fatal("missing model accepted")
	}
}
