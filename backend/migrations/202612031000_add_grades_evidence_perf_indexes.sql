-- Idempotent migration: Add composite performance indexes for grades completeness,
-- report checklist aggregation, student evidences, and development narratives.

CREATE INDEX IF NOT EXISTS idx_grades_completeness_scope
  ON grades (school_id, academic_year, semester, student_id, book_id);

CREATE INDEX IF NOT EXISTS idx_grades_student_book_term
  ON grades (student_id, book_id, academic_year, semester);

CREATE INDEX IF NOT EXISTS idx_student_evidences_school_term_student
  ON student_evidences (school_id, academic_year, semester, student_id);

CREATE INDEX IF NOT EXISTS idx_dev_narratives_school_term_student
  ON development_narratives (school_id, academic_year, semester, student_id);
