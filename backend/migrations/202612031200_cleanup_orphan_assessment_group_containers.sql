-- Idempotent data-cleanup migration: Remove orphan container rows from
-- assessment_group_subjects.
--
-- Definition of an orphan container row:
--   1. Its book_id is a container (at least one child book exists in `books`
--      with parent_id = book_id).
--   2. Within the same assessment_group_id, there are ZERO assigned descendant
--      leaf books (books with 0 children in `books`) under that container.
--
-- Safety guarantees:
--   - NEVER touches the `grades` table (historical scores are preserved).
--   - NEVER deletes leaf books (including Level-1 leaves with parent_id IS NULL
--     and 0 children in `books`).
--   - NEVER deletes containers that have >= 1 assigned descendant leaf in the
--     same assessment_group_id.
--   - Fully idempotent: re-running deletes 0 rows.

WITH RECURSIVE
container_books AS (
    SELECT DISTINCT parent_id AS id
    FROM books
    WHERE parent_id IS NOT NULL
),
assigned_leaves AS (
    SELECT
        ags.assessment_group_id,
        b.school_id,
        b.id AS book_id,
        b.parent_id,
        ARRAY[b.id] AS path
    FROM assessment_group_subjects ags
    JOIN books b ON b.id = ags.book_id
    LEFT JOIN container_books cb ON cb.id = b.id
    WHERE cb.id IS NULL
),
valid_ancestors AS (
    SELECT
        assessment_group_id,
        school_id,
        book_id,
        parent_id,
        path
    FROM assigned_leaves
    UNION ALL
    SELECT
        va.assessment_group_id,
        p.school_id,
        p.id AS book_id,
        p.parent_id,
        va.path || p.id
    FROM valid_ancestors va
    JOIN books p
      ON p.id = va.parent_id
     AND (va.school_id IS NOT DISTINCT FROM p.school_id)
    WHERE va.parent_id IS NOT NULL
      AND NOT (p.id = ANY(va.path))
),
orphan_containers AS (
    SELECT ags.id
    FROM assessment_group_subjects ags
    JOIN container_books cb ON cb.id = ags.book_id
    WHERE NOT EXISTS (
        SELECT 1
        FROM valid_ancestors va
        WHERE va.assessment_group_id = ags.assessment_group_id
          AND va.book_id = ags.book_id
    )
)
DELETE FROM assessment_group_subjects
WHERE id IN (SELECT id FROM orphan_containers);
