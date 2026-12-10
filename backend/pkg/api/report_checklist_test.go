package api

import (
	"strings"
	"testing"

	"golang-rest-api-template/pkg/models"
)

func checklistTestBook(id, parentID, nodeType string, semester int, reportVisible bool) models.Book {
	book := models.Book{
		UUIDPrimaryKey: models.UUIDPrimaryKey{ID: id},
		NodeType:       nodeType,
		Semester:       semester,
		ReportVisible:  reportVisible,
	}
	if parentID != "" {
		parent := parentID
		book.ParentID = &parent
	}
	return book
}

func checklistLeafIDs(books []models.Book) map[string]bool {
	ids := make(map[string]bool, len(books))
	for _, book := range books {
		ids[book.ID] = true
	}
	return ids
}

// Strict leaf-explicit filtering: assigning ONLY a container ("B") with 0
// explicit leaf IDs must NOT auto-expand its descendants; only explicitly
// assigned leaves in the class's branch are returned (never leaves from other
// Kelompok branches).
func TestFilterStrictAssignedLeafBooksScopesToExplicitLeaves(t *testing.T) {
	allBooks := []models.Book{
		checklistTestBook("A", "", "element", 0, true),
		checklistTestBook("A1", "A", "learning_objective", 0, true),
		checklistTestBook("B", "", "element", 0, true),
		checklistTestBook("B1", "B", "indicator", 0, true),
		checklistTestBook("B2", "B", "sub_element", 0, true),
		checklistTestBook("B2a", "B2", "indicator", 0, true),
	}
	tree := buildSchoolBookTree(allBooks)

	// Container-only assignment (orphan container) returns 0 leaves — NEVER expands.
	gotOrphan := checklistLeafIDs(filterStrictAssignedLeafBooks(tree, map[string]bool{"B": true}, "", 1, true))
	if len(gotOrphan) != 0 {
		t.Fatalf("orphan container must not expand leaves, got %v", gotOrphan)
	}

	// Explicit leaves + ancestors returns ONLY those explicitly assigned leaves.
	got := checklistLeafIDs(filterStrictAssignedLeafBooks(tree, map[string]bool{
		"B": true, "B1": true, "B2": true, "B2a": true,
	}, "", 1, true))
	if len(got) != 2 || !got["B1"] || !got["B2a"] {
		t.Fatalf("leaves = %v, want only B1 and B2a", got)
	}
}

// Assigning a container ("B") plus an orphan sub-element ("A_sub") and one
// explicit leaf ("B2a") must return ONLY "B2a" — never expanding "A_sub" or "B1".
func TestFilterStrictAssignedLeafBooksOrphanContainerNeverExpands(t *testing.T) {
	allBooks := []models.Book{
		checklistTestBook("Root", "", "element", 0, true),
		checklistTestBook("SubA", "Root", "sub_element", 0, true),
		checklistTestBook("A1", "SubA", "indicator", 0, true),
		checklistTestBook("SubB", "Root", "sub_element", 0, true),
		checklistTestBook("B1", "SubB", "indicator", 0, true),
		checklistTestBook("B2a", "SubB", "indicator", 0, true),
	}
	tree := buildSchoolBookTree(allBooks)

	got := checklistLeafIDs(filterStrictAssignedLeafBooks(tree, map[string]bool{
		"Root": true, "SubA": true, "SubB": true, "B2a": true,
	}, "", 1, true))
	if len(got) != 1 || !got["B2a"] {
		t.Fatalf("leaves = %v, want only explicitly assigned B2a", got)
	}
}

