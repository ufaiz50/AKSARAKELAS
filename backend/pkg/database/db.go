package database

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"net/url"
	"os"
	"strings"
	"time"

	"golang-rest-api-template/pkg/models"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"github.com/joho/godotenv"
)

const (
	DBMaxOpenConns    = 25
	DBMaxIdleConns    = 10
	DBConnMaxLifetime = 30 * time.Minute
	DBConnMaxIdleTime = 5 * time.Minute
)

func ConfigureConnectionPool(sqlDB *sql.DB) {
	if sqlDB == nil {
		return
	}
	sqlDB.SetMaxOpenConns(DBMaxOpenConns)
	sqlDB.SetMaxIdleConns(DBMaxIdleConns)
	sqlDB.SetConnMaxLifetime(DBConnMaxLifetime)
	sqlDB.SetConnMaxIdleTime(DBConnMaxIdleTime)
}

func PerformanceIndexStatements() []string {
	return []string{
		`CREATE INDEX IF NOT EXISTS idx_grades_completeness_scope ON grades (school_id, academic_year, semester, student_id, book_id);`,
		`CREATE INDEX IF NOT EXISTS idx_grades_student_book_term ON grades (student_id, book_id, academic_year, semester);`,
		`CREATE INDEX IF NOT EXISTS idx_student_evidences_school_term_student ON student_evidences (school_id, academic_year, semester, student_id);`,
		`CREATE INDEX IF NOT EXISTS idx_dev_narratives_school_term_student ON development_narratives (school_id, academic_year, semester, student_id);`,
		`CREATE INDEX IF NOT EXISTS idx_classes_school_homeroom ON classes (school_id, homeroom_teacher_id);`,
		`CREATE INDEX IF NOT EXISTS idx_classes_school_ay_grade ON classes (school_id, academic_year_id, grade_level);`,
		`CREATE INDEX IF NOT EXISTS idx_books_school_group_phase ON books (school_id, subject_group, phase);`,
		`CREATE INDEX IF NOT EXISTS idx_enrollments_school_term_active_class ON student_enrollments (school_id, academic_year, semester, is_active, class_id);`,
		`CREATE INDEX IF NOT EXISTS idx_students_school_nisn ON students (school_id, nisn) WHERE nisn IS NOT NULL AND nisn <> '' AND deleted_at IS NULL;`,
		`CREATE INDEX IF NOT EXISTS idx_parent_student_links_parent ON parent_student_links (school_id, parent_user_id);`,
		`CREATE INDEX IF NOT EXISTS idx_parent_student_links_student ON parent_student_links (school_id, student_id);`,
		`CREATE INDEX IF NOT EXISTS idx_teaching_assignments_teacher ON teaching_assignments (school_id, teacher_id, is_active);`,
		`CREATE INDEX IF NOT EXISTS idx_teaching_assignments_class ON teaching_assignments (school_id, class_id, is_active);`,
		`CREATE INDEX IF NOT EXISTS idx_class_schedules_class_day ON class_schedules (school_id, academic_year_id, semester_id, class_id, day_of_week);`,
		`CREATE INDEX IF NOT EXISTS idx_class_schedules_teacher_day ON class_schedules (school_id, academic_year_id, semester_id, teacher_id, day_of_week);`,
		`CREATE INDEX IF NOT EXISTS idx_media_objects_school_owner ON media_objects (school_id, owner_entity_type, owner_entity_id);`,
		`CREATE INDEX IF NOT EXISTS idx_media_objects_school_scope ON media_objects (school_id, scope);`,
		`CREATE INDEX IF NOT EXISTS idx_sas_school_class_status ON student_access_sessions (school_id, class_id, status);`,
		`CREATE INDEX IF NOT EXISTS idx_sas_school_ta ON student_access_sessions (school_id, teaching_assignment_id);`,
		`CREATE INDEX IF NOT EXISTS idx_sst_school_session ON student_session_tokens (school_id, session_id);`,
		`CREATE INDEX IF NOT EXISTS idx_sst_school_student ON student_session_tokens (school_id, student_id);`,
		`CREATE INDEX IF NOT EXISTS idx_lms_modules_school_ta_sort ON lms_modules (school_id, teaching_assignment_id, sort_order);`,
		`CREATE INDEX IF NOT EXISTS idx_lms_materials_school_ta_status ON lms_materials (school_id, teaching_assignment_id, status, sort_order);`,
		`CREATE INDEX IF NOT EXISTS idx_lms_materials_school_module ON lms_materials (school_id, module_id);`,
		`CREATE INDEX IF NOT EXISTS idx_lms_material_progress_school_student ON lms_material_progress (school_id, student_id);`,
		`CREATE INDEX IF NOT EXISTS idx_lms_announcements_school_ta ON lms_announcements (school_id, teaching_assignment_id, is_pinned DESC, created_at DESC);`,
		`CREATE INDEX IF NOT EXISTS idx_lms_assignments_school_ta_status ON lms_assignments (school_id, teaching_assignment_id, status, due_at);`,
		`CREATE INDEX IF NOT EXISTS idx_lms_assignments_school_ta_cat ON lms_assignments (school_id, teaching_assignment_id, assessment_category);`,
		`CREATE INDEX IF NOT EXISTS idx_lms_submissions_school_assignment ON lms_assignment_submissions (school_id, assignment_id, status);`,
		`CREATE INDEX IF NOT EXISTS idx_lms_submissions_school_student ON lms_assignment_submissions (school_id, student_id);`,
		`CREATE INDEX IF NOT EXISTS idx_lms_submission_attachments_school_sub ON lms_submission_attachments (school_id, submission_id);`,
		`CREATE INDEX IF NOT EXISTS idx_lms_att_sessions_school_class_date ON lms_attendance_sessions (school_id, class_id, scope, session_date);`,
		`CREATE INDEX IF NOT EXISTS idx_lms_att_sessions_school_ta_date ON lms_attendance_sessions (school_id, teaching_assignment_id, session_date);`,
		`CREATE INDEX IF NOT EXISTS idx_lms_att_records_school_student ON lms_attendance_records (school_id, student_id);`,
		`CREATE INDEX IF NOT EXISTS idx_cbt_questions_school_subject ON cbt_questions (school_id, subject_id, question_type);`,
		`CREATE INDEX IF NOT EXISTS idx_cbt_questions_school_lo ON cbt_questions (school_id, learning_objective_id);`,
		`CREATE INDEX IF NOT EXISTS idx_cbt_questions_school_author ON cbt_questions (school_id, author_user_id);`,
		`CREATE INDEX IF NOT EXISTS idx_cbt_exams_school_ta_status ON cbt_exams (school_id, teaching_assignment_id, status, opens_at);`,
		`CREATE INDEX IF NOT EXISTS idx_cbt_exam_questions_school_exam ON cbt_exam_questions (school_id, exam_id, sort_order);`,
		`CREATE INDEX IF NOT EXISTS idx_cbt_exam_questions_school_question ON cbt_exam_questions (school_id, question_id);`,
		`CREATE INDEX IF NOT EXISTS idx_cbt_attempts_school_exam_status ON cbt_attempts (school_id, exam_id, status);`,
		`CREATE INDEX IF NOT EXISTS idx_cbt_attempts_school_student ON cbt_attempts (school_id, student_id);`,
		`CREATE INDEX IF NOT EXISTS idx_cbt_attempts_in_progress_expiry ON cbt_attempts (status, expires_at) WHERE status = 'in_progress';`,
		`CREATE INDEX IF NOT EXISTS idx_cbt_attempt_answers_school_attempt ON cbt_attempt_answers (school_id, attempt_id);`,
		`CREATE INDEX IF NOT EXISTS idx_gb_columns_school_ta ON gradebook_columns (school_id, teaching_assignment_id, component, sort_order);`,
		`CREATE INDEX IF NOT EXISTS idx_gb_columns_school_lo ON gradebook_columns (school_id, learning_objective_id);`,
		`CREATE INDEX IF NOT EXISTS idx_gb_scores_school_column ON gradebook_scores (school_id, column_id);`,
		`CREATE INDEX IF NOT EXISTS idx_gb_scores_school_student ON gradebook_scores (school_id, student_id);`,
		`CREATE INDEX IF NOT EXISTS idx_sfg_school_ta ON subject_final_grades (school_id, teaching_assignment_id);`,
		`CREATE INDEX IF NOT EXISTS idx_sfg_school_student_term ON subject_final_grades (school_id, student_id, academic_year, semester);`,
		`CREATE INDEX IF NOT EXISTS idx_p5_projects_school_class_term ON p5_projects (school_id, class_id, academic_year, semester, sort_order);`,
		`CREATE INDEX IF NOT EXISTS idx_p5_assessments_school_student ON p5_student_assessments (school_id, student_id);`,
		`CREATE INDEX IF NOT EXISTS idx_student_ekskul_school_term_student ON student_extracurriculars (school_id, academic_year, semester, student_id, sort_order);`,
		`CREATE INDEX IF NOT EXISTS idx_student_promotion_school_class_term ON student_promotion_decisions (school_id, class_id, academic_year, semester);`,
		`CREATE INDEX IF NOT EXISTS idx_notifications_recipient_feed ON notifications (school_id, recipient_user_id, is_read, created_at DESC);`,
		`CREATE INDEX IF NOT EXISTS idx_notifications_created_at ON notifications (created_at);`,
		`CREATE INDEX IF NOT EXISTS idx_user_device_tokens_school_user ON user_device_tokens (school_id, user_id) WHERE revoked_at IS NULL;`,
		`CREATE INDEX IF NOT EXISTS idx_bg_jobs_worker_queue ON background_jobs (status, created_at ASC) WHERE status IN ('queued','running');`,
		`CREATE INDEX IF NOT EXISTS idx_bg_jobs_school_creator ON background_jobs (school_id, created_by_user_id, created_at DESC);`,
		`CREATE INDEX IF NOT EXISTS idx_bg_jobs_school_type ON background_jobs (school_id, job_type, created_at DESC);`,
		`CREATE INDEX IF NOT EXISTS idx_payment_tx_school_invoice ON payment_transactions (school_id, invoice_id, created_at DESC);`,
		`CREATE INDEX IF NOT EXISTS idx_payment_tx_status_expires ON payment_transactions (status, expires_at) WHERE status = 'pending';`,
	}
}

