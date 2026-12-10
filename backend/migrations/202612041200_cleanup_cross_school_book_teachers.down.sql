-- Safe no-op rollback:
-- The up migration only cleared orphaned or cross-school books.teacher_id
-- references. Restoring invalid cross-school teacher references would break
-- tenant isolation, so rollback is intentionally a no-op.
SELECT 1;
