-- Fase 3.2: Buku Nilai Berbobot (Weighted Gradebook), Sinkronisasi LMS & CBT,
-- dan Generator Deskripsi Capaian Kompetensi (Kurikulum Merdeka Fase A-F)
-- Idempotent PostgreSQL 16 migration.

-- 1. Additive fields on lms_assignments
ALTER TABLE lms_assignments
    ADD COLUMN IF NOT EXISTS assessment_category VARCHAR(16) NOT NULL DEFAULT 'formatif';

ALTER TABLE lms_assignments
    ADD COLUMN IF NOT EXISTS learning_objective_id UUID NULL REFERENCES books(id) ON DELETE SET NULL;

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_lms_assignments_category') THEN
        ALTER TABLE lms_assignments
            ADD CONSTRAINT chk_lms_assignments_category CHECK (assessment_category IN ('formatif', 'sumatif'));
    END IF;
END $$;

CREATE INDEX IF NOT EXISTS idx_lms_assignments_school_ta_cat
    ON lms_assignments (school_id, teaching_assignment_id, assessment_category);

-- 2. Gradebook weight configurations (school default + per-teaching_assignment override)
CREATE TABLE IF NOT EXISTS gradebook_weight_configs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    school_id UUID NOT NULL REFERENCES schools(id) ON DELETE CASCADE,
    academic_year_id UUID NOT NULL REFERENCES academic_years(id) ON DELETE RESTRICT,
    semester_id UUID NOT NULL REFERENCES semesters(id) ON DELETE RESTRICT,
    teaching_assignment_id UUID NULL REFERENCES teaching_assignments(id) ON DELETE CASCADE,
    formatif_weight SMALLINT NOT NULL DEFAULT 30,
    sumatif_weight SMALLINT NOT NULL DEFAULT 40,
    sas_sat_weight SMALLINT NOT NULL DEFAULT 30,
    rounding_mode VARCHAR(16) NOT NULL DEFAULT 'half_up_int',
    kktp_threshold NUMERIC(5,2) NOT NULL DEFAULT 75.00,
    updated_by UUID NULL REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMPTZ,
    CONSTRAINT chk_gb_weights_range CHECK (
        formatif_weight >= 0 AND formatif_weight <= 100
        AND sumatif_weight >= 0 AND sumatif_weight <= 100
        AND sas_sat_weight >= 0 AND sas_sat_weight <= 100
    ),
    CONSTRAINT chk_gb_weights_sum CHECK (formatif_weight + sumatif_weight + sas_sat_weight = 100),
    CONSTRAINT chk_gb_weights_rounding CHECK (rounding_mode IN ('half_up_int', 'half_up_2dp')),
    CONSTRAINT chk_gb_weights_kktp CHECK (kktp_threshold >= 0 AND kktp_threshold <= 100)
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_gb_weights_school_default
    ON gradebook_weight_configs (school_id, academic_year_id, semester_id)
    WHERE teaching_assignment_id IS NULL AND deleted_at IS NULL;

CREATE UNIQUE INDEX IF NOT EXISTS uq_gb_weights_ta
    ON gradebook_weight_configs (school_id, academic_year_id, semester_id, teaching_assignment_id)
    WHERE teaching_assignment_id IS NOT NULL AND deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_gb_weights_deleted_at
    ON gradebook_weight_configs (deleted_at);

