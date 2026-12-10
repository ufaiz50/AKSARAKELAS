# Roadmap Aksara Kelas — LMS + E-Raport SD–SMP–SMA

Dokumen ini merinci rencana pengembangan bertahap **Aksara Kelas** dari fondasi multi-tenant hingga peluncuran produksi penuh untuk jenjang **SD (Fase A–C), SMP (Fase D), dan SMA (Fase E–F)** berbasis **Kurikulum Merdeka**.

---

## Fase 1 — Fondasi Multi-Jenjang, RBAC & Struktur Akademik
**Tujuan**: Menyiapkan inti arsitektur sekolah SD–SMP–SMA yang terisolasi per tenant dan siap menopang LMS serta E-Raport.

- **Identitas & Multi-Jenjang Sekolah**:
  - Konfigurasi `jenjang` (`SD` | `SMP` | `SMA`), pemetaan tingkat kelas → Fase Kurikulum Merdeka (`Fase A`–`Fase F`), NPSN, profil kepala sekolah (`principal_user_id`), logo, tanda tangan, stempel, dan watermark rapor.
  - Manajemen Tahun Ajaran (`academic_years`) dan Semester (`Ganjil`/`Genap`) serta status langganan sekolah (`trial`/`active`/`grace`/`expired`).
- **RBAC 7 Peran & Relasi Pengguna**:
  - Implementasi penuh role `super_admin`, `admin`, `kepsek`, `wali_kelas`, `guru_mapel`, `siswa`, dan `orang_tua`.
  - Tautan orang tua–siswa (`parent_student_links`) untuk mendukung 1 orang tua dengan beberapa anak atau 2 wali untuk 1 siswa.
  - Auto-generate username unik global & **impersonation teraudit** (*pendampingan*: `admin` sekolah masuk sebagai guru di sekolahnya, dan `super_admin` memilih sekolah lalu masuk sebagai admin/guru di sekolah tersebut).
  - **Lisensi per tahun** per sekolah (`subscription_plans`, `school_subscriptions`, `subscription_invoices`, guard `HTTP 402`).
- **Rombel, Mata Pelajaran, Guru Mapel & Jadwal**:
  - Pemodelan `Rombel` (kelas paralel per tingkat/jurusan), katalog `Mata Pelajaran` (Wajib, Pilihan, Muatan Lokal) + hierarki **CP / Tujuan Pembelajaran (TP)** per Fase.
  - Tabel penugasan `teaching_assignments (school_id, academic_year_id, semester_id, class_id, subject_id, teacher_id)` sebagai sumber kebenaran akses `guru_mapel`.
  - Jadwal pelajaran mingguan (`class_schedules`) dan impor massal siswa/guru (Excel/CSV + dry-run preview).
- **Abstraksi Penyimpanan Privat**:
  - Driver penyimpanan terpadu (`filesystem` untuk lokal, `S3` / Cloudflare R2 / MinIO privat untuk produksi) dengan streaming ber-JWT / presigned URL.

**Exit Criteria Fase 1**:
- Uji isolasi tenant & RBAC 7 peran lulus (nol IDOR antar sekolah/kelas/siswa).
- Admin dapat menyiapkan sekolah SD/SMP/SMA lengkap (Rombel, Mapel, Guru Mapel, Siswa, Orang Tua, Jadwal) dalam < 30 menit.

---

## Fase 2 — LMS Core (Kelas Virtual, Materi, Tugas & Presensi Sesi)
**Tujuan**: Menghadirkan aktivitas belajar harian guru dan siswa di dalam satu platform.

- **Akses Siswa Berbasis Token Per Sesi (Tanpa Login Password)**:
  - Setiap siswa mendapatkan **token akses unik per sesi** untuk masuk ke materi, tugas, dan ujian tanpa harus membuat/mengingat akun password permanen.
  - Token terikat ketat ke `(school_id, student_id, session_id)` dengan masa berlaku sesi, rate-limit anti brute-force, fitur cetak kartu token per kelas, dan rotasi/pencabutan oleh admin atau guru; verifikasi token menerbitkan sesi JWT ber-scope `siswa` yang terkunci ke `student_id` terkait (anti-IDOR tetap terjaga).
- **Kelas Virtual & Modul Materi**:
  - Ruang kelas otomatis per `teaching_assignment` (Rombel × Mata Pelajaran).
  - Bab / topik terstruktur tertaut ke TP, dukungan materi teks kaya (disanitasi XSS), lampiran PDF/Slide/Gambar, tautan video/eksternal, dan penjadwalan terbit (`draft` | `scheduled` | `published`).
  - Pengumuman kelas (*class stream*) dan ringkasan progres materi per siswa.
- **Penugasan & Pengumpulan (Assignments)**:
  - Pembuatan tugas bertag kategori (`Formatif` | `Sumatif`) dan TP, bobot/skor maksimal, tenggat (`due_at`), kebijakan keterlambatan (`allow_late`), dan rubrik penilaian.
  - Pengumpulan tugas siswa (teks + unggah berkas dengan validasi MIME & magic bytes, batas ukuran, kunci UUID).
  - Panel penilaian cepat (*slide-over grading drawer*) untuk `guru_mapel`: preview lampiran, input skor, komentar umpan balik, dan status revisi.
- **Presensi Per Sesi & Rekap Semester**:
  - Absensi pertemuan per kelas/mapel (`Hadir`, `Sakit`, `Izin`, `Alfa`) + presensi harian wali kelas.
  - Rekap otomatis jumlah Sakit/Izin/Alfa ke komponen kehadiran E-Raport.

