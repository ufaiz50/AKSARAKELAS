"use client";

import { useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "@/lib/api/client";
import type { EntityId, ListResponse } from "@/types/api";
import { getEntityId } from "@/types/api";
import type { School } from "@/types/school";
import { auth, isAdminLike } from "@/lib/auth";
import { DataTable } from "@/components/ui/data-table";
import { FieldError, FormField, getErrorMessage } from "@/components/ui/form-field";
import { FilterableSelect } from "@/components/ui/filterable-select";
import { Modal } from "@/components/ui/modal";
import { useToast } from "@/components/ui/toast-provider";
import { Pencil, Plus, Trash2 } from "lucide-react";
import { useRoleGuard } from "@/hooks/use-role-guard";
import { useSchool } from "@/context/school-context";

type AcademicYear = { id?: EntityId; year: string; is_active?: boolean; school_id?: EntityId };
type Semester = { id?: EntityId; academic_year_id: EntityId; name: string; order_no: number; is_active?: boolean; school_id?: EntityId };

export default function AcademicsPage() {
  useRoleGuard(["super_admin", "admin"]);
  const queryClient = useQueryClient();
  const { showToast } = useToast();
  const [formError, setFormError] = useState<string | null>(null);
  const [tab, setTab] = useState<"years" | "semesters">("years");
  const [openModal, setOpenModal] = useState(false);
  const [editingId, setEditingId] = useState<EntityId | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<{ kind: "year" | "semester"; id: EntityId; label: string } | null>(null);

  const [yearForm, setYearForm] = useState({ year: "", is_active: false });
  const [semesterForm, setSemesterForm] = useState<{ academic_year_id: EntityId; name: string; order_no: number; is_active: boolean }>({ academic_year_id: "", name: "Ganjil", order_no: 1, is_active: false });

  const { selectedSchoolId: globalSchoolId } = useSchool();
  const selectedSchoolId = globalSchoolId ?? "";

  const role = useMemo(() => auth.getRole(), []);
  const username = useMemo(() => auth.getUsername(), []);
  const jwtSchoolId = useMemo(() => auth.getSchoolId(), []);
  const isSuperAdmin = role === "super_admin";

  const yearsQ = useQuery({ queryKey: ["academic-years", selectedSchoolId, username ?? ""], queryFn: async () => (await api.get<ListResponse<AcademicYear>>(`/academic-years?offset=0&limit=200${selectedSchoolId ? `&school_id=${selectedSchoolId}` : ""}`)).data });
  const semestersQ = useQuery({ queryKey: ["semesters", selectedSchoolId, username ?? ""], queryFn: async () => (await api.get<ListResponse<Semester>>(`/semesters?offset=0&limit=200${selectedSchoolId ? `&school_id=${selectedSchoolId}` : ""}`)).data });

  const schoolsQ = useQuery({
    queryKey: ["schools-lookup", role ?? "", jwtSchoolId ?? "", username ?? ""],
    enabled: isAdminLike(role),
    queryFn: async () => {
      const res = await api.get<ListResponse<School>>("/schools?offset=0&limit=200");
      return res.data;
    },
  });

  const withSchool = <T extends object>(payload: T): T & { school_id?: EntityId } => {
    if (isSuperAdmin && selectedSchoolId) {
      return { ...(payload as T), school_id: selectedSchoolId };
    }
    return payload as T & { school_id?: EntityId };
  };

  const createYear = useMutation({
    mutationFn: () => api.post("/academic-years", withSchool(yearForm)),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["academic-years"] });
      queryClient.invalidateQueries({ queryKey: ["academic-years-lookup"] });
      queryClient.invalidateQueries({ queryKey: ["academic-years-header"] });
      queryClient.invalidateQueries({ queryKey: ["dashboard"] });
      queryClient.invalidateQueries({ queryKey: ["reports"] });
      queryClient.invalidateQueries({ queryKey: ["reports-summary"] });
      setOpenModal(false);
      setFormError(null);
      showToast("Tahun ajaran berhasil dibuat", "success");
    },
    onError: (error: unknown) => {
      const message = getErrorMessage(error, "Gagal membuat tahun ajaran");
      setFormError(message);
      showToast(message, "error");
    },
  });
  const updateYear = useMutation({
    mutationFn: () => api.put(`/academic-years/${editingId}`, withSchool(yearForm)),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["academic-years"] });
      queryClient.invalidateQueries({ queryKey: ["academic-years-lookup"] });
      queryClient.invalidateQueries({ queryKey: ["academic-years-header"] });
      queryClient.invalidateQueries({ queryKey: ["dashboard"] });
      queryClient.invalidateQueries({ queryKey: ["reports"] });
      queryClient.invalidateQueries({ queryKey: ["reports-summary"] });
      setOpenModal(false);
      setEditingId(null);
      setFormError(null);
      showToast("Tahun ajaran berhasil diupdate", "success");
    },
    onError: (error: unknown) => {
      const message = getErrorMessage(error, "Gagal update tahun ajaran");
      setFormError(message);
      showToast(message, "error");
    },
  });
  const deleteYear = useMutation({
    mutationFn: (id: EntityId) => api.delete(`/academic-years/${id}`),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["academic-years"] });
      queryClient.invalidateQueries({ queryKey: ["academic-years-lookup"] });
      queryClient.invalidateQueries({ queryKey: ["academic-years-header"] });
      queryClient.invalidateQueries({ queryKey: ["dashboard"] });
      queryClient.invalidateQueries({ queryKey: ["reports"] });
      queryClient.invalidateQueries({ queryKey: ["reports-summary"] });
      showToast("Tahun ajaran berhasil dihapus", "success");
    },
    onError: (error: unknown) => showToast(getErrorMessage(error, "Gagal hapus tahun ajaran"), "error"),
  });
  const createSemester = useMutation({
    mutationFn: () => api.post("/semesters", withSchool(semesterForm)),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["semesters"] });
      queryClient.invalidateQueries({ queryKey: ["semesters-lookup"] });
      queryClient.invalidateQueries({ queryKey: ["dashboard"] });
      queryClient.invalidateQueries({ queryKey: ["reports"] });
      queryClient.invalidateQueries({ queryKey: ["reports-summary"] });
      setOpenModal(false);
      setFormError(null);
      showToast("Semester berhasil dibuat", "success");
    },
    onError: (error: unknown) => {
      const message = getErrorMessage(error, "Gagal membuat semester");
      setFormError(message);
      showToast(message, "error");
    },
  });
  const updateSemester = useMutation({
    mutationFn: () => api.put(`/semesters/${editingId}`, withSchool(semesterForm)),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["semesters"] });
      queryClient.invalidateQueries({ queryKey: ["semesters-lookup"] });
      queryClient.invalidateQueries({ queryKey: ["dashboard"] });
      queryClient.invalidateQueries({ queryKey: ["reports"] });
      queryClient.invalidateQueries({ queryKey: ["reports-summary"] });
      setOpenModal(false);
      setEditingId(null);
      setFormError(null);
      showToast("Semester berhasil diupdate", "success");
    },
    onError: (error: unknown) => {
      const message = getErrorMessage(error, "Gagal update semester");
      setFormError(message);
      showToast(message, "error");
    },
  });
  const deleteSemester = useMutation({
    mutationFn: (id: EntityId) => api.delete(`/semesters/${id}`),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["semesters"] });
      queryClient.invalidateQueries({ queryKey: ["semesters-lookup"] });
      queryClient.invalidateQueries({ queryKey: ["dashboard"] });
      queryClient.invalidateQueries({ queryKey: ["reports"] });
      queryClient.invalidateQueries({ queryKey: ["reports-summary"] });
      showToast("Semester berhasil dihapus", "success");
    },
    onError: (error: unknown) => showToast(getErrorMessage(error, "Gagal hapus semester"), "error"),
  });

  const openCreate = () => {
    setEditingId(null);
    setFormError(null);
    if (tab === "years") {
      setYearForm({ year: "", is_active: false });
    } else {
      const defaultYear = yearsQ.data?.data.find((y) => y.is_active) ?? yearsQ.data?.data[0];
      setSemesterForm({
        academic_year_id: defaultYear ? getEntityId(defaultYear) : "",
        name: "Ganjil",
        order_no: 1,
        is_active: false,
      });
    }
    setOpenModal(true);
  };

  const runDelete = () => {
    if (!deleteTarget) return;
    if (deleteTarget.kind === "year") deleteYear.mutate(deleteTarget.id);
    if (deleteTarget.kind === "semester") deleteSemester.mutate(deleteTarget.id);
    setDeleteTarget(null);
  };

  return (
    <div className="space-y-4">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div className="space-y-1">
          <h1 className="text-2xl font-semibold">Akademik</h1>
          {isSuperAdmin && (
            <FilterableSelect
              label="Sekolah"
              placeholder="Pilih sekolah"
              className="w-full sm:w-72"
              selectClassName="min-h-11 rounded-xl border border-slate-200 px-3 py-1.5 text-sm"
              value={selectedSchoolId}
              onChange={() => undefined}
              options={(schoolsQ.data?.data ?? []).map((s) => ({ value: getEntityId(s), label: s.name }))}
            />
          )}
        </div>
        <button onClick={openCreate} className="inline-flex items-center gap-2 rounded-xl bg-indigo-600 px-3 py-2 text-sm font-medium text-white hover:bg-indigo-700"><Plus className="size-4" /> Tambah Data</button>
      </div>

      <div className="flex flex-wrap gap-2">
        {[["years", "Tahun Ajaran"], ["semesters", "Semester"]].map(([k, label]) => (
          <button key={k} onClick={() => setTab(k as typeof tab)} className={`rounded-lg px-3 py-1.5 text-sm ${tab === k ? "bg-emerald-600 text-white" : "border border-slate-200 text-slate-700"}`}>{label}</button>
        ))}
      </div>

      {tab === "years" && !!yearsQ.data && (
        <DataTable rows={yearsQ.data.data} total={yearsQ.data.meta.total} offset={0} limit={200} onOffsetChange={() => { }} onLimitChange={() => { }} rowKey={(r) => getEntityId(r)} columns={[
          { key: "no", header: "No", render: (_r, i) => i + 1 },
          { key: "year", header: "Tahun", render: (r) => r.year },
          { key: "active", header: "Aktif", render: (r) => (r.is_active ? "Ya" : "Tidak") },
          { key: "aksi", header: "Aksi", className: "text-right", render: (r) => <div className="flex justify-end gap-2"><button onClick={() => { setEditingId(getEntityId(r)); setYearForm({ year: r.year, is_active: !!r.is_active }); setOpenModal(true); }} className="inline-flex min-h-11 items-center gap-1 rounded-lg border border-slate-300 px-2 py-1 text-xs"><Pencil className="size-3" /> Edit</button><button onClick={() => setDeleteTarget({ kind: "year", id: getEntityId(r), label: `Tahun Ajaran ${r.year}` })} className="inline-flex min-h-11 items-center gap-1 rounded-lg border border-rose-300 bg-rose-50 px-2 py-1 text-xs text-rose-700"><Trash2 className="size-3" /> Hapus</button></div> },
        ]} />
      )}

      {tab === "semesters" && !!semestersQ.data && (
        <DataTable rows={semestersQ.data.data} total={semestersQ.data.meta.total} offset={0} limit={200} onOffsetChange={() => { }} onLimitChange={() => { }} rowKey={(r) => getEntityId(r)} columns={[
          { key: "no", header: "No", render: (_r, i) => i + 1 },
          { key: "year", header: "Tahun Ajaran", render: (r) => yearsQ.data?.data.find((y) => getEntityId(y) === r.academic_year_id)?.year ?? "-" },
          { key: "semester", header: "Semester", render: (r) => r.order_no === 2 ? "Semester 2 (Genap)" : "Semester 1 (Ganjil)" },
          { key: "status", header: "Status", render: (r) => r.is_active ? <span className="inline-flex items-center rounded-full bg-emerald-50 px-2.5 py-0.5 text-xs font-semibold text-emerald-700 border border-emerald-200">Aktif</span> : <span className="inline-flex items-center rounded-full bg-slate-100 px-2.5 py-0.5 text-xs text-slate-600">Tidak Aktif</span> },
          { key: "aksi", header: "Aksi", className: "text-right", render: (r) => <div className="flex justify-end gap-2"><button onClick={() => { setEditingId(getEntityId(r)); setSemesterForm({ academic_year_id: r.academic_year_id, name: r.name, order_no: r.order_no, is_active: !!r.is_active }); setOpenModal(true); }} className="inline-flex min-h-11 items-center gap-1 rounded-lg border border-slate-300 px-2 py-1 text-xs"><Pencil className="size-3" /> Edit</button><button onClick={() => setDeleteTarget({ kind: "semester", id: getEntityId(r), label: `Semester ${r.name}` })} className="inline-flex min-h-11 items-center gap-1 rounded-lg border border-rose-300 bg-rose-50 px-2 py-1 text-xs text-rose-700"><Trash2 className="size-3" /> Hapus</button></div> },
        ]} />
      )}

      <Modal open={openModal} title={editingId ? "Ubah Data Akademik" : "Tambah Data Akademik"} onClose={() => setOpenModal(false)}>
        {tab === "years" && (
          <form onSubmit={(e) => { e.preventDefault(); if (editingId) updateYear.mutate(); else createYear.mutate(); }} className="grid gap-3">
            <FieldError id="academic-form-error" message={formError} onReload={() => window.location.reload()} />
            <FormField label="Tahun Ajaran" required>
              <input className="min-h-11 rounded-xl border border-slate-200 px-3 py-2.5" placeholder="Contoh: 2025/2026" value={yearForm.year} onChange={(e) => setYearForm((p) => ({ ...p, year: e.target.value }))} required />
            </FormField>
            <label className="inline-flex min-h-11 items-center gap-2 text-sm"><input type="checkbox" checked={yearForm.is_active} onChange={(e) => setYearForm((p) => ({ ...p, is_active: e.target.checked }))} /> Tahun aktif</label>
            <div className="modal-footer flex justify-end"><button className="min-h-11 rounded-xl bg-indigo-600 px-4 py-2 text-sm text-white transition duration-150 hover:bg-indigo-700">Simpan</button></div>
          </form>
        )}

        {tab === "semesters" && (
          <form onSubmit={(e) => { e.preventDefault(); if (editingId) updateSemester.mutate(); else createSemester.mutate(); }} className="grid gap-3">
            <FieldError id="academic-form-error" message={formError} onReload={() => window.location.reload()} />
            <FilterableSelect
              label="Tahun Ajaran"
              placeholder="Pilih tahun ajaran"
              value={semesterForm.academic_year_id || ""}
              onChange={(value) => setSemesterForm((p) => ({ ...p, academic_year_id: value }))}
              options={(yearsQ.data?.data ?? []).map((y) => ({ value: getEntityId(y), label: y.year }))}
              required
            />
            <FormField label="Pilihan Semester" required>
              <select
                className="min-h-11 w-full rounded-xl border border-slate-200 bg-white px-3 py-2.5 outline-none transition duration-150 focus:border-indigo-500 focus:ring-2 focus:ring-indigo-100"
                value={semesterForm.order_no === 2 ? "2" : "1"}
                onChange={(e) => {
                  const orderNo = Number(e.target.value);
                  setSemesterForm((p) => ({
                    ...p,
                    order_no: orderNo,
                    name: orderNo === 1 ? "Ganjil" : "Genap",
                  }));
                }}
                required
              >
                <option value="1">Semester 1 (Ganjil)</option>
                <option value="2">Semester 2 (Genap)</option>
              </select>
            </FormField>
            <label className="inline-flex min-h-11 items-center gap-2 text-sm"><input type="checkbox" checked={semesterForm.is_active} onChange={(e) => setSemesterForm((p) => ({ ...p, is_active: e.target.checked }))} /> Semester aktif</label>
            <div className="modal-footer flex justify-end"><button className="min-h-11 rounded-xl bg-indigo-600 px-4 py-2 text-sm text-white transition duration-150 hover:bg-indigo-700">Simpan</button></div>
          </form>
        )}
      </Modal>

      <Modal open={!!deleteTarget} title="Konfirmasi Hapus" onClose={() => setDeleteTarget(null)}>
        {deleteTarget && (
          <div className="space-y-4">
            <p className="text-sm text-slate-700">Yakin ingin menghapus <span className="font-semibold">{deleteTarget.label}</span>? Aksi ini tidak bisa dibatalkan.</p>
            <div className="flex justify-end gap-2">
              <button onClick={() => setDeleteTarget(null)} className="rounded-xl border border-slate-200 px-4 py-2 text-sm">Batal</button>
              <button onClick={runDelete} className="rounded-xl bg-rose-600 px-4 py-2 text-sm text-white">Hapus</button>
            </div>
          </div>
        )}
      </Modal>
    </div>
  );
}
