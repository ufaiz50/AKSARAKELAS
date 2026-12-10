-- Rollback migration: Remove composite performance indexes on grades, student_evidences, and development_narratives.

DROP INDEX IF EXISTS idx_dev_narratives_school_term_student;
DROP INDEX IF EXISTS idx_student_evidences_school_term_student;
DROP INDEX IF EXISTS idx_grades_student_book_term;
DROP INDEX IF EXISTS idx_grades_completeness_scope;
