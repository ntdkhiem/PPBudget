package handler

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"ntdkhiem/ppbudget-go/internal/config"
	"ntdkhiem/ppbudget-go/internal/domain"
	apperrors "ntdkhiem/ppbudget-go/internal/errors"
	"ntdkhiem/ppbudget-go/internal/middleware"
	"ntdkhiem/ppbudget-go/internal/service"

	"github.com/go-chi/chi/v5"
)

type Handler struct {
	svc    *service.Service
	logger *slog.Logger
	cfg    *config.Config
}

func New(svc *service.Service, logger *slog.Logger, cfg *config.Config) *Handler {
	return &Handler{svc: svc, logger: logger, cfg: cfg}
}

func (h *Handler) ListTransactions(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.GetUserID(r.Context())
	if !ok || userID == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	accountID := r.URL.Query().Get("account_id")
	if accountID == "all" {
		accountID = ""
	}

	// Handle optional cursor pagination
	var cursorDate *time.Time
	var cursorID *string
	if dateStr := r.URL.Query().Get("cursor_date"); dateStr != "" {
		t, err := time.Parse(time.RFC3339, dateStr)
		if err == nil {
			cursorDate = &t
			if id := r.URL.Query().Get("cursor_id"); id != "" {
				cursorID = &id
			}
		}
	}

	var startDate *time.Time
	var endDate *time.Time
	if dateStr := r.URL.Query().Get("start_date"); dateStr != "" {
		t, err := time.Parse("2006-01-02", dateStr)
		if err == nil {
			startDate = &t
		}
	}
	if dateStr := r.URL.Query().Get("end_date"); dateStr != "" {
		t, err := time.Parse("2006-01-02", dateStr)
		if err == nil {
			endDate = &t
		}
	}

	unreviewedStr := r.URL.Query().Get("unreviewed")
	unreviewedOnly := unreviewedStr == "true"

	search := r.URL.Query().Get("search")

	var accountIDs []string
	if accountsStr := r.URL.Query().Get("accounts"); accountsStr != "" {
		accountIDs = strings.Split(accountsStr, ",")
	}
	var categoryIDs []string
	if categoriesStr := r.URL.Query().Get("categories"); categoriesStr != "" {
		categoryIDs = strings.Split(categoriesStr, ",")
	}
	txnType := r.URL.Query().Get("type")
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))

	// date_basis=budget bounds the range by the month each transaction counts
	// toward instead of the day it posted.
	dateBasis := r.URL.Query().Get("date_basis")
	if dateBasis != "" && dateBasis != domain.DateBasisPosted && dateBasis != domain.DateBasisBudget {
		writeError(w, http.StatusBadRequest, "date_basis must be posted or budget")
		return
	}

	filter := domain.TransactionFilter{
		DateBasis:             dateBasis,
		Limit:                 limit,
		UserID:                userID,
		AccountID:             accountID,
		AccountIDs:            accountIDs,
		CategoryIDs:           categoryIDs,
		Type:                  txnType,
		CursorDate:            cursorDate,
		CursorID:              cursorID,
		UnreviewedOnly:        unreviewedOnly,
		AwaitingReimbursement: r.URL.Query().Get("awaiting_reimbursement") == "true",
		StartDate:             startDate,
		EndDate:               endDate,
		Search:                search,
	}

	txns, err := h.svc.ListTransactions(r.Context(), filter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to fetch transactions")
		return
	}

	writeJSON(w, http.StatusOK, txns)
}

func (h *Handler) ListAccounts(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.GetUserID(r.Context())
	if !ok || userID == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	accounts, err := h.svc.ListAccounts(r.Context(), userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to fetch accounts")
		return
	}
	writeJSON(w, http.StatusOK, accounts)
}

