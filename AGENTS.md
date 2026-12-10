# Aksara Kelas — LMS + E-Raport SD–SMP–SMA (Kurikulum Merdeka Fase A–F)

> **PENTING untuk AI Agent:** Baca dokumen ini di awal setiap sesi. Dokumen ini adalah sumber konteks utama proyek **Aksara Kelas**. Gunakan `git log` dan kode sumber sebagai kebenaran teknis tambahan.

---

## 1. Gambaran Produk & Cakupan Domain
**Aksara Kelas** adalah platform terpadu **Learning Management System (LMS) + E-Raport** multi-tenant untuk jenjang **SD (Fase A–C), SMP (Fase D), dan SMA (Fase E–F)** berbasis **Kurikulum Merdeka**.

Alur pembelajaran & penilaian end-to-end:
`Rombel & Guru Mapel` → `Kelas Virtual & Materi` → `Tugas, Kuis/CBT & Presensi Sesi` → `Buku Nilai Berbobot (Formatif/Tugas + Sumatif + SAS/SAT)` → `Rapor SD–SMP–SMA (Intrakurikuler, Kokurikuler/P5, Ekstrakurikuler, Kehadiran)` → `Finalisasi Snapshot SHA-256 (423 Locked)`.

### Model Peran (7 Role RBAC)
| Role | Cakupan Akses |
| :--- | :--- |
| `super_admin` | Manajemen platform, provisioning sekolah, katalog paket & invoice langganan. |
| `admin` | Operator sekolah: profil sekolah, tahun ajaran/semester, Rombel, Mata Pelajaran, penugasan Guru Mapel, siswa, orang tua, jadwal. |
| `kepsek` | Pemantauan progres pembelajaran/penilaian, persetujuan, dan penandatanganan rapor. |
| `wali_kelas` | Pengelolaan Rombel wali: rekap kehadiran semester, catatan wali kelas, ekstrakurikuler/P5, finalisasi & cetak rapor kelasnya. |
| `guru_mapel` | Kelas virtual, materi, tugas, kuis/CBT, presensi sesi, dan buku nilai hanya untuk `(class_id, subject_id)` yang ditugaskan. |
| `siswa` | Akses kelas virtual terdaftar, unduh materi, kumpul tugas, ikut CBT/kuis, lihat nilai & rapor pribadi. |
| `orang_tua` | Akses baca-saja progres akademik, kehadiran, tugas, dan rapor hanya untuk anak yang ditautkan (`parent_student_links`). |

---

## 2. Arsitektur & Tech Stack
- **Backend (`backend/`)**: Go (Gin, GORM, PostgreSQL 16, Redis 7, `gofpdf`, JWT + refresh token + RBAC + multi-tenant scoping).
- **Web Frontend (`frontend/`)**: Next.js 16 (App Router, React 19, TypeScript strict, Tailwind CSS, TanStack Query).
- **Mobile App (`mobile/`)**: Flutter / Dart (Material 3 Android/iOS).
- **Reverse Proxy & Storage**: Caddy 2 (`Caddyfile`), local volume `aksarakelas_uploads` untuk development dan target S3 / Cloudflare R2 / MinIO privat untuk file LMS & media produksi.

### Local Docker Compose Stack (`docker-compose.yml`)
Port host non-tabrakan agar dapat berjalan berdampingan dengan proyek lain:
- `aksarakelas-frontend` → `http://localhost:3001` (container port `3000`)
- `aksarakelas-backend` → `http://localhost:8081` (container port `8080`, healthcheck `/health`)
- `aksarakelas-postgres` → `localhost:5433` (PostgreSQL 16, `DB_NAME=aksarakelas_db`)
- `aksarakelas-redis` → `localhost:6380` (Redis 7)
- `aksarakelas-caddy` → `80`/`443` (dapat dioverride via `CADDY_HTTP_PORT`/`CADDY_HTTPS_PORT`, placeholder domain `aksarakelas.my.id`)
- Network: `aksarakelas-net`; Volumes: `aksarakelas_pgdata`, `aksarakelas_redis_data`, `aksarakelas_uploads`, `aksarakelas_caddy_data`, `aksarakelas_caddy_config`.

Salin `.env.example` → `.env` dan `backend/.env.example` → `backend/.env`, lalu isi kredensial lokal/produksi. **Jangan pernah commit file `.env` atau secret asli ke Git.**

