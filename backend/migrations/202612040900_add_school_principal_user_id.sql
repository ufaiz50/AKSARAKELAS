-- Idempotent migration: Link schools headmaster identity to users via principal_user_id.

ALTER TABLE schools
  ADD COLUMN IF NOT EXISTS principal_user_id uuid NULL REFERENCES users(id) ON DELETE SET NULL;

CREATE INDEX IF NOT EXISTS idx_schools_principal_user_id
  ON schools(principal_user_id);

-- Idempotent backfill: match existing schools with principal_user_id IS NULL
-- against users in the same school with role IN ('guru', 'admin') by normalized full name.
UPDATE schools s
SET principal_user_id = (
  SELECT u.id
  FROM users u
  WHERE u.school_id = s.id
    AND u.role IN ('guru', 'admin')
    AND LOWER(TRIM(u.nama_lengkap)) = LOWER(TRIM(s.principal_name))
  ORDER BY u.created_at ASC
  LIMIT 1
)
WHERE s.principal_user_id IS NULL
  AND TRIM(COALESCE(s.principal_name, '')) <> ''
  AND EXISTS (
    SELECT 1
    FROM users u
    WHERE u.school_id = s.id
      AND u.role IN ('guru', 'admin')
      AND LOWER(TRIM(u.nama_lengkap)) = LOWER(TRIM(s.principal_name))
  );
