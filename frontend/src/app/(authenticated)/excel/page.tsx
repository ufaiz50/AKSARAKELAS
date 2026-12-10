"use client";

import { useMemo, useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { auth } from "@/lib/auth";
import { useRoleGuard } from "@/hooks/use-role-guard";
import { getEntityId } from "@/types/api";
import {
  AlertCircle,
  CheckCircle2,
  Download,
  FileDown,
  FileSpreadsheet,
  Info,
  Loader2,
  UploadCloud,
} from "lucide-react";
import { api } from "@/lib/api/client";
import { useToast } from "@/components/ui/toast-provider";
import { useSchool } from "@/context/school-context";

type ImportError = { row: number; field: string; error: string };
type ImportResult = {
  dry_run: boolean;
  target: string;
  inserted: number;
  updated: number;
  skipped: number;
  errors: ImportError[] | null;
  preview: Record<string, string>[] | null;
};

const ALL_TARGETS = [
  { value: "students", label: "Siswa (Dapodik / CSV)" },
  { value: "teachers", label: "Guru & Tendik (Bulk Akun)" },
  { value: "subjects", label: "Mata Pelajaran & Capaian (Kurikulum)" },
  { value: "grades", label: "Nilai" },
  { value: "attendances", label: "Absensi" },
  { value: "health", label: "Kesehatan (PAUD)", paudOnly: true },
  { value: "reports", label: "Rapor Final (Export Saja)" },
] as const;

export default function ExcelPage() {
  useRoleGuard(["super_admin", "admin"]);
  const queryClient = useQueryClient();
  const { selectedSchoolId, setSelectedSchoolId, isSdSmpSma } = useSchool();
  const { showToast } = useToast();
  const [target, setTarget] = useState("students");
  const [file, setFile] = useState<File | null>(null);
  const [result, setResult] = useState<ImportResult | null>(null);
  const [busy, setBusy] = useState<"preview" | "import" | "export" | "template" | "">("");
  const role = auth.getRole();
  const username = auth.getUsername();
  const jwtSchoolId = auth.getSchoolId();
  const isSuperAdmin = role === "super_admin";
  const schoolId = selectedSchoolId ?? "";
  const setSchoolId = (id: string) => setSelectedSchoolId(id || null);

  const visibleTargets = useMemo(
    () => ALL_TARGETS.filter((t) => !("paudOnly" in t && t.paudOnly && isSdSmpSma)),
    [isSdSmpSma],
  );

  const schoolsQuery = useQuery({
    queryKey: ["excel-schools", role ?? "", jwtSchoolId ?? "", username ?? ""],
    queryFn: async () =>
      (await api.get<{ data: { id?: string; uuid?: string; name: string }[] }>("/schools?limit=1000"))
        .data,
    enabled: isSuperAdmin,
  });

  const previewHeaders = useMemo(() => {
    const first = result?.preview?.[0];
    return first ? Object.keys(first) : [];
  }, [result]);

  const runImport = async (dryRun: boolean) => {
    if (!file) {
      showToast("Pilih file CSV / Excel terlebih dahulu", "error");
      return;
    }
    setBusy(dryRun ? "preview" : "import");
    const form = new FormData();
    form.append("file", file);
    if (isSuperAdmin && schoolId) form.append("school_id", schoolId);
    try {
      const response = await api.post<{ data: ImportResult }>(
        `/excel/import/${target}?dry_run=${dryRun ? "true" : "false"}`,
        form,
        { headers: { "Content-Type": "multipart/form-data" } },
      );
      setResult(response.data.data);
      if (!dryRun) {
        queryClient.invalidateQueries({ queryKey: ["students-lookup"] });
        queryClient.invalidateQueries({ queryKey: ["classes-lookup"] });
        queryClient.invalidateQueries({ queryKey: ["teachers"] });
        queryClient.invalidateQueries({ queryKey: ["subjects"] });
      }
      showToast(dryRun ? "Pratinjau import selesai" : "Import data berhasil disimpan", "success");
    } catch (error: unknown) {
      const message = (error as { response?: { data?: { error?: string } } })?.response?.data
        ?.error;
      showToast(message || "Gagal memproses file", "error");
    } finally {
      setBusy("");
    }
  };

  const exportCSV = async () => {
    setBusy("export");
    try {
      const schoolQuery =
        isSuperAdmin && schoolId ? `?school_id=${encodeURIComponent(schoolId)}` : "";
      const response = await api.get(`/excel/export/${target}${schoolQuery}`, {
        responseType: "blob",
      });
      const url = URL.createObjectURL(new Blob([response.data], { type: "text/csv;charset=utf-8" }));
      const link = document.createElement("a");
      link.href = url;
      link.download = `export_${target}.csv`;
      document.body.appendChild(link);
      link.click();
      document.body.removeChild(link);
      setTimeout(() => URL.revokeObjectURL(url), 60000);
      showToast("Export CSV berhasil diunduh", "success");
    } catch {
      showToast("Gagal export CSV", "error");
    } finally {
      setBusy("");
    }
  };

  const downloadTemplate = async () => {
    setBusy("template");
    try {
      const schoolQuery =
        isSuperAdmin && schoolId ? `?school_id=${encodeURIComponent(schoolId)}` : "";
      const response = await api.get<Blob>(`/excel/template/${target}${schoolQuery}`, {
        responseType: "blob",
      });
      const url = URL.createObjectURL(new Blob([response.data], { type: "text/csv;charset=utf-8" }));
      const link = document.createElement("a");
      link.href = url;
      link.download = `template_${target}.csv`;
      document.body.appendChild(link);
      link.click();
      document.body.removeChild(link);
      setTimeout(() => URL.revokeObjectURL(url), 60000);
      showToast("Template CSV berhasil diunduh", "success");
    } catch {
      showToast("Gagal mengunduh template CSV", "error");
    } finally {
      setBusy("");
    }
  };

  const importDisabled = target === "reports";
  const templateDisabled = target === "reports";
  const errorsList = result?.errors ?? [];
  const previewList = result?.preview ?? [];
  const hasErrors = errorsList.length > 0;
  const canImportFinal =
    !importDisabled && !!result && result.dry_run && errorsList.length === 0 && !!file;

  return (
    <div className="space-y-6">
      <div className="flex flex-col gap-4 md:flex-row md:items-end md:justify-between">
        <div>
          <h1 className="text-2xl font-bold tracking-tight text-slate-900">Import / Export Data</h1>
          <p className="mt-0.5 text-sm text-slate-600">
            Impor massal akun Guru &amp; Tendik, Siswa Dapodik (.xlsx / CSV), serta Kurikulum
            Merdeka dengan pratinjau validasi sebelum disimpan.
          </p>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <button
            type="button"
            onClick={downloadTemplate}
            disabled={busy !== "" || templateDisabled}
            className="inline-flex min-h-10 items-center justify-center gap-2 rounded-xl border border-indigo-200 bg-white px-4 py-2 text-sm font-semibold text-indigo-700 transition duration-150 hover:bg-indigo-50 disabled:opacity-50"
          >
            {busy === "template" ? (
              <Loader2 className="size-4 animate-spin" />
            ) : (
              <FileDown className="size-4" />
            )}
            Download Template
          </button>
          <button
            type="button"
            onClick={exportCSV}
            disabled={busy !== ""}
            className="inline-flex min-h-10 items-center justify-center gap-2 rounded-xl bg-slate-900 px-4 py-2 text-sm font-semibold text-white hover:bg-slate-800 disabled:opacity-50"
          >
            {busy === "export" ? (
              <Loader2 className="size-4 animate-spin" />
            ) : (
              <Download className="size-4" />
            )}
            Export CSV
          </button>
        </div>
      </div>

      <section className="rounded-2xl border border-slate-200 bg-white p-5">
        <div className="grid gap-4 md:grid-cols-[240px_1fr_auto_auto] md:items-end">
          {isSuperAdmin && (
            <label className="grid gap-1 text-sm font-semibold text-slate-700">
              Sekolah
              <select
                value={schoolId}
                onChange={(event) => setSchoolId(event.target.value)}
                className="min-h-11 rounded-xl border border-slate-200 bg-white px-3 py-2.5 text-sm outline-none focus:border-indigo-500"
              >
                <option value="">Pilih sekolah</option>
                {(schoolsQuery.data?.data ?? []).map((school) => (
                  <option key={getEntityId(school)} value={getEntityId(school)}>
                    {school.name}
                  </option>
                ))}
              </select>
            </label>
          )}
          <label className="grid gap-1 text-sm font-semibold text-slate-700">
            Jenis Data
            <select
              value={target}
              onChange={(event) => {
                setTarget(event.target.value);
                setResult(null);
              }}
              className="min-h-11 rounded-xl border border-slate-200 bg-white px-3 py-2.5 text-sm outline-none focus:border-indigo-500"
            >
              {visibleTargets.map((item) => (
                <option key={item.value} value={item.value}>
                  {item.label}
                </option>
              ))}
            </select>
          </label>
          <label className="grid gap-1 text-sm font-semibold text-slate-700">
            File Excel (.xlsx) / CSV
            <input
              type="file"
              accept=".xlsx,.csv,application/vnd.openxmlformats-officedocument.spreadsheetml.sheet,text/csv"
              disabled={importDisabled}
              onChange={(event) => {
                setFile(event.target.files?.[0] ?? null);
                setResult(null);
              }}
              className="min-h-11 rounded-xl border border-slate-200 px-3 py-2 text-sm disabled:bg-slate-50"
            />
          </label>
          <button
            type="button"
            onClick={() => runImport(true)}
            disabled={importDisabled || !file || busy !== ""}
            className="inline-flex min-h-11 items-center justify-center gap-2 rounded-xl border border-indigo-200 bg-indigo-50 px-4 py-2.5 text-sm font-semibold text-indigo-700 hover:bg-indigo-100 disabled:opacity-50"
          >
            {busy === "preview" ? (
              <Loader2 className="size-4 animate-spin" />
            ) : (
              <FileSpreadsheet className="size-4" />
            )}
            Dry-Run Preview
          </button>
          <button
            type="button"
            onClick={() => runImport(false)}
            disabled={!canImportFinal || busy !== ""}
            className="inline-flex min-h-11 items-center justify-center gap-2 rounded-xl bg-emerald-600 px-4 py-2.5 text-sm font-semibold text-white hover:bg-emerald-700 disabled:opacity-50"
          >
            {busy === "import" ? (
              <Loader2 className="size-4 animate-spin" />
            ) : (
              <UploadCloud className="size-4" />
            )}
            Import Final
          </button>
        </div>

        {target === "teachers" && (
          <div className="mt-4 flex items-start gap-2.5 rounded-xl border border-indigo-200 bg-indigo-50/70 px-4 py-3 text-xs text-indigo-950">
            <Info className="mt-0.5 size-4 shrink-0 text-indigo-600" />
            <div className="space-y-1.5">
              <div className="font-semibold">Format Impor Massal Guru &amp; Tendik (CSV / XLSX)</div>
              <p className="leading-relaxed text-indigo-900">
                Unduh <span className="font-semibold">Download Template</span> untuk kolom standar:{" "}
                <code className="rounded bg-indigo-100 px-1.5 py-0.5 font-mono font-semibold">
                  nama_lengkap
                </code>
                ,{" "}
                <code className="rounded bg-indigo-100 px-1.5 py-0.5 font-mono font-semibold">
                  role
                </code>{" "}
                (<code>guru_mapel</code>, <code>wali_kelas</code>, atau <code>kepsek</code>),{" "}
                <code className="rounded bg-indigo-100 px-1.5 py-0.5 font-mono font-semibold">
                  nip
                </code>
                ,{" "}
                <code className="rounded bg-indigo-100 px-1.5 py-0.5 font-mono font-semibold">
                  email
                </code>
                ,{" "}
                <code className="rounded bg-indigo-100 px-1.5 py-0.5 font-mono font-semibold">
                  no_hp
                </code>
                , dan{" "}
                <code className="rounded bg-indigo-100 px-1.5 py-0.5 font-mono font-semibold">
                  password
                </code>{" "}
                (minimal 6 karakter). Username login dibuat otomatis dan ditampilkan pada tabel
                pratinjau.
              </p>
            </div>
          </div>
        )}

        {target === "students" && (
          <div className="mt-4 flex items-start gap-2.5 rounded-xl border border-sky-200 bg-sky-50 px-4 py-3 text-xs text-sky-900">
            <Info className="mt-0.5 size-4 shrink-0 text-sky-600" />
            <div className="space-y-1">
              <div className="font-semibold text-sky-950">
                Format Langsung Dapodik Didukung Penuh (.xlsx)
              </div>
              <p className="leading-relaxed text-sky-900">
                Unggah langsung file unduhan Dapodik (contoh:{" "}
                <code className="rounded bg-sky-100 px-1.5 py-0.5 font-mono font-semibold text-sky-800">
                  daftar_pd-NAMA SEKOLAH-*.xlsx
                </code>
                ) tanpa konversi. Sistem otomatis membaca NIS, NISN, Nama, Rombel, Orang Tua, dan
                Alamat serta mencegah duplikasi siswa (NIK diabaikan otomatis demi privasi).
              </p>
            </div>
          </div>
        )}

        {target === "subjects" && (
          <div className="mt-4 flex items-start gap-2.5 rounded-xl border border-emerald-200 bg-emerald-50 px-4 py-3 text-xs text-emerald-900">
            <Info className="mt-0.5 size-4 shrink-0 text-emerald-600" />
            <div className="space-y-1.5">
              <div className="font-semibold text-emerald-950">
                Format Kurikulum Merdeka SD–SMP–SMA (Fase A–F)
              </div>
              <p className="leading-relaxed text-emerald-900">
                Gunakan template CSV bersarang dengan kolom{" "}
                <code className="rounded bg-emerald-100 px-1.5 py-0.5 font-mono font-semibold">
                  Elemen
                </code>
                ,{" "}
                <code className="rounded bg-emerald-100 px-1.5 py-0.5 font-mono font-semibold">
                  Sub Elemen
                </code>
                ,{" "}
                <code className="rounded bg-emerald-100 px-1.5 py-0.5 font-mono font-semibold">
                  Capaian / Tujuan Pembelajaran (TP)
                </code>
                ,{" "}
                <code className="rounded bg-emerald-100 px-1.5 py-0.5 font-mono font-semibold">
                  Semester
                </code>
                ,{" "}
                <code className="rounded bg-emerald-100 px-1.5 py-0.5 font-mono font-semibold">
                  Subject Group
                </code>{" "}
                (<code>wajib</code>, <code>pilihan</code>, <code>muatan_lokal</code>,{" "}
                <code>kokurikuler</code>, <code>ekstrakurikuler</code>), dan{" "}
                <code className="rounded bg-emerald-100 px-1.5 py-0.5 font-mono font-semibold">
                  Fase
                </code>{" "}
                (<code>A</code>–<code>F</code>).
              </p>
            </div>
          </div>
        )}
      </section>

      {result && (
        <section className="space-y-4 rounded-2xl border border-slate-200 bg-white p-5">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="inline-flex items-center gap-2 text-sm font-bold text-slate-900">
              {hasErrors ? (
                <AlertCircle className="size-4 text-rose-600" />
              ) : (
                <CheckCircle2 className="size-4 text-emerald-600" />
              )}
              <span>
                {result.dry_run ? "Hasil Pratinjau (Belum Disimpan)" : "Hasil Import Final"}
              </span>
            </div>
            {result.dry_run && !hasErrors && (
              <span className="text-xs font-medium text-emerald-700">
                Validasi lolos — klik &ldquo;Import Final&rdquo; untuk menyimpan ke database.
              </span>
            )}
          </div>

          <div className={`grid gap-3 ${result.skipped > 0 ? "sm:grid-cols-5" : "sm:grid-cols-4"}`}>
            <Summary label="Mode" value={result.dry_run ? "Dry-Run" : "Tersimpan"} />
            <Summary label="Tambah" value={result.inserted} />
            <Summary label="Update" value={result.updated} />
            {result.skipped > 0 && <Summary label="Dilewati" value={result.skipped} />}
            <Summary label="Error" value={errorsList.length} tone={hasErrors ? "rose" : "default"} />
          </div>

          {hasErrors && (
            <div className="rounded-xl border border-rose-200 bg-rose-50 p-4">
              <h2 className="mb-2 text-sm font-bold text-rose-900">
                Error per Baris ({errorsList.length})
              </h2>
              <div className="max-h-56 overflow-auto rounded-lg border border-rose-200 bg-white">
                <table className="min-w-full text-left text-xs">
                  <thead className="sticky top-0 bg-rose-50 text-rose-800">
                    <tr>
                      <th className="px-3 py-2 font-semibold">Baris</th>
                      <th className="px-3 py-2 font-semibold">Kolom</th>
                      <th className="px-3 py-2 font-semibold">Keterangan Error</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-rose-100">
                    {errorsList.map((item, idx) => (
                      <tr key={`${item.row}-${item.field}-${idx}`}>
                        <td className="px-3 py-2 font-semibold text-rose-900 tabular-nums">
                          {item.row}
                        </td>
                        <td className="px-3 py-2 font-mono text-rose-800">{item.field}</td>
                        <td className="px-3 py-2 text-rose-700">{item.error}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </div>
          )}

          {previewList.length > 0 && (
            <div className="space-y-1.5">
              <div className="text-xs font-semibold text-slate-500">
                Pratinjau Data ({previewList.length} baris pertama)
              </div>
              <div className="overflow-x-auto rounded-xl border border-slate-200">
                <table className="min-w-full text-left text-xs">
                  <thead className="sticky top-0 bg-slate-50 text-slate-600">
                    <tr>
                      {previewHeaders.map((key) => (
                        <th key={key} className="whitespace-nowrap px-3 py-2 font-semibold">
                          {key}
                        </th>
                      ))}
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-slate-100">
                    {previewList.map((row, idx) => (
                      <tr key={idx} className="hover:bg-slate-50/70">
                        {previewHeaders.map((key) => (
                          <td key={key} className="whitespace-nowrap px-3 py-2 text-slate-700">
                            {row[key] || "-"}
                          </td>
                        ))}
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </div>
          )}
        </section>
      )}
    </div>
  );
}

function Summary({
  label,
  value,
  tone = "default",
}: {
  label: string;
  value: string | number;
  tone?: "default" | "rose";
}) {
  return (
    <div
      className={`rounded-xl border px-4 py-3 ${
        tone === "rose"
          ? "border-rose-200 bg-rose-50"
          : "border-slate-200 bg-slate-50/80"
      }`}
    >
      <div
        className={`text-xs font-semibold uppercase tracking-wide ${
          tone === "rose" ? "text-rose-700" : "text-slate-500"
        }`}
      >
        {label}
      </div>
      <div
        className={`mt-1 text-lg font-bold tabular-nums ${
          tone === "rose" ? "text-rose-900" : "text-slate-900"
        }`}
      >
        {value}
      </div>
    </div>
  );
}
