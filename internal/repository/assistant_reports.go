package repository

import (
	"context"
	"errors"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"
	apperrors "ntdkhiem/ppbudget-go/internal/errors"
	"ntdkhiem/ppbudget-go/pkg/money"
)

// This table is both the user's preview and the model's entire financial input.
// Only fixed report queries below may populate it. Never serialize domain records.
type AssistantReport struct {
	Source      string              `json:"source"`
	Note        string              `json:"note"`
	Columns     []string            `json:"columns"`
	Rows        [][]string          `json:"rows"`
	Projections []ProjectionSummary `json:"projections,omitempty"`
	Savings     *SavingsSummary     `json:"savings,omitempty"`
	Retirement  []RetirementSummary `json:"retirement,omitempty"`
}

type ProjectionSummary struct {
	Label          string `json:"label"`
	Assumptions    string `json:"assumptions"`
	EndingCash     string `json:"ending_cash"`
	Difference     string `json:"difference,omitempty"`
	FirstShortfall string `json:"first_shortfall,omitempty"`
}

var ErrReport = errors.New("invalid assistant report")

const maxReportItems = 20

func dollars(m money.Money) string {
	return m.USD()
}

func reportLabel(raw string) string {
	name := []rune(strings.Join(strings.FieldsFunc(raw, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) || unicode.Is(unicode.Cf, r) }), " "))
	if len(name) > 48 {
		return string(name[:47]) + "…"
	}
	return string(name)
}

func (r *Repository) AssistantReport(ctx context.Context, user, tool, month string) (AssistantReport, error) {
	var out AssistantReport
	start, err := time.Parse("2006-01", month)
	now := time.Now().UTC()
	if tool == "goals" && month == "" {
		start, err = now, nil
	}
	if err != nil || start.Year() < 1900 || start.After(now.AddDate(0, 0, 1)) || (tool == "goals" && month != "") {
		return out, ErrReport
	}
	start, end := budgetMonthBounds(start)
	label := start.Format("Jan 2006")
	out.Rows = [][]string{}
	err = r.withAssistantRead(ctx, user, func(ctx context.Context, tx pgx.Tx) error {
		from := start.AddDate(0, -5, 0)
		span := from.Format("Jan 2006") + " – " + label
		switch tool {
		case "cashflow":
			months, order, err := monthlyCashflow(ctx, tx, user, 6, &start)
			if err != nil {
				return err
			}
			out.Source = "Cash flow · " + span
			out.Note = "By effective month, excluding transfers and adjusting for linked repayments. Net is inflow less outflow."
			out.Columns = []string{"Month", "Inflow", "Outflow", "Net"}
			for _, key := range order {
				m := months[key]
				out.Rows = append(out.Rows, []string{key, dollars(m.Income), dollars(m.Outflow), dollars(m.Income - m.Outflow)})
			}
		case "net_worth":
			points, err := netWorthTrend(ctx, tx, user, from, end)
			if err != nil {
				return err
			}
			out.Source = "Net worth · " + span
			out.Note = "Month-end balances through today. Liabilities are signed."
			out.Columns = []string{"Month", "Assets", "Liabilities", "Net worth"}
			for _, p := range points {
				out.Rows = append(out.Rows, []string{monthKey(p.Month), dollars(p.Assets), dollars(p.Liabilities), dollars(p.NetWorth)})
			}
		case "budget":
			out.Source = "Budget · " + label
			if err := out.budget(ctx, tx, user, start, end, now); err != nil {
				return err
			}
		case "spending", "subscriptions":
			if err := out.spending(ctx, tx, user, start, end, tool == "subscriptions"); err != nil {
				return err
			}
		case "goals":
			return out.goals(ctx, tx, user)
		default:
			return ErrReport
		}
		if !end.Before(now.Truncate(24 * time.Hour)) {
			out.Note += " The latest month may be incomplete."
		}
		return nil
	})
	return out, err
}

