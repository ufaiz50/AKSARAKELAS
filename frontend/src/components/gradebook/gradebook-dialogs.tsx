"use client";

import { useState } from "react";
import { useMutation } from "@tanstack/react-query";
import {
  AlertTriangle,
  Bot,
  CheckCircle2,
  ClipboardCheck,
  FileCheck2,
  FileText,
  Loader2,
  LockKeyhole,
  RefreshCw,
  ShieldCheck,
  Trash2,
  X,
} from "lucide-react";
import { api } from "@/lib/api/client";
import {
  getApiErrorData,
  getApiErrorMessage,
  getApiErrorStatus,
} from "@/lib/lms-helpers";
import type {
  CreateGradebookColumnPayload,
  GenerateDescriptionsPayload,
  GenerateDescriptionsResponse,
  GradebookCBTSyncPolicy,
  GradebookColumn,
  GradebookComponent,
  GradebookStudentRow,
  SyncCBTPayload,
  SyncCBTResponse,
  SyncLMSPayload,
  SyncLMSResponse,
  UpdateGradebookColumnPayload,
} from "@/types/gradebook";
import { useToast } from "@/components/ui/toast-provider";
import type { LearningObjectiveOption } from "./gradebook-math";

type LockedAlertState = {
  message: string;
  isLocked: boolean;
  lockedCount?: number;
  lockedStudentIds?: string[];
};

function resolveLockedStudentNames(
  lockedIds: string[] | undefined,
  students: GradebookStudentRow[],
): string[] {
  if (!lockedIds || lockedIds.length === 0) return [];
  const nameById = new Map(students.map((s) => [s.student_id, s.student_name]));
  return lockedIds.map((id) => nameById.get(id) ?? id.slice(0, 8));
}

function LockedNoticeBox({
  lockedCount,
  lockedIds,
  students,
}: {
  lockedCount: number;
  lockedIds: string[];
  students: GradebookStudentRow[];
}) {
  if (lockedCount <= 0) return null;
  const names = resolveLockedStudentNames(lockedIds, students);
  return (
    <div className="rounded-xl border border-amber-200 bg-amber-50 px-3.5 py-2.5 text-xs text-amber-950">
      <div className="flex items-center gap-1.5 font-bold text-amber-900">
        <LockKeyhole className="size-3.5 shrink-0 text-amber-700" />
        <span className="tabular-nums">
          {lockedCount} siswa dilewati karena rapor sudah final (423 Locked)
        </span>
      </div>
      {names.length > 0 && (
        <p className="mt-1 leading-relaxed text-amber-900/90">
          Siswa terkunci: {names.slice(0, 8).join(", ")}
          {names.length > 8 ? ` (+${names.length - 8} lainnya)` : ""}
        </p>
      )}
    </div>
  );
}

// --- 1. Create / Edit Gradebook Column Modal ---

type ColumnEditorModalProps = {
  taId: string;
  editing: GradebookColumn | null;
  tpOptions: LearningObjectiveOption[];
  hasAnyLockedStudents: boolean;
  onClose: () => void;
  onSaved: () => void;
};

