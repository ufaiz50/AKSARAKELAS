"use client";

import { useState, useEffect, useRef, Fragment, useMemo, type CSSProperties } from "react";
import { createPortal } from "react-dom";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "@/lib/api/client";
import type { EntityId, ListResponse } from "@/types/api";
import { getEntityId } from "@/types/api";
import { FilterableSelect } from "@/components/ui/filterable-select";
import { Modal } from "@/components/ui/modal";
import { getErrorMessage } from "@/components/ui/form-field";
import { useToast } from "@/components/ui/toast-provider";
import { AlertTriangle, Archive, Award, ClipboardCheck, Eye, FileTextIcon, CheckCircleIcon, GraduationCap, LockOpen, PrinterIcon, Loader2Icon, FileText, ChevronDown, ChevronRight, Folder, FolderOpen, RefreshCw, ShieldCheck, Sparkles, UploadCloud, Trash2, Settings2 } from "lucide-react";
import { auth, isAdminLike, isSchoolOversightRole, isStudentOrParent, normalizeRole, type CanonicalRole } from "@/lib/auth";
import type { ClassItem } from "@/types/class";
import type { Teacher } from "@/types/teacher";
import type { School } from "@/types/school";
import { useSchool } from "@/context/school-context";
import type { ReportPaperSize } from "@/types/eraport_v2";
import { P5Workspace, type WorkspaceStudentItem } from "@/components/reports/p5-workspace";
import { ExtracurricularsWorkspace } from "@/components/reports/extracurriculars-workspace";
import { PromotionsWorkspace } from "@/components/reports/promotions-workspace";
import { KurmerChecklistModal, UnlockReportModal } from "@/components/reports/kurmer-checklist-modal";
import { KurmerSnapshotViewer } from "@/components/reports/kurmer-snapshot-viewer";
import { ExportJobsPanel, type ExportClassOption } from "@/components/reports/export-jobs-panel";
import { ReleaseReadinessModal } from "@/components/reports/release-readiness-modal";

type AcademicYearItem = { id?: EntityId; year: string; is_active?: boolean };
type SemesterItem = { id?: EntityId; academic_year_id: EntityId; name: string; order_no: number; is_active?: boolean };
type ReportSummaryStudentRow = {
  student_id: EntityId;
  student_name: string;
  class_id: EntityId;
  class_name: string;
  has_grades?: boolean;
  completed_grades?: number;
  required_grades?: number;
  has_health?: boolean;
  has_attendance?: boolean;
  has_report_note?: boolean;
  has_narratives?: boolean;
  finalized?: boolean;
  completeness_pct?: number;
};
type ReportSummary = {
  academic_year: string;
  semester: number;
  totals: {
    students: number;
    ready_students: number;
    finalized_students: number;
    classes: number;
  };
  classes: Array<{
    class_id: EntityId;
    class_name: string;
    level: string;
    total_students: number;
    ready_students: number;
    finalized_students: number;
    completeness_pct: number;
  }>;
  students?: ReportSummaryStudentRow[];
};
type ClassSummaryRow = ReportSummary["classes"][number];
type ReportChecklistStudent = {
  student_id: EntityId;
  student_name: string;
  complete: boolean;
  missing: string[];
  required_grades: number;
  completed_grades: number;
  checks: Record<string, boolean>;
};
type ReportChecklist = {
  ready_count: number;
  total: number;
  students: ReportChecklistStudent[];
  /** Kategori yang benar-benar dinilai di kelas ini (dari books/assessment groups). */
  assessed_categories?: string[];
};
type ReportStudent = {
  id?: EntityId;
  uuid?: EntityId;
  nama?: string;
  nisn?: string;
  class_id?: EntityId;
  class?: { id?: EntityId; uuid?: EntityId };
  school?: Pick<School, "cover_html" | "cover_docx_name">;
};

/** Master watermark sampul sekolah (gambar A4) beserta pemetaan kelasnya. */
type ReportWatermarkItem = {
  id: string;
  school_id?: string;
  name: string;
  image_data: string;
  class_ids?: string[];
  classes?: Array<{ id?: EntityId; name?: string; level?: string }>;
  created_at?: string;
};

function extractList<T>(raw: unknown): T[] {
  if (Array.isArray(raw)) return raw as T[];
  if (raw && typeof raw === "object" && "data" in raw && Array.isArray((raw as { data: unknown }).data)) {
    return (raw as { data: T[] }).data;
  }
  return [];
}

/* -------------------------------------------------------------------------- */
/*  Cetak rapor per kategori — tipe, helper, dan komponen split-button        */
/* -------------------------------------------------------------------------- */

/** Kode kategori berasal dari master data (dinamis per sekolah). */
type PrintCategoryCode = string;

type ReportPrintCategory = {
  code: PrintCategoryCode;
  label: string;
};

type CategoryPrintVariables = {
  categoryCode: PrintCategoryCode;
  targetId: EntityId;
};

type ToastFn = (message: string, type?: "success" | "error") => void;

/** Nama kategori bersih untuk toast (label dropdown diawali "Cetak "). */
function categoryLabel(code: PrintCategoryCode, categories: readonly ReportPrintCategory[]): string {
  const label = categories.find((category) => category.code === code)?.label ?? "Kategori";
  return label.replace(/^Cetak\s+/, "");
}

/**
 * Alias kode kategori: kode di `assessed_categories` (berasal dari books) dan
 * kode di master `report_categories` tidak selalu sama persis. Grup di bawah
 * menyatukan kode-kode yang merujuk ke kategori rapor yang sama.
 */
const CATEGORY_CODE_ALIASES: Readonly<Record<string, readonly string[]>> = {
  local_content: ["local_content", "mulok", "muatan_lokal"],
  kokurikuler: ["kokurikuler", "p5", "ppra"],
  extracurricular: ["extracurricular", "ekstrakurikuler"],
  foundation_element: ["foundation_element", "elemen_fase_pondasi"],
};

/** Ubah kode apa pun menjadi kode kanonik untuk perbandingan (case-insensitive). */
function canonicalCategoryCode(code: string): string {
  const key = code.trim().toLowerCase();
  for (const [canonical, aliases] of Object.entries(CATEGORY_CODE_ALIASES)) {
    if (aliases.includes(key)) return canonical;
  }
  return key;
}

/**
 * Hanya kategori yang benar-benar dinilai di kelas ini yang boleh muncul di
 * dropdown cetak. `foundation_element` sudah dibuang dari `printCategories`
 * karena tercakup oleh tombol utama "Cetak Rapor".
 * Kembalikan `[]` bila tidak ada kategori tambahan → split button otomatis
 * tampil sebagai satu tombol polos tanpa chevron.
 */
function filterAssessedPrintCategories(
  categories: readonly ReportPrintCategory[],
  assessedCategories: readonly string[],
): ReportPrintCategory[] {
  if (assessedCategories.length === 0) return [];
  const assessed = new Set(assessedCategories.map(canonicalCategoryCode));
  return categories.filter((category) => assessed.has(canonicalCategoryCode(category.code)));
}

/**
 * Membuka Blob PDF di tab baru melalui wrapper HTML: judul tab memakai nama
 * file yang mudah dibaca, dan tombol unduh menyimpan file dengan nama yang
 * sama (bukan nama UUID dari object URL). Object URL dipertahankan 5 menit
 * agar guru sempat membaca rapor sebelum menekan "Simpan / Unduh PDF".
 */
async function openPdfBlob(data: Blob, filename = "Rapor_Siswa.pdf"): Promise<void> {
  const safeName = filename.replace(/[^a-zA-Z0-9._-\s()]/g, "_").replace(/\s+/g, "_").replace(/_+/g, "_");
  const finalName = safeName.toLowerCase().endsWith(".pdf") ? safeName : `${safeName}.pdf`;
  const pdfBlob = data.type === "application/pdf" ? data : new Blob([data], { type: "application/pdf" });
  const pdfUrl = URL.createObjectURL(pdfBlob);

  // `finalName` sudah disanitasi (karakter khusus diubah jadi "_") sehingga
  // aman disisipkan ke atribut HTML di bawah.
  const wrapperHtml = `<!doctype html>
<html lang="id">
<head>
  <meta charset="utf-8"/>
  <title>${finalName.replace(/\.pdf$/i, "")}</title>
  <style>
    * { box-sizing: border-box; margin: 0; padding: 0; }
    html, body { width: 100%; height: 100%; overflow: hidden; background: #1e293b; font-family: system-ui, -apple-system, sans-serif; }
    .bar { height: 44px; background: #0f172a; color: #f8fafc; display: flex; align-items: center; justify-content: space-between; padding: 0 16px; border-bottom: 1px solid #334155; }
    .title { font-size: 13px; font-weight: 600; color: #e2e8f0; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
    .btn { display: inline-flex; align-items: center; gap: 6px; background: #C2410C; color: #fff; text-decoration: none; font-size: 12.5px; font-weight: 700; padding: 6px 14px; border-radius: 8px; transition: background 0.15s; }
    .btn:hover { background: #9A3412; }
    embed { width: 100%; height: calc(100% - 44px); border: none; display: block; }
  </style>
</head>
<body>
  <div class="bar">
    <div class="title">📄 ${finalName}</div>
    <a class="btn" href="${pdfUrl}" download="${finalName}">⬇ Simpan / Unduh PDF</a>
  </div>
  <embed src="${pdfUrl}" type="application/pdf" />
</body>
</html>`;
  const htmlBlob = new Blob([wrapperHtml], { type: "text/html; charset=utf-8" });
  const wrapperUrl = URL.createObjectURL(htmlBlob);
  window.open(wrapperUrl, "_blank");
  setTimeout(() => {
    URL.revokeObjectURL(wrapperUrl);
    URL.revokeObjectURL(pdfUrl);
  }, 300_000);
}

/** Mengambil nama file dari header Content-Disposition bila tersedia. */
function extractFilenameFromDisposition(disposition: unknown): string | null {
  if (typeof disposition !== "string" || !disposition.trim()) return null;
  const utf8Match = /filename\*=UTF-8''([^;\r\n]+)/i.exec(disposition);
  if (utf8Match?.[1]) {
    try {
      const decoded = decodeURIComponent(utf8Match[1].trim().replace(/^["']|["']$/g, ""));
      const base = decoded.split(/[\\/]/).pop()?.trim();
      if (base) return base;
    } catch {
      // Fallback to standard filename="..."
    }
  }
  const plainMatch = /filename=(?:"([^"]+)"|([^;\r\n]+))/i.exec(disposition);
  const raw = (plainMatch?.[1] ?? plainMatch?.[2])?.trim();
  if (!raw) return null;
  const base = raw.split(/[\\/]/).pop()?.trim();
  return base || null;
}

/** Mengambil pesan error dari response Blob (JSON) maupun payload JSON biasa. */
function showPdfErrorToast(error: unknown, fallback: string, showToast: ToastFn): void {
  const data = (error as { response?: { data?: unknown } })?.response?.data;
  if (data instanceof Blob && data.type.includes("json")) {
    void data.text().then((text) => {
      try {
        const parsed = JSON.parse(text) as { message?: string; error?: string };
        showToast(parsed.message ?? parsed.error ?? fallback, "error");
      } catch {
        showToast(fallback, "error");
      }
    });
    return;
  }
  if (data && typeof data === "object" && ("message" in data || "error" in data)) {
    const obj = data as { message?: unknown; error?: unknown };
    const msg = typeof obj.message === "string" && obj.message ? obj.message : typeof obj.error === "string" && obj.error ? obj.error : null;
    if (msg) {
      showToast(msg, "error");
      return;
    }
  }
  showToast(fallback, "error");
}

/** Hitung posisi `fixed` menu agar always-on-top dan tidak terpotong view. */
function getMenuPosition(toggle: HTMLButtonElement, itemCount: number): CSSProperties {
  const rect = toggle.getBoundingClientRect();
  const width = 272;
  const estimatedHeight = 44 + itemCount * 38 + 8;
  let top = rect.bottom + 6;
  if (top + estimatedHeight > window.innerHeight && rect.top - estimatedHeight - 6 > 0) {
    top = rect.top - estimatedHeight - 6;
  }
  const left = Math.max(8, Math.min(rect.right - width, window.innerWidth - width - 8));
  return { position: "fixed", top: Math.max(8, top), left, width, zIndex: 1000 };
}

type CategoryPrintSplitButtonProps = {
  /** Daftar kategori rapor tambahan (sudah tanpa foundation_element). */
  categories: readonly ReportPrintCategory[];
  /** Aksi tombol utama (rapor lengkap). */
  onPrintFull: () => void;
  /** Aksi item kategori pada menu dropdown. */
  onPrintCategory: (code: PrintCategoryCode) => void;
  /** `"full"` | kode kategori | `null` — menandakan aksi yang sedang berjalan. */
  pendingKey: string | null;
  fullTitle?: string;
  label?: string;
  /** Mode ringkas (ikon saja) untuk bilah aksi tabel kelas. */
  compact?: boolean;
};

/**
 * Split button "Cetak Rapor" + dropdown kategori.
 *
 * Menu dirender melalui portal dengan positioning `fixed` agar tidak terpotong
 * oleh container `overflow-x-auto` pada tabel, ditutup saat klik di luar / Escape,
 * dan menampilkan spinner pada aksi yang sedang berjalan.
 */
function CategoryPrintSplitButton({
  categories,
  onPrintFull,
  onPrintCategory,
  pendingKey,
  fullTitle = "Cetak Rapor Lengkap",
  label = "Cetak Rapor",
  compact = false,
}: CategoryPrintSplitButtonProps) {
  const hasCategoryMenu = categories.length > 0;
  const [open, setOpen] = useState(false);
  const [menuStyle, setMenuStyle] = useState<CSSProperties>({});
  const containerRef = useRef<HTMLDivElement>(null);
  const toggleRef = useRef<HTMLButtonElement>(null);
  const menuRef = useRef<HTMLDivElement>(null);

  const isBusy = pendingKey !== null;

  // Tanpa kategori tambahan, sembunyikan chevron dan tutup menu bila sedang terbuka.
  useEffect(() => {
    if (!hasCategoryMenu) setOpen(false);
  }, [hasCategoryMenu]);

  // Posisikan menu portaled relatif terhadap tombol toggle dengan clamp viewport.
  useEffect(() => {
    if (!open) return;
    const positionMenu = () => {
      if (toggleRef.current) setMenuStyle(getMenuPosition(toggleRef.current, categories.length));
    };
    positionMenu();
    window.addEventListener("resize", positionMenu);
    window.addEventListener("scroll", positionMenu, true);
    return () => {
      window.removeEventListener("resize", positionMenu);
      window.removeEventListener("scroll", positionMenu, true);
    };
  }, [open, categories.length]);

  // Tutup saat klik di luar (termasuk menu portaled) atau tombol Escape.
  useEffect(() => {
    if (!open) return;
    const onPointerDown = (event: MouseEvent | TouchEvent) => {
      const target = event.target as Node;
      if (containerRef.current?.contains(target) || menuRef.current?.contains(target)) return;
      setOpen(false);
    };
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === "Escape") setOpen(false);
    };
    document.addEventListener("mousedown", onPointerDown);
    document.addEventListener("touchstart", onPointerDown);
    document.addEventListener("keydown", onKeyDown);
    return () => {
      document.removeEventListener("mousedown", onPointerDown);
      document.removeEventListener("touchstart", onPointerDown);
      document.removeEventListener("keydown", onKeyDown);
    };
  }, [open]);

  return (
    <div ref={containerRef} className="inline-flex">
      <div className="inline-flex overflow-hidden rounded-lg">
        <button
          type="button"
          title={fullTitle}
          disabled={isBusy}
          onClick={() => { setOpen(false); onPrintFull(); }}
          className={`inline-flex items-center justify-center gap-1.5 bg-indigo-50 font-semibold text-indigo-700 transition-colors duration-150 hover:bg-indigo-100 disabled:cursor-not-allowed disabled:opacity-50 ${compact ? "h-9 w-9" : "min-h-11 md:min-h-0 px-3 py-1.5 text-xs"}`}
        >
          {isBusy ? (
            <Loader2Icon className={compact ? "size-4 animate-spin" : "size-3.5 animate-spin"} />
          ) : compact ? (
            <FileTextIcon className="size-4" />
          ) : (
            <PrinterIcon className="size-3.5" />
          )}
          {!compact && <span>{label}</span>}
        </button>
        {hasCategoryMenu && (
          <button
            ref={toggleRef}
            type="button"
            aria-label="Pilih kategori rapor"
            aria-haspopup="menu"
            aria-expanded={open}
            title="Cetak per kategori"
            disabled={isBusy}
            onClick={() => {
              // Hitung posisi sebelum membuka agar menu tidak berkedip di pojok.
              if (!open && toggleRef.current) {
                setMenuStyle(getMenuPosition(toggleRef.current, categories.length));
              }
              setOpen((value) => !value);
            }}
            className={`inline-flex items-center justify-center border-l border-indigo-200 bg-indigo-50 text-indigo-700 transition-colors duration-150 hover:bg-indigo-100 disabled:cursor-not-allowed disabled:opacity-50 ${compact ? "h-9 w-6" : "min-h-11 md:min-h-0 px-2.5 py-1.5"}`}
          >
            <ChevronDown className={`size-3.5 transition-transform duration-150 ${open ? "rotate-180" : ""}`} />
          </button>
        )}
      </div>

      {open && hasCategoryMenu && typeof document !== "undefined"
        ? createPortal(
            <div
              ref={menuRef}
              role="menu"
              aria-label="Cetak rapor per kategori"
              style={menuStyle}
              className="overflow-hidden rounded-xl border border-[#E7DFD3] bg-white shadow-xl ring-1 ring-slate-100"
            >
              <div className="border-b border-slate-100 bg-slate-50/80 px-3 py-2 text-[10px] font-bold uppercase tracking-wider text-slate-500">
                Cetak per Kategori
              </div>
              <div className="p-1.5">
                {categories.map((category) => {
                  const categoryPending = pendingKey === category.code;
                  return (
                    <button
                      key={category.code}
                      type="button"
                      role="menuitem"
                      disabled={isBusy}
                      onClick={() => { setOpen(false); onPrintCategory(category.code); }}
                      className="flex w-full items-center gap-2.5 rounded-lg px-2.5 py-2 text-left text-xs font-medium text-slate-700 transition-colors duration-150 hover:bg-indigo-50 hover:text-indigo-700 disabled:cursor-not-allowed disabled:opacity-60"
                    >
                      <FileTextIcon aria-hidden="true" className="size-4 shrink-0 text-indigo-500" />
                      <span className="flex-1">{category.label}</span>
                      {categoryPending ? <Loader2Icon className="size-3.5 shrink-0 animate-spin text-indigo-600" /> : null}
                    </button>
                  );
                })}
              </div>
            </div>,
            document.body,
          )
        : null}
    </div>
  );
}

