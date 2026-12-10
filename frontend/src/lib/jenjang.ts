export type Jenjang = "SD" | "SMP" | "SMA";
export type Fase = "A" | "B" | "C" | "D" | "E" | "F";
export type SubjectGroup =
  | "wajib"
  | "pilihan"
  | "muatan_lokal"
  | "kokurikuler"
  | "ekstrakurikuler"
  | "legacy";

export const JENJANG_OPTIONS: ReadonlyArray<{
  value: Jenjang;
  label: string;
  shortLabel: string;
  fases: readonly Fase[];
  grades: readonly number[];
  faseSummary: string;
}> = [
  {
    value: "SD",
    label: "SD / MI (Sekolah Dasar)",
    shortLabel: "SD",
    fases: ["A", "B", "C"],
    grades: [1, 2, 3, 4, 5, 6],
    faseSummary: "SD: Fase A–C (Kelas 1–6)",
  },
  {
    value: "SMP",
    label: "SMP / MTs (Sekolah Menengah Pertama)",
    shortLabel: "SMP",
    fases: ["D"],
    grades: [7, 8, 9],
    faseSummary: "SMP: Fase D (Kelas 7–9)",
  },
  {
    value: "SMA",
    label: "SMA / MA (Sekolah Menengah Atas)",
    shortLabel: "SMA",
    fases: ["E", "F"],
    grades: [10, 11, 12],
    faseSummary: "SMA: Fase E–F (Kelas 10–12)",
  },
] as const;

export const UNIT_TYPE_OPTIONS: ReadonlyArray<{ value: string; label: string; jenjang?: Jenjang }> = [
  { value: "SD", label: "SD (Sekolah Dasar)", jenjang: "SD" },
  { value: "MI", label: "MI (Madrasah Ibtidaiyah)", jenjang: "SD" },
  { value: "SMP", label: "SMP (Sekolah Menengah Pertama)", jenjang: "SMP" },
  { value: "MTs", label: "MTs (Madrasah Tsanawiyah)", jenjang: "SMP" },
  { value: "SMA", label: "SMA (Sekolah Menengah Atas)", jenjang: "SMA" },
  { value: "MA", label: "MA (Madrasah Aliyah)", jenjang: "SMA" },
  { value: "SMK", label: "SMK (Sekolah Menengah Kejuruan)", jenjang: "SMA" },
] as const;

export const SUBJECT_GROUP_OPTIONS: ReadonlyArray<{
  value: SubjectGroup;
  label: string;
  badgeClass: string;
}> = [
  { value: "wajib", label: "Wajib", badgeClass: "bg-indigo-50 text-indigo-800 border-indigo-200" },
  { value: "pilihan", label: "Pilihan", badgeClass: "bg-sky-50 text-sky-800 border-sky-200" },
  {
    value: "muatan_lokal",
    label: "Muatan Lokal",
    badgeClass: "bg-amber-50 text-amber-900 border-amber-200",
  },
  {
    value: "kokurikuler",
    label: "Kokurikuler (P5)",
    badgeClass: "bg-emerald-50 text-emerald-800 border-emerald-200",
  },
  {
    value: "ekstrakurikuler",
    label: "Ekstrakurikuler",
    badgeClass: "bg-violet-50 text-violet-800 border-violet-200",
  },
] as const;

export const ALL_FASES: readonly Fase[] = ["A", "B", "C", "D", "E", "F"] as const;

export function normalizeJenjang(raw?: string | null): Jenjang | null {
  if (!raw) return null;
  const upper = raw.trim().toUpperCase();
  if (upper === "SD" || upper === "SMP" || upper === "SMA") return upper;
  return null;
}

export function inferJenjangFromUnitType(unitType?: string | null): Jenjang | null {
  if (!unitType) return null;
  const upper = unitType.trim().toUpperCase();
  if (upper === "SD" || upper === "MI") return "SD";
  if (upper === "SMP" || upper === "MTS") return "SMP";
  if (upper === "SMA" || upper === "MA" || upper === "SMK") return "SMA";
  return null;
}

export function isSdSmpSma(jenjang?: string | null): boolean {
  return normalizeJenjang(jenjang) !== null;
}

export function getSupportedGradeLevels(jenjang?: string | null): number[] {
  const norm = normalizeJenjang(jenjang);
  if (norm === "SD") return [1, 2, 3, 4, 5, 6];
  if (norm === "SMP") return [7, 8, 9];
  if (norm === "SMA") return [10, 11, 12];
  return [1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12];
}

export function getSupportedFases(jenjang?: string | null): Fase[] {
  const norm = normalizeJenjang(jenjang);
  if (norm === "SD") return ["A", "B", "C"];
  if (norm === "SMP") return ["D"];
  if (norm === "SMA") return ["E", "F"];
  return ["A", "B", "C", "D", "E", "F"];
}

export function gradeLevelToFase(gradeLevel?: number | null): Fase | null {
  if (gradeLevel == null || !Number.isInteger(gradeLevel)) return null;
  if (gradeLevel >= 1 && gradeLevel <= 2) return "A";
  if (gradeLevel >= 3 && gradeLevel <= 4) return "B";
  if (gradeLevel >= 5 && gradeLevel <= 6) return "C";
  if (gradeLevel >= 7 && gradeLevel <= 9) return "D";
  if (gradeLevel === 10) return "E";
  if (gradeLevel >= 11 && gradeLevel <= 12) return "F";
  return null;
}

export function getJenjangSummary(jenjang?: string | null): string {
  const norm = normalizeJenjang(jenjang);
  const found = JENJANG_OPTIONS.find((item) => item.value === norm);
  return found ? found.faseSummary : "Kurikulum Merdeka (Fase A–F)";
}

export function getSubjectGroupMeta(group?: string | null) {
  const key = (group ?? "").trim().toLowerCase();
  const found = SUBJECT_GROUP_OPTIONS.find((item) => item.value === key);
  if (found) return found;
  if (key === "legacy") {
    return {
      value: "legacy" as SubjectGroup,
      label: "Legacy",
      badgeClass: "bg-slate-100 text-slate-600 border-slate-200",
    };
  }
  return SUBJECT_GROUP_OPTIONS[0];
}

export const DAY_OF_WEEK_OPTIONS: ReadonlyArray<{ value: number; label: string; short: string }> = [
  { value: 1, label: "Senin", short: "Sen" },
  { value: 2, label: "Selasa", short: "Sel" },
  { value: 3, label: "Rabu", short: "Rab" },
  { value: 4, label: "Kamis", short: "Kam" },
  { value: 5, label: "Jumat", short: "Jum" },
  { value: 6, label: "Sabtu", short: "Sab" },
] as const;

export function getDayLabel(dayOfWeek: number): string {
  const found = DAY_OF_WEEK_OPTIONS.find((d) => d.value === dayOfWeek);
  if (found) return found.label;
  if (dayOfWeek === 7) return "Minggu";
  return `Hari ${dayOfWeek}`;
}

export function formatScheduleClock(raw?: string | null): string {
  if (!raw) return "--:--";
  const parts = raw.trim().split(":");
  if (parts.length >= 2) {
    return `${parts[0].padStart(2, "0")}:${parts[1].padStart(2, "0")}`;
  }
  return raw;
}

export function getTodayIsoDayOfWeek(): number {
  const day = new Date().getDay(); // 0=Sun, 1=Mon..6=Sat
  return day === 0 ? 7 : day;
}
