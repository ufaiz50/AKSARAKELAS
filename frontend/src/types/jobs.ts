import type { ReportPaperSize } from "@/types/eraport_v2";

export type BackgroundJobType = "report_zip_export" | "leger_excel_export";

export type BackgroundJobStatus =
  | "queued"
  | "running"
  | "completed"
  | "failed"
  | "canceled";

export type ReportZipExportScope = "class" | "school";

export interface ExportZipRequest {
  school_id?: string;
  scope: ReportZipExportScope;
  class_id?: string;
  academic_year: string;
  semester: number;
  paper?: ReportPaperSize;
}

export interface ExportLegerRequest {
  school_id?: string;
  class_id: string;
  academic_year: string;
  semester: number;
}

export interface ReportZipExportPayload {
  scope?: ReportZipExportScope;
  class_id?: string;
  academic_year?: string;
  semester?: number;
  paper?: ReportPaperSize;
}

export interface LegerExcelExportPayload {
  class_id?: string;
  academic_year?: string;
  semester?: number;
}

export interface BackgroundJobResultMeta {
  file_name?: string;
  file_size?: number;
  sha256?: string;
  report_count?: number;
  scope?: ReportZipExportScope;
  class_id?: string;
  class_name?: string;
  student_count?: number;
  subject_count?: number;
  academic_year?: string;
  semester?: number;
  paper?: ReportPaperSize;
}

export interface BackgroundJob {
  id: string;
  school_id: string;
  created_by_user_id: string;
  job_type: BackgroundJobType;
  status: BackgroundJobStatus;
  progress: number;
  payload?: ReportZipExportPayload | LegerExcelExportPayload;
  result_media_id?: string | null;
  result_meta?: BackgroundJobResultMeta;
  download_url?: string;
  presign_url?: string;
  error_message?: string;
  attempts: number;
  max_attempts: number;
  started_at?: string | null;
  finished_at?: string | null;
  expires_at?: string | null;
  created_at: string;
  updated_at: string;
}

export interface BackgroundJobsListMeta {
  offset: number;
  limit: number;
  total: number;
  count: number;
}

export interface BackgroundJobsListResponse {
  data: BackgroundJob[];
  meta: BackgroundJobsListMeta;
}

export interface BackgroundJobEnvelope {
  data: BackgroundJob;
}

export function isBackgroundJobActive(status: BackgroundJobStatus): boolean {
  return status === "queued" || status === "running";
}

/* -------------------------------------------------------------------------- */
/*  4-Gate E-Raport Release Readiness                                         */
/* -------------------------------------------------------------------------- */

export interface ProfileGateResult {
  passed: boolean;
  missing_fields: string[];
  has_npsn: boolean;
  has_headmaster_sign: boolean;
  has_school_stamp: boolean;
  has_report_date: boolean;
  issues: string[];
}

export interface ReadinessIncompleteClass {
  class_id: string;
  class_name: string;
  total_students: number;
  ready_students: number;
  finalized_students: number;
  incomplete_students: number;
}

export interface CoverageGateResult {
  passed: boolean;
  total_classes: number;
  total_students: number;
  ready_students: number;
  finalized_students: number;
  incomplete_classes: ReadinessIncompleteClass[];
  issues: string[];
}

export interface IntegrityGateResult {
  passed: boolean;
  checked_snapshots: number;
  hash_mismatches: number;
  empty_snapshots: number;
  invalid_weight_configs: number;
  issues: string[];
}

export interface SecurityGateResult {
  passed: boolean;
  storage_ready: boolean;
  subscription_active: boolean;
  active_expired_cbt_attempts_stuck: number;
  audit_logging_active: boolean;
  jwt_secret_configured: boolean;
  issues: string[];
}

export interface ReleaseReadinessGates {
  profile: ProfileGateResult;
  coverage: CoverageGateResult;
  integrity: IntegrityGateResult;
  security: SecurityGateResult;
}

export interface ReleaseReadinessResponse {
  school_id: string;
  academic_year: string;
  semester: number;
  class_id?: string;
  evaluated_at: string;
  overall_ready: boolean;
  gates: ReleaseReadinessGates;
}

export interface ReleaseReadinessEnvelope {
  data: ReleaseReadinessResponse;
}
