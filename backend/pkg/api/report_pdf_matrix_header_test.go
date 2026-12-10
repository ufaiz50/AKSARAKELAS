package api

import (
	"bytes"
	"math"
	"strings"
	"testing"

	"github.com/jung-kurt/gofpdf"
)

// TestDrawPDFMatrixHeaderOptionsFitOnOneLine guards against the regression
// where "SANGAT BAIK" wrapped into 2 lines at 10pt and the second line
// ("BAIK") collided with the option cell's bottom border.
func TestDrawPDFMatrixHeaderOptionsFitOnOneLine(t *testing.T) {
	pdf := gofpdf.New("P", "mm", "A4", "")
	pdf.SetCompression(false)
	pdf.AddPage()
	startY := pdf.GetY()

	drawPDFMatrixHeader(pdf, "PERKEMBANGAN", []string{"CUKUP", "BAIK", "SANGAT BAIK"})

	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		t.Fatal(err)
	}
	out := buf.String()

	// "SANGAT BAIK" must be emitted as one text run, not "SANGAT" + "BAIK".
	if !strings.Contains(out, "(SANGAT BAIK)Tj") {
		t.Errorf("expected SANGAT BAIK as a single line; got content:\n%s", out)
	}
	// Option labels are drawn at 8.5pt bold, not the hardcoded 10pt.
	if !strings.Contains(out, "8.50 Tf") {
		t.Errorf("expected 8.5pt option font in PDF content")
	}
	// Emerald header background (#ECFDF5).
	if !strings.Contains(out, "0.925 0.992 0.961 rg") {
		t.Errorf("expected emerald header fill in PDF content")
	}
	// Single-line rows keep the compact 6.5 + 6.5 = 13mm header height.
	if diff := math.Abs((pdf.GetY() - startY) - 13.0); diff > 0.01 {
		t.Errorf("single-line header height = %.3fmm, want 13mm", pdf.GetY()-startY)
	}
	if err := pdf.Error(); err != nil {
		t.Fatalf("PDF error: %v", err)
	}
}

// TestDrawPDFMatrixHeaderGrowsRowForWrappedOptions verifies that a longer
// option label wrapping to 2+ lines gets a taller sub-header row instead of
// overflowing into the first data row.
func TestDrawPDFMatrixHeaderGrowsRowForWrappedOptions(t *testing.T) {
	pdf := gofpdf.New("P", "mm", "A4", "")
	pdf.SetCompression(false)
	pdf.AddPage()
	startY := pdf.GetY()

	// Four 20mm columns force both long labels to wrap at 8.5pt.
	drawPDFMatrixHeader(pdf, "PERKEMBANGAN", []string{"CUKUP", "BAIK", "SANGAT BAIK", "PERLU BIMBINGAN"})

	if got := pdf.GetY() - startY; got <= 13.0 {
		t.Errorf("wrapped header must be taller than 13mm, got %.3fmm", got)
	}
	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if !strings.Contains(out, "(SANGAT)Tj") || !strings.Contains(out, "8.50 Tf") {
		t.Errorf("expected wrapped option lines at 8.5pt; got content:\n%s", out)
	}
	if err := pdf.Error(); err != nil {
		t.Fatalf("PDF error: %v", err)
	}
}
