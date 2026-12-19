package domain

import (
	"slices"
	"time"

	"ntdkhiem/ppbudget-go/pkg/money"
)

type User struct {
	ID           string    `json:"id"`
	Email        string    `json:"email"`
	PasswordHash string    `json:"-"`
	IsAdmin      bool      `json:"is_admin"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type Account struct {
	ID     string `json:"id"`
	UserID string `json:"user_id"`
	Name   string `json:"name"`
	Type   string `json:"type"`
	// Role is what the account is -- checking, a card, a 401(k) -- where Type is
	// only which side of the balance sheet it sits on. Nil is unclassified.
	Role           *string     `json:"role,omitempty"`
	Currency       string      `json:"currency"`
	CurrentBalance money.Money `json:"current_balance"`
	BalanceAsOf    *time.Time  `json:"balance_as_of,omitempty"`
	BalanceSource  *string     `json:"balance_source,omitempty"`
	// BalanceOnly accounts keep no transactions; their balance comes from snapshots only.
	BalanceOnly bool      `json:"balance_only"`
	SimplefinID *string   `json:"simplefin_id,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// Account roles. The planning engine reads these rather than Type: a 401(k)
// and a checking account are both assets, and only one of them is cash.
const (
	RoleChecking   = "checking"
	RoleSavings    = "savings"
	RoleInvestment = "investment"
	RoleProperty   = "property"
	RoleCreditCard = "credit_card"
	RoleLoan       = "loan"
	RoleMortgage   = "mortgage"
)

// AccountTypeForRole returns the balance-sheet side a role belongs to, and
// whether the role is recognised. The schema enforces the same pairing.
func AccountTypeForRole(role string) (string, bool) {
	switch role {
	case RoleChecking, RoleSavings, RoleInvestment, RoleProperty:
		return "asset", true
	case RoleCreditCard, RoleLoan, RoleMortgage:
		return "liability", true
	}
	return "", false
}

// AccountUpdate is an edit to an account's settings.
type AccountUpdate struct {
	Name     string
	Type     string
	Currency string
	// OpeningBalance nil leaves the opening snapshot untouched.
	OpeningBalance *int64
	// RoleSet false leaves the role alone; true writes Role, where nil clears
	// it back to unclassified.
	RoleSet bool
	Role    *string
}

// BalanceSnapshot anchors an account's balance at the end of AsOfDate (UTC).
// AsOfDate is nil for the opening snapshot, stored as '-infinity' in the database.
type BalanceSnapshot struct {
	ID               string       `json:"id"`
	AccountID        string       `json:"account_id"`
	AsOfDate         *time.Time   `json:"as_of_date"`
	Balance          money.Money  `json:"balance"`
	AvailableBalance *money.Money `json:"available_balance,omitempty"`
	Source           string       `json:"source"`
	ReportedAt       *time.Time   `json:"reported_at,omitempty"`
	CreatedAt        time.Time    `json:"created_at"`
}

const (
	BalanceSourceOpening   = "opening"
	BalanceSourceSimplefin = "simplefin"
	BalanceSourceManual    = "manual"
)

type Transaction struct {
	ID         string      `json:"id"`
	UserID     string      `json:"user_id"`
	AccountID  string      `json:"account_id"`
	CategoryID *string     `json:"category_id,omitempty"`
	Amount     money.Money `json:"amount"`
	Date       time.Time   `json:"date"`
	// BudgetMonth is the first of the month the transaction counts toward,
	// when that is not the month it posted -- rent paid a few days early.
	// Nil means its own month. Spending by period follows it; the ledger and
	// balances keep Date.
	BudgetMonth           *time.Time        `json:"budget_month,omitempty"`
	Description           string            `json:"description"`
	Notes                 *string           `json:"notes,omitempty"`
	IsReviewed            bool              `json:"is_reviewed"`
	IsReconciled          bool              `json:"is_reconciled"`
	IsPending             bool              `json:"is_pending"`
	AwaitingReimbursement bool              `json:"awaiting_reimbursement"`
	SimplefinAccountID    *string           `json:"simplefin_account_id,omitempty"`
	SubscriptionID        *string           `json:"subscription_id,omitempty"`
	PaysFor               []TransactionLink `json:"pays_for,omitempty"`
	PaidBy                []TransactionLink `json:"paid_by,omitempty"`
	EffectiveAmount       money.Money       `json:"effective_amount"`
}

// TransactionRuleUpdate is the narrow set of fields the rules engine may
// change on a transaction. It exists so an apply does not have to round-trip
// the full transaction (and rewrite its transaction_links rows) to set a
// category.
type TransactionRuleUpdate struct {
	ID             string
	CategoryID     *string
	SubscriptionID *string
	AccountID      string
	// BudgetMonth is written as given: the transaction's current value when
	// no rule moved it.
	BudgetMonth *time.Time
}

// BudgetMonthChange is an edit to a transaction's budget month. Set false
// leaves it as it is, so a client that does not know the field cannot clear
// it; Set with a nil Month returns the transaction to its own month.
type BudgetMonthChange struct {
	Set   bool
	Month *time.Time
}

type TransactionLink struct {
	TransactionID string      `json:"transaction_id"`
	Amount        money.Money `json:"amount"`
	Description   string      `json:"description,omitempty"`
	Date          time.Time   `json:"date,omitempty"`
}

type TransactionWithBalance struct {
	Transaction
	RunningBalance money.Money `json:"running_balance"`
}

type Category struct {
	ID               string    `json:"id"`
	UserID           string    `json:"user_id"`
	Name             string    `json:"name"`
	Type             string    `json:"type"`
	TransactionCount int       `json:"transaction_count"`
	CreatedAt        time.Time `json:"created_at"`
}

// CategoryMergeResult counts what a category merge repointed at the target.
// Budgets is the number of source budget rows folded into the target's.
type CategoryMergeResult struct {
	Transactions      int64 `json:"transactions"`
	Subscriptions     int64 `json:"subscriptions"`
	RuleActions       int64 `json:"rule_actions"`
	Budgets           int64 `json:"budgets"`
	DeletedCategories int64 `json:"deleted_categories"`
}

type Rule struct {
	ID          string          `json:"id"`
	UserID      string          `json:"user_id"`
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	TriggerType string          `json:"trigger_type"`
	Strictness  string          `json:"strictness"`
	Priority    int             `json:"priority"`
	IsActive    bool            `json:"is_active"`
	Conditions  []RuleCondition `json:"conditions"`
	Actions     []RuleAction    `json:"actions"`
	CreatedAt   time.Time       `json:"created_at"`
	UpdatedAt   time.Time       `json:"updated_at"`
}

type RuleCondition struct {
	ID       string `json:"id"`
	RuleID   string `json:"rule_id"`
	Field    string `json:"field"`
	Operator string `json:"operator"`
	Value    string `json:"value"`
}

type RuleAction struct {
	ID         string `json:"id"`
	RuleID     string `json:"rule_id"`
	ActionType string `json:"action_type"`
	Value      string `json:"value"`
}

type Budget struct {
	ID         string      `json:"id"`
	UserID     string      `json:"user_id"`
	Name       string      `json:"name"`
	CategoryID string      `json:"category_id"`
	Amount     money.Money `json:"amount_cents"`
	PeriodType string      `json:"period_type"`
	StartDate  time.Time   `json:"start_date"`
	EndDate    time.Time   `json:"end_date"`
	Bucket     string      `json:"bucket"`
	CreatedAt  time.Time   `json:"created_at"`
	UpdatedAt  time.Time   `json:"updated_at"`
}

type BudgetSummary struct {
	Budget
	SpentTotal  money.Money `json:"spent_total"`
	SpentPerDay money.Money `json:"spent_per_day"`
	LeftTotal   money.Money `json:"left_total"`
	LeftPerDay  money.Money `json:"left_per_day"`
}

type CategorySpend struct {
	CategoryID *string     `json:"category_id"` // nil for uncategorized
	Name       string      `json:"name"`
	TotalSpent money.Money `json:"total_spent"`
}

type NetWorthPoint struct {
	Month       time.Time   `json:"month"`
	Assets      money.Money `json:"assets"`
	Liabilities money.Money `json:"liabilities"`
	NetWorth    money.Money `json:"net_worth"`
}

type ReportsSummary struct {
	InPeriod           money.Money `json:"in_period"`
	OutPeriod          money.Money `json:"out_period"`
	SubscriptionsToPay money.Money `json:"subscriptions_to_pay"`
	SubscriptionsPaid  money.Money `json:"subscriptions_paid"`
	LeftToSpend        money.Money `json:"left_to_spend"`
	NetWorth           money.Money `json:"net_worth"`
}

type Subscription struct {
	ID              string      `json:"id"`
	UserID          string      `json:"user_id"`
	Name            string      `json:"name"`
	Amount          money.Money `json:"amount"`
	BillingCycle    string      `json:"billing_cycle"`
	NextBillingDate time.Time   `json:"next_billing_date"`
	CategoryID      *string     `json:"category_id,omitempty"`
	// LastPaidDate is the posted date of the latest payment linked to the
	// subscription, if any. Only ListSubscriptions fills it.
	LastPaidDate *time.Time `json:"last_paid_date"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

type SearchResult struct {
	Transactions  []Transaction  `json:"transactions"`
	Categories    []Category     `json:"categories"`
	Accounts      []Account      `json:"accounts"`
	Subscriptions []Subscription `json:"subscriptions"`
}

// Planning

type PlanningMonth struct {
	SubscriptionOutflow money.Money `json:"-"` // Part of Outflow replaced by scheduled bills in forecasts.
	Month               time.Time   `json:"month"`
	Income              money.Money `json:"income"`
	Outflow             money.Money `json:"outflow"`
	Needs               money.Money `json:"needs"`      // spend in categories budgeted 'needs' that month
	Wants               money.Money `json:"wants"`      // spend in categories budgeted 'wants' that month
	Savings             money.Money `json:"savings"`    // spend in categories budgeted 'savings' that month
	Unbucketed          money.Money `json:"unbucketed"` // spend in categories with no budget row that month
	NetWorth            money.Money `json:"net_worth"`
}

type PlanningAccount struct {
	ID      string      `json:"id"`
	Name    string      `json:"name"`
	Type    string      `json:"type"`
	Role    *string     `json:"role,omitempty"`
	Balance money.Money `json:"balance"`
}

// HasRole reports whether the account is classified as any of roles.
func (a PlanningAccount) HasRole(roles ...string) bool {
	return a.Role != nil && slices.Contains(roles, *a.Role)
}

type PlanningBaseline struct {
	Months           []PlanningMonth   `json:"months"`
	LiquidAssets     money.Money       `json:"liquid_assets"`     // sum of asset accounts, now
	TotalLiabilities money.Money       `json:"total_liabilities"` // negative
	NetWorth         money.Money       `json:"net_worth"`
	Accounts         []PlanningAccount `json:"accounts"`
}
