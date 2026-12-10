ALTER TABLE report_cards ADD COLUMN IF NOT EXISTS snapshot jsonb;
ALTER TABLE report_cards ADD COLUMN IF NOT EXISTS snapshot_hash varchar(64);
ALTER TABLE report_cards ADD COLUMN IF NOT EXISTS snapshot_version integer NOT NULL DEFAULT 1;
