"use client";

import {
  ArrowDownRight,
  ArrowUpRight,
  BookOpen,
  CheckCircle2,
  ClipboardList,
  LockKeyhole,
} from "lucide-react";
import type {
  ClassroomGradebookData,
  GradebookColumn,
  GradebookComponent,
  GradebookSourceType,
} from "@/types/gradebook";
import {
  GRADEBOOK_COMPONENT_LABELS,
  GRADEBOOK_SOURCE_LABELS,
} from "@/types/gradebook";
import {
  formatScoreDisplay,
  getComponentBadgeStyle,
  getPredicateBadgeStyle,
  type LearningObjectiveOption,
} from "./gradebook-math";

type LearnerGradebookViewProps = {
  data: ClassroomGradebookData;
  tpById: Map<string, LearningObjectiveOption>;
};

const COMPONENT_ORDER: GradebookComponent[] = ["formatif", "sumatif", "sas_sat"];

export function LearnerGradebookView({ data, tpById }: LearnerGradebookViewProps) {
  const { weight_config: cfg, columns, students } = data;
  const is2DP = cfg.rounding_mode === "half_up_2dp";

  if (students.length === 0) {
    return (
      <div className="rounded-2xl border border-dashed border-slate-300 bg-white px-6 py-12 text-center">
        <div className="mx-auto mb-3 inline-flex size-12 items-center justify-center rounded-xl border border-slate-200 bg-slate-50 text-slate-500">
          <ClipboardList className="size-5" />
        </div>
        <p className="text-sm font-bold text-slate-900">Data nilai belum tersedia</p>
        <p className="mt-1 text-xs text-slate-500">
          Rekap nilai akan tampil di sini setelah guru mata pelajaran memasukkan nilai.
        </p>
      </div>
    );
  }

  return (
    <div className="space-y-5">
      {/* Weight Formula Reference */}
      <div className="flex flex-wrap items-center justify-between gap-2 rounded-2xl border border-[#E7DFD3] bg-white px-4 py-3 text-xs">
        <div className="flex flex-wrap items-center gap-2">
          <span className="font-bold text-slate-900">Komposisi Nilai:</span>
          <span className="rounded-md border border-sky-200 bg-sky-50 px-2 py-0.5 font-semibold text-sky-900 tabular-nums">
            Formatif {cfg.formatif_weight}%
          </span>
          <span className="rounded-md border border-indigo-200 bg-indigo-50 px-2 py-0.5 font-semibold text-indigo-900 tabular-nums">
            Sumatif {cfg.sumatif_weight}%
          </span>
          <span className="rounded-md border border-violet-200 bg-violet-50 px-2 py-0.5 font-semibold text-violet-900 tabular-nums">
            SAS/SAT {cfg.sas_sat_weight}%
          </span>
        </div>
        <span className="font-medium text-slate-600 tabular-nums">
          Ambang KKTP: <strong className="text-slate-900">{cfg.kktp_threshold}</strong>
        </span>
      </div>

      {students.map((student) => {
        const fg = student.final_grade ?? null;
        const scoreByColId = new Map(student.scores.map((sc) => [sc.column_id, sc]));
        const displayFinal = is2DP
          ? fg?.final_score ?? null
          : fg?.final_score_rounded ?? fg?.final_score ?? null;
        const passedKktp =
          displayFinal !== null && displayFinal >= (cfg.kktp_threshold || 75);
        const description =
          (fg?.final_description && fg.final_description.trim()) ||
          (fg?.generated_description && fg.generated_description.trim()) ||
          "";
        const highestTp = fg?.highest_tp_id ? tpById.get(fg.highest_tp_id) : undefined;
        const lowestTp = fg?.lowest_tp_id ? tpById.get(fg.lowest_tp_id) : undefined;

        const colsByComp: Record<GradebookComponent, GradebookColumn[]> = {
          formatif: columns.filter((c) => c.component === "formatif"),
          sumatif: columns.filter((c) => c.component === "sumatif"),
          sas_sat: columns.filter((c) => c.component === "sas_sat"),
        };

        return (
          <section
            key={student.student_id}
            className="overflow-hidden rounded-2xl border border-[#E7DFD3] bg-white"
          >
            {/* Student Summary Banner */}
            <div className="flex flex-wrap items-center justify-between gap-4 border-b border-slate-200 bg-slate-50/70 px-5 py-4">
              <div className="min-w-0">
                <div className="flex flex-wrap items-center gap-2">
                  <h2 className="text-base font-bold text-slate-900">{student.student_name}</h2>
                  {student.report_locked && (
                    <span className="inline-flex items-center gap-1 rounded-md border border-emerald-200 bg-emerald-50 px-2 py-0.5 text-[11px] font-semibold text-emerald-800">
                      <LockKeyhole className="size-3" />
                      Rapor Final
                    </span>
                  )}
                </div>
                <p className="mt-0.5 text-xs text-slate-500 tabular-nums">
                  {data.subject_title} · {data.class_name} · TA {data.academic_year} Semester{" "}
                  {data.semester}
                </p>
              </div>

              <div className="flex items-center gap-3 tabular-nums">
                <div className="text-right">
                  <p className="text-[11px] font-semibold text-slate-500 uppercase">Nilai Akhir</p>
                  <div className="mt-0.5 flex items-center justify-end gap-2">
                    <span className="text-2xl font-bold tracking-tight text-slate-900">
                      {formatScoreDisplay(displayFinal, is2DP ? 2 : 0)}
                    </span>
                    {fg?.predicate && (
                      <span
                        className={`inline-flex rounded-lg border px-2 py-0.5 text-xs font-bold ${getPredicateBadgeStyle(
                          fg.predicate,
                        )}`}
                      >
                        Predikat {fg.predicate}
                      </span>
                    )}
                  </div>
                  {displayFinal !== null && (
                    <p
                      className={`mt-0.5 inline-flex items-center gap-1 text-[11px] font-semibold ${
                        passedKktp ? "text-emerald-700" : "text-amber-700"
                      }`}
                    >
                      {passedKktp && <CheckCircle2 className="size-3" />}
                      {passedKktp ? "Memenuhi KKTP" : "Perlu Penguatan KKTP"}
                    </p>
                  )}
                </div>
              </div>
            </div>

            {/* Component Averages */}
            <div className="grid grid-cols-1 divide-y divide-slate-100 border-b border-slate-200 sm:grid-cols-3 sm:divide-x sm:divide-y-0">
              <div className="px-5 py-3.5">
                <p className="text-[11px] font-semibold text-sky-800">
                  Rata-rata Formatif ({cfg.formatif_weight}%)
                </p>
                <p className="mt-1 text-xl font-bold text-slate-900 tabular-nums">
                  {formatScoreDisplay(fg?.formatif_avg, 2)}
                </p>
              </div>
              <div className="px-5 py-3.5">
                <p className="text-[11px] font-semibold text-indigo-800">
                  Rata-rata Sumatif ({cfg.sumatif_weight}%)
                </p>
                <p className="mt-1 text-xl font-bold text-slate-900 tabular-nums">
                  {formatScoreDisplay(fg?.sumatif_avg, 2)}
                </p>
              </div>
              <div className="px-5 py-3.5">
                <p className="text-[11px] font-semibold text-violet-800">
                  Rata-rata SAS / SAT ({cfg.sas_sat_weight}%)
                </p>
                <p className="mt-1 text-xl font-bold text-slate-900 tabular-nums">
                  {formatScoreDisplay(fg?.sas_sat_avg, 2)}
                </p>
              </div>
            </div>

            {/* Competency Description */}
            <div className="border-b border-slate-200 px-5 py-4">
              <div className="flex items-center gap-1.5 text-xs font-bold text-slate-900">
                <BookOpen className="size-4 text-[#C2410C]" />
                Deskripsi Capaian Kompetensi
              </div>
              {description ? (
                <p className="mt-2 text-sm leading-relaxed text-slate-700">{description}</p>
              ) : (
                <p className="mt-2 text-xs text-slate-500">
                  Deskripsi capaian kompetensi belum disusun oleh guru mata pelajaran.
                </p>
              )}

              {(highestTp || lowestTp) && (
                <div className="mt-3 flex flex-wrap gap-2 text-xs">
                  {highestTp && (
                    <span className="inline-flex items-center gap-1 rounded-lg border border-emerald-200 bg-emerald-50 px-2.5 py-1 font-medium text-emerald-900">
                      <ArrowUpRight className="size-3.5 shrink-0 text-emerald-700" />
                      Menonjol: {highestTp.label}
                    </span>
                  )}
                  {lowestTp && (
                    <span className="inline-flex items-center gap-1 rounded-lg border border-amber-200 bg-amber-50 px-2.5 py-1 font-medium text-amber-950">
                      <ArrowDownRight className="size-3.5 shrink-0 text-amber-700" />
                      Perlu Penguatan: {lowestTp.label}
                    </span>
                  )}
                </div>
              )}
            </div>

            {/* Detailed Scores by Component */}
            <div className="space-y-4 p-5">
              <p className="text-xs font-bold text-slate-900">Rincian Penilaian</p>
              {columns.length === 0 ? (
                <p className="text-xs text-slate-500">
                  Belum ada kolom penilaian yang dipublikasikan.
                </p>
              ) : (
                <div className="space-y-4">
                  {COMPONENT_ORDER.map((comp) => {
                    const compCols = colsByComp[comp];
                    if (compCols.length === 0) return null;
                    return (
                      <div key={comp} className="space-y-2">
                        <span
                          className={`inline-flex rounded-md border px-2 py-0.5 text-[11px] font-bold ${getComponentBadgeStyle(
                            comp,
                          )}`}
                        >
                          {GRADEBOOK_COMPONENT_LABELS[comp]}
                        </span>
                        <div className="divide-y divide-slate-100 rounded-xl border border-slate-200">
                          {compCols.map((col) => {
                            const sc = scoreByColId.get(col.id);
                            const srcLabel =
                              GRADEBOOK_SOURCE_LABELS[col.source_type as GradebookSourceType] ??
                              "Manual";
                            const tp = col.learning_objective_id
                              ? tpById.get(col.learning_objective_id)
                              : undefined;
                            return (
                              <div
                                key={col.id}
                                className="flex flex-wrap items-center justify-between gap-2 px-3.5 py-2.5 text-xs"
                              >
                                <div className="min-w-0">
                                  <div className="flex flex-wrap items-center gap-1.5">
                                    <span className="font-semibold text-slate-900">
                                      {col.title}
                                    </span>
                                    <span className="rounded bg-slate-100 px-1.5 py-0.5 text-[10px] font-semibold text-slate-600">
                                      {srcLabel}
                                    </span>
                                    {!col.is_included_in_final && (
                                      <span className="rounded bg-amber-50 px-1.5 py-0.5 text-[10px] font-medium text-amber-800">
                                        Latihan
                                      </span>
                                    )}
                                  </div>
                                  {tp && (
                                    <p className="mt-0.5 line-clamp-1 text-[11px] text-slate-500">
                                      TP: {tp.label}
                                    </p>
                                  )}
                                </div>

                                <div className="flex items-center gap-2 tabular-nums">
                                  <span className="text-sm font-bold text-slate-900">
                                    {formatScoreDisplay(sc?.raw_score, 2)}
                                  </span>
                                  <span className="text-[11px] text-slate-500">
                                    / {formatScoreDisplay(col.max_score, 2)}
                                  </span>
                                </div>
                              </div>
                            );
                          })}
                        </div>
                      </div>
                    );
                  })}
                </div>
              )}
            </div>
          </section>
        );
      })}
    </div>
  );
}