func EnsurePerformanceIndexes(db *gorm.DB) {
	if db == nil {
		return
	}
	for _, stmt := range PerformanceIndexStatements() {
		if err := db.Exec(stmt).Error; err != nil {
			log.Printf("Warning: failed to ensure performance index (%s): %v", stmt, err)
		}
	}
}

// PreMigrateSubscriptionPlanSoftDeleteSQL ensures deleted_at and the partial
// unique index idx_subscription_plans_code exist BEFORE AutoMigrate(&models.SubscriptionPlan{})
// runs, preventing GORM from failing on legacy uni_subscription_plans_code / missing deleted_at.
func PreMigrateSubscriptionPlanSoftDeleteSQL() string {
	return `DO $$ DECLARE con_name text; idx_name text; BEGIN IF to_regclass('subscription_plans') IS NOT NULL THEN ALTER TABLE subscription_plans ADD COLUMN IF NOT EXISTS deleted_at timestamptz; CREATE INDEX IF NOT EXISTS idx_subscription_plans_deleted_at ON subscription_plans (deleted_at); FOR con_name IN SELECT c.conname FROM pg_constraint c JOIN pg_class t ON t.oid = c.conrelid WHERE t.relname = 'subscription_plans' AND c.contype = 'u' LOOP EXECUTE format('ALTER TABLE subscription_plans DROP CONSTRAINT IF EXISTS %I', con_name); END LOOP; FOR idx_name IN SELECT ci.relname FROM pg_index i JOIN pg_class t ON t.oid = i.indrelid JOIN pg_class ci ON ci.oid = i.indexrelid WHERE t.relname = 'subscription_plans' AND i.indisunique AND NOT i.indisprimary AND i.indpred IS NULL LOOP EXECUTE format('DROP INDEX IF EXISTS %I', idx_name); END LOOP; CREATE UNIQUE INDEX IF NOT EXISTS idx_subscription_plans_code ON subscription_plans (code) WHERE deleted_at IS NULL; END IF; END $$;`
}

// PreMigrateSubscriptionInvoiceIndexSQL converts legacy subscription_invoices
// unique constraints on invoice_number into idx_subscription_invoices_number
// before AutoMigrate(&models.SubscriptionInvoice{}) so GORM does not emit 42704.
// SubscriptionInvoice remains immutable (no deleted_at).
func PreMigrateSubscriptionInvoiceIndexSQL() string {
	return `DO $$ DECLARE con_name text; idx_name text; BEGIN IF to_regclass('subscription_invoices') IS NOT NULL THEN FOR con_name IN SELECT c.conname FROM pg_constraint c JOIN pg_class t ON t.oid = c.conrelid WHERE t.relname = 'subscription_invoices' AND c.contype = 'u' LOOP EXECUTE format('ALTER TABLE subscription_invoices DROP CONSTRAINT IF EXISTS %I', con_name); END LOOP; FOR idx_name IN SELECT ci.relname FROM pg_index i JOIN pg_class t ON t.oid = i.indrelid JOIN pg_class ci ON ci.oid = i.indexrelid WHERE t.relname = 'subscription_invoices' AND i.indisunique AND NOT i.indisprimary AND ci.relname <> 'idx_subscription_invoices_number' LOOP EXECUTE format('DROP INDEX IF EXISTS %I', idx_name); END LOOP; CREATE UNIQUE INDEX IF NOT EXISTS idx_subscription_invoices_number ON subscription_invoices (invoice_number); END IF; END $$;`
}

