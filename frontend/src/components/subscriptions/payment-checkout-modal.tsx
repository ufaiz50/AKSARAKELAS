"use client";

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  AlertTriangle,
  ArrowLeft,
  Building2,
  Check,
  CheckCircle2,
  Clock,
  Copy,
  CreditCard,
  Download,
  ExternalLink,
  Landmark,
  Loader2,
  QrCode,
  RefreshCw,
  ShieldCheck,
  Sparkles,
} from "lucide-react";
import { api } from "@/lib/api/client";
import { auth } from "@/lib/auth";
import { Modal } from "@/components/ui/modal";
import { FieldError } from "@/components/ui/form-field";
import { useToast } from "@/components/ui/toast-provider";
import { buildQrSvgPath, encodeQrMatrix } from "@/lib/qr-encoder";
import type { EntityId } from "@/types/api";
import type { SubscriptionInvoice, SubscriptionPlan } from "@/types/subscription";
import {
  PAYMENT_CHANNELS,
  PAYMENT_STATUS_BADGE,
  formatCountdown,
  formatPaymentApiError,
  formatVaDisplay,
  getPaymentChannelOption,
  isPaymentChannel,
  sanitizeCheckoutUrl,
  type CreateInvoiceCheckoutRequest,
  type CreateInvoiceCheckoutResponse,
  type InvoiceTransactionsResponse,
  type PaymentChannel,
  type PaymentTransaction,
  type SelfRenewRequest,
  type SelfRenewResponse,
  type SubscriptionPlansResponse,
} from "@/types/payments";
import {
  extractBlobErrorMessage,
  formatRupiah,
  formatSubscriptionDate,
  formatSubscriptionDateTime,
} from "@/components/subscriptions/subscription-utils";

export type PaymentCheckoutSchoolTarget = {
  id: EntityId;
  name: string;
  code?: string;
  currentPlanId?: EntityId | null;
  currentPlanName?: string | null;
  subscriptionStatus?: string;
  subscriptionExpiresAt?: string | null;
};

export type PaymentCheckoutModalProps = {
  open: boolean;
  onClose: () => void;
  school?: PaymentCheckoutSchoolTarget | null;
  initialInvoice?: SubscriptionInvoice | null;
  onPaymentSettled?: (invoice: SubscriptionInvoice) => void;
};

type CheckoutStep = "select" | "pay";

const POLL_INTERVAL_MS = 5_000;

function isTerminalTxStatus(status?: string | null): boolean {
  return (
    status === "paid" ||
    status === "expired" ||
    status === "failed" ||
    status === "refunded"
  );
}

function QrisSvgCard({ qrString }: { qrString: string }) {
  const rendered = useMemo(() => {
    const matrix = encodeQrMatrix(qrString);
    if (!matrix) return null;
    return buildQrSvgPath(matrix, 4);
  }, [qrString]);

  if (!rendered) {
    return (
      <div className="flex size-56 flex-col items-center justify-center rounded-2xl border border-dashed border-[#D6CBB9] bg-[#FAF7F2] p-4 text-center">
        <QrCode className="size-8 text-[#78716C]" />
        <p className="mt-2 text-xs font-medium text-[#57534E]">
          Kode QR tidak dapat dirender. Gunakan tombol salin kode QRIS di bawah.
        </p>
      </div>
    );
  }

  return (
    <div className="inline-flex flex-col items-center rounded-2xl border border-[#E7DFD3] bg-white p-4 shadow-xs">
      <div className="mb-2.5 flex w-full items-center justify-between gap-2 border-b border-[#F4EDE2] pb-2">
        <span className="inline-flex items-center gap-1.5 text-[11px] font-bold tracking-[0.08em] text-[#1C1917] uppercase">
          <QrCode className="size-3.5 text-[#C2410C]" />
          QRIS
        </span>
        <span className="text-[10.5px] font-medium text-[#78716C]">
          Standar Pembayaran Nasional
        </span>
      </div>
      <svg
        viewBox={`0 0 ${rendered.viewBoxSize} ${rendered.viewBoxSize}`}
        className="size-52 sm:size-56"
        role="img"
        aria-label="Kode QR pembayaran QRIS"
        shapeRendering="crispEdges"
      >
        <rect width={rendered.viewBoxSize} height={rendered.viewBoxSize} fill="#FFFFFF" />
        <path d={rendered.pathD} fill="#1C1917" />
      </svg>
    </div>
  );
}

