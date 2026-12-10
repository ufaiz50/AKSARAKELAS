package api

import "testing"

func TestPPRAValues(t *testing.T) {
	if len(ppraValues) != 10 {
		t.Fatalf("expected 10 PPRA values, got %d", len(ppraValues))
	}
	codes := map[string]bool{}
	for _, value := range ppraValues {
		if value.Code == "" || value.Name == "" || value.Indicator == "" || codes[value.Code] {
			t.Fatalf("invalid or duplicate PPRA value %#v", value)
		}
		codes[value.Code] = true
	}
}
