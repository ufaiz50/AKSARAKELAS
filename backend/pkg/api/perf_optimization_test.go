package api

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/models"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

type recordedQuery struct {
	SQL  string
	Args []interface{}
}

type sqlQueryResponder func(ctx context.Context, query string, args []interface{}) ([]string, [][]driver.Value, error)

type scriptedSQLDriver struct {
	mu        sync.Mutex
	queries   []recordedQuery
	responder sqlQueryResponder
}

func (d *scriptedSQLDriver) record(query string, args []interface{}) {
	d.mu.Lock()
	defer d.mu.Unlock()
	copied := append([]interface{}(nil), args...)
	d.queries = append(d.queries, recordedQuery{SQL: query, Args: copied})
}

func (d *scriptedSQLDriver) snapshotQueries() []recordedQuery {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := make([]recordedQuery, len(d.queries))
	copy(out, d.queries)
	return out
}

func (d *scriptedSQLDriver) resetQueries() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.queries = nil
}

func (d *scriptedSQLDriver) Connect(context.Context) (driver.Conn, error) {
	return &scriptedSQLConn{drv: d}, nil
}

func (d *scriptedSQLDriver) Driver() driver.Driver { return d }

func (d *scriptedSQLDriver) Open(string) (driver.Conn, error) {
	return &scriptedSQLConn{drv: d}, nil
}

type scriptedSQLConn struct{ drv *scriptedSQLDriver }

func (c *scriptedSQLConn) Prepare(string) (driver.Stmt, error) { return nil, fmt.Errorf("not used") }
func (c *scriptedSQLConn) Close() error                        { return nil }
func (c *scriptedSQLConn) Begin() (driver.Tx, error)           { return nil, fmt.Errorf("not used") }

func (c *scriptedSQLConn) QueryContext(ctx context.Context, query string, namedArgs []driver.NamedValue) (driver.Rows, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	args := make([]interface{}, len(namedArgs))
	for i, nv := range namedArgs {
		args[i] = nv.Value
	}
	c.drv.record(query, args)
	cols, rows, err := c.drv.responder(ctx, query, args)
	if err != nil {
		return nil, err
	}
	return &sliceDriverRows{cols: cols, rows: rows}, nil
}

type sliceDriverRows struct {
	cols []string
	rows [][]driver.Value
	idx  int
}

func (r *sliceDriverRows) Columns() []string { return r.cols }
func (r *sliceDriverRows) Close() error      { return nil }
func (r *sliceDriverRows) Next(dest []driver.Value) error {
	if r.idx >= len(r.rows) {
		return io.EOF
	}
	copy(dest, r.rows[r.idx])
	r.idx++
	return nil
}

func openScriptedGormDB(t *testing.T, responder sqlQueryResponder) (*database.GormDatabase, *scriptedSQLDriver) {
	t.Helper()
	drv := &scriptedSQLDriver{responder: responder}
	sqlDB := sql.OpenDB(drv)
	t.Cleanup(func() { _ = sqlDB.Close() })

	gdb, err := gorm.Open(postgres.New(postgres.Config{
		Conn:                 sqlDB,
		PreferSimpleProtocol: true,
	}), &gorm.Config{
		DisableAutomaticPing: true,
	})
	assert.NoError(t, err)
	return &database.GormDatabase{DB: gdb}, drv
}

func strPtr(s string) *string { return &s }

func strArg(v interface{}) string {
	switch x := v.(type) {
	case string:
		return x
	case []byte:
		return string(x)
	default:
		return fmt.Sprintf("%v", x)
	}
}

func containsArg(args []interface{}, target string) bool {
	for _, a := range args {
		if strArg(a) == target {
			return true
		}
	}
	return false
}

