"use client";

import Link from "next/link";
import { useMemo, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { api } from "@/lib/api/client";
import { auth, getRoleLabel, isAdminLike, type CanonicalRole } from "@/lib/auth";
import {
  formatScheduleClock,
  getDayLabel,
  getJenjangSummary,
  getTodayIsoDayOfWeek,
} from "@/lib/jenjang";
import type { EntityId, ListResponse } from "@/types/api";
import type { ClassSchedule, ParentStudentLink, TeachingAssignment } from "@/types/academic_ops";
import type { ClassItem } from "@/types/class";
import { subjectLabel } from "@/types/subject";
import { teacherDisplayName } from "@/types/teacher";
import { useSchool } from "@/context/school-context";
import {
  AlertTriangle,
  ArrowRight,
  Award,
  BookOpenCheck,
  Briefcase,
  Building2,
  CalendarClock,
  CalendarDays,
  CheckCircle2,
  ClipboardCheck,
  Clock,
  FileCheck2,
  GraduationCap,
  HeartPulse,
  Info,
  Link2,
  Lock,
  MapPin,
  RefreshCw,
  ShieldAlert,
  TrendingUp,
  UserCog,
  Users,
} from "lucide-react";

type RoleScope = "admin" | "homeroom_teacher" | "non_homeroom_teacher";

type SchoolProfileCompleteness = {
  complete: boolean;
  filled_count: number;
  total_required: number;
  missing_fields: string[];
  has_npsn_or_nsm: boolean;
  has_principal_name: boolean;
  has_report_date: boolean;
  has_headmaster_sign: boolean;
  has_school_stamp: boolean;
};

type AdminKPIs = {
  active_students: number;
  active_classes: number;
  ready_reports: number;
  finalized_reports: number;
  incomplete_students: number;
  school_profile: SchoolProfileCompleteness;
};

type TeacherKPIs = {
  assigned_classes: Array<{
    class_id: EntityId;
    class_name: string;
    level: string;
    student_count: number;
  }>;
  students: number;
  grades_ready_students: number;
  grades_pct: number;
  support_ready_students: number;
  health_ready_students: number;
  attendance_note_ready_students: number;
  narratives_ready_students: number;
  ready_reports: number;
  finalized_reports: number;
  incomplete_students: number;
};

type CapaianDistribution = {
  bb: number;
  mb: number;
  bsh: number;
  bsb: number;
  total: number;
};

type ClassCompletenessItem = {
  class_id: EntityId;
  class_name: string;
  level: string;
  homeroom_teacher_id?: EntityId | null;
  homeroom_teacher_name?: string;
  total_students: number;
  ready_students?: number;
  grades_ready_students?: number;
  finalized_students?: number;
  has_assessment_groups?: boolean;
  grade_pct: number;
  evidence_pct?: number;
  health_pct?: number;
  attendance_pct: number;
  report_note_pct: number;
  narrative_pct?: number;
  completeness_pct: number;
  status?: string;
};

type StudentChecklistItem = {
  student_id: EntityId;
  student_name: string;
  class_id: EntityId;
  class_name: string;
  nisn?: string;
  complete: boolean;
  finalized: boolean;
  completeness_pct: number;
  required_grades?: number;
  completed_grades?: number;
  checks: {
    grades: boolean;
    evidence: boolean;
    health: boolean;
    attendance: boolean;
    report_note: boolean;
    narratives: boolean;
  };
  missing_chips: string[];
  primary_missing_tab: "grades" | "health" | "notes" | "narratives";
};

type ReminderItem = {
  code: string;
  severity: string;
  title: string;
  description: string;
  count: number;
  action_href: string;
  action_label: string;
};

type DashboardSummary = {
  role_scope?: RoleScope;
  academic_year?: string;
  semester?: number;
  totals: {
    students: number;
    classes: number;
    grades: number;
    attendances: number;
    report_notes: number;
    subjects_without_teacher: number;
    incomplete_students: number;
    ready_students?: number;
    finalized_students?: number;
  };
  admin_kpis?: AdminKPIs;
  teacher_kpis?: TeacherKPIs;
  semester_trends: Array<{
    academic_year: string;
    semester: number;
    avg_final: number;
    count: number;
  }>;
  capaian_distribution?: CapaianDistribution;
  class_completeness: ClassCompletenessItem[];
  students_checklist?: StudentChecklistItem[];
  reminders?: ReminderItem[];
  recommendations: string[];
};

function progressTone(pct: number): string {
  if (pct >= 80) return "bg-emerald-600";
  if (pct >= 50) return "bg-amber-500";
  return "bg-rose-500";
}

function classStatusBadge(status?: string, pct?: number) {
  const normalized = (status ?? "").toLowerCase();
  if (normalized === "siap" || normalized === "ready" || normalized === "lengkap" || (pct ?? 0) >= 100) {
    return { label: "Siap Cetak", cls: "border-emerald-200 bg-emerald-50 text-emerald-800" };
  }
  if (normalized === "final" || normalized === "finalized") {
    return { label: "Final", cls: "border-indigo-200 bg-indigo-50 text-indigo-800" };
  }
  if ((pct ?? 0) > 0) {
    return { label: "Dalam Proses", cls: "border-amber-200 bg-amber-50 text-amber-800" };
  }
  return { label: "Belum Diisi", cls: "border-rose-200 bg-rose-50 text-rose-800" };
}

export default function DashboardPage() {
  const { selectedSchoolId, schoolProfile, schoolJenjang, isSdSmpSma } = useSchool();
  const role = auth.getRole();
  const username = auth.getUsername();
  const [checklistFilter, setChecklistFilter] = useState<"incomplete" | "all">("incomplete");

  const isSuperAdmin = role === "super_admin";
  const schoolQuery =
    isSuperAdmin && selectedSchoolId
      ? `?school_id=${encodeURIComponent(selectedSchoolId)}`
      : "";
  const schoolAmp =
    isSuperAdmin && selectedSchoolId
      ? `&school_id=${encodeURIComponent(selectedSchoolId)}`
      : "";

  const isStaffDashboard =
    role === "super_admin" ||
    role === "admin" ||
    role === "kepsek" ||
    role === "wali_kelas" ||
    role === "guru_mapel";

  const summaryQuery = useQuery({
    queryKey: ["dashboard", "summary", selectedSchoolId, role ?? "", username ?? ""],
    enabled: isStaffDashboard,
    queryFn: async () =>
      (await api.get<{ data: DashboardSummary }>(`/dashboard/summary${schoolQuery}`)).data.data,
  });

  // Schedules query for teacher, student, and parent dashboards
  const needsScheduleWidget =
    role === "wali_kelas" ||
    role === "guru_mapel" ||
    role === "siswa" ||
    role === "orang_tua";

  const schedulesQuery = useQuery({
    queryKey: ["dashboard", "schedules", selectedSchoolId, role ?? "", username ?? ""],
    enabled: needsScheduleWidget,
    queryFn: async () =>
      (await api.get<ListResponse<ClassSchedule>>(`/schedules?offset=0&limit=200${schoolAmp}`)).data
        .data ?? [],
  });

  const assignmentsQuery = useQuery({
    queryKey: ["dashboard", "teaching-assignments", selectedSchoolId, role ?? "", username ?? ""],
    enabled: role === "guru_mapel" || role === "siswa",
    queryFn: async () =>
      (
        await api.get<ListResponse<TeachingAssignment>>(
          `/teaching-assignments?offset=0&limit=200&is_active=true${schoolAmp}`,
        )
      ).data.data ?? [],
  });

  const studentClassesQuery = useQuery({
    queryKey: ["dashboard", "student-classes", role ?? "", username ?? ""],
    enabled: role === "siswa",
    queryFn: async () =>
      (await api.get<ListResponse<ClassItem>>("/classes?offset=0&limit=50")).data.data ?? [],
  });

  const parentLinksQuery = useQuery({
    queryKey: ["dashboard", "parent-links-me", username ?? ""],
    enabled: role === "orang_tua",
    queryFn: async () =>
      (await api.get<{ data: ParentStudentLink[] }>("/parent-links/me")).data.data ?? [],
  });

  const data = summaryQuery.data;
  const activeAY = data?.academic_year ?? "";
  const activeSem = data?.semester ?? 0;

  const termQuerySuffix = useMemo(() => {
    const params = new URLSearchParams();
    if (activeAY) params.set("academic_year", activeAY);
    if (activeSem > 0) params.set("semester", String(activeSem));
    const q = params.toString();
    return q ? `&${q}` : "";
  }, [activeAY, activeSem]);

  const subtitleByRole: Record<CanonicalRole, string> = {
    super_admin: "Pantau kesiapan akademik lintas satuan pendidikan dan kelengkapan rapor.",
    admin: "Pantau kesiapan rapor seluruh rombel, penugasan guru, jadwal, dan kelengkapan sekolah.",
    kepsek: "Ringkasan supervisi keterisian nilai, kesiapan rapor per rombel, dan operasional sekolah.",
    wali_kelas: "Pantau progres kelengkapan nilai, kehadiran, dan jadwal kelas ampuan Anda.",
    guru_mapel: "Ringkasan mata pelajaran yang diampu dan jadwal mengajar pekan ini.",
    siswa: "Pantau jadwal pelajaran harian, daftar mata pelajaran, dan akses rapor semester.",
    orang_tua: "Pantau anak tertaut, jadwal pelajaran kelas, dan rapor resmi semester.",
  };

  return (
    <div className="space-y-6">
      {/* Clean Academic Header (no gradient slop, no kicker) */}
      <header className="flex flex-col gap-3 rounded-2xl border border-slate-200 bg-white px-6 py-5 sm:flex-row sm:items-center sm:justify-between">
        <div className="min-w-0">
          <div className="flex flex-wrap items-center gap-2.5">
            <h1 className="text-xl font-bold tracking-tight text-slate-900 sm:text-2xl">
              {schoolProfile?.school_name || schoolProfile?.name || "Aksara Kelas"}
            </h1>
            {schoolJenjang && (
              <span className="rounded-md border border-indigo-200 bg-indigo-50 px-2 py-0.5 text-xs font-bold text-indigo-800">
                {getJenjangSummary(schoolJenjang)}
              </span>
            )}
          </div>
          <p className="mt-1 text-sm text-slate-600">
            {role ? subtitleByRole[role] : "Ringkasan akademik Aksara Kelas."}
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2 shrink-0">
          <span className="inline-flex items-center rounded-lg border border-slate-200 bg-slate-50 px-3 py-1.5 text-xs font-semibold text-slate-700">
            {getRoleLabel(role)}
          </span>
          {activeAY && activeSem > 0 && (
            <span className="inline-flex items-center gap-1.5 rounded-lg border border-emerald-200 bg-emerald-50 px-3 py-1.5 text-xs font-bold text-emerald-800 tabular-nums">
              <CalendarDays className="size-3.5 text-emerald-600" />
              TA {activeAY} · Sem {activeSem} ({activeSem === 1 ? "Ganjil" : "Genap"})
            </span>
          )}
        </div>
      </header>

      {/* Role-specific Views */}
      {role === "siswa" ? (
        <StudentDashboardView
          classes={studentClassesQuery.data ?? []}
          assignments={assignmentsQuery.data ?? []}
          schedules={schedulesQuery.data ?? []}
          isLoading={
            studentClassesQuery.isLoading ||
            assignmentsQuery.isLoading ||
            schedulesQuery.isLoading
          }
        />
      ) : role === "orang_tua" ? (
        <ParentDashboardView
          links={parentLinksQuery.data ?? []}
          schedules={schedulesQuery.data ?? []}
          isLoading={parentLinksQuery.isLoading || schedulesQuery.isLoading}
        />
      ) : summaryQuery.isLoading ? (
        <DashboardSkeleton />
      ) : summaryQuery.isError ? (
        <div className="rounded-2xl border border-rose-200 bg-rose-50 p-5 text-rose-900">
          <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
            <div className="flex items-start gap-3">
              <AlertTriangle className="mt-0.5 size-5 shrink-0 text-rose-600" />
              <div>
                <h2 className="text-sm font-bold text-rose-950">
                  Gagal memuat ringkasan dashboard
                </h2>
                <p className="mt-0.5 text-xs text-rose-800">
                  Silakan muat ulang untuk mengambil statistik terbaru.
                </p>
              </div>
            </div>
            <button
              type="button"
              onClick={() => void summaryQuery.refetch()}
              className="inline-flex min-h-9 items-center gap-1.5 rounded-xl bg-rose-600 px-4 py-2 text-xs font-semibold text-white transition hover:bg-rose-700"
            >
              <RefreshCw className="size-3.5" /> Muat Ulang
            </button>
          </div>
        </div>
      ) : role === "guru_mapel" ? (
        <SubjectTeacherDashboardView
          assignments={assignmentsQuery.data ?? []}
          schedules={schedulesQuery.data ?? []}
          isLoading={assignmentsQuery.isLoading || schedulesQuery.isLoading}
        />
      ) : role === "wali_kelas" && data ? (
        <HomeroomTeacherView
          data={data}
          isSdSmpSma={isSdSmpSma}
          schedules={schedulesQuery.data ?? []}
          checklistFilter={checklistFilter}
          onFilterChange={setChecklistFilter}
          termQuerySuffix={termQuerySuffix}
        />
      ) : data ? (
        <AdminOversightDashboardView
          data={data}
          role={role}
          isSdSmpSma={isSdSmpSma}
          termQuerySuffix={termQuerySuffix}
        />
      ) : null}
    </div>
  );
}

function DashboardSkeleton() {
  return (
    <div className="space-y-5" aria-busy="true" aria-label="Memuat statistik dashboard">
      <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
        {Array.from({ length: 4 }).map((_, i) => (
          <div key={i} className="h-28 animate-pulse rounded-2xl border border-slate-200 bg-white" />
        ))}
      </div>
      <div className="grid gap-5 xl:grid-cols-2">
        <div className="h-64 animate-pulse rounded-2xl border border-slate-200 bg-white" />
        <div className="h-64 animate-pulse rounded-2xl border border-slate-200 bg-white" />
      </div>
    </div>
  );
}

function TodayScheduleWidget({
  schedules,
  title = "Jadwal Hari Ini",
}: {
  schedules: ClassSchedule[];
  title?: string;
}) {
  const today = getTodayIsoDayOfWeek();
  const todayItems = useMemo(
    () =>
      schedules
        .filter((s) => s.day_of_week === today)
        .sort((a, b) => a.start_time.localeCompare(b.start_time)),
    [schedules, today],
  );

  return (
    <section className="rounded-2xl border border-slate-200 bg-white p-5">
      <div className="mb-3.5 flex items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <CalendarClock className="size-4.5 text-indigo-600" />
          <h2 className="text-base font-bold text-slate-900">
            {title} ({getDayLabel(today)})
          </h2>
        </div>
        <Link
          href="/schedules"
          className="inline-flex items-center gap-1 text-xs font-semibold text-indigo-700 hover:text-indigo-900"
        >
          Lihat Jadwal Lengkap <ArrowRight className="size-3.5" />
        </Link>
      </div>

      {todayItems.length === 0 ? (
        <div className="rounded-xl border border-dashed border-slate-200 bg-slate-50/70 px-4 py-6 text-center text-sm text-slate-500">
          Tidak ada jadwal pelajaran untuk hari {getDayLabel(today)}.
        </div>
      ) : (
        <div className="divide-y divide-slate-100 rounded-xl border border-slate-200">
          {todayItems.map((item) => (
            <div
              key={item.id}
              className="flex flex-wrap items-center justify-between gap-3 px-4 py-3"
            >
              <div className="flex items-center gap-3 min-w-0">
                <div className="inline-flex items-center gap-1 rounded-lg border border-indigo-200 bg-indigo-50 px-2.5 py-1 text-xs font-bold text-indigo-800 tabular-nums shrink-0">
                  <Clock className="size-3.5" />
                  {formatScheduleClock(item.start_time)}–{formatScheduleClock(item.end_time)}
                </div>
                <div className="min-w-0">
                  <div className="truncate text-sm font-semibold text-slate-900">
                    {subjectLabel(item.teaching_assignment?.subject)}
                  </div>
                  <div className="truncate text-xs text-slate-500">
                    {item.class?.name ? `${item.class.name} · ` : ""}
                    {item.teacher ? teacherDisplayName(item.teacher) : "-"}
                  </div>
                </div>
              </div>
              {item.room && (
                <span className="inline-flex items-center gap-1 rounded-md border border-slate-200 bg-slate-50 px-2 py-0.5 text-xs font-medium text-slate-600">
                  <MapPin className="size-3 text-slate-400" />
                  {item.room}
                </span>
              )}
            </div>
          ))}
        </div>
      )}
    </section>
  );
}

function SubjectTeacherDashboardView({
  assignments,
  schedules,
  isLoading,
}: {
  assignments: TeachingAssignment[];
  schedules: ClassSchedule[];
  isLoading: boolean;
}) {
  if (isLoading) return <DashboardSkeleton />;

  const uniqueClasses = new Set(assignments.map((a) => a.class_id)).size;
  const uniqueSubjects = new Set(assignments.map((a) => a.subject_id)).size;

  return (
    <div className="space-y-5">
      <div className="grid grid-cols-1 divide-y divide-slate-200 overflow-hidden rounded-2xl border border-slate-200 bg-white sm:grid-cols-3 sm:divide-x sm:divide-y-0">
        <div className="px-5 py-4">
          <div className="text-xs font-medium text-slate-500">Rombel Diampu</div>
          <div className="mt-1 text-2xl font-bold text-slate-900 tabular-nums">{uniqueClasses}</div>
        </div>
        <div className="px-5 py-4">
          <div className="text-xs font-medium text-slate-500">Mata Pelajaran Diampu</div>
          <div className="mt-1 text-2xl font-bold text-indigo-700 tabular-nums">
            {uniqueSubjects}
          </div>
        </div>
        <div className="px-5 py-4">
          <div className="text-xs font-medium text-slate-500">Total Sesi Mengajar / Pekan</div>
          <div className="mt-1 text-2xl font-bold text-emerald-700 tabular-nums">
            {schedules.length}
          </div>
        </div>
      </div>

      <TodayScheduleWidget schedules={schedules} title="Jadwal Mengajar Hari Ini" />

      <section className="rounded-2xl border border-slate-200 bg-white p-5">
        <div className="mb-3.5 flex items-center justify-between gap-2">
          <div className="flex items-center gap-2">
            <Briefcase className="size-4.5 text-emerald-600" />
            <h2 className="text-base font-bold text-slate-900">Daftar Penugasan Mengajar</h2>
          </div>
          <Link
            href="/grades"
            className="inline-flex min-h-9 items-center gap-1.5 rounded-xl bg-indigo-600 px-3.5 py-1.5 text-xs font-semibold text-white hover:bg-indigo-700"
          >
            Input Penilaian <ArrowRight className="size-3.5" />
          </Link>
        </div>

        {assignments.length === 0 ? (
          <div className="rounded-xl border border-dashed border-slate-200 bg-slate-50/70 px-4 py-8 text-center text-sm text-slate-500">
            Belum ada penugasan mengajar aktif pada semester ini. Hubungi Admin Sekolah untuk
            menetapkan penugasan mapel.
          </div>
        ) : (
          <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
            {assignments.map((ta) => (
              <div
                key={ta.id}
                className="flex flex-col justify-between gap-3 rounded-xl border border-slate-200 bg-slate-50/50 p-4"
              >
                <div>
                  <div className="flex items-center justify-between gap-2">
                    <span className="rounded-md border border-indigo-200 bg-indigo-50 px-2 py-0.5 text-xs font-bold text-indigo-800">
                      {ta.class?.name ?? "Rombel"}
                    </span>
                    {ta.class?.fase && (
                      <span className="text-xs font-medium text-slate-500">
                        Fase {ta.class.fase}
                      </span>
                    )}
                  </div>
                  <div className="mt-2 text-sm font-bold text-slate-900">
                    {subjectLabel(ta.subject)}
                  </div>
                </div>
                <Link
                  href={`/grades?class_id=${encodeURIComponent(ta.class_id)}`}
                  className="inline-flex items-center gap-1 text-xs font-semibold text-indigo-700 hover:text-indigo-900"
                >
                  Buka Penilaian Kelas <ArrowRight className="size-3.5" />
                </Link>
              </div>
            ))}
          </div>
        )}
      </section>
    </div>
  );
}

function StudentDashboardView({
  classes,
  assignments,
  schedules,
  isLoading,
}: {
  classes: ClassItem[];
  assignments: TeachingAssignment[];
  schedules: ClassSchedule[];
  isLoading: boolean;
}) {
  if (isLoading) return <DashboardSkeleton />;
  const primaryClass = classes[0];

  return (
    <div className="space-y-5">
      <div className="grid gap-4 md:grid-cols-3">
        <div className="rounded-2xl border border-slate-200 bg-white p-5">
          <div className="text-xs font-medium text-slate-500">Kelas Aktif</div>
          <div className="mt-1 text-xl font-bold text-slate-900">
            {primaryClass?.name ?? "Belum terdaftar rombel"}
          </div>
          {primaryClass && (
            <div className="mt-1 text-xs text-slate-600">
              {primaryClass.grade_level != null ? `Kelas ${primaryClass.grade_level}` : primaryClass.level}
              {primaryClass.fase ? ` · Fase ${primaryClass.fase}` : ""}
              {primaryClass.jurusan ? ` · ${primaryClass.jurusan}` : ""}
            </div>
          )}
        </div>

        <div className="rounded-2xl border border-slate-200 bg-white p-5">
          <div className="text-xs font-medium text-slate-500">Mata Pelajaran Semester Ini</div>
          <div className="mt-1 text-xl font-bold text-indigo-700 tabular-nums">
            {assignments.length} Mapel
          </div>
          <div className="mt-1 text-xs text-slate-500 tabular-nums">
            {schedules.length} sesi terjadwal per minggu
          </div>
        </div>

        <div className="flex flex-col justify-between rounded-2xl border border-slate-200 bg-white p-5">
          <div>
            <div className="text-xs font-medium text-slate-500">Rapor Semester</div>
            <div className="mt-1 text-sm font-semibold text-slate-800">
              Pratinjau &amp; unduh rapor resmi Anda
            </div>
          </div>
          <Link
            href="/reports"
            className="mt-3 inline-flex min-h-9 w-fit items-center gap-1.5 rounded-xl bg-indigo-600 px-3.5 py-1.5 text-xs font-semibold text-white hover:bg-indigo-700"
          >
            Buka Rapor Saya <ArrowRight className="size-3.5" />
          </Link>
        </div>
      </div>

      <TodayScheduleWidget schedules={schedules} title="Jadwal Pelajaran Hari Ini" />

      {assignments.length > 0 && (
        <section className="rounded-2xl border border-slate-200 bg-white p-5">
          <h2 className="mb-3 text-base font-bold text-slate-900">Mata Pelajaran &amp; Guru</h2>
          <div className="grid gap-2.5 sm:grid-cols-2 lg:grid-cols-3">
            {assignments.map((ta) => (
              <div
                key={ta.id}
                className="rounded-xl border border-slate-200 bg-slate-50/50 px-3.5 py-3"
              >
                <div className="text-sm font-semibold text-slate-900">
                  {subjectLabel(ta.subject)}
                </div>
                <div className="mt-0.5 text-xs text-slate-500">
                  {ta.teacher ? teacherDisplayName(ta.teacher) : "-"}
                </div>
              </div>
            ))}
          </div>
        </section>
      )}
    </div>
  );
}

function ParentDashboardView({
  links,
  schedules,
  isLoading,
}: {
  links: ParentStudentLink[];
  schedules: ClassSchedule[];
  isLoading: boolean;
}) {
  if (isLoading) return <DashboardSkeleton />;

  return (
    <div className="space-y-5">
      <section className="rounded-2xl border border-slate-200 bg-white p-5">
        <div className="mb-3.5 flex items-center justify-between gap-2">
          <div className="flex items-center gap-2">
            <Link2 className="size-4.5 text-teal-600" />
            <h2 className="text-base font-bold text-slate-900">Anak Tertaut ({links.length})</h2>
          </div>
          <Link
            href="/parent-links"
            className="inline-flex items-center gap-1 text-xs font-semibold text-indigo-700 hover:text-indigo-900"
          >
            Detail Anak <ArrowRight className="size-3.5" />
          </Link>
        </div>

        {links.length === 0 ? (
          <div className="rounded-xl border border-dashed border-slate-200 bg-slate-50/70 px-4 py-6 text-center text-sm text-slate-500">
            Belum ada data anak yang ditautkan ke akun Orang Tua Anda. Hubungi Admin Sekolah.
          </div>
        ) : (
          <div className="grid gap-3 md:grid-cols-2">
            {links.map((link) => (
              <div
                key={link.id}
                className="flex items-center justify-between gap-3 rounded-xl border border-slate-200 bg-slate-50/50 p-4"
              >
                <div className="min-w-0">
                  <div className="truncate text-sm font-bold text-slate-900">
                    {link.student?.nama ?? "Siswa"}
                  </div>
                  <div className="mt-0.5 text-xs text-slate-600">
                    {link.student?.class?.name ? `Kelas ${link.student.class.name}` : "Belum ada kelas"}
                    {link.student?.nis ? ` · NIS ${link.student.nis}` : ""}
                  </div>
                </div>
                <Link
                  href="/reports"
                  className="inline-flex min-h-9 shrink-0 items-center gap-1 rounded-xl bg-indigo-600 px-3 py-1.5 text-xs font-semibold text-white hover:bg-indigo-700"
                >
                  Rapor <ArrowRight className="size-3.5" />
                </Link>
              </div>
            ))}
          </div>
        )}
      </section>

      <TodayScheduleWidget schedules={schedules} title="Jadwal Pelajaran Anak Hari Ini" />
    </div>
  );
}

function AdminOversightDashboardView({
  data,
  role,
  isSdSmpSma,
  termQuerySuffix,
}: {
  data: DashboardSummary;
  role: CanonicalRole | null;
  isSdSmpSma: boolean;
  termQuerySuffix: string;
}) {
  const adminKpis = data.admin_kpis;
  const activeStudents = adminKpis?.active_students ?? data.totals.students ?? 0;
  const activeClasses = adminKpis?.active_classes ?? data.totals.classes ?? 0;
  const readyReports = adminKpis?.ready_reports ?? data.totals.ready_students ?? 0;
  const finalizedReports = adminKpis?.finalized_reports ?? data.totals.finalized_students ?? 0;
  const incompleteStudents = adminKpis?.incomplete_students ?? data.totals.incomplete_students ?? 0;
  const profile = adminKpis?.school_profile;
  const missingCount = profile ? Math.max(0, profile.total_required - profile.filled_count) : 0;

  const reminders = data.reminders ?? [];
  const recommendations = useMemo(() => data.recommendations ?? [], [data.recommendations]);
  const classRows = data.class_completeness ?? [];
  const trends = data.semester_trends ?? [];
  const isAdmin = isAdminLike(role);

  const profileItems = profile
    ? [
        { label: "NPSN/NSM", ok: profile.has_npsn_or_nsm },
        { label: "Kepsek", ok: profile.has_principal_name },
        { label: "Tgl Rapor", ok: profile.has_report_date },
        { label: "TTD", ok: profile.has_headmaster_sign },
        { label: "Stempel", ok: profile.has_school_stamp },
      ]
    : [];

  return (
    <>
      {/* 4 Clean KPI Metrics */}
      <section className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
        <MetricTile
          title="Siswa Aktif & Rombel"
          value={`${activeStudents}`}
          unit="Siswa"
          subtitle={`${activeClasses} rombel aktif`}
          icon={<Users className="size-4 text-sky-700" />}
        />
        <MetricTile
          title="Kesiapan Rapor"
          value={`${readyReports} / ${activeStudents}`}
          subtitle={`Siap cetak · ${finalizedReports} final terkunci`}
          icon={<FileCheck2 className="size-4 text-emerald-700" />}
        />
        <MetricTile
          title="Siswa Belum Lengkap"
          value={String(incompleteStudents)}
          subtitle={
            incompleteStudents === 0
              ? "Seluruh data siswa lengkap"
              : "Perlu dilengkapi sebelum finalisasi"
          }
          icon={
            <AlertTriangle
              className={`size-4 ${incompleteStudents === 0 ? "text-emerald-700" : "text-rose-600"}`}
            />
          }
        />
        <div className="rounded-2xl border border-slate-200 bg-white p-4">
          <div className="flex items-center justify-between gap-2">
            <span className="text-xs font-medium text-slate-500">Profil Sekolah</span>
            <Link
              href="/school-profile"
              className="inline-flex items-center gap-1 text-xs font-semibold text-indigo-700 hover:text-indigo-900"
            >
              Lihat <ArrowRight className="size-3" />
            </Link>
          </div>
          <div className="mt-1 text-xl font-bold text-slate-900 tabular-nums">
            {profile ? (profile.complete ? "Lengkap" : `${missingCount} Kurang`) : "-"}
          </div>
          {profileItems.length > 0 && (
            <div className="mt-2.5 flex flex-wrap gap-1">
              {profileItems.map((it) => (
                <span
                  key={it.label}
                  className={`inline-flex items-center gap-1 rounded-md border px-1.5 py-0.5 text-[10px] font-semibold ${
                    it.ok
                      ? "border-emerald-200 bg-emerald-50 text-emerald-800"
                      : "border-rose-200 bg-rose-50 text-rose-700"
                  }`}
                >
                  {it.ok ? "✓" : "!"} {it.label}
                </span>
              ))}
            </div>
          )}
        </div>
      </section>

      {/* Analytics Grid */}
      <section className={`grid gap-5 ${isSdSmpSma ? "grid-cols-1" : "xl:grid-cols-2"}`}>
        <div className="rounded-2xl border border-slate-200 bg-white p-5">
          <h2 className="mb-3.5 inline-flex items-center gap-2 text-base font-bold text-slate-900">
            <TrendingUp className="size-4.5 text-indigo-600" /> Tren Rata-rata Nilai per Semester
          </h2>
          {trends.length > 0 ? (
            <div className="space-y-3.5">
              {trends.slice(-6).map((item) => (
                <div key={`${item.academic_year}-${item.semester}`}>
                  <div className="mb-1 flex items-center justify-between text-xs text-slate-700">
                    <span className="font-medium">
                      {item.academic_year} · Semester {item.semester}
                      <span className="ml-1.5 text-slate-400 tabular-nums">
                        ({item.count} nilai)
                      </span>
                    </span>
                    <span className="font-bold text-slate-900 tabular-nums">
                      {item.avg_final.toFixed(1)}
                    </span>
                  </div>
                  <div className="h-2 rounded-full bg-slate-100">
                    <div
                      className="h-2 rounded-full bg-indigo-600"
                      style={{ width: `${Math.min(Math.max(item.avg_final, 0), 100)}%` }}
                    />
                  </div>
                </div>
              ))}
            </div>
          ) : (
            <p className="text-sm text-slate-500">
              Belum ada data nilai numerik untuk ditampilkan sebagai tren semester.
            </p>
          )}
        </div>

        {!isSdSmpSma && <CapaianDistributionCard dist={data.capaian_distribution} />}
      </section>

      {/* Progress per Rombel */}
      <section className="rounded-2xl border border-slate-200 bg-white p-5">
        <div className="mb-4 flex flex-wrap items-center justify-between gap-2">
          <div>
            <h2 className="inline-flex items-center gap-2 text-base font-bold text-slate-900">
              <CheckCircle2 className="size-4.5 text-emerald-600" /> Progress per Rombel &amp; Wali
              Kelas
            </h2>
            <p className="mt-0.5 text-xs text-slate-500">
              {isSdSmpSma
                ? "Kelengkapan penilaian mata pelajaran, absensi & catatan wali kelas, serta deskripsi capaian tiap rombel."
                : "Kelengkapan penilaian indikator, foto bukti, kesehatan, absensi & catatan, serta narasi tiap rombel."}
            </p>
          </div>
          <Link
            href="/reports"
            className="inline-flex min-h-9 items-center gap-1.5 rounded-xl border border-indigo-200 bg-indigo-50 px-3.5 py-1.5 text-xs font-semibold text-indigo-700 transition hover:bg-indigo-100"
          >
            Buka Cetak Rapor <ArrowRight className="size-3.5" />
          </Link>
        </div>

        {classRows.length > 0 ? (
          <div className="grid gap-3.5 md:grid-cols-2">
            {classRows.map((row) => {
              const badge = classStatusBadge(row.status, row.completeness_pct);
              const attNotePct = Math.round(
                ((row.attendance_pct ?? 0) + (row.report_note_pct ?? 0)) / 2,
              );
              return (
                <div
                  key={row.class_id}
                  className="rounded-xl border border-slate-200 bg-slate-50/50 p-4 transition hover:border-indigo-200 hover:bg-white"
                >
                  <div className="flex items-start justify-between gap-2">
                    <div className="min-w-0">
                      <div className="flex flex-wrap items-center gap-2">
                        <span className="text-sm font-bold text-slate-900">
                          {row.class_name} {row.level ? `(${row.level})` : ""}
                        </span>
                        <span
                          className={`inline-flex rounded-md border px-2 py-0.5 text-[11px] font-semibold ${badge.cls}`}
                        >
                          {badge.label}
                        </span>
                      </div>
                      <div className="mt-0.5 text-xs text-slate-600">
                        Wali Kelas:{" "}
                        <span className="font-semibold text-slate-800">
                          {row.homeroom_teacher_name || "Belum ditugaskan"}
                        </span>
                        {" · "}
                        <span className="tabular-nums">
                          {row.ready_students ?? 0}/{row.total_students} siap
                          {(row.finalized_students ?? 0) > 0
                            ? ` · ${row.finalized_students} final`
                            : ""}
                        </span>
                      </div>
                    </div>
                    <span className="shrink-0 text-sm font-bold text-indigo-700 tabular-nums">
                      {row.completeness_pct}%
                    </span>
                  </div>

                  <div className="my-2.5 h-2 rounded-full bg-white ring-1 ring-slate-200/70">
                    <div
                      className={`h-2 rounded-full ${progressTone(row.completeness_pct)}`}
                      style={{ width: `${Math.min(Math.max(row.completeness_pct, 0), 100)}%` }}
                    />
                  </div>

                  <div
                    className={`grid grid-cols-2 gap-1.5 text-[11px] font-medium text-slate-600 tabular-nums ${
                      isSdSmpSma ? "sm:grid-cols-3" : "sm:grid-cols-5"
                    }`}
                  >
                    <span className="rounded-lg bg-white px-2 py-1 ring-1 ring-slate-100">
                      Nilai: <b>{row.grade_pct}%</b>
                    </span>
                    {!isSdSmpSma && (
                      <>
                        <span className="rounded-lg bg-white px-2 py-1 ring-1 ring-slate-100">
                          Foto: <b>{row.evidence_pct ?? 0}%</b>
                        </span>
                        <span className="rounded-lg bg-white px-2 py-1 ring-1 ring-slate-100">
                          Kesehatan: <b>{row.health_pct ?? 0}%</b>
                        </span>
                      </>
                    )}
                    <span className="rounded-lg bg-white px-2 py-1 ring-1 ring-slate-100">
                      Absen &amp; Cat: <b>{attNotePct}%</b>
                    </span>
                    <span className="rounded-lg bg-white px-2 py-1 ring-1 ring-slate-100">
                      {isSdSmpSma ? "Deskripsi" : "Narasi"}: <b>{row.narrative_pct ?? 0}%</b>
                    </span>
                  </div>

                  <div className="mt-3 flex flex-wrap items-center justify-end gap-2">
                    <Link
                      href="/reports"
                      className="inline-flex min-h-8 items-center gap-1 rounded-lg border border-slate-200 bg-white px-3 py-1 text-xs font-semibold text-slate-700 hover:bg-slate-50"
                    >
                      Rapor
                    </Link>
                    {isAdmin && (
                      <Link
                        href={`/grades?class_id=${encodeURIComponent(String(row.class_id))}${termQuerySuffix}`}
                        className="inline-flex min-h-8 items-center gap-1 rounded-lg bg-indigo-600 px-3 py-1 text-xs font-semibold text-white hover:bg-indigo-700"
                      >
                        Buka Penilaian <ArrowRight className="size-3.5" />
                      </Link>
                    )}
                  </div>
                </div>
              );
            })}
          </div>
        ) : (
          <p className="text-sm text-slate-500">
            Belum ada data kelas/siswa untuk menghitung progress.
          </p>
        )}
      </section>

      {/* Reminders & Quick Actions */}
      <section className="grid gap-5 lg:grid-cols-2">
        <div className="rounded-2xl border border-amber-200 bg-amber-50/40 p-5">
          <h2 className="mb-3.5 inline-flex items-center gap-2 text-base font-bold text-slate-900">
            <ShieldAlert className="size-4.5 text-amber-600" /> Pengingat Pra-Bagi Rapor
          </h2>
          {reminders.length > 0 ? (
            <div className="space-y-2.5">
              {reminders.map((rem) => (
                <div
                  key={rem.code}
                  className="flex flex-col gap-2.5 rounded-xl border border-amber-200/80 bg-white p-3.5 sm:flex-row sm:items-center sm:justify-between"
                >
                  <div className="min-w-0">
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="text-sm font-bold text-slate-900">{rem.title}</span>
                      {rem.count > 0 && (
                        <span className="rounded-md bg-amber-100 px-1.5 py-0.5 text-[11px] font-bold text-amber-900 tabular-nums">
                          {rem.count}
                        </span>
                      )}
                    </div>
                    <p className="mt-0.5 text-xs text-slate-600">{rem.description}</p>
                  </div>
                  {rem.action_href && (
                    <Link
                      href={rem.action_href}
                      className="inline-flex min-h-8 shrink-0 items-center gap-1 rounded-lg border border-indigo-200 bg-indigo-50 px-3 py-1.5 text-xs font-semibold text-indigo-700 hover:bg-indigo-100"
                    >
                      {rem.action_label || "Tindak Lanjut"} <ArrowRight className="size-3.5" />
                    </Link>
                  )}
                </div>
              ))}
            </div>
          ) : (
            <div className="rounded-xl border border-emerald-200 bg-emerald-50/70 p-4 text-sm font-medium text-emerald-900">
              Semua persyaratan administrasi pra-bagi rapor sudah terpenuhi.
            </div>
          )}

          {recommendations.length > 0 && (
            <div className="mt-4 border-t border-amber-200/70 pt-3.5">
              <div className="mb-1.5 text-xs font-bold uppercase tracking-wide text-slate-600">
                Rekomendasi
              </div>
              <ul className="list-disc space-y-1 pl-5 text-xs font-medium leading-relaxed text-slate-700">
                {recommendations.map((tip) => (
                  <li key={tip}>{tip}</li>
                ))}
              </ul>
            </div>
          )}
        </div>

        <div className="rounded-2xl border border-slate-200 bg-white p-5">
          <h2 className="mb-3.5 text-base font-bold text-slate-900">
            {isAdmin ? "Operasional Akademik" : "Akses Cepat Supervisi"}
          </h2>
          <div className="grid gap-3 sm:grid-cols-2">
            <ShortcutCard
              href="/teaching-assignments"
              title="Penugasan Guru Mapel"
              description="Pemetaan guru pengampu ke rombel dan mata pelajaran."
              icon={<Briefcase className="size-4.5 text-indigo-700" />}
            />
            <ShortcutCard
              href="/schedules"
              title="Jadwal Pelajaran"
              description="Jadwal mingguan Senin–Sabtu dengan deteksi bentrok."
              icon={<CalendarClock className="size-4.5 text-emerald-700" />}
            />
            {isAdmin ? (
              <ShortcutCard
                href="/parent-links"
                title="Tautan Orang Tua"
                description="Hubungkan akun orang tua dengan peserta didik."
                icon={<Link2 className="size-4.5 text-teal-700" />}
              />
            ) : (
              <ShortcutCard
                href="/school-profile"
                title="Profil Sekolah"
                description="Lihat identitas satuan pendidikan, jenjang, dan kepsek."
                icon={<Building2 className="size-4.5 text-amber-700" />}
              />
            )}
            <ShortcutCard
              href={isAdmin ? "/teachers" : "/reports"}
              title={isAdmin ? "Pengguna & Pendidik" : "Cetak & Rapor"}
              description={
                isAdmin
                  ? "Kelola akun kepsek, wali kelas, guru mapel, siswa & orang tua."
                  : "Pratinjau dan pantau status finalisasi rapor sekolah."
              }
              icon={
                isAdmin ? (
                  <UserCog className="size-4.5 text-sky-700" />
                ) : (
                  <ClipboardCheck className="size-4.5 text-indigo-700" />
                )
              }
            />
          </div>
        </div>
      </section>
    </>
  );
}

function HomeroomTeacherView({
  data,
  isSdSmpSma,
  schedules,
  checklistFilter,
  onFilterChange,
  termQuerySuffix,
}: {
  data: DashboardSummary;
  isSdSmpSma: boolean;
  schedules: ClassSchedule[];
  checklistFilter: "incomplete" | "all";
  onFilterChange: (next: "incomplete" | "all") => void;
  termQuerySuffix: string;
}) {
  const tk = data.teacher_kpis;
  const assignedClasses = tk?.assigned_classes ?? [];
  const classNamesText =
    assignedClasses.map((c) => c.class_name).filter(Boolean).join(", ") || "Kelas Ampuan";
  const totalStudents = tk?.students ?? data.totals.students ?? 0;
  const gradesReady = tk?.grades_ready_students ?? 0;
  const gradesPct = tk?.grades_pct ?? 0;
  const healthReady = tk?.health_ready_students ?? 0;
  const attNoteReady = tk?.attendance_note_ready_students ?? 0;
  const supportReady = tk?.support_ready_students ?? 0;
  const narrativesReady = tk?.narratives_ready_students ?? 0;
  const readyReports = tk?.ready_reports ?? data.totals.ready_students ?? 0;
  const finalizedReports = tk?.finalized_reports ?? data.totals.finalized_students ?? 0;

  const checklist = data.students_checklist ?? [];
  const incompleteRows = checklist.filter((s) => !s.complete);
  const readyCount = checklist.filter((s) => s.complete).length;
  const totalChecklist = checklist.length;
  const visibleRows = checklistFilter === "incomplete" ? incompleteRows : checklist;

  return (
    <>
      <section className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
        <MetricTile
          title="Siswa Ampuan"
          value={String(totalStudents)}
          subtitle={classNamesText}
          icon={<GraduationCap className="size-4 text-sky-700" />}
        />
        <MetricTile
          title={isSdSmpSma ? "Nilai Mapel" : "Nilai Indikator"}
          value={`${gradesReady} / ${totalStudents}`}
          subtitle={`${gradesPct}% siswa tuntas nilai`}
          icon={<BookOpenCheck className="size-4 text-indigo-700" />}
        />
        <MetricTile
          title={isSdSmpSma ? "Absensi & Catatan Wali" : "Kesehatan, Absensi & Catatan"}
          value={
            isSdSmpSma ? `${attNoteReady} / ${totalStudents}` : `${supportReady} / ${totalStudents}`
          }
          subtitle={
            isSdSmpSma
              ? "Kehadiran & catatan semester"
              : `Kesehatan ${healthReady} · Absen & Cat ${attNoteReady}`
          }
          icon={<HeartPulse className="size-4 text-amber-700" />}
        />
        <MetricTile
          title="Status Rapor"
          value={`${readyReports} / ${totalStudents} Siap`}
          subtitle={`${isSdSmpSma ? "Deskripsi" : "Narasi"} ${narrativesReady}/${totalStudents} · ${finalizedReports} final`}
          icon={<FileCheck2 className="size-4 text-emerald-700" />}
        />
      </section>

      <TodayScheduleWidget schedules={schedules} title="Jadwal Kelas & Mengajar Hari Ini" />

      <section className="rounded-2xl border border-slate-200 bg-white p-5">
        <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
          <div>
            <h2 className="inline-flex items-center gap-2 text-base font-bold text-slate-900">
              <ClipboardCheck className="size-4.5 text-indigo-600" /> Siswa Perlu Dilengkapi
            </h2>
            <p className="mt-0.5 text-xs text-slate-500">
              Klik tombol Lengkapi untuk membuka tab penilaian siswa yang belum terisi.
            </p>
          </div>
          <div className="inline-flex rounded-xl border border-slate-200 bg-slate-50 p-1">
            <button
              type="button"
              onClick={() => onFilterChange("incomplete")}
              className={`min-h-8 rounded-lg px-3 py-1 text-xs font-semibold transition ${
                checklistFilter === "incomplete"
                  ? "bg-indigo-600 text-white"
                  : "text-slate-600 hover:text-slate-900"
              }`}
            >
              Belum Lengkap ({incompleteRows.length})
            </button>
            <button
              type="button"
              onClick={() => onFilterChange("all")}
              className={`min-h-8 rounded-lg px-3 py-1 text-xs font-semibold transition ${
                checklistFilter === "all"
                  ? "bg-indigo-600 text-white"
                  : "text-slate-600 hover:text-slate-900"
              }`}
            >
              Semua ({totalChecklist})
            </button>
          </div>
        </div>

        {totalChecklist > 0 &&
          (incompleteRows.length === 0 ? (
            <div className="mt-4 flex flex-col gap-3 rounded-xl border border-emerald-200 bg-emerald-50/80 p-4 text-emerald-950 sm:flex-row sm:items-center sm:justify-between">
              <div className="flex items-start gap-2.5">
                <CheckCircle2 className="mt-0.5 size-5 shrink-0 text-emerald-600" />
                <div>
                  <div className="text-sm font-bold">
                    Seluruh {totalChecklist} siswa sudah lengkap &amp; siap cetak
                  </div>
                  <div className="mt-0.5 text-xs text-emerald-800">
                    Nilai, absensi, catatan wali kelas, dan deskripsi capaian sudah terisi.
                  </div>
                </div>
              </div>
              <Link
                href="/reports"
                className="inline-flex min-h-9 shrink-0 items-center gap-1.5 rounded-xl bg-emerald-600 px-3.5 py-1.5 text-xs font-semibold text-white hover:bg-emerald-700"
              >
                Buka Cetak Rapor <ArrowRight className="size-3.5" />
              </Link>
            </div>
          ) : (
            <div className="mt-4 flex items-center gap-2.5 rounded-xl border border-amber-200 bg-amber-50/70 px-4 py-3 text-xs font-semibold text-amber-900">
              <Info className="size-4 shrink-0 text-amber-700" />
              <span>
                {checklistFilter === "incomplete"
                  ? `Menampilkan ${incompleteRows.length} dari ${totalChecklist} siswa yang belum lengkap — ${readyCount} siswa sudah siap cetak`
                  : `Menampilkan semua ${totalChecklist} siswa — ${incompleteRows.length} belum lengkap, ${readyCount} siap cetak`}
              </span>
            </div>
          ))}

        <div className="mt-4 space-y-2.5">
          {totalChecklist === 0 ? (
            <div className="rounded-xl border border-dashed border-slate-200 bg-slate-50/60 p-6 text-center text-sm text-slate-500">
              Belum ada siswa aktif terdaftar pada kelas ampuan Anda di semester ini.
            </div>
          ) : visibleRows.length === 0 ? (
            <div className="rounded-xl border border-dashed border-emerald-200 bg-emerald-50/40 p-6 text-center text-sm font-medium text-emerald-900">
              Tidak ada siswa yang belum lengkap. Pilih &ldquo;Semua&rdquo; untuk melihat seluruh
              daftar siswa.
            </div>
          ) : (
            visibleRows.map((student) => {
              const rawTab = student.primary_missing_tab || "grades";
              const targetTab = isSdSmpSma && rawTab === "health" ? "grades" : rawTab;
              const targetHref = `/grades?class_id=${encodeURIComponent(String(student.class_id))}&tab=${targetTab}&student_id=${encodeURIComponent(String(student.student_id))}${termQuerySuffix}`;
              const filteredChips = isSdSmpSma
                ? student.missing_chips.filter(
                    (chip) => !chip.toLowerCase().includes("kesehatan"),
                  )
                : student.missing_chips;
              return (
                <div
                  key={String(student.student_id)}
                  className="flex flex-col gap-3 rounded-xl border border-slate-200 bg-slate-50/50 p-3.5 transition hover:border-indigo-200 hover:bg-white sm:flex-row sm:items-center sm:justify-between"
                >
                  <div className="min-w-0 space-y-1.5">
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="text-sm font-bold text-slate-900">
                        {student.student_name}
                      </span>
                      <span className="rounded-md border border-slate-200 bg-white px-2 py-0.5 text-[11px] font-semibold text-slate-600">
                        {student.class_name}
                      </span>
                      {student.nisn && (
                        <span className="text-[11px] font-medium text-slate-500 tabular-nums">
                          NISN: {student.nisn}
                        </span>
                      )}
                      <span
                        className={`rounded-md border px-2 py-0.5 text-[11px] font-bold tabular-nums ${
                          student.complete
                            ? "border-emerald-200 bg-emerald-50 text-emerald-800"
                            : "border-amber-200 bg-amber-50 text-amber-800"
                        }`}
                      >
                        {student.completeness_pct}%
                      </span>
                      {student.finalized && (
                        <span className="inline-flex items-center gap-1 rounded-md border border-indigo-200 bg-indigo-50 px-2 py-0.5 text-[11px] font-bold text-indigo-800">
                          <Lock className="size-3" /> Final
                        </span>
                      )}
                    </div>

                    <div className="flex flex-wrap items-center gap-1.5">
                      {student.complete ? (
                        <span className="inline-flex items-center gap-1 rounded-md border border-emerald-200 bg-emerald-50 px-2 py-0.5 text-[11px] font-semibold text-emerald-800">
                          <CheckCircle2 className="size-3" /> Lengkap &amp; Siap Cetak
                        </span>
                      ) : (
                        filteredChips.map((chip) => {
                          const reqGrades = student.required_grades ?? 0;
                          const compGrades = student.completed_grades ?? 0;
                          const chipLabel =
                            chip === "Nilai" && !student.checks?.grades && reqGrades > 0
                              ? `Nilai (${compGrades}/${reqGrades})`
                              : chip;
                          return (
                            <span
                              key={chip}
                              className="inline-flex rounded-md border border-rose-200 bg-rose-50 px-2 py-0.5 text-[11px] font-semibold text-rose-800"
                            >
                              Belum: {chipLabel}
                            </span>
                          );
                        })
                      )}
                      {!isSdSmpSma && !student.checks?.evidence && (
                        <span className="inline-flex rounded-md border border-sky-200 bg-sky-50 px-2 py-0.5 text-[11px] font-medium text-sky-800">
                          Belum ada foto
                        </span>
                      )}
                    </div>
                  </div>

                  <Link
                    href={targetHref}
                    className={`inline-flex min-h-9 shrink-0 items-center justify-center gap-1.5 rounded-xl px-4 py-2 text-xs font-semibold transition ${
                      student.complete
                        ? "border border-slate-200 bg-white text-slate-700 hover:bg-slate-50"
                        : "bg-indigo-600 text-white hover:bg-indigo-700"
                    }`}
                  >
                    {student.complete ? "Lihat Penilaian" : "Lengkapi"}{" "}
                    <ArrowRight className="size-3.5" />
                  </Link>
                </div>
              );
            })
          )}
        </div>
      </section>
    </>
  );
}

function CapaianDistributionCard({ dist }: { dist?: CapaianDistribution }) {
  const bb = dist?.bb ?? 0;
  const mb = dist?.mb ?? 0;
  const bsh = dist?.bsh ?? 0;
  const bsb = dist?.bsb ?? 0;
  const total = dist?.total ?? bb + mb + bsh + bsb;

  const pct = (n: number) => (total > 0 ? Math.round((n * 100) / total) : 0);

  const items = [
    {
      key: "BB",
      label: "Belum Berkembang",
      count: bb,
      pct: pct(bb),
      bar: "bg-rose-400",
      pill: "border-rose-200 bg-rose-50 text-rose-800",
    },
    {
      key: "MB",
      label: "Mulai Berkembang",
      count: mb,
      pct: pct(mb),
      bar: "bg-amber-400",
      pill: "border-amber-200 bg-amber-50 text-amber-800",
    },
    {
      key: "BSH",
      label: "Berkembang Sesuai Harapan",
      count: bsh,
      pct: pct(bsh),
      bar: "bg-sky-400",
      pill: "border-sky-200 bg-sky-50 text-sky-800",
    },
    {
      key: "BSB",
      label: "Berkembang Sangat Baik",
      count: bsb,
      pct: pct(bsb),
      bar: "bg-emerald-500",
      pill: "border-emerald-200 bg-emerald-50 text-emerald-800",
    },
  ];

  return (
    <div className="rounded-2xl border border-slate-200 bg-white p-5">
      <div className="mb-3.5 flex items-center justify-between gap-2">
        <h2 className="inline-flex items-center gap-2 text-base font-bold text-slate-900">
          <Award className="size-4.5 text-emerald-600" /> Distribusi Capaian (BB / MB / BSH / BSB)
        </h2>
        <span className="text-xs font-semibold text-slate-500 tabular-nums">
          {total} entri nilai
        </span>
      </div>

      {total > 0 ? (
        <div className="space-y-4">
          <div className="flex h-3.5 w-full overflow-hidden rounded-full bg-slate-100">
            {items.map((item) =>
              item.count > 0 ? (
                <div
                  key={item.key}
                  className={item.bar}
                  style={{ width: `${(item.count * 100) / total}%` }}
                  title={`${item.key}: ${item.count} (${item.pct}%)`}
                />
              ) : null,
            )}
          </div>
          <div className="grid grid-cols-2 gap-2.5 sm:grid-cols-4">
            {items.map((item) => (
              <div key={item.key} className={`rounded-xl border p-2.5 ${item.pill}`}>
                <div className="flex items-center justify-between text-xs font-bold tabular-nums">
                  <span>{item.key}</span>
                  <span>{item.pct}%</span>
                </div>
                <div className="mt-1 text-lg font-bold tabular-nums">{item.count}</div>
                <div className="truncate text-[10px] font-medium opacity-85">{item.label}</div>
              </div>
            ))}
          </div>
        </div>
      ) : (
        <p className="text-sm text-slate-500">
          Belum ada data capaian BB/MB/BSH/BSB pada semester ini.
        </p>
      )}
    </div>
  );
}

function MetricTile({
  title,
  value,
  unit,
  subtitle,
  icon,
}: {
  title: string;
  value: string;
  unit?: string;
  subtitle?: string;
  icon: React.ReactNode;
}) {
  return (
    <div className="rounded-2xl border border-slate-200 bg-white p-4">
      <div className="flex items-center justify-between gap-2">
        <span className="text-xs font-medium text-slate-500">{title}</span>
        {icon}
      </div>
      <div className="mt-1.5 flex items-baseline gap-1.5">
        <span className="text-2xl font-bold text-slate-900 tabular-nums">{value}</span>
        {unit && <span className="text-xs font-semibold text-slate-500">{unit}</span>}
      </div>
      {subtitle && <div className="mt-1 truncate text-xs text-slate-500">{subtitle}</div>}
    </div>
  );
}

function ShortcutCard({
  href,
  title,
  description,
  icon,
}: {
  href: string;
  title: string;
  description: string;
  icon: React.ReactNode;
}) {
  return (
    <Link
      href={href}
      className="group flex items-start gap-3 rounded-xl border border-slate-200 bg-slate-50/50 p-3.5 transition hover:border-indigo-200 hover:bg-white"
    >
      <div className="flex size-9 shrink-0 items-center justify-center rounded-lg border border-slate-200 bg-white">
        {icon}
      </div>
      <div className="min-w-0">
        <div className="text-sm font-bold text-slate-900 group-hover:text-indigo-700">{title}</div>
        <div className="mt-0.5 text-xs leading-snug text-slate-600">{description}</div>
      </div>
    </Link>
  );
}
