-- Fase 4.2: Background Worker Jobs (Bulk Report ZIP & Leger Excel Export) + Export Media Scopes
-- Idempotent PostgreSQL 16 migration.

CREATE TABLE IF NOT EXISTS background_jobs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    school_id UUID NOT NULL REFERENCES schools(id) ON DELETE CASCADE,
    created_by_user_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    job_type VARCHAR(40) NOT NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'queued',
    progress SMALLINT NOT NULL DEFAULT 0,
    payload_json JSONB NOT NULL,
    result_media_id UUID NULL REFERENCES media_objects(id) ON DELETE SET NULL,
    result_meta_json JSONB NULL,
    error_message TEXT NOT NULL DEFAULT '',
    attempts SMALLINT NOT NULL DEFAULT 0,
    max_attempts SMALLINT NOT NULL DEFAULT 2,
    started_at TIMESTAMPTZ,
    finished_at TIMESTAMPTZ,
    expires_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_background_jobs_type CHECK (job_type IN ('report_zip_export', 'leger_excel_export')),
    CONSTRAINT chk_background_jobs_status CHECK (status IN ('queued', 'running', 'completed', 'failed', 'canceled')),
    CONSTRAINT chk_background_jobs_progress CHECK (progress >= 0 AND progress <= 100),
    CONSTRAINT chk_background_jobs_max_attempts CHECK (max_attempts >= 1 AND max_attempts <= 5)
);

CREATE INDEX IF NOT EXISTS idx_bg_jobs_worker_queue
    ON background_jobs (status, created_at ASC)
    WHERE status IN ('queued', 'running');

CREATE INDEX IF NOT EXISTS idx_bg_jobs_school_creator
    ON background_jobs (school_id, created_by_user_id, created_at DESC);

CREATE INDEX IF NOT EXISTS idx_bg_jobs_school_type
    ON background_jobs (school_id, job_type, created_at DESC);

-- Extend media_objects scope constraint to permit system-generated export artifacts.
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
                'cbt_question_media',
                'report_export',
                'leger_export'
            )
        );
    END IF;
END $$;
