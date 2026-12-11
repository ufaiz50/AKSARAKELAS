"use client";

import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  AlertTriangle,
  Ban,
  Check,
  Copy,
  Download,
  KeyRound,
  Loader2,
  Plus,
  Printer,
  RefreshCw,
  ShieldOff,
  X,
} from "lucide-react";
import { api } from "@/lib/api/client";
import {
  formatIndoDateTime,
  fromLocalDateTimeInputValue,
  getApiErrorMessage,
  toLocalDateTimeInputValue,
} from "@/lib/lms-helpers";
import type {
  GenerateTokensResponse,
  StudentAccessSession,
  StudentTokenCard,
  StudentTokenStatusItem,
} from "@/types/lms";
import { useToast } from "@/components/ui/toast-provider";

type StudentTokensTabProps = {
  taId: string;
  classId: string;
  className?: string;
  subjectTitle?: string;
  academicYearId: string;
  semesterId: string;
  canManage: boolean;
  schoolId?: string | null;
  isSuperAdmin: boolean;
};

export function StudentTokensTab({
  taId,
  classId,
  className,
  subjectTitle,
  academicYearId,
  semesterId,
  canManage,
  schoolId,
  isSuperAdmin,
}: StudentTokensTabProps) {
  const queryClient = useQueryClient();
  const { showToast } = useToast();

  const [selectedSessionId, setSelectedSessionId] = useState<string | null>(null);
  const [createOpen, setCreateOpen] = useState(false);
  const [newTitle, setNewTitle] = useState("");
  const [newType, setNewType] = useState<"lms_class" | "lms_assignment">("lms_class");
  const [newStartsAt, setNewStartsAt] = useState(() =>
    toLocalDateTimeInputValue(new Date().toISOString()),
  );
  const [newExpiresAt, setNewExpiresAt] = useState(() =>
    toLocalDateTimeInputValue(new Date(Date.now() + 2 * 60 * 60 * 1000).toISOString()),
  );
  const [allowMultiRedeem, setAllowMultiRedeem] = useState(true);

  // One-time printable cards modal
  const [printableCards, setPrintableCards] = useState<{
    sessionId: string;
    title: string;
    cards: StudentTokenCard[];
  } | null>(null);
  const [copiedId, setCopiedId] = useState<string | null>(null);
  const [downloadingPdf, setDownloadingPdf] = useState(false);

  const sessionsQuery = useQuery({
    queryKey: ["student-sessions", taId, classId],
    queryFn: async () => {
      const qs = new URLSearchParams({
        teaching_assignment_id: taId,
        offset: "0",
        limit: "50",
      });
      return (await api.get<{ data: StudentAccessSession[] }>(`/student-sessions?${qs.toString()}`))
        .data.data;
    },
  });

  const sessions = sessionsQuery.data ?? [];
  const activeSession =
    sessions.find((s) => s.id === selectedSessionId) ?? sessions[0] ?? null;

  const tokensQuery = useQuery({
    queryKey: ["student-session-tokens", activeSession?.id],
    enabled: Boolean(activeSession?.id),
    queryFn: async () =>
      (
        await api.get<{ data: StudentTokenStatusItem[] }>(
          `/student-sessions/${activeSession!.id}/tokens`,
        )
      ).data.data ?? [],
  });

  const createSessionMutation = useMutation({
    mutationFn: async () => {
      const startsIso = fromLocalDateTimeInputValue(newStartsAt);
      const expiresIso = fromLocalDateTimeInputValue(newExpiresAt);
      if (!expiresIso) {
        throw new Error("Waktu berakhir sesi wajib diisi.");
      }
      const payload: Record<string, unknown> = {
        academic_year_id: academicYearId,
        semester_id: semesterId,
        class_id: classId,
        teaching_assignment_id: taId,
        session_type: newType,
        title: newTitle.trim(),
        starts_at: startsIso,
        expires_at: expiresIso,
        allow_multi_redeem: allowMultiRedeem,
      };
      if (isSuperAdmin && schoolId) {
        payload.school_id = schoolId;
      }
      return (await api.post<{ data: StudentAccessSession }>("/student-sessions", payload)).data
        .data;
    },
    onSuccess: (created) => {
      showToast("Sesi akses siswa berhasil dibuat.", "success");
      setCreateOpen(false);
      setNewTitle("");
      setSelectedSessionId(created.id);
      void queryClient.invalidateQueries({ queryKey: ["student-sessions", taId, classId] });
    },
    onError: (err) => {
      showToast(getApiErrorMessage(err, "Gagal membuat sesi akses."), "error");
    },
  });

  const generateMutation = useMutation({
    mutationFn: async ({
      session,
      regenerateExisting,
    }: {
      session: StudentAccessSession;
      regenerateExisting: boolean;
    }) => {
      const res = await api.post<GenerateTokensResponse>(
        `/student-sessions/${session.id}/tokens/generate`,
        { regenerate_existing: regenerateExisting },
      );
      return { session, payload: res.data.data };
    },
    onSuccess: ({ session, payload }) => {
      if (payload.cards.length === 0) {
        showToast(
          "Semua siswa sudah memiliki token aktif. Gunakan Terbitkan Ulang atau Rotasi per siswa.",
          "info",
        );
      } else {
        setPrintableCards({
          sessionId: session.id,
          title: payload.title || session.title,
          cards: payload.cards,
        });
      }
      void queryClient.invalidateQueries({ queryKey: ["student-session-tokens", session.id] });
    },
    onError: (err) => {
      showToast(getApiErrorMessage(err, "Gagal menerbitkan token siswa."), "error");
    },
  });

  const rotateMutation = useMutation({
    mutationFn: async ({ session, studentId }: { session: StudentAccessSession; studentId: string }) =>
      (
        await api.post<{ data: StudentTokenCard }>(
          `/student-sessions/${session.id}/tokens/${studentId}/rotate`,
          {},
        )
      ).data.data,
    onSuccess: (card, vars) => {
      showToast(`Token baru diterbitkan untuk ${card.student_name}.`, "success");
      setPrintableCards({
        sessionId: vars.session.id,
        title: `${vars.session.title} (Rotasi)`,
        cards: [card],
      });
      void queryClient.invalidateQueries({ queryKey: ["student-session-tokens", vars.session.id] });
    },
    onError: (err) => {
      showToast(getApiErrorMessage(err, "Gagal merotasi token siswa."), "error");
    },
  });

  const revokeMutation = useMutation({
    mutationFn: async ({ sessionId, studentId }: { sessionId: string; studentId: string }) =>
      (
        await api.post(`/student-sessions/${sessionId}/tokens/${studentId}/revoke`, {
          reason: "revoked_by_teacher",
        })
      ).data,
    onSuccess: (_data, vars) => {
      showToast("Token siswa berhasil dicabut.", "success");
      void queryClient.invalidateQueries({ queryKey: ["student-session-tokens", vars.sessionId] });
    },
    onError: (err) => {
      showToast(getApiErrorMessage(err, "Gagal mencabut token."), "error");
    },
  });

  const closeSessionMutation = useMutation({
    mutationFn: async (sessionId: string) =>
      (await api.post(`/student-sessions/${sessionId}/close`, {})).data,
    onSuccess: (_data, sessionId) => {
      showToast("Sesi akses ditutup dan seluruh token aktif dicabut.", "success");
      void queryClient.invalidateQueries({ queryKey: ["student-sessions", taId, classId] });
      void queryClient.invalidateQueries({ queryKey: ["student-session-tokens", sessionId] });
    },
    onError: (err) => {
      showToast(getApiErrorMessage(err, "Gagal menutup sesi."), "error");
    },
  });

  const handleDownloadPdfA4 = async (session: StudentAccessSession) => {
    setDownloadingPdf(true);
    try {
      const res = await api.post<Blob>(
        `/student-sessions/${session.id}/tokens/generate-pdf`,
        {},
        { responseType: "blob", timeout: 60_000 },
      );
      const blob = new Blob([res.data], { type: "application/pdf" });
      const url = URL.createObjectURL(blob);
      const a = document.createElement("a");
      a.href = url;
      a.download = `kartu-token-${session.id.slice(0, 8)}.pdf`;
      document.body.appendChild(a);
      a.click();
      a.remove();
      setTimeout(() => URL.revokeObjectURL(url), 1500);
      showToast("PDF Kartu Akses A4 (QR + Kode) berhasil diunduh.", "success");
      void queryClient.invalidateQueries({ queryKey: ["student-session-tokens", session.id] });
    } catch (err) {
      showToast(getApiErrorMessage(err, "Gagal mengunduh PDF kartu akses."), "error");
    } finally {
      setDownloadingPdf(false);
    }
  };

  const handleCopyToken = async (card: StudentTokenCard) => {
    try {
      await navigator.clipboard.writeText(card.token_plain);
      setCopiedId(card.token_id);
      setTimeout(() => setCopiedId(null), 1500);
    } catch {
      showToast("Gagal menyalin kode ke clipboard.", "error");
    }
  };

  return (
    <div className="space-y-4">
      <div className="no-print flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="text-base font-bold text-slate-900">Token Akses Sesi Siswa</h2>
          <p className="text-xs text-slate-600">
            Terbitkan kartu kode &amp; QR sementara agar siswa masuk kelas tanpa kata sandi
            permanen.
          </p>
        </div>
        {canManage && (
          <button
            type="button"
            onClick={() => {
              setNewTitle(
                `Sesi ${subjectTitle || "Kelas"} · ${className || ""} (${new Date().toLocaleDateString("id-ID")})`.trim(),
              );
              setCreateOpen(true);
            }}
            className="inline-flex min-h-10 items-center gap-2 rounded-xl bg-emerald-700 px-4 py-2 text-xs font-semibold text-white hover:bg-emerald-800"
          >
            <Plus className="size-4" />
            Buat Sesi Token
          </button>
        )}
      </div>

      <div className="no-print grid grid-cols-1 gap-5 lg:grid-cols-12">
        {/* Session list */}
        <div className="space-y-2 lg:col-span-4">
          {sessionsQuery.isLoading ? (
            <div className="space-y-2">
              {[1, 2].map((n) => (
                <div key={n} className="h-20 animate-pulse rounded-xl border border-slate-200 bg-white" />
              ))}
            </div>
          ) : sessions.length === 0 ? (
            <div className="rounded-2xl border border-dashed border-slate-300 bg-white px-5 py-10 text-center">
              <KeyRound className="mx-auto mb-2 size-6 text-slate-400" />
              <p className="text-sm font-bold text-slate-800">Belum ada sesi token</p>
              <p className="mt-1 text-xs text-slate-500">
                Buat sesi baru lalu cetak kartu QR A4 untuk dibagikan ke siswa.
              </p>
            </div>
          ) : (
            sessions.map((sess) => {
              const active = activeSession?.id === sess.id;
              const isSessionActive =
                sess.status === "active" && new Date(sess.expires_at).getTime() > Date.now();
              return (
                <button
                  key={sess.id}
                  type="button"
                  onClick={() => setSelectedSessionId(sess.id)}
                  className={`w-full rounded-xl border p-3.5 text-left transition ${
                    active
                      ? "border-indigo-300 bg-indigo-50/50"
                      : "border-slate-200 bg-white hover:border-slate-300"
                  }`}
                >
                  <div className="flex items-center justify-between gap-2">
                    <span className="truncate text-xs font-bold text-slate-900">{sess.title}</span>
                    <span
                      className={`shrink-0 rounded border px-1.5 py-0.5 text-[10px] font-bold ${
                        isSessionActive
                          ? "border-emerald-200 bg-emerald-50 text-emerald-800"
                          : "border-slate-200 bg-slate-100 text-slate-600"
                      }`}
                    >
                      {isSessionActive ? "Aktif" : "Berakhir"}
                    </span>
                  </div>
                  <p className="mt-1 text-[11px] text-slate-500 tabular-nums">
                    Berlaku s/d {formatIndoDateTime(sess.expires_at)}
                  </p>
                  <p className="mt-0.5 text-[11px] text-slate-500">
                    {sess.allow_multi_redeem ? "Bisa masuk ulang" : "Sekali pakai"}
                  </p>
                </button>
              );
            })
          )}
        </div>

        {/* Selected session detail & token status table */}
        <div className="lg:col-span-8">
          {!activeSession ? (
            <div className="flex min-h-56 items-center justify-center rounded-2xl border border-slate-200 bg-white p-6 text-xs text-slate-500">
              Pilih sesi token di sebelah kiri.
            </div>
          ) : (
            <div className="overflow-hidden rounded-2xl border border-slate-200 bg-white">
              <div className="flex flex-wrap items-center justify-between gap-3 border-b border-slate-200 bg-slate-50/80 px-4 py-3.5">
                <div className="min-w-0">
                  <h3 className="truncate text-sm font-bold text-slate-900">
                    {activeSession.title}
                  </h3>
                  <p className="text-xs text-slate-500 tabular-nums">
                    Mulai {formatIndoDateTime(activeSession.starts_at)} · Berakhir{" "}
                    {formatIndoDateTime(activeSession.expires_at)}
                  </p>
                </div>

                {canManage && activeSession.status === "active" && (
                  <div className="flex flex-wrap items-center gap-2">
                    <button
                      type="button"
                      disabled={generateMutation.isPending}
                      onClick={() =>
                        generateMutation.mutate({
                          session: activeSession,
                          regenerateExisting: (tokensQuery.data?.length ?? 0) > 0,
                        })
                      }
                      className="inline-flex min-h-9 items-center gap-1.5 rounded-lg bg-emerald-700 px-3 py-1.5 text-xs font-semibold text-white hover:bg-emerald-800 disabled:opacity-60"
                    >
                      {generateMutation.isPending ? (
                        <Loader2 className="size-3.5 animate-spin" />
                      ) : (
                        <KeyRound className="size-3.5" />
                      )}
                      {(tokensQuery.data?.length ?? 0) > 0
                        ? "Terbitkan Ulang & Cetak"
                        : "Terbitkan Token"}
                    </button>
                    <button
                      type="button"
                      disabled={downloadingPdf}
                      onClick={() => {
                        const hasExistingTokens = (tokensQuery.data?.length ?? 0) > 0;
                        if (
                          hasExistingTokens &&
                          !window.confirm(
                            "Sesi ini sudah memiliki token aktif. Mengunduh lembar PDF A4 (QR) baru akan menerbitkan ulang dan mencabut seluruh token aktif sebelumnya. Lanjutkan?",
                          )
                        ) {
                          return;
                        }
                        void handleDownloadPdfA4(activeSession);
                      }}
                      title="Terbitkan langsung & unduh kartu PDF A4 (QR) untuk seluruh siswa"
                      className="inline-flex min-h-9 items-center gap-1.5 rounded-lg border border-indigo-200 bg-indigo-50 px-3 py-1.5 text-xs font-semibold text-indigo-800 hover:bg-indigo-100 disabled:opacity-60"
                    >
                      {downloadingPdf ? (
                        <Loader2 className="size-3.5 animate-spin" />
                      ) : (
                        <Download className="size-3.5" />
                      )}
                      {(tokensQuery.data?.length ?? 0) > 0
                        ? "Terbitkan Ulang PDF A4 (QR)"
                        : "Terbitkan & Unduh PDF A4 (QR)"}
                    </button>
                    <button
                      type="button"
                      disabled={closeSessionMutation.isPending}
                      onClick={() => {
                        if (
                          window.confirm(
                            "Tutup sesi ini? Seluruh siswa yang sedang masuk dengan token sesi ini akan langsung keluar.",
                          )
                        ) {
                          closeSessionMutation.mutate(activeSession.id);
                        }
                      }}
                      className="inline-flex min-h-9 items-center gap-1.5 rounded-lg border border-rose-200 bg-white px-3 py-1.5 text-xs font-semibold text-rose-700 hover:bg-rose-50"
                    >
                      <ShieldOff className="size-3.5" />
                      Tutup Sesi
                    </button>
                  </div>
                )}
              </div>

              <div className="overflow-x-auto">
                <table className="w-full text-left text-xs">
                  <thead className="border-b border-slate-200 bg-white text-[11px] font-bold uppercase tracking-wider text-slate-500">
                    <tr>
                      <th className="px-4 py-3">Siswa</th>
                      <th className="px-3 py-3">Petunjuk Kode</th>
                      <th className="px-3 py-3">Status</th>
                      <th className="px-3 py-3 text-right">Masuk</th>
                      {canManage && <th className="px-4 py-3 text-right">Aksi</th>}
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-slate-100">
                    {tokensQuery.isLoading ? (
                      <tr>
                        <td colSpan={5} className="px-4 py-10 text-center text-slate-500">
                          Memuat daftar token...
                        </td>
                      </tr>
                    ) : (tokensQuery.data ?? []).length === 0 ? (
                      <tr>
                        <td colSpan={5} className="px-4 py-10 text-center text-slate-500">
                          Belum ada token diterbitkan untuk sesi ini. Klik{" "}
                          <b>Terbitkan Token</b> atau <b>Terbitkan &amp; Unduh PDF A4 (QR)</b> di
                          atas.
                        </td>
                      </tr>
                    ) : (
                      (tokensQuery.data ?? []).map((tok) => (
                        <tr key={tok.id} className="hover:bg-slate-50/70">
                          <td className="px-4 py-2.5">
                            <p className="font-semibold text-slate-900">{tok.student_name}</p>
                            {tok.nis && (
                              <p className="text-[11px] text-slate-500 tabular-nums">
                                NIS {tok.nis}
                              </p>
                            )}
                          </td>
                          <td className="px-3 py-2.5 font-mono text-xs font-bold text-slate-700">
                            {tok.token_hint}
                          </td>
                          <td className="px-3 py-2.5">
                            {tok.revoked_at ? (
                              <span className="inline-flex rounded-md border border-rose-200 bg-rose-50 px-2 py-0.5 text-[11px] font-semibold text-rose-800">
                                Dicabut
                              </span>
                            ) : tok.is_active ? (
                              <span
                                className={`inline-flex rounded-md border px-2 py-0.5 text-[11px] font-semibold ${
                                  tok.redeem_count > 0
                                    ? "border-emerald-200 bg-emerald-50 text-emerald-800"
                                    : "border-sky-200 bg-sky-50 text-sky-800"
                                }`}
                              >
                                {tok.redeem_count > 0 ? "Sudah Masuk" : "Aktif"}
                              </span>
                            ) : (
                              <span className="inline-flex rounded-md border border-slate-200 bg-slate-100 px-2 py-0.5 text-[11px] font-semibold text-slate-600">
                                Kedaluwarsa
                              </span>
                            )}
                          </td>
                          <td className="px-3 py-2.5 text-right tabular-nums text-slate-700">
                            {tok.redeem_count}x
                          </td>
                          {canManage && (
                            <td className="px-4 py-2.5 text-right">
                              {activeSession.status === "active" && !tok.revoked_at && (
                                <div className="inline-flex items-center gap-1.5">
                                  <button
                                    type="button"
                                    disabled={rotateMutation.isPending}
                                    onClick={() =>
                                      rotateMutation.mutate({
                                        session: activeSession,
                                        studentId: tok.student_id,
                                      })
                                    }
                                    title="Rotasi token (terbitkan kode baru, cabut kode lama)"
                                    className="inline-flex items-center gap-1 rounded-lg border border-slate-200 bg-white px-2.5 py-1 text-[11px] font-semibold text-slate-700 hover:bg-slate-50"
                                  >
                                    <RefreshCw className="size-3" />
                                    Rotasi
                                  </button>
                                  <button
                                    type="button"
                                    disabled={revokeMutation.isPending}
                                    onClick={() =>
                                      revokeMutation.mutate({
                                        sessionId: activeSession.id,
                                        studentId: tok.student_id,
                                      })
                                    }
                                    title="Cabut token siswa ini"
                                    className="inline-flex items-center gap-1 rounded-lg border border-rose-200 bg-white px-2.5 py-1 text-[11px] font-semibold text-rose-700 hover:bg-rose-50"
                                  >
                                    <Ban className="size-3" />
                                    Cabut
                                  </button>
                                </div>
                              )}
                            </td>
                          )}
                        </tr>
                      ))
                    )}
                  </tbody>
                </table>
              </div>
            </div>
          )}
        </div>
      </div>

      {/* Create Session Modal */}
      {createOpen && (
        <div
          className="no-print fixed inset-0 z-50 flex items-center justify-center bg-slate-900/45 p-4 backdrop-blur-xs"
          role="dialog"
          aria-modal="true"
        >
          <div className="w-full max-w-lg rounded-2xl border border-slate-200 bg-white shadow-xl">
            <div className="flex items-center justify-between border-b border-slate-200 px-5 py-4">
              <h3 className="text-base font-bold text-slate-900">Buat Sesi Token Siswa</h3>
              <button
                type="button"
                onClick={() => setCreateOpen(false)}
                className="inline-flex size-8 items-center justify-center rounded-lg text-slate-500 hover:bg-slate-100"
              >
                <X className="size-4" />
              </button>
            </div>
            <form
              onSubmit={(e) => {
                e.preventDefault();
                if (!newTitle.trim()) {
                  showToast("Judul sesi wajib diisi.", "warning");
                  return;
                }
                createSessionMutation.mutate();
              }}
              className="space-y-4 p-5"
            >
              <div>
                <label className="mb-1.5 block text-xs font-semibold text-slate-700">
                  Judul Sesi
                </label>
                <input
                  type="text"
                  maxLength={200}
                  value={newTitle}
                  onChange={(e) => setNewTitle(e.target.value)}
                  placeholder="Contoh: Sesi Matematika VII-A — Pertemuan 4"
                  className="min-h-10 w-full rounded-xl border border-slate-300 px-3.5 py-2 text-sm"
                />
              </div>
              <div>
                <label className="mb-1.5 block text-xs font-semibold text-slate-700">
                  Jenis Sesi
                </label>
                <select
                  value={newType}
                  onChange={(e) => setNewType(e.target.value as "lms_class" | "lms_assignment")}
                  className="min-h-10 w-full rounded-xl border border-slate-300 bg-white px-3 py-2 text-sm"
                >
                  <option value="lms_class">Kelas Virtual (Materi, Tugas, Presensi)</option>
                  <option value="lms_assignment">Khusus Pengerjaan Tugas</option>
                </select>
              </div>
              <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                <div>
                  <label className="mb-1.5 block text-xs font-semibold text-slate-700">
                    Mulai Berlaku
                  </label>
                  <input
                    type="datetime-local"
                    value={newStartsAt}
                    onChange={(e) => setNewStartsAt(e.target.value)}
                    className="min-h-10 w-full rounded-xl border border-slate-300 px-3 py-2 text-sm tabular-nums"
                  />
                </div>
                <div>
                  <label className="mb-1.5 block text-xs font-semibold text-slate-700">
                    Berakhir Pada
                  </label>
                  <input
                    type="datetime-local"
                    value={newExpiresAt}
                    onChange={(e) => setNewExpiresAt(e.target.value)}
                    className="min-h-10 w-full rounded-xl border border-slate-300 px-3 py-2 text-sm tabular-nums"
                  />
                </div>
              </div>
              <label className="flex cursor-pointer items-center gap-2.5 text-xs font-semibold text-slate-700">
                <input
                  type="checkbox"
                  checked={allowMultiRedeem}
                  onChange={(e) => setAllowMultiRedeem(e.target.checked)}
                  className="size-4 accent-emerald-700"
                />
                Izinkan siswa masuk ulang dengan kode yang sama selama sesi aktif
              </label>
              <div className="flex justify-end gap-2 border-t border-slate-100 pt-4">
                <button
                  type="button"
                  onClick={() => setCreateOpen(false)}
                  className="min-h-10 rounded-xl border border-slate-200 px-4 py-2 text-xs font-semibold text-slate-700"
                >
                  Batal
                </button>
                <button
                  type="submit"
                  disabled={createSessionMutation.isPending}
                  className="inline-flex min-h-10 items-center gap-2 rounded-xl bg-emerald-700 px-4 py-2 text-xs font-semibold text-white hover:bg-emerald-800 disabled:opacity-60"
                >
                  {createSessionMutation.isPending && <Loader2 className="size-3.5 animate-spin" />}
                  Buat Sesi
                </button>
              </div>
            </form>
          </div>
        </div>
      )}

      {/* One-Time Printable A4 Token Cards Modal */}
      {printableCards && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-4 backdrop-blur-xs print:static print:block print:bg-white print:p-0"
          role="dialog"
          aria-modal="true"
        >
          <div className="flex max-h-[92vh] w-full max-w-4xl flex-col overflow-hidden rounded-2xl border border-slate-200 bg-white shadow-2xl print:max-h-none print:max-w-none print:rounded-none print:border-0 print:shadow-none">
            <div className="no-print flex flex-wrap items-center justify-between gap-3 border-b border-slate-200 px-5 py-4">
              <div>
                <h3 className="text-base font-bold text-slate-900">
                  Kartu Token Sesi — {printableCards.title}
                </h3>
                <p className="text-xs text-slate-500 tabular-nums">
                  {printableCards.cards.length} kartu diterbitkan
                </p>
              </div>
              <div className="flex flex-wrap items-center gap-2">
                <button
                  type="button"
                  onClick={() => window.print()}
                  className="inline-flex min-h-9 items-center gap-1.5 rounded-lg bg-emerald-700 px-3.5 py-1.5 text-xs font-semibold text-white hover:bg-emerald-800"
                >
                  <Printer className="size-3.5" />
                  Cetak A4
                </button>
                <button
                  type="button"
                  onClick={() => setPrintableCards(null)}
                  className="inline-flex size-9 items-center justify-center rounded-lg border border-slate-200 text-slate-600 hover:bg-slate-50"
                >
                  <X className="size-4" />
                </button>
              </div>
            </div>

            <div className="no-print border-b border-amber-200 bg-amber-50 px-5 py-3 text-xs font-semibold text-amber-950 flex items-center gap-2">
              <AlertTriangle className="size-4 shrink-0 text-amber-700" />
              <span>
                Token hanya ditampilkan sekali; cetak sekarang melalui <b>Cetak A4</b> atau salin
                kode sebelum menutup jendela ini agar seluruh kode tetap valid.
              </span>
            </div>

            <div className="flex-1 overflow-y-auto p-5 print:overflow-visible print:p-0">
              <div className="mb-3 hidden border-b border-slate-300 pb-2 print:block">
                <p className="text-sm font-bold text-slate-900">
                  Aksara Kelas — Kartu Akses Sesi Siswa · {printableCards.title}
                </p>
              </div>

              <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 print:grid-cols-2 print:gap-3">
                {printableCards.cards.map((card) => (
                  <div
                    key={card.token_id}
                    className="lms-print-card rounded-xl border border-slate-300 bg-white p-4"
                  >
                    <div className="flex items-start justify-between gap-2">
                      <div className="min-w-0">
                        <p className="text-[10px] font-bold uppercase tracking-wider text-emerald-800">
                          Aksara Kelas · Kartu Akses Sesi
                        </p>
                        <p className="mt-1 truncate text-sm font-bold text-slate-900">
                          {card.student_name}
                        </p>
                        <p className="text-[11px] text-slate-600 tabular-nums">
                          {card.nis ? `NIS ${card.nis}` : "Siswa"}
                          {className ? ` · ${className}` : ""}
                        </p>
                      </div>
                      <button
                        type="button"
                        onClick={() => void handleCopyToken(card)}
                        className="no-print inline-flex shrink-0 items-center gap-1 rounded-lg border border-slate-200 px-2 py-1 text-[11px] font-semibold text-slate-600 hover:bg-slate-50"
                      >
                        {copiedId === card.token_id ? (
                          <>
                            <Check className="size-3 text-emerald-700" />
                            Tersalin
                          </>
                        ) : (
                          <>
                            <Copy className="size-3" />
                            Salin
                          </>
                        )}
                      </button>
                    </div>

                    <div className="mt-3 rounded-lg border-2 border-slate-800 bg-slate-50 px-3 py-2 text-center font-mono text-lg font-bold tracking-[0.16em] text-slate-900">
                      {card.token_plain}
                    </div>

                    <div className="mt-2.5 flex items-center justify-between gap-2 text-[10px] text-slate-600">
                      <span className="truncate">Buka: /join</span>
                      <span className="shrink-0 tabular-nums">
                        s/d {formatIndoDateTime(card.expires_at)}
                      </span>
                    </div>
                  </div>
                ))}
              </div>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
