"use client";

import { useEffect, useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  AlertTriangle,
  Award,
  CheckCircle2,
  Loader2,
  Lock,
  Plus,
  Save,
  Trash2,
} from "lucide-react";
import { api } from "@/lib/api/client";
import { auth } from "@/lib/auth";
import { useSchool } from "@/context/school-context";
import { getErrorMessage, isLockedError } from "@/components/ui/form-field";
import { useToast } from "@/components/ui/toast-provider";
import type {
  BulkUpsertExtracurricularsPayload,
  EkskulPredicate,
  ExtracurricularActivityInput,
  StudentExtracurricular,
} from "@/types/eraport_v2";
import { EKSKUL_PREDICATES } from "@/types/eraport_v2";
import type { WorkspaceStudentItem } from "./p5-workspace";

type ExtracurricularsWorkspaceProps = {
  classId: string;
  className: string;
  academicYear: string;
  semester: number;
  students: readonly WorkspaceStudentItem[];
  canEdit: boolean;
  lockedStudentIds?: ReadonlySet<string>;
};

type StudentEkskulDraft = {
  activities: ExtracurricularActivityInput[];
  dirty: boolean;
};

const COMMON_EKSKUL_SUGGESTIONS: readonly string[] = [
  "Pramuka",
  "PMR (Palang Merah Remaja)",
  "Paskibra",
  "Futsal",
  "Bola Basket",
  "Bulu Tangkis",
  "Paduan Suara",
  "KIR (Karya Ilmiah Remaja)",
  "Robotika & Coding",
  "Rohis / Kerohanian",
  "Seni Tari",
  "Silat / Bela Diri",
] as const;

