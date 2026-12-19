package service

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"ntdkhiem/ppbudget-go/internal/domain"
	"ntdkhiem/ppbudget-go/internal/repository"
	"ntdkhiem/ppbudget-go/pkg/money"
)

type ForecastOptions struct {
	Months      int            `json:"months"`
	OpeningCash *money.Money   `json:"opening_cents,omitempty"`
	Scenarios   []CashScenario `json:"scenarios"`
}

// Deltas recur from the first period onward. A purchase is charged once.
// No labels or arbitrary formulas come from the client.
type CashScenario struct {
	IncomeDelta   money.Money `json:"income_delta_cents"`
	SpendingDelta money.Money `json:"spending_delta_cents"`
	Purchase      money.Money `json:"purchase_cents"`
	PurchaseMonth int         `json:"purchase_month"`
}

var (
	ErrForecastOptions  = errors.New("invalid forecast options")
	ErrForecastCash     = errors.New("no cash accounts")
	ErrForecastHistory  = errors.New("no completed months with activity")
	ErrForecastNegative = errors.New("negative forecast income or expenses")
)

func (f ForecastOptions) valid() bool {
	const limit = 100_000_000_000 // cents per user-entered amount
	bounded := func(n money.Money) bool { return n >= -limit && n <= limit }
	if (f.Months != 3 && f.Months != 6 && f.Months != 12) || len(f.Scenarios) > 2 || (f.OpeningCash != nil && !bounded(*f.OpeningCash)) {
		return false
	}
	for _, s := range f.Scenarios {
		if !bounded(s.IncomeDelta) || !bounded(s.SpendingDelta) || s.Purchase < 0 || s.Purchase > limit {
			return false
		}
		if s.Purchase > 0 && (s.PurchaseMonth < 1 || s.PurchaseMonth > f.Months) {
			return false
		}
		if s.Purchase == 0 && s.PurchaseMonth != 0 {
			return false
		}
	}
	return true
}

// Always step from the original day. January 31 -> February 28 -> March 31.
func forecastDate(anchor time.Time, n int) time.Time {
	first := monthStart(anchor, n)
	last := first.AddDate(0, 1, -1)
	return first.AddDate(0, 0, min(anchor.Day(), last.Day())-1)
}

// Match the dashboard's half-cycle rule for bills paid early. Jump to the
// first relevant cycle so a stale billing date can't create an unbounded loop.
func subscriptionTotal(s domain.Subscription, from, through time.Time) money.Money {
	anchor := s.NextBillingDate
	months := (from.Year()-anchor.Year())*12 + int(from.Month()-anchor.Month())
	step, half, n := 1, 15, max(0, months)
	switch s.BillingCycle {
	case "weekly":
		half, n = 3, max(0, int((from.Unix()-anchor.Unix())/(7*86400)))
	case "yearly":
		step, half, n = 12, 182, max(0, months/12)
	}
	var total money.Money
	for ; ; n++ {
		var due time.Time
		if s.BillingCycle == "weekly" {
			due = anchor.AddDate(0, 0, n*7)
		} else {
			due = forecastDate(anchor, n*step)
		}
		if due.After(through) {
			return total
		}
		if due.Before(from) || (s.LastPaidDate != nil && !s.LastPaidDate.Before(due.AddDate(0, 0, -half))) {
			continue
		}
		total += s.Amount
	}
}

