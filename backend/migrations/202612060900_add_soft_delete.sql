-- +goose Up
-- Idempotent migration: Add soft-delete column (deleted_at) and index across all
-- 26 Master, Mapping, and Transaction tables (preserving audit_logs, report_cards,
-- subscription_invoices, and refresh_tokens without deleted_at), and convert all
-- unique constraints / indexes on those 26 tables into partial unique indexes
-- (WHERE deleted_at IS NULL).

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
      EXECUTE format('ALTER TABLE %I ADD COLUMN IF NOT EXISTS deleted_at timestamptz', tbl);
      EXECUTE format('CREATE INDEX IF NOT EXISTS %I ON %I (deleted_at)', 'idx_' || tbl || '_deleted_at', tbl);
    END IF;
  END LOOP;
END $$;

-- 1. schools: name, code
DO $$
DECLARE
  con_name text;
  idx_name text;
BEGIN
  IF to_regclass('schools') IS NOT NULL THEN
    FOR con_name IN
      SELECT c.conname FROM pg_constraint c
      JOIN pg_class t ON t.oid = c.conrelid
      WHERE t.relname = 'schools' AND c.contype = 'u'
    LOOP
      EXECUTE format('ALTER TABLE schools DROP CONSTRAINT IF EXISTS %I', con_name);
    END LOOP;
    FOR idx_name IN
      SELECT ci.relname FROM pg_index i
      JOIN pg_class t ON t.oid = i.indrelid
      JOIN pg_class ci ON ci.oid = i.indexrelid
      WHERE t.relname = 'schools' AND i.indisunique AND NOT i.indisprimary AND i.indpred IS NULL
    LOOP
      EXECUTE format('DROP INDEX IF EXISTS %I', idx_name);
    END LOOP;
    CREATE UNIQUE INDEX IF NOT EXISTS idx_schools_name ON schools (name) WHERE deleted_at IS NULL;
    CREATE UNIQUE INDEX IF NOT EXISTS idx_schools_code ON schools (code) WHERE deleted_at IS NULL;
  END IF;
END $$;

-- 2. users: (username, school_id)
DO $$
DECLARE
  con_name text;
  idx_name text;
BEGIN
  IF to_regclass('users') IS NOT NULL THEN
    FOR con_name IN
      SELECT c.conname FROM pg_constraint c
      JOIN pg_class t ON t.oid = c.conrelid
      WHERE t.relname = 'users' AND c.contype = 'u'
    LOOP
      EXECUTE format('ALTER TABLE users DROP CONSTRAINT IF EXISTS %I', con_name);
    END LOOP;
    FOR idx_name IN
      SELECT ci.relname FROM pg_index i
      JOIN pg_class t ON t.oid = i.indrelid
      JOIN pg_class ci ON ci.oid = i.indexrelid
      WHERE t.relname = 'users' AND i.indisunique AND NOT i.indisprimary AND i.indpred IS NULL
    LOOP
      EXECUTE format('DROP INDEX IF EXISTS %I', idx_name);
    END LOOP;
    CREATE UNIQUE INDEX IF NOT EXISTS idx_username_school ON users (username, school_id) WHERE deleted_at IS NULL;
  END IF;
END $$;

-- 3. classes: (name, school_id)
DO $$
DECLARE
  con_name text;
  idx_name text;
BEGIN
  IF to_regclass('classes') IS NOT NULL THEN
    FOR con_name IN
      SELECT c.conname FROM pg_constraint c
      JOIN pg_class t ON t.oid = c.conrelid
      WHERE t.relname = 'classes' AND c.contype = 'u'
    LOOP
      EXECUTE format('ALTER TABLE classes DROP CONSTRAINT IF EXISTS %I', con_name);
    END LOOP;
    FOR idx_name IN
      SELECT ci.relname FROM pg_index i
      JOIN pg_class t ON t.oid = i.indrelid
      JOIN pg_class ci ON ci.oid = i.indexrelid
      WHERE t.relname = 'classes' AND i.indisunique AND NOT i.indisprimary AND i.indpred IS NULL
    LOOP
      EXECUTE format('DROP INDEX IF EXISTS %I', idx_name);
    END LOOP;
    CREATE UNIQUE INDEX IF NOT EXISTS idx_class_name_school ON classes (name, school_id) WHERE deleted_at IS NULL;
  END IF;
END $$;

-- 4. students: (school_id, email)
DO $$
DECLARE
  con_name text;
  idx_name text;
