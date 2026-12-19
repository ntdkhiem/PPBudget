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

func TestSavingsPlan(t *testing.T) {
	today := time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)
	in := repository.SavingsInputs{
		History: []domain.PlanningMonth{
			{Month: monthStart(today, -3)},
			{Month: monthStart(today, -2), Income: 100000, Outflow: 95000},
			{Month: monthStart(today, -1), Income: 100000, Outflow: 95000},
		},
		Wants: []repository.WantSpending{
			{Name: "Hobbies", Budget: 15000, Spent: 20000},
			{Name: "Dining", Budget: 15000, Spent: 40000, Linked: 8000},
			{Name: "Games", Budget: 9000, Spent: 20000},
		},
	}
	opts := SavingsOptions{MaxCutPercent: 25}
	plan, err := savingsPlan(in, opts, today)
	if err != nil {
		t.Fatal(err)
	}
	s := plan.Savings
	if s.Target != "$60.00" || s.Reduction != "$50.00" || s.Gap != "$10.00" || s.Before != "$50.00" || s.After != "$100.00" {
		t.Fatal(s)
	}
	if plan.Rows[0][0] != "Dining" || plan.Rows[0][3] != "$40.00" || plan.Rows[0][5] != "$10.00" || plan.Rows[1][3] != "$10.00" || plan.Rows[2][3] != "$0.00" {
		t.Fatal(plan.Rows)
	}
	for _, tc := range []struct {
		amount   money.Money
		cut, gap string
	}{
		{2501, "$25.01", "$0.00"}, {6000, "$60.00", "$0.00"}, {9999, "$90.00", "$9.99"},
	} {
		opts.Target = &tc.amount
		p, err := savingsPlan(in, opts, today)
		if err != nil || p.Savings.Reduction != tc.cut || p.Savings.Gap != tc.gap {
			t.Fatal(p.Savings, err)
		}
	}
	opts.Target = nil
	due := monthStart(today, 2)
	in.Goal = &domain.Goal{Name: "Trip", TargetAmount: 20001, CurrentAmount: 5000, TargetDate: &due}
	plan, err = savingsPlan(in, opts, today)
	if err != nil || plan.Savings.Target != "$25.01" || plan.Savings.After != "$75.01" || !strings.Contains(plan.Savings.Goal, "$75.01/month") {
		t.Fatal(plan.Savings, err)
	}
	in.History[1].Income = 80000
	plan, err = savingsPlan(in, opts, today)
	if err != nil || plan.Savings.Before != "-$50.00" || plan.Savings.Target != "$125.01" || plan.Savings.Gap != "$35.01" {
		t.Fatal(plan.Savings, err)
	}
	in.Goal.CurrentAmount = 20001
	plan, err = savingsPlan(in, opts, today)
	if err != nil || plan.Savings.Reduction != "$0.00" {
		t.Fatal(plan.Savings, err)
	}
	in.Goal.TargetDate = &today
	if _, err = savingsPlan(in, opts, today); err != repository.ErrSavingsGoal {
		t.Fatal(err)
	}
	in.Goal = nil
	in.Wants = nil
	plan, err = savingsPlan(in, opts, today)
	if err != nil || len(plan.Rows) != 0 || !strings.Contains(plan.Note, "No recurring") {
		t.Fatal(plan, err)
	}
	in.History = nil
	if _, err = savingsPlan(in, opts, today); err != ErrSavingsHistory {
		t.Fatal(err)
	}
}

func TestSavingsGuardrails(t *testing.T) {
	amount := money.Money(0)
	for _, o := range []SavingsOptions{
		{}, {MaxCutPercent: 101}, {MaxCutPercent: 20, Target: &amount}, {MaxCutPercent: 5, GoalID: "bad"},
	} {
		if o.valid() {
			t.Fatal("unexpectedly accepted", o)
		}
	}
	lines := savingLines([]repository.WantSpending{{Spent: 201, Linked: 201}, {Spent: 50, Linked: 100}, {Spent: 201, Linked: 50}}, 2, 100)
	if lines[0].average != 101 || lines[0].limit != 75 || lines[1].limit != 0 || lines[2].limit != 0 {
		t.Fatal(lines)
	}
}

