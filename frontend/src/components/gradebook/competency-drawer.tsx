"use client";

import { useEffect, useState } from "react";
import { useMutation } from "@tanstack/react-query";
import {
  AlertTriangle,
  ArrowDownRight,
  ArrowUpRight,
  Bot,
  FileText,
  Loader2,
  LockKeyhole,
  RotateCcw,
  Save,
  X,
} from "lucide-react";
import { api } from "@/lib/api/client";
import { getApiErrorMessage, getApiErrorStatus } from "@/lib/lms-helpers";
import type {
  GenerateDescriptionsPayload,
  GenerateDescriptionsResponse,
  GradebookStudentRow,
  GradebookWeightConfig,
  SubjectFinalGrade,
  UpdateSubjectGradeDescriptionPayload,
} from "@/types/gradebook";
import { useToast } from "@/components/ui/toast-provider";
import {
  formatScoreDisplay,
  getPredicateBadgeStyle,
  type ComputedStudentPreview,
  type LearningObjectiveOption,
} from "./gradebook-math";

const MAX_DESCRIPTION_CHARS = 5000;

type CompetencyDrawerProps = {
  taId: string;
  student: GradebookStudentRow;
  preview: ComputedStudentPreview;
  weightConfig: GradebookWeightConfig;
  tpById: Map<string, LearningObjectiveOption>;
  canManage: boolean;
  onClose: () => void;
  onUpdated: () => void;
};

