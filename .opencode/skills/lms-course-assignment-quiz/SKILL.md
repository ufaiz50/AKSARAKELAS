---
name: lms-course-assignment-quiz
description: Architecture, security, UX, and testing standards for Aksara Kelas LMS modules — virtual classrooms, learning materials, assignments, CBT/quizzes, session attendance, and gradebook-to-report synchronization.
---
# LMS Courses, Assignments, CBT/Quizzes & Gradebook Sync

End-to-end engineering standards for the **Aksara Kelas** Learning Management System integrated with SD–SMP–SMA Kurikulum Merdeka E-Raport.

## 1. Virtual Classrooms & Learning Modules
- **Course Structure**: Every virtual classroom is anchored to a tenant-scoped `(school_id, academic_year_id, semester_id, class_id, subject_id, teacher_id)` teaching allocation (*Rombel + Mata Pelajaran + Guru Mapel*).
- **Modules & Materials**: Organize lessons into ordered topics/chapters (*Bab / Lingkup Materi*) linked to Tujuan Pembelajaran (TP).
- **Visibility & Scheduling**: Support `draft`, `scheduled` (`publish_at`), and `published` states. Students and parents see only `published` materials for their enrolled Rombel.
- **Attachments**: Store documents/media in private object storage (S3 / Cloudflare R2 / MinIO) and deliver exclusively via authenticated endpoints or short-lived presigned URLs (15–30 min).

## 2. Assignments & Submissions
- **Configuration**: Each assignment specifies title, instructions, linked TP, category (`Formatif` or `Sumatif`), max score (default `100`), `due_at`, `allow_late` flag, and optional late penalty policy.
- **Submission Lifecycle**: `not_submitted` → `submitted` (or `late_submitted`) → `graded` → `returned_for_revision`.
- **File Upload Hardening**:
  - Allowlist safe formats (`pdf`, `docx`, `pptx`, `xlsx`, `png`, `jpg`, `webp`) verified by both MIME header and magic bytes.
  - Enforce server-side size limits and store under UUID keys (never raw user filenames).
  - Serve downloads with `Content-Disposition: attachment` and `X-Content-Type-Options: nosniff`.
- **Access Control**: `siswa` reads/submits only their own submission; `orang_tua` reads only linked child submissions; `guru_mapel` grades only assignments in their assigned classes.

## 3. CBT / Quizzes & Answer-Key Security
- **Question Bank**: Support Multiple Choice (single/multi-select), True/False, Short Answer, and Essay questions tagged by TP and difficulty.
- **Attempt Engine**:
  - One active attempt per student per allowed attempt count; track `started_at`, server-computed `expires_at`, `submitted_at`, and `status` (`in_progress` | `submitted` | `auto_submitted` | `graded`).
  - Persist randomized question order and option order per attempt so page refreshes or reconnects preserve exact numbering.
  - Autosave individual answers idempotently (`PUT /quiz-attempts/:id/answers`) so flaky school Wi-Fi never loses student progress.
- **Server-Enforced Timer & Anti-Leak**:
  - **NEVER** trust client clock for deadlines; enforce `now <= expires_at + grace_seconds` server-side and auto-grade timed-out attempts.
  - **NEVER** include `is_correct`, `correct_option_id`, or grading rubrics in student-facing active attempt DTOs. Reveal explanations only after `review_allowed` and attempt finalization.
- **Deterministic Auto-Grading**: Auto-score objective items immediately on submit; place essay questions in teacher manual-grading queue before marking final quiz score complete.

## 4. Session Attendance Roll-Up
- Record attendance per meeting/session (`Hadir`, `Sakit`, `Izin`, `Alfa`) with optional teacher notes.
- Aggregate homeroom/daily attendance cleanly into semester totals (`Sakit`, `Izin`, `Tanpa Keterangan`) used in the official E-Raport attendance block.

## 5. Automatic Gradebook-to-Report Synchronization
- Each graded LMS assignment or CBT quiz can be tagged to a gradebook component (`Formatif`, `Sumatif`, `SAS`, or `SAT`) with explicit weight.
- **Weighted Calculation**: Compute per-subject final score deterministically (`SUM(component_avg * weight) / 100`, verified weights = 100%, standard half-up rounding).
- **Lock Guard (`423 Locked`)**: Once a student's or class's E-Raport is finalized, gradebook sync MUST NOT overwrite frozen report scores; return `423 Locked` on locked target updates and preserve the immutable SHA-256 report snapshot.
- **Auditability**: Log manual score overrides and sync actions to `audit_logs`.
