"use client";

import { CheckCircle2, ClipboardList, Loader2, RotateCcw, LockKeyhole } from "lucide-react";
import type { ReactNode } from "react";

export function GradeTableContainer({ children, className = "" }: { children: ReactNode; className?: string }) {
  return (
    <div
      data-testid="grade-table-scroll"
      className={`max-h-[calc(100vh-13rem)] min-h-[240px] overflow-auto overscroll-contain rounded-2xl bg-white shadow-xs ring-1 ring-[#E7DFD3] ${className}`}
    >
      {children}
    </div>
  );
}

export type AutosaveState = "idle" | "saving" | "saved" | "error" | "locked";

export function AutosaveStatus({
  status,
  onRetry,
  onReload,
  showText = false,
}: {
  status: AutosaveState;
  onRetry?: () => void;
  onReload?: () => void;
  showText?: boolean;
}) {
  const iconSize = "size-3.5 shrink-0";
  return (
    <span
      data-status={status}
      aria-live="polite"
      className={`inline-flex items-center gap-1 rounded-full px-1.5 py-0.5 text-[10px] font-bold transition duration-150 ${
        status === "saved" ? "text-emerald-700" :
        status === "saving" ? "text-[#C2410C]" :
        status === "error" ? "bg-rose-50 text-rose-700 ring-1 ring-rose-200" :
        status === "locked" ? "bg-amber-50 text-amber-800 ring-1 ring-amber-200" :
        "text-slate-400"
      }`}
    >
      {status === "saving" ? <Loader2 className={`${iconSize} animate-spin`} aria-hidden="true" /> : null}
      {status === "saved" ? <CheckCircle2 className={iconSize} aria-hidden="true" /> : null}
      {status === "error" ? (
        <button type="button" onClick={onRetry} className="inline-flex items-center gap-1" aria-label="Coba lagi menyimpan nilai">
          <RotateCcw className={iconSize} aria-hidden="true" /> {showText ? "Gagal — Coba Lagi" : "Coba Lagi"}
        </button>
      ) : null}
      {status === "locked" ? (
        <button type="button" onClick={onReload} className="inline-flex items-center gap-1" aria-label="Muat ulang data yang terkunci">
          <LockKeyhole className={iconSize} aria-hidden="true" /> {showText ? "Terkunci (423) — Muat ulang" : "Terkunci"}
        </button>
      ) : null}
      {showText && status === "saving" ? "Menyimpan..." : null}
      {showText && status === "saved" ? "Tersimpan" : null}
    </span>
  );
}

export function GradeTableSkeleton({ rows = 5, columns = 3 }: { rows?: number; columns?: number }) {
  return (
    <table className="w-full min-w-[720px] text-left text-sm" aria-busy="true">
      <thead>
        <tr className="bg-[#F4EDE2]/95">
          {Array.from({ length: columns }, (_, col) => (
            <th key={`head-${col}`} className="border-b border-[#E7DFD3] px-3.5 py-3">
              <span className="block h-3 w-24 animate-pulse rounded bg-[#E7DFD3]" />
            </th>
          ))}
        </tr>
      </thead>
      <tbody>
        {Array.from({ length: rows }, (_, row) => (
          <tr key={`skeleton-${row}`} className="odd:bg-white even:bg-[#FAF7F2]/50">
            {Array.from({ length: columns }, (_, col) => (
              <td key={`cell-${row}-${col}`} className="border-b border-[#F4EDE2] px-3.5 py-3">
                <span className="block h-4 w-full max-w-[180px] animate-pulse rounded bg-[#F4EDE2]" />
              </td>
            ))}
          </tr>
        ))}
      </tbody>
    </table>
  );
}

export function GradeEmptyState({
  title,
  description,
  actionLabel,
  onAction,
}: {
  title: string;
  description: string;
  actionLabel?: string;
  onAction?: () => void;
}) {
  return (
    <div className="flex min-h-64 flex-col items-center justify-center gap-3 px-6 py-12 text-center">
      <div className="flex size-14 items-center justify-center rounded-2xl bg-indigo-50 text-indigo-600 ring-1 ring-indigo-100">
        <ClipboardList className="size-7" aria-hidden="true" />
      </div>
      <div>
        <h3 className="text-base font-bold text-slate-900">{title}</h3>
        <p className="mx-auto mt-1 max-w-sm text-sm leading-relaxed text-slate-500">{description}</p>
      </div>
      {actionLabel && onAction ? (
        <button
          type="button"
          onClick={onAction}
          className="inline-flex min-h-11 items-center gap-2 rounded-xl bg-indigo-600 px-4 py-2 text-sm font-bold text-white shadow-xs transition duration-150 hover:bg-indigo-700"
        >
          {actionLabel}
        </button>
      ) : null}
    </div>
  );
}
