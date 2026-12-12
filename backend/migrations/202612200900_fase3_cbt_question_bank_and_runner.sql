-- Fase 3.1: Bank Soal & Mesin CBT / Kuis / UAS
-- Idempotent PostgreSQL 16 migration.

CREATE TABLE IF NOT EXISTS cbt_questions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    school_id UUID NOT NULL REFERENCES schools(id) ON DELETE CASCADE,
    subject_id UUID NOT NULL REFERENCES books(id) ON DELETE RESTRICT,
    learning_objective_id UUID REFERENCES books(id) ON DELETE SET NULL,
    author_user_id UUID REFERENCES users(id) ON DELETE SET NULL,
    question_type VARCHAR(24) NOT NULL,
    stem_html TEXT NOT NULL,
    media_object_id UUID REFERENCES media_objects(id) ON DELETE SET NULL,
    options_json JSONB,
    answer_key_json JSONB,
    explanation_html TEXT,
    difficulty VARCHAR(16) NOT NULL DEFAULT 'medium',
    default_points NUMERIC(6,2) NOT NULL DEFAULT 1.00,
    is_shared_school BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMPTZ,
    CONSTRAINT chk_cbt_questions_type CHECK (question_type IN ('mcq_single', 'mcq_multi', 'true_false', 'short_answer', 'essay')),
    CONSTRAINT chk_cbt_questions_difficulty CHECK (difficulty IN ('easy', 'medium', 'hard')),
    CONSTRAINT chk_cbt_questions_default_points CHECK (default_points > 0)
);

CREATE INDEX IF NOT EXISTS idx_cbt_questions_school_subject
    ON cbt_questions (school_id, subject_id, question_type);

CREATE INDEX IF NOT EXISTS idx_cbt_questions_school_lo
    ON cbt_questions (school_id, learning_objective_id);

CREATE INDEX IF NOT EXISTS idx_cbt_questions_school_author
    ON cbt_questions (school_id, author_user_id);

CREATE INDEX IF NOT EXISTS idx_cbt_questions_deleted_at
    ON cbt_questions (deleted_at);

CREATE TABLE IF NOT EXISTS cbt_exams (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    school_id UUID NOT NULL REFERENCES schools(id) ON DELETE CASCADE,
    teaching_assignment_id UUID NOT NULL REFERENCES teaching_assignments(id) ON DELETE CASCADE,
    title VARCHAR(255) NOT NULL,
    instructions_html TEXT,
    assessment_category VARCHAR(24) NOT NULL DEFAULT 'formatif',
    duration_minutes INT NOT NULL DEFAULT 60,
    opens_at TIMESTAMPTZ NOT NULL,
    closes_at TIMESTAMPTZ NOT NULL,
    grace_seconds INT NOT NULL DEFAULT 15,
    shuffle_questions BOOLEAN NOT NULL DEFAULT TRUE,
    shuffle_options BOOLEAN NOT NULL DEFAULT TRUE,
    max_attempts INT NOT NULL DEFAULT 1,
    require_session_token BOOLEAN NOT NULL DEFAULT FALSE,
    show_result_mode VARCHAR(24) NOT NULL DEFAULT 'after_close',
    show_correct_answers BOOLEAN NOT NULL DEFAULT FALSE,
    status VARCHAR(20) NOT NULL DEFAULT 'draft',
    created_by UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMPTZ,
    CONSTRAINT chk_cbt_exams_category CHECK (assessment_category IN ('formatif', 'sumatif', 'sas_sat')),
    CONSTRAINT chk_cbt_exams_duration CHECK (duration_minutes >= 1 AND duration_minutes <= 360),
    CONSTRAINT chk_cbt_exams_time_range CHECK (closes_at > opens_at),
    CONSTRAINT chk_cbt_exams_grace CHECK (grace_seconds >= 0 AND grace_seconds <= 120),
    CONSTRAINT chk_cbt_exams_max_attempts CHECK (max_attempts >= 1 AND max_attempts <= 5),
    CONSTRAINT chk_cbt_exams_show_result_mode CHECK (show_result_mode IN ('never', 'after_submit', 'after_close')),
    CONSTRAINT chk_cbt_exams_status CHECK (status IN ('draft', 'published', 'closed'))
);

CREATE INDEX IF NOT EXISTS idx_cbt_exams_school_ta_status
    ON cbt_exams (school_id, teaching_assignment_id, status, opens_at);

CREATE INDEX IF NOT EXISTS idx_cbt_exams_deleted_at
    ON cbt_exams (deleted_at);

