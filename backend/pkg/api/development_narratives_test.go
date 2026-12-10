package api

import (
	"context"
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/models"
	"gorm.io/gorm"
)

func TestNarrativeScoreAchieved(t *testing.T) {
	for _, value := range []string{"Mampu", "Baik", "Sangat Baik", "Cukup", "2", "3"} {
		if !narrativeScoreAchieved(value) {
			t.Errorf("expected %q to be achieved", value)
		}
	}
	for _, value := range []string{"", "Perlu Bimbingan", "Belum Mampu", "Kurang", "1"} {
		if narrativeScoreAchieved(value) {
			t.Errorf("expected %q to need development", value)
		}
	}
}

func TestComposeDevelopmentNarrative(t *testing.T) {
	text := composeDevelopmentNarrative("Alya", "Jati Diri", []string{"mengenali emosi", "menjaga kebersihan"}, []string{"menyampaikan kebutuhan"})
	for _, expected := range []string{"Alya", "Jati Diri", "mengenali emosi", "menyampaikan kebutuhan"} {
		if !strings.Contains(text, expected) {
			t.Fatalf("narrative %q does not contain %q", text, expected)
		}
	}
}

func TestJoinNarrativeItems(t *testing.T) {
	if got := joinNarrativeItems([]string{"a", "b", "c"}); got != "a, b, dan c" {
		t.Fatalf("unexpected join result: %s", got)
	}
}

func TestInterpolateAndBuildMappedNarrative(t *testing.T) {
	interpolated := interpolateNarrative("Ananda [NAMA_ANANDA] mampu mengenal huruf.", "Budi")
	if interpolated != "Ananda Budi mampu mengenal huruf." {
		t.Fatalf("unexpected interpolated narrative: %q", interpolated)
	}

	text, status := buildMappedNarrative([]string{interpolated}, nil)
	if status != "generated" || text != interpolated {
		t.Fatalf("expected generated narrative, got status=%s text=%q", status, text)
	}

	textUnmapped, statusUnmapped := buildMappedNarrative([]string{interpolated}, []string{"TP1 (belum ada mapping narasi)"})
	if statusUnmapped != "needs_narrative" || textUnmapped != "" {
		t.Fatalf("expected needs_narrative with empty text, got status=%s text=%q", statusUnmapped, textUnmapped)
	}
}

// fakeNarrativeDB is a minimal database.Database for narrative update/reset handler tests.
type fakeNarrativeDB struct {
	narrative models.DevelopmentNarrative
	finalized bool
	updates   map[string]interface{}
	audits    []models.AuditLog
	state     *fakeNarrativeState
}

type fakeNarrativeState struct {
	updates map[string]interface{}
	audits  []models.AuditLog
}

func newFakeNarrativeDB(n models.DevelopmentNarrative, finalized bool) *fakeNarrativeDB {
	return &fakeNarrativeDB{narrative: n, finalized: finalized, state: &fakeNarrativeState{}}
}

func (f *fakeNarrativeDB) clone() *fakeNarrativeDB { next := *f; return &next }
func (f *fakeNarrativeDB) Where(interface{}, ...interface{}) database.Database {
	return f.clone()
}
func (f *fakeNarrativeDB) First(dest interface{}, _ ...interface{}) database.Database {
	next := f.clone()
	switch d := dest.(type) {
	case *models.DevelopmentNarrative:
		*d = f.narrative
	case *models.ReportCard:
		if !f.finalized {
			next.narrativeErr()
		}
	}
	return next
}
func (f *fakeNarrativeDB) narrativeErr() { f.updates = map[string]interface{}{"__err": true} }
func (f *fakeNarrativeDB) Error() error {
	if f.updates != nil && f.updates["__err"] == true {
		return gorm.ErrRecordNotFound
	}
	return nil
}
func (f *fakeNarrativeDB) Create(value interface{}) *gorm.DB {
	if a, ok := value.(*models.AuditLog); ok {
		f.state.audits = append(f.state.audits, *a)
	}
	return newGormResult(nil)
}
func (f *fakeNarrativeDB) Model(model interface{}) *gorm.DB {
	db := newGormResult(nil)
	_ = db.Callback().Update().Register("fake:narrative_update", func(tx *gorm.DB) {
		if m, ok := tx.Statement.Dest.(map[string]interface{}); ok {
			f.state.updates = m
		}
	})
	return db.Model(model)
}
func (f *fakeNarrativeDB) Offset(int) *gorm.DB                         { return newGormResult(nil) }
func (f *fakeNarrativeDB) Limit(int) *gorm.DB                          { return newGormResult(nil) }
func (f *fakeNarrativeDB) Find(interface{}, ...interface{}) *gorm.DB   { return newGormResult(nil) }
func (f *fakeNarrativeDB) Delete(interface{}, ...interface{}) *gorm.DB { return newGormResult(nil) }
func (f *fakeNarrativeDB) Updates(interface{}) *gorm.DB                { return newGormResult(nil) }
func (f *fakeNarrativeDB) Order(interface{}) *gorm.DB                  { return newGormResult(nil) }
func (f *fakeNarrativeDB) Preload(string, ...interface{}) database.Database {
	return f.clone()
}
func (f *fakeNarrativeDB) Transaction(fn func(database.Database) error) error { return fn(f) }

func runNarrativeHandler(t *testing.T, db *fakeNarrativeDB, method, path, body string, handler func(*developmentNarrativeRepository, *gin.Context)) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	schoolID := "11111111-1111-1111-1111-111111111111"
	repo := &developmentNarrativeRepository{DB: db}
	req, _ := http.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = req
	c.Params = gin.Params{{Key: "id", Value: "narrative-1"}}
	c.Set("role", "admin")
	c.Set("school_id", &schoolID)
	handler(repo, c)
	return w
}

