import { getEntityId } from "@/types/api";
import type { SubjectItem } from "@/types/subject";
import { subjectLabel } from "@/types/subject";
import type {
  GradebookColumn,
  GradebookComponent,
  GradebookWeightConfig,
} from "@/types/gradebook";

export function roundHalfUpInt(val: number): number {
  if (!Number.isFinite(val)) return 0;
  return Math.floor(val + 0.5 + 1e-9);
}

export function roundHalfUp2DP(val: number): number {
  if (!Number.isFinite(val)) return 0;
  return Math.floor(val * 100.0 + 0.5 + 1e-9) / 100.0;
}

export function normalizeScore(rawScore: number, maxScore: number): number {
  if (!Number.isFinite(rawScore) || !Number.isFinite(maxScore) || maxScore <= 0) {
    return 0;
  }
  const norm = Math.max(0, Math.min(100, (rawScore / maxScore) * 100.0));
  return roundHalfUp2DP(norm);
}

export function computePredicate(score: number, kktpInput: number): string {
  const kktp = kktpInput > 0 ? kktpInput : 75;
  if (score >= 90) return "A";
  if (kktp <= 80) {
    if (score >= 80) return "B";
    if (score >= kktp) return "C";
    return "D";
  }
  if (score >= kktp) return "B";
  if (score >= 70) return "C";
  return "D";
}

export type ComputedStudentPreview = {
  formatifAvg: number | null;
  sumatifAvg: number | null;
  sasSatAvg: number | null;
  finalScore: number | null;
  finalScoreRounded: number | null;
  displayFinalScore: number | null;
  predicate: string | null;
  incompleteComponents: GradebookComponent[];
  renormalized: boolean;
};

/**
 * Mirrors backend `computeStudentWeightedGrade` in `gradebook.go` so teachers see
 * instantaneous weighted-final score previews while typing or pasting scores.
 */
export function computeStudentWeightedPreview(
  config: GradebookWeightConfig,
  columns: GradebookColumn[],
  rawScoreByColumnId: ReadonlyMap<string, number | null>,
): ComputedStudentPreview {
  const accums: Record<
    GradebookComponent,
    { weightedSum: number; weightTotal: number; count: number }
  > = {
    formatif: { weightedSum: 0, weightTotal: 0, count: 0 },
    sumatif: { weightedSum: 0, weightTotal: 0, count: 0 },
    sas_sat: { weightedSum: 0, weightTotal: 0, count: 0 },
  };

  for (const col of columns) {
    if (!col.is_included_in_final) continue;
    const acc = accums[col.component];
    if (!acc) continue;
    const raw = rawScoreByColumnId.get(col.id);
    if (raw === undefined || raw === null || !Number.isFinite(raw)) continue;
    const norm = normalizeScore(raw, col.max_score);
    const weight = col.column_weight > 0 ? col.column_weight : 1;
    acc.weightedSum += norm * weight;
    acc.weightTotal += weight;
    acc.count += 1;
  }

  const exactAvg: Partial<Record<GradebookComponent, number>> = {};
  const roundedAvg: Partial<Record<GradebookComponent, number>> = {};
  const components: GradebookComponent[] = ["formatif", "sumatif", "sas_sat"];

  for (const comp of components) {
    const acc = accums[comp];
    if (acc.count > 0 && acc.weightTotal > 0) {
      const exact = acc.weightedSum / acc.weightTotal;
      exactAvg[comp] = exact;
      roundedAvg[comp] = roundHalfUp2DP(exact);
    }
  }

  const compWeights: Array<{ comp: GradebookComponent; weight: number }> = [
    { comp: "formatif", weight: config.formatif_weight },
    { comp: "sumatif", weight: config.sumatif_weight },
    { comp: "sas_sat", weight: config.sas_sat_weight },
  ];

  const incomplete: GradebookComponent[] = [];
  let activeWeightSum = 0;
  let weightedScoreSum = 0;

  for (const cw of compWeights) {
    if (cw.weight <= 0) continue;
    const avg = exactAvg[cw.comp];
    if (avg === undefined) {
      incomplete.push(cw.comp);
      continue;
    }
    activeWeightSum += cw.weight;
    weightedScoreSum += avg * cw.weight;
  }

  let finalScore: number | null = null;
  let finalScoreRounded: number | null = null;
  let displayFinalScore: number | null = null;
  let predicate: string | null = null;

  if (activeWeightSum > 0) {
    const rawFinal = weightedScoreSum / activeWeightSum;
    finalScore = roundHalfUp2DP(rawFinal);
    finalScoreRounded = roundHalfUpInt(rawFinal);
    const is2DP = config.rounding_mode === "half_up_2dp";
    displayFinalScore = is2DP ? finalScore : finalScoreRounded;
    predicate = computePredicate(displayFinalScore, config.kktp_threshold);
  }

  return {
    formatifAvg: roundedAvg.formatif ?? null,
    sumatifAvg: roundedAvg.sumatif ?? null,
    sasSatAvg: roundedAvg.sas_sat ?? null,
    finalScore,
    finalScoreRounded,
    displayFinalScore,
    predicate,
    incompleteComponents: incomplete,
    renormalized: activeWeightSum > 0 && activeWeightSum < 100,
  };
}

