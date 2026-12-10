-- Rollback migration: Remove composite scope indexes for dashboard queries.

DROP INDEX IF EXISTS idx_enrollments_school_term_active_class;
DROP INDEX IF EXISTS idx_classes_school_homeroom;
