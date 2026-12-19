package service

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"ntdkhiem/ppbudget-go/internal/domain"
	"ntdkhiem/ppbudget-go/internal/repository"
	"ntdkhiem/ppbudget-go/pkg/money"
)

// An empty object previews the saved plan. Extra savings are outside payroll,
// so a scenario cannot silently change the employer match.
type RetirementOptions struct {
	Age          *int         `json:"age,omitempty"`
	ExtraMonthly money.Money  `json:"extra_monthly_cents,omitempty"`
	ReturnBPS    *int         `json:"return_bps,omitempty"`
	AnnualSpend  *money.Money `json:"annual_spend_cents,omitempty"`
}

var (
	ErrRetirementOptions = errors.New("invalid retirement comparison")
	ErrRetirementProfile = errors.New("missing retirement profile")
	ErrRetirementSpend   = errors.New("missing retirement spending")
	ErrRetirementRange   = errors.New("retirement projection outside supported range")
)

func (o RetirementOptions) valid() bool {
	return (o.Age == nil || *o.Age >= 30 && *o.Age <= 100) &&
		o.ExtraMonthly >= 0 && o.ExtraMonthly <= 100_000_000_000 &&
		(o.ReturnBPS == nil || *o.ReturnBPS >= -10000 && *o.ReturnBPS <= 10000) &&
		(o.AnnualSpend == nil || *o.AnnualSpend > 0 && *o.AnnualSpend <= 100_000_000_000)
}

type retirementCase struct {
	age, years                             int
	nominal, inflation                     float64
	invested, own, match, spending, target money.Money
}

// Mirrors project() in wealth/retirement/_components/retirement-math.ts.
// Keep unrounded balances throughout and only round at the reporting boundary.
func (p retirementCase) projection(label string) (repository.RetirementSummary, error) {
	out := repository.RetirementSummary{Label: label, Age: p.age, Target: p.target.USD()}
	real := p.nominal - p.inflation
	if real < -1 || p.target <= 0 || p.own < 0 || p.match < 0 {
		return out, ErrRetirementRange
	}
	balance, annuity := float64(p.invested), 0.0
	for i := 0; i < p.years; i++ {
		balance = balance*(1+real) + float64(p.own) + float64(p.match)
		annuity = annuity*(1+real) + 1
	}
	// Stay within the exact integer range of the Retirement page.
	const maxCents = 1<<53 - 1
	if math.Abs(balance) > maxCents || p.target > maxCents {
		return out, ErrRetirementRange
	}
	projected := money.Money(math.Floor(balance + 0.5))
	out.Projected = projected.USD()
	out.Funded = pct(float64(projected)/float64(p.target), 1)
	if gap := p.target - projected; gap > 0 {
		out.Shortfall = gap.USD()
		if annuity > 0 {
			required := math.Ceil((float64(p.own) + float64(gap)/annuity) / 12)
			if required > maxCents {
				return out, ErrRetirementRange
			}
			out.RequiredMonthly = money.Money(required).USD()
		}
	} else {
		out.Surplus = (-gap).USD()
	}
	return out, nil
}

