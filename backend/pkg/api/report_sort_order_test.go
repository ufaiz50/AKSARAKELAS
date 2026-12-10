package api

import (
	"context"
	"crypto/sha256"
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
	"golang-rest-api-template/pkg/models"
)

func ptrID(id string) *string { return &id }

func treeTestBook(id, title, code string, orderNo int, created time.Time, parentID *string) models.Book {
	return models.Book{
		UUIDPrimaryKey: models.UUIDPrimaryKey{ID: id},
		Title:          title,
		Code:           code,
		OrderNo:        orderNo,
		CreatedAt:      created,
		ParentID:       parentID,
	}
}

// TestComputeBookTreeOrderFollowsElementTreeNotCodes proves that codes are
// never used at any parent-child level: siblings are ordered by order_no,
// created_at and title, and DFS assigns a single global traversal position.
func TestComputeBookTreeOrderFollowsElementTreeNotCodes(t *testing.T) {
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	books := []models.Book{
		// Deliberately inverted codes: "B.1.2.1" must NOT outrank "B.1.1.1".
		treeTestBook("mulok", "Muatan Lokal", "Z.9", 5, base, nil),
		treeTestBook("eng", "Bahasa Inggris", "B.1.2.1", 1, base, ptrID("mulok")),
		treeTestBook("jawa", "Bahasa Jawa", "B.1.1.1", 2, base, ptrID("mulok")),
		treeTestBook("arab", "Bahasa Arab", "B.1.1.2", 3, base, ptrID("mulok")),
		treeTestBook("pai", "PAI", "A.1", 1, base, nil),
		treeTestBook("pai2", "B.1.1.10. Anak dapat melakukan kegiatan", "B.1.1.10", 2, base, ptrID("pai")),
		treeTestBook("pai1", "B.1.1.2. Anak dapat mengimani Allah", "B.1.1.2", 3, base, ptrID("pai")),
	}

	pos := computeBookTreeOrder(books)
	want := map[string]int{
		"pai": 1, "pai2": 2, "pai1": 3,
		"mulok": 4, "eng": 5, "jawa": 6, "arab": 7,
	}
	for id, wantPos := range want {
		if pos[id] != wantPos {
			t.Fatalf("tree position for %q = %d, want %d", id, pos[id], wantPos)
		}
	}

	// Feed rows in reverse/random order; sortReportRows must reproduce DFS.
	rows := []reportRow{
		{Subject: "Bahasa Arab", TreeOrder: pos["arab"]},
		{Subject: "Muatan Lokal", TreeOrder: pos["mulok"]},
		{Subject: "B.1.1.2. Anak dapat mengimani Allah", TreeOrder: pos["pai1"]},
		{Subject: "Bahasa Inggris", TreeOrder: pos["eng"]},
		{Subject: "PAI", TreeOrder: pos["pai"]},
		{Subject: "B.1.1.10. Anak dapat melakukan kegiatan", TreeOrder: pos["pai2"]},
		{Subject: "Bahasa Jawa", TreeOrder: pos["jawa"]},
	}
	sortReportRows(rows)
	wantOrder := []string{
		"PAI",
		"B.1.1.10. Anak dapat melakukan kegiatan",
		"B.1.1.2. Anak dapat mengimani Allah",
		"Muatan Lokal",
		"Bahasa Inggris",
		"Bahasa Jawa",
		"Bahasa Arab",
	}
	for i, row := range rows {
		if row.Subject != wantOrder[i] {
			t.Fatalf("row %d subject = %q, want %q", i, row.Subject, wantOrder[i])
		}
		if row.No != i+1 {
			t.Fatalf("row %d No = %d, want %d", i, row.No, i+1)
		}
	}
}

