-- Fase 2.4: Per-Session Attendance & E-Raport Sync
-- Idempotent PostgreSQL migration.

CREATE TABLE IF NOT EXISTS lms_attendance_sessions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    school_id UUID NOT NULL REFERENCES schools(id) ON DELETE CASCADE,
    academic_year_id UUID NOT NULL REFERENCES academic_years(id) ON DELETE RESTRICT,
    semester_id UUID NOT NULL REFERENCES semesters(id) ON DELETE RESTRICT,
    class_id UUID NOT NULL REFERENCES classes(id) ON DELETE CASCADE,
    teaching_assignment_id UUID REFERENCES teaching_assignments(id) ON DELETE CASCADE,
    scope VARCHAR(24) NOT NULL,
    session_date DATE NOT NULL,
    meeting_no INT NOT NULL DEFAULT 1,
    topic VARCHAR(255),
    recorded_by UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMPTZ,
    CONSTRAINT chk_lms_att_sessions_scope CHECK (scope IN ('homeroom_daily', 'subject_session')),
    CONSTRAINT chk_lms_att_sessions_scope_ta CHECK (
        (scope = 'homeroom_daily' AND teaching_assignment_id IS NULL) OR
        (scope = 'subject_session' AND teaching_assignment_id IS NOT NULL)
    ),
    CONSTRAINT chk_lms_att_sessions_meeting_no CHECK (meeting_no >= 1)
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_lms_att_homeroom_daily
    ON lms_attendance_sessions (school_id, class_id, session_date)
    WHERE scope = 'homeroom_daily' AND deleted_at IS NULL;

CREATE UNIQUE INDEX IF NOT EXISTS uq_lms_att_subject_session
    ON lms_attendance_sessions (school_id, teaching_assignment_id, session_date, meeting_no)
    WHERE scope = 'subject_session' AND deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_lms_att_sessions_school_class_date
    ON lms_attendance_sessions (school_id, class_id, scope, session_date);

CREATE INDEX IF NOT EXISTS idx_lms_att_sessions_school_ta_date
    ON lms_attendance_sessions (school_id, teaching_assignment_id, session_date);

CREATE INDEX IF NOT EXISTS idx_lms_att_sessions_deleted_at
    ON lms_attendance_sessions (deleted_at);

CREATE TABLE IF NOT EXISTS lms_attendance_records (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    school_id UUID NOT NULL REFERENCES schools(id) ON DELETE CASCADE,
    attendance_session_id UUID NOT NULL REFERENCES lms_attendance_sessions(id) ON DELETE CASCADE,
    student_id UUID NOT NULL REFERENCES students(id) ON DELETE CASCADE,
    status VARCHAR(16) NOT NULL,
    notes TEXT,
    recorded_by UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_lms_att_records_status CHECK (status IN ('hadir', 'sakit', 'izin', 'alfa'))
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_lms_att_record_session_student
    ON lms_attendance_records (attendance_session_id, student_id);

CREATE INDEX IF NOT EXISTS idx_lms_att_records_school_student
    ON lms_attendance_records (school_id, student_id);
