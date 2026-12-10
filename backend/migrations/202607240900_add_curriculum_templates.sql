-- +goose Up
CREATE TABLE IF NOT EXISTS curriculum_templates (
  id UUID PRIMARY KEY, code VARCHAR(80) NOT NULL, name VARCHAR(255) NOT NULL,
  version VARCHAR(40) NOT NULL, phase VARCHAR(30) NOT NULL, source VARCHAR(255),
  is_active BOOLEAN NOT NULL DEFAULT TRUE, published_at TIMESTAMPTZ,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(), updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  CONSTRAINT uq_curriculum_template_version UNIQUE(code, version)
);
CREATE TABLE IF NOT EXISTS curriculum_template_nodes (
  id UUID PRIMARY KEY, template_id UUID NOT NULL REFERENCES curriculum_templates(id) ON DELETE CASCADE,
  parent_id UUID REFERENCES curriculum_template_nodes(id) ON DELETE CASCADE, code VARCHAR(80) NOT NULL,
  title TEXT NOT NULL, category VARCHAR(40) NOT NULL, node_type VARCHAR(30) NOT NULL,
  order_no INTEGER NOT NULL DEFAULT 0, semester INTEGER NOT NULL DEFAULT 0, phase VARCHAR(30) NOT NULL,
  report_visible BOOLEAN NOT NULL DEFAULT TRUE, narrative_template TEXT NOT NULL DEFAULT '',
  source_sheet VARCHAR(100), created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(), updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE TABLE IF NOT EXISTS curriculum_applications (
  id UUID PRIMARY KEY, template_id UUID NOT NULL REFERENCES curriculum_templates(id),
  school_id UUID NOT NULL REFERENCES schools(id), class_id UUID REFERENCES classes(id),
  academic_year VARCHAR(20) NOT NULL, semester INTEGER NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
ALTER TABLE books ADD COLUMN IF NOT EXISTS class_id UUID;
ALTER TABLE books ADD COLUMN IF NOT EXISTS template_node_id UUID;
ALTER TABLE books ADD COLUMN IF NOT EXISTS application_id UUID;
CREATE INDEX IF NOT EXISTS idx_curriculum_nodes_template ON curriculum_template_nodes(template_id);
CREATE INDEX IF NOT EXISTS idx_curriculum_nodes_parent ON curriculum_template_nodes(parent_id);
CREATE INDEX IF NOT EXISTS idx_curriculum_applications_scope ON curriculum_applications(school_id, class_id, academic_year, semester);
CREATE INDEX IF NOT EXISTS idx_books_template_node ON books(template_node_id);
CREATE INDEX IF NOT EXISTS idx_books_application ON books(application_id);

-- +goose Down
DROP INDEX IF EXISTS idx_books_application;
DROP INDEX IF EXISTS idx_books_template_node;
ALTER TABLE books DROP COLUMN IF EXISTS application_id;
ALTER TABLE books DROP COLUMN IF EXISTS template_node_id;
ALTER TABLE books DROP COLUMN IF EXISTS class_id;
DROP TABLE IF EXISTS curriculum_applications;
DROP TABLE IF EXISTS curriculum_template_nodes;
DROP TABLE IF EXISTS curriculum_templates;
