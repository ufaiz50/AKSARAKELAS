"use client";

import { useEffect, useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "@/lib/api/client";
import { auth } from "@/lib/auth";
import type { EntityId, ListResponse } from "@/types/api";
import { getEntityId } from "@/types/api";
import type { Teacher } from "@/types/teacher";
import { teacherDisplayName } from "@/types/teacher";
import type { SubjectItem } from "@/types/subject";
import { subjectLabel } from "@/types/subject";
import type { AssessmentType } from "@/types/assessment_type";
import { Modal } from "@/components/ui/modal";
import { FieldError, getErrorMessage } from "@/components/ui/form-field";
import { FilterableSelect } from "@/components/ui/filterable-select";
import { useToast } from "@/components/ui/toast-provider";
import {
  Activity,
  ArrowDown,
  ArrowUp,
  BookOpenText,
  ChevronDown,
  ChevronRight,
  Eye,
  GitBranch,
  Pencil,
  Plus,
  School,
  Sparkles,
  Trash2,
  UserRound,
  X,
} from "lucide-react";
import {
  ALL_FASES,
  getSubjectGroupMeta,
  SUBJECT_GROUP_OPTIONS,
} from "@/lib/jenjang";
import { useRoleGuard } from "@/hooks/use-role-guard";
import { useSchool } from "@/context/school-context";

const DEFAULT_LIMIT = 100;

const CURRICULUM_CATEGORIES = [
  ["foundation_element", "Elemen Fase Pondasi"],
  ["graduate_profile", "Profil Lulusan"],
  ["kokurikuler", "Kokurikuler/P5"],
  ["ppra", "PPRA"],
  ["pai", "PAI"],
  ["local_content", "Muatan Lokal"],
  ["extracurricular", "Ekstrakurikuler"],
] as const;

const NODE_TYPES = [
  ["subject", "Mata pelajaran"],
  ["element", "Elemen"],
  ["learning_outcome", "Capaian Pembelajaran (CP)"],
  ["learning_objective", "Tujuan Pembelajaran (TP)"],
  ["indicator", "Indikator"],
  ["program", "Program/Kegiatan"],
] as const;

type SchoolOption = { id?: EntityId; uuid?: EntityId; name: string };

type MasterCodeNameItem = {
  id: string;
  school_id: string;
  code: string;
  name: string;
};

type SubItemEntry = {
  id?: EntityId;
  name: string;
};

type NumberNarrativeRow = {
  min_value: string;
  max_value: string;
  narrative: string;
};

type StoredNarrativeMapping = {
  id?: string;
  assessment_type_id: string;
  input_type: "number" | "select";
  min_value?: number | null;
  max_value?: number | null;
  option_value?: string | null;
  narrative: string;
};

type SubjectFormState = {
  title: string;
  author: string;
  school_id?: EntityId;
  teacher_id?: EntityId;
  parent_id?: EntityId;
  assessment_type_id: string;
  code: string;
  category: string;
  node_type: string;
  order_no: number;
  semester: number;
  phase: string;
  subject_group: string;
  report_visible: boolean;
  narrative_template: string;
  subItems: SubItemEntry[];
  numberMappings: NumberNarrativeRow[];
  selectMappings: Record<string, string>;
};

const emptyForm: SubjectFormState = {
  title: "",
  author: "",
  school_id: undefined,
  teacher_id: undefined,
  parent_id: undefined,
  assessment_type_id: "",
  code: "",
  category: "foundation_element",
  node_type: "element",
  order_no: 0,
  semester: 0,
  phase: "A",
  subject_group: "wajib",
  report_visible: true,
  narrative_template: "",
  subItems: [],
  numberMappings: [],
  selectMappings: {},
};

function parseOptions(raw?: string): string[] {
  if (!raw) return [];
  try {
    const parsed = JSON.parse(raw);
    return Array.isArray(parsed) ? parsed.map(String) : [];
  } catch {
    return [];
  }
}

export default function BooksPage() {
  useRoleGuard(["super_admin", "admin"]);
  const { selectedSchoolId, schoolJenjang, isSdSmpSma, supportedFases } = useSchool();
  const queryClient = useQueryClient();
  const { showToast } = useToast();
  const [formError, setFormError] = useState<string | null>(null);
  const role = auth.getRole();
  const username = auth.getUsername();
  const jwtSchoolId = auth.getSchoolId();
  const isSuperAdmin = role === "super_admin";

  const [offset] = useState(0);
  const [limit] = useState(DEFAULT_LIMIT);
  const [groupFilter, setGroupFilter] = useState("");
  const [phaseFilter, setPhaseFilter] = useState("");
  const defaultPhaseForSchool = isSdSmpSma ? (supportedFases[0] ?? "A") : "pondasi";
  const [form, setForm] = useState<SubjectFormState>({
    ...emptyForm,
    phase: defaultPhaseForSchool,
  });
  const [editing, setEditing] = useState<SubjectItem | null>(null);
  const [openModal, setOpenModal] = useState(false);
  const [detailBook, setDetailBook] = useState<SubjectItem | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<SubjectItem | null>(null);
  const [expandedIds, setExpandedIds] = useState<Set<string>>(new Set());
  const [submitting, setSubmitting] = useState(false);

  const activeSchoolForForm = String(form.school_id || selectedSchoolId || "");

  // Fetch root-level subjects with children preloaded
  const { data, isLoading, isError } = useQuery({
    queryKey: ["subjects", selectedSchoolId, role ?? "", username ?? "", offset, limit, groupFilter, phaseFilter],
    queryFn: async () => {
      const params = new URLSearchParams({
        offset: String(offset),
        limit: String(limit),
        roots_only: "true",
      });
      if (isSuperAdmin && selectedSchoolId) params.set("school_id", selectedSchoolId);
      if (groupFilter) params.set("subject_group", groupFilter);
      if (phaseFilter) params.set("phase", phaseFilter);
      const res = await api.get<ListResponse<SubjectItem>>(`/subjects?${params.toString()}`);
      return res.data;
    },
  });

  const schoolsQuery = useQuery({
    queryKey: ["book-form", "schools", role ?? "", jwtSchoolId ?? "", username ?? ""],
    enabled: isSuperAdmin,
    queryFn: async () => {
      const res = await api.get<ListResponse<SchoolOption>>("/schools?offset=0&limit=100");
      return res.data;
    },
  });

  const teachersQuery = useQuery({
    queryKey: ["subject-form", "teachers", activeSchoolForForm],
    queryFn: async () => {
      const qs = activeSchoolForForm ? `&school_id=${encodeURIComponent(activeSchoolForForm)}` : "";
      const res = await api.get<ListResponse<Teacher>>(`/teachers?offset=0&limit=500${qs}`);
      return res.data;
    },
  });

  const teachersList = useMemo(() => teachersQuery.data?.data ?? [], [teachersQuery.data]);
  const validTeacherIds = useMemo(
    () => new Set(teachersList.map((t) => String(getEntityId(t))).filter(Boolean)),
    [teachersList]
  );

  useEffect(() => {
    if (!openModal || !form.teacher_id || !teachersQuery.isSuccess || !teachersQuery.data) return;
    const currentTeacherId = String(form.teacher_id).trim();
    if (!currentTeacherId || !validTeacherIds.has(currentTeacherId)) {
      setForm((prev) =>
        prev.teacher_id && String(prev.teacher_id).trim() === currentTeacherId
          ? { ...prev, teacher_id: undefined }
          : prev
      );
    }
  }, [openModal, form.teacher_id, teachersQuery.isSuccess, teachersQuery.data, validTeacherIds]);

  const assessmentTypesQuery = useQuery({
    queryKey: ["subject-form", "assessment-types", activeSchoolForForm],
    enabled: !isSuperAdmin || !!activeSchoolForForm,
    queryFn: async () => {
      const qs = activeSchoolForForm ? `?school_id=${encodeURIComponent(activeSchoolForForm)}` : "";
      const res = await api.get<{ data: AssessmentType[] }>(`/assessment-types${qs}`);
      return res.data;
    },
  });

  const parentOptionsQuery = useQuery({
    queryKey: ["subject-form", "parent-options", activeSchoolForForm],
    queryFn: async () => {
      const qs = activeSchoolForForm ? `&school_id=${encodeURIComponent(activeSchoolForForm)}` : "";
      return (await api.get<ListResponse<SubjectItem>>(`/subjects?offset=0&limit=1000${qs}`)).data;
    },
  });

  const reportCategoriesQuery = useQuery({
    queryKey: ["report-categories", selectedSchoolId],
    enabled: !isSuperAdmin || !!selectedSchoolId,
    queryFn: async () => {
      const res = await api.get<{ data: MasterCodeNameItem[] }>(
        `/report-categories?offset=0&limit=100${selectedSchoolId ? `&school_id=${selectedSchoolId}` : ""}`
      );
      return res.data.data ?? [];
    },
  });

  const structureTypesQuery = useQuery({
    queryKey: ["structure-types", selectedSchoolId],
    enabled: !isSuperAdmin || !!selectedSchoolId,
    queryFn: async () => {
      const res = await api.get<{ data: MasterCodeNameItem[] }>(
        `/structure-types?offset=0&limit=100${selectedSchoolId ? `&school_id=${selectedSchoolId}` : ""}`
      );
      return res.data.data ?? [];
    },
  });

  const reportCategoryOptions = useMemo(() => {
    const dynamicItems = reportCategoriesQuery.data ?? [];
    const baseOptions: { value: string; label: string }[] =
      dynamicItems.length > 0
        ? dynamicItems.map((item) => ({ value: item.code, label: item.name }))
        : CURRICULUM_CATEGORIES.filter(([val]) => !isSdSmpSma || val !== "ppra").map(([value, label]) => ({ value, label }));

    const filtered = isSdSmpSma
      ? baseOptions.filter((opt) => opt.value.toLowerCase() !== "ppra")
      : baseOptions;

    if (form.category && !filtered.some((opt) => opt.value === form.category)) {
      const fallbackLabel =
        CURRICULUM_CATEGORIES.find(([val]) => val === form.category)?.[1] ?? form.category;
      return [...filtered, { value: form.category, label: fallbackLabel }];
    }
    return filtered;
  }, [reportCategoriesQuery.data, form.category, isSdSmpSma]);

  const structureTypeOptions = useMemo(() => {
    const dynamicItems = structureTypesQuery.data ?? [];
    const baseOptions: { value: string; label: string }[] =
      dynamicItems.length > 0
        ? dynamicItems.map((item) => ({ value: item.code, label: item.name }))
        : NODE_TYPES.map(([value, label]) => ({ value, label }));

    if (form.node_type && !baseOptions.some((opt) => opt.value === form.node_type)) {
      const fallbackLabel =
        NODE_TYPES.find(([val]) => val === form.node_type)?.[1] ?? form.node_type;
      return [...baseOptions, { value: form.node_type, label: fallbackLabel }];
    }
    return baseOptions;
  }, [structureTypesQuery.data, form.node_type]);

  const editingId = editing ? String(getEntityId(editing)) : "";
  const editingSchoolId = String(editing?.school_id || selectedSchoolId || "");

  const existingMappingsQuery = useQuery({
    queryKey: ["subject-narrative-mappings", editingId, editingSchoolId],
    enabled: openModal && !!editingId && (!isSuperAdmin || !!editingSchoolId),
    queryFn: async () => {
      const qs = isSuperAdmin && editingSchoolId ? `?school_id=${encodeURIComponent(editingSchoolId)}` : "";
      const res = await api.get<{ data: StoredNarrativeMapping[] }>(
        `/subjects/${editingId}/narrative-mappings${qs}`
      );
      return res.data.data ?? [];
    },
  });

  useEffect(() => {
    if (!openModal || !editing || !existingMappingsQuery.data) return;
    const rows = existingMappingsQuery.data.filter(
      (r) => !form.assessment_type_id || r.assessment_type_id === form.assessment_type_id
    );
    const numRows: NumberNarrativeRow[] = [];
    const selMap: Record<string, string> = {};
    for (const r of rows) {
      if (r.input_type === "number") {
        numRows.push({
          min_value: r.min_value != null ? String(r.min_value) : "",
          max_value: r.max_value != null ? String(r.max_value) : "",
          narrative: r.narrative || "",
        });
      } else if (r.input_type === "select" && r.option_value) {
        selMap[r.option_value] = r.narrative || "";
      }
    }
    setForm((prev) => ({
      ...prev,
      numberMappings: numRows,
      selectMappings: selMap,
    }));
  }, [openModal, editing, existingMappingsQuery.data, form.assessment_type_id]);

  const selectedAssessmentType = useMemo(() => {
    return (assessmentTypesQuery.data?.data ?? []).find((t) => t.id === form.assessment_type_id);
  }, [assessmentTypesQuery.data?.data, form.assessment_type_id]);

  const selectedTypeOptions = useMemo(() => {
    return parseOptions(selectedAssessmentType?.options);
  }, [selectedAssessmentType]);

  const deleteMutation = useMutation({
    mutationFn: (target: SubjectItem) => {
      const id = getEntityId(target);
      const effectiveSchoolId = selectedSchoolId || (target.school_id ? String(target.school_id) : "");
      const qs = isSuperAdmin && effectiveSchoolId ? `?school_id=${encodeURIComponent(effectiveSchoolId)}` : "";
      return api.delete(`/subjects/${id}${qs}`);
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["subjects"] });
      queryClient.invalidateQueries({ queryKey: ["subject-form"] });
      queryClient.invalidateQueries({ queryKey: ["assessment-groups"] });
      queryClient.invalidateQueries({ queryKey: ["dashboard"] });
      queryClient.invalidateQueries({ queryKey: ["reports"] });
      queryClient.invalidateQueries({ queryKey: ["reports-summary"] });
      queryClient.invalidateQueries({ queryKey: ["reports-checklist"] });
      setDeleteTarget(null);
      showToast("Elemen & capaian berhasil dihapus", "success");
    },
    onError: (error: unknown) => showToast(getErrorMessage(error, "Gagal hapus elemen & capaian"), "error"),
  });

  const reorderMutation = useMutation({
    mutationFn: (vars: { parent_id: string | null; ordered_ids: string[]; school_id?: EntityId }) =>
      api.put<{ data: { updated_count: number } }>(
        "/subjects/reorder",
        auth.stripSchoolId({
          parent_id: vars.parent_id,
          ordered_ids: vars.ordered_ids,
          school_id: vars.school_id,
        } as Record<string, unknown>)
      ),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["subjects"] });
      queryClient.invalidateQueries({ queryKey: ["subject-form"] });
      queryClient.invalidateQueries({ queryKey: ["assessment-groups"] });
      queryClient.invalidateQueries({ queryKey: ["reports"] });
      queryClient.invalidateQueries({ queryKey: ["reports-summary"] });
      queryClient.invalidateQueries({ queryKey: ["reports-checklist"] });
      queryClient.invalidateQueries({ queryKey: ["dashboard"] });
      showToast("Urutan elemen & capaian diperbarui", "success");
    },
    onError: (error: unknown) =>
      showToast(getErrorMessage(error, "Gagal mengubah urutan elemen & capaian"), "error"),
  });

  const handleReorder = (
    siblings: SubjectItem[],
    index: number,
    direction: -1 | 1,
    parentId: string | null
  ) => {
    if (reorderMutation.isPending) return;
    const targetIndex = index + direction;
    if (index < 0 || index >= siblings.length || targetIndex < 0 || targetIndex >= siblings.length) return;
    const item = siblings[index];
    const reordered = [...siblings];
    const temp = reordered[index];
    reordered[index] = reordered[targetIndex];
    reordered[targetIndex] = temp;
    const orderedIds = reordered.map((s) => String(getEntityId(s))).filter(Boolean);
    if (orderedIds.length !== siblings.length) return;
    reorderMutation.mutate({
      parent_id: item.parent_id ? String(item.parent_id) : parentId,
      ordered_ids: orderedIds,
      school_id: selectedSchoolId || item.school_id,
    });
  };

  /* ---------- Sub-item helpers ---------- */
  const addSubItem = () => setForm((p) => ({ ...p, subItems: [...p.subItems, { name: "" }] }));
  const removeSubItem = (idx: number) =>
    setForm((p) => ({ ...p, subItems: p.subItems.filter((_, i) => i !== idx) }));
  const updateSubItem = (idx: number, name: string) =>
    setForm((p) => ({ ...p, subItems: p.subItems.map((s, i) => (i === idx ? { ...s, name } : s)) }));

  /* ---------- Narrative mapping helpers ---------- */
  const addNumberMappingRow = () =>
    setForm((p) => ({
      ...p,
      numberMappings: [...p.numberMappings, { min_value: "", max_value: "", narrative: "" }],
    }));

  const removeNumberMappingRow = (idx: number) =>
    setForm((p) => ({
      ...p,
      numberMappings: p.numberMappings.filter((_, i) => i !== idx),
    }));

  const updateNumberMappingRow = (idx: number, field: keyof NumberNarrativeRow, val: string) =>
    setForm((p) => ({
      ...p,
      numberMappings: p.numberMappings.map((row, i) => (i === idx ? { ...row, [field]: val } : row)),
    }));

  const updateSelectMapping = (opt: string, narrative: string) =>
    setForm((p) => ({
      ...p,
      selectMappings: { ...p.selectMappings, [opt]: narrative },
    }));

  const buildNarrativeMappingsPayload = () => {
    if (!selectedAssessmentType) return [];
    const typeId = selectedAssessmentType.id;
    if (selectedAssessmentType.input_type === "number") {
      return form.numberMappings
        .filter((r) => r.narrative.trim() !== "" && r.min_value.trim() !== "" && r.max_value.trim() !== "")
        .map((r) => ({
          assessment_type_id: typeId,
          min_value: Number(r.min_value),
          max_value: Number(r.max_value),
          narrative: r.narrative.trim(),
        }));
    }
    return selectedTypeOptions
      .filter((opt) => (form.selectMappings[opt] ?? "").trim() !== "")
      .map((opt) => ({
        assessment_type_id: typeId,
        option_value: opt,
        narrative: (form.selectMappings[opt] ?? "").trim(),
      }));
  };

  /* ---------- Submit handler ---------- */
  const onSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (submitting) return;

    const targetSchoolId = form.school_id || selectedSchoolId || undefined;
    if (isSuperAdmin && !targetSchoolId) {
      showToast("Sekolah wajib dipilih untuk super admin", "error");
      return;
    }

    setFormError(null);
    setSubmitting(true);
    let mutated = false;
    let createdParent: SubjectItem | null = null;
    const updatedSubItems = form.subItems.map((sub) => ({ ...sub }));
    const createdChildNodes: SubjectItem[] = [];

    try {
      const rawTeacherId = form.teacher_id ? String(form.teacher_id).trim() : "";
      const normalizedTeacherId =
        rawTeacherId && (!teachersQuery.isSuccess || !teachersQuery.data || validTeacherIds.has(rawTeacherId))
          ? rawTeacherId
          : null;

      const basePayload = auth.stripSchoolId({
        name: form.title,
        title: form.title,
        author: form.author,
        school_id: targetSchoolId,
        teacher_id: normalizedTeacherId,
        parent_id: form.parent_id,
        assessment_type_id: form.assessment_type_id || undefined,
        code: form.code,
        category: form.category || "foundation_element",
        node_type: form.node_type,
        order_no: form.order_no,
        semester: form.semester,
        phase: form.phase || defaultPhaseForSchool,
        subject_group: form.subject_group || "wajib",
        jenjang: schoolJenjang ?? undefined,
        report_visible: form.report_visible,
        narrative_template: form.narrative_template,
      } as Record<string, unknown>);

      const childPayload = (name: string, parentId: string, orderNo: number) =>
        auth.stripSchoolId({
          name,
          title: name,
          author: form.author,
          parent_id: parentId,
          school_id: targetSchoolId,
          teacher_id: normalizedTeacherId,
          assessment_type_id: form.assessment_type_id || undefined,
          category: form.category || "foundation_element",
          node_type: "indicator",
          order_no: orderNo,
          semester: form.semester,
          phase: form.phase || defaultPhaseForSchool,
          subject_group: form.subject_group || "wajib",
          jenjang: schoolJenjang ?? undefined,
          report_visible: form.report_visible,
        } as Record<string, unknown>);

      let savedSubjectId: EntityId | undefined;

      if (editing) {
        const parentId = getEntityId(editing);
        savedSubjectId = parentId;
        await api.put(`/subjects/${parentId}`, basePayload);
        mutated = true;

        const existingChildren = editing.children ?? [];
        const existingIds = new Set(existingChildren.map((c) => String(getEntityId(c))));
        const keptIds = new Set(form.subItems.filter((s) => s.id).map((s) => String(s.id)));

        for (const child of existingChildren) {
          if (!keptIds.has(String(getEntityId(child)))) {
            const childQs =
              isSuperAdmin && targetSchoolId
                ? `?school_id=${encodeURIComponent(String(targetSchoolId))}`
                : "";
            await api.delete(`/subjects/${getEntityId(child)}${childQs}`);
            mutated = true;
          }
        }

        for (const [index, sub] of form.subItems.entries()) {
          if (!sub.name.trim()) continue;
          if (sub.id && existingIds.has(String(sub.id))) {
            await api.put(`/subjects/${sub.id}`, childPayload(sub.name, String(parentId), index + 1));
            mutated = true;
          } else {
            const childRes = await api.post<{ data: SubjectItem }>(
              "/subjects",
              childPayload(sub.name, String(parentId), index + 1)
            );
            mutated = true;
            const createdChild = childRes.data?.data;
            if (createdChild) {
              createdChildNodes.push(createdChild);
              const createdChildId = getEntityId(createdChild);
              if (createdChildId) {
                updatedSubItems[index] = { ...updatedSubItems[index], id: createdChildId };
              }
            }
          }
        }
      } else {
        const res = await api.post<{ data: SubjectItem }>("/subjects", basePayload);
        mutated = true;
        const created = res.data?.data;
        createdParent = created ?? null;
        const parentId = created ? getEntityId(created) : undefined;
        savedSubjectId = parentId;

        if (parentId) {
          for (const [index, sub] of form.subItems.entries()) {
            if (!sub.name.trim()) continue;
            const childRes = await api.post<{ data: SubjectItem }>(
              "/subjects",
              childPayload(sub.name, String(parentId), index + 1)
            );
            const createdChild = childRes.data?.data;
            if (createdChild) {
              createdChildNodes.push(createdChild);
              const createdChildId = getEntityId(createdChild);
              if (createdChildId) {
                updatedSubItems[index] = { ...updatedSubItems[index], id: createdChildId };
              }
            }
          }
        }
      }

      // Save narrative mappings if subject id and assessment type are available
      if (savedSubjectId && selectedAssessmentType) {
        const mappings = buildNarrativeMappingsPayload();
        await api.put(
          `/subjects/${savedSubjectId}/narrative-mappings`,
          auth.stripSchoolId({
            school_id: targetSchoolId,
            mappings,
          })
        );
      }

      showToast(editing ? "Elemen & capaian berhasil diupdate" : "Elemen & capaian berhasil dibuat", "success");
      queryClient.invalidateQueries({ queryKey: ["subjects"] });
      queryClient.invalidateQueries({ queryKey: ["subject-form"] });
      queryClient.invalidateQueries({ queryKey: ["subject-narrative-mappings"] });
      queryClient.invalidateQueries({ queryKey: ["assessment-groups"] });
      queryClient.invalidateQueries({ queryKey: ["dashboard"] });
      queryClient.invalidateQueries({ queryKey: ["reports"] });
      queryClient.invalidateQueries({ queryKey: ["reports-summary"] });
      queryClient.invalidateQueries({ queryKey: ["reports-checklist"] });
      setEditing(null);
      setForm(emptyForm);
      setOpenModal(false);
    } catch (error) {
      if (mutated) {
        queryClient.invalidateQueries({ queryKey: ["subjects"] });
        queryClient.invalidateQueries({ queryKey: ["subject-form"] });
        queryClient.invalidateQueries({ queryKey: ["subject-narrative-mappings"] });
        queryClient.invalidateQueries({ queryKey: ["assessment-groups"] });
        queryClient.invalidateQueries({ queryKey: ["dashboard"] });
        queryClient.invalidateQueries({ queryKey: ["reports"] });
        queryClient.invalidateQueries({ queryKey: ["reports-summary"] });
        queryClient.invalidateQueries({ queryKey: ["reports-checklist"] });
        if (!editing && createdParent) {
          setEditing({ ...createdParent, children: createdChildNodes });
          setForm((prev) => ({ ...prev, subItems: updatedSubItems }));
        } else if (editing && createdChildNodes.length > 0) {
          setEditing((prev) =>
            prev ? { ...prev, children: [...(prev.children ?? []), ...createdChildNodes] } : prev
          );
          setForm((prev) => ({ ...prev, subItems: updatedSubItems }));
        }
      }
      const message = getErrorMessage(
        error,
        editing ? "Gagal update elemen & capaian" : "Gagal membuat elemen & capaian"
      );
      setFormError(message);
      showToast(message, "error");
    } finally {
      setSubmitting(false);
    }
  };

  const onEdit = (b: SubjectItem) => {
    setFormError(null);
    setEditing(b);

    // Indicators/children usually don't store their own assessment type: inherit
    // it from the nearest ancestor (parent -> root) that defines one so the
    // "Tipe Penilaian" dropdown is pre-selected and narrative fields show up.
    let typeId = b.assessment_type_id ? String(b.assessment_type_id) : "";
    if (!typeId && b.parent_id) {
      const subjectsById = new Map<string, SubjectItem>();
      const indexSubjects = (items: SubjectItem[] | undefined) => {
        (items ?? []).forEach((item) => {
          const itemId = getEntityId(item);
          if (itemId !== undefined && itemId !== null && !subjectsById.has(String(itemId))) {
            subjectsById.set(String(itemId), item);
          }
          if (item.children?.length) indexSubjects(item.children);
        });
      };
      // Main query returns roots with nested children; parent options is flat.
      indexSubjects(data?.data);
      indexSubjects(parentOptionsQuery.data?.data);

      let curr: SubjectItem | undefined = subjectsById.get(String(b.parent_id));
      const visited = new Set<string>();
      while (curr) {
        const currId = String(getEntityId(curr));
        if (visited.has(currId)) break;
        visited.add(currId);
        if (curr.assessment_type_id) {
          typeId = String(curr.assessment_type_id);
          break;
        }
        curr = curr.parent_id ? subjectsById.get(String(curr.parent_id)) : undefined;
      }
    }

    const targetSchoolForForm = String(b.school_id || selectedSchoolId || "");
    const rawTeacherId = b.teacher_id ? String(b.teacher_id).trim() : "";
    let resolvedTeacherId: EntityId | undefined = rawTeacherId || undefined;
    if (
      resolvedTeacherId &&
      targetSchoolForForm === activeSchoolForForm &&
      teachersQuery.isSuccess &&
      teachersQuery.data &&
      !validTeacherIds.has(resolvedTeacherId)
    ) {
      resolvedTeacherId = undefined;
    }

    setForm({
      title: subjectLabel(b),
      author: b.author ?? "",
      school_id: b.school_id || selectedSchoolId || undefined,
      teacher_id: resolvedTeacherId,
      parent_id: b.parent_id,
      assessment_type_id: typeId,
      code: b.code ?? "",
      category: b.category ?? "foundation_element",
      node_type: b.node_type ?? "subject",
      order_no: b.order_no ?? 0,
      semester: b.semester ?? 0,
      phase: b.phase || defaultPhaseForSchool,
      subject_group: b.subject_group || "wajib",
      report_visible: b.report_visible ?? true,
      narrative_template: b.narrative_template ?? "",
      subItems: (b.children ?? []).map((child) => ({
        id: getEntityId(child),
        name: subjectLabel(child),
      })),
      numberMappings: [],
      selectMappings: {},
    });
    setOpenModal(true);
  };

  const openCreateModal = () => {
    setFormError(null);
    setEditing(null);
    setForm({
      ...emptyForm,
      phase: defaultPhaseForSchool,
      subject_group: "wajib",
      node_type: isSdSmpSma ? "subject" : "element",
      school_id: selectedSchoolId || undefined,
    });
    setOpenModal(true);
  };

  const toggleExpand = (id: string) => {
    setExpandedIds((prev) => {
      const next = new Set(prev);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });
  };

  const flattenedRows: {
    item: SubjectItem;
    depth: number;
    hasChildren: boolean;
    isExpanded: boolean;
    siblings: SubjectItem[];
    siblingIndex: number;
    parentId: string | null;
  }[] = [];
  const appendNode = (
    item: SubjectItem,
    depth: number,
    siblings: SubjectItem[],
    siblingIndex: number,
    parentId: string | null
  ) => {
    const itemId = String(getEntityId(item));
    const children = item.children ?? [];
    const hasChildren = children.length > 0;
    const isExpanded = expandedIds.has(itemId);
    flattenedRows.push({ item, depth, hasChildren, isExpanded, siblings, siblingIndex, parentId });
    if (hasChildren && isExpanded) {
      children.forEach((child, childIdx) => appendNode(child, depth + 1, children, childIdx, itemId));
    }
  };
  const rootItems = data?.data ?? [];
  rootItems.forEach((item, rootIdx) => appendNode(item, 0, rootItems, rootIdx, null));

  const totalCount = data?.meta?.total ?? 0;

  return (
    <>
      <div className="mb-4 flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-2xl font-bold tracking-tight text-slate-900">
            {isSdSmpSma ? "Mata Pelajaran & Capaian Pembelajaran" : "Elemen & Capaian"}
          </h1>
          <p className="mt-0.5 text-sm text-slate-600">
            {isSdSmpSma
              ? `Struktur mata pelajaran, kelompok mapel, dan Fase ${supportedFases.join(" / ")} Kurikulum Merdeka.`
              : "Kelola struktur elemen, capaian, dan indikator penilaian."}
          </p>
        </div>
        <button
          onClick={openCreateModal}
          className="inline-flex min-h-10 items-center gap-2 rounded-xl bg-indigo-600 px-4 py-2 text-sm font-semibold text-white transition hover:bg-indigo-700"
        >
          <Plus className="size-4" /> {isSdSmpSma ? "Tambah Mapel / CP" : "Tambah Elemen & Capaian"}
        </button>
      </div>

      {/* Filter Bar: Kelompok Mapel & Fase */}
      <div className="mb-4 flex flex-wrap items-center gap-2.5">
        <select
          aria-label="Filter Kelompok Mapel"
          value={groupFilter}
          onChange={(e) => setGroupFilter(e.target.value)}
          className="min-h-10 rounded-xl border border-slate-200 bg-white px-3 py-2 text-xs font-semibold text-slate-700 outline-none focus:border-indigo-500"
        >
          <option value="">Semua Kelompok Mapel</option>
          {SUBJECT_GROUP_OPTIONS.map((opt) => (
            <option key={opt.value} value={opt.value}>
              {opt.label}
            </option>
          ))}
        </select>
        <select
          aria-label="Filter Fase"
          value={phaseFilter}
          onChange={(e) => setPhaseFilter(e.target.value)}
          className="min-h-10 rounded-xl border border-slate-200 bg-white px-3 py-2 text-xs font-semibold text-slate-700 outline-none focus:border-indigo-500"
        >
          <option value="">Semua Fase</option>
          {(isSdSmpSma ? supportedFases : ALL_FASES).map((f) => (
            <option key={f} value={f}>
              Fase {f}
            </option>
          ))}
        </select>
        {(groupFilter || phaseFilter) && (
          <button
            type="button"
            onClick={() => {
              setGroupFilter("");
              setPhaseFilter("");
            }}
            className="text-xs font-semibold text-indigo-600 hover:text-indigo-800"
          >
            Reset Filter
          </button>
        )}
      </div>

      {isLoading && <p>Memuat...</p>}
      {isError && <p className="text-red-600">Gagal ambil data elemen & capaian.</p>}

      {!!data && (
        <div className="overflow-hidden rounded-xl border border-slate-200 bg-white">
          <table className="w-full text-left text-sm">
            <thead>
              <tr className="border-b border-slate-200 bg-slate-50">
                <th className="px-4 py-3 font-semibold text-slate-600">No</th>
                <th className="px-4 py-3 font-semibold text-slate-600">
                  {isSdSmpSma ? "Mata Pelajaran & CP" : "Elemen & Capaian"}
                </th>
                <th className="px-4 py-3 font-semibold text-slate-600">Kelompok &amp; Fase</th>
                <th className="px-4 py-3 font-semibold text-slate-600">Tipe Penilaian</th>
                <th className="px-4 py-3 font-semibold text-slate-600">Sekolah</th>
                <th className="px-4 py-3 text-right font-semibold text-slate-600">Aksi</th>
              </tr>
            </thead>
            <tbody>
              {flattenedRows.map((row, idx) => {
                const b = row.item;
                const id = getEntityId(b);
                return (
                  <tr key={String(id)} className="border-b border-slate-100 transition hover:bg-slate-50/60">
                    <td className="px-4 py-3 text-sm font-medium text-slate-700">
                      {row.depth === 0 ? idx + 1 : ""}
                    </td>
                    <td className="px-4 py-3">
                      <div className="flex items-center" style={{ paddingLeft: `${row.depth * 28}px` }}>
                        {row.hasChildren ? (
                          <button
                            onClick={() => toggleExpand(String(id))}
                            className="mr-2 rounded p-0.5 text-slate-400 transition hover:bg-slate-200 hover:text-slate-700"
                          >
                            {row.isExpanded ? <ChevronDown className="size-4" /> : <ChevronRight className="size-4" />}
                          </button>
                        ) : row.depth > 0 ? (
                          <span className="mr-2 inline-flex items-center text-slate-300">
                            <GitBranch className="size-3.5" />
                          </span>
                        ) : (
                          <span className="mr-2 inline-block w-5" />
                        )}
                        <div>
                          <div className={`font-medium ${row.depth === 0 ? "text-slate-900" : "text-slate-700"}`}>
                            {subjectLabel(b)}
                          </div>
                          {row.depth === 0 && (
                            <div className="text-xs text-slate-500">
                              Pengampu:{" "}
                              {b.teacher?.name || (b.teacher ? teacherDisplayName(b.teacher) : b.author || "-")}
                            </div>
                          )}
                        </div>
                      </div>
                    </td>
                    <td className="px-4 py-3">
                      <div className="flex flex-wrap items-center gap-1.5">
                        {(() => {
                          const groupMeta = getSubjectGroupMeta(b.subject_group);
                          return (
                            <span
                              className={`inline-flex items-center rounded-md border px-2 py-0.5 text-[11px] font-semibold ${groupMeta.badgeClass}`}
                            >
                              {groupMeta.label}
                            </span>
                          );
                        })()}
                        {b.phase && (
                          <span className="inline-flex items-center rounded-md border border-slate-200 bg-slate-50 px-2 py-0.5 text-[11px] font-semibold text-slate-700">
                            {ALL_FASES.includes(b.phase as (typeof ALL_FASES)[number])
                              ? `Fase ${b.phase}`
                              : b.phase}
                          </span>
                        )}
                      </div>
                    </td>
                    <td className="px-4 py-3">
                      {row.depth === 0 ? (
                        <span className="inline-flex items-center rounded-lg bg-indigo-50 px-2.5 py-1 text-xs font-semibold text-indigo-700">
                          {b.assessment_type?.name ?? "-"}
                        </span>
                      ) : (
                        <span className="text-xs text-slate-400">Warisan Induk</span>
                      )}
                    </td>
                    <td className="px-4 py-3">
                      <span className="break-all text-sm text-slate-700">
                        {b.school?.name ??
                          schoolsQuery.data?.data.find((s) => getEntityId(s) === b.school_id)?.name ??
                          (b.school_id || "-")}
                      </span>
                    </td>
                    <td className="px-4 py-3">
                      <div className="flex items-center justify-end gap-1.5">
                        <button
                          type="button"
                          onClick={() => handleReorder(row.siblings, row.siblingIndex, -1, row.parentId)}
                          disabled={row.siblingIndex === 0 || reorderMutation.isPending}
                          title="Geser ke atas"
                          aria-label={`Geser ${subjectLabel(b)} ke atas`}
                          className="inline-flex size-7 items-center justify-center rounded-lg border border-slate-200 bg-white text-slate-600 transition hover:bg-slate-100 disabled:cursor-not-allowed disabled:opacity-40"
                        >
                          <ArrowUp className="size-3.5" />
                        </button>
                        <button
                          type="button"
                          onClick={() => handleReorder(row.siblings, row.siblingIndex, 1, row.parentId)}
                          disabled={row.siblingIndex >= row.siblings.length - 1 || reorderMutation.isPending}
                          title="Geser ke bawah"
                          aria-label={`Geser ${subjectLabel(b)} ke bawah`}
                          className="inline-flex size-7 items-center justify-center rounded-lg border border-slate-200 bg-white text-slate-600 transition hover:bg-slate-100 disabled:cursor-not-allowed disabled:opacity-40"
                        >
                          <ArrowDown className="size-3.5" />
                        </button>
                        <button
                          onClick={() => setDetailBook(b)}
                          className="inline-flex items-center gap-1 rounded-lg border border-indigo-300 bg-indigo-50 px-2.5 py-1.5 text-xs font-medium text-indigo-700 transition hover:bg-indigo-100"
                        >
                          <Eye className="size-3" /> Detail
                        </button>
                        <button
                          onClick={() => onEdit(b)}
                          className="inline-flex items-center gap-1 rounded-lg border border-slate-300 px-2.5 py-1.5 text-xs font-medium text-slate-700 transition hover:bg-slate-100"
                        >
                          <Pencil className="size-3" /> Edit
                        </button>
                        <button
                          onClick={() => setDeleteTarget(b)}
                          className="inline-flex items-center gap-1 rounded-lg border border-rose-300 bg-rose-50 px-2.5 py-1.5 text-xs font-medium text-rose-700 transition hover:bg-rose-100"
                        >
                          <Trash2 className="size-3" /> Hapus
                        </button>
                      </div>
                    </td>
                  </tr>
                );
              })}
              {flattenedRows.length === 0 && (
                <tr>
                  <td colSpan={6} className="px-4 py-8 text-center text-sm text-slate-500">
                    Belum ada {isSdSmpSma ? "mata pelajaran & capaian" : "elemen & capaian"}
                  </td>
                </tr>
              )}
            </tbody>
          </table>
          <div className="flex items-center justify-between border-t border-slate-200 bg-slate-50 px-4 py-2 text-xs text-slate-600">
            <span>Total: {totalCount}</span>
          </div>
        </div>
      )}

      {/* ===== Create / Edit Modal ===== */}
      <Modal
        open={openModal}
        title={editing ? "Ubah Elemen & Capaian" : "Tambah Elemen & Capaian"}
        onClose={() => {
          setFormError(null);
          setOpenModal(false);
        }}
      >
        <form onSubmit={onSubmit} className="space-y-4">
          {/* School selector (super admin only) */}
          {isSuperAdmin && (
            <Field label="Sekolah" required icon={School}>
              <FilterableSelect
                selectClassName="min-h-11 w-full rounded-xl border border-slate-200 bg-white px-3 py-2.5 outline-none focus:border-indigo-500 focus:ring-2 focus:ring-indigo-100"
                placeholder="Pilih sekolah"
                value={form.school_id ?? ""}
                onChange={(value) => {
                  const nextSchoolId = value || undefined;
                  setForm((p) =>
                    p.school_id === nextSchoolId
                      ? p
                      : {
                          ...p,
                          school_id: nextSchoolId,
                          teacher_id: undefined,
                          parent_id: undefined,
                          assessment_type_id: "",
                        }
                  );
                }}
                options={(schoolsQuery.data?.data ?? []).map((s) => ({
                  value: getEntityId(s),
                  label: s.name,
                }))}
                required
              />
            </Field>
          )}

          {/* Subject name */}
          <Field label="Nama Elemen & Capaian" required icon={BookOpenText}>
            <input
              className="rounded-xl border border-slate-200 px-3 py-2.5 outline-none focus:border-indigo-500 focus:ring-2 focus:ring-indigo-100"
              placeholder="Contoh: Nilai Agama dan Budi Pekerti"
              value={form.title}
              onChange={(e) => setForm((p) => ({ ...p, title: e.target.value }))}
              required
            />
          </Field>

          <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
            <Field label="Kode Kurikulum" icon={BookOpenText}>
              <input
                className="rounded-xl border border-slate-200 px-3 py-2.5 outline-none focus:border-indigo-500"
                placeholder="Contoh: NABP-CP1"
                value={form.code}
                onChange={(e) => setForm((p) => ({ ...p, code: e.target.value }))}
              />
            </Field>
            <Field label="Kategori Rapor" required={!form.parent_id} icon={BookOpenText}>
              <select
                className="rounded-xl border border-slate-200 bg-white px-3 py-2.5"
                value={form.category}
                onChange={(e) => setForm((p) => ({ ...p, category: e.target.value }))}
              >
                {reportCategoryOptions.map((opt) => (
                  <option key={opt.value} value={opt.value}>
                    {opt.label}
                  </option>
                ))}
              </select>
            </Field>
            <Field label="Tipe Struktur" required icon={GitBranch}>
              <select
                className="rounded-xl border border-slate-200 bg-white px-3 py-2.5"
                value={form.node_type}
                onChange={(e) => setForm((p) => ({ ...p, node_type: e.target.value }))}
              >
                {structureTypeOptions.map((opt) => (
                  <option key={opt.value} value={opt.value}>
                    {opt.label}
                  </option>
                ))}
              </select>
            </Field>
            <Field label="Induk Struktur" icon={GitBranch}>
              <FilterableSelect
                selectClassName="min-h-11 w-full rounded-xl border border-slate-200 bg-white px-3 py-2.5 outline-none focus:border-indigo-500 focus:ring-2 focus:ring-indigo-100"
                placeholder="Tanpa induk (node utama)"
                filterPlaceholder="Cari kode atau nama elemen & capaian..."
                value={form.parent_id ?? ""}
                onChange={(value) => {
                  const parentId = value || undefined;
                  if (!parentId) {
                    setForm((p) => ({ ...p, parent_id: undefined }));
                    return;
                  }
                  const parentItem = (parentOptionsQuery.data?.data ?? []).find((x) => String(getEntityId(x)) === String(parentId))
                    ?? (data?.data ?? []).find((x) => String(getEntityId(x)) === String(parentId));
                  const candidateTeacherId = parentItem?.teacher_id ? String(parentItem.teacher_id).trim() : "";
                  setForm((p) => {
                    const safeParentTeacherId =
                      candidateTeacherId &&
                      (!teachersQuery.isSuccess || !teachersQuery.data || validTeacherIds.has(candidateTeacherId))
                        ? candidateTeacherId
                        : p.teacher_id;
                    return {
                      ...p,
                      parent_id: parentId,
                      category: parentItem?.category || p.category,
                      teacher_id: safeParentTeacherId,
                      assessment_type_id: parentItem?.assessment_type_id
                        ? String(parentItem.assessment_type_id)
                        : p.assessment_type_id,
                    };
                  });
                }}
                options={(parentOptionsQuery.data?.data ?? [])
                  .filter(
                    (item) =>
                      (!editing || String(getEntityId(item)) !== String(getEntityId(editing))) &&
                      (!isSuperAdmin || !form.school_id || String(item.school_id) === String(form.school_id))
                  )
                  .map((item) => ({
                    value: getEntityId(item),
                    label: `${item.code ? `${item.code} — ` : ""}${subjectLabel(item)}`,
                  }))}
              />
            </Field>
            <Field label="Semester" required icon={Activity}>
              <select
                className="rounded-xl border border-slate-200 bg-white px-3 py-2.5"
                value={form.semester}
                onChange={(e) => setForm((p) => ({ ...p, semester: Number(e.target.value) }))}
              >
                <option value={0}>Sepanjang Tahun (Semester 1 &amp; 2)</option>
                <option value={1}>Khusus Semester 1 (Ganjil)</option>
                <option value={2}>Khusus Semester 2 (Genap)</option>
              </select>
            </Field>
            <Field label="Urutan Tampil" required icon={Activity}>
              <input
                type="number"
                min={0}
                className="rounded-xl border border-slate-200 px-3 py-2.5"
                value={form.order_no}
                onChange={(e) => setForm((p) => ({ ...p, order_no: Number(e.target.value) }))}
              />
            </Field>
            <Field label="Kelompok Mapel" required icon={BookOpenText}>
              <select
                className="rounded-xl border border-slate-200 bg-white px-3 py-2.5"
                value={form.subject_group}
                onChange={(e) => setForm((p) => ({ ...p, subject_group: e.target.value }))}
              >
                {SUBJECT_GROUP_OPTIONS.map((opt) => (
                  <option key={opt.value} value={opt.value}>
                    {opt.label}
                  </option>
                ))}
              </select>
            </Field>
            <Field label="Fase Kurikulum Merdeka" required icon={Activity}>
              <select
                className="rounded-xl border border-slate-200 bg-white px-3 py-2.5"
                value={form.phase}
                onChange={(e) => setForm((p) => ({ ...p, phase: e.target.value }))}
              >
                {(isSdSmpSma ? supportedFases : ALL_FASES).map((f) => (
                  <option key={f} value={f}>
                    Fase {f}
                  </option>
                ))}
                {!isSdSmpSma && <option value="pondasi">Fase Pondasi (PAUD)</option>}
                {form.phase &&
                  !(isSdSmpSma ? supportedFases : ALL_FASES).includes(
                    form.phase as (typeof ALL_FASES)[number],
                  ) &&
                  (isSdSmpSma || form.phase !== "pondasi") && (
                    <option value={form.phase}>Fase {form.phase}</option>
                  )}
              </select>
            </Field>
          </div>

          <label className="flex items-center gap-2 text-sm text-slate-700">
            <input
              type="checkbox"
              checked={form.report_visible}
              onChange={(e) => setForm((p) => ({ ...p, report_visible: e.target.checked }))}
            />
            Tampilkan bagian ini pada rapor
          </label>

          <Field label="Template Narasi" icon={BookOpenText}>
            <textarea
              className="min-h-20 rounded-xl border border-slate-200 px-3 py-2.5"
              placeholder="Template kalimat narasi perkembangan (opsional)"
              value={form.narrative_template}
              onChange={(e) => setForm((p) => ({ ...p, narrative_template: e.target.value }))}
            />
          </Field>

          {/* Teacher selector */}
          <Field label="Pengampu" required={false} icon={UserRound}>
            <FilterableSelect
              selectClassName="min-h-11 w-full rounded-xl border border-slate-200 bg-white px-3 py-2.5 outline-none focus:border-indigo-500 focus:ring-2 focus:ring-indigo-100"
              placeholder="Pilih guru pengampu"
              filterPlaceholder="Cari nama atau NIP guru..."
              value={
                form.teacher_id && validTeacherIds.has(String(form.teacher_id).trim())
                  ? String(form.teacher_id).trim()
                  : ""
              }
              onChange={(value) => {
                const teacherId = value || undefined;
                const t = teachersList.find((x) => String(getEntityId(x)) === String(teacherId ?? ""));
                setForm((p) => ({
                  ...p,
                  teacher_id: teacherId,
                  author: t ? teacherDisplayName(t) : "",
                }));
              }}
              options={teachersList.map((t) => ({
                value: getEntityId(t),
                label: teacherDisplayName(t),
              }))}
              required={false}
            />
          </Field>

          {/* Tipe Penilaian selector */}
          <Field label="Tipe Penilaian" required={!form.parent_id} icon={Activity}>
            <select
              className="rounded-xl border border-slate-200 bg-white px-3 py-2.5 outline-none focus:border-indigo-500 focus:ring-2 focus:ring-indigo-100"
              value={form.assessment_type_id}
              onChange={(e) => setForm((p) => ({ ...p, assessment_type_id: e.target.value }))}
              required={!form.parent_id}
            >
              <option value="">{form.parent_id ? "Mengikuti Tipe Penilaian Induk" : "Pilih Tipe Penilaian"}</option>
              {(assessmentTypesQuery.data?.data ?? []).map((t) => (
                <option key={t.id} value={t.id}>
                  {t.name} ({t.input_type === "select" ? "Pilihan" : "Angka"})
                </option>
              ))}
            </select>
          </Field>

          {/* ===== Aturan Narasi Berdasarkan Nilai ===== */}
          {selectedAssessmentType && (
            <div className="rounded-xl border border-emerald-200 bg-emerald-50/40 p-4 space-y-3">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <div>
                  <div className="inline-flex items-center gap-1.5 text-sm font-semibold text-slate-900">
                    <Sparkles className="size-4 text-emerald-600" />
                    Aturan Narasi Berdasarkan Nilai
                  </div>
                  <p className="text-xs text-slate-600">
                    Gunakan variabel <code className="rounded bg-emerald-100 px-1 py-0.5 font-mono text-[11px] font-semibold text-emerald-900">[NAMA_ANANDA]</code> untuk menyisipkan nama siswa secara otomatis.
                  </p>
                </div>
                {selectedAssessmentType.input_type === "number" && (
                  <button
                    type="button"
                    onClick={addNumberMappingRow}
                    className="inline-flex items-center gap-1 rounded-lg border border-emerald-300 bg-white px-2.5 py-1.5 text-xs font-semibold text-emerald-800 transition hover:bg-emerald-50"
                  >
                    <Plus className="size-3.5" /> Tambah Rentang Nilai
                  </button>
                )}
              </div>

              {selectedAssessmentType.input_type === "select" ? (
                <div className="space-y-2.5">
                  {selectedTypeOptions.length === 0 ? (
                    <p className="text-xs text-slate-500">Tipe penilaian ini belum memiliki opsi.</p>
                  ) : (
                    selectedTypeOptions.map((opt) => (
                      <div
                        key={opt}
                        className="grid grid-cols-1 gap-2 rounded-xl border border-slate-200/90 bg-white p-3 sm:grid-cols-[120px_1fr] sm:items-start"
                      >
                        <div className="flex items-center gap-2 pt-1">
                          <span className="inline-flex items-center rounded-lg border border-emerald-200 bg-emerald-50 px-2.5 py-1 text-xs font-bold text-emerald-800">
                            {opt}
                          </span>
                        </div>
                        <textarea
                          rows={2}
                          value={form.selectMappings[opt] ?? ""}
                          onChange={(e) => updateSelectMapping(opt, e.target.value)}
                          placeholder={`Template narasi untuk capaian ${opt} (contoh: Ananda [NAMA_ANANDA] telah berkembang sangat baik dalam...)`}
                          className="w-full rounded-lg border border-slate-200 px-3 py-2 text-sm outline-none focus:border-emerald-600"
                        />
                      </div>
                    ))
                  )}
                </div>
              ) : (
                <div className="space-y-2.5">
                  {form.numberMappings.length === 0 ? (
                    <p className="text-xs italic text-slate-500">
                      Belum ada aturan rentang nilai. Klik &quot;Tambah Rentang Nilai&quot; untuk menambahkan.
                    </p>
                  ) : (
                    form.numberMappings.map((row, idx) => (
                      <div
                        key={idx}
                        className="flex flex-col gap-2 rounded-xl border border-slate-200 bg-white p-3 sm:flex-row sm:items-start"
                      >
                        <div className="flex items-center gap-1.5 sm:w-44 shrink-0">
                          <input
                            type="number"
                            step="any"
                            placeholder="Min"
                            value={row.min_value}
                            onChange={(e) => updateNumberMappingRow(idx, "min_value", e.target.value)}
                            className="w-20 rounded-lg border border-slate-200 px-2.5 py-1.5 text-sm outline-none focus:border-emerald-600"
                          />
                          <span className="text-xs text-slate-400">–</span>
                          <input
                            type="number"
                            step="any"
                            placeholder="Max"
                            value={row.max_value}
                            onChange={(e) => updateNumberMappingRow(idx, "max_value", e.target.value)}
                            className="w-20 rounded-lg border border-slate-200 px-2.5 py-1.5 text-sm outline-none focus:border-emerald-600"
                          />
                        </div>
                        <textarea
                          rows={2}
                          value={row.narrative}
                          onChange={(e) => updateNumberMappingRow(idx, "narrative", e.target.value)}
                          placeholder="Template narasi (contoh: Ananda [NAMA_ANANDA] menunjukkan capaian..."
                          className="flex-1 rounded-lg border border-slate-200 px-3 py-1.5 text-sm outline-none focus:border-emerald-600"
                        />
                        <button
                          type="button"
                          onClick={() => removeNumberMappingRow(idx)}
                          className="self-end rounded-lg p-1.5 text-slate-400 hover:bg-rose-50 hover:text-rose-600 sm:self-center"
                          title="Hapus baris rentang"
                        >
                          <X className="size-4" />
                        </button>
                      </div>
                    ))
                  )}
                </div>
              )}
            </div>
          )}

          {/* ===== Inline Sub-Items ===== */}
          <div className="rounded-xl border border-slate-200 bg-slate-50/70 p-4">
            <div className="mb-3 flex items-center justify-between">
              <span className="inline-flex items-center gap-1.5 text-sm font-medium text-slate-700">
                <GitBranch className="size-3.5 text-slate-500" />
                Point Penilaian
                <span className="rounded-full bg-slate-100 px-2 py-0.5 text-[10px] font-semibold text-slate-500">
                  Opsional
                </span>
              </span>
              <button
                type="button"
                onClick={addSubItem}
                className="inline-flex items-center gap-1 rounded-lg border border-indigo-200 bg-indigo-50 px-2.5 py-1.5 text-xs font-medium text-indigo-700 transition hover:bg-indigo-100"
              >
                <Plus className="size-3" /> Tambah Point
              </button>
            </div>

            {form.subItems.length === 0 && (
              <p className="text-xs italic text-slate-400">
                Belum ada point penilaian. Klik &quot;Tambah Point&quot; untuk menambahkan.
              </p>
            )}

            <div className="space-y-2">
              {form.subItems.map((sub, idx) => (
                <div key={idx} className="flex items-center gap-2">
                  <span className="flex size-6 shrink-0 items-center justify-center rounded-full bg-indigo-100 text-[10px] font-bold text-indigo-700">
                    {idx + 1}
                  </span>
                  <input
                    className="flex-1 rounded-lg border border-slate-200 bg-white px-3 py-2 text-sm outline-none focus:border-indigo-500 focus:ring-2 focus:ring-indigo-100"
                    placeholder={`Point penilaian ke-${idx + 1}`}
                    value={sub.name}
                    onChange={(e) => updateSubItem(idx, e.target.value)}
                  />
                  <button
                    type="button"
                    onClick={() => removeSubItem(idx)}
                    className="rounded-lg p-1.5 text-slate-400 transition hover:bg-rose-50 hover:text-rose-600"
                    title="Hapus point"
                  >
                    <X className="size-4" />
                  </button>
                </div>
              ))}
            </div>
          </div>

          <FieldError id="subject-form-error" message={formError} onReload={() => window.location.reload()} />
          {/* Form actions */}
          <div className="modal-footer flex justify-end gap-2 pt-1">
            <button
              type="button"
              onClick={() => {
                setFormError(null);
                setOpenModal(false);
              }}
              className="min-h-11 rounded-xl border border-slate-200 px-4 py-2 text-sm font-medium text-slate-700 transition duration-150 hover:bg-slate-50"
            >
              Batal
            </button>
            <button
              className="min-h-11 rounded-xl bg-indigo-600 px-4 py-2 text-sm font-medium text-white transition duration-150 hover:bg-indigo-700 disabled:opacity-50"
              type="submit"
              disabled={submitting}
            >
              {submitting ? "Menyimpan..." : editing ? "Simpan Perubahan" : "Buat Elemen & Capaian"}
            </button>
          </div>
        </form>
      </Modal>

      {/* ===== Detail Modal ===== */}
      <Modal open={!!detailBook} title="Detail Elemen & Capaian" onClose={() => setDetailBook(null)}>
        {detailBook && (
          <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
            <DetailItem label="Nama Elemen & Capaian" value={subjectLabel(detailBook)} />
            <DetailItem label="Kode" value={detailBook.code || "-"} />
            <DetailItem
              label="Kategori"
              value={
                (reportCategoriesQuery.data ?? []).find((item) => item.code === detailBook.category)?.name ||
                CURRICULUM_CATEGORIES.find(([value]) => value === detailBook.category)?.[1] ||
                detailBook.category ||
                "-"
              }
            />
            <DetailItem
              label="Tipe Struktur"
              value={
                (structureTypesQuery.data ?? []).find((item) => item.code === detailBook.node_type)?.name ||
                NODE_TYPES.find(([value]) => value === detailBook.node_type)?.[1] ||
                detailBook.node_type ||
                "-"
              }
            />
            <DetailItem
              label="Semester"
              value={
                detailBook.semester === 1
                  ? "Khusus Semester 1 (Ganjil)"
                  : detailBook.semester === 2
                    ? "Khusus Semester 2 (Genap)"
                    : "Sepanjang Tahun (Semester 1 & 2)"
              }
            />
            <DetailItem label="Urutan" value={String(detailBook.order_no ?? 0)} />
            <DetailItem
              label="Pengampu"
              value={
                detailBook.teacher?.name ||
                (detailBook.teacher ? teacherDisplayName(detailBook.teacher) : detailBook.author || "-")
              }
            />
            {isSuperAdmin && (
              <DetailItem
                label="Sekolah"
                value={
                  detailBook.school?.name ??
                  schoolsQuery.data?.data.find((s) => getEntityId(s) === detailBook.school_id)?.name ??
                  (detailBook.school_id || "-")
                }
              />
            )}
            {(detailBook.children?.length ?? 0) > 0 && (
              <div className="rounded-xl border border-slate-200 bg-slate-50 px-3 py-2.5 md:col-span-2">
                <div className="mb-2 text-xs font-semibold uppercase tracking-wide text-slate-500">
                  Point Penilaian
                </div>
                <ul className="list-inside space-y-1 text-sm text-slate-800">
                  {detailBook.children!.map((child, idx) => (
                    <li key={getEntityId(child)} className="flex items-center gap-2">
                      <span className="flex size-5 shrink-0 items-center justify-center rounded-full bg-indigo-100 text-[10px] font-bold text-indigo-700">
                        {idx + 1}
                      </span>
                      {subjectLabel(child)}
                    </li>
                  ))}
                </ul>
              </div>
            )}
          </div>
        )}
      </Modal>

      {/* ===== Konfirmasi Hapus Elemen & Capaian ===== */}
      <Modal open={!!deleteTarget} title="Konfirmasi Hapus Elemen & Capaian" onClose={() => setDeleteTarget(null)}>
        {deleteTarget && (
          <div className="space-y-4">
            <p className="text-sm text-slate-700">
              {`Apakah Anda yakin ingin menghapus "${deleteTarget.title || deleteTarget.name}"? Jika elemen ini memiliki sub-elemen atau indikator di bawahnya, data terkait juga dapat terdampak.`}
            </p>
            <div className="flex justify-end gap-2">
              <button type="button" onClick={() => setDeleteTarget(null)} className="min-h-11 rounded-xl border border-slate-200 px-4 py-2 text-sm font-medium text-slate-700 transition duration-150 hover:bg-slate-50">
                Batal
              </button>
              <button
                type="button"
                onClick={() => deleteMutation.mutate(deleteTarget)}
                disabled={deleteMutation.isPending}
                className="min-h-11 rounded-xl bg-rose-600 px-4 py-2 text-sm font-semibold text-white transition duration-150 hover:bg-rose-700 disabled:opacity-60"
              >
                {deleteMutation.isPending ? "Menghapus..." : "Ya, Hapus"}
              </button>
            </div>
          </div>
        )}
      </Modal>
    </>
  );
}

function Field({
  label,
  required,
  icon: Icon,
  children,
}: {
  label: string;
  required?: boolean;
  icon: React.ComponentType<{ className?: string }>;
  children: React.ReactNode;
}) {
  return (
    <label className="grid gap-1.5 text-sm">
      <span className="inline-flex items-center gap-1.5 text-slate-700">
        <Icon className="size-3.5 text-slate-500" />
        <span className="font-medium">{label}</span>
        <span
          aria-hidden="true"
          className={`rounded-full px-2 py-0.5 text-[10px] font-semibold ${
            required ? "bg-rose-100 text-rose-700" : "bg-slate-100 text-slate-500"
          }`}
        >
          {required ? "Wajib" : "Opsional"}
        </span>
      </span>
      {children}
    </label>
  );
}

function DetailItem({ label, value }: { label: string; value?: string }) {
  return (
    <div className="rounded-xl border border-slate-200 bg-slate-50 px-3 py-2.5">
      <div className="text-xs font-semibold uppercase tracking-wide text-slate-500">{label}</div>
      <div className="mt-1 break-all text-sm text-slate-800">{value || "-"}</div>
    </div>
  );
}