BEGIN
  IF to_regclass('students') IS NOT NULL THEN
    FOR con_name IN
      SELECT c.conname FROM pg_constraint c
      JOIN pg_class t ON t.oid = c.conrelid
      WHERE t.relname = 'students' AND c.contype = 'u'
    LOOP
      EXECUTE format('ALTER TABLE students DROP CONSTRAINT IF EXISTS %I', con_name);
    END LOOP;
    FOR idx_name IN
      SELECT ci.relname FROM pg_index i
      JOIN pg_class t ON t.oid = i.indrelid
      JOIN pg_class ci ON ci.oid = i.indexrelid
      WHERE t.relname = 'students' AND i.indisunique AND NOT i.indisprimary
        AND (i.indpred IS NULL OR pg_get_expr(i.indpred, i.indrelid) NOT LIKE '%deleted_at%')
    LOOP
      EXECUTE format('DROP INDEX IF EXISTS %I', idx_name);
    END LOOP;
    CREATE UNIQUE INDEX IF NOT EXISTS idx_student_email_school ON students (school_id, email)
      WHERE email IS NOT NULL AND email <> '' AND deleted_at IS NULL;
  END IF;
END $$;

-- 5. subscription_plans: code
DO $$
DECLARE
  con_name text;
  idx_name text;
BEGIN
  IF to_regclass('subscription_plans') IS NOT NULL THEN
    FOR con_name IN
      SELECT c.conname FROM pg_constraint c
      JOIN pg_class t ON t.oid = c.conrelid
      WHERE t.relname = 'subscription_plans' AND c.contype = 'u'
    LOOP
      EXECUTE format('ALTER TABLE subscription_plans DROP CONSTRAINT IF EXISTS %I', con_name);
    END LOOP;
    FOR idx_name IN
      SELECT ci.relname FROM pg_index i
      JOIN pg_class t ON t.oid = i.indrelid
      JOIN pg_class ci ON ci.oid = i.indexrelid
      WHERE t.relname = 'subscription_plans' AND i.indisunique AND NOT i.indisprimary AND i.indpred IS NULL
    LOOP
      EXECUTE format('DROP INDEX IF EXISTS %I', idx_name);
    END LOOP;
    CREATE UNIQUE INDEX IF NOT EXISTS idx_subscription_plans_code ON subscription_plans (code) WHERE deleted_at IS NULL;
  END IF;
END $$;

-- 6. structure_types: (school_id, code)
DO $$
BEGIN
  IF to_regclass('structure_types') IS NOT NULL THEN
    ALTER TABLE structure_types DROP CONSTRAINT IF EXISTS uq_structure_types_school_code;
    IF EXISTS (
      SELECT 1 FROM pg_class c JOIN pg_index i ON i.indexrelid = c.oid
      WHERE c.relname = 'uq_structure_types_school_code' AND i.indpred IS NULL
    ) THEN
      DROP INDEX IF EXISTS uq_structure_types_school_code;
    END IF;
    CREATE UNIQUE INDEX IF NOT EXISTS uq_structure_types_school_code
      ON structure_types (school_id, code) WHERE deleted_at IS NULL;
  END IF;
END $$;

-- 7. report_categories: (school_id, code)
DO $$
BEGIN
  IF to_regclass('report_categories') IS NOT NULL THEN
    ALTER TABLE report_categories DROP CONSTRAINT IF EXISTS uq_report_categories_school_code;
    IF EXISTS (
      SELECT 1 FROM pg_class c JOIN pg_index i ON i.indexrelid = c.oid
      WHERE c.relname = 'uq_report_categories_school_code' AND i.indpred IS NULL
    ) THEN
      DROP INDEX IF EXISTS uq_report_categories_school_code;
    END IF;
    CREATE UNIQUE INDEX IF NOT EXISTS uq_report_categories_school_code
      ON report_categories (school_id, code) WHERE deleted_at IS NULL;
  END IF;
END $$;

