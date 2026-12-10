"use client";

import { cloneElement, useId, type ComponentType, type ReactElement, type ReactNode } from "react";

type ControlProps = {
  id?: string;
  "aria-invalid"?: boolean;
  "aria-describedby"?: string;
};

type FormFieldProps = {
  label: string;
  children: ReactElement<Record<string, unknown>>;
  help?: string;
  error?: string | null;
  required?: boolean;
  icon?: ComponentType<{ className?: string }>;
  className?: string;
  labelClassName?: string;
};

export function FormField({ label, children, help, error, required, icon: Icon, className = "", labelClassName = "" }: FormFieldProps) {
  const generatedId = useId().replace(/:/g, "");
  const id = typeof children.props.id === "string" && children.props.id ? children.props.id : `field-${generatedId}`;
  const helpId = `${id}-help`;
  const errorId = `${id}-error`;
  const describedBy = [help ? helpId : null, error ? errorId : null].filter(Boolean).join(" ") || undefined;

  const control = cloneElement(children as ReactElement<ControlProps>, {
    id,
    "aria-invalid": error ? true : undefined,
    "aria-describedby": describedBy,
  });

  return (
    <div className={`grid gap-1.5 text-sm ${className}`}>
      <label htmlFor={id} className={`inline-flex items-center gap-1.5 text-slate-700 ${labelClassName}`}>
        {Icon ? <Icon className="size-3.5 text-slate-500" /> : null}
        <span className="font-medium">{label}</span>
        <span aria-hidden="true" className={`rounded-full px-2 py-0.5 text-[10px] font-semibold ${required ? "bg-rose-100 text-rose-700" : "bg-slate-100 text-slate-500"}`}>
          {required ? "Wajib" : "Opsional"}
        </span>
      </label>
      {control}
      {help ? <p id={helpId} className="text-xs leading-snug text-slate-500">{help}</p> : null}
      {error ? <FieldError id={errorId} message={error} /> : null}
    </div>
  );
}

export function FieldError({ id, message, onReload }: { id?: string; message?: string | null; onReload?: () => void }) {
  if (!message) return null;
  const locked = /dikunci|terkunci/i.test(message);
  return (
    <div id={id} role="alert" className="flex flex-wrap items-center gap-2 rounded-lg bg-rose-50 px-2.5 py-1.5 text-xs font-medium text-rose-700 ring-1 ring-rose-200">
      <span>{message}</span>
      {locked && onReload ? (
        <button type="button" onClick={onReload} className="min-h-11 rounded-lg bg-white px-3 text-xs font-bold text-rose-700 ring-1 ring-rose-200 transition duration-150 hover:bg-rose-100">
          Muat ulang
        </button>
      ) : null}
    </div>
  );
}

export function getErrorMessage(error: unknown, fallback: string): string {
  const err = error as {
    code?: string;
    message?: string;
    response?: { status?: number; data?: { error?: string; message?: string } };
  } | undefined;
  const response = err?.response;
  if (response?.status === 402 || response?.data?.error === "subscription_expired") {
    return response?.data?.message || "Masa aktif langganan sekolah telah berakhir.";
  }
  if (response?.status === 423) {
    return response?.data?.message || "Data sedang dikunci. Muat ulang halaman sebelum mengubahnya kembali.";
  }
  if (response?.status === 413) return "Ukuran berkas terlalu besar untuk diunggah.";
  if (response?.data?.message) return response.data.message;
  if (response?.data?.error) return response.data.error;
  if (err?.code === "ECONNABORTED" || (err?.message && err.message.toLowerCase().includes("timeout"))) {
    return "Koneksi ke server terlalu lama. Periksa internet lalu coba lagi.";
  }
  if (err?.code === "ERR_NETWORK") {
    return "Tidak dapat terhubung ke server. Periksa koneksi internet Anda.";
  }
  if (error instanceof Error && error.message && !error.message.startsWith("Request failed with status code")) {
    return error.message;
  }
  return fallback;
}

export function isLockedError(error: unknown): boolean {
  return (error as { response?: { status?: number } } | undefined)?.response?.status === 423;
}
