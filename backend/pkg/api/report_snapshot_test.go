package api

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/golang/mock/gomock"
	"github.com/jung-kurt/gofpdf"
	"github.com/stretchr/testify/assert"
	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/models"
	"gorm.io/gorm"
)

func TestReportSnapshotRoundTrip(t *testing.T) {
	original := reportView{
		StudentName: "Siswa Snapshot", ParentName: "Orang Tua", PrincipalName: "Kepala Sekolah",
		Narratives: []reportNarrativeView{{ElementName: "Jati Diri", Text: "Narasi final"}},
		Health:     []reportHealthView{{Period: 1, Measurements: "BB 18.5 kg"}},
	}
	data, err := json.Marshal(original)
	if err != nil {
		t.Fatal(err)
	}
	var frozen reportView
	if err := json.Unmarshal(data, &frozen); err != nil {
		t.Fatal(err)
	}
	normalizeReportView(&frozen)
	if frozen.ParentName != "Orang Tua" || frozen.Narratives[0].Text != "Narasi final" || frozen.Health[0].Period != 1 {
		t.Fatalf("snapshot lost report content: %#v", frozen)
	}
	if len(frozen.Narratives[0].PhotoSlots) != 3 {
		t.Fatalf("expected 3 photo slots on normalized narrative, got %d", len(frozen.Narratives[0].PhotoSlots))
	}
}

func TestReportMatrixParentChildAndNarrativeRendering(t *testing.T) {
	view := reportView{
		SchoolName:    "RA Al-Hikmah",
		SchoolAddress: "Jl. Pendidikan No. 1",
		SchoolNPSN:    "12345678",
		StudentName:   "Ahmad Fauzi",
		ClassName:     "TK B1",
		Semester:      1,
		AcademicYear:  "2026/2027",
		ParentName:    "Bapak Fauzi",
		HomeroomTeach: "Ibu Siti",
		PrincipalName: "Ibu Kepala",
		ReportPlace:   "Sleman",
		ReportDate:    "20 Juni 2026",
		Narratives: []reportNarrativeView{
			{
				ElementName: "Elemen Agama dan Budi Pekerti",
				Text:        "Alhamdulillah pada semester ini Ananda menunjukkan perkembangan sangat baik dalam mengenal ajaran agama dan mempraktikkan ibadah harian.",
			},
		},
		Groups: []ReportGroupData{
			{
				GroupName: "Muatan Lokal",
				Rows: []reportRow{
					{
						No:            1,
						ParentSubject: "Bahasa Arab",
						Subject:       "Mengenal kosa kata anggota tubuh menggunakan bahasa arab",
						FinalScoreStr: "Sangat Baik",
						RowFormat:     "B",
						InputType:     "select",
						Options:       []string{"Cukup", "Baik", "Sangat Baik"},
						Category:      "local_content",
						NodeType:      "indicator",
					},
					{
						No:            2,
						ParentSubject: "Bahasa Arab",
						Subject:       "Mengenal simbol angka menggunakan bahasa arab",
						FinalScoreStr: "Baik",
						RowFormat:     "B",
						InputType:     "select",
						Options:       []string{"Cukup", "Baik", "Sangat Baik"},
						Category:      "local_content",
						NodeType:      "indicator",
					},
					{
						No:            3,
						ParentSubject: "Bahasa Jawa",
						Subject:       "Melafalkan angka 1 - 10 menggunakan bahasa jawa krama",
						FinalScoreStr: "Sangat Baik",
						RowFormat:     "B",
						InputType:     "select",
						Options:       []string{"Cukup", "Baik", "Sangat Baik"},
						Category:      "local_content",
						NodeType:      "indicator",
					},
					{
						No:            4,
						ParentSubject: "TK MUSLIMAT NU 02 Kel B - Nilai Agama & Budi Pekerti",
						Subject:       "Mengenal ajaran agama dan mempraktikkan ibadah harian",
						FinalScoreStr: "Mampu",
						RowFormat:     "B",
						InputType:     "select",
						Options:       []string{"Perlu Bimbingan", "Mampu"},
						Category:      "foundation_element",
						NodeType:      "indicator",
					},
				},
			},
		},
	}

	normalizeReportView(&view)

	if len(view.Groups) != 1 {
		t.Fatalf("expected 1 matrix group, got %d", len(view.Groups))
	}
	grp := view.Groups[0]
	if !grp.IsMatrix {
		t.Fatalf("expected Muatan Lokal group to be recognized as matrix")
	}
	if len(grp.ParentBlocks) != 3 {
		t.Fatalf("expected 3 parent blocks (Bahasa Arab, Bahasa Jawa, Nilai Agama & Budi Pekerti), got %d", len(grp.ParentBlocks))
	}
	if grp.ParentBlocks[0].Title != "Bahasa Arab" || !grp.ParentBlocks[0].HasTitle || len(grp.ParentBlocks[0].Children) != 2 {
		t.Fatalf("unexpected Bahasa Arab block: %#v", grp.ParentBlocks[0])
	}
	if grp.ParentBlocks[1].Title != "Bahasa Jawa" || !grp.ParentBlocks[1].HasTitle || len(grp.ParentBlocks[1].Children) != 1 {
		t.Fatalf("unexpected Bahasa Jawa block: %#v", grp.ParentBlocks[1])
	}
	if grp.ParentBlocks[2].Title != "TK MUSLIMAT NU 02 Kel B - Nilai Agama & Budi Pekerti" || !grp.ParentBlocks[2].HasTitle || len(grp.ParentBlocks[2].Children) != 1 {
		t.Fatalf("unexpected Nilai Agama & Budi Pekerti block: %#v", grp.ParentBlocks[2])
	}

	// Verify HTML preview rendering
	var htmlBuf bytes.Buffer
	if err := reportTemplate.Execute(&htmlBuf, view); err != nil {
		t.Fatalf("failed to execute reportTemplate: %v", err)
	}
	htmlOut := htmlBuf.String()
	for _, expected := range []string{
		"@page { size: A4 portrait; margin: 10mm; }",
		"I. NILAI PERELEMEN",
		"ELEMEN AGAMA DAN BUDI PEKERTI",
		"LAMPIRAN ELEMEN AGAMA DAN BUDI PEKERTI",
		"II. MUATAN LOKAL",
		"CAPAIAN MUATAN LOKAL",
		"Bahasa Arab",
		"Bahasa Jawa",
		"TK MUSLIMAT NU 02 Kel B - Nilai Agama &amp; Budi Pekerti",
		"Mengenal ajaran agama dan mempraktikkan ibadah harian",
		"&#10003;",
		"Cetak / Simpan PDF",
	} {
		if !strings.Contains(htmlOut, expected) {
			t.Errorf("expected HTML preview to contain %q", expected)
		}
	}

	// Verify PDF rendering succeeds without errors
	pdf := gofpdf.New("P", "mm", "A4", "")
	repo := &reportRepository{}
	repo.renderStudentReportPDF(pdf, view)
	var pdfBuf bytes.Buffer
	if err := pdf.Output(&pdfBuf); err != nil {
		t.Fatalf("failed to output PDF: %v", err)
	}
	if pdfBuf.Len() == 0 {
		t.Fatalf("generated PDF is empty")
	}
}

