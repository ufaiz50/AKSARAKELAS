"use client";

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { isLockedError } from "@/components/ui/form-field";
import type { AutosaveState } from "@/components/ui/grade-table-container";

export type SaveCellArgs = {
  key: string;
  payload: Record<string, unknown>;
  gradeId?: string;
  previous?: Record<string, unknown>;
};

type Options<T extends SaveCellArgs> = {
  save: (args: T) => Promise<void>;
  applyOptimistic?: (args: T) => void;
  rollback?: (args: T) => void;
  onError?: (args: T, message: string, locked: boolean) => void;
  debounceMs?: number;
};

export function useCellAutosave<T extends SaveCellArgs>({ save, applyOptimistic, rollback, onError, debounceMs = 350 }: Options<T>) {
  const [statuses, setStatuses] = useState<Record<string, AutosaveState>>({});
  const pendingArgs = useRef(new Map<string, T>());
  const timers = useRef(new Map<string, ReturnType<typeof setTimeout>>());

  const handlers = useRef({ save, applyOptimistic, rollback, onError });
  handlers.current = { save, applyOptimistic, rollback, onError };

  const flush = useCallback(async (key: string) => {
    const timer = timers.current.get(key);
    if (timer) {
      clearTimeout(timer);
      timers.current.delete(key);
    }
    const args = pendingArgs.current.get(key);
    if (!args) return;

    setStatuses((prev) => ({ ...prev, [key]: "saving" }));
    try {
      await handlers.current.save(args);
      setStatuses((prev) => ({ ...prev, [key]: "saved" }));
    } catch (error: unknown) {
      handlers.current.rollback?.(args);
      const locked = isLockedError(error);
      const message = locked
        ? "Data sedang dikunci (423)."
        : (error as { response?: { data?: { error?: string } } })?.response?.data?.error ?? "Gagal menyimpan nilai.";
      setStatuses((prev) => ({ ...prev, [key]: locked ? "locked" : "error" }));
      handlers.current.onError?.(args, message, locked);
    }
  }, []);

  const queue = useCallback((args: T, delay = debounceMs) => {
    const key = args.key;
    const previousTimer = timers.current.get(key);
    if (previousTimer) clearTimeout(previousTimer);

    handlers.current.applyOptimistic?.(args);
    pendingArgs.current.set(key, args);
    setStatuses((prev) => ({ ...prev, [key]: "saving" }));

    const timer = setTimeout(() => { void flush(key); }, delay);
    timers.current.set(key, timer);
  }, [debounceMs, flush]);

  const retry = useCallback((key: string) => {
    const args = pendingArgs.current.get(key);
    if (args) queue(args, 0);
  }, [queue]);

  useEffect(() => () => {
    timers.current.forEach((timer) => clearTimeout(timer));
    timers.current.clear();
  }, []);

  const unsettledCount = useMemo(
    () => Object.values(statuses).filter((status) => status === "saving" || status === "error" || status === "locked").length,
    [statuses],
  );

  useEffect(() => {
    if (unsettledCount === 0) return;
    const warn = (event: BeforeUnloadEvent) => {
      event.preventDefault();
      event.returnValue = "";
    };
    window.addEventListener("beforeunload", warn);
    return () => window.removeEventListener("beforeunload", warn);
  }, [unsettledCount]);

  return { statuses, queue, retry, unsettledCount };
}
