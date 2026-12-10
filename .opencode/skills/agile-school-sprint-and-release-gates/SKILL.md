---
name: agile-school-sprint-and-release-gates
description: Curriculum milestone tracking, end-of-semester release readiness checklists for SD-SMP-SMA LMS and E-Raport, RACI stakeholder matrices, and deadline risk mitigation.
---
# Agile Sprint Planning & School Report Release Gates (SD–SMP–SMA + LMS)

Managing software delivery for schools has inflexible deadlines: SAS/SAT assessment weeks and the report distribution date (*Tanggal Pembagian Rapor*) cannot be postponed without severe disruption to students, parents, and regulatory bodies. Apply these project management standards:

## 1. Release Readiness Gates (Go / No-Go Checklist)
Before authorizing a production deployment or school-wide finalization:
- **School Profile Gate**: NPSN/NSM, jenjang (SD/SMP/SMA) & fase (A–F), official address, principal name & NIP/NUPTK, signature/stamp assets, and signature city/date verified complete.
- **Coverage Gate**: 100% of active Rombel enrollments have final scores + Deskripsi Capaian Kompetensi for every assigned Mata Pelajaran (from Formatif/Tugas + Sumatif + SAS/SAT gradebook), semester attendance recap (Sakit/Izin/Alfa), homeroom notes, and Kokurikuler/P5 results when enabled.
- **LMS Readiness Gate** (when LMS features are in scope): active teaching allocations (Rombel + Guru Mapel) verified, assignment/quiz grading backlog cleared before SAS/SAT, CBT timer and scoring smoke tests passed.
- **Integrity Gate**: All class reports generate valid SHA-256 snapshots, weighted scores match gradebook, and PDF render tests pass without missing pages, split tables, or broken images.
- **Security & Privacy Gate**: No public student media/assignment buckets, CBT answer keys never exposed to student payloads, tenant isolation and student/parent IDOR checks verified.

## 2. RACI Stakeholder Matrix
- **Responsible (R)**: Feature developers (Backend, Frontend, QA, DevOps).
- **Accountable (A)**: Project Manager & Tech Lead.
- **Consulted (C)**: Guru Mapel, Wali Kelas, Kurikulum / Waka Kurikulum coordinators to confirm Kurikulum Merdeka rapor formats and grading policy.
- **Informed (I)**: Kepala Sekolah, Yayasan / Dinas Pendidikan stakeholders, Orang Tua / Siswa representatives, and System Administrators.

## 3. High-Risk Season Mitigation (SAS/SAT & Report Weeks)
- Implement a Code Freeze 2 weeks prior to SAS/SAT and official report card distribution week; only P0 critical bugfixes allowed.
- Conduct simulated load tests during QA hardening (e.g. 50 teachers submitting grades, 300+ students taking a CBT concurrently, and bulk PDF generation for all Rombel).