// SoftDeletePartialIndexStatements returns idempotent PostgreSQL statements that
// ensure deleted_at columns/indexes exist across all 26 soft-deletable tables
// and convert legacy unconditional unique constraints/indexes into partial unique
// indexes (WHERE deleted_at IS NULL).
func SoftDeletePartialIndexStatements() []string {
	return []string{
		`DO $$ DECLARE tbl text; tables text[] := ARRAY['schools','users','academic_years','semesters','classes','students','books','assessment_types','structure_types','report_categories','report_watermarks','assessment_groups','curriculum_templates','curriculum_template_nodes','subscription_plans','student_enrollments','assessment_group_subjects','book_narrative_mappings','grades','attendances','report_notes','development_narratives','student_evidences','student_health_examinations','parent_reflections','curriculum_applications','parent_student_links','teaching_assignments','class_schedules','media_objects','student_access_sessions','lms_modules','lms_materials','lms_announcements','lms_assignments','lms_assignment_submissions','lms_attendance_sessions','cbt_questions','cbt_exams','gradebook_weight_configs','gradebook_columns','subject_final_grades','p5_projects','student_extracurriculars']; BEGIN FOREACH tbl IN ARRAY tables LOOP IF to_regclass(tbl) IS NOT NULL THEN EXECUTE format('ALTER TABLE %I ADD COLUMN IF NOT EXISTS deleted_at timestamptz', tbl); EXECUTE format('CREATE INDEX IF NOT EXISTS %I ON %I (deleted_at)', 'idx_' || tbl || '_deleted_at', tbl); END IF; END LOOP; END $$;`,
		PreMigrateSubscriptionPlanSoftDeleteSQL(),
		`DO $$ DECLARE con_name text; idx_name text; BEGIN IF to_regclass('schools') IS NOT NULL THEN FOR con_name IN SELECT c.conname FROM pg_constraint c JOIN pg_class t ON t.oid = c.conrelid WHERE t.relname = 'schools' AND c.contype = 'u' LOOP EXECUTE format('ALTER TABLE schools DROP CONSTRAINT IF EXISTS %I', con_name); END LOOP; FOR idx_name IN SELECT ci.relname FROM pg_index i JOIN pg_class t ON t.oid = i.indrelid JOIN pg_class ci ON ci.oid = i.indexrelid WHERE t.relname = 'schools' AND i.indisunique AND NOT i.indisprimary AND i.indpred IS NULL LOOP EXECUTE format('DROP INDEX IF EXISTS %I', idx_name); END LOOP; CREATE UNIQUE INDEX IF NOT EXISTS idx_schools_name ON schools (name) WHERE deleted_at IS NULL; CREATE UNIQUE INDEX IF NOT EXISTS idx_schools_code ON schools (code) WHERE deleted_at IS NULL; END IF; END $$;`,
		`DO $$ DECLARE con_name text; idx_name text; BEGIN IF to_regclass('users') IS NOT NULL THEN FOR con_name IN SELECT c.conname FROM pg_constraint c JOIN pg_class t ON t.oid = c.conrelid WHERE t.relname = 'users' AND c.contype = 'u' LOOP EXECUTE format('ALTER TABLE users DROP CONSTRAINT IF EXISTS %I', con_name); END LOOP; FOR idx_name IN SELECT ci.relname FROM pg_index i JOIN pg_class t ON t.oid = i.indrelid JOIN pg_class ci ON ci.oid = i.indexrelid WHERE t.relname = 'users' AND i.indisunique AND NOT i.indisprimary AND (i.indpred IS NULL OR ci.relname = 'idx_username_school' OR (ci.relname = 'uq_users_username_global' AND LOWER(pg_get_indexdef(i.indexrelid)) NOT LIKE '%lower(%')) LOOP EXECUTE format('DROP INDEX IF EXISTS %I', idx_name); END LOOP; WITH ranked AS (SELECT id, username, ROW_NUMBER() OVER (PARTITION BY LOWER(username) ORDER BY created_at ASC, id ASC) AS rn FROM users WHERE deleted_at IS NULL) UPDATE users u SET username = LEFT(u.username, 38) || '_' || r.rn::text || '_' || SUBSTR(REPLACE(u.id::text, '-', ''), 1, 4) FROM ranked r WHERE u.id = r.id AND r.rn > 1; CREATE UNIQUE INDEX IF NOT EXISTS uq_users_username_global ON users (LOWER(username)) WHERE deleted_at IS NULL; END IF; END $$;`,
		`DO $$ DECLARE con_name text; idx_name text; BEGIN IF to_regclass('classes') IS NOT NULL THEN FOR con_name IN SELECT c.conname FROM pg_constraint c JOIN pg_class t ON t.oid = c.conrelid WHERE t.relname = 'classes' AND c.contype = 'u' LOOP EXECUTE format('ALTER TABLE classes DROP CONSTRAINT IF EXISTS %I', con_name); END LOOP; FOR idx_name IN SELECT ci.relname FROM pg_index i JOIN pg_class t ON t.oid = i.indrelid JOIN pg_class ci ON ci.oid = i.indexrelid WHERE t.relname = 'classes' AND i.indisunique AND NOT i.indisprimary AND i.indpred IS NULL LOOP EXECUTE format('DROP INDEX IF EXISTS %I', idx_name); END LOOP; CREATE UNIQUE INDEX IF NOT EXISTS idx_class_name_school ON classes (name, school_id) WHERE deleted_at IS NULL; END IF; END $$;`,
		`DO $$ DECLARE con_name text; idx_name text; BEGIN IF to_regclass('students') IS NOT NULL THEN FOR con_name IN SELECT c.conname FROM pg_constraint c JOIN pg_class t ON t.oid = c.conrelid WHERE t.relname = 'students' AND c.contype = 'u' LOOP EXECUTE format('ALTER TABLE students DROP CONSTRAINT IF EXISTS %I', con_name); END LOOP; FOR idx_name IN SELECT ci.relname FROM pg_index i JOIN pg_class t ON t.oid = i.indrelid JOIN pg_class ci ON ci.oid = i.indexrelid WHERE t.relname = 'students' AND i.indisunique AND NOT i.indisprimary AND (i.indpred IS NULL OR pg_get_expr(i.indpred, i.indrelid) NOT LIKE '%deleted_at%') LOOP EXECUTE format('DROP INDEX IF EXISTS %I', idx_name); END LOOP; CREATE UNIQUE INDEX IF NOT EXISTS idx_student_email_school ON students (school_id, email) WHERE email IS NOT NULL AND email <> '' AND deleted_at IS NULL; END IF; END $$;`,
		`DO $$ BEGIN IF to_regclass('structure_types') IS NOT NULL THEN ALTER TABLE structure_types DROP CONSTRAINT IF EXISTS uq_structure_types_school_code; IF EXISTS (SELECT 1 FROM pg_class c JOIN pg_index i ON i.indexrelid = c.oid WHERE c.relname = 'uq_structure_types_school_code' AND i.indpred IS NULL) THEN DROP INDEX IF EXISTS uq_structure_types_school_code; END IF; CREATE UNIQUE INDEX IF NOT EXISTS uq_structure_types_school_code ON structure_types (school_id, code) WHERE deleted_at IS NULL; END IF; END $$;`,
		`DO $$ BEGIN IF to_regclass('report_categories') IS NOT NULL THEN ALTER TABLE report_categories DROP CONSTRAINT IF EXISTS uq_report_categories_school_code; IF EXISTS (SELECT 1 FROM pg_class c JOIN pg_index i ON i.indexrelid = c.oid WHERE c.relname = 'uq_report_categories_school_code' AND i.indpred IS NULL) THEN DROP INDEX IF EXISTS uq_report_categories_school_code; END IF; CREATE UNIQUE INDEX IF NOT EXISTS uq_report_categories_school_code ON report_categories (school_id, code) WHERE deleted_at IS NULL; END IF; END $$;`,
		`DO $$ BEGIN IF to_regclass('curriculum_templates') IS NOT NULL THEN ALTER TABLE curriculum_templates DROP CONSTRAINT IF EXISTS uq_curriculum_template_version; DROP INDEX IF EXISTS idx_curriculum_template_version; IF EXISTS (SELECT 1 FROM pg_class c JOIN pg_index i ON i.indexrelid = c.oid WHERE c.relname = 'uq_curriculum_template_global_version' AND pg_get_expr(i.indpred, i.indrelid) NOT LIKE '%deleted_at%') THEN DROP INDEX IF EXISTS uq_curriculum_template_global_version; END IF; IF EXISTS (SELECT 1 FROM pg_class c JOIN pg_index i ON i.indexrelid = c.oid WHERE c.relname = 'uq_curriculum_template_school_version' AND pg_get_expr(i.indpred, i.indrelid) NOT LIKE '%deleted_at%') THEN DROP INDEX IF EXISTS uq_curriculum_template_school_version; END IF; CREATE UNIQUE INDEX IF NOT EXISTS uq_curriculum_template_global_version ON curriculum_templates (code, version) WHERE school_id IS NULL AND deleted_at IS NULL; CREATE UNIQUE INDEX IF NOT EXISTS uq_curriculum_template_school_version ON curriculum_templates (school_id, code, version) WHERE school_id IS NOT NULL AND deleted_at IS NULL; END IF; END $$;`,
		`DO $$ BEGIN IF to_regclass('student_enrollments') IS NOT NULL THEN IF EXISTS (SELECT 1 FROM pg_class c JOIN pg_index i ON i.indexrelid = c.oid WHERE c.relname = 'idx_student_term' AND i.indpred IS NULL) THEN DROP INDEX IF EXISTS idx_student_term; END IF; CREATE UNIQUE INDEX IF NOT EXISTS idx_student_term ON student_enrollments (student_id, class_id, academic_year, semester) WHERE deleted_at IS NULL; END IF; END $$;`,
		`DO $$ BEGIN IF to_regclass('assessment_group_subjects') IS NOT NULL THEN IF EXISTS (SELECT 1 FROM pg_class c JOIN pg_index i ON i.indexrelid = c.oid WHERE c.relname = 'idx_assessment_group_subject' AND i.indpred IS NULL) THEN DROP INDEX IF EXISTS idx_assessment_group_subject; END IF; CREATE UNIQUE INDEX IF NOT EXISTS idx_assessment_group_subject ON assessment_group_subjects (assessment_group_id, book_id) WHERE deleted_at IS NULL; END IF; END $$;`,
		`DO $$ BEGIN IF to_regclass('book_narrative_mappings') IS NOT NULL THEN ALTER TABLE book_narrative_mappings DROP CONSTRAINT IF EXISTS uq_book_narrative_mapping_option; IF EXISTS (SELECT 1 FROM pg_class c JOIN pg_index i ON i.indexrelid = c.oid WHERE c.relname = 'uq_book_narrative_mapping_option' AND i.indpred IS NULL) THEN DROP INDEX IF EXISTS uq_book_narrative_mapping_option; END IF; CREATE UNIQUE INDEX IF NOT EXISTS uq_book_narrative_mapping_option ON book_narrative_mappings (school_id, subject_id, assessment_type_id, option_value) WHERE deleted_at IS NULL; IF EXISTS (SELECT 1 FROM pg_constraint c JOIN pg_index i ON i.indexrelid = c.conindid WHERE c.conname = 'ex_book_narrative_mapping_numeric_no_overlap' AND c.conrelid = 'book_narrative_mappings'::regclass AND pg_get_expr(i.indpred, i.indrelid) NOT LIKE '%deleted_at%') THEN ALTER TABLE book_narrative_mappings DROP CONSTRAINT IF EXISTS ex_book_narrative_mapping_numeric_no_overlap; END IF; IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'ex_book_narrative_mapping_numeric_no_overlap' AND conrelid = 'book_narrative_mappings'::regclass) AND EXISTS (SELECT 1 FROM pg_extension WHERE extname = 'btree_gist') THEN ALTER TABLE book_narrative_mappings ADD CONSTRAINT ex_book_narrative_mapping_numeric_no_overlap EXCLUDE USING gist (school_id WITH =, subject_id WITH =, assessment_type_id WITH =, numrange(min_value, max_value, '[]') WITH &&) WHERE (input_type = 'number' AND deleted_at IS NULL); END IF; END IF; END $$;`,
		`DO $$ BEGIN IF to_regclass('attendances') IS NOT NULL THEN IF EXISTS (SELECT 1 FROM pg_class c JOIN pg_index i ON i.indexrelid = c.oid WHERE c.relname = 'idx_attendance_term_student_school' AND i.indpred IS NULL) THEN DROP INDEX IF EXISTS idx_attendance_term_student_school; END IF; CREATE UNIQUE INDEX IF NOT EXISTS idx_attendance_term_student_school ON attendances (school_id, student_id, semester, academic_year) WHERE deleted_at IS NULL; END IF; END $$;`,
		`DO $$ BEGIN IF to_regclass('report_notes') IS NOT NULL THEN IF EXISTS (SELECT 1 FROM pg_class c JOIN pg_index i ON i.indexrelid = c.oid WHERE c.relname = 'idx_report_note_term_student_school' AND i.indpred IS NULL) THEN DROP INDEX IF EXISTS idx_report_note_term_student_school; END IF; CREATE UNIQUE INDEX IF NOT EXISTS idx_report_note_term_student_school ON report_notes (school_id, student_id, semester, academic_year) WHERE deleted_at IS NULL; END IF; END $$;`,
		`DO $$ BEGIN IF to_regclass('development_narratives') IS NOT NULL THEN ALTER TABLE development_narratives DROP CONSTRAINT IF EXISTS uq_development_narrative_scope; DROP INDEX IF EXISTS uq_development_narrative_scope; IF EXISTS (SELECT 1 FROM pg_class c JOIN pg_index i ON i.indexrelid = c.oid WHERE c.relname = 'idx_narrative_scope' AND i.indpred IS NULL) THEN DROP INDEX IF EXISTS idx_narrative_scope; END IF; CREATE UNIQUE INDEX IF NOT EXISTS idx_narrative_scope ON development_narratives (school_id, student_id, book_id, semester, academic_year) WHERE deleted_at IS NULL; END IF; END $$;`,
		`DO $$ BEGIN IF to_regclass('student_evidences') IS NOT NULL THEN IF EXISTS (SELECT 1 FROM pg_class c JOIN pg_index i ON i.indexrelid = c.oid WHERE c.relname = 'uq_student_evidence_slot' AND i.indpred IS NULL) THEN DROP INDEX IF EXISTS uq_student_evidence_slot; END IF; CREATE UNIQUE INDEX IF NOT EXISTS uq_student_evidence_slot ON student_evidences (school_id, student_id, book_id, academic_year, semester, display_order) WHERE deleted_at IS NULL; END IF; END $$;`,
		`DO $$ BEGIN IF to_regclass('student_health_examinations') IS NOT NULL THEN ALTER TABLE student_health_examinations DROP CONSTRAINT IF EXISTS uq_student_health_scope; DROP INDEX IF EXISTS uq_student_health_scope; IF EXISTS (SELECT 1 FROM pg_class c JOIN pg_index i ON i.indexrelid = c.oid WHERE c.relname = 'idx_health_scope' AND i.indpred IS NULL) THEN DROP INDEX IF EXISTS idx_health_scope; END IF; CREATE UNIQUE INDEX IF NOT EXISTS idx_health_scope ON student_health_examinations (school_id, student_id, academic_year, semester, period) WHERE deleted_at IS NULL; END IF; END $$;`,
		`DO $$ BEGIN IF to_regclass('parent_reflections') IS NOT NULL THEN IF EXISTS (SELECT 1 FROM pg_class c JOIN pg_index i ON i.indexrelid = c.oid WHERE c.relname = 'idx_parent_reflection_term_student_school' AND i.indpred IS NULL) THEN DROP INDEX IF EXISTS idx_parent_reflection_term_student_school; END IF; CREATE UNIQUE INDEX IF NOT EXISTS idx_parent_reflection_term_student_school ON parent_reflections (school_id, student_id, semester, academic_year) WHERE deleted_at IS NULL; END IF; END $$;`,
		`DO $$ BEGIN IF to_regclass('students') IS NOT NULL THEN CREATE UNIQUE INDEX IF NOT EXISTS uq_students_user_id ON students (user_id) WHERE user_id IS NOT NULL AND deleted_at IS NULL; END IF; END $$;`,
		`DO $$ BEGIN IF to_regclass('parent_student_links') IS NOT NULL THEN CREATE UNIQUE INDEX IF NOT EXISTS uq_parent_student_link ON parent_student_links (school_id, parent_user_id, student_id) WHERE deleted_at IS NULL; END IF; END $$;`,
		`DO $$ BEGIN IF to_regclass('teaching_assignments') IS NOT NULL THEN CREATE UNIQUE INDEX IF NOT EXISTS uq_teaching_assignment_slot ON teaching_assignments (school_id, academic_year_id, semester_id, class_id, subject_id) WHERE deleted_at IS NULL; END IF; END $$;`,
		`DO $$ BEGIN IF to_regclass('media_objects') IS NOT NULL THEN CREATE UNIQUE INDEX IF NOT EXISTS uq_media_objects_key ON media_objects (object_key) WHERE deleted_at IS NULL; END IF; END $$;`,
		`DO $$ BEGIN IF to_regclass('student_session_tokens') IS NOT NULL THEN CREATE UNIQUE INDEX IF NOT EXISTS uq_sst_active_per_student ON student_session_tokens (session_id, student_id) WHERE revoked_at IS NULL; END IF; END $$;`,
		`DO $$ BEGIN IF to_regclass('lms_assignment_submissions') IS NOT NULL THEN CREATE UNIQUE INDEX IF NOT EXISTS uq_lms_assignment_submissions_student ON lms_assignment_submissions (assignment_id, student_id) WHERE deleted_at IS NULL; END IF; END $$;`,
		`DO $$ BEGIN IF to_regclass('lms_attendance_sessions') IS NOT NULL THEN CREATE UNIQUE INDEX IF NOT EXISTS uq_lms_att_homeroom_daily ON lms_attendance_sessions (school_id, class_id, session_date) WHERE scope = 'homeroom_daily' AND deleted_at IS NULL; CREATE UNIQUE INDEX IF NOT EXISTS uq_lms_att_subject_session ON lms_attendance_sessions (school_id, teaching_assignment_id, session_date, meeting_no) WHERE scope = 'subject_session' AND deleted_at IS NULL; END IF; END $$;`,
		`DO $$ BEGIN IF to_regclass('gradebook_weight_configs') IS NOT NULL THEN CREATE UNIQUE INDEX IF NOT EXISTS uq_gb_weights_school_default ON gradebook_weight_configs (school_id, academic_year_id, semester_id) WHERE teaching_assignment_id IS NULL AND deleted_at IS NULL; CREATE UNIQUE INDEX IF NOT EXISTS uq_gb_weights_ta ON gradebook_weight_configs (school_id, academic_year_id, semester_id, teaching_assignment_id) WHERE teaching_assignment_id IS NOT NULL AND deleted_at IS NULL; END IF; END $$;`,
		`DO $$ BEGIN IF to_regclass('gradebook_columns') IS NOT NULL THEN CREATE UNIQUE INDEX IF NOT EXISTS uq_gb_columns_source ON gradebook_columns (teaching_assignment_id, source_type, source_id) WHERE source_id IS NOT NULL AND deleted_at IS NULL; END IF; END $$;`,
		`DO $$ BEGIN IF to_regclass('subject_final_grades') IS NOT NULL THEN CREATE UNIQUE INDEX IF NOT EXISTS uq_sfg_ta_student ON subject_final_grades (teaching_assignment_id, student_id) WHERE deleted_at IS NULL; CREATE UNIQUE INDEX IF NOT EXISTS uq_sfg_student_subject_term ON subject_final_grades (school_id, student_id, subject_id, academic_year, semester) WHERE deleted_at IS NULL; END IF; END $$;`,
		`DO $$ BEGIN IF to_regclass('user_device_tokens') IS NOT NULL THEN CREATE UNIQUE INDEX IF NOT EXISTS uq_user_device_tokens_active ON user_device_tokens (user_id, fcm_token) WHERE revoked_at IS NULL; END IF; END $$;`,
	}
}

