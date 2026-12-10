package api

import "testing"

func TestPAIWorkbookStructure(t *testing.T) {
	if len(paiWorkbookStructure) != 9 {
		t.Fatalf("expected 9 NA-BP sections, got %d", len(paiWorkbookStructure))
	}
	total := 0
	seen := map[string]bool{}
	for _, section := range paiWorkbookStructure {
		for _, indicator := range section.Indicators {
			if indicator.Code == "" || seen[indicator.Code] {
				t.Fatalf("invalid or duplicate PAI code %q", indicator.Code)
			}
			seen[indicator.Code] = true
			total++
		}
	}
	if total != 36 {
		t.Fatalf("expected 36 populated workbook indicators, got %d", total)
	}
}
