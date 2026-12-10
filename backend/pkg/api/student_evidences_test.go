package api

import (
	"bytes"
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/models"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// minimal 1x1 PNG bytes (valid magic header detected as image/png by http.DetectContentType)
var testPNGBytes = []byte{
	0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A,
	0x00, 0x00, 0x00, 0x0D, 0x49, 0x48, 0x44, 0x52,
	0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
	0x08, 0x06, 0x00, 0x00, 0x00, 0x1F, 0x15, 0xC4,
	0x89, 0x00, 0x00, 0x00, 0x0A, 0x49, 0x44, 0x41,
	0x54, 0x78, 0x9C, 0x63, 0x00, 0x01, 0x00, 0x00,
	0x05, 0x00, 0x01, 0x0D, 0x0A, 0x2D, 0xB4, 0x00,
	0x00, 0x00, 0x00, 0x49, 0x45, 0x4E, 0x44, 0xAE,
	0x42, 0x60, 0x82,
}

type memStorageDriver struct {
	mu      sync.Mutex
	objects map[string][]byte
	puts    []string
	deletes []string
}

func newMemStorageDriver() *memStorageDriver {
	return &memStorageDriver{objects: make(map[string][]byte)}
}

func (m *memStorageDriver) Put(ctx context.Context, key string, body io.Reader, _ int64, _ string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	data, err := io.ReadAll(body)
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.objects[key] = data
	m.puts = append(m.puts, key)
	return nil
}

func (m *memStorageDriver) Open(ctx context.Context, key string) (io.ReadCloser, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	data, ok := m.objects[key]
	if !ok {
		return nil, fmt.Errorf("not found: %s", key)
	}
	return io.NopCloser(bytes.NewReader(data)), nil
}

func (m *memStorageDriver) Delete(_ context.Context, key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.objects, key)
	m.deletes = append(m.deletes, key)
	return nil
}

func (m *memStorageDriver) PresignedGetURL(_ context.Context, _ string, _ time.Duration) (string, error) {
	return "", fmt.Errorf("not supported")
}

type evidenceStore struct {
	students    []models.Student
	books       []models.Book
	enrollments []models.StudentEnrollment
	reportCards []models.ReportCard
	evidences   []models.StudentEvidence
	auditLogs   []models.AuditLog

	contextsSeen        []context.Context
	createErr           error
	deleteErr           error
	auditErr            error
	failOnCanceledCtx   bool
}

func (s *evidenceStore) clone() *evidenceStore {
	return &evidenceStore{
		students:          append([]models.Student(nil), s.students...),
		books:             append([]models.Book(nil), s.books...),
		enrollments:       append([]models.StudentEnrollment(nil), s.enrollments...),
		reportCards:       append([]models.ReportCard(nil), s.reportCards...),
		evidences:         append([]models.StudentEvidence(nil), s.evidences...),
		auditLogs:         append([]models.AuditLog(nil), s.auditLogs...),
		contextsSeen:      append([]context.Context(nil), s.contextsSeen...),
		createErr:         s.createErr,
		deleteErr:         s.deleteErr,
		auditErr:          s.auditErr,
		failOnCanceledCtx: s.failOnCanceledCtx,
	}
}

type fakeEvidenceDB struct {
	store  *evidenceStore
	ctx    context.Context
	wheres []fakeWhereClause
	err    error
}

func newFakeEvidenceDB(store *evidenceStore) *fakeEvidenceDB {
	return &fakeEvidenceDB{store: store}
}

func (f *fakeEvidenceDB) WithContext(ctx context.Context) database.Database {
	f.store.contextsSeen = append(f.store.contextsSeen, ctx)
	return &fakeEvidenceDB{store: f.store, ctx: ctx, wheres: f.wheres, err: f.err}
}

func (f *fakeEvidenceDB) ctxErr() error {
	if f.store.failOnCanceledCtx && f.ctx != nil {
		return f.ctx.Err()
	}
	return nil
}

func (f *fakeEvidenceDB) Offset(int) *gorm.DB { return &gorm.DB{} }
func (f *fakeEvidenceDB) Limit(int) *gorm.DB  { return &gorm.DB{} }
func (f *fakeEvidenceDB) Model(interface{}) *gorm.DB {
	return &gorm.DB{}
}
func (f *fakeEvidenceDB) Updates(interface{}) *gorm.DB { return &gorm.DB{} }
func (f *fakeEvidenceDB) Order(interface{}) *gorm.DB   { return &gorm.DB{} }
func (f *fakeEvidenceDB) Preload(string, ...interface{}) database.Database {
	return f
}
func (f *fakeEvidenceDB) Error() error { return f.err }

