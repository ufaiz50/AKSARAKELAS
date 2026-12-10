package api

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.uber.org/zap"
	"golang-rest-api-template/pkg/auth"
	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/models"
	"gorm.io/gorm"
)

func TestRequiredCSVAndPreviewRows(t *testing.T) {
	rows := []map[string]string{
		{"nama": "A"},
		{"nama": "B"},
		{"nama": "C"},
	}
	preview := firstPreviewRows(rows, 2)
	if len(preview) != 2 || preview[1]["nama"] != "B" {
		t.Fatalf("unexpected preview rows %#v", preview)
	}
	result := importResult{}
	if value := requiredCSV(map[string]string{"nama": "  "}, "nama", &result, 2); value != "" {
		t.Fatalf("expected empty required value, got %q", value)
	}
	if len(result.Errors) != 1 || result.Errors[0].Field != "nama" {
		t.Fatalf("expected required field error, got %#v", result.Errors)
	}
}

type fakeExcelStore struct {
	classes  []models.Class
	students []models.Student
	books    []models.Book
}

type fakeExcelDB struct {
	store *fakeExcelStore
	conds []fakeCond
	err   error
}

type fakeCond struct {
	query string
	args  []interface{}
}

func newFakeExcelDB() *fakeExcelDB {
	return &fakeExcelDB{store: &fakeExcelStore{}}
}

func (f *fakeExcelDB) clone() *fakeExcelDB {
	c := make([]fakeCond, len(f.conds))
	copy(c, f.conds)
	return &fakeExcelDB{store: f.store, conds: c, err: f.err}
}

func newGormResult(err error) *gorm.DB {
	db, _ := gorm.Open(nil, &gorm.Config{
		DryRun:                 true,
		SkipDefaultTransaction: true,
	})
	db.Error = err
	return db
}

func (f *fakeExcelDB) Offset(offset int) *gorm.DB { return newGormResult(nil) }
func (f *fakeExcelDB) Limit(limit int) *gorm.DB   { return newGormResult(nil) }
func (f *fakeExcelDB) Find(dest interface{}, conds ...interface{}) *gorm.DB {
	if ptr, ok := dest.(*[]models.Book); ok {
		next := f.clone()
		var out []models.Book
		for _, bk := range f.store.books {
			if matchBook(bk, next.conds) {
				out = append(out, bk)
			}
		}
		*ptr = out
	}
	return newGormResult(nil)
}
func (f *fakeExcelDB) Delete(value interface{}, conds ...interface{}) *gorm.DB {
	return newGormResult(nil)
}
func (f *fakeExcelDB) Order(value interface{}) *gorm.DB { return newGormResult(nil) }
func (f *fakeExcelDB) Preload(query string, args ...interface{}) database.Database {
	return f.clone()
}
func (f *fakeExcelDB) Error() error { return f.err }
func (f *fakeExcelDB) Transaction(fn func(database.Database) error) error {
	return fn(f)
}

func (f *fakeExcelDB) Where(query interface{}, args ...interface{}) database.Database {
	next := f.clone()
	qStr, _ := query.(string)
	next.conds = append(next.conds, fakeCond{query: qStr, args: args})
	return next
}

func (f *fakeExcelDB) First(dest interface{}, conds ...interface{}) database.Database {
	next := f.clone()
	switch d := dest.(type) {
	case *models.Class:
		for _, cl := range f.store.classes {
			if matchClass(cl, next.conds) {
				*d = cl
				next.err = nil
				return next
			}
		}
		next.err = gorm.ErrRecordNotFound
	case *models.Student:
		for _, st := range f.store.students {
			if matchStudent(st, next.conds) {
				*d = st
				next.err = nil
				return next
			}
		}
		next.err = gorm.ErrRecordNotFound
	case *models.Book:
		for _, bk := range f.store.books {
			if matchBook(bk, next.conds) {
				*d = bk
				next.err = nil
				return next
			}
		}
		next.err = gorm.ErrRecordNotFound
	default:
		next.err = gorm.ErrRecordNotFound
	}
	return next
}

func (f *fakeExcelDB) Create(value interface{}) *gorm.DB {
	switch v := value.(type) {
	case *models.Class:
		if v.ID == "" {
			v.ID = uuid.NewString()
		}
		f.store.classes = append(f.store.classes, *v)
		return newGormResult(nil)
	case *models.Student:
		if v.ID == "" {
			v.ID = uuid.NewString()
		}
		f.store.students = append(f.store.students, *v)
		return newGormResult(nil)
	case *models.Book:
		if v.ID == "" {
			v.ID = uuid.NewString()
		}
		f.store.books = append(f.store.books, *v)
		return newGormResult(nil)
	default:
		return newGormResult(fmt.Errorf("unsupported model in fakeExcelDB.Create"))
	}
}

