"use client";

import { useEffect, useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  AlertTriangle,
  CheckCircle2,
  GraduationCap,
  Info,
  Loader2,
  Lock,
  Save,
} from "lucide-react";
import { api } from "@/lib/api/client";
import { auth } from "@/lib/auth";
import { useSchool } from "@/context/school-context";
import { getErrorMessage, isLockedError } from "@/components/ui/form-field";
import { useToast } from "@/components/ui/toast-provider";
import type {
  BulkUpsertPromotionsPayload,
  PromotionDecisionType,
  PromotionItemInput,
  StudentPromotionDecision,
} from "@/types/eraport_v2";
import {
  formatGradeRoman,
  getAllowedPromotionOptions,
  isTerminalGradeLevel,
} from "@/types/eraport_v2";
import type { WorkspaceStudentItem } from "./p5-workspace";

type PromotionsWorkspaceProps = {
  classId: string;
  className: string;
  gradeLevel?: number | null;
  academicYear: string;
  semester: number;
  students: readonly WorkspaceStudentItem[];
  canEdit: boolean;
  lockedStudentIds?: ReadonlySet<string>;
};

type PromotionDraftRow = {
  decision: PromotionDecisionType | "";
  targetGradeLevel: number | null;
  decisionNote: string;
  dirty: boolean;
};