export function CompetencyDrawer({
  taId,
  student,
  preview,
  weightConfig,
  tpById,
  canManage,
  onClose,
  onUpdated,
}: CompetencyDrawerProps) {
  const { showToast } = useToast();
  const fg = student.final_grade ?? null;
  const sfgId = fg?.id && fg.id.trim().length > 0 ? fg.id : null;
  const isLocked = student.report_locked;
  const readOnly = !canManage || isLocked;

  const initialText = fg?.final_description ?? fg?.generated_description ?? "";
  const [draft, setDraft] = useState(initialText);
  const [inlineError, setInlineError] = useState<string | null>(null);

  useEffect(() => {
    const onKeyDown = (e: globalThis.KeyboardEvent) => {
      if (e.key === "Escape") onClose();
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [onClose]);

  const charCount = Array.from(draft).length;
  const overLimit = charCount > MAX_DESCRIPTION_CHARS;
  const is2DP = weightConfig.rounding_mode === "half_up_2dp";
  const displayScore =
    preview.displayFinalScore ??
    (is2DP ? fg?.final_score ?? null : fg?.final_score_rounded ?? fg?.final_score ?? null);
  const displayPred = preview.predicate ?? fg?.predicate ?? null;

  const highestTp = fg?.highest_tp_id ? tpById.get(fg.highest_tp_id) : undefined;
  const lowestTp = fg?.lowest_tp_id ? tpById.get(fg.lowest_tp_id) : undefined;

  const saveDescriptionMutation = useMutation({
    mutationFn: async (resetToDefault: boolean) => {
      if (!sfgId) {
        throw new Error("Generate deskripsi atau simpan nilai terlebih dahulu.");
      }
      const payload: UpdateSubjectGradeDescriptionPayload = resetToDefault
        ? { reset_to_default: true }
        : { final_description: draft.trim(), reset_to_default: false };
      return (
        await api.put<{ data: SubjectFinalGrade }>(
          `/gradebook/subject-grades/${encodeURIComponent(sfgId)}/description`,
          payload,
        )
      ).data.data;
    },
    onSuccess: (updated, resetToDefault) => {
      setDraft(updated.final_description ?? updated.generated_description ?? "");
      setInlineError(null);
      showToast(
        resetToDefault
          ? "Deskripsi capaian dikembalikan ke teks default."
          : "Deskripsi capaian kompetensi tersimpan.",
        "success",
      );
      onUpdated();
    },
    onError: (err) => {
      const status = getApiErrorStatus(err);
      const msg = getApiErrorMessage(err, "Gagal menyimpan deskripsi capaian.");
      setInlineError(msg);
      showToast(msg, status === 423 ? "warning" : "error");
    },
  });

  const generateSingleMutation = useMutation({
    mutationFn: async (useAi: boolean) => {
      const payload: GenerateDescriptionsPayload = {
        student_ids: [student.student_id],
        use_ai: useAi,
        overwrite_manual: true,
        strict: true,
      };
      return (
        await api.post<GenerateDescriptionsResponse>(
          `/gradebook/classrooms/${encodeURIComponent(taId)}/descriptions/generate`,
          payload,
        )
      ).data;
    },
    onSuccess: (res) => {
      const first = res.data?.[0];
      if (first) {
        setDraft(first.final_description ?? first.generated_description ?? "");
      }
      setInlineError(null);
      showToast("Deskripsi capaian siswa berhasil disusun.", "success");
      onUpdated();
    },
    onError: (err) => {
      const status = getApiErrorStatus(err);
      const msg = getApiErrorMessage(err, "Gagal menyusun deskripsi capaian.");
      setInlineError(msg);
      showToast(msg, status === 423 ? "warning" : "error");
    },
  });

  const isBusy = saveDescriptionMutation.isPending || generateSingleMutation.isPending;
  const hasGeneratedDefault = Boolean(fg?.generated_description && fg.generated_description.trim());
  const canResetToDefault =
    Boolean(sfgId) &&
    !readOnly &&
    hasGeneratedDefault &&
    (Boolean(fg?.manually_edited_description) || draft.trim() !== (fg?.generated_description ?? "").trim());

  return (
    <div
      className="fixed inset-0 z-50 flex justify-end bg-slate-900/45 backdrop-blur-xs"
      role="dialog"
      aria-modal="true"
      aria-labelledby="competency-drawer-title"
    >
      <div className="flex h-full w-full max-w-xl flex-col bg-white shadow-2xl">
        {/* Header */}
        <div className="flex items-start justify-between gap-3 border-b border-slate-200 px-5 py-4">
          <div className="min-w-0">
            <p className="text-[11px] font-bold tracking-wide text-emerald-700 uppercase">
              Deskripsi Capaian Kompetensi
            </p>
            <h3
              id="competency-drawer-title"
              className="mt-0.5 truncate text-base font-bold text-slate-900"
            >
              {student.student_name}
            </h3>
            <p className="text-xs text-slate-500 tabular-nums">
              {student.nis ? `NIS ${student.nis}` : "Tanpa NIS"}
              {student.nisn ? ` · NISN ${student.nisn}` : ""}
            </p>
          </div>

          <div className="flex items-center gap-2">
            <div className="flex items-center gap-1.5 rounded-xl border border-slate-200 bg-slate-50 px-2.5 py-1.5 text-xs tabular-nums">
              <span className="text-slate-500">Akhir</span>
              <span className="text-sm font-bold text-slate-900">
                {formatScoreDisplay(displayScore, is2DP ? 2 : 0)}
              </span>
              {displayPred && (
                <span
                  className={`inline-flex rounded-md border px-1.5 py-0.5 text-[11px] font-bold ${getPredicateBadgeStyle(
                    displayPred,
                  )}`}
                >
                  {displayPred}
                </span>
              )}
            </div>
            <button
              type="button"
              onClick={onClose}
              aria-label="Tutup panel deskripsi"
              className="inline-flex size-8 items-center justify-center rounded-lg text-slate-500 hover:bg-slate-100"
            >
              <X className="size-4" />
            </button>
          </div>
        </div>

        {/* Body */}
        <div className="flex-1 space-y-4 overflow-y-auto p-5">
          {isLocked && (
            <div className="flex items-start gap-2.5 rounded-xl border border-amber-200 bg-amber-50 px-3.5 py-3 text-xs text-amber-950">
              <LockKeyhole className="mt-0.5 size-4 shrink-0 text-amber-700" />
              <div>
                <p className="font-bold text-amber-900">Rapor Final Terkunci (HTTP 423 Locked)</p>
                <p className="mt-0.5 leading-relaxed">
                  Deskripsi capaian siswa ini bersifat baca-saja karena rapor semester telah
                  difinalisasi. Hubungi Admin untuk membuka kunci bila revisi diperlukan.
                </p>
              </div>
            </div>
          )}

          {inlineError && (
            <div className="flex items-start gap-2 rounded-xl border border-rose-200 bg-rose-50 px-3.5 py-2.5 text-xs text-rose-800">
              <AlertTriangle className="mt-0.5 size-4 shrink-0 text-rose-600" />
              <span className="font-medium">{inlineError}</span>
            </div>
          )}

          {/* Status & Component Summary */}
          <div className="flex flex-wrap items-center gap-2 text-xs">
            {fg?.manually_edited_description ? (
              <span className="inline-flex items-center rounded-md border border-indigo-200 bg-indigo-50 px-2 py-0.5 font-semibold text-indigo-800">
                Diedit Manual Guru
              </span>
            ) : hasGeneratedDefault ? (
              <span className="inline-flex items-center rounded-md border border-emerald-200 bg-emerald-50 px-2 py-0.5 font-semibold text-emerald-800">
                Otomatis Sesuai TP
              </span>
            ) : (
              <span className="inline-flex items-center rounded-md border border-slate-200 bg-slate-50 px-2 py-0.5 font-medium text-slate-600">
                Belum Digenerate
              </span>
            )}

            {fg?.ai_assisted && (
              <span className="inline-flex items-center gap-1 rounded-md border border-indigo-200 bg-white px-2 py-0.5 font-semibold text-indigo-700">
                <Bot className="size-3.5" />
                AI-Assisted
              </span>
            )}
          </div>

          {/* Highest & Lowest TP Chips */}
          <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-2">
            <div className="rounded-xl border border-emerald-200/80 bg-emerald-50/50 p-3">
              <div className="flex items-center gap-1 text-[11px] font-bold text-emerald-800">
                <ArrowUpRight className="size-3.5" />
                TP Capaian Tertinggi
              </div>
              <p className="mt-1 text-xs leading-relaxed font-medium text-slate-800">
                {highestTp
                  ? highestTp.label
                  : "Belum terpetakan (tautkan kolom nilai ke TP lalu generate)."}
              </p>
            </div>
            <div className="rounded-xl border border-amber-200/80 bg-amber-50/50 p-3">
              <div className="flex items-center gap-1 text-[11px] font-bold text-amber-900">
                <ArrowDownRight className="size-3.5" />
                TP Perlu Penguatan
              </div>
              <p className="mt-1 text-xs leading-relaxed font-medium text-slate-800">
                {lowestTp
                  ? lowestTp.label
                  : highestTp
                    ? "Semua TP memiliki capaian setara."
                    : "Belum terpetakan."}
              </p>
            </div>
          </div>

          {/* Generated Default Reference */}
          {hasGeneratedDefault && (
            <div className="rounded-xl border border-slate-200 bg-slate-50/80 p-3.5">
              <div className="mb-1.5 flex items-center justify-between gap-2">
                <span className="text-[11px] font-bold text-slate-700 uppercase">
                  Teks Bawaan Sistem (Generated Default)
                </span>
                {fg?.ai_assisted && (
                  <span className="text-[10px] font-semibold text-indigo-700">
                    Disusun AI Copilot
                  </span>
                )}
              </div>
              <p className="text-xs leading-relaxed text-slate-600">{fg?.generated_description}</p>
            </div>
          )}

          {/* Quick Generate action if no persisted SubjectFinalGrade or empty */}
          {!readOnly && (!sfgId || !hasGeneratedDefault) && (
            <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-slate-200 bg-white px-3.5 py-3">
              <div className="text-xs text-slate-600">
                <p className="font-semibold text-slate-900">
                  {sfgId ? "Susun draf otomatis dari nilai TP" : "Rekaman nilai akhir belum tersimpan"}
                </p>
                <p className="text-[11px] text-slate-500">
                  Generate otomatis akan menghitung nilai akhir dan menyiapkan draf deskripsi siswa
                  ini.
                </p>
              </div>
              <button
                type="button"
                disabled={isBusy}
                onClick={() => generateSingleMutation.mutate(false)}
                className="inline-flex min-h-9 shrink-0 items-center gap-1.5 rounded-xl bg-[#C2410C] px-3 py-1.5 text-xs font-semibold text-white hover:bg-[#9A3412] disabled:opacity-50"
              >
                {generateSingleMutation.isPending ? (
                  <Loader2 className="size-3.5 animate-spin" />
                ) : (
                  <FileText className="size-3.5" />
                )}
                Generate Draf
              </button>
            </div>
          )}

          {/* Editable Final Description */}
          <div>
            <div className="mb-1.5 flex items-center justify-between gap-2">
              <label
                htmlFor="gb-final-description"
                className="text-xs font-semibold text-slate-800"
              >
                Deskripsi Final Rapor
              </label>
              <span
                className={`text-[11px] font-semibold tabular-nums ${
                  overLimit ? "text-rose-700" : "text-slate-500"
                }`}
              >
                {charCount.toLocaleString("id-ID")} / {MAX_DESCRIPTION_CHARS.toLocaleString("id-ID")}{" "}
                karakter
              </span>
            </div>
            <textarea
              id="gb-final-description"
              rows={7}
              disabled={readOnly || !sfgId}
              value={draft}
              onChange={(e) => setDraft(e.target.value)}
              placeholder={
                sfgId
                  ? "Tulis atau sesuaikan deskripsi capaian kompetensi siswa untuk rapor..."
                  : "Klik 'Generate Draf' di atas atau simpan nilai terlebih dahulu untuk mengedit deskripsi."
              }
              className={`w-full rounded-xl border px-3.5 py-2.5 text-sm leading-relaxed text-slate-900 placeholder:text-slate-400 focus:outline-none disabled:cursor-not-allowed disabled:bg-slate-50 disabled:text-slate-600 ${
                overLimit
                  ? "border-rose-400 focus:border-rose-500"
                  : "border-slate-300 focus:border-[#C2410C]"
              }`}
            />
            {overLimit && (
              <p className="mt-1 text-xs font-semibold text-rose-700">
                Deskripsi melebihi batas maksimal 5.000 karakter.
              </p>
            )}
          </div>
        </div>

        {/* Footer Actions */}
        <div className="flex flex-wrap items-center justify-between gap-2 border-t border-slate-200 bg-slate-50/70 px-5 py-3.5">
          <div className="flex items-center gap-2">
            {!readOnly && sfgId && (
              <button
                type="button"
                disabled={isBusy || !canResetToDefault}
                onClick={() => saveDescriptionMutation.mutate(true)}
                className="inline-flex min-h-10 items-center gap-1.5 rounded-xl border border-slate-300 bg-white px-3.5 py-2 text-xs font-semibold text-slate-700 hover:bg-slate-50 disabled:cursor-not-allowed disabled:opacity-45"
              >
                <RotateCcw className="size-3.5" />
                Kembalikan ke Default
              </button>
            )}
          </div>

          <div className="flex items-center gap-2">
            <button
              type="button"
              onClick={onClose}
              className="min-h-10 rounded-xl border border-slate-200 bg-white px-4 py-2 text-xs font-semibold text-slate-700 hover:bg-slate-50"
            >
              Tutup
            </button>
            {!readOnly && sfgId && (
              <button
                type="button"
                disabled={isBusy || overLimit}
                onClick={() => saveDescriptionMutation.mutate(false)}
                className="inline-flex min-h-10 items-center gap-1.5 rounded-xl bg-[#C2410C] px-4 py-2 text-xs font-semibold text-white hover:bg-[#9A3412] disabled:cursor-not-allowed disabled:opacity-50"
              >
                {saveDescriptionMutation.isPending ? (
                  <Loader2 className="size-3.5 animate-spin" />
                ) : (
                  <Save className="size-3.5" />
                )}
                Simpan
              </button>
            )}
          </div>
        </div>
      </div>
    </div>
  );
}
