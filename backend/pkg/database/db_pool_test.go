package database

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

type noopConnector struct{}

func (noopConnector) Connect(context.Context) (driver.Conn, error) { return noopConn{}, nil }
func (noopConnector) Driver() driver.Driver                        { return noopDriver{} }

type noopDriver struct{}

func (noopDriver) Open(string) (driver.Conn, error) { return noopConn{}, nil }

type noopConn struct{}

func (noopConn) Prepare(string) (driver.Stmt, error) { return nil, nil }
func (noopConn) Close() error                        { return nil }
func (noopConn) Begin() (driver.Tx, error)           { return nil, nil }

func TestConfigureConnectionPoolSetsLimits(t *testing.T) {
	sqlDB := sql.OpenDB(noopConnector{})
	defer sqlDB.Close()

	ConfigureConnectionPool(sqlDB)

	assert.Equal(t, 25, DBMaxOpenConns)
	assert.Equal(t, 10, DBMaxIdleConns)
	assert.Equal(t, 25, sqlDB.Stats().MaxOpenConnections)
}

func TestPerformanceIndexStatementsCoverAllRequiredIndexes(t *testing.T) {
	stmts := PerformanceIndexStatements()
	if !assert.GreaterOrEqual(t, len(stmts), 6) {
		t.FailNow()
	}

	joined := strings.Join(stmts, "\n")
	assert.Contains(t, joined, "CREATE INDEX IF NOT EXISTS idx_grades_completeness_scope ON grades (school_id, academic_year, semester, student_id, book_id)")
	assert.Contains(t, joined, "CREATE INDEX IF NOT EXISTS idx_grades_student_book_term ON grades (student_id, book_id, academic_year, semester)")
	assert.Contains(t, joined, "CREATE INDEX IF NOT EXISTS idx_student_evidences_school_term_student ON student_evidences (school_id, academic_year, semester, student_id)")
	assert.Contains(t, joined, "CREATE INDEX IF NOT EXISTS idx_dev_narratives_school_term_student ON development_narratives (school_id, academic_year, semester, student_id)")
	assert.Contains(t, joined, "CREATE INDEX IF NOT EXISTS idx_classes_school_homeroom ON classes (school_id, homeroom_teacher_id)")
	assert.Contains(t, joined, "CREATE INDEX IF NOT EXISTS idx_enrollments_school_term_active_class ON student_enrollments (school_id, academic_year, semester, is_active, class_id)")
	assert.Contains(t, joined, "CREATE INDEX IF NOT EXISTS idx_classes_school_ay_grade ON classes (school_id, academic_year_id, grade_level)")
	assert.Contains(t, joined, "CREATE INDEX IF NOT EXISTS idx_books_school_group_phase ON books (school_id, subject_group, phase)")
	assert.Contains(t, joined, "CREATE INDEX IF NOT EXISTS idx_teaching_assignments_teacher ON teaching_assignments (school_id, teacher_id, is_active)")
	assert.Contains(t, joined, "CREATE INDEX IF NOT EXISTS idx_class_schedules_class_day ON class_schedules (school_id, academic_year_id, semester_id, class_id, day_of_week)")
	assert.Contains(t, joined, "CREATE INDEX IF NOT EXISTS idx_media_objects_school_owner ON media_objects (school_id, owner_entity_type, owner_entity_id)")
	assert.Contains(t, joined, "CREATE INDEX IF NOT EXISTS idx_notifications_recipient_feed ON notifications (school_id, recipient_user_id, is_read, created_at DESC)")
	assert.Contains(t, joined, "CREATE INDEX IF NOT EXISTS idx_notifications_created_at ON notifications (created_at)")
	assert.Contains(t, joined, "CREATE INDEX IF NOT EXISTS idx_user_device_tokens_school_user ON user_device_tokens (school_id, user_id) WHERE revoked_at IS NULL")
}

func TestWithContextPropagatesRequestContext(t *testing.T) {
	sqlDB := sql.OpenDB(noopConnector{})
	defer sqlDB.Close()

	gdb, err := gorm.Open(postgres.New(postgres.Config{
		Conn:                 sqlDB,
		PreferSimpleProtocol: true,
	}), &gorm.Config{
		DryRun:               true,
		DisableAutomaticPing: true,
	})
	if !assert.NoError(t, err) {
		t.FailNow()
	}

	wrapped := &GormDatabase{DB: gdb}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	scoped := WithContext(wrapped, ctx)
	scopedGorm, ok := scoped.(*GormDatabase)
	if !assert.True(t, ok) {
		t.FailNow()
	}
	assert.Equal(t, ctx, scopedGorm.DB.Statement.Context)
}
