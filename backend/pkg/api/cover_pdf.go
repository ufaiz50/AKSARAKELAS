package api

import (
	"fmt"
	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/models"
	stdhtml "html"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jung-kurt/gofpdf"
)

type coverPdfRepository struct {
	DB database.Database
}

func NewCoverPdfRepository(db database.Database) *coverPdfRepository {
	return &coverPdfRepository{DB: db}
}

// coverContext holds the resolved term + watermark for a cover/biodata render.
type coverContext struct {
	Semester     int
	AcademicYear string
	Watermark    string // data URL; empty => no background
}

var indoMonths = []string{"Januari", "Februari", "Maret", "April", "Mei", "Juni", "Juli", "Agustus", "September", "Oktober", "November", "Desember"}

// indonesianDate formats a date using Indonesian month names, e.g. "16 Februari 2019".
func indonesianDate(t time.Time) string {
	m := int(t.Month())
	if m < 1 || m > len(indoMonths) {
		return t.Format("02 January 2006")
	}
	return fmt.Sprintf("%d %s %d", t.Day(), indoMonths[m-1], t.Year())
}

func formatIndoDate(t time.Time) string { return indonesianDate(t) }

// formatReportDateID formats an ISO or common date string (e.g. "2026-12-19")
// into Indonesian full month format ("19 Desember 2026"). Empty values fall
// back to today's date in Indonesian format; already-formatted strings are
// returned trimmed unchanged.
func formatReportDateID(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return indonesianDate(time.Now())
	}
	for _, layout := range []string{
		"2006-01-02",
		time.RFC3339,
		"2006-01-02 15:04:05",
		"02-01-2006",
	} {
		if parsed, err := time.Parse(layout, trimmed); err == nil {
			return indonesianDate(parsed)
		}
	}
	return trimmed
}

// formatBirthDate renders the "Tempat Tanggal Lahir" value with Indonesian months.
func formatBirthDate(s models.Student) string {
	place := strings.TrimSpace(s.TempatLahir)
	if s.TanggalLahir != nil {
		date := indonesianDate(*s.TanggalLahir)
		if place != "" {
			return place + ", " + date
		}
		return date
	}
	return place
}

// formatJenisKelamin normalizes the common gender codes/labels used by the
// raport template (L / Laki-laki, P / Perempuan).
func formatJenisKelamin(jk string) string {
	switch strings.ToLower(strings.TrimSpace(jk)) {
	case "l", "laki-laki", "laki laki", "male":
		return "Laki-laki"
	case "p", "perempuan", "female":
		return "Perempuan"
	default:
		return orDash(strings.TrimSpace(jk))
	}
}

// joinAddress concatenates non-empty address parts without dangling separators.
func joinAddress(parts ...string) string {
	clean := make([]string, 0, len(parts))
	for _, p := range parts {
		if v := strings.TrimSpace(p); v != "" {
			clean = append(clean, v)
		}
	}
	return strings.Join(clean, ", ")
}

func formatParentAddress(s models.Student) string {
	return joinAddress(s.AlamatOrangtuaJalan, s.AlamatOrangtuaKecamatan, s.AlamatOrangtuaKabupaten)
}

func formatGuardianAddress(s models.Student) string {
	return joinAddress(s.AlamatWaliJalan, s.AlamatWaliKecamatan, s.AlamatWaliKabupaten)
}

// loadCoverStudent loads student (+school) honoring tenant scoping.
func (r *coverPdfRepository) loadCoverStudent(c *gin.Context) (models.Student, models.School, bool) {
	var student models.Student
	var school models.School
	schoolID, role, ok := requireTenant(c)
	if !ok {
		return student, school, false
	}
	studentID := c.Param("student_id")
	if studentID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "student_id is required"})
		return student, school, false
	}
	q := r.DB.Preload("Class").Preload("School").Where("id = ?", studentID)
	if role != "super_admin" {
		if schoolID == nil {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "missing school context"})
			return student, school, false
		}
		q = q.Where("school_id = ?", *schoolID)
	}
	if err := q.First(&student).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "student not found"})
		return student, school, false
	}
	if !requireStudentAccess(r.DB, c, student.ID) {
		return student, school, false
	}
	if student.School != nil {
		school = *student.School
	} else if schoolID != nil {
		r.DB.Where("id = ?", *schoolID).First(&school)
	} else if student.SchoolID != nil {
		r.DB.Where("id = ?", *student.SchoolID).First(&school)
	}
	return student, school, true
}

