export type StudentSessionMeta = {
  studentId: string;
  studentName: string;
  nis?: string;
  nisn?: string;
  classId: string;
  className?: string;
  sessionId: string;
  sessionTitle: string;
  sessionType: string;
  targetEntityType?: string | null;
  targetEntityId?: string | null;
  tokenScope?: string | null;
  teachingAssignmentId?: string | null;
  expiresAt: string;
  isTokenSession: true;
};

export type RedeemStudentTokenResponse = {
  token: string;
  access_token: string;
  expires_in: number;
  expires_at: string;
  student: {
    id: string;
    nama: string;
    nis?: string;
    nisn?: string;
    class_id?: string;
  };
  session: {
    id: string;
    title: string;
    session_type: string;
    target_entity_type?: string | null;
    target_entity_id?: string | null;
    class_id: string;
    teaching_assignment_id?: string | null;
    expires_at: string;
  };
};

export type StudentAccessSession = {
  id: string;
  school_id: string;
  academic_year_id: string;
  semester_id: string;
  class_id: string;
  teaching_assignment_id?: string | null;
  session_type: "lms_class" | "lms_assignment" | "cbt_exam" | string;
  target_entity_type?: string;
  target_entity_id?: string | null;
  title: string;
  starts_at: string;
  expires_at: string;
  status: "active" | "closed" | "revoked" | string;
  allow_multi_redeem: boolean;
  created_by?: string | null;
  closed_at?: string | null;
  created_at: string;
  updated_at: string;
};

export type StudentTokenCard = {
  student_id: string;
  student_name: string;
  nis?: string;
  nisn?: string;
  token_id: string;
  token_plain: string;
  token_hint: string;
  join_url: string;
  expires_at: string;
};

export type GenerateTokensResponse = {
  data: {
    session_id: string;
    title: string;
    expires_at: string;
    count: number;
    cards: StudentTokenCard[];
  };
};

export type StudentTokenStatusItem = {
  id: string;
  session_id: string;
  student_id: string;
  student_name: string;
  nis?: string;
  token_hint: string;
  expires_at: string;
  redeemed_at?: string | null;
  last_used_at?: string | null;
  redeem_count: number;
  revoked_at?: string | null;
  revoke_reason?: string;
  is_active: boolean;
  created_at: string;
};

export type LMSClassroomSummary = {
  id: string;
  school_id: string;
  academic_year_id: string;
  semester_id: string;
  class_id: string;
  class_name?: string;
  subject_id: string;
  subject_title?: string;
  teacher_id: string;
  teacher_name?: string;
  is_active: boolean;
  module_count: number;
  material_count: number;
  assignment_count: number;
};

export type LMSModule = {
  id: string;
  school_id: string;
  teaching_assignment_id: string;
  title: string;
  description?: string;
  sort_order: number;
  is_published: boolean;
  created_by?: string | null;
  created_at: string;
  updated_at: string;
};

export type LMSMaterialContentType = "rich_text" | "file" | "link" | "video_embed";
export type LMSMaterialStatus = "draft" | "scheduled" | "published" | "archived";

export type LMSMaterial = {
  id: string;
  school_id: string;
  teaching_assignment_id: string;
  module_id?: string | null;
  title: string;
  content_type: LMSMaterialContentType | string;
  body_html?: string;
  external_url?: string;
  media_object_id?: string | null;
  status: LMSMaterialStatus | string;
  publish_at?: string | null;
  sort_order: number;
  created_by?: string | null;
  created_at: string;
  updated_at: string;
};

export type LMSMaterialProgress = {
  id: string;
  school_id: string;
  material_id: string;
  student_id: string;
  status: "viewed" | "completed" | string;
  viewed_at: string;
  completed_at?: string | null;
  created_at: string;
  updated_at: string;
};

export type LMSStudentProgressSummary = {
  student_id: string;
  student_name: string;
  total_materials: number;
  viewed_count: number;
  completed_count: number;
};

export type LMSClassroomProgressResponse = {
  data: {
    teaching_assignment_id: string;
    published_materials: number;
    students: LMSStudentProgressSummary[];
  };
};

export type LMSAnnouncement = {
  id: string;
  school_id: string;
  teaching_assignment_id: string;
  title: string;
  body_html: string;
  is_pinned: boolean;
  media_object_id?: string | null;
  created_by?: string | null;
  created_at: string;
  updated_at: string;
};

