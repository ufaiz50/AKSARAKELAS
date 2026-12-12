"use client";

import { useEffect, useId, useRef } from "react";
import { createPortal } from "react-dom";
import { X } from "lucide-react";

type ModalProps = {
  open: boolean;
  title: string;
  onClose: () => void;
  children: React.ReactNode;
};

const focusableSelector = 'button:not([disabled]), [href], input:not([disabled]):not([type="hidden"]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])';

export function Modal({ open, title, onClose, children }: ModalProps) {
  const titleId = useId();
  const dialogRef = useRef<HTMLDivElement>(null);
  const previousFocus = useRef<HTMLElement | null>(null);
  const onCloseRef = useRef(onClose);
  onCloseRef.current = onClose;

  useEffect(() => {
    if (!open) return;

    previousFocus.current = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    const focusTimer = window.setTimeout(() => {
      const focusable = dialogRef.current?.querySelectorAll<HTMLElement>(focusableSelector);
      (focusable?.[0] ?? dialogRef.current)?.focus();
    }, 0);

    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === "Escape") {
        event.preventDefault();
        onCloseRef.current();
        return;
      }
      if (event.key !== "Tab" || !dialogRef.current) return;
      const focusable = Array.from(dialogRef.current.querySelectorAll<HTMLElement>(focusableSelector)).filter((element) => element.offsetParent !== null);
      if (focusable.length === 0) {
        event.preventDefault();
        dialogRef.current.focus();
        return;
      }
      const first = focusable[0];
      const last = focusable[focusable.length - 1];
      if (event.shiftKey && document.activeElement === first) {
        event.preventDefault();
        last.focus();
      } else if (!event.shiftKey && document.activeElement === last) {
        event.preventDefault();
        first.focus();
      }
    };

    document.addEventListener("keydown", onKeyDown);
    const previousOverflow = document.body.style.overflow;
    document.body.style.overflow = "hidden";

    return () => {
      window.clearTimeout(focusTimer);
      document.removeEventListener("keydown", onKeyDown);
      document.body.style.overflow = previousOverflow;
      previousFocus.current?.focus();
    };
  }, [open]);

  if (!open || typeof document === "undefined") return null;

  return createPortal(
    <div className="fixed inset-0 z-[100] flex items-end justify-center p-2 sm:items-center sm:p-4">
      <button className="absolute inset-0 bg-[#1C1917]/55 backdrop-blur-[2px]" onClick={() => onCloseRef.current()} aria-label="Close modal" />

      <div
        ref={dialogRef}
        role="dialog"
        aria-modal="true"
        aria-labelledby={titleId}
        tabIndex={-1}
        className="relative max-h-[90dvh] w-full max-w-5xl overflow-y-auto rounded-t-2xl border border-[#E7DFD3] bg-white p-4 shadow-2xl outline-none animate-in fade-in zoom-in-95 sm:max-h-[85vh] sm:rounded-2xl sm:p-5 md:p-6 [&_.modal-footer]:sticky [&_.modal-footer]:-bottom-4 sm:[&_.modal-footer]:-bottom-5 md:[&_.modal-footer]:-bottom-6 [&_.modal-footer]:z-20 [&_.modal-footer]:-mx-4 [&_.modal-footer]:-mb-4 [&_.modal-footer]:mt-4 [&_.modal-footer]:border-t [&_.modal-footer]:border-[#E7DFD3] [&_.modal-footer]:bg-white [&_.modal-footer]:px-4 [&_.modal-footer]:pb-4 [&_.modal-footer]:pt-4 sm:[&_.modal-footer]:-mx-5 sm:[&_.modal-footer]:-mb-5 sm:[&_.modal-footer]:px-5 sm:[&_.modal-footer]:pb-5 md:[&_.modal-footer]:-mx-6 md:[&_.modal-footer]:-mb-6 md:[&_.modal-footer]:px-6 md:[&_.modal-footer]:pb-6"
      >
        <div className="mb-4 flex items-center justify-between">
          <h2 id={titleId} className="font-display text-lg font-bold text-[#1C1917]">{title}</h2>
          <button
            onClick={() => onCloseRef.current()}
            className="inline-flex min-h-11 min-w-11 items-center justify-center rounded-xl border border-[#E7DFD3] p-1.5 text-[#57534E] transition duration-150 hover:bg-[#FAF7F2] hover:text-[#1C1917]"
            aria-label="Close"
          >
            <X className="size-4" />
          </button>
        </div>

        {children}
      </div>
    </div>,
    document.body,
  );
}
