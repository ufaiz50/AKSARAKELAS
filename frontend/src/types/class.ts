import type { EntityId } from "@/types/api";
import type { Teacher } from "@/types/teacher";

export type ClassItem = {
  id?: EntityId;
  uuid?: EntityId;
  name: string;
  level: string;
  grade_level?: number | null;
  fase?: string | null;
  jurusan?: string;
  academic_year_id?: EntityId | null;
  academic_year?: { id?: EntityId; year?: string; is_active?: boolean };
  capacity?: number | null;
  homeroom_teacher_id?: EntityId | null;
  homeroom_teacher?: Teacher;
  curriculum_id?: EntityId;
  school_id?: EntityId;
};
