package api

import (
	"testing"

	"golang-rest-api-template/pkg/models"
)

func TestIsTableReportLayout(t *testing.T) {
	for _, tc := range []struct {
		layout string
		want   bool
	}{
		{layout: "matrix_checklist", want: true},
		{layout: "numeric_table", want: true},
		{layout: " MATRIX_CHECKLIST ", want: true},
		{layout: "auto", want: false},
		{layout: "narrative_evidence", want: false},
		{layout: "", want: false},
	} {
		if got := isTableReportLayout(&models.AssessmentType{ReportLayout: tc.layout}); got != tc.want {
			t.Errorf("isTableReportLayout(%q) = %v, want %v", tc.layout, got, tc.want)
		}
	}
	if isTableReportLayout(nil) {
		t.Error("isTableReportLayout(nil) = true, want false")
	}
}

func TestNormalizeReportViewDropsNarrativesRenderedAsSectionIITable(t *testing.T) {
	matrixRow := reportRow{
		No:            1,
		Subject:       "Anak mengenal emosi diri",
		ParentSubject: "Jati Diri",
		FinalScoreStr: "MAMPU",
		RowFormat:     "B",
		InputType:     "select",
		Options:       []string{"PERLU BIMBINGAN", "MAMPU"},
		Category:      "foundation_element",
		NodeType:      "indicator",
	}

	t.Run("matrix parent title removes redundant narrative", func(t *testing.T) {
		view := reportView{
			StudentName: "Ananda",
			Narratives: []reportNarrativeView{
				{ElementName: "Elemen Jati Diri"}, // blank fallback card
				{ElementName: "Nilai Agama dan Budi Pekerti", Text: "Narasi asli"},
			},
			Groups: []ReportGroupData{{
				GroupName: "Capaian Perkembangan",
				Rows:      []reportRow{matrixRow},
			}},
		}

		normalizeReportView(&view)

		if len(view.Narratives) != 1 {
			t.Fatalf("expected only the non-table narrative to remain, got %d: %#v", len(view.Narratives), view.Narratives)
		}
		if view.Narratives[0].ElementName != "Nilai Agama dan Budi Pekerti" {
			t.Fatalf("unexpected remaining narrative: %#v", view.Narratives[0])
		}
		if len(view.Groups) != 1 || !view.Groups[0].IsMatrix || len(view.Groups[0].Rows) != 1 {
			t.Fatalf("matrix table must remain intact: %#v", view.Groups)
		}
	})

	t.Run("standalone matrix element removes redundant narrative", func(t *testing.T) {
		view := reportView{
			Narratives: []reportNarrativeView{
				{ElementName: "Jati Diri"},
				{ElementName: "Dasar Literasi"},
			},
			Groups: []ReportGroupData{{
				GroupName: "Capaian Perkembangan",
				Rows: []reportRow{{
					No:            1,
					Subject:       "Jati Diri",
					FinalScoreStr: "MAMPU",
					RowFormat:     "B",
					InputType:     "select",
					Options:       []string{"MAMPU"},
				}},
			}},
		}

		normalizeReportView(&view)

		if len(view.Narratives) != 1 || view.Narratives[0].ElementName != "Dasar Literasi" {
			t.Fatalf("expected Dasar Literasi only, got %#v", view.Narratives)
		}
	})

	t.Run("numeric table element removes redundant narrative", func(t *testing.T) {
		view := reportView{
			Narratives: []reportNarrativeView{{ElementName: "Bahasa Jawa"}},
			Groups: []ReportGroupData{{
				GroupName: "Muatan Lokal",
				Rows: []reportRow{{
					No:            1,
					Subject:       "Bahasa Jawa",
					FinalScoreStr: "90",
					RowFormat:     "number",
				}},
			}},
		}

		normalizeReportView(&view)

		if len(view.Narratives) != 0 {
			t.Fatalf("numeric table element must not have a narrative card, got %#v", view.Narratives)
		}
		if len(view.Groups) != 1 || view.Groups[0].IsMatrix || len(view.Groups[0].Rows) != 1 {
			t.Fatalf("numeric table must remain intact: %#v", view.Groups)
		}
	})

	t.Run("narrative evidence rows are not treated as table titles", func(t *testing.T) {
		view := reportView{
			StudentName: "Ananda",
			Groups: []ReportGroupData{{
				GroupName: "Capaian Perkembangan",
				Rows: []reportRow{{
					Subject:       "Dasar Literasi & Sains",
					ParentSubject: "Capaian Perkembangan",
					RootSubject:   "Dasar Literasi & Sains",
					RowFormat:     "A",
					FinalScoreStr: "MAMPU",
				}},
			}},
		}

		normalizeReportView(&view)

		if len(view.Narratives) != 1 || view.Narratives[0].ElementName != "ELEMEN Dasar Literasi & Sains" {
			t.Fatalf("narrative_evidence row must still synthesize its card, got %#v", view.Narratives)
		}
	})
}
