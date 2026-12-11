"use client";

import { useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "@/lib/api/client";
import { auth, isAdminLike, isStudentOrParent, normalizeRole, TEACHER_ROLES } from "@/lib/auth";
import {
  DAY_OF_WEEK_OPTIONS,
  formatScheduleClock,
  getDayLabel,
  getTodayIsoDayOfWeek,
} from "@/lib/jenjang";
import { useSchool } from "@/context/school-context";
import type { EntityId, ListResponse } from "@/types/api";
import { getEntityId } from "@/types/api";
import type {
  AcademicYearItem,
  ClassSchedule,
  CreateClassSchedulePayload,
  ScheduleConflictPayload,
  SemesterItem,
  TeachingAssignment,
  UpdateClassSchedulePayload,
} from "@/types/academic_ops";
import type { ClassItem } from "@/types/class";
import { subjectLabel } from "@/types/subject";
import type { Teacher } from "@/types/teacher";
import { teacherDisplayName } from "@/types/teacher";
import { Modal } from "@/components/ui/modal";
import { FieldError, getErrorMessage } from "@/components/ui/form-field";
import { FilterableSelect } from "@/components/ui/filterable-select";
import { useToast } from "@/components/ui/toast-provider";
import {
  AlertTriangle,
  CalendarClock,
  Clock,
  LayoutGrid,
  List,
  Loader2,
  MapPin,
  Pencil,
  Plus,
  RefreshCw,
  Trash2,
  UserRound,
} from "lucide-react";

type ScheduleFormState = {
  teaching_assignment_id: string;
  day_of_week: number;
  start_time: string;
  end_time: string;
  room: string;
};

type ConflictNotice = {
  conflictType: "teacher_clash" | "class_clash" | "unknown";
  conflictingScheduleId?: string;
  title: string;
  detail: string;
};

const emptyForm: ScheduleFormState = {
  teaching_assignment_id: "",
  day_of_week: 1,
  start_time: "07:30",
  end_time: "08:50",
  room: "",
};

function parseScheduleConflict(error: unknown): ConflictNotice | null {
  const res = (error as { response?: { status?: number; data?: ScheduleConflictPayload } })
    ?.response;
  if (res?.status !== 409) return null;
  const payload = res.data;
  const type = payload?.conflict_type;
  if (type === "teacher_clash") {
    return {
      conflictType: "teacher_clash",
      conflictingScheduleId: payload?.conflicting_schedule_id,
      title: "Bentrok Jadwal Guru",
      detail:
        payload?.error ||
        "Guru pengampu sudah memiliki jadwal mengajar pada rentang waktu dan hari yang sama.",
    };
  }
  if (type === "class_clash") {
    return {
      conflictType: "class_clash",
      conflictingScheduleId: payload?.conflicting_schedule_id,
      title: "Bentrok Jadwal Rombel",
      detail:
        payload?.error ||
        "Rombel ini sudah memiliki mata pelajaran lain pada rentang waktu dan hari yang sama.",
    };
  }
  return {
    conflictType: "unknown",
    conflictingScheduleId: payload?.conflicting_schedule_id,
    title: "Jadwal Bentrok",
    detail: payload?.error || "Slot waktu bertabrakan dengan jadwal lain yang sudah tersimpan.",
  };
}

export default function SchedulesPage() {
  const { selectedSchoolId } = useSchool();
  const queryClient = useQueryClient();
  const { showToast } = useToast();

  const role = auth.getRole();
  const username = auth.getUsername();
  const isTokenSession = auth.isTokenSession();
  const isSuperAdmin = role === "super_admin";
  const canWrite = isAdminLike(role) && !isTokenSession;
  const hideTeacherFilter = isStudentOrParent(role) || isTokenSession;
  const schoolQuery =
    isSuperAdmin && selectedSchoolId
      ? `&school_id=${encodeURIComponent(selectedSchoolId)}`
      : "";

  const [viewMode, setViewMode] = useState<"grid" | "list">("grid");
  const [selectedYearId, setSelectedYearId] = useState<string>("");
  const [selectedSemesterId, setSelectedSemesterId] = useState<string>("");
  const [classFilter, setClassFilter] = useState<string>("");
  const [teacherFilter, setTeacherFilter] = useState<string>("");
  const [dayFilter, setDayFilter] = useState<string>("");

  const [modalOpen, setModalOpen] = useState(false);
  const [editing, setEditing] = useState<ClassSchedule | null>(null);
  const [form, setForm] = useState<ScheduleFormState>(emptyForm);
  const [formError, setFormError] = useState<string | null>(null);
  const [conflictNotice, setConflictNotice] = useState<ConflictNotice | null>(null);
  const [highlightedConflictId, setHighlightedConflictId] = useState<string | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<ClassSchedule | null>(null);

  const todayDay = getTodayIsoDayOfWeek();

  const yearsQuery = useQuery({
    queryKey: ["sched-academic-years", selectedSchoolId],
    enabled: !isTokenSession,
    queryFn: async () =>
      (await api.get<ListResponse<AcademicYearItem>>(`/academic-years?offset=0&limit=100${schoolQuery}`)).data
        .data ?? [],
  });

  const semestersQuery = useQuery({
    queryKey: ["sched-semesters", selectedSchoolId],
    enabled: !isTokenSession,
    queryFn: async () =>
      (await api.get<ListResponse<SemesterItem>>(`/semesters?offset=0&limit=100${schoolQuery}`)).data
        .data ?? [],
  });

  const effectiveYearId = useMemo(() => {
    if (selectedYearId) return selectedYearId;
    const years = yearsQuery.data ?? [];
    const active = years.find((y) => y.is_active) ?? years[0];
    return active ? String(getEntityId(active)) : "";
  }, [selectedYearId, yearsQuery.data]);

  const semestersForYear = useMemo(() => {
    const all = semestersQuery.data ?? [];
    const matching = effectiveYearId
      ? all.filter((s) => String(s.academic_year_id ?? "") === effectiveYearId)
      : all;
    return (matching.length > 0 ? matching : all).sort((a, b) => a.order_no - b.order_no);
  }, [semestersQuery.data, effectiveYearId]);

  const effectiveSemesterId = useMemo(() => {
    if (
      selectedSemesterId &&
      semestersForYear.some((s) => String(getEntityId(s)) === selectedSemesterId)
    ) {
      return selectedSemesterId;
    }
    const active = semestersForYear.find((s) => s.is_active) ?? semestersForYear[0];
    return active ? String(getEntityId(active)) : "";
  }, [selectedSemesterId, semestersForYear]);

  const classesQuery = useQuery({
    queryKey: ["sched-classes", selectedSchoolId],
    enabled: !isTokenSession,
    queryFn: async () =>
      (await api.get<ListResponse<ClassItem>>(`/classes?offset=0&limit=300${schoolQuery}`)).data
        .data ?? [],
  });

  const teachersQuery = useQuery({
    queryKey: ["sched-teachers", selectedSchoolId],
    enabled: !hideTeacherFilter,
    queryFn: async () =>
      (
        await api.get<ListResponse<Teacher>>(
          `/teachers?offset=0&limit=300&fields=summary${schoolQuery}`,
        )
      ).data.data ?? [],
  });

  const teacherOptions = useMemo(
    () =>
      (teachersQuery.data ?? [])
        .filter((t) => {
          const norm = normalizeRole(t.role);
          return norm !== null && (TEACHER_ROLES as readonly string[]).includes(norm);
        })
        .sort((a, b) => teacherDisplayName(a).localeCompare(teacherDisplayName(b), "id-ID")),
    [teachersQuery.data],
  );

  // Active teaching assignments for modal picker (admin/super_admin only)
  const assignmentsQuery = useQuery({
    queryKey: ["sched-assignments", selectedSchoolId, effectiveYearId, effectiveSemesterId],
    enabled: canWrite && Boolean(effectiveYearId) && Boolean(effectiveSemesterId),
    queryFn: async () => {
      const params = new URLSearchParams({
        offset: "0",
        limit: "500",
        is_active: "true",
      });
      if (isSuperAdmin && selectedSchoolId) params.set("school_id", selectedSchoolId);
      if (effectiveYearId) params.set("academic_year_id", effectiveYearId);
      if (effectiveSemesterId) params.set("semester_id", effectiveSemesterId);
      const res = await api.get<ListResponse<TeachingAssignment>>(
        `/teaching-assignments?${params.toString()}`,
      );
      return res.data.data ?? [];
    },
  });

  const schedulesQuery = useQuery({
    queryKey: [
      "schedules",
      selectedSchoolId,
      role ?? "",
      username ?? "",
      effectiveYearId,
      effectiveSemesterId,
      classFilter,
      teacherFilter,
      dayFilter,
    ],
    queryFn: async () => {
      const params = new URLSearchParams({ offset: "0", limit: "500" });
      if (isSuperAdmin && selectedSchoolId) params.set("school_id", selectedSchoolId);
      if (effectiveYearId) params.set("academic_year_id", effectiveYearId);
      if (effectiveSemesterId) params.set("semester_id", effectiveSemesterId);
      if (classFilter) params.set("class_id", classFilter);
      if (teacherFilter) params.set("teacher_id", teacherFilter);
      if (dayFilter) params.set("day_of_week", dayFilter);
      const res = await api.get<ListResponse<ClassSchedule>>(`/schedules?${params.toString()}`);
      return res.data;
    },
  });

  const schedules = useMemo(() => schedulesQuery.data?.data ?? [], [schedulesQuery.data]);

  const schedulesByDay = useMemo(() => {
    const map = new Map<number, ClassSchedule[]>();
    for (const d of DAY_OF_WEEK_OPTIONS) {
      map.set(d.value, []);
    }
    for (const s of schedules) {
      const list = map.get(s.day_of_week) ?? [];
      list.push(s);
      map.set(s.day_of_week, list);
    }
    for (const [, list] of map) {
      list.sort((a, b) => a.start_time.localeCompare(b.start_time));
    }
    return map;
  }, [schedules]);

  const assignmentPickerOptions = useMemo(
    () =>
      (assignmentsQuery.data ?? []).map((ta) => ({
        value: ta.id,
        label: `${ta.class?.name ?? "Rombel"} · ${subjectLabel(ta.subject)} — ${ta.teacher ? teacherDisplayName(ta.teacher) : "-"}`,
      })),
    [assignmentsQuery.data],
  );

  const createMutation = useMutation({
    mutationFn: (payload: CreateClassSchedulePayload) => api.post("/schedules", payload),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["schedules"] });
      setModalOpen(false);
      setConflictNotice(null);
      setHighlightedConflictId(null);
      setFormError(null);
      showToast("Jadwal pelajaran ditambahkan", "success");
    },
    onError: (err: unknown) => {
      const conflict = parseScheduleConflict(err);
      if (conflict) {
        setConflictNotice(conflict);
        setHighlightedConflictId(conflict.conflictingScheduleId ?? null);
        showToast(conflict.title, "error");
        return;
      }
      const msg = getErrorMessage(err, "Gagal menambah jadwal pelajaran");
      setFormError(msg);
      showToast(msg, "error");
    },
  });

  const updateMutation = useMutation({
    mutationFn: ({ id, payload }: { id: EntityId; payload: UpdateClassSchedulePayload }) =>
      api.put(`/schedules/${id}`, payload),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["schedules"] });
      setModalOpen(false);
      setEditing(null);
      setConflictNotice(null);
      setHighlightedConflictId(null);
      setFormError(null);
      showToast("Jadwal pelajaran diperbarui", "success");
    },
    onError: (err: unknown) => {
      const conflict = parseScheduleConflict(err);
      if (conflict) {
        setConflictNotice(conflict);
        setHighlightedConflictId(conflict.conflictingScheduleId ?? null);
        showToast(conflict.title, "error");
        return;
      }
      const msg = getErrorMessage(err, "Gagal memperbarui jadwal pelajaran");
      setFormError(msg);
      showToast(msg, "error");
    },
  });

  const deleteMutation = useMutation({
    mutationFn: (id: EntityId) => api.delete(`/schedules/${id}`),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["schedules"] });
      setDeleteTarget(null);
      showToast("Jadwal pelajaran dihapus", "success");
    },
    onError: (err: unknown) =>
      showToast(getErrorMessage(err, "Gagal menghapus jadwal pelajaran"), "error"),
  });

  const openCreateModal = (dayOfWeek = 1) => {
    setEditing(null);
    setFormError(null);
    setConflictNotice(null);
    setForm({
      ...emptyForm,
      day_of_week: dayOfWeek,
    });
    setModalOpen(true);
  };

  const openEditModal = (item: ClassSchedule) => {
    setEditing(item);
    setFormError(null);
    setConflictNotice(null);
    setForm({
      teaching_assignment_id: item.teaching_assignment_id,
      day_of_week: item.day_of_week,
      start_time: formatScheduleClock(item.start_time),
      end_time: formatScheduleClock(item.end_time),
      room: item.room ?? "",
    });
    setModalOpen(true);
  };

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    setFormError(null);
    setConflictNotice(null);
    if (!form.teaching_assignment_id) {
      setFormError("Pilih penugasan guru & mata pelajaran terlebih dahulu.");
      return;
    }
    if (form.end_time <= form.start_time) {
      setFormError("Jam selesai harus lebih lambat daripada jam mulai.");
      return;
    }

    if (editing) {
      const raw: UpdateClassSchedulePayload = {
        teaching_assignment_id: form.teaching_assignment_id,
        day_of_week: form.day_of_week,
        start_time: form.start_time,
        end_time: form.end_time,
        room: form.room.trim(),
        school_id: selectedSchoolId || undefined,
      };
      updateMutation.mutate({
        id: editing.id,
        payload: auth.stripSchoolId(
          raw as unknown as Record<string, unknown>,
        ) as UpdateClassSchedulePayload,
      });
    } else {
      const raw: CreateClassSchedulePayload = {
        teaching_assignment_id: form.teaching_assignment_id,
        day_of_week: form.day_of_week,
        start_time: form.start_time,
        end_time: form.end_time,
        room: form.room.trim(),
        school_id: selectedSchoolId || undefined,
      };
      createMutation.mutate(
        auth.stripSchoolId(raw as unknown as Record<string, unknown>) as CreateClassSchedulePayload,
      );
    }
  };

  const visibleDays = dayFilter
    ? DAY_OF_WEEK_OPTIONS.filter((d) => String(d.value) === dayFilter)
    : DAY_OF_WEEK_OPTIONS;

  return (
    <div className="space-y-5">
      {/* Header */}
      <div className="flex flex-col gap-3 sm:flex-row sm:items-end sm:justify-between">
        <div>
          <h1 className="text-2xl font-bold tracking-tight text-slate-900">
            Jadwal Pelajaran Mingguan
          </h1>
          <p className="mt-0.5 text-sm text-slate-600">
            {canWrite
              ? "Susun jadwal Senin–Sabtu per rombel dengan deteksi otomatis bentrok guru dan kelas."
              : "Jadwal pelajaran mingguan aktif untuk semester berjalan."}
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <div
            className="inline-flex rounded-xl border border-slate-200 bg-white p-1"
            role="group"
            aria-label="Mode tampilan jadwal"
          >
            <button
              type="button"
              onClick={() => setViewMode("grid")}
              className={`inline-flex min-h-8 items-center gap-1.5 rounded-lg px-3 py-1 text-xs font-semibold transition ${
                viewMode === "grid"
                  ? "bg-slate-900 text-white"
                  : "text-slate-600 hover:text-slate-900"
              }`}
            >
              <LayoutGrid className="size-3.5" /> Grid
            </button>
            <button
              type="button"
              onClick={() => setViewMode("list")}
              className={`inline-flex min-h-8 items-center gap-1.5 rounded-lg px-3 py-1 text-xs font-semibold transition ${
                viewMode === "list"
                  ? "bg-slate-900 text-white"
                  : "text-slate-600 hover:text-slate-900"
              }`}
            >
              <List className="size-3.5" /> Daftar
            </button>
          </div>

          {canWrite && (
            <button
              type="button"
              onClick={() => openCreateModal(1)}
              className="inline-flex min-h-10 items-center gap-2 rounded-xl bg-indigo-600 px-4 py-2 text-sm font-semibold text-white transition hover:bg-indigo-700"
            >
              <Plus className="size-4" /> Tambah Jadwal
            </button>
          )}
        </div>
      </div>

      {/* Filters */}
      <section className="rounded-2xl border border-slate-200 bg-white p-4">
        <div
          className={`grid grid-cols-1 gap-3 sm:grid-cols-2 ${
            isTokenSession
              ? "lg:grid-cols-1 max-w-xs"
              : hideTeacherFilter
                ? "lg:grid-cols-4"
                : "lg:grid-cols-5"
          }`}
        >
          {!isTokenSession && (
            <>
              <label className="grid gap-1 text-xs font-semibold text-slate-600">
                Tahun Ajaran
                <select
                  value={effectiveYearId}
                  onChange={(e) => {
                    setSelectedYearId(e.target.value);
                    setSelectedSemesterId("");
                  }}
                  className="min-h-10 rounded-xl border border-slate-200 bg-white px-3 py-2 text-sm font-medium text-slate-800 outline-none focus:border-indigo-500"
                >
                  {(yearsQuery.data ?? []).map((y) => (
                    <option key={getEntityId(y)} value={String(getEntityId(y))}>
                      {y.year}
                      {y.is_active ? " (Aktif)" : ""}
                    </option>
                  ))}
                </select>
              </label>

              <label className="grid gap-1 text-xs font-semibold text-slate-600">
                Semester
                <select
                  value={effectiveSemesterId}
                  onChange={(e) => setSelectedSemesterId(e.target.value)}
                  className="min-h-10 rounded-xl border border-slate-200 bg-white px-3 py-2 text-sm font-medium text-slate-800 outline-none focus:border-indigo-500"
                >
                  {semestersForYear.map((s) => (
                    <option key={getEntityId(s)} value={String(getEntityId(s))}>
                      Semester {s.order_no} ({s.name})
                    </option>
                  ))}
                </select>
              </label>

              <label className="grid gap-1 text-xs font-semibold text-slate-600">
                Rombel / Kelas
                <select
                  value={classFilter}
                  onChange={(e) => setClassFilter(e.target.value)}
                  className="min-h-10 rounded-xl border border-slate-200 bg-white px-3 py-2 text-sm font-medium text-slate-800 outline-none focus:border-indigo-500"
                >
                  <option value="">Semua Rombel</option>
                  {(classesQuery.data ?? []).map((c) => (
                    <option key={getEntityId(c)} value={String(getEntityId(c))}>
                      {c.name}
                    </option>
                  ))}
                </select>
              </label>
            </>
          )}

          {!hideTeacherFilter && (
            <label className="grid gap-1 text-xs font-semibold text-slate-600">
              Guru Pengampu
              <select
                value={teacherFilter}
                onChange={(e) => setTeacherFilter(e.target.value)}
                className="min-h-10 rounded-xl border border-slate-200 bg-white px-3 py-2 text-sm font-medium text-slate-800 outline-none focus:border-indigo-500"
              >
                <option value="">Semua Guru</option>
                {teacherOptions.map((t) => (
                  <option key={getEntityId(t)} value={String(getEntityId(t))}>
                    {teacherDisplayName(t)}
                  </option>
                ))}
              </select>
            </label>
          )}

          <label className="grid gap-1 text-xs font-semibold text-slate-600">
            Hari
            <select
              value={dayFilter}
              onChange={(e) => setDayFilter(e.target.value)}
              className="min-h-10 rounded-xl border border-slate-200 bg-white px-3 py-2 text-sm font-medium text-slate-800 outline-none focus:border-indigo-500"
            >
              <option value="">Senin – Sabtu</option>
              {DAY_OF_WEEK_OPTIONS.map((d) => (
                <option key={d.value} value={String(d.value)}>
                  {d.label}
                </option>
              ))}
            </select>
          </label>
        </div>
      </section>

      {/* Main Content */}
      {schedulesQuery.isLoading ? (
        <div className="grid gap-4 md:grid-cols-3 xl:grid-cols-6">
          {Array.from({ length: 6 }).map((_, i) => (
            <div key={i} className="h-64 animate-pulse rounded-2xl border border-slate-200 bg-white" />
          ))}
        </div>
      ) : schedulesQuery.isError ? (
        <div className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-rose-200 bg-rose-50 px-5 py-4 text-sm text-rose-800">
          <div className="flex items-center gap-2.5">
            <AlertTriangle className="size-4 shrink-0 text-rose-600" />
            <span>Gagal memuat jadwal pelajaran.</span>
          </div>
          <button
            type="button"
            onClick={() => void schedulesQuery.refetch()}
            className="inline-flex min-h-9 items-center gap-1.5 rounded-lg border border-rose-300 bg-white px-3 py-1.5 text-xs font-semibold text-rose-800 hover:bg-rose-100"
          >
            <RefreshCw className="size-3.5" /> Muat Ulang
          </button>
        </div>
      ) : viewMode === "grid" ? (
        <div
          className={`grid gap-4 ${
            visibleDays.length === 1
              ? "grid-cols-1 max-w-2xl"
              : "grid-cols-1 md:grid-cols-2 xl:grid-cols-3 2xl:grid-cols-6"
          }`}
        >
          {visibleDays.map((day) => {
            const items = schedulesByDay.get(day.value) ?? [];
            const isToday = day.value === todayDay;
            return (
              <section
                key={day.value}
                className={`flex flex-col overflow-hidden rounded-2xl border bg-white ${
                  isToday ? "border-emerald-300 ring-1 ring-emerald-100" : "border-slate-200"
                }`}
              >
                <div
                  className={`flex items-center justify-between border-b px-3.5 py-2.5 ${
                    isToday
                      ? "border-emerald-200 bg-emerald-50/70"
                      : "border-slate-100 bg-slate-50/80"
                  }`}
                >
                  <div className="flex items-center gap-2">
                    <h2 className="text-sm font-bold text-slate-900">{day.label}</h2>
                    {isToday && (
                      <span className="rounded-md bg-emerald-700 px-1.5 py-0.5 text-[10px] font-bold text-white">
                        Hari Ini
                      </span>
                    )}
                  </div>
                  <div className="flex items-center gap-1.5">
                    <span className="text-xs font-semibold text-slate-500 tabular-nums">
                      {items.length}
                    </span>
                    {canWrite && (
                      <button
                        type="button"
                        onClick={() => openCreateModal(day.value)}
                        title={`Tambah jadwal hari ${day.label}`}
                        className="inline-flex size-6 items-center justify-center rounded-md border border-slate-200 bg-white text-slate-600 transition hover:border-indigo-300 hover:text-indigo-700"
                      >
                        <Plus className="size-3.5" />
                      </button>
                    )}
                  </div>
                </div>

                <div className="flex-1 space-y-2.5 p-3">
                  {items.length === 0 ? (
                    <div className="py-8 text-center text-xs text-slate-400">
                      Tidak ada jadwal
                    </div>
                  ) : (
                    items.map((item) => {
                      const isConflict = highlightedConflictId === item.id;
                      const subjectTitle = subjectLabel(item.teaching_assignment?.subject);
                      return (
                        <article
                          key={item.id}
                          className={`rounded-xl border p-3 transition ${
                            isConflict
                              ? "border-rose-400 bg-rose-50 ring-2 ring-rose-200"
                              : "border-slate-200/90 bg-slate-50/50 hover:border-indigo-200 hover:bg-white"
                          }`}
                        >
                          <div className="flex items-center justify-between gap-2">
                            <span className="inline-flex items-center gap-1 text-xs font-bold text-indigo-700 tabular-nums">
                              <Clock className="size-3 shrink-0" />
                              {formatScheduleClock(item.start_time)}–
                              {formatScheduleClock(item.end_time)}
                            </span>
                            {item.class?.name && (
                              <span className="rounded-md border border-slate-200 bg-white px-1.5 py-0.5 text-[11px] font-semibold text-slate-700">
                                {item.class.name}
                              </span>
                            )}
                          </div>

                          <div className="mt-1.5 text-sm font-bold leading-snug text-slate-900">
                            {subjectTitle}
                          </div>

                          <div className="mt-1.5 space-y-0.5 text-xs text-slate-600">
                            <div className="flex items-center gap-1.5 truncate">
                              <UserRound className="size-3 shrink-0 text-slate-400" />
                              <span className="truncate">
                                {item.teacher ? teacherDisplayName(item.teacher) : "-"}
                              </span>
                            </div>
                            {item.room && (
                              <div className="flex items-center gap-1.5 truncate text-slate-500">
                                <MapPin className="size-3 shrink-0 text-slate-400" />
                                <span className="truncate">{item.room}</span>
                              </div>
                            )}
                          </div>

                          {canWrite && (
                            <div className="mt-2.5 flex justify-end gap-1 border-t border-slate-200/70 pt-2">
                              <button
                                type="button"
                                onClick={() => openEditModal(item)}
                                className="inline-flex items-center gap-1 rounded-md border border-slate-200 bg-white px-2 py-1 text-[11px] font-medium text-slate-700 hover:bg-slate-100"
                              >
                                <Pencil className="size-3" /> Edit
                              </button>
                              <button
                                type="button"
                                onClick={() => setDeleteTarget(item)}
                                className="inline-flex items-center gap-1 rounded-md border border-rose-200 bg-rose-50 px-2 py-1 text-[11px] font-medium text-rose-700 hover:bg-rose-100"
                              >
                                <Trash2 className="size-3" /> Hapus
                              </button>
                            </div>
                          )}
                        </article>
                      );
                    })
                  )}
                </div>
              </section>
            );
          })}
        </div>
      ) : (
        <div className="overflow-hidden rounded-2xl border border-slate-200 bg-white">
          <div className="overflow-x-auto">
            <table className="min-w-full text-left text-sm">
              <thead className="sticky top-0 z-10 border-b border-slate-200 bg-slate-50/95 backdrop-blur">
                <tr>
                  <th className="px-4 py-3 text-xs font-semibold uppercase tracking-wide text-slate-500">
                    Hari
                  </th>
                  <th className="px-4 py-3 text-xs font-semibold uppercase tracking-wide text-slate-500">
                    Waktu
                  </th>
                  <th className="px-4 py-3 text-xs font-semibold uppercase tracking-wide text-slate-500">
                    Rombel
                  </th>
                  <th className="px-4 py-3 text-xs font-semibold uppercase tracking-wide text-slate-500">
                    Mata Pelajaran
                  </th>
                  <th className="px-4 py-3 text-xs font-semibold uppercase tracking-wide text-slate-500">
                    Guru Pengampu
                  </th>
                  <th className="px-4 py-3 text-xs font-semibold uppercase tracking-wide text-slate-500">
                    Ruang
                  </th>
                  {canWrite && (
                    <th className="px-4 py-3 text-right text-xs font-semibold uppercase tracking-wide text-slate-500">
                      Aksi
                    </th>
                  )}
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {schedules.length === 0 ? (
                  <tr>
                    <td colSpan={canWrite ? 7 : 6} className="px-4 py-12 text-center">
                      <CalendarClock className="mx-auto size-8 text-slate-300" />
                      <div className="mt-2 text-sm font-semibold text-slate-800">
                        Belum ada jadwal pelajaran
                      </div>
                    </td>
                  </tr>
                ) : (
                  schedules.map((item) => (
                    <tr
                      key={item.id}
                      className={`transition hover:bg-slate-50/70 ${
                        highlightedConflictId === item.id ? "bg-rose-50" : ""
                      }`}
                    >
                      <td className="px-4 py-3 font-semibold text-slate-900">
                        {getDayLabel(item.day_of_week)}
                      </td>
                      <td className="px-4 py-3 font-semibold text-indigo-700 tabular-nums whitespace-nowrap">
                        {formatScheduleClock(item.start_time)} – {formatScheduleClock(item.end_time)}
                      </td>
                      <td className="px-4 py-3 font-medium text-slate-800">
                        {item.class?.name ?? "-"}
                      </td>
                      <td className="px-4 py-3 font-medium text-slate-900">
                        {subjectLabel(item.teaching_assignment?.subject)}
                      </td>
                      <td className="px-4 py-3 text-slate-700">
                        {item.teacher ? teacherDisplayName(item.teacher) : "-"}
                      </td>
                      <td className="px-4 py-3 text-slate-600">{item.room || "-"}</td>
                      {canWrite && (
                        <td className="px-4 py-3 text-right">
                          <div className="inline-flex gap-1.5">
                            <button
                              type="button"
                              onClick={() => openEditModal(item)}
                              className="inline-flex items-center gap-1 rounded-lg border border-slate-300 px-2.5 py-1.5 text-xs font-medium text-slate-700 hover:bg-slate-100"
                            >
                              <Pencil className="size-3" /> Edit
                            </button>
                            <button
                              type="button"
                              onClick={() => setDeleteTarget(item)}
                              className="inline-flex items-center gap-1 rounded-lg border border-rose-200 bg-rose-50 px-2.5 py-1.5 text-xs font-medium text-rose-700 hover:bg-rose-100"
                            >
                              <Trash2 className="size-3" /> Hapus
                            </button>
                          </div>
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

      {/* Modal Tambah / Edit Jadwal */}
      <Modal
        open={modalOpen}
        title={editing ? "Ubah Jadwal Pelajaran" : "Tambah Jadwal Pelajaran"}
        onClose={() => {
          setModalOpen(false);
          setConflictNotice(null);
        }}
      >
        <form onSubmit={handleSubmit} className="space-y-4">
          {conflictNotice && (
            <div
              role="alert"
              className="flex items-start gap-3 rounded-xl border border-rose-300 bg-rose-50 p-3.5 text-rose-950"
            >
              <AlertTriangle className="mt-0.5 size-5 shrink-0 text-rose-600" />
              <div className="min-w-0 space-y-1">
                <div className="flex flex-wrap items-center gap-2">
                  <span className="text-sm font-bold text-rose-900">{conflictNotice.title}</span>
                  <span className="rounded-md bg-rose-200/80 px-1.5 py-0.5 font-mono text-[10px] font-bold text-rose-900">
                    {conflictNotice.conflictType === "teacher_clash"
                      ? "TEACHER_CLASH"
                      : conflictNotice.conflictType === "class_clash"
                        ? "CLASS_CLASH"
                        : "409_CONFLICT"}
                  </span>
                </div>
                <p className="text-xs leading-relaxed text-rose-800">{conflictNotice.detail}</p>
                <p className="text-[11px] font-medium text-rose-700">
                  Ubah hari, rentang jam, atau penugasan guru agar tidak bertabrakan.
                </p>
              </div>
            </div>
          )}

          <FieldError id="sched-form-error" message={formError} />

          <label className="grid gap-1.5 text-sm font-medium text-slate-700">
            Penugasan (Rombel · Mapel — Guru)
            <FilterableSelect
              value={form.teaching_assignment_id}
              onChange={(val) => setForm((p) => ({ ...p, teaching_assignment_id: val }))}
              options={assignmentPickerOptions}
              placeholder={
                assignmentPickerOptions.length === 0
                  ? "Belum ada penugasan aktif pada semester ini"
                  : "Pilih penugasan guru & mapel"
              }
              filterPlaceholder="Cari rombel, mapel, atau guru..."
              required
            />
          </label>

          <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-3">
            <label className="grid gap-1.5 text-sm font-medium text-slate-700">
              Hari
              <select
                value={form.day_of_week}
                onChange={(e) => setForm((p) => ({ ...p, day_of_week: Number(e.target.value) }))}
                className="min-h-11 rounded-xl border border-slate-200 bg-white px-3 py-2.5 text-sm outline-none focus:border-indigo-500"
              >
                {DAY_OF_WEEK_OPTIONS.map((d) => (
                  <option key={d.value} value={d.value}>
                    {d.label}
                  </option>
                ))}
              </select>
            </label>

            <label className="grid gap-1.5 text-sm font-medium text-slate-700">
              Jam Mulai
              <input
                type="time"
                value={form.start_time}
                onChange={(e) => setForm((p) => ({ ...p, start_time: e.target.value }))}
                required
                className="min-h-11 rounded-xl border border-slate-200 px-3 py-2.5 text-sm tabular-nums outline-none focus:border-indigo-500"
              />
            </label>

            <label className="grid gap-1.5 text-sm font-medium text-slate-700">
              Jam Selesai
              <input
                type="time"
                value={form.end_time}
                onChange={(e) => setForm((p) => ({ ...p, end_time: e.target.value }))}
                required
                className="min-h-11 rounded-xl border border-slate-200 px-3 py-2.5 text-sm tabular-nums outline-none focus:border-indigo-500"
              />
            </label>
          </div>

          <label className="grid gap-1.5 text-sm font-medium text-slate-700">
            Ruang / Laboratorium (Opsional)
            <input
              type="text"
              value={form.room}
              onChange={(e) => setForm((p) => ({ ...p, room: e.target.value }))}
              placeholder="Contoh: Ruang 7A, Lab IPA, Lab Komputer"
              className="min-h-11 rounded-xl border border-slate-200 px-3 py-2.5 text-sm outline-none focus:border-indigo-500"
            />
          </label>

          <div className="flex justify-end gap-2 border-t border-slate-100 pt-3">
            <button
              type="button"
              onClick={() => {
                setModalOpen(false);
                setConflictNotice(null);
              }}
              className="min-h-10 rounded-xl border border-slate-200 px-4 py-2 text-sm font-medium text-slate-700 hover:bg-slate-50"
            >
              Batal
            </button>
            <button
              type="submit"
              disabled={createMutation.isPending || updateMutation.isPending}
              className="inline-flex min-h-10 items-center gap-2 rounded-xl bg-indigo-600 px-4 py-2 text-sm font-semibold text-white hover:bg-indigo-700 disabled:opacity-60"
            >
              {(createMutation.isPending || updateMutation.isPending) && (
                <Loader2 className="size-4 animate-spin" />
              )}
              {editing ? "Simpan Perubahan" : "Simpan Jadwal"}
            </button>
          </div>
        </form>
      </Modal>

      {/* Modal Hapus */}
      <Modal
        open={!!deleteTarget}
        title="Hapus Jadwal Pelajaran"
        onClose={() => setDeleteTarget(null)}
      >
        {deleteTarget && (
          <div className="space-y-4">
            <p className="text-sm text-slate-700">
              Hapus slot{" "}
              <span className="font-semibold text-slate-900">
                {getDayLabel(deleteTarget.day_of_week)}{" "}
                {formatScheduleClock(deleteTarget.start_time)}–
                {formatScheduleClock(deleteTarget.end_time)}
              </span>{" "}
              untuk{" "}
              <span className="font-semibold text-slate-900">
                {subjectLabel(deleteTarget.teaching_assignment?.subject)} (
                {deleteTarget.class?.name ?? "-"})
              </span>
              ?
            </p>
            <div className="flex justify-end gap-2">
              <button
                type="button"
                onClick={() => setDeleteTarget(null)}
                className="min-h-10 rounded-xl border border-slate-200 px-4 py-2 text-sm font-medium text-slate-700 hover:bg-slate-50"
              >
                Batal
              </button>
              <button
                type="button"
                disabled={deleteMutation.isPending}
                onClick={() => deleteMutation.mutate(deleteTarget.id)}
                className="min-h-10 rounded-xl bg-rose-600 px-4 py-2 text-sm font-semibold text-white hover:bg-rose-700 disabled:opacity-60"
              >
                Hapus
              </button>
            </div>
          </div>
        )}
      </Modal>
    </div>
  );
}
