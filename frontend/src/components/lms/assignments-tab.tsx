"use client";

import { useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  AlertTriangle,
  CheckCircle2,
  ClipboardCheck,
  Clock,
  Edit3,
  Eye,
  FileText,
  Loader2,
  Paperclip,
  Plus,
  RotateCcw,
  Send,
  Trash2,
  Upload,
  X,
} from "lucide-react";
import { api } from "@/lib/api/client";
import { auth } from "@/lib/auth";
import {
  formatDueCountdown,
  formatFileSize,
  formatIndoDateTime,
  fromLocalDateTimeInputValue,
  getApiErrorMessage,
  parseRubricItems,
  toLocalDateTimeInputValue,
  uploadMediaFile,
  validateLmsUploadFile,
} from "@/lib/lms-helpers";
import type { ListResponse } from "@/types/api";
import type { SubjectItem } from "@/types/subject";
import type {
  LMSAssignment,
  LMSAssignmentCategory,
  LMSAssignmentDetailResponse,
  LMSAssignmentStatus,
  LMSGradingQueueItem,
  LMSModule,
  LMSRubricItem,
  LMSSubmissionAttachment,
} from "@/types/lms";
import { buildLearningObjectiveCatalog } from "@/components/gradebook/gradebook-math";
import { RichTextEditor } from "@/components/ui/rich-text-editor";
import { useToast } from "@/components/ui/toast-provider";
import { AuthenticatedMediaPreview, SafeHtml } from "./safe-html";

type AssignmentsTabProps = {
  taId: string;
  subjectId?: string | null;
  modules: LMSModule[];
  canManage: boolean;
  isStaffRead: boolean;
  isSiswa: boolean;
  isOrangTua?: boolean;
  schoolId?: string | null;
  isSuperAdmin: boolean;
};

const SUBMISSION_STATUS_BADGE: Record<string, { label: string; style: string }> = {
  not_submitted: { label: "Belum Mengumpulkan", style: "border-slate-200 bg-slate-100 text-slate-600" },
  draft: { label: "Draf", style: "border-slate-200 bg-slate-50 text-slate-700" },
  submitted: { label: "Terkumpul", style: "border-sky-200 bg-sky-50 text-sky-800" },
  late: { label: "Terlambat", style: "border-amber-200 bg-amber-50 text-amber-900" },
  graded: { label: "Dinilai", style: "border-emerald-200 bg-emerald-50 text-emerald-800" },
  revision_requested: { label: "Perlu Revisi", style: "border-rose-200 bg-rose-50 text-rose-800" },
};

const ASSIGNMENT_STATUS_BADGE: Record<string, { label: string; style: string }> = {
  draft: { label: "Draf", style: "border-slate-200 bg-slate-100 text-slate-700" },
  published: { label: "Aktif", style: "border-emerald-200 bg-emerald-50 text-emerald-800" },
  closed: { label: "Ditutup", style: "border-rose-200 bg-rose-50 text-rose-800" },
};

const ASSIGNMENT_CATEGORY_BADGE: Record<LMSAssignmentCategory, { label: string; style: string }> = {
  formatif: { label: "Formatif", style: "border-sky-200 bg-sky-50 text-sky-800" },
  sumatif: { label: "Sumatif", style: "border-violet-200 bg-violet-50 text-violet-800" },
};

type UploadedSubmissionFile = {
  mediaId: string;
  name: string;
  sizeBytes?: number;
  mimeType?: string;
};

