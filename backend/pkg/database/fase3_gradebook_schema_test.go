package database

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestFase3_Slice32_DBBootstrapIncludesGradebookConstraintsAndIndexes(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("db.go"))
	assert.NoError(t, err)
	src := string(raw)

	for _, expected := range []string{
		"&models.GradebookWeightConfig{}",
		"&models.GradebookColumn{}",
		"&models.GradebookScore{}",
		"&models.SubjectFinalGrade{}",
		"chk_lms_assignments_category",
		"chk_gb_weights_sum",
		"chk_gb_weights_rounding",
		"chk_gb_columns_component",
		"chk_gb_columns_source_type",
		"chk_gb_scores_normalized",
		"chk_sfg_semester",
		"uq_gb_weights_school_default",
		"uq_gb_weights_ta",
		"uq_gb_columns_source",
		"uq_sfg_ta_student",
		"uq_sfg_student_subject_term",
		"idx_lms_assignments_school_ta_cat",
		"idx_gb_columns_school_ta",
		"idx_sfg_school_student_term",
	} {
		assert.Contains(t, src, expected)
	}
}
