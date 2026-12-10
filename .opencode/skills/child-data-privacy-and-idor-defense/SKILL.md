---
name: child-data-privacy-and-idor-defense
description: Indonesian Personal Data Protection (UU PDP) compliance, prevention of cross-school Insecure Direct Object References (IDOR), and secure signed media distribution for student photos.
---
# Child Data Privacy (UU PDP) & Multi-Tenant IDOR Defense

Educational software managing minor students (SD, SMP, SMA — ages ~6–18) requires strict adherence to privacy legislation and multi-tenant security principles:

## 1. Student Data Privacy Compliance (Indonesian UU PDP)
- **Minimization of PII**:
  - Never transmit raw student full names, NISN/NIK, parent identity, or contact numbers to external third-party AI models without tokenization (`[NAMA_SISWA]`).
- **Protected Student Media & Files**:
  - Student photos, assignment submissions, and report PDFs must NEVER be publicly readable via open static URLs.
  - Media/file endpoints must validate caller session tokens (JWT) and confirm the requesting teacher/student/parent has an authorized enrollment, teaching-assignment, or parent-child link to that specific student.
- **Role-scoped Object Access**: `siswa` reads only own records; `orang_tua` reads only linked children; `guru_mapel` only assigned `(class_id, subject_id)`; `wali_kelas` only homeroom Rombel.
- **CBT Answer-Key Protection**: Active quiz attempt payloads must never include `is_correct`/answer keys.
  - When using object storage (S3/MinIO), generate temporary Presigned URLs (maximum validity: 15–30 minutes).

## 2. Cross-Tenant IDOR Defense (Insecure Direct Object Reference)
- Every database query modifying or retrieving student records MUST enforce tenant scoping:
  ```sql
  WHERE id = :student_id AND school_id = :authenticated_user_school_id
  ```
- Never rely solely on UUID unpredictability. An authenticated teacher from School A who guesses or intercepts a student UUID from School B must receive `404 Not Found` or `403 Forbidden`.
- Check URL route parameters (`class_id`, `student_id`, `subject_id`) against the active user's assigned school in JWT claims.

## 3. Immutable Tamper-Proof Audit Logging
- Record all administrative unlocks, grade revisions after report finalization, and parent reflection alterations in `audit_logs`:
  - Columns: `actor_id`, `action`, `entity_type`, `entity_id`, `before_state_json`, `after_state_json`, `reason`, `ip_address`, `timestamp`.
  - The audit log table must be append-only (`NO UPDATE`, `NO DELETE` permissions for regular application database roles).
