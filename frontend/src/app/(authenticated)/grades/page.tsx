"use client";

import { Suspense, useCallback, useMemo, useState, useEffect, useRef, Fragment, type ReactNode } from "react";
import { useSearchParams } from "next/navigation";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "@/lib/api/client";
import type { EntityId, ListResponse } from "@/types/api";
import { getEntityId } from "@/types/api";
import type { Student } from "@/types/student";
import type { ClassItem } from "@/types/class";
import type { Teacher } from "@/types/teacher";
import { teacherDisplayName } from "@/types/teacher";
import type { AssessmentType } from "@/types/assessment_type";
import { DataTable } from "@/components/ui/data-table";
import { FilterableSelect } from "@/components/ui/filterable-select";
import { Modal } from "@/components/ui/modal";
import { AutosaveStatus, GradeEmptyState, GradeTableContainer, GradeTableSkeleton, type AutosaveState } from "@/components/ui/grade-table-container";
import { FieldError, getErrorMessage } from "@/components/ui/form-field";
import { useToast } from "@/components/ui/toast-provider";
import { useCellAutosave, type SaveCellArgs } from "@/hooks/use-cell-autosave";
import { useGradeGridNavigation } from "@/hooks/use-grade-grid-navigation";
import { auth, isStudentOrParent } from "@/lib/auth";
import { AlertCircle, ChevronLeft, GraduationCap, Users, LayoutGrid, Check, Loader2, Sparkles, SparklesIcon, BookOpen, BookOpenIcon, CameraIcon, ChevronRight, ChevronDown, ClipboardListIcon, Save, ImageOff, ImagePlus, Trash2, HeartPulse, Bot, MessageSquare, PanelLeftClose, PanelLeftOpen, Folder, FolderOpen, Lock, RotateCcw, ZoomInIcon } from "lucide-react";

import { compressImage } from "@/lib/image-compression";
import { useSchool } from "@/context/school-context";
import { SdSmpSmaGradesView } from "@/components/gradebook/sd-smp-sma-grades-view";

type Enrollment = {
  id?: EntityId;
  student_id: EntityId;
  class_id: EntityId;
  academic_year: string;
  semester: number;
  is_active: boolean;
};

type SemesterItem = {
  id?: EntityId;
  academic_year_id: EntityId;
  name: string;
  order_no: number;
  is_active?: boolean;
};

type AcademicYearItem = {
  id?: EntityId;
  year: string;
  is_active?: boolean;
};

type GradeBookNode = { id: EntityId; title: string; semester?: number; order_no?: number; code?: string; assessment_type_id?: string | null; children?: GradeBookNode[] };

type AssessmentGroupSubject = {
  id?: EntityId;
  assessment_group_id: EntityId;
  book_id: EntityId;
  book?: {
    id: EntityId;
    title: string;
    parent_id?: string | null;
    assessment_type_id?: string | null;
    category?: string;
    node_type?: string;
    semester?: number;
    order_no?: number;
    code?: string;
    children?: GradeBookNode[];
  };
};

type AssessmentGroup = {
  id?: EntityId;
  class_id: EntityId;
  name: string;
  subjects?: AssessmentGroupSubject[];
};

const matchesGradeSemester = (semester: number | undefined, activeSemester: number): boolean =>
  semester === undefined || semester === 0 || semester === activeSemester;

/**
 * Strict explicit-leaf collector: traverses `items` in exact tree order and
 * returns ONLY leaf nodes (`!item.children || item.children.length === 0`)
 * explicitly present in `assignedIds` and matching `activeSemester`.
 * Never auto-expands unchecked descendants via container/ancestor assignment.
 */
const collectExplicitAssignedLeaves = (
  items: GradeBookNode[],
  assignedIds: Set<string>,
  activeSemester: number,
): GradeBookNode[] => {
  return items.flatMap((item) => {
    if (item.children && item.children.length > 0) {
      return collectExplicitAssignedLeaves(item.children, assignedIds, activeSemester);
    }
    return assignedIds.has(String(item.id)) && matchesGradeSemester(item.semester, activeSemester)
      ? [item]
      : [];
  });
};

/**
 * Returns true iff a root assessment-group subject has active assigned content
 * for `activeSemester`:
 * - Leaf Level-1 subject (no children in `books`): explicitly assigned & matches semester.
 * - Container Level-1 subject (has children): has >= 1 explicit assigned leaf in `activeSemester`.
 */
const hasActiveAssignedRootContent = (
  subject: AssessmentGroupSubject,
  assignedIds: Set<string>,
  activeSemester: number,
): boolean => {
  const book = subject.book;
  if (!book || book.parent_id) return false;
  if (!matchesGradeSemester(book.semester, activeSemester)) return false;
  if (!book.children || book.children.length === 0) {
    return assignedIds.has(String(subject.book_id));
  }
  return collectExplicitAssignedLeaves(book.children, assignedIds, activeSemester).length > 0;
};

type GradeItem = {
  id?: EntityId;
  semester_id?: EntityId;
  enrollment_id?: EntityId;
  student_id: EntityId;
  book_id: EntityId;
  semester: number;
  academic_year: string;
  final_score: number;
  notes?: string;
};

type AttendanceItem = {
  id?: EntityId;
  school_id?: EntityId;
  student_id: EntityId;
  enrollment_id?: EntityId;
  semester: number;
  academic_year: string;
  sick_days: number;
  permission_days: number;
  absent_days: number;
  present_days: number;
};

type ReportNoteItem = {
  id?: EntityId;
  school_id?: EntityId;
  student_id: EntityId;
  enrollment_id?: EntityId;
  semester: number;
  academic_year: string;
  homeroom_comment: string;
};

type ParentReflectionItem = {
  id?: EntityId;
  school_id?: EntityId;
  student_id: EntityId;
  enrollment_id?: EntityId;
  semester: number;
  academic_year: string;
  reflection: string;
  status: "draft" | "confirmed";
  confirmed_at?: string | null;
  history_json?: string;
};

type NarrativeItem = {
  id: EntityId;
  student_id: EntityId;
  book_id?: EntityId;
  generated_text: string;
  final_text: string;
  manually_edited: boolean;
  status?: "generated" | "needs_narrative" | "manual";
  unmapped_items?: string[];
  book?: { id?: EntityId; title?: string; order_no?: number; category?: string };
};
type ActiveNarrativeElement = {
  book_id: EntityId;
  title: string;
  category?: string;
  order_no?: number;
};
type DefaultNarrativesMap = Record<string, Record<string, string>>;
type EvidenceItem = { id: EntityId; student_id: EntityId; book_id: EntityId; file_url: string; original_name: string; caption: string; display_order: number; book?: { title?: string } };
type HealthItem = { id?: EntityId; student_id: EntityId; enrollment_id?: EntityId; semester: number; academic_year: string; period: number; examination_date?: string | null; nutrition_status: number; hair_head: number; vision_eyes: number; hearing_ears: number; nose: number; mouth_teeth: number; skin: number; nails: number; body_hygiene: number; clothing_hygiene: number; weight_kg?: number | null; height_cm?: number | null; head_circumference_cm?: number | null; notes?: string };
type GradeSaveArgs = SaveCellArgs & { payload: Record<string, unknown> };

function extractList<T>(raw: unknown): T[] {
  if (Array.isArray(raw)) return raw as T[];
  if (raw && typeof raw === "object" && "data" in raw && Array.isArray((raw as { data: unknown }).data)) {
    return (raw as { data: T[] }).data;
  }
  return [];
}

type WorkspaceTab = "grades" | "notes" | "narratives" | "evidence" | "health";

function parseWorkspaceTab(raw: string | null): WorkspaceTab | null {
  if (raw === "grades" || raw === "notes" || raw === "narratives" || raw === "evidence" || raw === "health") {
    return raw;
  }
  return null;
}

// Main Component
export default function GradesPage() {
  return (
    <Suspense fallback={<div className="rounded-2xl bg-white p-6 text-sm font-medium text-slate-500 ring-1 ring-slate-100">Memuat ruang penilaian...</div>}>
      <GradesPageGate />
    </Suspense>
  );
}

function GradesPageGate() {
  const { isSdSmpSma, isLoading } = useSchool();
  if (isLoading) {
    return (
      <div className="rounded-2xl bg-white p-6 text-sm font-medium text-slate-500 ring-1 ring-slate-100">
        Memuat ruang penilaian...
      </div>
    );
  }
  if (isSdSmpSma) {
    return <SdSmpSmaGradesView />;
  }
  return <GradesPageContent />;
}

function GradesPageContent() {
  const { selectedSchoolId } = useSchool();
  const searchParams = useSearchParams();
  const claims = auth.getClaims();
  const role = claims?.role;
  const currentUsername = claims?.username;

  const paramClassId = searchParams.get("class_id") ?? "";
  const paramTab = parseWorkspaceTab(searchParams.get("tab"));
  const paramStudentId = searchParams.get("student_id") ?? "";
  const paramAY = searchParams.get("academic_year") ?? "";
  const paramSem = searchParams.get("semester") ?? "";

  const [activeAY, setActiveAY] = useState<string>("");
  const [activeSem, setActiveSem] = useState<EntityId>("");
  const [selectedClass, setSelectedClass] = useState<ClassItem | null>(null);
  const [dismissedClassParam, setDismissedClassParam] = useState<string>("");

  const academicYearsQuery = useQuery({ queryKey: ["academic-years-lookup", selectedSchoolId, currentUsername ?? ""], queryFn: async () => (await api.get<ListResponse<AcademicYearItem>>(`/academic-years?offset=0&limit=200${selectedSchoolId ? `&school_id=${selectedSchoolId}` : ""}`)).data });
  const semestersQuery = useQuery({ queryKey: ["semesters-lookup", selectedSchoolId, currentUsername ?? ""], queryFn: async () => (await api.get<ListResponse<SemesterItem>>(`/semesters?offset=0&limit=200${selectedSchoolId ? `&school_id=${selectedSchoolId}` : ""}`)).data });
  const classesQuery = useQuery({ queryKey: ["classes-lookup", selectedSchoolId, role ?? "", currentUsername ?? ""], queryFn: async () => (await api.get<ListResponse<ClassItem>>(`/classes?offset=0&limit=200${selectedSchoolId ? `&school_id=${selectedSchoolId}` : ""}`)).data });
  const teachersQuery = useQuery({
    queryKey: ["teachers-lookup", selectedSchoolId, currentUsername ?? ""],
    enabled: Boolean(role) && !isStudentOrParent(role),
    queryFn: async () => (await api.get<ListResponse<Teacher>>(`/teachers?offset=0&limit=300&fields=summary${selectedSchoolId ? `&school_id=${selectedSchoolId}` : ""}`)).data,
  });
  const studentsQuery = useQuery({ queryKey: ["students-lookup", selectedSchoolId, role ?? "", currentUsername ?? ""], queryFn: async () => (await api.get<ListResponse<Student>>(`/students?offset=0&limit=1000&fields=summary${selectedSchoolId ? `&school_id=${selectedSchoolId}` : ""}`)).data });

  const academicYearList = useMemo(() => extractList<AcademicYearItem>(academicYearsQuery.data), [academicYearsQuery.data]);
  const semesterList = useMemo(() => extractList<SemesterItem>(semestersQuery.data), [semestersQuery.data]);
  const classList = useMemo(() => extractList<ClassItem>(classesQuery.data), [classesQuery.data]);
  const teacherList = useMemo(() => extractList<Teacher>(teachersQuery.data), [teachersQuery.data]);
  const studentList = useMemo(() => extractList<Student>(studentsQuery.data), [studentsQuery.data]);

  // Auto-select the URL param academic year / active academic year (fallback: most recent)
  // and matching semester synchronously. Manual choices still win.
  const activeYear = academicYearList.find((y) => y.is_active) ?? academicYearList[academicYearList.length - 1];
  const paramAYMatch = paramAY
    ? academicYearList.find((y) => y.year === paramAY || String(getEntityId(y)) === paramAY)
    : undefined;
  const effectiveAY = activeAY || (paramAYMatch ? getEntityId(paramAYMatch) : activeYear ? getEntityId(activeYear) : "");
  const semsForYear = useMemo(
    () =>
      semesterList
        .filter((s) => String(s.academic_year_id) === String(effectiveAY))
        .sort((a, b) => a.order_no - b.order_no),
    [semesterList, effectiveAY],
  );
  const activeSemObj = semsForYear.find((s) => s.is_active) ?? semsForYear[0];
  const paramSemMatch = paramSem
    ? semsForYear.find((s) => String(s.order_no) === paramSem || String(getEntityId(s)) === paramSem)
    : undefined;
  const effectiveSem = activeSem || (paramSemMatch ? getEntityId(paramSemMatch) : activeSemObj ? getEntityId(activeSemObj) : "");

  const classesToShow = useMemo(() => {
    let list = classList;
    if (role !== "super_admin" && role !== "admin") {
      if (!currentUsername || teachersQuery.isLoading) return [];
      const me = teacherList.find((t) => t.username === currentUsername);
      if (!me) return [];
      list = list.filter((c) => c.homeroom_teacher_id === getEntityId(me));
    }
    return [...list].sort((a, b) => a.name.localeCompare(b.name, undefined, { numeric: true }));
  }, [classList, role, currentUsername, teacherList, teachersQuery.isLoading]);

  const effectiveSelectedClass = useMemo(() => {
    if (selectedClass) return selectedClass;
    if (!paramClassId || dismissedClassParam === paramClassId) return null;
    return classesToShow.find((c) => String(getEntityId(c)) === paramClassId) ?? null;
  }, [selectedClass, paramClassId, dismissedClassParam, classesToShow]);

  // If a class is selected, show the workspace! Semester tabs inside the
  // workspace switch the active term without leaving the grading grid.
  if (effectiveSelectedClass) {
    const currentSem = semsForYear.find((s) => String(getEntityId(s)) === String(effectiveSem)) ?? activeSemObj;
    const ayObj = academicYearList.find((y) => String(getEntityId(y)) === String(effectiveAY));
    return (
      <GradeWorkspace
        cls={effectiveSelectedClass}
        semesterId={effectiveSem}
        semesterNo={currentSem?.order_no || 1}
        academicYear={ayObj?.year || ""}
        isYearActive={Boolean(ayObj?.is_active)}
        semesters={semsForYear}
        onSemesterChange={setActiveSem}
        onBack={() => {
          setSelectedClass(null);
          if (paramClassId) setDismissedClassParam(paramClassId);
        }}
        initialTab={paramTab}
        focusStudentId={paramStudentId || undefined}
      />
    );
  }

  return (
    <div className="space-y-5">
      <div className="flex flex-col gap-4 md:flex-row md:items-end md:justify-between">
        <div>
          <h1 className="text-xl sm:text-2xl font-bold tracking-tight text-slate-900">Jadwal &amp; Ruang Penilaian</h1>
          <p className="mt-1 text-sm text-slate-600">Kelola penilaian perkembangan siswa di kelas Anda. Semester dapat dipilih di dalam ruang penilaian.</p>
        </div>

        <div className="flex flex-col gap-3 sm:flex-row">
          <FilterableSelect
            label="Tahun Ajaran"
            placeholder="Pilih Tahun Ajaran"
            className="min-w-[190px]"
            value={effectiveAY}
            onChange={(value) => { setActiveAY(value); setActiveSem(""); }}
            options={academicYearList.map((x) => ({ value: getEntityId(x), label: x.year }))}
          />
        </div>
      </div>

      <div className="space-y-3 md:hidden">
        {(classesQuery.isLoading || teachersQuery.isLoading || studentsQuery.isLoading) ? (
          <div className="rounded-2xl bg-white p-6 text-center text-sm text-slate-500 ring-1 ring-slate-100">Memuat kelas...</div>
        ) : classesToShow.length === 0 ? (
          <div className="rounded-2xl bg-white p-6 text-center ring-1 ring-slate-100">
            <div className="text-sm font-bold text-slate-800">Belum ada kelas</div>
            <div className="mt-1 text-xs text-slate-500">Pastikan data kelas tersedia untuk tahun ajaran yang dipilih.</div>
          </div>
        ) : classesToShow.map((c) => {
          const t = teacherList.find((tt) => getEntityId(tt) === c.homeroom_teacher_id);
          const numStudents = studentList.filter((s) => s.class_id === getEntityId(c)).length;
          return (
            <div key={getEntityId(c)} className="rounded-2xl bg-white p-4 shadow-xs ring-1 ring-slate-100">
              <div className="flex items-center gap-3">
                <div className="flex size-10 shrink-0 items-center justify-center rounded-xl bg-indigo-50 text-indigo-600 ring-1 ring-indigo-100">
                  <GraduationCap className="size-5" />
                </div>
                <div className="min-w-0 flex-1">
                  <div className="truncate text-[15px] font-bold text-slate-900">{c.name}</div>
                  <div className="text-xs font-medium text-slate-500">{c.level}</div>
                </div>
                <div className="inline-flex shrink-0 items-center gap-1.5 rounded-full bg-emerald-50 px-2.5 py-0.5 text-xs font-bold text-emerald-800 ring-1 ring-[#FDBA74]/60">
                  <Users className="size-3.5 text-emerald-600" /> {numStudents} Siswa
                </div>
              </div>
              <div className="mt-3 text-sm text-slate-600">Wali Kelas: <span className="font-medium text-slate-800">{t ? teacherDisplayName(t) : "-"}</span></div>
              <button
                onClick={() => setSelectedClass(c)}
                disabled={classesQuery.isPending || studentsQuery.isPending}
                className="mt-3 inline-flex min-h-[44px] w-full items-center justify-center gap-2 rounded-xl bg-[#C2410C] px-4 py-2 text-sm font-semibold text-white shadow-xs transition duration-150 hover:bg-[#9A3412] disabled:cursor-not-allowed disabled:opacity-50"
              >
                Buka Penilaian <LayoutGrid className="size-4" />
              </button>
            </div>
          );
        })}
      </div>

      <div className="hidden md:block">
      <DataTable
        rows={classesToShow}
        total={classesToShow.length}
        offset={0} limit={classesToShow.length || 1}
        onOffsetChange={() => { }} onLimitChange={() => { }}
        isLoading={classesQuery.isLoading || teachersQuery.isLoading || studentsQuery.isLoading}
        emptyTitle="Belum ada kelas"
        emptyDescription="Pastikan data kelas tersedia untuk tahun ajaran yang dipilih."
        rowKey={(row) => getEntityId(row)}
        columns={[
          { key: "no", header: "No", render: (_r, idx) => <span className="text-sm font-semibold text-slate-700">{idx + 1}</span> },
          {
            key: "kelas", header: "Kelas & Tingkat", render: (c) => (
              <div className="flex items-center gap-3 py-0.5">
                <div className="flex size-10 shrink-0 items-center justify-center rounded-xl bg-indigo-50 text-indigo-600 ring-1 ring-indigo-100">
                  <GraduationCap className="size-5" />
                </div>
                <div>
                  <div className="text-[15px] font-bold text-slate-900">{c.name}</div>
                  <div className="text-xs font-medium text-slate-500">{c.level}</div>
                </div>
              </div>
            )
          },
          {
            key: "wali", header: "Wali Kelas", render: (c) => {
              const t = teacherList.find((t) => getEntityId(t) === c.homeroom_teacher_id);
              return <span className="text-sm font-medium text-slate-800">{t ? teacherDisplayName(t) : "-"}</span>;
            }
          },
          {
            key: "enroll", header: "Total Siswa", render: (c) => {
              const numStudents = studentList.filter(s => s.class_id === getEntityId(c)).length;
              return <div className="inline-flex items-center gap-1.5 rounded-full bg-emerald-50 px-2.5 py-0.5 text-xs font-bold text-emerald-800 ring-1 ring-[#FDBA74]/60"><Users className="size-3.5 text-emerald-600" /> {numStudents} Siswa</div>;
            }
          },
          {
            key: "aksi", header: "Aksi", className: "text-right", render: (c) => (
              <div className="flex justify-end">
                <button onClick={() => setSelectedClass(c)} disabled={classesQuery.isPending || studentsQuery.isPending} className="inline-flex min-h-[38px] items-center gap-2 rounded-xl bg-[#C2410C] px-4 py-2 text-sm font-semibold text-white shadow-xs transition duration-150 hover:bg-[#9A3412] disabled:opacity-50 disabled:cursor-not-allowed">
                  Buka Penilaian <LayoutGrid className="size-4" />
                </button>
              </div>
            )
          }
        ]} />
      </div>

    </div>
  );
}

