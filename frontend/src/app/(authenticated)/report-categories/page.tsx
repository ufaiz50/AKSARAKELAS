"use client";

import { useEffect, useMemo, useRef, useState } from "react";
import Link from "next/link";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  ArrowUpRight,
  BookOpenCheck,
  ChevronDown,
  ChevronRight,
  Loader2,
  Pencil,
  Plus,
  Trash2,
} from "lucide-react";
import { api } from "@/lib/api/client";
import { auth } from "@/lib/auth";
import { getEntityId, type ListResponse } from "@/types/api";
import type { SubjectItem } from "@/types/subject";
import { subjectLabel } from "@/types/subject";
import { useRoleGuard } from "@/hooks/use-role-guard";
import { useSchool } from "@/context/school-context";
import { Modal } from "@/components/ui/modal";
import { FieldError, getErrorMessage } from "@/components/ui/form-field";
import { useToast } from "@/components/ui/toast-provider";

type ReportCategoryItem = {
  id: string;
  school_id: string;
  code: string;
  name: string;
};

type ReportCategoryForm = {
  code: string;
  name: string;
};

const DEFAULT_CATEGORY_CODE = "foundation_element";

const emptyForm: ReportCategoryForm = {
  code: "",
  name: "",
};

/** Hitung seluruh keturunan (sub-elemen + TP) dari sebuah node. */
function countDescendants(node: SubjectItem): number {
  const children = node.children ?? [];
  return children.reduce((total, child) => total + 1 + countDescendants(child), 0);
}

