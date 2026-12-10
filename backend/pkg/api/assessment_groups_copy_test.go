package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/middleware"
	"golang-rest-api-template/pkg/models"
	"gorm.io/gorm"
)

type fakeWhereClause struct {
	query string
	args  []interface{}
}

type fakeCopyStore struct {
	groups    []models.AssessmentGroup
	classes   []models.Class
	subjects  []models.AssessmentGroupSubject
	books     []models.Book
	auditLogs []models.AuditLog

	failOnSubjectCreate bool
	failOnAuditCreate   bool
}

func (s *fakeCopyStore) clone() *fakeCopyStore {
	cp := &fakeCopyStore{
		groups:              append([]models.AssessmentGroup(nil), s.groups...),
		classes:             append([]models.Class(nil), s.classes...),
		subjects:            append([]models.AssessmentGroupSubject(nil), s.subjects...),
		books:               append([]models.Book(nil), s.books...),
		auditLogs:           append([]models.AuditLog(nil), s.auditLogs...),
		failOnSubjectCreate: s.failOnSubjectCreate,
		failOnAuditCreate:   s.failOnAuditCreate,
	}
	return cp
}

type fakeCopyDB struct {
	store  *fakeCopyStore
	wheres []fakeWhereClause
	err    error
}

func newFakeCopyDB(store *fakeCopyStore) *fakeCopyDB {
	return &fakeCopyDB{store: store}
}

func (f *fakeCopyDB) Offset(int) *gorm.DB { return &gorm.DB{} }
func (f *fakeCopyDB) Limit(int) *gorm.DB  { return &gorm.DB{} }
func (f *fakeCopyDB) Delete(value interface{}, _ ...interface{}) *gorm.DB {
	if _, ok := value.(*models.AssessmentGroupSubject); ok {
		kept := make([]models.AssessmentGroupSubject, 0, len(f.store.subjects))
		for _, s := range f.store.subjects {
			if !copyTestMatchSubject(s, f.wheres) {
				kept = append(kept, s)
			}
		}
		f.store.subjects = kept
	}
	return &gorm.DB{}
}
func (f *fakeCopyDB) Model(interface{}) *gorm.DB      { return &gorm.DB{} }
func (f *fakeCopyDB) Updates(interface{}) *gorm.DB    { return &gorm.DB{} }
func (f *fakeCopyDB) Order(interface{}) *gorm.DB      { return &gorm.DB{} }
func (f *fakeCopyDB) Preload(string, ...interface{}) database.Database { return f }
func (f *fakeCopyDB) Error() error                    { return f.err }

func (f *fakeCopyDB) Where(query interface{}, args ...interface{}) database.Database {
	q, _ := query.(string)
	next := make([]fakeWhereClause, len(f.wheres), len(f.wheres)+1)
	copy(next, f.wheres)
	next = append(next, fakeWhereClause{query: q, args: args})
	return &fakeCopyDB{store: f.store, wheres: next}
}

func (f *fakeCopyDB) First(dest interface{}, _ ...interface{}) database.Database {
	switch out := dest.(type) {
	case *models.AssessmentGroup:
		for _, g := range f.store.groups {
			if copyTestMatchGroup(g, f.wheres) {
				*out = g
				return &fakeCopyDB{store: f.store, err: nil}
			}
		}
		return &fakeCopyDB{store: f.store, err: gorm.ErrRecordNotFound}
	case *models.Class:
		for _, cl := range f.store.classes {
			if copyTestMatchClass(cl, f.wheres) {
				*out = cl
				return &fakeCopyDB{store: f.store, err: nil}
			}
		}
		return &fakeCopyDB{store: f.store, err: gorm.ErrRecordNotFound}
	default:
		return &fakeCopyDB{store: f.store, err: gorm.ErrRecordNotFound}
	}
}

func (f *fakeCopyDB) Find(dest interface{}, _ ...interface{}) *gorm.DB {
	switch out := dest.(type) {
	case *[]models.AssessmentGroupSubject:
		var matched []models.AssessmentGroupSubject
		for _, s := range f.store.subjects {
			if copyTestMatchSubject(s, f.wheres) {
				matched = append(matched, s)
			}
		}
		*out = matched
		return &gorm.DB{}
	case *[]models.Book:
		var matched []models.Book
		for _, b := range f.store.books {
			if copyTestMatchBook(b, f.wheres) {
				matched = append(matched, b)
			}
		}
		*out = matched
		return &gorm.DB{}
	default:
		return &gorm.DB{}
	}
}

