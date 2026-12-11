"use client";

import { useEffect, useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  AlertTriangle,
  CalendarCheck2,
  CheckCircle2,
  Loader2,
  Lock,
  Plus,
  RefreshCw,
  Save,
  X,
} from "lucide-react";
import { api } from "@/lib/api/client";
import {
  formatIndoDate,
  getApiErrorData,
  getApiErrorMessage,
  getApiErrorStatus,
} from "@/lib/lms-helpers";
import type {
  ClassStudentLite,
  LMSAttendanceScope,
  LMSAttendanceSession,
  LMSAttendanceSessionDetailResponse,
  LMSAttendanceStatus,
  LMSAttendanceSummaryResponse,
  LMSAttendanceSyncResponse,
} from "@/types/lms";
import { useToast } from "@/components/ui/toast-provider";

type AttendanceTabProps = {
  taId: string;
  classId: string;
  academicYearId: string;
  semesterId: string;
  canManage: boolean;
  canSyncReport: boolean;
  isLearner: boolean;
  schoolId?: string | null;
  isSuperAdmin: boolean;
};

const STATUS_OPTIONS: Array<{
  value: LMSAttendanceStatus;
  short: string;
  label: string;
  activeCls: string;
}> = [
  {
    value: "hadir",
    short: "H",
    label: "Hadir",
    activeCls: "border-emerald-600 bg-emerald-600 text-white",
  },
  {
    value: "sakit",
    short: "S",
    label: "Sakit",
    activeCls: "border-amber-500 bg-amber-500 text-white",
  },
  {
    value: "izin",
    short: "I",
    label: "Izin",
    activeCls: "border-sky-600 bg-sky-600 text-white",
  },
  {
    value: "alfa",
    short: "A",
    label: "Alfa",
    activeCls: "border-rose-600 bg-rose-600 text-white",
  },
];

const STATUS_BADGE: Record<string, string> = {
  hadir: "border-emerald-200 bg-emerald-50 text-emerald-800",
  sakit: "border-amber-200 bg-amber-50 text-amber-900",
  izin: "border-sky-200 bg-sky-50 text-sky-800",
  alfa: "border-rose-200 bg-rose-50 text-rose-800",
};