func forecastReport(in repository.ForecastInputs, options ForecastOptions, today time.Time) (repository.AssistantReport, error) {
	var out repository.AssistantReport
	if !options.valid() {
		return out, ErrForecastOptions
	}
	cash := in.OpeningCash
	cashSource := "checking and savings"
	if options.OpeningCash != nil {
		cash = options.OpeningCash
		cashSource = "entered starting cash"
	}
	if cash == nil {
		return out, ErrForecastCash
	}
	baseline := ComputeBaseline(&domain.PlanningBaseline{Months: in.History}, today)
	if baseline.MonthsOfData == 0 {
		return out, ErrForecastHistory
	}
	income := baseline.MonthlyIncome
	incomeSource := "historical average"
	if in.IncomeOverride != nil {
		income = *in.IncomeOverride
		incomeSource = "plan override"
	}
	// Keep subscription-only months in the denominator. Subtract linked
	// payments before rounding and add each upcoming bill on its own due date.
	var ordinary []money.Money
	for _, m := range completeMonths(in.History, today) {
		ordinary = append(ordinary, m.Outflow-m.SubscriptionOutflow)
	}
	spending := mean(ordinary)
	end := forecastDate(today, options.Months)
	out.Source = fmt.Sprintf("Cash forecast · %s – %s", today.Format("Jan 2, 2006"), end.Format("Jan 2, 2006"))
	out.Columns = []string{"Through", "Income", "Bills", "Planned", "Total out", "Net", "Base cash"}
	plans := append([]CashScenario{{}}, options.Scenarios...)
	balances := make([]money.Money, len(plans))
	for i, s := range plans {
		if income+s.IncomeDelta < 0 || spending+s.SpendingDelta < 0 {
			return out, ErrForecastNegative
		}
		label := "Baseline"
		if i > 0 {
			label = fmt.Sprintf("Option %c", 'A'+i-1)
			out.Columns = append(out.Columns, label+" cash")
		}
		assumptions := fmt.Sprintf("%s income · %s regular spending per month", (income + s.IncomeDelta).USD(), (spending + s.SpendingDelta).USD())
		if s.Purchase > 0 {
			assumptions += fmt.Sprintf(" · %s purchase in month %d", s.Purchase.USD(), s.PurchaseMonth)
		}
		summary := repository.ProjectionSummary{Label: label, Assumptions: assumptions}
		balances[i] = *cash
		if *cash < 0 {
			summary.FirstShortfall = today.Format(time.DateOnly)
		}
		out.Projections = append(out.Projections, summary)
	}
	from := today
	for n := 1; n <= options.Months; n++ {
		through := forecastDate(today, n)
		var bills, planned money.Money
		for _, sub := range in.Subscriptions {
			bills += subscriptionTotal(sub, from, through)
		}
		for _, expense := range in.Planned {
			if !expense.TargetDate.Before(from) && !expense.TargetDate.After(through) {
				planned += expense.Amount
			}
		}
		total := spending + bills + planned
		row := []string{through.Format(time.DateOnly), income.USD(), bills.USD(), planned.USD(), total.USD(), (income - total).USD()}
		for i, s := range plans {
			balances[i] += income - total + s.IncomeDelta - s.SpendingDelta
			if s.PurchaseMonth == n {
				balances[i] -= s.Purchase
			}
			if balances[i] < 0 && out.Projections[i].FirstShortfall == "" {
				out.Projections[i].FirstShortfall = through.Format(time.DateOnly)
			}
			row = append(row, balances[i].USD())
		}
		out.Rows = append(out.Rows, row)
		from = through.AddDate(0, 0, 1)
	}
	for i, amount := range balances {
		out.Projections[i].EndingCash = amount.USD()
		if i > 0 {
			out.Projections[i].Difference = (amount - balances[0]).USD()
		}
	}
	notes := []string{
		fmt.Sprintf("Starting cash %s (%s).", cash.USD(), cashSource),
		fmt.Sprintf("Activity in %d of the last %d complete months. Income uses the %s.", baseline.MonthsOfData, len(in.History), incomeSource),
		"Baseline outflow includes regular spending, scheduled bills in place of linked payments, and planned expenses.",
		"Monthly estimates (UTC) can miss shortfalls between dates.",
	}
	if baseline.MonthsOfData < 3 {
		notes = append(notes, "Limited history. Treat this projection cautiously.")
	}
	out.Note = strings.Join(notes, " ")
	return out, nil
}
