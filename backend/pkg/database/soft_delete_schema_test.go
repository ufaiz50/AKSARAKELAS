package database

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"golang-rest-api-template/pkg/models"

	"github.com/stretchr/testify/assert"
	"gorm.io/gorm"
)

func TestSoftDeleteModelFieldsAndUniqueTags(t *testing.T) {
	softDeletableModels := []interface{}{
		// 15 Master models
		models.School{},
		models.User{},
		models.AcademicYear{},
		models.Semester{},
		models.Class{},
		models.Student{},
		models.Book{},
		models.AssessmentType{},
		models.StructureType{},
		models.ReportCategory{},
		models.ReportWatermark{},
		models.AssessmentGroup{},
		models.CurriculumTemplate{},
		models.CurriculumTemplateNode{},
		models.SubscriptionPlan{},
		// 11 Mapping / Transaction models
		models.StudentEnrollment{},
		models.AssessmentGroupSubject{},
		models.BookNarrativeMapping{},
		models.Grade{},
		models.Attendance{},
		models.ReportNote{},
		models.DevelopmentNarrative{},
		models.StudentEvidence{},
		models.StudentHealthExamination{},
		models.ParentReflection{},
		models.CurriculumApplication{},
	}
	if !assert.Len(t, softDeletableModels, 26) {
		t.FailNow()
	}

	deletedAtType := reflect.TypeOf(gorm.DeletedAt{})
	for _, m := range softDeletableModels {
		rt := reflect.TypeOf(m)
		field, ok := rt.FieldByName("DeletedAt")
		if !assert.True(t, ok, "model %s must define DeletedAt", rt.Name()) {
			t.FailNow()
		}
		assert.Equal(t, deletedAtType, field.Type, "model %s DeletedAt must be gorm.DeletedAt", rt.Name())
		assert.Contains(t, field.Tag.Get("gorm"), "index", "model %s DeletedAt must be indexed", rt.Name())
		assert.Equal(t, "-", field.Tag.Get("json"), "model %s DeletedAt must have json:\"-\"", rt.Name())

		// Every unique / uniqueIndex tag on a soft-deletable model MUST include deleted_at IS NULL
		for i := 0; i < rt.NumField(); i++ {
			f := rt.Field(i)
			gormTag := f.Tag.Get("gorm")
			lower := strings.ToLower(gormTag)
			if strings.Contains(lower, "unique") {
				assert.Contains(t, gormTag, "deleted_at IS NULL",
					"model %s.%s unique tag %q must include deleted_at IS NULL partial predicate", rt.Name(), f.Name, gormTag)
			}
		}
	}

	immutableModels := []interface{}{
		models.AuditLog{},
		models.ReportCard{},
		models.SubscriptionInvoice{},
		models.RefreshToken{},
	}
	for _, m := range immutableModels {
		rt := reflect.TypeOf(m)
		_, ok := rt.FieldByName("DeletedAt")
		assert.False(t, ok, "immutable/security model %s must NOT have DeletedAt", rt.Name())
	}
}

func TestSoftDeletePartialIndexStatementsAndMigrationCoverage(t *testing.T) {
	stmts := SoftDeletePartialIndexStatements()
	joined := strings.Join(stmts, "\n")

	expectedIndexes := []string{
		"idx_schools_name",
		"idx_schools_code",
		"uq_users_username_global",
		"idx_class_name_school",
		"idx_student_email_school",
		"uq_students_user_id",
		"uq_parent_student_link",
		"uq_teaching_assignment_slot",
		"uq_media_objects_key",
		"uq_structure_types_school_code",
		"uq_report_categories_school_code",
		"uq_curriculum_template_global_version",
		"uq_curriculum_template_school_version",
		"idx_student_term",
		"idx_assessment_group_subject",
		"uq_book_narrative_mapping_option",
		"ex_book_narrative_mapping_numeric_no_overlap",
		"idx_attendance_term_student_school",
		"idx_report_note_term_student_school",
		"idx_narrative_scope",
		"uq_student_evidence_slot",
		"idx_health_scope",
		"idx_parent_reflection_term_student_school",
	}
	for _, idx := range expectedIndexes {
		assert.Contains(t, joined, idx)
	}
	assert.Contains(t, joined, "WHERE (input_type = 'number' AND deleted_at IS NULL)")

	upBytes, err := os.ReadFile(filepath.Join("..", "..", "migrations", "202612060900_add_soft_delete.sql"))
	if !assert.NoError(t, err) {
		t.FailNow()
	}
	upSQL := string(upBytes)

	all26Tables := []string{
		"schools", "users", "academic_years", "semesters", "classes", "students",
		"books", "assessment_types", "structure_types", "report_categories",
		"report_watermarks", "assessment_groups", "curriculum_templates",
		"curriculum_template_nodes", "subscription_plans",
		"student_enrollments", "assessment_group_subjects", "book_narrative_mappings",
		"grades", "attendances", "report_notes", "development_narratives",
		"student_evidences", "student_health_examinations", "parent_reflections",
		"curriculum_applications",
	}
	for _, tbl := range all26Tables {
		assert.Contains(t, upSQL, "'"+tbl+"'", "migration must cover table %s", tbl)
	}
	assert.Contains(t, upSQL, "idx_subscription_plans_code")
	assert.Contains(t, upSQL, "WHERE (input_type = 'number' AND deleted_at IS NULL)")

	downBytes, err := os.ReadFile(filepath.Join("..", "..", "migrations", "202612060900_add_soft_delete.down.sql"))
	if !assert.NoError(t, err) {
		t.FailNow()
	}
	assert.Contains(t, string(downBytes), "DROP COLUMN IF EXISTS deleted_at")

	for _, tbl := range all26Tables {
		assert.Contains(t, joined, "'"+tbl+"'", "SoftDeletePartialIndexStatements must ensure deleted_at for table %s", tbl)
	}
	assert.Contains(t, joined, "idx_subscription_plans_code")
}

