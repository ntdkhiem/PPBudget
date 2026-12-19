package service

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"ntdkhiem/ppbudget-go/internal/ai"
	"ntdkhiem/ppbudget-go/internal/config"
	apperrors "ntdkhiem/ppbudget-go/internal/errors"
	"ntdkhiem/ppbudget-go/internal/repository"
)

type testAssistant struct {
	input []ai.Message
	fail  bool
}

func (*testAssistant) Check(context.Context) error      { return nil }
func (*testAssistant) Model() string                    { return "test" }
func (*testAssistant) ReserveMicros([]ai.Message) int64 { return 5000 }
func (p *testAssistant) Generate(_ context.Context, messages []ai.Message) (ai.Result, error) {
	p.input = messages
	if p.fail {
		return ai.Result{}, ai.ErrProvider
	}
	return ai.Result{Text: "reply", UsageKnown: true, InputTokens: 10, OutputTokens: 20, CostMicros: 3000}, nil
}

func TestAssistantIntegration(t *testing.T) {
	ctx := context.Background()
	pool := sfSetupTestDB(t)
	user := sfCreateTestUser(t, pool)
	other := sfCreateTestUser(t, pool)
	repo := repository.New(pool)
	svc := New(repo, slog.Default(), &config.Config{AIMonthlyLimitCents: 1})
	provider := &testAssistant{}
	svc.assistants["openai"] = provider
	selection := ai.Selection{Provider: "openai", Model: "test"}
	if _, err := pool.Exec(ctx, "UPDATE users SET is_admin=true WHERE id IN ($1,$2)", user, other); err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.Chat(ctx, user, "", "before consent", selection); !errors.Is(err, apperrors.ErrForbidden) || provider.input != nil {
		t.Fatal("missing opt-in check", err)
	}
	for _, id := range []string{user, other} {
		if err := svc.SetAssistant(ctx, id, true, selection, true); err != nil {
			t.Fatal(err)
		}
	}
	id, reply, err := svc.Chat(ctx, user, "", "first", selection)
	if err != nil || reply != "reply" || len(provider.input) != 1 {
		t.Fatal("first request", err)
	}
	if _, err := svc.ConversationMessages(ctx, other, id); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatal("cross-user read", err)
	}
	if _, _, err := svc.Chat(ctx, other, id, "leak", selection); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatal("cross-user chat", err)
	}
	if err := svc.DeleteConversation(ctx, other, id); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatal("cross-user delete", err)
	}
	if _, _, err := svc.Chat(ctx, user, id, "follow-up", selection); err != nil {
		t.Fatal(err)
	}
	if len(provider.input) != 3 || provider.input[0].Content != "first" || provider.input[1].Role != "assistant" {
		t.Fatal("wrong context")
	}
	if err := svc.DeleteConversation(ctx, user, id); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ConversationMessages(ctx, user, id); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatal("history survived deletion", err)
	}
	if _, _, err := svc.Chat(ctx, user, "", "over budget", selection); !errors.Is(err, repository.ErrAssistantLimit) {
		t.Fatal("limit bypass", err)
	}
	usage, err := svc.AssistantSettings(ctx, user)
	if err != nil || usage.CostMicros != 6000 || usage.Requests != 2 || usage.OutputTokens != 40 {
		t.Fatalf("usage: %+v %v", usage, err)
	}
	provider.fail = true
	if _, _, err := svc.Chat(ctx, other, "", "timeout", selection); !errors.Is(err, ai.ErrProvider) {
		t.Fatal("provider failure", err)
	}
	if list, err := svc.Conversations(ctx, other); err != nil || len(list) != 0 {
		t.Fatal("incomplete chat saved", err)
	}
	request, _, err := repo.ReserveChat(ctx, other, "", "second request", selection, provider, 10000)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.Chat(ctx, other, "", "concurrent", selection); !errors.Is(err, apperrors.ErrConflict) {
		t.Fatal("concurrent request", err)
	}
	if _, err := repo.FinishChat(ctx, other, "", request, "second request", ai.Result{UsageKnown: true}); err != nil {
		t.Fatal(err)
	}
	if usage, err := svc.AssistantSettings(ctx, other); err != nil || usage.CostMicros != 5000 {
		t.Fatal("unknown costs", usage, err)
	}
}

