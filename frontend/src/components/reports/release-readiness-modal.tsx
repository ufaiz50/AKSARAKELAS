"use client";

import { useEffect, useMemo, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import {
  AlertTriangle,
  Building2,
  CheckCircle2,
  ChevronDown,
  FileCheck2,
  Lock,
  RefreshCw,
  ShieldAlert,
  ShieldCheck,
  Users,
  XCircle,
} from "lucide-react";
import { api } from "@/lib/api/client";
import { auth, isSchoolOversightRole, normalizeRole } from "@/lib/auth";
import { useSchool } from "@/context/school-context";
import { Modal } from "@/components/ui/modal";
import { getErrorMessage } from "@/components/ui/form-field";
import type { ReleaseReadinessEnvelope, ReleaseReadinessResponse } from "@/types/jobs";

export interface ReadinessClassOption {
  id: string;
  name: string;
}

interface ReleaseReadinessModalProps {
  open: boolean;
  onClose: () => void;
  academicYear: string;
  semester: number;
  classes: readonly ReadinessClassOption[];
  initialClassId?: string;
}

type GateKey = "profile" | "coverage" | "integrity" | "security";

const PROFILE_FIELD_LABELS: Readonly<Record<string, string>> = {
  name: "Nama Sekolah",
  npsn: "NPSN",
  nsm: "NSM",
  unit_type: "Jenjang / Jenis Satuan",
  phone: "Telepon Sekolah",
  province: "Provinsi",
  postal_code: "Kode Pos",
  foundation: "Yayasan / Penyelenggara",
  report_place: "Tempat Penerbitan Rapor",
  report_date: "Tanggal Penerbitan Rapor",
  address: "Alamat Sekolah",
  principal_name: "Nama Kepala Sekolah",
};

function formatEvaluatedTime(iso?: string): string {
  if (!iso) return "-";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return "-";
  return new Intl.DateTimeFormat("id-ID", {
    day: "2-digit",
    month: "short",
    year: "numeric",
    hour: "2-digit",
    minute: "2-digit",
    second: "2-digit",
  }).format(d);
}

export function ReleaseReadinessModal({
  open,
  onClose,
  academicYear,
  semester,
  classes,
  initialClassId = "",
}: ReleaseReadinessModalProps) {
  const { selectedSchoolId } = useSchool();
  const claims = auth.getClaims();
  const role = normalizeRole(claims?.role);
  const isSuperAdmin = role === "super_admin";
  const isOversight = isSchoolOversightRole(role);
  const canEvaluateReadiness = isOversight || role === "wali_kelas";

  const [scopeClassId, setScopeClassId] = useState<string>(initialClassId);
  const [expandedGates, setExpandedGates] = useState<Record<GateKey, boolean>>({
    profile: true,
    coverage: true,
    integrity: true,
    security: true,
  });

  useEffect(() => {
    if (open) {
      setScopeClassId(initialClassId);
    }
  }, [open, initialClassId]);

  const effectiveClassId = useMemo(() => {
    if (isOversight) {
      return scopeClassId;
    }
    // Wali kelas: scope to selected homeroom class if chosen, otherwise backend auto-scopes to all homeroom classes
    if (scopeClassId && classes.some((c) => c.id === scopeClassId)) {
      return scopeClassId;
    }
    return classes.length === 1 ? classes[0].id : "";
  }, [isOversight, scopeClassId, classes]);

  const readinessQuery = useQuery({
    queryKey: [
      "reports-release-readiness",
      selectedSchoolId ?? "",
      role ?? "",
      claims?.username ?? "",
      academicYear,
      semester,
      effectiveClassId,
    ],
    enabled: open && canEvaluateReadiness && Boolean(academicYear && semester),
    retry: false,
    queryFn: async () => {
      const res = await api.get<ReleaseReadinessEnvelope>("/reports/release-readiness", {
        params: {
          academic_year: academicYear,
          semester,
          ...(effectiveClassId ? { class_id: effectiveClassId } : {}),
          ...(isSuperAdmin && selectedSchoolId ? { school_id: selectedSchoolId } : {}),
        },
      });
      return res.data.data;
    },
  });

  const data: ReleaseReadinessResponse | undefined = readinessQuery.data;

  // Automatically expand failed gates and keep passed gates collapsible on fresh evaluation
  useEffect(() => {
    if (!data) return;
    setExpandedGates({
      profile: !data.gates.profile.passed,
      coverage: !data.gates.coverage.passed || data.gates.coverage.incomplete_classes.length > 0,
      integrity: !data.gates.integrity.passed,
      security: !data.gates.security.passed,
    });
  }, [data]);

  const passedGateCount = useMemo(() => {
    if (!data) return 0;
    return [
      data.gates.profile.passed,
      data.gates.coverage.passed,
      data.gates.integrity.passed,
      data.gates.security.passed,
    ].filter(Boolean).length;
  }, [data]);

  const toggleGate = (key: GateKey) => {
    setExpandedGates((prev) => ({ ...prev, [key]: !prev[key] }));
  };

  if (!canEvaluateReadiness) return null;

  const coveragePct =
    data && data.gates.coverage.total_students > 0
      ? Math.round((data.gates.coverage.ready_students / data.gates.coverage.total_students) * 100)
      : 0;

  return (
    <Modal
      open={open}
      title="Checklist Kesiapan Rilis Rapor (4 Gate)"
      onClose={onClose}
    >
      <div className="space-y-4">
        {/* Top Scope & Controls Strip */}
        <div className="flex flex-col gap-3 rounded-xl border border-[#E7DFD3] bg-[#FAF7F2] px-4 py-3 sm:flex-row sm:items-center sm:justify-between">
          <div className="space-y-0.5 text-xs text-[#57534E]">
            <div>
              Tahun Ajaran{" "}
              <strong className="font-mono text-[#1C1917] tabular-nums">{academicYear}</strong> ·{" "}
              <strong className="text-[#1C1917]">
                Semester {semester} ({semester === 1 ? "Ganjil" : "Genap"})
              </strong>
            </div>
            {data?.evaluated_at && (
              <div className="text-[11px] text-[#57534E] tabular-nums">
                Terakhir diperiksa: {formatEvaluatedTime(data.evaluated_at)}
              </div>
            )}
          </div>

          <div className="flex flex-wrap items-center gap-2">
            {(isOversight || classes.length > 1) && (
              <select
                aria-label="Cakupan kelas kesiapan rilis"
                value={effectiveClassId}
                onChange={(e) => setScopeClassId(e.target.value)}
                className="min-h-9 rounded-xl border border-[#E7DFD3] bg-white px-3 py-1.5 text-xs font-semibold text-[#1C1917] outline-none transition focus:border-[#C2410C]"
              >
                <option value="">
                  {isOversight ? "Seluruh Sekolah" : "Semua Kelas Binaan"}
                </option>
                {classes.map((cls) => (
                  <option key={cls.id} value={cls.id}>
                    {cls.name}
                  </option>
                ))}
              </select>
            )}

            <button
              type="button"
              disabled={readinessQuery.isFetching}
              onClick={() => {
                void readinessQuery.refetch();
              }}
              className="inline-flex min-h-9 items-center gap-1.5 rounded-xl bg-[#C2410C] px-3.5 py-1.5 text-xs font-semibold text-white shadow-xs transition hover:bg-[#9A3412] disabled:opacity-60"
            >
              <RefreshCw className={`size-3.5 ${readinessQuery.isFetching ? "animate-spin" : ""}`} />
              Periksa Ulang
            </button>
          </div>
        </div>

        {/* Loading / Error / Data States */}
        {readinessQuery.isPending ? (
          <div className="space-y-3 py-2" aria-busy="true" aria-label="Memeriksa 4 gate kesiapan rilis rapor">
            <div className="h-20 animate-pulse rounded-2xl bg-[#FAF7F2]" />
            {Array.from({ length: 4 }).map((_, idx) => (
              <div key={idx} className="h-16 animate-pulse rounded-xl bg-[#FAF7F2]" />
            ))}
          </div>
        ) : readinessQuery.isError ? (
          <div
            role="alert"
            className="flex flex-col items-start justify-between gap-3 rounded-2xl border border-rose-200 bg-rose-50 p-4 text-xs text-[#BE123C] sm:flex-row sm:items-center"
          >
            <div className="flex items-start gap-2.5">
              <AlertTriangle className="mt-0.5 size-4 shrink-0" />
              <span>
                {getErrorMessage(readinessQuery.error, "Gagal memeriksa kesiapan rilis rapor.")}
              </span>
            </div>
            <button
              type="button"
              onClick={() => {
                void readinessQuery.refetch();
              }}
              className="inline-flex shrink-0 items-center gap-1.5 rounded-xl border border-rose-200 bg-white px-3 py-1.5 font-semibold text-[#BE123C] transition hover:bg-rose-100"
            >
              <RefreshCw className="size-3.5" /> Coba Lagi
            </button>
          </div>
        ) : !data ? null : (
          <>
            {/* Overall Readiness Banner */}
            <div
              className={`rounded-2xl border p-4 ${
                data.overall_ready
                  ? "border-[#C6DFCD] bg-[#EEF5F0]"
                  : "border-[#FDBA74] bg-[#FFF3EB]"
              }`}
            >
              <div className="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
                <div className="flex items-start gap-3">
                  <span
                    className={`inline-flex size-10 shrink-0 items-center justify-center rounded-xl ${
                      data.overall_ready
                        ? "bg-white text-[#2F5D3A] ring-1 ring-[#C6DFCD]"
                        : "bg-white text-[#C2410C] ring-1 ring-[#FDBA74]"
                    }`}
                  >
                    {data.overall_ready ? (
                      <ShieldCheck className="size-5" />
                    ) : (
                      <ShieldAlert className="size-5" />
                    )}
                  </span>
                  <div>
                    <h3
                      className={`font-display text-base font-bold ${
                        data.overall_ready ? "text-[#2F5D3A]" : "text-[#9A3412]"
                      }`}
                    >
                      {data.overall_ready ? "Siap Rilis Rapor" : "Belum Memenuhi Semua Gate"}
                    </h3>
                    <p
                      className={`mt-0.5 text-xs ${
                        data.overall_ready ? "text-[#2F5D3A]/90" : "text-[#9A3412]/90"
                      }`}
                    >
                      {data.overall_ready
                        ? "Seluruh 4 gate verifikasi (Profil, Cakupan Siswa, Integritas SHA-256, dan Keamanan) telah lulus."
                        : "Selesaikan kendala pada gate yang belum lulus sebelum merilis atau mengekspor rapor massal."}
                    </p>
                  </div>
                </div>

                <span
                  className={`inline-flex shrink-0 items-center gap-1.5 self-start rounded-full px-3 py-1 font-mono text-xs font-bold tabular-nums sm:self-center ${
                    data.overall_ready
                      ? "bg-white text-[#2F5D3A] ring-1 ring-[#C6DFCD]"
                      : "bg-white text-[#9A3412] ring-1 ring-[#FDBA74]"
                  }`}
                >
                  {passedGateCount}/4 Gate Lulus
                </span>
              </div>
            </div>

            {/* 4 Expandable Gate Cards */}
            <div className="space-y-3">
              {/* Gate 1: Profile Gate */}
              <GateAccordionCard
                number={1}
                title="Profile Gate — Identitas & Pengesahan Sekolah"
                subtitle={
                  data.gates.profile.passed
                    ? "Profil sekolah, NPSN, TTD kepala sekolah, stempel & tanggal rapor lengkap."
                    : `${data.gates.profile.issues.length} item profil belum lengkap.`
                }
                icon={<Building2 className="size-4" />}
                passed={data.gates.profile.passed}
                expanded={expandedGates.profile}
                onToggle={() => toggleGate("profile")}
              >
                <div className="grid grid-cols-1 gap-2 sm:grid-cols-2 lg:grid-cols-4">
                  <BooleanMetricTile label="NPSN Sekolah" ok={data.gates.profile.has_npsn} />
                  <BooleanMetricTile label="TTD Kepala Sekolah" ok={data.gates.profile.has_headmaster_sign} />
                  <BooleanMetricTile label="Stempel Sekolah" ok={data.gates.profile.has_school_stamp} />
                  <BooleanMetricTile label="Tanggal Rapor" ok={data.gates.profile.has_report_date} />
                </div>

                {data.gates.profile.missing_fields.length > 0 && (
                  <div className="rounded-xl border border-[#FDBA74] bg-[#FFF3EB]/70 px-3.5 py-2.5 text-xs text-[#9A3412]">
                    <span className="font-bold">Kolom profil wajib yang kosong: </span>
                    {data.gates.profile.missing_fields
                      .map((field) => PROFILE_FIELD_LABELS[field] ?? field)
                      .join(", ")}
                  </div>
                )}

                <GateIssuesList issues={data.gates.profile.issues} />
              </GateAccordionCard>

              {/* Gate 2: Coverage Gate */}
              <GateAccordionCard
                number={2}
                title="Coverage Gate — Kelengkapan & Finalisasi Siswa"
                subtitle={`${data.gates.coverage.ready_students}/${data.gates.coverage.total_students} siswa siap · ${data.gates.coverage.finalized_students} final (${data.gates.coverage.total_classes} rombel)`}
                icon={<Users className="size-4" />}
                passed={data.gates.coverage.passed}
                expanded={expandedGates.coverage}
                onToggle={() => toggleGate("coverage")}
              >
                <div className="space-y-3">
                  <div className="grid grid-cols-2 gap-2 sm:grid-cols-4">
                    <NumericMetricTile
                      label="Total Rombel"
                      value={data.gates.coverage.total_classes}
                    />
                    <NumericMetricTile
                      label="Total Siswa"
                      value={data.gates.coverage.total_students}
                    />
                    <NumericMetricTile
                      label="Siap Rilis"
                      value={`${data.gates.coverage.ready_students}/${data.gates.coverage.total_students}`}
                      tone={data.gates.coverage.passed ? "sage" : "warn"}
                    />
                    <NumericMetricTile
                      label="Sudah Final"
                      value={data.gates.coverage.finalized_students}
                    />
                  </div>

                  {/* Coverage Progress Bar */}
                  <div className="space-y-1">
                    <div className="flex items-center justify-between text-[11px] font-semibold text-[#57534E]">
                      <span>Progres Kelengkapan Komponen Rapor</span>
                      <span className="font-mono font-bold text-[#1C1917] tabular-nums">
                        {coveragePct}%
                      </span>
                    </div>
                    <div className="h-2 w-full overflow-hidden rounded-full bg-[#F4EDE2]">
                      <div
                        className={`h-full transition-all duration-300 ${
                          data.gates.coverage.passed ? "bg-[#2F5D3A]" : "bg-[#C2410C]"
                        }`}
                        style={{ width: `${coveragePct}%` }}
                      />
                    </div>
                  </div>

                  {/* Incomplete Classes Table */}
                  {data.gates.coverage.incomplete_classes.length > 0 && (
                    <div className="overflow-hidden rounded-xl border border-[#E7DFD3] bg-white">
                      <div className="border-b border-[#E7DFD3] bg-[#FAF7F2] px-3 py-2 text-[11px] font-bold uppercase tracking-wider text-[#57534E]">
                        Daftar Kelas Belum Lengkap ({data.gates.coverage.incomplete_classes.length})
                      </div>
                      <div className="overflow-x-auto">
                        <table className="w-full text-left text-xs">
                          <thead className="border-b border-[#E7DFD3] bg-[#FAF7F2]/60 text-[11px] font-semibold text-[#57534E]">
                            <tr>
                              <th className="px-3 py-2">Rombel</th>
                              <th className="px-3 py-2 text-center">Siap</th>
                              <th className="px-3 py-2 text-center">Final</th>
                              <th className="px-3 py-2 text-right">Belum Lengkap</th>
                            </tr>
                          </thead>
                          <tbody className="divide-y divide-[#F4EDE2]">
                            {data.gates.coverage.incomplete_classes.map((cls) => (
                              <tr key={cls.class_id} className="hover:bg-[#FAF7F2]/60">
                                <td className="px-3 py-2 font-semibold text-[#1C1917]">
                                  {cls.class_name}
                                </td>
                                <td className="px-3 py-2 text-center font-mono text-[#57534E] tabular-nums">
                                  {cls.ready_students}/{cls.total_students}
                                </td>
                                <td className="px-3 py-2 text-center font-mono text-[#57534E] tabular-nums">
                                  {cls.finalized_students}
                                </td>
                                <td className="px-3 py-2 text-right">
                                  <span className="inline-flex rounded-full bg-rose-50 px-2 py-0.5 font-mono text-[11px] font-bold text-[#BE123C] ring-1 ring-rose-200 tabular-nums">
                                    {cls.incomplete_students} siswa
                                  </span>
                                </td>
                              </tr>
                            ))}
                          </tbody>
                        </table>
                      </div>
                    </div>
                  )}

                  <GateIssuesList issues={data.gates.coverage.issues} />
                </div>
              </GateAccordionCard>

              {/* Gate 3: Integrity Gate */}
              <GateAccordionCard
                number={3}
                title="Integrity Gate — Integritas Snapshot SHA-256 & Bobot Nilai"
                subtitle={`${data.gates.integrity.checked_snapshots} snapshot diperiksa · ${data.gates.integrity.hash_mismatches} mismatch`}
                icon={<FileCheck2 className="size-4" />}
                passed={data.gates.integrity.passed}
                expanded={expandedGates.integrity}
                onToggle={() => toggleGate("integrity")}
              >
                <div className="space-y-3">
                  <div className="grid grid-cols-2 gap-2 sm:grid-cols-4">
                    <NumericMetricTile
                      label="Snapshot Diperiksa"
                      value={data.gates.integrity.checked_snapshots}
                    />
                    <NumericMetricTile
                      label="Mismatch SHA-256"
                      value={data.gates.integrity.hash_mismatches}
                      tone={data.gates.integrity.hash_mismatches === 0 ? "sage" : "error"}
                    />
                    <NumericMetricTile
                      label="Snapshot Kosong"
                      value={data.gates.integrity.empty_snapshots}
                      tone={data.gates.integrity.empty_snapshots === 0 ? "sage" : "error"}
                    />
                    <NumericMetricTile
                      label="Bobot Tidak 100%"
                      value={data.gates.integrity.invalid_weight_configs}
                      tone={data.gates.integrity.invalid_weight_configs === 0 ? "sage" : "error"}
                    />
                  </div>
                  <GateIssuesList issues={data.gates.integrity.issues} />
                </div>
              </GateAccordionCard>

              {/* Gate 4: Security Gate */}
              <GateAccordionCard
                number={4}
                title="Security Gate — Penyimpanan, Langganan, CBT & Audit"
                subtitle={
                  data.gates.security.passed
                    ? "Storage siap, langganan aktif, CBT bersih, audit log & JWT aman."
                    : `${data.gates.security.issues.length} peringatan keamanan / operasional.`
                }
                icon={<Lock className="size-4" />}
                passed={data.gates.security.passed}
                expanded={expandedGates.security}
                onToggle={() => toggleGate("security")}
              >
                <div className="space-y-3">
                  <div className="grid grid-cols-1 gap-2 sm:grid-cols-2 lg:grid-cols-3">
                    <BooleanMetricTile label="Penyimpanan Berkas Siap" ok={data.gates.security.storage_ready} />
                    <BooleanMetricTile label="Langganan Sekolah Aktif" ok={data.gates.security.subscription_active} />
                    <BooleanMetricTile label="Audit Log Aktif" ok={data.gates.security.audit_logging_active} />
                    <BooleanMetricTile label="JWT Secret Terkonfigurasi" ok={data.gates.security.jwt_secret_configured} />
                    <NumericMetricTile
                      label="CBT Kedaluwarsa Stuck"
                      value={data.gates.security.active_expired_cbt_attempts_stuck}
                      tone={data.gates.security.active_expired_cbt_attempts_stuck === 0 ? "sage" : "error"}
                    />
                  </div>
                  <GateIssuesList issues={data.gates.security.issues} />
                </div>
              </GateAccordionCard>
            </div>
          </>
        )}

        {/* Sticky Modal Footer */}
        <div className="modal-footer flex flex-wrap items-center justify-between gap-2">
          <p className="text-[11px] text-[#57534E]">
            Evaluasi langsung terhadap profil sekolah, kelengkapan nilai, integritas hash SHA-256 &amp; keamanan sistem.
          </p>
          <div className="flex items-center gap-2">
            <button
              type="button"
              disabled={readinessQuery.isFetching}
              onClick={() => {
                void readinessQuery.refetch();
              }}
              className="inline-flex min-h-10 items-center gap-1.5 rounded-xl border border-[#E7DFD3] bg-[#FAF7F2] px-3.5 py-2 text-xs font-semibold text-[#1C1917] transition hover:border-[#FDBA74] hover:bg-[#FFF3EB] hover:text-[#9A3412] disabled:opacity-50"
            >
              <RefreshCw className={`size-3.5 ${readinessQuery.isFetching ? "animate-spin" : ""}`} />
              Periksa Ulang
            </button>
            <button
              type="button"
              onClick={onClose}
              className="min-h-10 rounded-xl bg-[#1C1917] px-4 py-2 text-xs font-semibold text-white transition hover:bg-[#44403C]"
            >
              Tutup
            </button>
          </div>
        </div>
      </div>
    </Modal>
  );
}

function GateAccordionCard({
  number,
  title,
  subtitle,
  icon,
  passed,
  expanded,
  onToggle,
  children,
}: {
  number: number;
  title: string;
  subtitle: string;
  icon: React.ReactNode;
  passed: boolean;
  expanded: boolean;
  onToggle: () => void;
  children: React.ReactNode;
}) {
  return (
    <div
      className={`overflow-hidden rounded-xl border transition-colors ${
        passed ? "border-[#E7DFD3] bg-white" : "border-[#FDBA74] bg-white"
      }`}
    >
      <button
        type="button"
        aria-expanded={expanded}
        onClick={onToggle}
        className="flex w-full items-center justify-between gap-3 px-4 py-3 text-left transition hover:bg-[#FAF7F2]/70"
      >
        <div className="flex min-w-0 items-center gap-3">
          <span
            className={`inline-flex size-8 shrink-0 items-center justify-center rounded-lg ${
              passed
                ? "bg-[#EEF5F0] text-[#2F5D3A] ring-1 ring-[#C6DFCD]"
                : "bg-[#FFF3EB] text-[#C2410C] ring-1 ring-[#FDBA74]"
            }`}
          >
            {icon}
          </span>
          <div className="min-w-0">
            <div className="flex flex-wrap items-center gap-1.5">
              <span className="font-mono text-[11px] font-bold text-[#57534E] tabular-nums">
                GATE {number}
              </span>
              <span className="truncate text-sm font-bold text-[#1C1917]">{title}</span>
            </div>
            <p className="truncate text-xs text-[#57534E] tabular-nums">{subtitle}</p>
          </div>
        </div>

        <div className="flex shrink-0 items-center gap-2">
          {passed ? (
            <span className="inline-flex items-center gap-1 rounded-full bg-[#EEF5F0] px-2.5 py-0.5 text-[11px] font-bold text-[#2F5D3A] ring-1 ring-[#C6DFCD]">
              <CheckCircle2 className="size-3.5" /> Lulus Gate
            </span>
          ) : (
            <span className="inline-flex items-center gap-1 rounded-full bg-rose-50 px-2.5 py-0.5 text-[11px] font-bold text-[#BE123C] ring-1 ring-rose-200">
              <XCircle className="size-3.5" /> Perlu Tindak Lanjut
            </span>
          )}
          <ChevronDown
            className={`size-4 text-[#57534E] transition-transform duration-150 ${
              expanded ? "rotate-180" : ""
            }`}
          />
        </div>
      </button>

      {expanded && (
        <div className="space-y-3 border-t border-[#F4EDE2] bg-[#FAF7F2]/40 px-4 py-3.5">
          {children}
        </div>
      )}
    </div>
  );
}

function BooleanMetricTile({ label, ok }: { label: string; ok: boolean }) {
  return (
    <div className="flex items-center justify-between gap-2 rounded-xl border border-[#E7DFD3] bg-white px-3 py-2">
      <span className="text-xs font-medium text-[#1C1917]">{label}</span>
      {ok ? (
        <span className="inline-flex shrink-0 items-center gap-1 rounded-full bg-[#EEF5F0] px-2 py-0.5 text-[11px] font-bold text-[#2F5D3A] ring-1 ring-[#C6DFCD]">
          <CheckCircle2 className="size-3" /> Ya
        </span>
      ) : (
        <span className="inline-flex shrink-0 items-center gap-1 rounded-full bg-rose-50 px-2 py-0.5 text-[11px] font-bold text-[#BE123C] ring-1 ring-rose-200">
          <XCircle className="size-3" /> Belum
        </span>
      )}
    </div>
  );
}

function NumericMetricTile({
  label,
  value,
  tone = "neutral",
}: {
  label: string;
  value: number | string;
  tone?: "neutral" | "sage" | "warn" | "error";
}) {
  const valueClass =
    tone === "sage"
      ? "text-[#2F5D3A]"
      : tone === "warn"
        ? "text-[#9A3412]"
        : tone === "error"
          ? "text-[#BE123C]"
          : "text-[#1C1917]";
  return (
    <div className="rounded-xl border border-[#E7DFD3] bg-white px-3 py-2">
      <div className="text-[11px] font-medium text-[#57534E]">{label}</div>
      <div className={`mt-0.5 font-mono text-base font-bold tabular-nums ${valueClass}`}>
        {value}
      </div>
    </div>
  );
}

function GateIssuesList({ issues }: { issues: readonly string[] }) {
  if (issues.length === 0) return null;
  return (
    <ul className="space-y-1.5 rounded-xl border border-rose-200 bg-rose-50/70 px-3.5 py-2.5 text-xs text-[#BE123C]">
      {issues.map((issue, idx) => (
        <li key={idx} className="flex items-start gap-2">
          <AlertTriangle className="mt-0.5 size-3.5 shrink-0" />
          <span>{issue}</span>
        </li>
      ))}
    </ul>
  );
}
