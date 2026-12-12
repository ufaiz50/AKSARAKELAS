"use client";

import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  AlertTriangle,
  CheckCircle2,
  ClipboardCheck,
  Loader2,
  Lock,
  LockOpen,
  RefreshCw,
  ShieldCheck,
  XCircle,
} from "lucide-react";
import { api } from "@/lib/api/client";
import { auth } from "@/lib/auth";
import { useSchool } from "@/context/school-context";
import { Modal } from "@/components/ui/modal";
import { FormField, getErrorMessage } from "@/components/ui/form-field";
import { useToast } from "@/components/ui/toast-provider";
import type { EntityId } from "@/types/api";
import type { KurmerChecklistResult } from "@/types/eraport_v2";

const SCHOOL_FIELD_LABELS: Record<string, string> = {
  name: "Nama Sekolah",
  npsn: "NPSN",
  address: "Alamat Sekolah",
  principal_name: "Nama Kepala Sekolah",
  report_date: "Tanggal Rapor",
};

type KurmerChecklistModalProps = {
  open: boolean;
  onClose: () => void;
  classId: EntityId | null;
  className: string;
  academicYear: string;
  semester: number;
  canFinalize: boolean;
  canUnlock: boolean;
  finalizedStudentIds?: ReadonlySet<string>;
  onFinalized?: () => void;
  onUnlocked?: () => void;
};

