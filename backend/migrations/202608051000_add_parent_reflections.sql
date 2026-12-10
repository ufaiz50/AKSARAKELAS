CREATE TABLE IF NOT EXISTS parent_reflections (
  id uuid PRIMARY KEY,
  school_id uuid,
  enrollment_id uuid,
  student_id uuid NOT NULL,
  semester integer NOT NULL,
  academic_year varchar(20) NOT NULL,
  reflection text,
  status varchar(20) NOT NULL DEFAULT 'draft',
  confirmed_at timestamptz,
  history_json text,
  created_at timestamptz,
  updated_at timestamptz
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_parent_reflection_term_student_school
ON parent_reflections (school_id, student_id, semester, academic_year);

CREATE INDEX IF NOT EXISTS idx_parent_reflections_enrollment_id ON parent_reflections (enrollment_id);
CREATE INDEX IF NOT EXISTS idx_parent_reflections_status ON parent_reflections (status);