func (f *fakeEvidenceDB) Where(query interface{}, args ...interface{}) database.Database {
	q, _ := query.(string)
	next := make([]fakeWhereClause, len(f.wheres), len(f.wheres)+1)
	copy(next, f.wheres)
	next = append(next, fakeWhereClause{query: q, args: args})
	return &fakeEvidenceDB{store: f.store, ctx: f.ctx, wheres: next}
}

func (f *fakeEvidenceDB) First(dest interface{}, _ ...interface{}) database.Database {
	if err := f.ctxErr(); err != nil {
		return &fakeEvidenceDB{store: f.store, ctx: f.ctx, err: err}
	}
	switch out := dest.(type) {
	case *models.ReportCard:
		for _, rc := range f.store.reportCards {
			if matchReportCardWheres(rc, f.wheres) {
				*out = rc
				return &fakeEvidenceDB{store: f.store, ctx: f.ctx}
			}
		}
		return &fakeEvidenceDB{store: f.store, ctx: f.ctx, err: gorm.ErrRecordNotFound}
	case *models.Student:
		for _, st := range f.store.students {
			if matchStudentWheres(st, f.wheres) {
				*out = st
				return &fakeEvidenceDB{store: f.store, ctx: f.ctx}
			}
		}
		return &fakeEvidenceDB{store: f.store, ctx: f.ctx, err: gorm.ErrRecordNotFound}
	case *models.Book:
		for _, b := range f.store.books {
			if matchBookWheres(b, f.wheres) {
				*out = b
				return &fakeEvidenceDB{store: f.store, ctx: f.ctx}
			}
		}
		return &fakeEvidenceDB{store: f.store, ctx: f.ctx, err: gorm.ErrRecordNotFound}
	case *models.StudentEnrollment:
		for _, en := range f.store.enrollments {
			if matchEnrollmentWheres(en, f.wheres) {
				*out = en
				return &fakeEvidenceDB{store: f.store, ctx: f.ctx}
			}
		}
		return &fakeEvidenceDB{store: f.store, ctx: f.ctx, err: gorm.ErrRecordNotFound}
	case *models.StudentEvidence:
		for _, ev := range f.store.evidences {
			if matchEvidenceWheres(ev, f.wheres) {
				*out = ev
				return &fakeEvidenceDB{store: f.store, ctx: f.ctx}
			}
		}
		return &fakeEvidenceDB{store: f.store, ctx: f.ctx, err: gorm.ErrRecordNotFound}
	default:
		return &fakeEvidenceDB{store: f.store, ctx: f.ctx, err: gorm.ErrRecordNotFound}
	}
}

func (f *fakeEvidenceDB) Find(dest interface{}, _ ...interface{}) *gorm.DB {
	if err := f.ctxErr(); err != nil {
		return &gorm.DB{Error: err}
	}
	if out, ok := dest.(*[]models.StudentEvidence); ok {
		var matched []models.StudentEvidence
		for _, ev := range f.store.evidences {
			if matchEvidenceWheres(ev, f.wheres) {
				matched = append(matched, ev)
			}
		}
		*out = matched
		return &gorm.DB{}
	}
	return &gorm.DB{}
}

func (f *fakeEvidenceDB) Create(value interface{}) *gorm.DB {
	if err := f.ctxErr(); err != nil {
		return &gorm.DB{Error: err}
	}
	switch v := value.(type) {
	case *models.StudentEvidence:
		if f.store.createErr != nil {
			return &gorm.DB{Error: f.store.createErr}
		}
		for _, ev := range f.store.evidences {
			sameSchool := ev.SchoolID != nil && v.SchoolID != nil && *ev.SchoolID == *v.SchoolID
			if sameSchool && ev.StudentID == v.StudentID && ev.BookID == v.BookID && ev.AcademicYear == v.AcademicYear && ev.Semester == v.Semester && ev.DisplayOrder == v.DisplayOrder {
				return &gorm.DB{Error: fmt.Errorf(`ERROR: duplicate key value violates unique constraint "uq_student_evidence_slot" (SQLSTATE 23505)`)}
			}
		}
		if v.ID == "" {
			v.ID = uuid.NewString()
		}
		f.store.evidences = append(f.store.evidences, *v)
		return &gorm.DB{}
	case *models.AuditLog:
		if f.store.auditErr != nil {
			return &gorm.DB{Error: f.store.auditErr}
		}
		if v.ID == "" {
			v.ID = uuid.NewString()
		}
		f.store.auditLogs = append(f.store.auditLogs, *v)
		return &gorm.DB{}
	default:
		return &gorm.DB{}
	}
}

