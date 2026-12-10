-- +goose Down
-- Rollback soft-delete migration: restore unconditional unique indexes and drop deleted_at columns.

DROP INDEX IF EXISTS idx_parent_reflection_term_student_school;
CREATE UNIQUE INDEX IF NOT EXISTS idx_parent_reflection_term_student_school
  ON parent_reflections (school_id, student_id, semester, academic_year);

DROP INDEX IF EXISTS idx_health_scope;
CREATE UNIQUE INDEX IF NOT EXISTS idx_health_scope
  ON student_health_examinations (school_id, student_id, academic_year, semester, period);

DROP INDEX IF EXISTS uq_student_evidence_slot;
CREATE UNIQUE INDEX IF NOT EXISTS uq_student_evidence_slot
  ON student_evidences (school_id, student_id, book_id, academic_year, semester, display_order);

DROP INDEX IF EXISTS idx_narrative_scope;
CREATE UNIQUE INDEX IF NOT EXISTS idx_narrative_scope
  ON development_narratives (school_id, student_id, book_id, semester, academic_year);

DROP INDEX IF EXISTS idx_report_note_term_student_school;
CREATE UNIQUE INDEX IF NOT EXISTS idx_report_note_term_student_school
  ON report_notes (school_id, student_id, semester, academic_year);

DROP INDEX IF EXISTS idx_attendance_term_student_school;
CREATE UNIQUE INDEX IF NOT EXISTS idx_attendance_term_student_school
  ON attendances (school_id, student_id, semester, academic_year);

DO $$
BEGIN
  IF to_regclass('book_narrative_mappings') IS NOT NULL THEN
    ALTER TABLE book_narrative_mappings DROP CONSTRAINT IF EXISTS ex_book_narrative_mapping_numeric_no_overlap;
    IF EXISTS (SELECT 1 FROM pg_extension WHERE extname = 'btree_gist') THEN
      ALTER TABLE book_narrative_mappings
        ADD CONSTRAINT ex_book_narrative_mapping_numeric_no_overlap
        EXCLUDE USING gist (
          school_id WITH =,
          subject_id WITH =,
          assessment_type_id WITH =,
          numrange(min_value, max_value, '[]') WITH &&
        ) WHERE (input_type = 'number');
    END IF;
  END IF;
END $$;

DROP INDEX IF EXISTS uq_book_narrative_mapping_option;
CREATE UNIQUE INDEX IF NOT EXISTS uq_book_narrative_mapping_option
  ON book_narrative_mappings (school_id, subject_id, assessment_type_id, option_value);

DROP INDEX IF EXISTS idx_assessment_group_subject;
CREATE UNIQUE INDEX IF NOT EXISTS idx_assessment_group_subject
  ON assessment_group_subjects (assessment_group_id, book_id);

DROP INDEX IF EXISTS idx_student_term;
CREATE UNIQUE INDEX IF NOT EXISTS idx_student_term
  ON student_enrollments (student_id, class_id, academic_year, semester);

DROP INDEX IF EXISTS uq_curriculum_template_school_version;
DROP INDEX IF EXISTS uq_curriculum_template_global_version;
CREATE UNIQUE INDEX IF NOT EXISTS uq_curriculum_template_global_version
  ON curriculum_templates (code, version) WHERE school_id IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uq_curriculum_template_school_version
  ON curriculum_templates (school_id, code, version) WHERE school_id IS NOT NULL;

DROP INDEX IF EXISTS uq_report_categories_school_code;
CREATE UNIQUE INDEX IF NOT EXISTS uq_report_categories_school_code
  ON report_categories (school_id, code);

DROP INDEX IF EXISTS uq_structure_types_school_code;
CREATE UNIQUE INDEX IF NOT EXISTS uq_structure_types_school_code
  ON structure_types (school_id, code);

DROP INDEX IF EXISTS idx_subscription_plans_code;
CREATE UNIQUE INDEX IF NOT EXISTS idx_subscription_plans_code
  ON subscription_plans (code);

DROP INDEX IF EXISTS idx_student_email_school;
CREATE UNIQUE INDEX IF NOT EXISTS idx_student_email_school
  ON students (school_id, email) WHERE email IS NOT NULL AND email <> '';

DROP INDEX IF EXISTS idx_class_name_school;
CREATE UNIQUE INDEX IF NOT EXISTS idx_class_name_school
  ON classes (name, school_id);

DROP INDEX IF EXISTS idx_username_school;
CREATE UNIQUE INDEX IF NOT EXISTS idx_username_school
  ON users (username, school_id);

DROP INDEX IF EXISTS idx_schools_code;
DROP INDEX IF EXISTS idx_schools_name;
CREATE UNIQUE INDEX IF NOT EXISTS idx_schools_name ON schools (name);
CREATE UNIQUE INDEX IF NOT EXISTS idx_schools_code ON schools (code);

DO $$
DECLARE
  tbl text;
  tables text[] := ARRAY[
    'schools', 'users', 'academic_years', 'semesters', 'classes', 'students',
    'books', 'assessment_types', 'structure_types', 'report_categories',
    'report_watermarks', 'assessment_groups', 'curriculum_templates',
    'curriculum_template_nodes', 'subscription_plans',
    'student_enrollments', 'assessment_group_subjects', 'book_narrative_mappings',
    'grades', 'attendances', 'report_notes', 'development_narratives',
    'student_evidences', 'student_health_examinations', 'parent_reflections',
    'curriculum_applications'
  ];
BEGIN
  FOREACH tbl IN ARRAY tables LOOP
    IF to_regclass(tbl) IS NOT NULL THEN
      EXECUTE format('DROP INDEX IF EXISTS %I', 'idx_' || tbl || '_deleted_at');
      EXECUTE format('ALTER TABLE %I DROP COLUMN IF EXISTS deleted_at', tbl);
    END IF;
  END LOOP;
END $$;
