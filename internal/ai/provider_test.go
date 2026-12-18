package ai

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestOllamaTimeout(t *testing.T) {
	if (Selection{Provider: "ollama"}).ChatTimeout() != 3*time.Minute ||
		(Selection{Provider: "openai"}).ChatTimeout() != time.Minute ||
		(Selection{Provider: "groq"}).ChatTimeout() != time.Minute {
		t.Fatal("unexpected provider timeout")
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/show" {
			io.WriteString(w, `{"details":{"format":"gguf"}}`)
			return
		}
		io.Copy(io.Discard, r.Body)
		<-r.Context().Done()
	}))
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 250*time.Millisecond)
	defer cancel()
	o := Ollama{BaseURL: server.URL, Name: "tiny:4b"}
	if _, err := o.Generate(ctx, []Message{{Role: "user", Content: "hi"}}); err != ErrLocalTimeout {
		t.Fatalf("expected timeout, got %v", err)
	}
}

func TestOllamaLocalOnly(t *testing.T) {
	var chats int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Error("credential sent to local endpoint")
		}
		switch r.URL.Path {
		case "/api/tags":
			io.WriteString(w, `{"models":[{"name":"tiny:4b","details":{"format":"gguf"}},{"name":"big:cloud","details":{"format":"gguf"}},{"name":"alias","remote_host":"https://ollama.com","details":{"format":"gguf"}}]}`)
		case "/api/show":
			var query map[string]string
			if err := json.NewDecoder(r.Body).Decode(&query); err != nil || len(query) != 1 {
				t.Error("expected model metadata query only")
			}
			switch query["model"] {
			case "tiny:4b":
				io.WriteString(w, `{"details":{"format":"gguf"},"capabilities":["completion"]}`)
			case "alias":
				io.WriteString(w, `{"details":{"format":"gguf"},"remote_model":"remote"}`)
			case "embed":
				io.WriteString(w, `{"details":{"format":"gguf"},"capabilities":["embedding"]}`)
			default:
				http.NotFound(w, r)
			}
		case "/api/chat":
			chats++
			var req struct {
				Model    string
				Messages []Message
				Stream   *bool
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Model != "tiny:4b" || req.Stream == nil || *req.Stream || len(req.Messages) != 2 || req.Messages[0].Role != "system" || req.Messages[1].Content != "hello" {
				t.Error("unexpected local prompt", req, err)
			}
			io.WriteString(w, `{"done":true,"message":{"content":"answer","thinking":"private"},"prompt_eval_count":20,"eval_count":4}`)
		default:
			t.Error("unexpected route", r.URL.Path)
		}
	}))
	defer srv.Close()
	ctx := context.Background()
	o := Ollama{BaseURL: srv.URL, Name: "tiny:4b"}
	if names, err := o.Models(ctx); err != nil || !slices.Equal(names, []string{"tiny:4b"}) {
		t.Fatal(names, err)
	}
	if err := o.Check(ctx); err != nil {
		t.Fatal(err)
	}
	res, err := o.Generate(ctx, []Message{{Role: "user", Content: "hello"}})
	if err != nil || res.Text != "answer" || !res.UsageKnown || res.CostMicros != 0 || res.InputTokens != 20 || res.OutputTokens != 4 || o.ReserveMicros(nil) != 0 {
		t.Fatal(res, err)
	}
	for _, name := range []string{"alias", "big:cloud", "missing", "embed"} {
		o.Name = name
		if _, err := o.Generate(ctx, nil); err != ErrModel {
			t.Fatal(name, err)
		}
	}
	if chats != 1 {
		t.Fatal("unexpected prompts", chats)
	}
	for _, base := range []string{"https://ollama.com", "https://localhost.example.com", "http://localhost@external.example", "http://localhost/path", "http://localhost?param=yes"} {
		if (Ollama{BaseURL: base}).Configured() {
			t.Fatal("accepted external or invalid base", base)
		}
	}
}

