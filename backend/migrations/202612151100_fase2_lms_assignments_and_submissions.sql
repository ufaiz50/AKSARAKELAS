-- Fase 2.3: LMS Assignments, Submissions & Grading
-- Idempotent PostgreSQL migration.

CREATE TABLE IF NOT EXISTS lms_assignments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    school_id UUID NOT NULL REFERENCES schools(id) ON DELETE CASCADE,
    teaching_assignment_id UUID NOT NULL REFERENCES teaching_assignments(id) ON DELETE CASCADE,
    module_id UUID REFERENCES lms_modules(id) ON DELETE SET NULL,
    title VARCHAR(255) NOT NULL,
    instructions_html TEXT,
    max_score NUMERIC(6,2) NOT NULL DEFAULT 100.00,
    due_at TIMESTAMPTZ,
    allow_late BOOLEAN NOT NULL DEFAULT FALSE,
    rubric_json JSONB,
    status VARCHAR(20) NOT NULL DEFAULT 'draft',
    created_by UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMPTZ,
    CONSTRAINT chk_lms_assignments_max_score CHECK (max_score > 0),
    CONSTRAINT chk_lms_assignments_status CHECK (status IN ('draft', 'published', 'closed'))
);

CREATE INDEX IF NOT EXISTS idx_lms_assignments_school_ta_status
    ON lms_assignments (school_id, teaching_assignment_id, status, due_at);

CREATE INDEX IF NOT EXISTS idx_lms_assignments_deleted_at
    ON lms_assignments (deleted_at);

CREATE TABLE IF NOT EXISTS lms_assignment_submissions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    school_id UUID NOT NULL REFERENCES schools(id) ON DELETE CASCADE,
    assignment_id UUID NOT NULL REFERENCES lms_assignments(id) ON DELETE CASCADE,
    student_id UUID NOT NULL REFERENCES students(id) ON DELETE CASCADE,
    text_answer TEXT,
    status VARCHAR(24) NOT NULL DEFAULT 'submitted',
    submitted_at TIMESTAMPTZ,
    is_late BOOLEAN NOT NULL DEFAULT FALSE,
    score NUMERIC(6,2),
    feedback TEXT,
    graded_by UUID REFERENCES users(id) ON DELETE SET NULL,
    graded_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMPTZ,
    CONSTRAINT chk_lms_submissions_status CHECK (status IN ('draft', 'submitted', 'late', 'graded', 'revision_requested')),
    CONSTRAINT chk_lms_submissions_score_non_neg CHECK (score IS NULL OR score >= 0)
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_lms_assignment_submissions_student
    ON lms_assignment_submissions (assignment_id, student_id)
    WHERE deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_lms_submissions_school_assignment
    ON lms_assignment_submissions (school_id, assignment_id, status);

CREATE INDEX IF NOT EXISTS idx_lms_submissions_school_student
    ON lms_assignment_submissions (school_id, student_id);

CREATE INDEX IF NOT EXISTS idx_lms_submissions_deleted_at
    ON lms_assignment_submissions (deleted_at);

CREATE TABLE IF NOT EXISTS lms_submission_attachments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    school_id UUID NOT NULL REFERENCES schools(id) ON DELETE CASCADE,
    submission_id UUID NOT NULL REFERENCES lms_assignment_submissions(id) ON DELETE CASCADE,
    media_object_id UUID NOT NULL REFERENCES media_objects(id) ON DELETE CASCADE,
    sort_order INT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_lms_submission_attachment
    ON lms_submission_attachments (submission_id, media_object_id);

CREATE INDEX IF NOT EXISTS idx_lms_submission_attachments_school_sub
    ON lms_submission_attachments (school_id, submission_id);
