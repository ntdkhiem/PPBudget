package ai

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

type responseTransport func(*http.Request) (*http.Response, error)

func (f responseTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestOpenAIRequest(t *testing.T) {
	original := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = original })
	http.DefaultTransport = responseTransport(func(req *http.Request) (*http.Response, error) {
		if req.Method != http.MethodPost || req.URL.String() != "https://api.openai.com/v1/responses" ||
			req.Header.Get("Authorization") != "Bearer test-key" {
			t.Fatal("unexpected OpenAI request")
		}
		var body struct {
			Store     *bool
			Input     []Message
			Model     string
			MaxOutput int `json:"max_output_tokens"`
			Tools     []any
		}
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body.Store == nil || *body.Store || len(body.Tools) != 0 || body.MaxOutput != maxOutput ||
			body.Model != "gpt-5.4-mini" || len(body.Input) != 1 || body.Input[0].Content != "hello" {
			t.Fatalf("unexpected request body: %+v", body)
		}
		data := `{"status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"hello back"}]}],"usage":{"input_tokens":20,"output_tokens":10}}`
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(data))}, nil
	})
	result, err := (OpenAI{Key: "test-key"}).Generate(context.Background(), []Message{{Role: "user", Content: "hello"}})
	if err != nil || result.Text != "hello back" {
		t.Fatalf("unexpected reply: %+v, %v", result, err)
	}
}

func TestResponseUsage(t *testing.T) {
	response := `{"status":"completed","output":[{"type":"reasoning"},{"type":"message","content":[{"type":"output_text","text":"A response"}]}],"usage":{"input_tokens":1000,"input_tokens_details":{"cached_tokens":400},"output_tokens":100}}`
	result, err := decodeResponse(strings.NewReader(response))
	if err != nil || !result.UsageKnown || result.CostMicros != 930 || result.Text != "A response" {
		t.Fatalf("unexpected result: %+v, %v", result, err)
	}
	result, err = decodeResponse(strings.NewReader(strings.Replace(response, "completed", "incomplete", 1)))
	if err == nil || result.CostMicros != 930 || result.Text != "" {
		t.Fatalf("incomplete reply: %+v, %v", result, err)
	}
}

func TestOpenAILimits(t *testing.T) {
	for body, want := range map[string]error{
		`{"error":{"code":"credit_balance_exhausted","type":"insufficient_quota"}}`: ErrQuota,
		`{"error":{"code":"insufficient_quota"}}`:                                   ErrQuota,
		`{"error":{"type":"insufficient_quota"}}`:                                   ErrQuota,
		`{"error":{"code":"rate_limit_exceeded"}}`:                                  ErrRateLimit,
	} {
		if got := classifyLimit(strings.NewReader(body)); got != want {
			t.Errorf("%s: got %v, want %v", body, got, want)
		}
	}
}
