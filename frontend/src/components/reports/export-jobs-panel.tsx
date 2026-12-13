"use client";

import { useEffect, useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  AlertTriangle,
  Archive,
  CheckCircle2,
  Clock,
  Download,
  FileSpreadsheet,
  Loader2,
  RefreshCw,
  School,
  Users,
  X,
  XCircle,
} from "lucide-react";
import { api } from "@/lib/api/client";
import { auth, isSchoolOversightRole, normalizeRole } from "@/lib/auth";
import { useSchool } from "@/context/school-context";
import { useToast } from "@/components/ui/toast-provider";
import { getErrorMessage } from "@/components/ui/form-field";
import type { ReportPaperSize } from "@/types/eraport_v2";
import {
  isBackgroundJobActive,
  type BackgroundJob,
  type BackgroundJobEnvelope,
  type BackgroundJobsListResponse,
  type BackgroundJobStatus,
  type ExportLegerRequest,
  type ExportZipRequest,
  type ReportZipExportPayload,
  type ReportZipExportScope,
} from "@/types/jobs";

export interface ExportClassOption {
  id: string;
  name: string;
  level?: string;
  finalizedStudents?: number;
  totalStudents?: number;
}

interface ExportJobsPanelProps {
  open: boolean;
  onClose?: () => void;
  academicYear: string;
  semester: number;
  defaultPaper: ReportPaperSize;
  classes: readonly ExportClassOption[];
  selectedClassId?: string;
  onSelectedClassIdChange?: (classId: string) => void;
}

const JOB_POLL_INTERVAL_MS = 2_500;

