"use client";

import Link from "next/link";
import {
  AlertTriangle,
  ArrowRight,
  Award,
  Bell,
  BookOpen,
  CalendarClock,
  CalendarDays,
  CheckCircle2,
  ClipboardList,
  Clock,
  FileCheck2,
  FileText,
  GraduationCap,
  KeyRound,
  MapPin,
  Printer,
  ShieldCheck,
  Sparkles,
  UserRound,
} from "lucide-react";
import { formatScheduleClock, getDayLabel, getTodayIsoDayOfWeek } from "@/lib/jenjang";
import type {
  PortalChildSummary,
  PortalUpcomingAssignment,
  PortalUpcomingCBTExam,
  StudentPortalOverview,
} from "@/types/portal";

function formatShortDateTime(iso?: string | null): string {
  if (!iso) return "Tanpa tenggat";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return d.toLocaleDateString("id-ID", {
    day: "numeric",
    month: "short",
    hour: "2-digit",
    minute: "2-digit",
  });
}

function formatShortDate(iso?: string | null): string {
  if (!iso) return "-";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return d.toLocaleDateString("id-ID", {
    day: "numeric",
    month: "short",
    year: "numeric",
  });
}

function formatAssessmentCategory(raw?: string): string {
  switch ((raw ?? "").trim().toLowerCase()) {
    case "sumatif":
      return "Sumatif";
    case "sas_sat":
      return "SAS / SAT";
    default:
      return "Formatif";
  }
}

function assignmentStatusBadge(item: PortalUpcomingAssignment): {
  label: string;
  className: string;
} {
  const st = item.submission_status.trim().toLowerCase();
  if (st === "graded") {
    const scoreText =
      typeof item.score === "number" ? ` · ${formatScoreNumber(item.score)}` : "";
    return {
      label: `Dinilai${scoreText}`,
      className: "border-emerald-200 bg-emerald-50 text-emerald-800",
    };
  }
  if (st === "submitted") {
    return {
      label: "Dikumpulkan",
      className: "border-sky-200 bg-sky-50 text-sky-900",
    };
  }
  if (st === "late") {
    return {
      label: "Dikumpulkan (Terlambat)",
      className: "border-amber-200 bg-amber-50 text-amber-900",
    };
  }
  if (item.is_overdue) {
    return {
      label: "Terlambat",
      className: "border-rose-200 bg-rose-50 text-rose-800",
    };
  }
  if (st === "draft") {
    return {
      label: "Draf",
      className: "border-amber-200 bg-amber-50 text-amber-900",
    };
  }
  return {
    label: "Belum Dikumpulkan",
    className: "border-[#FDBA74] bg-[#FFF3EB] text-[#9A3412]",
  };
}

function cbtAttemptBadge(exam: PortalUpcomingCBTExam): {
  label: string;
  className: string;
} {
  const st = exam.attempt_status.trim().toLowerCase();
  if (st === "graded" || st === "submitted" || st === "auto_submitted") {
    return {
      label: "Sudah Dikerjakan",
      className: "border-emerald-200 bg-emerald-50 text-emerald-800",
    };
  }
  if (st === "in_progress") {
    return {
      label: "Sedang Berjalan",
      className: "border-amber-200 bg-amber-50 text-amber-900",
    };
  }
  return {
    label: "Belum Mulai",
    className: "border-violet-200 bg-violet-50 text-violet-900",
  };
}

function formatScoreNumber(n: number): string {
  return Number.isInteger(n) ? String(n) : n.toFixed(1);
}

function formatRelationshipLabel(rel?: string): string {
  const norm = (rel ?? "").trim().toLowerCase();
  if (norm === "ayah") return "Ayah";
  if (norm === "ibu") return "Ibu";
  if (norm === "wali") return "Wali";
  if (!norm) return "Orang Tua";
  return norm.charAt(0).toUpperCase() + norm.slice(1);
}

