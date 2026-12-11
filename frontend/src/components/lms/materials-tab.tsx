"use client";

import { useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  BookOpen,
  CheckCircle2,
  ChevronDown,
  ChevronRight,
  Download,
  Edit3,
  ExternalLink,
  FileText,
  FolderPlus,
  Link2,
  Loader2,
  PlaySquare,
  Plus,
  Trash2,
  Upload,
  Users,
  X,
} from "lucide-react";
import { api } from "@/lib/api/client";
import {
  downloadMediaFile,
  formatIndoDateTime,
  fromLocalDateTimeInputValue,
  getApiErrorMessage,
  getSafeVideoEmbedUrl,
  isSafeHref,
  toLocalDateTimeInputValue,
  uploadMediaFile,
  validateLmsUploadFile,
} from "@/lib/lms-helpers";
import type {
  LMSClassroomProgressResponse,
  LMSMaterial,
  LMSMaterialContentType,
  LMSMaterialStatus,
  LMSModule,
} from "@/types/lms";
import { RichTextEditor } from "@/components/ui/rich-text-editor";
import { useToast } from "@/components/ui/toast-provider";
import { SafeHtml } from "./safe-html";

type MaterialsTabProps = {
  taId: string;
  modules: LMSModule[];
  materials: LMSMaterial[];
  completedMaterialIds?: string[];
  canManage: boolean;
  isSiswa: boolean;
  schoolId?: string | null;
  isSuperAdmin: boolean;
};

const STATUS_BADGE: Record<string, { label: string; style: string }> = {
  draft: { label: "Draf", style: "border-slate-200 bg-slate-100 text-slate-700" },
  scheduled: { label: "Terjadwal", style: "border-amber-200 bg-amber-50 text-amber-800" },
  published: { label: "Terbit", style: "border-emerald-200 bg-emerald-50 text-emerald-800" },
  archived: { label: "Arsip", style: "border-slate-200 bg-slate-50 text-slate-500" },
};

const CONTENT_TYPE_META: Record<
  string,
  { label: string; icon: React.ComponentType<{ className?: string }> }
> = {
  rich_text: { label: "Teks / Artikel", icon: FileText },
  file: { label: "Berkas / Dokumen", icon: Download },
  link: { label: "Tautan Eksternal", icon: Link2 },
  video_embed: { label: "Video Pembelajaran", icon: PlaySquare },
};