const BADGE_PALETTES = [
  "border-rose-200 bg-rose-50 text-rose-800",
  "border-amber-200 bg-amber-50 text-amber-800",
  "border-sky-200 bg-sky-50 text-sky-800",
  "border-emerald-200 bg-emerald-50 text-emerald-800",
  "border-indigo-200 bg-indigo-50 text-indigo-800",
  "border-violet-200 bg-violet-50 text-violet-800",
  "border-teal-200 bg-teal-50 text-teal-800",
];

function getOptionLegendBadgeStyle(option: string, index: number, total: number): string {
  const val = option.trim().toUpperCase();
  if (val.startsWith("BB") || val.startsWith("PERLU")) return BADGE_PALETTES[0];
  if (val.startsWith("MB") || val.startsWith("CUKUP")) return BADGE_PALETTES[1];
  if (val.startsWith("BSH") || val === "BAIK") return BADGE_PALETTES[2];
  if (val.startsWith("BSB") || val.startsWith("MAMPU") || val.startsWith("SANGAT")) return BADGE_PALETTES[3];
  if (total === 2) return index === 0 ? BADGE_PALETTES[0] : BADGE_PALETTES[3];
  if (total === 3) return [BADGE_PALETTES[1], BADGE_PALETTES[2], BADGE_PALETTES[3]][index] ?? BADGE_PALETTES[index % BADGE_PALETTES.length];
  return BADGE_PALETTES[index % BADGE_PALETTES.length];
}

function getKurmerBadgeStyle(score: unknown): string {
  const val = String(score ?? "").trim().toUpperCase();
  if (val.startsWith("BB") || val.startsWith("PERLU")) return "border-rose-200 bg-rose-50 text-rose-900 focus:border-rose-500";
  if (val.startsWith("MB") || val.startsWith("CUKUP")) return "border-amber-200 bg-amber-50 text-amber-900 focus:border-amber-500";
  if (val.startsWith("BSH") || val === "BAIK") return "border-sky-200 bg-sky-50 text-sky-900 focus:border-sky-500";
  if (val.startsWith("BSB") || val.startsWith("MAMPU") || val.startsWith("SANGAT")) return "border-emerald-200 bg-emerald-50 text-emerald-900 focus:border-[#C2410C]";
  return "border-[#E7DFD3] bg-white text-slate-900 focus:border-[#C2410C]";
}

