BEGIN;
ALTER TABLE users ADD COLUMN is_admin boolean NOT NULL DEFAULT false;

CREATE TABLE invitations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    email varchar(255) NOT NULL,
    token_hash bytea UNIQUE NOT NULL,
    created_by uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL DEFAULT now() + interval '168 hours',
    used_at timestamptz,
    revoked_at timestamptz
);

-- Expired links can be renewed in place. Revoked and accepted rows are history.
CREATE UNIQUE INDEX invitations_open_email ON invitations (email)
    WHERE used_at IS NULL AND revoked_at IS NULL;
COMMIT;
