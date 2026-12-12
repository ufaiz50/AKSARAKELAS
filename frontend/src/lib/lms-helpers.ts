import axios from "axios";
import { api } from "@/lib/api/client";
import { API_BASE_URL } from "@/lib/constants";
import type { LMSRubricItem, MediaUploadResponse } from "@/types/lms";

export const STUDENT_TOKEN_ALPHABET = "23456789ABCDEFGHJKLMNPQRSTUVWXYZ";
export const MAX_IMAGE_BYTES = 5 * 1024 * 1024;
export const MAX_DOC_BYTES = 10 * 1024 * 1024;
export const ALLOWED_LMS_EXTENSIONS = [".jpg", ".jpeg", ".png", ".webp", ".pdf", ".docx"] as const;

export function formatTokenInput(raw: string): string {
  const cleaned = raw
    .toUpperCase()
    .replace(/[^A-Z0-9]/g, "")
    .slice(0, 10);
  if (cleaned.length <= 5) return cleaned;
  return `${cleaned.slice(0, 5)}-${cleaned.slice(5)}`;
}

export function normalizeTokenCode(raw: string): string {
  return raw.toUpperCase().replace(/[^A-Z0-9]/g, "");
}

export function isValidTokenCode(raw: string): boolean {
  const canonical = normalizeTokenCode(raw);
  if (canonical.length !== 10) return false;
  for (let i = 0; i < canonical.length; i++) {
    if (!STUDENT_TOKEN_ALPHABET.includes(canonical[i])) {
      return false;
    }
  }
  return true;
}

export function getApiErrorStatus(error: unknown): number | null {
  if (axios.isAxiosError(error)) {
    return error.response?.status ?? null;
  }
  return null;
}

export function getApiErrorData(error: unknown): Record<string, unknown> | null {
  if (axios.isAxiosError(error) && error.response?.data && typeof error.response.data === "object") {
    return error.response.data as Record<string, unknown>;
  }
  return null;
}

export function getApiErrorMessage(error: unknown, fallback: string): string {
  const data = getApiErrorData(error);
  const status = getApiErrorStatus(error);
  const msg = typeof data?.message === "string" && data.message.trim() ? data.message.trim() : null;
  const err = typeof data?.error === "string" && data.error.trim() ? data.error.trim() : null;

  if (status === 402 || err === "subscription_expired") {
    return (
      msg ||
      "Masa aktif langganan sekolah telah berakhir. Mode baca-saja aktif — hubungi admin sekolah."
    );
  }
  if (status === 423) {
    return (
      msg ||
      err ||
      "Rapor siswa telah difinalisasi (terkunci). Sinkronisasi diblokir untuk menjaga integritas rapor."
    );
  }
  if (msg) return msg;
  if (err) return err;
  if (error instanceof Error && error.message) return error.message;
  return fallback;
}

export function validateLmsUploadFile(
  file: File,
  options?: { imagesOnly?: boolean },
): string | null {
  const name = file.name.toLowerCase();
  const dotIdx = name.lastIndexOf(".");
  const ext = dotIdx >= 0 ? name.slice(dotIdx) : "";

  const imageExts = [".jpg", ".jpeg", ".png", ".webp"];
  const docExts = [".pdf", ".docx"];

  if (options?.imagesOnly) {
    if (!imageExts.includes(ext)) {
      return "Format gambar tidak didukung. Gunakan JPG, PNG, atau WEBP.";
    }
    if (file.size > MAX_IMAGE_BYTES) {
      return "Ukuran gambar melebihi batas maksimal 5 MB.";
    }
    return null;
  }

  if (imageExts.includes(ext)) {
    if (file.size > MAX_IMAGE_BYTES) {
      return "Ukuran gambar melebihi batas maksimal 5 MB.";
    }
    return null;
  }

  if (docExts.includes(ext)) {
    if (file.size > MAX_DOC_BYTES) {
      return "Ukuran dokumen melebihi batas maksimal 10 MB.";
    }
    return null;
  }

  return "Format berkas tidak didukung. Gunakan JPG, PNG, WEBP, PDF, atau DOCX.";
}

