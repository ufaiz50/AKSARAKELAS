export type AssessmentReportLayout =
  | "auto"
  | "matrix_checklist"
  | "narrative_evidence"
  | "numeric_table";

export type AssessmentType = {
  id: string;
  school_id?: string | null;
  name: string;
  category?: string;
  input_type: "number" | "select";
  options: string;
  min_score?: number | null;
  max_score?: number | null;
  report_layout?: "auto" | "matrix_checklist" | "narrative_evidence" | "numeric_table";
};

