export type GradebookComponent = "formatif" | "sumatif" | "sas_sat";

export type GradebookSourceType = "manual" | "lms_assignment" | "cbt_exam";

export type GradebookRoundingMode = "half_up_int" | "half_up_2dp";

export type GradebookWeightSource =
  | "teaching_assignment"
  | "school_default"
  | "system_default";

export type GradebookCBTSyncPolicy = "highest" | "latest";

export type GradebookWeightConfig = {
  id?: string;
  school_id: string;
  academic_year_id: string;
  semester_id: string;
  teaching_assignment_id?: string | null;
  formatif_weight: number;
  sumatif_weight: number;
  sas_sat_weight: number;
  rounding_mode: GradebookRoundingMode | string;
  kktp_threshold: number;
  updated_by?: string | null;
  created_at?: string;
  updated_at?: string;
};

export type GradebookColumn = {
  id: string;
  school_id: string;
  teaching_assignment_id: string;
  title: string;
  component: GradebookComponent;
  learning_objective_id?: string | null;
  source_type: GradebookSourceType | string;
  source_id?: string | null;
  max_score: number;
  column_weight: number;
  sort_order: number;
  is_included_in_final: boolean;
  last_synced_at?: string | null;
  created_by?: string | null;
  created_at: string;
  updated_at: string;
};

export type GradebookScore = {
  id: string;
  school_id: string;
  column_id: string;
  student_id: string;
  raw_score?: number | null;
  normalized_score?: number | null;
  is_manual_override: boolean;
  notes?: string;
  graded_by?: string | null;
  graded_at?: string | null;
  created_at?: string;
  updated_at?: string;
};

export type SubjectFinalGrade = {
  id: string;
  school_id: string;
  teaching_assignment_id: string;
  class_id: string;
  subject_id: string;
  student_id: string;
  enrollment_id?: string | null;
  academic_year: string;
  semester: number;
  formatif_avg?: number | null;
  sumatif_avg?: number | null;
  sas_sat_avg?: number | null;
  final_score?: number | null;
  final_score_rounded?: number | null;
  predicate?: string | null;
  highest_tp_id?: string | null;
  lowest_tp_id?: string | null;
  generated_description?: string;
  final_description?: string;
  manually_edited_description: boolean;
  ai_assisted: boolean;
  weight_snapshot_json?: string | null;
  computed_at?: string;
  updated_by?: string | null;
  created_at?: string;
  updated_at?: string;
};

export type GradebookStudentRow = {
  student_id: string;
  student_name: string;
  nis?: string;
  nisn?: string;
  report_locked: boolean;
  incomplete_components: GradebookComponent[];
  scores: GradebookScore[];
  final_grade?: SubjectFinalGrade | null;
};

export type GradebookTeachingAssignmentMeta = {
  id: string;
  school_id: string;
  academic_year_id: string;
  semester_id: string;
  class_id: string;
  subject_id: string;
  teacher_id: string;
  is_active: boolean;
};

export type ClassroomGradebookData = {
  teaching_assignment: GradebookTeachingAssignmentMeta;
  academic_year: string;
  semester: number;
  class_name: string;
  subject_title: string;
  weight_config: GradebookWeightConfig;
  weight_source: GradebookWeightSource;
  columns: GradebookColumn[];
  students: GradebookStudentRow[];
  scores: GradebookScore[];
  subject_final_grades: SubjectFinalGrade[];
  is_learner_view: boolean;
};

export type ClassroomGradebookResponse = {
  data: ClassroomGradebookData;
};

export type GetWeightsResponse = {
  data: GradebookWeightConfig;
  source: GradebookWeightSource;
};

export type UpsertWeightsPayload = {
  school_id?: string | null;
  academic_year_id: string;
  semester_id: string;
  teaching_assignment_id?: string | null;
  formatif_weight: number;
  sumatif_weight: number;
  sas_sat_weight: number;
  rounding_mode: GradebookRoundingMode;
  kktp_threshold: number;
};

export type UpsertWeightsResponse = {
  data: GradebookWeightConfig;
  recalculated_count: number;
};

export type CreateGradebookColumnPayload = {
  title: string;
  component: GradebookComponent;
  learning_objective_id?: string | null;
  max_score?: number;
  column_weight?: number;
  sort_order?: number;
  is_included_in_final?: boolean;
};

export type UpdateGradebookColumnPayload = {
  title?: string;
  component?: GradebookComponent;
  learning_objective_id?: string | null;
  max_score?: number;
  column_weight?: number;
  sort_order?: number;
  is_included_in_final?: boolean;
};

export type BulkScoreEntry = {
  column_id: string;
  student_id: string;
  raw_score: number | null;
  notes?: string;
};

export type BulkUpsertScoresPayload = {
  scores: BulkScoreEntry[];
  strict?: boolean;
};

export type BulkUpsertScoresResponse = {
  saved_count: number;
  locked_count: number;
  locked_student_ids: string[];
  final_grades: SubjectFinalGrade[];
};

export type SyncLMSPayload = {
  assignment_ids?: string[];
  student_id?: string | null;
  overwrite_manual?: boolean;
  strict?: boolean;
};

export type SyncLMSResponse = {
  synced_columns: number;
  synced_count: number;
  skipped_manual_count: number;
  locked_count: number;
  locked_student_ids: string[];
  final_grades: SubjectFinalGrade[];
};

export type SyncCBTPayload = {
  exam_ids?: string[];
  policy?: GradebookCBTSyncPolicy;
  student_id?: string | null;
  overwrite_manual?: boolean;
  strict?: boolean;
};

export type SyncCBTResponse = {
  policy: GradebookCBTSyncPolicy;
  swept_attempts_count: number;
  synced_columns: number;
  synced_count: number;
  skipped_manual_count: number;
  locked_count: number;
  locked_student_ids: string[];
  final_grades: SubjectFinalGrade[];
};

export type GenerateDescriptionsPayload = {
  student_ids?: string[];
  use_ai?: boolean;
  overwrite_manual?: boolean;
  strict?: boolean;
};

export type GenerateDescriptionsResponse = {
  data: SubjectFinalGrade[];
  generated_count: number;
  skipped_manual_count: number;
  ai_assisted_count: number;
  locked_count: number;
  locked_student_ids: string[];
};

export type UpdateSubjectGradeDescriptionPayload = {
  final_description?: string;
  reset_to_default?: boolean;
};

export type LockedErrorDetail = {
  error?: string;
  locked_count?: number;
  locked_student_ids?: string[];
};

export const GRADEBOOK_COMPONENT_LABELS: Record<GradebookComponent, string> = {
  formatif: "Formatif",
  sumatif: "Sumatif",
  sas_sat: "SAS / SAT",
};

export const GRADEBOOK_COMPONENT_SHORT: Record<GradebookComponent, string> = {
  formatif: "Formatif",
  sumatif: "Sumatif",
  sas_sat: "SAS/SAT",
};

export const GRADEBOOK_SOURCE_LABELS: Record<GradebookSourceType, string> = {
  manual: "Manual",
  lms_assignment: "Tugas LMS",
  cbt_exam: "Kuis CBT",
};

export const GRADEBOOK_WEIGHT_SOURCE_LABELS: Record<GradebookWeightSource, string> = {
  teaching_assignment: "Khusus Kelas Ini",
  school_default: "Default Sekolah",
  system_default: "Default Sistem",
};
