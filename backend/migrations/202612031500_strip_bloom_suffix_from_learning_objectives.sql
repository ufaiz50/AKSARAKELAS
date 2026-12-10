-- Idempotent data-cleanup migration: Strip trailing Bloom taxonomy suffixes
-- ((C2), (C3), (C6), (A3), (A4), (A5), (P2), (P3), (P5), etc.) from
-- `books.title` on `learning_objective` nodes under `foundation_element`,
-- and correct the missing closing parenthesis typo on B.2.5.3.
--
-- Safety guarantees:
--   - ONLY updates `books` rows with `node_type = 'learning_objective'` and
--     `category = 'foundation_element'`.
--   - Preserves semantic parentheticals such as `(Idul Adha, Idul Fitri,
--     Isra’ Mi’raj, Maulid Nabi)` on A.1.1.10 and B.1.1.10, and `(AB-AB)` on
--     A.3.2.4.
--   - Does NOT modify `sub_element` `(A)`/`(B)` or `element` `(STEAM)` rows.
--   - Does NOT modify `report_cards.snapshot`, `grades`,
--     `development_narratives`, `book_narrative_mappings`, or
--     `assessment_group_subjects`.
--   - Strictly idempotent: running a 2nd time updates 0 rows.

BEGIN;

UPDATE books
SET
    title = btrim(
        replace(
            regexp_replace(title, '\s*\([CAPcap][1-6]\)\s*$', ''),
            '(berdiri satu kaki, berjalan digaris lurus dengan baik.',
            '(berdiri satu kaki, berjalan digaris lurus) dengan baik.'
        )
    ),
    updated_at = NOW()
WHERE node_type = 'learning_objective'
  AND category = 'foundation_element'
  AND (
      title ~ '\s*\([CAPcap][1-6]\)\s*$'
      OR title LIKE '%(berdiri satu kaki, berjalan digaris lurus dengan baik.%'
  )
  AND title IS DISTINCT FROM btrim(
      replace(
          regexp_replace(title, '\s*\([CAPcap][1-6]\)\s*$', ''),
          '(berdiri satu kaki, berjalan digaris lurus dengan baik.',
          '(berdiri satu kaki, berjalan digaris lurus) dengan baik.'
      )
  );

COMMIT;
