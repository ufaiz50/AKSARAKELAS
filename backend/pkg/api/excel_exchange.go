package api

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"golang-rest-api-template/pkg/auth"
	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/models"
)

const (
	maxTabularUploadSize         = 10 << 20 // 10 MB
	maxXLSXEntryUncompressedSize = 20 << 20 // 20 MB per ZIP XML entry
)

var errTabularUploadTooLarge = errors.New("uploaded file exceeds maximum size of 10 MB")

type excelExchangeRepository struct{ DB database.Database }

func NewExcelExchangeRepository(db database.Database) *excelExchangeRepository {
	return &excelExchangeRepository{DB: db}
}

type importRowError struct {
	Row   int    `json:"row"`
	Field string `json:"field"`
	Error string `json:"error"`
}

type importResult struct {
	DryRun   bool                `json:"dry_run"`
	Target   string              `json:"target"`
	Inserted int                 `json:"inserted"`
	Updated  int                 `json:"updated"`
	Skipped  int                 `json:"skipped"`
	Errors   []importRowError    `json:"errors"`
	Preview  []map[string]string `json:"preview"`
}

func resolveImportSchoolID(c *gin.Context, bodySchoolID *string) (*string, string, bool) {
	if bodySchoolID != nil && strings.TrimSpace(*bodySchoolID) == "" {
		bodySchoolID = nil
	}
	schoolID, role := tenantContext(c)
	if role != "super_admin" && bodySchoolID != nil {
		if schoolID != nil && strings.TrimSpace(*schoolID) != "" {
			if strings.TrimSpace(*bodySchoolID) != strings.TrimSpace(*schoolID) {
				c.JSON(http.StatusBadRequest, gin.H{"error": "school_id in payload does not match authenticated school context"})
				return nil, role, false
			}
		}
		bodySchoolID = nil
	}
	return resolveWriteSchoolID(c, bodySchoolID)
}

func (r *excelExchangeRepository) Import(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxTabularUploadSize+(1<<20))
	target := c.Param("target")
	schoolID, _, ok := resolveImportSchoolID(c, postFormPtr(c, "school_id"))
	if !ok {
		return
	}
	rows, err := readTabularUpload(c)
	if err != nil {
		if errors.Is(err, errTabularUploadTooLarge) {
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	dryRun := c.DefaultQuery("dry_run", "true") != "false"
	preview := firstPreviewRows(rows, 10)
	if preview == nil {
		preview = make([]map[string]string, 0)
	}
	result := importResult{
		DryRun:  dryRun,
		Target:  target,
		Errors:  make([]importRowError, 0),
		Preview: preview,
	}

	switch target {
	case "students":
		r.importStudents(schoolID, rows, dryRun, &result)
	case "teachers":
		r.importTeachers(c, schoolID, rows, dryRun, &result)
	case "subjects":
		r.importSubjects(schoolID, rows, dryRun, &result)
	case "grades":
		r.importGrades(schoolID, rows, dryRun, &result)
	case "attendances":
		r.importAttendances(schoolID, rows, dryRun, &result)
	case "health":
		r.importHealth(schoolID, rows, dryRun, &result)
	default:
		c.JSON(http.StatusBadRequest, gin.H{"error": "target must be one of students, teachers, subjects, grades, attendances, health"})
		return
	}
	if result.Errors == nil {
		result.Errors = []importRowError{}
	}
	if result.Preview == nil {
		result.Preview = []map[string]string{}
	}
	c.JSON(http.StatusOK, gin.H{"data": result})
}

func (r *excelExchangeRepository) Export(c *gin.Context) {
	target := c.Param("target")
	schoolID, _, ok := requireTenant(c)
	if !ok {
		return
	}
	c.Header("Content-Type", "text/csv; charset=utf-8")
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%q", "export_"+target+".csv"))
	w := csv.NewWriter(c.Writer)
	defer w.Flush()
	switch target {
	case "students":
		r.exportStudents(schoolID, w)
	case "teachers":
		r.exportTeachers(schoolID, w)
	case "subjects":
		r.exportSubjects(schoolID, w)
	case "grades":
		r.exportGrades(schoolID, w)
	case "attendances":
		r.exportAttendances(schoolID, w)
	case "health":
		r.exportHealth(schoolID, w)
	case "reports":
		r.exportReports(schoolID, w)
	default:
		c.JSON(http.StatusBadRequest, gin.H{"error": "target must be one of students, teachers, subjects, grades, attendances, health, reports"})
	}
}

// Template streams a CSV template for the given import target. The subjects
// template uses the friendly nested-column format (Elemen, Sub Elemen,
// Capaian / Tujuan Pembelajaran (TP), Semester, Kategori, Kode) with sample
// Kurikulum Merdeka PAUD rows. Other targets get basic importable headers.
func (r *excelExchangeRepository) Template(c *gin.Context) {
	target := c.Param("target")
	if _, _, ok := requireTenant(c); !ok {
		return
	}
	c.Header("Content-Type", "text/csv; charset=utf-8")
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%q", "template_"+target+".csv"))
	w := csv.NewWriter(c.Writer)
	defer w.Flush()
	switch target {
	case "subjects":
		_ = w.Write([]string{"Elemen", "Sub Elemen", "Capaian / Tujuan Pembelajaran (TP)", "Semester", "Kategori", "Kode", "Subject Group", "Fase"})
		for _, row := range [][]string{
			{"Nilai Agama dan Budi Pekerti", "", "Mengenal dan mempraktikkan ajaran agama", "1", "foundation_element", "NABP-1", "wajib", "A"},
			{"Nilai Agama dan Budi Pekerti", "", "Membiasakan perilaku baik dan berakhlak mulia", "1", "foundation_element", "NABP-2", "wajib", "A"},
			{"Jati Diri", "", "Mengenali emosi diri dan mengekspresikannya secara wajar", "1", "foundation_element", "JD-1", "wajib", "A"},
			{"Dasar Literasi & STEAM", "", "Mengenali bunyi huruf dan simbol angka", "1", "foundation_element", "STEAM-1", "wajib", "A"},
		} {
			_ = w.Write(row)
		}
	case "teachers":
		_ = w.Write([]string{"nama_lengkap", "role", "nip", "email", "no_hp", "password"})
		_ = w.Write([]string{"Budi Santoso, S.Pd", "guru_mapel", "198701012010011001", "budi.santoso@sekolah.sch.id", "081234567890", "Password123!"})
		_ = w.Write([]string{"Siti Aminah, M.Pd", "wali_kelas", "198902022012012002", "siti.aminah@sekolah.sch.id", "081298765432", "Password123!"})
	case "students":
		_ = w.Write([]string{"id", "nama", "nama_panggilan", "email", "nis", "nisn", "jenis_kelamin", "tempat_lahir", "tanggal_lahir", "status"})
	case "grades":
		_ = w.Write([]string{"id", "student_id", "book_id", "semester", "academic_year", "final_score", "notes"})
	case "attendances":
		_ = w.Write([]string{"id", "student_id", "semester", "academic_year", "sick_days", "permission_days", "absent_days", "present_days"})
	case "health":
		_ = w.Write([]string{"id", "student_id", "semester", "academic_year", "period", "examination_date", "nutrition_status", "hair_head", "vision_eyes", "hearing_ears", "nose", "mouth_teeth", "skin", "nails", "body_hygiene", "clothing_hygiene", "weight_kg", "height_cm", "head_circumference_cm", "notes"})
	default:
		c.JSON(http.StatusBadRequest, gin.H{"error": "template target must be one of subjects, teachers, students, grades, attendances, health"})
	}
}

func postFormPtr(c *gin.Context, key string) *string {
	value := strings.TrimSpace(c.PostForm(key))
	if value == "" {
		return nil
	}
	return &value
}

func readTabularUpload(c *gin.Context) ([]map[string]string, error) {
	file, err := c.FormFile("file")
	if err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			return nil, errTabularUploadTooLarge
		}
		return nil, fmt.Errorf("multipart field 'file' is required")
	}
	if file.Size > maxTabularUploadSize {
		return nil, errTabularUploadTooLarge
	}
	f, err := file.Open()
	if err != nil {
		return nil, fmt.Errorf("failed to open uploaded file")
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, maxTabularUploadSize+1))
	if err != nil {
		return nil, fmt.Errorf("failed to read uploaded file")
	}
	if len(raw) > maxTabularUploadSize {
		return nil, errTabularUploadTooLarge
	}
	if isXLSXBytes(raw) || strings.HasSuffix(strings.ToLower(file.Filename), ".xlsx") {
		return parseXLSXRows(raw)
	}
	return parseCSVBytes(raw)
}

