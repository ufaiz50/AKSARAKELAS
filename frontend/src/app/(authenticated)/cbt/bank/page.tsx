"use client";

import { useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  AlertTriangle,
  BookOpen,
  Check,
  CheckCircle2,
  Eye,
  ImagePlus,
  Library,
  Loader2,
  Pencil,
  Plus,
  Search,
  Share2,
  Trash2,
  X,
} from "lucide-react";
import { api } from "@/lib/api/client";
import { auth, canWriteAcademics, isAdminLike } from "@/lib/auth";
import { useRoleGuard } from "@/hooks/use-role-guard";
import { useSchool } from "@/context/school-context";
import {
  getApiErrorMessage,
  getApiErrorStatus,
  uploadMediaFile,
  validateLmsUploadFile,
} from "@/lib/lms-helpers";
import type { ListResponse } from "@/types/api";
import { getEntityId } from "@/types/api";
import type { SubjectItem } from "@/types/subject";
import { subjectLabel } from "@/types/subject";
import {
  CBT_DIFFICULTY_LABELS,
  CBT_QUESTION_TYPE_LABELS,
  parseJsonObjectSafe,
  parseQuestionOptions,
  type CBTDifficulty,
  type CBTQuestion,
  type CBTQuestionOptionStored,
  type CBTQuestionType,
} from "@/types/cbt";
import { AuthenticatedQuestionImage, MathHtml } from "@/components/cbt/math-html";
import { useToast } from "@/components/ui/toast-provider";

type OptionDraft = {
  key: string;
  text_html: string;
  is_correct: boolean;
  media_object_id?: string | null;
};

type QuestionFormState = {
  subject_id: string;
  learning_objective_id: string;
  question_type: CBTQuestionType;
  stem_html: string;
  media_object_id: string | null;
  options: OptionDraft[];
  true_false_value: boolean;
  short_accepted: string[];
  short_case_sensitive: boolean;
  essay_rubric: string;
  essay_sample: string;
  explanation_html: string;
  difficulty: CBTDifficulty;
  default_points: string;
  is_shared_school: boolean;
};

function makeDefaultOptions(): OptionDraft[] {
  return [
    { key: "A", text_html: "", is_correct: true },
    { key: "B", text_html: "", is_correct: false },
    { key: "C", text_html: "", is_correct: false },
    { key: "D", text_html: "", is_correct: false },
  ];
}

function makeEmptyForm(defaultSubjectId = ""): QuestionFormState {
  return {
    subject_id: defaultSubjectId,
    learning_objective_id: "",
    question_type: "mcq_single",
    stem_html: "",
    media_object_id: null,
    options: makeDefaultOptions(),
    true_false_value: true,
    short_accepted: [""],
    short_case_sensitive: false,
    essay_rubric: "",
    essay_sample: "",
    explanation_html: "",
    difficulty: "medium",
    default_points: "1",
    is_shared_school: true,
  };
}

function questionToForm(q: CBTQuestion): QuestionFormState {
  const parsedOpts = parseQuestionOptions(q.options_json);
  const ak = parseJsonObjectSafe(q.answer_key_json);

  let options: OptionDraft[] =
    parsedOpts.length >= 2
      ? parsedOpts.map((o) => ({
          key: o.key,
          text_html: o.text_html,
          is_correct: Boolean(o.is_correct),
          media_object_id: o.media_object_id ?? null,
        }))
      : makeDefaultOptions();

  if ((q.question_type === "mcq_single" || q.question_type === "mcq_multi") && ak) {
    const correctKey = typeof ak.correct_key === "string" ? ak.correct_key.toUpperCase() : "";
    const correctKeys = Array.isArray(ak.correct_keys)
      ? ak.correct_keys.map((k) => String(k).toUpperCase())
      : [];
    if (!options.some((o) => o.is_correct)) {
      options = options.map((o) => ({
        ...o,
        is_correct:
          o.key.toUpperCase() === correctKey || correctKeys.includes(o.key.toUpperCase()),
      }));
    }
  }

  let tfVal = true;
  if (q.question_type === "true_false" && ak && typeof ak.value === "boolean") {
    tfVal = ak.value;
  }

  let shortAccepted = [""];
  let shortCase = false;
  if (q.question_type === "short_answer" && ak) {
    if (Array.isArray(ak.accepted) && ak.accepted.length > 0) {
      shortAccepted = ak.accepted.map((a) => String(a));
    }
    shortCase = Boolean(ak.case_sensitive);
  }

  let essayRubric = "";
  let essaySample = "";
  if (q.question_type === "essay" && ak) {
    essayRubric = typeof ak.rubric === "string" ? ak.rubric : "";
    essaySample = typeof ak.sample_answer === "string" ? ak.sample_answer : "";
  }

  return {
    subject_id: q.subject_id,
    learning_objective_id: q.learning_objective_id ?? "",
    question_type: q.question_type,
    stem_html: q.stem_html,
    media_object_id: q.media_object_id ?? null,
    options,
    true_false_value: tfVal,
    short_accepted: shortAccepted,
    short_case_sensitive: shortCase,
    essay_rubric: essayRubric,
    essay_sample: essaySample,
    explanation_html: q.explanation_html ?? "",
    difficulty: q.difficulty,
    default_points: String(q.default_points || 1),
    is_shared_school: q.is_shared_school,
  };
}

function flattenSubjectNodes(items: SubjectItem[]): SubjectItem[] {
  const flat: SubjectItem[] = [];
  const walk = (nodes: SubjectItem[]) => {
    for (const node of nodes) {
      flat.push(node);
      if (Array.isArray(node.children) && node.children.length > 0) {
        walk(node.children);
      }
    }
  };
  walk(items);
  return flat;
}

function difficultyBadgeStyle(diff: CBTDifficulty): string {
  switch (diff) {
    case "easy":
      return "border-emerald-200 bg-emerald-50 text-emerald-800";
    case "hard":
      return "border-rose-200 bg-rose-50 text-rose-800";
    default:
      return "border-amber-200 bg-amber-50 text-amber-900";
  }
}