type ReportsTabKey = "raport" | "p5" | "ekskul" | "promotions" | "sampul";

export default function ReportsPage() {
  const { selectedSchoolId, isSdSmpSma, schoolJenjang } = useSchool();
  const { showToast } = useToast();
  const queryClient = useQueryClient();
  const claims = auth.getClaims();
  const role = normalizeRole(claims?.role);
  const currentUsername = claims?.username;
  const currentUserId = claims?.user_id;
  const isPortalUser = isStudentOrParent(role);
  const canManageCoverTemplate = isAdminLike(role);
  const canFetchReportCategories = isAdminLike(role) && !isSdSmpSma;
  const canFetchTeachers = Boolean(role) && !isPortalUser;
  const canUnlockReports = role === "super_admin" || role === "admin";
  const canFinalizeLegacyClass = isAdminLike(role);
  const canUseReleaseOps = isSchoolOversightRole(role) || role === "wali_kelas";
  const showSdSmpSmaReleaseToolbar = isSdSmpSma && !isPortalUser && canUseReleaseOps;

  const [academicYearID, setAcademicYearID] = useState<EntityId | "">("");
  const [semesterID, setSemesterID] = useState<EntityId | "">("");
  const [activeTab, setActiveTab] = useState<ReportsTabKey>("raport");
  const [paperSize, setPaperSize] = useState<ReportPaperSize>("a4");
  const [selectedWorkspaceClassId, setSelectedWorkspaceClassId] = useState<string>("");
  const [expandedClasses, setExpandedClasses] = useState<Set<EntityId>>(new Set());

  // Fase 4 Slice 4.2: Bulk Export (ZIP / Leger Excel) & 4-Gate Release Readiness
  const [exportPanelOpen, setExportPanelOpen] = useState(false);
  const [exportSelectedClassId, setExportSelectedClassId] = useState<string>("");
  const [readinessModalOpen, setReadinessModalOpen] = useState(false);
  const [readinessInitialClassId, setReadinessInitialClassId] = useState<string>("");
  const exportPanelRef = useRef<HTMLDivElement>(null);

  // Kurikulum Merdeka modals (Checklist/Finalisasi & Native Snapshot v2 Viewer)
  const [checklistModalClass, setChecklistModalClass] = useState<{
    classId: EntityId;
    className: string;
    canFinalize: boolean;
  } | null>(null);
  const [snapshotPreviewTarget, setSnapshotPreviewTarget] = useState<{
    studentId: EntityId;
    studentName: string;
  } | null>(null);

  // State master watermark sampul (dipakai oleh modal di tab "Sampul & Biodata").
  const [coverTemplateOpen, setCoverTemplateOpen] = useState(false);
  const [newWmName, setNewWmName] = useState("");
  const [newWmImageData, setNewWmImageData] = useState("");
  const [newWmFileName, setNewWmFileName] = useState("");
  const [newWmClassIds, setNewWmClassIds] = useState<string[]>([]);
  const [deleteWmTarget, setDeleteWmTarget] = useState<ReportWatermarkItem | null>(null);
  const wmFileInputRef = useRef<HTMLInputElement>(null);

  const isKurmerWorkspaceTab =
    isSdSmpSma && !isPortalUser && (activeTab === "p5" || activeTab === "ekskul" || activeTab === "promotions");

  const toggleClass = (classId: EntityId) => {
    setExpandedClasses((prev) => {
      const next = new Set(prev);
      if (next.has(classId)) next.delete(classId);
      else next.add(classId);
      return next;
    });
  };

  // Master kategori rapor sekolah — khusus admin/super_admin PAUD legacy (backend RequireRoles).
  const reportCategoriesQ = useQuery({
    queryKey: ["report-categories-lookup", selectedSchoolId, role ?? "", currentUsername ?? ""],
    enabled: canFetchReportCategories,
    queryFn: async () =>
      (await api.get<{ data: { id: string; code: string; name: string }[] }>(
        "/report-categories" + (selectedSchoolId ? "?school_id=" + selectedSchoolId : ""),
      )).data.data,
  });

  // foundation_element sudah dicakup tombol utama "Cetak Rapor".
  const printCategories = useMemo<ReportPrintCategory[]>(
    () =>
      (reportCategoriesQ.data ?? [])
        .filter((category) => category.code !== "foundation_element")
        .map((category) => ({
          code: category.code,
          label: "Cetak " + category.name,
        })),
    [reportCategoriesQ.data],
  );

  const yearsQ = useQuery({ queryKey: ["academic-years-lookup", selectedSchoolId, currentUsername ?? ""], queryFn: async () => (await api.get<ListResponse<AcademicYearItem>>(`/academic-years?offset=0&limit=200${selectedSchoolId ? `&school_id=${selectedSchoolId}` : ""}`)).data });
  const semestersQ = useQuery({ queryKey: ["semesters-lookup", selectedSchoolId, currentUsername ?? ""], queryFn: async () => (await api.get<ListResponse<SemesterItem>>(`/semesters?offset=0&limit=200${selectedSchoolId ? `&school_id=${selectedSchoolId}` : ""}`)).data });

  const yearList = useMemo(() => extractList<AcademicYearItem>(yearsQ.data), [yearsQ.data]);
  const semesterList = useMemo(() => extractList<SemesterItem>(semestersQ.data), [semestersQ.data]);

  // Auto-select the active academic year (fallback: most recent) and the active
  // semester of that year synchronously, so the summary and class accordion are
  // never blank once the lookup queries resolve. Teacher choices still win.
  const activeYear = yearList.find((y) => y.is_active) ?? yearList[yearList.length - 1];
  const effectiveYearID = academicYearID || (activeYear ? getEntityId(activeYear) : "");

  const semestersForYear = useMemo(
    () => semesterList
      .filter((s) => String(s.academic_year_id) === String(effectiveYearID))
      .sort((a, b) => a.order_no - b.order_no),
    [semesterList, effectiveYearID]
  );
  const activeSem = semestersForYear.find((s) => s.is_active) ?? semestersForYear[0];
  const effectiveSemID = semesterID || (activeSem ? getEntityId(activeSem) : "");

  const selectedYear = yearList.find((y) => String(getEntityId(y)) === String(effectiveYearID));
  const selectedSemester = semesterList.find((s) => String(getEntityId(s)) === String(effectiveSemID));
  const semesterNumber = selectedSemester?.order_no;
  const academicYearValue = selectedYear?.year;

  const reportSummaryQ = useQuery({
    queryKey: ["reports-summary", selectedSchoolId, role ?? "", currentUsername ?? "", academicYearValue, semesterNumber],
    enabled: !!academicYearValue && !!semesterNumber,
    queryFn: async () => {
      const res = await api.get<{ data: ReportSummary }>("/reports/summary", { params: { academic_year: academicYearValue, semester: semesterNumber, ...(selectedSchoolId ? { school_id: selectedSchoolId } : {}) } });
      return res.data.data;
    },
  });

  const classSummary = useMemo(() => {
    const list = reportSummaryQ.data?.classes ?? [];
    return [...list].sort((a, b) => (a.class_name || "").localeCompare(b.class_name || "", undefined, { numeric: true }));
  }, [reportSummaryQ.data?.classes]);

  const portalStudents = useMemo(() => {
    const list = reportSummaryQ.data?.students ?? [];
    return [...list].sort((a, b) =>
      (a.student_name || "").localeCompare(b.student_name || "", "id-ID", { numeric: true }),
    );
  }, [reportSummaryQ.data?.students]);

  const classesQuery = useQuery({
    queryKey: ["classes-lookup", selectedSchoolId, role ?? "", currentUsername ?? ""],
    enabled:
      activeTab === "sampul" ||
      (coverTemplateOpen && canManageCoverTemplate) ||
      (isSdSmpSma && !isPortalUser),
    queryFn: async () => (await api.get<ListResponse<ClassItem>>(`/classes?offset=0&limit=200${selectedSchoolId ? `&school_id=${selectedSchoolId}` : ""}`)).data,
  });
  const teachersQuery = useQuery({
    queryKey: ["teachers-lookup", selectedSchoolId, role ?? "", currentUsername ?? ""],
    enabled:
      canFetchTeachers &&
      (activeTab === "sampul" || (isSdSmpSma && role === "wali_kelas")),
    queryFn: async () => (await api.get<ListResponse<Teacher>>(`/teachers?offset=0&limit=300&fields=summary${selectedSchoolId ? `&school_id=${selectedSchoolId}` : ""}`)).data,
  });
  const allStudentsQ = useQuery({
    queryKey: ["students-lookup", selectedSchoolId, role ?? "", currentUsername ?? ""],
    enabled: activeTab === "sampul" || isKurmerWorkspaceTab,
    queryFn: async () => (await api.get<ListResponse<ReportStudent>>(`/students?offset=0&limit=1000&fields=summary${selectedSchoolId ? `&school_id=${selectedSchoolId}` : ""}`)).data,
  });

  const classList = useMemo(() => extractList<ClassItem>(classesQuery.data), [classesQuery.data]);
  const teacherList = useMemo(() => extractList<Teacher>(teachersQuery.data), [teachersQuery.data]);
  const allStudentList = useMemo(() => extractList<ReportStudent>(allStudentsQ.data), [allStudentsQ.data]);

  const currentTeacherId = useMemo(() => {
    if (currentUserId) return String(currentUserId);
    if (!currentUsername) return "";
    const me = teacherList.find((t) => t.username === currentUsername);
    return me ? String(getEntityId(me)) : "";
  }, [currentUserId, currentUsername, teacherList]);

  const classById = useMemo(
    () => new Map(classList.map((cls) => [String(getEntityId(cls)), cls])),
    [classList],
  );

  // Admin / Super Admin dapat mengelola semua kelas; Wali Kelas hanya untuk rombel walinya sendiri.
  const canManageHomeroomForClass = (classId: EntityId): boolean => {
    if (isAdminLike(role)) return true;
    if (role !== "wali_kelas") return false;
    const cls = classById.get(String(classId));
    if (!cls || !cls.homeroom_teacher_id) return false;
    const hrId = String(cls.homeroom_teacher_id);
    if (currentTeacherId && hrId === currentTeacherId) return true;
    if (cls.homeroom_teacher?.username && currentUsername && cls.homeroom_teacher.username === currentUsername) {
      return true;
    }
    return false;
  };

  // Master watermark sampul — dipakai tabel kelas staff dan modal mapping admin.
  const watermarksQ = useQuery({
    queryKey: ["report-watermarks", selectedSchoolId, currentUsername ?? ""],
    enabled: !isPortalUser && (activeTab === "sampul" || (coverTemplateOpen && canManageCoverTemplate)),
    queryFn: async () => (await api.get<ListResponse<ReportWatermarkItem>>("/report-watermarks")).data,
  });
  const watermarks = extractList<ReportWatermarkItem>(watermarksQ.data);

  const classesToShowMaster = useMemo(() => {
    let list = classList;
    if (role !== "super_admin" && role !== "admin" && !isPortalUser && currentUsername) {
      const me = teacherList.find((t) => t.username === currentUsername);
      if (me) {
        list = list.filter((c) => c.homeroom_teacher_id === getEntityId(me));
      }
    }
    return [...list].sort((a, b) => a.name.localeCompare(b.name, undefined, { numeric: true }));
  }, [classList, role, isPortalUser, currentUsername, teacherList]);

  // Daftar kelas untuk tab P5 / Ekstrakurikuler / Kenaikan
  const kurmerWorkspaceClasses = useMemo(() => {
    const base = classList.length > 0 ? classList : [];
    const sorted = [...base].sort((a, b) => a.name.localeCompare(b.name, undefined, { numeric: true }));
    if (role === "wali_kelas") {
      const homeroomOnly = sorted.filter((c) => canManageHomeroomForClass(getEntityId(c)));
      if (homeroomOnly.length > 0) return homeroomOnly;
    }
    return sorted;
  }, [classList, role, currentTeacherId, currentUsername]);

  // Daftar kelas yang dapat diekspor (ZIP/Leger) & dievaluasi kesiapan rilisnya.
  // Oversight (super_admin/admin/kepsek) melihat semua rombel; wali_kelas hanya rombel binaannya.
  const exportClassOptions = useMemo<ExportClassOption[]>(() => {
    if (!showSdSmpSmaReleaseToolbar) return [];
    const summaryById = new Map(classSummary.map((c) => [String(c.class_id), c]));
    if (classSummary.length > 0) {
      const filteredSummary =
        role === "wali_kelas" && classList.length > 0
          ? classSummary.filter((c) => canManageHomeroomForClass(c.class_id))
          : classSummary;
      const source = filteredSummary.length > 0 ? filteredSummary : classSummary;
      return source.map((c) => ({
        id: String(c.class_id),
        name: c.class_name,
        level: c.level,
        finalizedStudents: c.finalized_students,
        totalStudents: c.total_students,
      }));
    }
    return kurmerWorkspaceClasses.map((cls) => {
      const id = String(getEntityId(cls));
      const sum = summaryById.get(id);
      return {
        id,
        name: cls.name,
        level: cls.level,
        finalizedStudents: sum?.finalized_students,
        totalStudents: sum?.total_students,
      };
    });
  }, [showSdSmpSmaReleaseToolbar, classSummary, role, classList, kurmerWorkspaceClasses, currentTeacherId, currentUsername]);

  const handleQuickExportClass = (classId: EntityId) => {
    setExportSelectedClassId(String(classId));
    setExportPanelOpen(true);
    window.setTimeout(() => {
      exportPanelRef.current?.scrollIntoView({ behavior: "smooth", block: "nearest" });
    }, 60);
  };

  const effectiveWorkspaceClassId = useMemo(() => {
    if (
      selectedWorkspaceClassId &&
      kurmerWorkspaceClasses.some((c) => String(getEntityId(c)) === selectedWorkspaceClassId)
    ) {
      return selectedWorkspaceClassId;
    }
    const first = kurmerWorkspaceClasses[0];
    return first ? String(getEntityId(first)) : "";
  }, [kurmerWorkspaceClasses, selectedWorkspaceClassId]);

  const activeWorkspaceClass = useMemo(
    () =>
      kurmerWorkspaceClasses.find((c) => String(getEntityId(c)) === effectiveWorkspaceClassId) ??
      null,
    [kurmerWorkspaceClasses, effectiveWorkspaceClassId],
  );

  // Enrollments for selected Kurmer workspace class (P5 / Ekskul / Kenaikan)
  const workspaceEnrollmentsQ = useQuery({
    queryKey: [
      "enrollments",
      effectiveWorkspaceClassId,
      semesterNumber,
      academicYearValue,
      selectedSchoolId ?? "",
    ],
    enabled: Boolean(
      isKurmerWorkspaceTab && effectiveWorkspaceClassId && semesterNumber && academicYearValue,
    ),
    queryFn: async () => {
      const res = await api.get<ListResponse<{ id?: EntityId; student_id: EntityId; class_id: EntityId }>>(
        "/enrollments",
        {
          params: {
            limit: 500,
            offset: 0,
            class_id: effectiveWorkspaceClassId,
            semester: semesterNumber,
            academic_year: academicYearValue,
            is_active: true,
          },
        },
      );
      return res.data;
    },
  });

  const workspaceStudents = useMemo<WorkspaceStudentItem[]>(() => {
    const enrolls = extractList<{ student_id: EntityId }>(workspaceEnrollmentsQ.data);
    const byId = new Map(allStudentList.map((s) => [String(getEntityId(s)), s]));
    const list: WorkspaceStudentItem[] = [];
    const seen = new Set<string>();
    for (const e of enrolls) {
      const sid = String(e.student_id);
      if (seen.has(sid)) continue;
      seen.add(sid);
      const st = byId.get(sid);
      if (st) {
        list.push({ id: sid, nama: st.nama || "Siswa", nisn: st.nisn });
      }
    }
    if (list.length === 0 && effectiveWorkspaceClassId) {
      for (const st of allStudentList) {
        if (
          String(st.class_id) === effectiveWorkspaceClassId ||
          (st.class && String(getEntityId(st.class)) === effectiveWorkspaceClassId)
        ) {
          const sid = String(getEntityId(st));
          if (!seen.has(sid)) {
            seen.add(sid);
            list.push({ id: sid, nama: st.nama || "Siswa", nisn: st.nisn });
          }
        }
      }
    }
    return list.sort((a, b) => a.nama.localeCompare(b.nama, "id-ID"));
  }, [workspaceEnrollmentsQ.data, allStudentList, effectiveWorkspaceClassId]);

  const finalizedStudentIdsByClass = useMemo(() => {
    const map = new Map<string, Set<string>>();
    for (const row of reportSummaryQ.data?.students ?? []) {
      if (!row.finalized) continue;
      const cid = String(row.class_id);
      const set = map.get(cid) ?? new Set<string>();
      set.add(String(row.student_id));
      map.set(cid, set);
    }
    return map;
  }, [reportSummaryQ.data?.students]);

  const activeWorkspaceLockedStudentIds = useMemo(() => {
    const fromSummary = finalizedStudentIdsByClass.get(effectiveWorkspaceClassId);
    if (fromSummary && fromSummary.size > 0) return fromSummary;
    const summaryCls = classSummary.find(
      (c) => String(c.class_id) === effectiveWorkspaceClassId,
    );
    if (
      summaryCls &&
      summaryCls.total_students > 0 &&
      summaryCls.finalized_students >= summaryCls.total_students
    ) {
      return new Set(workspaceStudents.map((s) => s.id));
    }
    return new Set<string>();
  }, [finalizedStudentIdsByClass, effectiveWorkspaceClassId, classSummary, workspaceStudents]);

  // Reset tab if switching away from SD/SMP/SMA school
  useEffect(() => {
    if (!isSdSmpSma && (activeTab === "p5" || activeTab === "ekskul" || activeTab === "promotions")) {
      setActiveTab("raport");
    }
  }, [isSdSmpSma, activeTab]);

  // Auto-expand kelas pertama (sekali per tab) agar daftar siswa langsung terlihat
  // di HP tanpa klik tambahan. Pilihan manual guru tetap menang.
  const autoExpandedRef = useRef<{ raport: boolean; sampul: boolean }>({ raport: false, sampul: false });
  useEffect(() => {
    if (activeTab !== "raport" && activeTab !== "sampul") return;
    const ids: EntityId[] =
      activeTab === "raport"
        ? classSummary.map((row) => row.class_id)
        : classesToShowMaster.map((row) => getEntityId(row));
    if (ids.length === 0 || autoExpandedRef.current[activeTab]) return;
    autoExpandedRef.current[activeTab] = true;
    setExpandedClasses((prev) => (prev.size > 0 ? prev : new Set<EntityId>([ids[0]])));
  }, [activeTab, classSummary, classesToShowMaster]);

  /* ------------------------------------------------------------------------ */
  /*  Master watermark sampul + mapping kelas — Admin Sekolah / Super Admin    */
  /* ------------------------------------------------------------------------ */

  const invalidateWatermarkQueries = () => {
    queryClient.invalidateQueries({ queryKey: ["report-watermarks"] });
    queryClient.invalidateQueries({ queryKey: ["classes"] });
    queryClient.invalidateQueries({ queryKey: ["classes-lookup"] });
  };

  const handleWatermarkFile = (file: File) => {
    const reader = new FileReader();
    reader.onload = () => {
      setNewWmImageData(typeof reader.result === "string" ? reader.result : "");
      setNewWmFileName(file.name);
    };
    reader.readAsDataURL(file);
  };

  const createWatermarkMutation = useMutation({
    mutationFn: async () => {
      await api.post("/report-watermarks", {
        name: newWmName.trim(),
        image_data: newWmImageData,
        class_ids: newWmClassIds,
      });
    },
    onSuccess: () => {
      invalidateWatermarkQueries();
      setNewWmName("");
      setNewWmImageData("");
      setNewWmFileName("");
      setNewWmClassIds([]);
      if (wmFileInputRef.current) wmFileInputRef.current.value = "";
      showToast("Watermark berhasil disimpan", "success");
    },
    onError: (error: unknown) => showToast(getErrorMessage(error, "Gagal menyimpan watermark"), "error"),
  });

  const updateWatermarkMutation = useMutation({
    mutationFn: async (input: { id: string; name: string; class_ids: string[] }) => {
      await api.put(`/report-watermarks/${input.id}`, { name: input.name, class_ids: input.class_ids });
    },
    onSuccess: () => {
      invalidateWatermarkQueries();
      showToast("Mapping kelas diperbarui", "success");
    },
    onError: (error: unknown) => showToast(getErrorMessage(error, "Gagal memperbarui watermark"), "error"),
  });

  const deleteWatermarkMutation = useMutation({
    mutationFn: async (id: string) => {
      await api.delete(`/report-watermarks/${id}`);
    },
    onSuccess: () => {
      invalidateWatermarkQueries();
      showToast("Watermark dihapus", "success");
    },
    onError: (error: unknown) => showToast(getErrorMessage(error, "Gagal menghapus watermark"), "error"),
  });

  return (
    <div className="space-y-6">
      <div className="flex flex-col gap-4 lg:flex-row lg:items-end lg:justify-between">
        <div>
          <div className="flex flex-wrap items-center gap-2">
            <h1 className="font-display text-2xl font-bold tracking-tight text-[#1C1917]">
              {role === "siswa"
                ? "Rapor Saya"
                : role === "orang_tua"
                  ? "Rapor Anak"
                  : isSdSmpSma
                    ? "E-Raport Kurikulum Merdeka"
                    : "Cetak Rapor"}
            </h1>
            {isSdSmpSma && schoolJenjang && (
              <span className="inline-flex rounded-full bg-[#FFF3EB] px-2.5 py-0.5 text-xs font-bold text-[#9A3412] ring-1 ring-[#FDBA74]">
                Jenjang {schoolJenjang}
              </span>
            )}
          </div>
          <p className="mt-1 text-sm text-[#57534E]">
            {role === "wali_kelas" || role === "guru_mapel"
              ? isSdSmpSma
                ? "Kelola P5, ekstrakurikuler, keputusan kenaikan/kelulusan, finalisasi snapshot SHA-256, dan cetak A4/F4."
                : "Kelola dan cetak rapor per kelas berdasarkan tahun ajaran. Anda hanya dapat melihat kelas yang Anda ampu."
              : role === "siswa"
                ? "Pratinjau dan unduh rapor resmi Anda per semester."
                : role === "orang_tua"
                  ? "Pratinjau dan unduh rapor resmi anak yang tertaut dengan akun Anda."
                  : isSdSmpSma
                    ? "Kelola E-Raport SD–SMP–SMA seluruh kelas: P5, Ekstrakurikuler, Kenaikan/Kelulusan, Finalisasi & Cetak A4/F4."
                    : "Kelola dan cetak rapor seluruh kelas di sekolah berdasarkan tahun ajaran."}
          </p>
        </div>

        {/* Workspace Tab Bar — Terracotta & Kertas Gading */}
        <div className="flex flex-wrap gap-1 rounded-xl border border-[#E7DFD3] bg-[#F4EDE2] p-1">
          <button
            type="button"
            onClick={() => setActiveTab("raport")}
            className={`inline-flex items-center gap-1.5 rounded-lg px-3.5 py-2 text-xs font-semibold transition-all sm:text-sm ${
              activeTab === "raport"
                ? "bg-white text-[#C2410C] shadow-xs"
                : "text-[#57534E] hover:text-[#1C1917]"
            }`}
          >
            <ClipboardCheck className="size-3.5" />
            {isSdSmpSma && !isPortalUser ? "Rapor & Finalisasi" : "Isi Rapor"}
          </button>

          {isSdSmpSma && !isPortalUser && (
            <>
              <button
                type="button"
                onClick={() => setActiveTab("p5")}
                className={`inline-flex items-center gap-1.5 rounded-lg px-3.5 py-2 text-xs font-semibold transition-all sm:text-sm ${
                  activeTab === "p5"
                    ? "bg-white text-[#C2410C] shadow-xs"
                    : "text-[#57534E] hover:text-[#1C1917]"
                }`}
              >
                <Sparkles className="size-3.5" />
                Kokurikuler / P5
              </button>
              <button
                type="button"
                onClick={() => setActiveTab("ekskul")}
                className={`inline-flex items-center gap-1.5 rounded-lg px-3.5 py-2 text-xs font-semibold transition-all sm:text-sm ${
                  activeTab === "ekskul"
                    ? "bg-white text-[#C2410C] shadow-xs"
                    : "text-[#57534E] hover:text-[#1C1917]"
                }`}
              >
                <Award className="size-3.5" />
                Ekstrakurikuler
              </button>
              <button
                type="button"
                onClick={() => setActiveTab("promotions")}
                className={`inline-flex items-center gap-1.5 rounded-lg px-3.5 py-2 text-xs font-semibold transition-all sm:text-sm ${
                  activeTab === "promotions"
                    ? "bg-white text-[#C2410C] shadow-xs"
                    : "text-[#57534E] hover:text-[#1C1917]"
                }`}
              >
                <GraduationCap className="size-3.5" />
                Kenaikan / Kelulusan
              </button>
            </>
          )}

          <button
            type="button"
            onClick={() => setActiveTab("sampul")}
            className={`inline-flex items-center gap-1.5 rounded-lg px-3.5 py-2 text-xs font-semibold transition-all sm:text-sm ${
              activeTab === "sampul"
                ? "bg-white text-[#C2410C] shadow-xs"
                : "text-[#57534E] hover:text-[#1C1917]"
            }`}
          >
            Sampul &amp; Biodata
          </button>
        </div>
      </div>

      {/* Filter semester, tahun ajaran & ukuran kertas (A4/F4 untuk SD-SMP-SMA) */}
      {activeTab !== "sampul" && (
        <div className="flex flex-col gap-3 rounded-2xl border border-[#E7DFD3] bg-white px-4 py-3 shadow-xs lg:flex-row lg:items-center lg:justify-between lg:px-5">
          <div className="flex flex-wrap items-center gap-2.5">
            <span className="mr-1 inline-flex items-center gap-1.5 text-xs font-bold uppercase tracking-wider text-[#57534E]">
              <Folder className="size-3.5 text-[#C2410C]" /> Semester
            </span>
            {semestersForYear.length === 0 ? (
              <span className="text-xs text-[#57534E]">Belum ada semester untuk tahun ajaran ini.</span>
            ) : (
              semestersForYear.map((s) => {
                const sid = getEntityId(s);
                const isActive = String(sid) === String(effectiveSemID);
                const termLabel = s.order_no === 1 ? "Ganjil" : s.order_no === 2 ? "Genap" : s.name || `Semester ${s.order_no}`;
                return (
                  <button
                    key={sid}
                    type="button"
                    data-testid={`semester-tab-${s.order_no}`}
                    aria-pressed={isActive}
                    onClick={() => setSemesterID(sid)}
                    className={`inline-flex min-h-[38px] items-center gap-1.5 rounded-xl px-3.5 py-1.5 text-xs font-bold transition duration-150 ${
                      isActive
                        ? "bg-[#C2410C] text-white shadow-xs"
                        : "border border-[#E7DFD3] bg-[#FAF7F2] text-[#57534E] hover:border-[#FDBA74] hover:bg-[#FFF3EB] hover:text-[#9A3412]"
                    }`}
                  >
                    {isActive ? <FolderOpen className="size-4" /> : <Folder className="size-3.5" />}
                    Semester {s.order_no} ({termLabel})
                  </button>
                );
              })
            )}
          </div>

          <div className="flex flex-wrap items-center gap-3">
            {isSdSmpSma && activeTab === "raport" && (
              <div className="flex items-center gap-2">
                <span className="whitespace-nowrap text-xs font-bold uppercase tracking-wider text-[#57534E]">
                  Kertas:
                </span>
                <div
                  role="group"
                  aria-label="Ukuran kertas rapor"
                  className="inline-flex rounded-xl border border-[#E7DFD3] bg-[#FAF7F2] p-0.5"
                >
                  <button
                    type="button"
                    aria-pressed={paperSize === "a4"}
                    onClick={() => setPaperSize("a4")}
                    className={`rounded-lg px-2.5 py-1.5 text-xs font-bold transition ${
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
                    className={`rounded-lg px-2.5 py-1.5 text-xs font-bold transition ${
                      paperSize === "f4"
                        ? "bg-[#C2410C] text-white shadow-xs"
                        : "text-[#57534E] hover:text-[#1C1917]"
                    }`}
                  >
                    F4 / Folio
                  </button>
                </div>
              </div>
            )}

            <div className="flex items-center gap-2.5">
              <span className="whitespace-nowrap text-xs font-bold uppercase tracking-wider text-[#57534E]">Tahun Ajaran:</span>
              <FilterableSelect
                placeholder="Pilih Tahun Ajaran"
                value={effectiveYearID}
                onChange={(val) => { setAcademicYearID(val); setSemesterID(""); }}
                options={yearList.map((y) => ({ value: getEntityId(y), label: y.is_active ? `${y.year} (Aktif)` : y.year }))}
                className="w-full sm:w-52"
              />
            </div>
          </div>
        </div>
      )}

      {/* Kurikulum Merdeka Class Selector Bar for P5 / Ekskul / Kenaikan tabs */}
      {isKurmerWorkspaceTab && !!academicYearValue && !!semesterNumber && (
        <div className="space-y-4">
          <div className="flex flex-col gap-3 rounded-2xl border border-[#E7DFD3] bg-white px-4 py-3 shadow-xs sm:flex-row sm:items-center sm:justify-between sm:px-5">
            <div className="flex flex-wrap items-center gap-2">
              <span className="text-xs font-bold uppercase tracking-wider text-[#57534E]">
                Rombongan Belajar:
              </span>
              {kurmerWorkspaceClasses.length === 0 ? (
                <span className="text-xs text-[#57534E]">Belum ada kelas tersedia.</span>
              ) : (
                kurmerWorkspaceClasses.slice(0, 8).map((cls) => {
                  const cid = String(getEntityId(cls));
                  const active = cid === effectiveWorkspaceClassId;
                  return (
                    <button
                      key={cid}
                      type="button"
                      onClick={() => setSelectedWorkspaceClassId(cid)}
                      className={`rounded-xl border px-3 py-1.5 text-xs font-semibold transition ${
                        active
                          ? "border-[#C2410C] bg-[#FFF3EB] text-[#9A3412]"
                          : "border-[#E7DFD3] bg-[#FAF7F2] text-[#57534E] hover:border-[#D6CBB9] hover:text-[#1C1917]"
                      }`}
                    >
                      {cls.name}
                    </button>
                  );
                })
              )}
            </div>
            {kurmerWorkspaceClasses.length > 8 && (
              <FilterableSelect
                placeholder="Pilih Kelas"
                value={effectiveWorkspaceClassId}
                onChange={(val) => setSelectedWorkspaceClassId(String(val))}
                options={kurmerWorkspaceClasses.map((c) => ({
                  value: String(getEntityId(c)),
                  label: c.name,
                }))}
                className="w-full sm:w-56"
              />
            )}
          </div>

          {activeWorkspaceClass ? (
            <>
              {activeTab === "p5" && (
                <P5Workspace
                  classId={effectiveWorkspaceClassId}
                  className={activeWorkspaceClass.name}
                  academicYear={academicYearValue}
                  semester={semesterNumber}
                  students={workspaceStudents}
                  canEdit={canManageHomeroomForClass(effectiveWorkspaceClassId)}
                  lockedStudentIds={activeWorkspaceLockedStudentIds}
                />
              )}
              {activeTab === "ekskul" && (
                <ExtracurricularsWorkspace
                  classId={effectiveWorkspaceClassId}
                  className={activeWorkspaceClass.name}
                  academicYear={academicYearValue}
                  semester={semesterNumber}
                  students={workspaceStudents}
                  canEdit={canManageHomeroomForClass(effectiveWorkspaceClassId)}
                  lockedStudentIds={activeWorkspaceLockedStudentIds}
                />
              )}
              {activeTab === "promotions" && (
                <PromotionsWorkspace
                  classId={effectiveWorkspaceClassId}
                  className={activeWorkspaceClass.name}
                  gradeLevel={activeWorkspaceClass.grade_level}
                  academicYear={academicYearValue}
                  semester={semesterNumber}
                  students={workspaceStudents}
                  canEdit={canManageHomeroomForClass(effectiveWorkspaceClassId)}
                  lockedStudentIds={activeWorkspaceLockedStudentIds}
                />
              )}
            </>
          ) : (
            <div className="rounded-2xl border border-[#E7DFD3] bg-white p-8 text-center text-sm text-[#57534E]">
              Pilih kelas untuk mengelola data rapor Kurikulum Merdeka.
            </div>
          )}
        </div>
      )}

      {/* Fase 4 Slice 4.2: Terracotta Release Readiness & Bulk Export Toolbar (SD-SMP-SMA Staff ONLY) */}
      {activeTab === "raport" && showSdSmpSmaReleaseToolbar && !!academicYearValue && !!semesterNumber && (
        <div ref={exportPanelRef} className="space-y-4">
          <div className="flex flex-col gap-3 rounded-2xl border border-[#E7DFD3] bg-white px-4 py-3.5 shadow-xs sm:flex-row sm:items-center sm:justify-between sm:px-5">
            <div className="min-w-0 space-y-0.5">
              <div className="flex flex-wrap items-center gap-2">
                <span className="font-display text-sm font-bold text-[#1C1917]">
                  Kesiapan Rilis &amp; Ekspor Massal
                </span>
                {reportSummaryQ.data?.totals && (
                  <span className="inline-flex items-center rounded-full bg-[#FAF7F2] px-2.5 py-0.5 font-mono text-[11px] font-semibold text-[#57534E] ring-1 ring-[#E7DFD3] tabular-nums">
                    {reportSummaryQ.data.totals.finalized_students}/{reportSummaryQ.data.totals.students} final ·{" "}
                    {reportSummaryQ.data.totals.ready_students} siap
                  </span>
                )}
              </div>
              <p className="text-xs text-[#57534E]">
                {isSchoolOversightRole(role)
                  ? "Verifikasi 4 gate rilis rapor, ekspor ZIP rapor final per rombel/sekolah, dan unduh Leger Nilai Excel (.xlsx)."
                  : "Periksa 4 gate kesiapan kelas binaan, ekspor ZIP rapor final kelas, atau unduh Leger Nilai Excel (.xlsx)."}
              </p>
            </div>

            <div className="flex flex-wrap items-center gap-2">
              <button
                type="button"
                onClick={() => {
                  setReadinessInitialClassId("");
                  setReadinessModalOpen(true);
                }}
                className="inline-flex min-h-10 items-center gap-1.5 rounded-xl border border-[#E7DFD3] bg-[#FAF7F2] px-3.5 py-2 text-xs font-semibold text-[#1C1917] transition hover:border-[#FDBA74] hover:bg-[#FFF3EB] hover:text-[#9A3412]"
              >
                <ShieldCheck className="size-4 text-[#C2410C]" />
                Cek Kesiapan Rilis (4 Gate)
              </button>

              <button
                type="button"
                aria-expanded={exportPanelOpen}
                onClick={() => setExportPanelOpen((prev) => !prev)}
                className={`inline-flex min-h-10 items-center gap-1.5 rounded-xl px-3.5 py-2 text-xs font-semibold transition ${
                  exportPanelOpen
                    ? "bg-[#9A3412] text-white shadow-xs"
                    : "bg-[#C2410C] text-white shadow-xs hover:bg-[#9A3412]"
                }`}
              >
                <Archive className="size-4" />
                Ekspor Massal (ZIP / Leger)
              </button>
            </div>
          </div>

          <ExportJobsPanel
            open={exportPanelOpen}
            onClose={() => setExportPanelOpen(false)}
            academicYear={academicYearValue}
            semester={semesterNumber}
            defaultPaper={paperSize}
            classes={exportClassOptions}
            selectedClassId={exportSelectedClassId}
            onSelectedClassIdChange={setExportSelectedClassId}
          />
        </div>
      )}

      {/* Main Table Content */}
      {activeTab === "raport" && !!academicYearValue && !!semesterNumber && (
        <div className="overflow-hidden rounded-2xl border border-[#E7DFD3] bg-white shadow-sm flex flex-col">
          {reportSummaryQ.isPending ? (
            <div className="divide-y divide-slate-100 p-4 sm:p-5" aria-busy="true" aria-label="Memuat ringkasan rapor">
              {Array.from({ length: isPortalUser ? 2 : 4 }).map((_, idx) => (
                <div key={idx} className="flex flex-col gap-3 py-4 first:pt-1 last:pb-1 sm:flex-row sm:items-center sm:justify-between">
                  <div className="space-y-2">
                    <div className="h-4 w-44 animate-pulse rounded-md bg-slate-200" />
                    <div className="h-3 w-28 animate-pulse rounded-md bg-slate-100" />
                  </div>
                  <div className="flex flex-wrap items-center gap-2">
                    <div className="h-6 w-20 animate-pulse rounded-full bg-slate-100" />
                    <div className="h-9 w-28 animate-pulse rounded-lg bg-[#FFF3EB]" />
                  </div>
                </div>
              ))}
            </div>
          ) : reportSummaryQ.isError ? (
            <div className="flex flex-col items-start justify-between gap-3 p-5 sm:flex-row sm:items-center">
              <div className="flex items-center gap-2.5 text-sm text-rose-700">
                <AlertTriangle className="size-4 shrink-0 text-rose-600" />
                <span>{getErrorMessage(reportSummaryQ.error, "Gagal memuat ringkasan rapor.")}</span>
              </div>
              <button
                type="button"
                onClick={() => { void reportSummaryQ.refetch(); }}
                className="inline-flex min-h-10 items-center gap-1.5 rounded-xl border border-rose-200 bg-rose-50 px-3.5 py-2 text-xs font-semibold text-rose-700 transition hover:bg-rose-100"
              >
                <RefreshCw className="size-3.5" /> Muat Ulang
              </button>
            </div>
          ) : isPortalUser ? (
            <PortalStudentReportsList
              students={portalStudents}
              academicYearValue={academicYearValue}
              semesterNumber={semesterNumber}
              role={role}
              isSdSmpSma={isSdSmpSma}
              paperSize={paperSize}
              onOpenSnapshot={(studentId, studentName) =>
                setSnapshotPreviewTarget({ studentId, studentName })
              }
            />
          ) : classSummary.length === 0 ? (
            <div className="p-8 text-center text-[#57534E]">Tidak ada data kelas yang Anda ampu untuk term ini.</div>
          ) : (
            <div className="overflow-x-auto">
              <table className="block w-full text-left text-sm text-[#57534E] md:table">
                <thead className="hidden border-b border-[#E7DFD3] bg-[#FAF7F2] text-[#57534E] md:table-header-group">
                  <tr>
                    <th className="px-5 py-4 font-semibold uppercase tracking-wider">Nama Kelas</th>
                    <th className="px-5 py-4 font-semibold uppercase tracking-wider text-center">Total Siswa</th>
                    <th className="px-5 py-4 font-semibold uppercase tracking-wider text-center">Siap Cetak</th>
                    <th className="px-5 py-4 font-semibold uppercase tracking-wider text-center">Final</th>
                    <th className="px-5 py-4 font-semibold uppercase tracking-wider text-center">Progress</th>
                    <th className="px-5 py-4 font-semibold uppercase tracking-wider text-right">Aksi</th>
                  </tr>
                </thead>
                <tbody className="block divide-y divide-[#F4EDE2] md:table-row-group">
                  {classSummary.map((row) => {
                    const canFinalizeThisClass = isSdSmpSma
                      ? canManageHomeroomForClass(row.class_id)
                      : canFinalizeLegacyClass;
                    const canExportThisClass =
                      showSdSmpSmaReleaseToolbar &&
                      (isSchoolOversightRole(role) || canManageHomeroomForClass(row.class_id));
                    return (
                      <ClassReportRow
                        key={String(row.class_id)}
                        row={row}
                        isExpanded={expandedClasses.has(row.class_id)}
                        onToggle={() => toggleClass(row.class_id)}
                        academicYearValue={academicYearValue}
                        semesterNumber={semesterNumber}
                        printCategories={printCategories}
                        canFinalize={canFinalizeThisClass}
                        canUnlock={canUnlockReports}
                        canExportClass={canExportThisClass}
                        isPortalUser={isPortalUser}
                        isSdSmpSma={isSdSmpSma}
                        paperSize={paperSize}
                        onOpenChecklist={() =>
                          setChecklistModalClass({
                            classId: row.class_id,
                            className: row.class_name,
                            canFinalize: canFinalizeThisClass,
                          })
                        }
                        onQuickExport={() => handleQuickExportClass(row.class_id)}
                        onOpenSnapshot={(studentId, studentName) =>
                          setSnapshotPreviewTarget({ studentId, studentName })
                        }
                        onFinalized={() => { void reportSummaryQ.refetch(); }}
                      />
                    );
                  })}
                </tbody>
              </table>
            </div>
          )}
        </div>
      )}



      {/* Header + aksi kelola template sampul (khusus Admin / Super Admin) */}
      {activeTab === "sampul" && (
        <div className="rounded-2xl border border-[#E7DFD3] bg-white p-4 shadow-sm sm:p-5">
          <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
            <div>
              <h2 className="text-sm font-semibold text-slate-800">Cetak Sampul &amp; Biodata per Siswa</h2>
              <p className="mt-1 text-xs text-slate-500">
                {isPortalUser
                  ? "Pratinjau dan unduh halaman sampul serta biodata siswa sesuai format resmi sekolah."
                  : "Layout Sampul & Biodata sudah baku sesuai standar sekolah. Setiap kelas otomatis menggunakan bingkai/watermark PNG yang di-mapping pada pengaturan watermark."}
              </p>
            </div>
            {canManageCoverTemplate && (
              <button
                type="button"
                onClick={() => setCoverTemplateOpen(true)}
                className="inline-flex items-center gap-2 rounded-xl bg-[#C2410C] px-4 py-2.5 text-sm font-semibold text-white shadow-sm transition duration-150 hover:bg-[#9A3412]"
              >
                <Settings2 className="size-4" /> Atur Watermark Sampul &amp; Kelas
              </button>
            )}
          </div>
        </div>
      )}

      {/* Main Table Content for Sampul */}
      {activeTab === "sampul" && (
        <div className="overflow-hidden rounded-2xl border border-[#E7DFD3] bg-white shadow-sm flex flex-col">
          {classesQuery.isLoading || (canFetchTeachers && teachersQuery.isLoading) || allStudentsQ.isLoading ? (
            <div className="divide-y divide-slate-100 p-4 sm:p-5" aria-busy="true" aria-label="Memuat data kelas">
              {Array.from({ length: 4 }).map((_, idx) => (
                <div key={idx} className="flex items-center justify-between gap-4 py-4 first:pt-1 last:pb-1">
                  <div className="space-y-2">
                    <div className="h-4 w-40 animate-pulse rounded-md bg-slate-200" />
                    <div className="h-3 w-24 animate-pulse rounded-md bg-slate-100" />
                  </div>
                  <div className="h-6 w-28 animate-pulse rounded-full bg-[#FFF3EB]" />
                </div>
              ))}
            </div>
          ) : classesToShowMaster.length === 0 ? (
            <div className="p-8 text-center text-slate-500">
              {isPortalUser ? "Belum ada data kelas atau siswa yang tertaut." : "Tidak ada data kelas yang Anda ampu."}
            </div>
          ) : (
            <div className="overflow-x-auto">
              <table className="block w-full text-left text-sm text-slate-600 md:table">
                <thead className="hidden bg-slate-50 text-slate-500 border-b border-slate-200 md:table-header-group">
                  <tr>
                    <th className="px-5 py-4 font-semibold uppercase tracking-wider">Nama Kelas</th>
                    <th className="px-5 py-4 font-semibold uppercase tracking-wider text-center">Total Siswa</th>
                    {!isPortalUser && (
                      <th className="px-5 py-4 font-semibold uppercase tracking-wider">Watermark Kelas</th>
                    )}
                  </tr>
                </thead>
                <tbody className="block divide-y divide-slate-100 md:table-row-group">
                  {classesToShowMaster.map((row) => {
                    const isExpanded = expandedClasses.has(getEntityId(row));
                    const totalStudents = allStudentList.filter(s => String(s.class_id) === String(getEntityId(row)) || (s.class && String(getEntityId(s.class)) === String(getEntityId(row)))).length;
                    const classWatermark = !isPortalUser
                      ? watermarks.find((wm) => (wm.class_ids ?? []).includes(String(getEntityId(row))))
                      : undefined;

                    return (
                      <Fragment key={String(getEntityId(row))}>
                        <tr className="block md:hidden">
                          <td className="block p-0">
                            <button
                              type="button"
                              aria-expanded={isExpanded}
                              onClick={() => toggleClass(getEntityId(row))}
                              className={`flex w-full items-center gap-3 px-4 py-3.5 text-left transition duration-150 ${isExpanded ? "bg-indigo-50/40" : "bg-white"}`}
                            >
                              <ChevronRight className={`size-4 shrink-0 text-slate-400 transition-transform ${isExpanded ? "rotate-90" : ""}`} />
                              <div className="min-w-0 flex-1">
                                <div className="truncate font-semibold text-slate-900">{row.name}</div>
                                <div className="mt-0.5 flex flex-wrap items-center gap-1.5 text-xs text-slate-500">
                                  <span>{row.level}</span>
                                  <span className="rounded-full bg-slate-100 px-2 py-0.5 font-medium text-slate-700">{totalStudents} siswa</span>
                                </div>
                              </div>
                              {!isPortalUser && (
                                classWatermark ? (
                                  <span className="inline-flex max-w-[40%] items-center gap-1.5 truncate rounded-full bg-[#FFF3EB] px-2 py-1 text-[11px] font-semibold text-[#9A3412] ring-1 ring-[#FED7AA]">
                                    {classWatermark.image_data && (
                                      <img src={classWatermark.image_data} alt="" className="size-4 rounded object-cover" />
                                    )}
                                    <span className="truncate">{classWatermark.name}</span>
                                  </span>
                                ) : (
                                  <span className="text-[11px] text-slate-400">Tanpa Watermark</span>
                                )
                              )}
                            </button>
                          </td>
                        </tr>
                        <tr
                          className={`hidden transition hover:bg-slate-50 cursor-pointer md:table-row ${isExpanded ? 'bg-indigo-50/30' : ''}`}
                          onClick={() => toggleClass(getEntityId(row))}
                        >
                          <td className="px-5 py-4">
                            <div className="flex items-center gap-3">
                              <ChevronRight className={`w-4 h-4 shrink-0 text-slate-400 transition-transform ${isExpanded ? 'rotate-90' : ''}`} />
                              <div>
                                <div className="font-semibold text-slate-900">{row.name}</div>
                                <div className="text-slate-500 text-xs">{row.level}</div>
                              </div>
                            </div>
                          </td>
                          <td className="px-5 py-4 text-center font-medium tabular-nums">
                            {totalStudents}
                          </td>
                          {!isPortalUser && (
                            <td className="px-5 py-4">
                              {classWatermark ? (
                                <span className="inline-flex items-center gap-2 rounded-full bg-[#FFF3EB] px-2.5 py-1 text-xs font-semibold text-[#9A3412] ring-1 ring-[#FED7AA]">
                                  {classWatermark.image_data && (
                                    <img src={classWatermark.image_data} alt="" className="size-5 rounded object-cover" />
                                  )}
                                  {classWatermark.name}
                                </span>
                              ) : (
                                <span className="text-xs text-slate-400">Tanpa Watermark</span>
                              )}
                            </td>
                          )}
                        </tr>
                        {isExpanded && (
                          <tr className="block md:table-row">
                            <td colSpan={isPortalUser ? 2 : 3} className="block p-0 border-b border-slate-200 md:table-cell">
                              <ClassStudentsMasterList
                                classId={getEntityId(row)}
                                semesterNumber={semesterNumber}
                                academicYearValue={academicYearValue}
                              />
                            </td>
                          </tr>
                        )}
                      </Fragment>
                    );
                  })}
                </tbody>
              </table>
            </div>
          )}
        </div>
      )}

      {/* Modal Master Watermark Sampul & Mapping Kelas — Admin Sekolah / Super Admin */}
      <Modal
        open={coverTemplateOpen && canManageCoverTemplate}
        title="Master Watermark Sampul & Mapping Kelas"
        onClose={() => setCoverTemplateOpen(false)}
      >
        <div className="space-y-6">
          {/* Form tambah watermark baru */}
          <section className="space-y-3 rounded-xl border border-[#FDBA74] bg-[#FFF3EB]/60 p-4">
            <div>
              <h3 className="text-sm font-bold text-[#7C2D12]">Form Tambah Watermark PNG Baru</h3>
              <p className="mt-0.5 text-xs text-[#9A3412]">Unggah gambar watermark (PNG/JPG) lalu pilih kelas yang akan memakainya.</p>
            </div>

            <label className="block space-y-1">
              <span className="text-xs font-semibold text-slate-700">Nama Watermark</span>
              <input
                value={newWmName}
                onChange={(event) => setNewWmName(event.target.value)}
                placeholder="Bingkai Kelompok B"
                className="w-full rounded-lg border border-[#E7DFD3] bg-white px-3 py-2 text-sm text-slate-900 outline-none transition focus:border-[#FDBA74] focus:ring-2 focus:ring-[#FED7AA]"
              />
            </label>

            <div className="space-y-1.5">
              <span className="text-xs font-semibold text-slate-700">Pilih File PNG (Ukuran A4 / 21 x 29.7 cm)</span>
              <input
                ref={wmFileInputRef}
                type="file"
                accept="image/png,image/jpeg,image/webp"
                className="hidden"
                onChange={(event) => {
                  const file = event.target.files?.[0];
                  event.target.value = "";
                  if (file) handleWatermarkFile(file);
                }}
              />
              <button
                type="button"
                onClick={() => wmFileInputRef.current?.click()}
                className="flex w-full flex-col items-center gap-2 rounded-xl border-2 border-dashed border-[#FDBA74] bg-white p-4 text-[#C2410C] transition-colors hover:border-[#C2410C] hover:bg-[#FFF3EB]"
              >
                <UploadCloud className="size-6" />
                <span className="text-xs font-semibold">{newWmFileName || "Klik untuk memilih file PNG/JPG"}</span>
                {newWmImageData && (
                  <img src={newWmImageData} alt="Pratinjau watermark" className="aspect-[210/297] h-20 rounded border border-slate-200 object-cover" />
                )}
              </button>
            </div>

            <div className="space-y-1.5">
              <span className="text-xs font-semibold text-slate-700">Dipakai untuk Kelas:</span>
              <div className="flex flex-wrap gap-1.5">
                {classList.map((cls) => {
                  const classIdValue = String(getEntityId(cls));
                  const selected = newWmClassIds.includes(classIdValue);
                  return (
                    <button
                      key={classIdValue}
                      type="button"
                      onClick={() =>
                        setNewWmClassIds((prev) =>
                          selected ? prev.filter((id) => id !== classIdValue) : [...prev, classIdValue],
                        )
                      }
                      className={`rounded-full px-3 py-1 text-xs font-semibold ring-1 transition ${selected ? "bg-[#FFEDD5] text-[#9A3412] ring-[#FDBA74]" : "bg-white text-slate-600 ring-slate-200 hover:bg-slate-50"}`}
                    >
                      {selected ? "✓ " : ""}{cls.name}
                    </button>
                  );
                })}
              </div>
            </div>

            <div className="flex justify-end">
              <button
                type="button"
                disabled={createWatermarkMutation.isPending || !newWmName.trim() || !newWmImageData}
                onClick={() => createWatermarkMutation.mutate()}
                className="inline-flex items-center gap-2 rounded-xl bg-[#C2410C] px-4 py-2 text-sm font-semibold text-white transition duration-150 hover:bg-[#9A3412] disabled:opacity-60"
              >
                {createWatermarkMutation.isPending ? <Loader2Icon className="size-4 animate-spin" /> : <UploadCloud className="size-4" />}
                + Upload &amp; Simpan Watermark
              </button>
            </div>
          </section>

          {/* Daftar master watermark sekolah */}
          <section className="space-y-3">
            <h3 className="text-sm font-bold text-slate-800">Daftar Master Watermark Sekolah</h3>
            {watermarksQ.isPending ? (
              <div className="rounded-xl border border-slate-200 bg-slate-50 p-6 text-center text-sm text-slate-500">Memuat watermark...</div>
            ) : watermarks.length === 0 ? (
              <div className="rounded-xl border border-dashed border-slate-200 bg-slate-50 p-6 text-center text-sm text-slate-500">
                Belum ada watermark. Tambahkan watermark baru menggunakan form di atas.
              </div>
            ) : (
              <div className="space-y-3">
                {watermarks.map((wm) => {
                  const mappedIds = wm.class_ids ?? [];
                  return (
                    <div key={wm.id} className="flex gap-3 rounded-xl border border-[#E7DFD3] bg-white p-3 shadow-sm">
                      <img src={wm.image_data} alt={wm.name} className="aspect-[210/297] w-20 shrink-0 rounded-lg border border-slate-200 object-cover shadow-xs bg-white" />
                      <div className="min-w-0 flex-1 space-y-2">
                        <div className="flex items-center justify-between gap-2">
                          <p className="truncate text-sm font-semibold text-slate-900">{wm.name}</p>
                          <button
                            type="button"
                            title="Hapus watermark"
                            disabled={deleteWatermarkMutation.isPending && deleteWatermarkMutation.variables === wm.id}
                            onClick={() => setDeleteWmTarget(wm)}
                            className="shrink-0 rounded-lg border border-rose-200 bg-white p-1.5 text-rose-500 transition hover:bg-rose-50 disabled:opacity-50"
                          >
                            {deleteWatermarkMutation.isPending && deleteWatermarkMutation.variables === wm.id ? (
                              <Loader2Icon className="size-4 animate-spin" />
                            ) : (
                              <Trash2 className="size-4" />
                            )}
                          </button>
                        </div>
                        <div className="space-y-1.5">
                          <p className="text-xs font-semibold text-slate-600">Dipakai untuk Kelas:</p>
                          <div className="flex flex-wrap gap-1.5">
                            {classList.map((cls) => {
                              const classIdValue = String(getEntityId(cls));
                              const active = mappedIds.includes(classIdValue);
                              return (
                                <button
                                  key={classIdValue}
                                  type="button"
                                  disabled={updateWatermarkMutation.isPending && updateWatermarkMutation.variables?.id === wm.id}
                                  onClick={() => {
                                    const nextIds = active
                                      ? mappedIds.filter((id) => id !== classIdValue)
                                      : [...mappedIds, classIdValue];
                                    updateWatermarkMutation.mutate({ id: wm.id, name: wm.name, class_ids: nextIds });
                                  }}
                                  className={`rounded-full px-2.5 py-1 text-xs font-semibold ring-1 transition disabled:opacity-60 ${active ? "bg-[#FFEDD5] text-[#9A3412] ring-[#FDBA74]" : "bg-white text-slate-600 ring-slate-200 hover:bg-slate-50"}`}
                                >
                                  {cls.name}
                                </button>
                              );
                            })}
                          </div>
                        </div>
                      </div>
                    </div>
                  );
                })}
              </div>
            )}
          </section>

          <div className="flex justify-end pt-1">
            <button
              type="button"
              onClick={() => setCoverTemplateOpen(false)}
              className="rounded-xl border border-slate-200 px-4 py-2 text-sm font-medium text-slate-700 transition hover:bg-slate-50"
            >
              Tutup
            </button>
          </div>
        </div>
      </Modal>

      {/* Konfirmasi Hapus Watermark */}
      <Modal open={!!deleteWmTarget} title="Konfirmasi Hapus Watermark" onClose={() => setDeleteWmTarget(null)}>
        {deleteWmTarget && (
          <div className="space-y-4">
            <p className="text-sm text-slate-700">
              {`Apakah Anda yakin ingin menghapus watermark "${deleteWmTarget.name}"? Kelas yang menggunakan watermark ini akan otomatis kembali menjadi Tanpa Watermark.`}
            </p>
            <div className="flex justify-end gap-2">
              <button type="button" onClick={() => setDeleteWmTarget(null)} className="min-h-11 rounded-xl border border-slate-200 px-4 py-2 text-sm font-medium text-slate-700 transition duration-150 hover:bg-slate-50">
                Batal
              </button>
              <button
                type="button"
                onClick={() => deleteWatermarkMutation.mutate(deleteWmTarget.id, { onSuccess: () => setDeleteWmTarget(null) })}
                disabled={deleteWatermarkMutation.isPending}
                className="min-h-11 rounded-xl bg-rose-600 px-4 py-2 text-sm font-semibold text-white transition duration-150 hover:bg-rose-700 disabled:opacity-60"
              >
                {deleteWatermarkMutation.isPending ? "Menghapus..." : "Ya, Hapus Watermark"}
              </button>
            </div>
          </div>
        )}
      </Modal>

      {/* Kurikulum Merdeka Checklist & Finalisasi Modal */}
      {isSdSmpSma && !isPortalUser && academicYearValue && semesterNumber && (
        <KurmerChecklistModal
          open={Boolean(checklistModalClass)}
          onClose={() => setChecklistModalClass(null)}
          classId={checklistModalClass?.classId ?? null}
          className={checklistModalClass?.className ?? ""}
          academicYear={academicYearValue}
          semester={semesterNumber}
          canFinalize={Boolean(checklistModalClass?.canFinalize)}
          canUnlock={canUnlockReports}
          finalizedStudentIds={
            checklistModalClass
              ? finalizedStudentIdsByClass.get(String(checklistModalClass.classId))
              : undefined
          }
          onFinalized={() => {
            void reportSummaryQ.refetch();
          }}
          onUnlocked={() => {
            void reportSummaryQ.refetch();
          }}
        />
      )}

      {/* Kurikulum Merdeka Native Snapshot v2 Viewer Modal (Staff + Siswa + Orang Tua) */}
      {academicYearValue && semesterNumber && (
        <Modal
          open={Boolean(snapshotPreviewTarget)}
          title={
            snapshotPreviewTarget
              ? `Pratinjau Rapor — ${snapshotPreviewTarget.studentName}`
              : "Pratinjau Rapor"
          }
          onClose={() => setSnapshotPreviewTarget(null)}
        >
          {snapshotPreviewTarget && (
            <KurmerSnapshotViewer
              studentId={snapshotPreviewTarget.studentId}
              academicYear={academicYearValue}
              semester={semesterNumber}
              defaultPaper={paperSize}
            />
          )}
        </Modal>
      )}

      {/* Fase 4 Slice 4.2: 4-Gate Release Readiness Modal (SD-SMP-SMA Staff ONLY) */}
      {showSdSmpSmaReleaseToolbar && academicYearValue && semesterNumber && (
        <ReleaseReadinessModal
          open={readinessModalOpen}
          onClose={() => setReadinessModalOpen(false)}
          academicYear={academicYearValue}
          semester={semesterNumber}
          classes={exportClassOptions}
          initialClassId={readinessInitialClassId}
        />
      )}

    </div>
  );
}

/**
 * Tampilan rapor khusus peran portal (`siswa` & `orang_tua`).
 *
 * Menggunakan baris siswa yang sudah di-scope oleh backend `GET /reports/summary`
 * tanpa memanggil endpoint staf (`/report-categories`, `/teachers`,
 * `/reports/classes/:id/checklist`, `/reports/classes/:id/pdf`).
 */
function PortalStudentReportsList({
  students,
  academicYearValue,
  semesterNumber,
  role,
  isSdSmpSma,
  paperSize,
  onOpenSnapshot,
}: {
  students: readonly ReportSummaryStudentRow[];
  academicYearValue: string;
  semesterNumber: number;
  role: CanonicalRole | null;
  isSdSmpSma: boolean;
  paperSize: ReportPaperSize;
  onOpenSnapshot: (studentId: EntityId, studentName: string) => void;
}) {
  const { showToast } = useToast();

  const studentPreviewMutation = useMutation({
    mutationFn: async (studentId: EntityId) => {
      const res = await api.get(`/reports/students/${studentId}/preview`, {
        params: {
          semester: semesterNumber,
          academic_year: academicYearValue,
          ...(isSdSmpSma ? { paper: paperSize } : {}),
        },
        responseType: "blob",
      });
      const url = URL.createObjectURL(new Blob([res.data], { type: "text/html" }));
      window.open(url, "_blank");
      setTimeout(() => URL.revokeObjectURL(url), 60_000);
    },
    onError: (error) => showPdfErrorToast(error, "Gagal membuka preview rapor siswa", showToast),
  });

  const studentPdfMutation = useMutation({
    mutationFn: async (row: ReportSummaryStudentRow) => {
      const res = await api.get(`/reports/students/${row.student_id}/pdf`, {
        params: {
          semester: semesterNumber,
          academic_year: academicYearValue,
          ...(isSdSmpSma ? { paper: paperSize } : {}),
        },
        responseType: "blob",
      });
      const stName = row.student_name || String(row.student_id);
      const paperSuffix = isSdSmpSma ? `_${paperSize.toUpperCase()}` : "";
      await openPdfBlob(
        res.data,
        `Rapor_${stName}_S${semesterNumber}_${academicYearValue}${paperSuffix}.pdf`,
      );
    },
    onSuccess: () => showToast("Berhasil membuka PDF rapor", "success"),
    onError: (error) => showPdfErrorToast(error, "Gagal membuka PDF rapor", showToast),
  });

  const studentWordMutation = useMutation({
    mutationFn: async (row: ReportSummaryStudentRow) => {
      const res = await api.get<Blob>(
        `/reports/students/${row.student_id}/docx?semester=${semesterNumber}&academic_year=${encodeURIComponent(academicYearValue)}`,
        { responseType: "blob", timeout: 60_000 },
      );
      const stName = row.student_name || String(row.student_id);
      const safeStudentName = stName.replace(/[^a-zA-Z0-9._-]+/g, "_").replace(/^_+|_+$/g, "") || String(row.student_id);
      const safeYear = academicYearValue.replace(/[^a-zA-Z0-9._-]+/g, "_").replace(/^_+|_+$/g, "");
      const fallbackFilename = `rapor_siswa_${safeStudentName}_s${semesterNumber}_${safeYear}.docx`;
      const headerFilename = extractFilenameFromDisposition(res.headers?.["content-disposition"]);
      const filename = headerFilename || fallbackFilename;
      const docxMime = "application/vnd.openxmlformats-officedocument.wordprocessingml.document";
      const blob = res.data instanceof Blob ? res.data : new Blob([res.data], { type: docxMime });
      const url = URL.createObjectURL(blob);
      const link = document.createElement("a");
      link.href = url;
      link.download = filename;
      document.body.appendChild(link);
      link.click();
      link.remove();
      window.setTimeout(() => URL.revokeObjectURL(url), 1000);
    },
    onSuccess: () => showToast("File Word rapor berhasil diunduh", "success"),
    onError: (error) => showPdfErrorToast(error, "Gagal mengunduh file Word rapor", showToast),
  });

  if (students.length === 0) {
    return (
      <div className="p-8 text-center text-sm text-[#57534E]">
        {role === "orang_tua"
          ? "Belum ada data rapor anak yang tersedia untuk semester ini."
          : "Belum ada data rapor Anda yang tersedia untuk semester ini."}
      </div>
    );
  }

  return (
    <div className="divide-y divide-[#F4EDE2]">
      {students.map((row) => {
        const studentId = row.student_id;
        const pct = Math.max(0, Math.min(100, row.completeness_pct ?? 0));
        const isFinal = Boolean(row.finalized);
        const isComplete = pct >= 100;
        const previewPending =
          studentPreviewMutation.isPending && studentPreviewMutation.variables === studentId;
        const pdfPending =
          studentPdfMutation.isPending && studentPdfMutation.variables?.student_id === studentId;
        const wordPending =
          studentWordMutation.isPending && studentWordMutation.variables?.student_id === studentId;

        return (
          <div
            key={String(studentId)}
            className="flex flex-col gap-3 p-4 sm:flex-row sm:items-center sm:justify-between sm:px-5"
          >
            <div className="min-w-0 space-y-1">
              <div className="flex flex-wrap items-center gap-2">
                <span className="font-semibold text-[#1C1917]">{row.student_name || "Siswa"}</span>
                {row.class_name && (
                  <span className="inline-flex rounded-full bg-[#FAF7F2] px-2.5 py-0.5 text-xs font-medium text-[#57534E] ring-1 ring-[#E7DFD3]">
                    {row.class_name}
                  </span>
                )}
                {isFinal ? (
                  <span className="inline-flex rounded-full bg-[#F0FDF4] px-2.5 py-0.5 text-xs font-semibold text-[#166534] ring-1 ring-[#BBF7D0]">
                    Final &amp; Terverifikasi
                  </span>
                ) : isComplete ? (
                  <span className="inline-flex rounded-full bg-[#FFF3EB] px-2.5 py-0.5 text-xs font-semibold text-[#9A3412] ring-1 ring-[#FDBA74]">
                    Siap Cetak
                  </span>
                ) : (
                  <span className="inline-flex rounded-full bg-amber-50 px-2.5 py-0.5 text-xs font-semibold text-amber-800 ring-1 ring-amber-200 tabular-nums">
                    Progres {pct}%
                  </span>
                )}
              </div>
              <p className="text-xs text-[#57534E] tabular-nums">
                Tahun Ajaran {academicYearValue} · Semester {semesterNumber}
              </p>
            </div>

            <div className="flex flex-wrap items-center gap-2">
              {isSdSmpSma ? (
                <>
                  <button
                    type="button"
                    title="Lihat Rapor Kurikulum Merdeka"
                    onClick={() => onOpenSnapshot(studentId, row.student_name || "Siswa")}
                    className="inline-flex min-h-11 items-center gap-1.5 rounded-xl bg-[#C2410C] px-3.5 py-1.5 text-xs font-semibold text-white shadow-xs transition hover:bg-[#9A3412] md:min-h-0"
                  >
                    <Eye className="size-3.5" />
                    Lihat Rapor
                  </button>
                  <button
                    type="button"
                    title={`Unduh Rapor PDF (${paperSize.toUpperCase()})`}
                    disabled={pdfPending}
                    onClick={() => studentPdfMutation.mutate(row)}
                    className="inline-flex min-h-11 items-center gap-1.5 rounded-xl border border-[#E7DFD3] bg-[#FAF7F2] px-3 py-1.5 text-xs font-semibold text-[#1C1917] transition hover:border-[#FDBA74] hover:bg-[#FFF3EB] hover:text-[#9A3412] disabled:opacity-50 md:min-h-0"
                  >
                    {pdfPending ? <Loader2Icon className="size-3.5 animate-spin" /> : <FileTextIcon className="size-3.5" />}
                    Unduh PDF ({paperSize.toUpperCase()})
                  </button>
                </>
              ) : (
                <>
                  <button
                    type="button"
                    title="Preview Rapor"
                    disabled={previewPending}
                    onClick={() => studentPreviewMutation.mutate(studentId)}
                    className="inline-flex min-h-11 items-center gap-1.5 rounded-lg bg-[#FFF3EB] px-3 py-1.5 text-xs font-semibold text-[#9A3412] transition-colors hover:bg-[#FFEDD5] disabled:opacity-50 md:min-h-0"
                  >
                    {previewPending ? <Loader2Icon className="size-3.5 animate-spin" /> : <PrinterIcon className="size-3.5" />}
                    Preview
                  </button>
                  <button
                    type="button"
                    title="Unduh Rapor PDF"
                    disabled={pdfPending}
                    onClick={() => studentPdfMutation.mutate(row)}
                    className="inline-flex min-h-11 items-center gap-1.5 rounded-lg bg-stone-100 px-3 py-1.5 text-xs font-semibold text-stone-800 transition-colors hover:bg-stone-200 disabled:opacity-50 md:min-h-0"
                  >
                    {pdfPending ? <Loader2Icon className="size-3.5 animate-spin" /> : <FileTextIcon className="size-3.5" />}
                    Unduh PDF
                  </button>
                  <button
                    type="button"
                    title="Unduh Rapor Word (.docx)"
                    disabled={wordPending}
                    onClick={() => studentWordMutation.mutate(row)}
                    className="inline-flex min-h-11 items-center gap-1.5 rounded-lg bg-sky-50 px-3 py-1.5 text-xs font-semibold text-sky-700 transition-colors hover:bg-sky-100 disabled:opacity-50 md:min-h-0"
                  >
                    {wordPending ? <Loader2Icon className="size-3.5 animate-spin" /> : <FileText className="size-3.5" />}
                    Word
                  </button>
                </>
              )}
            </div>
          </div>
        );
      })}
    </div>
  );
}

/**
 * Baris kelas pada tabel "Isi Rapor".
 *
 * Checklist kelas adalah satu-satunya sumber `assessed_categories`. Daftar
 * kategori yang sudah difilter dipakai baik oleh split button cetak kelas
 * maupun oleh split button cetak per-siswa di panel yang diperluas, sehingga
 * chevron dropdown hanya muncul untuk kategori yang benar-benar dinilai.
 */
function ClassReportRow({
  row,
  isExpanded,
  onToggle,
  academicYearValue,
  semesterNumber,
  printCategories,
  canFinalize,
  canUnlock,
  canExportClass,
  isPortalUser,
  isSdSmpSma,
  paperSize,
  onOpenChecklist,
  onQuickExport,
  onOpenSnapshot,
  onFinalized,
}: {
  row: ClassSummaryRow;
  isExpanded: boolean;
  onToggle: () => void;
  academicYearValue: string;
  semesterNumber: number;
  printCategories: readonly ReportPrintCategory[];
  canFinalize: boolean;
  canUnlock: boolean;
  canExportClass: boolean;
  isPortalUser: boolean;
  isSdSmpSma: boolean;
  paperSize: ReportPaperSize;
  onOpenChecklist: () => void;
  onQuickExport: () => void;
  onOpenSnapshot: (studentId: EntityId, studentName: string) => void;
  onFinalized: () => void;
}) {
  const { selectedSchoolId } = useSchool();
  const { showToast } = useToast();

  const checklistQ = useQuery({
    queryKey: ["reports-checklist", row.class_id, semesterNumber, academicYearValue, selectedSchoolId],
    enabled: !isPortalUser && !!academicYearValue && !!semesterNumber,
    retry: false,
    queryFn: async () => {
      const res = await api.get<{ data: ReportChecklist }>(`/reports/classes/${row.class_id}/checklist`, { params: { semester: semesterNumber, academic_year: academicYearValue } });
      return res.data.data;
    },
  });

  // `?? []` → split button menerima array kosong dan tampil sebagai tombol
  // tunggal "Cetak Rapor" tanpa chevron bila tak ada kategori tambahan.
  const assessedCategories = checklistQ.data?.assessed_categories;
  const classPrintCategories = useMemo(
    () => (isSdSmpSma ? [] : filterAssessedPrintCategories(printCategories, assessedCategories ?? [])),
    [isSdSmpSma, printCategories, assessedCategories],
  );

  const classReportMutation = useMutation({
    mutationFn: async (classID: EntityId) => {
      if (!semesterNumber || !academicYearValue || !classID) return;
      const res = await api.get(`/reports/classes/${classID}/pdf`, {
        params: {
          semester: semesterNumber,
          academic_year: academicYearValue,
          ...(isSdSmpSma ? { paper: paperSize } : {}),
        },
        responseType: "blob",
      });
      const suffix = isSdSmpSma ? `_${paperSize.toUpperCase()}` : "";
      await openPdfBlob(res.data, `Rapor_${row.class_name}_S${semesterNumber}_${academicYearValue}${suffix}.pdf`);
    },
    onSuccess: () => showToast("Berhasil membuka rapor kelas", "success"),
    onError: (e: unknown) => {
      const err = e as { response?: { data?: { error?: string } } };
      showToast(err.response?.data?.error ?? "Gagal membuka rapor kelas", "error");
    },
  });

  const classCategoryReportMutation = useMutation({
    mutationFn: async ({ categoryCode, targetId }: CategoryPrintVariables) => {
      if (!semesterNumber || !academicYearValue || !targetId) return;
      const res = await api.get<Blob>(`/reports/categories/${categoryCode}/classes/${targetId}/pdf`, {
        params: { semester: semesterNumber, academic_year: academicYearValue },
        responseType: "blob",
      });
      await openPdfBlob(res.data, `Rapor_${categoryLabel(categoryCode, printCategories)}_${row.class_name}_S${semesterNumber}.pdf`);
    },
    onSuccess: (_data, variables) => showToast(`Berhasil membuka rapor ${categoryLabel(variables.categoryCode, printCategories)} kelas`, "success"),
    onError: (error, variables) => showPdfErrorToast(error, `Gagal membuka rapor ${categoryLabel(variables.categoryCode, printCategories)} kelas`, showToast),
  });

  const finalizeClassReadyMutation = useMutation({
    mutationFn: async (classID: EntityId) => {
      if (!semesterNumber || !academicYearValue || !classID) return;
      await api.post(`/reports/classes/${classID}/finalize-ready`, null, { params: { semester: semesterNumber, academic_year: academicYearValue } });
    },
    onSuccess: () => {
      showToast("Berhasil finalisasi rapor siap-cetak dalam kelas", "success");
      onFinalized();
    },
    onError: (e: unknown) => {
      const err = e as { response?: { data?: { error?: string; missing_fields?: string[]; data?: ReportChecklist } } };
      const missing = err.response?.data?.missing_fields;
      const checklist = err.response?.data?.data;
      const incomplete = checklist ? checklist.total - checklist.ready_count : 0;
      const suffix = missing?.length ? `: ${missing.join(", ")}` : incomplete > 0 ? `: ${incomplete} siswa belum lengkap` : "";
      showToast(`${err.response?.data?.error ?? "Gagal finalisasi rapor per kelas"}${suffix}`, "error");
    },
  });

  const categoryVars = classCategoryReportMutation.isPending ? classCategoryReportMutation.variables : undefined;
  const classPendingKey: string | null =
    categoryVars && categoryVars.targetId === row.class_id
      ? categoryVars.categoryCode
      : classReportMutation.isPending && classReportMutation.variables === row.class_id
        ? "full"
        : null;

  return (
    <Fragment>
      {/* Kartu kelas mobile (< md): tanpa scroll horizontal, aksi langsung terlihat */}
      <tr className="block md:hidden">
        <td className="block p-0">
          <div className={`px-4 py-3.5 ${isExpanded ? "bg-[#FFF3EB]/40" : "bg-white"}`}>
            <button
              type="button"
              aria-expanded={isExpanded}
              onClick={onToggle}
              className="flex w-full items-center gap-3 text-left"
            >
              <ChevronRight className={`size-4 shrink-0 text-[#57534E] transition-transform ${isExpanded ? "rotate-90" : ""}`} />
              <div className="min-w-0 flex-1">
                <div className="truncate font-semibold text-[#1C1917]">{row.class_name}</div>
                <div className="text-xs text-[#57534E]">{row.level} • {row.total_students} siswa</div>
              </div>
              <span className="shrink-0 font-mono text-xs font-bold text-[#1C1917] tabular-nums">{row.completeness_pct}%</span>
            </button>
            <div className="mt-2.5 flex flex-wrap items-center gap-1.5">
              <span className={`inline-flex items-center rounded-full px-2.5 py-0.5 text-xs font-medium tabular-nums ${row.ready_students === row.total_students && row.total_students > 0 ? "bg-[#F0FDF4] text-[#166534] ring-1 ring-[#BBF7D0]" : "bg-amber-50 text-amber-800 ring-1 ring-amber-200"}`}>
                Siap: {row.ready_students}/{row.total_students}
              </span>
              <span className={`inline-flex items-center rounded-full px-2.5 py-0.5 text-xs font-medium tabular-nums ${row.finalized_students === row.total_students && row.total_students > 0 ? "bg-[#FFF3EB] text-[#9A3412] ring-1 ring-[#FDBA74]" : "bg-[#FAF7F2] text-[#57534E] ring-1 ring-[#E7DFD3]"}`}>
                Final: {row.finalized_students}/{row.total_students}
              </span>
              <span className="inline-flex items-center rounded-full bg-[#FAF7F2] px-2.5 py-0.5 text-xs font-medium text-[#57534E] tabular-nums">
                Progress: {row.completeness_pct}%
              </span>
            </div>
            <div className="mt-2 h-1.5 w-full overflow-hidden rounded-full bg-[#F4EDE2]">
              <div className="h-full bg-[#C2410C] transition-all duration-500" style={{ width: `${row.completeness_pct}%` }} />
            </div>
            {!isPortalUser && (
              <div className="mt-3 flex flex-wrap items-center gap-2">
                {isSdSmpSma ? (
                  <>
                    <button
                      type="button"
                      onClick={onOpenChecklist}
                      className="inline-flex min-h-11 items-center gap-1.5 rounded-xl bg-[#C2410C] px-3.5 py-1.5 text-xs font-semibold text-white shadow-xs transition hover:bg-[#9A3412]"
                    >
                      <ClipboardCheck className="size-3.5" />
                      {canFinalize ? "Checklist & Finalisasi" : "Lihat Checklist"}
                    </button>
                    <button
                      type="button"
                      disabled={classPendingKey !== null}
                      onClick={() => classReportMutation.mutate(row.class_id)}
                      className="inline-flex min-h-11 items-center gap-1.5 rounded-xl border border-[#E7DFD3] bg-[#FAF7F2] px-3 py-1.5 text-xs font-semibold text-[#1C1917] transition hover:border-[#FDBA74] hover:bg-[#FFF3EB] hover:text-[#9A3412] disabled:opacity-50"
                    >
                      {classPendingKey === "full" ? <Loader2Icon className="size-3.5 animate-spin" /> : <FileTextIcon className="size-3.5" />}
                      PDF Kelas ({paperSize.toUpperCase()})
                    </button>
                    {canExportClass && (
                      <button
                        type="button"
                        onClick={onQuickExport}
                        className="inline-flex min-h-11 items-center gap-1.5 rounded-xl border border-[#FDBA74] bg-[#FFF3EB] px-3 py-1.5 text-xs font-semibold text-[#9A3412] transition hover:bg-[#FFEDD5]"
                      >
                        <Archive className="size-3.5" />
                        ZIP / Leger
                      </button>
                    )}
                  </>
                ) : (
                  <>
                    <CategoryPrintSplitButton
                      categories={classPrintCategories}
                      label="Cetak Rapor Kelas"
                      fullTitle="Cetak rapor lengkap kelas"
                      pendingKey={classPendingKey}
                      onPrintFull={() => classReportMutation.mutate(row.class_id)}
                      onPrintCategory={(categoryCode) =>
                        classCategoryReportMutation.mutate({ categoryCode, targetId: row.class_id })
                      }
                    />
                    {canFinalize && row.ready_students > row.finalized_students && (
                      <button
                        type="button"
                        title="Finalisasi Semua yang Siap"
                        disabled={finalizeClassReadyMutation.isPending && finalizeClassReadyMutation.variables === row.class_id}
                        onClick={() => finalizeClassReadyMutation.mutate(row.class_id)}
                        className="inline-flex min-h-11 items-center gap-1.5 rounded-lg bg-[#FFF3EB] px-3 py-1.5 text-xs font-semibold text-[#9A3412] transition-colors hover:bg-[#FFEDD5] disabled:opacity-50"
                      >
                        <CheckCircleIcon className="size-3.5" /> Finalisasi
                      </button>
                    )}
                  </>
                )}
              </div>
            )}
          </div>
        </td>
      </tr>
      <tr
        className={`hidden transition hover:bg-[#FAF7F2] cursor-pointer md:table-row ${isExpanded ? "bg-[#FFF3EB]/30" : ""}`}
        onClick={onToggle}
      >
        <td className="px-5 py-4">
          <div className="flex items-center gap-3">
            <ChevronRight className={`w-4 h-4 shrink-0 text-[#57534E] transition-transform ${isExpanded ? "rotate-90" : ""}`} />
            <div>
              <div className="font-semibold text-[#1C1917]">{row.class_name}</div>
              <div className="text-[#57534E] text-xs">{row.level}</div>
            </div>
          </div>
        </td>
        <td className="px-5 py-4 text-center font-mono font-medium tabular-nums">
          {row.total_students}
        </td>
        <td className="px-5 py-4 text-center">
          <span className={`inline-flex items-center justify-center rounded-full px-2.5 py-0.5 font-mono text-xs font-medium tabular-nums ${row.ready_students === row.total_students && row.total_students > 0 ? "bg-[#F0FDF4] text-[#166534] ring-1 ring-[#BBF7D0]" : "bg-amber-50 text-amber-800 ring-1 ring-amber-200"}`}>
            {row.ready_students} / {row.total_students}
          </span>
        </td>
        <td className="px-5 py-4 text-center">
          <span className={`inline-flex items-center justify-center rounded-full px-2.5 py-0.5 font-mono text-xs font-medium tabular-nums ${row.finalized_students === row.total_students && row.total_students > 0 ? "bg-[#FFF3EB] text-[#9A3412] ring-1 ring-[#FDBA74]" : "bg-[#FAF7F2] text-[#57534E] ring-1 ring-[#E7DFD3]"}`}>
            {row.finalized_students} / {row.total_students}
          </span>
        </td>
        <td className="px-5 py-4">
          <div className="flex items-center gap-2 justify-center">
            <div className="w-16 h-2 bg-[#F4EDE2] rounded-full overflow-hidden">
              <div className="h-full bg-[#C2410C] transition-all duration-500" style={{ width: `${row.completeness_pct}%` }}></div>
            </div>
            <span className="font-mono text-xs font-medium text-[#1C1917] block w-8 text-right tabular-nums">{row.completeness_pct}%</span>
          </div>
        </td>
        <td className="px-5 py-3 text-right" onClick={(e) => e.stopPropagation()}>
          {!isPortalUser && (
            <div className="flex justify-end gap-2 items-center">
              {isSdSmpSma ? (
                <>
                  <button
                    type="button"
                    onClick={onOpenChecklist}
                    className="inline-flex h-9 items-center gap-1.5 rounded-xl bg-[#C2410C] px-3 text-xs font-semibold text-white shadow-xs transition hover:bg-[#9A3412]"
                  >
                    <ClipboardCheck className="size-3.5" />
                    {canFinalize ? "Checklist & Finalisasi" : "Checklist"}
                  </button>
                  <button
                    type="button"
                    title={`Unduh PDF Rapor Kelas (${paperSize.toUpperCase()})`}
                    disabled={classPendingKey !== null}
                    onClick={() => classReportMutation.mutate(row.class_id)}
                    className="inline-flex h-9 items-center gap-1.5 rounded-xl border border-[#E7DFD3] bg-[#FAF7F2] px-3 text-xs font-semibold text-[#1C1917] transition hover:border-[#FDBA74] hover:bg-[#FFF3EB] hover:text-[#9A3412] disabled:opacity-50"
                  >
                    {classPendingKey === "full" ? <Loader2Icon className="size-3.5 animate-spin" /> : <FileTextIcon className="size-3.5" />}
                    PDF ({paperSize.toUpperCase()})
                  </button>
                  {canExportClass && (
                    <button
                      type="button"
                      title={`Ekspor ZIP Rapor Final atau Leger Nilai Excel (${row.class_name})`}
                      onClick={onQuickExport}
                      className="inline-flex h-9 items-center gap-1.5 rounded-xl border border-[#FDBA74] bg-[#FFF3EB] px-3 text-xs font-semibold text-[#9A3412] transition hover:bg-[#FFEDD5]"
                    >
                      <Archive className="size-3.5" />
                      ZIP / Leger
                    </button>
                  )}
                </>
              ) : (
                <>
                  <CategoryPrintSplitButton
                    compact
                    categories={classPrintCategories}
                    fullTitle="Cetak rapor lengkap kelas"
                    pendingKey={classPendingKey}
                    onPrintFull={() => classReportMutation.mutate(row.class_id)}
                    onPrintCategory={(categoryCode) =>
                      classCategoryReportMutation.mutate({ categoryCode, targetId: row.class_id })
                    }
                  />
                  {canFinalize && row.ready_students > row.finalized_students && (
                    <button
                      type="button"
                      title="Finalisasi Semua yang Siap"
                      disabled={finalizeClassReadyMutation.isPending && finalizeClassReadyMutation.variables === row.class_id}
                      onClick={() => finalizeClassReadyMutation.mutate(row.class_id)}
                      className="inline-flex items-center justify-center h-9 w-9 rounded-xl bg-[#FFF3EB] text-[#C2410C] hover:bg-[#FFEDD5] hover:text-[#9A3412] transition-colors disabled:opacity-50"
                    >
                      <CheckCircleIcon className="w-4 h-4" />
                    </button>
                  )}
                </>
              )}
            </div>
          )}
        </td>
      </tr>
      {isExpanded && (
        <tr className="block md:table-row">
          <td colSpan={6} className="block p-0 border-b border-[#E7DFD3] md:table-cell">
            <ClassStudentsList
              classId={row.class_id}
              academicYearValue={academicYearValue}
              semesterNumber={semesterNumber}
              categories={classPrintCategories}
              checklist={checklistQ.data}
              checklistPending={checklistQ.isPending}
              isSdSmpSma={isSdSmpSma}
              paperSize={paperSize}
              canUnlock={canUnlock}
              onOpenSnapshot={onOpenSnapshot}
              refetchChecklist={() => {
                void checklistQ.refetch();
                onFinalized();
              }}
            />
          </td>
        </tr>
      )}
    </Fragment>
  );
}

function ClassStudentsList({
  classId,
  semesterNumber,
  academicYearValue,
  categories,
  checklist,
  checklistPending,
  isSdSmpSma,
  paperSize,
  canUnlock,
  onOpenSnapshot,
  refetchChecklist,
}: {
  classId: EntityId;
  semesterNumber: number;
  academicYearValue: string;
  categories: readonly ReportPrintCategory[];
  checklist: ReportChecklist | undefined;
  checklistPending: boolean;
  isSdSmpSma: boolean;
  paperSize: ReportPaperSize;
  canUnlock: boolean;
  onOpenSnapshot: (studentId: EntityId, studentName: string) => void;
  refetchChecklist: () => void;
}) {
  const { selectedSchoolId } = useSchool();
  const { showToast } = useToast();
  const claims = auth.getClaims();

  const enrollmentsQ = useQuery({
    queryKey: ["enrollments", classId, semesterNumber, academicYearValue, selectedSchoolId],
    queryFn: async () => {
      const res = await api.get<ListResponse<{ id?: EntityId; student_id: EntityId; class_id: EntityId }>>("/enrollments", {
        params: {
          limit: 500,
          offset: 0,
          class_id: classId,
          semester: semesterNumber,
          academic_year: academicYearValue,
          is_active: true
        }
      });
      return res.data;
    },
  });

  const studentsQ = useQuery({
    queryKey: ["students-lookup", selectedSchoolId, claims?.role ?? "", claims?.username ?? ""],
    queryFn: async () => (await api.get<ListResponse<ReportStudent>>(`/students?offset=0&limit=1000&fields=summary${selectedSchoolId ? `&school_id=${selectedSchoolId}` : ""}`)).data
  });

  const studentReportMutation = useMutation({
    mutationFn: async (studentId: EntityId) => {
      const res = await api.get(`/reports/students/${studentId}/pdf`, {
        params: {
          semester: semesterNumber,
          academic_year: academicYearValue,
          ...(isSdSmpSma ? { paper: paperSize } : {}),
        },
        responseType: "blob",
      });
      const st = students.find((s) => String(getEntityId(s)) === String(studentId));
      const stName = st?.nama || String(studentId);
      const suffix = isSdSmpSma ? `_${paperSize.toUpperCase()}` : "";
      await openPdfBlob(res.data, `Rapor_${stName}_S${semesterNumber}_${academicYearValue}${suffix}.pdf`);
    },
    onSuccess: () => showToast("Berhasil membuka rapor siswa", "success"),
    onError: (e: unknown) => {
      const err = e as { response?: { data?: Blob } };
      if (err.response?.data instanceof Blob && err.response.data.type.includes("json")) {
        err.response.data.text().then((text) => {
          try { showToast(JSON.parse(text).error ?? "Gagal membuka rapor siswa", "error"); }
          catch { showToast("Gagal membuka rapor siswa", "error"); }
        });
      } else {
        showToast("Gagal membuka rapor siswa", "error");
      }
    },
  });

  const isSuperAdmin = claims?.role === "super_admin";
  const schoolParam = isSuperAdmin && selectedSchoolId ? `&school_id=${encodeURIComponent(selectedSchoolId)}` : "";

  const studentWordMutation = useMutation({
    mutationFn: async (studentId: EntityId) => {
      const res = await api.get<Blob>(
        `/reports/students/${studentId}/docx?semester=${semesterNumber}&academic_year=${encodeURIComponent(academicYearValue)}${schoolParam}`,
        { responseType: "blob", timeout: 60_000 },
      );
      const st = students.find((s) => String(getEntityId(s)) === String(studentId));
      const stName = st?.nama || String(studentId);
      const safeStudentName = stName.replace(/[^a-zA-Z0-9._-]+/g, "_").replace(/^_+|_+$/g, "") || String(studentId);
      const safeYear = academicYearValue.replace(/[^a-zA-Z0-9._-]+/g, "_").replace(/^_+|_+$/g, "");
      const fallbackFilename = `rapor_siswa_${safeStudentName}_s${semesterNumber}_${safeYear}.docx`;
      const headerFilename = extractFilenameFromDisposition(res.headers?.["content-disposition"]);
      const filename = headerFilename || fallbackFilename;
      const docxMime = "application/vnd.openxmlformats-officedocument.wordprocessingml.document";
      const blob = res.data instanceof Blob ? res.data : new Blob([res.data], { type: docxMime });
      const url = URL.createObjectURL(blob);
      const link = document.createElement("a");
      link.href = url;
      link.download = filename;
      document.body.appendChild(link);
      link.click();
      link.remove();
      window.setTimeout(() => URL.revokeObjectURL(url), 1000);
    },
    onSuccess: () => showToast("File Word rapor siswa berhasil diunduh", "success"),
    onError: (error) => showPdfErrorToast(error, "Gagal mengunduh file Word rapor siswa", showToast),
  });

  const studentCategoryReportMutation = useMutation({
    mutationFn: async ({ categoryCode, targetId }: CategoryPrintVariables) => {
      const res = await api.get<Blob>(`/reports/categories/${categoryCode}/students/${targetId}/pdf`, {
        params: { semester: semesterNumber, academic_year: academicYearValue },
        responseType: "blob",
      });
      const st = students.find((s) => String(getEntityId(s)) === String(targetId));
      const stName = st?.nama || String(targetId);
      await openPdfBlob(res.data, `Rapor_${categoryLabel(categoryCode, categories)}_${stName}_S${semesterNumber}.pdf`);
    },
    onSuccess: (_data, variables) => showToast(`Berhasil membuka rapor ${categoryLabel(variables.categoryCode, categories)} siswa`, "success"),
    onError: (error, variables) => showPdfErrorToast(error, `Gagal membuka rapor ${categoryLabel(variables.categoryCode, categories)} siswa`, showToast),
  });

  const studentPreviewMutation = useMutation({
    mutationFn: async (studentId: EntityId) => {
      const res = await api.get(`/reports/students/${studentId}/preview`, { params: { semester: semesterNumber, academic_year: academicYearValue }, responseType: "blob" });
      const url = URL.createObjectURL(new Blob([res.data], { type: "text/html" }));
      window.open(url, "_blank");
      setTimeout(() => URL.revokeObjectURL(url), 60000);
    },
    onError: () => showToast("Gagal membuka preview rapor siswa", "error"),
  });

  const [unlockTarget, setUnlockTarget] = useState<{ studentId: EntityId; studentName: string } | null>(null);

  const openKurmerPrint = (studentId: EntityId) => {
    const params = new URLSearchParams({
      academic_year: academicYearValue,
      semester: String(semesterNumber),
      paper: paperSize,
    });
    if (isSuperAdmin && selectedSchoolId) {
      params.set("school_id", selectedSchoolId);
    }
    window.open(`/print/report/${encodeURIComponent(String(studentId))}?${params.toString()}`, "_blank");
  };

  if (enrollmentsQ.isPending || studentsQ.isPending) {
    return (
      <div className="space-y-2.5 bg-[#FAF7F2]/60 p-3 sm:p-4" aria-busy="true" aria-label="Memuat daftar siswa">
        {Array.from({ length: 4 }).map((_, idx) => (
          <div key={idx} className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-[#E7DFD3] bg-white p-3.5">
            <div className="flex items-center gap-2.5">
              <div className="size-6 animate-pulse rounded-full bg-[#F4EDE2]" />
              <div className="space-y-1.5">
                <div className="h-3.5 w-36 animate-pulse rounded bg-[#F4EDE2]" />
                <div className="h-3 w-24 animate-pulse rounded bg-[#FAF7F2]" />
              </div>
            </div>
            <div className="flex gap-2">
              <div className="h-9 w-20 animate-pulse rounded-lg bg-[#FFF3EB]" />
              <div className="h-9 w-24 animate-pulse rounded-lg bg-[#F4EDE2]" />
            </div>
          </div>
        ))}
      </div>
    );
  }

  const enrollments = extractList<{ id?: EntityId; student_id: EntityId; class_id: EntityId }>(enrollmentsQ.data);
  const students = extractList<ReportStudent>(studentsQ.data);
  // Checklist berasal dari ClassReportRow (satu query untuk cetak kelas & siswa).
  const checklistByStudent = new Map((checklist?.students ?? []).map((item) => [String(item.student_id), item]));

  const enrolledStudents = enrollments.map(e => {
    return {
      enrollment: e,
      student: students.find(s => String(getEntityId(s)) === String(e.student_id))
    };
  }).filter((x): x is { enrollment: { id?: EntityId; student_id: EntityId; class_id: EntityId }; student: ReportStudent } => Boolean(x.student));

  if (enrolledStudents.length === 0) {
    return <div className="p-6 text-center text-sm font-medium text-[#57534E] bg-[#FAF7F2]/60">Tidak ada siswa yang aktif di kelas ini pada term ini.</div>;
  }

  return (
    <div className="bg-[#FAF7F2]/60 border-t border-[#E7DFD3] p-2.5 sm:p-4">
      {/* Kartu siswa mobile (< md): tanpa scroll horizontal */}
      <ul className="space-y-2.5 md:hidden">
        {enrolledStudents.map((row, idx) => {
          const studentId = getEntityId(row.student);
          const categoryVars = studentCategoryReportMutation.isPending ? studentCategoryReportMutation.variables : undefined;
          const studentPendingKey: string | null =
            categoryVars && categoryVars.targetId === studentId
              ? categoryVars.categoryCode
              : studentReportMutation.isPending && studentReportMutation.variables === studentId
                ? "full"
                : null;
          const item = checklistByStudent.get(String(studentId));
          const previewPending = studentPreviewMutation.isPending && studentPreviewMutation.variables === studentId;
          const wordPending = studentWordMutation.isPending && studentWordMutation.variables === studentId;
          return (
            <li key={String(studentId)} className="rounded-xl border border-[#E7DFD3] bg-white p-3 shadow-xs">
              <div className="flex items-start gap-2.5">
                <span className="inline-flex size-6 shrink-0 items-center justify-center rounded-full bg-[#FAF7F2] font-mono text-xs font-bold text-[#57534E] ring-1 ring-[#E7DFD3] tabular-nums">{idx + 1}</span>
                <div className="min-w-0 flex-1">
                  <div className="break-words font-semibold leading-snug text-[#1C1917]">{row.student.nama}</div>
                  <div className="font-mono text-xs text-[#57534E] tabular-nums">NISN: {row.student.nisn || "-"}</div>
                </div>
              </div>
              <div className="mt-2">
                {checklistPending ? (
                  <span className="inline-block h-5 w-24 animate-pulse rounded-full bg-[#F4EDE2]" aria-label="Memuat checklist" />
                ) : !item ? (
                  <span className="text-xs text-[#57534E]">-</span>
                ) : item.complete ? (
                  <span className="inline-flex rounded-full bg-[#F0FDF4] px-2.5 py-0.5 text-xs font-semibold text-[#166534] ring-1 ring-[#BBF7D0]">Lengkap</span>
                ) : (
                  <span className="inline-flex rounded-xl bg-rose-50 px-2.5 py-1 text-xs font-medium leading-snug text-rose-700">Kurang: {item.missing.join(", ")}</span>
                )}
              </div>
              <div className="mt-3 flex flex-wrap items-center gap-2">
                {isSdSmpSma ? (
                  <>
                    <button
                      type="button"
                      onClick={() => onOpenSnapshot(studentId, row.student.nama || "Siswa")}
                      className="inline-flex min-h-11 items-center gap-1.5 rounded-xl bg-[#C2410C] px-3 py-1.5 text-xs font-semibold text-white transition hover:bg-[#9A3412]"
                    >
                      <Eye className="size-3.5" />
                      Lihat Rapor
                    </button>
                    <button
                      type="button"
                      onClick={() => openKurmerPrint(studentId)}
                      className="inline-flex min-h-11 items-center gap-1.5 rounded-xl border border-[#E7DFD3] bg-[#FAF7F2] px-3 py-1.5 text-xs font-semibold text-[#1C1917] hover:bg-[#FFF3EB]"
                    >
                      <PrinterIcon className="size-3.5" />
                      Cetak ({paperSize.toUpperCase()})
                    </button>
                    <button
                      type="button"
                      disabled={studentPendingKey === "full"}
                      onClick={() => studentReportMutation.mutate(studentId)}
                      className="inline-flex min-h-11 items-center gap-1.5 rounded-xl border border-[#E7DFD3] bg-white px-3 py-1.5 text-xs font-semibold text-[#1C1917] hover:bg-[#FAF7F2] disabled:opacity-50"
                    >
                      {studentPendingKey === "full" ? <Loader2Icon className="size-3.5 animate-spin" /> : <FileTextIcon className="size-3.5" />}
                      PDF
                    </button>
                  </>
                ) : (
                  <>
                    <button
                      type="button"
                      title="Preview Rapor Siswa"
                      disabled={previewPending}
                      onClick={() => studentPreviewMutation.mutate(studentId)}
                      className="inline-flex min-h-11 items-center gap-1.5 rounded-lg bg-[#FFF3EB] px-3 py-1.5 text-xs font-semibold text-[#9A3412] transition-colors hover:bg-[#FFEDD5] disabled:opacity-50"
                    >
                      {previewPending ? <Loader2Icon className="h-3.5 w-3.5 animate-spin" /> : <PrinterIcon className="h-3.5 w-3.5" />}
                      Preview
                    </button>
                    <CategoryPrintSplitButton
                      categories={categories}
                      pendingKey={studentPendingKey}
                      onPrintFull={() => studentReportMutation.mutate(studentId)}
                      onPrintCategory={(categoryCode) =>
                        studentCategoryReportMutation.mutate({ categoryCode, targetId: studentId })
                      }
                    />
                    <button
                      type="button"
                      title="Unduh Rapor Word (.docx)"
                      disabled={wordPending}
                      onClick={() => studentWordMutation.mutate(studentId)}
                      className="inline-flex min-h-11 items-center gap-1.5 rounded-lg bg-sky-50 px-3 py-1.5 text-xs font-semibold text-sky-700 transition-colors hover:bg-sky-100 disabled:opacity-50"
                    >
                      {wordPending ? <Loader2Icon className="h-3.5 w-3.5 animate-spin" /> : <FileTextIcon className="h-3.5 w-3.5" />}
                      Word
                    </button>
                  </>
                )}
                {canUnlock && (
                  <button
                    type="button"
                    title="Buka kunci rapor final"
                    onClick={() => setUnlockTarget({ studentId, studentName: row.student.nama || "Siswa" })}
                    className="inline-flex min-h-11 items-center gap-1.5 rounded-xl bg-rose-50 px-3 py-1.5 text-xs font-semibold text-rose-700 transition-colors hover:bg-rose-100"
                  >
                    <LockOpen className="size-3.5" />
                    Buka Kunci
                  </button>
                )}
              </div>
            </li>
          );
        })}
      </ul>
      <div className="ml-0 hidden overflow-x-auto rounded-xl border border-[#E7DFD3] bg-white shadow-xs md:ml-8 md:block">
        <table className="w-full text-sm text-left text-[#57534E]">
          <thead className="bg-[#FAF7F2] border-b border-[#E7DFD3]">
            <tr>
              <th className="px-4 py-3 font-semibold text-[#57534E] w-16 text-center">No</th>
              <th className="px-4 py-3 font-semibold text-[#57534E]">Nama Siswa</th>
              <th className="px-4 py-3 font-semibold text-[#57534E]">NISN</th>
              <th className="px-4 py-3 font-semibold text-[#57534E]">Checklist</th>
              <th className="px-4 py-3 font-semibold text-[#57534E] text-right">Aksi</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-[#F4EDE2]">
            {enrolledStudents.map((row, idx) => {
              const studentId = getEntityId(row.student);
              const categoryVars = studentCategoryReportMutation.isPending ? studentCategoryReportMutation.variables : undefined;
              const studentPendingKey: string | null =
                categoryVars && categoryVars.targetId === studentId
                  ? categoryVars.categoryCode
                  : studentReportMutation.isPending && studentReportMutation.variables === studentId
                    ? "full"
                    : null;
              const previewPending = studentPreviewMutation.isPending && studentPreviewMutation.variables === studentId;
              const wordPending = studentWordMutation.isPending && studentWordMutation.variables === studentId;
              return (
              <tr key={String(studentId)} className="hover:bg-[#FAF7F2]/70 transition-colors">
                <td className="px-4 py-3 text-center font-mono text-[#57534E] tabular-nums">{idx + 1}</td>
                <td className="px-4 py-3 font-medium text-[#1C1917]">{row.student.nama}</td>
                <td className="px-4 py-3 font-mono text-[#57534E] tabular-nums">{row.student.nisn || "-"}</td>
                <td className="px-4 py-3">
                  {(() => {
                    const item = checklistByStudent.get(String(studentId));
                    if (checklistPending) return <span className="inline-block h-5 w-24 animate-pulse rounded-full bg-[#F4EDE2]" aria-label="Memuat checklist" />;
                    if (!item) return <span className="text-xs text-[#57534E]">-</span>;
                    return item.complete ? (
                      <span className="inline-flex rounded-full bg-[#F0FDF4] px-2.5 py-0.5 text-xs font-semibold text-[#166534] ring-1 ring-[#BBF7D0]">Lengkap</span>
                    ) : (
                      <span className="text-xs font-medium text-rose-700">Kurang: {item.missing.join(", ")}</span>
                    );
                  })()}
                </td>
                <td className="px-4 py-2 text-right">
                  <div className="inline-flex items-center justify-end gap-2">
                    {isSdSmpSma ? (
                      <>
                        <button
                          type="button"
                          title="Lihat Pratinjau Rapor Kurikulum Merdeka"
                          onClick={() => onOpenSnapshot(studentId, row.student.nama || "Siswa")}
                          className="inline-flex items-center gap-1.5 rounded-xl bg-[#C2410C] px-3 py-1.5 text-xs font-semibold text-white transition hover:bg-[#9A3412]"
                        >
                          <Eye className="size-3.5" />
                          Lihat Rapor
                        </button>
                        <button
                          type="button"
                          title={`Cetak HTML (${paperSize.toUpperCase()})`}
                          onClick={() => openKurmerPrint(studentId)}
                          className="inline-flex items-center gap-1.5 rounded-xl border border-[#E7DFD3] bg-[#FAF7F2] px-2.5 py-1.5 text-xs font-semibold text-[#1C1917] transition hover:border-[#FDBA74] hover:bg-[#FFF3EB] hover:text-[#9A3412]"
                        >
                          <PrinterIcon className="size-3.5" />
                          Cetak
                        </button>
                        <button
                          type="button"
                          title={`Unduh PDF (${paperSize.toUpperCase()})`}
                          disabled={studentPendingKey === "full"}
                          onClick={() => studentReportMutation.mutate(studentId)}
                          className="inline-flex items-center gap-1.5 rounded-xl border border-[#E7DFD3] bg-white px-2.5 py-1.5 text-xs font-semibold text-[#1C1917] transition hover:bg-[#FAF7F2] disabled:opacity-50"
                        >
                          {studentPendingKey === "full" ? <Loader2Icon className="size-3.5 animate-spin" /> : <FileTextIcon className="size-3.5" />}
                          PDF ({paperSize.toUpperCase()})
                        </button>
                      </>
                    ) : (
                      <>
                        <button
                          type="button"
                          title="Preview Rapor Siswa"
                          disabled={previewPending}
                          onClick={() => studentPreviewMutation.mutate(studentId)}
                          className="inline-flex items-center gap-1.5 rounded-lg bg-[#FFF3EB] px-3 py-1.5 text-xs font-semibold text-[#9A3412] transition-colors hover:bg-[#FFEDD5] disabled:opacity-50"
                        >
                          {previewPending ? <Loader2Icon className="h-3.5 w-3.5 animate-spin" /> : <PrinterIcon className="h-3.5 w-3.5" />}
                          Preview
                        </button>
                        <CategoryPrintSplitButton
                          categories={categories}
                          pendingKey={studentPendingKey}
                          onPrintFull={() => studentReportMutation.mutate(studentId)}
                          onPrintCategory={(categoryCode) =>
                            studentCategoryReportMutation.mutate({ categoryCode, targetId: studentId })
                          }
                        />
                        <button
                          type="button"
                          title="Unduh Rapor Word (.docx)"
                          disabled={wordPending}
                          onClick={() => studentWordMutation.mutate(studentId)}
                          className="inline-flex items-center gap-1.5 rounded-lg bg-sky-50 px-3 py-1.5 text-xs font-semibold text-sky-700 transition-colors hover:bg-sky-100 disabled:opacity-50"
                        >
                          {wordPending ? <Loader2Icon className="h-3.5 w-3.5 animate-spin" /> : <FileTextIcon className="h-3.5 w-3.5" />}
                          Word
                        </button>
                      </>
                    )}
                    {canUnlock && (
                      <button
                        type="button"
                        title="Buka kunci rapor final (Admin)"
                        onClick={() => setUnlockTarget({ studentId, studentName: row.student.nama || "Siswa" })}
                        className="inline-flex items-center gap-1.5 rounded-xl bg-rose-50 px-2.5 py-1.5 text-xs font-semibold text-rose-700 transition-colors hover:bg-rose-100"
                      >
                        <LockOpen className="size-3.5" />
                        Buka Kunci
                      </button>
                    )}
                  </div>
                </td>
              </tr>
             );
            })}
          </tbody>
        </table>
      </div>

      {canUnlock && (
        <UnlockReportModal
          open={Boolean(unlockTarget)}
          studentId={unlockTarget?.studentId ?? null}
          studentName={unlockTarget?.studentName ?? ""}
          academicYear={academicYearValue}
          semester={semesterNumber}
          onClose={() => setUnlockTarget(null)}
          onUnlocked={() => {
            setUnlockTarget(null);
            refetchChecklist();
          }}
        />
      )}
    </div>
  );
}

function ClassStudentsMasterList({ classId, semesterNumber, academicYearValue }: { classId: EntityId; semesterNumber?: number; academicYearValue?: string }) {
  const { selectedSchoolId } = useSchool();
  const { showToast } = useToast();
  const claims = auth.getClaims();

  const studentsQ = useQuery({
    queryKey: ["students-lookup", selectedSchoolId, claims?.role ?? "", claims?.username ?? ""],
    queryFn: async () => (await api.get<ListResponse<ReportStudent>>(`/students?offset=0&limit=1000&fields=summary${selectedSchoolId ? `&school_id=${selectedSchoolId}` : ""}`)).data
  });

  const coverMutation = useMutation({
    mutationFn: async (studentId: EntityId) => {
      const res = await api.get<Blob>(`/reports/students/${studentId}/cover`, {
        params: { semester: semesterNumber, academic_year: academicYearValue },
        responseType: "blob",
      });
      const blob = new Blob([res.data], { type: "text/html; charset=utf-8" });
      const url = URL.createObjectURL(blob);
      window.open(url, "_blank");
      window.setTimeout(() => URL.revokeObjectURL(url), 60_000);
    },
    onSuccess: () => showToast("Halaman sampul & biodata dibuka di tab baru", "success"),
    onError: (e: unknown) => showPdfErrorToast(e, "Gagal membuka sampul & biodata", showToast),
  });

  const coverPdfMutation = useMutation({
    mutationFn: async (studentId: EntityId) => {
      const res = await api.get<Blob>(`/reports/students/${studentId}/cover-pdf`, {
        params: { semester: semesterNumber, academic_year: academicYearValue },
        responseType: "blob",
      });
      const st = allStudents.find((s) => String(getEntityId(s)) === String(studentId));
      const stName = st?.nama || String(studentId);
      await openPdfBlob(res.data, `Sampul_Biodata_${stName}.pdf`);
    },
    onSuccess: () => showToast("PDF sampul & biodata dibuka di tab baru", "success"),
    onError: (e: unknown) => showPdfErrorToast(e, "Gagal membuka PDF sampul & biodata", showToast),
  });

  if (studentsQ.isPending) {
    return (
      <div className="space-y-2.5 bg-slate-50/50 p-3 sm:p-4" aria-busy="true" aria-label="Memuat daftar siswa">
        {Array.from({ length: 4 }).map((_, idx) => (
          <div key={idx} className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-[#E7DFD3] bg-white p-3.5">
            <div className="flex items-center gap-2.5">
              <div className="size-6 animate-pulse rounded-full bg-slate-200" />
              <div className="space-y-1.5">
                <div className="h-3.5 w-36 animate-pulse rounded bg-slate-200" />
                <div className="h-3 w-24 animate-pulse rounded bg-slate-100" />
              </div>
            </div>
            <div className="flex gap-2">
              <div className="h-9 w-28 animate-pulse rounded-lg bg-[#FFF3EB]" />
              <div className="h-9 w-16 animate-pulse rounded-lg bg-indigo-100/60" />
            </div>
          </div>
        ))}
      </div>
    );
  }

  const allStudents = extractList<ReportStudent>(studentsQ.data);
  const classStudents = allStudents.filter(s => String(s.class_id) === String(classId) || (s.class && String(getEntityId(s.class)) === String(classId)));

  if (classStudents.length === 0) {
    return <div className="p-6 text-center text-sm font-medium text-slate-500 bg-slate-50/50">Tidak ada siswa di kelas master ini.</div>;
  }

  return (
    <div className="bg-slate-50/50 border-t-2 border-indigo-100/50 p-2.5 sm:p-4">
      {/* Kartu siswa mobile (< md): tanpa scroll horizontal */}
      <ul className="space-y-2.5 md:hidden">
        {classStudents.map((student, idx) => {
          const sid = getEntityId(student);
          const htmlPending = coverMutation.isPending && coverMutation.variables === sid;
          const pdfPending = coverPdfMutation.isPending && coverPdfMutation.variables === sid;
          return (
            <li key={String(sid)} className="rounded-xl border border-[#E7DFD3] bg-white p-3 shadow-xs">
              <div className="flex items-start gap-2.5">
                <span className="inline-flex size-6 shrink-0 items-center justify-center rounded-full bg-slate-100 text-xs font-bold text-slate-600">{idx + 1}</span>
                <div className="min-w-0 flex-1">
                  <div className="break-words font-semibold leading-snug text-slate-900">{student.nama}</div>
                  <div className="text-xs text-slate-500">NISN: {student.nisn || "-"}</div>
                </div>
              </div>
              <div className="mt-3 flex flex-wrap items-center gap-2">
                <button
                  type="button"
                  title="Cetak Sampul & Biodata (layout baku + watermark kelas)"
                  disabled={htmlPending}
                  onClick={() => coverMutation.mutate(sid)}
                  className="inline-flex min-h-11 items-center gap-1.5 rounded-lg bg-[#FFF3EB] px-3 py-1.5 text-xs font-semibold text-[#9A3412] transition-colors hover:bg-[#FFEDD5] disabled:opacity-50"
                >
                  {htmlPending ? <Loader2Icon className="w-3.5 h-3.5 animate-spin" /> : <PrinterIcon className="w-3.5 h-3.5" />}
                  Cetak Sampul
                </button>
                <button
                  type="button"
                  title="Buka langsung sebagai PDF"
                  disabled={pdfPending}
                  onClick={() => coverPdfMutation.mutate(sid)}
                  className="inline-flex min-h-11 items-center gap-1.5 rounded-lg bg-indigo-50 px-3 py-1.5 text-xs font-semibold text-indigo-700 transition-colors hover:bg-indigo-100 disabled:opacity-50"
                >
                  {pdfPending ? <Loader2Icon className="w-3.5 h-3.5 animate-spin" /> : <FileText className="w-3.5 h-3.5" />}
                  PDF
                </button>
              </div>
            </li>
          );
        })}
      </ul>
      <div className="ml-0 hidden overflow-x-auto rounded-xl border border-[#E7DFD3] bg-white shadow-sm md:ml-8 md:block">
        <table className="w-full text-sm text-left text-slate-600">
          <thead className="bg-slate-50 border-b border-slate-200">
            <tr>
              <th className="px-4 py-3 font-semibold text-slate-700 w-16 text-center">No</th>
              <th className="px-4 py-3 font-semibold text-slate-700">Nama Siswa</th>
              <th className="px-4 py-3 font-semibold text-slate-700">NISN</th>
              <th className="px-4 py-3 font-semibold text-slate-700 text-right">Aksi</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-slate-100">
            {classStudents.map((student, idx) => {
              const sid = getEntityId(student);
              const htmlPending = coverMutation.isPending && coverMutation.variables === sid;
              const pdfPending = coverPdfMutation.isPending && coverPdfMutation.variables === sid;
              return (
                <tr key={String(sid)} className="hover:bg-slate-50/80 transition-colors">
                  <td className="px-4 py-3 text-center text-slate-500">{idx + 1}</td>
                  <td className="px-4 py-3 font-medium text-slate-900">{student.nama}</td>
                  <td className="px-4 py-3 text-slate-500">{student.nisn || "-"}</td>
                  <td className="px-4 py-2 text-right">
                    <div className="inline-flex items-center gap-2">
                      <button
                        type="button"
                        title="Cetak Sampul & Biodata (layout baku + watermark kelas)"
                        disabled={htmlPending}
                        onClick={() => coverMutation.mutate(sid)}
                        className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-[#FFF3EB] text-[#9A3412] hover:bg-[#FFEDD5] font-semibold transition-colors text-xs disabled:opacity-50"
                      >
                        {htmlPending ? <Loader2Icon className="w-3.5 h-3.5 animate-spin" /> : <PrinterIcon className="w-3.5 h-3.5" />}
                        Cetak Sampul
                      </button>
                      <button
                        type="button"
                        title="Buka langsung sebagai PDF"
                        disabled={pdfPending}
                        onClick={() => coverPdfMutation.mutate(sid)}
                        className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-indigo-50 text-indigo-700 hover:bg-indigo-100 font-semibold transition-colors text-xs disabled:opacity-50"
                      >
                        {pdfPending ? <Loader2Icon className="w-3.5 h-3.5 animate-spin" /> : <FileText className="w-3.5 h-3.5" />}
                        PDF
                      </button>
                    </div>
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>
    </div>
  );
}
