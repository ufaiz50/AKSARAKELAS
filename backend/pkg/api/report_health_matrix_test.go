package api

import (
	"bytes"
	"strings"
	"testing"

	"github.com/jung-kurt/gofpdf"
	"golang-rest-api-template/pkg/models"
)

func floatPtr(v float64) *float64 { return &v }

func TestFormatHealthMetric(t *testing.T) {
	cases := []struct {
		value *float64
		unit  string
		want  string
	}{
		{nil, "KG", "-"},
		{floatPtr(0), "KG", "-"},
		{floatPtr(-1), "cm", "-"},
		{floatPtr(12), "KG", "12 KG"},
		{floatPtr(12.5), "KG", "12.5 KG"},
		{floatPtr(97), "cm", "97 cm"},
		{floatPtr(48.5), "cm", "48.5 cm"},
	}
	for _, tc := range cases {
		if got := formatHealthMetric(tc.value, tc.unit); got != tc.want {
			t.Errorf("formatHealthMetric(%v, %q) = %q, want %q", tc.value, tc.unit, got, tc.want)
		}
	}
}

func TestBuildReportHealthRows(t *testing.T) {
	empty := buildReportHealthRows(models.StudentHealthExamination{})
	if len(empty) != 0 {
		t.Fatalf("empty examination should not render a section, got %d rows", len(empty))
	}

	rows := buildReportHealthRows(models.StudentHealthExamination{
		NutritionStatus:   3,
		HairHead:          2,
		VisionEyes:        1,
		HearingEars:       3,
		Nose:              3,
		MouthTeeth:        2,
		Skin:              3,
		Nails:             3,
		BodyHygiene:       2,
		ClothingHygiene:   1,
		WeightKg:          floatPtr(12),
		HeightCm:          floatPtr(97),
		HeadCircumference: floatPtr(48.5),
	})
	if len(rows) != 13 {
		t.Fatalf("expected 13 KESEHATAN FISIK rows, got %d", len(rows))
	}
	for i, wantNo := range []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13} {
		if rows[i].No != wantNo {
			t.Errorf("row %d has No=%d, want %d", i, rows[i].No, wantNo)
		}
	}
	wantLabels := []string{
		"Status Gizi", "Kepala / Rambut", "Mata/ Penglihatan", "Pendengaran / Telinga",
		"Hidung", "Mulut/ Gigi", "Kulit", "Kuku", "Kebersihan Badan", "Kebersihan Pakaian",
		"Berat Badan", "Tinggi Badan", "Lingkar Kepala",
	}
	for i, label := range wantLabels {
		if rows[i].Label != label {
			t.Errorf("row %d label = %q, want %q", i+1, rows[i].Label, label)
		}
	}
	wantRatings := []int{3, 2, 1, 3, 3, 2, 3, 3, 2, 1}
	for i, rating := range wantRatings {
		if rows[i].IsMetric || rows[i].Rating != rating {
			t.Errorf("checklist row %d = %+v, want rating %d", i+1, rows[i], rating)
		}
	}
	wantMetrics := []struct {
		value    string
		isMetric bool
	}{
		{"12 KG", true}, {"97 cm", true}, {"48.5 cm", true},
	}
	for i, metric := range wantMetrics {
		row := rows[10+i]
		if !row.IsMetric || row.ValueStr != metric.value {
			t.Errorf("metric row %d = %+v, want %q", i+11, row, metric.value)
		}
	}

	// Measurements only are enough to render the section, with dashes for unset values.
	measurementsOnly := buildReportHealthRows(models.StudentHealthExamination{WeightKg: floatPtr(12.5)})
	if len(measurementsOnly) != 13 || measurementsOnly[11].ValueStr != "-" || measurementsOnly[12].ValueStr != "-" {
		t.Fatalf("measurement-only rows mismatched: %+v", measurementsOnly)
	}
}

