"use client";

import { useEffect, useMemo, useRef, useState } from "react";
import Link from "next/link";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { api } from "@/lib/api/client";
import {
  auth,
  getRoleLabel,
  isAdminLike,
  normalizeRole,
  PRINCIPAL_ELIGIBLE_ROLES,
} from "@/lib/auth";
import {
  getJenjangSummary,
  inferJenjangFromUnitType,
  JENJANG_OPTIONS,
  normalizeJenjang,
  UNIT_TYPE_OPTIONS,
  type Jenjang,
} from "@/lib/jenjang";
import { useToast } from "@/components/ui/toast-provider";
import {
  Building2,
  CheckCircle2,
  GraduationCap,
  Image as ImageIcon,
  Info,
  Loader2,
  RefreshCw,
  Save,
  Trash2,
  UploadCloud,
  UserRound,
} from "lucide-react";
import { FieldError, FormField, getErrorMessage } from "@/components/ui/form-field";
import { FilterableSelect, type SelectOption } from "@/components/ui/filterable-select";
import { useSchool } from "@/context/school-context";
import { compressImageToDataUrl } from "@/lib/image-compression";
import { getEntityId, type ListResponse } from "@/types/api";
import { teacherDisplayName, type Teacher } from "@/types/teacher";

type SchoolProfileData = {
  school_id?: string;
  name?: string;
  school_name?: string;
  npsn?: string;
  nsm?: string;
  unit_type?: string;
  jenjang?: Jenjang | null;
  supported_grade_levels?: number[];
  supported_fases?: string[];
  phone?: string;
  address?: string;
  province?: string;
  postal_code?: string;
  foundation?: string;
  report_place?: string;
  report_date?: string;
  principal_name?: string;
  principal_nip?: string;
  principal_user_id?: string | null;
  logo?: string;
  report_watermark_enabled?: boolean;
};

const inputCls =
  "min-h-11 w-full rounded-lg border border-slate-200 bg-white px-3 py-2.5 text-sm text-slate-900 outline-none transition duration-150 focus:border-indigo-500 focus:ring-2 focus:ring-indigo-500/15 disabled:bg-slate-50 disabled:text-slate-600";

