"use client";

import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  Ban,
  CalendarPlus,
  CheckCircle2,
  CreditCard,
  Download,
  FileText,
  QrCode,
  Receipt,
  X,
} from "lucide-react";
import { api } from "@/lib/api/client";
import { auth } from "@/lib/auth";
import { Modal } from "@/components/ui/modal";
import { FieldError } from "@/components/ui/form-field";
import { useToast } from "@/components/ui/toast-provider";
import { PaymentCheckoutModal } from "@/components/subscriptions/payment-checkout-modal";
import type { EntityId } from "@/types/api";
import type {
  MarkInvoicePaidPayload,
  SubscriptionInvoice,
  SubscriptionInvoiceListResponse,
  SubscriptionInvoiceStatus,
  VoidInvoicePayload,
} from "@/types/subscription";
import {
  INVOICE_STATUS_BADGE,
  PAYMENT_METHOD_OPTIONS,
  extractBlobErrorMessage,
  formatInvoiceApiError,
  formatRupiah,
  formatSubscriptionDate,
  formatSubscriptionDateTime,
} from "@/components/subscriptions/subscription-utils";

type StatusFilter = "" | SubscriptionInvoiceStatus;

const FILTER_OPTIONS: { value: StatusFilter; label: string }[] = [
  { value: "", label: "Semua" },
  { value: "unpaid", label: "Belum Lunas" },
  { value: "paid", label: "Lunas" },
  { value: "void", label: "Dibatalkan" },
];

type InvoiceSchoolTarget = {
  id: EntityId;
  name: string;
  code?: string;
};

type SchoolInvoicesModalProps = {
  open: boolean;
  school: InvoiceSchoolTarget | null;
  onClose: () => void;
  onOpenRenew?: () => void;
};

