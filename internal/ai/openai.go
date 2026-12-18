package ai

import (
	"context"
	"encoding/json"
	"io"
	"strings"
)

type OpenAI struct {
	Key string
}

func (OpenAI) Model() string { return "gpt-5.4-mini" }

// Standard rates in thousandths of a microdollar per token. Round up once.
func cost(input, cached, output int) int64 {
	return (int64(input-cached)*750 + int64(cached)*75 + int64(output)*4500 + 999) / 1000
}

func (OpenAI) ReserveMicros(messages []Message) int64 {
	return cost(estimatedInput(messages), 0, maxOutput)
}

func (o OpenAI) Check(ctx context.Context) error {
	return checkCloud(ctx, "https://api.openai.com/v1", o.Key, o.Model())
}

func (o OpenAI) Generate(ctx context.Context, messages []Message) (Result, error) {
	body, err := request(ctx, "https://api.openai.com/v1/responses", o.Key, map[string]any{
		"model": o.Model(), "instructions": instructions, "input": messages,
		"store": false, "max_output_tokens": maxOutput, "service_tier": "default",
		"reasoning": map[string]string{"effort": "low"},
	})
	if err != nil {
		return Result{UsageKnown: err != ErrProvider}, err
	}
	return decodeResponse(body)
}

func decodeResponse(body io.Reader) (Result, error) {
	var response struct {
		Status string
		Output []struct {
			Type    string
			Content []struct{ Type, Text, Refusal string }
		}
		Usage *struct {
			Input   int `json:"input_tokens"`
			Output  int `json:"output_tokens"`
			Details struct {
				Cached int `json:"cached_tokens"`
			} `json:"input_tokens_details"`
		}
	}
	if err := json.NewDecoder(body).Decode(&response); err != nil || response.Usage == nil {
		return Result{}, ErrProvider
	}
	u := response.Usage
	if u.Input <= 0 || u.Output < 0 || u.Details.Cached < 0 || u.Details.Cached > u.Input {
		return Result{}, ErrProvider
	}
	result := Result{InputTokens: u.Input, OutputTokens: u.Output, UsageKnown: true, CostMicros: cost(u.Input, u.Details.Cached, u.Output)}
	if response.Status != "completed" {
		return result, ErrProvider
	}
	var parts []string
	for _, item := range response.Output {
		if item.Type != "message" {
			continue
		}
		for _, part := range item.Content {
			switch part.Type {
			case "output_text":
				parts = append(parts, part.Text)
			case "refusal":
				parts = append(parts, part.Refusal)
			}
		}
	}
	result.Text = strings.TrimSpace(strings.Join(parts, "\n"))
	if result.Text == "" {
		return result, ErrProvider
	}
	return result, nil
}