---

## 3. Lingkungan Produksi & CI/CD
> **Status**: Production VPS, domain produksi, dan repository GitHub Aksara Kelas belum dikonfigurasi — perbarui bagian ini setelah environment produksi disiapkan.

- `.github/workflows/deploy.yml`: Template deploy VPS manual (`workflow_dispatch`, target path `/home/ubuntu/aksarakelas/`, membutuhkan secret `VPS_HOST`, `VPS_USER`, `VPS_SSH_KEY`).
- `.github/workflows/flutter-apk.yml`: Template build Android APK/AAB manual (`workflow_dispatch`, output `aksarakelas-release.apk` & `aksarakelas-release.aab`).

---

## 4. Prinsip Teknis & Keamanan Wajib (Non-Negotiable)
1. **Multi-Tenant Isolation**: Setiap query dan mutasi wajib men-scope `school_id` dari klaim JWT terverifikasi — jangan percaya `school_id` dari body/query untuk non-`super_admin`.
2. **Object-Level Authorization (Anti-IDOR)**: Validasi kepemilikan untuk `siswa`, tautan anak untuk `orang_tua`, dan penugasan `(class_id, subject_id)` untuk `guru_mapel`. Probing UUID lintas sekolah/siswa harus mengembalikan `403`/`404`.
3. **Immutability Rapor Final**: Finalisasi menghasilkan snapshot JSON kanonis + checksum SHA-256. Mutasi nilai/deskripsi/kehadiran/sinkronisasi buku nilai ke rapor final harus mengembalikan `HTTP 423 Locked` kecuali dibuka admin dengan entri `audit_logs` append-only. Preview & PDF rapor final wajib membaca dari snapshot.
4. **Keamanan CBT & Upload LMS**:
   - Payload soal aktif untuk siswa **tidak boleh** mengandung `is_correct` / kunci jawaban.
   - Timer CBT divalidasi di server (`started_at`, `expires_at`).
   - Upload tugas divalidasi MIME + magic bytes + batas ukuran, disimpan dengan kunci UUID di bucket privat, dan disajikan via JWT atau presigned URL berumur pendek (15–30 menit).
5. **Privasi Data Siswa (UU PDP)**: Jangan kirim PII siswa ke model AI eksternal tanpa de-identifikasi (`[NAMA_SISWA]`). Jangan pernah commit data Excel Dapodik, backup DB, atau foto siswa ke Git.
6. **Impersonation & Audit Trail**: Dukungan pendampingan menggunakan impersonation berbatas waktu dengan `audit_logs` — dilarang membuat master password statis.

---

## 5. Alur Kerja Multi-Agent (`.opencode/`)
1. **Triage** (`project-manager`) → klasifikasi `BUG` | `FEATURE` | `CHANGE` | `SECURITY` | `INFRA`.
2. **Analisis** (`systems-analyst`, read-only) → RCA / spesifikasi teknis / task breakdown.
3. **Approval Gate** → tampilkan Rencana Eksekusi dan tunggu persetujuan user sebelum menulis kode.
4. **Implementasi** → `backend` (Go/DB/API), `frontend` (Next.js Web + Flutter Mobile), `devops` (Docker/CI/storage/backup).
5. **Verifikasi** → `qa` (matrix uji LMS/CBT/gradebook/lock) + `security` (IDOR, kunci CBT, upload, UU PDP).
6. **Co-Pilot Pedagogis** → `learning-copilot` (draf Deskripsi Capaian Kompetensi, rubrik, umpan balik Fase A–F berbasis `[NAMA_SISWA]`).

---

## 6. Referensi Dokumen
- `docs/ROADMAP_AKSARAKELAS.md` — Roadmap 4 fase LMS + E-Raport SD–SMP–SMA.
- `.opencode/agents/` — Definisi peran 8 agent khusus Aksara Kelas.
- `.opencode/skills/` — Standar teknis (`lms-course-assignment-quiz`, `school-design-system-and-ergonomics`, `frontend-speed-matrix-ux`, `report-snapshot-and-pdf`, `print-and-pdf-layout`, `report-card-integrity-testing`, `child-data-privacy-and-idor-defense`, `database-multi-tenancy`, `backend-polyglot-architecture`, `educational-infra-and-backups`, `agile-school-sprint-and-release-gates`, `systems-analysis-and-root-cause`, `impeccable`).