func TestReportAdaptiveParentChildCoexistence(t *testing.T) {
	// Scenario:
	// 1. Nilai Agama & Budi Pekerti has 2 graded child indicators (ParentSubject set)
	// 2. Jati Diri is graded directly on parent book (ParentSubject == "")
	// 3. Dasar-Dasar Literasi is graded directly on parent book (ParentSubject == "")
	// All three must appear together in the matrix table!
	rows := []reportRow{
		{
			No:            1,
			ParentSubject: "TK MUSLIMAT NU 02 Kel B - Nilai Agama & Budi Pekerti",
			Subject:       "Mengenal ajaran agama dan mempraktikkan ibadah harian",
			FinalScoreStr: "Mampu",
			RowFormat:     "B",
			InputType:     "select",
			Options:       []string{"Perlu Bimbingan", "Mampu"},
			Category:      "foundation_element",
			NodeType:      "indicator",
		},
		{
			No:            2,
			ParentSubject: "TK MUSLIMAT NU 02 Kel B - Nilai Agama & Budi Pekerti",
			Subject:       "Menjaga kebersihan diri dan lingkungan sebagai rasa syukur",
			FinalScoreStr: "Mampu",
			RowFormat:     "B",
			InputType:     "select",
			Options:       []string{"Perlu Bimbingan", "Mampu"},
			Category:      "foundation_element",
			NodeType:      "indicator",
		},
		{
			No:            3,
			ParentSubject: "",
			Subject:       "TK MUSLIMAT NU 02 Kel B - Jati Diri",
			FinalScoreStr: "Mampu",
			RowFormat:     "B",
			InputType:     "select",
			Options:       []string{"Perlu Bimbingan", "Mampu"},
			Category:      "foundation_element",
			NodeType:      "element",
		},
		{
			No:            4,
			ParentSubject: "",
			Subject:       "TK MUSLIMAT NU 02 Kel B - Dasar-Dasar Literasi, Matematika, Sains, Teknologi, Rekayasa, dan Seni",
			FinalScoreStr: "Mampu",
			RowFormat:     "B",
			InputType:     "select",
			Options:       []string{"Perlu Bimbingan", "Mampu"},
			Category:      "foundation_element",
			NodeType:      "element",
		},
	}

	view := reportView{
		SchoolName:    "TK MUSLIMAT NU 02",
		StudentName:   "Siti Aminah",
		ClassName:     "Kel B",
		Semester:      1,
		AcademicYear:  "2026/2027",
		HomeroomTeach: "Hj. Fatimah, S.Pd.AUD",
		Groups: []ReportGroupData{
			{
				GroupName: "Capaian Perkembangan",
				Rows:      rows,
			},
		},
	}

	normalizeReportView(&view)

	if len(view.Groups) != 1 {
		t.Fatalf("expected 1 group, got %d", len(view.Groups))
	}
	blocks := view.Groups[0].ParentBlocks
	if len(blocks) != 3 {
		t.Fatalf("expected 3 parent blocks (Agama with children, Jati Diri standalone, Literasi standalone), got %d", len(blocks))
	}
	if !blocks[0].HasTitle || blocks[0].Title != "TK MUSLIMAT NU 02 Kel B - Nilai Agama & Budi Pekerti" || len(blocks[0].Children) != 2 {
		t.Fatalf("expected block 0 to be Agama header with 2 children, got %#v", blocks[0])
	}
	if blocks[1].HasTitle || len(blocks[1].Children) != 1 || blocks[1].Children[0].Subject != "TK MUSLIMAT NU 02 Kel B - Jati Diri" {
		t.Fatalf("expected block 1 to be standalone Jati Diri with grade, got %#v", blocks[1])
	}
	if blocks[2].HasTitle || len(blocks[2].Children) != 1 || !strings.Contains(blocks[2].Children[0].Subject, "Dasar-Dasar Literasi") {
		t.Fatalf("expected block 2 to be standalone Literasi with grade, got %#v", blocks[2])
	}

	var htmlBuf bytes.Buffer
	if err := reportTemplate.Execute(&htmlBuf, view); err != nil {
		t.Fatalf("failed to execute reportTemplate: %v", err)
	}
	htmlOut := htmlBuf.String()
	for _, expected := range []string{
		"Nilai Agama &amp; Budi Pekerti",
		"Mengenal ajaran agama dan mempraktikkan ibadah harian",
		"TK MUSLIMAT NU 02 Kel B - Jati Diri",
		"Dasar-Dasar Literasi, Matematika, Sains, Teknologi, Rekayasa, dan Seni",
		"Hj. Fatimah, S.Pd.AUD",
	} {
		if !strings.Contains(htmlOut, expected) {
			t.Errorf("expected HTML output to contain %q", expected)
		}
	}
}

func TestAssessmentTypeReportLayoutValidation(t *testing.T) {
	validLayouts := []string{"", "auto", "matrix_checklist", "narrative_evidence", "numeric_table", "MATRIX_CHECKLIST"}
	for _, layout := range validLayouts {
		normalized, msg := validateAssessmentReportLayout(layout)
		if msg != "" {
			t.Fatalf("expected layout %q to be valid, got error: %s", layout, msg)
		}
		if normalized == "" {
			t.Fatalf("expected non-empty normalized layout for %q", layout)
		}
	}

	if _, msg := validateAssessmentReportLayout("invalid_layout"); msg == "" {
		t.Fatalf("expected invalid report_layout to be rejected")
	}
}

func TestReportNarrativeEvidenceMovesOutOfMatrixAndSynthesizesNarrative(t *testing.T) {
	// Scenario:
	// - Existing narrative exists in view.Narratives (e.g., Nilai Agama & Budi Pekerti)
	// - Matrix table has Jati Diri (RowFormat == "B") AND Dasar Literasi & Sains (RowFormat == "A" / narrative_evidence)
	// Expected:
	// - Dasar Literasi & Sains MUST be removed from matrixRows
	// - Dasar Literasi & Sains MUST be added to view.Narratives even though len(view.Narratives) > 0
	// - Header becomes "ELEMEN DASAR LITERASI & SAINS" and Lampiran "LAMPIRAN ELEMEN DASAR LITERASI & SAINS" with 3 photo slots
	view := reportView{
		SchoolName:   "TK MUSLIMAT NU 02",
		StudentName:  "Ananda Putri",
		ClassName:    "Kel B",
		Semester:     1,
		AcademicYear: "2026/2027",
		Narratives: []reportNarrativeView{
			{
				ElementName: "Elemen Nilai Agama dan Budi Pekerti",
				Text:        "Ananda mampu mengenal ajaran agama dengan baik.",
			},
		},
		Groups: []ReportGroupData{
			{
				GroupName: "Capaian Perkembangan",
				Rows: []reportRow{
					{
						No:            1,
						Subject:       "Jati Diri",
						FinalScoreStr: "Mampu",
						RowFormat:     "B",
						InputType:     "select",
						Options:       []string{"Perlu Bimbingan", "Mampu"},
						Category:      "foundation_element",
						NodeType:      "element",
					},
					{
						No:            2,
						Subject:       "TK MUSLIMAT NU 02 Kel B - Dasar Literasi & Sains",
						FinalScoreStr: "Mampu",
						Notes:         "",
						RowFormat:     "A",
						InputType:     "select",
						Options:       []string{"Perlu Bimbingan", "Mampu"},
						Category:      "foundation_element",
						NodeType:      "element",
					},
				},
			},
		},
	}

	normalizeReportView(&view)

	// 1. Verify Dasar Literasi & Sains is NOT in matrixRows
	if len(view.Groups) != 1 {
		t.Fatalf("expected 1 group remaining, got %d", len(view.Groups))
	}
	if len(view.Groups[0].Rows) != 1 || view.Groups[0].Rows[0].Subject != "Jati Diri" {
		t.Fatalf("expected only Jati Diri in matrix rows, got %#v", view.Groups[0].Rows)
	}

	// 2. Verify Dasar Literasi & Sains is synthesized into view.Narratives alongside existing narrative
	if len(view.Narratives) != 2 {
		t.Fatalf("expected 2 narratives, got %d: %#v", len(view.Narratives), view.Narratives)
	}
	litNarrative := view.Narratives[1]
	if !strings.EqualFold(litNarrative.ElementName, "ELEMEN Dasar Literasi & Sains") {
		t.Fatalf("expected ElementName 'ELEMEN Dasar Literasi & Sains', got %q", litNarrative.ElementName)
	}
	if litNarrative.Text != fallbackNarrativeText {
		t.Fatalf("expected fallback narrative text %q, got %q", fallbackNarrativeText, litNarrative.Text)
	}
	if len(litNarrative.PhotoSlots) != 3 {
		t.Fatalf("expected 3 photo slots, got %d", len(litNarrative.PhotoSlots))
	}

	// 3. Verify HTML output has header and lampiran boxes and not matrix row for Dasar Literasi & Sains
	var htmlBuf bytes.Buffer
	if err := reportTemplate.Execute(&htmlBuf, view); err != nil {
		t.Fatalf("failed to execute reportTemplate: %v", err)
	}
	htmlOut := htmlBuf.String()
	for _, expected := range []string{
		"ELEMEN DASAR LITERASI &amp; SAINS",
		"LAMPIRAN ELEMEN DASAR LITERASI &amp; SAINS",
		"(Narasi capaian belum diisi di menu Elemen &amp; Capaian)",
	} {
		if !strings.Contains(htmlOut, expected) {
			t.Errorf("expected HTML output to contain %q", expected)
		}
	}
}

