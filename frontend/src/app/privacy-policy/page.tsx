import type { Metadata } from "next";
import Image from "next/image";
import Link from "next/link";
import {
  ArrowLeft,
  Camera,
  Database,
  FileCheck2,
  KeyRound,
  LockKeyhole,
  Mail,
  ShieldCheck,
  Sparkles,
  Trash2,
  UserCheck,
  Users,
} from "lucide-react";

export const metadata: Metadata = {
  title: "Kebijakan Privasi — Aksara Kelas",
  description:
    "Kebijakan Privasi resmi aplikasi Aksara Kelas — LMS & E-Raport SD–SMP–SMA (Kurikulum Merdeka Fase A–F) sesuai UU PDP Indonesia (UU No. 27 Tahun 2022) dan persyaratan Google Play Store.",
};

const QUICK_LINKS = [
  { href: "#identitas", label: "Identitas Aplikasi" },
  { href: "#sasaran-pengguna", label: "Sasaran Pengguna" },
  { href: "#data-dikumpulkan", label: "Data, Token & Kamera" },
  { href: "#pihak-ketiga", label: "Pembagian Data & AI" },
  { href: "#keamanan", label: "Keamanan & Isolasi" },
  { href: "#hapus-akun", label: "Hapus Akun & Data" },
] as const;

