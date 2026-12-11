"use client";

import { useMemo, useState } from "react";
import Link from "next/link";
import { useQuery } from "@tanstack/react-query";
import {
  ArrowRight,
  BookOpen,
  ClipboardCheck,
  FileText,
  FolderOpen,
  Search,
  UserRound,
} from "lucide-react";
import { api } from "@/lib/api/client";
import { auth } from "@/lib/auth";
import { useSchool } from "@/context/school-context";
import type { LMSClassroomSummary } from "@/types/lms";

export default function KelasVirtualListPage() {
  const { selectedSchoolId, schoolJenjang } = useSchool();
  const role = auth.getRole();
  const isSuperAdmin = role === "super_admin";

  const [search, setSearch] = useState("");
  const [selectedClass, setSelectedClass] = useState("");

  const classroomsQuery = useQuery({
    queryKey: ["lms-classrooms", selectedSchoolId ?? "", role ?? ""],
    queryFn: async () => {
      const qs = new URLSearchParams();
      if (isSuperAdmin && selectedSchoolId) {
        qs.set("school_id", selectedSchoolId);
      }
      const suffix = qs.toString() ? `?${qs.toString()}` : "";
      const res = await api.get<{ data: LMSClassroomSummary[] }>(`/lms/classrooms${suffix}`);
      return res.data.data ?? [];
    },
  });

  const classrooms = useMemo(() => classroomsQuery.data ?? [], [classroomsQuery.data]);

  const classOptions = useMemo(() => {
    const map = new Map<string, string>();
    for (const c of classrooms) {
      if (c.class_id && c.class_name) {
        map.set(c.class_id, c.class_name);
      }
    }
    return Array.from(map.entries()).sort((a, b) => a[1].localeCompare(b[1], "id"));
  }, [classrooms]);

  const filtered = useMemo(() => {
    const q = search.trim().toLowerCase();
    return classrooms.filter((item) => {
      if (selectedClass && item.class_id !== selectedClass) return false;
      if (!q) return true;
      return (
        (item.subject_title ?? "").toLowerCase().includes(q) ||
        (item.class_name ?? "").toLowerCase().includes(q) ||
        (item.teacher_name ?? "").toLowerCase().includes(q)
      );
    });
  }, [classrooms, search, selectedClass]);

  return (
    <div className="space-y-6">
      {/* Page Header */}
      <div className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <h1 className="text-2xl font-bold tracking-tight text-slate-900">Kelas Virtual</h1>
          <p className="mt-1 text-sm text-slate-600">
            Ruang belajar digital per mata pelajaran dan rombel — materi, tugas, presensi sesi, dan
            token akses siswa.
          </p>
        </div>
        {schoolJenjang && (
          <span className="inline-flex rounded-lg border border-indigo-200 bg-indigo-50 px-3 py-1 text-xs font-bold text-indigo-800">
            Jenjang {schoolJenjang}
          </span>
        )}
      </div>

      {/* Filters */}
      <div className="flex flex-wrap items-center gap-3 rounded-2xl border border-slate-200 bg-white p-3.5">
        <div className="relative min-w-[220px] flex-1">
          <Search className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-slate-400" />
          <input
            type="search"
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            placeholder="Cari mata pelajaran, rombel, atau guru..."
            className="min-h-10 w-full rounded-xl border border-slate-200 bg-slate-50/70 py-2 pr-3 pl-9 text-sm text-slate-900 placeholder:text-slate-400 focus:border-emerald-600 focus:bg-white"
          />
        </div>

        {classOptions.length > 1 && (
          <select
            aria-label="Filter rombel"
            value={selectedClass}
            onChange={(e) => setSelectedClass(e.target.value)}
            className="min-h-10 rounded-xl border border-slate-200 bg-white px-3 py-2 text-sm font-medium text-slate-700"
          >
            <option value="">Semua Rombel ({classrooms.length})</option>
            {classOptions.map(([id, name]) => (
              <option key={id} value={id}>
                {name}
              </option>
            ))}
          </select>
        )}
      </div>

      {/* Content */}
      {classroomsQuery.isLoading ? (
        <div className="grid grid-cols-1 gap-4 md:grid-cols-2 xl:grid-cols-3">
          {[1, 2, 3, 4, 5, 6].map((n) => (
            <div
              key={n}
              className="h-44 animate-pulse rounded-2xl border border-slate-200 bg-white p-5"
            />
          ))}
        </div>
      ) : classroomsQuery.isError ? (
        <div className="rounded-2xl border border-rose-200 bg-rose-50 px-5 py-6 text-center">
          <p className="text-sm font-bold text-rose-900">Gagal memuat daftar Kelas Virtual</p>
          <button
            type="button"
            onClick={() => void classroomsQuery.refetch()}
            className="mt-3 rounded-xl bg-rose-700 px-4 py-2 text-xs font-semibold text-white hover:bg-rose-800"
          >
            Muat Ulang
          </button>
        </div>
      ) : filtered.length === 0 ? (
        <div className="rounded-2xl border border-dashed border-slate-300 bg-white px-6 py-14 text-center">
          <div className="mx-auto mb-3 inline-flex size-12 items-center justify-center rounded-xl border border-slate-200 bg-slate-50 text-slate-500">
            <BookOpen className="size-5" />
          </div>
          <p className="text-base font-bold text-slate-900">
            {classrooms.length === 0
              ? "Belum ada Kelas Virtual aktif"
              : "Tidak ada kelas yang cocok dengan pencarian"}
          </p>
          <p className="mx-auto mt-1 max-w-md text-xs leading-relaxed text-slate-500">
            {classrooms.length === 0
              ? "Kelas Virtual otomatis tersedia setelah admin menetapkan Penugasan Guru Mapel untuk semester aktif."
              : "Coba ubah kata kunci pencarian atau pilih filter rombel lain."}
          </p>
        </div>
      ) : (
        <div className="grid grid-cols-1 gap-4 md:grid-cols-2 xl:grid-cols-3">
          {filtered.map((cls) => (
            <Link
              key={cls.id}
              href={`/kelas/${encodeURIComponent(cls.id)}`}
              className="group flex flex-col justify-between rounded-2xl border border-slate-200 bg-white p-5 transition hover:border-emerald-300 hover:shadow-sm"
            >
              <div>
                <div className="flex items-start justify-between gap-2">
                  <span className="inline-flex rounded-md border border-emerald-200 bg-emerald-50 px-2.5 py-0.5 text-xs font-bold text-emerald-800">
                    {cls.class_name || "Rombel"}
                  </span>
                  <ArrowRight className="size-4 shrink-0 text-slate-400 transition group-hover:translate-x-0.5 group-hover:text-emerald-700" />
                </div>

                <h2 className="mt-3 line-clamp-2 text-base font-bold leading-snug text-slate-900 group-hover:text-emerald-800">
                  {cls.subject_title || "Mata Pelajaran"}
                </h2>

                <div className="mt-2 flex items-center gap-1.5 text-xs font-medium text-slate-600">
                  <UserRound className="size-3.5 shrink-0 text-slate-400" />
                  <span className="truncate">{cls.teacher_name || "Guru Pengampu"}</span>
                </div>
              </div>

              <div className="mt-5 grid grid-cols-3 gap-2 border-t border-slate-100 pt-3.5 text-xs">
                <div className="flex items-center gap-1.5 text-slate-600 tabular-nums">
                  <FolderOpen className="size-3.5 shrink-0 text-slate-400" />
                  <span className="font-semibold text-slate-900">{cls.module_count}</span>
                  <span>Modul</span>
                </div>
                <div className="flex items-center gap-1.5 text-slate-600 tabular-nums">
                  <FileText className="size-3.5 shrink-0 text-slate-400" />
                  <span className="font-semibold text-slate-900">{cls.material_count}</span>
                  <span>Materi</span>
                </div>
                <div className="flex items-center gap-1.5 text-slate-600 tabular-nums">
                  <ClipboardCheck className="size-3.5 shrink-0 text-slate-400" />
                  <span className="font-semibold text-slate-900">{cls.assignment_count}</span>
                  <span>Tugas</span>
                </div>
              </div>
            </Link>
          ))}
        </div>
      )}
    </div>
  );
}