func TestUpdateAssessmentType_SuperAdminWithoutInputSchoolID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	mockDB := database.NewMockDatabase(ctrl)
	ctx := context.Background()
	repo := NewAssessmentTypeRepository(mockDB, &ctx)

	typeID := "11111111-2222-3333-4444-555555555555"

	// Record belongs to a specific school or global, super_admin sends PUT without school_id in body
	payload := map[string]interface{}{
		"report_layout": "narrative_evidence",
	}
	body, _ := json.Marshal(payload)
	req, _ := http.NewRequest(http.MethodPut, "/assessment-types/"+typeID, bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = req
	c.Params = gin.Params{{Key: "id", Value: typeID}}
	c.Set("role", "super_admin")
	c.Set("school_id", (*string)(nil))

	// Verify UpdateAssessmentType does not reject super_admin when input.SchoolID is nil,
	// instead proceeding to look up the record by ID (and returning 404 when not found).
	mockWhereID := database.NewMockDatabase(ctrl)
	mockFirst := database.NewMockDatabase(ctrl)
	mockDB.EXPECT().Where("id = ?", typeID).Return(mockWhereID)
	mockWhereID.EXPECT().First(gomock.Any()).Return(mockFirst)
	mockFirst.EXPECT().Error().Return(gorm.ErrRecordNotFound)

	repo.UpdateAssessmentType(c)

	if w.Code != http.StatusNotFound {
		t.Fatalf("expected UpdateAssessmentType for super_admin without input.SchoolID to bypass 400 and query DB (got %d: %s)", w.Code, w.Body.String())
	}
}

func TestReportNarrativeMappingFromScoreRule(t *testing.T) {
	atID := "type-select-bb-mb"
	optBB := "BB"
	optMB := "MB"
	mappings := []models.BookNarrativeMapping{
		{
			UUIDPrimaryKey:   models.UUIDPrimaryKey{ID: "map-1"},
			AssessmentTypeID: atID,
			InputType:        "select",
			OptionValue:      &optBB,
			Narrative:        "narasi BB untuk [NAMA_ANANDA]",
		},
		{
			UUIDPrimaryKey:   models.UUIDPrimaryKey{ID: "map-2"},
			AssessmentTypeID: atID,
			InputType:        "select",
			OptionValue:      &optMB,
			Narrative:        "narasi MB untuk [NAMA_ANANDA]",
		},
	}

	view := reportView{
		SchoolName:   "TK MUSLIMAT NU 02",
		StudentName:  "Ananda Putri",
		ClassName:    "Kel B",
		Semester:     1,
		AcademicYear: "2026/2027",
		Groups: []ReportGroupData{
			{
				GroupName: "Capaian Perkembangan",
				Rows: []reportRow{
					{
						No:                1,
						Subject:           "TK MUSLIMAT NU 02 Kel B - Dasar Literasi & Sains",
						FinalScoreStr:     "BB",
						RowFormat:         "A",
						InputType:         "select",
						Options:           []string{"BB", "MB", "BSH", "BSB"},
						Category:          "foundation_element",
						NodeType:          "element",
						AssessmentTypeID:  &atID,
						NarrativeMappings: mappings,
					},
				},
			},
		},
	}

	normalizeReportView(&view)

	if len(view.Narratives) != 1 {
		t.Fatalf("expected 1 narrative, got %d", len(view.Narratives))
	}
	if view.Narratives[0].Text != "narasi BB untuk Ananda Putri" {
		t.Fatalf("expected narrative text %q, got %q", "narasi BB untuk Ananda Putri", view.Narratives[0].Text)
	}
}

