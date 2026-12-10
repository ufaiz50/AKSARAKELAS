package api

import "testing"

func TestNormalizeSubjectMetadataDefaults(t *testing.T) {
	input := subjectPayload{}
	if err := normalizeSubjectMetadata(&input); err != "" {
		t.Fatalf("unexpected error: %s", err)
	}
	if input.Category != "foundation_element" || input.NodeType != "subject" || input.Phase != "pondasi" {
		t.Fatalf("unexpected defaults: %#v", input)
	}
}

func TestNormalizeSubjectMetadataRejectsUnknownValues(t *testing.T) {
	if err := normalizeSubjectMetadata(&subjectPayload{Category: "unknown"}); err == "" {
		t.Fatal("expected invalid category to be rejected")
	}
	if err := normalizeSubjectMetadata(&subjectPayload{NodeType: "unknown"}); err == "" {
		t.Fatal("expected invalid node type to be rejected")
	}
}

func TestNormalizeSubjectMetadataTrimsValues(t *testing.T) {
	input := subjectPayload{Code: " CP-1 ", Category: " pai ", NodeType: " indicator ", Phase: " pondasi "}
	if err := normalizeSubjectMetadata(&input); err != "" {
		t.Fatalf("unexpected error: %s", err)
	}
	if input.Code != "CP-1" || input.Category != "pai" || input.NodeType != "indicator" || input.Phase != "pondasi" {
		t.Fatalf("values were not normalized: %#v", input)
	}
}
