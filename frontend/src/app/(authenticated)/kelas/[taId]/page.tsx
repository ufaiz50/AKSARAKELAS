"use client";

import { Suspense, useState } from "react";
import Link from "next/link";
import { useParams, usePathname, useRouter, useSearchParams } from "next/navigation";
import { useQuery } from "@tanstack/react-query";
import {
  ArrowLeft,
  BookOpen,
  Calculator,
  CalendarCheck2,
  ClipboardCheck,
  FileCheck2,
  KeyRound,
  Loader2,
  Megaphone,
  UserRound,
} from "lucide-react";
import { api } from "@/lib/api/client";
import { auth, canWriteAcademics, isAdminLike, isStudentOrParent } from "@/lib/auth";
import type { LMSClassroomDetail } from "@/types/lms";
import { StreamTab } from "@/components/lms/stream-tab";
import { MaterialsTab } from "@/components/lms/materials-tab";
import { AssignmentsTab } from "@/components/lms/assignments-tab";
import { AttendanceTab } from "@/components/lms/attendance-tab";
import { StudentTokensTab } from "@/components/lms/student-tokens-tab";
import { ClassroomCbtTab } from "@/components/cbt/classroom-cbt-tab";
import { WeightedGradebookPanel } from "@/components/gradebook/weighted-gradebook-panel";

type WorkspaceTab =
  | "stream"
  | "materials"
  | "assignments"
  | "cbt"
  | "gradebook"
  | "attendance"
  | "tokens";

function parseWorkspaceTab(raw: string | null, isStaffRead: boolean): WorkspaceTab | null {
  const normalized = (raw ?? "").trim().toLowerCase();
  switch (normalized) {
    case "stream":
    case "materials":
    case "assignments":
    case "cbt":
    case "gradebook":
    case "attendance":
      return normalized;
    case "tokens":
      return isStaffRead ? "tokens" : null;
    default:
      return null;
  }
}

function ClassroomWorkspaceFallback() {
  return (
    <div className="flex min-h-64 items-center justify-center rounded-2xl border border-[#E7DFD3] bg-white">
      <Loader2 className="mr-2 size-5 animate-spin text-[#C2410C]" />
      <span className="text-sm font-semibold text-slate-600">Memuat ruang Kelas Virtual...</span>
    </div>
  );
}

export default function ClassroomWorkspacePage() {
  return (
    <Suspense fallback={<ClassroomWorkspaceFallback />}>
      <ClassroomWorkspaceContent />
    </Suspense>
  );
}