export function ColumnEditorModal({
  taId,
  editing,
  tpOptions,
  hasAnyLockedStudents,
  onClose,
  onSaved,
}: ColumnEditorModalProps) {
  const { showToast } = useToast();
  const [title, setTitle] = useState(editing?.title ?? "");
  const [component, setComponent] = useState<GradebookComponent>(
    editing?.component ?? "formatif",
  );
  const [tpId, setTpId] = useState(editing?.learning_objective_id ?? "");
  const [maxScore, setMaxScore] = useState(editing?.max_score ?? 100);
  const [columnWeight, setColumnWeight] = useState(editing?.column_weight ?? 1);
  const [isIncluded, setIsIncluded] = useState(editing?.is_included_in_final ?? true);
  const [errorState, setErrorState] = useState<LockedAlertState | null>(null);

  const saveMutation = useMutation({
    mutationFn: async () => {
      const trimmed = title.trim();
      if (!trimmed) throw new Error("Judul kolom penilaian wajib diisi.");
      if (editing) {
        const payload: UpdateGradebookColumnPayload = {
          title: trimmed,
          component,
          learning_objective_id: tpId || "",
          max_score: Number(maxScore) || 100,
          column_weight: Number(columnWeight) || 1,
          is_included_in_final: isIncluded,
        };
        return (await api.put(`/gradebook/columns/${editing.id}`, payload)).data;
      }
      const payload: CreateGradebookColumnPayload = {
        title: trimmed,
        component,
        learning_objective_id: tpId || null,
        max_score: Number(maxScore) || 100,
        column_weight: Number(columnWeight) || 1,
        is_included_in_final: isIncluded,
      };
      return (await api.post(`/gradebook/classrooms/${taId}/columns`, payload)).data;
    },
    onSuccess: () => {
      showToast(editing ? "Kolom nilai diperbarui." : "Kolom nilai ditambahkan.", "success");
      onSaved();
      onClose();
    },
    onError: (err) => {
      const status = getApiErrorStatus(err);
      const data = getApiErrorData(err);
      const msg = getApiErrorMessage(err, "Gagal menyimpan kolom nilai.");
      setErrorState({
        message: msg,
        isLocked: status === 423,
        lockedCount: typeof data?.locked_count === "number" ? data.locked_count : undefined,
      });
      showToast(msg, status === 423 ? "warning" : "error");
    },
  });

  const deleteMutation = useMutation({
    mutationFn: async () => {
      if (!editing) return;
      return (await api.delete(`/gradebook/columns/${editing.id}`)).data;
    },
    onSuccess: () => {
      showToast("Kolom nilai dihapus dan nilai akhir dihitung ulang.", "success");
      onSaved();
      onClose();
    },
    onError: (err) => {
      const status = getApiErrorStatus(err);
      const data = getApiErrorData(err);
      const msg = getApiErrorMessage(err, "Gagal menghapus kolom nilai.");
      setErrorState({
        message: msg,
        isLocked: status === 423,
        lockedCount: typeof data?.locked_count === "number" ? data.locked_count : undefined,
      });
      showToast(msg, status === 423 ? "warning" : "error");
    },
  });

  const isSyncedColumn = Boolean(editing && editing.source_type !== "manual");

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/45 p-4 backdrop-blur-xs"
      role="dialog"
      aria-modal="true"
      aria-labelledby="column-modal-title"
    >
      <div className="max-h-[90vh] w-full max-w-lg overflow-y-auto rounded-2xl border border-slate-200 bg-white shadow-xl">
        <div className="sticky top-0 z-10 flex items-center justify-between border-b border-slate-200 bg-white px-5 py-4">
          <div>
            <h3 id="column-modal-title" className="text-base font-bold text-slate-900">
              {editing ? "Edit Kolom Penilaian" : "Tambah Kolom Penilaian Manual"}
            </h3>
            <p className="text-xs text-slate-500">
              {isSyncedColumn
                ? "Kolom berasal dari sinkronisasi LMS/CBT. Anda dapat menyesuaikan komponen, bobot kolom, atau TP."
                : "Buat kolom untuk ulangan harian, praktik, proyek, atau SAS/SAT."}
            </p>
          </div>
          <button
            type="button"
            onClick={onClose}
            aria-label="Tutup dialog kolom"
            className="inline-flex size-8 items-center justify-center rounded-lg text-slate-500 hover:bg-slate-100"
          >
            <X className="size-4" />
          </button>
        </div>

        <form
          onSubmit={(e) => {
            e.preventDefault();
            setErrorState(null);
            saveMutation.mutate();
          }}
          className="space-y-4 p-5"
        >
          {editing && hasAnyLockedStudents && (
            <div className="flex items-start gap-2 rounded-xl border border-amber-200 bg-amber-50 px-3.5 py-2.5 text-xs text-amber-900">
              <LockKeyhole className="mt-0.5 size-4 shrink-0 text-amber-700" />
              <span>
                Terdapat siswa dengan rapor final di kelas ini. Perubahan atau penghapusan kolom
                diblokir (HTTP 423 Locked) untuk menjaga arsip rapor.
              </span>
            </div>
          )}

          {errorState && (
            <div
              className={`flex items-start gap-2 rounded-xl border px-3.5 py-2.5 text-xs ${
                errorState.isLocked
                  ? "border-amber-200 bg-amber-50 text-amber-900"
                  : "border-rose-200 bg-rose-50 text-rose-800"
              }`}
            >
              {errorState.isLocked ? (
                <LockKeyhole className="mt-0.5 size-4 shrink-0 text-amber-700" />
              ) : (
                <AlertTriangle className="mt-0.5 size-4 shrink-0 text-rose-600" />
              )}
              <span className="font-medium">{errorState.message}</span>
            </div>
          )}

          <div>
            <label htmlFor="col-title" className="mb-1.5 block text-xs font-semibold text-slate-700">
              Judul Kolom
            </label>
            <input
              id="col-title"
              type="text"
              required
              maxLength={255}
              value={title}
              onChange={(e) => setTitle(e.target.value)}
              placeholder="Contoh: UH 1 Bilangan Bulat, Praktik Lab, atau SAS Ganjil"
              className="min-h-10 w-full rounded-xl border border-slate-300 px-3.5 py-2 text-sm"
            />
          </div>

          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <div>
              <label
                htmlFor="col-component"
                className="mb-1.5 block text-xs font-semibold text-slate-700"
              >
                Komponen Nilai
              </label>
              <select
                id="col-component"
                value={component}
                onChange={(e) => setComponent(e.target.value as GradebookComponent)}
                className="min-h-10 w-full rounded-xl border border-slate-300 bg-white px-3 py-2 text-sm"
              >
                <option value="formatif">Formatif (Tugas / Observasi)</option>
                <option value="sumatif">Sumatif (Lingkup Materi)</option>
                <option value="sas_sat">SAS / SAT (Akhir Semester)</option>
              </select>
            </div>

            <div>
              <label htmlFor="col-tp" className="mb-1.5 block text-xs font-semibold text-slate-700">
                Tujuan Pembelajaran / TP (Opsional)
              </label>
              <select
                id="col-tp"
                value={tpId}
                onChange={(e) => setTpId(e.target.value)}
                className="min-h-10 w-full rounded-xl border border-slate-300 bg-white px-3 py-2 text-sm"
              >
                <option value="">— Tanpa TP Khusus —</option>
                {tpOptions.map((tp) => (
                  <option key={tp.id} value={tp.id}>
                    {tp.label}
                  </option>
                ))}
              </select>
            </div>

            <div>
              <label
                htmlFor="col-max-score"
                className="mb-1.5 block text-xs font-semibold text-slate-700"
              >
                Skor Maksimal (1–1000)
              </label>
              <input
                id="col-max-score"
                type="number"
                min={1}
                max={1000}
                step="any"
                value={maxScore}
                onChange={(e) => setMaxScore(Number(e.target.value))}
                className="min-h-10 w-full rounded-xl border border-slate-300 px-3 py-2 text-right text-sm tabular-nums"
              />
            </div>

            <div>
              <label
                htmlFor="col-weight"
                className="mb-1.5 block text-xs font-semibold text-slate-700"
              >
                Bobot Relatif Kolom (1–100)
              </label>
              <input
                id="col-weight"
                type="number"
                min={0.1}
                max={100}
                step="any"
                value={columnWeight}
                onChange={(e) => setColumnWeight(Number(e.target.value))}
                className="min-h-10 w-full rounded-xl border border-slate-300 px-3 py-2 text-right text-sm tabular-nums"
              />
            </div>
          </div>

          <label className="flex cursor-pointer items-center gap-2.5 text-xs font-semibold text-slate-700">
            <input
              type="checkbox"
              checked={isIncluded}
              onChange={(e) => setIsIncluded(e.target.checked)}
              className="size-4 accent-[#C2410C]"
            />
            Sertakan kolom ini dalam perhitungan Nilai Akhir berbobot
          </label>

          <div className="flex flex-wrap items-center justify-between gap-2 border-t border-slate-100 pt-4">
            {editing ? (
              <button
                type="button"
                disabled={deleteMutation.isPending || saveMutation.isPending}
                onClick={() => {
                  if (
                    window.confirm(
                      `Hapus kolom "${editing.title}" beserta seluruh nilainya? Nilai akhir siswa akan dihitung ulang.`,
                    )
                  ) {
                    setErrorState(null);
                    deleteMutation.mutate();
                  }
                }}
                className="inline-flex min-h-10 items-center gap-1.5 rounded-xl border border-rose-200 bg-rose-50 px-3.5 py-2 text-xs font-semibold text-rose-700 hover:bg-rose-100 disabled:opacity-50"
              >
                {deleteMutation.isPending ? (
                  <Loader2 className="size-3.5 animate-spin" />
                ) : (
                  <Trash2 className="size-3.5" />
                )}
                Hapus Kolom
              </button>
            ) : (
              <span />
            )}

            <div className="flex items-center gap-2">
              <button
                type="button"
                onClick={onClose}
                className="min-h-10 rounded-xl border border-slate-200 px-4 py-2 text-xs font-semibold text-slate-700 hover:bg-slate-50"
              >
                Batal
              </button>
              <button
                type="submit"
                disabled={saveMutation.isPending || deleteMutation.isPending || !title.trim()}
                className="inline-flex min-h-10 items-center gap-2 rounded-xl bg-[#C2410C] px-4 py-2 text-xs font-semibold text-white hover:bg-[#9A3412] disabled:opacity-50"
              >
                {saveMutation.isPending && <Loader2 className="size-3.5 animate-spin" />}
                {editing ? "Simpan Perubahan" : "Tambah Kolom"}
              </button>
            </div>
          </div>
        </form>
      </div>
    </div>
  );
}

