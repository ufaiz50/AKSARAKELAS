package api

import (
	"testing"

	"golang-rest-api-template/pkg/models"
)

func TestBuildCurriculumNodeTree(t *testing.T) {
	rootID, cpID := "root", "cp"
	nodes := []models.CurriculumTemplateNode{
		{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: rootID}, Code: "NABP"},
		{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: cpID}, ParentID: &rootID, Code: "NABP-CP1"},
		{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: "tp"}, ParentID: &cpID, Code: "NABP-CP1-TP1"},
	}
	tree := buildCurriculumNodeTree(nodes)
	if len(tree) != 1 || len(tree[0].Children) != 1 || len(tree[0].Children[0].Children) != 1 {
		t.Fatalf("unexpected curriculum tree: %#v", tree)
	}
}

func TestValidateNarrativeMappingsAndAssessmentShape(t *testing.T) {
	min0, max100 := 0.0, 100.0
	if _, msg := validateAssessmentTypeShape("number", nil, &min0, &max100); msg != "" {
		t.Fatalf("unexpected assessment type validation error: %s", msg)
	}
	if _, msg := validateAssessmentTypeShape("number", nil, &max100, &min0); msg == "" {
		t.Fatal("expected min_score > max_score to fail")
	}

	numTypeID := "11111111-1111-1111-1111-111111111111"
	selTypeID := "22222222-2222-2222-2222-222222222222"
	types := map[string]models.AssessmentType{
		numTypeID: {UUIDPrimaryKey: models.UUIDPrimaryKey{ID: numTypeID}, InputType: "number", MinScore: &min0, MaxScore: &max100},
		selTypeID: {UUIDPrimaryKey: models.UUIDPrimaryKey{ID: selTypeID}, InputType: "select", Options: `["BB","MB","BSH","BSB"]`},
	}

	v50, v80, v70, v90 := 50.0, 80.0, 70.0, 90.0
	optBSH := "BSH"
	validInputs := []NarrativeMappingInput{
		{AssessmentTypeID: numTypeID, MinValue: &v50, MaxValue: &v80, Narrative: "Cukup"},
		{AssessmentTypeID: selTypeID, OptionValue: &optBSH, Narrative: "Berkembang"},
	}
	rows, msg := validateNarrativeMappings("school-1", "subj-1", validInputs, types)
	if msg != "" || len(rows) != 2 {
		t.Fatalf("expected valid mappings, got msg=%q len=%d", msg, len(rows))
	}

	overlapInputs := []NarrativeMappingInput{
		{AssessmentTypeID: numTypeID, MinValue: &v50, MaxValue: &v80, Narrative: "A"},
		{AssessmentTypeID: numTypeID, MinValue: &v70, MaxValue: &v90, Narrative: "B"},
	}
	if _, msg := validateNarrativeMappings("school-1", "subj-1", overlapInputs, types); msg == "" {
		t.Fatal("expected overlapping numeric mappings to be rejected")
	}
}