export function formatScoreDisplay(
  value: number | null | undefined,
  decimals: 0 | 2 = 2,
): string {
  if (value === null || value === undefined || !Number.isFinite(value)) {
    return "—";
  }
  if (decimals === 0) {
    return String(roundHalfUpInt(value));
  }
  const rounded = roundHalfUp2DP(value);
  return Number.isInteger(rounded) ? String(rounded) : rounded.toFixed(2).replace(/\.?0+$/, "");
}

export function formatRawInput(value: number | null | undefined): string {
  if (value === null || value === undefined || !Number.isFinite(value)) return "";
  const rounded = roundHalfUp2DP(value);
  return Number.isInteger(rounded) ? String(rounded) : String(rounded);
}

/**
 * Parses Indonesian/English numeric cell input (accepts "85,5" or "85.5").
 * Returns `{ empty: true }` for blank string, `{ valid: true, value }` for valid number,
 * or `{ valid: false }` if non-numeric.
 */
export function parseScoreText(
  raw: string,
): { kind: "empty" } | { kind: "number"; value: number } | { kind: "invalid" } {
  const trimmed = raw.trim();
  if (trimmed === "" || trimmed === "-" || trimmed === "—") {
    return { kind: "empty" };
  }
  const normalized = trimmed.replace(",", ".");
  if (!/^-?\d+(\.\d+)?$/.test(normalized)) {
    return { kind: "invalid" };
  }
  const num = Number(normalized);
  if (!Number.isFinite(num)) {
    return { kind: "invalid" };
  }
  return { kind: "number", value: roundHalfUp2DP(num) };
}

/**
 * Parses clipboard text from Excel / Google Sheets (tab-separated columns, newline-separated rows).
 */
export function parseClipboardMatrix(rawText: string): string[][] {
  const normalized = rawText.replace(/\r\n/g, "\n").replace(/\r/g, "\n");
  const lines = normalized.split("\n");
  while (lines.length > 0 && lines[lines.length - 1] === "") {
    lines.pop();
  }
  return lines.map((line) => line.split("\t").map((cell) => cell.trim()));
}

export function getPredicateBadgeStyle(predicate: string | null | undefined): string {
  switch ((predicate ?? "").toUpperCase()) {
    case "A":
      return "border-emerald-200 bg-emerald-50 text-emerald-800";
    case "B":
      return "border-sky-200 bg-sky-50 text-sky-800";
    case "C":
      return "border-amber-200 bg-amber-50 text-amber-900";
    case "D":
      return "border-rose-200 bg-rose-50 text-rose-800";
    default:
      return "border-slate-200 bg-slate-50 text-slate-500";
  }
}

