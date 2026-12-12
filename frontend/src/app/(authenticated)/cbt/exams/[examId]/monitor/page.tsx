"use client";

import { useEffect, useMemo, useState } from "react";
import Link from "next/link";
import { useParams } from "next/navigation";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  Activity,
  AlertTriangle,
  ArrowLeft,
  Check,
  CheckCircle2,
  Clock,
  Copy,
  Download,
  FileEdit,
  KeyRound,
  Loader2,
  Printer,
  RefreshCw,
  Users,
  X,
} from "lucide-react";
import { api } from "@/lib/api/client";
import { auth, canWriteAcademics } from "@/lib/auth";
import { useRoleGuard } from "@/hooks/use-role-guard";
import { formatIndoDateTime, getApiErrorMessage } from "@/lib/lms-helpers";
import type { StudentAccessSession, StudentTokenCard } from "@/types/lms";
import {
  CBT_CATEGORY_LABELS,
  formatCountdownHMS,
  parseJsonObjectSafe,
  type CBTAttemptStatus,
  type CBTEssayQueueItem,
  type CBTExamTokenSessionResponse,
  type ProctorAttemptItem,
  type TeacherCBTExamDetailData,
} from "@/types/cbt";
import { MathHtml } from "@/components/cbt/math-html";
import { useToast } from "@/components/ui/toast-provider";

function attemptStatusMeta(status: CBTAttemptStatus) {
  switch (status) {
    case "in_progress":
      return {
        label: "Mengerjakan",
        cls: "border-sky-200 bg-sky-50 text-sky-800",
      };
    case "submitted":
      return {
        label: "Dikumpulkan",
        cls: "border-indigo-200 bg-indigo-50 text-indigo-800",
      };
    case "auto_submitted":
      return {
        label: "Otomatis Kumpul",
        cls: "border-amber-200 bg-amber-50 text-amber-900",
      };
    case "graded":
      return {
        label: "Dinilai",
        cls: "border-emerald-200 bg-emerald-50 text-emerald-800",
      };
    default:
      return {
        label: status,
        cls: "border-slate-200 bg-slate-100 text-slate-700",
      };
  }
}

