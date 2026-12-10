package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/jung-kurt/gofpdf"
	"golang-rest-api-template/pkg/models"
)

func TestReportMatrixRowsSortedByNaturalCode(t *testing.T) {
	if got := reportRowSortKey("B.1.1.10. Anak dapat melakukan kegiatan"); got != "B.1.1.10" {
		t.Fatalf("reportRowSortKey() = %q, want B.1.1.10", got)
	}
	if got := reportRowSortKey("Jati Diri"); got != "Jati Diri" {
		t.Fatalf("reportRowSortKey() without code = %q, want Jati Diri", got)
	}

	rows := []reportRow{
		{No: 11, Subject: "B.1.2.1. Anak dapat menyebutkan nama"},
		{No: 1, Subject: "B.1.1.10. Anak dapat melakukan kegiatan"},
		{No: 4, Subject: "B.1.1.2. Anak dapat mengimani Allah"},
		{No: 2, Subject: "B.1.1.1. Anak mampu mengimani rukun Islam"},
	}
	sortReportRows(rows)

	want := []string{
		"B.1.1.1. Anak mampu mengimani rukun Islam",
		"B.1.1.2. Anak dapat mengimani Allah",
		"B.1.1.10. Anak dapat melakukan kegiatan",
		"B.1.2.1. Anak dapat menyebutkan nama",
	}
	for i, row := range rows {
		if row.Subject != want[i] {
			t.Fatalf("row %d subject = %q, want %q", i, row.Subject, want[i])
		}
		if row.No != i+1 {
			t.Fatalf("row %d No = %d, want %d", i, row.No, i+1)
		}
	}
}

func TestResolveNarrativeRootTarget(t *testing.T) {
	rootID, subID, leafID := "root-agama", "sub-1-1", "leaf-1-1-1"
	parent := func(id string) *string { return &id }
	books := map[string]models.Book{
		rootID: {UUIDPrimaryKey: models.UUIDPrimaryKey{ID: rootID}, Title: "Nilai Agama dan Budi Pekerti"},
		subID:  {UUIDPrimaryKey: models.UUIDPrimaryKey{ID: subID}, Title: "1.1. Keimanan dan Praktik Ibadah", ParentID: parent(rootID)},
		leafID: {UUIDPrimaryKey: models.UUIDPrimaryKey{ID: leafID}, Title: "B.1.1.1. Anak memahami rukun Islam", ParentID: parent(subID)},
	}

	gotID, gotTitle := resolveNarrativeRootTarget(books, leafID, "B.1.1.1. Anak memahami rukun Islam")
	if gotID != rootID || gotTitle != "Nilai Agama dan Budi Pekerti" {
		t.Fatalf("resolveNarrativeRootTarget(leaf) = (%q, %q), want root element", gotID, gotTitle)
	}
	gotID, gotTitle = resolveNarrativeRootTarget(books, subID, "1.1. Keimanan")
	if gotID != rootID || gotTitle != "Nilai Agama dan Budi Pekerti" {
		t.Fatalf("resolveNarrativeRootTarget(sub) = (%q, %q), want root element", gotID, gotTitle)
	}
	gotID, gotTitle = resolveNarrativeRootTarget(books, "missing-id", "Fallback Title")
	if gotID != "missing-id" || gotTitle != "Fallback Title" {
		t.Fatalf("resolveNarrativeRootTarget(missing) = (%q, %q), want fallback", gotID, gotTitle)
	}
}

func TestNormalizeReportViewRollsSubElementsIntoSingleRootNarrative(t *testing.T) {
	const rootTitle = "Nilai Agama dan Budi Pekerti"
	rows := []reportRow{
		{
			Subject:       "B.1.1.1. Anak memahami rukun Islam",
			ParentSubject: "1.1. Keimanan dan Praktik Ibadah",
			RootSubject:   rootTitle,
			RootBookID:    "root-agama",
			FinalScoreStr: "MAMPU",
			RowFormat:     "A",
			NodeType:      "indicator",
		},
		{
			Subject:       "B.1.2.1. Anak terbiasa berdoa",
			ParentSubject: "1.2. Praktik Ibadah",
			RootSubject:   rootTitle,
			RootBookID:    "root-agama",
			FinalScoreStr: "MAMPU",
			RowFormat:     "A",
			NodeType:      "indicator",
		},
		{
			Subject:       "B.1.3.1. Anak mengenal hari besar agama",
			ParentSubject: "1.3. Hari Besar Agama",
			RootSubject:   rootTitle,
			RootBookID:    "root-agama",
			FinalScoreStr: "PERLU BIMBINGAN",
			RowFormat:     "A",
			NodeType:      "indicator",
		},
	}

	for _, tc := range []struct {
		name              string
		existingNarrative bool
	}{
		{name: "creates one root card", existingNarrative: false},
		{name: "merges into existing root card", existingNarrative: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			view := reportView{
				StudentName: "Andin",
				Groups: []ReportGroupData{{
					GroupName: "Capaian Perkembangan",
					Rows:      rows,
				}},
			}
			if tc.existingNarrative {
				view.Narratives = []reportNarrativeView{{ElementName: "ELEMEN " + rootTitle}}
			}

			normalizeReportView(&view)

			if len(view.Narratives) != 1 {
				t.Fatalf("expected exactly 1 root narrative card, got %d: %#v", len(view.Narratives), view.Narratives)
			}
			got := view.Narratives[0]
			if normalizeNarrativeKey(got.ElementName) != normalizeNarrativeKey(rootTitle) {
				t.Fatalf("unexpected narrative element %q, want root %q", got.ElementName, rootTitle)
			}
			// The per-indicator template is "Ananda {{nilai}} {{indikator}}."
			// so the raw "Anak " prefix is intentionally stripped.
			for _, phrase := range []string{"memahami rukun Islam", "terbiasa berdoa", "mengenal hari besar agama"} {
				if !strings.Contains(got.Text, phrase) {
					t.Errorf("root narrative %q is missing sub-element point %q", got.Text, phrase)
				}
			}
			if len(view.Groups) > 0 && len(view.Groups[0].Rows) > 0 {
				t.Fatalf("narrative_evidence rows must not stay in matrix groups: %#v", view.Groups)
			}
		})
	}
}

