package service

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"ntdkhiem/ppbudget-go/internal/domain"
	"ntdkhiem/ppbudget-go/internal/repository"
	"ntdkhiem/ppbudget-go/pkg/money"
)

// With neither a goal nor a custom amount, close existing overages only.
type SavingsOptions struct {
	Target        *money.Money `json:"target_cents,omitempty"`
	GoalID        string       `json:"goal_id,omitempty"`
	MaxCutPercent int          `json:"max_cut_percent"`
}

var (
	ErrSavingsOptions = errors.New("invalid savings options")
	ErrSavingsHistory = errors.New("no completed months for savings analysis")
)

func (o SavingsOptions) valid() bool {
	if o.MaxCutPercent < 1 || o.MaxCutPercent > 100 {
		return false
	}
	if o.Target != nil {
		return *o.Target > 0 && *o.Target <= 100_000_000_000 && o.GoalID == ""
	}
	return o.GoalID == "" || (len(o.GoalID) == 36 && uuid.Validate(o.GoalID) == nil)
}

func (s *Service) savingsReport(ctx context.Context, user string, options SavingsOptions) (repository.AssistantReport, error) {
	if !options.valid() {
		return repository.AssistantReport{}, ErrSavingsOptions
	}
	today := time.Now().UTC().Truncate(24 * time.Hour)
	in, err := s.repo.SavingsInputs(ctx, user, options.GoalID, today, BaselineMonths)
	if err != nil {
		return repository.AssistantReport{}, err
	}
	return savingsPlan(in, options, today)
}

type savingLine struct {
	name                              string
	budget, average, over, limit, cut money.Money
}

// Round spending to the nearest cent. Round the protected share up by
// flooring the maximum cut on the unlinked portion of actual spending.
func savingLines(wants []repository.WantSpending, months, percent int) []savingLine {
	lines := make([]savingLine, 0, len(wants))
	count := money.Money(months)
	denominator, pct := count*100, money.Money(percent)
	for _, w := range wants {
		avg := w.Spent / count
		if 2*(w.Spent%count) >= count {
			avg++
		}
		flexible := max(w.Spent-w.Linked, 0)
		// Divide first to avoid overflow, retaining fractional cents until the final division.
		limit := flexible/denominator*pct + (flexible%denominator)*pct/denominator
		budget := max(w.Budget, 0)
		lines = append(lines, savingLine{name: w.Name, budget: budget, average: avg, over: max(avg-budget, 0), limit: limit})
	}
	sort.SliceStable(lines, func(i, j int) bool {
		if lines[i].over != lines[j].over {
			return lines[i].over > lines[j].over
		}
		return lines[i].limit > lines[j].limit
	})
	return lines
}

func savingsPlan(in repository.SavingsInputs, o SavingsOptions, today time.Time) (repository.AssistantReport, error) {
	var out repository.AssistantReport
	base := ComputeBaseline(&domain.PlanningBaseline{Months: in.History}, today)
	if base.MonthsOfData == 0 {
		return out, ErrSavingsHistory
	}
	lines := savingLines(in.Wants, base.MonthsOfData, o.MaxCutPercent)
	start := monthStart(today, -len(in.History))
	out.Source = fmt.Sprintf("Budget & savings plan · %s – %s", start.Format("Jan 2006"), monthStart(today, -1).Format("Jan 2006"))
	out.Columns = []string{"Wants", "Budget", "Avg. spent", "Cut", "New spend", "Still over"}
	out.Rows = [][]string{}
	notes := []string{
		fmt.Sprintf("Activity in %d of the last %d completed months. Cuts are capped at %d%% per category after linked bills are set aside.", base.MonthsOfData, len(in.History), o.MaxCutPercent),
	}
	if len(lines) > 20 {
		lines = lines[:20]
		notes = append(notes, "Only the 20 lines ranked highest by overage then available cuts are considered.")
	}
	summary := &repository.SavingsSummary{}
	var target money.Money
	switch {
	case in.Goal != nil:
		g := in.Goal
		if g.TargetDate == nil || calendarMonthsUntil(today, *g.TargetDate) <= 0 {
			return out, repository.ErrSavingsGoal
		}
		months := calendarMonthsUntil(today, *g.TargetDate)
		remaining := max(g.TargetAmount-max(g.CurrentAmount, 0), 0)
		need := requiredMonthly(remaining, months)
		if remaining > 0 {
			target = max(need-base.MonthlySurplus, 0)
		}
		summary.Goal = fmt.Sprintf("%s · %s left by %s · %s/month starting next month", g.Name, remaining.USD(), g.TargetDate.Format("Jan 2006"), need.USD())
		notes = append(notes, "This scenario directs all monthly surplus to this goal, independently of the Wealth plan queue. A deficit increases the cut needed for an unfunded goal.")
	case o.Target != nil:
		target = *o.Target
		notes = append(notes, "The target is a monthly spending reduction. Any cash deficit absorbs savings first.")
	default:
		for _, line := range lines {
			target += line.over
		}
		notes = append(notes, "The target is to bring each overspent line back to its current budget.")
	}

	// Cover overages first. Only an explicit target allows further cuts.
	left := target
	for i, line := range lines {
		cut := min(left, line.over, line.limit)
		lines[i].cut = cut
		left -= cut
	}
	if o.Target != nil || in.Goal != nil {
		for i, line := range lines {
			cut := min(left, line.limit-line.cut)
			lines[i].cut += cut
			left -= cut
		}
	}
	for _, line := range lines {
		out.Rows = append(out.Rows, []string{line.name, line.budget.USD(), line.average.USD(), line.cut.USD(), (line.average - line.cut).USD(), max(line.over-line.cut, 0).USD()})
	}
	if len(lines) == 0 {
		notes = append(notes, "No recurring Wants budgets with positive net expense history were found. Check category assignments and monthly budgets.")
	}
	if base.MonthsOfData < 3 {
		notes = append(notes, "Limited history. Treat these estimates cautiously.")
	}
	notes = append(notes, "Cuts start with the largest overages. Needs and Savings are unchanged. Review unlinked bills before changing spending.")
	summary.Target = target.USD()
	summary.Reduction = (target - left).USD()
	summary.Gap = left.USD()
	summary.Before = base.MonthlySurplus.USD()
	summary.After = (base.MonthlySurplus + target - left).USD()
	out.Savings = summary
	out.Note = strings.Join(notes, " ")
	return out, nil
}
