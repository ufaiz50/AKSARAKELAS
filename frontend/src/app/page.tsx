"use client";

import Link from "next/link";
import { useEffect, useSyncExternalStore } from "react";
import { useRouter } from "next/navigation";
import { auth } from "@/lib/auth";
import { trySilentRefresh } from "@/lib/api/client";
import {
  ArrowRight,
  BookOpen,
  Calculator,
  CheckCircle2,
  KeyRound,
  ShieldCheck,
} from "lucide-react";

const SAMPLE_SUBJECTS = [
  {
    mapel: "Matematika",
    desc: "Menguasai persamaan linear & penalaran aljabar Fase D",
    score: "90",
    badge: "Tuntas",
  },
  {
    mapel: "Bahasa Indonesia",
    desc: "Sangat baik menyusun teks eksplanasi dan diskusi kritis",
    score: "92",
    badge: "Tuntas",
  },
  {
    mapel: "Ilmu Pengetahuan Alam",
    desc: "Terampil merancang percobaan ilmiah & analisis data",
    score: "87",
    badge: "Tuntas",
  },
] as const;

const emptySubscribe = () => () => {};
const getClientSnapshot = () => true;
const getServerSnapshot = () => false;

export default function HomePage() {
  const router = useRouter();
  const mounted = useSyncExternalStore(emptySubscribe, getClientSnapshot, getServerSnapshot);

  useEffect(() => {
    let active = true;
    if (auth.isLoggedIn()) {
      router.replace("/dashboard");
      return () => {
        active = false;
      };
    }

    void trySilentRefresh().then((ok) => {
      if (active && ok) {
        router.replace("/dashboard");
      }
    });

    return () => {
      active = false;
    };
  }, [router]);

  if (!mounted) return null;

  return (
    <div className="min-h-screen overflow-hidden bg-[#FAF7F2] font-sans text-[#1C1917] selection:bg-[#FFEDD5] selection:text-[#7C2D12]">
      <header className="relative z-10 border-b border-[#E7DFD3] bg-[#FAF7F2]/95 backdrop-blur-md">
        <div className="mx-auto flex h-16 max-w-6xl items-center justify-between px-5 sm:px-8">
          <Link href="/" className="flex items-center gap-2.5" aria-label="Aksara Kelas beranda">
            {/* eslint-disable-next-line @next/next/no-img-element */}
            <img
              src="/logo.svg"
              alt="Aksara Kelas"
              className="size-9 rounded-xl object-contain"
            />
            <div>
              <span className="block font-display text-lg font-bold leading-none tracking-tight text-[#1C1917]">
                Aksara Kelas
              </span>
              <span className="mt-0.5 block text-[11px] font-semibold text-[#9A3412]">
                LMS &amp; E-Raport SD · SMP · SMA
              </span>
            </div>
          </Link>
          <div className="flex items-center gap-2.5">
            <Link
              href="/join"
              className="hidden rounded-xl border border-[#E7DFD3] bg-white px-4 py-2 text-xs font-semibold text-[#57534E] transition hover:border-[#FDBA74] hover:bg-[#FFF3EB] hover:text-[#9A3412] sm:inline-flex sm:text-sm"
            >
              Token Siswa
            </Link>
            <Link
              href="/login"
              className="rounded-xl bg-[#C2410C] px-5 py-2 text-sm font-semibold text-white shadow-xs transition hover:bg-[#9A3412]"
            >
              Masuk
            </Link>
          </div>
        </div>
      </header>

      <main className="mx-auto max-w-6xl px-5 pb-20 pt-14 sm:px-8 sm:pt-20">
        <section className="mx-auto mb-14 max-w-3xl text-center sm:mb-16">
          <div className="mb-6 inline-flex items-center gap-2 rounded-full border border-[#FDBA74] bg-[#FFF3EB] px-4 py-1.5 text-xs font-bold tracking-wide text-[#9A3412]">
            <span className="size-2 rounded-full bg-[#C2410C]" />
            KURIKULUM MERDEKA FASE A–F · SD, SMP &amp; SMA
          </div>
          <h1 className="font-display text-4xl font-semibold leading-[1.1] tracking-tight text-[#1C1917] sm:text-5xl md:text-[3.5rem]">
            Ruang Belajar Hangat,
            <span className="mt-1 block text-[#C2410C]">E-Raport Presisi.</span>
          </h1>
          <p className="mx-auto mt-5 max-w-2xl text-base leading-7 text-[#57534E] sm:text-lg sm:leading-8">
            Satukan kelas virtual, tugas, ujian CBT aman, buku nilai berbobot, dan cetak rapor
            resmi Kurikulum Merdeka dalam satu ruang kerja yang nyaman untuk guru, siswa, dan orang
            tua.
          </p>
          <div className="mt-8 flex flex-col items-center justify-center gap-3 sm:flex-row">
            <Link
              href="/login"
              className="group inline-flex min-h-12 items-center justify-center gap-2 rounded-xl bg-[#C2410C] px-6 py-3 text-sm font-bold text-white shadow-lg shadow-[#C2410C]/20 transition hover:-translate-y-0.5 hover:bg-[#9A3412] sm:text-base"
            >
              Masuk ke Aksara Kelas
              <ArrowRight className="size-4 transition-transform group-hover:translate-x-1" />
            </Link>
            <Link
              href="/join"
              className="inline-flex min-h-12 items-center justify-center gap-2 rounded-xl border border-[#FDBA74] bg-white px-6 py-3 text-sm font-bold text-[#9A3412] shadow-xs transition hover:-translate-y-0.5 hover:bg-[#FFF3EB] sm:text-base"
            >
              <KeyRound className="size-4" />
              Masuk Siswa via Token Sesi
            </Link>
          </div>
        </section>

        {/* Workspace Preview */}
        <section aria-label="Pratinjau ruang kerja Aksara Kelas" className="relative mx-auto max-w-5xl">
          <div className="overflow-hidden rounded-3xl border border-[#E7DFD3] bg-white shadow-2xl shadow-stone-900/10">
            <div className="flex items-center justify-between border-b border-[#E7DFD3] bg-[#FAF7F2] px-5 py-3.5">
              <div className="flex items-center gap-2.5">
                {/* eslint-disable-next-line @next/next/no-img-element */}
                <img src="/logo.svg" alt="" className="size-7 rounded-lg object-contain" />
                <span className="font-display text-sm font-bold text-[#1C1917]">Aksara Kelas</span>
                <span className="hidden rounded-md border border-[#FDBA74] bg-[#FFF3EB] px-1.5 py-0.5 text-[10px] font-bold text-[#9A3412] sm:inline">
                  SMP
                </span>
              </div>
              <div className="hidden items-center gap-4 text-xs font-semibold text-[#57534E] sm:flex">
                <span>Beranda</span>
                <span>Kelas Virtual</span>
                <span className="border-b-2 border-[#C2410C] pb-0.5 text-[#9A3412]">
                  Buku Nilai
                </span>
                <span>E-Raport</span>
              </div>
              <span className="inline-flex items-center gap-1.5 rounded-full border border-emerald-200 bg-emerald-50 px-2.5 py-1 text-[11px] font-semibold text-emerald-800">
                <span className="size-1.5 rounded-full bg-[#C2410C]" /> Snapshot SHA-256
              </span>
            </div>

            <div className="grid gap-5 bg-[#FAF7F2]/60 p-5 sm:p-6 lg:grid-cols-[1.05fr_1.95fr]">
              <div className="space-y-4">
                <div className="rounded-2xl border border-[#E7DFD3] bg-white p-5">
                  <p className="text-xs font-bold uppercase tracking-wider text-[#78716C]">
                    Rombel Aktif
                  </p>
                  <h2 className="mt-1 font-display text-xl font-bold text-[#1C1917]">
                    Kelas VIII-A · Fase D
                  </h2>
                  <p className="mt-0.5 text-xs text-[#57534E]">SMP Negeri 4 Nusantara</p>
                  <div className="mt-4 flex items-baseline justify-between border-t border-[#F4EDE2] pt-3">
                    <span className="text-xs font-medium text-[#57534E]">Rata-rata Semester</span>
                    <span className="font-mono text-2xl font-bold text-[#C2410C] tabular-nums">
                      89.7
                    </span>
                  </div>
                </div>

                <div className="rounded-2xl border border-[#E7DFD3] bg-white p-5">
                  <p className="text-xs font-bold uppercase tracking-wider text-[#78716C]">
                    Formula Bobot Nilai
                  </p>
                  <div className="mt-3 grid grid-cols-3 gap-2 text-center font-mono text-xs">
                    <div className="rounded-xl border border-[#E7DFD3] bg-[#FAF7F2] p-2.5">
                      <div className="font-sans text-[10px] font-semibold text-[#78716C]">
                        Formatif
                      </div>
                      <div className="mt-0.5 font-bold text-[#1C1917]">40%</div>
                    </div>
                    <div className="rounded-xl border border-[#E7DFD3] bg-[#FAF7F2] p-2.5">
                      <div className="font-sans text-[10px] font-semibold text-[#78716C]">
                        Sumatif
                      </div>
                      <div className="mt-0.5 font-bold text-[#1C1917]">35%</div>
                    </div>
                    <div className="rounded-xl border border-[#FDBA74] bg-[#FFF3EB] p-2.5">
                      <div className="font-sans text-[10px] font-semibold text-[#9A3412]">
                        SAS/SAT
                      </div>
                      <div className="mt-0.5 font-bold text-[#9A3412]">25%</div>
                    </div>
                  </div>
                </div>
              </div>

              <div className="rounded-2xl border border-[#E7DFD3] bg-white p-5">
                <div className="mb-3 flex items-center justify-between">
                  <h3 className="font-display text-base font-bold text-[#1C1917]">
                    Ringkasan Capaian Intrakurikuler
                  </h3>
                  <span className="text-xs font-medium text-[#78716C]">Ilustrasi data</span>
                </div>
                <div className="divide-y divide-[#F4EDE2]">
                  {SAMPLE_SUBJECTS.map((item) => (
                    <div
                      key={item.mapel}
                      className="flex items-center justify-between gap-4 py-3.5"
                    >
                      <div className="min-w-0">
                        <p className="text-sm font-bold text-[#1C1917]">{item.mapel}</p>
                        <p className="mt-0.5 truncate text-xs text-[#57534E]">{item.desc}</p>
                      </div>
                      <div className="flex shrink-0 items-center gap-2">
                        <span className="rounded-full border border-emerald-200 bg-emerald-50 px-2.5 py-0.5 text-[11px] font-semibold text-emerald-800">
                          {item.badge}
                        </span>
                        <span className="rounded-xl border border-[#FDBA74] bg-[#FFF3EB] px-3 py-1 font-mono text-sm font-bold text-[#9A3412] tabular-nums">
                          {item.score}
                        </span>
                      </div>
                    </div>
                  ))}
                </div>
              </div>
            </div>
          </div>
        </section>

        {/* Core Pillars */}
        <section className="mx-auto mt-16 grid max-w-5xl gap-5 sm:grid-cols-3">
          {[
            {
              icon: <BookOpen className="size-5" />,
              title: "Kelas Virtual & CBT Aman",
              text: "Distribusi materi, tugas lampiran PDF/foto, presensi sesi, dan kuis CBT dengan timer server.",
            },
            {
              icon: <Calculator className="size-5" />,
              title: "Buku Nilai Berbobot",
              text: "Input nilai secepat spreadsheet dengan navigasi keyboard dan pratinjau nilai akhir otomatis.",
            },
            {
              icon: <ShieldCheck className="size-5" />,
              title: "E-Raport Terkunci SHA-256",
              text: "Cetak rapor A4/F4 Kurikulum Merdeka Fase A–F dengan snapshot anti-ubah dan log audit lengkap.",
            },
          ].map((item) => (
            <div
              key={item.title}
              className="rounded-2xl border border-[#E7DFD3] bg-white p-6 transition hover:border-[#FDBA74]"
            >
              <span className="flex size-10 items-center justify-center rounded-xl border border-[#FDBA74] bg-[#FFF3EB] text-[#C2410C]">
                {item.icon}
              </span>
              <h2 className="mt-4 font-display text-base font-bold text-[#1C1917]">{item.title}</h2>
              <p className="mt-1.5 text-sm leading-6 text-[#57534E]">{item.text}</p>
            </div>
          ))}
        </section>
      </main>

      <footer className="border-t border-[#E7DFD3] bg-white px-5 py-6 text-center text-xs font-medium text-[#78716C]">
        <div className="inline-flex items-center gap-2">
          <CheckCircle2 className="size-3.5 text-[#C2410C]" />
          <span>© {new Date().getFullYear()} Aksara Kelas · LMS &amp; E-Raport SD–SMP–SMA</span>
          <span>·</span>
          <Link href="/privacy-policy" className="hover:text-[#9A3412] hover:underline">
            Kebijakan Privasi
          </Link>
        </div>
      </footer>
    </div>
  );
}
