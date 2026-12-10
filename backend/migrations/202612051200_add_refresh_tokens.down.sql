-- Rollback migration: Drop refresh_tokens table and indexes.

DROP INDEX IF EXISTS idx_refresh_tokens_prune;
DROP INDEX IF EXISTS idx_refresh_tokens_family_id;
DROP INDEX IF EXISTS idx_refresh_tokens_user_active;
DROP INDEX IF EXISTS uq_refresh_tokens_token_hash;
DROP TABLE IF EXISTS refresh_tokens;
