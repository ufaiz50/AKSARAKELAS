"use client";

import { useMemo, useState } from "react";
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { useQuery } from "@tanstack/react-query";
import { ArrowUpRight, BookOpen, Calculator, Loader2 } from "lucide-react";
import { api } from "@/lib/api/client";
import { auth, canWriteAcademics, isAdminLike, isStudentOrParent } from "@/lib/auth";
import { useSchool } from "@/context/school-context";
import type { ListResponse } from "@/types/api";
import { getEntityId } from "@/types/api";
import type {
  AcademicYearItem,
  SemesterItem,
  TeachingAssignment,
} from "@/types/academic_ops";
import { subjectLabel } from "@/types/subject";
import { teacherDisplayName } from "@/types/teacher";
import { FilterableSelect } from "@/components/ui/filterable-select";
import { WeightedGradebookPanel } from "./weighted-gradebook-panel";

function extractList<T>(raw: unknown): T[] {
  if (Array.isArray(raw)) return raw as T[];
  if (raw && typeof raw === "object" && "data" in raw && Array.isArray((raw as { data: unknown }).data)) {
    return (raw as { data: T[] }).data;
  }
  return [];
}

export function SdSmpSmaGradesView() {
  const { selectedSchoolId, schoolJenjang } = useSchool();
  const searchParams = useSearchParams();
  const claims = auth.getClaims();
  const role = auth.getRole();
  const currentUsername = claims?.username ?? "";
  const isSuperAdmin = role === "super_admin";
  const isAdmin = isAdminLike(role);
  const canManage = canWriteAcademics(role);
  const isLearner = isStudentOrParent(role);

  const paramTaId = searchParams.get("ta_id") ?? "";

  const [selectedAyId, setSelectedAyId] = useState("");
  const [selectedSemId, setSelectedSemId] = useState("");
  const [selectedTaId, setSelectedTaId] = useState(paramTaId);

  const schoolAmp =
    isSuperAdmin && selectedSchoolId
      ? `&school_id=${encodeURIComponent(selectedSchoolId)}`
      : "";

  const academicYearsQuery = useQuery({
    queryKey: ["gb-academic-years", selectedSchoolId ?? "", currentUsername],
    queryFn: async () =>
      (await api.get<ListResponse<AcademicYearItem>>(`/academic-years?offset=0&limit=200${schoolAmp}`))
        .data,
  });

  const semestersQuery = useQuery({
    queryKey: ["gb-semesters", selectedSchoolId ?? "", currentUsername],
    queryFn: async () =>
      (await api.get<ListResponse<SemesterItem>>(`/semesters?offset=0&limit=200${schoolAmp}`)).data,
  });

  const academicYearList = useMemo(
    () => extractList<AcademicYearItem>(academicYearsQuery.data),
    [academicYearsQuery.data],
  );
  const semesterList = useMemo(
    () => extractList<SemesterItem>(semestersQuery.data),
    [semestersQuery.data],
  );

  const activeYear =
    academicYearList.find((y) => y.is_active) ?? academicYearList[academicYearList.length - 1];
  const effectiveAyId = selectedAyId || (activeYear ? getEntityId(activeYear) : "");

  const semestersForYear = useMemo(
    () =>
      semesterList
        .filter((s) => String(s.academic_year_id ?? "") === String(effectiveAyId))
        .sort((a, b) => a.order_no - b.order_no),
    [semesterList, effectiveAyId],
  );

  const activeSem = semestersForYear.find((s) => s.is_active) ?? semestersForYear[0];
  const effectiveSemId = selectedSemId || (activeSem ? getEntityId(activeSem) : "");

  const teachingAssignmentsQuery = useQuery({
    queryKey: [
      "gb-teaching-assignments",
      selectedSchoolId ?? "",
      effectiveAyId,
      effectiveSemId,
      role ?? "",
      currentUsername,
    ],
    enabled: Boolean(effectiveAyId && effectiveSemId),
    queryFn: async () => {
      const qs = new URLSearchParams({
        offset: "0",
        limit: "300",
        academic_year_id: effectiveAyId,
        semester_id: effectiveSemId,
      });
      if (isSuperAdmin && selectedSchoolId) {
        qs.set("school_id", selectedSchoolId);
      }
      return (await api.get<ListResponse<TeachingAssignment>>(`/teaching-assignments?${qs.toString()}`))
        .data;
    },
  });

  const taList = useMemo(() => {
    const rows = extractList<TeachingAssignment>(teachingAssignmentsQuery.data);
    return [...rows].sort((a, b) => {
      const clsA = a.class?.name ?? "";
      const clsB = b.class?.name ?? "";
      const cmpClass = clsA.localeCompare(clsB, "id", { numeric: true });
      if (cmpClass !== 0) return cmpClass;
      return subjectLabel(a.subject).localeCompare(subjectLabel(b.subject), "id");
    });
  }, [teachingAssignmentsQuery.data]);

  const effectiveTaId = useMemo(() => {
    if (selectedTaId && taList.some((t) => String(t.id) === String(selectedTaId))) {
      return selectedTaId;
    }
    return taList[0] ? String(taList[0].id) : "";
  }, [selectedTaId, taList]);

  const currentTa = useMemo(
    () => taList.find((t) => String(t.id) === String(effectiveTaId)) ?? null,
    [taList, effectiveTaId],
  );

  const taOptions = useMemo(
    () =>
      taList.map((ta) => {
        const clsName = ta.class?.name || "Rombel";
        const subjName = subjectLabel(ta.subject);
        const teacherName = ta.teacher ? teacherDisplayName(ta.teacher) : "";
        return {
          value: String(ta.id),
          label: `${clsName} — ${subjName}${teacherName ? ` (${teacherName})` : ""}`,
        };
      }),
    [taList],
  );

  return (
    <div className="space-y-5">
      {/* Page Header */}
      <div className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <div className="flex flex-wrap items-center gap-2">
            <h1 className="text-xl font-bold tracking-tight text-slate-900 sm:text-2xl">
              Buku Nilai Berbobot
            </h1>
            {schoolJenjang && (
              <span className="inline-flex rounded-lg border border-indigo-200 bg-indigo-50 px-2.5 py-0.5 text-xs font-bold text-indigo-800">
                Kurikulum Merdeka · {schoolJenjang}
              </span>
            )}
          </div>
          <p className="mt-1 text-sm text-slate-600">
            Kelola nilai Formatif, Sumatif, SAS/SAT, sinkronisasi LMS &amp; CBT, serta deskripsi
            capaian kompetensi per mata pelajaran.
          </p>
        </div>

        {effectiveTaId && (
          <Link
            href={`/kelas/${encodeURIComponent(effectiveTaId)}`}
            className="inline-flex min-h-9 items-center gap-1.5 rounded-xl border border-slate-300 bg-white px-3.5 py-1.5 text-xs font-semibold text-slate-800 transition hover:bg-slate-50"
          >
            <BookOpen className="size-3.5 text-[#C2410C]" />
            Buka Kelas Virtual
            <ArrowUpRight className="size-3.5 text-slate-400" />
          </Link>
        )}
      </div>

      {/* Selector Bar */}
      <div className="grid grid-cols-1 gap-3 rounded-2xl border border-[#E7DFD3] bg-white p-4 sm:grid-cols-2 lg:grid-cols-12">
        <div className="lg:col-span-3">
          <FilterableSelect
            label="Tahun Ajaran"
            placeholder="Pilih Tahun Ajaran"
            value={effectiveAyId}
            onChange={(val) => {
              setSelectedAyId(val);
              setSelectedSemId("");
              setSelectedTaId("");
            }}
            options={academicYearList.map((ay) => ({
              value: getEntityId(ay),
              label: ay.is_active ? `${ay.year} (Aktif)` : ay.year,
            }))}
          />
        </div>

        <div className="lg:col-span-3">
          <FilterableSelect
            label="Semester"
            placeholder="Pilih Semester"
            value={effectiveSemId}
            onChange={(val) => {
              setSelectedSemId(val);
              setSelectedTaId("");
            }}
            options={semestersForYear.map((s) => ({
              value: getEntityId(s),
              label: s.name || `Semester ${s.order_no}`,
            }))}
          />
        </div>

        <div className="sm:col-span-2 lg:col-span-6">
          <FilterableSelect
            label="Rombel & Mata Pelajaran"
            placeholder={
              teachingAssignmentsQuery.isLoading
                ? "Memuat penugasan mapel..."
                : "Pilih kelas & mata pelajaran"
            }
            value={effectiveTaId}
            onChange={setSelectedTaId}
            options={taOptions}
          />
        </div>
      </div>

      {/* Gradebook Workspace */}
      {academicYearsQuery.isLoading ||
      semestersQuery.isLoading ||
      teachingAssignmentsQuery.isLoading ? (
        <div className="flex min-h-56 items-center justify-center rounded-2xl border border-[#E7DFD3] bg-white">
          <Loader2 className="mr-2 size-5 animate-spin text-[#C2410C]" />
          <span className="text-sm font-semibold text-slate-600">
            Menyiapkan ruang Buku Nilai...
          </span>
        </div>
      ) : !effectiveTaId ? (
        <div className="rounded-2xl border border-dashed border-slate-300 bg-white px-6 py-14 text-center">
          <div className="mx-auto mb-3 inline-flex size-12 items-center justify-center rounded-xl border border-slate-200 bg-slate-50 text-slate-500">
            <Calculator className="size-5" />
          </div>
          <p className="text-sm font-bold text-slate-900">
            Belum ada Penugasan Guru Mapel pada semester ini
          </p>
          <p className="mx-auto mt-1 max-w-md text-xs leading-relaxed text-slate-500">
            Buku Nilai berbobot otomatis tersedia setelah Admin menetapkan Penugasan Guru Mapel
            untuk rombel dan semester yang dipilih.
          </p>
          {isAdmin && (
            <Link
              href="/teaching-assignments"
              className="mt-4 inline-flex min-h-10 items-center rounded-xl bg-[#C2410C] px-4 py-2 text-xs font-semibold text-white hover:bg-[#9A3412]"
            >
              Atur Penugasan Guru Mapel
            </Link>
          )}
        </div>
      ) : (
        <WeightedGradebookPanel
          key={effectiveTaId}
          taId={effectiveTaId}
          canManage={canManage}
          isLearner={isLearner}
          schoolId={currentTa?.school_id ? String(currentTa.school_id) : selectedSchoolId}
          isSuperAdmin={isSuperAdmin}
          isAdmin={isAdmin}
        />
      )}
    </div>
  );
}