function GradeWorkspace({ cls, semesterId, semesterNo, academicYear, isYearActive, semesters, onSemesterChange, onBack, initialTab, focusStudentId }: { cls: ClassItem; semesterId: EntityId; semesterNo: number; academicYear: string; isYearActive: boolean; semesters: SemesterItem[]; onSemesterChange: (semesterId: EntityId) => void; onBack: () => void; initialTab?: WorkspaceTab | null; focusStudentId?: string }) {
  const { selectedSchoolId, isSdSmpSma } = useSchool();
  const queryClient = useQueryClient();
  const { showToast } = useToast();

  const [activeGroup, setActiveGroup] = useState<EntityId | null>(null);
  const [activeSubject, setActiveSubject] = useState<EntityId | null>(null);
  const [expandedRows, setExpandedRows] = useState<Set<EntityId>>(new Set());
  const sanitizeTabForJenjang = (tab?: WorkspaceTab | null): WorkspaceTab => {
    if (!tab) return "grades";
    if (isSdSmpSma && (tab === "health" || tab === "evidence")) return "grades";
    return tab;
  };
  const [activeView, setActiveView] = useState<WorkspaceTab>(() => sanitizeTabForJenjang(initialTab));
  const appliedInitialTabRef = useRef<WorkspaceTab | null>(initialTab ?? null);
  const scrolledStudentRef = useRef<string>("");
  const [savingNotes, setSavingNotes] = useState<Set<EntityId>>(new Set());
  const [savingReflections, setSavingReflections] = useState<Set<EntityId>>(new Set());
  const [noteErrors, setNoteErrors] = useState<Record<string, string | null>>({});
  const [reflectionErrors, setReflectionErrors] = useState<Record<string, string | null>>({});
  const [leftPanelOpen, setLeftPanelOpen] = useState(true);

  useEffect(() => {
    if (initialTab && appliedInitialTabRef.current !== initialTab) {
      setActiveView(sanitizeTabForJenjang(initialTab));
      appliedInitialTabRef.current = initialTab;
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [initialTab, isSdSmpSma]);

  useEffect(() => {
    if (isSdSmpSma && (activeView === "health" || activeView === "evidence")) {
      setActiveView("grades");
    }
  }, [isSdSmpSma, activeView]);

  const toggleRow = (id: EntityId) => {
    setExpandedRows(prev => {
      const next = new Set(prev);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });
  };

  const clsId = getEntityId(cls);
  const isTermReady = Boolean(clsId && academicYear && semesterNo > 0);
  // Arsip tahun ajaran non-aktif: seluruh entri penilaian bersifat read-only.
  const isReadOnly = !isYearActive;
  const claims = auth.getClaims();
  const role = claims?.role;
  const currentUsername = claims?.username;
  const isSuperAdmin = role === "super_admin";
  const effectiveSchoolId = cls.school_id || selectedSchoolId;
  const schoolParam = effectiveSchoolId ? `&school_id=${effectiveSchoolId}` : "";

  // Queries
  const enrollmentsQuery = useQuery({
    queryKey: ["enrollments", clsId, semesterNo, academicYear, effectiveSchoolId],
    enabled: isTermReady,
    queryFn: async () => (await api.get<ListResponse<Enrollment>>(`/enrollments?offset=0&limit=500&class_id=${clsId}&semester=${semesterNo}&academic_year=${academicYear}&is_active=true`)).data,
  });
  const studentsQuery = useQuery({
    queryKey: ["students-lookup", selectedSchoolId, role ?? "", currentUsername ?? ""],
    queryFn: async () => (await api.get<ListResponse<Student>>(`/students?offset=0&limit=1000&fields=summary${selectedSchoolId ? `&school_id=${selectedSchoolId}` : ""}`)).data,
  });
  const groupsQuery = useQuery({ queryKey: ["assessment-groups", clsId, effectiveSchoolId, currentUsername ?? ""], queryFn: async () => (await api.get<ListResponse<AssessmentGroup>>(`/classes/${clsId}/assessment-groups?offset=0&limit=100`)).data });

  const assessmentTypesQuery = useQuery({
    queryKey: ["grades", "assessment-types", effectiveSchoolId],
    queryFn: async () => (await api.get<{ data: AssessmentType[] }>(`/assessment-types${effectiveSchoolId ? `?school_id=${effectiveSchoolId}` : ""}`)).data
  });

  // Scope grades query to the active class + term to avoid loading school-wide records.
  const gradeQueryKey = useMemo(() => ["grades-workspace", clsId, semesterNo, academicYear, effectiveSchoolId] as const, [clsId, semesterNo, academicYear, effectiveSchoolId]);

  const gradesQuery = useQuery({
    queryKey: gradeQueryKey,
    enabled: isTermReady && activeView === "grades",
    queryFn: async () => (await api.get<ListResponse<GradeItem>>(`/grades?offset=0&limit=5000&class_id=${clsId}&semester=${semesterNo}&academic_year=${encodeURIComponent(academicYear)}${schoolParam}`)).data
  });

  const completenessQuery = useQuery({
    queryKey: ["grade-completeness", clsId, semesterNo, academicYear, effectiveSchoolId],
    enabled: isTermReady,
    queryFn: async () => (await api.get<{ data: { student_id: EntityId; required: number; completed: number; missing: number; is_complete: boolean }[]; required_indicators: number }>(`/grades/completeness?class_id=${clsId}&semester=${semesterNo}&academic_year=${encodeURIComponent(academicYear)}`)).data,
  });

  const attendancesQuery = useQuery({
    queryKey: ["attendances-workspace", semesterNo, academicYear, effectiveSchoolId],
    enabled: isTermReady && activeView === "notes",
    queryFn: async () => (await api.get<ListResponse<AttendanceItem>>(`/attendances?offset=0&limit=500&semester=${semesterNo}&academic_year=${encodeURIComponent(academicYear)}${schoolParam}`)).data
  });

  const reportNotesQuery = useQuery({
    queryKey: ["report-notes-workspace", semesterNo, academicYear, effectiveSchoolId],
    enabled: isTermReady && activeView === "notes",
    queryFn: async () => (await api.get<ListResponse<ReportNoteItem>>(`/report-notes?offset=0&limit=500&semester=${semesterNo}&academic_year=${encodeURIComponent(academicYear)}${schoolParam}`)).data
  });

  const parentReflectionsQuery = useQuery({
    queryKey: ["parent-reflections-workspace", semesterNo, academicYear, effectiveSchoolId],
    enabled: isTermReady && activeView === "notes",
    queryFn: async () => (await api.get<ListResponse<ParentReflectionItem>>(`/parent-reflections?offset=0&limit=500&semester=${semesterNo}&academic_year=${encodeURIComponent(academicYear)}${schoolParam}`)).data
  });

  const studentList = useMemo(() => extractList<Student>(studentsQuery.data), [studentsQuery.data]);
  const gradeList = useMemo(() => extractList<GradeItem>(gradesQuery.data), [gradesQuery.data]);
  const attendanceList = useMemo(() => extractList<AttendanceItem>(attendancesQuery.data), [attendancesQuery.data]);
  const reportNoteList = useMemo(() => extractList<ReportNoteItem>(reportNotesQuery.data), [reportNotesQuery.data]);
  const parentReflectionList = useMemo(() => extractList<ParentReflectionItem>(parentReflectionsQuery.data), [parentReflectionsQuery.data]);
  const assessmentTypeList = useMemo(() => extractList<AssessmentType>(assessmentTypesQuery.data), [assessmentTypesQuery.data]);
  const completenessList = useMemo(() => extractList<{ student_id: EntityId; required: number; completed: number; missing: number; is_complete: boolean }>(completenessQuery.data), [completenessQuery.data]);

  const attendanceMutation = useMutation({
    mutationFn: (payload: Partial<AttendanceItem>) => api.put(`/attendances`, payload),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ["attendances-workspace", semesterNo, academicYear] }),
  });

  const reportNoteMutation = useMutation({
    mutationFn: (payload: Partial<ReportNoteItem>) => api.put(`/report-notes`, payload),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ["report-notes-workspace", semesterNo, academicYear] }),
  });

  const parentReflectionMutation = useMutation({
    mutationFn: (payload: Partial<ParentReflectionItem>) => api.put(`/parent-reflections`, payload),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ["parent-reflections-workspace", semesterNo, academicYear] }),
  });

  const confirmParentReflectionMutation = useMutation({
    mutationFn: (id: EntityId) => api.post(`/parent-reflections/${id}/confirm`),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ["parent-reflections-workspace", semesterNo, academicYear] }),
  });

  const handleAttendanceSave = (studentId: EntityId, enrollmentId: EntityId, field: keyof AttendanceItem, value: number) => {
    if (isReadOnly) return;
    const existing = attendanceList.find(a => a.student_id === studentId);
    attendanceMutation.mutate(auth.stripSchoolId({
      student_id: studentId,
      school_id: cls.school_id,
      enrollment_id: existing?.enrollment_id ?? enrollmentId.toString(),
      semester: semesterNo,
      academic_year: academicYear,
      sick_days: existing?.sick_days ?? 0,
      permission_days: existing?.permission_days ?? 0,
      absent_days: existing?.absent_days ?? 0,
      present_days: existing?.present_days ?? 0,
      [field]: value,
    }));
  };

  const handleNoteSave = async (studentId: EntityId, enrollmentId: EntityId, comment: string) => {
    if (isReadOnly) return;
    setSavingNotes(prev => new Set(prev).add(studentId));
    try {
      const existing = reportNoteList.find(n => n.student_id === studentId);
      await reportNoteMutation.mutateAsync(auth.stripSchoolId({
        student_id: studentId,
        school_id: cls.school_id,
        enrollment_id: existing?.enrollment_id ?? enrollmentId.toString(),
        semester: semesterNo,
        academic_year: academicYear,
        homeroom_comment: comment,
      }));
      setNoteErrors(prev => ({ ...prev, [studentId]: null }));
      showToast("Catatan tersimpan", "success");
    } catch (error: unknown) {
      const message = getErrorMessage(error, "Gagal menyimpan catatan");
      setNoteErrors(prev => ({ ...prev, [studentId]: message }));
      showToast(message, "error");
    }
    finally { setSavingNotes(prev => { const n = new Set(prev); n.delete(studentId); return n; }); }
  };

  const handleParentReflectionSave = async (studentId: EntityId, enrollmentId: EntityId, reflection: string) => {
    if (isReadOnly) return;
    setSavingReflections(prev => new Set(prev).add(studentId));
    try {
      const existing = parentReflectionList.find(item => item.student_id === studentId);
      await parentReflectionMutation.mutateAsync(auth.stripSchoolId({
        student_id: studentId,
        school_id: cls.school_id,
        enrollment_id: existing?.enrollment_id ?? enrollmentId.toString(),
        semester: semesterNo,
        academic_year: academicYear,
        parent_reflection: reflection,
      }));
      setReflectionErrors(prev => ({ ...prev, [studentId]: null }));
      showToast("Refleksi orang tua tersimpan", "success");
    } catch (error: unknown) {
      const message = getErrorMessage(error, "Gagal menyimpan refleksi orang tua");
      setReflectionErrors(prev => ({ ...prev, [studentId]: message }));
      showToast(message, "error");
    }
    finally { setSavingReflections(prev => { const n = new Set(prev); n.delete(studentId); return n; }); }
  };

  const handleParentReflectionConfirm = async (studentId: EntityId, reflectionId?: EntityId) => {
    if (isReadOnly) return;
    if (!reflectionId) {
      showToast("Simpan refleksi sebelum konfirmasi", "error");
      return;
    }
    setSavingReflections(prev => new Set(prev).add(studentId));
    try {
      await confirmParentReflectionMutation.mutateAsync(reflectionId);
      showToast("Refleksi orang tua dikonfirmasi", "success");
    } catch (error: unknown) {
      const message = getErrorMessage(error, "Gagal mengonfirmasi refleksi orang tua");
      setReflectionErrors(prev => ({ ...prev, [studentId]: message }));
      showToast(message, "error");
    }
    finally { setSavingReflections(prev => { const n = new Set(prev); n.delete(studentId); return n; }); }
  };

  // Generate Nilai Mutation
  const generateMutation = useMutation({
    mutationFn: () => {
      if (isReadOnly) throw new Error("Tahun ajaran arsip bersifat read-only");
      return api.post("/grades/generate", auth.stripSchoolId({ school_id: cls.school_id, class_id: clsId.toString(), semester_id: semesterId.toString() }));
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["grades-workspace", clsId, semesterNo, academicYear] });
      queryClient.invalidateQueries({ queryKey: ["grade-completeness", clsId, semesterNo, academicYear] });
      queryClient.invalidateQueries({ queryKey: ["enrollments", clsId, semesterNo, academicYear] });
      showToast("Berhasil generate list penilaian", "success");
    },
    onError: () => showToast("Gagal generate penilaian", "error"),
  });

  // Autosave per sel: optimistik, debounce, retry, dan rollback hanya sel yang gagal.
  const saveGradeCell = useCallback(async (args: GradeSaveArgs) => {
    if (isReadOnly) return;
    if (args.gradeId) await api.put(`/grades/${args.gradeId}`, args.payload);
    else await api.post("/grades", args.payload);
    queryClient.invalidateQueries({ queryKey: ["grade-completeness", clsId, semesterNo, academicYear] });
  }, [queryClient, clsId, semesterNo, academicYear, isReadOnly]);

  const applyGradeOptimistic = useCallback((args: GradeSaveArgs) => {
    const studentId = String(args.payload.student_id ?? "");
    const bookId = String(args.payload.book_id ?? "");
    const score = args.payload.final_score as unknown as number;
    queryClient.setQueryData<ListResponse<GradeItem>>([...gradeQueryKey], (old) => {
      const list = extractList<GradeItem>(old);
      if (!old || !Array.isArray(list)) return old;
      const exists = list.some((g) => g.student_id === studentId && g.book_id === bookId);
      if (exists) {
        return {
          ...old,
          data: list.map((g) => g.student_id === studentId && g.book_id === bookId ? { ...g, final_score: score } : g),
        };
      }
      return { ...old, data: [...list, { ...args.payload, final_score: score } as GradeItem] };
    });
  }, [queryClient, gradeQueryKey]);

  const rollbackGradeCell = useCallback((args: GradeSaveArgs) => {
    const studentId = String(args.payload.student_id ?? "");
    const bookId = String(args.payload.book_id ?? "");
    queryClient.setQueryData<ListResponse<GradeItem>>([...gradeQueryKey], (old) => {
      const list = extractList<GradeItem>(old);
      if (!old || !Array.isArray(list)) return old;
      if (args.previous) {
        const previous = args.previous as unknown as GradeItem;
        return { ...old, data: list.map((g) => g.student_id === studentId && g.book_id === bookId ? previous : g) };
      }
      return { ...old, data: list.filter((g) => !(g.student_id === studentId && g.book_id === bookId)) };
    });
  }, [queryClient, gradeQueryKey]);

  const gradeAutosave = useCellAutosave<GradeSaveArgs>({
    save: saveGradeCell,
    applyOptimistic: applyGradeOptimistic,
    rollback: rollbackGradeCell,
    onError: (_args, message, locked) => showToast(message, locked ? "warning" : "error"),
    debounceMs: 350,
  });
  const handleGradeKeyDown = useGradeGridNavigation();

  // Sync / Enroll missing students mutation
  const syncEnrollmentMutation = useMutation({
    mutationFn: async ({ toAdd, toRemove }: { toAdd: Student[], toRemove: { enrollment: Enrollment }[] }) => {
      if (isReadOnly) throw new Error("Tahun ajaran arsip bersifat read-only");
      for (const s of toAdd) {
        await api.post("/enrollments", auth.stripSchoolId({
          school_id: cls.school_id,
          student_id: getEntityId(s),
          class_id: clsId,
          academic_year: academicYear,
          semester: semesterNo
        }));
      }
      for (const req of toRemove) {
        await api.put(`/enrollments/${getEntityId(req.enrollment)}/close`);
      }
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["enrollments", clsId, semesterNo, academicYear] });
      showToast("Berhasil update daftar siswa", "success");
    },
    onError: () => showToast("Gagal update enrollment siswa", "error"),
  });

  const studentsInClass = useMemo(() => {
    const roster = extractList<Enrollment>(enrollmentsQuery.data);
    return roster.map(e => ({
      enrollment: e,
      student: studentList.find(s => getEntityId(s) === e.student_id)
    })).filter((x): x is { enrollment: Enrollment; student: Student } => Boolean(x.student));
  }, [enrollmentsQuery.data, studentList]);

  const narrativesQuery = useQuery({
    queryKey: ["development-narratives", clsId, semesterNo, academicYear, effectiveSchoolId],
    queryFn: async () => {
      const res = await api.get<{
        data: NarrativeItem[];
        active_elements?: ActiveNarrativeElement[];
        default_narratives?: DefaultNarrativesMap;
      }>("/development-narratives", {
        params: {
          class_id: clsId,
          semester: semesterNo,
          academic_year: academicYear,
          ...(isSuperAdmin && effectiveSchoolId ? { school_id: effectiveSchoolId } : {}),
        },
      });
      return {
        items: extractList<NarrativeItem>(res.data),
        activeElements: Array.isArray(res.data?.active_elements) ? res.data.active_elements : [],
        defaultNarratives:
          res.data?.default_narratives && typeof res.data.default_narratives === "object"
            ? res.data.default_narratives
            : {},
      };
    },
    enabled: isTermReady && activeView === "narratives",
  });

  const invalidateNarrativeQueries = useCallback(() => {
    queryClient.invalidateQueries({ queryKey: ["development-narratives"] });
    queryClient.invalidateQueries({ queryKey: ["dashboard"] });
    queryClient.invalidateQueries({ queryKey: ["reports"] });
    queryClient.invalidateQueries({ queryKey: ["reports-summary"] });
    queryClient.invalidateQueries({ queryKey: ["reports-checklist"] });
  }, [queryClient]);

  const generateNarrativeMutation = useMutation({
    mutationFn: (args: { row: { enrollment: Enrollment; student?: Student }; use_ai?: boolean; teacher_notes?: string; tone?: string }) =>
      api.post(
        "/development-narratives/generate",
        auth.stripSchoolId({
          school_id: cls.school_id,
          student_id: args.row.enrollment.student_id,
          enrollment_id: getEntityId(args.row.enrollment),
          semester: semesterNo,
          academic_year: academicYear,
          use_ai: args.use_ai,
          teacher_notes: args.teacher_notes,
          tone: args.tone,
        })
      ),
    onSuccess: () => {
      invalidateNarrativeQueries();
      showToast("Narasi berhasil dibuat", "success");
    },
    onError: (err) => showToast(getErrorMessage(err, "Gagal membuat narasi"), "error"),
  });

  const updateNarrativeMutation = useMutation({
    mutationFn: ({ id, finalText, reset }: { id: EntityId; finalText: string; reset?: boolean }) =>
      api.put<{ data: NarrativeItem }>(
        `/development-narratives/${id}`,
        auth.stripSchoolId({ school_id: cls.school_id, final_text: finalText, ...(reset ? { reset_to_default: true } : {}) })
      ),
    onSuccess: (_data, variables) => {
      invalidateNarrativeQueries();
      showToast(variables.reset || !variables.finalText.trim() ? "Narasi dikembalikan ke default" : "Narasi tersimpan", "success");
    },
    onError: (err) => showToast(getErrorMessage(err, "Gagal menyimpan narasi"), "error"),
  });

  const saveManualNarrativeMutation = useMutation({
    mutationFn: (args: { studentId: EntityId; enrollmentId: EntityId; bookId: EntityId; finalText: string }) =>
      api.put<{ data: NarrativeItem }>(
        "/development-narratives/manual",
        auth.stripSchoolId({
          school_id: cls.school_id,
          student_id: args.studentId,
          enrollment_id: args.enrollmentId,
          book_id: args.bookId,
          academic_year: academicYear,
          semester: semesterNo,
          final_text: args.finalText,
        })
      ),
    onSuccess: () => {
      invalidateNarrativeQueries();
      showToast("Narasi tersimpan", "success");
    },
    onError: (err) => showToast(getErrorMessage(err, "Gagal menyimpan narasi"), "error"),
  });

  const evidencesQuery = useQuery({
    queryKey: ["student-evidences", clsId, semesterNo, academicYear, effectiveSchoolId],
    queryFn: async () => {
      const res = await api.get<{ data: EvidenceItem[] }>("/student-evidences", {
        params: {
          class_id: clsId,
          semester: semesterNo,
          academic_year: academicYear,
          ...(isSuperAdmin && effectiveSchoolId ? { school_id: effectiveSchoolId } : {}),
        },
      });
      return extractList<EvidenceItem>(res.data);
    },
    enabled: isTermReady && activeView === "evidence",
  });

  const healthQuery = useQuery({
    queryKey: ["student-health", clsId, semesterNo, academicYear, effectiveSchoolId],
    enabled: isTermReady && activeView === "health",
    queryFn: async () => extractList<HealthItem>((await api.get<{ data: HealthItem[] }>(`/student-health?class_id=${clsId}&semester=${semesterNo}&academic_year=${encodeURIComponent(academicYear)}${cls.school_id ? `&school_id=${cls.school_id}` : ""}`)).data),
  });

  const setupPAIMutation = useMutation({
    mutationFn: () => api.post("/pai/setup", auth.stripSchoolId({ school_id: cls.school_id, class_id: clsId })),
    onSuccess: () => { queryClient.invalidateQueries({ queryKey: ["assessment-groups", clsId] }); showToast("Struktur PAI dari workbook berhasil disiapkan", "success"); },
    onError: () => showToast("Gagal menyiapkan struktur PAI", "error"),
  });

  const setupPPRAMutation = useMutation({
    mutationFn: () => api.post("/ppra/setup", auth.stripSchoolId({ school_id: cls.school_id, class_id: clsId })),
    onSuccess: () => { queryClient.invalidateQueries({ queryKey: ["assessment-groups", clsId] }); showToast("Struktur PPRA berhasil disiapkan", "success"); },
    onError: () => showToast("Gagal menyiapkan struktur PPRA", "error"),
  });

  const setupKokurikulerMutation = useMutation({
    mutationFn: () => api.post("/kokurikuler/setup", auth.stripSchoolId({ school_id: cls.school_id, class_id: clsId })),
    onSuccess: () => { queryClient.invalidateQueries({ queryKey: ["assessment-groups", clsId] }); showToast("Penilaian Kokurikuler dan 7 KAIH berhasil disiapkan", "success"); },
    onError: () => showToast("Terapkan template Kurmer Pondasi ke kelas sebelum menyiapkan Kokurikuler", "error"),
  });

  const setupMulokMutation = useMutation({
    mutationFn: () => api.post("/mulok/setup", auth.stripSchoolId({ school_id: cls.school_id, class_id: clsId })),
    onSuccess: () => { queryClient.invalidateQueries({ queryKey: ["assessment-groups", clsId] }); showToast("Struktur Muatan Lokal berhasil disiapkan", "success"); },
    onError: () => showToast("Gagal menyiapkan struktur Muatan Lokal", "error"),
  });

  const setupExtracurricularMutation = useMutation({
    mutationFn: () => api.post("/extracurricular/setup", auth.stripSchoolId({ school_id: cls.school_id, class_id: clsId })),
    onSuccess: () => { queryClient.invalidateQueries({ queryKey: ["assessment-groups", clsId] }); showToast("Struktur Ekstrakurikuler berhasil disiapkan", "success"); },
    onError: () => showToast("Gagal menyiapkan struktur Ekstrakurikuler", "error"),
  });

  // Find missing students
  const missingStudents = useMemo(() => {
    const enrolledIds = studentsInClass.map(s => getEntityId(s.student));
    // Find students whose class is this one, but who are not in enrolledIds
    return studentList.filter(s => s.class_id === clsId && !enrolledIds.includes(getEntityId(s)));
  }, [studentList, studentsInClass, clsId]);

  // Find removed students
  const removedStudents = useMemo(() => {
    // Find students who are enrolled in this class visually but no longer belong to this class in master data
    return studentsInClass.filter(s => s.student?.class_id !== clsId);
  }, [studentsInClass, clsId]);

  const groups = useMemo(() => extractList<AssessmentGroup>(groupsQuery.data), [groupsQuery.data]);

  useEffect(() => {
    if (groups.length > 0 && !activeGroup) {
      setActiveGroup(getEntityId(groups[0]));
    }
  }, [groups, activeGroup]);

  const currentGroup = groups.find(g => getEntityId(g) === activeGroup);
  const subjects = useMemo(() => currentGroup?.subjects ?? [], [currentGroup?.subjects]);
  const parentSubjects = useMemo(() => {
    const assignedIds = new Set(subjects.map((s) => String(s.book_id)));
    return subjects
      .filter((s) => hasActiveAssignedRootContent(s, assignedIds, semesterNo))
      .sort((a, b) =>
        (a.book?.order_no ?? 0) - (b.book?.order_no ?? 0) ||
        (a.book?.title ?? "").localeCompare(b.book?.title ?? "")
      );
  }, [subjects, semesterNo]);
  const evidenceElements = useMemo(() => {
    const values = new Map<string, { id: EntityId; title: string }>();
    groups.forEach((group) => {
      const groupSubjects = group.subjects ?? [];
      const groupAssignedIds = new Set(groupSubjects.map((s) => String(s.book_id)));
      groupSubjects.forEach((subject) => {
        if (hasActiveAssignedRootContent(subject, groupAssignedIds, semesterNo)) {
          values.set(String(subject.book_id), { id: subject.book_id, title: subject.book?.title ?? "Tanpa Nama" });
        }
      });
    });
    return [...values.values()];
  }, [groups, semesterNo]);

  const fallbackNarrativeElements = useMemo<ActiveNarrativeElement[]>(() => {
    const byId = new Map<string, ActiveNarrativeElement>();
    groups.forEach((group) => {
      const groupSubjects = group.subjects ?? [];
      const assignedIds = new Set(groupSubjects.map((s) => String(s.book_id)));
      groupSubjects.forEach((subject) => {
        if (!hasActiveAssignedRootContent(subject, assignedIds, semesterNo)) return;
        const book = subject.book;
        if (!book) return;
        const leaves = book.children && book.children.length > 0
          ? collectExplicitAssignedLeaves(book.children, assignedIds, semesterNo)
          : [];
        const directType = book.assessment_type_id
          ? assessmentTypeList.find((t) => String(t.id) === String(book.assessment_type_id))
          : undefined;
        const leafTypes = leaves
          .map((leaf) => leaf.assessment_type_id ? assessmentTypeList.find((t) => String(t.id) === String(leaf.assessment_type_id)) : undefined)
          .filter((t): t is AssessmentType => Boolean(t));
        const isTable = directType
          ? (directType.report_layout === "matrix_checklist" || directType.report_layout === "numeric_table")
          : (leafTypes.length > 0 && leafTypes.every((t) => t.report_layout === "matrix_checklist" || t.report_layout === "numeric_table"));
        if (isTable) return;
        const cat = (book.category ?? "").trim();
        const isNarrativeLayout = directType?.report_layout === "narrative_evidence"
          || leafTypes.some((t) => t.report_layout === "narrative_evidence");
        if (cat && cat !== "foundation_element" && cat !== "graduate_profile" && !isNarrativeLayout) {
          return;
        }
        const key = String(subject.book_id);
        if (!byId.has(key)) {
          byId.set(key, {
            book_id: subject.book_id,
            title: book.title ?? "Elemen",
            category: book.category,
            order_no: book.order_no ?? 0,
          });
        }
      });
    });
    return [...byId.values()].sort(
      (a, b) => (a.order_no ?? 0) - (b.order_no ?? 0) || a.title.localeCompare(b.title)
    );
  }, [groups, assessmentTypeList, semesterNo]);

  const activeNarrativeElements = useMemo(() => {
    const fromServer = narrativesQuery.data?.activeElements ?? [];
    return fromServer.length > 0 ? fromServer : fallbackNarrativeElements;
  }, [narrativesQuery.data?.activeElements, fallbackNarrativeElements]);

  useEffect(() => {
    if (parentSubjects.length > 0 && (!activeSubject || !parentSubjects.find(s => s.book_id === activeSubject))) {
      setActiveSubject(parentSubjects[0].book_id);
    } else if (parentSubjects.length === 0 && activeSubject !== null) {
      setActiveSubject(null);
    }
  }, [parentSubjects, activeSubject]);

  useEffect(() => {
    if (!focusStudentId) {
      setExpandedRows(new Set());
      return;
    }
    setExpandedRows(new Set([focusStudentId]));
  }, [activeSubject, focusStudentId]);

  useEffect(() => {
    if (!focusStudentId || studentsInClass.length === 0) return;
    const match = studentsInClass.some((r) => String(getEntityId(r.student!)) === focusStudentId || String(r.enrollment.student_id) === focusStudentId);
    if (!match) return;
    const scrollKey = `${activeView}:${focusStudentId}`;
    if (scrolledStudentRef.current === scrollKey) return;
    const timer = window.setTimeout(() => {
      const el = document.querySelector<HTMLElement>(`[data-student-id="${CSS.escape(focusStudentId)}"]`);
      if (el) {
        el.scrollIntoView({ behavior: "smooth", block: "center" });
        scrolledStudentRef.current = scrollKey;
      }
    }, 150);
    return () => window.clearTimeout(timer);
  }, [focusStudentId, activeView, studentsInClass, activeSubject, gradesQuery.isPending, healthQuery.isPending, evidencesQuery.isPending, narrativesQuery.isPending, attendancesQuery.isPending]);

  // Are grades generated?
  const hasGrades = useMemo(() => {
    if (gradeList.length === 0) return false;
    // Check if any grade exists for our students in this term
    const studentIds = studentsInClass.map(s => getEntityId(s.student));
    return gradeList.some(g => studentIds.includes(g.student_id));
  }, [gradeList, studentsInClass]);

  const handleScoreChange = (studentId: EntityId, enrollmentId: EntityId, bookId: EntityId, val: string) => {
    if (isReadOnly) return;
    const existing = gradeList.find(g => g.student_id === studentId && g.book_id === bookId);
    const payload = auth.stripSchoolId({
      school_id: cls.school_id,
      semester_id: semesterId,
      semester: semesterNo,
      academic_year: academicYear,
      book_id: bookId,
      student_id: studentId,
      enrollment_id: enrollmentId,
      final_score: val,
    }) as Record<string, unknown>;

    gradeAutosave.queue({
      key: `${studentId}:${bookId}`,
      payload,
      gradeId: existing?.id,
      previous: existing ? { ...existing } : undefined,
    });
  };

  const autosaveSummary = useMemo(() => {
    const values = Object.values(gradeAutosave.statuses) as AutosaveState[];
    return {
      saving: values.filter((s) => s === "saving").length,
      errors: values.filter((s) => s === "error" || s === "locked").length,
      saved: values.filter((s) => s === "saved").length,
    };
  }, [gradeAutosave.statuses]);

  return (
    <div className="flex flex-col rounded-2xl border border-[#E7DFD3] bg-white shadow-xs overflow-hidden">
      {/* Top Bar */}
      <header className="flex flex-wrap items-center justify-between gap-3 border-b border-slate-200 bg-slate-50/70 px-4 py-3 sm:px-6">
        <div className="flex items-center gap-3">
          <button
            onClick={onBack}
            title="Kembali ke Daftar Kelas"
            className="flex min-h-11 min-w-11 items-center justify-center rounded-xl border border-[#E7DFD3] bg-white text-slate-700 transition duration-150 hover:bg-slate-100"
          >
            <ChevronLeft className="size-4.5" />
          </button>
          <button
            type="button"
            onClick={() => setLeftPanelOpen((v) => !v)}
            title={leftPanelOpen ? "Sembunyikan Panel Kategori" : "Tampilkan Panel Kategori"}
            className="hidden lg:inline-flex min-h-11 min-w-11 items-center justify-center rounded-xl border border-[#E7DFD3] bg-white text-slate-600 transition duration-150 hover:border-indigo-200 hover:text-indigo-600"
          >
            {leftPanelOpen ? <PanelLeftClose className="size-4" /> : <PanelLeftOpen className="size-4" />}
          </button>
          <div className="hidden lg:block h-6 w-px bg-slate-200" />
          <div>
            <h1 className="text-base sm:text-lg font-bold text-slate-900 leading-tight">{cls.name}</h1>
            <p className="text-xs font-semibold text-slate-500 uppercase tracking-wide">
              {academicYear} • Semester {semesterNo}
            </p>
          </div>
        </div>
        <div className="flex items-center gap-2.5 text-xs font-semibold text-slate-700">
          <div className="rounded-full border border-amber-200 bg-amber-50 px-3 py-1 text-amber-800">
            {completenessList.filter((item) => item.is_complete).length}/{completenessList.length} Lengkap
          </div>
          <div className="flex items-center gap-1.5 rounded-full border border-[#E7DFD3] bg-white px-3 py-1 shadow-2xs">
            <Users className="size-3.5 text-indigo-600" />
            {studentsInClass.length} Siswa
          </div>
        </div>
      </header>

      {isReadOnly && (
        <div className="border-b border-amber-200/70 bg-white px-4 pt-4 sm:px-6">
          <div className="flex items-center gap-3 rounded-2xl border border-amber-200 bg-amber-50 p-4 text-amber-900 shadow-xs">
            <Lock className="size-5 shrink-0 text-amber-600" />
            <div>
              <h3 className="font-bold text-amber-950">Mode Baca Saja (Arsip)</h3>
              <p className="text-xs text-amber-800">
                Tahun ajaran {academicYear} berstatus tidak aktif. Penilaian bersifat arsip dan hanya dapat diubah pada tahun ajaran yang sedang aktif.
              </p>
            </div>
          </div>
        </div>
      )}

      {/* Semester folder tabs — switching term refreshes the grid and completeness instantly */}
      {semesters.length > 0 && (
        <div className="flex flex-wrap items-center gap-2 border-b border-[#E7DFD3] bg-white px-4 py-2.5 sm:px-6">
          <span className="mr-1 inline-flex items-center gap-1.5 text-[11px] font-bold uppercase tracking-wider text-slate-400">
            <Folder className="size-3.5" /> Semester
          </span>
          {semesters.map((s) => {
            const sid = getEntityId(s);
            const isActive = sid === semesterId;
            const termLabel = s.order_no === 1 ? "Ganjil" : s.order_no === 2 ? "Genap" : s.name;
            return (
              <button
                key={sid}
                type="button"
                aria-pressed={isActive}
                onClick={() => onSemesterChange(sid)}
                className={`inline-flex min-h-[36px] items-center gap-2 rounded-xl px-3.5 py-1.5 text-xs font-bold transition duration-150 ${
                  isActive
                    ? "bg-gradient-to-r from-indigo-600 to-emerald-600 text-white shadow-sm"
                    : "border border-slate-200 bg-slate-50 text-slate-600 hover:border-indigo-200 hover:bg-indigo-50 hover:text-indigo-700"
                }`}
              >
                {isActive ? <FolderOpen className="size-4" /> : <Folder className="size-4" />}
                Semester {s.order_no} ({termLabel})
              </button>
            );
          })}
        </div>
      )}

      {/* Top Menu Bar — all report components visible immediately without scrolling the sidebar */}
      <nav aria-label="Komponen Rapor" className="flex items-center gap-2 overflow-x-auto border-b border-slate-200 bg-slate-50/80 px-4 py-2.5 sm:flex-wrap sm:px-6">
        <span className="mr-1 inline-flex shrink-0 items-center gap-1.5 whitespace-nowrap text-[11px] font-bold uppercase tracking-wider text-slate-400">
          <LayoutGrid className="size-3.5" /> Menu Rapor
        </span>
        {([
          { key: "grades", label: isSdSmpSma ? "Nilai & Capaian Mapel" : "Nilai Capaian & Indikator", icon: <BookOpenIcon className="size-4 shrink-0" aria-hidden="true" />, activeClass: "bg-[#C2410C] text-white shadow-sm", idleClass: "border border-[#E7DFD3] bg-white text-slate-700 hover:border-indigo-200 hover:bg-indigo-50 hover:text-indigo-700" },
          { key: "notes", label: "Catatan & Absensi", icon: <ClipboardListIcon className="size-4 shrink-0" aria-hidden="true" />, activeClass: "bg-violet-600 text-white shadow-sm", idleClass: "border border-violet-200 bg-violet-50 text-violet-700 hover:bg-violet-100" },
          ...(!isSdSmpSma
            ? [
                { key: "health" as const, label: "Kesehatan Fisik", icon: <HeartPulse className="size-4 shrink-0" aria-hidden="true" />, activeClass: "bg-rose-600 text-white shadow-sm", idleClass: "border border-rose-200 bg-rose-50 text-rose-700 hover:bg-rose-100" },
                { key: "evidence" as const, label: "Foto Bukti Kegiatan", icon: <CameraIcon className="size-4 shrink-0" aria-hidden="true" />, activeClass: "bg-sky-600 text-white shadow-sm", idleClass: "border border-sky-200 bg-sky-50 text-sky-700 hover:bg-sky-100" },
              ]
            : []),
          { key: "narratives", label: isSdSmpSma ? "Deskripsi Capaian" : "Narasi Perkembangan", icon: <SparklesIcon className="size-4 shrink-0" aria-hidden="true" />, activeClass: "bg-[#C2410C] text-white shadow-sm", idleClass: "border border-emerald-200 bg-emerald-50 text-emerald-700 hover:bg-[#FFEDD5]" },
        ] as const).map((item) => {
          const isActive = activeView === item.key;
          return (
            <button
              key={item.key}
              type="button"
              aria-pressed={isActive}
              onClick={() => setActiveView(item.key)}
              className={`inline-flex min-h-[38px] shrink-0 items-center gap-2 whitespace-nowrap rounded-full px-3.5 py-2 text-xs font-bold transition duration-150 ${
                isActive ? item.activeClass : item.idleClass
              }`}
            >
              {item.icon}
              {item.label}
            </button>
          );
        })}
      </nav>

      {/* Mobile Subject Switcher Bar — replaces hidden sidebar below lg */}
      {activeView === "grades" && groups.length > 0 && (
        <div className="lg:hidden space-y-2 border-b border-[#E7DFD3] bg-white px-4 py-3 sm:px-6">
          {groups.length > 1 && (
            <select
              aria-label="Pilih Kelompok Penilaian"
              value={activeGroup ?? ""}
              onChange={(e) => { setActiveGroup(e.target.value); setActiveView("grades"); }}
              className="min-h-[40px] w-full rounded-xl border border-slate-200 bg-slate-50 px-3 py-2 text-xs font-bold uppercase tracking-wider text-slate-700 focus:border-indigo-300 focus:outline-none focus:ring-2 focus:ring-indigo-100"
            >
              {groups.map((g) => (
                <option key={getEntityId(g)} value={String(getEntityId(g))}>{g.name}</option>
              ))}
            </select>
          )}
          {parentSubjects.length > 0 && (
            <div role="tablist" aria-label="Elemen Penilaian" className="-mx-1 flex flex-nowrap gap-1.5 overflow-x-auto px-1 pb-1">
              {parentSubjects.map((s) => {
                const isActive = activeSubject === s.book_id;
                return (
                  <button
                    key={String(s.book_id)}
                    type="button"
                    role="tab"
                    aria-selected={isActive}
                    onClick={() => setActiveSubject(s.book_id)}
                    className={`inline-flex min-h-11 shrink-0 items-center gap-1.5 whitespace-nowrap rounded-full px-3.5 py-2 text-xs font-bold transition duration-150 ${
                      isActive
                        ? "bg-[#C2410C] text-white shadow-sm"
                        : "border border-[#E7DFD3] bg-white text-slate-700 hover:border-indigo-200 hover:bg-indigo-50"
                    }`}
                  >
                    <BookOpen className="size-3.5 shrink-0" />
                    {s.book?.title}
                  </button>
                );
              })}
            </div>
          )}
        </div>
      )}

      {/* Main Workspace Area */}
      <div className="flex min-h-[calc(100vh-12rem)] flex-col lg:flex-row">
        {/* Left Sidebar (Assessment Groups) */}
        {leftPanelOpen && (
          <aside className="hidden lg:flex w-full lg:w-72 shrink-0 border-b lg:border-b-0 lg:border-r border-slate-200 bg-slate-50/60 flex-col">
            <div className="p-3.5">
              {groups.length === 0 ? (
                <div className="mt-8 text-center text-sm text-slate-500">Belum ada Assessment Group. Atur kelompok pelajaran di detail kelas.</div>
              ) : (
                <div className="space-y-3.5">
                  {groups.map(g => {
                    const groupSubjects = g.subjects ?? [];
                    const groupAssignedIds = new Set(groupSubjects.map((s) => String(s.book_id)));
                    const groupParentSubjects = groupSubjects
                      .filter((s) => hasActiveAssignedRootContent(s, groupAssignedIds, semesterNo))
                      .sort((a, b) =>
                        (a.book?.order_no ?? 0) - (b.book?.order_no ?? 0) ||
                        (a.book?.title ?? "").localeCompare(b.book?.title ?? "")
                      );
                    return (
                      <div key={getEntityId(g)}>
                        <button onClick={() => { setActiveGroup(getEntityId(g)); setActiveView("grades"); }} className={`mb-1.5 flex min-h-[38px] w-full items-center justify-between rounded-xl px-3 py-2 text-xs font-bold uppercase tracking-wider transition duration-150 ${activeView === "grades" && activeGroup === getEntityId(g) ? "bg-[#C2410C] text-white shadow-xs" : "text-slate-600 hover:bg-slate-100"}`}>
                          {g.name}
                        </button>
                        {activeView === "grades" && activeGroup === getEntityId(g) && (
                          <div className="ml-1.5 flex flex-col gap-1 border-l-2 border-indigo-100 pl-2">
                            {groupParentSubjects.map(s => (
                              <button key={s.book_id} onClick={() => { setActiveSubject(s.book_id); if (typeof window !== "undefined" && window.innerWidth < 1024) setLeftPanelOpen(false); }} className={`flex min-h-[36px] items-start gap-2 rounded-xl px-2.5 py-2 text-left text-sm leading-snug transition duration-150 ${activeSubject === s.book_id ? "bg-indigo-50 font-semibold text-indigo-800 ring-1 ring-indigo-200/60" : "font-medium text-slate-700 hover:bg-slate-100/70"}`}>
                                <BookOpen className={`mt-0.5 size-4 shrink-0 ${activeSubject === s.book_id ? "text-indigo-600" : "text-slate-400"}`} />
                                <span>{s.book?.title}</span>
                              </button>
                            ))}
                          </div>
                        )}
                      </div>
                    );
                  })}
                </div>
              )}
            </div>
          </aside>
        )}

        {/* Dynamic Scoring Form View */}
        <section aria-label="Area kerja penilaian" className="flex-1 min-w-0 p-4 sm:p-6">
          {!isTermReady || enrollmentsQuery.isPending || studentsQuery.isPending ? (
            <GradeTableContainer>
              <GradeTableSkeleton rows={6} columns={3} />
            </GradeTableContainer>
          ) : activeView === "health" ? (
            healthQuery.isPending ? (
              <GradeTableContainer>
                <GradeTableSkeleton rows={5} columns={3} />
              </GradeTableContainer>
            ) : (
              <HealthView isReadOnly={isReadOnly} studentsInClass={studentsInClass} items={healthQuery.data ?? []} semester={semesterNo} academicYear={academicYear} schoolId={cls.school_id} focusStudentId={focusStudentId} onChanged={() => queryClient.invalidateQueries({ queryKey: ["student-health", clsId] })} />
            )
          ) : activeView === "evidence" ? (
            <EvidenceView
              isReadOnly={isReadOnly}
              studentsInClass={studentsInClass}
              elements={evidenceElements}
              evidences={evidencesQuery.data ?? []}
              isLoading={evidencesQuery.isPending || (evidencesQuery.isError && evidencesQuery.isFetching)}
              isError={evidencesQuery.isError && !evidencesQuery.isFetching}
              errorMessage={evidencesQuery.isError ? getErrorMessage(evidencesQuery.error, "Gagal memuat daftar foto bukti kegiatan.") : undefined}
              onRetry={() => { void evidencesQuery.refetch(); }}
              semester={semesterNo}
              academicYear={academicYear}
              schoolId={cls.school_id}
              focusStudentId={focusStudentId}
              onChanged={() => queryClient.invalidateQueries({ queryKey: ["student-evidences", clsId] })}
            />
          ) : activeView === "narratives" ? (
            narrativesQuery.isPending ? (
              <GradeTableContainer>
                <GradeTableSkeleton rows={5} columns={3} />
              </GradeTableContainer>
            ) : narrativesQuery.isError ? (
              <div className="rounded-2xl border border-rose-200 bg-rose-50 p-5 text-sm text-rose-800">
                <p className="font-semibold">{getErrorMessage(narrativesQuery.error, "Gagal memuat data narasi perkembangan.")}</p>
                <button
                  type="button"
                  onClick={() => { void narrativesQuery.refetch(); }}
                  className="mt-3 inline-flex min-h-[36px] items-center gap-1.5 rounded-xl border border-rose-300 bg-white px-3.5 py-1.5 text-xs font-bold text-rose-700 hover:bg-rose-100"
                >
                  <RotateCcw className="size-3.5" /> Coba Lagi
                </button>
              </div>
            ) : (
              <NarrativeSection
                isReadOnly={isReadOnly}
                studentsInClass={studentsInClass}
                narratives={narrativesQuery.data?.items ?? []}
                activeElements={activeNarrativeElements}
                defaultNarratives={narrativesQuery.data?.defaultNarratives ?? {}}
                focusStudentId={focusStudentId}
                onGenerate={async (row, options) => {
                  if (!isReadOnly) {
                    await generateNarrativeMutation.mutateAsync({ row, ...options });
                  }
                }}
                onSave={async (id, text) => {
                  if (!isReadOnly) {
                    await updateNarrativeMutation.mutateAsync({ id, finalText: text });
                  }
                }}
                onSaveManual={async (args) => {
                  if (!isReadOnly) {
                    await saveManualNarrativeMutation.mutateAsync(args);
                  }
                }}
                onReset={async (id) => {
                  if (!isReadOnly) {
                    await updateNarrativeMutation.mutateAsync({ id, finalText: "", reset: true });
                  }
                }}
                generating={generateNarrativeMutation.isPending}
              />
            )
          ) : activeView === "notes" ? (
            attendancesQuery.isPending || reportNotesQuery.isPending || parentReflectionsQuery.isPending ? (
              <GradeTableContainer>
                <GradeTableSkeleton rows={5} columns={3} />
              </GradeTableContainer>
            ) : (
              <NotesAttendanceView
                isReadOnly={isReadOnly}
                hideParentReflection={isSdSmpSma}
                studentsInClass={studentsInClass}
                attendances={attendanceList}
                reportNotes={reportNoteList}
                parentReflections={parentReflectionList}
                focusStudentId={focusStudentId}
                onAttendanceSave={handleAttendanceSave}
                onNoteSave={handleNoteSave}
                onParentReflectionSave={handleParentReflectionSave}
                onParentReflectionConfirm={handleParentReflectionConfirm}
                savingNotes={savingNotes}
                savingReflections={savingReflections}
                noteErrors={noteErrors}
                reflectionErrors={reflectionErrors}
              />
            )
          ) : (
            <>
              {!hasGrades && activeSubject && (
                <div className="mb-5 rounded-2xl border border-indigo-200 bg-indigo-50/70 p-4 sm:p-5 flex flex-col md:flex-row items-center justify-between gap-4">
                  <div>
                    <h2 className="text-base sm:text-lg font-bold text-slate-900">Formulir Penilaian Belum Dibuat</h2>
                    <p className="mt-0.5 text-sm text-slate-600">Buat draf baris penilaian untuk seluruh siswa aktif di kelas ini.</p>
                  </div>
                  <button onClick={() => { if (!isReadOnly) generateMutation.mutate(); }} disabled={generateMutation.isPending || isReadOnly} className="inline-flex min-h-[40px] shrink-0 items-center gap-2 rounded-xl bg-[#C2410C] px-4 py-2 text-sm font-bold text-white shadow-xs transition duration-150 hover:bg-[#9A3412] disabled:cursor-not-allowed disabled:opacity-50">
                    {generateMutation.isPending ? <Loader2 className="size-4 animate-spin" /> : <Sparkles className="size-4" />}
                    {generateMutation.isPending ? "Memproses..." : "Generate Penilaian"}
                  </button>
                </div>
              )}

              {!activeSubject ? (
                <GradeEmptyState
                  title="Pilih mata pelajaran"
                  description="Buka panel kategori di sebelah kiri, lalu pilih mata pelajaran atau elemen untuk mulai mengisi capaian siswa."
                  actionLabel={studentsInClass.length > 0 && !hasGrades && !isReadOnly ? "Generate Penilaian" : undefined}
                  onAction={() => { if (!isReadOnly) generateMutation.mutate(); }}
                />
          ) : gradesQuery.isPending ? (
            <GradeTableContainer>
              <GradeTableSkeleton rows={6} columns={3} />
            </GradeTableContainer>
          ) : studentsInClass.length === 0 ? (
            <GradeEmptyState
              title="Belum ada siswa aktif"
              description="Sinkronkan daftar siswa kelas ini terlebih dahulu agar baris penilaian dapat ditampilkan."
            />
          ) : (
            <div className="w-full space-y-5">
              {(() => {
                const activeSubjectData = subjects.find(s => s.book_id === activeSubject);
                const activeBook = activeSubjectData?.book;
                const childTree = activeBook?.children ?? [];
                const assignedSubjectIds = new Set(subjects.map((s) => String(s.book_id)));

                // Strict explicit-leaf collection in exact tree order (Elemen -> children
                // in order_no/created_at order). Never expands unchecked children via
                // ancestor/container assignment.
                const subSubjects = collectExplicitAssignedLeaves(childTree, assignedSubjectIds, semesterNo);
                const activeAssessmentType =
                  assessmentTypeList.find(t => t.id === activeBook?.assessment_type_id)
                  ?? assessmentTypeList.find(t => subSubjects.some(sub => sub.assessment_type_id === t.id));
                let parsedOptions: string[] = [];
                if (activeAssessmentType?.input_type === "select") {
                  try { parsedOptions = JSON.parse(activeAssessmentType.options || "[]"); } catch (e) { }
                }
                const hasSub = subSubjects.length > 0;
                const legendId = "grade-score-legend";
                const columnCount = hasSub ? subSubjects.length + 1 : 1;

                const focusGradeCell = (targetRow: number, targetColumn: number) => {
                  if (targetRow < 0 || targetRow >= studentsInClass.length) return;
                  const targetStudentId = getEntityId(studentsInClass[targetRow].student);
                  const targetId = targetColumn === 0
                    ? `grade-cell-${targetRow}`
                    : `grade-subcell-${targetRow}-${subSubjects[targetColumn - 1]?.id ?? ""}`;
                  const focus = () => document.getElementById(targetId)?.focus();
                  if (document.getElementById(targetId)) {
                    focus();
                    return;
                  }
                  if (targetColumn > 0) {
                    setExpandedRows((prev) => new Set(prev).add(targetStudentId));
                  }
                  window.requestAnimationFrame(focus);
                };

                return (
                  <>
                    <div className="mb-4 flex flex-col md:flex-row items-start md:items-end justify-between border-b border-slate-200 pb-3.5 gap-3">
                      <div>
                        <h2 className="text-lg sm:text-xl font-bold text-slate-900">{activeBook?.title}</h2>
                        <p className="mt-0.5 text-xs font-semibold uppercase tracking-wide text-indigo-600">Entri Capaian &amp; Indikator Siswa</p>
                      </div>

                      {(missingStudents.length > 0 || removedStudents.length > 0) && (
                        <div className="flex items-center gap-2.5">
                          <span className="text-xs text-rose-700 font-semibold">Ada perbedaan daftar siswa dengan profil master kelas.</span>
                          <button
                            onClick={() => { if (!isReadOnly) syncEnrollmentMutation.mutate({ toAdd: missingStudents, toRemove: removedStudents }); }}
                            disabled={syncEnrollmentMutation.isPending || isReadOnly}
                            className="inline-flex min-h-[36px] items-center gap-1.5 rounded-xl bg-rose-50 px-3 py-1.5 text-xs font-bold text-rose-800 border border-rose-200 shadow-2xs transition duration-150 hover:bg-rose-100 disabled:opacity-50"
                          >
                            {syncEnrollmentMutation.isPending ? <Loader2 className="size-3.5 animate-spin" /> : <Users className="size-3.5" />}
                            Sync {missingStudents.length + removedStudents.length} Perubahan
                          </button>
                        </div>
                      )}
                    </div>

                    {activeAssessmentType?.input_type === "select" && parsedOptions.length > 0 && (
                      <div id={legendId} className="flex flex-wrap items-center gap-2 rounded-xl border border-slate-200 bg-slate-50/70 p-3 text-xs">
                        <span className="font-bold text-slate-700 mr-1">
                          Panduan Capaian (Pintasan Keyboard 1{parsedOptions.length > 1 ? `–${Math.min(parsedOptions.length, 9)}` : ""}):
                        </span>
                        {parsedOptions.slice(0, 9).map((opt, optIdx) => (
                          <span
                            key={optIdx}
                            className={`inline-flex items-center gap-1 rounded-full border px-2.5 py-0.5 font-semibold ${getOptionLegendBadgeStyle(opt, optIdx, parsedOptions.length)}`}
                          >
                            {optIdx + 1} · {opt}
                          </span>
                        ))}
                      </div>
                    )}

                    <GradeTableContainer>
                      <table className="w-full min-w-full text-left text-sm sm:min-w-[680px]">
                        <thead className="sticky top-0 z-30 bg-slate-50/95 backdrop-blur-md">
                          <tr>
                            <th className="sticky left-0 z-40 w-11 border-b border-slate-200 bg-slate-50/95 px-2 py-3 sm:w-16 sm:px-3.5 font-bold text-slate-700">No</th>
                            <th className="sticky left-11 z-40 border-b border-slate-200 bg-slate-50/95 px-2.5 py-3 sm:left-16 sm:px-3.5 font-bold text-slate-700">Nama Siswa</th>
                            <th className={`w-36 border-b border-slate-200 px-2.5 py-3 font-bold text-slate-700 sm:w-56 sm:px-3.5 ${activeAssessmentType?.input_type === "number" ? "text-right" : "text-center"}`}>Capaian / Nilai {activeAssessmentType?.name ?? ""}</th>
                          </tr>
                        </thead>
                        <tbody key={activeSubject || "tbody"} className="divide-y divide-slate-100 bg-white">
                          {studentsInClass.map((row, idx) => {
                            const studentId = getEntityId(row.student);
                            const isExpanded = expandedRows.has(studentId);

                            let parentScore: string | number | undefined = gradeList.find((g) => g.student_id === studentId && g.book_id === activeSubject)?.final_score;

                            if (hasSub) {
                              if (activeAssessmentType?.input_type === "number") {
                                const sum = subSubjects.reduce((acc, sub) => {
                                  const g = gradeList.find((x) => x.student_id === studentId && x.book_id === sub.id);
                                  return acc + (Number(g?.final_score) || 0);
                                }, 0);
                                parentScore = String(Math.round(sum / (subSubjects.length || 1)));
                              } else {
                                parentScore = undefined;
                              }
                            }
                            const parentKey = `${studentId}:${activeSubject}`;
                            const parentStatus = gradeAutosave.statuses[parentKey] ?? "idle";

                            const isFocusedStudent = Boolean(focusStudentId && String(studentId) === focusStudentId);
                            return (
                              <Fragment key={studentId}>
                                <tr
                                  data-row-index={idx}
                                  data-student-id={String(studentId)}
                                  data-expanded={isExpanded}
                                  className={`odd:bg-white even:bg-slate-50/40 transition duration-150 hover:bg-indigo-50/40 focus-within:bg-indigo-50/25 ${hasSub ? 'cursor-pointer' : ''} ${isExpanded ? 'bg-indigo-50/20' : ''} ${isFocusedStudent ? 'bg-indigo-50/70 ring-2 ring-inset ring-indigo-400' : ''}`}
                                  onClick={() => hasSub && toggleRow(studentId)}
                                >
                                  <td className="sticky left-0 z-10 w-11 bg-inherit px-2 py-2.5 font-semibold sm:w-16 sm:px-3.5 text-slate-600">
                                    <div className="flex items-center gap-1.5">
                                      {hasSub && (
                                        <ChevronRight className={`size-4 text-indigo-600 transition-transform duration-150 ${isExpanded ? 'rotate-90' : ''}`} />
                                      )}
                                      <span>{idx + 1}</span>
                                    </div>
                                  </td>
                                  <td className="sticky left-11 z-10 bg-inherit px-2.5 py-2.5 sm:left-16 sm:px-3.5">
                                    <div className="text-[15px] font-semibold text-slate-900">{row.student.nama}</div>
                                    <div className="text-xs font-medium text-slate-500">NISN: {row.student.nisn || "-"}</div>
                                  </td>
                                  <td className="px-2.5 py-2 sm:px-3.5" onClick={(e) => hasSub && e.stopPropagation()}>
                                    <div data-status={parentStatus} className="flex min-w-0 items-center justify-end gap-1.5">
                                      {hasSub && activeAssessmentType?.input_type !== "number" ? (
                                        <div className="w-full text-center text-xs font-semibold text-indigo-600">
                                          {isExpanded ? "Tutup Indikator" : `Buka ${subSubjects.length} Indikator`}
                                        </div>
                                      ) : activeAssessmentType?.input_type === "select" ? (
                                          <select
                                            id={`grade-cell-${idx}`}
                                            data-row-index={idx}
                                            value={parentScore ?? ""}
                                            aria-describedby={activeAssessmentType?.input_type === "select" ? legendId : undefined}
                                            title={parsedOptions.slice(0, 9).map((opt, i) => `${i + 1}=${opt}`).join(" · ")}
                                            onChange={(e) => {
                                              if (!hasSub) handleScoreChange(studentId, getEntityId(row.enrollment), activeSubject!, e.target.value);
                                            }}
                                            onKeyDown={(e) => handleGradeKeyDown(e, {
                                              rowIndex: idx,
                                              rowCount: studentsInClass.length,
                                              columnIndex: 0,
                                              columnCount,
                                              valueOptions: parsedOptions,
                                              onCommit: (value) => handleScoreChange(studentId, getEntityId(row.enrollment), activeSubject!, value),
                                              onFocusCell: focusGradeCell,
                                            })}
                                            disabled={hasSub || isReadOnly}
                                            className={`min-h-11 w-full rounded-xl border px-3 py-1.5 text-center text-sm font-bold transition duration-150 focus:bg-white focus:outline-none focus:ring-2 focus:ring-[#C2410C]/30 disabled:bg-slate-100 disabled:text-slate-500 ${getKurmerBadgeStyle(parentScore)}`}
                                          >
                                          <option value="">- Pilih Capaian -</option>
                                          {parsedOptions.map((opt, optIdx) => <option key={optIdx} value={opt}>{opt}</option>)}
                                        </select>
                                      ) : (
                                        <input
                                          type="number" min={0} max={100}
                                          id={!hasSub ? `grade-cell-${idx}` : undefined}
                                          data-row-index={!hasSub ? idx : undefined}
                                          key={hasSub ? `subgrade-input-${studentId}-${activeSubject}` : `parent-input-${studentId}-${activeSubject}`}
                                          defaultValue={parentScore ?? ""}
                                          onChange={() => { }}
                                          disabled={hasSub || isReadOnly}
                                          aria-describedby={activeAssessmentType?.input_type === "number" ? undefined : legendId}
                                          onKeyDown={(e) => handleGradeKeyDown(e, {
                                            rowIndex: idx,
                                            rowCount: studentsInClass.length,
                                            columnIndex: 0,
                                            columnCount,
                                            onCommit: (value) => handleScoreChange(studentId, getEntityId(row.enrollment), activeSubject!, value),
                                            onFocusCell: focusGradeCell,
                                          })}
                                          onBlur={(e) => {
                                            if (!hasSub) handleScoreChange(studentId, getEntityId(row.enrollment), activeSubject!, e.target.value);
                                          }}
                                          className="min-h-11 w-full rounded-xl border border-slate-200 bg-slate-50 px-3 py-1.5 text-right text-sm font-bold tabular-nums text-slate-900 transition duration-150 focus:border-[#C2410C] focus:bg-white focus:outline-none focus:ring-2 focus:ring-[#C2410C]/30 disabled:bg-slate-100 disabled:text-slate-500"
                                        />
                                      )}
                                      <AutosaveStatus status={parentStatus} onRetry={() => gradeAutosave.retry(parentKey)} onReload={() => window.location.reload()} />
                                    </div>
                                  </td>
                                </tr>
                                {hasSub && isExpanded && (
                                  <tr>
                                    <td colSpan={3} className="p-0 border-b border-slate-200 bg-slate-50/70">
                                      <div className="py-2.5 pl-3 pr-2.5 sm:py-3 sm:pl-10 sm:pr-3.5">
                                        <table className="w-full text-sm">
                                          <tbody>
                                            {subSubjects.map((sub, subIndex) => {
                                              const sg = gradeList.find(x => x.student_id === studentId && x.book_id === sub.id);
                                              const subKey = `${studentId}:${sub.id}`;
                                              const subStatus = gradeAutosave.statuses[subKey] ?? "idle";
                                              return (
                                                <tr key={sub.id} className="flex flex-col gap-1.5 border-b border-slate-200/60 py-2.5 last:border-0 hover:bg-white/60 sm:table-row sm:py-0">
                                                  <td className="block py-0 text-[15px] text-slate-800 font-medium leading-relaxed sm:table-cell sm:border-b sm:border-slate-200/60 sm:py-2.5 sm:pr-4 sm:last:border-0">{sub.title}</td>
                                                  <td className="block w-full py-0 text-right sm:table-cell sm:w-56 sm:border-b sm:border-slate-200/60 sm:py-2.5 sm:last:border-0">
                                                    <div data-status={subStatus} className="flex min-w-0 items-center justify-end gap-1.5">
                                                      {activeAssessmentType?.input_type === "select" ? (
                                                        <select
                                                          id={`grade-subcell-${idx}-${sub.id}`}
                                                          data-row-index={idx}
                                                          value={sg?.final_score ?? ""}
                                                          aria-describedby={legendId}
                                                          title={parsedOptions.slice(0, 9).map((opt, i) => `${i + 1}=${opt}`).join(" · ")}
                                                          onChange={(e) => handleScoreChange(studentId, getEntityId(row.enrollment), sub.id, e.target.value)}
                                                          disabled={isReadOnly}
                                                          onKeyDown={(e) => handleGradeKeyDown(e, {
                                                            rowIndex: idx,
                                                            rowCount: studentsInClass.length,
                                                            columnIndex: subIndex + 1,
                                                            columnCount,
                                                            valueOptions: parsedOptions,
                                                            onCommit: (value) => handleScoreChange(studentId, getEntityId(row.enrollment), sub.id, value),
                                                            onFocusCell: focusGradeCell,
                                                          })}
                                                          className={`min-h-11 w-full rounded-xl border px-3 py-1.5 text-center text-sm font-bold transition duration-150 focus:bg-white focus:outline-none focus:ring-2 focus:ring-[#C2410C]/30 ${getKurmerBadgeStyle(sg?.final_score)}`}
                                                        >
                                                          <option value="">- Pilih Capaian -</option>
                                                          {parsedOptions.map((opt, optIdx) => <option key={optIdx} value={opt}>{opt}</option>)}
                                                        </select>
                                                      ) : (
                                                        <input
                                                          type="number" min={0} max={100}
                                                          id={`grade-subcell-${idx}-${sub.id}`}
                                                          data-row-index={idx}
                                                          key={`subgrade-input-${studentId}-${sub.id}`}
                                                          defaultValue={sg?.final_score ?? ""}
                                                          onKeyDown={(e) => handleGradeKeyDown(e, {
                                                            rowIndex: idx,
                                                            rowCount: studentsInClass.length,
                                                            columnIndex: subIndex + 1,
                                                            columnCount,
                                                            onCommit: (value) => handleScoreChange(studentId, getEntityId(row.enrollment!), sub.id, value),
                                                            onFocusCell: focusGradeCell,
                                                          })}
                                                          onBlur={(e) => handleScoreChange(studentId, getEntityId(row.enrollment!), sub.id, e.target.value)}
                                                          disabled={isReadOnly}
                                                          className="min-h-11 w-full rounded-xl border border-[#E7DFD3] bg-white px-3 py-1.5 text-right text-sm font-bold tabular-nums text-slate-900 transition duration-150 focus:border-[#C2410C] focus:outline-none focus:ring-2 focus:ring-[#C2410C]/30 disabled:bg-slate-100 disabled:text-slate-500"
                                                        />
                                                      )}
                                                      <AutosaveStatus status={subStatus} onRetry={() => gradeAutosave.retry(subKey)} onReload={() => window.location.reload()} />
                                                    </div>
                                                  </td>
                                                </tr>
                                              );
                                            })}
                                          </tbody>
                                        </table>
                                      </div>
                                    </td>
                                  </tr>
                                )}
                              </Fragment>
                            );
                          })}
                        </tbody>
                      </table>
                    </GradeTableContainer>
                  </>
                );
              })()}
              <div
                data-status={isReadOnly ? "locked" : autosaveSummary.errors > 0 ? "error" : autosaveSummary.saving > 0 ? "saving" : "saved"}
                className={`mt-6 flex flex-wrap items-center justify-center gap-2 rounded-xl px-4 py-2.5 text-sm font-semibold transition duration-150 ${
                  isReadOnly ? "border-amber-200 bg-amber-50/80 text-amber-900" :
                  autosaveSummary.errors > 0 ? "border-rose-200 bg-rose-50/80 text-rose-900" :
                  autosaveSummary.saving > 0 ? "border-indigo-200 bg-indigo-50/80 text-indigo-900" :
                  "border-emerald-200 bg-emerald-50/80 text-emerald-900"
                }`}
              >
                <div className={`flex size-5 items-center justify-center rounded-full ${isReadOnly ? "bg-amber-200" : autosaveSummary.errors > 0 ? "bg-rose-200" : autosaveSummary.saving > 0 ? "bg-indigo-200" : "bg-emerald-200"}`}>
                  {isReadOnly ? <Lock className="size-3.5 text-amber-800" /> : autosaveSummary.saving > 0 ? <Loader2 className="size-3.5 animate-spin text-indigo-800" /> : <Check className={`size-3.5 ${autosaveSummary.errors > 0 ? "text-rose-800" : "text-[#9A3412]"}`} />}
                </div>
                {isReadOnly
                  ? "Mode baca saja — nilai arsip tidak dapat diubah atau disimpan."
                  : "Tersimpan otomatis saat Anda memilih nilai atau memindahkan kursor."}
                {autosaveSummary.saving > 0 ? <span className="text-indigo-700">Menyimpan {autosaveSummary.saving} sel…</span> : null}
                {autosaveSummary.errors > 0 ? <span className="text-rose-700">{autosaveSummary.errors} sel perlu diperiksa.</span> : null}
              </div>
              </div>
            )}
            </>
          )}
        </section>
      </div >
    </div >
  );
}

