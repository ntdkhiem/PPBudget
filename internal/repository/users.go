package repository

import (
	"context"
	"errors"
	"fmt"

	"ntdkhiem/ppbudget-go/internal/domain"
	apperrors "ntdkhiem/ppbudget-go/internal/errors"

	"github.com/jackc/pgx/v5"
)

// GetUserByEmail retrieves a user by their email address.
func (r *Repository) GetUserByEmail(ctx context.Context, email string) (*domain.User, error) {
	query := `SELECT id, email, password_hash, is_admin, created_at, updated_at FROM users WHERE email = $1`
	var user domain.User
	err := r.pool.QueryRow(ctx, query, email).Scan(
		&user.ID,
		&user.Email,
		&user.PasswordHash,
		&user.IsAdmin,
		&user.CreatedAt,
		&user.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperrors.ErrNotFound
		}
		return nil, fmt.Errorf("failed to get user by email: %w", err)
	}
	return &user, nil
}

// GetUserByID retrieves a user by their UUID.
func (r *Repository) GetUserByID(ctx context.Context, id string) (*domain.User, error) {
	query := `SELECT id, email, password_hash, is_admin, created_at, updated_at FROM users WHERE id = $1`
	var user domain.User
	err := r.pool.QueryRow(ctx, query, id).Scan(
		&user.ID,
		&user.Email,
		&user.PasswordHash,
		&user.IsAdmin,
		&user.CreatedAt,
		&user.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperrors.ErrNotFound
		}
		return nil, fmt.Errorf("failed to get user by id: %w", err)
	}
	return &user, nil
}

// A concurrent registration, revocation or resend must still pass the predicate
// after PostgreSQL acquires the row lock. A failed insert rolls back consumption.
func (r *Repository) AcceptInvitation(ctx context.Context, email, passwordHash string, digest []byte) (*domain.User, error) {
	query := `
		WITH accepted AS (
			UPDATE invitations SET used_at = clock_timestamp()
			WHERE token_hash = $1 AND email = $2 AND used_at IS NULL
			  AND revoked_at IS NULL AND expires_at > clock_timestamp()
			RETURNING email
		)
		INSERT INTO users (email, password_hash)
		SELECT email, $3 FROM accepted
		RETURNING id, email
	`
	var user domain.User
	err := r.pool.QueryRow(ctx, query, digest, email, passwordHash).Scan(&user.ID, &user.Email)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperrors.ErrNotFound
	}
	if err != nil {
		return nil, constraintError(err, "user")
	}
	return &user, nil
}

// UpdateUserPassword updates the user's password hash.
func (r *Repository) UpdateUserPassword(ctx context.Context, id, passwordHash string) error {
	query := `UPDATE users SET password_hash = $2, updated_at = NOW() WHERE id = $1`
	_, err := r.pool.Exec(ctx, query, id, passwordHash)
	return err
}

// DeleteUser deletes a user and cascades all related data.
func (r *Repository) DeleteUser(ctx context.Context, id string) error {
	query := `DELETE FROM users WHERE id = $1`
	_, err := r.pool.Exec(ctx, query, id)
	return err
}