func TestReportChildIndicatorsWithNarrativeEvidenceBecomeSingleParagraphNotSequence(t *testing.T) {
	// Rule: "jika dia narasi maka semua point di jadikan paragrap bukan sequence"
	// Scenario:
	// - In PENILAIAN KELOMPOK B2:
	//   * Agama & Budi Pekerti + Jati Diri use ["PERLU BIMBINGAN", "MAMPU"] (report_layout == "matrix_checklist", RowFormat == "B")
	//   * Dasar Literasi & Sains uses ["BB", "MB", "BSH", "BSB"] and has report_layout == "narrative_evidence" (RowFormat == "A")
	//   * Teacher graded child indicators 3.1.3, 3.1.4, 3.1.6 under Dasar Literasi & Sains with "MB" and mapping "narasi MB"
	// Expected:
	// 1. Dasar Literasi & Sains MUST NOT appear as a sequence checklist table in Section II.
	// 2. All child indicator points (3.1.3, 3.1.4, 3.1.6) are cleaned of leading numbering and trailing taxonomy codes
	//    and joined into a single narrative paragraph in Section I (view.Narratives), followed by 3 photo slots.
	// 3. Agama & Budi Pekerti and Jati Diri remain in Section II matrix checklist table.
	atID := "at-narrative-bb-mb"
	optMB := "MB"
	mappings := []models.BookNarrativeMapping{
		{
			UUIDPrimaryKey:   models.UUIDPrimaryKey{ID: "map-mb"},
			AssessmentTypeID: atID,
			InputType:        "select",
			OptionValue:      &optMB,
			Narrative:        "narasi MB",
		},
	}

	view := reportView{
		SchoolName:   "TK MUSLIMAT NU 02",
		StudentName:  "Andin Setia Putri",
		ClassName:    "Kelompok B2",
		Semester:     1,
		AcademicYear: "2026/2027",
		Groups: []ReportGroupData{
			{
				GroupName: "PENILAIAN KELOMPOK B2",
				Rows: []reportRow{
					{
						No:            1,
						ParentSubject: "Nilai Agama & Budi Pekerti",
						Subject:       "1.1.1 Mengenal ajaran agama",
						FinalScoreStr: "MAMPU",
						RowFormat:     "B",
						InputType:     "select",
						Options:       []string{"PERLU BIMBINGAN", "MAMPU"},
						Category:      "foundation_element",
						NodeType:      "indicator",
					},
					{
						No:            2,
						ParentSubject: "",
						Subject:       "Jati Diri",
						FinalScoreStr: "MAMPU",
						RowFormat:     "B",
						InputType:     "select",
						Options:       []string{"PERLU BIMBINGAN", "MAMPU"},
						Category:      "foundation_element",
						NodeType:      "element",
					},
					{
						No:                3,
						ParentSubject:     "TK MUSLIMAT NU 02 Kel B - Dasar Literasi & Sains",
						Subject:           "3.1.3. Menceritakan kembali isi cerita/dongeng yang telah didengar (C3)",
						FinalScoreStr:     "MB",
						RowFormat:         "A",
						InputType:         "select",
						Options:           []string{"BB", "MB", "BSH", "BSB"},
						Category:          "foundation_element",
						NodeType:          "indicator",
						AssessmentTypeID:  &atID,
						NarrativeMappings: mappings,
					},
					{
						No:                4,
						ParentSubject:     "TK MUSLIMAT NU 02 Kel B - Dasar Literasi & Sains",
						Subject:           "3.1.4. Mengekspresikan pikiran dan perasaan secara lisan dengan bahasa yang jelas (A5)",
						FinalScoreStr:     "MB",
						RowFormat:         "A",
						InputType:         "select",
						Options:           []string{"BB", "MB", "BSH", "BSB"},
						Category:          "foundation_element",
						NodeType:          "indicator",
						AssessmentTypeID:  &atID,
						NarrativeMappings: mappings,
					},
					{
						No:                5,
						ParentSubject:     "TK MUSLIMAT NU 02 Kel B - Dasar Literasi & Sains",
						Subject:           "3.1.6. Menyebutkan kosa kata baru (P5)",
						FinalScoreStr:     "MB",
						RowFormat:         "A",
						InputType:         "select",
						Options:           []string{"BB", "MB", "BSH", "BSB"},
						Category:          "foundation_element",
						NodeType:          "indicator",
						AssessmentTypeID:  &atID,
						NarrativeMappings: mappings,
					},
				},
			},
		},
	}

	normalizeReportView(&view)

	// 1. Narrative synthesized into Section I as a single flowing paragraph
	if len(view.Narratives) != 1 {
		t.Fatalf("expected 1 narrative in Section I, got %d", len(view.Narratives))
	}
	if !strings.EqualFold(view.Narratives[0].ElementName, "ELEMEN Dasar Literasi & Sains") {
		t.Fatalf("unexpected narrative element name: %q", view.Narratives[0].ElementName)
	}
	expectedParagraph := "Pada elemen Dasar Literasi & Sains, Ananda Andin Setia Putri mulai berkembang dan memerlukan stimulasi pendampingan dalam menceritakan kembali isi cerita/dongeng yang telah didengar (narasi MB), mengekspresikan pikiran dan perasaan secara lisan dengan bahasa yang jelas (narasi MB), serta menyebutkan kosa kata baru (narasi MB)."
	if view.Narratives[0].Text != expectedParagraph {
		t.Fatalf("expected narrative paragraph:\n%q\ngot:\n%q", expectedParagraph, view.Narratives[0].Text)
	}
	if len(view.Narratives[0].PhotoSlots) != 3 {
		t.Fatalf("expected 3 photo slots, got %d", len(view.Narratives[0].PhotoSlots))
	}

	// 2. Child indicators 3.1.3, 3.1.4, 3.1.6 MUST NOT appear in Section II matrix rows
	if len(view.Groups) != 1 {
		t.Fatalf("expected 1 group, got %d", len(view.Groups))
	}
	grp := view.Groups[0]
	if len(grp.Rows) != 2 {
		t.Fatalf("expected only 2 matrix rows (Agama & Jati Diri) in Section II, got %d: %#v", len(grp.Rows), grp.Rows)
	}
	if len(grp.MatrixTables) != 1 {
		t.Fatalf("expected 1 MatrixTable for PERLU BIMBINGAN|MAMPU, got %d", len(grp.MatrixTables))
	}
	if optionsSignature(grp.MatrixTables[0].Options) != "PERLU BIMBINGAN|MAMPU" {
		t.Fatalf("expected table options PERLU BIMBINGAN|MAMPU, got %v", grp.MatrixTables[0].Options)
	}

	// 3. Verify HTML & PDF renderers output the paragraph in Section I and do not render BB/MB/BSH/BSB table in Section II
	var htmlBuf bytes.Buffer
	if err := reportTemplate.Execute(&htmlBuf, view); err != nil {
		t.Fatalf("failed to execute reportTemplate: %v", err)
	}
	htmlOut := htmlBuf.String()
	for _, expected := range []string{
		"I. NILAI PERELEMEN",
		"ELEMEN DASAR LITERASI &amp; SAINS",
		"LAMPIRAN ELEMEN DASAR LITERASI &amp; SAINS",
		"Pada elemen Dasar Literasi &amp; Sains, Ananda Andin Setia Putri mulai berkembang dan memerlukan stimulasi pendampingan dalam menceritakan kembali isi cerita/dongeng yang telah didengar (narasi MB), mengekspresikan pikiran dan perasaan secara lisan dengan bahasa yang jelas (narasi MB), serta menyebutkan kosa kata baru (narasi MB).",
		"PERLU BIMBINGAN",
		"MAMPU",
	} {
		if !strings.Contains(htmlOut, expected) {
			t.Errorf("expected HTML output to contain %q", expected)
		}
	}
	for _, forbidden := range []string{
		"3.1.3.",
		"(C3)",
		"(A5)",
		"(P5)",
		"<th class=\"col-opt\">BB</th>",
		"<th class=\"col-opt\">MB</th>",
	} {
		if strings.Contains(htmlOut, forbidden) {
			t.Errorf("expected HTML output NOT to contain sequence table / raw code %q", forbidden)
		}
	}

	pdf := gofpdf.New("P", "mm", "A4", "")
	repo := &reportRepository{}
	repo.renderStudentReportPDF(pdf, view)
	var pdfBuf bytes.Buffer
	if err := pdf.Output(&pdfBuf); err != nil {
		t.Fatalf("failed to output PDF: %v", err)
	}
	if pdfBuf.Len() == 0 {
		t.Fatalf("generated PDF is empty")
	}
}

func TestReportMixedScoreChildIndicatorsGroupedIntoSmartParagraph(t *testing.T) {
	atID := "at-narrative-bb-mb"
	optBSB := "BSB"
	optBSH := "BSH"
	optMB := "MB"
	optBB := "BB"
	mappings := []models.BookNarrativeMapping{
		{
			UUIDPrimaryKey:   models.UUIDPrimaryKey{ID: "map-bsb"},
			AssessmentTypeID: atID,
			InputType:        "select",
			OptionValue:      &optBSB,
			Narrative:        "narasi BSB",
		},
		{
			UUIDPrimaryKey:   models.UUIDPrimaryKey{ID: "map-bsh"},
			AssessmentTypeID: atID,
			InputType:        "select",
			OptionValue:      &optBSH,
			Narrative:        "narasi BSH",
		},
		{
			UUIDPrimaryKey:   models.UUIDPrimaryKey{ID: "map-mb"},
			AssessmentTypeID: atID,
			InputType:        "select",
			OptionValue:      &optMB,
			Narrative:        "narasi MB",
		},
		{
			UUIDPrimaryKey:   models.UUIDPrimaryKey{ID: "map-bb"},
			AssessmentTypeID: atID,
			InputType:        "select",
			OptionValue:      &optBB,
			Narrative:        "narasi BB",
		},
	}

	rows := []reportRow{
		{
			No:                1,
			ParentSubject:     "TK MUSLIMAT NU 02 Kel B - Dasar Literasi & Sains",
			Subject:           "3.1.3. Menceritakan kembali isi cerita/dongeng yang telah didengar (C3)",
			FinalScoreStr:     "BSB",
			RowFormat:         "A",
			InputType:         "select",
			Options:           []string{"BB", "MB", "BSH", "BSB"},
			Category:          "foundation_element",
			NodeType:          "indicator",
			AssessmentTypeID:  &atID,
			NarrativeMappings: mappings,
		},
		{
			No:                2,
			ParentSubject:     "TK MUSLIMAT NU 02 Kel B - Dasar Literasi & Sains",
			Subject:           "3.1.4. Mengekspresikan pikiran dan perasaan secara lisan dengan bahasa yang jelas (A5)",
			FinalScoreStr:     "BSH",
			RowFormat:         "A",
			InputType:         "select",
			Options:           []string{"BB", "MB", "BSH", "BSB"},
			Category:          "foundation_element",
			NodeType:          "indicator",
			AssessmentTypeID:  &atID,
			NarrativeMappings: mappings,
		},
		{
			No:                3,
			ParentSubject:     "TK MUSLIMAT NU 02 Kel B - Dasar Literasi & Sains",
			Subject:           "3.1.6. Menyebutkan kosa kata baru (P5)",
			FinalScoreStr:     "BSH",
			RowFormat:         "A",
			InputType:         "select",
			Options:           []string{"BB", "MB", "BSH", "BSB"},
			Category:          "foundation_element",
			NodeType:          "indicator",
			AssessmentTypeID:  &atID,
			NarrativeMappings: mappings,
		},
	}

	got := composeNarrativeParagraphFromRows("TK MUSLIMAT NU 02 Kel B - Dasar Literasi & Sains", "Andin Setia Putri", rows)
	expected := "Pada elemen Dasar Literasi & Sains, Ananda Andin Setia Putri telah berkembang sangat baik dalam menceritakan kembali isi cerita/dongeng yang telah didengar (narasi BSB).\nSelanjutnya, Ananda berkembang sesuai harapan dalam mengekspresikan pikiran dan perasaan secara lisan dengan bahasa yang jelas (narasi BSH) serta menyebutkan kosa kata baru (narasi BSH)."
	if got != expected {
		t.Fatalf("expected mixed narrative paragraph:\n%q\ngot:\n%q", expected, got)
	}

	// Test MAMPU & PERLU BIMBINGAN mixed scale
	mampuRows := []reportRow{
		{
			No:            1,
			ParentSubject: "Elemen Jati Diri",
			Subject:       "2.1.1 Mengelola emosi diri",
			FinalScoreStr: "PERLU BIMBINGAN",
			RowFormat:     "A",
			NodeType:      "indicator",
		},
		{
			No:            2,
			ParentSubject: "Elemen Jati Diri",
			Subject:       "2.1.2 Menunjukkan sikap mandiri",
			FinalScoreStr: "MAMPU",
			RowFormat:     "A",
			NodeType:      "indicator",
		},
	}
	gotMampu := composeNarrativeParagraphFromRows("Elemen Jati Diri", "Budi", mampuRows)
	expectedMampu := "Pada elemen Jati Diri, Ananda Budi telah mampu dalam menunjukkan sikap mandiri.\nSementara itu, Ananda masih memerlukan bimbingan dan pendampingan dalam mengelola emosi diri."
	if gotMampu != expectedMampu {
		t.Fatalf("expected MAMPU/PERLU BIMBINGAN paragraph:\n%q\ngot:\n%q", expectedMampu, gotMampu)
	}
}