func readCSVUpload(c *gin.Context) ([]map[string]string, error) {
	return readTabularUpload(c)
}

func isXLSXBytes(data []byte) bool {
	return len(data) >= 4 && data[0] == 0x50 && data[1] == 0x4B && data[2] == 0x03 && data[3] == 0x04
}

func parseCSVBytes(raw []byte) ([]map[string]string, error) {
	reader := csv.NewReader(bytes.NewReader(raw))
	reader.TrimLeadingSpace = true
	header, err := reader.Read()
	if err != nil {
		return nil, fmt.Errorf("CSV header is required")
	}
	for i := range header {
		// Excel's "CSV UTF-8" export prepends a BOM to the first header cell;
		// TrimSpace does not treat U+FEFF as whitespace, so strip it explicitly.
		header[i] = strings.TrimSpace(strings.ToLower(strings.TrimPrefix(header[i], "\ufeff")))
	}
	rows := []map[string]string{}
	for {
		record, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("invalid CSV row: %v", err)
		}
		row := map[string]string{}
		for i, key := range header {
			if i < len(record) {
				row[key] = strings.TrimSpace(record[i])
			}
		}
		rows = append(rows, row)
	}
	return rows, nil
}

type xlsxWorkbook struct {
	Sheets []xlsxSheetEntry `xml:"sheets>sheet"`
}

type xlsxSheetEntry struct {
	Name    string `xml:"name,attr"`
	SheetID string `xml:"sheetId,attr"`
	RID     string `xml:"id,attr"`
}

type xlsxRelationships struct {
	Relationships []xlsxRelationship `xml:"Relationship"`
}

type xlsxRelationship struct {
	ID     string `xml:"Id,attr"`
	Target string `xml:"Target,attr"`
}

type xlsxSST struct {
	Items []xlsxSI `xml:"si"`
}

type xlsxSI struct {
	Text string    `xml:"t"`
	Runs []xlsxRun `xml:"r"`
}

type xlsxRun struct {
	Text string `xml:"t"`
}

type xlsxWorksheet struct {
	Rows []xlsxRow `xml:"sheetData>row"`
}

type xlsxRow struct {
	R     int        `xml:"r,attr"`
	Cells []xlsxCell `xml:"c"`
}

type xlsxCell struct {
	R  string `xml:"r,attr"`
	T  string `xml:"t,attr"`
	V  string `xml:"v"`
	IS xlsxSI `xml:"is"`
}

func (s xlsxSI) plainText() string {
	if len(s.Runs) == 0 {
		return s.Text
	}
	var sb strings.Builder
	sb.WriteString(s.Text)
	for _, r := range s.Runs {
		sb.WriteString(r.Text)
	}
	return sb.String()
}

func parseXLSXRows(raw []byte) ([]map[string]string, error) {
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return nil, fmt.Errorf("invalid XLSX archive: %w", err)
	}
	files := map[string]*zip.File{}
	for _, f := range zr.File {
		files[f.Name] = f
	}

	readXMLFile := func(name string, target interface{}) error {
		zf, ok := files[name]
		if !ok {
			return fmt.Errorf("missing %s in XLSX", name)
		}
		if zf.UncompressedSize64 > uint64(maxXLSXEntryUncompressedSize) {
			return fmt.Errorf("XLSX entry %s exceeds maximum allowed size", name)
		}
		rc, err := zf.Open()
		if err != nil {
			return err
		}
		defer rc.Close()
		data, err := io.ReadAll(io.LimitReader(rc, maxXLSXEntryUncompressedSize+1))
		if err != nil {
			return err
		}
		if len(data) > maxXLSXEntryUncompressedSize {
			return fmt.Errorf("XLSX entry %s exceeds maximum allowed size", name)
		}
		return xml.NewDecoder(bytes.NewReader(data)).Decode(target)
	}

	var sharedStrings []string
	if _, ok := files["xl/sharedStrings.xml"]; ok {
		var sst xlsxSST
		if err := readXMLFile("xl/sharedStrings.xml", &sst); err != nil {
			return nil, fmt.Errorf("failed to parse sharedStrings.xml: %w", err)
		}
		sharedStrings = make([]string, len(sst.Items))
		for i, item := range sst.Items {
			sharedStrings[i] = item.plainText()
		}
	}

	sheetPath := resolveTargetSheetPath(files, readXMLFile)
	if sheetPath == "" {
		return nil, fmt.Errorf("no worksheet found in XLSX")
	}

	var ws xlsxWorksheet
	if err := readXMLFile(sheetPath, &ws); err != nil {
		return nil, fmt.Errorf("failed to parse worksheet %s: %w", sheetPath, err)
	}

	rowMap := map[int]map[string]string{}
	maxRow := 0
	for idx, row := range ws.Rows {
		rowNum := row.R
		if rowNum == 0 {
			rowNum = idx + 1
		}
		if rowNum > maxRow {
			maxRow = rowNum
		}
		cells := map[string]string{}
		for colIdx, c := range row.Cells {
			col := extractColLetters(c.R)
			if col == "" {
				col = colIndexToLetters(colIdx)
			}
			val := c.V
			switch c.T {
			case "s":
				if sIdx, err := strconv.Atoi(strings.TrimSpace(c.V)); err == nil && sIdx >= 0 && sIdx < len(sharedStrings) {
					val = sharedStrings[sIdx]
				}
			case "inlineStr":
				val = c.IS.plainText()
			}
			cells[col] = strings.TrimSpace(val)
		}
		rowMap[rowNum] = cells
	}

	if isDapodikSheet(rowMap) {
		return parseDapodikRows(rowMap, maxRow), nil
	}
	return parseGenericXLSXSheet(rowMap, maxRow), nil
}

func resolveTargetSheetPath(files map[string]*zip.File, readXMLFile func(string, interface{}) error) string {
	var wb xlsxWorkbook
	var rels xlsxRelationships
	_ = readXMLFile("xl/workbook.xml", &wb)
	_ = readXMLFile("xl/_rels/workbook.xml.rels", &rels)

	relMap := map[string]string{}
	for _, r := range rels.Relationships {
		target := strings.TrimPrefix(r.Target, "/")
		if !strings.HasPrefix(target, "xl/") {
			target = path.Clean("xl/" + target)
		}
		relMap[r.ID] = target
	}

	var chosenRID string
	for _, s := range wb.Sheets {
		if strings.EqualFold(strings.TrimSpace(s.Name), "Daftar Peserta Didik") {
			chosenRID = s.RID
			break
		}
	}
	if chosenRID == "" && len(wb.Sheets) > 0 {
		chosenRID = wb.Sheets[0].RID
	}
	if target, ok := relMap[chosenRID]; ok {
		if _, exists := files[target]; exists {
			return target
		}
	}
	if _, exists := files["xl/worksheets/sheet1.xml"]; exists {
		return "xl/worksheets/sheet1.xml"
	}
	for name := range files {
		if strings.HasPrefix(name, "xl/worksheets/sheet") && strings.HasSuffix(name, ".xml") {
			return name
		}
	}
	return ""
}

func extractColLetters(cellRef string) string {
	var sb strings.Builder
	for _, ch := range cellRef {
		if (ch >= 'A' && ch <= 'Z') || (ch >= 'a' && ch <= 'z') {
			sb.WriteRune(ch)
		} else {
			break
		}
	}
	return strings.ToUpper(sb.String())
}

func colIndexToLetters(index int) string {
	result := ""
	n := index + 1
	for n > 0 {
		rem := (n - 1) % 26
		result = string(rune('A'+rem)) + result
		n = (n - 1) / 26
	}
	return result
}

func colLettersToIndex(col string) int {
	n := 0
	for _, ch := range strings.ToUpper(col) {
		if ch < 'A' || ch > 'Z' {
			break
		}
		n = n*26 + int(ch-'A'+1)
	}
	return n - 1
}

func isDapodikSheet(rowMap map[int]map[string]string) bool {
	r5 := rowMap[5]
	if len(r5) == 0 {
		return false
	}
	return strings.EqualFold(r5["B"], "Nama") && (strings.EqualFold(r5["C"], "NIPD") || strings.EqualFold(r5["E"], "NISN"))
}

