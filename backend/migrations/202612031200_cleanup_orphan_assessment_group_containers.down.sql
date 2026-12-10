-- Safe no-op rollback:
-- The up migration only removed orphan container rows in assessment_group_subjects
-- that had zero assigned descendant leaves (post-split ghost containers).
-- No schema changes or grades modifications were made; restoring orphan containers
-- would reintroduce cross-kelompok indicator leakage, so rollback is intentionally a no-op.
SELECT 1;
