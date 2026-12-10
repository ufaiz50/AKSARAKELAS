"use client";

import { useMemo, useState } from "react";
import Link from "next/link";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "@/lib/api/client";
import { auth, isAdminLike, normalizeRole } from "@/lib/auth";
import { useRoleGuard } from "@/hooks/use-role-guard";
import { useSchool } from "@/context/school-context";
import type { EntityId, ListResponse } from "@/types/api";
import { getEntityId } from "@/types/api";
import {
  PARENT_RELATIONSHIP_OPTIONS,
  type CreateParentStudentLinkPayload,
  type ParentRelationship,
  type ParentStudentLink,
} from "@/types/academic_ops";
import type { Student } from "@/types/student";
import type { Teacher } from "@/types/teacher";
import { teacherDisplayName } from "@/types/teacher";
import { Modal } from "@/components/ui/modal";
import { FieldError, getErrorMessage } from "@/components/ui/form-field";
import { FilterableSelect } from "@/components/ui/filterable-select";
import { useToast } from "@/components/ui/toast-provider";
import {
  AlertTriangle,
  ArrowRight,
  CalendarClock,
  ClipboardList,
  Link2,
  Loader2,
  Plus,
  RefreshCw,
  Star,
  Trash2,
  Users,
} from "lucide-react";

const RELATIONSHIP_LABEL: Record<string, string> = {
  ayah: "Ayah",
  ibu: "Ibu",
  wali: "Wali",
};

export default function ParentLinksPage() {
  useRoleGuard(["super_admin", "admin", "orang_tua"]);
  const role = auth.getRole();

  if (role === "orang_tua") {
    return <MyLinkedChildrenView />;
  }
  if (!isAdminLike(role)) {
    return null;
  }
  return <AdminParentLinksView />;
}

function MyLinkedChildrenView() {
  const myLinksQuery = useQuery({
    queryKey: ["parent-links-me"],
    queryFn: async () =>
      (await api.get<{ data: ParentStudentLink[] }>("/parent-links/me")).data.data ?? [],
  });

  const links = myLinksQuery.data ?? [];

  return (
    <div className="space-y-5">
      <div>
        <h1 className="text-2xl font-bold tracking-tight text-slate-900">Anak Tertaut</h1>
        <p className="mt-0.5 text-sm text-slate-600">
          Daftar peserta didik yang ditautkan ke akun Orang Tua Anda untuk memantau jadwal dan
          rapor.
        </p>
      </div>

      {myLinksQuery.isLoading ? (
        <div className="grid gap-4 md:grid-cols-2">
          {Array.from({ length: 2 }).map((_, i) => (
            <div key={i} className="h-36 animate-pulse rounded-2xl border border-slate-200 bg-white" />
          ))}
        </div>
      ) : myLinksQuery.isError ? (
        <div className="flex items-center justify-between gap-3 rounded-2xl border border-rose-200 bg-rose-50 px-5 py-4 text-sm text-rose-800">
          <div className="flex items-center gap-2">
            <AlertTriangle className="size-4 text-rose-600" />
            <span>Gagal memuat daftar anak tertaut.</span>
          </div>
          <button
            type="button"
            onClick={() => void myLinksQuery.refetch()}
            className="inline-flex min-h-9 items-center gap-1.5 rounded-lg border border-rose-300 bg-white px-3 py-1.5 text-xs font-semibold text-rose-800 hover:bg-rose-100"
          >
            <RefreshCw className="size-3.5" /> Muat Ulang
          </button>
        </div>
      ) : links.length === 0 ? (
        <div className="rounded-2xl border border-dashed border-slate-300 bg-white p-10 text-center">
          <Users className="mx-auto size-9 text-slate-300" />
          <h2 className="mt-3 text-base font-bold text-slate-900">Belum Ada Anak Tertaut</h2>
          <p className="mx-auto mt-1 max-w-md text-sm text-slate-600">
            Hubungi Admin Sekolah agar akun Orang Tua Anda ditautkan ke data siswa.
          </p>
        </div>
      ) : (
        <div className="grid gap-4 md:grid-cols-2">
          {links.map((link) => {
            const student = link.student;
            return (
              <article
                key={link.id}
                className="flex flex-col justify-between gap-4 rounded-2xl border border-slate-200 bg-white p-5"
              >
                <div className="space-y-2">
                  <div className="flex flex-wrap items-start justify-between gap-2">
                    <div>
                      <h2 className="text-base font-bold text-slate-900">
                        {student?.nama ?? "Siswa"}
                      </h2>
                      <div className="mt-0.5 text-xs text-slate-500 tabular-nums">
                        {student?.nis ? `NIS ${student.nis}` : ""}
                        {student?.nis && student?.nisn ? " · " : ""}
                        {student?.nisn ? `NISN ${student.nisn}` : ""}
                      </div>
                    </div>
                    <div className="flex items-center gap-1.5">
                      <span className="rounded-md border border-teal-200 bg-teal-50 px-2 py-0.5 text-xs font-semibold text-teal-800">
                        {RELATIONSHIP_LABEL[link.relationship] ?? link.relationship}
                      </span>
                      {link.is_primary && (
                        <span className="inline-flex items-center gap-1 rounded-md border border-amber-200 bg-amber-50 px-2 py-0.5 text-xs font-semibold text-amber-800">
                          <Star className="size-3" /> Utama
                        </span>
                      )}
                    </div>
                  </div>

                  {student?.class?.name && (
                    <div className="inline-flex items-center gap-1.5 rounded-lg border border-slate-200 bg-slate-50 px-2.5 py-1 text-xs font-semibold text-slate-700">
                      <span>Rombel: {student.class.name}</span>
                      {student.class.fase && (
                        <span className="text-indigo-700">· Fase {student.class.fase}</span>
                      )}
                    </div>
                  )}
                </div>

                <div className="flex flex-wrap gap-2 border-t border-slate-100 pt-3">
                  <Link
                    href="/schedules"
                    className="inline-flex min-h-9 items-center gap-1.5 rounded-xl border border-slate-200 bg-white px-3 py-1.5 text-xs font-semibold text-slate-700 transition hover:bg-slate-50"
                  >
                    <CalendarClock className="size-3.5 text-indigo-600" />
                    Jadwal Pelajaran
                  </Link>
                  <Link
                    href="/reports"
                    className="inline-flex min-h-9 items-center gap-1.5 rounded-xl bg-indigo-600 px-3 py-1.5 text-xs font-semibold text-white transition hover:bg-indigo-700"
                  >
                    <ClipboardList className="size-3.5" />
                    Lihat Rapor
                    <ArrowRight className="size-3.5" />
                  </Link>
                </div>
              </article>
            );
          })}
        </div>
      )}
    </div>
  );
}