function ClassroomWorkspaceContent() {
  const params = useParams<{ taId: string }>();
  const taId = typeof params?.taId === "string" ? params.taId : "";
  const router = useRouter();
  const pathname = usePathname();
  const searchParams = useSearchParams();

  const role = auth.getRole();
  const isSuperAdmin = role === "super_admin";
  const canManage = canWriteAcademics(role);
  const isLearner = isStudentOrParent(role);
  const isSiswa = role === "siswa";
  const isOrangTua = role === "orang_tua";
  const isStaffRead = !isLearner;
  const canSyncReport = isAdminLike(role) || role === "wali_kelas";

  const tabParam = searchParams.get("tab");
  const requestedTab = parseWorkspaceTab(tabParam, isStaffRead);
  const syncKey = `${taId}|${tabParam ?? ""}|${isStaffRead ? "1" : "0"}`;

  const [activeTabState, setActiveTabState] = useState<WorkspaceTab>(
    () => requestedTab ?? "materials",
  );
  const [syncedKey, setSyncedKey] = useState<string>(syncKey);

  if (syncKey !== syncedKey) {
    setSyncedKey(syncKey);
    setActiveTabState(requestedTab ?? "materials");
  }

  const activeTab: WorkspaceTab =
    activeTabState === "tokens" && !isStaffRead ? "materials" : activeTabState;

  const handleSelectTab = (nextTab: WorkspaceTab) => {
    if (nextTab === activeTab) return;
    setActiveTabState(nextTab);
    const nextParams = new URLSearchParams(searchParams.toString());
    nextParams.set("tab", nextTab);
    router.replace(`${pathname}?${nextParams.toString()}`, { scroll: false });
  };

  const classroomQuery = useQuery({
    queryKey: ["lms-classroom", taId],
    enabled: Boolean(taId),
    queryFn: async () =>
      (await api.get<{ data: LMSClassroomDetail }>(`/lms/classrooms/${encodeURIComponent(taId)}`))
        .data.data,
  });

  if (classroomQuery.isLoading) {
    return <ClassroomWorkspaceFallback />;
  }

  if (classroomQuery.isError || !classroomQuery.data) {
    return (
      <div className="rounded-2xl border border-rose-200 bg-rose-50 px-6 py-10 text-center">
        <p className="text-base font-bold text-rose-900">Kelas Virtual tidak ditemukan</p>
        <p className="mt-1 text-xs text-rose-700">
          Pastikan Anda memiliki akses ke kelas ini atau sesi Anda masih aktif.
        </p>
        <Link
          href="/kelas"
          className="mt-4 inline-flex min-h-10 items-center gap-1.5 rounded-xl bg-slate-900 px-4 py-2 text-xs font-semibold text-white hover:bg-slate-800"
        >
          <ArrowLeft className="size-4" />
          Kembali ke Daftar Kelas
        </Link>
      </div>
    );
  }

  const detail = classroomQuery.data;
  const { classroom, modules, materials, announcements } = detail;

  const tabs: Array<{
    id: WorkspaceTab;
    label: string;
    icon: React.ComponentType<{ className?: string }>;
    count?: number;
  }> = [
    { id: "stream", label: "Stream", icon: Megaphone, count: announcements.length },
    { id: "materials", label: "Modul & Materi", icon: BookOpen, count: materials.length },
    { id: "assignments", label: "Tugas & Nilai", icon: ClipboardCheck },
    { id: "cbt", label: "Kuis / CBT", icon: FileCheck2 },
    { id: "gradebook", label: "Buku Nilai", icon: Calculator },
    { id: "attendance", label: "Presensi Sesi", icon: CalendarCheck2 },
    ...(isStaffRead ? [{ id: "tokens" as const, label: "Token Sesi", icon: KeyRound }] : []),
  ];

  return (
    <div className="space-y-5">
      {/* Classroom Header */}
      <div className="no-print rounded-2xl border border-[#E7DFD3] bg-white p-5">
        <Link
          href="/kelas"
          className="inline-flex items-center gap-1.5 text-xs font-semibold text-slate-500 transition hover:text-[#9A3412]"
        >
          <ArrowLeft className="size-3.5" />
          Semua Kelas Virtual
        </Link>

        <div className="mt-3 flex flex-wrap items-start justify-between gap-4">
          <div className="min-w-0">
            <div className="flex flex-wrap items-center gap-2">
              <span className="inline-flex rounded-md border border-emerald-200 bg-emerald-50 px-2.5 py-0.5 text-xs font-bold text-emerald-800">
                {classroom.class_name || "Rombel"}
              </span>
              <h1 className="text-xl font-bold tracking-tight text-slate-900 sm:text-2xl">
                {classroom.subject_title || "Mata Pelajaran"}
              </h1>
            </div>
            <div className="mt-1.5 flex items-center gap-1.5 text-xs font-medium text-slate-600">
              <UserRound className="size-3.5 text-slate-400" />
              <span>Guru Pengampu: {classroom.teacher_name || "-"}</span>
            </div>
          </div>

          <div className="flex items-center gap-4 text-xs text-slate-600 tabular-nums">
            <div className="rounded-xl border border-slate-200 bg-slate-50 px-3 py-2 text-center">
              <p className="text-base font-bold text-slate-900">{modules.length}</p>
              <p className="text-[11px] font-medium text-slate-500">Modul</p>
            </div>
            <div className="rounded-xl border border-slate-200 bg-slate-50 px-3 py-2 text-center">
              <p className="text-base font-bold text-slate-900">{materials.length}</p>
              <p className="text-[11px] font-medium text-slate-500">Materi</p>
            </div>
            <div className="rounded-xl border border-slate-200 bg-slate-50 px-3 py-2 text-center">
              <p className="text-base font-bold text-slate-900">{announcements.length}</p>
              <p className="text-[11px] font-medium text-slate-500">Info</p>
            </div>
          </div>
        </div>

        {/* Workspace Tab Bar */}
        <div
          role="tablist"
          aria-label="Navigasi ruang kelas"
          className="mt-5 flex gap-1 overflow-x-auto border-t border-slate-100 pt-3"
        >
          {tabs.map((tab) => {
            const Icon = tab.icon;
            const active = activeTab === tab.id;
            return (
              <button
                key={tab.id}
                type="button"
                role="tab"
                aria-selected={active}
                onClick={() => handleSelectTab(tab.id)}
                className={`inline-flex min-h-10 shrink-0 items-center gap-2 rounded-xl px-3.5 py-2 text-xs font-semibold transition ${
                  active
                    ? "bg-[#C2410C] text-white"
                    : "text-slate-600 hover:bg-slate-100 hover:text-slate-900"
                }`}
              >
                <Icon className="size-4" />
                <span>{tab.label}</span>
                {typeof tab.count === "number" && (
                  <span
                    className={`rounded-md px-1.5 py-0.5 text-[10px] font-bold tabular-nums ${
                      active ? "bg-white/20 text-white" : "bg-slate-100 text-slate-600"
                    }`}
                  >
                    {tab.count}
                  </span>
                )}
              </button>
            );
          })}
        </div>
      </div>

      {/* Active Tab Content */}
      <div>
        {activeTab === "stream" && (
          <StreamTab
            taId={taId}
            announcements={announcements}
            canManage={canManage}
            schoolId={classroom.school_id}
            isSuperAdmin={isSuperAdmin}
          />
        )}

        {activeTab === "materials" && (
          <MaterialsTab
            taId={taId}
            modules={modules}
            materials={materials}
            completedMaterialIds={detail.completed_material_ids}
            canManage={canManage}
            isSiswa={isSiswa}
            schoolId={classroom.school_id}
            isSuperAdmin={isSuperAdmin}
          />
        )}

        {activeTab === "assignments" && (
          <AssignmentsTab
            taId={taId}
            subjectId={classroom.subject_id}
            modules={modules}
            canManage={canManage}
            isStaffRead={isStaffRead}
            isSiswa={isSiswa}
            isOrangTua={isOrangTua}
            schoolId={classroom.school_id}
            isSuperAdmin={isSuperAdmin}
          />
        )}

        {activeTab === "cbt" && (
          <ClassroomCbtTab
            taId={taId}
            subjectId={classroom.subject_id}
            canManage={canManage}
            isStaffRead={isStaffRead}
            isSiswa={isSiswa}
            schoolId={classroom.school_id}
            isSuperAdmin={isSuperAdmin}
          />
        )}

        {activeTab === "gradebook" && (
          <WeightedGradebookPanel
            key={taId}
            taId={taId}
            canManage={canManage}
            isLearner={isLearner}
            schoolId={classroom.school_id}
            isSuperAdmin={isSuperAdmin}
            isAdmin={isAdminLike(role)}
          />
        )}

        {activeTab === "attendance" && (
          <AttendanceTab
            taId={taId}
            classId={classroom.class_id}
            academicYearId={classroom.academic_year_id}
            semesterId={classroom.semester_id}
            canManage={canManage}
            canSyncReport={canSyncReport}
            isLearner={isLearner}
            schoolId={classroom.school_id}
            isSuperAdmin={isSuperAdmin}
          />
        )}

        {activeTab === "tokens" && isStaffRead && (
          <StudentTokensTab
            taId={taId}
            classId={classroom.class_id}
            className={classroom.class_name}
            subjectTitle={classroom.subject_title}
            academicYearId={classroom.academic_year_id}
            semesterId={classroom.semester_id}
            canManage={canManage}
            schoolId={classroom.school_id}
            isSuperAdmin={isSuperAdmin}
          />
        )}
      </div>
    </div>
  );
}
