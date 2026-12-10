import type { Metadata } from "next";
import Image from "next/image";
import Link from "next/link";
import {
  ArrowLeft,
  Camera,
  Database,
  FileCheck2,
  LockKeyhole,
  Mail,
  ShieldCheck,
  Trash2,
  UserCheck,
  Users,
} from "lucide-react";

export const metadata: Metadata = {
  title: "Kebijakan Privasi — Aksara Kelas",
  description:
    "Kebijakan Privasi resmi aplikasi Aksara Kelas — LMS & E-Raport SD–SMA sesuai UU PDP Indonesia (UU No. 27 Tahun 2022) dan persyaratan Google Play Store.",
};

const QUICK_LINKS = [
  { href: "#identitas", label: "Identitas Aplikasi" },
  { href: "#sasaran-pengguna", label: "Sasaran Pengguna" },
  { href: "#data-dikumpulkan", label: "Data & Izin Kamera" },
  { href: "#pihak-ketiga", label: "Pembagian Data" },
  { href: "#keamanan", label: "Keamanan & Isolasi" },
  { href: "#hapus-akun", label: "Hapus Akun & Data" },
] as const;

export default function PrivacyPolicyPage() {
  return (
    <div className="min-h-screen bg-[#f7f9f7] font-sans text-slate-800 antialiased selection:bg-emerald-100 selection:text-emerald-950">
      {/* Header */}
      <header className="sticky top-0 z-30 border-b border-slate-200/80 bg-white/95 backdrop-blur">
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
                LMS &amp; E-Raport SD–SMA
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

      <main className="mx-auto max-w-4xl px-4 pb-16 pt-8 sm:px-6 sm:pt-12 lg:px-8">
        {/* Hero */}
        <section className="rounded-3xl border border-emerald-100 bg-gradient-to-br from-white via-emerald-50/40 to-indigo-50/30 p-6 shadow-sm ring-1 ring-slate-100 sm:p-8">
          <div className="inline-flex items-center gap-2 rounded-full border border-emerald-200 bg-emerald-50 px-3.5 py-1 text-xs font-bold text-emerald-800">
            <ShieldCheck className="size-4" />
            KEBIJAKAN PRIVASI · PRIVACY POLICY
          </div>

          <h1 className="mt-4 text-2xl font-bold tracking-tight text-slate-900 sm:text-3xl">
            Kebijakan Privasi Aksara Kelas
          </h1>
          <p className="mt-2 text-sm font-medium text-indigo-700">
            Official Privacy Policy for Aksara Kelas (LMS &amp; E-Raport SD–SMA) — Android
            Package{" "}
            <code className="rounded bg-indigo-50 px-1.5 py-0.5 font-mono text-xs text-indigo-800 ring-1 ring-indigo-100">
              id.my.aksarakelas.mobile
            </code>
          </p>
          <p className="mt-4 text-sm leading-relaxed text-slate-600 sm:text-base">
            Dokumen ini menjelaskan bagaimana platform web dan aplikasi mobile{" "}
            <strong className="font-semibold text-slate-900">Aksara Kelas</strong>{" "}
            mengumpulkan, menggunakan, menyimpan, dan melindungi data pribadi sesuai
            ketentuan{" "}
            <strong className="font-semibold text-slate-900">
              Undang-Undang Pelindungan Data Pribadi (UU PDP No. 27 Tahun 2022)
            </strong>{" "}
            Republik Indonesia serta standar privasi Google Play Store.
          </p>

          <div className="mt-5 flex flex-wrap items-center gap-3 text-xs font-medium text-slate-500">
            <span className="rounded-lg bg-white px-3 py-1.5 ring-1 ring-slate-200/80">
              Pembaruan Terakhir: 4 Desember 2026
            </span>
            <span className="rounded-lg bg-white px-3 py-1.5 ring-1 ring-slate-200/80">
              Domain: https://aksarakelas.my.id
            </span>
            <a
              href="mailto:ufaiz50@gmail.com"
              className="inline-flex items-center gap-1.5 rounded-lg bg-white px-3 py-1.5 text-emerald-700 ring-1 ring-emerald-200 transition duration-150 hover:bg-emerald-50"
            >
              <Mail className="size-3.5" />
              ufaiz50@gmail.com
            </a>
          </div>

          {/* Quick Jump Pills */}
          <nav
            aria-label="Navigasi bagian kebijakan privasi"
            className="mt-6 flex flex-wrap gap-2 border-t border-slate-200/70 pt-5"
          >
            {QUICK_LINKS.map((item) => (
              <a
                key={item.href}
                href={item.href}
                className="rounded-full bg-white px-3 py-1.5 text-xs font-semibold text-slate-700 ring-1 ring-slate-200 transition duration-150 hover:border-emerald-300 hover:bg-emerald-50 hover:text-emerald-800"
              >
                {item.label}
              </a>
            ))}
          </nav>
        </section>

        <div className="mt-8 space-y-6">
          {/* 1. Identitas Aplikasi & Pengembang */}
          <section
            id="identitas"
            className="scroll-mt-24 rounded-2xl bg-white p-6 shadow-sm ring-1 ring-slate-200/80 sm:p-7"
          >
            <div className="flex items-start gap-3.5">
              <div className="flex size-10 shrink-0 items-center justify-center rounded-xl bg-emerald-50 text-emerald-700 ring-1 ring-emerald-100">
                <FileCheck2 className="size-5" />
              </div>
              <div className="min-w-0 flex-1">
                <h2 className="text-lg font-bold text-slate-900">
                  1. Identitas Aplikasi &amp; Pengembang
                </h2>
                <p className="mt-1 text-xs font-medium text-slate-500">
                  App &amp; Developer Identity
                </p>
                <div className="mt-4 grid gap-3 sm:grid-cols-2">
                  <div className="rounded-xl bg-slate-50 p-3.5 ring-1 ring-slate-100">
                    <p className="text-xs font-medium text-slate-500">Nama Aplikasi</p>
                    <p className="mt-0.5 text-sm font-bold text-slate-900">
                      Aksara Kelas — LMS &amp; E-Raport SD–SMA
                    </p>
                  </div>
                  <div className="rounded-xl bg-slate-50 p-3.5 ring-1 ring-slate-100">
                    <p className="text-xs font-medium text-slate-500">ID Paket Android</p>
                    <p className="mt-0.5 font-mono text-sm font-semibold text-slate-900">
                      id.my.aksarakelas.mobile
                    </p>
                  </div>
                  <div className="rounded-xl bg-slate-50 p-3.5 ring-1 ring-slate-100">
                    <p className="text-xs font-medium text-slate-500">Layanan Web Resmi</p>
                    <p className="mt-0.5 text-sm font-semibold text-slate-900">
                      https://aksarakelas.my.id
                    </p>
                  </div>
                  <div className="rounded-xl bg-slate-50 p-3.5 ring-1 ring-slate-100">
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

          {/* 2. Sasaran Pengguna & Kebijakan Anak */}
          <section
            id="sasaran-pengguna"
            className="scroll-mt-24 rounded-2xl bg-white p-6 shadow-sm ring-1 ring-slate-200/80 sm:p-7"
          >
            <div className="flex items-start gap-3.5">
              <div className="flex size-10 shrink-0 items-center justify-center rounded-xl bg-indigo-50 text-indigo-700 ring-1 ring-indigo-100">
                <Users className="size-5" />
              </div>
              <div className="min-w-0 flex-1">
                <h2 className="text-lg font-bold text-slate-900">
                  2. Sasaran Pengguna &amp; Perlindungan Anak
                </h2>
                <p className="mt-1 text-xs font-medium text-slate-500">
                  Target Audience — Educators &amp; School Administrators Only (Not for Children Under 13)
                </p>
                <div className="mt-4 space-y-3 text-sm leading-relaxed text-slate-600">
                  <p>
                    Aksara Kelas dirancang{" "}
                    <strong className="font-semibold text-slate-900">
                      secara eksklusif untuk Pendidik (Guru, Wali Kelas, Kepala Sekolah)
                      serta Admin/Operator Sekolah
                    </strong>{" "}
                    pada satuan pendidikan jenjang SD–SMA.
                  </p>
                  <div className="rounded-xl border border-amber-200 bg-amber-50/70 p-4 text-sm text-amber-950">
                    <p className="font-semibold">
                      Aplikasi ini TIDAK ditujukan untuk dan TIDAK digunakan secara langsung
                      oleh anak-anak di bawah usia 13 tahun.
                    </p>
                    <p className="mt-1 text-xs leading-relaxed text-amber-900">
                      Akun login hanya diterbitkan oleh Administrator Sekolah untuk tenaga
                      pendidik dan staf resmi sekolah. Data peserta didik diinput dan
                      dikelola oleh pihak sekolah selaku Pengendali Data guna penyusunan
                      laporan perkembangan resmi (Rapor Kurikulum Merdeka Fase Pondasi).
                    </p>
                  </div>
                </div>
              </div>
            </div>
          </section>

          {/* 3. Data yang Dikumpulkan & Tujuan */}
          <section
            id="data-dikumpulkan"
            className="scroll-mt-24 rounded-2xl bg-white p-6 shadow-sm ring-1 ring-slate-200/80 sm:p-7"
          >
            <div className="flex items-start gap-3.5">
              <div className="flex size-10 shrink-0 items-center justify-center rounded-xl bg-sky-50 text-sky-700 ring-1 ring-sky-100">
                <Database className="size-5" />
              </div>
              <div className="min-w-0 flex-1">
                <h2 className="text-lg font-bold text-slate-900">
                  3. Data yang Dikumpulkan, Izin Perangkat &amp; Tujuan Penggunaan
                </h2>
                <p className="mt-1 text-xs font-medium text-slate-500">
                  Data Collected, Device Permissions &amp; Processing Purposes
                </p>

                <div className="mt-4 space-y-4">
                  {/* A. Akun Pendidik */}
                  <div className="rounded-xl border border-slate-100 bg-slate-50/70 p-4">
                    <div className="flex items-center gap-2 text-sm font-bold text-slate-900">
                      <UserCheck className="size-4 text-emerald-700" />
                      A. Data Akun Pendidik &amp; Admin Sekolah
                    </div>
                    <ul className="mt-2 list-disc space-y-1.5 pl-5 text-sm leading-relaxed text-slate-600">
                      <li>
                        <strong className="font-semibold text-slate-800">Jenis data:</strong>{" "}
                        nama lengkap, username, NIP/NUPTK (opsional), alamat email (opsional),
                        nomor HP (opsional), foto profil (opsional), serta kata sandi yang
                        disimpan dalam bentuk hash terenkripsi (<code className="text-xs">bcrypt</code>).
                      </li>
                      <li>
                        <strong className="font-semibold text-slate-800">Tujuan:</strong>{" "}
                        autentikasi masuk, otorisasi peran (Guru / Admin / Kepala Sekolah),
                        dan atribusi resmi penandatanganan rapor serta log audit aktivitas.
                      </li>
                    </ul>
                  </div>

                  {/* B. Catatan Pendidikan */}
                  <div className="rounded-xl border border-slate-100 bg-slate-50/70 p-4">
                    <div className="flex items-center gap-2 text-sm font-bold text-slate-900">
                      <FileCheck2 className="size-4 text-indigo-700" />
                      B. Catatan Pendidikan yang Dikelola Sekolah
                    </div>
                    <ul className="mt-2 list-disc space-y-1.5 pl-5 text-sm leading-relaxed text-slate-600">
                      <li>
                        <strong className="font-semibold text-slate-800">Jenis data:</strong>{" "}
                        identitas peserta didik (nama, NIS/NISN, kelas, data orang tua/wali),
                        nilai capaian perkembangan (BB, MB, BSH, BSB), foto bukti kegiatan
                        belajar, catatan pertumbuhan &amp; kesehatan fisik (tinggi/berat badan,
                        lingkar kepala), absensi, catatan wali kelas, dan narasi perkembangan
                        rapor.
                      </li>
                      <li>
                        <strong className="font-semibold text-slate-800">Tujuan:</strong>{" "}
                        penilaian pembelajaran dan pencetakan dokumen E-Raport Kurikulum
                        Merdeka Fase Pondasi khusus pada lingkungan sekolah masing-masing.
                      </li>
                    </ul>
                  </div>

                  {/* C. Izin Perangkat */}
                  <div className="rounded-xl border border-emerald-100 bg-emerald-50/50 p-4">
                    <div className="flex items-center gap-2 text-sm font-bold text-slate-900">
                      <Camera className="size-4 text-emerald-700" />
                      C. Izin Perangkat (Kamera &amp; Galeri Foto)
                    </div>
                    <ul className="mt-2 list-disc space-y-1.5 pl-5 text-sm leading-relaxed text-slate-700">
                      <li>
                        Izin kamera (<code className="text-xs">android.permission.CAMERA</code>)
                        dan pemilih galeri foto digunakan{" "}
                        <strong className="font-semibold text-slate-900">
                          HANYA ketika guru secara eksplisit
                        </strong>{" "}
                        memilih atau mengambil foto dokumentasi bukti kegiatan belajar anak
                        maupun foto profil pendidik.
                      </li>
                      <li>
                        Aplikasi{" "}
                        <strong className="font-semibold text-slate-900">tidak pernah</strong>{" "}
                        mengambil gambar di latar belakang, tidak mengakses lokasi GPS, tidak
                        mengakses daftar kontak, dan tidak mengumpulkan Advertising ID.
                      </li>
                    </ul>
                  </div>
                </div>
              </div>
            </div>
          </section>

          {/* 4. Pembagian Data & Pihak Ketiga */}
          <section
            id="pihak-ketiga"
            className="scroll-mt-24 rounded-2xl bg-white p-6 shadow-sm ring-1 ring-slate-200/80 sm:p-7"
          >
            <div className="flex items-start gap-3.5">
              <div className="flex size-10 shrink-0 items-center justify-center rounded-xl bg-rose-50 text-rose-700 ring-1 ring-rose-100">
                <ShieldCheck className="size-5" />
              </div>
              <div className="min-w-0 flex-1">
                <h2 className="text-lg font-bold text-slate-900">
                  4. Pembagian Data &amp; Layanan Pihak Ketiga
                </h2>
                <p className="mt-1 text-xs font-medium text-slate-500">
                  Data Sharing, No Advertising &amp; Optional AI Narrative Helper
                </p>
                <div className="mt-4 space-y-3 text-sm leading-relaxed text-slate-600">
                  <p>
                    <strong className="font-semibold text-slate-900">
                      Data TIDAK pernah dijual, disewakan, atau dibagikan kepada pihak ketiga
                      untuk keperluan iklan, pelacakan lintas aplikasi, maupun analitik
                      komersial.
                    </strong>
                  </p>
                  <p>
                    Apabila guru secara sadar menekan tombol fitur bantuan penyusunan narasi
                    cerdas (opsional), sistem hanya memproses ringkasan capaian indikator yang{" "}
                    <strong className="font-semibold text-slate-900">
                      telah dianonimkan
                    </strong>{" "}
                    (tanpa nama asli anak, NISN, atau data identitas pribadi lainnya).
                  </p>
                  <p>
                    Pengiriman PDF rapor oleh guru melalui tombol &ldquo;Bagikan&rdquo; ke
                    WhatsApp atau aplikasi lain dilakukan secara langsung atas kendali perangkat
                    guru kepada orang tua/wali murid terkait.
                  </p>
                </div>
              </div>
            </div>
          </section>

          {/* 5. Keamanan & Isolasi Tenant */}
          <section
            id="keamanan"
            className="scroll-mt-24 rounded-2xl bg-white p-6 shadow-sm ring-1 ring-slate-200/80 sm:p-7"
          >
            <div className="flex items-start gap-3.5">
              <div className="flex size-10 shrink-0 items-center justify-center rounded-xl bg-emerald-50 text-emerald-700 ring-1 ring-emerald-100">
                <LockKeyhole className="size-5" />
              </div>
              <div className="min-w-0 flex-1">
                <h2 className="text-lg font-bold text-slate-900">
                  5. Keamanan Data &amp; Isolasi Multi-Tenant Sekolah
                </h2>
                <p className="mt-1 text-xs font-medium text-slate-500">
                  Security Controls &amp; Per-School Tenant Isolation
                </p>
                <ul className="mt-4 grid gap-3 sm:grid-cols-2">
                  <li className="rounded-xl bg-slate-50 p-4 ring-1 ring-slate-100">
                    <p className="text-sm font-bold text-slate-900">
                      Enkripsi HTTPS/TLS
                    </p>
                    <p className="mt-1 text-xs leading-relaxed text-slate-600">
                      Seluruh komunikasi antara browser/aplikasi Android dan server dienkripsi
                      menggunakan protokol HTTPS/TLS yang aman.
                    </p>
                  </li>
                  <li className="rounded-xl bg-slate-50 p-4 ring-1 ring-slate-100">
                    <p className="text-sm font-bold text-slate-900">
                      Isolasi Multi-Tenant Ketat
                    </p>
                    <p className="mt-1 text-xs leading-relaxed text-slate-600">
                      Setiap sekolah memiliki batas isolasi data sendiri; guru dan admin hanya
                      dapat mengakses data siswa di sekolahnya sendiri.
                    </p>
                  </li>
                  <li className="rounded-xl bg-slate-50 p-4 ring-1 ring-slate-100">
                    <p className="text-sm font-bold text-slate-900">
                      Foto Non-Publik Terautentikasi
                    </p>
                    <p className="mt-1 text-xs leading-relaxed text-slate-600">
                      Foto kegiatan siswa tidak dipublikasikan di URL terbuka dan hanya dapat
                      diakses oleh sesi terautentikasi dari sekolah terkait.
                    </p>
                  </li>
                  <li className="rounded-xl bg-slate-50 p-4 ring-1 ring-slate-100">
                    <p className="text-sm font-bold text-slate-900">
                      Jejak Audit Anti-Ubah
                    </p>
                    <p className="mt-1 text-xs leading-relaxed text-slate-600">
                      Perubahan data penting, penguncian rapor final, serta akses pendampingan
                      tercatat dalam log audit untuk menjaga integritas arsip sekolah.
                    </p>
                  </li>
                </ul>
              </div>
            </div>
          </section>

          {/* 6. Retensi & Penghapusan Akun (#hapus-akun) */}
          <section
            id="hapus-akun"
            className="scroll-mt-24 rounded-2xl border border-indigo-200 bg-white p-6 shadow-sm ring-1 ring-indigo-100 sm:p-7"
          >
            <div className="flex items-start gap-3.5">
              <div className="flex size-10 shrink-0 items-center justify-center rounded-xl bg-indigo-50 text-indigo-700 ring-1 ring-indigo-100">
                <Trash2 className="size-5" />
              </div>
              <div className="min-w-0 flex-1">
                <h2 className="text-lg font-bold text-slate-900">
                  6. Retensi Data &amp; Cara Pengajuan Penghapusan Akun
                </h2>
                <p className="mt-1 text-xs font-medium text-indigo-700">
                  Account &amp; Data Deletion Policy (Google Play Data Safety — Delete Account URL)
                </p>

                <div className="mt-4 space-y-4 text-sm leading-relaxed text-slate-600">
                  <p>
                    Sesuai hak subjek data dalam{" "}
                    <strong className="font-semibold text-slate-900">UU PDP Indonesia</strong>,
                    pendidik maupun pihak sekolah berhak mengajukan koreksi atau penghapusan
                    akun dan data pribadi melalui salah satu langkah berikut:
                  </p>

                  <ol className="list-decimal space-y-2.5 pl-5 text-slate-700">
                    <li>
                      <strong className="font-semibold text-slate-900">
                        Melalui Admin / Operator Sekolah:
                      </strong>{" "}
                      Hubungi Admin sekolah Anda untuk menonaktifkan atau menghapus akun guru
                      dan memperbarui data sekolah secara langsung melalui panel administrasi.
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
                      <code className="rounded bg-slate-100 px-1.5 py-0.5 text-xs text-slate-800">
                        Permintaan Hapus Akun - Aksara Kelas
                      </code>{" "}
                      dan sertakan nama sekolah, nama lengkap, serta username akun terkait.
                    </li>
                    <li>
                      <strong className="font-semibold text-slate-900">
                        Waktu Pemrosesan:
                      </strong>{" "}
                      Permintaan akan diverifikasi bersama otoritas sekolah bersangkutan dan
                      diproses dalam{" "}
                      <strong className="font-semibold text-slate-900">
                        7–14 hari kerja
                      </strong>
                      .
                    </li>
                  </ol>

                  <div className="rounded-xl bg-slate-50 p-4 text-xs leading-relaxed text-slate-600 ring-1 ring-slate-200/80">
                    <p className="font-semibold text-slate-800">
                      Kebijakan Retensi &amp; Kewajiban Arsip Akademik:
                    </p>
                    <p className="mt-1">
                      Data akun pribadi pendidik yang dihapus akan dihapus atau dianonimkan dari
                      sistem aktif setelah verifikasi selesai. Namun, arsip rapor akademik resmi
                      peserta didik dan catatan audit yang dipersyaratkan oleh lembaga sekolah
                      tetap disimpan sesuai masa retensi arsip pendidikan dan peraturan
                      perundang-undangan yang berlaku di Indonesia.
                    </p>
                    <p className="mt-2 border-t border-slate-200 pt-2 text-[11px] text-slate-500">
                      <strong className="text-slate-700">English Summary (Play Review):</strong>{" "}
                      Educators or school administrators may request account and personal data
                      deletion anytime via their School Admin or by emailing{" "}
                      <span className="font-semibold text-slate-700">ufaiz50@gmail.com</span>.
                      Requests are verified with the authorized school and fulfilled within 7–14
                      business days, subject to mandatory academic archive retention laws.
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

        <footer className="mt-10 border-t border-slate-200/80 pt-6 text-center text-xs font-medium text-slate-500">
          © {new Date().getFullYear()} Aksara Kelas · LMS &amp; E-Raport SD–SMA ·
          aksarakelas.my.id
        </footer>
      </main>
    </div>
  );
}
