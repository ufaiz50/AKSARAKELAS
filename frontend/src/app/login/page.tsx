"use client";

import { useState, useEffect } from "react";
import { useRouter } from "next/navigation";
import Link from "next/link";
import { useForm } from "react-hook-form";
import { z } from "zod";
import { zodResolver } from "@hookform/resolvers/zod";
import {
  ArrowRight,
  BookOpen,
  Calculator,
  CheckCircle2,
  Eye,
  EyeOff,
  Info,
  KeyRound,
  Loader2,
  Lock,
  ShieldCheck,
  User,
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
    title: "Kelas Virtual, Tugas & CBT Aman",
    desc: "Materi terstruktur, tugas PDF/foto, presensi per sesi, dan ujian CBT terawasi untuk seluruh rombel.",
  },
  {
    icon: Calculator,
    title: "Buku Nilai Berbobot Otomatis",
    desc: "Hitung Formatif, Sumatif, dan SAS/SAT secara instan dengan navigasi cepat untuk 36+ siswa per kelas.",
  },
  {
    icon: ShieldCheck,
    title: "E-Raport Merdeka & Snapshot SHA-256",
    desc: "Cetak rapor A4/F4 Kurikulum Merdeka Fase A–F terkunci kriptografis, terisolasi ketat antar sekolah.",
  },
] as const;

