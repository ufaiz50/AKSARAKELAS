import type { EntityId } from "@/types/api";
import type { ClassItem } from "@/types/class";
import type { SubjectItem } from "@/types/subject";
import type { Student } from "@/types/student";
import type { Teacher } from "@/types/teacher";

export type AcademicYearItem = {
  id?: EntityId;
  uuid?: EntityId;
  year: string;
  is_active?: boolean;
};

export type SemesterItem = {
  id?: EntityId;
  uuid?: EntityId;
  academic_year_id?: EntityId;
  name: string;
  order_no: number;
  is_active?: boolean;
};

export type TeachingAssignment = {
  id: EntityId;
  school_id: EntityId;
  academic_year_id: EntityId;
  academic_year?: AcademicYearItem;
  semester_id: EntityId;
  semester?: SemesterItem;
  class_id: EntityId;
  class?: ClassItem;
  subject_id: EntityId;
  subject?: SubjectItem;
  teacher_id: EntityId;
  teacher?: Teacher;
  is_active: boolean;
  created_at?: string;
  updated_at?: string;
};

export type CreateTeachingAssignmentPayload = {
  school_id?: EntityId;
  academic_year_id: EntityId;
  semester_id: EntityId;
  class_id: EntityId;
  subject_id: EntityId;
  teacher_id: EntityId;
  is_active?: boolean;
};

export type UpdateTeachingAssignmentPayload = {
  school_id?: EntityId;
  teacher_id?: EntityId;
  is_active?: boolean;
};

export type ClassSchedule = {
  id: EntityId;
  school_id: EntityId;
  academic_year_id: EntityId;
  semester_id: EntityId;
  teaching_assignment_id: EntityId;
  teaching_assignment?: TeachingAssignment;
  class_id: EntityId;
  class?: ClassItem;
  teacher_id: EntityId;
  teacher?: Teacher;
  day_of_week: number;
  start_time: string;
  end_time: string;
  room?: string;
  created_at?: string;
  updated_at?: string;
};

export type CreateClassSchedulePayload = {
  school_id?: EntityId;
  teaching_assignment_id: EntityId;
  day_of_week: number;
  start_time: string;
  end_time: string;
  room?: string;
};

export type UpdateClassSchedulePayload = {
  school_id?: EntityId;
  teaching_assignment_id?: EntityId;
  day_of_week?: number;
  start_time?: string;
  end_time?: string;
  room?: string;
};

export type ScheduleConflictPayload = {
  error?: string;
  conflict_type?: "teacher_clash" | "class_clash" | string;
  conflicting_schedule_id?: string;
};

export type ParentRelationship = "ayah" | "ibu" | "wali";

export const PARENT_RELATIONSHIP_OPTIONS: ReadonlyArray<{
  value: ParentRelationship;
  label: string;
}> = [
  { value: "ayah", label: "Ayah" },
  { value: "ibu", label: "Ibu" },
  { value: "wali", label: "Wali" },
] as const;

export type ParentStudentLink = {
  id: EntityId;
  school_id: EntityId;
  parent_user_id: EntityId;
  parent_user?: Teacher;
  student_id: EntityId;
  student?: Student & { class?: ClassItem };
  relationship: ParentRelationship | string;
  is_primary: boolean;
  created_at?: string;
  updated_at?: string;
};

export type CreateParentStudentLinkPayload = {
  school_id?: EntityId;
  parent_user_id: EntityId;
  student_id: EntityId;
  relationship: ParentRelationship;
  is_primary: boolean;
};