func EnsureSoftDeletePartialIndexes(db *gorm.DB) {
	if db == nil {
		return
	}
	for _, stmt := range SoftDeletePartialIndexStatements() {
		if err := db.Exec(stmt).Error; err != nil {
			log.Printf("Warning: failed to ensure soft-delete partial unique index: %v", err)
		}
	}
}

type Database interface {
	Offset(offset int) *gorm.DB
	Limit(limit int) *gorm.DB
	Find(interface{}, ...interface{}) *gorm.DB
	Create(value interface{}) *gorm.DB
	Where(query interface{}, args ...interface{}) Database
	Delete(interface{}, ...interface{}) *gorm.DB
	Model(model interface{}) *gorm.DB
	First(dest interface{}, conds ...interface{}) Database
	Preload(query string, args ...interface{}) Database
	Updates(interface{}) *gorm.DB
	Order(value interface{}) *gorm.DB
	Error() error
	Transaction(func(Database) error) error
}

type GormDatabase struct {
	*gorm.DB
}

func (db *GormDatabase) Where(query interface{}, args ...interface{}) Database {
	return &GormDatabase{db.DB.Where(query, args...)}
}

func (db *GormDatabase) First(dest interface{}, conds ...interface{}) Database {
	return &GormDatabase{db.DB.First(dest, conds...)}
}