func extractDapodikLocationMeta(rowMap map[int]map[string]string) (string, string, string) {
	var kec, kab, prov string
	for r := 1; r <= 4; r++ {
		for _, val := range rowMap[r] {
			if strings.Contains(val, "Kabupaten") || strings.Contains(val, "Provinsi") || strings.Contains(val, "Kecamatan") {
				parts := strings.Split(val, ",")
				for _, p := range parts {
					p = strings.TrimSpace(p)
					lower := strings.ToLower(p)
					switch {
					case strings.HasPrefix(lower, "kecamatan "):
						kec = strings.TrimSpace(p[len("Kecamatan "):])
					case strings.HasPrefix(lower, "kabupaten "):
						kab = strings.TrimSpace(p[len("Kabupaten "):])
					case strings.HasPrefix(lower, "provinsi "):
						prov = strings.TrimSpace(p[len("Provinsi "):])
						prov = strings.TrimSpace(strings.TrimPrefix(prov, "Prov."))
						prov = strings.TrimSpace(strings.TrimPrefix(prov, "Prov"))
					}
				}
			}
		}
	}
	return kec, kab, prov
}

func parseDapodikRows(rowMap map[int]map[string]string, maxRow int) []map[string]string {
	metaKec, metaKab, metaProv := extractDapodikLocationMeta(rowMap)
	r5 := rowMap[5]
	r6 := rowMap[6]

	maxCol := 0
	for col := range r5 {
		if idx := colLettersToIndex(col); idx > maxCol {
			maxCol = idx
		}
	}
	for col := range r6 {
		if idx := colLettersToIndex(col); idx > maxCol {
			maxCol = idx
		}
	}

	colHeaders := map[string]string{}
	currentTier1 := ""
	for cIdx := 0; cIdx <= maxCol; cIdx++ {
		col := colIndexToLetters(cIdx)
		h1 := strings.TrimSpace(strings.TrimPrefix(r5[col], "\ufeff"))
		h2 := strings.TrimSpace(strings.TrimPrefix(r6[col], "\ufeff"))
		if h1 != "" {
			currentTier1 = h1
		}
		var fullHeader string
		if h2 != "" && currentTier1 != "" {
			fullHeader = strings.ToLower(currentTier1 + " - " + h2)
		} else if h1 != "" {
			fullHeader = strings.ToLower(h1)
		}
		if fullHeader != "" {
			colHeaders[col] = fullHeader
		}
	}

	var rows []map[string]string
	for r := 7; r <= maxRow; r++ {
		cells := rowMap[r]
		if len(cells) == 0 {
			continue
		}
		rawByHeader := map[string]string{}
		for col, h := range colHeaders {
			if val := strings.TrimSpace(cells[col]); val != "" {
				rawByHeader[h] = val
			}
		}
		nama := strings.TrimSpace(firstNonEmpty(rawByHeader["nama"], cells["B"]))
		if nama == "" {
			continue
		}

		alamat := rawByHeader["alamat"]
		rt := rawByHeader["rt"]
		rw := rawByHeader["rw"]
		dusun := rawByHeader["dusun"]
		kelurahan := rawByHeader["kelurahan"]

		alamatJalan := composeDapodikAlamatJalan(alamat, rt, rw, dusun, kelurahan)
		kecamatan := firstNonEmpty(rawByHeader["kecamatan"], metaKec)
		noHP := firstNonEmpty(rawByHeader["hp"], rawByHeader["telepon"])

		row := map[string]string{
			"_row_no":                   strconv.Itoa(r),
			"nama":                      nama,
			"nama_panggilan":            deriveNickname(nama),
			"nis":                       rawByHeader["nipd"],
			"jenis_kelamin":             strings.ToUpper(rawByHeader["jk"]),
			"nisn":                      rawByHeader["nisn"],
			"tempat_lahir":              rawByHeader["tempat lahir"],
			"tanggal_lahir":             rawByHeader["tanggal lahir"],
			"agama":                     rawByHeader["agama"],
			"email":                     rawByHeader["e-mail"],
			"alamat_orangtua_jalan":     alamatJalan,
			"alamat_orangtua_kecamatan": kecamatan,
			"alamat_orangtua_kabupaten": metaKab,
			"alamat_orangtua_provinsi":  metaProv,
			"no_hp_orangtua":            noHP,
			"nama_ayah":                 rawByHeader["data ayah - nama"],
			"pekerjaan_ayah":            rawByHeader["data ayah - pekerjaan"],
			"nama_ibu":                  rawByHeader["data ibu - nama"],
			"pekerjaan_ibu":             rawByHeader["data ibu - pekerjaan"],
			"nama_wali":                 rawByHeader["data wali - nama"],
			"pekerjaan_wali":            rawByHeader["data wali - pekerjaan"],
			"rombel":                    rawByHeader["rombel saat ini"],
			"anak_ke":                   rawByHeader["anak ke-berapa"],
			"status":                    "active",
		}
		// Ensure NIK is never stored in row map for child privacy compliance
		delete(row, "nik")
		rows = append(rows, row)
	}
	return rows
}

func composeDapodikAlamatJalan(alamat, rt, rw, dusun, kelurahan string) string {
	var parts []string
	if alamat != "" {
		parts = append(parts, alamat)
	}
	if rt != "" && rw != "" {
		parts = append(parts, fmt.Sprintf("RT.%s/%s", rt, rw))
	} else if rt != "" {
		parts = append(parts, "RT."+rt)
	} else if rw != "" {
		parts = append(parts, "RW."+rw)
	}
	if dusun != "" && !strings.EqualFold(dusun, alamat) {
		parts = append(parts, "Dusun "+dusun)
	}
	if kelurahan != "" && !strings.EqualFold(kelurahan, alamat) && !strings.EqualFold(kelurahan, dusun) {
		parts = append(parts, "Kel. "+kelurahan)
	}
	return strings.TrimSpace(strings.Join(parts, " "))
}

func deriveNickname(fullName string) string {
	words := strings.Fields(fullName)
	if len(words) == 0 {
		return ""
	}
	return words[0]
}

func parseGenericXLSXSheet(rowMap map[int]map[string]string, maxRow int) []map[string]string {
	headerRow := 0
	for r := 1; r <= maxRow; r++ {
		if len(rowMap[r]) > 0 {
			headerRow = r
			break
		}
	}
	if headerRow == 0 {
		return nil
	}
	headers := map[string]string{}
	for col, val := range rowMap[headerRow] {
		h := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(val, "\ufeff")))
		if h != "" && h != "nik" {
			headers[col] = h
		}
	}
	var rows []map[string]string
	for r := headerRow + 1; r <= maxRow; r++ {
		cells := rowMap[r]
		if len(cells) == 0 {
			continue
		}
		row := map[string]string{"_row_no": strconv.Itoa(r)}
		nonEmpty := false
		for col, h := range headers {
			val := strings.TrimSpace(cells[col])
			if val != "" {
				nonEmpty = true
			}
			row[h] = val
		}
		if nonEmpty {
			rows = append(rows, row)
		}
	}
	return rows
}

func firstPreviewRows(rows []map[string]string, limit int) []map[string]string {
	if len(rows) == 0 {
		return make([]map[string]string, 0)
	}
	if len(rows) <= limit {
		return rows
	}
	return rows[:limit]
}

func requiredCSV(row map[string]string, field string, result *importResult, rowNo int) string {
	value := strings.TrimSpace(row[field])
	if value == "" {
		result.Errors = append(result.Errors, importRowError{Row: rowNo, Field: field, Error: "required"})
	}
	return value
}

func parseCSVInt(row map[string]string, field string, result *importResult, rowNo int) int {
	value := strings.TrimSpace(row[field])
	if value == "" {
		return 0
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		result.Errors = append(result.Errors, importRowError{Row: rowNo, Field: field, Error: "must be an integer"})
		return 0
	}
	return parsed
}

func parseCSVFloatPtr(row map[string]string, field string, result *importResult, rowNo int) *float64 {
	value := strings.TrimSpace(row[field])
	if value == "" {
		return nil
	}
	parsed, err := strconv.ParseFloat(value, 64)
	if err != nil {
		result.Errors = append(result.Errors, importRowError{Row: rowNo, Field: field, Error: "must be a number"})
		return nil
	}
	return &parsed
}

func parseCSVDatePtr(row map[string]string, field string, result *importResult, rowNo int) *time.Time {
	value := strings.TrimSpace(row[field])
	if value == "" {
		return nil
	}
	parsed, err := time.Parse("2006-01-02", value)
	if err != nil {
		result.Errors = append(result.Errors, importRowError{Row: rowNo, Field: field, Error: "must use YYYY-MM-DD"})
		return nil
	}
	return &parsed
}

