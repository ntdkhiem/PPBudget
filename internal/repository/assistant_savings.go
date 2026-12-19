package repository

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"ntdkhiem/ppbudget-go/internal/domain"
	"ntdkhiem/ppbudget-go/pkg/money"
)

// Only the summary and the displayed table go to the model.
type SavingsSummary struct {
	Target    string `json:"target"`
	Reduction string `json:"reduction"`
	Gap       string `json:"gap"`
	Before    string `json:"before"`
	After     string `json:"after"`
	Goal      string `json:"goal,omitempty"`
}

type SavingsInputs struct {
	History []domain.PlanningMonth
	Wants   []WantSpending
	Goal    *domain.Goal
}

type WantSpending struct {
	Name                  string
	Budget, Spent, Linked money.Money
}

var ErrSavingsGoal = errors.New("choose an available goal with a future target month")

func (r *Repository) SavingsInputs(ctx context.Context, user, goalID string, today time.Time, lookback int) (SavingsInputs, error) {
	var in SavingsInputs
	err := r.withAssistantRead(ctx, user, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		in.History, err = assistantHistory(ctx, tx, user, today, lookback)
		if err != nil {
			return err
		}
		if goalID != "" {
			g := &domain.Goal{}
			err = tx.QueryRow(ctx, `
				SELECT g.name, g.target_amount, g.target_date,
				       CASE WHEN a.id IS NULL THEN g.current_amount ELSE account_balance_at(a.id, $3::date) END
				FROM wealth_goals g
				LEFT JOIN accounts a ON a.user_id = g.user_id AND a.id = g.linked_account_id
				WHERE g.user_id = $1 AND g.id = $2
			`, user, goalID, today).Scan(&g.Name, &g.TargetAmount, &g.TargetDate, &g.CurrentAmount)
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrSavingsGoal
			}
			if err != nil {
				return err
			}
			g.Name = reportLabel(g.Name)
			in.Goal = g
		}

		// Project the current template without rolling budgets forward. Match
		// budget net spending, reserving linked bill payments before any cuts.
		start, _ := budgetMonthBounds(today)
		rows, err := tx.Query(ctx, `
			WITH `+effectiveTransactionsCTE+`
			SELECT b.name, b.amount, -sum(t.eff_amount)::bigint,
			       coalesce(-sum(t.eff_amount) FILTER (WHERE t.subscription_id IS NOT NULL AND t.eff_amount < 0), 0)::bigint
			FROM budgets b
			JOIN categories c ON c.user_id = b.user_id AND c.id = b.category_id AND c.type = 'expense'
			JOIN effective_transactions t ON t.category_id = b.category_id
			WHERE b.user_id = $1 AND b.bucket = 'wants' AND b.period_type = 'monthly'
			  AND b.start_date = (SELECT max(start_date) FROM budgets WHERE user_id = $1 AND start_date <= $2::date)
			  AND t.date >= $3::date AND t.date < $2::date
			GROUP BY b.id HAVING sum(t.eff_amount) < 0
			ORDER BY b.id
		`, user, start, start.AddDate(0, -lookback, 0))
		if err != nil {
			return err
		}
		in.Wants, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (WantSpending, error) {
			var w WantSpending
			err := row.Scan(&w.Name, &w.Budget, &w.Spent, &w.Linked)
			w.Name = reportLabel(w.Name)
			return w, err
		})
		return err
	})
	return in, err
}