// -----------------------------------------------------------------------------
// 1. GradeCompleteness: single aggregated query + parity (0, partial, complete, duplicate book)
// -----------------------------------------------------------------------------
func TestPerf_GradeCompleteness_AggregatedQueryParityAndCancellation(t *testing.T) {
	gin.SetMode(gin.TestMode)

	schoolID := "11111111-1111-1111-1111-111111111111"
	classID := "22222222-2222-2222-2222-222222222222"
	sZero := "aaaaaaaa-0000-0000-0000-000000000001"
	sPartial := "aaaaaaaa-0000-0000-0000-000000000002"
	sComplete := "aaaaaaaa-0000-0000-0000-000000000003"
	b1 := "bbbbbbbb-0000-0000-0000-000000000001"
	b2 := "bbbbbbbb-0000-0000-0000-000000000002"
	b3 := "bbbbbbbb-0000-0000-0000-000000000003"

	// Simulated grades rows:
	// - sZero: one empty final_score row (must NOT count)
	// - sPartial: TWO rows for b1 (duplicate -> must count as 1!) + one row for b2 => completed=2/3
	// - sComplete: rows for b1, b2, b3 => completed=3/3
	gradesData := []models.Grade{
		{SchoolID: &schoolID, StudentID: sZero, BookID: b1, AcademicYear: "2026/2027", Semester: 1, FinalScore: ""},
		{SchoolID: &schoolID, StudentID: sPartial, BookID: b1, AcademicYear: "2026/2027", Semester: 1, FinalScore: "BSH"},
		{SchoolID: &schoolID, StudentID: sPartial, BookID: b1, AcademicYear: "2026/2027", Semester: 1, FinalScore: "BSB"},
		{SchoolID: &schoolID, StudentID: sPartial, BookID: b2, AcademicYear: "2026/2027", Semester: 1, FinalScore: "MB"},
		{SchoolID: &schoolID, StudentID: sComplete, BookID: b1, AcademicYear: "2026/2027", Semester: 1, FinalScore: "BSH"},
		{SchoolID: &schoolID, StudentID: sComplete, BookID: b2, AcademicYear: "2026/2027", Semester: 1, FinalScore: "BSH"},
		{SchoolID: &schoolID, StudentID: sComplete, BookID: b3, AcademicYear: "2026/2027", Semester: 1, FinalScore: "BSB"},
	}

	db, drv := openScriptedGormDB(t, func(_ context.Context, query string, args []interface{}) ([]string, [][]driver.Value, error) {
		switch {
		case strings.Contains(query, `FROM "classes"`):
			return []string{"id", "school_id"}, [][]driver.Value{
				{classID, schoolID},
			}, nil
		case strings.Contains(query, `FROM "books"`):
			return []string{"id", "school_id", "title", "node_type", "report_visible", "semester"}, [][]driver.Value{
				{b1, schoolID, "Indikator 1", "indicator", true, int64(1)},
				{b2, schoolID, "Indikator 2", "indicator", true, int64(1)},
				{b3, schoolID, "Indikator 3", "learning_objective", true, int64(0)},
			}, nil
		case strings.Contains(query, `FROM "student_enrollments"`):
			return []string{"id", "school_id", "student_id", "class_id", "academic_year", "semester", "is_active"}, [][]driver.Value{
				{"e1", schoolID, sZero, classID, "2026/2027", int64(1), true},
				{"e2", schoolID, sPartial, classID, "2026/2027", int64(1), true},
				{"e3", schoolID, sComplete, classID, "2026/2027", int64(1), true},
			}, nil
		case strings.Contains(query, `FROM "grades"`):
			// Simulate PostgreSQL GROUP BY student_id with COUNT(DISTINCT book_id) AND final_score != ''
			distinctByStudent := map[string]map[string]bool{}
			for _, g := range gradesData {
				if g.FinalScore == "" || !containsArg(args, g.StudentID) || !containsArg(args, g.BookID) {
					continue
				}
				if distinctByStudent[g.StudentID] == nil {
					distinctByStudent[g.StudentID] = map[string]bool{}
				}
				distinctByStudent[g.StudentID][g.BookID] = true
			}
			var rows [][]driver.Value
			for sid, books := range distinctByStudent {
				rows = append(rows, []driver.Value{sid, int64(len(books))})
			}
			return []string{"student_id", "completed"}, rows, nil
		default:
			return []string{}, nil, nil
		}
	})

	ctx := context.Background()
	repo := NewGradeRepository(db, &ctx)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/grades/completeness?class_id="+classID+"&academic_year=2026/2027&semester=1", nil)
	c.Set("role", "admin")
	c.Set("school_id", &schoolID)

	repo.GradeCompleteness(c)

	assert.Equal(t, http.StatusOK, w.Code)
	var body struct {
		RequiredIndicators int `json:"required_indicators"`
		Data               []struct {
			StudentID  string `json:"student_id"`
			Required   int    `json:"required"`
			Completed  int    `json:"completed"`
			Missing    int    `json:"missing"`
			IsComplete bool   `json:"is_complete"`
		} `json:"data"`
	}
	assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	assert.Equal(t, 3, body.RequiredIndicators)
	assert.Len(t, body.Data, 3)

	byStudent := map[string]struct {
		Required   int
		Completed  int
		Missing    int
		IsComplete bool
	}{}
	for _, item := range body.Data {
		byStudent[item.StudentID] = struct {
			Required   int
			Completed  int
			Missing    int
			IsComplete bool
		}{item.Required, item.Completed, item.Missing, item.IsComplete}
	}

	assert.Equal(t, 0, byStudent[sZero].Completed)
	assert.Equal(t, 3, byStudent[sZero].Missing)
	assert.False(t, byStudent[sZero].IsComplete)

	assert.Equal(t, 2, byStudent[sPartial].Completed, "duplicate grade for same book must be counted once")
	assert.Equal(t, 1, byStudent[sPartial].Missing)
	assert.False(t, byStudent[sPartial].IsComplete)

	assert.Equal(t, 3, byStudent[sComplete].Completed)
	assert.Equal(t, 0, byStudent[sComplete].Missing)
	assert.True(t, byStudent[sComplete].IsComplete)

	// Verify ONLY 1 grades query was issued (zero N×M loop) and it uses COUNT(DISTINCT book_id) + GROUP BY student_id.
	gradeQueries := 0
	for _, q := range drv.snapshotQueries() {
		if strings.Contains(q.SQL, `FROM "grades"`) {
			gradeQueries++
			assert.Contains(t, q.SQL, "COUNT(DISTINCT book_id)")
			assert.Contains(t, q.SQL, `GROUP BY "student_id"`)
			assert.Contains(t, q.SQL, "school_id =")
		}
	}
	assert.Equal(t, 1, gradeQueries, "expected exactly 1 aggregated query on grades")

	// Verify canceled request context aborts query instead of running to completion.
	drv.resetQueries()
	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	w2 := httptest.NewRecorder()
	c2, _ := gin.CreateTestContext(w2)
	c2.Request = httptest.NewRequest(http.MethodGet, "/api/v1/grades/completeness?class_id="+classID+"&academic_year=2026/2027&semester=1", nil).WithContext(canceledCtx)
	c2.Set("role", "admin")
	c2.Set("school_id", &schoolID)

	repo.GradeCompleteness(c2)
	assert.Equal(t, http.StatusInternalServerError, w2.Code)
	assert.Empty(t, drv.snapshotQueries(), "canceled context must abort before hitting DB")
}

