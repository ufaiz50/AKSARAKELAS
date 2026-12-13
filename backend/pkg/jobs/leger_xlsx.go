package jobs

import (
	"archive/zip"
	"bufio"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
)

// LegerSubject describes a subject column in the class Leger Nilai workbook.
type LegerSubject struct {
	ID    string
	Code  string
	Title string
}

// LegerStudentRow holds a single student's grades, attendance, and optional
// Semester 2 promotion/graduation decision for the Leger Nilai workbook.
type LegerStudentRow struct {
	No                int
	StudentID         string
	NIS               string
	NISN              string
	StudentName       string
	SubjectScores     map[string]*float64
	SickDays          int
	PermissionDays    int
	AbsentDays        int
	PromotionDecision string
}

// LegerWorkbookInput contains all metadata and rows needed to render an OOXML
// .xlsx Leger Nilai workbook using only Go standard library packages.
type LegerWorkbookInput struct {
	SchoolName      string
	SchoolNPSN      string
	ClassName       string
	GradeLevel      int
	Fase            string
	AcademicYear    string
	Semester        int
	HomeroomTeacher string
	Subjects        []LegerSubject
	Rows            []LegerStudentRow
}

// SanitizeExcelString defends against CSV/Excel Formula Injection (CWE-1236)
// and strips illegal XML 1.0 control characters. If the raw or whitespace-trimmed
// value starts with '=', '+', '-', '@', '\t', or '\r', it is prefixed with "'".
func SanitizeExcelString(raw string) string {
	if raw == "" {
		return ""
	}
	// Strip XML 1.0 disallowed control chars while preserving \t, \n, \r
	var cleaned strings.Builder
	cleaned.Grow(len(raw))
	for _, r := range raw {
		if r == 0x09 || r == 0x0A || r == 0x0D || r >= 0x20 {
			cleaned.WriteRune(r)
		}
	}
	s := cleaned.String()
	if s == "" {
		return ""
	}

	startsDangerous := func(v string) bool {
		if v == "" {
			return false
		}
		switch v[0] {
		case '=', '+', '-', '@', '\t', '\r':
			return true
		default:
			return false
		}
	}

	if startsDangerous(s) || startsDangerous(strings.TrimLeft(s, " \t\r\n")) {
		return "'" + s
	}
	return s
}

// ColumnName converts a 1-based column index into an Excel column reference
// (1 -> "A", 26 -> "Z", 27 -> "AA").
func ColumnName(idx int) string {
	if idx <= 0 {
		return "A"
	}
	var rev []byte
	for idx > 0 {
		idx--
		rev = append(rev, byte('A'+(idx%26)))
		idx /= 26
	}
	for i, j := 0, len(rev)-1; i < j; i, j = i+1, j-1 {
		rev[i], rev[j] = rev[j], rev[i]
	}
	return string(rev)
}

// xmlEscape escapes element text content (apostrophes and quotes are legal in
// XML text nodes, so the Excel formula-defense prefix "'" stays human-readable).
func xmlEscape(s string) string {
	return xmlTextReplacer.Replace(s)
}

var xmlTextReplacer = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

func formatFloatCompact(v float64) string {
	r := round2(v)
	if math.Abs(r-math.Round(r)) < 1e-9 {
		return strconv.FormatInt(int64(math.Round(r)), 10)
	}
	return strconv.FormatFloat(r, 'f', 2, 64)
}

func writeStringCell(w *bufio.Writer, colIdx, rowIdx int, style int, raw string) {
	ref := ColumnName(colIdx) + strconv.Itoa(rowIdx)
	safe := xmlEscape(SanitizeExcelString(raw))
	_, _ = fmt.Fprintf(w, `<c r="%s" s="%d" t="inlineStr"><is><t xml:space="preserve">%s</t></is></c>`, ref, style, safe)
}

// writeLiteralCell writes a trusted constant (never user input) without the
// formula-injection prefix, e.g. the "-" placeholder for missing scores.
func writeLiteralCell(w *bufio.Writer, colIdx, rowIdx int, style int, literal string) {
	ref := ColumnName(colIdx) + strconv.Itoa(rowIdx)
	_, _ = fmt.Fprintf(w, `<c r="%s" s="%d" t="inlineStr"><is><t xml:space="preserve">%s</t></is></c>`, ref, style, xmlEscape(literal))
}

func writeNumberCell(w *bufio.Writer, colIdx, rowIdx int, style int, numStr string) {
	ref := ColumnName(colIdx) + strconv.Itoa(rowIdx)
	_, _ = fmt.Fprintf(w, `<c r="%s" s="%d" t="n"><v>%s</v></c>`, ref, style, numStr)
}

