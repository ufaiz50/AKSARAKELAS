-- +goose Up
ALTER TABLE curriculum_templates ADD COLUMN IF NOT EXISTS school_id UUID REFERENCES schools(id) ON DELETE CASCADE;
ALTER TABLE assessment_types ADD COLUMN IF NOT EXISTS school_id UUID REFERENCES schools(id) ON DELETE CASCADE;
CREATE INDEX IF NOT EXISTS idx_curriculum_templates_school ON curriculum_templates(school_id);
CREATE INDEX IF NOT EXISTS idx_assessment_types_school ON assessment_types(school_id);

-- Preserve legacy rows as global (school_id NULL). Permit same template version
-- in separate schools while retaining uniqueness among global templates.
-- Historical schema defines idx_curriculum_template_version as unique on (code, version).
-- Keep global uniqueness after replacing it with a partial unique index.
DROP INDEX IF EXISTS idx_curriculum_template_version;
CREATE UNIQUE INDEX IF NOT EXISTS uq_curriculum_template_global_version
  ON curriculum_templates(code, version) WHERE school_id IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uq_curriculum_template_school_version
  ON curriculum_templates(school_id, code, version) WHERE school_id IS NOT NULL;

CREATE TABLE IF NOT EXISTS structure_types (
  id UUID PRIMARY KEY,
  school_id UUID NOT NULL REFERENCES schools(id) ON DELETE CASCADE,
  code VARCHAR(80) NOT NULL,
  name VARCHAR(255) NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  CONSTRAINT uq_structure_types_school_code UNIQUE (school_id, code),
  CONSTRAINT uq_structure_types_school_id UNIQUE (school_id, id)
);
CREATE INDEX IF NOT EXISTS idx_structure_types_school ON structure_types(school_id);

CREATE TABLE IF NOT EXISTS report_categories (
  id UUID PRIMARY KEY,
  school_id UUID NOT NULL REFERENCES schools(id) ON DELETE CASCADE,
  code VARCHAR(80) NOT NULL,
  name VARCHAR(255) NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  CONSTRAINT uq_report_categories_school_code UNIQUE (school_id, code),
  CONSTRAINT uq_report_categories_school_id UNIQUE (school_id, id)
);
CREATE INDEX IF NOT EXISTS idx_report_categories_school ON report_categories(school_id);

CREATE TABLE IF NOT EXISTS book_narrative_mappings (
  id UUID PRIMARY KEY,
  school_id UUID NOT NULL REFERENCES schools(id) ON DELETE CASCADE,
  subject_id UUID NOT NULL REFERENCES books(id) ON DELETE CASCADE,
  assessment_type_id UUID NOT NULL REFERENCES assessment_types(id) ON DELETE CASCADE,
  input_type VARCHAR(20) NOT NULL CHECK (input_type IN ('number', 'select')),
  min_value NUMERIC,
  max_value NUMERIC,
  option_value TEXT,
  narrative TEXT NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  CONSTRAINT ck_book_narrative_mapping_shape CHECK (
    (input_type = 'number' AND min_value IS NOT NULL AND max_value IS NOT NULL AND min_value <= max_value AND option_value IS NULL)
    OR (input_type = 'select' AND option_value IS NOT NULL AND min_value IS NULL AND max_value IS NULL)
  ),
  CONSTRAINT uq_book_narrative_mapping_option UNIQUE (school_id, subject_id, assessment_type_id, option_value)
);
CREATE INDEX IF NOT EXISTS idx_book_narrative_mappings_scope ON book_narrative_mappings(school_id, subject_id, assessment_type_id);

-- Numeric narrative intervals are inclusive. Reject overlap under concurrent
-- writes; select mappings retain their separate option uniqueness rule.
CREATE EXTENSION IF NOT EXISTS btree_gist;
DO $$
BEGIN
  IF to_regclass('book_narrative_mappings') IS NOT NULL AND NOT EXISTS (
    SELECT 1 FROM pg_constraint
    WHERE conname = 'ex_book_narrative_mapping_numeric_no_overlap'
      AND conrelid = 'book_narrative_mappings'::regclass
  ) THEN
    ALTER TABLE book_narrative_mappings
      ADD CONSTRAINT ex_book_narrative_mapping_numeric_no_overlap
      EXCLUDE USING gist (
        school_id WITH =,
        subject_id WITH =,
        assessment_type_id WITH =,
        numrange(min_value, max_value, '[]') WITH &&
      ) WHERE (input_type = 'number');
  END IF;
END $$;

-- +goose Down
DROP TABLE IF EXISTS book_narrative_mappings;
DROP TABLE IF EXISTS report_categories;
DROP TABLE IF EXISTS structure_types;
DROP INDEX IF EXISTS idx_assessment_types_school;
DROP INDEX IF EXISTS idx_curriculum_templates_school;
ALTER TABLE assessment_types DROP COLUMN IF EXISTS school_id;
ALTER TABLE curriculum_templates DROP COLUMN IF EXISTS school_id;