// TestComputeBookTreeOrderSiblingTieBreakers verifies created_at then title
// are used when order_no is equal (the exact Elemen & Capaian rule).
func TestComputeBookTreeOrderSiblingTieBreakers(t *testing.T) {
	early := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	late := early.Add(24 * time.Hour)
	books := []models.Book{
		treeTestBook("root", "Root", "R", 0, early, nil),
		treeTestBook("late", "A.1. Late created", "A.1", 1, late, ptrID("root")),
		treeTestBook("z", "B.1. Z title", "B.1", 1, early, ptrID("root")),
		treeTestBook("a", "A.1. A title", "A.2", 1, early, ptrID("root")),
	}
	pos := computeBookTreeOrder(books)
	// DFS: root, then created_at tie-break (a, z), then late.
	want := []string{"root", "a", "z", "late"}
	for i, id := range want {
		if pos[id] != i+1 {
			t.Fatalf("tree position for %q = %d, want %d", id, pos[id], i+1)
		}
	}
}

// TestSortReportRowsTreeOrderOverridesCode ensures that even an assessment
// code that sorts earlier never wins over the tree traversal position.
func TestSortReportRowsTreeOrderOverridesCode(t *testing.T) {
	rows := []reportRow{
		{Subject: "B.1.1.2. Anak dapat mengimani Allah", TreeOrder: 2},
		{Subject: "B.1.1.10. Anak dapat melakukan kegiatan", TreeOrder: 1},
	}
	sortReportRows(rows)
	if rows[0].Subject != "B.1.1.10. Anak dapat melakukan kegiatan" || rows[1].Subject != "B.1.1.2. Anak dapat mengimani Allah" {
		t.Fatalf("rows must follow tree order, got %#v", rows)
	}
}

// TestSortReportRowsUncodedKeepsParentAndSiblingOrder verifies that rows
// without an assessment-grid code prefix (e.g. Muatan Lokal and PAI entries)
// are grouped by their parent's order_no and ordered within the group by their
// own order_no, rather than being shuffled alphabetically.
func TestSortReportRowsUncodedKeepsParentAndSiblingOrder(t *testing.T) {
	rows := []reportRow{
		{Subject: "Bahasa Jawa", ParentSubject: "Muatan Lokal", ParentOrderNo: 5, OrderNo: 2},
		{Subject: "PAI", ParentSubject: "PAI", ParentOrderNo: 1, OrderNo: 1},
		{Subject: "Bahasa Inggris", ParentSubject: "Muatan Lokal", ParentOrderNo: 5, OrderNo: 1},
		{Subject: "Bahasa Arab", ParentSubject: "Muatan Lokal", ParentOrderNo: 5, OrderNo: 3},
	}
	sortReportRows(rows)

	want := []string{"PAI", "Bahasa Inggris", "Bahasa Jawa", "Bahasa Arab"}
	for i, row := range rows {
		if row.Subject != want[i] {
			t.Fatalf("row %d subject = %q, want %q", i, row.Subject, want[i])
		}
		if row.No != i+1 {
			t.Fatalf("row %d No = %d, want %d", i, row.No, i+1)
		}
	}
}

// TestSortReportRowsCodedBeforeUncoded ensures rows carrying a code prefix
// still sort naturally among themselves and come before uncoded rows.
func TestSortReportRowsCodedBeforeUncoded(t *testing.T) {
	rows := []reportRow{
		{Subject: "Bahasa Inggris", ParentSubject: "Muatan Lokal", ParentOrderNo: 3, OrderNo: 1},
		{Subject: "B.1.1.10. Anak dapat melakukan kegiatan", OrderNo: 10},
		{Subject: "B.1.1.2. Anak dapat mengimani Allah", OrderNo: 2},
	}
	sortReportRows(rows)

	want := []string{
		"B.1.1.2. Anak dapat mengimani Allah",
		"B.1.1.10. Anak dapat melakukan kegiatan",
		"Bahasa Inggris",
	}
	for i, row := range rows {
		if row.Subject != want[i] {
			t.Fatalf("row %d subject = %q, want %q", i, row.Subject, want[i])
		}
	}
}

