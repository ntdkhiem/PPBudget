package repository

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"ntdkhiem/ppbudget-go/internal/domain"
	"ntdkhiem/ppbudget-go/pkg/money"
)

// ForecastInputs never leaves the backend. Only aggregate amounts and due dates
// are needed, not account numbers, transaction text, or subscription labels.
type ForecastInputs struct {
	History        []domain.PlanningMonth
	OpeningCash    *money.Money
	IncomeOverride *money.Money
	Subscriptions  []domain.Subscription
	Planned        []domain.PlannedExpense
}

func assistantHistory(ctx context.Context, tx pgx.Tx, user string, today time.Time, lookback int) ([]domain.PlanningMonth, error) {
	start, _ := budgetMonthBounds(today)
	last := start.AddDate(0, -1, 0)
	months, order, err := monthlyCashflow(ctx, tx, user, lookback, &last)
	if err != nil {
		return nil, err
	}
	history := make([]domain.PlanningMonth, 0, len(order))
	for _, k := range order {
		history = append(history, *months[k])
	}
	return history, nil
}

func (r *Repository) ForecastInputs(ctx context.Context, user string, today time.Time, lookback int) (ForecastInputs, error) {
	var in ForecastInputs
	err := r.withAssistantRead(ctx, user, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		in.History, err = assistantHistory(ctx, tx, user, today, lookback)
		if err != nil {
			return err
		}
		err = tx.QueryRow(ctx, `
			SELECT sum(account_balance_at(a.id, $2::date))::bigint,
			       (SELECT override_monthly_income FROM wealth_profiles WHERE user_id = $1)
			FROM accounts a
			WHERE a.user_id = $1 AND a.type = 'asset' AND a.role IN ('checking', 'savings')
		`, user, today).Scan(&in.OpeningCash, &in.IncomeOverride)
		if err != nil {
			return err
		}

		// The standard subscription listing advances billing dates. A forecast
		// must leave those dates untouched and step forward in memory instead.
		rows, err := tx.Query(ctx, `
			SELECT s.amount, s.billing_cycle, s.next_billing_date,
			       (SELECT max(t.date) FROM transactions t
			        WHERE t.user_id = $1 AND t.subscription_id = s.id
			          AND t.deleted_at IS NULL AND t.amount < 0 AND t.date <= $2::date)
			FROM subscriptions s WHERE s.user_id = $1
		`, user, today)
		if err != nil {
			return err
		}
		in.Subscriptions, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.Subscription, error) {
			var sub domain.Subscription
			err := row.Scan(&sub.Amount, &sub.BillingCycle, &sub.NextBillingDate, &sub.LastPaidDate)
			return sub, err
		})
		if err != nil {
			return err
		}
		rows, err = tx.Query(ctx, `
			SELECT target_date, amount FROM planned_expenses
			WHERE user_id = $1 AND target_date BETWEEN $2::date AND $2::date + interval '1 year'
		`, user, today)
		if err != nil {
			return err
		}
		in.Planned, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.PlannedExpense, error) {
			var item domain.PlannedExpense
			err := row.Scan(&item.TargetDate, &item.Amount)
			return item, err
		})
		return err
	})
	return in, err
}
