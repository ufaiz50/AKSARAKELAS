"use client";

import Link from "next/link";
import { useEffect, useSyncExternalStore } from "react";
import { useRouter } from "next/navigation";
import { auth } from "@/lib/auth";
import { trySilentRefresh } from "@/lib/api/client";
import {
  ArrowRight,
  BookOpenCheck,
  Check,
  ClipboardList,
  GraduationCap,
  Heart,
  PlayCircle,
  Users,
} from "lucide-react";

const indicators = [
  { label: "Nilai agama dan budi pekerti", value: "BSH", tone: "bg-sky-50 text-sky-700 ring-sky-200" },
  { label: "Jati diri dan kemandirian", value: "BSB", tone: "bg-emerald-50 text-emerald-700 ring-emerald-200" },
  { label: "Dasar-dasar literasi", value: "MB", tone: "bg-amber-50 text-amber-700 ring-amber-200" },
];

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
    <div className="min-h-screen overflow-hidden bg-[#fafbf9] font-sans text-slate-800 selection:bg-emerald-100 selection:text-emerald-950">
      <header className="relative z-10 border-b border-slate-200/80 bg-white/90">
        <div className="mx-auto flex h-[68px] max-w-6xl items-center justify-between px-5 sm:px-8">
          <Link href="/" className="flex items-center gap-2.5" aria-label="Aksara Kelas beranda">
            <span className="flex size-9 items-center justify-center rounded-xl bg-emerald-800 text-white"><GraduationCap className="size-5" /></span>
            <span className="text-lg font-bold tracking-tight text-slate-900">Aksara Kelas</span>
          </Link>
          <Link href="/login" className="rounded-lg bg-slate-900 px-5 py-2.5 text-sm font-semibold text-white transition hover:bg-emerald-900 focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-emerald-700">Masuk</Link>
        </div>
      </header>

      <main className="mx-auto max-w-6xl px-5 pb-20 pt-14 sm:px-8 sm:pt-20">
        <section className="mx-auto mb-14 max-w-3xl text-center sm:mb-16">
          <div className="mb-6 inline-flex items-center gap-2 rounded-full border border-emerald-200 bg-emerald-50 px-3.5 py-1.5 text-xs font-semibold tracking-wide text-emerald-900 sm:text-sm">
            <span className="size-2 rounded-full bg-emerald-700" />
            RAPOR PAUD · KURIKULUM MERDEKA FASE PONDASI
          </div>
          <h1 className="text-4xl font-bold leading-[1.12] tracking-tight text-slate-900 sm:text-5xl md:text-[3.6rem]">
            Catat tumbuh kembang anak,
            <span className="mt-1 block text-emerald-700">dengan lebih bermakna.</span>
          </h1>
          <p className="mx-auto mt-6 max-w-2xl text-base leading-7 text-slate-600 sm:text-lg sm:leading-8">
            Kelola observasi, penilaian, dan narasi perkembangan dalam satu alur yang rapi. Lebih banyak waktu untuk mendampingi setiap anak.
          </p>
          <div className="mt-8 flex flex-col items-center justify-center gap-3 sm:flex-row">
            <Link href="/login" className="group inline-flex min-h-12 items-center justify-center gap-2 rounded-xl bg-emerald-800 px-6 py-3 text-sm font-semibold text-white shadow-lg shadow-emerald-900/15 transition hover:-translate-y-0.5 hover:bg-emerald-900 focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-emerald-700 sm:text-base">
              Masuk ke Aksara Kelas <ArrowRight className="size-4 transition-transform group-hover:translate-x-1" />
            </Link>
            <Link href="/promo" className="group inline-flex min-h-12 items-center justify-center gap-2 rounded-xl border border-indigo-200 bg-white px-6 py-3 text-sm font-semibold text-indigo-800 shadow-sm ring-1 ring-indigo-100 transition hover:-translate-y-0.5 hover:border-indigo-300 hover:bg-indigo-50 focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-indigo-700 sm:text-base">
              🎬 Tonton Video Demo &amp; Showcase <PlayCircle className="size-4 transition-transform group-hover:scale-110" />
            </Link>
          </div>
          <p className="mt-3 text-xs text-slate-500">Ruang kerja guru dan sekolah yang aman dan terstruktur</p>
        </section>

        <section aria-label="Pratinjau dashboard Aksara Kelas" className="relative mx-auto max-w-5xl">
          <div className="absolute -inset-4 -z-10 rounded-[2rem] bg-gradient-to-br from-emerald-100/80 via-slate-100 to-indigo-100/70 blur-2xl" />
          <div className="overflow-hidden rounded-2xl border border-slate-200 bg-white shadow-[0_24px_70px_-32px_rgba(15,23,42,0.28)] sm:rounded-3xl">
            <div className="flex items-center justify-between border-b border-slate-200 bg-white px-4 py-3 sm:px-6">
              <div className="flex items-center gap-2.5"><div className="flex size-8 items-center justify-center rounded-lg bg-emerald-800 text-white"><GraduationCap className="size-4" /></div><div><p className="text-xs font-bold text-slate-900 sm:text-sm">Aksara Kelas <span className="font-normal text-slate-500">/ Dashboard</span></p><p className="hidden text-[11px] text-slate-500 sm:block">TK Tunas Harapan · Semester 1, 2025/2026</p></div></div>
              <span className="inline-flex items-center gap-1.5 rounded-full bg-emerald-50 px-2.5 py-1 text-[10px] font-semibold text-emerald-800 ring-1 ring-emerald-200 sm:text-xs"><span className="size-1.5 rounded-full bg-emerald-600" /> Periode aktif</span>
            </div>
            <div className="grid gap-4 bg-slate-50/70 p-4 sm:gap-5 sm:p-6 lg:grid-cols-[1.05fr_1.95fr]">
              <div className="space-y-4">
                <div className="rounded-xl border border-slate-200 bg-white p-4 shadow-sm sm:p-5">
                  <div className="flex items-start justify-between"><div><p className="text-xs font-medium text-slate-500">Kelas</p><h2 className="mt-1 text-lg font-bold text-slate-900">Kelompok B</h2></div><span className="rounded-lg bg-emerald-50 p-2 text-emerald-800"><Users className="size-4" /></span></div>
                  <div className="mt-4 flex items-end justify-between border-t border-slate-100 pt-3"><p className="text-sm text-slate-600">Anak terdaftar</p><p className="text-xl font-bold text-slate-900">24 <span className="text-xs font-medium text-slate-500">siswa</span></p></div>
                  <div className="mt-3 flex -space-x-2" aria-label="Ilustrasi siswa"><span className="flex size-7 items-center justify-center rounded-full border-2 border-white bg-amber-100 text-[9px] font-bold text-amber-900">AN</span><span className="flex size-7 items-center justify-center rounded-full border-2 border-white bg-sky-100 text-[9px] font-bold text-sky-900">RA</span><span className="flex size-7 items-center justify-center rounded-full border-2 border-white bg-rose-100 text-[9px] font-bold text-rose-900">DI</span><span className="flex size-7 items-center justify-center rounded-full border-2 border-white bg-slate-100 text-[9px] font-semibold text-slate-600">+21</span></div>
                </div>
                <div className="rounded-xl border border-slate-200 bg-white p-4 shadow-sm sm:p-5">
                  <div className="flex items-center gap-2"><ClipboardList className="size-4 text-indigo-700" /><p className="text-sm font-semibold text-slate-900">Progres penilaian</p></div>
                  <div className="mt-4 flex items-end justify-between"><span className="text-2xl font-bold text-slate-900">78%</span><span className="text-xs text-slate-500">19 dari 24 siswa</span></div>
                  <div className="mt-2 h-2 overflow-hidden rounded-full bg-slate-100"><div className="h-full w-[78%] rounded-full bg-emerald-700" /></div>
                  <p className="mt-3 text-xs leading-5 text-slate-500">Penilaian capaian pembelajaran Fase Pondasi</p>
                </div>
              </div>

              <div className="space-y-4">
                <div className="rounded-xl border border-slate-200 bg-white p-4 shadow-sm sm:p-5">
                  <div className="mb-3 flex items-center justify-between gap-2"><div className="flex items-center gap-2"><BookOpenCheck className="size-4 text-indigo-700" /><h3 className="text-sm font-semibold text-slate-900">Ringkasan perkembangan</h3></div><span className="text-[10px] text-slate-500 sm:text-xs">Contoh data</span></div>
                  <div className="divide-y divide-slate-100">{indicators.map((item) => <div key={item.label} className="flex items-center justify-between gap-3 py-2.5"><span className="text-xs leading-5 text-slate-600 sm:text-sm">{item.label}</span><span className={`shrink-0 rounded-full px-2.5 py-1 text-[10px] font-bold ring-1 ${item.tone}`}>{item.value}</span></div>)}</div>
                </div>
                <div className="grid gap-4 sm:grid-cols-2">
                  <div className="rounded-xl border border-slate-200 bg-white p-4 shadow-sm"><div className="flex items-center gap-2"><Heart className="size-4 text-rose-700" /><h3 className="text-xs font-semibold text-slate-900">Narasi perkembangan</h3></div><p className="mt-3 text-xs leading-5 text-slate-600">“Mulai percaya diri menyampaikan ide saat kegiatan kelompok...”</p><p className="mt-2 text-[10px] font-medium text-emerald-800">Draf tersimpan</p></div>
                  <div className="flex flex-col justify-between rounded-xl border border-emerald-200 bg-emerald-50/70 p-4 shadow-sm"><div><div className="flex items-center gap-2"><span className="flex size-6 items-center justify-center rounded-full bg-emerald-800 text-white"><Check className="size-3.5" /></span><h3 className="text-xs font-semibold text-slate-900">Rapor siap cetak</h3></div><p className="mt-2 text-xs leading-5 text-slate-600">Format rapi, siap ditinjau dan dicetak.</p></div><span className="mt-3 w-fit rounded-full bg-white px-2.5 py-1 text-[10px] font-semibold text-emerald-800 ring-1 ring-emerald-200">Pratinjau rapor <ArrowRight className="ml-1 inline size-3" /></span></div>
                </div>
              </div>
            </div>
          </div>
          <p className="mt-3 text-center text-xs text-slate-500">Pratinjau dashboard · Seluruh nama dan angka merupakan data ilustrasi</p>
        </section>

        <section className="mx-auto mt-16 grid max-w-4xl gap-4 sm:mt-20 sm:grid-cols-3 sm:gap-6">
          {[
            { icon: <BookOpenCheck className="size-5" />, title: "Berbasis observasi", text: "Dokumentasikan capaian anak secara menyeluruh." },
            { icon: <Heart className="size-5" />, title: "Narasi bermakna", text: "Sampaikan perkembangan dengan bahasa yang positif." },
            { icon: <ClipboardList className="size-5" />, title: "Rapor lebih tertata", text: "Siapkan hasil belajar untuk ditinjau dan dicetak." },
          ].map((item) => <div key={item.title} className="rounded-xl border border-slate-200 bg-white p-5 ring-1 ring-slate-100"><span className="flex size-9 items-center justify-center rounded-lg bg-emerald-50 text-emerald-800">{item.icon}</span><h2 className="mt-3 text-sm font-semibold text-slate-900">{item.title}</h2><p className="mt-1 text-sm leading-6 text-slate-600">{item.text}</p></div>)}
        </section>
      </main>
      <footer className="border-t border-slate-200 bg-white px-5 py-6 text-center text-xs text-slate-500">Aksara Kelas · Mendampingi proses tumbuh kembang anak</footer>
    </div>
  );
}