// resolveCoverContext resolves semester, academic year and the class watermark.
func (r *coverPdfRepository) resolveCoverContext(c *gin.Context, student models.Student, school models.School) coverContext {
	ctx := coverContext{Semester: 1, AcademicYear: "2025/2026"}
	schoolID := school.ID
	if schoolID == "" && student.SchoolID != nil {
		schoolID = *student.SchoolID
	}

	// Academic year
	if v := strings.TrimSpace(c.Query("academic_year")); v != "" {
		ctx.AcademicYear = v
	} else if schoolID != "" {
		var ay models.AcademicYear
		if err := r.DB.Where("school_id = ? AND is_active = ?", schoolID, true).First(&ay).Error(); err == nil && ay.Year != "" {
			ctx.AcademicYear = ay.Year
		}
	}

	// Semester
	if v := strings.TrimSpace(c.Query("semester")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && (n == 1 || n == 2) {
			ctx.Semester = n
		}
	} else if schoolID != "" {
		var sem models.Semester
		if err := r.DB.Where("school_id = ? AND is_active = ?", schoolID, true).First(&sem).Error(); err == nil && (sem.OrderNo == 1 || sem.OrderNo == 2) {
			ctx.Semester = sem.OrderNo
		}
	}

	// Class: enrollment for that term wins, fallback student.ClassID
	classID := ""
	if student.ClassID != nil {
		classID = *student.ClassID
	}
	var enr models.StudentEnrollment
	if err := r.DB.Where("student_id = ? AND academic_year = ? AND semester = ?", student.ID, ctx.AcademicYear, ctx.Semester).First(&enr).Error(); err == nil && enr.ClassID != "" {
		classID = enr.ClassID
	}

	if classID != "" {
		var class models.Class
		cq := r.DB.Where("id = ?", classID)
		if schoolID != "" {
			cq = cq.Where("school_id = ?", schoolID)
		}
		if err := cq.First(&class).Error(); err == nil && class.CoverWatermarkID != nil && *class.CoverWatermarkID != "" {
			var wm models.ReportWatermark
			wq := r.DB.Where("id = ?", *class.CoverWatermarkID)
			if schoolID != "" {
				wq = wq.Where("school_id = ?", schoolID)
			}
			if err := wq.First(&wm).Error(); err == nil {
				ctx.Watermark = wm.ImageData
			}
		}
	}
	return ctx
}

// PrintStudentCoverPDF generates a 2-page PDF: Cover + Biodata
func (r *coverPdfRepository) PrintStudentCoverPDF(c *gin.Context) {
	student, school, ok := r.loadCoverStudent(c)
	if !ok {
		return
	}
	ctx := r.resolveCoverContext(c, student, school)

	pdf := gofpdf.New("P", "mm", "A4", "")
	pdf.SetAutoPageBreak(false, 0)

	r.renderCoverPage(pdf, student, school, ctx)
	r.renderBiodataPage(pdf, student, school, ctx)

	filename := fmt.Sprintf("sampul_biodata_%s.pdf", strings.ReplaceAll(student.Nama, " ", "_"))
	c.Header("Content-Type", "application/pdf")
	c.Header("Content-Disposition", fmt.Sprintf("inline; filename=%q", filename))
	_ = pdf.Output(c.Writer)
}

// PrintStudentCoverHTML renders the fixed 2-page Cover + Biodata layout
// with the class's mapped watermark as a full-page background.
func (r *coverPdfRepository) PrintStudentCoverHTML(c *gin.Context) {
	student, school, ok := r.loadCoverStudent(c)
	if !ok {
		return
	}
	ctx := r.resolveCoverContext(c, student, school)
	c.Header("Content-Type", "text/html; charset=utf-8")
	c.String(http.StatusOK, buildCoverBiodataHTML(student, school, ctx))
}