func TestReportCustomTemplateMentioningIndicatorIsNotDuplicated(t *testing.T) {
	atID := "at-custom-mentions-indicator"
	optBSH := "BSH"
	mappings := []models.BookNarrativeMapping{
		{
			UUIDPrimaryKey:   models.UUIDPrimaryKey{ID: "map-custom"},
			AssessmentTypeID: atID,
			InputType:        "select",
			OptionValue:      &optBSH,
			Narrative:        "Ananda menceritakan kembali isi cerita dan dongeng yang telah didengar dengan lancar",
		},
	}

	rows := []reportRow{
		{
			No:                1,
			ParentSubject:     "Dasar Literasi & Sains",
			Subject:           "3.1.3. Menceritakan kembali isi cerita/dongeng yang telah didengar (C3)",
			FinalScoreStr:     "BSH",
			RowFormat:         "A",
			InputType:         "select",
			NodeType:          "indicator",
			AssessmentTypeID:  &atID,
			NarrativeMappings: mappings,
		},
		{
			No:            2,
			ParentSubject: "Dasar Literasi & Sains",
			Subject:       "3.1.6. Menyebutkan kosa kata baru (P5)",
			FinalScoreStr: "BSH",
			RowFormat:     "A",
			InputType:     "select",
			NodeType:      "indicator",
		},
	}

	got := composeNarrativeParagraphFromRows("Dasar Literasi & Sains", "Andin", rows)
	expected := "Pada elemen Dasar Literasi & Sains, Ananda Andin telah berkembang sesuai harapan dalam menyebutkan kosa kata baru. Ananda menceritakan kembali isi cerita dan dongeng yang telah didengar dengan lancar."
	if got != expected {
		t.Fatalf("expected narrative without duplicated indicator:\n%q\ngot:\n%q", expected, got)
	}
	if strings.Contains(got, "(Ananda menceritakan") {
		t.Fatalf("custom narrative must not be appended in parentheses: %q", got)
	}
}

func TestReportHeaderWithSchoolLogoAndStyling(t *testing.T) {
	// 1x1 transparent PNG base64
	sampleLogo := "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNkYAAAAAYAAjCB0C8AAAAtdEVYdFNvZnR3YXJlAGJ5LmdvZnBkZgoAAA=="

	view := reportView{
		SchoolName:     "TK MUSLIMAT NU 02",
		SchoolLogo:     sampleLogo,
		SchoolAddress:  "Jl. Laut RT.02/RW 03",
		SchoolNPSN:     "20358521",
		PrincipalName:  "TITIK KASTIWATI",
		PrincipalNIP:   "197505052000032001",
		StudentName:    "Ananda Raisya Putri",
		ClassName:      "Kelompok B",
		Semester:       1,
		AcademicYear:   "2026/2027",
		HomeroomTeach:  "MIMIN MAFIDATUL KHOIRIYAH",
		ParentName:     "Budi Santoso",
		SickDays:       0,
		PermissionDays: 1,
		AbsentDays:     0,
		HomeroomNote:   "Alhamdulillah, Ananda Raisya menunjukkan perkembangan yang luar biasa membanggakan...",
		Narratives: []reportNarrativeView{
			{
				ElementName: "Nilai Agama & Budi Pekerti",
				Text:        "Ananda Raisya sangat baik dalam mengenal ciptaan Allah dan berdoa.",
			},
		},
	}
	normalizeReportView(&view)

	var buf bytes.Buffer
	if err := reportTemplate.Execute(&buf, view); err != nil {
		t.Fatalf("failed to render HTML with logo: %v", err)
	}
	out := buf.String()

	if !strings.Contains(out, sampleLogo) {
		t.Errorf("HTML should contain school logo")
	}
	if !strings.Contains(out, "class=\"school-logo\"") {
		t.Errorf("HTML should have class school-logo")
	}
	if !strings.Contains(out, "#059669") {
		t.Errorf("HTML should use emerald green accent #059669")
	}
	if !strings.Contains(out, "197505052000032001") {
		t.Errorf("HTML should contain principal NIP")
	}

	// Verify PDF rendering with logo
	pdf := gofpdf.New("P", "mm", "A4", "")
	repo := &reportRepository{}
	repo.renderStudentReportPDF(pdf, view)
	var pdfBuf bytes.Buffer
	if err := pdf.Output(&pdfBuf); err != nil {
		t.Fatalf("failed to output PDF with logo: %v", err)
	}
}

