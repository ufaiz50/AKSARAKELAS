# Aksara Kelas Mobile (Flutter)

Aplikasi mobile **Aksara Kelas — LMS & E-Raport SD–SMA** untuk guru dan admin sekolah, Android & iOS.
Terhubung ke backend `https://aksarakelas.my.id/api/v1`.

## Fitur

- Login (username + kata sandi), pemulihan sesi, refresh token otomatis saat 401.
- Pengaturan URL server pada layar login (menu lanjutan).
- Pemilih sekolah (Super Admin), tahun ajaran, dan semester aktif.
- **Dasbor & Kelas**: ringkasan rapor, daftar kelas (Kelompok A, B1, B2, B3).
- **Penilaian** (ruang penilaian 5 tab):
  1. Nilai Indikator: chip 1-ketuk `BB / MB / BSH / BSB` atau input angka, simpan instan dengan rollback bila gagal / `423 Locked`.
  2. Foto Bukti: ambil dari **Kamera** atau **Galeri**, pratinjau, ubah keterangan, hapus.
  3. Kesehatan Fisik: 10 indikator `KURANG / CUKUP / BAIK` + berat, tinggi, lingkar kepala.
  4. Absensi & Catatan: Sakit / Izin / Alpa + Catatan Wali Kelas.
  5. Narasi: Narasi Standar, AI Co-Pilot, edit manual, Kembalikan ke Default.
- **Rapor**: kesiapan per kelas, checklist siswa (`Lengkap` / `Kurang: ...`), unduh & bagikan PDF Isi Rapor dan PDF Sampul & Biodata lewat WhatsApp / lembar bagikan sistem.
- **Profil & Guru**: profil pengguna, daftar guru, tombol **Masuk Sebagai (Impersonate)** untuk Admin/Super Admin, banner Mode Pendampingan, Keluar.

## Prasyarat

- Flutter SDK stabil (Dart `>=3.2.0 <4.0.0`) — <https://docs.flutter.dev/get-started/install>
- Android: Android Studio / Android SDK + JDK 17
- iOS: macOS + Xcode (tidak bisa dibuat di Windows/Linux)

## Menyiapkan proyek

Folder `android/` dan `ios/` sudah disertakan. Jika folder platform hilang atau ingin dibuat ulang:

```bash
cd mobile
flutter create --project-name aksarakelas_mobile --org id.my.aksarakelas --platforms android,ios .
flutter pub get
```

Setelah `flutter create`, pastikan izin berikut tetap ada (sudah diset di repo ini):

- Android `AndroidManifest.xml`: `INTERNET`, `CAMERA`.
- iOS `Info.plist`: `NSCameraUsageDescription`, `NSPhotoLibraryUsageDescription`.

## Konfigurasi server & API key

Nilai default:

| Parameter | Default |
|-----------|---------|
| `API_BASE_URL` | `https://aksarakelas.my.id/api/v1` |
| `API_KEY` | key bawaan (header `X-API-Key`) |

Ganti saat build / run dengan `--dart-define`:

```bash
flutter run \
  --dart-define=API_BASE_URL=https://aksarakelas.my.id/api/v1 \
  --dart-define=API_KEY=ISI_API_KEY_ANDA
```

URL server juga dapat diubah dari layar login: **Pengaturan server (lanjutan)**.

## Unduh APK & AAB Otomatis (GitHub Releases & Actions)

Setiap perubahan pada folder `mobile/**` yang di-push ke branch `main` (atau dijalankan manual lewat **Actions → Build & Publish Flutter Android (APK & AAB) → Run workflow**) secara otomatis membangun dua berkas instalasi:

1. **`erapor-tk-release.apk`** — Untuk dipasang langsung di HP Android Guru / Admin Sekolah.
2. **`erapor-tk-release.aab`** — Android App Bundle resmi untuk diunggah ke Google Play Store.

### Tempat Mengunduh Berkas `.apk` dan `.aab`

- **Unduh 1-Klik via GitHub Releases (Direkomendasikan)**:
  Buka halaman rilis terbaru:
  👉 **`https://github.com/ufaiz50/ERAPORT/releases/tag/mobile-latest`**
  Di bagian **Assets**, klik **`erapor-tk-release.apk`** untuk menginstal di HP Android, atau **`erapor-tk-release.aab`** untuk arsip Play Store.
- **Unduh via GitHub Actions Artifacts**:
  1. Buka tab **Actions** di repositori GitHub (`https://github.com/ufaiz50/ERAPORT/actions`).
  2. Pilih workflow **Build & Publish Flutter Android (APK & AAB)** yang paling atas (hijau).
  3. Gulir ke bagian bawah halaman (**Artifacts**) lalu klik **`erapor-tk-android-release`** untuk mengunduh bundel `.zip` yang berisi `erapor-tk-release.apk` dan `erapor-tk-release.aab`.

---

## Panduan Konfigurasi 5 GitHub Secrets (Keystore & Google Play Store)

