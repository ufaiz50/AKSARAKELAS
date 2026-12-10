-- +goose Up
CREATE TABLE IF NOT EXISTS development_narratives (
  id UUID PRIMARY KEY, school_id UUID REFERENCES schools(id), enrollment_id UUID REFERENCES student_enrollments(id),
  student_id UUID NOT NULL REFERENCES students(id), book_id UUID NOT NULL REFERENCES books(id),
  semester INTEGER NOT NULL, academic_year VARCHAR(20) NOT NULL,
  generated_text TEXT NOT NULL DEFAULT '', final_text TEXT NOT NULL DEFAULT '', manually_edited BOOLEAN NOT NULL DEFAULT FALSE,
  source_hash VARCHAR(64) NOT NULL DEFAULT '', generated_at TIMESTAMPTZ,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(), updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  CONSTRAINT uq_development_narrative_scope UNIQUE(school_id, student_id, book_id, semester, academic_year)
);
CREATE INDEX IF NOT EXISTS idx_development_narratives_enrollment ON development_narratives(enrollment_id);

-- +goose Down
DROP TABLE IF EXISTS development_narratives;
