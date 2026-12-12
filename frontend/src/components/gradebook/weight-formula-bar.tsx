"use client";

import { useState } from "react";
import { useMutation } from "@tanstack/react-query";
import {
  AlertTriangle,
  CheckCircle2,
  Loader2,
  LockKeyhole,
  SlidersHorizontal,
  X,
} from "lucide-react";
import { api } from "@/lib/api/client";
import { auth } from "@/lib/auth";
import {
  getApiErrorData,
  getApiErrorMessage,
  getApiErrorStatus,
} from "@/lib/lms-helpers";
import type {
  GradebookRoundingMode,
  GradebookWeightConfig,
  GradebookWeightSource,
  UpsertWeightsPayload,
  UpsertWeightsResponse,
} from "@/types/gradebook";
import { GRADEBOOK_WEIGHT_SOURCE_LABELS } from "@/types/gradebook";
import { useToast } from "@/components/ui/toast-provider";

type WeightFormulaBarProps = {
  taId: string;
  academicYearId: string;
  semesterId: string;
  schoolId?: string | null;
  isSuperAdmin: boolean;
  isAdmin: boolean;
  canManage: boolean;
  weightConfig: GradebookWeightConfig;
  weightSource: GradebookWeightSource;
  hasLockedStudents: boolean;
  onUpdated: () => void;
};