func (f *fakeCopyDB) Create(value interface{}) *gorm.DB {
	now := time.Now().UTC()
	switch v := value.(type) {
	case *models.AssessmentGroup:
		if v.ID == "" {
			v.ID = uuid.NewString()
		}
		if v.CreatedAt.IsZero() {
			v.CreatedAt = now
		}
		if v.UpdatedAt.IsZero() {
			v.UpdatedAt = now
		}
		f.store.groups = append(f.store.groups, *v)
		return &gorm.DB{}
	case *[]models.AssessmentGroupSubject:
		if f.store.failOnSubjectCreate {
			return &gorm.DB{Error: errors.New("simulated insert failure")}
		}
		for i := range *v {
			if (*v)[i].ID == "" {
				(*v)[i].ID = uuid.NewString()
			}
			if (*v)[i].CreatedAt.IsZero() {
				(*v)[i].CreatedAt = now
			}
			f.store.subjects = append(f.store.subjects, (*v)[i])
		}
		return &gorm.DB{}
	case *models.AssessmentGroupSubject:
		if f.store.failOnSubjectCreate {
			return &gorm.DB{Error: errors.New("simulated insert failure")}
		}
		if v.ID == "" {
			v.ID = uuid.NewString()
		}
		if v.CreatedAt.IsZero() {
			v.CreatedAt = now
		}
		f.store.subjects = append(f.store.subjects, *v)
		return &gorm.DB{}
	case *models.AuditLog:
		if f.store.failOnAuditCreate {
			return &gorm.DB{Error: errors.New("simulated audit insert failure")}
		}
		if v.ID == "" {
			v.ID = uuid.NewString()
		}
		if v.CreatedAt.IsZero() {
			v.CreatedAt = now
		}
		f.store.auditLogs = append(f.store.auditLogs, *v)
		return &gorm.DB{}
	default:
		return &gorm.DB{Error: errors.New("unsupported model in fakeCopyDB.Create")}
	}
}

func (f *fakeCopyDB) Transaction(fn func(database.Database) error) error {
	txStore := f.store.clone()
	txDB := newFakeCopyDB(txStore)
	if err := fn(txDB); err != nil {
		// Rollback: buang txStore, store asli tetap utuh.
		return err
	}
	// Commit: salin state txStore kembali ke store asli.
	f.store.groups = txStore.groups
	f.store.classes = txStore.classes
	f.store.subjects = txStore.subjects
	f.store.books = txStore.books
	f.store.auditLogs = txStore.auditLogs
	return nil
}

func copyTestMatchGroup(g models.AssessmentGroup, wheres []fakeWhereClause) bool {
	for _, w := range wheres {
		q := strings.TrimSpace(w.query)
		switch q {
		case "id = ?":
			if g.ID != w.args[0].(string) {
				return false
			}
		case "school_id = ?":
			if g.SchoolID == nil || *g.SchoolID != w.args[0].(string) {
				return false
			}
		case "class_id = ? AND name = ?":
			if g.ClassID != w.args[0].(string) || g.Name != w.args[1].(string) {
				return false
			}
		case "school_id = ? AND class_id = ? AND name = ?":
			if g.SchoolID == nil || *g.SchoolID != w.args[0].(string) || g.ClassID != w.args[1].(string) || g.Name != w.args[2].(string) {
				return false
			}
		}
	}
	return true
}

func copyTestMatchClass(cl models.Class, wheres []fakeWhereClause) bool {
	for _, w := range wheres {
		q := strings.TrimSpace(w.query)
		switch q {
		case "id = ?":
			if cl.ID != w.args[0].(string) {
				return false
			}
		case "school_id = ?":
			if cl.SchoolID == nil || *cl.SchoolID != w.args[0].(string) {
				return false
			}
		case "id = ? AND school_id = ?":
			if cl.ID != w.args[0].(string) || cl.SchoolID == nil || *cl.SchoolID != w.args[1].(string) {
				return false
			}
		}
	}
	return true
}

