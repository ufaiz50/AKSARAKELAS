-- +goose Up
CREATE TABLE IF NOT EXISTS student_health_examinations (
  id UUID PRIMARY KEY, school_id UUID REFERENCES schools(id), enrollment_id UUID REFERENCES student_enrollments(id),
  student_id UUID NOT NULL REFERENCES students(id), semester INTEGER NOT NULL, academic_year VARCHAR(20) NOT NULL,
  period INTEGER NOT NULL, examination_date DATE,
  nutrition_status INTEGER NOT NULL DEFAULT 0, hair_head INTEGER NOT NULL DEFAULT 0,
  vision_eyes INTEGER NOT NULL DEFAULT 0, hearing_ears INTEGER NOT NULL DEFAULT 0, nose INTEGER NOT NULL DEFAULT 0,
  mouth_teeth INTEGER NOT NULL DEFAULT 0, skin INTEGER NOT NULL DEFAULT 0, nails INTEGER NOT NULL DEFAULT 0,
  body_hygiene INTEGER NOT NULL DEFAULT 0, clothing_hygiene INTEGER NOT NULL DEFAULT 0,
  weight_kg DECIMAL(6,2), height_cm DECIMAL(6,2), head_circumference DECIMAL(6,2), notes TEXT NOT NULL DEFAULT '',
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(), updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  CONSTRAINT uq_student_health_scope UNIQUE(school_id,student_id,academic_year,semester,period),
  CONSTRAINT chk_student_health_period CHECK(period BETWEEN 1 AND 4),
  CONSTRAINT chk_student_health_ratings CHECK(nutrition_status BETWEEN 0 AND 3 AND hair_head BETWEEN 0 AND 3 AND vision_eyes BETWEEN 0 AND 3 AND hearing_ears BETWEEN 0 AND 3 AND nose BETWEEN 0 AND 3 AND mouth_teeth BETWEEN 0 AND 3 AND skin BETWEEN 0 AND 3 AND nails BETWEEN 0 AND 3 AND body_hygiene BETWEEN 0 AND 3 AND clothing_hygiene BETWEEN 0 AND 3)
);
CREATE INDEX IF NOT EXISTS idx_student_health_enrollment ON student_health_examinations(enrollment_id);

-- +goose Down
DROP TABLE IF EXISTS student_health_examinations;
