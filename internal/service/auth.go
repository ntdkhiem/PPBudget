package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"html"
	"net/mail"
	"net/url"
	"strings"
	"time"

	"ntdkhiem/ppbudget-go/internal/auth"
	"ntdkhiem/ppbudget-go/internal/domain"
	apperrors "ntdkhiem/ppbudget-go/internal/errors"
	"ntdkhiem/ppbudget-go/internal/repository"
)

// GetUserByEmail retrieves a user by email address.
func (s *Service) GetUserByEmail(ctx context.Context, email string) (*domain.User, error) {
	email = strings.TrimSpace(strings.ToLower(email))
	if email == "" {
		return nil, fmt.Errorf("%w: email cannot be empty", apperrors.ErrInvalidInput)
	}
	return s.repo.GetUserByEmail(ctx, email)
}

// GetUserByID retrieves a user by UUID.
func (s *Service) GetUserByID(ctx context.Context, id string) (*domain.User, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, fmt.Errorf("%w: user id cannot be empty", apperrors.ErrInvalidInput)
	}
	return s.repo.GetUserByID(ctx, id)
}

func (s *Service) InvitationEmail(ctx context.Context, token string) (string, error) {
	digest := sha256.Sum256([]byte(token))
	return s.repo.InvitationEmail(ctx, digest[:])
}

func (s *Service) Register(ctx context.Context, email, password, token string) (*domain.User, error) {
	// Reject invalid links before spending CPU on bcrypt. The final write
	// checks the link again, since its state can change during hashing.
	recipient, err := s.InvitationEmail(ctx, token)
	if err != nil {
		return nil, err
	}
	if recipient != strings.ToLower(strings.TrimSpace(email)) {
		return nil, apperrors.ErrNotFound
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return nil, err
	}
	digest := sha256.Sum256([]byte(token))
	return s.repo.AcceptInvitation(ctx, recipient, hash, digest[:])
}

func (s *Service) ListInvitations(ctx context.Context) ([]repository.Invitation, error) {
	return s.repo.ListInvitations(ctx)
}

func (s *Service) RevokeInvitation(ctx context.Context, id string) error {
	return s.repo.RevokeInvitation(ctx, id)
}

var ErrInvitationDelivery = errors.New("invitation delivery failed")

func (s *Service) SendInvitation(ctx context.Context, adminID, email, resendID string) error {
	if !s.mailConfigured() {
		return ErrInvitationDelivery
	}
	return s.issueInvitation(ctx, adminID, email, resendID, s.sendEmail)
}

func (s *Service) issueInvitation(ctx context.Context, adminID, email, resendID string, send emailSender) error {
	if resendID == "" {
		email = strings.ToLower(strings.TrimSpace(email))
		addr, err := mail.ParseAddress(email)
		if err != nil || addr.Address != email || len(email) > 255 {
			return apperrors.ErrInvalidInput
		}
	}
	base, err := url.Parse(s.cfg.FrontendURL)
	if err != nil || base.Hostname() == "" || base.User != nil {
		return ErrInvitationDelivery
	}
	local := base.Hostname() == "localhost" || base.Hostname() == "127.0.0.1" || base.Hostname() == "::1"
	if base.Scheme != "https" && !(local && base.Scheme == "http") {
		return ErrInvitationDelivery
	}
	var secret [32]byte
	rand.Read(secret[:])
	token := base64.RawURLEncoding.EncodeToString(secret[:])
	digest := sha256.Sum256([]byte(token))
	recipient, err := s.repo.IssueInvitation(ctx, adminID, email, resendID, digest[:])
	if err != nil {
		return err
	}
	// Fragments stay out of HTTP access logs. The client submits the token in JSON.
	link := base.ResolveReference(&url.URL{Path: "/register", Fragment: "token=" + token})
	body := fmt.Sprintf(`<p>You've been invited to PPBudget.</p><p><a href="%s">Create your account</a></p><p>This personal link expires in seven days and works once.</p>`, html.EscapeString(link.String()))
	if err := send(ctx, recipient, "Your PPBudget invitation", body); err != nil {
		// A failed delivery is retryable from Settings, even after a disconnect.
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if err := s.repo.ExpireUndeliveredInvitation(cleanup, digest[:]); err != nil {
			s.logger.Error("failed to expire undelivered invitation")
		}
		return ErrInvitationDelivery
	}
	return nil
}