func customNarrative(generated string) models.DevelopmentNarrative {
	n := models.DevelopmentNarrative{
		StudentID: "student-1", AcademicYear: "2025/2026", Semester: 1,
		GeneratedText: generated, FinalText: "Ini Narasi Nilai Agama dan Budi Pekerti",
		ManuallyEdited: true, Status: models.NarrativeStatusManual,
	}
	n.ID = "narrative-1"
	return n
}

func TestNarrativeResetToDefault(t *testing.T) {
	update := func(r *developmentNarrativeRepository, c *gin.Context) { r.Update(c) }
	reset := func(r *developmentNarrativeRepository, c *gin.Context) { r.Reset(c) }
	cases := []struct {
		name       string
		generated  string
		method     string
		body       string
		handler    func(*developmentNarrativeRepository, *gin.Context)
		wantStatus string
	}{
		{"put empty final_text mapped", "Ananda mampu.", http.MethodPut, `{"final_text":""}`, update, models.NarrativeStatusGenerated},
		{"put whitespace unmapped", "", http.MethodPut, `{"final_text":"   "}`, update, models.NarrativeStatusNeedsNarrative},
		{"put reset_to_default flag", "Ananda mampu.", http.MethodPut, `{"final_text":"ignored","reset_to_default":true}`, update, models.NarrativeStatusGenerated},
		{"put reset flag without final_text", "", http.MethodPut, `{"reset_to_default":true}`, update, models.NarrativeStatusNeedsNarrative},
		{"post reset no body", "Ananda mampu.", http.MethodPost, ``, reset, models.NarrativeStatusGenerated},
		{"post reset empty json", "", http.MethodPost, `{}`, reset, models.NarrativeStatusNeedsNarrative},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db := newFakeNarrativeDB(customNarrative(tc.generated), false)
			w := runNarrativeHandler(t, db, tc.method, "/development-narratives/narrative-1", tc.body, tc.handler)
			if w.Code != http.StatusOK {
				t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
			}
			var resp struct {
				Data models.DevelopmentNarrative `json:"data"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
				t.Fatal(err)
			}
			if resp.Data.FinalText != tc.generated || resp.Data.ManuallyEdited || resp.Data.Status != tc.wantStatus {
				t.Fatalf("unexpected narrative after reset: %+v", resp.Data)
			}
			if db.state.updates["final_text"] != tc.generated || db.state.updates["manually_edited"] != false || db.state.updates["status"] != tc.wantStatus {
				t.Fatalf("unexpected persisted updates: %+v", db.state.updates)
			}
			if len(db.state.audits) != 1 || db.state.audits[0].Action != "narrative_reset" {
				t.Fatalf("expected one narrative_reset audit log, got %+v", db.state.audits)
			}
		})
	}
}

func TestNarrativeUpdateManualStillWorks(t *testing.T) {
	db := newFakeNarrativeDB(customNarrative("Ananda mampu."), false)
	w := runNarrativeHandler(t, db, http.MethodPut, "/development-narratives/narrative-1", `{"final_text":"  Narasi guru  "}`,
		func(r *developmentNarrativeRepository, c *gin.Context) { r.Update(c) })
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	if db.state.updates["final_text"] != "Narasi guru" || db.state.updates["manually_edited"] != true || db.state.updates["status"] != models.NarrativeStatusManual {
		t.Fatalf("unexpected updates: %+v", db.state.updates)
	}
	if len(db.state.audits) != 1 || db.state.audits[0].Action != "narrative_updated" {
		t.Fatalf("expected narrative_updated audit, got %+v", db.state.audits)
	}
}

func TestNarrativeResetLockedWhenFinalized(t *testing.T) {
	for _, tc := range []struct {
		name, method, body string
		handler            func(*developmentNarrativeRepository, *gin.Context)
	}{
		{"put empty", http.MethodPut, `{"final_text":""}`, func(r *developmentNarrativeRepository, c *gin.Context) { r.Update(c) }},
		{"put reset flag", http.MethodPut, `{"reset_to_default":true}`, func(r *developmentNarrativeRepository, c *gin.Context) { r.Update(c) }},
		{"post reset", http.MethodPost, ``, func(r *developmentNarrativeRepository, c *gin.Context) { r.Reset(c) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := newFakeNarrativeDB(customNarrative("Ananda mampu."), true)
			w := runNarrativeHandler(t, db, tc.method, "/development-narratives/narrative-1", tc.body, tc.handler)
			if w.Code != http.StatusLocked {
				t.Fatalf("expected 423, got %d: %s", w.Code, w.Body.String())
			}
			if db.state.updates != nil || len(db.state.audits) != 0 {
				t.Fatalf("locked reset must not write: updates=%+v audits=%+v", db.state.updates, db.state.audits)
			}
		})
	}
}

func TestDevelopmentNarratives_GenerateAndListRespectBookOrder(t *testing.T) {
	gin.SetMode(gin.TestMode)

	schoolID := "11111111-1111-1111-1111-111111111111"
	classID := "aaaa0001-0000-0000-0000-000000000001"
	studentID := "bbbb0001-0000-0000-0000-000000000001"
	atID := "cccc0001-0000-0000-0000-000000000001"

	// Kokurikuler has a higher UUID than Nilai Agama, but lower order_no (0 < 1).
	rootAgama := "11110001-0000-0000-0000-000000000001"
	leafAgama := "11110001-0000-0000-0000-000000000002"
	rootKokurikuler := "ffff0001-0000-0000-0000-000000000001"
	leafKokurikuler := "ffff0001-0000-0000-0000-000000000002"

	var insertedBookOrder []string

	db, drv := openRWScriptedGormDB(t, func(_ context.Context, query string, args []interface{}) ([]string, [][]driver.Value, error) {
		switch {
		case strings.Contains(query, `INSERT INTO "development_narratives"`):
			for _, a := range args {
				s := strArg(a)
				if s == rootAgama || s == rootKokurikuler {
					insertedBookOrder = append(insertedBookOrder, s)
				}
			}
			return []string{"id"}, [][]driver.Value{{"dn-new"}}, nil
		case strings.Contains(query, `INSERT INTO "audit_logs"`):
			return []string{"id"}, [][]driver.Value{{"audit-1"}}, nil
		case strings.Contains(query, `FROM "report_cards"`):
			return []string{"id"}, nil, nil
		case strings.Contains(query, `FROM "students"`):
			return []string{"id", "school_id", "class_id", "nama"}, [][]driver.Value{
				{studentID, schoolID, classID, "Ananda"},
			}, nil
		case strings.Contains(query, `FROM "student_enrollments"`):
			return []string{"id", "school_id", "student_id", "class_id", "academic_year", "semester", "is_active"}, [][]driver.Value{
				{"enr1", schoolID, studentID, classID, "2026/2027", int64(1), true},
			}, nil
		case strings.Contains(query, `FROM "assessment_group_subjects"`):
			if strings.Contains(query, `"assessment_group_id"`) {
				return []string{"id", "assessment_group_id", "book_id"}, [][]driver.Value{
					{"ags1", "ag1", rootAgama},
					{"ags2", "ag1", leafAgama},
					{"ags3", "ag1", rootKokurikuler},
					{"ags4", "ag1", leafKokurikuler},
				}, nil
			}
			return []string{"book_id"}, [][]driver.Value{
				{rootAgama},
				{leafAgama},
				{rootKokurikuler},
				{leafKokurikuler},
			}, nil
		case strings.Contains(query, `FROM "assessment_groups"`):
			return []string{"id", "school_id", "class_id", "name"}, [][]driver.Value{
				{"ag1", schoolID, classID, "Capaian"},
			}, nil
		case strings.Contains(query, `FROM "books"`):
			if strings.Contains(query, `"books"."id" IN`) {
				return []string{"id", "school_id", "title", "order_no"}, [][]driver.Value{
					{rootKokurikuler, schoolID, "Kokurikuler", int64(0)},
					{rootAgama, schoolID, "Nilai Agama", int64(1)},
				}, nil
			}
			return []string{"id", "school_id", "parent_id", "assessment_type_id", "title", "category", "node_type", "semester", "order_no", "report_visible"}, [][]driver.Value{
				{rootAgama, schoolID, nil, atID, "Nilai Agama", "foundation_element", "element", int64(0), int64(1), true},
				{leafAgama, schoolID, rootAgama, atID, "A.1.1 Mengenal Tuhan", "foundation_element", "indicator", int64(1), int64(1), true},
				{rootKokurikuler, schoolID, nil, atID, "Kokurikuler", "graduate_profile", "element", int64(0), int64(0), true},
				{leafKokurikuler, schoolID, rootKokurikuler, atID, "K.1.1 Proyek P5", "graduate_profile", "indicator", int64(1), int64(1), true},
			}, nil
		case strings.Contains(query, `FROM "grades"`):
			return []string{"id", "school_id", "student_id", "book_id", "academic_year", "semester", "final_score"}, [][]driver.Value{
				{"g1", schoolID, studentID, leafAgama, "2026/2027", int64(1), "BSH"},
				{"g2", schoolID, studentID, leafKokurikuler, "2026/2027", int64(1), "BSB"},
			}, nil
		case strings.Contains(query, `FROM "book_narrative_mappings"`):
			if containsArg(args, leafAgama) {
				return []string{"id", "school_id", "subject_id", "assessment_type_id", "score_value", "narrative"}, [][]driver.Value{
					{"m1", schoolID, leafAgama, atID, "BSH", "Ananda [NAMA_ANANDA] mengenal agama."},
				}, nil
			}
			if containsArg(args, leafKokurikuler) {
				return []string{"id", "school_id", "subject_id", "assessment_type_id", "score_value", "narrative"}, [][]driver.Value{
					{"m2", schoolID, leafKokurikuler, atID, "BSB", "Ananda [NAMA_ANANDA] aktif berkarya."},
				}, nil
			}
			return []string{"id"}, nil, nil
		case strings.Contains(query, `FROM "development_narratives"`):
			if strings.Contains(query, `JOIN books b`) {
				now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
				return []string{"id", "school_id", "student_id", "book_id", "semester", "academic_year", "generated_text", "final_text", "status", "created_at"}, [][]driver.Value{
					{"dn-koku", schoolID, studentID, rootKokurikuler, int64(1), "2026/2027", "Narasi Kokurikuler", "Narasi Kokurikuler", models.NarrativeStatusGenerated, now.Add(time.Hour)},
					{"dn-agama", schoolID, studentID, rootAgama, int64(1), "2026/2027", "Narasi Agama", "Narasi Agama", models.NarrativeStatusGenerated, now},
				}, nil
			}
			return []string{"id"}, nil, nil
		default:
			return []string{}, nil, nil
		}
	}, func(_ context.Context, query string, args []interface{}) error {
		if strings.Contains(query, `INSERT INTO "development_narratives"`) {
			for _, a := range args {
				s := strArg(a)
				if s == rootAgama || s == rootKokurikuler {
					insertedBookOrder = append(insertedBookOrder, s)
				}
			}
		}
		return nil
	})

	repo := NewDevelopmentNarrativeRepository(db)

	t.Run("Generate sorts rootIDs by computeBookTreeOrder (order_no asc)", func(t *testing.T) {
		insertedBookOrder = nil
		body := `{"student_id":"` + studentID + `","academic_year":"2026/2027","semester":1}`
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/development-narratives/generate", strings.NewReader(body))
		c.Request.Header.Set("Content-Type", "application/json")
		c.Set("role", "admin")
		c.Set("school_id", &schoolID)

		repo.Generate(c)
		assert.Equal(t, http.StatusOK, w.Code, w.Body.String())

		var resp struct {
			Data []models.DevelopmentNarrative `json:"data"`
		}
		assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		if assert.Len(t, resp.Data, 2) {
			assert.Equal(t, rootKokurikuler, resp.Data[0].BookID, "Kokurikuler (order_no=0) must be generated first")
			assert.Equal(t, rootAgama, resp.Data[1].BookID, "Nilai Agama (order_no=1) must be generated second")
		}
		assert.Equal(t, []string{rootKokurikuler, rootAgama}, insertedBookOrder)
	})

	t.Run("List orders by b.order_no asc, b.created_at asc, b.title asc", func(t *testing.T) {
		drv.mu.Lock()
		drv.queries = nil
		drv.mu.Unlock()

		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/development-narratives?student_id="+studentID+"&academic_year=2026/2027&semester=1", nil)
		c.Set("role", "admin")
		c.Set("school_id", &schoolID)

		repo.List(c)
		assert.Equal(t, http.StatusOK, w.Code, w.Body.String())

		var listSQL string
		drv.mu.Lock()
		for _, q := range drv.queries {
			if strings.Contains(q.SQL, `FROM "development_narratives"`) && strings.Contains(q.SQL, `JOIN books b`) {
				listSQL = q.SQL
				break
			}
		}
		drv.mu.Unlock()
		assert.Contains(t, listSQL, "b.order_no asc, b.created_at asc, b.title asc")

		var resp struct {
			Data []models.DevelopmentNarrative `json:"data"`
		}
		assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		if assert.Len(t, resp.Data, 2) {
			assert.Equal(t, rootKokurikuler, resp.Data[0].BookID)
			assert.Equal(t, rootAgama, resp.Data[1].BookID)
		}
	})
}

func TestUnifiedNarrativeComposer_OneParagraphPerTierAndLargeTier(t *testing.T) {
	t.Run("BSB and BSH produce exactly 2 paragraphs and append notes cleanly", func(t *testing.T) {
		inputs := []narrativeIndicatorInput{
			{
				TreeOrder:     2,
				ParentSubject: "1. Nilai Agama dan Budi Pekerti",
				Subject:       "B.1.1.2. Anak terbiasa berdoa",
				NodeType:      "indicator",
				RawScore:      "BSH",
				Notes:         "Terus pertahankan semangatnya",
			},
			{
				TreeOrder:     1,
				ParentSubject: "1. Nilai Agama dan Budi Pekerti",
				Subject:       "B.1.1.1. Anak mengenal ciptaan Allah",
				NodeType:      "indicator",
				RawScore:      "BSB",
			},
		}
		got := composeUnifiedNarrative("1. Nilai Agama dan Budi Pekerti", "Alya", inputs)
		paragraphs := strings.Split(got, "\n")
		assert.Len(t, paragraphs, 2, "must emit exactly 1 paragraph per tier: %q", got)
		assert.True(t, strings.HasPrefix(paragraphs[0], "Pada elemen Nilai Agama dan Budi Pekerti, Ananda Alya "))
		assert.NotContains(t, paragraphs[1], "Pada elemen ", "subsequent tier paragraph must use transition, never repeat Pada elemen")
		assert.True(t, strings.HasSuffix(paragraphs[1], "Terus pertahankan semangatnya."))
	})

	t.Run("5+ indicators in a single tier stay in 1 paragraph split into 2 sentences", func(t *testing.T) {
		inputs := make([]narrativeIndicatorInput, 0, 6)
		for i := 1; i <= 6; i++ {
			inputs = append(inputs, narrativeIndicatorInput{
				TreeOrder:     i,
				ParentSubject: "Jati Diri",
				Subject:       fmt.Sprintf("2.1.%d. Anak melakukan kebiasaan baik %d", i, i),
				NodeType:      "indicator",
				RawScore:      "BSB",
			})
		}
		got := composeUnifiedNarrative("Jati Diri", "Budi", inputs)
		assert.NotContains(t, got, "\n", "single tier with 6 indicators must NOT emit newline")
		assert.Contains(t, got, "Pada elemen Jati Diri, Ananda Budi telah berkembang sangat baik dalam ")
		assert.Contains(t, got, "Di samping itu, Ananda juga menunjukkan perkembangan sangat baik dalam ")
	})

	t.Run("numeric scale via AssessmentType maps cleanly to tiers", func(t *testing.T) {
		minV, maxV := 0.0, 100.0
		at := &models.AssessmentType{InputType: "number", MinScore: &minV, MaxScore: &maxV}
		inputs := []narrativeIndicatorInput{
			{TreeOrder: 1, ParentSubject: "Literasi", Subject: "3.1.1. Membaca gambar", NodeType: "indicator", RawScore: "90", AssessmentType: at},
			{TreeOrder: 2, ParentSubject: "Literasi", Subject: "3.1.2. Menulis huruf", NodeType: "indicator", RawScore: "75", AssessmentType: at},
		}
		got := composeUnifiedNarrative("Literasi", "Siti", inputs)
		paragraphs := strings.Split(got, "\n")
		assert.Len(t, paragraphs, 2)
		assert.Contains(t, paragraphs[0], "sangat baik")
		assert.Contains(t, paragraphs[1], "sesuai harapan")
	})

	t.Run("isNarrativeEligibleRoot handles non-element node_type and table layouts", func(t *testing.T) {
		assert.True(t, isNarrativeEligibleRoot(
			models.Book{Category: "local_content", NodeType: "subject"},
			&models.AssessmentType{ReportLayout: "narrative_evidence"},
		))
		assert.False(t, isNarrativeEligibleRoot(
			models.Book{Category: "foundation_element", NodeType: "element"},
			&models.AssessmentType{ReportLayout: "matrix_checklist"},
		))
		assert.False(t, isNarrativeEligibleRoot(
			models.Book{Category: "foundation_element", NodeType: "element"},
			&models.AssessmentType{ReportLayout: "numeric_table"},
		))
		assert.True(t, isNarrativeEligibleRoot(
			models.Book{Category: "foundation_element", NodeType: "element"},
			nil,
		))
	})
}

func TestDevelopmentNarratives_GenerateListAndReportViewParity(t *testing.T) {
	gin.SetMode(gin.TestMode)

	schoolID := "11111111-1111-1111-1111-111111111111"
	classID := "22222222-0000-0000-0000-000000000001"
	studentID := "33333333-0000-0000-0000-000000000001"
	atNarID := "44444444-0000-0000-0000-000000000001"
	atMatID := "44444444-0000-0000-0000-000000000002"

	rootLiterasi := "55550001-0000-0000-0000-000000000001" // node_type: "subject" + narrative_evidence
	leafLit1 := "55550001-0000-0000-0000-000000000002"     // mapped BSB
	leafLit2 := "55550001-0000-0000-0000-000000000003"     // unmapped BSH
	rootMatrix := "55550002-0000-0000-0000-000000000001"   // matrix_checklist (excluded)
	leafMatrix := "55550002-0000-0000-0000-000000000002"

	var savedGeneratedText string
	var includeSavedNarrative bool

	db, _ := openRWScriptedGormDB(t, func(_ context.Context, query string, args []interface{}) ([]string, [][]driver.Value, error) {
		switch {
		case strings.Contains(query, `FROM "report_cards"`):
			return []string{"id"}, nil, nil
		case strings.Contains(query, `FROM "schools"`):
			return []string{"id", "name"}, [][]driver.Value{{schoolID, "TK Parity"}}, nil
		case strings.Contains(query, `FROM "classes"`):
			return []string{"id", "school_id", "name"}, [][]driver.Value{{classID, schoolID, "Kelompok A"}}, nil
		case strings.Contains(query, `FROM "students"`):
			return []string{"id", "school_id", "class_id", "nama"}, [][]driver.Value{{studentID, schoolID, classID, "Raisya"}}, nil
		case strings.Contains(query, `FROM "student_enrollments"`):
			if strings.Contains(query, "DISTINCT student_enrollments.student_id") {
				return []string{"student_id"}, [][]driver.Value{{studentID}}, nil
			}
			return []string{"id", "school_id", "student_id", "class_id", "academic_year", "semester", "is_active"}, [][]driver.Value{
				{"enr1", schoolID, studentID, classID, "2026/2027", int64(1), true},
			}, nil
		case strings.Contains(query, `FROM "assessment_types"`):
			if containsArg(args, atMatID) && !containsArg(args, atNarID) {
				return []string{"id", "name", "input_type", "options", "report_layout"}, [][]driver.Value{
					{atMatID, "Checklist", "select", `["PERLU BIMBINGAN","MAMPU"]`, "matrix_checklist"},
				}, nil
			}
			if containsArg(args, atNarID) && !containsArg(args, atMatID) {
				return []string{"id", "name", "input_type", "options", "report_layout"}, [][]driver.Value{
					{atNarID, "Narasi", "select", `["BB","MB","BSH","BSB"]`, "narrative_evidence"},
				}, nil
			}
			return []string{"id", "name", "input_type", "options", "report_layout"}, [][]driver.Value{
				{atNarID, "Narasi", "select", `["BB","MB","BSH","BSB"]`, "narrative_evidence"},
				{atMatID, "Checklist", "select", `["PERLU BIMBINGAN","MAMPU"]`, "matrix_checklist"},
			}, nil
		case strings.Contains(query, `FROM "assessment_group_subjects"`):
			if strings.Contains(query, `"assessment_group_id"`) {
				return []string{"id", "assessment_group_id", "book_id"}, [][]driver.Value{
					{"ags1", "ag1", rootLiterasi},
					{"ags2", "ag1", leafLit1},
					{"ags3", "ag1", leafLit2},
					{"ags4", "ag1", rootMatrix},
					{"ags5", "ag1", leafMatrix},
				}, nil
			}
			return []string{"book_id"}, [][]driver.Value{
				{rootLiterasi}, {leafLit1}, {leafLit2}, {rootMatrix}, {leafMatrix},
			}, nil
		case strings.Contains(query, `FROM "assessment_groups"`):
			return []string{"id", "school_id", "class_id", "name"}, [][]driver.Value{{"ag1", schoolID, classID, "Penilaian"}}, nil
		case strings.Contains(query, `FROM "books"`):
			if strings.Contains(query, `"books"."parent_id"`) {
				return []string{"id", "school_id", "parent_id", "title"}, nil, nil
			}
			if strings.Contains(query, `WHERE id =`) || strings.Contains(query, `"books"."id" =`) {
				if containsArg(args, leafLit1) {
					return []string{"id", "school_id", "parent_id", "assessment_type_id", "title", "category", "node_type", "semester", "order_no", "report_visible"}, [][]driver.Value{
						{leafLit1, schoolID, rootLiterasi, atNarID, "3.1.1. Anak menceritakan cerita", "local_content", "indicator", int64(1), int64(1), true},
					}, nil
				}
				if containsArg(args, leafLit2) {
					return []string{"id", "school_id", "parent_id", "assessment_type_id", "title", "category", "node_type", "semester", "order_no", "report_visible"}, [][]driver.Value{
						{leafLit2, schoolID, rootLiterasi, atNarID, "3.1.2. Anak mengenal kosa kata baru", "local_content", "indicator", int64(1), int64(2), true},
					}, nil
				}
				if containsArg(args, rootLiterasi) {
					return []string{"id", "school_id", "parent_id", "assessment_type_id", "title", "category", "node_type", "semester", "order_no", "report_visible"}, [][]driver.Value{
						{rootLiterasi, schoolID, nil, atNarID, "3. Dasar Literasi", "local_content", "subject", int64(0), int64(1), true},
					}, nil
				}
			}
			if strings.Contains(query, "parent_id IS NULL") {
				return []string{"id", "school_id", "parent_id", "assessment_type_id", "title", "category", "node_type", "semester", "order_no", "report_visible"}, [][]driver.Value{
					{rootLiterasi, schoolID, nil, atNarID, "3. Dasar Literasi", "local_content", "subject", int64(0), int64(1), true},
					{rootMatrix, schoolID, nil, atMatID, "4. Matrix", "foundation_element", "element", int64(0), int64(2), true},
				}, nil
			}
			return []string{"id", "school_id", "parent_id", "assessment_type_id", "title", "category", "node_type", "semester", "order_no", "report_visible"}, [][]driver.Value{
				{rootLiterasi, schoolID, nil, atNarID, "3. Dasar Literasi", "local_content", "subject", int64(0), int64(1), true},
				{leafLit1, schoolID, rootLiterasi, atNarID, "3.1.1. Anak menceritakan cerita", "local_content", "indicator", int64(1), int64(1), true},
				{leafLit2, schoolID, rootLiterasi, atNarID, "3.1.2. Anak mengenal kosa kata baru", "local_content", "indicator", int64(1), int64(2), true},
				{rootMatrix, schoolID, nil, atMatID, "4. Matrix", "foundation_element", "element", int64(0), int64(2), true},
				{leafMatrix, schoolID, rootMatrix, atMatID, "4.1.1. Anak baris", "foundation_element", "indicator", int64(1), int64(1), true},
			}, nil
		case strings.Contains(query, `FROM "grades"`):
			return []string{"id", "school_id", "student_id", "book_id", "academic_year", "semester", "final_score", "notes"}, [][]driver.Value{
				{"g1", schoolID, studentID, leafLit1, "2026/2027", int64(1), "BSB", ""},
				{"g2", schoolID, studentID, leafLit2, "2026/2027", int64(1), "BSH", ""},
			}, nil
		case strings.Contains(query, `FROM "book_narrative_mappings"`):
			if containsArg(args, leafLit1) || !containsArg(args, leafLit2) {
				return []string{"id", "school_id", "subject_id", "assessment_type_id", "input_type", "option_value", "narrative"}, [][]driver.Value{
					{"m1", schoolID, leafLit1, atNarID, "select", "BSB", "narasi BSB"},
				}, nil
			}
			return []string{"id", "school_id", "subject_id", "assessment_type_id", "input_type", "option_value", "narrative"}, nil, nil
		case strings.Contains(query, `FROM "development_narratives"`):
			if includeSavedNarrative {
				return []string{"id", "school_id", "student_id", "book_id", "semester", "academic_year", "generated_text", "final_text", "status"}, [][]driver.Value{
					{"dn1", schoolID, studentID, rootLiterasi, int64(1), "2026/2027", savedGeneratedText, savedGeneratedText, models.NarrativeStatusGenerated},
				}, nil
			}
			return []string{"id"}, nil, nil
		case strings.Contains(query, `INSERT INTO "development_narratives"`):
			return []string{"id"}, [][]driver.Value{{"dn-gen-1"}}, nil
		case strings.Contains(query, `INSERT INTO "audit_logs"`):
			return []string{"id"}, [][]driver.Value{{"audit-1"}}, nil
		default:
			return []string{}, nil, nil
		}
	}, nil)

	narRepo := NewDevelopmentNarrativeRepository(db)
	repRepo := NewReportRepository(db)

	// 1. Generate (includes non-"element" node_type when report_layout == narrative_evidence, and mixes mapped + unmapped!)
	genW := httptest.NewRecorder()
	genC, _ := gin.CreateTestContext(genW)
	genC.Request = httptest.NewRequest(http.MethodPost, "/api/v1/development-narratives/generate",
		strings.NewReader(`{"student_id":"`+studentID+`","academic_year":"2026/2027","semester":1}`))
	genC.Request.Header.Set("Content-Type", "application/json")
	genC.Set("role", "admin")
	genC.Set("school_id", &schoolID)
	narRepo.Generate(genC)
	assert.Equal(t, http.StatusOK, genW.Code, genW.Body.String())

	var genResp struct {
		Data                []models.DevelopmentNarrative `json:"data"`
		GeneratedCount      int                           `json:"generated_count"`
		NeedsNarrativeCount int                           `json:"needs_narrative_count"`
	}
	assert.NoError(t, json.Unmarshal(genW.Body.Bytes(), &genResp))
	assert.Equal(t, 1, genResp.GeneratedCount)
	assert.Equal(t, 0, genResp.NeedsNarrativeCount)
	if assert.Len(t, genResp.Data, 1) {
		savedGeneratedText = genResp.Data[0].GeneratedText
		assert.Equal(t, models.NarrativeStatusGenerated, genResp.Data[0].Status)
		assert.Equal(t, savedGeneratedText, genResp.Data[0].FinalText)
		assert.Contains(t, savedGeneratedText, "menceritakan cerita (narasi BSB)")
		assert.Contains(t, savedGeneratedText, "mengenal kosa kata baru")
		assert.Len(t, strings.Split(savedGeneratedText, "\n"), 2, "BSB and BSH must produce 2 tier paragraphs")
	}

	// 2. GET /development-narratives?class_id=... returns active_elements & default_narratives matching Generate 100%
	listW := httptest.NewRecorder()
	listC, _ := gin.CreateTestContext(listW)
	listC.Request = httptest.NewRequest(http.MethodGet, "/api/v1/development-narratives?class_id="+classID+"&academic_year=2026/2027&semester=1", nil)
	listC.Set("role", "admin")
	listC.Set("school_id", &schoolID)
	narRepo.List(listC)
	assert.Equal(t, http.StatusOK, listW.Code, listW.Body.String())

	var listResp struct {
		Data              []models.DevelopmentNarrative    `json:"data"`
		ActiveElements    []activeNarrativeElement         `json:"active_elements"`
		DefaultNarratives map[string]map[string]string     `json:"default_narratives"`
	}
	assert.NoError(t, json.Unmarshal(listW.Body.Bytes(), &listResp))
	if assert.Len(t, listResp.ActiveElements, 1, "matrix_checklist root must be excluded from active_elements") {
		assert.Equal(t, rootLiterasi, listResp.ActiveElements[0].BookID)
	}
	assert.Equal(t, savedGeneratedText, listResp.DefaultNarratives[studentID][rootLiterasi], "default_narratives must match Generate 100%")

	// 3. buildReportView (without saved development_narratives row) must also match Generate 100%!
	repW := httptest.NewRecorder()
	repC, _ := gin.CreateTestContext(repW)
	repC.Request = httptest.NewRequest(http.MethodGet, "/api/v1/reports/students/"+studentID+"/preview?academic_year=2026/2027&semester=1", nil)
	repC.Set("role", "admin")
	repC.Set("school_id", &schoolID)
	view, status, err := repRepo.buildReportView(studentID, repC)
	assert.NoError(t, err)
	assert.Equal(t, http.StatusOK, status)
	if assert.Len(t, view.Narratives, 1) {
		assert.Equal(t, savedGeneratedText, view.Narratives[0].Text, "buildReportView auto-composed narrative must match Generate & default_narratives 100%")
	}
}

func TestDevelopmentNarratives_UpsertManualAndReportPreviewWithoutGrades(t *testing.T) {
	gin.SetMode(gin.TestMode)

	schoolID := "11111111-1111-1111-1111-111111111111"
	foreignSchoolID := "99999999-9999-9999-9999-999999999999"
	classID := "22222222-0000-0000-0000-000000000001"
	studentID := "33333333-0000-0000-0000-000000000001"
	foreignStudentID := "33333333-0000-0000-0000-000000000099"
	atNarID := "44444444-0000-0000-0000-000000000001"
	atMatID := "44444444-0000-0000-0000-000000000002"

	rootAgama := "66660001-0000-0000-0000-000000000001"
	childAgama := "66660001-0000-0000-0000-000000000002"
	rootMatrix := "66660002-0000-0000-0000-000000000001"
	childMatrix := "66660002-0000-0000-0000-000000000002"

	var finalized bool
	var existingRow *models.DevelopmentNarrative
	var auditActions []string

	db, _ := openRWScriptedGormDB(t, func(_ context.Context, query string, args []interface{}) ([]string, [][]driver.Value, error) {
		switch {
		case strings.Contains(query, `FROM "report_cards"`):
			if finalized {
				return []string{"id", "status"}, [][]driver.Value{{"rc1", string(models.ReportCardFinalized)}}, nil
			}
			return []string{"id"}, nil, nil
		case strings.Contains(query, `FROM "students"`):
			if containsArg(args, foreignStudentID) || containsArg(args, foreignSchoolID) {
				return []string{"id"}, nil, nil
			}
			return []string{"id", "school_id", "class_id", "nama"}, [][]driver.Value{{studentID, schoolID, classID, "Alya"}}, nil
		case strings.Contains(query, `FROM "student_enrollments"`):
			return []string{"id", "school_id", "student_id", "class_id", "academic_year", "semester", "is_active"}, [][]driver.Value{
				{"enr1", schoolID, studentID, classID, "2026/2027", int64(1), true},
			}, nil
		case strings.Contains(query, `FROM "assessment_types"`):
			return []string{"id", "name", "input_type", "options", "report_layout"}, [][]driver.Value{
				{atNarID, "Narasi", "select", `["BB","MB","BSH","BSB"]`, "narrative_evidence"},
				{atMatID, "Matrix", "select", `["MAMPU"]`, "matrix_checklist"},
			}, nil
		case strings.Contains(query, `FROM "assessment_group_subjects"`):
			return []string{"book_id"}, [][]driver.Value{
				{rootAgama}, {childAgama}, {rootMatrix}, {childMatrix},
			}, nil
		case strings.Contains(query, `FROM "books"`):
			if containsArg(args, rootAgama) && strings.Contains(query, `"books"."id" IN`) {
				return []string{"id", "school_id", "title"}, [][]driver.Value{{rootAgama, schoolID, "1. Nilai Agama"}}, nil
			}
			return []string{"id", "school_id", "parent_id", "assessment_type_id", "title", "category", "node_type", "semester", "order_no", "report_visible"}, [][]driver.Value{
				{rootAgama, schoolID, nil, atNarID, "1. Nilai Agama", "foundation_element", "element", int64(0), int64(1), true},
				{childAgama, schoolID, rootAgama, atNarID, "1.1.1. Anak berdoa", "foundation_element", "indicator", int64(1), int64(1), true},
				{rootMatrix, schoolID, nil, atMatID, "2. Matrix", "foundation_element", "element", int64(0), int64(2), true},
				{childMatrix, schoolID, rootMatrix, atMatID, "2.1.1. Anak tertib", "foundation_element", "indicator", int64(1), int64(1), true},
			}, nil
		case strings.Contains(query, `FROM "grades"`):
			// Zero grades!
			return []string{"id"}, nil, nil
		case strings.Contains(query, `FROM "development_narratives"`):
			if existingRow != nil {
				return []string{"id", "school_id", "student_id", "book_id", "semester", "academic_year", "generated_text", "final_text", "manually_edited", "status"}, [][]driver.Value{
					{existingRow.ID, schoolID, existingRow.StudentID, existingRow.BookID, int64(existingRow.Semester), existingRow.AcademicYear, existingRow.GeneratedText, existingRow.FinalText, existingRow.ManuallyEdited, existingRow.Status},
				}, nil
			}
			return []string{"id"}, nil, nil
		case strings.Contains(query, `INSERT INTO "development_narratives"`):
			return []string{"id"}, [][]driver.Value{{"dn-manual-1"}}, nil
		case strings.Contains(query, `INSERT INTO "audit_logs"`):
			for _, a := range args {
				s := strArg(a)
				if strings.HasPrefix(s, "narrative_") {
					auditActions = append(auditActions, s)
				}
			}
			return []string{"id"}, [][]driver.Value{{"audit-1"}}, nil
		default:
			return []string{}, nil, nil
		}
	}, func(_ context.Context, query string, args []interface{}) error {
		if strings.Contains(query, `INSERT INTO "audit_logs"`) {
			for _, a := range args {
				s := strArg(a)
				if strings.HasPrefix(s, "narrative_") {
					auditActions = append(auditActions, s)
				}
			}
		}
		return nil
	})

	narRepo := NewDevelopmentNarrativeRepository(db)
	repRepo := NewReportRepository(db)

	callManual := func(body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPut, "/api/v1/development-narratives/manual", strings.NewReader(body))
		c.Request.Header.Set("Content-Type", "application/json")
		c.Set("role", "admin")
		c.Set("school_id", &schoolID)
		narRepo.UpsertManual(c)
		return w
	}

	t.Run("rejects empty final_text when no row exists with 400", func(t *testing.T) {
		existingRow = nil
		w := callManual(`{"student_id":"` + studentID + `","book_id":"` + rootAgama + `","academic_year":"2026/2027","semester":1,"final_text":"   "}`)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("creates manual narrative without prior grades and resolves child book_id to root", func(t *testing.T) {
		existingRow = nil
		auditActions = nil
		w := callManual(`{"student_id":"` + studentID + `","book_id":"` + childAgama + `","academic_year":"2026/2027","semester":1,"final_text":"  Narasi langsung dari guru.  "}`)
		assert.Equal(t, http.StatusOK, w.Code, w.Body.String())

		var resp struct {
			Data models.DevelopmentNarrative `json:"data"`
		}
		assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, rootAgama, resp.Data.BookID)
		assert.Equal(t, "Narasi langsung dari guru.", resp.Data.FinalText)
		assert.True(t, resp.Data.ManuallyEdited)
		assert.Equal(t, models.NarrativeStatusManual, resp.Data.Status)
		assert.Contains(t, auditActions, "narrative_created")
	})

	t.Run("updates existing manual narrative", func(t *testing.T) {
		existingRow = &models.DevelopmentNarrative{
			UUIDPrimaryKey: models.UUIDPrimaryKey{ID: "dn-manual-1"},
			StudentID:      studentID,
			BookID:         rootAgama,
			Semester:       1,
			AcademicYear:   "2026/2027",
			GeneratedText:  "Teks default.",
			FinalText:      "Narasi lama.",
			ManuallyEdited: true,
			Status:         models.NarrativeStatusManual,
		}
		auditActions = nil
		w := callManual(`{"student_id":"` + studentID + `","book_id":"` + rootAgama + `","academic_year":"2026/2027","semester":1,"final_text":"Narasi diperbarui."}`)
		assert.Equal(t, http.StatusOK, w.Code, w.Body.String())
		var resp struct {
			Data models.DevelopmentNarrative `json:"data"`
		}
		assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, "Narasi diperbarui.", resp.Data.FinalText)
		assert.Equal(t, models.NarrativeStatusManual, resp.Data.Status)
		assert.Contains(t, auditActions, "narrative_updated")
	})

	t.Run("empty final_text on existing row resets to GeneratedText with narrative_reset audit", func(t *testing.T) {
		existingRow = &models.DevelopmentNarrative{
			UUIDPrimaryKey: models.UUIDPrimaryKey{ID: "dn-manual-1"},
			StudentID:      studentID,
			BookID:         rootAgama,
			Semester:       1,
			AcademicYear:   "2026/2027",
			GeneratedText:  "Teks otomatis awal.",
			FinalText:      "Narasi diperbarui.",
			ManuallyEdited: true,
			Status:         models.NarrativeStatusManual,
		}
		auditActions = nil
		w := callManual(`{"student_id":"` + studentID + `","book_id":"` + rootAgama + `","academic_year":"2026/2027","semester":1,"final_text":""}`)
		assert.Equal(t, http.StatusOK, w.Code, w.Body.String())
		var resp struct {
			Data models.DevelopmentNarrative `json:"data"`
		}
		assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, "Teks otomatis awal.", resp.Data.FinalText)
		assert.False(t, resp.Data.ManuallyEdited)
		assert.Equal(t, models.NarrativeStatusGenerated, resp.Data.Status)
		assert.Contains(t, auditActions, "narrative_reset")
	})

	t.Run("rejects table-layout root and cross-tenant student", func(t *testing.T) {
		existingRow = nil
		wTable := callManual(`{"student_id":"` + studentID + `","book_id":"` + rootMatrix + `","academic_year":"2026/2027","semester":1,"final_text":"Isi"}`)
		assert.Equal(t, http.StatusBadRequest, wTable.Code)

		wCross := callManual(`{"student_id":"` + foreignStudentID + `","book_id":"` + rootAgama + `","academic_year":"2026/2027","semester":1,"final_text":"Isi"}`)
		assert.Equal(t, http.StatusNotFound, wCross.Code)
	})

	t.Run("returns 423 Locked when report card finalized", func(t *testing.T) {
		finalized = true
		defer func() { finalized = false }()
		w := callManual(`{"student_id":"` + studentID + `","book_id":"` + rootAgama + `","academic_year":"2026/2027","semester":1,"final_text":"Isi"}`)
		assert.Equal(t, http.StatusLocked, w.Code)
	})

	t.Run("buildReportView allows preview when 0 grades but manual narrative exists", func(t *testing.T) {
		existingRow = &models.DevelopmentNarrative{
			UUIDPrimaryKey: models.UUIDPrimaryKey{ID: "dn-manual-1"},
			StudentID:      studentID,
			BookID:         rootAgama,
			Semester:       1,
			AcademicYear:   "2026/2027",
			FinalText:      "Narasi manual tanpa nilai.",
			ManuallyEdited: true,
			Status:         models.NarrativeStatusManual,
		}
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/reports/students/"+studentID+"/preview?academic_year=2026/2027&semester=1", nil)
		c.Set("role", "admin")
		c.Set("school_id", &schoolID)

		view, status, err := repRepo.buildReportView(studentID, c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, status)
		if assert.Len(t, view.Narratives, 1) {
			assert.Equal(t, "Narasi manual tanpa nilai.", view.Narratives[0].Text)
		}
	})
}