const JENJANG_PILLS = [
  { label: "SD", detail: "Fase A–C" },
  { label: "SMP", detail: "Fase D" },
  { label: "SMA", detail: "Fase E–F" },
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

      showToast("Login berhasil, mengarahkan ke beranda...", "success");
      router.push("/dashboard");
    } catch {
      showToast(
        "Login gagal. Pastikan Username dan Password Anda benar.",
        "error",
      );
    }
  };

  return (
    <main className="flex min-h-screen items-center justify-center bg-[#FAF7F2] px-4 py-6 text-[#1C1917] antialiased sm:px-6 lg:p-8">
      <div className="flex w-full max-w-[1160px] overflow-hidden rounded-[2rem] border border-[#E7DFD3] bg-white shadow-2xl shadow-stone-900/10">
        {/* Left Column — Warm Editorial Terracotta-Espresso Showcase */}
        <section className="relative hidden w-[53%] flex-col justify-between overflow-hidden bg-gradient-to-br from-[#351409] via-[#7C2D12] to-[#B45309] p-11 text-[#FAF7F2] lg:flex">
          {/* Architectural paper grid overlay */}
          <div
            aria-hidden="true"
            className="pointer-events-none absolute inset-0 opacity-[0.08]"
            style={{
              backgroundImage:
                "linear-gradient(to right, #FAF7F2 1px, transparent 1px), linear-gradient(to bottom, #FAF7F2 1px, transparent 1px)",
              backgroundSize: "36px 36px",
            }}
          />
          {/* Subtle warm radial glow */}
          <div
            aria-hidden="true"
            className="pointer-events-none absolute -right-24 -top-24 size-96 rounded-full bg-amber-400/20 blur-3xl"
          />
          <div
            aria-hidden="true"
            className="pointer-events-none absolute -bottom-24 -left-24 size-80 rounded-full bg-[#1C1917]/40 blur-3xl"
          />

          {/* Top brand header */}
          <div className="relative z-10">
            <div className="flex items-center gap-3.5">
              {/* eslint-disable-next-line @next/next/no-img-element */}
              <img
                src="/logo.svg"
                alt="Aksara Kelas"
                className="size-11 shrink-0 rounded-2xl object-contain shadow-md shadow-black/20 ring-1 ring-white/20"
              />
              <div>
                <span className="block font-display text-xl font-bold leading-none tracking-tight text-white">
                  Aksara Kelas
                </span>
                <span className="mt-1 block text-xs font-semibold tracking-wide text-orange-200/90">
                  LMS &amp; E-Raport SD · SMP · SMA
                </span>
              </div>
            </div>

            {/* Editorial Headline */}
            <div className="mt-11 max-w-[440px]">
              <div className="mb-4 flex flex-wrap items-center gap-2">
                {JENJANG_PILLS.map((item) => (
                  <span
                    key={item.label}
                    className="inline-flex items-center gap-1.5 rounded-full border border-white/20 bg-white/10 px-3 py-1 text-xs font-semibold text-orange-100 backdrop-blur-xs"
                  >
                    <strong className="font-bold text-white">{item.label}</strong>
                    <span className="text-orange-200/80">{item.detail}</span>
                  </span>
                ))}
              </div>
              <h1 className="font-display text-[2.5rem] font-semibold leading-[1.12] tracking-tight text-white">
                Ruang Belajar Hangat,
                <br />
                <span className="text-amber-200">E-Raport Presisi.</span>
              </h1>
              <p className="mt-4 text-[15px] leading-relaxed text-orange-50/90">
                Satu ekosistem akademik Kurikulum Merdeka untuk kepala sekolah, wali kelas, guru
                mapel, siswa, dan orang tua — dari kelas virtual hingga cetak rapor resmi.
              </p>
            </div>
          </div>

          {/* Editorial Feature Folio Cards */}
          <div className="relative z-10 mt-10 space-y-3">
            {VALUE_CARDS.map(({ icon: Icon, title, desc }) => (
              <div
                key={title}
                className="flex items-start gap-3.5 rounded-2xl border border-white/15 bg-white/[0.08] px-4 py-3.5 backdrop-blur-xs"
              >
                <div className="flex size-9 shrink-0 items-center justify-center rounded-xl bg-amber-300/20 text-amber-200 ring-1 ring-amber-200/25">
                  <Icon className="size-4.5" />
                </div>
                <div className="min-w-0">
                  <p className="text-sm font-bold leading-snug text-white">{title}</p>
                  <p className="mt-0.5 text-xs leading-relaxed text-orange-100/85">{desc}</p>
                </div>
              </div>
            ))}
          </div>

          {/* Bottom institutional note */}
          <div className="relative z-10 mt-8 flex items-center justify-between border-t border-white/15 pt-5 text-xs font-medium text-orange-100/80">
            <span>Kurikulum Merdeka · Fase A–F</span>
            <span className="font-mono text-[11px] text-amber-200/90">aksarakelas.my.id</span>
          </div>
        </section>

        {/* Right Column — Crisp Ivory-Paper Login Desk */}
        <section className="flex w-full flex-col justify-center bg-white px-6 py-10 sm:px-10 lg:w-[47%] lg:px-12 xl:px-14">
          <div className="mx-auto w-full max-w-[400px]">
            {/* Mobile Brand Header */}
            <div className="mb-8 flex items-center justify-center gap-3 lg:hidden">
              {/* eslint-disable-next-line @next/next/no-img-element */}
              <img
                src="/logo.svg"
                alt="Aksara Kelas"
                className="size-10 shrink-0 rounded-xl object-contain"
              />
              <div>
                <span className="block font-display text-xl font-bold leading-none tracking-tight text-[#1C1917]">
                  Aksara Kelas
                </span>
                <span className="mt-0.5 block text-xs font-semibold text-[#9A3412]">
                  LMS &amp; E-Raport SD–SMA
                </span>
              </div>
            </div>

            {/* Form Header */}
            <div className="mb-7">
              <div className="mb-4 inline-flex size-12 items-center justify-center rounded-2xl border border-[#FDBA74] bg-[#FFF3EB] text-[#C2410C]">
                <Lock className="size-5 stroke-[2]" />
              </div>
              <h2 className="font-display text-[1.75rem] font-semibold leading-tight tracking-tight text-[#1C1917]">
                Selamat Datang Kembali
              </h2>
              <p className="mt-1.5 text-sm leading-relaxed text-[#57534E]">
                Masuk dengan akun guru, wali kelas, admin, atau orang tua dari sekolah Anda.
              </p>
            </div>

            {/* Form */}
            <form onSubmit={handleSubmit(onSubmit)} className="space-y-4" noValidate>
              {/* Username */}
              <div>
                <label
                  htmlFor="username"
                  className="mb-1.5 block text-xs font-bold uppercase tracking-wider text-[#57534E]"
                >
                  Username / NIP
                </label>
                <div className="relative">
                  <div className="pointer-events-none absolute inset-y-0 left-0 flex items-center pl-3.5 text-[#78716C]">
                    <User className="size-4.5 stroke-[2]" />
                  </div>
                  <input
                    id="username"
                    autoComplete="username"
                    className="min-h-[48px] w-full rounded-xl border border-[#E7DFD3] bg-[#FAF7F2] py-2.5 pl-10 pr-4 text-sm font-semibold text-[#1C1917] placeholder:font-normal placeholder:text-[#78716C] outline-none transition duration-150 hover:border-[#D6CBB9] focus:border-[#C2410C] focus:bg-white focus:ring-2 focus:ring-[#C2410C]/20"
                    placeholder="Masukkan username atau NIP"
                    aria-invalid={Boolean(errors.username)}
                    aria-describedby={errors.username ? "username-error" : undefined}
                    {...register("username")}
                  />
                </div>
                {errors.username && (
                  <p
                    id="username-error"
                    role="alert"
                    className="mt-1.5 flex items-center gap-1.5 text-xs font-semibold text-rose-700"
                  >
                    <span className="inline-block size-1.5 rounded-full bg-rose-600" />
                    {errors.username.message}
                  </p>
                )}
              </div>

              {/* Password */}
              <div>
                <label
                  htmlFor="password"
                  className="mb-1.5 block text-xs font-bold uppercase tracking-wider text-[#57534E]"
                >
                  Kata Sandi
                </label>
                <div className="relative">
                  <div className="pointer-events-none absolute inset-y-0 left-0 flex items-center pl-3.5 text-[#78716C]">
                    <Lock className="size-4.5 stroke-[2]" />
                  </div>
                  <input
                    id="password"
                    type={showPassword ? "text" : "password"}
                    autoComplete="current-password"
                    className="min-h-[48px] w-full rounded-xl border border-[#E7DFD3] bg-[#FAF7F2] py-2.5 pl-10 pr-12 text-sm font-semibold text-[#1C1917] placeholder:font-normal placeholder:text-[#78716C] outline-none transition duration-150 hover:border-[#D6CBB9] focus:border-[#C2410C] focus:bg-white focus:ring-2 focus:ring-[#C2410C]/20"
                    placeholder="Masukkan kata sandi Anda"
                    aria-invalid={Boolean(errors.password)}
                    aria-describedby={errors.password ? "password-error" : undefined}
                    {...register("password")}
                  />
                  <button
                    type="button"
                    aria-label={showPassword ? "Sembunyikan password" : "Tampilkan password"}
                    onClick={() => setShowPassword((prev) => !prev)}
                    className="absolute inset-y-0 right-0 flex min-w-[44px] items-center justify-center pr-3 text-[#78716C] transition duration-150 hover:text-[#1C1917]"
                  >
                    {showPassword ? (
                      <EyeOff className="size-4.5 stroke-[2]" />
                    ) : (
                      <Eye className="size-4.5 stroke-[2]" />
                    )}
                  </button>
                </div>
                {errors.password && (
                  <p
                    id="password-error"
                    role="alert"
                    className="mt-1.5 flex items-center gap-1.5 text-xs font-semibold text-rose-700"
                  >
                    <span className="inline-block size-1.5 rounded-full bg-rose-600" />
                    {errors.password.message}
                  </p>
                )}
              </div>

              {/* Remember me */}
              <div className="flex min-h-[40px] cursor-pointer select-none items-center gap-2.5">
                <input
                  id="remember-me"
                  type="checkbox"
                  className="size-4.5 cursor-pointer rounded border-[#D6CBB9] accent-[#C2410C]"
                  {...register("rememberMe")}
                />
                <label
                  htmlFor="remember-me"
                  className="cursor-pointer select-none text-sm font-medium text-[#57534E]"
                >
                  Ingat saya di perangkat ini
                </label>
              </div>

              {/* Primary Terracotta Submit CTA */}
              <button
                type="submit"
                disabled={isSubmitting}
                className="group relative min-h-[50px] w-full overflow-hidden rounded-xl bg-[#C2410C] py-3 text-sm font-bold text-white shadow-md shadow-[#C2410C]/20 transition duration-150 hover:bg-[#9A3412] active:scale-[0.99] disabled:cursor-not-allowed disabled:opacity-60"
              >
                <span className="flex items-center justify-center gap-2">
                  {isSubmitting ? (
                    <>
                      <Loader2 className="size-4.5 animate-spin" />
                      Memproses...
                    </>
                  ) : (
                    <>
                      Masuk ke Aksara Kelas
                      <ArrowRight className="size-4 transition duration-150 group-hover:translate-x-0.5" />
                    </>
                  )}
                </span>
              </button>
            </form>

            {/* Student Session Token Entry */}
            <div className="mt-6 rounded-2xl border border-[#FDBA74] bg-[#FFF3EB]/75 p-4">
              <div className="flex items-start gap-3">
                <div className="flex size-9 shrink-0 items-center justify-center rounded-xl border border-[#FDBA74] bg-white text-[#C2410C]">
                  <KeyRound className="size-4" />
                </div>
                <div className="min-w-0">
                  <p className="text-sm font-bold text-[#1C1917]">
                    Siswa dengan Kartu Token Sesi?
                  </p>
                  <p className="mt-0.5 text-xs leading-relaxed text-[#57534E]">
                    Masuk cepat ke Kelas Virtual atau Ujian CBT menggunakan kode 10 karakter dari
                    guru tanpa kata sandi.
                  </p>
                </div>
              </div>
              <Link
                href="/join"
                className="mt-3 flex min-h-11 w-full items-center justify-center gap-2 rounded-xl border border-[#FDBA74] bg-white px-4 py-2 text-sm font-bold text-[#9A3412] transition hover:bg-[#FFEDD5]/60"
              >
                <KeyRound className="size-4" />
                Masuk Siswa via Token Sesi
              </Link>
            </div>

            {/* Help Notice */}
            <div className="mt-5 rounded-2xl border border-[#E7DFD3] bg-[#FAF7F2] p-4">
              <div className="flex items-start gap-3">
                <div className="flex size-8 shrink-0 items-center justify-center rounded-lg border border-[#E7DFD3] bg-white text-[#B45309]">
                  <Info className="size-4 stroke-[2]" />
                </div>
                <div className="min-w-0">
                  <h4 className="text-xs font-bold uppercase tracking-wider text-[#1C1917]">
                    Informasi Akses Sekolah
                  </h4>
                  <p className="mt-1 text-xs leading-relaxed text-[#57534E]">
                    Gunakan akun yang diterbitkan operator sekolah. Jika lupa kata sandi, hubungi
                    Admin Sekolah Anda.
                  </p>
                </div>
              </div>
            </div>

            {/* Mobile value points */}
            <div className="mt-6 space-y-2.5 lg:hidden">
              {VALUE_CARDS.map(({ icon: Icon, title }) => (
                <div
                  key={title}
                  className="flex items-center gap-3 rounded-xl border border-[#E7DFD3] bg-[#FAF7F2] px-3.5 py-2.5"
                >
                  <div className="flex size-8 shrink-0 items-center justify-center rounded-lg bg-[#FFF3EB] text-[#C2410C]">
                    <Icon className="size-4" />
                  </div>
                  <span className="text-xs font-semibold text-[#1C1917]">{title}</span>
                  <CheckCircle2 className="ml-auto size-4 shrink-0 text-[#B45309]" />
                </div>
              ))}
            </div>

            {/* Footer */}
            <div className="mt-7 flex flex-col items-center gap-1.5 text-center text-xs font-medium text-[#78716C]">
              <p>© {new Date().getFullYear()} Aksara Kelas · LMS &amp; E-Raport SD–SMA</p>
              <Link
                href="/privacy-policy"
                className="text-[#57534E] underline-offset-4 transition duration-150 hover:text-[#9A3412] hover:underline"
              >
                Kebijakan Privasi
              </Link>
            </div>
          </div>
        </section>
      </div>
    </main>
  );
}
