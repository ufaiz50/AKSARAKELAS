---
name: systems-analysis-and-root-cause
description: Root-cause analysis of defects, requirement elicitation, technical specification writing, and agent-ready task breakdown for the Aksara Kelas (LMS + E-Raport SD-SMP-SMA) backend, frontend, mobile, and database.
---
# Systems Analysis & Root Cause Analysis

Discipline for turning a vague complaint or feature wish into a decision-ready technical brief that other agents can execute without guessing.

## 1. Evidence Discipline (non-negotiable)
- Every claim must be traceable to `path/to/file.ext:line`. No "probably" without an `ASSUMPTION:` label.
- Order of evidence: runtime log / stack trace → failing test → request/response shape → code path → schema. Prefer the cheapest artifact that proves the point.
- Distinguish **symptom** (what the user sees), **fault** (the wrong value/state), and **cause** (why the code produced it). Never report a symptom as a root cause.
- Reproduce mentally along the real path: UI event → hook/service → HTTP call → router → middleware/auth → handler → service → repository → SQL → response mapping → render. Name the exact layer where behavior first diverges.
- If a claim needs the app running or a DB write to confirm, stop and tell PM what reproduction is needed. Do not mutate data.

## 2. Bug RCA Playbook
1. **Frame**: expected vs actual, in one sentence each; affected role and tenant.
2. **Scope the surface**: search by route path, handler name, component name, error string, and table/column. Build a candidate list of 3–7 files.
3. **Narrow**: read the candidate files fully. Follow interfaces and callers. Note middleware order (auth, tenant scoping, validation) before the handler.
4. **Classify the defect**:
   - Contract mismatch (FE sends/expects different shape than API).
   - Missing/incorrect tenant or role check (`school_id`, `academic_year_id`, ownership).
   - State-machine violation (mutating a `finalized`/`locked` record; missing `423`).
   - Data-model flaw (nullable column, wrong type, missing unique/index, timezone/date handling).
   - Concurrency/idempotency (double submit, lost update, race on finalize).
   - Boundary/validation (empty list, 0 rows, pagination off-by-one, unicode/long text).
   - Environment/infra (migration not applied, env var, container, CORS, proxy body limit).
5. **Five Whys** on the fault until you reach a code or schema fact.
6. **Confirm by counterfactual**: "If line X were Y, the symptom would disappear because ...". If you cannot state that, confidence is not High.
7. **Rank hypotheses** when evidence is incomplete, and give PM the single cheapest experiment to separate them.

## 3. Feature Requirement Playbook
1. **Jobs-to-be-done**: who (`super_admin`, `admin`, `kepsek`, `wali_kelas`, `guru_mapel`, `siswa`, `orang_tua`) and what decision the feature supports.
2. **Current workaround** and why it is insufficient. If there is none, question the feature.
3. **Functional requirements** `FR-n` with Given/When/Then. One behavior per criterion. Include the unhappy paths explicitly.
4. **State model**: draft → complete → finalized/locked → unlocked(admin). Say which transitions the feature touches and what `audit_logs` row is required.
5. **Data**: table/column/index/constraint changes, nullability, backfill, idempotent up + down migration. Flag irreversible migrations loudly.
6. **API contract**: method, path, auth/role, tenant scoping, request/response JSON, status codes (including `404` for cross-tenant, `422` for incomplete, `423` for locked), idempotency key, pagination, sorting, filters.
7. **UI contract**: route, component, states (loading / empty / error / locked / offline), keyboard behavior, autosave indicator, print behavior, responsive breakpoints.
8. **Non-functional**: p95 latency for bulk 1000+ rows, payload size, cache invalidation, UU PDP minimization, photo access via presigned URL, A4/F4 print fidelity, accessibility.
9. **Explicit out-of-scope**. Ambiguity that survives this section becomes a question to PM, not an assumption.

## 4. Mandatory Cross-Checks (Aksara Kelas LMS + E-Raport specific)
Run these against every analysis; put results in the report even when "no impact":
- **Tenant isolation**: does every new/changed query filter by authenticated `school_id`? Can a crafted UUID from another school reach this code?
- **Role/permission & ownership**: which of `super_admin` / `admin` / `kepsek` / `wali_kelas` / `guru_mapel` / `siswa` / `orang_tua` may call it, and is that (plus class/subject/child ownership) enforced server-side?
- **Gradebook & LMS integrity**: does the change affect weighted gradebook math (Formatif/Tugas, Sumatif, SAS/SAT), assignment deadlines, CBT timers, or answer-key exposure?
- **Locked reports**: can this path mutate a finalized report or gradebook sync into it? Does it return `423` and write `audit_logs`?
- **Student privacy (UU PDP)**: does any response, log, export, or external AI call carry student PII or a public file/photo URL?
- **Bulk/performance**: N+1 risk, missing composite index, unbounded query, sync work that belongs in a worker.
- **Print/PDF**: does the change alter snapshot content? Finalized prints must read the SHA-256 snapshot, never live tables.
- **Data migration**: is the change safe to deploy before/after the code (expand → migrate → contract)?

## 5. Solution Design
- Always give: **minimal safe fix** first, then the **structural fix** if they differ. State the cost of deferring the structural one.
- Reject solutions that widen tenant scope, weaken lock semantics, or add an unbounded loop/query. Say so explicitly.
- For each option: files touched, migration needed (y/n), API/behavior breaking (y/n), test effort, rollout risk.
- Define **Definition of Done** as verifiable checks, not adjectives.

## 6. Task Breakdown for Other Agents
- One task per agent, sized to a single reviewable change. Order by dependency; mark tasks that can run in parallel.
- Backend task: endpoints, handler/service/repo files, migration, validation, error codes, tests.
- Frontend task: route, components, hooks, query keys, cache invalidation, states, tests.
- QA task: exact scenarios, fixtures, negative cases, lock/tenant assertions.
- Security task: specific threat (IDOR path, PII field, upload endpoint) and expected control.
- DevOps task: only when env, container, backup, or proxy behavior changes.
- Use the repository handover contract from the Analysis Report format in `.opencode/agents/systems-analyst.md` and phase planning in `docs/ROADMAP_AKSARAKELAS.md`.

## 7. Report Quality Bar
- Lead with the answer: type, summary, confidence, affected layers.
- Findings are numbered and evidence-backed; no code dumps longer than ~15 lines.
- Every recommendation has a tradeoff. Every acceptance criterion is testable.
- Call out what you did **not** verify and what would raise confidence.
- Keep it relayable: PM forwards it verbatim, so no "as discussed above", no dangling pronouns.
