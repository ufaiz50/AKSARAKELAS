import type { EntityId } from "@/types/api";

export type ReportPaperSize = "a4" | "f4";

export type P5Rating = "BB" | "MB" | "BSH" | "SAB";

export type EkskulPredicate = "Sangat Baik" | "Baik" | "Cukup" | "Kurang";

export type PromotionDecisionType =
  | "naik_kelas"
  | "tinggal_kelas"
  | "lulus"
  | "tidak_lulus";

export const P5_RATINGS: readonly P5Rating[] = ["BB", "MB", "BSH", "SAB"] as const;

export const P5_RATING_LABELS: Record<P5Rating, string> = {
  BB: "Belum Berkembang",
  MB: "Mulai Berkembang",
  BSH: "Berkembang Sesuai Harapan",
  SAB: "Sangat Berkembang",
};

export const P5_DEFAULT_DIMENSIONS: readonly string[] = [
  "Beriman, Bertakwa kepada Tuhan YME, dan Berakhlak Mulia",
  "Berkebinekaan Global",
  "Bergotong Royong",
  "Mandiri",
  "Bernalar Kritis",
  "Kreatif",
] as const;

export const P5_DEFAULT_THEMES: readonly string[] = [
  "Gaya Hidup Berkelanjutan",
  "Kearifan Lokal",
  "Bhinneka Tunggal Ika",
  "Bangunlah Jiwa dan Raganya",
  "Suara Demokrasi",
  "Rekayasa dan Teknologi",
  "Kewirausahaan",
] as const;

export const EKSKUL_PREDICATES: readonly EkskulPredicate[] = [
  "Sangat Baik",
  "Baik",
  "Cukup",
  "Kurang",
] as const;

export function isTerminalGradeLevel(gradeLevel?: number | null): boolean {
  return gradeLevel === 6 || gradeLevel === 9 || gradeLevel === 12;
}

export function formatNipConditional(raw?: string | null): string | null {
  if (!raw) return null;
  const trimmed = raw.trim();
  if (!trimmed || trimmed === "-") return null;
  return `NIP. ${trimmed}`;
}

export function getAllowedPromotionOptions(gradeLevel?: number | null): Array<{
  value: PromotionDecisionType;
  label: string;
}> {
  if (isTerminalGradeLevel(gradeLevel)) {
    return [
      { value: "lulus", label: "Lulus" },
      { value: "tidak_lulus", label: "Tidak Lulus" },
    ];
  }
  return [
    { value: "naik_kelas", label: "Naik Kelas" },
    { value: "tinggal_kelas", label: "Tinggal Kelas" },
  ];
}

export function formatGradeRoman(grade?: number | null): string {
  switch (grade) {
    case 1:
      return "I (1)";
    case 2:
      return "II (2)";
    case 3:
      return "III (3)";
    case 4:
      return "IV (4)";
    case 5:
      return "V (5)";
    case 6:
      return "VI (6)";
    case 7:
      return "VII (7)";
    case 8:
      return "VIII (8)";
    case 9:
      return "IX (9)";
    case 10:
      return "X (10)";
    case 11:
      return "XI (11)";
    case 12:
      return "XII (12)";
    default:
      return grade ? String(grade) : "-";
  }
}

/* -------------------------------------------------------------------------- */
/*  P5 (Projek Penguatan Profil Pelajar Pancasila)                            */
/* -------------------------------------------------------------------------- */

export type P5DimensionItem = {
  code?: string;
  dimension: string;
  sub_element?: string;
  target_phase?: string;
};

export type P5DimensionRating = {
  code?: string;
  dimension: string;
  sub_element?: string;
  rating: P5Rating;
};

export type P5Project = {
  id: string;
  school_id: string;
  class_id: string;
  academic_year: string;
  semester: number;
  theme: string;
  title: string;
  description?: string;
  dimensions_json?: string;
  dimensions: P5DimensionItem[];
  sort_order: number;
  created_by?: string | null;
  created_at?: string;
  updated_at?: string;
};

export type P5StudentAssessment = {
  id: string;
  school_id: string;
  project_id: string;
  student_id: string;
  dimension_ratings_json?: string;
  dimension_ratings: P5DimensionRating[];
  process_notes?: string;
  updated_by?: string | null;
  created_at?: string;
  updated_at?: string;
};

export type P5AssessmentsListData = {
  project: P5Project;
  assessments: P5StudentAssessment[];
};

export type CreateP5ProjectPayload = {
  school_id?: string;
  class_id: string;
  academic_year: string;
  semester: number;
  theme: string;
  title: string;
  description?: string;
  dimensions: P5DimensionItem[];
  sort_order?: number;
};

export type UpdateP5ProjectPayload = {
  school_id?: string;
  theme?: string;
  title?: string;
  description?: string;
  dimensions?: P5DimensionItem[];
  sort_order?: number;
};

export type BulkUpsertP5AssessmentsPayload = {
  school_id?: string;
  items: Array<{
    student_id: string;
    dimension_ratings: P5DimensionRating[];
    process_notes: string;
  }>;
};

/* -------------------------------------------------------------------------- */
/*  Extracurriculars                                                          */
/* -------------------------------------------------------------------------- */

export type StudentExtracurricular = {
  id: string;
  school_id: string;
  student_id: string;
  class_id: string;
  academic_year: string;
  semester: number;
  activity_name: string;
  predicate: EkskulPredicate;
  description?: string;
  sort_order: number;
  updated_by?: string | null;
  created_at?: string;
  updated_at?: string;
};

