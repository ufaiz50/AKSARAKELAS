-- Fase 1.1: Multi-Jenjang (SD/SMP/SMA), Fase A-F classes, Subject Groups, and Audit Log IP Address
-- Idempotent PostgreSQL migration.

-- 1. schools.jenjang + backfill from unit_type
ALTER TABLE schools ADD COLUMN IF NOT EXISTS jenjang VARCHAR(10);

UPDATE schools
SET jenjang = UPPER(TRIM(unit_type))
WHERE jenjang IS NULL
  AND UPPER(TRIM(COALESCE(unit_type, ''))) IN ('SD', 'SMP', 'SMA');

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_schools_jenjang') THEN
        ALTER TABLE schools
            ADD CONSTRAINT chk_schools_jenjang
            CHECK (jenjang IS NULL OR jenjang IN ('SD', 'SMP', 'SMA'));
    END IF;
END $$;

CREATE INDEX IF NOT EXISTS idx_schools_jenjang ON schools (jenjang);

-- 2. classes: grade_level, fase, jurusan, academic_year_id, capacity
ALTER TABLE classes ADD COLUMN IF NOT EXISTS grade_level SMALLINT;
ALTER TABLE classes ADD COLUMN IF NOT EXISTS fase VARCHAR(10);
ALTER TABLE classes ADD COLUMN IF NOT EXISTS jurusan VARCHAR(50);
ALTER TABLE classes ADD COLUMN IF NOT EXISTS academic_year_id UUID;
ALTER TABLE classes ADD COLUMN IF NOT EXISTS capacity SMALLINT;

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_classes_grade_level') THEN
        ALTER TABLE classes
            ADD CONSTRAINT chk_classes_grade_level
            CHECK (grade_level IS NULL OR (grade_level >= 1 AND grade_level <= 12));
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_classes_fase') THEN
        ALTER TABLE classes
            ADD CONSTRAINT chk_classes_fase
            CHECK (fase IS NULL OR fase IN ('A', 'B', 'C', 'D', 'E', 'F'));
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_classes_capacity') THEN
        ALTER TABLE classes
            ADD CONSTRAINT chk_classes_capacity
            CHECK (capacity IS NULL OR capacity > 0);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_classes_academic_year') THEN
        ALTER TABLE classes
            ADD CONSTRAINT fk_classes_academic_year
            FOREIGN KEY (academic_year_id) REFERENCES academic_years(id) ON DELETE SET NULL;
    END IF;
END $$;

CREATE INDEX IF NOT EXISTS idx_classes_school_ay_grade
    ON classes (school_id, academic_year_id, grade_level);

-- 3. books: subject_group & jenjang
ALTER TABLE books ADD COLUMN IF NOT EXISTS subject_group VARCHAR(20) NOT NULL DEFAULT 'wajib';
ALTER TABLE books ADD COLUMN IF NOT EXISTS jenjang VARCHAR(10);

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_books_subject_group') THEN
        ALTER TABLE books
            ADD CONSTRAINT chk_books_subject_group
            CHECK (subject_group IN ('wajib', 'pilihan', 'muatan_lokal', 'kokurikuler', 'ekstrakurikuler', 'legacy'));
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_books_jenjang') THEN
        ALTER TABLE books
            ADD CONSTRAINT chk_books_jenjang
            CHECK (jenjang IS NULL OR jenjang IN ('SD', 'SMP', 'SMA'));
    END IF;
END $$;

CREATE INDEX IF NOT EXISTS idx_books_school_group_phase
    ON books (school_id, subject_group, phase);

-- 4. audit_logs.ip_address
ALTER TABLE audit_logs ADD COLUMN IF NOT EXISTS ip_address VARCHAR(64);
CREATE INDEX IF NOT EXISTS idx_audit_logs_ip_address ON audit_logs (ip_address);
