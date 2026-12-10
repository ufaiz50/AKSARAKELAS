"use client";

import { useEffect, useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { BookOpenCheck, ChevronDown, ChevronRight, Copy, Loader2, Pencil, Plus, Trash2 } from "lucide-react";
import { api } from "@/lib/api/client";
import { auth } from "@/lib/auth";
import { getEntityId, type EntityId, type ListResponse } from "@/types/api";
import type { ClassItem } from "@/types/class";
import { useRoleGuard } from "@/hooks/use-role-guard";
import { useSchool } from "@/context/school-context";
import { Modal } from "@/components/ui/modal";
import { FieldError, getErrorMessage } from "@/components/ui/form-field";
import { useToast } from "@/components/ui/toast-provider";

type TemplateNode = {
  id: EntityId;
  code: string;
  title: string;
  category: string;
  node_type: string;
  children?: TemplateNode[];
};

type CurriculumTemplate = {
  id: EntityId;
  school_id?: string | null;
  code: string;
  name: string;
  version: string;
  phase: string;
  source: string;
  is_active?: boolean;
  nodes?: TemplateNode[];
};

type AcademicYear = { id?: EntityId; uuid?: EntityId; year: string; is_active?: boolean };

type TemplateFormState = {
  code: string;
  name: string;
  version: string;
  phase: string;
  source: string;
  is_active: boolean;
};

const emptyForm: TemplateFormState = {
  code: "",
  name: "",
  version: "1.0",
  phase: "pondasi",
  source: "Kurikulum Sekolah",
  is_active: true,
};

export default function CurriculumTemplatesPage() {
  useRoleGuard(["super_admin", "admin"]);
  const { showToast } = useToast();
  const queryClient = useQueryClient();
  const { selectedSchoolId } = useSchool();
  const isSuperAdmin = auth.getRole() === "super_admin";

  const [selected, setSelected] = useState<CurriculumTemplate | null>(null);
  const [classId, setClassId] = useState("");
  const [academicYear, setAcademicYear] = useState("");
  const [semester, setSemester] = useState(1);
  const [expanded, setExpanded] = useState<Set<string>>(new Set());

  const [openModal, setOpenModal] = useState(false);
  const [editing, setEditing] = useState<CurriculumTemplate | null>(null);
  const [deleting, setDeleting] = useState<CurriculumTemplate | null>(null);
  const [form, setForm] = useState<TemplateFormState>(emptyForm);
  const [formError, setFormError] = useState<string | null>(null);

  const canFetch = !isSuperAdmin || !!selectedSchoolId;
  const schoolParam = selectedSchoolId ? `?school_id=${encodeURIComponent(selectedSchoolId)}` : "";

  useEffect(() => {
    setClassId("");
  }, [selectedSchoolId]);

  const templatesQ = useQuery({
    queryKey: ["curriculum-templates", selectedSchoolId],
    enabled: canFetch,
    queryFn: async () =>
      (await api.get<{ data: CurriculumTemplate[] }>(`/curriculum-templates${schoolParam}`)).data.data,
  });

  const detailQ = useQuery({
    queryKey: ["curriculum-template", selected?.id, selectedSchoolId],
    enabled: !!selected && canFetch,
    queryFn: async () =>
      (await api.get<{ data: CurriculumTemplate }>(`/curriculum-templates/${selected!.id}${schoolParam}`)).data.data,
  });

  const classesQ = useQuery({
    queryKey: ["curriculum-template-classes", selectedSchoolId],
    enabled: canFetch,
    queryFn: async () =>
      (
        await api.get<ListResponse<ClassItem>>(
          `/classes?offset=0&limit=500${selectedSchoolId ? `&school_id=${encodeURIComponent(selectedSchoolId)}` : ""}`
        )
      ).data,
  });

  const yearsQ = useQuery({
    queryKey: ["curriculum-template-years", selectedSchoolId],
    enabled: canFetch,
    queryFn: async () =>
      (
        await api.get<ListResponse<AcademicYear>>(
          `/academic-years?offset=0&limit=100${selectedSchoolId ? `&school_id=${encodeURIComponent(selectedSchoolId)}` : ""}`
        )
      ).data,
  });

  const applyMutation = useMutation({
    mutationFn: () =>
      api.post(
        `/curriculum-templates/${selected!.id}/apply`,
        auth.stripSchoolId({
          school_id: selectedSchoolId || undefined,
          class_id: classId || undefined,
          academic_year: academicYear,
          semester,
        })
      ),
    onSuccess: (res) => {
      showToast(`Template diterapkan: ${res.data.created_subjects} struktur dibuat`, "success");
      queryClient.invalidateQueries({ queryKey: ["subjects"] });
    },
    onError: (error: unknown) => {
      showToast(getErrorMessage(error, "Gagal menerapkan template"), "error");
    },
  });

  const saveMutation = useMutation({
    mutationFn: async () => {
      const payload = auth.stripSchoolId({
        school_id: selectedSchoolId || undefined,
        code: form.code.trim(),
        name: form.name.trim(),
        version: form.version.trim(),
        phase: form.phase.trim(),
        source: form.source.trim(),
        is_active: form.is_active,
      });
      if (editing) {
        return api.put<{ data: CurriculumTemplate }>(`/curriculum-templates/${editing.id}`, payload);
      }
      return api.post<{ data: CurriculumTemplate }>("/curriculum-templates", payload);
    },
    onSuccess: (res) => {
      queryClient.invalidateQueries({ queryKey: ["curriculum-templates"] });
      if (editing && selected?.id === editing.id) {
        setSelected(res.data.data);
      }
      showToast(editing ? "Template kurikulum berhasil diperbarui" : "Template kurikulum berhasil dibuat", "success");
      setOpenModal(false);
      setEditing(null);
      setFormError(null);
    },
    onError: (err: unknown) => {
      const msg = getErrorMessage(err, "Gagal menyimpan template kurikulum");
      setFormError(msg);
      showToast(msg, "error");
    },
  });

  const deleteMutation = useMutation({
    mutationFn: async (item: CurriculumTemplate) => {
      const qs = isSuperAdmin && selectedSchoolId ? `?school_id=${encodeURIComponent(selectedSchoolId)}` : "";
      await api.delete(`/curriculum-templates/${item.id}${qs}`);
    },
    onSuccess: (_res, item) => {
      queryClient.invalidateQueries({ queryKey: ["curriculum-templates"] });
      if (selected?.id === item.id) {
        setSelected(null);
      }
      showToast("Template kurikulum berhasil dihapus", "success");
      setDeleting(null);
    },
    onError: (err: unknown) => {
      showToast(getErrorMessage(err, "Gagal menghapus template kurikulum"), "error");
    },
  });

  const openCreate = () => {
    setEditing(null);
    setForm(emptyForm);
    setFormError(null);
    setOpenModal(true);
  };

  const openEdit = (template: CurriculumTemplate) => {
    setEditing(template);
    setForm({
      code: template.code,
      name: template.name,
      version: template.version,
      phase: template.phase || "pondasi",
      source: template.source || "",
      is_active: template.is_active ?? true,
    });
    setFormError(null);
    setOpenModal(true);
  };

  const onSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    if (isSuperAdmin && !selectedSchoolId) {
      showToast("Pilih sekolah terlebih dahulu di header", "error");
      return;
    }
    saveMutation.mutate();
  };

  const nodeCount = useMemo(() => {
    const count = (nodes?: TemplateNode[]): number =>
      (nodes ?? []).reduce((n, x) => n + 1 + count(x.children), 0);
    return count(detailQ.data?.nodes);
  }, [detailQ.data]);

  const toggle = (id: string) =>
    setExpanded((old) => {
      const next = new Set(old);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });

  const renderNodes = (nodes: TemplateNode[] = [], depth = 0): React.ReactNode =>
    nodes.map((node) => {
      const open = expanded.has(String(node.id));
      const hasChildren = !!node.children?.length;
      return (
        <div key={node.id}>
          <button
            type="button"
            onClick={() => hasChildren && toggle(String(node.id))}
            className="flex w-full items-center gap-2 border-b border-slate-100 px-3 py-2 text-left hover:bg-slate-50"
            style={{ paddingLeft: 12 + depth * 24 }}
          >
            {hasChildren ? (
              open ? (
                <ChevronDown className="size-4" />
              ) : (
                <ChevronRight className="size-4" />
              )
            ) : (
              <span className="w-4" />
            )}
            <span className="rounded bg-slate-100 px-1.5 py-0.5 text-[10px] font-semibold text-slate-600">
              {node.code}
            </span>
            <span className="line-clamp-1 text-sm">{node.title}</span>
            <span className="ml-auto text-xs text-slate-400">{node.node_type}</span>
          </button>
          {open && renderNodes(node.children, depth + 1)}
        </div>
      );
    });

  return (
    <div className="space-y-5">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div>
          <h1 className="text-2xl font-bold text-slate-900">Template Kurikulum</h1>
          <p className="text-sm text-slate-500">
            Salin master Kurmer Pondasi berversi ke sekolah atau kelas, atau buat template kurikulum sekolah.
          </p>
        </div>
        <button
          type="button"
          onClick={openCreate}
          disabled={isSuperAdmin && !selectedSchoolId}
          className="inline-flex min-h-10 items-center gap-2 rounded-xl bg-emerald-600 px-4 py-2 text-sm font-semibold text-white shadow-xs transition duration-150 hover:bg-emerald-700 disabled:opacity-50"
        >
          <Plus className="size-4" /> Buat Template Kurikulum
        </button>
      </div>

      {isSuperAdmin && !selectedSchoolId && (
        <div className="rounded-xl border border-amber-200 bg-amber-50 p-4 text-sm font-medium text-amber-800">
          Pilih sekolah pada dropdown header untuk melihat dan mengelola template kurikulum.
        </div>
      )}

      <div className="grid gap-4 lg:grid-cols-[340px_1fr]">
        <div className="space-y-3">
          {templatesQ.data?.map((template) => {
            const isGlobal = !template.school_id;
            const isSelected = selected?.id === template.id;
            return (
              <div
                key={template.id}
                className={`rounded-xl border p-4 transition ${
                  isSelected ? "border-indigo-500 bg-indigo-50" : "border-slate-200 bg-white"
                }`}
              >
                <button
                  type="button"
                  onClick={() => setSelected(template)}
                  className="flex w-full items-start gap-3 text-left"
                >
                  <BookOpenCheck className="mt-1 size-5 shrink-0 text-indigo-600" />
                  <div className="min-w-0 flex-1">
                    <div className="flex items-center gap-2">
                      <span className="truncate font-semibold text-slate-900">{template.name}</span>
                      {isGlobal && (
                        <span className="rounded-full border border-slate-200 bg-slate-100 px-2 py-0.5 text-[10px] font-semibold text-slate-600">
                          Global
                        </span>
                      )}
                    </div>
                    <div className="text-xs text-slate-500">
                      Kode: {template.code} · Versi {template.version} · {template.phase}
                    </div>
                    <div className="mt-1 text-xs text-slate-400">{template.source}</div>
                  </div>
                </button>
                {!isGlobal && (
                  <div className="mt-3 flex items-center justify-end gap-1.5 border-t border-slate-200/70 pt-2.5">
                    <button
                      type="button"
                      onClick={() => openEdit(template)}
                      className="inline-flex items-center gap-1 rounded-lg border border-slate-200 bg-white px-2.5 py-1 text-xs font-semibold text-slate-700 hover:bg-slate-100"
                    >
                      <Pencil className="size-3" /> Edit
                    </button>
                    <button
                      type="button"
                      onClick={() => setDeleting(template)}
                      className="inline-flex items-center gap-1 rounded-lg border border-rose-200 bg-rose-50 px-2.5 py-1 text-xs font-semibold text-rose-700 hover:bg-rose-100"
                    >
                      <Trash2 className="size-3" /> Hapus
                    </button>
                  </div>
                )}
              </div>
            );
          })}
          {!templatesQ.isLoading && (templatesQ.data?.length ?? 0) === 0 && (
            <div className="rounded-xl border border-slate-200 bg-white p-4 text-sm text-slate-500">
              Belum ada template kurikulum.
            </div>
          )}
        </div>

        <div className="rounded-xl border border-slate-200 bg-white p-5">
          {!selected ? (
            <p className="text-sm text-slate-500">Pilih template untuk melihat struktur dan menerapkannya.</p>
          ) : (
            <div className="space-y-5">
              <div className="flex flex-wrap items-start justify-between gap-2">
                <div>
                  <h2 className="text-lg font-semibold">
                    {selected.name}{" "}
                    <span className="text-sm font-normal text-slate-500">v{selected.version}</span>
                  </h2>
                  <p className="text-xs text-slate-500">
                    {detailQ.isLoading ? "Memuat struktur..." : `${nodeCount} node kurikulum`}
                  </p>
                </div>
                {!!selected.school_id && (
                  <div className="flex items-center gap-2">
                    <button
                      type="button"
                      onClick={() => openEdit(selected)}
                      className="inline-flex items-center gap-1 rounded-lg border border-slate-200 px-3 py-1.5 text-xs font-semibold text-slate-700 hover:bg-slate-50"
                    >
                      <Pencil className="size-3.5" /> Edit Template
                    </button>
                    <button
                      type="button"
                      onClick={() => setDeleting(selected)}
                      className="inline-flex items-center gap-1 rounded-lg border border-rose-200 bg-rose-50 px-3 py-1.5 text-xs font-semibold text-rose-700 hover:bg-rose-100"
                    >
                      <Trash2 className="size-3.5" /> Hapus
                    </button>
                  </div>
                )}
              </div>

              <div className="max-h-80 overflow-auto rounded-lg border border-slate-200">
                {nodeCount === 0 && !detailQ.isLoading ? (
                  <p className="p-4 text-xs text-slate-500">Template ini belum memiliki node struktur.</p>
                ) : (
                  renderNodes(detailQ.data?.nodes)
                )}
              </div>

              <div className="grid gap-3 border-t border-slate-200 pt-4 md:grid-cols-3">
                <select
                  className="rounded-lg border border-slate-200 px-3 py-2 text-sm"
                  value={classId}
                  onChange={(e) => setClassId(e.target.value)}
                >
                  <option value="">Semua kelas/sekolah</option>
                  {classesQ.data?.data.map((c) => (
                    <option key={getEntityId(c)} value={getEntityId(c)}>
                      {c.name}
                    </option>
                  ))}
                </select>
                <select
                  className="rounded-lg border border-slate-200 px-3 py-2 text-sm"
                  value={academicYear}
                  onChange={(e) => setAcademicYear(e.target.value)}
                >
                  <option value="">Pilih tahun ajaran</option>
                  {yearsQ.data?.data.map((y) => (
                    <option key={getEntityId(y)} value={y.year}>
                      {y.year}
                    </option>
                  ))}
                </select>
                <select
                  className="rounded-lg border border-slate-200 px-3 py-2 text-sm"
                  value={semester}
                  onChange={(e) => setSemester(Number(e.target.value))}
                >
                  <option value={1}>Semester 1</option>
                  <option value={2}>Semester 2</option>
                </select>
              </div>
              <button
                disabled={!academicYear || (isSuperAdmin && !selectedSchoolId) || applyMutation.isPending}
                onClick={() => applyMutation.mutate()}
                className="inline-flex items-center gap-2 rounded-lg bg-indigo-600 px-4 py-2 text-sm font-semibold text-white disabled:opacity-50"
              >
                {applyMutation.isPending ? (
                  <Loader2 className="size-4 animate-spin" />
                ) : (
                  <Copy className="size-4" />
                )}{" "}
                Terapkan Template
              </button>
            </div>
          )}
        </div>
      </div>

      {/* Create / Edit Modal */}
      <Modal
        open={openModal}
        title={editing ? "Edit Template Kurikulum" : "Buat Template Kurikulum"}
        onClose={() => setOpenModal(false)}
      >
        <form onSubmit={onSubmit} className="space-y-4">
          <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
            <label className="grid gap-1.5 text-sm">
              <span className="font-medium text-slate-700">Kode Template *</span>
              <input
                required
                value={form.code}
                onChange={(e) => setForm((p) => ({ ...p, code: e.target.value }))}
                placeholder="Contoh: KURMER-TK-A"
                className="min-h-11 rounded-xl border border-slate-200 px-3 py-2 font-mono text-sm outline-none focus:border-emerald-600"
              />
            </label>
            <label className="grid gap-1.5 text-sm">
              <span className="font-medium text-slate-700">Versi *</span>
              <input
                required
                value={form.version}
                onChange={(e) => setForm((p) => ({ ...p, version: e.target.value }))}
                placeholder="Contoh: 1.0"
                className="min-h-11 rounded-xl border border-slate-200 px-3 py-2 text-sm outline-none focus:border-emerald-600"
              />
            </label>
          </div>

          <label className="grid gap-1.5 text-sm">
            <span className="font-medium text-slate-700">Nama Template Kurikulum *</span>
            <input
              required
              value={form.name}
              onChange={(e) => setForm((p) => ({ ...p, name: e.target.value }))}
              placeholder="Contoh: Kurikulum Merdeka Fase Pondasi TK"
              className="min-h-11 rounded-xl border border-slate-200 px-3 py-2 text-sm outline-none focus:border-emerald-600"
            />
          </label>

          <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
            <label className="grid gap-1.5 text-sm">
              <span className="font-medium text-slate-700">Fase *</span>
              <input
                required
                value={form.phase}
                onChange={(e) => setForm((p) => ({ ...p, phase: e.target.value }))}
                placeholder="Contoh: pondasi"
                className="min-h-11 rounded-xl border border-slate-200 px-3 py-2 text-sm outline-none focus:border-emerald-600"
              />
            </label>
            <label className="grid gap-1.5 text-sm">
              <span className="font-medium text-slate-700">Sumber / Referensi</span>
              <input
                value={form.source}
                onChange={(e) => setForm((p) => ({ ...p, source: e.target.value }))}
                placeholder="Contoh: Kemendikbudristek / KOSP"
                className="min-h-11 rounded-xl border border-slate-200 px-3 py-2 text-sm outline-none focus:border-emerald-600"
              />
            </label>
          </div>

          <FieldError id="curriculum-template-error" message={formError} />

          <div className="modal-footer flex justify-end gap-2">
            <button
              type="button"
              onClick={() => setOpenModal(false)}
              className="min-h-10 rounded-xl border border-slate-200 px-4 py-2 text-sm font-medium text-slate-700 hover:bg-slate-50"
            >
              Batal
            </button>
            <button
              type="submit"
              disabled={saveMutation.isPending}
              className="inline-flex min-h-10 items-center gap-2 rounded-xl bg-emerald-600 px-4 py-2 text-sm font-semibold text-white hover:bg-emerald-700 disabled:opacity-50"
            >
              {saveMutation.isPending && <Loader2 className="size-4 animate-spin" />}
              {editing ? "Simpan Perubahan" : "Buat Template"}
            </button>
          </div>
        </form>
      </Modal>

      {/* Delete Confirmation Modal */}
      <Modal
        open={!!deleting}
        title="Hapus Template Kurikulum"
        onClose={() => setDeleting(null)}
      >
        <div className="space-y-4">
          <p className="text-sm text-slate-600">
            Apakah Anda yakin ingin menghapus template{" "}
            <span className="font-semibold text-slate-900">
              {deleting?.name} (v{deleting?.version})
            </span>
            ? Template yang sudah pernah diterapkan tidak dapat dihapus.
          </p>
          <div className="flex justify-end gap-2">
            <button
              type="button"
              onClick={() => setDeleting(null)}
              className="min-h-10 rounded-xl border border-slate-200 px-4 py-2 text-sm font-medium text-slate-700 hover:bg-slate-50"
            >
              Batal
            </button>
            <button
              type="button"
              disabled={deleteMutation.isPending}
              onClick={() => deleting && deleteMutation.mutate(deleting)}
              className="inline-flex min-h-10 items-center gap-2 rounded-xl bg-rose-600 px-4 py-2 text-sm font-semibold text-white hover:bg-rose-700 disabled:opacity-50"
            >
              {deleteMutation.isPending && <Loader2 className="size-4 animate-spin" />}
              Ya, Hapus
            </button>
          </div>
        </div>
      </Modal>
    </div>
  );
}
