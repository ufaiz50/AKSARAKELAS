-- Fase 2.1: Per-Session Student Access Tokens
-- Idempotent PostgreSQL migration.

CREATE TABLE IF NOT EXISTS student_access_sessions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    school_id UUID NOT NULL REFERENCES schools(id) ON DELETE CASCADE,
    academic_year_id UUID NOT NULL REFERENCES academic_years(id) ON DELETE RESTRICT,
    semester_id UUID NOT NULL REFERENCES semesters(id) ON DELETE RESTRICT,
    class_id UUID NOT NULL REFERENCES classes(id) ON DELETE CASCADE,
    teaching_assignment_id UUID REFERENCES teaching_assignments(id) ON DELETE SET NULL,
    session_type VARCHAR(30) NOT NULL DEFAULT 'lms_class',
    target_entity_type VARCHAR(40),
    target_entity_id UUID,
    title VARCHAR(200) NOT NULL,
    starts_at TIMESTAMPTZ NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'active',
    allow_multi_redeem BOOLEAN NOT NULL DEFAULT TRUE,
    created_by UUID REFERENCES users(id) ON DELETE SET NULL,
    closed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMPTZ,
    CONSTRAINT chk_sas_session_type CHECK (session_type IN ('lms_class', 'lms_assignment', 'cbt_exam')),
    CONSTRAINT chk_sas_status CHECK (status IN ('active', 'closed', 'revoked')),
    CONSTRAINT chk_sas_time_range CHECK (expires_at > starts_at)
);

CREATE INDEX IF NOT EXISTS idx_sas_school_class_status
    ON student_access_sessions (school_id, class_id, status);

CREATE INDEX IF NOT EXISTS idx_sas_school_ta
    ON student_access_sessions (school_id, teaching_assignment_id);

CREATE INDEX IF NOT EXISTS idx_sas_deleted_at
    ON student_access_sessions (deleted_at);

CREATE TABLE IF NOT EXISTS student_session_tokens (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    school_id UUID NOT NULL REFERENCES schools(id) ON DELETE CASCADE,
    session_id UUID NOT NULL REFERENCES student_access_sessions(id) ON DELETE CASCADE,
    student_id UUID NOT NULL REFERENCES students(id) ON DELETE CASCADE,
    token_hash CHAR(64) NOT NULL UNIQUE,
    token_hint VARCHAR(12) NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    redeemed_at TIMESTAMPTZ,
    last_used_at TIMESTAMPTZ,
    redeem_count INT NOT NULL DEFAULT 0,
    revoked_at TIMESTAMPTZ,
    revoked_by UUID REFERENCES users(id) ON DELETE SET NULL,
    revoke_reason VARCHAR(120),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_sst_active_per_student
    ON student_session_tokens (session_id, student_id)
    WHERE revoked_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_sst_school_session
    ON student_session_tokens (school_id, session_id);

CREATE INDEX IF NOT EXISTS idx_sst_school_student
    ON student_session_tokens (school_id, student_id);
