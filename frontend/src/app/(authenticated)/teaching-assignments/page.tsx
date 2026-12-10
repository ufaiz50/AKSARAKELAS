"use client";

import { useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "@/lib/api/client";
import {
  auth,
  getRoleLabel,
  isAdminLike,
  normalizeRole,
  TEACHER_ROLES,
} from "@/lib/auth";
import { getSubjectGroupMeta } from "@/lib/jenjang";
import { useRoleGuard } from "@/hooks/use-role-guard";
import { useSchool } from "@/context/school-context";
import type { EntityId, ListResponse } from "@/types/api";
import { getEntityId } from "@/types/api";
import type {
  AcademicYearItem,
  CreateTeachingAssignmentPayload,
  SemesterItem,
  TeachingAssignment,
  UpdateTeachingAssignmentPayload,
} from "@/types/academic_ops";
import type { ClassItem } from "@/types/class";
import type { SubjectItem } from "@/types/subject";
import { subjectLabel } from "@/types/subject";
import type { Teacher } from "@/types/teacher";
import { teacherDisplayName } from "@/types/teacher";
import { Modal } from "@/components/ui/modal";
import { FieldError, getErrorMessage } from "@/components/ui/form-field";
import { FilterableSelect } from "@/components/ui/filterable-select";
import { useToast } from "@/components/ui/toast-provider";
import {
  AlertTriangle,
  Briefcase,
  CheckCircle2,
  Loader2,
  Pencil,
  Plus,
  RefreshCw,
  Trash2,
} from "lucide-react";

type CreateAssignmentForm = {
  academic_year_id: string;
  semester_id: string;
  class_id: string;
  subject_id: string;
  teacher_id: string;
  is_active: boolean;
};

type EditAssignmentForm = {
  teacher_id: string;
  is_active: boolean;
};

function getConflictAwareError(error: unknown, fallback: string): string {
  const status = (error as { response?: { status?: number } })?.response?.status;
  if (status === 409) {
    return "Slot penugasan sudah terisi: mata pelajaran dan rombel ini sudah memiliki guru pengampu pada semester terpilih.";
  }
  if (status === 402) {
    return "Masa aktif langganan sekolah telah berakhir (Mode Baca Saja).";
  }
  return getErrorMessage(error, fallback);
}

export default function TeachingAssignmentsPage() {
  useRoleGuard(["super_admin", "admin", "kepsek", "wali_kelas", "guru_mapel"]);
  const { selectedSchoolId } = useSchool();
  const queryClient = useQueryClient();
  const { showToast } = useToast();

  const role = auth.getRole();
  const username = auth.getUsername();
  const isSuperAdmin = role === "super_admin";
  const canWrite = isAdminLike(role);
  const schoolQuery =
    isSuperAdmin && selectedSchoolId
      ? `&school_id=${encodeURIComponent(selectedSchoolId)}`
      : "";

  const [selectedYearId, setSelectedYearId] = useState<string>("");
  const [selectedSemesterId, setSelectedSemesterId] = useState<string>("");
  const [classFilter, setClassFilter] = useState<string>("");
  const [subjectFilter, setSubjectFilter] = useState<string>("");
  const [teacherFilter, setTeacherFilter] = useState<string>("");
  const [statusFilter, setStatusFilter] = useState<"all" | "true" | "false">("all");

  const [createOpen, setCreateOpen] = useState(false);
  const [createForm, setCreateForm] = useState<CreateAssignmentForm>({
    academic_year_id: "",
    semester_id: "",
    class_id: "",
    subject_id: "",
    teacher_id: "",
    is_active: true,
  });
  const [createError, setCreateError] = useState<string | null>(null);

  const [editTarget, setEditTarget] = useState<TeachingAssignment | null>(null);
  const [editForm, setEditForm] = useState<EditAssignmentForm>({
    teacher_id: "",
    is_active: true,
  });
  const [editError, setEditError] = useState<string | null>(null);

  const [deleteTarget, setDeleteTarget] = useState<TeachingAssignment | null>(null);

  const yearsQuery = useQuery({
    queryKey: ["ta-academic-years", selectedSchoolId],
    queryFn: async () =>
      (await api.get<ListResponse<AcademicYearItem>>(`/academic-years?offset=0&limit=100${schoolQuery}`)).data
        .data ?? [],
  });

  const semestersQuery = useQuery({
    queryKey: ["ta-semesters", selectedSchoolId],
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

  const semestersForEffectiveYear = useMemo(() => {
    const all = semestersQuery.data ?? [];
    const matching = effectiveYearId
      ? all.filter((s) => String(s.academic_year_id ?? "") === effectiveYearId)
      : all;
    return (matching.length > 0 ? matching : all).sort((a, b) => a.order_no - b.order_no);
  }, [semestersQuery.data, effectiveYearId]);

  const effectiveSemesterId = useMemo(() => {
    if (
      selectedSemesterId &&
      semestersForEffectiveYear.some((s) => String(getEntityId(s)) === selectedSemesterId)
    ) {
      return selectedSemesterId;
    }
    const active =
      semestersForEffectiveYear.find((s) => s.is_active) ?? semestersForEffectiveYear[0];
    return active ? String(getEntityId(active)) : "";
  }, [selectedSemesterId, semestersForEffectiveYear]);

  const classesQuery = useQuery({
    queryKey: ["ta-classes", selectedSchoolId],
    queryFn: async () =>
      (await api.get<ListResponse<ClassItem>>(`/classes?offset=0&limit=300${schoolQuery}`)).data
        .data ?? [],
  });

  const subjectsQuery = useQuery({
    queryKey: ["ta-subjects", selectedSchoolId],
    queryFn: async () =>
      (
        await api.get<ListResponse<SubjectItem>>(
          `/subjects?offset=0&limit=500&roots_only=true${schoolQuery}`,
        )
      ).data.data ?? [],
  });

  const teachersQuery = useQuery({
    queryKey: ["ta-teachers", selectedSchoolId],
    queryFn: async () =>
      (
        await api.get<ListResponse<Teacher>>(
          `/teachers?offset=0&limit=300&fields=summary${schoolQuery}`,
        )
      ).data.data ?? [],
  });

  const assignableTeachers = useMemo(
    () =>
      (teachersQuery.data ?? [])
        .filter((t) => {
          const norm = normalizeRole(t.role);
          return norm !== null && (TEACHER_ROLES as readonly string[]).includes(norm);
        })
        .sort((a, b) => teacherDisplayName(a).localeCompare(teacherDisplayName(b), "id-ID")),
    [teachersQuery.data],
  );

  const assignmentsQuery = useQuery({
    queryKey: [
      "teaching-assignments",
      selectedSchoolId,
      role ?? "",
      username ?? "",
      effectiveYearId,
      effectiveSemesterId,
      classFilter,
      subjectFilter,
      teacherFilter,
      statusFilter,
    ],
    queryFn: async () => {
      const params = new URLSearchParams({ offset: "0", limit: "500" });
      if (isSuperAdmin && selectedSchoolId) params.set("school_id", selectedSchoolId);
      if (effectiveYearId) params.set("academic_year_id", effectiveYearId);
      if (effectiveSemesterId) params.set("semester_id", effectiveSemesterId);
      if (classFilter) params.set("class_id", classFilter);
      if (subjectFilter) params.set("subject_id", subjectFilter);
      if (teacherFilter) params.set("teacher_id", teacherFilter);
      if (statusFilter !== "all") params.set("is_active", statusFilter);
      const res = await api.get<ListResponse<TeachingAssignment>>(
        `/teaching-assignments?${params.toString()}`,
      );
      return res.data;
    },
  });

  const assignments = useMemo(() => assignmentsQuery.data?.data ?? [], [assignmentsQuery.data]);

  const metrics = useMemo(() => {
    const activeItems = assignments.filter((a) => a.is_active);
    const uniqueClasses = new Set(activeItems.map((a) => a.class_id)).size;
    const uniqueTeachers = new Set(activeItems.map((a) => a.teacher_id)).size;
    return {
      total: assignments.length,
      active: activeItems.length,
      classes: uniqueClasses,
      teachers: uniqueTeachers,
    };
  }, [assignments]);

  const createMutation = useMutation({
    mutationFn: (payload: CreateTeachingAssignmentPayload) =>
      api.post("/teaching-assignments", payload),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["teaching-assignments"] });
      queryClient.invalidateQueries({ queryKey: ["schedules"] });
      setCreateOpen(false);
      setCreateError(null);
      showToast("Penugasan guru berhasil ditambahkan", "success");
    },
    onError: (err: unknown) => {
      const msg = getConflictAwareError(err, "Gagal membuat penugasan guru");
      setCreateError(msg);
      showToast(msg, "error");
    },
  });

  const updateMutation = useMutation({
    mutationFn: ({ id, payload }: { id: EntityId; payload: UpdateTeachingAssignmentPayload }) =>
      api.put(`/teaching-assignments/${id}`, payload),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["teaching-assignments"] });
      queryClient.invalidateQueries({ queryKey: ["schedules"] });
      setEditTarget(null);
      setEditError(null);
      showToast("Penugasan guru diperbarui", "success");
    },
    onError: (err: unknown) => {
      const msg = getConflictAwareError(err, "Gagal memperbarui penugasan guru");
      setEditError(msg);
      showToast(msg, "error");
    },
  });

  const deleteMutation = useMutation({
    mutationFn: (id: EntityId) => api.delete(`/teaching-assignments/${id}`),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["teaching-assignments"] });
      queryClient.invalidateQueries({ queryKey: ["schedules"] });
      setDeleteTarget(null);
      showToast("Penugasan guru dihapus (termasuk jadwal terkait)", "success");
    },
    onError: (err: unknown) =>
      showToast(getConflictAwareError(err, "Gagal menghapus penugasan"), "error"),
  });

  const openCreateModal = () => {
    setCreateError(null);
    setCreateForm({
      academic_year_id: effectiveYearId,
      semester_id: effectiveSemesterId,
      class_id: classFilter,
      subject_id: subjectFilter,
      teacher_id: teacherFilter,
      is_active: true,
    });
    setCreateOpen(true);
  };

  const openEditModal = (item: TeachingAssignment) => {
    setEditError(null);
    setEditTarget(item);
    setEditForm({
      teacher_id: item.teacher_id,
      is_active: item.is_active,
    });
  };

  const handleCreateSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    setCreateError(null);
    if (
      !createForm.academic_year_id ||
      !createForm.semester_id ||
      !createForm.class_id ||
      !createForm.subject_id ||
      !createForm.teacher_id
    ) {
      setCreateError("Lengkapi seluruh kolom penugasan sebelum menyimpan.");
      return;
    }
    const raw: CreateTeachingAssignmentPayload = {
      ...createForm,
      school_id: selectedSchoolId || undefined,
    };
    createMutation.mutate(
      auth.stripSchoolId(raw as unknown as Record<string, unknown>) as CreateTeachingAssignmentPayload,
    );
  };

  const handleEditSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    if (!editTarget) return;
    setEditError(null);
    const raw: UpdateTeachingAssignmentPayload = {
      teacher_id: editForm.teacher_id,
      is_active: editForm.is_active,
      school_id: selectedSchoolId || undefined,
    };
    updateMutation.mutate({
      id: editTarget.id,
      payload: auth.stripSchoolId(
        raw as unknown as Record<string, unknown>,
      ) as UpdateTeachingAssignmentPayload,
    });
  };

  const formSemesters = useMemo(() => {
    const all = semestersQuery.data ?? [];
    if (!createForm.academic_year_id) return all;
    const filtered = all.filter(
      (s) => String(s.academic_year_id ?? "") === createForm.academic_year_id,
    );
    return filtered.length > 0 ? filtered : all;
  }, [semestersQuery.data, createForm.academic_year_id]);

  return (
    <div className="space-y-5">
      {/* Page Header */}
      <div className="flex flex-col gap-3 sm:flex-row sm:items-end sm:justify-between">
        <div>
          <h1 className="text-2xl font-bold tracking-tight text-slate-900">
            Penugasan Guru Mapel
          </h1>
          <p className="mt-0.5 text-sm text-slate-600">
            {canWrite
              ? "Pemetaan resmi Guru Mapel ke Rombel dan Mata Pelajaran per semester sebagai dasar jadwal & buku nilai."
              : "Daftar penugasan mengajar pada rombel dan mata pelajaran yang terkait dengan peran Anda."}
          </p>
        </div>
        {canWrite && (
          <button
            type="button"
            onClick={openCreateModal}
            className="inline-flex min-h-10 items-center gap-2 rounded-xl bg-indigo-600 px-4 py-2 text-sm font-semibold text-white transition hover:bg-indigo-700"
          >
            <Plus className="size-4" /> Tambah Penugasan
          </button>
        )}
      </div>

      {/* Compact Tabular Summary Strip */}
      <div className="grid grid-cols-2 divide-y divide-slate-200 overflow-hidden rounded-2xl border border-slate-200 bg-white sm:grid-cols-4 sm:divide-x sm:divide-y-0">
        <div className="px-4 py-3">
          <div className="text-xs font-medium text-slate-500">Total Penugasan</div>
          <div className="mt-0.5 text-xl font-bold text-slate-900 tabular-nums">
            {metrics.total}
          </div>
        </div>
        <div className="px-4 py-3">
          <div className="text-xs font-medium text-slate-500">Penugasan Aktif</div>
          <div className="mt-0.5 text-xl font-bold text-emerald-700 tabular-nums">
            {metrics.active}
          </div>
        </div>
        <div className="px-4 py-3">
          <div className="text-xs font-medium text-slate-500">Rombel Tercakup</div>
          <div className="mt-0.5 text-xl font-bold text-slate-900 tabular-nums">
            {metrics.classes}
          </div>
        </div>
        <div className="px-4 py-3">
          <div className="text-xs font-medium text-slate-500">Guru Bertugas</div>
          <div className="mt-0.5 text-xl font-bold text-indigo-700 tabular-nums">
            {metrics.teachers}
          </div>
        </div>
      </div>

      {/* Filters Toolbar */}
      <section className="rounded-2xl border border-slate-200 bg-white p-4">
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-6">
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
              {semestersForEffectiveYear.map((s) => (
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
                  {c.fase ? ` (Fase ${c.fase})` : ""}
                </option>
              ))}
            </select>
          </label>

          <label className="grid gap-1 text-xs font-semibold text-slate-600">
            Mata Pelajaran
            <select
              value={subjectFilter}
              onChange={(e) => setSubjectFilter(e.target.value)}
              className="min-h-10 rounded-xl border border-slate-200 bg-white px-3 py-2 text-sm font-medium text-slate-800 outline-none focus:border-indigo-500"
            >
              <option value="">Semua Mapel</option>
              {(subjectsQuery.data ?? []).map((s) => (
                <option key={getEntityId(s)} value={String(getEntityId(s))}>
                  {subjectLabel(s)}
                </option>
              ))}
            </select>
          </label>

          <label className="grid gap-1 text-xs font-semibold text-slate-600">
            Guru Pengampu
            <select
              value={teacherFilter}
              onChange={(e) => setTeacherFilter(e.target.value)}
              className="min-h-10 rounded-xl border border-slate-200 bg-white px-3 py-2 text-sm font-medium text-slate-800 outline-none focus:border-indigo-500"
            >
              <option value="">Semua Guru</option>
              {assignableTeachers.map((t) => (
                <option key={getEntityId(t)} value={String(getEntityId(t))}>
                  {teacherDisplayName(t)}
                </option>
              ))}
            </select>
          </label>

          <label className="grid gap-1 text-xs font-semibold text-slate-600">
            Status
            <select
              value={statusFilter}
              onChange={(e) => setStatusFilter(e.target.value as "all" | "true" | "false")}
              className="min-h-10 rounded-xl border border-slate-200 bg-white px-3 py-2 text-sm font-medium text-slate-800 outline-none focus:border-indigo-500"
            >
              <option value="all">Semua Status</option>
              <option value="true">Aktif</option>
              <option value="false">Nonaktif</option>
            </select>
          </label>
        </div>
      </section>

      {/* Table */}
      {assignmentsQuery.isLoading ? (
        <div className="space-y-2 rounded-2xl border border-slate-200 bg-white p-5">
          {Array.from({ length: 5 }).map((_, i) => (
            <div key={i} className="h-11 animate-pulse rounded-xl bg-slate-100" />
          ))}
        </div>
      ) : assignmentsQuery.isError ? (
        <div className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-rose-200 bg-rose-50 px-5 py-4 text-sm text-rose-800">
          <div className="flex items-center gap-2.5">
            <AlertTriangle className="size-4 shrink-0 text-rose-600" />
            <span>Gagal memuat daftar penugasan guru.</span>
          </div>
          <button
            type="button"
            onClick={() => void assignmentsQuery.refetch()}
            className="inline-flex min-h-9 items-center gap-1.5 rounded-lg border border-rose-300 bg-white px-3 py-1.5 text-xs font-semibold text-rose-800 hover:bg-rose-100"
          >
            <RefreshCw className="size-3.5" /> Muat Ulang
          </button>
        </div>
      ) : (
        <div className="overflow-hidden rounded-2xl border border-slate-200 bg-white">
          <div className="overflow-x-auto">
            <table className="min-w-full text-left text-sm">
              <thead className="sticky top-0 z-10 border-b border-slate-200 bg-slate-50/95 backdrop-blur">
                <tr>
                  <th className="px-4 py-3 text-xs font-semibold uppercase tracking-wide text-slate-500">
                    No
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
                    Status
                  </th>
                  {canWrite && (
                    <th className="px-4 py-3 text-right text-xs font-semibold uppercase tracking-wide text-slate-500">
                      Aksi
                    </th>
                  )}
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {assignments.length === 0 ? (
                  <tr>
                    <td colSpan={canWrite ? 6 : 5} className="px-4 py-12 text-center">
                      <div className="mx-auto max-w-sm space-y-2">
                        <Briefcase className="mx-auto size-8 text-slate-300" />
                        <div className="text-sm font-semibold text-slate-800">
                          Belum ada penugasan guru pada filter ini
                        </div>
                        <p className="text-xs text-slate-500">
                          {canWrite
                            ? "Tambahkan penugasan guru untuk rombel dan mata pelajaran agar dapat dijadwalkan."
                            : "Penugasan mengajar akan tampil setelah ditetapkan oleh Admin Sekolah."}
                        </p>
                      </div>
                    </td>
                  </tr>
                ) : (
                  assignments.map((item, idx) => {
                    const groupMeta = getSubjectGroupMeta(item.subject?.subject_group);
                    return (
                      <tr key={item.id} className="transition hover:bg-slate-50/70">
                        <td className="px-4 py-3 text-xs font-medium text-slate-500 tabular-nums">
                          {idx + 1}
                        </td>
                        <td className="px-4 py-3">
                          <div className="font-semibold text-slate-900">
                            {item.class?.name ?? "-"}
                          </div>
                          <div className="text-xs text-slate-500">
                            {item.class?.grade_level != null
                              ? `Kelas ${item.class.grade_level}`
                              : item.class?.level || ""}
                            {item.class?.fase ? ` · Fase ${item.class.fase}` : ""}
                          </div>
                        </td>
                        <td className="px-4 py-3">
                          <div className="font-medium text-slate-900">
                            {subjectLabel(item.subject)}
                          </div>
                          <div className="mt-0.5 flex flex-wrap items-center gap-1.5">
                            <span
                              className={`inline-flex rounded border px-1.5 py-0.5 text-[10px] font-semibold ${groupMeta.badgeClass}`}
                            >
                              {groupMeta.label}
                            </span>
                            {item.subject?.code && (
                              <span className="font-mono text-[11px] text-slate-500">
                                {item.subject.code}
                              </span>
                            )}
                          </div>
                        </td>
                        <td className="px-4 py-3">
                          <div className="font-medium text-slate-900">
                            {item.teacher ? teacherDisplayName(item.teacher) : "-"}
                          </div>
                          <div className="text-xs text-slate-500">
                            {getRoleLabel(item.teacher?.role)}
                            {item.teacher?.nip ? ` · NIP ${item.teacher.nip}` : ""}
                          </div>
                        </td>
                        <td className="px-4 py-3">
                          {item.is_active ? (
                            <span className="inline-flex items-center gap-1 rounded-full border border-emerald-200 bg-emerald-50 px-2.5 py-0.5 text-xs font-semibold text-emerald-800">
                              <CheckCircle2 className="size-3" /> Aktif
                            </span>
                          ) : (
                            <span className="inline-flex items-center rounded-full border border-slate-200 bg-slate-100 px-2.5 py-0.5 text-xs font-semibold text-slate-600">
                              Nonaktif
                            </span>
                          )}
                        </td>
                        {canWrite && (
                          <td className="px-4 py-3 text-right">
                            <div className="inline-flex items-center gap-1.5">
                              <button
                                type="button"
                                onClick={() => openEditModal(item)}
                                className="inline-flex items-center gap-1 rounded-lg border border-slate-300 px-2.5 py-1.5 text-xs font-medium text-slate-700 transition hover:bg-slate-100"
                              >
                                <Pencil className="size-3" /> Ganti Guru
                              </button>
                              <button
                                type="button"
                                onClick={() => setDeleteTarget(item)}
                                className="inline-flex items-center gap-1 rounded-lg border border-rose-200 bg-rose-50 px-2.5 py-1.5 text-xs font-medium text-rose-700 transition hover:bg-rose-100"
                              >
                                <Trash2 className="size-3" /> Hapus
                              </button>
                            </div>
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
      )}

      {/* Modal Tambah Penugasan */}
      <Modal
        open={createOpen}
        title="Tambah Penugasan Guru Mapel"
        onClose={() => setCreateOpen(false)}
      >
        <form onSubmit={handleCreateSubmit} className="space-y-4">
          <FieldError id="ta-create-error" message={createError} />

          <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-2">
            <label className="grid gap-1.5 text-sm font-medium text-slate-700">
              Tahun Ajaran
              <select
                value={createForm.academic_year_id}
                onChange={(e) =>
                  setCreateForm((p) => ({
                    ...p,
                    academic_year_id: e.target.value,
                    semester_id: "",
                  }))
                }
                required
                className="min-h-11 rounded-xl border border-slate-200 bg-white px-3 py-2.5 text-sm outline-none focus:border-indigo-500"
              >
                <option value="">Pilih Tahun Ajaran</option>
                {(yearsQuery.data ?? []).map((y) => (
                  <option key={getEntityId(y)} value={String(getEntityId(y))}>
                    {y.year}
                    {y.is_active ? " (Aktif)" : ""}
                  </option>
                ))}
              </select>
            </label>

            <label className="grid gap-1.5 text-sm font-medium text-slate-700">
              Semester
              <select
                value={createForm.semester_id}
                onChange={(e) => setCreateForm((p) => ({ ...p, semester_id: e.target.value }))}
                required
                className="min-h-11 rounded-xl border border-slate-200 bg-white px-3 py-2.5 text-sm outline-none focus:border-indigo-500"
              >
                <option value="">Pilih Semester</option>
                {formSemesters.map((s) => (
                  <option key={getEntityId(s)} value={String(getEntityId(s))}>
                    Semester {s.order_no} ({s.name})
                  </option>
                ))}
              </select>
            </label>
          </div>

          <label className="grid gap-1.5 text-sm font-medium text-slate-700">
            Rombel / Kelas
            <FilterableSelect
              value={createForm.class_id}
              onChange={(val) => setCreateForm((p) => ({ ...p, class_id: val }))}
              options={(classesQuery.data ?? []).map((c) => ({
                value: String(getEntityId(c)),
                label: `${c.name}${c.fase ? ` — Fase ${c.fase}` : ""}`,
              }))}
              placeholder="Pilih rombel"
              filterPlaceholder="Cari nama rombel..."
              required
            />
          </label>

          <label className="grid gap-1.5 text-sm font-medium text-slate-700">
            Mata Pelajaran
            <FilterableSelect
              value={createForm.subject_id}
              onChange={(val) => setCreateForm((p) => ({ ...p, subject_id: val }))}
              options={(subjectsQuery.data ?? []).map((s) => ({
                value: String(getEntityId(s)),
                label: `${subjectLabel(s)}${s.phase ? ` (Fase ${s.phase})` : ""}`,
              }))}
              placeholder="Pilih mata pelajaran"
              filterPlaceholder="Cari mata pelajaran..."
              required
            />
          </label>

          <label className="grid gap-1.5 text-sm font-medium text-slate-700">
            Guru Pengampu
            <FilterableSelect
              value={createForm.teacher_id}
              onChange={(val) => setCreateForm((p) => ({ ...p, teacher_id: val }))}
              options={assignableTeachers.map((t) => ({
                value: String(getEntityId(t)),
                label: `${teacherDisplayName(t)} (${getRoleLabel(t.role)})`,
              }))}
              placeholder="Pilih guru pengampu"
              filterPlaceholder="Cari nama guru..."
              required
            />
          </label>

          <label className="flex items-center gap-2 text-sm font-medium text-slate-700">
            <input
              type="checkbox"
              checked={createForm.is_active}
              onChange={(e) => setCreateForm((p) => ({ ...p, is_active: e.target.checked }))}
              className="rounded border-slate-300 text-indigo-600 focus:ring-indigo-500"
            />
            Status penugasan aktif
          </label>

          <div className="flex justify-end gap-2 border-t border-slate-100 pt-3">
            <button
              type="button"
              onClick={() => setCreateOpen(false)}
              className="min-h-10 rounded-xl border border-slate-200 px-4 py-2 text-sm font-medium text-slate-700 hover:bg-slate-50"
            >
              Batal
            </button>
            <button
              type="submit"
              disabled={createMutation.isPending}
              className="inline-flex min-h-10 items-center gap-2 rounded-xl bg-indigo-600 px-4 py-2 text-sm font-semibold text-white hover:bg-indigo-700 disabled:opacity-60"
            >
              {createMutation.isPending && <Loader2 className="size-4 animate-spin" />}
              Simpan Penugasan
            </button>
          </div>
        </form>
      </Modal>

      {/* Modal Edit Penugasan */}
      <Modal
        open={!!editTarget}
        title="Ubah Guru Pengampu / Status"
        onClose={() => setEditTarget(null)}
      >
        {editTarget && (
          <form onSubmit={handleEditSubmit} className="space-y-4">
            <FieldError id="ta-edit-error" message={editError} />

            <div className="rounded-xl border border-slate-200 bg-slate-50 p-3.5 text-xs text-slate-600">
              <div className="font-semibold text-slate-900">
                {editTarget.class?.name ?? "-"} · {subjectLabel(editTarget.subject)}
              </div>
              <div className="mt-0.5">
                Mengganti guru pengampu akan otomatis memperbarui guru pada jadwal pelajaran terkait.
              </div>
            </div>

            <label className="grid gap-1.5 text-sm font-medium text-slate-700">
              Guru Pengampu
              <FilterableSelect
                value={editForm.teacher_id}
                onChange={(val) => setEditForm((p) => ({ ...p, teacher_id: val }))}
                options={assignableTeachers.map((t) => ({
                  value: String(getEntityId(t)),
                  label: `${teacherDisplayName(t)} (${getRoleLabel(t.role)})`,
                }))}
                placeholder="Pilih guru pengampu"
                filterPlaceholder="Cari nama guru..."
                required
              />
            </label>

            <label className="flex items-center gap-2 text-sm font-medium text-slate-700">
              <input
                type="checkbox"
                checked={editForm.is_active}
                onChange={(e) => setEditForm((p) => ({ ...p, is_active: e.target.checked }))}
                className="rounded border-slate-300 text-indigo-600 focus:ring-indigo-500"
              />
              Penugasan aktif
            </label>

            <div className="flex justify-end gap-2 border-t border-slate-100 pt-3">
              <button
                type="button"
                onClick={() => setEditTarget(null)}
                className="min-h-10 rounded-xl border border-slate-200 px-4 py-2 text-sm font-medium text-slate-700 hover:bg-slate-50"
              >
                Batal
              </button>
              <button
                type="submit"
                disabled={updateMutation.isPending}
                className="inline-flex min-h-10 items-center gap-2 rounded-xl bg-indigo-600 px-4 py-2 text-sm font-semibold text-white hover:bg-indigo-700 disabled:opacity-60"
              >
                {updateMutation.isPending && <Loader2 className="size-4 animate-spin" />}
                Simpan Perubahan
              </button>
            </div>
          </form>
        )}
      </Modal>

      {/* Modal Hapus */}
      <Modal
        open={!!deleteTarget}
        title="Hapus Penugasan Guru"
        onClose={() => setDeleteTarget(null)}
      >
        {deleteTarget && (
          <div className="space-y-4">
            <p className="text-sm text-slate-700">
              Hapus penugasan{" "}
              <span className="font-semibold text-slate-900">
                {deleteTarget.teacher ? teacherDisplayName(deleteTarget.teacher) : "-"}
              </span>{" "}
              untuk mata pelajaran{" "}
              <span className="font-semibold text-slate-900">
                {subjectLabel(deleteTarget.subject)}
              </span>{" "}
              di kelas{" "}
              <span className="font-semibold text-slate-900">
                {deleteTarget.class?.name ?? "-"}
              </span>
              ? Jadwal pelajaran yang terhubung juga akan ikut terhapus.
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
                className="inline-flex min-h-10 items-center gap-1.5 rounded-xl bg-rose-600 px-4 py-2 text-sm font-semibold text-white hover:bg-rose-700 disabled:opacity-60"
              >
                Hapus Penugasan
              </button>
            </div>
          </div>
        )}
      </Modal>
    </div>
  );
}
