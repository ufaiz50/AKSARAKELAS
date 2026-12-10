"use client";

import React, { useMemo, useState } from "react";
import { Copy, Info, Layers, Loader2, RefreshCw, School } from "lucide-react";
import { Modal } from "@/components/ui/modal";
import { FieldError, FormField, getErrorMessage } from "@/components/ui/form-field";
import { FilterableSelect } from "@/components/ui/filterable-select";
import type { EntityId } from "@/types/api";
import { getEntityId } from "@/types/api";
import type { ClassItem } from "@/types/class";

export const MAX_ASSESSMENT_GROUP_NAME_LENGTH = 100;
const COPY_NAME_SUFFIX = " (Salinan)";

export type CopySourceAssessmentGroup = {
  id?: EntityId;
  uuid?: EntityId;
  name: string;
  class_id: string;
  school_id?: string | null;
  subjects?: Array<{
    id?: EntityId;
    book_id?: EntityId;
    book?: {
      id?: EntityId;
      title?: string | null;
      parent_id?: string | null;
    } | null;
  } | null>;
};

export type CopyAssessmentGroupPayload = {
  name: string;
  class_id: string;
};

export type CopiedAssessmentGroupSubject = {
  id: EntityId;
  assessment_group_id?: EntityId;
  book_id: EntityId;
  book?: {
    id?: EntityId;
    title?: string | null;
    code?: string | null;
    order_no?: number | null;
  } | null;
};

export type CopyAssessmentGroupResponse = {
  data: {
    id: EntityId;
    school_id?: string | null;
    class_id: string;
    name: string;
    created_at?: string;
    updated_at?: string;
    subjects?: CopiedAssessmentGroupSubject[];
  };
};

type ApiErrorShape = {
  response?: {
    status?: number;
    data?: {
      error?: string;
      message?: string;
    };
  };
};

export function countCodePoints(text: string): number {
  return Array.from(text).length;
}

export function buildDefaultCopyName(sourceName: string): string {
  const trimmed = sourceName.trim();
  const suffixLen = countCodePoints(COPY_NAME_SUFFIX);
  if (countCodePoints(trimmed) + suffixLen <= MAX_ASSESSMENT_GROUP_NAME_LENGTH) {
    return `${trimmed}${COPY_NAME_SUFFIX}`;
  }
  const maxBaseLen = Math.max(0, MAX_ASSESSMENT_GROUP_NAME_LENGTH - suffixLen);
  const base = Array.from(trimmed).slice(0, maxBaseLen).join("").trimEnd();
  return `${base}${COPY_NAME_SUFFIX}`;
}

export function getCopyGroupErrorMessage(error: unknown): string {
  const response = (error as ApiErrorShape | undefined)?.response;
  const status = response?.status;
  const serverMessage = response?.data?.message?.trim();
  const serverError = response?.data?.error?.trim();
  const normalized = (serverError || serverMessage || "").toLowerCase();

  if (status === 402 || normalized === "subscription_expired") {
    return getErrorMessage(
      error,
      "Masa aktif langganan sekolah telah berakhir. Aplikasi dalam mode baca-saja.",
    );
  }

  if (status === 409) {
    if (normalized === "group name already exists in this class") {
      return "Nama kelompok penilaian sudah digunakan di kelas tujuan. Gunakan nama lain.";
    }
    return serverMessage || serverError || "Nama kelompok penilaian sudah digunakan di kelas tujuan.";
  }

  if (status === 403) {
    if (normalized === "target class belongs to a different school") {
      return "Kelas tujuan berasal dari sekolah lain. Kelompok penilaian hanya dapat disalin ke kelas dalam sekolah yang sama.";
    }
    if (normalized === "cannot copy subjects outside the source school") {
      return "Sebagian TP pada kelompok sumber berasal dari sekolah lain sehingga tidak dapat disalin.";
    }
    if (normalized.includes("outside your school") || normalized.includes("no school context")) {
      return "Anda tidak memiliki izin untuk menyalin kelompok penilaian dari sekolah ini.";
    }
    return serverMessage || "Anda tidak memiliki izin untuk menyalin kelompok penilaian (khusus Admin Sekolah).";
  }

  if (status === 404) {
    if (normalized === "target class not found") {
      return "Kelas tujuan tidak ditemukan. Muat ulang daftar kelas lalu coba lagi.";
    }
    if (normalized === "assessment group not found") {
      return "Kelompok penilaian sumber tidak ditemukan atau sudah dihapus.";
    }
    return serverMessage || "Kelompok penilaian sumber atau kelas tujuan tidak ditemukan.";
  }

  if (status === 400) {
    if (normalized === "name is required") {
      return "Nama kelompok penilaian wajib diisi.";
    }
    if (normalized === "name must be at most 100 characters") {
      return "Nama kelompok penilaian maksimal 100 karakter.";
    }
    if (normalized === "class_id is required") {
      return "Kelas tujuan wajib dipilih.";
    }
    return serverMessage || serverError || "Data tidak valid. Periksa kembali kelas tujuan dan nama kelompok.";
  }

  if (status === 401) {
    return "Sesi Anda telah berakhir. Silakan masuk kembali.";
  }

  if (status && status >= 500) {
    return "Terjadi kesalahan pada server saat menyalin kelompok penilaian. Silakan coba lagi.";
  }

  return getErrorMessage(error, "Gagal menyalin kelompok penilaian. Periksa koneksi lalu coba lagi.");
}