// -----------------------------------------------------------------------------
// 2. ClassReportChecklist: aggregated queries parity + zero N×M queries + lightweight student preload
// -----------------------------------------------------------------------------
func TestPerf_ClassReportChecklist_AggregatedParityAndNoNPlusOne(t *testing.T) {
	gin.SetMode(gin.TestMode)

	schoolID := "11111111-1111-1111-1111-111111111111"
	classID := "22222222-2222-2222-2222-222222222222"
	sReady := "aaaaaaaa-1000-0000-0000-000000000001"
	sPartial := "aaaaaaaa-1000-0000-0000-000000000002"
	sEmpty := "aaaaaaaa-1000-0000-0000-000000000003"
	elemID := "eeeeeeee-0000-0000-0000-000000000001"
	b1 := "bbbbbbbb-1000-0000-0000-000000000001"
	b2 := "bbbbbbbb-1000-0000-0000-000000000002"

	db, drv := openScriptedGormDB(t, func(_ context.Context, query string, args []interface{}) ([]string, [][]driver.Value, error) {
		switch {
		case strings.Contains(query, `FROM "classes"`):
			return []string{"id", "school_id", "name"}, [][]driver.Value{{classID, schoolID, "Kelompok A"}}, nil
		case strings.Contains(query, `FROM "schools"`):
			return []string{"id", "name", "code", "npsn", "unit_type", "phone", "province", "postal_code", "foundation", "address", "principal_name", "report_place", "report_date"}, [][]driver.Value{
				{schoolID, "TK Muslimat NU", "TKMNU", "20358520", "TK", "0294123456", "Jawa Tengah", "51314", "Yayasan Muslimat NU", "Jl. Merdeka", "Kepala Sekolah", "Kendal", "2026-12-20"},
			}, nil
		case strings.Contains(query, `FROM "assessment_group_subjects"`):
			return []string{"book_id"}, [][]driver.Value{{elemID}, {b1}, {b2}}, nil
		case strings.Contains(query, `JOIN assessment_group_subjects`):
			return []string{"category"}, [][]driver.Value{{"foundation_element"}}, nil
		case strings.Contains(query, `FROM "books"`):
			return []string{"id", "school_id", "parent_id", "title", "category", "node_type", "semester", "report_visible"}, [][]driver.Value{
				{elemID, schoolID, nil, "Nilai Agama", "foundation_element", "element", int64(0), true},
				{b1, schoolID, elemID, "Berdoa", "foundation_element", "indicator", int64(1), true},
				{b2, schoolID, elemID, "Berbagi", "foundation_element", "indicator", int64(1), true},
			}, nil
		case strings.Contains(query, `FROM "student_enrollments"`):
			return []string{"id", "school_id", "student_id", "class_id", "academic_year", "semester", "is_active"}, [][]driver.Value{
				{"enr1", schoolID, sReady, classID, "2026/2027", int64(1), true},
				{"enr2", schoolID, sPartial, classID, "2026/2027", int64(1), true},
				{"enr3", schoolID, sEmpty, classID, "2026/2027", int64(1), true},
			}, nil
		case strings.Contains(query, `FROM "students"`):
			return []string{"id", "nama", "nisn", "class_id", "school_id"}, [][]driver.Value{
				{sReady, "Aisyah", "001", classID, schoolID},
				{sPartial, "Budi", "002", classID, schoolID},
				{sEmpty, "Citra", "003", classID, schoolID},
			}, nil
		case strings.Contains(query, `FROM "grades"`):
			// sReady has both b1 & b2; sPartial has only b1; sEmpty has 0.
			return []string{"student_id", "book_id"}, [][]driver.Value{
				{sReady, b1},
				{sReady, b2},
				{sPartial, b1},
			}, nil
		case strings.Contains(query, `FROM "attendances"`):
			return []string{"student_id"}, [][]driver.Value{{sReady}, {sPartial}}, nil
		case strings.Contains(query, `FROM "report_notes"`):
			return []string{"student_id"}, [][]driver.Value{{sReady}}, nil
		case strings.Contains(query, `FROM "student_health_examinations"`):
			return []string{"student_id"}, [][]driver.Value{{sReady}}, nil
		case strings.Contains(query, `FROM "development_narratives"`):
			// sReady has 0 rows (still ready via graded indicators!), sEmpty has 1 saved row.
			return []string{"student_id", "count"}, [][]driver.Value{{sEmpty, int64(1)}}, nil
		default:
			return []string{}, nil, nil
		}
	})

	repo := NewReportRepository(db)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/reports/classes/"+classID+"/checklist?academic_year=2026/2027&semester=1", nil)
	c.Params = gin.Params{{Key: "class_id", Value: classID}}
	c.Set("role", "admin")
	c.Set("school_id", &schoolID)

	repo.ChecklistReportCardsByClass(c)
	assert.Equal(t, http.StatusOK, w.Code)

	var resp struct {
		Data reportChecklistResult `json:"data"`
	}
	assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, 3, resp.Data.Total)
	assert.Equal(t, 1, resp.Data.ReadyCount)

	byID := map[string]reportChecklistStudent{}
	for _, st := range resp.Data.Students {
		byID[st.StudentID] = st
	}

	// sReady: complete across all checks (narratives satisfied via completed grades)
	assert.True(t, byID[sReady].Complete)
	assert.Equal(t, 2, byID[sReady].CompletedGrades)
	assert.Equal(t, 2, byID[sReady].RequiredGrades)
	assert.Empty(t, byID[sReady].Missing)

	// sPartial: missing 1 grade, report_note, health (attendance & narratives true)
	assert.False(t, byID[sPartial].Complete)
	assert.Equal(t, 1, byID[sPartial].CompletedGrades)
	assert.True(t, byID[sPartial].Checks["attendance"])
	assert.True(t, byID[sPartial].Checks["narratives"])
	assert.False(t, byID[sPartial].Checks["grades"])
	assert.False(t, byID[sPartial].Checks["report_note"])
	assert.False(t, byID[sPartial].Checks["health"])
	assert.Contains(t, byID[sPartial].Missing, "Nilai: Nilai Agama (1/2)")

	// sEmpty: 0 grades, but has saved narrative so narratives=true
	assert.False(t, byID[sEmpty].Complete)
	assert.Equal(t, 0, byID[sEmpty].CompletedGrades)
	assert.True(t, byID[sEmpty].Checks["narratives"])
	assert.False(t, byID[sEmpty].Checks["attendance"])

	// Verify constant query counts (1 per table, zero N×M or N+1) and lightweight Student preload.
	tableHits := map[string]int{}
	for _, q := range drv.snapshotQueries() {
		for _, tbl := range []string{"grades", "attendances", "report_notes", "student_health_examinations", "development_narratives", "students"} {
			if strings.Contains(q.SQL, `FROM "`+tbl+`"`) {
				tableHits[tbl]++
			}
		}
		if strings.Contains(q.SQL, `FROM "students"`) {
			assert.NotContains(t, q.SQL, "foto", "checklist student preload must omit foto blob")
		}
	}
	assert.Equal(t, 1, tableHits["grades"])
	assert.Equal(t, 1, tableHits["attendances"])
	assert.Equal(t, 1, tableHits["report_notes"])
	assert.Equal(t, 1, tableHits["student_health_examinations"])
	assert.Equal(t, 1, tableHits["development_narratives"])
	assert.Equal(t, 1, tableHits["students"])
}