-- 3. Gradebook columns (manual, LMS assignment sync, CBT exam sync)
CREATE TABLE IF NOT EXISTS gradebook_columns (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    school_id UUID NOT NULL REFERENCES schools(id) ON DELETE CASCADE,
    teaching_assignment_id UUID NOT NULL REFERENCES teaching_assignments(id) ON DELETE CASCADE,
    title VARCHAR(255) NOT NULL,
    component VARCHAR(16) NOT NULL,
    learning_objective_id UUID NULL REFERENCES books(id) ON DELETE SET NULL,
    source_type VARCHAR(24) NOT NULL DEFAULT 'manual',
    source_id UUID NULL,
    max_score NUMERIC(6,2) NOT NULL DEFAULT 100.00,
    column_weight NUMERIC(6,2) NOT NULL DEFAULT 1.00,
    sort_order INT NOT NULL DEFAULT 0,
    is_included_in_final BOOLEAN NOT NULL DEFAULT TRUE,
    last_synced_at TIMESTAMPTZ NULL,
    created_by UUID NULL REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMPTZ,
    CONSTRAINT chk_gb_columns_component CHECK (component IN ('formatif', 'sumatif', 'sas_sat')),
    CONSTRAINT chk_gb_columns_source_type CHECK (source_type IN ('manual', 'lms_assignment', 'cbt_exam')),
    CONSTRAINT chk_gb_columns_max_score CHECK (max_score > 0),
    CONSTRAINT chk_gb_columns_weight CHECK (column_weight > 0)
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_gb_columns_source
    ON gradebook_columns (teaching_assignment_id, source_type, source_id)
    WHERE source_id IS NOT NULL AND deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_gb_columns_school_ta
    ON gradebook_columns (school_id, teaching_assignment_id, component, sort_order);

CREATE INDEX IF NOT EXISTS idx_gb_columns_school_lo
    ON gradebook_columns (school_id, learning_objective_id);

CREATE INDEX IF NOT EXISTS idx_gb_columns_deleted_at
    ON gradebook_columns (deleted_at);

-- 4. Gradebook scores per (column_id, student_id)
CREATE TABLE IF NOT EXISTS gradebook_scores (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    school_id UUID NOT NULL REFERENCES schools(id) ON DELETE CASCADE,
    column_id UUID NOT NULL REFERENCES gradebook_columns(id) ON DELETE CASCADE,
    student_id UUID NOT NULL REFERENCES students(id) ON DELETE CASCADE,
    raw_score NUMERIC(6,2) NULL,
    normalized_score NUMERIC(6,2) NULL,
    is_manual_override BOOLEAN NOT NULL DEFAULT FALSE,
    notes TEXT,
    graded_by UUID NULL REFERENCES users(id) ON DELETE SET NULL,
    graded_at TIMESTAMPTZ NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_gb_scores_raw CHECK (raw_score IS NULL OR raw_score >= 0),
    CONSTRAINT chk_gb_scores_normalized CHECK (normalized_score IS NULL OR (normalized_score >= 0 AND normalized_score <= 100))
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_gb_scores_column_student
    ON gradebook_scores (column_id, student_id);

CREATE INDEX IF NOT EXISTS idx_gb_scores_school_column
    ON gradebook_scores (school_id, column_id);

CREATE INDEX IF NOT EXISTS idx_gb_scores_school_student
    ON gradebook_scores (school_id, student_id);

-- 5. Subject final grades & competency descriptions (SD-SMP-SMA E-Raport source)
CREATE TABLE IF NOT EXISTS subject_final_grades (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    school_id UUID NOT NULL REFERENCES schools(id) ON DELETE CASCADE,
    teaching_assignment_id UUID NOT NULL REFERENCES teaching_assignments(id) ON DELETE CASCADE,
    class_id UUID NOT NULL REFERENCES classes(id) ON DELETE CASCADE,
    subject_id UUID NOT NULL REFERENCES books(id) ON DELETE RESTRICT,
    student_id UUID NOT NULL REFERENCES students(id) ON DELETE CASCADE,
    enrollment_id UUID NULL REFERENCES student_enrollments(id) ON DELETE SET NULL,
    academic_year VARCHAR(20) NOT NULL,
    semester SMALLINT NOT NULL,
    formatif_avg NUMERIC(6,2) NULL,
    sumatif_avg NUMERIC(6,2) NULL,
    sas_sat_avg NUMERIC(6,2) NULL,
    final_score NUMERIC(6,2) NULL,
    final_score_rounded SMALLINT NULL,
    predicate VARCHAR(4) NULL,
    highest_tp_id UUID NULL REFERENCES books(id) ON DELETE SET NULL,
    lowest_tp_id UUID NULL REFERENCES books(id) ON DELETE SET NULL,
    generated_description TEXT,
    final_description TEXT,
    manually_edited_description BOOLEAN NOT NULL DEFAULT FALSE,
    ai_assisted BOOLEAN NOT NULL DEFAULT FALSE,
    weight_snapshot_json JSONB NULL,
    computed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_by UUID NULL REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMPTZ,
    CONSTRAINT chk_sfg_semester CHECK (semester IN (1, 2)),
    CONSTRAINT chk_sfg_final_score CHECK (final_score IS NULL OR (final_score >= 0 AND final_score <= 100)),
    CONSTRAINT chk_sfg_final_score_rounded CHECK (final_score_rounded IS NULL OR (final_score_rounded >= 0 AND final_score_rounded <= 100))
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_sfg_ta_student
    ON subject_final_grades (teaching_assignment_id, student_id)
    WHERE deleted_at IS NULL;

CREATE UNIQUE INDEX IF NOT EXISTS uq_sfg_student_subject_term
    ON subject_final_grades (school_id, student_id, subject_id, academic_year, semester)
    WHERE deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_sfg_school_ta
    ON subject_final_grades (school_id, teaching_assignment_id);

CREATE INDEX IF NOT EXISTS idx_sfg_school_student_term
    ON subject_final_grades (school_id, student_id, academic_year, semester);

CREATE INDEX IF NOT EXISTS idx_sfg_deleted_at
    ON subject_final_grades (deleted_at);
