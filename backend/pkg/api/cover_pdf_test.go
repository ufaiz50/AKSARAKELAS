package api

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"strings"
	"testing"
	"time"

	"github.com/jung-kurt/gofpdf"

	"golang-rest-api-template/pkg/models"
)

// testLogoDataURL is a valid 1x1 PNG used to exercise image embedding without
// depending on seed files on disk.
const testLogoDataURL = "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAIAAACQd1PeAAAADElEQVR4nGP4z8AAAAMBAQDJ/pLvAAAAAElFTkSuQmCC"

func biodataTestStudent() models.Student {
	tgl, _ := time.Parse("2006-01-02", "2019-02-16")
	return models.Student{
		Nama:                    "Budi <b>",
		NIS:                     "1",
		NISN:                    "2",
		TempatLahir:             "Kendal",
		TanggalLahir:            &tgl,
		Agama:                   "Islam",
		JenisKelamin:            "L",
		NamaAyah:                "Masluri",
		PekerjaanAyah:           "Nelayan",
		NamaIbu:                 "Rokhiyatun",
		AlamatOrangtuaJalan:     "Kel. Karangsari RT 5 RW 5",
		AlamatOrangtuaKecamatan: "Kec. Kendal",
		AlamatOrangtuaKabupaten: "Kab. Kendal",
		NamaWali:                "Pak Wali",
		PekerjaanWali:           "Guru",
		AlamatWaliJalan:         "Jl. Merdeka",
		AlamatWaliKecamatan:     "Kec. Kendal",
		AlamatWaliKabupaten:     "Kab. Kendal",
	}
}

func TestBuildCoverBiodataHTML_Watermark(t *testing.T) {
	s := models.Student{Nama: "Budi <b>", NIS: "1", NISN: "2"}
	school := models.School{Name: "TK X", ReportPlace: "Kendal", ReportDate: "1 Januari 2026"}

	html := buildCoverBiodataHTML(s, school, coverContext{Semester: 2, AcademicYear: "2025/2026", Watermark: "data:image/png;base64,AAAA"})
	if strings.Count(html, `class="wm"`) != 2 {
		t.Fatalf("expected watermark on both pages")
	}
	for _, want := range []string{
		"SEMESTER 2", "TAHUN AJARAN 2025/2026", "Jawa Tengah",
		"Kendal, 1 Januari 2026", "Budi &lt;b&gt;",
		"BIODATA PESERTA DIDIK", "Nama Bapak", "Nama Ibu", "Nama Wali",
		"Mengetahui", "Kepala TK X",
		"font-size: 14pt", "'Times New Roman'", "text-decoration: underline",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("missing %q", want)
		}
	}
	// Old numbered "Data Diri" layout must be gone.
	for _, obsolete := range []string{"DATA DIRI PESERTA DIDIK", "Nama Panggilan", "Diterima di TK tanggal", ">12.<"} {
		if strings.Contains(html, obsolete) {
			t.Errorf("obsolete biodata content %q still present", obsolete)
		}
	}

	// Disabled school-logo watermark: the school logo only appears in its normal
	// position on the cover, and .logo-wm CSS/img must not be emitted.
	withLogoDisabled := school
	withLogoDisabled.Logo = testLogoDataURL
	withLogoDisabled.ReportWatermarkEnabled = false
	html = buildCoverBiodataHTML(s, withLogoDisabled, coverContext{Semester: 1, AcademicYear: "2025/2026"})
	if strings.Contains(html, `class="logo-wm"`) || strings.Contains(html, `.logo-wm`) || strings.Contains(html, "opacity: 0.12") {
		t.Fatalf("centered school-logo watermark must not be rendered when disabled")
	}
	if !strings.Contains(html, `alt="Logo"`) || !strings.Contains(html, "z-index: 2; width: 100%; height: 100%;") {
		t.Errorf("normal cover logo / content stacking CSS (z-index: 2) missing")
	}

	// Enabled school-logo watermark with non-empty logo emits .logo-wm CSS and
	// <img> on BOTH Cover and Biodata pages, with .content sitting at z-index: 2.
	withLogoEnabled := school
	withLogoEnabled.Logo = testLogoDataURL
	withLogoEnabled.ReportWatermarkEnabled = true
	html = buildCoverBiodataHTML(s, withLogoEnabled, coverContext{Semester: 1, AcademicYear: "2025/2026"})
	if strings.Count(html, `class="logo-wm"`) != 2 {
		t.Fatalf("expected logo-wm on both cover and biodata pages, got count=%d", strings.Count(html, `class="logo-wm"`))
	}
	for _, want := range []string{
		`.logo-wm { position: absolute; top: 50%; left: 50%; transform: translate(-50%, -50%); width: 95mm; height: 95mm; object-fit: contain; opacity: 0.12; z-index: 1; pointer-events: none; }`,
		`.content { position: relative; z-index: 2; width: 100%; height: 100%; }`,
		`<img class="logo-wm" src="` + testLogoDataURL + `" alt="">`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("enabled logo watermark HTML missing %q", want)
		}
	}

	// Enabled with blank/whitespace logo must NOT emit .logo-wm CSS or <img>.
	withBlankLogo := school
	withBlankLogo.Logo = "   \t\n  "
	withBlankLogo.ReportWatermarkEnabled = true
	html = buildCoverBiodataHTML(s, withBlankLogo, coverContext{Semester: 1, AcademicYear: "2025/2026"})
	if strings.Contains(html, `class="logo-wm"`) || strings.Contains(html, `.logo-wm`) || strings.Contains(html, "opacity: 0.12") {
		t.Fatalf("centered school-logo watermark must not be rendered when logo is blank")
	}

	html = buildCoverBiodataHTML(s, school, coverContext{Semester: 1, AcademicYear: "2025/2026"})
	if strings.Contains(html, `class="wm"`) || strings.Contains(html, `class="logo-wm"`) {
		t.Fatalf("no watermark expected when unmapped and no logo")
	}
}