func (f *fakeExcelDB) Model(model interface{}) *gorm.DB {
	db := newGormResult(nil)
	_ = db.Callback().Update().Register("fake:update", func(tx *gorm.DB) {
		target, ok := tx.Statement.Model.(*models.Student)
		if !ok || target == nil {
			return
		}
		dest, ok := tx.Statement.Dest.(models.Student)
		if !ok {
			if ptr, ok2 := tx.Statement.Dest.(*models.Student); ok2 && ptr != nil {
				dest = *ptr
			} else {
				return
			}
		}
		for i := range f.store.students {
			if f.store.students[i].ID == target.ID {
				mergeStudent(&f.store.students[i], dest)
				*target = f.store.students[i]
				return
			}
		}
	})
	return db.Model(model)
}

func (f *fakeExcelDB) Updates(value interface{}) *gorm.DB {
	return newGormResult(nil)
}

func mergeStudent(dst *models.Student, src models.Student) {
	if src.Nama != "" {
		dst.Nama = src.Nama
	}
	if src.NamaPanggilan != "" {
		dst.NamaPanggilan = src.NamaPanggilan
	}
	if src.NIS != "" {
		dst.NIS = src.NIS
	}
	if src.NISN != "" {
		dst.NISN = src.NISN
	}
	if src.JenisKelamin != "" {
		dst.JenisKelamin = src.JenisKelamin
	}
	if src.TempatLahir != "" {
		dst.TempatLahir = src.TempatLahir
	}
	if src.TanggalLahir != nil {
		dst.TanggalLahir = src.TanggalLahir
	}
	if src.Agama != "" {
		dst.Agama = src.Agama
	}
	if src.AnakKe != nil {
		dst.AnakKe = src.AnakKe
	}
	if src.AlamatOrangtuaJalan != "" {
		dst.AlamatOrangtuaJalan = src.AlamatOrangtuaJalan
	}
	if src.AlamatOrangtuaKecamatan != "" {
		dst.AlamatOrangtuaKecamatan = src.AlamatOrangtuaKecamatan
	}
	if src.AlamatOrangtuaKabupaten != "" {
		dst.AlamatOrangtuaKabupaten = src.AlamatOrangtuaKabupaten
	}
	if src.AlamatOrangtuaProvinsi != "" {
		dst.AlamatOrangtuaProvinsi = src.AlamatOrangtuaProvinsi
	}
	if src.NoHPOrangtua != "" {
		dst.NoHPOrangtua = src.NoHPOrangtua
	}
	if src.NamaAyah != "" {
		dst.NamaAyah = src.NamaAyah
	}
	if src.PekerjaanAyah != "" {
		dst.PekerjaanAyah = src.PekerjaanAyah
	}
	if src.NamaIbu != "" {
		dst.NamaIbu = src.NamaIbu
	}
	if src.PekerjaanIbu != "" {
		dst.PekerjaanIbu = src.PekerjaanIbu
	}
	if src.NamaWali != "" {
		dst.NamaWali = src.NamaWali
	}
	if src.PekerjaanWali != "" {
		dst.PekerjaanWali = src.PekerjaanWali
	}
	if src.ClassID != nil {
		dst.ClassID = src.ClassID
	}
	if src.Status != "" {
		dst.Status = src.Status
	}
}

func matchClass(cl models.Class, conds []fakeCond) bool {
	for _, c := range conds {
		q := strings.ToLower(strings.TrimSpace(c.query))
		switch {
		case q == "school_id = ? and lower(trim(name)) = lower(trim(?))" && len(c.args) == 2:
			sid, _ := c.args[0].(string)
			name, _ := c.args[1].(string)
			if cl.SchoolID == nil || *cl.SchoolID != sid || !strings.EqualFold(strings.TrimSpace(cl.Name), strings.TrimSpace(name)) {
				return false
			}
		case q == "id = ? and school_id = ?" && len(c.args) == 2:
			id, _ := c.args[0].(string)
			sid, _ := c.args[1].(string)
			if cl.ID != id || cl.SchoolID == nil || *cl.SchoolID != sid {
				return false
			}
		default:
			return false
		}
	}
	return len(conds) > 0
}