export function PortalOverviewSkeleton() {
  return (
    <div className="space-y-5" aria-busy="true" aria-label="Memuat ringkasan portal">
      <div className="h-32 animate-pulse rounded-2xl border border-[#E7DFD3] bg-white" />
      <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
        {Array.from({ length: 4 }).map((_, idx) => (
          <div key={idx} className="h-28 animate-pulse rounded-2xl border border-[#E7DFD3] bg-white" />
        ))}
      </div>
      <div className="grid gap-5 xl:grid-cols-12">
        <div className="h-72 animate-pulse rounded-2xl border border-[#E7DFD3] bg-white xl:col-span-7" />
        <div className="h-72 animate-pulse rounded-2xl border border-[#E7DFD3] bg-white xl:col-span-5" />
      </div>
    </div>
  );
}

export function ParentChildSwitcher({
  childrenList,
  selectedStudentId,
  onSelectChild,
  isFetching = false,
}: {
  childrenList: PortalChildSummary[];
  selectedStudentId: string;
  onSelectChild: (studentId: string) => void;
  isFetching?: boolean;
}) {
  return (
    <section
      aria-label="Pilih anak tertaut"
      className="rounded-2xl border border-[#E7DFD3] bg-white px-5 py-4 shadow-xs"
    >
      <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <UserRound className="size-4 text-[#C2410C]" />
          <h2 className="text-xs font-bold uppercase tracking-[0.07em] text-[#78716C]">
            Anak Tertaut ({childrenList.length})
          </h2>
          {isFetching && (
            <span className="text-[11px] font-medium text-[#9A3412]">Memuat data anak...</span>
          )}
        </div>
        <Link
          href="/parent-links"
          className="inline-flex items-center gap-1 text-xs font-semibold text-[#9A3412] hover:text-[#7C2D12]"
        >
          Lihat Anak Tertaut <ArrowRight className="size-3.5" />
        </Link>
      </div>

      <div className="flex flex-wrap gap-2">
        {childrenList.map((child) => {
          const active = child.student_id === selectedStudentId;
          return (
            <button
              key={child.student_id}
              type="button"
              aria-pressed={active}
              onClick={() => onSelectChild(child.student_id)}
              className={`inline-flex min-h-11 items-center gap-2.5 rounded-xl border px-3.5 py-2 text-left transition ${
                active
                  ? "border-[#C2410C] bg-[#C2410C] text-white shadow-xs"
                  : "border-[#E7DFD3] bg-[#FAF7F2] text-[#1C1917] hover:border-[#FDBA74] hover:bg-[#FFF3EB]"
              }`}
            >
              <div
                className={`flex size-7 shrink-0 items-center justify-center rounded-full text-xs font-bold ${
                  active ? "bg-white/20 text-white" : "bg-[#FFF3EB] text-[#9A3412]"
                }`}
              >
                {child.nama.slice(0, 2).toUpperCase()}
              </div>
              <div className="min-w-0">
                <div className="flex items-center gap-1.5">
                  <span className="truncate text-xs font-bold">{child.nama}</span>
                  {child.is_primary && (
                    <span
                      className={`rounded px-1.5 py-0.5 text-[9.5px] font-bold leading-none ${
                        active
                          ? "bg-white/20 text-white"
                          : "border border-[#FDBA74] bg-white text-[#9A3412]"
                      }`}
                    >
                      Utama
                    </span>
                  )}
                </div>
                <div
                  className={`mt-0.5 text-[11px] ${
                    active ? "text-orange-100" : "text-[#57534E]"
                  }`}
                >
                  {child.class_name ? `Kelas ${child.class_name}` : "Belum ada rombel"} ·{" "}
                  {formatRelationshipLabel(child.relationship)}
                </div>
              </div>
            </button>
          );
        })}
      </div>
    </section>
  );
}

