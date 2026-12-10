-- +goose Up
ALTER TABLE assessment_types ADD COLUMN IF NOT EXISTS min_score NUMERIC;
ALTER TABLE assessment_types ADD COLUMN IF NOT EXISTS max_score NUMERIC;
-- +goose Down
ALTER TABLE assessment_types DROP COLUMN IF EXISTS max_score;
ALTER TABLE assessment_types DROP COLUMN IF EXISTS min_score;
