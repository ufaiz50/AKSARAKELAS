-- Rollback migration: Remove annual subscription columns, check constraint, and index from schools
DROP INDEX IF EXISTS idx_schools_subscription_status_expires_at;

ALTER TABLE schools
  DROP CONSTRAINT IF EXISTS chk_schools_subscription_status;

ALTER TABLE schools
  DROP COLUMN IF EXISTS subscription_plan,
  DROP COLUMN IF EXISTS subscription_expires_at,
  DROP COLUMN IF EXISTS subscription_status;