func inferClassLevelFromName(name string) string {
	upper := strings.ToUpper(strings.TrimSpace(name))
	tokens := strings.FieldsFunc(upper, func(r rune) bool {
		return (r < 'A' || r > 'Z') && (r < '0' || r > '9')
	})
	for _, tok := range tokens {
		if tok == "A" || strings.HasPrefix(tok, "A") && len(tok) <= 2 && tok != "AN" {
			return "TK A"
		}
		if tok == "B" || strings.HasPrefix(tok, "B") && len(tok) <= 2 {
			return "TK B"
		}
	}
	if strings.Contains(upper, "A") {
		return "TK A"
	}
	return "TK B"
}

func (r *excelExchangeRepository) resolveOrCreateClassByRombel(schoolID *string, rombelName string, dryRun bool, cache map[string]string) (*string, error) {
	rombelName = strings.TrimSpace(rombelName)
	if rombelName == "" || schoolID == nil {
		return nil, nil
	}
	cacheKey := strings.ToLower(rombelName)
	if id, ok := cache[cacheKey]; ok {
		return &id, nil
	}
	var existing models.Class
	if err := r.DB.Where("school_id = ? AND LOWER(TRIM(name)) = LOWER(TRIM(?))", *schoolID, rombelName).First(&existing).Error(); err == nil && existing.ID != "" {
		cache[cacheKey] = existing.ID
		return &existing.ID, nil
	}
	if dryRun {
		return nil, nil
	}
	newClass := models.Class{
		Name:     rombelName,
		SchoolID: schoolID,
		Level:    inferClassLevelFromName(rombelName),
	}
	if err := r.DB.Create(&newClass).Error; err != nil {
		// Retry query in case of race/conflict
		if err2 := r.DB.Where("school_id = ? AND LOWER(TRIM(name)) = LOWER(TRIM(?))", *schoolID, rombelName).First(&existing).Error(); err2 == nil && existing.ID != "" {
			cache[cacheKey] = existing.ID
			return &existing.ID, nil
		}
		return nil, err
	}
	cache[cacheKey] = newClass.ID
	return &newClass.ID, nil
}

func (r *excelExchangeRepository) importStudents(schoolID *string, rows []map[string]string, dryRun bool, result *importResult) {
	seenNISN := map[string]bool{}
	seenNIS := map[string]bool{}
	seenNameDOB := map[string]bool{}
	classCache := map[string]string{}

	for i, row := range rows {
		rowNo := i + 2
		if rStr := strings.TrimSpace(row["_row_no"]); rStr != "" {
			if parsedNo, err := strconv.Atoi(rStr); err == nil {
				rowNo = parsedNo
			}
		}

		// Privacy safeguard: strictly ignore any NIK field
		delete(row, "nik")

		nama := requiredCSV(row, "nama", result, rowNo)
		if nama == "" {
			result.Skipped++
			continue
		}

		nisn := strings.TrimSpace(row["nisn"])
		nis := strings.TrimSpace(firstNonEmpty(row["nis"], row["nipd"]))
		dobStr := strings.TrimSpace(row["tanggal_lahir"])
		normName := strings.ToLower(strings.TrimSpace(nama))

		// In-file tiered deduplication: NISN -> NIS -> LOWER(TRIM(Nama)) + Tanggal Lahir
		nisnKey := strings.ToLower(nisn)
		nisKey := strings.ToLower(nis)
		nameDOBKey := ""
		if normName != "" && dobStr != "" {
			nameDOBKey = normName + "|" + dobStr
		}

		if nisnKey != "" && seenNISN[nisnKey] {
			result.Skipped++
			result.Errors = append(result.Errors, importRowError{Row: rowNo, Field: "nisn", Error: "duplicate in file"})
			continue
		}
		if nisKey != "" && seenNIS[nisKey] {
			result.Skipped++
			result.Errors = append(result.Errors, importRowError{Row: rowNo, Field: "nis", Error: "duplicate in file"})
			continue
		}
		if nameDOBKey != "" && seenNameDOB[nameDOBKey] {
			result.Skipped++
			result.Errors = append(result.Errors, importRowError{Row: rowNo, Field: "nama", Error: "duplicate name and birth date in file"})
			continue
		}

		if nisnKey != "" {
			seenNISN[nisnKey] = true
		}
		if nisKey != "" {
			seenNIS[nisKey] = true
		}
		if nameDOBKey != "" {
			seenNameDOB[nameDOBKey] = true
		}

		var dobPtr *time.Time
		if dobStr != "" {
			dobPtr = parseCSVDatePtr(row, "tanggal_lahir", result, rowNo)
		}

		var anakKePtr *int
		if anakKeStr := strings.TrimSpace(firstNonEmpty(row["anak_ke"], row["anak ke-berapa"])); anakKeStr != "" {
			if parsedAnak, err := strconv.Atoi(anakKeStr); err == nil {
				anakKePtr = &parsedAnak
			}
		}

		// Database tiered deduplication scoped per school_id:
		// 1. ID -> 2. NISN -> 3. NIS -> 4. LOWER(TRIM(Nama)) + Tanggal Lahir
		var existing models.Student
		found := false
		if idVal := strings.TrimSpace(row["id"]); idVal != "" {
			found = whereByIDOrUUID(r.DB, idVal, schoolID).First(&existing).Error() == nil
		}
		if !found && nisn != "" && schoolID != nil {
			found = r.DB.Where("school_id = ? AND nisn = ?", *schoolID, nisn).First(&existing).Error() == nil
		}
		if !found && nis != "" && schoolID != nil {
			found = r.DB.Where("school_id = ? AND nis = ?", *schoolID, nis).First(&existing).Error() == nil
		}
		if !found && normName != "" && dobPtr != nil && schoolID != nil {
			found = r.DB.Where("school_id = ? AND LOWER(TRIM(nama)) = ? AND DATE(tanggal_lahir) = ?", *schoolID, normName, dobPtr.Format("2006-01-02")).First(&existing).Error() == nil
		}

		if dryRun {
			if found {
				result.Updated++
			} else {
				result.Inserted++
			}
			continue
		}

		var classPtr *string
		classID := strings.TrimSpace(row["class_id"])
		rombel := strings.TrimSpace(firstNonEmpty(row["rombel"], row["rombel saat ini"]))
		if classID != "" {
			var class models.Class
			if r.DB.Where("id = ? AND school_id = ?", classID, *schoolID).First(&class).Error() == nil {
				classPtr = &classID
			} else {
				result.Skipped++
				result.Errors = append(result.Errors, importRowError{Row: rowNo, Field: "class_id", Error: "class not found in this school"})
				continue
			}
		} else if rombel != "" {
			resolvedClassID, err := r.resolveOrCreateClassByRombel(schoolID, rombel, dryRun, classCache)
			if err != nil {
				result.Skipped++
				result.Errors = append(result.Errors, importRowError{Row: rowNo, Field: "rombel", Error: "failed to resolve or create class"})
				continue
			}
			classPtr = resolvedClassID
		}

		namaPanggilan := strings.TrimSpace(row["nama_panggilan"])
		if namaPanggilan == "" {
			namaPanggilan = deriveNickname(nama)
		}

		payload := models.Student{
			SchoolID:                schoolID,
			ClassID:                 classPtr,
			Nama:                    nama,
			NamaPanggilan:           namaPanggilan,
			Email:                   strings.TrimSpace(row["email"]),
			NIS:                     nis,
			NISN:                    nisn,
			TempatLahir:             strings.TrimSpace(row["tempat_lahir"]),
			TanggalLahir:            dobPtr,
			Agama:                   strings.TrimSpace(row["agama"]),
			AnakKe:                  anakKePtr,
			JenisKelamin:            strings.TrimSpace(row["jenis_kelamin"]),
			AlamatOrangtuaJalan:     strings.TrimSpace(row["alamat_orangtua_jalan"]),
			AlamatOrangtuaKecamatan: strings.TrimSpace(row["alamat_orangtua_kecamatan"]),
			AlamatOrangtuaKabupaten: strings.TrimSpace(row["alamat_orangtua_kabupaten"]),
			AlamatOrangtuaProvinsi:  strings.TrimSpace(row["alamat_orangtua_provinsi"]),
			NoHPOrangtua:            strings.TrimSpace(row["no_hp_orangtua"]),
			NamaAyah:                strings.TrimSpace(row["nama_ayah"]),
			PekerjaanAyah:           strings.TrimSpace(row["pekerjaan_ayah"]),
			NamaIbu:                 strings.TrimSpace(row["nama_ibu"]),
			PekerjaanIbu:            strings.TrimSpace(row["pekerjaan_ibu"]),
			NamaWali:                strings.TrimSpace(row["nama_wali"]),
			PekerjaanWali:           strings.TrimSpace(row["pekerjaan_wali"]),
			Status:                  firstNonEmpty(strings.TrimSpace(row["status"]), "active"),
		}

		if found {
			r.DB.Model(&existing).Updates(payload)
			result.Updated++
		} else if err := r.DB.Create(&payload).Error; err != nil {
			result.Skipped++
			result.Errors = append(result.Errors, importRowError{Row: rowNo, Field: "row", Error: "failed to insert student"})
		} else {
			result.Inserted++
		}
	}
}