export function MaterialsTab({
  taId,
  modules,
  materials,
  completedMaterialIds,
  canManage,
  isSiswa,
  schoolId,
  isSuperAdmin,
}: MaterialsTabProps) {
  const queryClient = useQueryClient();
  const { showToast } = useToast();

  const [collapsedModules, setCollapsedModules] = useState<Record<string, boolean>>({});
  const [activeMaterial, setActiveMaterial] = useState<LMSMaterial | null>(null);
  const [localCompletedIds, setLocalCompletedIds] = useState<Record<string, boolean>>({});
  const [showProgressModal, setShowProgressModal] = useState(false);

  const completedIds = useMemo(() => {
    const merged: Record<string, boolean> = { ...localCompletedIds };
    for (const id of completedMaterialIds ?? []) {
      if (id) merged[id] = true;
    }
    return merged;
  }, [completedMaterialIds, localCompletedIds]);

  // Module modal state
  const [modModalOpen, setModModalOpen] = useState(false);
  const [editingMod, setEditingMod] = useState<LMSModule | null>(null);
  const [modTitle, setModTitle] = useState("");
  const [modDesc, setModDesc] = useState("");
  const [modOrder, setModOrder] = useState(1);
  const [modPublished, setModPublished] = useState(true);

  // Material modal state
  const [matModalOpen, setMatModalOpen] = useState(false);
  const [editingMat, setEditingMat] = useState<LMSMaterial | null>(null);
  const [matModuleId, setMatModuleId] = useState<string>("");
  const [matTitle, setMatTitle] = useState("");
  const [matType, setMatType] = useState<LMSMaterialContentType>("rich_text");
  const [matBodyHtml, setMatBodyHtml] = useState("");
  const [matExternalUrl, setMatExternalUrl] = useState("");
  const [matMediaId, setMatMediaId] = useState<string | null>(null);
  const [matMediaName, setMatMediaName] = useState("");
  const [matStatus, setMatStatus] = useState<LMSMaterialStatus>("published");
  const [matPublishAt, setMatPublishAt] = useState("");
  const [matOrder, setMatOrder] = useState(1);
  const [uploadingFile, setUploadingFile] = useState(false);

  const progressQuery = useQuery({
    queryKey: ["lms-classroom-progress", taId],
    queryFn: async () =>
      (await api.get<LMSClassroomProgressResponse>(`/lms/classrooms/${taId}/progress`)).data.data,
    enabled: showProgressModal || isSiswa,
    staleTime: 60_000,
  });

  const groupedMaterials = useMemo(() => {
    const byMod = new Map<string, LMSMaterial[]>();
    const ungrouped: LMSMaterial[] = [];
    for (const m of materials) {
      if (m.module_id) {
        const list = byMod.get(m.module_id) ?? [];
        list.push(m);
        byMod.set(m.module_id, list);
      } else {
        ungrouped.push(m);
      }
    }
    return { byMod, ungrouped };
  }, [materials]);

  const openCreateModule = () => {
    setEditingMod(null);
    setModTitle("");
    setModDesc("");
    setModOrder(modules.length + 1);
    setModPublished(true);
    setModModalOpen(true);
  };

  const openEditModule = (mod: LMSModule) => {
    setEditingMod(mod);
    setModTitle(mod.title);
    setModDesc(mod.description ?? "");
    setModOrder(mod.sort_order);
    setModPublished(mod.is_published);
    setModModalOpen(true);
  };

  const openCreateMaterial = (defaultModId = "") => {
    setEditingMat(null);
    setMatModuleId(defaultModId);
    setMatTitle("");
    setMatType("rich_text");
    setMatBodyHtml("");
    setMatExternalUrl("");
    setMatMediaId(null);
    setMatMediaName("");
    setMatStatus("published");
    setMatPublishAt("");
    setMatOrder(materials.length + 1);
    setMatModalOpen(true);
  };

  const openEditMaterial = (mat: LMSMaterial) => {
    setEditingMat(mat);
    setMatModuleId(mat.module_id ?? "");
    setMatTitle(mat.title);
    setMatType((mat.content_type as LMSMaterialContentType) || "rich_text");
    setMatBodyHtml(mat.body_html ?? "");
    setMatExternalUrl(mat.external_url ?? "");
    setMatMediaId(mat.media_object_id ?? null);
    setMatMediaName(mat.media_object_id ? "Berkas terpasang" : "");
    setMatStatus((mat.status as LMSMaterialStatus) || "published");
    setMatPublishAt(toLocalDateTimeInputValue(mat.publish_at));
    setMatOrder(mat.sort_order);
    setMatModalOpen(true);
  };

  const saveModuleMutation = useMutation({
    mutationFn: async () => {
      const payload = {
        title: modTitle.trim(),
        description: modDesc.trim(),
        sort_order: Number(modOrder) || 0,
        is_published: modPublished,
      };
      if (editingMod) {
        return (await api.put(`/lms/modules/${editingMod.id}`, payload)).data;
      }
      return (await api.post(`/lms/classrooms/${taId}/modules`, payload)).data;
    },
    onSuccess: () => {
      showToast(editingMod ? "Modul diperbarui." : "Modul berhasil ditambahkan.", "success");
      setModModalOpen(false);
      void queryClient.invalidateQueries({ queryKey: ["lms-classroom", taId] });
    },
    onError: (err) => {
      showToast(getApiErrorMessage(err, "Gagal menyimpan modul."), "error");
    },
  });

  const deleteModuleMutation = useMutation({
    mutationFn: async (id: string) => (await api.delete(`/lms/modules/${id}`)).data,
    onSuccess: () => {
      showToast("Modul dihapus.", "success");
      void queryClient.invalidateQueries({ queryKey: ["lms-classroom", taId] });
    },
    onError: (err) => {
      showToast(getApiErrorMessage(err, "Gagal menghapus modul."), "error");
    },
  });

  const saveMaterialMutation = useMutation({
    mutationFn: async () => {
      const publishAtIso = matStatus === "scheduled" ? fromLocalDateTimeInputValue(matPublishAt) : null;
      if (matStatus === "scheduled" && !publishAtIso) {
        throw new Error("Tanggal dan waktu publikasi wajib diisi untuk materi terjadwal.");
      }
      const payload = {
        module_id: matModuleId || null,
        title: matTitle.trim(),
        content_type: matType,
        body_html: matBodyHtml,
        external_url: matExternalUrl.trim(),
        media_object_id: matMediaId,
        status: matStatus,
        publish_at: publishAtIso,
        sort_order: Number(matOrder) || 0,
      };
      if (editingMat) {
        return (await api.put(`/lms/materials/${editingMat.id}`, payload)).data;
      }
      return (await api.post(`/lms/classrooms/${taId}/materials`, payload)).data;
    },
    onSuccess: () => {
      showToast(editingMat ? "Materi diperbarui." : "Materi berhasil ditambahkan.", "success");
      setMatModalOpen(false);
      void queryClient.invalidateQueries({ queryKey: ["lms-classroom", taId] });
    },
    onError: (err) => {
      showToast(getApiErrorMessage(err, "Gagal menyimpan materi."), "error");
    },
  });

  const deleteMaterialMutation = useMutation({
    mutationFn: async (id: string) => (await api.delete(`/lms/materials/${id}`)).data,
    onSuccess: (_data, deletedId) => {
      showToast("Materi dihapus.", "success");
      if (activeMaterial?.id === deletedId) setActiveMaterial(null);
      void queryClient.invalidateQueries({ queryKey: ["lms-classroom", taId] });
    },
    onError: (err) => {
      showToast(getApiErrorMessage(err, "Gagal menghapus materi."), "error");
    },
  });

  const progressMutation = useMutation({
    mutationFn: async ({ materialId, status }: { materialId: string; status: "viewed" | "completed" }) =>
      (await api.post(`/lms/materials/${materialId}/progress`, { status })).data,
    onSuccess: (_data, vars) => {
      if (vars.status === "completed") {
        setLocalCompletedIds((prev) => ({ ...prev, [vars.materialId]: true }));
        showToast("Materi ditandai selesai dipelajari.", "success");
      }
      void queryClient.invalidateQueries({ queryKey: ["lms-classroom", taId] });
      void queryClient.invalidateQueries({ queryKey: ["lms-classroom-progress", taId] });
    },
    onError: (err) => {
      showToast(getApiErrorMessage(err, "Gagal mencatat progres belajar."), "error");
    },
  });

  const handleOpenMaterial = (mat: LMSMaterial) => {
    setActiveMaterial(mat);
    if (isSiswa && !completedIds[mat.id]) {
      progressMutation.mutate({ materialId: mat.id, status: "viewed" });
    }
  };

  const handleMaterialFileUpload = async (file: File | null) => {
    if (!file) return;
    const err = validateLmsUploadFile(file);
    if (err) {
      showToast(err, "error");
      return;
    }
    setUploadingFile(true);
    try {
      const res = await uploadMediaFile({
        file,
        scope: "lms_material",
        schoolId: isSuperAdmin ? schoolId : null,
      });
      setMatMediaId(res.data.id);
      setMatMediaName(res.data.original_name || file.name);
      showToast("Berkas materi diunggah.", "success");
    } catch (uploadErr) {
      showToast(getApiErrorMessage(uploadErr, "Gagal mengunggah berkas."), "error");
    } finally {
      setUploadingFile(false);
    }
  };

  const handleEditorImageUpload = async (file: File): Promise<string> => {
    const err = validateLmsUploadFile(file, { imagesOnly: true });
    if (err) throw new Error(err);
    const res = await uploadMediaFile({
      file,
      scope: "lms_material",
      schoolId: isSuperAdmin ? schoolId : null,
    });
    return res.stream_url;
  };

  const ownStudentSummary = isSiswa ? progressQuery.data?.students?.[0] : null;

  const renderMaterialRow = (mat: LMSMaterial) => {
    const meta = CONTENT_TYPE_META[mat.content_type] ?? CONTENT_TYPE_META.rich_text;
    const Icon = meta.icon;
    const statusInfo = STATUS_BADGE[mat.status] ?? STATUS_BADGE.draft;
    const isCompleted = Boolean(completedIds[mat.id]);
    const selected = activeMaterial?.id === mat.id;

    return (
      <div
        key={mat.id}
        className={`flex flex-wrap items-center justify-between gap-3 rounded-xl border px-3.5 py-3 transition ${
          selected
            ? "border-emerald-300 bg-emerald-50/50"
            : "border-slate-200 bg-white hover:border-slate-300"
        }`}
      >
        <button
          type="button"
          onClick={() => handleOpenMaterial(mat)}
          className="flex min-w-0 flex-1 items-start gap-3 text-left"
        >
          <div className="mt-0.5 flex size-8 shrink-0 items-center justify-center rounded-lg border border-slate-200 bg-slate-50 text-slate-700">
            <Icon className="size-4" />
          </div>
          <div className="min-w-0 flex-1">
            <div className="flex flex-wrap items-center gap-2">
              <span className="truncate text-sm font-semibold text-slate-900">{mat.title}</span>
              {canManage && (
                <span
                  className={`inline-flex rounded-md border px-1.5 py-0.5 text-[11px] font-semibold ${statusInfo.style}`}
                >
                  {statusInfo.label}
                </span>
              )}
              {isCompleted && (
                <span className="inline-flex items-center gap-1 rounded-md border border-emerald-200 bg-emerald-50 px-1.5 py-0.5 text-[11px] font-semibold text-emerald-800">
                  <CheckCircle2 className="size-3" />
                  Selesai
                </span>
              )}
            </div>
            <p className="mt-0.5 text-xs text-slate-500">
              {meta.label}
              {mat.status === "scheduled" && mat.publish_at
                ? ` · Terbit ${formatIndoDateTime(mat.publish_at)}`
                : ""}
            </p>
          </div>
        </button>

        {canManage && (
          <div className="flex shrink-0 items-center gap-1.5">
            <button
              type="button"
              onClick={() => openEditMaterial(mat)}
              title="Edit materi"
              className="inline-flex size-8 items-center justify-center rounded-lg border border-slate-200 bg-white text-slate-600 hover:bg-slate-50 hover:text-emerald-700"
            >
              <Edit3 className="size-3.5" />
            </button>
            <button
              type="button"
              onClick={() => {
                if (window.confirm(`Hapus materi "${mat.title}"?`)) {
                  deleteMaterialMutation.mutate(mat.id);
                }
              }}
              title="Hapus materi"
              className="inline-flex size-8 items-center justify-center rounded-lg border border-slate-200 bg-white text-slate-600 hover:border-rose-200 hover:bg-rose-50 hover:text-rose-700"
            >
              <Trash2 className="size-3.5" />
            </button>
          </div>
        )}
      </div>
    );
  };

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="text-base font-bold text-slate-900">Modul &amp; Bahan Ajar</h2>
          <p className="text-xs text-slate-600">
            Susun materi terstruktur per bab/topik agar siswa mudah belajar berurutan.
          </p>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          {ownStudentSummary && (
            <div className="inline-flex items-center gap-2 rounded-xl border border-emerald-200 bg-emerald-50 px-3 py-1.5 text-xs font-semibold text-emerald-900 tabular-nums">
              <CheckCircle2 className="size-4 text-emerald-700" />
              Selesai {ownStudentSummary.completed_count}/{ownStudentSummary.total_materials} materi
            </div>
          )}
          {!isSiswa && (
            <button
              type="button"
              onClick={() => setShowProgressModal(true)}
              className="inline-flex min-h-10 items-center gap-1.5 rounded-xl border border-slate-200 bg-white px-3.5 py-2 text-xs font-semibold text-slate-700 hover:bg-slate-50"
            >
              <Users className="size-4 text-indigo-600" />
              Progres Siswa
            </button>
          )}
          {canManage && (
            <>
              <button
                type="button"
                onClick={openCreateModule}
                className="inline-flex min-h-10 items-center gap-1.5 rounded-xl border border-slate-200 bg-white px-3.5 py-2 text-xs font-semibold text-slate-800 hover:bg-slate-50"
              >
                <FolderPlus className="size-4 text-emerald-700" />
                Tambah Modul
              </button>
              <button
                type="button"
                onClick={() => openCreateMaterial("")}
                className="inline-flex min-h-10 items-center gap-1.5 rounded-xl bg-emerald-700 px-4 py-2 text-xs font-semibold text-white hover:bg-emerald-800"
              >
                <Plus className="size-4" />
                Tambah Materi
              </button>
            </>
          )}
        </div>
      </div>

      <div className="grid grid-cols-1 gap-5 lg:grid-cols-12">
        {/* Module & Material Tree */}
        <div className="space-y-3 lg:col-span-5">
          {modules.length === 0 && materials.length === 0 ? (
            <div className="rounded-2xl border border-dashed border-slate-300 bg-white px-6 py-12 text-center">
              <div className="mx-auto mb-3 inline-flex size-12 items-center justify-center rounded-xl border border-slate-200 bg-slate-50 text-slate-500">
                <BookOpen className="size-5" />
              </div>
              <p className="text-sm font-bold text-slate-800">Belum ada modul atau materi</p>
              <p className="mt-1 text-xs text-slate-500">
                {canManage
                  ? "Mulai dengan membuat modul bab pertama atau langsung tambah materi belajar."
                  : "Guru belum menerbitkan bahan ajar untuk kelas ini."}
              </p>
            </div>
          ) : (
            <>
              {modules.map((mod) => {
                const modMaterials = groupedMaterials.byMod.get(mod.id) ?? [];
                const collapsed = Boolean(collapsedModules[mod.id]);
                return (
                  <div
                    key={mod.id}
                    className="overflow-hidden rounded-2xl border border-slate-200 bg-white"
                  >
                    <div className="flex items-center justify-between gap-2 bg-slate-50/80 px-4 py-3">
                      <button
                        type="button"
                        onClick={() =>
                          setCollapsedModules((prev) => ({ ...prev, [mod.id]: !prev[mod.id] }))
                        }
                        className="flex min-w-0 flex-1 items-center gap-2 text-left"
                      >
                        {collapsed ? (
                          <ChevronRight className="size-4 shrink-0 text-slate-500" />
                        ) : (
                          <ChevronDown className="size-4 shrink-0 text-slate-500" />
                        )}
                        <div className="min-w-0 flex-1">
                          <div className="flex flex-wrap items-center gap-2">
                            <span className="truncate text-sm font-bold text-slate-900">
                              {mod.title}
                            </span>
                            {!mod.is_published && (
                              <span className="rounded border border-slate-200 bg-white px-1.5 py-0.5 text-[10px] font-semibold text-slate-600">
                                Draf
                              </span>
                            )}
                          </div>
                          <p className="text-[11px] font-medium text-slate-500 tabular-nums">
                            {modMaterials.length} materi
                          </p>
                        </div>
                      </button>

                      {canManage && (
                        <div className="flex shrink-0 items-center gap-1">
                          <button
                            type="button"
                            onClick={() => openCreateMaterial(mod.id)}
                            title="Tambah materi ke modul ini"
                            className="inline-flex size-7 items-center justify-center rounded-lg border border-slate-200 bg-white text-emerald-700 hover:bg-emerald-50"
                          >
                            <Plus className="size-3.5" />
                          </button>
                          <button
                            type="button"
                            onClick={() => openEditModule(mod)}
                            title="Edit modul"
                            className="inline-flex size-7 items-center justify-center rounded-lg border border-slate-200 bg-white text-slate-600 hover:bg-slate-50"
                          >
                            <Edit3 className="size-3.5" />
                          </button>
                          <button
                            type="button"
                            onClick={() => {
                              if (window.confirm(`Hapus modul "${mod.title}"?`)) {
                                deleteModuleMutation.mutate(mod.id);
                              }
                            }}
                            title="Hapus modul"
                            className="inline-flex size-7 items-center justify-center rounded-lg border border-slate-200 bg-white text-slate-600 hover:border-rose-200 hover:bg-rose-50 hover:text-rose-700"
                          >
                            <Trash2 className="size-3.5" />
                          </button>
                        </div>
                      )}
                    </div>

                    {!collapsed && (
                      <div className="space-y-2 border-t border-slate-100 p-3">
                        {mod.description && (
                          <div className="rounded-lg bg-slate-50 px-3 py-2 text-xs text-slate-600">
                            <SafeHtml html={mod.description} />
                          </div>
                        )}
                        {modMaterials.length === 0 ? (
                          <p className="px-2 py-3 text-center text-xs text-slate-500">
                            Belum ada materi di modul ini.
                          </p>
                        ) : (
                          modMaterials.map(renderMaterialRow)
                        )}
                      </div>
                    )}
                  </div>
                );
              })}

              {groupedMaterials.ungrouped.length > 0 && (
                <div className="overflow-hidden rounded-2xl border border-slate-200 bg-white">
                  <div className="border-b border-slate-100 bg-slate-50/80 px-4 py-2.5 text-xs font-bold uppercase tracking-wider text-slate-500">
                    Materi Umum
                  </div>
                  <div className="space-y-2 p-3">
                    {groupedMaterials.ungrouped.map(renderMaterialRow)}
                  </div>
                </div>
              )}
            </>
          )}
        </div>

        {/* Material Reader Pane */}
        <div className="lg:col-span-7">
          {activeMaterial ? (
            <div className="sticky top-24 rounded-2xl border border-slate-200 bg-white p-5 sm:p-6">
              <div className="flex flex-wrap items-start justify-between gap-3 border-b border-slate-100 pb-4">
                <div className="min-w-0 flex-1">
                  <span className="inline-flex rounded-md border border-slate-200 bg-slate-50 px-2 py-0.5 text-[11px] font-semibold text-slate-600">
                    {(CONTENT_TYPE_META[activeMaterial.content_type] ?? CONTENT_TYPE_META.rich_text).label}
                  </span>
                  <h3 className="mt-2 text-lg font-bold tracking-tight text-slate-900">
                    {activeMaterial.title}
                  </h3>
                  <p className="mt-0.5 text-xs text-slate-500 tabular-nums">
                    Diperbarui {formatIndoDateTime(activeMaterial.updated_at)}
                  </p>
                </div>

                {isSiswa && (
                  <button
                    type="button"
                    disabled={progressMutation.isPending || completedIds[activeMaterial.id]}
                    onClick={() =>
                      progressMutation.mutate({
                        materialId: activeMaterial.id,
                        status: "completed",
                      })
                    }
                    className={`inline-flex min-h-10 shrink-0 items-center gap-1.5 rounded-xl px-3.5 py-2 text-xs font-semibold transition ${
                      completedIds[activeMaterial.id]
                        ? "border border-emerald-200 bg-emerald-50 text-emerald-800"
                        : "bg-emerald-700 text-white hover:bg-emerald-800"
                    }`}
                  >
                    <CheckCircle2 className="size-4" />
                    {completedIds[activeMaterial.id] ? "Sudah Selesai" : "Tandai Selesai"}
                  </button>
                )}
              </div>

              <div className="mt-4 space-y-4">
                {activeMaterial.content_type === "video_embed" && activeMaterial.external_url && (
                  (() => {
                    const embedUrl = getSafeVideoEmbedUrl(activeMaterial.external_url);
                    if (embedUrl) {
                      return (
                        <div className="aspect-video overflow-hidden rounded-xl border border-slate-200 bg-slate-950">
                          <iframe
                            src={embedUrl}
                            title={activeMaterial.title}
                            allow="accelerometer; autoplay; clipboard-write; encrypted-media; gyroscope; picture-in-picture"
                            allowFullScreen
                            className="h-full w-full border-0"
                          />
                        </div>
                      );
                    }
                    if (!isSafeHref(activeMaterial.external_url)) {
                      return (
                        <p className="rounded-xl border border-amber-200 bg-amber-50 px-4 py-2.5 text-xs font-medium text-amber-900">
                          Tautan video tidak valid atau menggunakan protokol yang tidak didukung.
                        </p>
                      );
                    }
                    return (
                      <a
                        href={activeMaterial.external_url}
                        target="_blank"
                        rel="noopener noreferrer"
                        className="inline-flex items-center gap-2 rounded-xl border border-indigo-200 bg-indigo-50 px-4 py-2.5 text-xs font-semibold text-indigo-800 hover:bg-indigo-100"
                      >
                        <ExternalLink className="size-4" />
                        Buka Video di Tab Baru
                      </a>
                    );
                  })()
                )}

                {activeMaterial.content_type === "link" && activeMaterial.external_url && (
                  isSafeHref(activeMaterial.external_url) ? (
                    <a
                      href={activeMaterial.external_url}
                      target="_blank"
                      rel="noopener noreferrer"
                      className="flex items-center justify-between gap-3 rounded-xl border border-indigo-200 bg-indigo-50/70 px-4 py-3 text-xs font-semibold text-indigo-900 hover:bg-indigo-100"
                    >
                      <span className="truncate">{activeMaterial.external_url}</span>
                      <ExternalLink className="size-4 shrink-0" />
                    </a>
                  ) : (
                    <p className="rounded-xl border border-amber-200 bg-amber-50 px-4 py-2.5 text-xs font-medium text-amber-900">
                      Tautan eksternal tidak valid atau menggunakan protokol yang tidak didukung.
                    </p>
                  )
                )}

                {activeMaterial.body_html && <SafeHtml html={activeMaterial.body_html} />}

                {activeMaterial.media_object_id && (
                  <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-slate-200 bg-slate-50 px-4 py-3">
                    <div className="flex items-center gap-2 text-xs font-semibold text-slate-800">
                      <FileText className="size-4 text-emerald-700" />
                      Berkas Lampiran Materi
                    </div>
                    <button
                      type="button"
                      onClick={() =>
                        void downloadMediaFile(
                          activeMaterial.media_object_id!,
                          activeMaterial.title.replace(/[^a-zA-Z0-9_-]/g, "_"),
                        )
                      }
                      className="inline-flex min-h-9 items-center gap-1.5 rounded-lg bg-emerald-700 px-3 py-1.5 text-xs font-semibold text-white hover:bg-emerald-800"
                    >
                      <Download className="size-3.5" />
                      Unduh Berkas
                    </button>
                  </div>
                )}
              </div>
            </div>
          ) : (
            <div className="flex min-h-64 flex-col items-center justify-center rounded-2xl border border-slate-200 bg-white px-6 py-12 text-center">
              <BookOpen className="mb-3 size-7 text-slate-400" />
              <p className="text-sm font-bold text-slate-800">Pilih materi untuk dibaca</p>
              <p className="mt-1 max-w-sm text-xs text-slate-500">
                Klik salah satu materi di daftar sebelah kiri untuk membuka isi bacaan, video, atau
                unduhan berkas.
              </p>
            </div>
          )}
        </div>
      </div>

      {/* Module Modal */}
      {modModalOpen && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/45 p-4 backdrop-blur-xs"
          role="dialog"
          aria-modal="true"
        >
          <div className="w-full max-w-lg rounded-2xl border border-slate-200 bg-white shadow-xl">
            <div className="flex items-center justify-between border-b border-slate-200 px-5 py-4">
              <h3 className="text-base font-bold text-slate-900">
                {editingMod ? "Edit Modul" : "Tambah Modul Baru"}
              </h3>
              <button
                type="button"
                onClick={() => setModModalOpen(false)}
                className="inline-flex size-8 items-center justify-center rounded-lg text-slate-500 hover:bg-slate-100"
              >
                <X className="size-4" />
              </button>
            </div>
            <form
              onSubmit={(e) => {
                e.preventDefault();
                if (!modTitle.trim()) {
                  showToast("Nama modul wajib diisi.", "warning");
                  return;
                }
                saveModuleMutation.mutate();
              }}
              className="space-y-4 p-5"
            >
              <div>
                <label className="mb-1.5 block text-xs font-semibold text-slate-700">
                  Judul Modul / Bab
                </label>
                <input
                  type="text"
                  maxLength={200}
                  value={modTitle}
                  onChange={(e) => setModTitle(e.target.value)}
                  placeholder="Contoh: Bab 1 — Bilangan Bulat & Operasinya"
                  className="min-h-10 w-full rounded-xl border border-slate-300 px-3.5 py-2 text-sm"
                />
              </div>
              <div>
                <label className="mb-1.5 block text-xs font-semibold text-slate-700">
                  Ringkasan / Tujuan Pembelajaran (Opsional)
                </label>
                <textarea
                  rows={3}
                  value={modDesc}
                  onChange={(e) => setModDesc(e.target.value)}
                  placeholder="Tujuan pembelajaran atau catatan singkat bab ini..."
                  className="w-full rounded-xl border border-slate-300 px-3.5 py-2 text-sm"
                />
              </div>
              <div className="grid grid-cols-2 gap-3">
                <div>
                  <label className="mb-1.5 block text-xs font-semibold text-slate-700">
                    Urutan
                  </label>
                  <input
                    type="number"
                    min={0}
                    value={modOrder}
                    onChange={(e) => setModOrder(Number(e.target.value))}
                    className="min-h-10 w-full rounded-xl border border-slate-300 px-3.5 py-2 text-sm tabular-nums"
                  />
                </div>
                <label className="mt-6 flex cursor-pointer items-center gap-2 text-xs font-semibold text-slate-700">
                  <input
                    type="checkbox"
                    checked={modPublished}
                    onChange={(e) => setModPublished(e.target.checked)}
                    className="size-4 accent-emerald-700"
                  />
                  Tampilkan ke Siswa
                </label>
              </div>
              <div className="flex justify-end gap-2 border-t border-slate-100 pt-4">
                <button
                  type="button"
                  onClick={() => setModModalOpen(false)}
                  className="min-h-10 rounded-xl border border-slate-200 px-4 py-2 text-xs font-semibold text-slate-700"
                >
                  Batal
                </button>
                <button
                  type="submit"
                  disabled={saveModuleMutation.isPending}
                  className="inline-flex min-h-10 items-center gap-2 rounded-xl bg-emerald-700 px-4 py-2 text-xs font-semibold text-white hover:bg-emerald-800 disabled:opacity-60"
                >
                  {saveModuleMutation.isPending && <Loader2 className="size-3.5 animate-spin" />}
                  Simpan Modul
                </button>
              </div>
            </form>
          </div>
        </div>
      )}

      {/* Material Modal */}
      {matModalOpen && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/45 p-4 backdrop-blur-xs"
          role="dialog"
          aria-modal="true"
        >
          <div className="max-h-[90vh] w-full max-w-3xl overflow-y-auto rounded-2xl border border-slate-200 bg-white shadow-xl">
            <div className="sticky top-0 z-10 flex items-center justify-between border-b border-slate-200 bg-white px-5 py-4">
              <h3 className="text-base font-bold text-slate-900">
                {editingMat ? "Edit Materi" : "Tambah Materi Pembelajaran"}
              </h3>
              <button
                type="button"
                onClick={() => setMatModalOpen(false)}
                className="inline-flex size-8 items-center justify-center rounded-lg text-slate-500 hover:bg-slate-100"
              >
                <X className="size-4" />
              </button>
            </div>
            <form
              onSubmit={(e) => {
                e.preventDefault();
                if (!matTitle.trim()) {
                  showToast("Judul materi wajib diisi.", "warning");
                  return;
                }
                saveMaterialMutation.mutate();
              }}
              className="space-y-4 p-5"
            >
              <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                <div className="sm:col-span-2">
                  <label className="mb-1.5 block text-xs font-semibold text-slate-700">
                    Judul Materi
                  </label>
                  <input
                    type="text"
                    maxLength={255}
                    value={matTitle}
                    onChange={(e) => setMatTitle(e.target.value)}
                    placeholder="Contoh: Ringkasan Konsep Fotosintesis"
                    className="min-h-10 w-full rounded-xl border border-slate-300 px-3.5 py-2 text-sm"
                  />
                </div>

                <div>
                  <label className="mb-1.5 block text-xs font-semibold text-slate-700">
                    Modul (Opsional)
                  </label>
                  <select
                    value={matModuleId}
                    onChange={(e) => setMatModuleId(e.target.value)}
                    className="min-h-10 w-full rounded-xl border border-slate-300 bg-white px-3 py-2 text-sm"
                  >
                    <option value="">— Tanpa Modul (Umum) —</option>
                    {modules.map((m) => (
                      <option key={m.id} value={m.id}>
                        {m.title}
                      </option>
                    ))}
                  </select>
                </div>

                <div>
                  <label className="mb-1.5 block text-xs font-semibold text-slate-700">
                    Jenis Konten
                  </label>
                  <select
                    value={matType}
                    onChange={(e) => setMatType(e.target.value as LMSMaterialContentType)}
                    className="min-h-10 w-full rounded-xl border border-slate-300 bg-white px-3 py-2 text-sm"
                  >
                    <option value="rich_text">Teks / Artikel (Rich Text)</option>
                    <option value="file">Berkas / Dokumen (PDF, DOCX, Gambar)</option>
                    <option value="link">Tautan Eksternal</option>
                    <option value="video_embed">Video (YouTube / Vimeo)</option>
                  </select>
                </div>

                <div>
                  <label className="mb-1.5 block text-xs font-semibold text-slate-700">
                    Status Publikasi
                  </label>
                  <select
                    value={matStatus}
                    onChange={(e) => setMatStatus(e.target.value as LMSMaterialStatus)}
                    className="min-h-10 w-full rounded-xl border border-slate-300 bg-white px-3 py-2 text-sm"
                  >
                    <option value="published">Terbit Sekarang</option>
                    <option value="draft">Simpan sebagai Draf</option>
                    <option value="scheduled">Jadwalkan Publikasi</option>
                    <option value="archived">Arsipkan</option>
                  </select>
                </div>

                <div>
                  <label className="mb-1.5 block text-xs font-semibold text-slate-700">
                    {matStatus === "scheduled" ? "Waktu Publikasi" : "Urutan"}
                  </label>
                  {matStatus === "scheduled" ? (
                    <input
                      type="datetime-local"
                      value={matPublishAt}
                      onChange={(e) => setMatPublishAt(e.target.value)}
                      className="min-h-10 w-full rounded-xl border border-slate-300 px-3 py-2 text-sm tabular-nums"
                    />
                  ) : (
                    <input
                      type="number"
                      min={0}
                      value={matOrder}
                      onChange={(e) => setMatOrder(Number(e.target.value))}
                      className="min-h-10 w-full rounded-xl border border-slate-300 px-3 py-2 text-sm tabular-nums"
                    />
                  )}
                </div>
              </div>

              {(matType === "link" || matType === "video_embed") && (
                <div>
                  <label className="mb-1.5 block text-xs font-semibold text-slate-700">
                    {matType === "video_embed" ? "URL Video YouTube / Vimeo" : "URL Tautan (https://)"}
                  </label>
                  <input
                    type="url"
                    value={matExternalUrl}
                    onChange={(e) => setMatExternalUrl(e.target.value)}
                    placeholder="https://..."
                    className="min-h-10 w-full rounded-xl border border-slate-300 px-3.5 py-2 text-sm"
                  />
                </div>
              )}

              <div>
                <label className="mb-1.5 block text-xs font-semibold text-slate-700">
                  Isi Materi / Catatan Pendamping
                </label>
                <RichTextEditor
                  value={matBodyHtml}
                  onChange={setMatBodyHtml}
                  variant="lms"
                  onUploadImage={handleEditorImageUpload}
                />
              </div>

              <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-slate-200 bg-slate-50 px-3.5 py-3">
                <div className="min-w-0 flex-1">
                  <p className="text-xs font-semibold text-slate-800">Lampiran Berkas Materi</p>
                  <p className="truncate text-[11px] text-slate-500">
                    {matMediaName || "PDF, DOCX, JPG, PNG, atau WEBP (maks 5–10 MB)"}
                  </p>
                </div>
                <div className="flex items-center gap-2">
                  {matMediaId && (
                    <button
                      type="button"
                      onClick={() => {
                        setMatMediaId(null);
                        setMatMediaName("");
                      }}
                      className="rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs font-semibold text-slate-600"
                    >
                      Hapus
                    </button>
                  )}
                  <label className="inline-flex cursor-pointer items-center gap-1.5 rounded-lg border border-emerald-200 bg-emerald-50 px-3 py-1.5 text-xs font-semibold text-emerald-800 hover:bg-emerald-100">
                    {uploadingFile ? (
                      <Loader2 className="size-3.5 animate-spin" />
                    ) : (
                      <Upload className="size-3.5" />
                    )}
                    <span>{uploadingFile ? "Mengunggah..." : "Unggah Berkas"}</span>
                    <input
                      type="file"
                      accept=".pdf,.docx,.jpg,.jpeg,.png,.webp"
                      disabled={uploadingFile}
                      onChange={(e) => {
                        void handleMaterialFileUpload(e.target.files?.[0] ?? null);
                        e.target.value = "";
                      }}
                      className="hidden"
                    />
                  </label>
                </div>
              </div>

              <div className="flex justify-end gap-2 border-t border-slate-100 pt-4">
                <button
                  type="button"
                  onClick={() => setMatModalOpen(false)}
                  className="min-h-10 rounded-xl border border-slate-200 px-4 py-2 text-xs font-semibold text-slate-700"
                >
                  Batal
                </button>
                <button
                  type="submit"
                  disabled={saveMaterialMutation.isPending || uploadingFile}
                  className="inline-flex min-h-10 items-center gap-2 rounded-xl bg-emerald-700 px-4 py-2 text-xs font-semibold text-white hover:bg-emerald-800 disabled:opacity-60"
                >
                  {saveMaterialMutation.isPending && <Loader2 className="size-3.5 animate-spin" />}
                  Simpan Materi
                </button>
              </div>
            </form>
          </div>
        </div>
      )}

      {/* Teacher Progress Summary Modal */}
      {showProgressModal && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/45 p-4 backdrop-blur-xs"
          role="dialog"
          aria-modal="true"
        >
          <div className="max-h-[85vh] w-full max-w-2xl overflow-hidden rounded-2xl border border-slate-200 bg-white shadow-xl flex flex-col">
            <div className="flex items-center justify-between border-b border-slate-200 px-5 py-4">
              <div>
                <h3 className="text-base font-bold text-slate-900">Progres Belajar Siswa</h3>
                <p className="text-xs text-slate-500 tabular-nums">
                  Total materi terbit: {progressQuery.data?.published_materials ?? 0}
                </p>
              </div>
              <button
                type="button"
                onClick={() => setShowProgressModal(false)}
                className="inline-flex size-8 items-center justify-center rounded-lg text-slate-500 hover:bg-slate-100"
              >
                <X className="size-4" />
              </button>
            </div>
            <div className="flex-1 overflow-y-auto">
              {progressQuery.isLoading ? (
                <div className="flex items-center justify-center py-12 text-xs text-slate-500">
                  <Loader2 className="mr-2 size-4 animate-spin text-emerald-700" />
                  Memuat progres siswa...
                </div>
              ) : (progressQuery.data?.students ?? []).length === 0 ? (
                <p className="py-12 text-center text-xs text-slate-500">
                  Belum ada data siswa terdaftar di kelas ini.
                </p>
              ) : (
                <table className="w-full text-left text-xs">
                  <thead className="sticky top-0 border-b border-slate-200 bg-slate-50/95 text-[11px] font-bold uppercase tracking-wider text-slate-500 backdrop-blur">
                    <tr>
                      <th className="px-4 py-3">Nama Siswa</th>
                      <th className="px-4 py-3 text-right">Dibuka</th>
                      <th className="px-4 py-3 text-right">Selesai</th>
                      <th className="px-4 py-3 text-right">Ketuntasan</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-slate-100">
                    {(progressQuery.data?.students ?? []).map((row) => {
                      const pct =
                        row.total_materials > 0
                          ? Math.round((row.completed_count / row.total_materials) * 100)
                          : 0;
                      return (
                        <tr key={row.student_id} className="hover:bg-slate-50/70">
                          <td className="px-4 py-2.5 font-semibold text-slate-800">
                            {row.student_name}
                          </td>
                          <td className="px-4 py-2.5 text-right tabular-nums text-slate-600">
                            {row.viewed_count}/{row.total_materials}
                          </td>
                          <td className="px-4 py-2.5 text-right tabular-nums font-semibold text-emerald-700">
                            {row.completed_count}/{row.total_materials}
                          </td>
                          <td className="px-4 py-2.5 text-right tabular-nums font-bold text-slate-900">
                            {pct}%
                          </td>
                        </tr>
                      );
                    })}
                  </tbody>
                </table>
              )}
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
