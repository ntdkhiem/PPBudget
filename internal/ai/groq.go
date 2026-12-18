package ai

import (
	"context"
	"encoding/json"
	"strings"
)

const groqBase = "https://api.groq.com/openai/v1"

type Groq struct {
	Key  string
	Name string
}

// Standard paid rates in thousandths of a microdollar per token. Apply the
// same estimate on free accounts because the API doesn't report the tier.
var groqRates = map[string]struct{ input, output int64 }{
	"openai/gpt-oss-120b": {330, 710},
	"openai/gpt-oss-20b":  {170, 360},
}

func (g Groq) Model() string { return g.Name }
func (g Groq) Configured() bool {
	_, ok := groqRates[g.Name]
	return ok && g.Key != ""
}

func (g Groq) cost(input, output int) int64 {
	rate := groqRates[g.Name]
	return (int64(input)*rate.input + int64(output)*rate.output + 999) / 1000
}

func (g Groq) ReserveMicros(messages []Message) int64 {
	return g.cost(estimatedInput(messages), maxOutput)
}

func (g Groq) Check(ctx context.Context) error {
	return checkCloud(ctx, groqBase, g.Key, g.Name)
}

func (g Groq) Generate(ctx context.Context, messages []Message) (Result, error) {
	if !g.Configured() {
		return Result{UsageKnown: true}, ErrSelection
	}
	body, err := request(ctx, groqBase+"/chat/completions", g.Key, map[string]any{
		"model": g.Name, "messages": withInstructions(messages), "max_completion_tokens": maxOutput,
		"reasoning_effort": "low", "include_reasoning": false,
	})
	if err != nil {
		return Result{UsageKnown: err != ErrProvider}, err
	}
	var response struct {
		Choices []struct {
			Message Message
			Finish  string `json:"finish_reason"`
		}
		Usage struct {
			Input  int `json:"prompt_tokens"`
			Output int `json:"completion_tokens"`
		}
	}
	if json.NewDecoder(body).Decode(&response) != nil || response.Usage.Input <= 0 || response.Usage.Output < 0 {
		return Result{}, ErrProvider
	}
	u := response.Usage
	result := Result{InputTokens: u.Input, OutputTokens: u.Output, UsageKnown: true, CostMicros: g.cost(u.Input, u.Output)}
	if len(response.Choices) == 0 || response.Choices[0].Finish != "stop" {
		return result, ErrProvider
	}
	result.Text = strings.TrimSpace(response.Choices[0].Message.Content)
	if result.Text == "" || strings.ContainsRune(result.Text, 0) {
		result.Text = ""
		return result, ErrProvider
	}
	return result, nil
}