func TestHealthRowsFromSnapshot(t *testing.T) {
	rows := healthRowsFromSnapshot([]reportHealthView{
		{Period: 1, Ratings: "Gizi Baik; rambut Kurang; mata Belum diisi; telinga Cukup; hidung Baik; mulut/gigi Baik; kulit Baik; kuku Baik; badan Cukup; pakaian Kurang", Measurements: "BB 18.5 kg; TB 100 cm; LK 50 cm"},
	})
	if len(rows) != 13 {
		t.Fatalf("expected 13 rows from legacy snapshot, got %d", len(rows))
	}
	if rows[0].Rating != 3 || rows[1].Rating != 1 || rows[2].Rating != 0 || rows[3].Rating != 2 {
		t.Fatalf("ratings parsed incorrectly: %+v", rows[:4])
	}
	if rows[10].ValueStr != "18.5 KG" || rows[11].ValueStr != "100 cm" || rows[12].ValueStr != "50 cm" {
		t.Fatalf("measurements parsed incorrectly: %+v", rows[10:])
	}

	// normalizeReportView keeps already-computed rows and revives legacy snapshots.
	view := reportView{Health: []reportHealthView{{Period: 1, Measurements: "BB 12 kg"}}}
	normalizeReportView(&view)
	if len(view.HealthRows) != 13 || view.HealthRows[10].ValueStr != "12 KG" {
		t.Fatalf("normalizeReportView did not rebuild health rows: %+v", view.HealthRows)
	}
	view.HealthRows = []reportHealthRow{{No: 1, Label: "custom", Rating: 3}}
	normalizeReportView(&view)
	if len(view.HealthRows) != 1 {
		t.Fatalf("normalizeReportView overwrote existing HealthRows: %+v", view.HealthRows)
	}
}

func TestReportHealthMatrixHTMLRendering(t *testing.T) {
	view := reportView{StudentName: "Ananda", HealthRows: buildReportHealthRows(models.StudentHealthExamination{
		NutritionStatus:   3,
		HairHead:          2,
		VisionEyes:        1,
		HearingEars:       3,
		Nose:              3,
		MouthTeeth:        3,
		Skin:              3,
		Nails:             3,
		BodyHygiene:       3,
		ClothingHygiene:   3,
		WeightKg:          floatPtr(12),
		HeightCm:          floatPtr(97),
		HeadCircumference: floatPtr(48.5),
	})}

	var buf bytes.Buffer
	if err := reportTemplate.Execute(&buf, view); err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, needle := range []string{
		"KESEHATAN FISIK", "PEMERIKSAAN KESEHATAN", "KURANG", "CUKUP", "BAIK",
		"Status Gizi", "Kebersihan Pakaian", "Berat Badan", "Tinggi Badan", "Lingkar Kepala",
		"12 KG", "97 cm", "48.5 cm", `colspan="3"`, "&#10003;",
	} {
		if !strings.Contains(html, needle) {
			t.Errorf("HTML preview missing %q", needle)
		}
	}
	if strings.Count(html, "&#10003;") != 10 {
		t.Errorf("expected exactly 10 checkmarks (one per checklist row), got %d", strings.Count(html, "&#10003;"))
	}

	// No health data -> no section at all.
	buf.Reset()
	if err := reportTemplate.Execute(&buf, reportView{}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(buf.String(), "KESEHATAN FISIK") {
		t.Fatal("empty health data should omit the KESEHATAN FISIK section")
	}
}

func TestReportHealthMatrixPDFRendering(t *testing.T) {
	repo := NewReportRepository(nil)
	view := reportView{StudentName: "Ananda", HealthRows: buildReportHealthRows(models.StudentHealthExamination{
		NutritionStatus:   3,
		HairHead:          1,
		WeightKg:          floatPtr(12),
		HeightCm:          floatPtr(97),
		HeadCircumference: floatPtr(48),
	})}

	pdf := gofpdf.New("P", "mm", "A4", "")
	pdf.SetCompression(false)
	repo.renderStudentReportPDF(pdf, view)
	if err := pdf.Error(); err != nil {
		t.Fatalf("PDF rendering failed: %v", err)
	}
	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		t.Fatalf("PDF output failed: %v", err)
	}
	out := buf.String()
	for _, needle := range []string{"KESEHATAN FISIK", "Status Gizi", "Berat Badan", "12 KG", "97 cm", "48 cm"} {
		if !strings.Contains(out, needle) {
			t.Errorf("PDF missing %q", needle)
		}
	}
}
