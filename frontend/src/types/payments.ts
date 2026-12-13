import { getErrorMessage } from "@/components/ui/form-field";
import type { EntityId } from "@/types/api";
import type { SubscriptionInvoice, SubscriptionPlan } from "@/types/subscription";

export type PaymentProvider = "mock" | "midtrans" | "xendit" | "tripay";

export type PaymentChannel =
  | "qris"
  | "va_bca"
  | "va_bni"
  | "va_bri"
  | "va_mandiri"
  | "va_permata";

export type PaymentChannelExtended = PaymentChannel | "other";

export type PaymentTransactionStatus =
  | "pending"
  | "paid"
  | "expired"
  | "failed"
  | "refunded";

export type PaymentTransaction = {
  id: EntityId;
  school_id: EntityId;
  invoice_id: EntityId;
  provider: PaymentProvider | string;
  payment_channel: PaymentChannelExtended | string;
  external_order_id: string;
  external_transaction_id?: string | null;
  webhook_event_id?: string | null;
  amount_idr: number;
  status: PaymentTransactionStatus;
  checkout_url: string;
  qr_string: string;
  va_number: string;
  va_bank: string;
  expires_at: string;
  paid_at?: string | null;
  created_at: string;
  updated_at: string;
};

export type SelfRenewRequest = {
  school_id?: EntityId;
  plan_id?: EntityId;
  years?: number;
  notes?: string;
};

export type SelfRenewResponse = {
  data: SubscriptionInvoice;
  reused: boolean;
};

export type CreateInvoiceCheckoutRequest = {
  payment_channel: PaymentChannel;
  provider?: PaymentProvider;
};

export type CreateInvoiceCheckoutResponse = {
  data: PaymentTransaction;
  reused: boolean;
};

export type InvoiceTransactionsResponse = {
  data: PaymentTransaction[];
  invoice: SubscriptionInvoice;
  latest: PaymentTransaction | null;
  meta?: {
    count: number;
  };
};

export type SubscriptionPlansResponse = {
  data: SubscriptionPlan[];
};

export type PaymentChannelOption = {
  id: PaymentChannel;
  kind: "qris" | "va";
  label: string;
  shortLabel: string;
  bankCode: string;
  description: string;
};

export const PAYMENT_CHANNELS: readonly PaymentChannelOption[] = [
  {
    id: "qris",
    kind: "qris",
    label: "QRIS Instan",
    shortLabel: "QRIS",
    bankCode: "QRIS",
    description: "Pindai via m-banking atau e-wallet (GoPay, OVO, DANA, ShopeePay, LinkAja)",
  },
  {
    id: "va_bca",
    kind: "va",
    label: "BCA Virtual Account",
    shortLabel: "BCA VA",
    bankCode: "BCA",
    description: "Transfer lewat myBCA, BCA mobile, KlikBCA, atau ATM BCA",
  },
  {
    id: "va_bni",
    kind: "va",
    label: "BNI Virtual Account",
    shortLabel: "BNI VA",
    bankCode: "BNI",
    description: "Transfer lewat wondr / BNI Mobile Banking, ATM, atau Internet Banking",
  },
  {
    id: "va_bri",
    kind: "va",
    label: "BRI Virtual Account",
    shortLabel: "BRI VA",
    bankCode: "BRI",
    description: "Transfer lewat BRImo (BRIVA), ATM BRI, atau Internet Banking",
  },
  {
    id: "va_mandiri",
    kind: "va",
    label: "Mandiri Virtual Account",
    shortLabel: "Mandiri VA",
    bankCode: "MANDIRI",
    description: "Transfer lewat Livin' by Mandiri, ATM Mandiri, atau MCM",
  },
  {
    id: "va_permata",
    kind: "va",
    label: "Permata Virtual Account",
    shortLabel: "Permata VA",
    bankCode: "PERMATA",
    description: "Transfer lewat PermataME, PermataNet, atau jaringan ATM Bersama/Prima",
  },
] as const;

