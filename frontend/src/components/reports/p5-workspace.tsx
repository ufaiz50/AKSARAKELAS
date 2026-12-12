"use client";

import { useEffect, useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  AlertTriangle,
  CheckCircle2,
  FolderPlus,
  Loader2,
  Lock,
  Pencil,
  Plus,
  Save,
  Sparkles,
  Trash2,
} from "lucide-react";
import { api } from "@/lib/api/client";
import { auth } from "@/lib/auth";
import { useSchool } from "@/context/school-context";
import { Modal } from "@/components/ui/modal";
import { FormField, getErrorMessage, isLockedError } from "@/components/ui/form-field";
import { useToast } from "@/components/ui/toast-provider";
import type {
  BulkUpsertP5AssessmentsPayload,
  CreateP5ProjectPayload,
  P5AssessmentsListData,
  P5DimensionItem,
  P5DimensionRating,
  P5Project,
  P5Rating,
  UpdateP5ProjectPayload,
} from "@/types/eraport_v2";
import {
  P5_DEFAULT_DIMENSIONS,
  P5_DEFAULT_THEMES,
  P5_RATING_LABELS,
  P5_RATINGS,
} from "@/types/eraport_v2";

export type WorkspaceStudentItem = {
  id: string;
  nama: string;
  nis?: string;
  nisn?: string;
};

type P5WorkspaceProps = {
  classId: string;
  className: string;
  academicYear: string;
  semester: number;
  students: readonly WorkspaceStudentItem[];
  canEdit: boolean;
  lockedStudentIds?: ReadonlySet<string>;
};

type StudentDraftRow = {
  ratings: Record<number, P5Rating>;
  processNotes: string;
  dirty: boolean;
};

const RATING_PILL_STYLES: Record<P5Rating, { active: string; idle: string }> = {
  BB: {
    active: "bg-[#9F1239] text-white border-[#9F1239] shadow-xs",
    idle: "bg-white text-[#57534E] border-[#E7DFD3] hover:border-[#FECDD3] hover:bg-[#FFF1F2] hover:text-[#9F1239]",
  },
  MB: {
    active: "bg-[#B45309] text-white border-[#B45309] shadow-xs",
    idle: "bg-white text-[#57534E] border-[#E7DFD3] hover:border-[#FDE68A] hover:bg-[#FFFBEB] hover:text-[#92400E]",
  },
  BSH: {
    active: "bg-[#C2410C] text-white border-[#C2410C] shadow-xs",
    idle: "bg-white text-[#57534E] border-[#E7DFD3] hover:border-[#FDBA74] hover:bg-[#FFF3EB] hover:text-[#9A3412]",
  },
  SAB: {
    active: "bg-[#15803D] text-white border-[#15803D] shadow-xs",
    idle: "bg-white text-[#57534E] border-[#E7DFD3] hover:border-[#BBF7D0] hover:bg-[#F0FDF4] hover:text-[#166534]",
  },
};

function makeEmptyDimension(index: number): P5DimensionItem {
  return {
    code: `D${index + 1}`,
    dimension: "",
    sub_element: "",
    target_phase: "",
  };
}