func reportPlaceDate(school models.School) string {
	place := strings.TrimSpace(school.ReportPlace)
	if place == "" {
		place = strings.TrimSpace(school.Kabupaten)
	}
	date := formatReportDateID(school.ReportDate)
	if place == "" {
		return date
	}
	return place + ", " + date
}

func buildCoverBiodataHTML(s models.Student, school models.School, ctx coverContext) string {
	esc := stdhtml.EscapeString

	wmTag := ""
	if ctx.Watermark != "" {
		wmTag = fmt.Sprintf(`<img class="wm" src="%s" alt="">`, esc(ctx.Watermark))
	}

	logoWmCSS := ""
	logoWmTag := ""
	if school.ReportWatermarkEnabled && strings.TrimSpace(school.Logo) != "" {
		logoWmCSS = "\n  .logo-wm { position: absolute; top: 50%; left: 50%; transform: translate(-50%, -50%); width: 95mm; height: 95mm; object-fit: contain; opacity: 0.12; z-index: 1; pointer-events: none; }"
		logoWmTag = fmt.Sprintf("\n  "+`<img class="logo-wm" src="%s" alt="">`, esc(school.Logo))
	}

	logoTag := `<div class="logo-ph">LOGO<br>SEKOLAH</div>`
	if school.Logo != "" {
		logoTag = fmt.Sprintf(`<img src="%s" alt="Logo" style="width:49mm;height:49mm;object-fit:contain;">`, esc(school.Logo))
	}

	fotoTag := `<div class="foto-ph">PAS FOTO<br>3x4</div>`
	if s.Foto != "" {
		fotoTag = fmt.Sprintf(`<img src="%s" alt="Foto" style="width:30mm;height:40mm;object-fit:cover;">`, esc(s.Foto))
	}

	ttdTag := ""
	if school.HeadmasterSign != "" {
		ttdTag = fmt.Sprintf(`<img src="%s" alt="TTD" style="max-width:120px;max-height:50px;object-fit:contain;position:absolute;top:5px;left:50%%;transform:translateX(-50%%);">`, esc(school.HeadmasterSign))
	}
	stampTag := ""
	if school.SchoolStamp != "" {
		stampTag = fmt.Sprintf(`<img src="%s" alt="Stempel" style="max-width:80px;max-height:80px;object-fit:contain;opacity:0.8;">`, esc(school.SchoolStamp))
	}

	principalTitle := "Kepala Sekolah"
	if school.Name != "" {
		principalTitle = "Kepala " + school.Name
	}
	nipTag := ""
	if principalNIP := strings.TrimSpace(school.PrincipalNIP); principalNIP != "" {
		nipTag = fmt.Sprintf(`<div class="sig-nip">NIP. %s</div>`, esc(principalNIP))
	}
	province := school.Province
	if strings.TrimSpace(province) == "" {
		province = "Jawa Tengah"
	}

	tpl := `<!DOCTYPE html>
<html lang="id">
<head>
<meta charset="UTF-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>Sampul &amp; Biodata - {{TITLE}}</title>
<style>
  @page { size: A4 portrait; margin: 0; }
  * { box-sizing: border-box; margin: 0; padding: 0; }
  html, body { -webkit-print-color-adjust: exact; print-color-adjust: exact; }
  body { font-family: 'Times New Roman', Times, serif; color: #111; background: #f0f0f0; }
  .page { position: relative; width: 210mm; height: 297mm; background: #fff; margin: 0 auto 20px; overflow: hidden; box-shadow: 0 4px 24px rgba(0,0,0,.15); }
  .wm { position: absolute; inset: 0; width: 100%; height: 100%; object-fit: fill; z-index: 0; pointer-events: none; }{{LOGO_WM_CSS}}
  .content { position: relative; z-index: 2; width: 100%; height: 100%; }
  @media print {
    body { background: #fff; }
    .page { margin: 0; box-shadow: none; page-break-after: always; break-after: page; }
    .page:last-of-type { page-break-after: auto; break-after: auto; }
    .no-print { display: none !important; }
  }
  /* ── Cover (Sample Raport.docx P000-P038) ── */
  .cover { display: flex; flex-direction: column; align-items: center; padding: 38mm 23mm 20mm 23mm; }
  .logo-wrap { width: 49mm; height: 49mm; margin-bottom: 18mm; display: flex; align-items: center; justify-content: center; }
  .logo-wrap img { width: 49mm; height: 49mm; object-fit: contain; }
  .logo-ph { width: 49mm; height: 49mm; border: 1px dashed #888; color: #888; display: flex; align-items: center; justify-content: center; text-align: center; font-family: 'Times New Roman', Times, serif; font-size: 12pt; }
  .cover-title { text-align: center; font-family: 'Times New Roman', Times, serif; font-weight: 700; font-size: 14pt; line-height: 1.5; }
  .school-block { margin-top: 24mm; width: 150mm; }
  .school-table { width: 100%; border-collapse: collapse; font-family: 'Times New Roman', Times, serif; font-size: 12pt; font-weight: 400; line-height: 2; }
  .school-table td { height: 10mm; padding: 0; vertical-align: top; font-weight: 400; }
  .school-table td:first-child { width: 37mm; }
  .school-table td:nth-child(2) { width: 6mm; text-align: center; }
  .student-block { margin-top: 28mm; width: 150mm; text-align: center; font-family: 'Times New Roman', Times, serif; }
  .student-block .lbl { font-size: 12pt; font-weight: 700; margin-bottom: 6mm; }
  .student-block .nm { font-size: 16pt; font-weight: 700; text-decoration: underline; text-underline-offset: 3px; }
  .student-block .nis { margin-top: 0; font-size: 16pt; font-weight: 700; }
  /* ── Biodata (Sample Raport.docx P040-P076) ── */
  .bio-page { padding: 24mm 22mm 20mm 22mm; }
  .bio-title { text-align: center; font-family: 'Times New Roman', Times, serif; font-size: 14pt; font-weight: 700; color: #000; margin-bottom: 8px; }
  .bio-table { width: 100%; border-collapse: collapse; font-family: 'Times New Roman', Times, serif; font-size: 14pt; color: #000; }
  .bio-table td { padding: 1mm 1mm; line-height: 1.15; vertical-align: top; }
  .bio-table td:first-child { width: 52mm; }
  .bio-table td:nth-child(2) { width: 8mm; text-align: center; }
  .bio-table .section-head td { font-weight: 700; padding-top: 2mm; }
  .bio-table .spacer td { height: 3mm; padding: 0; line-height: 0; }
  .sig-row { display: flex; justify-content: space-between; align-items: flex-end; margin-top: 6mm; }
  .foto-box { display: flex; flex-direction: column; align-items: center; gap: 2mm; }
  .foto-ph { width: 30mm; height: 40mm; border: 1px solid #999; background: #fafafa; display: flex; align-items: center; justify-content: center; font-size: 11pt; color: #666; text-align: center; }
  .foto-cap { font-family: 'Times New Roman', Times, serif; font-size: 14pt; color: #000; }
  .sig-box { text-align: center; position: relative; font-family: 'Times New Roman', Times, serif; font-size: 14pt; color: #000; width: 80mm; }
  .sig-box p { margin: 0; line-height: 1.4; }
  .sig-title { font-weight: 700; }
  .sig-space { position: relative; height: 20mm; }
  .sig-name { font-weight: 700; text-decoration: underline; text-underline-offset: 3px; display: inline-block; min-width: 60mm; }
  .sig-nip { font-size: 14pt; color: #000; margin-top: 1mm; }
  .no-print { position: fixed; bottom: 24px; right: 24px; background: #1565c0; color: #fff; border: none; border-radius: 12px; padding: 12px 24px; font-size: 14px; font-weight: 700; cursor: pointer; box-shadow: 0 4px 16px rgba(21,101,192,.4); font-family: sans-serif; }
</style>
</head>
<body>

<!-- PAGE 1: COVER -->
<div class="page">
  {{WM}}{{LOGO_WM}}
  <div class="content cover">
    <div class="logo-wrap">{{LOGO}}</div>
    <div class="cover-title">
      <div>LAPORAN PENILAIAN PERKEMBANGAN ANAK DIDIK</div>
      <div>SEMESTER {{SEMESTER}}</div>
      <div>TAHUN AJARAN {{YEAR}}</div>
    </div>
    <div class="school-block">
      <table class="school-table">
        <tr><td>Nama TK</td><td>:</td><td>{{SCHOOL_NAME}}</td></tr>
        <tr><td>NPSN</td><td>:</td><td>{{NPSN}}</td></tr>
        <tr><td>Alamat</td><td>:</td><td>{{ADDRESS}}</td></tr>
        <tr><td>Kabupaten</td><td>:</td><td>{{KABUPATEN}}</td></tr>
        <tr><td>Provinsi</td><td>:</td><td>{{PROVINSI}}</td></tr>
      </table>
    </div>
    <div class="student-block">
      <div class="lbl">Nama Anak Didik :</div>
      <div class="nm">{{STUDENT_NAME}}</div>
      <div class="nis">NIS/NISN : {{NIS}} / {{NISN}}</div>
    </div>
  </div>
</div>

<!-- PAGE 2: BIODATA -->
<div class="page">
  {{WM}}{{LOGO_WM}}
  <div class="content bio-page">
    <div class="bio-title">BIODATA PESERTA DIDIK</div>
    <table class="bio-table">{{BIO_ROWS}}</table>
    <div class="sig-row">
      <div class="foto-box">
        {{FOTO}}
      </div>
      <div class="sig-box">
        <p>{{PLACE_DATE}}</p>
        <p>Mengetahui</p>
        <p class="sig-title">{{PRINCIPAL_TITLE}}</p>
        <div class="sig-space">{{TTD}}{{STAMP}}</div>
        <div class="sig-name">{{PRINCIPAL_NAME}}</div>
        {{NIP_TAG}}
      </div>
    </div>
  </div>
</div>

<button class="no-print" onclick="window.print()">🖨️ Cetak / Save PDF</button>
</body>
</html>`

	return strings.NewReplacer(
		"{{TITLE}}", esc(s.Nama),
		"{{WM}}", wmTag,
		"{{LOGO_WM_CSS}}", logoWmCSS,
		"{{LOGO_WM}}", logoWmTag,
		"{{LOGO}}", logoTag,
		"{{SEMESTER}}", strconv.Itoa(ctx.Semester),
		"{{YEAR}}", esc(ctx.AcademicYear),
		"{{SCHOOL_NAME}}", esc(orDash(school.Name)),
		"{{NPSN}}", esc(orDash(school.NPSN)),
		"{{ADDRESS}}", esc(orDash(school.Address)),
		"{{KABUPATEN}}", esc(orDash(school.Kabupaten)),
		"{{PROVINSI}}", esc(province),
		"{{STUDENT_NAME}}", esc(s.Nama),
		"{{NISN}}", esc(orDash(s.NISN)),
		"{{NIS}}", esc(orDash(s.NIS)),
		"{{BIO_ROWS}}", buildBioRows(s),
		"{{FOTO}}", fotoTag,
		"{{PLACE_DATE}}", esc(reportPlaceDate(school)),
		"{{PRINCIPAL_TITLE}}", esc(principalTitle),
		"{{TTD}}", ttdTag,
		"{{STAMP}}", stampTag,
		"{{PRINCIPAL_NAME}}", esc(orDash(school.PrincipalName)),
		"{{NIP_TAG}}", nipTag,
	).Replace(tpl)
}

