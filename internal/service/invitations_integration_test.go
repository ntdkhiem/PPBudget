package service

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"ntdkhiem/ppbudget-go/internal/auth"
	"ntdkhiem/ppbudget-go/internal/config"
	apperrors "ntdkhiem/ppbudget-go/internal/errors"
	"ntdkhiem/ppbudget-go/internal/repository"
)

func TestInvitationsIntegration(t *testing.T) {
	ctx := context.Background()
	pool := sfSetupTestDB(t)
	admin := sfCreateTestUser(t, pool)
	if _, err := pool.Exec(ctx, "UPDATE users SET is_admin = true WHERE id = $1", admin); err != nil {
		t.Fatal(err)
	}
	svc := New(repository.New(pool), slog.Default(), &config.Config{FrontendURL: "https://app.example.com"})
	email := sfUniqueID("invited") + "@example.com"
	var token string
	capture := func(_ context.Context, to, subject, body string) error {
		_, rest, found := strings.Cut(body, "https://app.example.com/register#token=")
		if !found || to != email {
			t.Fatal("wrong invitation destination")
		}
		token, _, _ = strings.Cut(rest, `"`)
		return nil
	}
	find := func(status string) string {
		t.Helper()
		rows, err := svc.ListInvitations(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for _, row := range rows {
			if row.Email == email && row.Status == status {
				if status == "Pending" && time.Until(row.ExpiresAt) < 167*time.Hour {
					t.Fatal("short invitation lifetime")
				}
				return row.ID
			}
		}
		t.Fatalf("missing %s invitation", status)
		return ""
	}
	reject := func(old string) {
		t.Helper()
		if _, err := svc.InvitationEmail(ctx, old); !errors.Is(err, apperrors.ErrNotFound) {
			t.Fatalf("inactive link validation: %v", err)
		}
	}
	if err := svc.issueInvitation(ctx, admin, email, "", fakeSender(nil, errors.New("offline"))); !errors.Is(err, ErrInvitationDelivery) {
		t.Fatalf("delivery failure: %v", err)
	}
	if err := svc.issueInvitation(ctx, admin, "", find("Expired"), capture); err != nil {
		t.Fatal(err)
	}
	if err := svc.RevokeInvitation(ctx, find("Pending")); err != nil {
		t.Fatal(err)
	}
	reject(token)
	if err := svc.issueInvitation(ctx, admin, strings.ToUpper(email), "", capture); err != nil {
		t.Fatal(err)
	}
	if err := svc.issueInvitation(ctx, admin, email, "", capture); !errors.Is(err, apperrors.ErrConflict) {
		t.Fatalf("duplicate invitation: %v", err)
	}
	old := token
	if err := svc.issueInvitation(ctx, admin, "", find("Pending"), capture); err != nil {
		t.Fatal(err)
	}
	reject(old)
	if _, err := svc.Register(ctx, "other@example.com", "password", token); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("email substitution: %v", err)
	}
	results := make(chan error, 2)
	for range 2 {
		go func() {
			_, err := svc.Register(ctx, email, "password", token)
			results <- err
		}()
	}
	first, second := <-results, <-results
	if first != nil {
		first, second = second, first
	}
	if first != nil || !errors.Is(second, apperrors.ErrNotFound) {
		t.Fatalf("expected exactly one acceptance: %v, %v", first, second)
	}
	t.Cleanup(func() { pool.Exec(ctx, "DELETE FROM users WHERE email = $1", email) })
	reject(token)
	find("Accepted")
	user, err := svc.GetUserByEmail(ctx, email)
	if err != nil || user.IsAdmin || !auth.CheckPasswordHash("password", user.PasswordHash) {
		t.Fatalf("invalid registered account: %v", err)
	}
	if err := svc.issueInvitation(ctx, admin, email, "", capture); !errors.Is(err, apperrors.ErrConflict) {
		t.Fatalf("existing account: %v", err)
	}
}
