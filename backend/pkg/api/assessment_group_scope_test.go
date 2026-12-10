package api

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/models"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// rwScriptedDriver extends query scripting with ExecContext/BeginTx so handlers
// that write rows (development_narratives.Generate, grades.GenerateGrades) can
// be tested end-to-end without an external Postgres instance.
type rwScriptedDriver struct {
	mu          sync.Mutex
	queries     []recordedQuery
	execs       []recordedQuery
	queryFn     sqlQueryResponder
	execFn      func(ctx context.Context, query string, args []interface{}) error
}

func (d *rwScriptedDriver) Connect(context.Context) (driver.Conn, error) {
	return &rwScriptedConn{drv: d}, nil
}
func (d *rwScriptedDriver) Driver() driver.Driver              { return d }
func (d *rwScriptedDriver) Open(string) (driver.Conn, error)   { return &rwScriptedConn{drv: d}, nil }

type rwScriptedConn struct{ drv *rwScriptedDriver }

func (c *rwScriptedConn) Prepare(string) (driver.Stmt, error) { return nil, fmt.Errorf("not used") }
func (c *rwScriptedConn) Close() error                        { return nil }
func (c *rwScriptedConn) Begin() (driver.Tx, error)           { return &rwNoopTx{}, nil }
func (c *rwScriptedConn) BeginTx(context.Context, driver.TxOptions) (driver.Tx, error) {
	return &rwNoopTx{}, nil
}

type rwNoopTx struct{}

func (t *rwNoopTx) Commit() error   { return nil }
func (t *rwNoopTx) Rollback() error { return nil }

func (c *rwScriptedConn) QueryContext(ctx context.Context, query string, namedArgs []driver.NamedValue) (driver.Rows, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	args := make([]interface{}, len(namedArgs))
	for i, nv := range namedArgs {
		args[i] = nv.Value
	}
	c.drv.mu.Lock()
	c.drv.queries = append(c.drv.queries, recordedQuery{SQL: query, Args: append([]interface{}(nil), args...)})
	c.drv.mu.Unlock()
	cols, rows, err := c.drv.queryFn(ctx, query, args)
	if err != nil {
		return nil, err
	}
	return &sliceDriverRows{cols: cols, rows: rows}, nil
}

func (c *rwScriptedConn) ExecContext(ctx context.Context, query string, namedArgs []driver.NamedValue) (driver.Result, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	args := make([]interface{}, len(namedArgs))
	for i, nv := range namedArgs {
		args[i] = nv.Value
	}
	c.drv.mu.Lock()
	c.drv.execs = append(c.drv.execs, recordedQuery{SQL: query, Args: append([]interface{}(nil), args...)})
	c.drv.mu.Unlock()
	if c.drv.execFn != nil {
		if err := c.drv.execFn(ctx, query, args); err != nil {
			return nil, err
		}
	}
	return driver.RowsAffected(1), nil
}