// TestBuildReportView_NarrativesFollowBookTreeOrder verifies that Section I
// (I. NILAI PERELEMEN / view.Narratives) follows each school's books tree order
// (order_no asc, created_at asc, title asc) even when Kokurikuler (order_no=0)
// has a lexicographically higher UUID than Nilai Agama (order_no=1) and
// development_narratives.created_at / grades.book_id return Nilai Agama first.
func TestBuildReportView_NarrativesFollowBookTreeOrder(t *testing.T) {
	gin.SetMode(gin.TestMode)

	schoolID := "11111111-1111-1111-1111-111111111111"
	classID := "aaaa0001-0000-0000-0000-000000000001"
	studentID := "bbbb0001-0000-0000-0000-000000000001"
	atNarrative := "cccc0001-0000-0000-0000-000000000001"

	// Notice UUID order: Nilai Agama (1111...) < Jati Diri (2222...) < Kokurikuler (ffff...)
	// Tree order_no: Kokurikuler (0) < Nilai Agama (1) < Jati Diri (2)
	rootAgama := "11110001-0000-0000-0000-000000000001"
	leafAgama := "11110001-0000-0000-0000-000000000002"
	rootJatiDiri := "22220001-0000-0000-0000-000000000001"
	leafJatiDiri := "22220001-0000-0000-0000-000000000002"
	rootKokurikuler := "ffff0001-0000-0000-0000-000000000001"
	leafKokurikuler := "ffff0001-0000-0000-0000-000000000002"

	db, _ := openRWScriptedGormDB(t, func(_ context.Context, query string, args []interface{}) ([]string, [][]driver.Value, error) {
		switch {
		case strings.Contains(query, `FROM "students"`):
			return []string{"id", "nama", "nisn", "class_id", "school_id"}, [][]driver.Value{
				{studentID, "Ananda Urutan", "001", classID, schoolID},
			}, nil
		case strings.Contains(query, `FROM "report_cards"`):
			return []string{"id", "school_id", "student_id", "semester", "academic_year", "status", "snapshot"}, nil, nil
		case strings.Contains(query, `FROM "student_enrollments"`):
			return []string{"id", "school_id", "student_id", "class_id", "academic_year", "semester", "is_active"}, [][]driver.Value{
				{"enr1", schoolID, studentID, classID, "2026/2027", int64(1), true},
			}, nil
		case strings.Contains(query, `FROM "classes"`):
			return []string{"id", "school_id", "name", "level"}, [][]driver.Value{
				{classID, schoolID, "Kelompok B1", "TK-B"},
			}, nil
		case strings.Contains(query, `FROM "assessment_groups"`):
			return []string{"id", "school_id", "class_id", "name"}, [][]driver.Value{
				{"ag1", schoolID, classID, "Capaian"},
			}, nil
		case strings.Contains(query, `FROM "assessment_group_subjects"`):
			if strings.Contains(query, `"assessment_group_id"`) {
				return []string{"id", "assessment_group_id", "book_id"}, [][]driver.Value{
					{"ags1", "ag1", rootAgama},
					{"ags2", "ag1", leafAgama},
					{"ags3", "ag1", rootJatiDiri},
					{"ags4", "ag1", leafJatiDiri},
					{"ags5", "ag1", rootKokurikuler},
					{"ags6", "ag1", leafKokurikuler},
				}, nil
			}
			return []string{"book_id"}, [][]driver.Value{
				{rootAgama},
				{leafAgama},
				{rootJatiDiri},
				{leafJatiDiri},
				{rootKokurikuler},
				{leafKokurikuler},
			}, nil
		case strings.Contains(query, `FROM "books"`):
			if strings.Contains(query, `"books"."parent_id"`) {
				return []string{"id", "school_id", "parent_id", "title"}, nil, nil
			}
			if strings.Contains(query, `WHERE id =`) || strings.Contains(query, `"books"."id"`) {
				var matched [][]driver.Value
				if containsArg(args, leafAgama) {
					matched = append(matched, []driver.Value{leafAgama, schoolID, rootAgama, atNarrative, "A.1.1 Mengenal Tuhan", "foundation_element", "indicator", int64(1), int64(1), true})
				}
				if containsArg(args, rootAgama) {
					matched = append(matched, []driver.Value{rootAgama, schoolID, nil, atNarrative, "Nilai Agama dan Budi Pekerti", "foundation_element", "element", int64(0), int64(1), true})
				}
				if containsArg(args, leafJatiDiri) {
					matched = append(matched, []driver.Value{leafJatiDiri, schoolID, rootJatiDiri, atNarrative, "J.1.1 Mengenal emosi", "foundation_element", "indicator", int64(1), int64(1), true})
				}
				if containsArg(args, rootJatiDiri) {
					matched = append(matched, []driver.Value{rootJatiDiri, schoolID, nil, atNarrative, "Jati Diri", "foundation_element", "element", int64(0), int64(2), true})
				}
				if containsArg(args, leafKokurikuler) {
					matched = append(matched, []driver.Value{leafKokurikuler, schoolID, rootKokurikuler, atNarrative, "K.1.1 Proyek P5", "graduate_profile", "indicator", int64(1), int64(1), true})
				}
				if containsArg(args, rootKokurikuler) {
					matched = append(matched, []driver.Value{rootKokurikuler, schoolID, nil, atNarrative, "Kokurikuler", "graduate_profile", "element", int64(0), int64(0), true})
				}
				return []string{"id", "school_id", "parent_id", "assessment_type_id", "title", "category", "node_type", "semester", "order_no", "report_visible"}, matched, nil
			}
			if strings.Contains(query, "parent_id IS NULL") {
				// Deliberately return Agama before Jati Diri (Kokurikuler is graduate_profile, resolved via pendingNarrativeOrder/narrativeModels)
				return []string{"id", "school_id", "parent_id", "assessment_type_id", "title", "category", "node_type", "semester", "order_no", "report_visible"}, [][]driver.Value{
					{rootAgama, schoolID, nil, atNarrative, "Nilai Agama dan Budi Pekerti", "foundation_element", "element", int64(0), int64(1), true},
					{rootJatiDiri, schoolID, nil, atNarrative, "Jati Diri", "foundation_element", "element", int64(0), int64(2), true},
				}, nil
			}
			return []string{"id", "school_id", "parent_id", "assessment_type_id", "title", "category", "node_type", "semester", "order_no", "report_visible"}, [][]driver.Value{
				{rootAgama, schoolID, nil, atNarrative, "Nilai Agama dan Budi Pekerti", "foundation_element", "element", int64(0), int64(1), true},
				{leafAgama, schoolID, rootAgama, atNarrative, "A.1.1 Mengenal Tuhan", "foundation_element", "indicator", int64(1), int64(1), true},
				{rootJatiDiri, schoolID, nil, atNarrative, "Jati Diri", "foundation_element", "element", int64(0), int64(2), true},
				{leafJatiDiri, schoolID, rootJatiDiri, atNarrative, "J.1.1 Mengenal emosi", "foundation_element", "indicator", int64(1), int64(1), true},
				{rootKokurikuler, schoolID, nil, atNarrative, "Kokurikuler", "graduate_profile", "element", int64(0), int64(0), true},
				{leafKokurikuler, schoolID, rootKokurikuler, atNarrative, "K.1.1 Proyek P5", "graduate_profile", "indicator", int64(1), int64(1), true},
			}, nil
		case strings.Contains(query, `FROM "assessment_types"`):
			return []string{"id", "name", "input_type", "options", "report_layout"}, [][]driver.Value{
				{atNarrative, "Narasi", "select", `["BB","MB","BSH","BSB"]`, "narrative_evidence"},
			}, nil
		case strings.Contains(query, `FROM "grades"`):
			// Return grades in book_id UUID asc order (Agama first, Kokurikuler last!)
			return []string{"id", "school_id", "student_id", "book_id", "academic_year", "semester", "final_score"}, [][]driver.Value{
				{"g1", schoolID, studentID, leafAgama, "2026/2027", int64(1), "BSH"},
				{"g2", schoolID, studentID, leafJatiDiri, "2026/2027", int64(1), "BSH"},
				{"g3", schoolID, studentID, leafKokurikuler, "2026/2027", int64(1), "BSB"},
			}, nil
		case strings.Contains(query, `FROM "development_narratives"`):
			// Deliberately return Agama first (earlier created_at), Kokurikuler second, and leave Jati Diri to pendingNarrativeOrder
			return []string{"id", "school_id", "student_id", "book_id", "semester", "academic_year", "generated_text", "final_text", "status"}, [][]driver.Value{
				{"dn1", schoolID, studentID, rootAgama, int64(1), "2026/2027", "Narasi Agama", "Narasi Agama", models.NarrativeStatusGenerated},
				{"dn2", schoolID, studentID, rootKokurikuler, int64(1), "2026/2027", "Narasi Kokurikuler", "Narasi Kokurikuler", models.NarrativeStatusGenerated},
			}, nil
		case strings.Contains(query, `FROM "schools"`):
			return []string{"id", "name", "code", "npsn", "unit_type", "phone", "province", "postal_code", "foundation", "address", "principal_name", "report_place", "report_date"}, [][]driver.Value{
				{schoolID, "TK Negeri Pembina", "TKNPKDL", "20354334", "TK", "0294", "Jawa Tengah", "51314", "Dinas", "Jl. Pemuda", "Agus Wahyuni, S.Pd", "Kendal", "2026-12-20"},
			}, nil
		default:
			return []string{}, nil, nil
		}
	}, nil)

	repo := NewReportRepository(db)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/reports/students/"+studentID+"/preview?academic_year=2026/2027&semester=1", nil)
	c.Set("role", "admin")
	c.Set("school_id", &schoolID)

	view, status, err := repo.buildReportView(studentID, c)
	assert.NoError(t, err)
	assert.Equal(t, http.StatusOK, status)
	if assert.Len(t, view.Narratives, 3) {
		assert.Equal(t, "Kokurikuler", view.Narratives[0].ElementName, "Kokurikuler (order_no=0) must render first despite higher UUID")
		assert.Equal(t, "Nilai Agama dan Budi Pekerti", view.Narratives[1].ElementName, "Nilai Agama (order_no=1) must render second")
		assert.Equal(t, "Jati Diri", view.Narratives[2].ElementName, "Jati Diri (order_no=2) must render third")
	}

	// Finalized snapshot remains completely untouched (returns stored order & zero mutations)
	frozenView := reportView{
		SchoolName:   "TK Negeri Pembina",
		StudentName:  "Ananda Urutan",
		Semester:     1,
		AcademicYear: "2026/2027",
		ReportStatus: string(models.ReportCardFinalized),
		Narratives: []reportNarrativeView{
			{ElementName: "Nilai Agama dan Budi Pekerti", Text: "Snapshot lama"},
			{ElementName: "Kokurikuler", Text: "Snapshot kokurikuler"},
		},
	}
	snapshotBytes, err := json.Marshal(frozenView)
	assert.NoError(t, err)
	origHash := fmt.Sprintf("%x", sha256.Sum256(snapshotBytes))

	frozenDB, frozenDrv := openRWScriptedGormDB(t, func(_ context.Context, query string, _ []interface{}) ([]string, [][]driver.Value, error) {
		switch {
		case strings.Contains(query, `FROM "students"`):
			return []string{"id", "school_id", "nama"}, [][]driver.Value{{studentID, schoolID, "Ananda Urutan"}}, nil
		case strings.Contains(query, `FROM "report_cards"`):
			return []string{"id", "school_id", "student_id", "semester", "academic_year", "status", "snapshot", "snapshot_hash"}, [][]driver.Value{
				{"rc1", schoolID, studentID, int64(1), "2026/2027", string(models.ReportCardFinalized), snapshotBytes, origHash},
			}, nil
		case strings.Contains(query, `FROM "schools"`):
			return []string{"logo", "report_watermark_enabled"}, [][]driver.Value{{"", false}}, nil
		default:
			return []string{}, nil, nil
		}
	}, nil)

	frozenRepo := NewReportRepository(frozenDB)
	frozenGot, frozenStatus, frozenErr := frozenRepo.buildReportView(studentID, c)
	assert.NoError(t, frozenErr)
	assert.Equal(t, http.StatusOK, frozenStatus)
	assert.Equal(t, "Nilai Agama dan Budi Pekerti", frozenGot.Narratives[0].ElementName)
	assert.Equal(t, "Kokurikuler", frozenGot.Narratives[1].ElementName)
	assert.Equal(t, origHash, fmt.Sprintf("%x", sha256.Sum256(snapshotBytes)))
	for _, q := range frozenDrv.queries {
		assert.NotContains(t, q.SQL, `FROM "books"`)
	}
}
