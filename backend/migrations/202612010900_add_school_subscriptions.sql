-- Idempotent migration: Add annual subscription columns, check constraint, and index to schools
ALTER TABLE schools
  ADD COLUMN IF NOT EXISTS subscription_status VARCHAR(20) NOT NULL DEFAULT 'active',
  ADD COLUMN IF NOT EXISTS subscription_expires_at TIMESTAMPTZ NOT NULL DEFAULT '2027-06-30 23:59:59+07',
  ADD COLUMN IF NOT EXISTS subscription_plan VARCHAR(100) NOT NULL DEFAULT 'Paket Tahunan';

DO $$
BEGIN
  IF NOT EXISTS (
    SELECT 1
    FROM pg_constraint
    WHERE conname = 'chk_schools_subscription_status'
  ) THEN
    ALTER TABLE schools
      ADD CONSTRAINT chk_schools_subscription_status
      CHECK (subscription_status IN ('trial', 'active', 'grace', 'expired'));
  END IF;
END $$;

CREATE INDEX IF NOT EXISTS idx_schools_subscription_status_expires_at
  ON schools (subscription_status, subscription_expires_at);