export function PromotionsWorkspace({
  classId,
  className,
  gradeLevel,
  academicYear,
  semester,
  students,
  canEdit,
  lockedStudentIds,
}: PromotionsWorkspaceProps) {
  const { selectedSchoolId } = useSchool();
  const { showToast } = useToast();
  const queryClient = useQueryClient();
  const isSuperAdmin = auth.getRole() === "super_admin";

  const terminalGrade = isTerminalGradeLevel(gradeLevel);
  const allowedOptions = useMemo(() => getAllowedPromotionOptions(gradeLevel), [gradeLevel]);
  const isSemesterGenap = semester === 2;

  const [drafts, setDrafts] = useState<Record<string, PromotionDraftRow>>({});
  const [serverLocked, setServerLocked] = useState(false);

  const promotionsQuery = useQuery({
    queryKey: ["student-promotions", classId, academicYear, semester, selectedSchoolId ?? ""],
    enabled: Boolean(classId && academicYear && semester && isSemesterGenap),
    queryFn: async () => {
      const res = await api.get<{ data: StudentPromotionDecision[] }>("/reports/promotions", {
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
    const rows = promotionsQuery.data ?? [];
    const byStudent = new Map(rows.map((r) => [r.student_id, r]));
    const next: Record<string, PromotionDraftRow> = {};
    for (const st of students) {
      const existing = byStudent.get(st.id);
      next[st.id] = {
        decision: existing?.decision ?? "",
        targetGradeLevel: existing?.target_grade_level ?? null,
        decisionNote: existing?.decision_note ?? "",
        dirty: false,
      };
    }
    setDrafts(next);
  }, [promotionsQuery.data, students]);

  const dirtyStudentIds = useMemo(
    () =>
      Object.entries(drafts)
        .filter(([, row]) => row.dirty && row.decision !== "")
        .map(([studentId]) => studentId),
    [drafts],
  );

  const saveMutation = useMutation({
    mutationFn: async (targetStudentIds: string[]) => {
      const items: PromotionItemInput[] = [];
      for (const sid of targetStudentIds) {
        if (lockedStudentIds?.has(sid)) continue;
        const draft = drafts[sid];
        if (!draft || !draft.decision) continue;
        items.push({
          student_id: sid,
          decision: draft.decision,
          target_grade_level:
            draft.decision === "naik_kelas" || draft.decision === "tinggal_kelas"
              ? draft.targetGradeLevel
              : null,
          decision_note: draft.decisionNote.trim(),
        });
      }
      if (items.length === 0) {
        throw new Error("Pilih keputusan kenaikan/kelulusan terlebih dahulu sebelum menyimpan.");
      }
      const payload: BulkUpsertPromotionsPayload = auth.stripSchoolId({
        ...(isSuperAdmin && selectedSchoolId ? { school_id: selectedSchoolId } : {}),
        class_id: classId,
        academic_year: academicYear,
        semester,
        items,
      });
      const res = await api.put<{ saved_count: number }>("/reports/promotions/bulk", payload);
      return res.data;
    },
    onSuccess: (res, targetStudentIds) => {
      const savedSet = new Set(targetStudentIds);
      setDrafts((prev) => {
        const next: Record<string, PromotionDraftRow> = {};
        for (const [k, v] of Object.entries(prev)) {
          next[k] = savedSet.has(k) ? { ...v, dirty: false } : v;
        }
        return next;
      });
      void queryClient.invalidateQueries({
        queryKey: ["student-promotions", classId, academicYear, semester],
      });
      void queryClient.invalidateQueries({ queryKey: ["reports-checklist", classId] });
      void queryClient.invalidateQueries({ queryKey: ["reports-summary"] });
      showToast(`Keputusan tersimpan untuk ${res?.saved_count ?? 0} siswa.`, "success");
    },
    onError: (err: unknown) => {
      if (isLockedError(err)) setServerLocked(true);
      showToast(getErrorMessage(err, "Gagal menyimpan keputusan kenaikan/kelulusan."), "error");
    },
  });

  const handleDecisionChange = (studentId: string, nextDecision: PromotionDecisionType | "") => {
    setDrafts((prev) => {
      const cur = prev[studentId] ?? { decision: "", targetGradeLevel: null, decisionNote: "", dirty: false };
      let targetGrade: number | null = null;
      if (nextDecision === "naik_kelas" && gradeLevel && gradeLevel < 12) {
        targetGrade = gradeLevel + 1;
      } else if (nextDecision === "tinggal_kelas" && gradeLevel) {
        targetGrade = gradeLevel;
      }
      return {
        ...prev,
        [studentId]: {
          ...cur,
          decision: nextDecision,
          targetGradeLevel: targetGrade,
          dirty: true,
        },
      };
    });
  };

  const applyAllPositive = () => {
    const defaultDecision: PromotionDecisionType = terminalGrade ? "lulus" : "naik_kelas";
    const defaultTarget =
      !terminalGrade && gradeLevel && gradeLevel < 12 ? gradeLevel + 1 : null;
    setDrafts((prev) => {
      const next = { ...prev };
      for (const st of students) {
        if (lockedStudentIds?.has(st.id)) continue;
        const cur = next[st.id] ?? { decision: "", targetGradeLevel: null, decisionNote: "", dirty: false };
        next[st.id] = {
          ...cur,
          decision: defaultDecision,
          targetGradeLevel: defaultTarget,
          dirty: true,
        };
      }
      return next;
    });
  };

  if (!isSemesterGenap) {
    return (
      <div className="rounded-2xl border border-[#FDBA74] bg-[#FFF3EB] p-5 shadow-xs">
        <div className="flex items-start gap-3">
          <div className="flex size-10 shrink-0 items-center justify-center rounded-xl bg-white text-[#C2410C] ring-1 ring-[#FDBA74]">
            <Info className="size-5" />
          </div>
          <div className="space-y-1">
            <h2 className="font-display text-base font-bold text-[#9A3412]">
              Keputusan Kenaikan / Kelulusan Berlaku pada Semester Genap (Semester 2)
            </h2>
            <p className="text-xs leading-relaxed text-[#7C2D12]">
              Saat ini Anda sedang melihat <strong>Semester 1 (Ganjil)</strong> tahun ajaran{" "}
              <span className="font-mono tabular-nums">{academicYear}</span>. Sesuai Panduan Pembelajaran dan Asesmen Kurikulum Merdeka, kolom Keputusan Kenaikan Kelas atau Kelulusan hanya diwajibkan dan dicetak pada rapor Semester 2 (Genap). Pilih <strong>Semester 2 (Genap)</strong> pada bilah filter untuk mengisi keputusan akhir tahun.
            </p>
          </div>
        </div>
      </div>
    );
  }

  return (
    <div className="space-y-4">
      {/* Header */}
      <div className="flex flex-col gap-3 rounded-2xl border border-[#E7DFD3] bg-white p-4 shadow-xs sm:flex-row sm:items-center sm:justify-between sm:p-5">
        <div>
          <div className="flex flex-wrap items-center gap-2">
            <GraduationCap className="size-4 text-[#C2410C]" />
            <h2 className="font-display text-lg font-bold text-[#1C1917]">
              {terminalGrade ? "Keputusan Kelulusan" : "Keputusan Kenaikan Kelas"}
            </h2>
            {gradeLevel ? (
              <span className="inline-flex rounded-full bg-[#FFF3EB] px-2.5 py-0.5 font-mono text-[11px] font-bold text-[#9A3412] ring-1 ring-[#FDBA74]">
                Tingkat {formatGradeRoman(gradeLevel)} {terminalGrade ? "· Tingkat Akhir" : ""}
              </span>
            ) : null}
          </div>
          <p className="mt-0.5 text-xs text-[#57534E]">
            Kelas <strong className="text-[#1C1917]">{className}</strong> · Tahun Ajaran{" "}
            <span className="font-mono tabular-nums">{academicYear}</span> · Semester 2 (Genap).
            {terminalGrade
              ? " Tingkat akhir (6/9/12) menggunakan keputusan Lulus / Tidak Lulus."
              : " Gunakan keputusan Naik Kelas / Tinggal Kelas beserta tingkat tujuan."}
          </p>
        </div>

        {canEdit && (
          <div className="flex flex-wrap items-center gap-2">
            <button
              type="button"
              disabled={serverLocked || saveMutation.isPending || students.length === 0}
              onClick={applyAllPositive}
              className="inline-flex min-h-10 items-center gap-1.5 rounded-xl border border-[#E7DFD3] bg-[#FAF7F2] px-3.5 py-2 text-xs font-semibold text-[#1C1917] transition hover:border-[#FDBA74] hover:bg-[#FFF3EB] disabled:opacity-50"
            >
              <CheckCircle2 className="size-3.5 text-[#15803D]" />
              {terminalGrade ? "Tetapkan Semua Lulus" : "Tetapkan Semua Naik Kelas"}
            </button>
            <button
              type="button"
              disabled={saveMutation.isPending || dirtyStudentIds.length === 0}
              onClick={() => saveMutation.mutate(dirtyStudentIds)}
              className="inline-flex min-h-10 items-center gap-2 rounded-xl bg-[#C2410C] px-4 py-2 text-xs font-semibold text-white shadow-xs transition hover:bg-[#9A3412] disabled:cursor-not-allowed disabled:opacity-50"
            >
              {saveMutation.isPending ? <Loader2 className="size-4 animate-spin" /> : <Save className="size-4" />}
              Simpan Keputusan ({dirtyStudentIds.length})
            </button>
          </div>
        )}
      </div>

      {serverLocked && (
        <div className="flex items-start gap-2.5 rounded-2xl border border-[#FDBA74] bg-[#FFF3EB] px-4 py-3 text-xs text-[#9A3412]">
          <Lock className="mt-0.5 size-4 shrink-0" />
          <span>
            <strong>Rapor telah difinalisasi (423 Locked).</strong> Keputusan siswa yang sudah difinalisasi tidak dapat diubah sampai admin membuka kunci rapor.
          </span>
        </div>
      )}

      {/* Table */}
      <div className="overflow-hidden rounded-2xl border border-[#E7DFD3] bg-white shadow-xs">
        {promotionsQuery.isPending ? (
          <div className="space-y-2.5 p-4">
            {Array.from({ length: 4 }).map((_, i) => (
              <div key={i} className="h-14 animate-pulse rounded-xl bg-[#FAF7F2]" />
            ))}
          </div>
        ) : promotionsQuery.isError ? (
          <div className="flex items-center gap-2 p-5 text-xs text-rose-700">
            <AlertTriangle className="size-4 shrink-0" />
            <span>{getErrorMessage(promotionsQuery.error, "Gagal memuat keputusan kenaikan/kelulusan.")}</span>
          </div>
        ) : students.length === 0 ? (
          <div className="p-8 text-center text-sm text-[#57534E]">
            Belum ada siswa aktif terdaftar pada kelas dan semester ini.
          </div>
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full min-w-[740px] text-left text-xs text-[#1C1917]">
              <thead className="sticky top-0 z-10 border-b border-[#E7DFD3] bg-[#FAF7F2]/95 backdrop-blur">
                <tr>
                  <th className="w-12 px-4 py-3 text-center font-semibold text-[#57534E]">No</th>
                  <th className="min-w-[200px] px-4 py-3 font-semibold text-[#57534E]">Peserta Didik</th>
                  <th className="min-w-[180px] px-4 py-3 font-semibold text-[#57534E]">Keputusan</th>
                  {!terminalGrade && (
                    <th className="w-36 px-4 py-3 font-semibold text-[#57534E]">Tingkat Tujuan</th>
                  )}
                  <th className="min-w-[220px] px-4 py-3 font-semibold text-[#57534E]">Catatan Keputusan</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-[#F4EDE2]">
                {students.map((st, idx) => {
                  const row = drafts[st.id] ?? {
                    decision: "",
                    targetGradeLevel: null,
                    decisionNote: "",
                    dirty: false,
                  };
                  const isLocked = serverLocked || Boolean(lockedStudentIds?.has(st.id));
                  const disabled = !canEdit || isLocked || saveMutation.isPending;

                  return (
                    <tr
                      key={st.id}
                      className={`transition-colors ${isLocked ? "bg-[#FAF7F2]/70" : "hover:bg-[#FAF7F2]/50"}`}
                    >
                      <td className="px-4 py-3 text-center font-mono text-[#57534E] tabular-nums">
                        {idx + 1}
                      </td>
                      <td className="px-4 py-3">
                        <div className="flex items-center gap-1.5">
                          <span className="font-semibold text-[#1C1917]">{st.nama}</span>
                          {isLocked && (
                            <span className="inline-flex items-center gap-0.5 rounded-full bg-[#F4EDE2] px-1.5 py-0.5 text-[10px] font-semibold text-[#57534E]">
                              <Lock className="size-2.5" /> Final
                            </span>
                          )}
                          {row.dirty && !isLocked && (
                            <span className="inline-block size-2 rounded-full bg-[#C2410C]" title="Belum disimpan" />
                          )}
                        </div>
                        <div className="mt-0.5 font-mono text-[11px] text-[#57534E] tabular-nums">
                          NISN: {st.nisn || "-"}
                        </div>
                      </td>
                      <td className="px-4 py-3">
                        <select
                          disabled={disabled}
                          value={row.decision}
                          onChange={(e) =>
                            handleDecisionChange(
                              st.id,
                              e.target.value as PromotionDecisionType | "",
                            )
                          }
                          aria-label={`Keputusan untuk ${st.nama}`}
                          className="w-full rounded-lg border border-[#E7DFD3] bg-white px-2.5 py-2 text-xs font-semibold text-[#1C1917] outline-none focus:border-[#C2410C] focus:ring-2 focus:ring-[#FED7AA] disabled:bg-[#F4EDE2]"
                        >
                          <option value="">-- Pilih Keputusan --</option>
                          {allowedOptions.map((opt) => (
                            <option key={opt.value} value={opt.value}>
                              {opt.label}
                            </option>
                          ))}
                        </select>
                      </td>
                      {!terminalGrade && (
                        <td className="px-4 py-3">
                          <input
                            type="number"
                            min={1}
                            max={12}
                            disabled={disabled || !row.decision}
                            value={row.targetGradeLevel ?? ""}
                            onChange={(e) => {
                              const raw = e.target.value.trim();
                              const parsed = raw === "" ? null : Number.parseInt(raw, 10);
                              setDrafts((prev) => ({
                                ...prev,
                                [st.id]: {
                                  ...(prev[st.id] ?? row),
                                  targetGradeLevel:
                                    parsed !== null && Number.isFinite(parsed) ? parsed : null,
                                  dirty: true,
                                },
                              }));
                            }}
                            placeholder={gradeLevel ? String(Math.min(12, gradeLevel + 1)) : "1-12"}
                            aria-label={`Tingkat tujuan untuk ${st.nama}`}
                            className="w-24 rounded-lg border border-[#E7DFD3] bg-white px-2.5 py-2 font-mono text-xs text-[#1C1917] tabular-nums outline-none focus:border-[#C2410C] focus:ring-2 focus:ring-[#FED7AA] disabled:bg-[#F4EDE2]"
                          />
                        </td>
                      )}
                      <td className="px-4 py-3">
                        <input
                          disabled={disabled}
                          value={row.decisionNote}
                          onChange={(e) =>
                            setDrafts((prev) => ({
                              ...prev,
                              [st.id]: {
                                ...(prev[st.id] ?? row),
                                decisionNote: e.target.value,
                                dirty: true,
                              },
                            }))
                          }
                          placeholder="Catatan singkat (opsional)"
                          aria-label={`Catatan keputusan untuk ${st.nama}`}
                          className="w-full rounded-lg border border-[#E7DFD3] bg-white px-2.5 py-2 text-xs text-[#1C1917] outline-none focus:border-[#C2410C] focus:ring-2 focus:ring-[#FED7AA] disabled:bg-[#F4EDE2]"
                        />
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        )}
      </div>
    </div>
  );
}