func (f *fakeEvidenceDB) Delete(value interface{}, _ ...interface{}) *gorm.DB {
	if err := f.ctxErr(); err != nil {
		return &gorm.DB{Error: err}
	}
	if f.store.deleteErr != nil {
		return &gorm.DB{Error: f.store.deleteErr}
	}
	if ev, ok := value.(*models.StudentEvidence); ok {
		kept := make([]models.StudentEvidence, 0, len(f.store.evidences))
		for _, item := range f.store.evidences {
			if item.ID != ev.ID {
				kept = append(kept, item)
			}
		}
		f.store.evidences = kept
	}
	return &gorm.DB{}
}

func (f *fakeEvidenceDB) Transaction(fn func(database.Database) error) error {
	if err := f.ctxErr(); err != nil {
		return err
	}
	txStore := f.store.clone()
	txDB := &fakeEvidenceDB{store: txStore, ctx: f.ctx}
	if err := fn(txDB); err != nil {
		return err
	}
	*f.store = *txStore
	return nil
}

func matchReportCardWheres(rc models.ReportCard, wheres []fakeWhereClause) bool {
	for _, w := range wheres {
		if w.query == "school_id = ? AND student_id = ? AND academic_year = ? AND semester = ? AND status = ?" && len(w.args) == 5 {
			sid := rc.SchoolID != nil && *rc.SchoolID == fmt.Sprint(w.args[0])
			if !sid || rc.StudentID != fmt.Sprint(w.args[1]) || rc.AcademicYear != fmt.Sprint(w.args[2]) || rc.Semester != w.args[3].(int) || string(rc.Status) != fmt.Sprint(w.args[4]) {
				return false
			}
		}
	}
	return true
}

func matchStudentWheres(st models.Student, wheres []fakeWhereClause) bool {
	for _, w := range wheres {
		if w.query == "id = ? AND school_id = ?" && len(w.args) == 2 {
			if st.ID != fmt.Sprint(w.args[0]) || st.SchoolID == nil || *st.SchoolID != fmt.Sprint(w.args[1]) {
				return false
			}
		}
	}
	return true
}

func matchBookWheres(b models.Book, wheres []fakeWhereClause) bool {
	for _, w := range wheres {
		switch w.query {
		case "id = ?":
			if b.ID != fmt.Sprint(w.args[0]) {
				return false
			}
		case "school_id = ?":
			if b.SchoolID == nil || *b.SchoolID != fmt.Sprint(w.args[0]) {
				return false
			}
		}
	}
	return true
}

func matchEnrollmentWheres(en models.StudentEnrollment, wheres []fakeWhereClause) bool {
	for _, w := range wheres {
		switch w.query {
		case "school_id = ?":
			if en.SchoolID == nil || *en.SchoolID != fmt.Sprint(w.args[0]) {
				return false
			}
		case "student_id = ? AND academic_year = ? AND semester = ?":
			if en.StudentID != fmt.Sprint(w.args[0]) || en.AcademicYear != fmt.Sprint(w.args[1]) || en.Semester != w.args[2].(int) {
				return false
			}
		case "id = ? AND student_id = ? AND academic_year = ? AND semester = ?":
			if en.ID != fmt.Sprint(w.args[0]) || en.StudentID != fmt.Sprint(w.args[1]) || en.AcademicYear != fmt.Sprint(w.args[2]) || en.Semester != w.args[3].(int) {
				return false
			}
		}
	}
	return true
}

func matchEvidenceWheres(ev models.StudentEvidence, wheres []fakeWhereClause) bool {
	for _, w := range wheres {
		switch w.query {
		case "school_id = ?":
			if ev.SchoolID == nil || *ev.SchoolID != fmt.Sprint(w.args[0]) {
				return false
			}
		case "id = ?":
			if ev.ID != fmt.Sprint(w.args[0]) {
				return false
			}
		case "school_id = ? AND student_id = ? AND book_id = ? AND academic_year = ? AND semester = ?":
			if ev.SchoolID == nil || *ev.SchoolID != fmt.Sprint(w.args[0]) ||
				ev.StudentID != fmt.Sprint(w.args[1]) ||
				ev.BookID != fmt.Sprint(w.args[2]) ||
				ev.AcademicYear != fmt.Sprint(w.args[3]) ||
				ev.Semester != w.args[4].(int) {
				return false
			}
		}
	}
	return true
}