**Exit Criteria Fase 2**:
- `guru_mapel` dapat mempublikasikan materi, memberi tugas, menilai kiriman, dan mencatat presensi di Web & Mobile.
- Validasi keamanan upload (tolak `.html`/`.svg`/`.js`/eksekusi, proteksi download antar-siswa) lulus audit `security`.

---

## Fase 3 — CBT / Kuis, Buku Nilai Berbobot & E-Raport SD–SMP–SMA
**Tujuan**: Menghubungkan evaluasi daring (CBT) dan penugasan LMS secara otomatis ke Buku Nilai berbobot hingga E-Raport resmi yang terkunci kriptografis.

- **Bank Soal & Mesin CBT / Kuis**:
  - Bank soal per Mata Pelajaran & TP: Pilihan Ganda, Pilihan Ganda Kompleks, Benar/Salah, Isian Singkat, dan Uraian/Esai (mendukung gambar & notasi matematika).
  - Token ujian unik per siswa per sesi UAS/CBT (berubah tiap sesi, terikat `student_id` & `exam_session_id`, langsung masuk ke lembar ujian atas nama siswa bersangkutan, otomatis kedaluwarsa setelah sesi selesai).
  - Pelaksanaan CBT: acak soal & opsi deterministik per attempt, timer tervalidasi server (`started_at`, `expires_at`), autosave jawaban idempoten tahan koneksi putus-sambung, isolasi mutlak kunci jawaban selama ujian berlangsung.
  - Koreksi otomatis soal objektif + antrean koreksi esai untuk guru.
- **Buku Nilai Berbobot (Weighted Gradebook) & Sinkronisasi LMS**:
  - Matriks nilai cepat ber-shortcut keyboard (`0–100`, tempel massal dari Excel, autosave).
  - Formula bobot dapat dikonfigurasi per sekolah/mapel: **Formatif / Tugas + Sumatif Lingkup Materi + SAS / SAT** (validasi total bobot = 100%, pembulatan deterministik).
  - Tarik otomatis nilai Tugas & CBT ke kolom Buku Nilai yang dipetakan.
  - Generator otomatis **Deskripsi Capaian Kompetensi** dari TP tertinggi & terendah + opsi bantuan draf `learning-copilot` (de-identifikasi `[NAMA_SISWA]`) serta tombol *Kembalikan ke Default*.
- **E-Raport Resmi SD–SMP–SMA & Immutability**:
  - Komponen lengkap Kurikulum Merdeka Fase A–F: Sampul, Biodata Siswa, Nilai Intrakurikuler per Mapel + Deskripsi Capaian, Kokurikuler / Proyek P5, Ekstrakurikuler, Ketidakhadiran, Catatan Wali Kelas, Keputusan Kenaikan Kelas / Kelulusan (Genap), dan Tanda Tangan Kepala Sekolah / Wali Kelas (NIP kondisional) / Orang Tua.
  - Checklist kelengkapan per Rombel (`422` jika belum 100% lengkap) → Finalisasi menghasilkan **JSON snapshot + SHA-256 checksum** dan mengunci mutasi nilai/LMS sync dengan **`HTTP 423 Locked`** (pembukaan kunci hanya oleh admin dengan `audit_logs`).
  - Cetak HTML/CSS presisi A4/F4 & ekspor PDF membaca strictly dari snapshot.

**Exit Criteria Fase 3**:
- CBT 300+ siswa serentak lulus uji beban tanpa kebocoran kunci jawaban atau kehilangan jawaban.
- Rapor final terkunci `423 Locked`, terverifikasi SHA-256, dan cetak A4/F4 tidak memotong baris mapel maupun blok tanda tangan.

---

## Fase 4 — Portal Siswa/Orang Tua, Mobile Penuh, Skala & Rilis Produksi
**Tujuan**: Menuntaskan pengalaman lintas perangkat, otomatisasi operasional, dan kesiapan skala produksi multi-sekolah.

- **Portal Siswa & Orang Tua (Web + Flutter Mobile)**:
  - Dasbor siswa: jadwal hari ini, tugas mendekati tenggat, jadwal CBT, rekap nilai, dan arsip rapor final.
  - Dasbor orang tua: pemantauan multi-anak (kehadiran harian, status pengumpulan tugas, progres nilai, unduh PDF rapor).
  - Notifikasi penting (tugas baru, tenggat, hasil nilai, pengumuman sekolah).
- **Kinerja Skala Besar & Antrean Latar Belakang**:
  - Worker asinkron (Redis queue / Go worker pool) untuk cetak PDF rapor massal 1 sekolah (ZIP), ekspor rekap leger Excel, dan impor data besar.
  - Optimasi indeks komposit PostgreSQL + caching Redis ber-scope tenant.
- **Operasional Produksi & Disaster Recovery**:
  - Provisioning VPS/Cloud produksi + domain & HTTPS otomatis (Caddy) + GitHub Actions CI/CD.
  - Backup PostgreSQL harian (`pg_dump -Fc`) terenkripsi off-site (S3 / Cloudflare R2) dengan retensi 7h/4m/12b dan uji restore berkala.
  - Sistem langganan, invoice/kwitansi PDF, dan integrasi payment gateway (QRIS/VA) untuk perpanjangan otomatis.
  - Rilis Google Play Console (`aksarakelas-release.aab`) dan monitoring kesehatan layanan.

**Exit Criteria Fase 4**:
- Seluruh 4 Release Readiness Gates (Profile, Coverage, Integrity, Security) lulus pada uji pilot sekolah SD, SMP, dan SMA.
- Uji pemulihan backup DB & object storage terdokumentasi dan terverifikasi.