// buildBioRows renders the label - colon - value table of the biodata page.
// It deliberately omits the numbering used by older templates to match
// Sample Raport.docx (P044-P065); every cell is 14pt Times New Roman.
func buildBioRows(s models.Student) string {
	row := func(label, val string) string {
		return fmt.Sprintf(`<tr><td>%s</td><td>:</td><td>%s</td></tr>`,
			stdhtml.EscapeString(label), stdhtml.EscapeString(orDash(val)))
	}
	sec := func(label string) string {
		return fmt.Sprintf(`<tr class="section-head"><td colspan="3">%s</td></tr>`, stdhtml.EscapeString(label))
	}
	spacer := func() string { return `<tr class="spacer"><td colspan="3"></td></tr>` }

	return row("Nama Lengkap", s.Nama) +
		row("NIS", s.NIS) +
		row("NISN", s.NISN) +
		row("Tempat Tanggal Lahir", formatBirthDate(s)) +
		row("Jenis Kelamin", formatJenisKelamin(s.JenisKelamin)) +
		row("Agama", s.Agama) +
		row("Alamat", formatParentAddress(s)) +
		spacer() +
		sec("Orang Tua") +
		row("Nama Bapak", s.NamaAyah) +
		row("Agama", s.Agama) +
		row("Pekerjaan", s.PekerjaanAyah) +
		row("Alamat", formatParentAddress(s)) +
		spacer() +
		row("Nama Ibu", s.NamaIbu) +
		row("Agama", s.Agama) +
		row("Pekerjaan", s.PekerjaanIbu) +
		row("Alamat", formatParentAddress(s)) +
		spacer() +
		row("Nama Wali", s.NamaWali) +
		row("Pekerjaan", s.PekerjaanWali) +
		row("Alamat", formatGuardianAddress(s))
}

