-- Idempotent migration: Add composite scope indexes for role-branched dashboard queries.

CREATE INDEX IF NOT EXISTS idx_classes_school_homeroom
  ON classes (school_id, homeroom_teacher_id);

CREATE INDEX IF NOT EXISTS idx_enrollments_school_term_active_class
  ON student_enrollments (school_id, academic_year, semester, is_active, class_id);
