package api

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"fmt"
	"golang-rest-api-template/pkg/cache"
	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/models"
	"io"
	"net/http"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
)

// ─────────────────────────────────────────────────────────────────────────────
// Repository
// ─────────────────────────────────────────────────────────────────────────────

type docxTemplateRepository struct {
	DB    database.Database
	Cache *cache.TenantCache
}

func NewDocxTemplateRepository(db database.Database) *docxTemplateRepository {
	return &docxTemplateRepository{DB: db}
}

// requireSchoolID resolves the school ID for template management endpoints.
// For super_admin: requires school_id as a query param (?school_id=...).
// For other roles: uses the school_id from the JWT context.
func requireSchoolID(c *gin.Context) (*string, string, bool) {
	schoolID, role, ok := requireTenant(c)
	if !ok {
		return nil, role, false
	}
	if role == "super_admin" && schoolID == nil {
		// Always read from query param for super_admin
		// (works for both multipart POST and DELETE/GET)
		sid := strings.TrimSpace(c.Query("school_id"))
		if sid == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "super_admin harus menyertakan ?school_id= di URL"})
			return nil, role, false
		}
		return &sid, role, true
	}
	if schoolID == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "missing school context"})
		return nil, role, false
	}
	return schoolID, role, true
}

// ─────────────────────────────────────────────────────────────────────────────
// Placeholder format: {{PlaceholderName}}
// ─────────────────────────────────────────────────────────────────────────────

var placeholderRegex = regexp.MustCompile(`\{\{([A-Za-z][A-Za-z0-9_]*)\}\}`)
var emptyPrincipalNIPLabelRegex = regexp.MustCompile(`(?i)\bNIP[.:]?\s*\{\{PrincipalNIP\}\}`)

// ─────────────────────────────────────────────────────────────────────────────
// Supported placeholders (for documentation/hint to user)
// ─────────────────────────────────────────────────────────────────────────────

var SupportedPlaceholders = []string{
	"StudentName",
	"NIS",
	"NISN",
	"ClassName",
	"SchoolName",
	"NPSN",
	"Desa",
	"Kecamatan",
	"Kabupaten",
	"PrincipalName",
	"PrincipalNIP",
	"TTL",
	"NamaAyah",
	"NamaIbu",
	"NamaWali",
	"OrangtuaHP",
	"AcademicYear",
	"Semester",
}

// ─────────────────────────────────────────────────────────────────────────────
// POST /reports/cover-template/upload
// Accepts multipart/form-data with field "file" (.docx)
// Also accepts JSON body with {"docx_base64": "...", "filename": "..."}
// ─────────────────────────────────────────────────────────────────────────────

const (
	maxDocxUploadSize           = 10 << 20 // 10 MB
	maxZipEntryUncompressedSize = 20 << 20 // 20 MB per ZIP entry
)