export default function PrivacyPolicyPage() {
  return (
    <div className="min-h-screen bg-slate-50 font-sans text-slate-800 antialiased selection:bg-emerald-100 selection:text-emerald-950">
      {/* Header */}
      <header className="sticky top-0 z-30 border-b border-slate-200 bg-white/95 backdrop-blur">
        <div className="mx-auto flex h-16 max-w-4xl items-center justify-between px-4 sm:px-6 lg:px-8">
          <Link href="/login" className="flex items-center gap-2.5">
            <Image
              src="/logo.svg"
              alt="Aksara Kelas"
              width={36}
              height={36}
              className="size-9 shrink-0 object-contain"
              priority
            />
            <div className="leading-tight">
              <span className="block text-sm font-bold tracking-tight text-slate-900">
                Aksara Kelas
              </span>
              <span className="block text-[11px] font-medium text-slate-500">
                LMS &amp; E-Raport SD–SMP–SMA
              </span>
            </div>
          </Link>

          <div className="flex items-center gap-2">
            <Link
              href="/promo"
              className="hidden rounded-lg px-3 py-2 text-xs font-semibold text-slate-600 transition duration-150 hover:bg-slate-100 hover:text-slate-900 sm:inline-flex sm:text-sm"
            >
              Demo
            </Link>
            <Link
              href="/login"
              className="inline-flex items-center gap-1.5 rounded-lg bg-emerald-700 px-3.5 py-2 text-xs font-semibold text-white shadow-sm transition duration-150 hover:bg-emerald-800 sm:text-sm"
            >
              <ArrowLeft className="size-4" />
              Masuk Aplikasi
            </Link>
          </div>
        </div>
      </header>

      <main className="mx-auto max-w-4xl px-4 pb-16 pt-8 sm:px-6 sm:pt-10 lg:px-8">
        {/* Hero — Crisp Academic Document Card */}
        <section className="overflow-hidden rounded-2xl border border-slate-200 bg-white shadow-sm">
          <div className="h-1.5 w-full bg-emerald-700" aria-hidden="true" />
          <div className="p-6 sm:p-8">
            <div className="inline-flex items-center gap-2 rounded-full border border-emerald-200 bg-emerald-50 px-3 py-1 text-xs font-semibold tracking-wide text-emerald-800">
              <ShieldCheck className="size-4" />
              KEBIJAKAN PRIVASI · PRIVACY POLICY
            </div>

            <h1 className="mt-4 text-2xl font-bold tracking-tight text-slate-900 sm:text-3xl">
              Kebijakan Privasi Aksara Kelas
            </h1>
            <p className="mt-2 text-sm font-medium text-slate-600">
              Official Privacy Policy for Aksara Kelas — SD–SMP–SMA LMS &amp; E-Raport
              (Kurikulum Merdeka Fase A–F) · Android Package{" "}
              <code className="rounded border border-slate-200 bg-slate-100 px-1.5 py-0.5 font-mono text-xs font-semibold text-slate-900">
                id.my.aksarakelas.mobile
              </code>
            </p>
            <p className="mt-4 text-sm leading-relaxed text-slate-600 sm:text-base">
              Dokumen ini menjelaskan bagaimana platform web dan aplikasi mobile{" "}
              <strong className="font-semibold text-slate-900">Aksara Kelas</strong>{" "}
              mengumpulkan, memproses, menyimpan, dan melindungi data pribadi pada ekosistem
              pembelajaran dan rapor jenjang SD, SMP, dan SMA sesuai{" "}
              <strong className="font-semibold text-slate-900">
                Undang-Undang Pelindungan Data Pribadi (UU PDP No. 27 Tahun 2022)
              </strong>{" "}
              Republik Indonesia serta kebijakan{" "}
              <strong className="font-semibold text-slate-900">
                Google Play Store Data Safety &amp; Families
              </strong>
              .
            </p>

            <div className="mt-5 flex flex-wrap items-center gap-2.5 text-xs font-medium text-slate-600">
              <span className="rounded-lg border border-slate-200 bg-slate-50 px-3 py-1.5 tabular-nums">
                Pembaruan Terakhir: 11 Desember 2026
              </span>
              <span className="rounded-lg border border-slate-200 bg-slate-50 px-3 py-1.5">
                Domain: https://aksarakelas.my.id
              </span>
              <a
                href="mailto:ufaiz50@gmail.com"
                className="inline-flex items-center gap-1.5 rounded-lg border border-emerald-200 bg-emerald-50/70 px-3 py-1.5 font-semibold text-emerald-800 transition duration-150 hover:bg-emerald-100"
              >
                <Mail className="size-3.5" />
                ufaiz50@gmail.com
              </a>
            </div>

            {/* Quick Jump Pills */}
            <nav
              aria-label="Navigasi bagian kebijakan privasi"
              className="mt-6 flex flex-wrap gap-2 border-t border-slate-200 pt-5"
            >
              {QUICK_LINKS.map((item) => (
                <a
                  key={item.href}
                  href={item.href}
                  className="rounded-lg border border-slate-200 bg-white px-3 py-1.5 text-xs font-semibold text-slate-700 transition duration-150 hover:border-emerald-300 hover:bg-emerald-50 hover:text-emerald-800"
                >
                  {item.label}
                </a>
              ))}
            </nav>
          </div>
        </section>

        <div className="mt-8 space-y-6">
          {/* 1. Identitas Aplikasi & Pengembang */}
          <section
            id="identitas"
            className="scroll-mt-24 rounded-2xl border border-slate-200 bg-white p-6 shadow-sm sm:p-7"
          >
            <div className="flex items-start gap-3.5">
              <div className="flex size-10 shrink-0 items-center justify-center rounded-xl border border-emerald-200 bg-emerald-50 text-emerald-700">
                <FileCheck2 className="size-5" />
              </div>
              <div className="min-w-0 flex-1">
                <h2 className="text-lg font-bold text-slate-900">
                  1. Identitas Aplikasi &amp; Pengembang
                </h2>
                <p className="mt-0.5 text-xs font-medium text-slate-500">
                  App &amp; Developer Identity
                </p>
                <div className="mt-4 grid gap-3 sm:grid-cols-2">
                  <div className="rounded-xl border border-slate-200/80 bg-slate-50 p-3.5">
                    <p className="text-xs font-medium text-slate-500">Nama Aplikasi</p>
                    <p className="mt-0.5 text-sm font-bold text-slate-900">
                      Aksara Kelas — LMS &amp; E-Raport SD–SMP–SMA
                    </p>
                  </div>
                  <div className="rounded-xl border border-slate-200/80 bg-slate-50 p-3.5">
                    <p className="text-xs font-medium text-slate-500">ID Paket Android</p>
                    <p className="mt-0.5 font-mono text-sm font-semibold text-slate-900">
                      id.my.aksarakelas.mobile
                    </p>
                  </div>
                  <div className="rounded-xl border border-slate-200/80 bg-slate-50 p-3.5">
                    <p className="text-xs font-medium text-slate-500">Layanan Web Resmi</p>
                    <p className="mt-0.5 text-sm font-semibold text-slate-900">
                      https://aksarakelas.my.id
                    </p>
                  </div>
                  <div className="rounded-xl border border-slate-200/80 bg-slate-50 p-3.5">
                    <p className="text-xs font-medium text-slate-500">
                      Email Kontak &amp; Privasi Pengembang
                    </p>
                    <a
                      href="mailto:ufaiz50@gmail.com"
                      className="mt-0.5 inline-block text-sm font-semibold text-emerald-700 hover:underline"
                    >
                      ufaiz50@gmail.com
                    </a>
                  </div>
                </div>
              </div>
            </div>
          </section>

          {/* 2. Sasaran Pengguna & Perlindungan Peserta Didik */}
          <section
            id="sasaran-pengguna"
            className="scroll-mt-24 rounded-2xl border border-slate-200 bg-white p-6 shadow-sm sm:p-7"
          >
            <div className="flex items-start gap-3.5">
              <div className="flex size-10 shrink-0 items-center justify-center rounded-xl border border-indigo-200 bg-indigo-50 text-indigo-700">
                <Users className="size-5" />
              </div>
              <div className="min-w-0 flex-1">
                <h2 className="text-lg font-bold text-slate-900">
                  2. Sasaran Pengguna &amp; Perlindungan Peserta Didik
                </h2>
                <p className="mt-0.5 text-xs font-medium text-slate-500">
                  Target Audience, School-Managed Access &amp; Minor Protection
                </p>
                <div className="mt-4 space-y-3.5 text-sm leading-relaxed text-slate-600">
                  <p>
                    Aksara Kelas adalah platform institusi pendidikan{" "}
                    <strong className="font-semibold text-slate-900">
                      SD, SMP, dan SMA (Kurikulum Merdeka Fase A–F)
                    </strong>{" "}
                    yang dikelola secara resmi oleh{" "}
                    <strong className="font-semibold text-slate-900">
                      Sekolah selaku Pengendali Data
                    </strong>{" "}
                    untuk peran berikut:
                  </p>
                  <ul className="list-disc space-y-1.5 pl-5 text-slate-700">
                    <li>
                      <strong className="font-semibold text-slate-900">
                        Pendidik &amp; Pengelola Sekolah:
                      </strong>{" "}
                      Admin/Operator Sekolah, Kepala Sekolah, Wali Kelas, dan Guru Mata
                      Pelajaran untuk pengelolaan kelas virtual, presensi, buku nilai, dan
                      penerbitan E-Raport.
                    </li>
                    <li>
                      <strong className="font-semibold text-slate-900">
                        Orang Tua / Wali (Portal Baca-Saja):
                      </strong>{" "}
                      Akses baca-saja untuk memantau kehadiran, tugas, nilai, dan E-Raport
                      hanya bagi peserta didik yang telah ditautkan secara resmi oleh pihak
                      sekolah.
                    </li>
                    <li>
                      <strong className="font-semibold text-slate-900">
                        Peserta Didik (Akses Terawasi Token Sesi):
                      </strong>{" "}
                      Peserta didik mengakses materi pelajaran, pengumpulan tugas, dan kuis/CBT
                      hanya melalui{" "}
                      <strong className="font-semibold text-slate-900">
                        Token Sesi Sementara
                      </strong>{" "}
                      yang diterbitkan dan diawasi langsung oleh sekolah atau guru pengampu.
                    </li>
                  </ul>

                  <div className="rounded-xl border border-amber-200 bg-amber-50/70 p-4 text-sm text-amber-950">
                    <p className="font-semibold">
                      Komitmen Perlindungan Peserta Didik &amp; Kepatuhan Google Play Families:
                    </p>
                    <ul className="mt-2 list-disc space-y-1 pl-5 text-xs leading-relaxed text-amber-900">
                      <li>
                        <strong>Tidak ada pendaftaran publik mandiri oleh anak:</strong> seluruh
                        akun sekolah, penautan orang tua/wali, dan penerbitan token sesi siswa
                        sepenuhnya dikendalikan oleh Administrator Sekolah dan Guru.
                      </li>
                      <li>
                        <strong>Bebas iklan &amp; bebas pelacakan:</strong> aplikasi tidak
                        menampilkan iklan komersial, tidak memiliki jejaring sosial publik atau
                        interaksi terbuka dengan pihak luar sekolah, serta tidak melakukan
                        pelacakan lintas aplikasi.
                      </li>
                      <li>
                        <strong>Data minimum &amp; terkendali sekolah:</strong> data peserta
                        didik dikelola oleh satuan pendidikan semata-mata untuk kepentingan
                        pembelajaran dan pelaporan akademik resmi Fase A–F.
                      </li>
                    </ul>
                  </div>

                  <div className="rounded-xl border border-slate-200 bg-slate-50 p-3.5 text-xs leading-relaxed text-slate-600">
                    <strong className="text-slate-800">
                      English Summary (Google Play Review — School-Managed Student Access):
                    </strong>{" "}
                    Aksara Kelas is an institutional SD–SMP–SMA school LMS and E-Raport
                    platform managed by each school as Data Controller. Accounts are provisioned
                    exclusively by School Administrators for educators, school staff, and linked
                    read-only parent accounts. Students access learning materials, assignments,
                    and assessments only via temporary, teacher-issued Per-Session Access Tokens.
                    There is no public self-registration by children, no third-party advertising,
                    no open social networking, and no cross-app tracking.
                  </div>
                </div>
              </div>
            </div>
          </section>

          {/* 3. Data yang Dikumpulkan, Token Sesi & Izin Perangkat */}
          <section
            id="data-dikumpulkan"
            className="scroll-mt-24 rounded-2xl border border-slate-200 bg-white p-6 shadow-sm sm:p-7"
          >
            <div className="flex items-start gap-3.5">
              <div className="flex size-10 shrink-0 items-center justify-center rounded-xl border border-sky-200 bg-sky-50 text-sky-700">
                <Database className="size-5" />
              </div>
              <div className="min-w-0 flex-1">
                <h2 className="text-lg font-bold text-slate-900">
                  3. Data yang Dikumpulkan, Token Sesi &amp; Izin Perangkat
                </h2>
                <p className="mt-0.5 text-xs font-medium text-slate-500">
                  Data Collected, Per-Session Student Tokens &amp; Device Permissions
                </p>

                <div className="mt-4 space-y-4">
                  {/* A. Akun Pendidik, Admin & Orang Tua */}
                  <div className="rounded-xl border border-slate-200/80 bg-slate-50/70 p-4">
                    <div className="flex items-center gap-2 text-sm font-bold text-slate-900">
                      <UserCheck className="size-4 text-emerald-700" />
                      A. Data Akun Pendidik, Admin Sekolah &amp; Orang Tua/Wali
                    </div>
                    <ul className="mt-2 list-disc space-y-1.5 pl-5 text-sm leading-relaxed text-slate-600">
                      <li>
                        <strong className="font-semibold text-slate-800">Jenis data:</strong>{" "}
                        nama lengkap, username, NIP/NUPTK (khusus pendidik, opsional), email
                        (opsional), nomor HP (opsional), foto profil (opsional), relasi tautan
                        orang tua/wali dengan peserta didik, serta kata sandi yang disimpan
                        hanya dalam bentuk hash terenkripsi (<code className="text-xs">bcrypt</code>).
                      </li>
                      <li>
                        <strong className="font-semibold text-slate-800">Tujuan:</strong>{" "}
                        autentikasi masuk, otorisasi berbasis peran (Admin Sekolah, Kepala
                        Sekolah, Wali Kelas, Guru Mapel, Orang Tua/Wali), pemantauan progres
                        baca-saja orang tua, atribusi penandatanganan rapor, dan jejak audit.
                      </li>
                    </ul>
                  </div>

                  {/* B. Data Pendidikan SD-SMP-SMA */}
                  <div className="rounded-xl border border-slate-200/80 bg-slate-50/70 p-4">
                    <div className="flex items-center gap-2 text-sm font-bold text-slate-900">
                      <FileCheck2 className="size-4 text-indigo-700" />
                      B. Data Pendidikan SD–SMP–SMA (Kurikulum Merdeka Fase A–F)
                    </div>
                    <ul className="mt-2 list-disc space-y-1.5 pl-5 text-sm leading-relaxed text-slate-600">
                      <li>
                        <strong className="font-semibold text-slate-800">Jenis data:</strong>{" "}
                        identitas peserta didik yang dikelola sekolah (nama, NIS/NISN, rombel,
                        tautan orang tua/wali), aktivitas kelas virtual (materi pembelajaran,
                        pengumpulan tugas teks/PDF/foto, penilaian &amp; rubrik, pengerjaan
                        kuis/CBT), presensi per sesi, buku nilai berbobot (Formatif, Sumatif,
                        SAS/SAT), deskripsi capaian kompetensi, projek kokurikuler/P5,
                        ekstrakurikuler, rekap ketidakhadiran, catatan wali kelas, serta dokumen
                        E-Raport Kurikulum Merdeka Fase A–F yang dikunci secara kriptografis (
                        <code className="text-xs">SHA-256</code>).
                      </li>
                      <li>
                        <strong className="font-semibold text-slate-800">Tujuan:</strong>{" "}
                        penyelenggaraan pembelajaran digital (LMS), penilaian akademik berbobot,
                        serta penerbitan dan verifikasi dokumen E-Raport resmi Fase A–F khusus
                        pada lingkungan sekolah masing-masing.
                      </li>
                    </ul>
                  </div>

                  {/* C. Token Sesi Siswa */}
                  <div className="rounded-xl border border-indigo-200/80 bg-indigo-50/40 p-4">
                    <div className="flex items-center gap-2 text-sm font-bold text-slate-900">
                      <KeyRound className="size-4 text-indigo-700" />
                      C. Token Sesi Sementara Peserta Didik
                    </div>
                    <ul className="mt-2 list-disc space-y-1.5 pl-5 text-sm leading-relaxed text-slate-700">
                      <li>
                        Token sesi peserta didik diterbitkan oleh guru/sekolah untuk sesi belajar
                        tertentu dan disimpan di server{" "}
                        <strong className="font-semibold text-slate-900">
                          hanya dalam bentuk hash kriptografis (
                          <code className="text-xs">HMAC-SHA256</code>)
                        </strong>
                        , bukan teks biasa.
                      </li>
                      <li>
                        Setiap token{" "}
                        <strong className="font-semibold text-slate-900">
                          berbatas waktu per sesi
                        </strong>
                        , dapat{" "}
                        <strong className="font-semibold text-slate-900">
                          dicabut atau dirotasi seketika oleh guru
                        </strong>
                        , dan dibatasi ketat hanya untuk ruang belajar / kelas pada sesi terkait
                        tanpa memberi akses ke data siswa atau kelas lain.
                      </li>
                    </ul>
                  </div>

                  {/* D. Izin Perangkat */}
                  <div className="rounded-xl border border-emerald-200/80 bg-emerald-50/50 p-4">
                    <div className="flex items-center gap-2 text-sm font-bold text-slate-900">
                      <Camera className="size-4 text-emerald-700" />
                      D. Izin Perangkat (Kamera &amp; Pemilih File/Galeri)
                    </div>
                    <ul className="mt-2 list-disc space-y-1.5 pl-5 text-sm leading-relaxed text-slate-700">
                      <li>
                        Izin kamera (<code className="text-xs">android.permission.CAMERA</code>)
                        dan pemilih file/galeri digunakan{" "}
                        <strong className="font-semibold text-slate-900">
                          HANYA ketika pengguna secara eksplisit
                        </strong>{" "}
                        memotret atau memilih lampiran tugas belajar (foto/PDF), mengunggah
                        materi pembelajaran, atau mengganti foto profil.
                      </li>
                      <li>
                        Aplikasi{" "}
                        <strong className="font-semibold text-slate-900">tidak pernah</strong>{" "}
                        mengambil gambar di latar belakang, tidak mengakses lokasi GPS, tidak
                        mengakses daftar kontak, dan tidak mengumpulkan Advertising ID.
                      </li>
                    </ul>
                  </div>

                  <div className="rounded-xl border border-slate-200 bg-slate-50 p-3.5 text-xs leading-relaxed text-slate-600">
                    <strong className="text-slate-800">
                      English Summary (Google Play Data Safety):
                    </strong>{" "}
                    Aksara Kelas collects only school-managed account identifiers, academic LMS
                    records (materials, text/PDF/photo assignments, attendance, weighted grades,
                    and SHA-256 locked Fase A–F report cards), and server-hashed{" "}
                    <code className="font-mono">HMAC-SHA256</code> per-session student tokens.{" "}
                    <code className="font-mono">CAMERA</code> and system file/photo picker
                    permissions are used strictly upon explicit user action to attach assignment
                    submissions, upload teaching materials, or update profile photos — never in
                    the background, and with zero access to GPS location, contacts, or
                    Advertising ID.
                  </div>
                </div>
              </div>
            </div>
          </section>

          {/* 4. Pembagian Data, Pihak Ketiga & AI Co-Pilot */}
          <section
            id="pihak-ketiga"
            className="scroll-mt-24 rounded-2xl border border-slate-200 bg-white p-6 shadow-sm sm:p-7"
          >
            <div className="flex items-start gap-3.5">
              <div className="flex size-10 shrink-0 items-center justify-center rounded-xl border border-rose-200 bg-rose-50 text-rose-700">
                <ShieldCheck className="size-5" />
              </div>
              <div className="min-w-0 flex-1">
                <h2 className="text-lg font-bold text-slate-900">
                  4. Pembagian Data, Layanan Pihak Ketiga &amp; AI Co-Pilot Opsional
                </h2>
                <p className="mt-0.5 text-xs font-medium text-slate-500">
                  No Data Selling, Zero Ads &amp; De-Identified Optional AI Co-Pilot (UU PDP)
                </p>
                <div className="mt-4 space-y-3.5 text-sm leading-relaxed text-slate-600">
                  <p>
                    <strong className="font-semibold text-slate-900">
                      Data TIDAK pernah dijual, disewakan, atau dibagikan kepada pihak ketiga
                      untuk keperluan iklan, pelacakan lintas aplikasi, maupun analitik
                      komersial.
                    </strong>
                  </p>

                  <div className="rounded-xl border border-slate-200/80 bg-slate-50 p-4">
                    <div className="flex items-center gap-2 text-sm font-bold text-slate-900">
                      <Sparkles className="size-4 text-emerald-700" />
                      AI Co-Pilot Pedagogis Opsional (Kepatuhan UU PDP)
                    </div>
                    <p className="mt-1.5 text-sm leading-relaxed text-slate-600">
                      Apabila pendidik secara sadar menggunakan fitur bantuan AI Co-Pilot
                      (opsional) untuk menyusun draf deskripsi capaian kompetensi, rubrik
                      penilaian, atau umpan balik belajar, sistem menerapkan penyamaran data
                      otomatis terlebih dahulu. Seluruh data identitas pribadi peserta didik —
                      termasuk{" "}
                      <strong className="font-semibold text-slate-900">
                        nama lengkap, nama panggilan, NIS/NISN, nomor HP, alamat email, dan nama
                        orang tua/wali
                      </strong>{" "}
                      — disamarkan menjadi placeholder{" "}
                      <code className="rounded border border-slate-200 bg-white px-1.5 py-0.5 font-mono text-xs font-semibold text-slate-800">
                        [NAMA_SISWA]
                      </code>{" "}
                      sebelum dikirim ke layanan AI eksternal.
                    </p>
                  </div>

                  <p>
                    Unduhan atau pengiriman dokumen PDF E-Raport oleh guru, wali kelas, atau
                    orang tua melalui fitur berbagi perangkat berlangsung sepenuhnya atas kendali
                    pengguna yang berwenang.
                  </p>
                </div>
              </div>
            </div>
          </section>

          {/* 5. Keamanan Data & Isolasi Multi-Tenant */}
          <section
            id="keamanan"
            className="scroll-mt-24 rounded-2xl border border-slate-200 bg-white p-6 shadow-sm sm:p-7"
          >
            <div className="flex items-start gap-3.5">
              <div className="flex size-10 shrink-0 items-center justify-center rounded-xl border border-emerald-200 bg-emerald-50 text-emerald-700">
                <LockKeyhole className="size-5" />
              </div>
              <div className="min-w-0 flex-1">
                <h2 className="text-lg font-bold text-slate-900">
                  5. Keamanan Data &amp; Isolasi Multi-Tenant Sekolah
                </h2>
                <p className="mt-0.5 text-xs font-medium text-slate-500">
                  Security Controls, Tenant Isolation &amp; Cryptographic Report Locking
                </p>
                <ul className="mt-4 grid gap-3 sm:grid-cols-2">
                  <li className="rounded-xl border border-slate-200/80 bg-slate-50 p-4">
                    <p className="text-sm font-bold text-slate-900">
                      Enkripsi HTTPS/TLS &amp; Hash Kredensial
                    </p>
                    <p className="mt-1 text-xs leading-relaxed text-slate-600">
                      Seluruh komunikasi browser dan aplikasi Android ke server dienkripsi
                      dengan HTTPS/TLS. Kata sandi di-hash dengan{" "}
                      <code className="font-mono">bcrypt</code> dan token sesi siswa disimpan
                      hanya sebagai hash <code className="font-mono">HMAC-SHA256</code>.
                    </p>
                  </li>
                  <li className="rounded-xl border border-slate-200/80 bg-slate-50 p-4">
                    <p className="text-sm font-bold text-slate-900">
                      Isolasi Multi-Tenant &amp; Anti-IDOR Ketat
                    </p>
                    <p className="mt-1 text-xs leading-relaxed text-slate-600">
                      Setiap kueri dan mutasi dibatasi ketat pada identitas sekolah terverifikasi
                      serta otorisasi peran (penugasan kelas/mapel guru, tautan anak untuk orang
                      tua, dan ruang sesi khusus untuk token siswa).
                    </p>
                  </li>
                  <li className="rounded-xl border border-slate-200/80 bg-slate-50 p-4">
                    <p className="text-sm font-bold text-slate-900">
                      Lampiran Tugas &amp; Media Non-Publik
                    </p>
                    <p className="mt-1 text-xs leading-relaxed text-slate-600">
                      Berkas tugas (PDF/foto) dan materi sekolah divalidasi tipe serta ukurannya,
                      disimpan di penyimpanan privat non-publik, dan hanya dapat diakses melalui
                      sesi terautentikasi atau tautan bertanda tangan berumur pendek.
                    </p>
                  </li>
                  <li className="rounded-xl border border-slate-200/80 bg-slate-50 p-4">
                    <p className="text-sm font-bold text-slate-900">
                      Snapshot E-Raport SHA-256 &amp; Log Audit
                    </p>
                    <p className="mt-1 text-xs leading-relaxed text-slate-600">
                      Rapor final dikunci sebagai snapshot kanonis dengan checksum{" "}
                      <code className="font-mono">SHA-256</code> untuk mencegah perubahan tidak
                      sah. Seluruh finalisasi, pembukaan kunci, dan aktivitas sensitif tercatat
                      pada log audit anti-ubah.
                    </p>
                  </li>
                </ul>
              </div>
            </div>
          </section>

          {/* 6. Retensi & Penghapusan Akun (#hapus-akun) */}
          <section
            id="hapus-akun"
            className="scroll-mt-24 rounded-2xl border border-indigo-200 bg-white p-6 shadow-sm sm:p-7"
          >
            <div className="flex items-start gap-3.5">
              <div className="flex size-10 shrink-0 items-center justify-center rounded-xl border border-indigo-200 bg-indigo-50 text-indigo-700">
                <Trash2 className="size-5" />
              </div>
              <div className="min-w-0 flex-1">
                <h2 className="text-lg font-bold text-slate-900">
                  6. Retensi Data &amp; Cara Pengajuan Penghapusan Akun
                </h2>
                <p className="mt-0.5 text-xs font-medium text-indigo-700">
                  Account &amp; Data Deletion Policy (Google Play Data Safety — Delete Account URL)
                </p>

                <div className="mt-4 space-y-4 text-sm leading-relaxed text-slate-600">
                  <p>
                    Sesuai hak subjek data dalam{" "}
                    <strong className="font-semibold text-slate-900">
                      UU PDP Indonesia (UU No. 27 Tahun 2022)
                    </strong>
                    , pendidik, orang tua/wali, maupun pihak sekolah berhak mengajukan koreksi
                    atau penghapusan akun serta data pribadi melalui langkah berikut:
                  </p>

                  <ol className="list-decimal space-y-2.5 pl-5 text-slate-700">
                    <li>
                      <strong className="font-semibold text-slate-900">
                        Melalui Admin / Operator Sekolah:
                      </strong>{" "}
                      Hubungi Admin sekolah Anda untuk menonaktifkan atau menghapus akun
                      pendidik/orang tua, mencabut token sesi siswa, atau memperbarui data
                      peserta didik secara langsung melalui panel administrasi sekolah.
                    </li>
                    <li>
                      <strong className="font-semibold text-slate-900">
                        Melalui Email Pengembang:
                      </strong>{" "}
                      Kirimkan permintaan ke{" "}
                      <a
                        href="mailto:ufaiz50@gmail.com?subject=Permintaan%20Hapus%20Akun%20-%20Aksara%20Kelas"
                        className="font-bold text-emerald-700 underline underline-offset-4 hover:text-emerald-800"
                      >
                        ufaiz50@gmail.com
                      </a>{" "}
                      dengan subjek{" "}
                      <code className="rounded border border-slate-200 bg-slate-100 px-1.5 py-0.5 text-xs text-slate-800">
                        Permintaan Hapus Akun - Aksara Kelas
                      </code>{" "}
                      dan sertakan nama sekolah, nama lengkap, peran akun, serta username terkait.
                    </li>
                    <li>
                      <strong className="font-semibold text-slate-900">
                        Waktu Pemrosesan:
                      </strong>{" "}
                      Permintaan diverifikasi bersama otoritas sekolah selaku Pengendali Data dan
                      diproses dalam{" "}
                      <strong className="font-semibold text-slate-900 tabular-nums">
                        7–14 hari kerja
                      </strong>
                      .
                    </li>
                  </ol>

                  <div className="rounded-xl border border-slate-200 bg-slate-50 p-4 text-xs leading-relaxed text-slate-600">
                    <p className="font-semibold text-slate-800">
                      Kebijakan Retensi &amp; Kewajiban Arsip Akademik:
                    </p>
                    <p className="mt-1">
                      Data akun pribadi yang disetujui untuk dihapus akan dihapus atau dianonimkan
                      dari sistem aktif setelah verifikasi selesai, dan token sesi siswa yang
                      kedaluwarsa atau dicabut segera tidak berlaku. Arsip E-Raport akademik resmi
                      beserta log audit yang dipersyaratkan satuan pendidikan tetap disimpan
                      sesuai ketentuan masa retensi arsip pendidikan dan peraturan
                      perundang-undangan di Indonesia.
                    </p>
                    <p className="mt-2.5 border-t border-slate-200 pt-2.5 text-[11px] text-slate-600">
                      <strong className="text-slate-800">
                        English Summary (Google Play Review — Account &amp; Data Deletion):
                      </strong>{" "}
                      Educators, parents/guardians, or authorized school administrators may
                      request account and personal data deletion anytime via their School Admin
                      or by emailing{" "}
                      <span className="font-semibold text-slate-800">ufaiz50@gmail.com</span>{" "}
                      with subject{" "}
                      <span className="font-mono text-slate-800">
                        Permintaan Hapus Akun - Aksara Kelas
                      </span>
                      . Requests are verified with the school (Data Controller) and completed
                      within 7–14 business days, while legally mandated academic E-Raport
                      archives and immutable audit trails are retained in accordance with
                      Indonesian education regulations.
                    </p>
                  </div>
                </div>
              </div>
            </div>
          </section>

          {/* 7. Kontak & Pembaruan */}
          <section className="rounded-2xl bg-emerald-900 p-6 text-white shadow-sm sm:p-7">
            <h2 className="text-base font-bold sm:text-lg">
              Pertanyaan Terkait Privasi Data?
            </h2>
            <p className="mt-1.5 text-sm leading-relaxed text-emerald-100">
              Kebijakan Privasi ini dapat diperbarui sewaktu-waktu apabila terdapat pembaruan
              fitur atau penyesuaian regulasi. Jika Anda memiliki pertanyaan mengenai
              perlindungan data pribadi pada Aksara Kelas, silakan hubungi pengembang:
            </p>
            <div className="mt-4 flex flex-wrap items-center gap-3">
              <a
                href="mailto:ufaiz50@gmail.com?subject=Pertanyaan%20Privasi%20Aksara%20Kelas"
                className="inline-flex items-center gap-2 rounded-xl bg-white px-4 py-2.5 text-sm font-bold text-emerald-900 shadow-sm transition duration-150 hover:bg-emerald-50"
              >
                <Mail className="size-4" />
                ufaiz50@gmail.com
              </a>
              <Link
                href="/login"
                className="inline-flex items-center gap-2 rounded-xl bg-emerald-800 px-4 py-2.5 text-sm font-semibold text-white ring-1 ring-emerald-700 transition duration-150 hover:bg-emerald-700"
              >
                Kembali ke Halaman Masuk
              </Link>
            </div>
          </section>
        </div>

        <footer className="mt-10 border-t border-slate-200 pt-6 text-center text-xs font-medium text-slate-500">
          © {new Date().getFullYear()} Aksara Kelas · LMS &amp; E-Raport SD–SMP–SMA ·
          aksarakelas.my.id
        </footer>
      </main>
    </div>
  );
}
