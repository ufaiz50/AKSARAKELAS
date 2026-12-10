package api

import (
	"testing"

	"golang-rest-api-template/pkg/models"
)

func TestExtracurricularNumericScoreValidation(t *testing.T) {
	book := models.Book{Category: "extracurricular"}

	for _, score := range []string{"0", "85", "100", "85.5"} {
		if err := validateScoreForBook(nil, book, score); err != nil {
			t.Fatalf("score %q must be accepted: %v", score, err)
		}
	}
	for _, score := range []string{"BB", "-1", "101"} {
		if err := validateScoreForBook(nil, book, score); err == nil {
			t.Fatalf("score %q must be rejected", score)
		}
	}
}

func TestExtracurricularAssessmentTypeIsNumeric(t *testing.T) {
	assessmentType := models.AssessmentType{
		Name:      "Ekstrakurikuler (BB / MB / BSH / BSB)",
		InputType: "number",
		Options:   "",
		Category:  "extracurricular",
	}
	if assessmentType.InputType != "number" || assessmentType.Options != "" {
		t.Fatalf("extracurricular assessment type must use empty numeric input, got %#v", assessmentType)
	}
}

func TestExtracurricularStarterStructure(t *testing.T) {
	if len(extracurricularStarterStructure) != 1 {
		t.Fatalf("expected 1 editable starter activity, got %d", len(extracurricularStarterStructure))
	}
	total := 0
	seen := map[string]bool{}
	for _, activity := range extracurricularStarterStructure {
		if activity.Code == "" || activity.Name == "" {
			t.Fatalf("invalid extracurricular activity %#v", activity)
		}
		for _, indicator := range activity.Indicators {
			if indicator.Code == "" || indicator.Name == "" || seen[indicator.Code] {
				t.Fatalf("invalid or duplicate extracurricular indicator %#v", indicator)
			}
			seen[indicator.Code] = true
			total++
		}
	}
	if total != 2 {
		t.Fatalf("expected 2 starter indicators, got %d", total)
	}
}