export function AssignmentsTab({
  taId,
  subjectId,
  modules,
  canManage,
  isStaffRead,
  isSiswa,
  isOrangTua = false,
  schoolId,
  isSuperAdmin,
}: AssignmentsTabProps) {
  const isParentReadOnly = isOrangTua || (!isStaffRead && !isSiswa);
  const queryClient = useQueryClient();
  const { showToast } = useToast();

  // Create / Edit assignment modal
  const [formOpen, setFormOpen] = useState(false);
  const [editing, setEditing] = useState<LMSAssignment | null>(null);
  const [title, setTitle] = useState("");
  const [moduleId, setModuleId] = useState("");
  const [assessmentCategory, setAssessmentCategory] = useState<LMSAssignmentCategory>("formatif");
  const [learningObjectiveId, setLearningObjectiveId] = useState("");
  const [instructions, setInstructions] = useState("");
  const [maxScore, setMaxScore] = useState(100);
  const [dueAt, setDueAt] = useState("");
  const [allowLate, setAllowLate] = useState(false);
  const [status, setStatus] = useState<LMSAssignmentStatus>("published");
  const [rubric, setRubric] = useState<Array<{ criterion: string; max_points: number }>>([]);

  // Student submission modal
  const [studentAsgnId, setStudentAsgnId] = useState<string | null>(null);
  const [answerText, setAnswerText] = useState("");
  const [uploadedFiles, setUploadedFiles] = useState<UploadedSubmissionFile[]>([]);
  const [uploadProgress, setUploadProgress] = useState<number | null>(null);

  // Teacher slide-over grading drawer
  const [gradingAsgn, setGradingAsgn] = useState<LMSAssignment | null>(null);
  const [queueFilter, setQueueFilter] = useState<string>("all");
  const [selectedStudentId, setSelectedStudentId] = useState<string | null>(null);
  const [gradeScore, setGradeScore] = useState<string>("");
  const [gradeFeedback, setGradeFeedback] = useState<string>("");
  const [rubricInputs, setRubricInputs] = useState<Record<number, number>>({});

  const assignmentsQuery = useQuery({
    queryKey: ["lms-assignments", taId],
    queryFn: async () =>
      (await api.get<{ data: LMSAssignment[] }>(`/lms/classrooms/${taId}/assignments`)).data.data ??
      [],
  });

  const subjectsQuery = useQuery({
    queryKey: ["gradebook-subjects-catalog", schoolId ?? "", isSuperAdmin ? "sa" : "std"],
    enabled: isStaffRead,
    staleTime: 5 * 60 * 1000,
    queryFn: async () => {
      const qs = isSuperAdmin && schoolId ? `&school_id=${encodeURIComponent(schoolId)}` : "";
      return (await api.get<ListResponse<SubjectItem>>(`/subjects?offset=0&limit=500${qs}`)).data
        .data ?? [];
    },
  });

  const tpCatalog = useMemo(
    () => buildLearningObjectiveCatalog(subjectsQuery.data ?? [], subjectId),
    [subjectsQuery.data, subjectId],
  );

  const studentDetailQuery = useQuery({
    queryKey: ["lms-assignment-detail", studentAsgnId],
    enabled: Boolean(studentAsgnId),
    queryFn: async () =>
      (await api.get<LMSAssignmentDetailResponse>(`/lms/assignments/${studentAsgnId}`)).data,
  });

  const gradingQueueQuery = useQuery({
    queryKey: ["lms-assignment-submissions", gradingAsgn?.id],
    enabled: Boolean(gradingAsgn?.id && isStaffRead),
    queryFn: async () =>
      (
        await api.get<{ data: LMSGradingQueueItem[]; assignment: LMSAssignment }>(
          `/lms/assignments/${gradingAsgn!.id}/submissions`,
        )
      ).data,
  });

  const openStudentModal = async (asgn: LMSAssignment) => {
    setStudentAsgnId(asgn.id);
    setAnswerText("");
    setUploadedFiles([]);
    try {
      const res = (
        await api.get<LMSAssignmentDetailResponse>(`/lms/assignments/${asgn.id}`)
      ).data;
      if (res.my_submission) {
        setAnswerText(res.my_submission.submission.text_answer ?? "");
        setUploadedFiles(
          (res.my_submission.attachments ?? []).map((a: LMSSubmissionAttachment) => ({
            mediaId: a.media_object_id,
            name: a.original_name || "Lampiran",
            sizeBytes: a.size_bytes,
            mimeType: a.mime_type,
          })),
        );
      }
    } catch {
      // query handles error display
    }
  };

  const openCreateForm = () => {
    setEditing(null);
    setTitle("");
    setModuleId("");
    setAssessmentCategory("formatif");
    setLearningObjectiveId("");
    setInstructions("");
    setMaxScore(100);
    setDueAt("");
    setAllowLate(false);
    setStatus("published");
    setRubric([]);
    setFormOpen(true);
  };

  const openEditForm = (asgn: LMSAssignment) => {
    setEditing(asgn);
    setTitle(asgn.title);
    setModuleId(asgn.module_id ?? "");
    setAssessmentCategory(asgn.assessment_category === "sumatif" ? "sumatif" : "formatif");
    setLearningObjectiveId(asgn.learning_objective_id ?? "");
    setInstructions(asgn.instructions_html ?? "");
    setMaxScore(asgn.max_score || 100);
    setDueAt(toLocalDateTimeInputValue(asgn.due_at));
    setAllowLate(asgn.allow_late);
    setStatus((asgn.status as LMSAssignmentStatus) || "published");
    setRubric(
      parseRubricItems(asgn.rubric_json).map((r) => ({
        criterion: r.criterion,
        max_points: r.max_points ?? 0,
      })),
    );
    setFormOpen(true);
  };

  const rubricSum = useMemo(
    () => rubric.reduce((acc, r) => acc + (Number(r.max_points) || 0), 0),
    [rubric],
  );
  const rubricOverLimit = rubric.length > 0 && rubricSum > maxScore + 1e-6;

  const saveAssignmentMutation = useMutation({
    mutationFn: async () => {
      if (rubricOverLimit) {
        throw new Error(`Total poin rubrik (${rubricSum}) melebihi skor maksimal (${maxScore}).`);
      }
      const cleanRubric = rubric
        .filter((r) => r.criterion.trim() && Number(r.max_points) > 0)
        .map((r) => ({ criterion: r.criterion.trim(), max_points: Number(r.max_points) }));

      const payload = {
        module_id: moduleId || null,
        title: title.trim(),
        instructions_html: instructions,
        assessment_category: assessmentCategory,
        learning_objective_id: editing ? learningObjectiveId || "" : learningObjectiveId || null,
        max_score: Number(maxScore) || 100,
        due_at: dueAt ? fromLocalDateTimeInputValue(dueAt) : null,
        allow_late: allowLate,
        rubric_json: cleanRubric.length > 0 ? cleanRubric : null,
        status,
      };
      if (editing) {
        return (await api.put(`/lms/assignments/${editing.id}`, payload)).data;
      }
      return (await api.post(`/lms/classrooms/${taId}/assignments`, payload)).data;
    },
    onSuccess: () => {
      showToast(editing ? "Tugas diperbarui." : "Tugas berhasil dibuat.", "success");
      setFormOpen(false);
      void queryClient.invalidateQueries({ queryKey: ["lms-assignments", taId] });
    },
    onError: (err) => {
      showToast(getApiErrorMessage(err, "Gagal menyimpan tugas."), "error");
    },
  });

  const deleteAssignmentMutation = useMutation({
    mutationFn: async (id: string) => (await api.delete(`/lms/assignments/${id}`)).data,
    onSuccess: () => {
      showToast("Tugas dihapus.", "success");
      void queryClient.invalidateQueries({ queryKey: ["lms-assignments", taId] });
    },
    onError: (err) => {
      showToast(getApiErrorMessage(err, "Gagal menghapus tugas."), "error");
    },
  });

  const submitStudentMutation = useMutation({
    mutationFn: async (saveAsDraft: boolean) => {
      if (!studentAsgnId) throw new Error("Tugas tidak dipilih.");
      return (
        await api.post(`/lms/assignments/${studentAsgnId}/submissions`, {
          text_answer: answerText.trim(),
          media_object_ids: uploadedFiles.map((f) => f.mediaId),
          save_as_draft: saveAsDraft,
        })
      ).data;
    },
    onSuccess: (_data, saveAsDraft) => {
      showToast(
        saveAsDraft ? "Draf jawaban tersimpan." : "Tugas berhasil dikumpulkan.",
        "success",
      );
      void queryClient.invalidateQueries({ queryKey: ["lms-assignment-detail", studentAsgnId] });
      if (!saveAsDraft) setStudentAsgnId(null);
    },
    onError: (err) => {
      showToast(getApiErrorMessage(err, "Gagal mengumpulkan tugas."), "error");
    },
  });

  const gradeMutation = useMutation({
    mutationFn: async ({
      submissionId,
      targetStatus,
    }: {
      submissionId: string;
      targetStatus: "graded" | "revision_requested";
    }) => {
      const parsedScore = gradeScore.trim() === "" ? null : Number(gradeScore);
      if (targetStatus === "graded" && (parsedScore === null || Number.isNaN(parsedScore))) {
        throw new Error("Masukkan nilai angka terlebih dahulu.");
      }
      return (
        await api.put(`/lms/submissions/${submissionId}/grade`, {
          score: parsedScore,
          feedback: gradeFeedback.trim(),
          status: targetStatus,
        })
      ).data;
    },
    onSuccess: (_data, vars) => {
      showToast(
        vars.targetStatus === "revision_requested"
          ? "Permintaan revisi dikirim ke siswa."
          : "Nilai tugas tersimpan.",
        "success",
      );
      void queryClient.invalidateQueries({
        queryKey: ["lms-assignment-submissions", gradingAsgn?.id],
      });
    },
    onError: (err) => {
      showToast(getApiErrorMessage(err, "Gagal menyimpan penilaian."), "error");
    },
  });

  const handleUploadSubmissionFile = async (files: FileList | null) => {
    if (!files || files.length === 0) return;
    const remaining = 5 - uploadedFiles.length;
    if (remaining <= 0) {
      showToast("Maksimal 5 lampiran per pengumpulan tugas.", "warning");
      return;
    }
    const studentId = auth.getStudentId();
    const list = Array.from(files).slice(0, remaining);

    for (const file of list) {
      const err = validateLmsUploadFile(file);
      if (err) {
        showToast(err, "error");
        continue;
      }
      setUploadProgress(5);
      try {
        const res = await uploadMediaFile({
          file,
          scope: "assignment_submission",
          ownerEntityType: studentId ? "student" : undefined,
          ownerEntityId: studentId ?? undefined,
          onProgress: (pct) => setUploadProgress(pct),
        });
        setUploadedFiles((prev) => [
          ...prev,
          {
            mediaId: res.data.id,
            name: res.data.original_name || file.name,
            sizeBytes: res.data.size_bytes || file.size,
            mimeType: res.data.mime_type || file.type,
          },
        ]);
      } catch (uploadErr) {
        showToast(getApiErrorMessage(uploadErr, "Gagal mengunggah berkas tugas."), "error");
      } finally {
        setUploadProgress(null);
      }
    }
  };

  const handleSelectGradingItem = (item: LMSGradingQueueItem) => {
    setSelectedStudentId(item.student_id);
    setGradeScore(
      item.submission?.score !== undefined && item.submission?.score !== null
        ? String(item.submission.score)
        : "",
    );
    setGradeFeedback(item.submission?.feedback ?? "");
    setRubricInputs({});
  };

  const gradingQueue = useMemo(
    () => gradingQueueQuery.data?.data ?? [],
    [gradingQueueQuery.data?.data],
  );
  const filteredQueue = useMemo(() => {
    if (queueFilter === "all") return gradingQueue;
    return gradingQueue.filter((q) => q.status === queueFilter);
  }, [gradingQueue, queueFilter]);

  const activeGradingItem = useMemo(() => {
    if (!selectedStudentId) return filteredQueue[0] ?? null;
    return (
      filteredQueue.find((q) => q.student_id === selectedStudentId) ?? filteredQueue[0] ?? null
    );
  }, [filteredQueue, selectedStudentId]);

  const activeGradingRubric: LMSRubricItem[] = useMemo(
    () => parseRubricItems(gradingAsgn?.rubric_json),
    [gradingAsgn?.rubric_json],
  );

  const assignments = assignmentsQuery.data ?? [];

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="text-base font-bold text-slate-900">Tugas &amp; Penilaian</h2>
          <p className="text-xs text-slate-600">
            Kelola penugasan siswa, pengumpulan berkas, dan penilaian berbasis rubrik.
          </p>
        </div>
        {canManage && (
          <button
            type="button"
            onClick={openCreateForm}
            className="inline-flex min-h-10 items-center gap-2 rounded-xl bg-[#C2410C] px-4 py-2 text-xs font-semibold text-white hover:bg-[#9A3412]"
          >
            <Plus className="size-4" />
            Buat Tugas Baru
          </button>
        )}
      </div>

      {assignmentsQuery.isLoading ? (
        <div className="space-y-3">
          {[1, 2, 3].map((n) => (
            <div key={n} className="h-28 animate-pulse rounded-2xl border border-[#E7DFD3] bg-white" />
          ))}
        </div>
      ) : assignments.length === 0 ? (
        <div className="rounded-2xl border border-dashed border-slate-300 bg-white px-6 py-12 text-center">
          <div className="mx-auto mb-3 inline-flex size-12 items-center justify-center rounded-xl border border-slate-200 bg-slate-50 text-slate-500">
            <ClipboardCheck className="size-5" />
          </div>
          <p className="text-sm font-bold text-slate-800">Belum ada tugas di kelas ini</p>
          <p className="mt-1 text-xs text-slate-500">
            {canManage
              ? "Buat tugas pertama lengkap dengan tenggat dan rubrik penilaian."
              : "Tugas yang diterbitkan guru akan muncul di sini."}
          </p>
        </div>
      ) : (
        <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
          {assignments.map((asgn) => {
            const due = formatDueCountdown(asgn.due_at);
            const st = ASSIGNMENT_STATUS_BADGE[asgn.status] ?? ASSIGNMENT_STATUS_BADGE.draft;
            const catKey: LMSAssignmentCategory =
              asgn.assessment_category === "sumatif" ? "sumatif" : "formatif";
            const catBadge = ASSIGNMENT_CATEGORY_BADGE[catKey];
            const linkedTp = asgn.learning_objective_id
              ? tpCatalog.byId.get(asgn.learning_objective_id)
              : undefined;
            const rubricItems = parseRubricItems(asgn.rubric_json);
            return (
              <div
                key={asgn.id}
                className="flex flex-col justify-between rounded-2xl border border-[#E7DFD3] bg-white p-5 transition hover:border-slate-300"
              >
                <div>
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <div className="flex flex-wrap items-center gap-1.5">
                      <span
                        className={`inline-flex rounded-md border px-2 py-0.5 text-[11px] font-semibold ${st.style}`}
                      >
                        {st.label}
                      </span>
                      <span
                        className={`inline-flex rounded-md border px-2 py-0.5 text-[11px] font-semibold ${catBadge.style}`}
                      >
                        {catBadge.label}
                      </span>
                      <span className="inline-flex rounded-md border border-indigo-200 bg-indigo-50 px-2 py-0.5 text-[11px] font-semibold text-indigo-800 tabular-nums">
                        Skor Maks {asgn.max_score}
                      </span>
                      {asgn.allow_late && (
                        <span className="inline-flex rounded-md border border-slate-200 bg-slate-50 px-2 py-0.5 text-[11px] font-medium text-slate-600">
                          Boleh Terlambat
                        </span>
                      )}
                    </div>

                    {canManage && (
                      <div className="flex items-center gap-1">
                        <button
                          type="button"
                          onClick={() => openEditForm(asgn)}
                          title="Edit tugas"
                          className="inline-flex size-8 items-center justify-center rounded-lg border border-[#E7DFD3] bg-white text-slate-600 hover:bg-slate-50 hover:text-[#9A3412]"
                        >
                          <Edit3 className="size-3.5" />
                        </button>
                        <button
                          type="button"
                          onClick={() => {
                            if (window.confirm(`Hapus tugas "${asgn.title}"?`)) {
                              deleteAssignmentMutation.mutate(asgn.id);
                            }
                          }}
                          title="Hapus tugas"
                          className="inline-flex size-8 items-center justify-center rounded-lg border border-[#E7DFD3] bg-white text-slate-600 hover:border-rose-200 hover:bg-rose-50 hover:text-rose-700"
                        >
                          <Trash2 className="size-3.5" />
                        </button>
                      </div>
                    )}
                  </div>

                  <h3 className="mt-2.5 text-base font-bold text-slate-900">{asgn.title}</h3>

                  <div
                    className={`mt-2 inline-flex items-center gap-1.5 text-xs font-semibold tabular-nums ${
                      due.tone === "rose"
                        ? "text-rose-700"
                        : due.tone === "amber"
                          ? "text-amber-700"
                          : "text-slate-600"
                    }`}
                  >
                    <Clock className="size-3.5 shrink-0" />
                    <span>{due.label}</span>
                  </div>

                  {rubricItems.length > 0 && (
                    <p className="mt-2 text-xs text-slate-500 tabular-nums">
                      Rubrik penilaian: {rubricItems.length} kriteria
                    </p>
                  )}

                  {linkedTp && (
                    <p
                      className="mt-1.5 line-clamp-1 text-xs font-medium text-slate-600"
                      title={linkedTp.label}
                    >
                      <span className="font-semibold text-slate-700">TP:</span> {linkedTp.label}
                    </p>
                  )}
                </div>

                <div className="mt-4 flex flex-wrap items-center justify-end gap-2 border-t border-slate-100 pt-3.5">
                  {isStaffRead && (
                    <button
                      type="button"
                      onClick={() => {
                        setGradingAsgn(asgn);
                        setQueueFilter("all");
                        setSelectedStudentId(null);
                      }}
                      className="inline-flex min-h-9 items-center gap-1.5 rounded-xl bg-[#C2410C] px-3.5 py-2 text-xs font-semibold text-white transition hover:bg-[#9A3412]"
                    >
                      <ClipboardCheck className="size-3.5" />
                      Periksa &amp; Nilai
                    </button>
                  )}
                  {isSiswa && (
                    <button
                      type="button"
                      onClick={() => void openStudentModal(asgn)}
                      className="inline-flex min-h-9 items-center gap-1.5 rounded-xl bg-[#C2410C] px-3.5 py-2 text-xs font-semibold text-white transition hover:bg-[#9A3412]"
                    >
                      <Send className="size-3.5" />
                      Buka &amp; Kumpulkan
                    </button>
                  )}
                  {isParentReadOnly && (
                    <button
                      type="button"
                      onClick={() => void openStudentModal(asgn)}
                      className="inline-flex min-h-9 items-center gap-1.5 rounded-xl border border-slate-300 bg-white px-3.5 py-2 text-xs font-semibold text-slate-800 transition hover:bg-slate-50"
                    >
                      <Eye className="size-3.5 text-indigo-600" />
                      Lihat Detail
                    </button>
                  )}
                </div>
              </div>
            );
          })}
        </div>
      )}

      {/* Teacher Create/Edit Assignment Modal */}
      {formOpen && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/45 p-4 backdrop-blur-xs"
          role="dialog"
          aria-modal="true"
        >
          <div className="max-h-[90vh] w-full max-w-3xl overflow-y-auto rounded-2xl border border-[#E7DFD3] bg-white shadow-xl">
            <div className="sticky top-0 z-10 flex items-center justify-between border-b border-[#E7DFD3] bg-white px-5 py-4">
              <h3 className="text-base font-bold text-slate-900">
                {editing ? "Edit Tugas" : "Buat Tugas Baru"}
              </h3>
              <button
                type="button"
                onClick={() => setFormOpen(false)}
                className="inline-flex size-8 items-center justify-center rounded-lg text-slate-500 hover:bg-slate-100"
              >
                <X className="size-4" />
              </button>
            </div>
            <form
              onSubmit={(e) => {
                e.preventDefault();
                if (!title.trim()) {
                  showToast("Judul tugas wajib diisi.", "warning");
                  return;
                }
                if (rubricOverLimit) {
                  showToast("Jumlah poin rubrik tidak boleh melebihi skor maksimal.", "error");
                  return;
                }
                saveAssignmentMutation.mutate();
              }}
              className="space-y-4 p-5"
            >
              <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                <div className="sm:col-span-2">
                  <label className="mb-1.5 block text-xs font-semibold text-slate-700">
                    Judul Tugas
                  </label>
                  <input
                    type="text"
                    maxLength={255}
                    value={title}
                    onChange={(e) => setTitle(e.target.value)}
                    placeholder="Contoh: Latihan Soal Persamaan Linear Satu Variabel"
                    className="min-h-10 w-full rounded-xl border border-slate-300 px-3.5 py-2 text-sm"
                  />
                </div>

                <div>
                  <label className="mb-1.5 block text-xs font-semibold text-slate-700">
                    Modul Terkait (Opsional)
                  </label>
                  <select
                    value={moduleId}
                    onChange={(e) => setModuleId(e.target.value)}
                    className="min-h-10 w-full rounded-xl border border-slate-300 bg-white px-3 py-2 text-sm"
                  >
                    <option value="">— Tanpa Modul —</option>
                    {modules.map((m) => (
                      <option key={m.id} value={m.id}>
                        {m.title}
                      </option>
                    ))}
                  </select>
                </div>

                <div>
                  <label className="mb-1.5 block text-xs font-semibold text-slate-700">
                    Status Tugas
                  </label>
                  <select
                    value={status}
                    onChange={(e) => setStatus(e.target.value as LMSAssignmentStatus)}
                    className="min-h-10 w-full rounded-xl border border-slate-300 bg-white px-3 py-2 text-sm"
                  >
                    <option value="published">Aktif (Terbit ke Siswa)</option>
                    <option value="draft">Draf</option>
                    <option value="closed">Ditutup (Tidak Terima Kiriman)</option>
                  </select>
                </div>

                <div>
                  <label className="mb-1.5 block text-xs font-semibold text-slate-700">
                    Kategori Penilaian (Buku Nilai)
                  </label>
                  <select
                    value={assessmentCategory}
                    onChange={(e) =>
                      setAssessmentCategory(e.target.value as LMSAssignmentCategory)
                    }
                    className="min-h-10 w-full rounded-xl border border-slate-300 bg-white px-3 py-2 text-sm"
                  >
                    <option value="formatif">Formatif (Latihan / Tugas Harian)</option>
                    <option value="sumatif">Sumatif (Penilaian Lingkup Materi)</option>
                  </select>
                </div>

                <div>
                  <label className="mb-1.5 block text-xs font-semibold text-slate-700">
                    Tujuan Pembelajaran / TP (Opsional)
                  </label>
                  <select
                    value={learningObjectiveId}
                    onChange={(e) => setLearningObjectiveId(e.target.value)}
                    className="min-h-10 w-full rounded-xl border border-slate-300 bg-white px-3 py-2 text-sm"
                  >
                    <option value="">— Tanpa TP Khusus —</option>
                    {tpCatalog.options.map((tp) => (
                      <option key={tp.id} value={tp.id}>
                        {tp.label}
                      </option>
                    ))}
                  </select>
                </div>

                <div>
                  <label className="mb-1.5 block text-xs font-semibold text-slate-700">
                    Skor Maksimal
                  </label>
                  <input
                    type="number"
                    min={1}
                    max={1000}
                    value={maxScore}
                    onChange={(e) => setMaxScore(Number(e.target.value))}
                    className="min-h-10 w-full rounded-xl border border-slate-300 px-3.5 py-2 text-sm tabular-nums"
                  />
                </div>

                <div>
                  <label className="mb-1.5 block text-xs font-semibold text-slate-700">
                    Tenggat Pengumpulan (Opsional)
                  </label>
                  <input
                    type="datetime-local"
                    value={dueAt}
                    onChange={(e) => setDueAt(e.target.value)}
                    className="min-h-10 w-full rounded-xl border border-slate-300 px-3 py-2 text-sm tabular-nums"
                  />
                </div>
              </div>

              <label className="flex cursor-pointer items-center gap-2.5 text-xs font-semibold text-slate-700">
                <input
                  type="checkbox"
                  checked={allowLate}
                  onChange={(e) => setAllowLate(e.target.checked)}
                  className="size-4 accent-[#C2410C]"
                />
                Izinkan pengumpulan terlambat setelah tenggat (ditandai Terlambat)
              </label>

              <div>
                <label className="mb-1.5 block text-xs font-semibold text-slate-700">
                  Instruksi Pengerjaan
                </label>
                <RichTextEditor
                  value={instructions}
                  onChange={setInstructions}
                  variant="lms"
                  minHeightClass="min-h-[140px]"
                  onUploadImage={async (file) => {
                    const err = validateLmsUploadFile(file, { imagesOnly: true });
                    if (err) throw new Error(err);
                    const res = await uploadMediaFile({
                      file,
                      scope: "lms_material",
                      schoolId: isSuperAdmin ? schoolId : null,
                    });
                    return res.stream_url;
                  }}
                />
              </div>

              {/* Rubric Builder */}
              <div className="rounded-xl border border-slate-200 bg-slate-50/70 p-4">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div>
                    <p className="text-xs font-bold text-slate-900">Rubrik Penilaian (Opsional)</p>
                    <p className="text-[11px] text-slate-500 tabular-nums">
                      Total poin rubrik: {rubricSum} / {maxScore}
                    </p>
                  </div>
                  <button
                    type="button"
                    onClick={() => setRubric((prev) => [...prev, { criterion: "", max_points: 25 }])}
                    className="inline-flex items-center gap-1 rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs font-semibold text-slate-700 hover:bg-slate-50"
                  >
                    <Plus className="size-3.5" />
                    Tambah Kriteria
                  </button>
                </div>

                {rubricOverLimit && (
                  <p className="mt-2 flex items-center gap-1.5 text-xs font-semibold text-rose-700">
                    <AlertTriangle className="size-3.5" />
                    Total poin rubrik ({rubricSum}) melebihi skor maksimal ({maxScore}).
                  </p>
                )}

                {rubric.length > 0 && (
                  <div className="mt-3 space-y-2">
                    {rubric.map((row, idx) => (
                      <div key={idx} className="flex items-center gap-2">
                        <input
                          type="text"
                          value={row.criterion}
                          onChange={(e) =>
                            setRubric((prev) =>
                              prev.map((item, i) =>
                                i === idx ? { ...item, criterion: e.target.value } : item,
                              ),
                            )
                          }
                          placeholder={`Kriteria ${idx + 1} (mis. Ketepatan langkah)`}
                          className="min-h-9 flex-1 rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-xs"
                        />
                        <input
                          type="number"
                          min={1}
                          max={maxScore}
                          value={row.max_points}
                          onChange={(e) =>
                            setRubric((prev) =>
                              prev.map((item, i) =>
                                i === idx ? { ...item, max_points: Number(e.target.value) } : item,
                              ),
                            )
                          }
                          className="min-h-9 w-24 rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-right text-xs tabular-nums"
                        />
                        <button
                          type="button"
                          onClick={() => setRubric((prev) => prev.filter((_, i) => i !== idx))}
                          className="inline-flex size-9 items-center justify-center rounded-lg border border-[#E7DFD3] bg-white text-slate-500 hover:text-rose-700"
                        >
                          <Trash2 className="size-3.5" />
                        </button>
                      </div>
                    ))}
                  </div>
                )}
              </div>

              <div className="flex justify-end gap-2 border-t border-slate-100 pt-4">
                <button
                  type="button"
                  onClick={() => setFormOpen(false)}
                  className="min-h-10 rounded-xl border border-slate-200 px-4 py-2 text-xs font-semibold text-slate-700"
                >
                  Batal
                </button>
                <button
                  type="submit"
                  disabled={saveAssignmentMutation.isPending || rubricOverLimit}
                  className="inline-flex min-h-10 items-center gap-2 rounded-xl bg-[#C2410C] px-4 py-2 text-xs font-semibold text-white hover:bg-[#9A3412] disabled:opacity-60"
                >
                  {saveAssignmentMutation.isPending && <Loader2 className="size-3.5 animate-spin" />}
                  Simpan Tugas
                </button>
              </div>
            </form>
          </div>
        </div>
      )}

      {/* Student Assignment Submission Modal */}
      {studentAsgnId && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/45 p-4 backdrop-blur-xs"
          role="dialog"
          aria-modal="true"
        >
          <div className="max-h-[90vh] w-full max-w-2xl overflow-y-auto rounded-2xl border border-[#E7DFD3] bg-white shadow-xl">
            <div className="sticky top-0 z-10 flex items-center justify-between border-b border-[#E7DFD3] bg-white px-5 py-4">
              <div className="min-w-0">
                <h3 className="truncate text-base font-bold text-slate-900">
                  {studentDetailQuery.data?.data.title ?? "Detail Tugas"}
                </h3>
                {studentDetailQuery.data?.data.due_at && (
                  <p className="text-xs text-slate-500 tabular-nums">
                    Tenggat: {formatIndoDateTime(studentDetailQuery.data.data.due_at)}
                  </p>
                )}
              </div>
              <button
                type="button"
                onClick={() => setStudentAsgnId(null)}
                className="inline-flex size-8 items-center justify-center rounded-lg text-slate-500 hover:bg-slate-100"
              >
                <X className="size-4" />
              </button>
            </div>

            {studentDetailQuery.isLoading ? (
              <div className="flex items-center justify-center py-12 text-xs text-slate-500">
                <Loader2 className="mr-2 size-4 animate-spin text-[#C2410C]" />
                Memuat detail tugas...
              </div>
            ) : studentDetailQuery.data ? (
              (() => {
                const asgn = studentDetailQuery.data.data;
                const mySub = studentDetailQuery.data.my_submission?.submission;
                const childSubmissions = studentDetailQuery.data.child_submissions ?? [];
                const rubricItems = parseRubricItems(asgn.rubric_json);
                const asgnStatusBadge =
                  ASSIGNMENT_STATUS_BADGE[asgn.status] ?? ASSIGNMENT_STATUS_BADGE.published;
                const isGraded = mySub?.status === "graded";
                const isClosed = asgn.status === "closed";
                const isRevision = mySub?.status === "revision_requested";
                const lockedSubmission = isParentReadOnly || isGraded || isClosed;
                const stBadge =
                  SUBMISSION_STATUS_BADGE[mySub?.status ?? "not_submitted"] ??
                  SUBMISSION_STATUS_BADGE.not_submitted;

                return (
                  <div className="space-y-4 p-5">
                    <div className="flex flex-wrap items-center gap-2">
                      {isParentReadOnly ? (
                        <>
                          <span
                            className={`inline-flex rounded-md border px-2 py-0.5 text-xs font-semibold ${asgnStatusBadge.style}`}
                          >
                            {asgnStatusBadge.label}
                          </span>
                          <span className="inline-flex rounded-md border border-indigo-200 bg-indigo-50 px-2 py-0.5 text-xs font-semibold text-indigo-800 tabular-nums">
                            Skor Maks {asgn.max_score}
                          </span>
                          {asgn.allow_late && (
                            <span className="inline-flex rounded-md border border-slate-200 bg-slate-50 px-2 py-0.5 text-xs font-medium text-slate-600">
                              Boleh Terlambat
                            </span>
                          )}
                        </>
                      ) : (
                        <>
                          <span
                            className={`inline-flex rounded-md border px-2 py-0.5 text-xs font-semibold ${stBadge.style}`}
                          >
                            {stBadge.label}
                          </span>
                          {mySub?.score !== undefined && mySub?.score !== null && (
                            <span className="inline-flex rounded-md border border-emerald-200 bg-emerald-50 px-2 py-0.5 text-xs font-bold text-emerald-900 tabular-nums">
                              Nilai: {mySub.score} / {asgn.max_score}
                            </span>
                          )}
                        </>
                      )}
                    </div>

                    {!isParentReadOnly && isRevision && (
                      <div className="rounded-xl border border-rose-200 bg-rose-50 px-4 py-3 text-xs text-rose-900">
                        <p className="font-bold">Guru meminta revisi pada jawaban Anda</p>
                        {mySub?.feedback && <p className="mt-1">{mySub.feedback}</p>}
                      </div>
                    )}

                    {!isParentReadOnly && isGraded && mySub?.feedback && (
                      <div className="rounded-xl border border-emerald-200 bg-emerald-50 px-4 py-3 text-xs text-emerald-950">
                        <p className="font-bold">Umpan Balik Guru</p>
                        <p className="mt-1">{mySub.feedback}</p>
                      </div>
                    )}

                    {asgn.instructions_html ? (
                      <div className="rounded-xl border border-slate-200 bg-slate-50/70 p-4">
                        <p className="mb-2 text-xs font-bold text-slate-700">Instruksi Tugas</p>
                        <SafeHtml html={asgn.instructions_html} />
                      </div>
                    ) : isParentReadOnly ? (
                      <div className="rounded-xl border border-slate-200 bg-slate-50/70 p-4 text-xs text-slate-500">
                        Tidak ada instruksi tertulis tambahan dari guru.
                      </div>
                    ) : null}

                    {rubricItems.length > 0 && (
                      <div className="rounded-xl border border-[#E7DFD3] bg-white p-4">
                        <p className="mb-2 text-xs font-bold text-slate-700">
                          Rubrik Penilaian ({rubricItems.length} kriteria)
                        </p>
                        <ul className="divide-y divide-slate-100 text-xs">
                          {rubricItems.map((item, idx) => (
                            <li
                              key={idx}
                              className="flex items-center justify-between gap-3 py-1.5"
                            >
                              <span className="text-slate-700">{item.criterion}</span>
                              <span className="shrink-0 font-semibold text-indigo-800 tabular-nums">
                                Maks {item.max_points ?? item.points ?? 0} poin
                              </span>
                            </li>
                          ))}
                        </ul>
                      </div>
                    )}

                    {isParentReadOnly ? (
                      <div className="space-y-3">
                        {childSubmissions.length > 0 ? (
                          childSubmissions.map((entry) => {
                            const sub = entry.submission;
                            const badge =
                              SUBMISSION_STATUS_BADGE[sub?.status ?? "not_submitted"] ??
                              SUBMISSION_STATUS_BADGE.not_submitted;
                            return (
                              <div
                                key={entry.student_id}
                                className="space-y-2.5 rounded-xl border border-slate-200 bg-slate-50/70 p-4"
                              >
                                <div className="flex flex-wrap items-center justify-between gap-2">
                                  <span className="text-xs font-bold text-slate-900">
                                    {entry.student_name || "Status Pengumpulan Anak"}
                                  </span>
                                  <div className="flex items-center gap-2">
                                    <span
                                      className={`inline-flex rounded-md border px-2 py-0.5 text-[11px] font-semibold ${badge.style}`}
                                    >
                                      {badge.label}
                                    </span>
                                    {sub?.score !== undefined && sub?.score !== null && (
                                      <span className="inline-flex rounded-md border border-emerald-200 bg-emerald-50 px-2 py-0.5 text-[11px] font-bold text-emerald-900 tabular-nums">
                                        Nilai: {sub.score} / {asgn.max_score}
                                      </span>
                                    )}
                                  </div>
                                </div>
                                {sub?.feedback && (
                                  <p className="text-xs text-slate-700">
                                    <span className="font-semibold">Umpan balik:</span>{" "}
                                    {sub.feedback}
                                  </p>
                                )}
                                {entry.attachments.length > 0 && (
                                  <div className="space-y-2 pt-1">
                                    {entry.attachments.map((att) => (
                                      <AuthenticatedMediaPreview
                                        key={att.id}
                                        mediaId={att.media_object_id}
                                        mimeType={att.mime_type}
                                        fileName={att.original_name}
                                      />
                                    ))}
                                  </div>
                                )}
                              </div>
                            );
                          })
                        ) : mySub ? (
                          <div className="space-y-2 rounded-xl border border-slate-200 bg-slate-50/70 p-4">
                            <div className="flex flex-wrap items-center justify-between gap-2">
                              <span className="text-xs font-bold text-slate-900">
                                Status Pengumpulan Anak
                              </span>
                              <div className="flex items-center gap-2">
                                <span
                                  className={`inline-flex rounded-md border px-2 py-0.5 text-[11px] font-semibold ${stBadge.style}`}
                                >
                                  {stBadge.label}
                                </span>
                                {mySub.score !== undefined && mySub.score !== null && (
                                  <span className="inline-flex rounded-md border border-emerald-200 bg-emerald-50 px-2 py-0.5 text-[11px] font-bold text-emerald-900 tabular-nums">
                                    Nilai: {mySub.score} / {asgn.max_score}
                                  </span>
                                )}
                              </div>
                            </div>
                            {mySub.feedback && (
                              <p className="text-xs text-slate-700">
                                <span className="font-semibold">Umpan balik:</span> {mySub.feedback}
                              </p>
                            )}
                          </div>
                        ) : (
                          <div className="rounded-xl border border-slate-200 bg-slate-50 px-4 py-3 text-xs text-slate-600">
                            Tampilan baca-saja untuk Orang Tua. Pengumpulan jawaban dilakukan
                            melalui akun siswa atau sesi token siswa.
                          </div>
                        )}
                      </div>
                    ) : (
                      <>
                        <div>
                          <label className="mb-1.5 block text-xs font-semibold text-slate-700">
                            Jawaban Teks
                          </label>
                          <textarea
                            rows={5}
                            disabled={lockedSubmission}
                            value={answerText}
                            onChange={(e) => setAnswerText(e.target.value)}
                            placeholder="Tulis jawaban Anda di sini atau unggah foto/PDF hasil pekerjaan di bawah..."
                            className="w-full rounded-xl border border-slate-300 px-3.5 py-2.5 text-sm disabled:bg-slate-50"
                          />
                        </div>

                        <div className="rounded-xl border border-slate-200 bg-slate-50 p-4">
                          <div className="flex flex-wrap items-center justify-between gap-2">
                            <div>
                              <p className="text-xs font-bold text-slate-800">
                                Lampiran Berkas ({uploadedFiles.length}/5)
                              </p>
                              <p className="text-[11px] text-slate-500">
                                JPG, PNG, WEBP (maks 5 MB) · PDF, DOCX (maks 10 MB)
                              </p>
                            </div>
                            {!lockedSubmission && uploadedFiles.length < 5 && (
                              <label className="inline-flex cursor-pointer items-center gap-1.5 rounded-lg border border-emerald-200 bg-white px-3 py-1.5 text-xs font-semibold text-emerald-800 hover:bg-[#FFF3EB]">
                                <Upload className="size-3.5" />
                                Unggah Berkas
                                <input
                                  type="file"
                                  multiple
                                  accept=".jpg,.jpeg,.png,.webp,.pdf,.docx"
                                  disabled={uploadProgress !== null}
                                  onChange={(e) => {
                                    void handleUploadSubmissionFile(e.target.files);
                                    e.target.value = "";
                                  }}
                                  className="hidden"
                                />
                              </label>
                            )}
                          </div>

                          {uploadProgress !== null && (
                            <div className="mt-3">
                              <div className="h-2 overflow-hidden rounded-full bg-slate-200">
                                <div
                                  className="h-full bg-[#C2410C] transition-all"
                                  style={{ width: `${uploadProgress}%` }}
                                />
                              </div>
                              <p className="mt-1 text-[11px] font-semibold text-slate-600 tabular-nums">
                                Mengunggah... {uploadProgress}%
                              </p>
                            </div>
                          )}

                          {uploadedFiles.length > 0 && (
                            <ul className="mt-3 space-y-1.5">
                              {uploadedFiles.map((f) => (
                                <li
                                  key={f.mediaId}
                                  className="flex items-center justify-between gap-2 rounded-lg border border-[#E7DFD3] bg-white px-3 py-2 text-xs"
                                >
                                  <div className="flex min-w-0 items-center gap-2">
                                    <Paperclip className="size-3.5 shrink-0 text-emerald-700" />
                                    <span className="truncate font-medium text-slate-800">
                                      {f.name}
                                    </span>
                                    {f.sizeBytes ? (
                                      <span className="shrink-0 text-[11px] text-slate-500 tabular-nums">
                                        ({formatFileSize(f.sizeBytes)})
                                      </span>
                                    ) : null}
                                  </div>
                                  {!lockedSubmission && (
                                    <button
                                      type="button"
                                      onClick={() =>
                                        setUploadedFiles((prev) =>
                                          prev.filter((item) => item.mediaId !== f.mediaId),
                                        )
                                      }
                                      className="text-slate-400 hover:text-rose-700"
                                      aria-label="Hapus lampiran"
                                    >
                                      <X className="size-4" />
                                    </button>
                                  )}
                                </li>
                              ))}
                            </ul>
                          )}
                        </div>

                        {!lockedSubmission && (
                          <div className="flex flex-wrap justify-end gap-2 border-t border-slate-100 pt-4">
                            <button
                              type="button"
                              disabled={submitStudentMutation.isPending || uploadProgress !== null}
                              onClick={() => submitStudentMutation.mutate(true)}
                              className="min-h-10 rounded-xl border border-slate-300 bg-white px-4 py-2 text-xs font-semibold text-slate-700 hover:bg-slate-50 disabled:opacity-60"
                            >
                              Simpan Draf
                            </button>
                            <button
                              type="button"
                              disabled={submitStudentMutation.isPending || uploadProgress !== null}
                              onClick={() => submitStudentMutation.mutate(false)}
                              className="inline-flex min-h-10 items-center gap-1.5 rounded-xl bg-[#C2410C] px-4 py-2 text-xs font-semibold text-white hover:bg-[#9A3412] disabled:opacity-60"
                            >
                              {submitStudentMutation.isPending && (
                                <Loader2 className="size-3.5 animate-spin" />
                              )}
                              <Send className="size-3.5" />
                              Kumpulkan Tugas
                            </button>
                          </div>
                        )}
                      </>
                    )}
                  </div>
                );
              })()
            ) : null}
          </div>
        </div>
      )}

      {/* Teacher Slide-Over Grading Drawer */}
      {gradingAsgn && (
        <div
          className="fixed inset-0 z-50 flex justify-end bg-slate-900/45 backdrop-blur-xs"
          role="dialog"
          aria-modal="true"
        >
          <div className="flex h-full w-full max-w-5xl flex-col bg-white shadow-2xl">
            {/* Drawer Header */}
            <div className="flex items-center justify-between border-b border-slate-200 px-5 py-4">
              <div className="min-w-0">
                <h3 className="truncate text-base font-bold text-slate-900">
                  Penilaian Tugas: {gradingAsgn.title}
                </h3>
                <p className="text-xs text-slate-500 tabular-nums">
                  Skor maks {gradingAsgn.max_score} · {gradingQueue.length} siswa terdaftar
                </p>
              </div>
              <button
                type="button"
                onClick={() => setGradingAsgn(null)}
                className="inline-flex size-9 items-center justify-center rounded-xl border border-slate-200 text-slate-600 hover:bg-slate-50"
                aria-label="Tutup panel penilaian"
              >
                <X className="size-4" />
              </button>
            </div>

            {/* Split Pane: Student Queue + Grading Area */}
            <div className="grid min-h-0 flex-1 grid-cols-1 md:grid-cols-12">
              {/* Left: Student Queue */}
              <div className="flex min-h-0 flex-col border-b border-slate-200 md:col-span-4 md:border-r md:border-b-0">
                <div className="border-b border-slate-100 p-3">
                  <select
                    aria-label="Filter status pengumpulan"
                    value={queueFilter}
                    onChange={(e) => setQueueFilter(e.target.value)}
                    className="min-h-9 w-full rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs font-semibold text-slate-700"
                  >
                    <option value="all">Semua Status ({gradingQueue.length})</option>
                    <option value="submitted">Terkumpul</option>
                    <option value="late">Terlambat</option>
                    <option value="graded">Sudah Dinilai</option>
                    <option value="revision_requested">Perlu Revisi</option>
                    <option value="not_submitted">Belum Mengumpulkan</option>
                  </select>
                </div>

                <div className="flex-1 overflow-y-auto divide-y divide-slate-100">
                  {gradingQueueQuery.isLoading ? (
                    <div className="flex items-center justify-center py-10 text-xs text-slate-500">
                      <Loader2 className="mr-2 size-4 animate-spin text-[#C2410C]" />
                      Memuat antrean...
                    </div>
                  ) : filteredQueue.length === 0 ? (
                    <p className="py-10 text-center text-xs text-slate-500">
                      Tidak ada siswa dengan status ini.
                    </p>
                  ) : (
                    filteredQueue.map((item) => {
                      const active = activeGradingItem?.student_id === item.student_id;
                      const badge =
                        SUBMISSION_STATUS_BADGE[item.status] ??
                        SUBMISSION_STATUS_BADGE.not_submitted;
                      return (
                        <button
                          key={item.student_id}
                          type="button"
                          onClick={() => handleSelectGradingItem(item)}
                          className={`flex w-full items-center justify-between gap-2 px-4 py-3 text-left transition ${
                            active ? "bg-emerald-50/70" : "hover:bg-slate-50"
                          }`}
                        >
                          <div className="min-w-0">
                            <p className="truncate text-xs font-bold text-slate-900">
                              {item.student_name}
                            </p>
                            <span
                              className={`mt-1 inline-flex rounded border px-1.5 py-0.5 text-[10px] font-semibold ${badge.style}`}
                            >
                              {badge.label}
                            </span>
                          </div>
                          {item.submission?.score !== undefined &&
                            item.submission?.score !== null && (
                              <span className="shrink-0 text-sm font-bold text-emerald-800 tabular-nums">
                                {item.submission.score}
                              </span>
                            )}
                        </button>
                      );
                    })
                  )}
                </div>
              </div>

              {/* Right: Submission Detail & Grading Form */}
              <div className="min-h-0 overflow-y-auto p-5 md:col-span-8">
                {!activeGradingItem ? (
                  <div className="flex h-full items-center justify-center text-xs text-slate-500">
                    Pilih siswa di sebelah kiri untuk melihat kiriman tugas.
                  </div>
                ) : !activeGradingItem.submission ? (
                  <div className="rounded-2xl border border-dashed border-slate-300 bg-slate-50 px-6 py-12 text-center">
                    <FileText className="mx-auto mb-2 size-6 text-slate-400" />
                    <p className="text-sm font-bold text-slate-800">
                      {activeGradingItem.student_name} belum mengumpulkan tugas
                    </p>
                    <p className="mt-1 text-xs text-slate-500">
                      Pengumpulan akan otomatis muncul setelah siswa mengirim jawaban.
                    </p>
                  </div>
                ) : (
                  <div className="space-y-5">
                    <div className="flex flex-wrap items-center justify-between gap-2 border-b border-slate-100 pb-3">
                      <div>
                        <h4 className="text-base font-bold text-slate-900">
                          {activeGradingItem.student_name}
                        </h4>
                        <p className="text-xs text-slate-500 tabular-nums">
                          {activeGradingItem.nis ? `NIS ${activeGradingItem.nis} · ` : ""}
                          Dikumpulkan:{" "}
                          {formatIndoDateTime(activeGradingItem.submission.submitted_at)}
                        </p>
                      </div>
                      <span
                        className={`inline-flex rounded-md border px-2 py-0.5 text-xs font-semibold ${
                          (
                            SUBMISSION_STATUS_BADGE[activeGradingItem.status] ??
                            SUBMISSION_STATUS_BADGE.submitted
                          ).style
                        }`}
                      >
                        {
                          (
                            SUBMISSION_STATUS_BADGE[activeGradingItem.status] ??
                            SUBMISSION_STATUS_BADGE.submitted
                          ).label
                        }
                      </span>
                    </div>

                    {/* Student Answer */}
                    <div>
                      <p className="mb-1.5 text-xs font-bold uppercase tracking-wider text-slate-500">
                        Jawaban Siswa
                      </p>
                      {activeGradingItem.submission.text_answer ? (
                        <div className="rounded-xl border border-slate-200 bg-slate-50/70 p-4">
                          <SafeHtml html={activeGradingItem.submission.text_answer} />
                        </div>
                      ) : (
                        <p className="text-xs italic text-slate-500">Tidak ada jawaban teks.</p>
                      )}
                    </div>

                    {/* Attachments Preview */}
                    {activeGradingItem.attachments.length > 0 && (
                      <div className="space-y-2.5">
                        <p className="text-xs font-bold uppercase tracking-wider text-slate-500">
                          Lampiran ({activeGradingItem.attachments.length})
                        </p>
                        {activeGradingItem.attachments.map((att) => (
                          <AuthenticatedMediaPreview
                            key={att.id}
                            mediaId={att.media_object_id}
                            mimeType={att.mime_type}
                            fileName={att.original_name}
                          />
                        ))}
                      </div>
                    )}

                    {/* Grading Controls */}
                    {canManage && (
                      <div className="space-y-4 rounded-2xl border border-slate-200 bg-slate-50/70 p-4">
                        <h5 className="text-xs font-bold uppercase tracking-wider text-slate-700">
                          Form Penilaian
                        </h5>

                        {activeGradingRubric.length > 0 && (
                          <div className="space-y-2 rounded-xl border border-[#E7DFD3] bg-white p-3">
                            <p className="text-xs font-semibold text-slate-700">
                              Bantu Hitung via Rubrik
                            </p>
                            {activeGradingRubric.map((r, idx) => {
                              const maxP = r.max_points ?? r.points ?? 0;
                              return (
                                <div
                                  key={idx}
                                  className="flex items-center justify-between gap-3 text-xs"
                                >
                                  <span className="min-w-0 flex-1 text-slate-700">
                                    {r.criterion}
                                  </span>
                                  <div className="flex items-center gap-1.5">
                                    <input
                                      type="number"
                                      min={0}
                                      max={maxP}
                                      value={rubricInputs[idx] ?? ""}
                                      onChange={(e) => {
                                        const val = Math.min(
                                          maxP,
                                          Math.max(0, Number(e.target.value) || 0),
                                        );
                                        const next = { ...rubricInputs, [idx]: val };
                                        setRubricInputs(next);
                                        const total = Object.values(next).reduce((a, b) => a + b, 0);
                                        setGradeScore(String(total));
                                      }}
                                      className="h-8 w-16 rounded-lg border border-slate-300 px-2 text-right tabular-nums"
                                    />
                                    <span className="w-10 text-[11px] text-slate-500 tabular-nums">
                                      / {maxP}
                                    </span>
                                  </div>
                                </div>
                              );
                            })}
                          </div>
                        )}

                        <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
                          <div>
                            <label className="mb-1 block text-xs font-semibold text-slate-700">
                              Nilai (0 – {gradingAsgn.max_score})
                            </label>
                            <input
                              type="number"
                              min={0}
                              max={gradingAsgn.max_score}
                              step="0.5"
                              value={gradeScore}
                              onChange={(e) => setGradeScore(e.target.value)}
                              placeholder="0–100"
                              className="min-h-10 w-full rounded-xl border border-slate-300 bg-white px-3 py-2 text-sm font-bold text-slate-900 tabular-nums"
                            />
                          </div>
                          <div className="sm:col-span-2">
                            <label className="mb-1 block text-xs font-semibold text-slate-700">
                              Catatan / Umpan Balik
                            </label>
                            <textarea
                              rows={3}
                              value={gradeFeedback}
                              onChange={(e) => setGradeFeedback(e.target.value)}
                              placeholder="Berikan apresiasi atau arahan perbaikan..."
                              className="w-full rounded-xl border border-slate-300 bg-white px-3 py-2 text-xs leading-relaxed"
                            />
                          </div>
                        </div>

                        <div className="flex flex-wrap justify-end gap-2">
                          <button
                            type="button"
                            disabled={gradeMutation.isPending}
                            onClick={() =>
                              gradeMutation.mutate({
                                submissionId: activeGradingItem.submission!.id,
                                targetStatus: "revision_requested",
                              })
                            }
                            className="inline-flex min-h-10 items-center gap-1.5 rounded-xl border border-rose-200 bg-white px-3.5 py-2 text-xs font-semibold text-rose-700 hover:bg-rose-50 disabled:opacity-60"
                          >
                            <RotateCcw className="size-3.5" />
                            Minta Revisi
                          </button>
                          <button
                            type="button"
                            disabled={gradeMutation.isPending}
                            onClick={() =>
                              gradeMutation.mutate({
                                submissionId: activeGradingItem.submission!.id,
                                targetStatus: "graded",
                              })
                            }
                            className="inline-flex min-h-10 items-center gap-1.5 rounded-xl bg-[#C2410C] px-4 py-2 text-xs font-semibold text-white hover:bg-[#9A3412] disabled:opacity-60"
                          >
                            {gradeMutation.isPending ? (
                              <Loader2 className="size-3.5 animate-spin" />
                            ) : (
                              <CheckCircle2 className="size-3.5" />
                            )}
                            Simpan Nilai
                          </button>
                        </div>
                      </div>
                    )}
                  </div>
                )}
              </div>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
