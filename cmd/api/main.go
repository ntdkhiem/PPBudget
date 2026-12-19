package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"ntdkhiem/ppbudget-go/internal/config"
	"ntdkhiem/ppbudget-go/internal/db"
	"ntdkhiem/ppbudget-go/internal/handler"
	"ntdkhiem/ppbudget-go/internal/middleware"
	"ntdkhiem/ppbudget-go/internal/repository"
	"ntdkhiem/ppbudget-go/internal/service"

	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/joho/godotenv"
	"github.com/robfig/cron/v3"
)

func main() {
	_ = godotenv.Load() // Load .env if it exists

	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	cfg := config.Load()
	if err := cfg.Validate(); err != nil {
		logger.Error("refusing to start: invalid configuration", "error", err)
		os.Exit(1)
	}
	if warning := cfg.InsecureDefaultsWarning(); warning != "" {
		logger.Warn("insecure configuration", "warning", warning)
	}

	// 1. Init DB Pool
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pool, err := db.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Error("failed to connect to database", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	// 1.5 Bring the schema up to date before anything reads it.
	// MIGRATE_ON_START=false leaves it to `make migrate-up`.
	if on, err := db.MigrateOnStart(); err != nil {
		logger.Error("refusing to start: invalid configuration", "error", err)
		os.Exit(1)
	} else if on {
		res, err := db.Migrate(cfg.DatabaseURL)
		switch {
		case err != nil:
			logger.Error("refusing to start: database migration failed",
				"error", err, "from_version", res.From, "stopped_at_version", res.To)
			os.Exit(1)
		case res.Ahead():
			logger.Warn("database schema is newer than this build; running without migrating",
				"schema_version", res.From, "build_latest_version", res.Latest)
		case res.From == res.To:
			logger.Info("database schema is current", "version", res.To)
		default:
			logger.Info("applied database migrations", "from_version", res.From, "to_version", res.To)
		}
	}

	// 2. Init layers
	repo := repository.New(pool)
	svc := service.New(repo, logger, cfg)
	h := handler.New(svc, logger, cfg)

	// 2.5 Init Cron Scheduler
	c := cron.New()

	// Deadline reminders, once a day: an email a week ahead of each dated
	// action. Recorded per action and due date, so the HTTP trigger below can
	// run the same job without anyone hearing twice.
	if _, err := c.AddFunc("CRON_TZ=UTC 0 15 * * *", func() {
		sent, err := svc.SendDeadlineReminders(context.Background())
		if err != nil {
			logger.Error("deadline reminders job failed", "error", err, "sent", sent)
			return
		}
		logger.Info("deadline reminders job finished", "sent", sent)
	}); err != nil {
		logger.Error("failed to schedule deadline reminders", "error", err)
	}

	_, err = c.AddFunc("@every 12h", func() {
		logger.Info("running auto-sync background job")
		bgCtx := context.Background()
		if err := svc.RunAutoSync(bgCtx); err != nil {
			logger.Error("auto-sync job failed", "error", err)
		}
		// update next run time
		svc.SetNextAutoSync(time.Now().Add(12 * time.Hour))
	})
	if err != nil {
		logger.Error("failed to schedule auto-sync job", "error", err)
	} else {
		svc.SetNextAutoSync(time.Now().Add(12 * time.Hour))
		c.Start()
		defer c.Stop()
	}

	// 3. Setup Router
	r := chi.NewRouter()

	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   []string{"http://localhost:3000", cfg.FrontendURL, "https://ppbudget.vercel.app"}, // allow Next.js dev server and prod URL
		AllowedMethods:   []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", "X-API-Key"},
		ExposedHeaders:   []string{"Link"},
		AllowCredentials: false,
		MaxAge:           300,
	}))

	// Global Middleware.
	//
	// StructuredLogger recovers panics itself (logging them through slog with a
	// stack trace) and sits outside chi's Recoverer, so the chi one would never
	// see a handler panic anyway. Only one recovery is registered.
	r.Use(chimw.RequestID)
	r.Use(middleware.StructuredLogger(logger))

	// Routes
	r.Route("/api/v1", func(r chi.Router) {
		// Public routes
		r.Post("/auth/login", h.Login)
		r.Post("/auth/register", h.Register)
		r.Post("/auth/invitations/validate", h.ValidateInvitation)

		// Cron webhook (Protected by X-API-Key natively in handler)
		r.Post("/import/simplefin/cron", h.SimpleFinCronTrigger)
		r.Post("/wealth/reminders/cron", h.DeadlineRemindersCronTrigger)

		// Importer endpoints
		r.Group(func(r chi.Router) {
			// This could be JWT protected, but the prompt didn't specify. We'll protect it with JWT for now.
			r.Use(middleware.RequireJWT(cfg.JWTSecret))
			r.Post("/import/simplefin/claim", h.SimpleFinClaim)
			r.Post("/import/simplefin/fetch-accounts", h.SimpleFinFetchAccounts)
			r.Post("/import/simplefin/execute", h.SimpleFinExecute)
			r.Get("/import/simplefin/status", h.SimpleFinStatus)
			r.Get("/import/simplefin/config", h.SimpleFinConfig)
			r.Post("/import/simplefin/auto-sync/toggle", h.SimpleFinAutoSyncToggle)
		})

		// Secure user routes (Dashboard)
		r.Group(func(r chi.Router) {
			r.Use(middleware.RequireJWT(cfg.JWTSecret))

			// Settings
			r.Get("/settings/role", h.AccountRole)
			r.Group(func(r chi.Router) {
				r.Use(h.RequireAdmin)
				r.Get("/assistant/settings", h.AssistantSettings)
				r.Put("/assistant/settings", h.AssistantSettings)
				r.Get("/assistant/usage", h.AssistantSettings)
				r.Get("/assistant/report", h.AssistantReport)
				r.Post("/assistant/report", h.AssistantReport)
				r.Get("/assistant/ollama/models", h.OllamaModels)
				r.Post("/assistant/test", h.TestAssistant)
				r.Get("/assistant/conversations", h.Conversations)
				r.Get("/assistant/conversations/{id}", h.Conversation)
				r.Delete("/assistant/conversations/{id}", h.Conversation)
				r.Post("/assistant/chat", h.Chat)
				r.Get("/admin/invitations", h.ListInvitations)
				r.Post("/admin/invitations", h.SendInvitation)
				r.Post("/admin/invitations/{id}/resend", h.SendInvitation)
				r.Delete("/admin/invitations/{id}", h.RevokeInvitation)
			})
			r.Get("/settings/values/{key}", h.GetUserSettingValue)
			r.Put("/settings/values/{key}", h.SetUserSettingValue)

			r.Post("/settings/password", h.ChangePassword)
			r.Get("/settings/export/transactions", h.ExportTransactionsCSV)
			r.Get("/settings/export/all", h.ExportAllDataJSON)
			r.Delete("/settings/account", h.DeleteUserAccount)
			r.Post("/settings/test-email", h.TestEmailNotification)

			// Accounts
			r.Get("/accounts", h.ListAccounts)
			r.Post("/accounts", h.CreateAccount)
			r.Get("/accounts/{id}", h.GetAccount)
			r.Put("/accounts/{id}", h.UpdateAccount)
			r.Delete("/accounts/{id}", h.DeleteAccount)
			r.Get("/accounts/{id}/balances", h.ListBalanceSnapshots)
			r.Post("/accounts/{id}/balances", h.RecordManualBalance)
			r.Delete("/accounts/{id}/balances/{snapshotId}", h.DeleteBalanceSnapshot)
			r.Put("/accounts/{id}/balance-only", h.SetAccountBalanceOnly)

			// Transactions
			r.Get("/transactions", h.ListTransactions)
			r.Post("/transactions", h.CreateTransaction)
			r.Get("/transactions/{id}", h.GetTransaction)
			r.Put("/transactions/{id}", h.UpdateTransaction)
			r.Delete("/transactions/{id}", h.DeleteTransaction)
			r.Patch("/transactions/{id}/review", h.ReviewTransaction)
			r.Post("/transactions/bulk/category", h.BulkUpdateTransactionsCategory)
			r.Post("/transactions/bulk/delete", h.BulkDeleteTransactions)

			// Transfers

			// Categories
			r.Get("/categories", h.ListCategories)
			r.Post("/categories", h.CreateCategory)
			r.Put("/categories/{id}", h.UpdateCategory)
			r.Delete("/categories/{id}", h.DeleteCategory)
			r.Post("/categories/{id}/merge", h.MergeCategories)

			// Rules
			r.Get("/rules", h.ListRules)
			r.Post("/rules", h.CreateRule)
			r.Get("/rules/{id}", h.GetRule)
			r.Put("/rules/{id}", h.UpdateRule)
			r.Delete("/rules/{id}", h.DeleteRule)
			r.Post("/rules/{id}/apply", h.ApplyRule)
			r.Post("/rules/preview", h.PreviewRule)

			// Budgets
			r.Get("/budgets/summary", h.GetBudgetsSummary)
			r.Get("/budgets/unbudgeted", h.GetUnbudgetedSpending)
			r.Post("/budgets", h.CreateBudget)
			r.Put("/budgets/{id}", h.UpdateBudget)
			r.Delete("/budgets/{id}", h.DeleteBudget)

			// Reports
			r.Get("/reports/summary", h.GetReportsSummary)
			r.Get("/reports/net-worth", h.GetNetWorthTrend)
			r.Get("/reports/spending", h.GetSpendingByCategory)
			r.Get("/reports/planning", h.GetReportsPlanning)
			// Subscriptions
			r.Get("/subscriptions", h.ListSubscriptions)
			r.Post("/subscriptions", h.CreateSubscription)
			r.Put("/subscriptions/{id}", h.UpdateSubscription)
			r.Delete("/subscriptions/{id}", h.DeleteSubscription)

			// Wealth Strategy
			//
			// Supersedes /settings/values/{financial_plan,retirement_plan} as
			// the store for planning data: typed columns and validated writes
			// rather than an unvalidated free-form string.
			r.Get("/wealth/profile", h.GetWealthProfile)
			r.Put("/wealth/profile", h.UpdateWealthProfile)
			r.Get("/wealth/profile/derived", h.GetDerivedProfile)
			r.Get("/wealth/fields", h.GetWealthFields)
			r.Get("/wealth/quests", h.ListQuests)
			r.Put("/wealth/quests/{id}", h.UpdateQuestStatus)
			r.Get("/wealth/quests/{id}/events", h.ListQuestEvents)
			r.Get("/wealth/progress", h.GetWealthProgress)
			r.Get("/wealth/paystub", h.GetPaystub)
			r.Put("/wealth/paystub", h.UpsertPaystub)
			r.Get("/wealth/account-terms", h.ListAccountTerms)
			r.Put("/wealth/account-terms/{id}", h.UpsertAccountTerms)
			r.Get("/wealth/goals", h.ListGoals)
			r.Post("/wealth/goals", h.UpsertGoal)
			r.Put("/wealth/goals/{id}", h.UpsertGoal)
			r.Delete("/wealth/goals/{id}", h.DeleteGoal)
			r.Get("/wealth/planned-expenses", h.ListPlannedExpenses)
			r.Post("/wealth/planned-expenses", h.UpsertPlannedExpense)
			r.Put("/wealth/planned-expenses/{id}", h.UpsertPlannedExpense)
			r.Delete("/wealth/planned-expenses/{id}", h.DeletePlannedExpense)
			r.Get("/wealth/equity-grants", h.ListEquityGrants)
			r.Post("/wealth/equity-grants", h.UpsertEquityGrant)
			r.Put("/wealth/equity-grants/{id}", h.UpsertEquityGrant)
			r.Delete("/wealth/equity-grants/{id}", h.DeleteEquityGrant)
			r.Get("/wealth/retirement-accounts", h.ListRetirementAccountTerms)
			r.Put("/wealth/retirement-accounts/{id}", h.UpsertRetirementAccountTerms)
			r.Delete("/wealth/retirement-accounts/{id}", h.DeleteRetirementAccountTerms)

			// Search
			r.Get("/search", h.GlobalSearch)
		})
	})

	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("ok"))
	})

	// 4. Start Server with Graceful Shutdown
	srv := &http.Server{
		Addr:    ":" + cfg.Port,
		Handler: r,
	}

	go func() {
		logger.Info("server starting", "port", cfg.Port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Error("server failed to start", "error", err)
			os.Exit(1)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	logger.Info("server shutting down...")
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer shutdownCancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("server forced to shutdown", "error", err)
	}

	logger.Info("server exiting")
}