export function SchoolInvoicesModal({
  open,
  school,
  onClose,
  onOpenRenew,
}: SchoolInvoicesModalProps) {
  const queryClient = useQueryClient();
  const { showToast } = useToast();

  const [statusFilter, setStatusFilter] = useState<StatusFilter>("");
  const [downloadingId, setDownloadingId] = useState<EntityId | null>(null);
  const [checkoutOpen, setCheckoutOpen] = useState(false);
  const [checkoutInvoice, setCheckoutInvoice] = useState<SubscriptionInvoice | null>(null);

  // Inline action panels for unpaid invoices (super_admin manual controls)
  const [payingInvoice, setPayingInvoice] = useState<SubscriptionInvoice | null>(null);
  const [payMethod, setPayMethod] = useState<string>(PAYMENT_METHOD_OPTIONS[0]);
  const [payNotes, setPayNotes] = useState("");
  const [voidingInvoice, setVoidingInvoice] = useState<SubscriptionInvoice | null>(null);
  const [voidReason, setVoidReason] = useState("");
  const [actionError, setActionError] = useState<string | null>(null);

  const role = typeof window !== "undefined" ? auth.getRole() : null;
  const isSuperAdmin = role === "super_admin";
  const canPayOnline = role === "admin" || role === "super_admin";

  const schoolId = school?.id ?? "";

  const { data, isLoading, isError, refetch } = useQuery({
    queryKey: ["school-invoices", schoolId, statusFilter],
    queryFn: async () => {
      const qs = statusFilter ? `?status=${encodeURIComponent(statusFilter)}` : "";
      const res = await api.get<SubscriptionInvoiceListResponse>(
        `/schools/${schoolId}/invoices${qs}`
      );
      return res.data.data ?? [];
    },
    enabled: open && Boolean(schoolId),
  });

  const invoices = data ?? [];

  const resetActionPanels = () => {
    setPayingInvoice(null);
    setPayMethod(PAYMENT_METHOD_OPTIONS[0]);
    setPayNotes("");
    setVoidingInvoice(null);
    setVoidReason("");
    setActionError(null);
  };

  const handleClose = () => {
    resetActionPanels();
    setCheckoutOpen(false);
    setCheckoutInvoice(null);
    setStatusFilter("");
    onClose();
  };

  const openCheckoutForInvoice = (inv: SubscriptionInvoice | null) => {
    resetActionPanels();
    setCheckoutInvoice(inv);
    setCheckoutOpen(true);
  };

  const invalidateInvoices = () => {
    queryClient.invalidateQueries({ queryKey: ["school-invoices", schoolId] });
    queryClient.invalidateQueries({ queryKey: ["schools"] });
    queryClient.invalidateQueries({ queryKey: ["school-profile"] });
    queryClient.invalidateQueries({ queryKey: ["school-profile-header"] });
  };

  const markPaidMutation = useMutation({
    mutationFn: async ({ id, payload }: { id: EntityId; payload: MarkInvoicePaidPayload }) => {
      const res = await api.put<{ data: SubscriptionInvoice }>(
        `/subscription-invoices/${id}/paid`,
        payload
      );
      return res.data.data;
    },
    onSuccess: (updated) => {
      invalidateInvoices();
      resetActionPanels();
      showToast(`Invoice ${updated.invoice_number} berhasil ditandai Lunas`, "success");
    },
    onError: (error: unknown) => {
      const msg = formatInvoiceApiError(error, "Gagal menandai invoice sebagai Lunas");
      setActionError(msg);
      showToast(msg, "error");
    },
  });

  const voidMutation = useMutation({
    mutationFn: async ({ id, payload }: { id: EntityId; payload: VoidInvoicePayload }) => {
      const res = await api.put<{ data: SubscriptionInvoice }>(
        `/subscription-invoices/${id}/void`,
        payload
      );
      return res.data.data;
    },
    onSuccess: (updated) => {
      invalidateInvoices();
      resetActionPanels();
      showToast(`Invoice ${updated.invoice_number} telah dibatalkan`, "success");
    },
    onError: (error: unknown) => {
      const msg = formatInvoiceApiError(error, "Gagal membatalkan invoice");
      setActionError(msg);
      showToast(msg, "error");
    },
  });

  const openMarkPaidPanel = (inv: SubscriptionInvoice) => {
    setVoidingInvoice(null);
    setVoidReason("");
    setActionError(null);
    setPayingInvoice(inv);
    setPayMethod(inv.payment_method || PAYMENT_METHOD_OPTIONS[0]);
    setPayNotes(inv.notes || "");
  };

  const openVoidPanel = (inv: SubscriptionInvoice) => {
    setPayingInvoice(null);
    setActionError(null);
    setVoidingInvoice(inv);
    setVoidReason("");
  };

  const handleConfirmPaid = (e: React.FormEvent) => {
    e.preventDefault();
    if (!payingInvoice) return;
    setActionError(null);
    markPaidMutation.mutate({
      id: payingInvoice.id,
      payload: {
        payment_method: payMethod.trim() || undefined,
        notes: payNotes.trim() || undefined,
      },
    });
  };

  const handleConfirmVoid = (e: React.FormEvent) => {
    e.preventDefault();
    if (!voidingInvoice) return;
    const reason = voidReason.trim();
    if (!reason) {
      setActionError("Alasan pembatalan wajib diisi.");
      return;
    }
    setActionError(null);
    voidMutation.mutate({
      id: voidingInvoice.id,
      payload: { reason },
    });
  };

  const handleDownloadPdf = async (inv: SubscriptionInvoice) => {
    setDownloadingId(inv.id);
    try {
      const res = await api.get<Blob>(`/subscription-invoices/${inv.id}/pdf`, {
        responseType: "blob",
      });
      const blob = new Blob([res.data], { type: "application/pdf" });
      const url = window.URL.createObjectURL(blob);
      const link = document.createElement("a");
      const safeInvNo = (inv.invoice_number || "invoice").replace(/[^a-zA-Z0-9_-]+/g, "_");
      link.href = url;
      link.download = `kwitansi_${safeInvNo}.pdf`;
      document.body.appendChild(link);
      link.click();
      link.remove();
      window.setTimeout(() => window.URL.revokeObjectURL(url), 1000);
      showToast(`Kwitansi ${inv.invoice_number} berhasil diunduh`, "success");
    } catch (error: unknown) {
      const msg = await extractBlobErrorMessage(error, "Gagal mengunduh PDF invoice");
      showToast(msg, "error");
    } finally {
      setDownloadingId(null);
    }
  };

  const modalTitle = school ? `Riwayat Invoice — ${school.name}` : "Riwayat Invoice";

  return (
    <>
    <Modal open={open && !checkoutOpen} title={modalTitle} onClose={handleClose}>
      <div className="space-y-4">
        {/* Filter Status Bar */}
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex flex-wrap items-center gap-1.5" role="tablist" aria-label="Filter status invoice">
            {FILTER_OPTIONS.map((opt) => {
              const active = statusFilter === opt.value;
              return (
                <button
                  key={opt.value || "all"}
                  type="button"
                  role="tab"
                  aria-selected={active}
                  onClick={() => {
                    setStatusFilter(opt.value);
                    resetActionPanels();
                  }}
                  className={`min-h-9 rounded-full px-3.5 py-1.5 text-xs font-semibold transition duration-150 ${
                    active
                      ? "bg-[#C2410C] text-white shadow-2xs"
                      : "border border-[#E7DFD3] bg-[#FAF7F2] text-[#57534E] hover:bg-[#F4EDE2] hover:text-[#1C1917]"
                  }`}
                >
                  {opt.label}
                </button>
              );
            })}
          </div>

          <div className="flex flex-wrap items-center gap-2">
            {canPayOnline && school && (
              <button
                type="button"
                onClick={() => openCheckoutForInvoice(null)}
                className="inline-flex min-h-9 items-center gap-1.5 rounded-xl bg-[#C2410C] px-3.5 py-1.5 text-xs font-semibold text-white transition hover:bg-[#9A3412]"
              >
                <CreditCard className="size-3.5" />
                Buat Tagihan Perpanjangan
              </button>
            )}
            {onOpenRenew && isSuperAdmin && (
              <button
                type="button"
                onClick={() => {
                  handleClose();
                  onOpenRenew();
                }}
                className="inline-flex min-h-9 items-center gap-1.5 rounded-xl border border-[#E7DFD3] bg-[#FAF7F2] px-3 py-1.5 text-xs font-semibold text-[#1C1917] transition hover:border-[#FDBA74] hover:bg-[#FFF3EB] hover:text-[#9A3412]"
              >
                <CalendarPlus className="size-3.5 text-[#C2410C]" />
                Perpanjang Manual
              </button>
            )}
          </div>
        </div>

        {/* Panel Konfirmasi Tandai Lunas */}
        {payingInvoice && (
          <form
            onSubmit={handleConfirmPaid}
            className="rounded-2xl border border-[#FDBA74] bg-[#FFF3EB] p-4 space-y-3"
          >
            <div className="flex items-start justify-between gap-2">
              <div>
                <h3 className="text-sm font-semibold text-emerald-950">
                  Tandai Invoice Lunas
                </h3>
                <p className="mt-0.5 text-xs text-emerald-800">
                  <span className="font-mono font-semibold">{payingInvoice.invoice_number}</span>{" "}
                  • {payingInvoice.formatted_amount || formatRupiah(payingInvoice.amount_idr)}
                </p>
              </div>
              <button
                type="button"
                onClick={resetActionPanels}
                className="inline-flex size-8 items-center justify-center rounded-lg text-emerald-700 hover:bg-white/80"
                aria-label="Tutup form konfirmasi lunas"
              >
                <X className="size-4" />
              </button>
            </div>

            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
              <label className="grid gap-1 text-xs font-medium text-slate-700">
                <span>Metode Pembayaran</span>
                <select
                  value={payMethod}
                  onChange={(e) => setPayMethod(e.target.value)}
                  className="rounded-xl border border-slate-200 bg-white px-3 py-2 text-sm text-slate-800 outline-none focus:border-[#C2410C] focus:ring-2 focus:ring-[#FED7AA]"
                >
                  {PAYMENT_METHOD_OPTIONS.map((opt) => (
                    <option key={opt} value={opt}>
                      {opt}
                    </option>
                  ))}
                  {!PAYMENT_METHOD_OPTIONS.includes(payMethod as (typeof PAYMENT_METHOD_OPTIONS)[number]) && payMethod ? (
                    <option value={payMethod}>{payMethod}</option>
                  ) : null}
                </select>
              </label>

              <label className="grid gap-1 text-xs font-medium text-slate-700">
                <span>Catatan Pembayaran (Opsional)</span>
                <input
                  type="text"
                  placeholder="Contoh: Bukti transfer diterima bendahara"
                  value={payNotes}
                  onChange={(e) => setPayNotes(e.target.value)}
                  className="rounded-xl border border-slate-200 bg-white px-3 py-2 text-sm text-slate-800 outline-none focus:border-[#C2410C] focus:ring-2 focus:ring-[#FED7AA]"
                />
              </label>
            </div>

            <FieldError id="invoice-paid-error" message={actionError} />

            <div className="flex flex-wrap justify-end gap-2">
              <button
                type="button"
                onClick={resetActionPanels}
                className="min-h-10 rounded-xl border border-slate-200 bg-white px-3.5 py-2 text-xs font-semibold text-slate-700 hover:bg-slate-50"
              >
                Batal
              </button>
              <button
                type="submit"
                disabled={markPaidMutation.isPending}
                className="inline-flex min-h-10 items-center gap-1.5 rounded-xl bg-[#C2410C] px-4 py-2 text-xs font-semibold text-white hover:bg-[#9A3412] disabled:opacity-60"
              >
                <CheckCircle2 className="size-3.5" />
                {markPaidMutation.isPending ? "Menyimpan..." : "Konfirmasi Lunas"}
              </button>
            </div>
          </form>
        )}

        {/* Panel Konfirmasi Batalkan (Void) */}
        {voidingInvoice && (
          <form
            onSubmit={handleConfirmVoid}
            className="rounded-2xl border border-rose-200 bg-rose-50/60 p-4 space-y-3"
          >
            <div className="flex items-start justify-between gap-2">
              <div>
                <h3 className="text-sm font-semibold text-rose-950">
                  Batalkan (Void) Invoice
                </h3>
                <p className="mt-0.5 text-xs text-rose-800">
                  <span className="font-mono font-semibold">{voidingInvoice.invoice_number}</span>{" "}
                  • {voidingInvoice.formatted_amount || formatRupiah(voidingInvoice.amount_idr)}
                </p>
              </div>
              <button
                type="button"
                onClick={resetActionPanels}
                className="inline-flex size-8 items-center justify-center rounded-lg text-rose-700 hover:bg-white/80"
                aria-label="Tutup form pembatalan invoice"
              >
                <X className="size-4" />
              </button>
            </div>

            <label className="grid gap-1 text-xs font-medium text-slate-700">
              <span>
                Alasan Pembatalan{" "}
                <span className="rounded-full bg-rose-100 px-2 py-0.5 text-[10px] font-semibold text-rose-700">
                  Wajib
                </span>
              </span>
              <input
                type="text"
                required
                placeholder="Contoh: Salah pilih paket / nominal, akan diterbitkan invoice ulang"
                value={voidReason}
                onChange={(e) => setVoidReason(e.target.value)}
                className="rounded-xl border border-rose-200 bg-white px-3 py-2 text-sm text-slate-800 outline-none focus:border-rose-500 focus:ring-2 focus:ring-rose-100"
              />
            </label>

            <FieldError id="invoice-void-error" message={actionError} />

            <div className="flex flex-wrap justify-end gap-2">
              <button
                type="button"
                onClick={resetActionPanels}
                className="min-h-10 rounded-xl border border-slate-200 bg-white px-3.5 py-2 text-xs font-semibold text-slate-700 hover:bg-slate-50"
              >
                Batal
              </button>
              <button
                type="submit"
                disabled={voidMutation.isPending || !voidReason.trim()}
                className="inline-flex min-h-10 items-center gap-1.5 rounded-xl bg-rose-600 px-4 py-2 text-xs font-semibold text-white hover:bg-rose-700 disabled:opacity-60"
              >
                <Ban className="size-3.5" />
                {voidMutation.isPending ? "Membatalkan..." : "Konfirmasi Batalkan"}
              </button>
            </div>
          </form>
        )}

        {/* Loading State */}
        {isLoading && (
          <div className="space-y-2">
            {[0, 1, 2].map((i) => (
              <div key={i} className="h-16 animate-pulse rounded-xl bg-slate-100" />
            ))}
          </div>
        )}

        {/* Error State */}
        {isError && (
          <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-rose-200 bg-rose-50 px-4 py-3 text-sm text-rose-700">
            <span>Gagal memuat riwayat invoice sekolah.</span>
            <button
              type="button"
              onClick={() => refetch()}
              className="rounded-lg bg-white px-3 py-1.5 text-xs font-semibold text-rose-700 ring-1 ring-rose-200 hover:bg-rose-100"
            >
              Coba Lagi
            </button>
          </div>
        )}

        {/* Empty State */}
        {!isLoading && !isError && invoices.length === 0 && (
          <div className="rounded-2xl border border-dashed border-slate-300 bg-slate-50 p-6 text-center">
            <Receipt className="mx-auto size-8 text-slate-400" />
            <p className="mt-2 text-sm font-semibold text-slate-700">
              {statusFilter
                ? "Tidak ada invoice dengan status ini"
                : "Belum ada riwayat invoice"}
            </p>
            <p className="mt-1 text-xs text-slate-500">
              Invoice akan otomatis dibuat setiap kali dilakukan perpanjangan langganan untuk sekolah ini.
            </p>
          </div>
        )}

        {/* Invoice List */}
        {!isLoading && !isError && invoices.length > 0 && (
          <>
            {/* Desktop Table */}
            <div className="hidden overflow-x-auto rounded-2xl border border-slate-200 md:block">
              <table className="w-full border-collapse text-left text-sm">
                <thead>
                  <tr className="border-b border-slate-200 bg-slate-50 text-xs font-semibold uppercase tracking-wide text-slate-500">
                    <th className="px-3.5 py-2.5">Nomor Invoice</th>
                    <th className="px-3.5 py-2.5">Paket & Periode</th>
                    <th className="px-3.5 py-2.5">Nominal</th>
                    <th className="px-3.5 py-2.5">Status</th>
                    <th className="px-3.5 py-2.5 text-right">Aksi</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-100 bg-white">
                  {invoices.map((inv) => {
                    const badge = INVOICE_STATUS_BADGE[inv.status] ?? INVOICE_STATUS_BADGE.unpaid;
                    const isDownloading = downloadingId === inv.id;
                    return (
                      <tr key={inv.id} className="align-top transition duration-150 hover:bg-slate-50/80">
                        <td className="px-3.5 py-3">
                          <div className="font-mono text-xs font-semibold text-slate-900">
                            {inv.invoice_number}
                          </div>
                          <div className="mt-0.5 text-[11px] text-slate-500">
                            Terbit: {formatSubscriptionDateTime(inv.issued_at)}
                          </div>
                        </td>
                        <td className="px-3.5 py-3">
                          <div className="font-medium text-slate-900">
                            {inv.plan_name_snapshot}{" "}
                            <span className="text-xs font-normal text-slate-500">
                              ({inv.years_snapshot} thn)
                            </span>
                          </div>
                          <div className="mt-0.5 text-xs text-slate-500 whitespace-nowrap">
                            {formatSubscriptionDate(inv.period_start)} – {formatSubscriptionDate(inv.period_end)}
                          </div>
                          {inv.notes ? (
                            <div className="mt-0.5 text-[11px] text-slate-500 line-clamp-1">
                              Catatan: {inv.notes}
                            </div>
                          ) : null}
                        </td>
                        <td className="whitespace-nowrap px-3.5 py-3">
                          <div className="font-semibold text-slate-900">
                            {inv.formatted_amount || formatRupiah(inv.amount_idr)}
                          </div>
                          {inv.payment_method ? (
                            <div className="mt-0.5 text-[11px] text-slate-500">{inv.payment_method}</div>
                          ) : null}
                        </td>
                        <td className="px-3.5 py-3">
                          <span
                            className={`inline-flex items-center rounded-full px-2.5 py-0.5 text-[11px] font-semibold ${badge.className}`}
                          >
                            {badge.label}
                          </span>
                          {inv.status === "paid" && inv.paid_at ? (
                            <div className="mt-1 text-[11px] text-emerald-700">
                              Lunas: {formatSubscriptionDate(inv.paid_at)}
                            </div>
                          ) : null}
                          {inv.status === "void" && inv.void_reason ? (
                            <div className="mt-1 max-w-[200px] text-[11px] text-slate-500">
                              Alasan: {inv.void_reason}
                            </div>
                          ) : null}
                        </td>
                        <td className="whitespace-nowrap px-3.5 py-3 text-right">
                          <div className="inline-flex flex-wrap justify-end gap-1.5">
                            {inv.status === "unpaid" && canPayOnline && (
                              <button
                                type="button"
                                onClick={() => openCheckoutForInvoice(inv)}
                                className="inline-flex items-center gap-1 rounded-lg bg-[#C2410C] px-2.5 py-1.5 text-xs font-semibold text-white transition hover:bg-[#9A3412]"
                              >
                                <QrCode className="size-3" />
                                Bayar (QRIS / VA)
                              </button>
                            )}
                            <button
                              type="button"
                              disabled={isDownloading}
                              onClick={() => handleDownloadPdf(inv)}
                              className="inline-flex items-center gap-1 rounded-lg border border-[#E7DFD3] bg-[#FAF7F2] px-2.5 py-1.5 text-xs font-medium text-[#1C1917] transition hover:border-[#D6CBB9] hover:bg-[#F4EDE2] disabled:opacity-60"
                            >
                              <Download className="size-3 text-[#C2410C]" />
                              {isDownloading ? "Unduh..." : "Unduh PDF"}
                            </button>
                            {inv.status === "unpaid" && isSuperAdmin && (
                              <>
                                <button
                                  type="button"
                                  onClick={() => openMarkPaidPanel(inv)}
                                  className="inline-flex items-center gap-1 rounded-lg border border-[#B8D8C5] bg-[#EEF6F1] px-2.5 py-1.5 text-xs font-semibold text-[#1E5631] transition hover:bg-[#DDEEE4]"
                                >
                                  <CheckCircle2 className="size-3" />
                                  Tandai Lunas
                                </button>
                                <button
                                  type="button"
                                  onClick={() => openVoidPanel(inv)}
                                  className="inline-flex items-center gap-1 rounded-lg border border-rose-300 bg-rose-50 px-2.5 py-1.5 text-xs font-medium text-rose-700 transition hover:bg-rose-100"
                                >
                                  <Ban className="size-3" />
                                  Batalkan
                                </button>
                              </>
                            )}
                          </div>
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </div>

            {/* Mobile Cards */}
            <div className="space-y-3 md:hidden">
              {invoices.map((inv) => {
                const badge = INVOICE_STATUS_BADGE[inv.status] ?? INVOICE_STATUS_BADGE.unpaid;
                const isDownloading = downloadingId === inv.id;
                return (
                  <div
                    key={inv.id}
                    className="rounded-xl border border-slate-200 bg-white p-3.5 shadow-2xs space-y-2.5"
                  >
                    <div className="flex items-start justify-between gap-2">
                      <div className="min-w-0">
                        <div className="flex items-center gap-1.5 font-mono text-xs font-semibold text-slate-900 break-all">
                          <FileText className="size-3.5 shrink-0 text-slate-400" />
                          <span>{inv.invoice_number}</span>
                        </div>
                        <div className="mt-0.5 text-[11px] text-slate-500">
                          Terbit: {formatSubscriptionDateTime(inv.issued_at)}
                        </div>
                      </div>
                      <span
                        className={`shrink-0 rounded-full px-2.5 py-0.5 text-[11px] font-semibold ${badge.className}`}
                      >
                        {badge.label}
                      </span>
                    </div>

                    <div className="rounded-lg bg-slate-50 px-3 py-2 text-xs space-y-1">
                      <div className="flex items-center justify-between gap-2">
                        <span className="font-semibold text-slate-800">
                          {inv.plan_name_snapshot} ({inv.years_snapshot} thn)
                        </span>
                        <span className="font-bold text-slate-900">
                          {inv.formatted_amount || formatRupiah(inv.amount_idr)}
                        </span>
                      </div>
                      <div className="text-slate-500">
                        Periode: {formatSubscriptionDate(inv.period_start)} – {formatSubscriptionDate(inv.period_end)}
                      </div>
                      {inv.payment_method ? (
                        <div className="text-slate-500">Metode: {inv.payment_method}</div>
                      ) : null}
                      {inv.status === "paid" && inv.paid_at ? (
                        <div className="text-emerald-700">Lunas: {formatSubscriptionDate(inv.paid_at)}</div>
                      ) : null}
                      {inv.status === "void" && inv.void_reason ? (
                        <div className="text-slate-600">Alasan batal: {inv.void_reason}</div>
                      ) : null}
                    </div>

                    <div className="flex flex-wrap gap-2">
                      {inv.status === "unpaid" && canPayOnline && (
                        <button
                          type="button"
                          onClick={() => openCheckoutForInvoice(inv)}
                          className="inline-flex min-h-10 w-full items-center justify-center gap-1.5 rounded-lg bg-[#C2410C] px-3 py-2 text-xs font-semibold text-white transition hover:bg-[#9A3412]"
                        >
                          <QrCode className="size-3.5" />
                          Bayar (QRIS / VA)
                        </button>
                      )}
                      <button
                        type="button"
                        disabled={isDownloading}
                        onClick={() => handleDownloadPdf(inv)}
                        className="inline-flex min-h-9 flex-1 items-center justify-center gap-1 rounded-lg border border-[#E7DFD3] bg-[#FAF7F2] px-2.5 py-1.5 text-xs font-medium text-[#1C1917] hover:bg-[#F4EDE2] disabled:opacity-60"
                      >
                        <Download className="size-3.5 text-[#C2410C]" />
                        {isDownloading ? "Unduh..." : "Unduh PDF"}
                      </button>
                      {inv.status === "unpaid" && isSuperAdmin && (
                        <>
                          <button
                            type="button"
                            onClick={() => openMarkPaidPanel(inv)}
                            className="inline-flex min-h-9 flex-1 items-center justify-center gap-1 rounded-lg border border-[#B8D8C5] bg-[#EEF6F1] px-2.5 py-1.5 text-xs font-semibold text-[#1E5631] hover:bg-[#DDEEE4]"
                          >
                            <CheckCircle2 className="size-3.5" />
                            Tandai Lunas
                          </button>
                          <button
                            type="button"
                            onClick={() => openVoidPanel(inv)}
                            className="inline-flex min-h-9 items-center justify-center gap-1 rounded-lg border border-rose-300 bg-rose-50 px-3 py-1.5 text-xs font-medium text-rose-700 hover:bg-rose-100"
                          >
                            <Ban className="size-3.5" />
                            Batalkan
                          </button>
                        </>
                      )}
                    </div>
                  </div>
                );
              })}
            </div>
          </>
        )}

        <div className="modal-footer flex justify-end">
          <button
            type="button"
            onClick={handleClose}
            className="min-h-11 rounded-xl border border-[#E7DFD3] px-4 py-2 text-sm font-medium text-[#57534E] transition duration-150 hover:bg-[#FAF7F2] hover:text-[#1C1917]"
          >
            Tutup
          </button>
        </div>
      </div>
    </Modal>

    <PaymentCheckoutModal
      open={open && checkoutOpen}
      onClose={() => {
        setCheckoutOpen(false);
        setCheckoutInvoice(null);
        invalidateInvoices();
      }}
      school={school}
      initialInvoice={checkoutInvoice}
      onPaymentSettled={() => {
        invalidateInvoices();
      }}
    />
    </>
  );
}
