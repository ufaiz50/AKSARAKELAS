"use client";

import { useState, useEffect } from "react";
import { useRouter } from "next/navigation";
import Link from "next/link";
import Image from "next/image";
import { useForm } from "react-hook-form";
import { z } from "zod";
import { zodResolver } from "@hookform/resolvers/zod";
import {
  Eye,
  EyeOff,
  KeyRound,
  Lock,
  User,
  Info,
  ShieldCheck,
  BookOpen,
  Sparkles,
  CheckCircle2,
  Loader2,
  PlayCircle,
} from "lucide-react";
import { useQueryClient } from "@tanstack/react-query";
import { api, trySilentRefresh } from "@/lib/api/client";
import { ACTIVE_SCHOOL_STORAGE_KEY, auth } from "@/lib/auth";
import { useToast } from "@/components/ui/toast-provider";

const schema = z.object({
  username: z.string().min(1, "Username wajib diisi"),
  password: z.string().min(1, "Password wajib diisi"),
  rememberMe: z.boolean().optional(),
});

type FormValues = z.infer<typeof schema>;

const VALUE_CARDS = [
  {
    icon: BookOpen,
    color: "bg-sky-50 text-sky-600 ring-sky-100",
    title: "Penilaian Fase Pondasi",
    desc: "Capaian Kurikulum Merdeka (BB · MB · BSH · BSB) tercatat otomatis, rapi, dan sesuai standar Kemendikbud.",
  },
  {
    icon: Sparkles,
    color: "bg-amber-50 text-amber-600 ring-amber-100",
    title: "Narasi Perkembangan Otomatis",
    desc: "Hemat waktu guru — deskripsi tumbuh-kembang anak digenerate cerdas tanpa mengetik dari nol.",
  },
  {
    icon: ShieldCheck,
    color: "bg-emerald-50 text-emerald-600 ring-emerald-100",
    title: "Kerahasiaan & Keamanan Data",
    desc: "Data anak terlindungi standar privasi sekolah, hanya dapat diakses oleh pendidik yang terotorisasi.",
  },
] as const;

