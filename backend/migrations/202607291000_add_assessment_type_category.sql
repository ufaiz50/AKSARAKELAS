-- +goose Up
ALTER TABLE assessment_types ADD COLUMN IF NOT EXISTS category VARCHAR(40) NOT NULL DEFAULT '';
CREATE INDEX IF NOT EXISTS idx_assessment_types_category ON assessment_types(category);
UPDATE assessment_types SET category='foundation_element' WHERE name LIKE 'Tipe A%' AND category='';
UPDATE assessment_types SET category='graduate_profile' WHERE name LIKE 'Tipe B%' AND category='';

-- +goose Down
DROP INDEX IF EXISTS idx_assessment_types_category;
ALTER TABLE assessment_types DROP COLUMN IF EXISTS category;