func readBoundedZipEntry(f *zip.File, limit int64) ([]byte, error) {
	if f.UncompressedSize64 > uint64(limit) {
		return nil, fmt.Errorf("archive entry %q exceeds maximum allowed size", f.Name)
	}
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	data, err := io.ReadAll(io.LimitReader(rc, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("archive entry %q exceeds maximum allowed size", f.Name)
	}
	return data, nil
}

func (r *docxTemplateRepository) UploadCoverTemplate(c *gin.Context) {
	schoolID, _, ok := requireSchoolID(c)
	if !ok {
		return
	}

	// Base64 JSON expands size by ~4/3; cap raw request body accordingly.
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, int64(maxDocxUploadSize)*2)

	var docxBytes []byte
	var filename string

	// Try multipart file upload first
	file, header, err := c.Request.FormFile("file")
	if err == nil {
		defer file.Close()
		filename = header.Filename
		docxBytes, err = io.ReadAll(io.LimitReader(file, maxDocxUploadSize+1))
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "gagal membaca file"})
			return
		}
		if len(docxBytes) > maxDocxUploadSize {
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "ukuran template .docx maksimal 10 MB"})
			return
		}
	} else {
		// Try JSON body with base64
		var body struct {
			DocxBase64 string `json:"docx_base64"`
			Filename   string `json:"filename"`
		}
		if err2 := c.ShouldBindJSON(&body); err2 != nil || body.DocxBase64 == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "kirim file .docx via multipart 'file' atau JSON docx_base64"})
			return
		}
		docxBytes, err = base64.StdEncoding.DecodeString(body.DocxBase64)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "docx_base64 tidak valid"})
			return
		}
		if len(docxBytes) > maxDocxUploadSize {
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "ukuran template .docx maksimal 10 MB"})
			return
		}
		filename = body.Filename
	}

	// Validate it's a valid DOCX (ZIP) file
	if !isValidDocx(docxBytes) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "file bukan format .docx yang valid"})
		return
	}

	// Extract placeholders
	placeholders, err := extractDocxPlaceholders(docxBytes)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "gagal menganalisis file docx: " + err.Error()})
		return
	}

	// Save to DB
	docxBase64 := base64.StdEncoding.EncodeToString(docxBytes)
	var school models.School
	if err := r.DB.Where("id = ?", *schoolID).First(&school).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "sekolah tidak ditemukan", "detail": err.Error()})
		return
	}

	if err := r.DB.Model(&school).Updates(map[string]interface{}{
		"cover_docx":      docxBase64,
		"cover_docx_name": filename,
	}).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "gagal menyimpan template"})
		return
	}

	if r.Cache != nil {
		_ = r.Cache.Invalidate(c.Request.Context(), school.ID, cache.NamespaceSchoolProfile)
	}

	if placeholders == nil {
		placeholders = []string{}
	}
	c.JSON(http.StatusOK, gin.H{
		"message":      "Template Word berhasil diupload",
		"filename":     filename,
		"placeholders": placeholders,
		"supported":    SupportedPlaceholders,
	})
}

// ─────────────────────────────────────────────────────────────────────────────
// GET /reports/cover-template/placeholders
// Returns list of {{placeholders}} detected in the school's DOCX template
// ─────────────────────────────────────────────────────────────────────────────

func (r *docxTemplateRepository) GetCoverTemplatePlaceholders(c *gin.Context) {
	schoolID, _, ok := requireSchoolID(c)
	if !ok {
		return
	}

	var school models.School
	if err := r.DB.Where("id = ?", *schoolID).First(&school).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "sekolah tidak ditemukan"})
		return
	}

	if school.CoverDocx == "" {
		c.JSON(http.StatusOK, gin.H{
			"has_template": false,
			"filename":     "",
			"placeholders": []string{},
			"supported":    SupportedPlaceholders,
		})
		return
	}

	docxBytes, err := base64.StdEncoding.DecodeString(school.CoverDocx)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "template tersimpan tidak dapat dibaca"})
		return
	}

	placeholders, err := extractDocxPlaceholders(docxBytes)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "gagal menganalisis template: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"has_template": true,
		"filename":     school.CoverDocxName,
		"placeholders": placeholders,
		"supported":    SupportedPlaceholders,
	})
}

// ─────────────────────────────────────────────────────────────────────────────
// DELETE /reports/cover-template
// Removes the DOCX template (fallback to HTML/default cover)
// ─────────────────────────────────────────────────────────────────────────────

func (r *docxTemplateRepository) DeleteCoverTemplate(c *gin.Context) {
	schoolID, _, ok := requireSchoolID(c)
	if !ok {
		return
	}

	var school models.School
	if err := r.DB.Where("id = ?", *schoolID).First(&school).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "sekolah tidak ditemukan"})
		return
	}

	if err := r.DB.Model(&school).Updates(map[string]interface{}{
		"cover_docx":      "",
		"cover_docx_name": "",
	}).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "gagal menghapus template"})
		return
	}

	if r.Cache != nil {
		_ = r.Cache.Invalidate(c.Request.Context(), school.ID, cache.NamespaceSchoolProfile)
	}

	c.JSON(http.StatusOK, gin.H{"message": "Template Word berhasil dihapus"})
}

// ─────────────────────────────────────────────────────────────────────────────
// CORE: Parse DOCX XML and extract unique {{placeholders}}
// ─────────────────────────────────────────────────────────────────────────────