func openRWScriptedGormDB(
	t *testing.T,
	queryFn sqlQueryResponder,
	execFn func(ctx context.Context, query string, args []interface{}) error,
) (*database.GormDatabase, *rwScriptedDriver) {
	t.Helper()
	drv := &rwScriptedDriver{queryFn: queryFn, execFn: execFn}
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

func scopeTestBook(id, schoolID, parentID, title, category, nodeType string, semester, orderNo int, reportVisible bool) models.Book {
	sid := schoolID
	b := models.Book{
		UUIDPrimaryKey: models.UUIDPrimaryKey{ID: id},
		SchoolID:       &sid,
		Title:          title,
		Category:       category,
		NodeType:       nodeType,
		Semester:       semester,
		OrderNo:        orderNo,
		ReportVisible:  reportVisible,
	}
	if parentID != "" {
		pid := parentID
		b.ParentID = &pid
	}
	return b
}

// -----------------------------------------------------------------------------
// 1. normalizeAssignedBookIDs unit tests
// -----------------------------------------------------------------------------
func TestNormalizeAssignedBookIDs(t *testing.T) {
	schoolA := "11111111-1111-1111-1111-111111111111"
	schoolB := "22222222-2222-2222-2222-222222222222"

	elem1 := "00000001-0000-0000-0000-000000000001"
	sub1A := "00000001-0000-0000-0000-000000000002"
	leafA1 := "00000001-0000-0000-0000-000000000003"
	sub1B := "00000001-0000-0000-0000-000000000004"
	leafB1 := "00000001-0000-0000-0000-000000000005"
	level1Leaf := "00000001-0000-0000-0000-000000000006"
	foreignLeaf := "00000002-0000-0000-0000-000000000001"

	store := &fakeCopyStore{
		books: []models.Book{
			scopeTestBook(elem1, schoolA, "", "1. Nilai Agama", "foundation_element", "element", 0, 1, true),
			scopeTestBook(sub1A, schoolA, elem1, "1.1A (A)", "foundation_element", "sub_element", 0, 1, true),
			scopeTestBook(leafA1, schoolA, sub1A, "A.1.1.1 Mengenal doa", "foundation_element", "indicator", 1, 1, true),
			scopeTestBook(sub1B, schoolA, elem1, "1.1B (B)", "foundation_element", "sub_element", 0, 2, true),
			scopeTestBook(leafB1, schoolA, sub1B, "B.1.1.1 Mempraktikkan doa", "foundation_element", "indicator", 1, 1, true),
			scopeTestBook(level1Leaf, schoolA, "", "Ekstrakurikuler Drumband", "extracurricular", "subject", 0, 2, true),
			scopeTestBook(foreignLeaf, schoolB, "", "Foreign TP", "foundation_element", "indicator", 1, 1, true),
		},
	}
	db := newFakeCopyDB(store)

	t.Run("prunes orphan container (A), keeps selected leaves + auto-adds ancestors, keeps Level-1 leaf", func(t *testing.T) {
		// Caller passes orphan sub1A + leafB1 (without passing sub1B or elem1!) + level1Leaf.
		got, _, err := normalizeAssignedBookIDs(db, schoolA, []string{sub1A, leafB1, level1Leaf})
		assert.NoError(t, err)

		gotSet := make(map[string]bool, len(got))
		for _, id := range got {
			gotSet[id] = true
		}
		assert.False(t, gotSet[sub1A], "orphan container sub1A (0 selected leaves) must be pruned")
		assert.False(t, gotSet[leafA1], "unselected leafA1 must NOT be included")
		assert.True(t, gotSet[leafB1], "selected leafB1 must be kept")
		assert.True(t, gotSet[sub1B], "ancestor sub1B of leafB1 must be auto-included")
		assert.True(t, gotSet[elem1], "root ancestor elem1 of leafB1 must be auto-included")
		assert.True(t, gotSet[level1Leaf], "Level-1 leaf (0 children, parent_id=nil) must stay valid")
		assert.Len(t, got, 4)
	})

	t.Run("only orphan containers yields empty slice", func(t *testing.T) {
		got, _, err := normalizeAssignedBookIDs(db, schoolA, []string{elem1, sub1A})
		assert.NoError(t, err)
		assert.Empty(t, got)
	})

	t.Run("rejects foreign-school book_id", func(t *testing.T) {
		_, _, err := normalizeAssignedBookIDs(db, schoolA, []string{leafB1, foreignLeaf})
		assert.ErrorIs(t, err, errForeignOrUnknownBook)
	})
}

// -----------------------------------------------------------------------------
// 2. resolveClassAssignedLeafBooks strict leaf-explicit + semester + fallback
// -----------------------------------------------------------------------------
func TestResolveClassAssignedLeafBooks_StrictSemesterAndFallback(t *testing.T) {
	schoolID := "11111111-1111-1111-1111-111111111111"
	classConfigured := "aaaa0001-0000-0000-0000-000000000001"
	classUnconfigured := "aaaa0002-0000-0000-0000-000000000002"

	elem1 := "bbbb0001-0000-0000-0000-000000000001"
	subA := "bbbb0001-0000-0000-0000-000000000002"
	leafA := "bbbb0001-0000-0000-0000-000000000003"
	subB := "bbbb0001-0000-0000-0000-000000000004"
	leafBSem1 := "bbbb0001-0000-0000-0000-000000000005"
	leafBSem2 := "bbbb0001-0000-0000-0000-000000000006"
	leafBHidden := "bbbb0001-0000-0000-0000-000000000007"
	level1Leaf := "bbbb0001-0000-0000-0000-000000000008"

	db, _ := openScriptedGormDB(t, func(_ context.Context, query string, args []interface{}) ([]string, [][]driver.Value, error) {
		switch {
		case strings.Contains(query, `FROM "books"`):
			return []string{"id", "school_id", "parent_id", "title", "category", "node_type", "semester", "order_no", "report_visible"}, [][]driver.Value{
				{elem1, schoolID, nil, "Elemen 1", "foundation_element", "element", int64(0), int64(1), true},
				{subA, schoolID, elem1, "1.1A (A)", "foundation_element", "sub_element", int64(0), int64(1), true},
				{leafA, schoolID, subA, "A.3.3.2 Stale Leaf", "foundation_element", "indicator", int64(1), int64(1), true},
				{subB, schoolID, elem1, "1.1B (B)", "foundation_element", "sub_element", int64(0), int64(2), true},
				{leafBSem1, schoolID, subB, "B.3.3.1 Sem 1 Leaf", "foundation_element", "indicator", int64(1), int64(1), true},
				{leafBSem2, schoolID, subB, "B.3.3.2 Sem 2 Leaf", "foundation_element", "indicator", int64(2), int64(2), true},
				{leafBHidden, schoolID, subB, "B.3.3.3 Hidden Leaf", "foundation_element", "indicator", int64(0), int64(3), false},
				{level1Leaf, schoolID, nil, "Ekskul Level-1 Leaf", "extracurricular", "subject", int64(0), int64(2), true},
			}, nil
		case strings.Contains(query, `FROM "assessment_group_subjects"`):
			if containsArg(args, classConfigured) {
				// Includes orphan container subA + explicit B leaves + level1Leaf (NO leafA!).
				return []string{"book_id"}, [][]driver.Value{
					{elem1}, {subA}, {subB}, {leafBSem1}, {leafBSem2}, {leafBHidden}, {level1Leaf},
				}, nil
			}
			// classUnconfigured has 0 rows -> triggers fallback.
			return []string{"book_id"}, nil, nil
		default:
			return []string{}, nil, nil
		}
	})

	t.Run("configured class: orphan subA does NOT expand leafA, semester=1 + reportVisibleOnly=true", func(t *testing.T) {
		leaves, err := resolveClassAssignedLeafBooks(db, schoolID, classConfigured, 1, true)
		assert.NoError(t, err)
		got := checklistLeafIDs(leaves)
		assert.True(t, got[leafBSem1])
		assert.True(t, got[level1Leaf])
		assert.False(t, got[leafA], "orphan container subA must NEVER expand leafA")
		assert.False(t, got[leafBSem2], "semester 2 leaf must be excluded in semester 1")
		assert.False(t, got[leafBHidden], "report_visible=false leaf must be excluded when reportVisibleOnly=true")
		assert.False(t, got[elem1], "container must never be returned as leaf")
		assert.False(t, got[subA], "container must never be returned as leaf")
		assert.False(t, got[subB], "container must never be returned as leaf")
		assert.Len(t, got, 2)
	})

	t.Run("configured class: reportVisibleOnly=false includes hidden explicit leaf", func(t *testing.T) {
		leaves, err := resolveClassAssignedLeafBooks(db, schoolID, classConfigured, 1, false)
		assert.NoError(t, err)
		got := checklistLeafIDs(leaves)
		assert.True(t, got[leafBSem1])
		assert.True(t, got[leafBHidden])
		assert.True(t, got[level1Leaf])
		assert.False(t, got[leafA])
		assert.Len(t, got, 3)
	})

	t.Run("unconfigured class (0 rows in assessment_group_subjects): falls back to all school leaves for semester", func(t *testing.T) {
		leaves, err := resolveClassAssignedLeafBooks(db, schoolID, classUnconfigured, 1, true)
		assert.NoError(t, err)
		got := checklistLeafIDs(leaves)
		assert.True(t, got[leafA])
		assert.True(t, got[leafBSem1])
		assert.True(t, got[level1Leaf])
		assert.False(t, got[leafBSem2])
		assert.False(t, got[leafBHidden])
		assert.Len(t, got, 3)
	})
}

// -----------------------------------------------------------------------------
// 3. End-to-end: Kelompok B2 with orphan (A) ghost + stale A.3.3.2 = BSH score
//    Verify ALL consumers exclude A.3.3.2:
//    - GradeCompleteness
//    - buildReportChecklist
//    - reportSummaryRepository.Summary
//    - developmentNarrativeRepository.Generate
//    - buildReportView (including super_admin with schoolID == nil!)
//    - GenerateGrades
// -----------------------------------------------------------------------------
func TestStrictLeafExplicit_EndToEndAllConsumersExcludeStaleUnassignedScore(t *testing.T) {
	gin.SetMode(gin.TestMode)

	schoolID := "11111111-1111-1111-1111-111111111111"
	foreignSchoolID := "99999999-9999-9999-9999-999999999999"
	classB2 := "22222222-0000-0000-0000-0000000000b2"
	studentValid := "33333333-0000-0000-0000-000000000001"
	studentStaleOnly := "33333333-0000-0000-0000-000000000002"
	atNarrative := "44444444-0000-0000-0000-000000000001"
	atMatrix := "44444444-0000-0000-0000-000000000002"
	semID := "55555555-0000-0000-0000-000000000001"
	ayID := "55555555-0000-0000-0000-000000000002"

	rootElemen1 := "66660001-0000-0000-0000-000000000001"
	sub1A := "66660001-0000-0000-0000-000000000002"       // orphan (A) ghost!
	leafA332 := "66660001-0000-0000-0000-000000000003"    // stale A.3.3.2
	sub1B := "66660001-0000-0000-0000-000000000004"       // assigned (B)
	leafB331 := "66660001-0000-0000-0000-000000000005"    // assigned B.3.3.1
	rootUnassigned := "66660002-0000-0000-0000-000000000001"
	leafUnassigned := "66660002-0000-0000-0000-000000000002"
	foreignRoot := "66669999-0000-0000-0000-000000000001"

	// Historical grades in DB (NONE deleted!):
	// - studentValid: has BOTH LeafB331="BSH" (assigned) AND LeafA332="BSH" (stale!) AND LeafUnassigned="BSB" (stale!)
	// - studentStaleOnly: has ONLY LeafA332="BSH" (stale!) — 0 assigned grades!
	type gradeRow struct {
		id, sid, bid, score string
	}
	allGrades := []gradeRow{
		{"g1", studentValid, leafB331, "BSH"},
		{"g2", studentValid, leafA332, "BSH"},
		{"g3", studentValid, leafUnassigned, "BSB"},
		{"g4", studentStaleOnly, leafA332, "BSH"},
	}

	var generatedGradeBookIDs []string
	var savedNarratives []string

	db, _ := openRWScriptedGormDB(t,
		func(_ context.Context, query string, args []interface{}) ([]string, [][]driver.Value, error) {
			switch {
			case strings.Contains(query, `INSERT INTO "grades"`):
				for _, a := range args {
					s := strArg(a)
					if s == leafB331 || s == leafA332 || s == rootElemen1 || s == sub1A || s == sub1B || s == leafUnassigned {
						generatedGradeBookIDs = append(generatedGradeBookIDs, s)
					}
				}
				return []string{"id"}, [][]driver.Value{{"new-grade-id"}}, nil
			case strings.Contains(query, `INSERT INTO "development_narratives"`):
				for _, a := range args {
					if s, ok := a.(string); ok && strings.Contains(s, "Ananda") {
						savedNarratives = append(savedNarratives, s)
					}
				}
				return []string{"id"}, [][]driver.Value{{"new-nar-id"}}, nil
			case strings.Contains(query, `INSERT INTO "audit_logs"`):
				return []string{"id"}, [][]driver.Value{{"new-audit-id"}}, nil
			case strings.Contains(query, `FROM "semesters"`):
				return []string{"id", "school_id", "academic_year_id", "order_no"}, [][]driver.Value{
					{semID, schoolID, ayID, int64(1)},
				}, nil
			case strings.Contains(query, `FROM "academic_years"`):
				if strings.Contains(query, "count(*)") {
					return []string{"count"}, [][]driver.Value{{int64(1)}}, nil
				}
				return []string{"id", "school_id", "year", "is_active"}, [][]driver.Value{
					{ayID, schoolID, "2026/2027", true},
				}, nil
			case strings.Contains(query, `FROM "schools"`):
				return []string{"id", "name", "code", "npsn", "unit_type", "phone", "province", "postal_code", "foundation", "address", "principal_name", "report_place", "report_date"}, [][]driver.Value{
					{schoolID, "TK Muslimat NU 02", "TKMNU02", "20358521", "TK", "0294111", "Jawa Tengah", "51314", "Yayasan", "Jl. Merdeka", "Titik Kastiwati", "Kendal", "2026-12-20"},
				}, nil
			case strings.Contains(query, `FROM "classes"`):
				return []string{"id", "school_id", "name", "level"}, [][]driver.Value{
					{classB2, schoolID, "Kelompok B2", "TK-B"},
				}, nil
			case strings.Contains(query, `FROM "assessment_group_subjects"`):
				if strings.Contains(query, "ag.class_id") && strings.Contains(query, "AS class_id") {
					return []string{"class_id", "book_id"}, [][]driver.Value{
						{classB2, rootElemen1},
						{classB2, sub1A}, // orphan (A) ghost!
						{classB2, sub1B},
						{classB2, leafB331},
					}, nil
				}
				if strings.Contains(query, `"assessment_group_id"`) {
					return []string{"id", "assessment_group_id", "book_id"}, [][]driver.Value{
						{"ags1", "ag1", rootElemen1},
						{"ags2", "ag1", sub1A},
						{"ags3", "ag1", sub1B},
						{"ags4", "ag1", leafB331},
					}, nil
				}
				return []string{"book_id"}, [][]driver.Value{
					{rootElemen1},
					{sub1A}, // orphan (A) ghost!
					{sub1B},
					{leafB331},
				}, nil
			case strings.Contains(query, `FROM "assessment_groups"`):
				return []string{"id", "school_id", "class_id", "name"}, [][]driver.Value{
					{"ag1", schoolID, classB2, "Capaian Pembelajaran"},
				}, nil
			case strings.Contains(query, `FROM "books"`):
				// Preload("Children") lookup
				if strings.Contains(query, `"books"."parent_id"`) {
					return []string{"id", "school_id", "parent_id", "title"}, nil, nil
				}
				// Single-book or Preload("Parent")/Preload("Book") lookup by id
				if strings.Contains(query, `WHERE id =`) || strings.Contains(query, `"books"."id"`) {
					var matched [][]driver.Value
					if containsArg(args, leafB331) {
						matched = append(matched, []driver.Value{leafB331, schoolID, sub1B, atNarrative, "B.3.3.1 Anak mampu berbagi", "foundation_element", "indicator", int64(1), int64(1), true})
					}
					if containsArg(args, sub1B) {
						matched = append(matched, []driver.Value{sub1B, schoolID, rootElemen1, nil, "1.1B (B)", "foundation_element", "sub_element", int64(0), int64(2), true})
					}
					if containsArg(args, rootElemen1) {
						matched = append(matched, []driver.Value{rootElemen1, schoolID, nil, atNarrative, "1. Nilai Agama dan Budi Pekerti", "foundation_element", "element", int64(0), int64(1), true})
					}
					if containsArg(args, rootUnassigned) {
						matched = append(matched, []driver.Value{rootUnassigned, schoolID, nil, atMatrix, "2. Elemen Tidak Ditugaskan", "foundation_element", "element", int64(0), int64(2), true})
					}
					return []string{"id", "school_id", "parent_id", "assessment_type_id", "title", "category", "node_type", "semester", "order_no", "report_visible"}, matched, nil
				}
				// rootElements query in buildReportView: verify school_id filter is ALWAYS applied!
				if strings.Contains(query, "parent_id IS NULL") {
					rows := [][]driver.Value{
						{rootElemen1, schoolID, nil, atNarrative, "1. Nilai Agama dan Budi Pekerti", "foundation_element", "element", int64(0), int64(1), true},
						{rootUnassigned, schoolID, nil, atMatrix, "2. Elemen Tidak Ditugaskan", "foundation_element", "element", int64(0), int64(2), true},
					}
					if !containsArg(args, schoolID) {
						// If caller forgot school_id filter, leak foreignRoot so the test catches it!
						rows = append(rows, []driver.Value{
							foreignRoot, foreignSchoolID, nil, atNarrative, "FOREIGN SCHOOL LEAK ELEMENT", "foundation_element", "element", int64(0), int64(3), true,
						})
					}
					return []string{"id", "school_id", "parent_id", "assessment_type_id", "title", "category", "node_type", "semester", "order_no", "report_visible"}, rows, nil
				}
				// Full school books query
				rows := [][]driver.Value{
					{rootElemen1, schoolID, nil, atNarrative, "1. Nilai Agama dan Budi Pekerti", "foundation_element", "element", int64(0), int64(1), true},
					{sub1A, schoolID, rootElemen1, nil, "1.1A (A)", "foundation_element", "sub_element", int64(0), int64(1), true},
					{leafA332, schoolID, sub1A, atNarrative, "A.3.3.2 Anak mengenal huruf (STALE KEL A)", "foundation_element", "indicator", int64(1), int64(1), true},
					{sub1B, schoolID, rootElemen1, nil, "1.1B (B)", "foundation_element", "sub_element", int64(0), int64(2), true},
					{leafB331, schoolID, sub1B, atNarrative, "B.3.3.1 Anak mampu berbagi", "foundation_element", "indicator", int64(1), int64(1), true},
					{rootUnassigned, schoolID, nil, atMatrix, "2. Elemen Tidak Ditugaskan", "foundation_element", "element", int64(0), int64(2), true},
					{leafUnassigned, schoolID, rootUnassigned, atMatrix, "U.1 Indikator Tidak Ditugaskan", "foundation_element", "indicator", int64(1), int64(1), true},
				}
				if !containsArg(args, schoolID) {
					rows = append(rows, []driver.Value{
						foreignRoot, foreignSchoolID, nil, atNarrative, "FOREIGN SCHOOL LEAK ELEMENT", "foundation_element", "element", int64(0), int64(3), true,
					})
				}
				return []string{"id", "school_id", "parent_id", "assessment_type_id", "title", "category", "node_type", "semester", "order_no", "report_visible"}, rows, nil
			case strings.Contains(query, `FROM "assessment_types"`):
				if containsArg(args, atMatrix) {
					return []string{"id", "name", "input_type", "options", "report_layout"}, [][]driver.Value{
						{atMatrix, "Matrix", "select", `["BB","MB","BSH","BSB"]`, "matrix_checklist"},
					}, nil
				}
				return []string{"id", "name", "input_type", "options", "report_layout"}, [][]driver.Value{
					{atNarrative, "Narasi", "select", `["BB","MB","BSH","BSB"]`, "narrative_evidence"},
				}, nil
			case strings.Contains(query, `FROM "student_enrollments"`):
				if containsArg(args, studentValid) {
					return []string{"id", "school_id", "student_id", "class_id", "academic_year", "semester", "is_active"}, [][]driver.Value{
						{"enr1", schoolID, studentValid, classB2, "2026/2027", int64(1), true},
					}, nil
				}
				if containsArg(args, studentStaleOnly) {
					return []string{"id", "school_id", "student_id", "class_id", "academic_year", "semester", "is_active"}, [][]driver.Value{
						{"enr2", schoolID, studentStaleOnly, classB2, "2026/2027", int64(1), true},
					}, nil
				}
				return []string{"id", "school_id", "student_id", "class_id", "academic_year", "semester", "is_active"}, [][]driver.Value{
					{"enr1", schoolID, studentValid, classB2, "2026/2027", int64(1), true},
					{"enr2", schoolID, studentStaleOnly, classB2, "2026/2027", int64(1), true},
				}, nil
			case strings.Contains(query, `FROM "students"`):
				hasValid := containsArg(args, studentValid)
				hasStale := containsArg(args, studentStaleOnly)
				if hasValid && !hasStale {
					return []string{"id", "nama", "nisn", "class_id", "school_id"}, [][]driver.Value{
						{studentValid, "Aisyah", "001", classB2, schoolID},
					}, nil
				}
				if hasStale && !hasValid {
					return []string{"id", "nama", "nisn", "class_id", "school_id"}, [][]driver.Value{
						{studentStaleOnly, "Budi", "002", classB2, schoolID},
					}, nil
				}
				return []string{"id", "nama", "nisn", "class_id", "school_id"}, [][]driver.Value{
					{studentValid, "Aisyah", "001", classB2, schoolID},
					{studentStaleOnly, "Budi", "002", classB2, schoolID},
				}, nil
			case strings.Contains(query, `FROM "book_narrative_mappings"`):
				if containsArg(args, leafB331) || len(args) == 1 {
					return []string{"id", "school_id", "subject_id", "assessment_type_id", "input_type", "option_value", "narrative"}, [][]driver.Value{
						{"mapB", schoolID, leafB331, atNarrative, "select", "BSH", "Ananda [NAMA_ANANDA] mampu berbagi dengan teman (B.3.3.1)."},
					}, nil
				}
				if containsArg(args, leafA332) {
					return []string{"id", "school_id", "subject_id", "assessment_type_id", "input_type", "option_value", "narrative"}, [][]driver.Value{
						{"mapA", schoolID, leafA332, atNarrative, "select", "BSH", "STALE_KELOMPOK_A_A332_LEAK"},
					}, nil
				}
				return []string{"id", "school_id", "subject_id", "assessment_type_id", "input_type", "option_value", "narrative"}, nil, nil
			case strings.Contains(query, `FROM "grades"`):
				// Aggregated GradeCompleteness query: GROUP BY student_id
				if strings.Contains(query, "COUNT(DISTINCT book_id)") {
					distinct := map[string]map[string]bool{}
					for _, g := range allGrades {
						if g.score == "" || !containsArg(args, g.sid) || !containsArg(args, g.bid) {
							continue
						}
						if distinct[g.sid] == nil {
							distinct[g.sid] = map[string]bool{}
						}
						distinct[g.sid][g.bid] = true
					}
					var rows [][]driver.Value
					for sid, bset := range distinct {
						rows = append(rows, []driver.Value{sid, int64(len(bset))})
					}
					return []string{"student_id", "completed"}, rows, nil
				}
				// Aggregated DISTINCT student_id, book_id (checklist & report_summary)
				if strings.Contains(query, "DISTINCT student_id, book_id") {
					var rows [][]driver.Value
					for _, g := range allGrades {
						if g.score == "" {
							continue
						}
						// checklist filters by book_id IN ?; report_summary filters by student_id IN ?
						if strings.Contains(query, "book_id IN") && !containsArg(args, g.bid) {
							continue
						}
						if containsArg(args, g.sid) {
							rows = append(rows, []driver.Value{g.sid, g.bid})
						}
					}
					return []string{"student_id", "book_id"}, rows, nil
				}
				// GenerateGrades duplicate check (single student + single book)
				if strings.Contains(query, "book_id =") {
					return []string{"id"}, nil, nil
				}
				// Regular student grades query (development_narratives.Generate, buildReportView)
				var rows [][]driver.Value
				for _, g := range allGrades {
					if containsArg(args, g.sid) {
						rows = append(rows, []driver.Value{g.id, schoolID, g.sid, g.bid, "2026/2027", int64(1), g.score})
					}
				}
				return []string{"id", "school_id", "student_id", "book_id", "academic_year", "semester", "final_score"}, rows, nil
			case strings.Contains(query, `FROM "report_cards"`):
				if strings.Contains(query, "count(*)") {
					return []string{"count"}, [][]driver.Value{{int64(0)}}, nil
				}
				return []string{"id", "status"}, nil, nil
			case strings.Contains(query, `FROM "development_narratives"`):
				if strings.Contains(query, "GROUP BY") {
					return []string{"student_id", "count"}, nil, nil
				}
				// Simulate a stale saved narrative on rootUnassigned in buildReportView
				if strings.Contains(query, `ORDER BY created_at asc`) {
					return []string{"id", "school_id", "student_id", "book_id", "academic_year", "semester", "generated_text", "final_text", "status"}, [][]driver.Value{
						{"nar-unassigned", schoolID, studentValid, rootUnassigned, "2026/2027", int64(1), "STALE UNASSIGNED ROOT NARRATIVE", "STALE UNASSIGNED ROOT NARRATIVE", "generated"},
					}, nil
				}
				return []string{"id"}, nil, nil
			default:
				return []string{}, nil, nil
			}
		},
		func(_ context.Context, query string, args []interface{}) error {
			if strings.Contains(query, `INSERT INTO "grades"`) {
				for _, a := range args {
					s := strArg(a)
					if s == leafB331 || s == leafA332 || s == rootElemen1 || s == sub1A || s == sub1B || s == leafUnassigned {
						generatedGradeBookIDs = append(generatedGradeBookIDs, s)
					}
				}
			}
			if strings.Contains(query, `INSERT INTO "development_narratives"`) {
				for _, a := range args {
					if s, ok := a.(string); ok && strings.Contains(s, "Ananda") {
						savedNarratives = append(savedNarratives, s)
					}
				}
			}
			return nil
		},
	)

	// (a) GradeCompleteness
	t.Run("GradeCompleteness excludes stale A.3.3.2 and orphan sub1A", func(t *testing.T) {
		ctx := context.Background()
		repo := NewGradeRepository(db, &ctx)
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/grades/completeness?class_id="+classB2+"&academic_year=2026/2027&semester=1", nil)
		c.Set("role", "admin")
		c.Set("school_id", &schoolID)

		repo.GradeCompleteness(c)
		assert.Equal(t, http.StatusOK, w.Code, w.Body.String())

		var body struct {
			RequiredIndicators int `json:"required_indicators"`
			Data               []struct {
				StudentID  string `json:"student_id"`
				Required   int    `json:"required"`
				Completed  int    `json:"completed"`
				IsComplete bool   `json:"is_complete"`
			} `json:"data"`
		}
		assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
		assert.Equal(t, 1, body.RequiredIndicators, "only LeafB331 is required")
		byID := map[string]struct{ req, comp int; ok bool }{}
		for _, item := range body.Data {
			byID[item.StudentID] = struct{ req, comp int; ok bool }{item.Required, item.Completed, item.IsComplete}
		}
		assert.Equal(t, 1, byID[studentValid].comp)
		assert.True(t, byID[studentValid].ok)
		assert.Equal(t, 0, byID[studentStaleOnly].comp, "stale A.3.3.2 must NOT count toward completeness")
		assert.False(t, byID[studentStaleOnly].ok)
	})

	// (b) buildReportChecklist
	t.Run("buildReportChecklist requires only LeafB331 and ignores stale A.3.3.2", func(t *testing.T) {
		checklist, err := buildReportChecklist(db, &schoolID, classB2, "2026/2027", 1)
		assert.NoError(t, err)
		assert.Equal(t, 2, checklist.Total)
		byID := map[string]reportChecklistStudent{}
		for _, st := range checklist.Students {
			byID[st.StudentID] = st
		}
		assert.Equal(t, 1, byID[studentValid].RequiredGrades)
		assert.Equal(t, 1, byID[studentValid].CompletedGrades)
		assert.True(t, byID[studentValid].Checks["grades"])
		assert.Equal(t, 1, byID[studentStaleOnly].RequiredGrades)
		assert.Equal(t, 0, byID[studentStaleOnly].CompletedGrades, "stale A.3.3.2 must NOT count in checklist")
		assert.False(t, byID[studentStaleOnly].Checks["grades"])
	})

	// (c) reportSummaryRepository.Summary
	t.Run("reportSummary computes HasGrades strictly from assigned leaves", func(t *testing.T) {
		summaryRepo := NewReportSummaryRepository(db)
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/reports/summary?academic_year=2026/2027&semester=1", nil)
		c.Set("role", "admin")
		c.Set("school_id", &schoolID)

		summaryRepo.Summary(c)
		assert.Equal(t, http.StatusOK, w.Code, w.Body.String())

		var resp struct {
			Data reportSummaryResponse `json:"data"`
		}
		assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		byID := map[string]reportSummaryStudentItem{}
		for _, st := range resp.Data.Students {
			byID[st.StudentID] = st
		}
		assert.True(t, byID[studentValid].HasGrades, "student with assigned LeafB331 score has_grades=true")
		assert.Equal(t, 1, byID[studentValid].CompletedGrades)
		assert.Equal(t, 1, byID[studentValid].RequiredGrades)
		assert.True(t, byID[studentValid].HasNarratives)
		assert.False(t, byID[studentValid].HasHealth)
		assert.False(t, byID[studentStaleOnly].HasGrades, "student with ONLY stale A.3.3.2 score must have has_grades=false")
		assert.Equal(t, 0, byID[studentStaleOnly].CompletedGrades)
		assert.Equal(t, 1, byID[studentStaleOnly].RequiredGrades)
		assert.False(t, byID[studentStaleOnly].HasNarratives)
	})

	// (d) developmentNarrativeRepository.Generate
	t.Run("development_narratives.Generate excludes stale A.3.3.2 from generated_text", func(t *testing.T) {
		savedNarratives = nil
		narRepo := NewDevelopmentNarrativeRepository(db)
		body := `{"student_id":"` + studentValid + `","academic_year":"2026/2027","semester":1}`
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/development-narratives/generate", strings.NewReader(body))
		c.Request.Header.Set("Content-Type", "application/json")
		c.Set("role", "admin")
		c.Set("school_id", &schoolID)

		narRepo.Generate(c)
		assert.Equal(t, http.StatusOK, w.Code, w.Body.String())
		respText := w.Body.String()
		assert.Contains(t, respText, "B.3.3.1", "assigned LeafB331 mapping must appear in generated_text")
		assert.NotContains(t, respText, "STALE_KELOMPOK_A_A332_LEAK", "stale A.3.3.2 must NEVER appear in generated_text")
		assert.NotContains(t, respText, "A.3.3.2", "stale A.3.3.2 must NEVER leak into unmapped items")
	})

	// (e) buildReportView as super_admin with schoolID == nil (proves both strict filtering AND tenant scoping!)
	t.Run("buildReportView excludes stale A.3.3.2, unassigned roots, and foreign-school books for super_admin", func(t *testing.T) {
		repRepo := NewReportRepository(db)
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/reports/students/"+studentValid+"/preview?academic_year=2026/2027&semester=1", nil)
		c.Set("role", "super_admin")
		// Intentionally omit school_id (nil) to verify student.SchoolID scoping!

		view, status, err := repRepo.buildReportView(studentValid, c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, status)

		rawView, err := json.Marshal(view)
		assert.NoError(t, err)
		viewStr := string(rawView)

		assert.Contains(t, viewStr, "mampu berbagi", "assigned leaf B.3.3.1 must appear in report narrative")
		assert.NotContains(t, viewStr, "A.3.3.2", "stale A.3.3.2 must NEVER appear in report")
		assert.NotContains(t, viewStr, "mengenal huruf", "stale A.3.3.2 indicator text must NEVER appear in report")
		assert.NotContains(t, viewStr, "STALE_KELOMPOK_A_A332_LEAK", "stale A.3.3.2 narrative must NEVER appear")
		assert.NotContains(t, viewStr, "U.1 Indikator Tidak Ditugaskan", "unassigned leaf must NEVER appear in Section II")
		assert.NotContains(t, viewStr, "STALE UNASSIGNED ROOT NARRATIVE", "unassigned root narrative must NEVER appear in Section I")
		assert.NotContains(t, viewStr, "FOREIGN SCHOOL LEAK ELEMENT", "super_admin must NEVER leak foreign school books/roots")
		assert.Len(t, view.Narratives, 1)
		assert.Empty(t, view.Groups, "unassigned matrix leaf must not create any Section II group")
	})

	// (f) GenerateGrades
	t.Run("GenerateGrades creates rows ONLY for assigned leaves, never containers or stale A.3.3.2", func(t *testing.T) {
		generatedGradeBookIDs = nil
		ctx := context.Background()
		gradeRepo := NewGradeRepository(db, &ctx)
		body := `{"class_id":"` + classB2 + `","semester_id":"` + semID + `"}`
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/grades/generate", strings.NewReader(body))
		c.Request.Header.Set("Content-Type", "application/json")
		c.Set("role", "admin")
		c.Set("school_id", &schoolID)

		gradeRepo.GenerateGrades(c)
		assert.Equal(t, http.StatusCreated, w.Code, w.Body.String())
		assert.NotEmpty(t, generatedGradeBookIDs)
		for _, bid := range generatedGradeBookIDs {
			assert.Equal(t, leafB331, bid, "GenerateGrades must ONLY create rows for explicitly assigned leafB331")
		}
	})
}

// -----------------------------------------------------------------------------
// 4. Finalized report snapshot immutability remains untouched
// -----------------------------------------------------------------------------
func TestBuildReportView_FinalizedSnapshotRemainsImmutable(t *testing.T) {
	gin.SetMode(gin.TestMode)
	schoolID := "11111111-1111-1111-1111-111111111111"
	studentID := "33333333-0000-0000-0000-000000000099"

	frozenView := reportView{
		ReportTitle:  "LAPORAN CAPAIAN PERKEMBANGAN PESERTA DIDIK",
		SchoolName:   "TK Snapshot Immutable",
		StudentName:  "Ananda Snapshot",
		ClassName:    "Kelompok B2",
		Semester:     1,
		AcademicYear: "2026/2027",
		ReportStatus: string(models.ReportCardFinalized),
		Narratives: []reportNarrativeView{
			{ElementName: "ELEMEN NILAI AGAMA", Text: "Frozen snapshot narrative preserved verbatim."},
		},
	}
	snapshotBytes, err := json.Marshal(frozenView)
	assert.NoError(t, err)

	db, drv := openScriptedGormDB(t, func(_ context.Context, query string, _ []interface{}) ([]string, [][]driver.Value, error) {
		switch {
		case strings.Contains(query, `FROM "students"`):
			return []string{"id", "school_id", "nama"}, [][]driver.Value{{studentID, schoolID, "Ananda Snapshot"}}, nil
		case strings.Contains(query, `FROM "report_cards"`):
			return []string{"id", "school_id", "student_id", "semester", "academic_year", "status", "snapshot"}, [][]driver.Value{
				{"rc-frozen", schoolID, studentID, int64(1), "2026/2027", string(models.ReportCardFinalized), snapshotBytes},
			}, nil
		default:
			return []string{}, nil, nil
		}
	})

	repo := NewReportRepository(db)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/reports/students/"+studentID+"/preview?academic_year=2026/2027&semester=1", nil)
	c.Set("role", "admin")
	c.Set("school_id", &schoolID)

	got, status, err := repo.buildReportView(studentID, c)
	assert.NoError(t, err)
	assert.Equal(t, http.StatusOK, status)
	assert.Equal(t, "TK Snapshot Immutable", got.SchoolName)
	assert.Len(t, got.Narratives, 1)
	assert.Equal(t, "Frozen snapshot narrative preserved verbatim.", got.Narratives[0].Text)

	// Must short-circuit before touching live books, assessment_group_subjects, or grades!
	for _, q := range drv.snapshotQueries() {
		assert.NotContains(t, q.SQL, `FROM "grades"`)
		assert.NotContains(t, q.SQL, `FROM "books"`)
		assert.NotContains(t, q.SQL, `FROM "assessment_group_subjects"`)
	}
}

// -----------------------------------------------------------------------------
// 5. AssignSubjectsToGroup & CopyAssessmentGroup write normalization + audit log
// -----------------------------------------------------------------------------
func TestAssignAndCopyAssessmentGroup_PrunesOrphanContainersAndWritesAuditLog(t *testing.T) {
	schoolA := "11111111-1111-1111-1111-111111111111"
	classB1 := "aaaa0001-0000-0000-0000-000000000001"
	classB2 := "aaaa0002-0000-0000-0000-000000000002"
	groupB1 := "cccc0001-0000-0000-0000-000000000001"

	elem1 := "dddd0001-0000-0000-0000-000000000001"
	subA := "dddd0001-0000-0000-0000-000000000002"
	leafA := "dddd0001-0000-0000-0000-000000000003"
	subB := "dddd0001-0000-0000-0000-000000000004"
	leafB := "dddd0001-0000-0000-0000-000000000005"

	sa := schoolA
	t0 := time.Date(2026, 1, 10, 8, 0, 0, 0, time.UTC)
	newStore := func() *fakeCopyStore {
		return &fakeCopyStore{
			classes: []models.Class{
				{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: classB1}, Name: "Kelompok B1", Level: "TK-B", SchoolID: &sa},
				{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: classB2}, Name: "Kelompok B2", Level: "TK-B", SchoolID: &sa},
			},
			books: []models.Book{
				scopeTestBook(elem1, schoolA, "", "1. Nilai Agama", "foundation_element", "element", 0, 1, true),
				scopeTestBook(subA, schoolA, elem1, "1.1A (A)", "foundation_element", "sub_element", 0, 1, true),
				scopeTestBook(leafA, schoolA, subA, "A.1.1.1", "foundation_element", "indicator", 1, 1, true),
				scopeTestBook(subB, schoolA, elem1, "1.1B (B)", "foundation_element", "sub_element", 0, 2, true),
				scopeTestBook(leafB, schoolA, subB, "B.1.1.1", "foundation_element", "indicator", 1, 1, true),
			},
			groups: []models.AssessmentGroup{
				{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: groupB1}, SchoolID: &sa, ClassID: classB1, Name: "Capaian B1", CreatedAt: t0, UpdatedAt: t0},
			},
		}
	}

	t.Run("AssignSubjectsToGroup prunes orphan subA, auto-includes ancestors, and writes audit_logs", func(t *testing.T) {
		store := newStore()
		w := executeAssignSubjectsRequest(store, "admin", &schoolA, groupB1, map[string]interface{}{
			"book_ids": []string{subA, leafB},
		})
		assert.Equal(t, http.StatusOK, w.Code, w.Body.String())

		assignedSet := map[string]bool{}
		for _, s := range store.subjects {
			assignedSet[s.BookID] = true
		}
		assert.False(t, assignedSet[subA], "orphan container subA must be pruned on write")
		assert.False(t, assignedSet[leafA])
		assert.True(t, assignedSet[leafB])
		assert.True(t, assignedSet[subB], "ancestor subB must be auto-included")
		assert.True(t, assignedSet[elem1], "root ancestor elem1 must be auto-included")
		assert.Len(t, store.subjects, 3)

		assert.Len(t, store.auditLogs, 1)
		logEntry := store.auditLogs[0]
		assert.Equal(t, "assessment_group_subjects_updated", logEntry.Action)
		assert.Equal(t, "assessment_group", logEntry.EntityType)
		assert.Equal(t, groupB1, logEntry.EntityID)
		assert.NotNil(t, logEntry.SchoolID)
		assert.Equal(t, schoolA, *logEntry.SchoolID)
	})

	t.Run("CopyAssessmentGroup prunes legacy orphan subA so it is never propagated", func(t *testing.T) {
		store := newStore()
		// Legacy group already had orphan subA in DB
		store.subjects = []models.AssessmentGroupSubject{
			{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: "s1"}, AssessmentGroupID: groupB1, BookID: elem1},
			{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: "s2"}, AssessmentGroupID: groupB1, BookID: subA},
			{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: "s3"}, AssessmentGroupID: groupB1, BookID: subB},
			{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: "s4"}, AssessmentGroupID: groupB1, BookID: leafB},
		}

		w := executeCopyRequest(store, "admin", &schoolA, groupB1, map[string]string{
			"name":     "Capaian B2",
			"class_id": classB2,
		})
		assert.Equal(t, http.StatusCreated, w.Code, w.Body.String())

		var resp struct {
			Data models.AssessmentGroup `json:"data"`
		}
		assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		copiedSet := map[string]bool{}
		for _, s := range resp.Data.Subjects {
			copiedSet[s.BookID] = true
		}
		assert.False(t, copiedSet[subA], "orphan container subA must NEVER propagate on copy")
		assert.True(t, copiedSet[elem1])
		assert.True(t, copiedSet[subB])
		assert.True(t, copiedSet[leafB])
		assert.Len(t, resp.Data.Subjects, 3)
	})
}
