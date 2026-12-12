"use client";

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import Link from "next/link";
import { useParams } from "next/navigation";
import { useQuery } from "@tanstack/react-query";
import {
  AlertTriangle,
  ArrowLeft,
  ArrowRight,
  Check,
  CheckCircle2,
  Clock,
  CloudOff,
  Flag,
  Grid2x2,
  KeyRound,
  Loader2,
  Play,
  RefreshCw,
  Send,
  ShieldCheck,
  X,
  XCircle,
} from "lucide-react";
import { api } from "@/lib/api/client";
import { auth } from "@/lib/auth";
import {
  formatIndoDateTime,
  getApiErrorData,
  getApiErrorMessage,
  getApiErrorStatus,
} from "@/lib/lms-helpers";
import {
  CBT_CATEGORY_LABELS,
  CBT_QUESTION_TYPE_LABELS,
  formatCountdownHMS,
  isAnswerFilled,
  type CBTAnswerPayload,
  type CBTAttemptResultDTO,
  type CBTAutosaveItemRequest,
  type CBTAutosaveResponse,
  type CBTSubmitAttemptResponseData,
  type StudentCBTAttemptDTO,
  type StudentCBTExamDetailData,
  type StudentCBTQuestionDTO,
} from "@/types/cbt";
import { AuthenticatedQuestionImage, MathHtml } from "@/components/cbt/math-html";
import { useToast } from "@/components/ui/toast-provider";

type LocalAnswerEntry = {
  answer: CBTAnswerPayload | null;
  is_flagged: boolean;
  client_seq: number;
};

type PersistedQueueState = {
  entries: Record<string, LocalAnswerEntry>;
  dirtyIds: string[];
};

type SaveStatus = "saved" | "saving" | "offline_queued" | "error";

function storageKeyForAttempt(attemptId: string): string {
  return `aksarakelas_cbt_queue_${attemptId}`;
}

function readPersistedQueue(attemptId: string): PersistedQueueState | null {
  if (typeof window === "undefined") return null;
  try {
    const raw = window.localStorage.getItem(storageKeyForAttempt(attemptId));
    if (!raw) return null;
    const parsed = JSON.parse(raw) as Partial<PersistedQueueState>;
    if (!parsed || typeof parsed.entries !== "object" || !parsed.entries) return null;
    return {
      entries: parsed.entries,
      dirtyIds: Array.isArray(parsed.dirtyIds) ? parsed.dirtyIds : [],
    };
  } catch {
    return null;
  }
}

function writePersistedQueue(attemptId: string, state: PersistedQueueState): void {
  if (typeof window === "undefined") return;
  try {
    window.localStorage.setItem(storageKeyForAttempt(attemptId), JSON.stringify(state));
  } catch {
    // ignore quota errors
  }
}

function clearPersistedQueue(attemptId: string): void {
  if (typeof window === "undefined") return;
  try {
    window.localStorage.removeItem(storageKeyForAttempt(attemptId));
  } catch {
    // ignore
  }
}

function formatAnswerDisplay(ans?: CBTAnswerPayload | Record<string, unknown> | null): string {
  if (!ans || typeof ans !== "object") return "(Tidak dijawab)";
  const rec = ans as Record<string, unknown>;
  if (typeof rec.selected_key === "string") return rec.selected_key;
  if (typeof rec.correct_key === "string") return rec.correct_key;
  if (Array.isArray(rec.selected_keys)) return rec.selected_keys.map(String).join(", ");
  if (Array.isArray(rec.correct_keys)) return rec.correct_keys.map(String).join(", ");
  if (typeof rec.value === "boolean") return rec.value ? "Benar" : "Salah";
  if (typeof rec.text === "string") return rec.text.trim() || "(Kosong)";
  if (Array.isArray(rec.accepted)) return rec.accepted.map(String).join(" / ");
  return JSON.stringify(rec);
}

