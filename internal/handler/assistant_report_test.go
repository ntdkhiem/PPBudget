package handler

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"ntdkhiem/ppbudget-go/internal/config"
	"ntdkhiem/ppbudget-go/internal/service"
)

func TestRejectMixedChatReports(t *testing.T) {
	h := New(nil, slog.Default(), &config.Config{})
	for _, body := range []string{`{"report":{},"reports":[{}]}`, `{"reports":{}}`, `{"message":"hello"}{}`} {
		req := newBalanceRequest(http.MethodPost, "/api/v1/assistant/chat", strings.NewReader(body), nil)
		rec := httptest.NewRecorder()
		h.Chat(rec, req)
		if rec.Code != 400 {
			t.Fatalf("accepted malformed request %s", body)
		}
	}
}

func TestAssistantReportOptions(t *testing.T) {
	cfg := &config.Config{AIMonthlyLimitCents: 500}
	h := New(service.New(nil, slog.Default(), cfg), slog.Default(), cfg)
	for _, tc := range []struct{ query, body, want string }{
		{"", `{"months":2}`, "Choose 3"},
		{"?tool=forecast", `{"months":6,"max_cut_percent":20}`, "Choose 3"},
		{"?tool=optimize", `{"max_cut_percent":25,"months":3}`, "cut limit"},
		{"?tool=optimize", `{"max_cut_percent":25,"goal_id":"bad"}`, "cut limit"},
		{"?tool=optimize", `{"max_cut_percent":25,"target_cents":-1}`, "cut limit"},
		{"?tool=optimize", `{"max_cut_percent":25,"target_cents":100,"goal_id":"5c1d2e3f-4a5b-4c6d-8e7f-9a0b1c2d3e4f"}`, "cut limit"},
		{"?tool=optimize", `{"max_cut_percent":25}{}`, "cut limit"},
		{"?tool=optimize", "null", "cut limit"},
		{"?tool=retirement", `{"age":101}`, "retirement assumptions"},
		{"?tool=retirement", `{"extra_monthly_cents":-1}`, "retirement assumptions"},
		{"?tool=retirement", `{"return_bps":10001}`, "retirement assumptions"},
		{"?tool=retirement", `{"annual_spend_cents":0}`, "retirement assumptions"},
		{"?tool=retirement", `{"invested":123}`, "retirement assumptions"},
		{"?tool=unknown", "{}", "supported report"},
	} {
		req := newBalanceRequest(http.MethodPost, "/api/v1/assistant/report"+tc.query, strings.NewReader(tc.body), nil)
		rec := httptest.NewRecorder()
		h.AssistantReport(rec, req)
		if rec.Code != 400 || !strings.Contains(errorMessage(t, rec), tc.want) || rec.Header().Get("Cache-Control") != "private, no-store" {
			t.Errorf("%s %s: %d %s", tc.query, tc.body, rec.Code, rec.Body)
		}
	}
}