export async function uploadMediaFile(params: {
  file: File;
  scope: "lms_material" | "assignment_submission" | "cbt_question_media";
  ownerEntityType?: string;
  ownerEntityId?: string;
  schoolId?: string | null;
  onProgress?: (percent: number) => void;
}): Promise<MediaUploadResponse> {
  const fd = new FormData();
  fd.append("file", params.file);
  fd.append("scope", params.scope);
  if (params.ownerEntityType) {
    fd.append("owner_entity_type", params.ownerEntityType);
  }
  if (params.ownerEntityId) {
    fd.append("owner_entity_id", params.ownerEntityId);
  }
  if (params.schoolId) {
    fd.append("school_id", params.schoolId);
  }

  const res = await api.post<MediaUploadResponse>("/media/upload", fd, {
    timeout: 60_000,
    onUploadProgress: (evt) => {
      if (params.onProgress && evt.total && evt.total > 0) {
        params.onProgress(Math.min(100, Math.round((evt.loaded * 100) / evt.total)));
      }
    },
  });
  return res.data;
}

export async function fetchMediaBlob(mediaId: string): Promise<{
  blob: Blob;
  url: string;
  mimeType: string;
  revoke: () => void;
}> {
  const res = await api.get<Blob>(`/media/${encodeURIComponent(mediaId)}/stream`, {
    responseType: "blob",
    timeout: 60_000,
  });
  const mimeType = res.headers["content-type"] || res.data.type || "application/octet-stream";
  const blob = new Blob([res.data], { type: mimeType });
  const url = URL.createObjectURL(blob);
  return {
    blob,
    url,
    mimeType,
    revoke: () => URL.revokeObjectURL(url),
  };
}

export const fetchAuthenticatedMediaBlob = fetchMediaBlob;

const INTERNAL_MEDIA_STREAM_RE = /^\/api\/v1\/media\/([0-9a-fA-F-]{8,64})\/stream$/;

/**
 * Extracts media object UUID from an internal `/api/v1/media/<id>/stream` or
 * `${API_BASE_URL}/media/<id>/stream` URL so authenticated blob hydration can
 * fetch it without leaking auth headers to external hosts.
 */
