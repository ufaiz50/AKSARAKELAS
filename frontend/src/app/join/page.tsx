"use client";

import { Suspense, useCallback, useEffect, useRef, useState } from "react";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { useQueryClient } from "@tanstack/react-query";
import {
  AlertTriangle,
  ArrowLeft,
  ArrowRight,
  Clock,
  KeyRound,
  Loader2,
  QrCode,
  ShieldCheck,
} from "lucide-react";
import { api } from "@/lib/api/client";
import { auth } from "@/lib/auth";
import {
  formatTokenInput,
  getApiErrorData,
  getApiErrorStatus,
  isValidTokenCode,
  normalizeTokenCode,
} from "@/lib/lms-helpers";
import type { RedeemStudentTokenResponse } from "@/types/lms";
import { useToast } from "@/components/ui/toast-provider";

function JoinPageContent() {
  const router = useRouter();
  const searchParams = useSearchParams();
  const queryClient = useQueryClient();
  const { showToast } = useToast();

  const initialCode = searchParams.get("code") ?? searchParams.get("token") ?? "";
  const expiredFlag = searchParams.get("expired") === "1";

  const [code, setCode] = useState(() => formatTokenInput(initialCode));
  const [submitting, setSubmitting] = useState(false);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const [retryCountdown, setRetryCountdown] = useState<number>(0);
  const autoSubmittedRef = useRef(false);
  const inputRef = useRef<HTMLInputElement>(null);

  useEffect(() => {
    if (retryCountdown <= 0) return;
    const timer = window.setInterval(() => {
      setRetryCountdown((prev) => (prev <= 1 ? 0 : prev - 1));
    }, 1000);
    return () => window.clearInterval(timer);
  }, [retryCountdown]);

  const submitToken = useCallback(
    async (rawInput: string) => {
      const normalized = normalizeTokenCode(rawInput);
      if (normalized.length !== 10) {
        setErrorMsg("Masukkan 10 karakter kode akses sesi (format XXXXX-XXXXX).");
        return;
      }
      if (!isValidTokenCode(rawInput)) {
        setErrorMsg(
          "Kode akses mengandung karakter tidak valid. Kode tidak menggunakan angka 0, 1, huruf I, atau O.",
        );
        return;
      }

      setSubmitting(true);
      setErrorMsg(null);
      try {
        const formatted = formatTokenInput(normalized);
        const res = await api.post<RedeemStudentTokenResponse>("/student-tokens/redeem", {
          token: formatted,
        });
        const payload = res.data;
        const accessToken = payload.access_token || payload.token;
        if (!accessToken) {
          throw new Error("Token sesi tidak diterima dari server.");
        }

        auth.clear();
        auth.setToken(accessToken, false);
        const sessionType = payload.session.session_type || "lms_class";
        const targetEntityType = payload.session.target_entity_type ?? null;
        const targetEntityId = payload.session.target_entity_id ?? null;
        auth.setStudentSession({
          studentId: payload.student.id,
          studentName: payload.student.nama,
          nis: payload.student.nis,
          nisn: payload.student.nisn,
          classId: payload.session.class_id || payload.student.class_id || "",
          sessionId: payload.session.id,
          sessionTitle: payload.session.title,
          sessionType,
          targetEntityType,
          targetEntityId,
          tokenScope: sessionType,
          teachingAssignmentId: payload.session.teaching_assignment_id ?? null,
          expiresAt: payload.expires_at || payload.session.expires_at,
          isTokenSession: true,
        });
        queryClient.clear();

        if (sessionType === "cbt_exam" && targetEntityId) {
          showToast(`Sesi ujian siap, ${payload.student.nama}.`, "success");
          router.replace(`/cbt/${encodeURIComponent(targetEntityId)}`);
          return;
        }

        showToast(`Selamat belajar, ${payload.student.nama}.`, "success");
        const targetTaId = payload.session.teaching_assignment_id;
        if (targetTaId) {
          router.replace(`/kelas/${encodeURIComponent(targetTaId)}`);
        } else {
          router.replace("/kelas");
        }
      } catch (err) {
        const status = getApiErrorStatus(err);
        const data = getApiErrorData(err);
        if (status === 401) {
          setErrorMsg(
            "Kode akses tidak valid, sudah dicabut, atau masa berlaku sesi telah berakhir. Minta kode baru ke guru Anda.",
          );
        } else if (status === 402) {
          setErrorMsg(
            "Masa aktif langganan sekolah sedang berakhir sehingga sesi belajar tidak dapat dimulai. Hubungi guru atau admin sekolah.",
          );
        } else if (status === 409) {
          setErrorMsg(
            "Kode akses ini hanya berlaku satu kali dan sudah digunakan sebelumnya. Minta guru memutar (rotasi) token Anda.",
          );
        } else if (status === 429) {
          const retryAfterRaw = Number(data?.retry_after ?? 60);
          const seconds =
            Number.isFinite(retryAfterRaw) && retryAfterRaw > 0 ? Math.ceil(retryAfterRaw) : 60;
          setRetryCountdown(seconds);
          setErrorMsg(
            `Terlalu banyak percobaan kode salah. Tunggu ${seconds} detik sebelum mencoba lagi.`,
          );
        } else {
          setErrorMsg(
            typeof data?.error === "string" && data.error.trim()
              ? data.error
              : "Gagal memverifikasi kode akses. Periksa koneksi internet Anda lalu coba lagi.",
          );
        }
      } finally {
        setSubmitting(false);
      }
    },
    [queryClient, router, showToast],
  );

  // Auto-submit once when arriving from QR code deep-link (?code=... or ?token=...)
  useEffect(() => {
    if (autoSubmittedRef.current) return;
    const param = searchParams.get("code") ?? searchParams.get("token");
    if (param && isValidTokenCode(param)) {
      autoSubmittedRef.current = true;
      const formatted = formatTokenInput(param);
      setCode(formatted);
      void submitToken(formatted);
    } else {
      inputRef.current?.focus();
    }
  }, [searchParams, submitToken]);

  const canonicalLen = normalizeTokenCode(code).length;

  return (
    <main className="flex min-h-screen flex-col justify-between bg-[#FAF7F2] px-4 py-7 text-[#1C1917] sm:px-6">
      <div className="mx-auto flex w-full max-w-5xl items-center justify-between">
        <Link href="/login" className="inline-flex items-center gap-3 text-[#1C1917]">
          {/* eslint-disable-next-line @next/next/no-img-element */}
          <img src="/logo.svg" alt="Aksara Kelas" className="size-9 rounded-xl object-contain" />
          <div>
            <span className="block font-display text-base font-bold leading-none tracking-tight text-[#1C1917]">
              Aksara Kelas
            </span>
            <span className="mt-0.5 block text-xs font-medium text-[#57534E]">
              Portal Masuk Sesi Siswa
            </span>
          </div>
        </Link>

        <Link
          href="/login"
          className="inline-flex min-h-10 items-center gap-1.5 rounded-xl border border-[#E7DFD3] bg-white px-3.5 py-2 text-xs font-semibold text-[#57534E] transition hover:border-[#D6CBB9] hover:bg-[#F4EDE2] hover:text-[#1C1917]"
        >
          <ArrowLeft className="size-3.5" />
          Masuk Staf / Wali
        </Link>
      </div>

      <section className="mx-auto my-8 w-full max-w-md">
        <div className="overflow-hidden rounded-[1.75rem] border border-[#E7DFD3] bg-white shadow-xl shadow-stone-900/5">
          <div className="h-1.5 w-full bg-gradient-to-r from-[#9A3412] via-[#C2410C] to-[#D97706]" />
          <div className="p-6 sm:p-8">
            <div className="mb-6">
              <div className="mb-4 inline-flex size-12 items-center justify-center rounded-2xl border border-[#FDBA74] bg-[#FFF3EB] text-[#C2410C]">
                <KeyRound className="size-5" />
              </div>
              <h1 className="font-display text-2xl font-semibold tracking-tight text-[#1C1917]">
                Masuk dengan Token Sesi
              </h1>
              <p className="mt-1.5 text-sm leading-relaxed text-[#57534E]">
                Ketik kode 10 karakter dari kartu akses yang dibagikan guru, atau pindai QR di
                kartu Anda.
              </p>
            </div>

            {expiredFlag && !errorMsg && (
              <div
                role="status"
                className="mb-5 flex items-start gap-2.5 rounded-xl border border-amber-200 bg-amber-50 px-3.5 py-3 text-xs font-medium text-amber-900"
              >
                <Clock className="mt-0.5 size-4 shrink-0 text-amber-700" />
                <span>
                  Sesi belajar sebelumnya telah berakhir atau ditutup guru. Masukkan kode akses baru
                  untuk melanjutkan.
                </span>
              </div>
            )}

            <form
              onSubmit={(e) => {
                e.preventDefault();
                if (!submitting && retryCountdown === 0) {
                  void submitToken(code);
                }
              }}
              className="space-y-4"
              noValidate
            >
              <div>
                <div className="mb-1.5 flex items-center justify-between">
                  <label
                    htmlFor="student-token-input"
                    className="text-xs font-bold uppercase tracking-wider text-[#57534E]"
                  >
                    Kode Akses Sesi
                  </label>
                  <span className="font-mono text-xs font-semibold text-[#9A3412] tabular-nums">
                    {canonicalLen}/10 karakter
                  </span>
                </div>
                <input
                  ref={inputRef}
                  id="student-token-input"
                  type="text"
                  inputMode="text"
                  autoCapitalize="characters"
                  autoCorrect="off"
                  autoComplete="off"
                  spellCheck={false}
                  maxLength={11}
                  disabled={submitting}
                  value={code}
                  onChange={(e) => {
                    setCode(formatTokenInput(e.target.value));
                    if (errorMsg) setErrorMsg(null);
                  }}
                  placeholder="XXXXX-XXXXX"
                  aria-invalid={Boolean(errorMsg)}
                  className="min-h-14 w-full rounded-xl border border-[#D6CBB9] bg-[#FAF7F2] px-4 text-center font-mono text-xl font-bold tracking-[0.18em] text-[#1C1917] uppercase placeholder:font-sans placeholder:text-base placeholder:font-normal placeholder:tracking-normal placeholder:text-[#78716C] focus:border-[#C2410C] focus:bg-white focus:ring-2 focus:ring-[#C2410C]/20 disabled:opacity-60"
                />
                <p className="mt-1.5 text-xs text-[#78716C]">
                  Huruf kapital dan angka tanpa 0, 1, I, atau O. Tanda hubung diisi otomatis.
                </p>
              </div>

              {errorMsg && (
                <div
                  role="alert"
                  className="flex items-start gap-2.5 rounded-xl border border-rose-200 bg-rose-50 px-3.5 py-3 text-xs font-medium text-rose-800"
                >
                  <AlertTriangle className="mt-0.5 size-4 shrink-0 text-rose-600" />
                  <div className="min-w-0 flex-1">
                    <p>{errorMsg}</p>
                    {retryCountdown > 0 && (
                      <p className="mt-1 font-semibold tabular-nums text-rose-900">
                        Coba lagi dalam {retryCountdown} detik
                      </p>
                    )}
                  </div>
                </div>
              )}

              <button
                type="submit"
                disabled={submitting || retryCountdown > 0 || canonicalLen < 10}
                className="inline-flex min-h-12 w-full items-center justify-center gap-2 rounded-xl bg-[#C2410C] px-4 py-3 text-sm font-bold text-white shadow-md shadow-[#C2410C]/20 transition hover:bg-[#9A3412] disabled:cursor-not-allowed disabled:opacity-55"
              >
                {submitting ? (
                  <>
                    <Loader2 className="size-4 animate-spin" />
                    Memverifikasi Kode...
                  </>
                ) : retryCountdown > 0 ? (
                  <span className="tabular-nums">Tunggu {retryCountdown} dtk</span>
                ) : (
                  <>
                    Masuk ke Kelas Virtual
                    <ArrowRight className="size-4" />
                  </>
                )}
              </button>
            </form>

            <div className="mt-6 space-y-2.5 border-t border-[#F4EDE2] pt-5">
              <div className="flex items-start gap-2.5 text-xs text-[#57534E]">
                <QrCode className="mt-0.5 size-4 shrink-0 text-[#B45309]" />
                <span>
                  Punya kartu QR dari guru? Pindai dengan kamera ponsel untuk langsung membuka
                  kelas.
                </span>
              </div>
              <div className="flex items-start gap-2.5 text-xs text-[#57534E]">
                <ShieldCheck className="mt-0.5 size-4 shrink-0 text-[#C2410C]" />
                <span>
                  Akses siswa berlaku khusus selama sesi berlangsung dan otomatis berakhir setelah
                  waktu sesi habis.
                </span>
              </div>
            </div>
          </div>
        </div>
      </section>

      <footer className="mx-auto w-full max-w-5xl text-center text-xs text-[#78716C]">
        © {new Date().getFullYear()} Aksara Kelas · LMS &amp; E-Raport SD–SMA
      </footer>
    </main>
  );
}

export default function JoinPage() {
  return (
    <Suspense
      fallback={
        <main className="flex min-h-screen items-center justify-center bg-[#FAF7F2] p-4">
          <div className="flex items-center gap-2.5 rounded-xl border border-[#E7DFD3] bg-white px-5 py-3.5 text-sm font-semibold text-[#1C1917] shadow-sm">
            <Loader2 className="size-4 animate-spin text-[#C2410C]" />
            Memuat portal masuk sesi...
          </div>
        </main>
      }
    >
      <JoinPageContent />
    </Suspense>
  );
}