export default function LoginPage() {
  const router = useRouter();
  const queryClient = useQueryClient();
  const { showToast } = useToast();
  const [showPassword, setShowPassword] = useState(false);

  const {
    register,
    handleSubmit,
    formState: { errors, isSubmitting },
  } = useForm<FormValues>({
    resolver: zodResolver(schema),
    defaultValues: { rememberMe: false },
  });

  useEffect(() => {
    let active = true;
    if (auth.isAuthenticated()) {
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

  const onSubmit = async (values: FormValues) => {
    try {
      const rememberMe = Boolean(values.rememberMe);
      const res = await api.post<{
        token?: string;
        access_token?: string;
        remember_me?: boolean;
      }>("/login", {
        username: values.username,
        password: values.password,
        remember_me: rememberMe,
        client_type: "web",
      });
      const accessToken = res.data.access_token ?? res.data.token;
      if (!accessToken) throw new Error("missing token");

      try {
        window.localStorage.removeItem(ACTIVE_SCHOOL_STORAGE_KEY);
      } catch {
        // storage unavailable
      }
      auth.setToken(accessToken, res.data.remember_me ?? rememberMe);
      queryClient.clear();

      showToast("Login berhasil, mengarahkan ke dashboard...", "success");
      router.push("/dashboard");
    } catch {
      showToast(
        "Login gagal. Pastikan Username dan Password Anda benar.",
        "error"
      );
    }
  };

  return (
    <main className="flex min-h-screen items-center justify-center bg-gradient-to-br from-slate-50 via-stone-50 to-emerald-50/50 antialiased p-4 lg:p-6">
      {/* Outer Card */}
      <div className="flex w-full max-w-[1180px] overflow-hidden rounded-[2rem] bg-white shadow-2xl shadow-slate-200/70 ring-1 ring-slate-100/80">

        {/* ── Left Column · Branding ── */}
        <div className="relative hidden w-[52%] flex-col overflow-hidden lg:flex bg-gradient-to-br from-emerald-900 via-emerald-700 to-teal-700">
          {/* Decorative blobs */}
          <div className="pointer-events-none absolute -top-24 -left-24 h-96 w-96 rounded-full bg-teal-300/20 blur-3xl" />
          <div className="pointer-events-none absolute bottom-0 right-0 h-72 w-72 rounded-full bg-emerald-950/35 blur-3xl" />
          <div className="pointer-events-none absolute top-1/2 left-1/2 h-80 w-80 -translate-x-1/2 -translate-y-1/2 rounded-full bg-lime-300/10 blur-3xl" />

          {/* Dot grid accent */}
          <div className="absolute right-8 top-8 grid grid-cols-5 gap-1.5 opacity-20">
            {Array.from({ length: 30 }).map((_, i) => (
              <div key={i} className="h-1.5 w-1.5 rounded-full bg-white" />
            ))}
          </div>

          <div className="relative z-10 flex flex-1 flex-col justify-between px-12 py-12">
            {/* Logo + app name */}
            <div>
              <div className="flex items-center gap-3">
                <img src="/logo.svg" alt="Aksara Kelas" className="size-10 shrink-0 object-contain drop-shadow-sm" />
                <div>
                  <span className="block text-lg font-bold leading-none text-white tracking-wide">
                    Aksara Kelas
                  </span>
                  <span className="block text-xs font-medium text-emerald-200 mt-0.5 tracking-wide">
                    LMS &amp; E-Raport SD–SMA
                  </span>
                </div>
              </div>

              {/* Headline */}
              <div className="mt-12 max-w-[380px]">
                <h1 className="text-[2.4rem] font-bold leading-[1.15] tracking-tight text-white">
                  Rapor Berkualitas,<br />
                  <span className="text-emerald-200">Guru Berdaya.</span>
                </h1>
                <p className="mt-5 text-base leading-relaxed text-emerald-50/90 font-medium">
                  Platform LMS &amp; e-raport modern untuk sekolah SD–SMA — catat penilaian,
                  buat narasi, dan cetak laporan perkembangan peserta didik dengan mudah
                  dan percaya diri.
                </p>
              </div>
            </div>

            {/* Illustration */}
            <div className="relative my-6 flex items-end justify-center">
              <div className="pointer-events-none absolute bottom-0 left-1/2 h-24 w-3/4 -translate-x-1/2 rounded-full bg-emerald-950/35 blur-2xl" />
              <Image
                src="/login-illustration.png"
                alt="Ilustrasi Guru PAUD"
                width={700}
                height={520}
                className="relative z-10 h-auto w-full max-w-[340px] object-contain drop-shadow-2xl"
                priority
              />
            </div>

            {/* 3 Value Cards */}
            <div className="space-y-3">
              {VALUE_CARDS.map(({ icon: Icon, color, title, desc }) => (
                <div
                  key={title}
                  className="flex items-start gap-3.5 rounded-2xl bg-white/10 px-4 py-3.5 ring-1 ring-white/15 backdrop-blur-sm"
                >
                  <div
                    className={`flex h-9 w-9 shrink-0 items-center justify-center rounded-xl ring-1 ${color}`}
                  >
                    <Icon className="h-4.5 w-4.5" />
                  </div>
                  <div className="min-w-0">
                    <p className="text-sm font-bold text-white leading-snug">{title}</p>
                    <p className="mt-0.5 text-xs font-medium leading-relaxed text-emerald-50/80">
                      {desc}
                    </p>
                  </div>
                </div>
              ))}
            </div>
          </div>
        </div>

        {/* ── Right Column · Login Form ── */}
        <div className="flex w-full flex-col justify-center bg-white px-6 py-12 lg:w-[48%] lg:px-14 xl:px-16">
          <div className="mx-auto w-full max-w-[400px]">

            {/* Mobile logo */}
            <div className="mb-10 flex items-center justify-center gap-3 lg:hidden">
              <img src="/logo.svg" alt="Aksara Kelas" className="size-10 shrink-0 object-contain drop-shadow-sm" />
              <div>
                <span className="block text-xl font-bold text-slate-900 tracking-tight leading-none">
                  Aksara Kelas
                </span>
                <span className="block text-xs font-medium text-slate-500 mt-0.5">
                  LMS &amp; E-Raport SD–SMA
                </span>
              </div>
            </div>

            {/* Form header */}
            <div className="mb-8">
              <div className="mb-4 inline-flex h-14 w-14 items-center justify-center rounded-2xl bg-emerald-50 ring-1 ring-emerald-100">
                <Lock className="h-6 w-6 text-emerald-700 stroke-[2]" />
              </div>
              <h2 className="text-2xl font-bold text-slate-900 tracking-tight">
                Selamat Datang Kembali
              </h2>
              <p className="mt-1.5 text-base text-slate-500 font-medium leading-relaxed">
                Masuk dengan akun guru atau admin yang diberikan sekolah Anda.
              </p>
            </div>

            {/* Form */}
            <form onSubmit={handleSubmit(onSubmit)} className="space-y-5" noValidate>
              {/* Username */}
              <div>
                <label
                  htmlFor="username"
                  className="mb-2 block text-sm font-semibold text-slate-700"
                >
                  Username / NIP
                </label>
                <div className="relative">
                  <div className="pointer-events-none absolute inset-y-0 left-0 flex items-center pl-4 text-slate-400">
                    <User className="h-5 w-5 stroke-[2]" />
                  </div>
                  <input
                    id="username"
                    autoComplete="username"
                    className="min-h-[50px] w-full rounded-xl border border-slate-200 bg-slate-50/50 py-3 pl-11 pr-4 text-base font-medium text-slate-900 placeholder:text-slate-500 placeholder:font-normal outline-none transition duration-150 focus:border-emerald-500 focus:bg-white focus:ring-2 focus:ring-emerald-500/20 shadow-sm hover:border-slate-300"
                    placeholder="Masukkan username atau NIP"
                    aria-invalid={Boolean(errors.username)}
                    aria-describedby={errors.username ? "username-error" : undefined}
                    {...register("username")}
                  />
                </div>
                {errors.username && (
                  <p id="username-error" role="alert" className="mt-1.5 flex items-center gap-1.5 text-sm font-medium text-rose-600">
                    <span className="inline-block h-1.5 w-1.5 rounded-full bg-rose-500" />
                    {errors.username.message}
                  </p>
                )}
              </div>

              {/* Password */}
              <div>
                <label
                  htmlFor="password"
                  className="mb-2 block text-sm font-semibold text-slate-700"
                >
                  Password
                </label>
                <div className="relative">
                  <div className="pointer-events-none absolute inset-y-0 left-0 flex items-center pl-4 text-slate-400">
                    <Lock className="h-5 w-5 stroke-[2]" />
                  </div>
                  <input
                    id="password"
                    type={showPassword ? "text" : "password"}
                    autoComplete="current-password"
                    className="min-h-[50px] w-full rounded-xl border border-slate-200 bg-slate-50/50 py-3 pl-11 pr-12 text-base font-medium text-slate-900 placeholder:text-slate-500 placeholder:font-normal outline-none transition duration-150 focus:border-emerald-500 focus:bg-white focus:ring-2 focus:ring-emerald-500/20 shadow-sm hover:border-slate-300"
                    placeholder="Masukkan password Anda"
                    aria-invalid={Boolean(errors.password)}
                    aria-describedby={errors.password ? "password-error" : undefined}
                    {...register("password")}
                  />
                  <button
                    type="button"
                    aria-label={showPassword ? "Sembunyikan password" : "Tampilkan password"}
                    onClick={() => setShowPassword((prev) => !prev)}
                    className="absolute inset-y-0 right-0 flex min-w-[44px] items-center justify-center pr-3.5 text-slate-400 hover:text-slate-700 transition duration-150"
                  >
                    {showPassword ? (
                      <EyeOff className="h-5 w-5 stroke-[2]" />
                    ) : (
                      <Eye className="h-5 w-5 stroke-[2]" />
                    )}
                  </button>
                </div>
                {errors.password && (
                  <p id="password-error" role="alert" className="mt-1.5 flex items-center gap-1.5 text-sm font-medium text-rose-600">
                    <span className="inline-block h-1.5 w-1.5 rounded-full bg-rose-500" />
                    {errors.password.message}
                  </p>
                )}
              </div>

              {/* Remember me */}
              <div className="flex min-h-[44px] items-center gap-3 py-1 cursor-pointer select-none">
                <input
                  id="remember-me"
                  type="checkbox"
                  className="h-[18px] w-[18px] cursor-pointer rounded border-slate-300 text-emerald-600 accent-emerald-600 focus:ring-emerald-500 focus:ring-offset-1"
                  {...register("rememberMe")}
                />
                <label
                  htmlFor="remember-me"
                  className="cursor-pointer select-none text-sm font-medium text-slate-600"
                >
                  Ingat saya di perangkat ini
                </label>
              </div>

              {/* Submit */}
              <button
                type="submit"
                disabled={isSubmitting}
                className="group relative min-h-[50px] w-full overflow-hidden rounded-xl bg-emerald-600 py-3 text-base font-bold text-white shadow-md shadow-emerald-500/25 transition duration-150 hover:bg-emerald-700 active:scale-[0.985] disabled:cursor-not-allowed disabled:opacity-60"
              >
                <span className="flex items-center justify-center gap-2">
                  {isSubmitting ? (
                    <>
                      <Loader2 className="h-5 w-5 animate-spin" />
                      Memproses...
                    </>
                  ) : (
                    <>
                      Masuk ke Aksara Kelas
                      <span className="transition duration-150 group-hover:translate-x-0.5">
                        →
                      </span>
                    </>
                  )}
                </span>
              </button>
            </form>

            {/* Student Session Token Entry */}
            <div className="mt-6 rounded-2xl border border-indigo-200 bg-indigo-50/70 p-4">
              <div className="flex items-start justify-between gap-3">
                <div className="flex items-start gap-3">
                  <div className="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl border border-indigo-200 bg-white text-indigo-700">
                    <KeyRound className="h-4 w-4" />
                  </div>
                  <div className="min-w-0">
                    <p className="text-sm font-bold text-slate-900">Siswa dengan Kartu Token Sesi?</p>
                    <p className="mt-0.5 text-xs leading-relaxed text-slate-600">
                      Masuk cepat ke Kelas Virtual menggunakan kode 10 karakter dari guru tanpa
                      kata sandi.
                    </p>
                  </div>
                </div>
              </div>
              <Link
                href="/join"
                className="mt-3 flex min-h-11 w-full items-center justify-center gap-2 rounded-xl border border-indigo-300 bg-white px-4 py-2 text-sm font-semibold text-indigo-800 transition hover:bg-indigo-100/70"
              >
                <KeyRound className="size-4" />
                Masuk Siswa dengan Token Sesi
              </Link>
            </div>

            {/* Divider */}
            <div className="mt-6 flex items-center gap-3">
              <div className="h-px flex-1 bg-slate-100" />
              <span className="text-xs font-medium text-slate-500 uppercase tracking-wider">
                Informasi Akses
              </span>
              <div className="h-px flex-1 bg-slate-100" />
            </div>

            {/* Help notice */}
            <div className="mt-4 rounded-2xl border border-slate-100 bg-slate-50 p-4">
              <div className="flex items-start gap-3">
                <div className="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg bg-emerald-50 ring-1 ring-emerald-100">
                  <Info className="h-4 w-4 text-emerald-700 stroke-[2]" />
                </div>
                <div className="min-w-0">
                  <h4 className="text-sm font-bold text-slate-800">Butuh Bantuan?</h4>
                  <p className="mt-1 text-sm font-medium leading-relaxed text-slate-500">
                    Gunakan akun yang diberikan oleh operator sekolah. Jika lupa
                    kata sandi, hubungi admin sekolah Anda.
                  </p>
                </div>
              </div>
            </div>

            {/* Video showcase link */}
            <Link
              href="/promo"
              className="group mt-4 flex min-h-[48px] items-center justify-center gap-2 rounded-xl border border-emerald-200 bg-emerald-50/60 px-4 py-2.5 text-sm font-semibold text-emerald-800 ring-1 ring-emerald-100 transition duration-150 hover:border-emerald-300 hover:bg-emerald-100 focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-emerald-700"
            >
              <PlayCircle className="size-4 transition-transform duration-150 group-hover:scale-110" />
              Lihat Video Promosi Aksara Kelas
            </Link>

            {/* Mobile: 3 value points */}
            <div className="mt-8 space-y-3 lg:hidden">
              {VALUE_CARDS.map(({ icon: Icon, color, title }) => (
                <div
                  key={title}
                  className="flex items-center gap-3 rounded-xl border border-slate-100 bg-slate-50 px-4 py-3"
                >
                  <div
                    className={`flex h-8 w-8 shrink-0 items-center justify-center rounded-lg ring-1 ${color}`}
                  >
                    <Icon className="h-4 w-4" />
                  </div>
                  <span className="text-sm font-semibold text-slate-700">{title}</span>
                  <CheckCircle2 className="ml-auto h-4 w-4 shrink-0 text-emerald-500" />
                </div>
              ))}
            </div>

            {/* Footer */}
            <div className="mt-8 flex flex-col items-center gap-1.5 text-center text-xs font-medium text-slate-500">
              <p>
                © {new Date().getFullYear()} Aksara Kelas · LMS &amp; E-Raport SD–SMA
              </p>
              <Link
                href="/privacy-policy"
                className="text-slate-500 underline-offset-4 transition duration-150 hover:text-emerald-700 hover:underline"
              >
                Kebijakan Privasi
              </Link>
            </div>
          </div>
        </div>
      </div>
    </main>
  );
}
