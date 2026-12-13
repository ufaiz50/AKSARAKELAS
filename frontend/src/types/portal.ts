export type PortalStudentSummary = {
  id: string;
  nama: string;
  nis?: string;
  nisn?: string;
  class_id?: string | null;
  class_name?: string;
  grade_level?: number | null;
  fase?: string;
  foto?: string;
};

export type PortalTerm = {
  academic_year_id?: string;
  academic_year?: string;
  semester_id?: string;
  semester_name?: string;
  semester_order?: number;
};

export type PortalScheduleItem = {
  id: string;
  teaching_assignment_id: string;
  subject_id: string;
  subject_title: string;
  teacher_name: string;
  day_of_week: number;
  start_time: string;
  end_time: string;
  room?: string;
};

export type PortalUpcomingAssignment = {
  id: string;
  teaching_assignment_id: string;
  subject_id: string;
  subject_title: string;
  title: string;
  assessment_category: string;
  max_score: number;
  due_at?: string | null;
  allow_late: boolean;
  submission_status: string;
  is_overdue: boolean;
  score?: number | null;
};

export type PortalUpcomingCBTExam = {
  id: string;
  teaching_assignment_id: string;
  subject_id: string;
  subject_title: string;
  title: string;
  assessment_category: string;
  duration_minutes: number;
  opens_at: string;
  closes_at: string;
  max_attempts: number;
  require_session_token: boolean;
  show_result_mode: string;
  status: string;
  attempt_status: string;
  attempts_used: number;
};

export type PortalRecentGrade = {
  source: "lms_assignment" | "cbt_exam" | string;
  entity_id: string;
  teaching_assignment_id: string;
  subject_id: string;
  subject_title: string;
  title: string;
  score: number;
  max_score: number;
  graded_at: string;
};

export type PortalAttendanceSummary = {
  hadir: number;
  sakit: number;
  izin: number;
  alfa: number;
};

export type PortalFinalizedReport = {
  report_card_id: string;
  academic_year: string;
  semester: number;
  finalized_at?: string | null;
  snapshot_hash?: string;
  snapshot_version: number;
};

export type StudentPortalOverview = {
  student: PortalStudentSummary;
  term: PortalTerm;
  today_schedule: PortalScheduleItem[];
  upcoming_assignments: PortalUpcomingAssignment[];
  upcoming_cbt_exams: PortalUpcomingCBTExam[];
  recent_grades: PortalRecentGrade[];
  attendance_summary: PortalAttendanceSummary;
  finalized_reports: PortalFinalizedReport[];
  unread_notifications: number;
};

export type PortalChildSummary = {
  student_id: string;
  nama: string;
  nis?: string;
  nisn?: string;
  class_id?: string | null;
  class_name?: string;
  relationship: string;
  is_primary: boolean;
};

export type ParentPortalOverview = {
  children: PortalChildSummary[];
  selected_student_id: string;
  overview: StudentPortalOverview | null;
};

export type NotificationCategory =
  | "material_published"
  | "announcement_posted"
  | "assignment_published"
  | "assignment_graded"
  | "cbt_published"
  | "report_finalized"
  | "subscription_billing"
  | "system";

export type NotificationItem = {
  id: string;
  school_id: string;
  recipient_user_id: string;
  recipient_role: string;
  category: NotificationCategory | string;
  title: string;
  body: string;
  entity_type?: string | null;
  entity_id?: string | null;
  action_url: string;
  metadata_json?: string | null;
  is_read: boolean;
  read_at?: string | null;
  created_at: string;
};

export type NotificationsMeta = {
  offset: number;
  limit: number;
  total: number;
  unread_count: number;
};

export type NotificationsListResponse = {
  data: NotificationItem[];
  meta: NotificationsMeta;
};

export type MarkAllNotificationsReadResponse = {
  data: {
    updated: number;
    unread_count: number;
  };
};

export type NotificationCategoryMeta = {
  key: NotificationCategory;
  label: string;
  badgeClass: string;
};

export const NOTIFICATION_CATEGORY_FILTERS: readonly NotificationCategoryMeta[] = [
  {
    key: "material_published",
    label: "Materi",
    badgeClass: "border-sky-200 bg-sky-50 text-sky-900",
  },
  {
    key: "announcement_posted",
    label: "Pengumuman",
    badgeClass: "border-amber-200 bg-amber-50 text-amber-900",
  },
  {
    key: "assignment_published",
    label: "Tugas",
    badgeClass: "border-[#FDBA74] bg-[#FFF3EB] text-[#9A3412]",
  },
  {
    key: "assignment_graded",
    label: "Nilai",
    badgeClass: "border-emerald-200 bg-emerald-50 text-emerald-900",
  },
  {
    key: "cbt_published",
    label: "CBT",
    badgeClass: "border-violet-200 bg-violet-50 text-violet-900",
  },
  {
    key: "report_finalized",
    label: "Rapor",
    badgeClass: "border-teal-200 bg-teal-50 text-teal-900",
  },
  {
    key: "subscription_billing",
    label: "Lisensi",
    badgeClass: "border-rose-200 bg-rose-50 text-rose-900",
  },
  {
    key: "system",
    label: "Sistem",
    badgeClass: "border-[#E7DFD3] bg-[#F4EDE2] text-[#57534E]",
  },
] as const;

export function getNotificationCategoryMeta(category?: string | null): NotificationCategoryMeta {
  const norm = (category ?? "").trim().toLowerCase();
  const found = NOTIFICATION_CATEGORY_FILTERS.find((item) => item.key === norm);
  return (
    found ?? {
      key: "system",
      label: "Sistem",
      badgeClass: "border-[#E7DFD3] bg-[#F4EDE2] text-[#57534E]",
    }
  );
}

export function formatRelativeNotificationTime(iso?: string | null): string {
  if (!iso) return "";
  const parsed = new Date(iso);
  if (Number.isNaN(parsed.getTime())) return "";
  const diffSec = Math.floor((Date.now() - parsed.getTime()) / 1000);
  if (diffSec < 60) return "Baru saja";
  const diffMin = Math.floor(diffSec / 60);
  if (diffMin < 60) return `${diffMin} mnt lalu`;
  const diffHour = Math.floor(diffMin / 60);
  if (diffHour < 24) return `${diffHour} jam lalu`;
  const diffDay = Math.floor(diffHour / 24);
  if (diffDay < 7) return `${diffDay} hari lalu`;
  return parsed.toLocaleDateString("id-ID", {
    day: "numeric",
    month: "short",
    year: "numeric",
  });
}

export function sanitizeInternalActionUrl(url?: string | null): string | null {
  if (!url) return null;
  const trimmed = url.trim();
  if (!/^\/(?![\\/])[^\x00-\x1f\x7f\\]*$/.test(trimmed)) return null;
  try {
    const parsed = new URL(trimmed, "https://internal.invalid");
    if (parsed.origin !== "https://internal.invalid") return null;
  } catch {
    return null;
  }
  return trimmed;
}