export function extractInternalMediaId(rawSrc?: string | null): string | null {
  if (!rawSrc) return null;
  const trimmed = rawSrc.trim();
  if (!trimmed) return null;

  if (trimmed.startsWith("/") && !trimmed.startsWith("//")) {
    const pathname = trimmed.split(/[?#]/, 1)[0] ?? "";
    const match = INTERNAL_MEDIA_STREAM_RE.exec(pathname);
    return match ? match[1] : null;
  }

  if (trimmed.startsWith("http://") || trimmed.startsWith("https://")) {
    try {
      const target = new URL(trimmed);
      const allowedOrigins = new Set<string>();
      let apiPrefix = "/api/v1";
      try {
        const apiUrl = new URL(API_BASE_URL);
        allowedOrigins.add(apiUrl.origin);
        const cleanPath = apiUrl.pathname.replace(/\/+$/, "");
        if (cleanPath) apiPrefix = cleanPath;
      } catch {
        // ignore relative API_BASE_URL
      }
      if (typeof window !== "undefined" && window.location?.origin) {
        allowedOrigins.add(window.location.origin);
      }
      if (!allowedOrigins.has(target.origin)) {
        return null;
      }
      const directMatch = INTERNAL_MEDIA_STREAM_RE.exec(target.pathname);
      if (directMatch) return directMatch[1];

      const escapedPrefix = apiPrefix.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
      const customRe = new RegExp(`^${escapedPrefix}/media/([0-9a-fA-F-]{8,64})/stream$`);
      const customMatch = customRe.exec(target.pathname);
      return customMatch ? customMatch[1] : null;
    } catch {
      return null;
    }
  }

  return null;
}

export async function downloadMediaFile(mediaId: string, filename = "lampiran"): Promise<void> {
  const { url, revoke } = await fetchMediaBlob(mediaId);
  try {
    const a = document.createElement("a");
    a.href = url;
    a.download = filename;
    document.body.appendChild(a);
    a.click();
    a.remove();
  } finally {
    setTimeout(revoke, 1500);
  }
}

const ALLOWED_TAGS = new Set([
  "p",
  "br",
  "strong",
  "b",
  "em",
  "i",
  "u",
  "s",
  "ul",
  "ol",
  "li",
  "h1",
  "h2",
  "h3",
  "h4",
  "blockquote",
  "pre",
  "code",
  "a",
  "img",
  "span",
  "div",
  "hr",
  "table",
  "thead",
  "tbody",
  "tr",
  "th",
  "td",
]);

const DROP_ELEMENTS = new Set([
  "script",
  "style",
  "iframe",
  "object",
  "embed",
  "svg",
  "math",
  "template",
  "noscript",
  "form",
  "textarea",
  "title",
  "xmp",
]);

export function isSafeHref(value?: string | null): boolean {
  if (!value) return false;
  const trimmed = value.trim().toLowerCase();
  return (
    trimmed.startsWith("https://") ||
    trimmed.startsWith("http://") ||
    trimmed.startsWith("mailto:") ||
    (trimmed.startsWith("/") && !trimmed.startsWith("//"))
  );
}

function isSafeImageSrc(value: string): boolean {
  const trimmed = value.trim().toLowerCase();
  return (
    trimmed.startsWith("https://") ||
    trimmed.startsWith("http://") ||
    trimmed.startsWith("/api/v1/media/") ||
    trimmed.startsWith("blob:")
  );
}

/**
 * Defense-in-depth client HTML sanitizer complementing backend bluemonday policy.
 */
export function sanitizeHtmlClient(rawHtml: string): string {
  if (!rawHtml || typeof window === "undefined") {
    return "";
  }
  const parser = new DOMParser();
  const doc = parser.parseFromString(rawHtml, "text/html");

  const sanitizeNode = (node: Node): void => {
    const children = Array.from(node.childNodes);
    for (const child of children) {
      if (child.nodeType === Node.ELEMENT_NODE) {
        const el = child as HTMLElement;
        const tag = el.tagName.toLowerCase();
        if (!ALLOWED_TAGS.has(tag)) {
          if (DROP_ELEMENTS.has(tag)) {
            el.remove();
          } else {
            sanitizeNode(el);
            const parent = el.parentNode;
            while (el.firstChild && parent) {
              parent.insertBefore(el.firstChild, el);
            }
            el.remove();
          }
          continue;
        }

        const attrs = Array.from(el.attributes);
        for (const attr of attrs) {
          const attrName = attr.name.toLowerCase();
          if (attrName.startsWith("on") || attrName === "style" || attrName === "srcdoc") {
            el.removeAttribute(attr.name);
            continue;
          }
          if (tag === "a") {
            if (attrName === "href") {
              if (!isSafeHref(attr.value)) {
                el.removeAttribute(attr.name);
              }
            } else if (attrName !== "title") {
              el.removeAttribute(attr.name);
            }
          } else if (tag === "img") {
            if (attrName === "src") {
              if (!isSafeImageSrc(attr.value)) {
                el.removeAttribute(attr.name);
              }
            } else if (attrName !== "alt" && attrName !== "title") {
              el.removeAttribute(attr.name);
            }
          } else {
            el.removeAttribute(attr.name);
          }
        }

        if (tag === "a" && el.getAttribute("href")) {
          el.setAttribute("target", "_blank");
          el.setAttribute("rel", "noopener noreferrer");
        }
        sanitizeNode(el);
      } else if (child.nodeType === Node.COMMENT_NODE) {
        child.remove();
      }
    }
  };

  sanitizeNode(doc.body);
  return doc.body.innerHTML;
}

export function getSafeVideoEmbedUrl(rawUrl?: string | null): string | null {
  if (!rawUrl) return null;
  try {
    const parsed = new URL(rawUrl.trim());
    if (parsed.protocol !== "https:" && parsed.protocol !== "http:") return null;
    const host = parsed.hostname.replace(/^www\./, "").toLowerCase();
    if (host === "youtube.com" || host === "m.youtube.com") {
      const v = parsed.searchParams.get("v");
      if (v && /^[a-zA-Z0-9_-]{6,20}$/.test(v)) {
        return `https://www.youtube-nocookie.com/embed/${v}`;
      }
      const parts = parsed.pathname.split("/").filter(Boolean);
      if (parts[0] === "embed" && parts[1] && /^[a-zA-Z0-9_-]{6,20}$/.test(parts[1])) {
        return `https://www.youtube-nocookie.com/embed/${parts[1]}`;
      }
    }
    if (host === "youtu.be") {
      const id = parsed.pathname.replace(/^\//, "").split("/")[0];
      if (id && /^[a-zA-Z0-9_-]{6,20}$/.test(id)) {
        return `https://www.youtube-nocookie.com/embed/${id}`;
      }
    }
    if (host === "vimeo.com") {
      const id = parsed.pathname.replace(/^\//, "").split("/")[0];
      if (id && /^\d{5,15}$/.test(id)) {
        return `https://player.vimeo.com/video/${id}`;
      }
    }
    return null;
  } catch {
    return null;
  }
}

export function parseRubricItems(rubricJson?: string | null): LMSRubricItem[] {
  if (!rubricJson || !rubricJson.trim()) return [];
  try {
    const parsed = JSON.parse(rubricJson) as unknown;
    if (!Array.isArray(parsed)) return [];
    return parsed
      .filter((item): item is Record<string, unknown> => Boolean(item && typeof item === "object"))
      .map((item) => ({
        criterion:
          typeof item.criterion === "string"
            ? item.criterion
            : typeof item.title === "string"
              ? item.title
              : "",
        max_points:
          typeof item.max_points === "number"
            ? item.max_points
            : typeof item.points === "number"
              ? item.points
              : 0,
      }))
      .filter((item) => item.criterion.trim() !== "" || (item.max_points ?? 0) > 0);
  } catch {
    return [];
  }
}

export function formatIndoDateTime(iso?: string | null): string {
  if (!iso) return "-";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return new Intl.DateTimeFormat("id-ID", {
    day: "2-digit",
    month: "short",
    year: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  }).format(d);
}

export function formatIndoDate(iso?: string | null): string {
  if (!iso) return "-";
  const d = new Date(iso.length === 10 ? `${iso}T00:00:00` : iso);
  if (Number.isNaN(d.getTime())) return iso;
  return new Intl.DateTimeFormat("id-ID", {
    day: "2-digit",
    month: "short",
    year: "numeric",
  }).format(d);
}

export function formatFileSize(bytes?: number): string {
  if (!bytes || bytes <= 0) return "";
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
}

export function formatDueCountdown(dueIso?: string | null): {
  label: string;
  tone: "neutral" | "amber" | "rose";
  isPast: boolean;
} {
  if (!dueIso) {
    return { label: "Tanpa tenggat", tone: "neutral", isPast: false };
  }
  const due = new Date(dueIso);
  if (Number.isNaN(due.getTime())) {
    return { label: dueIso, tone: "neutral", isPast: false };
  }
  const diffMs = due.getTime() - Date.now();
  if (diffMs <= 0) {
    return { label: `Lewat tenggat · ${formatIndoDateTime(dueIso)}`, tone: "rose", isPast: true };
  }
  const totalMins = Math.floor(diffMs / 60_000);
  const hours = Math.floor(totalMins / 60);
  const days = Math.floor(hours / 24);
  if (days >= 2) {
    return { label: `${days} hari lagi · ${formatIndoDateTime(dueIso)}`, tone: "neutral", isPast: false };
  }
  if (hours >= 1) {
    return { label: `${hours} jam lagi · ${formatIndoDateTime(dueIso)}`, tone: "amber", isPast: false };
  }
  return { label: `${Math.max(1, totalMins)} menit lagi`, tone: "rose", isPast: false };
}

export function toLocalDateTimeInputValue(iso?: string | null): string {
  if (!iso) return "";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return "";
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

export function fromLocalDateTimeInputValue(localVal: string): string | null {
  if (!localVal.trim()) return null;
  const d = new Date(localVal);
  if (Number.isNaN(d.getTime())) return null;
  return d.toISOString();
}
