"use client";

import { useDeferredValue, useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "@/lib/api/client";
import {
  ACTIVE_SCHOOL_STORAGE_KEY,
  ALL_ROLES,
  auth,
  getRoleBadgeStyle,
  getRoleLabel,
  normalizeRole,
  SCHOOL_MANAGEABLE_ROLES,
  type CanonicalRole,
} from "@/lib/auth";
import type { EntityId, ListResponse } from "@/types/api";
import { getEntityId } from "@/types/api";
import { DataTable } from "@/components/ui/data-table";
import { FieldError, getErrorMessage } from "@/components/ui/form-field";
import { FilterableSelect } from "@/components/ui/filterable-select";
import { Modal } from "@/components/ui/modal";
import { useToast } from "@/components/ui/toast-provider";
import type { Teacher } from "@/types/teacher";
import { teacherDisplayName } from "@/types/teacher";
import type { Student } from "@/types/student";
import { useRoleGuard } from "@/hooks/use-role-guard";
import { Eye, EyeOff, LogIn, Pencil, Plus, Trash2, UserCog } from "lucide-react";
import { useSchool } from "@/context/school-context";

const DEFAULT_LIMIT = 15;

type CreateForm = {
  password: string;
  role: CanonicalRole;
  nama_lengkap: string;
  email: string;
  nip: string;
  no_hp: string;
  school_id?: string;
  student_id?: string;
};

type CreateTeacherResponse = {
  message?: string;
  data?: {
    id?: string;
    username?: string;
    nama_lengkap?: string;
    role?: string;
    school_id?: string;
    student_id?: string | null;
  };
  username?: string;
};

type EditForm = {
  nama_lengkap: string;
  email: string;
  nip: string;
  no_hp: string;
  jenis_kelamin: string;
  tempat_lahir: string;
  tanggal_lahir: string;
  alamat: string;
  role: CanonicalRole;
  new_password: string;
};

const emptyCreate: CreateForm = {
  password: "",
  role: "guru_mapel",
  nama_lengkap: "",
  email: "",
  nip: "",
  no_hp: "",
  student_id: "",
};

const emptyEdit: EditForm = {
  nama_lengkap: "",
  email: "",
  nip: "",
  no_hp: "",
  jenis_kelamin: "",
  tempat_lahir: "",
  tanggal_lahir: "",
  alamat: "",
  role: "guru_mapel",
  new_password: "",
};

const PREFIX_TITLES = new Set([
  "hj",
  "h",
  "dr",
  "drs",
  "dra",
  "ir",
  "prof",
  "kh",
  "ust",
  "ustadz",
  "ustadzah",
  "ny",
  "ibu",
  "bu",
  "bpk",
  "pak",
]);

const SUFFIX_TITLES = new Set([
  "spd",
  "spdi",
  "spdaud",
  "spdsd",
  "mpd",
  "mpdi",
  "sag",
  "ssi",
  "ssos",
  "skom",
  "spsi",
  "se",
  "sh",
  "st",
  "sp",
  "msi",
  "mag",
  "mm",
  "mh",
  "mt",
  "amd",
  "ama",
  "amapd",
  "phd",
  "dr",
]);

const DEGREE_TOKEN_RE = /^[a-z]{1,2}\.[a-z]{1,4}(\.[a-z]{1,4})*\.?$/i;

function normalizeTitleToken(token: string): string {
  return token
    .normalize("NFD")
    .replace(/[\u0300-\u036f]/g, "")
    .toLowerCase()
    .replace(/[^a-z0-9]/g, "");
}

function previewAutoUsername(fullName: string): string {
  const withoutComma = fullName.split(",")[0]?.trim() ?? "";
  if (!withoutComma) return "";
  const tokens = withoutComma.split(/\s+/).filter(Boolean);
  while (tokens.length > 0 && PREFIX_TITLES.has(normalizeTitleToken(tokens[0]))) {
    tokens.shift();
  }
  while (
    tokens.length > 0 &&
    (DEGREE_TOKEN_RE.test(tokens[tokens.length - 1]) ||
      SUFFIX_TITLES.has(normalizeTitleToken(tokens[tokens.length - 1])))
  ) {
    tokens.pop();
  }
  const words = tokens.map(normalizeTitleToken).filter(Boolean);
  if (words.length === 0) return "";
  if (words.length === 1) return words[0];
  return `${words[0]}.${words[words.length - 1]}`;
}

function Field({
  label,
  required,
  children,
}: {
  label: string;
  required?: boolean;
  children: React.ReactNode;
}) {
  return (
    <label className="flex flex-col gap-1.5 text-sm">
      <span className="font-medium text-slate-700">
        {label}
        {required && (
          <span aria-hidden="true" className="ml-1 text-rose-500">
            *
          </span>
        )}
      </span>
      {children}
    </label>
  );
}

const inputCls =
  "w-full rounded-xl border border-slate-200 px-3 py-2.5 text-sm outline-none transition focus:border-indigo-500 focus:ring-2 focus:ring-indigo-500/10";
const selectCls = inputCls + " bg-white";

function RoleBadge({ role }: { role?: string }) {
  return (
    <span
      className={`inline-flex items-center rounded-md border px-2 py-0.5 text-xs font-semibold ${getRoleBadgeStyle(role)}`}
    >
      {getRoleLabel(role)}
    </span>
  );
}

export default function TeachersPage() {
  useRoleGuard(["super_admin", "admin"]);
  const { selectedSchoolId, schools } = useSchool();
  const queryClient = useQueryClient();
  const { showToast } = useToast();
  const [createError, setCreateError] = useState<string | null>(null);
  const [editError, setEditError] = useState<string | null>(null);
  const role = auth.getRole();
  const username = auth.getUsername();
  const isSuperAdmin = role === "super_admin";

  const [offset, setOffset] = useState(0);
  const [limit, setLimit] = useState(DEFAULT_LIMIT);
  const [search, setSearch] = useState("");
  const [roleFilter, setRoleFilter] = useState<string>("all");
  const deferredSearch = useDeferredValue(search);

  const [createOpen, setCreateOpen] = useState(false);
  const [createForm, setCreateForm] = useState<CreateForm>(emptyCreate);
  const [showCreatePwd, setShowCreatePwd] = useState(false);

  const [editTarget, setEditTarget] = useState<Teacher | null>(null);
  const [editForm, setEditForm] = useState<EditForm>(emptyEdit);
  const [showEditPwd, setShowEditPwd] = useState(false);

  const [deleteTarget, setDeleteTarget] = useState<Teacher | null>(null);

  const assignableRoles: readonly CanonicalRole[] = isSuperAdmin
    ? ALL_ROLES
    : SCHOOL_MANAGEABLE_ROLES;

  const filterTabs: Array<{ value: string; label: string }> = [
    { value: "all", label: "Semua" },
    { value: "kepsek", label: "Kepala Sekolah" },
    { value: "wali_kelas", label: "Wali Kelas" },
    { value: "guru_mapel", label: "Guru Mapel" },
    { value: "siswa", label: "Siswa" },
    { value: "orang_tua", label: "Orang Tua" },
    ...(isSuperAdmin ? [{ value: "admin", label: "Admin Sekolah" }] : []),
  ];

  // Fetch full list for accurate client-side search & role filter pills (up to 500 school users).
  const { data, isLoading, isError } = useQuery({
    queryKey: ["teachers", selectedSchoolId, role ?? "", username ?? ""],
    queryFn: async () => {
      const params = new URLSearchParams({ offset: "0", limit: "500" });
      if (isSuperAdmin && selectedSchoolId) params.set("school_id", selectedSchoolId);
      const res = await api.get<ListResponse<Teacher>>(`/teachers?${params}`);
      return res.data;
    },
  });

  const targetSchoolForCreate = createForm.school_id || selectedSchoolId || "";
  const studentsQuery = useQuery({
    queryKey: ["students-for-user-binding", targetSchoolForCreate],
    enabled: createOpen && createForm.role === "siswa" && (!isSuperAdmin || Boolean(targetSchoolForCreate)),
    queryFn: async () => {
      const qs =
        isSuperAdmin && targetSchoolForCreate
          ? `&school_id=${encodeURIComponent(targetSchoolForCreate)}`
          : "";
      const res = await api.get<ListResponse<Student>>(`/students?offset=0&limit=1000${qs}`);
      return res.data.data ?? [];
    },
  });

  const studentOptions = useMemo(
    () =>
      (studentsQuery.data ?? []).map((s) => ({
        value: getEntityId(s),
        label: `${s.nama}${s.nis ? ` — NIS ${s.nis}` : s.nisn ? ` — NISN ${s.nisn}` : ""}`,
      })),
    [studentsQuery.data],
  );

  const allUsers = useMemo(() => data?.data ?? [], [data?.data]);

  const roleCounts = useMemo(() => {
    const counts: Record<string, number> = { all: allUsers.length };
    for (const u of allUsers) {
      const norm = normalizeRole(u.role) ?? "guru_mapel";
      counts[norm] = (counts[norm] ?? 0) + 1;
    }
    return counts;
  }, [allUsers]);

  const filteredUsers = useMemo(() => {
    const q = deferredSearch.trim().toLowerCase();
    return allUsers.filter((u) => {
      const norm = normalizeRole(u.role) ?? "guru_mapel";
      if (roleFilter !== "all" && norm !== roleFilter) return false;
      if (!q) return true;
      return (
        teacherDisplayName(u).toLowerCase().includes(q) ||
        u.username.toLowerCase().includes(q) ||
        (u.email ?? "").toLowerCase().includes(q) ||
        (u.nip ?? "").toLowerCase().includes(q)
      );
    });
  }, [allUsers, roleFilter, deferredSearch]);

  const pagedUsers = useMemo(
    () => filteredUsers.slice(offset, offset + limit),
    [filteredUsers, offset, limit],
  );

  const createMutation = useMutation({
    mutationFn: (payload: Record<string, unknown>) =>
      api.post<CreateTeacherResponse>("/teachers", payload),
    onSuccess: (res) => {
      queryClient.invalidateQueries({ queryKey: ["teachers"] });
      setCreateOpen(false);
      setCreateForm(emptyCreate);
      setCreateError(null);
      const createdUsername = res.data?.data?.username ?? res.data?.username;
      showToast(
        createdUsername
          ? `Akun berhasil dibuat. Username: ${createdUsername}`
          : "Akun pengguna berhasil dibuat",
        "success",
      );
    },
    onError: (e: unknown) => {
      const message = getErrorMessage(e, "Gagal membuat akun pengguna");
      setCreateError(message);
      showToast(message, "error");
    },
  });

  const updateMutation = useMutation({
    mutationFn: ({ id, payload }: { id: EntityId; payload: object }) =>
      api.put(`/teachers/${id}`, payload),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["teachers"] });
      setEditTarget(null);
      setEditError(null);
      showToast("Data pengguna berhasil diperbarui", "success");
    },
    onError: (e: unknown) => {
      const message = getErrorMessage(e, "Gagal memperbarui pengguna");
      setEditError(message);
      showToast(message, "error");
    },
  });

  const deleteMutation = useMutation({
    mutationFn: (id: EntityId) => api.delete(`/teachers/${id}`),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["teachers"] });
      queryClient.invalidateQueries({ queryKey: ["teachers-lookup"] });
      queryClient.invalidateQueries({ queryKey: ["classes"] });
      queryClient.invalidateQueries({ queryKey: ["dashboard"] });
      setDeleteTarget(null);
      showToast("Akun pengguna berhasil dihapus", "success");
    },
    onError: (error: unknown) =>
      showToast(getErrorMessage(error, "Gagal menghapus pengguna"), "error"),
  });

  const impersonateMutation = useMutation({
    mutationFn: async (t: Teacher) => {
      const res = await api.post<{ token: string; access_token: string }>(
        `/users/${getEntityId(t)}/impersonate`,
        {},
      );
      return { data: res.data, teacher: t };
    },
    onSuccess: ({ data: resData, teacher }) => {
      const targetToken = resData.access_token || resData.token;
      if (!targetToken) {
        showToast("Token tidak diterima dari server", "error");
        return;
      }
      auth.startImpersonation(targetToken);
      try {
        window.localStorage.removeItem(ACTIVE_SCHOOL_STORAGE_KEY);
      } catch {
        // storage unavailable
      }
      queryClient.clear();
      showToast("Masuk sebagai " + teacherDisplayName(teacher), "success");
      window.location.href = "/dashboard";
    },
    onError: (err: unknown) => {
      showToast(getErrorMessage(err, "Gagal masuk sebagai pengguna"), "error");
    },
  });

  const onOpenCreate = () => {
    setCreateForm({
      ...emptyCreate,
      school_id: selectedSchoolId || undefined,
    });
    setCreateError(null);
    setShowCreatePwd(false);
    setCreateOpen(true);
  };

  const onOpenEdit = (t: Teacher) => {
    setEditError(null);
    setEditTarget(t);
    setEditForm({
      nama_lengkap: t.nama_lengkap ?? t.full_name ?? t.name ?? "",
      email: t.email ?? "",
      nip: t.nip ?? "",
      no_hp: t.no_hp ?? "",
      jenis_kelamin: t.jenis_kelamin ?? "",
      tempat_lahir: t.tempat_lahir ?? "",
      tanggal_lahir: t.tanggal_lahir ? t.tanggal_lahir.slice(0, 10) : "",
      alamat: t.alamat ?? "",
      role: normalizeRole(t.role) ?? "guru_mapel",
      new_password: "",
    });
    setShowEditPwd(false);
  };

  const onSubmitCreate = (e: React.FormEvent) => {
    e.preventDefault();
    const namaLengkap = createForm.nama_lengkap.trim();
    if (!namaLengkap) {
      setCreateError("Nama lengkap wajib diisi");
      return;
    }
    setCreateError(null);
    const base: Record<string, unknown> = {
      nama_lengkap: namaLengkap,
      password: createForm.password,
      role: createForm.role,
      email: createForm.email.trim(),
      nip: createForm.nip.trim(),
      no_hp: createForm.no_hp.trim(),
    };
    if (createForm.role === "siswa" && createForm.student_id) {
      base.student_id = createForm.student_id;
    }
    if (isSuperAdmin && createForm.role !== "super_admin") {
      const targetSchoolId = createForm.school_id || selectedSchoolId;
      if (targetSchoolId) base.school_id = targetSchoolId;
    }
    createMutation.mutate(auth.stripSchoolId(base));
  };

  const onSubmitEdit = (e: React.FormEvent) => {
    e.preventDefault();
    if (!editTarget) return;
    const payload: Record<string, unknown> = {
      nama_lengkap: editForm.nama_lengkap,
      email: editForm.email,
      nip: editForm.nip,
      no_hp: editForm.no_hp,
      jenis_kelamin: editForm.jenis_kelamin,
      tempat_lahir: editForm.tempat_lahir,
      alamat: editForm.alamat,
      role: editForm.role,
    };
    if (editForm.tanggal_lahir) payload.tanggal_lahir = editForm.tanggal_lahir;
    if (editForm.new_password) payload.new_password = editForm.new_password;
    updateMutation.mutate({ id: getEntityId(editTarget), payload });
  };

  const canImpersonateTarget = (t: Teacher): boolean => {
    const targetNorm = normalizeRole(t.role);
    if (!targetNorm || targetNorm === "super_admin") return false;
    if (t.username === auth.getUsername()) return false;
    if (auth.isImpersonating()) return false;
    if (isSuperAdmin) return true;
    return targetNorm !== "admin";
  };

  const canEditOrDeleteTarget = (t: Teacher): boolean => {
    const targetNorm = normalizeRole(t.role);
    if (targetNorm === "super_admin") return false;
    if (targetNorm === "admin" && !isSuperAdmin) return false;
    return true;
  };

  return (
    <>
      <div className="mb-5 flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div>
          <h1 className="text-2xl font-bold tracking-tight text-slate-900">
            Pengguna &amp; Pendidik
          </h1>
          <p className="mt-0.5 text-sm text-slate-600">
            Kelola akun Kepala Sekolah, Wali Kelas, Guru Mapel, Siswa, dan Orang Tua.
          </p>
        </div>
        <button
          onClick={onOpenCreate}
          className="inline-flex min-h-10 items-center gap-2 rounded-xl bg-indigo-600 px-4 py-2 text-sm font-semibold text-white transition hover:bg-indigo-700"
        >
          <Plus className="size-4" /> Tambah Pengguna
        </button>
      </div>

      {/* Role Filter Pills + Search */}
      <div className="mb-4 flex flex-col gap-3 lg:flex-row lg:items-center lg:justify-between">
        <div className="flex flex-wrap gap-1.5" role="tablist" aria-label="Filter peran pengguna">
          {filterTabs.map((tab) => {
            const active = roleFilter === tab.value;
            const count = roleCounts[tab.value] ?? 0;
            return (
              <button
                key={tab.value}
                type="button"
                role="tab"
                aria-selected={active}
                onClick={() => {
                  setRoleFilter(tab.value);
                  setOffset(0);
                }}
                className={`inline-flex min-h-9 items-center gap-1.5 rounded-xl border px-3 py-1.5 text-xs font-semibold transition ${
                  active
                    ? "border-indigo-600 bg-indigo-600 text-white"
                    : "border-slate-200 bg-white text-slate-700 hover:border-slate-300 hover:bg-slate-50"
                }`}
              >
                <span>{tab.label}</span>
                <span
                  className={`rounded-md px-1.5 py-0.5 text-[11px] tabular-nums ${
                    active ? "bg-indigo-500 text-white" : "bg-slate-100 text-slate-600"
                  }`}
                >
                  {count}
                </span>
              </button>
            );
          })}
        </div>

        <input
          type="text"
          placeholder="Cari nama, username, NIP, email..."
          value={search}
          onChange={(e) => {
            setSearch(e.target.value);
            setOffset(0);
          }}
          className="w-full rounded-xl border border-slate-200 bg-white px-3.5 py-2 text-sm text-slate-800 outline-none transition focus:border-indigo-500 focus:ring-2 focus:ring-indigo-500/15 lg:w-72"
        />
      </div>

      {isLoading && <p className="text-sm text-slate-500">Memuat data pengguna...</p>}
      {isError && <p className="text-sm text-rose-600">Gagal mengambil data pengguna.</p>}

      {!!data && (
        <DataTable
          searchable={false}
          rows={pagedUsers}
          total={filteredUsers.length}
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
              key: "name",
              header: "Nama Lengkap",
              render: (t) => (
                <div>
                  <div className="font-semibold text-slate-900">{teacherDisplayName(t)}</div>
                  <div className="text-xs text-slate-500">
                    {t.email || "-"}
                    {t.nip ? ` · NIP ${t.nip}` : ""}
                  </div>
                </div>
              ),
            },
            {
              key: "username",
              header: "Username",
              render: (t) => <span className="font-mono text-sm text-slate-700">{t.username}</span>,
            },
            {
              key: "role",
              header: "Peran",
              render: (t) => <RoleBadge role={t.role} />,
            },
            ...(isSuperAdmin
              ? [
                  {
                    key: "school",
                    header: "Sekolah",
                    render: (t: Teacher) => (
                      <span className="text-sm text-slate-700">
                        {t.school?.name ?? t.school_id ?? "-"}
                      </span>
                    ),
                  },
                ]
              : []),
            {
              key: "aksi",
              header: "Aksi",
              className: "text-right",
              render: (t) => {
                const editable = canEditOrDeleteTarget(t);
                return (
                  <div className="flex flex-wrap justify-end gap-1.5">
                    {canImpersonateTarget(t) && (
                      <button
                        type="button"
                        onClick={() => impersonateMutation.mutate(t)}
                        disabled={impersonateMutation.isPending}
                        title={`Masuk sebagai ${teacherDisplayName(t)}`}
                        className="inline-flex items-center gap-1 rounded-lg border border-indigo-200 bg-indigo-50 px-2.5 py-1.5 text-xs font-medium text-indigo-700 transition hover:bg-indigo-100 disabled:cursor-not-allowed disabled:opacity-50"
                      >
                        <LogIn className="size-3" /> Masuk Sebagai
                      </button>
                    )}
                    {editable && (
                      <>
                        <button
                          type="button"
                          onClick={() => onOpenEdit(t)}
                          className="inline-flex items-center gap-1 rounded-lg border border-slate-300 px-2.5 py-1.5 text-xs font-medium text-slate-700 transition hover:bg-slate-100"
                        >
                          <Pencil className="size-3" /> Edit
                        </button>
                        <button
                          type="button"
                          onClick={() => setDeleteTarget(t)}
                          className="inline-flex items-center gap-1 rounded-lg border border-rose-200 bg-rose-50 px-2.5 py-1.5 text-xs font-medium text-rose-700 transition hover:bg-rose-100"
                        >
                          <Trash2 className="size-3" /> Hapus
                        </button>
                      </>
                    )}
                  </div>
                );
              },
            },
          ]}
        />
      )}

      {/* Modal Tambah */}
      <Modal open={createOpen} title="Tambah Akun Pengguna" onClose={() => setCreateOpen(false)}>
        <form onSubmit={onSubmitCreate} className="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <div className="sm:col-span-2">
            <FieldError
              id="teacher-create-error"
              message={createError}
              onReload={() => window.location.reload()}
            />
          </div>
          <div className="flex flex-col gap-1.5 sm:col-span-2">
            <Field label="Nama Lengkap" required>
              <input
                className={inputCls}
                placeholder="Contoh: Budi Santoso, S.Pd"
                value={createForm.nama_lengkap}
                onChange={(e) => setCreateForm((p) => ({ ...p, nama_lengkap: e.target.value }))}
                required
              />
            </Field>
            {(() => {
              const previewUsername = previewAutoUsername(createForm.nama_lengkap);
              return previewUsername ? (
                <p className="text-xs text-slate-500">
                  Username login otomatis:{" "}
                  <span className="font-mono font-semibold text-emerald-700">
                    {previewUsername}
                  </span>{" "}
                  <span className="text-slate-400">(disesuaikan otomatis jika sudah dipakai)</span>
                </p>
              ) : (
                <p className="text-xs text-slate-400">
                  Username login dibuat otomatis dari nama lengkap.
                </p>
              );
            })()}
          </div>

          <Field label="Peran" required>
            <select
              className={selectCls}
              value={createForm.role}
              onChange={(e) =>
                setCreateForm((p) => ({
                  ...p,
                  role: e.target.value as CanonicalRole,
                  student_id: e.target.value === "siswa" ? p.student_id : "",
                }))
              }
            >
              {assignableRoles.map((r) => (
                <option key={r} value={r}>
                  {getRoleLabel(r)}
                </option>
              ))}
            </select>
          </Field>

          <Field label="Password" required>
            <div className="relative">
              <input
                type={showCreatePwd ? "text" : "password"}
                className={inputCls + " pr-10"}
                placeholder="Min. 6 karakter"
                value={createForm.password}
                onChange={(e) => setCreateForm((p) => ({ ...p, password: e.target.value }))}
                required
                minLength={6}
              />
              <button
                type="button"
                onClick={() => setShowCreatePwd((v) => !v)}
                className="absolute right-1 top-1/2 inline-flex min-h-11 min-w-11 -translate-y-1/2 items-center justify-center text-slate-400 hover:text-slate-700"
              >
                {showCreatePwd ? <EyeOff className="size-4" /> : <Eye className="size-4" />}
              </button>
            </div>
          </Field>

          {createForm.role === "siswa" && (
            <div className="sm:col-span-2">
              <Field label="Tautkan ke Data Siswa (Opsional)">
                <FilterableSelect
                  selectClassName={`${selectCls} min-h-11`}
                  placeholder="— Pilih data siswa untuk ditautkan —"
                  filterPlaceholder="Cari nama siswa atau NIS..."
                  value={createForm.student_id ?? ""}
                  onChange={(value) => setCreateForm((p) => ({ ...p, student_id: value }))}
                  options={studentOptions}
                />
              </Field>
            </div>
          )}

          <Field label="Email">
            <input
              type="email"
              className={inputCls}
              placeholder="email@sekolah.sch.id"
              value={createForm.email}
              onChange={(e) => setCreateForm((p) => ({ ...p, email: e.target.value }))}
            />
          </Field>

          <Field label="NIP (untuk Pendidik)">
            <input
              className={`${inputCls} tabular-nums`}
              placeholder="NIP (opsional)"
              value={createForm.nip}
              onChange={(e) => setCreateForm((p) => ({ ...p, nip: e.target.value }))}
            />
          </Field>

          <Field label="No. HP">
            <input
              className={`${inputCls} tabular-nums`}
              placeholder="08xx-xxxx-xxxx"
              value={createForm.no_hp}
              onChange={(e) => setCreateForm((p) => ({ ...p, no_hp: e.target.value }))}
            />
          </Field>

          {isSuperAdmin && createForm.role !== "super_admin" && (
            <Field label="Sekolah" required>
              <FilterableSelect
                selectClassName={`${selectCls} min-h-11`}
                placeholder="Pilih Sekolah"
                value={createForm.school_id ?? ""}
                onChange={(value) => setCreateForm((p) => ({ ...p, school_id: value || undefined }))}
                options={schools.map((s) => ({ value: getEntityId(s), label: s.name }))}
                required
              />
            </Field>
          )}

          <div className="modal-footer flex justify-end gap-2 border-t border-slate-100 pt-2 sm:col-span-2">
            <button
              type="button"
              onClick={() => setCreateOpen(false)}
              className="min-h-11 rounded-xl border border-slate-200 px-4 py-2 text-sm font-medium text-slate-700 transition duration-150 hover:bg-slate-50"
            >
              Batal
            </button>
            <button
              type="submit"
              disabled={createMutation.isPending}
              className="inline-flex min-h-11 items-center gap-2 rounded-xl bg-indigo-600 px-5 py-2 text-sm font-semibold text-white transition duration-150 hover:bg-indigo-700 disabled:opacity-60"
            >
              <UserCog className="size-4" />
              {createMutation.isPending ? "Menyimpan..." : "Buat Akun"}
            </button>
          </div>
        </form>
      </Modal>

      {/* Modal Edit */}
      <Modal
        open={!!editTarget}
        title={`Edit: ${teacherDisplayName(editTarget ?? { username: "" })}`}
        onClose={() => setEditTarget(null)}
      >
        {editTarget && (
          <form onSubmit={onSubmitEdit} className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <div className="sm:col-span-2">
              <FieldError
                id="teacher-edit-error"
                message={editError}
                onReload={() => window.location.reload()}
              />
            </div>
            <Field label="Nama Lengkap">
              <input
                className={inputCls}
                value={editForm.nama_lengkap}
                onChange={(e) => setEditForm((p) => ({ ...p, nama_lengkap: e.target.value }))}
                placeholder="Nama lengkap"
              />
            </Field>
            <Field label="Peran">
              <select
                className={selectCls}
                value={editForm.role}
                onChange={(e) =>
                  setEditForm((p) => ({ ...p, role: e.target.value as CanonicalRole }))
                }
              >
                {assignableRoles.map((r) => (
                  <option key={r} value={r}>
                    {getRoleLabel(r)}
                  </option>
                ))}
              </select>
            </Field>
            <Field label="Email">
              <input
                type="email"
                className={inputCls}
                value={editForm.email}
                onChange={(e) => setEditForm((p) => ({ ...p, email: e.target.value }))}
                placeholder="Email"
              />
            </Field>
            <Field label="NIP">
              <input
                className={`${inputCls} tabular-nums`}
                value={editForm.nip}
                onChange={(e) => setEditForm((p) => ({ ...p, nip: e.target.value }))}
                placeholder="NIP"
              />
            </Field>
            <Field label="No. HP">
              <input
                className={`${inputCls} tabular-nums`}
                value={editForm.no_hp}
                onChange={(e) => setEditForm((p) => ({ ...p, no_hp: e.target.value }))}
                placeholder="No. HP"
              />
            </Field>
            <Field label="Jenis Kelamin">
              <select
                className={selectCls}
                value={editForm.jenis_kelamin}
                onChange={(e) => setEditForm((p) => ({ ...p, jenis_kelamin: e.target.value }))}
              >
                <option value="">Pilih</option>
                <option value="Laki-laki">Laki-laki</option>
                <option value="Perempuan">Perempuan</option>
              </select>
            </Field>
            <Field label="Tempat Lahir">
              <input
                className={inputCls}
                value={editForm.tempat_lahir}
                onChange={(e) => setEditForm((p) => ({ ...p, tempat_lahir: e.target.value }))}
                placeholder="Kota kelahiran"
              />
            </Field>
            <Field label="Tanggal Lahir">
              <input
                type="date"
                className={inputCls}
                value={editForm.tanggal_lahir}
                onChange={(e) => setEditForm((p) => ({ ...p, tanggal_lahir: e.target.value }))}
              />
            </Field>
            <Field label="Alamat">
              <textarea
                className={inputCls + " resize-none"}
                rows={2}
                value={editForm.alamat}
                onChange={(e) => setEditForm((p) => ({ ...p, alamat: e.target.value }))}
                placeholder="Alamat lengkap"
              />
            </Field>
            <Field label="Password Baru (opsional)">
              <div className="relative">
                <input
                  type={showEditPwd ? "text" : "password"}
                  className={inputCls + " pr-10"}
                  value={editForm.new_password}
                  onChange={(e) => setEditForm((p) => ({ ...p, new_password: e.target.value }))}
                  placeholder="Kosongkan jika tidak diubah"
                  minLength={editForm.new_password ? 6 : undefined}
                />
                <button
                  type="button"
                  onClick={() => setShowEditPwd((v) => !v)}
                  className="absolute right-1 top-1/2 inline-flex min-h-11 min-w-11 -translate-y-1/2 items-center justify-center text-slate-400 hover:text-slate-700"
                >
                  {showEditPwd ? <EyeOff className="size-4" /> : <Eye className="size-4" />}
                </button>
              </div>
            </Field>

            <div className="modal-footer flex justify-end gap-2 border-t border-slate-100 pt-2 sm:col-span-2">
              <button
                type="button"
                onClick={() => setEditTarget(null)}
                className="min-h-11 rounded-xl border border-slate-200 px-4 py-2 text-sm font-medium text-slate-700 transition duration-150 hover:bg-slate-50"
              >
                Batal
              </button>
              <button
                type="submit"
                disabled={updateMutation.isPending}
                className="inline-flex min-h-11 items-center gap-2 rounded-xl bg-indigo-600 px-5 py-2 text-sm font-semibold text-white transition duration-150 hover:bg-indigo-700 disabled:opacity-60"
              >
                {updateMutation.isPending ? "Menyimpan..." : "Simpan Perubahan"}
              </button>
            </div>
          </form>
        )}
      </Modal>

      {/* Modal Hapus */}
      <Modal open={!!deleteTarget} title="Konfirmasi Hapus" onClose={() => setDeleteTarget(null)}>
        {deleteTarget && (
          <div className="space-y-4">
            <p className="text-sm text-slate-700">
              Yakin ingin menghapus akun{" "}
              <span className="font-semibold">{teacherDisplayName(deleteTarget)}</span> (
              {deleteTarget.username})?
              <br />
              <span className="text-xs text-rose-600">Aksi ini tidak bisa dibatalkan.</span>
            </p>
            <div className="flex justify-end gap-2">
              <button
                onClick={() => setDeleteTarget(null)}
                className="min-h-11 rounded-xl border border-slate-200 px-4 py-2 text-sm font-medium text-slate-700 transition duration-150 hover:bg-slate-50"
              >
                Batal
              </button>
              <button
                onClick={() => deleteMutation.mutate(getEntityId(deleteTarget))}
                disabled={deleteMutation.isPending}
                className="rounded-xl bg-rose-600 px-4 py-2 text-sm font-semibold text-white transition hover:bg-rose-700 disabled:opacity-60"
              >
                {deleteMutation.isPending ? "Menghapus..." : "Hapus"}
              </button>
            </div>
          </div>
        )}
      </Modal>
    </>
  );
}