func (r *excelExchangeRepository) importSubjects(schoolID *string, rows []map[string]string, dryRun bool, result *importResult) {
	if hasNestedSubjectsColumns(rows) {
		r.importSubjectsNested(schoolID, rows, dryRun, result)
		return
	}
	seen := map[string]bool{}
	for i, row := range rows {
		rowNo := i + 2
		title := requiredCSV(row, "title", result, rowNo)
		code := row["code"]
		key := strings.ToLower(firstNonEmpty(code, title))
		if seen[key] {
			result.Errors = append(result.Errors, importRowError{Row: rowNo, Field: "code", Error: "duplicate in file"})
			continue
		}
		seen[key] = true
		if title == "" {
			continue
		}
		var existing models.Book
		found := row["id"] != "" && whereByIDOrUUID(r.DB, row["id"], schoolID).First(&existing).Error() == nil
		if !found && code != "" {
			found = r.DB.Where("school_id = ? AND code = ?", *schoolID, code).First(&existing).Error() == nil
		}
		if dryRun {
			if found {
				result.Updated++
			} else {
				result.Inserted++
			}
			continue
		}
		parentID := strings.TrimSpace(row["parent_id"])
		var parentPtr *string
		if parentID != "" {
			var parent models.Book
			if r.DB.Where("id = ? AND school_id = ?", parentID, *schoolID).First(&parent).Error() == nil {
				parentPtr = &parentID
			} else {
				result.Errors = append(result.Errors, importRowError{Row: rowNo, Field: "parent_id", Error: "parent subject not found in this school"})
				continue
			}
		}
		classID := strings.TrimSpace(row["class_id"])
		var classPtr *string
		if classID != "" {
			var class models.Class
			if r.DB.Where("id = ? AND school_id = ?", classID, *schoolID).First(&class).Error() == nil {
				classPtr = &classID
			} else {
				result.Errors = append(result.Errors, importRowError{Row: rowNo, Field: "class_id", Error: "class not found in this school"})
				continue
			}
		}
		subjectGroup := strings.ToLower(strings.TrimSpace(rowValueOf(row, "subjectgroup", "kelompokmapel")))
		if subjectGroup == "" {
			subjectGroup = models.SubjectGroupWajib
		} else if !models.IsValidSubjectGroup(subjectGroup) {
			result.Errors = append(result.Errors, importRowError{Row: rowNo, Field: "subject_group", Error: "invalid subject_group"})
			result.Skipped++
			continue
		}
		rawPhase := firstNonEmpty(rowValueOf(row, "fase", "phase"), "pondasi")
		phase := models.NormalizeFase(rawPhase)
		book := models.Book{SchoolID: schoolID, ClassID: classPtr, ParentID: parentPtr, Title: title, Author: firstNonEmpty(row["author"], "CSV Import"), Code: code, Category: firstNonEmpty(row["category"], "foundation_element"), NodeType: firstNonEmpty(row["node_type"], "subject"), OrderNo: parseCSVInt(row, "order_no", result, rowNo), Semester: parseCSVInt(row, "semester", result, rowNo), Phase: phase, SubjectGroup: subjectGroup, ReportVisible: true}
		if found {
			r.DB.Model(&existing).Updates(book)
			result.Updated++
		} else if err := r.DB.Create(&book).Error; err != nil {
			result.Errors = append(result.Errors, importRowError{Row: rowNo, Field: "row", Error: "failed to insert subject"})
		} else {
			result.Inserted++
		}
	}
}

// hasNestedSubjectsColumns reports whether the uploaded sheet/CSV uses the
// nested Elemen & Capaian format: Elemen, Sub Elemen, Capaian / Tujuan
// Pembelajaran (TP), Semester, Kategori, Kode.
func hasNestedSubjectsColumns(rows []map[string]string) bool {
	for _, row := range rows {
		for k := range row {
			nk := normalizeSubjectKey(k)
			if nk == "" {
				continue
			}
			if strings.HasPrefix(nk, "elemen") || strings.HasPrefix(nk, "element") ||
				strings.HasPrefix(nk, "capaian") || strings.HasPrefix(nk, "tujuanpembelajaran") ||
				strings.HasPrefix(nk, "tp") || strings.HasPrefix(nk, "learningobjective") {
				return true
			}
		}
	}
	return false
}

// normalizeSubjectKey lowercases and strips spaces/underscores so headers like
// "Capaian / Tujuan Pembelajaran (TP)" and "sub_elemen" match a stable key.
func normalizeSubjectKey(key string) string {
	// Strip a possible UTF-8 BOM before lowercasing/trimming: spreadsheet
	// exports (Excel "CSV UTF-8", XLSX shared strings) can prepend U+FEFF to
	// the very first header, which would otherwise break key matching in
	// hasNestedSubjectsColumns, rowValueOf and the subject importers.
	key = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(key, "\ufeff")))
	return strings.NewReplacer(" ", "", "_", "").Replace(key)
}

// rowValueOf returns the first non-empty value among the given header
// patterns, preferring exact key matches then prefix matches.
func rowValueOf(row map[string]string, patterns ...string) string {
	for _, p := range patterns {
		for k, v := range row {
			if normalizeSubjectKey(k) == p && strings.TrimSpace(v) != "" {
				return strings.TrimSpace(v)
			}
		}
	}
	keys := make([]string, 0, len(row))
	for k := range row {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		nk := normalizeSubjectKey(k)
		for _, p := range patterns {
			if nk != "" && strings.HasPrefix(nk, p) && strings.TrimSpace(row[k]) != "" {
				return strings.TrimSpace(row[k])
			}
		}
	}
	return ""
}