// ─── Catatan & Absensi View ───────────────────────────────────────────────────

type NotesAttendanceViewProps = {
  isReadOnly: boolean;
  hideParentReflection?: boolean;
  studentsInClass: { enrollment: Enrollment; student?: Student }[];
  attendances: AttendanceItem[];
  reportNotes: ReportNoteItem[];
  parentReflections: ParentReflectionItem[];
  focusStudentId?: string;
  onAttendanceSave: (studentId: EntityId, enrollmentId: EntityId, field: keyof AttendanceItem, value: number) => void;
  onNoteSave: (studentId: EntityId, enrollmentId: EntityId, comment: string) => Promise<void>;
  onParentReflectionSave: (studentId: EntityId, enrollmentId: EntityId, reflection: string) => Promise<void>;
  onParentReflectionConfirm: (studentId: EntityId, reflectionId?: EntityId) => Promise<void>;
  savingNotes: Set<EntityId>;
  savingReflections: Set<EntityId>;
  noteErrors: Record<string, string | null>;
  reflectionErrors: Record<string, string | null>;
};

// ─── Collapsible student card helpers ────────────────────────────────────────

type StudentRow = { enrollment: Enrollment; student?: Student };

function useCollapsibleStudents(studentsInClass: StudentRow[], focusStudentId?: string) {
  const keys = useMemo(() => studentsInClass.map((row) => String(row.enrollment.student_id)), [studentsInClass]);
  const [toggleState, setToggleState] = useState<{ touched: boolean; keys: Set<string> }>({
    touched: false,
    keys: new Set<string>(),
  });

  const expandedKeys = useMemo(() => {
    if (toggleState.touched) return toggleState.keys;
    if (focusStudentId && keys.includes(focusStudentId)) return new Set([focusStudentId]);
    return new Set(keys.slice(0, 1));
  }, [toggleState, focusStudentId, keys]);

  const toggle = useCallback(
    (key: string) => {
      setToggleState((prev) => {
        const base = prev.touched
          ? prev.keys
          : focusStudentId && keys.includes(focusStudentId)
          ? new Set([focusStudentId])
          : new Set(keys.slice(0, 1));
        const next = new Set(base);
        if (next.has(key)) next.delete(key);
        else next.add(key);
        return { touched: true, keys: next };
      });
    },
    [focusStudentId, keys],
  );

  const toggleAll = useCallback(() => {
    setToggleState((prev) => {
      const base = prev.touched
        ? prev.keys
        : focusStudentId && keys.includes(focusStudentId)
        ? new Set([focusStudentId])
        : new Set(keys.slice(0, 1));
      const next = base.size === keys.length && keys.length > 0 ? new Set<string>() : new Set(keys);
      return { touched: true, keys: next };
    });
  }, [focusStudentId, keys]);

  const isExpanded = useCallback((key: string) => expandedKeys.has(key), [expandedKeys]);
  const allExpanded = keys.length > 0 && expandedKeys.size === keys.length;

  return { isExpanded, toggle, toggleAll, allExpanded };
}

