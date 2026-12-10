package api

import (
	"context"
	"database/sql/driver"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
)

func TestReportSummary_ReadinessParityHealthNarrativesAndPartialGrades(t *testing.T) {
	gin.SetMode(gin.TestMode)

	schoolID := "11111111-1111-1111-1111-111111111111"
	classA := "22222222-0000-0000-0000-000000000001"
	classB := "22222222-0000-0000-0000-000000000002"

	// Class A:
	//   sReady: 2/2 grades, health, attendance, note, narrative (via graded indicators &/or narrative row), ZERO evidence -> READY (100%)
	//   sPartialGrade: 1/2 grades (+ unassigned leaf!), health, attendance, note, narrative -> NOT ready (has_grades=false, 80%)
	//   sMissingHealth: 2/2 grades, attendance, note, narrative, NO health -> NOT ready (has_health=false, 80%)
	// Class B:
	//   sNoNarrativeNoGrades: 0/2 grades, health, attendance, note, NO narrative -> NOT ready (has_narratives=false, 60%)
	sReady := "aaaaaaaa-0000-0000-0000-000000000001"
	sPartialGrade := "aaaaaaaa-0000-0000-0000-000000000002"
	sMissingHealth := "aaaaaaaa-0000-0000-0000-000000000003"
	sNoNarrativeNoGrades := "aaaaaaaa-0000-0000-0000-000000000004"

	elemID := "eeeeeeee-0000-0000-0000-000000000001"
	leaf1 := "bbbbbbbb-0000-0000-0000-000000000001"
	leaf2 := "bbbbbbbb-0000-0000-0000-000000000002"
	unassignedLeaf := "bbbbbbbb-0000-0000-0000-000000000099"

	db, drv := openScriptedGormDB(t, func(_ context.Context, query string, args []interface{}) ([]string, [][]driver.Value, error) {
		switch {
		case strings.Contains(query, `FROM "classes"`):
			return []string{"id", "school_id", "name", "level"}, [][]driver.Value{
				{classA, schoolID, "Kelompok A1", "TK-A"},
				{classB, schoolID, "Kelompok B1", "TK-B"},
			}, nil
		case strings.Contains(query, `FROM "books"`):
			return []string{"id", "school_id", "parent_id", "title", "category", "node_type", "semester", "report_visible"}, [][]driver.Value{
				{elemID, schoolID, nil, "Nilai Agama", "foundation_element", "element", int64(0), true},
				{leaf1, schoolID, elemID, "Berdoa", "foundation_element", "indicator", int64(1), true},
				{leaf2, schoolID, elemID, "Berbagi", "foundation_element", "indicator", int64(1), true},
				{unassignedLeaf, schoolID, elemID, "Ekstra", "foundation_element", "indicator", int64(1), true},
			}, nil
		case strings.Contains(query, `FROM "assessment_group_subjects"`):
			return []string{"class_id", "book_id"}, [][]driver.Value{
				{classA, elemID},
				{classA, leaf1},
				{classA, leaf2},
				{classB, elemID},
				{classB, leaf1},
				{classB, leaf2},
			}, nil
		case strings.Contains(query, `FROM "student_enrollments"`):
			return []string{"id", "school_id", "student_id", "class_id", "academic_year", "semester", "is_active"}, [][]driver.Value{
				{"e1", schoolID, sReady, classA, "2026/2027", int64(1), true},
				{"e2", schoolID, sPartialGrade, classA, "2026/2027", int64(1), true},
				{"e3", schoolID, sMissingHealth, classA, "2026/2027", int64(1), true},
				{"e4", schoolID, sNoNarrativeNoGrades, classB, "2026/2027", int64(1), true},
			}, nil
		case strings.Contains(query, `FROM "students"`):
			return []string{"id", "nama", "nisn", "class_id", "school_id"}, [][]driver.Value{
				{sReady, "Siswa Siap", "001", classA, schoolID},
				{sPartialGrade, "Siswa Parsial", "002", classA, schoolID},
				{sMissingHealth, "Siswa Tanpa Kesehatan", "003", classA, schoolID},
				{sNoNarrativeNoGrades, "Siswa Tanpa Narasi", "004", classB, schoolID},
			}, nil
		case strings.Contains(query, `FROM "grades"`):
			return []string{"student_id", "book_id"}, [][]driver.Value{
				{sReady, leaf1},
				{sReady, leaf2},
				{sPartialGrade, leaf1},
				{sPartialGrade, unassignedLeaf}, // unassigned leaf must NOT count!
				{sMissingHealth, leaf1},
				{sMissingHealth, leaf2},
			}, nil
		case strings.Contains(query, `FROM "student_health_examinations"`):
			return []string{"student_id"}, [][]driver.Value{
				{sReady},
				{sPartialGrade},
				{sNoNarrativeNoGrades},
			}, nil
		case strings.Contains(query, `FROM "attendances"`):
			return []string{"student_id"}, [][]driver.Value{
				{sReady},
				{sPartialGrade},
				{sMissingHealth},
				{sNoNarrativeNoGrades},
			}, nil
		case strings.Contains(query, `FROM "report_notes"`):
			return []string{"student_id"}, [][]driver.Value{
				{sReady},
				{sPartialGrade},
				{sMissingHealth},
				{sNoNarrativeNoGrades},
			}, nil
		case strings.Contains(query, `FROM "development_narratives"`):
			return []string{"student_id", "count"}, [][]driver.Value{
				{sReady, int64(1)},
				{sPartialGrade, int64(1)},
				{sMissingHealth, int64(1)},
			}, nil
		case strings.Contains(query, `FROM "report_cards"`):
			return []string{"student_id"}, [][]driver.Value{{sReady}}, nil
		default:
			return []string{}, nil, nil
		}
	})

	repo := NewReportSummaryRepository(db)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/reports/summary?academic_year=2026/2027&semester=1", nil)
	c.Set("role", "admin")
	c.Set("school_id", &schoolID)

	repo.Summary(c)
	assert.Equal(t, http.StatusOK, w.Code, w.Body.String())

	var resp struct {
		Data reportSummaryResponse `json:"data"`
	}
	assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))

	assert.Equal(t, 4, resp.Data.Totals["students"])
	assert.Equal(t, 1, resp.Data.Totals["ready_students"])
	assert.Equal(t, 1, resp.Data.Totals["finalized_students"])
	assert.Equal(t, 2, resp.Data.Totals["classes"])

	byStudent := map[string]reportSummaryStudentItem{}
	for _, st := range resp.Data.Students {
		byStudent[st.StudentID] = st
	}

	// sReady: all 5 checks true, zero evidence -> 100% ready
	rdy := byStudent[sReady]
	assert.True(t, rdy.HasGrades)
	assert.Equal(t, 2, rdy.CompletedGrades)
	assert.Equal(t, 2, rdy.RequiredGrades)
	assert.True(t, rdy.HasHealth)
	assert.True(t, rdy.HasAttendance)
	assert.True(t, rdy.HasReportNote)
	assert.True(t, rdy.HasNarratives)
	assert.True(t, rdy.Finalized)
	assert.Equal(t, 100, rdy.CompletenessPct)

	// sPartialGrade: 1/2 required grades -> HasGrades=false, 4/5 checks = 80%
	part := byStudent[sPartialGrade]
	assert.False(t, part.HasGrades)
	assert.Equal(t, 1, part.CompletedGrades)
	assert.Equal(t, 2, part.RequiredGrades)
	assert.True(t, part.HasHealth)
	assert.True(t, part.HasAttendance)
	assert.True(t, part.HasReportNote)
	assert.True(t, part.HasNarratives)
	assert.Equal(t, 80, part.CompletenessPct)

	// sMissingHealth: 2/2 grades but missing health -> HasHealth=false, 4/5 checks = 80%
	noHealth := byStudent[sMissingHealth]
	assert.True(t, noHealth.HasGrades)
	assert.False(t, noHealth.HasHealth)
	assert.True(t, noHealth.HasAttendance)
	assert.True(t, noHealth.HasReportNote)
	assert.True(t, noHealth.HasNarratives)
	assert.Equal(t, 80, noHealth.CompletenessPct)

	// sNoNarrativeNoGrades: 0 grades & 0 narratives -> HasNarratives=false, 3/5 checks = 60%
	noNar := byStudent[sNoNarrativeNoGrades]
	assert.False(t, noNar.HasGrades)
	assert.Equal(t, 0, noNar.CompletedGrades)
	assert.Equal(t, 2, noNar.RequiredGrades)
	assert.True(t, noNar.HasHealth)
	assert.True(t, noNar.HasAttendance)
	assert.True(t, noNar.HasReportNote)
	assert.False(t, noNar.HasNarratives)
	assert.Equal(t, 60, noNar.CompletenessPct)

	byClass := map[string]reportSummaryClassItem{}
	for _, cls := range resp.Data.Classes {
		byClass[cls.ClassID] = cls
	}
	assert.Equal(t, 3, byClass[classA].TotalStudents)
	assert.Equal(t, 1, byClass[classA].ReadyStudents)
	assert.Equal(t, 1, byClass[classA].FinalizedStudents)
	assert.Equal(t, 33, byClass[classA].CompletenessPct)

	assert.Equal(t, 1, byClass[classB].TotalStudents)
	assert.Equal(t, 0, byClass[classB].ReadyStudents)
	assert.Equal(t, 0, byClass[classB].CompletenessPct)

	// Verify backward-compatible + additive JSON keys directly
	var rawMap struct {
		Data struct {
			Classes  []map[string]interface{} `json:"classes"`
			Students []map[string]interface{} `json:"students"`
		} `json:"data"`
	}
	assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &rawMap))
	for _, stMap := range rawMap.Data.Students {
		for _, k := range []string{
			"student_id", "student_name", "class_id", "class_name",
			"has_grades", "completed_grades", "required_grades",
			"has_health", "has_attendance", "has_report_note", "has_narratives",
			"finalized", "completeness_pct",
		} {
			assert.Contains(t, stMap, k)
		}
	}
	for _, clsMap := range rawMap.Data.Classes {
		for _, k := range []string{
			"class_id", "class_name", "level",
			"total_students", "ready_students", "finalized_students", "completeness_pct",
		} {
			assert.Contains(t, clsMap, k)
		}
	}

	// Verify O(1) constant query count (at most 1 query per table, zero N+1)
	tableHits := map[string]int{}
	for _, q := range drv.snapshotQueries() {
		for _, tbl := range []string{
			"classes", "books", "assessment_group_subjects",
			"student_enrollments", "students", "grades",
			"student_health_examinations", "attendances", "report_notes",
			"development_narratives", "report_cards",
		} {
			if strings.Contains(q.SQL, `FROM "`+tbl+`"`) {
				tableHits[tbl]++
			}
		}
		assert.NotContains(t, q.SQL, `FROM "student_evidences"`, "evidence is non-blocking and must not be queried")
	}
	for tbl, count := range tableHits {
		assert.Equal(t, 1, count, "expected exactly 1 query for table %s, got %d", tbl, count)
	}
}

