package api

import (
	"testing"

	"golang-rest-api-template/pkg/models"
)

func TestHealthUpdatesPreservesZeroRatingsAndMeasurements(t *testing.T) {
	weight, height, head := 18.5, 108.2, 51.0
	input := models.UpsertStudentHealthExamination{
		NutritionStatus: 0, HairHead: 1, VisionEyes: 2, HearingEars: 3,
		WeightKg: &weight, HeightCm: &height, HeadCircumference: &head,
	}
	updates := healthUpdates(input, "enrollment-id")
	if updates["nutrition_status"] != 0 || updates["hearing_ears"] != 3 {
		t.Fatalf("ratings were not preserved: %#v", updates)
	}
	if updates["head_circumference"] != &head || updates["enrollment_id"] != "enrollment-id" {
		t.Fatalf("measurement or enrollment was not mapped: %#v", updates)
	}
}