func TestBuildBioRows_MatchesSampleRaport(t *testing.T) {
	rows := buildBioRows(biodataTestStudent())
	for _, want := range []string{
		`<tr><td>Nama Lengkap</td><td>:</td><td>Budi &lt;b&gt;</td></tr>`,
		`<tr><td>NIS</td><td>:</td><td>1</td></tr>`,
		`<tr><td>Tempat Tanggal Lahir</td><td>:</td><td>Kendal, 16 Februari 2019</td></tr>`,
		`<tr><td>Jenis Kelamin</td><td>:</td><td>Laki-laki</td></tr>`,
		`<tr class="section-head"><td colspan="3">Orang Tua</td></tr>`,
		`<tr><td>Nama Bapak</td><td>:</td><td>Masluri</td></tr>`,
		`<tr><td>Nama Ibu</td><td>:</td><td>Rokhiyatun</td></tr>`,
		`<tr><td>Nama Wali</td><td>:</td><td>Pak Wali</td></tr>`,
		`<tr><td>Alamat</td><td>:</td><td>Kel. Karangsari RT 5 RW 5, Kec. Kendal, Kab. Kendal</td></tr>`,
		`class="spacer"`,
	} {
		if !strings.Contains(rows, want) {
			t.Errorf("missing biodata row %q", want)
		}
	}
	if strings.Contains(rows, "Nama Panggilan") || strings.Contains(rows, "Anak Ke") || strings.Contains(rows, "Wali Siswa") {
		t.Errorf("numbered/legacy biodata fields must not be rendered: %s", rows)
	}
}