func extractDocxPlaceholders(docxBytes []byte) ([]string, error) {
	xmlContent, err := readDocxXML(docxBytes)
	if err != nil {
		return nil, err
	}

	// Merge XML runs within each paragraph before scanning
	merged := mergeDocxRuns(xmlContent)

	matches := placeholderRegex.FindAllStringSubmatch(merged, -1)
	seen := make(map[string]bool)
	var result []string
	for _, m := range matches {
		if !seen[m[1]] {
			seen[m[1]] = true
			result = append(result, m[1])
		}
	}
	sort.Strings(result)
	return result, nil
}

// readDocxXML opens the DOCX ZIP and returns word/document.xml content
func readDocxXML(docxBytes []byte) (string, error) {
	r, err := zip.NewReader(bytes.NewReader(docxBytes), int64(len(docxBytes)))
	if err != nil {
		return "", fmt.Errorf("bukan file ZIP/DOCX yang valid: %w", err)
	}
	for _, f := range r.File {
		if f.Name == "word/document.xml" {
			buf, err := readBoundedZipEntry(f, maxZipEntryUncompressedSize)
			if err != nil {
				return "", err
			}
			return string(buf), nil
		}
	}
	return "", fmt.Errorf("word/document.xml tidak ditemukan dalam file")
}

// mergeDocxRuns: for SCANNING only — extracts all w:t text within each w:p
// and concatenates them so split placeholders are detected.
// Returns a flat plain text string (not XML) for regex scanning.
func mergeDocxRuns(xmlContent string) string {
	// Extract all <w:p>...</w:p> paragraphs
	paraRegex := regexp.MustCompile(`(?s)<w:p[ >].*?</w:p>`)
	wtRegex := regexp.MustCompile(`(?s)<w:t[^>]*>([^<]*)</w:t>`)

	var sb strings.Builder
	for _, para := range paraRegex.FindAllString(xmlContent, -1) {
		// Concatenate all w:t text within this paragraph
		for _, wt := range wtRegex.FindAllStringSubmatch(para, -1) {
			sb.WriteString(wt[1])
		}
		sb.WriteString("\n")
	}
	return sb.String()
}

// ─────────────────────────────────────────────────────────────────────────────
// CORE: Replace {{placeholders}} inside DOCX bytes
// Returns new DOCX bytes with placeholders replaced
// ─────────────────────────────────────────────────────────────────────────────

