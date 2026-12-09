package repository

import (
	"context"
	"testing"

	"ntdkhiem/ppbudget-go/internal/domain"
)

func TestSharedExpenseSettlementIntegration(t *testing.T) {
	pool := setupTestDB(t)
	ctx := context.Background()
	repo := New(pool)
	user := createTestUser(t, pool, "shared-dinner")
	account, err := repo.CreateAccount(ctx, user, "Checking", "asset", "USD", 20000, nil)
	if err != nil {
		t.Fatal(err)
	}
	date := mustParseDate(t, "2025-11-01")
	dinner := insertTxn(t, pool, user, account, -9000, "2025-11-01", "Dinner")
	repayment := insertTxn(t, pool, user, account, 1000, "2025-12-01", "Partial repayment")
	notes := "Alex owes $30.00. Sam owes $20.00."
	tracked, settled := true, false
	save := func(status *bool, links []domain.TransactionLink) {
		t.Helper()
		if err := repo.UpdateTransaction(ctx, user, dinner, account, -9000, date, "Dinner", &notes, nil, nil, nil, links, status, domain.BudgetMonthChange{}); err != nil {
			t.Fatal(err)
		}
	}
	check := func(wantListed bool, effective int64) {
		t.Helper()
		rows, err := repo.ListTransactions(ctx, domain.TransactionFilter{UserID: user, AwaitingReimbursement: true})
		if err != nil || (wantListed && (len(rows) != 1 || rows[0].ID != dinner)) || (!wantListed && len(rows) != 0) {
			t.Fatalf("listed=%v: rows=%v err=%v", wantListed, rows, err)
		}
		txn, err := repo.GetTransaction(ctx, user, dinner)
		if err != nil || txn.AwaitingReimbursement != wantListed || txn.EffectiveAmount.ToInt64() != effective || txn.Notes == nil || *txn.Notes != notes {
			t.Fatalf("unexpected expense: %+v, %v", txn, err)
		}
	}
	save(&tracked, nil)
	check(true, -9000)
	links := []domain.TransactionLink{{TransactionID: repayment, Amount: 1000}}
	save(nil, links)
	save(nil, links)
	check(true, -8000)
	save(&settled, nil)
	check(false, -8000)
	save(&tracked, nil)
	check(true, -8000)
	payment, err := repo.GetTransaction(ctx, user, repayment)
	if err != nil || payment.EffectiveAmount != 0 {
		t.Fatalf("unexpected repayment: %+v, %v", payment, err)
	}
	if got := balanceAt(t, pool, account, "2025-12-02"); got != 12000 {
		t.Fatalf("bank balance = %v, want 12000 cents", got)
	}
}
