"use client";

import { useMemo, useState } from "react";
import Link from "next/link";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  Activity,
  ArrowDown,
  ArrowUp,
  Check,
  Clock,
  FileCheck2,
  KeyRound,
  Layers,
  ListChecks,
  Loader2,
  Lock,
  Pencil,
  Play,
  Plus,
  Search,
  Trash2,
  X,
} from "lucide-react";
import { api } from "@/lib/api/client";
import {
  formatIndoDateTime,
  fromLocalDateTimeInputValue,
  getApiErrorMessage,
  getApiErrorStatus,
  toLocalDateTimeInputValue,
} from "@/lib/lms-helpers";
import type { ListResponse } from "@/types/api";
import {
  CBT_CATEGORY_LABELS,
  CBT_DIFFICULTY_LABELS,
  CBT_QUESTION_TYPE_LABELS,
  CBT_SHOW_RESULT_LABELS,
  type CBTAssessmentCategory,
  type CBTExam,
  type CBTExamStatus,
  type CBTQuestion,
  type CBTShowResultMode,
  type StudentCBTExamMetaDTO,
  type TeacherCBTExamDetailData,
} from "@/types/cbt";
import { MathHtml } from "@/components/cbt/math-html";
import { useToast } from "@/components/ui/toast-provider";

type ExamFormState = {
  title: string;
  instructions_html: string;
  assessment_category: CBTAssessmentCategory;
  duration_minutes: string;
  opens_at: string;
  closes_at: string;
  grace_seconds: string;
  max_attempts: string;
  shuffle_questions: boolean;
  shuffle_options: boolean;
  require_session_token: boolean;
  show_result_mode: CBTShowResultMode;
  show_correct_answers: boolean;
};

type SelectedBankItem = {
  question_id: string;
  points: string;
  question?: CBTQuestion;
};

function makeDefaultExamForm(): ExamFormState {
  const now = new Date();
  const closes = new Date(now.getTime() + 7 * 24 * 60 * 60 * 1000);
  return {
    title: "",
    instructions_html: "",
    assessment_category: "formatif",
    duration_minutes: "60",
    opens_at: toLocalDateTimeInputValue(now.toISOString()),
    closes_at: toLocalDateTimeInputValue(closes.toISOString()),
    grace_seconds: "15",
    max_attempts: "1",
    shuffle_questions: true,
    shuffle_options: true,
    require_session_token: false,
    show_result_mode: "after_close",
    show_correct_answers: false,
  };
}

function examToForm(exam: CBTExam): ExamFormState {
  return {
    title: exam.title,
    instructions_html: exam.instructions_html ?? "",
    assessment_category: exam.assessment_category,
    duration_minutes: String(exam.duration_minutes),
    opens_at: toLocalDateTimeInputValue(exam.opens_at),
    closes_at: toLocalDateTimeInputValue(exam.closes_at),
    grace_seconds: String(exam.grace_seconds),
    max_attempts: String(exam.max_attempts),
    shuffle_questions: exam.shuffle_questions,
    shuffle_options: exam.shuffle_options,
    require_session_token: exam.require_session_token,
    show_result_mode: exam.show_result_mode,
    show_correct_answers: exam.show_correct_answers,
  };
}

function statusPill(status: CBTExamStatus) {
  switch (status) {
    case "published":
      return {
        label: "Terpublikasi",
        cls: "border-emerald-200 bg-emerald-50 text-emerald-800",
      };
    case "closed":
      return {
        label: "Ditutup",
        cls: "border-rose-200 bg-rose-50 text-rose-800",
      };
    default:
      return {
        label: "Draf",
        cls: "border-slate-200 bg-slate-100 text-slate-700",
      };
  }
}

