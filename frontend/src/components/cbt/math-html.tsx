"use client";

import { useEffect, useMemo, useState } from "react";
import katex from "katex";
import { Loader2, ZoomIn, X } from "lucide-react";
import {
  extractInternalMediaId,
  fetchAuthenticatedMediaBlob,
  sanitizeHtmlClient,
} from "@/lib/lms-helpers";

type MathSegment =
  | { kind: "text"; value: string }
  | { kind: "math"; expr: string; displayMode: boolean };

/**
 * Splits plain text into literal text & LaTeX segments (`$$...$$` display or `$...$` inline).
 * Respects escaped `\$`.
 */
function splitMathSegments(input: string): MathSegment[] {
  if (!input.includes("$")) {
    return [{ kind: "text", value: input }];
  }
  const segments: MathSegment[] = [];
  let cursor = 0;
  let textBuf = "";

  const flushText = () => {
    if (textBuf) {
      segments.push({ kind: "text", value: textBuf });
      textBuf = "";
    }
  };

  while (cursor < input.length) {
    if (input[cursor] === "\\" && input[cursor + 1] === "$") {
      textBuf += "$";
      cursor += 2;
      continue;
    }

    if (input[cursor] === "$") {
      const isDisplay = input[cursor + 1] === "$";
      const delimLen = isDisplay ? 2 : 1;
      const start = cursor + delimLen;
      let end = -1;

      for (let i = start; i < input.length; i++) {
        if (input[i] === "\\" && input[i + 1] === "$") {
          i++;
          continue;
        }
        if (isDisplay) {
          if (input[i] === "$" && input[i + 1] === "$") {
            end = i;
            break;
          }
        } else {
          if (input[i] === "$" && input[i + 1] !== "$") {
            end = i;
            break;
          }
        }
      }

      if (end > start) {
        const expr = input.slice(start, end).trim();
        if (expr.length > 0) {
          flushText();
          segments.push({ kind: "math", expr, displayMode: isDisplay });
          cursor = end + delimLen;
          continue;
        }
      }
    }

    textBuf += input[cursor];
    cursor++;
  }

  flushText();
  return segments;
}

function collectInternalMediaIds(sanitizedHtml: string): string[] {
  if (!sanitizedHtml || typeof window === "undefined") return [];
  const parser = new DOMParser();
  const doc = parser.parseFromString(sanitizedHtml, "text/html");
  const ids = new Set<string>();
  doc.body.querySelectorAll("img[src]").forEach((img) => {
    const id = extractInternalMediaId(img.getAttribute("src"));
    if (id) ids.add(id);
  });
  return Array.from(ids);
}

/**
 * Renders sanitized HTML + safe KaTeX (`trust: false`, `throwOnError: false`) for `$...$` and `$$...$$`,
 * and hydrates internal `/api/v1/media/<id>/stream` images via authenticated blob URLs with cleanup.
 */
export function MathHtml({
  html,
  className = "",
  inline = false,
}: {
  html?: string | null;
  className?: string;
  inline?: boolean;
}) {
  const sanitized = useMemo(() => sanitizeHtmlClient(html ?? ""), [html]);
  const mediaIds = useMemo(() => collectInternalMediaIds(sanitized), [sanitized]);
  const mediaIdsKey = mediaIds.join(",");

  const [blobUrls, setBlobUrls] = useState<Record<string, string>>({});
  const [failedIds, setFailedIds] = useState<Record<string, boolean>>({});

  useEffect(() => {
    if (!mediaIdsKey) return;
    const ids = mediaIdsKey.split(",").filter(Boolean);
    let active = true;
    const revokers: Array<() => void> = [];

    void Promise.allSettled(
      ids.map(async (id) => {
        const res = await fetchAuthenticatedMediaBlob(id);
        return { id, res };
      }),
    ).then((results) => {
      const nextUrls: Record<string, string> = {};
      const nextFailed: Record<string, boolean> = {};

      results.forEach((result, idx) => {
        const id = ids[idx];
        if (result.status === "fulfilled") {
          if (!active) {
            result.value.res.revoke();
            return;
          }
          revokers.push(result.value.res.revoke);
          nextUrls[id] = result.value.res.url;
        } else {
          nextFailed[id] = true;
        }
      });

      if (active) {
        setBlobUrls(nextUrls);
        setFailedIds(nextFailed);
      }
    });

    return () => {
      active = false;
      for (const revoke of revokers) {
        revoke();
      }
      setBlobUrls({});
      setFailedIds({});
    };
  }, [mediaIdsKey]);

  const renderedHtml = useMemo(() => {
    if (!sanitized || typeof window === "undefined") {
      return "";
    }
    const parser = new DOMParser();
    const doc = parser.parseFromString(sanitized, "text/html");

    // 1. Hydrate internal authenticated images
    if (mediaIds.length > 0) {
      doc.body.querySelectorAll("img[src]").forEach((img) => {
        const id = extractInternalMediaId(img.getAttribute("src"));
        if (!id) return;
        const hydratedSrc = blobUrls[id];
        if (hydratedSrc) {
          img.setAttribute("src", hydratedSrc);
          return;
        }
        const placeholder = doc.createElement("span");
        if (failedIds[id]) {
          placeholder.className =
            "my-2 inline-flex items-center rounded-xl border border-slate-200 bg-slate-50 px-3 py-2 text-xs font-medium text-slate-500";
          placeholder.textContent = "Gambar tidak dapat dimuat";
        } else {
          placeholder.className =
            "my-2 inline-flex h-32 w-full max-w-sm animate-pulse items-center justify-center rounded-xl border border-slate-200 bg-slate-100 text-xs font-medium text-slate-500";
          placeholder.textContent = "Memuat gambar...";
        }
        img.replaceWith(placeholder);
      });
    }

    // 2. Render KaTeX ONLY inside text nodes (post-sanitization so zero XSS is possible)
    const walker = doc.createTreeWalker(doc.body, NodeFilter.SHOW_TEXT);
    const textNodes: Text[] = [];
    let current = walker.nextNode();
    while (current) {
      const parentTag = current.parentElement?.tagName.toLowerCase() ?? "";
      if (
        parentTag !== "code" &&
        parentTag !== "pre" &&
        current.nodeValue &&
        current.nodeValue.includes("$")
      ) {
        textNodes.push(current as Text);
      }
      current = walker.nextNode();
    }

    for (const node of textNodes) {
      const raw = node.nodeValue ?? "";
      const segments = splitMathSegments(raw);
      if (segments.length === 1 && segments[0].kind === "text") {
        continue;
      }
      const frag = doc.createDocumentFragment();
      for (const seg of segments) {
        if (seg.kind === "text") {
          frag.appendChild(doc.createTextNode(seg.value));
        } else {
          const wrapper = doc.createElement(seg.displayMode ? "div" : "span");
          if (seg.displayMode) {
            wrapper.className = "my-2 overflow-x-auto py-1";
          }
          wrapper.innerHTML = katex.renderToString(seg.expr, {
            displayMode: seg.displayMode,
            throwOnError: false,
            trust: false,
            strict: "ignore",
          });
          frag.appendChild(wrapper);
        }
      }
      node.parentNode?.replaceChild(frag, node);
    }

    return doc.body.innerHTML;
  }, [sanitized, mediaIds.length, blobUrls, failedIds]);

  if (!renderedHtml) return null;

  if (inline) {
    return (
      <span
        className={`break-words [&_.katex]:text-[1em] [&_img]:inline-block [&_img]:max-h-40 [&_img]:rounded-lg [&_p]:inline ${className}`}
        dangerouslySetInnerHTML={{ __html: renderedHtml }}
      />
    );
  }

  return (
    <div
      className={`prose prose-sm prose-slate max-w-none break-words [&_.katex-display]:overflow-x-auto [&_a]:text-emerald-700 [&_a]:underline [&_img]:max-h-80 [&_img]:rounded-xl [&_img]:border [&_img]:border-slate-200 ${className}`}
      dangerouslySetInnerHTML={{ __html: renderedHtml }}
    />
  );
}