func buildMultipartUploadRequest(t *testing.T, fields map[string]string, fileName string, fileBytes []byte) *http.Request {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for k, v := range fields {
		assert.NoError(t, mw.WriteField(k, v))
	}
	if fileName != "" {
		fw, err := mw.CreateFormFile("file", fileName)
		assert.NoError(t, err)
		_, err = fw.Write(fileBytes)
		assert.NoError(t, err)
	}
	assert.NoError(t, mw.Close())

	req := httptest.NewRequest(http.MethodPost, "/api/v1/student-evidences", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	return req
}

func newSeededEvidenceStore() (*evidenceStore, string, string, string, string) {
	schoolID := "11111111-1111-1111-1111-111111111111"
	studentID := "22222222-2222-2222-2222-222222222222"
	bookID := "33333333-3333-3333-3333-333333333333"
	enrollmentID := "44444444-4444-4444-4444-444444444444"

	store := &evidenceStore{
		students: []models.Student{
			{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: studentID}, SchoolID: &schoolID, Nama: "Ananda Rahasia PII"},
		},
		books: []models.Book{
			{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: bookID}, SchoolID: &schoolID, Title: "Nilai Agama"},
		},
		enrollments: []models.StudentEnrollment{
			{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: enrollmentID}, SchoolID: &schoolID, StudentID: studentID, AcademicYear: "2026/2027", Semester: 1},
		},
	}
	return store, schoolID, studentID, bookID, enrollmentID
}

func TestStudentEvidence_Upload_SuccessAndNonPIIAuditLog(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store, schoolID, studentID, bookID, _ := newSeededEvidenceStore()
	storageDrv := newMemStorageDriver()
	repo := &studentEvidenceRepository{DB: newFakeEvidenceDB(store), Storage: storageDrv}

	req := buildMultipartUploadRequest(t, map[string]string{
		"student_id":    studentID,
		"book_id":       bookID,
		"academic_year": "2026/2027",
		"semester":      "1",
		"caption":       "Ananda Rahasia PII membaca doa",
	}, "Ananda_Rahasia_PII.png", testPNGBytes)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = req
	c.Set("role", "admin")
	c.Set("school_id", &schoolID)
	c.Set("username", "ibu.guru")

	repo.Upload(c)

	assert.Equal(t, http.StatusCreated, w.Code)
	assert.Len(t, store.evidences, 1)
	assert.Len(t, storageDrv.objects, 1)
	assert.Len(t, store.auditLogs, 1)
	if len(store.evidences) != 1 || len(store.auditLogs) != 1 {
		t.FailNow()
	}

	ev := store.evidences[0]
	assert.Equal(t, "/api/v1/student-evidences/"+ev.ID+"/file", ev.FileURL)
	assert.Equal(t, "image/png", ev.MimeType)
	assert.Equal(t, int64(len(testPNGBytes)), ev.FileSize)

	audit := store.auditLogs[0]
	assert.Equal(t, "student_evidence_uploaded", audit.Action)
	assert.Equal(t, "student_evidence", audit.EntityType)
	assert.Equal(t, ev.ID, audit.EntityID)
	assert.Equal(t, "ibu.guru", audit.Actor)
	if assert.NotNil(t, audit.StudentID) {
		assert.Equal(t, studentID, *audit.StudentID)
	}
	assert.Equal(t, 1, audit.Semester)
	assert.Equal(t, "2026/2027", audit.AcademicYear)

	// Verify audit JSON contains metadata IDs/mime/size and ZERO student name / PII / raw filename / caption
	assert.NotContains(t, audit.AfterJSON, "Ananda Rahasia PII")
	assert.NotContains(t, audit.AfterJSON, "Ananda_Rahasia_PII")
	assert.NotContains(t, audit.AfterJSON, "membaca doa")
	var payload map[string]interface{}
	assert.NoError(t, json.Unmarshal([]byte(audit.AfterJSON), &payload))
	assert.Equal(t, ev.ID, payload["id"])
	assert.Equal(t, studentID, payload["student_id"])
	assert.Equal(t, bookID, payload["book_id"])
	assert.Equal(t, "image/png", payload["mime_type"])
	assert.Equal(t, float64(len(testPNGBytes)), payload["file_size"])
	assert.Equal(t, "2026/2027", payload["academic_year"])
	assert.Equal(t, float64(1), payload["semester"])

	// requestDB must have bound the request context
	assert.NotEmpty(t, store.contextsSeen)
	assert.Equal(t, req.Context(), store.contextsSeen[0])
}