func TestReportSignatureNIP_ConditionalRenderingHTMLAndPDF(t *testing.T) {
	t.Run("renders_2_row_layout_with_nips_and_bold_underlined_names", func(t *testing.T) {
		view := reportView{
			SchoolName:       "TK Negeri Pembina Kendal",
			StudentName:      "Aisyah",
			ClassName:        "Kelas A-1",
			Semester:         1,
			AcademicYear:     "2026/2027",
			ReportPlace:      "Kendal",
			ReportDate:       "19 Desember 2026",
			ParentName:       "Bapak Ahmad",
			HomeroomTeach:    "Muslimah, S.Pd",
			HomeroomTeachNIP: "  198001012010012001  ",
			PrincipalName:    "Munsifah, S.Pd",
			PrincipalNIP:     "  197505052000032002  ",
		}
		normalizeReportView(&view)

		var htmlBuf bytes.Buffer
		if err := reportTemplate.Execute(&htmlBuf, view); err != nil {
			t.Fatalf("reportTemplate failed: %v", err)
		}
		htmlOut := htmlBuf.String()
		for _, want := range []string{
			`<div class="footer-sigs-wrap">`,
			`<div class="footer-sigs-row1">`,
			`<div class="footer-sigs-row2">`,
			`Mengetahui :`,
			`Orang Tua Siswa`,
			`Kendal, 19 Desember 2026`,
			`Wali Kelas`,
			`Kepala TK Negeri Pembina Kendal`,
			`<p class="sig-name"><u><strong>Bapak Ahmad</strong></u></p>`,
			`<p class="sig-name"><u><strong>Muslimah, S.Pd</strong></u></p>`,
			`<p class="sig-name"><u><strong>Munsifah, S.Pd</strong></u></p>`,
			`<p class="sig-nip">NIP. 198001012010012001</p>`,
			`<p class="sig-nip">NIP. 197505052000032002</p>`,
		} {
			if !strings.Contains(htmlOut, want) {
				t.Errorf("expected HTML to contain %q", want)
			}
		}
		if strings.Contains(htmlOut, "Orang Tua / Wali") {
			t.Errorf("HTML must not contain old label 'Orang Tua / Wali'")
		}
		// Ensure footer signature styles remain completely borderless
		assert.NotContains(t, htmlOut, `.footer-sigs-wrap { border`)
		assert.NotContains(t, htmlOut, `.footer-sigs-row1 { border`)
		assert.NotContains(t, htmlOut, `.footer-sigs-row2 { border`)

		pdf := gofpdf.New("P", "mm", "A4", "")
		pdf.SetCompression(false)
		repo := &reportRepository{}
		repo.renderStudentReportPDF(pdf, view)
		var pdfBuf bytes.Buffer
		if err := pdf.Output(&pdfBuf); err != nil {
			t.Fatalf("pdf output failed: %v", err)
		}
		pdfOut := pdfBuf.String()
		for _, want := range []string{
			"Mengetahui :",
			"Orang Tua Siswa",
			"Kendal, 19 Desember 2026",
			"Wali Kelas",
			"Kepala TK Negeri Pembina Kendal",
			"Bapak Ahmad",
			"Muslimah, S.Pd",
			"Munsifah, S.Pd",
			"NIP. 198001012010012001",
			"NIP. 197505052000032002",
		} {
			if !strings.Contains(pdfOut, want) {
				t.Errorf("expected PDF to contain %q", want)
			}
		}
	})

	t.Run("hides_nip_label_completely_when_empty_and_falls_back_kepala_sekolah", func(t *testing.T) {
		view := reportView{
			SchoolName:       "   ",
			StudentName:      "Aisyah",
			ClassName:        "Kelas A-1",
			Semester:         1,
			AcademicYear:     "2026/2027",
			ParentName:       "Bapak Ahmad",
			HomeroomTeach:    "Muslimah, S.Pd",
			HomeroomTeachNIP: "   \t  ",
			PrincipalName:    "Munsifah, S.Pd",
			PrincipalNIP:     "",
		}
		normalizeReportView(&view)

		var htmlBuf bytes.Buffer
		if err := reportTemplate.Execute(&htmlBuf, view); err != nil {
			t.Fatalf("reportTemplate failed: %v", err)
		}
		htmlOut := htmlBuf.String()
		if strings.Contains(htmlOut, `class="sig-nip"`) || strings.Contains(htmlOut, "NIP.") || strings.Contains(htmlOut, "NIP:") {
			t.Errorf("HTML must hide NIP label completely when empty/whitespace")
		}
		if !strings.Contains(htmlOut, `Kepala Sekolah`) {
			t.Errorf("HTML must fall back to Kepala Sekolah when SchoolName is blank")
		}

		pdf := gofpdf.New("P", "mm", "A4", "")
		pdf.SetCompression(false)
		repo := &reportRepository{}
		repo.renderStudentReportPDF(pdf, view)
		var pdfBuf bytes.Buffer
		if err := pdf.Output(&pdfBuf); err != nil {
			t.Fatalf("pdf output failed: %v", err)
		}
		pdfOut := pdfBuf.String()
		if strings.Contains(pdfOut, "NIP.") || strings.Contains(pdfOut, "NIP:") {
			t.Errorf("PDF must hide NIP label completely when empty/whitespace")
		}
		if !strings.Contains(pdfOut, "Kepala Sekolah") {
			t.Errorf("PDF must fall back to Kepala Sekolah when SchoolName is blank")
		}
	})

	t.Run("snapshot_roundtrip_preserves_both_nips", func(t *testing.T) {
		original := reportView{
			StudentName:      "Siswa Final",
			PrincipalName:    "Munsifah",
			PrincipalNIP:     "19750505",
			HomeroomTeach:    "Muslimah",
			HomeroomTeachNIP: "19800101",
		}
		data, err := json.Marshal(original)
		if err != nil {
			t.Fatal(err)
		}
		var frozen reportView
		if err := json.Unmarshal(data, &frozen); err != nil {
			t.Fatal(err)
		}
		normalizeReportView(&frozen)
		if frozen.PrincipalNIP != "19750505" || frozen.HomeroomTeachNIP != "19800101" {
			t.Fatalf("expected snapshot NIPs preserved, got principal=%q homeroom=%q", frozen.PrincipalNIP, frozen.HomeroomTeachNIP)
		}
	})
}

func TestFinalizedSnapshotReadsLiveReportWatermarkEnabledWithoutMutatingHash(t *testing.T) {
	gin.SetMode(gin.TestMode)
	schoolID := "11111111-1111-1111-1111-111111111111"
	studentID := "33333333-0000-0000-0000-000000000099"

	// Frozen snapshot was created before watermark was enabled (false, no SchoolLogo).
	frozenView := reportView{
		ReportTitle:            "LAPORAN CAPAIAN PERKEMBANGAN PESERTA DIDIK",
		SchoolName:             "TK Negeri Pembina Kab Kendal",
		SchoolLogo:             "",
		ReportWatermarkEnabled: false,
		StudentName:            "Ananda Final",
		ClassName:              "Kelompok B1",
		Semester:               1,
		AcademicYear:           "2026/2027",
		ReportStatus:           string(models.ReportCardFinalized),
		Narratives: []reportNarrativeView{
			{ElementName: "ELEMEN NILAI AGAMA", Text: "Frozen narrative text."},
		},
	}
	snapshotBytes, err := json.Marshal(frozenView)
	assert.NoError(t, err)
	originalHash := fmt.Sprintf("%x", sha256.Sum256(snapshotBytes))

	liveWatermarkEnabled := true
	liveLogo := testLogoDataURL

	db, drv := openRWScriptedGormDB(t, func(_ context.Context, query string, args []interface{}) ([]string, [][]driver.Value, error) {
		switch {
		case strings.Contains(query, `FROM "students"`):
			return []string{"id", "school_id", "nama"}, [][]driver.Value{{studentID, schoolID, "Ananda Final"}}, nil
		case strings.Contains(query, `FROM "report_cards"`):
			return []string{"id", "school_id", "student_id", "semester", "academic_year", "status", "snapshot", "snapshot_hash"}, [][]driver.Value{
				{"rc-frozen-1", schoolID, studentID, int64(1), "2026/2027", string(models.ReportCardFinalized), snapshotBytes, originalHash},
			}, nil
		case strings.Contains(query, `FROM "schools"`):
			// Ensure query is scoped to frozen.SchoolID
			assert.Contains(t, args, schoolID)
			return []string{"logo", "report_watermark_enabled"}, [][]driver.Value{
				{liveLogo, liveWatermarkEnabled},
			}, nil
		default:
			return []string{}, nil, nil
		}
	}, nil)

	repo := NewReportRepository(db)

	// 1. Live flag true + fallback logo applied at render time
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/reports/students/"+studentID+"/preview?academic_year=2026/2027&semester=1", nil)
	c.Set("role", "admin")
	c.Set("school_id", &schoolID)

	got, status, err := repo.buildReportView(studentID, c)
	assert.NoError(t, err)
	assert.Equal(t, http.StatusOK, status)
	assert.True(t, got.ReportWatermarkEnabled, "finalized report must read live report_watermark_enabled=true")
	assert.Equal(t, liveLogo, got.SchoolLogo, "empty snapshot SchoolLogo must fall back to live school.Logo")
	assert.Equal(t, "TK Negeri Pembina Kab Kendal", got.SchoolName)
	assert.Equal(t, "Frozen narrative text.", got.Narratives[0].Text)

	// Verify HTML preview includes watermark when live flag is true
	wHTML := httptest.NewRecorder()
	cHTML, _ := gin.CreateTestContext(wHTML)
	cHTML.Params = gin.Params{{Key: "student_id", Value: studentID}}
	cHTML.Request = httptest.NewRequest(http.MethodGet, "/api/v1/reports/students/"+studentID+"/preview-html?academic_year=2026/2027&semester=1", nil)
	cHTML.Set("role", "admin")
	cHTML.Set("school_id", &schoolID)
	repo.PreviewReportCardStudentHTML(cHTML)
	assert.Equal(t, http.StatusOK, wHTML.Code)
	assert.Contains(t, wHTML.Body.String(), `class="report-logo-wm"`)

	// 2. Flip live flag to false -> finalized report immediately stops rendering watermark
	liveWatermarkEnabled = false
	gotOff, statusOff, errOff := repo.buildReportView(studentID, c)
	assert.NoError(t, errOff)
	assert.Equal(t, http.StatusOK, statusOff)
	assert.False(t, gotOff.ReportWatermarkEnabled, "finalized report must read live report_watermark_enabled=false")

	// 3. Stored snapshot & snapshot_hash in DB MUST NOT be mutated (zero writes!)
	drv.mu.Lock()
	execCount := len(drv.execs)
	drv.mu.Unlock()
	assert.Equal(t, 0, execCount, "reading finalized report must never mutate report_cards snapshot or snapshot_hash")
	assert.Equal(t, originalHash, fmt.Sprintf("%x", sha256.Sum256(snapshotBytes)))
}

