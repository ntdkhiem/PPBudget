package service

import (
	"context"
	"fmt"

	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"

	"ntdkhiem/ppbudget-go/internal/ai"
	"ntdkhiem/ppbudget-go/internal/config"
	"ntdkhiem/ppbudget-go/internal/domain"
	apperrors "ntdkhiem/ppbudget-go/internal/errors"
	"ntdkhiem/ppbudget-go/internal/repository"
)

type Service struct {
	assistants map[string]ai.Provider
	repo       *repository.Repository
	logger     *slog.Logger
	cfg        *config.Config

	mu           sync.RWMutex
	nextAutoSync time.Time
}

func New(repo *repository.Repository, logger *slog.Logger, cfg *config.Config) *Service {
	s := &Service{repo: repo, logger: logger, cfg: cfg, assistants: make(map[string]ai.Provider)}
	if cfg != nil {
		if cfg.OpenAIKey != "" {
			s.assistants["openai"] = ai.OpenAI{Key: cfg.OpenAIKey}
		}
		if g := (ai.Groq{Key: cfg.GroqKey, Name: cfg.GroqModel}); g.Configured() {
			s.assistants["groq"] = g
		}
		if o := (ai.Ollama{BaseURL: cfg.OllamaBaseURL, Name: cfg.OllamaModel}); o.Configured() {
			s.assistants["ollama"] = o
		}
	}
	return s
}

func (s *Service) SetNextAutoSync(t time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.nextAutoSync = t
}

func (s *Service) GetNextAutoSync() time.Time {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.nextAutoSync
}

func (s *Service) GetTransaction(ctx context.Context, userID, id string) (*domain.Transaction, error) {
	return s.repo.GetTransaction(ctx, userID, id)
}

func (s *Service) ListTransactions(ctx context.Context, f domain.TransactionFilter) ([]domain.TransactionWithBalance, error) {
	return s.repo.ListTransactions(ctx, f)
}

func (s *Service) ReviewTransaction(ctx context.Context, userID, txnID string, categoryID *string) error {
	return s.repo.MarkReviewed(ctx, userID, txnID, categoryID)
}

func (s *Service) ListAccounts(ctx context.Context, userID string) ([]domain.Account, error) {
	return s.repo.ListAccounts(ctx, userID)
}

// Categories

func (s *Service) CreateCategory(ctx context.Context, userID, name, catType string) error {
	return s.repo.CreateCategory(ctx, userID, name, catType)
}

func (s *Service) UpdateCategory(ctx context.Context, userID, id, name, catType string) error {
	return s.repo.UpdateCategory(ctx, userID, id, name, catType)
}

func (s *Service) DeleteCategory(ctx context.Context, userID, id string) error {
	return s.repo.DeleteCategory(ctx, userID, id)
}

// MergeCategories folds sourceIDs into targetID; see Repository.MergeCategories.
// Duplicate source ids are ignored.
func (s *Service) MergeCategories(ctx context.Context, userID, targetID string, sourceIDs []string) (domain.CategoryMergeResult, error) {
	if _, err := uuid.Parse(targetID); err != nil {
		return domain.CategoryMergeResult{}, apperrors.ErrNotFound
	}
	seen := make(map[string]bool, len(sourceIDs))
	var sources []string
	for _, id := range sourceIDs {
		if _, err := uuid.Parse(id); err != nil {
			return domain.CategoryMergeResult{}, fmt.Errorf("%w: %q is not a category id", apperrors.ErrInvalidInput, id)
		}
		if id == targetID {
			return domain.CategoryMergeResult{}, fmt.Errorf("%w: a category cannot be merged into itself", apperrors.ErrInvalidInput)
		}
		if !seen[id] {
			seen[id] = true
			sources = append(sources, id)
		}
	}
	if len(sources) == 0 {
		return domain.CategoryMergeResult{}, fmt.Errorf("%w: choose at least one category to merge", apperrors.ErrInvalidInput)
	}
	return s.repo.MergeCategories(ctx, userID, targetID, sources)
}

func (s *Service) ListCategories(ctx context.Context, userID string) ([]domain.Category, error) {
	return s.repo.ListCategories(ctx, userID)
}

// Rules

func (s *Service) ListRulesDetailed(ctx context.Context, userID string) ([]domain.Rule, error) {
	return s.repo.ListRulesDetailed(ctx, userID)
}

func (s *Service) CreateRule(ctx context.Context, userID string, rule *domain.Rule) error {
	NormalizeRule(rule)
	if err := ValidateRule(rule); err != nil {
		return err
	}
	rule.UserID = userID
	return s.repo.CreateRule(ctx, rule)
}

