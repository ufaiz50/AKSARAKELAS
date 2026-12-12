"use client";

import { useState } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import {
  AlertTriangle,
  Check,
  Download,
  FileCheck2,
  Loader2,
  Printer,
  RefreshCw,
  ShieldAlert,
  ShieldCheck,
} from "lucide-react";
import { api } from "@/lib/api/client";
import { auth } from "@/lib/auth";
import { useSchool } from "@/context/school-context";
import { getErrorMessage } from "@/components/ui/form-field";
import { useToast } from "@/components/ui/toast-provider";
import type { EntityId } from "@/types/api";
import type {
  KurmerReportSnapshotV2,
  P5Rating,
  ReportPaperSize,
  StudentReportSnapshotResponse,
} from "@/types/eraport_v2";
import {
  formatNipConditional,
  isKurmerSnapshotV2,
  P5_RATINGS,
} from "@/types/eraport_v2";

export async function openKurmerPdfBlob(data: Blob, filename: string): Promise<void> {
  const safeName = filename
    .replace(/[^a-zA-Z0-9._-\s()]/g, "_")
    .replace(/\s+/g, "_")
    .replace(/_+/g, "_");
  const finalName = safeName.toLowerCase().endsWith(".pdf") ? safeName : `${safeName}.pdf`;
  const pdfBlob =
    data.type === "application/pdf" ? data : new Blob([data], { type: "application/pdf" });
  const pdfUrl = URL.createObjectURL(pdfBlob);

  const wrapperHtml = `<!doctype html>
<html lang="id">
<head>
  <meta charset="utf-8"/>
  <title>${finalName.replace(/\.pdf$/i, "")}</title>
  <style>
    * { box-sizing: border-box; margin: 0; padding: 0; }
    html, body { width: 100%; height: 100%; overflow: hidden; background: #1C1917; font-family: system-ui, -apple-system, sans-serif; }
    .bar { height: 46px; background: #1C1917; color: #FAF7F2; display: flex; align-items: center; justify-content: space-between; padding: 0 16px; border-bottom: 1px solid #44403C; }
    .title { font-size: 13px; font-weight: 600; color: #FAF7F2; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
    .btn { display: inline-flex; align-items: center; gap: 6px; background: #C2410C; color: #fff; text-decoration: none; font-size: 12.5px; font-weight: 700; padding: 6px 14px; border-radius: 8px; }
    .btn:hover { background: #9A3412; }
    embed { width: 100%; height: calc(100% - 46px); border: none; display: block; }
  </style>
</head>
<body>
  <div class="bar">
    <div class="title">${finalName}</div>
    <a class="btn" href="${pdfUrl}" download="${finalName}">Simpan / Unduh PDF</a>
  </div>
  <embed src="${pdfUrl}" type="application/pdf" />
</body>
</html>`;

  const htmlBlob = new Blob([wrapperHtml], { type: "text/html; charset=utf-8" });
  const wrapperUrl = URL.createObjectURL(htmlBlob);
  window.open(wrapperUrl, "_blank", "noopener,noreferrer");
  window.setTimeout(() => {
    URL.revokeObjectURL(wrapperUrl);
    URL.revokeObjectURL(pdfUrl);
  }, 300_000);
}

type KurmerSnapshotViewerProps = {
  studentId: EntityId;
  academicYear: string;
  semester: number;
  defaultPaper?: ReportPaperSize;
};

