"use client";

import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Loader2, Pencil, Plus, SlidersHorizontal, Trash2, X } from "lucide-react";
import { api } from "@/lib/api/client";
import { auth } from "@/lib/auth";
import type { AssessmentReportLayout, AssessmentType } from "@/types/assessment_type";
import { useRoleGuard } from "@/hooks/use-role-guard";
import { useSchool } from "@/context/school-context";
import { Modal } from "@/components/ui/modal";
import { FieldError, getErrorMessage } from "@/components/ui/form-field";
import { useToast } from "@/components/ui/toast-provider";

type AssessmentTypeForm = {
  name: string;
  category: string;
  input_type: "number" | "select";
  report_layout: AssessmentReportLayout;
  options: string[];
  min_score: string;
  max_score: string;
};

const emptyForm: AssessmentTypeForm = {
  name: "",
  category: "foundation_element",
  input_type: "select",
  report_layout: "auto",
  options: ["BB", "MB", "BSH", "BSB"],
  min_score: "0",
  max_score: "100",
};

const REPORT_LAYOUT_BADGES: Record<
  AssessmentReportLayout,
  { label: string; className: string }
> = {
  auto: {
    label: "Otomatis",
    className: "border-slate-200 bg-slate-50 text-slate-700",
  },
  matrix_checklist: {
    label: "Matriks Centang",
    className: "border-emerald-200 bg-emerald-50 text-emerald-800",
  },
  narrative_evidence: {
    label: "Narasi & Foto",
    className: "border-amber-200 bg-amber-50 text-amber-800",
  },
  numeric_table: {
    label: "Angka",
    className: "border-sky-200 bg-sky-50 text-sky-800",
  },
};

function parseOptions(raw?: string): string[] {
  if (!raw) return [];
  try {
    const parsed = JSON.parse(raw);
    return Array.isArray(parsed) ? parsed.map(String) : [];
  } catch {
    return [];
  }
}