func (s *Service) UpdateRule(ctx context.Context, userID string, rule *domain.Rule) error {
	NormalizeRule(rule)
	if err := ValidateRule(rule); err != nil {
		return err
	}
	rule.UserID = userID
	return s.repo.UpdateRule(ctx, rule)
}

func (s *Service) GetRule(ctx context.Context, userID, id string) (*domain.Rule, error) {
	return s.repo.GetRule(ctx, userID, id)
}

func (s *Service) DeleteRule(ctx context.Context, userID, id string) error {
	return s.repo.DeleteRule(ctx, userID, id)
}

// Budgets

func (s *Service) CreateBudget(ctx context.Context, userID string, budget *domain.Budget) error {
	budget.UserID = userID
	return s.repo.CreateBudget(ctx, budget)
}

func (s *Service) UpdateBudget(ctx context.Context, userID string, budget *domain.Budget) error {
	budget.UserID = userID
	return s.repo.UpdateBudget(ctx, budget)
}

func (s *Service) DeleteBudget(ctx context.Context, userID, id string, allMonths bool) error {
	return s.repo.DeleteBudget(ctx, userID, id, allMonths)
}

func (s *Service) GetBudgetsSummary(ctx context.Context, userID string, month, today time.Time) ([]domain.BudgetSummary, error) {
	return s.repo.GetBudgetsSummary(ctx, userID, month, today)
}

func (s *Service) GetUnbudgetedSpending(ctx context.Context, userID string, month, today time.Time) ([]domain.CategorySpend, error) {
	return s.repo.GetUnbudgetedSpending(ctx, userID, month, today)
}

// Accounts

func (s *Service) CreateAccount(ctx context.Context, userID, name, accType, currency string, openingBalance int64, role *string) (string, error) {
	return s.repo.CreateAccount(ctx, userID, name, accType, currency, openingBalance, role)
}

func (s *Service) GetAccount(ctx context.Context, userID, id string) (*domain.Account, error) {
	return s.repo.GetAccount(ctx, userID, id)
}

func (s *Service) UpdateAccount(ctx context.Context, userID, id string, u domain.AccountUpdate) error {
	return s.repo.UpdateAccount(ctx, userID, id, u)
}

func (s *Service) DeleteAccount(ctx context.Context, userID, id string) error {
	return s.repo.DeleteAccount(ctx, userID, id)
}

// Transactions (Manual)

func (s *Service) CreateTransaction(ctx context.Context, userID, accountID string, amount int64, date time.Time, description string, notes *string, categoryID *string, subscriptionID *string) error {
	return s.repo.CreateTransaction(ctx, userID, accountID, amount, date, description, notes, categoryID, subscriptionID)
}

func (s *Service) DeleteTransaction(ctx context.Context, userID, id string) error {
	return s.repo.DeleteTransaction(ctx, userID, id)
}

func (s *Service) BulkDeleteTransactions(ctx context.Context, userID string, ids []string) error {
	return s.repo.BulkDeleteTransactions(ctx, userID, ids)
}

func (s *Service) BulkUpdateTransactionsCategory(ctx context.Context, userID string, ids []string, categoryID string) error {
	return s.repo.BulkUpdateTransactionsCategory(ctx, userID, ids, categoryID)
}

func (s *Service) UpdateTransaction(ctx context.Context, userID, id, accountID string, amount int64, date time.Time, description string, notes *string, categoryID *string, subscriptionID *string, paysFor []domain.TransactionLink, paidBy []domain.TransactionLink, awaitingReimbursement *bool, budgetMonth domain.BudgetMonthChange) error {
	if budgetMonth.Set {
		budgetMonth.Month = budgetMonthFor(date, budgetMonth.Month)
	}
	return s.repo.UpdateTransaction(ctx, userID, id, accountID, amount, date, description, notes, categoryID, subscriptionID, paysFor, paidBy, awaitingReimbursement, budgetMonth)
}

// Reports

func (s *Service) GetNetWorthTrend(ctx context.Context, userID string, startDate, endDate time.Time) ([]domain.NetWorthPoint, error) {
	return s.repo.GetNetWorthTrend(ctx, userID, startDate, endDate)
}

func (s *Service) GetSpendingByCategory(ctx context.Context, userID string, startDate, endDate time.Time) ([]domain.CategorySpend, error) {
	return s.repo.GetSpendingByCategory(ctx, userID, startDate, endDate)
}

func (s *Service) GetReportsSummary(ctx context.Context, userID string, startDate, endDate time.Time) (*domain.ReportsSummary, error) {
	return s.repo.GetReportsSummary(ctx, userID, startDate, endDate)
}

func (s *Service) GetPlanningBaseline(ctx context.Context, userID string, months int) (*domain.PlanningBaseline, error) {
	return s.repo.GetPlanningBaseline(ctx, userID, months)
}