func copyTestMatchSubject(s models.AssessmentGroupSubject, wheres []fakeWhereClause) bool {
	for _, w := range wheres {
		q := strings.TrimSpace(w.query)
		if q == "assessment_group_id = ?" {
			if s.AssessmentGroupID != w.args[0].(string) {
				return false
			}
		}
	}
	return true
}

func copyTestMatchBook(b models.Book, wheres []fakeWhereClause) bool {
	for _, w := range wheres {
		q := strings.TrimSpace(w.query)
		if q == "id IN ? AND school_id = ?" {
			ids := w.args[0].([]string)
			sid := w.args[1].(string)
			if b.SchoolID == nil || *b.SchoolID != sid {
				return false
			}
			found := false
			for _, id := range ids {
				if b.ID == id {
					found = true
					break
				}
			}
			if !found {
				return false
			}
		}
	}
	return true
}

func executeCopyRequest(store *fakeCopyStore, role string, schoolID *string, sourceGroupID string, body interface{}) *httptest.ResponseRecorder {
	gin.SetMode(gin.TestMode)
	repo := NewAssessmentGroupRepository(newFakeCopyDB(store))

	r := gin.New()
	r.POST("/api/v1/assessment-groups/:id/copy",
		func(c *gin.Context) {
			c.Set("username", "admin.tester")
			c.Set("role", role)
			c.Set("school_id", schoolID)
			c.Next()
		},
		middleware.RequireRoles("super_admin", "admin"),
		repo.CopyAssessmentGroup,
	)

	var rawBody []byte
	switch b := body.(type) {
	case string:
		rawBody = []byte(b)
	default:
		rawBody, _ = json.Marshal(b)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/v1/assessment-groups/"+sourceGroupID+"/copy", bytes.NewReader(rawBody))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func seedCopyTestFixture() (schoolA, schoolB, classB1, classB2, classOther, groupB1, book1, book2, book3, bookOther string, store *fakeCopyStore) {
	schoolA = "11111111-1111-1111-1111-111111111111"
	schoolB = "22222222-2222-2222-2222-222222222222"
	classB1 = "aaaa0001-0000-0000-0000-000000000001"
	classB2 = "aaaa0002-0000-0000-0000-000000000002"
	classOther = "bbbb0001-0000-0000-0000-000000000001"
	groupB1 = "cccc0001-0000-0000-0000-000000000001"
	book1 = "dddd0001-0000-0000-0000-000000000001"
	book2 = "dddd0002-0000-0000-0000-000000000002"
	book3 = "dddd0003-0000-0000-0000-000000000003"
	bookOther = "eeee0001-0000-0000-0000-000000000001"

	t0 := time.Date(2026, 1, 10, 8, 0, 0, 0, time.UTC)
	sa, sb := schoolA, schoolB
	store = &fakeCopyStore{
		classes: []models.Class{
			{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: classB1}, Name: "Kelompok B-1", Level: "TK-B", SchoolID: &sa},
			{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: classB2}, Name: "Kelompok B-2", Level: "TK-B", SchoolID: &sa},
			{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: classOther}, Name: "Secret Other School Class", Level: "TK-B", SchoolID: &sb},
		},
		books: []models.Book{
			{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: book1}, Title: "TP 1 Nilai Agama", SchoolID: &sa, OrderNo: 1, CreatedAt: t0},
			{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: book2}, Title: "TP 2 Jati Diri", SchoolID: &sa, OrderNo: 2, CreatedAt: t0.Add(time.Minute)},
			{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: book3}, Title: "TP 3 Literasi", SchoolID: &sa, OrderNo: 3, CreatedAt: t0.Add(2 * time.Minute)},
			{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: bookOther}, Title: "TP Sekolah Lain", SchoolID: &sb, OrderNo: 1, CreatedAt: t0},
		},
		groups: []models.AssessmentGroup{
			{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: groupB1}, SchoolID: &sa, ClassID: classB1, Name: "Penilaian Kelas B-1", CreatedAt: t0, UpdatedAt: t0},
		},
		subjects: []models.AssessmentGroupSubject{
			{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: "sub-1"}, AssessmentGroupID: groupB1, BookID: book2},
			{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: "sub-2"}, AssessmentGroupID: groupB1, BookID: book1},
			{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: "sub-3"}, AssessmentGroupID: groupB1, BookID: book3},
		},
	}
	return
}

