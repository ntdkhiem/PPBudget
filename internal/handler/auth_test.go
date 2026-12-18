package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"ntdkhiem/ppbudget-go/internal/config"
	"ntdkhiem/ppbudget-go/internal/middleware"
	"ntdkhiem/ppbudget-go/internal/repository"
	"ntdkhiem/ppbudget-go/internal/service"
)

func TestInvitationAdminRoleIntegration(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	id := uuid.NewString()
	_, err = pool.Exec(ctx, "INSERT INTO users (id, email, password_hash) VALUES ($1, $2, 'test')", id, id+"@example.test")
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(ctx, "DELETE FROM users WHERE id = $1", id)
	cfg := &config.Config{}
	h := New(service.New(repository.New(pool), slog.Default(), cfg), slog.Default(), cfg)
	list := h.RequireAdmin(http.HandlerFunc(h.ListInvitations))
	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/invitations", nil)
	req = req.WithContext(context.WithValue(ctx, middleware.UserIDKey, id))
	for _, admin := range []bool{false, true, false} {
		if _, err := pool.Exec(ctx, "UPDATE users SET is_admin = $1 WHERE id = $2", admin, id); err != nil {
			t.Fatal(err)
		}
		rec := httptest.NewRecorder()
		list.ServeHTTP(rec, req)
		want := http.StatusForbidden
		if admin {
			want = http.StatusOK
		}
		if rec.Code != want {
			t.Fatalf("admin=%v: got %d, want %d", admin, rec.Code, want)
		}
	}
}

func TestAuthHandler_Validation(t *testing.T) {
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	cfg := &config.Config{
		JWTSecret: "test-jwt-secret",
	}
	h := New(nil, logger, cfg)

	t.Run("public signup is closed", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register",
			bytes.NewBufferString(`{"email":"person@example.com","password":"password","is_admin":true}`))
		rec := httptest.NewRecorder()
		h.Register(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("registration without an invitation returned %d", rec.Code)
		}
	})

	t.Run("Login with invalid JSON", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewBufferString("invalid json"))
		rec := httptest.NewRecorder()

		h.Login(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected status 400, got %d", rec.Code)
		}
	})

	t.Run("Login with empty fields", func(t *testing.T) {
		payload, _ := json.Marshal(AuthRequest{Email: "", Password: ""})
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewBuffer(payload))
		rec := httptest.NewRecorder()

		h.Login(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected status 400, got %d", rec.Code)
		}
	})

	t.Run("Register with invalid JSON", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", bytes.NewBufferString("invalid json"))
		rec := httptest.NewRecorder()

		h.Register(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected status 400, got %d", rec.Code)
		}
	})

	t.Run("Register with empty fields", func(t *testing.T) {
		payload, _ := json.Marshal(AuthRequest{Email: "", Password: ""})
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", bytes.NewBuffer(payload))
		rec := httptest.NewRecorder()

		h.Register(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected status 400, got %d", rec.Code)
		}
	})
}