func TestAssistantSavingsIntegration(t *testing.T) {
	ctx := context.Background()
	pool := sfSetupTestDB(t)
	user, other := sfCreateTestUser(t, pool), sfCreateTestUser(t, pool)
	svc := New(repository.New(pool), slog.Default(), &config.Config{AIMonthlyLimitCents: 500})
	p := &testAssistant{}
	svc.assistants["openai"] = p
	sel := ai.Selection{Provider: "openai", Model: "test"}
	opts := &SavingsOptions{MaxCutPercent: 50}
	req := ReportAttachment{Tool: "optimize", Savings: opts}
	if _, err := svc.PreviewAttachment(ctx, user, req); !errors.Is(err, apperrors.ErrForbidden) {
		t.Fatal(err)
	}
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	id := func(q string, args ...any) string {
		t.Helper()
		var key string
		if err := pool.QueryRow(ctx, q, args...).Scan(&key); err != nil {
			t.Fatal(err)
		}
		return key
	}
	exec("UPDATE users SET is_admin=true,assistant_enabled=true,assistant_provider='openai',assistant_model='test' WHERE id=$1", user)
	today := time.Now().UTC()
	start, prev, due := monthStart(today, 0), monthStart(today, -1), monthStart(today, 2)
	acct, err := svc.repo.CreateAccount(ctx, user, "private checking", "asset", "USD", 10000, nil)
	if err != nil {
		t.Fatal(err)
	}
	goalSQL := `INSERT INTO wealth_goals(user_id,name,target_amount,target_date,linked_account_id) VALUES($1,'Holiday',30000,$2,$3) RETURNING id`
	opts.GoalID = id(goalSQL, other, due, nil)
	if _, err := svc.PreviewAttachment(ctx, user, req); err != repository.ErrSavingsGoal {
		t.Fatal("foreign goal", err)
	}
	opts.GoalID = id(goalSQL, user, due, acct)
	sub := id(`INSERT INTO subscriptions(user_id,name,amount,billing_cycle,next_billing_date) VALUES($1,'private bill',2000,'monthly',$2) RETURNING id`, user, start)
	for _, tc := range []struct{ name, bucket, period, kind string }{
		{"Dining", "wants", "monthly", "expense"},
		{"private housing", "needs", "monthly", "expense"},
		{"private savings", "savings", "monthly", "expense"},
		{"private ticket", "wants", "one_time", "expense"},
		{"private transfer", "wants", "monthly", "transfer"},
	} {
		cat := id(`INSERT INTO categories(user_id,name,type) VALUES($1,$2,$3) RETURNING id`, user, tc.name, tc.kind)
		exec(`INSERT INTO budgets(user_id,name,category_id,amount,period_type,start_date,end_date,bucket)
   VALUES ($1,$2,$3,5000,$4,$5,$6,$7)`, user, tc.name, cat, tc.period, prev, start.AddDate(0, 0, -1), tc.bucket)
		if tc.name == "Dining" {
			exec(`INSERT INTO transactions(user_id,account_id,category_id,date,amount,description,subscription_id)
    VALUES ($1,$2,$3,$4,-9000,'private meal',NULL),($1,$2,$3,$4,1000,'private refund',NULL),
    ($1,$2,$3,$4,-2000,'private bill',$5),($1,$2,NULL,$4,10000,'private pay',NULL),
    ($1,$2,$3,$6,-123,'private current',NULL)`, user, acct, cat, prev, sub, start)
		} else {
			exec(`INSERT INTO transactions(user_id,account_id,category_id,date,amount,description) VALUES ($1,$2,$3,$4,-100,'private expense')`, user, acct, cat, prev)
		}
	}
	preview, err := svc.PreviewAttachment(ctx, user, req)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(preview)
	if len(preview.Rows) != 1 || preview.Rows[0][2] != "$100.00" || preview.Savings.Reduction != "$40.00" || !strings.Contains(preview.Savings.Goal, "$205.23 left") {
		t.Fatal(string(data))
	}
	for _, secret := range []string{acct, sub, user, opts.GoalID, "private"} {
		if strings.Contains(string(data), secret) {
			t.Fatal("private field in preview")
		}
	}
	req.Digest = preview.Digest
	if _, _, err := svc.ChatWithReport(ctx, user, "", "plan", sel, &req); err != ai.ErrConsent || p.input != nil {
		t.Fatal(err)
	}
	req.CloudConsent = true
	exec("UPDATE wealth_goals SET target_amount=40000 WHERE id=$1", opts.GoalID)
	if _, _, err := svc.ChatWithReport(ctx, user, "", "plan", sel, &req); err != ErrReportChanged || p.input != nil {
		t.Fatal(err)
	}
	preview, err = svc.PreviewAttachment(ctx, user, req)
	if err != nil {
		t.Fatal(err)
	}
	req.Digest = preview.Digest
	if _, _, err := svc.ChatWithReport(ctx, user, "", "plan", sel, &req); err != nil || len(p.input) != 1 || !strings.Contains(p.input[0].Content, "Dining") || strings.Contains(p.input[0].Content, opts.GoalID) {
		t.Fatal("bad report payload", err)
	}
	var count int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM budgets WHERE user_id=$1 AND start_date=$2", user, start).Scan(&count); err != nil || count != 0 {
		t.Fatal("unexpected rollover", err)
	}
}