func TestCopyAssessmentGroup_SuccessCopiesAllAssignmentsAndLeavesSourceIntact(t *testing.T) {
	schoolA, _, classB1, classB2, _, groupB1, book1, book2, book3, _, store := seedCopyTestFixture()
	origBookCount := len(store.books)

	w := executeCopyRequest(store, "admin", &schoolA, groupB1, map[string]string{
		"name":     "  Penilaian Kelas B-2  ",
		"class_id": classB2,
	})

	if !assert.Equal(t, http.StatusCreated, w.Code, w.Body.String()) {
		t.FailNow()
	}

	var resp struct {
		Data models.AssessmentGroup `json:"data"`
	}
	if !assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp)) {
		t.FailNow()
	}

	// Verifikasi grup hasil salinan.
	cloned := resp.Data
	assert.NotEmpty(t, cloned.ID)
	assert.NotEqual(t, groupB1, cloned.ID)
	assert.Equal(t, "Penilaian Kelas B-2", cloned.Name)
	assert.Equal(t, classB2, cloned.ClassID)
	if !assert.NotNil(t, cloned.SchoolID) {
		t.FailNow()
	}
	assert.Equal(t, schoolA, *cloned.SchoolID)
	if !assert.Len(t, cloned.Subjects, 3) {
		t.FailNow()
	}

	// Terurut berdasarkan tree order (OrderNo: 1, 2, 3).
	assert.Equal(t, []string{book1, book2, book3}, []string{
		cloned.Subjects[0].BookID,
		cloned.Subjects[1].BookID,
		cloned.Subjects[2].BookID,
	})
	for _, subj := range cloned.Subjects {
		assert.Equal(t, cloned.ID, subj.AssessmentGroupID)
		assert.NotEmpty(t, subj.ID)
		assert.NotNil(t, subj.Book)
	}

	// Verifikasi DB: total 2 grup, total 6 assignment (3 sumber + 3 baru), tidak ada TP/book baru.
	assert.Len(t, store.groups, 2)
	assert.Len(t, store.subjects, 6)
	assert.Len(t, store.books, origBookCount)

	// Verifikasi grup sumber tidak berubah sama sekali.
	assert.Equal(t, groupB1, store.groups[0].ID)
	assert.Equal(t, "Penilaian Kelas B-1", store.groups[0].Name)
	assert.Equal(t, classB1, store.groups[0].ClassID)
	var sourceSubjCount int
	for _, s := range store.subjects {
		if s.AssessmentGroupID == groupB1 {
			sourceSubjCount++
		}
	}
	assert.Equal(t, 3, sourceSubjCount)
}

func TestCopyAssessmentGroup_ConflictDuplicateNameInTargetClass(t *testing.T) {
	schoolA, _, _, classB2, _, groupB1, _, _, _, _, store := seedCopyTestFixture()
	sa := schoolA
	store.groups = append(store.groups, models.AssessmentGroup{
		UUIDPrimaryKey: models.UUIDPrimaryKey{ID: "cccc0002-0000-0000-0000-000000000002"},
		SchoolID:       &sa,
		ClassID:        classB2,
		Name:           "Penilaian Kelas B-2",
	})
	beforeGroups := len(store.groups)
	beforeSubjects := len(store.subjects)

	w := executeCopyRequest(store, "admin", &schoolA, groupB1, map[string]string{
		"name":     "Penilaian Kelas B-2",
		"class_id": classB2,
	})

	assert.Equal(t, http.StatusConflict, w.Code)
	assert.Contains(t, w.Body.String(), "group name already exists in this class")
	assert.Len(t, store.groups, beforeGroups)
	assert.Len(t, store.subjects, beforeSubjects)
}

