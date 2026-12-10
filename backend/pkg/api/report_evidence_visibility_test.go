package api

import (
	"bytes"
	"encoding/base64"
	"html/template"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jung-kurt/gofpdf"
	"golang-rest-api-template/pkg/models"
)

func TestEvidenceDataURLUsesWebPMime(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("UPLOAD_DIR", dir)
	path := filepath.Join(dir, "evidence", "foto.webp")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("RIFF0000WEBPfake"), 0o644); err != nil {
		t.Fatal(err)
	}

	for _, storedMime := range []string{"", "image/png", "image/webp"} {
		item := models.StudentEvidence{
			FilePath: "evidence/foto.webp",
			MimeType: storedMime,
		}
		got := string(evidenceDataURL(item))
		if !strings.HasPrefix(got, "data:image/webp;base64,") {
			t.Fatalf("stored mime %q: expected WebP data URL, got %q", storedMime, firstN(got, 40))
		}
	}
}

func TestNormalizeReportViewKeepsEvidenceOnSynthesizedNarrative(t *testing.T) {
	ev := reportEvidenceView{Caption: "Foto kegiatan", DataURL: template.URL("data:image/png;base64,aGVsbG8="), Path: "evidence/a.png"}

	view := reportView{
		StudentName: "Ananda",
		Groups: []ReportGroupData{{
			GroupName: "Capaian Perkembangan",
			Rows: []reportRow{
				{
					No:            1,
					Subject:       "Dasar Literasi & Sains",
					ParentSubject: "Capaian Perkembangan",
					RowFormat:     "A",
					FinalScoreStr: "Mampu",
					Evidences:     []reportEvidenceView{ev},
				},
			},
		}},
	}
	normalizeReportView(&view)

	if len(view.Narratives) != 1 {
		t.Fatalf("expected 1 synthesized narrative, got %d", len(view.Narratives))
	}
	got := view.Narratives[0]
	if len(got.Evidences) != 1 || got.Evidences[0].Caption != ev.Caption {
		t.Fatalf("synthesized narrative lost evidences: %#v", got.Evidences)
	}
	if len(got.PhotoSlots) != 3 || got.PhotoSlots[0].Caption != ev.Caption || got.PhotoSlots[1].DataURL != "" {
		t.Fatalf("expected real photo in first slot, got %#v", got.PhotoSlots)
	}

	var htmlBuf bytes.Buffer
	if err := reportTemplate.Execute(&htmlBuf, view); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(htmlBuf.String(), "Foto kegiatan") {
		t.Fatalf("HTML preview should include the uploaded photo caption")
	}
}

func TestNormalizeReportViewFindsEvidenceByNarrativeTitle(t *testing.T) {
	ev := reportEvidenceView{Caption: "Foto literasi", DataURL: template.URL("data:image/png;base64,aGVsbG8=")}
	view := reportView{
		Narratives: []reportNarrativeView{{
			ElementName: "Dasar Literasi & Sains",
			Text:        "Narasi sudah diisi",
			Evidences:   []reportEvidenceView{ev},
		}},
		Groups: []ReportGroupData{{
			GroupName: "Capaian Perkembangan",
			Rows: []reportRow{{
				Subject:       "Dasar Literasi & Sains",
				ParentSubject: "Capaian Perkembangan",
				RowFormat:     "A",
				FinalScoreStr: "Mampu",
			}},
		}},
	}
	normalizeReportView(&view)

	if len(view.Narratives) != 2 {
		t.Fatalf("expected 2 narratives, got %d", len(view.Narratives))
	}
	synthesized := view.Narratives[1]
	if len(synthesized.PhotoSlots) == 0 || synthesized.PhotoSlots[0].Caption != ev.Caption {
		t.Fatalf("expected evidence inherited from narrative title, got %#v", synthesized.PhotoSlots)
	}
}