func (r *Repository) withAssistantRead(ctx context.Context, user string, read func(context.Context, pgx.Tx) error) error {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	return pgx.BeginTxFunc(ctx, r.pool, pgx.TxOptions{AccessMode: pgx.ReadOnly, IsoLevel: pgx.RepeatableRead}, func(tx pgx.Tx) error {
		var allowed bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE id=$1 AND is_admin AND assistant_enabled)`, user).Scan(&allowed); err != nil {
			return err
		}
		if !allowed {
			return apperrors.ErrForbidden
		}
		return read(ctx, tx)
	})
}

func (out *AssistantReport) budget(ctx context.Context, tx pgx.Tx, user string, start, end, today time.Time) error {
	// Project the same template as rolloverBudgets without materializing rows.
	var template time.Time
	if err := tx.QueryRow(ctx, `SELECT coalesce(max(start_date),$2::date) FROM budgets WHERE user_id=$1 AND start_date<=$2`, user, start).Scan(&template); err != nil {
		return err
	}
	budgets, err := budgetSummary(ctx, tx, user, start, end, template, today)
	if err != nil {
		return err
	}
	extra, err := unbudgetedSpending(ctx, tx, user, start, end, template)
	if err != nil {
		return err
	}
	out.Note = "Net of refunds. Negative remaining means over budget. Bucket totals include all budget lines. Unbudgeted spending is separate."
	out.Columns = []string{"Budget", "Allocated", "Spent", "Remaining"}
	totals := map[string][2]money.Money{}
	for _, b := range budgets {
		for _, k := range []string{b.Bucket, "All budgeted"} {
			t := totals[k]
			totals[k] = [2]money.Money{t[0] + b.Amount, t[1] + b.SpentTotal}
		}
	}
	for _, k := range []string{"All budgeted", "needs", "wants", "savings"} {
		if t, ok := totals[k]; ok {
			out.Rows = append(out.Rows, []string{k, dollars(t[0]), dollars(t[1]), dollars(t[0] - t[1])})
		}
	}
	var unallocated money.Money
	for _, e := range extra {
		unallocated += e.TotalSpent
	}
	out.Rows = append(out.Rows, []string{"Unbudgeted", "—", dollars(unallocated), "—"})
	sort.Slice(budgets, func(i, j int) bool {
		if budgets[i].LeftTotal == budgets[j].LeftTotal {
			return budgets[i].ID < budgets[j].ID
		}
		return budgets[i].LeftTotal < budgets[j].LeftTotal
	})
	if len(budgets) > maxReportItems {
		out.Note += " Only the 20 lines with least remaining are listed."
	}
	for _, b := range budgets[:min(len(budgets), maxReportItems)] {
		out.Rows = append(out.Rows, []string{b.Bucket + " / " + reportLabel(b.Name), dollars(b.Amount), dollars(b.SpentTotal), dollars(b.LeftTotal)})
	}
	return nil
}

func (out *AssistantReport) spending(ctx context.Context, tx pgx.Tx, user string, start, end time.Time, subscriptions bool) error {
	previous := start.AddDate(0, -1, 0)
	out.Source = "Spending · " + start.Format("Jan 2006")
	out.Note = "Outflows by effective month, adjusted for repayments, excluding transfers. Change is this month minus the previous month."
	out.Columns = []string{"Category", start.Format("Jan 2006"), previous.Format("Jan 2006"), "Change"}
	query := `WITH ` + effectiveTransactionsCTE + `
  SELECT coalesce(c.name,'Uncategorized') AS name, t.date, -t.eff_amount AS spent
  FROM effective_transactions t LEFT JOIN categories c ON c.id=t.category_id AND c.user_id=$1
  WHERE t.date BETWEEN $2 AND $3 AND t.eff_amount<0 AND c.type IS DISTINCT FROM 'transfer'`
	if subscriptions {
		out.Source = "Subscription payments · " + start.Format("Jan 2006")
		out.Columns[0] = "Subscription"
		out.Note = "Payments linked to subscriptions by effective month. Excludes upcoming bills."
		query = `SELECT s.name,t.effective_date AS date,-t.amount AS spent FROM transactions t
    JOIN subscriptions s ON s.id=t.subscription_id AND s.user_id=$1
    WHERE t.user_id=$1 AND t.deleted_at IS NULL AND t.amount<0 AND t.effective_date BETWEEN $2 AND $3`
	}
	rows, err := tx.Query(ctx, `SELECT name,coalesce(sum(spent) FILTER(WHERE date>=$4::date),0)::bigint AS current_spent,
    coalesce(sum(spent) FILTER(WHERE date<$4::date),0)::bigint AS prior_spent
    FROM (`+query+`) payments GROUP BY name ORDER BY current_spent DESC,prior_spent DESC,name`, user, previous, end, start)
	if err != nil {
		return err
	}
	defer rows.Close()
	var total, prior money.Money
	line := func(name string, a, b money.Money) []string {
		return []string{name, dollars(a), dollars(b), dollars(a - b)}
	}
	count := 0
	for rows.Next() {
		var name string
		var a, b money.Money
		if err := rows.Scan(&name, &a, &b); err != nil {
			return err
		}
		total += a
		prior += b
		count++
		if count <= maxReportItems {
			out.Rows = append(out.Rows, line(reportLabel(name), a, b))
		}
	}
	if count > maxReportItems {
		out.Note += " Top 20 by current spending shown. Total includes all."
	}
	out.Rows = append([][]string{line("Total", total, prior)}, out.Rows...)
	return rows.Err()
}

func (out *AssistantReport) goals(ctx context.Context, tx pgx.Tx, user string) error {
	out.Source = "Savings goals · current"
	out.Note = "Current progress uses the linked balance when available. Negative remaining means the goal has been exceeded."
	out.Columns = []string{"Goal", "Target", "Current", "Remaining", "Due"}
	rows, err := tx.Query(ctx, `SELECT g.name,g.target_amount,CASE WHEN a.id IS NULL THEN g.current_amount ELSE account_balance_at(a.id,'infinity'::date) END,
   coalesce(to_char(g.target_date,'YYYY-MM-DD'),'—') FROM wealth_goals g LEFT JOIN accounts a ON a.id=g.linked_account_id AND a.user_id=g.user_id
   WHERE g.user_id=$1 ORDER BY g.priority,g.created_at,g.id LIMIT $2`, user, maxReportItems+1)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if len(out.Rows) == maxReportItems {
			out.Note += " Only the first 20 goals by priority are shown."
			break
		}
		var name, due string
		var target, current money.Money
		if err := rows.Scan(&name, &target, &current, &due); err != nil {
			return err
		}
		out.Rows = append(out.Rows, []string{reportLabel(name), dollars(target), dollars(current), dollars(target - current), due})
	}
	return rows.Err()
}