func matchStudent(st models.Student, conds []fakeCond) bool {
	for _, c := range conds {
		q := strings.ToLower(strings.TrimSpace(c.query))
		switch {
		case q == "school_id = ?" && len(c.args) == 1:
			sid, _ := c.args[0].(string)
			if st.SchoolID == nil || *st.SchoolID != sid {
				return false
			}
		case q == "id = ?" && len(c.args) == 1:
			id, _ := c.args[0].(string)
			if st.ID != id {
				return false
			}
		case q == "school_id = ? and nisn = ?" && len(c.args) == 2:
			sid, _ := c.args[0].(string)
			nisn, _ := c.args[1].(string)
			if st.SchoolID == nil || *st.SchoolID != sid || st.NISN != nisn {
				return false
			}
		case q == "school_id = ? and nis = ?" && len(c.args) == 2:
			sid, _ := c.args[0].(string)
			nis, _ := c.args[1].(string)
			if st.SchoolID == nil || *st.SchoolID != sid || st.NIS != nis {
				return false
			}
		case strings.Contains(q, "lower(trim(nama))") && len(c.args) == 3:
			sid, _ := c.args[0].(string)
			normName, _ := c.args[1].(string)
			dobStr, _ := c.args[2].(string)
			if st.SchoolID == nil || *st.SchoolID != sid {
				return false
			}
			if strings.ToLower(strings.TrimSpace(st.Nama)) != normName {
				return false
			}
			if st.TanggalLahir == nil || st.TanggalLahir.Format("2006-01-02") != dobStr {
				return false
			}
		default:
			return false
		}
	}
	return len(conds) > 0
}