func TestNormalizeReportViewPreservesPhotoSlotsFromSnapshot(t *testing.T) {
	ev := reportEvidenceView{Caption: "Foto lama", DataURL: template.URL("data:image/png;base64,aGVsbG8=")}
	view := reportView{Narratives: []reportNarrativeView{{
		ElementName: "Nilai Agama & Budi Pekerti",
		Text:        "Narasi",
		PhotoSlots:  []reportEvidenceView{ev, {}, {}},
	}}}
	normalizeReportView(&view)

	if len(view.Narratives[0].PhotoSlots) != 3 || view.Narratives[0].PhotoSlots[0].Caption != ev.Caption {
		t.Fatalf("normalizeReportView discarded snapshot photo slots: %#v", view.Narratives[0].PhotoSlots)
	}
}

func TestRootBookIDAndEvidenceKeys(t *testing.T) {
	rootID, midID, leafID := "root", "mid", "leaf"
	books := map[string]models.Book{
		rootID: {},
		midID:  {ParentID: &rootID},
		leafID: {ParentID: &midID},
	}
	if got := rootBookID(books, leafID); got != rootID {
		t.Fatalf("expected root %q, got %q", rootID, got)
	}
	if got := rootBookID(books, rootID); got != rootID {
		t.Fatalf("root should map to itself, got %q", got)
	}
	keys := narrativeEvidenceKeys("1. Nilai Agama dan Budi Pekerti", leafID, rootID)
	joined := strings.Join(keys, "|")
	for _, expected := range []string{leafID, rootID, "elemen 1. nilai agama dan budi pekerti"} {
		if !strings.Contains(joined, expected) {
			t.Fatalf("evidence keys %q missing %q", joined, expected)
		}
	}
	byKey := map[string][]reportEvidenceView{rootID: {{Caption: "foto root"}}}
	if got := lookupEvidence(byKey, keys...); len(got) != 1 || got[0].Caption != "foto root" {
		t.Fatalf("expected root evidence via root key, got %#v", got)
	}
}

func TestRenderStudentReportPDFSkipsUnsupportedWebPGracefully(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("UPLOAD_DIR", dir)
	webpPath := filepath.Join(dir, "foto.webp")
	// Minimum RIFF/WEBP signature is enough for the format guard to skip it.
	if err := os.WriteFile(webpPath, []byte("RIFF0000WEBPVP8 0000"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := http.DetectContentType([]byte("RIFF0000WEBPVP8 0000")); !strings.Contains(got, "webp") {
		t.Fatalf("test fixture should be detected as WebP, got %q", got)
	}

	pngBytes, err := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNkYAAAAAYAAjCB0C8AAAAtdEVYdFNvZnR3YXJlAGJ5LmdvZnBkZgoAAA==")
	if err != nil {
		t.Fatal(err)
	}
	pngPath := filepath.Join(dir, "foto.png")
	if err := os.WriteFile(pngPath, pngBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	view := reportView{
		StudentName:  "Ananda",
		ClassName:    "Kelompok B",
		AcademicYear: "2026/2027",
		Narratives: []reportNarrativeView{{
			ElementName: "Nilai Agama & Budi Pekerti",
			Text:        "Ananda berkembang baik.",
			Evidences: []reportEvidenceView{
				{Caption: "webp", Path: "foto.webp", DataURL: template.URL("data:image/webp;base64," + base64.StdEncoding.EncodeToString([]byte("RIFF0000WEBP")))},
				{Caption: "png", Path: "foto.png", DataURL: template.URL("data:image/png;base64," + base64.StdEncoding.EncodeToString(pngBytes))},
			},
		}},
	}

	pdf := gofpdf.New("P", "mm", "A4", "")
	repo := &reportRepository{}
	repo.renderStudentReportPDF(pdf, view)
	if err := pdf.Error(); err != nil {
		t.Fatalf("unsupported WebP photo must not break PDF rendering: %v", err)
	}
	var out bytes.Buffer
	if err := pdf.Output(&out); err != nil {
		t.Fatalf("failed to output PDF: %v", err)
	}
	if !bytes.HasPrefix(out.Bytes(), []byte("%PDF")) {
		t.Fatalf("expected a valid PDF document")
	}
}