func replaceDocxPlaceholders(docxBytes []byte, values map[string]string) ([]byte, error) {
	r, err := zip.NewReader(bytes.NewReader(docxBytes), int64(len(docxBytes)))
	if err != nil {
		return nil, fmt.Errorf("bukan file ZIP/DOCX yang valid: %w", err)
	}

	var buf bytes.Buffer
	w := zip.NewWriter(&buf)

	for _, f := range r.File {
		content, err := readBoundedZipEntry(f, maxZipEntryUncompressedSize)
		if err != nil {
			return nil, err
		}

		// Only process XML files for placeholder replacement
		if isXMLFile(f.Name) && utf8.Valid(content) {
			content = replaceInDocxXML(content, values)
		}

		fw, err := w.CreateHeader(&f.FileHeader)
		if err != nil {
			return nil, err
		}
		if _, err := fw.Write(content); err != nil {
			return nil, err
		}
	}

	if err := w.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// replaceInDocxXML handles the Word run-splitting problem:
// Word may split {{StudentName}} across multiple <w:r><w:t> elements.
// Strategy:
//  1. Extract plain text per paragraph
//  2. If a placeholder spans multiple runs within a paragraph, merge those runs
//  3. Apply replacement on the clean text
func replaceInDocxXML(xmlContent []byte, values map[string]string) []byte {
	xmlStr := string(xmlContent)

	// Step 1: Merge split runs within each paragraph
	// Regex to find full paragraphs and within them merge <w:t> content
	paraRegex := regexp.MustCompile(`(?s)<w:p[ >].*?</w:p>`)
	xmlStr = paraRegex.ReplaceAllStringFunc(xmlStr, func(para string) string {
		return mergeAndReplaceParagraph(para, values)
	})

	return []byte(xmlStr)
}

// mergeAndReplaceParagraph: within a single <w:p>, merge all w:t text,
// detect if merged text contains a placeholder, then rebuild the paragraph
// with placeholders replaced directly in raw XML.
func mergeAndReplaceParagraph(para string, values map[string]string) string {
	wtRegex := regexp.MustCompile(`(?s)(<w:t[^>]*>)([^<]*)(</w:t>)`)

	// Step 1: Concatenate all w:t text to detect if any placeholder is present
	var allText strings.Builder
	wtRegex.ReplaceAllStringFunc(para, func(m string) string {
		subs := wtRegex.FindStringSubmatch(m)
		if subs != nil {
			allText.WriteString(subs[2])
		}
		return m
	})

	merged := allText.String()
	if !placeholderRegex.MatchString(merged) {
		return para // nothing to replace in this paragraph
	}

	// Step 2: Simple direct replacement in the raw XML.
	// Works for most Word documents where placeholders are in a single run.
	result := para
	if strings.TrimSpace(values["PrincipalNIP"]) == "" {
		result = emptyPrincipalNIPLabelRegex.ReplaceAllString(result, "")
	}
	for key, val := range values {
		ph := "{{" + key + "}}"
		result = strings.ReplaceAll(result, ph, xmlEscape(val))
	}

	// Step 3: Check if unresolved placeholders remain (split-run case).
	// Word may split {{Name}} across multiple <w:r><w:t> elements.
	// Fix: merge all w:t text into the first run, clear the rest.
	var afterSimple strings.Builder
	wtRegex.ReplaceAllStringFunc(result, func(m string) string {
		subs := wtRegex.FindStringSubmatch(m)
		if subs != nil {
			afterSimple.WriteString(subs[2])
		}
		return m
	})
	if placeholderRegex.MatchString(afterSimple.String()) {
		// Apply replacements on the merged plain text
		replacedText := merged
		if strings.TrimSpace(values["PrincipalNIP"]) == "" {
			replacedText = emptyPrincipalNIPLabelRegex.ReplaceAllString(replacedText, "")
		}
		for key, val := range values {
			ph := "{{" + key + "}}"
			replacedText = strings.ReplaceAll(replacedText, ph, val)
		}
		// Rebuild: put all text in first w:t, empty the rest
		firstDone := false
		result = wtRegex.ReplaceAllStringFunc(para, func(m string) string {
			subs := wtRegex.FindStringSubmatch(m)
			if subs == nil {
				return m
			}
			if !firstDone {
				firstDone = true
				return `<w:t xml:space="preserve">` + xmlEscape(replacedText) + `</w:t>`
			}
			return subs[1] + subs[3] // empty w:t
		})
	}
	return result
}

// xmlEscape escapes special XML characters in replacement values
func xmlEscape(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	s = strings.ReplaceAll(s, "\"", "&quot;")
	return s
}

func isXMLFile(name string) bool {
	return strings.HasSuffix(name, ".xml") || strings.HasSuffix(name, ".rels")
}

func isValidDocx(data []byte) bool {
	if len(data) < 4 {
		return false
	}
	// ZIP magic bytes: PK\x03\x04
	return data[0] == 0x50 && data[1] == 0x4B && data[2] == 0x03 && data[3] == 0x04
}

// ─────────────────────────────────────────────────────────────────────────────
// buildPlaceholderValues: build the replacement map for a student
// ─────────────────────────────────────────────────────────────────────────────

func buildPlaceholderValues(s models.Student, school models.School, academicYear, semester string) map[string]string {
	className := "-"
	if s.Class != nil {
		className = s.Class.Name
	}
	desa := school.Desa
	if desa == "" {
		desa = school.Address
	}
	ttl := "-"
	if s.TanggalLahir != nil {
		ttl = fmt.Sprintf("%s, %s", s.TempatLahir, s.TanggalLahir.Format("02 January 2006"))
	} else if s.TempatLahir != "" {
		ttl = s.TempatLahir
	}

	return map[string]string{
		"StudentName":   orDash(s.Nama),
		"NIS":           orDash(s.NIS),
		"NISN":          orDash(s.NISN),
		"ClassName":     className,
		"SchoolName":    orDash(school.Name),
		"NPSN":          orDash(school.NPSN),
		"Desa":          orDash(desa),
		"Kecamatan":     orDash(school.Kecamatan),
		"Kabupaten":     orDash(school.Kabupaten),
		"PrincipalName": orDash(school.PrincipalName),
		"PrincipalNIP":  strings.TrimSpace(school.PrincipalNIP),
		"TTL":           ttl,
		"NamaAyah":      orDash(s.NamaAyah),
		"NamaIbu":       orDash(s.NamaIbu),
		"NamaWali":      orDash(s.NamaWali),
		"OrangtuaHP":    orDash(s.NoHPOrangtua),
		"AcademicYear":  academicYear,
		"Semester":      semester,
	}
}

// ─────────────────────────────────────────────────────────────────────────────
// GenerateStudentCoverFromDocx: replace placeholders and return DOCX or PDF
// ─────────────────────────────────────────────────────────────────────────────

// GenerateFilledDocx returns a filled .docx bytes for a student from DOCX template
func GenerateFilledDocx(templateBase64 string, s models.Student, school models.School, academicYear, semester string) ([]byte, error) {
	docxBytes, err := base64.StdEncoding.DecodeString(templateBase64)
	if err != nil {
		return nil, fmt.Errorf("template tersimpan tidak valid: %w", err)
	}

	values := buildPlaceholderValues(s, school, academicYear, semester)
	filled, err := replaceDocxPlaceholders(docxBytes, values)
	if err != nil {
		return nil, fmt.Errorf("gagal replace placeholder: %w", err)
	}
	return filled, nil
}

// ─────────────────────────────────────────────────────────────────────────────
// LibreOffice-based DOCX → PDF conversion
// ─────────────────────────────────────────────────────────────────────────────

// ConvertDocxToPDF converts DOCX bytes to PDF using LibreOffice CLI.
// Returns (pdfBytes, nil) on success, or (nil, err) if LibreOffice is not available.
func ConvertDocxToPDF(docxBytes []byte) ([]byte, error) {
	// Write DOCX to a temp file
	tmpDir, err := createTempDir()
	if err != nil {
		return nil, err
	}
	defer removeTempDir(tmpDir)

	docxPath := filepath.Join(tmpDir, "input.docx")
	if err := writeFile(docxPath, docxBytes); err != nil {
		return nil, fmt.Errorf("gagal menulis temp file: %w", err)
	}

	// Try LibreOffice
	loCmd := findLibreOffice()
	if loCmd == "" {
		return nil, fmt.Errorf("LibreOffice tidak terinstall di server")
	}

	cmd := exec.Command(loCmd,
		"--headless",
		"--convert-to", "pdf",
		"--outdir", tmpDir,
		docxPath,
	)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("LibreOffice konversi gagal: %s", stderr.String())
	}

	pdfPath := filepath.Join(tmpDir, "input.pdf")
	pdfBytes, err := readFile(pdfPath)
	if err != nil {
		return nil, fmt.Errorf("gagal membaca output PDF: %w", err)
	}
	return pdfBytes, nil
}