export function ExtracurricularsWorkspace({
  classId,
  className,
  academicYear,
  semester,
  students,
  canEdit,
  lockedStudentIds,
}: ExtracurricularsWorkspaceProps) {
  const { selectedSchoolId } = useSchool();
  const { showToast } = useToast();
  const queryClient = useQueryClient();
  const isSuperAdmin = auth.getRole() === "super_admin";

  const [drafts, setDrafts] = useState<Record<string, StudentEkskulDraft>>({});
  const [serverLocked, setServerLocked] = useState(false);

  const ekskulQuery = useQuery({
    queryKey: ["student-extracurriculars", classId, academicYear, semester, selectedSchoolId ?? ""],
    enabled: Boolean(classId && academicYear && semester),
    queryFn: async () => {
      const res = await api.get<{ data: StudentExtracurricular[] }>("/reports/extracurriculars", {
        params: {
          class_id: classId,
          academic_year: academicYear,
          semester,
          ...(isSuperAdmin && selectedSchoolId ? { school_id: selectedSchoolId } : {}),
        },
      });
      return res.data.data ?? [];
    },
  });

  useEffect(() => {
    setServerLocked(false);
  }, [classId, academicYear, semester]);

  useEffect(() => {
    const rows = ekskulQuery.data ?? [];
    const grouped = new Map<string, ExtracurricularActivityInput[]>();
    for (const row of rows) {
      const list = grouped.get(row.student_id) ?? [];
      list.push({
        activity_name: row.activity_name,
        predicate: EKSKUL_PREDICATES.includes(row.predicate) ? row.predicate : "Baik",
        description: row.description ?? "",
        sort_order: row.sort_order,
      });
      grouped.set(row.student_id, list);
    }

    const next: Record<string, StudentEkskulDraft> = {};
    for (const st of students) {
      next[st.id] = {
        activities: grouped.get(st.id) ?? [],
        dirty: false,
      };
    }
    setDrafts(next);
  }, [ekskulQuery.data, students]);

  const dirtyStudentIds = useMemo(
    () =>
      Object.entries(drafts)
        .filter(([, value]) => value.dirty)
        .map(([studentId]) => studentId),
    [drafts],
  );

  const saveMutation = useMutation({
    mutationFn: async (targetStudentIds: string[]) => {
      const items: BulkUpsertExtracurricularsPayload["items"] = [];
      for (const sid of targetStudentIds) {
        if (lockedStudentIds?.has(sid)) continue;
        const draft = drafts[sid];
        if (!draft) continue;
        const cleanActivities: ExtracurricularActivityInput[] = [];
        for (let idx = 0; idx < draft.activities.length; idx++) {
          const act = draft.activities[idx];
          const name = act.activity_name.trim();
          if (!name) {
            throw new Error("Nama kegiatan ekstrakurikuler tidak boleh kosong. Hapus baris kosong terlebih dahulu.");
          }
          cleanActivities.push({
            activity_name: name,
            predicate: act.predicate,
            description: act.description.trim(),
            sort_order: idx + 1,
          });
        }
        items.push({
          student_id: sid,
          activities: cleanActivities,
        });
      }

      if (items.length === 0) {
        throw new Error("Tidak ada perubahan ekstrakurikuler yang dapat disimpan.");
      }

      const payload: BulkUpsertExtracurricularsPayload = auth.stripSchoolId({
        ...(isSuperAdmin && selectedSchoolId ? { school_id: selectedSchoolId } : {}),
        class_id: classId,
        academic_year: academicYear,
        semester,
        items,
      });

      const res = await api.put<{ saved_count: number }>("/reports/extracurriculars/bulk", payload);
      return res.data;
    },
    onSuccess: (_res, targetStudentIds) => {
      const savedSet = new Set(targetStudentIds);
      setDrafts((prev) => {
        const next: Record<string, StudentEkskulDraft> = {};
        for (const [k, v] of Object.entries(prev)) {
          next[k] = savedSet.has(k) ? { ...v, dirty: false } : v;
        }
        return next;
      });
      void queryClient.invalidateQueries({
        queryKey: ["student-extracurriculars", classId, academicYear, semester],
      });
      showToast("Data ekstrakurikuler berhasil disimpan.", "success");
    },
    onError: (err: unknown) => {
      if (isLockedError(err)) setServerLocked(true);
      showToast(getErrorMessage(err, "Gagal menyimpan data ekstrakurikuler."), "error");
    },
  });

  const addActivity = (studentId: string) => {
    setDrafts((prev) => {
      const cur = prev[studentId] ?? { activities: [], dirty: false };
      return {
        ...prev,
        [studentId]: {
          activities: [
            ...cur.activities,
            {
              activity_name: "",
              predicate: "Baik",
              description: "",
              sort_order: cur.activities.length + 1,
            },
          ],
          dirty: true,
        },
      };
    });
  };

  const updateActivity = (
    studentId: string,
    index: number,
    patch: Partial<ExtracurricularActivityInput>,
  ) => {
    setDrafts((prev) => {
      const cur = prev[studentId] ?? { activities: [], dirty: false };
      return {
        ...prev,
        [studentId]: {
          activities: cur.activities.map((item, i) => (i === index ? { ...item, ...patch } : item)),
          dirty: true,
        },
      };
    });
  };

  const removeActivity = (studentId: string, index: number) => {
    setDrafts((prev) => {
      const cur = prev[studentId] ?? { activities: [], dirty: false };
      return {
        ...prev,
        [studentId]: {
          activities: cur.activities.filter((_, i) => i !== index),
          dirty: true,
        },
      };
    });
  };

  return (
    <div className="space-y-4">
      <datalist id="ekskul-activity-presets">
        {COMMON_EKSKUL_SUGGESTIONS.map((s) => (
          <option key={s} value={s} />
        ))}
      </datalist>

      {/* Header */}
      <div className="flex flex-col gap-3 rounded-2xl border border-[#E7DFD3] bg-white p-4 shadow-xs sm:flex-row sm:items-center sm:justify-between sm:p-5">
        <div>
          <div className="flex items-center gap-2">
            <Award className="size-4 text-[#C2410C]" />
            <h2 className="font-display text-lg font-bold text-[#1C1917]">Ekstrakurikuler Peserta Didik</h2>
          </div>
          <p className="mt-0.5 text-xs text-[#57534E]">
            Kelas <strong className="text-[#1C1917]">{className}</strong> · Tahun Ajaran{" "}
            <span className="font-mono tabular-nums">{academicYear}</span> · Semester {semester}.
            Setiap peserta didik dapat mengikuti lebih dari satu kegiatan ekstrakurikuler.
          </p>
        </div>

        {canEdit && (
          <button
            type="button"
            disabled={saveMutation.isPending || dirtyStudentIds.length === 0}
            onClick={() => saveMutation.mutate(dirtyStudentIds)}
            className="inline-flex min-h-10 shrink-0 items-center justify-center gap-2 rounded-xl bg-[#C2410C] px-4 py-2 text-xs font-semibold text-white shadow-xs transition hover:bg-[#9A3412] disabled:cursor-not-allowed disabled:opacity-50"
          >
            {saveMutation.isPending ? <Loader2 className="size-4 animate-spin" /> : <Save className="size-4" />}
            Simpan Semua Perubahan ({dirtyStudentIds.length})
          </button>
        )}
      </div>

      {serverLocked && (
        <div className="flex items-start gap-2.5 rounded-2xl border border-[#FDBA74] bg-[#FFF3EB] px-4 py-3 text-xs text-[#9A3412]">
          <Lock className="mt-0.5 size-4 shrink-0" />
          <span>
            <strong>Rapor telah difinalisasi (423 Locked).</strong> Data ekstrakurikuler untuk siswa yang sudah difinalisasi tidak dapat diubah sampai admin membuka kunci rapor.
          </span>
        </div>
      )}

      {ekskulQuery.isPending ? (
        <div className="space-y-3">
          {Array.from({ length: 4 }).map((_, i) => (
            <div key={i} className="h-24 animate-pulse rounded-2xl border border-[#E7DFD3] bg-white" />
          ))}
        </div>
      ) : ekskulQuery.isError ? (
        <div className="flex items-center gap-2 rounded-2xl border border-rose-200 bg-rose-50 p-4 text-xs text-rose-700">
          <AlertTriangle className="size-4 shrink-0" />
          <span>{getErrorMessage(ekskulQuery.error, "Gagal memuat data ekstrakurikuler.")}</span>
        </div>
      ) : students.length === 0 ? (
        <div className="rounded-2xl border border-[#E7DFD3] bg-white p-8 text-center text-sm text-[#57534E]">
          Belum ada siswa aktif terdaftar di kelas ini pada semester ini.
        </div>
      ) : (
        <div className="space-y-3">
          {students.map((st, idx) => {
            const draft = drafts[st.id] ?? { activities: [], dirty: false };
            const isLocked = serverLocked || Boolean(lockedStudentIds?.has(st.id));
            const disabled = !canEdit || isLocked || saveMutation.isPending;

            return (
              <div
                key={st.id}
                className={`rounded-2xl border bg-white p-4 shadow-xs transition ${
                  draft.dirty && !isLocked ? "border-[#FDBA74]" : "border-[#E7DFD3]"
                }`}
              >
                <div className="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
                  <div className="flex items-center gap-2.5">
                    <span className="inline-flex size-7 shrink-0 items-center justify-center rounded-full bg-[#FAF7F2] font-mono text-xs font-bold text-[#57534E] ring-1 ring-[#E7DFD3] tabular-nums">
                      {idx + 1}
                    </span>
                    <div>
                      <div className="flex flex-wrap items-center gap-2">
                        <span className="text-sm font-semibold text-[#1C1917]">{st.nama}</span>
                        {isLocked && (
                          <span className="inline-flex items-center gap-1 rounded-full bg-[#F4EDE2] px-2 py-0.5 text-[11px] font-semibold text-[#57534E]">
                            <Lock className="size-3" /> Final (423 Locked)
                          </span>
                        )}
                        {draft.dirty && !isLocked && (
                          <span className="inline-flex items-center gap-1 rounded-full bg-[#FFF3EB] px-2 py-0.5 text-[11px] font-semibold text-[#9A3412]">
                            Belum disimpan
                          </span>
                        )}
                        {!draft.dirty && draft.activities.length > 0 && !isLocked && (
                          <span className="inline-flex items-center gap-1 rounded-full bg-[#F0FDF4] px-2 py-0.5 text-[11px] font-semibold text-[#166534]">
                            <CheckCircle2 className="size-3" /> {draft.activities.length} kegiatan
                          </span>
                        )}
                      </div>
                      <p className="font-mono text-[11px] text-[#57534E] tabular-nums">
                        NISN: {st.nisn || "-"}
                      </p>
                    </div>
                  </div>

                  {canEdit && !isLocked && (
                    <div className="flex flex-wrap items-center gap-2">
                      <button
                        type="button"
                        disabled={disabled}
                        onClick={() => addActivity(st.id)}
                        className="inline-flex min-h-9 items-center gap-1.5 rounded-xl border border-[#E7DFD3] bg-[#FAF7F2] px-3 py-1.5 text-xs font-semibold text-[#C2410C] transition hover:border-[#FDBA74] hover:bg-[#FFF3EB]"
                      >
                        <Plus className="size-3.5" /> Tambah Kegiatan
                      </button>
                      {draft.dirty && (
                        <button
                          type="button"
                          disabled={saveMutation.isPending}
                          onClick={() => saveMutation.mutate([st.id])}
                          className="inline-flex min-h-9 items-center gap-1.5 rounded-xl bg-[#C2410C] px-3 py-1.5 text-xs font-semibold text-white transition hover:bg-[#9A3412] disabled:opacity-50"
                        >
                          <Save className="size-3.5" /> Simpan Siswa
                        </button>
                      )}
                    </div>
                  )}
                </div>

                {draft.activities.length === 0 ? (
                  <p className="mt-3 rounded-xl border border-dashed border-[#E7DFD3] bg-[#FAF7F2] px-3.5 py-2.5 text-xs text-[#57534E]">
                    Belum ada kegiatan ekstrakurikuler tercatat untuk semester ini.
                  </p>
                ) : (
                  <div className="mt-3 space-y-2.5">
                    {draft.activities.map((act, actIdx) => (
                      <div
                        key={actIdx}
                        className="grid gap-2.5 rounded-xl border border-[#E7DFD3] bg-[#FAF7F2] p-3 sm:grid-cols-[1.2fr_155px_1.6fr_36px]"
                      >
                        <div>
                          <label className="mb-1 block text-[11px] font-semibold text-[#57534E]">
                            Nama Kegiatan
                          </label>
                          <input
                            list="ekskul-activity-presets"
                            disabled={disabled}
                            value={act.activity_name}
                            onChange={(e) =>
                              updateActivity(st.id, actIdx, { activity_name: e.target.value })
                            }
                            placeholder="Contoh: Pramuka / Futsal"
                            className="w-full rounded-lg border border-[#E7DFD3] bg-white px-2.5 py-1.5 text-xs text-[#1C1917] outline-none focus:border-[#C2410C] focus:ring-2 focus:ring-[#FED7AA] disabled:bg-[#F4EDE2]"
                          />
                        </div>

                        <div>
                          <label className="mb-1 block text-[11px] font-semibold text-[#57534E]">
                            Predikat
                          </label>
                          <select
                            disabled={disabled}
                            value={act.predicate}
                            onChange={(e) =>
                              updateActivity(st.id, actIdx, {
                                predicate: e.target.value as EkskulPredicate,
                              })
                            }
                            className="w-full rounded-lg border border-[#E7DFD3] bg-white px-2.5 py-1.5 text-xs font-medium text-[#1C1917] outline-none focus:border-[#C2410C] focus:ring-2 focus:ring-[#FED7AA] disabled:bg-[#F4EDE2]"
                          >
                            {EKSKUL_PREDICATES.map((p) => (
                              <option key={p} value={p}>
                                {p}
                              </option>
                            ))}
                          </select>
                        </div>

                        <div>
                          <label className="mb-1 block text-[11px] font-semibold text-[#57534E]">
                            Keterangan
                          </label>
                          <input
                            disabled={disabled}
                            value={act.description}
                            onChange={(e) =>
                              updateActivity(st.id, actIdx, { description: e.target.value })
                            }
                            placeholder="Contoh: Aktif berpartisipasi dan menunjukkan kepemimpinan baik"
                            className="w-full rounded-lg border border-[#E7DFD3] bg-white px-2.5 py-1.5 text-xs text-[#1C1917] outline-none focus:border-[#C2410C] focus:ring-2 focus:ring-[#FED7AA] disabled:bg-[#F4EDE2]"
                          />
                        </div>

                        <div className="flex items-end justify-end">
                          {canEdit && !isLocked && (
                            <button
                              type="button"
                              title="Hapus kegiatan"
                              disabled={disabled}
                              onClick={() => removeActivity(st.id, actIdx)}
                              className="inline-flex h-8 w-8 items-center justify-center rounded-lg border border-rose-200 bg-white text-rose-600 transition hover:bg-rose-50"
                            >
                              <Trash2 className="size-3.5" />
                            </button>
                          )}
                        </div>
                      </div>
                    ))}
                  </div>
                )}
              </div>
            );
          })}
        </div>
      )}
    </div>
  );
}
