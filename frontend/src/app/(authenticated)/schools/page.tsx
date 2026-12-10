"use client";

import { useEffect, useMemo, useRef, useCallback, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "@/lib/api/client";
import { auth, getRoleLabel, normalizeRole, PRINCIPAL_ELIGIBLE_ROLES } from "@/lib/auth";
import {
  getJenjangSummary,
  inferJenjangFromUnitType,
  JENJANG_OPTIONS,
  normalizeJenjang,
  type Jenjang,
} from "@/lib/jenjang";
import type { EntityId, ListResponse } from "@/types/api";
import { getEntityId } from "@/types/api";
import type { SubscriptionStatus } from "@/types/school";
import { teacherDisplayName, type Teacher } from "@/types/teacher";
import type {
  RenewInvoiceSnapshot,
  RenewSchoolRequest,
  SubscriptionPlan,
} from "@/types/subscription";
import { Modal } from "@/components/ui/modal";
import { DataTable } from "@/components/ui/data-table";
import { FieldError, getErrorMessage } from "@/components/ui/form-field";
import { FilterableSelect, type SelectOption } from "@/components/ui/filterable-select";
import { useToast } from "@/components/ui/toast-provider";
import { compressImageToDataUrl } from "@/lib/image-compression";
import { SubscriptionPlansModal } from "@/components/subscriptions/subscription-plans-modal";
import { SchoolInvoicesModal } from "@/components/subscriptions/school-invoices-modal";
import {
  PAYMENT_METHOD_OPTIONS,
  SUBSCRIPTION_BADGE,
  computeEffectiveGraceUntilIso,
  extractBlobErrorMessage,
  formatRupiah,
  formatSubscriptionDate,
  getEffectiveSubscriptionStatus,
  toDateInputValue,
} from "@/components/subscriptions/subscription-utils";
import {
  BookText,
  CalendarDays,
  CalendarPlus,
  CreditCard,
  Eye,
  FileText,
  Hash,
  ImageIcon,
  Info,
  Layers,
  Loader2,
  MapPin,
  MapPinned,
  Pencil,
  Plus,
  Receipt,
  RefreshCw,
  RotateCcw,
  School,
  ShieldCheck,
  Signature,
  Trash2,
  UploadCloud,
  UserRound,
  X,
} from "lucide-react";

const DEFAULT_LIMIT = 10;
const DEFAULT_PLAN_CODE = "tahunan_standar";

type School = {
  id?: EntityId;
  uuid?: EntityId;
  name: string;
  code: string;
  address?: string;
  npsn?: string;
  nsm?: string;
  unit_type?: string;
  jenjang?: Jenjang | null;
  phone?: string;
  province?: string;
  postal_code?: string;
  foundation?: string;
  report_place?: string;
  report_date?: string;
  principal_name?: string;
  principal_nip?: string;
  principal_user_id?: string | null;
  headmaster_sign?: string;
  school_stamp?: string;
  desa?: string;
  kecamatan?: string;
  kabupaten?: string;
  logo?: string;
  report_watermark_enabled?: boolean;
  cover_html?: string;
  subscription_status?: SubscriptionStatus;
  subscription_expires_at?: string;
  subscription_grace_until?: string | null;
  subscription_plan?: string;
  subscription_plan_id?: EntityId | null;
};

type SchoolPayload = Omit<School, "id" | "uuid">;

type RenewFormState = {
  plan_id: string;
  years: string;
  amount: string;
  amount_overridden: boolean;
  payment_method: string;
  notes: string;
  mark_paid: boolean;
};

type RenewResponse = {
  data: School;
  invoice?: RenewInvoiceSnapshot;
};

const emptyForm: SchoolPayload = {
  name: "",
  code: "",
  address: "",
  npsn: "",
  nsm: "",
  unit_type: "SD",
  jenjang: "SD",
  phone: "",
  province: "",
  postal_code: "",
  foundation: "",
  report_place: "",
  report_date: "",
  principal_name: "",
  principal_nip: "",
  principal_user_id: null,
  headmaster_sign: "",
  school_stamp: "",
  desa: "",
  kecamatan: "",
  kabupaten: "",
  logo: "",
  report_watermark_enabled: false,
  cover_html: "",
  subscription_status: "active",
  subscription_expires_at: "",
  subscription_plan: "",
  subscription_plan_id: "",
};

const emptyRenewForm: RenewFormState = {
  plan_id: "",
  years: "1",
  amount: "",
  amount_overridden: false,
  payment_method: "",
  notes: "",
  mark_paid: false,
};

function pickDefaultActivePlan(
  activePlans: SubscriptionPlan[],
  schoolPlanId?: EntityId | null
): SubscriptionPlan | undefined {
  if (activePlans.length === 0) return undefined;
  if (schoolPlanId) {
    const matched = activePlans.find((p) => p.id === schoolPlanId);
    if (matched) return matched;
  }
  return activePlans.find((p) => p.code === DEFAULT_PLAN_CODE) ?? activePlans[0];
}

function computePlanRenewalAmount(plan: SubscriptionPlan, years: number): number {
  const planDuration = plan.duration_years > 0 ? plan.duration_years : 1;
  const safeYears = Number.isInteger(years) && years >= 1 ? years : planDuration;
  if (safeYears === planDuration) return plan.price_idr;
  if (planDuration === 1) return plan.price_idr * safeYears;
  return Math.trunc((plan.price_idr * safeYears) / planDuration);
}

export default function SchoolsPage() {
  const router = useRouter();
  const queryClient = useQueryClient();
  const { showToast } = useToast();
  const [formError, setFormError] = useState<string | null>(null);
  const [offset, setOffset] = useState(0);
  const [limit, setLimit] = useState(DEFAULT_LIMIT);
  const [form, setForm] = useState<SchoolPayload>(emptyForm);
  const [editing, setEditing] = useState<School | null>(null);
  const [openModal, setOpenModal] = useState(false);
  const [detailSchool, setDetailSchool] = useState<School | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<School | null>(null);
  const [renewTarget, setRenewTarget] = useState<School | null>(null);
  const [renewForm, setRenewForm] = useState<RenewFormState>(emptyRenewForm);
  const [renewError, setRenewError] = useState<string | null>(null);
  const [openPlansModal, setOpenPlansModal] = useState(false);
  const [invoiceSchool, setInvoiceSchool] = useState<School | null>(null);
  const [downloadingInvoiceId, setDownloadingInvoiceId] = useState<EntityId | null>(null);

  const role = auth.getRole();
  const username = auth.getUsername();

  useEffect(() => {
    if (role && role !== "super_admin") {
      router.replace("/dashboard");
    }
  }, [role, router]);

  const { data, isLoading, isError } = useQuery({
    queryKey: ["schools", role ?? "", username ?? "", offset, limit],
    queryFn: async () => {
      const res = await api.get<ListResponse<School>>(`/schools?offset=${offset}&limit=${limit}`);
      return res.data;
    },
  });

  const editingSchoolId = editing ? getEntityId(editing) : "";

  const schoolTeachersQuery = useQuery({
    queryKey: ["school-teachers", editingSchoolId],
    queryFn: async () => {
      const res = await api.get<ListResponse<Teacher>>(
        `/teachers?offset=0&limit=200&fields=summary&school_id=${encodeURIComponent(editingSchoolId)}`
      );
      return res.data.data ?? [];
    },
    enabled: openModal && Boolean(editingSchoolId),
  });

  const schoolTeachers = useMemo(() => {
    const raw = schoolTeachersQuery.data ?? [];
    return raw
      .filter((t) => {
        const norm = normalizeRole(t.role);
        return norm !== null && (PRINCIPAL_ELIGIBLE_ROLES as readonly string[]).includes(norm);
      })
      .sort((a, b) =>
        teacherDisplayName(a).localeCompare(teacherDisplayName(b), "id-ID", { sensitivity: "base" })
      );
  }, [schoolTeachersQuery.data]);

  const schoolTeacherOptions = useMemo<SelectOption[]>(() => {
    const opts = schoolTeachers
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
  }, [schoolTeachers, form.principal_user_id, form.principal_name, form.principal_nip]);

  const selectedSchoolPrincipal = useMemo(() => {
    const pid = form.principal_user_id?.trim() ?? "";
    if (!pid) return null;
    return schoolTeachers.find((t) => String(getEntityId(t)) === pid) ?? null;
  }, [schoolTeachers, form.principal_user_id]);

  const resolvedFormPrincipalName = selectedSchoolPrincipal
    ? teacherDisplayName(selectedSchoolPrincipal)
    : (form.principal_name?.trim() ?? "");

  const resolvedFormPrincipalNip = selectedSchoolPrincipal
    ? (selectedSchoolPrincipal.nip?.trim() ?? "")
    : (form.principal_nip?.trim() ?? "");

  const { data: plansData = [] } = useQuery({
    queryKey: ["subscription-plans", "all"],
    queryFn: async () => {
      const res = await api.get<{ data: SubscriptionPlan[] }>("/subscription-plans?include_inactive=true");
      return res.data.data ?? [];
    },
  });

  const activePlans = useMemo(
    () => plansData.filter((p) => p.is_active),
    [plansData]
  );

  const selectedRenewPlan = useMemo(
    () => activePlans.find((p) => p.id === renewForm.plan_id) ?? null,
    [activePlans, renewForm.plan_id]
  );

  useEffect(() => {
    if (!renewTarget || renewForm.plan_id || activePlans.length === 0) return;
    const defaultPlan = pickDefaultActivePlan(activePlans, renewTarget.subscription_plan_id);
    if (!defaultPlan) return;
    const defaultYears = defaultPlan.duration_years > 0 ? defaultPlan.duration_years : 1;
    setRenewForm((prev) => ({
      ...prev,
      plan_id: defaultPlan.id,
      years: String(defaultYears),
      amount: prev.amount_overridden
        ? prev.amount
        : String(computePlanRenewalAmount(defaultPlan, defaultYears)),
    }));
  }, [renewTarget, renewForm.plan_id, activePlans]);

  const createMutation = useMutation({
    mutationFn: (payload: SchoolPayload) => api.post("/schools", payload),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["schools"] });
      queryClient.invalidateQueries({ queryKey: ["global-schools"] });
      setForm(emptyForm);
      setOpenModal(false);
      showToast("Sekolah berhasil dibuat", "success");
    },
    onError: (error: unknown) => { const message = getErrorMessage(error, "Gagal membuat sekolah"); setFormError(message); showToast(message, "error"); },
  });

  const updateMutation = useMutation({
    mutationFn: ({ id, payload }: { id: EntityId; payload: SchoolPayload }) => api.put(`/schools/${id}`, payload),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["schools"] });
      queryClient.invalidateQueries({ queryKey: ["school-profile"] });
      queryClient.invalidateQueries({ queryKey: ["school-profile-header"] });
      queryClient.invalidateQueries({ queryKey: ["global-schools"] });
      setEditing(null);
      setForm(emptyForm);
      setOpenModal(false);
      showToast("Sekolah berhasil diperbarui", "success");
    },
    onError: (error: unknown) => { const message = getErrorMessage(error, "Gagal memperbarui sekolah"); setFormError(message); showToast(message, "error"); },
  });

  const deleteMutation = useMutation({
    mutationFn: (id: EntityId) => api.delete(`/schools/${id}`),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["schools"] });
      queryClient.invalidateQueries({ queryKey: ["global-schools"] });
      setDeleteTarget(null);
      showToast("Sekolah berhasil dihapus", "success");
    },
    onError: (error: unknown) => showToast(getErrorMessage(error, "Gagal menghapus sekolah"), "error"),
  });

  const renewMutation = useMutation({
    mutationFn: async ({ id, state }: { id: EntityId; state: RenewFormState }) => {
      const parsedYears = Number.parseInt(state.years, 10);
      if (!Number.isInteger(parsedYears) || parsedYears < 1) {
        throw new Error("Jumlah tahun/siklus minimal 1.");
      }
      const chosenPlan = activePlans.find((p) => p.id === state.plan_id);
      const parsedAmount = Number(state.amount.replace(/[^\d]/g, ""));

      const body: RenewSchoolRequest = {
        years: parsedYears,
        mark_paid: state.mark_paid,
      };
      if (chosenPlan) {
        body.plan_id = chosenPlan.id;
        body.plan = chosenPlan.name;
      }
      // Hanya kirim amount bila Super Admin melakukan override manual;
      // jika tidak, backend menghitung harga dari katalog subscription_plans.
      if (state.amount_overridden && parsedAmount > 0) {
        body.amount = parsedAmount;
      }
      if (state.payment_method.trim()) {
        body.payment_method = state.payment_method.trim();
      }
      if (state.notes.trim()) {
        body.notes = state.notes.trim();
      }
      const reasonParts = [state.payment_method.trim(), state.notes.trim()].filter(Boolean);
      if (reasonParts.length > 0) {
        body.reason = reasonParts.join(" — ");
      }
      const res = await api.post<RenewResponse>(`/schools/${id}/renew`, body);
      return res.data;
    },
    onSuccess: (res, variables) => {
      queryClient.invalidateQueries({ queryKey: ["schools"] });
      queryClient.invalidateQueries({ queryKey: ["school-profile-header"] });
      queryClient.invalidateQueries({ queryKey: ["global-schools"] });
      queryClient.invalidateQueries({ queryKey: ["school-invoices"] });
      const invoiceNo = res.invoice?.invoice_number || res.invoice?.invoice_no;
      const status = res.invoice?.status ?? (variables.state.mark_paid ? "paid" : "unpaid");
      const statusLabel = status === "paid" ? "Lunas" : "Belum Lunas";
      const resYears = res.invoice?.years_snapshot ?? res.invoice?.years ?? (Number.parseInt(variables.state.years, 10) || 1);
      setRenewTarget(null);
      setRenewForm(emptyRenewForm);
      setRenewError(null);
      showToast(
        invoiceNo
          ? `Langganan diperpanjang +${resYears} tahun — ${invoiceNo} (${statusLabel})`
          : `Langganan sekolah diperpanjang +${resYears} tahun (${statusLabel})`,
        "success"
      );
    },
    onError: (error: unknown) => {
      const message = error instanceof Error && !("response" in error)
        ? error.message
        : getErrorMessage(error, "Gagal memperpanjang langganan");
      setRenewError(message);
      showToast(message, "error");
    },
  });

  const openRenewModal = (school: School) => {
    const defaultPlan = pickDefaultActivePlan(activePlans, school.subscription_plan_id);
    const defaultYears = defaultPlan && defaultPlan.duration_years > 0 ? defaultPlan.duration_years : 1;
    setRenewError(null);
    setRenewTarget(school);
    setRenewForm({
      plan_id: defaultPlan?.id ?? "",
      years: String(defaultYears),
      amount: defaultPlan ? String(computePlanRenewalAmount(defaultPlan, defaultYears)) : "",
      amount_overridden: false,
      payment_method: "",
      notes: "",
      mark_paid: false,
    });
  };

  const onDownloadInvoice = async (school: School) => {
    const id = getEntityId(school);
    setDownloadingInvoiceId(id);
    try {
      const res = await api.get<Blob>(`/schools/${id}/invoice-pdf`, { responseType: "blob" });
      const blob = new Blob([res.data], { type: "application/pdf" });
      const url = window.URL.createObjectURL(blob);
      const link = document.createElement("a");
      const safeCode = (school.code || school.name || "sekolah").replace(/[^a-zA-Z0-9_-]+/g, "_");
      link.href = url;
      link.download = `kwitansi_${safeCode}.pdf`;
      document.body.appendChild(link);
      link.click();
      link.remove();
      window.setTimeout(() => window.URL.revokeObjectURL(url), 1000);
      showToast("Kwitansi PDF berhasil diunduh", "success");
    } catch (error: unknown) {
      const msg = await extractBlobErrorMessage(error, "Gagal mengunduh kwitansi PDF");
      showToast(msg, "error");
    } finally {
      setDownloadingInvoiceId(null);
    }
  };

  const buildSubmitPayload = (raw: SchoolPayload): SchoolPayload => {
    const payload: SchoolPayload = {
      ...raw,
      report_watermark_enabled: Boolean(raw.report_watermark_enabled),
    };
    if (editing) {
      const pid = raw.principal_user_id?.trim() ?? "";
      payload.principal_user_id = pid ? pid : null;
      if (selectedSchoolPrincipal) {
        payload.principal_name = teacherDisplayName(selectedSchoolPrincipal);
        payload.principal_nip = selectedSchoolPrincipal.nip?.trim() ?? "";
      }
    } else {
      delete payload.principal_user_id;
    }
    const dateValue = (raw.subscription_expires_at ?? "").trim();
    if (dateValue) {
      payload.subscription_expires_at = dateValue.includes("T") ? dateValue : `${dateValue}T23:59:59+07:00`;
    } else {
      delete payload.subscription_expires_at;
    }
    if (!payload.subscription_status) {
      delete payload.subscription_status;
    }
    const planIdValue = (raw.subscription_plan_id ?? "").trim();
    if (planIdValue) {
      payload.subscription_plan_id = planIdValue;
      const matchedPlan = plansData.find((p) => p.id === planIdValue);
      if (matchedPlan) {
        payload.subscription_plan = matchedPlan.name;
      }
    } else {
      delete payload.subscription_plan_id;
    }
    delete payload.subscription_grace_until;
    return payload;
  };

  const onSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    setFormError(null);
    const payload = buildSubmitPayload(form);
    if (editing) {
      updateMutation.mutate({ id: getEntityId(editing), payload });
    } else {
      createMutation.mutate(payload);
    }
  };

  const onEdit = (row: School) => {
    setFormError(null);
    setEditing(row);
    const matchedPlan = row.subscription_plan_id
      ? plansData.find((p) => p.id === row.subscription_plan_id)
      : plansData.find((p) => p.name === row.subscription_plan);
    setForm({
      name: row.name,
      code: row.code,
      address: row.address ?? "",
      npsn: row.npsn ?? "",
      nsm: row.nsm ?? "",
      unit_type: row.unit_type ?? "",
      jenjang: normalizeJenjang(row.jenjang) ?? inferJenjangFromUnitType(row.unit_type),
      phone: row.phone ?? "",
      province: row.province ?? "",
      postal_code: row.postal_code ?? "",
      foundation: row.foundation ?? "",
      report_place: row.report_place ?? "",
      report_date: row.report_date ?? "",
      principal_name: row.principal_name ?? "",
      principal_nip: row.principal_nip ?? "",
      principal_user_id: row.principal_user_id ?? null,
      headmaster_sign: row.headmaster_sign ?? "",
      school_stamp: row.school_stamp ?? "",
      desa: row.desa ?? "",
      kecamatan: row.kecamatan ?? "",
      kabupaten: row.kabupaten ?? "",
      logo: row.logo ?? "",
      report_watermark_enabled: Boolean(row.report_watermark_enabled),
      cover_html: row.cover_html ?? "",
      subscription_status: row.subscription_status ?? "active",
      subscription_expires_at: toDateInputValue(row.subscription_expires_at),
      subscription_plan: row.subscription_plan ?? matchedPlan?.name ?? "",
      subscription_plan_id: row.subscription_plan_id ?? matchedPlan?.id ?? "",
    });
    setOpenModal(true);
  };

  const openCreateModal = () => {
    setFormError(null);
    setEditing(null);
    const defaultPlan = pickDefaultActivePlan(activePlans);
    setForm({
      ...emptyForm,
      subscription_plan_id: defaultPlan?.id ?? "",
      subscription_plan: defaultPlan?.name ?? "",
    });
    setOpenModal(true);
  };

  return (
    <>
      <div className="mb-4 flex flex-wrap items-center justify-between gap-2">
        <h1 className="text-2xl font-semibold">Sekolah (Super Admin)</h1>
        <div className="flex flex-wrap items-center gap-2">
          <button
            type="button"
            onClick={() => setOpenPlansModal(true)}
            className="inline-flex min-h-10 items-center gap-2 rounded-xl border border-emerald-300 bg-emerald-50 px-3.5 py-2 text-sm font-medium text-emerald-800 transition duration-150 hover:bg-emerald-100"
          >
            <Layers className="size-4" /> Kelola Paket & Harga
          </button>
          <button
            type="button"
            onClick={openCreateModal}
            className="inline-flex min-h-10 items-center gap-2 rounded-xl bg-indigo-600 px-3.5 py-2 text-sm font-medium text-white transition duration-150 hover:bg-indigo-700"
          >
            <Plus className="size-4" /> Tambah Sekolah
          </button>
        </div>
      </div>

      {isLoading && <p>Memuat...</p>}
      {isError && <p className="text-red-600">Gagal ambil data schools.</p>}

      {!!data && (
        <DataTable
          rows={data.data}
          total={data.meta.total}
          offset={offset}
          limit={limit}
          onOffsetChange={setOffset}
          onLimitChange={(next) => {
            setLimit(next);
            setOffset(0);
          }}
          rowKey={(row) => getEntityId(row)}
          columns={[
            {
              key: "no",
              header: "No",
              render: (_row, idx) => <span className="text-sm font-medium text-slate-700">{offset + idx + 1}</span>,
            },
            {
              key: "school",
              header: "Sekolah",
              render: (s) => (
                <>
                  <div className="font-medium text-slate-900">{s.name}</div>
                  <div className="text-xs text-slate-500">{s.address || "Alamat belum diisi"}</div>
                </>
              ),
            },
            {
              key: "jenjang",
              header: "Jenjang",
              render: (s) => {
                const j = normalizeJenjang(s.jenjang) ?? inferJenjangFromUnitType(s.unit_type);
                return j ? (
                  <span className="inline-flex items-center rounded-md border border-indigo-200 bg-indigo-50 px-2 py-0.5 text-xs font-bold text-indigo-800">
                    {j}
                  </span>
                ) : (
                  <span className="text-xs text-slate-400">{s.unit_type || "-"}</span>
                );
              },
            },
            {
              key: "code",
              header: "Kode",
              render: (s) => <span className="text-sm text-slate-700">{s.code}</span>,
            },
            {
              key: "npsn",
              header: "NPSN",
              render: (s) => <span className="rounded-md bg-slate-100 px-2 py-1 text-xs font-medium text-slate-700">{s.npsn ?? "-"}</span>,
            },
            {
              key: "principal",
              header: "Kepala Sekolah",
              render: (s) => <span className="text-sm text-slate-700">{s.principal_name ?? "-"}</span>,
            },
            {
              key: "subscription",
              header: "Langganan",
              render: (s) => {
                const effStatus = getEffectiveSubscriptionStatus(
                  s.subscription_status,
                  s.subscription_expires_at,
                  s.subscription_grace_until
                );
                const badge = SUBSCRIPTION_BADGE[effStatus];
                const expiryText = formatSubscriptionDate(s.subscription_expires_at);
                const graceIso = computeEffectiveGraceUntilIso(
                  s.subscription_expires_at,
                  s.subscription_grace_until
                );
                const graceText = formatSubscriptionDate(graceIso);
                return (
                  <div className="flex flex-col items-start gap-1">
                    <span className={`inline-flex items-center rounded-full px-2.5 py-0.5 text-[11px] font-semibold ${badge.className}`}>
                      {badge.label}
                    </span>
                    <span className="text-xs text-slate-500 whitespace-nowrap">
                      {expiryText !== "-" ? `s.d. ${expiryText}` : "Belum diatur"}
                    </span>
                    {effStatus === "grace" && graceText !== "-" && (
                      <span className="text-[11px] font-medium text-amber-700 whitespace-nowrap">
                        Tenggang s/d {graceText}
                      </span>
                    )}
                  </div>
                );
              },
            },
            {
              key: "action",
              header: "Aksi",
              className: "text-right",
              render: (s) => {
                const rowId = getEntityId(s);
                const isDownloading = downloadingInvoiceId === rowId;
                return (
                  <div className="flex flex-wrap justify-end gap-1.5">
                    <button
                      type="button"
                      onClick={() => openRenewModal(s)}
                      className="inline-flex items-center gap-1 rounded-lg border border-emerald-300 bg-emerald-50 px-2.5 py-1.5 text-xs font-semibold text-emerald-700 transition duration-150 hover:bg-emerald-100"
                    >
                      <CalendarPlus className="size-3" /> +1 Tahun
                    </button>
                    <button
                      type="button"
                      onClick={() => setInvoiceSchool(s)}
                      className="inline-flex items-center gap-1 rounded-lg border border-amber-300 bg-amber-50 px-2.5 py-1.5 text-xs font-medium text-amber-800 transition duration-150 hover:bg-amber-100"
                    >
                      <FileText className="size-3" /> Invoice
                    </button>
                    <button
                      type="button"
                      disabled={isDownloading}
                      onClick={() => onDownloadInvoice(s)}
                      className="inline-flex items-center gap-1 rounded-lg border border-sky-300 bg-sky-50 px-2.5 py-1.5 text-xs font-medium text-sky-700 transition duration-150 hover:bg-sky-100 disabled:opacity-60"
                    >
                      <Receipt className="size-3" /> {isDownloading ? "Unduh..." : "Kwitansi"}
                    </button>
                    <button
                      type="button"
                      onClick={() => setDetailSchool(s)}
                      className="inline-flex items-center gap-1 rounded-lg border border-indigo-300 bg-indigo-50 px-2.5 py-1.5 text-xs font-medium text-indigo-700 transition hover:bg-indigo-100"
                    >
                      <Eye className="size-3" /> Detail
                    </button>
                    <button
                      type="button"
                      onClick={() => onEdit(s)}
                      className="inline-flex items-center gap-1 rounded-lg border border-slate-300 px-2.5 py-1.5 text-xs font-medium text-slate-700 transition hover:bg-slate-100"
                    >
                      <Pencil className="size-3" /> Edit
                    </button>
                    <button
                      type="button"
                      onClick={() => setDeleteTarget(s)}
                      className="inline-flex items-center gap-1 rounded-lg border border-rose-300 bg-rose-50 px-2.5 py-1.5 text-xs font-medium text-rose-700 transition hover:bg-rose-100"
                    >
                      <Trash2 className="size-3" /> Hapus
                    </button>
                  </div>
                );
              },
            },
          ]}
        />
      )}

      <Modal open={openModal} title={editing ? "Ubah Sekolah" : "Tambah Sekolah"} onClose={() => setOpenModal(false)}>
        <form onSubmit={onSubmit} className="grid grid-cols-1 gap-3 lg:grid-cols-2">
          <Field label="Nama Sekolah" required icon={School}>
            <input className="rounded-xl border border-slate-200 px-3 py-2.5 outline-none focus:border-indigo-500 focus:ring-2 focus:ring-indigo-100" placeholder="Nama Sekolah" value={form.name} onChange={(e) => setForm((p) => ({ ...p, name: e.target.value }))} required />
          </Field>
          <Field label="Kode" required icon={BookText}>
            <input className="rounded-xl border border-slate-200 px-3 py-2.5 outline-none focus:border-indigo-500 focus:ring-2 focus:ring-indigo-100" placeholder="Kode" value={form.code} onChange={(e) => setForm((p) => ({ ...p, code: e.target.value }))} required />
          </Field>
          <Field label="Alamat" icon={MapPin}>
            <input className="rounded-xl border border-slate-200 px-3 py-2.5 outline-none focus:border-indigo-500 focus:ring-2 focus:ring-indigo-100" placeholder="Alamat" value={form.address ?? ""} onChange={(e) => setForm((p) => ({ ...p, address: e.target.value }))} />
          </Field>
          <Field label="NPSN" icon={Hash}>
            <input className="rounded-xl border border-slate-200 px-3 py-2.5 outline-none focus:border-indigo-500 focus:ring-2 focus:ring-indigo-100" placeholder="NPSN" value={form.npsn ?? ""} onChange={(e) => setForm((p) => ({ ...p, npsn: e.target.value }))} />
          </Field>
          <Field label="NSM" icon={Hash}>
            <input className="rounded-xl border border-slate-200 px-3 py-2.5 outline-none focus:border-indigo-500 focus:ring-2 focus:ring-indigo-100" placeholder="NSM" value={form.nsm ?? ""} onChange={(e) => setForm((p) => ({ ...p, nsm: e.target.value }))} />
          </Field>
          <Field label="Jenjang (SD / SMP / SMA)" icon={School}>
            <div className="space-y-1.5">
              <select
                className="w-full rounded-xl border border-slate-200 bg-white px-3 py-2.5 outline-none focus:border-indigo-500 focus:ring-2 focus:ring-indigo-100"
                value={form.jenjang ?? ""}
                onChange={(e) => {
                  const nextJenjang = normalizeJenjang(e.target.value);
                  setForm((p) => ({
                    ...p,
                    jenjang: nextJenjang,
                    unit_type: nextJenjang && !p.unit_type ? nextJenjang : p.unit_type,
                  }));
                }}
              >
                <option value="">— Pilih Jenjang —</option>
                {JENJANG_OPTIONS.map((opt) => (
                  <option key={opt.value} value={opt.value}>
                    {opt.label}
                  </option>
                ))}
              </select>
              {form.jenjang && (
                <div className="text-xs font-medium text-indigo-700">
                  {getJenjangSummary(form.jenjang)}
                </div>
              )}
            </div>
          </Field>
          <Field label="Jenis Satuan" icon={School}>
            <input className="rounded-xl border border-slate-200 px-3 py-2.5 outline-none focus:border-indigo-500 focus:ring-2 focus:ring-indigo-100" placeholder="SD / MI / SMP / MTs / SMA / MA" value={form.unit_type ?? ""} onChange={(e) => setForm((p) => ({ ...p, unit_type: e.target.value }))} />
          </Field>
          <Field label="Telepon" icon={Hash}>
            <input className="rounded-xl border border-slate-200 px-3 py-2.5 outline-none focus:border-indigo-500 focus:ring-2 focus:ring-indigo-100" placeholder="Telepon" value={form.phone ?? ""} onChange={(e) => setForm((p) => ({ ...p, phone: e.target.value }))} />
          </Field>
          {editing ? (
            <div className="lg:col-span-2 rounded-xl border border-slate-200 bg-slate-50/60 p-4 space-y-3">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <span className="inline-flex items-center gap-1.5 text-sm font-medium text-slate-700">
                  <UserRound className="size-3.5 text-slate-500" />
                  <span>Kepala Sekolah</span>
                </span>
                {form.principal_user_id ? (
                  <span className="inline-flex items-center rounded-full bg-emerald-50 px-2.5 py-0.5 text-[11px] font-semibold text-emerald-700 ring-1 ring-emerald-200">
                    Tertaut ke akun guru
                  </span>
                ) : resolvedFormPrincipalName ? (
                  <span className="inline-flex items-center rounded-full bg-amber-50 px-2.5 py-0.5 text-[11px] font-semibold text-amber-800 ring-1 ring-amber-200">
                    Belum tertaut ke akun guru
                  </span>
                ) : null}
              </div>

              {schoolTeachersQuery.isLoading ? (
                <div className="flex items-center gap-2 text-sm text-slate-600 py-1">
                  <Loader2 className="size-4 animate-spin text-indigo-600" />
                  <span>Memuat daftar guru sekolah...</span>
                </div>
              ) : schoolTeachersQuery.isError ? (
                <div className="space-y-2.5">
                  <div className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-rose-200 bg-rose-50 px-3 py-2 text-xs text-rose-700">
                    <span>Gagal memuat daftar guru sekolah.</span>
                    <button
                      type="button"
                      onClick={() => void schoolTeachersQuery.refetch()}
                      className="inline-flex items-center gap-1 rounded-md bg-white px-2.5 py-1 font-semibold text-rose-700 ring-1 ring-rose-200 hover:bg-rose-100"
                    >
                      <RefreshCw className="size-3" /> Coba Lagi
                    </button>
                  </div>
                  <div className="grid grid-cols-1 gap-2 sm:grid-cols-2 rounded-lg border border-slate-200 bg-white p-3 text-xs">
                    <div>
                      <div className="font-semibold uppercase tracking-wide text-slate-400">Nama Kepala Sekolah</div>
                      <div className="mt-0.5 text-sm font-semibold text-slate-800">{resolvedFormPrincipalName || "-"}</div>
                    </div>
                    <div>
                      <div className="font-semibold uppercase tracking-wide text-slate-400">NIP Kepala Sekolah</div>
                      <div className="mt-0.5 text-sm text-slate-700">{resolvedFormPrincipalNip || "-"}</div>
                    </div>
                  </div>
                </div>
              ) : schoolTeachers.length === 0 ? (
                <div className="space-y-3">
                  <div className="flex items-start gap-2 rounded-lg border border-amber-200 bg-amber-50 px-3 py-2 text-xs text-amber-900">
                    <Info className="mt-0.5 size-3.5 shrink-0 text-amber-700" />
                    <span>
                      Sekolah ini belum memiliki akun guru. Isi nama &amp; NIP secara manual atau tambahkan akun guru terlebih dahulu.
                    </span>
                  </div>
                  <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                    <Field label="Nama Kepala Sekolah" icon={UserRound}>
                      <input
                        className="rounded-xl border border-slate-200 bg-white px-3 py-2.5 outline-none focus:border-indigo-500 focus:ring-2 focus:ring-indigo-100"
                        placeholder="Nama Kepala Sekolah"
                        value={form.principal_name ?? ""}
                        onChange={(e) => setForm((p) => ({ ...p, principal_name: e.target.value, principal_user_id: null }))}
                      />
                    </Field>
                    <Field label="NIP Kepala Sekolah" icon={Signature}>
                      <input
                        className="rounded-xl border border-slate-200 bg-white px-3 py-2.5 outline-none focus:border-indigo-500 focus:ring-2 focus:ring-indigo-100"
                        placeholder="NIP Kepala Sekolah"
                        value={form.principal_nip ?? ""}
                        onChange={(e) => setForm((p) => ({ ...p, principal_nip: e.target.value, principal_user_id: null }))}
                      />
                    </Field>
                  </div>
                </div>
              ) : (
                <div className="space-y-3">
                  <FilterableSelect
                    value={form.principal_user_id ?? ""}
                    onChange={(nextId) => {
                      const matched = schoolTeachers.find((t) => String(getEntityId(t)) === nextId);
                      setForm((p) => ({
                        ...p,
                        principal_user_id: nextId ? nextId : null,
                        principal_name: matched ? teacherDisplayName(matched) : "",
                        principal_nip: matched ? (matched.nip?.trim() ?? "") : "",
                      }));
                    }}
                    options={schoolTeacherOptions}
                    placeholder="— Pilih Kepala Sekolah dari Daftar Guru —"
                    filterPlaceholder="Cari nama guru atau NIP..."
                    minOptions={8}
                  />
                  <div className="grid grid-cols-1 gap-2 sm:grid-cols-2 rounded-lg border border-slate-200 bg-white p-3">
                    <div>
                      <div className="text-[11px] font-semibold uppercase tracking-wide text-slate-400">Nama Kepala Sekolah</div>
                      <div className="mt-0.5 text-sm font-semibold text-slate-800">
                        {resolvedFormPrincipalName || <span className="font-normal text-slate-400">Belum dipilih</span>}
                      </div>
                    </div>
                    <div>
                      <div className="text-[11px] font-semibold uppercase tracking-wide text-slate-400">NIP Kepala Sekolah</div>
                      <div className="mt-0.5 text-sm text-slate-700">
                        {resolvedFormPrincipalNip || <span className="font-normal text-slate-400">Belum diisi</span>}
                      </div>
                    </div>
                    {form.principal_user_id && !resolvedFormPrincipalNip ? (
                      <div className="sm:col-span-2 text-xs text-slate-500">
                        NIP guru masih kosong. Lengkapi NIP pada halaman{" "}
                        <Link href="/teachers" className="font-semibold text-indigo-600 underline hover:text-indigo-700">
                          Data Guru
                        </Link>
                        .
                      </div>
                    ) : null}
                  </div>
                </div>
              )}
            </div>
          ) : (
            <>
              <Field label="Nama Kepala Sekolah" icon={UserRound}>
                <input className="rounded-xl border border-slate-200 px-3 py-2.5 outline-none focus:border-indigo-500 focus:ring-2 focus:ring-indigo-100" placeholder="Nama Kepala Sekolah (opsional)" value={form.principal_name ?? ""} onChange={(e) => setForm((p) => ({ ...p, principal_name: e.target.value }))} />
              </Field>
              <Field label="NIP Kepala Sekolah" icon={Signature}>
                <input className="rounded-xl border border-slate-200 px-3 py-2.5 outline-none focus:border-indigo-500 focus:ring-2 focus:ring-indigo-100" placeholder="NIP Kepala Sekolah (opsional)" value={form.principal_nip ?? ""} onChange={(e) => setForm((p) => ({ ...p, principal_nip: e.target.value }))} />
              </Field>
            </>
          )}
          <div>
            <ImageUpload
              label="Tanda Tangan Kepala Sekolah"
              value={form.headmaster_sign ?? ""}
              onChange={(b64) => setForm((p) => ({ ...p, headmaster_sign: b64 }))}
            />
          </div>
          <div>
            <ImageUpload
              label="Stempel Sekolah"
              value={form.school_stamp ?? ""}
              onChange={(b64) => setForm((p) => ({ ...p, school_stamp: b64 }))}
            />
          </div>
          <Field label="Desa / Kelurahan" icon={MapPinned}>
            <input className="rounded-xl border border-slate-200 px-3 py-2.5 outline-none focus:border-indigo-500 focus:ring-2 focus:ring-indigo-100" placeholder="Desa / Kelurahan" value={form.desa ?? ""} onChange={(e) => setForm((p) => ({ ...p, desa: e.target.value }))} />
          </Field>
          <Field label="Kecamatan" icon={MapPinned}>
            <input className="rounded-xl border border-slate-200 px-3 py-2.5 outline-none focus:border-indigo-500 focus:ring-2 focus:ring-indigo-100" placeholder="Kecamatan" value={form.kecamatan ?? ""} onChange={(e) => setForm((p) => ({ ...p, kecamatan: e.target.value }))} />
          </Field>
          <Field label="Kabupaten" icon={MapPinned}>
            <input className="rounded-xl border border-slate-200 px-3 py-2.5 outline-none focus:border-indigo-500 focus:ring-2 focus:ring-indigo-100" placeholder="Kabupaten" value={form.kabupaten ?? ""} onChange={(e) => setForm((p) => ({ ...p, kabupaten: e.target.value }))} />
          </Field>
          <Field label="Provinsi" icon={MapPinned}>
            <input className="rounded-xl border border-slate-200 px-3 py-2.5 outline-none focus:border-indigo-500 focus:ring-2 focus:ring-indigo-100" placeholder="Provinsi" value={form.province ?? ""} onChange={(e) => setForm((p) => ({ ...p, province: e.target.value }))} />
          </Field>
          <Field label="Kode Pos" icon={Hash}>
            <input className="rounded-xl border border-slate-200 px-3 py-2.5 outline-none focus:border-indigo-500 focus:ring-2 focus:ring-indigo-100" placeholder="Kode Pos" value={form.postal_code ?? ""} onChange={(e) => setForm((p) => ({ ...p, postal_code: e.target.value }))} />
          </Field>
          <Field label="Yayasan" icon={School}>
            <input className="rounded-xl border border-slate-200 px-3 py-2.5 outline-none focus:border-indigo-500 focus:ring-2 focus:ring-indigo-100" placeholder="Nama Yayasan" value={form.foundation ?? ""} onChange={(e) => setForm((p) => ({ ...p, foundation: e.target.value }))} />
          </Field>
          <Field label="Tempat Tanda Tangan Rapor" icon={MapPin}>
            <input className="rounded-xl border border-slate-200 px-3 py-2.5 outline-none focus:border-indigo-500 focus:ring-2 focus:ring-indigo-100" placeholder="Tempat tanda tangan" value={form.report_place ?? ""} onChange={(e) => setForm((p) => ({ ...p, report_place: e.target.value }))} />
          </Field>
          <Field label="Tanggal Pembagian Rapor" icon={Hash}>
            <input type="date" className="rounded-xl border border-slate-200 px-3 py-2.5 outline-none focus:border-indigo-500 focus:ring-2 focus:ring-indigo-100" value={form.report_date ?? ""} onChange={(e) => setForm((p) => ({ ...p, report_date: e.target.value }))} />
          </Field>
          <Field label="Status Langganan" icon={ShieldCheck}>
            <select
              className="rounded-xl border border-slate-200 bg-white px-3 py-2.5 outline-none focus:border-indigo-500 focus:ring-2 focus:ring-indigo-100"
              value={form.subscription_status ?? "active"}
              onChange={(e) => setForm((p) => ({ ...p, subscription_status: e.target.value as SubscriptionStatus }))}
            >
              <option value="active">Aktif (active)</option>
              <option value="trial">Uji Coba (trial)</option>
              <option value="grace">Masa Tenggang (grace)</option>
              <option value="expired">Kedaluwarsa (expired)</option>
            </select>
          </Field>
          <Field label="Masa Aktif Langganan s.d." icon={CalendarDays}>
            <input
              type="date"
              className="rounded-xl border border-slate-200 px-3 py-2.5 outline-none focus:border-indigo-500 focus:ring-2 focus:ring-indigo-100"
              value={form.subscription_expires_at ?? ""}
              onChange={(e) => setForm((p) => ({ ...p, subscription_expires_at: e.target.value }))}
            />
          </Field>
          <div className="lg:col-span-2">
            <Field label="Paket Langganan" icon={CreditCard}>
              <select
                className="rounded-xl border border-slate-200 bg-white px-3 py-2.5 outline-none focus:border-indigo-500 focus:ring-2 focus:ring-indigo-100"
                value={form.subscription_plan_id ?? ""}
                onChange={(e) => {
                  const nextId = e.target.value;
                  const matched = plansData.find((p) => p.id === nextId);
                  setForm((p) => ({
                    ...p,
                    subscription_plan_id: nextId,
                    subscription_plan: matched ? matched.name : p.subscription_plan,
                  }));
                }}
              >
                <option value="">
                  {plansData.length > 0 ? "— Pilih Paket Langganan —" : "Memuat katalog paket..."}
                </option>
                {plansData.map((plan) => (
                  <option key={plan.id} value={plan.id}>
                    {plan.name} — {formatRupiah(plan.price_idr)} / {plan.duration_years} thn
                    {!plan.is_active ? " (Nonaktif)" : ""}
                  </option>
                ))}
              </select>
            </Field>
          </div>
          <div className="lg:col-span-2">
            <ImageUpload
              label="Logo Sekolah"
              value={form.logo ?? ""}
              onChange={(b64) => setForm((p) => ({ ...p, logo: b64 }))}
            />
          </div>
          <div className="lg:col-span-2 space-y-2">
            <div className="flex items-start justify-between gap-4 rounded-xl border border-slate-200 bg-slate-50/70 p-3.5">
              <div className="space-y-0.5">
                <label
                  htmlFor="school-modal-watermark-toggle"
                  className="block cursor-pointer text-sm font-medium text-slate-800"
                >
                  Tampilkan Watermark Logo di Sampul, Biodata &amp; Isi Rapor
                </label>
                <p id="school-modal-watermark-help" className="text-xs text-slate-500">
                  Menampilkan logo sekolah secara transparan di tengah halaman sampul, biodata, dan setiap halaman isi rapor (format PNG/JPEG/WebP untuk cetak PDF).
                </p>
              </div>
              <button
                id="school-modal-watermark-toggle"
                type="button"
                role="switch"
                aria-checked={Boolean(form.report_watermark_enabled)}
                aria-describedby="school-modal-watermark-help"
                onClick={() =>
                  setForm((p) => ({
                    ...p,
                    report_watermark_enabled: !p.report_watermark_enabled,
                  }))
                }
                className={`relative mt-0.5 inline-flex h-6 w-11 shrink-0 cursor-pointer items-center rounded-full border-2 border-transparent transition-colors duration-150 focus:outline-none focus:ring-2 focus:ring-emerald-500 focus:ring-offset-2 ${
                  form.report_watermark_enabled ? "bg-emerald-600" : "bg-slate-300"
                }`}
              >
                <span className="sr-only">Tampilkan Watermark Logo di Sampul, Biodata &amp; Isi Rapor</span>
                <span
                  aria-hidden="true"
                  className={`pointer-events-none inline-block size-5 transform rounded-full bg-white shadow-sm ring-0 transition duration-150 ${
                    form.report_watermark_enabled ? "translate-x-5" : "translate-x-0"
                  }`}
                />
              </button>
            </div>
            {!form.logo ? (
              <p className="text-xs text-amber-800">
                Unggah logo sekolah terlebih dahulu agar watermark tampil.
              </p>
            ) : form.logo.trim().toLowerCase().startsWith("data:image/svg") ? (
              <p className="text-xs text-amber-800">
                Logo SVG hanya tampil di preview HTML; gunakan PNG/JPEG/WebP untuk cetak PDF.
              </p>
            ) : null}
          </div>
          <div className="lg:col-span-2"><FieldError id="school-form-error" message={formError} onReload={() => window.location.reload()} /></div>
          <div className="modal-footer lg:col-span-2 flex justify-end gap-2 pt-1">
            <button type="button" onClick={() => setOpenModal(false)} className="min-h-11 rounded-xl border border-slate-200 px-4 py-2 text-sm font-medium text-slate-700 transition duration-150 hover:bg-slate-50">Batal</button>
            <button className="min-h-11 rounded-xl bg-indigo-600 px-4 py-2 text-sm font-medium text-white transition duration-150 hover:bg-indigo-700" type="submit">
              {editing ? "Simpan Perubahan" : "Buat Sekolah"}
            </button>
          </div>
        </form>
      </Modal>

      <Modal open={!!detailSchool} title="Detail Sekolah" onClose={() => setDetailSchool(null)}>
        {detailSchool && (
          <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
            <DetailItem label="Nama Sekolah" value={detailSchool.name} />
            <DetailItem label="Kode" value={detailSchool.code} />
            <DetailItem label="Alamat" value={detailSchool.address} />
            <DetailItem label="NPSN" value={detailSchool.npsn} />
            <DetailItem label="NSM" value={detailSchool.nsm} />
            <DetailItem label="Jenjang" value={detailSchool.jenjang ? getJenjangSummary(detailSchool.jenjang) : "-"} />
            <DetailItem label="Jenis Satuan" value={detailSchool.unit_type} />
            <DetailItem label="Telepon" value={detailSchool.phone} />
            <DetailItem label="Provinsi" value={detailSchool.province} />
            <DetailItem label="Kode Pos" value={detailSchool.postal_code} />
            <DetailItem label="Yayasan" value={detailSchool.foundation} />
            <DetailItem label="Tempat Tanda Tangan Rapor" value={detailSchool.report_place} />
            <DetailItem label="Tanggal Pembagian Rapor" value={detailSchool.report_date} />
            <DetailItem
              label="Status Langganan"
              value={
                SUBSCRIPTION_BADGE[
                  getEffectiveSubscriptionStatus(
                    detailSchool.subscription_status,
                    detailSchool.subscription_expires_at,
                    detailSchool.subscription_grace_until
                  )
                ].label
              }
            />
            <DetailItem label="Paket Langganan" value={detailSchool.subscription_plan || "Paket Tahunan"} />
            <DetailItem label="Masa Aktif Langganan s.d." value={formatSubscriptionDate(detailSchool.subscription_expires_at)} />
            <DetailItem
              label="Batas Masa Tenggang (30 Hari)"
              value={formatSubscriptionDate(
                computeEffectiveGraceUntilIso(
                  detailSchool.subscription_expires_at,
                  detailSchool.subscription_grace_until
                )
              )}
            />
            <div className="rounded-xl border border-slate-200 bg-slate-50 px-3 py-2.5">
              <div className="flex flex-wrap items-center justify-between gap-1.5">
                <span className="text-xs font-semibold uppercase tracking-wide text-slate-500">Nama Kepala Sekolah</span>
                <span
                  className={`inline-flex items-center rounded-full px-2 py-0.5 text-[10px] font-semibold ${
                    detailSchool.principal_user_id
                      ? "bg-emerald-50 text-emerald-700 ring-1 ring-emerald-200"
                      : "bg-slate-200/70 text-slate-600"
                  }`}
                >
                  {detailSchool.principal_user_id ? "Tertaut akun guru" : "Input manual / belum tertaut"}
                </span>
              </div>
              <div className="mt-1 text-sm text-slate-800 break-all">{detailSchool.principal_name || "-"}</div>
            </div>
            <DetailItem label="NIP Kepala Sekolah" value={detailSchool.principal_nip} />
            {detailSchool.headmaster_sign ? (
              <div className="rounded-xl border border-slate-200 bg-slate-50 px-3 py-2.5">
                <div className="text-xs font-semibold uppercase tracking-wide text-slate-500 mb-2">Tanda Tangan Kepala Sekolah</div>
                {/* eslint-disable-next-line @next/next/no-img-element */}
                <img src={detailSchool.headmaster_sign} alt="TTD" className="h-16 object-contain rounded" />
              </div>
            ) : <DetailItem label="Tanda Tangan Kepala Sekolah" value="-" />}
            {detailSchool.school_stamp ? (
              <div className="rounded-xl border border-slate-200 bg-slate-50 px-3 py-2.5">
                <div className="text-xs font-semibold uppercase tracking-wide text-slate-500 mb-2">Stempel Sekolah</div>
                {/* eslint-disable-next-line @next/next/no-img-element */}
                <img src={detailSchool.school_stamp} alt="Stempel" className="h-16 object-contain rounded" />
              </div>
            ) : <DetailItem label="Stempel Sekolah" value="-" />}
            <DetailItem label="Desa / Kelurahan" value={detailSchool.desa} />
            <DetailItem label="Kecamatan" value={detailSchool.kecamatan} />
            <DetailItem label="Kabupaten" value={detailSchool.kabupaten} />
            <DetailItem
              label="Watermark Isi Rapor"
              value={detailSchool.report_watermark_enabled ? "Aktif (Logo Sekolah)" : "Nonaktif"}
            />
            {detailSchool.logo ? (
              <div className="md:col-span-2 rounded-xl border border-slate-200 bg-slate-50 px-3 py-2.5">
                <div className="text-xs font-semibold uppercase tracking-wide text-slate-500 mb-2">Logo Sekolah</div>
                {/* eslint-disable-next-line @next/next/no-img-element */}
                <img src={detailSchool.logo} alt="Logo Sekolah" className="h-24 object-contain rounded" />
              </div>
            ) : (
              <DetailItem label="Logo Sekolah" value="-" />
            )}
          </div>
        )}
      </Modal>

      {/* ===== Konfirmasi Perpanjangan Langganan ===== */}
      <Modal
        open={!!renewTarget}
        title="Perpanjang Langganan Sekolah"
        onClose={() => {
          setRenewTarget(null);
          setRenewError(null);
        }}
      >
        {renewTarget && (() => {
          const parsedYears = Math.max(1, Number.parseInt(renewForm.years, 10) || 1);
          const computedDefaultAmount = selectedRenewPlan
            ? computePlanRenewalAmount(selectedRenewPlan, parsedYears)
            : 0;
          const parsedAmount = Number(renewForm.amount.replace(/[^\d]/g, ""));
          const effStatus = getEffectiveSubscriptionStatus(
            renewTarget.subscription_status,
            renewTarget.subscription_expires_at,
            renewTarget.subscription_grace_until
          );
          const graceIso = computeEffectiveGraceUntilIso(
            renewTarget.subscription_expires_at,
            renewTarget.subscription_grace_until
          );

          return (
            <form
              onSubmit={(e) => {
                e.preventDefault();
                setRenewError(null);
                renewMutation.mutate({ id: getEntityId(renewTarget), state: renewForm });
              }}
              className="space-y-4"
            >
              <div className="rounded-xl border border-emerald-200 bg-emerald-50/70 p-3.5 text-sm">
                <div className="font-semibold text-emerald-950">{renewTarget.name}</div>
                <div className="mt-1 flex flex-wrap items-center gap-2 text-xs text-emerald-800">
                  <span>
                    Status saat ini: <b>{SUBSCRIPTION_BADGE[effStatus].label}</b>
                  </span>
                  <span>•</span>
                  <span>
                    Berakhir: <b>{formatSubscriptionDate(renewTarget.subscription_expires_at)}</b>
                  </span>
                  {effStatus === "grace" && graceIso && (
                    <>
                      <span>•</span>
                      <span className="font-semibold text-amber-800">
                        Tenggang s/d {formatSubscriptionDate(graceIso)}
                      </span>
                    </>
                  )}
                </div>
                <p className="mt-1.5 text-xs text-emerald-700">
                  Masa aktif akan ditambah <b>+{parsedYears} tahun</b> dari tanggal berakhir (atau dari hari ini jika sudah melewati masa aktif) dan status otomatis menjadi <b>Aktif</b>.
                </p>
              </div>

              <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                <Field label="Paket Langganan" required icon={CreditCard}>
                  <select
                    required
                    className="rounded-xl border border-slate-200 bg-white px-3 py-2.5 outline-none focus:border-emerald-500 focus:ring-2 focus:ring-emerald-100"
                    value={renewForm.plan_id}
                    onChange={(e) => {
                      const nextPlanId = e.target.value;
                      const nextPlan = activePlans.find((p) => p.id === nextPlanId);
                      const nextYears = nextPlan && nextPlan.duration_years > 0 ? nextPlan.duration_years : 1;
                      setRenewForm((p) => ({
                        ...p,
                        plan_id: nextPlanId,
                        years: String(nextYears),
                        amount: nextPlan ? String(computePlanRenewalAmount(nextPlan, nextYears)) : "",
                        amount_overridden: false,
                      }));
                    }}
                  >
                    {activePlans.length === 0 ? (
                      <option value="">Tidak ada paket aktif</option>
                    ) : (
                      activePlans.map((plan) => (
                        <option key={plan.id} value={plan.id}>
                          {plan.name} — {formatRupiah(plan.price_idr)} / {plan.duration_years} thn
                        </option>
                      ))
                    )}
                  </select>
                </Field>

                <Field label="Jumlah Tahun / Siklus" required icon={CalendarDays}>
                  <input
                    type="number"
                    min={1}
                    max={10}
                    step={1}
                    required
                    className="rounded-xl border border-slate-200 px-3 py-2.5 outline-none focus:border-emerald-500 focus:ring-2 focus:ring-emerald-100"
                    value={renewForm.years}
                    onChange={(e) => {
                      const nextYearsRaw = e.target.value;
                      const nextYears = Number.parseInt(nextYearsRaw, 10);
                      setRenewForm((p) => ({
                        ...p,
                        years: nextYearsRaw,
                        amount:
                          !p.amount_overridden && selectedRenewPlan && Number.isInteger(nextYears) && nextYears >= 1
                            ? String(computePlanRenewalAmount(selectedRenewPlan, nextYears))
                            : p.amount,
                      }));
                    }}
                  />
                </Field>

                <div className="sm:col-span-2">
                  <Field label="Nominal Tagihan (Rp)" icon={Receipt}>
                    <input
                      type="number"
                      min={1}
                      step={10000}
                      className="rounded-xl border border-slate-200 px-3 py-2.5 outline-none focus:border-emerald-500 focus:ring-2 focus:ring-emerald-100"
                      placeholder={computedDefaultAmount > 0 ? String(computedDefaultAmount) : "Masukkan nominal"}
                      value={renewForm.amount}
                      onChange={(e) => {
                        const raw = e.target.value;
                        setRenewForm((p) => ({
                          ...p,
                          amount: raw,
                          amount_overridden: raw.trim() !== "",
                        }));
                      }}
                    />
                  </Field>
                  <div className="mt-1 flex flex-wrap items-center justify-between gap-2 text-xs">
                    <span className="font-semibold text-emerald-700">
                      {parsedAmount > 0
                        ? `Terbaca: ${formatRupiah(parsedAmount)}`
                        : computedDefaultAmount > 0
                          ? `Mengikuti harga paket: ${formatRupiah(computedDefaultAmount)}`
                          : "Nominal mengikuti katalog paket"}
                    </span>
                    {renewForm.amount_overridden && selectedRenewPlan && computedDefaultAmount > 0 && (
                      <button
                        type="button"
                        onClick={() =>
                          setRenewForm((p) => ({
                            ...p,
                            amount: String(computedDefaultAmount),
                            amount_overridden: false,
                          }))
                        }
                        className="inline-flex items-center gap-1 font-medium text-indigo-600 hover:text-indigo-700"
                      >
                        <RotateCcw className="size-3" />
                        Reset ke harga paket ({formatRupiah(computedDefaultAmount)})
                      </button>
                    )}
                  </div>
                </div>

                <Field label="Metode Pembayaran" icon={ShieldCheck}>
                  <select
                    className="rounded-xl border border-slate-200 bg-white px-3 py-2.5 outline-none focus:border-emerald-500 focus:ring-2 focus:ring-emerald-100"
                    value={renewForm.payment_method}
                    onChange={(e) => setRenewForm((p) => ({ ...p, payment_method: e.target.value }))}
                  >
                    <option value="">— Belum ditentukan (opsional) —</option>
                    {PAYMENT_METHOD_OPTIONS.map((opt) => (
                      <option key={opt} value={opt}>
                        {opt}
                      </option>
                    ))}
                  </select>
                </Field>

                <Field label="Catatan" icon={BookText}>
                  <input
                    className="rounded-xl border border-slate-200 px-3 py-2.5 outline-none focus:border-emerald-500 focus:ring-2 focus:ring-emerald-100"
                    placeholder="Contoh: Diskon yayasan / perpanjangan tahunan"
                    value={renewForm.notes}
                    onChange={(e) => setRenewForm((p) => ({ ...p, notes: e.target.value }))}
                  />
                </Field>
              </div>

              <label className="flex cursor-pointer items-start gap-3 rounded-xl border border-slate-200 bg-slate-50/80 p-3 text-sm">
                <input
                  type="checkbox"
                  checked={renewForm.mark_paid}
                  onChange={(e) => setRenewForm((p) => ({ ...p, mark_paid: e.target.checked }))}
                  className="mt-0.5 size-4 shrink-0 rounded border-slate-300 text-emerald-600 focus:ring-emerald-500"
                />
                <div className="space-y-0.5">
                  <div className="font-semibold text-slate-800">Tandai langsung lunas (Paid)</div>
                  <p className="text-xs leading-relaxed text-slate-600">
                    Jika tidak dicentang, invoice akan dibuat berstatus Belum Lunas (Unpaid) dan dapat ditandai lunas setelah pembayaran diterima.
                  </p>
                </div>
              </label>

              <FieldError id="renew-form-error" message={renewError} />

              <div className="modal-footer flex justify-end gap-2 pt-1">
                <button
                  type="button"
                  onClick={() => {
                    setRenewTarget(null);
                    setRenewError(null);
                  }}
                  className="min-h-11 rounded-xl border border-slate-200 px-4 py-2 text-sm font-medium text-slate-700 transition duration-150 hover:bg-slate-50"
                >
                  Batal
                </button>
                <button
                  type="submit"
                  disabled={renewMutation.isPending || activePlans.length === 0}
                  className="min-h-11 inline-flex items-center gap-1.5 rounded-xl bg-emerald-600 px-4 py-2 text-sm font-semibold text-white transition duration-150 hover:bg-emerald-700 disabled:opacity-60"
                >
                  <CalendarPlus className="size-4" />
                  {renewMutation.isPending ? "Memproses..." : `Konfirmasi +${parsedYears} Tahun`}
                </button>
              </div>
            </form>
          );
        })()}
      </Modal>

      {/* ===== Kelola Paket & Harga Langganan ===== */}
      <SubscriptionPlansModal
        open={openPlansModal}
        onClose={() => setOpenPlansModal(false)}
      />

      {/* ===== Riwayat Invoice Sekolah ===== */}
      <SchoolInvoicesModal
        open={!!invoiceSchool}
        school={
          invoiceSchool
            ? {
                id: getEntityId(invoiceSchool),
                name: invoiceSchool.name,
                code: invoiceSchool.code,
              }
            : null
        }
        onClose={() => setInvoiceSchool(null)}
        onOpenRenew={invoiceSchool ? () => openRenewModal(invoiceSchool) : undefined}
      />

      {/* ===== Konfirmasi Hapus Sekolah ===== */}
      <Modal open={!!deleteTarget} title="Konfirmasi Hapus Sekolah" onClose={() => setDeleteTarget(null)}>
        {deleteTarget && (
          <div className="space-y-4">
            <p className="text-sm text-slate-700">
              {`Apakah Anda yakin ingin menghapus sekolah "${deleteTarget.name}"?`}
            </p>
            <div className="flex justify-end gap-2">
              <button type="button" onClick={() => setDeleteTarget(null)} className="min-h-11 rounded-xl border border-slate-200 px-4 py-2 text-sm font-medium text-slate-700 transition duration-150 hover:bg-slate-50">
                Batal
              </button>
              <button
                type="button"
                onClick={() => deleteMutation.mutate(getEntityId(deleteTarget))}
                disabled={deleteMutation.isPending}
                className="min-h-11 rounded-xl bg-rose-600 px-4 py-2 text-sm font-semibold text-white transition duration-150 hover:bg-rose-700 disabled:opacity-60"
              >
                {deleteMutation.isPending ? "Menghapus..." : "Ya, Hapus"}
              </button>
            </div>
          </div>
        )}
      </Modal>
    </>
  );
}

