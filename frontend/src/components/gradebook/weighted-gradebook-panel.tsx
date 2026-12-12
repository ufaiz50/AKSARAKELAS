"use client";

import {
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
  type ClipboardEvent,
  type KeyboardEvent,
} from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import {
  AlertCircle,
  BookOpenCheck,
  ChevronDown,
  ChevronUp,
  ClipboardCheck,
  Edit3,
  FileCheck2,
  FileText,
  Keyboard,
  LockKeyhole,
  Plus,
  Search,
} from "lucide-react";
import { api } from "@/lib/api/client";
import {
  getApiErrorData,
  getApiErrorMessage,
  getApiErrorStatus,
} from "@/lib/lms-helpers";
import type { ListResponse } from "@/types/api";
import type { SubjectItem } from "@/types/subject";
import type {
  BulkScoreEntry,
  BulkUpsertScoresPayload,
  BulkUpsertScoresResponse,
  ClassroomGradebookData,
  ClassroomGradebookResponse,
  GradebookColumn,
  GradebookComponent,
  GradebookScore,
  GradebookSourceType,
  GradebookStudentRow,
} from "@/types/gradebook";
import {
  GRADEBOOK_COMPONENT_SHORT,
  GRADEBOOK_SOURCE_LABELS,
} from "@/types/gradebook";
import {
  AutosaveStatus,
  GradeEmptyState,
  GradeTableContainer,
  GradeTableSkeleton,
  type AutosaveState,
} from "@/components/ui/grade-table-container";
import { useToast } from "@/components/ui/toast-provider";
import {
  buildLearningObjectiveCatalog,
  computeStudentWeightedPreview,
  formatRawInput,
  formatScoreDisplay,
  getComponentBadgeStyle,
  getPredicateBadgeStyle,
  parseClipboardMatrix,
  parseScoreText,
  type ComputedStudentPreview,
} from "./gradebook-math";
import { WeightFormulaBar } from "./weight-formula-bar";
import {
  ColumnEditorModal,
  GenerateDescriptionsModal,
  SyncCbtModal,
  SyncLmsModal,
} from "./gradebook-dialogs";
import { CompetencyDrawer } from "./competency-drawer";
import { LearnerGradebookView } from "./learner-gradebook-view";

type WeightedGradebookPanelProps = {
  taId: string;
  canManage: boolean;
  isLearner?: boolean;
  schoolId?: string | null;
  isSuperAdmin?: boolean;
  isAdmin?: boolean;
};

const COMPONENT_ORDER: GradebookComponent[] = ["formatif", "sumatif", "sas_sat"];

const COMPONENT_GROUP_STYLES: Record<
  GradebookComponent,
  { headerBg: string; headerText: string; subBg: string }
> = {
  formatif: {
    headerBg: "bg-sky-50/95 border-sky-200",
    headerText: "text-sky-900",
    subBg: "bg-sky-50/40",
  },
  sumatif: {
    headerBg: "bg-indigo-50/95 border-indigo-200",
    headerText: "text-indigo-900",
    subBg: "bg-indigo-50/40",
  },
  sas_sat: {
    headerBg: "bg-violet-50/95 border-violet-200",
    headerText: "text-violet-900",
    subBg: "bg-violet-50/40",
  },
};

function cellKey(studentId: string, columnId: string): string {
  return `${studentId}:${columnId}`;
}

