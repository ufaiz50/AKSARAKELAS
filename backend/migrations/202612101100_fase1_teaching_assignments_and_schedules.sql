-- Fase 1.3: teaching_assignments and class_schedules
-- Idempotent PostgreSQL migration.

CREATE TABLE IF NOT EXISTS teaching_assignments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    school_id UUID NOT NULL REFERENCES schools(id) ON DELETE CASCADE,
    academic_year_id UUID NOT NULL REFERENCES academic_years(id) ON DELETE RESTRICT,
    semester_id UUID NOT NULL REFERENCES semesters(id) ON DELETE RESTRICT,
    class_id UUID NOT NULL REFERENCES classes(id) ON DELETE CASCADE,
    subject_id UUID NOT NULL REFERENCES books(id) ON DELETE CASCADE,
    teacher_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_teaching_assignment_slot
    ON teaching_assignments (school_id, academic_year_id, semester_id, class_id, subject_id)
    WHERE deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_teaching_assignments_teacher
    ON teaching_assignments (school_id, teacher_id, is_active);

CREATE INDEX IF NOT EXISTS idx_teaching_assignments_class
    ON teaching_assignments (school_id, class_id, is_active);

CREATE INDEX IF NOT EXISTS idx_teaching_assignments_deleted_at
    ON teaching_assignments (deleted_at);

CREATE TABLE IF NOT EXISTS class_schedules (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    school_id UUID NOT NULL REFERENCES schools(id) ON DELETE CASCADE,
    academic_year_id UUID NOT NULL REFERENCES academic_years(id) ON DELETE RESTRICT,
    semester_id UUID NOT NULL REFERENCES semesters(id) ON DELETE RESTRICT,
    teaching_assignment_id UUID NOT NULL REFERENCES teaching_assignments(id) ON DELETE CASCADE,
    class_id UUID NOT NULL REFERENCES classes(id) ON DELETE CASCADE,
    teacher_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    day_of_week SMALLINT NOT NULL,
    start_time TIME NOT NULL,
    end_time TIME NOT NULL,
    room VARCHAR(60),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMPTZ,
    CONSTRAINT chk_class_schedules_day_of_week CHECK (day_of_week >= 1 AND day_of_week <= 7),
    CONSTRAINT chk_class_schedules_time_range CHECK (end_time > start_time)
);

CREATE INDEX IF NOT EXISTS idx_class_schedules_class_day
    ON class_schedules (school_id, academic_year_id, semester_id, class_id, day_of_week);

CREATE INDEX IF NOT EXISTS idx_class_schedules_teacher_day
    ON class_schedules (school_id, academic_year_id, semester_id, teacher_id, day_of_week);

CREATE INDEX IF NOT EXISTS idx_class_schedules_deleted_at
    ON class_schedules (deleted_at);
