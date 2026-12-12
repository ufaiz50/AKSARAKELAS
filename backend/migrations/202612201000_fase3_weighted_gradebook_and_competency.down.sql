-- Rollback Fase 3.2: Buku Nilai Berbobot & Deskripsi Capaian Kompetensi

DROP TABLE IF EXISTS subject_final_grades;
DROP TABLE IF EXISTS gradebook_scores;
DROP TABLE IF EXISTS gradebook_columns;
DROP TABLE IF EXISTS gradebook_weight_configs;

DROP INDEX IF EXISTS idx_lms_assignments_school_ta_cat;

DO $$
BEGIN
    IF to_regclass('lms_assignments') IS NOT NULL THEN
        ALTER TABLE lms_assignments DROP CONSTRAINT IF EXISTS chk_lms_assignments_category;
        ALTER TABLE lms_assignments DROP COLUMN IF EXISTS learning_objective_id;
        ALTER TABLE lms_assignments DROP COLUMN IF EXISTS assessment_category;
    END IF;
END $$;
