-- Rollback migration: Remove subscription_invoices, schools plan/grace columns, and subscription_plans

DROP INDEX IF EXISTS idx_subscription_invoices_status_issued;
DROP INDEX IF EXISTS idx_subscription_invoices_school_issued;
DROP TABLE IF EXISTS subscription_invoices;

DROP INDEX IF EXISTS idx_schools_subscription_grace_until;
DROP INDEX IF EXISTS idx_schools_subscription_plan_id;

ALTER TABLE schools
  DROP CONSTRAINT IF EXISTS fk_schools_subscription_plan;

ALTER TABLE schools
  DROP COLUMN IF EXISTS subscription_grace_until,
  DROP COLUMN IF EXISTS subscription_plan_id;

DROP INDEX IF EXISTS idx_subscription_plans_is_active;
DROP TABLE IF EXISTS subscription_plans;
