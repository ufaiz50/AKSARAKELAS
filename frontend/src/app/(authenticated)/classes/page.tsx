"use client";

import { useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "@/lib/api/client";
import {
  auth,
  getRoleLabel,
  HOMEROOM_ELIGIBLE_ROLES,
  isAdminLike,
  normalizeRole,
} from "@/lib/auth";
import {
  getSupportedGradeLevels,
  gradeLevelToFase,
  inferJenjangFromUnitType,
  normalizeJenjang,
} from "@/lib/jenjang";
import type { EntityId, ListResponse } from "@/types/api";
import { getEntityId } from "@/types/api";
import type { ClassItem } from "@/types/class";
import type { AcademicYearItem } from "@/types/academic_ops";
import type { Teacher } from "@/types/teacher";
import { teacherDisplayName } from "@/types/teacher";
import { Modal } from "@/components/ui/modal";
import { DataTable } from "@/components/ui/data-table";
import { FieldError, getErrorMessage } from "@/components/ui/form-field";
import { FilterableSelect } from "@/components/ui/filterable-select";
import { useToast } from "@/components/ui/toast-provider";
import type { Student } from "@/types/student";
import Link from "next/link";
import {
  BookOpen,
  CalendarDays,
  Compass,
  Eye,
  GraduationCap,
  Hash,
  Layers,
  Pencil,
  Plus,
  School,
  Trash2,
  UserRound,
  Users,
} from "lucide-react";
import { useRoleGuard } from "@/hooks/use-role-guard";
import { useSchool } from "@/context/school-context";

const DEFAULT_LIMIT = 10;

type ClassFormState = {
  name: string;
  level: string;
  grade_level: string;
  jurusan: string;
  academic_year_id: string;
  capacity: string;
  homeroom_teacher_id: string;
  school_id: string;
  student_ids: EntityId[];
};

type ClassApiPayload = {
  name: string;
  level: string;
  grade_level?: number;
  fase?: string;
  jurusan?: string;
  academic_year_id?: string | null;
  capacity?: number;
  homeroom_teacher_id?: string | null;
  school_id?: string;
  student_ids: EntityId[];
};

const emptyForm: ClassFormState = {
  name: "",
  level: "",
  grade_level: "",
  jurusan: "",
  academic_year_id: "",
  capacity: "",
  homeroom_teacher_id: "",
  school_id: "",
  student_ids: [],
};

export default function ClassesPage() {
  useRoleGuard(["super_admin", "admin", "kepsek"]);
  const { selectedSchoolId, schools, schoolJenjang } = useSchool();
  const queryClient = useQueryClient();
  const { showToast } = useToast();
  const [formError, setFormError] = useState<string | null>(null);
  const role = auth.getRole();
  const username = auth.getUsername();
  const isSuperAdmin = role === "super_admin";
  const canWrite = isAdminLike(role);

  const [offset, setOffset] = useState(0);
  const [limit, setLimit] = useState(DEFAULT_LIMIT);
  const [form, setForm] = useState<ClassFormState>(emptyForm);
  const [editing, setEditing] = useState<ClassItem | null>(null);
  const [openModal, setOpenModal] = useState(false);
  const [detailClass, setDetailClass] = useState<ClassItem | null>(null);
  const [detailTab, setDetailTab] = useState<"info" | "groups">("info");
  const [studentSearch, setStudentSearch] = useState("");
  const [deleteTarget, setDeleteTarget] = useState<{ id: EntityId; name: string } | null>(null);

  const effectiveFormSchoolId = form.school_id || selectedSchoolId || "";

  const effectiveFormJenjang = useMemo(() => {
    if (isSuperAdmin && effectiveFormSchoolId) {
      const matched = schools.find((s) => String(getEntityId(s)) === effectiveFormSchoolId);
      if (matched) {
        return normalizeJenjang(matched.jenjang) ?? inferJenjangFromUnitType(matched.unit_type);
      }
    }
    return schoolJenjang;
  }, [isSuperAdmin, effectiveFormSchoolId, schools, schoolJenjang]);

  const gradeLevelOptions = useMemo(
    () => getSupportedGradeLevels(effectiveFormJenjang),
    [effectiveFormJenjang],
  );

  const derivedFase = useMemo(() => {
    const parsed = Number.parseInt(form.grade_level, 10);
    return Number.isInteger(parsed) ? gradeLevelToFase(parsed) : null;
  }, [form.grade_level]);

  const { data, isLoading, isError } = useQuery({
    queryKey: ["classes", selectedSchoolId, role ?? "", username ?? "", offset, limit],
    queryFn: async () => {
      const qs =
        isSuperAdmin && selectedSchoolId
          ? `&school_id=${encodeURIComponent(selectedSchoolId)}`
          : "";
      const res = await api.get<ListResponse<ClassItem>>(
        `/classes?offset=${offset}&limit=${limit}${qs}`,
      );
      return res.data;
    },
  });

  type AssessmentGroupItem = {
    id?: string;
    uuid?: string;
    name: string;
    subjects: {
      book_id?: string;
      book?: { title?: string; name?: string; children?: { title?: string; name?: string }[] };
    }[];
  };

  const detailGroupsQuery = useQuery({
    queryKey: [
      "class-detail-groups",
      detailClass ? getEntityId(detailClass) : null,
      selectedSchoolId,
    ],
    enabled: !!detailClass && detailTab === "groups",
    queryFn: async () => {
      const res = await api.get<{ data: AssessmentGroupItem[] }>(
        `/classes/${getEntityId(detailClass!)}/assessment-groups`,
      );
      return res.data.data;
    },
  });

  const academicYearsQuery = useQuery({
    queryKey: ["class-form", "academic-years", effectiveFormSchoolId],
    queryFn: async () => {
      const qs =
        isSuperAdmin && effectiveFormSchoolId
          ? `&school_id=${encodeURIComponent(effectiveFormSchoolId)}`
          : "";
      const res = await api.get<ListResponse<AcademicYearItem>>(
        `/academic-years?offset=0&limit=100${qs}`,
      );
      return res.data.data ?? [];
    },
  });

  const teachersQuery = useQuery({
    queryKey: ["class-form", "teachers", effectiveFormSchoolId, role ?? "", username ?? ""],
    queryFn: async () => {
      const qs =
        isSuperAdmin && effectiveFormSchoolId
          ? `&school_id=${encodeURIComponent(effectiveFormSchoolId)}`
          : "";
      const res = await api.get<ListResponse<Teacher>>(`/teachers?offset=0&limit=300${qs}`);
      return res.data;
    },
  });

  const studentsQuery = useQuery({
    queryKey: ["class-form", "students", selectedSchoolId, role ?? "", username ?? ""],
    queryFn: async () => {
      const qs =
        isSuperAdmin && selectedSchoolId
          ? `&school_id=${encodeURIComponent(selectedSchoolId)}`
          : "";
      const res = await api.get<ListResponse<Student>>(`/students?offset=0&limit=1000${qs}`);
      return res.data;
    },
  });

  const homeroomTeacherOptions = useMemo(() => {
    const raw = teachersQuery.data?.data ?? [];
    return raw
      .filter((t) => {
        const norm = normalizeRole(t.role);
        return norm !== null && (HOMEROOM_ELIGIBLE_ROLES as readonly string[]).includes(norm);
      })
      .sort((a, b) => teacherDisplayName(a).localeCompare(teacherDisplayName(b), "id-ID"))
      .map((t) => ({
        value: getEntityId(t),
        label: `${teacherDisplayName(t)} (${getRoleLabel(t.role)})`,
      }));
  }, [teachersQuery.data?.data]);

  const invalidateAll = () => {
    queryClient.invalidateQueries({ queryKey: ["classes"] });
    queryClient.invalidateQueries({ queryKey: ["classes-lookup"] });
    queryClient.invalidateQueries({ queryKey: ["class-form", "students"] });
    queryClient.invalidateQueries({ queryKey: ["students-lookup"] });
    queryClient.invalidateQueries({ queryKey: ["enrollments"] });
    queryClient.invalidateQueries({ queryKey: ["dashboard"] });
    queryClient.invalidateQueries({ queryKey: ["reports"] });
    queryClient.invalidateQueries({ queryKey: ["reports-summary"] });
    queryClient.invalidateQueries({ queryKey: ["reports-checklist"] });
  };

  const createMutation = useMutation({
    mutationFn: (payload: ClassApiPayload) => api.post("/classes", payload),
    onSuccess: () => {
      invalidateAll();
      setForm(emptyForm);
      setOpenModal(false);
      setFormError(null);
      showToast("Kelas berhasil dibuat", "success");
    },
    onError: (error: unknown) => {
      const message = getErrorMessage(error, "Gagal membuat kelas");
      setFormError(message);
      showToast(message, "error");
    },
  });

  const updateMutation = useMutation({
    mutationFn: ({ id, payload }: { id: EntityId; payload: ClassApiPayload }) =>
      api.put(`/classes/${id}`, payload),
    onSuccess: () => {
      invalidateAll();
      setEditing(null);
      setForm(emptyForm);
      setOpenModal(false);
      setFormError(null);
      showToast("Kelas berhasil diperbarui", "success");
    },
    onError: (error: unknown) => {
      const message = getErrorMessage(error, "Gagal memperbarui kelas");
      setFormError(message);
      showToast(message, "error");
    },
  });

  const deleteMutation = useMutation({
    mutationFn: (id: EntityId) => api.delete(`/classes/${id}`),
    onSuccess: () => {
      invalidateAll();
      queryClient.invalidateQueries({ queryKey: ["assessment-groups"] });
      showToast("Kelas berhasil dihapus", "success");
    },
    onError: (error: unknown) => showToast(getErrorMessage(error, "Gagal hapus kelas"), "error"),
  });

  const onSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    if (!canWrite) return;
    setFormError(null);

    if (isSuperAdmin && !(form.school_id || selectedSchoolId)) {
      setFormError("Sekolah wajib dipilih untuk Super Admin.");
      return;
    }

    const parsedGrade = form.grade_level ? Number.parseInt(form.grade_level, 10) : undefined;
    const parsedCapacity = form.capacity.trim() ? Number.parseInt(form.capacity, 10) : undefined;
    if (parsedCapacity !== undefined && (!Number.isInteger(parsedCapacity) || parsedCapacity <= 0)) {
      setFormError("Kapasitas kelas harus lebih besar dari 0.");
      return;
    }

    const levelStr =
      form.level.trim() || (parsedGrade !== undefined ? `Kelas ${parsedGrade}` : "");
    if (!levelStr && parsedGrade === undefined) {
      setFormError("Tingkat kelas wajib diisi.");
      return;
    }

    const rawPayload: ClassApiPayload = {
      name: form.name.trim(),
      level: levelStr,
      grade_level: parsedGrade,
      fase: parsedGrade !== undefined ? (gradeLevelToFase(parsedGrade) ?? undefined) : undefined,
      jurusan: form.jurusan.trim(),
      academic_year_id: form.academic_year_id || null,
      capacity: parsedCapacity,
      homeroom_teacher_id: form.homeroom_teacher_id || null,
      school_id: form.school_id || selectedSchoolId || undefined,
      student_ids: form.student_ids,
    };

    const payload = auth.stripSchoolId(
      rawPayload as unknown as Record<string, unknown>,
    ) as ClassApiPayload;

    if (editing) {
      updateMutation.mutate({ id: getEntityId(editing), payload });
    } else {
      createMutation.mutate(payload);
    }
  };

  const onEdit = (row: ClassItem) => {
    setFormError(null);
    setEditing(row);
    const studentsInThisClass = (studentsQuery.data?.data || [])
      .filter((s) => s.class_id === getEntityId(row))
      .map(getEntityId);
    setForm({
      name: row.name,
      level: row.level,
      grade_level: row.grade_level != null ? String(row.grade_level) : "",
      jurusan: row.jurusan ?? "",
      academic_year_id: row.academic_year_id ? String(row.academic_year_id) : "",
      capacity: row.capacity != null ? String(row.capacity) : "",
      homeroom_teacher_id: row.homeroom_teacher_id ? String(row.homeroom_teacher_id) : "",
      school_id: row.school_id ? String(row.school_id) : selectedSchoolId || "",
      student_ids: studentsInThisClass,
    });
    setStudentSearch("");
    setOpenModal(true);
  };

  const openCreateModal = () => {
    setFormError(null);
    setEditing(null);
    const activeYear = (academicYearsQuery.data ?? []).find((y) => y.is_active);
    const defaultGrade = gradeLevelOptions[0];
    setForm({
      ...emptyForm,
      grade_level: defaultGrade ? String(defaultGrade) : "",
      level: defaultGrade ? `Kelas ${defaultGrade}` : "",
      academic_year_id: activeYear ? String(getEntityId(activeYear)) : "",
      capacity: "32",
      school_id: selectedSchoolId || "",
    });
    setStudentSearch("");
    setOpenModal(true);
  };

  const getTeacherName = (teacherId?: EntityId | null) => {
    if (!teacherId) return "-";
    const found = teachersQuery.data?.data.find((t) => getEntityId(t) === teacherId);
    return found ? teacherDisplayName(found) : "-";
  };

  const getAcademicYearLabel = (ayId?: EntityId | null) => {
    if (!ayId) return "-";
    const found = (academicYearsQuery.data ?? []).find((y) => getEntityId(y) === ayId);
    return found?.year ?? "-";
  };

  return (
    <>
      <div className="mb-5 flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-2xl font-bold tracking-tight text-slate-900">Kelas &amp; Rombel</h1>
          <p className="mt-0.5 text-sm text-slate-600">
            Kelola rombongan belajar, tingkat kelas, Fase Kurikulum Merdeka, dan wali kelas.
          </p>
        </div>
        {canWrite && (
          <button
            onClick={openCreateModal}
            className="inline-flex min-h-10 items-center gap-2 rounded-xl bg-indigo-600 px-4 py-2 text-sm font-semibold text-white transition hover:bg-indigo-700"
          >
            <Plus className="size-4" /> Tambah Kelas
          </button>
        )}
      </div>

      {isLoading && <p className="text-sm text-slate-500">Memuat data kelas...</p>}
      {isError && <p className="text-sm text-rose-600">Gagal memuat data kelas.</p>}

      {!!data && (
        <DataTable
          rows={data.data}
          total={data.meta.total}
          offset={offset}
          limit={limit}
          onOffsetChange={setOffset}
          onLimitChange={(next) => {
            setLimit(next);
            setOffset(0);
          }}
          rowKey={(row) => getEntityId(row)}
          columns={[
            {
              key: "no",
              header: "No",
              render: (_row, idx) => (
                <span className="text-sm font-medium text-slate-700 tabular-nums">
                  {offset + idx + 1}
                </span>
              ),
            },
            {
              key: "kelas",
              header: "Rombel & Wali Kelas",
              render: (k) => (
                <div>
                  <div className="flex flex-wrap items-center gap-1.5">
                    <span className="font-semibold text-slate-900">{k.name}</span>
                    {k.jurusan && (
                      <span className="rounded-md border border-sky-200 bg-sky-50 px-1.5 py-0.5 text-[11px] font-semibold text-sky-800">
                        {k.jurusan}
                      </span>
                    )}
                  </div>
                  <div className="text-xs text-slate-500">
                    Wali kelas: {getTeacherName(k.homeroom_teacher_id)}
                  </div>
                </div>
              ),
            },
            {
              key: "tingkat",
              header: "Tingkat & Fase",
              render: (k) => {
                const fase = k.fase ?? gradeLevelToFase(k.grade_level);
                return (
                  <div className="flex flex-wrap items-center gap-1.5">
                    <span className="text-sm font-medium text-slate-800 tabular-nums">
                      {k.grade_level != null ? `Kelas ${k.grade_level}` : k.level || "-"}
                    </span>
                    {fase && (
                      <span className="inline-flex items-center rounded-md border border-indigo-200 bg-indigo-50 px-2 py-0.5 text-[11px] font-bold text-indigo-800">
                        Fase {fase}
                      </span>
                    )}
                  </div>
                );
              },
            },
            {
              key: "siswa",
              header: "Siswa / Kapasitas",
              render: (k) => {
                const count = (studentsQuery.data?.data || []).filter(
                  (s) => s.class_id === getEntityId(k),
                ).length;
                const cap = k.capacity;
                const full = cap != null && count >= cap;
                return (
                  <span
                    className={`inline-flex items-center gap-1.5 rounded-lg border px-2 py-1 text-xs font-semibold tabular-nums ${
                      full
                        ? "border-amber-200 bg-amber-50 text-amber-800"
                        : "border-slate-200 bg-slate-50 text-slate-700"
                    }`}
                  >
                    <Users className="size-3 text-slate-400" />
                    {cap ? `${count} / ${cap}` : `${count}`}
                  </span>
                );
              },
            },
            ...(isSuperAdmin
              ? [
                  {
                    key: "sekolah",
                    header: "Sekolah",
                    render: (k: ClassItem) => {
                      const schoolName = schools.find((s) => getEntityId(s) === k.school_id)?.name;
                      return (
                        <span className="text-sm text-slate-700">
                          {schoolName ?? k.school_id ?? "-"}
                        </span>
                      );
                    },
                  },
                ]
              : []),
            {
              key: "aksi",
              header: "Aksi",
              className: "text-right",
              render: (k) => (
                <div className="flex flex-wrap justify-end gap-1.5">
                  <button
                    type="button"
                    onClick={() => {
                      setDetailClass(k);
                      setDetailTab("info");
                    }}
                    className="inline-flex items-center gap-1 rounded-lg border border-indigo-200 bg-indigo-50 px-2.5 py-1.5 text-xs font-medium text-indigo-700 transition hover:bg-indigo-100"
                  >
                    <Eye className="size-3" /> Detail
                  </button>
                  {canWrite && (
                    <>
                      <Link
                        href={`/classes/${getEntityId(k)}/assessment-groups`}
                        className="inline-flex items-center gap-1 rounded-lg border border-emerald-200 bg-emerald-50 px-2.5 py-1.5 text-xs font-medium text-emerald-700 transition hover:bg-emerald-100"
                      >
                        <Layers className="size-3" /> Kelompok Penilaian
                      </Link>
                      <button
                        type="button"
                        onClick={() => onEdit(k)}
                        className="inline-flex items-center gap-1 rounded-lg border border-slate-300 px-2.5 py-1.5 text-xs font-medium text-slate-700 transition hover:bg-slate-100"
                      >
                        <Pencil className="size-3" /> Edit
                      </button>
                      <button
                        type="button"
                        onClick={() => setDeleteTarget({ id: getEntityId(k), name: k.name })}
                        className="inline-flex items-center gap-1 rounded-lg border border-rose-200 bg-rose-50 px-2.5 py-1.5 text-xs font-medium text-rose-700 transition hover:bg-rose-100"
                      >
                        <Trash2 className="size-3" /> Hapus
                      </button>
                    </>
                  )}
                </div>
              ),
            },
          ]}
        />
      )}

      <Modal
        open={openModal}
        title={editing ? "Ubah Kelas & Rombel" : "Tambah Kelas & Rombel"}
        onClose={() => setOpenModal(false)}
      >
        <form onSubmit={onSubmit} className="grid grid-cols-1 gap-3.5 lg:grid-cols-2">
          {isSuperAdmin && (
            <Field label="Sekolah" required icon={School}>
              <FilterableSelect
                selectClassName="min-h-11 w-full rounded-xl border border-slate-200 bg-white px-3 py-2.5 outline-none focus:border-indigo-500 focus:ring-2 focus:ring-indigo-100"
                placeholder="Pilih sekolah"
                value={form.school_id}
                onChange={(value) => setForm((p) => ({ ...p, school_id: value }))}
                options={schools.map((s) => ({ value: getEntityId(s), label: s.name }))}
                required
              />
            </Field>
          )}

          <Field label="Nama Rombel / Kelas" required icon={School}>
            <input
              className="min-h-11 rounded-xl border border-slate-200 px-3 py-2.5 outline-none focus:border-indigo-500 focus:ring-2 focus:ring-indigo-100"
              placeholder={
                effectiveFormJenjang === "SMA"
                  ? "Contoh: X-A, XI IPA 1"
                  : effectiveFormJenjang === "SMP"
                    ? "Contoh: VII-A, VIII-B"
                    : "Contoh: 1A, 4B"
              }
              value={form.name}
              onChange={(e) => setForm((p) => ({ ...p, name: e.target.value }))}
              required
            />
          </Field>

          <Field label="Tingkat Kelas" required icon={GraduationCap}>
            <div className="flex items-center gap-2">
              <select
                value={form.grade_level}
                onChange={(e) => {
                  const val = e.target.value;
                  setForm((p) => ({
                    ...p,
                    grade_level: val,
                    level: val ? `Kelas ${val}` : p.level,
                  }));
                }}
                required
                className="min-h-11 flex-1 rounded-xl border border-slate-200 bg-white px-3 py-2.5 outline-none focus:border-indigo-500 focus:ring-2 focus:ring-indigo-100 tabular-nums"
              >
                <option value="">
                  {effectiveFormJenjang
                    ? `— Pilih Tingkat (${effectiveFormJenjang}) —`
                    : "— Pilih Tingkat —"}
                </option>
                {gradeLevelOptions.map((lvl) => (
                  <option key={lvl} value={String(lvl)}>
                    Kelas {lvl} (Fase {gradeLevelToFase(lvl)})
                  </option>
                ))}
              </select>
              {derivedFase && (
                <span className="inline-flex min-h-11 shrink-0 items-center rounded-xl border border-indigo-200 bg-indigo-50 px-3 text-xs font-bold text-indigo-800">
                  Fase {derivedFase}
                </span>
              )}
            </div>
          </Field>

          <Field
            label={effectiveFormJenjang === "SMA" ? "Jurusan / Peminatan" : "Jurusan (Opsional)"}
            icon={Compass}
          >
            <input
              className="min-h-11 rounded-xl border border-slate-200 px-3 py-2.5 outline-none focus:border-indigo-500 focus:ring-2 focus:ring-indigo-100"
              placeholder={
                effectiveFormJenjang === "SMA"
                  ? "Contoh: IPA, IPS, Bahasa, Umum"
                  : "Kosongkan bila tidak ada"
              }
              value={form.jurusan}
              onChange={(e) => setForm((p) => ({ ...p, jurusan: e.target.value }))}
            />
          </Field>

          <Field label="Tahun Ajaran" icon={CalendarDays}>
            <select
              value={form.academic_year_id}
              onChange={(e) => setForm((p) => ({ ...p, academic_year_id: e.target.value }))}
              className="min-h-11 rounded-xl border border-slate-200 bg-white px-3 py-2.5 outline-none focus:border-indigo-500 focus:ring-2 focus:ring-indigo-100"
            >
              <option value="">— Pilih Tahun Ajaran —</option>
              {(academicYearsQuery.data ?? []).map((ay) => (
                <option key={getEntityId(ay)} value={String(getEntityId(ay))}>
                  {ay.year}
                  {ay.is_active ? " (Aktif)" : ""}
                </option>
              ))}
            </select>
          </Field>

          <Field label="Kapasitas Siswa" icon={Hash}>
            <input
              type="number"
              min={1}
              max={100}
              className="min-h-11 rounded-xl border border-slate-200 px-3 py-2.5 tabular-nums outline-none focus:border-indigo-500 focus:ring-2 focus:ring-indigo-100"
              placeholder="Contoh: 32"
              value={form.capacity}
              onChange={(e) => setForm((p) => ({ ...p, capacity: e.target.value }))}
            />
          </Field>

          <Field label="Wali Kelas" icon={UserRound}>
            <FilterableSelect
              selectClassName="min-h-11 w-full rounded-xl border border-slate-200 bg-white px-3 py-2.5 outline-none focus:border-indigo-500 focus:ring-2 focus:ring-indigo-100"
              placeholder="Pilih wali kelas"
              filterPlaceholder="Cari nama guru..."
              value={form.homeroom_teacher_id}
              onChange={(value) => setForm((p) => ({ ...p, homeroom_teacher_id: value }))}
              options={homeroomTeacherOptions}
            />
          </Field>

          <div className="mt-1 space-y-2 lg:col-span-2">
            <div className="flex items-center justify-between">
              <label className="inline-flex items-center gap-1.5 text-sm font-medium text-slate-700">
                <Users className="size-3.5 text-slate-500" />
                Siswa Terdaftar di Kelas ({form.student_ids.length})
              </label>
              {form.student_ids.length > 0 && (
                <button
                  type="button"
                  onClick={() => setForm((p) => ({ ...p, student_ids: [] }))}
                  className="text-xs font-medium text-rose-600 transition hover:text-rose-700"
                >
                  Hapus semua ({form.student_ids.length})
                </button>
              )}
            </div>

            {studentsQuery.data && form.student_ids.length > 0 && (
              <div className="flex min-h-[40px] flex-wrap gap-1.5 rounded-xl border border-indigo-100 bg-indigo-50/60 p-2.5">
                {form.student_ids.map((sid) => {
                  const student = studentsQuery.data?.data.find((s) => getEntityId(s) === sid);
                  if (!student) return null;
                  return (
                    <span
                      key={sid}
                      className="inline-flex items-center gap-1 rounded-full bg-indigo-600 py-1 pl-2.5 pr-1 text-xs font-medium text-white"
                    >
                      {student.nama}
                      <button
                        type="button"
                        onClick={() =>
                          setForm((p) => ({
                            ...p,
                            student_ids: p.student_ids.filter((id) => id !== sid),
                          }))
                        }
                        className="flex size-4 items-center justify-center rounded-full transition hover:bg-indigo-500"
                        title="Hapus"
                      >
                        <svg
                          className="size-2.5"
                          fill="none"
                          stroke="currentColor"
                          viewBox="0 0 24 24"
                        >
                          <path
                            strokeLinecap="round"
                            strokeLinejoin="round"
                            strokeWidth={2.5}
                            d="M6 18L18 6M6 6l12 12"
                          />
                        </svg>
                      </button>
                    </span>
                  );
                })}
              </div>
            )}

            <div className="relative">
              <svg
                className="pointer-events-none absolute inset-y-0 left-3 my-auto size-3.5 text-slate-400"
                fill="none"
                stroke="currentColor"
                viewBox="0 0 24 24"
              >
                <path
                  strokeLinecap="round"
                  strokeLinejoin="round"
                  strokeWidth={2}
                  d="M21 21l-4.35-4.35M17 11A6 6 0 1 1 5 11a6 6 0 0 1 12 0z"
                />
              </svg>
              <input
                type="text"
                placeholder="Cari nama siswa..."
                value={studentSearch}
                onChange={(e) => setStudentSearch(e.target.value)}
                className="w-full rounded-xl border border-slate-200 bg-white py-2 pl-8 pr-3 text-sm outline-none focus:border-indigo-500 focus:ring-2 focus:ring-indigo-100"
              />
            </div>

            {studentsQuery.isLoading ? (
              <p className="px-1 text-xs text-slate-500">Memuat data siswa...</p>
            ) : (
              (() => {
                const allStudents = studentsQuery.data?.data || [];
                const editingId = editing ? getEntityId(editing) : null;
                const unchecked = allStudents
                  .filter((s) => !form.student_ids.includes(getEntityId(s)))
                  .filter(
                    (s) =>
                      !studentSearch || s.nama?.toLowerCase().includes(studentSearch.toLowerCase()),
                  );

                if (unchecked.length === 0 && !studentSearch) return null;

                return (
                  <div className="overflow-hidden rounded-xl border border-slate-200">
                    {unchecked.length === 0 ? (
                      <div className="py-4 text-center text-sm text-slate-400">
                        Tidak ada hasil untuk &quot;{studentSearch}&quot;
                      </div>
                    ) : (
                      <div className="grid max-h-52 grid-cols-2 gap-1.5 overflow-y-auto bg-white p-2">
                        {unchecked.map((student) => {
                          const isOtherClass = student.class_id && student.class_id !== editingId;
                          return (
                            <label
                              key={getEntityId(student)}
                              className="flex cursor-pointer select-none items-center gap-2 rounded-lg border border-slate-200 bg-white px-2.5 py-2 transition hover:border-indigo-200 hover:bg-indigo-50/30"
                            >
                              <input
                                type="checkbox"
                                className="shrink-0 rounded border-slate-300 text-indigo-600 focus:ring-indigo-500"
                                checked={false}
                                onChange={() =>
                                  setForm((p) => ({
                                    ...p,
                                    student_ids: [...p.student_ids, getEntityId(student)],
                                  }))
                                }
                              />
                              <div className="min-w-0 flex-1">
                                <div className="truncate text-xs font-medium text-slate-900">
                                  {student.nama}
                                </div>
                                {isOtherClass && (
                                  <span className="text-[10px] font-semibold text-amber-700">
                                    Kelas lain
                                  </span>
                                )}
                              </div>
                            </label>
                          );
                        })}
                      </div>
                    )}
                  </div>
                );
              })()
            )}
            <p className="text-[11px] text-slate-500">
              Pilih siswa untuk menempatkan ke rombel ini. Tersimpan saat klik Simpan.
            </p>
          </div>

          <div className="lg:col-span-2">
            <FieldError
              id="class-form-error"
              message={formError}
              onReload={() => window.location.reload()}
            />
          </div>
          <div className="modal-footer flex justify-end gap-2 pt-2 lg:col-span-2">
            <button
              type="button"
              onClick={() => setOpenModal(false)}
              className="min-h-11 rounded-xl border border-slate-200 px-4 py-2 text-sm font-medium text-slate-700 transition duration-150 hover:bg-slate-50"
            >
              Batal
            </button>
            <button
              className="min-h-11 rounded-xl bg-indigo-600 px-4 py-2 text-sm font-semibold text-white transition duration-150 hover:bg-indigo-700 disabled:opacity-60"
              type="submit"
              disabled={createMutation.isPending || updateMutation.isPending}
            >
              {editing ? "Simpan Perubahan" : "Buat Kelas"}
            </button>
          </div>
        </form>
      </Modal>

      <Modal open={!!detailClass} title="Detail Kelas" onClose={() => setDetailClass(null)}>
        {detailClass && (
          <div className="space-y-4">
            <div className="flex items-center gap-4 rounded-xl border border-slate-200 bg-slate-50 p-4">
              <div className="min-w-0 flex-1">
                <div className="flex flex-wrap items-center gap-2">
                  <span className="truncate text-lg font-bold text-slate-900">
                    {detailClass.name}
                  </span>
                  {(detailClass.fase ?? gradeLevelToFase(detailClass.grade_level)) && (
                    <span className="rounded-md border border-indigo-200 bg-indigo-50 px-2 py-0.5 text-xs font-bold text-indigo-800">
                      Fase {detailClass.fase ?? gradeLevelToFase(detailClass.grade_level)}
                    </span>
                  )}
                  {detailClass.jurusan && (
                    <span className="rounded-md border border-sky-200 bg-sky-50 px-2 py-0.5 text-xs font-semibold text-sky-800">
                      {detailClass.jurusan}
                    </span>
                  )}
                </div>
                <div className="mt-0.5 text-sm text-slate-600">
                  {detailClass.grade_level != null
                    ? `Kelas ${detailClass.grade_level}`
                    : detailClass.level}{" "}
                  · Wali Kelas: {getTeacherName(detailClass.homeroom_teacher_id)}
                </div>
                {isSuperAdmin && (
                  <div className="mt-0.5 text-xs text-slate-500">
                    {schools.find((s) => getEntityId(s) === detailClass.school_id)?.name ?? ""}
                  </div>
                )}
              </div>
              <div className="shrink-0 text-right tabular-nums">
                <div className="text-2xl font-bold text-indigo-700">
                  {
                    (studentsQuery.data?.data || []).filter(
                      (s) => s.class_id === getEntityId(detailClass),
                    ).length
                  }
                  {detailClass.capacity ? (
                    <span className="text-sm font-medium text-slate-400">
                      /{detailClass.capacity}
                    </span>
                  ) : null}
                </div>
                <div className="text-xs text-slate-500">Siswa</div>
              </div>
            </div>

            <div className="flex gap-2 border-b border-slate-200">
              {(["info", "groups"] as const).map((tab) => (
                <button
                  key={tab}
                  type="button"
                  onClick={() => setDetailTab(tab)}
                  className={`-mb-px inline-flex items-center gap-1.5 border-b-2 px-4 py-2 text-sm font-medium transition ${
                    detailTab === tab
                      ? "border-indigo-600 text-indigo-700"
                      : "border-transparent text-slate-500 hover:border-slate-300 hover:text-slate-800"
                  }`}
                >
                  {tab === "info" ? (
                    <>
                      <School className="size-4" /> Info Kelas
                    </>
                  ) : (
                    <>
                      <BookOpen className="size-4" /> Kelompok Penilaian
                    </>
                  )}
                </button>
              ))}
            </div>

            {detailTab === "info" && (
              <div className="space-y-3">
                <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                  <DetailItem label="Nama Rombel" value={detailClass.name} />
                  <DetailItem
                    label="Tingkat & Fase"
                    value={
                      detailClass.grade_level != null
                        ? `Kelas ${detailClass.grade_level} (Fase ${detailClass.fase ?? gradeLevelToFase(detailClass.grade_level) ?? "-"})`
                        : detailClass.level
                    }
                  />
                  <DetailItem label="Jurusan" value={detailClass.jurusan || "-"} />
                  <DetailItem
                    label="Tahun Ajaran"
                    value={getAcademicYearLabel(detailClass.academic_year_id)}
                  />
                  <DetailItem
                    label="Kapasitas"
                    value={detailClass.capacity != null ? `${detailClass.capacity} siswa` : "-"}
                  />
                  <DetailItem
                    label="Wali Kelas"
                    value={getTeacherName(detailClass.homeroom_teacher_id)}
                  />
                </div>

                <div className="overflow-hidden rounded-xl border border-slate-200">
                  <div className="flex items-center justify-between border-b border-slate-100 bg-slate-50 px-4 py-2.5">
                    <span className="text-xs font-semibold uppercase tracking-wide text-slate-500">
                      Daftar Siswa
                    </span>
                    <span className="text-xs font-semibold text-indigo-700 tabular-nums">
                      {
                        (studentsQuery.data?.data || []).filter(
                          (s) => s.class_id === getEntityId(detailClass),
                        ).length
                      }{" "}
                      siswa
                    </span>
                  </div>
                  <div className="max-h-52 divide-y divide-slate-100 overflow-y-auto">
                    {(studentsQuery.data?.data || []).filter(
                      (s) => s.class_id === getEntityId(detailClass),
                    ).length === 0 ? (
                      <div className="px-4 py-4 text-center text-sm text-slate-400">
                        Belum ada siswa di kelas ini
                      </div>
                    ) : (
                      (studentsQuery.data?.data || [])
                        .filter((s) => s.class_id === getEntityId(detailClass))
                        .map((s, i) => (
                          <div key={getEntityId(s)} className="flex items-center gap-3 px-4 py-2.5">
                            <div className="flex size-7 shrink-0 items-center justify-center rounded-full bg-indigo-50 text-xs font-bold text-indigo-700 tabular-nums">
                              {i + 1}
                            </div>
                            <div>
                              <div className="text-sm font-medium text-slate-900">{s.nama}</div>
                              {s.nis && (
                                <div className="text-xs text-slate-500 tabular-nums">
                                  NIS: {s.nis}
                                </div>
                              )}
                            </div>
                          </div>
                        ))
                    )}
                  </div>
                </div>
              </div>
            )}

            {detailTab === "groups" && (
              <div className="space-y-3">
                {detailGroupsQuery.isLoading ? (
                  <div className="py-8 text-center text-sm text-slate-400">
                    Memuat kelompok penilaian...
                  </div>
                ) : !detailGroupsQuery.data || detailGroupsQuery.data.length === 0 ? (
                  <div className="py-8 text-center">
                    <div className="text-sm text-slate-500">
                      Belum ada kelompok penilaian untuk kelas ini.
                    </div>
                  </div>
                ) : (
                  detailGroupsQuery.data.map((group, gi) => {
                    const childNames = new Set<string>();
                    (group.subjects || []).forEach((subj) => {
                      (subj.book?.children || []).forEach((ch) => {
                        const n = ch.title || ch.name;
                        if (n) childNames.add(n);
                      });
                    });
                    const topLevelSubjects = (group.subjects || []).filter((subj) => {
                      const name = subj.book?.title || subj.book?.name;
                      if ((subj.book?.children || []).length > 0) return true;
                      return !name || !childNames.has(name);
                    });

                    return (
                      <CollapsibleGroup
                        key={group.uuid ?? group.id ?? gi}
                        groupIndex={gi}
                        groupName={group.name}
                        subjectCount={topLevelSubjects.length}
                      >
                        <div className="divide-y divide-slate-100">
                          {topLevelSubjects.map((subj, si) => {
                            const bookName = subj.book?.title || subj.book?.name || "-";
                            const children = subj.book?.children || [];
                            return (
                              <div key={si} className="px-4 py-3">
                                <div className="flex items-start gap-2.5">
                                  <div className="mt-0.5 flex size-5 shrink-0 items-center justify-center rounded border border-indigo-100 bg-indigo-50 text-[10px] font-bold text-indigo-700 tabular-nums">
                                    {si + 1}
                                  </div>
                                  <div className="min-w-0 flex-1">
                                    <div className="text-sm font-semibold text-slate-800">
                                      {bookName}
                                    </div>
                                    {children.length > 0 && (
                                      <div className="mt-2 grid grid-cols-1 gap-1.5 sm:grid-cols-2">
                                        {children.map((child, ci) => (
                                          <div
                                            key={ci}
                                            className="flex items-center gap-1.5 rounded-lg border border-slate-100 bg-slate-50 px-2.5 py-1.5 text-xs text-slate-600"
                                          >
                                            <span className="flex size-4 shrink-0 items-center justify-center rounded-full bg-slate-200 text-[9px] font-bold text-slate-700 tabular-nums">
                                              {ci + 1}
                                            </span>
                                            {child.title || child.name || "-"}
                                          </div>
                                        ))}
                                      </div>
                                    )}
                                  </div>
                                </div>
                              </div>
                            );
                          })}
                        </div>
                      </CollapsibleGroup>
                    );
                  })
                )}
              </div>
            )}
          </div>
        )}
      </Modal>

      <Modal
        open={!!deleteTarget}
        title="Konfirmasi Hapus Kelas"
        onClose={() => setDeleteTarget(null)}
      >
        {deleteTarget && (
          <div className="space-y-4">
            <p className="text-sm text-slate-600">
              Apakah Anda yakin ingin menghapus kelas{" "}
              <span className="font-semibold text-slate-900">{deleteTarget.name}</span>? Tindakan
              ini tidak dapat dibatalkan.
            </p>
            <div className="flex justify-end gap-2">
              <button
                type="button"
                onClick={() => setDeleteTarget(null)}
                className="min-h-11 rounded-xl border border-slate-200 px-4 py-2 text-sm font-medium text-slate-700 transition duration-150 hover:bg-slate-50"
              >
                Batal
              </button>
              <button
                type="button"
                onClick={() => {
                  deleteMutation.mutate(deleteTarget.id);
                  setDeleteTarget(null);
                }}
                className="min-h-11 rounded-xl bg-rose-600 px-4 py-2 text-sm font-semibold text-white transition duration-150 hover:bg-rose-700"
              >
                Hapus
              </button>
            </div>
          </div>
        )}
      </Modal>
    </>
  );
}

