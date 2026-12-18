package ai

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"
)

// Never forward local prompts through a system HTTP proxy.
var localTransport = &http.Transport{}

func localError(ctx context.Context) error {
	if ctx.Err() == context.DeadlineExceeded {
		return ErrLocalTimeout
	}
	return ErrLocal
}

type Ollama struct {
	BaseURL string
	Name    string
}

func (o Ollama) Model() string               { return o.Name }
func (Ollama) ReserveMicros([]Message) int64 { return 0 }

func (o Ollama) Configured() bool {
	u, err := url.Parse(o.BaseURL)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.User == nil &&
		u.Path == "" && u.RawQuery == "" && u.Fragment == "" &&
		slices.Contains([]string{"localhost", "127.0.0.1", "::1", "host.docker.internal"}, u.Hostname())
}

type ollamaModel struct {
	Name        string
	RemoteHost  string `json:"remote_host"`
	RemoteModel string `json:"remote_model"`
	Details     struct{ Format string }
}

func (m ollamaModel) local() bool {
	return m.RemoteHost == "" && m.RemoteModel == "" && m.Details.Format != "" && !strings.Contains(strings.ToLower(m.Details.Format), "cloud")
}

func localName(name string) bool {
	return name != "" && len(name) <= 256 && !strings.ContainsAny(name, " \t\r\n\x00") && !strings.Contains(strings.ToLower(name), "cloud")
}

func (o Ollama) Models(ctx context.Context) ([]string, error) {
	if !o.Configured() {
		return nil, ErrSelection
	}
	body, err := request(ctx, o.BaseURL+"/api/tags", "", nil)
	if err != nil {
		return nil, localError(ctx)
	}
	var list struct{ Models []ollamaModel }
	if json.NewDecoder(body).Decode(&list) != nil {
		return nil, ErrLocal
	}
	names := []string{}
	for _, m := range list.Models {
		if localName(m.Name) && m.local() {
			names = append(names, m.Name)
		}
	}
	slices.Sort(names)
	return names, nil
}

// Ollama can proxy cloud models through a local endpoint. Check metadata
// on every send so a removed or replaced model fails closed.
func (o Ollama) Check(ctx context.Context) error {
	if !o.Configured() {
		return ErrSelection
	}
	if !localName(o.Name) {
		return ErrModel
	}
	body, err := request(ctx, o.BaseURL+"/api/show", "", map[string]string{"model": o.Name})
	if err == ErrModel {
		return ErrModel
	}
	if err != nil {
		return localError(ctx)
	}
	var model struct {
		ollamaModel
		Capabilities []string
	}
	if json.NewDecoder(body).Decode(&model) != nil || !model.local() ||
		(len(model.Capabilities) > 0 && !slices.Contains(model.Capabilities, "completion")) {
		return ErrModel
	}
	return nil
}

func (o Ollama) Generate(ctx context.Context, messages []Message) (Result, error) {
	result := Result{UsageKnown: true}
	if err := o.Check(ctx); err != nil {
		return result, err
	}
	body, err := request(ctx, o.BaseURL+"/api/chat", "", map[string]any{
		"model": o.Name, "messages": withInstructions(messages), "stream": false, "think": false,
		"options": map[string]int{"num_predict": maxOutput, "num_ctx": 8192},
	})
	if err != nil {
		return result, localError(ctx)
	}
	var response struct {
		Message Message
		Done    bool
		Reason  string `json:"done_reason"`
		Input   int    `json:"prompt_eval_count"`
		Output  int    `json:"eval_count"`
	}
	if json.NewDecoder(body).Decode(&response) != nil || !response.Done || response.Input < 0 || response.Output < 0 {
		return result, ErrLocal
	}
	result.InputTokens = response.Input
	result.OutputTokens = response.Output
	if response.Reason == "length" {
		return result, ErrLocalLength
	}
	if strings.TrimSpace(response.Message.Content) == "" || strings.ContainsRune(response.Message.Content, 0) {
		return result, ErrLocal
	}
	result.Text = strings.TrimSpace(response.Message.Content)
	return result, nil
}