type CopyAssessmentGroupModalProps = {
  sourceGroup: CopySourceAssessmentGroup | null;
  currentClassId: string;
  classes: ClassItem[];
  classesLoading: boolean;
  classesError: boolean;
  onRetryClasses: () => void;
  isPending: boolean;
  serverError: string | null;
  onClearServerError: () => void;
  onClose: () => void;
  onSubmit: (payload: CopyAssessmentGroupPayload) => void;
};

export function CopyAssessmentGroupModal({
  sourceGroup,
  currentClassId,
  classes,
  classesLoading,
  classesError,
  onRetryClasses,
  isPending,
  serverError,
  onClearServerError,
  onClose,
  onSubmit,
}: CopyAssessmentGroupModalProps) {
  const handleClose = () => {
    if (isPending) return;
    onClose();
  };

  return (
    <Modal
      open={Boolean(sourceGroup)}
      title="Salin Kelompok Penilaian"
      onClose={handleClose}
    >
      {sourceGroup ? (
        <CopyAssessmentGroupForm
          key={String(getEntityId(sourceGroup))}
          sourceGroup={sourceGroup}
          currentClassId={currentClassId}
          classes={classes}
          classesLoading={classesLoading}
          classesError={classesError}
          onRetryClasses={onRetryClasses}
          isPending={isPending}
          serverError={serverError}
          onClearServerError={onClearServerError}
          onClose={handleClose}
          onSubmit={onSubmit}
        />
      ) : null}
    </Modal>
  );
}

type CopyAssessmentGroupFormProps = Omit<CopyAssessmentGroupModalProps, "sourceGroup"> & {
  sourceGroup: CopySourceAssessmentGroup;
};

