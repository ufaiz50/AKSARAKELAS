---
name: educational-infra-and-backups
description: Containerization, zero-downtime CI/CD pipelines, automated disaster recovery backups (pg_dump + object storage sync), and S3/MinIO media hosting for educational portals.
---
# Educational Infrastructure & Disaster Recovery Guidelines

School systems experience extreme spikes in traffic at the end of each semester (grading period) and must never lose student academic records. Follow these DevOps standards:

## 1. Containerization & Multi-Stage Builds
- **Backend (Go)**:
  - Multi-stage build compiling statically linked binaries (`CGO_ENABLED=0 GOOS=linux`).
  - Minimal scratch or alpine runtime image (< 35MB).
  - Non-root user execution (`USER appuser`).
- **Frontend (Next.js)**:
  - Output standalone mode (`output: "standalone"` in `next.config.ts`).
  - Multi-stage Dockerfile keeping production image size under 180MB.

## 2. Automated Disaster Recovery & Backups
- **PostgreSQL Database**:
  - Daily automated cron backups via `pg_dump -Fc` (compressed custom format).
  - Retention policy: 7 daily, 4 weekly, 12 monthly snapshots.
  - Off-site synchronization to encrypted S3 / MinIO storage.
  - Automated weekly restore test script verifying backup file integrity.
- **LMS Files, Student Media & Photos**:
  - S3 / Cloudflare R2 / MinIO private bucket with versioning enabled (assignments, materials, report PDFs).
  - Daily incremental synchronization to cold backup storage.

## 3. High-Load Readiness (End-of-Term Spikes)
- Nginx / Caddy reverse proxy caching static assets with Gzip / Brotli compression.
- Container healthchecks on `/health` endpoint for auto-restarting stalled processes.
- Resource limits (CPU and memory requests/limits) configured in Docker Compose to prevent runaway PDF worker processes from taking down database containers.