-- 8. curriculum_templates: global & school (code, version)
DO $$
BEGIN
  IF to_regclass('curriculum_templates') IS NOT NULL THEN
    ALTER TABLE curriculum_templates DROP CONSTRAINT IF EXISTS uq_curriculum_template_version;
    DROP INDEX IF EXISTS idx_curriculum_template_version;
    IF EXISTS (
      SELECT 1 FROM pg_class c JOIN pg_index i ON i.indexrelid = c.oid
      WHERE c.relname = 'uq_curriculum_template_global_version'
        AND pg_get_expr(i.indpred, i.indrelid) NOT LIKE '%deleted_at%'
    ) THEN
      DROP INDEX IF EXISTS uq_curriculum_template_global_version;
    END IF;
    IF EXISTS (
      SELECT 1 FROM pg_class c JOIN pg_index i ON i.indexrelid = c.oid
      WHERE c.relname = 'uq_curriculum_template_school_version'
        AND pg_get_expr(i.indpred, i.indrelid) NOT LIKE '%deleted_at%'
    ) THEN
      DROP INDEX IF EXISTS uq_curriculum_template_school_version;
    END IF;
    CREATE UNIQUE INDEX IF NOT EXISTS uq_curriculum_template_global_version
      ON curriculum_templates (code, version) WHERE school_id IS NULL AND deleted_at IS NULL;
    CREATE UNIQUE INDEX IF NOT EXISTS uq_curriculum_template_school_version
      ON curriculum_templates (school_id, code, version) WHERE school_id IS NOT NULL AND deleted_at IS NULL;
  END IF;
END $$;

-- 9. student_enrollments: idx_student_term
DO $$
BEGIN
  IF to_regclass('student_enrollments') IS NOT NULL THEN
    IF EXISTS (
      SELECT 1 FROM pg_class c JOIN pg_index i ON i.indexrelid = c.oid
      WHERE c.relname = 'idx_student_term' AND i.indpred IS NULL
    ) THEN
      DROP INDEX IF EXISTS idx_student_term;
    END IF;
    CREATE UNIQUE INDEX IF NOT EXISTS idx_student_term
      ON student_enrollments (student_id, class_id, academic_year, semester) WHERE deleted_at IS NULL;
  END IF;
END $$;

-- 10. assessment_group_subjects: idx_assessment_group_subject
DO $$
BEGIN
  IF to_regclass('assessment_group_subjects') IS NOT NULL THEN
    IF EXISTS (
      SELECT 1 FROM pg_class c JOIN pg_index i ON i.indexrelid = c.oid
      WHERE c.relname = 'idx_assessment_group_subject' AND i.indpred IS NULL
    ) THEN
      DROP INDEX IF EXISTS idx_assessment_group_subject;
    END IF;
    CREATE UNIQUE INDEX IF NOT EXISTS idx_assessment_group_subject
      ON assessment_group_subjects (assessment_group_id, book_id) WHERE deleted_at IS NULL;
  END IF;
END $$;

-- 11. book_narrative_mappings: uq_book_narrative_mapping_option + GiST numeric exclusion
DO $$
BEGIN
  IF to_regclass('book_narrative_mappings') IS NOT NULL THEN
    ALTER TABLE book_narrative_mappings DROP CONSTRAINT IF EXISTS uq_book_narrative_mapping_option;
    IF EXISTS (
      SELECT 1 FROM pg_class c JOIN pg_index i ON i.indexrelid = c.oid
      WHERE c.relname = 'uq_book_narrative_mapping_option' AND i.indpred IS NULL
    ) THEN
      DROP INDEX IF EXISTS uq_book_narrative_mapping_option;
    END IF;
    CREATE UNIQUE INDEX IF NOT EXISTS uq_book_narrative_mapping_option
      ON book_narrative_mappings (school_id, subject_id, assessment_type_id, option_value) WHERE deleted_at IS NULL;

    IF EXISTS (
      SELECT 1 FROM pg_constraint c
      JOIN pg_index i ON i.indexrelid = c.conindid
      WHERE c.conname = 'ex_book_narrative_mapping_numeric_no_overlap'
        AND c.conrelid = 'book_narrative_mappings'::regclass
        AND pg_get_expr(i.indpred, i.indrelid) NOT LIKE '%deleted_at%'
    ) THEN
      ALTER TABLE book_narrative_mappings DROP CONSTRAINT IF EXISTS ex_book_narrative_mapping_numeric_no_overlap;
    END IF;
    IF NOT EXISTS (
      SELECT 1 FROM pg_constraint
      WHERE conname = 'ex_book_narrative_mapping_numeric_no_overlap'
        AND conrelid = 'book_narrative_mappings'::regclass
    ) AND EXISTS (SELECT 1 FROM pg_extension WHERE extname = 'btree_gist') THEN
      ALTER TABLE book_narrative_mappings
        ADD CONSTRAINT ex_book_narrative_mapping_numeric_no_overlap
        EXCLUDE USING gist (
          school_id WITH =,
          subject_id WITH =,
          assessment_type_id WITH =,
          numrange(min_value, max_value, '[]') WITH &&
        ) WHERE (input_type = 'number' AND deleted_at IS NULL);
    END IF;
  END IF;
END $$;

