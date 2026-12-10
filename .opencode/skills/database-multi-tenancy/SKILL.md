---
name: database-multi-tenancy
description: Multi-tenant database architecture, schema migrations, tenant isolation, and query optimization for educational institutions.
---
# Database Multi-Tenancy & Query Optimization

Guidelines for architecting reliable, multi-tenant databases for SD–SMP–SMA schools (LMS + E-Raport):

## 1. Multi-Tenant Isolation Strategies
- **Row-Level Tenancy (Recommended for School SaaS)**:
  - Every table (except global system configs) includes a `school_id` foreign key.
  - Implement middleware/ORM hooks that automatically inject `school_id = ?` into all `SELECT`, `UPDATE`, and `DELETE` queries.
  - Create composite indexes on `(school_id, ...)` to ensure tenant queries are fast and index-backed.
- **Tenant Context Verification**:
  - Extract tenant identity from verified JWT claims or API keys.
  - Never trust client-provided tenant IDs in request bodies without validating against the authenticated user's assigned schools.

## 2. Idempotent Database Migrations
- All migration scripts (`.sql` or code migrations) must use `IF NOT EXISTS`, `IF EXISTS`, or transactional blocks.
- Every migration must have a tested reversal/down migration or safe recovery plan.
- Never perform destructive schema operations (e.g. dropping columns) in a single release without a deprecation window.

## 3. Query Performance & Concurrency
- Use `EXPLAIN ANALYZE` on complex queries (e.g., student grade aggregations, class attendance summaries).
- Prevent N+1 queries by using eager loading (`Preload` in GORM, `include` in Prisma, `selectinload` in SQLAlchemy).
- Enforce connection pool limits based on server resources.
- Use database transactions (`BEGIN ... COMMIT / ROLLBACK`) for multi-step mutations (e.g., locking a report card + creating a snapshot + logging audit trail).
