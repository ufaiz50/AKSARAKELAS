---
name: print-and-pdf-layout
description: Precision CSS print media stylesheets, pagination control, and SD-SMP-SMA report card layout fidelity for A4 and F4 formats.
---
# Precision Print & PDF Styling for Official School Reports (SD–SMP–SMA)

Official SD–SMP–SMA report cards (Kurikulum Merdeka Fase A–F) must strictly adhere to national Kemendikbudristek / Kemenag formatting standards when printed on physical paper or exported as PDF.

## 1. Page Geometry & Dimension Rules
- Target standard paper sizes: A4 (`210mm x 297mm`) or F4 / Folio (`215mm x 330mm`).
- Set explicit `@page` margins:
  ```css
  @page {
    size: A4 portrait;
    margin: 15mm 15mm 15mm 15mm;
  }
  ```

## 2. Pagination & Multi-Page Table Safeguards
- SD–SMP–SMA reports contain 10–18 Mata Pelajaran rows with multi-line Deskripsi Capaian Kompetensi that often span 2–3 pages:
  - Repeat table headers cleanly across page breaks (`thead { display: table-header-group; }`).
  - Prevent individual subject rows, extracurricular rows, or signature blocks from splitting mid-row: `tr, .signature-block, .summary-box { break-inside: avoid; page-break-inside: avoid; }`.
  - Use `break-before: page;` for major chapters: Sampul (Cover), Identitas Sekolah & Siswa, Laporan Hasil Belajar Intrakurikuler, Laporan Proyek P5 / Kokurikuler, and Lampiran.
- Clean print styles:
  - Hide navigation bars, sidebars, filters, action buttons, and toast notifications using `@media print { .no-print { display: none !important; } }`.
  - Force table header shading and borders to print accurately: `print-color-adjust: exact; -webkit-print-color-adjust: exact;`.
  - Anchor optional per-school logo watermarks strictly inside each page container so screen previews never drift on scroll.

## 3. High-DPI Institutional Assets & Conditional NIP
- School logos, headmaster/homeroom signatures, and official stamps must use SVG or high-resolution PNG (>= 300 DPI).
- Render NIP/NUPTK lines conditionally only when populated so private schools without civil-servant NIPs maintain clean signature alignment.