func TestAccessErrorsAreSpecificAndRedacted(t *testing.T) {
	for _, tc := range []struct {
		status int
		body   string
		list   bool
		want   string
	}{
		{401, `{"error":{"code":"invalid_api_key","message":"sk-secret"}}`, true, "API key was rejected"},
		{401, `{"error":{"code":"ip_not_authorized","message":"secret"}}`, true, "outbound IP"},
		{401, `{"error":{"message":"Missing scopes: api.model.read secret"}}`, true, "List models"},
		{403, `{"error":{"code":"insufficient_permissions","message":"secret"}}`, false, "generate replies"},
		{403, `{"error":{"code":"unsupported_country_region_territory"}}`, true, "region"},
		{403, "<html>secret</html>", true, "HTTP 403"},
		{401, `{"error":{"code":"secret"}}`, true, "HTTP 401"},
	} {
		got := classifyAccess(tc.status, strings.NewReader(tc.body), tc.list).Error()
		if !strings.Contains(got, tc.want) || strings.Contains(got, "secret") {
			t.Error(got)
		}
	}
}

func TestCloudKeyFormat(t *testing.T) {
	original := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = original })
	http.DefaultTransport = responseTransport(func(*http.Request) (*http.Response, error) {
		t.Fatal("malformed key sent to provider")
		return nil, nil
	})
	for _, key := range []string{`"sk-secret"`, "'sk-secret'", "Bearer sk-secret", "OPENAI_API_KEY=sk-secret", "sk-\nsecret"} {
		if err := (OpenAI{Key: key}).Check(context.Background()); err != ErrKeyFormat {
			t.Fatal(err)
		}
	}
}

func TestGroqChatAndCloudChecks(t *testing.T) {
	original := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = original })
	status := 200
	http.DefaultTransport = responseTransport(func(req *http.Request) (*http.Response, error) {
		body := `{"error":{"message":"sensitive upstream details"}}`
		if req.Method == "GET" {
			if req.Body != nil {
				t.Fatal("connection check sent a body")
			}
			switch req.URL.String() {
			case "https://api.openai.com/v1/models":
				if req.Header.Get("Authorization") != "Bearer openai-key" {
					t.Fatal("wrong OpenAI credentials")
				}
				body = `{"data":[{"id":"gpt-5.4-mini"}]}`
			case groqBase + "/models":
				if req.Header.Get("Authorization") != "Bearer groq-key" {
					t.Fatal("wrong Groq credentials")
				}
				body = `{"data":[{"id":"openai/gpt-oss-120b"}]}`
			default:
				t.Fatal("unexpected model check")
			}
		} else {
			if req.URL.String() != groqBase+"/chat/completions" || req.Header.Get("Authorization") != "Bearer groq-key" {
				t.Fatal("unexpected chat destination")
			}
			var query struct {
				Model    string
				Messages []Message
				Max      int `json:"max_completion_tokens"`
			}
			if err := json.NewDecoder(req.Body).Decode(&query); err != nil || query.Model != "openai/gpt-oss-120b" || query.Max != maxOutput || len(query.Messages) != 2 || query.Messages[0].Role != "system" || query.Messages[1].Content != "hi" {
				t.Fatal(query, err)
			}
			if status == 200 {
				body = `{"choices":[{"finish_reason":"stop","message":{"content":"hello","reasoning":"private"}}],"usage":{"prompt_tokens":1000,"completion_tokens":100}}`
			}
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	ctx := context.Background()
	g := Groq{Key: "groq-key", Name: "openai/gpt-oss-120b"}
	if err := g.Check(ctx); err != nil {
		t.Fatal(err)
	}
	if err := (OpenAI{Key: "openai-key"}).Check(ctx); err != nil {
		t.Fatal(err)
	}
	if err := (Groq{Key: g.Key, Name: "openai/gpt-oss-20b"}).Check(ctx); err != ErrModel {
		t.Fatal(err)
	}
	if (Groq{Key: g.Key, Name: "unpriced"}).Configured() {
		t.Fatal("unexpected unpriced model")
	}
	messages := []Message{{Role: "user", Content: "hi"}}
	res, err := g.Generate(ctx, messages)
	if err != nil || res.Text != "hello" || res.CostMicros != 401 || !res.UsageKnown || g.ReserveMicros(messages) < res.CostMicros {
		t.Fatal(res, err)
	}
	for _, code := range []int{401, 403} {
		status = code
		result, err := g.Generate(ctx, messages)
		denial, ok := err.(*AccessError)
		if !ok || denial.status != code || !result.UsageKnown || strings.Contains(err.Error(), "sensitive") {
			t.Fatal(code, err, result)
		}
	}
	for code, want := range map[int]error{429: ErrRateLimit, 502: ErrProvider} {
		status = code
		result, err := g.Generate(ctx, messages)
		if err != want || result.UsageKnown != (code < 500) || result.Text != "" {
			t.Fatal(code, err, result)
		}
	}
}
