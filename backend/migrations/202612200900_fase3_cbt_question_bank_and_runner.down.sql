-- Rollback Fase 3.1: Bank Soal & Mesin CBT / Kuis / UAS

DROP TABLE IF EXISTS cbt_attempt_answers;
DROP TABLE IF EXISTS cbt_attempts;
DROP TABLE IF EXISTS cbt_exam_questions;
DROP TABLE IF EXISTS cbt_exams;
DROP TABLE IF EXISTS cbt_questions;

DO $$
BEGIN
    IF to_regclass('media_objects') IS NOT NULL THEN
        ALTER TABLE media_objects DROP CONSTRAINT IF EXISTS chk_media_objects_scope;
    END IF;
END $$;