function AdminParentLinksView() {
  const { selectedSchoolId } = useSchool();
  const queryClient = useQueryClient();
  const { showToast } = useToast();

  const role = auth.getRole();
  const isSuperAdmin = role === "super_admin";
  const canWrite = isAdminLike(role);
  const schoolQuery =
    isSuperAdmin && selectedSchoolId
      ? `&school_id=${encodeURIComponent(selectedSchoolId)}`
      : "";

  const [parentFilter, setParentFilter] = useState("");
  const [studentFilter, setStudentFilter] = useState("");
  const [modalOpen, setModalOpen] = useState(false);
  const [form, setForm] = useState<{
    parent_user_id: string;
    student_id: string;
    relationship: ParentRelationship;
    is_primary: boolean;
  }>({
    parent_user_id: "",
    student_id: "",
    relationship: "ayah",
    is_primary: true,
  });
  const [formError, setFormError] = useState<string | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<ParentStudentLink | null>(null);

  const usersQuery = useQuery({
    queryKey: ["parent-links-users", selectedSchoolId],
    queryFn: async () =>
      (
        await api.get<ListResponse<Teacher>>(
          `/teachers?offset=0&limit=500&fields=summary${schoolQuery}`,
        )
      ).data.data ?? [],
  });

  const parentUsers = useMemo(
    () =>
      (usersQuery.data ?? [])
        .filter((u) => normalizeRole(u.role) === "orang_tua")
        .sort((a, b) => teacherDisplayName(a).localeCompare(teacherDisplayName(b), "id-ID")),
    [usersQuery.data],
  );

  const studentsQuery = useQuery({
    queryKey: ["parent-links-students", selectedSchoolId],
    queryFn: async () =>
      (
        await api.get<ListResponse<Student>>(
          `/students?offset=0&limit=1000&fields=summary${schoolQuery}`,
        )
      ).data.data ?? [],
  });

  const students = useMemo(
    () =>
      [...(studentsQuery.data ?? [])].sort((a, b) =>
        (a.nama ?? "").localeCompare(b.nama ?? "", "id-ID"),
      ),
    [studentsQuery.data],
  );

  const linksQuery = useQuery({
    queryKey: ["parent-links", selectedSchoolId, parentFilter, studentFilter],
    queryFn: async () => {
      const params = new URLSearchParams({ offset: "0", limit: "500" });
      if (isSuperAdmin && selectedSchoolId) params.set("school_id", selectedSchoolId);
      if (parentFilter) params.set("parent_user_id", parentFilter);
      if (studentFilter) params.set("student_id", studentFilter);
      const res = await api.get<ListResponse<ParentStudentLink>>(
        `/parent-links?${params.toString()}`,
      );
      return res.data;
    },
  });

  const links = useMemo(() => linksQuery.data?.data ?? [], [linksQuery.data]);

  const createMutation = useMutation({
    mutationFn: (payload: CreateParentStudentLinkPayload) => api.post("/parent-links", payload),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["parent-links"] });
      setModalOpen(false);
      setFormError(null);
      showToast("Tautan Orang Tua–Siswa berhasil dibuat", "success");
    },
    onError: (err: unknown) => {
      const status = (err as { response?: { status?: number } })?.response?.status;
      const msg =
        status === 409
          ? "Orang tua ini sudah tertaut dengan siswa tersebut."
          : getErrorMessage(err, "Gagal menautkan orang tua dengan siswa");
      setFormError(msg);
      showToast(msg, "error");
    },
  });

  const deleteMutation = useMutation({
    mutationFn: (id: EntityId) => api.delete(`/parent-links/${id}`),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["parent-links"] });
      setDeleteTarget(null);
      showToast("Tautan Orang Tua–Siswa dihapus", "success");
    },
    onError: (err: unknown) =>
      showToast(getErrorMessage(err, "Gagal menghapus tautan"), "error"),
  });

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    setFormError(null);
    if (!form.parent_user_id || !form.student_id) {
      setFormError("Pilih akun Orang Tua dan Siswa terlebih dahulu.");
      return;
    }
    const raw: CreateParentStudentLinkPayload = {
      ...form,
      school_id: selectedSchoolId || undefined,
    };
    createMutation.mutate(
      auth.stripSchoolId(
        raw as unknown as Record<string, unknown>,
      ) as CreateParentStudentLinkPayload,
    );
  };

  return (
    <div className="space-y-5">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-end sm:justify-between">
        <div>
          <h1 className="text-2xl font-bold tracking-tight text-slate-900">
            Tautan Orang Tua &amp; Siswa
          </h1>
          <p className="mt-0.5 text-sm text-slate-600">
            Hubungkan akun Orang Tua dengan satu atau beberapa anak (serta ayah/ibu/wali untuk satu
            siswa).
          </p>
        </div>
        {canWrite && (
          <button
            type="button"
            onClick={() => {
              setFormError(null);
              setForm({
                parent_user_id: parentFilter,
                student_id: studentFilter,
                relationship: "ayah",
                is_primary: true,
              });
              setModalOpen(true);
            }}
            className="inline-flex min-h-10 items-center gap-2 rounded-xl bg-indigo-600 px-4 py-2 text-sm font-semibold text-white transition hover:bg-indigo-700"
          >
            <Plus className="size-4" /> Tambah Tautan
          </button>
        )}
      </div>

      {/* Filters */}
      <section className="rounded-2xl border border-slate-200 bg-white p-4">
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <label className="grid gap-1 text-xs font-semibold text-slate-600">
            Filter Akun Orang Tua
            <FilterableSelect
              value={parentFilter}
              onChange={setParentFilter}
              options={parentUsers.map((u) => ({
                value: String(getEntityId(u)),
                label: `${teacherDisplayName(u)} (@${u.username})`,
              }))}
              placeholder="Semua Orang Tua"
              filterPlaceholder="Cari nama atau username..."
            />
          </label>
          <label className="grid gap-1 text-xs font-semibold text-slate-600">
            Filter Siswa
            <FilterableSelect
              value={studentFilter}
              onChange={setStudentFilter}
              options={students.map((s) => ({
                value: String(getEntityId(s)),
                label: `${s.nama}${s.nis ? ` — NIS ${s.nis}` : ""}`,
              }))}
              placeholder="Semua Siswa"
              filterPlaceholder="Cari nama atau NIS siswa..."
            />
          </label>
        </div>
      </section>

      {parentUsers.length === 0 && !usersQuery.isLoading && (
        <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-amber-200 bg-amber-50 px-4 py-3 text-xs font-medium text-amber-950">
          <span>
            Belum ada akun dengan peran <b>Orang Tua</b> di sekolah ini. Buat akun Orang Tua terlebih
            dahulu di halaman Pengguna &amp; Pendidik.
          </span>
          <Link
            href="/teachers"
            className="font-bold text-amber-900 underline hover:text-amber-950"
          >
            Buka Pengguna &amp; Pendidik
          </Link>
        </div>
      )}

      {/* Links Table */}
      {linksQuery.isLoading ? (
        <div className="space-y-2 rounded-2xl border border-slate-200 bg-white p-5">
          {Array.from({ length: 4 }).map((_, i) => (
            <div key={i} className="h-11 animate-pulse rounded-xl bg-slate-100" />
          ))}
        </div>
      ) : linksQuery.isError ? (
        <div className="flex items-center justify-between gap-3 rounded-2xl border border-rose-200 bg-rose-50 px-5 py-4 text-sm text-rose-800">
          <div className="flex items-center gap-2">
            <AlertTriangle className="size-4 text-rose-600" />
            <span>Gagal memuat data tautan orang tua.</span>
          </div>
          <button
            type="button"
            onClick={() => void linksQuery.refetch()}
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
                    Akun Orang Tua
                  </th>
                  <th className="px-4 py-3 text-xs font-semibold uppercase tracking-wide text-slate-500">
                    Siswa
                  </th>
                  <th className="px-4 py-3 text-xs font-semibold uppercase tracking-wide text-slate-500">
                    Hubungan
                  </th>
                  <th className="px-4 py-3 text-xs font-semibold uppercase tracking-wide text-slate-500">
                    Kontak Utama
                  </th>
                  <th className="px-4 py-3 text-right text-xs font-semibold uppercase tracking-wide text-slate-500">
                    Aksi
                  </th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {links.length === 0 ? (
                  <tr>
                    <td colSpan={6} className="px-4 py-12 text-center">
                      <Link2 className="mx-auto size-8 text-slate-300" />
                      <div className="mt-2 text-sm font-semibold text-slate-800">
                        Belum ada tautan Orang Tua–Siswa
                      </div>
                      <p className="mt-0.5 text-xs text-slate-500">
                        Klik &ldquo;Tambah Tautan&rdquo; untuk menghubungkan akun Orang Tua dengan
                        anaknya.
                      </p>
                    </td>
                  </tr>
                ) : (
                  links.map((link, idx) => (
                    <tr key={link.id} className="transition hover:bg-slate-50/70">
                      <td className="px-4 py-3 text-xs font-medium text-slate-500 tabular-nums">
                        {idx + 1}
                      </td>
                      <td className="px-4 py-3">
                        <div className="font-semibold text-slate-900">
                          {link.parent_user ? teacherDisplayName(link.parent_user) : "-"}
                        </div>
                        <div className="font-mono text-xs text-slate-500">
                          @{link.parent_user?.username ?? "-"}
                        </div>
                      </td>
                      <td className="px-4 py-3">
                        <div className="font-medium text-slate-900">
                          {link.student?.nama ?? "-"}
                        </div>
                        <div className="text-xs text-slate-500 tabular-nums">
                          {link.student?.nis ? `NIS ${link.student.nis}` : ""}
                          {link.student?.nis && link.student?.nisn ? " · " : ""}
                          {link.student?.nisn ? `NISN ${link.student.nisn}` : ""}
                        </div>
                      </td>
                      <td className="px-4 py-3">
                        <span className="inline-flex rounded-md border border-teal-200 bg-teal-50 px-2 py-0.5 text-xs font-semibold text-teal-800">
                          {RELATIONSHIP_LABEL[link.relationship] ?? link.relationship}
                        </span>
                      </td>
                      <td className="px-4 py-3">
                        {link.is_primary ? (
                          <span className="inline-flex items-center gap-1 rounded-md border border-amber-200 bg-amber-50 px-2 py-0.5 text-xs font-semibold text-amber-800">
                            <Star className="size-3" /> Utama
                          </span>
                        ) : (
                          <span className="text-xs text-slate-400">Sekunder</span>
                        )}
                      </td>
                      <td className="px-4 py-3 text-right">
                        <button
                          type="button"
                          onClick={() => setDeleteTarget(link)}
                          className="inline-flex items-center gap-1 rounded-lg border border-rose-200 bg-rose-50 px-2.5 py-1.5 text-xs font-medium text-rose-700 hover:bg-rose-100"
                        >
                          <Trash2 className="size-3" /> Lepas
                        </button>
                      </td>
                    </tr>
                  ))
                )}
              </tbody>
            </table>
          </div>
        </div>
      )}

      {/* Create Modal */}
      <Modal
        open={modalOpen}
        title="Tambah Tautan Orang Tua – Siswa"
        onClose={() => setModalOpen(false)}
      >
        <form onSubmit={handleSubmit} className="space-y-4">
          <FieldError id="parent-link-error" message={formError} />

          <label className="grid gap-1.5 text-sm font-medium text-slate-700">
            Akun Orang Tua
            <FilterableSelect
              value={form.parent_user_id}
              onChange={(val) => setForm((p) => ({ ...p, parent_user_id: val }))}
              options={parentUsers.map((u) => ({
                value: String(getEntityId(u)),
                label: `${teacherDisplayName(u)} (@${u.username})`,
              }))}
              placeholder="Pilih akun Orang Tua"
              filterPlaceholder="Cari nama atau username..."
              required
            />
          </label>

          <label className="grid gap-1.5 text-sm font-medium text-slate-700">
            Peserta Didik (Siswa)
            <FilterableSelect
              value={form.student_id}
              onChange={(val) => setForm((p) => ({ ...p, student_id: val }))}
              options={students.map((s) => ({
                value: String(getEntityId(s)),
                label: `${s.nama}${s.nis ? ` — NIS ${s.nis}` : s.nisn ? ` — NISN ${s.nisn}` : ""}`,
              }))}
              placeholder="Pilih siswa"
              filterPlaceholder="Cari nama, NIS, atau NISN..."
              required
            />
          </label>

          <div className="space-y-1.5">
            <span className="text-sm font-medium text-slate-700">Hubungan Keluarga</span>
            <div className="grid grid-cols-3 gap-2">
              {PARENT_RELATIONSHIP_OPTIONS.map((opt) => {
                const selected = form.relationship === opt.value;
                return (
                  <button
                    key={opt.value}
                    type="button"
                    onClick={() => setForm((p) => ({ ...p, relationship: opt.value }))}
                    className={`min-h-10 rounded-xl border text-sm font-semibold transition ${
                      selected
                        ? "border-indigo-600 bg-indigo-600 text-white"
                        : "border-slate-200 bg-white text-slate-700 hover:bg-slate-50"
                    }`}
                  >
                    {opt.label}
                  </button>
                );
              })}
            </div>
          </div>

          <label className="flex items-center gap-2 text-sm font-medium text-slate-700">
            <input
              type="checkbox"
              checked={form.is_primary}
              onChange={(e) => setForm((p) => ({ ...p, is_primary: e.target.checked }))}
              className="rounded border-slate-300 text-indigo-600 focus:ring-indigo-500"
            />
            Jadikan kontak utama orang tua/wali
          </label>

          <div className="flex justify-end gap-2 border-t border-slate-100 pt-3">
            <button
              type="button"
              onClick={() => setModalOpen(false)}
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
              Simpan Tautan
            </button>
          </div>
        </form>
      </Modal>

      {/* Delete Modal */}
      <Modal
        open={!!deleteTarget}
        title="Lepas Tautan Orang Tua – Siswa"
        onClose={() => setDeleteTarget(null)}
      >
        {deleteTarget && (
          <div className="space-y-4">
            <p className="text-sm text-slate-700">
              Lepas tautan antara{" "}
              <span className="font-semibold text-slate-900">
                {deleteTarget.parent_user ? teacherDisplayName(deleteTarget.parent_user) : "-"}
              </span>{" "}
              dan{" "}
              <span className="font-semibold text-slate-900">
                {deleteTarget.student?.nama ?? "-"}
              </span>
              ? Akun Orang Tua tidak akan lagi melihat data akademik siswa ini.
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
                Lepas Tautan
              </button>
            </div>
          </div>
        )}
      </Modal>
    </div>
  );
}