function ExpandAllButton({ allExpanded, onToggleAll, disabled }: { allExpanded: boolean; onToggleAll: () => void; disabled?: boolean }) {
  return (
    <button
      type="button"
      onClick={onToggleAll}
      disabled={disabled}
      className="inline-flex min-h-[38px] items-center gap-1.5 rounded-xl border border-slate-300 bg-white px-3 py-1.5 text-xs font-bold text-slate-700 transition duration-150 hover:bg-slate-50 disabled:cursor-not-allowed disabled:opacity-50"
    >
      {allExpanded ? <ChevronRight className="size-3.5" /> : <ChevronDown className="size-3.5" />}
      {allExpanded ? "Tutup Semua" : "Buka Semua"}
    </button>
  );
}

type StudentCardShellProps = {
  idx: number;
  studentId?: string;
  highlighted?: boolean;
  studentName: string;
  nisn?: string | null;
  expanded: boolean;
  onToggle: () => void;
  summary: ReactNode;
  actions?: ReactNode;
  children: ReactNode;
};

function StudentCardShell({ idx, studentId, highlighted, studentName, nisn, expanded, onToggle, summary, actions, children }: StudentCardShellProps) {
  return (
    <section
      data-student-id={studentId}
      className={`overflow-hidden rounded-2xl border bg-white shadow-2xs transition duration-150 ${
        highlighted
          ? "border-indigo-400 ring-2 ring-indigo-300"
          : expanded
          ? "border-violet-200 ring-1 ring-slate-100"
          : "border-slate-200 ring-1 ring-slate-100"
      }`}
    >
      <div className="flex flex-wrap items-center gap-x-3 gap-y-2 border-b border-slate-100 bg-slate-50/60 px-4 py-3">
        <button
          type="button"
          onClick={onToggle}
          aria-expanded={expanded}
          aria-label={`${expanded ? "Tutup" : "Buka"} data ${studentName}`}
          className="flex min-w-0 flex-1 flex-wrap items-center gap-2.5 text-left transition duration-150 hover:opacity-75 focus:outline-none focus-visible:ring-2 focus-visible:ring-violet-300"
        >
          {expanded ? <ChevronDown className="size-4 shrink-0 text-violet-600" /> : <ChevronRight className="size-4 shrink-0 text-slate-400" />}
          <span className="flex size-8 shrink-0 items-center justify-center rounded-lg bg-violet-100 text-xs font-bold text-violet-800 ring-1 ring-violet-200">{idx + 1}</span>
          <span className="min-w-0">
            <span className="block truncate text-sm font-bold text-slate-900 sm:text-[15px]">{studentName}</span>
            <span className="block text-[11px] font-medium text-slate-500">NISN: {nisn || "-"}</span>
          </span>
          <span className="flex flex-wrap items-center gap-1.5">{summary}</span>
        </button>
        {actions ? (
          <div className="flex flex-wrap items-center gap-2" onClick={(event) => event.stopPropagation()}>
            {actions}
          </div>
        ) : null}
      </div>
      {expanded ? <div>{children}</div> : null}
    </section>
  );
}