export function PaymentCheckoutModal({
  open,
  onClose,
  school,
  initialInvoice = null,
  onPaymentSettled,
}: PaymentCheckoutModalProps) {
  const queryClient = useQueryClient();
  const { showToast } = useToast();

  const role = typeof window !== "undefined" ? auth.getRole() : null;
  const isSuperAdmin = role === "super_admin";

  const [step, setStep] = useState<CheckoutStep>("select");
  const [selectedPlanId, setSelectedPlanId] = useState<string>("");
  const [selectedChannel, setSelectedChannel] = useState<PaymentChannel>("qris");
  const [activeInvoice, setActiveInvoice] = useState<SubscriptionInvoice | null>(null);
  const [activeTx, setActiveTx] = useState<PaymentTransaction | null>(null);
  const [invoiceReusedNotice, setInvoiceReusedNotice] = useState(false);
  const [txReusedNotice, setTxReusedNotice] = useState(false);
  const [formError, setFormError] = useState<string | null>(null);
  const [copiedField, setCopiedField] = useState<string | null>(null);
  const [nowMs, setNowMs] = useState<number>(() => Date.now());
  const [downloadingPdf, setDownloadingPdf] = useState(false);
  const [showQrPayload, setShowQrPayload] = useState(false);

  const settledNotifiedInvoiceIdRef = useRef<string | null>(null);
  const copyTimerRef = useRef<number | null>(null);

  // Reset modal internal state whenever it opens or target invoice changes
  useEffect(() => {
    if (!open) {
      return;
    }
    setFormError(null);
    setInvoiceReusedNotice(false);
    setTxReusedNotice(false);
    setCopiedField(null);
    setShowQrPayload(false);
    settledNotifiedInvoiceIdRef.current = null;
    setNowMs(Date.now());

    if (initialInvoice) {
      setActiveInvoice(initialInvoice);
      setActiveTx(null);
      setStep(initialInvoice.status === "paid" ? "pay" : "select");
    } else {
      setActiveInvoice(null);
      setActiveTx(null);
      setStep("select");
      setSelectedPlanId(school?.currentPlanId ? String(school.currentPlanId) : "");
      setSelectedChannel("qris");
    }
  }, [open, initialInvoice, school?.currentPlanId]);

  useEffect(() => {
    return () => {
      if (copyTimerRef.current !== null) {
        window.clearTimeout(copyTimerRef.current);
      }
    };
  }, []);

  // Load active subscription plans (accessible even in 402 Expired state)
  const plansQuery = useQuery({
    queryKey: ["subscriptions-plans-self-service"],
    queryFn: async () => {
      const res = await api.get<SubscriptionPlansResponse>("/subscriptions/plans");
      return res.data.data ?? [];
    },
    enabled: open && !initialInvoice,
    staleTime: 2 * 60 * 1000,
  });

  const activePlans = useMemo(
    () => (plansQuery.data ?? []).filter((p) => p.is_active),
    [plansQuery.data],
  );

  // Auto-select default plan once loaded
  useEffect(() => {
    if (!open || initialInvoice || activePlans.length === 0) return;
    setSelectedPlanId((prev) => {
      if (prev && activePlans.some((p) => p.id === prev)) {
        return prev;
      }
      if (school?.currentPlanId) {
        const matchById = activePlans.find((p) => p.id === school.currentPlanId);
        if (matchById) return matchById.id;
      }
      if (school?.currentPlanName) {
        const target = school.currentPlanName.trim().toLowerCase();
        const matchByName = activePlans.find((p) => p.name.trim().toLowerCase() === target);
        if (matchByName) return matchByName.id;
      }
      return activePlans[0].id;
    });
  }, [open, initialInvoice, activePlans, school?.currentPlanId, school?.currentPlanName]);

  const selectedPlan: SubscriptionPlan | null = useMemo(
    () => activePlans.find((p) => p.id === selectedPlanId) ?? activePlans[0] ?? null,
    [activePlans, selectedPlanId],
  );

  // Poll transactions when we have an invoice ID.
  // Stops automatically when invoice is paid, latest tx is terminal, or modal closes.
  const transactionsQuery = useQuery({
    queryKey: ["subscription-invoice-transactions", activeInvoice?.id ?? ""],
    queryFn: async () => {
      const invoiceId = activeInvoice?.id;
      if (!invoiceId) {
        throw new Error("Invoice ID tidak tersedia");
      }
      const res = await api.get<InvoiceTransactionsResponse>(
        `/subscriptions/invoices/${encodeURIComponent(invoiceId)}/transactions`,
      );
      return res.data;
    },
    enabled: open && Boolean(activeInvoice?.id),
    refetchInterval: (query) => {
      if (!open || !activeInvoice?.id) return false;
      const payload = query.state.data;
      if (payload?.invoice?.status === "paid" || payload?.invoice?.status === "void") {
        return false;
      }
      if (step !== "pay") {
        return false;
      }
      const latest = payload?.latest;
      if (latest) {
        if (isTerminalTxStatus(latest.status)) {
          return false;
        }
        const expMs = new Date(latest.expires_at).getTime();
        if (!Number.isNaN(expMs) && expMs <= Date.now()) {
          return false;
        }
      }
      if (activeTx && isTerminalTxStatus(activeTx.status)) {
        return false;
      }
      return POLL_INTERVAL_MS;
    },
    refetchOnWindowFocus: true,
    retry: 1,
  });

  // Synchronize latest invoice & transaction from server polling response
  const effectiveInvoice = transactionsQuery.data?.invoice ?? activeInvoice;
  const serverLatestTx = transactionsQuery.data?.latest ?? null;

  // Prefer matching activeTx updated from server list, or latest server tx
  const effectiveTx: PaymentTransaction | null = useMemo(() => {
    const serverList = transactionsQuery.data?.data ?? [];
    if (activeTx) {
      const updated = serverList.find((item) => item.id === activeTx.id);
      if (updated) return updated;
      return activeTx;
    }
    if (serverLatestTx) {
      return serverLatestTx;
    }
    return null;
  }, [activeTx, serverLatestTx, transactionsQuery.data?.data]);

  // If opened on an existing unpaid invoice that already has a live pending checkout, show it immediately
  useEffect(() => {
    if (!open || !initialInvoice || step !== "select" || activeTx) return;
    if (transactionsQuery.data?.invoice?.status === "paid") {
      setStep("pay");
      return;
    }
    if (serverLatestTx && serverLatestTx.status === "pending") {
      const expMs = new Date(serverLatestTx.expires_at).getTime();
      if (!Number.isNaN(expMs) && expMs > Date.now()) {
        setActiveTx(serverLatestTx);
        if (isPaymentChannel(serverLatestTx.payment_channel)) {
          setSelectedChannel(serverLatestTx.payment_channel);
        }
        setTxReusedNotice(true);
        setStep("pay");
      }
    }
  }, [open, initialInvoice, step, activeTx, serverLatestTx, transactionsQuery.data?.invoice?.status]);

  const isPaid =
    effectiveInvoice?.status === "paid" || effectiveTx?.status === "paid";

  // Invalidate subscription/school caches as soon as payment settles to paid
  const invalidateAfterSettlement = useCallback(
    (settledInvoice: SubscriptionInvoice) => {
      void queryClient.invalidateQueries({ queryKey: ["schools"] });
      void queryClient.invalidateQueries({ queryKey: ["global-schools"] });
      void queryClient.invalidateQueries({ queryKey: ["school-profile"] });
      void queryClient.invalidateQueries({ queryKey: ["school-profile-header"] });
      void queryClient.invalidateQueries({ queryKey: ["school-invoices"] });
      void queryClient.invalidateQueries({ queryKey: ["notifications"] });
      onPaymentSettled?.(settledInvoice);
    },
    [queryClient, onPaymentSettled],
  );

  useEffect(() => {
    if (!open || !isPaid || !effectiveInvoice) return;
    if (settledNotifiedInvoiceIdRef.current === effectiveInvoice.id) return;
    settledNotifiedInvoiceIdRef.current = effectiveInvoice.id;
    setStep("pay");
    invalidateAfterSettlement(effectiveInvoice);
    showToast(
      `Pembayaran ${effectiveInvoice.invoice_number} lunas! Lisensi sekolah kini aktif.`,
      "success",
    );
  }, [open, isPaid, effectiveInvoice, invalidateAfterSettlement, showToast]);

  // 1-second countdown ticker while viewing a pending transaction
  const txExpiresMs = useMemo(() => {
    if (!effectiveTx?.expires_at) return null;
    const ms = new Date(effectiveTx.expires_at).getTime();
    return Number.isNaN(ms) ? null : ms;
  }, [effectiveTx?.expires_at]);

  const isCountdownActive =
    open &&
    step === "pay" &&
    !isPaid &&
    effectiveTx?.status === "pending" &&
    txExpiresMs !== null;

  useEffect(() => {
    if (!isCountdownActive) return;
    setNowMs(Date.now());
    const id = window.setInterval(() => {
      setNowMs(Date.now());
    }, 1000);
    return () => window.clearInterval(id);
  }, [isCountdownActive]);

  const remainingMs = txExpiresMs !== null ? Math.max(0, txExpiresMs - nowMs) : 0;
  const isLocallyExpired =
    !isPaid &&
    effectiveTx?.status === "pending" &&
    txExpiresMs !== null &&
    remainingMs <= 0;

  const effectiveTxStatus = isPaid
    ? "paid"
    : isLocallyExpired
      ? "expired"
      : effectiveTx?.status ?? "pending";

  const checkoutMutation = useMutation({
    mutationFn: async (params: {
      invoice?: SubscriptionInvoice | null;
      channel: PaymentChannel;
      plan?: SubscriptionPlan | null;
    }) => {
      let targetInvoice = params.invoice ?? null;
      let invReused = false;

      if (!targetInvoice) {
        const renewPayload: SelfRenewRequest = {};
        if (isSuperAdmin && school?.id) {
          renewPayload.school_id = school.id;
        }
        if (params.plan?.id) {
          renewPayload.plan_id = params.plan.id;
          renewPayload.years = params.plan.duration_years;
        }
        const renewRes = await api.post<SelfRenewResponse>(
          "/subscriptions/invoices/self-renew",
          renewPayload,
        );
        targetInvoice = renewRes.data.data;
        invReused = Boolean(renewRes.data.reused);
      }

      const checkoutPayload: CreateInvoiceCheckoutRequest = {
        payment_channel: params.channel,
      };
      const checkoutRes = await api.post<CreateInvoiceCheckoutResponse>(
        `/subscriptions/invoices/${encodeURIComponent(targetInvoice.id)}/checkout`,
        checkoutPayload,
      );

      return {
        invoice: targetInvoice,
        invoiceReused: invReused,
        tx: checkoutRes.data.data,
        txReused: Boolean(checkoutRes.data.reused),
      };
    },
    onSuccess: (result) => {
      setFormError(null);
      setActiveInvoice(result.invoice);
      setActiveTx(result.tx);
      setInvoiceReusedNotice(result.invoiceReused);
      setTxReusedNotice(result.txReused);
      setStep("pay");
      setNowMs(Date.now());
      void queryClient.invalidateQueries({ queryKey: ["school-invoices"] });
      void queryClient.invalidateQueries({
        queryKey: ["subscription-invoice-transactions", result.invoice.id],
      });
    },
    onError: (error: unknown) => {
      const msg = formatPaymentApiError(error, "Gagal membuat kode pembayaran");
      setFormError(msg);
      showToast(msg, "error");
    },
  });

  const handleStartCheckout = (e: React.FormEvent) => {
    e.preventDefault();
    setFormError(null);
    if (!activeInvoice && !selectedPlan) {
      setFormError("Pilih paket langganan terlebih dahulu.");
      return;
    }
    checkoutMutation.mutate({
      invoice: activeInvoice,
      channel: selectedChannel,
      plan: selectedPlan,
    });
  };

  const handleCopy = async (key: string, value: string, label: string) => {
    if (!value) return;
    try {
      await navigator.clipboard.writeText(value);
      setCopiedField(key);
      showToast(`${label} disalin ke papan klip`, "success");
      if (copyTimerRef.current !== null) {
        window.clearTimeout(copyTimerRef.current);
      }
      copyTimerRef.current = window.setTimeout(() => {
        setCopiedField((curr) => (curr === key ? null : curr));
      }, 2200);
    } catch {
      showToast(`Gagal menyalin ${label}. Salin secara manual.`, "error");
    }
  };

  const handleDownloadReceipt = async () => {
    if (!effectiveInvoice) return;
    setDownloadingPdf(true);
    try {
      const res = await api.get<Blob>(
        `/subscription-invoices/${encodeURIComponent(effectiveInvoice.id)}/pdf`,
        { responseType: "blob" },
      );
      const blob = new Blob([res.data], { type: "application/pdf" });
      const url = window.URL.createObjectURL(blob);
      const link = document.createElement("a");
      const safeInvNo = (effectiveInvoice.invoice_number || "kwitansi").replace(
        /[^a-zA-Z0-9_-]+/g,
        "_",
      );
      link.href = url;
      link.download = `kwitansi_${safeInvNo}.pdf`;
      document.body.appendChild(link);
      link.click();
      link.remove();
      window.setTimeout(() => window.URL.revokeObjectURL(url), 1000);
      showToast(`Kwitansi ${effectiveInvoice.invoice_number} berhasil diunduh`, "success");
    } catch (error: unknown) {
      const msg = await extractBlobErrorMessage(error, "Gagal mengunduh PDF kwitansi");
      showToast(msg, "error");
    } finally {
      setDownloadingPdf(false);
    }
  };

  const handleSwitchMethod = () => {
    setFormError(null);
    setTxReusedNotice(false);
    setStep("select");
  };

  const safeExternalUrl = sanitizeCheckoutUrl(effectiveTx?.checkout_url);
  const activeChannelMeta = getPaymentChannelOption(effectiveTx?.payment_channel);
  const statusBadge =
    PAYMENT_STATUS_BADGE[effectiveTxStatus as keyof typeof PAYMENT_STATUS_BADGE] ??
    PAYMENT_STATUS_BADGE.pending;

  const isQrisTx =
    effectiveTx?.payment_channel === "qris" ||
    (Boolean(effectiveTx?.qr_string) && !effectiveTx?.va_number);

  const modalTitle = isPaid
    ? "Pembayaran Lisensi Berhasil"
    : initialInvoice
      ? `Bayar Tagihan ${initialInvoice.invoice_number}`
      : "Perpanjang Lisensi Sekolah";

  const schoolDisplayName =
    effectiveInvoice?.school_name || school?.name || "Sekolah Anda";

  return (
    <Modal open={open} title={modalTitle} onClose={onClose}>
      <div className="space-y-5 text-[#1C1917]">
        {/* School Context Banner */}
        <div className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-[#E7DFD3] bg-[#FAF7F2] px-4 py-3">
          <div className="flex min-w-0 items-center gap-3">
            <div className="flex size-10 shrink-0 items-center justify-center rounded-xl border border-[#FDBA74] bg-[#FFF3EB] text-[#C2410C]">
              <Building2 className="size-5" />
            </div>
            <div className="min-w-0">
              <div className="truncate font-display text-sm font-bold text-[#1C1917]">
                {schoolDisplayName}
              </div>
              <div className="mt-0.5 flex flex-wrap items-center gap-x-2 gap-y-0.5 text-xs text-[#57534E]">
                {effectiveInvoice ? (
                  <>
                    <span className="font-mono font-semibold text-[#1C1917]">
                      {effectiveInvoice.invoice_number}
                    </span>
                    <span aria-hidden="true" className="text-[#D6CBB9]">
                      ·
                    </span>
                    <span>
                      {effectiveInvoice.plan_name_snapshot} ({effectiveInvoice.years_snapshot}{" "}
                      tahun)
                    </span>
                  </>
                ) : school?.subscriptionExpiresAt ? (
                  <span>
                    Masa aktif sebelumnya:{" "}
                    <strong className="font-semibold text-[#1C1917]">
                      {formatSubscriptionDate(school.subscriptionExpiresAt)}
                    </strong>
                  </span>
                ) : (
                  <span>Pembayaran otomatis QRIS &amp; Virtual Account aktif 24 jam</span>
                )}
              </div>
            </div>
          </div>

          {effectiveInvoice && (
            <div className="text-right">
              <div className="text-[11px] font-medium uppercase tracking-[0.06em] text-[#78716C]">
                Total Tagihan
              </div>
              <div className="font-mono text-base font-bold text-[#9A3412] tabular-nums">
                {effectiveInvoice.formatted_amount || formatRupiah(effectiveInvoice.amount_idr)}
              </div>
            </div>
          )}
        </div>

        {/* ============================================================
            CELEBRATORY CALM PAID STATE (Muted Sage Semantic Status)
           ============================================================ */}
        {isPaid && effectiveInvoice ? (
          <div className="space-y-4">
            <div className="rounded-2xl border border-[#B8D8C5] bg-[#EEF6F1] p-5 sm:p-6">
              <div className="flex flex-col items-start gap-4 sm:flex-row sm:items-center">
                <div className="flex size-12 shrink-0 items-center justify-center rounded-2xl bg-[#1E5631] text-white shadow-xs">
                  <CheckCircle2 className="size-6" />
                </div>
                <div className="min-w-0 flex-1">
                  <div className="inline-flex items-center gap-1.5 rounded-full border border-[#B8D8C5] bg-white/85 px-2.5 py-0.5 text-[11px] font-bold text-[#1E5631]">
                    <Sparkles className="size-3" />
                    Terverifikasi Otomatis
                  </div>
                  <h3 className="mt-1.5 font-display text-xl font-bold tracking-tight text-[#143D22]">
                    Pembayaran Lunas — Lisensi Aktif!
                  </h3>
                  <p className="mt-1 text-sm leading-relaxed text-[#245836]">
                    Akses penuh LMS dan E-Raport untuk{" "}
                    <strong className="font-semibold">{schoolDisplayName}</strong> telah aktif
                    kembali. Mode baca saja akan hilang otomatis.
                  </p>
                </div>
              </div>

              <div className="mt-5 grid grid-cols-1 gap-3 rounded-xl border border-[#CFE4D7] bg-white/90 p-4 text-xs sm:grid-cols-3">
                <div>
                  <div className="font-medium text-[#57534E]">Nomor Invoice</div>
                  <div className="mt-0.5 font-mono font-bold text-[#1C1917]">
                    {effectiveInvoice.invoice_number}
                  </div>
                </div>
                <div>
                  <div className="font-medium text-[#57534E]">Nominal Dibayar</div>
                  <div className="mt-0.5 font-mono font-bold text-[#1E5631] tabular-nums">
                    {effectiveInvoice.formatted_amount || formatRupiah(effectiveInvoice.amount_idr)}
                  </div>
                </div>
                <div>
                  <div className="font-medium text-[#57534E]">Aktif Hingga</div>
                  <div className="mt-0.5 font-semibold text-[#1C1917]">
                    {formatSubscriptionDate(effectiveInvoice.period_end)}
                  </div>
                </div>
              </div>
            </div>

            <div className="modal-footer flex flex-wrap items-center justify-between gap-2">
              <button
                type="button"
                disabled={downloadingPdf}
                onClick={handleDownloadReceipt}
                className="inline-flex min-h-11 items-center gap-2 rounded-xl border border-[#E7DFD3] bg-[#FAF7F2] px-4 py-2 text-sm font-semibold text-[#1C1917] transition hover:border-[#D6CBB9] hover:bg-[#F4EDE2] disabled:opacity-60"
              >
                <Download className="size-4 text-[#C2410C]" />
                {downloadingPdf ? "Mengunduh..." : "Unduh Kwitansi PDF"}
              </button>
              <button
                type="button"
                onClick={onClose}
                className="inline-flex min-h-11 items-center gap-2 rounded-xl bg-[#C2410C] px-5 py-2 text-sm font-semibold text-white transition hover:bg-[#9A3412]"
              >
                <ShieldCheck className="size-4" />
                Selesai &amp; Lanjutkan
              </button>
            </div>
          </div>
        ) : step === "select" ? (
          /* ============================================================
             STEP 1: PLAN PICKER (when self-renew) + CHANNEL PICKER
             ============================================================ */
          <form onSubmit={handleStartCheckout} className="space-y-5">
            {/* Plan Picker (only when creating a new self-renew invoice) */}
            {!activeInvoice && (
              <section aria-labelledby="checkout-plan-heading" className="space-y-2.5">
                <div className="flex items-center justify-between gap-2">
                  <h3
                    id="checkout-plan-heading"
                    className="font-display text-sm font-bold text-[#1C1917]"
                  >
                    1. Pilih Paket Lisensi Tahunan
                  </h3>
                  <span className="text-[11px] font-medium text-[#78716C]">
                    Aktivasi instan setelah terbayar
                  </span>
                </div>

                {plansQuery.isLoading ? (
                  <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                    {[0, 1].map((idx) => (
                      <div
                        key={idx}
                        className="h-24 animate-pulse rounded-2xl border border-[#E7DFD3] bg-[#FAF7F2]"
                      />
                    ))}
                  </div>
                ) : plansQuery.isError ? (
                  <div className="flex flex-wrap items-center justify-between gap-2 rounded-2xl border border-rose-200 bg-rose-50 px-4 py-3 text-xs font-medium text-rose-800">
                    <span>Gagal memuat katalog paket langganan.</span>
                    <button
                      type="button"
                      onClick={() => plansQuery.refetch()}
                      className="rounded-lg border border-rose-200 bg-white px-3 py-1.5 text-xs font-semibold text-rose-700 hover:bg-rose-100"
                    >
                      Coba Lagi
                    </button>
                  </div>
                ) : activePlans.length === 0 ? (
                  <div className="rounded-2xl border border-dashed border-[#D6CBB9] bg-[#FAF7F2] p-4 text-center text-xs text-[#57534E]">
                    Belum ada paket langganan aktif yang tersedia. Hubungi pengelola platform.
                  </div>
                ) : (
                  <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                    {activePlans.map((plan) => {
                      const isSelected = selectedPlan?.id === plan.id;
                      return (
                        <button
                          key={plan.id}
                          type="button"
                          onClick={() => setSelectedPlanId(plan.id)}
                          aria-pressed={isSelected}
                          className={`group relative flex flex-col justify-between rounded-2xl border p-4 text-left transition duration-150 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[#C2410C] ${
                            isSelected
                              ? "border-[#C2410C] bg-[#FFF3EB] shadow-[0_0_0_1px_rgba(194,65,12,0.2)]"
                              : "border-[#E7DFD3] bg-white hover:border-[#D6CBB9] hover:bg-[#FAF7F2]"
                          }`}
                        >
                          <div className="flex items-start justify-between gap-2">
                            <div className="min-w-0">
                              <div className="font-display text-sm font-bold text-[#1C1917]">
                                {plan.name}
                              </div>
                              <div className="mt-0.5 text-xs font-medium text-[#57534E]">
                                Masa aktif {plan.duration_years} tahun
                              </div>
                            </div>
                            <span
                              className={`flex size-5 shrink-0 items-center justify-center rounded-full border transition ${
                                isSelected
                                  ? "border-[#C2410C] bg-[#C2410C] text-white"
                                  : "border-[#D6CBB9] bg-white"
                              }`}
                            >
                              {isSelected && <Check className="size-3" />}
                            </span>
                          </div>

                          {plan.description && (
                            <p className="mt-2 line-clamp-2 text-xs leading-relaxed text-[#57534E]">
                              {plan.description}
                            </p>
                          )}

                          <div className="mt-3 flex items-baseline justify-between gap-2 border-t border-[#E7DFD3]/70 pt-2.5">
                            <span className="font-mono text-base font-bold text-[#9A3412] tabular-nums">
                              {formatRupiah(plan.price_idr)}
                            </span>
                            <span className="text-[11px] font-medium text-[#78716C]">
                              / {plan.duration_years} thn
                            </span>
                          </div>
                        </button>
                      );
                    })}
                  </div>
                )}
              </section>
            )}

            {/* Channel Picker (QRIS + 5 Virtual Accounts) */}
            <section aria-labelledby="checkout-channel-heading" className="space-y-2.5">
              <div className="flex items-center justify-between gap-2">
                <h3
                  id="checkout-channel-heading"
                  className="font-display text-sm font-bold text-[#1C1917]"
                >
                  {activeInvoice ? "Pilih Metode Pembayaran" : "2. Pilih Metode Pembayaran"}
                </h3>
                <span className="text-[11px] font-medium text-[#78716C]">
                  QRIS &amp; Virtual Account Bank
                </span>
              </div>

              <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-2">
                {PAYMENT_CHANNELS.map((ch) => {
                  const isSelected = selectedChannel === ch.id;
                  const isQris = ch.kind === "qris";
                  return (
                    <button
                      key={ch.id}
                      type="button"
                      onClick={() => setSelectedChannel(ch.id)}
                      aria-pressed={isSelected}
                      className={`flex items-start gap-3 rounded-2xl border p-3.5 text-left transition duration-150 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[#C2410C] ${
                        isQris ? "sm:col-span-2" : ""
                      } ${
                        isSelected
                          ? "border-[#C2410C] bg-[#FFF3EB] shadow-[0_0_0_1px_rgba(194,65,12,0.2)]"
                          : "border-[#E7DFD3] bg-white hover:border-[#D6CBB9] hover:bg-[#FAF7F2]"
                      }`}
                    >
                      <div
                        className={`flex size-10 shrink-0 items-center justify-center rounded-xl border ${
                          isSelected
                            ? "border-[#FDBA74] bg-white text-[#C2410C]"
                            : "border-[#E7DFD3] bg-[#FAF7F2] text-[#57534E]"
                        }`}
                      >
                        {isQris ? (
                          <QrCode className="size-5" />
                        ) : (
                          <Landmark className="size-4.5" />
                        )}
                      </div>
                      <div className="min-w-0 flex-1">
                        <div className="flex flex-wrap items-center gap-2">
                          <span className="text-sm font-bold text-[#1C1917]">{ch.label}</span>
                          {isQris && (
                            <span className="rounded-full border border-[#FDBA74] bg-white px-2 py-0.5 text-[10px] font-bold text-[#9A3412]">
                              Rekomendasi · Instan
                            </span>
                          )}
                        </div>
                        <p className="mt-0.5 text-xs leading-relaxed text-[#57534E]">
                          {ch.description}
                        </p>
                      </div>
                      <span
                        className={`mt-0.5 flex size-5 shrink-0 items-center justify-center rounded-full border ${
                          isSelected
                            ? "border-[#C2410C] bg-[#C2410C] text-white"
                            : "border-[#D6CBB9] bg-white"
                        }`}
                      >
                        {isSelected && <Check className="size-3" />}
                      </span>
                    </button>
                  );
                })}
              </div>
            </section>

            {transactionsQuery.isLoading && Boolean(initialInvoice) && (
              <div className="flex items-center gap-2 rounded-xl border border-[#E7DFD3] bg-[#FAF7F2] px-3.5 py-2.5 text-xs text-[#57534E]">
                <Loader2 className="size-3.5 animate-spin text-[#C2410C]" />
                Memeriksa transaksi pembayaran yang sedang berjalan...
              </div>
            )}

            <FieldError id="payment-checkout-error" message={formError} />

            <div className="modal-footer flex flex-wrap items-center justify-between gap-3">
              <div className="text-xs text-[#57534E]">
                {activeInvoice ? (
                  <span>
                    Total:{" "}
                    <strong className="font-mono font-bold text-[#1C1917] tabular-nums">
                      {activeInvoice.formatted_amount || formatRupiah(activeInvoice.amount_idr)}
                    </strong>
                  </span>
                ) : selectedPlan ? (
                  <span>
                    Estimasi tagihan:{" "}
                    <strong className="font-mono font-bold text-[#1C1917] tabular-nums">
                      {formatRupiah(selectedPlan.price_idr)}
                    </strong>
                  </span>
                ) : null}
              </div>

              <div className="flex flex-wrap items-center gap-2">
                <button
                  type="button"
                  onClick={onClose}
                  className="min-h-11 rounded-xl border border-[#E7DFD3] bg-white px-4 py-2 text-sm font-semibold text-[#57534E] transition hover:bg-[#FAF7F2] hover:text-[#1C1917]"
                >
                  Batal
                </button>
                <button
                  type="submit"
                  disabled={
                    checkoutMutation.isPending ||
                    (!activeInvoice && (plansQuery.isLoading || !selectedPlan))
                  }
                  className="inline-flex min-h-11 items-center gap-2 rounded-xl bg-[#C2410C] px-5 py-2 text-sm font-semibold text-white transition hover:bg-[#9A3412] disabled:cursor-not-allowed disabled:opacity-60"
                >
                  {checkoutMutation.isPending ? (
                    <>
                      <Loader2 className="size-4 animate-spin" />
                      Menyiapkan Pembayaran...
                    </>
                  ) : (
                    <>
                      <CreditCard className="size-4" />
                      {activeInvoice ? "Buat Kode Pembayaran" : "Lanjutkan Pembayaran"}
                    </>
                  )}
                </button>
              </div>
            </div>
          </form>
        ) : (
          /* ============================================================
             STEP 2: ACTIVE PAYMENT INSTRUCTIONS + AUTO POLLING (5s)
             ============================================================ */
          <div className="space-y-4">
            {/* Status & Countdown Strip */}
            <div className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-[#E7DFD3] bg-[#FAF7F2] px-4 py-3">
              <div className="flex flex-wrap items-center gap-2">
                <span
                  className={`inline-flex items-center gap-1.5 rounded-full border px-2.5 py-1 text-xs font-bold ${statusBadge.className}`}
                >
                  {effectiveTxStatus === "pending" && (
                    <span className="size-1.5 animate-pulse rounded-full bg-[#C2410C]" />
                  )}
                  {statusBadge.label}
                </span>
                {activeChannelMeta && (
                  <span className="rounded-full border border-[#E7DFD3] bg-white px-2.5 py-1 text-xs font-semibold text-[#1C1917]">
                    {activeChannelMeta.label}
                  </span>
                )}
              </div>

              {effectiveTxStatus === "pending" && txExpiresMs !== null && (
                <div className="flex items-center gap-2">
                  <div className="inline-flex items-center gap-1.5 rounded-xl border border-[#FDBA74] bg-[#FFF3EB] px-3 py-1 font-mono text-xs font-bold text-[#9A3412] tabular-nums">
                    <Clock className="size-3.5" />
                    <span>Sisa {formatCountdown(remainingMs)}</span>
                  </div>
                </div>
              )}
            </div>

            {(invoiceReusedNotice || txReusedNotice) && effectiveTxStatus === "pending" && (
              <div className="rounded-xl border border-[#E7DFD3] bg-[#FAF7F2] px-3.5 py-2 text-xs text-[#57534E]">
                Melanjutkan kode pembayaran aktif yang belum kedaluwarsa untuk tagihan ini.
              </div>
            )}

            {/* Expired / Failed Banner */}
            {(effectiveTxStatus === "expired" || effectiveTxStatus === "failed") && (
              <div className="rounded-2xl border border-rose-200 bg-rose-50 p-4 text-sm text-rose-900">
                <div className="flex items-start gap-2.5">
                  <AlertTriangle className="mt-0.5 size-4.5 shrink-0 text-rose-600" />
                  <div className="space-y-1">
                    <div className="font-semibold">
                      {effectiveTxStatus === "expired"
                        ? "Batas waktu kode pembayaran telah habis"
                        : "Transaksi pembayaran tidak berhasil diproses"}
                    </div>
                    <p className="text-xs leading-relaxed text-rose-800">
                      Tenang, tagihan Anda masih tersimpan. Silakan buat kode QRIS atau Virtual
                      Account baru untuk melanjutkan pembayaran.
                    </p>
                  </div>
                </div>
                <div className="mt-3 flex flex-wrap gap-2">
                  <button
                    type="button"
                    disabled={checkoutMutation.isPending}
                    onClick={() => {
                      if (!effectiveInvoice) return;
                      checkoutMutation.mutate({
                        invoice: effectiveInvoice,
                        channel: selectedChannel,
                      });
                    }}
                    className="inline-flex min-h-10 items-center gap-1.5 rounded-xl bg-[#C2410C] px-4 py-2 text-xs font-semibold text-white transition hover:bg-[#9A3412] disabled:opacity-60"
                  >
                    <RefreshCw className="size-3.5" />
                    Buat Kode Baru
                  </button>
                  <button
                    type="button"
                    onClick={handleSwitchMethod}
                    className="inline-flex min-h-10 items-center gap-1.5 rounded-xl border border-[#E7DFD3] bg-white px-4 py-2 text-xs font-semibold text-[#1C1917] transition hover:bg-[#FAF7F2]"
                  >
                    Ganti Metode Pembayaran
                  </button>
                </div>
              </div>
            )}

            {/* Main Payment Instructions Panel */}
            {effectiveTx && effectiveTxStatus === "pending" && (
              <div className="grid grid-cols-1 gap-4 lg:grid-cols-12">
                {/* Left: QRIS or Virtual Account Credential */}
                <div className="rounded-2xl border border-[#E7DFD3] bg-white p-5 lg:col-span-7">
                  {isQrisTx ? (
                    <div className="flex flex-col items-center text-center">
                      <QrisSvgCard qrString={effectiveTx.qr_string} />

                      <div className="mt-4 w-full space-y-2.5 text-left">
                        <div className="flex items-center justify-between gap-2 rounded-xl border border-[#E7DFD3] bg-[#FAF7F2] px-3.5 py-2.5">
                          <div>
                            <div className="text-[11px] font-medium text-[#78716C]">
                              Nominal Pembayaran
                            </div>
                            <div className="font-mono text-lg font-bold text-[#1C1917] tabular-nums">
                              {formatRupiah(effectiveTx.amount_idr)}
                            </div>
                          </div>
                          <button
                            type="button"
                            onClick={() =>
                              handleCopy("amount", String(effectiveTx.amount_idr), "Nominal")
                            }
                            className="inline-flex min-h-9 items-center gap-1.5 rounded-lg border border-[#E7DFD3] bg-white px-3 py-1.5 text-xs font-semibold text-[#1C1917] transition hover:border-[#FDBA74] hover:bg-[#FFF3EB] hover:text-[#9A3412]"
                          >
                            {copiedField === "amount" ? (
                              <>
                                <Check className="size-3.5 text-[#1E5631]" />
                                Tersalin
                              </>
                            ) : (
                              <>
                                <Copy className="size-3.5" />
                                Salin Nominal
                              </>
                            )}
                          </button>
                        </div>

                        {effectiveTx.qr_string && (
                          <div className="rounded-xl border border-[#E7DFD3] bg-[#FAF7F2]/60 px-3.5 py-2.5">
                            <div className="flex flex-wrap items-center justify-between gap-2">
                              <button
                                type="button"
                                onClick={() => setShowQrPayload((v) => !v)}
                                className="text-xs font-semibold text-[#57534E] underline decoration-[#D6CBB9] underline-offset-2 hover:text-[#1C1917]"
                              >
                                {showQrPayload
                                  ? "Sembunyikan string QRIS"
                                  : "Lihat string payload QRIS"}
                              </button>
                              <button
                                type="button"
                                onClick={() =>
                                  handleCopy("qris", effectiveTx.qr_string, "Payload QRIS")
                                }
                                className="inline-flex min-h-8 items-center gap-1 rounded-lg border border-[#E7DFD3] bg-white px-2.5 py-1 text-[11.5px] font-semibold text-[#1C1917] transition hover:border-[#FDBA74] hover:bg-[#FFF3EB] hover:text-[#9A3412]"
                              >
                                {copiedField === "qris" ? (
                                  <>
                                    <Check className="size-3 text-[#1E5631]" />
                                    Tersalin
                                  </>
                                ) : (
                                  <>
                                    <Copy className="size-3" />
                                    Salin Kode QRIS
                                  </>
                                )}
                              </button>
                            </div>
                            {showQrPayload && (
                              <div className="mt-2 max-h-24 overflow-y-auto break-all rounded-lg border border-[#E7DFD3] bg-white p-2 font-mono text-[11px] leading-relaxed text-[#57534E]">
                                {effectiveTx.qr_string}
                              </div>
                            )}
                          </div>
                        )}
                      </div>
                    </div>
                  ) : (
                    /* Virtual Account Presentation */
                    <div className="space-y-4">
                      <div className="flex items-center justify-between gap-2 border-b border-[#F4EDE2] pb-3">
                        <div className="flex items-center gap-2.5">
                          <div className="flex size-10 items-center justify-center rounded-xl border border-[#FDBA74] bg-[#FFF3EB] font-mono text-xs font-bold text-[#9A3412]">
                            {effectiveTx.va_bank || activeChannelMeta?.bankCode || "VA"}
                          </div>
                          <div>
                            <div className="font-display text-sm font-bold text-[#1C1917]">
                              {activeChannelMeta?.label ||
                                `Virtual Account ${effectiveTx.va_bank}`}
                            </div>
                            <div className="text-xs text-[#78716C]">
                              Transfer tepat sesuai nominal tagihan
                            </div>
                          </div>
                        </div>
                      </div>

                      <div className="rounded-2xl border border-[#FDBA74] bg-[#FFF3EB]/60 p-4">
                        <div className="text-[11px] font-semibold uppercase tracking-[0.07em] text-[#9A3412]">
                          Nomor Virtual Account
                        </div>
                        <div className="mt-1.5 flex flex-wrap items-center justify-between gap-3">
                          <div className="break-all font-mono text-2xl font-bold tracking-wider text-[#1C1917] tabular-nums sm:text-[26px]">
                            {effectiveTx.va_number
                              ? formatVaDisplay(effectiveTx.va_number)
                              : "-"}
                          </div>
                          {effectiveTx.va_number && (
                            <button
                              type="button"
                              onClick={() =>
                                handleCopy(
                                  "va",
                                  effectiveTx.va_number.replace(/\s+/g, ""),
                                  "Nomor Virtual Account",
                                )
                              }
                              className="inline-flex min-h-10 shrink-0 items-center gap-1.5 rounded-xl bg-[#C2410C] px-3.5 py-2 text-xs font-semibold text-white transition hover:bg-[#9A3412]"
                            >
                              {copiedField === "va" ? (
                                <>
                                  <Check className="size-3.5" />
                                  Tersalin
                                </>
                              ) : (
                                <>
                                  <Copy className="size-3.5" />
                                  Salin Nomor VA
                                </>
                              )}
                            </button>
                          )}
                        </div>
                      </div>

                      <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-[#E7DFD3] bg-[#FAF7F2] px-4 py-3">
                        <div>
                          <div className="text-[11px] font-medium text-[#78716C]">
                            Total Nominal Transfer (Exact)
                          </div>
                          <div className="mt-0.5 font-mono text-xl font-bold text-[#1C1917] tabular-nums">
                            {formatRupiah(effectiveTx.amount_idr)}
                          </div>
                        </div>
                        <button
                          type="button"
                          onClick={() =>
                            handleCopy("amount", String(effectiveTx.amount_idr), "Nominal")
                          }
                          className="inline-flex min-h-9 items-center gap-1.5 rounded-lg border border-[#E7DFD3] bg-white px-3 py-1.5 text-xs font-semibold text-[#1C1917] transition hover:border-[#FDBA74] hover:bg-[#FFF3EB] hover:text-[#9A3412]"
                        >
                          {copiedField === "amount" ? (
                            <>
                              <Check className="size-3.5 text-[#1E5631]" />
                              Tersalin
                            </>
                          ) : (
                            <>
                              <Copy className="size-3.5" />
                              Salin Nominal
                            </>
                          )}
                        </button>
                      </div>
                    </div>
                  )}
                </div>

                {/* Right: Payment Steps, Metadata & External Checkout Link */}
                <div className="flex flex-col justify-between gap-4 rounded-2xl border border-[#E7DFD3] bg-[#FAF7F2] p-5 lg:col-span-5">
                  <div className="space-y-3.5">
                    <h4 className="font-display text-sm font-bold text-[#1C1917]">
                      Cara Menyelesaikan Pembayaran
                    </h4>

                    {isQrisTx ? (
                      <ol className="space-y-2.5 text-xs leading-relaxed text-[#44403C]">
                        <li className="flex gap-2.5">
                          <span className="flex size-5 shrink-0 items-center justify-center rounded-full bg-[#FFF3EB] font-mono text-[11px] font-bold text-[#9A3412] ring-1 ring-[#FDBA74]">
                            1
                          </span>
                          <span>
                            Buka aplikasi m-banking atau dompet digital yang mendukung{" "}
                            <strong>QRIS</strong>.
                          </span>
                        </li>
                        <li className="flex gap-2.5">
                          <span className="flex size-5 shrink-0 items-center justify-center rounded-full bg-[#FFF3EB] font-mono text-[11px] font-bold text-[#9A3412] ring-1 ring-[#FDBA74]">
                            2
                          </span>
                          <span>
                            Pindai kode QR di samping dan pastikan nama penerima{" "}
                            <strong>Aksara Kelas</strong> serta nominal sesuai.
                          </span>
                        </li>
                        <li className="flex gap-2.5">
                          <span className="flex size-5 shrink-0 items-center justify-center rounded-full bg-[#FFF3EB] font-mono text-[11px] font-bold text-[#9A3412] ring-1 ring-[#FDBA74]">
                            3
                          </span>
                          <span>
                            Konfirmasi pembayaran. Status lisensi akan diperbarui otomatis dalam
                            beberapa detik.
                          </span>
                        </li>
                      </ol>
                    ) : (
                      <ol className="space-y-2.5 text-xs leading-relaxed text-[#44403C]">
                        <li className="flex gap-2.5">
                          <span className="flex size-5 shrink-0 items-center justify-center rounded-full bg-[#FFF3EB] font-mono text-[11px] font-bold text-[#9A3412] ring-1 ring-[#FDBA74]">
                            1
                          </span>
                          <span>
                            Buka m-banking, internet banking, atau ATM{" "}
                            <strong>{effectiveTx.va_bank || activeChannelMeta?.bankCode}</strong>{" "}
                            lalu pilih menu <strong>Transfer Virtual Account</strong>.
                          </span>
                        </li>
                        <li className="flex gap-2.5">
                          <span className="flex size-5 shrink-0 items-center justify-center rounded-full bg-[#FFF3EB] font-mono text-[11px] font-bold text-[#9A3412] ring-1 ring-[#FDBA74]">
                            2
                          </span>
                          <span>
                            Tempel nomor Virtual Account di samping dan pastikan nominal{" "}
                            <strong className="font-mono tabular-nums">
                              {formatRupiah(effectiveTx.amount_idr)}
                            </strong>{" "}
                            sesuai.
                          </span>
                        </li>
                        <li className="flex gap-2.5">
                          <span className="flex size-5 shrink-0 items-center justify-center rounded-full bg-[#FFF3EB] font-mono text-[11px] font-bold text-[#9A3412] ring-1 ring-[#FDBA74]">
                            3
                          </span>
                          <span>
                            Selesaikan transfer. Halaman ini otomatis mendeteksi pembayaran setiap
                            5 detik.
                          </span>
                        </li>
                      </ol>
                    )}

                    <div className="space-y-1.5 rounded-xl border border-[#E7DFD3] bg-white px-3.5 py-2.5 text-[11.5px] text-[#57534E]">
                      <div className="flex items-center justify-between gap-2">
                        <span>Batas Bayar</span>
                        <span className="font-mono font-semibold text-[#1C1917] tabular-nums">
                          {formatSubscriptionDateTime(effectiveTx.expires_at)}
                        </span>
                      </div>
                      <div className="flex items-center justify-between gap-2">
                        <span>Referensi Order</span>
                        <span className="truncate font-mono text-[11px] font-medium text-[#1C1917]">
                          {effectiveTx.external_order_id}
                        </span>
                      </div>
                    </div>
                  </div>

                  <div className="space-y-2 pt-1">
                    {safeExternalUrl && (
                      <a
                        href={safeExternalUrl}
                        target="_blank"
                        rel="noopener noreferrer"
                        className="inline-flex min-h-10 w-full items-center justify-center gap-1.5 rounded-xl border border-[#FDBA74] bg-white px-3.5 py-2 text-xs font-semibold text-[#9A3412] transition hover:bg-[#FFF3EB]"
                      >
                        <ExternalLink className="size-3.5" />
                        Buka Halaman Pembayaran
                      </a>
                    )}
                    <div className="flex items-center justify-between gap-2 text-[11px] text-[#78716C]">
                      <span className="inline-flex items-center gap-1.5">
                        <RefreshCw
                          className={`size-3 ${transactionsQuery.isFetching ? "animate-spin text-[#C2410C]" : ""}`}
                        />
                        {transactionsQuery.isFetching
                          ? "Memeriksa status..."
                          : "Pemeriksaan otomatis tiap 5 dtk"}
                      </span>
                      <button
                        type="button"
                        disabled={transactionsQuery.isFetching}
                        onClick={() => transactionsQuery.refetch()}
                        className="font-semibold text-[#9A3412] hover:underline disabled:opacity-50"
                      >
                        Cek Sekarang
                      </button>
                    </div>
                  </div>
                </div>
              </div>
            )}

            <FieldError id="payment-step2-error" message={formError} />

            <div className="modal-footer flex flex-wrap items-center justify-between gap-2">
              <button
                type="button"
                onClick={handleSwitchMethod}
                className="inline-flex min-h-11 items-center gap-1.5 rounded-xl border border-[#E7DFD3] bg-white px-3.5 py-2 text-xs font-semibold text-[#57534E] transition hover:bg-[#FAF7F2] hover:text-[#1C1917]"
              >
                <ArrowLeft className="size-3.5" />
                Ganti Metode Pembayaran
              </button>

              <button
                type="button"
                onClick={onClose}
                className="min-h-11 rounded-xl border border-[#E7DFD3] bg-[#FAF7F2] px-4 py-2 text-sm font-semibold text-[#1C1917] transition hover:bg-[#F4EDE2]"
              >
                Tutup
              </button>
            </div>
          </div>
        )}
      </div>
    </Modal>
  );
}