func TestCleanIndicatorPointTextStripsAnakPrefix(t *testing.T) {
	cases := map[string]string{
		"B.1.2.4. Anak terbiasa berpakaian menutup aurat sesuai sunnah (A5)":         "terbiasa berpakaian menutup aurat sesuai sunnah",
		"B.1.1.1. Anak mampu mengimani rukun Islam dan rukun Iman dengan benar (A4)": "mampu mengimani rukun Islam dan rukun Iman dengan benar",
		"3.1.3. Menceritakan kembali isi cerita/dongeng yang telah didengar (C3)":    "menceritakan kembali isi cerita/dongeng yang telah didengar",
		"Anak terbiasa berdoa dalam setiap aktivitas":                                "terbiasa berdoa dalam setiap aktivitas",
	}
	for raw, want := range cases {
		if got := cleanIndicatorPointText(raw); got != want {
			t.Errorf("cleanIndicatorPointText(%q) = %q, want %q", raw, got, want)
		}
	}
}

func TestComposeNarrativeParagraphPerIndicatorInTreeOrder(t *testing.T) {
	// Rows are deliberately passed out of order (as if ordered by random
	// book_id UUIDs); indicators are grouped by tier (BSB -> BSH) with
	// TreeOrder preserved within each tier, 1 paragraph per tier.
	rows := []reportRow{
		{
			TreeOrder:     3,
			Subject:       "B.1.2.4. Anak terbiasa berdoa dalam setiap aktivitas (A5)",
			ParentSubject: "Nilai Agama dan Budi Pekerti",
			FinalScoreStr: "BSB",
			NodeType:      "indicator",
		},
		{
			TreeOrder:     1,
			Subject:       "B.1.1.1. Anak mampu mengimani rukun Islam dan rukun Iman dengan benar (A4)",
			ParentSubject: "Nilai Agama dan Budi Pekerti",
			FinalScoreStr: "BSH",
			NodeType:      "indicator",
		},
		{
			TreeOrder:     2,
			Subject:       "B.1.1.2. Anak dapat mengimani Allah sebagai pencipta, pemberi rizki dan pemilik dengan sepenuh hati (A4)",
			ParentSubject: "Nilai Agama dan Budi Pekerti",
			FinalScoreStr: "BSH",
			NodeType:      "indicator",
		},
	}

	want := "Pada elemen Nilai Agama dan Budi Pekerti, Ananda Andin Setia Putri telah berkembang sangat baik dalam terbiasa berdoa dalam setiap aktivitas.\n" +
		"Selanjutnya, Ananda berkembang sesuai harapan dalam mampu mengimani rukun Islam dan rukun Iman dengan benar serta dapat mengimani Allah sebagai pencipta, pemberi rizki dan pemilik dengan sepenuh hati."
	if got := composeNarrativeParagraphFromRows("Nilai Agama dan Budi Pekerti", "Andin Setia Putri", rows); got != want {
		t.Fatalf("expected 1-paragraph-per-tier narrative:\n%q\ngot:\n%q", want, got)
	}
}

