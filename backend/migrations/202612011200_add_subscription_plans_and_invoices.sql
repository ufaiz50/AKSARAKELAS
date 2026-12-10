-- Idempotent migration: Add subscription_plans catalog, subscription_invoices history,
-- and grace period + plan FK columns on schools.

-- 1. Subscription plans catalog
CREATE TABLE IF NOT EXISTS subscription_plans (
  id UUID PRIMARY KEY,
  code VARCHAR(80) NOT NULL UNIQUE,
  name VARCHAR(120) NOT NULL,
  duration_years INTEGER NOT NULL DEFAULT 1,
  price_idr BIGINT NOT NULL,
  is_active BOOLEAN NOT NULL DEFAULT true,
  description TEXT NOT NULL DEFAULT '',
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

DO $$
BEGIN
  IF NOT EXISTS (
    SELECT 1 FROM pg_constraint WHERE conname = 'chk_subscription_plans_price_idr'
  ) THEN
    ALTER TABLE subscription_plans
      ADD CONSTRAINT chk_subscription_plans_price_idr CHECK (price_idr > 0);
  END IF;

  IF NOT EXISTS (
    SELECT 1 FROM pg_constraint WHERE conname = 'chk_subscription_plans_duration_years'
  ) THEN
    ALTER TABLE subscription_plans
      ADD CONSTRAINT chk_subscription_plans_duration_years CHECK (duration_years >= 1);
  END IF;
END $$;

CREATE INDEX IF NOT EXISTS idx_subscription_plans_is_active
  ON subscription_plans (is_active);

-- Seed default annual plan idempotently (Rp 400.000 / tahun)
INSERT INTO subscription_plans (
  id, code, name, duration_years, price_idr, is_active, description, created_at, updated_at
)
VALUES (
  gen_random_uuid(),
  'tahunan_standar',
  'Paket Tahunan',
  1,
  400000,
  true,
  'Paket langganan tahunan standar E-Rapor TK per sekolah.',
  NOW(),
  NOW()
)
ON CONFLICT (code) DO NOTHING;

-- 2. Additive columns on schools (plan FK + 30-day grace period)
ALTER TABLE schools
  ADD COLUMN IF NOT EXISTS subscription_plan_id UUID,
  ADD COLUMN IF NOT EXISTS subscription_grace_until TIMESTAMPTZ;

DO $$
BEGIN
  IF NOT EXISTS (
    SELECT 1 FROM pg_constraint WHERE conname = 'fk_schools_subscription_plan'
  ) THEN
    ALTER TABLE schools
      ADD CONSTRAINT fk_schools_subscription_plan
      FOREIGN KEY (subscription_plan_id) REFERENCES subscription_plans(id)
      ON DELETE SET NULL;
  END IF;
END $$;

CREATE INDEX IF NOT EXISTS idx_schools_subscription_plan_id
  ON schools (subscription_plan_id);

CREATE INDEX IF NOT EXISTS idx_schools_subscription_grace_until
  ON schools (subscription_grace_until);

-- Backfill existing schools to default plan and +30 days grace period
UPDATE schools
SET subscription_plan_id = (
  SELECT id FROM subscription_plans WHERE code = 'tahunan_standar' LIMIT 1
)
WHERE subscription_plan_id IS NULL;

UPDATE schools
SET subscription_grace_until = subscription_expires_at + INTERVAL '30 days'
WHERE subscription_grace_until IS NULL
  AND subscription_expires_at IS NOT NULL;

-- 3. Subscription invoices history
CREATE TABLE IF NOT EXISTS subscription_invoices (
  id UUID PRIMARY KEY,
  invoice_number VARCHAR(80) NOT NULL UNIQUE,
  school_id UUID NOT NULL REFERENCES schools(id) ON DELETE RESTRICT,
  plan_id UUID REFERENCES subscription_plans(id) ON DELETE SET NULL,
  plan_name_snapshot VARCHAR(120) NOT NULL,
  price_idr_snapshot BIGINT NOT NULL,
  years_snapshot INTEGER NOT NULL DEFAULT 1,
  amount_idr BIGINT NOT NULL,
  status VARCHAR(20) NOT NULL DEFAULT 'unpaid',
  period_start TIMESTAMPTZ NOT NULL,
  period_end TIMESTAMPTZ NOT NULL,
  payment_method VARCHAR(80) NOT NULL DEFAULT '',
  notes TEXT NOT NULL DEFAULT '',
  void_reason TEXT NOT NULL DEFAULT '',
  issued_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  paid_at TIMESTAMPTZ,
  paid_by VARCHAR(120) NOT NULL DEFAULT '',
  created_by VARCHAR(120) NOT NULL DEFAULT '',
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

DO $$
BEGIN
  IF NOT EXISTS (
    SELECT 1 FROM pg_constraint WHERE conname = 'chk_subscription_invoices_status'
  ) THEN
    ALTER TABLE subscription_invoices
      ADD CONSTRAINT chk_subscription_invoices_status
      CHECK (status IN ('unpaid', 'paid', 'void'));
  END IF;

  IF NOT EXISTS (
    SELECT 1 FROM pg_constraint WHERE conname = 'chk_subscription_invoices_amount_idr'
  ) THEN
    ALTER TABLE subscription_invoices
      ADD CONSTRAINT chk_subscription_invoices_amount_idr
      CHECK (amount_idr >= 0);
  END IF;

  IF NOT EXISTS (
    SELECT 1 FROM pg_constraint WHERE conname = 'chk_subscription_invoices_years'
  ) THEN
    ALTER TABLE subscription_invoices
      ADD CONSTRAINT chk_subscription_invoices_years
      CHECK (years_snapshot >= 1);
  END IF;
END $$;

CREATE INDEX IF NOT EXISTS idx_subscription_invoices_school_issued
  ON subscription_invoices (school_id, issued_at DESC);

CREATE INDEX IF NOT EXISTS idx_subscription_invoices_status_issued
  ON subscription_invoices (status, issued_at DESC);