func retirementReport(in repository.RetirementInputs, o RetirementOptions, today time.Time) (repository.AssistantReport, error) {
	var out repository.AssistantReport
	p, pb := &in.Profile, &in.Planning
	if p.DateOfBirth == nil || p.GrossAnnualIncome == nil || *p.GrossAnnualIncome <= 0 {
		return out, ErrRetirementProfile
	}
	dob := p.DateOfBirth
	age := today.Year() - dob.Year()
	if today.Month() < dob.Month() || today.Month() == dob.Month() && today.Day() < dob.Day() {
		age--
	}
	if age <= 0 || age > 120 {
		return out, ErrRetirementProfile
	}
	if o.Age != nil && *o.Age < age {
		return out, ErrRetirementOptions
	}
	cash := cashAccountIDs(pb.Accounts)
	qc := questContext{Now: today, TaxYear: today.Year(), Profile: p, Limits: in.Limits, Accounts: pb.Accounts,
		Baseline: applyProfile(ComputeBaseline(pb, today), p, pb.Accounts, cash)}
	target, spend, ok := qc.fiTarget()
	if !ok {
		return out, ErrRetirementSpend
	}
	workplace, known := qc.workplaceSaving()
	base := retirementCase{age: 65, nominal: 0.07, inflation: 0.03, invested: qc.investedAssets(),
		own: workplace.AnnualDeferral, match: workplace.MatchEarned, spending: spend, target: target}
	if p.TargetIndependenceAge != nil {
		base.age = *p.TargetIndependenceAge
	}
	if p.ExpectedReturnAPR != nil {
		base.nominal = *p.ExpectedReturnAPR
	}
	if p.InflationAPR != nil {
		base.inflation = *p.InflationAPR
	}
	for _, t := range investedTerms(pb.Accounts, in.Terms) {
		if t.Kind != domain.RetirementKind401k && t.Kind != domain.RetirementKindRoth401k {
			base.own += 12 * t.MonthlyContribution
		}
	}

	notes := []string{
		fmt.Sprintf("Age %d. Net worth %s includes %s in checking and savings. Only investments grow in this model.", age, pb.NetWorth.USD(), qc.Baseline.LiquidAssets.USD()),
		"Today's dollars. Return less inflation, with constant year-end contributions and employer match. Actual returns and taxes can change the outcome.",
	}
	if base.age < age {
		notes = append(notes, fmt.Sprintf("The saved target age of %d has passed. The baseline uses today's balance.", base.age))
		base.age = age
	}
	if p.TargetAnnualSpend == nil || *p.TargetAnnualSpend <= 0 {
		notes = append(notes, "Baseline spending uses annualized essentials.")
		if p.OverrideEssentialExpenses == nil && (qc.Baseline.MonthsOfData < 3 || qc.Baseline.BucketCoverage < bucketCoverageFloor) {
			notes = append(notes, "Limited spending history or budget coverage. Check your spending target.")
		}
	}
	if !known {
		notes = append(notes, "Payroll savings and match are excluded because the contribution rate is missing.")
	} else if p.MatchPct == nil || p.MatchLimitPct == nil {
		notes = append(notes, "Incomplete employer match terms. No match is assumed.")
	}
	investedCount := 0
	for _, a := range pb.Accounts {
		if a.HasRole(domain.RoleInvestment) {
			investedCount++
		}
	}
	if investedCount == 0 {
		notes = append(notes, "No accounts are classified as investments. Starting investments are zero.")
	}
	out.Source = "Wealth & retirement · " + today.Format("Jan 2, 2006")
	out.Columns = []string{"Assumptions"}
	out.Rows = [][]string{{"Years to retirement"}, {"Invested now"}, {"Own savings / year"}, {"Employer match / year"}, {"Annual spending goal"}, {"Expected return"}, {"Inflation"}, {"Real return"}, {"Withdrawal rate"}}
	add := func(label string, c retirementCase) error {
		c.years = c.age - age
		summary, err := c.projection(label)
		if err != nil {
			return err
		}
		out.Retirement = append(out.Retirement, summary)
		out.Columns = append(out.Columns, label)
		values := []string{strconv.Itoa(c.years), c.invested.USD(), c.own.USD(), c.match.USD(), c.spending.USD(), pct(c.nominal, 2), pct(c.inflation, 2), pct(c.nominal-c.inflation, 2), pct(qc.withdrawalRate(), 2)}
		for i, v := range values {
			out.Rows[i] = append(out.Rows[i], v)
		}
		return nil
	}
	if err := add("Current plan", base); err != nil {
		return out, err
	}
	if o != (RetirementOptions{}) {
		alt := base
		if o.Age != nil {
			alt.age = *o.Age
		}
		if o.ReturnBPS != nil {
			alt.nominal = float64(*o.ReturnBPS) / 10000
		}
		if o.AnnualSpend != nil {
			alt.spending = *o.AnnualSpend
			alt.target = money.Money(float64(alt.spending) / qc.withdrawalRate())
		}
		if o.ExtraMonthly > 0 {
			if alt.age == age {
				return out, ErrRetirementOptions
			}
			alt.own += 12 * o.ExtraMonthly
			notes = append(notes, fmt.Sprintf("What-if includes %s extra per month outside payroll.", o.ExtraMonthly.USD()))
		}
		if err := add("What-if", alt); err != nil {
			return out, err
		}
	}
	notes = append(notes, "Required monthly saving is your total excluding employer match. Affordability and account limits for extra savings are not checked.")
	out.Note = strings.Join(notes, " ")
	return out, nil
}