-- 12. attendances: idx_attendance_term_student_school
DO $$
BEGIN
  IF to_regclass('attendances') IS NOT NULL THEN
    IF EXISTS (
      SELECT 1 FROM pg_class c JOIN pg_index i ON i.indexrelid = c.oid
      WHERE c.relname = 'idx_attendance_term_student_school' AND i.indpred IS NULL
    ) THEN
      DROP INDEX IF EXISTS idx_attendance_term_student_school;
    END IF;
    CREATE UNIQUE INDEX IF NOT EXISTS idx_attendance_term_student_school
      ON attendances (school_id, student_id, semester, academic_year) WHERE deleted_at IS NULL;
  END IF;
END $$;

-- 13. report_notes: idx_report_note_term_student_school
DO $$
BEGIN
  IF to_regclass('report_notes') IS NOT NULL THEN
    IF EXISTS (
      SELECT 1 FROM pg_class c JOIN pg_index i ON i.indexrelid = c.oid
      WHERE c.relname = 'idx_report_note_term_student_school' AND i.indpred IS NULL
    ) THEN
      DROP INDEX IF EXISTS idx_report_note_term_student_school;
    END IF;
    CREATE UNIQUE INDEX IF NOT EXISTS idx_report_note_term_student_school
      ON report_notes (school_id, student_id, semester, academic_year) WHERE deleted_at IS NULL;
  END IF;
END $$;

-- 14. development_narratives: idx_narrative_scope / uq_development_narrative_scope
DO $$
BEGIN
  IF to_regclass('development_narratives') IS NOT NULL THEN
    ALTER TABLE development_narratives DROP CONSTRAINT IF EXISTS uq_development_narrative_scope;
    DROP INDEX IF EXISTS uq_development_narrative_scope;
    IF EXISTS (
      SELECT 1 FROM pg_class c JOIN pg_index i ON i.indexrelid = c.oid
      WHERE c.relname = 'idx_narrative_scope' AND i.indpred IS NULL
    ) THEN
      DROP INDEX IF EXISTS idx_narrative_scope;
    END IF;
    CREATE UNIQUE INDEX IF NOT EXISTS idx_narrative_scope
      ON development_narratives (school_id, student_id, book_id, semester, academic_year) WHERE deleted_at IS NULL;
  END IF;
END $$;

-- 15. student_evidences: uq_student_evidence_slot
DO $$
BEGIN
  IF to_regclass('student_evidences') IS NOT NULL THEN
    IF EXISTS (
      SELECT 1 FROM pg_class c JOIN pg_index i ON i.indexrelid = c.oid
      WHERE c.relname = 'uq_student_evidence_slot' AND i.indpred IS NULL
    ) THEN
      DROP INDEX IF EXISTS uq_student_evidence_slot;
    END IF;
    CREATE UNIQUE INDEX IF NOT EXISTS uq_student_evidence_slot
      ON student_evidences (school_id, student_id, book_id, academic_year, semester, display_order) WHERE deleted_at IS NULL;
  END IF;
END $$;

-- 16. student_health_examinations: idx_health_scope / uq_student_health_scope
DO $$
BEGIN
  IF to_regclass('student_health_examinations') IS NOT NULL THEN
    ALTER TABLE student_health_examinations DROP CONSTRAINT IF EXISTS uq_student_health_scope;
    DROP INDEX IF EXISTS uq_student_health_scope;
    IF EXISTS (
      SELECT 1 FROM pg_class c JOIN pg_index i ON i.indexrelid = c.oid
      WHERE c.relname = 'idx_health_scope' AND i.indpred IS NULL
    ) THEN
      DROP INDEX IF EXISTS idx_health_scope;
    END IF;
    CREATE UNIQUE INDEX IF NOT EXISTS idx_health_scope
      ON student_health_examinations (school_id, student_id, academic_year, semester, period) WHERE deleted_at IS NULL;
  END IF;
END $$;

-- 17. parent_reflections: idx_parent_reflection_term_student_school
DO $$
BEGIN
  IF to_regclass('parent_reflections') IS NOT NULL THEN
    IF EXISTS (
      SELECT 1 FROM pg_class c JOIN pg_index i ON i.indexrelid = c.oid
      WHERE c.relname = 'idx_parent_reflection_term_student_school' AND i.indpred IS NULL
    ) THEN
      DROP INDEX IF EXISTS idx_parent_reflection_term_student_school;
    END IF;
    CREATE UNIQUE INDEX IF NOT EXISTS idx_parent_reflection_term_student_school
      ON parent_reflections (school_id, student_id, semester, academic_year) WHERE deleted_at IS NULL;
  END IF;
END $$;
