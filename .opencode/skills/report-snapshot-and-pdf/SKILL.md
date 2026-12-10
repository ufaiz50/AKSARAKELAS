---
name: report-snapshot-and-pdf
description: Digital SD-SMP-SMA report card snapshotting, tamper-detection SHA-256 hashing, and reliable PDF generation engines.
---
# Report Snapshot & PDF Generation Engine (SD–SMP–SMA)

Architectural standards for official **Aksara Kelas** school report cards (Kurikulum Merdeka Fase A–F):

## 1. Immutable Report Snapshots
When a student report card or an entire Rombel term is finalized by Wali Kelas and school administration:
1. **Compile Comprehensive JSON**: Assemble student identity (Nama, NIS/NISN, Rombel, Fase, Semester, Tahun Ajaran), school profile, all **Mata Pelajaran Intrakurikuler** (final numeric score, predicate if configured, Deskripsi Capaian Kompetensi), **Kokurikuler / Proyek P5**, **Ekstrakurikuler**, **Ketidakhadiran** (Sakit/Izin/Alfa), **Catatan Wali Kelas**, **Keputusan Kenaikan Kelas / Kelulusan** (Semester Genap), and official signatories (Wali Kelas, Kepala Sekolah, Orang Tua).
2. **Cryptographic Fingerprint**: Compute a SHA-256 hash of the canonical JSON payload. Store both the JSON snapshot and the hash in the database.
3. **Locking Mechanism**: Set status to `finalized`. Any subsequent HTTP PUT/POST/DELETE on underlying gradebook, description, attendance, or note records for that report MUST return `423 Locked` unless unlocked via audited admin workflow.
4. **Source of Truth for Prints & Portals**: After finalization, PDF exports, web previews, and Student/Parent portal views MUST read strictly from the saved snapshot, NEVER from live mutable transaction tables. This guarantees historical fidelity even if curriculum TP, subject names, or weights change in future terms.

## 2. High-Fidelity PDF Generation
- **Engines**: Native Go PDF generator (`gofpdf`) or Headless Chromium / Gotenberg for complex multi-page tables.
- **Batch Processing**: Generating 300+ multi-page SD–SMP–SMA report card PDFs (all classes in a school) can exhaust memory. Offload bulk PDF/ZIP generation to asynchronous background workers with bounded concurrency.
- **Layout Precision**: Enforce strict print rules (`@page { size: A4; margin: 15mm; }`, `break-inside: avoid;`, repeating `thead` across long Mata Pelajaran tables).
- **Asset Integrity**: Resolve school logos, student photos, digital signatures, and stamps from private storage via authenticated server reads before rendering; never depend on public external URLs.