func (r *excelExchangeRepository) importSubjectsNested(schoolID *string, rows []map[string]string, dryRun bool, result *importResult) {
	elementCache := map[string]string{}
	seen := map[string]bool{}

	for i, row := range rows {
		rowNo := i + 2
		if rStr := strings.TrimSpace(row["_row_no"]); rStr != "" {
			if parsedNo, err := strconv.Atoi(rStr); err == nil {
				rowNo = parsedNo
			}
		}

		elemen := strings.TrimSpace(rowValueOf(row, "elemen", "element"))
		if elemen == "" {
			result.Errors = append(result.Errors, importRowError{Row: rowNo, Field: "elemen", Error: "required"})
			result.Skipped++
			continue
		}
		capaian := strings.TrimSpace(rowValueOf(row, "capaian", "tujuanpembelajaran", "tp", "learningobjective", "title"))
		if capaian == "" {
			result.Errors = append(result.Errors, importRowError{Row: rowNo, Field: "capaian", Error: "required"})
			result.Skipped++
			continue
		}
		dedupeKey := strings.ToLower(elemen + "|" + capaian)
		if seen[dedupeKey] {
			result.Errors = append(result.Errors, importRowError{Row: rowNo, Field: "capaian", Error: "duplicate in file"})
			result.Skipped++
			continue
		}
		seen[dedupeKey] = true

		subElemen := strings.TrimSpace(rowValueOf(row, "subelemen", "subelement", "sub"))
		category := strings.TrimSpace(rowValueOf(row, "kategori", "category"))
		if category == "" {
			category = "foundation_element"
		}
		code := strings.TrimSpace(rowValueOf(row, "kode", "code"))
		semester := parseCSVInt(row, "semester", result, rowNo)
		subjectGroup := strings.ToLower(strings.TrimSpace(rowValueOf(row, "subjectgroup", "kelompokmapel")))
		if subjectGroup == "" {
			subjectGroup = models.SubjectGroupWajib
		} else if !models.IsValidSubjectGroup(subjectGroup) {
			result.Errors = append(result.Errors, importRowError{Row: rowNo, Field: "subject_group", Error: "invalid subject_group"})
			result.Skipped++
			continue
		}
		rawPhase := strings.TrimSpace(rowValueOf(row, "fase", "phase"))
		phase := "pondasi"
		if rawPhase != "" {
			phase = models.NormalizeFase(rawPhase)
		}

		if schoolID == nil {
			result.Skipped++
			continue
		}

		// Parent Elemen (Kurikulum Merdeka): find or create.
		elemenID, err := r.findOrCreateNestedBook(schoolID, "element", elemen, category, subjectGroup, phase, nil, dryRun, elementCache)
		if err != nil {
			result.Errors = append(result.Errors, importRowError{Row: rowNo, Field: "elemen", Error: "failed to create element"})
			result.Skipped++
			continue
		}

		// Optional Sub Elemen: find or create under the element.
		parentID := elemenID
		if subElemen != "" {
			var subID string
			subID, err = r.findOrCreateNestedBook(schoolID, "sub_element", subElemen, category, subjectGroup, phase, &elemenID, dryRun, elementCache)
			if err != nil {
				result.Errors = append(result.Errors, importRowError{Row: rowNo, Field: "sub_elemen", Error: "failed to create sub element"})
				result.Skipped++
				continue
			}
			parentID = subID
		}

		if parentID == "" && !dryRun {
			result.Errors = append(result.Errors, importRowError{Row: rowNo, Field: "elemen", Error: "element not found in this school and could not be created"})
			result.Skipped++
			continue
		}
		if parentID == "" {
			// Dry run and the element is new: the row would be an insert.
			result.Inserted++
			continue
		}

		// Capaian / Tujuan Pembelajaran: find or create under the parent.
		found, err := r.findOrCreateLearningObjective(schoolID, parentID, capaian, code, semester, category, subjectGroup, phase, dryRun)
		if err != nil {
			result.Errors = append(result.Errors, importRowError{Row: rowNo, Field: "capaian", Error: "failed to upsert capaian"})
			result.Skipped++
			continue
		}
		if found {
			result.Updated++
		} else {
			result.Inserted++
		}
	}
}

func (r *excelExchangeRepository) findOrCreateNestedBook(schoolID *string, nodeType, title, category, subjectGroup, phase string, parentID *string, dryRun bool, cache map[string]string) (string, error) {
	title = strings.TrimSpace(title)
	if title == "" || schoolID == nil {
		return "", nil
	}
	if subjectGroup == "" {
		subjectGroup = models.SubjectGroupWajib
	}
	if phase == "" {
		phase = "pondasi"
	}
	parentVal := ""
	if parentID != nil {
		parentVal = *parentID
	}
	cacheKey := strings.ToLower(nodeType + "|" + parentVal + "|" + title)
	if id, ok := cache[cacheKey]; ok {
		return id, nil
	}

	var existing models.Book
	var found bool
	if parentID != nil && *parentID != "" {
		found = r.DB.Where("school_id = ? AND LOWER(TRIM(title)) = LOWER(TRIM(?)) AND node_type = ? AND parent_id = ?", *schoolID, title, nodeType, *parentID).First(&existing).Error() == nil
	} else {
		found = r.DB.Where("school_id = ? AND LOWER(TRIM(title)) = LOWER(TRIM(?)) AND node_type = ?", *schoolID, title, nodeType).First(&existing).Error() == nil
	}
	if found {
		cache[cacheKey] = existing.ID
		return existing.ID, nil
	}
	if dryRun {
		cache[cacheKey] = ""
		return "", nil
	}
	book := models.Book{
		SchoolID:      schoolID,
		ParentID:      parentID,
		NodeType:      nodeType,
		Title:         title,
		Category:      category,
		SubjectGroup:  subjectGroup,
		Phase:         phase,
		ReportVisible: true,
	}
	if err := r.DB.Create(&book).Error; err != nil {
		cache[cacheKey] = ""
		return "", err
	}
	cache[cacheKey] = book.ID
	return book.ID, nil
}

func (r *excelExchangeRepository) findOrCreateLearningObjective(schoolID *string, parentID, capaian, code string, semester int, category, subjectGroup, phase string, dryRun bool) (bool, error) {
	if subjectGroup == "" {
		subjectGroup = models.SubjectGroupWajib
	}
	if phase == "" {
		phase = "pondasi"
	}
	var existing models.Book
	found := r.DB.Where("school_id = ? AND LOWER(TRIM(title)) = LOWER(TRIM(?)) AND node_type = ? AND parent_id = ?", *schoolID, capaian, "learning_objective", parentID).First(&existing).Error() == nil
	if found {
		if !dryRun {
			_ = r.DB.Model(&existing).Updates(models.Book{Code: code, Semester: semester, Category: category, SubjectGroup: subjectGroup, Phase: phase, ReportVisible: true})
		}
		return true, nil
	}
	if dryRun {
		return false, nil
	}
	tp := models.Book{
		SchoolID:      schoolID,
		ParentID:      &parentID,
		NodeType:      "learning_objective",
		Title:         capaian,
		Code:          code,
		Semester:      semester,
		Category:      category,
		SubjectGroup:  subjectGroup,
		Phase:         phase,
		ReportVisible: true,
	}
	if err := r.DB.Create(&tp).Error; err != nil {
		return false, err
	}
	return false, nil
}

func (r *excelExchangeRepository) importTeachers(c *gin.Context, schoolID *string, rows []map[string]string, dryRun bool, result *importResult) {
	if schoolID == nil || strings.TrimSpace(*schoolID) == "" {
		result.Errors = append(result.Errors, importRowError{Row: 1, Field: "school_id", Error: "school_id is required"})
		return
	}
	_, callerRole := tenantContext(c)
	reservedUsernames := map[string]struct{}{}
	enrichedPreview := make([]map[string]string, 0, len(rows))

	for i, row := range rows {
		rowNo := i + 2
		if rStr := strings.TrimSpace(row["_row_no"]); rStr != "" {
			if parsedNo, err := strconv.Atoi(rStr); err == nil {
				rowNo = parsedNo
			}
		}

		nama := strings.TrimSpace(rowValueOf(row, "namalengkap", "nama"))
		if nama == "" {
			result.Errors = append(result.Errors, importRowError{Row: rowNo, Field: "nama_lengkap", Error: "required"})
			result.Skipped++
			continue
		}

		rawRole := strings.TrimSpace(rowValueOf(row, "role", "peran"))
		role := auth.NormalizeLegacyRole(rawRole)
		if role == "" {
			role = auth.RoleGuruMapel
		}
		if !auth.IsValidRole(role) || role == auth.RoleSuperAdmin || (role == auth.RoleAdmin && callerRole != auth.RoleSuperAdmin) || role == auth.RoleSiswa || role == auth.RoleOrangTua {
			result.Errors = append(result.Errors, importRowError{Row: rowNo, Field: "role", Error: "role must be one of guru_mapel, wali_kelas, kepsek"})
			result.Skipped++
			continue
		}

		password := strings.TrimSpace(rowValueOf(row, "password", "katasandi"))
		if len(password) < 6 {
			result.Errors = append(result.Errors, importRowError{Row: rowNo, Field: "password", Error: "password minimal 6 karakter"})
			result.Skipped++
			continue
		}

		nip := strings.TrimSpace(rowValueOf(row, "nip"))
		email := strings.TrimSpace(rowValueOf(row, "email"))
		noHP := strings.TrimSpace(rowValueOf(row, "nohp", "hp", "telepon"))

		candidates, err := GenerateUsernameCandidates(nama)
		if err != nil {
			result.Errors = append(result.Errors, importRowError{Row: rowNo, Field: "nama_lengkap", Error: err.Error()})
			result.Skipped++
			continue
		}
		username, err := ResolveUniqueUsername(r.DB, candidates, reservedUsernames)
		if err != nil {
			result.Errors = append(result.Errors, importRowError{Row: rowNo, Field: "username", Error: "failed to generate unique username"})
			result.Skipped++
			continue
		}
		reservedUsernames[strings.ToLower(username)] = struct{}{}

		if len(enrichedPreview) < 10 {
			enrichedPreview = append(enrichedPreview, map[string]string{
				"nama_lengkap": nama,
				"username":     username,
				"role":         role,
				"nip":          nip,
				"email":        email,
				"no_hp":        noHP,
			})
		}

		if dryRun {
			result.Inserted++
			continue
		}

		hashed, err := auth.HashPassword(password)
		if err != nil {
			result.Errors = append(result.Errors, importRowError{Row: rowNo, Field: "password", Error: "failed to hash password"})
			result.Skipped++
			continue
		}

		newUser := models.User{
			Username:    username,
			SchoolID:    schoolID,
			Password:    hashed,
			Role:        role,
			NamaLengkap: nama,
			NIP:         nip,
			Email:       email,
			NoHP:        noHP,
		}
		if err := r.DB.Create(&newUser).Error; err != nil {
			result.Errors = append(result.Errors, importRowError{Row: rowNo, Field: "row", Error: "failed to insert teacher"})
			result.Skipped++
			continue
		}
		writeAuditLog(r.DB, c, models.AuditLog{
			SchoolID:   schoolID,
			Action:     "teacher_bulk_imported",
			EntityType: "user",
			EntityID:   newUser.ID,
			AfterJSON: auditJSON(map[string]any{
				"id":           newUser.ID,
				"username":     newUser.Username,
				"nama_lengkap": newUser.NamaLengkap,
				"role":         newUser.Role,
			}),
		})
		result.Inserted++
	}
	result.Preview = enrichedPreview
}

