-- Rollback Fase 4.2: Background Worker Jobs & Export Media Scopes

DROP TABLE IF EXISTS background_jobs;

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