func TestCoverBiodataHelpers(t *testing.T) {
	tgl, _ := time.Parse("2006-01-02", "2019-02-16")
	if got := indonesianDate(tgl); got != "16 Februari 2019" {
		t.Errorf("indonesianDate = %q", got)
	}
	for _, tc := range []struct{ in, want string }{
		{"L", "Laki-laki"}, {"laki-laki", "Laki-laki"}, {"LAKI-LAKI", "Laki-laki"},
		{"P", "Perempuan"}, {"Perempuan", "Perempuan"}, {"", "-"},
	} {
		if got := formatJenisKelamin(tc.in); got != tc.want {
			t.Errorf("formatJenisKelamin(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
	s := biodataTestStudent()
	if got := formatBirthDate(s); got != "Kendal, 16 Februari 2019" {
		t.Errorf("formatBirthDate = %q", got)
	}
	if got := formatParentAddress(s); got != "Kel. Karangsari RT 5 RW 5, Kec. Kendal, Kab. Kendal" {
		t.Errorf("formatParentAddress = %q", got)
	}
	if got := formatGuardianAddress(s); got != "Jl. Merdeka, Kec. Kendal, Kab. Kendal" {
		t.Errorf("formatGuardianAddress = %q", got)
	}
	s.AlamatOrangtuaKecamatan, s.AlamatOrangtuaKabupaten = "", ""
	if got := formatParentAddress(s); got != "Kel. Karangsari RT 5 RW 5" {
		t.Errorf("formatParentAddress with empty parts = %q", got)
	}
}

func TestRenderCoverPDF_WithWatermark(t *testing.T) {
	r := &coverPdfRepository{}
	pdf := gofpdf.New("P", "mm", "A4", "")
	pdf.SetAutoPageBreak(false, 0)
	ctx := coverContext{Semester: 1, AcademicYear: "2025/2026", Watermark: testLogoDataURL}
	s := biodataTestStudent()
	school := models.School{
		Name: "TK X", Kabupaten: "Kendal", Logo: testLogoDataURL,
		PrincipalName: "Ibu Y", PrincipalNIP: "19800101 200901 2 001",
		ReportPlace: "Kendal", ReportDate: "21 Desember 2024",
	}
	r.renderCoverPage(pdf, s, school, ctx)
	r.renderBiodataPage(pdf, s, school, ctx)
	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil || buf.Len() < 1000 || pdf.PageCount() != 2 {
		t.Fatalf("pdf err=%v len=%d pages=%d", err, buf.Len(), pdf.PageCount())
	}
	if alpha, blend := pdf.GetAlpha(); alpha != 1 || blend != "Normal" {
		t.Fatalf("watermark alpha not restored: alpha=%v blend=%q", alpha, blend)
	}
}

func TestRenderCoverPDF_WithSchoolLogoWatermark(t *testing.T) {
	r := &coverPdfRepository{}
	s := biodataTestStudent()

	// 1. Enabled logo watermark (without frame) renders 2 pages with /ca 0.12 on both pages and restores alpha.
	pdfEnabled := gofpdf.New("P", "mm", "A4", "")
	pdfEnabled.SetAutoPageBreak(false, 0)
	pdfEnabled.SetCompression(false)
	schoolEnabled := models.School{
		Name: "TK Pembina", Kabupaten: "Kendal", Logo: testLogoDataURL,
		ReportWatermarkEnabled: true,
		PrincipalName:          "Ibu Y", PrincipalNIP: "19800101 200901 2 001",
		ReportPlace:            "Kendal", ReportDate: "21 Desember 2026",
	}
	ctxNoFrame := coverContext{Semester: 1, AcademicYear: "2026/2027"}
	r.renderCoverPage(pdfEnabled, s, schoolEnabled, ctxNoFrame)
	r.renderBiodataPage(pdfEnabled, s, schoolEnabled, ctxNoFrame)
	var bufEnabled bytes.Buffer
	if err := pdfEnabled.Output(&bufEnabled); err != nil || bufEnabled.Len() < 1000 || pdfEnabled.PageCount() != 2 {
		t.Fatalf("enabled pdf err=%v len=%d pages=%d", err, bufEnabled.Len(), pdfEnabled.PageCount())
	}
	if alpha, blend := pdfEnabled.GetAlpha(); alpha != 1 || blend != "Normal" {
		t.Fatalf("alpha not restored: alpha=%v blend=%q", alpha, blend)
	}
	rawEnabled := bufEnabled.String()
	if !strings.Contains(rawEnabled, "/ca 0.12") && !strings.Contains(rawEnabled, "/CA 0.12") {
		t.Errorf("expected PDF ExtGState 0.12 opacity when cover/biodata logo watermark is enabled")
	}
	idxBio := strings.Index(rawEnabled, "(BIODATA PESERTA DIDIK)")
	if idxBio <= 0 {
		t.Fatalf("expected BIODATA PESERTA DIDIK marker in PDF stream")
	}
	if !strings.Contains(rawEnabled[:idxBio], "/GS") {
		t.Errorf("expected Page 1 (Cover) stream to draw translucent logo watermark (/GS)")
	}
	if !strings.Contains(rawEnabled[idxBio:], "/GS") {
		t.Errorf("expected Page 2 (Biodata) stream to draw translucent logo watermark (/GS)")
	}

	// 2. Combined frame watermark + centered school logo watermark produces valid 2-page PDF with /ca 0.12 and restored alpha.
	pdfCombined := gofpdf.New("P", "mm", "A4", "")
	pdfCombined.SetAutoPageBreak(false, 0)
	pdfCombined.SetCompression(false)
	ctxWithFrame := coverContext{Semester: 1, AcademicYear: "2026/2027", Watermark: testLogoDataURL}
	r.renderCoverPage(pdfCombined, s, schoolEnabled, ctxWithFrame)
	r.renderBiodataPage(pdfCombined, s, schoolEnabled, ctxWithFrame)
	var bufCombined bytes.Buffer
	if err := pdfCombined.Output(&bufCombined); err != nil || bufCombined.Len() < 1000 || pdfCombined.PageCount() != 2 {
		t.Fatalf("combined pdf err=%v len=%d pages=%d", err, bufCombined.Len(), pdfCombined.PageCount())
	}
	if alpha, blend := pdfCombined.GetAlpha(); alpha != 1 || blend != "Normal" {
		t.Fatalf("combined alpha not restored: alpha=%v blend=%q", alpha, blend)
	}
	if !strings.Contains(bufCombined.String(), "/ca 0.12") && !strings.Contains(bufCombined.String(), "/CA 0.12") {
		t.Errorf("expected PDF ExtGState 0.12 opacity in combined frame + logo PDF")
	}

	// 3. Disabled logo watermark does NOT emit /ca 0.12.
	pdfDisabled := gofpdf.New("P", "mm", "A4", "")
	pdfDisabled.SetAutoPageBreak(false, 0)
	pdfDisabled.SetCompression(false)
	schoolDisabled := schoolEnabled
	schoolDisabled.ReportWatermarkEnabled = false
	r.renderCoverPage(pdfDisabled, s, schoolDisabled, ctxNoFrame)
	r.renderBiodataPage(pdfDisabled, s, schoolDisabled, ctxNoFrame)
	var bufDisabled bytes.Buffer
	if err := pdfDisabled.Output(&bufDisabled); err != nil || pdfDisabled.PageCount() != 2 {
		t.Fatalf("disabled pdf err=%v pages=%d", err, pdfDisabled.PageCount())
	}
	if strings.Contains(bufDisabled.String(), "/ca 0.12") || strings.Contains(bufDisabled.String(), "/CA 0.12") {
		t.Errorf("did not expect /ca 0.12 when ReportWatermarkEnabled=false")
	}

	// 4. SVG / corrupt PNG / invalid base64 fail-safe skip without breaking 2-page PDF generation.
	for _, tc := range []struct {
		name string
		logo string
	}{
		{"svg_data_url", "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10"></svg>`))},
		{"corrupt_png_header", "data:image/png;base64," + base64.StdEncoding.EncodeToString([]byte("\x89PNG\r\n\x1a\ncorrupt"))},
		{"invalid_base64", "not-valid-base64!!!"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pdf := gofpdf.New("P", "mm", "A4", "")
			pdf.SetAutoPageBreak(false, 0)
			failSchool := schoolEnabled
			failSchool.Logo = tc.logo
			r.renderCoverPage(pdf, s, failSchool, ctxNoFrame)
			r.renderBiodataPage(pdf, s, failSchool, ctxNoFrame)
			var buf bytes.Buffer
			if err := pdf.Output(&buf); err != nil || buf.Len() < 500 || pdf.PageCount() != 2 {
				t.Fatalf("expected fail-safe 2-page PDF for %s: err=%v len=%d pages=%d", tc.name, err, buf.Len(), pdf.PageCount())
			}
			if alpha, blend := pdf.GetAlpha(); alpha != 1 || blend != "Normal" {
				t.Fatalf("alpha not restored after %s: alpha=%v blend=%q", tc.name, alpha, blend)
			}
		})
	}
}

func TestReportTemplateNoLogoWatermark(t *testing.T) {
	view := reportView{SchoolLogo: testLogoDataURL, StudentName: "Budi"}
	var buf bytes.Buffer
	if err := reportTemplate.Execute(&buf, view); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	for _, absent := range []string{
		`class="report-logo-wm"`,
		`.report-logo-wm { position: fixed; top: 50%; left: 50%;`,
		`opacity: 0.12`,
	} {
		if strings.Contains(out, absent) {
			t.Errorf("centered logo watermark %q must not be rendered", absent)
		}
	}
	// The school logo is still shown in the document header.
	if !strings.Contains(out, `class="school-logo"`) {
		t.Errorf("header school logo must still render")
	}

	view.SchoolLogo = ""
	buf.Reset()
	if err := reportTemplate.Execute(&buf, view); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(buf.String(), `class="school-logo"`) {
		t.Errorf("header school logo must not be rendered when school has no logo")
	}
}

func TestRenderStudentReportPDF_NoLogoWatermark(t *testing.T) {
	r := &reportRepository{}
	pdf := gofpdf.New("P", "mm", "A4", "")
	view := reportView{SchoolLogo: testLogoDataURL, StudentName: "Budi", SchoolName: "TK X"}
	r.renderStudentReportPDF(pdf, view)
	pdf.AddPage()
	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil || buf.Len() < 1000 || pdf.PageCount() < 2 {
		t.Fatalf("pdf err=%v len=%d pages=%d", err, buf.Len(), pdf.PageCount())
	}
	if alpha, blend := pdf.GetAlpha(); alpha != 1 || blend != "Normal" {
		t.Fatalf("unexpected alpha state: alpha=%v blend=%q", alpha, blend)
	}
}

func TestReportTemplateWithLogoWatermark(t *testing.T) {
	view := reportView{
		SchoolLogo:             testLogoDataURL,
		ReportWatermarkEnabled: true,
		StudentName:            "Budi",
	}
	var buf bytes.Buffer
	if err := reportTemplate.Execute(&buf, view); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	for _, want := range []string{
		`class="report-logo-wm"`,
		`.report-logo-wm { position: fixed; top: 50%; left: 50%;`,
		`opacity: 0.12;`,
		`z-index: 2;`,
		`pointer-events: none;`,
		`.page-container { position: relative; z-index: 1;`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("expected enabled watermark HTML to contain %q", want)
		}
	}

	// Enabled without a school logo must not emit broken watermark img/CSS.
	view.SchoolLogo = "   "
	buf.Reset()
	if err := reportTemplate.Execute(&buf, view); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(buf.String(), `class="report-logo-wm"`) || strings.Contains(buf.String(), `opacity: 0.12`) {
		t.Errorf("watermark must not render when school logo is blank")
	}
}

func TestRenderStudentReportPDF_WithLogoWatermark_AndFailSafeFormats(t *testing.T) {
	r := &reportRepository{}

	// 1. Valid PNG logo with watermark enabled produces valid multi-page PDF and restores alpha.
	pdfWith := gofpdf.New("P", "mm", "A4", "")
	pdfWith.SetCompression(false)
	viewWith := reportView{
		SchoolLogo:             testLogoDataURL,
		ReportWatermarkEnabled: true,
		StudentName:            "Budi",
		SchoolName:             "TK Pembina",
	}
	r.renderStudentReportPDF(pdfWith, viewWith)
	pdfWith.AddPage()
	var bufWith bytes.Buffer
	if err := pdfWith.Output(&bufWith); err != nil || bufWith.Len() < 1000 || pdfWith.PageCount() < 2 {
		t.Fatalf("pdfWith err=%v len=%d pages=%d", err, bufWith.Len(), pdfWith.PageCount())
	}
	if alpha, blend := pdfWith.GetAlpha(); alpha != 1 || blend != "Normal" {
		t.Fatalf("alpha not restored: alpha=%v blend=%q", alpha, blend)
	}
	if !strings.Contains(bufWith.String(), "/ca 0.12") && !strings.Contains(bufWith.String(), "/CA 0.12") {
		t.Errorf("expected PDF ExtGState 0.12 opacity when watermark is enabled")
	}

	// 2. SVG or unparseable logo must fail-safe skip without breaking PDF generation.
	for _, tc := range []struct {
		name string
		logo string
	}{
		{"svg_data_url", "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10"></svg>`))},
		{"corrupt_png_header", "data:image/png;base64," + base64.StdEncoding.EncodeToString([]byte("\x89PNG\r\n\x1a\ncorrupt"))},
		{"invalid_base64", "not-valid-base64!!!"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pdf := gofpdf.New("P", "mm", "A4", "")
			view := reportView{
				SchoolLogo:             tc.logo,
				ReportWatermarkEnabled: true,
				StudentName:            "Budi",
				SchoolName:             "TK Pembina",
			}
			r.renderStudentReportPDF(pdf, view)
			var buf bytes.Buffer
			if err := pdf.Output(&buf); err != nil || buf.Len() < 500 {
				t.Fatalf("expected fail-safe PDF generation for %s: err=%v len=%d", tc.name, err, buf.Len())
			}
			if alpha, blend := pdf.GetAlpha(); alpha != 1 || blend != "Normal" {
				t.Fatalf("alpha not restored after %s: alpha=%v blend=%q", tc.name, alpha, blend)
			}
		})
	}
}

func TestRenderStudentReportPDF_MultiStudentWatermarkStateReset(t *testing.T) {
	r := &reportRepository{}
	pdf := gofpdf.New("P", "mm", "A4", "")
	pdf.SetCompression(false)

	// Student 1: watermark ENABLED
	r.renderStudentReportPDF(pdf, reportView{
		SchoolLogo:             testLogoDataURL,
		ReportWatermarkEnabled: true,
		StudentName:            "Siswa Satu",
		SchoolName:             "TK Pembina",
	})
	// Student 2 on the SAME Fpdf instance: watermark DISABLED
	r.renderStudentReportPDF(pdf, reportView{
		SchoolLogo:             testLogoDataURL,
		ReportWatermarkEnabled: false,
		StudentName:            "Siswa Dua",
		SchoolName:             "TK Muslimat",
	})

	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		t.Fatalf("pdf output err=%v", err)
	}
	raw := buf.String()

	// Find each page's stream content in uncompressed PDF:
	// Student 1's page must invoke ExtGState (/GS1 gs) for 0.12 watermark opacity;
	// Student 2's page must NOT contain /GS1 gs (no watermark leak).
	idxSiswa1 := strings.Index(raw, "(Siswa Satu)")
	idxSiswa2 := strings.Index(raw, "(Siswa Dua)")
	if idxSiswa1 < 0 || idxSiswa2 < 0 || idxSiswa2 <= idxSiswa1 {
		t.Fatalf("expected both students in PDF stream (idx1=%d idx2=%d)", idxSiswa1, idxSiswa2)
	}

	page1Segment := raw[:idxSiswa1]
	page2Segment := raw[idxSiswa1:idxSiswa2]

	if !strings.Contains(page1Segment, "/GS") {
		t.Errorf("expected Student 1 page stream to draw translucent watermark (/GS ExtGState)")
	}
	if strings.Contains(page2Segment, "/GS") {
		t.Errorf("Student 1 watermark state leaked into Student 2 page stream!")
	}
}

func TestReportTemplateAlwaysRendersParentReflection(t *testing.T) {
	view := reportView{StudentName: "Budi"}
	var buf bytes.Buffer
	if err := reportTemplate.Execute(&buf, view); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	for _, want := range []string{
		`class="parent-reflection-card"`,
		`Refleksi Orang Tua:`,
		`style="min-height: 96px;"`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(out, `(draft)`) {
		t.Errorf("reflection status must not be printed on the report card")
	}

	// A filled reflection still renders its text (but never the status label).
	view.ParentReflectionText = "Anak makin rajin membaca."
	view.ParentReflectionStatus = "draft"
	buf.Reset()
	if err := reportTemplate.Execute(&buf, view); err != nil {
		t.Fatal(err)
	}
	out = buf.String()
	if !strings.Contains(out, "Anak makin rajin membaca.") {
		t.Errorf("filled parent reflection text missing")
	}
	if strings.Contains(out, `(draft)`) {
		t.Errorf("reflection status must not be printed on the report card")
	}
}

func TestRenderStudentReportPDFAlwaysRendersParentReflection(t *testing.T) {
	r := &reportRepository{}
	pdf := gofpdf.New("P", "mm", "A4", "")
	pdf.SetCompression(false)
	view := reportView{
		StudentName: "Budi", SchoolName: "TK X",
		HomeroomNote: "Sudah mandiri.", VerificationID: "VER-1",
	}
	r.renderStudentReportPDF(pdf, view)
	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil || buf.Len() < 1000 {
		t.Fatalf("pdf err=%v len=%d", err, buf.Len())
	}
	if !strings.Contains(buf.String(), "Refleksi Orang Tua:") {
		t.Errorf("PDF must always render the parent reflection label")
	}

	// A filled reflection is included verbatim, without a status suffix.
	pdf2 := gofpdf.New("P", "mm", "A4", "")
	pdf2.SetCompression(false)
	view.ParentReflectionText = "Anak makin rajin membaca."
	view.ParentReflectionStatus = "draft"
	r.renderStudentReportPDF(pdf2, view)
	buf.Reset()
	if err := pdf2.Output(&buf); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if !strings.Contains(out, "Refleksi Orang Tua:") || !strings.Contains(out, "Anak makin rajin membaca.") {
		t.Errorf("PDF must render the filled parent reflection")
	}
	if strings.Contains(out, `(draft)`) {
		t.Errorf("reflection status must not be printed on the report card")
	}
}

func TestBiodataAndDocx_PrincipalNIP_TrimmedAndHiddenWhenEmpty(t *testing.T) {
	s := biodataTestStudent()

	t.Run("cover_biodata_HTML_shows_trimmed_NIP_and_hides_when_empty_or_whitespace", func(t *testing.T) {
		withNIP := models.School{Name: "TK X", PrincipalName: "Ibu Y", PrincipalNIP: "  19800101 200901 2 001  "}
		htmlWith := buildCoverBiodataHTML(s, withNIP, coverContext{Semester: 1, AcademicYear: "2026/2027"})
		if !strings.Contains(htmlWith, `<div class="sig-nip">NIP. 19800101 200901 2 001</div>`) {
			t.Errorf("expected trimmed NIP. in biodata HTML, got:\n%s", htmlWith)
		}

		for _, emptyNIP := range []string{"", "   \t\n  "} {
			noNIP := models.School{Name: "TK X", PrincipalName: "Ibu Y", PrincipalNIP: emptyNIP}
			htmlNo := buildCoverBiodataHTML(s, noNIP, coverContext{Semester: 1, AcademicYear: "2026/2027"})
			if strings.Contains(htmlNo, "NIP.") || strings.Contains(htmlNo, `<div class="sig-nip">`) {
				t.Errorf("expected NIP label & div hidden for empty/whitespace NIP %q", emptyNIP)
			}
		}
	})

	t.Run("cover_biodata_PDF_shows_trimmed_NIP_and_hides_when_empty_or_whitespace", func(t *testing.T) {
		r := &coverPdfRepository{}

		pdfWith := gofpdf.New("P", "mm", "A4", "")
		pdfWith.SetAutoPageBreak(false, 0)
		pdfWith.SetCompression(false)
		r.renderBiodataPage(pdfWith, s, models.School{Name: "TK X", PrincipalName: "Ibu Y", PrincipalNIP: "  198001012009  "}, coverContext{})
		var bufWith bytes.Buffer
		if err := pdfWith.Output(&bufWith); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(bufWith.String(), "NIP. 198001012009") {
			t.Errorf("expected trimmed NIP. in biodata PDF")
		}

		for _, emptyNIP := range []string{"", "   "} {
			pdfNo := gofpdf.New("P", "mm", "A4", "")
			pdfNo.SetAutoPageBreak(false, 0)
			pdfNo.SetCompression(false)
			r.renderBiodataPage(pdfNo, s, models.School{Name: "TK X", PrincipalName: "Ibu Y", PrincipalNIP: emptyNIP}, coverContext{})
			var bufNo bytes.Buffer
			if err := pdfNo.Output(&bufNo); err != nil {
				t.Fatal(err)
			}
			if strings.Contains(bufNo.String(), "NIP.") {
				t.Errorf("expected NIP. hidden in biodata PDF for NIP=%q", emptyNIP)
			}
		}
	})

	t.Run("docx_placeholders_and_biodata_XML_trim_and_hide_empty_NIP", func(t *testing.T) {
		valsEmpty := buildPlaceholderValues(s, models.School{Name: "TK X", PrincipalName: "Ibu Y", PrincipalNIP: "   "}, "2026/2027", "1")
		if valsEmpty["PrincipalNIP"] != "" {
			t.Fatalf("expected empty PrincipalNIP placeholder (not '-'), got %q", valsEmpty["PrincipalNIP"])
		}

		valsSet := buildPlaceholderValues(s, models.School{Name: "TK X", PrincipalName: "Ibu Y", PrincipalNIP: "  19750505  "}, "2026/2027", "1")
		if valsSet["PrincipalNIP"] != "19750505" {
			t.Fatalf("expected trimmed PrincipalNIP '19750505', got %q", valsSet["PrincipalNIP"])
		}

		// Build minimal DOCX zip with NIP. {{PrincipalNIP}} and {{PrincipalNIP}}
		var docxBuf bytes.Buffer
		zw := zip.NewWriter(&docxBuf)
		fw, err := zw.Create("word/document.xml")
		if err != nil {
			t.Fatal(err)
		}
		_, _ = fw.Write([]byte(`<?xml version="1.0"?><w:document><w:body><w:p><w:r><w:t>{{PrincipalName}}</w:t></w:r></w:p><w:p><w:r><w:t>NIP. {{PrincipalNIP}}</w:t></w:r></w:p></w:body></w:document>`))
		if err := zw.Close(); err != nil {
			t.Fatal(err)
		}
		tplB64 := base64.StdEncoding.EncodeToString(docxBuf.Bytes())

		filledEmpty, err := GenerateFilledDocx(tplB64, s, models.School{Name: "TK X", PrincipalName: "Ibu Y", PrincipalNIP: "  "}, "2026/2027", "1")
		if err != nil {
			t.Fatal(err)
		}
		xmlEmpty, err := readDocxXML(filledEmpty)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(xmlEmpty, "NIP.") || strings.Contains(xmlEmpty, "NIP. -") || strings.Contains(xmlEmpty, "<w:t>-</w:t>") {
			t.Errorf("expected DOCX placeholder replacement to hide NIP. and '-' when empty, got:\n%s", xmlEmpty)
		}

		filledWith, err := GenerateFilledDocx(tplB64, s, models.School{Name: "TK X", PrincipalName: "Ibu Y", PrincipalNIP: "  19750505  "}, "2026/2027", "1")
		if err != nil {
			t.Fatal(err)
		}
		xmlWith, err := readDocxXML(filledWith)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(xmlWith, "NIP. 19750505") {
			t.Errorf("expected DOCX placeholder replacement to include trimmed NIP, got:\n%s", xmlWith)
		}

		// Biodata XML signature block
		bioEmpty := string(generateBiodataDocxXML(s, models.School{Name: "TK X", PrincipalName: "Ibu Y", PrincipalNIP: "   "}))
		if strings.Contains(bioEmpty, "NIP:") {
			t.Errorf("expected biodata DOCX XML to hide NIP: when whitespace-only, got:\n%s", bioEmpty)
		}
		bioWith := string(generateBiodataDocxXML(s, models.School{Name: "TK X", PrincipalName: "Ibu Y", PrincipalNIP: "  19750505  "}))
		if !strings.Contains(bioWith, "NIP: 19750505") {
			t.Errorf("expected biodata DOCX XML to contain trimmed NIP: 19750505, got:\n%s", bioWith)
		}
	})
}

func TestReportTemplateScreenPerPageWatermarkLayer(t *testing.T) {
	view := reportView{
		SchoolLogo:             testLogoDataURL,
		ReportWatermarkEnabled: true,
		StudentName:            "Budi",
	}
	var buf bytes.Buffer
	if err := reportTemplate.Execute(&buf, view); err != nil {
		t.Fatal(err)
	}
	out := buf.String()

	for _, want := range []string{
		"@media screen",
		".report-logo-wm { display: none; }",
		".report-wm-layer",
		".report-wm-page",
		"height: 297mm",
		"@media print",
		".report-wm-layer { display: none !important; }",
		`class="report-wm-layer"`,
		`<div class="report-wm-page">`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("expected enabled screen watermark HTML/CSS to contain %q", want)
		}
	}

	if slotCount := strings.Count(out, `<div class="report-wm-page">`); slotCount < 4 {
		t.Errorf("expected >= 4 .report-wm-page slots, got %d", slotCount)
	}

	if strings.Contains(strings.ToLower(out), "<script") {
		t.Errorf("template must not contain <script> tags")
	}

	// Larger report view scales slots up cleanly within [4, 16].
	largeView := reportView{
		SchoolLogo:             testLogoDataURL,
		ReportWatermarkEnabled: true,
		StudentName:            "Budi",
		Narratives:             make([]reportNarrativeView, 6),
		Groups: []ReportGroupData{
			{GroupName: "G1", Rows: make([]reportRow, 30)},
		},
		HealthRows: make([]reportHealthRow, 13),
	}
	buf.Reset()
	if err := reportTemplate.Execute(&buf, largeView); err != nil {
		t.Fatal(err)
	}
	largeCount := strings.Count(buf.String(), `<div class="report-wm-page">`)
	if largeCount <= 4 || largeCount > 16 {
		t.Errorf("expected scaled .report-wm-page count in (4, 16], got %d", largeCount)
	}

	// Disabled or blank logo must emit none of the watermark CSS or HTML.
	for _, tc := range []struct {
		name string
		view reportView
	}{
		{
			name: "disabled",
			view: reportView{SchoolLogo: testLogoDataURL, ReportWatermarkEnabled: false, StudentName: "Budi"},
		},
		{
			name: "blank_logo",
			view: reportView{SchoolLogo: "   ", ReportWatermarkEnabled: true, StudentName: "Budi"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			buf.Reset()
			if err := reportTemplate.Execute(&buf, tc.view); err != nil {
				t.Fatal(err)
			}
			disabledOut := buf.String()
			for _, absent := range []string{
				".report-logo-wm",
				".report-wm-layer",
				".report-wm-page",
				"opacity: 0.12",
			} {
				if strings.Contains(disabledOut, absent) {
					t.Errorf("%s: expected %q to be absent", tc.name, absent)
				}
			}
		})
	}
}

func TestFormatReportDateID(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"iso_date", "2026-12-19", "19 Desember 2026"},
		{"iso_single_digit_day_and_january", "2026-01-05", "5 Januari 2026"},
		{"iso_with_whitespace", "  2026-12-19 \n ", "19 Desember 2026"},
		{"rfc3339", "2026-12-19T00:00:00+07:00", "19 Desember 2026"},
		{"datetime_space", "2026-01-05 15:04:05", "5 Januari 2026"},
		{"dmy_dash", "05-01-2026", "5 Januari 2026"},
		{"already_formatted_id", "20 Juni 2026", "20 Juni 2026"},
		{"already_formatted_id_trimmed", "  20 Juni 2026  ", "20 Juni 2026"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := formatReportDateID(tc.in); got != tc.want {
				t.Fatalf("formatReportDateID(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}

	englishMonths := []string{
		"January", "February", "March", "April", "May", "June",
		"July", "August", "September", "October", "November", "December",
	}
	for _, emptyIn := range []string{"", "   \t\n  "} {
		got := formatReportDateID(emptyIn)
		if got == "" {
			t.Fatalf("formatReportDateID(%q) returned empty string", emptyIn)
		}
		for _, en := range englishMonths {
			if strings.Contains(got, en) {
				t.Fatalf("formatReportDateID(%q) = %q must not contain English month %q", emptyIn, got, en)
			}
		}
		hasIndoMonth := false
		for _, idMonth := range indoMonths {
			if strings.Contains(got, idMonth) {
				hasIndoMonth = true
				break
			}
		}
		if !hasIndoMonth {
			t.Fatalf("formatReportDateID(%q) = %q must contain an Indonesian month name", emptyIn, got)
		}
	}
}

func TestCoverBiodataReportDateFormatting_HTMLAndPDF(t *testing.T) {
	r := &coverPdfRepository{}
	s := biodataTestStudent()

	for _, tc := range []struct {
		name       string
		reportDate string
		wantPlace  string
	}{
		{"iso_december", "2026-12-19", "Kendal, 19 Desember 2026"},
		{"iso_january", "2026-01-05", "Kendal, 5 Januari 2026"},
		{"already_formatted", "20 Juni 2026", "Kendal, 20 Juni 2026"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			school := models.School{
				Name: "TK X", Kabupaten: "Kendal", PrincipalName: "Ibu Y",
				ReportPlace: "Kendal", ReportDate: tc.reportDate,
			}

			htmlOut := buildCoverBiodataHTML(s, school, coverContext{Semester: 1, AcademicYear: "2026/2027"})
			if !strings.Contains(htmlOut, tc.wantPlace) {
				t.Errorf("biodata HTML missing %q", tc.wantPlace)
			}
			if tc.reportDate != tc.wantPlace && strings.Contains(tc.reportDate, "-") && strings.Contains(htmlOut, "Kendal, "+tc.reportDate) {
				t.Errorf("biodata HTML still contains raw ISO date %q", tc.reportDate)
			}

			pdf := gofpdf.New("P", "mm", "A4", "")
			pdf.SetAutoPageBreak(false, 0)
			pdf.SetCompression(false)
			r.renderBiodataPage(pdf, s, school, coverContext{Semester: 1, AcademicYear: "2026/2027"})
			var buf bytes.Buffer
			if err := pdf.Output(&buf); err != nil {
				t.Fatal(err)
			}
			pdfOut := buf.String()
			if !strings.Contains(pdfOut, tc.wantPlace) {
				t.Errorf("biodata PDF missing %q", tc.wantPlace)
			}
			if strings.Contains(tc.reportDate, "-") && strings.Contains(pdfOut, "Kendal, "+tc.reportDate) {
				t.Errorf("biodata PDF still contains raw ISO date %q", tc.reportDate)
			}
		})
	}

	t.Run("empty_report_date_uses_indonesian_month", func(t *testing.T) {
		school := models.School{
			Name: "TK X", Kabupaten: "Kendal", PrincipalName: "Ibu Y",
			ReportPlace: "Kendal", ReportDate: "",
		}
		got := reportPlaceDate(school)
		if !strings.HasPrefix(got, "Kendal, ") {
			t.Fatalf("expected prefix 'Kendal, ', got %q", got)
		}
		hasIndo := false
		for _, m := range indoMonths {
			if strings.Contains(got, m) {
				hasIndo = true
				break
			}
		}
		if !hasIndo {
			t.Fatalf("expected Indonesian month in %q", got)
		}

		htmlOut := buildCoverBiodataHTML(s, school, coverContext{Semester: 1, AcademicYear: "2026/2027"})
		if !strings.Contains(htmlOut, got) {
			t.Errorf("biodata HTML missing %q", got)
		}

		pdf := gofpdf.New("P", "mm", "A4", "")
		pdf.SetAutoPageBreak(false, 0)
		pdf.SetCompression(false)
		r.renderBiodataPage(pdf, s, school, coverContext{Semester: 1, AcademicYear: "2026/2027"})
		var buf bytes.Buffer
		if err := pdf.Output(&buf); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(buf.String(), got) {
			t.Errorf("biodata PDF missing %q", got)
		}
	})
}