export default function AssessmentTypesPage() {
  useRoleGuard(["super_admin", "admin"]);
  const { selectedSchoolId } = useSchool();
  const isSuperAdmin = auth.getRole() === "super_admin";
  const queryClient = useQueryClient();
  const { showToast } = useToast();

  const [openModal, setOpenModal] = useState(false);
  const [editing, setEditing] = useState<AssessmentType | null>(null);
  const [deleting, setDeleting] = useState<AssessmentType | null>(null);
  const [form, setForm] = useState<AssessmentTypeForm>(emptyForm);
  const [newOption, setNewOption] = useState("");
  const [formError, setFormError] = useState<string | null>(null);

  const canFetch = !isSuperAdmin || !!selectedSchoolId;

  const listQuery = useQuery({
    queryKey: ["assessment-types", selectedSchoolId],
    enabled: canFetch,
    queryFn: async () => {
      const qs = selectedSchoolId ? `?school_id=${encodeURIComponent(selectedSchoolId)}` : "";
      const res = await api.get<{ data: AssessmentType[] }>(`/assessment-types${qs}`);
      return res.data.data ?? [];
    },
  });

  const saveMutation = useMutation({
    mutationFn: async () => {
      const base: Record<string, unknown> = {
        school_id: selectedSchoolId || undefined,
        name: form.name.trim(),
        category: form.category.trim(),
        input_type: form.input_type,
        report_layout: form.report_layout || "auto",
      };
      if (form.input_type === "select") {
        base.options = form.options.map((o) => o.trim()).filter(Boolean);
        base.min_score = null;
        base.max_score = null;
      } else {
        base.options = [];
        const hasMin = form.min_score.trim() !== "";
        const hasMax = form.max_score.trim() !== "";
        base.min_score = hasMin ? Number(form.min_score) : null;
        base.max_score = hasMax ? Number(form.max_score) : null;
      }
      const payload = auth.stripSchoolId(base);
      if (editing) {
        return api.put(`/assessment-types/${editing.id}`, payload);
      }
      return api.post("/assessment-types", payload);
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["assessment-types"] });
      queryClient.invalidateQueries({ queryKey: ["subject-form", "assessment-types"] });
      showToast(editing ? "Tipe penilaian berhasil diperbarui" : "Tipe penilaian berhasil dibuat", "success");
      setOpenModal(false);
      setEditing(null);
      setFormError(null);
    },
    onError: (err: unknown) => {
      const msg = getErrorMessage(err, "Gagal menyimpan tipe penilaian");
      setFormError(msg);
      showToast(msg, "error");
    },
  });

  const deleteMutation = useMutation({
    mutationFn: async (item: AssessmentType) => {
      const qs = isSuperAdmin && selectedSchoolId ? `?school_id=${encodeURIComponent(selectedSchoolId)}` : "";
      await api.delete(`/assessment-types/${item.id}${qs}`);
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["assessment-types"] });
      queryClient.invalidateQueries({ queryKey: ["subject-form", "assessment-types"] });
      showToast("Tipe penilaian berhasil dihapus", "success");
      setDeleting(null);
    },
    onError: (err: unknown) => {
      showToast(getErrorMessage(err, "Gagal menghapus tipe penilaian"), "error");
    },
  });

  const openCreate = () => {
    setEditing(null);
    setForm(emptyForm);
    setNewOption("");
    setFormError(null);
    setOpenModal(true);
  };

  const openEdit = (item: AssessmentType) => {
    setEditing(item);
    const opts = parseOptions(item.options);
    setForm({
      name: item.name,
      category: item.category || "foundation_element",
      input_type: item.input_type,
      report_layout: item.report_layout || "auto",
      options: opts.length > 0 ? opts : ["BB", "MB", "BSH", "BSB"],
      min_score: item.min_score != null ? String(item.min_score) : "0",
      max_score: item.max_score != null ? String(item.max_score) : "100",
    });
    setNewOption("");
    setFormError(null);
    setOpenModal(true);
  };

  const addOption = () => {
    const val = newOption.trim();
    if (!val) return;
    if (form.options.some((o) => o.toLowerCase() === val.toLowerCase())) {
      showToast("Opsi sudah ada", "warning");
      return;
    }
    setForm((p) => ({ ...p, options: [...p.options, val] }));
    setNewOption("");
  };

  const removeOption = (idx: number) => {
    setForm((p) => ({ ...p, options: p.options.filter((_, i) => i !== idx) }));
  };

  const updateOption = (idx: number, val: string) => {
    setForm((p) => ({
      ...p,
      options: p.options.map((opt, i) => (i === idx ? val : opt)),
    }));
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
          <h1 className="text-2xl font-bold text-slate-900">Tipe Penilaian</h1>
          <p className="text-sm text-slate-500">
            Kelola skala capaian kualitatif (pilihan) atau rentang nilai numerik untuk elemen kurikulum.
          </p>
        </div>
        <button
          type="button"
          onClick={openCreate}
          disabled={isSuperAdmin && !selectedSchoolId}
          className="inline-flex min-h-10 items-center gap-2 rounded-xl bg-emerald-600 px-4 py-2 text-sm font-semibold text-white shadow-xs transition duration-150 hover:bg-emerald-700 disabled:opacity-50"
        >
          <Plus className="size-4" /> Buat Tipe Penilaian
        </button>
      </div>

      {isSuperAdmin && !selectedSchoolId && (
        <div className="rounded-xl border border-amber-200 bg-amber-50 p-4 text-sm font-medium text-amber-800">
          Pilih sekolah pada dropdown header untuk melihat dan mengelola tipe penilaian.
        </div>
      )}

      <div className="overflow-hidden rounded-2xl border border-slate-200 bg-white shadow-2xs">
        <table className="w-full text-left text-sm">
          <thead className="border-b border-slate-200 bg-slate-50/90">
            <tr>
              <th className="px-4 py-3 font-semibold text-slate-600">No</th>
              <th className="px-4 py-3 font-semibold text-slate-600">Nama Tipe Penilaian</th>
              <th className="px-4 py-3 font-semibold text-slate-600">Kategori</th>
              <th className="px-4 py-3 font-semibold text-slate-600">Jenis Input</th>
              <th className="px-4 py-3 font-semibold text-slate-600">Format Rapor</th>
              <th className="px-4 py-3 font-semibold text-slate-600">Opsi / Rentang Nilai</th>
              <th className="px-4 py-3 text-right font-semibold text-slate-600">Aksi</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-slate-100">
            {listQuery.isLoading ? (
              <tr>
                <td colSpan={7} className="px-4 py-8 text-center text-slate-500">
                  Memuat tipe penilaian...
                </td>
              </tr>
            ) : rows.length === 0 ? (
              <tr>
                <td colSpan={7} className="px-4 py-8 text-center text-slate-500">
                  Belum ada tipe penilaian.
                </td>
              </tr>
            ) : (
              rows.map((item, idx) => {
                const opts = parseOptions(item.options);
                const isGlobal = !item.school_id;
                const layoutKey: AssessmentReportLayout =
                  item.report_layout && item.report_layout in REPORT_LAYOUT_BADGES
                    ? item.report_layout
                    : "auto";
                const layoutBadge = REPORT_LAYOUT_BADGES[layoutKey];
                return (
                  <tr key={item.id} className="transition hover:bg-slate-50/70">
                    <td className="px-4 py-2.5 font-medium text-slate-700">{idx + 1}</td>
                    <td className="px-4 py-2.5">
                      <div className="flex items-center gap-2">
                        <span className="font-semibold text-slate-900">{item.name}</span>
                        {isGlobal && (
                          <span className="rounded-full border border-slate-200 bg-slate-100 px-2 py-0.5 text-[10px] font-semibold text-slate-600">
                            Global
                          </span>
                        )}
                      </div>
                    </td>
                    <td className="px-4 py-2.5">
                      <span className="rounded-lg bg-slate-100 px-2 py-1 font-mono text-xs text-slate-700">
                        {item.category || "-"}
                      </span>
                    </td>
                    <td className="px-4 py-2.5">
                      <span
                        className={`inline-flex items-center rounded-full border px-2.5 py-0.5 text-xs font-semibold ${
                          item.input_type === "select"
                            ? "border-emerald-200 bg-emerald-50 text-emerald-800"
                            : "border-sky-200 bg-sky-50 text-sky-800"
                        }`}
                      >
                        {item.input_type === "select" ? "Pilihan (Select)" : "Angka (Number)"}
                      </span>
                    </td>
                    <td className="px-4 py-2.5">
                      <span
                        className={`inline-flex items-center rounded-full border px-2.5 py-0.5 text-xs font-semibold ${layoutBadge.className}`}
                      >
                        {layoutBadge.label}
                      </span>
                    </td>
                    <td className="px-4 py-2.5">
                      {item.input_type === "select" ? (
                        <div className="flex flex-wrap gap-1">
                          {opts.map((opt) => (
                            <span
                              key={opt}
                              className="rounded-md border border-slate-200 bg-slate-50 px-2 py-0.5 text-xs font-semibold text-slate-700"
                            >
                              {opt}
                            </span>
                          ))}
                        </div>
                      ) : (
                        <span className="text-xs font-semibold text-slate-700">
                          {item.min_score ?? 0} – {item.max_score ?? 100}
                        </span>
                      )}
                    </td>
                    <td className="px-4 py-2.5 text-right">
                      <div className="inline-flex items-center justify-end gap-1.5">
                        <button
                          type="button"
                          onClick={() => openEdit(item)}
                          disabled={isGlobal}
                          title={isGlobal ? "Tipe bawaan global tidak dapat diubah" : "Edit"}
                          className="inline-flex items-center gap-1 rounded-lg border border-slate-200 px-2.5 py-1.5 text-xs font-semibold text-slate-700 transition hover:bg-slate-100 disabled:opacity-40"
                        >
                          <Pencil className="size-3.5" /> Edit
                        </button>
                        <button
                          type="button"
                          onClick={() => setDeleting(item)}
                          disabled={isGlobal}
                          title={isGlobal ? "Tipe bawaan global tidak dapat dihapus" : "Hapus"}
                          className="inline-flex items-center gap-1 rounded-lg border border-rose-200 bg-rose-50 px-2.5 py-1.5 text-xs font-semibold text-rose-700 transition hover:bg-rose-100 disabled:opacity-40"
                        >
                          <Trash2 className="size-3.5" /> Hapus
                        </button>
                      </div>
                    </td>
                  </tr>
                );
              })
            )}
          </tbody>
        </table>
      </div>

      {/* Create / Edit Modal */}
      <Modal
        open={openModal}
        title={editing ? "Edit Tipe Penilaian" : "Buat Tipe Penilaian"}
        onClose={() => setOpenModal(false)}
      >
        <form onSubmit={onSubmit} className="space-y-4">
          <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
            <label className="grid gap-1.5 text-sm">
              <span className="font-medium text-slate-700">Nama Tipe Penilaian *</span>
              <input
                required
                value={form.name}
                onChange={(e) => setForm((p) => ({ ...p, name: e.target.value }))}
                placeholder="Contoh: Capaian Kurmer PAUD"
                className="min-h-11 rounded-xl border border-slate-200 px-3 py-2 outline-none focus:border-emerald-600"
              />
            </label>
            <label className="grid gap-1.5 text-sm">
              <span className="font-medium text-slate-700">Kode Kategori *</span>
              <input
                required
                value={form.category}
                onChange={(e) => setForm((p) => ({ ...p, category: e.target.value.toLowerCase() }))}
                placeholder="Contoh: foundation_element"
                pattern="^[a-z][a-z0-9_]{0,39}$"
                title="Huruf kecil, angka, dan underscore (diawali huruf)"
                className="min-h-11 rounded-xl border border-slate-200 px-3 py-2 font-mono text-sm outline-none focus:border-emerald-600"
              />
            </label>
          </div>

          <label className="grid gap-1.5 text-sm">
            <span className="font-medium text-slate-700">Jenis Input Nilai *</span>
            <select
              value={form.input_type}
              onChange={(e) =>
                setForm((p) => ({ ...p, input_type: e.target.value as "number" | "select" }))
              }
              className="min-h-11 rounded-xl border border-slate-200 bg-white px-3 py-2 outline-none focus:border-emerald-600"
            >
              <option value="select">Pilihan Kualitatif (Select / Predikat)</option>
              <option value="number">Angka / Rentang Skor (Number)</option>
            </select>
          </label>

          <label className="grid gap-1.5 text-sm">
            <span className="font-medium text-slate-700">Format Tampilan Rapor</span>
            <select
              value={form.report_layout}
              onChange={(e) =>
                setForm((p) => ({
                  ...p,
                  report_layout: e.target.value as AssessmentReportLayout,
                }))
              }
              className="min-h-11 rounded-xl border border-slate-200 bg-white px-3 py-2 outline-none focus:border-emerald-600"
            >
              <option value="auto">Otomatis (Berdasarkan Jenis Input)</option>
              <option value="matrix_checklist">
                Tabel Matriks Centang (Pola Image 1 - Skala Opsi)
              </option>
              <option value="narrative_evidence">
                Narasi Elemen &amp; Bukti Foto (Pola Image 2 - Capaian CP)
              </option>
              <option value="numeric_table">Tabel Nilai Angka Numerik</option>
            </select>
            <span className="text-xs text-slate-500">
              Menentukan bagaimana tipe penilaian ini dirender pada cetak rapor dan preview HTML.
            </span>
          </label>

          {form.input_type === "select" ? (
            <div className="rounded-xl border border-slate-200 bg-slate-50/70 p-4 space-y-3">
              <div className="flex items-center justify-between">
                <span className="inline-flex items-center gap-1.5 text-sm font-semibold text-slate-800">
                  <SlidersHorizontal className="size-4 text-emerald-600" />
                  Daftar Opsi Capaian
                </span>
                <span className="text-xs text-slate-500">{form.options.length} opsi</span>
              </div>

              <div className="flex gap-2">
                <input
                  value={newOption}
                  onChange={(e) => setNewOption(e.target.value)}
                  onKeyDown={(e) => {
                    if (e.key === "Enter") {
                      e.preventDefault();
                      addOption();
                    }
                  }}
                  placeholder="Tambah opsi baru (misal: BB, MB, BSH, BSB)"
                  className="min-h-10 flex-1 rounded-xl border border-slate-200 bg-white px-3 py-1.5 text-sm outline-none focus:border-emerald-600"
                />
                <button
                  type="button"
                  onClick={addOption}
                  className="inline-flex items-center gap-1 rounded-xl bg-emerald-600 px-3.5 py-2 text-xs font-semibold text-white transition hover:bg-emerald-700"
                >
                  <Plus className="size-3.5" /> Tambah Opsi
                </button>
              </div>

              <div className="space-y-2">
                {form.options.map((opt, idx) => (
                  <div key={idx} className="flex items-center gap-2">
                    <span className="flex size-6 shrink-0 items-center justify-center rounded-full bg-emerald-100 text-xs font-bold text-emerald-800">
                      {idx + 1}
                    </span>
                    <input
                      value={opt}
                      onChange={(e) => updateOption(idx, e.target.value)}
                      className="min-h-9 flex-1 rounded-lg border border-slate-200 bg-white px-3 py-1.5 text-sm outline-none focus:border-emerald-600"
                    />
                    <button
                      type="button"
                      onClick={() => removeOption(idx)}
                      className="rounded-lg p-1.5 text-slate-400 transition hover:bg-rose-50 hover:text-rose-600"
                      title="Hapus opsi"
                    >
                      <X className="size-4" />
                    </button>
                  </div>
                ))}
              </div>
            </div>
          ) : (
            <div className="grid grid-cols-1 gap-4 rounded-xl border border-slate-200 bg-slate-50/70 p-4 sm:grid-cols-2">
              <label className="grid gap-1.5 text-sm">
                <span className="font-medium text-slate-700">Skor Minimum</span>
                <input
                  type="number"
                  step="any"
                  required
                  value={form.min_score}
                  onChange={(e) => setForm((p) => ({ ...p, min_score: e.target.value }))}
                  className="min-h-10 rounded-xl border border-slate-200 bg-white px-3 py-1.5 outline-none focus:border-emerald-600"
                />
              </label>
              <label className="grid gap-1.5 text-sm">
                <span className="font-medium text-slate-700">Skor Maksimum</span>
                <input
                  type="number"
                  step="any"
                  required
                  value={form.max_score}
                  onChange={(e) => setForm((p) => ({ ...p, max_score: e.target.value }))}
                  className="min-h-10 rounded-xl border border-slate-200 bg-white px-3 py-1.5 outline-none focus:border-emerald-600"
                />
              </label>
            </div>
          )}

          <FieldError id="assessment-type-error" message={formError} />

          <div className="modal-footer flex justify-end gap-2">
            <button
              type="button"
              onClick={() => setOpenModal(false)}
              className="min-h-10 rounded-xl border border-slate-200 px-4 py-2 text-sm font-medium text-slate-700 transition hover:bg-slate-50"
            >
              Batal
            </button>
            <button
              type="submit"
              disabled={saveMutation.isPending}
              className="inline-flex min-h-10 items-center gap-2 rounded-xl bg-emerald-600 px-4 py-2 text-sm font-semibold text-white transition hover:bg-emerald-700 disabled:opacity-50"
            >
              {saveMutation.isPending && <Loader2 className="size-4 animate-spin" />}
              {editing ? "Simpan Perubahan" : "Buat Tipe Penilaian"}
            </button>
          </div>
        </form>
      </Modal>

      {/* Delete Confirmation Modal */}
      <Modal
        open={!!deleting}
        title="Hapus Tipe Penilaian"
        onClose={() => setDeleting(null)}
      >
        <div className="space-y-4">
          <p className="text-sm text-slate-600">
            Apakah Anda yakin ingin menghapus tipe penilaian{" "}
            <span className="font-semibold text-slate-900">{deleting?.name}</span>? Tipe penilaian yang sudah digunakan pada mata pelajaran atau aturan narasi tidak dapat dihapus.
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