export default function ReportCategoriesPage() {
  useRoleGuard(["super_admin", "admin"]);
  const { selectedSchoolId } = useSchool();
  const isSuperAdmin = auth.getRole() === "super_admin";
  const queryClient = useQueryClient();
  const { showToast } = useToast();

  const [selectedCategoryId, setSelectedCategoryId] = useState<string | null>(null);
  const [expanded, setExpanded] = useState<Set<string>>(new Set());
  const initializedForRef = useRef<string | null>(null);

  const [openModal, setOpenModal] = useState(false);
  const [editing, setEditing] = useState<ReportCategoryItem | null>(null);
  const [deleting, setDeleting] = useState<ReportCategoryItem | null>(null);
  const [form, setForm] = useState<ReportCategoryForm>(emptyForm);
  const [formError, setFormError] = useState<string | null>(null);

  const canFetch = !isSuperAdmin || !!selectedSchoolId;

  const listQuery = useQuery({
    queryKey: ["report-categories", selectedSchoolId],
    enabled: canFetch,
    queryFn: async () => {
      const qs = selectedSchoolId ? `?school_id=${encodeURIComponent(selectedSchoolId)}` : "";
      const res = await api.get<{ data: ReportCategoryItem[] }>(`/report-categories${qs}`);
      return res.data.data ?? [];
    },
  });

  const rows = listQuery.data ?? [];

  const selectedCategory = useMemo(
    () => rows.find((item) => item.id === selectedCategoryId) ?? null,
    [rows, selectedCategoryId],
  );

  // Defaultkan pilihan ke kategori utama (foundation_element) atau kategori pertama.
  useEffect(() => {
    if (selectedCategoryId) return;
    const preferred =
      rows.find((item) => item.code === DEFAULT_CATEGORY_CODE) ?? rows[0] ?? null;
    if (preferred) setSelectedCategoryId(preferred.id);
  }, [rows, selectedCategoryId]);

  const treeQuery = useQuery({
    queryKey: ["report-category-tree", selectedCategory?.code, selectedSchoolId],
    enabled: !!selectedCategory && canFetch,
    queryFn: async () => {
      const schoolParam = selectedSchoolId
        ? `&school_id=${encodeURIComponent(selectedSchoolId)}`
        : "";
      const res = await api.get<ListResponse<SubjectItem>>(
        `/subjects?roots_only=true&category=${encodeURIComponent(selectedCategory!.code)}&limit=100${schoolParam}`,
      );
      return res.data;
    },
  });

  const roots = useMemo(() => treeQuery.data?.data ?? [], [treeQuery.data]);

  // Buka level root secara default setiap kali kategori berganti.
  useEffect(() => {
    const key = `${selectedSchoolId ?? ""}:${selectedCategory?.code ?? ""}`;
    if (!treeQuery.data || initializedForRef.current === key) return;
    initializedForRef.current = key;
    setExpanded(
      new Set((treeQuery.data.data ?? []).map((item) => String(getEntityId(item)))),
    );
  }, [treeQuery.data, selectedCategory?.code, selectedSchoolId]);

  const saveMutation = useMutation({
    mutationFn: async () => {
      const payload = auth.stripSchoolId({
        school_id: selectedSchoolId || undefined,
        code: form.code.trim(),
        name: form.name.trim(),
      });
      if (editing) {
        return api.put(`/report-categories/${editing.id}`, payload);
      }
      return api.post("/report-categories", payload);
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["report-categories"] });
      showToast(editing ? "Kategori rapor berhasil diperbarui" : "Kategori rapor berhasil dibuat", "success");
      setOpenModal(false);
      setEditing(null);
      setFormError(null);
    },
    onError: (err: unknown) => {
      const msg = getErrorMessage(err, "Gagal menyimpan kategori rapor");
      setFormError(msg);
      showToast(msg, "error");
    },
  });

  const deleteMutation = useMutation({
    mutationFn: async (item: ReportCategoryItem) => {
      const qs = isSuperAdmin && selectedSchoolId ? `?school_id=${encodeURIComponent(selectedSchoolId)}` : "";
      await api.delete(`/report-categories/${item.id}${qs}`);
    },
    onSuccess: (_res, item) => {
      queryClient.invalidateQueries({ queryKey: ["report-categories"] });
      if (selectedCategoryId === item.id) setSelectedCategoryId(null);
      showToast("Kategori rapor berhasil dihapus", "success");
      setDeleting(null);
    },
    onError: (err: unknown) => {
      showToast(getErrorMessage(err, "Gagal menghapus kategori rapor"), "error");
    },
  });

  const openCreate = () => {
    setEditing(null);
    setForm(emptyForm);
    setFormError(null);
    setOpenModal(true);
  };

  const openEdit = (item: ReportCategoryItem) => {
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

  const toggle = (id: string) => {
    setExpanded((prev) => {
      const next = new Set(prev);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });
  };

  const renderNode = (node: SubjectItem, depth: number, orderIndex: number): React.ReactNode => {
    const nodeId = String(getEntityId(node));
    const children = node.children ?? [];
    const hasChildren = children.length > 0;
    const isOpen = expanded.has(nodeId);
    const isRoot = depth === 0;
    const isSubElement = depth === 1;
    const code = node.code?.trim();
    const subCount = countDescendants(node);
    const levelLabel = depth >= 2 ? node.phase || node.node_type : undefined;

    return (
      <div key={nodeId || `${depth}-${orderIndex}`}>
        <button
          type="button"
          onClick={() => hasChildren && toggle(nodeId)}
          aria-expanded={hasChildren ? isOpen : undefined}
          className={`flex w-full items-center gap-2.5 border-b border-slate-100 px-3 py-2.5 text-left transition-colors duration-150 ${
            isRoot
              ? "bg-emerald-50/50 hover:bg-emerald-50"
              : isSubElement
                ? "bg-indigo-50/30 hover:bg-indigo-50/70"
                : "bg-white hover:bg-slate-50"
          }`}
          style={{ paddingLeft: 12 + depth * 26 }}
        >
          {hasChildren ? (
            isOpen ? (
              <ChevronDown className="size-4 shrink-0 text-slate-400" />
            ) : (
              <ChevronRight className="size-4 shrink-0 text-slate-400" />
            )
          ) : (
            <span className="w-4 shrink-0" />
          )}

          {isRoot && (
            <span className="inline-flex size-6 shrink-0 items-center justify-center rounded-lg bg-emerald-600 text-[11px] font-bold text-white">
              {node.order_no ?? orderIndex + 1}
            </span>
          )}

          {code && (
            <span
              className={`shrink-0 rounded-md px-2 py-0.5 font-mono text-[11px] font-semibold ${
                isRoot
                  ? "bg-emerald-100 text-emerald-800"
                  : isSubElement
                    ? "bg-indigo-100 text-indigo-700"
                    : "bg-sky-100 text-sky-700"
              }`}
            >
              {code}
            </span>
          )}

          <span
            className={`min-w-0 flex-1 truncate ${
              isRoot
                ? "text-sm font-bold text-slate-900"
                : isSubElement
                  ? "text-sm font-semibold text-slate-800"
                  : "text-sm text-slate-700"
            }`}
            title={subjectLabel(node)}
          >
            {subjectLabel(node)}
          </span>

          {isRoot && subCount > 0 && (
            <span className="shrink-0 rounded-full bg-white px-2 py-0.5 text-[11px] font-medium text-slate-500 ring-1 ring-slate-200">
              {subCount} sub-item
            </span>
          )}
          {levelLabel && (
            <span className="shrink-0 rounded-full bg-slate-100 px-2 py-0.5 text-[11px] font-medium text-slate-600">
              Level: {levelLabel}
            </span>
          )}
          {node.semester ? (
            <span className="shrink-0 rounded-full bg-amber-50 px-2 py-0.5 text-[11px] font-medium text-amber-700">
              Semester {node.semester}
            </span>
          ) : null}
        </button>

        {hasChildren && isOpen && children.map((child, idx) => renderNode(child, depth + 1, idx))}
      </div>
    );
  };

  return (
    <div className="space-y-5">
      <div className="grid gap-5 lg:grid-cols-[340px_1fr]">
        {/* ------------------------------ Left column ----------------------------- */}
        <div className="space-y-3">
          <div>
            <h1 className="text-2xl font-bold tracking-tight text-slate-900">Kategori Rapor</h1>
            <p className="mt-1 text-sm text-slate-500">
              Kelola pengelompokan bagian rapor dan struktur elemennya.
            </p>
          </div>

          <button
            type="button"
            onClick={openCreate}
            disabled={isSuperAdmin && !selectedSchoolId}
            className="inline-flex min-h-10 w-full items-center justify-center gap-2 rounded-xl bg-emerald-600 px-4 py-2 text-sm font-semibold text-white shadow-xs transition duration-150 hover:bg-emerald-700 disabled:opacity-50"
          >
            <Plus className="size-4" /> Tambah Kategori Rapor
          </button>

          {isSuperAdmin && !selectedSchoolId && (
            <div className="rounded-xl border border-amber-200 bg-amber-50 p-3 text-sm font-medium text-amber-800">
              Pilih sekolah pada dropdown header untuk melihat dan mengelola kategori rapor.
            </div>
          )}

          <div className="space-y-2.5">
            {listQuery.isLoading ? (
              <div className="rounded-xl border border-slate-200 bg-white p-4 text-sm text-slate-500">
                Memuat kategori rapor...
              </div>
            ) : rows.length === 0 ? (
              <div className="rounded-xl border border-dashed border-slate-300 bg-white p-4 text-sm text-slate-500">
                Belum ada kategori rapor.
              </div>
            ) : (
              rows.map((item) => {
                const isSelected = item.id === selectedCategoryId;
                const isDefault = item.code === DEFAULT_CATEGORY_CODE;
                return (
                  <div
                    key={item.id}
                    className={`rounded-xl border p-3.5 transition duration-150 ${
                      isSelected
                        ? "border-emerald-500 bg-emerald-50/70 ring-1 ring-emerald-200"
                        : "border-slate-200 bg-white hover:border-indigo-200 hover:bg-slate-50/70"
                    }`}
                  >
                    <button
                      type="button"
                      onClick={() => setSelectedCategoryId(item.id)}
                      className="flex w-full items-start gap-2.5 text-left"
                    >
                      <span
                        className={`mt-0.5 flex size-8 shrink-0 items-center justify-center rounded-lg ${
                          isSelected ? "bg-emerald-100 text-emerald-700" : "bg-indigo-50 text-indigo-600"
                        }`}
                      >
                        <BookOpenCheck className="size-4" />
                      </span>
                      <span className="min-w-0 flex-1">
                        <span className="flex flex-wrap items-center gap-1.5">
                          <span className="truncate font-semibold text-slate-900">{item.name}</span>
                          {isDefault && (
                            <span className="rounded-full border border-emerald-200 bg-emerald-100 px-1.5 py-0.5 text-[10px] font-bold text-emerald-700">
                              Default
                            </span>
                          )}
                        </span>
                        <span className="mt-1 inline-block rounded-md bg-slate-100 px-2 py-0.5 font-mono text-[11px] font-semibold text-slate-600">
                          {item.code}
                        </span>
                      </span>
                    </button>
                    <div className="mt-2.5 flex items-center justify-end gap-1.5 border-t border-slate-200/70 pt-2">
                      <button
                        type="button"
                        onClick={() => openEdit(item)}
                        className="inline-flex items-center gap-1 rounded-lg border border-slate-200 bg-white px-2.5 py-1 text-xs font-semibold text-slate-700 transition hover:bg-slate-100"
                      >
                        <Pencil className="size-3" /> Edit
                      </button>
                      <button
                        type="button"
                        disabled={isDefault}
                        title={isDefault ? "Kategori utama tidak dapat dihapus" : "Hapus kategori"}
                        onClick={() => !isDefault && setDeleting(item)}
                        className="inline-flex items-center gap-1 rounded-lg border border-rose-200 bg-rose-50 px-2.5 py-1 text-xs font-semibold text-rose-700 transition hover:bg-rose-100 disabled:cursor-not-allowed disabled:opacity-50"
                      >
                        <Trash2 className="size-3" /> Hapus
                      </button>
                    </div>
                  </div>
                );
              })
            )}
          </div>
        </div>

        {/* ------------------------------ Right column ---------------------------- */}
        <div className="rounded-2xl border border-slate-200 bg-white p-5 shadow-sm">
          {!selectedCategory ? (
            <div className="flex min-h-64 flex-col items-center justify-center text-center">
              <BookOpenCheck className="mb-3 size-8 text-slate-300" />
              <p className="text-sm text-slate-500">
                Pilih kategori rapor di sebelah kiri untuk melihat struktur elemennya.
              </p>
            </div>
          ) : (
            <div className="space-y-5">
              <div className="flex flex-wrap items-start justify-between gap-3 border-b border-slate-100 pb-4">
                <div>
                  <div className="flex flex-wrap items-center gap-2">
                    <h2 className="text-lg font-semibold text-slate-900">{selectedCategory.name}</h2>
                    <span className="rounded-lg bg-slate-100 px-2 py-1 font-mono text-xs font-semibold text-slate-600">
                      {selectedCategory.code}
                    </span>
                  </div>
                  <p className="mt-1 max-w-2xl text-sm text-slate-500">
                    Struktur elemen, sub-elemen, dan capaian pembelajaran yang termasuk dalam kategori rapor ini.
                  </p>
                </div>
                <Link
                  href="/subjects"
                  className="inline-flex items-center gap-1.5 rounded-lg border border-indigo-200 bg-indigo-50 px-3 py-2 text-xs font-semibold text-indigo-700 transition hover:bg-indigo-100"
                >
                  Kelola Elemen &amp; Capaian <ArrowUpRight className="size-3.5" />
                </Link>
              </div>

              {treeQuery.isLoading ? (
                <div className="space-y-2">
                  {[0, 1, 2, 3].map((i) => (
                    <div key={i} className="h-11 animate-pulse rounded-lg bg-slate-100" />
                  ))}
                </div>
              ) : roots.length === 0 ? (
                <div className="flex flex-col items-center justify-center rounded-xl border border-dashed border-slate-300 bg-slate-50/60 px-6 py-14 text-center">
                  <div className="mb-3 flex size-12 items-center justify-center rounded-2xl bg-emerald-100 text-emerald-600">
                    <BookOpenCheck className="size-6" />
                  </div>
                  <p className="max-w-md text-sm leading-relaxed text-slate-600">
                    Belum ada elemen di kategori ini. Tambahkan elemen melalui menu Elemen &amp; Capaian dengan memilih kategori ini.
                  </p>
                  <Link
                    href="/subjects"
                    className="mt-4 inline-flex items-center gap-2 rounded-xl bg-indigo-600 px-4 py-2 text-sm font-semibold text-white transition duration-150 hover:bg-indigo-700"
                  >
                    Buka Elemen &amp; Capaian <ArrowUpRight className="size-4" />
                  </Link>
                </div>
              ) : (
                <div className="max-h-[600px] overflow-auto rounded-xl border border-slate-200 ring-1 ring-slate-100">
                  {roots.map((root, idx) => renderNode(root, 0, idx))}
                </div>
              )}
            </div>
          )}
        </div>
      </div>

      {/* Create / Edit Modal */}
      <Modal
        open={openModal}
        title={editing ? "Edit Kategori Rapor" : "Tambah Kategori Rapor"}
        onClose={() => setOpenModal(false)}
      >
        <form onSubmit={onSubmit} className="space-y-4">
          <label className="grid gap-1.5 text-sm">
            <span className="font-medium text-slate-700">Kode Kategori Rapor *</span>
            <input
              required
              value={form.code}
              onChange={(e) => setForm((p) => ({ ...p, code: e.target.value }))}
              placeholder="Contoh: kokurikuler"
              className="min-h-11 rounded-xl border border-slate-200 px-3 py-2 font-mono text-sm outline-none focus:border-emerald-600"
            />
          </label>
          <label className="grid gap-1.5 text-sm">
            <span className="font-medium text-slate-700">Nama Kategori Rapor *</span>
            <input
              required
              value={form.name}
              onChange={(e) => setForm((p) => ({ ...p, name: e.target.value }))}
              placeholder="Contoh: Elemen Kokurikuler"
              className="min-h-11 rounded-xl border border-slate-200 px-3 py-2 outline-none focus:border-emerald-600"
            />
          </label>

          <FieldError id="report-category-error" message={formError} />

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
              {editing ? "Simpan Perubahan" : "Tambah Kategori Rapor"}
            </button>
          </div>
        </form>
      </Modal>

      {/* Delete Confirmation Modal */}
      <Modal
        open={!!deleting}
        title="Hapus Kategori Rapor"
        onClose={() => setDeleting(null)}
      >
        <div className="space-y-4">
          <p className="text-sm text-slate-600">
            Apakah Anda yakin ingin menghapus kategori rapor{" "}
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