func (db *GormDatabase) Preload(query string, args ...interface{}) Database {
	return &GormDatabase{db.DB.Preload(query, args...)}
}

func (db *GormDatabase) Error() error {
	return db.DB.Error
}

func (db *GormDatabase) Transaction(fn func(Database) error) error {
	return db.DB.Transaction(func(tx *gorm.DB) error {
		return fn(&GormDatabase{DB: tx})
	})
}

func (db *GormDatabase) WithContext(ctx context.Context) Database {
	if db == nil || db.DB == nil || ctx == nil {
		return db
	}
	return &GormDatabase{DB: db.DB.WithContext(ctx)}
}

// WithContext returns a context-scoped Database when supported by the underlying implementation.
func WithContext(db Database, ctx context.Context) Database {
	if db == nil || ctx == nil {
		return db
	}
	if aware, ok := db.(interface{ WithContext(context.Context) Database }); ok {
		return aware.WithContext(ctx)
	}
	return db
}

// BuildPostgresDSN constructs the PostgreSQL connection URL from environment
// variables while honoring DB_SSLMODE (or POSTGRES_SSLMODE), defaulting to "disable".
func BuildPostgresDSN() string {
	dbHost := os.Getenv("POSTGRES_HOST")
	if dbHost == "" {
		dbHost = os.Getenv("DB_HOST")
	}
	dbName := os.Getenv("POSTGRES_DB")
	if dbName == "" {
		dbName = os.Getenv("DB_NAME")
	}
	dbUser := os.Getenv("POSTGRES_USER")
	if dbUser == "" {
		dbUser = os.Getenv("DB_USER")
	}
	dbPass := os.Getenv("POSTGRES_PASSWORD")
	if dbPass == "" {
		dbPass = os.Getenv("DB_PASSWORD")
	}
	dbPort := os.Getenv("POSTGRES_PORT")
	if dbPort == "" {
		dbPort = os.Getenv("DB_PORT")
	}
	sslMode := strings.TrimSpace(os.Getenv("DB_SSLMODE"))
	if sslMode == "" {
		sslMode = strings.TrimSpace(os.Getenv("POSTGRES_SSLMODE"))
	}
	if sslMode == "" {
		sslMode = "disable"
	}
	u := &url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(dbUser, dbPass),
		Host:   fmt.Sprintf("%s:%s", dbHost, dbPort),
		Path:   "/" + dbName,
	}
	q := u.Query()
	q.Set("sslmode", sslMode)
	u.RawQuery = q.Encode()
	return u.String()
}