export function ClassroomCbtTab({
  taId,
  subjectId,
  canManage,
  isStaffRead,
  isSiswa,
  schoolId,
  isSuperAdmin,
}: {
  taId: string;
  subjectId: string;
  canManage: boolean;
  isStaffRead: boolean;
  isSiswa: boolean;
  schoolId?: string | null;
  isSuperAdmin: boolean;
}) {
  const queryClient = useQueryClient();
  const { showToast } = useToast();

  const [examModalOpen, setExamModalOpen] = useState(false);
  const [editingExam, setEditingExam] = useState<CBTExam | null>(null);
  const [examForm, setExamForm] = useState<ExamFormState>(() => makeDefaultExamForm());

  // Question picker modal state
  const [pickerExam, setPickerExam] = useState<CBTExam | null>(null);
  const [selectedItems, setSelectedItems] = useState<SelectedBankItem[]>([]);
  const [pickerSearch, setPickerSearch] = useState("");
  const [pickerFilterSubjectOnly, setPickerFilterSubjectOnly] = useState(true);

  const examsQuery = useQuery({
    queryKey: ["cbt-classroom-exams", taId],
    queryFn: async () =>
      (
        await api.get<{
          data: Array<CBTExam | StudentCBTExamMetaDTO>;
          server_now?: string;
        }>(`/cbt/classrooms/${encodeURIComponent(taId)}/exams`)
      ).data,
  });

  const bankQuery = useQuery({
    queryKey: [
      "cbt-picker-bank",
      schoolId ?? "",
      pickerFilterSubjectOnly ? subjectId : "",
      pickerSearch.trim(),
    ],
    enabled: Boolean(pickerExam) && canManage,
    queryFn: async () => {
      const qs = new URLSearchParams({ offset: "0", limit: "200" });
      if (isSuperAdmin && schoolId) qs.set("school_id", schoolId);
      if (pickerFilterSubjectOnly && subjectId) qs.set("subject_id", subjectId);
      if (pickerSearch.trim()) qs.set("q", pickerSearch.trim());
      return (await api.get<ListResponse<CBTQuestion>>(`/cbt/questions?${qs.toString()}`)).data
        .data;
    },
  });

  const examDetailQuery = useQuery({
    queryKey: ["cbt-exam-detail-picker", pickerExam?.id ?? ""],
    enabled: Boolean(pickerExam?.id) && canManage,
    queryFn: async () => {
      const res = await api.get<{ data: TeacherCBTExamDetailData }>(
        `/cbt/exams/${encodeURIComponent(pickerExam!.id)}`,
      );
      return res.data.data;
    },
  });

  const openQuestionPicker = async (exam: CBTExam) => {
    setPickerExam(exam);
    setPickerSearch("");
    setSelectedItems([]);
    try {
      const res = await api.get<{ data: TeacherCBTExamDetailData }>(
        `/cbt/exams/${encodeURIComponent(exam.id)}`,
      );
      const attached = res.data.data.questions ?? [];
      setSelectedItems(
        attached.map((eq) => ({
          question_id: eq.question_id,
          points: String(eq.points),
          question: eq.question,
        })),
      );
    } catch (err) {
      showToast(getApiErrorMessage(err, "Gagal memuat soal ujian."), "error");
    }
  };

  const saveExamMutation = useMutation({
    mutationFn: async () => {
      if (!examForm.title.trim()) throw new Error("Judul ujian wajib diisi.");
      const opensIso = fromLocalDateTimeInputValue(examForm.opens_at);
      const closesIso = fromLocalDateTimeInputValue(examForm.closes_at);
      if (!opensIso || !closesIso) throw new Error("Jadwal buka & tutup ujian wajib diisi.");
      if (new Date(closesIso).getTime() <= new Date(opensIso).getTime()) {
        throw new Error("Waktu tutup harus setelah waktu buka.");
      }

      const payload = {
        title: examForm.title.trim(),
        instructions_html: examForm.instructions_html.trim(),
        assessment_category: examForm.assessment_category,
        duration_minutes: Math.max(1, Math.min(360, Number(examForm.duration_minutes) || 60)),
        opens_at: opensIso,
        closes_at: closesIso,
        grace_seconds: Math.max(0, Math.min(120, Number(examForm.grace_seconds) || 15)),
        max_attempts: Math.max(1, Math.min(5, Number(examForm.max_attempts) || 1)),
        shuffle_questions: examForm.shuffle_questions,
        shuffle_options: examForm.shuffle_options,
        require_session_token: examForm.require_session_token,
        show_result_mode: examForm.show_result_mode,
        show_correct_answers: examForm.show_correct_answers,
      };

      if (editingExam) {
        return (
          await api.put<{ data: CBTExam }>(
            `/cbt/exams/${encodeURIComponent(editingExam.id)}`,
            payload,
          )
        ).data.data;
      }
      return (
        await api.post<{ data: CBTExam }>(
          `/cbt/classrooms/${encodeURIComponent(taId)}/exams`,
          payload,
        )
      ).data.data;
    },
    onSuccess: (saved) => {
      showToast(
        editingExam
          ? "Konfigurasi ujian berhasil diperbarui."
          : "Ujian baru dibuat (Draf). Tambahkan soal lalu publikasikan.",
        "success",
      );
      setExamModalOpen(false);
      setEditingExam(null);
      void queryClient.invalidateQueries({ queryKey: ["cbt-classroom-exams", taId] });
      if (!editingExam) {
        void openQuestionPicker(saved);
      }
    },
    onError: (err) => {
      showToast(getApiErrorMessage(err, "Gagal menyimpan ujian."), "error");
    },
  });

  const statusMutation = useMutation({
    mutationFn: async ({ examId, status }: { examId: string; status: CBTExamStatus }) =>
      (
        await api.put<{ data: CBTExam }>(`/cbt/exams/${encodeURIComponent(examId)}`, {
          status,
        })
      ).data.data,
    onSuccess: (updated) => {
      const label =
        updated.status === "published"
          ? "Ujian berhasil dipublikasikan."
          : updated.status === "closed"
            ? "Ujian berhasil ditutup."
            : "Ujian dikembalikan ke draf.";
      showToast(label, "success");
      void queryClient.invalidateQueries({ queryKey: ["cbt-classroom-exams", taId] });
    },
    onError: (err) => {
      const status = getApiErrorStatus(err);
      if (status === 422) {
        showToast("Tambahkan minimal 1 soal sebelum mempublikasikan ujian.", "warning");
        return;
      }
      showToast(getApiErrorMessage(err, "Gagal mengubah status ujian."), "error");
    },
  });

  const saveQuestionsMutation = useMutation({
    mutationFn: async () => {
      if (!pickerExam) throw new Error("Ujian tidak ditemukan.");
      if (selectedItems.length === 0) {
        throw new Error("Pilih minimal 1 soal dari Bank Soal.");
      }
      const items = selectedItems.map((it, idx) => ({
        question_id: it.question_id,
        sort_order: idx + 1,
        points: Math.max(0.5, Number(it.points) || 1),
      }));
      return (
        await api.put(`/cbt/exams/${encodeURIComponent(pickerExam.id)}/questions`, { items })
      ).data;
    },
    onSuccess: () => {
      showToast(`Daftar soal (${selectedItems.length} butir) berhasil disimpan.`, "success");
      setPickerExam(null);
      void queryClient.invalidateQueries({ queryKey: ["cbt-classroom-exams", taId] });
      void queryClient.invalidateQueries({ queryKey: ["cbt-exam-detail-picker"] });
    },
    onError: (err) => {
      const status = getApiErrorStatus(err);
      if (status === 409) {
        showToast(
          "Daftar soal terkunci (409): sudah ada percobaan siswa pada ujian ini.",
          "error",
        );
        return;
      }
      showToast(getApiErrorMessage(err, "Gagal menyimpan daftar soal ujian."), "error");
    },
  });

  const selectedIdSet = useMemo(
    () => new Set(selectedItems.map((it) => it.question_id)),
    [selectedItems],
  );

  const totalPickerPoints = useMemo(
    () =>
      selectedItems.reduce((sum, it) => {
        const n = Number(it.points);
        return sum + (Number.isFinite(n) && n > 0 ? n : 0);
      }, 0),
    [selectedItems],
  );

  const exams = examsQuery.data?.data ?? [];
  const serverNowMs = examsQuery.data?.server_now
    ? Date.parse(examsQuery.data.server_now)
    : Date.now();

  const toggleBankQuestion = (q: CBTQuestion) => {
    setSelectedItems((prev) => {
      if (prev.some((it) => it.question_id === q.id)) {
        return prev.filter((it) => it.question_id !== q.id);
      }
      return [
        ...prev,
        {
          question_id: q.id,
          points: String(q.default_points || 1),
          question: q,
        },
      ];
    });
  };

  const moveSelected = (index: number, delta: -1 | 1) => {
    setSelectedItems((prev) => {
      const target = index + delta;
      if (target < 0 || target >= prev.length) return prev;
      const copy = [...prev];
      const [moved] = copy.splice(index, 1);
      copy.splice(target, 0, moved);
      return copy;
    });
  };

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="text-base font-bold text-slate-900">Kuis &amp; Ujian CBT</h2>
          <p className="text-xs text-slate-600">
            {isStaffRead
              ? "Kelola kuis formatif, sumatif, hingga SAS/SAT terintegrasi Bank Soal & proktor langsung."
              : "Daftar kuis dan ujian CBT yang tersedia untuk kelas ini."}
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          {isStaffRead && (
            <Link
              href="/cbt/bank"
              className="inline-flex min-h-10 items-center gap-1.5 rounded-xl border border-[#E7DFD3] bg-white px-3.5 py-2 text-xs font-semibold text-slate-700 hover:bg-slate-50"
            >
              <Layers className="size-4 text-emerald-700" />
              Buka Bank Soal
            </Link>
          )}
          {canManage && (
            <button
              type="button"
              onClick={() => {
                setEditingExam(null);
                setExamForm(makeDefaultExamForm());
                setExamModalOpen(true);
              }}
              className="inline-flex min-h-10 items-center gap-1.5 rounded-xl bg-[#C2410C] px-4 py-2 text-xs font-semibold text-white hover:bg-[#9A3412]"
            >
              <Plus className="size-4" />
              Buat Ujian / Kuis
            </button>
          )}
        </div>
      </div>

      {examsQuery.isLoading ? (
        <div className="space-y-3">
          {[1, 2].map((n) => (
            <div key={n} className="h-28 animate-pulse rounded-2xl border border-[#E7DFD3] bg-white" />
          ))}
        </div>
      ) : examsQuery.isError ? (
        <div className="rounded-2xl border border-rose-200 bg-rose-50 px-5 py-8 text-center text-xs font-semibold text-rose-800">
          Gagal memuat daftar ujian CBT.{" "}
          <button
            type="button"
            onClick={() => void examsQuery.refetch()}
            className="underline hover:text-rose-950"
          >
            Coba lagi
          </button>
        </div>
      ) : exams.length === 0 ? (
        <div className="rounded-2xl border border-dashed border-slate-300 bg-white px-6 py-12 text-center">
          <FileCheck2 className="mx-auto mb-2.5 size-7 text-slate-400" />
          <p className="text-sm font-bold text-slate-800">Belum ada kuis atau ujian CBT</p>
          <p className="mt-1 text-xs text-slate-500">
            {canManage
              ? "Buat ujian baru, pilih soal dari Bank Soal, lalu publikasikan ke siswa."
              : "Ujian yang dipublikasikan guru akan tampil di sini."}
          </p>
        </div>
      ) : (
        <div className="grid grid-cols-1 gap-3.5 md:grid-cols-2">
          {exams.map((exam) => {
            const pill = statusPill(exam.status);
            const opensMs = Date.parse(exam.opens_at);
            const closesMs = Date.parse(exam.closes_at);
            const isOpenWindow =
              exam.status === "published" &&
              (!Number.isNaN(opensMs) ? serverNowMs >= opensMs : true) &&
              (!Number.isNaN(closesMs) ? serverNowMs <= closesMs : true);
            const isUpcoming =
              exam.status === "published" && !Number.isNaN(opensMs) && serverNowMs < opensMs;
            const learnerMeta = "question_count" in exam ? exam : null;

            return (
              <article
                key={exam.id}
                className="flex flex-col justify-between rounded-2xl border border-[#E7DFD3] bg-white p-4 transition hover:border-slate-300 sm:p-5"
              >
                <div>
                  <div className="flex flex-wrap items-center gap-1.5">
                    <span
                      className={`inline-flex rounded-md border px-2 py-0.5 text-[11px] font-bold ${pill.cls}`}
                    >
                      {pill.label}
                    </span>
                    <span className="inline-flex rounded-md border border-indigo-200 bg-indigo-50 px-2 py-0.5 text-[11px] font-bold text-indigo-800">
                      {CBT_CATEGORY_LABELS[exam.assessment_category] ?? exam.assessment_category}
                    </span>
                    {exam.require_session_token && (
                      <span className="inline-flex items-center gap-1 rounded-md border border-amber-200 bg-amber-50 px-2 py-0.5 text-[11px] font-bold text-amber-900">
                        <KeyRound className="size-3" />
                        Wajib Token CBT
                      </span>
                    )}
                  </div>

                  <h3 className="mt-2.5 text-base font-bold leading-snug text-slate-900">
                    {exam.title}
                  </h3>

                  <div className="mt-2.5 flex flex-wrap gap-x-4 gap-y-1 text-xs text-slate-600 tabular-nums">
                    <span className="inline-flex items-center gap-1 font-semibold text-slate-800">
                      <Clock className="size-3.5 text-emerald-700" />
                      {exam.duration_minutes} menit
                    </span>
                    {learnerMeta && (
                      <span className="font-semibold text-slate-700">
                        {learnerMeta.question_count} soal · {learnerMeta.total_points} poin
                      </span>
                    )}
                    <span>Maks {exam.max_attempts}x percobaan</span>
                  </div>

                  <p className="mt-2 text-[11px] text-slate-500 tabular-nums">
                    Jadwal: {formatIndoDateTime(exam.opens_at)} —{" "}
                    {formatIndoDateTime(exam.closes_at)}
                  </p>
                </div>

                {/* Action Footer */}
                <div className="mt-4 flex flex-wrap items-center gap-2 border-t border-slate-100 pt-3.5">
                  {isStaffRead ? (
                    <>
                      <Link
                        href={`/cbt/exams/${encodeURIComponent(exam.id)}/monitor`}
                        className="inline-flex min-h-9 items-center gap-1.5 rounded-lg bg-indigo-700 px-3 py-1.5 text-xs font-semibold text-white hover:bg-indigo-800"
                      >
                        <Activity className="size-3.5" />
                        Monitor &amp; Proktor
                      </Link>
                      {canManage && (
                        <>
                          <button
                            type="button"
                            onClick={() => void openQuestionPicker(exam as CBTExam)}
                            className="inline-flex min-h-9 items-center gap-1.5 rounded-lg border border-[#E7DFD3] bg-white px-3 py-1.5 text-xs font-semibold text-slate-700 hover:bg-slate-50"
                          >
                            <ListChecks className="size-3.5 text-emerald-700" />
                            Kelola Soal
                          </button>
                          <button
                            type="button"
                            onClick={() => {
                              setEditingExam(exam as CBTExam);
                              setExamForm(examToForm(exam as CBTExam));
                              setExamModalOpen(true);
                            }}
                            className="inline-flex min-h-9 items-center gap-1 rounded-lg border border-[#E7DFD3] bg-white px-2.5 py-1.5 text-xs font-semibold text-slate-700 hover:bg-slate-50"
                          >
                            <Pencil className="size-3.5" />
                            Ubah
                          </button>
                          {exam.status === "draft" && (
                            <button
                              type="button"
                              disabled={statusMutation.isPending}
                              onClick={() =>
                                statusMutation.mutate({ examId: exam.id, status: "published" })
                              }
                              className="inline-flex min-h-9 items-center gap-1 rounded-lg border border-emerald-300 bg-emerald-50 px-3 py-1.5 text-xs font-bold text-emerald-800 hover:bg-[#FFEDD5] disabled:opacity-50"
                            >
                              Publikasikan
                            </button>
                          )}
                          {exam.status === "published" && (
                            <button
                              type="button"
                              disabled={statusMutation.isPending}
                              onClick={() => {
                                if (
                                  window.confirm(
                                    "Tutup ujian ini? Siswa tidak dapat memulai percobaan baru.",
                                  )
                                ) {
                                  statusMutation.mutate({ examId: exam.id, status: "closed" });
                                }
                              }}
                              className="inline-flex min-h-9 items-center gap-1 rounded-lg border border-rose-200 bg-white px-3 py-1.5 text-xs font-semibold text-rose-700 hover:bg-rose-50 disabled:opacity-50"
                            >
                              <Lock className="size-3.5" />
                              Tutup
                            </button>
                          )}
                        </>
                      )}
                    </>
                  ) : isSiswa ? (
                    <Link
                      href={`/cbt/${encodeURIComponent(exam.id)}`}
                      className={`inline-flex min-h-10 w-full items-center justify-center gap-2 rounded-xl px-4 py-2 text-xs font-bold transition ${
                        isOpenWindow
                          ? "bg-[#C2410C] text-white hover:bg-[#9A3412]"
                          : "border border-slate-200 bg-slate-50 text-slate-700 hover:bg-slate-100"
                      }`}
                    >
                      <Play className="size-3.5" />
                      {isOpenWindow
                        ? "Mulai / Lanjutkan Ujian"
                        : isUpcoming
                          ? "Lihat Info Ujian (Belum Dibuka)"
                          : "Lihat Status & Hasil Ujian"}
                    </Link>
                  ) : (
                    <span className="text-xs font-medium text-slate-500">
                      {isOpenWindow
                        ? "Sedang berlangsung"
                        : isUpcoming
                          ? "Terjadwal"
                          : "Selesai / Ditutup"}
                    </span>
                  )}
                </div>
              </article>
            );
          })}
        </div>
      )}

      {/* Create / Edit Exam Modal */}
      {examModalOpen && (
        <div
          role="dialog"
          aria-modal="true"
          className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-3 backdrop-blur-xs sm:p-4"
        >
          <div className="flex max-h-[92vh] w-full max-w-2xl flex-col overflow-hidden rounded-2xl border border-[#E7DFD3] bg-white shadow-2xl">
            <div className="flex items-center justify-between border-b border-slate-200 px-5 py-4">
              <h3 className="text-base font-bold text-slate-900">
                {editingExam ? "Ubah Konfigurasi Ujian CBT" : "Buat Ujian / Kuis CBT Baru"}
              </h3>
              <button
                type="button"
                onClick={() => setExamModalOpen(false)}
                className="inline-flex size-8 items-center justify-center rounded-lg text-slate-500 hover:bg-slate-100"
              >
                <X className="size-4" />
              </button>
            </div>
            <form
              onSubmit={(e) => {
                e.preventDefault();
                saveExamMutation.mutate();
              }}
              className="flex-1 space-y-4 overflow-y-auto p-5"
            >
              <div>
                <label className="mb-1.5 block text-xs font-semibold text-slate-700">
                  Judul Ujian / Kuis *
                </label>
                <input
                  type="text"
                  required
                  maxLength={255}
                  value={examForm.title}
                  onChange={(e) => setExamForm((p) => ({ ...p, title: e.target.value }))}
                  placeholder="Contoh: Penilaian Sumatif Bab 3 — Teorema Pythagoras"
                  className="min-h-10 w-full rounded-xl border border-slate-300 px-3.5 text-sm"
                />
              </div>

              <div>
                <label className="mb-1.5 block text-xs font-semibold text-slate-700">
                  Petunjuk Pengerjaan (Opsional)
                </label>
                <textarea
                  rows={3}
                  value={examForm.instructions_html}
                  onChange={(e) =>
                    setExamForm((p) => ({ ...p, instructions_html: e.target.value }))
                  }
                  placeholder="Bacalah setiap soal dengan cermat. Jawaban tersimpan otomatis..."
                  className="w-full rounded-xl border border-slate-300 p-3 text-xs"
                />
              </div>

              <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
                <div>
                  <label className="mb-1.5 block text-xs font-semibold text-slate-700">
                    Kategori Penilaian
                  </label>
                  <select
                    value={examForm.assessment_category}
                    onChange={(e) =>
                      setExamForm((p) => ({
                        ...p,
                        assessment_category: e.target.value as CBTAssessmentCategory,
                      }))
                    }
                    className="min-h-10 w-full rounded-xl border border-slate-300 bg-white px-3 text-xs font-semibold"
                  >
                    <option value="formatif">Formatif</option>
                    <option value="sumatif">Sumatif</option>
                    <option value="sas_sat">SAS / SAT</option>
                  </select>
                </div>
                <div>
                  <label className="mb-1.5 block text-xs font-semibold text-slate-700">
                    Durasi (Menit) *
                  </label>
                  <input
                    type="number"
                    min={1}
                    max={360}
                    value={examForm.duration_minutes}
                    onChange={(e) =>
                      setExamForm((p) => ({ ...p, duration_minutes: e.target.value }))
                    }
                    className="min-h-10 w-full rounded-xl border border-slate-300 px-3 text-xs font-semibold tabular-nums"
                  />
                </div>
                <div>
                  <label className="mb-1.5 block text-xs font-semibold text-slate-700">
                    Maks. Percobaan
                  </label>
                  <input
                    type="number"
                    min={1}
                    max={5}
                    value={examForm.max_attempts}
                    onChange={(e) => setExamForm((p) => ({ ...p, max_attempts: e.target.value }))}
                    className="min-h-10 w-full rounded-xl border border-slate-300 px-3 text-xs font-semibold tabular-nums"
                  />
                </div>
              </div>

              <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                <div>
                  <label className="mb-1.5 block text-xs font-semibold text-slate-700">
                    Mulai Dibuka *
                  </label>
                  <input
                    type="datetime-local"
                    required
                    value={examForm.opens_at}
                    onChange={(e) => setExamForm((p) => ({ ...p, opens_at: e.target.value }))}
                    className="min-h-10 w-full rounded-xl border border-slate-300 px-3 text-xs tabular-nums"
                  />
                </div>
                <div>
                  <label className="mb-1.5 block text-xs font-semibold text-slate-700">
                    Ditutup Pada *
                  </label>
                  <input
                    type="datetime-local"
                    required
                    value={examForm.closes_at}
                    onChange={(e) => setExamForm((p) => ({ ...p, closes_at: e.target.value }))}
                    className="min-h-10 w-full rounded-xl border border-slate-300 px-3 text-xs tabular-nums"
                  />
                </div>
              </div>

              <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                <div>
                  <label className="mb-1.5 block text-xs font-semibold text-slate-700">
                    Mode Tampil Hasil Siswa
                  </label>
                  <select
                    value={examForm.show_result_mode}
                    onChange={(e) =>
                      setExamForm((p) => ({
                        ...p,
                        show_result_mode: e.target.value as CBTShowResultMode,
                      }))
                    }
                    className="min-h-10 w-full rounded-xl border border-slate-300 bg-white px-3 text-xs font-semibold"
                  >
                    {(Object.keys(CBT_SHOW_RESULT_LABELS) as CBTShowResultMode[]).map((m) => (
                      <option key={m} value={m}>
                        {CBT_SHOW_RESULT_LABELS[m]}
                      </option>
                    ))}
                  </select>
                </div>
                <div>
                  <label className="mb-1.5 block text-xs font-semibold text-slate-700">
                    Tenggang Jaringan (Detik)
                  </label>
                  <input
                    type="number"
                    min={0}
                    max={120}
                    value={examForm.grace_seconds}
                    onChange={(e) => setExamForm((p) => ({ ...p, grace_seconds: e.target.value }))}
                    className="min-h-10 w-full rounded-xl border border-slate-300 px-3 text-xs font-semibold tabular-nums"
                  />
                </div>
              </div>

              <div className="grid grid-cols-1 gap-2 rounded-xl border border-slate-200 bg-slate-50/70 p-3.5 sm:grid-cols-2">
                <label className="flex cursor-pointer items-center gap-2 text-xs font-semibold text-slate-700">
                  <input
                    type="checkbox"
                    checked={examForm.shuffle_questions}
                    onChange={(e) =>
                      setExamForm((p) => ({ ...p, shuffle_questions: e.target.checked }))
                    }
                    className="size-4 accent-[#C2410C]"
                  />
                  Acak urutan soal per siswa
                </label>
                <label className="flex cursor-pointer items-center gap-2 text-xs font-semibold text-slate-700">
                  <input
                    type="checkbox"
                    checked={examForm.shuffle_options}
                    onChange={(e) =>
                      setExamForm((p) => ({ ...p, shuffle_options: e.target.checked }))
                    }
                    className="size-4 accent-[#C2410C]"
                  />
                  Acak urutan opsi PG
                </label>
                <label className="flex cursor-pointer items-center gap-2 text-xs font-semibold text-slate-700">
                  <input
                    type="checkbox"
                    checked={examForm.require_session_token}
                    onChange={(e) =>
                      setExamForm((p) => ({ ...p, require_session_token: e.target.checked }))
                    }
                    className="size-4 accent-[#C2410C]"
                  />
                  Wajibkan Token Sesi CBT khusus
                </label>
                <label className="flex cursor-pointer items-center gap-2 text-xs font-semibold text-slate-700">
                  <input
                    type="checkbox"
                    checked={examForm.show_correct_answers}
                    onChange={(e) =>
                      setExamForm((p) => ({ ...p, show_correct_answers: e.target.checked }))
                    }
                    className="size-4 accent-[#C2410C]"
                  />
                  Tampilkan kunci &amp; pembahasan di hasil
                </label>
              </div>

              <div className="flex justify-end gap-2 border-t border-slate-200 pt-4">
                <button
                  type="button"
                  onClick={() => setExamModalOpen(false)}
                  className="min-h-10 rounded-xl border border-slate-200 px-4 py-2 text-xs font-semibold text-slate-700"
                >
                  Batal
                </button>
                <button
                  type="submit"
                  disabled={saveExamMutation.isPending}
                  className="inline-flex min-h-10 items-center gap-2 rounded-xl bg-[#C2410C] px-5 py-2 text-xs font-semibold text-white hover:bg-[#9A3412] disabled:opacity-55"
                >
                  {saveExamMutation.isPending && <Loader2 className="size-3.5 animate-spin" />}
                  {editingExam ? "Simpan Perubahan" : "Buat & Pilih Soal"}
                </button>
              </div>
            </form>
          </div>
        </div>
      )}

      {/* Question Picker & Ordering Modal */}
      {pickerExam && (
        <div
          role="dialog"
          aria-modal="true"
          className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-3 backdrop-blur-xs sm:p-4"
        >
          <div className="flex max-h-[92vh] w-full max-w-5xl flex-col overflow-hidden rounded-2xl border border-[#E7DFD3] bg-white shadow-2xl">
            <div className="flex flex-wrap items-center justify-between gap-3 border-b border-slate-200 px-5 py-4">
              <div className="min-w-0">
                <h3 className="truncate text-base font-bold text-slate-900">
                  Kelola Soal — {pickerExam.title}
                </h3>
                <p className="text-xs text-slate-500 tabular-nums">
                  Terpilih {selectedItems.length} soal · Total Bobot {totalPickerPoints.toFixed(1)}{" "}
                  poin
                  {examDetailQuery.data?.stats.total_attempts ? (
                    <span className="ml-2 font-bold text-rose-700">
                      (Sudah ada {examDetailQuery.data.stats.total_attempts} percobaan — daftar soal
                      terkunci)
                    </span>
                  ) : null}
                </p>
              </div>
              <button
                type="button"
                onClick={() => setPickerExam(null)}
                className="inline-flex size-9 items-center justify-center rounded-lg text-slate-500 hover:bg-slate-100"
              >
                <X className="size-4" />
              </button>
            </div>

            <div className="grid min-h-0 flex-1 grid-cols-1 divide-y divide-slate-200 lg:grid-cols-12 lg:divide-x lg:divide-y-0">
              {/* Left: Bank Soal Browser */}
              <div className="flex min-h-0 flex-col lg:col-span-7">
                <div className="space-y-2 border-b border-slate-200 bg-slate-50/70 p-3.5">
                  <div className="relative">
                    <Search className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-slate-400" />
                    <input
                      type="search"
                      value={pickerSearch}
                      onChange={(e) => setPickerSearch(e.target.value)}
                      placeholder="Cari soal di Bank Soal..."
                      className="min-h-9 w-full rounded-xl border border-slate-300 bg-white py-1.5 pr-3 pl-9 text-xs"
                    />
                  </div>
                  <label className="flex cursor-pointer items-center gap-2 text-xs font-semibold text-slate-700">
                    <input
                      type="checkbox"
                      checked={pickerFilterSubjectOnly}
                      onChange={(e) => setPickerFilterSubjectOnly(e.target.checked)}
                      className="size-3.5 accent-[#C2410C]"
                    />
                    Hanya tampilkan soal mata pelajaran kelas ini
                  </label>
                </div>

                <div className="flex-1 space-y-2 overflow-y-auto p-3.5">
                  {bankQuery.isLoading ? (
                    <div className="py-10 text-center text-xs text-slate-500">
                      <Loader2 className="mx-auto mb-2 size-5 animate-spin text-[#C2410C]" />
                      Memuat Bank Soal...
                    </div>
                  ) : (bankQuery.data ?? []).length === 0 ? (
                    <div className="rounded-xl border border-dashed border-slate-300 p-6 text-center text-xs text-slate-500">
                      Belum ada soal yang cocok di Bank Soal.{" "}
                      <Link href="/cbt/bank" className="font-bold text-emerald-700 underline">
                        Buat soal di Bank Soal
                      </Link>
                    </div>
                  ) : (
                    (bankQuery.data ?? []).map((q) => {
                      const picked = selectedIdSet.has(q.id);
                      return (
                        <button
                          key={q.id}
                          type="button"
                          onClick={() => toggleBankQuestion(q)}
                          className={`w-full rounded-xl border p-3 text-left transition ${
                            picked
                              ? "border-[#FDBA74] bg-emerald-50/70"
                              : "border-[#E7DFD3] bg-white hover:border-slate-300"
                          }`}
                        >
                          <div className="flex items-center justify-between gap-2">
                            <div className="flex flex-wrap items-center gap-1.5">
                              <span className="rounded border border-indigo-200 bg-indigo-50 px-1.5 py-0.5 text-[10px] font-bold text-indigo-800">
                                {CBT_QUESTION_TYPE_LABELS[q.question_type]}
                              </span>
                              <span className="rounded border border-slate-200 bg-slate-50 px-1.5 py-0.5 text-[10px] font-semibold text-slate-600">
                                {CBT_DIFFICULTY_LABELS[q.difficulty]} · {q.default_points} pt
                              </span>
                            </div>
                            <span
                              className={`inline-flex size-5 items-center justify-center rounded-md border ${
                                picked
                                  ? "border-emerald-700 bg-[#C2410C] text-white"
                                  : "border-slate-300 bg-white"
                              }`}
                            >
                              {picked && <Check className="size-3.5" />}
                            </span>
                          </div>
                          <div className="mt-2 line-clamp-3 text-xs text-slate-800">
                            <MathHtml html={q.stem_html} />
                          </div>
                        </button>
                      );
                    })
                  )}
                </div>
              </div>

              {/* Right: Selected Order & Point Weights */}
              <div className="flex min-h-0 flex-col bg-slate-50/40 lg:col-span-5">
                <div className="border-b border-[#E7DFD3] bg-white px-4 py-3">
                  <p className="text-xs font-bold text-slate-900">
                    Urutan Soal &amp; Bobot Poin ({selectedItems.length})
                  </p>
                </div>
                <div className="flex-1 space-y-2 overflow-y-auto p-3.5">
                  {selectedItems.length === 0 ? (
                    <p className="py-10 text-center text-xs text-slate-500">
                      Klik soal di panel kiri untuk menambahkan ke ujian.
                    </p>
                  ) : (
                    selectedItems.map((it, idx) => (
                      <div
                        key={it.question_id}
                        className="rounded-xl border border-[#E7DFD3] bg-white p-3"
                      >
                        <div className="flex items-start justify-between gap-2">
                          <span className="inline-flex size-6 shrink-0 items-center justify-center rounded-lg bg-slate-900 text-[11px] font-bold text-white tabular-nums">
                            {idx + 1}
                          </span>
                          <div className="min-w-0 flex-1 text-xs text-slate-800 line-clamp-2">
                            {it.question ? (
                              <MathHtml html={it.question.stem_html} />
                            ) : (
                              <span className="font-mono text-[11px] text-slate-500">
                                {it.question_id.slice(0, 8)}
                              </span>
                            )}
                          </div>
                          <div className="flex shrink-0 items-center gap-0.5">
                            <button
                              type="button"
                              disabled={idx === 0}
                              onClick={() => moveSelected(idx, -1)}
                              aria-label="Naikkan urutan"
                              className="inline-flex size-7 items-center justify-center rounded-md text-slate-500 hover:bg-slate-100 disabled:opacity-30"
                            >
                              <ArrowUp className="size-3.5" />
                            </button>
                            <button
                              type="button"
                              disabled={idx === selectedItems.length - 1}
                              onClick={() => moveSelected(idx, 1)}
                              aria-label="Turunkan urutan"
                              className="inline-flex size-7 items-center justify-center rounded-md text-slate-500 hover:bg-slate-100 disabled:opacity-30"
                            >
                              <ArrowDown className="size-3.5" />
                            </button>
                            <button
                              type="button"
                              onClick={() =>
                                setSelectedItems((prev) =>
                                  prev.filter((row) => row.question_id !== it.question_id),
                                )
                              }
                              aria-label="Hapus dari ujian"
                              className="inline-flex size-7 items-center justify-center rounded-md text-slate-400 hover:bg-rose-50 hover:text-rose-600"
                            >
                              <Trash2 className="size-3.5" />
                            </button>
                          </div>
                        </div>
                        <div className="mt-2 flex items-center justify-between gap-2 border-t border-slate-100 pt-2">
                          <span className="text-[11px] font-medium text-slate-500">
                            {it.question ? CBT_QUESTION_TYPE_LABELS[it.question.question_type] : "Soal"}
                          </span>
                          <label className="flex items-center gap-1.5 text-[11px] font-semibold text-slate-700">
                            Poin:
                            <input
                              type="number"
                              min={0.5}
                              max={1000}
                              step="0.5"
                              value={it.points}
                              onChange={(e) => {
                                const v = e.target.value;
                                setSelectedItems((prev) =>
                                  prev.map((row) =>
                                    row.question_id === it.question_id
                                      ? { ...row, points: v }
                                      : row,
                                  ),
                                );
                              }}
                              className="w-16 rounded-lg border border-slate-300 px-2 py-1 text-right text-xs font-bold tabular-nums"
                            />
                          </label>
                        </div>
                      </div>
                    ))
                  )}
                </div>
              </div>
            </div>

            <div className="flex items-center justify-between gap-3 border-t border-[#E7DFD3] bg-white px-5 py-3.5">
              <span className="text-xs font-semibold text-slate-600 tabular-nums">
                {selectedItems.length} butir · {totalPickerPoints.toFixed(1)} total poin
              </span>
              <div className="flex items-center gap-2">
                <button
                  type="button"
                  onClick={() => setPickerExam(null)}
                  className="min-h-10 rounded-xl border border-slate-200 px-4 py-2 text-xs font-semibold text-slate-700"
                >
                  Batal
                </button>
                <button
                  type="button"
                  disabled={
                    saveQuestionsMutation.isPending ||
                    selectedItems.length === 0 ||
                    Boolean(examDetailQuery.data?.stats.total_attempts)
                  }
                  onClick={() => saveQuestionsMutation.mutate()}
                  className="inline-flex min-h-10 items-center gap-2 rounded-xl bg-[#C2410C] px-5 py-2 text-xs font-semibold text-white hover:bg-[#9A3412] disabled:opacity-50"
                >
                  {saveQuestionsMutation.isPending && <Loader2 className="size-3.5 animate-spin" />}
                  Simpan Daftar Soal
                </button>
              </div>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
