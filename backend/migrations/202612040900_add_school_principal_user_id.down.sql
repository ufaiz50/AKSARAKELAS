-- Rollback migration: Remove principal_user_id link from schools.

DROP INDEX IF EXISTS idx_schools_principal_user_id;

ALTER TABLE schools
  DROP COLUMN IF EXISTS principal_user_id;
