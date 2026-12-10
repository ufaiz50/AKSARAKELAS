package api

import "testing"

func TestMulokStarterStructure(t *testing.T) {
	if len(mulokStarterStructure) != 1 {
		t.Fatalf("expected 1 editable starter program, got %d", len(mulokStarterStructure))
	}
	total := 0
	seen := map[string]bool{}
	for _, program := range mulokStarterStructure {
		if program.Code == "" || program.Name == "" {
			t.Fatalf("invalid muatan lokal program %#v", program)
		}
		for _, objective := range program.Objectives {
			if objective.Code == "" || objective.Name == "" || seen[objective.Code] {
				t.Fatalf("invalid or duplicate muatan lokal objective %#v", objective)
			}
			seen[objective.Code] = true
			total++
		}
	}
	if total != 2 {
		t.Fatalf("expected 2 starter objectives, got %d", total)
	}
}