export function getComponentBadgeStyle(component: GradebookComponent): string {
  switch (component) {
    case "formatif":
      return "border-sky-200 bg-sky-50 text-sky-800";
    case "sumatif":
      return "border-indigo-200 bg-indigo-50 text-indigo-800";
    case "sas_sat":
      return "border-violet-200 bg-violet-50 text-violet-800";
  }
}

export type LearningObjectiveOption = {
  id: string;
  title: string;
  code?: string;
  label: string;
  orderNo: number;
};

export function flattenSubjectTree(items: SubjectItem[]): SubjectItem[] {
  const flat: SubjectItem[] = [];
  const walk = (nodes: SubjectItem[]) => {
    for (const node of nodes) {
      flat.push(node);
      if (Array.isArray(node.children) && node.children.length > 0) {
        walk(node.children);
      }
    }
  };
  walk(items);
  return flat;
}

/**
 * Extracts Tujuan Pembelajaran (TP) options scoped to a specific subject subtree
 * when `subjectId` is provided, falling back to all school TPs if the subject has
 * no nested children yet. Also returns a full `id -> LearningObjectiveOption` map
 * for resolving TP chips cleanly across the matrix and competency drawer.
 */
export function buildLearningObjectiveCatalog(
  subjects: SubjectItem[],
  subjectId?: string | null,
): {
  options: LearningObjectiveOption[];
  byId: Map<string, LearningObjectiveOption>;
} {
  const flat = flattenSubjectTree(subjects);
  const byId = new Map<string, LearningObjectiveOption>();
  const childrenByParent = new Map<string, SubjectItem[]>();

  for (const node of flat) {
    const id = getEntityId(node);
    if (!id) continue;
    const title = subjectLabel(node);
    const code = node.code?.trim() || undefined;
    const label = code ? `${code} — ${title}` : title;
    if (!byId.has(id)) {
      byId.set(id, {
        id,
        title,
        code,
        label,
        orderNo: node.order_no ?? 0,
      });
    }
    if (node.parent_id) {
      const pid = String(node.parent_id);
      const list = childrenByParent.get(pid) ?? [];
      list.push(node);
      childrenByParent.set(pid, list);
    }
  }

  const sortOptions = (arr: LearningObjectiveOption[]) =>
    arr.sort((a, b) => a.orderNo - b.orderNo || a.label.localeCompare(b.label, "id"));

  const isTpNode = (node: SubjectItem): boolean =>
    node.node_type === "learning_objective" ||
    node.node_type === "indicator" ||
    Boolean(node.parent_id);

  // If subjectId provided, walk its descendants first
  if (subjectId) {
    const descendantIds = new Set<string>();
    const visited = new Set<string>();
    const collectSubtree = (parentId: string) => {
      if (visited.has(parentId)) return;
      visited.add(parentId);
      const kids = childrenByParent.get(parentId) ?? [];
      for (const kid of kids) {
        const kidId = getEntityId(kid);
        if (!kidId) continue;
        descendantIds.add(kidId);
        collectSubtree(kidId);
      }
      // Also check direct embedded children on matching node
      const self = flat.find((n) => getEntityId(n) === parentId);
      if (self?.children?.length) {
        for (const ch of self.children) {
          const cid = getEntityId(ch);
          if (!cid) continue;
          descendantIds.add(cid);
          collectSubtree(cid);
        }
      }
    };
    collectSubtree(subjectId);

    if (descendantIds.size > 0) {
      const scoped: LearningObjectiveOption[] = [];
      for (const id of descendantIds) {
        const opt = byId.get(id);
        if (opt) scoped.push(opt);
      }
      return { options: sortOptions(scoped), byId };
    }
  }

  const allTps: LearningObjectiveOption[] = [];
  const seen = new Set<string>();
  for (const node of flat) {
    const id = getEntityId(node);
    if (!id || seen.has(id) || !isTpNode(node)) continue;
    seen.add(id);
    const opt = byId.get(id);
    if (opt) allTps.push(opt);
  }
  return { options: sortOptions(allTps), byId };
}