export default function SchoolProfilePage() {
  const { selectedSchoolId } = useSchool();
  const { showToast } = useToast();
  const queryClient = useQueryClient();
  const [formError, setFormError] = useState<string | null>(null);
  const [compressingLogo, setCompressingLogo] = useState(false);
  const logoInputRef = useRef<HTMLInputElement>(null);

  const [form, setForm] = useState<SchoolProfileData>({
    school_name: "",
    npsn: "",
    nsm: "",
    unit_type: "SD",
    jenjang: "SD",
    phone: "",
    address: "",
    province: "",
    postal_code: "",
    foundation: "",
    report_place: "",
    report_date: "",
    principal_name: "",
    principal_nip: "",
    principal_user_id: null,
    logo: "",
    report_watermark_enabled: false,
  });

  const role = auth.getRole();
  const username = auth.getUsername();
  const jwtSchoolId = auth.getSchoolId();
  const isSuperAdmin = role === "super_admin";
  const canEdit = isAdminLike(role);

  const { data, isLoading } = useQuery({
    queryKey: ["school-profile", selectedSchoolId, username ?? ""],
    queryFn: async () => {
      const qs =
        isSuperAdmin && selectedSchoolId
          ? `?school_id=${encodeURIComponent(selectedSchoolId)}`
          : "";
      const res = await api.get<{ data: SchoolProfileData }>(`/schools/profile${qs}`);
      return res.data.data;
    },
  });

  const effectiveSchoolId = selectedSchoolId || data?.school_id || jwtSchoolId || "";

  const teachersQuery = useQuery({
    queryKey: [
      "school-profile-teachers",
      isSuperAdmin ? effectiveSchoolId : effectiveSchoolId || "own",
      username ?? "",
    ],
    queryFn: async () => {
      const qs = new URLSearchParams({
        offset: "0",
        limit: "200",
        fields: "summary",
      });
      if (isSuperAdmin && effectiveSchoolId) {
        qs.set("school_id", effectiveSchoolId);
      }
      const res = await api.get<ListResponse<Teacher>>(`/teachers?${qs.toString()}`);
      return res.data.data ?? [];
    },
    enabled: canEdit && (!isSuperAdmin || Boolean(effectiveSchoolId)),
  });

  const eligiblePrincipals = useMemo(() => {
    const raw = teachersQuery.data ?? [];
    return raw
      .filter((t) => {
        const norm = normalizeRole(t.role);
        return norm !== null && (PRINCIPAL_ELIGIBLE_ROLES as readonly string[]).includes(norm);
      })
      .sort((a, b) =>
        teacherDisplayName(a).localeCompare(teacherDisplayName(b), "id-ID", {
          sensitivity: "base",
        }),
      );
  }, [teachersQuery.data]);

  const teacherOptions = useMemo<SelectOption[]>(() => {
    const opts = eligiblePrincipals
      .map((t) => {
        const id = String(getEntityId(t));
        if (!id) return null;
        const displayName = t.nama_lengkap?.trim() || teacherDisplayName(t);
        const roleTag = getRoleLabel(t.role);
        const nip = t.nip?.trim();
        return {
          value: id,
          label: `${displayName} (${roleTag})${nip ? ` — NIP: ${nip}` : ""}`,
        };
      })
      .filter((o): o is SelectOption => o !== null);

    const currentId = form.principal_user_id?.trim() ?? "";
    if (currentId && !opts.some((o) => o.value === currentId)) {
      const fallbackLabel = form.principal_name?.trim()
        ? `${form.principal_name.trim()}${form.principal_nip?.trim() ? ` — NIP: ${form.principal_nip.trim()}` : ""}`
        : currentId;
      opts.unshift({ value: currentId, label: fallbackLabel });
    }
    return opts;
  }, [eligiblePrincipals, form.principal_user_id, form.principal_name, form.principal_nip]);

  const selectedPrincipalTeacher = useMemo(() => {
    const pid = form.principal_user_id?.trim() ?? "";
    if (!pid) return null;
    return eligiblePrincipals.find((t) => String(getEntityId(t)) === pid) ?? null;
  }, [eligiblePrincipals, form.principal_user_id]);

  const resolvedPrincipalName = selectedPrincipalTeacher
    ? teacherDisplayName(selectedPrincipalTeacher)
    : (form.principal_name?.trim() ?? "");

  const resolvedPrincipalNip = selectedPrincipalTeacher
    ? (selectedPrincipalTeacher.nip?.trim() ?? "")
    : (form.principal_nip?.trim() ?? "");

  useEffect(() => {
    if (data) {
      const resolvedJenjang =
        normalizeJenjang(data.jenjang) ?? inferJenjangFromUnitType(data.unit_type);
      setForm({
        school_id: data.school_id,
        school_name: data.school_name || data.name || "",
        npsn: data.npsn || "",
        nsm: data.nsm || "",
        unit_type: data.unit_type || resolvedJenjang || "SD",
        jenjang: resolvedJenjang,
        phone: data.phone || "",
        address: data.address || "",
        province: data.province || "",
        postal_code: data.postal_code || "",
        foundation: data.foundation || "",
        report_place: data.report_place || "",
        report_date: data.report_date || "",
        principal_name: data.principal_name || "",
        principal_nip: data.principal_nip || "",
        principal_user_id: data.principal_user_id ?? null,
        logo: data.logo || "",
        report_watermark_enabled: Boolean(data.report_watermark_enabled),
      });
    }
  }, [data]);

  const unitTypeChoices = useMemo(() => {
    const base = UNIT_TYPE_OPTIONS.map((item) => ({ value: item.value, label: item.label }));
    const cur = (form.unit_type ?? "").trim();
    if (cur && !base.some((o) => o.value === cur)) {
      base.push({ value: cur, label: `${cur} (Legacy)` });
    }
    return base;
  }, [form.unit_type]);

  const handleLogoChange = async (e: React.ChangeEvent<HTMLInputElement>) => {
    if (!canEdit) return;
    const file = e.target.files?.[0];
    e.target.value = "";
    if (!file) return;
    setCompressingLogo(true);
    try {
      const compressed = await compressImageToDataUrl(file, {
        maxDimension: 800,
        maxBytes: 300 * 1024,
        preserveTransparency: true,
      });
      setForm((prev) => ({ ...prev, logo: compressed }));
    } catch {
      showToast("Gagal memproses gambar logo", "error");
    } finally {
      setCompressingLogo(false);
    }
  };

  const updateMutation = useMutation({
    mutationFn: (payload: SchoolProfileData) => api.put("/schools/profile", payload),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["school-profile"] });
      queryClient.invalidateQueries({ queryKey: ["school-profile-header"] });
      queryClient.invalidateQueries({ queryKey: ["schools"] });
      queryClient.invalidateQueries({ queryKey: ["global-schools"] });
      setFormError(null);
      showToast("Profil sekolah berhasil disimpan", "success");
    },
    onError: (error: unknown) => {
      const message = getErrorMessage(error, "Gagal menyimpan profil sekolah");
      setFormError(message);
      showToast(message, "error");
    },
  });

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    if (!canEdit) return;
    const rawPayload: SchoolProfileData = {
      ...form,
      jenjang: form.jenjang ?? null,
      report_watermark_enabled: Boolean(form.report_watermark_enabled),
      principal_user_id: form.principal_user_id?.trim() ? form.principal_user_id.trim() : null,
    };
    if (selectedPrincipalTeacher) {
      rawPayload.principal_name = teacherDisplayName(selectedPrincipalTeacher);
      rawPayload.principal_nip = selectedPrincipalTeacher.nip?.trim() ?? "";
    }
    const payload = auth.stripSchoolId(
      rawPayload as unknown as Record<string, unknown>,
    ) as SchoolProfileData;
    updateMutation.mutate(payload);
  };

  if (isLoading) {
    return (
      <div className="flex h-64 items-center justify-center">
        <Loader2 className="size-8 animate-spin text-indigo-600" />
      </div>
    );
  }

  return (
    <div className="max-w-4xl space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-3 border-b border-slate-200 pb-4">
        <div>
          <h1 className="text-2xl font-bold tracking-tight text-slate-900">Profil Sekolah</h1>
          <p className="mt-0.5 text-sm text-slate-600">
            Atur jenjang satuan pendidikan, identitas resmi, dan penandatangan rapor.
          </p>
        </div>
        {form.jenjang && (
          <div className="inline-flex items-center gap-2 rounded-xl border border-indigo-200 bg-indigo-50 px-3.5 py-2 text-xs font-semibold text-indigo-900">
            <GraduationCap className="size-4 text-indigo-600" />
            <span>{getJenjangSummary(form.jenjang)}</span>
          </div>
        )}
      </div>

      {!canEdit && (
        <div className="flex items-start gap-2.5 rounded-xl border border-sky-200 bg-sky-50 px-4 py-3 text-xs font-medium text-sky-900">
          <Info className="mt-0.5 size-4 shrink-0 text-sky-700" />
          <span>Mode baca saja — perubahan profil sekolah dilakukan oleh Admin Sekolah.</span>
        </div>
      )}

      <form onSubmit={handleSubmit} className="space-y-6">
        <div className="space-y-5 rounded-2xl border border-slate-200 bg-white p-6">
          <div className="flex items-center gap-2 border-b border-slate-100 pb-3 text-sm font-semibold text-slate-900">
            <ImageIcon className="size-4 text-indigo-600" />
            <span>Logo Resmi Sekolah</span>
          </div>

          <div className="flex flex-col items-start gap-5 sm:flex-row sm:items-center">
            {form.logo ? (
              // eslint-disable-next-line @next/next/no-img-element
              <img
                src={form.logo}
                alt="Logo Resmi Sekolah"
                className="size-24 shrink-0 rounded-2xl border border-slate-200 bg-slate-50 object-contain p-2"
              />
            ) : (
              <div className="flex size-24 shrink-0 flex-col items-center justify-center rounded-2xl border-2 border-dashed border-slate-200 bg-slate-50 text-slate-400">
                <Building2 className="size-8 stroke-[1.5]" />
                <span className="mt-1 text-[10px] font-medium">Belum ada logo</span>
              </div>
            )}

            <div className="flex-1 space-y-2.5">
              <div>
                <p className="text-sm font-semibold text-slate-800">Unggah Logo Sekolah / Yayasan</p>
                <p className="text-xs text-slate-500">
                  Logo ditampilkan pada sampul dan kop resmi cetakan rapor. Format: PNG, JPG, atau
                  WebP.
                </p>
              </div>

              <input
                ref={logoInputRef}
                type="file"
                accept="image/png,image/jpeg,image/webp,image/svg+xml"
                onChange={handleLogoChange}
                className="hidden"
              />

              {canEdit && (
                <div className="flex flex-wrap items-center gap-2.5">
                  <button
                    type="button"
                    disabled={compressingLogo}
                    onClick={() => logoInputRef.current?.click()}
                    className="inline-flex min-h-9 items-center gap-2 rounded-xl border border-indigo-200 bg-indigo-50 px-3.5 py-2 text-xs font-semibold text-indigo-700 transition duration-150 hover:bg-indigo-100 disabled:opacity-60"
                  >
                    {compressingLogo ? (
                      <Loader2 className="size-4 animate-spin" />
                    ) : (
                      <UploadCloud className="size-4" />
                    )}
                    {compressingLogo
                      ? "Mengompresi..."
                      : form.logo
                        ? "Ganti Logo"
                        : "Pilih File Gambar"}
                  </button>

                  {form.logo && (
                    <button
                      type="button"
                      onClick={() => setForm((prev) => ({ ...prev, logo: "" }))}
                      className="inline-flex min-h-9 items-center gap-1.5 rounded-xl border border-rose-200 bg-rose-50 px-3.5 py-2 text-xs font-semibold text-rose-700 transition duration-150 hover:bg-rose-100"
                    >
                      <Trash2 className="size-3.5" />
                      Hapus Logo
                    </button>
                  )}
                </div>
              )}
            </div>
          </div>

          <div className="space-y-2.5 border-t border-slate-100 pt-4">
            <div className="flex items-start justify-between gap-4 rounded-xl border border-slate-200 bg-slate-50/70 p-4">
              <div className="space-y-1">
                <label
                  htmlFor="report-watermark-toggle"
                  className="block cursor-pointer text-sm font-semibold text-slate-800"
                >
                  Tampilkan Watermark Logo di Sampul, Biodata &amp; Isi Rapor
                </label>
                <p id="report-watermark-help" className="text-xs leading-relaxed text-slate-500">
                  Menampilkan logo sekolah secara transparan di tengah halaman sampul, biodata, dan
                  isi rapor (format PNG/JPEG/WebP untuk cetak PDF).
                </p>
              </div>
              <button
                id="report-watermark-toggle"
                type="button"
                role="switch"
                disabled={!canEdit}
                aria-checked={Boolean(form.report_watermark_enabled)}
                aria-describedby="report-watermark-help"
                onClick={() =>
                  setForm((prev) => ({
                    ...prev,
                    report_watermark_enabled: !prev.report_watermark_enabled,
                  }))
                }
                className={`relative mt-0.5 inline-flex h-6 w-11 shrink-0 cursor-pointer items-center rounded-full border-2 border-transparent transition-colors duration-150 disabled:cursor-not-allowed disabled:opacity-60 ${
                  form.report_watermark_enabled ? "bg-emerald-600" : "bg-slate-300"
                }`}
              >
                <span className="sr-only">Tampilkan Watermark Logo</span>
                <span
                  aria-hidden="true"
                  className={`pointer-events-none inline-block size-5 transform rounded-full bg-white shadow-sm transition duration-150 ${
                    form.report_watermark_enabled ? "translate-x-5" : "translate-x-0"
                  }`}
                />
              </button>
            </div>

            {!form.logo ? (
              <div className="flex items-start gap-2 rounded-xl border border-amber-200 bg-amber-50/70 px-3.5 py-2.5 text-xs text-amber-900">
                <Info className="mt-0.5 size-3.5 shrink-0 text-amber-700" />
                <span>Unggah logo sekolah terlebih dahulu agar watermark tampil.</span>
              </div>
            ) : form.logo.trim().toLowerCase().startsWith("data:image/svg") ? (
              <div className="flex items-start gap-2 rounded-xl border border-amber-200 bg-amber-50/70 px-3.5 py-2.5 text-xs text-amber-900">
                <Info className="mt-0.5 size-3.5 shrink-0 text-amber-700" />
                <span>
                  Logo SVG hanya tampil di preview HTML; gunakan PNG/JPEG/WebP untuk cetak PDF.
                </span>
              </div>
            ) : null}
          </div>
        </div>

        <div className="space-y-5 rounded-2xl border border-slate-200 bg-white p-6">
          <div className="flex items-center gap-2 border-b border-slate-100 pb-3 text-sm font-semibold text-slate-900">
            <Building2 className="size-4 text-indigo-600" />
            <span>Identitas &amp; Jenjang Sekolah</span>
          </div>

          <div className="grid gap-4 sm:grid-cols-2">
            <FormField label="Nama Sekolah / Satuan Pendidikan" required>
              <input
                type="text"
                disabled={!canEdit}
                value={form.school_name || ""}
                onChange={(e) => setForm({ ...form, school_name: e.target.value })}
                placeholder="Contoh: SMP Negeri 1 Nusantara"
                className={inputCls}
                required
              />
            </FormField>

            <FormField
              label="Jenjang Pendidikan (Kurikulum Merdeka)"
              help={
                form.jenjang
                  ? `Rentang aktif: ${getJenjangSummary(form.jenjang)}`
                  : "Pilih SD, SMP, atau SMA untuk mengaktifkan tingkat kelas & Fase A–F."
              }
            >
              <select
                disabled={!canEdit}
                value={form.jenjang ?? ""}
                onChange={(e) => {
                  const nextJenjang = normalizeJenjang(e.target.value);
                  setForm((prev) => ({
                    ...prev,
                    jenjang: nextJenjang,
                    unit_type:
                      nextJenjang &&
                      (!prev.unit_type || inferJenjangFromUnitType(prev.unit_type) !== nextJenjang)
                        ? nextJenjang
                        : prev.unit_type,
                  }));
                }}
                className={inputCls}
              >
                <option value="">— Pilih Jenjang (SD / SMP / SMA) —</option>
                {JENJANG_OPTIONS.map((opt) => (
                  <option key={opt.value} value={opt.value}>
                    {opt.label}
                  </option>
                ))}
              </select>
            </FormField>

            <FormField label="Jenis Satuan Pendidikan">
              <select
                disabled={!canEdit}
                value={form.unit_type || "SD"}
                onChange={(e) => {
                  const val = e.target.value;
                  const inferred = inferJenjangFromUnitType(val);
                  setForm((prev) => ({
                    ...prev,
                    unit_type: val,
                    jenjang: inferred ?? prev.jenjang,
                  }));
                }}
                className={inputCls}
              >
                {unitTypeChoices.map((opt) => (
                  <option key={opt.value} value={opt.value}>
                    {opt.label}
                  </option>
                ))}
              </select>
            </FormField>

            <FormField label="NPSN (Nomor Pokok Sekolah Nasional)">
              <input
                type="text"
                disabled={!canEdit}
                value={form.npsn || ""}
                onChange={(e) => setForm({ ...form, npsn: e.target.value })}
                placeholder="Contoh: 20219876"
                className={`${inputCls} tabular-nums`}
              />
            </FormField>

            <FormField label="NSM (Nomor Statistik Madrasah, Opsional)">
              <input
                type="text"
                disabled={!canEdit}
                value={form.nsm || ""}
                onChange={(e) => setForm({ ...form, nsm: e.target.value })}
                placeholder="Khusus MI / MTs / MA (opsional)"
                className={`${inputCls} tabular-nums`}
              />
            </FormField>

            <FormField label="Yayasan / Instansi Pengelola" required>
              <input
                type="text"
                disabled={!canEdit}
                value={form.foundation || ""}
                onChange={(e) => setForm({ ...form, foundation: e.target.value })}
                placeholder="Contoh: Dinas Pendidikan / Yayasan Pendidikan"
                className={inputCls}
                required
              />
            </FormField>

            <FormField label="Nomor Telepon" required>
              <input
                type="text"
                disabled={!canEdit}
                value={form.phone || ""}
                onChange={(e) => setForm({ ...form, phone: e.target.value })}
                placeholder="Contoh: (022) 1234567"
                className={`${inputCls} tabular-nums`}
                required
              />
            </FormField>
          </div>
        </div>

        <div className="space-y-5 rounded-2xl border border-slate-200 bg-white p-6">
          <div className="flex items-center gap-2 border-b border-slate-100 pb-3 text-sm font-semibold text-slate-900">
            <CheckCircle2 className="size-4 text-emerald-600" />
            <span>Alamat &amp; Titimangsa Rapor</span>
          </div>

          <div className="grid gap-4 sm:grid-cols-2">
            <FormField label="Alamat Lengkap" required>
              <textarea
                disabled={!canEdit}
                value={form.address || ""}
                onChange={(e) => setForm({ ...form, address: e.target.value })}
                rows={2}
                className={inputCls}
                required
              />
            </FormField>
            <FormField label="Provinsi" required>
              <input
                type="text"
                disabled={!canEdit}
                value={form.province || ""}
                onChange={(e) => setForm({ ...form, province: e.target.value })}
                className={inputCls}
                required
              />
            </FormField>
            <FormField label="Kode Pos" required>
              <input
                type="text"
                disabled={!canEdit}
                value={form.postal_code || ""}
                onChange={(e) => setForm({ ...form, postal_code: e.target.value })}
                className={`${inputCls} tabular-nums`}
                required
              />
            </FormField>
            <FormField label="Tempat Penerbitan Rapor" required>
              <input
                type="text"
                disabled={!canEdit}
                value={form.report_place || ""}
                onChange={(e) => setForm({ ...form, report_place: e.target.value })}
                placeholder="Contoh: Bandung"
                className={inputCls}
                required
              />
            </FormField>
            <FormField label="Tanggal Pembagian Rapor" required>
              <input
                type="text"
                disabled={!canEdit}
                value={form.report_date || ""}
                onChange={(e) => setForm({ ...form, report_date: e.target.value })}
                placeholder="Contoh: 20 Desember 2026"
                className={inputCls}
                required
              />
            </FormField>
          </div>
        </div>

        <div className="space-y-5 rounded-2xl border border-slate-200 bg-white p-6">
          <div className="flex items-center justify-between gap-2 border-b border-slate-100 pb-3">
            <div className="flex items-center gap-2 text-sm font-semibold text-slate-900">
              <UserRound className="size-4 text-indigo-600" />
              <span>Kepala Sekolah</span>
            </div>
            {form.principal_user_id ? (
              <span className="inline-flex items-center rounded-full border border-emerald-200 bg-emerald-50 px-2.5 py-0.5 text-xs font-semibold text-emerald-700">
                Tertaut ke akun pengguna
              </span>
            ) : resolvedPrincipalName ? (
              <span className="inline-flex items-center rounded-full border border-amber-200 bg-amber-50 px-2.5 py-0.5 text-xs font-semibold text-amber-800">
                Belum tertaut ke akun
              </span>
            ) : null}
          </div>

          {!canEdit ? (
            <div className="grid gap-3 rounded-xl border border-slate-200 bg-slate-50/70 p-4 sm:grid-cols-2">
              <div>
                <div className="text-xs font-semibold uppercase tracking-wide text-slate-500">
                  Nama Kepala Sekolah
                </div>
                <div className="mt-1 text-sm font-semibold text-slate-900">
                  {resolvedPrincipalName || "-"}
                </div>
              </div>
              <div>
                <div className="text-xs font-semibold uppercase tracking-wide text-slate-500">
                  NIP Kepala Sekolah
                </div>
                <div className="mt-1 text-sm font-medium text-slate-800 tabular-nums">
                  {resolvedPrincipalNip || "-"}
                </div>
              </div>
            </div>
          ) : teachersQuery.isLoading ? (
            <div className="flex items-center gap-2 rounded-xl border border-slate-200 bg-slate-50 px-4 py-3 text-sm text-slate-600">
              <Loader2 className="size-4 animate-spin text-indigo-600" />
              <span>Memuat daftar kepala sekolah &amp; pendidik...</span>
            </div>
          ) : teachersQuery.isError ? (
            <div className="space-y-3">
              <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-rose-200 bg-rose-50 px-4 py-3 text-sm text-rose-700">
                <span>Gagal memuat daftar pendidik untuk pemilihan Kepala Sekolah.</span>
                <button
                  type="button"
                  onClick={() => void teachersQuery.refetch()}
                  className="inline-flex items-center gap-1.5 rounded-lg bg-white px-3 py-1.5 text-xs font-semibold text-rose-700 ring-1 ring-rose-200 hover:bg-rose-100"
                >
                  <RefreshCw className="size-3.5" />
                  Coba Lagi
                </button>
              </div>
            </div>
          ) : eligiblePrincipals.length === 0 ? (
            <div className="space-y-4">
              <div className="flex items-start gap-2.5 rounded-xl border border-amber-200 bg-amber-50/70 px-4 py-3 text-xs leading-relaxed text-amber-900">
                <Info className="mt-0.5 size-4 shrink-0 text-amber-700" />
                <div>
                  Sekolah belum memiliki akun Kepala Sekolah atau Pendidik. Isi nama &amp; NIP secara
                  manual atau tambahkan akun di halaman{" "}
                  <Link href="/teachers" className="font-semibold underline hover:text-amber-950">
                    Pengguna &amp; Pendidik
                  </Link>
                  .
                </div>
              </div>
              <div className="grid gap-4 sm:grid-cols-2">
                <FormField label="Nama Kepala Sekolah" required>
                  <input
                    type="text"
                    value={form.principal_name || ""}
                    onChange={(e) =>
                      setForm({ ...form, principal_name: e.target.value, principal_user_id: null })
                    }
                    className={inputCls}
                    required
                  />
                </FormField>
                <FormField label="NIP Kepala Sekolah (Opsional)">
                  <input
                    type="text"
                    value={form.principal_nip || ""}
                    onChange={(e) =>
                      setForm({ ...form, principal_nip: e.target.value, principal_user_id: null })
                    }
                    placeholder="Kosongkan bila tidak ada"
                    className={`${inputCls} tabular-nums`}
                  />
                </FormField>
              </div>
            </div>
          ) : (
            <div className="space-y-4">
              <FormField
                label="Pilih Kepala Sekolah (Kepsek / Wali Kelas / Guru Mapel / Admin)"
                help="Nama dan NIP Kepala Sekolah tersinkron otomatis dengan akun pengguna terpilih."
              >
                <FilterableSelect
                  value={form.principal_user_id ?? ""}
                  onChange={(nextId) => {
                    const matched = eligiblePrincipals.find(
                      (t) => String(getEntityId(t)) === nextId,
                    );
                    setForm((prev) => ({
                      ...prev,
                      principal_user_id: nextId ? nextId : null,
                      principal_name: matched ? teacherDisplayName(matched) : "",
                      principal_nip: matched ? (matched.nip?.trim() ?? "") : "",
                    }));
                  }}
                  options={teacherOptions}
                  placeholder="— Pilih Kepala Sekolah —"
                  filterPlaceholder="Cari nama, peran, atau NIP..."
                  minOptions={8}
                />
              </FormField>

              <div className="grid gap-3 rounded-xl border border-slate-200 bg-slate-50/70 p-4 sm:grid-cols-2">
                <div>
                  <div className="text-xs font-semibold uppercase tracking-wide text-slate-500">
                    Nama Kepala Sekolah
                  </div>
                  <div className="mt-1 text-sm font-semibold text-slate-900">
                    {resolvedPrincipalName || (
                      <span className="font-normal text-slate-400">Belum dipilih</span>
                    )}
                  </div>
                </div>
                <div>
                  <div className="text-xs font-semibold uppercase tracking-wide text-slate-500">
                    NIP Kepala Sekolah
                  </div>
                  <div className="mt-1 text-sm font-medium text-slate-800 tabular-nums">
                    {resolvedPrincipalNip || (
                      <span className="font-normal text-slate-400">Belum diisi</span>
                    )}
                  </div>
                </div>
                {form.principal_user_id && !resolvedPrincipalNip ? (
                  <div className="flex items-start gap-2 rounded-lg bg-white px-3 py-2 text-xs text-slate-600 ring-1 ring-slate-200 sm:col-span-2">
                    <Info className="mt-0.5 size-3.5 shrink-0 text-indigo-600" />
                    <span>
                      NIP belum diisi. Lengkapi di halaman{" "}
                      <Link
                        href="/teachers"
                        className="font-semibold text-indigo-600 underline hover:text-indigo-700"
                      >
                        Pengguna &amp; Pendidik
                      </Link>{" "}
                      agar tampil otomatis pada rapor.
                    </span>
                  </div>
                ) : null}
              </div>
            </div>
          )}
        </div>

        {formError ? <FieldError id="school-profile-error" message={formError} /> : null}
        {canEdit && (
          <div className="flex justify-end">
            <button
              type="submit"
              disabled={updateMutation.isPending}
              className="inline-flex min-h-11 items-center gap-2 rounded-xl bg-indigo-600 px-5 py-2.5 text-sm font-semibold text-white transition duration-150 hover:bg-indigo-700 disabled:opacity-50"
            >
              {updateMutation.isPending ? (
                <Loader2 className="size-4 animate-spin" />
              ) : (
                <Save className="size-4" />
              )}
              Simpan Profil Sekolah
            </button>
          </div>
        )}
      </form>
    </div>
  );
}