// ─── PDF ─────────────────────────────────────────────────────────────────────

// renderWatermark draws the class frame (border) watermark when one is mapped.
// It is drawn before page content so all text stays fully readable on top of it.
func (r *coverPdfRepository) renderWatermark(pdf *gofpdf.Fpdf, ctx coverContext) {
	if ctx.Watermark != "" {
		r.embedBase64Image(pdf, ctx.Watermark, 0, 0, 210, 297)
	}
}

// ─── PAGE 1: COVER ──────────────────────────────────────────────────────────

// renderCoverPage reproduces Page 1 of Sample Raport.docx (P000-P038):
// 49x49mm logo at 38mm from the top, 18mm gap, three bold 14pt Times lines,
// 24mm gap, five regular 12pt identity rows on a 10mm grid, 28mm gap, then the
// 12pt/16pt/16pt student name block.
func (r *coverPdfRepository) renderCoverPage(pdf *gofpdf.Fpdf, s models.Student, school models.School, ctx coverContext) {
	pdf.AddPage()
	tr := pdf.UnicodeTranslatorFromDescriptor("")
	w := 210.0
	r.renderWatermark(pdf, ctx)
	drawReportPageLogoWatermark(pdf, school.Logo, school.ReportWatermarkEnabled)
	pdf.SetTextColor(0, 0, 0)

	// Logo: 49x49mm, horizontally centered, starting ~38mm from page top.
	logoSize := 49.0
	logoX, logoY := (w-logoSize)/2, 38.0
	if school.Logo != "" {
		r.embedBase64Image(pdf, school.Logo, logoX, logoY, logoSize, logoSize)
	} else {
		pdf.SetDrawColor(120, 120, 120)
		pdf.SetLineWidth(0.3)
		pdf.Rect(logoX, logoY, logoSize, logoSize, "D")
		pdf.SetFont("Times", "", 12)
		pdf.SetXY(logoX, logoY+logoSize/2-3)
		pdf.CellFormat(logoSize, 6, "LOGO SEKOLAH", "", 0, "C", false, 0, "")
		pdf.SetDrawColor(0, 0, 0)
	}

	// Title: Times New Roman Bold 14pt, centered, 1.5 line spacing (7.5mm).
	pdf.SetFont("Times", "B", 14)
	y := logoY + logoSize + 18
	for _, line := range []string{
		"LAPORAN PENILAIAN PERKEMBANGAN ANAK DIDIK",
		fmt.Sprintf("SEMESTER %d", ctx.Semester),
		tr("TAHUN AJARAN " + strings.ToUpper(ctx.AcademicYear)),
	} {
		pdf.SetXY(0, y)
		pdf.CellFormat(w, 7.5, line, "", 0, "C", false, 0, "")
		y += 7.5
	}

	// School identity block: 23mm left indent, 37mm label column with a tab
	// stop at 60mm, regular (not bold) 12pt Times and double line spacing.
	province := school.Province
	if strings.TrimSpace(province) == "" {
		province = "Jawa Tengah"
	}
	type kv struct{ k, v string }
	fields := []kv{
		{"Nama TK", orDash(school.Name)},
		{"NPSN", orDash(school.NPSN)},
		{"Alamat", orDash(school.Address)},
		{"Kabupaten", orDash(school.Kabupaten)},
		{"Provinsi", province},
	}
	blockX, labelW, sepW, valW := 23.0, 37.0, 6.0, 110.0
	y += 24
	for _, f := range fields {
		pdf.SetFont("Times", "", 12)
		pdf.SetXY(blockX, y)
		pdf.CellFormat(labelW, 10, tr(f.k), "", 0, "L", false, 0, "")
		pdf.CellFormat(sepW, 10, ":", "", 0, "C", false, 0, "")
		pdf.SetXY(blockX+labelW+sepW, y)
		pdf.MultiCell(valW, 10, tr(f.v), "", "L", false)
		ny := pdf.GetY()
		if ny < y+10 {
			ny = y + 10
		}
		y = ny
	}

	// Student block: 12pt bold label, 6mm gap, 16pt bold+underlined name,
	// then the 16pt bold NIS/NISN line.
	y += 28
	pdf.SetFont("Times", "B", 12)
	pdf.SetXY(0, y)
	pdf.CellFormat(w, 6, "Nama Anak Didik :", "", 0, "C", false, 0, "")
	pdf.SetFont("Times", "BU", 16)
	pdf.SetXY(0, y+12)
	pdf.CellFormat(w, 8, tr(s.Nama), "", 0, "C", false, 0, "")
	pdf.SetFont("Times", "B", 16)
	pdf.SetXY(0, y+20)
	pdf.CellFormat(w, 8, tr(fmt.Sprintf("NIS/NISN : %s / %s", orDash(s.NIS), orDash(s.NISN))), "", 0, "C", false, 0, "")
}

