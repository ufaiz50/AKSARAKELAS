# Rencana Implementasi Kurmer Pondasi V1.3

Dokumen ini menjadi backlog implementasi untuk menyetarakan aplikasi web dengan workbook **Aplikasi Kurmer Pondasi V1.3 Kelas B Semester 1**. Urutan di bawah mengikuti ketergantungan data dan risiko: fondasi kurikulum diselesaikan lebih dahulu, kemudian transaksi penilaian, modul pendukung, dan terakhir cetak serta migrasi Excel.

## Status

- `[ ]` belum dikerjakan
- `[-]` sedang dikerjakan
- `[x]` selesai dan terverifikasi

## P0 — Wajib untuk rapor utama

### P0.1 Fondasi struktur kurikulum — selesai 23 Juli 2026

- [x] Tambahkan metadata subject: kode, kategori rapor, tipe node, urutan, semester, kelompok/fase, visibilitas rapor, dan template narasi.
- [x] Mendukung hierarki Elemen → CP → TP → Indikator secara eksplisit.
- [x] Filter dan pengurutan subject berdasarkan metadata kurikulum.
- [x] Form frontend untuk mengelola metadata tersebut.
- [x] Migrasi database dan pengujian kompatibilitas data lama.

**Definition of done:** admin dapat membuat struktur kurikulum yang membedakan elemen utama, profil lulusan, kokurikuler, PPRA, PAI, mulok, dan ekstrakurikuler tanpa mengandalkan nama subject.

### P0.2 Template kurikulum Kurmer Pondasi — selesai 29 Juli 2026

- [x] Model template dan versi kurikulum.
- [x] Seed Elemen Agama dan Budi Pekerti, Jati Diri, serta Literasi/STEM/Seni dari workbook.
- [x] Seed 8 Dimensi Profil Lulusan dan 7 KAIH.
- [x] Fitur salin template ke sekolah dan kelas.
- [x] Versi template tidak mengubah rapor periode lama karena penerapan membuat salinan subject dan mencatat versi aplikasi.

Seed versi 1.3 berisi 150 node hasil ekstraksi workbook: Agama dan Budi Pekerti 21 node, Jati Diri 32 node, Literasi/STEM/Seni 36 node, serta Profil Lulusan/7 KAIH 61 node.

### P0.3 Penilaian per indikator — selesai 29 Juli 2026

- [x] Simpan nilai per siswa, enrollment, semester, dan indikator melalui `grades` yang terkait `book` indikator.
- [x] Skala penilaian dapat dikonfigurasi per kategori melalui `assessment_types.category` dan opsi JSON.
- [x] Bulk input berbentuk tabel siswa × indikator serta API bulk hingga 1.000 nilai.
- [x] Autosave dan penanda kelengkapan nilai per kelas/siswa.
- [x] Kunci create, update, delete, bulk update, dan generate setelah rapor difinalisasi.

### P0.4 Mesin narasi perkembangan — selesai 29 Juli 2026

- [x] Aturan pemilihan capaian kuat dan capaian yang perlu dikembangkan.
- [x] Template kalimat per elemen dengan pembatasan indikator agar narasi tetap terbaca.
- [x] Generate narasi deterministik dari nilai indikator dan fingerprint sumber.
- [x] Guru dapat mengedit hasil narasi tanpa kehilangan hasil generasi awal.
- [x] Unit test menggunakan elemen dan contoh indikator dari workbook.

Teks otomatis dan teks final disimpan terpisah. Regenerasi memperbarui teks otomatis, tetapi tidak menimpa teks final yang sudah diedit guru. Narasi ikut terkunci ketika rapor difinalisasi.

### P0.5 Foto bukti perkembangan — selesai 30 Juli 2026

- [x] Maksimal tiga foto dan urutan 1–3 per siswa, elemen, dan semester sesuai workbook.
- [x] Upload file, caption, tanggal kegiatan, dan urutan tampil.
- [x] Penyimpanan file di filesystem terkelola; database hanya menyimpan metadata dan URL endpoint JWT.
- [x] Lampiran foto masuk ke preview dan PDF rapor.