export function KurmerChecklistModal({
  open,
  onClose,
  classId,
  className,
  academicYear,
  semester,
  canFinalize,
  canUnlock,
  finalizedStudentIds,
  onFinalized,
  onUnlocked,
}: KurmerChecklistModalProps) {
  const { selectedSchoolId } = useSchool();
  const { showToast } = useToast();
  const queryClient = useQueryClient();
  const isSuperAdmin = auth.getRole() === "super_admin";

  const [unlockTarget, setUnlockTarget] = useState<{ studentId: string; studentName: string } | null>(
    null,
  );
  const [finalizeError, setFinalizeError] = useState<string | null>(null);

  const checklistQuery = useQuery({
    queryKey: ["reports-checklist", classId, semester, academicYear, selectedSchoolId ?? ""],
    enabled: open && Boolean(classId && academicYear && semester),
    retry: false,
    queryFn: async () => {
      const res = await api.get<{ data: KurmerChecklistResult }>(
        `/reports/classes/${classId}/checklist`,
        {
          params: {
            semester,
            academic_year: academicYear,
            ...(isSuperAdmin && selectedSchoolId ? { school_id: selectedSchoolId } : {}),
          },
        },
      );
      return res.data.data;
    },
  });

  const finalizeMutation = useMutation({
    mutationFn: async () => {
      if (!classId) return;
      const res = await api.post<{ data?: { finalized_count?: number; snapshot_version?: number } }>(
        `/reports/classes/${classId}/finalize-ready`,
        null,
        {
          params: {
            semester,
            academic_year: academicYear,
            ...(isSuperAdmin && selectedSchoolId ? { school_id: selectedSchoolId } : {}),
          },
        },
      );
      return res.data;
    },
    onSuccess: (res) => {
      setFinalizeError(null);
      const count = res?.data?.finalized_count ?? 0;
      void queryClient.invalidateQueries({ queryKey: ["reports-checklist", classId] });
      void queryClient.invalidateQueries({ queryKey: ["reports-summary"] });
      void queryClient.invalidateQueries({ queryKey: ["student-report-snapshot"] });
      showToast(
        count > 0
          ? `Rapor ${count} siswa berhasil difinalisasi & dikunci (Snapshot v2 SHA-256).`
          : "Seluruh rapor kelas sudah dalam status final.",
        "success",
      );
      onFinalized?.();
    },
    onError: (err: unknown) => {
      const apiErr = err as {
        response?: { status?: number; data?: { error?: string; data?: KurmerChecklistResult } };
      };
      if (apiErr.response?.status === 422 && apiErr.response.data?.data) {
        queryClient.setQueryData(
          ["reports-checklist", classId, semester, academicYear, selectedSchoolId ?? ""],
          apiErr.response.data.data,
        );
        const incomplete =
          apiErr.response.data.data.total - apiErr.response.data.data.ready_count;
        const msg = `Belum dapat difinalisasi: ${incomplete} siswa masih memiliki komponen rapor yang belum lengkap.`;
        setFinalizeError(msg);
        showToast(msg, "error");
        return;
      }
      const msg = getErrorMessage(err, "Gagal memfinalisasi rapor kelas.");
      setFinalizeError(msg);
      showToast(msg, "error");
    },
  });

  const checklist = checklistQuery.data;
  const allReady = Boolean(
    checklist && checklist.total > 0 && checklist.ready_count === checklist.total && checklist.school_complete,
  );
  const progressPct =
    checklist && checklist.total > 0
      ? Math.round((checklist.ready_count / checklist.total) * 100)
      : 0;

  return (
    <>
      <Modal
        open={open}
        title={`Checklist Kelengkapan & Finalisasi — ${className}`}
        onClose={() => {
          if (!finalizeMutation.isPending) {
            setFinalizeError(null);
            onClose();
          }
        }}
      >
        <div className="space-y-4">
          {/* Term meta & refresh */}
          <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-[#E7DFD3] bg-[#FAF7F2] px-4 py-3">
            <div className="flex items-center gap-2.5 text-xs text-[#57534E]">
              <ClipboardCheck className="size-4 text-[#C2410C]" />
              <span>
                Tahun Ajaran <strong className="font-mono text-[#1C1917] tabular-nums">{academicYear}</strong> ·{" "}
                <strong className="text-[#1C1917]">
                  Semester {semester} ({semester === 1 ? "Ganjil" : "Genap"})
                </strong>
              </span>
            </div>
            <button
              type="button"
              disabled={checklistQuery.isFetching}
              onClick={() => {
                setFinalizeError(null);
                void checklistQuery.refetch();
              }}
              className="inline-flex items-center gap-1.5 rounded-lg border border-[#E7DFD3] bg-white px-2.5 py-1.5 text-xs font-semibold text-[#57534E] transition hover:text-[#1C1917]"
            >
              <RefreshCw className={`size-3.5 ${checklistQuery.isFetching ? "animate-spin" : ""}`} />
              Segarkan
            </button>
          </div>

          {finalizeError && (
            <div
              role="alert"
              className="flex items-start gap-2 rounded-xl border border-rose-200 bg-rose-50 px-3.5 py-2.5 text-xs font-medium text-rose-700"
            >
              <AlertTriangle className="mt-0.5 size-4 shrink-0" />
              <span>{finalizeError}</span>
            </div>
          )}

          {checklistQuery.isPending ? (
            <div className="space-y-2.5 py-4">
              {Array.from({ length: 4 }).map((_, i) => (
                <div key={i} className="h-14 animate-pulse rounded-xl bg-[#FAF7F2]" />
              ))}
            </div>
          ) : checklistQuery.isError ? (
            <div className="rounded-xl border border-rose-200 bg-rose-50 p-4 text-xs text-rose-700">
              {getErrorMessage(checklistQuery.error, "Gagal memuat checklist kelengkapan kelas.")}
            </div>
          ) : !checklist ? null : (
            <>
              {/* School profile warning if incomplete */}
              {!checklist.school_complete && (
                <div className="rounded-xl border border-rose-200 bg-rose-50 p-3.5 text-xs text-rose-800">
                  <div className="flex items-center gap-1.5 font-bold">
                    <AlertTriangle className="size-4 text-rose-600" />
                    Profil Sekolah Belum Lengkap
                  </div>
                  <p className="mt-1 text-rose-700">
                    Lengkapi kolom berikut pada menu Profil Sekolah sebelum finalisasi:{" "}
                    <strong>
                      {(checklist.missing_school_fields ?? [])
                        .map((k) => SCHOOL_FIELD_LABELS[k] ?? k)
                        .join(", ")}
                    </strong>
                    .
                  </p>
                </div>
              )}

              {/* Readiness summary bar */}
              <div className="rounded-xl border border-[#E7DFD3] bg-white p-4">
                <div className="flex items-center justify-between gap-2 text-xs">
                  <span className="font-semibold text-[#1C1917]">
                    Kesiapan Finalisasi Kelas ({checklist.ready_count}/{checklist.total} siswa lengkap)
                  </span>
                  <span className="font-mono font-bold text-[#C2410C] tabular-nums">{progressPct}%</span>
                </div>
                <div className="mt-2 h-2 w-full overflow-hidden rounded-full bg-[#F4EDE2]">
                  <div
                    className={`h-full transition-all duration-300 ${
                      allReady ? "bg-[#15803D]" : "bg-[#C2410C]"
                    }`}
                    style={{ width: `${progressPct}%` }}
                  />
                </div>
              </div>

              {/* Per-student checklist drilldown */}
              <div className="max-h-[46vh] space-y-2 overflow-y-auto pr-1">
                {checklist.students.map((st, idx) => {
                  const sid = String(st.student_id);
                  const isFinalized = Boolean(finalizedStudentIds?.has(sid));
                  const reqP5 = st.required_p5_projects ?? 0;
                  const doneP5 = st.completed_p5_projects ?? 0;
                  const missingSubjs = st.missing_subjects ?? [];
                  const missingP5 = st.missing_p5_projects ?? [];

                  return (
                    <div
                      key={sid}
                      className={`rounded-xl border p-3.5 ${
                        st.complete
                          ? "border-[#BBF7D0] bg-[#F0FDF4]/60"
                          : "border-[#E7DFD3] bg-[#FAF7F2]/60"
                      }`}
                    >
                      <div className="flex flex-wrap items-start justify-between gap-2">
                        <div className="flex items-center gap-2">
                          <span className="inline-flex size-6 items-center justify-center rounded-full bg-white font-mono text-[11px] font-bold text-[#57534E] ring-1 ring-[#E7DFD3] tabular-nums">
                            {idx + 1}
                          </span>
                          <span className="text-sm font-semibold text-[#1C1917]">{st.student_name}</span>
                          {isFinalized && (
                            <span className="inline-flex items-center gap-1 rounded-full bg-[#FFF3EB] px-2 py-0.5 text-[11px] font-semibold text-[#9A3412] ring-1 ring-[#FDBA74]">
                              <Lock className="size-3" /> Final
                            </span>
                          )}
                        </div>

                        <div className="flex items-center gap-2">
                          {st.complete ? (
                            <span className="inline-flex items-center gap-1 rounded-full bg-[#F0FDF4] px-2.5 py-0.5 text-[11px] font-bold text-[#166534] ring-1 ring-[#BBF7D0]">
                              <CheckCircle2 className="size-3.5" /> Siap Finalisasi
                            </span>
                          ) : (
                            <span className="inline-flex items-center gap-1 rounded-full bg-rose-50 px-2.5 py-0.5 text-[11px] font-bold text-rose-700 ring-1 ring-rose-200">
                              <XCircle className="size-3.5" /> Belum Lengkap
                            </span>
                          )}

                          {/* Admin / Super Admin ONLY unlock button */}
                          {canUnlock && isFinalized && (
                            <button
                              type="button"
                              onClick={() =>
                                setUnlockTarget({ studentId: sid, studentName: st.student_name })
                              }
                              className="inline-flex items-center gap-1 rounded-lg border border-rose-200 bg-white px-2.5 py-1 text-[11px] font-semibold text-rose-700 transition hover:bg-rose-50"
                            >
                              <LockOpen className="size-3" /> Buka Kunci
                            </button>
                          )}
                        </div>
                      </div>

                      {/* Component pills */}
                      <div className="mt-2.5 flex flex-wrap gap-1.5 text-[11px]">
                        <CheckPill
                          ok={Boolean(st.checks.intrakurikuler ?? st.checks.grades)}
                          label={`Intrakurikuler ${st.completed_grades}/${st.required_grades}`}
                        />
                        {reqP5 > 0 && (
                          <CheckPill ok={Boolean(st.checks.p5)} label={`P5 ${doneP5}/${reqP5}`} />
                        )}
                        <CheckPill ok={Boolean(st.checks.attendance)} label="Ketidakhadiran" />
                        <CheckPill ok={Boolean(st.checks.report_note)} label="Catatan Wali" />
                        {semester === 2 && (
                          <CheckPill
                            ok={Boolean(st.checks.promotion_decision)}
                            label="Kenaikan / Kelulusan"
                          />
                        )}
                      </div>

                      {/* Exact missing drilldown */}
                      {!st.complete && (
                        <div className="mt-2 space-y-1 text-xs text-rose-700">
                          {missingSubjs.length > 0 && (
                            <p>
                              <span className="font-semibold">Mapel belum lengkap:</span>{" "}
                              {missingSubjs.join(", ")}
                            </p>
                          )}
                          {missingP5.length > 0 && (
                            <p>
                              <span className="font-semibold">Projek P5 belum dinilai:</span>{" "}
                              {missingP5.join(", ")}
                            </p>
                          )}
                          {missingSubjs.length === 0 && missingP5.length === 0 && st.missing.length > 0 && (
                            <p>
                              <span className="font-semibold">Kurang:</span> {st.missing.join(" · ")}
                            </p>
                          )}
                        </div>
                      )}
                    </div>
                  );
                })}
              </div>
            </>
          )}

          {/* Footer actions */}
          <div className="modal-footer flex flex-wrap items-center justify-between gap-2">
            <p className="text-[11px] text-[#57534E]">
              Finalisasi mengunci nilai, P5, ekskul, presensi &amp; keputusan ke snapshot SHA-256 resmi.
            </p>
            <div className="flex items-center gap-2">
              <button
                type="button"
                disabled={finalizeMutation.isPending}
                onClick={onClose}
                className="min-h-10 rounded-xl border border-[#E7DFD3] px-4 py-2 text-xs font-semibold text-[#57534E] transition hover:bg-[#FAF7F2]"
              >
                Tutup
              </button>
              {canFinalize && (
                <button
                  type="button"
                  disabled={finalizeMutation.isPending || checklistQuery.isPending || !allReady}
                  onClick={() => finalizeMutation.mutate()}
                  className="inline-flex min-h-10 items-center gap-2 rounded-xl bg-[#C2410C] px-4 py-2 text-xs font-semibold text-white shadow-xs transition hover:bg-[#9A3412] disabled:cursor-not-allowed disabled:opacity-50"
                >
                  {finalizeMutation.isPending ? (
                    <Loader2 className="size-4 animate-spin" />
                  ) : (
                    <ShieldCheck className="size-4" />
                  )}
                  {finalizeMutation.isPending ? "Memfinalisasi..." : "Finalisasi Rapor Kelas"}
                </button>
              )}
            </div>
          </div>
        </div>
      </Modal>

      {/* Admin-only Unlock Modal */}
      {canUnlock && (
        <UnlockReportModal
          open={Boolean(unlockTarget)}
          studentId={unlockTarget?.studentId ?? null}
          studentName={unlockTarget?.studentName ?? ""}
          academicYear={academicYear}
          semester={semester}
          onClose={() => setUnlockTarget(null)}
          onUnlocked={() => {
            setUnlockTarget(null);
            void checklistQuery.refetch();
            onUnlocked?.();
          }}
        />
      )}
    </>
  );
}

function CheckPill({ ok, label }: { ok: boolean; label: string }) {
  return (
    <span
      className={`inline-flex items-center gap-1 rounded-full px-2 py-0.5 font-semibold ${
        ok
          ? "bg-white text-[#166534] ring-1 ring-[#BBF7D0]"
          : "bg-white text-rose-700 ring-1 ring-rose-200"
      }`}
    >
      {ok ? <CheckCircle2 className="size-3" /> : <XCircle className="size-3" />}
      {label}
    </span>
  );
}

/* -------------------------------------------------------------------------- */
/*  Admin / Super Admin ONLY: Buka Kunci Rapor Modal                          */
/* -------------------------------------------------------------------------- */

type UnlockReportModalProps = {
  open: boolean;
  studentId: EntityId | null;
  studentName: string;
  academicYear: string;
  semester: number;
  onClose: () => void;
  onUnlocked?: () => void;
};

export function UnlockReportModal({
  open,
  studentId,
  studentName,
  academicYear,
  semester,
  onClose,
  onUnlocked,
}: UnlockReportModalProps) {
  const { selectedSchoolId } = useSchool();
  const { showToast } = useToast();
  const queryClient = useQueryClient();
  const isSuperAdmin = auth.getRole() === "super_admin";

  const [reason, setReason] = useState("");
  const [reasonError, setReasonError] = useState<string | null>(null);

  const unlockMutation = useMutation({
    mutationFn: async (cleanReason: string) => {
      if (!studentId) return;
      const body = auth.stripSchoolId({
        ...(isSuperAdmin && selectedSchoolId ? { school_id: selectedSchoolId } : {}),
        reason: cleanReason,
      });
      await api.post(`/reports/students/${studentId}/unlock-finalized`, body, {
        params: {
          semester,
          academic_year: academicYear,
          ...(isSuperAdmin && selectedSchoolId ? { school_id: selectedSchoolId } : {}),
        },
      });
    },
    onSuccess: () => {
      setReason("");
      setReasonError(null);
      void queryClient.invalidateQueries({ queryKey: ["reports-summary"] });
      void queryClient.invalidateQueries({ queryKey: ["reports-checklist"] });
      void queryClient.invalidateQueries({ queryKey: ["student-report-snapshot", String(studentId)] });
      showToast("Kunci rapor berhasil dibuka dan dicatat dalam audit log.", "success");
      onUnlocked?.();
    },
    onError: (err: unknown) => {
      const msg = getErrorMessage(err, "Gagal membuka kunci rapor final.");
      setReasonError(msg);
      showToast(msg, "error");
    },
  });

  const handleClose = () => {
    if (unlockMutation.isPending) return;
    setReason("");
    setReasonError(null);
    onClose();
  };

  return (
    <Modal open={open} title="Buka Kunci Rapor Final" onClose={handleClose}>
      <form
        className="space-y-4"
        onSubmit={(e) => {
          e.preventDefault();
          const trimmed = reason.trim();
          if (trimmed.length < 5) {
            setReasonError("Alasan buka kunci wajib diisi minimal 5 karakter.");
            return;
          }
          setReasonError(null);
          unlockMutation.mutate(trimmed);
        }}
      >
        <div className="rounded-xl border border-[#FDBA74] bg-[#FFF3EB] p-3.5 text-xs text-[#9A3412]">
          Anda akan membuka kunci rapor final atas nama{" "}
          <strong className="text-[#1C1917]">{studentName}</strong> (Tahun Ajaran{" "}
          <span className="font-mono tabular-nums">{academicYear}</span>, Semester {semester}).
          Aksi ini hanya tersedia untuk Admin Sekolah / Super Admin dan direkam permanen pada log audit.
        </div>

        <FormField
          label="Alasan Buka Kunci"
          required
          error={reasonError}
          help="Minimal 5 karakter. Jelaskan alasan koreksi (mis. revisi deskripsi Matematika atas persetujuan Kepala Sekolah)."
        >
          <textarea
            rows={3}
            value={reason}
            disabled={unlockMutation.isPending}
            onChange={(e) => {
              setReason(e.target.value);
              if (reasonError) setReasonError(null);
            }}
            placeholder="Contoh: Koreksi nilai akhir Bahasa Indonesia berdasarkan verifikasi guru mapel"
            className="w-full rounded-xl border border-[#E7DFD3] bg-white px-3 py-2 text-sm text-[#1C1917] outline-none transition focus:border-[#C2410C] focus:ring-2 focus:ring-[#FED7AA] disabled:bg-[#FAF7F2]"
          />
        </FormField>

        <div className="modal-footer flex justify-end gap-2">
          <button
            type="button"
            disabled={unlockMutation.isPending}
            onClick={handleClose}
            className="min-h-10 rounded-xl border border-[#E7DFD3] px-4 py-2 text-xs font-semibold text-[#57534E] hover:bg-[#FAF7F2]"
          >
            Batal
          </button>
          <button
            type="submit"
            disabled={unlockMutation.isPending}
            className="inline-flex min-h-10 items-center gap-2 rounded-xl bg-[#BE123C] px-4 py-2 text-xs font-semibold text-white shadow-xs transition hover:bg-[#9F1239] disabled:opacity-50"
          >
            {unlockMutation.isPending ? (
              <Loader2 className="size-4 animate-spin" />
            ) : (
              <LockOpen className="size-4" />
            )}
            {unlockMutation.isPending ? "Membuka Kunci..." : "Konfirmasi Buka Kunci"}
          </button>
        </div>
      </form>
    </Modal>
  );
}
