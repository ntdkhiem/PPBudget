package service

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"ntdkhiem/ppbudget-go/internal/ai"
	"ntdkhiem/ppbudget-go/internal/config"
	"ntdkhiem/ppbudget-go/internal/domain"
	apperrors "ntdkhiem/ppbudget-go/internal/errors"
	"ntdkhiem/ppbudget-go/internal/repository"
	"ntdkhiem/ppbudget-go/pkg/money"
)

func TestForecastCompare(t *testing.T) {
	today := time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC)
	cash := money.Money(100000)
	in := repository.ForecastInputs{
		OpeningCash: &cash,
		History: []domain.PlanningMonth{
			{Month: monthStart(today, -3)},
			{Month: monthStart(today, -2), Income: 300000, Outflow: 261000, SubscriptionOutflow: 1000},
			{Month: monthStart(today, -1), Income: 300000, Outflow: 241000, SubscriptionOutflow: 1000},
		},
		Subscriptions: []domain.Subscription{{Amount: 1000, BillingCycle: "monthly", NextBillingDate: today, LastPaidDate: &today}},
		Planned:       []domain.PlannedExpense{{Amount: 20000, TargetDate: forecastDate(today, 1)}},
	}
	o := ForecastOptions{Months: 3, Scenarios: []CashScenario{{SpendingDelta: -20000}, {IncomeDelta: 10000, Purchase: 200000, PurchaseMonth: 2}}}
	rep, err := forecastReport(in, o, today)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Rows) != 3 || rep.Rows[0][0] != "2026-02-28" || rep.Rows[1][0] != "2026-03-31" || rep.Rows[0][2] != "$10.00" || rep.Rows[0][4] != "$2710.00" {
		t.Fatal(rep.Rows)
	}
	base, a, b := rep.Projections[0], rep.Projections[1], rep.Projections[2]
	if base.EndingCash != "$2270.00" || a.EndingCash != "$2870.00" || a.Difference != "$600.00" || b.EndingCash != "$570.00" || b.Difference != "-$1700.00" || b.FirstShortfall != "2026-03-31" {
		t.Fatal(rep.Projections)
	}
	if !strings.Contains(rep.Note, "Limited history") {
		t.Fatal(rep.Note)
	}
	for _, n := range []int{6, 12} {
		rep, err := forecastReport(in, ForecastOptions{Months: n}, today)
		if err != nil || len(rep.Rows) != n || len(rep.Projections) != 1 {
			t.Fatal(rep, err)
		}
	}
}

func TestForecastBillingCycles(t *testing.T) {
	start := time.Date(2025, 2, 1, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 1, -1)
	paid := end.AddDate(0, 0, -1)
	for _, tc := range []struct {
		cycle  string
		anchor time.Time
		paid   *time.Time
		want   money.Money
	}{
		{"weekly", start.AddDate(0, 0, -700), nil, 400},
		{"monthly", start.AddDate(0, 0, -1), nil, 100},
		{"monthly", start.AddDate(0, 0, -1), &paid, 0},
		{"yearly", time.Date(2024, 2, 29, 0, 0, 0, 0, time.UTC), nil, 100},
		{"yearly", start.AddDate(1, 0, 0), nil, 0},
	} {
		s := domain.Subscription{Amount: 100, BillingCycle: tc.cycle, NextBillingDate: tc.anchor, LastPaidDate: tc.paid}
		if got := subscriptionTotal(s, start, end); got != tc.want {
			t.Errorf("%s got %d want %d", tc.cycle, got, tc.want)
		}
	}
}

func TestForecastOpeningAndBoundaries(t *testing.T) {
	today := time.Date(2027, 12, 31, 0, 0, 0, 0, time.UTC)
	cash, override := money.Money(100000), money.Money(-100)
	in := repository.ForecastInputs{
		OpeningCash: &cash,
		History:     []domain.PlanningMonth{{Month: monthStart(today, -1), Income: 500}},
		Planned: []domain.PlannedExpense{
			{Amount: 100, TargetDate: today},
			{Amount: 200, TargetDate: forecastDate(today, 1)},
			{Amount: 300, TargetDate: forecastDate(today, 1).AddDate(0, 0, 1)},
			{Amount: 400, TargetDate: forecastDate(today, 3).AddDate(0, 0, 1)},
		},
	}
	report, err := forecastReport(in, ForecastOptions{Months: 3, OpeningCash: &override}, today)
	if err != nil {
		t.Fatal(err)
	}
	if report.Rows[1][0] != "2028-02-29" || report.Rows[0][3] != "$3.00" || report.Rows[1][3] != "$3.00" {
		t.Fatal(report.Rows)
	}
	if report.Projections[0].FirstShortfall != "2027-12-31" || report.Projections[0].EndingCash != "$8.00" {
		t.Fatal(report.Projections)
	}
}