/**
 * Authenticated image preview for a CBT question or option `media_object_id`,
 * with zoom lightbox and automatic `URL.revokeObjectURL` cleanup.
 */
export function AuthenticatedQuestionImage({
  mediaId,
  alt = "Gambar soal",
  maxHeightClass = "max-h-72",
}: {
  mediaId: string;
  alt?: string;
  maxHeightClass?: string;
}) {
  const [blobUrl, setBlobUrl] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);
  const [failed, setFailed] = useState(false);
  const [zoomed, setZoomed] = useState(false);

  useEffect(() => {
    let active = true;
    let revokeFn: (() => void) | null = null;
    setLoading(true);
    setFailed(false);

    void fetchAuthenticatedMediaBlob(mediaId)
      .then((res) => {
        if (!active) {
          res.revoke();
          return;
        }
        revokeFn = res.revoke;
        setBlobUrl(res.url);
      })
      .catch(() => {
        if (active) setFailed(true);
      })
      .finally(() => {
        if (active) setLoading(false);
      });

    return () => {
      active = false;
      if (revokeFn) revokeFn();
    };
  }, [mediaId]);

  if (loading) {
    return (
      <div className="flex h-36 w-full max-w-md items-center justify-center rounded-xl border border-slate-200 bg-slate-50 text-xs font-medium text-slate-500">
        <Loader2 className="mr-2 size-4 animate-spin text-[#C2410C]" />
        Memuat gambar soal...
      </div>
    );
  }

  if (failed || !blobUrl) {
    return (
      <div className="inline-flex items-center rounded-xl border border-slate-200 bg-slate-50 px-3 py-2 text-xs font-medium text-slate-500">
        Gambar tidak dapat dimuat
      </div>
    );
  }

  return (
    <>
      <div className="group relative inline-block overflow-hidden rounded-xl border border-slate-200 bg-white">
        {/* eslint-disable-next-line @next/next/no-img-element */}
        <img
          src={blobUrl}
          alt={alt}
          onClick={() => setZoomed(true)}
          className={`${maxHeightClass} cursor-zoom-in object-contain bg-white`}
        />
        <button
          type="button"
          onClick={() => setZoomed(true)}
          aria-label="Perbesar gambar"
          className="absolute right-2 bottom-2 inline-flex size-8 items-center justify-center rounded-lg bg-slate-900/70 text-white opacity-90 transition hover:bg-slate-900"
        >
          <ZoomIn className="size-4" />
        </button>
      </div>

      {zoomed && (
        <div
          role="dialog"
          aria-modal="true"
          onClick={() => setZoomed(false)}
          className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/80 p-4 backdrop-blur-xs"
        >
          <button
            type="button"
            onClick={() => setZoomed(false)}
            aria-label="Tutup pratinjau"
            className="absolute top-4 right-4 inline-flex size-10 items-center justify-center rounded-xl bg-white/15 text-white hover:bg-white/25"
          >
            <X className="size-5" />
          </button>
          {/* eslint-disable-next-line @next/next/no-img-element */}
          <img
            src={blobUrl}
            alt={alt}
            onClick={(e) => e.stopPropagation()}
            className="max-h-[88vh] max-w-[92vw] rounded-xl bg-white object-contain shadow-2xl"
          />
        </div>
      )}
    </>
  );
}