export default function CbtProctorMonitorPage() {
  useRoleGuard(["super_admin", "admin", "kepsek", "wali_kelas", "guru_mapel"]);
  const params = useParams<{ examId: string }>();
  const examId = typeof params?.examId === "string" ? params.examId : "";
  const queryClient = useQueryClient();
  const { showToast } = useToast();

  const role = auth.getRole();
  const canManage = canWriteAcademics(role);

  const [nowTick, setNowTick] = useState(() => Date.now());
  const [serverOffsetMs, setServerOffsetMs] = useState(0);

  // Printable one-time token cards modal
  const [printableCards, setPrintableCards] = useState<{
    sessionId: string;
    title: string;
    cards: StudentTokenCard[];
  } | null>(null);
  const [copiedId, setCopiedId] = useState<string | null>(null);
  const [downloadingPdf, setDownloadingPdf] = useState(false);

  // Essay Grading Slide-over Drawer
  const [essayDrawerOpen, setEssayDrawerOpen] = useState(false);
  const [essayPendingOnly, setEssayPendingOnly] = useState(true);
  const [gradeDrafts, setGradeDrafts] = useState<
    Record<string, { points: string; feedback: string }>
  >({});

  useEffect(() => {
    const id = window.setInterval(() => setNowTick(Date.now()), 1000);
    return () => window.clearInterval(id);
  }, []);

  const examDetailQuery = useQuery({
    queryKey: ["cbt-exam-detail", examId],
    enabled: Boolean(examId),
    queryFn: async () => {
      const res = await api.get<{ data: TeacherCBTExamDetailData }>(
        `/cbt/exams/${encodeURIComponent(examId)}`,
      );
      if (res.data.data.server_now) {
        const srv = Date.parse(res.data.data.server_now);
        if (!Number.isNaN(srv)) setServerOffsetMs(srv - Date.now());
      }
      return res.data.data;
    },
  });

  const exam = examDetailQuery.data?.exam;
  const stats = examDetailQuery.data?.stats;

  const attemptsQuery = useQuery({
    queryKey: ["cbt-exam-attempts", examId],
    enabled: Boolean(examId),
    refetchInterval: 15_000,
    queryFn: async () => {
      const res = await api.get<{ data: ProctorAttemptItem[]; server_now?: string }>(
        `/cbt/exams/${encodeURIComponent(examId)}/attempts`,
      );
      if (res.data.server_now) {
        const srv = Date.parse(res.data.server_now);
        if (!Number.isNaN(srv)) setServerOffsetMs(srv - Date.now());
      }
      return res.data.data ?? [];
    },
  });

  const sessionsQuery = useQuery({
    queryKey: ["cbt-exam-sessions", exam?.teaching_assignment_id ?? "", examId],
    enabled: Boolean(exam?.teaching_assignment_id),
    queryFn: async () => {
      const qs = new URLSearchParams({
        teaching_assignment_id: exam!.teaching_assignment_id,
        session_type: "cbt_exam",
        offset: "0",
        limit: "50",
      });
      const list =
        (await api.get<{ data: StudentAccessSession[] }>(`/student-sessions?${qs.toString()}`))
          .data.data ?? [];
      return list.filter((s) => s.target_entity_id === examId);
    },
  });

  const activeTokenSession = useMemo(() => {
    const list = sessionsQuery.data ?? [];
    return list.find((s) => s.status === "active") ?? list[0] ?? null;
  }, [sessionsQuery.data]);

  const essayQueueQuery = useQuery({
    queryKey: ["cbt-essay-queue", examId, essayPendingOnly],
    enabled: Boolean(examId) && canManage && essayDrawerOpen,
    queryFn: async () => {
      const qs = essayPendingOnly ? "?pending_only=true" : "";
      const res = await api.get<{ data: CBTEssayQueueItem[]; count: number }>(
        `/cbt/exams/${encodeURIComponent(examId)}/essay-queue${qs}`,
      );
      return res.data.data ?? [];
    },
  });

  const createTokenSessionMutation = useMutation({
    mutationFn: async () =>
      (
        await api.post<CBTExamTokenSessionResponse>(
          `/cbt/exams/${encodeURIComponent(examId)}/token-session`,
          { generate_tokens: true },
        )
      ).data.data,
    onSuccess: (payload) => {
      showToast(
        `Sesi token ujian sekali pakai dibuat (${payload.count} kartu diterbitkan).`,
        "success",
      );
      setPrintableCards({
        sessionId: payload.session.id,
        title: payload.session.title,
        cards: payload.cards ?? [],
      });
      void queryClient.invalidateQueries({ queryKey: ["cbt-exam-sessions"] });
    },
    onError: (err) => {
      showToast(getApiErrorMessage(err, "Gagal membuat sesi token ujian."), "error");
    },
  });

  const rotateTokenMutation = useMutation({
    mutationFn: async ({ sessionId, studentId }: { sessionId: string; studentId: string }) =>
      (
        await api.post<{ data: StudentTokenCard }>(
          `/student-sessions/${encodeURIComponent(sessionId)}/tokens/${encodeURIComponent(studentId)}/rotate`,
          {},
        )
      ).data.data,
    onSuccess: (card, vars) => {
      showToast(
        `Token baru untuk ${card.student_name} siap digunakan untuk melanjutkan ujian.`,
        "success",
      );
      setPrintableCards({
        sessionId: vars.sessionId,
        title: `${exam?.title ?? "Ujian CBT"} (Rotasi Perangkat)`,
        cards: [card],
      });
    },
    onError: (err) => {
      showToast(getApiErrorMessage(err, "Gagal merotasi token siswa."), "error");
    },
  });

  const gradeEssayMutation = useMutation({
    mutationFn: async ({
      item,
      points,
      feedback,
    }: {
      item: CBTEssayQueueItem;
      points: number;
      feedback: string;
    }) =>
      (
        await api.put(
          `/cbt/attempts/${encodeURIComponent(item.attempt_id)}/answers/${encodeURIComponent(item.answer_id)}/grade`,
          { points_awarded: points, grader_feedback: feedback },
        )
      ).data,
    onSuccess: (_data, vars) => {
      showToast(`Nilai esai ${vars.item.student_name} tersimpan.`, "success");
      void queryClient.invalidateQueries({ queryKey: ["cbt-essay-queue", examId] });
      void queryClient.invalidateQueries({ queryKey: ["cbt-exam-attempts", examId] });
      void queryClient.invalidateQueries({ queryKey: ["cbt-exam-detail", examId] });
    },
    onError: (err) => {
      showToast(getApiErrorMessage(err, "Gagal menyimpan nilai esai."), "error");
    },
  });

  const handleDownloadPdfCards = async (sessionId: string) => {
    setDownloadingPdf(true);
    try {
      const res = await api.post<Blob>(
        `/student-sessions/${encodeURIComponent(sessionId)}/tokens/generate-pdf`,
        {},
        { responseType: "blob", timeout: 60_000 },
      );
      const blob = new Blob([res.data], { type: "application/pdf" });
      const url = URL.createObjectURL(blob);
      const a = document.createElement("a");
      a.href = url;
      a.download = `kartu-cbt-${sessionId.slice(0, 8)}.pdf`;
      document.body.appendChild(a);
      a.click();
      a.remove();
      setTimeout(() => URL.revokeObjectURL(url), 1500);
      showToast("PDF Kartu Ujian A4 (QR + Kode) berhasil diunduh.", "success");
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
      showToast("Gagal menyalin kode token.", "error");
    }
  };

  if (examDetailQuery.isLoading) {
    return (
      <div className="flex min-h-64 items-center justify-center rounded-2xl border border-[#E7DFD3] bg-white">
        <Loader2 className="mr-2 size-5 animate-spin text-[#C2410C]" />
        <span className="text-sm font-semibold text-slate-600">Memuat dashboard proktor...</span>
      </div>
    );
  }

  if (examDetailQuery.isError || !exam) {
    return (
      <div className="rounded-2xl border border-rose-200 bg-rose-50 px-6 py-10 text-center">
        <p className="text-base font-bold text-rose-900">Data ujian tidak ditemukan</p>
        <Link
          href="/kelas"
          className="mt-4 inline-flex min-h-10 items-center gap-1.5 rounded-xl bg-slate-900 px-4 py-2 text-xs font-semibold text-white"
        >
          <ArrowLeft className="size-4" />
          Kembali ke Kelas Virtual
        </Link>
      </div>
    );
  }

  const attempts = attemptsQuery.data ?? [];
  const questionCount = stats?.question_count ?? examDetailQuery.data?.questions.length ?? 0;
  const serverNowMs = nowTick + serverOffsetMs;

  return (
    <div className="space-y-5">
      {/* Header */}
      <div className="no-print rounded-2xl border border-[#E7DFD3] bg-white p-5">
        <Link
          href={`/kelas/${encodeURIComponent(exam.teaching_assignment_id)}`}
          className="inline-flex items-center gap-1.5 text-xs font-semibold text-slate-500 transition hover:text-[#9A3412]"
        >
          <ArrowLeft className="size-3.5" />
          Kembali ke Kelas Virtual
        </Link>

        <div className="mt-3 flex flex-wrap items-start justify-between gap-4">
          <div className="min-w-0">
            <div className="flex flex-wrap items-center gap-2">
              <span className="inline-flex items-center gap-1 rounded-md border border-indigo-200 bg-indigo-50 px-2 py-0.5 text-[11px] font-bold text-indigo-800">
                <Activity className="size-3" />
                Live Proktor CBT
              </span>
              <span className="inline-flex rounded-md border border-slate-200 bg-slate-100 px-2 py-0.5 text-[11px] font-bold text-slate-700">
                {CBT_CATEGORY_LABELS[exam.assessment_category]}
              </span>
              <span className="inline-flex rounded-md border border-emerald-200 bg-emerald-50 px-2 py-0.5 text-[11px] font-bold text-emerald-800 uppercase">
                {exam.status}
              </span>
            </div>
            <h1 className="mt-2 text-xl font-bold tracking-tight text-slate-900 sm:text-2xl">
              {exam.title}
            </h1>
            <p className="mt-1 text-xs text-slate-500 tabular-nums">
              {questionCount} soal · {exam.duration_minutes} menit · Buka{" "}
              {formatIndoDateTime(exam.opens_at)} s/d {formatIndoDateTime(exam.closes_at)}
            </p>
          </div>

          <div className="flex flex-wrap items-center gap-2">
            {canManage && (
              <>
                <button
                  type="button"
                  disabled={createTokenSessionMutation.isPending}
                  onClick={() => createTokenSessionMutation.mutate()}
                  className="inline-flex min-h-10 items-center gap-1.5 rounded-xl bg-[#C2410C] px-4 py-2 text-xs font-semibold text-white hover:bg-[#9A3412] disabled:opacity-55"
                >
                  {createTokenSessionMutation.isPending ? (
                    <Loader2 className="size-4 animate-spin" />
                  ) : (
                    <KeyRound className="size-4" />
                  )}
                  Buat Sesi Token Ujian (Sekali Pakai)
                </button>
                {activeTokenSession && (
                  <button
                    type="button"
                    disabled={downloadingPdf}
                    onClick={() => {
                      if (
                        window.confirm(
                          "Unduh PDF A4 (QR + Kode)? Token aktif sebelumnya pada sesi ini akan diterbitkan ulang.",
                        )
                      ) {
                        void handleDownloadPdfCards(activeTokenSession.id);
                      }
                    }}
                    className="inline-flex min-h-10 items-center gap-1.5 rounded-xl border border-indigo-200 bg-indigo-50 px-3.5 py-2 text-xs font-semibold text-indigo-800 hover:bg-indigo-100 disabled:opacity-55"
                  >
                    {downloadingPdf ? (
                      <Loader2 className="size-4 animate-spin" />
                    ) : (
                      <Download className="size-4" />
                    )}
                    PDF Kartu QR A4
                  </button>
                )}
                <button
                  type="button"
                  onClick={() => setEssayDrawerOpen(true)}
                  className="inline-flex min-h-10 items-center gap-1.5 rounded-xl border border-amber-300 bg-amber-50 px-3.5 py-2 text-xs font-bold text-amber-900 hover:bg-amber-100"
                >
                  <FileEdit className="size-4" />
                  Koreksi Esai
                  {(stats?.essay_pending_count ?? 0) > 0 && (
                    <span className="rounded-md bg-amber-600 px-1.5 py-0.5 text-[10px] font-bold text-white tabular-nums">
                      {stats?.essay_pending_count}
                    </span>
                  )}
                </button>
              </>
            )}
          </div>
        </div>

        {/* Summary KPI Strip */}
        <div className="mt-5 grid grid-cols-2 gap-3 border-t border-slate-100 pt-4 sm:grid-cols-4">
          <div className="rounded-xl border border-slate-200 bg-slate-50/80 p-3 tabular-nums">
            <p className="text-[11px] font-semibold text-slate-500">Total Peserta</p>
            <p className="mt-1 text-xl font-bold text-slate-900">{attempts.length}</p>
          </div>
          <div className="rounded-xl border border-sky-200 bg-sky-50/70 p-3 tabular-nums">
            <p className="text-[11px] font-semibold text-sky-700">Sedang Mengerjakan</p>
            <p className="mt-1 text-xl font-bold text-sky-900">
              {attempts.filter((a) => a.status === "in_progress").length}
            </p>
          </div>
          <div className="rounded-xl border border-emerald-200 bg-emerald-50/70 p-3 tabular-nums">
            <p className="text-[11px] font-semibold text-emerald-700">Selesai / Dinilai</p>
            <p className="mt-1 text-xl font-bold text-emerald-900">
              {attempts.filter((a) => a.status !== "in_progress").length}
            </p>
          </div>
          <div className="rounded-xl border border-amber-200 bg-amber-50/70 p-3 tabular-nums">
            <p className="text-[11px] font-semibold text-amber-800">Menunggu Koreksi Esai</p>
            <p className="mt-1 text-xl font-bold text-amber-950">
              {attempts.filter((a) => a.needs_essay_grading).length}
            </p>
          </div>
        </div>
      </div>

      {/* Live Student Attempts Table */}
      <div className="no-print overflow-hidden rounded-2xl border border-[#E7DFD3] bg-white">
        <div className="flex flex-wrap items-center justify-between gap-3 border-b border-slate-200 bg-slate-50/80 px-5 py-3.5">
          <div className="flex items-center gap-2">
            <Users className="size-4 text-emerald-700" />
            <h2 className="text-sm font-bold text-slate-900">Daftar Peserta &amp; Status Ujian</h2>
            <span className="rounded-md bg-emerald-100 px-2 py-0.5 text-[10px] font-bold text-emerald-800">
              Auto-refresh 15 dtk
            </span>
          </div>
          <button
            type="button"
            onClick={() => {
              void attemptsQuery.refetch();
              void examDetailQuery.refetch();
            }}
            className="inline-flex min-h-8 items-center gap-1.5 rounded-lg border border-[#E7DFD3] bg-white px-3 py-1 text-xs font-semibold text-slate-700 hover:bg-slate-50"
          >
            <RefreshCw className={`size-3.5 ${attemptsQuery.isFetching ? "animate-spin" : ""}`} />
            Segarkan
          </button>
        </div>

        <div className="overflow-x-auto">
          <table className="w-full text-left text-xs">
            <thead className="sticky top-0 border-b border-[#E7DFD3] bg-white text-[11px] font-bold uppercase tracking-wider text-slate-500">
              <tr>
                <th className="px-4 py-3">Siswa</th>
                <th className="px-3 py-3">Status</th>
                <th className="px-3 py-3 text-right">Terjawab</th>
                <th className="px-3 py-3 text-right">Sisa Waktu</th>
                <th className="px-3 py-3 text-right">Nilai Akhir</th>
                {canManage && activeTokenSession && (
                  <th className="px-4 py-3 text-right">Pemulihan Token</th>
                )}
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {attemptsQuery.isLoading ? (
                <tr>
                  <td colSpan={6} className="px-4 py-10 text-center text-slate-500">
                    Memuat data peserta...
                  </td>
                </tr>
              ) : attempts.length === 0 ? (
                <tr>
                  <td colSpan={6} className="px-4 py-12 text-center text-slate-500">
                    Belum ada siswa yang memulai ujian ini.
                  </td>
                </tr>
              ) : (
                attempts.map((att) => {
                  const st = attemptStatusMeta(att.status);
                  const expMs = Date.parse(att.expires_at);
                  const remainingSec =
                    att.status === "in_progress" && !Number.isNaN(expMs)
                      ? Math.max(0, Math.floor((expMs - serverNowMs) / 1000))
                      : 0;
                  return (
                    <tr key={att.id} className="hover:bg-slate-50/70">
                      <td className="px-4 py-3">
                        <p className="font-semibold text-slate-900">
                          {att.student_name || "Siswa"}
                        </p>
                        <p className="text-[11px] text-slate-500 tabular-nums">
                          {att.nis ? `NIS ${att.nis} · ` : ""}Percobaan #{att.attempt_no}
                        </p>
                      </td>
                      <td className="px-3 py-3">
                        <div className="flex flex-wrap items-center gap-1.5">
                          <span
                            className={`inline-flex rounded-md border px-2 py-0.5 text-[11px] font-bold ${st.cls}`}
                          >
                            {st.label}
                          </span>
                          {att.needs_essay_grading && (
                            <span className="inline-flex rounded-md border border-amber-200 bg-amber-50 px-1.5 py-0.5 text-[10px] font-bold text-amber-900">
                              Perlu Koreksi Esai
                            </span>
                          )}
                        </div>
                      </td>
                      <td className="px-3 py-3 text-right font-semibold text-slate-700 tabular-nums">
                        {att.answered_count} / {questionCount}
                      </td>
                      <td className="px-3 py-3 text-right tabular-nums">
                        {att.status === "in_progress" ? (
                          <span
                            className={`inline-flex items-center gap-1 font-mono text-xs font-bold ${
                              remainingSec <= 60
                                ? "text-rose-700"
                                : remainingSec <= 300
                                  ? "text-amber-700"
                                  : "text-slate-800"
                            }`}
                          >
                            <Clock className="size-3.5" />
                            {formatCountdownHMS(remainingSec)}
                          </span>
                        ) : (
                          <span className="text-[11px] text-slate-500">
                            {att.submitted_at ? formatIndoDateTime(att.submitted_at) : "-"}
                          </span>
                        )}
                      </td>
                      <td className="px-3 py-3 text-right tabular-nums">
                        {att.final_score != null ? (
                          <span className="text-sm font-bold text-slate-900">
                            {att.final_score.toFixed(1)}
                          </span>
                        ) : (
                          <span className="text-slate-400">-</span>
                        )}
                      </td>
                      {canManage && activeTokenSession && (
                        <td className="px-4 py-3 text-right">
                          <button
                            type="button"
                            disabled={rotateTokenMutation.isPending}
                            onClick={() =>
                              rotateTokenMutation.mutate({
                                sessionId: activeTokenSession.id,
                                studentId: att.student_id,
                              })
                            }
                            title="Terbitkan token baru sekali pakai jika perangkat siswa bermasalah — jawaban tersimpan tetap lanjut"
                            className="inline-flex min-h-8 items-center gap-1 rounded-lg border border-[#E7DFD3] bg-white px-2.5 py-1 text-[11px] font-semibold text-slate-700 hover:border-indigo-300 hover:bg-indigo-50 hover:text-indigo-800 disabled:opacity-50"
                          >
                            <RefreshCw className="size-3" />
                            Rotasi Token
                          </button>
                        </td>
                      )}
                    </tr>
                  );
                })
              )}
            </tbody>
          </table>
        </div>
      </div>

      {/* Essay Grading Slide-over Drawer */}
      {essayDrawerOpen && (
        <div
          role="dialog"
          aria-modal="true"
          className="no-print fixed inset-0 z-50 flex justify-end bg-slate-900/45 backdrop-blur-xs"
        >
          <div className="flex h-full w-full max-w-2xl flex-col bg-white shadow-2xl">
            <div className="flex items-center justify-between border-b border-slate-200 px-5 py-4">
              <div>
                <h2 className="text-base font-bold text-slate-900">Antrean Koreksi Esai</h2>
                <p className="text-xs text-slate-500">
                  Nilai akhir siswa otomatis dihitung ulang setelah setiap esai disimpan.
                </p>
              </div>
              <button
                type="button"
                onClick={() => setEssayDrawerOpen(false)}
                className="inline-flex size-9 items-center justify-center rounded-lg text-slate-500 hover:bg-slate-100"
              >
                <X className="size-4" />
              </button>
            </div>

            <div className="flex items-center justify-between border-b border-slate-200 bg-slate-50 px-5 py-2.5">
              <div className="flex items-center gap-2">
                <button
                  type="button"
                  onClick={() => setEssayPendingOnly(true)}
                  className={`rounded-lg px-3 py-1.5 text-xs font-semibold ${
                    essayPendingOnly
                      ? "bg-[#C2410C] text-white"
                      : "bg-white text-slate-600 border border-slate-200"
                  }`}
                >
                  Belum Dinilai
                </button>
                <button
                  type="button"
                  onClick={() => setEssayPendingOnly(false)}
                  className={`rounded-lg px-3 py-1.5 text-xs font-semibold ${
                    !essayPendingOnly
                      ? "bg-[#C2410C] text-white"
                      : "bg-white text-slate-600 border border-slate-200"
                  }`}
                >
                  Semua Esai
                </button>
              </div>
              <span className="text-xs font-semibold text-slate-600 tabular-nums">
                {(essayQueueQuery.data ?? []).length} item
              </span>
            </div>

            <div className="flex-1 space-y-4 overflow-y-auto p-5">
              {essayQueueQuery.isLoading ? (
                <div className="py-12 text-center text-xs text-slate-500">
                  <Loader2 className="mx-auto mb-2 size-5 animate-spin text-[#C2410C]" />
                  Memuat antrean esai...
                </div>
              ) : (essayQueueQuery.data ?? []).length === 0 ? (
                <div className="rounded-2xl border border-dashed border-slate-300 px-5 py-12 text-center">
                  <CheckCircle2 className="mx-auto mb-2 size-7 text-emerald-600" />
                  <p className="text-sm font-bold text-slate-800">
                    {essayPendingOnly
                      ? "Semua jawaban esai sudah dinilai"
                      : "Tidak ada soal esai pada ujian ini"}
                  </p>
                </div>
              ) : (
                (essayQueueQuery.data ?? []).map((item) => {
                  const draft = gradeDrafts[item.answer_id] ?? {
                    points:
                      item.points_awarded != null ? String(item.points_awarded) : "",
                    feedback: item.grader_feedback ?? "",
                  };
                  const rubricObj = parseJsonObjectSafe(item.answer_key_json);
                  const studentText =
                    item.student_answer && "text" in item.student_answer
                      ? item.student_answer.text
                      : "";

                  return (
                    <div
                      key={item.answer_id}
                      className="rounded-2xl border border-[#E7DFD3] bg-white p-4 shadow-xs"
                    >
                      <div className="flex flex-wrap items-center justify-between gap-2">
                        <div>
                          <p className="text-sm font-bold text-slate-900">
                            {item.student_name || "Siswa"}
                          </p>
                          <p className="text-[11px] text-slate-500 tabular-nums">
                            {item.nis ? `NIS ${item.nis} · ` : ""}Maks {item.max_points} poin
                          </p>
                        </div>
                        <span
                          className={`inline-flex rounded-md border px-2 py-0.5 text-[11px] font-bold ${
                            item.is_graded
                              ? "border-emerald-200 bg-emerald-50 text-emerald-800"
                              : "border-amber-200 bg-amber-50 text-amber-900"
                          }`}
                        >
                          {item.is_graded ? `Dinilai (${item.points_awarded} pt)` : "Belum Dinilai"}
                        </span>
                      </div>

                      <div className="mt-3 rounded-xl border border-slate-200 bg-slate-50 p-3 text-xs">
                        <p className="mb-1 text-[10px] font-bold uppercase tracking-wider text-slate-400">
                          Pertanyaan
                        </p>
                        <MathHtml html={item.stem_html} />
                      </div>

                      {rubricObj &&
                        (typeof rubricObj.rubric === "string" ||
                          typeof rubricObj.sample_answer === "string") && (
                          <div className="mt-2 rounded-xl border border-indigo-100 bg-indigo-50/50 p-3 text-xs text-indigo-950">
                            {typeof rubricObj.rubric === "string" && rubricObj.rubric && (
                              <p>
                                <b>Rubrik:</b> {rubricObj.rubric}
                              </p>
                            )}
                            {typeof rubricObj.sample_answer === "string" &&
                              rubricObj.sample_answer && (
                                <p className="mt-1">
                                  <b>Contoh Jawaban:</b> {rubricObj.sample_answer}
                                </p>
                              )}
                          </div>
                        )}

                      <div className="mt-3 rounded-xl border border-[#E7DFD3] bg-white p-3">
                        <p className="mb-1 text-[10px] font-bold uppercase tracking-wider text-slate-400">
                          Jawaban Siswa
                        </p>
                        {studentText.trim() ? (
                          <p className="whitespace-pre-wrap text-sm leading-relaxed text-slate-900">
                            {studentText}
                          </p>
                        ) : (
                          <p className="text-xs italic text-slate-400">
                            Siswa tidak mengisi jawaban.
                          </p>
                        )}
                      </div>

                      <div className="mt-3 grid grid-cols-1 gap-2.5 sm:grid-cols-12">
                        <div className="sm:col-span-4">
                          <label className="mb-1 block text-[11px] font-semibold text-slate-700">
                            Skor (0 – {item.max_points})
                          </label>
                          <input
                            type="number"
                            min={0}
                            max={item.max_points}
                            step="0.5"
                            value={draft.points}
                            onChange={(e) =>
                              setGradeDrafts((prev) => ({
                                ...prev,
                                [item.answer_id]: { ...draft, points: e.target.value },
                              }))
                            }
                            className="min-h-10 w-full rounded-xl border border-slate-300 px-3 text-sm font-bold tabular-nums"
                          />
                        </div>
                        <div className="sm:col-span-8">
                          <label className="mb-1 block text-[11px] font-semibold text-slate-700">
                            Catatan Umpan Balik (Opsional)
                          </label>
                          <input
                            type="text"
                            value={draft.feedback}
                            onChange={(e) =>
                              setGradeDrafts((prev) => ({
                                ...prev,
                                [item.answer_id]: { ...draft, feedback: e.target.value },
                              }))
                            }
                            placeholder="Contoh: Langkah sudah tepat, perhatikan satuan."
                            className="min-h-10 w-full rounded-xl border border-slate-300 px-3 text-xs"
                          />
                        </div>
                      </div>

                      <div className="mt-3 flex justify-end">
                        <button
                          type="button"
                          disabled={gradeEssayMutation.isPending}
                          onClick={() => {
                            const val = Number(draft.points);
                            if (
                              draft.points.trim() === "" ||
                              !Number.isFinite(val) ||
                              val < 0 ||
                              val > item.max_points
                            ) {
                              showToast(
                                `Masukkan skor antara 0 dan ${item.max_points}.`,
                                "warning",
                              );
                              return;
                            }
                            gradeEssayMutation.mutate({
                              item,
                              points: val,
                              feedback: draft.feedback.trim(),
                            });
                          }}
                          className="inline-flex min-h-9 items-center gap-1.5 rounded-xl bg-[#C2410C] px-4 py-1.5 text-xs font-semibold text-white hover:bg-[#9A3412] disabled:opacity-55"
                        >
                          {gradeEssayMutation.isPending && (
                            <Loader2 className="size-3.5 animate-spin" />
                          )}
                          Simpan Nilai Esai
                        </button>
                      </div>
                    </div>
                  );
                })
              )}
            </div>
          </div>
        </div>
      )}

      {/* One-Time Printable A4 CBT Token Cards Modal */}
      {printableCards && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-4 backdrop-blur-xs print:static print:block print:bg-white print:p-0"
          role="dialog"
          aria-modal="true"
        >
          <div className="flex max-h-[92vh] w-full max-w-4xl flex-col overflow-hidden rounded-2xl border border-[#E7DFD3] bg-white shadow-2xl print:max-h-none print:max-w-none print:rounded-none print:border-0 print:shadow-none">
            <div className="no-print flex flex-wrap items-center justify-between gap-3 border-b border-slate-200 px-5 py-4">
              <div>
                <h3 className="text-base font-bold text-slate-900">
                  Kartu Token Ujian CBT — {printableCards.title}
                </h3>
                <p className="text-xs text-slate-500 tabular-nums">
                  {printableCards.cards.length} kartu sekali pakai diterbitkan
                </p>
              </div>
              <div className="flex flex-wrap items-center gap-2">
                <button
                  type="button"
                  onClick={() => window.print()}
                  className="inline-flex min-h-9 items-center gap-1.5 rounded-lg bg-[#C2410C] px-3.5 py-1.5 text-xs font-semibold text-white hover:bg-[#9A3412]"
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

            <div className="no-print flex items-center gap-2 border-b border-amber-200 bg-amber-50 px-5 py-3 text-xs font-semibold text-amber-950">
              <AlertTriangle className="size-4 shrink-0 text-amber-700" />
              <span>
                Kode token ujian hanya tampil satu kali dan bersifat sekali pakai (terkunci ke ujian
                ini). Cetak atau salin sebelum menutup jendela ini.
              </span>
            </div>

            <div className="flex-1 overflow-y-auto p-5 print:overflow-visible print:p-0">
              <div className="mb-3 hidden border-b border-slate-300 pb-2 print:block">
                <p className="text-sm font-bold text-slate-900">
                  Aksara Kelas — Kartu Token Ujian CBT · {printableCards.title}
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
                        <p className="text-[10px] font-bold uppercase tracking-wider text-indigo-800">
                          Aksara Kelas · Kartu Ujian CBT (Sekali Pakai)
                        </p>
                        <p className="mt-1 truncate text-sm font-bold text-slate-900">
                          {card.student_name}
                        </p>
                        <p className="text-[11px] text-slate-600 tabular-nums">
                          {card.nis ? `NIS ${card.nis}` : "Peserta Ujian"}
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
                    <div className="mt-3 rounded-lg border-2 border-slate-900 bg-slate-50 px-3 py-2 text-center font-mono text-lg font-bold tracking-[0.16em] text-slate-900">
                      {card.token_plain}
                    </div>
                    <div className="mt-2.5 flex items-center justify-between gap-2 text-[10px] text-slate-600">
                      <span className="truncate">Masuk di: /join</span>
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