Format yang diterima adalah JPEG, PNG, dan WebP dengan batas 5 MB. Upload, perubahan metadata, dan penghapusan ikut terkunci setelah rapor difinalisasi.

### P0.6 Kesehatan anak — selesai 30 Juli 2026

- [x] Empat periode pemeriksaan per tahun ajaran.
- [x] Status gizi, rambut, mata, telinga, hidung, mulut/gigi, kulit, kuku, kebersihan badan, dan pakaian.
- [x] Berat badan, tinggi badan, dan lingkar kepala sebagai angka bersatuan baku.
- [x] Form input massal per kelas.
- [x] Ringkasan kesehatan pada rapor.

Skala pemeriksaan disimpan sebagai 0 (belum diisi), 1 (kurang), 2 (cukup), dan 3 (baik). Perubahan data ikut terkunci setelah rapor difinalisasi.

### P0.7 Generator rapor Kurmer Pondasi — selesai 30 Juli 2026

- [x] Preview HTML dan PDF dengan sumber data yang sama.
- [x] Narasi tiga elemen utama beserta lampiran foto.
- [x] Profil lulusan/kokurikuler, mulok, kesehatan, absensi, dan catatan guru.
- [x] Tanda tangan orang tua, wali kelas, dan kepala sekolah.
- [x] PDF individual dan gabungan per kelas.
- [x] Snapshot rapor saat finalisasi.

Snapshot disimpan sebagai JSONB beserta hash SHA-256 dan nomor versi. Preview dan PDF untuk rapor yang sudah final selalu membaca snapshot tersebut agar hasil cetak tidak berubah ketika data sumber diperbarui.

## P1 — Muatan khusus lembaga

### P1.1 PAI — selesai 30 Juli 2026

- [x] Struktur NA-BP, kode indikator, dan skala Cukup/Baik/Sangat Baik.
- [x] Form nilai PAI.
- [x] Rapor PAI khusus sesuai workbook.

Setup PAI bersifat idempoten per kelas dan membuat 9 kelompok NA-BP serta 36 indikator terisi dari sheet PAI workbook. Seluruh nilai memakai mekanisme penguncian dan snapshot rapor yang sama dengan nilai Kurmer utama.

### P1.2 PPRA — selesai 4 Agustus 2026

- [x] Master nilai dan indikator PPRA.
- [x] Penilaian siswa dan bagian rapor PPRA.

Setup PPRA bersifat idempoten per kelas dan membuat 10 nilai PPRA beserta indikator observasinya. Penilaian menggunakan skala BB/MB/BSH/BSB dan mengikuti penguncian serta snapshot rapor yang sama dengan nilai Kurmer utama.

### P1.3 Kokurikuler/P5 dan 7 KAIH — selesai 4 Agustus 2026

- [x] Master dimensi, elemen, dan indikator.
- [x] Penilaian dan narasi kokurikuler.

Setup kokurikuler mengaktifkan 8 Dimensi Profil Lulusan dan 7 KAIH dari salinan template kelas sebagai kelompok penilaian dengan skala BB/MB/BSH/BSB. Narasi kokurikuler dihasilkan deterministik oleh mesin narasi yang sama dan tetap mempertahankan edit guru.

### P1.4 Muatan lokal — selesai 5 Agustus 2026

- [x] Master program dan tujuan pembelajaran mulok.
- [x] Penilaian serta bagian rapor khusus.

Setup Muatan Lokal bersifat idempoten per kelas dan membuat struktur awal yang dapat diedit sekolah: satu program Muatan Lokal beserta dua tujuan pembelajaran starter. Penilaian menggunakan skala BB/MB/BSH/BSB, masuk ke assessment group "Muatan Lokal", mengikuti penguncian/finalisasi nilai yang sama, tampil di rapor utama, dan tersedia sebagai PDF khusus per siswa.

### P1.5 Ekstrakurikuler — selesai 5 Agustus 2026

- [x] Master kegiatan, keikutsertaan siswa, dan nilai.
- [x] Bagian ekstrakurikuler pada rapor.