func TestReportCardDateFormatting_HTMLAndPDF(t *testing.T) {
	englishMonths := []string{
		"January", "February", "March", "April", "May", "June",
		"July", "August", "September", "October", "November", "December",
	}

	t.Run("normalizeReportView_and_render_HTML_PDF", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			in   string
			want string
		}{
			{"iso_december", "2026-12-19", "19 Desember 2026"},
			{"iso_january", "2026-01-05", "5 Januari 2026"},
			{"already_formatted", "20 Juni 2026", "20 Juni 2026"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				view := reportView{
					SchoolName:    "TK Muslimat NU 01",
					StudentName:   "Aisyah",
					ClassName:     "Kelas A-1",
					Semester:      1,
					AcademicYear:  "2026/2027",
					ReportPlace:   "Kendal",
					ReportDate:    tc.in,
					ParentName:    "Bapak Ahmad",
					HomeroomTeach: "Muslimah, S.Pd",
					PrincipalName: "Munsifah, S.Pd",
				}
				normalizeReportView(&view)
				assert.Equal(t, tc.want, view.ReportDate)

				wantFull := "Kendal, " + tc.want
				var htmlBuf bytes.Buffer
				assert.NoError(t, reportTemplate.Execute(&htmlBuf, view))
				assert.Contains(t, htmlBuf.String(), wantFull)
				if strings.Contains(tc.in, "-") {
					assert.NotContains(t, htmlBuf.String(), "Kendal, "+tc.in)
				}

				pdf := gofpdf.New("P", "mm", "A4", "")
				pdf.SetCompression(false)
				repo := &reportRepository{}
				repo.renderStudentReportPDF(pdf, view)
				var pdfBuf bytes.Buffer
				assert.NoError(t, pdf.Output(&pdfBuf))
				assert.Contains(t, pdfBuf.String(), wantFull)
				if strings.Contains(tc.in, "-") {
					assert.NotContains(t, pdfBuf.String(), "Kendal, "+tc.in)
				}
			})
		}

		t.Run("empty_date_uses_indonesian_month_in_HTML_and_PDF", func(t *testing.T) {
			view := reportView{
				SchoolName:    "TK Muslimat NU 01",
				StudentName:   "Aisyah",
				ClassName:     "Kelas A-1",
				Semester:      1,
				AcademicYear:  "2026/2027",
				ReportPlace:   "Kendal",
				ReportDate:    "",
				ParentName:    "Bapak Ahmad",
				HomeroomTeach: "Muslimah, S.Pd",
				PrincipalName: "Munsifah, S.Pd",
			}
			normalizeReportView(&view)
			assert.NotEmpty(t, view.ReportDate)
			for _, en := range englishMonths {
				assert.NotContains(t, view.ReportDate, en)
			}
			hasIndo := false
			for _, m := range indoMonths {
				if strings.Contains(view.ReportDate, m) {
					hasIndo = true
					break
				}
			}
			assert.True(t, hasIndo, "expected Indonesian month in %q", view.ReportDate)

			wantFull := "Kendal, " + view.ReportDate
			var htmlBuf bytes.Buffer
			assert.NoError(t, reportTemplate.Execute(&htmlBuf, view))
			assert.Contains(t, htmlBuf.String(), wantFull)

			pdf := gofpdf.New("P", "mm", "A4", "")
			pdf.SetCompression(false)
			repo := &reportRepository{}
			repo.renderStudentReportPDF(pdf, view)
			var pdfBuf bytes.Buffer
			assert.NoError(t, pdf.Output(&pdfBuf))
			assert.Contains(t, pdfBuf.String(), wantFull)
		})
	})

	t.Run("buildReportView_draft_formats_school_report_date", func(t *testing.T) {
		gin.SetMode(gin.TestMode)
		schoolID := "11111111-1111-1111-1111-111111111111"
		classID := "22222222-2222-2222-2222-222222222222"
		studentID := "33333333-0000-0000-0000-000000000011"
		activeRoot := "44444444-0000-0000-0000-000000000001"
		activeLeaf := "44444444-0000-0000-0000-000000000002"

		for _, tc := range []struct {
			name       string
			schoolDate string
			want       string
		}{
			{"iso_december", "2026-12-19", "19 Desember 2026"},
			{"iso_january", "2026-01-05", "5 Januari 2026"},
			{"already_formatted", "20 Juni 2026", "20 Juni 2026"},
			{"empty", "", ""},
		} {
			t.Run(tc.name, func(t *testing.T) {
				db, _ := openRWScriptedGormDB(t, func(_ context.Context, query string, _ []interface{}) ([]string, [][]driver.Value, error) {
					switch {
					case strings.Contains(query, `FROM "students"`):
						return []string{"id", "school_id", "class_id", "nama"}, [][]driver.Value{{studentID, schoolID, classID, "Ananda Draft"}}, nil
					case strings.Contains(query, `FROM "classes"`):
						return []string{"id", "school_id", "name"}, [][]driver.Value{{classID, schoolID, "Kelompok A"}}, nil
					case strings.Contains(query, `FROM "books"`):
						return []string{"id", "school_id", "parent_id", "title", "category", "node_type", "semester", "report_visible"}, [][]driver.Value{
							{activeRoot, schoolID, nil, "Nilai Agama", "foundation_element", "element", int64(0), true},
							{activeLeaf, schoolID, activeRoot, "Berdoa", "foundation_element", "indicator", int64(1), true},
						}, nil
					case strings.Contains(query, `FROM "grades"`):
						return []string{"id", "school_id", "student_id", "book_id", "academic_year", "semester", "final_score"}, [][]driver.Value{
							{"g-1", schoolID, studentID, activeLeaf, "2026/2027", int64(1), "BSH"},
						}, nil
					case strings.Contains(query, `FROM "schools"`):
						return []string{"id", "name", "code", "npsn", "unit_type", "phone", "province", "postal_code", "foundation", "address", "principal_name", "report_place", "report_date"}, [][]driver.Value{
							{schoolID, "TK Muslimat NU 01", "TKMNU01", "20358520", "TK", "0294", "Jawa Tengah", "51314", "Yayasan", "Jl. Merdeka", "Munsifah, S.Pd", "Kendal", tc.schoolDate},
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

				got, status, err := repo.buildReportView(studentID, c)
				assert.NoError(t, err)
				assert.Equal(t, http.StatusOK, status)
				if tc.want != "" {
					assert.Equal(t, tc.want, got.ReportDate)
				} else {
					for _, en := range englishMonths {
						assert.NotContains(t, got.ReportDate, en)
					}
					hasIndo := false
					for _, m := range indoMonths {
						if strings.Contains(got.ReportDate, m) {
							hasIndo = true
							break
						}
					}
					assert.True(t, hasIndo, "expected Indonesian month in %q", got.ReportDate)
				}
			})
		}
	})
}

func TestFinalizedSnapshotFormatsISOReportDateWithoutMutatingHash(t *testing.T) {
	gin.SetMode(gin.TestMode)
	schoolID := "11111111-1111-1111-1111-111111111111"
	studentID := "33333333-0000-0000-0000-000000000088"

	// Legacy finalized snapshot stored raw ISO date "2026-12-19".
	frozenView := reportView{
		ReportTitle:   "LAPORAN CAPAIAN PERKEMBANGAN PESERTA DIDIK",
		SchoolName:    "TK Muslimat NU 01",
		StudentName:   "Ananda Snapshot",
		ClassName:     "Kelas A-1",
		Semester:      1,
		AcademicYear:  "2026/2027",
		ReportPlace:   "Kendal",
		ReportDate:    "2026-12-19",
		ParentName:    "Bapak Ahmad",
		HomeroomTeach: "Muslimah, S.Pd",
		PrincipalName: "Munsifah, S.Pd",
		ReportStatus:  string(models.ReportCardFinalized),
	}
	snapshotBytes, err := json.Marshal(frozenView)
	assert.NoError(t, err)
	originalHash := fmt.Sprintf("%x", sha256.Sum256(snapshotBytes))

	db, drv := openRWScriptedGormDB(t, func(_ context.Context, query string, _ []interface{}) ([]string, [][]driver.Value, error) {
		switch {
		case strings.Contains(query, `FROM "students"`):
			return []string{"id", "school_id", "nama"}, [][]driver.Value{{studentID, schoolID, "Ananda Snapshot"}}, nil
		case strings.Contains(query, `FROM "report_cards"`):
			return []string{"id", "school_id", "student_id", "semester", "academic_year", "status", "snapshot", "snapshot_hash"}, [][]driver.Value{
				{"rc-iso-1", schoolID, studentID, int64(1), "2026/2027", string(models.ReportCardFinalized), snapshotBytes, originalHash},
			}, nil
		case strings.Contains(query, `FROM "schools"`):
			return []string{"logo", "report_watermark_enabled"}, [][]driver.Value{{"", false}}, nil
		default:
			return []string{}, nil, nil
		}
	}, nil)

	repo := NewReportRepository(db)

	// 1. buildReportView formats snapshot ReportDate in memory
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/reports/students/"+studentID+"/preview?academic_year=2026/2027&semester=1", nil)
	c.Set("role", "admin")
	c.Set("school_id", &schoolID)

	got, status, err := repo.buildReportView(studentID, c)
	assert.NoError(t, err)
	assert.Equal(t, http.StatusOK, status)
	assert.Equal(t, "19 Desember 2026", got.ReportDate)

	// 2. HTML preview renders formatted Indonesian date
	wHTML := httptest.NewRecorder()
	cHTML, _ := gin.CreateTestContext(wHTML)
	cHTML.Params = gin.Params{{Key: "student_id", Value: studentID}}
	cHTML.Request = httptest.NewRequest(http.MethodGet, "/api/v1/reports/students/"+studentID+"/preview-html?academic_year=2026/2027&semester=1", nil)
	cHTML.Set("role", "admin")
	cHTML.Set("school_id", &schoolID)
	repo.PreviewReportCardStudentHTML(cHTML)
	assert.Equal(t, http.StatusOK, wHTML.Code)
	assert.Contains(t, wHTML.Body.String(), "Kendal, 19 Desember 2026")
	assert.NotContains(t, wHTML.Body.String(), "Kendal, 2026-12-19")

	// 3. PDF renders formatted Indonesian date
	pdf := gofpdf.New("P", "mm", "A4", "")
	pdf.SetCompression(false)
	repo.renderStudentReportPDF(pdf, got)
	var pdfBuf bytes.Buffer
	assert.NoError(t, pdf.Output(&pdfBuf))
	assert.Contains(t, pdfBuf.String(), "Kendal, 19 Desember 2026")
	assert.NotContains(t, pdfBuf.String(), "Kendal, 2026-12-19")

	// 4. Stored snapshot & snapshot_hash in DB MUST NOT be mutated (zero writes!)
	drv.mu.Lock()
	execCount := len(drv.execs)
	drv.mu.Unlock()
	assert.Equal(t, 0, execCount, "displaying formatted snapshot date must never mutate report_cards snapshot or snapshot_hash")
	assert.Equal(t, originalHash, fmt.Sprintf("%x", sha256.Sum256(snapshotBytes)))
}

func TestResolveReportParentName_Priority(t *testing.T) {
	cases := []struct {
		name    string
		student models.Student
		want    string
	}{
		{
			name: "ayah_present_beats_ibu_and_wali_and_trims_whitespace",
			student: models.Student{
				NamaAyah: "  Bapak Ahmad  ",
				NamaIbu:  "Ibu Siti",
				NamaWali: "Paman Budi",
			},
			want: "Bapak Ahmad",
		},
		{
			name: "ayah_empty_falls_back_to_ibu",
			student: models.Student{
				NamaAyah: "",
				NamaIbu:  "  Ibu Siti  ",
				NamaWali: "Paman Budi",
			},
			want: "Ibu Siti",
		},
		{
			name: "ayah_dash_and_whitespace_falls_back_to_ibu",
			student: models.Student{
				NamaAyah: "  -  ",
				NamaIbu:  "Ibu Siti",
				NamaWali: "Paman Budi",
			},
			want: "Ibu Siti",
		},
		{
			name: "ayah_and_ibu_empty_or_dash_falls_back_to_wali",
			student: models.Student{
				NamaAyah: "   ",
				NamaIbu:  "-",
				NamaWali: "  Paman Budi  ",
			},
			want: "Paman Budi",
		},
		{
			name: "all_empty_returns_placeholder",
			student: models.Student{
				NamaAyah: "",
				NamaIbu:  "",
				NamaWali: "",
			},
			want: "__________________",
		},
		{
			name: "all_dash_or_whitespace_returns_placeholder",
			student: models.Student{
				NamaAyah: " - ",
				NamaIbu:  "   \t ",
				NamaWali: "-",
			},
			want: "__________________",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, resolveReportParentName(tc.student))
		})
	}

	t.Run("buildReportView_uses_priority_order", func(t *testing.T) {
		gin.SetMode(gin.TestMode)
		schoolID := "11111111-1111-1111-1111-111111111111"
		classID := "22222222-2222-2222-2222-222222222222"
		studentID := "33333333-0000-0000-0000-000000000012"
		activeRoot := "44444444-0000-0000-0000-000000000001"
		activeLeaf := "44444444-0000-0000-0000-000000000002"

		db, _ := openRWScriptedGormDB(t, func(_ context.Context, query string, _ []interface{}) ([]string, [][]driver.Value, error) {
			switch {
			case strings.Contains(query, `FROM "students"`):
				return []string{"id", "school_id", "class_id", "nama", "nama_ayah", "nama_ibu", "nama_wali"}, [][]driver.Value{
					{studentID, schoolID, classID, "Ananda Draft", "  Ayah Utama  ", "Ibu Kedua", "Wali Ketiga"},
				}, nil
			case strings.Contains(query, `FROM "classes"`):
				return []string{"id", "school_id", "name"}, [][]driver.Value{{classID, schoolID, "Kelompok A"}}, nil
			case strings.Contains(query, `FROM "books"`):
				return []string{"id", "school_id", "parent_id", "title", "category", "node_type", "semester", "report_visible"}, [][]driver.Value{
					{activeRoot, schoolID, nil, "Nilai Agama", "foundation_element", "element", int64(0), true},
					{activeLeaf, schoolID, activeRoot, "Berdoa", "foundation_element", "indicator", int64(1), true},
				}, nil
			case strings.Contains(query, `FROM "grades"`):
				return []string{"id", "school_id", "student_id", "book_id", "academic_year", "semester", "final_score"}, [][]driver.Value{
					{"g-1", schoolID, studentID, activeLeaf, "2026/2027", int64(1), "BSH"},
				}, nil
			case strings.Contains(query, `FROM "schools"`):
				return []string{"id", "name", "code", "npsn", "unit_type", "phone", "province", "postal_code", "foundation", "address", "principal_name", "report_place", "report_date"}, [][]driver.Value{
					{schoolID, "TK Muslimat NU 01", "TKMNU01", "20358520", "TK", "0294", "Jawa Tengah", "51314", "Yayasan", "Jl. Merdeka", "Munsifah, S.Pd", "Kendal", "2026-12-19"},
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

		got, status, err := repo.buildReportView(studentID, c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, status)
		assert.Equal(t, "Ayah Utama", got.ParentName)
	})
}
