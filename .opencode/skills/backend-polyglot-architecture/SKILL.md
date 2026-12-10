---
name: backend-polyglot-architecture
description: Guidelines and standards for polyglot backend engineering across Go, TypeScript/Node.js, Python, PHP, and Java/Kotlin.
---
# Polyglot Backend Architecture & Framework Guidelines

When designing and implementing backend services, choose or adapt to the project's selected ecosystem while adhering to clean architecture and domain-driven design principles:

## 1. Supported Ecosystems & Best Practices

### A. Go (Golang)
- **Frameworks**: Gin, Chi, Fiber, Echo.
- **ORM / Query Builders**: GORM, sqlx, pgx/v5, ent.
- **Key Practices**: 
  - Explicit error handling: never ignore errors with `_`.
  - Context propagation: pass `ctx context.Context` to all database, HTTP, and async operations.
  - Connection pooling: explicitly configure `SetMaxOpenConns`, `SetMaxIdleConns`, and `SetConnMaxLifetime`.

### B. TypeScript & Node.js / Bun / Deno
- **Frameworks**: NestJS (enterprise modular), Fastify (high throughput), Express.js.
- **ORM / Query Builders**: Prisma, Drizzle ORM, TypeORM, Kysely.
- **Key Practices**:
  - Strict type safety with runtime validation (Zod, class-validator, Valibot).
  - Use `async/await` with centralized exception filters.
  - Avoid blocking the Event Loop with heavy computations (use Worker Threads or background tasks).

### C. Python
- **Frameworks**: FastAPI (modern asynchronous APIs), Django (batteries-included), Flask.
- **ORM / Query Builders**: SQLAlchemy 2.0 (async), Tortoise ORM, Django ORM.
- **Key Practices**:
  - Type hints with Pydantic v2 schemas for all requests and responses.
  - Asynchronous handlers (`async def`) when executing I/O bound queries.
  - Celery or RQ with Redis/RabbitMQ for long-running batch jobs (e.g., bulk report card PDF generation).

### D. PHP
- **Framework**: Laravel 11+.
- **ORM**: Eloquent ORM.
- **Key Practices**: Form Requests for validation, API Resources for transformations, Queued Jobs for PDF exports.

### E. Java / Kotlin
- **Framework**: Spring Boot 3+ (Spring Web / Spring WebFlux).
- **Persistence**: Spring Data JPA / Hibernate, jOOQ.
- **Key Practices**: Layered architecture (Controller -> Service -> Repository), DTO records, MapStruct.

---

## 2. Universal Backend Principles (Language Agnostic)
1. **API First**: Design request/response schemas before writing logic. Document with OpenAPI 3.1.
2. **Clean Separation of Concerns**: Keep HTTP transport logic (controllers/handlers) strictly separated from business domain rules (services) and data access (repositories).
3. **Idempotency**: Critical mutations (e.g. bulk grading, report card finalization) must accept an `Idempotency-Key` or be inherently idempotent.
4. **Structured Logging**: Use JSON structured logs with correlation IDs (`trace_id`, `request_id`) across all calls.
