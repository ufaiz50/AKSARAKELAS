-- Idempotent data-cleanup migration: Clear orphaned or cross-school
-- books.teacher_id references so every non-null books.teacher_id belongs to a
-- user in the same school_id.

UPDATE books
SET teacher_id = NULL, updated_at = NOW()
WHERE teacher_id IS NOT NULL
  AND NOT EXISTS (
    SELECT 1
    FROM users u
    WHERE u.id = books.teacher_id
      AND u.school_id = books.school_id
  );