func (h *Handler) ReviewTransaction(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.GetUserID(r.Context())
	if !ok || userID == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	txnID := chi.URLParam(r, "id")
	if txnID == "" {
		writeError(w, http.StatusBadRequest, "transaction id is required")
		return
	}

	var body struct {
		CategoryID *string `json:"category_id"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body) // allow empty body

	err := h.svc.ReviewTransaction(r.Context(), userID, txnID, body.CategoryID)
	if err != nil {
		if errors.Is(err, apperrors.ErrNotFound) {
			writeError(w, http.StatusNotFound, "transaction not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to review transaction")
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"status": "reviewed"})
}

// Helpers
func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]string{"error": message})
}

// --- Categories & Rules ---

func (h *Handler) ListCategories(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.GetUserID(r.Context())
	if !ok || userID == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	categories, err := h.svc.ListCategories(r.Context(), userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list categories")
		return
	}
	writeJSON(w, http.StatusOK, categories)
}

func (h *Handler) ListRules(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.GetUserID(r.Context())
	if !ok || userID == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	rules, err := h.svc.ListRulesDetailed(r.Context(), userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list rules")
		return
	}
	writeJSON(w, http.StatusOK, rules)
}

func (h *Handler) CreateRule(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.GetUserID(r.Context())
	if !ok || userID == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var rule domain.Rule
	if err := json.NewDecoder(r.Body).Decode(&rule); err != nil {
		writeError(w, http.StatusBadRequest, "invalid payload")
		return
	}
	if err := h.svc.CreateRule(r.Context(), userID, &rule); err != nil {
		if errors.Is(err, apperrors.ErrInvalidInput) {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to create rule")
		return
	}
	writeJSON(w, http.StatusCreated, rule)
}

func (h *Handler) GetRule(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.GetUserID(r.Context())
	if !ok || userID == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	id := chi.URLParam(r, "id")
	rule, err := h.svc.GetRule(r.Context(), userID, id)
	if err != nil {
		if errors.Is(err, apperrors.ErrNotFound) {
			writeError(w, http.StatusNotFound, "rule not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to get rule")
		return
	}
	writeJSON(w, http.StatusOK, rule)
}

func (h *Handler) UpdateRule(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.GetUserID(r.Context())
	if !ok || userID == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	id := chi.URLParam(r, "id")
	var rule domain.Rule
	if err := json.NewDecoder(r.Body).Decode(&rule); err != nil {
		writeError(w, http.StatusBadRequest, "invalid payload")
		return
	}
	rule.ID = id
	if err := h.svc.UpdateRule(r.Context(), userID, &rule); err != nil {
		if errors.Is(err, apperrors.ErrNotFound) {
			writeError(w, http.StatusNotFound, "rule not found")
			return
		}
		if errors.Is(err, apperrors.ErrInvalidInput) {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to update rule")
		return
	}
	writeJSON(w, http.StatusOK, rule)
}

func (h *Handler) DeleteRule(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.GetUserID(r.Context())
	if !ok || userID == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	id := chi.URLParam(r, "id")
	if err := h.svc.DeleteRule(r.Context(), userID, id); err != nil {
		if errors.Is(err, apperrors.ErrNotFound) {
			writeError(w, http.StatusNotFound, "rule not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to delete rule")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handler) ApplyRule(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.GetUserID(r.Context())
	if !ok || userID == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	id := chi.URLParam(r, "id")
	var payload struct {
		RunAll    bool   `json:"run_all"`
		StartDate string `json:"start_date"`
		EndDate   string `json:"end_date"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeError(w, http.StatusBadRequest, "invalid payload")
		return
	}

	sDate, eDate := parseRuleDateRange(payload.RunAll, payload.StartDate, payload.EndDate)

	updatedCount, err := h.svc.ApplyRule(r.Context(), userID, id, payload.RunAll, sDate, eDate)
	if err != nil {
		if errors.Is(err, apperrors.ErrNotFound) {
			writeError(w, http.StatusNotFound, "rule not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to apply rule")
		return
	}

	writeJSON(w, http.StatusOK, map[string]int{"updated_count": updatedCount})
}

// PreviewRule dry-runs a rule and reports what would change without writing
// anything. The rule in the body need not be saved, so the rules dialog can
// preview before the rule exists.
func (h *Handler) PreviewRule(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.GetUserID(r.Context())
	if !ok || userID == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var payload struct {
		domain.Rule
		RunAll    bool   `json:"run_all"`
		StartDate string `json:"start_date"`
		EndDate   string `json:"end_date"`
		Limit     int    `json:"limit"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeError(w, http.StatusBadRequest, "invalid payload")
		return
	}

	rule := payload.Rule
	// A preview never writes, so a name is irrelevant -- but ValidateRule
	// requires one. Supply a placeholder so previewing a half-filled form
	// reports the condition problems that actually matter.
	if strings.TrimSpace(rule.Name) == "" {
		rule.Name = "preview"
	}

	sDate, eDate := parseRuleDateRange(payload.RunAll, payload.StartDate, payload.EndDate)

	preview, err := h.svc.PreviewRule(r.Context(), userID, &rule, payload.RunAll, sDate, eDate, payload.Limit)
	if err != nil {
		if errors.Is(err, apperrors.ErrInvalidInput) {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to preview rule")
		return
	}

	writeJSON(w, http.StatusOK, preview)
}

// parseRuleDateRange parses the apply/preview date scoping. Unparseable dates
// are treated as absent, matching the previous behavior.
func parseRuleDateRange(runAll bool, startDate, endDate string) (*time.Time, *time.Time) {
	if runAll {
		return nil, nil
	}
	var sDate, eDate *time.Time
	if startDate != "" {
		if t, err := time.Parse(time.RFC3339, startDate); err == nil {
			sDate = &t
		}
	}
	if endDate != "" {
		if t, err := time.Parse(time.RFC3339, endDate); err == nil {
			eDate = &t
		}
	}
	return sDate, eDate
}

func (h *Handler) CreateCategory(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.GetUserID(r.Context())
	if !ok || userID == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var body struct {
		Name string `json:"name"`
		Type string `json:"type"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid payload")
		return
	}
	if body.Name == "" || body.Type == "" {
		writeError(w, http.StatusBadRequest, "name and type are required")
		return
	}

	err := h.svc.CreateCategory(r.Context(), userID, body.Name, body.Type)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create category")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"status": "ok"})
}

func (h *Handler) UpdateCategory(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.GetUserID(r.Context())
	if !ok || userID == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	id := chi.URLParam(r, "id")
	if id == "" {
		writeError(w, http.StatusBadRequest, "id is required")
		return
	}

	var body struct {
		Name string `json:"name"`
		Type string `json:"type"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid payload")
		return
	}

	err := h.svc.UpdateCategory(r.Context(), userID, id, body.Name, body.Type)
	if err != nil {
		if errors.Is(err, apperrors.ErrNotFound) {
			writeError(w, http.StatusNotFound, "category not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to update category")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handler) DeleteCategory(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.GetUserID(r.Context())
	if !ok || userID == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	id := chi.URLParam(r, "id")
	if id == "" {
		writeError(w, http.StatusBadRequest, "id is required")
		return
	}

	err := h.svc.DeleteCategory(r.Context(), userID, id)
	if err != nil {
		if errors.Is(err, apperrors.ErrNotFound) {
			writeError(w, http.StatusNotFound, "category not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to delete category")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// MergeCategories folds the categories in source_ids into the {id} category
// and deletes them.
func (h *Handler) MergeCategories(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.GetUserID(r.Context())
	if !ok || userID == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	id := chi.URLParam(r, "id")
	if id == "" {
		writeError(w, http.StatusBadRequest, "id is required")
		return
	}

	var body struct {
		SourceIDs []string `json:"source_ids"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid payload")
		return
	}

	res, err := h.svc.MergeCategories(r.Context(), userID, id, body.SourceIDs)
	if err != nil {
		switch {
		case errors.Is(err, apperrors.ErrInvalidInput):
			writeError(w, http.StatusBadRequest, err.Error())
		case errors.Is(err, apperrors.ErrNotFound):
			writeError(w, http.StatusNotFound, "category not found")
		default:
			writeError(w, http.StatusInternalServerError, "failed to merge categories")
		}
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// --- Budgets ---

func (h *Handler) CreateBudget(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.GetUserID(r.Context())
	if !ok || userID == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var budget domain.Budget
	if err := json.NewDecoder(r.Body).Decode(&budget); err != nil {
		writeError(w, http.StatusBadRequest, "invalid payload")
		return
	}
	if budget.Bucket == "" {
		budget.Bucket = "needs"
	} else if budget.Bucket != "needs" && budget.Bucket != "wants" && budget.Bucket != "savings" {
		writeError(w, http.StatusBadRequest, "invalid bucket")
		return
	}

	if err := h.svc.CreateBudget(r.Context(), userID, &budget); err != nil {
		if errors.Is(err, apperrors.ErrConflict) {
			writeError(w, http.StatusConflict, "this category already has a budget for that month")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to create budget")
		return
	}
	writeJSON(w, http.StatusCreated, budget)
}

func (h *Handler) UpdateBudget(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.GetUserID(r.Context())
	if !ok || userID == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	id := chi.URLParam(r, "id")
	var budget domain.Budget
	if err := json.NewDecoder(r.Body).Decode(&budget); err != nil {
		writeError(w, http.StatusBadRequest, "invalid payload")
		return
	}
	if budget.Bucket == "" {
		budget.Bucket = "needs"
	} else if budget.Bucket != "needs" && budget.Bucket != "wants" && budget.Bucket != "savings" {
		writeError(w, http.StatusBadRequest, "invalid bucket")
		return
	}

	budget.ID = id
	if err := h.svc.UpdateBudget(r.Context(), userID, &budget); err != nil {
		if errors.Is(err, apperrors.ErrNotFound) {
			writeError(w, http.StatusNotFound, "budget not found")
			return
		}
		if errors.Is(err, apperrors.ErrConflict) {
			writeError(w, http.StatusConflict, "this category already has a budget for that month")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to update budget")
		return
	}
	writeJSON(w, http.StatusOK, budget)
}

func (h *Handler) DeleteBudget(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.GetUserID(r.Context())
	if !ok || userID == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	id := chi.URLParam(r, "id")
	allMonths := r.URL.Query().Get("all") == "true"
	if err := h.svc.DeleteBudget(r.Context(), userID, id, allMonths); err != nil {
		if errors.Is(err, apperrors.ErrNotFound) {
			writeError(w, http.StatusNotFound, "budget not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to delete budget")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handler) GetBudgetsSummary(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.GetUserID(r.Context())
	if !ok || userID == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	month, today, err := parseBudgetMonthQuery(r, time.Now())
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	budgets, err := h.svc.GetBudgetsSummary(r.Context(), userID, month, today)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to fetch budgets summary")
		return
	}
	writeJSON(w, http.StatusOK, budgets)
}

func (h *Handler) GetUnbudgetedSpending(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.GetUserID(r.Context())
	if !ok || userID == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	month, today, err := parseBudgetMonthQuery(r, time.Now())
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	spending, err := h.svc.GetUnbudgetedSpending(r.Context(), userID, month, today)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to fetch unbudgeted spending")
		return
	}
	writeJSON(w, http.StatusOK, spending)
}

// parseBudgetMonthQuery reads ?month=yyyy-mm (or yyyy-mm-dd) and the optional
// ?today=yyyy-mm-dd, the viewer's own calendar date. The server's clock is
// UTC, which for a US evening is already tomorrow; on the last day of a month
// that would mark the month finished. A today more than a day from the
// server's is ignored, since no timezone is that far off.
func parseBudgetMonthQuery(r *http.Request, now time.Time) (month, today time.Time, err error) {
	q := r.URL.Query()
	monthStr := q.Get("month")
	if monthStr == "" {
		return month, today, errors.New("month is required")
	}
	month, err = time.Parse("2006-01", monthStr)
	if err != nil {
		month, err = time.Parse("2006-01-02", monthStr)
		if err != nil {
			return month, today, errors.New("invalid month format")
		}
	}

	now = now.UTC()
	today = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	if raw := q.Get("today"); raw != "" {
		viewer, perr := time.Parse("2006-01-02", raw)
		if perr != nil {
			return month, today, errors.New("invalid today format")
		}
		if d := viewer.Sub(today); d >= -24*time.Hour && d <= 24*time.Hour {
			today = viewer
		}
	}
	return month, today, nil
}

// --- Accounts ---

var validAccountTypes = map[string]bool{
	"asset":     true,
	"liability": true,
	"income":    true,
	"expense":   true,
	"equity":    true,
}

func (h *Handler) CreateAccount(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.GetUserID(r.Context())
	if !ok || userID == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var body struct {
		Name           string         `json:"name"`
		Type           string         `json:"type"`
		Role           optionalString `json:"role"`
		Currency       string         `json:"currency"`
		OpeningBalance int64          `json:"opening_balance"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid payload")
		return
	}
	if strings.TrimSpace(body.Name) == "" {
		writeError(w, http.StatusBadRequest, "name is required")
		return
	}
	if !applyRoleType(w, body.Role.Value, &body.Type) {
		return
	}
	if !validAccountTypes[body.Type] {
		writeError(w, http.StatusBadRequest, "invalid account type")
		return
	}
	if body.Currency == "" {
		body.Currency = "USD"
	}

	id, err := h.svc.CreateAccount(r.Context(), userID, body.Name, body.Type, body.Currency, body.OpeningBalance, body.Role.Value)
	if err != nil {
		if errors.Is(err, apperrors.ErrInvalidInput) {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to create account")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"status": "ok", "id": id})
}

// optionalString tells a JSON key that was absent from one sent as null or
// "": UnmarshalJSON runs only for keys present in the body.
type optionalString struct {
	Set   bool
	Value *string
}

func (o *optionalString) UnmarshalJSON(b []byte) error {
	o.Set = true
	if string(b) == "null" {
		return nil
	}
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	if s != "" {
		o.Value = &s
	}
	return nil
}

// applyRoleType sets an account's type from its role. The role decides which
// side of the balance sheet an account is on, so a client that picks a role
// cannot also pick the wrong type. Writes a 400 and returns false for a role
// the schema does not know.
func applyRoleType(w http.ResponseWriter, role *string, accType *string) bool {
	if role == nil {
		return true
	}
	t, ok := domain.AccountTypeForRole(*role)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid account role")
		return false
	}
	*accType = t
	return true
}

func (h *Handler) GetAccount(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.GetUserID(r.Context())
	if !ok || userID == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	id := chi.URLParam(r, "id")
	if id == "" {
		writeError(w, http.StatusBadRequest, "id is required")
		return
	}

	account, err := h.svc.GetAccount(r.Context(), userID, id)
	if err != nil {
		if errors.Is(err, apperrors.ErrNotFound) {
			writeError(w, http.StatusNotFound, "account not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to get account")
		return
	}
	writeJSON(w, http.StatusOK, account)
}

func (h *Handler) UpdateAccount(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.GetUserID(r.Context())
	if !ok || userID == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	id := chi.URLParam(r, "id")
	if id == "" {
		writeError(w, http.StatusBadRequest, "id is required")
		return
	}

	var body struct {
		Name     string `json:"name"`
		Type     string `json:"type"`
		Currency string `json:"currency"`
		// Absent leaves the role alone; null or "" clears it to unclassified.
		Role           optionalString `json:"role"`
		OpeningBalance *int64         `json:"opening_balance"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid payload")
		return
	}
	if !applyRoleType(w, body.Role.Value, &body.Type) {
		return
	}

	err := h.svc.UpdateAccount(r.Context(), userID, id, domain.AccountUpdate{
		Name:           body.Name,
		Type:           body.Type,
		Currency:       body.Currency,
		OpeningBalance: body.OpeningBalance,
		RoleSet:        body.Role.Set,
		Role:           body.Role.Value,
	})
	if err != nil {
		switch {
		case errors.Is(err, apperrors.ErrNotFound):
			writeError(w, http.StatusNotFound, "account not found")
		case errors.Is(err, apperrors.ErrInvalidInput):
			writeError(w, http.StatusBadRequest, err.Error())
		default:
			writeError(w, http.StatusInternalServerError, "failed to update account")
		}
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handler) DeleteAccount(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.GetUserID(r.Context())
	if !ok || userID == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	id := chi.URLParam(r, "id")
	if id == "" {
		writeError(w, http.StatusBadRequest, "id is required")
		return
	}

	err := h.svc.DeleteAccount(r.Context(), userID, id)
	if err != nil {
		if errors.Is(err, apperrors.ErrNotFound) {
			writeError(w, http.StatusNotFound, "account not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to delete account")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// --- Transactions (Manual) ---

func (h *Handler) CreateTransaction(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.GetUserID(r.Context())
	if !ok || userID == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var body struct {
		AccountID      string  `json:"account_id"`
		Amount         int64   `json:"amount"`
		Date           string  `json:"date"`
		Description    string  `json:"description"`
		Notes          *string `json:"notes"`
		CategoryID     *string `json:"category_id"`
		SubscriptionID *string `json:"subscription_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid payload")
		return
	}

	date, err := time.Parse("2006-01-02", body.Date)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid date format")
		return
	}

	err = h.svc.CreateTransaction(r.Context(), userID, body.AccountID, body.Amount, date, body.Description, body.Notes, body.CategoryID, body.SubscriptionID)
	if err != nil {
		if errors.Is(err, apperrors.ErrInvalidInput) {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to create transaction")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"status": "ok"})
}

func (h *Handler) DeleteTransaction(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.GetUserID(r.Context())
	if !ok || userID == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	id := chi.URLParam(r, "id")
	if id == "" {
		writeError(w, http.StatusBadRequest, "id is required")
		return
	}

	err := h.svc.DeleteTransaction(r.Context(), userID, id)
	if err != nil {
		if errors.Is(err, apperrors.ErrNotFound) {
			writeError(w, http.StatusNotFound, "transaction not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to delete transaction")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handler) BulkDeleteTransactions(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.GetUserID(r.Context())
	if !ok || userID == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var body struct {
		TransactionIDs []string `json:"transaction_ids"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid payload")
		return
	}
	err := h.svc.BulkDeleteTransactions(r.Context(), userID, body.TransactionIDs)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to delete transactions")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handler) BulkUpdateTransactionsCategory(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.GetUserID(r.Context())
	if !ok || userID == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var body struct {
		TransactionIDs []string `json:"transaction_ids"`
		CategoryID     string   `json:"category_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid payload")
		return
	}
	err := h.svc.BulkUpdateTransactionsCategory(r.Context(), userID, body.TransactionIDs, body.CategoryID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update transactions")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// parseBudgetMonth reads an update's budget_month: absent means no change,
// null means the transaction's own month, and "2026-10" or "2026-10-01" names
// a month. Any day is read as its month.
func parseBudgetMonth(raw json.RawMessage) (domain.BudgetMonthChange, error) {
	if len(raw) == 0 {
		return domain.BudgetMonthChange{}, nil
	}
	if string(raw) == "null" {
		return domain.BudgetMonthChange{Set: true}, nil
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return domain.BudgetMonthChange{}, errors.New("budget_month must be a month like 2026-10, or null")
	}
	for _, layout := range []string{"2006-01", "2006-01-02"} {
		if m, err := time.Parse(layout, s); err == nil {
			return domain.BudgetMonthChange{Set: true, Month: &m}, nil
		}
	}
	return domain.BudgetMonthChange{}, errors.New("budget_month must be a month like 2026-10, or null")
}

func (h *Handler) UpdateTransaction(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.GetUserID(r.Context())
	if !ok || userID == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	id := chi.URLParam(r, "id")
	if id == "" {
		writeError(w, http.StatusBadRequest, "id is required")
		return
	}

	var body struct {
		AccountID             string                   `json:"account_id"`
		Amount                int64                    `json:"amount"`
		Date                  string                   `json:"date"`
		Description           string                   `json:"description"`
		Notes                 *string                  `json:"notes"`
		CategoryID            *string                  `json:"category_id"`
		SubscriptionID        *string                  `json:"subscription_id"`
		PaysFor               []domain.TransactionLink `json:"pays_for"`
		PaidBy                []domain.TransactionLink `json:"paid_by"`
		AwaitingReimbursement *bool                    `json:"awaiting_reimbursement"`
		// An absent month leaves it alone, null clears it.
		BudgetMonth json.RawMessage `json:"budget_month"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid payload")
		return
	}

	date, err := time.Parse("2006-01-02", body.Date)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid date format")
		return
	}

	budgetMonth, err := parseBudgetMonth(body.BudgetMonth)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	err = h.svc.UpdateTransaction(r.Context(), userID, id, body.AccountID, body.Amount, date, body.Description, body.Notes, body.CategoryID, body.SubscriptionID, body.PaysFor, body.PaidBy, body.AwaitingReimbursement, budgetMonth)
	if err != nil {
		if errors.Is(err, apperrors.ErrNotFound) {
			writeError(w, http.StatusNotFound, "transaction not found")
			return
		}
		if errors.Is(err, apperrors.ErrInvalidInput) {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		if strings.Contains(err.Error(), "exceeds available") {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to update transaction")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// --- Reports ---

func (h *Handler) GetNetWorthTrend(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.GetUserID(r.Context())
	if !ok || userID == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	startDateStr := r.URL.Query().Get("start_date")
	endDateStr := r.URL.Query().Get("end_date")

	endDate := time.Now()
	startDate := endDate.AddDate(0, -6, 0)

	if startDateStr != "" {
		if parsed, err := time.Parse("2006-01-02", startDateStr); err == nil {
			startDate = parsed
		}
	}
	if endDateStr != "" {
		if parsed, err := time.Parse("2006-01-02", endDateStr); err == nil {
			endDate = parsed
		}
	}

	points, err := h.svc.GetNetWorthTrend(r.Context(), userID, startDate, endDate)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to fetch net worth trend")
		return
	}
	writeJSON(w, http.StatusOK, points)
}

func (h *Handler) GetSpendingByCategory(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.GetUserID(r.Context())
	if !ok || userID == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	startDateStr := r.URL.Query().Get("start_date")
	endDateStr := r.URL.Query().Get("end_date")

	now := time.Now()
	startDate := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	endDate := now

	if startDateStr != "" {
		if parsed, err := time.Parse("2006-01-02", startDateStr); err == nil {
			startDate = parsed
		}
	}
	if endDateStr != "" {
		if parsed, err := time.Parse("2006-01-02", endDateStr); err == nil {
			endDate = parsed
		}
	}

	spending, err := h.svc.GetSpendingByCategory(r.Context(), userID, startDate, endDate)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to fetch spending")
		return
	}
	writeJSON(w, http.StatusOK, spending)
}

func (h *Handler) GetReportsSummary(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.GetUserID(r.Context())
	if !ok || userID == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	startDateStr := r.URL.Query().Get("start_date")
	endDateStr := r.URL.Query().Get("end_date")

	now := time.Now()
	startDate := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	endDate := now

	if startDateStr != "" {
		if parsed, err := time.Parse("2006-01-02", startDateStr); err == nil {
			startDate = parsed
		}
	}
	if endDateStr != "" {
		if parsed, err := time.Parse("2006-01-02", endDateStr); err == nil {
			endDate = parsed
		}
	}

	summary, err := h.svc.GetReportsSummary(r.Context(), userID, startDate, endDate)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to fetch reports summary")
		return
	}
	writeJSON(w, http.StatusOK, summary)
}

// GetReportsPlanning returns the trailing-month baseline the financial
// planning page projects from. It is deliberately independent of the global
// date range: planning always reads a trailing window and projects forward.
func (h *Handler) GetReportsPlanning(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.GetUserID(r.Context())
	if !ok || userID == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	months := 6
	if v := r.URL.Query().Get("months"); v != "" {
		if parsed, err := strconv.Atoi(v); err == nil {
			months = parsed
		}
	}
	if months < 1 {
		months = 1
	}
	if months > 24 {
		months = 24
	}

	baseline, err := h.svc.GetPlanningBaseline(r.Context(), userID, months)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to fetch planning baseline")
		return
	}
	writeJSON(w, http.StatusOK, baseline)
}

func (h *Handler) GetTransaction(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.GetUserID(r.Context())
	if !ok || userID == "" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	id := chi.URLParam(r, "id")
	if id == "" {
		http.Error(w, "missing transaction id", http.StatusBadRequest)
		return
	}
	txn, err := h.svc.GetTransaction(r.Context(), userID, id)
	if err != nil {
		h.logger.Error("failed to get transaction", "error", err, "user_id", userID)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(txn)
}

func (h *Handler) TestEmailNotification(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.GetUserID(r.Context())
	if !ok || userID == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	err := h.svc.SendTestEmail(r.Context(), userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to send test email: "+err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"message": "Test email sent successfully"})
}