func (r *excelExchangeRepository) exportTeachers(schoolID *string, w *csv.Writer) {
	_ = w.Write([]string{"id", "username", "nama_lengkap", "role", "nip", "email", "no_hp"})
	var users []models.User
	q := r.DB.Model(&models.User{}).Where("role IN ?", []string{auth.RoleGuruMapel, auth.RoleWaliKelas, auth.RoleKepsek, auth.LegacyRoleGuru})
	if schoolID != nil {
		q = q.Where("school_id = ?", *schoolID)
	}
	q.Order("nama_lengkap asc").Find(&users)
	for _, u := range users {
		_ = w.Write([]string{u.ID, u.Username, u.NamaLengkap, u.Role, u.NIP, u.Email, u.NoHP})
	}
}

func (r *excelExchangeRepository) importGrades(schoolID *string, rows []map[string]string, dryRun bool, result *importResult) {
	seen := map[string]bool{}
	for i, row := range rows {
		rowNo := i + 2
		studentID := requiredCSV(row, "student_id", result, rowNo)
		bookID := requiredCSV(row, "book_id", result, rowNo)
		semester := parseCSVInt(row, "semester", result, rowNo)
		academicYear := requiredCSV(row, "academic_year", result, rowNo)
		key := studentID + "|" + bookID + "|" + strconv.Itoa(semester) + "|" + academicYear
		if seen[key] {
			result.Errors = append(result.Errors, importRowError{Row: rowNo, Field: "row", Error: "duplicate grade in file"})
			continue
		}
		seen[key] = true
		if studentID == "" || bookID == "" || semester == 0 || academicYear == "" {
			continue
		}
		if err := ensureGradeEditable(r.DB, schoolID, studentID, academicYear, semester); err != nil {
			result.Errors = append(result.Errors, importRowError{Row: rowNo, Field: "row", Error: err.Error()})
			continue
		}
		var book models.Book
		if err := r.DB.Where("id = ? AND school_id = ?", bookID, *schoolID).First(&book).Error(); err != nil {
			result.Errors = append(result.Errors, importRowError{Row: rowNo, Field: "book_id", Error: "subject not found in this school"})
			continue
		}
		var existing models.Grade
		found := r.DB.Where("school_id = ? AND student_id = ? AND book_id = ? AND semester = ? AND academic_year = ?", *schoolID, studentID, bookID, semester, academicYear).First(&existing).Error() == nil
		if dryRun {
			if found {
				result.Updated++
			} else {
				result.Inserted++
			}
			continue
		}
		enrollment, err := resolveEnrollmentForTerm(r.DB, schoolID, nil, studentID, academicYear, semester)
		if err != nil {
			result.Errors = append(result.Errors, importRowError{Row: rowNo, Field: "student_id", Error: err.Error()})
			continue
		}
		if found {
			r.DB.Model(&existing).Updates(map[string]interface{}{"final_score": row["final_score"], "notes": row["notes"], "enrollment_id": enrollment.ID})
			result.Updated++
		} else {
			grade := models.Grade{SchoolID: schoolID, EnrollmentID: &enrollment.ID, StudentID: studentID, BookID: bookID, Semester: semester, AcademicYear: academicYear, FinalScore: row["final_score"], Notes: row["notes"]}
			if err := r.DB.Create(&grade).Error; err != nil {
				result.Errors = append(result.Errors, importRowError{Row: rowNo, Field: "row", Error: "failed to insert grade"})
			} else {
				result.Inserted++
			}
		}
	}
}

func (r *excelExchangeRepository) importAttendances(schoolID *string, rows []map[string]string, dryRun bool, result *importResult) {
	for i, row := range rows {
		rowNo := i + 2
		studentID := requiredCSV(row, "student_id", result, rowNo)
		semester := parseCSVInt(row, "semester", result, rowNo)
		academicYear := requiredCSV(row, "academic_year", result, rowNo)
		if studentID == "" || semester == 0 || academicYear == "" {
			continue
		}
		if err := ensureGradeEditable(r.DB, schoolID, studentID, academicYear, semester); err != nil {
			result.Errors = append(result.Errors, importRowError{Row: rowNo, Field: "row", Error: err.Error()})
			continue
		}
		var existing models.Attendance
		found := r.DB.Where("school_id = ? AND student_id = ? AND semester = ? AND academic_year = ?", *schoolID, studentID, semester, academicYear).First(&existing).Error() == nil
		if dryRun {
			if found {
				result.Updated++
			} else {
				result.Inserted++
			}
			continue
		}
		enrollment, err := resolveEnrollmentForTerm(r.DB, schoolID, nil, studentID, academicYear, semester)
		if err != nil {
			result.Errors = append(result.Errors, importRowError{Row: rowNo, Field: "student_id", Error: err.Error()})
			continue
		}
		updates := models.Attendance{SchoolID: schoolID, EnrollmentID: &enrollment.ID, StudentID: studentID, Semester: semester, AcademicYear: academicYear, SickDays: parseCSVInt(row, "sick_days", result, rowNo), PermissionDays: parseCSVInt(row, "permission_days", result, rowNo), AbsentDays: parseCSVInt(row, "absent_days", result, rowNo), PresentDays: parseCSVInt(row, "present_days", result, rowNo)}
		if found {
			r.DB.Model(&existing).Updates(updates)
			result.Updated++
		} else if err := r.DB.Create(&updates).Error; err != nil {
			result.Errors = append(result.Errors, importRowError{Row: rowNo, Field: "row", Error: "failed to insert attendance"})
		} else {
			result.Inserted++
		}
	}
}

func (r *excelExchangeRepository) importHealth(schoolID *string, rows []map[string]string, dryRun bool, result *importResult) {
	for i, row := range rows {
		rowNo := i + 2
		studentID := requiredCSV(row, "student_id", result, rowNo)
		semester := parseCSVInt(row, "semester", result, rowNo)
		academicYear := requiredCSV(row, "academic_year", result, rowNo)
		period := parseCSVInt(row, "period", result, rowNo)
		if studentID == "" || semester == 0 || academicYear == "" || period == 0 {
			continue
		}
		if err := ensureGradeEditable(r.DB, schoolID, studentID, academicYear, semester); err != nil {
			result.Errors = append(result.Errors, importRowError{Row: rowNo, Field: "row", Error: err.Error()})
			continue
		}
		var existing models.StudentHealthExamination
		found := r.DB.Where("school_id = ? AND student_id = ? AND semester = ? AND academic_year = ? AND period = ?", *schoolID, studentID, semester, academicYear, period).First(&existing).Error() == nil
		if dryRun {
			if found {
				result.Updated++
			} else {
				result.Inserted++
			}
			continue
		}
		enrollment, err := resolveEnrollmentForTerm(r.DB, schoolID, nil, studentID, academicYear, semester)
		if err != nil {
			result.Errors = append(result.Errors, importRowError{Row: rowNo, Field: "student_id", Error: err.Error()})
			continue
		}
		updates := models.StudentHealthExamination{SchoolID: schoolID, EnrollmentID: &enrollment.ID, StudentID: studentID, Semester: semester, AcademicYear: academicYear, Period: period, ExaminationDate: parseCSVDatePtr(row, "examination_date", result, rowNo), NutritionStatus: parseCSVInt(row, "nutrition_status", result, rowNo), HairHead: parseCSVInt(row, "hair_head", result, rowNo), VisionEyes: parseCSVInt(row, "vision_eyes", result, rowNo), HearingEars: parseCSVInt(row, "hearing_ears", result, rowNo), Nose: parseCSVInt(row, "nose", result, rowNo), MouthTeeth: parseCSVInt(row, "mouth_teeth", result, rowNo), Skin: parseCSVInt(row, "skin", result, rowNo), Nails: parseCSVInt(row, "nails", result, rowNo), BodyHygiene: parseCSVInt(row, "body_hygiene", result, rowNo), ClothingHygiene: parseCSVInt(row, "clothing_hygiene", result, rowNo), WeightKg: parseCSVFloatPtr(row, "weight_kg", result, rowNo), HeightCm: parseCSVFloatPtr(row, "height_cm", result, rowNo), HeadCircumference: parseCSVFloatPtr(row, "head_circumference_cm", result, rowNo), Notes: row["notes"]}
		if found {
			r.DB.Model(&existing).Updates(updates)
			result.Updated++
		} else if err := r.DB.Create(&updates).Error; err != nil {
			result.Errors = append(result.Errors, importRowError{Row: rowNo, Field: "row", Error: "failed to insert health"})
		} else {
			result.Inserted++
		}
	}
}

