-- Rollback migration: Remove report_watermark_enabled setting from schools.

ALTER TABLE schools
  DROP COLUMN IF EXISTS report_watermark_enabled;