Workflow `.github/workflows/flutter-apk.yml` mendukung **Dual-Mode Signing & Auto-Publish**:
- **Mode Tanpa Keystore (Default Saat Ini)**: Jika secret belum diisi, GitHub Actions tetap berhasil membangun `.apk` dan `.aab` dengan penandatanganan default sehingga aplikasi dapat langsung diunduh dan diuji kapan saja.
- **Mode Produksi & Google Play Store**: Setelah akun **Google Play Console** siap (ID Paket: `id.my.aksarakelas.mobile`), tambahkan 5 GitHub Secrets berikut di **Settings → Secrets and variables → Actions → New repository secret** agar setiap build ditandatangani dengan keystore rilis resmi dan otomatis terunggah ke Google Play Store:

### 1. Buat Upload Keystore (Satu Kali Saja di Komputer Lokal)

Jalankan perintah berikut di terminal untuk membuat berkas `upload-keystore.jks`:

```bash
keytool -genkey -v \
  -keystore upload-keystore.jks \
  -keyalg RSA -keysize 2048 -validity 10000 \
  -alias upload
```

Lalu ubah berkas `upload-keystore.jks` menjadi teks Base64 satu baris:

```bash
base64 -w 0 upload-keystore.jks > keystore.b64
```
*(Di macOS gunakan `base64 -i upload-keystore.jks | tr -d '\n' > keystore.b64`)*

### 2. Daftar 5 GitHub Secrets yang Ditambahkan

Buka **`https://github.com/ufaiz50/ERAPORT/settings/secrets/actions`** lalu tambahkan 5 secret berikut:

| No | Nama Secret | Isi / Penjelasan |
|----|-------------|------------------|
| 1 | `ANDROID_KEYSTORE_BASE64` | Seluruh isi teks Base64 dari berkas `keystore.b64` (`upload-keystore.jks`). |
| 2 | `ANDROID_KEYSTORE_PASSWORD` | Kata sandi keystore (`storePassword`) yang Anda buat saat menjalankan `keytool`. |
| 3 | `ANDROID_KEY_ALIAS` | Nama alias kunci (misalnya `upload`). |
| 4 | `ANDROID_KEY_PASSWORD` | Kata sandi kunci (`keyPassword`) untuk alias tersebut. |
| 5 | `GOOGLE_PLAY_SERVICE_ACCOUNT_JSON` | Seluruh isi berkas JSON Service Account Google Cloud yang sudah diberi izin **Release manager / Admin** di **Google Play Console → Users and permissions**. |

> **Catatan**: Begitu kelima secret di atas tersimpan, setiap push ke `mobile/**` atau klik **Run workflow** akan otomatis menandatangani `erapor-tk-release.apk` & `erapor-tk-release.aab` dengan kunci rilis resmi serta mengunggah `erapor-tk-release.aab` ke track `internal` (atau track pilihan Anda: `internal`, `alpha`, `beta`, `production`) di Google Play Store.

---

## Build APK & AAB Secara Lokal

```bash
cd mobile
flutter pub get
flutter analyze

# Build APK
flutter build apk --release \
  --dart-define=API_BASE_URL=https://aksarakelas.my.id/api/v1

# Build Android App Bundle (AAB) untuk Play Store
flutter build appbundle --release \
  --dart-define=API_BASE_URL=https://aksarakelas.my.id/api/v1
```

Hasil build lokal:
- APK: `mobile/build/app/outputs/flutter-apk/app-release.apk`
- AAB: `mobile/build/app/outputs/bundle/release/app-release.aab`

## Build IPA (iOS)

Wajib di macOS dengan Xcode dan akun Apple Developer.

```bash
cd mobile
flutter pub get
cd ios && pod install && cd ..
flutter build ipa --release \
  --dart-define=API_BASE_URL=https://aksarakelas.my.id/api/v1 \
  --dart-define=API_KEY=ISI_API_KEY_ANDA
```

1. Buka `ios/Runner.xcworkspace` di Xcode → *Signing & Capabilities* → pilih Team dan Bundle Identifier unik.
2. Hasil `.ipa`/`.xcarchive`: `mobile/build/ios/ipa/`.
3. Unggah ke TestFlight / App Store Connect lewat **Transporter** atau `xcrun altool`.

Tanpa akun berbayar, jalankan langsung ke perangkat: `flutter run --release -d <id_perangkat>`.

## Struktur kode

```
lib/
  main.dart                       # tema Material 3 + gerbang autentikasi
  core/
    api_client.dart               # REST client, refresh token, upload/unduh, impersonasi
    app_session.dart              # sekolah, tahun ajaran, semester, kelas, siswa
    workspace_controller.dart     # data & aksi ruang penilaian satu kelas
    json_utils.dart               # helper JSON null-safe
  screens/
    login_screen.dart
    home_shell.dart               # banner pendampingan, pemilih periode, bottom nav
    dashboard_tab.dart
    class_workspace_screen.dart   # ruang penilaian 5 tab
    workspace/                    # grades / evidence / health / absensi / narasi
    reports_tab.dart
    profile_teachers_tab.dart
  widgets/common.dart             # komponen UI bersama
```

## Catatan keamanan

- `API_KEY` tertanam di aplikasi; perlakukan sebagai kunci publik klien dan andalkan JWT untuk otorisasi.
- Token disimpan di `SharedPreferences`. Token admin asli disimpan terpisah saat mode pendampingan dan dipulihkan lewat **Kembali ke Admin**.
- Jangan commit keystore atau `key.properties`.
