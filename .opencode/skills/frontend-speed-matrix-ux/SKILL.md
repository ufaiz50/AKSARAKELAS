---
name: frontend-speed-matrix-ux
description: Best practices for high-speed SD-SMP-SMA classroom gradebook matrices, keyboard shortcuts, weighted score previews, autosave indicators, and optimistic UI updates.
---
# High-Speed Gradebook Matrix UX & Form State (SD–SMP–SMA)

Teachers (`guru_mapel` and `wali_kelas`) grade 30–40 students per Rombel across multiple Formatif, Sumatif, and SAS/SAT assessments every semester. Slow or mouse-heavy spreadsheets cause severe friction. Apply these standards:

## 1. Keyboard Navigation & Fast Numeric Input
- **Grid Traversal**: Support full spreadsheet-style keyboard navigation (`ArrowUp`, `ArrowDown`, `ArrowLeft`, `ArrowRight`, `Tab`, `Shift+Tab`, `Enter`) across matrix cells.
- **Fast Score Entry**:
  - Direct numeric entry (`0–100`) with strict validation and `tabular-nums` alignment.
  - `Enter` commits current cell and advances focus to the next student in the same assessment column.
  - `Escape` cancels in-progress cell edit and restores previous committed value.
  - Support bulk paste from Excel/Google Sheets column clipboard into selected student rows with instant row-count and range (`0–100`) validation.
- **Live Weighted Calculation Preview**: Recompute student Formatif average, Sumatif average, final weighted score, and predicate badge immediately in UI as cells change.

## 2. Robust Autosave & Status Transparency
- **Debounced / Blur Mutations**: Save cleanly on cell blur, `Enter`/arrow move, or 300ms–500ms debounce, batching concurrent edits where supported.
- **Unambiguous Status Indicator**:
  - `Idle / Saved`: Subtle checkmark + *"Tersimpan"*.
  - `Saving`: Spinner + *"Menyimpan..."*.
  - `Error`: Distinct rose highlight + instant *"Coba Lagi"* retry action.
  - `Locked`: Slate lock badge + *"Rapor Final (Terkunci)"* disabling inputs cleanly.
- **Prevent Accidental Navigation**: Warn teachers via `beforeunload` if unsaved mutations remain in flight.

## 3. Optimistic UI Updates & Large Roster Performance
- Update cell and summary state immediately; roll back smoothly with an actionable toast if the backend returns an error, `402` (subscription expired), or `423 Locked`.
- Keep sticky student-name column (`sticky left-0`) and sticky assessment headers (`sticky top-0`) responsive for 40+ students x 20+ assessment columns without jank.
