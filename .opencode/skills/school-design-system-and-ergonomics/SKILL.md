---
name: school-design-system-and-ergonomics
description: SD-SMP-SMA school LMS and E-Raport UI/UX design system, clear academic color psychology, tabular typography hierarchy, and multi-role ergonomics for teachers, students, and parents.
---
# School Design System & Multi-Role Ergonomics (SD–SMP–SMA)

**Aksara Kelas** serves diverse school roles daily: Guru Mapel grading multi-class matrices, Wali Kelas reviewing semester reports, school admins managing Rombel and schedules, students completing assignments and timed CBT quizzes, and parents tracking academic progress. Interfaces must be calm, legible, high-contrast, and fatigue-free across laptops, tablets, and smartphones.

## 1. Academic Color Psychology & Palette Hierarchy
- **Primary / Action**: Deep Indigo (`#4338CA` / `indigo-600`) or Emerald Academic (`#059669` / `emerald-600`). Communicates clarity, trust, and focus without visual noise.
- **Competency & Achievement Badges (SD–SMP–SMA Numeric / Predicate Scale)**:
  - **Sangat Baik (A / >= 90)**: Crisp Emerald (`bg-emerald-50 text-emerald-700 ring-emerald-200`).
  - **Baik (B / 80–89)**: Calm Sky / Indigo (`bg-sky-50 text-sky-700 ring-sky-200`).
  - **Cukup (C / 70–79)**: Warm Amber (`bg-amber-50 text-amber-700 ring-amber-200`).
  - **Perlu Bimbingan (D / < 70)**: Soft Rose (`bg-rose-50 text-rose-700 ring-rose-200`) — clear actionable cue without harsh neon red.
- **LMS Workflow Status Pills**:
  - **Terkumpul / Selesai**: Emerald-50 / Emerald-700.
  - **Menunggu Penilaian / Sedang Berlangsung**: Sky-50 / Sky-700.
  - **Terlambat / Mendekati Tenggat**: Amber-50 / Amber-700.
  - **Terkunci (Finalized / 423)**: Slate-100 / Slate-700 with lock icon.
- **Surfaces & Borders**: Clean neutral canvas (`bg-slate-50/60`, cards `bg-white`), crisp subtle borders (`border-slate-200/80` or `ring-1 ring-slate-100`), WCAG AA minimum 4.5:1 text contrast.

## 2. Typography & Tabular Hierarchy
- **Font Selection**: High-legibility humanist sans-serif (`Plus Jakarta Sans` or `Inter`), paired with `tabular-nums` (`font-variant-numeric: tabular-nums`) on every gradebook score, percentage, attendance count, and CBT countdown timer.
- **Type Scale**:
  - Page Titles: `text-2xl font-bold tracking-tight text-slate-900`.
  - Subheaders / Context (Rombel · Mapel · Fase): `text-sm font-normal text-slate-500`.
  - Section Labels: `text-xs font-semibold uppercase tracking-wider text-slate-400`.
  - Table Cells & Scores: `text-sm font-medium text-slate-800 tabular-nums`.
  - Metadata Chips (NISN, Tenggat, Bobot): `text-xs font-medium text-slate-600`.

## 3. Multi-Role Ergonomics & Screen Real Estate
- **Teacher Laptops (13–14" / 1366x768) & Tablets**:
  - Sticky student-name column (`sticky left-0`) and sticky assessment headers (`sticky top-0 bg-white/95 backdrop-blur z-10`) in wide multi-assessment gradebooks.
  - Comfortable row density (`py-2.5 px-3`) with quick filters by Rombel, Mata Pelajaran, status kelengkapan, and search.
  - Split-pane / slide-over drawers for reviewing student assignment submissions or editing Deskripsi Capaian Kompetensi without losing roster context.
- **Student & Parent Mobile Ergonomics (360px+)**:
  - Zero horizontal scroll on dashboards, assignment lists, CBT exam runners, and report card lists.
  - Touch targets >= `44x44px` (Web) / `48x48dp` (Flutter).
  - Distraction-free CBT mode: hides secondary navigation chrome, pins countdown timer + question palette cleanly, and surfaces explicit autosave / connectivity feedback.

## 4. Micro-Interactions, States & Feedback
- Smooth transitions (`transition-all duration-150 ease-in-out`) with `prefers-reduced-motion` support.
- Skeleton loaders (`animate-pulse`) matching real card/table geometry to avoid layout shift.
- Actionable empty states with role-appropriate CTAs (e.g. "Buat Materi Pertama", "Tambah Penugasan").
- Unambiguous toasts: green check for autosaves, amber for deadline/draft notices, rose with retry action for failed saves or `423 Locked` alerts.
