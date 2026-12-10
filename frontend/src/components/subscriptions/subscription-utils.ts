import { getErrorMessage } from "@/components/ui/form-field";
import type { SubscriptionInvoiceStatus, SubscriptionStatus } from "@/types/subscription";

const ID_MONTHS_SHORT = ["Jan", "Feb", "Mar", "Apr", "Mei", "Jun", "Jul", "Agt", "Sep", "Okt", "Nov", "Des"] as const;
const GRACE_PERIOD_MS = 30 * 24 * 60 * 60 * 1000;

export const SUBSCRIPTION_BADGE: Record<SubscriptionStatus, { label: string; className: string }> = {
  active: { label: "Aktif", className: "bg-emerald-50 text-emerald-700 ring-1 ring-emerald-200" },
  trial: { label: "Uji Coba", className: "bg-sky-50 text-sky-700 ring-1 ring-sky-200" },
  grace: { label: "Masa Tenggang", className: "bg-amber-50 text-amber-800 ring-1 ring-amber-200" },
  expired: { label: "Kedaluwarsa", className: "bg-rose-50 text-rose-700 ring-1 ring-rose-200" },
};

export const INVOICE_STATUS_BADGE: Record<SubscriptionInvoiceStatus, { label: string; className: string }> = {
  unpaid: { label: "Belum Lunas", className: "bg-amber-50 text-amber-800 ring-1 ring-amber-200" },
  paid: { label: "Lunas", className: "bg-emerald-50 text-emerald-700 ring-1 ring-emerald-200" },
  void: { label: "Dibatalkan", className: "bg-slate-100 text-slate-600 ring-1 ring-slate-200" },
};

export const PAYMENT_METHOD_OPTIONS = [
  "Transfer Bank",
  "QRIS",
  "Tunai",
  "Dana BOP PAUD",
] as const;

export function getJakartaDateParts(iso?: string | null): { year: number; month: number; day: number } | null {
  if (!iso) return null;
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return null;
  const parts = new Intl.DateTimeFormat("en-US", {
    timeZone: "Asia/Jakarta",
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
  }).formatToParts(date);
  const year = Number(parts.find((p) => p.type === "year")?.value);
  const month = Number(parts.find((p) => p.type === "month")?.value);
  const day = Number(parts.find((p) => p.type === "day")?.value);
  if (!year || !month || !day) return null;
  return { year, month, day };
}

export function formatSubscriptionDate(iso?: string | null): string {
  const parts = getJakartaDateParts(iso);
  if (!parts) return "-";
  return `${parts.day} ${ID_MONTHS_SHORT[parts.month - 1]} ${parts.year}`;
}

export function formatSubscriptionDateTime(iso?: string | null): string {
  if (!iso) return "-";
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return "-";
  const parts = getJakartaDateParts(iso);
  if (!parts) return "-";
  const timeParts = new Intl.DateTimeFormat("en-GB", {
    timeZone: "Asia/Jakarta",
    hour: "2-digit",
    minute: "2-digit",
    hour12: false,
  }).format(date);
  return `${parts.day} ${ID_MONTHS_SHORT[parts.month - 1]} ${parts.year}, ${timeParts} WIB`;
}

export function toDateInputValue(iso?: string | null): string {
  const parts = getJakartaDateParts(iso);
  if (!parts) return "";
  return `${parts.year}-${String(parts.month).padStart(2, "0")}-${String(parts.day).padStart(2, "0")}`;
}

export function computeEffectiveGraceUntilIso(
  expiresAt?: string | null,
  graceUntil?: string | null
): string | null {
  if (graceUntil) {
    const parsedGrace = new Date(graceUntil);
    if (!Number.isNaN(parsedGrace.getTime())) {
      return graceUntil;
    }
  }
  if (expiresAt) {
    const parsedExp = new Date(expiresAt);
    if (!Number.isNaN(parsedExp.getTime())) {
      return new Date(parsedExp.getTime() + GRACE_PERIOD_MS).toISOString();
    }
  }
  return null;
}

export function getEffectiveSubscriptionStatus(
  status?: SubscriptionStatus,
  expiresAt?: string | null,
  graceUntil?: string | null
): SubscriptionStatus {
  if (status === "expired") return "expired";
  if (expiresAt) {
    const expMs = new Date(expiresAt).getTime();
    if (!Number.isNaN(expMs)) {
      const nowMs = Date.now();
      if (nowMs <= expMs) {
        return status ?? "active";
      }
      const effectiveGraceIso = computeEffectiveGraceUntilIso(expiresAt, graceUntil);
      const graceMs = effectiveGraceIso ? new Date(effectiveGraceIso).getTime() : Number.NaN;
      if (!Number.isNaN(graceMs) && nowMs <= graceMs) {
        return "grace";
      }
      return "expired";
    }
  }
  return status ?? "active";
}

export function formatRupiah(amount: number): string {
  if (!Number.isFinite(amount)) return "Rp 0";
  const rounded = Math.max(0, Math.round(amount));
  const formatted = new Intl.NumberFormat("id-ID").format(rounded);
  return `Rp ${formatted}`;
}

export function getHttpStatus(error: unknown): number | undefined {
  return (error as { response?: { status?: number } } | undefined)?.response?.status;
}

export function formatPlanApiError(error: unknown, fallback: string): string {
  const status = getHttpStatus(error);
  const raw = getErrorMessage(error, fallback);
  const lower = raw.toLowerCase();
  if (status === 409 || lower.includes("already exists") || lower.includes("duplicate")) {
    return "Kode paket sudah digunakan. Gunakan kode paket lain.";
  }
  if (status === 422) {
    if (lower.includes("price_idr")) {
      return "Harga paket harus lebih besar dari Rp 0.";
    }
    if (lower.includes("duration_years")) {
      return "Durasi paket minimal 1 tahun.";
    }
    if (lower.includes("code")) {
      return `Kode paket tidak valid: ${raw}`;
    }
    if (lower.includes("name")) {
      return `Nama paket tidak valid: ${raw}`;
    }
  }
  return raw;
}

export function formatInvoiceApiError(error: unknown, fallback: string): string {
  const status = getHttpStatus(error);
  const raw = getErrorMessage(error, fallback);
  const lower = raw.toLowerCase();
  if (status === 409) {
    if (lower.includes("already paid")) return "Invoice ini sudah berstatus Lunas.";
    if (lower.includes("void invoice as paid")) return "Invoice yang sudah dibatalkan tidak dapat ditandai Lunas.";
    if (lower.includes("already void")) return "Invoice ini sudah dibatalkan sebelumnya.";
    if (lower.includes("void a paid invoice")) return "Invoice yang sudah Lunas tidak dapat dibatalkan.";
  }
  if (lower.includes("reason is required")) {
    return "Alasan pembatalan wajib diisi.";
  }
  return raw;
}

export async function extractBlobErrorMessage(error: unknown, fallback: string): Promise<string> {
  const response = (error as { response?: { data?: unknown; status?: number } } | undefined)?.response;
  if (response?.data instanceof Blob) {
    try {
      const text = await response.data.text();
      const parsed = JSON.parse(text) as { message?: string; error?: string };
      if (parsed.message) return parsed.message;
      if (parsed.error) return parsed.error;
    } catch {
      // fall through to getErrorMessage
    }
  }
  return getErrorMessage(error, fallback);
}
