-- Fase 3.3: E-Raport Resmi SD-SMP-SMA (Kurikulum Merdeka Fase A-F)
-- P5 / Kokurikuler, Ekstrakurikuler, Keputusan Kenaikan Kelas / Kelulusan
-- Idempotent PostgreSQL 16 migration.

-- 1. P5 / Kokurikuler Projects per class & term
CREATE TABLE IF NOT EXISTS p5_projects (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    school_id UUID NOT NULL REFERENCES schools(id) ON DELETE CASCADE,
    class_id UUID NOT NULL REFERENCES classes(id) ON DELETE CASCADE,
    academic_year VARCHAR(20) NOT NULL,
    semester SMALLINT NOT NULL,
    theme VARCHAR(150) NOT NULL,
    title VARCHAR(255) NOT NULL,
    description TEXT,
    dimensions_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    sort_order INT NOT NULL DEFAULT 0,
    created_by UUID NULL REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMPTZ,
    CONSTRAINT chk_p5_projects_semester CHECK (semester IN (1, 2))
);

CREATE INDEX IF NOT EXISTS idx_p5_projects_school_class_term
    ON p5_projects (school_id, class_id, academic_year, semester, sort_order);

CREATE INDEX IF NOT EXISTS idx_p5_projects_deleted_at
    ON p5_projects (deleted_at);

-- 2. P5 Student Assessments (1 row per project x student)
CREATE TABLE IF NOT EXISTS p5_student_assessments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    school_id UUID NOT NULL REFERENCES schools(id) ON DELETE CASCADE,
    project_id UUID NOT NULL REFERENCES p5_projects(id) ON DELETE CASCADE,
    student_id UUID NOT NULL REFERENCES students(id) ON DELETE CASCADE,
    dimension_ratings_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    process_notes TEXT,
    updated_by UUID NULL REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_p5_assessments_project_student
    ON p5_student_assessments (project_id, student_id);

CREATE INDEX IF NOT EXISTS idx_p5_assessments_school_student
    ON p5_student_assessments (school_id, student_id);

-- 3. Student Extracurriculars per student & term
CREATE TABLE IF NOT EXISTS student_extracurriculars (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    school_id UUID NOT NULL REFERENCES schools(id) ON DELETE CASCADE,
    student_id UUID NOT NULL REFERENCES students(id) ON DELETE CASCADE,
    class_id UUID NOT NULL REFERENCES classes(id) ON DELETE CASCADE,
    academic_year VARCHAR(20) NOT NULL,
    semester SMALLINT NOT NULL,
    activity_name VARCHAR(150) NOT NULL,
    predicate VARCHAR(20) NOT NULL,
    description TEXT,
    sort_order INT NOT NULL DEFAULT 0,
    updated_by UUID NULL REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMPTZ,
    CONSTRAINT chk_student_ekskul_semester CHECK (semester IN (1, 2)),
    CONSTRAINT chk_student_ekskul_predicate CHECK (predicate IN ('Sangat Baik', 'Baik', 'Cukup', 'Kurang'))
);

CREATE INDEX IF NOT EXISTS idx_student_ekskul_school_term_student
    ON student_extracurriculars (school_id, academic_year, semester, student_id, sort_order);

CREATE INDEX IF NOT EXISTS idx_student_ekskul_deleted_at
    ON student_extracurriculars (deleted_at);

-- 4. Student Promotion / Graduation Decisions (required for Semester 2 finalization)
CREATE TABLE IF NOT EXISTS student_promotion_decisions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    school_id UUID NOT NULL REFERENCES schools(id) ON DELETE CASCADE,
    student_id UUID NOT NULL REFERENCES students(id) ON DELETE CASCADE,
    class_id UUID NOT NULL REFERENCES classes(id) ON DELETE CASCADE,
    academic_year VARCHAR(20) NOT NULL,
    semester SMALLINT NOT NULL,
    decision VARCHAR(24) NOT NULL,
    target_grade_level SMALLINT NULL,
    decision_note TEXT,
    decided_by UUID NULL REFERENCES users(id) ON DELETE SET NULL,
    decided_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_student_promotion_semester CHECK (semester IN (1, 2)),
    CONSTRAINT chk_student_promotion_decision CHECK (decision IN ('naik_kelas', 'tinggal_kelas', 'lulus', 'tidak_lulus')),
    CONSTRAINT chk_student_promotion_target_grade CHECK (target_grade_level IS NULL OR (target_grade_level >= 1 AND target_grade_level <= 12))
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_student_promotion_term
    ON student_promotion_decisions (school_id, student_id, academic_year, semester);

CREATE INDEX IF NOT EXISTS idx_student_promotion_school_class_term
    ON student_promotion_decisions (school_id, class_id, academic_year, semester);
