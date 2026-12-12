import type { StudentAccessSession, StudentTokenCard } from "@/types/lms";

export type CBTQuestionType =
  | "mcq_single"
  | "mcq_multi"
  | "true_false"
  | "short_answer"
  | "essay";

export type CBTDifficulty = "easy" | "medium" | "hard";

export type CBTAssessmentCategory = "formatif" | "sumatif" | "sas_sat";

export type CBTExamStatus = "draft" | "published" | "closed";

export type CBTShowResultMode = "never" | "after_submit" | "after_close";

export type CBTAttemptStatus =
  | "in_progress"
  | "submitted"
  | "auto_submitted"
  | "graded";

export type CBTQuestionOptionStored = {
  key: string;
  text_html: string;
  media_object_id?: string | null;
  is_correct?: boolean;
};

export type CBTTrueFalseAnswerKey = {
  value: boolean;
};

export type CBTShortAnswerKey = {
  accepted: string[];
  case_sensitive: boolean;
};

export type CBTEssayAnswerKey = {
  rubric?: string;
  sample_answer?: string;
};

/**
 * Staff/Teacher Bank Soal DTO matching backend `models.CBTQuestion`.
 */
export type CBTQuestion = {
  id: string;
  school_id: string;
  subject_id: string;
  learning_objective_id?: string | null;
  author_user_id?: string | null;
  question_type: CBTQuestionType;
  stem_html: string;
  media_object_id?: string | null;
  options_json?: string | null;
  answer_key_json?: string | null;
  explanation_html?: string;
  difficulty: CBTDifficulty;
  default_points: number;
  is_shared_school: boolean;
  created_at: string;
  updated_at: string;
};

export type CBTExam = {
  id: string;
  school_id: string;
  teaching_assignment_id: string;
  title: string;
  instructions_html?: string;
  assessment_category: CBTAssessmentCategory;
  duration_minutes: number;
  opens_at: string;
  closes_at: string;
  grace_seconds: number;
  shuffle_questions: boolean;
  shuffle_options: boolean;
  max_attempts: number;
  require_session_token: boolean;
  show_result_mode: CBTShowResultMode;
  show_correct_answers: boolean;
  status: CBTExamStatus;
  created_by?: string | null;
  created_at: string;
  updated_at: string;
};

export type CBTExamQuestion = {
  id: string;
  school_id: string;
  exam_id: string;
  question_id: string;
  learning_objective_id?: string | null;
  sort_order: number;
  points: number;
  created_at?: string;
};

export type CBTExamQuestionWithBank = CBTExamQuestion & {
  question?: CBTQuestion;
};

export type CBTExamStats = {
  question_count: number;
  total_attempts: number;
  in_progress_count: number;
  submitted_count: number;
  graded_count: number;
  essay_pending_count: number;
};

export type TeacherCBTExamDetailData = {
  exam: CBTExam;
  questions: CBTExamQuestionWithBank[];
  total_points: number;
  stats: CBTExamStats;
  server_now: string;
};

/**
 * Sanitized exam summary returned to siswa / orang_tua (no keys or questions).
 */
export type StudentCBTExamMetaDTO = {
  id: string;
  school_id: string;
  teaching_assignment_id: string;
  title: string;
  instructions_html?: string;
  assessment_category: CBTAssessmentCategory;
  duration_minutes: number;
  opens_at: string;
  closes_at: string;
  grace_seconds: number;
  max_attempts: number;
  require_session_token: boolean;
  show_result_mode: CBTShowResultMode;
  status: CBTExamStatus;
  question_count: number;
  total_points: number;
};

export type StudentCBTAttemptSummaryDTO = {
  id: string;
  exam_id: string;
  attempt_no: number;
  status: CBTAttemptStatus;
  started_at: string;
  expires_at: string;
  submitted_at?: string | null;
  final_score?: number | null;
  needs_essay_grading: boolean;
};