// findLibreOffice returns the path to LibreOffice CLI, or empty string if not found
func findLibreOffice() string {
	candidates := []string{
		"libreoffice",
		"soffice",
		"/usr/bin/libreoffice",
		"/usr/bin/soffice",
		"/usr/lib/libreoffice/program/soffice",
		"/Applications/LibreOffice.app/Contents/MacOS/soffice",
		// Windows paths
		`C:\Program Files\LibreOffice\program\soffice.exe`,
		`C:\Program Files (x86)\LibreOffice\program\soffice.exe`,
	}
	for _, c := range candidates {
		if path, err := exec.LookPath(c); err == nil {
			return path
		}
	}
	return ""
}

// ─────────────────────────────────────────────────────────────────────────────
// GET /reports/students/:student_id/cover-docx
// Returns the filled .docx as download (fallback if LibreOffice not available)
// ─────────────────────────────────────────────────────────────────────────────

func (r *docxTemplateRepository) PrintStudentCoverDocx(c *gin.Context) {
	schoolID, role, ok := requireTenant(c)
	if !ok {
		return
	}

	studentID := c.Param("student_id")
	if studentID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "student_id diperlukan"})
		return
	}

	var student models.Student
	q := r.DB.Preload("Class").Preload("School").Where("id = ?", studentID)
	if role != "super_admin" {
		if schoolID == nil {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "missing school context"})
			return
		}
		q = q.Where("school_id = ?", *schoolID)
	}
	if err := q.First(&student).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "student not found"})
		return
	}
	if !requireStudentAccess(r.DB, c, student.ID) {
		return
	}

	school := models.School{}
	if student.School != nil {
		school = *student.School
	} else if schoolID != nil {
		r.DB.Where("id = ?", *schoolID).First(&school)
	}

	if school.CoverDocx == "" {
		c.JSON(http.StatusNotFound, gin.H{"error": "belum ada template Word yang diupload. Silakan upload template .docx terlebih dahulu."})
		return
	}

	academicYear := c.Query("academic_year")
	semester := c.Query("semester")

	filledDocx, err := GenerateFilledDocx(school.CoverDocx, student, school, academicYear, semester)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	// Append biodata as page 2 inside the same DOCX
	finalDocx, err := appendBiodataPageToDocx(filledDocx, student, school)
	if err != nil {
		// Non-fatal: serve cover-only if biodata injection fails
		finalDocx = filledDocx
	}

	// Serve as DOCX download
	safeNama := strings.ReplaceAll(student.Nama, " ", "_")
	filename := fmt.Sprintf("sampul_%s.docx", safeNama)
	c.Header("Content-Type", "application/vnd.openxmlformats-officedocument.wordprocessingml.document")
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))
	c.Data(http.StatusOK, "application/vnd.openxmlformats-officedocument.wordprocessingml.document", finalDocx)
}

