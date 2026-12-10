-- Fase 1.2: RBAC 7 Roles, Global Username Uniqueness, students.user_id, and parent_student_links
-- Idempotent PostgreSQL migration.

-- 1. Migrate legacy 'guru' role -> 'wali_kelas' (if homeroom of an active class) else 'guru_mapel'
UPDATE users u
SET role = CASE
    WHEN EXISTS (
        SELECT 1
        FROM classes c
        WHERE c.homeroom_teacher_id = u.id
          AND c.deleted_at IS NULL
    ) THEN 'wali_kelas'
    ELSE 'guru_mapel'
END
WHERE u.role = 'guru';

ALTER TABLE users ALTER COLUMN role SET DEFAULT 'guru_mapel';

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_users_role_7') THEN
        ALTER TABLE users
            ADD CONSTRAINT chk_users_role_7
            CHECK (role IN ('super_admin', 'admin', 'kepsek', 'wali_kelas', 'guru_mapel', 'siswa', 'orang_tua'));
    END IF;
END $$;

-- 2. Deduplicate colliding non-deleted LOWER(username) deterministically before global unique index
WITH ranked AS (
    SELECT
        id,
        username,
        ROW_NUMBER() OVER (PARTITION BY LOWER(username) ORDER BY created_at ASC, id ASC) AS rn
    FROM users
    WHERE deleted_at IS NULL
)
UPDATE users u
SET username = LEFT(u.username, 38) || '_' || r.rn::text || '_' || SUBSTR(REPLACE(u.id::text, '-', ''), 1, 4)
FROM ranked r
WHERE u.id = r.id
  AND r.rn > 1;

-- Drop legacy per-school unique index on users(username, school_id)
ALTER TABLE users DROP CONSTRAINT IF EXISTS idx_username_school;
DROP INDEX IF EXISTS idx_username_school;

-- Drop case-sensitive uq_users_username_global if previously created without LOWER(username)
DO $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM pg_index i
        JOIN pg_class ci ON ci.oid = i.indexrelid
        JOIN pg_class t ON t.oid = i.indrelid
        WHERE t.relname = 'users'
          AND ci.relname = 'uq_users_username_global'
          AND LOWER(pg_get_indexdef(i.indexrelid)) NOT LIKE '%lower(%'
    ) THEN
        DROP INDEX IF EXISTS uq_users_username_global;
    END IF;
END $$;

CREATE UNIQUE INDEX IF NOT EXISTS uq_users_username_global
    ON users (LOWER(username))
    WHERE deleted_at IS NULL;

-- 3. students.user_id + indexes
ALTER TABLE students ADD COLUMN IF NOT EXISTS user_id UUID;

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_students_user') THEN
        ALTER TABLE students
            ADD CONSTRAINT fk_students_user
            FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE SET NULL;
    END IF;
END $$;

CREATE UNIQUE INDEX IF NOT EXISTS uq_students_user_id
    ON students (user_id)
    WHERE user_id IS NOT NULL AND deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_students_school_nisn
    ON students (school_id, nisn)
    WHERE nisn IS NOT NULL AND nisn <> '' AND deleted_at IS NULL;

-- 4. parent_student_links table
CREATE TABLE IF NOT EXISTS parent_student_links (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    school_id UUID NOT NULL REFERENCES schools(id) ON DELETE CASCADE,
    parent_user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    student_id UUID NOT NULL REFERENCES students(id) ON DELETE CASCADE,
    relationship VARCHAR(20) NOT NULL,
    is_primary BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMPTZ,
    CONSTRAINT chk_parent_student_links_relationship CHECK (relationship IN ('ayah', 'ibu', 'wali'))
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_parent_student_link
    ON parent_student_links (school_id, parent_user_id, student_id)
    WHERE deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_parent_student_links_parent
    ON parent_student_links (school_id, parent_user_id);

CREATE INDEX IF NOT EXISTS idx_parent_student_links_student
    ON parent_student_links (school_id, student_id);

CREATE INDEX IF NOT EXISTS idx_parent_student_links_deleted_at
    ON parent_student_links (deleted_at);
