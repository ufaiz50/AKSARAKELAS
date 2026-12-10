-- +goose Up
ALTER TABLE books ADD COLUMN IF NOT EXISTS code VARCHAR(50) NOT NULL DEFAULT '';
ALTER TABLE books ADD COLUMN IF NOT EXISTS category VARCHAR(40) NOT NULL DEFAULT 'foundation_element';
ALTER TABLE books ADD COLUMN IF NOT EXISTS node_type VARCHAR(30) NOT NULL DEFAULT 'subject';
ALTER TABLE books ADD COLUMN IF NOT EXISTS order_no INTEGER NOT NULL DEFAULT 0;
ALTER TABLE books ADD COLUMN IF NOT EXISTS semester INTEGER NOT NULL DEFAULT 0;
ALTER TABLE books ADD COLUMN IF NOT EXISTS phase VARCHAR(30) NOT NULL DEFAULT 'pondasi';
ALTER TABLE books ADD COLUMN IF NOT EXISTS report_visible BOOLEAN NOT NULL DEFAULT TRUE;
ALTER TABLE books ADD COLUMN IF NOT EXISTS narrative_template TEXT NOT NULL DEFAULT '';

CREATE INDEX IF NOT EXISTS idx_books_category ON books(category);
CREATE INDEX IF NOT EXISTS idx_books_node_type ON books(node_type);
CREATE INDEX IF NOT EXISTS idx_books_order_no ON books(order_no);
CREATE INDEX IF NOT EXISTS idx_books_semester ON books(semester);

ALTER TABLE books DROP CONSTRAINT IF EXISTS chk_books_category;
ALTER TABLE books ADD CONSTRAINT chk_books_category CHECK (category IN ('foundation_element','graduate_profile','kokurikuler','ppra','pai','local_content','extracurricular'));
ALTER TABLE books DROP CONSTRAINT IF EXISTS chk_books_node_type;
ALTER TABLE books ADD CONSTRAINT chk_books_node_type CHECK (node_type IN ('subject','element','learning_outcome','learning_objective','indicator','program'));
ALTER TABLE books DROP CONSTRAINT IF EXISTS chk_books_semester;
ALTER TABLE books ADD CONSTRAINT chk_books_semester CHECK (semester BETWEEN 0 AND 2);

-- +goose Down
ALTER TABLE books DROP CONSTRAINT IF EXISTS chk_books_semester;
ALTER TABLE books DROP CONSTRAINT IF EXISTS chk_books_node_type;
ALTER TABLE books DROP CONSTRAINT IF EXISTS chk_books_category;
DROP INDEX IF EXISTS idx_books_semester;
DROP INDEX IF EXISTS idx_books_order_no;
DROP INDEX IF EXISTS idx_books_node_type;
DROP INDEX IF EXISTS idx_books_category;
ALTER TABLE books DROP COLUMN IF EXISTS narrative_template;
ALTER TABLE books DROP COLUMN IF EXISTS report_visible;
ALTER TABLE books DROP COLUMN IF EXISTS phase;
ALTER TABLE books DROP COLUMN IF EXISTS semester;
ALTER TABLE books DROP COLUMN IF EXISTS order_no;
ALTER TABLE books DROP COLUMN IF EXISTS node_type;
ALTER TABLE books DROP COLUMN IF EXISTS category;
ALTER TABLE books DROP COLUMN IF EXISTS code;