func TestForecastValidation(t *testing.T) {
	for _, o := range []ForecastOptions{
		{Months: 4},
		{Months: 3, Scenarios: []CashScenario{{}, {}, {}}},
		{Months: 6, Scenarios: []CashScenario{{Purchase: 100, PurchaseMonth: 7}}},
		{Months: 3, Scenarios: []CashScenario{{Purchase: -1}}},
		{Months: 3, Scenarios: []CashScenario{{SpendingDelta: 1 << 61}}},
	} {
		if o.valid() {
			t.Fatal("invalid forecast accepted", o)
		}
	}
	today := time.Now().UTC()
	in := repository.ForecastInputs{}
	o := ForecastOptions{Months: 6}
	if _, err := forecastReport(in, o, today); err != ErrForecastCash {
		t.Fatal(err)
	}
	zero := money.Money(0)
	o.OpeningCash = &zero
	if _, err := forecastReport(in, o, today); err != ErrForecastHistory {
		t.Fatal(err)
	}
	in.History = []domain.PlanningMonth{{Month: monthStart(today, -1), Outflow: 100}}
	o.Scenarios = []CashScenario{{SpendingDelta: -101}}
	if _, err := forecastReport(in, o, today); err != ErrForecastNegative {
		t.Fatal(err)
	}
}

func TestAssistantForecastIntegration(t *testing.T) {
	pool := sfSetupTestDB(t)
	ctx := context.Background()
	user, other := sfCreateTestUser(t, pool), sfCreateTestUser(t, pool)
	svc := New(repository.New(pool), slog.Default(), &config.Config{AIMonthlyLimitCents: 500})
	p := &testAssistant{}
	svc.assistants["openai"] = p
	sel := ai.Selection{Provider: "openai", Model: "test"}
	req := ReportAttachment{Tool: "forecast", Forecast: &ForecastOptions{Months: 3, Scenarios: []CashScenario{{Purchase: 1000, PurchaseMonth: 1}}}}
	if _, err := svc.PreviewAttachment(ctx, user, req); !errors.Is(err, apperrors.ErrForbidden) {
		t.Fatal(err)
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("UPDATE users SET is_admin=true,assistant_enabled=true,assistant_provider='openai',assistant_model='test' WHERE id=$1", user)
	account := func(owner, role string, opening int64) string {
		id, err := svc.repo.CreateAccount(ctx, owner, "private account", "asset", "USD", opening, &role)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	acct := account(user, "checking", 100000)
	account(user, "savings", 10000)
	account(user, "investment", 999999)
	account(other, "checking", 999999)
	today := time.Now().UTC().Truncate(24 * time.Hour)
	prev := monthStart(today, -1)
	exec(`INSERT INTO wealth_profiles(user_id,override_monthly_income) VALUES($1,20000)`, user)
	exec(`INSERT INTO planned_expenses(user_id,label,amount,target_date) VALUES($1,'private expense',2000,$2)`, user, today.AddDate(0, 0, 3))
	var sub string
	if err := pool.QueryRow(ctx, `INSERT INTO subscriptions(user_id,name,amount,billing_cycle,next_billing_date) VALUES($1,'private sub',1000,'monthly',$2) RETURNING id`, user, today.AddDate(0, 0, 7)).Scan(&sub); err != nil {
		t.Fatal(err)
	}
	exec(`INSERT INTO transactions(user_id,account_id,date,amount,description,subscription_id)
		VALUES ($1,$2,$3,12000,'private pay',NULL),($1,$2,$3,-6000,'private item',NULL),($1,$2,$3,-1000,'private bill',$4)`, user, acct, prev, sub)
	preview, err := svc.PreviewAttachment(ctx, user, req)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(preview)
	if strings.Contains(string(data), "private") || strings.Contains(string(data), user) || !strings.Contains(preview.Note, "$1150.00") || preview.Rows[0][1] != "$200.00" || preview.Rows[0][4] != "$90.00" || preview.Projections[1].Difference != "-$10.00" {
		t.Fatal(string(data))
	}
	req.Digest = preview.Digest
	if _, _, err := svc.ChatWithReport(ctx, user, "", "compare", sel, &req); err != ai.ErrConsent || p.input != nil {
		t.Fatal("missing consent", err)
	}
	req.CloudConsent = true
	req.Forecast.Scenarios[0].Purchase++
	if _, _, err := svc.ChatWithReport(ctx, user, "", "compare", sel, &req); err != ErrReportChanged || p.input != nil {
		t.Fatal("stale preview", err)
	}
	req.Forecast.Scenarios[0].Purchase--
	id, _, err := svc.ChatWithReport(ctx, user, "", "compare", sel, &req)
	if err != nil || len(p.input) != 1 || !strings.Contains(p.input[0].Content, "-$10.00") {
		t.Fatal("forecast not sent", err)
	}
	history, err := svc.ConversationMessages(ctx, user, id)
	if err != nil || len(history) != 2 || history[0].Content != "compare" || history[1].Source != preview.Source {
		t.Fatal(history, err)
	}
}
