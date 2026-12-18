package repository

import (
	"context"
	"errors"
	"fmt"
	apperrors "ntdkhiem/ppbudget-go/internal/errors"
	"strings"
	"testing"
)

func TestReadOnlyAssistantReports(t *testing.T) {
	pool := setupTestDB(t)
	r := New(pool)
	ctx := context.Background()
	u := createTestUser(t, pool, "report")
	other := createTestUser(t, pool, "report-other")
	if _, err := r.AssistantReport(ctx, u, "spending", "2024-03"); !errors.Is(err, apperrors.ErrForbidden) {
		t.Fatal("access without opt-in", err)
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("UPDATE users SET is_admin=true,assistant_enabled=true WHERE id=$1", u)
	acct, err := r.CreateAccount(ctx, u, "secret checking", "asset", "USD", 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	foreign, err := r.CreateAccount(ctx, other, "another account", "asset", "USD", 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	insertTxn(t, pool, other, foreign, -999999, "2024-03-01", "other tenant")
	payment := insertTxn(t, pool, u, acct, -12050, "2024-03-02", "private purchase")
	refund := insertTxn(t, pool, u, acct, 1000, "2024-03-04", "private refund")
	insertTxn(t, pool, u, acct, -100, "2024-02-01", "previous")
	var cat, sub string
	if err := pool.QueryRow(ctx, `INSERT INTO categories(user_id,name,type) VALUES($1,'Food','expense') RETURNING id`, u).Scan(&cat); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO subscriptions(user_id,name,amount,billing_cycle,next_billing_date) VALUES($1,'Delivery',12050,'monthly','2024-02-02') RETURNING id`, u).Scan(&sub); err != nil {
		t.Fatal(err)
	}
	exec(`UPDATE transactions SET category_id=$1 WHERE id IN ($2,$3)`, cat, payment, refund)
	exec(`UPDATE transactions SET subscription_id=$1 WHERE id=$2`, sub, payment)
	exec(`INSERT INTO budgets(user_id,name,category_id,amount,period_type,start_date,end_date,bucket) VALUES($1,'Food',$2,10000,'monthly','2024-02-01','2024-02-29','needs')`, u, cat)
	exec(`INSERT INTO wealth_goals(user_id,name,target_amount,current_amount,priority) VALUES($1,'Holiday',30000,10999,1)`, u)
	for tool, want := range map[string]string{
		"cashflow":      "2024-03 $10.00 $120.50 -$110.50",
		"spending":      "Total $120.50 $1.00 $119.50",
		"subscriptions": "Delivery $120.50 $0.00 $120.50",
		"budget":        "needs $100.00 $110.50 -$10.50",
		"goals":         "Holiday $300.00 $109.99 $190.01",
		"net_worth":     "2024-03 -$111.50",
	} {
		month := "2024-03"
		if tool == "goals" {
			month = ""
		}
		rep, err := r.AssistantReport(ctx, u, tool, month)
		if err != nil {
			t.Errorf("%s: %v", tool, err)
			continue
		}
		got := fmt.Sprint(rep.Rows)
		if !strings.Contains(got, want) {
			t.Errorf("%s: got %s, want %s", tool, got, want)
		}
		for _, secret := range []string{u, acct, cat, sub, "secret", "private", "9999.99", "other tenant"} {
			if strings.Contains(got, secret) {
				t.Error("sensitive field in report", tool)
			}
		}
	}
	for _, bad := range [][2]string{{"sql", "2024-03"}, {"cashflow", "2024-13"}, {"budget", "2999-01"}, {"goals", "2024-03"}} {
		if _, err := r.AssistantReport(ctx, u, bad[0], bad[1]); !errors.Is(err, ErrReport) {
			t.Errorf("bad input accepted %v %v", bad, err)
		}
	}
	var unchanged bool
	if err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM budgets WHERE user_id=$1)=1 AND (SELECT next_billing_date FROM subscriptions WHERE id=$2)='2024-02-02'`, u, sub).Scan(&unchanged); err != nil || !unchanged {
		t.Fatal("rollover during read", err)
	}
}