func matchBook(b models.Book, conds []fakeCond) bool {
	if len(conds) == 0 {
		return true
	}
	for _, c := range conds {
		q := strings.ToLower(strings.TrimSpace(c.query))
		switch {
		case q == "school_id = ? and lower(trim(title)) = lower(trim(?)) and node_type = ?":
			if len(c.args) != 3 {
				return false
			}
			sid, _ := c.args[0].(string)
			title, _ := c.args[1].(string)
			nodeType, _ := c.args[2].(string)
			if !bookMatchesSearch(b, sid, nil, nodeType, title) {
				return false
			}
		case q == "school_id = ? and lower(trim(title)) = lower(trim(?)) and node_type = ? and parent_id = ?":
			if len(c.args) != 4 {
				return false
			}
			sid, _ := c.args[0].(string)
			title, _ := c.args[1].(string)
			nodeType, _ := c.args[2].(string)
			parentID, _ := c.args[3].(string)
			if !bookMatchesSearch(b, sid, &parentID, nodeType, title) {
				return false
			}
		case q == "parent_id = ? and node_type = ?":
			if len(c.args) != 2 {
				return false
			}
			parentID, _ := c.args[0].(string)
			nodeType, _ := c.args[1].(string)
			if b.ParentID == nil || *b.ParentID != parentID || b.NodeType != nodeType {
				return false
			}
		case q == "school_id = ? and node_type = ?":
			if len(c.args) != 2 {
				return false
			}
			sid, _ := c.args[0].(string)
			nodeType, _ := c.args[1].(string)
			if b.SchoolID == nil || *b.SchoolID != sid || b.NodeType != nodeType {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func bookMatchesSearch(b models.Book, sid string, parentID *string, nodeType, title string) bool {
	if b.SchoolID == nil || *b.SchoolID != sid {
		return false
	}
	if b.NodeType != nodeType {
		return false
	}
	if !strings.EqualFold(strings.TrimSpace(b.Title), strings.TrimSpace(title)) {
		return false
	}
	if parentID != nil && (b.ParentID == nil || *b.ParentID != *parentID) {
		return false
	}
	return true
}

func buildMultipartFileRequest(t *testing.T, method, url, filename string, fileBytes []byte, extraFields map[string]string) *http.Request {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, err := mw.CreateFormFile("file", filename)
	if err != nil {
		t.Fatalf("create form file: %v", err)
	}
	if _, err := io.Copy(part, bytes.NewReader(fileBytes)); err != nil {
		t.Fatalf("copy file bytes: %v", err)
	}
	for k, v := range extraFields {
		if err := mw.WriteField(k, v); err != nil {
			t.Fatalf("write field %s: %v", k, err)
		}
	}
	if err := mw.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}
	req, err := http.NewRequest(method, url, &body)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	return req
}

func TestExcelImportDapodikXLSXAndIdempotentReimport(t *testing.T) {
	gin.SetMode(gin.TestMode)

	xlsxPath := filepath.Join("..", "..", "..", "docs", "dokumen pendukung", "daftar_pd-TK MUSLIMAT NU 02-2026-11-13 07_49_57.xlsx")
	xlsxBytes, err := os.ReadFile(xlsxPath)
	if err != nil {
		if os.IsNotExist(err) {
			t.Skipf("optional external Dapodik PII fixture not present at %s (omitted from git per UU PDP)", xlsxPath)
		}
		t.Fatalf("failed to read Dapodik XLSX fixture at %s: %v", xlsxPath, err)
	}

	fakeDB := newFakeExcelDB()
	repo := NewExcelExchangeRepository(fakeDB)
	schoolID := "11111111-1111-1111-1111-111111111111"

	// 1. First import (dry_run=false) + admin accidentally sends matching school_id in form
	req1 := buildMultipartFileRequest(
		t,
		http.MethodPost,
		"/api/v1/excel/import/students?dry_run=false",
		filepath.Base(xlsxPath),
		xlsxBytes,
		map[string]string{"school_id": schoolID},
	)
	w1 := httptest.NewRecorder()
	c1, _ := gin.CreateTestContext(w1)
	c1.Request = req1
	c1.Params = gin.Params{{Key: "target", Value: "students"}}
	c1.Set("role", "admin")
	c1.Set("school_id", &schoolID)

	repo.Import(c1)

	if w1.Code != http.StatusOK {
		t.Fatalf("first import expected 200 OK, got %d: %s", w1.Code, w1.Body.String())
	}

	var resp1 struct {
		Data importResult `json:"data"`
	}
	if err := json.Unmarshal(w1.Body.Bytes(), &resp1); err != nil {
		t.Fatalf("unmarshal response 1: %v", err)
	}
	if resp1.Data.Inserted != 53 || resp1.Data.Updated != 0 || resp1.Data.Skipped != 0 {
		t.Fatalf("first import expected inserted=53 updated=0 skipped=0, got inserted=%d updated=%d skipped=%d errors=%v",
			resp1.Data.Inserted, resp1.Data.Updated, resp1.Data.Skipped, resp1.Data.Errors)
	}
	if len(fakeDB.store.students) != 53 {
		t.Fatalf("expected 53 students in store, got %d", len(fakeDB.store.students))
	}
	if len(fakeDB.store.classes) != 4 {
		t.Fatalf("expected 4 auto-created classes (Kelompok A, Kelompok B1, Kelompok B2, Kelompok B3), got %d", len(fakeDB.store.classes))
	}

	// Verify class level mapping and student field mapping + NIK omission
	firstStudent := fakeDB.store.students[0]
	if firstStudent.Nama != "Abil Muwaffaq" || firstStudent.NIS != "2912" || firstStudent.NISN != "3212051668" {
		t.Fatalf("unexpected first student mapping: %+v", firstStudent)
	}
	if firstStudent.TempatLahir != "Kendal" || firstStudent.TanggalLahir == nil || firstStudent.TanggalLahir.Format("2006-01-02") != "2021-08-30" {
		t.Fatalf("unexpected birth info on first student: %+v", firstStudent)
	}
	if firstStudent.NamaAyah != "Mustofa" || firstStudent.PekerjaanAyah != "Nelayan" || firstStudent.NamaIbu != "Maslahah" {
		t.Fatalf("unexpected parents info on first student: %+v", firstStudent)
	}
	if firstStudent.AlamatOrangtuaKabupaten != "Kab. Kendal" || firstStudent.AlamatOrangtuaProvinsi != "Jawa Tengah" {
		t.Fatalf("unexpected kabupaten/provinsi extracted from metadata: kab=%q prov=%q",
			firstStudent.AlamatOrangtuaKabupaten, firstStudent.AlamatOrangtuaProvinsi)
	}
	if firstStudent.AnakKe == nil || *firstStudent.AnakKe != 4 {
		t.Fatalf("expected anak_ke=4 on first student, got %v", firstStudent.AnakKe)
	}
	for _, previewRow := range resp1.Data.Preview {
		if _, hasNIK := previewRow["nik"]; hasNIK {
			t.Fatalf("expected NIK to be excluded from parsed row for child privacy, found in preview: %v", previewRow)
		}
	}

	// 2. Re-import the exact same Dapodik XLSX file -> must be idempotent (inserted=0, updated=53)
	req2 := buildMultipartFileRequest(
		t,
		http.MethodPost,
		"/api/v1/excel/import/students?dry_run=false",
		filepath.Base(xlsxPath),
		xlsxBytes,
		nil,
	)
	w2 := httptest.NewRecorder()
	c2, _ := gin.CreateTestContext(w2)
	c2.Request = req2
	c2.Params = gin.Params{{Key: "target", Value: "students"}}
	c2.Set("role", "admin")
	c2.Set("school_id", &schoolID)

	repo.Import(c2)

	if w2.Code != http.StatusOK {
		t.Fatalf("second import expected 200 OK, got %d: %s", w2.Code, w2.Body.String())
	}

	var resp2 struct {
		Data importResult `json:"data"`
	}
	if err := json.Unmarshal(w2.Body.Bytes(), &resp2); err != nil {
		t.Fatalf("unmarshal response 2: %v", err)
	}
	if resp2.Data.Inserted != 0 || resp2.Data.Updated != 53 {
		t.Fatalf("re-import expected inserted=0 updated=53, got inserted=%d updated=%d skipped=%d errors=%v",
			resp2.Data.Inserted, resp2.Data.Updated, resp2.Data.Skipped, resp2.Data.Errors)
	}
	if len(fakeDB.store.students) != 53 {
		t.Fatalf("expected student count to remain 53 after re-import, got %d", len(fakeDB.store.students))
	}

	// 3. Test in-file deduplication & DB tiered fallback (NISN -> NIS -> LOWER(TRIM(Nama))+TanggalLahir)
	csvContent := strings.Join([]string{
		"nama,nis,nisn,tanggal_lahir,pekerjaan_ayah",
		"Abil Muwaffaq,9999,,2021-08-30,Wiraswasta Baru",
		"Abil Muwaffaq,9999,,2021-08-30,Duplikat Di File",
	}, "\n")
	req3 := buildMultipartFileRequest(
		t,
		http.MethodPost,
		"/api/v1/excel/import/students?dry_run=false",
		"students_dedup.csv",
		[]byte(csvContent),
		nil,
	)
	w3 := httptest.NewRecorder()
	c3, _ := gin.CreateTestContext(w3)
	c3.Request = req3
	c3.Params = gin.Params{{Key: "target", Value: "students"}}
	c3.Set("role", "admin")
	c3.Set("school_id", &schoolID)

	repo.Import(c3)
	if w3.Code != http.StatusOK {
		t.Fatalf("third import expected 200 OK, got %d: %s", w3.Code, w3.Body.String())
	}
	var resp3 struct {
		Data importResult `json:"data"`
	}
	_ = json.Unmarshal(w3.Body.Bytes(), &resp3)
	if resp3.Data.Inserted != 0 || resp3.Data.Updated != 1 || resp3.Data.Skipped != 1 {
		t.Fatalf("expected inserted=0 updated=1 skipped=1 for fallback Name+DOB match and in-file duplicate, got %+v", resp3.Data)
	}
	if fakeDB.store.students[0].PekerjaanAyah != "Wiraswasta Baru" {
		t.Fatalf("expected existing student to be updated via Name+DOB fallback, got pekerjaan_ayah=%q", fakeDB.store.students[0].PekerjaanAyah)
	}
}

func TestExcelExportAndImportRBAC_GuruForbidden(t *testing.T) {
	gin.SetMode(gin.TestMode)

	const apiKey = "test-api-secret-key"
	os.Setenv("API_SECRET_KEY", apiKey)
	auth.JwtKey = []byte("test-secret-key-32-characters-long!!")

	schoolID := "11111111-1111-1111-1111-111111111111"
	guruToken, err := auth.GenerateAccessToken("guru1", "guru", &schoolID)
	if err != nil {
		t.Fatalf("failed to generate guru token: %v", err)
	}

	fakeDB := newFakeExcelDB()
	ctx := context.Background()
	router := NewRouter(zap.NewNop(), fakeDB, &ctx)

	// 1. Guru calls GET /api/v1/excel/export/students -> 403 Forbidden
	reqExport, _ := http.NewRequest(http.MethodGet, "/api/v1/excel/export/students", nil)
	reqExport.Header.Set("X-API-Key", apiKey)
	reqExport.Header.Set("Authorization", "Bearer "+guruToken)
	wExport := httptest.NewRecorder()
	router.ServeHTTP(wExport, reqExport)

	if wExport.Code != http.StatusForbidden {
		t.Fatalf("expected 403 Forbidden for guru on GET /api/v1/excel/export/students, got %d: %s", wExport.Code, wExport.Body.String())
	}

	// 2. Guru calls POST /api/v1/excel/import/students -> 403 Forbidden
	reqImport := buildMultipartFileRequest(
		t,
		http.MethodPost,
		"/api/v1/excel/import/students",
		"students.csv",
		[]byte("nama,nis,nisn\nSiswa Uji,1001,2001\n"),
		nil,
	)
	reqImport.Header.Set("X-API-Key", apiKey)
	reqImport.Header.Set("Authorization", "Bearer "+guruToken)
	wImport := httptest.NewRecorder()
	router.ServeHTTP(wImport, reqImport)

	if wImport.Code != http.StatusForbidden {
		t.Fatalf("expected 403 Forbidden for guru on POST /api/v1/excel/import/students, got %d: %s", wImport.Code, wImport.Body.String())
	}
}

func TestExcelTemplateSubjectsCSVAndRBAC(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const apiKey = "test-api-secret-key"
	os.Setenv("API_SECRET_KEY", apiKey)
	auth.JwtKey = []byte("test-secret-key-32-characters-long!!")

	schoolID := "11111111-1111-1111-1111-111111111111"
	adminToken, err := auth.GenerateAccessToken("admin1", "admin", &schoolID)
	if err != nil {
		t.Fatalf("failed to generate admin token: %v", err)
	}

	fakeDB := newFakeExcelDB()
	ctx := context.Background()
	router := NewRouter(zap.NewNop(), fakeDB, &ctx)

	// Admin gets the subjects template CSV with sample Kurikulum Merdeka PAUD rows.
	req, _ := http.NewRequest(http.MethodGet, "/api/v1/excel/template/subjects", nil)
	req.Header.Set("X-API-Key", apiKey)
	req.Header.Set("Authorization", "Bearer "+adminToken)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 for GET /api/v1/excel/template/subjects, got %d: %s", w.Code, w.Body.String())
	}
	if ct := w.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/csv") {
		t.Fatalf("expected CSV content type, got %q", ct)
	}
	records, err := csv.NewReader(w.Body).ReadAll()
	if err != nil {
		t.Fatalf("failed to parse template CSV: %v", err)
	}
	wantHeader := []string{"Elemen", "Sub Elemen", "Capaian / Tujuan Pembelajaran (TP)", "Semester", "Kategori", "Kode", "Subject Group", "Fase"}
	wantRows := [][]string{
		{"Nilai Agama dan Budi Pekerti", "", "Mengenal dan mempraktikkan ajaran agama", "1", "foundation_element", "NABP-1", "wajib", "A"},
		{"Nilai Agama dan Budi Pekerti", "", "Membiasakan perilaku baik dan berakhlak mulia", "1", "foundation_element", "NABP-2", "wajib", "A"},
		{"Jati Diri", "", "Mengenali emosi diri dan mengekspresikannya secara wajar", "1", "foundation_element", "JD-1", "wajib", "A"},
		{"Dasar Literasi & STEAM", "", "Mengenali bunyi huruf dan simbol angka", "1", "foundation_element", "STEAM-1", "wajib", "A"},
	}
	if len(records) != len(wantRows)+1 {
		t.Fatalf("expected %d template records, got %d: %v", len(wantRows)+1, len(records), records)
	}
	if !reflect.DeepEqual(records[0], wantHeader) {
		t.Fatalf("template header mismatch:\n got: %v\nwant: %v", records[0], wantHeader)
	}
	for i, want := range wantRows {
		if !reflect.DeepEqual(records[i+1], want) {
			t.Fatalf("template row %d mismatch:\n got: %v\nwant: %v", i+1, records[i+1], want)
		}
	}

	// Guru is forbidden from downloading the template.
	guruToken, err := auth.GenerateAccessToken("guru1", "guru", &schoolID)
	if err != nil {
		t.Fatalf("failed to generate guru token: %v", err)
	}
	reqGuru, _ := http.NewRequest(http.MethodGet, "/api/v1/excel/template/subjects", nil)
	reqGuru.Header.Set("X-API-Key", apiKey)
	reqGuru.Header.Set("Authorization", "Bearer "+guruToken)
	wGuru := httptest.NewRecorder()
	router.ServeHTTP(wGuru, reqGuru)
	if wGuru.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for guru on GET /api/v1/excel/template/subjects, got %d: %s", wGuru.Code, wGuru.Body.String())
	}
}