func (r *excelExchangeRepository) exportStudents(schoolID *string, w *csv.Writer) {
	_ = w.Write([]string{"id", "nama", "nama_panggilan", "email", "nis", "nisn", "jenis_kelamin", "class_id", "nama_ayah", "nama_ibu", "nama_wali", "status"})
	var rows []models.Student
	q := r.DB.Order("nama asc")
	if schoolID != nil {
		q = q.Where("school_id = ?", *schoolID)
	}
	q.Find(&rows)
	for _, s := range rows {
		classID := ""
		if s.ClassID != nil {
			classID = *s.ClassID
		}
		_ = w.Write([]string{s.ID, s.Nama, s.NamaPanggilan, s.Email, s.NIS, s.NISN, s.JenisKelamin, classID, s.NamaAyah, s.NamaIbu, s.NamaWali, s.Status})
	}
}

func (r *excelExchangeRepository) exportSubjects(schoolID *string, w *csv.Writer) {
	_ = w.Write([]string{"Elemen", "Sub Elemen", "Capaian / Tujuan Pembelajaran (TP)", "Semester", "Kategori", "Kode"})
	var elements []models.Book
	if schoolID != nil {
		_ = r.DB.Where("school_id = ? AND node_type = ?", *schoolID, "element").Find(&elements)
	} else {
		_ = r.DB.Where("node_type = ?", "element").Find(&elements)
	}
	sort.Slice(elements, func(i, j int) bool { return strings.ToLower(elements[i].Title) < strings.ToLower(elements[j].Title) })
	for _, el := range elements {
		wrote := false
		var subs []models.Book
		_ = r.DB.Where("parent_id = ? AND node_type = ?", el.ID, "sub_element").Find(&subs)
		sort.Slice(subs, func(i, j int) bool { return strings.ToLower(subs[i].Title) < strings.ToLower(subs[j].Title) })
		for _, sub := range subs {
			var tps []models.Book
			_ = r.DB.Where("parent_id = ? AND node_type = ?", sub.ID, "learning_objective").Find(&tps)
			sort.Slice(tps, func(i, j int) bool { return strings.ToLower(tps[i].Title) < strings.ToLower(tps[j].Title) })
			if len(tps) == 0 {
				_ = w.Write([]string{el.Title, sub.Title, "", "", el.Category, el.Code})
				wrote = true
				continue
			}
			for _, tp := range tps {
				_ = w.Write([]string{el.Title, sub.Title, tp.Title, strconv.Itoa(tp.Semester), tp.Category, tp.Code})
				wrote = true
			}
		}
		var directTps []models.Book
		_ = r.DB.Where("parent_id = ? AND node_type = ?", el.ID, "learning_objective").Find(&directTps)
		for _, tp := range directTps {
			_ = w.Write([]string{el.Title, "", tp.Title, strconv.Itoa(tp.Semester), tp.Category, tp.Code})
			wrote = true
		}
		if !wrote {
			_ = w.Write([]string{el.Title, "", "", "", "", ""})
		}
	}
}

func (r *excelExchangeRepository) exportGrades(schoolID *string, w *csv.Writer) {
	_ = w.Write([]string{"id", "student_id", "book_id", "semester", "academic_year", "final_score", "notes"})
	var rows []models.Grade
	q := r.DB.Order("academic_year desc, semester asc, student_id asc, book_id asc")
	if schoolID != nil {
		q = q.Where("school_id = ?", *schoolID)
	}
	q.Find(&rows)
	for _, g := range rows {
		_ = w.Write([]string{g.ID, g.StudentID, g.BookID, strconv.Itoa(g.Semester), g.AcademicYear, g.FinalScore, g.Notes})
	}
}

func (r *excelExchangeRepository) exportAttendances(schoolID *string, w *csv.Writer) {
	_ = w.Write([]string{"id", "student_id", "semester", "academic_year", "sick_days", "permission_days", "absent_days", "present_days"})
	var rows []models.Attendance
	q := r.DB.Order("academic_year desc, semester asc, student_id asc")
	if schoolID != nil {
		q = q.Where("school_id = ?", *schoolID)
	}
	q.Find(&rows)
	for _, a := range rows {
		_ = w.Write([]string{a.ID, a.StudentID, strconv.Itoa(a.Semester), a.AcademicYear, strconv.Itoa(a.SickDays), strconv.Itoa(a.PermissionDays), strconv.Itoa(a.AbsentDays), strconv.Itoa(a.PresentDays)})
	}
}

func (r *excelExchangeRepository) exportHealth(schoolID *string, w *csv.Writer) {
	_ = w.Write([]string{"id", "student_id", "semester", "academic_year", "period", "examination_date", "nutrition_status", "hair_head", "vision_eyes", "hearing_ears", "nose", "mouth_teeth", "skin", "nails", "body_hygiene", "clothing_hygiene", "weight_kg", "height_cm", "head_circumference_cm", "notes"})
	var rows []models.StudentHealthExamination
	q := r.DB.Order("academic_year desc, semester asc, period asc, student_id asc")
	if schoolID != nil {
		q = q.Where("school_id = ?", *schoolID)
	}
	q.Find(&rows)
	for _, h := range rows {
		date, weight, height, head := "", "", "", ""
		if h.ExaminationDate != nil {
			date = h.ExaminationDate.Format("2006-01-02")
		}
		if h.WeightKg != nil {
			weight = fmt.Sprintf("%.1f", *h.WeightKg)
		}
		if h.HeightCm != nil {
			height = fmt.Sprintf("%.1f", *h.HeightCm)
		}
		if h.HeadCircumference != nil {
			head = fmt.Sprintf("%.1f", *h.HeadCircumference)
		}
		_ = w.Write([]string{h.ID, h.StudentID, strconv.Itoa(h.Semester), h.AcademicYear, strconv.Itoa(h.Period), date, strconv.Itoa(h.NutritionStatus), strconv.Itoa(h.HairHead), strconv.Itoa(h.VisionEyes), strconv.Itoa(h.HearingEars), strconv.Itoa(h.Nose), strconv.Itoa(h.MouthTeeth), strconv.Itoa(h.Skin), strconv.Itoa(h.Nails), strconv.Itoa(h.BodyHygiene), strconv.Itoa(h.ClothingHygiene), weight, height, head, h.Notes})
	}
}

func (r *excelExchangeRepository) exportReports(schoolID *string, w *csv.Writer) {
	_ = w.Write([]string{"id", "student_id", "semester", "academic_year", "status", "finalized_at", "snapshot_hash", "snapshot_version"})
	var rows []models.ReportCard
	q := r.DB.Order("academic_year desc, semester asc, student_id asc")
	if schoolID != nil {
		q = q.Where("school_id = ?", *schoolID)
	}
	q.Find(&rows)
	for _, report := range rows {
		finalizedAt := ""
		if report.FinalizedAt != nil {
			finalizedAt = report.FinalizedAt.Format(time.RFC3339)
		}
		_ = w.Write([]string{report.ID, report.StudentID, strconv.Itoa(report.Semester), report.AcademicYear, string(report.Status), finalizedAt, report.SnapshotHash, strconv.Itoa(report.SnapshotVersion)})
	}
}
