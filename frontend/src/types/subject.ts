import type { EntityId } from "@/types/api";
import type { Jenjang, SubjectGroup } from "@/lib/jenjang";
import type { Teacher } from "./teacher";
import type { AssessmentType } from "./assessment_type";

export type SubjectItem = {
  id?: EntityId;
  uuid?: EntityId;
  title?: string;
  name?: string;
  author?: string;
  parent_id?: EntityId;
  reference_id?: EntityId;
  children?: SubjectItem[];
  school_id?: EntityId;
  school?: { id?: EntityId; uuid?: EntityId; name: string };
  teacher_id?: EntityId;
  teacher?: Teacher;
  assessment_type_id?: EntityId;
  assessment_type?: AssessmentType;
  code?: string;
  category?: string;
  node_type?: string;
  order_no?: number;
  semester?: number;
  phase?: string;
  subject_group?: SubjectGroup | string;
  jenjang?: Jenjang | null;
  report_visible?: boolean;
  narrative_template?: string;
};

export function subjectLabel(subject?: Pick<SubjectItem, "title" | "name"> | null): string {
  if (!subject) return "-";
  return subject.title || subject.name || "-";
}
