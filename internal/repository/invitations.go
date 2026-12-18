package repository

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	apperrors "ntdkhiem/ppbudget-go/internal/errors"
)

type Invitation struct {
	ID        string    `json:"id"`
	Email     string    `json:"email"`
	ExpiresAt time.Time `json:"expires_at"`
	Status    string    `json:"status"`
}

func (r *Repository) ListInvitations(ctx context.Context) ([]Invitation, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, email, expires_at,
			CASE WHEN used_at IS NOT NULL THEN 'Accepted'
			     WHEN revoked_at IS NOT NULL THEN 'Revoked'
			     WHEN expires_at <= now() THEN 'Expired'
			     ELSE 'Pending' END
		FROM invitations ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Invitation])
}

func (r *Repository) InvitationEmail(ctx context.Context, digest []byte) (string, error) {
	var email string
	err := r.pool.QueryRow(ctx, `
		SELECT email FROM invitations WHERE token_hash = $1 AND used_at IS NULL
		AND revoked_at IS NULL AND expires_at > now()`, digest).Scan(&email)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", apperrors.ErrNotFound
	}
	return email, err
}

// A resend takes its address from the original invitation. Rotating the ID
// also prevents a second click on a stale row from replacing the new link.
func (r *Repository) IssueInvitation(ctx context.Context, adminID, email, resendID string, digest []byte) (string, error) {
	var recipient string
	var err error
	if resendID == "" {
		err = r.pool.QueryRow(ctx, `
			INSERT INTO invitations (email, created_by, token_hash)
			SELECT $1::text, $2, $3 WHERE NOT EXISTS (SELECT 1 FROM users WHERE lower(email) = $1::text)
			RETURNING email`, email, adminID, digest).Scan(&recipient)
	} else {
		err = r.pool.QueryRow(ctx, `
			UPDATE invitations SET id = gen_random_uuid(), created_by = $2, token_hash = $3,
				created_at = now(), expires_at = now() + interval '168 hours'
			WHERE id = $1 AND used_at IS NULL AND revoked_at IS NULL
			RETURNING email`, resendID, adminID, digest).Scan(&recipient)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return "", apperrors.ErrConflict
	}
	if err != nil {
		return "", constraintError(err, "invitation")
	}
	return recipient, nil
}

func (r *Repository) RevokeInvitation(ctx context.Context, id string) error {
	result, err := r.pool.Exec(ctx, `
		UPDATE invitations SET revoked_at = now()
		WHERE id = $1 AND used_at IS NULL AND revoked_at IS NULL`, id)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return apperrors.ErrNotFound
	}
	return nil
}

func (r *Repository) ExpireUndeliveredInvitation(ctx context.Context, digest []byte) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE invitations SET expires_at = now()
		WHERE token_hash = $1 AND used_at IS NULL AND revoked_at IS NULL`, digest)
	return err
}
