CREATE TABLE IF NOT EXISTS audit_logs (
  id uuid PRIMARY KEY,
  school_id uuid,
  actor varchar(120),
  action varchar(80) NOT NULL,
  entity_type varchar(80) NOT NULL,
  entity_id uuid,
  student_id uuid,
  semester integer,
  academic_year varchar(20),
  reason text,
  before_json text,
  after_json text,
  created_at timestamptz
);

CREATE INDEX IF NOT EXISTS idx_audit_logs_school_id ON audit_logs (school_id);
CREATE INDEX IF NOT EXISTS idx_audit_logs_actor ON audit_logs (actor);
CREATE INDEX IF NOT EXISTS idx_audit_logs_action ON audit_logs (action);
CREATE INDEX IF NOT EXISTS idx_audit_logs_entity_type ON audit_logs (entity_type);
CREATE INDEX IF NOT EXISTS idx_audit_logs_entity_id ON audit_logs (entity_id);
CREATE INDEX IF NOT EXISTS idx_audit_logs_student_id ON audit_logs (student_id);
CREATE INDEX IF NOT EXISTS idx_audit_logs_term ON audit_logs (academic_year, semester);
CREATE INDEX IF NOT EXISTS idx_audit_logs_created_at ON audit_logs (created_at);