func TestStudentEvidence_Upload_StatusCodes_413_415_423_409(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("413_file_exceeds_5MB", func(t *testing.T) {
		store, schoolID, studentID, bookID, _ := newSeededEvidenceStore()
		storageDrv := newMemStorageDriver()
		repo := &studentEvidenceRepository{DB: newFakeEvidenceDB(store), Storage: storageDrv}

		oversize := make([]byte, maxEvidenceFileSize+10)
		copy(oversize, testPNGBytes)
		req := buildMultipartUploadRequest(t, map[string]string{
			"student_id":    studentID,
			"book_id":       bookID,
			"academic_year": "2026/2027",
			"semester":      "1",
		}, "big.png", oversize)

		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = req
		c.Set("role", "admin")
		c.Set("school_id", &schoolID)

		repo.Upload(c)
		assert.Equal(t, http.StatusRequestEntityTooLarge, w.Code)
		assert.Empty(t, store.evidences)
		assert.Empty(t, storageDrv.objects)
		assert.Empty(t, store.auditLogs)
	})

	t.Run("415_unsupported_media_type", func(t *testing.T) {
		store, schoolID, studentID, bookID, _ := newSeededEvidenceStore()
		storageDrv := newMemStorageDriver()
		repo := &studentEvidenceRepository{DB: newFakeEvidenceDB(store), Storage: storageDrv}

		req := buildMultipartUploadRequest(t, map[string]string{
			"student_id":    studentID,
			"book_id":       bookID,
			"academic_year": "2026/2027",
			"semester":      "1",
		}, "notes.txt", []byte("plain text file, not an image"))

		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = req
		c.Set("role", "admin")
		c.Set("school_id", &schoolID)

		repo.Upload(c)
		assert.Equal(t, http.StatusUnsupportedMediaType, w.Code)
		assert.Empty(t, store.evidences)
		assert.Empty(t, storageDrv.objects)
		assert.Empty(t, store.auditLogs)
	})

	t.Run("423_locked_when_report_card_finalized", func(t *testing.T) {
		store, schoolID, studentID, bookID, _ := newSeededEvidenceStore()
		store.reportCards = []models.ReportCard{{
			SchoolID:     &schoolID,
			StudentID:    studentID,
			AcademicYear: "2026/2027",
			Semester:     1,
			Status:       models.ReportCardFinalized,
		}}
		storageDrv := newMemStorageDriver()
		repo := &studentEvidenceRepository{DB: newFakeEvidenceDB(store), Storage: storageDrv}

		req := buildMultipartUploadRequest(t, map[string]string{
			"student_id":    studentID,
			"book_id":       bookID,
			"academic_year": "2026/2027",
			"semester":      "1",
		}, "photo.png", testPNGBytes)

		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = req
		c.Set("role", "admin")
		c.Set("school_id", &schoolID)

		repo.Upload(c)
		assert.Equal(t, http.StatusLocked, w.Code)
		assert.Empty(t, store.evidences)
		assert.Empty(t, storageDrv.objects)
		assert.Empty(t, store.auditLogs)
	})

	t.Run("409_conflict_on_uq_student_evidence_slot_concurrent_insert", func(t *testing.T) {
		store, schoolID, studentID, bookID, _ := newSeededEvidenceStore()
		store.createErr = errors.New(`ERROR: duplicate key value violates unique constraint "uq_student_evidence_slot" (SQLSTATE 23505)`)
		storageDrv := newMemStorageDriver()
		repo := &studentEvidenceRepository{DB: newFakeEvidenceDB(store), Storage: storageDrv}

		req := buildMultipartUploadRequest(t, map[string]string{
			"student_id":    studentID,
			"book_id":       bookID,
			"academic_year": "2026/2027",
			"semester":      "1",
		}, "photo.png", testPNGBytes)

		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = req
		c.Set("role", "admin")
		c.Set("school_id", &schoolID)

		repo.Upload(c)
		assert.Equal(t, http.StatusConflict, w.Code)
		var resp map[string]interface{}
		assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.NotEmpty(t, resp["error"])
		// Storage upload must be cleaned up and zero audit logs committed
		assert.Empty(t, storageDrv.objects)
		assert.Len(t, storageDrv.deletes, 1)
		assert.Empty(t, store.evidences)
		assert.Empty(t, store.auditLogs)
	})

	t.Run("409_conflict_when_3_photos_already_uploaded", func(t *testing.T) {
		store, schoolID, studentID, bookID, _ := newSeededEvidenceStore()
		for i := 1; i <= 3; i++ {
			store.evidences = append(store.evidences, models.StudentEvidence{
				UUIDPrimaryKey: models.UUIDPrimaryKey{ID: uuid.NewString()},
				SchoolID:       &schoolID,
				StudentID:      studentID,
				BookID:         bookID,
				AcademicYear:   "2026/2027",
				Semester:       1,
				DisplayOrder:   i,
			})
		}
		storageDrv := newMemStorageDriver()
		repo := &studentEvidenceRepository{DB: newFakeEvidenceDB(store), Storage: storageDrv}

		req := buildMultipartUploadRequest(t, map[string]string{
			"student_id":    studentID,
			"book_id":       bookID,
			"academic_year": "2026/2027",
			"semester":      "1",
		}, "photo.png", testPNGBytes)

		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = req
		c.Set("role", "admin")
		c.Set("school_id", &schoolID)

		repo.Upload(c)
		assert.Equal(t, http.StatusConflict, w.Code)
		assert.Empty(t, storageDrv.objects)
		assert.Empty(t, store.auditLogs)
	})
}

