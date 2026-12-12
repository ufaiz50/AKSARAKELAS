package database

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestFase3_Slice33_DBBootstrapIncludesERaportKurmerConstraintsAndIndexes(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("db.go"))
	assert.NoError(t, err)
	src := string(raw)

	for _, expected := range []string{
		"&models.P5Project{}",
		"&models.P5StudentAssessment{}",
		"&models.StudentExtracurricular{}",
		"&models.StudentPromotionDecision{}",
		"chk_p5_projects_semester",
		"chk_student_ekskul_semester",
		"chk_student_ekskul_predicate",
		"chk_student_promotion_semester",
		"chk_student_promotion_decision",
		"chk_student_promotion_target_grade",
		"uq_p5_assessments_project_student",
		"uq_student_promotion_term",
		"idx_p5_projects_school_class_term",
		"idx_p5_assessments_school_student",
		"idx_student_ekskul_school_term_student",
		"idx_student_promotion_school_class_term",
		"'p5_projects'",
		"'student_extracurriculars'",
	} {
		assert.Contains(t, src, expected)
	}
}
