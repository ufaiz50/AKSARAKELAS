# Phase 1 blocker status

- Finalize-ready role guard: tested middleware policy for `guru` denial and admin/super_admin acceptance. This is not a full router-auth integration test.
- Nullable curriculum template ownership: model test verifies global (`SchoolID == nil`) and school-owned representation.
- Numeric interval validation: unit test checks model shape and reversed bounds. It does not prove PostgreSQL exclusion semantics.
- Database-required test gap: execute migration against PostgreSQL and verify overlapping inclusive ranges fail while disjoint ranges pass, including concurrent inserts. No database or migration run performed per task scope.
- Migration uses `idx_curriculum_template_version`, matching sole in-repository historical reference. Source schema/migration defining exact deployed index definition was not present. `DROP INDEX IF EXISTS` is safe if absent, and replacement preserves global uniqueness and allows school-specific duplicates. No backfill/remap performed.
- Audit failure atomicity remains unresolved. Handler mutation and audit write do not share transaction; failure can leave mutation committed while returning 500. Fix needs transaction support across repository/database abstraction. Do not claim atomic audit guarantee.