export type StudentCBTExamDetailData = {
  exam: StudentCBTExamMetaDTO;
  my_attempts: StudentCBTAttemptSummaryDTO[];
  server_now: string;
};

/**
 * Sanitized student option DTO (physically omits `is_correct`).
 */
export type StudentCBTOptionDTO = {
  key: string;
  text_html: string;
  media_object_id?: string | null;
};

/**
 * Sanitized student question DTO (physically omits answer keys & explanations).
 */
export type StudentCBTQuestionDTO = {
  exam_question_id: string;
  question_id: string;
  order: number;
  question_type: CBTQuestionType;
  stem_html: string;
  media_object_id?: string | null;
  points: number;
  options?: StudentCBTOptionDTO[];
};

export type CBTAnswerPayload =
  | { selected_key: string }
  | { selected_keys: string[] }
  | { value: boolean }
  | { text: string };

export type StudentCBTSavedAnswerDTO = {
  exam_question_id: string;
  answer?: CBTAnswerPayload | null;
  client_seq: number;
  is_flagged: boolean;
};

export type StudentCBTAttemptDTO = {
  id: string;
  exam_id: string;
  exam_title: string;
  attempt_no: number;
  status: CBTAttemptStatus;
  started_at: string;
  expires_at: string;
  grace_seconds: number;
  submitted_at?: string | null;
  questions: StudentCBTQuestionDTO[];
  saved_answers: StudentCBTSavedAnswerDTO[];
  server_now: string;
};

export type CBTAutosaveItemRequest = {
  exam_question_id: string;
  answer: CBTAnswerPayload | null;
  client_seq: number;
  is_flagged: boolean;
};

export type CBTAutosaveResponse = {
  saved_count: number;
  attempt_id?: string;
  server_now: string;
};

export type CBTSubmitAttemptResponseData = {
  id: string;
  exam_id: string;
  attempt_no: number;
  status: CBTAttemptStatus;
  submitted_at?: string | null;
  needs_essay_grading: boolean;
  show_result_mode: CBTShowResultMode;
  server_now: string;
  auto_score?: number;
  manual_score?: number;
  max_score?: number;
  final_score?: number | null;
};

export type CBTResultItemDTO = {
  exam_question_id: string;
  question_id: string;
  order: number;
  question_type: CBTQuestionType;
  stem_html: string;
  points: number;
  student_answer?: CBTAnswerPayload | null;
  is_correct?: boolean | null;
  points_awarded?: number | null;
  grader_feedback?: string;
  correct_answer?: Record<string, unknown> | null;
  explanation_html?: string;
};

export type CBTAttemptResultDTO = {
  attempt_id: string;
  exam_id: string;
  exam_title?: string;
  attempt_no?: number;
  status: CBTAttemptStatus;
  started_at?: string;
  submitted_at?: string | null;
  auto_score?: number;
  manual_score?: number;
  max_score?: number;
  final_score?: number | null;
  needs_essay_grading?: boolean;
  result_hidden: boolean;
  available_at?: string;
  items?: CBTResultItemDTO[];
  server_now: string;
};

export type CBTAttemptRecord = {
  id: string;
  school_id: string;
  exam_id: string;
  student_id: string;
  session_id?: string | null;
  attempt_no: number;
  status: CBTAttemptStatus;
  started_at: string;
  expires_at: string;
  submitted_at?: string | null;
  auto_score: number;
  manual_score: number;
  max_score: number;
  final_score?: number | null;
  needs_essay_grading: boolean;
  created_at: string;
  updated_at: string;
};

export type ProctorAttemptItem = CBTAttemptRecord & {
  student_name: string;
  nis?: string;
  answered_count: number;
};