func TestCopyAssessmentGroup_TargetClassDifferentSchoolBlocked(t *testing.T) {
	t.Run("admin receives uniform 404 without leaking foreign class existence", func(t *testing.T) {
		schoolA, _, _, _, classOther, groupB1, _, _, _, _, store := seedCopyTestFixture()
		beforeGroups := len(store.groups)
		beforeSubjects := len(store.subjects)

		wForeign := executeCopyRequest(store, "admin", &schoolA, groupB1, map[string]string{
			"name":     "Penilaian Lintas Sekolah",
			"class_id": classOther,
		})
		wMissing := executeCopyRequest(store, "admin", &schoolA, groupB1, map[string]string{
			"name":     "Penilaian Kelas Tidak Ada",
			"class_id": "99999999-9999-9999-9999-999999999999",
		})

		assert.Equal(t, http.StatusNotFound, wForeign.Code)
		assert.Equal(t, http.StatusNotFound, wMissing.Code)
		assert.Equal(t, wMissing.Body.String(), wForeign.Body.String())
		assert.NotContains(t, wForeign.Body.String(), "Secret Other School Class")
		assert.NotContains(t, wForeign.Body.String(), classOther)
		assert.Len(t, store.groups, beforeGroups)
		assert.Len(t, store.subjects, beforeSubjects)
		assert.Empty(t, store.auditLogs)
	})

	t.Run("super_admin receives 403 and writes zero rows", func(t *testing.T) {
		_, _, _, _, classOther, groupB1, _, _, _, _, store := seedCopyTestFixture()
		beforeGroups := len(store.groups)
		beforeSubjects := len(store.subjects)

		w := executeCopyRequest(store, "super_admin", nil, groupB1, map[string]string{
			"name":     "Penilaian Lintas Sekolah",
			"class_id": classOther,
		})

		assert.Equal(t, http.StatusForbidden, w.Code)
		assert.NotContains(t, w.Body.String(), "Secret Other School Class")
		assert.NotContains(t, w.Body.String(), classOther)
		assert.Len(t, store.groups, beforeGroups)
		assert.Len(t, store.subjects, beforeSubjects)
		assert.Empty(t, store.auditLogs)
	})
}

func TestCopyAssessmentGroup_RejectsCrossTenantBookID(t *testing.T) {
	schoolA, _, _, classB2, _, groupB1, _, _, _, bookOther, store := seedCopyTestFixture()
	// Sisipkan assignment berbahaya yang menunjuk book_id milik sekolah lain.
	store.subjects = append(store.subjects, models.AssessmentGroupSubject{
		UUIDPrimaryKey:    models.UUIDPrimaryKey{ID: "sub-idor"},
		AssessmentGroupID: groupB1,
		BookID:            bookOther,
	})
	beforeGroups := len(store.groups)
	beforeSubjects := len(store.subjects)

	w := executeCopyRequest(store, "admin", &schoolA, groupB1, map[string]string{
		"name":     "Penilaian Kelas B-2",
		"class_id": classB2,
	})

	assert.Equal(t, http.StatusForbidden, w.Code)
	assert.Contains(t, w.Body.String(), "cannot copy subjects outside the source school")
	assert.Len(t, store.groups, beforeGroups)
	assert.Len(t, store.subjects, beforeSubjects)
}

func TestCopyAssessmentGroup_CrossTenantSourceGroupReturnsNotFound(t *testing.T) {
	_, schoolB, _, classB2, _, groupB1, _, _, _, _, store := seedCopyTestFixture()
	beforeGroups := len(store.groups)
	beforeSubjects := len(store.subjects)

	// Admin sekolah B mencoba menyalin grup milik sekolah A.
	w := executeCopyRequest(store, "admin", &schoolB, groupB1, map[string]string{
		"name":     "Curi Grup A",
		"class_id": classB2,
	})

	assert.Equal(t, http.StatusNotFound, w.Code)
	assert.Len(t, store.groups, beforeGroups)
	assert.Len(t, store.subjects, beforeSubjects)
}