func TestStudentEvidence_Delete_AuditLogAndLock(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("delete_success_writes_non_pii_audit_and_preserves_storage", func(t *testing.T) {
		store, schoolID, studentID, bookID, enrollmentID := newSeededEvidenceStore()
		evID := "55555555-5555-5555-5555-555555555555"
		key := "evidence/" + schoolID + "/" + studentID + "/pic.png"
		store.evidences = []models.StudentEvidence{{
			UUIDPrimaryKey: models.UUIDPrimaryKey{ID: evID},
			SchoolID:       &schoolID,
			EnrollmentID:   &enrollmentID,
			StudentID:      studentID,
			BookID:         bookID,
			AcademicYear:   "2026/2027",
			Semester:       1,
			FilePath:       key,
			OriginalName:   "Ananda_Rahasia_PII.png",
			MimeType:       "image/png",
			FileSize:       int64(len(testPNGBytes)),
			Caption:        "Ananda Rahasia PII caption",
			DisplayOrder:   1,
		}}
		storageDrv := newMemStorageDriver()
		storageDrv.objects[key] = testPNGBytes
		repo := &studentEvidenceRepository{DB: newFakeEvidenceDB(store), Storage: storageDrv}

		req := httptest.NewRequest(http.MethodDelete, "/api/v1/student-evidences/"+evID, nil)
		w := httptest.NewRecorder()
		router := gin.New()
		router.DELETE("/api/v1/student-evidences/:id", func(c *gin.Context) {
			c.Set("role", "admin")
			c.Set("school_id", &schoolID)
			c.Set("username", "ibu.guru")
			repo.Delete(c)
		})
		router.ServeHTTP(w, req)

		assert.Equal(t, http.StatusNoContent, w.Code)
		assert.Empty(t, store.evidences)
		assert.Contains(t, storageDrv.objects, key, "soft delete must preserve physical file on storage")
		assert.Empty(t, storageDrv.deletes, "soft delete must not invoke storage Delete")
		assert.Len(t, store.auditLogs, 1)
		if len(store.auditLogs) != 1 {
			t.FailNow()
		}

		audit := store.auditLogs[0]
		assert.Equal(t, "student_evidence_deleted", audit.Action)
		assert.Equal(t, "student_evidence", audit.EntityType)
		assert.Equal(t, evID, audit.EntityID)
		assert.NotContains(t, audit.BeforeJSON, "Ananda Rahasia PII")
		assert.NotContains(t, audit.BeforeJSON, "Ananda_Rahasia_PII")

		var before map[string]interface{}
		assert.NoError(t, json.Unmarshal([]byte(audit.BeforeJSON), &before))
		assert.Equal(t, evID, before["id"])
		assert.Equal(t, studentID, before["student_id"])
		assert.Equal(t, bookID, before["book_id"])
		assert.Equal(t, "image/png", before["mime_type"])
		assert.Equal(t, float64(len(testPNGBytes)), before["file_size"])
		assert.NotEmpty(t, store.contextsSeen)
		assert.Equal(t, req.Context(), store.contextsSeen[0])
	})

	t.Run("delete_failure_preserves_storage_and_audit", func(t *testing.T) {
		store, schoolID, studentID, bookID, _ := newSeededEvidenceStore()
		store.deleteErr = errors.New("db failure")
		evID := "55555555-5555-5555-5555-555555555555"
		key := "evidence/" + schoolID + "/" + studentID + "/pic.png"
		store.evidences = []models.StudentEvidence{{
			UUIDPrimaryKey: models.UUIDPrimaryKey{ID: evID},
			SchoolID:       &schoolID,
			StudentID:      studentID,
			BookID:         bookID,
			AcademicYear:   "2026/2027",
			Semester:       1,
			FilePath:       key,
		}}
		storageDrv := newMemStorageDriver()
		storageDrv.objects[key] = testPNGBytes
		repo := &studentEvidenceRepository{DB: newFakeEvidenceDB(store), Storage: storageDrv}

		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodDelete, "/api/v1/student-evidences/"+evID, nil)
		c.Params = gin.Params{{Key: "id", Value: evID}}
		c.Set("role", "admin")
		c.Set("school_id", &schoolID)

		repo.Delete(c)

		assert.Equal(t, http.StatusInternalServerError, w.Code)
		assert.Len(t, store.evidences, 1)
		assert.Contains(t, storageDrv.objects, key)
		assert.Empty(t, store.auditLogs)
	})
}