func semesterLabelID(sem int) string {
	if sem == 1 {
		return "1 (Ganjil)"
	}
	if sem == 2 {
		return "2 (Genap)"
	}
	return strconv.Itoa(sem)
}

func subjectHeaderLabel(s LegerSubject) string {
	code := strings.TrimSpace(s.Code)
	title := strings.TrimSpace(s.Title)
	if code != "" && title != "" {
		return code + " - " + title
	}
	if title != "" {
		return title
	}
	if code != "" {
		return code
	}
	return "Mapel"
}

const (
	xlsxContentTypes = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
  <Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>
  <Default Extension="xml" ContentType="application/xml"/>
  <Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>
  <Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>
  <Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/>
</Types>`

	xlsxRootRels = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/>
</Relationships>`

	xlsxWorkbook = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">
  <sheets>
    <sheet name="Leger Nilai" sheetId="1" r:id="rId1"/>
  </sheets>
</workbook>`

	xlsxWorkbookRels = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/>
  <Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>
</Relationships>`

	// Style indices:
	// 0: default text
	// 1: bold title
	// 2: table header (bold, light slate fill, thin border, centered)
	// 3: bordered text cell (left aligned)
	// 4: bordered integer/number cell (centered)
	// 5: bordered 2-decimal number cell (0.00, centered)
	// 6: bold summary row cell (light fill, thin border)
	xlsxStyles = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">
  <fonts count="2">
    <font><sz val="10"/><name val="Calibri"/></font>
    <font><b/><sz val="10"/><name val="Calibri"/></font>
  </fonts>
  <fills count="4">
    <fill><patternFill patternType="none"/></fill>
    <fill><patternFill patternType="gray125"/></fill>
    <fill><patternFill patternType="solid"><fgColor rgb="FFE2E8F0"/><bgColor indexed="64"/></patternFill></fill>
    <fill><patternFill patternType="solid"><fgColor rgb="FFF1F5F9"/><bgColor indexed="64"/></patternFill></fill>
  </fills>
  <borders count="2">
    <border><left/><right/><top/><bottom/><diagonal/></border>
    <border>
      <left style="thin"><color rgb="FF94A3B8"/></left>
      <right style="thin"><color rgb="FF94A3B8"/></right>
      <top style="thin"><color rgb="FF94A3B8"/></top>
      <bottom style="thin"><color rgb="FF94A3B8"/></bottom>
      <diagonal/>
    </border>
  </borders>
  <cellStyleXfs count="1">
    <xf numFmtId="0" fontId="0" fillId="0" borderId="0"/>
  </cellStyleXfs>
  <cellXfs count="7">
    <xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0"/>
    <xf numFmtId="0" fontId="1" fillId="0" borderId="0" xfId="0"/>
    <xf numFmtId="0" fontId="1" fillId="2" borderId="1" xfId="0" applyFont="1" applyFill="1" applyBorder="1" applyAlignment="1"><alignment horizontal="center" vertical="center" wrapText="1"/></xf>
    <xf numFmtId="0" fontId="0" fillId="0" borderId="1" xfId="0" applyBorder="1" applyAlignment="1"><alignment horizontal="left" vertical="center"/></xf>
    <xf numFmtId="0" fontId="0" fillId="0" borderId="1" xfId="0" applyBorder="1" applyAlignment="1"><alignment horizontal="center" vertical="center"/></xf>
    <xf numFmtId="2" fontId="0" fillId="0" borderId="1" xfId="0" applyNumberFormat="1" applyBorder="1" applyAlignment="1"><alignment horizontal="center" vertical="center"/></xf>
    <xf numFmtId="2" fontId="1" fillId="3" borderId="1" xfId="0" applyNumberFormat="1" applyFont="1" applyFill="1" applyBorder="1" applyAlignment="1"><alignment horizontal="center" vertical="center"/></xf>
  </cellXfs>
</styleSheet>`
)

// WriteLegerXLSX streams a valid OOXML .xlsx workbook to w without third-party
// spreadsheet dependencies.
func WriteLegerXLSX(w io.Writer, input LegerWorkbookInput) error {
	zw := zip.NewWriter(w)

	writeStatic := func(name, content string) error {
		fw, err := zw.Create(name)
		if err != nil {
			return err
		}
		_, err = io.WriteString(fw, content)
		return err
	}

	if err := writeStatic("[Content_Types].xml", xlsxContentTypes); err != nil {
		_ = zw.Close()
		return err
	}
	if err := writeStatic("_rels/.rels", xlsxRootRels); err != nil {
		_ = zw.Close()
		return err
	}
	if err := writeStatic("xl/workbook.xml", xlsxWorkbook); err != nil {
		_ = zw.Close()
		return err
	}
	if err := writeStatic("xl/_rels/workbook.xml.rels", xlsxWorkbookRels); err != nil {
		_ = zw.Close()
		return err
	}
	if err := writeStatic("xl/styles.xml", xlsxStyles); err != nil {
		_ = zw.Close()
		return err
	}

	sheetWriter, err := zw.Create("xl/worksheets/sheet1.xml")
	if err != nil {
		_ = zw.Close()
		return err
	}
	bw := bufio.NewWriterSize(sheetWriter, 32*1024)

	includePromotion := input.Semester == 2
	totalCols := 4 + len(input.Subjects) + 5
	if includePromotion {
		totalCols++
	}

	_, _ = io.WriteString(bw, `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	_, _ = io.WriteString(bw, `<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">`)

	// Column widths
	_, _ = io.WriteString(bw, `<cols>`)
	_, _ = io.WriteString(bw, `<col min="1" max="1" width="6" customWidth="1"/>`)
	_, _ = io.WriteString(bw, `<col min="2" max="2" width="14" customWidth="1"/>`)
	_, _ = io.WriteString(bw, `<col min="3" max="3" width="16" customWidth="1"/>`)
	_, _ = io.WriteString(bw, `<col min="4" max="4" width="30" customWidth="1"/>`)
	if len(input.Subjects) > 0 {
		_, _ = fmt.Fprintf(bw, `<col min="5" max="%d" width="16" customWidth="1"/>`, 4+len(input.Subjects))
	}
	summaryStart := 5 + len(input.Subjects)
	_, _ = fmt.Fprintf(bw, `<col min="%d" max="%d" width="13" customWidth="1"/>`, summaryStart, summaryStart+1)
	_, _ = fmt.Fprintf(bw, `<col min="%d" max="%d" width="10" customWidth="1"/>`, summaryStart+2, summaryStart+4)
	if includePromotion {
		_, _ = fmt.Fprintf(bw, `<col min="%d" max="%d" width="24" customWidth="1"/>`, totalCols, totalCols)
	}
	_, _ = io.WriteString(bw, `</cols>`)

	_, _ = io.WriteString(bw, `<sheetData>`)

	// Metadata rows 1..3
	title := "LEGER NILAI KURIKULUM MERDEKA"
	if strings.TrimSpace(input.SchoolName) != "" {
		title += " - " + strings.TrimSpace(input.SchoolName)
	}
	_, _ = io.WriteString(bw, `<row r="1">`)
	writeStringCell(bw, 1, 1, 1, title)
	_, _ = io.WriteString(bw, `</row>`)

	fasePart := "-"
	if strings.TrimSpace(input.Fase) != "" {
		fasePart = "Fase " + strings.TrimSpace(input.Fase)
	}
	metaLine2 := fmt.Sprintf("Kelas: %s | %s | Tahun Ajaran: %s | Semester: %s",
		strings.TrimSpace(input.ClassName),
		fasePart,
		strings.TrimSpace(input.AcademicYear),
		semesterLabelID(input.Semester),
	)
	_, _ = io.WriteString(bw, `<row r="2">`)
	writeStringCell(bw, 1, 2, 0, metaLine2)
	_, _ = io.WriteString(bw, `</row>`)

	metaLine3 := fmt.Sprintf("Wali Kelas: %s | NPSN: %s",
		strings.TrimSpace(input.HomeroomTeacher),
		strings.TrimSpace(input.SchoolNPSN),
	)
	_, _ = io.WriteString(bw, `<row r="3">`)
	writeStringCell(bw, 1, 3, 0, metaLine3)
	_, _ = io.WriteString(bw, `</row>`)

	// Header row 5
	_, _ = io.WriteString(bw, `<row r="5">`)
	col := 1
	writeStringCell(bw, col, 5, 2, "No")
	col++
	writeStringCell(bw, col, 5, 2, "NIS")
	col++
	writeStringCell(bw, col, 5, 2, "NISN")
	col++
	writeStringCell(bw, col, 5, 2, "Nama Peserta Didik")
	col++
	for _, subj := range input.Subjects {
		writeStringCell(bw, col, 5, 2, subjectHeaderLabel(subj))
		col++
	}
	writeStringCell(bw, col, 5, 2, "Jumlah Nilai")
	col++
	writeStringCell(bw, col, 5, 2, "Rata-Rata")
	col++
	writeStringCell(bw, col, 5, 2, "Sakit (S)")
	col++
	writeStringCell(bw, col, 5, 2, "Izin (I)")
	col++
	writeStringCell(bw, col, 5, 2, "Alfa (A)")
	col++
	if includePromotion {
		writeStringCell(bw, col, 5, 2, "Keputusan Kenaikan / Kelulusan")
	}
	_, _ = io.WriteString(bw, `</row>`)

	// Per-subject class aggregates for footer row
	subjSum := make([]float64, len(input.Subjects))
	subjCnt := make([]int, len(input.Subjects))
	var overallAvgSum float64
	overallAvgCnt := 0

	// Student data rows starting at row 6
	rowIdx := 6
	for idx, student := range input.Rows {
		no := student.No
		if no <= 0 {
			no = idx + 1
		}
		_, _ = fmt.Fprintf(bw, `<row r="%d">`, rowIdx)
		col = 1
		writeNumberCell(bw, col, rowIdx, 4, strconv.Itoa(no))
		col++
		writeStringCell(bw, col, rowIdx, 3, student.NIS)
		col++
		writeStringCell(bw, col, rowIdx, 3, student.NISN)
		col++
		writeStringCell(bw, col, rowIdx, 3, student.StudentName)
		col++

		var rowTotal float64
		rowScored := 0
		for sIdx, subj := range input.Subjects {
			var scorePtr *float64
			if student.SubjectScores != nil {
				scorePtr = student.SubjectScores[subj.ID]
			}
			if scorePtr != nil {
				val := *scorePtr
				writeNumberCell(bw, col, rowIdx, 4, formatFloatCompact(val))
				rowTotal += val
				rowScored++
				subjSum[sIdx] += val
				subjCnt[sIdx]++
			} else {
				writeLiteralCell(bw, col, rowIdx, 4, "-")
			}
			col++
		}

		if rowScored > 0 {
			avg := round2(rowTotal / float64(rowScored))
			writeNumberCell(bw, col, rowIdx, 4, formatFloatCompact(rowTotal))
			col++
			writeNumberCell(bw, col, rowIdx, 5, strconv.FormatFloat(avg, 'f', 2, 64))
			col++
			overallAvgSum += avg
			overallAvgCnt++
		} else {
			writeNumberCell(bw, col, rowIdx, 4, "0")
			col++
			writeNumberCell(bw, col, rowIdx, 5, "0.00")
			col++
		}

		writeNumberCell(bw, col, rowIdx, 4, strconv.Itoa(student.SickDays))
		col++
		writeNumberCell(bw, col, rowIdx, 4, strconv.Itoa(student.PermissionDays))
		col++
		writeNumberCell(bw, col, rowIdx, 4, strconv.Itoa(student.AbsentDays))
		col++

		if includePromotion {
			decision := strings.TrimSpace(student.PromotionDecision)
			if decision == "" {
				writeLiteralCell(bw, col, rowIdx, 3, "-")
			} else {
				writeStringCell(bw, col, rowIdx, 3, decision)
			}
		}

		_, _ = io.WriteString(bw, `</row>`)
		rowIdx++
	}

	// Footer class average row
	_, _ = fmt.Fprintf(bw, `<row r="%d">`, rowIdx)
	writeStringCell(bw, 1, rowIdx, 6, "")
	writeStringCell(bw, 2, rowIdx, 6, "")
	writeStringCell(bw, 3, rowIdx, 6, "")
	writeStringCell(bw, 4, rowIdx, 6, "Rata-Rata Kelas")
	col = 5
	for sIdx := range input.Subjects {
		if subjCnt[sIdx] > 0 {
			avg := round2(subjSum[sIdx] / float64(subjCnt[sIdx]))
			writeNumberCell(bw, col, rowIdx, 6, strconv.FormatFloat(avg, 'f', 2, 64))
		} else {
			writeLiteralCell(bw, col, rowIdx, 6, "-")
		}
		col++
	}
	writeLiteralCell(bw, col, rowIdx, 6, "-")
	col++
	if overallAvgCnt > 0 {
		classAvg := round2(overallAvgSum / float64(overallAvgCnt))
		writeNumberCell(bw, col, rowIdx, 6, strconv.FormatFloat(classAvg, 'f', 2, 64))
	} else {
		writeNumberCell(bw, col, rowIdx, 6, "0.00")
	}
	col++
	writeStringCell(bw, col, rowIdx, 6, "")
	col++
	writeStringCell(bw, col, rowIdx, 6, "")
	col++
	writeStringCell(bw, col, rowIdx, 6, "")
	col++
	if includePromotion {
		writeStringCell(bw, col, rowIdx, 6, "")
	}
	_, _ = io.WriteString(bw, `</row>`)

	_, _ = io.WriteString(bw, `</sheetData></worksheet>`)

	if err := bw.Flush(); err != nil {
		_ = zw.Close()
		return err
	}
	return zw.Close()
}