export function WeightFormulaBar({
  taId,
  academicYearId,
  semesterId,
  schoolId,
  isSuperAdmin,
  isAdmin,
  canManage,
  weightConfig,
  weightSource,
  hasLockedStudents,
  onUpdated,
}: WeightFormulaBarProps) {
  const { showToast } = useToast();
  const [open, setOpen] = useState(false);

  const [scope, setScope] = useState<"classroom" | "school">("classroom");
  const [formatif, setFormatif] = useState(weightConfig.formatif_weight);
  const [sumatif, setSumatif] = useState(weightConfig.sumatif_weight);
  const [sasSat, setSasSat] = useState(weightConfig.sas_sat_weight);
  const [roundingMode, setRoundingMode] = useState<GradebookRoundingMode>(
    weightConfig.rounding_mode === "half_up_2dp" ? "half_up_2dp" : "half_up_int",
  );
  const [kktp, setKktp] = useState(weightConfig.kktp_threshold);
  const [inlineError, setInlineError] = useState<{
    message: string;
    isLocked: boolean;
    lockedCount?: number;
  } | null>(null);

  const openEditor = () => {
    setScope("classroom");
    setFormatif(weightConfig.formatif_weight);
    setSumatif(weightConfig.sumatif_weight);
    setSasSat(weightConfig.sas_sat_weight);
    setRoundingMode(
      weightConfig.rounding_mode === "half_up_2dp" ? "half_up_2dp" : "half_up_int",
    );
    setKktp(weightConfig.kktp_threshold);
    setInlineError(null);
    setOpen(true);
  };

  const totalWeight = (Number(formatif) || 0) + (Number(sumatif) || 0) + (Number(sasSat) || 0);
  const isSumValid =
    totalWeight === 100 &&
    formatif >= 0 &&
    formatif <= 100 &&
    sumatif >= 0 &&
    sumatif <= 100 &&
    sasSat >= 0 &&
    sasSat <= 100;
  const isKktpValid = Number.isFinite(kktp) && kktp >= 0 && kktp <= 100;

  const saveMutation = useMutation({
    mutationFn: async () => {
      const payload: UpsertWeightsPayload = {
        academic_year_id: academicYearId,
        semester_id: semesterId,
        teaching_assignment_id: scope === "classroom" ? taId : null,
        formatif_weight: Math.round(formatif),
        sumatif_weight: Math.round(sumatif),
        sas_sat_weight: Math.round(sasSat),
        rounding_mode: roundingMode,
        kktp_threshold: kktp,
        ...(isSuperAdmin && schoolId ? { school_id: schoolId } : {}),
      };
      const cleanPayload = auth.stripSchoolId(payload as unknown as Record<string, unknown>);
      return (await api.put<UpsertWeightsResponse>("/gradebook/weights", cleanPayload)).data;
    },
    onSuccess: (res) => {
      setInlineError(null);
      setOpen(false);
      showToast(
        `Rumus bobot tersimpan. ${res.recalculated_count} nilai akhir dihitung ulang.`,
        "success",
      );
      onUpdated();
    },
    onError: (err) => {
      const status = getApiErrorStatus(err);
      const data = getApiErrorData(err);
      const lockedCount =
        typeof data?.locked_count === "number" ? data.locked_count : undefined;
      const msg = getApiErrorMessage(err, "Gagal menyimpan konfigurasi bobot nilai.");
      setInlineError({
        message: msg,
        isLocked: status === 423,
        lockedCount,
      });
      showToast(msg, status === 423 ? "warning" : "error");
    },
  });

  const roundingLabel =
    weightConfig.rounding_mode === "half_up_2dp" ? "2 Desimal" : "Bulat";

  return (
    <>
      <div className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-slate-200 bg-white px-4 py-3">
        <div className="flex flex-wrap items-center gap-2 text-xs">
          <span className="font-bold text-slate-900">Formula Nilai Akhir:</span>
          <span className="inline-flex items-center gap-1 rounded-lg border border-sky-200 bg-sky-50 px-2 py-0.5 font-semibold text-sky-900 tabular-nums">
            Formatif {weightConfig.formatif_weight}%
          </span>
          <span className="text-slate-400">+</span>
          <span className="inline-flex items-center gap-1 rounded-lg border border-indigo-200 bg-indigo-50 px-2 py-0.5 font-semibold text-indigo-900 tabular-nums">
            Sumatif {weightConfig.sumatif_weight}%
          </span>
          <span className="text-slate-400">+</span>
          <span className="inline-flex items-center gap-1 rounded-lg border border-violet-200 bg-violet-50 px-2 py-0.5 font-semibold text-violet-900 tabular-nums">
            SAS/SAT {weightConfig.sas_sat_weight}%
          </span>

          <span className="hidden h-4 w-px bg-slate-200 sm:inline-block" aria-hidden="true" />

          <span className="inline-flex items-center gap-1 rounded-lg border border-slate-200 bg-slate-50 px-2 py-0.5 font-medium text-slate-700 tabular-nums">
            Pembulatan: <strong className="text-slate-900">{roundingLabel}</strong>
          </span>
          <span className="inline-flex items-center gap-1 rounded-lg border border-slate-200 bg-slate-50 px-2 py-0.5 font-medium text-slate-700 tabular-nums">
            KKTP: <strong className="text-slate-900">{weightConfig.kktp_threshold}</strong>
          </span>
          <span className="inline-flex items-center rounded-md border border-emerald-200 bg-emerald-50/70 px-2 py-0.5 text-[11px] font-semibold text-emerald-800">
            {GRADEBOOK_WEIGHT_SOURCE_LABELS[weightSource]}
          </span>
        </div>

        {canManage && (
          <button
            type="button"
            onClick={openEditor}
            className="inline-flex min-h-9 shrink-0 items-center gap-1.5 rounded-xl border border-slate-300 bg-white px-3 py-1.5 text-xs font-semibold text-slate-800 transition hover:border-slate-400 hover:bg-slate-50"
          >
            <SlidersHorizontal className="size-3.5 text-indigo-600" />
            Atur Bobot
          </button>
        )}
      </div>

      {open && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/45 p-4 backdrop-blur-xs"
          role="dialog"
          aria-modal="true"
          aria-labelledby="weight-modal-title"
        >
          <div className="max-h-[90vh] w-full max-w-lg overflow-y-auto rounded-2xl border border-slate-200 bg-white shadow-xl">
            <div className="sticky top-0 z-10 flex items-center justify-between border-b border-slate-200 bg-white px-5 py-4">
              <div>
                <h3 id="weight-modal-title" className="text-base font-bold text-slate-900">
                  Konfigurasi Bobot Buku Nilai
                </h3>
                <p className="text-xs text-slate-500">
                  Total persentase Formatif + Sumatif + SAS/SAT harus tepat 100%.
                </p>
              </div>
              <button
                type="button"
                onClick={() => setOpen(false)}
                aria-label="Tutup dialog bobot"
                className="inline-flex size-8 items-center justify-center rounded-lg text-slate-500 hover:bg-slate-100"
              >
                <X className="size-4" />
              </button>
            </div>

            <form
              onSubmit={(e) => {
                e.preventDefault();
                if (!isSumValid || !isKktpValid) return;
                setInlineError(null);
                saveMutation.mutate();
              }}
              className="space-y-4 p-5"
            >
              {hasLockedStudents && (
                <div className="flex items-start gap-2.5 rounded-xl border border-amber-200 bg-amber-50 px-3.5 py-2.5 text-xs text-amber-900">
                  <LockKeyhole className="mt-0.5 size-4 shrink-0 text-amber-700" />
                  <span>
                    Sebagian atau seluruh rapor siswa di kelas ini sudah difinalisasi. Perubahan
                    bobot akan ditolak (HTTP 423 Locked) selama masih ada rapor terkunci.
                  </span>
                </div>
              )}

              {inlineError && (
                <div
                  className={`flex items-start gap-2.5 rounded-xl border px-3.5 py-2.5 text-xs ${
                    inlineError.isLocked
                      ? "border-amber-200 bg-amber-50 text-amber-900"
                      : "border-rose-200 bg-rose-50 text-rose-800"
                  }`}
                >
                  {inlineError.isLocked ? (
                    <LockKeyhole className="mt-0.5 size-4 shrink-0 text-amber-700" />
                  ) : (
                    <AlertTriangle className="mt-0.5 size-4 shrink-0 text-rose-600" />
                  )}
                  <div>
                    <p className="font-semibold">{inlineError.message}</p>
                    {typeof inlineError.lockedCount === "number" && inlineError.lockedCount > 0 && (
                      <p className="mt-0.5 tabular-nums">
                        {inlineError.lockedCount} siswa memiliki rapor final yang terkunci.
                      </p>
                    )}
                  </div>
                </div>
              )}

              {isAdmin && (
                <div>
                  <label className="mb-1.5 block text-xs font-semibold text-slate-700">
                    Cakupan Pengaturan
                  </label>
                  <div className="grid grid-cols-2 gap-2">
                    <button
                      type="button"
                      onClick={() => setScope("classroom")}
                      className={`min-h-10 rounded-xl border px-3 py-2 text-left text-xs font-semibold transition ${
                        scope === "classroom"
                          ? "border-[#C2410C] bg-[#FFF3EB] text-[#9A3412]"
                          : "border-slate-200 bg-white text-slate-700 hover:bg-slate-50"
                      }`}
                    >
                      Khusus Kelas &amp; Mapel Ini
                    </button>
                    <button
                      type="button"
                      onClick={() => setScope("school")}
                      className={`min-h-10 rounded-xl border px-3 py-2 text-left text-xs font-semibold transition ${
                        scope === "school"
                          ? "border-[#C2410C] bg-[#FFF3EB] text-[#9A3412]"
                          : "border-slate-200 bg-white text-slate-700 hover:bg-slate-50"
                      }`}
                    >
                      Default Sekolah (Semester Ini)
                    </button>
                  </div>
                </div>
              )}

              <div className="grid grid-cols-3 gap-3">
                <div>
                  <label
                    htmlFor="gb-weight-formatif"
                    className="mb-1.5 block text-xs font-semibold text-sky-900"
                  >
                    Formatif (%)
                  </label>
                  <input
                    id="gb-weight-formatif"
                    type="number"
                    min={0}
                    max={100}
                    step={1}
                    value={formatif}
                    onChange={(e) => setFormatif(Number(e.target.value))}
                    className="min-h-10 w-full rounded-xl border border-slate-300 px-3 py-2 text-right text-sm font-semibold tabular-nums"
                  />
                </div>
                <div>
                  <label
                    htmlFor="gb-weight-sumatif"
                    className="mb-1.5 block text-xs font-semibold text-indigo-900"
                  >
                    Sumatif (%)
                  </label>
                  <input
                    id="gb-weight-sumatif"
                    type="number"
                    min={0}
                    max={100}
                    step={1}
                    value={sumatif}
                    onChange={(e) => setSumatif(Number(e.target.value))}
                    className="min-h-10 w-full rounded-xl border border-slate-300 px-3 py-2 text-right text-sm font-semibold tabular-nums"
                  />
                </div>
                <div>
                  <label
                    htmlFor="gb-weight-sassat"
                    className="mb-1.5 block text-xs font-semibold text-violet-900"
                  >
                    SAS / SAT (%)
                  </label>
                  <input
                    id="gb-weight-sassat"
                    type="number"
                    min={0}
                    max={100}
                    step={1}
                    value={sasSat}
                    onChange={(e) => setSasSat(Number(e.target.value))}
                    className="min-h-10 w-full rounded-xl border border-slate-300 px-3 py-2 text-right text-sm font-semibold tabular-nums"
                  />
                </div>
              </div>

              <div
                className={`flex items-center justify-between rounded-xl border px-3.5 py-2.5 text-xs font-semibold tabular-nums ${
                  isSumValid
                    ? "border-emerald-200 bg-emerald-50 text-emerald-900"
                    : "border-rose-200 bg-rose-50 text-rose-800"
                }`}
              >
                <span className="inline-flex items-center gap-1.5">
                  {isSumValid ? (
                    <CheckCircle2 className="size-4 text-emerald-700" />
                  ) : (
                    <AlertTriangle className="size-4 text-rose-600" />
                  )}
                  Total Bobot Komponen
                </span>
                <span>
                  {totalWeight}% {isSumValid ? "(Valid)" : `(Kurang/Lebih ${totalWeight - 100}%)`}
                </span>
              </div>

              <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                <div>
                  <label
                    htmlFor="gb-rounding-mode"
                    className="mb-1.5 block text-xs font-semibold text-slate-700"
                  >
                    Mode Pembulatan Nilai Akhir
                  </label>
                  <select
                    id="gb-rounding-mode"
                    value={roundingMode}
                    onChange={(e) => setRoundingMode(e.target.value as GradebookRoundingMode)}
                    className="min-h-10 w-full rounded-xl border border-slate-300 bg-white px-3 py-2 text-sm"
                  >
                    <option value="half_up_int">Bilangan Bulat (Standar Rapor)</option>
                    <option value="half_up_2dp">2 Angka Desimal</option>
                  </select>
                </div>

                <div>
                  <label
                    htmlFor="gb-kktp-threshold"
                    className="mb-1.5 block text-xs font-semibold text-slate-700"
                  >
                    Ambang KKTP (0–100)
                  </label>
                  <input
                    id="gb-kktp-threshold"
                    type="number"
                    min={0}
                    max={100}
                    step={0.5}
                    value={kktp}
                    onChange={(e) => setKktp(Number(e.target.value))}
                    className="min-h-10 w-full rounded-xl border border-slate-300 px-3 py-2 text-right text-sm font-semibold tabular-nums"
                  />
                </div>
              </div>

              <div className="flex justify-end gap-2 border-t border-slate-100 pt-4">
                <button
                  type="button"
                  onClick={() => setOpen(false)}
                  className="min-h-10 rounded-xl border border-slate-200 px-4 py-2 text-xs font-semibold text-slate-700 hover:bg-slate-50"
                >
                  Batal
                </button>
                <button
                  type="submit"
                  disabled={saveMutation.isPending || !isSumValid || !isKktpValid}
                  className="inline-flex min-h-10 items-center gap-2 rounded-xl bg-[#C2410C] px-4 py-2 text-xs font-semibold text-white hover:bg-[#9A3412] disabled:cursor-not-allowed disabled:opacity-50"
                >
                  {saveMutation.isPending && <Loader2 className="size-3.5 animate-spin" />}
                  Simpan &amp; Hitung Ulang
                </button>
              </div>
            </form>
          </div>
        </div>
      )}
    </>
  );
}