export function getPaymentChannelOption(channel?: string | null): PaymentChannelOption | undefined {
  if (!channel) return undefined;
  const normalized = channel.trim().toLowerCase();
  return PAYMENT_CHANNELS.find((opt) => opt.id === normalized);
}

export function isPaymentChannel(value: string): value is PaymentChannel {
  return PAYMENT_CHANNELS.some((opt) => opt.id === value);
}

export const PAYMENT_STATUS_BADGE: Record<
  PaymentTransactionStatus,
  { label: string; className: string }
> = {
  pending: {
    label: "Menunggu Pembayaran",
    className: "border-[#FDBA74] bg-[#FFF3EB] text-[#9A3412]",
  },
  paid: {
    label: "Lunas",
    className: "border-[#B8D8C5] bg-[#EEF6F1] text-[#1E5631]",
  },
  expired: {
    label: "Kedaluwarsa",
    className: "border-[#D6CBB9] bg-[#F4EDE2] text-[#57534E]",
  },
  failed: {
    label: "Gagal",
    className: "border-rose-200 bg-rose-50 text-rose-800",
  },
  refunded: {
    label: "Dikembalikan",
    className: "border-stone-300 bg-stone-100 text-stone-700",
  },
};

export function sanitizeCheckoutUrl(raw?: string | null): string | null {
  if (!raw) return null;
  const trimmed = raw.trim();
  if (!trimmed) return null;
  try {
    const parsed = new URL(trimmed);
    if (parsed.protocol === "https:" || parsed.protocol === "http:") {
      return parsed.toString();
    }
    return null;
  } catch {
    return null;
  }
}

export function formatCountdown(remainingMs: number): string {
  const totalSec = Math.max(0, Math.floor(remainingMs / 1000));
  const hrs = Math.floor(totalSec / 3600);
  const mins = Math.floor((totalSec % 3600) / 60);
  const secs = totalSec % 60;
  const pad = (n: number) => String(n).padStart(2, "0");
  if (hrs > 0) {
    return `${pad(hrs)}:${pad(mins)}:${pad(secs)}`;
  }
  return `${pad(mins)}:${pad(secs)}`;
}

export function formatVaDisplay(vaNumber: string): string {
  const compact = vaNumber.replace(/\s+/g, "");
  if (compact.length <= 4) return compact;
  return compact.replace(/(.{4})(?=.)/g, "$1 ");
}

export function formatPaymentApiError(error: unknown, fallback: string): string {
  const status = (error as { response?: { status?: number } } | undefined)?.response?.status;
  const raw = getErrorMessage(error, fallback);
  const lower = raw.toLowerCase();

  if (status === 409) {
    if (lower.includes("paid")) {
      return "Tagihan ini sudah berstatus Lunas.";
    }
    if (lower.includes("void")) {
      return "Tagihan yang sudah dibatalkan tidak dapat dibayar.";
    }
    return "Tagihan tidak dapat diproses pada status saat ini.";
  }
  if (status === 503) {
    return "Layanan gateway pembayaran belum aktif atau sedang gangguan. Silakan coba lagi atau hubungi pengelola.";
  }
  if (status === 502) {
    return "Penyedia pembayaran gagal membuat transaksi. Coba pilih metode lain atau ulangi beberapa saat lagi.";
  }
  if (status === 403) {
    if (lower.includes("mock")) {
      return "Mode pembayaran simulasi tidak diizinkan pada lingkungan produksi.";
    }
    return "Akun Anda tidak memiliki izin untuk melakukan pembayaran lisensi.";
  }
  if (status === 422) {
    if (lower.includes("payment_channel") || lower.includes("channel")) {
      return "Metode pembayaran yang dipilih tidak didukung.";
    }
    if (lower.includes("inactive")) {
      return "Paket langganan yang dipilih sedang tidak aktif.";
    }
    if (lower.includes("years")) {
      return "Durasi perpanjangan tidak valid.";
    }
  }
  if (status === 404) {
    return "Tagihan atau sekolah tidak ditemukan.";
  }
  return raw;
}
