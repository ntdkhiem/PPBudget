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

func TestRetirementProjection(t *testing.T) {
	// Same fixtures as the Retirement tab's retirement-math.test.ts.
	p := retirementCase{age: 65, years: 10, nominal: 0.03, inflation: 0.03, invested: 1_000_000, own: 100_000, target: 3_000_000}
	r, err := p.projection("Baseline")
	if err != nil || r.Projected != "$20000.00" || r.Shortfall != "$10000.00" || r.RequiredMonthly != "$166.67" || r.Funded != "66.7%" {
		t.Fatal(r, err)
	}
	p.years = 0
	r, err = p.projection("Now")
	if err != nil || r.RequiredMonthly != "" || r.Projected != "$10000.00" {
		t.Fatal(r, err)
	}
	p.years = 1
	p.nominal = -0.07
	p.target = 900000
	r, err = p.projection("Loss")
	if err != nil || r.Surplus != "$1000.00" || r.Shortfall != "" {
		t.Fatal(r, err)
	}
	p.years = 90
	p.nominal = 1
	if _, err = p.projection("Overflow"); err != ErrRetirementRange {
		t.Fatal(err)
	}
}

func TestRetirementAssumptions(t *testing.T) {
	today := time.Date(2026, 6, 14, 0, 0, 0, 0, time.UTC)
	in := repository.RetirementInputs{}
	if _, err := retirementReport(in, RetirementOptions{}, today); err != ErrRetirementProfile {
		t.Fatal(err)
	}
	dob := time.Date(1990, 6, 15, 0, 0, 0, 0, time.UTC)
	gross, essential := money.Money(16_500_000), money.Money(400_000)
	in.Profile = domain.WealthProfile{DateOfBirth: &dob, GrossAnnualIncome: &gross}
	if _, err := retirementReport(in, RetirementOptions{}, today); err != ErrRetirementSpend {
		t.Fatal(err)
	}
	in.Profile.OverrideEssentialExpenses = &essential
	age, rate, annual := 60, 0, money.Money(2_400_000)
	scenario := RetirementOptions{Age: &age, ReturnBPS: &rate, AnnualSpend: &annual, ExtraMonthly: 20_000}
	r, err := retirementReport(in, scenario, today)
	if err != nil || len(r.Retirement) != 2 || r.Rows[0][1] != "30" || r.Rows[0][2] != "25" || r.Rows[7][2] != "-3.00%" || r.Retirement[1].Target != "$600000.00" || !strings.Contains(r.Note, "No accounts") {
		t.Fatal(r, err)
	}
	age = 35
	if _, err = retirementReport(in, scenario, today.AddDate(0, 0, 1)); err != ErrRetirementOptions {
		t.Fatal(err)
	}
	in.Profile.TargetIndependenceAge = &age
	r, err = retirementReport(in, RetirementOptions{}, today.AddDate(0, 0, 1))
	if err != nil || r.Retirement[0].Age != 36 || r.Retirement[0].RequiredMonthly != "" || !strings.Contains(r.Note, "has passed") {
		t.Fatal(r, err)
	}
}

func TestAssistantRetirementIntegration(t *testing.T) {
	pool := sfSetupTestDB(t)
	ctx := context.Background()
	user, other := sfCreateTestUser(t, pool), sfCreateTestUser(t, pool)
	svc := New(repository.New(pool), slog.Default(), &config.Config{AIMonthlyLimitCents: 500})
	p := &testAssistant{}
	svc.assistants["openai"] = p
	sel := ai.Selection{Provider: "openai", Model: "test"}
	req := ReportAttachment{Tool: "retirement", Retirement: &RetirementOptions{}}
	if _, err := svc.PreviewAttachment(ctx, user, req); !errors.Is(err, apperrors.ErrForbidden) {
		t.Fatal(err)
	}
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("UPDATE users SET is_admin=true,assistant_enabled=true,assistant_provider='openai',assistant_model='test' WHERE id=$1", user)
	exec(`INSERT INTO wealth_profiles(user_id,date_of_birth,gross_annual_income,deferral_pct,match_pct,match_limit_pct,target_annual_spend)
    VALUES($1,'1990-06-15',16500000,0.02,0.5,0.06,4800000)`, user)
	account := func(owner, role, kind string, opening int64) string {
		id, err := svc.repo.CreateAccount(ctx, owner, "private account", "asset", "USD", opening, &role)
		if err != nil {
			t.Fatal(err)
		}
		exec(`INSERT INTO retirement_account_terms(user_id,account_id,kind,monthly_contribution) VALUES ($1,$2,$3,50000)`, owner, id, kind)
		return id
	}
	acct := account(user, "investment", "401k", 3000000)
	account(user, "investment", "roth_ira", 1000000)
	account(user, "checking", "ira", 200000)
	account(other, "investment", "roth_ira", 9999999)
	// Exercise workplace limits using a seeded tax year, even after a calendar rollover.
	today := time.Date(2026, 6, 14, 0, 0, 0, 0, time.UTC)
	in, err := svc.repo.RetirementInputs(ctx, user, today, BaselineMonths)
	if err != nil {
		t.Fatal(err)
	}
	rep, err := retirementReport(in, RetirementOptions{}, today)
	if err != nil || rep.Rows[1][1] != "$40000.00" || rep.Rows[2][1] != "$9300.00" || rep.Rows[3][1] != "$1650.00" || !strings.Contains(rep.Note, "$42000.00") {
		t.Fatal(rep, err)
	}
	baseline := rep.Retirement[0]
	if baseline.Projected != "$743865.97" || baseline.RequiredMonthly != "$1452.75" || baseline.Target != "$1200000.00" {
		t.Fatal(baseline)
	}
	exec("UPDATE wealth_profiles SET deferral_pct=0 WHERE user_id=$1", user)
	req.Retirement.ExtraMonthly = 20000
	preview, err := svc.PreviewAttachment(ctx, user, req)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(preview)
	for _, secret := range []string{"1990-06-15", "165000", "private account", acct, user, other, "99999.99"} {
		if strings.Contains(string(data), secret) {
			t.Fatal("sensitive field in preview", secret)
		}
	}
	req.Digest = preview.Digest
	if _, _, err = svc.ChatWithReport(ctx, user, "", "compare", sel, &req); err != ai.ErrConsent || p.input != nil {
		t.Fatal(err)
	}
	req.CloudConsent = true
	req.Retirement.ExtraMonthly++
	if _, _, err = svc.ChatWithReport(ctx, user, "", "compare", sel, &req); err != ErrReportChanged || p.input != nil {
		t.Fatal(err)
	}
	req.Retirement.ExtraMonthly--
	if _, _, err = svc.ChatWithReport(ctx, user, "", "compare", sel, &req); err != nil || len(p.input) != 1 || !strings.Contains(p.input[0].Content, preview.Retirement[1].Projected) || strings.Contains(p.input[0].Content, "1990-06-15") {
		t.Fatal("retirement report delivery", err)
	}
}