func TestReportSummary_TenantScopingAndTeacherIsolation(t *testing.T) {
	gin.SetMode(gin.TestMode)

	schoolB := "99999999-9999-9999-9999-999999999999"
	teacherID := "33333333-0000-0000-0000-000000000001"
	classB := "22222222-0000-0000-0000-000000000099"
	sB := "aaaaaaaa-0000-0000-0000-000000000099"
	leafB := "bbbbbbbb-0000-0000-0000-000000000098"

	t.Run("super_admin ?school_id= binds schoolB on every query", func(t *testing.T) {
		db, drv := openScriptedGormDB(t, func(_ context.Context, query string, args []interface{}) ([]string, [][]driver.Value, error) {
			switch {
			case strings.Contains(query, `FROM "classes"`):
				return []string{"id", "school_id", "name", "level"}, [][]driver.Value{
					{classB, schoolB, "Kelompok B", "TK-B"},
				}, nil
			case strings.Contains(query, `FROM "books"`):
				return []string{"id", "school_id", "parent_id", "title", "category", "node_type", "semester", "report_visible"}, [][]driver.Value{
					{leafB, schoolB, nil, "Mandiri", "foundation_element", "indicator", int64(1), true},
				}, nil
			case strings.Contains(query, `FROM "assessment_group_subjects"`):
				return []string{"class_id", "book_id"}, [][]driver.Value{{classB, leafB}}, nil
			case strings.Contains(query, `FROM "student_enrollments"`):
				return []string{"id", "school_id", "student_id", "class_id", "academic_year", "semester", "is_active"}, [][]driver.Value{
					{"eB", schoolB, sB, classB, "2026/2027", int64(1), true},
				}, nil
			case strings.Contains(query, `FROM "students"`):
				return []string{"id", "nama", "nisn", "class_id", "school_id"}, [][]driver.Value{
					{sB, "Siswa B", "999", classB, schoolB},
				}, nil
			default:
				return []string{}, nil, nil
			}
		})

		repo := NewReportSummaryRepository(db)
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/reports/summary?academic_year=2026/2027&semester=1&school_id="+schoolB, nil)
		c.Set("role", "super_admin")

		repo.Summary(c)
		assert.Equal(t, http.StatusOK, w.Code)

		for _, q := range drv.snapshotQueries() {
			assert.True(t, containsArg(q.Args, schoolB), "super_admin scoped query must bind schoolB: %s", q.SQL)
		}
	})

	t.Run("non-homeroom guru short-circuits cleanly with zero enrollment/grade queries", func(t *testing.T) {
		db, drv := openScriptedGormDB(t, func(_ context.Context, query string, args []interface{}) ([]string, [][]driver.Value, error) {
			switch {
			case strings.Contains(query, `FROM "users"`):
				return []string{"id", "username", "school_id"}, [][]driver.Value{
					{teacherID, "guru.pendamping", schoolB},
				}, nil
			case strings.Contains(query, `FROM "classes"`):
				assert.Contains(t, query, "homeroom_teacher_id =")
				assert.True(t, containsArg(args, teacherID))
				return []string{"id", "school_id", "name", "level"}, [][]driver.Value{}, nil
			default:
				return []string{}, nil, nil
			}
		})

		repo := NewReportSummaryRepository(db)
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/reports/summary?academic_year=2026/2027&semester=1", nil)
		c.Set("role", "guru")
		c.Set("username", "guru.pendamping")
		c.Set("school_id", &schoolB)

		repo.Summary(c)
		assert.Equal(t, http.StatusOK, w.Code)

		var resp struct {
			Data reportSummaryResponse `json:"data"`
		}
		assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Empty(t, resp.Data.Classes)
		assert.Empty(t, resp.Data.Students)
		assert.Equal(t, 0, resp.Data.Totals["students"])

		for _, q := range drv.snapshotQueries() {
			assert.NotContains(t, q.SQL, `FROM "student_enrollments"`)
			assert.NotContains(t, q.SQL, `FROM "grades"`)
			assert.NotContains(t, q.SQL, `FROM "student_health_examinations"`)
		}
	})
}