// --- 2. Sync LMS Assignments Modal ---

type SyncLmsModalProps = {
  taId: string;
  students: GradebookStudentRow[];
  onClose: () => void;
  onSynced: () => void;
};

export function SyncLmsModal({ taId, students, onClose, onSynced }: SyncLmsModalProps) {
  const { showToast } = useToast();
  const [overwriteManual, setOverwriteManual] = useState(false);
  const [result, setResult] = useState<SyncLMSResponse | null>(null);
  const [errorState, setErrorState] = useState<LockedAlertState | null>(null);

  const syncMutation = useMutation({
    mutationFn: async () => {
      const payload: SyncLMSPayload = {
        overwrite_manual: overwriteManual,
        strict: false,
      };
      return (
        await api.post<SyncLMSResponse>(
          `/gradebook/classrooms/${encodeURIComponent(taId)}/sync-lms`,
          payload,
        )
      ).data;
    },
    onSuccess: (res) => {
      setResult(res);
      setErrorState(null);
      showToast(
        res.locked_count > 0
          ? `${res.synced_count} nilai tugas disinkronkan (${res.locked_count} siswa terkunci dilewati).`
          : `${res.synced_count} nilai tugas dari ${res.synced_columns} kolom berhasil disinkronkan.`,
        res.locked_count > 0 ? "warning" : "success",
      );
      onSynced();
    },
    onError: (err) => {
      const status = getApiErrorStatus(err);
      const data = getApiErrorData(err);
      const msg = getApiErrorMessage(err, "Gagal menarik nilai tugas LMS.");
      setErrorState({
        message: msg,
        isLocked: status === 423,
        lockedCount: typeof data?.locked_count === "number" ? data.locked_count : undefined,
        lockedStudentIds: Array.isArray(data?.locked_student_ids)
          ? (data.locked_student_ids as string[])
          : undefined,
      });
      showToast(msg, status === 423 ? "warning" : "error");
    },
  });

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/45 p-4 backdrop-blur-xs"
      role="dialog"
      aria-modal="true"
      aria-labelledby="sync-lms-title"
    >
      <div className="w-full max-w-lg rounded-2xl border border-slate-200 bg-white shadow-xl">
        <div className="flex items-center justify-between border-b border-slate-200 px-5 py-4">
          <div className="flex items-center gap-2.5">
            <span className="inline-flex size-9 items-center justify-center rounded-xl border border-sky-200 bg-sky-50 text-sky-700">
              <ClipboardCheck className="size-4" />
            </span>
            <div>
              <h3 id="sync-lms-title" className="text-base font-bold text-slate-900">
                Tarik Nilai Tugas (LMS)
              </h3>
              <p className="text-xs text-slate-500">
                Sinkronkan tugas berstatus Dinilai ke kolom Buku Nilai secara idempoten.
              </p>
            </div>
          </div>
          <button
            type="button"
            onClick={onClose}
            aria-label="Tutup dialog tarik nilai tugas"
            className="inline-flex size-8 items-center justify-center rounded-lg text-slate-500 hover:bg-slate-100"
          >
            <X className="size-4" />
          </button>
        </div>

        <div className="space-y-4 p-5">
          <p className="text-xs leading-relaxed text-slate-600">
            Setiap tugas LMS yang sudah memiliki penilaian akan otomatis dipetakan ke komponen{" "}
            <strong className="text-slate-900">Formatif</strong> atau{" "}
            <strong className="text-slate-900">Sumatif</strong> sesuai kategori tugas dan TP yang
            dipilih. Siswa yang rapornya sudah final otomatis dilindungi.
          </p>

          <label className="flex cursor-pointer items-start gap-2.5 rounded-xl border border-slate-200 bg-slate-50/80 p-3.5 text-xs">
            <input
              type="checkbox"
              checked={overwriteManual}
              onChange={(e) => setOverwriteManual(e.target.checked)}
              className="mt-0.5 size-4 accent-[#C2410C]"
            />
            <div>
              <p className="font-semibold text-slate-900">
                Timpa nilai yang sudah diubah manual di Buku Nilai
              </p>
              <p className="mt-0.5 text-slate-500">
                Jika tidak dicentang, penyesuaian manual guru di grid Buku Nilai tetap dipertahankan.
              </p>
            </div>
          </label>

          {errorState && (
            <div
              className={`space-y-1.5 rounded-xl border px-3.5 py-2.5 text-xs ${
                errorState.isLocked
                  ? "border-amber-200 bg-amber-50 text-amber-900"
                  : "border-rose-200 bg-rose-50 text-rose-800"
              }`}
            >
              <div className="flex items-start gap-2">
                {errorState.isLocked ? (
                  <LockKeyhole className="mt-0.5 size-4 shrink-0 text-amber-700" />
                ) : (
                  <AlertTriangle className="mt-0.5 size-4 shrink-0 text-rose-600" />
                )}
                <span className="font-semibold">{errorState.message}</span>
              </div>
              {errorState.lockedCount ? (
                <p className="pl-6 tabular-nums">
                  Terkunci: {errorState.lockedCount} siswa (
                  {resolveLockedStudentNames(errorState.lockedStudentIds, students)
                    .slice(0, 6)
                    .join(", ")}
                  )
                </p>
              ) : null}
            </div>
          )}

          {result && (
            <div className="space-y-2.5 rounded-xl border border-emerald-200 bg-emerald-50/70 p-4 text-xs">
              <div className="flex items-center gap-1.5 font-bold text-emerald-900">
                <CheckCircle2 className="size-4 text-emerald-700" />
                Sinkronisasi Tugas LMS Selesai
              </div>
              <div className="grid grid-cols-3 gap-2 tabular-nums">
                <div className="rounded-lg border border-emerald-200/80 bg-white px-2.5 py-2">
                  <p className="text-[11px] text-slate-500">Kolom Tugas</p>
                  <p className="text-base font-bold text-slate-900">{result.synced_columns}</p>
                </div>
                <div className="rounded-lg border border-emerald-200/80 bg-white px-2.5 py-2">
                  <p className="text-[11px] text-slate-500">Nilai Ditarik</p>
                  <p className="text-base font-bold text-emerald-800">{result.synced_count}</p>
                </div>
                <div className="rounded-lg border border-emerald-200/80 bg-white px-2.5 py-2">
                  <p className="text-[11px] text-slate-500">Manual Dijaga</p>
                  <p className="text-base font-bold text-slate-700">
                    {result.skipped_manual_count}
                  </p>
                </div>
              </div>
              <LockedNoticeBox
                lockedCount={result.locked_count}
                lockedIds={result.locked_student_ids}
                students={students}
              />
            </div>
          )}

          <div className="flex justify-end gap-2 border-t border-slate-100 pt-3">
            <button
              type="button"
              onClick={onClose}
              className="min-h-10 rounded-xl border border-slate-200 px-4 py-2 text-xs font-semibold text-slate-700 hover:bg-slate-50"
            >
              Tutup
            </button>
            <button
              type="button"
              disabled={syncMutation.isPending}
              onClick={() => {
                setErrorState(null);
                syncMutation.mutate();
              }}
              className="inline-flex min-h-10 items-center gap-2 rounded-xl bg-[#C2410C] px-4 py-2 text-xs font-semibold text-white hover:bg-[#9A3412] disabled:opacity-50"
            >
              {syncMutation.isPending ? (
                <Loader2 className="size-3.5 animate-spin" />
              ) : (
                <RefreshCw className="size-3.5" />
              )}
              Jalankan Tarik Nilai Tugas
            </button>
          </div>
        </div>
      </div>
    </div>
  );
}