CREATE TABLE IF NOT EXISTS cbt_exam_questions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    school_id UUID NOT NULL REFERENCES schools(id) ON DELETE CASCADE,
    exam_id UUID NOT NULL REFERENCES cbt_exams(id) ON DELETE CASCADE,
    question_id UUID NOT NULL REFERENCES cbt_questions(id) ON DELETE RESTRICT,
    learning_objective_id UUID REFERENCES books(id) ON DELETE SET NULL,
    sort_order INT NOT NULL DEFAULT 0,
    points NUMERIC(6,2) NOT NULL DEFAULT 1.00,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_cbt_exam_questions_points CHECK (points > 0)
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_cbt_exam_questions_item
    ON cbt_exam_questions (exam_id, question_id);

CREATE INDEX IF NOT EXISTS idx_cbt_exam_questions_school_exam
    ON cbt_exam_questions (school_id, exam_id, sort_order);

CREATE INDEX IF NOT EXISTS idx_cbt_exam_questions_school_question
    ON cbt_exam_questions (school_id, question_id);

CREATE TABLE IF NOT EXISTS cbt_attempts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    school_id UUID NOT NULL REFERENCES schools(id) ON DELETE CASCADE,
    exam_id UUID NOT NULL REFERENCES cbt_exams(id) ON DELETE CASCADE,
    student_id UUID NOT NULL REFERENCES students(id) ON DELETE CASCADE,
    session_id UUID REFERENCES student_access_sessions(id) ON DELETE SET NULL,
    attempt_no INT NOT NULL DEFAULT 1,
    seed BIGINT NOT NULL,
    question_order_json JSONB NOT NULL,
    status VARCHAR(24) NOT NULL DEFAULT 'in_progress',
    started_at TIMESTAMPTZ NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    submitted_at TIMESTAMPTZ,
    auto_score NUMERIC(8,2) NOT NULL DEFAULT 0.00,
    manual_score NUMERIC(8,2) NOT NULL DEFAULT 0.00,
    max_score NUMERIC(8,2) NOT NULL DEFAULT 0.00,
    final_score NUMERIC(6,2),
    needs_essay_grading BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_cbt_attempts_attempt_no CHECK (attempt_no >= 1),
    CONSTRAINT chk_cbt_attempts_status CHECK (status IN ('in_progress', 'submitted', 'auto_submitted', 'graded')),
    CONSTRAINT chk_cbt_attempts_final_score CHECK (final_score IS NULL OR (final_score >= 0 AND final_score <= 100))
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_cbt_attempts_exam_student_no
    ON cbt_attempts (exam_id, student_id, attempt_no);

CREATE INDEX IF NOT EXISTS idx_cbt_attempts_school_exam_status
    ON cbt_attempts (school_id, exam_id, status);

CREATE INDEX IF NOT EXISTS idx_cbt_attempts_school_student
    ON cbt_attempts (school_id, student_id);

CREATE INDEX IF NOT EXISTS idx_cbt_attempts_in_progress_expiry
    ON cbt_attempts (status, expires_at)
    WHERE status = 'in_progress';

CREATE TABLE IF NOT EXISTS cbt_attempt_answers (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    school_id UUID NOT NULL REFERENCES schools(id) ON DELETE CASCADE,
    attempt_id UUID NOT NULL REFERENCES cbt_attempts(id) ON DELETE CASCADE,
    exam_question_id UUID NOT NULL REFERENCES cbt_exam_questions(id) ON DELETE CASCADE,
    question_id UUID NOT NULL REFERENCES cbt_questions(id) ON DELETE RESTRICT,
    answer_json JSONB,
    client_seq BIGINT NOT NULL DEFAULT 0,
    is_flagged BOOLEAN NOT NULL DEFAULT FALSE,
    is_correct BOOLEAN,
    points_awarded NUMERIC(6,2),
    grader_feedback TEXT,
    graded_by UUID REFERENCES users(id) ON DELETE SET NULL,
    graded_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_cbt_attempt_answers_client_seq CHECK (client_seq >= 0),
    CONSTRAINT chk_cbt_attempt_answers_points CHECK (points_awarded IS NULL OR points_awarded >= 0)
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_cbt_attempt_answers_item
    ON cbt_attempt_answers (attempt_id, exam_question_id);

CREATE INDEX IF NOT EXISTS idx_cbt_attempt_answers_school_attempt
    ON cbt_attempt_answers (school_id, attempt_id);

-- Update media_objects scope check constraint to include cbt_question_media.
DO $$
BEGIN
    IF to_regclass('media_objects') IS NOT NULL THEN
        ALTER TABLE media_objects DROP CONSTRAINT IF EXISTS chk_media_objects_scope;
        ALTER TABLE media_objects ADD CONSTRAINT chk_media_objects_scope CHECK (
            scope IN (
                'school_logo',
                'school_stamp',
                'headmaster_sign',
                'cover_docx',
                'student_photo',
                'user_avatar',
                'evidence',
                'lms_material',
                'assignment_submission',
                'cbt_question_media'
            )
        );
    END IF;
END $$;