export function PortalOverviewView({
  overview,
  mode,
  schoolName,
  schoolJenjang,
}: {
  overview: StudentPortalOverview;
  mode: "siswa" | "orang_tua";
  schoolName?: string;
  schoolJenjang?: string;
}) {
  const {
    student,
    term,
    today_schedule: todaySchedule,
    upcoming_assignments: upcomingAssignments,
    upcoming_cbt_exams: upcomingCbtExams,
    recent_grades: recentGrades,
    attendance_summary: attendance,
    finalized_reports: finalizedReports,
    unread_notifications: unreadNotifications,
  } = overview;

  const isParent = mode === "orang_tua";
  const todayLabel = getDayLabel(getTodayIsoDayOfWeek());

  const overdueCount = upcomingAssignments.filter((a) => a.is_overdue).length;
  const pendingCount = upcomingAssignments.filter((a) => {
    const st = a.submission_status.trim().toLowerCase();
    return st === "not_submitted" || st === "draft";
  }).length;
  const activeCbtCount = upcomingCbtExams.filter(
    (e) => e.attempt_status.trim().toLowerCase() === "in_progress",
  ).length;

  const termLabel =
    term.academic_year && term.semester_order
      ? `TA ${term.academic_year} · Sem ${term.semester_order} (${term.semester_name || (term.semester_order === 1 ? "Ganjil" : "Genap")})`
      : term.academic_year
        ? `TA ${term.academic_year}`
        : "";

  return (
    <div className="space-y-6">
      {/* Warm Editorial Student / Parent Header */}
      <header className="relative overflow-hidden rounded-2xl border border-[#E7DFD3] bg-white px-6 py-5 shadow-xs">
        <div
          aria-hidden="true"
          className="pointer-events-none absolute -right-12 -top-12 size-44 rounded-full bg-[#FFF3EB]"
        />
        <div className="relative flex flex-col gap-4 lg:flex-row lg:items-center lg:justify-between">
          <div className="min-w-0">
            <div className="flex flex-wrap items-center gap-2">
              <span className="inline-flex items-center gap-1 rounded-md border border-[#FDBA74] bg-[#FFF3EB] px-2 py-0.5 text-[11px] font-bold text-[#9A3412]">
                <GraduationCap className="size-3.5 text-[#C2410C]" />
                {isParent ? "Portal Orang Tua · Baca Saja" : "Portal Siswa"}
              </span>
              {schoolJenjang && (
                <span className="rounded-md border border-[#E7DFD3] bg-[#FAF7F2] px-2 py-0.5 text-[11px] font-bold text-[#57534E]">
                  {schoolJenjang}
                </span>
              )}
              {termLabel && (
                <span className="inline-flex items-center gap-1 rounded-md border border-[#E7DFD3] bg-[#FAF7F2] px-2 py-0.5 text-[11px] font-semibold text-[#57534E] tabular-nums">
                  <CalendarDays className="size-3 text-[#B45309]" />
                  {termLabel}
                </span>
              )}
            </div>

            <h1 className="mt-2 font-display text-2xl font-bold tracking-tight text-[#1C1917] sm:text-[1.75rem]">
              {isParent ? student.nama : `Halo, ${student.nama}`}
            </h1>

            <div className="mt-1.5 flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-[#57534E]">
              {schoolName && <span className="font-semibold text-[#44403C]">{schoolName}</span>}
              {student.class_name && (
                <span className="inline-flex items-center gap-1 rounded-md border border-[#E7DFD3] bg-[#FAF7F2] px-2 py-0.5 font-semibold text-[#1C1917]">
                  Rombel {student.class_name}
                  {student.fase ? ` · Fase ${student.fase}` : ""}
                </span>
              )}
              {student.nis && (
                <span className="font-mono text-[11.5px] text-[#78716C] tabular-nums">
                  NIS {student.nis}
                </span>
              )}
              {student.nisn && (
                <span className="font-mono text-[11.5px] text-[#78716C] tabular-nums">
                  NISN {student.nisn}
                </span>
              )}
            </div>
          </div>

          <div className="flex shrink-0 flex-wrap items-center gap-2">
            <Link
              href="/notifications"
              className="inline-flex min-h-10 items-center gap-2 rounded-xl border border-[#E7DFD3] bg-[#FAF7F2] px-3.5 py-2 text-xs font-semibold text-[#1C1917] transition hover:border-[#FDBA74] hover:bg-[#FFF3EB] hover:text-[#9A3412]"
            >
              <Bell className="size-4 text-[#C2410C]" />
              <span>Notifikasi</span>
              <span
                className={`rounded-full px-2 py-0.5 font-mono text-[11px] font-bold leading-none tabular-nums ${
                  unreadNotifications > 0
                    ? "bg-[#C2410C] text-white"
                    : "border border-[#E7DFD3] bg-white text-[#57534E]"
                }`}
              >
                {unreadNotifications}
              </span>
            </Link>
            <Link
              href="/kelas"
              className="inline-flex min-h-10 items-center gap-1.5 rounded-xl bg-[#C2410C] px-4 py-2 text-xs font-semibold text-white transition hover:bg-[#9A3412]"
            >
              <BookOpen className="size-4" />
              Kelas Virtual
            </Link>
          </div>
        </div>
      </header>

      {/* KPI Strip (tabular-nums) */}
      <section className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
        {/* Kehadiran H/S/I/A */}
        <div className="rounded-2xl border border-[#E7DFD3] bg-white p-4 shadow-xs">
          <div className="flex items-center justify-between gap-2">
            <span className="text-xs font-medium text-[#78716C]">Kehadiran Semester</span>
            <CheckCircle2 className="size-4 text-[#15803D]" />
          </div>
          <div className="mt-1.5 flex items-baseline gap-1.5">
            <span className="font-mono text-2xl font-bold text-[#1C1917] tabular-nums">
              {attendance.hadir}
            </span>
            <span className="text-xs font-medium text-[#78716C]">hari hadir</span>
          </div>
          <div className="mt-2.5 flex flex-wrap gap-1.5 font-mono text-[11px] font-bold tabular-nums">
            <span className="rounded-md border border-emerald-200 bg-emerald-50 px-1.5 py-0.5 text-emerald-800">
              H {attendance.hadir}
            </span>
            <span className="rounded-md border border-amber-200 bg-amber-50 px-1.5 py-0.5 text-amber-900">
              S {attendance.sakit}
            </span>
            <span className="rounded-md border border-sky-200 bg-sky-50 px-1.5 py-0.5 text-sky-900">
              I {attendance.izin}
            </span>
            <span className="rounded-md border border-rose-200 bg-rose-50 px-1.5 py-0.5 text-rose-800">
              A {attendance.alfa}
            </span>
          </div>
        </div>

        {/* Tugas Mendatang */}
        <div className="rounded-2xl border border-[#E7DFD3] bg-white p-4 shadow-xs">
          <div className="flex items-center justify-between gap-2">
            <span className="text-xs font-medium text-[#78716C]">Tugas Mendatang</span>
            <FileText className="size-4 text-[#C2410C]" />
          </div>
          <div className="mt-1.5 flex items-baseline gap-1.5">
            <span className="font-mono text-2xl font-bold text-[#1C1917] tabular-nums">
              {upcomingAssignments.length}
            </span>
            <span className="text-xs font-medium text-[#78716C]">tugas aktif</span>
          </div>
          <div className="mt-2.5 flex flex-wrap items-center gap-1.5 text-[11px] font-semibold">
            {overdueCount > 0 ? (
              <span className="inline-flex items-center gap-1 rounded-md border border-rose-200 bg-rose-50 px-2 py-0.5 text-rose-800 tabular-nums">
                <AlertTriangle className="size-3" />
                {overdueCount} terlambat
              </span>
            ) : (
              <span className="text-[#57534E] tabular-nums">
                {pendingCount > 0 ? `${pendingCount} perlu dikerjakan` : "Semua tugas terjaga"}
              </span>
            )}
          </div>
        </div>

        {/* Jadwal CBT */}
        <div className="rounded-2xl border border-[#E7DFD3] bg-white p-4 shadow-xs">
          <div className="flex items-center justify-between gap-2">
            <span className="text-xs font-medium text-[#78716C]">Jadwal CBT</span>
            <ClipboardList className="size-4 text-violet-700" />
          </div>
          <div className="mt-1.5 flex items-baseline gap-1.5">
            <span className="font-mono text-2xl font-bold text-[#1C1917] tabular-nums">
              {upcomingCbtExams.length}
            </span>
            <span className="text-xs font-medium text-[#78716C]">ujian terjadwal</span>
          </div>
          <div className="mt-2.5 text-[11px] font-semibold text-[#57534E] tabular-nums">
            {activeCbtCount > 0
              ? `${activeCbtCount} ujian sedang berjalan`
              : upcomingCbtExams.length > 0
                ? "Siapkan sesi ujian sesuai jadwal"
                : "Belum ada ujian aktif"}
          </div>
        </div>

        {/* Arsip Rapor Final */}
        <div className="flex flex-col justify-between rounded-2xl border border-[#E7DFD3] bg-white p-4 shadow-xs">
          <div>
            <div className="flex items-center justify-between gap-2">
              <span className="text-xs font-medium text-[#78716C]">Arsip Rapor Final</span>
              <FileCheck2 className="size-4 text-teal-700" />
            </div>
            <div className="mt-1.5 flex items-baseline gap-1.5">
              <span className="font-mono text-2xl font-bold text-[#1C1917] tabular-nums">
                {finalizedReports.length}
              </span>
              <span className="text-xs font-medium text-[#78716C]">rapor resmi</span>
            </div>
          </div>
          <Link
            href="/reports"
            className="mt-2 inline-flex items-center gap-1 text-xs font-semibold text-[#9A3412] hover:text-[#7C2D12]"
          >
            {isParent ? "Buka Rapor Anak" : "Buka Rapor Saya"}
            <ArrowRight className="size-3.5" />
          </Link>
        </div>
      </section>

      {/* 2-Column Academic Workspace */}
      <div className="grid gap-5 xl:grid-cols-12">
        {/* Left Main Column */}
        <div className="space-y-5 xl:col-span-7">
          {/* Jadwal Hari Ini */}
          <section className="rounded-2xl border border-[#E7DFD3] bg-white p-5 shadow-xs">
            <div className="mb-3.5 flex items-center justify-between gap-2">
              <div className="flex items-center gap-2">
                <CalendarClock className="size-4.5 text-[#C2410C]" />
                <h2 className="font-display text-base font-bold text-[#1C1917]">
                  Jadwal Hari Ini ({todayLabel})
                </h2>
              </div>
              <Link
                href="/schedules"
                className="inline-flex items-center gap-1 text-xs font-semibold text-[#9A3412] hover:text-[#7C2D12]"
              >
                Jadwal Lengkap <ArrowRight className="size-3.5" />
              </Link>
            </div>

            {todaySchedule.length === 0 ? (
              <div className="rounded-xl border border-dashed border-[#E7DFD3] bg-[#FAF7F2] px-4 py-6 text-center text-xs text-[#78716C]">
                Tidak ada jadwal pelajaran untuk hari {todayLabel}.
              </div>
            ) : (
              <div className="divide-y divide-[#F4EDE2] rounded-xl border border-[#E7DFD3]">
                {todaySchedule.map((item) => (
                  <div
                    key={item.id}
                    className="flex flex-wrap items-center justify-between gap-3 px-4 py-3 transition hover:bg-[#FAF7F2]/60"
                  >
                    <div className="flex min-w-0 items-center gap-3">
                      <span className="inline-flex shrink-0 items-center gap-1 rounded-lg border border-[#FDBA74] bg-[#FFF3EB] px-2.5 py-1 font-mono text-xs font-bold text-[#9A3412] tabular-nums">
                        <Clock className="size-3.5" />
                        {formatScheduleClock(item.start_time)}–{formatScheduleClock(item.end_time)}
                      </span>
                      <div className="min-w-0">
                        <div className="truncate text-sm font-bold text-[#1C1917]">
                          {item.subject_title || "Mata Pelajaran"}
                        </div>
                        <div className="truncate text-xs text-[#78716C]">
                          {item.teacher_name || "Guru Mapel"}
                        </div>
                      </div>
                    </div>

                    <div className="flex shrink-0 items-center gap-2">
                      {item.room && (
                        <span className="inline-flex items-center gap-1 rounded-md border border-[#E7DFD3] bg-[#FAF7F2] px-2 py-0.5 text-xs font-medium text-[#57534E]">
                          <MapPin className="size-3 text-[#A8A29E]" />
                          {item.room}
                        </span>
                      )}
                      {item.teaching_assignment_id && (
                        <Link
                          href={`/kelas/${encodeURIComponent(item.teaching_assignment_id)}`}
                          className="inline-flex min-h-8 items-center gap-1 rounded-lg border border-[#E7DFD3] bg-white px-2.5 py-1 text-xs font-semibold text-[#9A3412] transition hover:border-[#FDBA74] hover:bg-[#FFF3EB]"
                        >
                          Kelas <ArrowRight className="size-3" />
                        </Link>
                      )}
                    </div>
                  </div>
                ))}
              </div>
            )}
          </section>

          {/* Tugas Mendatang */}
          <section className="rounded-2xl border border-[#E7DFD3] bg-white p-5 shadow-xs">
            <div className="mb-3.5 flex items-center justify-between gap-2">
              <div className="flex items-center gap-2">
                <FileText className="size-4.5 text-[#C2410C]" />
                <h2 className="font-display text-base font-bold text-[#1C1917]">
                  Tugas Mendatang
                </h2>
              </div>
              <Link
                href="/kelas"
                className="inline-flex items-center gap-1 text-xs font-semibold text-[#9A3412] hover:text-[#7C2D12]"
              >
                Semua Kelas <ArrowRight className="size-3.5" />
              </Link>
            </div>

            {upcomingAssignments.length === 0 ? (
              <div className="rounded-xl border border-dashed border-[#E7DFD3] bg-[#FAF7F2] px-4 py-7 text-center text-xs text-[#78716C]">
                Belum ada tugas terbit pada semester aktif saat ini.
              </div>
            ) : (
              <div className="space-y-2.5">
                {upcomingAssignments.map((item) => {
                  const status = assignmentStatusBadge(item);
                  return (
                    <div
                      key={item.id}
                      className="flex flex-col gap-3 rounded-xl border border-[#E7DFD3] bg-[#FAF7F2]/70 p-3.5 transition hover:border-[#FDBA74] hover:bg-white sm:flex-row sm:items-center sm:justify-between"
                    >
                      <div className="min-w-0 flex-1">
                        <div className="flex flex-wrap items-center gap-1.5">
                          <span className="rounded-md border border-[#E7DFD3] bg-white px-2 py-0.5 text-[10.5px] font-bold text-[#44403C]">
                            {item.subject_title || "Mapel"}
                          </span>
                          <span className="rounded-md border border-[#E7DFD3] bg-[#F4EDE2] px-1.5 py-0.5 text-[10px] font-semibold text-[#57534E]">
                            {formatAssessmentCategory(item.assessment_category)}
                          </span>
                          <span
                            className={`inline-flex rounded-md border px-2 py-0.5 text-[10.5px] font-bold ${status.className}`}
                          >
                            {status.label}
                          </span>
                        </div>
                        <h3 className="mt-1.5 truncate text-sm font-bold text-[#1C1917]">
                          {item.title}
                        </h3>
                        <p className="mt-0.5 font-mono text-[11px] text-[#78716C] tabular-nums">
                          Tenggat: {formatShortDateTime(item.due_at)} · Maks {formatScoreNumber(item.max_score)}
                        </p>
                      </div>

                      {item.teaching_assignment_id && (
                        <Link
                          href={`/kelas/${encodeURIComponent(item.teaching_assignment_id)}`}
                          className="inline-flex min-h-9 shrink-0 items-center justify-center gap-1.5 rounded-xl border border-[#FDBA74] bg-white px-3.5 py-1.5 text-xs font-semibold text-[#9A3412] transition hover:bg-[#FFF3EB]"
                        >
                          {isParent ? "Lihat Detail" : "Buka Tugas"}
                          <ArrowRight className="size-3.5" />
                        </Link>
                      )}
                    </div>
                  );
                })}
              </div>
            )}
          </section>

          {/* Ujian / CBT Terjadwal */}
          <section className="rounded-2xl border border-[#E7DFD3] bg-white p-5 shadow-xs">
            <div className="mb-3.5 flex items-center justify-between gap-2">
              <div className="flex items-center gap-2">
                <ClipboardList className="size-4.5 text-violet-700" />
                <h2 className="font-display text-base font-bold text-[#1C1917]">
                  Ujian / CBT Terjadwal
                </h2>
              </div>
            </div>

            {upcomingCbtExams.length === 0 ? (
              <div className="rounded-xl border border-dashed border-[#E7DFD3] bg-[#FAF7F2] px-4 py-7 text-center text-xs text-[#78716C]">
                Belum ada ujian atau kuis CBT yang dijadwalkan saat ini.
              </div>
            ) : (
              <div className="space-y-2.5">
                {upcomingCbtExams.map((exam) => {
                  const badge = cbtAttemptBadge(exam);
                  return (
                    <div
                      key={exam.id}
                      className="flex flex-col gap-3 rounded-xl border border-[#E7DFD3] bg-[#FAF7F2]/70 p-3.5 transition hover:border-[#FDBA74] hover:bg-white sm:flex-row sm:items-center sm:justify-between"
                    >
                      <div className="min-w-0 flex-1">
                        <div className="flex flex-wrap items-center gap-1.5">
                          <span className="rounded-md border border-[#E7DFD3] bg-white px-2 py-0.5 text-[10.5px] font-bold text-[#44403C]">
                            {exam.subject_title || "Mapel"}
                          </span>
                          <span
                            className={`inline-flex rounded-md border px-2 py-0.5 text-[10.5px] font-bold ${badge.className}`}
                          >
                            {badge.label}
                          </span>
                          {exam.require_session_token && (
                            <span className="inline-flex items-center gap-1 rounded-md border border-[#FDBA74] bg-[#FFF3EB] px-1.5 py-0.5 text-[10px] font-bold text-[#9A3412]">
                              <KeyRound className="size-3" />
                              Perlu Token Sesi
                            </span>
                          )}
                        </div>
                        <h3 className="mt-1.5 truncate text-sm font-bold text-[#1C1917]">
                          {exam.title}
                        </h3>
                        <p className="mt-0.5 font-mono text-[11px] text-[#78716C] tabular-nums">
                          {exam.duration_minutes} menit · {formatShortDateTime(exam.opens_at)} –{" "}
                          {formatShortDateTime(exam.closes_at)}
                        </p>
                      </div>

                      {!isParent ? (
                        <Link
                          href={`/cbt/${encodeURIComponent(exam.id)}`}
                          className="inline-flex min-h-9 shrink-0 items-center justify-center gap-1.5 rounded-xl bg-[#C2410C] px-3.5 py-1.5 text-xs font-semibold text-white transition hover:bg-[#9A3412]"
                        >
                          Buka CBT
                          <ArrowRight className="size-3.5" />
                        </Link>
                      ) : (
                        <span className="inline-flex min-h-8 shrink-0 items-center rounded-lg border border-[#E7DFD3] bg-white px-2.5 py-1 font-mono text-[11px] font-semibold text-[#57534E] tabular-nums">
                          Percobaan {exam.attempts_used}/{exam.max_attempts}
                        </span>
                      )}
                    </div>
                  );
                })}
              </div>
            )}
          </section>
        </div>

        {/* Right Secondary Column */}
        <div className="space-y-5 xl:col-span-5">
          {/* Nilai Terbaru (Tugas & CBT) */}
          <section className="rounded-2xl border border-[#E7DFD3] bg-white p-5 shadow-xs">
            <div className="mb-3.5 flex items-center justify-between gap-2">
              <div className="flex items-center gap-2">
                <Award className="size-4.5 text-emerald-700" />
                <h2 className="font-display text-base font-bold text-[#1C1917]">
                  Nilai Terbaru
                </h2>
              </div>
              <span className="font-mono text-[11px] font-semibold text-[#78716C] tabular-nums">
                {recentGrades.length} terakhir
              </span>
            </div>

            {recentGrades.length === 0 ? (
              <div className="rounded-xl border border-dashed border-[#E7DFD3] bg-[#FAF7F2] px-4 py-7 text-center text-xs text-[#78716C]">
                Belum ada nilai tugas atau CBT yang dipublikasikan.
              </div>
            ) : (
              <div className="divide-y divide-[#F4EDE2] rounded-xl border border-[#E7DFD3]">
                {recentGrades.map((grade) => {
                  const isCbt = grade.source === "cbt_exam";
                  return (
                    <div
                      key={`${grade.source}-${grade.entity_id}-${grade.graded_at}`}
                      className="flex items-center justify-between gap-3 px-4 py-3"
                    >
                      <div className="min-w-0 flex-1">
                        <div className="flex flex-wrap items-center gap-1.5">
                          <span
                            className={`inline-flex rounded px-1.5 py-0.5 text-[10px] font-bold leading-none ${
                              isCbt
                                ? "border border-violet-200 bg-violet-50 text-violet-900"
                                : "border border-[#FDBA74] bg-[#FFF3EB] text-[#9A3412]"
                            }`}
                          >
                            {isCbt ? "CBT" : "Tugas"}
                          </span>
                          <span className="truncate text-[11px] font-semibold text-[#57534E]">
                            {grade.subject_title}
                          </span>
                        </div>
                        <div className="mt-1 truncate text-xs font-bold text-[#1C1917]">
                          {grade.title}
                        </div>
                        <div className="mt-0.5 font-mono text-[10.5px] text-[#78716C] tabular-nums">
                          {formatShortDate(grade.graded_at)}
                        </div>
                      </div>

                      <div className="shrink-0 text-right">
                        <div className="font-mono text-lg font-bold leading-none text-[#1C1917] tabular-nums">
                          {formatScoreNumber(grade.score)}
                        </div>
                        <div className="mt-0.5 font-mono text-[10.5px] text-[#78716C] tabular-nums">
                          / {formatScoreNumber(grade.max_score)}
                        </div>
                      </div>
                    </div>
                  );
                })}
              </div>
            )}
          </section>

          {/* Arsip E-Raport Final */}
          <section className="rounded-2xl border border-[#E7DFD3] bg-white p-5 shadow-xs">
            <div className="mb-3.5 flex items-center justify-between gap-2">
              <div className="flex items-center gap-2">
                <Sparkles className="size-4.5 text-[#C2410C]" />
                <h2 className="font-display text-base font-bold text-[#1C1917]">
                  Arsip E-Raport Final
                </h2>
              </div>
              <Link
                href="/reports"
                className="inline-flex items-center gap-1 text-xs font-semibold text-[#9A3412] hover:text-[#7C2D12]"
              >
                Halaman Rapor <ArrowRight className="size-3.5" />
              </Link>
            </div>

            {finalizedReports.length === 0 ? (
              <div className="rounded-xl border border-dashed border-[#E7DFD3] bg-[#FAF7F2] px-4 py-7 text-center text-xs text-[#78716C]">
                Belum ada E-Raport yang difinalisasi untuk peserta didik ini.
              </div>
            ) : (
              <div className="space-y-2.5">
                {finalizedReports.map((rep) => {
                  const printHref = `/print/report/${encodeURIComponent(student.id)}?academic_year=${encodeURIComponent(rep.academic_year)}&semester=${rep.semester}`;
                  const hashShort = rep.snapshot_hash ? rep.snapshot_hash.slice(0, 12) : "";
                  return (
                    <div
                      key={rep.report_card_id}
                      className="rounded-xl border border-[#E7DFD3] bg-[#FAF7F2] p-3.5"
                    >
                      <div className="flex items-start justify-between gap-2">
                        <div className="min-w-0">
                          <div className="text-sm font-bold text-[#1C1917] tabular-nums">
                            TA {rep.academic_year} · Semester {rep.semester} (
                            {rep.semester === 1 ? "Ganjil" : "Genap"})
                          </div>
                          <div className="mt-0.5 flex flex-wrap items-center gap-2 text-[11px] text-[#57534E]">
                            <span className="inline-flex items-center gap-1 font-semibold text-emerald-800">
                              <ShieldCheck className="size-3.5 text-emerald-600" />
                              Final Terkunci
                            </span>
                            {rep.finalized_at && (
                              <span className="font-mono text-[#78716C] tabular-nums">
                                {formatShortDate(rep.finalized_at)}
                              </span>
                            )}
                          </div>
                          {hashShort && (
                            <div className="mt-1 font-mono text-[10px] text-[#78716C]">
                              SHA-256: {hashShort}…
                            </div>
                          )}
                        </div>
                        <Link
                          href={printHref}
                          className="inline-flex min-h-9 shrink-0 items-center gap-1.5 rounded-xl bg-[#C2410C] px-3 py-1.5 text-xs font-semibold text-white transition hover:bg-[#9A3412]"
                        >
                          <Printer className="size-3.5" />
                          Pratinjau
                        </Link>
                      </div>
                    </div>
                  );
                })}
              </div>
            )}
          </section>
        </div>
      </div>
    </div>
  );
}