func TestStudentEvidence_RequestDB_ContextCancellation_File_Update_Delete_Upload(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("cancelled_context_aborts_upload_file_delete", func(t *testing.T) {
		store, schoolID, studentID, bookID, _ := newSeededEvidenceStore()
		store.failOnCanceledCtx = true
		evID := "66666666-6666-6666-6666-666666666666"
		key := "evidence/" + schoolID + "/" + studentID + "/pic.png"
		store.evidences = []models.StudentEvidence{{
			UUIDPrimaryKey: models.UUIDPrimaryKey{ID: evID},
			SchoolID:       &schoolID,
			StudentID:      studentID,
			BookID:         bookID,
			AcademicYear:   "2026/2027",
			Semester:       1,
			FilePath:       key,
			MimeType:       "image/png",
			FileSize:       int64(len(testPNGBytes)),
		}}
		storageDrv := newMemStorageDriver()
		storageDrv.objects[key] = testPNGBytes
		repo := &studentEvidenceRepository{DB: newFakeEvidenceDB(store), Storage: storageDrv}

		cancelledCtx, cancel := context.WithCancel(context.Background())
		cancel()

		// File
		wFile := httptest.NewRecorder()
		cFile, _ := gin.CreateTestContext(wFile)
		cFile.Request = httptest.NewRequest(http.MethodGet, "/api/v1/student-evidences/"+evID+"/file", nil).WithContext(cancelledCtx)
		cFile.Params = gin.Params{{Key: "id", Value: evID}}
		cFile.Set("role", "admin")
		cFile.Set("school_id", &schoolID)
		repo.File(cFile)
		assert.Equal(t, http.StatusNotFound, wFile.Code)

		// Delete
		wDel := httptest.NewRecorder()
		cDel, _ := gin.CreateTestContext(wDel)
		cDel.Request = httptest.NewRequest(http.MethodDelete, "/api/v1/student-evidences/"+evID, nil).WithContext(cancelledCtx)
		cDel.Params = gin.Params{{Key: "id", Value: evID}}
		cDel.Set("role", "admin")
		cDel.Set("school_id", &schoolID)
		repo.Delete(cDel)
		assert.Equal(t, http.StatusNotFound, wDel.Code)
		assert.Contains(t, storageDrv.objects, key)

		// Upload (fails at student lookup under cancelled ctx, never touches storage)
		reqUpload := buildMultipartUploadRequest(t, map[string]string{
			"student_id":    studentID,
			"book_id":       bookID,
			"academic_year": "2026/2027",
			"semester":      "1",
		}, "photo.png", testPNGBytes).WithContext(cancelledCtx)
		wUp := httptest.NewRecorder()
		cUp, _ := gin.CreateTestContext(wUp)
		cUp.Request = reqUpload
		cUp.Set("role", "admin")
		cUp.Set("school_id", &schoolID)
		repo.Upload(cUp)
		assert.Equal(t, http.StatusBadRequest, wUp.Code)
		assert.Empty(t, storageDrv.puts)
	})

	t.Run("update_uses_requestDB_context_and_maps_slot_conflict_to_409", func(t *testing.T) {
		schoolID := "11111111-1111-1111-1111-111111111111"
		studentID := "22222222-2222-2222-2222-222222222222"
		bookID := "33333333-3333-3333-3333-333333333333"
		evID := "77777777-7777-7777-7777-777777777777"

		type ctxTagKey struct{}
		updateErr := error(nil)
		var capturedTag interface{}
		queryCalls := 0

		drv := &evidenceExecDriver{
			queryFn: func(ctx context.Context, query string, _ []interface{}) ([]string, [][]driver.Value, error) {
				queryCalls++
				capturedTag = ctx.Value(ctxTagKey{})
				if err := ctx.Err(); err != nil {
					return nil, nil, err
				}
				switch {
				case strings.Contains(query, `FROM "student_evidences"`):
					return []string{"id", "school_id", "student_id", "book_id", "academic_year", "semester", "display_order"}, [][]driver.Value{
						{evID, schoolID, studentID, bookID, "2026/2027", int64(1), int64(1)},
					}, nil
				case strings.Contains(query, `FROM "report_cards"`):
					return []string{"id"}, nil, nil
				default:
					return []string{}, nil, nil
				}
			},
			execFn: func(ctx context.Context, _ string, _ []interface{}) (driver.Result, error) {
				capturedTag = ctx.Value(ctxTagKey{})
				if err := ctx.Err(); err != nil {
					return nil, err
				}
				if updateErr != nil {
					return nil, updateErr
				}
				return driver.RowsAffected(1), nil
			},
		}

		sqlDB := sql.OpenDB(drv)
		t.Cleanup(func() { _ = sqlDB.Close() })
		gdb, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB, PreferSimpleProtocol: true}), &gorm.Config{
			DisableAutomaticPing:   true,
			SkipDefaultTransaction: true,
		})
		if !assert.NoError(t, err) {
			t.FailNow()
		}

		repo := &studentEvidenceRepository{DB: &database.GormDatabase{DB: gdb}, Storage: newMemStorageDriver()}

		// 1. Unique constraint violation returns 409 Conflict and propagates request context
		updateErr = errors.New(`ERROR: duplicate key value violates unique constraint "uq_student_evidence_slot" (SQLSTATE 23505)`)
		body := `{"caption":"updated","display_order":2}`
		taggedCtx := context.WithValue(context.Background(), ctxTagKey{}, "req-trace-123")
		wConflict := httptest.NewRecorder()
		cConflict, _ := gin.CreateTestContext(wConflict)
		cConflict.Request = httptest.NewRequest(http.MethodPut, "/api/v1/student-evidences/"+evID, strings.NewReader(body)).WithContext(taggedCtx)
		cConflict.Request.Header.Set("Content-Type", "application/json")
		cConflict.Params = gin.Params{{Key: "id", Value: evID}}
		cConflict.Set("role", "admin")
		cConflict.Set("school_id", &schoolID)

		repo.Update(cConflict)
		assert.Equal(t, http.StatusConflict, wConflict.Code)
		assert.Equal(t, "req-trace-123", capturedTag)

		// 2. Cancelled context aborts via database/sql before driver execution
		queryCallsBeforeCancel := queryCalls
		cancelledCtx, cancel := context.WithCancel(context.Background())
		cancel()
		wCancel := httptest.NewRecorder()
		cCancel, _ := gin.CreateTestContext(wCancel)
		cCancel.Request = httptest.NewRequest(http.MethodPut, "/api/v1/student-evidences/"+evID, strings.NewReader(body)).WithContext(cancelledCtx)
		cCancel.Request.Header.Set("Content-Type", "application/json")
		cCancel.Params = gin.Params{{Key: "id", Value: evID}}
		cCancel.Set("role", "admin")
		cCancel.Set("school_id", &schoolID)

		repo.Update(cCancel)
		assert.Equal(t, http.StatusNotFound, wCancel.Code)
		assert.Equal(t, queryCallsBeforeCancel, queryCalls, "cancelled request context must abort before executing SQL")
	})
}