export function KurmerSnapshotViewer({
  studentId,
  academicYear,
  semester,
  defaultPaper = "a4",
}: KurmerSnapshotViewerProps) {
  const { selectedSchoolId } = useSchool();
  const { showToast } = useToast();
  const isSuperAdmin = auth.getRole() === "super_admin";

  const [paper, setPaper] = useState<ReportPaperSize>(defaultPaper);

  const snapshotQuery = useQuery({
    queryKey: [
      "student-report-snapshot",
      String(studentId),
      academicYear,
      semester,
      selectedSchoolId ?? "",
    ],
    enabled: Boolean(studentId && academicYear && semester),
    retry: false,
    queryFn: async () => {
      const res = await api.get<{ data: StudentReportSnapshotResponse }>(
        `/reports/students/${studentId}/snapshot`,
        {
          params: {
            academic_year: academicYear,
            semester,
            ...(isSuperAdmin && selectedSchoolId ? { school_id: selectedSchoolId } : {}),
          },
        },
      );
      return res.data.data;
    },
  });

  const downloadPdfMutation = useMutation({
    mutationFn: async (selectedPaper: ReportPaperSize) => {
      const res = await api.get<Blob>(`/reports/students/${studentId}/pdf`, {
        params: {
          academic_year: academicYear,
          semester,
          paper: selectedPaper,
          ...(isSuperAdmin && selectedSchoolId ? { school_id: selectedSchoolId } : {}),
        },
        responseType: "blob",
      });
      const snap = isKurmerSnapshotV2(snapshotQuery.data) ? snapshotQuery.data.report : null;
      const studentName = snap?.student.name || String(studentId);
      await openKurmerPdfBlob(
        res.data,
        `Rapor_${studentName}_S${semester}_${academicYear}_${selectedPaper.toUpperCase()}.pdf`,
      );
    },
    onSuccess: () => showToast(`PDF rapor (${paper.toUpperCase()}) siap diunduh.`, "success"),
    onError: (err: unknown) => {
      showToast(getErrorMessage(err, "Gagal mengunduh PDF rapor."), "error");
    },
  });

  const handleOpenPrintPage = () => {
    const params = new URLSearchParams({
      academic_year: academicYear,
      semester: String(semester),
      paper,
    });
    if (isSuperAdmin && selectedSchoolId) {
      params.set("school_id", selectedSchoolId);
    }
    window.open(
      `/print/report/${encodeURIComponent(String(studentId))}?${params.toString()}`,
      "_blank",
      "noopener,noreferrer",
    );
  };

  if (snapshotQuery.isPending) {
    return (
      <div className="space-y-4 py-6" aria-busy="true">
        <div className="h-12 animate-pulse rounded-xl bg-[#FAF7F2]" />
        <div className="h-72 animate-pulse rounded-2xl bg-[#FAF7F2]" />
      </div>
    );
  }

  if (snapshotQuery.isError) {
    return (
      <div className="flex flex-col items-start justify-between gap-3 rounded-2xl border border-rose-200 bg-rose-50 p-5 sm:flex-row sm:items-center">
        <div className="flex items-center gap-2.5 text-sm text-rose-700">
          <AlertTriangle className="size-4 shrink-0" />
          <span>{getErrorMessage(snapshotQuery.error, "Gagal memuat pratinjau rapor siswa.")}</span>
        </div>
        <button
          type="button"
          onClick={() => {
            void snapshotQuery.refetch();
          }}
          className="inline-flex min-h-9 items-center gap-1.5 rounded-xl border border-rose-200 bg-white px-3 py-1.5 text-xs font-semibold text-rose-700 hover:bg-rose-100"
        >
          <RefreshCw className="size-3.5" /> Muat Ulang
        </button>
      </div>
    );
  }

  const payload = snapshotQuery.data;
  if (!isKurmerSnapshotV2(payload)) {
    return (
      <div className="rounded-2xl border border-[#E7DFD3] bg-[#FAF7F2] p-6 text-center text-sm text-[#57534E]">
        Rapor ini menggunakan format v1. Gunakan tombol Preview / PDF standar untuk membukanya.
      </div>
    );
  }

  const report = payload.report;
  const isFinalized = payload.status === "finalized";
  const hashSnippet = payload.snapshot_hash ? payload.snapshot_hash.slice(0, 12) : "";

  return (
    <div className="space-y-4">
      {/* Verification & Paper Toolbar */}
      <div className="flex flex-col gap-3 rounded-2xl border border-[#E7DFD3] bg-[#FAF7F2] p-3.5 sm:flex-row sm:items-center sm:justify-between">
        <div className="flex flex-wrap items-center gap-2">
          {isFinalized && payload.snapshot_verified ? (
            <span className="inline-flex items-center gap-1.5 rounded-full bg-[#F0FDF4] px-3 py-1 text-xs font-bold text-[#166534] ring-1 ring-[#BBF7D0]">
              <ShieldCheck className="size-4 text-[#15803D]" />
              Final &amp; Terkunci · SHA-256 Terverifikasi
            </span>
          ) : isFinalized && !payload.snapshot_verified ? (
            <span className="inline-flex items-center gap-1.5 rounded-full bg-rose-50 px-3 py-1 text-xs font-bold text-rose-700 ring-1 ring-rose-200">
              <ShieldAlert className="size-4 text-rose-600" />
              Peringatan: Hash Snapshot Tidak Cocok
            </span>
          ) : (
            <span className="inline-flex items-center gap-1.5 rounded-full bg-[#FFF3EB] px-3 py-1 text-xs font-bold text-[#9A3412] ring-1 ring-[#FDBA74]">
              <FileCheck2 className="size-4 text-[#C2410C]" />
              Draf Pratinjau (Belum Difinalisasi)
            </span>
          )}

          {isFinalized && hashSnippet && (
            <span
              title={`SHA-256: ${payload.snapshot_hash}`}
              className="rounded-lg border border-[#E7DFD3] bg-white px-2 py-0.5 font-mono text-[11px] font-medium text-[#57534E] tabular-nums"
            >
              SHA-256: {hashSnippet}…
            </span>
          )}
        </div>

        <div className="flex flex-wrap items-center gap-2">
          {/* Paper size segmented toggle */}
          <div
            role="group"
            aria-label="Pilih ukuran kertas rapor"
            className="inline-flex rounded-xl border border-[#E7DFD3] bg-white p-0.5"
          >
            <button
              type="button"
              aria-pressed={paper === "a4"}
              onClick={() => setPaper("a4")}
              className={`rounded-lg px-2.5 py-1.5 text-xs font-bold transition ${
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
              className={`rounded-lg px-2.5 py-1.5 text-xs font-bold transition ${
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
            onClick={handleOpenPrintPage}
            className="inline-flex min-h-9 items-center gap-1.5 rounded-xl border border-[#E7DFD3] bg-white px-3 py-1.5 text-xs font-semibold text-[#1C1917] transition hover:border-[#FDBA74] hover:bg-[#FFF3EB] hover:text-[#9A3412]"
          >
            <Printer className="size-3.5" />
            Cetak (HTML)
          </button>

          <button
            type="button"
            disabled={downloadPdfMutation.isPending}
            onClick={() => downloadPdfMutation.mutate(paper)}
            className="inline-flex min-h-9 items-center gap-1.5 rounded-xl bg-[#C2410C] px-3.5 py-1.5 text-xs font-semibold text-white shadow-xs transition hover:bg-[#9A3412] disabled:opacity-50"
          >
            {downloadPdfMutation.isPending ? (
              <Loader2 className="size-3.5 animate-spin" />
            ) : (
              <Download className="size-3.5" />
            )}
            Unduh PDF ({paper.toUpperCase()})
          </button>
        </div>
      </div>

      {/* Crisp Paper Preview Container */}
      <div className="overflow-x-auto rounded-2xl border border-[#E7DFD3] bg-[#F4EDE2]/60 p-3 sm:p-5">
        <KurmerReportDocument report={report} paper={paper} />
      </div>
    </div>
  );
}

/* -------------------------------------------------------------------------- */
/*  Shared Official Kurikulum Merdeka Report Document (Preview & Print)       */
/* -------------------------------------------------------------------------- */

export function KurmerReportDocument({
  report,
  paper = "a4",
  isPrintMode = false,
}: {
  report: KurmerReportSnapshotV2;
  paper?: ReportPaperSize;
  isPrintMode?: boolean;
}) {
  const showP5 = (report.p5_projects?.length ?? 0) > 0;
  const showPromotion = Boolean(report.promotion_decision?.decision_label);
  const homeroomNipLine = formatNipConditional(report.school.homeroom_teacher_nip);
  const principalNipLine = formatNipConditional(report.school.principal_nip);

  const signDateLine = [report.school.report_place?.trim(), report.school.report_date?.trim()]
    .filter(Boolean)
    .join(", ");

  const ekskulSectionLetter = showP5 ? "C" : "B";
  const attSectionLetter = showP5 ? "D" : "C";
  const noteSectionLetter = showP5 ? "E" : "D";

  return (
    <article
      data-paper={paper}
      className={`kurmer-report-sheet relative mx-auto bg-white text-[#111827] ${
        isPrintMode
          ? paper === "f4"
            ? "print-f4 w-[215mm] min-h-[330mm] p-[12mm] shadow-md print:w-full print:min-h-0 print:p-0 print:shadow-none"
            : "print-a4 w-[210mm] min-h-[297mm] p-[12mm] shadow-md print:w-full print:min-h-0 print:p-0 print:shadow-none"
          : "w-full max-w-[820px] rounded-xl border border-[#E7DFD3] p-6 shadow-sm sm:p-9"
      }`}
    >
      {/* Optional School Logo Watermark */}
      {report.school.report_watermark_enabled && report.school.logo?.trim() && (
        <img
          src={report.school.logo}
          alt=""
          aria-hidden="true"
          className="pointer-events-none fixed left-1/2 top-1/2 z-0 hidden h-[90mm] w-[90mm] -translate-x-1/2 -translate-y-1/2 object-contain opacity-10 print:block"
        />
      )}

      {/* Institutional Kop Header */}
      <header className="relative z-10 flex items-center justify-center gap-4 border-b-[3px] border-double border-[#111827] pb-3.5">
        {report.school.logo?.trim() && (
          <img
            src={report.school.logo}
            alt="Logo Sekolah"
            className="h-14 w-14 shrink-0 object-contain sm:h-16 sm:w-16"
          />
        )}
        <div className="flex-1 text-center">
          <p className="text-[11px] font-bold uppercase tracking-widest text-[#334155]">
            Laporan Hasil Belajar (Rapor) · Kurikulum Merdeka
          </p>
          <h1 className="mt-0.5 font-display text-lg font-extrabold uppercase tracking-tight text-[#111827] sm:text-xl">
            {report.school.name || "Sekolah"}
          </h1>
          <p className="mt-0.5 text-[11px] text-[#334155]">
            {report.school.address}
            {report.school.npsn?.trim() ? ` · NPSN: ${report.school.npsn}` : ""}
          </p>
        </div>
      </header>

      {/* Student & Term Biodata Grid */}
      <section className="relative z-10 mt-4 grid gap-x-6 gap-y-1.5 text-xs sm:grid-cols-2">
        <div className="space-y-1">
          <BiodataLine label="Nama Peserta Didik" value={report.student.name} bold />
          <BiodataLine
            label="NIS / NISN"
            value={`${report.student.nis || "-"} / ${report.student.nisn || "-"}`}
            mono
          />
          <BiodataLine label="Nama Sekolah" value={report.school.name} />
          <BiodataLine label="Alamat" value={report.school.address || "-"} />
        </div>
        <div className="space-y-1">
          <BiodataLine label="Kelas" value={report.student.class_name || "-"} bold />
          <BiodataLine
            label="Fase"
            value={report.student.fase ? `Fase ${report.student.fase}` : "-"}
          />
          <BiodataLine label="Semester" value={report.semester_label || String(report.semester)} />
          <BiodataLine label="Tahun Pelajaran" value={report.academic_year} bold mono />
        </div>
      </section>

      {/* Section A: Intrakurikuler */}
      <section className="relative z-10 mt-6">
        <h2 className="mb-2 text-xs font-bold uppercase tracking-wide text-[#111827] [break-after:avoid]">
          A. Nilai Intrakurikuler
        </h2>
        <table className="rapor-table w-full border-collapse text-xs">
          <thead className="[display:table-header-group]">
            <tr className="bg-[#F1F5F9] text-[#111827]">
              <th className="w-10 border border-[#334155] px-2 py-2 text-center font-bold">No</th>
              <th className="w-[28%] border border-[#334155] px-2.5 py-2 text-left font-bold">
                Mata Pelajaran
              </th>
              <th className="w-20 border border-[#334155] px-2 py-2 text-center font-bold">
                Nilai Akhir
              </th>
              <th className="border border-[#334155] px-2.5 py-2 text-left font-bold">
                Capaian Kompetensi
              </th>
            </tr>
          </thead>
          <tbody>
            {report.intrakurikuler && report.intrakurikuler.length > 0 ? (
              report.intrakurikuler.map((group) => (
                <GroupRows key={group.group_key} groupLabel={group.group_label} rows={group.subjects} />
              ))
            ) : (
              <tr>
                <td
                  colSpan={4}
                  className="border border-[#334155] px-3 py-4 text-center text-[#57534E]"
                >
                  Belum ada nilai intrakurikuler pada semester ini.
                </td>
              </tr>
            )}
          </tbody>
        </table>
      </section>

      {/* Section B (optional): P5 */}
      {showP5 && (
        <section className="relative z-10 mt-5">
          <h2 className="mb-2 text-xs font-bold uppercase tracking-wide text-[#111827] [break-after:avoid]">
            B. Projek Penguatan Profil Pelajar Pancasila (P5)
          </h2>
          <div className="space-y-3">
            {report.p5_projects.map((proj, idx) => (
              <div
                key={proj.project_id || idx}
                className="p5-block rounded border border-[#334155] p-3 [break-inside:avoid]"
              >
                <div className="text-xs font-bold text-[#111827]">
                  {idx + 1}. {proj.title}
                </div>
                <div className="mt-0.5 text-[11px] text-[#334155]">
                  Tema: {proj.theme}
                  {proj.description?.trim() ? ` — ${proj.description}` : ""}
                </div>
                {proj.dimension_ratings && proj.dimension_ratings.length > 0 && (
                  <table className="rapor-table mt-2 w-full border-collapse text-[11px]">
                    <thead className="[display:table-header-group]">
                      <tr className="bg-[#F1F5F9]">
                        <th className="border border-[#334155] px-2 py-1.5 text-left font-bold">
                          Dimensi / Sub-Elemen
                        </th>
                        {P5_RATINGS.map((rt) => (
                          <th
                            key={rt}
                            className="w-12 border border-[#334155] px-1.5 py-1.5 text-center font-bold"
                          >
                            {rt}
                          </th>
                        ))}
                      </tr>
                    </thead>
                    <tbody>
                      {proj.dimension_ratings.map((item, rIdx) => (
                        <tr key={rIdx} className="[break-inside:avoid]">
                          <td className="border border-[#334155] px-2 py-1.5">
                            <div className="font-semibold text-[#111827]">{item.dimension}</div>
                            {item.sub_element?.trim() && (
                              <div className="text-[10.5px] text-[#334155]">{item.sub_element}</div>
                            )}
                          </td>
                          {P5_RATINGS.map((rt: P5Rating) => (
                            <td
                              key={rt}
                              className="border border-[#334155] px-1.5 py-1.5 text-center font-bold"
                            >
                              {item.rating?.toUpperCase() === rt ? (
                                <Check className="mx-auto size-3.5 text-[#111827]" aria-label={rt} />
                              ) : null}
                            </td>
                          ))}
                        </tr>
                      ))}
                    </tbody>
                  </table>
                )}
                {proj.process_notes?.trim() && (
                  <p className="mt-2 text-[11px] italic text-[#334155]">
                    Catatan Proses: {proj.process_notes}
                  </p>
                )}
              </div>
            ))}
          </div>
        </section>
      )}

      {/* Section C/B: Ekstrakurikuler */}
      <section className="relative z-10 mt-5">
        <h2 className="mb-2 text-xs font-bold uppercase tracking-wide text-[#111827] [break-after:avoid]">
          {ekskulSectionLetter}. Ekstrakurikuler
        </h2>
        <table className="rapor-table w-full border-collapse text-xs">
          <thead className="[display:table-header-group]">
            <tr className="bg-[#F1F5F9]">
              <th className="w-10 border border-[#334155] px-2 py-1.5 text-center font-bold">No</th>
              <th className="w-[30%] border border-[#334155] px-2.5 py-1.5 text-left font-bold">
                Kegiatan Ekstrakurikuler
              </th>
              <th className="w-[18%] border border-[#334155] px-2 py-1.5 text-center font-bold">
                Predikat
              </th>
              <th className="border border-[#334155] px-2.5 py-1.5 text-left font-bold">
                Keterangan
              </th>
            </tr>
          </thead>
          <tbody>
            {report.extracurriculars && report.extracurriculars.length > 0 ? (
              report.extracurriculars.map((ek) => (
                <tr key={ek.no} className="[break-inside:avoid]">
                  <td className="border border-[#334155] px-2 py-1.5 text-center font-mono tabular-nums">
                    {ek.no}
                  </td>
                  <td className="border border-[#334155] px-2.5 py-1.5 font-medium">
                    {ek.activity_name}
                  </td>
                  <td className="border border-[#334155] px-2 py-1.5 text-center font-semibold">
                    {ek.predicate}
                  </td>
                  <td className="border border-[#334155] px-2.5 py-1.5">{ek.description || "-"}</td>
                </tr>
              ))
            ) : (
              <tr>
                <td className="border border-[#334155] px-2 py-1.5 text-center">-</td>
                <td className="border border-[#334155] px-2.5 py-1.5">-</td>
                <td className="border border-[#334155] px-2 py-1.5 text-center">-</td>
                <td className="border border-[#334155] px-2.5 py-1.5">-</td>
              </tr>
            )}
          </tbody>
        </table>
      </section>

      {/* Section D/C: Ketidakhadiran */}
      <section className="relative z-10 mt-5 [break-inside:avoid]">
        <h2 className="mb-2 text-xs font-bold uppercase tracking-wide text-[#111827] [break-after:avoid]">
          {attSectionLetter}. Ketidakhadiran
        </h2>
        <table className="rapor-table w-full max-w-xs border-collapse text-xs">
          <tbody>
            <tr>
              <td className="w-[64%] border border-[#334155] px-2.5 py-1.5">Sakit</td>
              <td className="border border-[#334155] px-2.5 py-1.5 text-center font-mono font-semibold tabular-nums">
                {report.attendance?.sick_days ?? 0} hari
              </td>
            </tr>
            <tr>
              <td className="border border-[#334155] px-2.5 py-1.5">Izin</td>
              <td className="border border-[#334155] px-2.5 py-1.5 text-center font-mono font-semibold tabular-nums">
                {report.attendance?.permission_days ?? 0} hari
              </td>
            </tr>
            <tr>
              <td className="border border-[#334155] px-2.5 py-1.5">Tanpa Keterangan</td>
              <td className="border border-[#334155] px-2.5 py-1.5 text-center font-mono font-semibold tabular-nums">
                {report.attendance?.absent_days ?? 0} hari
              </td>
            </tr>
          </tbody>
        </table>
      </section>

      {/* Section E/D: Catatan Wali Kelas */}
      <section className="relative z-10 mt-5 [break-inside:avoid]">
        <h2 className="mb-2 text-xs font-bold uppercase tracking-wide text-[#111827] [break-after:avoid]">
          {noteSectionLetter}. Catatan Wali Kelas
        </h2>
        <div className="min-h-[48px] border border-[#334155] px-3 py-2.5 text-xs leading-relaxed">
          {report.homeroom_note?.trim() || "-"}
        </div>
      </section>

      {/* Promotion / Graduation Decision (Semester 2) */}
      {showPromotion && report.promotion_decision && (
        <section className="decision-box relative z-10 mt-5 border-[1.5px] border-[#111827] bg-[#F8FAFC] px-3.5 py-3 text-xs [break-inside:avoid]">
          <div className="font-bold uppercase tracking-wide text-[#111827]">Keputusan</div>
          <p className="mt-1">
            Berdasarkan pencapaian seluruh kompetensi, peserta didik dinyatakan:{" "}
            <strong className="font-bold">{report.promotion_decision.decision_label}</strong>
          </p>
          {report.promotion_decision.decision_note?.trim() && (
            <p className="mt-1 text-[11px] text-[#334155]">
              Catatan: {report.promotion_decision.decision_note}
            </p>
          )}
        </section>
      )}

      {/* 3-Column Signature Block with Conditional NIP */}
      <footer className="signature-block relative z-10 mt-8 grid grid-cols-3 gap-4 text-center text-xs [break-inside:avoid]">
        <div>
          <p>Mengetahui,</p>
          <p>Orang Tua/Wali</p>
          <div className="h-14" />
          <p className="font-bold underline">
            {report.student.parent_name?.trim() || "_________________________"}
          </p>
        </div>

        <div>
          <p>{signDateLine || "\u00A0"}</p>
          <p>Wali Kelas</p>
          <div className="h-14" />
          <p className="font-bold underline">
            {report.school.homeroom_teacher_name?.trim() || "_________________________"}
          </p>
          {homeroomNipLine && (
            <p className="mt-0.5 font-mono text-[11px] text-[#334155] tabular-nums">
              {homeroomNipLine}
            </p>
          )}
        </div>

        <div>
          <p>Mengetahui,</p>
          <p>Kepala Sekolah</p>
          <div className="h-14" />
          <p className="font-bold underline">
            {report.school.principal_name?.trim() || "_________________________"}
          </p>
          {principalNipLine && (
            <p className="mt-0.5 font-mono text-[11px] text-[#334155] tabular-nums">
              {principalNipLine}
            </p>
          )}
        </div>
      </footer>
    </article>
  );
}

function BiodataLine({
  label,
  value,
  bold,
  mono,
}: {
  label: string;
  value: string;
  bold?: boolean;
  mono?: boolean;
}) {
  return (
    <div className="grid grid-cols-[124px_10px_1fr] items-baseline gap-1">
      <span className="text-[#334155]">{label}</span>
      <span>:</span>
      <span
        className={`${bold ? "font-bold text-[#111827]" : "text-[#111827]"} ${
          mono ? "font-mono tabular-nums" : ""
        }`}
      >
        {value}
      </span>
    </div>
  );
}

function GroupRows({
  groupLabel,
  rows,
}: {
  groupLabel: string;
  rows: KurmerReportSnapshotV2["subjects"];
}) {
  return (
    <>
      <tr className="bg-[#E2E8F0]">
        <td
          colSpan={4}
          className="border border-[#334155] px-2.5 py-1.5 text-[11px] font-bold uppercase text-[#111827]"
        >
          {groupLabel}
        </td>
      </tr>
      {rows.map((row) => (
        <tr key={row.subject_id} className="[break-inside:avoid]">
          <td className="border border-[#334155] px-2 py-1.5 text-center font-mono tabular-nums">
            {row.no}
          </td>
          <td className="border border-[#334155] px-2.5 py-1.5 font-medium text-[#111827]">
            {row.subject_name}
          </td>
          <td className="border border-[#334155] px-2 py-1.5 text-center font-mono text-sm font-bold text-[#111827] tabular-nums">
            {row.final_score_rounded}
          </td>
          <td className="border border-[#334155] px-2.5 py-1.5 text-justify leading-relaxed text-[#111827]">
            {row.final_description || "-"}
          </td>
        </tr>
      ))}
    </>
  );
}
