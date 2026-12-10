package api

import "testing"

// TestReportCategoryDisplayName covers the prettified fallbacks used when no
// report_categories master row exists for a category code.
func TestReportCategoryDisplayName(t *testing.T) {
	cases := map[string]string{
		"local_content":      "Muatan Lokal",
		"mulok":              "Muatan Lokal",
		"extracurricular":    "Ekstrakurikuler",
		"ekstrakurikuler":    "Ekstrakurikuler",
		"foundation_element": "Elemen Fase Pondasi",
		"pai":                "Muatan Pendidikan Agama Islam (PAI)",
		"ppra":               "Profil Pelajar Rahmatan lil 'Alamin (PPRA)",
		"custom_category":    "Custom Category",
	}
	for input, want := range cases {
		if got := prettifyReportCategoryName(input); got != want {
			t.Errorf("prettifyReportCategoryName(%q) = %q, want %q", input, got, want)
		}
	}
}

// TestReportCategoryGroupFilter ensures only leaf assessment rows of the
// requested category are kept (structural element rows are excluded).
func TestReportCategoryGroupFilter(t *testing.T) {
	groups := []ReportGroupData{{
		GroupName: "Capaian Perkembangan",
		Rows: []reportRow{
			{Category: "foundation_element", NodeType: "element", Subject: "Elemen"},
			{Category: "foundation_element", NodeType: "sub_element", Subject: "Sub Elemen"},
			{Category: "foundation_element", NodeType: "learning_objective", Subject: "TP 1"},
			{Category: "local_content", NodeType: "indicator", Subject: "Muatan Lokal"},
		},
	}}

	foundation := filterCategoryReportGroups(groups, "foundation_element", "Elemen Fase Pondasi")
	if len(foundation) != 1 || len(foundation[0].Rows) != 1 {
		t.Fatalf("foundation filter = %#v, want 1 group with 1 row", foundation)
	}
	if foundation[0].Rows[0].Subject != "TP 1" || foundation[0].GroupName != "Elemen Fase Pondasi" {
		t.Fatalf("unexpected foundation row/group: %#v", foundation[0])
	}

	local := filterCategoryReportGroups(groups, "local_content", "Muatan Lokal")
	if len(local) != 1 || len(local[0].Rows) != 1 || local[0].Rows[0].Subject != "Muatan Lokal" {
		t.Fatalf("local_content filter = %#v, want only the indicator row", local)
	}

	if got := filterCategoryReportGroups(groups, "pai", "PAI"); len(got) != 0 {
		t.Fatalf("missing category should return no groups, got %#v", got)
	}
}