// --- 3. Sync CBT Exams Modal ---

type SyncCbtModalProps = {
  taId: string;
  students: GradebookStudentRow[];
  onClose: () => void;
  onSynced: () => void;
};

export function SyncCbtModal({ taId, students, onClose, onSynced }: SyncCbtModalProps) {
  const { showToast } = useToast();
  const [policy, setPolicy] = useState<GradebookCBTSyncPolicy>("highest");
  const [overwriteManual, setOverwriteManual] = useState(false);
  const [result, setResult] = useState<SyncCBTResponse | null>(null);
  const [errorState, setErrorState] = useState<LockedAlertState | null>(null);

  const syncMutation = useMutation({
    mutationFn: async () => {
      const payload: SyncCBTPayload = {
        policy,
        overwrite_manual: overwriteManual,
        strict: false,
      };
      return (
        await api.post<SyncCBTResponse>(
          `/gradebook/classrooms/${encodeURIComponent(taId)}/sync-cbt`,
          payload,
        )
      ).data;
    },
    onSuccess: (res) => {
      setResult(res);
      setErrorState(null);
      showToast(
        res.locked_count > 0
          ? `${res.synced_count} nilai CBT disinkronkan (${res.locked_count} siswa terkunci dilewati).`
          : `${res.synced_count} nilai CBT dari ${res.synced_columns} ujian berhasil disinkronkan.`,
        res.locked_count > 0 ? "warning" : "success",
      );
      onSynced();
    },
    onError: (err) => {
      const status = getApiErrorStatus(err);
      const data = getApiErrorData(err);
      const msg = getApiErrorMessage(err, "Gagal menarik nilai CBT.");
      setErrorState({
        message: msg,
        isLocked: status === 423,
        lockedCount: typeof data?.locked_count === "number" ? data.locked_count : undefined,
        lockedStudentIds: Array.isArray(data?.locked_student_ids)
          ? (data.locked_student_ids as string[])
          : undefined,
      });
      showToast(msg, status === 423 ? "warning" : "error");
    },
  });

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/45 p-4 backdrop-blur-xs"
      role="dialog"
      aria-modal="true"
      aria-labelledby="sync-cbt-title"
    >
      <div className="w-full max-w-lg rounded-2xl border border-slate-200 bg-white shadow-xl">
        <div className="flex items-center justify-between border-b border-slate-200 px-5 py-4">
          <div className="flex items-center gap-2.5">
            <span className="inline-flex size-9 items-center justify-center rounded-xl border border-indigo-200 bg-indigo-50 text-indigo-700">
              <FileCheck2 className="size-4" />
            </span>
            <div>
              <h3 id="sync-cbt-title" className="text-base font-bold text-slate-900">
                Tarik Nilai Kuis / CBT
              </h3>
              <p className="text-xs text-slate-500">
                Menyapu percobaan kedaluwarsa terlebih dahulu lalu menyinkronkan skor CBT.
              </p>
            </div>
          </div>
          <button
            type="button"
            onClick={onClose}
            aria-label="Tutup dialog tarik nilai CBT"
            className="inline-flex size-8 items-center justify-center rounded-lg text-slate-500 hover:bg-slate-100"
          >
            <X className="size-4" />
          </button>
        </div>

        <div className="space-y-4 p-5">
          <div>
            <p className="mb-2 text-xs font-semibold text-slate-700">
              Aturan Pemilihan Percobaan (Multi-Attempt)
            </p>
            <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
              <button
                type="button"
                onClick={() => setPolicy("highest")}
                className={`rounded-xl border p-3 text-left transition ${
                  policy === "highest"
                    ? "border-indigo-600 bg-indigo-50 text-indigo-950"
                    : "border-slate-200 bg-white text-slate-700 hover:bg-slate-50"
                }`}
              >
                <p className="text-xs font-bold">Nilai Tertinggi</p>
                <p className="mt-0.5 text-[11px] text-slate-600">
                  Ambil skor terbaik dari seluruh percobaan siswa.
                </p>
              </button>
              <button
                type="button"
                onClick={() => setPolicy("latest")}
                className={`rounded-xl border p-3 text-left transition ${
                  policy === "latest"
                    ? "border-indigo-600 bg-indigo-50 text-indigo-950"
                    : "border-slate-200 bg-white text-slate-700 hover:bg-slate-50"
                }`}
              >
                <p className="text-xs font-bold">Percobaan Terakhir</p>
                <p className="mt-0.5 text-[11px] text-slate-600">
                  Ambil skor dari percobaan terbaru yang dikumpulkan.
                </p>
              </button>
            </div>
          </div>

          <label className="flex cursor-pointer items-start gap-2.5 rounded-xl border border-slate-200 bg-slate-50/80 p-3.5 text-xs">
            <input
              type="checkbox"
              checked={overwriteManual}
              onChange={(e) => setOverwriteManual(e.target.checked)}
              className="mt-0.5 size-4 accent-[#C2410C]"
            />
            <div>
              <p className="font-semibold text-slate-900">
                Timpa nilai yang sudah diubah manual di Buku Nilai
              </p>
              <p className="mt-0.5 text-slate-500">
                Pertahankan penyesuaian manual guru jika opsi ini dibiarkan nonaktif.
              </p>
            </div>
          </label>

          {errorState && (
            <div
              className={`space-y-1.5 rounded-xl border px-3.5 py-2.5 text-xs ${
                errorState.isLocked
                  ? "border-amber-200 bg-amber-50 text-amber-900"
                  : "border-rose-200 bg-rose-50 text-rose-800"
              }`}
            >
              <div className="flex items-start gap-2">
                {errorState.isLocked ? (
                  <LockKeyhole className="mt-0.5 size-4 shrink-0 text-amber-700" />
                ) : (
                  <AlertTriangle className="mt-0.5 size-4 shrink-0 text-rose-600" />
                )}
                <span className="font-semibold">{errorState.message}</span>
              </div>
              {errorState.lockedCount ? (
                <p className="pl-6 tabular-nums">
                  Terkunci: {errorState.lockedCount} siswa (
                  {resolveLockedStudentNames(errorState.lockedStudentIds, students)
                    .slice(0, 6)
                    .join(", ")}
                  )
                </p>
              ) : null}
            </div>
          )}

          {result && (
            <div className="space-y-2.5 rounded-xl border border-emerald-200 bg-emerald-50/70 p-4 text-xs">
              <div className="flex items-center gap-1.5 font-bold text-emerald-900">
                <CheckCircle2 className="size-4 text-emerald-700" />
                Sinkronisasi CBT Selesai ({result.policy === "latest" ? "Terakhir" : "Tertinggi"})
              </div>
              <div className="grid grid-cols-2 gap-2 sm:grid-cols-4 tabular-nums">
                <div className="rounded-lg border border-emerald-200/80 bg-white px-2.5 py-2">
                  <p className="text-[11px] text-slate-500">Ujian CBT</p>
                  <p className="text-base font-bold text-slate-900">{result.synced_columns}</p>
                </div>
                <div className="rounded-lg border border-emerald-200/80 bg-white px-2.5 py-2">
                  <p className="text-[11px] text-slate-500">Nilai Ditarik</p>
                  <p className="text-base font-bold text-emerald-800">{result.synced_count}</p>
                </div>
                <div className="rounded-lg border border-emerald-200/80 bg-white px-2.5 py-2">
                  <p className="text-[11px] text-slate-500">Auto-Submit</p>
                  <p className="text-base font-bold text-indigo-700">
                    {result.swept_attempts_count}
                  </p>
                </div>
                <div className="rounded-lg border border-emerald-200/80 bg-white px-2.5 py-2">
                  <p className="text-[11px] text-slate-500">Manual Dijaga</p>
                  <p className="text-base font-bold text-slate-700">
                    {result.skipped_manual_count}
                  </p>
                </div>
              </div>
              <LockedNoticeBox
                lockedCount={result.locked_count}
                lockedIds={result.locked_student_ids}
                students={students}
              />
            </div>
          )}

          <div className="flex justify-end gap-2 border-t border-slate-100 pt-3">
            <button
              type="button"
              onClick={onClose}
              className="min-h-10 rounded-xl border border-slate-200 px-4 py-2 text-xs font-semibold text-slate-700 hover:bg-slate-50"
            >
              Tutup
            </button>
            <button
              type="button"
              disabled={syncMutation.isPending}
              onClick={() => {
                setErrorState(null);
                syncMutation.mutate();
              }}
              className="inline-flex min-h-10 items-center gap-2 rounded-xl bg-indigo-600 px-4 py-2 text-xs font-semibold text-white hover:bg-indigo-700 disabled:opacity-50"
            >
              {syncMutation.isPending ? (
                <Loader2 className="size-3.5 animate-spin" />
              ) : (
                <RefreshCw className="size-3.5" />
              )}
              Jalankan Tarik Nilai CBT
            </button>
          </div>
        </div>
      </div>
    </div>
  );
}