// Label persis mengikuti tabel "Pemeriksaan Kesehatan" pada rapor fisik.
const healthRatingFields: { key: keyof HealthItem; label: string }[] = [
  { key: "nutrition_status", label: "Status Gizi" },
  { key: "hair_head", label: "Kepala / Rambut" },
  { key: "vision_eyes", label: "Mata/ Penglihatan" },
  { key: "hearing_ears", label: "Pendengaran / Telinga" },
  { key: "nose", label: "Hidung" },
  { key: "mouth_teeth", label: "Mulut/ Gigi" },
  { key: "skin", label: "Kulit" },
  { key: "nails", label: "Kuku" },
  { key: "body_hygiene", label: "Kebersihan Badan" },
  { key: "clothing_hygiene", label: "Kebersihan Pakaian" },
];

const healthRatingColumns = [
  { value: 1, label: "KURANG", idle: "bg-white text-slate-300 ring-slate-200 hover:bg-rose-50 hover:text-rose-600", selected: "bg-rose-50 text-rose-700 ring-rose-300" },
  { value: 2, label: "CUKUP", idle: "bg-white text-slate-300 ring-slate-200 hover:bg-amber-50 hover:text-amber-600", selected: "bg-amber-50 text-amber-700 ring-amber-300" },
  { value: 3, label: "BAIK", idle: "bg-white text-slate-300 ring-slate-200 hover:bg-[#FFF3EB] hover:text-emerald-600", selected: "bg-emerald-50 text-emerald-700 ring-emerald-300" },
] as const;

const healthMeasurementFields: { key: "weight_kg" | "height_cm" | "head_circumference_cm"; label: string; unit: string }[] = [
  { key: "weight_kg", label: "Berat Badan", unit: "KG" },
  { key: "height_cm", label: "Tinggi Badan", unit: "cm" },
  { key: "head_circumference_cm", label: "Lingkar Kepala", unit: "cm" },
];

type HealthViewProps = {
  isReadOnly?: boolean;
  studentsInClass: { enrollment: Enrollment; student?: Student }[];
  items: HealthItem[];
  semester: number;
  academicYear: string;
  schoolId?: EntityId;
  focusStudentId?: string;
  onChanged: () => void;
};

function HealthView({ isReadOnly, studentsInClass, items, semester, academicYear, schoolId, focusStudentId, onChanged }: HealthViewProps) {
  const { isExpanded, toggle, toggleAll, allExpanded } = useCollapsibleStudents(studentsInClass, focusStudentId);
  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h2 className="text-lg font-bold text-slate-900 sm:text-xl">Kesehatan Fisik</h2>
          <p className="mt-0.5 text-sm text-slate-600">Satu kali pemeriksaan per semester. Pilih KURANG, CUKUP, atau BAIK untuk setiap indikator.</p>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <span className="inline-flex items-center gap-1.5 rounded-full border border-rose-200 bg-rose-50 px-3 py-1.5 text-xs font-bold text-rose-700">
            <HeartPulse className="size-3.5" /> 1× Pemeriksaan / Semester
          </span>
          <ExpandAllButton allExpanded={allExpanded} onToggleAll={toggleAll} disabled={studentsInClass.length === 0} />
        </div>
      </div>
      {studentsInClass.length === 0 ? (
        <div className="rounded-2xl border border-dashed border-slate-300 bg-white px-6 py-12 text-center">
          <HeartPulse className="mx-auto mb-3 size-8 text-rose-300" />
          <p className="text-sm font-semibold text-slate-700">Belum ada siswa di kelas ini.</p>
          <p className="mt-1 text-xs text-slate-500">Data kesehatan fisik akan muncul setelah siswa ditambahkan ke kelas.</p>
        </div>
      ) : (
        studentsInClass.map((row, idx) => {
          const existing = items.find((item) => String(item.student_id) === String(row.enrollment.student_id) && item.period === 1) ?? items.find((item) => String(item.student_id) === String(row.enrollment.student_id));
          const studentKey = String(row.enrollment.student_id);
          return (
            <HealthRow
              key={studentKey}
              idx={idx}
              studentId={studentKey}
              highlighted={Boolean(focusStudentId && studentKey === focusStudentId)}
              expanded={isExpanded(studentKey)}
              onToggle={() => toggle(studentKey)}
              isReadOnly={isReadOnly}
              row={row}
              existing={existing}
              semester={semester}
              academicYear={academicYear}
              schoolId={schoolId}
              onChanged={onChanged}
            />
          );
        })
      )}
    </div>
  );
}

