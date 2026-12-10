-- +goose Up
ALTER TABLE development_narratives ADD COLUMN IF NOT EXISTS status VARCHAR(30) NOT NULL DEFAULT 'generated';
UPDATE development_narratives SET status = 'manual' WHERE manually_edited = TRUE AND status = 'generated';
CREATE INDEX IF NOT EXISTS idx_development_narratives_status ON development_narratives(status);
-- +goose Down
DROP INDEX IF EXISTS idx_development_narratives_status;
ALTER TABLE development_narratives DROP COLUMN IF EXISTS status;