func TestAssistantProviderIsolation(t *testing.T) {
	ctx := context.Background()
	pool := sfSetupTestDB(t)
	user := sfCreateTestUser(t, pool)
	if _, err := pool.Exec(ctx, "UPDATE users SET is_admin=true WHERE id=$1", user); err != nil {
		t.Fatal(err)
	}
	svc := New(repository.New(pool), slog.Default(), &config.Config{AIProvider: "ollama", AIMonthlyLimitCents: 500})
	local, cloud := &testAssistant{}, &testAssistant{}
	svc.assistants["ollama"] = local
	svc.assistants["groq"] = cloud
	a, b := ai.Selection{Provider: "ollama", Model: "test"}, ai.Selection{Provider: "groq", Model: "test"}
	if prefs, err := svc.AssistantSettings(ctx, user); err != nil || prefs.Selection != a || prefs.Enabled {
		t.Fatal("initial settings", prefs, err)
	}
	if err := svc.SetAssistant(ctx, user, true, a, false); err != nil {
		t.Fatal(err)
	}
	// A slow cold start must still block overlapping requests past 90 seconds.
	var pending string
	if err := pool.QueryRow(ctx, `INSERT INTO ai_usage (user_id,provider,model,cost_micros,created_at)
		VALUES ($1,'ollama','test',0,now()-interval '100 seconds') RETURNING id`, user).Scan(&pending); err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.Chat(ctx, user, "", "overlap", a); !errors.Is(err, apperrors.ErrConflict) || local.input != nil {
		t.Fatal("local reservation expired too soon", err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM ai_usage WHERE id=$1`, pending); err != nil {
		t.Fatal(err)
	}
	id, _, err := svc.Chat(ctx, user, "", "private", a)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.SetAssistant(ctx, user, true, b, false); !errors.Is(err, ai.ErrConsent) {
		t.Fatal("cloud without consent", err)
	}
	local.fail = true
	if _, _, err := svc.Chat(ctx, user, id, "local down", a); !errors.Is(err, ai.ErrProvider) || cloud.input != nil {
		t.Fatal("unexpected fallback", err)
	}
	if err := svc.SetAssistant(ctx, user, true, b, true); err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.Chat(ctx, user, id, "leak", b); !errors.Is(err, ai.ErrThread) || cloud.input != nil {
		t.Fatal("cross-provider disclosure", err)
	}
	if _, _, err := svc.Chat(ctx, user, "", "stale tab", a); !errors.Is(err, ai.ErrChanged) || cloud.input != nil {
		t.Fatal("stale settings", err)
	}
	if _, _, err := svc.Chat(ctx, user, "", "new", b); err != nil || len(cloud.input) != 1 {
		t.Fatal("new conversation", err)
	}
	prefs, err := svc.AssistantSettings(ctx, user)
	if err != nil || prefs.Selection != b || prefs.ByProvider["ollama"].Requests != 2 || prefs.ByProvider["groq"].Requests != 1 || prefs.Requests != 3 {
		t.Fatal("provider usage", prefs, err)
	}
	chats, err := svc.Conversations(ctx, user)
	if err != nil || len(chats) != 2 || chats[0].Provider == chats[1].Provider {
		t.Fatal("conversation labels", err)
	}
	if err := svc.SetAssistant(ctx, user, false, ai.Selection{}, false); err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.Chat(ctx, user, "", "disabled", b); !errors.Is(err, apperrors.ErrForbidden) {
		t.Fatal(err)
	}
}

func TestAssistantLocalModelIntegration(t *testing.T) {
	ctx := context.Background()
	pool := sfSetupTestDB(t)
	user := sfCreateTestUser(t, pool)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/tags":
			io.WriteString(w, `{"models":[{"name":"installed:4b","details":{"format":"gguf"}}]}`)
		case "/api/show":
			io.WriteString(w, `{"details":{"format":"gguf"},"capabilities":["completion"]}`)
		case "/api/chat":
			io.WriteString(w, `{"done":true,"message":{"content":"ok"},"prompt_eval_count":18,"eval_count":1}`)
		default:
			t.Error("unexpected endpoint", r.URL.Path)
		}
	}))
	defer server.Close()
	cfg := &config.Config{AIProvider: "ollama", OllamaBaseURL: server.URL, OllamaModel: "default:4b", AIMonthlyLimitCents: 1}
	svc := New(repository.New(pool), slog.Default(), cfg)
	models, err := svc.OllamaModels(ctx)
	if err != nil || len(models) != 1 || models[0] != "installed:4b" {
		t.Fatal(models, err)
	}
	sel := ai.Selection{Provider: "ollama", Model: models[0]}
	if err := svc.SetAssistant(ctx, user, true, sel, false); !errors.Is(err, apperrors.ErrForbidden) {
		t.Fatal("non-admin enabled assistant", err)
	}
	if _, err := pool.Exec(ctx, "UPDATE users SET is_admin=true WHERE id=$1", user); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetAssistant(ctx, user, true, sel, false); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO ai_usage (user_id,provider,model,cost_micros,finalized) VALUES ($1,'openai','gpt-5.4-mini',10000,true)`, user); err != nil {
		t.Fatal(err)
	}
	if _, reply, err := svc.Chat(ctx, user, "", "hi", sel); err != nil || reply != "ok" {
		t.Fatal("local at cloud cap", reply, err)
	}
	prefs, err := svc.AssistantSettings(ctx, user)
	if err != nil || prefs.Selection != sel || prefs.CostMicros != 10000 || prefs.ByProvider["ollama"].InputTokens != 18 || prefs.ByProvider["ollama"].CostMicros != 0 {
		t.Fatal("local usage", prefs, err)
	}
	cfg.AIMonthlyLimitCents = 0
	if _, _, err := svc.Chat(ctx, user, "", "disabled", sel); !errors.Is(err, apperrors.ErrForbidden) {
		t.Fatal("zero limit", err)
	}
}

func TestAssistantReportPrivacy(t *testing.T) {
	ctx := context.Background()
	pool := sfSetupTestDB(t)
	user := sfCreateTestUser(t, pool)
	if _, err := pool.Exec(ctx, "UPDATE users SET is_admin=true WHERE id=$1", user); err != nil {
		t.Fatal(err)
	}
	svc := New(repository.New(pool), slog.Default(), &config.Config{AIMonthlyLimitCents: 500})
	p := &testAssistant{}
	svc.assistants["groq"] = p
	sel := ai.Selection{Provider: "groq", Model: "test"}
	if err := svc.SetAssistant(ctx, user, true, sel, true); err != nil {
		t.Fatal(err)
	}
	a := ReportAttachment{Tool: "spending", Month: "2024-03"}
	preview, err := svc.PreviewReport(ctx, user, a.Tool, a.Month)
	if err != nil {
		t.Fatal(err)
	}
	a.Digest = preview.Digest
	if _, _, err := svc.ChatWithReport(ctx, user, "", "review", sel, &a); !errors.Is(err, ai.ErrConsent) || p.input != nil {
		t.Fatal("cloud report without consent", err)
	}
	a.CloudConsent = true
	a.Digest = "stale"
	if _, _, err := svc.ChatWithReport(ctx, user, "", "review", sel, &a); !errors.Is(err, ErrReportChanged) || p.input != nil {
		t.Fatal("stale preview sent", err)
	}
	a.Digest = preview.Digest
	id, _, err := svc.ChatWithReport(ctx, user, "", "review", sel, &a)
	if err != nil || len(p.input) != 1 || !strings.Contains(p.input[0].Content, preview.Source) {
		t.Fatal("missing report", err)
	}
	history, err := svc.ConversationMessages(ctx, user, id)
	if err != nil || len(history) != 2 || history[0].Content != "review" || history[1].Source != preview.Source {
		t.Fatal("bad stored message", history, err)
	}
	if _, _, err := svc.Chat(ctx, user, id, "continue", sel); err != nil || len(p.input) != 3 || p.input[0].Content != "review" {
		t.Fatal("attachment replayed", err)
	}
}

func TestAssistantMultiReportPrivacy(t *testing.T) {
	ctx := context.Background()
	pool := sfSetupTestDB(t)
	user := sfCreateTestUser(t, pool)
	if _, err := pool.Exec(ctx, "UPDATE users SET is_admin=true WHERE id=$1", user); err != nil {
		t.Fatal(err)
	}
	svc := New(repository.New(pool), slog.Default(), &config.Config{AIMonthlyLimitCents: 500})
	p := &testAssistant{}
	svc.assistants["openai"] = p
	sel := ai.Selection{Provider: "openai", Model: "test"}
	if err := svc.SetAssistant(ctx, user, true, sel, true); err != nil {
		t.Fatal(err)
	}
	reports := []ReportAttachment{
		{Tool: "budget", Month: "2024-03"}, {Tool: "spending", Month: "2024-03"},
		{Tool: "budget", Month: "2024-02"}, {Tool: "goals"},
	}
	var sources []string
	for i, report := range reports {
		preview, err := svc.PreviewAttachment(ctx, user, report)
		if err != nil {
			t.Fatal(err)
		}
		reports[i].Digest = preview.Digest
		reports[i].CloudConsent = true
		sources = append(sources, preview.Source)
	}
	check := func(set []ReportAttachment, want error) {
		t.Helper()
		if _, _, err := svc.ChatWithReports(ctx, user, "", "compare", sel, set); !errors.Is(err, want) || p.input != nil {
			t.Fatalf("expected %v before provider contact, got %v", want, err)
		}
	}
	check(append(reports, ReportAttachment{Tool: "subscriptions", Month: "2024-03"}), ErrReportSet)
	check([]ReportAttachment{reports[0], reports[0]}, ErrReportSet)
	reports[3].CloudConsent = false
	check(reports, ai.ErrConsent)
	reports[3].CloudConsent = true
	if _, err := pool.Exec(ctx, "INSERT INTO wealth_goals(user_id,name,target_amount,priority) VALUES($1,'Trip',10000,1)", user); err != nil {
		t.Fatal(err)
	}
	check(reports, ErrReportChanged)
	var count int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM ai_usage WHERE user_id=$1", user).Scan(&count); err != nil || count != 0 {
		t.Fatal("invalid batch reserved usage", count, err)
	}
	updated, err := svc.PreviewAttachment(ctx, user, reports[3])
	if err != nil {
		t.Fatal(err)
	}
	reports[3].Digest = updated.Digest
	id, _, err := svc.ChatWithReports(ctx, user, "", "compare", sel, reports)
	if err != nil || len(p.input) != 1 || !strings.Contains(p.input[0].Content, "Trip") {
		t.Fatal("missing reports", err)
	}
	for _, source := range sources {
		if !strings.Contains(p.input[0].Content, source) {
			t.Fatal("missing source", source)
		}
	}
	history, err := svc.ConversationMessages(ctx, user, id)
	if err != nil || len(history) != 2 || history[0].Content != "compare" || history[1].Source != strings.Join(sources, " • ") {
		t.Fatal("unexpected stored messages", history, err)
	}
	if _, _, err := svc.Chat(ctx, user, id, "continue", sel); err != nil || len(p.input) != 3 || p.input[0].Content != "compare" {
		t.Fatal("reports replayed", err)
	}
}