export function WeightedGradebookPanel({
  taId,
  canManage,
  isLearner = false,
  schoolId,
  isSuperAdmin = false,
  isAdmin = false,
}: WeightedGradebookPanelProps) {
  const queryClient = useQueryClient();
  const { showToast } = useToast();

  // Search & UI dialogs
  const [searchQuery, setSearchQuery] = useState("");
  const [columnModalOpen, setColumnModalOpen] = useState(false);
  const [editingColumn, setEditingColumn] = useState<GradebookColumn | null>(null);
  const [syncLmsOpen, setSyncLmsOpen] = useState(false);
  const [syncCbtOpen, setSyncCbtOpen] = useState(false);
  const [genDescOpen, setGenDescOpen] = useState(false);
  const [drawerStudentId, setDrawerStudentId] = useState<string | null>(null);
  const [expandedMobileIds, setExpandedMobileIds] = useState<Set<string>>(new Set());

  // Optimistic score draft & debounced bulk autosave state
  const [draftTextByCell, setDraftTextByCell] = useState<Record<string, string>>({});
  const [invalidCells, setInvalidCells] = useState<Record<string, string>>({});
  const [errorCells, setErrorCells] = useState<Set<string>>(new Set());
  const [autosaveStatus, setAutosaveStatus] = useState<AutosaveState>("idle");

  const pendingEntriesRef = useRef<Map<string, BulkScoreEntry>>(new Map());
  const failedEntriesRef = useRef<BulkScoreEntry[]>([]);
  const flushTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const inFlightRef = useRef(false);
  const cellRefs = useRef<Map<string, HTMLInputElement>>(new Map());

  const gradebookQueryKey = useMemo(() => ["gradebook-classroom", taId] as const, [taId]);

  const gradebookQuery = useQuery({
    queryKey: gradebookQueryKey,
    enabled: Boolean(taId),
    queryFn: async () =>
      (
        await api.get<ClassroomGradebookResponse>(
          `/gradebook/classrooms/${encodeURIComponent(taId)}`,
        )
      ).data.data,
  });

  const gb = gradebookQuery.data ?? null;
  const effectiveIsLearner = isLearner || Boolean(gb?.is_learner_view);
  const effectiveCanManage = canManage && !effectiveIsLearner;

  // Fetch TP / Learning Objective catalog for badges, drawer, and column editor
  const subjectsQuery = useQuery({
    queryKey: [
      "gradebook-subjects-catalog",
      schoolId ?? gb?.teaching_assignment.school_id ?? "",
      isSuperAdmin ? "sa" : "std",
    ],
    enabled: Boolean(gb && !effectiveIsLearner),
    staleTime: 5 * 60 * 1000,
    queryFn: async () => {
      const sid = schoolId ?? gb?.teaching_assignment.school_id ?? "";
      const qs = isSuperAdmin && sid ? `&school_id=${encodeURIComponent(sid)}` : "";
      return (await api.get<ListResponse<SubjectItem>>(`/subjects?offset=0&limit=500${qs}`)).data
        .data ?? [];
    },
  });

  const tpCatalog = useMemo(
    () =>
      buildLearningObjectiveCatalog(
        subjectsQuery.data ?? [],
        gb?.teaching_assignment.subject_id ?? null,
      ),
    [subjectsQuery.data, gb?.teaching_assignment.subject_id],
  );

  // Warn before accidental navigation when edits are pending/in-flight
  useEffect(() => {
    const handleBeforeUnload = (event: BeforeUnloadEvent) => {
      if (pendingEntriesRef.current.size > 0 || inFlightRef.current || autosaveStatus === "saving") {
        event.preventDefault();
        event.returnValue = "";
      }
    };
    window.addEventListener("beforeunload", handleBeforeUnload);
    return () => window.removeEventListener("beforeunload", handleBeforeUnload);
  }, [autosaveStatus]);

  // Cleanup timer on unmount
  useEffect(() => {
    return () => {
      if (flushTimerRef.current) {
        clearTimeout(flushTimerRef.current);
      }
    };
  }, []);

  const invalidateGradebook = useCallback(() => {
    void queryClient.invalidateQueries({ queryKey: gradebookQueryKey });
  }, [queryClient, gradebookQueryKey]);

  // Order columns by component (Formatif -> Sumatif -> SAS/SAT) then sort_order
  const orderedColumns = useMemo(() => {
    if (!gb) return [];
    const orderRank: Record<GradebookComponent, number> = {
      formatif: 1,
      sumatif: 2,
      sas_sat: 3,
    };
    return [...gb.columns].sort((a, b) => {
      const ra = orderRank[a.component] ?? 99;
      const rb = orderRank[b.component] ?? 99;
      if (ra !== rb) return ra - rb;
      if (a.sort_order !== b.sort_order) return a.sort_order - b.sort_order;
      return a.id.localeCompare(b.id);
    });
  }, [gb]);

  const columnGroups = useMemo(() => {
    return COMPONENT_ORDER.map((comp) => ({
      component: comp,
      columns: orderedColumns.filter((c) => c.component === comp),
    })).filter((g) => g.columns.length > 0);
  }, [orderedColumns]);

  // Server score lookup map: `${studentId}:${columnId}` -> GradebookScore
  const serverScoreMap = useMemo(() => {
    const m = new Map<string, GradebookScore>();
    if (!gb) return m;
    for (const st of gb.students) {
      for (const sc of st.scores) {
        m.set(cellKey(st.student_id, sc.column_id), sc);
      }
    }
    return m;
  }, [gb]);

  // Filter visible students by search query
  const visibleStudents = useMemo(() => {
    if (!gb) return [];
    const q = searchQuery.trim().toLowerCase();
    if (!q) return gb.students;
    return gb.students.filter(
      (st) =>
        st.student_name.toLowerCase().includes(q) ||
        (st.nis ?? "").toLowerCase().includes(q) ||
        (st.nisn ?? "").toLowerCase().includes(q),
    );
  }, [gb, searchQuery]);

  const hasAnyLockedStudents = useMemo(
    () => Boolean(gb?.students.some((s) => s.report_locked)),
    [gb?.students],
  );

  // Instant weighted preview per student merging server scores + live optimistic drafts
  const previewByStudentId = useMemo(() => {
    const map = new Map<string, ComputedStudentPreview>();
    if (!gb) return map;
    for (const st of gb.students) {
      const rawMap = new Map<string, number | null>();
      for (const col of orderedColumns) {
        const key = cellKey(st.student_id, col.id);
        if (Object.prototype.hasOwnProperty.call(draftTextByCell, key)) {
          const parsed = parseScoreText(draftTextByCell[key]);
          if (parsed.kind === "number" && parsed.value >= 0 && parsed.value <= col.max_score) {
            rawMap.set(col.id, parsed.value);
          } else if (parsed.kind === "empty") {
            rawMap.set(col.id, null);
          } else {
            const fallback = serverScoreMap.get(key)?.raw_score ?? null;
            rawMap.set(col.id, fallback);
          }
        } else {
          rawMap.set(col.id, serverScoreMap.get(key)?.raw_score ?? null);
        }
      }
      map.set(
        st.student_id,
        computeStudentWeightedPreview(gb.weight_config, orderedColumns, rawMap),
      );
    }
    return map;
  }, [gb, orderedColumns, draftTextByCell, serverScoreMap]);

  // Execute bulk upsert mutation with optimistic cache update & clean rollback on 402/423/error
  const flushBulkScores = useCallback(
    async (explicitBatch?: BulkScoreEntry[]) => {
      if (inFlightRef.current && !explicitBatch) return;

      const batch = explicitBatch ?? Array.from(pendingEntriesRef.current.values());
      if (batch.length === 0) return;

      if (!explicitBatch) {
        pendingEntriesRef.current.clear();
      }
      inFlightRef.current = true;
      setAutosaveStatus("saving");

      const batchKeys = new Set(batch.map((b) => cellKey(b.student_id, b.column_id)));
      setErrorCells((prev) => {
        if (prev.size === 0) return prev;
        const next = new Set(prev);
        for (const k of batchKeys) next.delete(k);
        return next;
      });

      try {
        const payload: BulkUpsertScoresPayload = {
          scores: batch,
          strict: false,
        };
        const res = (
          await api.put<BulkUpsertScoresResponse>(
            `/gradebook/classrooms/${encodeURIComponent(taId)}/scores/bulk`,
            payload,
          )
        ).data;

        const lockedSet = new Set(res.locked_student_ids ?? []);
        const finalByStudent = new Map(
          (res.final_grades ?? []).map((fg) => [fg.student_id, fg]),
        );

        // Merge server-confirmed scores & finals directly into React Query cache
        queryClient.setQueryData<ClassroomGradebookData>(gradebookQueryKey, (old) => {
          if (!old) return old;
          const colMap = new Map(old.columns.map((c) => [c.id, c]));
          const entryMap = new Map(batch.map((e) => [cellKey(e.student_id, e.column_id), e]));

          const nextStudents: GradebookStudentRow[] = old.students.map((st) => {
            if (lockedSet.has(st.student_id)) {
              return { ...st, report_locked: true };
            }
            let touched = false;
            const scoreMap = new Map(st.scores.map((sc) => [sc.column_id, sc]));
            for (const col of old.columns) {
              const entry = entryMap.get(cellKey(st.student_id, col.id));
              if (!entry) continue;
              touched = true;
              const existing = scoreMap.get(col.id);
              const maxScore = colMap.get(col.id)?.max_score ?? 100;
              const norm =
                entry.raw_score === null
                  ? null
                  : Math.round(Math.max(0, Math.min(100, (entry.raw_score / maxScore) * 100)) * 100) /
                    100;
              scoreMap.set(col.id, {
                id: existing?.id ?? `local-${st.student_id}-${col.id}`,
                school_id: old.teaching_assignment.school_id,
                column_id: col.id,
                student_id: st.student_id,
                raw_score: entry.raw_score,
                normalized_score: norm,
                is_manual_override:
                  (colMap.get(col.id)?.source_type ?? "manual") !== "manual",
                notes: entry.notes ?? existing?.notes,
              });
            }
            const nextFg = finalByStudent.get(st.student_id) ?? st.final_grade;
            if (!touched && !finalByStudent.has(st.student_id)) return st;
            return {
              ...st,
              scores: Array.from(scoreMap.values()),
              final_grade: nextFg,
            };
          });

          return {
            ...old,
            students: nextStudents,
          };
        });

        // Clear confirmed entries from draftTextByCell (unless edited again while in-flight)
        setDraftTextByCell((prev) => {
          const next = { ...prev };
          for (const entry of batch) {
            const k = cellKey(entry.student_id, entry.column_id);
            if (!pendingEntriesRef.current.has(k)) {
              delete next[k];
            }
          }
          return next;
        });

        failedEntriesRef.current = [];
        if (res.locked_count > 0) {
          showToast(
            `${res.saved_count} nilai tersimpan. ${res.locked_count} siswa terkunci rapor final dilewati.`,
            "warning",
          );
        }

        if (pendingEntriesRef.current.size > 0) {
          inFlightRef.current = false;
          void flushBulkScores();
          return;
        }
        setAutosaveStatus("saved");
      } catch (err) {
        const status = getApiErrorStatus(err);
        const data = getApiErrorData(err);
        const msg = getApiErrorMessage(err, "Gagal menyimpan perubahan nilai.");

        if (status === 423 || status === 402) {
          // Strict clean rollback to last server state on 423 Locked or 402 Subscription Expired
          setDraftTextByCell((prev) => {
            const next = { ...prev };
            for (const entry of batch) {
              delete next[cellKey(entry.student_id, entry.column_id)];
            }
            return next;
          });
          failedEntriesRef.current = [];
          setAutosaveStatus(status === 423 ? "locked" : "error");
          showToast(
            status === 423
              ? `Perubahan dibatalkan: ${
                  typeof data?.locked_count === "number"
                    ? `${data.locked_count} siswa rapor final terkunci (423).`
                    : msg
                }`
              : msg,
            status === 423 ? "warning" : "error",
          );
          invalidateGradebook();
        } else {
          // Transient error: keep batch for 1-click retry & roll back visual cells or mark rose
          failedEntriesRef.current = batch;
          setErrorCells((prev) => {
            const next = new Set(prev);
            for (const k of batchKeys) next.add(k);
            return next;
          });
          setAutosaveStatus("error");
          showToast(msg, "error");
        }
      } finally {
        inFlightRef.current = false;
      }
    },
    [gradebookQueryKey, invalidateGradebook, queryClient, showToast, taId],
  );

  const scheduleFlush = useCallback(
    (delayMs = 550) => {
      if (flushTimerRef.current) {
        clearTimeout(flushTimerRef.current);
      }
      setAutosaveStatus("saving");
      flushTimerRef.current = setTimeout(() => {
        flushTimerRef.current = null;
        void flushBulkScores();
      }, delayMs);
    },
    [flushBulkScores],
  );

  const handleRetryFailed = useCallback(() => {
    if (failedEntriesRef.current.length > 0) {
      const retryBatch = [...failedEntriesRef.current];
      void flushBulkScores(retryBatch);
    } else if (pendingEntriesRef.current.size > 0) {
      void flushBulkScores();
    } else {
      invalidateGradebook();
    }
  }, [flushBulkScores, invalidateGradebook]);

  const handleCellChange = useCallback(
    (student: GradebookStudentRow, col: GradebookColumn, rawText: string) => {
      if (!effectiveCanManage || student.report_locked) return;
      const key = cellKey(student.student_id, col.id);

      setDraftTextByCell((prev) => ({ ...prev, [key]: rawText }));

      const parsed = parseScoreText(rawText);
      if (parsed.kind === "invalid") {
        setInvalidCells((prev) => ({ ...prev, [key]: "Masukkan angka valid" }));
        pendingEntriesRef.current.delete(key);
        return;
      }
      if (parsed.kind === "number" && (parsed.value < 0 || parsed.value > col.max_score)) {
        setInvalidCells((prev) => ({
          ...prev,
          [key]: `Rentang 0–${formatScoreDisplay(col.max_score, 2)}`,
        }));
        pendingEntriesRef.current.delete(key);
        return;
      }

      setInvalidCells((prev) => {
        if (!prev[key]) return prev;
        const next = { ...prev };
        delete next[key];
        return next;
      });

      const nextRaw = parsed.kind === "empty" ? null : parsed.value;
      const serverRaw = serverScoreMap.get(key)?.raw_score ?? null;
      if (nextRaw === serverRaw && !pendingEntriesRef.current.has(key)) {
        return;
      }

      pendingEntriesRef.current.set(key, {
        column_id: col.id,
        student_id: student.student_id,
        raw_score: nextRaw,
      });
      scheduleFlush(550);
    },
    [effectiveCanManage, scheduleFlush, serverScoreMap],
  );

  // Focus helper for spreadsheet keyboard navigation
  const focusCell = useCallback(
    (targetRow: number, targetCol: number, rowDirection: 1 | -1 | 0 = 0) => {
      if (visibleStudents.length === 0 || orderedColumns.length === 0) return;
      const col = Math.max(0, Math.min(orderedColumns.length - 1, targetCol));
      let row = Math.max(0, Math.min(visibleStudents.length - 1, targetRow));

      // Skip report_locked rows when stepping vertically so typing flows uninterrupted
      if (rowDirection !== 0) {
        while (
          row >= 0 &&
          row < visibleStudents.length &&
          visibleStudents[row]?.report_locked
        ) {
          row += rowDirection;
        }
        if (row < 0 || row >= visibleStudents.length) return;
      }

      const input = cellRefs.current.get(`${row}:${col}`);
      if (input && !input.disabled) {
        input.focus();
        input.select();
      }
    },
    [orderedColumns.length, visibleStudents],
  );

  const handleCellKeyDown = useCallback(
    (
      e: KeyboardEvent<HTMLInputElement>,
      rowIdx: number,
      colIdx: number,
      student: GradebookStudentRow,
      col: GradebookColumn,
    ) => {
      if (e.altKey || e.ctrlKey || e.metaKey) return;

      if (e.key === "ArrowDown") {
        e.preventDefault();
        focusCell(rowIdx + 1, colIdx, 1);
        return;
      }
      if (e.key === "ArrowUp") {
        e.preventDefault();
        focusCell(rowIdx - 1, colIdx, -1);
        return;
      }
      if (e.key === "Enter") {
        e.preventDefault();
        if (e.shiftKey) {
          focusCell(rowIdx - 1, colIdx, -1);
        } else {
          focusCell(rowIdx + 1, colIdx, 1);
        }
        return;
      }
      if (e.key === "ArrowRight") {
        const el = e.currentTarget;
        const atEnd =
          el.selectionStart === null ||
          el.selectionEnd === null ||
          (el.selectionStart === 0 && el.selectionEnd === el.value.length) ||
          el.selectionStart === el.value.length;
        if (atEnd && colIdx + 1 < orderedColumns.length) {
          e.preventDefault();
          focusCell(rowIdx, colIdx + 1, 0);
        }
        return;
      }
      if (e.key === "ArrowLeft") {
        const el = e.currentTarget;
        const atStart =
          el.selectionStart === null ||
          el.selectionEnd === null ||
          (el.selectionStart === 0 && el.selectionEnd === el.value.length) ||
          el.selectionStart === 0;
        if (atStart && colIdx - 1 >= 0) {
          e.preventDefault();
          focusCell(rowIdx, colIdx - 1, 0);
        }
        return;
      }
      if (e.key === "Tab") {
        e.preventDefault();
        if (e.shiftKey) {
          if (colIdx > 0) {
            focusCell(rowIdx, colIdx - 1, 0);
          } else if (rowIdx > 0) {
            focusCell(rowIdx - 1, orderedColumns.length - 1, -1);
          }
        } else {
          if (colIdx + 1 < orderedColumns.length) {
            focusCell(rowIdx, colIdx + 1, 0);
          } else if (rowIdx + 1 < visibleStudents.length) {
            focusCell(rowIdx + 1, 0, 1);
          }
        }
        return;
      }
      if (e.key === "Escape") {
        e.preventDefault();
        const key = cellKey(student.student_id, col.id);
        setDraftTextByCell((prev) => {
          if (!Object.prototype.hasOwnProperty.call(prev, key)) return prev;
          const next = { ...prev };
          delete next[key];
          return next;
        });
        setInvalidCells((prev) => {
          if (!prev[key]) return prev;
          const next = { ...prev };
          delete next[key];
          return next;
        });
        pendingEntriesRef.current.delete(key);
        e.currentTarget.blur();
      }
    },
    [focusCell, orderedColumns.length, visibleStudents.length],
  );

  // Excel / Google Sheets multi-cell TSV paste directly into the matrix
  const handleCellPaste = useCallback(
    (e: ClipboardEvent<HTMLInputElement>, startRowIdx: number, startColIdx: number) => {
      if (!effectiveCanManage) return;
      const rawText = e.clipboardData.getData("text/plain");
      if (!rawText) return;
      // Only intercept multi-cell (tab or newline) pastes; single value paste stays native
      if (!rawText.includes("\t") && !rawText.includes("\n") && !rawText.includes("\r")) {
        return;
      }

      e.preventDefault();
      const matrix = parseClipboardMatrix(rawText);
      if (matrix.length === 0) return;

      const draftUpdates: Record<string, string> = {};
      let appliedCount = 0;
      let skippedLocked = 0;
      let invalidCount = 0;
      let overflowCount = 0;

      for (let r = 0; r < matrix.length; r++) {
        const targetRowIdx = startRowIdx + r;
        const student = visibleStudents[targetRowIdx];
        if (!student) {
          overflowCount += matrix[r].length;
          continue;
        }
        if (student.report_locked) {
          skippedLocked += 1;
          continue;
        }

        const rowCells = matrix[r];
        for (let c = 0; c < rowCells.length; c++) {
          const targetColIdx = startColIdx + c;
          const col = orderedColumns[targetColIdx];
          if (!col) {
            overflowCount += 1;
            continue;
          }
          const cellText = rowCells[c];
          const parsed = parseScoreText(cellText);
          if (parsed.kind === "invalid") {
            invalidCount += 1;
            continue;
          }
          if (parsed.kind === "number" && (parsed.value < 0 || parsed.value > col.max_score)) {
            invalidCount += 1;
            continue;
          }

          const key = cellKey(student.student_id, col.id);
          const nextVal = parsed.kind === "empty" ? null : parsed.value;
          draftUpdates[key] = nextVal === null ? "" : formatRawInput(nextVal);
          pendingEntriesRef.current.set(key, {
            column_id: col.id,
            student_id: student.student_id,
            raw_score: nextVal,
          });
          appliedCount += 1;
        }
      }

      if (appliedCount > 0) {
        setDraftTextByCell((prev) => ({ ...prev, ...draftUpdates }));
        setInvalidCells((prev) => {
          const next = { ...prev };
          for (const k of Object.keys(draftUpdates)) {
            delete next[k];
          }
          return next;
        });
        scheduleFlush(180);
      }

      const parts: string[] = [];
      if (appliedCount > 0) parts.push(`${appliedCount} nilai ditempel`);
      if (skippedLocked > 0) parts.push(`${skippedLocked} siswa rapor terkunci dilewati`);
      if (invalidCount > 0) parts.push(`${invalidCount} sel tidak valid/melebihi skor maks`);
      if (overflowCount > 0) parts.push(`${overflowCount} sel melebihi batas tabel`);

      if (parts.length > 0) {
        showToast(
          parts.join(" · "),
          skippedLocked > 0 || invalidCount > 0 ? "warning" : "success",
        );
      }
    },
    [effectiveCanManage, orderedColumns, scheduleFlush, showToast, visibleStudents],
  );

  const toggleMobileStudent = (studentId: string) => {
    setExpandedMobileIds((prev) => {
      const next = new Set(prev);
      if (next.has(studentId)) next.delete(studentId);
      else next.add(studentId);
      return next;
    });
  };

  // --- Loading & Error states ---
  if (gradebookQuery.isLoading) {
    return (
      <div className="space-y-4">
        <div className="h-14 animate-pulse rounded-2xl border border-[#E7DFD3] bg-white" />
        <GradeTableContainer>
          <GradeTableSkeleton rows={8} columns={6} />
        </GradeTableContainer>
      </div>
    );
  }

  if (gradebookQuery.isError || !gb) {
    const msg = getApiErrorMessage(gradebookQuery.error, "Gagal memuat Buku Nilai berbobot.");
    return (
      <div className="rounded-2xl border border-rose-200 bg-rose-50 px-6 py-10 text-center">
        <AlertCircle className="mx-auto size-7 text-rose-600" />
        <p className="mt-2 text-sm font-bold text-rose-900">Gagal Memuat Buku Nilai</p>
        <p className="mt-1 text-xs text-rose-700">{msg}</p>
        <button
          type="button"
          onClick={() => void gradebookQuery.refetch()}
          className="mt-4 inline-flex min-h-10 items-center rounded-xl bg-rose-700 px-4 py-2 text-xs font-semibold text-white hover:bg-rose-800"
        >
          Muat Ulang
        </button>
      </div>
    );
  }

  // --- Learner / Parent Read-Only View ---
  if (effectiveIsLearner) {
    return <LearnerGradebookView data={gb} tpById={tpCatalog.byId} />;
  }

  const is2DP = gb.weight_config.rounding_mode === "half_up_2dp";
  const drawerStudent = drawerStudentId
    ? gb.students.find((s) => s.student_id === drawerStudentId) ?? null
    : null;
  const drawerPreview = drawerStudent
    ? previewByStudentId.get(drawerStudent.student_id)
    : undefined;

  const getCellDisplayValue = (studentId: string, colId: string): string => {
    const key = cellKey(studentId, colId);
    if (Object.prototype.hasOwnProperty.call(draftTextByCell, key)) {
      return draftTextByCell[key];
    }
    return formatRawInput(serverScoreMap.get(key)?.raw_score ?? null);
  };

  return (
    <div className="space-y-4">
      {/* 1. Weight Formula Bar */}
      <WeightFormulaBar
        taId={taId}
        academicYearId={gb.teaching_assignment.academic_year_id}
        semesterId={gb.teaching_assignment.semester_id}
        schoolId={schoolId ?? gb.teaching_assignment.school_id}
        isSuperAdmin={isSuperAdmin}
        isAdmin={isAdmin}
        canManage={effectiveCanManage}
        weightConfig={gb.weight_config}
        weightSource={gb.weight_source}
        hasLockedStudents={hasAnyLockedStudents}
        onUpdated={invalidateGradebook}
      />

      {/* 2. Action Toolbar */}
      <div className="flex flex-col gap-3 rounded-2xl border border-[#E7DFD3] bg-white p-3.5 lg:flex-row lg:items-center lg:justify-between">
        <div className="flex flex-wrap items-center gap-2.5">
          <div className="relative min-w-[200px] flex-1 sm:max-w-xs">
            <Search className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-slate-400" />
            <input
              type="search"
              value={searchQuery}
              onChange={(e) => setSearchQuery(e.target.value)}
              placeholder="Cari nama atau NIS siswa..."
              aria-label="Cari siswa di buku nilai"
              className="min-h-9 w-full rounded-xl border border-slate-200 bg-slate-50/70 py-1.5 pr-3 pl-9 text-xs text-slate-900 placeholder:text-slate-400 focus:border-[#C2410C] focus:bg-white focus:outline-none"
            />
          </div>

          <span className="text-xs font-medium text-slate-500 tabular-nums">
            {visibleStudents.length} siswa · {orderedColumns.length} kolom
          </span>

          {effectiveCanManage && (
            <AutosaveStatus
              status={autosaveStatus}
              showText
              onRetry={handleRetryFailed}
              onReload={invalidateGradebook}
            />
          )}
        </div>

        {effectiveCanManage && (
          <div className="flex flex-wrap items-center gap-2">
            <button
              type="button"
              onClick={() => {
                setEditingColumn(null);
                setColumnModalOpen(true);
              }}
              className="inline-flex min-h-9 items-center gap-1.5 rounded-xl bg-[#C2410C] px-3 py-1.5 text-xs font-semibold text-white transition hover:bg-[#9A3412]"
            >
              <Plus className="size-3.5" />
              Tambah Kolom
            </button>
            <button
              type="button"
              onClick={() => setSyncLmsOpen(true)}
              className="inline-flex min-h-9 items-center gap-1.5 rounded-xl border border-sky-200 bg-sky-50 px-3 py-1.5 text-xs font-semibold text-sky-900 transition hover:bg-sky-100"
            >
              <ClipboardCheck className="size-3.5 text-sky-700" />
              Tarik Nilai Tugas
            </button>
            <button
              type="button"
              onClick={() => setSyncCbtOpen(true)}
              className="inline-flex min-h-9 items-center gap-1.5 rounded-xl border border-indigo-200 bg-indigo-50 px-3 py-1.5 text-xs font-semibold text-indigo-900 transition hover:bg-indigo-100"
            >
              <FileCheck2 className="size-3.5 text-indigo-700" />
              Tarik Nilai CBT
            </button>
            <button
              type="button"
              onClick={() => setGenDescOpen(true)}
              className="inline-flex min-h-9 items-center gap-1.5 rounded-xl border border-slate-300 bg-white px-3 py-1.5 text-xs font-semibold text-slate-800 transition hover:bg-slate-50"
            >
              <FileText className="size-3.5 text-[#C2410C]" />
              Generate Deskripsi
            </button>
          </div>
        )}
      </div>

      {/* Keyboard & Paste ergonomics hint bar (desktop only) */}
      {effectiveCanManage && orderedColumns.length > 0 && visibleStudents.length > 0 && (
        <div className="hidden items-center justify-between gap-3 rounded-xl border border-slate-200/80 bg-slate-50/70 px-3.5 py-2 text-[11px] text-slate-600 md:flex">
          <div className="flex items-center gap-2">
            <Keyboard className="size-3.5 shrink-0 text-slate-500" />
            <span>
              Navigasi cepat:{" "}
              <kbd className="rounded border border-slate-300 bg-white px-1 py-0.5 font-mono text-[10px] text-slate-800">
                ↑ ↓ ← →
              </kbd>{" "}
              <kbd className="rounded border border-slate-300 bg-white px-1 py-0.5 font-mono text-[10px] text-slate-800">
                Enter
              </kbd>{" "}
              <kbd className="rounded border border-slate-300 bg-white px-1 py-0.5 font-mono text-[10px] text-slate-800">
                Tab
              </kbd>{" "}
              · Tempel langsung dari Excel / Google Sheets (
              <kbd className="rounded border border-slate-300 bg-white px-1 py-0.5 font-mono text-[10px] text-slate-800">
                Ctrl+V
              </kbd>
              ).
            </span>
          </div>
          {hasAnyLockedStudents && (
            <span className="inline-flex items-center gap-1 font-semibold text-amber-800">
              <LockKeyhole className="size-3" />
              Baris berikon gembok adalah rapor final (423 Locked)
            </span>
          )}
        </div>
      )}

      {/* 3. Empty States or Score Matrix */}
      {gb.students.length === 0 ? (
        <div className="rounded-2xl border border-[#E7DFD3] bg-white">
          <GradeEmptyState
            title="Belum ada siswa terdaftar di rombel ini"
            description="Pastikan siswa telah dimasukkan ke rombel dan semester aktif sebelum mengisi Buku Nilai."
          />
        </div>
      ) : orderedColumns.length === 0 ? (
        <div className="rounded-2xl border border-[#E7DFD3] bg-white">
          <GradeEmptyState
            title="Belum ada kolom penilaian"
            description="Tambahkan kolom manual (UH, Praktik, SAS/SAT) atau tarik nilai dari Tugas LMS dan Kuis CBT yang sudah dinilai."
            actionLabel={effectiveCanManage ? "+ Tambah Kolom Pertama" : undefined}
            onAction={
              effectiveCanManage
                ? () => {
                    setEditingColumn(null);
                    setColumnModalOpen(true);
                  }
                : undefined
            }
          />
        </div>
      ) : (
        <>
          {/* Mobile Responsive Fallback Cards (< md, zero page overflow on 360px+) */}
          <div className="space-y-3 md:hidden">
            {visibleStudents.map((st, idx) => {
              const preview = previewByStudentId.get(st.student_id);
              const isExpanded = expandedMobileIds.has(st.student_id);
              const fg = st.final_grade;
              const hasDesc = Boolean(
                (fg?.final_description && fg.final_description.trim()) ||
                  (fg?.generated_description && fg.generated_description.trim()),
              );
              const displayFinal =
                preview?.displayFinalScore ??
                (is2DP
                  ? fg?.final_score ?? null
                  : fg?.final_score_rounded ?? fg?.final_score ?? null);
              const displayPred = preview?.predicate ?? fg?.predicate ?? null;
              const incomplete = preview?.incompleteComponents ?? st.incomplete_components ?? [];

              return (
                <div
                  key={st.student_id}
                  className={`rounded-2xl border p-4 ${
                    st.report_locked
                      ? "border-amber-200 bg-amber-50/40"
                      : "border-[#E7DFD3] bg-white"
                  }`}
                >
                  <div className="flex items-start justify-between gap-2">
                    <div className="min-w-0">
                      <div className="flex items-center gap-1.5">
                        <span className="text-xs font-semibold text-slate-400 tabular-nums">
                          {idx + 1}.
                        </span>
                        <h3 className="truncate text-sm font-bold text-slate-900">
                          {st.student_name}
                        </h3>
                        {st.report_locked && (
                          <LockKeyhole
                            className="size-3.5 shrink-0 text-amber-700"
                            aria-label="Rapor final terkunci"
                          />
                        )}
                      </div>
                      <p className="mt-0.5 text-[11px] text-slate-500 tabular-nums">
                        {st.nis ? `NIS ${st.nis}` : "Tanpa NIS"}
                      </p>
                    </div>

                    <div className="flex shrink-0 items-center gap-1.5 tabular-nums">
                      <span className="text-base font-bold text-slate-900">
                        {formatScoreDisplay(displayFinal, is2DP ? 2 : 0)}
                      </span>
                      {displayPred && (
                        <span
                          className={`inline-flex rounded-md border px-1.5 py-0.5 text-[11px] font-bold ${getPredicateBadgeStyle(
                            displayPred,
                          )}`}
                        >
                          {displayPred}
                        </span>
                      )}
                    </div>
                  </div>

                  <div className="mt-3 grid grid-cols-3 gap-2 rounded-xl bg-slate-50 p-2 text-center text-[11px] tabular-nums">
                    <div>
                      <p className="text-slate-500">Formatif</p>
                      <p className="font-bold text-slate-900">
                        {formatScoreDisplay(preview?.formatifAvg ?? fg?.formatif_avg, 2)}
                      </p>
                    </div>
                    <div>
                      <p className="text-slate-500">Sumatif</p>
                      <p className="font-bold text-slate-900">
                        {formatScoreDisplay(preview?.sumatifAvg ?? fg?.sumatif_avg, 2)}
                      </p>
                    </div>
                    <div>
                      <p className="text-slate-500">SAS/SAT</p>
                      <p className="font-bold text-slate-900">
                        {formatScoreDisplay(preview?.sasSatAvg ?? fg?.sas_sat_avg, 2)}
                      </p>
                    </div>
                  </div>

                  {incomplete.length > 0 && (
                    <p className="mt-2 text-[11px] font-medium text-amber-800">
                      Belum lengkap: {incomplete.map((c) => GRADEBOOK_COMPONENT_SHORT[c]).join(", ")}
                    </p>
                  )}

                  <div className="mt-3 flex items-center justify-between gap-2 border-t border-slate-100 pt-2.5">
                    <button
                      type="button"
                      onClick={() => toggleMobileStudent(st.student_id)}
                      className="inline-flex min-h-9 items-center gap-1 rounded-xl border border-[#E7DFD3] bg-white px-3 py-1.5 text-xs font-semibold text-slate-700"
                    >
                      {isExpanded ? (
                        <>
                          Tutup Nilai <ChevronUp className="size-3.5" />
                        </>
                      ) : (
                        <>
                          Input Nilai ({orderedColumns.length}) <ChevronDown className="size-3.5" />
                        </>
                      )}
                    </button>

                    <button
                      type="button"
                      onClick={() => setDrawerStudentId(st.student_id)}
                      className={`inline-flex min-h-9 items-center gap-1 rounded-xl border px-3 py-1.5 text-xs font-semibold ${
                        hasDesc
                          ? "border-emerald-200 bg-emerald-50 text-emerald-800"
                          : "border-[#E7DFD3] bg-white text-slate-700"
                      }`}
                    >
                      <BookOpenCheck className="size-3.5" />
                      Deskripsi
                    </button>
                  </div>

                  {isExpanded && (
                    <div className="mt-3 space-y-2 border-t border-slate-100 pt-3">
                      {orderedColumns.map((col) => {
                        const key = cellKey(st.student_id, col.id);
                        const val = getCellDisplayValue(st.student_id, col.id);
                        const invMsg = invalidCells[key];
                        return (
                          <div
                            key={col.id}
                            className="flex items-center justify-between gap-2 text-xs"
                          >
                            <div className="min-w-0 flex-1">
                              <span
                                className={`mr-1.5 inline-flex rounded border px-1.5 py-0.5 text-[10px] font-bold ${getComponentBadgeStyle(
                                  col.component,
                                )}`}
                              >
                                {GRADEBOOK_COMPONENT_SHORT[col.component]}
                              </span>
                              <span className="font-medium text-slate-800">{col.title}</span>
                              <span className="ml-1 text-[10px] text-slate-500 tabular-nums">
                                (/{formatScoreDisplay(col.max_score, 2)})
                              </span>
                              {invMsg && (
                                <p className="text-[10px] font-semibold text-rose-700">{invMsg}</p>
                              )}
                            </div>
                            <input
                              type="text"
                              inputMode="decimal"
                              disabled={!effectiveCanManage || st.report_locked}
                              value={val}
                              onChange={(e) => handleCellChange(st, col, e.target.value)}
                              aria-label={`${col.title} untuk ${st.student_name}`}
                              className={`min-h-10 w-20 rounded-lg border px-2 py-1 text-right text-sm font-semibold tabular-nums focus:outline-none disabled:cursor-not-allowed disabled:bg-amber-50/70 disabled:text-slate-500 ${
                                invMsg
                                  ? "border-rose-400 bg-rose-50 text-rose-900"
                                  : "border-slate-300 bg-white text-slate-900 focus:border-[#C2410C]"
                              }`}
                            />
                          </div>
                        );
                      })}
                    </div>
                  )}
                </div>
              );
            })}
          </div>

          {/* Desktop / Tablet High-Speed Keyboard Score Matrix (md+) */}
          <div className="hidden md:block">
            <GradeTableContainer className="max-h-[calc(100vh-19rem)]">
              <table className="w-full border-separate border-spacing-0 text-left text-xs">
                <thead>
                  {/* Row 1: Component Group Headers */}
                  <tr>
                    <th
                      rowSpan={2}
                      className="sticky top-0 left-0 z-30 min-w-[210px] max-w-[240px] border-r border-b border-[#E7DFD3] bg-white/95 px-3.5 py-2.5 align-bottom font-bold text-slate-800 backdrop-blur"
                    >
                      Siswa ({visibleStudents.length})
                    </th>

                    {columnGroups.map((group) => {
                      const style = COMPONENT_GROUP_STYLES[group.component];
                      const weightPct =
                        group.component === "formatif"
                          ? gb.weight_config.formatif_weight
                          : group.component === "sumatif"
                            ? gb.weight_config.sumatif_weight
                            : gb.weight_config.sas_sat_weight;
                      return (
                        <th
                          key={group.component}
                          colSpan={group.columns.length}
                          className={`sticky top-0 z-20 h-8 border-r border-b px-2.5 py-1.5 text-center text-[11px] font-bold tracking-wide uppercase backdrop-blur ${style.headerBg} ${style.headerText}`}
                        >
                          <span className="tabular-nums">
                            {GRADEBOOK_COMPONENT_SHORT[group.component]} ({weightPct}%)
                          </span>
                        </th>
                      );
                    })}

                    <th
                      colSpan={6}
                      className="sticky top-0 z-20 h-8 border-b border-slate-200 bg-slate-100/95 px-2.5 py-1.5 text-center text-[11px] font-bold tracking-wide text-slate-800 uppercase backdrop-blur"
                    >
                      Ringkasan Nilai Akhir
                    </th>
                  </tr>

                  {/* Row 2: Individual Columns & Summary Sub-headers */}
                  <tr>
                    {orderedColumns.map((col) => {
                      const style = COMPONENT_GROUP_STYLES[col.component];
                      const srcLabel =
                        GRADEBOOK_SOURCE_LABELS[col.source_type as GradebookSourceType] ??
                        "Manual";
                      const tp = col.learning_objective_id
                        ? tpCatalog.byId.get(col.learning_objective_id)
                        : undefined;
                      return (
                        <th
                          key={col.id}
                          className={`sticky top-8 z-20 min-w-[104px] max-w-[140px] border-r border-b border-[#E7DFD3] bg-white/95 px-2 py-2 align-top backdrop-blur ${style.subBg}`}
                        >
                          <div className="flex items-start justify-between gap-1">
                            <span
                              className="line-clamp-2 text-[11px] leading-tight font-bold text-slate-900"
                              title={col.title}
                            >
                              {col.title}
                            </span>
                            {effectiveCanManage && (
                              <button
                                type="button"
                                onClick={() => {
                                  setEditingColumn(col);
                                  setColumnModalOpen(true);
                                }}
                                title={`Edit kolom ${col.title}`}
                                aria-label={`Edit kolom ${col.title}`}
                                className="inline-flex size-5 shrink-0 items-center justify-center rounded text-slate-400 transition hover:bg-slate-200/70 hover:text-slate-800"
                              >
                                <Edit3 className="size-3" />
                              </button>
                            )}
                          </div>
                          <div className="mt-1 flex flex-wrap items-center gap-1 text-[10px] font-medium text-slate-500 tabular-nums">
                            <span>/{formatScoreDisplay(col.max_score, 2)}</span>
                            {col.column_weight !== 1 && (
                              <span className="rounded bg-slate-200/70 px-1 text-slate-700">
                                ×{formatScoreDisplay(col.column_weight, 2)}
                              </span>
                            )}
                            {col.source_type !== "manual" && (
                              <span className="rounded bg-white/90 px-1 text-slate-700 ring-1 ring-slate-200">
                                {srcLabel === "Tugas LMS" ? "LMS" : "CBT"}
                              </span>
                            )}
                            {!col.is_included_in_final && (
                              <span className="rounded bg-amber-100 px-1 text-amber-900">
                                Non-Akhir
                              </span>
                            )}
                          </div>
                          {tp && (
                            <p
                              className="mt-0.5 truncate text-[10px] font-medium text-emerald-800"
                              title={tp.label}
                            >
                              {tp.code || tp.title}
                            </p>
                          )}
                        </th>
                      );
                    })}

                    <th className="sticky top-8 z-20 min-w-[62px] border-r border-b border-slate-200 bg-slate-50/95 px-2 py-2 text-center text-[10px] font-bold text-sky-900 backdrop-blur">
                      Rata F
                    </th>
                    <th className="sticky top-8 z-20 min-w-[62px] border-r border-b border-slate-200 bg-slate-50/95 px-2 py-2 text-center text-[10px] font-bold text-indigo-900 backdrop-blur">
                      Rata S
                    </th>
                    <th className="sticky top-8 z-20 min-w-[66px] border-r border-b border-slate-200 bg-slate-50/95 px-2 py-2 text-center text-[10px] font-bold text-violet-900 backdrop-blur">
                      Rata SAS
                    </th>
                    <th className="sticky top-8 z-20 min-w-[76px] border-r border-b border-slate-200 bg-slate-100/95 px-2 py-2 text-center text-[10px] font-bold text-slate-900 backdrop-blur">
                      Nilai Akhir
                    </th>
                    <th className="sticky top-8 z-20 min-w-[54px] border-r border-b border-slate-200 bg-slate-50/95 px-2 py-2 text-center text-[10px] font-bold text-slate-800 backdrop-blur">
                      Pred.
                    </th>
                    <th className="sticky top-8 z-20 min-w-[104px] border-b border-slate-200 bg-slate-50/95 px-2.5 py-2 text-center text-[10px] font-bold text-slate-800 backdrop-blur">
                      Deskripsi
                    </th>
                  </tr>
                </thead>

                <tbody>
                  {visibleStudents.map((st, rowIdx) => {
                    const preview = previewByStudentId.get(st.student_id);
                    const fg = st.final_grade;
                    const displayFinal =
                      preview?.displayFinalScore ??
                      (is2DP
                        ? fg?.final_score ?? null
                        : fg?.final_score_rounded ?? fg?.final_score ?? null);
                    const displayPred = preview?.predicate ?? fg?.predicate ?? null;
                    const incomplete =
                      preview?.incompleteComponents ?? st.incomplete_components ?? [];
                    const hasDesc = Boolean(
                      (fg?.final_description && fg.final_description.trim()) ||
                        (fg?.generated_description && fg.generated_description.trim()),
                    );
                    const isRowEven = rowIdx % 2 === 1;
                    const rowBg = st.report_locked
                      ? "bg-amber-50/45"
                      : isRowEven
                        ? "bg-slate-50/40"
                        : "bg-white";
                    const stickyCellBg = st.report_locked
                      ? "bg-amber-50"
                      : isRowEven
                        ? "bg-slate-50"
                        : "bg-white";

                    return (
                      <tr key={st.student_id} className={`${rowBg} transition-colors hover:bg-[#FFF3EB]/50`}>
                        {/* Sticky Left Student Column */}
                        <td
                          className={`sticky left-0 z-10 border-r border-b border-slate-200 px-3 py-1.5 ${stickyCellBg}`}
                        >
                          <div className="flex items-center justify-between gap-2">
                            <div className="min-w-0">
                              <div className="flex items-center gap-1.5">
                                <span className="w-5 shrink-0 text-[11px] font-medium text-slate-400 tabular-nums">
                                  {rowIdx + 1}
                                </span>
                                <span
                                  className="truncate font-semibold text-slate-900"
                                  title={st.student_name}
                                >
                                  {st.student_name}
                                </span>
                              </div>
                              {st.nis && (
                                <p className="pl-6 text-[10px] text-slate-500 tabular-nums">
                                  {st.nis}
                                </p>
                              )}
                            </div>

                            {st.report_locked && (
                              <span
                                title="Rapor final terkunci (HTTP 423 Locked)"
                                className="inline-flex shrink-0 items-center gap-0.5 rounded-md border border-amber-200 bg-amber-100/80 px-1.5 py-0.5 text-[10px] font-bold text-amber-900"
                              >
                                <LockKeyhole className="size-2.5" />
                                Final
                              </span>
                            )}
                          </div>
                        </td>

                        {/* Dynamic Score Input Cells */}
                        {orderedColumns.map((col, colIdx) => {
                          const key = cellKey(st.student_id, col.id);
                          const serverScore = serverScoreMap.get(key);
                          const val = getCellDisplayValue(st.student_id, col.id);
                          const invMsg = invalidCells[key];
                          const isCellError = errorCells.has(key);
                          const isManualOverride = Boolean(
                            serverScore?.is_manual_override && col.source_type !== "manual",
                          );

                          return (
                            <td
                              key={col.id}
                              className="border-r border-b border-slate-100 p-1 text-center align-middle"
                            >
                              <div className="relative">
                                <input
                                  ref={(el) => {
                                    const coord = `${rowIdx}:${colIdx}`;
                                    if (el) cellRefs.current.set(coord, el);
                                    else cellRefs.current.delete(coord);
                                  }}
                                  type="text"
                                  inputMode="decimal"
                                  disabled={!effectiveCanManage || st.report_locked}
                                  value={val}
                                  onChange={(e) => handleCellChange(st, col, e.target.value)}
                                  onKeyDown={(e) => handleCellKeyDown(e, rowIdx, colIdx, st, col)}
                                  onPaste={(e) => handleCellPaste(e, rowIdx, colIdx)}
                                  onFocus={(e) => e.currentTarget.select()}
                                  placeholder="—"
                                  aria-label={`${col.title} untuk ${st.student_name}`}
                                  title={
                                    invMsg
                                      ? invMsg
                                      : st.report_locked
                                        ? "Rapor final terkunci (423 Locked)"
                                        : isManualOverride
                                          ? "Nilai telah disesuaikan manual oleh guru"
                                          : `${col.title} (maks ${formatScoreDisplay(col.max_score, 2)})`
                                  }
                                  className={`h-8 w-full min-w-[74px] rounded-lg border px-2 text-right text-xs font-semibold tabular-nums transition focus:outline-none disabled:cursor-not-allowed disabled:border-transparent disabled:bg-amber-100/40 disabled:text-slate-600 ${
                                    invMsg || isCellError
                                      ? "border-rose-400 bg-rose-50 text-rose-900 focus:border-rose-500"
                                      : "border-[#E7DFD3] bg-white text-slate-900 hover:border-slate-300 focus:border-[#C2410C] focus:ring-2 focus:ring-[#C2410C]/20"
                                  }`}
                                />
                                {isManualOverride && !invMsg && (
                                  <span
                                    title="Penyesuaian manual guru"
                                    className="pointer-events-none absolute top-1 left-1 size-1.5 rounded-full bg-indigo-500"
                                  />
                                )}
                              </div>
                            </td>
                          );
                        })}

                        {/* Computed Component Averages */}
                        <td className="border-r border-b border-slate-100 px-2 py-1.5 text-right font-medium text-slate-700 tabular-nums">
                          {formatScoreDisplay(preview?.formatifAvg ?? fg?.formatif_avg, 2)}
                        </td>
                        <td className="border-r border-b border-slate-100 px-2 py-1.5 text-right font-medium text-slate-700 tabular-nums">
                          {formatScoreDisplay(preview?.sumatifAvg ?? fg?.sumatif_avg, 2)}
                        </td>
                        <td className="border-r border-b border-slate-100 px-2 py-1.5 text-right font-medium text-slate-700 tabular-nums">
                          {formatScoreDisplay(preview?.sasSatAvg ?? fg?.sas_sat_avg, 2)}
                        </td>

                        {/* Weighted Final Score */}
                        <td className="border-r border-b border-slate-200 bg-slate-50/70 px-2 py-1.5 text-right tabular-nums">
                          <div className="flex items-center justify-end gap-1">
                            {incomplete.length > 0 && displayFinal !== null && (
                              <span
                                title={`Komponen belum lengkap: ${incomplete
                                  .map((c) => GRADEBOOK_COMPONENT_SHORT[c])
                                  .join(", ")} (bobot dinormalisasi sementara)`}
                                className="inline-block size-1.5 shrink-0 rounded-full bg-amber-500"
                              />
                            )}
                            <span
                              className={`text-xs font-bold ${
                                displayFinal !== null &&
                                displayFinal < (gb.weight_config.kktp_threshold || 75)
                                  ? "text-rose-700"
                                  : "text-slate-900"
                              }`}
                            >
                              {formatScoreDisplay(displayFinal, is2DP ? 2 : 0)}
                            </span>
                          </div>
                        </td>

                        {/* Predicate */}
                        <td className="border-r border-b border-slate-100 px-2 py-1.5 text-center">
                          {displayPred ? (
                            <span
                              className={`inline-flex min-w-6 items-center justify-center rounded-md border px-1.5 py-0.5 text-[11px] font-bold ${getPredicateBadgeStyle(
                                displayPred,
                              )}`}
                            >
                              {displayPred}
                            </span>
                          ) : (
                            <span className="text-slate-400">—</span>
                          )}
                        </td>

                        {/* Competency Description Drawer Trigger */}
                        <td className="border-b border-slate-100 px-2 py-1.5 text-center">
                          <button
                            type="button"
                            onClick={() => setDrawerStudentId(st.student_id)}
                            className={`inline-flex h-7 items-center gap-1 rounded-lg border px-2 text-[11px] font-semibold transition ${
                              hasDesc
                                ? "border-emerald-200 bg-emerald-50 text-emerald-800 hover:bg-[#FFEDD5]"
                                : "border-[#E7DFD3] bg-white text-slate-600 hover:border-slate-300 hover:bg-slate-50"
                            }`}
                          >
                            <BookOpenCheck className="size-3" />
                            <span>{hasDesc ? "Lihat/Edit" : "Deskripsi"}</span>
                          </button>
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </GradeTableContainer>
          </div>
        </>
      )}

      {/* 4. Modals & Slide-Over Drawer */}
      {columnModalOpen && (
        <ColumnEditorModal
          taId={taId}
          editing={editingColumn}
          tpOptions={tpCatalog.options}
          hasAnyLockedStudents={hasAnyLockedStudents}
          onClose={() => {
            setColumnModalOpen(false);
            setEditingColumn(null);
          }}
          onSaved={invalidateGradebook}
        />
      )}

      {syncLmsOpen && (
        <SyncLmsModal
          taId={taId}
          students={gb.students}
          onClose={() => setSyncLmsOpen(false)}
          onSynced={invalidateGradebook}
        />
      )}

      {syncCbtOpen && (
        <SyncCbtModal
          taId={taId}
          students={gb.students}
          onClose={() => setSyncCbtOpen(false)}
          onSynced={invalidateGradebook}
        />
      )}

      {genDescOpen && (
        <GenerateDescriptionsModal
          taId={taId}
          students={gb.students}
          onClose={() => setGenDescOpen(false)}
          onGenerated={invalidateGradebook}
        />
      )}

      {drawerStudent && drawerPreview && (
        <CompetencyDrawer
          key={`${drawerStudent.student_id}:${drawerStudent.final_grade?.id ?? "none"}`}
          taId={taId}
          student={drawerStudent}
          preview={drawerPreview}
          weightConfig={gb.weight_config}
          tpById={tpCatalog.byId}
          canManage={effectiveCanManage}
          onClose={() => setDrawerStudentId(null)}
          onUpdated={invalidateGradebook}
        />
      )}
    </div>
  );
}
