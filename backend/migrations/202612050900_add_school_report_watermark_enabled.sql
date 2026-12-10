-- Idempotent migration: Add per-school report_watermark_enabled boolean setting
-- (DEFAULT false for existing schools, explicitly enabled for TKNPKDL).

ALTER TABLE schools
  ADD COLUMN IF NOT EXISTS report_watermark_enabled boolean NOT NULL DEFAULT false;

UPDATE schools
SET report_watermark_enabled = true,
    updated_at = NOW()
WHERE code = 'TKNPKDL'
  AND report_watermark_enabled = false;
