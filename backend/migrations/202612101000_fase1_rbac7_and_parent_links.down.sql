-- Rollback Fase 1.2: RBAC 7 Roles, Global Username Uniqueness, students.user_id, and parent_student_links

DROP TABLE IF EXISTS parent_student_links;

DROP INDEX IF EXISTS idx_students_school_nisn;
DROP INDEX IF EXISTS uq_students_user_id;
ALTER TABLE students DROP CONSTRAINT IF EXISTS fk_students_user;
ALTER TABLE students DROP COLUMN IF EXISTS user_id;

DROP INDEX IF EXISTS uq_users_username_global;
CREATE UNIQUE INDEX IF NOT EXISTS idx_username_school
    ON users (username, school_id)
    WHERE deleted_at IS NULL;

ALTER TABLE users DROP CONSTRAINT IF EXISTS chk_users_role_7;
ALTER TABLE users ALTER COLUMN role SET DEFAULT 'guru';
UPDATE users SET role = 'guru' WHERE role IN ('wali_kelas', 'guru_mapel');
