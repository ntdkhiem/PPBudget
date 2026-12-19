package repository

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"ntdkhiem/ppbudget-go/internal/domain"
	apperrors "ntdkhiem/ppbudget-go/internal/errors"
)

// Only this summary and the formatted table are included in the preview.
type RetirementSummary struct {
	Label           string `json:"label"`
	Age             int    `json:"age"`
	Projected       string `json:"projected"`
	Target          string `json:"target"`
	Funded          string `json:"funded"`
	Shortfall       string `json:"shortfall,omitempty"`
	Surplus         string `json:"surplus,omitempty"`
	RequiredMonthly string `json:"required_monthly,omitempty"`
}

type RetirementInputs struct {
	Profile  domain.WealthProfile
	Planning domain.PlanningBaseline
	Terms    []domain.RetirementAccountTerms
	Limits   domain.TaxLimits
}

var ErrRetirementLimits = errors.New("missing workplace contribution limits")

// Mirror the Wealth page's baseline window (including the current month).
// Reading a preview must never run profile backfills or create quest state.
func (r *Repository) RetirementInputs(ctx context.Context, user string, today time.Time, lookback int) (RetirementInputs, error) {
	var in RetirementInputs
	err := r.withAssistantRead(ctx, user, func(ctx context.Context, tx pgx.Tx) error {
		p := &in.Profile
		err := tx.QueryRow(ctx, `
			SELECT date_of_birth, target_independence_age, gross_annual_income,
			       deferral_pct, match_pct, match_limit_pct, expected_return_apr,
			       inflation_apr, withdrawal_rate, target_annual_spend, override_essential_expenses
			FROM wealth_profiles WHERE user_id = $1
		`, user).Scan(&p.DateOfBirth, &p.TargetIndependenceAge, &p.GrossAnnualIncome,
			&p.DeferralPct, &p.MatchPct, &p.MatchLimitPct, &p.ExpectedReturnAPR,
			&p.InflationAPR, &p.WithdrawalRate, &p.TargetAnnualSpend, &p.OverrideEssentialExpenses)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if p.DeferralPct != nil && *p.DeferralPct > 0 {
			in.Limits, err = taxLimits(ctx, tx, today.Year())
			if errors.Is(err, apperrors.ErrNotFound) {
				return ErrRetirementLimits
			}
			if err != nil {
				return err
			}
			if limit, ok := in.Limits.Amount(domain.LimitElectiveDeferral402g); !ok || limit <= 0 {
				return ErrRetirementLimits
			}
		}
		if err := planningAccounts(ctx, tx, user, &in.Planning); err != nil {
			return err
		}
		in.Terms, err = retirementAccountTerms(ctx, tx, user)
		if err != nil {
			return err
		}
		if (p.TargetAnnualSpend == nil || *p.TargetAnnualSpend <= 0) && p.OverrideEssentialExpenses == nil {
			months, order, err := monthlyCashflow(ctx, tx, user, lookback, &today)
			if err != nil {
				return err
			}
			for _, key := range order {
				in.Planning.Months = append(in.Planning.Months, *months[key])
			}
		}
		return nil
	})
	return in, err
}