export function P5Workspace({
  classId,
  className,
  academicYear,
  semester,
  students,
  canEdit,
  lockedStudentIds,
}: P5WorkspaceProps) {
  const { selectedSchoolId } = useSchool();
  const { showToast } = useToast();
  const queryClient = useQueryClient();
  const isSuperAdmin = auth.getRole() === "super_admin";

  const [selectedProjectId, setSelectedProjectId] = useState<string>("");
  const [serverLocked, setServerLocked] = useState(false);

  // Project CRUD modal state
  const [modalOpen, setModalOpen] = useState(false);
  const [editingProject, setEditingProject] = useState<P5Project | null>(null);
  const [theme, setTheme] = useState("");
  const [title, setTitle] = useState("");
  const [description, setDescription] = useState("");
  const [dimensions, setDimensions] = useState<P5DimensionItem[]>([
    { code: "D1", dimension: P5_DEFAULT_DIMENSIONS[2], sub_element: "Kolaborasi", target_phase: "" },
    { code: "D2", dimension: P5_DEFAULT_DIMENSIONS[4], sub_element: "Memperoleh dan memproses informasi", target_phase: "" },
  ]);
  const [formError, setFormError] = useState<string | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<P5Project | null>(null);

  // Assessment matrix local drafts keyed by `${projectId}:${studentId}`
  const [draftsByStudent, setDraftsByStudent] = useState<Record<string, StudentDraftRow>>({});

  const anyStudentLocked = useMemo(() => {
    if (serverLocked) return true;
    if (!lockedStudentIds || lockedStudentIds.size === 0) return false;
    return students.some((s) => lockedStudentIds.has(s.id));
  }, [lockedStudentIds, serverLocked, students]);

  const projectsQuery = useQuery({
    queryKey: ["p5-projects", classId, academicYear, semester, selectedSchoolId ?? ""],
    enabled: Boolean(classId && academicYear && semester),
    queryFn: async () => {
      const res = await api.get<{ data: P5Project[] }>("/reports/p5-projects", {
        params: {
          class_id: classId,
          academic_year: academicYear,
          semester,
          ...(isSuperAdmin && selectedSchoolId ? { school_id: selectedSchoolId } : {}),
        },
      });
      return res.data.data ?? [];
    },
  });

  const projects = useMemo(() => projectsQuery.data ?? [], [projectsQuery.data]);

  const effectiveProjectId = useMemo(() => {
    if (selectedProjectId && projects.some((p) => p.id === selectedProjectId)) {
      return selectedProjectId;
    }
    return projects[0]?.id ?? "";
  }, [projects, selectedProjectId]);

  const activeProject = useMemo(
    () => projects.find((p) => p.id === effectiveProjectId) ?? null,
    [projects, effectiveProjectId],
  );

  const assessmentsQuery = useQuery({
    queryKey: ["p5-assessments", effectiveProjectId, selectedSchoolId ?? ""],
    enabled: Boolean(effectiveProjectId),
    queryFn: async () => {
      const res = await api.get<{ data: P5AssessmentsListData }>(
        `/reports/p5-projects/${effectiveProjectId}/assessments`,
      );
      return res.data.data;
    },
  });

  // Reset server lock notice when switching class/term
  useEffect(() => {
    setServerLocked(false);
    setDraftsByStudent({});
  }, [classId, academicYear, semester]);

  // Hydrate matrix drafts whenever active project or server assessments change
  useEffect(() => {
    if (!activeProject) {
      setDraftsByStudent({});
      return;
    }
    const serverRows = assessmentsQuery.data?.assessments ?? [];
    const byStudent = new Map(serverRows.map((row) => [row.student_id, row]));
    const next: Record<string, StudentDraftRow> = {};

    for (const st of students) {
      const existing = byStudent.get(st.id);
      const ratingMap: Record<number, P5Rating> = {};
      if (existing) {
        activeProject.dimensions.forEach((dim, idx) => {
          const matched =
            existing.dimension_ratings.find(
              (r) =>
                (dim.code && r.code && r.code.toLowerCase() === dim.code.toLowerCase()) ||
                r.dimension.toLowerCase() === dim.dimension.toLowerCase(),
            ) ?? existing.dimension_ratings[idx];
          if (matched && P5_RATINGS.includes(matched.rating)) {
            ratingMap[idx] = matched.rating;
          }
        });
      }
      next[st.id] = {
        ratings: ratingMap,
        processNotes: existing?.process_notes ?? "",
        dirty: false,
      };
    }
    setDraftsByStudent(next);
  }, [activeProject, assessmentsQuery.data, students]);

  const openCreateModal = () => {
    setEditingProject(null);
    setTheme(P5_DEFAULT_THEMES[0]);
    setTitle("");
    setDescription("");
    setDimensions([
      { code: "D1", dimension: P5_DEFAULT_DIMENSIONS[2], sub_element: "Kolaborasi", target_phase: "" },
      { code: "D2", dimension: P5_DEFAULT_DIMENSIONS[4], sub_element: "Bernalar kritis", target_phase: "" },
    ]);
    setFormError(null);
    setModalOpen(true);
  };

  const openEditModal = (project: P5Project) => {
    setEditingProject(project);
    setTheme(project.theme);
    setTitle(project.title);
    setDescription(project.description ?? "");
    setDimensions(
      project.dimensions.length > 0
        ? project.dimensions.map((d, i) => ({
            code: d.code || `D${i + 1}`,
            dimension: d.dimension,
            sub_element: d.sub_element ?? "",
            target_phase: d.target_phase ?? "",
          }))
        : [makeEmptyDimension(0)],
    );
    setFormError(null);
    setModalOpen(true);
  };

  const saveProjectMutation = useMutation({
    mutationFn: async () => {
      const cleanDims = dimensions
        .map((d, idx) => ({
          code: (d.code || `D${idx + 1}`).trim(),
          dimension: d.dimension.trim(),
          sub_element: d.sub_element?.trim() || "",
          target_phase: d.target_phase?.trim() || "",
        }))
        .filter((d) => d.dimension.length > 0);

      if (!theme.trim() || !title.trim()) {
        throw new Error("Tema dan judul projek P5 wajib diisi.");
      }
      if (cleanDims.length === 0) {
        throw new Error("Minimal satu dimensi P5 harus diisi.");
      }

      if (editingProject) {
        const payload: UpdateP5ProjectPayload = auth.stripSchoolId({
          ...(isSuperAdmin && selectedSchoolId ? { school_id: selectedSchoolId } : {}),
          theme: theme.trim(),
          title: title.trim(),
          description: description.trim(),
          dimensions: cleanDims,
        });
        const res = await api.put<{ data: P5Project }>(
          `/reports/p5-projects/${editingProject.id}`,
          payload,
        );
        return res.data.data;
      }

      const payload: CreateP5ProjectPayload = auth.stripSchoolId({
        ...(isSuperAdmin && selectedSchoolId ? { school_id: selectedSchoolId } : {}),
        class_id: classId,
        academic_year: academicYear,
        semester,
        theme: theme.trim(),
        title: title.trim(),
        description: description.trim(),
        dimensions: cleanDims,
        sort_order: projects.length + 1,
      });
      const res = await api.post<{ data: P5Project }>("/reports/p5-projects", payload);
      return res.data.data;
    },
    onSuccess: (saved) => {
      setModalOpen(false);
      setFormError(null);
      setSelectedProjectId(saved.id);
      void queryClient.invalidateQueries({ queryKey: ["p5-projects", classId, academicYear, semester] });
      void queryClient.invalidateQueries({ queryKey: ["p5-assessments", saved.id] });
      void queryClient.invalidateQueries({ queryKey: ["reports-checklist", classId] });
      showToast(editingProject ? "Projek P5 diperbarui." : "Projek P5 ditambahkan.", "success");
    },
    onError: (err: unknown) => {
      if (isLockedError(err)) setServerLocked(true);
      const msg = getErrorMessage(err, "Gagal menyimpan projek P5.");
      setFormError(msg);
      showToast(msg, "error");
    },
  });

  const deleteProjectMutation = useMutation({
    mutationFn: async (projectId: string) => {
      await api.delete(`/reports/p5-projects/${projectId}`);
    },
    onSuccess: () => {
      setDeleteTarget(null);
      setSelectedProjectId("");
      void queryClient.invalidateQueries({ queryKey: ["p5-projects", classId, academicYear, semester] });
      void queryClient.invalidateQueries({ queryKey: ["reports-checklist", classId] });
      showToast("Projek P5 dihapus.", "success");
    },
    onError: (err: unknown) => {
      if (isLockedError(err)) setServerLocked(true);
      showToast(getErrorMessage(err, "Gagal menghapus projek P5."), "error");
    },
  });

  const dirtyStudentIds = useMemo(
    () =>
      Object.entries(draftsByStudent)
        .filter(([, row]) => row.dirty)
        .map(([studentId]) => studentId),
    [draftsByStudent],
  );

  const saveAssessmentsMutation = useMutation({
    mutationFn: async (targetStudentIds: string[]) => {
      if (!activeProject) return;
      const items: BulkUpsertP5AssessmentsPayload["items"] = [];
      for (const sid of targetStudentIds) {
        if (lockedStudentIds?.has(sid)) continue;
        const draft = draftsByStudent[sid];
        if (!draft) continue;
        const ratings: P5DimensionRating[] = [];
        activeProject.dimensions.forEach((dim, idx) => {
          const rating = draft.ratings[idx];
          if (rating) {
            ratings.push({
              code: dim.code || `D${idx + 1}`,
              dimension: dim.dimension,
              sub_element: dim.sub_element || "",
              rating,
            });
          }
        });
        if (ratings.length === 0) continue;
        items.push({
          student_id: sid,
          dimension_ratings: ratings,
          process_notes: draft.processNotes.trim(),
        });
      }

      if (items.length === 0) {
        throw new Error("Pilih minimal satu capaian (BB/MB/BSH/SAB) sebelum menyimpan.");
      }

      const payload: BulkUpsertP5AssessmentsPayload = auth.stripSchoolId({
        ...(isSuperAdmin && selectedSchoolId ? { school_id: selectedSchoolId } : {}),
        items,
      });

      const res = await api.put<{ saved_count: number }>(
        `/reports/p5-projects/${activeProject.id}/assessments/bulk`,
        payload,
      );
      return res.data;
    },
    onSuccess: (res) => {
      setDraftsByStudent((prev) => {
        const next: Record<string, StudentDraftRow> = {};
        for (const [k, v] of Object.entries(prev)) {
          next[k] = { ...v, dirty: false };
        }
        return next;
      });
      void queryClient.invalidateQueries({ queryKey: ["p5-assessments", effectiveProjectId] });
      void queryClient.invalidateQueries({ queryKey: ["reports-checklist", classId] });
      void queryClient.invalidateQueries({ queryKey: ["reports-summary"] });
      showToast(`Penilaian P5 tersimpan (${res?.saved_count ?? 0} siswa).`, "success");
    },
    onError: (err: unknown) => {
      if (isLockedError(err)) setServerLocked(true);
      showToast(getErrorMessage(err, "Gagal menyimpan penilaian P5."), "error");
    },
  });

  const setStudentRating = (studentId: string, dimIdx: number, rating: P5Rating) => {
    setDraftsByStudent((prev) => {
      const current = prev[studentId] ?? { ratings: {}, processNotes: "", dirty: false };
      return {
        ...prev,
        [studentId]: {
          ...current,
          ratings: { ...current.ratings, [dimIdx]: rating },
          dirty: true,
        },
      };
    });
  };

  const setStudentNotes = (studentId: string, notes: string) => {
    setDraftsByStudent((prev) => {
      const current = prev[studentId] ?? { ratings: {}, processNotes: "", dirty: false };
      return {
        ...prev,
        [studentId]: {
          ...current,
          processNotes: notes,
          dirty: true,
        },
      };
    });
  };

  const applyRatingToAllStudents = (dimIdx: number, rating: P5Rating) => {
    setDraftsByStudent((prev) => {
      const next = { ...prev };
      for (const st of students) {
        if (lockedStudentIds?.has(st.id)) continue;
        const current = next[st.id] ?? { ratings: {}, processNotes: "", dirty: false };
        next[st.id] = {
          ...current,
          ratings: { ...current.ratings, [dimIdx]: rating },
          dirty: true,
        };
      }
      return next;
    });
  };

  return (
    <div className="space-y-4">
      {/* Header & Project Strip */}
      <div className="rounded-2xl border border-[#E7DFD3] bg-white p-4 shadow-xs sm:p-5">
        <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
          <div>
            <div className="flex items-center gap-2">
              <Sparkles className="size-4 text-[#C2410C]" />
              <h2 className="font-display text-lg font-bold text-[#1C1917]">
                Projek Penguatan Profil Pelajar Pancasila (P5)
              </h2>
            </div>
            <p className="mt-0.5 text-xs text-[#57534E]">
              Kelas <strong className="text-[#1C1917]">{className}</strong> · Tahun Ajaran{" "}
              <span className="font-mono tabular-nums">{academicYear}</span> · Semester {semester}.
              Skala capaian: <span className="font-semibold">BB</span> (Belum Berkembang),{" "}
              <span className="font-semibold">MB</span> (Mulai Berkembang),{" "}
              <span className="font-semibold">BSH</span> (Berkembang Sesuai Harapan),{" "}
              <span className="font-semibold">SAB</span> (Sangat Berkembang).
            </p>
          </div>
          {canEdit && (
            <button
              type="button"
              disabled={anyStudentLocked}
              onClick={openCreateModal}
              className="inline-flex min-h-10 shrink-0 items-center justify-center gap-1.5 rounded-xl bg-[#C2410C] px-4 py-2 text-xs font-semibold text-white shadow-xs transition hover:bg-[#9A3412] disabled:cursor-not-allowed disabled:opacity-50"
            >
              <FolderPlus className="size-4" />
              Tambah Projek P5
            </button>
          )}
        </div>

        {anyStudentLocked && (
          <div className="mt-3 flex items-start gap-2.5 rounded-xl border border-[#FDBA74] bg-[#FFF3EB] px-3.5 py-2.5 text-xs text-[#9A3412]">
            <Lock className="mt-0.5 size-4 shrink-0" />
            <div>
              <span className="font-semibold">Sebagian atau seluruh rapor kelas sudah difinalisasi (423 Locked).</span>{" "}
              Penambahan/perubahan projek P5 dan penilaian siswa yang telah difinalisasi dikunci sampai admin membuka kunci rapor.
            </div>
          </div>
        )}

        {/* Project selector pills */}
        <div className="mt-4">
          {projectsQuery.isPending ? (
            <div className="flex gap-2">
              <div className="h-10 w-44 animate-pulse rounded-xl bg-[#F4EDE2]" />
              <div className="h-10 w-40 animate-pulse rounded-xl bg-[#F4EDE2]" />
            </div>
          ) : projectsQuery.isError ? (
            <div className="flex items-center gap-2 rounded-xl border border-rose-200 bg-rose-50 px-3.5 py-2.5 text-xs text-rose-700">
              <AlertTriangle className="size-4 shrink-0" />
              <span>{getErrorMessage(projectsQuery.error, "Gagal memuat daftar projek P5.")}</span>
            </div>
          ) : projects.length === 0 ? (
            <div className="rounded-xl border border-dashed border-[#E7DFD3] bg-[#FAF7F2] px-4 py-6 text-center">
              <p className="text-sm font-semibold text-[#1C1917]">Belum ada Projek P5 untuk kelas ini</p>
              <p className="mt-1 text-xs text-[#57534E]">
                {canEdit
                  ? "Klik \"Tambah Projek P5\" untuk menentukan tema, judul, dan dimensi yang dinilai."
                  : "Wali kelas atau admin belum menambahkan projek P5 pada semester ini."}
              </p>
            </div>
          ) : (
            <div className="flex flex-wrap items-center gap-2">
              {projects.map((project, index) => {
                const selected = project.id === effectiveProjectId;
                return (
                  <button
                    key={project.id}
                    type="button"
                    onClick={() => setSelectedProjectId(project.id)}
                    className={`inline-flex min-h-10 items-center gap-2 rounded-xl border px-3.5 py-2 text-left text-xs font-semibold transition ${
                      selected
                        ? "border-[#C2410C] bg-[#FFF3EB] text-[#9A3412] shadow-xs"
                        : "border-[#E7DFD3] bg-[#FAF7F2] text-[#57534E] hover:border-[#D6CBB9] hover:text-[#1C1917]"
                    }`}
                  >
                    <span className="inline-flex size-5 items-center justify-center rounded-full bg-white font-mono text-[11px] font-bold text-[#C2410C] ring-1 ring-[#E7DFD3]">
                      {index + 1}
                    </span>
                    <span className="max-w-[220px] truncate">{project.title}</span>
                  </button>
                );
              })}
            </div>
          )}
        </div>
      </div>

      {/* Active Project Details + Student Matrix */}
      {activeProject && (
        <div className="overflow-hidden rounded-2xl border border-[#E7DFD3] bg-white shadow-xs">
          <div className="flex flex-col gap-3 border-b border-[#E7DFD3] bg-[#FAF7F2] px-4 py-3.5 sm:flex-row sm:items-start sm:justify-between sm:px-5">
            <div className="space-y-1">
              <div className="flex flex-wrap items-center gap-2">
                <span className="inline-flex rounded-full bg-[#FFF3EB] px-2.5 py-0.5 text-[11px] font-semibold text-[#9A3412] ring-1 ring-[#FDBA74]">
                  {activeProject.theme}
                </span>
                <span className="font-mono text-[11px] text-[#57534E] tabular-nums">
                  {activeProject.dimensions.length} dimensi
                </span>
              </div>
              <h3 className="font-display text-base font-bold text-[#1C1917]">{activeProject.title}</h3>
              {activeProject.description && (
                <p className="text-xs leading-relaxed text-[#57534E]">{activeProject.description}</p>
              )}
            </div>

            <div className="flex flex-wrap items-center gap-2">
              {canEdit && (
                <>
                  <button
                    type="button"
                    disabled={anyStudentLocked}
                    onClick={() => openEditModal(activeProject)}
                    className="inline-flex min-h-9 items-center gap-1.5 rounded-lg border border-[#E7DFD3] bg-white px-3 py-1.5 text-xs font-semibold text-[#1C1917] transition hover:bg-[#FAF7F2] disabled:opacity-50"
                  >
                    <Pencil className="size-3.5" />
                    Ubah Projek
                  </button>
                  <button
                    type="button"
                    disabled={anyStudentLocked}
                    onClick={() => setDeleteTarget(activeProject)}
                    className="inline-flex min-h-9 items-center gap-1.5 rounded-lg border border-rose-200 bg-white px-3 py-1.5 text-xs font-semibold text-rose-700 transition hover:bg-rose-50 disabled:opacity-50"
                  >
                    <Trash2 className="size-3.5" />
                    Hapus
                  </button>
                </>
              )}
            </div>
          </div>

          {assessmentsQuery.isPending ? (
            <div className="space-y-2.5 p-4">
              {Array.from({ length: 4 }).map((_, i) => (
                <div key={i} className="h-14 animate-pulse rounded-xl bg-[#FAF7F2]" />
              ))}
            </div>
          ) : students.length === 0 ? (
            <div className="p-8 text-center text-sm text-[#57534E]">
              Belum ada siswa aktif terdaftar pada kelas dan semester ini.
            </div>
          ) : (
            <>
              <div className="overflow-x-auto">
                <table className="w-full min-w-[780px] text-left text-xs text-[#1C1917]">
                  <thead className="sticky top-0 z-10 border-b border-[#E7DFD3] bg-[#FAF7F2]/95 backdrop-blur">
                    <tr>
                      <th className="w-10 px-3 py-3 text-center font-semibold text-[#57534E]">No</th>
                      <th className="min-w-[180px] px-3 py-3 font-semibold text-[#57534E]">Peserta Didik</th>
                      {activeProject.dimensions.map((dim, dimIdx) => (
                        <th key={`${dim.code ?? dimIdx}-${dim.dimension}`} className="min-w-[175px] px-3 py-2.5 align-top">
                          <div className="font-semibold text-[#1C1917]">
                            {dim.code ? `${dim.code}. ` : ""}
                            {dim.dimension}
                          </div>
                          {dim.sub_element && (
                            <div className="mt-0.5 text-[11px] font-normal text-[#57534E]">{dim.sub_element}</div>
                          )}
                          {canEdit && !anyStudentLocked && (
                            <div className="mt-1.5 flex items-center gap-1">
                              <span className="text-[10px] font-normal text-[#57534E]">Isi semua:</span>
                              {P5_RATINGS.map((rt) => (
                                <button
                                  key={rt}
                                  type="button"
                                  title={`Tetapkan semua siswa ${rt} (${P5_RATING_LABELS[rt]})`}
                                  onClick={() => applyRatingToAllStudents(dimIdx, rt)}
                                  className="rounded border border-[#E7DFD3] bg-white px-1.5 py-0.5 text-[10px] font-bold text-[#57534E] transition hover:border-[#C2410C] hover:text-[#C2410C]"
                                >
                                  {rt}
                                </button>
                              ))}
                            </div>
                          )}
                        </th>
                      ))}
                      <th className="min-w-[220px] px-3 py-3 font-semibold text-[#57534E]">Catatan Proses</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-[#F4EDE2]">
                    {students.map((st, idx) => {
                      const rowDraft = draftsByStudent[st.id] ?? { ratings: {}, processNotes: "", dirty: false };
                      const rowLocked = serverLocked || Boolean(lockedStudentIds?.has(st.id));
                      const disabled = !canEdit || rowLocked || saveAssessmentsMutation.isPending;

                      return (
                        <tr
                          key={st.id}
                          className={`transition-colors ${rowLocked ? "bg-[#FAF7F2]/60" : "hover:bg-[#FAF7F2]/50"}`}
                        >
                          <td className="px-3 py-3 text-center font-mono text-[#57534E] tabular-nums">
                            {idx + 1}
                          </td>
                          <td className="px-3 py-3 align-top">
                            <div className="flex items-center gap-1.5">
                              <span className="font-semibold text-[#1C1917]">{st.nama}</span>
                              {rowLocked && (
                                <span
                                  title="Rapor siswa ini telah difinalisasi"
                                  className="inline-flex items-center gap-0.5 rounded-full bg-[#F4EDE2] px-1.5 py-0.5 text-[10px] font-semibold text-[#57534E]"
                                >
                                  <Lock className="size-2.5" /> Final
                                </span>
                              )}
                              {rowDraft.dirty && !rowLocked && (
                                <span className="inline-block size-2 rounded-full bg-[#C2410C]" title="Belum disimpan" />
                              )}
                            </div>
                            <div className="mt-0.5 font-mono text-[11px] text-[#57534E] tabular-nums">
                              NISN: {st.nisn || "-"}
                            </div>
                          </td>
                          {activeProject.dimensions.map((dim, dimIdx) => {
                            const selectedRating = rowDraft.ratings[dimIdx];
                            return (
                              <td key={`${st.id}-${dimIdx}`} className="px-3 py-2.5 align-top">
                                <div className="grid grid-cols-4 gap-1" role="group" aria-label={`Capaian ${dim.dimension} untuk ${st.nama}`}>
                                  {P5_RATINGS.map((rt) => {
                                    const active = selectedRating === rt;
                                    const style = RATING_PILL_STYLES[rt];
                                    return (
                                      <button
                                        key={rt}
                                        type="button"
                                        disabled={disabled}
                                        aria-pressed={active}
                                        title={P5_RATING_LABELS[rt]}
                                        onClick={() => setStudentRating(st.id, dimIdx, rt)}
                                        className={`min-h-8 rounded-lg border px-1.5 py-1 text-[11px] font-bold transition disabled:cursor-not-allowed disabled:opacity-55 ${
                                          active ? style.active : style.idle
                                        }`}
                                      >
                                        {rt}
                                      </button>
                                    );
                                  })}
                                </div>
                              </td>
                            );
                          })}
                          <td className="px-3 py-2.5 align-top">
                            <textarea
                              rows={2}
                              disabled={disabled}
                              value={rowDraft.processNotes}
                              onChange={(e) => setStudentNotes(st.id, e.target.value)}
                              placeholder="Catatan perkembangan proses projek..."
                              className="w-full rounded-lg border border-[#E7DFD3] bg-white px-2.5 py-1.5 text-xs text-[#1C1917] outline-none transition focus:border-[#C2410C] focus:ring-2 focus:ring-[#FED7AA] disabled:bg-[#FAF7F2] disabled:text-[#57534E]"
                            />
                          </td>
                        </tr>
                      );
                    })}
                  </tbody>
                </table>
              </div>

              {/* Sticky Save Footer */}
              {canEdit && (
                <div className="flex flex-col gap-2 border-t border-[#E7DFD3] bg-[#FAF7F2] px-4 py-3 sm:flex-row sm:items-center sm:justify-between sm:px-5">
                  <div className="flex items-center gap-2 text-xs text-[#57534E]">
                    {dirtyStudentIds.length > 0 ? (
                      <>
                        <span className="inline-block size-2 rounded-full bg-[#C2410C]" />
                        <span>
                          <strong className="font-mono text-[#1C1917] tabular-nums">{dirtyStudentIds.length}</strong>{" "}
                          siswa memiliki perubahan belum disimpan.
                        </span>
                      </>
                    ) : (
                      <>
                        <CheckCircle2 className="size-4 text-[#15803D]" />
                        <span>Semua penilaian P5 tersinkronisasi dengan server.</span>
                      </>
                    )}
                  </div>
                  <button
                    type="button"
                    disabled={saveAssessmentsMutation.isPending || dirtyStudentIds.length === 0}
                    onClick={() => saveAssessmentsMutation.mutate(dirtyStudentIds)}
                    className="inline-flex min-h-10 items-center justify-center gap-2 rounded-xl bg-[#C2410C] px-4 py-2 text-xs font-semibold text-white shadow-xs transition hover:bg-[#9A3412] disabled:cursor-not-allowed disabled:opacity-50"
                  >
                    {saveAssessmentsMutation.isPending ? (
                      <Loader2 className="size-4 animate-spin" />
                    ) : (
                      <Save className="size-4" />
                    )}
                    {saveAssessmentsMutation.isPending ? "Menyimpan..." : "Simpan Penilaian P5"}
                  </button>
                </div>
              )}
            </>
          )}
        </div>
      )}

      {/* Create / Edit P5 Project Modal */}
      <Modal
        open={modalOpen}
        title={editingProject ? "Ubah Projek P5" : "Tambah Projek P5 Baru"}
        onClose={() => {
          if (!saveProjectMutation.isPending) setModalOpen(false);
        }}
      >
        <form
          className="space-y-4"
          onSubmit={(e) => {
            e.preventDefault();
            setFormError(null);
            saveProjectMutation.mutate();
          }}
        >
          {formError && (
            <div role="alert" className="rounded-xl border border-rose-200 bg-rose-50 px-3.5 py-2.5 text-xs font-medium text-rose-700">
              {formError}
            </div>
          )}

          <div className="grid gap-4 sm:grid-cols-2">
            <FormField label="Tema Projek P5" required>
              <input
                list="p5-theme-presets"
                value={theme}
                onChange={(e) => setTheme(e.target.value)}
                placeholder="Contoh: Gaya Hidup Berkelanjutan"
                className="w-full rounded-xl border border-[#E7DFD3] bg-white px-3 py-2 text-sm text-[#1C1917] outline-none focus:border-[#C2410C] focus:ring-2 focus:ring-[#FED7AA]"
              />
            </FormField>
            <datalist id="p5-theme-presets">
              {P5_DEFAULT_THEMES.map((preset) => (
                <option key={preset} value={preset} />
              ))}
            </datalist>

            <FormField label="Judul Projek" required>
              <input
                value={title}
                onChange={(e) => setTitle(e.target.value)}
                placeholder="Contoh: Bank Sampah & Kompos Sekolah"
                className="w-full rounded-xl border border-[#E7DFD3] bg-white px-3 py-2 text-sm text-[#1C1917] outline-none focus:border-[#C2410C] focus:ring-2 focus:ring-[#FED7AA]"
              />
            </FormField>
          </div>

          <FormField label="Deskripsi Singkat Projek">
            <textarea
              rows={2}
              value={description}
              onChange={(e) => setDescription(e.target.value)}
              placeholder="Ringkasan kegiatan dan tujuan projek untuk ditampilkan pada rapor..."
              className="w-full rounded-xl border border-[#E7DFD3] bg-white px-3 py-2 text-sm text-[#1C1917] outline-none focus:border-[#C2410C] focus:ring-2 focus:ring-[#FED7AA]"
            />
          </FormField>

          <div className="space-y-2.5">
            <div className="flex items-center justify-between">
              <div>
                <h4 className="text-xs font-bold uppercase tracking-wider text-[#57534E]">
                  Dimensi &amp; Sub-Elemen Dinilai ({dimensions.length}/12)
                </h4>
              </div>
              <button
                type="button"
                disabled={dimensions.length >= 12}
                onClick={() => setDimensions((prev) => [...prev, makeEmptyDimension(prev.length)])}
                className="inline-flex items-center gap-1 rounded-lg border border-[#E7DFD3] bg-[#FAF7F2] px-2.5 py-1.5 text-xs font-semibold text-[#C2410C] transition hover:bg-[#FFF3EB] disabled:opacity-50"
              >
                <Plus className="size-3.5" /> Tambah Dimensi
              </button>
            </div>

            <datalist id="p5-dimension-presets">
              {P5_DEFAULT_DIMENSIONS.map((dim) => (
                <option key={dim} value={dim} />
              ))}
            </datalist>

            <div className="space-y-2">
              {dimensions.map((dim, idx) => (
                <div
                  key={idx}
                  className="grid gap-2 rounded-xl border border-[#E7DFD3] bg-[#FAF7F2] p-3 sm:grid-cols-[72px_1fr_1fr_36px]"
                >
                  <input
                    value={dim.code ?? ""}
                    onChange={(e) =>
                      setDimensions((prev) =>
                        prev.map((item, i) => (i === idx ? { ...item, code: e.target.value } : item)),
                      )
                    }
                    placeholder={`D${idx + 1}`}
                    aria-label={`Kode dimensi ${idx + 1}`}
                    className="rounded-lg border border-[#E7DFD3] bg-white px-2.5 py-1.5 font-mono text-xs font-semibold text-[#1C1917]"
                  />
                  <input
                    list="p5-dimension-presets"
                    value={dim.dimension}
                    onChange={(e) =>
                      setDimensions((prev) =>
                        prev.map((item, i) => (i === idx ? { ...item, dimension: e.target.value } : item)),
                      )
                    }
                    placeholder="Nama Dimensi (mis. Bergotong Royong)"
                    aria-label={`Dimensi ${idx + 1}`}
                    className="rounded-lg border border-[#E7DFD3] bg-white px-2.5 py-1.5 text-xs text-[#1C1917]"
                  />
                  <input
                    value={dim.sub_element ?? ""}
                    onChange={(e) =>
                      setDimensions((prev) =>
                        prev.map((item, i) => (i === idx ? { ...item, sub_element: e.target.value } : item)),
                      )
                    }
                    placeholder="Sub-elemen (opsional)"
                    aria-label={`Sub-elemen ${idx + 1}`}
                    className="rounded-lg border border-[#E7DFD3] bg-white px-2.5 py-1.5 text-xs text-[#1C1917]"
                  />
                  <button
                    type="button"
                    disabled={dimensions.length <= 1}
                    title="Hapus dimensi"
                    onClick={() => setDimensions((prev) => prev.filter((_, i) => i !== idx))}
                    className="inline-flex h-8 w-8 items-center justify-center rounded-lg border border-rose-200 bg-white text-rose-600 transition hover:bg-rose-50 disabled:opacity-40"
                  >
                    <Trash2 className="size-3.5" />
                  </button>
                </div>
              ))}
            </div>
          </div>

          <div className="modal-footer flex justify-end gap-2">
            <button
              type="button"
              disabled={saveProjectMutation.isPending}
              onClick={() => setModalOpen(false)}
              className="min-h-10 rounded-xl border border-[#E7DFD3] px-4 py-2 text-xs font-semibold text-[#57534E] transition hover:bg-[#FAF7F2]"
            >
              Batal
            </button>
            <button
              type="submit"
              disabled={saveProjectMutation.isPending}
              className="inline-flex min-h-10 items-center gap-2 rounded-xl bg-[#C2410C] px-4 py-2 text-xs font-semibold text-white shadow-xs transition hover:bg-[#9A3412] disabled:opacity-50"
            >
              {saveProjectMutation.isPending && <Loader2 className="size-4 animate-spin" />}
              {editingProject ? "Simpan Perubahan" : "Buat Projek P5"}
            </button>
          </div>
        </form>
      </Modal>

      {/* Delete Project Confirmation Modal */}
      <Modal
        open={Boolean(deleteTarget)}
        title="Hapus Projek P5"
        onClose={() => {
          if (!deleteProjectMutation.isPending) setDeleteTarget(null);
        }}
      >
        {deleteTarget && (
          <div className="space-y-4">
            <p className="text-sm text-[#57534E]">
              Yakin ingin menghapus projek <strong className="text-[#1C1917]">{deleteTarget.title}</strong>? Seluruh penilaian siswa pada projek ini tidak lagi masuk ke draf rapor.
            </p>
            <div className="flex justify-end gap-2">
              <button
                type="button"
                disabled={deleteProjectMutation.isPending}
                onClick={() => setDeleteTarget(null)}
                className="min-h-10 rounded-xl border border-[#E7DFD3] px-4 py-2 text-xs font-semibold text-[#57534E] hover:bg-[#FAF7F2]"
              >
                Batal
              </button>
              <button
                type="button"
                disabled={deleteProjectMutation.isPending}
                onClick={() => deleteProjectMutation.mutate(deleteTarget.id)}
                className="inline-flex min-h-10 items-center gap-2 rounded-xl bg-[#BE123C] px-4 py-2 text-xs font-semibold text-white hover:bg-[#9F1239] disabled:opacity-50"
              >
                {deleteProjectMutation.isPending && <Loader2 className="size-4 animate-spin" />}
                Ya, Hapus Projek
              </button>
            </div>
          </div>
        )}
      </Modal>
    </div>
  );
}