export default function CbtBankSoalPage() {
  useRoleGuard(["super_admin", "admin", "kepsek", "wali_kelas", "guru_mapel"]);
  const { selectedSchoolId } = useSchool();
  const queryClient = useQueryClient();
  const { showToast } = useToast();

  const role = auth.getRole();
  const currentUserId = auth.getUserId();
  const isSuperAdmin = role === "super_admin";
  const canWrite = canWriteAcademics(role);
  const isAdmin = isAdminLike(role);

  const [subjectFilter, setSubjectFilter] = useState("");
  const [loFilter, setLoFilter] = useState("");
  const [typeFilter, setTypeFilter] = useState("");
  const [difficultyFilter, setDifficultyFilter] = useState("");
  const [searchText, setSearchText] = useState("");

  const [editorOpen, setEditorOpen] = useState(false);
  const [editingQuestion, setEditingQuestion] = useState<CBTQuestion | null>(null);
  const [form, setForm] = useState<QuestionFormState>(() => makeEmptyForm());
  const [showLivePreview, setShowLivePreview] = useState(true);
  const [uploadingImage, setUploadingImage] = useState(false);
  const [uploadProgress, setUploadProgress] = useState(0);
  const [previewQuestion, setPreviewQuestion] = useState<CBTQuestion | null>(null);

  const schoolQueryParam =
    isSuperAdmin && selectedSchoolId ? `&school_id=${encodeURIComponent(selectedSchoolId)}` : "";

  const subjectsQuery = useQuery({
    queryKey: ["cbt-bank-subjects", selectedSchoolId ?? ""],
    queryFn: async () =>
      (await api.get<ListResponse<SubjectItem>>(`/subjects?offset=0&limit=500${schoolQueryParam}`))
        .data.data ?? [],
    staleTime: 5 * 60 * 1000,
  });

  const allNodes = useMemo(
    () => flattenSubjectNodes(subjectsQuery.data ?? []),
    [subjectsQuery.data],
  );

  const rootSubjects = useMemo(() => {
    const roots = allNodes.filter((n) => !n.parent_id || n.node_type === "subject");
    const seen = new Set<string>();
    return roots.filter((n) => {
      const id = getEntityId(n);
      if (!id || seen.has(id)) return false;
      seen.add(id);
      return true;
    });
  }, [allNodes]);

  const subjectMap = useMemo(() => {
    const m = new Map<string, SubjectItem>();
    for (const n of allNodes) {
      const id = getEntityId(n);
      if (id) m.set(id, n);
    }
    return m;
  }, [allNodes]);

  const learningObjectives = useMemo(() => {
    return allNodes.filter(
      (n) =>
        n.node_type === "learning_objective" ||
        n.node_type === "indicator" ||
        Boolean(n.parent_id),
    );
  }, [allNodes]);

  const questionsQuery = useQuery({
    queryKey: [
      "cbt-questions",
      selectedSchoolId ?? "",
      subjectFilter,
      loFilter,
      typeFilter,
      difficultyFilter,
      searchText.trim(),
    ],
    queryFn: async () => {
      const qs = new URLSearchParams({ offset: "0", limit: "200" });
      if (isSuperAdmin && selectedSchoolId) qs.set("school_id", selectedSchoolId);
      if (subjectFilter) qs.set("subject_id", subjectFilter);
      if (loFilter) qs.set("learning_objective_id", loFilter);
      if (typeFilter) qs.set("question_type", typeFilter);
      if (difficultyFilter) qs.set("difficulty", difficultyFilter);
      if (searchText.trim()) qs.set("q", searchText.trim());
      return (await api.get<ListResponse<CBTQuestion>>(`/cbt/questions?${qs.toString()}`)).data;
    },
  });

  const questions = questionsQuery.data?.data ?? [];
  const totalCount = questionsQuery.data?.meta?.total ?? questions.length;

  const canManageQuestion = (q: CBTQuestion): boolean => {
    if (!canWrite) return false;
    if (isAdmin) return true;
    return Boolean(q.author_user_id && currentUserId && q.author_user_id === currentUserId);
  };

  const openCreateModal = () => {
    setEditingQuestion(null);
    const defaultSubj = subjectFilter || (rootSubjects[0] ? getEntityId(rootSubjects[0]) : "");
    setForm(makeEmptyForm(defaultSubj));
    setEditorOpen(true);
  };

  const openEditModal = (q: CBTQuestion) => {
    setEditingQuestion(q);
    setForm(questionToForm(q));
    setEditorOpen(true);
  };

  const handleUploadStemImage = async (file: File) => {
    const validationErr = validateLmsUploadFile(file, { imagesOnly: true });
    if (validationErr) {
      showToast(validationErr, "error");
      return;
    }
    setUploadingImage(true);
    setUploadProgress(0);
    try {
      const uploaded = await uploadMediaFile({
        file,
        scope: "cbt_question_media",
        ownerEntityType: editingQuestion ? "cbt_question" : undefined,
        ownerEntityId: editingQuestion?.id,
        schoolId: isSuperAdmin ? selectedSchoolId : undefined,
        onProgress: setUploadProgress,
      });
      setForm((prev) => ({ ...prev, media_object_id: uploaded.data.id }));
      showToast("Gambar soal berhasil diunggah.", "success");
    } catch (err) {
      showToast(getApiErrorMessage(err, "Gagal mengunggah gambar soal."), "error");
    } finally {
      setUploadingImage(false);
    }
  };

  const saveMutation = useMutation({
    mutationFn: async () => {
      if (!form.subject_id) {
        throw new Error("Mata pelajaran wajib dipilih.");
      }
      if (!form.stem_html.trim()) {
        throw new Error("Pertanyaan / isi soal wajib diisi.");
      }
      const pts = Number(form.default_points);
      if (!Number.isFinite(pts) || pts <= 0 || pts > 1000) {
        throw new Error("Poin default harus antara 0.01 dan 1000.");
      }

      let optionsJson: CBTQuestionOptionStored[] | null = null;
      let answerKeyJson: Record<string, unknown> | null = null;

      if (form.question_type === "mcq_single" || form.question_type === "mcq_multi") {
        const cleanedOpts: CBTQuestionOptionStored[] = form.options
          .map((o, idx) => ({
            key: o.key.trim() || String.fromCharCode(65 + idx),
            text_html: o.text_html.trim(),
            media_object_id: o.media_object_id ?? null,
            is_correct: o.is_correct,
          }))
          .filter((o) => o.text_html !== "" || Boolean(o.media_object_id));

        if (cleanedOpts.length < 2) {
          throw new Error("Soal pilihan ganda memerlukan minimal 2 opsi terisi.");
        }
        const correctOpts = cleanedOpts.filter((o) => o.is_correct);
        if (form.question_type === "mcq_single" && correctOpts.length !== 1) {
          throw new Error("Pilih tepat 1 kunci jawaban benar untuk Pilihan Ganda.");
        }
        if (form.question_type === "mcq_multi" && correctOpts.length < 1) {
          throw new Error("Pilih minimal 1 kunci jawaban benar untuk Pilihan Ganda Majemuk.");
        }
        optionsJson = cleanedOpts;
        answerKeyJson =
          form.question_type === "mcq_single"
            ? { correct_key: correctOpts[0].key }
            : { correct_keys: correctOpts.map((o) => o.key) };
      } else if (form.question_type === "true_false") {
        answerKeyJson = { value: form.true_false_value };
      } else if (form.question_type === "short_answer") {
        const accepted = form.short_accepted.map((s) => s.trim()).filter(Boolean);
        if (accepted.length === 0) {
          throw new Error("Isi minimal 1 jawaban yang diterima untuk Isian Singkat.");
        }
        answerKeyJson = {
          accepted,
          case_sensitive: form.short_case_sensitive,
        };
      } else if (form.question_type === "essay") {
        if (form.essay_rubric.trim() || form.essay_sample.trim()) {
          answerKeyJson = {
            rubric: form.essay_rubric.trim(),
            sample_answer: form.essay_sample.trim(),
          };
        }
      }

      const payload: Record<string, unknown> = {
        subject_id: form.subject_id,
        learning_objective_id: form.learning_objective_id || null,
        question_type: form.question_type,
        stem_html: form.stem_html.trim(),
        media_object_id: form.media_object_id || null,
        options_json: optionsJson,
        answer_key_json: answerKeyJson,
        explanation_html: form.explanation_html.trim(),
        difficulty: form.difficulty,
        default_points: pts,
        is_shared_school: form.is_shared_school,
      };
      if (isSuperAdmin && selectedSchoolId) {
        payload.school_id = selectedSchoolId;
      }

      if (editingQuestion) {
        const res = await api.put<{ data: CBTQuestion }>(
          `/cbt/questions/${encodeURIComponent(editingQuestion.id)}`,
          payload,
        );
        return res.data.data;
      }
      const res = await api.post<{ data: CBTQuestion }>("/cbt/questions", payload);
      return res.data.data;
    },
    onSuccess: () => {
      showToast(
        editingQuestion ? "Soal berhasil diperbarui." : "Soal baru berhasil disimpan ke Bank Soal.",
        "success",
      );
      setEditorOpen(false);
      setEditingQuestion(null);
      void queryClient.invalidateQueries({ queryKey: ["cbt-questions"] });
    },
    onError: (err) => {
      const status = getApiErrorStatus(err);
      if (status === 409) {
        showToast(
          "Soal sedang digunakan pada ujian yang berlangsung dan tidak dapat diubah.",
          "error",
        );
        return;
      }
      showToast(getApiErrorMessage(err, "Gagal menyimpan soal."), "error");
    },
  });

  const deleteMutation = useMutation({
    mutationFn: async (id: string) => {
      await api.delete(`/cbt/questions/${encodeURIComponent(id)}`);
    },
    onSuccess: () => {
      showToast("Soal dihapus dari Bank Soal.", "success");
      void queryClient.invalidateQueries({ queryKey: ["cbt-questions"] });
    },
    onError: (err) => {
      const status = getApiErrorStatus(err);
      if (status === 409) {
        showToast(
          "Soal terkunci (409): tidak dapat dihapus karena sedang digunakan pada ujian terpublikasi/aktif.",
          "error",
        );
        return;
      }
      showToast(getApiErrorMessage(err, "Gagal menghapus soal."), "error");
    },
  });

  const setOptionCorrect = (index: number, checked: boolean) => {
    setForm((prev) => ({
      ...prev,
      options: prev.options.map((o, i) => {
        if (prev.question_type === "mcq_single") {
          return { ...o, is_correct: i === index };
        }
        return i === index ? { ...o, is_correct: checked } : o;
      }),
    }));
  };

  return (
    <div className="space-y-5">
      {/* Header */}
      <div className="flex flex-wrap items-start justify-between gap-4 rounded-2xl border border-[#E7DFD3] bg-white p-5">
        <div className="min-w-0">
          <div className="flex items-center gap-2">
            <span className="inline-flex size-9 items-center justify-center rounded-xl border border-emerald-200 bg-emerald-50 text-emerald-700">
              <Library className="size-4.5" />
            </span>
            <div>
              <h1 className="text-xl font-bold tracking-tight text-slate-900">
                Bank Soal CBT
              </h1>
              <p className="text-xs text-slate-600">
                Kelola butir soal terstruktur per Mata Pelajaran &amp; Tujuan Pembelajaran dengan
                dukungan rumus matematika KaTeX ($...$).
              </p>
            </div>
          </div>
        </div>

        <div className="flex items-center gap-3">
          <div className="rounded-xl border border-slate-200 bg-slate-50 px-3.5 py-2 text-right tabular-nums">
            <p className="text-base font-bold leading-none text-slate-900">{totalCount}</p>
            <p className="mt-0.5 text-[11px] font-medium text-slate-500">Total Soal</p>
          </div>
          {canWrite && (
            <button
              type="button"
              onClick={openCreateModal}
              className="inline-flex min-h-10 items-center gap-2 rounded-xl bg-[#C2410C] px-4 py-2 text-xs font-semibold text-white shadow-xs transition hover:bg-[#9A3412]"
            >
              <Plus className="size-4" />
              Buat Soal Baru
            </button>
          )}
        </div>
      </div>

      {/* Filters */}
      <div className="rounded-2xl border border-[#E7DFD3] bg-white p-4">
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-5">
          <div className="relative lg:col-span-2">
            <Search className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-slate-400" />
            <input
              type="search"
              value={searchText}
              onChange={(e) => setSearchText(e.target.value)}
              placeholder="Cari teks soal atau kata kunci..."
              className="min-h-10 w-full rounded-xl border border-slate-300 bg-slate-50 py-2 pr-3 pl-9 text-xs font-medium text-slate-900 placeholder:text-slate-400 focus:border-[#C2410C] focus:bg-white"
            />
          </div>

          <select
            aria-label="Filter Mata Pelajaran"
            value={subjectFilter}
            onChange={(e) => setSubjectFilter(e.target.value)}
            className="min-h-10 rounded-xl border border-slate-300 bg-white px-3 text-xs font-semibold text-slate-700"
          >
            <option value="">Semua Mata Pelajaran</option>
            {rootSubjects.map((s) => (
              <option key={getEntityId(s)} value={getEntityId(s)}>
                {subjectLabel(s)}
              </option>
            ))}
          </select>

          <select
            aria-label="Filter Tipe Soal"
            value={typeFilter}
            onChange={(e) => setTypeFilter(e.target.value)}
            className="min-h-10 rounded-xl border border-slate-300 bg-white px-3 text-xs font-semibold text-slate-700"
          >
            <option value="">Semua Tipe Soal</option>
            {(Object.keys(CBT_QUESTION_TYPE_LABELS) as CBTQuestionType[]).map((t) => (
              <option key={t} value={t}>
                {CBT_QUESTION_TYPE_LABELS[t]}
              </option>
            ))}
          </select>

          <div className="flex gap-2">
            <select
              aria-label="Filter Tingkat Kesulitan"
              value={difficultyFilter}
              onChange={(e) => setDifficultyFilter(e.target.value)}
              className="min-h-10 min-w-0 flex-1 rounded-xl border border-slate-300 bg-white px-3 text-xs font-semibold text-slate-700"
            >
              <option value="">Semua Kesulitan</option>
              <option value="easy">Mudah</option>
              <option value="medium">Sedang</option>
              <option value="hard">Sulit</option>
            </select>
            {(subjectFilter || loFilter || typeFilter || difficultyFilter || searchText) && (
              <button
                type="button"
                onClick={() => {
                  setSubjectFilter("");
                  setLoFilter("");
                  setTypeFilter("");
                  setDifficultyFilter("");
                  setSearchText("");
                }}
                title="Reset filter"
                className="inline-flex min-h-10 items-center justify-center rounded-xl border border-slate-200 px-3 text-xs font-semibold text-slate-600 hover:bg-slate-50"
              >
                Reset
              </button>
            )}
          </div>
        </div>

        {learningObjectives.length > 0 && (
          <div className="mt-3 flex flex-wrap items-center gap-2 border-t border-slate-100 pt-3">
            <label
              htmlFor="lo-filter"
              className="text-[11px] font-bold uppercase tracking-wider text-slate-500"
            >
              Filter TP / Indikator:
            </label>
            <select
              id="lo-filter"
              value={loFilter}
              onChange={(e) => setLoFilter(e.target.value)}
              className="min-h-9 max-w-md rounded-lg border border-slate-200 bg-slate-50 px-2.5 text-xs font-medium text-slate-700"
            >
              <option value="">Semua Tujuan Pembelajaran</option>
              {learningObjectives.map((lo) => (
                <option key={getEntityId(lo)} value={getEntityId(lo)}>
                  {subjectLabel(lo)}
                </option>
              ))}
            </select>
          </div>
        )}
      </div>

      {/* Question List */}
      {questionsQuery.isLoading ? (
        <div className="space-y-3">
          {[1, 2, 3].map((n) => (
            <div key={n} className="h-32 animate-pulse rounded-2xl border border-[#E7DFD3] bg-white" />
          ))}
        </div>
      ) : questionsQuery.isError ? (
        <div className="rounded-2xl border border-rose-200 bg-rose-50 px-5 py-8 text-center text-xs font-semibold text-rose-800">
          Gagal memuat daftar soal.{" "}
          <button
            type="button"
            onClick={() => void questionsQuery.refetch()}
            className="underline hover:text-rose-950"
          >
            Coba lagi
          </button>
        </div>
      ) : questions.length === 0 ? (
        <div className="rounded-2xl border border-dashed border-slate-300 bg-white px-6 py-12 text-center">
          <BookOpen className="mx-auto mb-3 size-7 text-slate-400" />
          <p className="text-sm font-bold text-slate-800">Belum ada soal ditemukan</p>
          <p className="mt-1 text-xs text-slate-500">
            Tambahkan soal pertama Anda atau sesuaikan filter pencarian di atas.
          </p>
          {canWrite && (
            <button
              type="button"
              onClick={openCreateModal}
              className="mt-4 inline-flex min-h-10 items-center gap-1.5 rounded-xl bg-[#C2410C] px-4 py-2 text-xs font-semibold text-white hover:bg-[#9A3412]"
            >
              <Plus className="size-4" />
              Buat Soal Pertama
            </button>
          )}
        </div>
      ) : (
        <div className="space-y-3">
          {questions.map((q) => {
            const subj = subjectMap.get(q.subject_id);
            const lo = q.learning_objective_id ? subjectMap.get(q.learning_objective_id) : null;
            const opts = parseQuestionOptions(q.options_json);
            const editable = canManageQuestion(q);

            return (
              <article
                key={q.id}
                className="rounded-2xl border border-[#E7DFD3] bg-white p-4 transition hover:border-slate-300 sm:p-5"
              >
                <div className="flex flex-wrap items-start justify-between gap-3">
                  <div className="flex flex-wrap items-center gap-1.5">
                    <span className="inline-flex rounded-md border border-indigo-200 bg-indigo-50 px-2 py-0.5 text-[11px] font-bold text-indigo-800">
                      {CBT_QUESTION_TYPE_LABELS[q.question_type] ?? q.question_type}
                    </span>
                    <span
                      className={`inline-flex rounded-md border px-2 py-0.5 text-[11px] font-bold ${difficultyBadgeStyle(q.difficulty)}`}
                    >
                      {CBT_DIFFICULTY_LABELS[q.difficulty] ?? q.difficulty}
                    </span>
                    <span className="inline-flex rounded-md border border-slate-200 bg-slate-50 px-2 py-0.5 text-[11px] font-bold text-slate-700 tabular-nums">
                      {q.default_points} poin
                    </span>
                    {subj && (
                      <span className="inline-flex rounded-md border border-emerald-200 bg-emerald-50 px-2 py-0.5 text-[11px] font-semibold text-emerald-800">
                        {subjectLabel(subj)}
                      </span>
                    )}
                    {q.is_shared_school && (
                      <span className="inline-flex items-center gap-1 rounded-md border border-sky-200 bg-sky-50 px-2 py-0.5 text-[11px] font-semibold text-sky-800">
                        <Share2 className="size-3" />
                        Berbagi Sekolah
                      </span>
                    )}
                  </div>

                  <div className="flex shrink-0 items-center gap-1.5">
                    <button
                      type="button"
                      onClick={() => setPreviewQuestion(q)}
                      className="inline-flex min-h-8 items-center gap-1 rounded-lg border border-[#E7DFD3] bg-white px-2.5 py-1 text-xs font-semibold text-slate-700 hover:bg-slate-50"
                    >
                      <Eye className="size-3.5" />
                      Pratinjau
                    </button>
                    {editable && (
                      <>
                        <button
                          type="button"
                          onClick={() => openEditModal(q)}
                          className="inline-flex min-h-8 items-center gap-1 rounded-lg border border-[#E7DFD3] bg-white px-2.5 py-1 text-xs font-semibold text-slate-700 hover:border-indigo-200 hover:bg-indigo-50 hover:text-indigo-800"
                        >
                          <Pencil className="size-3.5" />
                          Ubah
                        </button>
                        <button
                          type="button"
                          disabled={deleteMutation.isPending}
                          onClick={() => {
                            if (
                              window.confirm(
                                "Hapus soal ini dari Bank Soal? Soal yang dipakai pada ujian aktif akan ditolak sistem.",
                              )
                            ) {
                              deleteMutation.mutate(q.id);
                            }
                          }}
                          className="inline-flex min-h-8 items-center gap-1 rounded-lg border border-rose-200 bg-white px-2.5 py-1 text-xs font-semibold text-rose-700 hover:bg-rose-50 disabled:opacity-50"
                        >
                          <Trash2 className="size-3.5" />
                          Hapus
                        </button>
                      </>
                    )}
                  </div>
                </div>

                {lo && (
                  <p className="mt-2 text-[11px] font-medium text-slate-500">
                    TP: {subjectLabel(lo)}
                  </p>
                )}

                <div className="mt-3 text-sm text-slate-900">
                  <MathHtml html={q.stem_html} />
                </div>

                {q.media_object_id && (
                  <div className="mt-3">
                    <AuthenticatedQuestionImage
                      mediaId={q.media_object_id}
                      maxHeightClass="max-h-48"
                    />
                  </div>
                )}

                {opts.length > 0 && (
                  <div className="mt-3 grid grid-cols-1 gap-1.5 sm:grid-cols-2">
                    {opts.map((opt) => (
                      <div
                        key={opt.key}
                        className={`flex items-start gap-2 rounded-xl border px-3 py-2 text-xs ${
                          opt.is_correct
                            ? "border-emerald-300 bg-emerald-50/70 font-semibold text-emerald-950"
                            : "border-slate-200 bg-slate-50/60 text-slate-700"
                        }`}
                      >
                        <span
                          className={`mt-0.5 inline-flex size-5 shrink-0 items-center justify-center rounded-md text-[11px] font-bold ${
                            opt.is_correct
                              ? "bg-[#C2410C] text-white"
                              : "bg-white text-slate-700 border border-slate-300"
                          }`}
                        >
                          {opt.key}
                        </span>
                        <div className="min-w-0 flex-1">
                          <MathHtml html={opt.text_html} inline />
                        </div>
                        {opt.is_correct && (
                          <CheckCircle2 className="mt-0.5 size-4 shrink-0 text-emerald-700" />
                        )}
                      </div>
                    ))}
                  </div>
                )}
              </article>
            );
          })}
        </div>
      )}

      {/* Preview Modal */}
      {previewQuestion && (
        <div
          role="dialog"
          aria-modal="true"
          className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-4 backdrop-blur-xs"
        >
          <div className="flex max-h-[90vh] w-full max-w-2xl flex-col overflow-hidden rounded-2xl border border-[#E7DFD3] bg-white shadow-2xl">
            <div className="flex items-center justify-between border-b border-slate-200 px-5 py-4">
              <div>
                <h2 className="text-base font-bold text-slate-900">Pratinjau Butir Soal</h2>
                <p className="text-xs text-slate-500">
                  {CBT_QUESTION_TYPE_LABELS[previewQuestion.question_type]} ·{" "}
                  {CBT_DIFFICULTY_LABELS[previewQuestion.difficulty]} ·{" "}
                  {previewQuestion.default_points} poin
                </p>
              </div>
              <button
                type="button"
                onClick={() => setPreviewQuestion(null)}
                className="inline-flex size-9 items-center justify-center rounded-lg text-slate-500 hover:bg-slate-100"
              >
                <X className="size-4" />
              </button>
            </div>
            <div className="flex-1 space-y-4 overflow-y-auto p-5">
              <div className="rounded-xl border border-slate-200 bg-slate-50/70 p-4">
                <MathHtml html={previewQuestion.stem_html} />
                {previewQuestion.media_object_id && (
                  <div className="mt-3">
                    <AuthenticatedQuestionImage mediaId={previewQuestion.media_object_id} />
                  </div>
                )}
              </div>

              {parseQuestionOptions(previewQuestion.options_json).length > 0 && (
                <div className="space-y-2">
                  <p className="text-xs font-bold uppercase tracking-wider text-slate-500">
                    Pilihan &amp; Kunci Jawaban
                  </p>
                  {parseQuestionOptions(previewQuestion.options_json).map((opt) => (
                    <div
                      key={opt.key}
                      className={`flex items-start gap-2.5 rounded-xl border px-3.5 py-2.5 text-sm ${
                        opt.is_correct
                          ? "border-emerald-300 bg-emerald-50 font-semibold text-emerald-950"
                          : "border-[#E7DFD3] bg-white text-slate-700"
                      }`}
                    >
                      <span className="font-mono font-bold">{opt.key}.</span>
                      <div className="min-w-0 flex-1">
                        <MathHtml html={opt.text_html} inline />
                      </div>
                      {opt.is_correct && <Check className="size-4 shrink-0 text-emerald-700" />}
                    </div>
                  ))}
                </div>
              )}

              {previewQuestion.question_type === "true_false" && (
                <div className="rounded-xl border border-emerald-200 bg-emerald-50 px-4 py-3 text-xs font-bold text-emerald-900">
                  Kunci Jawaban:{" "}
                  {parseJsonObjectSafe(previewQuestion.answer_key_json)?.value === true
                    ? "Benar"
                    : "Salah"}
                </div>
              )}

              {previewQuestion.question_type === "short_answer" && (
                <div className="rounded-xl border border-emerald-200 bg-emerald-50 px-4 py-3 text-xs text-emerald-950">
                  <p className="font-bold">Jawaban Diterima:</p>
                  <p className="mt-1">
                    {Array.isArray(parseJsonObjectSafe(previewQuestion.answer_key_json)?.accepted)
                      ? (
                          parseJsonObjectSafe(previewQuestion.answer_key_json)?.accepted as string[]
                        ).join(", ")
                      : "-"}
                  </p>
                </div>
              )}

              {previewQuestion.explanation_html && (
                <div className="rounded-xl border border-indigo-200 bg-indigo-50/70 p-4">
                  <p className="mb-1 text-xs font-bold text-indigo-900">Pembahasan</p>
                  <MathHtml html={previewQuestion.explanation_html} />
                </div>
              )}
            </div>
          </div>
        </div>
      )}

      {/* Create / Edit Modal */}
      {editorOpen && (
        <div
          role="dialog"
          aria-modal="true"
          className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-3 backdrop-blur-xs sm:p-4"
        >
          <div className="flex max-h-[94vh] w-full max-w-4xl flex-col overflow-hidden rounded-2xl border border-[#E7DFD3] bg-white shadow-2xl">
            <div className="flex items-center justify-between border-b border-slate-200 px-5 py-4">
              <div>
                <h2 className="text-base font-bold text-slate-900">
                  {editingQuestion ? "Ubah Butir Soal" : "Buat Butir Soal Baru"}
                </h2>
                <p className="text-xs text-slate-500">
                  Gunakan <code className="rounded bg-slate-100 px-1">$x^2 + y^2 = r^2$</code> untuk
                  rumus inline atau <code className="rounded bg-slate-100 px-1">$$...$$</code>{" "}
                  untuk rumus blok.
                </p>
              </div>
              <button
                type="button"
                onClick={() => setEditorOpen(false)}
                className="inline-flex size-9 items-center justify-center rounded-lg text-slate-500 hover:bg-slate-100"
              >
                <X className="size-4" />
              </button>
            </div>

            <form
              onSubmit={(e) => {
                e.preventDefault();
                saveMutation.mutate();
              }}
              className="flex-1 space-y-5 overflow-y-auto p-5"
            >
              {/* Row 1: Subject, TP, Type */}
              <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
                <div>
                  <label className="mb-1.5 block text-xs font-semibold text-slate-700">
                    Mata Pelajaran *
                  </label>
                  <select
                    required
                    disabled={Boolean(editingQuestion)}
                    value={form.subject_id}
                    onChange={(e) => setForm((p) => ({ ...p, subject_id: e.target.value }))}
                    className="min-h-10 w-full rounded-xl border border-slate-300 bg-white px-3 text-xs font-semibold text-slate-800 disabled:bg-slate-100"
                  >
                    <option value="">-- Pilih Mapel --</option>
                    {rootSubjects.map((s) => (
                      <option key={getEntityId(s)} value={getEntityId(s)}>
                        {subjectLabel(s)}
                      </option>
                    ))}
                  </select>
                </div>

                <div>
                  <label className="mb-1.5 block text-xs font-semibold text-slate-700">
                    Tipe Soal *
                  </label>
                  <select
                    value={form.question_type}
                    onChange={(e) => {
                      const nextType = e.target.value as CBTQuestionType;
                      setForm((p) => ({
                        ...p,
                        question_type: nextType,
                        options:
                          nextType === "mcq_single"
                            ? p.options.map((o, idx) => ({ ...o, is_correct: idx === 0 }))
                            : p.options,
                      }));
                    }}
                    className="min-h-10 w-full rounded-xl border border-slate-300 bg-white px-3 text-xs font-semibold text-slate-800"
                  >
                    {(Object.keys(CBT_QUESTION_TYPE_LABELS) as CBTQuestionType[]).map((t) => (
                      <option key={t} value={t}>
                        {CBT_QUESTION_TYPE_LABELS[t]}
                      </option>
                    ))}
                  </select>
                </div>

                <div>
                  <label className="mb-1.5 block text-xs font-semibold text-slate-700">
                    Tujuan Pembelajaran (Opsional)
                  </label>
                  <select
                    value={form.learning_objective_id}
                    onChange={(e) =>
                      setForm((p) => ({ ...p, learning_objective_id: e.target.value }))
                    }
                    className="min-h-10 w-full rounded-xl border border-slate-300 bg-white px-3 text-xs font-medium text-slate-700"
                  >
                    <option value="">Tanpa TP spesifik</option>
                    {learningObjectives.map((lo) => (
                      <option key={getEntityId(lo)} value={getEntityId(lo)}>
                        {subjectLabel(lo)}
                      </option>
                    ))}
                  </select>
                </div>
              </div>

              {/* Row 2: Stem + Live KaTeX Preview */}
              <div>
                <div className="mb-1.5 flex items-center justify-between gap-2">
                  <label className="text-xs font-semibold text-slate-700">
                    Pertanyaan / Isi Soal *
                  </label>
                  <button
                    type="button"
                    onClick={() => setShowLivePreview((v) => !v)}
                    className="text-xs font-semibold text-indigo-700 hover:underline"
                  >
                    {showLivePreview ? "Sembunyikan Pratinjau KaTeX" : "Tampilkan Pratinjau KaTeX"}
                  </button>
                </div>
                <div
                  className={`grid gap-3 ${showLivePreview ? "grid-cols-1 lg:grid-cols-2" : "grid-cols-1"}`}
                >
                  <textarea
                    required
                    rows={4}
                    value={form.stem_html}
                    onChange={(e) => setForm((p) => ({ ...p, stem_html: e.target.value }))}
                    placeholder="Contoh: Hitung panjang sisi miring jika $a = 3$ dan $b = 4$ menggunakan rumus $c = \sqrt{a^2 + b^2}$."
                    className="w-full rounded-xl border border-slate-300 p-3 text-sm text-slate-900 placeholder:text-slate-400"
                  />
                  {showLivePreview && (
                    <div className="rounded-xl border border-slate-200 bg-slate-50/80 p-3">
                      <p className="mb-1 text-[10px] font-bold uppercase tracking-wider text-slate-400">
                        Pratinjau Siswa
                      </p>
                      {form.stem_html.trim() ? (
                        <MathHtml html={form.stem_html} />
                      ) : (
                        <p className="text-xs italic text-slate-400">
                          Pratinjau rumus &amp; teks soal tampil di sini...
                        </p>
                      )}
                    </div>
                  )}
                </div>
              </div>

              {/* Optional Question Image Upload */}
              <div className="rounded-xl border border-slate-200 bg-slate-50/60 p-3.5">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div>
                    <p className="text-xs font-bold text-slate-800">Gambar Soal (Opsional)</p>
                    <p className="text-[11px] text-slate-500">
                      JPG, PNG, atau WEBP maksimal 5 MB. Tersimpan aman di penyimpanan sekolah.
                    </p>
                  </div>
                  <div className="flex items-center gap-2">
                    <label className="inline-flex min-h-9 cursor-pointer items-center gap-1.5 rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-xs font-semibold text-slate-700 hover:bg-slate-50">
                      {uploadingImage ? (
                        <>
                          <Loader2 className="size-3.5 animate-spin text-[#C2410C]" />
                          Mengunggah {uploadProgress}%
                        </>
                      ) : (
                        <>
                          <ImagePlus className="size-3.5 text-emerald-700" />
                          {form.media_object_id ? "Ganti Gambar" : "Unggah Gambar"}
                        </>
                      )}
                      <input
                        type="file"
                        accept=".jpg,.jpeg,.png,.webp"
                        disabled={uploadingImage}
                        className="sr-only"
                        onChange={(e) => {
                          const file = e.target.files?.[0];
                          if (file) void handleUploadStemImage(file);
                          e.target.value = "";
                        }}
                      />
                    </label>
                    {form.media_object_id && (
                      <button
                        type="button"
                        onClick={() => setForm((p) => ({ ...p, media_object_id: null }))}
                        className="inline-flex min-h-9 items-center rounded-lg border border-rose-200 bg-white px-2.5 text-xs font-semibold text-rose-700 hover:bg-rose-50"
                      >
                        Hapus Gambar
                      </button>
                    )}
                  </div>
                </div>
                {form.media_object_id && (
                  <div className="mt-3">
                    <AuthenticatedQuestionImage
                      mediaId={form.media_object_id}
                      maxHeightClass="max-h-44"
                    />
                  </div>
                )}
              </div>

              {/* Answer Key Editor by Question Type */}
              {(form.question_type === "mcq_single" || form.question_type === "mcq_multi") && (
                <div className="space-y-2.5">
                  <div className="flex items-center justify-between">
                    <p className="text-xs font-bold text-slate-800">
                      Pilihan Jawaban ({form.question_type === "mcq_single" ? "Pilih 1 Benar" : "Centang 1+ Benar"})
                    </p>
                    {form.options.length < 6 && (
                      <button
                        type="button"
                        onClick={() =>
                          setForm((p) => ({
                            ...p,
                            options: [
                              ...p.options,
                              {
                                key: String.fromCharCode(65 + p.options.length),
                                text_html: "",
                                is_correct: false,
                              },
                            ],
                          }))
                        }
                        className="inline-flex items-center gap-1 rounded-lg border border-[#E7DFD3] bg-white px-2.5 py-1 text-xs font-semibold text-emerald-700 hover:bg-[#FFF3EB]"
                      >
                        <Plus className="size-3.5" />
                        Tambah Opsi
                      </button>
                    )}
                  </div>
                  <div className="space-y-2">
                    {form.options.map((opt, idx) => (
                      <div
                        key={idx}
                        className={`flex items-center gap-2.5 rounded-xl border p-2.5 ${
                          opt.is_correct
                            ? "border-emerald-300 bg-emerald-50/50"
                            : "border-[#E7DFD3] bg-white"
                        }`}
                      >
                        <input
                          type={form.question_type === "mcq_single" ? "radio" : "checkbox"}
                          name="mcq-correct"
                          checked={opt.is_correct}
                          onChange={(e) => setOptionCorrect(idx, e.target.checked)}
                          aria-label={`Tandai opsi ${opt.key} benar`}
                          className="size-4 accent-[#C2410C]"
                        />
                        <span className="inline-flex size-7 shrink-0 items-center justify-center rounded-lg border border-slate-300 bg-slate-50 font-mono text-xs font-bold text-slate-800">
                          {opt.key}
                        </span>
                        <input
                          type="text"
                          value={opt.text_html}
                          onChange={(e) => {
                            const val = e.target.value;
                            setForm((p) => ({
                              ...p,
                              options: p.options.map((item, i) =>
                                i === idx ? { ...item, text_html: val } : item,
                              ),
                            }));
                          }}
                          placeholder={`Teks opsi ${opt.key} (mendukung $rumus$)`}
                          className="min-h-9 min-w-0 flex-1 rounded-lg border border-slate-300 bg-white px-3 text-xs text-slate-900"
                        />
                        {form.options.length > 2 && (
                          <button
                            type="button"
                            onClick={() =>
                              setForm((p) => ({
                                ...p,
                                options: p.options
                                  .filter((_, i) => i !== idx)
                                  .map((item, i) => ({
                                    ...item,
                                    key: String.fromCharCode(65 + i),
                                  })),
                              }))
                            }
                            aria-label={`Hapus opsi ${opt.key}`}
                            className="inline-flex size-8 items-center justify-center rounded-lg text-slate-400 hover:bg-rose-50 hover:text-rose-600"
                          >
                            <Trash2 className="size-3.5" />
                          </button>
                        )}
                      </div>
                    ))}
                  </div>
                </div>
              )}

              {form.question_type === "true_false" && (
                <div className="space-y-2">
                  <p className="text-xs font-bold text-slate-800">Kunci Jawaban Benar / Salah *</p>
                  <div className="flex gap-3">
                    <button
                      type="button"
                      onClick={() => setForm((p) => ({ ...p, true_false_value: true }))}
                      className={`flex-1 rounded-xl border px-4 py-3 text-sm font-bold transition ${
                        form.true_false_value
                          ? "border-[#C2410C] bg-[#FFF3EB] text-[#9A3412]"
                          : "border-[#E7DFD3] bg-white text-slate-600 hover:bg-slate-50"
                      }`}
                    >
                      Benar (True)
                    </button>
                    <button
                      type="button"
                      onClick={() => setForm((p) => ({ ...p, true_false_value: false }))}
                      className={`flex-1 rounded-xl border px-4 py-3 text-sm font-bold transition ${
                        !form.true_false_value
                          ? "border-[#C2410C] bg-[#FFF3EB] text-[#9A3412]"
                          : "border-[#E7DFD3] bg-white text-slate-600 hover:bg-slate-50"
                      }`}
                    >
                      Salah (False)
                    </button>
                  </div>
                </div>
              )}

              {form.question_type === "short_answer" && (
                <div className="space-y-2.5">
                  <div className="flex items-center justify-between">
                    <p className="text-xs font-bold text-slate-800">
                      Daftar Jawaban Diterima (Auto-Graded) *
                    </p>
                    <button
                      type="button"
                      onClick={() =>
                        setForm((p) => ({ ...p, short_accepted: [...p.short_accepted, ""] }))
                      }
                      className="inline-flex items-center gap-1 rounded-lg border border-[#E7DFD3] bg-white px-2.5 py-1 text-xs font-semibold text-emerald-700 hover:bg-[#FFF3EB]"
                    >
                      <Plus className="size-3.5" />
                      Tambah Variasi
                    </button>
                  </div>
                  {form.short_accepted.map((val, idx) => (
                    <div key={idx} className="flex items-center gap-2">
                      <input
                        type="text"
                        value={val}
                        onChange={(e) => {
                          const nextVal = e.target.value;
                          setForm((p) => ({
                            ...p,
                            short_accepted: p.short_accepted.map((v, i) =>
                              i === idx ? nextVal : v,
                            ),
                          }));
                        }}
                        placeholder={`Jawaban benar #${idx + 1} (mis. Jakarta atau DKI Jakarta)`}
                        className="min-h-10 min-w-0 flex-1 rounded-xl border border-slate-300 px-3 text-xs"
                      />
                      {form.short_accepted.length > 1 && (
                        <button
                          type="button"
                          onClick={() =>
                            setForm((p) => ({
                              ...p,
                              short_accepted: p.short_accepted.filter((_, i) => i !== idx),
                            }))
                          }
                          className="inline-flex size-9 items-center justify-center rounded-lg text-slate-400 hover:bg-rose-50 hover:text-rose-600"
                        >
                          <Trash2 className="size-3.5" />
                        </button>
                      )}
                    </div>
                  ))}
                  <label className="flex cursor-pointer items-center gap-2 text-xs font-semibold text-slate-700">
                    <input
                      type="checkbox"
                      checked={form.short_case_sensitive}
                      onChange={(e) =>
                        setForm((p) => ({ ...p, short_case_sensitive: e.target.checked }))
                      }
                      className="size-4 accent-[#C2410C]"
                    />
                    Bedakan huruf kapital &amp; huruf kecil (case-sensitive)
                  </label>
                </div>
              )}

              {form.question_type === "essay" && (
                <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                  <div>
                    <label className="mb-1.5 block text-xs font-semibold text-slate-700">
                      Rubrik Penilaian Esai (Panduan Guru)
                    </label>
                    <textarea
                      rows={3}
                      value={form.essay_rubric}
                      onChange={(e) => setForm((p) => ({ ...p, essay_rubric: e.target.value }))}
                      placeholder="Contoh: 50% pemahaman konsep, 50% langkah perhitungan benar."
                      className="w-full rounded-xl border border-slate-300 p-3 text-xs"
                    />
                  </div>
                  <div>
                    <label className="mb-1.5 block text-xs font-semibold text-slate-700">
                      Contoh Jawaban Ideal (Opsional)
                    </label>
                    <textarea
                      rows={3}
                      value={form.essay_sample}
                      onChange={(e) => setForm((p) => ({ ...p, essay_sample: e.target.value }))}
                      placeholder="Tulis referensi jawaban untuk membantu koreksi manual..."
                      className="w-full rounded-xl border border-slate-300 p-3 text-xs"
                    />
                  </div>
                </div>
              )}

              {/* Metadata: Difficulty, Points, Shared, Explanation */}
              <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
                <div>
                  <label className="mb-1.5 block text-xs font-semibold text-slate-700">
                    Tingkat Kesulitan
                  </label>
                  <select
                    value={form.difficulty}
                    onChange={(e) =>
                      setForm((p) => ({ ...p, difficulty: e.target.value as CBTDifficulty }))
                    }
                    className="min-h-10 w-full rounded-xl border border-slate-300 bg-white px-3 text-xs font-semibold"
                  >
                    <option value="easy">Mudah</option>
                    <option value="medium">Sedang</option>
                    <option value="hard">Sulit</option>
                  </select>
                </div>
                <div>
                  <label className="mb-1.5 block text-xs font-semibold text-slate-700">
                    Poin Default *
                  </label>
                  <input
                    type="number"
                    min={0.5}
                    max={1000}
                    step="0.5"
                    value={form.default_points}
                    onChange={(e) => setForm((p) => ({ ...p, default_points: e.target.value }))}
                    className="min-h-10 w-full rounded-xl border border-slate-300 px-3 text-xs font-semibold tabular-nums"
                  />
                </div>
                <div className="flex items-end pb-2">
                  <label className="flex cursor-pointer items-center gap-2 text-xs font-semibold text-slate-700">
                    <input
                      type="checkbox"
                      checked={form.is_shared_school}
                      onChange={(e) =>
                        setForm((p) => ({ ...p, is_shared_school: e.target.checked }))
                      }
                      className="size-4 accent-[#C2410C]"
                    />
                    Bagikan ke Bank Soal sekolah
                  </label>
                </div>
              </div>

              <div>
                <label className="mb-1.5 block text-xs font-semibold text-slate-700">
                  Pembahasan / Penjelasan Jawaban (Opsional, ditampilkan hanya jika diizinkan ujian)
                </label>
                <textarea
                  rows={2}
                  value={form.explanation_html}
                  onChange={(e) => setForm((p) => ({ ...p, explanation_html: e.target.value }))}
                  placeholder="Penjelasan langkah penyelesaian..."
                  className="w-full rounded-xl border border-slate-300 p-3 text-xs"
                />
              </div>

              {editingQuestion && (
                <div className="flex items-start gap-2 rounded-xl border border-amber-200 bg-amber-50 px-3.5 py-2.5 text-xs text-amber-900">
                  <AlertTriangle className="mt-0.5 size-4 shrink-0 text-amber-700" />
                  <span>
                    Jika soal ini sedang dikerjakan pada ujian yang berlangsung, penyimpanan akan
                    ditolak otomatis (409) demi menjaga integritas ujian.
                  </span>
                </div>
              )}

              <div className="flex justify-end gap-2 border-t border-slate-200 pt-4">
                <button
                  type="button"
                  onClick={() => setEditorOpen(false)}
                  className="min-h-10 rounded-xl border border-slate-200 px-4 py-2 text-xs font-semibold text-slate-700 hover:bg-slate-50"
                >
                  Batal
                </button>
                <button
                  type="submit"
                  disabled={saveMutation.isPending || uploadingImage}
                  className="inline-flex min-h-10 items-center gap-2 rounded-xl bg-[#C2410C] px-5 py-2 text-xs font-semibold text-white hover:bg-[#9A3412] disabled:opacity-55"
                >
                  {saveMutation.isPending && <Loader2 className="size-3.5 animate-spin" />}
                  {editingQuestion ? "Simpan Perubahan" : "Simpan Soal"}
                </button>
              </div>
            </form>
          </div>
        </div>
      )}
    </div>
  );
}