func TestCopyAssessmentGroup_SuperAdminSameSchoolSucceeds(t *testing.T) {
	schoolA, _, _, classB2, _, groupB1, _, _, _, _, store := seedCopyTestFixture()

	w := executeCopyRequest(store, "super_admin", nil, groupB1, map[string]string{
		"name":     "Penilaian Kelas B-2",
		"class_id": classB2,
	})

	if !assert.Equal(t, http.StatusCreated, w.Code, w.Body.String()) {
		t.FailNow()
	}
	var resp struct {
		Data models.AssessmentGroup `json:"data"`
	}
	if !assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp)) {
		t.FailNow()
	}
	if !assert.NotNil(t, resp.Data.SchoolID) {
		t.FailNow()
	}
	assert.Equal(t, schoolA, *resp.Data.SchoolID)
	assert.Equal(t, classB2, resp.Data.ClassID)
	assert.Len(t, resp.Data.Subjects, 3)
}

func TestCopyAssessmentGroup_GuruRoleForbidden(t *testing.T) {
	schoolA, _, _, classB2, _, groupB1, _, _, _, _, store := seedCopyTestFixture()
	beforeGroups := len(store.groups)

	w := executeCopyRequest(store, "guru", &schoolA, groupB1, map[string]string{
		"name":     "Penilaian Kelas B-2",
		"class_id": classB2,
	})

	assert.Equal(t, http.StatusForbidden, w.Code)
	assert.Len(t, store.groups, beforeGroups)
}