function HealthRow({ idx, studentId, highlighted, expanded, onToggle, isReadOnly, row, existing, semester, academicYear, schoolId, onChanged }: { idx: number; studentId: string; highlighted?: boolean; expanded: boolean; onToggle: () => void; isReadOnly?: boolean; row: { enrollment: Enrollment; student?: Student }; existing?: HealthItem; semester: number; academicYear: string; schoolId?: EntityId; onChanged: () => void }) {
  const { showToast } = useToast();
  const [saving, setSaving] = useState(false);
  const [form, setForm] = useState<Record<string, string | number>>(() => {
    const initial: Record<string, string | number> = {
      weight_kg: existing?.weight_kg ?? "",
      height_cm: existing?.height_cm ?? "",
      head_circumference_cm: existing?.head_circumference_cm ?? "",
    };
    healthRatingFields.forEach(({ key }) => { initial[key] = Number(existing?.[key] ?? 0); });
    return initial;
  });
  useEffect(() => {
    if (!existing) return;
    const updated: Record<string, string | number> = {
      weight_kg: existing.weight_kg ?? "",
      height_cm: existing.height_cm ?? "",
      head_circumference_cm: existing.head_circumference_cm ?? "",
    };
    healthRatingFields.forEach(({ key }) => { updated[key] = Number(existing[key] ?? 0); });
    setForm(updated);
  }, [existing]);

  const setRating = (key: keyof HealthItem, value: number) => {
    if (isReadOnly) return;
    setForm((current) => ({ ...current, [key]: value }));
  };
  const setAllGood = () => {
    if (isReadOnly) return;
    setForm((current) => {
      const updated = { ...current };
      healthRatingFields.forEach(({ key }) => { updated[key] = 3; });
      return updated;
    });
  };
  const save = async () => {
    if (isReadOnly) return;
    setSaving(true);
    const nullableNumber = (key: string) => form[key] === "" ? null : Number(form[key]);
    try {
      await api.put("/student-health", auth.stripSchoolId({
        school_id: schoolId,
        student_id: row.enrollment.student_id,
        enrollment_id: getEntityId(row.enrollment),
        semester,
        academic_year: academicYear,
        period: 1,
        examination_date: null,
        notes: "",
        ...Object.fromEntries(healthRatingFields.map(({ key }) => [key, Number(form[key])])),
        weight_kg: nullableNumber("weight_kg"),
        height_cm: nullableNumber("height_cm"),
        head_circumference_cm: nullableNumber("head_circumference_cm"),
      }));
      showToast(`Data kesehatan ${row.student?.nama ?? "siswa"} tersimpan`, "success"); onChanged();
    } catch (error: unknown) { const message = (error as { response?: { data?: { error?: string } } })?.response?.data?.error; showToast(message || "Gagal menyimpan data kesehatan", "error"); } finally { setSaving(false); }
  };

  const isComplete = healthRatingFields.every(({ key }) => Number(form[key]) > 0) && form.weight_kg !== "" && form.height_cm !== "";
  const summary = (
    <>
      <span className={`rounded-full px-2.5 py-0.5 text-[11px] font-bold ${isComplete ? "bg-emerald-100 text-emerald-800" : "bg-amber-100 text-amber-800"}`}>
        {isComplete ? "✓ Lengkap" : "Belum Diisi"}
      </span>
      <span className="text-[11px] font-semibold text-slate-600">
        BB: {form.weight_kg === "" ? "-" : form.weight_kg} KG · TB: {form.height_cm === "" ? "-" : form.height_cm} cm
      </span>
    </>
  );
  const actions = (
    <>
      <button
        type="button"
        onClick={(event) => { event.stopPropagation(); setAllGood(); }}
        disabled={isReadOnly || saving}
        className="inline-flex min-h-[38px] items-center gap-1.5 rounded-xl border border-emerald-200 bg-emerald-50 px-3 py-2 text-xs font-bold text-emerald-700 transition duration-150 hover:bg-[#FFEDD5] disabled:cursor-not-allowed disabled:opacity-50"
      >
        <Check className="size-3.5" strokeWidth={3} /> Set Semua Baik
      </button>
      <button
        type="button"
        onClick={(event) => { event.stopPropagation(); void save(); }}
        disabled={saving || isReadOnly}
        className="inline-flex min-h-[38px] items-center gap-1.5 rounded-xl bg-rose-600 px-4 py-2 text-xs font-bold text-white transition duration-150 hover:bg-rose-700 disabled:cursor-not-allowed disabled:opacity-50"
      >
        {saving ? <Loader2 className="size-3.5 animate-spin" /> : <Save className="size-3.5" />} Simpan
      </button>
    </>
  );

  return (
    <StudentCardShell idx={idx} studentId={studentId} highlighted={highlighted} studentName={row.student?.nama ?? "Siswa"} nisn={row.student?.nisn} expanded={expanded} onToggle={onToggle} summary={summary} actions={actions}>
      <div className="overflow-x-auto">
        <table className="w-full min-w-[560px] border-collapse text-sm">
          <thead className="sticky top-0 z-10 bg-white/95 backdrop-blur">
            <tr className="border-b border-slate-200 text-[11px] font-bold uppercase tracking-wider text-slate-500">
              <th scope="col" className="w-12 px-3 py-2.5 text-center">No</th>
              <th scope="col" className="px-3 py-2.5 text-left">Pemeriksaan Kesehatan</th>
              <th scope="col" className="w-24 px-2 py-2.5 text-center">Kurang</th>
              <th scope="col" className="w-24 px-2 py-2.5 text-center">Cukup</th>
              <th scope="col" className="w-24 px-2 py-2.5 text-center">Baik</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-slate-100">
            {healthRatingFields.map(({ key, label }, index) => (
              <tr key={key} className="transition duration-150 hover:bg-slate-50/60">
                <td className="px-2.5 py-2 text-center text-xs font-semibold text-slate-400 sm:px-3.5 sm:py-2.5">{index + 1}</td>
                <td className="px-2.5 py-2 text-sm font-medium text-slate-700 sm:px-3.5 sm:py-2.5">{label}</td>
                {healthRatingColumns.map((column) => {
                  const selected = Number(form[key]) === column.value;
                  return (
                    <td key={column.value} className="px-2 py-1.5 text-center">
                      <button
                        type="button"
                        onClick={() => setRating(key, column.value)}
                        disabled={isReadOnly}
                        aria-pressed={selected}
                        aria-label={`${label} ${column.label}`}
                        className={`flex min-h-[32px] w-full items-center justify-center rounded-lg ring-1 ring-inset transition duration-150 disabled:cursor-not-allowed disabled:opacity-60 ${selected ? column.selected : column.idle}`}
                      >
                        {selected ? (
                          <Check className="size-4" strokeWidth={3} />
                        ) : (
                          <span aria-hidden="true" className="size-1.5 rounded-full bg-slate-200" />
                        )}
                      </button>
                    </td>
                  );
                })}
              </tr>
            ))}
            {healthMeasurementFields.map((field, index) => (
              <tr key={field.key} className="transition duration-150 hover:bg-slate-50/60">
                <td className="px-2.5 py-2 text-center text-xs font-semibold text-slate-400 sm:px-3.5 sm:py-2.5">{index + 11}</td>
                <td className="px-2.5 py-2 text-sm font-medium text-slate-700 sm:px-3.5 sm:py-2.5">{field.label}</td>
                <td colSpan={3} className="px-3 py-2.5">
                  <div className="flex items-center gap-2">
                    <input
                      type="number"
                      min={0}
                      step="0.1"
                      inputMode="decimal"
                      value={form[field.key]}
                      onChange={(event) => setForm((current) => ({ ...current, [field.key]: event.target.value }))}
                      disabled={isReadOnly}
                      aria-label={field.label}
                      placeholder="0"
                      className="min-h-[34px] w-28 rounded-lg border border-slate-300 bg-white px-2.5 py-1 text-sm font-medium text-slate-900 outline-none transition duration-150 focus:border-rose-400 focus:ring-2 focus:ring-rose-100 disabled:bg-slate-100 disabled:text-slate-500"
                    />
                    <span className="text-xs font-bold text-slate-500">{field.unit}</span>
                  </div>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </StudentCardShell>
  );
}

function EvidenceImage({ item, onPreview }: { item: EvidenceItem; onPreview?: (url: string) => void }) {
  const [url, setUrl] = useState("");
  const [hasError, setHasError] = useState(false);
  const [retryCount, setRetryCount] = useState(0);

  useEffect(() => {
    let active = true;
    let objectUrl = "";
    setUrl("");
    setHasError(false);

    const relativeUrl = item.file_url.replace(/^\/api\/v1/, "");
    api
      .get<Blob>(relativeUrl, { responseType: "blob", timeout: 20_000 })
      .then((response) => {
        if (!active) return;
        objectUrl = URL.createObjectURL(response.data);
        setUrl(objectUrl);
      })
      .catch(() => {
        if (active) setHasError(true);
      });

    return () => {
      active = false;
      if (objectUrl) URL.revokeObjectURL(objectUrl);
    };
  }, [item.file_url, retryCount]);

  if (hasError) {
    return (
      <div className="flex h-36 flex-col items-center justify-center gap-2 rounded-xl border border-rose-200 bg-rose-50/70 px-3 text-center">
        <ImageOff className="size-5 text-rose-500" />
        <span className="text-xs font-semibold text-rose-800">Gagal memuat foto</span>
        <button
          type="button"
          onClick={() => setRetryCount((c) => c + 1)}
          className="inline-flex min-h-[30px] items-center gap-1 rounded-lg border border-rose-200 bg-white px-2.5 py-1 text-xs font-bold text-rose-700 shadow-2xs transition duration-150 hover:bg-rose-50"
        >
          <RotateCcw className="size-3" /> Muat Ulang
        </button>
      </div>
    );
  }

  if (!url) {
    return (
      <div className="flex h-36 flex-col items-center justify-center gap-1.5 rounded-xl bg-slate-100 text-xs font-medium text-slate-500">
        <Loader2 className="size-4 animate-spin text-sky-600" />
        <span>Memuat foto...</span>
      </div>
    );
  }

  return (
    <button type="button" onClick={() => onPreview?.(url)} className="group relative block h-36 w-full overflow-hidden rounded-xl focus:outline-none focus:ring-2 focus:ring-sky-500" title="Klik untuk memperbesar foto">
      {/* eslint-disable-next-line @next/next/no-img-element */}
      <img
        src={url}
        alt={item.caption || item.original_name}
        onError={() => {
          setUrl("");
          setHasError(true);
        }}
        className="h-36 w-full rounded-xl object-cover transition-transform duration-200 group-hover:scale-[1.03]"
      />
      <span className="pointer-events-none absolute bottom-2 right-2 inline-flex items-center gap-1 rounded-lg bg-slate-900/60 px-2.5 py-1 text-[11px] font-semibold text-white opacity-0 transition-opacity group-hover:opacity-100 group-focus-visible:opacity-100">
        <ZoomInIcon className="size-3.5" aria-hidden="true" /> Perbesar
      </span>
    </button>
  );
}

type EvidenceViewProps = {
  isReadOnly?: boolean;
  studentsInClass: { enrollment: Enrollment; student?: Student }[];
  elements: { id: EntityId; title: string }[];
  evidences: EvidenceItem[];
  isLoading?: boolean;
  isError?: boolean;
  errorMessage?: string;
  onRetry?: () => void;
  semester: number;
  academicYear: string;
  schoolId?: EntityId;
  focusStudentId?: string;
  onChanged: () => void;
};

function EvidenceView({ isReadOnly, studentsInClass, elements, evidences, isLoading, isError, errorMessage, onRetry, semester, academicYear, schoolId, focusStudentId, onChanged }: EvidenceViewProps) {
  const { showToast } = useToast();
  const [busy, setBusy] = useState("");
  const [previewPhoto, setPreviewPhoto] = useState<{ url: string; caption?: string; studentName?: string; elementTitle?: string } | null>(null);
  const [deletePhotoTarget, setDeletePhotoTarget] = useState<{ item: EvidenceItem; studentName?: string; elementTitle?: string } | null>(null);
  const { isExpanded, toggle, toggleAll, allExpanded } = useCollapsibleStudents(studentsInClass, focusStudentId);
  const upload = async (row: { enrollment: Enrollment; student?: Student }, elementId: EntityId, file: File) => {
    if (isReadOnly || busy) return;
    const key = `${row.enrollment.student_id}-${elementId}`;
    setBusy(key);
    try {
      // Client-side image compression: keep high resolution while optimizing bandwidth
      const optimizedFile = await compressImage(file, 1600, 1200, 0.82);
      const form = new FormData();
      form.append("file", optimizedFile);
      form.append("student_id", String(row.enrollment.student_id));
      form.append("enrollment_id", String(getEntityId(row.enrollment)));
      form.append("book_id", String(elementId));
      form.append("semester", String(semester));
      form.append("academic_year", academicYear);
      if (auth.getRole() === "super_admin" && schoolId) form.append("school_id", String(schoolId));

      await api.post("/student-evidences", form, { timeout: 60_000 });
      showToast("Foto berhasil dikompresi & diunggah", "success");
      onChanged();
    } catch (error: unknown) {
      showToast(getErrorMessage(error, "Gagal mengunggah foto"), "error");
    } finally {
      setBusy("");
    }
  };
  const remove = async (id: EntityId) => { if (isReadOnly) return; try { await api.delete(`/student-evidences/${id}`); showToast("Foto dihapus", "success"); onChanged(); } catch (error: unknown) { showToast(getErrorMessage(error, "Gagal menghapus foto"), "error"); } };
  const saveCaption = async (item: EvidenceItem, caption: string) => { if (isReadOnly) return; try { await api.put(`/student-evidences/${item.id}`, auth.stripSchoolId({ school_id: schoolId, caption, display_order: item.display_order })); onChanged(); } catch (error: unknown) { showToast(getErrorMessage(error, "Gagal menyimpan caption"), "error"); } };
  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h2 className="text-lg sm:text-xl font-bold text-slate-900">Foto Bukti Perkembangan</h2>
          <p className="mt-0.5 text-sm text-slate-600">Maksimal tiga foto untuk setiap siswa dan elemen pada satu semester.</p>
        </div>
        <ExpandAllButton allExpanded={allExpanded} onToggleAll={toggleAll} disabled={studentsInClass.length === 0 || Boolean(isLoading) || Boolean(isError)} />
      </div>
      {isLoading ? (
        <div className="space-y-4" aria-busy="true" aria-label="Memuat foto bukti perkembangan">
          {Array.from({ length: Math.min(Math.max(studentsInClass.length, 3), 5) }).map((_, idx) => (
            <div key={idx} className="overflow-hidden rounded-2xl border border-[#E7DFD3] bg-white p-4 shadow-2xs ring-1 ring-slate-100">
              <div className="flex items-center gap-3">
                <div className="size-8 animate-pulse rounded-lg bg-slate-200" />
                <div className="flex-1 space-y-2">
                  <div className="h-4 w-44 animate-pulse rounded-md bg-slate-200" />
                  <div className="h-3 w-28 animate-pulse rounded-md bg-slate-100" />
                </div>
                <div className="h-6 w-28 animate-pulse rounded-full bg-sky-100" />
              </div>
              {idx === 0 && (
                <div className="mt-4 grid gap-3.5 md:grid-cols-3">
                  <div className="h-36 animate-pulse rounded-xl bg-slate-100" />
                  <div className="h-36 animate-pulse rounded-xl bg-slate-100" />
                  <div className="h-36 animate-pulse rounded-xl bg-slate-100" />
                </div>
              )}
            </div>
          ))}
        </div>
      ) : isError ? (
        <div role="alert" className="flex flex-col gap-4 rounded-2xl border border-rose-200 bg-rose-50/80 p-5 text-rose-900 sm:flex-row sm:items-center sm:justify-between">
          <div className="flex items-start gap-3">
            <AlertCircle className="mt-0.5 size-5 shrink-0 text-rose-600" />
            <div>
              <h3 className="text-sm font-bold text-rose-950">Gagal memuat foto bukti kegiatan</h3>
              <p className="mt-0.5 text-xs text-rose-800">{errorMessage || "Terjadi kendala saat mengambil daftar foto dari server. Silakan coba muat ulang."}</p>
            </div>
          </div>
          {onRetry && (
            <button
              type="button"
              onClick={onRetry}
              className="inline-flex min-h-[38px] shrink-0 items-center justify-center gap-1.5 rounded-xl bg-rose-600 px-4 py-2 text-xs font-bold text-white shadow-xs transition duration-150 hover:bg-rose-700"
            >
              <RotateCcw className="size-3.5" /> Coba Muat Ulang
            </button>
          )}
        </div>
      ) : (
      <>
      {elements.length === 0 && (
        <div className="rounded-xl border border-amber-200 bg-amber-50 p-3.5 text-sm text-amber-800">Belum ada kelompok penilaian pada kelas ini. Tambahkan kelompok penilaian di menu Kelas &amp; Rombel.</div>
      )}
      {studentsInClass.map((row, idx) => {
        const studentKey = String(row.enrollment.student_id);
        const totalPhotos = evidences.filter((item) => item.student_id === row.enrollment.student_id).length;
        return (
          <StudentCardShell
            key={studentKey}
            idx={idx}
            studentId={studentKey}
            highlighted={Boolean(focusStudentId && studentKey === focusStudentId)}
            studentName={row.student?.nama ?? "Siswa"}
            nisn={row.student?.nisn}
            expanded={isExpanded(studentKey)}
            onToggle={() => toggle(studentKey)}
            summary={
              <span className="rounded-full bg-sky-100 px-2.5 py-0.5 text-[11px] font-bold text-sky-800">{totalPhotos} Foto Diunggah</span>
            }
          >
            <div className="space-y-5 p-4 sm:p-5">
              {elements.map((element) => {
                const items = evidences.filter((item) => item.student_id === row.enrollment.student_id && String(item.book_id) === String(element.id));
                const key = `${row.enrollment.student_id}-${element.id}`;
                return (
                  <div key={String(element.id)}>
                    <div className="mb-2 flex items-center justify-between">
                      <span className="text-sm font-bold text-slate-800">{element.title}</span>
                      <span className="text-xs font-medium text-slate-500">{items.length}/3 foto</span>
                    </div>
                    <div className="grid gap-3.5 md:grid-cols-3">
                      {items.map((item) => (
                        <div key={String(item.id)} className="rounded-xl border border-slate-200 p-2.5">
                          <EvidenceImage
                            item={item}
                            onPreview={(url) => setPreviewPhoto({ url, caption: item.caption || item.original_name, studentName: row.student?.nama ?? "Siswa", elementTitle: element.title })}
                          />
                          <input
                            defaultValue={item.caption}
                            onBlur={(event) => saveCaption(item, event.target.value)}
                            disabled={isReadOnly}
                            aria-label={`Caption foto kegiatan ${row.student?.nama ?? "siswa"} - ${element.title}`}
                            placeholder="Caption kegiatan anak..."
                            className="mt-2 min-h-[36px] w-full rounded-lg border border-slate-300 px-2.5 py-1 text-xs text-slate-900 disabled:bg-slate-100 disabled:text-slate-500"
                          />
                          <button
                            type="button"
                            onClick={() => setDeletePhotoTarget({ item, studentName: row.student?.nama, elementTitle: element.title })}
                            disabled={isReadOnly}
                            className="mt-1.5 inline-flex min-h-11 items-center gap-1.5 rounded-lg px-2 text-xs font-semibold text-rose-600 transition-colors hover:bg-rose-50 hover:text-rose-700 disabled:cursor-not-allowed disabled:text-slate-400"
                          >
                            <Trash2 className="size-3.5" /> Hapus Foto
                          </button>
                        </div>
                      ))}
                      {items.length < 3 && (
                        <label className={`flex h-36 flex-col items-center justify-center rounded-xl border-2 border-dashed border-sky-200 bg-sky-50/70 text-sm font-bold text-sky-800 transition duration-150 ${isReadOnly ? "cursor-not-allowed opacity-60" : "cursor-pointer hover:bg-sky-100"}`}>
                          {busy === key ? <Loader2 className="mb-1.5 size-5 animate-spin" /> : <ImagePlus className="mb-1.5 size-5" />}
                          Unggah Foto Kegiatan
                          <input type="file" accept="image/jpeg,image/png,image/webp" className="hidden" disabled={!!busy || isReadOnly} onChange={(event) => { const file = event.target.files?.[0]; if (file) upload(row, element.id, file); event.target.value = ""; }} />
                        </label>
                      )}
                    </div>
                  </div>
                );
              })}
            </div>
          </StudentCardShell>
        );
      })}
      </>
      )}
      <Modal
        open={!!previewPhoto}
        title={previewPhoto ? `${previewPhoto.studentName || "Siswa"} · ${previewPhoto.elementTitle || "Foto Kegiatan"}` : "Pratinjau foto bukti perkembangan"}
        onClose={() => setPreviewPhoto(null)}
      >
        {previewPhoto && (
          <div className="space-y-4">
            <div className="flex flex-col items-center justify-center gap-3 rounded-xl bg-slate-900 p-3 sm:p-4">
              {/* eslint-disable-next-line @next/next/no-img-element */}
              <img
                src={previewPhoto.url}
                alt={previewPhoto.caption || "Foto Kegiatan"}
                className="max-h-[70vh] w-auto max-w-full rounded-lg object-contain shadow-xl"
              />
              {previewPhoto.caption && (
                <p className="max-w-full text-center text-sm text-slate-200">{previewPhoto.caption}</p>
              )}
            </div>
            <div className="flex justify-end">
              <button
                type="button"
                onClick={() => setPreviewPhoto(null)}
                className="inline-flex min-h-11 items-center gap-1.5 rounded-xl border border-slate-200 px-4 py-2 text-sm font-semibold text-slate-700 transition duration-150 hover:bg-slate-50"
              >
                Tutup
              </button>
            </div>
          </div>
        )}
      </Modal>

      {/* Konfirmasi Hapus Foto Kegiatan */}
      <Modal open={!!deletePhotoTarget} title="Konfirmasi Hapus Foto Kegiatan" onClose={() => setDeletePhotoTarget(null)}>
        {deletePhotoTarget && (
          <div className="space-y-4">
            <p className="text-sm text-slate-700">
              {`Apakah Anda yakin ingin menghapus foto kegiatan${deletePhotoTarget.item.caption ? ` "${deletePhotoTarget.item.caption}"` : ""} milik ${deletePhotoTarget.studentName || "siswa ini"}?`}
            </p>
            <div className="flex justify-end gap-2">
              <button type="button" onClick={() => setDeletePhotoTarget(null)} className="min-h-11 rounded-xl border border-slate-200 px-4 py-2 text-sm font-medium text-slate-700 transition duration-150 hover:bg-slate-50">
                Batal
              </button>
              <button
                type="button"
                onClick={async () => {
                  await remove(deletePhotoTarget.item.id);
                  setDeletePhotoTarget(null);
                }}
                className="min-h-11 rounded-xl bg-rose-600 px-4 py-2 text-sm font-semibold text-white transition duration-150 hover:bg-rose-700 disabled:opacity-60"
              >
                Ya, Hapus Foto
              </button>
            </div>
          </div>
        )}
      </Modal>
    </div>
  );
}

type NarrativeSectionProps = {
  isReadOnly?: boolean;
  studentsInClass: { enrollment: Enrollment; student?: Student }[];
  narratives: NarrativeItem[];
  activeElements: ActiveNarrativeElement[];
  defaultNarratives: DefaultNarrativesMap;
  focusStudentId?: string;
  onGenerate: (
    row: { enrollment: Enrollment; student?: Student },
    options?: { use_ai?: boolean; teacher_notes?: string; tone?: string }
  ) => Promise<void>;
  onSave: (id: EntityId, text: string) => Promise<void>;
  onSaveManual: (args: {
    studentId: EntityId;
    enrollmentId: EntityId;
    bookId: EntityId;
    finalText: string;
  }) => Promise<void>;
  onReset: (id: EntityId) => Promise<void>;
  generating: boolean;
};

function NarrativeSection({
  isReadOnly,
  studentsInClass,
  narratives,
  activeElements,
  defaultNarratives,
  focusStudentId,
  onGenerate,
  onSave,
  onSaveManual,
  onReset,
  generating,
}: NarrativeSectionProps) {
  const [anecdotes, setAnecdotes] = useState<Record<string, string>>({});
  const [showAIOptions, setShowAIOptions] = useState<Record<string, boolean>>({});
  const [drafts, setDrafts] = useState<Record<string, string>>({});
  const [savingKey, setSavingKey] = useState<string | null>(null);
  const { isExpanded, toggle, toggleAll, allExpanded } = useCollapsibleStudents(studentsInClass, focusStudentId);

  const clearDraft = (draftKey: string) => {
    setDrafts((prev) => {
      if (!(draftKey in prev)) return prev;
      const next = { ...prev };
      delete next[draftKey];
      return next;
    });
  };

  const handleSaveCard = async (
    draftKey: string,
    row: { enrollment: Enrollment; student?: Student },
    bookId: EntityId,
    narrative: NarrativeItem | undefined,
    value: string,
  ) => {
    if (isReadOnly || savingKey === draftKey) return;
    setSavingKey(draftKey);
    try {
      if (narrative?.id) {
        await onSave(narrative.id, value);
      } else {
        await onSaveManual({
          studentId: row.enrollment.student_id,
          enrollmentId: getEntityId(row.enrollment),
          bookId,
          finalText: value,
        });
      }
      clearDraft(draftKey);
    } catch {
      // Error surfaced via toast; preserve unsaved draft text.
    } finally {
      setSavingKey((prev) => (prev === draftKey ? null : prev));
    }
  };

  const handleResetCard = async (draftKey: string, narrativeId: EntityId) => {
    if (isReadOnly || savingKey === draftKey) return;
    setSavingKey(draftKey);
    try {
      await onReset(narrativeId);
      clearDraft(draftKey);
    } catch {
      // Error surfaced via toast.
    } finally {
      setSavingKey((prev) => (prev === draftKey ? null : prev));
    }
  };

  const handleGenerateStudent = async (
    row: { enrollment: Enrollment; student?: Student },
    options?: { use_ai?: boolean; teacher_notes?: string; tone?: string },
  ) => {
    if (isReadOnly) return;
    const studentId = String(row.enrollment.student_id);
    try {
      await onGenerate(row, options);
      setDrafts((prev) => {
        const prefix = `${studentId}:`;
        if (!Object.keys(prev).some((k) => k.startsWith(prefix))) return prev;
        const next: Record<string, string> = {};
        for (const [k, v] of Object.entries(prev)) {
          if (!k.startsWith(prefix)) next[k] = v;
        }
        return next;
      });
    } catch {
      // Error surfaced via toast.
    }
  };

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h2 className="text-lg sm:text-xl font-bold text-slate-900">Narasi Perkembangan Siswa</h2>
          <p className="mt-0.5 text-sm text-slate-600">
            Tulis narasi langsung pada tiap elemen, buat otomatis dari capaian indikator, atau gunakan AI Co-Pilot.
          </p>
        </div>
        <ExpandAllButton allExpanded={allExpanded} onToggleAll={toggleAll} disabled={studentsInClass.length === 0} />
      </div>
      {studentsInClass.map((row, idx) => {
        const studentId = String(row.enrollment.student_id);
        const studentNarratives = narratives.filter((item) => String(item.student_id) === studentId);
        const narrativeByBookId = new Map<string, NarrativeItem>();
        studentNarratives.forEach((item) => {
          const bid = String(item.book_id ?? item.book?.id ?? "");
          if (bid) narrativeByBookId.set(bid, item);
        });
        const activeBookIdSet = new Set(activeElements.map((el) => String(el.book_id)));
        const cards: {
          bookId: EntityId;
          title: string;
          narrative?: NarrativeItem;
          defaultText: string;
        }[] = activeElements.map((el) => {
          const bid = String(el.book_id);
          return {
            bookId: el.book_id,
            title: el.title,
            narrative: narrativeByBookId.get(bid),
            defaultText: defaultNarratives[studentId]?.[bid] ?? "",
          };
        });
        studentNarratives.forEach((item) => {
          const bid = String(item.book_id ?? item.book?.id ?? "");
          if (!bid || !activeBookIdSet.has(bid)) {
            cards.push({
              bookId: item.book_id ?? item.book?.id ?? item.id,
              title: item.book?.title ?? "Elemen",
              narrative: item,
              defaultText: bid ? (defaultNarratives[studentId]?.[bid] ?? "") : "",
            });
          }
        });

        const hasAIOptions = !!showAIOptions[studentId];
        const filledCount = cards.filter((card) => Boolean(card.narrative?.final_text?.trim())).length;

        return (
          <StudentCardShell
            key={studentId}
            idx={idx}
            studentId={studentId}
            highlighted={Boolean(focusStudentId && studentId === focusStudentId)}
            studentName={row.student?.nama ?? "Siswa"}
            nisn={row.student?.nisn}
            expanded={isExpanded(studentId)}
            onToggle={() => toggle(studentId)}
            summary={
              <span className="rounded-full bg-violet-100 px-2.5 py-0.5 text-[11px] font-bold text-violet-800">
                {cards.length > 0 ? `${filledCount}/${cards.length} Narasi Terisi` : `${filledCount} Narasi Terisi`}
              </span>
            }
            actions={
              <>
                <button
                  type="button"
                  disabled={generating || isReadOnly}
                  onClick={(event) => {
                    event.stopPropagation();
                    void handleGenerateStudent(row, { use_ai: false });
                  }}
                  className="inline-flex min-h-[36px] items-center gap-1.5 rounded-xl border border-slate-300 bg-white px-3.5 py-1.5 text-xs font-bold text-slate-700 transition duration-150 hover:bg-slate-50 disabled:opacity-50"
                  title="Generate standar berbasis aturan capaian"
                >
                  <Sparkles className="size-3.5 text-slate-500" /> Narasi Standar
                </button>
                <button
                  type="button"
                  disabled={generating || isReadOnly}
                  onClick={(event) => { event.stopPropagation(); setShowAIOptions((prev) => ({ ...prev, [studentId]: !prev[studentId] })); }}
                  className="inline-flex min-h-[36px] items-center gap-1.5 rounded-xl bg-[#C2410C] px-3.5 py-1.5 text-xs font-bold text-white shadow-2xs transition duration-150 hover:bg-[#9A3412] disabled:opacity-50"
                >
                  <Bot className="size-3.5" /> AI Co-Pilot
                </button>
              </>
            }
          >
            <div className="p-4 sm:p-5">
            {hasAIOptions && (
              <div className="mb-4 rounded-xl border border-indigo-200 bg-indigo-50/50 p-3.5 text-xs text-slate-800">
                <div className="mb-1.5 flex items-center gap-1.5 font-bold text-indigo-950 text-sm">
                  <MessageSquare className="size-4 text-indigo-600" />
                  <span>Catatan Observasi Anekdot Guru (Opsional)</span>
                </div>
                <textarea
                  value={anecdotes[studentId] || ""}
                  onChange={(e) => setAnecdotes((prev) => ({ ...prev, [studentId]: e.target.value }))}
                  disabled={isReadOnly}
                  placeholder="Contoh: Ananda sangat senang saat bermain air dan sabun, terbiasa berbagi mainan puzzle dengan temannya..."
                  className="w-full rounded-xl border border-indigo-200 bg-white p-3 text-sm leading-relaxed text-slate-900 placeholder-slate-400 outline-none focus:border-[#C2410C] disabled:bg-slate-100 disabled:text-slate-500"
                  rows={3}
                />
                <div className="mt-2.5 flex justify-end">
                  <button
                    type="button"
                    disabled={generating || isReadOnly}
                    onClick={() => {
                      void handleGenerateStudent(row, {
                        use_ai: true,
                        teacher_notes: anecdotes[studentId] || "",
                        tone: "warm_encouraging",
                      });
                    }}
                    className="inline-flex min-h-[36px] items-center gap-1.5 rounded-xl bg-indigo-700 px-3.5 py-1.5 text-xs font-bold text-white transition duration-150 hover:bg-indigo-800 disabled:opacity-50"
                  >
                    {generating ? <Loader2 className="size-3.5 animate-spin" /> : <Sparkles className="size-3.5" />}
                    Buat Narasi dengan AI Co-Pilot
                  </button>
                </div>
              </div>
            )}

            {cards.length === 0 ? (
              <p className="rounded-xl bg-slate-50 p-3.5 text-sm text-slate-600">
                Belum ada elemen narasi aktif untuk kelas dan semester ini. Pastikan kelompok penilaian kelas sudah diatur.
              </p>
            ) : (
              <div className="space-y-4">
                {cards.map((card) => {
                  const bookKey = String(card.bookId);
                  const draftKey = `${studentId}:${bookKey}`;
                  const narrative = card.narrative;
                  const serverText = narrative?.final_text ?? "";
                  const currentValue = draftKey in drafts ? drafts[draftKey] : serverText;
                  const isDirty = draftKey in drafts && drafts[draftKey] !== serverText;
                  const isCardSaving = savingKey === draftKey;
                  const autoPreviewText = narrative?.generated_text?.trim() || card.defaultText.trim();

                  return (
                    <div key={draftKey} className="rounded-xl border border-[#E7DFD3] bg-white p-3.5 sm:p-4">
                      <div className="mb-1.5 flex flex-wrap items-center justify-between gap-2 text-xs font-bold uppercase tracking-wide text-slate-700">
                        <span>{card.title}</span>
                        <div className="flex flex-wrap items-center gap-1.5">
                          {narrative?.status === "needs_narrative" && (
                            <span className="rounded-full border border-amber-300 bg-amber-100 px-2.5 py-0.5 text-[11px] font-bold normal-case text-amber-900">
                              Perlu Narasi (Belum Ada Aturan Nilai)
                            </span>
                          )}
                          {narrative?.manually_edited && (
                            <span className="rounded-full border border-amber-200 bg-amber-50 px-2 py-0.5 text-[11px] font-bold normal-case text-amber-800">
                              Diedit guru
                            </span>
                          )}
                          {isDirty && (
                            <span className="rounded-full border border-sky-200 bg-sky-50 px-2 py-0.5 text-[11px] font-bold normal-case text-sky-800">
                              Belum disimpan
                            </span>
                          )}
                        </div>
                      </div>
                      {narrative?.status === "needs_narrative" && (narrative.unmapped_items?.length ?? 0) > 0 && (
                        <div className="mb-2 rounded-xl border border-amber-200 bg-amber-50/70 px-3 py-2 text-xs text-amber-900">
                          <span className="font-semibold">Indikator belum terpetakan:</span>{" "}
                          {narrative.unmapped_items!.join(", ")}
                        </div>
                      )}
                      <textarea
                        id={`narrative-${studentId}-${bookKey}`}
                        value={currentValue}
                        onChange={(e) => setDrafts((prev) => ({ ...prev, [draftKey]: e.target.value }))}
                        disabled={isReadOnly}
                        placeholder="Tulis narasi perkembangan elemen ini secara langsung, atau klik Narasi Standar..."
                        className="min-h-28 w-full rounded-xl border border-slate-300 p-3 text-sm leading-relaxed text-slate-900 placeholder:text-slate-400 outline-none transition duration-150 focus:border-[#C2410C] disabled:bg-slate-100 disabled:text-slate-500"
                      />
                      <div className="mt-2 flex flex-wrap items-center gap-2">
                        <button
                          type="button"
                          onClick={() => {
                            void handleSaveCard(draftKey, row, card.bookId, narrative, currentValue);
                          }}
                          disabled={isReadOnly || isCardSaving}
                          className="inline-flex min-h-[36px] items-center gap-1.5 rounded-xl border border-emerald-300 bg-emerald-50 px-3.5 py-1.5 text-xs font-bold text-emerald-800 transition duration-150 hover:bg-[#FFEDD5] disabled:cursor-not-allowed disabled:opacity-50"
                        >
                          {isCardSaving ? <Loader2 className="size-3.5 animate-spin" /> : <Save className="size-3.5" />}
                          Simpan Narasi
                        </button>
                        {narrative?.id && (narrative.manually_edited || Boolean(narrative.final_text?.trim())) && (
                          <button
                            type="button"
                            onClick={() => {
                              void handleResetCard(draftKey, narrative.id);
                            }}
                            disabled={isReadOnly || isCardSaving}
                            title="Hapus edit manual agar rapor memakai kembali narasi otomatis dari indikator."
                            className="inline-flex min-h-[36px] items-center gap-1.5 rounded-xl border border-slate-300 bg-white px-3.5 py-1.5 text-xs font-bold text-slate-700 transition duration-150 hover:bg-slate-50 disabled:cursor-not-allowed disabled:opacity-50"
                          >
                            <RotateCcw className="size-3.5 text-slate-500" /> Kembalikan ke Default
                          </button>
                        )}
                      </div>
                      <details className="mt-2 text-xs text-slate-600">
                        <summary className="cursor-pointer font-medium">Lihat teks otomatis awal</summary>
                        {autoPreviewText ? (
                          <p className="mt-1.5 rounded-xl bg-slate-50 p-2.5 leading-relaxed text-slate-700">{autoPreviewText}</p>
                        ) : (
                          <p className="mt-1.5 rounded-xl bg-slate-50 p-2.5 leading-relaxed italic text-slate-500">
                            Belum ada teks otomatis (nilai indikator belum diisi). Anda tetap dapat menulis narasi manual di atas.
                          </p>
                        )}
                      </details>
                    </div>
                  );
                })}
              </div>
            )}
            </div>
          </StudentCardShell>
        );
      })}
    </div>
  );
}

type AttendanceDraftKey = "present_days" | "sick_days" | "permission_days" | "absent_days";

const attendanceFields: { key: AttendanceDraftKey; label: string; tone: string }[] = [
  { key: "sick_days", label: "Sakit", tone: "border-sky-200 bg-sky-50/60 text-sky-900 focus:border-sky-500 focus:bg-white" },
  { key: "permission_days", label: "Izin", tone: "border-amber-200 bg-amber-50/60 text-amber-900 focus:border-amber-500 focus:bg-white" },
  { key: "absent_days", label: "Alpa", tone: "border-rose-200 bg-rose-50/60 text-rose-900 focus:border-rose-500 focus:bg-white" },
];

type NotesAttendanceCardProps = {
  idx: number;
  highlighted?: boolean;
  expanded: boolean;
  onToggle: () => void;
  studentName: string;
  nisn?: string | null;
  studentId: EntityId;
  enrollmentId: EntityId;
  attendance?: AttendanceItem;
  note?: ReportNoteItem;
  reflection?: ParentReflectionItem;
  isReadOnly: boolean;
  hideParentReflection?: boolean;
  isSavingNote: boolean;
  isSavingReflection: boolean;
  noteError?: string | null;
  reflectionError?: string | null;
  onAttendanceSave: NotesAttendanceViewProps["onAttendanceSave"];
  onNoteSave: NotesAttendanceViewProps["onNoteSave"];
  onParentReflectionSave: NotesAttendanceViewProps["onParentReflectionSave"];
  onParentReflectionConfirm: NotesAttendanceViewProps["onParentReflectionConfirm"];
};

function NotesAttendanceCard({
  idx,
  highlighted,
  expanded,
  onToggle,
  studentName,
  nisn,
  studentId,
  enrollmentId,
  attendance,
  note,
  reflection,
  isReadOnly,
  hideParentReflection,
  isSavingNote,
  isSavingReflection,
  noteError,
  reflectionError,
  onAttendanceSave,
  onNoteSave,
  onParentReflectionSave,
  onParentReflectionConfirm,
}: NotesAttendanceCardProps) {
  const noteRef = useRef<HTMLTextAreaElement>(null);
  const reflectionRef = useRef<HTMLTextAreaElement>(null);
  const attendanceRefs = useRef<Partial<Record<AttendanceDraftKey, HTMLInputElement | null>>>({});
  const [draftDirty, setDraftDirty] = useState(false);
  const [justSaved, setJustSaved] = useState(false);

  const isSaving = isSavingNote || isSavingReflection;
  const hasError = Boolean(noteError || reflectionError);
  const saveStatus: AutosaveState = isSaving ? "saving" : hasError ? "error" : justSaved && !draftDirty ? "saved" : "idle";
  const noteId = `note-${studentId}`;
  const reflectionId = `parent-reflection-${studentId}`;

  const markDirty = () => { setDraftDirty(true); setJustSaved(false); };

  const handleSave = async () => {
    if (isReadOnly || isSaving) return;
    // Fall back to persisted values when the card body is collapsed (refs are unmounted).
    const noteValue = noteRef.current?.value ?? note?.homeroom_comment ?? "";
    const reflectionValue = reflectionRef.current?.value ?? reflection?.reflection ?? "";

    // One unified save: note, reflection (when present/changed) and any edited attendance.
    const saveTasks: Promise<void>[] = [onNoteSave(studentId, enrollmentId, noteValue)];
    if (reflectionValue.trim() !== "" || reflectionValue !== (reflection?.reflection ?? "")) {
      saveTasks.push(onParentReflectionSave(studentId, enrollmentId, reflectionValue));
    }

    attendanceFields.forEach(({ key }) => {
      const input = attendanceRefs.current[key];
      if (!input) return;
      const value = Number(input.value);
      if (Number.isFinite(value) && value !== (attendance?.[key] ?? 0)) {
        onAttendanceSave(studentId, enrollmentId, key, value);
      }
    });

    const results = await Promise.allSettled(saveTasks);
    if (results.every((result) => result.status === "fulfilled")) {
      setDraftDirty(false);
      setJustSaved(true);
    }
  };

  const handleConfirm = async () => {
    if (isReadOnly || isSaving) return;
    const reflectionValue = reflectionRef.current?.value ?? reflection?.reflection ?? "";
    if (reflectionValue.trim() !== "" && reflectionValue !== (reflection?.reflection ?? "")) {
      await onParentReflectionSave(studentId, enrollmentId, reflectionValue);
    }
    await onParentReflectionConfirm(studentId, reflection?.id);
  };

  const attendanceDisplay = (key: AttendanceDraftKey) => attendanceRefs.current[key]?.value ?? String(attendance?.[key] ?? 0);
  const noteFilled = Boolean((noteRef.current?.value ?? note?.homeroom_comment ?? "").trim());
  const summary = (
    <>
      <span className="text-[11px] font-semibold text-slate-600">
        Sakit: {attendanceDisplay("sick_days")} · Izin: {attendanceDisplay("permission_days")} · Alpa: {attendanceDisplay("absent_days")}
      </span>
      <span className={`rounded-full px-2.5 py-0.5 text-[11px] font-bold ${noteFilled ? "bg-emerald-100 text-emerald-800" : "bg-slate-100 text-slate-600"}`}>
        {noteFilled ? "✓ Catatan Terisi" : "Catatan Kosong"}
      </span>
    </>
  );
  const actions = (
    <>
      {attendanceFields.map(({ key, label, tone }) => (
        <label key={key} className="flex items-center gap-1.5">
          <span className="text-[11px] font-bold uppercase tracking-wide text-slate-600">{label}</span>
          <input
            ref={(element) => { attendanceRefs.current[key] = element; }}
            type="number"
            min={0}
            inputMode="numeric"
            disabled={isReadOnly}
            defaultValue={attendance?.[key] ?? 0}
            onChange={markDirty}
            onBlur={(event) => {
              const value = Number(event.target.value);
              if (Number.isFinite(value) && value !== (attendance?.[key] ?? 0)) {
                onAttendanceSave(studentId, enrollmentId, key, value);
              }
            }}
            aria-label={`${label} ${studentName}`}
            className={`min-h-[38px] w-16 rounded-xl border px-2 py-1 text-right text-sm font-bold tabular-nums transition duration-150 focus:outline-none disabled:cursor-not-allowed disabled:opacity-60 ${tone}`}
          />
        </label>
      ))}
      <button
        type="button"
        onClick={(event) => { event.stopPropagation(); void handleSave(); }}
        disabled={isSaving || isReadOnly}
        title="Simpan catatan, refleksi, dan kehadiran"
        className="inline-flex min-h-[40px] shrink-0 items-center gap-2 rounded-xl bg-violet-600 px-4 py-2 text-sm font-bold text-white shadow-2xs transition duration-150 hover:bg-violet-700 disabled:cursor-not-allowed disabled:opacity-50"
      >
        {isSaving ? <Loader2 className="size-4 animate-spin" /> : <Save className="size-4" />}
        Simpan
      </button>
      <AutosaveStatus status={saveStatus} onRetry={() => { void handleSave(); }} onReload={() => window.location.reload()} showText />
    </>
  );

  return (
    <StudentCardShell idx={idx} studentId={String(studentId)} highlighted={highlighted} studentName={studentName} nisn={nisn} expanded={expanded} onToggle={onToggle} summary={summary} actions={actions}>
      <div className="grid grid-cols-1 gap-4 p-4 sm:p-5 lg:grid-cols-12">
        <div className={hideParentReflection ? "lg:col-span-12" : "lg:col-span-7"}>
          <label htmlFor={noteId} className="mb-1.5 flex items-center gap-1.5 text-sm font-bold text-slate-800">
            <MessageSquare className="size-4 text-violet-600" /> Catatan Wali Kelas
          </label>
          <textarea
            id={noteId}
            ref={noteRef}
            rows={4}
            defaultValue={note?.homeroom_comment ?? ""}
            disabled={isReadOnly}
            onChange={markDirty}
            placeholder="Tulis catatan wali kelas..."
            aria-invalid={noteError ? true : undefined}
            aria-describedby={noteError ? `${noteId}-error` : undefined}
            className="min-h-[110px] w-full resize-y rounded-xl border border-slate-200 bg-slate-50/70 px-3.5 py-2.5 text-sm leading-relaxed text-slate-900 transition duration-150 placeholder:text-slate-400 focus:border-violet-500 focus:bg-white focus:outline-none disabled:cursor-not-allowed disabled:opacity-70"
          />
          <FieldError id={`${noteId}-error`} message={noteError} />
        </div>

        {!hideParentReflection && (
        <div className="lg:col-span-5">
          <div className="mb-1.5 flex flex-wrap items-center justify-between gap-2">
            <label htmlFor={reflectionId} className="inline-flex items-center gap-1.5 text-sm font-bold text-slate-800">
              <MessageSquare className="size-4 text-fuchsia-600" /> Refleksi Orang Tua
            </label>
            <div className="flex items-center gap-2">
              <span className={`rounded-full px-2.5 py-0.5 text-[11px] font-bold ${reflection?.status === "confirmed" ? "bg-emerald-100 text-emerald-800" : "bg-slate-100 text-slate-700"}`}>
                {reflection?.status === "confirmed" ? "Terkonfirmasi" : "Draft"}
              </span>
              {reflection?.id && reflection.status !== "confirmed" && !isReadOnly ? (
                <button
                  type="button"
                  onClick={() => { void handleConfirm(); }}
                  disabled={isSaving}
                  className="inline-flex min-h-9 items-center gap-1 rounded-lg border border-emerald-300 bg-emerald-50 px-2.5 text-[11px] font-bold text-emerald-800 transition duration-150 hover:bg-[#FFEDD5] disabled:cursor-not-allowed disabled:opacity-50"
                >
                  <Check className="size-3.5" /> Konfirmasi
                </button>
              ) : null}
            </div>
          </div>
          <textarea
            id={reflectionId}
            ref={reflectionRef}
            rows={4}
            defaultValue={reflection?.reflection ?? ""}
            disabled={isReadOnly}
            onChange={markDirty}
            placeholder="Tulis refleksi/umpan balik orang tua..."
            aria-invalid={reflectionError ? true : undefined}
            aria-describedby={reflectionError ? `${reflectionId}-error` : undefined}
            className="min-h-[110px] w-full resize-y rounded-xl border border-slate-200 bg-slate-50/70 px-3.5 py-2.5 text-sm leading-relaxed text-slate-900 transition duration-150 placeholder:text-slate-400 focus:border-fuchsia-500 focus:bg-white focus:outline-none disabled:cursor-not-allowed disabled:opacity-70"
          />
          <FieldError id={`${reflectionId}-error`} message={reflectionError} />
        </div>
        )}
      </div>
    </StudentCardShell>
  );
}

function NotesAttendanceView({ isReadOnly, hideParentReflection, studentsInClass, attendances, reportNotes, parentReflections, focusStudentId, onAttendanceSave, onNoteSave, onParentReflectionSave, onParentReflectionConfirm, savingNotes, savingReflections, noteErrors, reflectionErrors }: NotesAttendanceViewProps) {
  const { isExpanded, toggle, toggleAll, allExpanded } = useCollapsibleStudents(studentsInClass, focusStudentId);
  return (
    <div className="w-full space-y-5">
      <div className="mb-4 flex flex-wrap items-end justify-between gap-3 border-b border-slate-200 pb-3.5">
        <div>
          <h2 className="text-lg sm:text-xl font-bold text-slate-900">Catatan &amp; Absensi</h2>
          <p className="mt-0.5 text-xs font-semibold uppercase tracking-wide text-violet-700">
            {hideParentReflection ? "Isi data kehadiran dan catatan wali kelas" : "Isi data kehadiran, catatan wali kelas, dan refleksi orang tua"}
          </p>
        </div>
        <ExpandAllButton allExpanded={allExpanded} onToggleAll={toggleAll} disabled={studentsInClass.length === 0} />
      </div>

      {studentsInClass.length === 0 ? (
        <GradeEmptyState
          title="Belum ada siswa di kelas ini"
          description="Data kehadiran, catatan wali kelas, dan refleksi orang tua akan muncul setelah siswa ditambahkan ke kelas."
        />
      ) : (
        <div className="space-y-4">
          {studentsInClass.map((row, idx) => {
            const studentId = getEntityId(row.student!);
            const enrollmentId = getEntityId(row.enrollment!);
            return (
              <NotesAttendanceCard
                key={studentId}
                idx={idx}
                highlighted={Boolean(focusStudentId && String(studentId) === focusStudentId)}
                expanded={isExpanded(String(studentId))}
                onToggle={() => toggle(String(studentId))}
                studentName={row.student!.nama}
                nisn={row.student!.nisn}
                studentId={studentId}
                enrollmentId={enrollmentId}
                attendance={attendances.find((item) => item.student_id === studentId)}
                note={reportNotes.find((item) => item.student_id === studentId)}
                reflection={parentReflections.find((item) => item.student_id === studentId)}
                isReadOnly={isReadOnly}
                hideParentReflection={hideParentReflection}
                isSavingNote={savingNotes.has(studentId)}
                isSavingReflection={savingReflections.has(studentId)}
                noteError={noteErrors[studentId]}
                reflectionError={reflectionErrors[studentId]}
                onAttendanceSave={onAttendanceSave}
                onNoteSave={onNoteSave}
                onParentReflectionSave={onParentReflectionSave}
                onParentReflectionConfirm={onParentReflectionConfirm}
              />
            );
          })}
        </div>
      )}

      <div className="flex items-center justify-center gap-2 rounded-xl border border-violet-200 bg-violet-50/80 px-4 py-2.5 text-sm font-semibold text-violet-900">
        <div className="flex size-5 items-center justify-center rounded-full bg-violet-200">
          <Check className="size-3.5 text-violet-800" />
        </div>
        {isReadOnly
          ? "Mode baca saja: data arsip tahun ajaran ini hanya dapat dilihat, tidak diubah."
          : "Absensi tersimpan otomatis saat kursor berpindah. Klik Simpan untuk menyimpan catatan wali kelas dan refleksi orang tua sekaligus."}
      </div>
    </div>
  );
}