func NewDatabase() *gorm.DB {
	var database *gorm.DB
	var err error

	errEnv := godotenv.Load()
	if errEnv != nil {
		log.Println("Error loading .env file")
	}

	dbURl := BuildPostgresDSN()

	for i := 1; i <= 3; i++ {
		database, err = gorm.Open(postgres.Open(dbURl), &gorm.Config{})
		if err == nil {
			break
		} else {
			log.Printf("Attempt %d: Failed to initialize database. Retrying...", i)
			time.Sleep(3 * time.Second)
		}
	}
	if database != nil {
		if sqlDB, sqlErr := database.DB(); sqlErr == nil && sqlDB != nil {
			ConfigureConnectionPool(sqlDB)
		} else if sqlErr != nil {
			log.Printf("Warning: failed to configure database connection pool: %v", sqlErr)
		}
	}
	// Fix GORM mis-named columns (PrincipalNIP -> principal_n_ip, NPSN -> n_p_s_n)
	database.Exec(`DO $$ BEGIN IF EXISTS (SELECT 1 FROM information_schema.columns WHERE table_name='schools' AND column_name='principal_n_ip') THEN ALTER TABLE schools RENAME COLUMN principal_n_ip TO principal_nip; END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF EXISTS (SELECT 1 FROM information_schema.columns WHERE table_name='schools' AND column_name='n_p_s_n') THEN ALTER TABLE schools RENAME COLUMN n_p_s_n TO npsn; END IF; END $$;`)

	database.Exec(PreMigrateSubscriptionPlanSoftDeleteSQL())
	database.AutoMigrate(&models.SubscriptionPlan{})
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_subscription_plans_price_idr') THEN ALTER TABLE subscription_plans ADD CONSTRAINT chk_subscription_plans_price_idr CHECK (price_idr > 0); END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_subscription_plans_duration_years') THEN ALTER TABLE subscription_plans ADD CONSTRAINT chk_subscription_plans_duration_years CHECK (duration_years >= 1); END IF; END $$;`)
	seedDefaultSubscriptionPlan(database)

	database.AutoMigrate(&models.School{})
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_schools_subscription_status') THEN ALTER TABLE schools ADD CONSTRAINT chk_schools_subscription_status CHECK (subscription_status IN ('trial', 'active', 'grace', 'expired')); END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_schools_subscription_plan') THEN ALTER TABLE schools ADD CONSTRAINT fk_schools_subscription_plan FOREIGN KEY (subscription_plan_id) REFERENCES subscription_plans(id) ON DELETE SET NULL; END IF; END $$;`)
	database.Exec(`UPDATE schools SET subscription_plan_id = (SELECT id FROM subscription_plans WHERE code = 'tahunan_standar' LIMIT 1) WHERE subscription_plan_id IS NULL;`)
	database.Exec(`UPDATE schools SET subscription_grace_until = subscription_expires_at + INTERVAL '30 days' WHERE subscription_grace_until IS NULL AND subscription_expires_at IS NOT NULL;`)

	database.Exec(PreMigrateSubscriptionInvoiceIndexSQL())
	database.AutoMigrate(&models.SubscriptionInvoice{})
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_subscription_invoices_status') THEN ALTER TABLE subscription_invoices ADD CONSTRAINT chk_subscription_invoices_status CHECK (status IN ('unpaid', 'paid', 'void')); END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_subscription_invoices_amount_idr') THEN ALTER TABLE subscription_invoices ADD CONSTRAINT chk_subscription_invoices_amount_idr CHECK (amount_idr >= 0); END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_subscription_invoices_years') THEN ALTER TABLE subscription_invoices ADD CONSTRAINT chk_subscription_invoices_years CHECK (years_snapshot >= 1); END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_subscription_invoices_school') THEN ALTER TABLE subscription_invoices ADD CONSTRAINT fk_subscription_invoices_school FOREIGN KEY (school_id) REFERENCES schools(id) ON DELETE RESTRICT; END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_subscription_invoices_plan') THEN ALTER TABLE subscription_invoices ADD CONSTRAINT fk_subscription_invoices_plan FOREIGN KEY (plan_id) REFERENCES subscription_plans(id) ON DELETE SET NULL; END IF; END $$;`)
	database.Exec(`CREATE INDEX IF NOT EXISTS idx_subscription_invoices_school_issued ON subscription_invoices (school_id, issued_at DESC);`)
	database.Exec(`CREATE INDEX IF NOT EXISTS idx_subscription_invoices_status_issued ON subscription_invoices (status, issued_at DESC);`)
	database.AutoMigrate(&models.AcademicYear{})
	database.AutoMigrate(&models.Semester{})

	database.AutoMigrate(&models.Student{})
	database.AutoMigrate(&models.ReportWatermark{})
	database.AutoMigrate(&models.Class{})
	seedInitialWatermarks(database)
	database.AutoMigrate(&models.StudentEnrollment{})
	database.AutoMigrate(&models.AssessmentGroup{})
	database.AutoMigrate(&models.AssessmentGroupSubject{})
	database.AutoMigrate(&models.AssessmentType{})
	database.AutoMigrate(&models.StructureType{})
	database.AutoMigrate(&models.ReportCategory{})
	database.AutoMigrate(&models.BookNarrativeMapping{})
	database.AutoMigrate(&models.CurriculumTemplate{})
	database.AutoMigrate(&models.CurriculumTemplateNode{})
	database.AutoMigrate(&models.CurriculumApplication{})
	database.AutoMigrate(&models.Book{})
	seedKurmerPondasiTemplate(database)
	seedKurmerFaseAFTemplates(database)

	// Alter numeric to varchar manually for PG
	database.Exec("ALTER TABLE grades ALTER COLUMN final_score TYPE varchar(255) USING final_score::text;")

	database.AutoMigrate(&models.Grade{})
	database.AutoMigrate(&models.ReportCard{})
	database.AutoMigrate(&models.Attendance{})
	database.AutoMigrate(&models.ReportNote{})
	database.AutoMigrate(&models.DevelopmentNarrative{})
	database.AutoMigrate(&models.StudentEvidence{})
	database.AutoMigrate(&models.StudentHealthExamination{})
	database.AutoMigrate(&models.ParentReflection{})
	database.AutoMigrate(&models.AuditLog{})
	database.AutoMigrate(&models.User{})
	database.AutoMigrate(&models.RefreshToken{})
	database.AutoMigrate(&models.ParentStudentLink{})
	database.AutoMigrate(&models.TeachingAssignment{})
	database.AutoMigrate(&models.ClassSchedule{})
	database.AutoMigrate(&models.MediaObject{})
	database.AutoMigrate(&models.StudentAccessSession{})
	database.AutoMigrate(&models.StudentSessionToken{})
	database.AutoMigrate(&models.LMSModule{})
	database.AutoMigrate(&models.LMSMaterial{})
	database.AutoMigrate(&models.LMSMaterialProgress{})
	database.AutoMigrate(&models.LMSAnnouncement{})
	database.AutoMigrate(&models.LMSAssignment{})
	database.AutoMigrate(&models.LMSAssignmentSubmission{})
	database.AutoMigrate(&models.LMSSubmissionAttachment{})
	database.AutoMigrate(&models.LMSAttendanceSession{})
	database.AutoMigrate(&models.LMSAttendanceRecord{})
	database.AutoMigrate(&models.CBTQuestion{})
	database.AutoMigrate(&models.CBTExam{})
	database.AutoMigrate(&models.CBTExamQuestion{})
	database.AutoMigrate(&models.CBTAttempt{})
	database.AutoMigrate(&models.CBTAttemptAnswer{})
	database.AutoMigrate(&models.GradebookWeightConfig{})
	database.AutoMigrate(&models.GradebookColumn{})
	database.AutoMigrate(&models.GradebookScore{})
	database.AutoMigrate(&models.SubjectFinalGrade{})
	database.AutoMigrate(&models.P5Project{})
	database.AutoMigrate(&models.P5StudentAssessment{})
	database.AutoMigrate(&models.StudentExtracurricular{})
	database.AutoMigrate(&models.StudentPromotionDecision{})
	database.AutoMigrate(&models.Notification{})
	database.AutoMigrate(&models.UserDeviceToken{})
	database.AutoMigrate(&models.BackgroundJob{})
	database.AutoMigrate(&models.PaymentTransaction{})
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_payment_tx_provider') THEN ALTER TABLE payment_transactions ADD CONSTRAINT chk_payment_tx_provider CHECK (provider IN ('mock','midtrans','xendit','tripay')); END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_payment_tx_channel') THEN ALTER TABLE payment_transactions ADD CONSTRAINT chk_payment_tx_channel CHECK (payment_channel IN ('qris','va_bca','va_bni','va_bri','va_mandiri','va_permata','other')); END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_payment_tx_amount') THEN ALTER TABLE payment_transactions ADD CONSTRAINT chk_payment_tx_amount CHECK (amount_idr > 0); END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_payment_tx_status') THEN ALTER TABLE payment_transactions ADD CONSTRAINT chk_payment_tx_status CHECK (status IN ('pending','paid','expired','failed','refunded')); END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_payment_tx_school') THEN ALTER TABLE payment_transactions ADD CONSTRAINT fk_payment_tx_school FOREIGN KEY (school_id) REFERENCES schools(id) ON DELETE RESTRICT; END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_payment_tx_invoice') THEN ALTER TABLE payment_transactions ADD CONSTRAINT fk_payment_tx_invoice FOREIGN KEY (invoice_id) REFERENCES subscription_invoices(id) ON DELETE RESTRICT; END IF; END $$;`)
	database.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS uq_payment_tx_external_order ON payment_transactions (external_order_id);`)
	database.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS uq_payment_tx_provider_event ON payment_transactions (provider, webhook_event_id) WHERE webhook_event_id IS NOT NULL;`)
	database.Exec(`CREATE INDEX IF NOT EXISTS idx_payment_tx_school_invoice ON payment_transactions (school_id, invoice_id, created_at DESC);`)
	database.Exec(`CREATE INDEX IF NOT EXISTS idx_payment_tx_status_expires ON payment_transactions (status, expires_at) WHERE status = 'pending';`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_background_jobs_type') THEN ALTER TABLE background_jobs ADD CONSTRAINT chk_background_jobs_type CHECK (job_type IN ('report_zip_export','leger_excel_export')); END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_background_jobs_status') THEN ALTER TABLE background_jobs ADD CONSTRAINT chk_background_jobs_status CHECK (status IN ('queued','running','completed','failed','canceled')); END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_background_jobs_progress') THEN ALTER TABLE background_jobs ADD CONSTRAINT chk_background_jobs_progress CHECK (progress >= 0 AND progress <= 100); END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_background_jobs_max_attempts') THEN ALTER TABLE background_jobs ADD CONSTRAINT chk_background_jobs_max_attempts CHECK (max_attempts >= 1 AND max_attempts <= 5); END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_notifications_category') THEN ALTER TABLE notifications ADD CONSTRAINT chk_notifications_category CHECK (category IN ('material_published','announcement_posted','assignment_published','assignment_graded','cbt_published','report_finalized','subscription_billing','system')); END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_user_device_tokens_platform') THEN ALTER TABLE user_device_tokens ADD CONSTRAINT chk_user_device_tokens_platform CHECK (platform IN ('android','ios','web')); END IF; END $$;`)
	database.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS uq_user_device_tokens_active ON user_device_tokens (user_id, fcm_token) WHERE revoked_at IS NULL;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_p5_projects_semester') THEN ALTER TABLE p5_projects ADD CONSTRAINT chk_p5_projects_semester CHECK (semester IN (1, 2)); END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_student_ekskul_semester') THEN ALTER TABLE student_extracurriculars ADD CONSTRAINT chk_student_ekskul_semester CHECK (semester IN (1, 2)); END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_student_ekskul_predicate') THEN ALTER TABLE student_extracurriculars ADD CONSTRAINT chk_student_ekskul_predicate CHECK (predicate IN ('Sangat Baik','Baik','Cukup','Kurang')); END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_student_promotion_semester') THEN ALTER TABLE student_promotion_decisions ADD CONSTRAINT chk_student_promotion_semester CHECK (semester IN (1, 2)); END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_student_promotion_decision') THEN ALTER TABLE student_promotion_decisions ADD CONSTRAINT chk_student_promotion_decision CHECK (decision IN ('naik_kelas','tinggal_kelas','lulus','tidak_lulus')); END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_student_promotion_target_grade') THEN ALTER TABLE student_promotion_decisions ADD CONSTRAINT chk_student_promotion_target_grade CHECK (target_grade_level IS NULL OR (target_grade_level >= 1 AND target_grade_level <= 12)); END IF; END $$;`)
	database.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS uq_p5_assessments_project_student ON p5_student_assessments (project_id, student_id);`)
	database.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS uq_student_promotion_term ON student_promotion_decisions (school_id, student_id, academic_year, semester);`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_lms_assignments_category') THEN ALTER TABLE lms_assignments ADD CONSTRAINT chk_lms_assignments_category CHECK (assessment_category IN ('formatif','sumatif')); END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_gb_weights_range') THEN ALTER TABLE gradebook_weight_configs ADD CONSTRAINT chk_gb_weights_range CHECK (formatif_weight >= 0 AND formatif_weight <= 100 AND sumatif_weight >= 0 AND sumatif_weight <= 100 AND sas_sat_weight >= 0 AND sas_sat_weight <= 100); END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_gb_weights_sum') THEN ALTER TABLE gradebook_weight_configs ADD CONSTRAINT chk_gb_weights_sum CHECK (formatif_weight + sumatif_weight + sas_sat_weight = 100); END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_gb_weights_rounding') THEN ALTER TABLE gradebook_weight_configs ADD CONSTRAINT chk_gb_weights_rounding CHECK (rounding_mode IN ('half_up_int','half_up_2dp')); END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_gb_weights_kktp') THEN ALTER TABLE gradebook_weight_configs ADD CONSTRAINT chk_gb_weights_kktp CHECK (kktp_threshold >= 0 AND kktp_threshold <= 100); END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_gb_columns_component') THEN ALTER TABLE gradebook_columns ADD CONSTRAINT chk_gb_columns_component CHECK (component IN ('formatif','sumatif','sas_sat')); END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_gb_columns_source_type') THEN ALTER TABLE gradebook_columns ADD CONSTRAINT chk_gb_columns_source_type CHECK (source_type IN ('manual','lms_assignment','cbt_exam')); END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_gb_columns_max_score') THEN ALTER TABLE gradebook_columns ADD CONSTRAINT chk_gb_columns_max_score CHECK (max_score > 0); END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_gb_columns_weight') THEN ALTER TABLE gradebook_columns ADD CONSTRAINT chk_gb_columns_weight CHECK (column_weight > 0); END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_gb_scores_raw') THEN ALTER TABLE gradebook_scores ADD CONSTRAINT chk_gb_scores_raw CHECK (raw_score IS NULL OR raw_score >= 0); END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_gb_scores_normalized') THEN ALTER TABLE gradebook_scores ADD CONSTRAINT chk_gb_scores_normalized CHECK (normalized_score IS NULL OR (normalized_score >= 0 AND normalized_score <= 100)); END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_sfg_semester') THEN ALTER TABLE subject_final_grades ADD CONSTRAINT chk_sfg_semester CHECK (semester IN (1, 2)); END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_sfg_final_score') THEN ALTER TABLE subject_final_grades ADD CONSTRAINT chk_sfg_final_score CHECK (final_score IS NULL OR (final_score >= 0 AND final_score <= 100)); END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_sfg_final_score_rounded') THEN ALTER TABLE subject_final_grades ADD CONSTRAINT chk_sfg_final_score_rounded CHECK (final_score_rounded IS NULL OR (final_score_rounded >= 0 AND final_score_rounded <= 100)); END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_cbt_questions_type') THEN ALTER TABLE cbt_questions ADD CONSTRAINT chk_cbt_questions_type CHECK (question_type IN ('mcq_single','mcq_multi','true_false','short_answer','essay')); END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_cbt_questions_difficulty') THEN ALTER TABLE cbt_questions ADD CONSTRAINT chk_cbt_questions_difficulty CHECK (difficulty IN ('easy','medium','hard')); END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_cbt_questions_default_points') THEN ALTER TABLE cbt_questions ADD CONSTRAINT chk_cbt_questions_default_points CHECK (default_points > 0); END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_cbt_exams_category') THEN ALTER TABLE cbt_exams ADD CONSTRAINT chk_cbt_exams_category CHECK (assessment_category IN ('formatif','sumatif','sas_sat')); END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_cbt_exams_duration') THEN ALTER TABLE cbt_exams ADD CONSTRAINT chk_cbt_exams_duration CHECK (duration_minutes >= 1 AND duration_minutes <= 360); END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_cbt_exams_time_range') THEN ALTER TABLE cbt_exams ADD CONSTRAINT chk_cbt_exams_time_range CHECK (closes_at > opens_at); END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_cbt_exams_grace') THEN ALTER TABLE cbt_exams ADD CONSTRAINT chk_cbt_exams_grace CHECK (grace_seconds >= 0 AND grace_seconds <= 120); END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_cbt_exams_max_attempts') THEN ALTER TABLE cbt_exams ADD CONSTRAINT chk_cbt_exams_max_attempts CHECK (max_attempts >= 1 AND max_attempts <= 5); END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_cbt_exams_show_result_mode') THEN ALTER TABLE cbt_exams ADD CONSTRAINT chk_cbt_exams_show_result_mode CHECK (show_result_mode IN ('never','after_submit','after_close')); END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_cbt_exams_status') THEN ALTER TABLE cbt_exams ADD CONSTRAINT chk_cbt_exams_status CHECK (status IN ('draft','published','closed')); END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_cbt_exam_questions_points') THEN ALTER TABLE cbt_exam_questions ADD CONSTRAINT chk_cbt_exam_questions_points CHECK (points > 0); END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_cbt_attempts_attempt_no') THEN ALTER TABLE cbt_attempts ADD CONSTRAINT chk_cbt_attempts_attempt_no CHECK (attempt_no >= 1); END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_cbt_attempts_status') THEN ALTER TABLE cbt_attempts ADD CONSTRAINT chk_cbt_attempts_status CHECK (status IN ('in_progress','submitted','auto_submitted','graded')); END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_cbt_attempts_final_score') THEN ALTER TABLE cbt_attempts ADD CONSTRAINT chk_cbt_attempts_final_score CHECK (final_score IS NULL OR (final_score >= 0 AND final_score <= 100)); END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_cbt_attempt_answers_client_seq') THEN ALTER TABLE cbt_attempt_answers ADD CONSTRAINT chk_cbt_attempt_answers_client_seq CHECK (client_seq >= 0); END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_cbt_attempt_answers_points') THEN ALTER TABLE cbt_attempt_answers ADD CONSTRAINT chk_cbt_attempt_answers_points CHECK (points_awarded IS NULL OR points_awarded >= 0); END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF to_regclass('media_objects') IS NOT NULL THEN ALTER TABLE media_objects DROP CONSTRAINT IF EXISTS chk_media_objects_scope; ALTER TABLE media_objects ADD CONSTRAINT chk_media_objects_scope CHECK (scope IN ('school_logo','school_stamp','headmaster_sign','cover_docx','student_photo','user_avatar','evidence','lms_material','assignment_submission','cbt_question_media','report_export','leger_export')); END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_sas_session_type') THEN ALTER TABLE student_access_sessions ADD CONSTRAINT chk_sas_session_type CHECK (session_type IN ('lms_class','lms_assignment','cbt_exam')); END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_sas_status') THEN ALTER TABLE student_access_sessions ADD CONSTRAINT chk_sas_status CHECK (status IN ('active','closed','revoked')); END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_sas_time_range') THEN ALTER TABLE student_access_sessions ADD CONSTRAINT chk_sas_time_range CHECK (expires_at > starts_at); END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_lms_materials_content_type') THEN ALTER TABLE lms_materials ADD CONSTRAINT chk_lms_materials_content_type CHECK (content_type IN ('rich_text','file','link','video_embed')); END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_lms_materials_status') THEN ALTER TABLE lms_materials ADD CONSTRAINT chk_lms_materials_status CHECK (status IN ('draft','scheduled','published','archived')); END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_lms_materials_scheduled_publish_at') THEN ALTER TABLE lms_materials ADD CONSTRAINT chk_lms_materials_scheduled_publish_at CHECK (status <> 'scheduled' OR publish_at IS NOT NULL); END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_lms_material_progress_status') THEN ALTER TABLE lms_material_progress ADD CONSTRAINT chk_lms_material_progress_status CHECK (status IN ('viewed','completed')); END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_lms_assignments_max_score') THEN ALTER TABLE lms_assignments ADD CONSTRAINT chk_lms_assignments_max_score CHECK (max_score > 0); END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_lms_assignments_status') THEN ALTER TABLE lms_assignments ADD CONSTRAINT chk_lms_assignments_status CHECK (status IN ('draft','published','closed')); END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_lms_submissions_status') THEN ALTER TABLE lms_assignment_submissions ADD CONSTRAINT chk_lms_submissions_status CHECK (status IN ('draft','submitted','late','graded','revision_requested')); END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_lms_submissions_score_non_neg') THEN ALTER TABLE lms_assignment_submissions ADD CONSTRAINT chk_lms_submissions_score_non_neg CHECK (score IS NULL OR score >= 0); END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_lms_att_sessions_scope') THEN ALTER TABLE lms_attendance_sessions ADD CONSTRAINT chk_lms_att_sessions_scope CHECK (scope IN ('homeroom_daily','subject_session')); END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_lms_att_sessions_scope_ta') THEN ALTER TABLE lms_attendance_sessions ADD CONSTRAINT chk_lms_att_sessions_scope_ta CHECK ((scope = 'homeroom_daily' AND teaching_assignment_id IS NULL) OR (scope = 'subject_session' AND teaching_assignment_id IS NOT NULL)); END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_lms_att_sessions_meeting_no') THEN ALTER TABLE lms_attendance_sessions ADD CONSTRAINT chk_lms_att_sessions_meeting_no CHECK (meeting_no >= 1); END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_lms_att_records_status') THEN ALTER TABLE lms_attendance_records ADD CONSTRAINT chk_lms_att_records_status CHECK (status IN ('hadir','sakit','izin','alfa')); END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_schools_jenjang') THEN ALTER TABLE schools ADD CONSTRAINT chk_schools_jenjang CHECK (jenjang IS NULL OR jenjang IN ('SD','SMP','SMA')); END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_classes_grade_level') THEN ALTER TABLE classes ADD CONSTRAINT chk_classes_grade_level CHECK (grade_level IS NULL OR (grade_level >= 1 AND grade_level <= 12)); END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_classes_fase') THEN ALTER TABLE classes ADD CONSTRAINT chk_classes_fase CHECK (fase IS NULL OR fase IN ('A','B','C','D','E','F')); END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_books_subject_group') THEN ALTER TABLE books ADD CONSTRAINT chk_books_subject_group CHECK (subject_group IN ('wajib','pilihan','muatan_lokal','kokurikuler','ekstrakurikuler','legacy')); END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_parent_student_links_relationship') THEN ALTER TABLE parent_student_links ADD CONSTRAINT chk_parent_student_links_relationship CHECK (relationship IN ('ayah','ibu','wali')); END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_class_schedules_day_of_week') THEN ALTER TABLE class_schedules ADD CONSTRAINT chk_class_schedules_day_of_week CHECK (day_of_week >= 1 AND day_of_week <= 7); END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_class_schedules_time_range') THEN ALTER TABLE class_schedules ADD CONSTRAINT chk_class_schedules_time_range CHECK (end_time > start_time); END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_media_objects_size_positive') THEN ALTER TABLE media_objects ADD CONSTRAINT chk_media_objects_size_positive CHECK (size_bytes > 0); END IF; END $$;`)
	database.Exec(`UPDATE users u SET role = CASE WHEN EXISTS (SELECT 1 FROM classes c WHERE c.homeroom_teacher_id = u.id AND c.deleted_at IS NULL) THEN 'wali_kelas' ELSE 'guru_mapel' END WHERE u.role = 'guru';`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_users_role_7') THEN ALTER TABLE users ADD CONSTRAINT chk_users_role_7 CHECK (role IN ('super_admin','admin','kepsek','wali_kelas','guru_mapel','siswa','orang_tua')); END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_refresh_tokens_user') THEN ALTER TABLE refresh_tokens ADD CONSTRAINT fk_refresh_tokens_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE; END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_refresh_tokens_school') THEN ALTER TABLE refresh_tokens ADD CONSTRAINT fk_refresh_tokens_school FOREIGN KEY (school_id) REFERENCES schools(id) ON DELETE CASCADE; END IF; END $$;`)
	database.Exec(`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_schools_principal_user') THEN ALTER TABLE schools ADD CONSTRAINT fk_schools_principal_user FOREIGN KEY (principal_user_id) REFERENCES users(id) ON DELETE SET NULL; END IF; END $$;`)
	database.Exec(`CREATE INDEX IF NOT EXISTS idx_schools_principal_user_id ON schools(principal_user_id);`)
	database.Exec(`
		UPDATE schools s
		SET principal_user_id = (
			SELECT u.id
			FROM users u
			WHERE u.school_id = s.id
				AND u.deleted_at IS NULL
				AND u.role IN ('kepsek', 'wali_kelas', 'guru_mapel', 'admin', 'guru')
				AND LOWER(TRIM(u.nama_lengkap)) = LOWER(TRIM(s.principal_name))
			ORDER BY u.created_at ASC
			LIMIT 1
		)
		WHERE s.deleted_at IS NULL
			AND s.principal_user_id IS NULL
			AND TRIM(COALESCE(s.principal_name, '')) <> ''
			AND EXISTS (
				SELECT 1
				FROM users u
				WHERE u.school_id = s.id
					AND u.deleted_at IS NULL
					AND u.role IN ('kepsek', 'wali_kelas', 'guru_mapel', 'admin', 'guru')
					AND LOWER(TRIM(u.nama_lengkap)) = LOWER(TRIM(s.principal_name))
			);
	`)
	EnsureSoftDeletePartialIndexes(database)
	EnsurePerformanceIndexes(database)

	// Drop legacy single-column unique indexes on school_id (bug fix):
	// the buggy indexes enforced uniqueness of school_id alone, preventing
	// multiple master-data rows per school. Keep only the (school_id, code) pairs.
	database.Exec("DROP INDEX IF EXISTS uq_report_categories_school_id;")
	database.Exec("DROP INDEX IF EXISTS uq_structure_types_school_id;")

	// Backfill schools columns from legacy school_profiles table when available.
	// Safe no-op if school_profiles table does not exist.
	database.Exec(`
		DO $$
		BEGIN
			IF EXISTS (
				SELECT 1 FROM information_schema.tables
				WHERE table_schema = 'public' AND table_name = 'school_profiles'
			) THEN
				UPDATE schools s
				SET
					name = COALESCE(NULLIF(sp.school_name, ''), s.name),
					address = COALESCE(NULLIF(sp.address, ''), s.address),
					npsn = COALESCE(NULLIF(sp.npsn, ''), s.npsn),
					principal_name = COALESCE(NULLIF(sp.principal_name, ''), s.principal_name),
					principal_nip = COALESCE(NULLIF(sp.principal_nip, ''), s.principal_nip),
					headmaster_sign = COALESCE(NULLIF(sp.headmaster_sign, ''), s.headmaster_sign),
					school_stamp = COALESCE(NULLIF(sp.school_stamp, ''), s.school_stamp)
				FROM school_profiles sp
				WHERE sp.school_id = s.id;
			END IF;
		END $$;
	`)

	// Backfill initial active enrollment from legacy students.class_id when missing.
	database.Exec(`
		INSERT INTO student_enrollments (id, school_id, student_id, class_id, academic_year, semester, is_active, start_date, created_at, updated_at)
		SELECT gen_random_uuid(), s.school_id, s.id, s.class_id, to_char(current_date, 'YYYY') || '/' || to_char(current_date + interval '1 year', 'YYYY'),
			1, true, NOW(), NOW(), NOW()
		FROM students s
		JOIN classes c ON c.id = s.class_id AND c.deleted_at IS NULL
		WHERE s.deleted_at IS NULL
		AND s.class_id IS NOT NULL
		AND NOT EXISTS (
			SELECT 1 FROM student_enrollments se
			WHERE se.student_id = s.id AND se.is_active = true AND se.deleted_at IS NULL
		);
	`)

	return database
}