func TestSubscriptionPreMigrationOrderAndImmutableInvoiceIndex(t *testing.T) {
	planSQL := PreMigrateSubscriptionPlanSoftDeleteSQL()
	assert.Contains(t, planSQL, "ALTER TABLE subscription_plans ADD COLUMN IF NOT EXISTS deleted_at timestamptz")
	assert.Contains(t, planSQL, "idx_subscription_plans_deleted_at")
	assert.Contains(t, planSQL, "CREATE UNIQUE INDEX IF NOT EXISTS idx_subscription_plans_code ON subscription_plans (code) WHERE deleted_at IS NULL")

	invSQL := PreMigrateSubscriptionInvoiceIndexSQL()
	assert.Contains(t, invSQL, "CREATE UNIQUE INDEX IF NOT EXISTS idx_subscription_invoices_number ON subscription_invoices (invoice_number)")
	assert.NotContains(t, invSQL, "deleted_at", "subscription_invoices must remain immutable without deleted_at")

	invType := reflect.TypeOf(models.SubscriptionInvoice{})
	invField, ok := invType.FieldByName("InvoiceNumber")
	if !assert.True(t, ok) {
		t.FailNow()
	}
	assert.Contains(t, invField.Tag.Get("gorm"), "uniqueIndex:idx_subscription_invoices_number")
	_, hasDeletedAt := invType.FieldByName("DeletedAt")
	assert.False(t, hasDeletedAt, "SubscriptionInvoice must NOT have DeletedAt")

	dbBytes, err := os.ReadFile("db.go")
	if !assert.NoError(t, err) {
		t.FailNow()
	}
	dbSrc := string(dbBytes)

	prePlanCall := strings.Index(dbSrc, "database.Exec(PreMigrateSubscriptionPlanSoftDeleteSQL())")
	autoPlanCall := strings.Index(dbSrc, "database.AutoMigrate(&models.SubscriptionPlan{})")
	seedPlanCall := strings.Index(dbSrc, "seedDefaultSubscriptionPlan(database)")
	assert.Greater(t, prePlanCall, -1)
	assert.Greater(t, autoPlanCall, prePlanCall, "PreMigrateSubscriptionPlanSoftDeleteSQL must run BEFORE AutoMigrate(&models.SubscriptionPlan{})")
	assert.Greater(t, seedPlanCall, autoPlanCall, "seedDefaultSubscriptionPlan must run AFTER AutoMigrate(&models.SubscriptionPlan{})")

	preInvCall := strings.Index(dbSrc, "database.Exec(PreMigrateSubscriptionInvoiceIndexSQL())")
	autoInvCall := strings.Index(dbSrc, "database.AutoMigrate(&models.SubscriptionInvoice{})")
	assert.Greater(t, preInvCall, -1)
	assert.Greater(t, autoInvCall, preInvCall, "PreMigrateSubscriptionInvoiceIndexSQL must run BEFORE AutoMigrate(&models.SubscriptionInvoice{})")
}

func TestD05_CaseInsensitiveGlobalUsernameIndex(t *testing.T) {
	// 1. models.User.Username must NOT carry uniqueIndex so AutoMigrate never creates case-sensitive uq_users_username_global
	userType := reflect.TypeOf(models.User{})
	usernameField, ok := userType.FieldByName("Username")
	if !assert.True(t, ok) {
		t.FailNow()
	}
	assert.NotContains(t, strings.ToLower(usernameField.Tag.Get("gorm")), "unique", "models.User.Username must not declare gorm uniqueIndex; rely on EnsureSoftDeletePartialIndexes + migration")

	// Also verify SEC-07: User.Password uses json:"-"
	pwField, ok := userType.FieldByName("Password")
	if !assert.True(t, ok) {
		t.FailNow()
	}
	assert.Equal(t, "-", pwField.Tag.Get("json"))

	// 2. EnsureSoftDeletePartialIndexes drops case-sensitive uq_users_username_global, runs dedup CTE, and creates LOWER(username) index
	joined := strings.Join(SoftDeletePartialIndexStatements(), "\n")
	assert.Contains(t, joined, "pg_get_indexdef(i.indexrelid)")
	assert.Contains(t, joined, "NOT LIKE '%lower(%'")
	assert.Contains(t, joined, "PARTITION BY LOWER(username)")
	assert.Contains(t, joined, "CREATE UNIQUE INDEX IF NOT EXISTS uq_users_username_global ON users (LOWER(username)) WHERE deleted_at IS NULL")

	// 3. Migration 202612101000 mirrors the non-lower drop check before CREATE UNIQUE INDEX
	migBytes, err := os.ReadFile(filepath.Join("..", "..", "migrations", "202612101000_fase1_rbac7_and_parent_links.sql"))
	if !assert.NoError(t, err) {
		t.FailNow()
	}
	migSQL := string(migBytes)
	assert.Contains(t, migSQL, "pg_get_indexdef(i.indexrelid)")
	assert.Contains(t, migSQL, "NOT LIKE '%lower(%'")
	assert.Contains(t, migSQL, "ON users (LOWER(username))")
}
