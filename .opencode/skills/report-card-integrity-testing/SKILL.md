---
name: report-card-integrity-testing
description: Test automation patterns for SD-SMP-SMA school report card locking, weighted gradebook calculation, LMS/CBT edge cases, twin students, and bulk CSV/Excel import validation.
---
# Report Card Integrity & QA Automation Guidelines (SD–SMP–SMA)

School LMS and E-Raport software requires strict data integrity. A miscalculated weighted score, leaked CBT answer key, or altered finalized report breaks institutional trust. Follow these testing standards:

## 1. Immutability & Locking Verification
- **State Transition Tests**:
  - Test the state flow: `Draft` → `Checklist Complete` → `Finalized (Locked)` → `Unlocked (Admin Only with Reason)`.
  - When status is `Finalized`:
    - `PUT /grades` (subject scores, Formatif/Sumatif/SAS/SAT) must return `423 Locked`.
    - `POST /gradebook/sync` (LMS assignment/quiz sync into locked term) must return `423 Locked`.
    - `PUT /achievement-descriptions` or description regeneration must return `423 Locked`.
    - `PUT /attendance` and `PUT /homeroom-notes` for the locked report must return `423 Locked`.
- **Snapshot Integrity**:
  - Verify that the snapshot JSON hash matches SHA-256 upon finalization.
  - Test modifying underlying relational tables directly; verify that PDF generation and student/parent report views still render the original immutable snapshot data.

## 2. Weighted Gradebook & LMS/CBT Accuracy
- **Weighted Formula Verification**:
  - Verify Formatif + Sumatif + SAS/SAT weights sum to 100% (reject invalid weight totals with `422`).
  - Test missing assessment handling, rounding edge cases (`79.5` → `80`), predicate boundaries, and auto-generated Deskripsi Capaian Kompetensi from highest/lowest TP.
- **Assignment & CBT Edge Cases**:
  - Verify assignment deadline enforcement (`due_at`), late flags, and blocked uploads for disallowed extensions/oversized files.
  - Verify CBT server-side timer expiration rejects late answer mutations, preserves randomized order on refresh, auto-grades MC deterministically, and omits answer keys from student payloads.

## 3. Roster, Role Isolation & Extreme Input Tests
- **Duplicate & Twin Handling**:
  - Create test cases with twin students (identical full names, same DOB, enrolled in the same Rombel). Verify grades, submissions, CBT attempts, and reports stay completely isolated by UUID.
- **Cross-Role & Multi-Tenant Negative Tests**:
  - `siswa` A accessing `siswa` B's submission/attempt/report → `403`/`404`.
  - `orang_tua` accessing unlinked student → `403`/`404`.
  - `guru_mapel` editing unassigned class/subject → `403`/`404`.
  - School A accessing School B UUIDs → `403`/`404`.
- **Extreme Inputs & Incomplete Roster Finalization**:
  - 5000+ character descriptions, Unicode/math/scientific symbols, out-of-range scores (`< 0` or `> 100`) must trigger validation rejections (`422`).
  - Attempt finalization when 1 out of 36 students is missing a required Mata Pelajaran score, attendance, or homeroom note → reject with `422 Unprocessable Entity` listing missing items.

## 4. CSV & Excel Import Robustness
- Fuzz student/teacher/schedule import endpoints with wrong header orders, trailing empty rows, duplicate NISN/NIS within the same file, and verify dry-run preview (`dry_run=true`) reports exact row errors before commit.