// -----------------------------------------------------------------------------
// 3. FindGrades: batch book lookup (zero N+1) + class_id filter + cross-school IDOR
// -----------------------------------------------------------------------------
func TestPerf_FindGrades_BatchBooksClassFilterAndCrossSchoolIDOR(t *testing.T) {
	gin.SetMode(gin.TestMode)

	schoolA := "11111111-1111-1111-1111-111111111111"
	schoolB := "99999999-9999-9999-9999-999999999999"
	classA := "22222222-1111-1111-1111-111111111111"
	classB := "22222222-9999-9999-9999-999999999999"
	studentA1 := "aaaaaaaa-1111-1111-1111-111111111111"
	studentA2 := "aaaaaaaa-1111-1111-1111-111111111112"
	studentB1 := "aaaaaaaa-9999-9999-9999-999999999991"
	book1 := "bbbbbbbb-1111-1111-1111-111111111111"
	book2 := "bbbbbbbb-1111-1111-1111-111111111112"

	db, drv := openScriptedGormDB(t, func(_ context.Context, query string, args []interface{}) ([]string, [][]driver.Value, error) {
		switch {
		case strings.Contains(query, `FROM "classes"`):
			if containsArg(args, classA) && containsArg(args, schoolA) {
				return []string{"id", "school_id", "name"}, [][]driver.Value{{classA, schoolA, "Kelas A"}}, nil
			}
			if containsArg(args, classB) && containsArg(args, schoolB) {
				return []string{"id", "school_id", "name"}, [][]driver.Value{{classB, schoolB, "Kelas B"}}, nil
			}
			return []string{"id", "school_id", "name"}, nil, nil
		case strings.Contains(query, `FROM "student_enrollments"`):
			if containsArg(args, classA) && containsArg(args, schoolA) {
				return []string{"student_id"}, [][]driver.Value{{studentA1}, {studentA2}}, nil
			}
			if containsArg(args, classB) && containsArg(args, schoolB) {
				return []string{"student_id"}, [][]driver.Value{{studentB1}}, nil
			}
			return []string{"student_id"}, nil, nil
		case strings.Contains(query, `FROM "grades"`) && strings.Contains(query, "count(*)"):
			return []string{"count"}, [][]driver.Value{{int64(3)}}, nil
		case strings.Contains(query, `FROM "grades"`):
			return []string{"id", "school_id", "student_id", "book_id", "academic_year", "semester", "final_score"}, [][]driver.Value{
				{"g1", schoolA, studentA1, book1, "2026/2027", int64(1), "BSH"},
				{"g2", schoolA, studentA1, book2, "2026/2027", int64(1), "BSB"},
				{"g3", schoolA, studentA2, book1, "2026/2027", int64(1), "MB"},
			}, nil
		case strings.Contains(query, `FROM "books"`):
			return []string{"id", "title"}, [][]driver.Value{
				{book1, "Berdoa Sebelum Belajar"},
				{book2, "Mengenal Huruf"},
			}, nil
		default:
			return []string{}, nil, nil
		}
	})

	ctx := context.Background()
	repo := NewGradeRepository(db, &ctx)

	// Happy path: School A queries classA -> 3 grades, ONLY 1 batch books query, SubjectName populated
	t.Run("class_id_filter_and_batch_book_lookup", func(t *testing.T) {
		drv.resetQueries()
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/grades?class_id="+classA+"&academic_year=2026/2027&semester=1", nil)
		c.Set("role", "admin")
		c.Set("school_id", &schoolA)

		repo.FindGrades(c)
		assert.Equal(t, http.StatusOK, w.Code)

		var resp struct {
			Data []gradeResponse `json:"data"`
			Meta struct {
				Total int64 `json:"total"`
				Count int   `json:"count"`
			} `json:"meta"`
		}
		assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Len(t, resp.Data, 3)
		assert.Equal(t, int64(3), resp.Meta.Total)
		assert.Equal(t, "Berdoa Sebelum Belajar", resp.Data[0].SubjectName)
		assert.Equal(t, "Mengenal Huruf", resp.Data[1].SubjectName)
		assert.Equal(t, "Berdoa Sebelum Belajar", resp.Data[2].SubjectName)

		bookQueries := 0
		for _, q := range drv.snapshotQueries() {
			if strings.Contains(q.SQL, `FROM "books"`) {
				bookQueries++
				assert.Contains(t, q.SQL, "IN (")
			}
		}
		assert.Equal(t, 1, bookQueries, "must run exactly 1 batch books query instead of N+1")
	})

	// Cross-school IDOR: School A queries School B's class_id -> 200 empty [], never touches grades table!
	t.Run("cross_school_class_id_idor_returns_empty", func(t *testing.T) {
		drv.resetQueries()
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/grades?class_id="+classB+"&academic_year=2026/2027&semester=1", nil)
		c.Set("role", "admin")
		c.Set("school_id", &schoolA)

		repo.FindGrades(c)
		assert.Equal(t, http.StatusOK, w.Code)

		var resp struct {
			Data []gradeResponse `json:"data"`
			Meta struct {
				Total int64 `json:"total"`
				Count int   `json:"count"`
			} `json:"meta"`
		}
		assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Empty(t, resp.Data)
		assert.Equal(t, int64(0), resp.Meta.Total)
		for _, q := range drv.snapshotQueries() {
			assert.NotContains(t, q.SQL, `FROM "grades"`, "cross-school class_id must short-circuit before querying grades")
		}
	})
}

