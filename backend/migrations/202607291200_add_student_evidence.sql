-- +goose Up
CREATE TABLE IF NOT EXISTS student_evidences (
  id UUID PRIMARY KEY, school_id UUID REFERENCES schools(id), enrollment_id UUID REFERENCES student_enrollments(id),
  student_id UUID NOT NULL REFERENCES students(id), book_id UUID NOT NULL REFERENCES books(id),
  semester INTEGER NOT NULL, academic_year VARCHAR(20) NOT NULL,
  file_path TEXT NOT NULL, file_url TEXT NOT NULL, original_name VARCHAR(255), mime_type VARCHAR(80) NOT NULL,
  file_size BIGINT NOT NULL DEFAULT 0, caption TEXT NOT NULL DEFAULT '', activity_date DATE,
  display_order INTEGER NOT NULL DEFAULT 1, created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(), updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  CONSTRAINT chk_student_evidence_order CHECK(display_order BETWEEN 1 AND 3)
);
CREATE INDEX IF NOT EXISTS idx_student_evidence_scope ON student_evidences(school_id,student_id,book_id,academic_year,semester);
CREATE UNIQUE INDEX IF NOT EXISTS uq_student_evidence_slot ON student_evidences(school_id,student_id,book_id,academic_year,semester,display_order);

-- +goose Down
DROP TABLE IF EXISTS student_evidences;