function Field({
  label,
  required,
  icon: Icon,
  children,
}: {
  label: string;
  required?: boolean;
  icon: React.ComponentType<{ className?: string }>;
  children: React.ReactNode;
}) {
  return (
    <label className="grid gap-1.5 text-sm">
      <span className="inline-flex items-center gap-1.5 text-slate-700">
        <Icon className="size-3.5 text-slate-500" />
        <span className="font-medium">{label}</span>
        <span aria-hidden="true" className={`rounded-full px-2 py-0.5 text-[10px] font-semibold ${required ? "bg-rose-100 text-rose-700" : "bg-slate-100 text-slate-500"}`}>
          {required ? "Wajib" : "Opsional"}
        </span>
      </span>
      {children}
    </label>
  );
}

function ImageUpload({ label, value, onChange }: { label: string; value: string; onChange: (b64: string) => void }) {
  const inputRef = useRef<HTMLInputElement>(null);
  const [compressing, setCompressing] = useState(false);

  const handleFile = useCallback(async (file: File | undefined) => {
    if (!file) return;
    setCompressing(true);
    try {
      const compressed = await compressImageToDataUrl(file, {
        maxDimension: 800,
        maxBytes: 300 * 1024,
        preserveTransparency: true,
      });
      onChange(compressed);
    } finally {
      setCompressing(false);
    }
  }, [onChange]);

  const handleDrop = useCallback((e: React.DragEvent) => {
    e.preventDefault();
    void handleFile(e.dataTransfer.files?.[0]);
  }, [handleFile]);

  return (
    <div className="grid gap-1.5 text-sm">
      <span className="inline-flex items-center gap-1.5 text-slate-700">
        <ImageIcon className="size-3.5 text-slate-500" />
        <span className="font-medium">{label}</span>
        <span className="rounded-full px-2 py-0.5 text-[10px] font-semibold bg-slate-100 text-slate-500">Opsional</span>
      </span>

      <input
        ref={inputRef}
        type="file"
        accept="image/*"
        className="hidden"
        onChange={(e) => {
          const picked = e.target.files?.[0];
          e.target.value = "";
          void handleFile(picked);
        }}
      />

      {value ? (
        <div className="relative group w-full rounded-xl border-2 border-indigo-200 bg-indigo-50 p-3 flex items-center gap-4">
          {/* eslint-disable-next-line @next/next/no-img-element */}
          <img
            src={value}
            alt={label}
            className="h-20 w-20 object-contain rounded-lg border border-slate-200 bg-white p-1 shrink-0"
          />
          <div className="flex-1 min-w-0">
            <p className="text-sm font-semibold text-slate-700">{label} terpasang</p>
            <p className="text-xs text-slate-500 mt-0.5">Otomatis dikompresi (maks 800px) agar ringan</p>
            <button
              type="button"
              disabled={compressing}
              onClick={() => inputRef.current?.click()}
              className="mt-2 inline-flex items-center gap-1.5 rounded-lg bg-indigo-600 px-3 py-1.5 text-xs font-medium text-white hover:bg-indigo-700 transition disabled:opacity-60"
            >
              {compressing ? <Loader2 className="size-3 animate-spin" /> : <UploadCloud className="size-3" />}
              {compressing ? "Mengompresi..." : "Ganti Gambar"}
            </button>
          </div>
          <button
            type="button"
            title="Hapus"
            disabled={compressing}
            onClick={() => onChange("")}
            className="absolute top-2 right-2 rounded-full bg-white border border-slate-200 p-1 text-slate-500 hover:text-rose-600 hover:border-rose-300 transition shadow-sm disabled:opacity-50"
          >
            <X className="size-3.5" />
          </button>
        </div>
      ) : (
        <button
          type="button"
          disabled={compressing}
          onClick={() => inputRef.current?.click()}
          onDrop={handleDrop}
          onDragOver={(e) => e.preventDefault()}
          className="w-full rounded-xl border-2 border-dashed border-slate-300 bg-slate-50 hover:border-indigo-400 hover:bg-indigo-50 transition-colors p-4 flex flex-col items-center gap-2 text-slate-500 hover:text-indigo-600 group disabled:opacity-60"
        >
          {compressing ? (
            <Loader2 className="size-7 animate-spin text-indigo-600" />
          ) : (
            <UploadCloud className="size-7 group-hover:scale-110 transition-transform" />
          )}
          <span className="text-sm font-medium">
            {compressing ? "Mengompresi gambar..." : "Klik atau seret gambar ke sini"}
          </span>
          <span className="text-xs text-slate-400">PNG, JPG, WebP — otomatis dikompresi &lt; 300 KB</span>
        </button>
      )}
    </div>
  );
}

function DetailItem({ label, value }: { label: string; value?: string }) {
  return (
    <div className="rounded-xl border border-slate-200 bg-slate-50 px-3 py-2.5">
      <div className="text-xs font-semibold uppercase tracking-wide text-slate-500">{label}</div>
      <div className="mt-1 text-sm text-slate-800 break-all">{value || "-"}</div>
    </div>
  );
}