func TestCopyAssessmentGroup_ValidationAndNotFoundErrors(t *testing.T) {
	schoolA, _, _, classB2, _, groupB1, _, _, _, _, store := seedCopyTestFixture()

	t.Run("empty name", func(t *testing.T) {
		w := executeCopyRequest(store, "admin", &schoolA, groupB1, map[string]string{
			"name":     "   ",
			"class_id": classB2,
		})
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("missing class_id", func(t *testing.T) {
		w := executeCopyRequest(store, "admin", &schoolA, groupB1, map[string]string{
			"name": "Penilaian Kelas B-2",
		})
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("invalid json", func(t *testing.T) {
		w := executeCopyRequest(store, "admin", &schoolA, groupB1, "{invalid")
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("source group not found", func(t *testing.T) {
		w := executeCopyRequest(store, "admin", &schoolA, "99999999-9999-9999-9999-999999999999", map[string]string{
			"name":     "Penilaian Kelas B-2",
			"class_id": classB2,
		})
		assert.Equal(t, http.StatusNotFound, w.Code)
	})

	t.Run("target class not found", func(t *testing.T) {
		w := executeCopyRequest(store, "admin", &schoolA, groupB1, map[string]string{
			"name":     "Penilaian Kelas B-2",
			"class_id": "99999999-9999-9999-9999-999999999999",
		})
		assert.Equal(t, http.StatusNotFound, w.Code)
	})
}

func TestCopyAssessmentGroup_TransactionRollbackOnSubjectInsertError(t *testing.T) {
	schoolA, _, _, classB2, _, groupB1, _, _, _, _, store := seedCopyTestFixture()
	store.failOnSubjectCreate = true
	beforeGroups := len(store.groups)
	beforeSubjects := len(store.subjects)

	w := executeCopyRequest(store, "admin", &schoolA, groupB1, map[string]string{
		"name":     "Penilaian Kelas B-2",
		"class_id": classB2,
	})

	assert.Equal(t, http.StatusInternalServerError, w.Code)
	// Transaksi harus rollback penuh: grup baru, subject baru, maupun audit log tidak tersimpan.
	assert.Len(t, store.groups, beforeGroups)
	assert.Len(t, store.subjects, beforeSubjects)
	assert.Empty(t, store.auditLogs)
}

func TestCopyAssessmentGroup_AuditLogWrittenAtomically(t *testing.T) {
	t.Run("writes audit log on copy success", func(t *testing.T) {
		schoolA, _, classB1, classB2, _, groupB1, _, _, _, _, store := seedCopyTestFixture()

		w := executeCopyRequest(store, "admin", &schoolA, groupB1, map[string]string{
			"name":     "Penilaian Kelas B-2",
			"class_id": classB2,
		})
		if !assert.Equal(t, http.StatusCreated, w.Code, w.Body.String()) {
			t.FailNow()
		}
		var resp struct {
			Data models.AssessmentGroup `json:"data"`
		}
		if !assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp)) {
			t.FailNow()
		}

		if !assert.Len(t, store.auditLogs, 1) {
			t.FailNow()
		}
		logEntry := store.auditLogs[0]
		assert.Equal(t, "assessment_group_copied", logEntry.Action)
		assert.Equal(t, "assessment_group", logEntry.EntityType)
		assert.Equal(t, resp.Data.ID, logEntry.EntityID)
		if assert.NotNil(t, logEntry.SchoolID) {
			assert.Equal(t, schoolA, *logEntry.SchoolID)
		}
		assert.Nil(t, logEntry.StudentID)
		assert.Empty(t, logEntry.BeforeJSON)
		assert.Equal(t, "admin.tester", logEntry.Actor)

		var after map[string]interface{}
		if !assert.NoError(t, json.Unmarshal([]byte(logEntry.AfterJSON), &after)) {
			t.FailNow()
		}
		assert.Equal(t, groupB1, after["source_group_id"])
		assert.Equal(t, classB1, after["source_class_id"])
		assert.Equal(t, resp.Data.ID, after["target_group_id"])
		assert.Equal(t, classB2, after["target_class_id"])
		assert.Equal(t, "Penilaian Kelas B-2", after["name"])
		assert.Equal(t, float64(3), after["copied_subject_count"])
	})

	t.Run("rolls back group and subjects if audit log insert fails", func(t *testing.T) {
		schoolA, _, _, classB2, _, groupB1, _, _, _, _, store := seedCopyTestFixture()
		store.failOnAuditCreate = true
		beforeGroups := len(store.groups)
		beforeSubjects := len(store.subjects)

		w := executeCopyRequest(store, "admin", &schoolA, groupB1, map[string]string{
			"name":     "Penilaian Kelas B-2",
			"class_id": classB2,
		})

		assert.Equal(t, http.StatusInternalServerError, w.Code)
		assert.Len(t, store.groups, beforeGroups)
		assert.Len(t, store.subjects, beforeSubjects)
		assert.Empty(t, store.auditLogs)
	})
}

func TestCopyAssessmentGroup_InputSanitizationAndUUIDValidation(t *testing.T) {
	schoolA, _, _, classB2, _, groupB1, _, _, _, _, store := seedCopyTestFixture()

	t.Run("invalid source group uuid returns 400", func(t *testing.T) {
		w := executeCopyRequest(store, "admin", &schoolA, "not-a-valid-uuid", map[string]string{
			"name":     "Penilaian B-2",
			"class_id": classB2,
		})
		assert.Equal(t, http.StatusBadRequest, w.Code)
		assert.Contains(t, w.Body.String(), "invalid assessment group id")
	})

	t.Run("invalid class_id uuid returns 400", func(t *testing.T) {
		w := executeCopyRequest(store, "admin", &schoolA, groupB1, map[string]string{
			"name":     "Penilaian B-2",
			"class_id": "bad-class-uuid",
		})
		assert.Equal(t, http.StatusBadRequest, w.Code)
		assert.Contains(t, w.Body.String(), "invalid class_id")
	})

	t.Run("name with html tags and control chars is sanitized", func(t *testing.T) {
		w := executeCopyRequest(store, "admin", &schoolA, groupB1, map[string]string{
			"name":     "  <b>Penilaian</b>\x00 Kelas B-2  ",
			"class_id": classB2,
		})
		if !assert.Equal(t, http.StatusCreated, w.Code, w.Body.String()) {
			t.FailNow()
		}
		var resp struct {
			Data models.AssessmentGroup `json:"data"`
		}
		if !assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp)) {
			t.FailNow()
		}
		assert.Equal(t, "Penilaian Kelas B-2", resp.Data.Name)
	})

	t.Run("name with only html tags becomes empty and returns 400", func(t *testing.T) {
		w := executeCopyRequest(store, "admin", &schoolA, groupB1, map[string]string{
			"name":     "<script></script>   ",
			"class_id": classB2,
		})
		assert.Equal(t, http.StatusBadRequest, w.Code)
		assert.Contains(t, w.Body.String(), "name is required")
	})

	t.Run("name over 100 runes returns 400", func(t *testing.T) {
		w := executeCopyRequest(store, "admin", &schoolA, groupB1, map[string]string{
			"name":     strings.Repeat("A", 101),
			"class_id": classB2,
		})
		assert.Equal(t, http.StatusBadRequest, w.Code)
		assert.Contains(t, w.Body.String(), "name must be at most 100 characters")
	})
}

func executeAssignSubjectsRequest(store *fakeCopyStore, role string, schoolID *string, groupID string, body interface{}) *httptest.ResponseRecorder {
	gin.SetMode(gin.TestMode)
	repo := NewAssessmentGroupRepository(newFakeCopyDB(store))

	r := gin.New()
	r.PUT("/api/v1/assessment-groups/:id/subjects",
		func(c *gin.Context) {
			c.Set("username", "admin.tester")
			c.Set("role", role)
			c.Set("school_id", schoolID)
			c.Next()
		},
		middleware.RequireRoles("super_admin", "admin"),
		repo.AssignSubjectsToGroup,
	)

	rawBody, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPut, "/api/v1/assessment-groups/"+groupID+"/subjects", bytes.NewReader(rawBody))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func TestAssignSubjectsToGroup_RejectsCrossSchoolBookAndPreservesExisting(t *testing.T) {
	for _, role := range []string{"admin", "super_admin"} {
		t.Run(role, func(t *testing.T) {
			schoolA, _, _, _, _, groupB1, book1, _, _, bookOther, store := seedCopyTestFixture()
			beforeSubjects := append([]models.AssessmentGroupSubject(nil), store.subjects...)

			var callerSchool *string
			if role == "admin" {
				callerSchool = &schoolA
			}
			// super_admin tanpa ?school_id= maupun admin sekolah A mencoba menempel book sekolah B.
			w := executeAssignSubjectsRequest(store, role, callerSchool, groupB1, map[string]interface{}{
				"book_ids": []string{book1, bookOther},
			})

			assert.Equal(t, http.StatusForbidden, w.Code)
			assert.Contains(t, w.Body.String(), "cannot assign subjects outside the group school")
			// Assignment lama grup HARUS tetap utuh (tidak terhapus).
			assert.Equal(t, beforeSubjects, store.subjects)
		})
	}
}

func TestAssignSubjectsToGroup_ValidSameSchoolReplacesAtomically(t *testing.T) {
	_, _, _, _, _, groupB1, book1, book2, _, _, store := seedCopyTestFixture()

	w := executeAssignSubjectsRequest(store, "super_admin", nil, groupB1, map[string]interface{}{
		"book_ids": []string{book1, book2, book1},
	})

	if !assert.Equal(t, http.StatusOK, w.Code, w.Body.String()) {
		t.FailNow()
	}
	assert.Len(t, store.subjects, 2)
	assert.Equal(t, book1, store.subjects[0].BookID)
	assert.Equal(t, book2, store.subjects[1].BookID)
}

func TestAssignSubjectsToGroup_InvalidUUIDReturns400AndPreservesExisting(t *testing.T) {
	schoolA, _, _, _, _, groupB1, book1, _, _, _, store := seedCopyTestFixture()
	beforeSubjects := append([]models.AssessmentGroupSubject(nil), store.subjects...)

	w := executeAssignSubjectsRequest(store, "admin", &schoolA, groupB1, map[string]interface{}{
		"book_ids": []string{book1, "not-a-uuid"},
	})

	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Equal(t, beforeSubjects, store.subjects)
}

func TestCopyAssessmentGroup_EmptySourceSubjectsSucceeds(t *testing.T) {
	schoolA, _, _, classB2, _, groupB1, _, _, _, _, store := seedCopyTestFixture()
	store.subjects = nil

	w := executeCopyRequest(store, "admin", &schoolA, groupB1, map[string]string{
		"name":     "Penilaian Kosong B-2",
		"class_id": classB2,
	})

	if !assert.Equal(t, http.StatusCreated, w.Code, w.Body.String()) {
		t.FailNow()
	}
	var resp struct {
		Data models.AssessmentGroup `json:"data"`
	}
	if !assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp)) {
		t.FailNow()
	}
	assert.Equal(t, "Penilaian Kosong B-2", resp.Data.Name)
	assert.Equal(t, classB2, resp.Data.ClassID)
	assert.Empty(t, resp.Data.Subjects)
	assert.Len(t, store.groups, 2)
	assert.Empty(t, store.subjects)
}