func TestComposeNarrativeParagraphUsesVariedTransitionsAndMultipleParagraphs(t *testing.T) {
	// Even when a single tier has >4 indicators (here 8 in MAMPU), it MUST
	// produce EXACTLY 1 paragraph (zero internal "\n") split into 2 sentences
	// joined with " " while preserving every indicator phrase in tree order.
	indicators := []string{
		"menunjukkan perilaku pertama",
		"menunjukkan perilaku kedua",
		"menunjukkan perilaku ketiga",
		"menunjukkan perilaku keempat",
		"menunjukkan perilaku kelima",
		"menunjukkan perilaku keenam",
		"menunjukkan perilaku ketujuh",
		"menunjukkan perilaku kedelapan",
	}
	rows := make([]reportRow, 0, len(indicators))
	for i, ind := range indicators {
		rows = append(rows, reportRow{
			TreeOrder:     i + 1,
			ParentSubject: "Nilai Agama dan Budi Pekerti",
			RootBookID:    "root-agama",
			Subject:       fmt.Sprintf("B.1.1.%d. Anak %s (A5)", i+1, ind),
			FinalScoreStr: "MAMPU",
			RowFormat:     "A",
			NodeType:      "indicator",
		})
	}

	got := composeNarrativeParagraphFromRows("Nilai Agama dan Budi Pekerti", "Andin Setia Putri", rows)

	paragraphs := strings.Split(got, "\n")
	if len(paragraphs) != 1 {
		t.Fatalf("expected exactly 1 paragraph for single tier with 8 indicators, got %d: %q", len(paragraphs), got)
	}
	if !strings.HasPrefix(paragraphs[0], "Pada elemen Nilai Agama dan Budi Pekerti, Ananda Andin Setia Putri telah mampu dalam ") {
		t.Fatalf("first paragraph must keep the element opener: %q", paragraphs[0])
	}
	if !strings.Contains(paragraphs[0], "Ananda juga menunjukkan kemampuan dalam ") {
		t.Fatalf("expected 2nd sentence continuation inside the same paragraph: %q", paragraphs[0])
	}
	for _, ind := range indicators {
		if !strings.Contains(paragraphs[0], ind) {
			t.Errorf("missing indicator %q in narrative: %q", ind, paragraphs[0])
		}
	}
}

func TestReportMultiParagraphNarrativeRendersIndentedInHTMLAndPDF(t *testing.T) {
	text := "Pada elemen Jati Diri, Ananda Budi telah mampu mengelola emosi diri. Ananda juga telah mampu menunjukkan sikap mandiri.\n" +
		"Selanjutnya, Ananda telah mampu bekerja sama dengan teman."

	view := reportView{
		Narratives: []reportNarrativeView{{ElementName: "Elemen Jati Diri", Text: text}},
	}
	normalizeReportView(&view)
	var htmlBuf bytes.Buffer
	if err := reportTemplate.Execute(&htmlBuf, view); err != nil {
		t.Fatalf("failed to execute reportTemplate: %v", err)
	}
	htmlOut := htmlBuf.String()
	start := strings.Index(htmlOut, `<div class="box-narrative">`)
	if start < 0 {
		t.Fatalf("missing box-narrative div in HTML: %q", htmlOut)
	}
	end := strings.Index(htmlOut[start:], "</div>")
	if end < 0 {
		t.Fatalf("unterminated box-narrative div in HTML")
	}
	box := htmlOut[start : start+end]
	if strings.Count(box, "<p>") != 2 || strings.Count(box, "</p>") != 2 {
		t.Fatalf("expected one <p> per narrative paragraph, got: %q", box)
	}
	if !strings.Contains(htmlOut, ".box-narrative p { text-indent: 28px;") {
		t.Fatalf("expected per-paragraph text-indent in CSS: %q", htmlOut)
	}

	pdfText := indentNarrativeParagraphsForPDF(text)
	pdfParagraphs := strings.Split(pdfText, "\n")
	if len(pdfParagraphs) != 2 {
		t.Fatalf("expected 2 PDF paragraphs, got %d: %q", len(pdfParagraphs), pdfText)
	}
	for i, paragraph := range pdfParagraphs {
		if !strings.HasPrefix(paragraph, "       ") {
			t.Errorf("PDF paragraph %d must start with a 7-space indent: %q", i, paragraph)
		}
	}

	pdf := gofpdf.New("P", "mm", "A4", "")
	repo := &reportRepository{}
	repo.renderStudentReportPDF(pdf, view)
	var pdfBuf bytes.Buffer
	if err := pdf.Output(&pdfBuf); err != nil {
		t.Fatalf("failed to output PDF with multi-paragraph narrative: %v", err)
	}
	if pdfBuf.Len() == 0 {
		t.Fatalf("generated PDF is empty")
	}
}

func TestReportRowRootFieldsSurviveSnapshotJSON(t *testing.T) {
	original := reportRow{
		Subject:      "B.1.1.1. Anak memahami rukun Islam",
		RootBookID:   "root-agama",
		RootSubject:  "Nilai Agama dan Budi Pekerti",
		ParentBookID: "sub-1-1",
		RowFormat:    "A",
	}
	data, err := json.Marshal(original)
	if err != nil {
		t.Fatal(err)
	}
	var restored reportRow
	if err := json.Unmarshal(data, &restored); err != nil {
		t.Fatal(err)
	}
	if restored.RootBookID != original.RootBookID || restored.RootSubject != original.RootSubject {
		t.Fatalf("snapshot lost root narrative target: %#v", restored)
	}
}