// Opt in with an installed model to exercise cold starts without touching
// the regular application database or sending anything to a cloud provider.
func TestAssistantLiveOllama(t *testing.T) {
	model := os.Getenv("TEST_OLLAMA_MODEL")
	if model == "" {
		t.Skip("set TEST_OLLAMA_MODEL to run a local inference test")
	}
	ctx := context.Background()
	pool := sfSetupTestDB(t)
	user := sfCreateTestUser(t, pool)
	if _, err := pool.Exec(ctx, "UPDATE users SET is_admin=true WHERE id=$1", user); err != nil {
		t.Fatal(err)
	}
	svc := New(repository.New(pool), slog.Default(), &config.Config{
		AIProvider: "ollama", OllamaBaseURL: "http://127.0.0.1:11434", OllamaModel: model, AIMonthlyLimitCents: 1,
	})
	sel := ai.Selection{Provider: "ollama", Model: model}
	if err := svc.SetAssistant(ctx, user, true, sel, false); err != nil {
		t.Fatal(err)
	}
	acct, err := svc.repo.CreateAccount(ctx, user, "Test", "asset", "USD", 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO transactions(user_id,account_id,date,amount,description)
		VALUES ($1,$2,'2024-03-01',-4250,'synthetic')`, user, acct); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	a := ReportAttachment{Tool: "spending", Month: "2024-03"}
	preview, err := svc.PreviewReport(ctx, user, a.Tool, a.Month)
	if err != nil {
		t.Fatal(err)
	}
	a.Digest = preview.Digest
	id, answer, err := svc.ChatWithReport(ctx, user, "", "What was my March spending? Reply with the amount only.", sel, &a)
	if err != nil || id == "" || !strings.Contains(answer, "42.50") {
		t.Fatal("local chat failed", answer, err)
	}
	t.Logf("Ollama replied in %v with %q", time.Since(start), answer)
	history, err := svc.ConversationMessages(ctx, user, id)
	if err != nil || len(history) != 2 || history[1].Content != answer {
		t.Fatal("missing history", err)
	}
}
