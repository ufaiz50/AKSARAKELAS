-- Safe no-op rollback:
-- The up migration only stripped internal trailing Bloom taxonomy tags
-- ((C#)/(A#)/(P#)) from foundation_element learning_objective titles in `books`
-- and closed the missing parenthesis in B.2.5.3.
-- No schema changes, grades, narratives, or report_cards.snapshot records were
-- modified; restoring internal taxonomy annotations is intentionally a no-op.
SELECT 1;
