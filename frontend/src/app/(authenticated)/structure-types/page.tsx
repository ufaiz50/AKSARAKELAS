"use client";

import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Loader2, Pencil, Plus, Trash2 } from "lucide-react";
import { api } from "@/lib/api/client";
import { auth } from "@/lib/auth";
import { useRoleGuard } from "@/hooks/use-role-guard";
import { useSchool } from "@/context/school-context";
import { Modal } from "@/components/ui/modal";
import { FieldError, getErrorMessage } from "@/components/ui/form-field";
import { useToast } from "@/components/ui/toast-provider";

type StructureTypeItem = {
  id: string;
  school_id: string;
  code: string;
  name: string;
};

type StructureTypeForm = {
  code: string;
  name: string;
};

const emptyForm: StructureTypeForm = {
  code: "",
  name: "",
};

export default function StructureTypesPage() {
  useRoleGuard(["super_admin", "admin"]);
  const { selectedSchoolId } = useSchool();
  const isSuperAdmin = auth.getRole() === "super_admin";
  const queryClient = useQueryClient();
  const { showToast } = useToast();

  const [openModal, setOpenModal] = useState(false);
  const [editing, setEditing] = useState<StructureTypeItem | null>(null);
  const [deleting, setDeleting] = useState<StructureTypeItem | null>(null);
  const [form, setForm] = useState<StructureTypeForm>(emptyForm);
  const [formError, setFormError] = useState<string | null>(null);

  const canFetch = !isSuperAdmin || !!selectedSchoolId;

  const listQuery = useQuery({
    queryKey: ["structure-types", selectedSchoolId],
    enabled: canFetch,
    queryFn: async () => {
      const qs = selectedSchoolId ? `?school_id=${encodeURIComponent(selectedSchoolId)}` : "";
      const res = await api.get<{ data: StructureTypeItem[] }>(`/structure-types${qs}`);
      return res.data.data ?? [];
    },
  });

  const saveMutation = useMutation({
    mutationFn: async () => {
      const payload = auth.stripSchoolId({
        school_id: selectedSchoolId || undefined,
        code: form.code.trim(),
        name: form.name.trim(),
      });
      if (editing) {
        return api.put(`/structure-types/${editing.id}`, payload);
      }
      return api.post("/structure-types", payload);
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["structure-types"] });
      showToast(editing ? "Tipe struktur berhasil diperbarui" : "Tipe struktur berhasil dibuat", "success");
      setOpenModal(false);
      setEditing(null);
      setFormError(null);
    },
    onError: (err: unknown) => {
      const msg = getErrorMessage(err, "Gagal menyimpan tipe struktur");
      setFormError(msg);
      showToast(msg, "error");
    },
  });

  const deleteMutation = useMutation({
    mutationFn: async (item: StructureTypeItem) => {
      const qs = isSuperAdmin && selectedSchoolId ? `?school_id=${encodeURIComponent(selectedSchoolId)}` : "";
      await api.delete(`/structure-types/${item.id}${qs}`);
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["structure-types"] });
      showToast("Tipe struktur berhasil dihapus", "success");
      setDeleting(null);
    },
    onError: (err: unknown) => {
      showToast(getErrorMessage(err, "Gagal menghapus tipe struktur"), "error");
    },
  });

  const openCreate = () => {
    setEditing(null);
    setForm(emptyForm);
    setFormError(null);
    setOpenModal(true);
  };

  const openEdit = (item: StructureTypeItem) => {
    setEditing(item);
    setForm({ code: item.code, name: item.name });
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

  const rows = listQuery.data ?? [];

  return (
    <div className="space-y-5">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div>
          <h1 className="text-2xl font-bold text-slate-900">Tipe Struktur</h1>
          <p className="text-sm text-slate-500">
            Kelola tipe node struktur kurikulum (misal: element, learning_outcome, indicator).
          </p>
        </div>
        <button
          type="button"
          onClick={openCreate}
          disabled={isSuperAdmin && !selectedSchoolId}
          className="inline-flex min-h-10 items-center gap-2 rounded-xl bg-emerald-600 px-4 py-2 text-sm font-semibold text-white shadow-xs transition duration-150 hover:bg-emerald-700 disabled:opacity-50"
        >
          <Plus className="size-4" /> Buat Tipe Struktur
        </button>
      </div>

      {isSuperAdmin && !selectedSchoolId && (
        <div className="rounded-xl border border-amber-200 bg-amber-50 p-4 text-sm font-medium text-amber-800">
          Pilih sekolah pada dropdown header untuk melihat dan mengelola tipe struktur.
        </div>
      )}

      <div className="overflow-hidden rounded-2xl border border-slate-200 bg-white shadow-2xs">
        <table className="w-full text-left text-sm">
          <thead className="border-b border-slate-200 bg-slate-50/90">
            <tr>
              <th className="w-16 px-4 py-3 font-semibold text-slate-600">No</th>
              <th className="px-4 py-3 font-semibold text-slate-600">Kode</th>
              <th className="px-4 py-3 font-semibold text-slate-600">Nama Tipe Struktur</th>
              <th className="px-4 py-3 text-right font-semibold text-slate-600">Aksi</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-slate-100">
            {listQuery.isLoading ? (
              <tr>
                <td colSpan={4} className="px-4 py-8 text-center text-slate-500">
                  Memuat tipe struktur...
                </td>
              </tr>
            ) : rows.length === 0 ? (
              <tr>
                <td colSpan={4} className="px-4 py-8 text-center text-slate-500">
                  Belum ada tipe struktur.
                </td>
              </tr>
            ) : (
              rows.map((item, idx) => (
                <tr key={item.id} className="transition hover:bg-slate-50/70">
                  <td className="px-4 py-2.5 font-medium text-slate-700">{idx + 1}</td>
                  <td className="px-4 py-2.5">
                    <span className="rounded-lg bg-slate-100 px-2.5 py-1 font-mono text-xs font-semibold text-slate-700">
                      {item.code}
                    </span>
                  </td>
                  <td className="px-4 py-2.5 font-semibold text-slate-900">{item.name}</td>
                  <td className="px-4 py-2.5 text-right">
                    <div className="inline-flex items-center justify-end gap-1.5">
                      <button
                        type="button"
                        onClick={() => openEdit(item)}
                        className="inline-flex items-center gap-1 rounded-lg border border-slate-200 px-2.5 py-1.5 text-xs font-semibold text-slate-700 transition hover:bg-slate-100"
                      >
                        <Pencil className="size-3.5" /> Edit
                      </button>
                      <button
                        type="button"
                        onClick={() => setDeleting(item)}
                        className="inline-flex items-center gap-1 rounded-lg border border-rose-200 bg-rose-50 px-2.5 py-1.5 text-xs font-semibold text-rose-700 transition hover:bg-rose-100"
                      >
                        <Trash2 className="size-3.5" /> Hapus
                      </button>
                    </div>
                  </td>
                </tr>
              ))
            )}
          </tbody>
        </table>
      </div>

      {/* Create / Edit Modal */}
      <Modal
        open={openModal}
        title={editing ? "Edit Tipe Struktur" : "Buat Tipe Struktur"}
        onClose={() => setOpenModal(false)}
      >
        <form onSubmit={onSubmit} className="space-y-4">
          <label className="grid gap-1.5 text-sm">
            <span className="font-medium text-slate-700">Kode Tipe Struktur *</span>
            <input
              required
              value={form.code}
              onChange={(e) => setForm((p) => ({ ...p, code: e.target.value }))}
              placeholder="Contoh: learning_objective"
              className="min-h-11 rounded-xl border border-slate-200 px-3 py-2 font-mono text-sm outline-none focus:border-emerald-600"
            />
          </label>
          <label className="grid gap-1.5 text-sm">
            <span className="font-medium text-slate-700">Nama Tipe Struktur *</span>
            <input
              required
              value={form.name}
              onChange={(e) => setForm((p) => ({ ...p, name: e.target.value }))}
              placeholder="Contoh: Tujuan Pembelajaran (TP)"
              className="min-h-11 rounded-xl border border-slate-200 px-3 py-2 outline-none focus:border-emerald-600"
            />
          </label>

          <FieldError id="structure-type-error" message={formError} />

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
              {editing ? "Simpan Perubahan" : "Buat Tipe Struktur"}
            </button>
          </div>
        </form>
      </Modal>

      {/* Delete Confirmation Modal */}
      <Modal
        open={!!deleting}
        title="Hapus Tipe Struktur"
        onClose={() => setDeleting(null)}
      >
        <div className="space-y-4">
          <p className="text-sm text-slate-600">
            Apakah Anda yakin ingin menghapus tipe struktur{" "}
            <span className="font-semibold text-slate-900">
              {deleting?.name} ({deleting?.code})
            </span>
            ?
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