function CopyAssessmentGroupForm({
  sourceGroup,
  currentClassId,
  classes,
  classesLoading,
  classesError,
  onRetryClasses,
  isPending,
  serverError,
  onClearServerError,
  onClose,
  onSubmit,
}: CopyAssessmentGroupFormProps) {
  const [targetClassId, setTargetClassId] = useState("");
  const [groupName, setGroupName] = useState(() => buildDefaultCopyName(sourceGroup.name));
  const [validationError, setValidationError] = useState<string | null>(null);

  const sourceSubjects = useMemo(
    () => (sourceGroup.subjects ?? []).filter((item): item is NonNullable<typeof item> => Boolean(item)),
    [sourceGroup.subjects],
  );
  const sourceParentCount = useMemo(
    () => sourceSubjects.filter((item) => Boolean(item.book && !item.book.parent_id)).length,
    [sourceSubjects],
  );

  const classOptions = useMemo(
    () =>
      classes.map((cls) => {
        const clsId = String(getEntityId(cls));
        const levelSuffix = cls.level ? ` (${cls.level})` : "";
        const currentTag = clsId === currentClassId ? " — Kelas saat ini" : "";
        return {
          value: clsId,
          label: `${cls.name}${levelSuffix}${currentTag}`,
        };
      }),
    [classes, currentClassId],
  );

  const activeError = validationError ?? serverError;
  const trimmedName = groupName.trim();
  const nameLength = countCodePoints(trimmedName);

  const handleSubmit = (event: React.FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (isPending) return;

    if (!targetClassId) {
      setValidationError("Kelas tujuan wajib dipilih.");
      return;
    }
    if (!trimmedName) {
      setValidationError("Nama kelompok penilaian wajib diisi.");
      return;
    }
    if (nameLength > MAX_ASSESSMENT_GROUP_NAME_LENGTH) {
      setValidationError(`Nama kelompok penilaian maksimal ${MAX_ASSESSMENT_GROUP_NAME_LENGTH} karakter.`);
      return;
    }

    setValidationError(null);
    onSubmit({
      name: trimmedName,
      class_id: targetClassId,
    });
  };

  return (
    <form onSubmit={handleSubmit} className="grid grid-cols-1 gap-4" noValidate>
      {/* Info ringkasan sumber & penegasan hanya menyalin struktur */}
      <div className="rounded-xl border border-sky-200/80 bg-sky-50/70 px-3.5 py-3 text-xs leading-relaxed text-slate-700">
        <div className="flex items-start gap-2.5">
          <Info className="mt-0.5 size-4 shrink-0 text-sky-600" aria-hidden="true" />
          <div className="space-y-1">
            <div className="flex flex-wrap items-center gap-2">
              <span className="font-semibold text-slate-900">
                Sumber: {sourceGroup.name}
              </span>
              <span className="inline-flex items-center rounded-full bg-white px-2 py-0.5 text-[11px] font-medium text-sky-700 ring-1 ring-sky-200">
                {sourceParentCount} mapel · {sourceSubjects.length} TP
              </span>
            </div>
            <p className="text-slate-600">
              Menyalin <strong>struktur kelompok &amp; daftar TP saja</strong>, bukan nilai siswa.
            </p>
            {sourceSubjects.length === 0 ? (
              <p className="text-amber-700">
                Kelompok sumber belum memiliki TP; kelompok salinan akan dibuat tanpa TP.
              </p>
            ) : null}
          </div>
        </div>
      </div>

      <FieldError
        id="copy-assessment-group-error"
        message={activeError}
        onReload={() => window.location.reload()}
      />

      <FormField
        label="Kelas Tujuan"
        required
        icon={School}
        help={
          classesLoading
            ? "Memuat daftar kelas..."
            : "Pilih kelas di sekolah yang sama sebagai tujuan salinan."
        }
      >
        <FilterableSelect
          placeholder={classesLoading ? "Memuat kelas..." : "Pilih kelas tujuan"}
          filterPlaceholder="Cari nama kelas..."
          value={targetClassId}
          onChange={(value) => {
            setTargetClassId(value);
            setValidationError(null);
            if (serverError) onClearServerError();
          }}
          options={classOptions}
          disabled={isPending || classesLoading || classesError}
          required
        />
      </FormField>

      {classesError ? (
        <div
          role="alert"
          className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-rose-200 bg-rose-50 px-3 py-2 text-xs text-rose-700"
        >
          <span>Gagal memuat daftar kelas tujuan.</span>
          <button
            type="button"
            onClick={onRetryClasses}
            disabled={classesLoading}
            className="inline-flex min-h-9 items-center gap-1.5 rounded-lg bg-white px-2.5 py-1 text-xs font-semibold text-rose-700 ring-1 ring-rose-200 transition hover:bg-rose-100 disabled:opacity-50"
          >
            <RefreshCw className="size-3.5" aria-hidden="true" />
            Muat ulang
          </button>
        </div>
      ) : null}

      {!classesLoading && !classesError && classOptions.length === 0 ? (
        <p className="rounded-xl border border-amber-200 bg-amber-50 px-3 py-2 text-xs text-amber-800">
          Belum ada daftar kelas tujuan yang tersedia di sekolah ini.
        </p>
      ) : null}

      <FormField
        label="Nama Kelompok Baru"
        required
        icon={Layers}
        help={`Maksimal ${MAX_ASSESSMENT_GROUP_NAME_LENGTH} karakter (${nameLength}/${MAX_ASSESSMENT_GROUP_NAME_LENGTH}).`}
      >
        <input
          type="text"
          required
          maxLength={MAX_ASSESSMENT_GROUP_NAME_LENGTH}
          disabled={isPending}
          placeholder="Contoh: Penilaian Kelas B-2"
          className="min-h-11 w-full rounded-xl border border-slate-200 px-3 py-2.5 text-sm text-slate-900 outline-none transition duration-150 focus:border-indigo-500 focus:ring-2 focus:ring-indigo-100 disabled:bg-slate-100 disabled:text-slate-500"
          value={groupName}
          onChange={(event) => {
            setGroupName(event.target.value);
            setValidationError(null);
            if (serverError) onClearServerError();
          }}
        />
      </FormField>

      <div className="modal-footer flex justify-end gap-2 pt-2">
        <button
          type="button"
          onClick={onClose}
          disabled={isPending}
          className="min-h-11 rounded-xl border border-slate-200 px-4 py-2 text-sm font-medium text-slate-700 transition duration-150 hover:bg-slate-50 disabled:cursor-not-allowed disabled:opacity-50"
        >
          Batal
        </button>
        <button
          type="submit"
          disabled={isPending || classesLoading || classesError || classOptions.length === 0}
          className="inline-flex min-h-11 items-center justify-center gap-2 rounded-xl bg-emerald-600 px-4 py-2 text-sm font-medium text-white transition duration-150 hover:bg-emerald-700 disabled:cursor-not-allowed disabled:opacity-50"
        >
          {isPending ? (
            <>
              <Loader2 className="size-4 animate-spin" aria-hidden="true" />
              Menyalin...
            </>
          ) : (
            <>
              <Copy className="size-4" aria-hidden="true" />
              Salin Kelompok
            </>
          )}
        </button>
      </div>
    </form>
  );
}
