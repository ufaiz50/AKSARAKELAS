-- Rollback Fase 1.1: Multi-Jenjang, Fase A-F classes, Subject Groups, and Audit Log IP Address

DROP INDEX IF EXISTS idx_audit_logs_ip_address;
ALTER TABLE audit_logs DROP COLUMN IF EXISTS ip_address;

DROP INDEX IF EXISTS idx_books_school_group_phase;
ALTER TABLE books DROP CONSTRAINT IF EXISTS chk_books_jenjang;
ALTER TABLE books DROP CONSTRAINT IF EXISTS chk_books_subject_group;
ALTER TABLE books DROP COLUMN IF EXISTS jenjang;
ALTER TABLE books DROP COLUMN IF EXISTS subject_group;

DROP INDEX IF EXISTS idx_classes_school_ay_grade;
ALTER TABLE classes DROP CONSTRAINT IF EXISTS fk_classes_academic_year;
ALTER TABLE classes DROP CONSTRAINT IF EXISTS chk_classes_capacity;
ALTER TABLE classes DROP CONSTRAINT IF EXISTS chk_classes_fase;
ALTER TABLE classes DROP CONSTRAINT IF EXISTS chk_classes_grade_level;
ALTER TABLE classes DROP COLUMN IF EXISTS capacity;
ALTER TABLE classes DROP COLUMN IF EXISTS academic_year_id;
ALTER TABLE classes DROP COLUMN IF EXISTS jurusan;
ALTER TABLE classes DROP COLUMN IF EXISTS fase;
ALTER TABLE classes DROP COLUMN IF EXISTS grade_level;

DROP INDEX IF EXISTS idx_schools_jenjang;
ALTER TABLE schools DROP CONSTRAINT IF EXISTS chk_schools_jenjang;
ALTER TABLE schools DROP COLUMN IF EXISTS jenjang;