Setup Ekstrakurikuler bersifat idempoten per kelas dan membuat struktur awal yang dapat diedit sekolah: satu kegiatan ekstrakurikuler beserta dua indikator penilaian. Keikutsertaan siswa mengikuti enrollment aktif kelas dan nilai disimpan melalui mekanisme grade per indikator dengan skala BB/MB/BSH/BSB. Bagian ekstrakurikuler tampil di rapor utama dan tersedia sebagai PDF khusus per siswa.

## P2 — Operasional dan integrasi

### P2.1 Profil sekolah lengkap — selesai 5 Agustus 2026

- [x] NSM, jenis satuan, telepon, provinsi, kode pos, yayasan, tempat tanda tangan, dan tanggal pembagian rapor.
- [x] Validasi kelengkapan profil sebelum finalisasi.

Profil sekolah diperluas pada model, API profil, API super-admin sekolah, OpenAPI, migration, dan form frontend. Finalisasi rapor kelas menolak profil yang belum lengkap dengan status 422 dan daftar field yang wajib dilengkapi agar snapshot rapor memakai identitas lembaga dan tanggal pembagian rapor yang stabil.

### P2.2 Refleksi orang tua — selesai 5 Agustus 2026

- [x] Refleksi per siswa dan periode.
- [x] Status konfirmasi dan riwayat perubahan.
- [x] Tampil pada rapor PAI/rapor utama sesuai konfigurasi.

Refleksi orang tua disimpan per siswa, enrollment, semester, dan tahun ajaran melalui modul `parent_reflections`. Setiap create, update, dan confirm menambahkan riwayat JSON, status berubah antara draft dan confirmed, serta perubahan ikut terkunci setelah rapor difinalisasi. Refleksi tampil pada rapor utama dan PDF kategori khusus termasuk PAI.

### P2.3 Import/export Excel — selesai 5 Agustus 2026

- [x] Import siswa, master kurikulum, nilai, absensi, dan kesehatan.
- [x] Preview, validasi, deteksi duplikat, dan laporan kegagalan per baris.
- [x] Export rekap siswa, nilai, kesehatan, dan rapor.

Import/export tersedia melalui format CSV yang kompatibel dengan Excel untuk data siswa, subject/master kurikulum, nilai, absensi, dan kesehatan. Import mendukung `dry_run=true` untuk preview, validasi field wajib, deteksi duplikat dalam file, laporan error per baris, serta import final setelah preview bersih. UI Import/Export tersedia untuk admin dan super-admin.

### P2.4 Audit dan validasi finalisasi

- [x] Checklist kelengkapan rapor per siswa.
- [x] Audit log perubahan nilai dan narasi.
- [x] Finalisasi hanya bila komponen wajib lengkap.
- [x] Mekanisme buka-kunci dengan otorisasi admin dan alasan.

Checklist finalisasi tersedia per kelas dan memeriksa profil sekolah, nilai indikator wajib, absensi, serta catatan wali kelas per siswa. Finalisasi kelas kini berhenti dengan 422 bila ada siswa belum lengkap. Perubahan nilai, narasi perkembangan, finalisasi, dan buka-kunci tersimpan di `audit_logs`; buka-kunci hanya untuk admin/super-admin dan wajib menyertakan alasan. UI laporan menampilkan status checklist saat kelas dibuka dan tombol buka-kunci untuk admin.

## Urutan pengerjaan

1. P0.1 Fondasi struktur kurikulum.
2. P0.2 Template Kurmer Pondasi.
3. P0.3 Penilaian per indikator.
4. P0.4 Mesin narasi.
5. P0.5 Foto bukti.
6. P0.6 Kesehatan.
7. P1.1–P1.5 Muatan khusus.
8. P0.7 Generator rapor lengkap.
9. P2.1–P2.4 Operasional, migrasi, dan audit.

## Aturan implementasi

- Semua data transaksi wajib terikat `school_id`, enrollment, tahun ajaran, dan semester.
- Rapor lama tidak boleh berubah ketika master kurikulum diperbarui.
- Nilai kategori disimpan sebagai kode stabil; label tampilan dapat dikonfigurasi.
- File gambar disimpan sebagai objek/file, bukan base64 besar di PostgreSQL.
- Setiap item dinyatakan selesai setelah migrasi, API, UI, validasi tenant/role, dan test relevan tersedia.