type evidenceExecDriver struct {
	queryFn func(ctx context.Context, query string, args []interface{}) ([]string, [][]driver.Value, error)
	execFn  func(ctx context.Context, query string, args []interface{}) (driver.Result, error)
}

func (d *evidenceExecDriver) Open(string) (driver.Conn, error) {
	return &evidenceExecConn{drv: d}, nil
}

func (d *evidenceExecDriver) Connect(context.Context) (driver.Conn, error) {
	return &evidenceExecConn{drv: d}, nil
}

func (d *evidenceExecDriver) Driver() driver.Driver { return d }

type evidenceExecConn struct{ drv *evidenceExecDriver }

func (c *evidenceExecConn) Prepare(string) (driver.Stmt, error) { return nil, fmt.Errorf("not used") }
func (c *evidenceExecConn) Close() error                        { return nil }
func (c *evidenceExecConn) Begin() (driver.Tx, error)           { return nil, fmt.Errorf("not used") }

func (c *evidenceExecConn) QueryContext(ctx context.Context, query string, namedArgs []driver.NamedValue) (driver.Rows, error) {
	args := make([]interface{}, len(namedArgs))
	for i, nv := range namedArgs {
		args[i] = nv.Value
	}
	cols, rows, err := c.drv.queryFn(ctx, query, args)
	if err != nil {
		return nil, err
	}
	return &sliceDriverRows{cols: cols, rows: rows}, nil
}

func (c *evidenceExecConn) ExecContext(ctx context.Context, query string, namedArgs []driver.NamedValue) (driver.Result, error) {
	args := make([]interface{}, len(namedArgs))
	for i, nv := range namedArgs {
		args[i] = nv.Value
	}
	return c.drv.execFn(ctx, query, args)
}