function todayISODate(): string {
  const now = new Date();
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${now.getFullYear()}-${pad(now.getMonth() + 1)}-${pad(now.getDate())}`;
}

export function AttendanceTab({
  taId,
  classId,
  academicYearId,
  semesterId,
  canManage,
  canSyncReport,
  isLearner,
  schoolId,
  isSuperAdmin,
}: AttendanceTabProps) {
  const queryClient = useQueryClient();
  const { showToast } = useToast();

  const [subView, setSubView] = useState<"sessions" | "summary">("sessions");
  const [selectedSessionId, setSelectedSessionId] = useState<string | null>(null);
  const [draftStatuses, setDraftStatuses] = useState<Record<string, LMSAttendanceStatus>>({});
  const [draftNotes, setDraftNotes] = useState<Record<string, string>>({});

  // Create session modal
  const [createOpen, setCreateOpen] = useState(false);
  const [newScope, setNewScope] = useState<LMSAttendanceScope>("subject_session");
  const [newDate, setNewDate] = useState(todayISODate);
  const [newMeetingNo, setNewMeetingNo] = useState(1);
  const [newTopic, setNewTopic] = useState("");

  // Summary & Sync
  const [summarySource, setSummarySource] = useState<"homeroom_daily" | "derived_from_subjects">(
    "derived_from_subjects",
  );
  const [syncResult, setSyncResult] = useState<{
    syncedCount: number;
    lockedCount: number;
    lockedStudentIds: string[];
    wasFullyLocked: boolean;
    message?: string;
  } | null>(null);

  const sessionsQuery = useQuery({
    queryKey: ["lms-attendance-sessions", taId, classId],
    queryFn: async () => {
      const qs = new URLSearchParams({
        class_id: classId,
        academic_year_id: academicYearId,
        semester_id: semesterId,
      });
      const res = await api.get<{ data: LMSAttendanceSession[] }>(
        `/lms/attendance/sessions?${qs.toString()}`,
      );
      const list = res.data.data ?? [];
      return list.filter(
        (s) => s.scope === "homeroom_daily" || !s.teaching_assignment_id || s.teaching_assignment_id === taId,
      );
    },
  });

  const activeSessionId = selectedSessionId ?? sessionsQuery.data?.[0]?.id ?? null;

  const sessionDetailQuery = useQuery({
    queryKey: ["lms-attendance-session-detail", activeSessionId],
    enabled: Boolean(activeSessionId),
    queryFn: async () =>
      (
        await api.get<LMSAttendanceSessionDetailResponse>(
          `/lms/attendance/sessions/${activeSessionId}`,
        )
      ).data.data,
  });

  const classStudentsQuery = useQuery({
    queryKey: ["lms-class-students", classId, schoolId ?? ""],
    enabled: !isLearner && Boolean(classId),
    queryFn: async () => {
      const qs = new URLSearchParams({
        class_id: classId,
        offset: "0",
        limit: "200",
      });
      if (isSuperAdmin && schoolId) qs.set("school_id", schoolId);
      const res = await api.get<{ data: ClassStudentLite[] }>(`/students?${qs.toString()}`);
      return (res.data.data ?? []).sort((a, b) => a.nama.localeCompare(b.nama, "id"));
    },
    staleTime: 60_000,
  });

  const summaryQuery = useQuery({
    queryKey: ["lms-attendance-summary", classId, academicYearId, semesterId, summarySource],
    enabled: subView === "summary" && Boolean(classId && academicYearId && semesterId),
    queryFn: async () => {
      const qs = new URLSearchParams({
        class_id: classId,
        academic_year_id: academicYearId,
        semester_id: semesterId,
        source: summarySource,
      });
      return (
        await api.get<LMSAttendanceSummaryResponse>(`/lms/attendance/summary?${qs.toString()}`)
      ).data;
    },
  });

  // Sync draft state when session detail loads
  useEffect(() => {
    const records = sessionDetailQuery.data?.records ?? [];
    const students = classStudentsQuery.data ?? [];
    const nextStatus: Record<string, LMSAttendanceStatus> = {};
    const nextNotes: Record<string, string> = {};
    for (const st of students) {
      nextStatus[st.id] = "hadir";
      nextNotes[st.id] = "";
    }
    for (const rec of records) {
      nextStatus[rec.student_id] = (rec.status as LMSAttendanceStatus) || "hadir";
      nextNotes[rec.student_id] = rec.notes ?? "";
    }
    setDraftStatuses(nextStatus);
    setDraftNotes(nextNotes);
  }, [sessionDetailQuery.data, classStudentsQuery.data]);

  const createSessionMutation = useMutation({
    mutationFn: async () => {
      const payload: Record<string, unknown> = {
        academic_year_id: academicYearId,
        semester_id: semesterId,
        class_id: classId,
        scope: newScope,
        session_date: newDate,
        meeting_no: Number(newMeetingNo) || 1,
        topic: newTopic.trim(),
      };
      if (newScope === "subject_session") {
        payload.teaching_assignment_id = taId;
      }
      if (isSuperAdmin && schoolId) {
        payload.school_id = schoolId;
      }
      return (await api.post<{ data: LMSAttendanceSession }>("/lms/attendance/sessions", payload))
        .data.data;
    },
    onSuccess: (created) => {
      showToast("Sesi presensi dibuat.", "success");
      setCreateOpen(false);
      setNewTopic("");
      setSelectedSessionId(created.id);
      void queryClient.invalidateQueries({ queryKey: ["lms-attendance-sessions", taId, classId] });
    },
    onError: (err) => {
      showToast(getApiErrorMessage(err, "Gagal membuat sesi presensi."), "error");
    },
  });

  const saveRecordsMutation = useMutation({
    mutationFn: async () => {
      if (!activeSessionId) throw new Error("Pilih sesi presensi terlebih dahulu.");
      const students = classStudentsQuery.data ?? [];
      if (students.length === 0) throw new Error("Belum ada siswa terdaftar di rombel ini.");
      const records = students.map((st) => ({
        student_id: st.id,
        status: draftStatuses[st.id] ?? "hadir",
        notes: (draftNotes[st.id] ?? "").trim(),
      }));
      return (
        await api.put(`/lms/attendance/sessions/${activeSessionId}/records`, { records })
      ).data;
    },
    onSuccess: () => {
      showToast("Presensi sesi berhasil disimpan.", "success");
      void queryClient.invalidateQueries({
        queryKey: ["lms-attendance-session-detail", activeSessionId],
      });
      void queryClient.invalidateQueries({
        queryKey: ["lms-attendance-summary", classId, academicYearId, semesterId],
      });
    },
    onError: (err) => {
      showToast(getApiErrorMessage(err, "Gagal menyimpan presensi."), "error");
    },
  });

  const syncReportMutation = useMutation({
    mutationFn: async () => {
      const payload: Record<string, unknown> = {
        class_id: classId,
        academic_year_id: academicYearId,
        semester_id: semesterId,
        source: summarySource,
        strict: false,
      };
      if (isSuperAdmin && schoolId) {
        payload.school_id = schoolId;
      }
      return (await api.post<LMSAttendanceSyncResponse>("/lms/attendance/sync-report", payload))
        .data;
    },
    onSuccess: (res) => {
      setSyncResult({
        syncedCount: res.synced_count,
        lockedCount: res.locked_count,
        lockedStudentIds: res.locked_student_ids ?? [],
        wasFullyLocked: false,
      });
      showToast(
        res.locked_count > 0
          ? `Tersinkron ${res.synced_count} siswa (${res.locked_count} rapor terkunci dilewati).`
          : `Rekap kehadiran ${res.synced_count} siswa berhasil disinkronkan ke E-Raport.`,
        res.locked_count > 0 ? "warning" : "success",
      );
      void queryClient.invalidateQueries({
        queryKey: ["lms-attendance-summary", classId, academicYearId, semesterId],
      });
    },
    onError: (err) => {
      const status = getApiErrorStatus(err);
      const data = getApiErrorData(err);
      if (status === 423) {
        const lockedIds = Array.isArray(data?.locked_student_ids)
          ? data.locked_student_ids.map(String)
          : [];
        setSyncResult({
          syncedCount: 0,
          lockedCount: Number(data?.locked_count ?? lockedIds.length),
          lockedStudentIds: lockedIds,
          wasFullyLocked: true,
          message:
            "Seluruh rapor siswa pada kelas ini telah difinalisasi (HTTP 423 Locked). Buka kunci oleh admin jika perlu perubahan.",
        });
        showToast("Rapor sudah difinalisasi (423 Locked). Tidak ada data yang diubah.", "warning");
        return;
      }
      showToast(getApiErrorMessage(err, "Gagal menyinkronkan presensi ke E-Raport."), "error");
    },
  });

  const sessions = sessionsQuery.data ?? [];
  const students = useMemo(() => classStudentsQuery.data ?? [], [classStudentsQuery.data]);
  const lockedSet = useMemo(
    () => new Set(syncResult?.lockedStudentIds ?? []),
    [syncResult?.lockedStudentIds],
  );

  const markAllPresent = () => {
    const next: Record<string, LMSAttendanceStatus> = {};
    for (const st of students) {
      next[st.id] = "hadir";
    }
    setDraftStatuses(next);
  };

  return (
    <div className="space-y-4">
      {/* Header + Mode Switcher */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="text-base font-bold text-slate-900">Presensi Sesi &amp; Rekap Kehadiran</h2>
          <p className="text-xs text-slate-600">
            {isLearner
              ? "Riwayat kehadiran pribadi pada sesi kelas dan rekap semester."
              : "Catat kehadiran per pertemuan (H/S/I/A) dan sinkronkan aman ke E-Raport."}
          </p>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <div className="inline-flex rounded-xl border border-slate-200 bg-slate-100 p-1">
            <button
              type="button"
              onClick={() => setSubView("sessions")}
              className={`rounded-lg px-3 py-1.5 text-xs font-semibold transition ${
                subView === "sessions"
                  ? "bg-white text-slate-900 shadow-xs"
                  : "text-slate-600 hover:text-slate-900"
              }`}
            >
              Sesi Presensi
            </button>
            <button
              type="button"
              onClick={() => setSubView("summary")}
              className={`rounded-lg px-3 py-1.5 text-xs font-semibold transition ${
                subView === "summary"
                  ? "bg-white text-slate-900 shadow-xs"
                  : "text-slate-600 hover:text-slate-900"
              }`}
            >
              Rekap &amp; Sinkron Rapor
            </button>
          </div>
          {canManage && subView === "sessions" && (
            <button
              type="button"
              onClick={() => setCreateOpen(true)}
              className="inline-flex min-h-10 items-center gap-1.5 rounded-xl bg-emerald-700 px-3.5 py-2 text-xs font-semibold text-white hover:bg-emerald-800"
            >
              <Plus className="size-4" />
              Buat Sesi Presensi
            </button>
          )}
        </div>
      </div>

      {subView === "sessions" ? (
        <div className="grid grid-cols-1 gap-5 lg:grid-cols-12">
          {/* Left: Session list */}
          <div className="space-y-2 lg:col-span-4">
            {sessionsQuery.isLoading ? (
              <div className="space-y-2">
                {[1, 2, 3].map((n) => (
                  <div key={n} className="h-16 animate-pulse rounded-xl border border-slate-200 bg-white" />
                ))}
              </div>
            ) : sessions.length === 0 ? (
              <div className="rounded-2xl border border-dashed border-slate-300 bg-white px-5 py-10 text-center">
                <CalendarCheck2 className="mx-auto mb-2 size-6 text-slate-400" />
                <p className="text-sm font-bold text-slate-800">Belum ada sesi presensi</p>
                <p className="mt-1 text-xs text-slate-500">
                  {canManage
                    ? "Buat sesi presensi untuk mulai mencatat kehadiran hari ini."
                    : "Sesi presensi dari guru akan tampil di sini."}
                </p>
              </div>
            ) : (
              sessions.map((sess) => {
                const active = sess.id === activeSessionId;
                return (
                  <button
                    key={sess.id}
                    type="button"
                    onClick={() => setSelectedSessionId(sess.id)}
                    className={`w-full rounded-xl border p-3.5 text-left transition ${
                      active
                        ? "border-emerald-300 bg-emerald-50/60"
                        : "border-slate-200 bg-white hover:border-slate-300"
                    }`}
                  >
                    <div className="flex items-center justify-between gap-2">
                      <span className="text-xs font-bold text-slate-900 tabular-nums">
                        {formatIndoDate(sess.session_date)}
                      </span>
                      <span
                        className={`rounded border px-1.5 py-0.5 text-[10px] font-semibold ${
                          sess.scope === "homeroom_daily"
                            ? "border-indigo-200 bg-indigo-50 text-indigo-800"
                            : "border-slate-200 bg-slate-50 text-slate-700"
                        }`}
                      >
                        {sess.scope === "homeroom_daily"
                          ? "Harian Wali"
                          : `Pertemuan #${sess.meeting_no}`}
                      </span>
                    </div>
                    {sess.topic && (
                      <p className="mt-1 truncate text-xs text-slate-600">{sess.topic}</p>
                    )}
                  </button>
                );
              })
            )}
          </div>

          {/* Right: Attendance Matrix or Personal Learner Rows */}
          <div className="lg:col-span-8">
            {!activeSessionId ? (
              <div className="flex min-h-56 items-center justify-center rounded-2xl border border-slate-200 bg-white p-6 text-xs text-slate-500">
                Pilih sesi presensi di sebelah kiri.
              </div>
            ) : sessionDetailQuery.isLoading ? (
              <div className="flex min-h-56 items-center justify-center rounded-2xl border border-slate-200 bg-white p-6 text-xs text-slate-500">
                <Loader2 className="mr-2 size-4 animate-spin text-emerald-700" />
                Memuat daftar kehadiran...
              </div>
            ) : isLearner ? (
              <div className="rounded-2xl border border-slate-200 bg-white p-5">
                <h3 className="text-sm font-bold text-slate-900">
                  Kehadiran Anda ·{" "}
                  {formatIndoDate(sessionDetailQuery.data?.session.session_date)}
                </h3>
                {(sessionDetailQuery.data?.records ?? []).length === 0 ? (
                  <p className="mt-3 text-xs text-slate-500">
                    Belum ada catatan kehadiran untuk sesi ini.
                  </p>
                ) : (
                  <div className="mt-3 space-y-2">
                    {(sessionDetailQuery.data?.records ?? []).map((rec) => (
                      <div
                        key={rec.id}
                        className="flex items-center justify-between gap-3 rounded-xl border border-slate-200 bg-slate-50 px-4 py-3"
                      >
                        <div>
                          <p className="text-xs font-semibold text-slate-800">
                            {sessionDetailQuery.data?.session.topic || "Sesi Pertemuan"}
                          </p>
                          {rec.notes && (
                            <p className="mt-0.5 text-xs text-slate-500">Catatan: {rec.notes}</p>
                          )}
                        </div>
                        <span
                          className={`rounded-lg border px-2.5 py-1 text-xs font-bold uppercase ${
                            STATUS_BADGE[rec.status] ?? "border-slate-200 bg-white text-slate-700"
                          }`}
                        >
                          {rec.status}
                        </span>
                      </div>
                    ))}
                  </div>
                )}
              </div>
            ) : (
              <div className="overflow-hidden rounded-2xl border border-slate-200 bg-white">
                <div className="flex flex-wrap items-center justify-between gap-2 border-b border-slate-200 bg-slate-50/80 px-4 py-3">
                  <div>
                    <p className="text-sm font-bold text-slate-900">
                      {formatIndoDate(sessionDetailQuery.data?.session.session_date)}
                      {sessionDetailQuery.data?.session.topic
                        ? ` · ${sessionDetailQuery.data.session.topic}`
                        : ""}
                    </p>
                    <p className="text-xs text-slate-500 tabular-nums">
                      {students.length} siswa terdaftar
                    </p>
                  </div>
                  {canManage && (
                    <div className="flex items-center gap-2">
                      <button
                        type="button"
                        onClick={markAllPresent}
                        className="min-h-9 rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-xs font-semibold text-slate-700 hover:bg-slate-50"
                      >
                        Semua Hadir
                      </button>
                      <button
                        type="button"
                        disabled={saveRecordsMutation.isPending}
                        onClick={() => saveRecordsMutation.mutate()}
                        className="inline-flex min-h-9 items-center gap-1.5 rounded-lg bg-emerald-700 px-3.5 py-1.5 text-xs font-semibold text-white hover:bg-emerald-800 disabled:opacity-60"
                      >
                        {saveRecordsMutation.isPending ? (
                          <Loader2 className="size-3.5 animate-spin" />
                        ) : (
                          <Save className="size-3.5" />
                        )}
                        Simpan Presensi
                      </button>
                    </div>
                  )}
                </div>

                <div className="max-h-[540px] overflow-x-auto overflow-y-auto">
                  <table className="w-full text-left text-xs">
                    <thead className="sticky top-0 z-10 border-b border-slate-200 bg-white/95 text-[11px] font-bold uppercase tracking-wider text-slate-500 backdrop-blur">
                      <tr>
                        <th className="px-4 py-3">Siswa</th>
                        <th className="px-4 py-3">Status (H / S / I / A)</th>
                        <th className="px-4 py-3">Catatan</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-slate-100">
                      {students.map((st, idx) => {
                        const current = draftStatuses[st.id] ?? "hadir";
                        return (
                          <tr key={st.id} className="hover:bg-slate-50/70">
                            <td className="px-4 py-2.5">
                              <p className="font-semibold text-slate-900">
                                <span className="mr-2 text-slate-400 tabular-nums">{idx + 1}.</span>
                                {st.nama}
                              </p>
                              {st.nis && (
                                <p className="text-[11px] text-slate-500 tabular-nums">
                                  NIS {st.nis}
                                </p>
                              )}
                            </td>
                            <td className="px-4 py-2.5">
                              <div className="inline-flex items-center gap-1">
                                {STATUS_OPTIONS.map((opt) => {
                                  const selected = current === opt.value;
                                  return (
                                    <button
                                      key={opt.value}
                                      type="button"
                                      disabled={!canManage}
                                      title={opt.label}
                                      onClick={() =>
                                        setDraftStatuses((prev) => ({
                                          ...prev,
                                          [st.id]: opt.value,
                                        }))
                                      }
                                      className={`inline-flex size-9 items-center justify-center rounded-lg border text-xs font-bold transition ${
                                        selected
                                          ? opt.activeCls
                                          : "border-slate-200 bg-white text-slate-600 hover:bg-slate-50"
                                      }`}
                                    >
                                      {opt.short}
                                    </button>
                                  );
                                })}
                              </div>
                            </td>
                            <td className="px-4 py-2.5">
                              <input
                                type="text"
                                disabled={!canManage}
                                value={draftNotes[st.id] ?? ""}
                                onChange={(e) =>
                                  setDraftNotes((prev) => ({
                                    ...prev,
                                    [st.id]: e.target.value,
                                  }))
                                }
                                placeholder="Keterangan..."
                                className="h-9 w-full min-w-[140px] rounded-lg border border-slate-200 bg-white px-2.5 text-xs disabled:bg-slate-50"
                              />
                            </td>
                          </tr>
                        );
                      })}
                    </tbody>
                  </table>
                </div>
              </div>
            )}
          </div>
        </div>
      ) : (
        /* Summary & 423-Safe Sync to E-Raport */
        <div className="space-y-4">
          <div className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-slate-200 bg-white p-4">
            <div className="flex flex-wrap items-center gap-3">
              <label className="text-xs font-semibold text-slate-700">Sumber Rekap:</label>
              <select
                value={summarySource}
                onChange={(e) =>
                  setSummarySource(
                    e.target.value as "homeroom_daily" | "derived_from_subjects",
                  )
                }
                className="min-h-9 rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-xs font-semibold text-slate-800"
              >
                <option value="derived_from_subjects">Gabungan Sesi Mapel (Hadir &gt; Sakit &gt; Izin &gt; Alfa)</option>
                <option value="homeroom_daily">Presensi Harian Wali Kelas</option>
              </select>
            </div>

            {canSyncReport && (
              <button
                type="button"
                disabled={syncReportMutation.isPending}
                onClick={() => syncReportMutation.mutate()}
                className="inline-flex min-h-10 items-center gap-2 rounded-xl bg-indigo-600 px-4 py-2 text-xs font-semibold text-white transition hover:bg-indigo-700 disabled:opacity-60"
              >
                {syncReportMutation.isPending ? (
                  <Loader2 className="size-4 animate-spin" />
                ) : (
                  <RefreshCw className="size-4" />
                )}
                Sinkronkan ke E-Raport
              </button>
            )}
          </div>

          {syncResult && (
            <div
              role="status"
              className={`flex items-start gap-3 rounded-2xl border px-4 py-3.5 text-xs font-medium ${
                syncResult.wasFullyLocked
                  ? "border-rose-200 bg-rose-50 text-rose-900"
                  : syncResult.lockedCount > 0
                    ? "border-amber-200 bg-amber-50 text-amber-950"
                    : "border-emerald-200 bg-emerald-50 text-emerald-950"
              }`}
            >
              {syncResult.wasFullyLocked ? (
                <Lock className="mt-0.5 size-4 shrink-0 text-rose-700" />
              ) : syncResult.lockedCount > 0 ? (
                <AlertTriangle className="mt-0.5 size-4 shrink-0 text-amber-700" />
              ) : (
                <CheckCircle2 className="mt-0.5 size-4 shrink-0 text-emerald-700" />
              )}
              <div>
                <p className="font-bold">
                  {syncResult.wasFullyLocked
                    ? "Sinkronisasi Ditolak — Rapor Terkunci (423 Locked)"
                    : `Sinkronisasi selesai: ${syncResult.syncedCount} siswa diperbarui${
                        syncResult.lockedCount > 0
                          ? `, ${syncResult.lockedCount} siswa dilewati karena rapor sudah final`
                          : ""
                      }.`}
                </p>
                {syncResult.message && <p className="mt-0.5">{syncResult.message}</p>}
              </div>
            </div>
          )}

          <div className="overflow-hidden rounded-2xl border border-slate-200 bg-white">
            <div className="overflow-x-auto">
              <table className="w-full text-left text-xs">
                <thead className="sticky top-0 border-b border-slate-200 bg-slate-50/95 text-[11px] font-bold uppercase tracking-wider text-slate-500">
                  <tr>
                    <th className="px-4 py-3">Siswa</th>
                    <th className="px-3 py-3 text-right">Hadir</th>
                    <th className="px-3 py-3 text-right">Sakit</th>
                    <th className="px-3 py-3 text-right">Izin</th>
                    <th className="px-3 py-3 text-right">Alfa</th>
                    <th className="px-3 py-3 text-right">Total Hari</th>
                    <th className="px-4 py-3 text-right">Status Rapor</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-100">
                  {summaryQuery.isLoading ? (
                    <tr>
                      <td colSpan={7} className="px-4 py-10 text-center text-slate-500">
                        Memuat rekap kehadiran...
                      </td>
                    </tr>
                  ) : (summaryQuery.data?.data ?? []).length === 0 ? (
                    <tr>
                      <td colSpan={7} className="px-4 py-10 text-center text-slate-500">
                        Belum ada data rekap kehadiran untuk sumber ini.
                      </td>
                    </tr>
                  ) : (
                    (summaryQuery.data?.data ?? []).map((row) => {
                      const isLocked = row.report_locked || lockedSet.has(row.student_id);
                      return (
                        <tr key={row.student_id} className="hover:bg-slate-50/70">
                          <td className="px-4 py-2.5 font-semibold text-slate-900">
                            {row.student_name}
                            {row.nis ? (
                              <span className="ml-2 text-[11px] font-normal text-slate-500 tabular-nums">
                                ({row.nis})
                              </span>
                            ) : null}
                          </td>
                          <td className="px-3 py-2.5 text-right font-semibold text-emerald-700 tabular-nums">
                            {row.hadir}
                          </td>
                          <td className="px-3 py-2.5 text-right text-amber-800 tabular-nums">
                            {row.sakit}
                          </td>
                          <td className="px-3 py-2.5 text-right text-sky-800 tabular-nums">
                            {row.izin}
                          </td>
                          <td className="px-3 py-2.5 text-right font-semibold text-rose-700 tabular-nums">
                            {row.alfa}
                          </td>
                          <td className="px-3 py-2.5 text-right font-bold text-slate-900 tabular-nums">
                            {row.total_days}
                          </td>
                          <td className="px-4 py-2.5 text-right">
                            {isLocked ? (
                              <span className="inline-flex items-center gap-1 rounded-md border border-rose-200 bg-rose-50 px-2 py-0.5 text-[11px] font-bold text-rose-800">
                                <Lock className="size-3" />
                                Terkunci (Final)
                              </span>
                            ) : (
                              <span className="inline-flex rounded-md border border-emerald-200 bg-emerald-50 px-2 py-0.5 text-[11px] font-semibold text-emerald-800">
                                Siap Sinkron
                              </span>
                            )}
                          </td>
                        </tr>
                      );
                    })
                  )}
                </tbody>
              </table>
            </div>
          </div>
        </div>
      )}

      {/* Create Attendance Session Modal */}
      {createOpen && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/45 p-4 backdrop-blur-xs"
          role="dialog"
          aria-modal="true"
        >
          <div className="w-full max-w-md rounded-2xl border border-slate-200 bg-white shadow-xl">
            <div className="flex items-center justify-between border-b border-slate-200 px-5 py-4">
              <h3 className="text-base font-bold text-slate-900">Buat Sesi Presensi</h3>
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
                createSessionMutation.mutate();
              }}
              className="space-y-4 p-5"
            >
              <div>
                <label className="mb-1.5 block text-xs font-semibold text-slate-700">
                  Cakupan Presensi
                </label>
                <select
                  value={newScope}
                  onChange={(e) => setNewScope(e.target.value as LMSAttendanceScope)}
                  className="min-h-10 w-full rounded-xl border border-slate-300 bg-white px-3 py-2 text-sm"
                >
                  <option value="subject_session">Pertemuan Mata Pelajaran (Mapel Ini)</option>
                  {canSyncReport && (
                    <option value="homeroom_daily">Presensi Harian Rombel (Wali Kelas)</option>
                  )}
                </select>
              </div>
              <div className="grid grid-cols-2 gap-3">
                <div>
                  <label className="mb-1.5 block text-xs font-semibold text-slate-700">
                    Tanggal
                  </label>
                  <input
                    type="date"
                    value={newDate}
                    onChange={(e) => setNewDate(e.target.value)}
                    className="min-h-10 w-full rounded-xl border border-slate-300 px-3 py-2 text-sm tabular-nums"
                  />
                </div>
                <div>
                  <label className="mb-1.5 block text-xs font-semibold text-slate-700">
                    Pertemuan ke-
                  </label>
                  <input
                    type="number"
                    min={1}
                    value={newMeetingNo}
                    onChange={(e) => setNewMeetingNo(Number(e.target.value))}
                    className="min-h-10 w-full rounded-xl border border-slate-300 px-3 py-2 text-sm tabular-nums"
                  />
                </div>
              </div>
              <div>
                <label className="mb-1.5 block text-xs font-semibold text-slate-700">
                  Topik / Catatan Pertemuan (Opsional)
                </label>
                <input
                  type="text"
                  maxLength={255}
                  value={newTopic}
                  onChange={(e) => setNewTopic(e.target.value)}
                  placeholder="Contoh: Pembahasan Bab 2 & Diskusi Kelompok"
                  className="min-h-10 w-full rounded-xl border border-slate-300 px-3.5 py-2 text-sm"
                />
              </div>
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
    </div>
  );
}