// -----------------------------------------------------------------------------
// 4. StudentEvidences & DevelopmentNarratives: class_id batch filter + fallback + cross-school IDOR
// -----------------------------------------------------------------------------
func TestPerf_EvidencesAndNarratives_ClassIDFilterAndCrossSchoolIDOR(t *testing.T) {
	gin.SetMode(gin.TestMode)

	schoolA := "11111111-1111-1111-1111-111111111111"
	schoolB := "99999999-9999-9999-9999-999999999999"
	classA := "22222222-1111-1111-1111-111111111111"
	classAFallback := "22222222-1111-1111-1111-111111111112"
	classB := "22222222-9999-9999-9999-999999999999"
	studentA1 := "aaaaaaaa-1111-1111-1111-111111111111"
	studentAFallback := "aaaaaaaa-1111-1111-1111-111111111119"
	book1 := "bbbbbbbb-1111-1111-1111-111111111111"

	db, drv := openScriptedGormDB(t, func(_ context.Context, query string, args []interface{}) ([]string, [][]driver.Value, error) {
		switch {
		case strings.Contains(query, `FROM "classes"`):
			if containsArg(args, classA) && containsArg(args, schoolA) {
				return []string{"id", "school_id"}, [][]driver.Value{{classA, schoolA}}, nil
			}
			if containsArg(args, classAFallback) && containsArg(args, schoolA) {
				return []string{"id", "school_id"}, [][]driver.Value{{classAFallback, schoolA}}, nil
			}
			return []string{"id", "school_id"}, nil, nil
		case strings.Contains(query, `FROM "student_enrollments"`):
			if containsArg(args, classA) && containsArg(args, schoolA) {
				return []string{"student_id"}, [][]driver.Value{{studentA1}}, nil
			}
			// classAFallback has no enrollments -> tests fallback to students.class_id
			return []string{"student_id"}, nil, nil
		case strings.Contains(query, `FROM "students"`):
			if containsArg(args, classAFallback) && containsArg(args, schoolA) {
				return []string{"id"}, [][]driver.Value{{studentAFallback}}, nil
			}
			return []string{"id"}, nil, nil
		case strings.Contains(query, `FROM "student_evidences"`):
			if containsArg(args, studentA1) {
				return []string{"id", "school_id", "student_id", "book_id", "academic_year", "semester", "file_url", "display_order"}, [][]driver.Value{
					{"ev1", schoolA, studentA1, book1, "2026/2027", int64(1), "/api/v1/student-evidences/ev1/file", int64(1)},
				}, nil
			}
			if containsArg(args, studentAFallback) {
				return []string{"id", "school_id", "student_id", "book_id", "academic_year", "semester", "file_url", "display_order"}, [][]driver.Value{
					{"ev2", schoolA, studentAFallback, book1, "2026/2027", int64(1), "/api/v1/student-evidences/ev2/file", int64(1)},
				}, nil
			}
			return []string{"id", "school_id", "student_id", "book_id", "academic_year", "semester", "file_url", "display_order"}, nil, nil
		case strings.Contains(query, `FROM "development_narratives"`):
			if containsArg(args, studentA1) {
				return []string{"id", "school_id", "student_id", "book_id", "academic_year", "semester", "final_text", "status"}, [][]driver.Value{
					{"nar1", schoolA, studentA1, book1, "2026/2027", int64(1), "Ananda berkembang baik.", "generated"},
				}, nil
			}
			if containsArg(args, studentAFallback) {
				return []string{"id", "school_id", "student_id", "book_id", "academic_year", "semester", "final_text", "status"}, [][]driver.Value{
					{"nar2", schoolA, studentAFallback, book1, "2026/2027", int64(1), "Fallback siswa.", "generated"},
				}, nil
			}
			return []string{"id", "school_id", "student_id", "book_id", "academic_year", "semester", "final_text", "status"}, nil, nil
		case strings.Contains(query, `FROM "books"`):
			return []string{"id", "title"}, [][]driver.Value{{book1, "Nilai Agama"}}, nil
		default:
			return []string{}, nil, nil
		}
	})

	evidenceRepo := NewStudentEvidenceRepository(db)
	narrativeRepo := NewDevelopmentNarrativeRepository(db)

	t.Run("evidences_class_id_happy_path", func(t *testing.T) {
		drv.resetQueries()
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/student-evidences?class_id="+classA+"&academic_year=2026/2027&semester=1", nil)
		c.Set("role", "admin")
		c.Set("school_id", &schoolA)

		evidenceRepo.List(c)
		assert.Equal(t, http.StatusOK, w.Code)
		var resp struct {
			Data []models.StudentEvidence `json:"data"`
		}
		assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Len(t, resp.Data, 1)
		assert.Equal(t, studentA1, resp.Data[0].StudentID)
	})

	t.Run("evidences_class_id_fallback_to_students_table", func(t *testing.T) {
		drv.resetQueries()
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/student-evidences?class_id="+classAFallback+"&academic_year=2026/2027&semester=1", nil)
		c.Set("role", "admin")
		c.Set("school_id", &schoolA)

		evidenceRepo.List(c)
		assert.Equal(t, http.StatusOK, w.Code)
		var resp struct {
			Data []models.StudentEvidence `json:"data"`
		}
		assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Len(t, resp.Data, 1)
		assert.Equal(t, studentAFallback, resp.Data[0].StudentID)
	})

	t.Run("evidences_cross_school_class_id_idor_returns_empty", func(t *testing.T) {
		drv.resetQueries()
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/student-evidences?class_id="+classB+"&academic_year=2026/2027&semester=1", nil)
		c.Set("role", "admin")
		c.Set("school_id", &schoolA)

		evidenceRepo.List(c)
		assert.Equal(t, http.StatusOK, w.Code)
		var resp struct {
			Data []models.StudentEvidence `json:"data"`
		}
		assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Empty(t, resp.Data)
		for _, q := range drv.snapshotQueries() {
			assert.NotContains(t, q.SQL, `FROM "student_evidences"`)
		}
	})

	t.Run("narratives_class_id_happy_path", func(t *testing.T) {
		drv.resetQueries()
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/development-narratives?class_id="+classA+"&academic_year=2026/2027&semester=1", nil)
		c.Set("role", "admin")
		c.Set("school_id", &schoolA)

		narrativeRepo.List(c)
		assert.Equal(t, http.StatusOK, w.Code)
		var resp struct {
			Data []models.DevelopmentNarrative `json:"data"`
		}
		assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Len(t, resp.Data, 1)
		assert.Equal(t, studentA1, resp.Data[0].StudentID)
		assert.Equal(t, "Ananda berkembang baik.", resp.Data[0].FinalText)
	})

	t.Run("narratives_legacy_student_id_still_works", func(t *testing.T) {
		drv.resetQueries()
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/development-narratives?student_id="+studentA1+"&academic_year=2026/2027&semester=1", nil)
		c.Set("role", "admin")
		c.Set("school_id", &schoolA)

		narrativeRepo.List(c)
		assert.Equal(t, http.StatusOK, w.Code)
		var resp struct {
			Data []models.DevelopmentNarrative `json:"data"`
		}
		assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Len(t, resp.Data, 1)
		assert.Equal(t, studentA1, resp.Data[0].StudentID)
	})

	t.Run("narratives_cross_school_class_id_idor_returns_empty", func(t *testing.T) {
		drv.resetQueries()
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/development-narratives?class_id="+classB+"&academic_year=2026/2027&semester=1", nil)
		c.Set("role", "admin")
		c.Set("school_id", &schoolA)

		narrativeRepo.List(c)
		assert.Equal(t, http.StatusOK, w.Code)
		var resp struct {
			Data []models.DevelopmentNarrative `json:"data"`
		}
		assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Empty(t, resp.Data)
		for _, q := range drv.snapshotQueries() {
			assert.NotContains(t, q.SQL, `FROM "development_narratives"`)
		}
	})

	t.Run("narratives_requires_student_id_or_class_id", func(t *testing.T) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/development-narratives?academic_year=2026/2027&semester=1", nil)
		c.Set("role", "admin")
		c.Set("school_id", &schoolA)

		narrativeRepo.List(c)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	_ = schoolB
}

// -----------------------------------------------------------------------------
// 5. FindStudents, ListTeachers, ParentReflections: lightweight preloads & ?fields=summary
// -----------------------------------------------------------------------------
func TestPerf_LightweightPreloadsAndSummaryFields(t *testing.T) {
	gin.SetMode(gin.TestMode)

	schoolID := "11111111-1111-1111-1111-111111111111"
	classID := "22222222-2222-2222-2222-222222222222"
	studentID := "aaaaaaaa-1111-1111-1111-111111111111"
	teacherID := "tttttttt-1111-1111-1111-111111111111"

	db, drv := openScriptedGormDB(t, func(_ context.Context, query string, _ []interface{}) ([]string, [][]driver.Value, error) {
		switch {
		case strings.Contains(query, `FROM "students"`) && strings.Contains(query, "count(*)"):
			return []string{"count"}, [][]driver.Value{{int64(1)}}, nil
		case strings.Contains(query, `FROM "students"`):
			if strings.Contains(query, `SELECT *`) || strings.Contains(query, `"foto"`) {
				return []string{"id", "nama", "nisn", "class_id", "school_id", "foto"}, [][]driver.Value{
					{studentID, "Aisyah", "001", classID, schoolID, "data:image/png;base64,STUDENTPHOTO"},
				}, nil
			}
			return []string{"id", "nama", "nisn", "class_id", "school_id"}, [][]driver.Value{
				{studentID, "Aisyah", "001", classID, schoolID},
			}, nil
		case strings.Contains(query, `FROM "users"`) && strings.Contains(query, "count(*)"):
			return []string{"count"}, [][]driver.Value{{int64(1)}}, nil
		case strings.Contains(query, `FROM "users"`):
			if strings.Contains(query, `SELECT *`) || strings.Contains(query, `"avatar"`) {
				return []string{"id", "username", "nama_lengkap", "role", "school_id", "password", "avatar"}, [][]driver.Value{
					{teacherID, "ibu.guru", "Ibu Guru", "guru", schoolID, "hashed", "data:image/png;base64,TEACHERAVATAR"},
				}, nil
			}
			return []string{"id", "username", "nama_lengkap", "role", "school_id", "password"}, [][]driver.Value{
				{teacherID, "ibu.guru", "Ibu Guru", "guru", schoolID, "hashed"},
			}, nil
		case strings.Contains(query, `FROM "parent_reflections"`) && strings.Contains(query, "count(*)"):
			return []string{"count"}, [][]driver.Value{{int64(1)}}, nil
		case strings.Contains(query, `FROM "parent_reflections"`):
			return []string{"id", "school_id", "student_id", "semester", "academic_year", "reflection", "status"}, [][]driver.Value{
				{"pr1", schoolID, studentID, int64(1), "2026/2027", "Terima kasih bu guru", "draft"},
			}, nil
		case strings.Contains(query, `FROM "schools"`):
			// Because Preload("School", selectSchoolSummary) only selects id, name, code,
			// the SQL must NOT select logo, headmaster_sign, or school_stamp.
			return []string{"id", "name", "code"}, [][]driver.Value{
				{schoolID, "TK Muslimat NU 01", "TKMNU01"},
			}, nil
		case strings.Contains(query, `FROM "classes"`):
			return []string{"id", "school_id", "name"}, [][]driver.Value{
				{classID, schoolID, "Kelas A-1"},
			}, nil
		default:
			return []string{}, nil, nil
		}
	})

	ctx := context.Background()
	studentRepo := NewStudentRepository(db, &ctx)
	userRepo := NewUserRepository(db, &ctx)
	reflectionRepo := NewParentReflectionRepository(db)

	t.Run("FindStudents_summary_omits_school_blobs_and_foto", func(t *testing.T) {
		drv.resetQueries()
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/students?fields=summary", nil)
		c.Set("role", "admin")
		c.Set("school_id", &schoolID)

		studentRepo.FindStudents(c)
		assert.Equal(t, http.StatusOK, w.Code)

		var resp struct {
			Data []models.Student `json:"data"`
		}
		assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Len(t, resp.Data, 1)
		assert.Empty(t, resp.Data[0].Foto, "?fields=summary must omit foto")
		assert.NotNil(t, resp.Data[0].School)
		assert.Equal(t, "TK Muslimat NU 01", resp.Data[0].School.Name)
		assert.Equal(t, "TKMNU01", resp.Data[0].School.Code)
		assert.Empty(t, resp.Data[0].School.Logo)
		assert.Empty(t, resp.Data[0].School.HeadmasterSign)
		assert.Empty(t, resp.Data[0].School.SchoolStamp)

		for _, q := range drv.snapshotQueries() {
			if strings.Contains(q.SQL, `FROM "schools"`) {
				assert.Contains(t, q.SQL, "SELECT id, name, code")
				assert.NotContains(t, q.SQL, "logo")
				assert.NotContains(t, q.SQL, "headmaster_sign")
				assert.NotContains(t, q.SQL, "school_stamp")
			}
			if strings.Contains(q.SQL, `FROM "students"`) && !strings.Contains(q.SQL, "count(*)") {
				assert.NotContains(t, q.SQL, `"foto"`)
			}
		}
	})

	t.Run("FindStudents_default_keeps_foto_but_omits_school_blobs", func(t *testing.T) {
		drv.resetQueries()
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/students", nil)
		c.Set("role", "admin")
		c.Set("school_id", &schoolID)

		studentRepo.FindStudents(c)
		assert.Equal(t, http.StatusOK, w.Code)

		var resp struct {
			Data []models.Student `json:"data"`
		}
		assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		if assert.Len(t, resp.Data, 1) {
			assert.Equal(t, "data:image/png;base64,STUDENTPHOTO", resp.Data[0].Foto)
			if assert.NotNil(t, resp.Data[0].School) {
				assert.Empty(t, resp.Data[0].School.Logo)
				assert.Empty(t, resp.Data[0].School.HeadmasterSign)
				assert.Empty(t, resp.Data[0].School.SchoolStamp)
			}
		}
	})

	t.Run("ListTeachers_summary_omits_school_blobs_and_avatar", func(t *testing.T) {
		drv.resetQueries()
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/teachers?fields=summary", nil)
		c.Set("role", "admin")
		c.Set("school_id", &schoolID)

		userRepo.ListTeachers(c)
		assert.Equal(t, http.StatusOK, w.Code)

		var resp struct {
			Data []models.User `json:"data"`
		}
		assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Len(t, resp.Data, 1)
		assert.Empty(t, resp.Data[0].Avatar, "?fields=summary must omit avatar")
		assert.Empty(t, resp.Data[0].Password)
		assert.NotNil(t, resp.Data[0].School)
		assert.Equal(t, "TK Muslimat NU 01", resp.Data[0].School.Name)
		assert.Empty(t, resp.Data[0].School.Logo)
		assert.Empty(t, resp.Data[0].School.HeadmasterSign)
		assert.Empty(t, resp.Data[0].School.SchoolStamp)

		for _, q := range drv.snapshotQueries() {
			if strings.Contains(q.SQL, `FROM "schools"`) {
				assert.Contains(t, q.SQL, "SELECT id, name, code")
			}
			if strings.Contains(q.SQL, `FROM "users"`) && !strings.Contains(q.SQL, "count(*)") {
				assert.NotContains(t, q.SQL, `"avatar"`)
			}
		}
	})

	t.Run("ParentReflections_List_preloads_lightweight_student_without_foto", func(t *testing.T) {
		drv.resetQueries()
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/parent-reflections?academic_year=2026/2027&semester=1", nil)
		c.Set("role", "admin")
		c.Set("school_id", &schoolID)

		reflectionRepo.List(c)
		assert.Equal(t, http.StatusOK, w.Code)

		var resp struct {
			Data []models.ParentReflection `json:"data"`
		}
		assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Len(t, resp.Data, 1)
		assert.NotNil(t, resp.Data[0].Student)
		assert.Equal(t, "Aisyah", resp.Data[0].Student.Nama)
		assert.Empty(t, resp.Data[0].Student.Foto)

		for _, q := range drv.snapshotQueries() {
			if strings.Contains(q.SQL, `FROM "students"`) {
				assert.Contains(t, q.SQL, "SELECT id, nama, nisn, class_id, school_id")
				assert.NotContains(t, q.SQL, "foto")
			}
		}
	})
}
