package api

import (
	"testing"

	"golang-rest-api-template/pkg/models"
)

func testGrade(id, bookID, finalScore string) models.Grade {
	return models.Grade{
		UUIDPrimaryKey: models.UUIDPrimaryKey{ID: id},
		BookID:         bookID,
		FinalScore:     finalScore,
	}
}

// TestDedupGradesByBookID verifies that a single indicator (BookID) can never
// appear twice on a report card, which was the root cause of duplicated rows
// for "Doa Mau Mau Makan" / "Doa Mau Tidur" with both "Baik" and "Sangat Baik".
func TestDedupGradesByBookID(t *testing.T) {
	t.Run("keeps every distinct book in input order", func(t *testing.T) {
		grades := []models.Grade{
			testGrade("g1", "book-a", "Baik"),
			testGrade("g2", "book-b", "Sangat Baik"),
			testGrade("g3", "book-c", "Cukup"),
		}

		got := dedupGradesByBookID(grades)

		if len(got) != 3 {
			t.Fatalf("expected 3 grades, got %d: %#v", len(got), got)
		}
		for i, wantID := range []string{"g1", "g2", "g3"} {
			if got[i].ID != wantID {
				t.Errorf("grade[%d].ID = %q, want %q", i, got[i].ID, wantID)
			}
		}
	})

	t.Run("drops duplicate rows keeping the latest updated first row", func(t *testing.T) {
		// Input is ordered by "book_id asc, updated_at desc" so g1 is the
		// most recently updated row for book-a and must win over g2.
		grades := []models.Grade{
			testGrade("g1", "book-a", "Sangat Baik"),
			testGrade("g2", "book-a", "Baik"),
			testGrade("g3", "book-b", "Baik"),
		}

		got := dedupGradesByBookID(grades)

		if len(got) != 2 {
			t.Fatalf("expected 2 grades (one per book), got %d: %#v", len(got), got)
		}
		if got[0].ID != "g1" || got[0].FinalScore != "Sangat Baik" {
			t.Errorf("book-a must keep the latest row (g1/Sangat Baik), got %#v", got[0])
		}
		if got[1].ID != "g3" {
			t.Errorf("book-b row changed: %#v", got[1])
		}
	})

	t.Run("prefers a non-empty score when the first duplicate is empty", func(t *testing.T) {
		grades := []models.Grade{
			testGrade("g1", "book-a", ""),
			testGrade("g2", "book-a", "Baik"),
			testGrade("g3", "book-b", "   "),
		}

		got := dedupGradesByBookID(grades)

		if len(got) != 2 {
			t.Fatalf("expected 2 grades, got %d: %#v", len(got), got)
		}
		if got[0].ID != "g2" || got[0].FinalScore != "Baik" {
			t.Errorf("expected non-empty score from g2 to survive, got %#v", got[0])
		}
		if got[1].BookID != "book-b" {
			t.Errorf("book-b must be retained, got %#v", got[1])
		}
	})

	t.Run("handles multiple duplicate groups without reordering books", func(t *testing.T) {
		grades := []models.Grade{
			testGrade("g1", "doa-makan", "Baik"),
			testGrade("g2", "doa-makan", "Sangat Baik"),
			testGrade("g3", "doa-tidur", "Baik"),
			testGrade("g4", "doa-tidur", "Sangat Baik"),
			testGrade("g5", "doa-bermain", "Cukup"),
		}

		got := dedupGradesByBookID(grades)

		if len(got) != 3 {
			t.Fatalf("expected 3 grades, got %d: %#v", len(got), got)
		}
		wantBooks := []string{"doa-makan", "doa-tidur", "doa-bermain"}
		wantIDs := []string{"g1", "g3", "g5"}
		for i := range wantBooks {
			if got[i].BookID != wantBooks[i] || got[i].ID != wantIDs[i] {
				t.Errorf("grade[%d] = (%s, %s), want (%s, %s)", i, got[i].BookID, got[i].ID, wantBooks[i], wantIDs[i])
			}
		}
	})

	t.Run("returns empty slice for empty input", func(t *testing.T) {
		got := dedupGradesByBookID(nil)
		if len(got) != 0 {
			t.Fatalf("expected no grades, got %#v", got)
		}
	})
}
