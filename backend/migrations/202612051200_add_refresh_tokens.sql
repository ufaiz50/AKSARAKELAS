-- Idempotent migration: Add DB-backed opaque refresh_tokens table with token family tracking,
-- sliding/absolute expiration policies, reuse detection, and pruning indexes.

CREATE TABLE IF NOT EXISTS refresh_tokens (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  school_id UUID NULL REFERENCES schools(id) ON DELETE CASCADE,
  family_id UUID NOT NULL,
  parent_id UUID NULL,
  token_hash VARCHAR(64) NOT NULL,
  client_type VARCHAR(16) NOT NULL DEFAULT 'web',
  remember_me BOOLEAN NOT NULL DEFAULT true,
  expires_at TIMESTAMPTZ NOT NULL,
  absolute_expires_at TIMESTAMPTZ NOT NULL,
  used_at TIMESTAMPTZ NULL,
  replaced_by_id UUID NULL,
  revoked_at TIMESTAMPTZ NULL,
  revoke_reason VARCHAR(64) NULL,
  created_ip VARCHAR(64) NULL,
  user_agent VARCHAR(255) NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_refresh_tokens_token_hash
  ON refresh_tokens (token_hash);

CREATE INDEX IF NOT EXISTS idx_refresh_tokens_user_active
  ON refresh_tokens (user_id, revoked_at, expires_at);

CREATE INDEX IF NOT EXISTS idx_refresh_tokens_family_id
  ON refresh_tokens (family_id);

CREATE INDEX IF NOT EXISTS idx_refresh_tokens_prune
  ON refresh_tokens (revoked_at, expires_at);