export type LMSClassroomDetail = {
  classroom: {
    id: string;
    school_id: string;
    academic_year_id: string;
    semester_id: string;
    class_id: string;
    class_name?: string;
    subject_id: string;
    subject_title?: string;
    teacher_id: string;
    teacher_name?: string;
    is_active: boolean;
  };
  modules: LMSModule[];
  materials: LMSMaterial[];
  announcements: LMSAnnouncement[];
  completed_material_ids?: string[];
};

export type LMSRubricItem = {
  criterion: string;
  title?: string;
  max_points?: number;
  points?: number;
};

export type LMSAssignmentStatus = "draft" | "published" | "closed";
export type LMSAssignmentCategory = "formatif" | "sumatif";

export type LMSAssignment = {
  id: string;
  school_id: string;
  teaching_assignment_id: string;
  module_id?: string | null;
  title: string;
  instructions_html?: string;
  assessment_category?: LMSAssignmentCategory | string;
  learning_objective_id?: string | null;
  max_score: number;
  due_at?: string | null;
  allow_late: boolean;
  rubric_json?: string;
  status: LMSAssignmentStatus | string;
  created_by?: string | null;
  created_at: string;
  updated_at: string;
};

export type LMSSubmissionAttachment = {
  id: string;
  media_object_id: string;
  sort_order: number;
  stream_url: string;
  original_name?: string;
  mime_type?: string;
  size_bytes?: number;
};

export type LMSSubmissionStatus =
  | "not_submitted"
  | "draft"
  | "submitted"
  | "late"
  | "graded"
  | "revision_requested";

export type LMSAssignmentSubmission = {
  id: string;
  school_id: string;
  assignment_id: string;
  student_id: string;
  text_answer?: string;
  status: LMSSubmissionStatus | string;
  submitted_at?: string | null;
  is_late: boolean;
  score?: number | null;
  feedback?: string;
  graded_by?: string | null;
  graded_at?: string | null;
  created_at: string;
  updated_at: string;
};

export type LMSAssignmentDetailResponse = {
  data: LMSAssignment;
  my_submission?: {
    submission: LMSAssignmentSubmission;
    attachments: LMSSubmissionAttachment[];
  };
  child_submissions?: Array<{
    student_id: string;
    student_name?: string;
    submission: LMSAssignmentSubmission | null;
    attachments: LMSSubmissionAttachment[];
  }>;
};

export type LMSGradingQueueItem = {
  student_id: string;
  student_name: string;
  nis?: string;
  status: LMSSubmissionStatus | string;
  submission: LMSAssignmentSubmission | null;
  attachments: LMSSubmissionAttachment[];
};

export type LMSAttendanceScope = "homeroom_daily" | "subject_session";
export type LMSAttendanceStatus = "hadir" | "sakit" | "izin" | "alfa";

export type LMSAttendanceSession = {
  id: string;
  school_id: string;
  academic_year_id: string;
  semester_id: string;
  class_id: string;
  teaching_assignment_id?: string | null;
  scope: LMSAttendanceScope | string;
  session_date: string;
  meeting_no: number;
  topic?: string;
  recorded_by?: string | null;
  created_at: string;
  updated_at: string;
};

export type LMSAttendanceRecord = {
  id: string;
  school_id: string;
  attendance_session_id: string;
  student_id: string;
  status: LMSAttendanceStatus | string;
  notes?: string;
  recorded_by?: string | null;
  created_at: string;
  updated_at: string;
};

export type LMSAttendanceSessionDetailResponse = {
  data: {
    session: LMSAttendanceSession;
    records: LMSAttendanceRecord[];
  };
};

export type LMSAttendanceSummaryRow = {
  student_id: string;
  student_name: string;
  nis?: string;
  hadir: number;
  sakit: number;
  izin: number;
  alfa: number;
  total_days: number;
  report_locked: boolean;
};

export type LMSAttendanceSummaryResponse = {
  data: LMSAttendanceSummaryRow[];
  source: "homeroom_daily" | "derived_from_subjects" | string;
  academic_year: string;
  semester: number;
};

export type LMSAttendanceSyncResponse = {
  synced_count: number;
  locked_count: number;
  locked_student_ids: string[];
  error?: string;
};

export type MediaObject = {
  id: string;
  school_id: string;
  scope: string;
  owner_entity_type?: string;
  owner_entity_id?: string | null;
  original_name: string;
  mime_type: string;
  size_bytes: number;
  created_at?: string;
};

export type MediaUploadResponse = {
  data: MediaObject;
  stream_url: string;
};

export type ClassStudentLite = {
  id: string;
  nama: string;
  nis?: string;
  nisn?: string;
  class_id?: string;
};