export type ExtracurricularActivityInput = {
  activity_name: string;
  predicate: EkskulPredicate;
  description: string;
  sort_order?: number;
};

export type BulkUpsertExtracurricularsPayload = {
  school_id?: string;
  class_id: string;
  academic_year: string;
  semester: number;
  items: Array<{
    student_id: string;
    activities: ExtracurricularActivityInput[];
  }>;
};

/* -------------------------------------------------------------------------- */
/*  Promotion / Graduation Decisions                                          */
/* -------------------------------------------------------------------------- */

export type StudentPromotionDecision = {
  id: string;
  school_id: string;
  student_id: string;
  class_id: string;
  academic_year: string;
  semester: number;
  decision: PromotionDecisionType;
  target_grade_level?: number | null;
  decision_note?: string;
  decided_by?: string | null;
  decided_at?: string;
  created_at?: string;
  updated_at?: string;
};

export type PromotionItemInput = {
  student_id: string;
  decision: PromotionDecisionType;
  target_grade_level?: number | null;
  decision_note: string;
};

export type BulkUpsertPromotionsPayload = {
  school_id?: string;
  class_id: string;
  academic_year: string;
  semester: number;
  items: PromotionItemInput[];
};

/* -------------------------------------------------------------------------- */
/*  Kurikulum Merdeka Report Checklist (Enhanced Slice 3.3)                   */
/* -------------------------------------------------------------------------- */

export type KurmerChecklistItem = {
  student_id: EntityId;
  student_name: string;
  complete: boolean;
  missing: string[];
  required_grades: number;
  completed_grades: number;
  missing_subjects?: string[];
  required_p5_projects?: number;
  completed_p5_projects?: number;
  missing_p5_projects?: string[];
  checks: Record<string, boolean>;
};

export type KurmerChecklistResult = {
  class_id: EntityId;
  academic_year: string;
  semester: number;
  school_complete: boolean;
  missing_school_fields?: string[];
  total: number;
  ready_count: number;
  students: KurmerChecklistItem[];
  assessed_categories?: string[];
};

/* -------------------------------------------------------------------------- */
/*  Kurikulum Merdeka Report Snapshot v2                                      */
/* -------------------------------------------------------------------------- */

export type KurmerSnapshotSchool = {
  id: string;
  name: string;
  jenjang: string;
  npsn: string;
  address: string;
  desa?: string;
  kecamatan?: string;
  kabupaten?: string;
  province?: string;
  postal_code?: string;
  phone?: string;
  logo?: string;
  report_watermark_enabled: boolean;
  report_place: string;
  report_date: string;
  principal_name: string;
  principal_nip?: string;
  homeroom_teacher_name: string;
  homeroom_teacher_nip?: string;
};

export type KurmerSnapshotStudent = {
  id: string;
  name: string;
  nis: string;
  nisn: string;
  class_id: string;
  class_name: string;
  grade_level: number;
  fase: string;
  parent_name?: string;
};

export type KurmerSnapshotSubjectRow = {
  no: number;
  subject_id: string;
  code?: string;
  subject_name: string;
  subject_group: string;
  order_no: number;
  final_score?: number | null;
  final_score_rounded: number;
  predicate?: string;
  final_description: string;
};

export type KurmerSnapshotSubjectGroup = {
  group_key: string;
  group_label: string;
  subjects: KurmerSnapshotSubjectRow[];
};

export type KurmerSnapshotP5Project = {
  project_id: string;
  theme: string;
  title: string;
  description?: string;
  dimensions: P5DimensionItem[];
  dimension_ratings: P5DimensionRating[];
  process_notes?: string;
};

export type KurmerSnapshotExtracurricular = {
  no: number;
  activity_name: string;
  predicate: string;
  description: string;
};

export type KurmerSnapshotAttendance = {
  sick_days: number;
  permission_days: number;
  absent_days: number;
  present_days?: number;
};

export type KurmerSnapshotPromotion = {
  decision: PromotionDecisionType | string;
  decision_label: string;
  target_grade_level?: number | null;
  decision_note?: string;
};

export type KurmerReportSnapshotV2 = {
  snapshot_version: 2;
  status: "draft" | "finalized" | string;
  academic_year: string;
  semester: number;
  semester_label: string;
  generated_at: string;
  finalized_at?: string;
  school: KurmerSnapshotSchool;
  student: KurmerSnapshotStudent;
  intrakurikuler: KurmerSnapshotSubjectGroup[];
  subjects: KurmerSnapshotSubjectRow[];
  p5_projects: KurmerSnapshotP5Project[];
  extracurriculars: KurmerSnapshotExtracurricular[];
  attendance: KurmerSnapshotAttendance;
  homeroom_note: string;
  promotion_decision?: KurmerSnapshotPromotion | null;
};

export type StudentReportSnapshotResponse = {
  status: "draft" | "finalized" | string;
  snapshot_version: number;
  snapshot_hash: string;
  snapshot_verified: boolean;
  report: KurmerReportSnapshotV2 | Record<string, unknown>;
};

export function isKurmerSnapshotV2(
  res: StudentReportSnapshotResponse | null | undefined,
): res is StudentReportSnapshotResponse & { report: KurmerReportSnapshotV2 } {
  if (!res) return false;
  if (res.snapshot_version === 2) return true;
  const rep = res.report as { snapshot_version?: unknown } | undefined;
  return rep?.snapshot_version === 2;
}
