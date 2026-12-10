"use client";

import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  CheckCircle2,
  CreditCard,
  FileText,
  Hash,
  Layers,
  Pencil,
  Plus,
  Power,
  Tag,
  X,
} from "lucide-react";
import { api } from "@/lib/api/client";
import { Modal } from "@/components/ui/modal";
import { FieldError } from "@/components/ui/form-field";
import { useToast } from "@/components/ui/toast-provider";
import type {
  CreateSubscriptionPlanPayload,
  SubscriptionPlan,
  UpdateSubscriptionPlanPayload,
} from "@/types/subscription";
import {
  formatPlanApiError,
  formatRupiah,
} from "@/components/subscriptions/subscription-utils";

type PlanFormState = {
  code: string;
  name: string;
  duration_years: string;
  price_idr: string;
  is_active: boolean;
  description: string;
};

const emptyPlanForm: PlanFormState = {
  code: "",
  name: "",
  duration_years: "1",
  price_idr: "",
  is_active: true,
  description: "",
};

type SubscriptionPlansModalProps = {
  open: boolean;
  onClose: () => void;
};

export function SubscriptionPlansModal({ open, onClose }: SubscriptionPlansModalProps) {
  const queryClient = useQueryClient();
  const { showToast } = useToast();

  const [showForm, setShowForm] = useState(false);
  const [editingPlan, setEditingPlan] = useState<SubscriptionPlan | null>(null);
  const [form, setForm] = useState<PlanFormState>(emptyPlanForm);
  const [formError, setFormError] = useState<string | null>(null);
  const [togglingId, setTogglingId] = useState<string | null>(null);

  const { data, isLoading, isError, refetch } = useQuery({
    queryKey: ["subscription-plans", "all"],
    queryFn: async () => {
      const res = await api.get<{ data: SubscriptionPlan[] }>("/subscription-plans?include_inactive=true");
      return res.data.data ?? [];
    },
    enabled: open,
  });

  const plans = data ?? [];
  const activeCount = plans.filter((p) => p.is_active).length;

  const invalidatePlans = () => {
    queryClient.invalidateQueries({ queryKey: ["subscription-plans"] });
  };

  const createMutation = useMutation({
    mutationFn: async (payload: CreateSubscriptionPlanPayload) => {
      const res = await api.post<{ data: SubscriptionPlan }>("/subscription-plans", payload);
      return res.data.data;
    },
    onSuccess: (created) => {
      invalidatePlans();
      setForm(emptyPlanForm);
      setEditingPlan(null);
      setShowForm(false);
      setFormError(null);
      showToast(`Paket "${created.name}" berhasil ditambahkan`, "success");
    },
    onError: (error: unknown) => {
      const msg = formatPlanApiError(error, "Gagal menambahkan paket langganan");
      setFormError(msg);
      showToast(msg, "error");
    },
  });

  const updateMutation = useMutation({
    mutationFn: async ({ id, payload }: { id: string; payload: UpdateSubscriptionPlanPayload }) => {
      const res = await api.put<{ data: SubscriptionPlan }>(`/subscription-plans/${id}`, payload);
      return res.data.data;
    },
    onSuccess: (updated) => {
      invalidatePlans();
      setForm(emptyPlanForm);
      setEditingPlan(null);
      setShowForm(false);
      setFormError(null);
      showToast(`Paket "${updated.name}" berhasil diperbarui`, "success");
    },
    onError: (error: unknown) => {
      const msg = formatPlanApiError(error, "Gagal memperbarui paket langganan");
      setFormError(msg);
      showToast(msg, "error");
    },
  });

  const toggleActiveMutation = useMutation({
    mutationFn: async (plan: SubscriptionPlan) => {
      setTogglingId(plan.id);
      const res = await api.put<{ data: SubscriptionPlan }>(`/subscription-plans/${plan.id}`, {
        is_active: !plan.is_active,
      });
      return res.data.data;
    },
    onSuccess: (updated) => {
      invalidatePlans();
      showToast(
        updated.is_active
          ? `Paket "${updated.name}" diaktifkan kembali`
          : `Paket "${updated.name}" dinonaktifkan`,
        "success"
      );
    },
    onError: (error: unknown) => {
      showToast(formatPlanApiError(error, "Gagal mengubah status paket"), "error");
    },
    onSettled: () => {
      setTogglingId(null);
    },
  });

  const openCreateForm = () => {
    setEditingPlan(null);
    setForm(emptyPlanForm);
    setFormError(null);
    setShowForm(true);
  };

  const openEditForm = (plan: SubscriptionPlan) => {
    setEditingPlan(plan);
    setForm({
      code: plan.code,
      name: plan.name,
      duration_years: String(plan.duration_years),
      price_idr: String(plan.price_idr),
      is_active: plan.is_active,
      description: plan.description ?? "",
    });
    setFormError(null);
    setShowForm(true);
  };

  const cancelForm = () => {
    setShowForm(false);
    setEditingPlan(null);
    setForm(emptyPlanForm);
    setFormError(null);
  };

  const handleClose = () => {
    cancelForm();
    onClose();
  };

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    setFormError(null);

    const code = form.code.trim().toLowerCase();
    const name = form.name.trim();
    const durationYears = Number(form.duration_years);
    const priceIdr = Number(form.price_idr.replace(/[^\d]/g, ""));
    const description = form.description.trim();

    if (!code) {
      setFormError("Kode paket wajib diisi (contoh: tahunan_standar).");
      return;
    }
    if (!name) {
      setFormError("Nama paket wajib diisi.");
      return;
    }
    if (!Number.isInteger(durationYears) || durationYears < 1) {
      setFormError("Durasi paket harus bilangan bulat minimal 1 tahun.");
      return;
    }
    if (!Number.isFinite(priceIdr) || priceIdr <= 0) {
      setFormError("Harga paket harus lebih besar dari Rp 0.");
      return;
    }

    const payload: CreateSubscriptionPlanPayload = {
      code,
      name,
      duration_years: durationYears,
      price_idr: priceIdr,
      is_active: form.is_active,
      description,
    };

    if (editingPlan) {
      updateMutation.mutate({ id: editingPlan.id, payload });
    } else {
      createMutation.mutate(payload);
    }
  };

  const parsedPreviewPrice = Number(form.price_idr.replace(/[^\d]/g, ""));
  const isSubmitting = createMutation.isPending || updateMutation.isPending;

  return (
    <Modal open={open} title="Kelola Paket & Harga Langganan" onClose={handleClose}>
      <div className="space-y-4">
        {/* Ringkasan & tombol tambah */}
        <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-slate-200 bg-slate-50/80 px-4 py-3">
          <div className="flex items-center gap-3">
            <div className="flex size-9 shrink-0 items-center justify-center rounded-xl bg-emerald-100 text-emerald-700">
              <Layers className="size-4.5" />
            </div>
            <div>
              <div className="text-sm font-semibold text-slate-900">Katalog Paket Langganan</div>
              <div className="text-xs text-slate-500">
                {plans.length} paket terdaftar • {activeCount} aktif untuk perpanjangan sekolah
              </div>
            </div>
          </div>

          {!showForm && (
            <button
              type="button"
              onClick={openCreateForm}
              className="inline-flex min-h-10 items-center gap-1.5 rounded-xl bg-emerald-600 px-3.5 py-2 text-xs font-semibold text-white transition duration-150 hover:bg-emerald-700"
            >
              <Plus className="size-4" />
              Tambah Paket
            </button>
          )}
        </div>

        {/* Form Tambah / Edit inline */}
        {showForm && (
          <form
            onSubmit={handleSubmit}
            className="rounded-2xl border border-indigo-200 bg-indigo-50/40 p-4 space-y-3"
          >
            <div className="flex items-center justify-between">
              <h3 className="text-sm font-semibold text-indigo-950">
                {editingPlan ? `Ubah Paket: ${editingPlan.name}` : "Tambah Paket Langganan Baru"}
              </h3>
              <button
                type="button"
                onClick={cancelForm}
                className="inline-flex size-8 items-center justify-center rounded-lg text-slate-500 transition hover:bg-white hover:text-slate-700"
                aria-label="Tutup form paket"
              >
                <X className="size-4" />
              </button>
            </div>

            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
              <label className="grid gap-1.5 text-sm">
                <span className="inline-flex items-center gap-1.5 text-slate-700">
                  <Hash className="size-3.5 text-slate-500" />
                  <span className="font-medium">Kode Paket</span>
                  <span className="rounded-full bg-rose-100 px-2 py-0.5 text-[10px] font-semibold text-rose-700">
                    Wajib
                  </span>
                </span>
                <input
                  type="text"
                  required
                  placeholder="tahunan_standar"
                  value={form.code}
                  onChange={(e) => setForm((prev) => ({ ...prev, code: e.target.value }))}
                  className="rounded-xl border border-slate-200 bg-white px-3 py-2 text-sm outline-none focus:border-indigo-500 focus:ring-2 focus:ring-indigo-100"
                />
                <span className="text-[11px] text-slate-500">
                  Huruf kecil, angka, garis bawah, atau tanda hubung (unik).
                </span>
              </label>

              <label className="grid gap-1.5 text-sm">
                <span className="inline-flex items-center gap-1.5 text-slate-700">
                  <Tag className="size-3.5 text-slate-500" />
                  <span className="font-medium">Nama Paket</span>
                  <span className="rounded-full bg-rose-100 px-2 py-0.5 text-[10px] font-semibold text-rose-700">
                    Wajib
                  </span>
                </span>
                <input
                  type="text"
                  required
                  placeholder="Paket Tahunan Standar"
                  value={form.name}
                  onChange={(e) => setForm((prev) => ({ ...prev, name: e.target.value }))}
                  className="rounded-xl border border-slate-200 bg-white px-3 py-2 text-sm outline-none focus:border-indigo-500 focus:ring-2 focus:ring-indigo-100"
                />
              </label>

              <label className="grid gap-1.5 text-sm">
                <span className="inline-flex items-center gap-1.5 text-slate-700">
                  <CreditCard className="size-3.5 text-slate-500" />
                  <span className="font-medium">Harga Paket (Rp)</span>
                  <span className="rounded-full bg-rose-100 px-2 py-0.5 text-[10px] font-semibold text-rose-700">
                    Wajib
                  </span>
                </span>
                <input
                  type="number"
                  min={1}
                  step={10000}
                  required
                  placeholder="400000"
                  value={form.price_idr}
                  onChange={(e) => setForm((prev) => ({ ...prev, price_idr: e.target.value }))}
                  className="rounded-xl border border-slate-200 bg-white px-3 py-2 text-sm outline-none focus:border-indigo-500 focus:ring-2 focus:ring-indigo-100"
                />
                <span className="text-[11px] font-medium text-emerald-700">
                  {parsedPreviewPrice > 0 ? formatRupiah(parsedPreviewPrice) : "Masukkan nominal lebih dari Rp 0"}
                </span>
              </label>

              <label className="grid gap-1.5 text-sm">
                <span className="inline-flex items-center gap-1.5 text-slate-700">
                  <Layers className="size-3.5 text-slate-500" />
                  <span className="font-medium">Durasi (Tahun)</span>
                  <span className="rounded-full bg-rose-100 px-2 py-0.5 text-[10px] font-semibold text-rose-700">
                    Wajib
                  </span>
                </span>
                <input
                  type="number"
                  min={1}
                  max={10}
                  step={1}
                  required
                  value={form.duration_years}
                  onChange={(e) => setForm((prev) => ({ ...prev, duration_years: e.target.value }))}
                  className="rounded-xl border border-slate-200 bg-white px-3 py-2 text-sm outline-none focus:border-indigo-500 focus:ring-2 focus:ring-indigo-100"
                />
              </label>

              <label className="grid gap-1.5 text-sm sm:col-span-2">
                <span className="inline-flex items-center gap-1.5 text-slate-700">
                  <FileText className="size-3.5 text-slate-500" />
                  <span className="font-medium">Deskripsi Paket</span>
                  <span className="rounded-full bg-slate-100 px-2 py-0.5 text-[10px] font-semibold text-slate-500">
                    Opsional
                  </span>
                </span>
                <input
                  type="text"
                  placeholder="Keterangan singkat fasilitas atau peruntukan paket"
                  value={form.description}
                  onChange={(e) => setForm((prev) => ({ ...prev, description: e.target.value }))}
                  className="rounded-xl border border-slate-200 bg-white px-3 py-2 text-sm outline-none focus:border-indigo-500 focus:ring-2 focus:ring-indigo-100"
                />
              </label>
            </div>

            <label className="inline-flex cursor-pointer items-center gap-2.5 rounded-xl border border-slate-200 bg-white px-3 py-2 text-sm text-slate-700">
              <input
                type="checkbox"
                checked={form.is_active}
                onChange={(e) => setForm((prev) => ({ ...prev, is_active: e.target.checked }))}
                className="size-4 rounded border-slate-300 text-emerald-600 focus:ring-emerald-500"
              />
              <span className="font-medium">Paket aktif (tersedia di pilihan perpanjangan)</span>
            </label>

            <FieldError id="plan-form-error" message={formError} />

            <div className="flex flex-wrap justify-end gap-2 pt-1">
              <button
                type="button"
                onClick={cancelForm}
                className="min-h-10 rounded-xl border border-slate-200 bg-white px-4 py-2 text-xs font-semibold text-slate-700 transition hover:bg-slate-50"
              >
                Batal
              </button>
              <button
                type="submit"
                disabled={isSubmitting}
                className="inline-flex min-h-10 items-center gap-1.5 rounded-xl bg-indigo-600 px-4 py-2 text-xs font-semibold text-white transition hover:bg-indigo-700 disabled:opacity-60"
              >
                <CheckCircle2 className="size-3.5" />
                {isSubmitting ? "Menyimpan..." : editingPlan ? "Simpan Perubahan" : "Simpan Paket"}
              </button>
            </div>
          </form>
        )}

        {/* Daftar Paket */}
        {isLoading && (
          <div className="space-y-2">
            {[0, 1, 2].map((i) => (
              <div key={i} className="h-14 animate-pulse rounded-xl bg-slate-100" />
            ))}
          </div>
        )}

        {isError && (
          <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-rose-200 bg-rose-50 px-4 py-3 text-sm text-rose-700">
            <span>Gagal memuat katalog paket langganan.</span>
            <button
              type="button"
              onClick={() => refetch()}
              className="rounded-lg bg-white px-3 py-1.5 text-xs font-semibold text-rose-700 ring-1 ring-rose-200 hover:bg-rose-100"
            >
              Coba Lagi
            </button>
          </div>
        )}

        {!isLoading && !isError && plans.length === 0 && (
          <div className="rounded-2xl border border-dashed border-slate-300 bg-slate-50 p-6 text-center">
            <p className="text-sm font-semibold text-slate-700">Belum ada paket langganan</p>
            <p className="mt-1 text-xs text-slate-500">
              Tambahkan paket pertama agar dapat dipilih saat perpanjangan lisensi sekolah.
            </p>
            {!showForm && (
              <button
                type="button"
                onClick={openCreateForm}
                className="mt-3 inline-flex items-center gap-1.5 rounded-xl bg-emerald-600 px-3.5 py-2 text-xs font-semibold text-white hover:bg-emerald-700"
              >
                <Plus className="size-4" />
                Tambah Paket Pertama
              </button>
            )}
          </div>
        )}

        {!isLoading && !isError && plans.length > 0 && (
          <>
            {/* Desktop Table */}
            <div className="hidden overflow-x-auto rounded-2xl border border-slate-200 sm:block">
              <table className="w-full border-collapse text-left text-sm">
                <thead>
                  <tr className="border-b border-slate-200 bg-slate-50 text-xs font-semibold uppercase tracking-wide text-slate-500">
                    <th className="px-4 py-2.5">Paket & Kode</th>
                    <th className="px-4 py-2.5">Durasi</th>
                    <th className="px-4 py-2.5">Harga</th>
                    <th className="px-4 py-2.5">Status</th>
                    <th className="px-4 py-2.5 text-right">Aksi</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-100 bg-white">
                  {plans.map((plan) => (
                    <tr key={plan.id} className="transition duration-150 hover:bg-slate-50/80">
                      <td className="px-4 py-3">
                        <div className="font-semibold text-slate-900">{plan.name}</div>
                        <div className="mt-0.5 flex flex-wrap items-center gap-2 text-xs text-slate-500">
                          <code className="rounded bg-slate-100 px-1.5 py-0.5 font-mono text-[11px] text-slate-700">
                            {plan.code}
                          </code>
                          {plan.description ? <span>{plan.description}</span> : null}
                        </div>
                      </td>
                      <td className="whitespace-nowrap px-4 py-3 text-slate-700">
                        {plan.duration_years} tahun
                      </td>
                      <td className="whitespace-nowrap px-4 py-3 font-semibold text-slate-900">
                        {formatRupiah(plan.price_idr)}
                      </td>
                      <td className="whitespace-nowrap px-4 py-3">
                        <span
                          className={`inline-flex items-center rounded-full px-2.5 py-0.5 text-[11px] font-semibold ${
                            plan.is_active
                              ? "bg-emerald-50 text-emerald-700 ring-1 ring-emerald-200"
                              : "bg-slate-100 text-slate-600 ring-1 ring-slate-200"
                          }`}
                        >
                          {plan.is_active ? "Aktif" : "Nonaktif"}
                        </span>
                      </td>
                      <td className="whitespace-nowrap px-4 py-3 text-right">
                        <div className="inline-flex items-center gap-1.5">
                          <button
                            type="button"
                            onClick={() => openEditForm(plan)}
                            className="inline-flex items-center gap-1 rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs font-medium text-slate-700 transition hover:bg-slate-100"
                          >
                            <Pencil className="size-3" />
                            Ubah
                          </button>
                          <button
                            type="button"
                            disabled={togglingId === plan.id}
                            onClick={() => toggleActiveMutation.mutate(plan)}
                            className={`inline-flex items-center gap-1 rounded-lg border px-2.5 py-1.5 text-xs font-medium transition disabled:opacity-60 ${
                              plan.is_active
                                ? "border-amber-200 bg-amber-50 text-amber-800 hover:bg-amber-100"
                                : "border-emerald-200 bg-emerald-50 text-emerald-700 hover:bg-emerald-100"
                            }`}
                          >
                            <Power className="size-3" />
                            {plan.is_active ? "Nonaktifkan" : "Aktifkan"}
                          </button>
                        </div>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>

            {/* Mobile Cards */}
            <div className="space-y-2.5 sm:hidden">
              {plans.map((plan) => (
                <div
                  key={plan.id}
                  className="rounded-xl border border-slate-200 bg-white p-3.5 shadow-2xs space-y-2"
                >
                  <div className="flex items-start justify-between gap-2">
                    <div className="min-w-0">
                      <div className="font-semibold text-slate-900">{plan.name}</div>
                      <code className="mt-0.5 inline-block rounded bg-slate-100 px-1.5 py-0.5 font-mono text-[11px] text-slate-700">
                        {plan.code}
                      </code>
                    </div>
                    <span
                      className={`shrink-0 rounded-full px-2.5 py-0.5 text-[11px] font-semibold ${
                        plan.is_active
                          ? "bg-emerald-50 text-emerald-700 ring-1 ring-emerald-200"
                          : "bg-slate-100 text-slate-600 ring-1 ring-slate-200"
                      }`}
                    >
                      {plan.is_active ? "Aktif" : "Nonaktif"}
                    </span>
                  </div>
                  {plan.description ? (
                    <p className="text-xs text-slate-500">{plan.description}</p>
                  ) : null}
                  <div className="flex items-center justify-between text-xs text-slate-600">
                    <span>Durasi: <b>{plan.duration_years} tahun</b></span>
                    <span className="text-sm font-bold text-slate-900">{formatRupiah(plan.price_idr)}</span>
                  </div>
                  <div className="flex flex-wrap gap-2 pt-1">
                    <button
                      type="button"
                      onClick={() => openEditForm(plan)}
                      className="inline-flex flex-1 items-center justify-center gap-1 rounded-lg border border-slate-300 px-2.5 py-2 text-xs font-medium text-slate-700 hover:bg-slate-50"
                    >
                      <Pencil className="size-3.5" />
                      Ubah
                    </button>
                    <button
                      type="button"
                      disabled={togglingId === plan.id}
                      onClick={() => toggleActiveMutation.mutate(plan)}
                      className={`inline-flex flex-1 items-center justify-center gap-1 rounded-lg border px-2.5 py-2 text-xs font-medium disabled:opacity-60 ${
                        plan.is_active
                          ? "border-amber-200 bg-amber-50 text-amber-800 hover:bg-amber-100"
                          : "border-emerald-200 bg-emerald-50 text-emerald-700 hover:bg-emerald-100"
                      }`}
                    >
                      <Power className="size-3.5" />
                      {plan.is_active ? "Nonaktifkan" : "Aktifkan"}
                    </button>
                  </div>
                </div>
              ))}
            </div>
          </>
        )}

        <div className="modal-footer flex justify-end">
          <button
            type="button"
            onClick={handleClose}
            className="min-h-11 rounded-xl border border-slate-200 px-4 py-2 text-sm font-medium text-slate-700 transition duration-150 hover:bg-slate-50"
          >
            Tutup
          </button>
        </div>
      </div>
    </Modal>
  );
}