// --- 4. Generate Competency Descriptions Modal ---

type GenerateDescriptionsModalProps = {
  taId: string;
  students: GradebookStudentRow[];
  onClose: () => void;
  onGenerated: () => void;
};

export function GenerateDescriptionsModal({
  taId,
  students,
  onClose,
  onGenerated,
}: GenerateDescriptionsModalProps) {
  const { showToast } = useToast();
  const [useAi, setUseAi] = useState(false);
  const [overwriteManual, setOverwriteManual] = useState(false);
  const [result, setResult] = useState<GenerateDescriptionsResponse | null>(null);
  const [errorState, setErrorState] = useState<LockedAlertState | null>(null);

  const generateMutation = useMutation({
    mutationFn: async () => {
      const payload: GenerateDescriptionsPayload = {
        use_ai: useAi,
        overwrite_manual: overwriteManual,
        strict: false,
      };
      return (
        await api.post<GenerateDescriptionsResponse>(
          `/gradebook/classrooms/${encodeURIComponent(taId)}/descriptions/generate`,
          payload,
        )
      ).data;
    },
    onSuccess: (res) => {
      setResult(res);
      setErrorState(null);
      showToast(
        res.locked_count > 0
          ? `${res.generated_count} deskripsi capaian dibuat (${res.locked_count} siswa terkunci dilewati).`
          : `${res.generated_count} deskripsi capaian kompetensi berhasil disusun.`,
        res.locked_count > 0 ? "warning" : "success",
      );
      onGenerated();
    },
    onError: (err) => {
      const status = getApiErrorStatus(err);
      const data = getApiErrorData(err);
      const msg = getApiErrorMessage(err, "Gagal membuat deskripsi capaian kompetensi.");
      setErrorState({
        message: msg,
        isLocked: status === 423,
        lockedCount: typeof data?.locked_count === "number" ? data.locked_count : undefined,
        lockedStudentIds: Array.isArray(data?.locked_student_ids)
          ? (data.locked_student_ids as string[])
          : undefined,
      });
      showToast(msg, status === 423 ? "warning" : "error");
    },
  });

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/45 p-4 backdrop-blur-xs"
      role="dialog"
      aria-modal="true"
      aria-labelledby="gen-desc-title"
    >
      <div className="w-full max-w-lg rounded-2xl border border-slate-200 bg-white shadow-xl">
        <div className="flex items-center justify-between border-b border-slate-200 px-5 py-4">
          <div className="flex items-center gap-2.5">
            <span className="inline-flex size-9 items-center justify-center rounded-xl border border-emerald-200 bg-emerald-50 text-emerald-700">
              <FileText className="size-4" />
            </span>
            <div>
              <h3 id="gen-desc-title" className="text-base font-bold text-slate-900">
                Generate Deskripsi Capaian Kompetensi
              </h3>
              <p className="text-xs text-slate-500">
                Otomatis menyusun deskripsi dari TP tertinggi dan TP yang perlu pendampingan.
              </p>
            </div>
          </div>
          <button
            type="button"
            onClick={onClose}
            aria-label="Tutup dialog generate deskripsi"
            className="inline-flex size-8 items-center justify-center rounded-lg text-slate-500 hover:bg-slate-100"
          >
            <X className="size-4" />
          </button>
        </div>

        <div className="space-y-4 p-5">
          <div>
            <p className="mb-2 text-xs font-semibold text-slate-700">Metode Penyusunan</p>
            <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
              <button
                type="button"
                onClick={() => setUseAi(false)}
                className={`rounded-xl border p-3 text-left transition ${
                  !useAi
                    ? "border-[#C2410C] bg-[#FFF3EB] text-[#7C2D12]"
                    : "border-slate-200 bg-white text-slate-700 hover:bg-slate-50"
                }`}
              >
                <p className="text-xs font-bold">Template Deterministik</p>
                <p className="mt-0.5 text-[11px] text-slate-600">
                  Cepat, konsisten, sesuai kaidah bahasa rapor Kurikulum Merdeka.
                </p>
              </button>
              <button
                type="button"
                onClick={() => setUseAi(true)}
                className={`rounded-xl border p-3 text-left transition ${
                  useAi
                    ? "border-indigo-600 bg-indigo-50 text-indigo-950"
                    : "border-slate-200 bg-white text-slate-700 hover:bg-slate-50"
                }`}
              >
                <div className="flex items-center gap-1.5 text-xs font-bold">
                  <Bot className="size-3.5 text-indigo-600" />
                  <span>AI Copilot (Opsional)</span>
                </div>
                <p className="mt-0.5 text-[11px] text-slate-600">
                  Menyusun kalimat pedagogis natural; otomatis fallback ke template jika nonaktif.
                </p>
              </button>
            </div>
          </div>

          {useAi && (
            <div className="flex items-start gap-2 rounded-xl border border-indigo-200 bg-indigo-50/70 px-3.5 py-2.5 text-xs text-indigo-950">
              <ShieldCheck className="mt-0.5 size-4 shrink-0 text-indigo-700" />
              <span>
                <strong>Perlindungan Privasi UU PDP:</strong> Nama, NIS, dan identitas siswa
                disamarkan menjadi <code className="rounded bg-white px-1 py-0.5 font-mono text-[11px]">[NAMA_SISWA]</code>{" "}
                sebelum diproses oleh model AI.
              </span>
            </div>
          )}

          <label className="flex cursor-pointer items-start gap-2.5 rounded-xl border border-slate-200 bg-slate-50/80 p-3.5 text-xs">
            <input
              type="checkbox"
              checked={overwriteManual}
              onChange={(e) => setOverwriteManual(e.target.checked)}
              className="mt-0.5 size-4 accent-[#C2410C]"
            />
            <div>
              <p className="font-semibold text-slate-900">
                Timpa deskripsi yang sudah diedit manual guru
              </p>
              <p className="mt-0.5 text-slate-500">
                Jika dibiarkan tidak dicentang, hasil suntingan manual guru pada siswa tidak akan
                tertimpa (hanya memperbarui referensi default).
              </p>
            </div>
          </label>

          {errorState && (
            <div
              className={`space-y-1.5 rounded-xl border px-3.5 py-2.5 text-xs ${
                errorState.isLocked
                  ? "border-amber-200 bg-amber-50 text-amber-900"
                  : "border-rose-200 bg-rose-50 text-rose-800"
              }`}
            >
              <div className="flex items-start gap-2">
                {errorState.isLocked ? (
                  <LockKeyhole className="mt-0.5 size-4 shrink-0 text-amber-700" />
                ) : (
                  <AlertTriangle className="mt-0.5 size-4 shrink-0 text-rose-600" />
                )}
                <span className="font-semibold">{errorState.message}</span>
              </div>
              {errorState.lockedCount ? (
                <p className="pl-6 tabular-nums">
                  Terkunci: {errorState.lockedCount} siswa (
                  {resolveLockedStudentNames(errorState.lockedStudentIds, students)
                    .slice(0, 6)
                    .join(", ")}
                  )
                </p>
              ) : null}
            </div>
          )}

          {result && (
            <div className="space-y-2.5 rounded-xl border border-emerald-200 bg-emerald-50/70 p-4 text-xs">
              <div className="flex items-center gap-1.5 font-bold text-emerald-900">
                <CheckCircle2 className="size-4 text-emerald-700" />
                Penyusunan Deskripsi Selesai
              </div>
              <div className="grid grid-cols-3 gap-2 tabular-nums">
                <div className="rounded-lg border border-emerald-200/80 bg-white px-2.5 py-2">
                  <p className="text-[11px] text-slate-500">Berhasil Disusun</p>
                  <p className="text-base font-bold text-emerald-800">{result.generated_count}</p>
                </div>
                <div className="rounded-lg border border-emerald-200/80 bg-white px-2.5 py-2">
                  <p className="text-[11px] text-slate-500">AI-Assisted</p>
                  <p className="text-base font-bold text-indigo-700">{result.ai_assisted_count}</p>
                </div>
                <div className="rounded-lg border border-emerald-200/80 bg-white px-2.5 py-2">
                  <p className="text-[11px] text-slate-500">Manual Dijaga</p>
                  <p className="text-base font-bold text-slate-700">
                    {result.skipped_manual_count}
                  </p>
                </div>
              </div>
              <LockedNoticeBox
                lockedCount={result.locked_count}
                lockedIds={result.locked_student_ids}
                students={students}
              />
            </div>
          )}

          <div className="flex justify-end gap-2 border-t border-slate-100 pt-3">
            <button
              type="button"
              onClick={onClose}
              className="min-h-10 rounded-xl border border-slate-200 px-4 py-2 text-xs font-semibold text-slate-700 hover:bg-slate-50"
            >
              Tutup
            </button>
            <button
              type="button"
              disabled={generateMutation.isPending}
              onClick={() => {
                setErrorState(null);
                generateMutation.mutate();
              }}
              className="inline-flex min-h-10 items-center gap-2 rounded-xl bg-[#C2410C] px-4 py-2 text-xs font-semibold text-white hover:bg-[#9A3412] disabled:opacity-50"
            >
              {generateMutation.isPending ? (
                <Loader2 className="size-3.5 animate-spin" />
              ) : (
                <FileText className="size-3.5" />
              )}
              Generate Deskripsi
            </button>
          </div>
        </div>
      </div>
    </div>
  );
}