// Semester visibility and report_visible are applied to explicitly assigned
// leaves, and Level-1 leaf books (0 children, parent_id == nil) stay valid.
func TestFilterStrictAssignedLeafBooksFiltersSemesterAndVisibility(t *testing.T) {
	allBooks := []models.Book{
		checklistTestBook("B", "", "element", 0, true),
		checklistTestBook("B1", "B", "indicator", 0, true),
		checklistTestBook("B2", "B", "indicator", 2, true),
		checklistTestBook("B3", "B", "indicator", 0, false),
		checklistTestBook("L1Leaf", "", "subject", 0, true),
	}
	tree := buildSchoolBookTree(allBooks)
	assigned := map[string]bool{"B": true, "B1": true, "B2": true, "B3": true, "L1Leaf": true}

	got := checklistLeafIDs(filterStrictAssignedLeafBooks(tree, assigned, "", 1, true))
	if len(got) != 2 || !got["B1"] || !got["L1Leaf"] {
		t.Fatalf("leaves = %v, want B1 and L1Leaf for semester 1", got)
	}

	got = checklistLeafIDs(filterStrictAssignedLeafBooks(tree, assigned, "", 2, true))
	if len(got) != 3 || !got["B1"] || !got["B2"] || !got["L1Leaf"] {
		t.Fatalf("leaves = %v, want B1, B2, and L1Leaf for semester 2", got)
	}
}

func TestChecklistGradeLabelNamesIncompleteRootElements(t *testing.T) {
	stats := []reportChecklistElemStat{
		{title: "Muatan Lokal", req: 7, done: 2},
		{title: "PAI", req: 19, done: 15},
		{title: "Jati Diri", req: 4, done: 4},
	}
	got := checklistGradeLabel(stats, 21, 30)
	want := "Nilai: Muatan Lokal (2/7), PAI (15/19)"
	if got != want {
		t.Errorf("checklistGradeLabel() = %q, want %q", got, want)
	}

	if got := checklistGradeLabel(stats, 30, 30); got != "" {
		t.Errorf("complete grades must not produce a missing label, got %q", got)
	}
}

func TestChecklistGradeLabelSummarizesManyElements(t *testing.T) {
	stats := []reportChecklistElemStat{
		{title: "Agama", req: 3, done: 1},
		{title: "Jati Diri", req: 3, done: 0},
		{title: "Literasi", req: 3, done: 2},
		{title: "Numerasi", req: 3, done: 0},
		{title: "Muatan Lokal", req: 3, done: 1},
	}
	got := checklistGradeLabel(stats, 4, 15)
	if !strings.HasPrefix(got, "Nilai: Agama, Jati Diri, Literasi") {
		t.Errorf("expected first three element names, got %q", got)
	}
	if !strings.Contains(got, "(4/15 indikator)") {
		t.Errorf("expected overall indicator count, got %q", got)
	}
	if strings.Contains(got, "(1/3)") {
		t.Errorf("long summary must not include per-element counts, got %q", got)
	}
}

func TestChecklistMissingLabelIsIndonesian(t *testing.T) {
	for key, want := range map[string]string{
		"grades":         "Nilai: Muatan Lokal (2/7)",
		"attendance":     "Absensi",
		"report_note":    "Catatan Wali Kelas",
		"narratives":     "Narasi Perkembangan",
		"school_profile": "Profil Sekolah",
		"health":         "Kesehatan Fisik",
	} {
		if got := checklistMissingLabel(key, "Nilai: Muatan Lokal (2/7)"); got != want {
			t.Errorf("checklistMissingLabel(%q) = %q, want %q", key, got, want)
		}
	}
	if got := checklistMissingLabel("grades", ""); got != "Nilai" {
		t.Errorf("grades fallback = %q, want Nilai", got)
	}
}

func TestChecklistNarrativesReadyFromGrades(t *testing.T) {
	// Andin Setia Putri has 0 development_narratives rows, but her narrative
	// element renders automatically from the graded indicators.
	if !checklistNarrativesReady(0, 5) {
		t.Error("graded indicators must satisfy the narratives check")
	}
	if checklistNarrativesReady(0, 0) {
		t.Error("no narrative rows and no grades must remain incomplete")
	}
	if !checklistNarrativesReady(1, 0) {
		t.Error("a saved narrative must satisfy the narratives check")
	}
}
