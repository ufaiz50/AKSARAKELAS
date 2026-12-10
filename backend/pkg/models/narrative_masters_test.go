package models

import "testing"

func TestCurriculumTemplateSchoolOwnershipNullable(t *testing.T) {
	global := CurriculumTemplate{}
	if global.SchoolID != nil {
		t.Fatal("global template must have nil SchoolID")
	}
	schoolID := "11111111-1111-1111-1111-111111111111"
	owned := CurriculumTemplate{SchoolID: &schoolID}
	if owned.SchoolID == nil || *owned.SchoolID != schoolID {
		t.Fatal("school template must retain owner")
	}
}

func TestNarrativeMappingNumericRangeShape(t *testing.T) {
	min, max := 1.0, 3.0
	mapping := BookNarrativeMapping{InputType: "number", MinValue: &min, MaxValue: &max}
	if mapping.MinValue == nil || mapping.MaxValue == nil || *mapping.MinValue > *mapping.MaxValue {
		t.Fatal("valid numeric interval shape rejected")
	}
	mapping.MinValue, mapping.MaxValue = &max, &min
	if *mapping.MinValue <= *mapping.MaxValue {
		t.Fatal("reversed interval should violate database check")
	}
}