// ─────────────────────────────────────────────────────────────────────────────
// appendBiodataPageToDocx: injects a biodata page 2 into an existing DOCX
// by inserting Word XML directly before </w:body>
// ─────────────────────────────────────────────────────────────────────────────

func appendBiodataPageToDocx(docxBytes []byte, s models.Student, school models.School) ([]byte, error) {
	r, err := zip.NewReader(bytes.NewReader(docxBytes), int64(len(docxBytes)))
	if err != nil {
		return nil, err
	}

	var buf bytes.Buffer
	w := zip.NewWriter(&buf)

	for _, f := range r.File {
		content, err := readBoundedZipEntry(f, maxZipEntryUncompressedSize)
		if err != nil {
			return nil, err
		}

		if f.Name == "word/document.xml" {
			content = injectBiodataXML(content, s, school)
		}

		fw, err := w.CreateHeader(&f.FileHeader)
		if err != nil {
			return nil, err
		}
		if _, err := fw.Write(content); err != nil {
			return nil, err
		}
	}

	if err := w.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// injectBiodataXML inserts biodata Word XML before </w:body>
func injectBiodataXML(docXML []byte, s models.Student, school models.School) []byte {
	biodata := generateBiodataDocxXML(s, school)
	bodyEnd := []byte("</w:body>")
	idx := bytes.LastIndex(docXML, bodyEnd)
	if idx < 0 {
		return docXML
	}
	result := make([]byte, 0, len(docXML)+len(biodata))
	result = append(result, docXML[:idx]...)
	result = append(result, biodata...)
	result = append(result, docXML[idx:]...)
	return result
}

// generateBiodataDocxXML builds Word XML for the biodata page (page 2)
func generateBiodataDocxXML(s models.Student, school models.School) []byte {
	var sb strings.Builder

	fmtDate := func(t *time.Time) string {
		if t == nil {
			return "-"
		}
		return t.Format("02 January 2006")
	}

	anakKe := "-"
	if s.AnakKe != nil {
		anakKe = fmt.Sprintf("%d", *s.AnakKe)
	}

	ttl := "-"
	if s.TanggalLahir != nil {
		ttl = fmt.Sprintf("%s, %s", s.TempatLahir, s.TanggalLahir.Format("02 January 2006"))
	} else if s.TempatLahir != "" {
		ttl = s.TempatLahir
	}

	alamat := s.AlamatOrangtuaJalan
	if alamat == "" {
		alamat = s.AlamatWaliJalan
	}
	kec := s.AlamatOrangtuaKecamatan
	if kec == "" {
		kec = s.AlamatWaliKecamatan
	}
	kab := s.AlamatOrangtuaKabupaten
	if kab == "" {
		kab = s.AlamatWaliKabupaten
	}
	if kec != "" {
		alamat += ", Kec. " + kec
	}
	if kab != "" {
		alamat += ", Kab. " + kab
	}
	if alamat == "" {
		alamat = "-"
	}

	// Word XML helpers — borderless table rows
	tc := func(w int, text string, bold bool) string {
		rpr := ""
		if bold {
			rpr = "<w:rPr><w:b/></w:rPr>"
		}
		return fmt.Sprintf(
			`<w:tc><w:tcPr><w:tcW w:w="%d" w:type="dxa"/><w:tcBorders><w:top w:val="none"/><w:left w:val="none"/><w:bottom w:val="none"/><w:right w:val="none"/></w:tcBorders></w:tcPr>`+
				`<w:p><w:r>%s<w:t xml:space="preserve">%s</w:t></w:r></w:p></w:tc>`,
			w, rpr, xmlEscape(text))
	}

	row := func(no, label, value string) string {
		return "<w:tr>" + tc(400, no, false) + tc(2800, label, false) + tc(300, ":", false) + tc(4500, value, false) + "</w:tr>"
	}
	subRow := func(label, value string) string {
		return "<w:tr>" + tc(400, "", false) +
			fmt.Sprintf(`<w:tc><w:tcPr><w:tcW w:w="2800" w:type="dxa"/></w:tcPr><w:p><w:pPr><w:ind w:left="280"/></w:pPr><w:r><w:t xml:space="preserve">%s</w:t></w:r></w:p></w:tc>`, xmlEscape(label)) +
			tc(300, ":", false) + tc(4500, value, false) + "</w:tr>"
	}
	sectionRow := func(no, label string) string {
		return fmt.Sprintf(
			`<w:tr><w:tc><w:tcPr><w:tcW w:w="400" w:type="dxa"/></w:tcPr><w:p><w:r><w:t>%s.</w:t></w:r></w:p></w:tc>`+
				`<w:tc><w:tcPr><w:tcW w:w="7600" w:type="dxa" w:gridSpan="3"/></w:tcPr>`+
				`<w:p><w:r><w:rPr><w:b/></w:rPr><w:t>%s</w:t></w:r></w:p></w:tc></w:tr>`,
			xmlEscape(no), xmlEscape(label))
	}

	// Page break (forces new page)
	sb.WriteString(`<w:p><w:r><w:br w:type="page"/></w:r></w:p>`)

	// Title
	sb.WriteString(`<w:p>` +
		`<w:pPr><w:jc w:val="center"/><w:spacing w:before="0" w:after="200"/>` +
		`<w:pBdr><w:bottom w:val="single" w:sz="6" w:space="1" w:color="000000"/></w:pBdr></w:pPr>` +
		`<w:r><w:rPr><w:b/><w:sz w:val="28"/><w:szCs w:val="28"/></w:rPr>` +
		`<w:t>DATA DIRI PESERTA DIDIK</w:t></w:r></w:p>`)

	// Empty line
	sb.WriteString(`<w:p><w:pPr><w:spacing w:after="80"/></w:pPr></w:p>`)

	// Borderless biodata table
	sb.WriteString(`<w:tbl><w:tblPr>` +
		`<w:tblW w:w="0" w:type="auto"/>` +
		`<w:tblBorders>` +
		`<w:top w:val="none" w:sz="0" w:space="0" w:color="auto"/>` +
		`<w:left w:val="none" w:sz="0" w:space="0" w:color="auto"/>` +
		`<w:bottom w:val="none" w:sz="0" w:space="0" w:color="auto"/>` +
		`<w:right w:val="none" w:sz="0" w:space="0" w:color="auto"/>` +
		`<w:insideH w:val="none" w:sz="0" w:space="0" w:color="auto"/>` +
		`<w:insideV w:val="none" w:sz="0" w:space="0" w:color="auto"/>` +
		`</w:tblBorders>` +
		`<w:tblCellMar><w:top w:w="40" w:type="dxa"/><w:bottom w:w="40" w:type="dxa"/></w:tblCellMar>` +
		`</w:tblPr>`)

	sb.WriteString(row("1", "Nama Lengkap", orDash(s.Nama)))
	sb.WriteString(row("2", "Nama Panggilan", orDash(s.NamaPanggilan)))
	sb.WriteString(row("3", "NIS / NISN", orDash(s.NIS)+" / "+orDash(s.NISN)))
	sb.WriteString(row("4", "Jenis Kelamin", orDash(s.JenisKelamin)))
	sb.WriteString(row("5", "Tempat, Tanggal Lahir", ttl))
	sb.WriteString(row("6", "Agama", orDash(s.Agama)))
	sb.WriteString(row("7", "Anak Ke", anakKe))
	sb.WriteString(sectionRow("8", "Orangtua"))
	sb.WriteString(subRow("a. Nama Ayah", orDash(s.NamaAyah)))
	sb.WriteString(subRow("b. Pekerjaan Ayah", orDash(s.PekerjaanAyah)))
	sb.WriteString(subRow("c. Nama Ibu", orDash(s.NamaIbu)))
	sb.WriteString(subRow("d. Pekerjaan Ibu", orDash(s.PekerjaanIbu)))
	sb.WriteString(subRow("e. Nomor HP Orangtua", orDash(s.NoHPOrangtua)))
	sb.WriteString(sectionRow("9", "Wali Siswa"))
	sb.WriteString(subRow("a. Nama Wali", orDash(s.NamaWali)))
	sb.WriteString(subRow("b. Pekerjaan Wali", orDash(s.PekerjaanWali)))
	sb.WriteString(subRow("c. Nomor HP Wali", orDash(s.NoHPWali)))
	sb.WriteString(sectionRow("10", "Alamat Rumah"))
	sb.WriteString(subRow("", alamat))
	sb.WriteString(row("11", "Diterima di Sekolah Tanggal", fmtDate(s.TanggalDiterima)))

	sb.WriteString(`</w:tbl>`)

	// Signature block
	principalName := orDash(school.PrincipalName)
	principalNIP := strings.TrimSpace(school.PrincipalNIP)
	sigBlock := fmt.Sprintf(
		`<w:p><w:pPr><w:spacing w:before="480"/></w:pPr></w:p>`+
			`<w:tbl><w:tblPr><w:tblW w:w="0" w:type="auto"/></w:tblPr>`+
			`<w:tr>`+
			`<w:tc><w:tcPr><w:tcW w:w="4000" w:type="dxa"/></w:tcPr><w:p></w:p></w:tc>`+
			`<w:tc><w:tcPr><w:tcW w:w="4000" w:type="dxa"/></w:tcPr>`+
			`<w:p><w:r><w:t>Mengetahui,</w:t></w:r></w:p>`+
			`<w:p><w:r><w:t>%s</w:t></w:r></w:p>`+
			`<w:p><w:pPr><w:spacing w:before="900"/></w:pPr>`+
			`<w:r><w:rPr><w:b/><w:u w:val="single"/></w:rPr><w:t>%s</w:t></w:r></w:p>`,
		xmlEscape("Kepala "+school.Name), xmlEscape(principalName),
	)
	if principalNIP != "" {
		sigBlock += fmt.Sprintf(`<w:p><w:r><w:t>NIP: %s</w:t></w:r></w:p>`, xmlEscape(principalNIP))
	}
	sigBlock += `</w:tc></w:tr></w:tbl>`
	sb.WriteString(sigBlock)

	return []byte(sb.String())
}