export default function StudentCbtRunnerPage() {
  const params = useParams<{ examId: string }>();
  const examId = typeof params?.examId === "string" ? params.examId : "";
  const { showToast } = useToast();

  const isCbtTokenSession = auth.isCbtExamSession();
  const role = auth.getRole();

  const [viewMode, setViewMode] = useState<"briefing" | "runner" | "result">("briefing");
  const [activeAttempt, setActiveAttempt] = useState<StudentCBTAttemptDTO | null>(null);
  const [currentIdx, setCurrentIdx] = useState(0);
  const [answersMap, setAnswersMap] = useState<Record<string, LocalAnswerEntry>>({});
  const [saveStatus, setSaveStatus] = useState<SaveStatus>("saved");
  const [serverOffsetMs, setServerOffsetMs] = useState(0);
  const [nowTick, setNowTick] = useState(() => Date.now());
  const [navDrawerOpen, setNavDrawerOpen] = useState(false);
  const [confirmSubmitOpen, setConfirmSubmitOpen] = useState(false);
  const [startingAttempt, setStartingAttempt] = useState(false);
  const [submittingAttempt, setSubmittingAttempt] = useState(false);
  const [expiredNotice, setExpiredNotice] = useState(false);

  // Result state
  const [resultData, setResultData] = useState<CBTAttemptResultDTO | null>(null);
  const [submitSummary, setSubmitSummary] = useState<CBTSubmitAttemptResponseData | null>(null);
  const [loadingResult, setLoadingResult] = useState(false);

  // Refs for race-free debounced + offline retry queue
  const answersRef = useRef<Record<string, LocalAnswerEntry>>({});
  const dirtyIdsRef = useRef<Set<string>>(new Set());
  const debounceTimerRef = useRef<number | null>(null);
  const flushingRef = useRef(false);
  const expiredHandledRef = useRef(false);
  const activeAttemptRef = useRef<StudentCBTAttemptDTO | null>(null);

  useEffect(() => {
    activeAttemptRef.current = activeAttempt;
  }, [activeAttempt]);

  const examDetailQuery = useQuery({
    queryKey: ["cbt-student-exam", examId],
    enabled: Boolean(examId),
    queryFn: async () => {
      const res = await api.get<{ data: StudentCBTExamDetailData }>(
        `/cbt/exams/${encodeURIComponent(examId)}`,
      );
      const data = res.data.data;
      if (data.server_now) {
        const srv = Date.parse(data.server_now);
        if (!Number.isNaN(srv)) setServerOffsetMs(srv - Date.now());
      }
      return data;
    },
    retry: false,
  });

  const loadAttemptResult = useCallback(async (attemptId: string) => {
    setLoadingResult(true);
    try {
      const res = await api.get<{ data: CBTAttemptResultDTO }>(
        `/cbt/attempts/${encodeURIComponent(attemptId)}/result`,
      );
      setResultData(res.data.data);
      setViewMode("result");
    } catch (err) {
      showToast(getApiErrorMessage(err, "Gagal memuat hasil ujian."), "error");
    } finally {
      setLoadingResult(false);
    }
  }, [showToast]);

  const handleExpiredTransition = useCallback(
    async (attemptId: string) => {
      if (expiredHandledRef.current) return;
      expiredHandledRef.current = true;
      setExpiredNotice(true);
      setConfirmSubmitOpen(false);
      clearPersistedQueue(attemptId);
      dirtyIdsRef.current.clear();
      try {
        const res = await api.post<{ data: CBTSubmitAttemptResponseData }>(
          `/cbt/attempts/${encodeURIComponent(attemptId)}/submit`,
          {},
        );
        setSubmitSummary(res.data.data);
      } catch {
        // Attempt may already be auto-submitted by server
      }
      await loadAttemptResult(attemptId);
      void examDetailQuery.refetch();
    },
    [examDetailQuery, loadAttemptResult],
  );

  const flushDirtyAnswers = useCallback(async (): Promise<boolean> => {
    const attempt = activeAttemptRef.current;
    if (!attempt || attempt.status !== "in_progress") return true;
    const dirtyIds = Array.from(dirtyIdsRef.current);
    if (dirtyIds.length === 0) {
      setSaveStatus("saved");
      return true;
    }

    if (typeof navigator !== "undefined" && !navigator.onLine) {
      setSaveStatus("offline_queued");
      return false;
    }
    if (flushingRef.current) {
      return false;
    }

    flushingRef.current = true;
    setSaveStatus("saving");

    const batch: CBTAutosaveItemRequest[] = [];
    const sentSeqs: Record<string, number> = {};
    for (const eqId of dirtyIds) {
      const entry = answersRef.current[eqId];
      if (!entry) continue;
      batch.push({
        exam_question_id: eqId,
        answer: entry.answer,
        client_seq: entry.client_seq,
        is_flagged: entry.is_flagged,
      });
      sentSeqs[eqId] = entry.client_seq;
    }

    if (batch.length === 0) {
      flushingRef.current = false;
      setSaveStatus("saved");
      return true;
    }

    try {
      const res = await api.put<CBTAutosaveResponse>(
        `/cbt/attempts/${encodeURIComponent(attempt.id)}/answers`,
        { answers: batch },
      );
      if (res.data.server_now) {
        const srv = Date.parse(res.data.server_now);
        if (!Number.isNaN(srv)) setServerOffsetMs(srv - Date.now());
      }

      // Only remove dirtyIds whose client_seq hasn't advanced while request was in flight.
      for (const [eqId, sentSeq] of Object.entries(sentSeqs)) {
        const latest = answersRef.current[eqId];
        if (!latest || latest.client_seq <= sentSeq) {
          dirtyIdsRef.current.delete(eqId);
        }
      }
      writePersistedQueue(attempt.id, {
        entries: answersRef.current,
        dirtyIds: Array.from(dirtyIdsRef.current),
      });

      if (dirtyIdsRef.current.size === 0) {
        setSaveStatus("saved");
      } else {
        setSaveStatus("saving");
      }
      return true;
    } catch (err) {
      const status = getApiErrorStatus(err);
      const data = getApiErrorData(err);
      const errCode = typeof data?.error === "string" ? data.error : "";
      if (
        status === 409 &&
        (errCode === "attempt_expired" || errCode === "attempt_already_submitted")
      ) {
        await handleExpiredTransition(attempt.id);
        return false;
      }
      if (typeof navigator !== "undefined" && !navigator.onLine) {
        setSaveStatus("offline_queued");
      } else {
        setSaveStatus("error");
      }
      return false;
    } finally {
      flushingRef.current = false;
    }
  }, [handleExpiredTransition]);

  const scheduleDebouncedFlush = useCallback(() => {
    if (debounceTimerRef.current !== null) {
      window.clearTimeout(debounceTimerRef.current);
    }
    debounceTimerRef.current = window.setTimeout(() => {
      debounceTimerRef.current = null;
      void flushDirtyAnswers();
    }, 1500);
  }, [flushDirtyAnswers]);

  const hydrateAttemptIntoRunner = useCallback(
    (dto: StudentCBTAttemptDTO) => {
      if (dto.server_now) {
        const srv = Date.parse(dto.server_now);
        if (!Number.isNaN(srv)) setServerOffsetMs(srv - Date.now());
      }
      if (dto.status !== "in_progress") {
        setActiveAttempt(dto);
        void loadAttemptResult(dto.id);
        return;
      }

      const merged: Record<string, LocalAnswerEntry> = {};
      for (const saved of dto.saved_answers ?? []) {
        merged[saved.exam_question_id] = {
          answer: saved.answer ?? null,
          is_flagged: Boolean(saved.is_flagged),
          client_seq: Number(saved.client_seq) || 0,
        };
      }

      // Reconcile offline localStorage queue with monotonic client_seq
      const persisted = readPersistedQueue(dto.id);
      const nextDirty = new Set<string>();
      if (persisted) {
        for (const [eqId, localEntry] of Object.entries(persisted.entries)) {
          const serverEntry = merged[eqId];
          if (!serverEntry || localEntry.client_seq > serverEntry.client_seq) {
            merged[eqId] = localEntry;
            nextDirty.add(eqId);
          }
        }
        for (const id of persisted.dirtyIds) {
          if (merged[id]) nextDirty.add(id);
        }
      }

      expiredHandledRef.current = false;
      setExpiredNotice(false);
      answersRef.current = merged;
      dirtyIdsRef.current = nextDirty;
      setAnswersMap(merged);
      setActiveAttempt(dto);
      setCurrentIdx(0);
      setViewMode("runner");
      setSaveStatus(nextDirty.size > 0 ? "offline_queued" : "saved");

      if (nextDirty.size > 0) {
        setTimeout(() => {
          void flushDirtyAnswers();
        }, 200);
      }
    },
    [flushDirtyAnswers, loadAttemptResult],
  );

  const handleStartOrResume = async () => {
    setStartingAttempt(true);
    try {
      const res = await api.post<{ data: StudentCBTAttemptDTO }>(
        `/cbt/exams/${encodeURIComponent(examId)}/attempts`,
        {},
      );
      hydrateAttemptIntoRunner(res.data.data);
    } catch (err) {
      showToast(getApiErrorMessage(err, "Gagal memulai ujian CBT."), "error");
    } finally {
      setStartingAttempt(false);
    }
  };

  // Update answer or flag locally + persist + debounce autosave
  const updateLocalAnswer = (
    eqId: string,
    patch: { answer?: CBTAnswerPayload | null; is_flagged?: boolean },
  ) => {
    const attempt = activeAttemptRef.current;
    if (!attempt || attempt.status !== "in_progress") return;

    const prev = answersRef.current[eqId] ?? {
      answer: null,
      is_flagged: false,
      client_seq: 0,
    };
    const nextEntry: LocalAnswerEntry = {
      answer: patch.answer !== undefined ? patch.answer : prev.answer,
      is_flagged: patch.is_flagged !== undefined ? patch.is_flagged : prev.is_flagged,
      client_seq: prev.client_seq + 1,
    };

    const nextMap = { ...answersRef.current, [eqId]: nextEntry };
    answersRef.current = nextMap;
    dirtyIdsRef.current.add(eqId);
    setAnswersMap(nextMap);

    writePersistedQueue(attempt.id, {
      entries: nextMap,
      dirtyIds: Array.from(dirtyIdsRef.current),
    });

    if (typeof navigator !== "undefined" && !navigator.onLine) {
      setSaveStatus("offline_queued");
    } else {
      setSaveStatus("saving");
      scheduleDebouncedFlush();
    }
  };

  // Tick timer every second while in runner
  useEffect(() => {
    if (viewMode !== "runner" || !activeAttempt) return;
    const id = window.setInterval(() => setNowTick(Date.now()), 1000);
    return () => window.clearInterval(id);
  }, [viewMode, activeAttempt]);

  // Flush on online reconnect and visibility change
  useEffect(() => {
    if (viewMode !== "runner" || !activeAttempt) return;

    const handleOnline = () => {
      if (dirtyIdsRef.current.size > 0) {
        void flushDirtyAnswers();
      }
    };
    const handleOffline = () => {
      if (dirtyIdsRef.current.size > 0) {
        setSaveStatus("offline_queued");
      }
    };
    const handleVisibility = () => {
      if (document.visibilityState === "hidden" && dirtyIdsRef.current.size > 0) {
        void flushDirtyAnswers();
      }
    };
    const handleBeforeUnload = (e: BeforeUnloadEvent) => {
      if (dirtyIdsRef.current.size > 0) {
        void flushDirtyAnswers();
        e.preventDefault();
      }
    };

    window.addEventListener("online", handleOnline);
    window.addEventListener("offline", handleOffline);
    document.addEventListener("visibilitychange", handleVisibility);
    window.addEventListener("beforeunload", handleBeforeUnload);
    return () => {
      window.removeEventListener("online", handleOnline);
      window.removeEventListener("offline", handleOffline);
      document.removeEventListener("visibilitychange", handleVisibility);
      window.removeEventListener("beforeunload", handleBeforeUnload);
      if (debounceTimerRef.current !== null) {
        window.clearTimeout(debounceTimerRef.current);
      }
    };
  }, [viewMode, activeAttempt, flushDirtyAnswers]);

  const remainingSeconds = useMemo(() => {
    if (!activeAttempt) return 0;
    const expMs = Date.parse(activeAttempt.expires_at);
    if (Number.isNaN(expMs)) return 0;
    return Math.max(0, Math.floor((expMs - (nowTick + serverOffsetMs)) / 1000));
  }, [activeAttempt, nowTick, serverOffsetMs]);

  // Auto-transition when countdown reaches 0 (+ grace buffer 2s)
  useEffect(() => {
    if (
      viewMode === "runner" &&
      activeAttempt &&
      activeAttempt.status === "in_progress" &&
      remainingSeconds <= 0 &&
      !expiredHandledRef.current
    ) {
      const graceTimer = window.setTimeout(() => {
        void handleExpiredTransition(activeAttempt.id);
      }, 1500);
      return () => window.clearTimeout(graceTimer);
    }
  }, [viewMode, activeAttempt, remainingSeconds, handleExpiredTransition]);

  const navigateToQuestion = (nextIndex: number) => {
    if (!activeAttempt) return;
    const clamped = Math.max(0, Math.min(activeAttempt.questions.length - 1, nextIndex));
    if (dirtyIdsRef.current.size > 0) {
      if (debounceTimerRef.current !== null) {
        window.clearTimeout(debounceTimerRef.current);
        debounceTimerRef.current = null;
      }
      void flushDirtyAnswers();
    }
    setCurrentIdx(clamped);
    setNavDrawerOpen(false);
  };

  const handleConfirmSubmit = async () => {
    if (!activeAttempt) return;
    setSubmittingAttempt(true);
    try {
      if (debounceTimerRef.current !== null) {
        window.clearTimeout(debounceTimerRef.current);
        debounceTimerRef.current = null;
      }
      if (dirtyIdsRef.current.size > 0) {
        const flushed = await flushDirtyAnswers();
        if (!flushed && !expiredHandledRef.current) {
          showToast(
            "Jawaban lokal belum tersinkron ke server. Periksa koneksi lalu coba kumpulkan lagi.",
            "error",
          );
          setSubmittingAttempt(false);
          return;
        }
      }
      if (expiredHandledRef.current) return;

      const res = await api.post<{ data: CBTSubmitAttemptResponseData }>(
        `/cbt/attempts/${encodeURIComponent(activeAttempt.id)}/submit`,
        {},
      );
      setSubmitSummary(res.data.data);
      clearPersistedQueue(activeAttempt.id);
      dirtyIdsRef.current.clear();
      setConfirmSubmitOpen(false);
      showToast("Ujian berhasil dikumpulkan.", "success");
      await loadAttemptResult(activeAttempt.id);
      void examDetailQuery.refetch();
    } catch (err) {
      showToast(getApiErrorMessage(err, "Gagal mengumpulkan ujian."), "error");
    } finally {
      setSubmittingAttempt(false);
    }
  };

  // --- LOADING / ERROR STATES ---
  if (examDetailQuery.isLoading) {
    return (
      <div className="flex min-h-[50vh] items-center justify-center rounded-2xl border border-[#E7DFD3] bg-white">
        <Loader2 className="mr-2 size-5 animate-spin text-[#C2410C]" />
        <span className="text-sm font-semibold text-slate-600">Memuat informasi ujian CBT...</span>
      </div>
    );
  }

  if (examDetailQuery.isError || !examDetailQuery.data) {
    const status = getApiErrorStatus(examDetailQuery.error);
    return (
      <div className="mx-auto max-w-lg rounded-2xl border border-rose-200 bg-white p-8 text-center shadow-xs">
        <AlertTriangle className="mx-auto mb-3 size-8 text-rose-600" />
        <h1 className="text-base font-bold text-slate-900">
          {status === 403 ? "Akses Ujian Ditolak" : "Ujian Tidak Ditemukan"}
        </h1>
        <p className="mt-1.5 text-xs leading-relaxed text-slate-600">
          {getApiErrorMessage(
            examDetailQuery.error,
            "Pastikan tautan ujian benar dan sesi token Anda masih aktif.",
          )}
        </p>
        {!isCbtTokenSession && (
          <Link
            href="/kelas"
            className="mt-5 inline-flex min-h-10 items-center gap-1.5 rounded-xl bg-slate-900 px-4 py-2 text-xs font-semibold text-white"
          >
            <ArrowLeft className="size-4" />
            Kembali ke Kelas Virtual
          </Link>
        )}
      </div>
    );
  }

  const { exam, my_attempts: myAttempts = [] } = examDetailQuery.data;
  const inProgressAttempt = myAttempts.find((a) => a.status === "in_progress");
  const latestFinishedAttempt = [...myAttempts]
    .reverse()
    .find((a) => a.status !== "in_progress");

  // --- VIEW 1: PRE-START BRIEFING ---
  if (viewMode === "briefing") {
    const serverNow = Date.now() + serverOffsetMs;
    const opensMs = Date.parse(exam.opens_at);
    const closesMs = Date.parse(exam.closes_at);
    const beforeOpen = !Number.isNaN(opensMs) && serverNow < opensMs;
    const afterClose = !Number.isNaN(closesMs) && serverNow > closesMs;
    const exhaustedAttempts = !inProgressAttempt && myAttempts.length >= exam.max_attempts;
    const needsCbtTokenButRegular = exam.require_session_token && !isCbtTokenSession;
    const canStart =
      role === "siswa" &&
      exam.status === "published" &&
      !beforeOpen &&
      (!afterClose || Boolean(inProgressAttempt)) &&
      !exhaustedAttempts &&
      !needsCbtTokenButRegular;

    return (
      <div className="mx-auto max-w-2xl space-y-5">
        <div className="rounded-2xl border border-[#E7DFD3] bg-white p-6 shadow-xs sm:p-8">
          <div className="flex flex-wrap items-center gap-2">
            <span className="inline-flex rounded-md border border-indigo-200 bg-indigo-50 px-2.5 py-0.5 text-xs font-bold text-indigo-800">
              {CBT_CATEGORY_LABELS[exam.assessment_category]}
            </span>
            {exam.require_session_token && (
              <span className="inline-flex items-center gap-1 rounded-md border border-amber-200 bg-amber-50 px-2.5 py-0.5 text-xs font-bold text-amber-900">
                <KeyRound className="size-3.5" />
                Wajib Token Sesi CBT
              </span>
            )}
          </div>

          <h1 className="mt-3 text-2xl font-bold tracking-tight text-slate-900">{exam.title}</h1>

          <div className="mt-5 grid grid-cols-2 gap-3 sm:grid-cols-3">
            <div className="rounded-xl border border-slate-200 bg-slate-50 p-3.5 tabular-nums">
              <p className="text-[11px] font-semibold text-slate-500">Durasi Ujian</p>
              <p className="mt-1 text-lg font-bold text-slate-900">{exam.duration_minutes} menit</p>
            </div>
            <div className="rounded-xl border border-slate-200 bg-slate-50 p-3.5 tabular-nums">
              <p className="text-[11px] font-semibold text-slate-500">Jumlah Soal</p>
              <p className="mt-1 text-lg font-bold text-slate-900">{exam.question_count} butir</p>
            </div>
            <div className="col-span-2 rounded-xl border border-slate-200 bg-slate-50 p-3.5 tabular-nums sm:col-span-1">
              <p className="text-[11px] font-semibold text-slate-500">Kesempatan</p>
              <p className="mt-1 text-lg font-bold text-slate-900">
                {myAttempts.length} / {exam.max_attempts}x
              </p>
            </div>
          </div>

          <p className="mt-3 text-xs text-slate-500 tabular-nums">
            Jadwal ujian: {formatIndoDateTime(exam.opens_at)} — {formatIndoDateTime(exam.closes_at)}
          </p>

          {exam.instructions_html && (
            <div className="mt-5 rounded-xl border border-slate-200 bg-slate-50/70 p-4">
              <p className="mb-1.5 text-xs font-bold uppercase tracking-wider text-slate-500">
                Petunjuk Pengerjaan
              </p>
              <MathHtml html={exam.instructions_html} />
            </div>
          )}

          <div className="mt-5 space-y-2 rounded-xl border border-emerald-200 bg-emerald-50/60 p-4 text-xs text-emerald-950">
            <p className="flex items-center gap-1.5 font-bold">
              <ShieldCheck className="size-4 text-emerald-700" />
              Aturan &amp; Penyimpanan Otomatis
            </p>
            <ul className="list-disc space-y-1 pl-5 leading-relaxed">
              <li>Waktu dihitung otomatis oleh server begitu Anda menekan tombol mulai.</li>
              <li>
                Setiap jawaban tersimpan otomatis; jika jaringan terputus sementara, jawaban
                diantrekan di perangkat dan dikirim otomatis saat tersambung kembali.
              </li>
              <li>
                Jika waktu habis, jawaban yang tersimpan akan dikumpulkan otomatis oleh sistem.
              </li>
            </ul>
          </div>

          {needsCbtTokenButRegular && (
            <div className="mt-4 flex items-start gap-2.5 rounded-xl border border-amber-200 bg-amber-50 p-3.5 text-xs font-semibold text-amber-950">
              <KeyRound className="mt-0.5 size-4 shrink-0 text-amber-700" />
              <span>
                Ujian ini mewajibkan masuk menggunakan <b>Token Sesi CBT khusus</b> dari guru di
                halaman <code className="rounded bg-amber-100 px-1">/join</code>.
              </span>
            </div>
          )}

          {beforeOpen && (
            <div className="mt-4 rounded-xl border border-sky-200 bg-sky-50 p-3.5 text-xs font-semibold text-sky-900 tabular-nums">
              Ujian belum dibuka. Silakan kembali pada {formatIndoDateTime(exam.opens_at)}.
            </div>
          )}

          {afterClose && !inProgressAttempt && (
            <div className="mt-4 rounded-xl border border-rose-200 bg-rose-50 p-3.5 text-xs font-semibold text-rose-900">
              Jendela waktu ujian telah ditutup.
            </div>
          )}

          <div className="mt-6 flex flex-wrap items-center gap-3">
            {canStart && (
              <button
                type="button"
                disabled={startingAttempt}
                onClick={() => void handleStartOrResume()}
                className="inline-flex min-h-12 flex-1 items-center justify-center gap-2 rounded-xl bg-[#C2410C] px-5 py-3 text-sm font-bold text-white shadow-xs transition hover:bg-[#9A3412] disabled:opacity-60"
              >
                {startingAttempt ? (
                  <>
                    <Loader2 className="size-4 animate-spin" />
                    Menyiapkan Lembar Ujian...
                  </>
                ) : (
                  <>
                    <Play className="size-4" />
                    {inProgressAttempt ? "Lanjutkan Ujian" : "Mulai Ujian Sekarang"}
                  </>
                )}
              </button>
            )}

            {latestFinishedAttempt && (
              <button
                type="button"
                disabled={loadingResult}
                onClick={() => void loadAttemptResult(latestFinishedAttempt.id)}
                className="inline-flex min-h-12 flex-1 items-center justify-center gap-2 rounded-xl border border-indigo-200 bg-indigo-50 px-5 py-3 text-sm font-bold text-indigo-900 hover:bg-indigo-100 disabled:opacity-60"
              >
                {loadingResult ? (
                  <Loader2 className="size-4 animate-spin" />
                ) : (
                  <CheckCircle2 className="size-4" />
                )}
                Lihat Hasil Percobaan #{latestFinishedAttempt.attempt_no}
              </button>
            )}
          </div>
        </div>
      </div>
    );
  }

  // --- VIEW 3: RESULT / POST-SUBMIT SUMMARY ---
  if (viewMode === "result") {
    return (
      <div className="mx-auto max-w-3xl space-y-5">
        {expiredNotice && (
          <div
            role="status"
            className="flex items-start gap-2.5 rounded-2xl border border-amber-300 bg-amber-50 p-4 text-xs font-semibold text-amber-950"
          >
            <Clock className="mt-0.5 size-4 shrink-0 text-amber-700" />
            <span>Waktu Ujian Habis — Jawaban Otomatis Dikumpulkan oleh sistem.</span>
          </div>
        )}

        <div className="rounded-2xl border border-[#E7DFD3] bg-white p-6 shadow-xs sm:p-8">
          <div className="flex items-start justify-between gap-4">
            <div>
              <span className="inline-flex items-center gap-1.5 rounded-md border border-emerald-200 bg-emerald-50 px-2.5 py-1 text-xs font-bold text-emerald-800">
                <CheckCircle2 className="size-3.5" />
                Ujian Telah Dikumpulkan
              </span>
              <h1 className="mt-3 text-xl font-bold text-slate-900 sm:text-2xl">
                {resultData?.exam_title || exam.title}
              </h1>
              {(resultData?.submitted_at || submitSummary?.submitted_at) && (
                <p className="mt-1 text-xs text-slate-500 tabular-nums">
                  Dikumpulkan pada{" "}
                  {formatIndoDateTime(resultData?.submitted_at || submitSummary?.submitted_at)}
                </p>
              )}
            </div>
          </div>

          {resultData?.result_hidden ? (
            <div className="mt-5 rounded-xl border border-indigo-200 bg-indigo-50/70 p-4 text-xs leading-relaxed text-indigo-950">
              <p className="font-bold">Nilai sedang disembunyikan sesuai pengaturan guru.</p>
              {resultData.available_at ? (
                <p className="mt-1 tabular-nums">
                  Hasil ujian akan dapat dilihat setelah{" "}
                  <b>{formatIndoDateTime(resultData.available_at)}</b>.
                </p>
              ) : (
                <p className="mt-1">
                  Terima kasih telah menyelesaikan ujian. Nilai akan diumumkan oleh guru pengampu.
                </p>
              )}
            </div>
          ) : resultData ? (
            <>
              <div className="mt-5 grid grid-cols-2 gap-3 sm:grid-cols-4">
                <div className="rounded-xl border border-emerald-200 bg-emerald-50 p-4 tabular-nums">
                  <p className="text-[11px] font-semibold text-emerald-700">Nilai Akhir</p>
                  <p className="mt-1 text-2xl font-bold text-emerald-950">
                    {resultData.final_score != null ? resultData.final_score.toFixed(1) : "-"}
                  </p>
                </div>
                <div className="rounded-xl border border-slate-200 bg-slate-50 p-4 tabular-nums">
                  <p className="text-[11px] font-semibold text-slate-500">Poin Objektif</p>
                  <p className="mt-1 text-lg font-bold text-slate-900">
                    {resultData.auto_score ?? 0}
                  </p>
                </div>
                <div className="rounded-xl border border-slate-200 bg-slate-50 p-4 tabular-nums">
                  <p className="text-[11px] font-semibold text-slate-500">Poin Esai</p>
                  <p className="mt-1 text-lg font-bold text-slate-900">
                    {resultData.manual_score ?? 0}
                  </p>
                </div>
                <div className="rounded-xl border border-slate-200 bg-slate-50 p-4 tabular-nums">
                  <p className="text-[11px] font-semibold text-slate-500">Poin Maksimal</p>
                  <p className="mt-1 text-lg font-bold text-slate-900">
                    {resultData.max_score ?? 0}
                  </p>
                </div>
              </div>

              {resultData.needs_essay_grading && (
                <div className="mt-4 rounded-xl border border-amber-200 bg-amber-50 px-4 py-3 text-xs font-semibold text-amber-950">
                  Nilai sementara ini belum termasuk soal esai yang sedang menunggu koreksi guru.
                </div>
              )}

              {resultData.items && resultData.items.length > 0 && (
                <div className="mt-6 space-y-3 border-t border-slate-200 pt-5">
                  <h2 className="text-sm font-bold text-slate-900">Rincian Jawaban</h2>
                  {resultData.items.map((item) => (
                    <div
                      key={item.exam_question_id}
                      className="rounded-xl border border-slate-200 bg-slate-50/50 p-4"
                    >
                      <div className="flex flex-wrap items-center justify-between gap-2">
                        <span className="text-xs font-bold text-slate-700 tabular-nums">
                          Soal #{item.order} · {CBT_QUESTION_TYPE_LABELS[item.question_type]}
                        </span>
                        <div className="flex items-center gap-2 tabular-nums">
                          {item.is_correct === true && (
                            <span className="inline-flex items-center gap-1 rounded-md border border-emerald-200 bg-emerald-50 px-2 py-0.5 text-[11px] font-bold text-emerald-800">
                              <CheckCircle2 className="size-3" />
                              Benar
                            </span>
                          )}
                          {item.is_correct === false && (
                            <span className="inline-flex items-center gap-1 rounded-md border border-rose-200 bg-rose-50 px-2 py-0.5 text-[11px] font-bold text-rose-800">
                              <XCircle className="size-3" />
                              Belum Tepat
                            </span>
                          )}
                          <span className="text-xs font-bold text-slate-700">
                            {item.points_awarded ?? 0} / {item.points} pt
                          </span>
                        </div>
                      </div>
                      <div className="mt-2 text-sm text-slate-900">
                        <MathHtml html={item.stem_html} />
                      </div>
                      <p className="mt-2 text-xs text-slate-700">
                        <b>Jawaban Anda:</b> {formatAnswerDisplay(item.student_answer)}
                      </p>
                      {item.correct_answer && (
                        <p className="mt-1 text-xs font-semibold text-emerald-800">
                          Kunci Jawaban: {formatAnswerDisplay(item.correct_answer)}
                        </p>
                      )}
                      {item.grader_feedback && (
                        <p className="mt-1 text-xs text-indigo-800">
                          <b>Catatan Guru:</b> {item.grader_feedback}
                        </p>
                      )}
                      {item.explanation_html && (
                        <div className="mt-2 rounded-lg border border-indigo-100 bg-white p-2.5 text-xs">
                          <p className="mb-0.5 font-bold text-indigo-900">Pembahasan:</p>
                          <MathHtml html={item.explanation_html} />
                        </div>
                      )}
                    </div>
                  ))}
                </div>
              )}
            </>
          ) : null}

          <div className="mt-6 flex flex-wrap items-center gap-3 border-t border-slate-100 pt-5">
            <button
              type="button"
              onClick={() => setViewMode("briefing")}
              className="inline-flex min-h-10 items-center gap-1.5 rounded-xl border border-[#E7DFD3] bg-white px-4 py-2 text-xs font-semibold text-slate-700 hover:bg-slate-50"
            >
              Ringkasan Ujian
            </button>
            {!isCbtTokenSession && (
              <Link
                href={`/kelas/${encodeURIComponent(exam.teaching_assignment_id)}`}
                className="inline-flex min-h-10 items-center gap-1.5 rounded-xl bg-slate-900 px-4 py-2 text-xs font-semibold text-white hover:bg-slate-800"
              >
                <ArrowLeft className="size-4" />
                Kembali ke Kelas
              </Link>
            )}
          </div>
        </div>
      </div>
    );
  }

  // --- VIEW 2: DISTRACTION-FREE CBT RUNNER ---
  if (!activeAttempt || activeAttempt.questions.length === 0) {
    return null;
  }

  const questions = activeAttempt.questions;
  const currentQ: StudentCBTQuestionDTO = questions[currentIdx] ?? questions[0];
  const currentEntry = answersMap[currentQ.exam_question_id];
  const currentAnswer = currentEntry?.answer ?? null;
  const currentFlagged = Boolean(currentEntry?.is_flagged);

  const answeredCount = questions.filter((q) =>
    isAnswerFilled(q.question_type, answersMap[q.exam_question_id]?.answer),
  ).length;
  const flaggedCount = questions.filter((q) =>
    Boolean(answersMap[q.exam_question_id]?.is_flagged),
  ).length;
  const unansweredCount = questions.length - answeredCount;

  const isCriticalTime = remainingSeconds <= 60;
  const isWarningTime = remainingSeconds > 60 && remainingSeconds <= 300;

  const renderPaletteGrid = () => (
    <div className="space-y-4">
      <div className="grid grid-cols-5 gap-2">
        {questions.map((q, idx) => {
          const entry = answersMap[q.exam_question_id];
          const answered = isAnswerFilled(q.question_type, entry?.answer);
          const flagged = Boolean(entry?.is_flagged);
          const isCurrent = idx === currentIdx;

          let tileCls = "border-slate-200 bg-slate-50 text-slate-700 hover:bg-slate-100";
          if (flagged) {
            tileCls = "border-amber-400 bg-amber-100 text-amber-950 font-bold";
          } else if (answered) {
            tileCls = "border-[#C2410C] bg-[#C2410C] text-white font-bold";
          }

          return (
            <button
              key={q.exam_question_id}
              type="button"
              onClick={() => navigateToQuestion(idx)}
              aria-label={`Soal nomor ${q.order}`}
              aria-current={isCurrent ? "step" : undefined}
              className={`relative flex h-10 items-center justify-center rounded-xl border text-xs tabular-nums transition ${tileCls} ${
                isCurrent ? "ring-2 ring-indigo-600 ring-offset-2" : ""
              }`}
            >
              {q.order}
              {flagged && (
                <span className="absolute top-0.5 right-0.5 size-2 rounded-full bg-amber-600" />
              )}
            </button>
          );
        })}
      </div>

      <div className="grid grid-cols-2 gap-2 border-t border-slate-100 pt-3 text-[11px] font-medium text-slate-600">
        <span className="inline-flex items-center gap-1.5">
          <span className="size-3 rounded bg-[#C2410C]" />
          Dijawab ({answeredCount})
        </span>
        <span className="inline-flex items-center gap-1.5">
          <span className="size-3 rounded border border-amber-400 bg-amber-100" />
          Ragu-ragu ({flaggedCount})
        </span>
        <span className="inline-flex items-center gap-1.5">
          <span className="size-3 rounded border border-slate-300 bg-slate-50" />
          Belum ({unansweredCount})
        </span>
        <span className="inline-flex items-center gap-1.5">
          <span className="size-3 rounded border-2 border-indigo-600 bg-white" />
          Aktif (#{currentQ.order})
        </span>
      </div>
    </div>
  );

  return (
    <div className="space-y-4">
      {/* Sticky Exam Status Bar */}
      <div className="sticky top-14 z-20 flex flex-wrap items-center justify-between gap-2.5 rounded-2xl border border-[#E7DFD3] bg-white/95 px-4 py-3 shadow-xs backdrop-blur-md">
        <div className="flex min-w-0 items-center gap-3">
          {/* Skew-corrected countdown timer */}
          <div
            role="timer"
            aria-live="off"
            className={`inline-flex items-center gap-2 rounded-xl border px-3 py-1.5 font-mono text-base font-bold tabular-nums ${
              isCriticalTime
                ? "animate-pulse border-rose-300 bg-rose-50 text-rose-700"
                : isWarningTime
                  ? "border-amber-300 bg-amber-50 text-amber-900"
                  : "border-slate-200 bg-slate-50 text-slate-900"
            }`}
          >
            <Clock className="size-4 shrink-0" />
            <span>{formatCountdownHMS(remainingSeconds)}</span>
          </div>

          <div className="hidden min-w-0 sm:block">
            <p className="truncate text-sm font-bold text-slate-900">{activeAttempt.exam_title}</p>
            <p className="text-[11px] font-medium text-slate-500 tabular-nums">
              Soal {currentQ.order} dari {questions.length} · Terjawab {answeredCount}/
              {questions.length}
            </p>
          </div>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          {/* Autosave status pill */}
          {saveStatus === "saved" && (
            <span className="inline-flex items-center gap-1 rounded-lg border border-emerald-200 bg-emerald-50 px-2.5 py-1 text-[11px] font-bold text-emerald-800">
              <Check className="size-3.5" />
              Tersimpan
            </span>
          )}
          {saveStatus === "saving" && (
            <span className="inline-flex items-center gap-1 rounded-lg border border-indigo-200 bg-indigo-50 px-2.5 py-1 text-[11px] font-bold text-indigo-800">
              <Loader2 className="size-3.5 animate-spin" />
              Menyimpan...
            </span>
          )}
          {saveStatus === "offline_queued" && (
            <span className="inline-flex items-center gap-1 rounded-lg border border-amber-300 bg-amber-50 px-2.5 py-1 text-[11px] font-bold text-amber-900">
              <CloudOff className="size-3.5" />
              Offline — Antre Simpan
            </span>
          )}
          {saveStatus === "error" && (
            <button
              type="button"
              onClick={() => void flushDirtyAnswers()}
              className="inline-flex items-center gap-1 rounded-lg border border-rose-300 bg-rose-50 px-2.5 py-1 text-[11px] font-bold text-rose-800 hover:bg-rose-100"
            >
              <RefreshCw className="size-3.5" />
              Gagal — Coba Lagi
            </button>
          )}

          {/* Mobile Navigator Drawer Button */}
          <button
            type="button"
            onClick={() => setNavDrawerOpen(true)}
            className="inline-flex min-h-9 items-center gap-1.5 rounded-xl border border-[#E7DFD3] bg-white px-3 py-1.5 text-xs font-semibold text-slate-700 hover:bg-slate-50 lg:hidden"
          >
            <Grid2x2 className="size-4 text-indigo-700" />
            <span className="tabular-nums">
              {answeredCount}/{questions.length}
            </span>
          </button>

          <button
            type="button"
            onClick={() => setConfirmSubmitOpen(true)}
            className="inline-flex min-h-9 items-center gap-1.5 rounded-xl bg-[#C2410C] px-3.5 py-1.5 text-xs font-bold text-white shadow-xs transition hover:bg-[#9A3412]"
          >
            <Send className="size-3.5" />
            Kumpulkan Ujian
          </button>
        </div>
      </div>

      {/* Main Split Layout: Question Pane + Desktop Navigator */}
      <div className="grid grid-cols-1 gap-5 lg:grid-cols-12">
        {/* Question Card */}
        <section className="rounded-2xl border border-[#E7DFD3] bg-white p-5 shadow-xs sm:p-7 lg:col-span-8">
          <div className="flex flex-wrap items-center justify-between gap-2 border-b border-slate-100 pb-3.5">
            <div className="flex items-center gap-2">
              <span className="inline-flex h-8 min-w-8 items-center justify-center rounded-lg bg-indigo-700 px-2.5 text-xs font-bold text-white tabular-nums">
                No. {currentQ.order}
              </span>
              <span className="rounded-md border border-slate-200 bg-slate-50 px-2 py-0.5 text-[11px] font-semibold text-slate-600">
                {CBT_QUESTION_TYPE_LABELS[currentQ.question_type]}
              </span>
              <span className="text-[11px] font-semibold text-slate-500 tabular-nums">
                ({currentQ.points} poin)
              </span>
            </div>

            <button
              type="button"
              onClick={() =>
                updateLocalAnswer(currentQ.exam_question_id, { is_flagged: !currentFlagged })
              }
              className={`inline-flex min-h-9 items-center gap-1.5 rounded-xl border px-3 py-1.5 text-xs font-bold transition ${
                currentFlagged
                  ? "border-amber-400 bg-amber-50 text-amber-900"
                  : "border-[#E7DFD3] bg-white text-slate-600 hover:bg-slate-50"
              }`}
            >
              <Flag className={`size-3.5 ${currentFlagged ? "fill-amber-500 text-amber-600" : ""}`} />
              {currentFlagged ? "Ditandai Ragu-ragu" : "Ragu-ragu"}
            </button>
          </div>

          {/* Stem & Media */}
          <div className="mt-5 text-[15px] leading-relaxed text-slate-900">
            <MathHtml html={currentQ.stem_html} />
          </div>

          {currentQ.media_object_id && (
            <div className="mt-4">
              <AuthenticatedQuestionImage mediaId={currentQ.media_object_id} />
            </div>
          )}

          {/* Answer Input Area */}
          <div className="mt-6 space-y-2.5">
            {currentQ.question_type === "mcq_single" && (
              <div role="radiogroup" aria-label="Pilihan jawaban" className="space-y-2.5">
                {(currentQ.options ?? []).map((opt) => {
                  const selected =
                    currentAnswer &&
                    "selected_key" in currentAnswer &&
                    currentAnswer.selected_key === opt.key;
                  return (
                    <button
                      key={opt.key}
                      type="button"
                      role="radio"
                      aria-checked={Boolean(selected)}
                      onClick={() =>
                        updateLocalAnswer(currentQ.exam_question_id, {
                          answer: { selected_key: opt.key },
                        })
                      }
                      className={`flex min-h-13 w-full items-start gap-3 rounded-xl border p-3.5 text-left transition ${
                        selected
                          ? "border-[#C2410C] bg-[#FFF3EB]/75 ring-1 ring-emerald-600/30"
                          : "border-[#E7DFD3] bg-white hover:border-slate-300 hover:bg-slate-50/70"
                      }`}
                    >
                      <span
                        className={`mt-0.5 inline-flex size-7 shrink-0 items-center justify-center rounded-lg border font-mono text-xs font-bold ${
                          selected
                            ? "border-emerald-700 bg-[#C2410C] text-white"
                            : "border-slate-300 bg-slate-50 text-slate-700"
                        }`}
                      >
                        {opt.key}
                      </span>
                      <div className="min-w-0 flex-1 space-y-2 text-sm text-slate-900">
                        {opt.text_html && <MathHtml html={opt.text_html} inline />}
                        {opt.media_object_id && (
                          <div>
                            <AuthenticatedQuestionImage
                              mediaId={opt.media_object_id}
                              maxHeightClass="max-h-40"
                            />
                          </div>
                        )}
                      </div>
                    </button>
                  );
                })}
              </div>
            )}

            {currentQ.question_type === "mcq_multi" && (
              <div className="space-y-2.5">
                <p className="text-xs font-semibold text-slate-500">
                  Pilih satu atau lebih jawaban yang benar:
                </p>
                {(currentQ.options ?? []).map((opt) => {
                  const currentKeys =
                    currentAnswer && "selected_keys" in currentAnswer
                      ? currentAnswer.selected_keys
                      : [];
                  const selected = currentKeys.includes(opt.key);
                  return (
                    <button
                      key={opt.key}
                      type="button"
                      role="checkbox"
                      aria-checked={selected}
                      onClick={() => {
                        const nextKeys = selected
                          ? currentKeys.filter((k) => k !== opt.key)
                          : [...currentKeys, opt.key];
                        updateLocalAnswer(currentQ.exam_question_id, {
                          answer: nextKeys.length > 0 ? { selected_keys: nextKeys } : null,
                        });
                      }}
                      className={`flex min-h-13 w-full items-start gap-3 rounded-xl border p-3.5 text-left transition ${
                        selected
                          ? "border-[#C2410C] bg-[#FFF3EB]/75 ring-1 ring-emerald-600/30"
                          : "border-[#E7DFD3] bg-white hover:border-slate-300 hover:bg-slate-50/70"
                      }`}
                    >
                      <span
                        className={`mt-0.5 inline-flex size-6 shrink-0 items-center justify-center rounded-md border ${
                          selected
                            ? "border-emerald-700 bg-[#C2410C] text-white"
                            : "border-slate-300 bg-white"
                        }`}
                      >
                        {selected && <Check className="size-3.5" />}
                      </span>
                      <span className="mt-0.5 font-mono text-xs font-bold text-slate-700">
                        {opt.key}.
                      </span>
                      <div className="min-w-0 flex-1 space-y-2 text-sm text-slate-900">
                        {opt.text_html && <MathHtml html={opt.text_html} inline />}
                        {opt.media_object_id && (
                          <div>
                            <AuthenticatedQuestionImage
                              mediaId={opt.media_object_id}
                              maxHeightClass="max-h-40"
                            />
                          </div>
                        )}
                      </div>
                    </button>
                  );
                })}
              </div>
            )}

            {currentQ.question_type === "true_false" && (
              <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                {[
                  { val: true, label: "Benar" },
                  { val: false, label: "Salah" },
                ].map((choice) => {
                  const selected =
                    currentAnswer && "value" in currentAnswer && currentAnswer.value === choice.val;
                  return (
                    <button
                      key={String(choice.val)}
                      type="button"
                      onClick={() =>
                        updateLocalAnswer(currentQ.exam_question_id, {
                          answer: { value: choice.val },
                        })
                      }
                      className={`min-h-14 rounded-xl border px-4 py-3 text-sm font-bold transition ${
                        selected
                          ? "border-[#C2410C] bg-[#FFF3EB] text-[#7C2D12] ring-1 ring-emerald-600/30"
                          : "border-[#E7DFD3] bg-white text-slate-700 hover:border-slate-300 hover:bg-slate-50"
                      }`}
                    >
                      {choice.label}
                    </button>
                  );
                })}
              </div>
            )}

            {currentQ.question_type === "short_answer" && (
              <div>
                <label
                  htmlFor="cbt-short-answer"
                  className="mb-1.5 block text-xs font-semibold text-slate-700"
                >
                  Jawaban Singkat Anda
                </label>
                <input
                  id="cbt-short-answer"
                  type="text"
                  value={currentAnswer && "text" in currentAnswer ? currentAnswer.text : ""}
                  onChange={(e) => {
                    const text = e.target.value;
                    updateLocalAnswer(currentQ.exam_question_id, {
                      answer: text.length > 0 ? { text } : null,
                    });
                  }}
                  placeholder="Ketik jawaban singkat di sini..."
                  className="min-h-12 w-full rounded-xl border border-slate-300 bg-white px-4 text-sm font-medium text-slate-900 focus:border-[#C2410C]"
                />
              </div>
            )}

            {currentQ.question_type === "essay" && (
              <div>
                <div className="mb-1.5 flex items-center justify-between">
                  <label
                    htmlFor="cbt-essay-answer"
                    className="text-xs font-semibold text-slate-700"
                  >
                    Jawaban Uraian / Esai
                  </label>
                  <span className="text-[11px] text-slate-500 tabular-nums">
                    {(currentAnswer && "text" in currentAnswer ? currentAnswer.text : "").length}{" "}
                    karakter
                  </span>
                </div>
                <textarea
                  id="cbt-essay-answer"
                  rows={7}
                  value={currentAnswer && "text" in currentAnswer ? currentAnswer.text : ""}
                  onChange={(e) => {
                    const text = e.target.value;
                    updateLocalAnswer(currentQ.exam_question_id, {
                      answer: text.length > 0 ? { text } : null,
                    });
                  }}
                  placeholder="Tulis uraian jawaban Anda secara jelas dan terstruktur..."
                  className="w-full rounded-xl border border-slate-300 bg-white p-4 text-sm leading-relaxed text-slate-900 focus:border-[#C2410C]"
                />
              </div>
            )}
          </div>

          {/* Prev / Next Footer */}
          <div className="mt-7 flex items-center justify-between gap-3 border-t border-slate-100 pt-5">
            <button
              type="button"
              disabled={currentIdx === 0}
              onClick={() => navigateToQuestion(currentIdx - 1)}
              className="inline-flex min-h-11 items-center gap-2 rounded-xl border border-[#E7DFD3] bg-white px-4 py-2 text-xs font-bold text-slate-700 transition hover:bg-slate-50 disabled:cursor-not-allowed disabled:opacity-40"
            >
              <ArrowLeft className="size-4" />
              Sebelumnya
            </button>

            {currentIdx < questions.length - 1 ? (
              <button
                type="button"
                onClick={() => navigateToQuestion(currentIdx + 1)}
                className="inline-flex min-h-11 items-center gap-2 rounded-xl bg-indigo-700 px-5 py-2 text-xs font-bold text-white transition hover:bg-indigo-800"
              >
                Berikutnya
                <ArrowRight className="size-4" />
              </button>
            ) : (
              <button
                type="button"
                onClick={() => setConfirmSubmitOpen(true)}
                className="inline-flex min-h-11 items-center gap-2 rounded-xl bg-[#C2410C] px-5 py-2 text-xs font-bold text-white transition hover:bg-[#9A3412]"
              >
                <Send className="size-4" />
                Selesai &amp; Kumpulkan
              </button>
            )}
          </div>
        </section>

        {/* Desktop Question Navigator */}
        <aside className="hidden lg:col-span-4 lg:block">
          <div className="sticky top-32 rounded-2xl border border-[#E7DFD3] bg-white p-5 shadow-xs">
            <div className="mb-3.5 flex items-center justify-between">
              <h2 className="text-xs font-bold uppercase tracking-wider text-slate-500">
                Navigasi Soal
              </h2>
              <span className="text-xs font-bold text-slate-700 tabular-nums">
                {answeredCount}/{questions.length} dijawab
              </span>
            </div>
            {renderPaletteGrid()}
          </div>
        </aside>
      </div>

      {/* Mobile Question Navigator Drawer */}
      {navDrawerOpen && (
        <div
          role="dialog"
          aria-modal="true"
          className="fixed inset-0 z-50 flex items-end justify-center bg-slate-900/50 backdrop-blur-xs lg:hidden"
          onClick={() => setNavDrawerOpen(false)}
        >
          <div
            onClick={(e) => e.stopPropagation()}
            className="max-h-[75vh] w-full rounded-t-2xl bg-white p-5 shadow-2xl"
          >
            <div className="mb-4 flex items-center justify-between">
              <h2 className="text-sm font-bold text-slate-900">Navigasi Soal</h2>
              <button
                type="button"
                onClick={() => setNavDrawerOpen(false)}
                className="inline-flex size-8 items-center justify-center rounded-lg text-slate-500 hover:bg-slate-100"
              >
                <X className="size-4" />
              </button>
            </div>
            <div className="overflow-y-auto">{renderPaletteGrid()}</div>
          </div>
        </div>
      )}

      {/* Submit Confirmation Modal */}
      {confirmSubmitOpen && (
        <div
          role="dialog"
          aria-modal="true"
          className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/55 p-4 backdrop-blur-xs"
        >
          <div className="w-full max-w-md rounded-2xl border border-[#E7DFD3] bg-white p-6 shadow-2xl">
            <h2 className="text-base font-bold text-slate-900">Kumpulkan Ujian Sekarang?</h2>
            <p className="mt-1.5 text-xs leading-relaxed text-slate-600">
              Setelah dikumpulkan, jawaban tidak dapat diubah lagi. Pastikan seluruh soal telah
              diperiksa.
            </p>

            <div className="mt-4 grid grid-cols-3 gap-2 text-center tabular-nums">
              <div className="rounded-xl border border-emerald-200 bg-emerald-50 p-2.5">
                <p className="text-base font-bold text-emerald-900">{answeredCount}</p>
                <p className="text-[11px] font-medium text-emerald-700">Dijawab</p>
              </div>
              <div className="rounded-xl border border-amber-200 bg-amber-50 p-2.5">
                <p className="text-base font-bold text-amber-900">{flaggedCount}</p>
                <p className="text-[11px] font-medium text-amber-800">Ragu-ragu</p>
              </div>
              <div className="rounded-xl border border-slate-200 bg-slate-50 p-2.5">
                <p className="text-base font-bold text-slate-900">{unansweredCount}</p>
                <p className="text-[11px] font-medium text-slate-600">Kosong</p>
              </div>
            </div>

            {unansweredCount > 0 && (
              <div className="mt-3 flex items-start gap-2 rounded-xl border border-amber-200 bg-amber-50 px-3 py-2.5 text-xs font-semibold text-amber-900">
                <AlertTriangle className="mt-0.5 size-4 shrink-0 text-amber-700" />
                <span>Masih ada {unansweredCount} soal yang belum dijawab.</span>
              </div>
            )}

            <div className="mt-5 flex justify-end gap-2">
              <button
                type="button"
                disabled={submittingAttempt}
                onClick={() => setConfirmSubmitOpen(false)}
                className="min-h-10 rounded-xl border border-slate-200 px-4 py-2 text-xs font-semibold text-slate-700 hover:bg-slate-50"
              >
                Periksa Lagi
              </button>
              <button
                type="button"
                disabled={submittingAttempt}
                onClick={() => void handleConfirmSubmit()}
                className="inline-flex min-h-10 items-center gap-2 rounded-xl bg-[#C2410C] px-5 py-2 text-xs font-bold text-white hover:bg-[#9A3412] disabled:opacity-60"
              >
                {submittingAttempt && <Loader2 className="size-3.5 animate-spin" />}
                Ya, Kumpulkan
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
