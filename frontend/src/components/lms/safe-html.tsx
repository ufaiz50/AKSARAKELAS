"use client";

import { useEffect, useMemo, useState } from "react";
import { Download, ExternalLink, FileText, Loader2 } from "lucide-react";
import {
  downloadMediaFile,
  extractInternalMediaId,
  fetchAuthenticatedMediaBlob,
  fetchMediaBlob,
  sanitizeHtmlClient,
} from "@/lib/lms-helpers";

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

export function SafeHtml({
  html,
  className = "",
}: {
  html?: string | null;
  className?: string;
}) {
  const sanitized = useMemo(() => sanitizeHtmlClient(html ?? ""), [html]);
  const mediaIds = useMemo(() => collectInternalMediaIds(sanitized), [sanitized]);
  const mediaIdsKey = mediaIds.join(",");

  const [blobUrls, setBlobUrls] = useState<Record<string, string>>({});
  const [failedIds, setFailedIds] = useState<Record<string, boolean>>({});

  useEffect(() => {
    if (!mediaIdsKey) {
      return;
    }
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

  const hydratedHtml = useMemo(() => {
    if (!sanitized || mediaIds.length === 0 || typeof window === "undefined") {
      return sanitized;
    }
    const parser = new DOMParser();
    const doc = parser.parseFromString(sanitized, "text/html");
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
        placeholder.textContent = img.getAttribute("alt")?.trim()
          ? `Gambar tidak dapat dimuat (${img.getAttribute("alt")!.trim()})`
          : "Gambar tidak dapat dimuat";
      } else {
        placeholder.className =
          "my-2 inline-flex h-36 w-full max-w-md animate-pulse items-center justify-center rounded-xl border border-slate-200 bg-slate-100 text-xs font-medium text-slate-500";
        placeholder.textContent = "Memuat gambar...";
      }
      img.replaceWith(placeholder);
    });
    return doc.body.innerHTML;
  }, [sanitized, mediaIds.length, blobUrls, failedIds]);

  if (!hydratedHtml) return null;
  return (
    <div
      className={`prose prose-sm prose-slate max-w-none break-words [&_a]:text-emerald-700 [&_a]:underline [&_img]:max-h-96 [&_img]:rounded-xl [&_img]:border [&_img]:border-slate-200 ${className}`}
      dangerouslySetInnerHTML={{ __html: hydratedHtml }}
    />
  );
}

export function AuthenticatedMediaPreview({
  mediaId,
  mimeType,
  fileName,
}: {
  mediaId: string;
  mimeType?: string;
  fileName?: string;
}) {
  const [blobUrl, setBlobUrl] = useState<string | null>(null);
  const [resolvedMime, setResolvedMime] = useState<string>(mimeType || "");
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    let active = true;
    let revokeFn: (() => void) | null = null;
    setLoading(true);
    setError(null);

    void fetchMediaBlob(mediaId)
      .then((res) => {
        if (!active) {
          res.revoke();
          return;
        }
        revokeFn = res.revoke;
        setBlobUrl(res.url);
        setResolvedMime(mimeType || res.mimeType);
      })
      .catch(() => {
        if (active) setError("Pratinjau berkas tidak dapat dimuat.");
      })
      .finally(() => {
        if (active) setLoading(false);
      });

    return () => {
      active = false;
      if (revokeFn) revokeFn();
    };
  }, [mediaId, mimeType]);

  const lowerMime = resolvedMime.toLowerCase();
  const isImage = lowerMime.startsWith("image/");
  const isPdf = lowerMime === "application/pdf";

  if (loading) {
    return (
      <div className="flex h-44 items-center justify-center rounded-xl border border-slate-200 bg-slate-50 text-xs font-medium text-slate-500">
        <Loader2 className="mr-2 size-4 animate-spin text-emerald-700" />
        Memuat pratinjau berkas...
      </div>
    );
  }

  if (error || !blobUrl) {
    return (
      <div className="flex items-center justify-between gap-3 rounded-xl border border-slate-200 bg-slate-50 px-3.5 py-3 text-xs text-slate-600">
        <span>{error || "Berkas siap diunduh."}</span>
        <button
          type="button"
          onClick={() => void downloadMediaFile(mediaId, fileName || "lampiran")}
          className="inline-flex items-center gap-1.5 rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs font-semibold text-slate-700 hover:bg-slate-100"
        >
          <Download className="size-3.5" />
          Unduh
        </button>
      </div>
    );
  }

  if (isImage) {
    return (
      <div className="overflow-hidden rounded-xl border border-slate-200 bg-slate-50">
        {/* eslint-disable-next-line @next/next/no-img-element */}
        <img
          src={blobUrl}
          alt={fileName || "Lampiran gambar"}
          className="max-h-72 w-full object-contain bg-white"
        />
        <div className="flex items-center justify-between gap-2 border-t border-slate-200 bg-white px-3 py-2 text-xs">
          <span className="truncate font-medium text-slate-700">{fileName || "Gambar"}</span>
          <div className="flex shrink-0 items-center gap-2">
            <a
              href={blobUrl}
              target="_blank"
              rel="noopener noreferrer"
              className="inline-flex items-center gap-1 font-semibold text-indigo-700 hover:underline"
            >
              <ExternalLink className="size-3.5" />
              Buka
            </a>
            <button
              type="button"
              onClick={() => void downloadMediaFile(mediaId, fileName || "gambar")}
              className="inline-flex items-center gap-1 font-semibold text-emerald-700 hover:underline"
            >
              <Download className="size-3.5" />
              Unduh
            </button>
          </div>
        </div>
      </div>
    );
  }

  if (isPdf) {
    return (
      <div className="overflow-hidden rounded-xl border border-slate-200 bg-white">
        <iframe
          src={blobUrl}
          title={fileName || "Pratinjau PDF"}
          className="h-72 w-full border-0 bg-slate-50"
        />
        <div className="flex items-center justify-between gap-2 border-t border-slate-200 px-3 py-2 text-xs">
          <span className="truncate font-medium text-slate-700">{fileName || "Dokumen PDF"}</span>
          <div className="flex shrink-0 items-center gap-2">
            <a
              href={blobUrl}
              target="_blank"
              rel="noopener noreferrer"
              className="inline-flex items-center gap-1 font-semibold text-indigo-700 hover:underline"
            >
              <ExternalLink className="size-3.5" />
              Tab Baru
            </a>
            <button
              type="button"
              onClick={() => void downloadMediaFile(mediaId, fileName || "dokumen.pdf")}
              className="inline-flex items-center gap-1 font-semibold text-emerald-700 hover:underline"
            >
              <Download className="size-3.5" />
              Unduh
            </button>
          </div>
        </div>
      </div>
    );
  }

  return (
    <div className="flex items-center justify-between gap-3 rounded-xl border border-slate-200 bg-slate-50 px-3.5 py-3">
      <div className="flex min-w-0 items-center gap-2.5">
        <FileText className="size-4 shrink-0 text-indigo-600" />
        <span className="truncate text-xs font-semibold text-slate-800">
          {fileName || "Dokumen Lampiran"}
        </span>
      </div>
      <button
        type="button"
        onClick={() => void downloadMediaFile(mediaId, fileName || "lampiran")}
        className="inline-flex shrink-0 items-center gap-1.5 rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs font-semibold text-slate-700 hover:bg-slate-100"
      >
        <Download className="size-3.5" />
        Unduh Berkas
      </button>
    </div>
  );
}
