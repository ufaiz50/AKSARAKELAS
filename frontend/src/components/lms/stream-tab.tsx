"use client";

import { useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import {
  Download,
  Edit3,
  Loader2,
  Megaphone,
  Paperclip,
  Pin,
  PinOff,
  Plus,
  Trash2,
  Upload,
  X,
} from "lucide-react";
import { api } from "@/lib/api/client";
import {
  downloadMediaFile,
  formatIndoDateTime,
  getApiErrorMessage,
  uploadMediaFile,
  validateLmsUploadFile,
} from "@/lib/lms-helpers";
import type { LMSAnnouncement } from "@/types/lms";
import { useToast } from "@/components/ui/toast-provider";
import { SafeHtml } from "./safe-html";

type StreamTabProps = {
  taId: string;
  announcements: LMSAnnouncement[];
  canManage: boolean;
  schoolId?: string | null;
  isSuperAdmin: boolean;
};

export function StreamTab({
  taId,
  announcements,
  canManage,
  schoolId,
  isSuperAdmin,
}: StreamTabProps) {
  const queryClient = useQueryClient();
  const { showToast } = useToast();

  const [modalOpen, setModalOpen] = useState(false);
  const [editing, setEditing] = useState<LMSAnnouncement | null>(null);
  const [title, setTitle] = useState("");
  const [body, setBody] = useState("");
  const [isPinned, setIsPinned] = useState(false);
  const [mediaObjectId, setMediaObjectId] = useState<string | null>(null);
  const [mediaFileName, setMediaFileName] = useState<string>("");
  const [uploading, setUploading] = useState(false);
  const [downloadingId, setDownloadingId] = useState<string | null>(null);

  const openCreate = () => {
    setEditing(null);
    setTitle("");
    setBody("");
    setIsPinned(false);
    setMediaObjectId(null);
    setMediaFileName("");
    setModalOpen(true);
  };

  const openEdit = (item: LMSAnnouncement) => {
    setEditing(item);
    setTitle(item.title);
    setBody(item.body_html);
    setIsPinned(item.is_pinned);
    setMediaObjectId(item.media_object_id ?? null);
    setMediaFileName(item.media_object_id ? "Lampiran terpasang" : "");
    setModalOpen(true);
  };

  const saveMutation = useMutation({
    mutationFn: async () => {
      const payload = {
        title: title.trim(),
        body_html: body.trim().startsWith("<") ? body.trim() : `<p>${body.trim().replace(/\n/g, "<br/>")}</p>`,
        is_pinned: isPinned,
        media_object_id: mediaObjectId,
      };
      if (editing) {
        return (await api.put(`/lms/announcements/${editing.id}`, payload)).data;
      }
      return (await api.post(`/lms/classrooms/${taId}/announcements`, payload)).data;
    },
    onSuccess: () => {
      showToast(editing ? "Pengumuman diperbarui." : "Pengumuman berhasil diterbitkan.", "success");
      setModalOpen(false);
      void queryClient.invalidateQueries({ queryKey: ["lms-classroom", taId] });
    },
    onError: (err) => {
      showToast(getApiErrorMessage(err, "Gagal menyimpan pengumuman."), "error");
    },
  });

  const pinMutation = useMutation({
    mutationFn: async (item: LMSAnnouncement) =>
      (await api.put(`/lms/announcements/${item.id}`, { is_pinned: !item.is_pinned })).data,
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["lms-classroom", taId] });
    },
    onError: (err) => {
      showToast(getApiErrorMessage(err, "Gagal mengubah status sematan."), "error");
    },
  });

  const deleteMutation = useMutation({
    mutationFn: async (id: string) => (await api.delete(`/lms/announcements/${id}`)).data,
    onSuccess: () => {
      showToast("Pengumuman dihapus.", "success");
      void queryClient.invalidateQueries({ queryKey: ["lms-classroom", taId] });
    },
    onError: (err) => {
      showToast(getApiErrorMessage(err, "Gagal menghapus pengumuman."), "error");
    },
  });

  const handleFileChange = async (file: File | null) => {
    if (!file) return;
    const validationErr = validateLmsUploadFile(file);
    if (validationErr) {
      showToast(validationErr, "error");
      return;
    }
    setUploading(true);
    try {
      const uploaded = await uploadMediaFile({
        file,
        scope: "lms_material",
        schoolId: isSuperAdmin ? schoolId : null,
      });
      setMediaObjectId(uploaded.data.id);
      setMediaFileName(uploaded.data.original_name || file.name);
      showToast("Lampiran berhasil diunggah.", "success");
    } catch (err) {
      showToast(getApiErrorMessage(err, "Gagal mengunggah lampiran."), "error");
    } finally {
      setUploading(false);
    }
  };

  const handleDownload = async (mediaId: string, itemTitle: string) => {
    setDownloadingId(mediaId);
    try {
      await downloadMediaFile(mediaId, itemTitle.replace(/[^a-zA-Z0-9_-]/g, "_"));
    } catch (err) {
      showToast(getApiErrorMessage(err, "Gagal mengunduh lampiran."), "error");
    } finally {
      setDownloadingId(null);
    }
  };

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="text-base font-bold text-slate-900">Pengumuman &amp; Info Kelas</h2>
          <p className="text-xs text-slate-600">
            Pengumuman yang disematkan selalu tampil di urutan paling atas.
          </p>
        </div>
        {canManage && (
          <button
            type="button"
            onClick={openCreate}
            className="inline-flex min-h-10 items-center gap-2 rounded-xl bg-emerald-700 px-4 py-2 text-xs font-semibold text-white transition hover:bg-emerald-800"
          >
            <Plus className="size-4" />
            Buat Pengumuman
          </button>
        )}
      </div>

      {announcements.length === 0 ? (
        <div className="rounded-2xl border border-dashed border-slate-300 bg-white px-6 py-12 text-center">
          <div className="mx-auto mb-3 inline-flex size-12 items-center justify-center rounded-xl border border-slate-200 bg-slate-50 text-slate-500">
            <Megaphone className="size-5" />
          </div>
          <p className="text-sm font-bold text-slate-800">Belum ada pengumuman di kelas ini</p>
          <p className="mt-1 text-xs text-slate-500">
            {canManage
              ? "Bagikan informasi jadwal, pengingat tugas, atau catatan belajar kepada siswa."
              : "Pengumuman dari guru akan muncul di halaman ini."}
          </p>
        </div>
      ) : (
        <div className="space-y-3">
          {announcements.map((item) => (
            <article
              key={item.id}
              className={`rounded-2xl border p-5 transition ${
                item.is_pinned
                  ? "border-indigo-200 bg-indigo-50/40"
                  : "border-slate-200 bg-white"
              }`}
            >
              <div className="flex flex-wrap items-start justify-between gap-3">
                <div className="min-w-0 flex-1">
                  <div className="flex flex-wrap items-center gap-2">
                    {item.is_pinned && (
                      <span className="inline-flex items-center gap-1 rounded-md border border-indigo-200 bg-indigo-100 px-2 py-0.5 text-[11px] font-bold text-indigo-800">
                        <Pin className="size-3" />
                        Disematkan
                      </span>
                    )}
                    <h3 className="text-sm font-bold text-slate-900 sm:text-base">{item.title}</h3>
                  </div>
                  <p className="mt-1 text-xs text-slate-500 tabular-nums">
                    {formatIndoDateTime(item.created_at)}
                  </p>
                </div>

                {canManage && (
                  <div className="flex shrink-0 items-center gap-1.5">
                    <button
                      type="button"
                      onClick={() => pinMutation.mutate(item)}
                      disabled={pinMutation.isPending}
                      title={item.is_pinned ? "Lepas sematan" : "Sematkan di atas"}
                      className="inline-flex size-8 items-center justify-center rounded-lg border border-slate-200 bg-white text-slate-600 transition hover:bg-slate-50 hover:text-indigo-700"
                    >
                      {item.is_pinned ? <PinOff className="size-3.5" /> : <Pin className="size-3.5" />}
                    </button>
                    <button
                      type="button"
                      onClick={() => openEdit(item)}
                      title="Edit pengumuman"
                      className="inline-flex size-8 items-center justify-center rounded-lg border border-slate-200 bg-white text-slate-600 transition hover:bg-slate-50 hover:text-emerald-700"
                    >
                      <Edit3 className="size-3.5" />
                    </button>
                    <button
                      type="button"
                      onClick={() => {
                        if (window.confirm(`Hapus pengumuman "${item.title}"?`)) {
                          deleteMutation.mutate(item.id);
                        }
                      }}
                      disabled={deleteMutation.isPending}
                      title="Hapus pengumuman"
                      className="inline-flex size-8 items-center justify-center rounded-lg border border-slate-200 bg-white text-slate-600 transition hover:border-rose-200 hover:bg-rose-50 hover:text-rose-700"
                    >
                      <Trash2 className="size-3.5" />
                    </button>
                  </div>
                )}
              </div>

              <div className="mt-3">
                <SafeHtml html={item.body_html} />
              </div>

              {item.media_object_id && (
                <div className="mt-4 flex items-center justify-between gap-3 rounded-xl border border-slate-200 bg-white px-3.5 py-2.5">
                  <div className="flex min-w-0 items-center gap-2 text-xs font-semibold text-slate-700">
                    <Paperclip className="size-4 shrink-0 text-emerald-700" />
                    <span className="truncate">Lampiran Pengumuman</span>
                  </div>
                  <button
                    type="button"
                    disabled={downloadingId === item.media_object_id}
                    onClick={() => void handleDownload(item.media_object_id!, item.title)}
                    className="inline-flex shrink-0 items-center gap-1.5 rounded-lg border border-emerald-200 bg-emerald-50 px-3 py-1.5 text-xs font-semibold text-emerald-800 transition hover:bg-emerald-100 disabled:opacity-60"
                  >
                    {downloadingId === item.media_object_id ? (
                      <Loader2 className="size-3.5 animate-spin" />
                    ) : (
                      <Download className="size-3.5" />
                    )}
                    Unduh Lampiran
                  </button>
                </div>
              )}
            </article>
          ))}
        </div>
      )}

      {modalOpen && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/45 p-4 backdrop-blur-xs"
          role="dialog"
          aria-modal="true"
          aria-labelledby="announcement-modal-title"
        >
          <div className="w-full max-w-xl rounded-2xl border border-slate-200 bg-white shadow-xl">
            <div className="flex items-center justify-between border-b border-slate-200 px-5 py-4">
              <h3 id="announcement-modal-title" className="text-base font-bold text-slate-900">
                {editing ? "Edit Pengumuman" : "Buat Pengumuman Baru"}
              </h3>
              <button
                type="button"
                onClick={() => setModalOpen(false)}
                className="inline-flex size-8 items-center justify-center rounded-lg text-slate-500 hover:bg-slate-100"
                aria-label="Tutup dialog"
              >
                <X className="size-4" />
              </button>
            </div>

            <form
              onSubmit={(e) => {
                e.preventDefault();
                if (!title.trim() || !body.trim()) {
                  showToast("Judul dan isi pengumuman wajib diisi.", "warning");
                  return;
                }
                saveMutation.mutate();
              }}
              className="space-y-4 p-5"
            >
              <div>
                <label htmlFor="ann-title" className="mb-1.5 block text-xs font-semibold text-slate-700">
                  Judul Pengumuman
                </label>
                <input
                  id="ann-title"
                  type="text"
                  maxLength={255}
                  value={title}
                  onChange={(e) => setTitle(e.target.value)}
                  placeholder="Contoh: Jadwal Praktikum & Bahan Bacaan Pekan Depan"
                  className="min-h-10 w-full rounded-xl border border-slate-300 px-3.5 py-2 text-sm text-slate-900"
                />
              </div>

              <div>
                <label htmlFor="ann-body" className="mb-1.5 block text-xs font-semibold text-slate-700">
                  Isi Pengumuman
                </label>
                <textarea
                  id="ann-body"
                  rows={5}
                  value={body}
                  onChange={(e) => setBody(e.target.value)}
                  placeholder="Tulis informasi untuk siswa di kelas ini..."
                  className="w-full rounded-xl border border-slate-300 px-3.5 py-2.5 text-sm leading-relaxed text-slate-900"
                />
              </div>

              <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-slate-200 bg-slate-50 px-3.5 py-3">
                <div className="min-w-0 flex-1">
                  <p className="text-xs font-semibold text-slate-800">Lampiran Opsional</p>
                  <p className="truncate text-[11px] text-slate-500">
                    {mediaFileName || "PDF, DOCX, JPG, PNG, atau WEBP (maks 5–10 MB)"}
                  </p>
                </div>
                <div className="flex items-center gap-2">
                  {mediaObjectId && (
                    <button
                      type="button"
                      onClick={() => {
                        setMediaObjectId(null);
                        setMediaFileName("");
                      }}
                      className="rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs font-semibold text-slate-600 hover:bg-slate-100"
                    >
                      Hapus
                    </button>
                  )}
                  <label className="inline-flex cursor-pointer items-center gap-1.5 rounded-lg border border-emerald-200 bg-emerald-50 px-3 py-1.5 text-xs font-semibold text-emerald-800 hover:bg-emerald-100">
                    {uploading ? <Loader2 className="size-3.5 animate-spin" /> : <Upload className="size-3.5" />}
                    <span>{uploading ? "Mengunggah..." : "Pilih Berkas"}</span>
                    <input
                      type="file"
                      accept=".pdf,.docx,.jpg,.jpeg,.png,.webp"
                      disabled={uploading}
                      onChange={(e) => {
                        void handleFileChange(e.target.files?.[0] ?? null);
                        e.target.value = "";
                      }}
                      className="hidden"
                    />
                  </label>
                </div>
              </div>

              <label className="flex cursor-pointer items-center gap-2.5 text-xs font-semibold text-slate-700">
                <input
                  type="checkbox"
                  checked={isPinned}
                  onChange={(e) => setIsPinned(e.target.checked)}
                  className="size-4 rounded border-slate-300 accent-emerald-700"
                />
                Sematkan pengumuman ini di bagian atas stream kelas
              </label>

              <div className="flex items-center justify-end gap-2 border-t border-slate-100 pt-4">
                <button
                  type="button"
                  onClick={() => setModalOpen(false)}
                  className="min-h-10 rounded-xl border border-slate-200 px-4 py-2 text-xs font-semibold text-slate-700 hover:bg-slate-50"
                >
                  Batal
                </button>
                <button
                  type="submit"
                  disabled={saveMutation.isPending || uploading}
                  className="inline-flex min-h-10 items-center gap-2 rounded-xl bg-emerald-700 px-4 py-2 text-xs font-semibold text-white hover:bg-emerald-800 disabled:opacity-60"
                >
                  {saveMutation.isPending && <Loader2 className="size-3.5 animate-spin" />}
                  {editing ? "Simpan Perubahan" : "Terbitkan"}
                </button>
              </div>
            </form>
          </div>
        </div>
      )}
    </div>
  );
}