function formatBytes(bytes?: number): string {
  if (typeof bytes !== "number" || !Number.isFinite(bytes) || bytes <= 0) return "";
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(2)} MB`;
}

function formatDateTimeShort(iso?: string | null): string {
  if (!iso) return "-";
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return "-";
  return new Intl.DateTimeFormat("id-ID", {
    day: "2-digit",
    month: "short",
    hour: "2-digit",
    minute: "2-digit",
  }).format(date);
}

function extractFilenameFromHeader(disposition: unknown): string | null {
  if (typeof disposition !== "string" || !disposition.trim()) return null;
  const utf8Match = /filename\*=UTF-8''([^;\r\n]+)/i.exec(disposition);
  if (utf8Match?.[1]) {
    try {
      const decoded = decodeURIComponent(utf8Match[1].trim().replace(/^["']|["']$/g, ""));
      const base = decoded.split(/[\\/]/).pop()?.trim();
      if (base) return base;
    } catch {
      // Fallback to plain filename="..."
    }
  }
  const plainMatch = /filename=(?:"([^"]+)"|([^;\r\n]+))/i.exec(disposition);
  const raw = (plainMatch?.[1] ?? plainMatch?.[2])?.trim();
  if (!raw) return null;
  const base = raw.split(/[\\/]/).pop()?.trim();
  return base || null;
}

async function extractBlobErrorMessage(error: unknown, fallback: string): Promise<string> {
  const errObj = error as { response?: { data?: unknown; status?: number } };
  const data = errObj?.response?.data;
  if (data instanceof Blob && data.type.includes("json")) {
    try {
      const text = await data.text();
      const parsed = JSON.parse(text) as { error?: string; message?: string };
      if (parsed.error) return parsed.error;
      if (parsed.message) return parsed.message;
    } catch {
      return fallback;
    }
  }
  return getErrorMessage(error, fallback);
}

function getStatusBadge(status: BackgroundJobStatus): {
  label: string;
  className: string;
} {
  switch (status) {
    case "queued":
      return {
        label: "Menunggu",
        className: "bg-[#FFF3EB] text-[#9A3412] ring-1 ring-[#FDBA74]",
      };
    case "running":
      return {
        label: "Memproses",
        className: "bg-amber-50 text-amber-900 ring-1 ring-amber-300",
      };
    case "completed":
      return {
        label: "Selesai",
        className: "bg-[#EEF5F0] text-[#2F5D3A] ring-1 ring-[#C6DFCD]",
      };
    case "failed":
      return {
        label: "Gagal",
        className: "bg-rose-50 text-[#BE123C] ring-1 ring-rose-200",
      };
    case "canceled":
      return {
        label: "Dibatalkan",
        className: "bg-[#F4EDE2] text-[#57534E] ring-1 ring-[#E7DFD3]",
      };
  }
}

export async function downloadAuthenticatedJobArtifact(
  job: BackgroundJob,
): Promise<string> {
  const mediaId = job.result_media_id?.trim();
  if (!mediaId) {
    throw new Error("Berkas hasil ekspor tidak tersedia.");
  }

  // Uses shared Axios `api` client which injects `Authorization: Bearer` + `X-API-Key`
  // and transparently refreshes expired JWT tokens without leaking private media URLs.
  const res = await api.get<Blob>(`/media/${encodeURIComponent(mediaId)}/stream`, {
    responseType: "blob",
    timeout: 120_000,
  });

  const fallbackExt = job.job_type === "leger_excel_export" ? "xlsx" : "zip";
  const fallbackName =
    job.result_meta?.file_name?.trim() ||
    `${job.job_type === "leger_excel_export" ? "leger_nilai" : "rapor_final"}_${job.id.slice(0, 8)}.${fallbackExt}`;
  const headerName = extractFilenameFromHeader(res.headers?.["content-disposition"]);
  const fileName = headerName || fallbackName;

  const contentType =
    res.headers?.["content-type"] ||
    res.data.type ||
    (job.job_type === "leger_excel_export"
      ? "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
      : "application/zip");

  const blob = res.data instanceof Blob ? res.data : new Blob([res.data], { type: contentType });
  const objectUrl = URL.createObjectURL(blob);
  try {
    const anchor = document.createElement("a");
    anchor.href = objectUrl;
    anchor.download = fileName;
    document.body.appendChild(anchor);
    anchor.click();
    anchor.remove();
  } finally {
    window.setTimeout(() => {
      URL.revokeObjectURL(objectUrl);
    }, 1500);
  }
  return fileName;
}

export function ExportJobsPanel({
  open,
  onClose,
  academicYear,
  semester,
  defaultPaper,
  classes,
  selectedClassId,
  onSelectedClassIdChange,
}: ExportJobsPanelProps) {
  const { selectedSchoolId } = useSchool();
  const { showToast } = useToast();
  const queryClient = useQueryClient();

  const claims = auth.getClaims();
  const role = normalizeRole(claims?.role);
  const isSuperAdmin = role === "super_admin";
  const canExportSchoolScope = isSchoolOversightRole(role);
  const canUseExports = canExportSchoolScope || role === "wali_kelas";

  const [zipScope, setZipScope] = useState<ReportZipExportScope>("class");
  const [paperSize, setPaperSize] = useState<ReportPaperSize>(defaultPaper);
  const [localClassId, setLocalClassId] = useState<string>(selectedClassId ?? "");
  const [inlineNotice, setInlineNotice] = useState<{
    tone: "warning" | "error";
    text: string;
  } | null>(null);
  const [downloadingJobId, setDownloadingJobId] = useState<string | null>(null);

  useEffect(() => {
    setPaperSize(defaultPaper);
  }, [defaultPaper]);

  useEffect(() => {
    if (selectedClassId) {
      setLocalClassId(selectedClassId);
    }
  }, [selectedClassId]);

  useEffect(() => {
    if (!canExportSchoolScope && zipScope === "school") {
      setZipScope("class");
    }
  }, [canExportSchoolScope, zipScope]);

  const effectiveClassId = useMemo(() => {
    if (localClassId && classes.some((c) => c.id === localClassId)) {
      return localClassId;
    }
    return classes[0]?.id ?? "";
  }, [localClassId, classes]);

  const activeClassOption = useMemo(
    () => classes.find((c) => c.id === effectiveClassId) ?? null,
    [classes, effectiveClassId],
  );

  const classNameById = useMemo(
    () => new Map(classes.map((c) => [c.id, c.name])),
    [classes],
  );

  const handleClassChange = (nextClassId: string) => {
    setLocalClassId(nextClassId);
    setInlineNotice(null);
    onSelectedClassIdChange?.(nextClassId);
  };

  const jobsQuery = useQuery({
    queryKey: ["background-export-jobs", selectedSchoolId ?? "", role ?? "", claims?.username ?? ""],
    enabled: open && canUseExports,
    retry: false,
    refetchInterval: (query) => {
      const list = query.state.data?.data ?? [];
      const hasActive = list.some((job) => isBackgroundJobActive(job.status));
      return hasActive ? JOB_POLL_INTERVAL_MS : false;
    },
    queryFn: async () => {
      const res = await api.get<BackgroundJobsListResponse>("/jobs", {
        params: {
          limit: 10,
          offset: 0,
          ...(isSuperAdmin && selectedSchoolId ? { school_id: selectedSchoolId } : {}),
        },
      });
      return res.data;
    },
  });

  const jobs = jobsQuery.data?.data ?? [];
  const activeJobCount = useMemo(
    () => jobs.filter((job) => isBackgroundJobActive(job.status)).length,
    [jobs],
  );

  const exportZipMutation = useMutation({
    mutationFn: async (input: { scope: ReportZipExportScope; classId?: string; paper: ReportPaperSize }) => {
      const payload: ExportZipRequest = {
        ...(isSuperAdmin && selectedSchoolId ? { school_id: selectedSchoolId } : {}),
        scope: input.scope,
        ...(input.scope === "class" && input.classId ? { class_id: input.classId } : {}),
        academic_year: academicYear,
        semester,
        paper: input.paper,
      };
      const res = await api.post<BackgroundJobEnvelope>(
        "/jobs/reports/export-zip",
        auth.stripSchoolId(payload as unknown as Record<string, unknown>),
      );
      return res.data.data;
    },
    onSuccess: (createdJob) => {
      setInlineNotice(null);
      queryClient.setQueryData<BackgroundJobsListResponse>(
        ["background-export-jobs", selectedSchoolId ?? "", role ?? "", claims?.username ?? ""],
        (prev) => {
          const existing = prev?.data ?? [];
          const deduped = [createdJob, ...existing.filter((j) => j.id !== createdJob.id)].slice(0, 10);
          return {
            data: deduped,
            meta: {
              offset: 0,
              limit: 10,
              total: (prev?.meta.total ?? existing.length) + 1,
              count: deduped.length,
            },
          };
        },
      );
      void queryClient.invalidateQueries({ queryKey: ["background-export-jobs"] });
      showToast("Antrean ekspor ZIP rapor final berhasil dibuat.", "success");
    },
    onError: (err: unknown) => {
      const status = (err as { response?: { status?: number } })?.response?.status;
      if (status === 422) {
        const msg = getErrorMessage(
          err,
          "Belum ada rapor terfinalisasi pada cakupan dan semester ini. Finalisasi rapor siswa terlebih dahulu.",
        );
        setInlineNotice({ tone: "warning", text: msg });
        showToast(msg, "error");
        return;
      }
      if (status === 402) {
        const msg = getErrorMessage(err, "Langganan sekolah sedang tidak aktif (mode baca-saja).");
        setInlineNotice({ tone: "error", text: msg });
        showToast(msg, "error");
        return;
      }
      const msg = getErrorMessage(err, "Gagal membuat antrean ekspor ZIP rapor.");
      setInlineNotice({ tone: "error", text: msg });
      showToast(msg, "error");
    },
  });

  const exportLegerMutation = useMutation({
    mutationFn: async (classId: string) => {
      const payload: ExportLegerRequest = {
        ...(isSuperAdmin && selectedSchoolId ? { school_id: selectedSchoolId } : {}),
        class_id: classId,
        academic_year: academicYear,
        semester,
      };
      const res = await api.post<BackgroundJobEnvelope>(
        "/jobs/gradebook/export-leger",
        auth.stripSchoolId(payload as unknown as Record<string, unknown>),
      );
      return res.data.data;
    },
    onSuccess: (createdJob) => {
      setInlineNotice(null);
      queryClient.setQueryData<BackgroundJobsListResponse>(
        ["background-export-jobs", selectedSchoolId ?? "", role ?? "", claims?.username ?? ""],
        (prev) => {
          const existing = prev?.data ?? [];
          const deduped = [createdJob, ...existing.filter((j) => j.id !== createdJob.id)].slice(0, 10);
          return {
            data: deduped,
            meta: {
              offset: 0,
              limit: 10,
              total: (prev?.meta.total ?? existing.length) + 1,
              count: deduped.length,
            },
          };
        },
      );
      void queryClient.invalidateQueries({ queryKey: ["background-export-jobs"] });
      showToast("Antrean ekspor Leger Nilai Excel (.xlsx) berhasil dibuat.", "success");
    },
    onError: (err: unknown) => {
      const status = (err as { response?: { status?: number } })?.response?.status;
      const fallback =
        status === 402
          ? "Langganan sekolah sedang tidak aktif (mode baca-saja)."
          : "Gagal membuat antrean ekspor Leger Excel.";
      const msg = getErrorMessage(err, fallback);
      setInlineNotice({ tone: "error", text: msg });
      showToast(msg, "error");
    },
  });

  const handleDownloadJob = async (job: BackgroundJob) => {
    if (!job.result_media_id || downloadingJobId) return;
    setDownloadingJobId(job.id);
    try {
      const fileName = await downloadAuthenticatedJobArtifact(job);
      showToast(`Berhasil mengunduh ${fileName}`, "success");
    } catch (error) {
      const msg = await extractBlobErrorMessage(error, "Gagal mengunduh berkas ekspor.");
      showToast(msg, "error");
    } finally {
      setDownloadingJobId(null);
    }
  };

  if (!open || !canUseExports) return null;

  const isZipDisabled =
    exportZipMutation.isPending ||
    !academicYear ||
    !semester ||
    (zipScope === "class" && !effectiveClassId);

  const isLegerDisabled =
    exportLegerMutation.isPending || !academicYear || !semester || !effectiveClassId;

  return (
    <section
      aria-label="Ekspor Massal Rapor dan Leger Nilai"
      className="overflow-hidden rounded-2xl border border-[#E7DFD3] bg-white shadow-xs"
    >
      {/* Panel Header */}
      <div className="flex flex-wrap items-center justify-between gap-3 border-b border-[#E7DFD3] bg-[#FAF7F2] px-4 py-3.5 sm:px-5">
        <div className="min-w-0">
          <div className="flex flex-wrap items-center gap-2">
            <h2 className="font-display text-base font-bold text-[#1C1917]">
              Ekspor Massal &amp; Antrean Berkas
            </h2>
            {activeJobCount > 0 && (
              <span className="inline-flex items-center gap-1.5 rounded-full bg-[#FFF3EB] px-2.5 py-0.5 font-mono text-[11px] font-bold text-[#9A3412] ring-1 ring-[#FDBA74] tabular-nums">
                <span className="size-1.5 animate-pulse rounded-full bg-[#C2410C]" />
                {activeJobCount} proses berjalan
              </span>
            )}
          </div>
          <p className="mt-0.5 text-xs text-[#57534E]">
            Arsip ZIP hanya memaketkan rapor berstatus <strong className="text-[#1C1917]">Final (SHA-256)</strong>. Berkas tersedia 24 jam via unduhan terautentikasi.
          </p>
        </div>

        <div className="flex items-center gap-2">
          <button
            type="button"
            disabled={jobsQuery.isFetching}
            onClick={() => {
              void jobsQuery.refetch();
            }}
            className="inline-flex min-h-9 items-center gap-1.5 rounded-xl border border-[#E7DFD3] bg-white px-3 py-1.5 text-xs font-semibold text-[#57534E] transition hover:border-[#D6CBB9] hover:text-[#1C1917] disabled:opacity-50"
          >
            <RefreshCw className={`size-3.5 ${jobsQuery.isFetching ? "animate-spin" : ""}`} />
            Segarkan
          </button>
          {onClose && (
            <button
              type="button"
              onClick={onClose}
              aria-label="Tutup panel ekspor massal"
              className="inline-flex size-9 items-center justify-center rounded-xl border border-[#E7DFD3] bg-white text-[#57534E] transition hover:bg-[#F4EDE2] hover:text-[#1C1917]"
            >
              <X className="size-4" />
            </button>
          )}
        </div>
      </div>

      <div className="space-y-5 p-4 sm:p-5">
        {inlineNotice && (
          <div
            role="alert"
            className={`flex items-start justify-between gap-3 rounded-xl border px-3.5 py-2.5 text-xs ${
              inlineNotice.tone === "warning"
                ? "border-[#FDBA74] bg-[#FFF3EB] text-[#9A3412]"
                : "border-rose-200 bg-rose-50 text-[#BE123C]"
            }`}
          >
            <div className="flex items-start gap-2">
              <AlertTriangle className="mt-0.5 size-4 shrink-0" />
              <span className="font-medium">{inlineNotice.text}</span>
            </div>
            <button
              type="button"
              onClick={() => setInlineNotice(null)}
              aria-label="Tutup pesan"
              className="shrink-0 opacity-70 transition hover:opacity-100"
            >
              <X className="size-3.5" />
            </button>
          </div>
        )}

        {/* Action Cards Grid */}
        <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
          {/* Card 1: Bulk ZIP Finalized Reports */}
          <div className="flex flex-col justify-between gap-4 rounded-2xl border border-[#E7DFD3] bg-[#FAF7F2]/60 p-4">
            <div className="space-y-3">
              <div className="flex items-start justify-between gap-2">
                <div className="flex items-center gap-2.5">
                  <span className="inline-flex size-9 shrink-0 items-center justify-center rounded-xl bg-[#FFF3EB] text-[#C2410C] ring-1 ring-[#FDBA74]">
                    <Archive className="size-4" />
                  </span>
                  <div>
                    <h3 className="text-sm font-bold text-[#1C1917]">Ekspor ZIP Rapor Final</h3>
                    <p className="text-xs text-[#57534E]">
                      Bundle PDF terverifikasi SHA-256 untuk TA{" "}
                      <span className="font-mono font-semibold text-[#1C1917] tabular-nums">{academicYear}</span> · Sem{" "}
                      <span className="font-mono font-semibold text-[#1C1917] tabular-nums">{semester}</span>
                    </p>
                  </div>
                </div>
              </div>

              <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-2">
                {/* Scope selector (School scope strictly for super_admin/admin/kepsek) */}
                <div>
                  <span className="mb-1 block text-[11px] font-bold uppercase tracking-wider text-[#57534E]">
                    Cakupan
                  </span>
                  {canExportSchoolScope ? (
                    <div
                      role="group"
                      aria-label="Cakupan ekspor ZIP rapor"
                      className="grid grid-cols-2 rounded-xl border border-[#E7DFD3] bg-white p-0.5"
                    >
                      <button
                        type="button"
                        aria-pressed={zipScope === "class"}
                        onClick={() => {
                          setZipScope("class");
                          setInlineNotice(null);
                        }}
                        className={`inline-flex items-center justify-center gap-1 rounded-lg px-2 py-1.5 text-xs font-semibold transition ${
                          zipScope === "class"
                            ? "bg-[#C2410C] text-white shadow-xs"
                            : "text-[#57534E] hover:text-[#1C1917]"
                        }`}
                      >
                        <Users className="size-3.5" />
                        Per Kelas
                      </button>
                      <button
                        type="button"
                        aria-pressed={zipScope === "school"}
                        onClick={() => {
                          setZipScope("school");
                          setInlineNotice(null);
                        }}
                        className={`inline-flex items-center justify-center gap-1 rounded-lg px-2 py-1.5 text-xs font-semibold transition ${
                          zipScope === "school"
                            ? "bg-[#C2410C] text-white shadow-xs"
                            : "text-[#57534E] hover:text-[#1C1917]"
                        }`}
                      >
                        <School className="size-3.5" />
                        Sekolah
                      </button>
                    </div>
                  ) : (
                    <div className="flex min-h-[36px] items-center gap-1.5 rounded-xl border border-[#E7DFD3] bg-white px-3 text-xs font-semibold text-[#1C1917]">
                      <Users className="size-3.5 text-[#C2410C]" />
                      Rombel Wali Kelas
                    </div>
                  )}
                </div>

                {/* Paper size toggle */}
                <div>
                  <span className="mb-1 block text-[11px] font-bold uppercase tracking-wider text-[#57534E]">
                    Ukuran Kertas
                  </span>
                  <div
                    role="group"
                    aria-label="Ukuran kertas ZIP rapor"
                    className="grid grid-cols-2 rounded-xl border border-[#E7DFD3] bg-white p-0.5"
                  >
                    <button
                      type="button"
                      aria-pressed={paperSize === "a4"}
                      onClick={() => setPaperSize("a4")}
                      className={`rounded-lg px-2 py-1.5 text-xs font-semibold transition ${
                        paperSize === "a4"
                          ? "bg-[#C2410C] text-white shadow-xs"
                          : "text-[#57534E] hover:text-[#1C1917]"
                      }`}
                    >
                      A4
                    </button>
                    <button
                      type="button"
                      aria-pressed={paperSize === "f4"}
                      onClick={() => setPaperSize("f4")}
                      className={`rounded-lg px-2 py-1.5 text-xs font-semibold transition ${
                        paperSize === "f4"
                          ? "bg-[#C2410C] text-white shadow-xs"
                          : "text-[#57534E] hover:text-[#1C1917]"
                      }`}
                    >
                      F4 / Folio
                    </button>
                  </div>
                </div>
              </div>

              {zipScope === "class" && (
                <div>
                  <label
                    htmlFor="export-zip-class-select"
                    className="mb-1 block text-[11px] font-bold uppercase tracking-wider text-[#57534E]"
                  >
                    Pilih Rombongan Belajar
                  </label>
                  <select
                    id="export-zip-class-select"
                    value={effectiveClassId}
                    onChange={(e) => handleClassChange(e.target.value)}
                    disabled={classes.length === 0}
                    className="w-full rounded-xl border border-[#E7DFD3] bg-white px-3 py-2 text-xs font-semibold text-[#1C1917] outline-none transition focus:border-[#C2410C] disabled:bg-[#F4EDE2] disabled:text-[#57534E]"
                  >
                    {classes.length === 0 ? (
                      <option value="">Belum ada kelas tersedia</option>
                    ) : (
                      classes.map((cls) => (
                        <option key={cls.id} value={cls.id}>
                          {cls.name}
                          {typeof cls.finalizedStudents === "number" && typeof cls.totalStudents === "number"
                            ? ` (${cls.finalizedStudents}/${cls.totalStudents} final)`
                            : ""}
                        </option>
                      ))
                    )}
                  </select>
                </div>
              )}
            </div>

            <div className="flex flex-wrap items-center justify-between gap-2 pt-1">
              <span className="text-[11px] text-[#57534E]">
                {zipScope === "school"
                  ? "Mengekspor seluruh rapor final lintas rombel."
                  : activeClassOption && typeof activeClassOption.finalizedStudents === "number"
                    ? `${activeClassOption.finalizedStudents} rapor final di ${activeClassOption.name}.`
                    : "Struktur folder otomatis per rombel & NIS."}
              </span>
              <button
                type="button"
                disabled={isZipDisabled}
                onClick={() =>
                  exportZipMutation.mutate({
                    scope: zipScope,
                    classId: zipScope === "class" ? effectiveClassId : undefined,
                    paper: paperSize,
                  })
                }
                className="inline-flex min-h-10 items-center gap-2 rounded-xl bg-[#C2410C] px-4 py-2 text-xs font-semibold text-white shadow-xs transition hover:bg-[#9A3412] disabled:cursor-not-allowed disabled:opacity-50"
              >
                {exportZipMutation.isPending ? (
                  <Loader2 className="size-3.5 animate-spin" />
                ) : (
                  <Archive className="size-3.5" />
                )}
                {zipScope === "school" ? "Ekspor ZIP Seluruh Sekolah" : "Ekspor ZIP Rapor Final"}
              </button>
            </div>
          </div>

          {/* Card 2: Leger Nilai Excel (.xlsx) */}
          <div className="flex flex-col justify-between gap-4 rounded-2xl border border-[#E7DFD3] bg-[#FAF7F2]/60 p-4">
            <div className="space-y-3">
              <div className="flex items-center gap-2.5">
                <span className="inline-flex size-9 shrink-0 items-center justify-center rounded-xl bg-[#FFF3EB] text-[#C2410C] ring-1 ring-[#FDBA74]">
                  <FileSpreadsheet className="size-4" />
                </span>
                <div>
                  <h3 className="text-sm font-bold text-[#1C1917]">Ekspor Leger Nilai Excel (.xlsx)</h3>
                  <p className="text-xs text-[#57534E]">
                    Rekap nilai akhir seluruh mapel, rata-rata, kehadiran &amp; status kenaikan per rombel.
                  </p>
                </div>
              </div>

              <div>
                <label
                  htmlFor="export-leger-class-select"
                  className="mb-1 block text-[11px] font-bold uppercase tracking-wider text-[#57534E]"
                >
                  Rombongan Belajar
                </label>
                <select
                  id="export-leger-class-select"
                  value={effectiveClassId}
                  onChange={(e) => handleClassChange(e.target.value)}
                  disabled={classes.length === 0}
                  className="w-full rounded-xl border border-[#E7DFD3] bg-white px-3 py-2 text-xs font-semibold text-[#1C1917] outline-none transition focus:border-[#C2410C] disabled:bg-[#F4EDE2] disabled:text-[#57534E]"
                >
                  {classes.length === 0 ? (
                    <option value="">Belum ada kelas tersedia</option>
                  ) : (
                    classes.map((cls) => (
                      <option key={cls.id} value={cls.id}>
                        {cls.name}
                        {cls.level ? ` — ${cls.level}` : ""}
                      </option>
                    ))
                  )}
                </select>
              </div>

              <div className="rounded-xl border border-[#E7DFD3] bg-white px-3 py-2 text-[11px] text-[#57534E]">
                Format OOXML <span className="font-mono font-semibold text-[#1C1917]">.xlsx</span> dengan sanitasi formula otomatis untuk arsip tata usaha &amp; rapat dewan guru.
              </div>
            </div>

            <div className="flex flex-wrap items-center justify-between gap-2 pt-1">
              <span className="font-mono text-[11px] text-[#57534E] tabular-nums">
                TA {academicYear} · Semester {semester}
              </span>
              <button
                type="button"
                disabled={isLegerDisabled}
                onClick={() => exportLegerMutation.mutate(effectiveClassId)}
                className="inline-flex min-h-10 items-center gap-2 rounded-xl border border-[#C2410C] bg-white px-4 py-2 text-xs font-semibold text-[#9A3412] transition hover:bg-[#FFF3EB] disabled:cursor-not-allowed disabled:opacity-50"
              >
                {exportLegerMutation.isPending ? (
                  <Loader2 className="size-3.5 animate-spin" />
                ) : (
                  <FileSpreadsheet className="size-3.5" />
                )}
                Ekspor Leger Excel (.xlsx)
              </button>
            </div>
          </div>
        </div>

        {/* Live Job Queue Strip */}
        <div className="space-y-2.5">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <h3 className="text-xs font-bold uppercase tracking-wider text-[#57534E]">
              Riwayat &amp; Progres Antrean Ekspor (10 Terakhir)
            </h3>
            <span className="text-[11px] text-[#57534E]">
              {activeJobCount > 0
                ? "Memperbarui otomatis setiap 2,5 detik..."
                : "Semua antrean selesai — polling otomatis berhenti."}
            </span>
          </div>

          {jobsQuery.isPending ? (
            <div className="space-y-2" aria-busy="true" aria-label="Memuat antrean ekspor">
              {Array.from({ length: 2 }).map((_, idx) => (
                <div key={idx} className="h-16 animate-pulse rounded-xl bg-[#FAF7F2]" />
              ))}
            </div>
          ) : jobsQuery.isError ? (
            <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-rose-200 bg-rose-50 px-3.5 py-3 text-xs text-[#BE123C]">
              <span>{getErrorMessage(jobsQuery.error, "Gagal memuat riwayat antrean ekspor.")}</span>
              <button
                type="button"
                onClick={() => {
                  void jobsQuery.refetch();
                }}
                className="inline-flex items-center gap-1 rounded-lg border border-rose-200 bg-white px-2.5 py-1 font-semibold text-[#BE123C] hover:bg-rose-50"
              >
                <RefreshCw className="size-3" /> Coba Lagi
              </button>
            </div>
          ) : jobs.length === 0 ? (
            <div className="rounded-xl border border-dashed border-[#E7DFD3] bg-[#FAF7F2]/60 px-4 py-6 text-center text-xs text-[#57534E]">
              Belum ada antrean ekspor ZIP atau Leger Excel. Klik tombol di atas untuk memulai ekspor latar belakang.
            </div>
          ) : (
            <div className="divide-y divide-[#F4EDE2] overflow-hidden rounded-xl border border-[#E7DFD3] bg-white">
              {jobs.map((job) => {
                const badge = getStatusBadge(job.status);
                const isActive = isBackgroundJobActive(job.status);
                const isZip = job.job_type === "report_zip_export";
                const progressPct = Math.max(0, Math.min(100, job.progress ?? 0));
                const payload = job.payload as ReportZipExportPayload | undefined;
                const resolvedClassId = job.result_meta?.class_id || payload?.class_id || "";
                const resolvedClassName =
                  job.result_meta?.class_name ||
                  (resolvedClassId ? classNameById.get(resolvedClassId) : undefined);
                const scopeLabel = isZip
                  ? (job.result_meta?.scope ?? payload?.scope) === "school"
                    ? "Seluruh Sekolah"
                    : resolvedClassName
                      ? `Kelas ${resolvedClassName}`
                      : "Per Kelas"
                  : resolvedClassName
                    ? `Kelas ${resolvedClassName}`
                    : "Leger Kelas";
                const paperTag = isZip ? (job.result_meta?.paper ?? payload?.paper ?? "a4").toUpperCase() : null;
                const termYear = job.result_meta?.academic_year ?? payload?.academic_year;
                const termSem = job.result_meta?.semester ?? payload?.semester;
                const sizeLabel = formatBytes(job.result_meta?.file_size);
                const isDownloading = downloadingJobId === job.id;

                return (
                  <div
                    key={job.id}
                    className="flex flex-col gap-3 px-4 py-3 sm:flex-row sm:items-center sm:justify-between"
                  >
                    <div className="min-w-0 flex-1 space-y-1.5">
                      <div className="flex flex-wrap items-center gap-2">
                        <span className="inline-flex size-7 shrink-0 items-center justify-center rounded-lg bg-[#FAF7F2] text-[#C2410C] ring-1 ring-[#E7DFD3]">
                          {isZip ? <Archive className="size-3.5" /> : <FileSpreadsheet className="size-3.5" />}
                        </span>
                        <span className="text-xs font-bold text-[#1C1917]">
                          {isZip ? "ZIP Rapor Final" : "Leger Nilai Excel"}
                        </span>
                        <span className="rounded-md bg-[#FAF7F2] px-2 py-0.5 text-[11px] font-medium text-[#57534E] ring-1 ring-[#E7DFD3]">
                          {scopeLabel}
                        </span>
                        {paperTag && (
                          <span className="rounded-md bg-[#FAF7F2] px-1.5 py-0.5 font-mono text-[10px] font-bold text-[#57534E] ring-1 ring-[#E7DFD3]">
                            {paperTag}
                          </span>
                        )}
                        <span
                          className={`inline-flex items-center gap-1 rounded-full px-2.5 py-0.5 text-[11px] font-semibold ${badge.className}`}
                        >
                          {isActive ? (
                            <Loader2 className="size-3 animate-spin" />
                          ) : job.status === "completed" ? (
                            <CheckCircle2 className="size-3" />
                          ) : job.status === "failed" ? (
                            <XCircle className="size-3" />
                          ) : (
                            <Clock className="size-3" />
                          )}
                          {badge.label}
                        </span>
                      </div>

                      {/* Metadata row */}
                      <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-[11px] text-[#57534E]">
                        {termYear && termSem && (
                          <span className="font-mono tabular-nums">
                            TA {termYear} · S{termSem}
                          </span>
                        )}
                        {job.status === "completed" && typeof job.result_meta?.report_count === "number" && (
                          <span className="font-mono tabular-nums">{job.result_meta.report_count} rapor PDF</span>
                        )}
                        {job.status === "completed" && typeof job.result_meta?.student_count === "number" && (
                          <span className="font-mono tabular-nums">
                            {job.result_meta.student_count} siswa
                            {typeof job.result_meta.subject_count === "number"
                              ? ` · ${job.result_meta.subject_count} mapel`
                              : ""}
                          </span>
                        )}
                        {sizeLabel && <span className="font-mono tabular-nums">{sizeLabel}</span>}
                        <span className="tabular-nums">Dibuat {formatDateTimeShort(job.created_at)}</span>
                      </div>

                      {/* Progress bar for active jobs */}
                      {isActive && (
                        <div className="flex items-center gap-2.5 pt-0.5">
                          <div className="h-2 flex-1 overflow-hidden rounded-full bg-[#F4EDE2]">
                            <div
                              className="h-full rounded-full bg-[#C2410C] transition-all duration-300"
                              style={{ width: `${Math.max(4, progressPct)}%` }}
                            />
                          </div>
                          <span className="w-10 text-right font-mono text-[11px] font-bold text-[#9A3412] tabular-nums">
                            {progressPct}%
                          </span>
                        </div>
                      )}

                      {/* Error message for failed jobs */}
                      {job.status === "failed" && job.error_message && (
                        <p className="rounded-lg bg-rose-50 px-2.5 py-1.5 text-[11px] font-medium text-[#BE123C]">
                          {job.error_message}
                        </p>
                      )}
                    </div>

                    {/* Right action */}
                    <div className="flex shrink-0 items-center justify-end gap-2">
                      {job.status === "completed" && job.result_media_id ? (
                        <button
                          type="button"
                          disabled={isDownloading}
                          onClick={() => {
                            void handleDownloadJob(job);
                          }}
                          className="inline-flex min-h-9 items-center gap-1.5 rounded-xl bg-[#C2410C] px-3.5 py-1.5 text-xs font-semibold text-white shadow-xs transition hover:bg-[#9A3412] disabled:cursor-not-allowed disabled:opacity-60"
                        >
                          {isDownloading ? (
                            <Loader2 className="size-3.5 animate-spin" />
                          ) : (
                            <Download className="size-3.5" />
                          )}
                          {isDownloading ? "Mengunduh..." : "Unduh File"}
                        </button>
                      ) : isActive ? (
                        <span className="font-mono text-[11px] font-semibold text-[#57534E] tabular-nums">
                          Percobaan {Math.max(1, job.attempts)}/{job.max_attempts}
                        </span>
                      ) : null}
                    </div>
                  </div>
                );
              })}
            </div>
          )}
        </div>
      </div>
    </section>
  );
}
