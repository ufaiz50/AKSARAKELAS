"use client";

import { Suspense, useMemo, useState } from "react";
import { useParams, useSearchParams } from "next/navigation";
import { useQuery } from "@tanstack/react-query";
import { AlertTriangle, Loader2, Printer, ShieldCheck } from "lucide-react";
import { api } from "@/lib/api/client";
import { auth } from "@/lib/auth";
import { getErrorMessage } from "@/components/ui/form-field";
import { KurmerReportDocument } from "@/components/reports/kurmer-snapshot-viewer";
import type {
  ReportPaperSize,
  StudentReportSnapshotResponse,
} from "@/types/eraport_v2";
import { isKurmerSnapshotV2 } from "@/types/eraport_v2";

function normalizePaperParam(raw: string | null): ReportPaperSize {
  return raw?.trim().toLowerCase() === "f4" ? "f4" : "a4";
}

function ReportPrintInner() {
  const params = useParams();
  const searchParams = useSearchParams();
  const studentId = typeof params.student_id === "string" ? params.student_id : "";

  const academicYear = searchParams.get("academic_year") ?? "";
  const semesterRaw = Number.parseInt(searchParams.get("semester") ?? "1", 10);
  const semester = semesterRaw === 2 ? 2 : 1;
  const schoolIdParam = searchParams.get("school_id") ?? "";
  const initialPaper = normalizePaperParam(searchParams.get("paper"));

  const [paper, setPaper] = useState<ReportPaperSize>(initialPaper);
  const isSuperAdmin = auth.getRole() === "super_admin";

  const snapshotQuery = useQuery({
    queryKey: ["print-report-snapshot", studentId, academicYear, semester, schoolIdParam],
    enabled: Boolean(studentId && academicYear),
    retry: false,
    queryFn: async () => {
      const res = await api.get<{ data: StudentReportSnapshotResponse }>(
        `/reports/students/${studentId}/snapshot`,
        {
          params: {
            academic_year: academicYear,
            semester,
            ...(isSuperAdmin && schoolIdParam ? { school_id: schoolIdParam } : {}),
          },
        },
      );
      return res.data.data;
    },
  });

  const pageSizeCss = useMemo(
    () => (paper === "f4" ? "215mm 330mm" : "A4 portrait"),
    [paper],
  );

  if (!studentId || !academicYear) {
    return (
      <div className="mx-auto max-w-lg p-8 text-center">
        <div className="rounded-2xl border border-rose-200 bg-rose-50 p-5 text-sm text-rose-700">
          Parameter <code>student_id</code> dan <code>academic_year</code> wajib disertakan untuk mencetak rapor.
        </div>
      </div>
    );
  }

  return (
    <div className="min-h-screen bg-[#FAF7F2] pb-12 print:min-h-0 print:bg-white print:pb-0">
      <style
        dangerouslySetInnerHTML={{
          __html: `
            @page {
              size: ${pageSizeCss};
              margin: 12mm;
            }
            @media print {
              html, body {
                background: #ffffff !important;
                color: #111827 !important;
                margin: 0 !important;
                padding: 0 !important;
                -webkit-print-color-adjust: exact;
                print-color-adjust: exact;
              }
              .no-print {
                display: none !important;
              }
              .rapor-table thead {
                display: table-header-group !important;
              }
              .rapor-table tr,
              .p5-block,
              .decision-box,
              .signature-block {
                break-inside: avoid !important;
                page-break-inside: avoid !important;
              }
            }
          `,
        }}
      />

      {/* Non-printable control bar (Terracotta & Kertas Gading) */}
      <div className="no-print sticky top-0 z-30 border-b border-[#E7DFD3] bg-white/95 px-4 py-3 shadow-xs backdrop-blur">
        <div className="mx-auto flex max-w-[860px] flex-wrap items-center justify-between gap-3">
          <div className="flex flex-wrap items-center gap-2">
            <span className="font-display text-sm font-bold text-[#1C1917]">
              Pratinjau Cetak Rapor ({paper === "f4" ? "F4 · 215×330 mm" : "A4 · 210×297 mm"})
            </span>
            {snapshotQuery.data?.status === "finalized" && snapshotQuery.data.snapshot_verified && (
              <span className="inline-flex items-center gap-1 rounded-full bg-[#F0FDF4] px-2.5 py-0.5 text-[11px] font-bold text-[#166534] ring-1 ring-[#BBF7D0]">
                <ShieldCheck className="size-3.5 text-[#15803D]" />
                SHA-256 Terverifikasi
              </span>
            )}
          </div>

          <div className="flex items-center gap-2">
            <div
              role="group"
              aria-label="Ukuran kertas cetak"
              className="inline-flex rounded-xl border border-[#E7DFD3] bg-[#FAF7F2] p-0.5"
            >
              <button
                type="button"
                aria-pressed={paper === "a4"}
                onClick={() => setPaper("a4")}
                className={`rounded-lg px-3 py-1.5 text-xs font-bold transition ${
                  paper === "a4"
                    ? "bg-[#C2410C] text-white shadow-xs"
                    : "text-[#57534E] hover:text-[#1C1917]"
                }`}
              >
                A4
              </button>
              <button
                type="button"
                aria-pressed={paper === "f4"}
                onClick={() => setPaper("f4")}
                className={`rounded-lg px-3 py-1.5 text-xs font-bold transition ${
                  paper === "f4"
                    ? "bg-[#C2410C] text-white shadow-xs"
                    : "text-[#57534E] hover:text-[#1C1917]"
                }`}
              >
                F4 / Folio
              </button>
            </div>

            <button
              type="button"
              onClick={() => window.print()}
              className="inline-flex min-h-9 items-center gap-1.5 rounded-xl bg-[#C2410C] px-4 py-1.5 text-xs font-semibold text-white shadow-xs transition hover:bg-[#9A3412]"
            >
              <Printer className="size-3.5" />
              Cetak / Simpan PDF
            </button>
          </div>
        </div>
      </div>

      {/* Document Body */}
      <div className="px-4 pt-6 print:p-0">
        {snapshotQuery.isPending ? (
          <div className="flex flex-col items-center justify-center gap-2 py-20 text-sm text-[#57534E]">
            <Loader2 className="size-6 animate-spin text-[#C2410C]" />
            <span>Menyiapkan dokumen rapor resmi...</span>
          </div>
        ) : snapshotQuery.isError ? (
          <div className="mx-auto max-w-lg rounded-2xl border border-rose-200 bg-rose-50 p-5 text-sm text-rose-700">
            <div className="flex items-center gap-2 font-semibold">
              <AlertTriangle className="size-4 shrink-0" />
              <span>{getErrorMessage(snapshotQuery.error, "Gagal memuat data rapor.")}</span>
            </div>
          </div>
        ) : isKurmerSnapshotV2(snapshotQuery.data) ? (
          <KurmerReportDocument report={snapshotQuery.data.report} paper={paper} isPrintMode />
        ) : (
          <div className="mx-auto max-w-lg rounded-2xl border border-[#E7DFD3] bg-white p-6 text-center text-sm text-[#57534E]">
            Snapshot v2 tidak tersedia untuk rapor ini.
          </div>
        )}
      </div>
    </div>
  );
}

export default function PrintReportPage() {
  return (
    <Suspense
      fallback={
        <div className="flex min-h-screen items-center justify-center bg-[#FAF7F2] text-sm text-[#57534E]">
          Memuat halaman cetak rapor...
        </div>
      }
    >
      <ReportPrintInner />
    </Suspense>
  );
}