// ─── PAGE 2: BIODATA ─────────────────────────────────────────────────────────

// renderBiodataPage reproduces Page 2 of Sample Raport.docx (P040-P076):
// a centered bold 14pt Times title with no rule, unnumbered label/colon/value
// rows, a bold "Orang Tua" section and a 30x40mm photo beside the signature.
func (r *coverPdfRepository) renderBiodataPage(pdf *gofpdf.Fpdf, s models.Student, school models.School, ctx coverContext) {
	pdf.AddPage()
	tr := pdf.UnicodeTranslatorFromDescriptor("")
	r.renderWatermark(pdf, ctx)
	drawReportPageLogoWatermark(pdf, school.Logo, school.ReportWatermarkEnabled)
	pdf.SetTextColor(0, 0, 0)

	leftM := 22.0
	contentW := 210.0 - 44.0

	// ── Title (pure black, no green border) ──
	pdf.SetFont("Times", "B", 14)
	pdf.SetXY(leftM, 24)
	pdf.CellFormat(contentW, 8, "BIODATA PESERTA DIDIK", "", 0, "C", false, 0, "")

	// ── Biodata table ──
	labelW, sepW := 52.0, 6.0
	valW := contentW - labelW - sepW
	rowH := 7.0
	y := 34.0

	row := func(label, value string) {
		pdf.SetFont("Times", "", 14)
		pdf.SetXY(leftM, y)
		pdf.CellFormat(labelW, rowH, tr(label), "", 0, "L", false, 0, "")
		pdf.CellFormat(sepW, rowH, ":", "", 0, "C", false, 0, "")
		pdf.CellFormat(valW, rowH, tr(value), "", 0, "L", false, 0, "")
		y += rowH
	}
	section := func(label string) {
		y += 1
		pdf.SetFont("Times", "B", 14)
		pdf.SetXY(leftM, y)
		pdf.CellFormat(contentW, rowH, tr(label), "", 0, "L", false, 0, "")
		y += rowH
	}
	spacer := func() { y += 4 }

	row("Nama Lengkap", orDash(s.Nama))
	row("NIS", orDash(s.NIS))
	row("NISN", orDash(s.NISN))
	row("Tempat Tanggal Lahir", orDash(formatBirthDate(s)))
	row("Jenis Kelamin", formatJenisKelamin(s.JenisKelamin))
	row("Agama", orDash(s.Agama))
	row("Alamat", orDash(formatParentAddress(s)))
	spacer()
	section("Orang Tua")
	row("Nama Bapak", orDash(s.NamaAyah))
	row("Agama", orDash(s.Agama))
	row("Pekerjaan", orDash(s.PekerjaanAyah))
	row("Alamat", orDash(formatParentAddress(s)))
	spacer()
	row("Nama Ibu", orDash(s.NamaIbu))
	row("Agama", orDash(s.Agama))
	row("Pekerjaan", orDash(s.PekerjaanIbu))
	row("Alamat", orDash(formatParentAddress(s)))
	spacer()
	row("Nama Wali", orDash(s.NamaWali))
	row("Pekerjaan", orDash(s.PekerjaanWali))
	row("Alamat", orDash(formatGuardianAddress(s)))

	// ── Bottom section: 30x40mm photo left, place/date + signature right ──
	y += 8
	bottomY := y
	photoW, photoH := 30.0, 40.0
	photoX := leftM + 10
	if s.Foto != "" {
		r.embedBase64Image(pdf, s.Foto, photoX, bottomY+6, photoW, photoH)
	} else {
		pdf.SetDrawColor(150, 150, 150)
		pdf.SetLineWidth(0.4)
		pdf.Rect(photoX, bottomY+6, photoW, photoH, "D")
		pdf.SetFont("Times", "", 12)
		pdf.SetTextColor(110, 110, 110)
		pdf.SetXY(photoX, bottomY+22)
		pdf.CellFormat(photoW, 6, "PAS FOTO", "", 0, "C", false, 0, "")
		pdf.SetXY(photoX, bottomY+28)
		pdf.CellFormat(photoW, 6, "3x4", "", 0, "C", false, 0, "")
		pdf.SetTextColor(0, 0, 0)
	}

	sigX, sigW := 118.0, 70.0
	pdf.SetFont("Times", "", 14)
	pdf.SetXY(sigX, bottomY)
	pdf.CellFormat(sigW, 7, tr(reportPlaceDate(school)), "", 0, "C", false, 0, "")
	pdf.SetXY(sigX, bottomY+7)
	pdf.CellFormat(sigW, 7, "Mengetahui", "", 0, "C", false, 0, "")

	principalTitle := "Kepala Sekolah"
	if school.Name != "" {
		principalTitle = "Kepala " + school.Name
	}
	pdf.SetFont("Times", "B", 14)
	pdf.SetXY(sigX, bottomY+14)
	pdf.CellFormat(sigW, 7, tr(principalTitle), "", 0, "C", false, 0, "")

	if school.HeadmasterSign != "" {
		r.embedBase64Image(pdf, school.HeadmasterSign, sigX+15, bottomY+23, 40, 16)
	}
	if school.SchoolStamp != "" {
		r.embedBase64Image(pdf, school.SchoolStamp, sigX+48, bottomY+21, 18, 18)
	}

	pdf.SetFont("Times", "BU", 14)
	pdf.SetXY(sigX, bottomY+42)
	pdf.CellFormat(sigW, 7, tr(orDash(school.PrincipalName)), "", 0, "C", false, 0, "")
	if principalNIP := strings.TrimSpace(school.PrincipalNIP); principalNIP != "" {
		pdf.SetFont("Times", "", 14)
		pdf.SetXY(sigX, bottomY+49)
		pdf.CellFormat(sigW, 7, "NIP. "+tr(principalNIP), "", 0, "C", false, 0, "")
	}
}

// ─── HELPERS ─────────────────────────────────────────────────────────────────

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func (r *coverPdfRepository) embedBase64Image(pdf *gofpdf.Fpdf, b64 string, x, y, w, h float64) {
	embedBase64PDFImage(pdf, b64, x, y, w, h)
}