func TestExcelImportSubjectsNestedDryRunAndPersist(t *testing.T) {
	gin.SetMode(gin.TestMode)
	fakeDB := newFakeExcelDB()
	repo := NewExcelExchangeRepository(fakeDB)
	schoolID := "11111111-1111-1111-1111-111111111111"
	otherSchool := "22222222-2222-2222-2222-222222222222"

	nestedCSV := strings.Join([]string{
		"Elemen,Sub Elemen,Capaian / Tujuan Pembelajaran (TP),Semester,Kategori,Kode",
		"Nilai Agama dan Budi Pekerti,,Mengenal dan mempraktikkan ajaran agama,1,foundation_element,NABP-1",
		"Nilai Agama dan Budi Pekerti,,Membiasakan perilaku baik dan berakhlak mulia,1,foundation_element,NABP-2",
		"Jati Diri,,Mengenali emosi diri dan mengekspresikannya secara wajar,1,foundation_element,JD-1",
		"Dasar Literasi & STEAM,,Mengenali bunyi huruf dan simbol angka,1,foundation_element,STEAM-1",
	}, "\n")

	callImport := func(t *testing.T, content, sid string, dryRun bool) importResult {
		t.Helper()
		dryParam := "false"
		if dryRun {
			dryParam = "true"
		}
		req := buildMultipartFileRequest(t, http.MethodPost, "/api/v1/excel/import/subjects?dry_run="+dryParam, "subjects_nested.csv", []byte(content), nil)
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = req
		c.Params = gin.Params{{Key: "target", Value: "subjects"}}
		c.Set("role", "admin")
		sidPtr := sid
		c.Set("school_id", &sidPtr)
		repo.Import(c)
		if w.Code != http.StatusOK {
			t.Fatalf("import expected 200 OK, got %d: %s", w.Code, w.Body.String())
		}
		var resp struct {
			Data importResult `json:"data"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal import response: %v", err)
		}
		return resp.Data
	}

	countBooks := func(sid string) int {
		n := 0
		for _, b := range fakeDB.store.books {
			if b.SchoolID != nil && *b.SchoolID == sid {
				n++
			}
		}
		return n
	}

	// 1. Dry run: validates rows, counts inserts, persists nothing.
	dry := callImport(t, nestedCSV, schoolID, true)
	if dry.Inserted != 4 || dry.Updated != 0 || len(dry.Errors) != 0 {
		t.Fatalf("dry run expected inserted=4 updated=0 no errors, got inserted=%d updated=%d errors=%v",
			dry.Inserted, dry.Updated, dry.Errors)
	}
	if len(fakeDB.store.books) != 0 {
		t.Fatalf("dry run must not persist books, got %d", len(fakeDB.store.books))
	}

	// 2. Persist: creates 3 elements + 4 learning objectives.
	first := callImport(t, nestedCSV, schoolID, false)
	if first.Inserted != 4 || first.Updated != 0 || len(first.Errors) != 0 {
		t.Fatalf("first persist expected inserted=4 updated=0 no errors, got inserted=%d updated=%d errors=%v",
			first.Inserted, first.Updated, first.Errors)
	}
	if len(fakeDB.store.books) != 7 {
		t.Fatalf("expected 7 books after nested import (3 elements + 4 learning objectives), got %d", len(fakeDB.store.books))
	}
	elementCount := 0
	for _, b := range fakeDB.store.books {
		if b.NodeType == "element" {
			elementCount++
		}
	}
	if elementCount != 3 {
		t.Fatalf("expected 3 element nodes, got %d", elementCount)
	}

	// 3. Re-import: finds existing elements + TPs and updates them.
	second := callImport(t, nestedCSV, schoolID, false)
	if second.Inserted != 0 || second.Updated != 4 || len(second.Errors) != 0 {
		t.Fatalf("re-import expected inserted=0 updated=4, got inserted=%d updated=%d errors=%v",
			second.Inserted, second.Updated, second.Errors)
	}
	if len(fakeDB.store.books) != 7 {
		t.Fatalf("expected 7 books to remain after re-import, got %d", len(fakeDB.store.books))
	}

	// 4. Invalid nested rows: missing elemen / missing capaian produce errors and are skipped.
	invalidCSV := strings.Join([]string{
		"Elemen,Sub Elemen,Capaian / Tujuan Pembelajaran (TP),Semester,Kategori,Kode",
		strings.Join([]string{"", "", "", "", "", ""}, ","),
		strings.Join([]string{"Elemen Tanpa Capaian", "", "", "", "", ""}, ","),
	}, "\n")
	invalid := callImport(t, invalidCSV, schoolID, false)
	if invalid.Skipped != 2 {
		t.Fatalf("expected 2 skipped invalid rows, got %+v", invalid)
	}
	if len(invalid.Errors) != 2 {
		t.Fatalf("expected 2 validation errors for invalid nested rows, got %v", invalid.Errors)
	}
	if len(fakeDB.store.books) != 7 {
		t.Fatalf("invalid rows must not create books, got %d", len(fakeDB.store.books))
	}

	// 5. Tenant isolation: another school gets its own copy; S1 books are untouched.
	other := callImport(t, nestedCSV, otherSchool, false)
	if other.Inserted != 4 || other.Updated != 0 {
		t.Fatalf("other school import expected inserted=4 updated=0, got inserted=%d updated=%d errors=%v",
			other.Inserted, other.Updated, other.Errors)
	}
	if countBooks(schoolID) != 7 || countBooks(otherSchool) != 7 {
		t.Fatalf("expected 7 books per school, got s1=%d other=%d", countBooks(schoolID), countBooks(otherSchool))
	}
}

func TestExcelExportSubjectsNested(t *testing.T) {
	gin.SetMode(gin.TestMode)
	fakeDB := newFakeExcelDB()
	repo := NewExcelExchangeRepository(fakeDB)
	schoolID := "11111111-1111-1111-1111-111111111111"
	otherSchool := "22222222-2222-2222-2222-222222222222"

	elID := "aaaaaaaa-0000-0000-0000-000000000001"
	subID := "aaaaaaaa-0000-0000-0000-000000000002"
	tpID := "aaaaaaaa-0000-0000-0000-000000000003"
	jatiDiriID := "aaaaaaaa-0000-0000-0000-000000000004"
	el := models.Book{SchoolID: &schoolID, NodeType: "element", Title: "Nilai Agama dan Budi Pekerti", Category: "foundation_element", Code: "NABP", Phase: "pondasi", ReportVisible: true}
	sub := models.Book{SchoolID: &schoolID, ParentID: &el.ID, NodeType: "sub_element", Title: "Nilai Keagamaan", Category: "foundation_element", Phase: "pondasi", ReportVisible: true}
	tp := models.Book{SchoolID: &schoolID, ParentID: &sub.ID, NodeType: "learning_objective", Title: "Mengenal dan mempraktikkan ajaran agama", Semester: 1, Category: "foundation_element", Code: "NABP-1", Phase: "pondasi", ReportVisible: true}
	jatiDiri := models.Book{SchoolID: &schoolID, NodeType: "element", Title: "Jati Diri", Category: "foundation_element", Phase: "pondasi", ReportVisible: true}
	el.ID, sub.ID, tp.ID, jatiDiri.ID = elID, subID, tpID, jatiDiriID
	fakeDB.store.books = []models.Book{el, sub, tp, jatiDiri}

	exportSubjects := func(sid string) [][]string {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/excel/export/subjects", nil)
		c.Params = gin.Params{{Key: "target", Value: "subjects"}}
		c.Set("role", "admin")
		sidPtr := sid
		c.Set("school_id", &sidPtr)
		repo.Export(c)
		if w.Code != http.StatusOK {
			t.Fatalf("export expected 200 OK, got %d: %s", w.Code, w.Body.String())
		}
		records, err := csv.NewReader(w.Body).ReadAll()
		if err != nil {
			t.Fatalf("failed to parse export CSV: %v", err)
		}
		return records
	}

	records := exportSubjects(schoolID)
	wantHeader := []string{"Elemen", "Sub Elemen", "Capaian / Tujuan Pembelajaran (TP)", "Semester", "Kategori", "Kode"}
	if len(records) != 3 {
		t.Fatalf("expected header + 2 rows, got %d records: %v", len(records), records)
	}
	if !reflect.DeepEqual(records[0], wantHeader) {
		t.Fatalf("export header mismatch:\n got: %v\nwant: %v", records[0], wantHeader)
	}
	if records[1][0] != "Jati Diri" || len(records[1]) != 6 {
		t.Fatalf("expected element without children row with Elemen name only, got %v", records[1])
	}
	wantRow := []string{"Nilai Agama dan Budi Pekerti", "Nilai Keagamaan", "Mengenal dan mempraktikkan ajaran agama", "1", "foundation_element", "NABP-1"}
	if !reflect.DeepEqual(records[2], wantRow) {
		t.Fatalf("export row mismatch:\n got: %v\nwant: %v", records[2], wantRow)
	}

	// Tenant isolation: another school sees only the header.
	otherRecords := exportSubjects(otherSchool)
	if len(otherRecords) != 1 || !reflect.DeepEqual(otherRecords[0], wantHeader) {
		t.Fatalf("expected header-only export for other school, got %v", otherRecords)
	}
}

func TestExcelBOMHeaderStripping(t *testing.T) {
	// Excel's "CSV UTF-8" export prepends a BOM to the first header cell.
	bomCSV := "\ufeffElemen,Sub Elemen,Capaian / Tujuan Pembelajaran (TP),Semester,Kategori,Kode\n" +
		"Jati Diri,,Mengenali emosi diri,1,foundation_element,JD-1\n"
	rows, err := parseCSVBytes([]byte(bomCSV))
	if err != nil {
		t.Fatalf("parse BOM CSV: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("expected 1 row, got %d: %v", len(rows), rows)
	}
	if _, ok := rows[0]["elemen"]; !ok {
		t.Fatalf("BOM-prefixed header was not normalized to 'elemen': %v", rows[0])
	}
	if !hasNestedSubjectsColumns(rows) {
		t.Fatalf("BOM-prefixed nested headers must still be detected: %v", rows[0])
	}
	if got := normalizeSubjectKey("\ufeffCapaian / Tujuan Pembelajaran (TP)"); got != "capaian/tujuanpembelajaran(tp)" {
		t.Fatalf("normalizeSubjectKey did not strip BOM: got %q", got)
	}

	// XLSX shared strings can carry a BOM into the first header cell too.
	xlsxRows := parseGenericXLSXSheet(map[int]map[string]string{
		1: {"A": "\ufeffnama", "B": "nisn"},
		2: {"A": "Budi", "B": "1234567890"},
	}, 2)
	if len(xlsxRows) != 1 || xlsxRows[0]["nama"] != "Budi" {
		t.Fatalf("BOM-prefixed XLSX header was not normalized: %v", xlsxRows)
	}
}
