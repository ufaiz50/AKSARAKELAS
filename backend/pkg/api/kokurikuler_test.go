package api

import "testing"

func TestNarrativeScoreAchievedDevelopmentScale(t *testing.T) {
	tests := map[string]bool{"BB": false, "MB": false, "BSH": true, "BSB": true}
	for value, expected := range tests {
		if actual := narrativeScoreAchieved(value); actual != expected {
			t.Errorf("narrativeScoreAchieved(%q) = %v, want %v", value, actual, expected)
		}
	}
}

func TestNarrativeCategorySupported(t *testing.T) {
	for _, category := range []string{"foundation_element", "graduate_profile"} {
		if !narrativeCategorySupported(category) {
			t.Errorf("expected %q to support narratives", category)
		}
	}
	if narrativeCategorySupported("pai") {
		t.Error("PAI should not use development narratives")
	}
}