export type CBTEssayQueueItem = {
  answer_id: string;
  attempt_id: string;
  attempt_no: number;
  attempt_status: CBTAttemptStatus;
  student_id: string;
  student_name: string;
  nis?: string;
  exam_question_id: string;
  question_id: string;
  stem_html: string;
  answer_key_json?: string | null;
  max_points: number;
  student_answer?: CBTAnswerPayload | null;
  points_awarded?: number | null;
  grader_feedback?: string;
  is_graded: boolean;
};

export type CBTExamTokenSessionResponse = {
  data: {
    session: StudentAccessSession;
    count: number;
    cards: StudentTokenCard[];
  };
};

export const CBT_QUESTION_TYPE_LABELS: Record<CBTQuestionType, string> = {
  mcq_single: "Pilihan Ganda",
  mcq_multi: "Pilihan Ganda Majemuk",
  true_false: "Benar / Salah",
  short_answer: "Isian Singkat",
  essay: "Esai / Uraian",
};

export const CBT_DIFFICULTY_LABELS: Record<CBTDifficulty, string> = {
  easy: "Mudah",
  medium: "Sedang",
  hard: "Sulit",
};

export const CBT_CATEGORY_LABELS: Record<CBTAssessmentCategory, string> = {
  formatif: "Formatif",
  sumatif: "Sumatif",
  sas_sat: "SAS / SAT",
};

export const CBT_SHOW_RESULT_LABELS: Record<CBTShowResultMode, string> = {
  never: "Disembunyikan",
  after_submit: "Langsung Setelah Kumpul",
  after_close: "Setelah Ujian Ditutup",
};

export function parseQuestionOptions(raw?: string | null): CBTQuestionOptionStored[] {
  if (!raw || !raw.trim()) return [];
  try {
    const parsed = JSON.parse(raw) as unknown;
    if (!Array.isArray(parsed)) return [];
    return parsed
      .filter((item): item is Record<string, unknown> => Boolean(item && typeof item === "object"))
      .map((item, idx) => ({
        key: typeof item.key === "string" && item.key.trim() ? item.key.trim() : String.fromCharCode(65 + idx),
        text_html: typeof item.text_html === "string" ? item.text_html : "",
        media_object_id:
          typeof item.media_object_id === "string" && item.media_object_id.trim()
            ? item.media_object_id.trim()
            : null,
        is_correct: Boolean(item.is_correct),
      }));
  } catch {
    return [];
  }
}

export function parseJsonObjectSafe(raw?: string | null): Record<string, unknown> | null {
  if (!raw || !raw.trim()) return null;
  try {
    const parsed = JSON.parse(raw) as unknown;
    if (parsed && typeof parsed === "object" && !Array.isArray(parsed)) {
      return parsed as Record<string, unknown>;
    }
    return null;
  } catch {
    return null;
  }
}

export function isAnswerFilled(
  questionType: CBTQuestionType,
  answer?: CBTAnswerPayload | null,
): boolean {
  if (!answer || typeof answer !== "object") return false;
  switch (questionType) {
    case "mcq_single":
      return "selected_key" in answer && typeof answer.selected_key === "string" && answer.selected_key.trim().length > 0;
    case "mcq_multi":
      return "selected_keys" in answer && Array.isArray(answer.selected_keys) && answer.selected_keys.length > 0;
    case "true_false":
      return "value" in answer && typeof answer.value === "boolean";
    case "short_answer":
    case "essay":
      return "text" in answer && typeof answer.text === "string" && answer.text.trim().length > 0;
    default:
      return false;
  }
}

export function formatCountdownHMS(totalSeconds: number): string {
  const safe = Math.max(0, Math.floor(totalSeconds));
  const hrs = Math.floor(safe / 3600);
  const mins = Math.floor((safe % 3600) / 60);
  const secs = safe % 60;
  const pad = (n: number) => String(n).padStart(2, "0");
  if (hrs > 0) {
    return `${pad(hrs)}:${pad(mins)}:${pad(secs)}`;
  }
  return `${pad(mins)}:${pad(secs)}`;
}