function Field({
  label,
  required,
  icon: Icon,
  children,
}: {
  label: string;
  required?: boolean;
  icon: React.ComponentType<{ className?: string }>;
  children: React.ReactNode;
}) {
  return (
    <label className="grid gap-1.5 text-sm">
      <span className="inline-flex items-center gap-1.5 text-slate-700">
        <Icon className="size-3.5 text-slate-500" />
        <span className="font-medium">{label}</span>
        {required && (
          <span aria-hidden="true" className="text-rose-600">
            *
          </span>
        )}
      </span>
      {children}
    </label>
  );
}

function DetailItem({ label, value }: { label: string; value?: string }) {
  return (
    <div className="rounded-xl border border-slate-200 bg-slate-50 px-3 py-2.5">
      <div className="text-xs font-semibold uppercase tracking-wide text-slate-500">{label}</div>
      <div className="mt-1 break-words text-sm text-slate-800">{value || "-"}</div>
    </div>
  );
}

function CollapsibleGroup({
  groupIndex,
  groupName,
  subjectCount,
  children,
}: {
  groupIndex: number;
  groupName: string;
  subjectCount: number;
  children: React.ReactNode;
}) {
  const [open, setOpen] = useState(true);
  return (
    <div className="overflow-hidden rounded-xl border border-slate-200">
      <button
        type="button"
        onClick={() => setOpen((o) => !o)}
        className="flex w-full items-center gap-2 border-b border-slate-100 bg-slate-50 px-4 py-2.5 transition hover:bg-slate-100/70"
      >
        <div className="flex size-5 shrink-0 items-center justify-center rounded-full bg-indigo-600 text-xs font-bold text-white tabular-nums">
          {groupIndex + 1}
        </div>
        <span className="flex-1 text-left text-sm font-semibold text-slate-800">{groupName}</span>
        <span className="text-xs text-slate-500 tabular-nums">{subjectCount} mata pelajaran</span>
        <svg
          className={`ml-2 size-4 text-slate-400 transition-transform ${open ? "" : "-rotate-90"}`}
          fill="none"
          stroke="currentColor"
          viewBox="0 0 24 24"
        >
          <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M19 9l-7 7-7-7" />
        </svg>
      </button>
      {open && children}
    </div>
  );
}
