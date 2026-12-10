package api

import (
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/models"
	"gorm.io/gorm"
)

// requestDB binds the HTTP request context to the database handle so canceled
// client requests abort in-flight PostgreSQL queries immediately.
func requestDB(db database.Database, c *gin.Context) database.Database {
	if db == nil || c == nil || c.Request == nil {
		return db
	}
	return database.WithContext(db, c.Request.Context())
}

// selectSchoolSummary omits large base64 columns (logo, headmaster_sign,
// school_stamp, cover_html) when preloading School on list/detail endpoints.
func selectSchoolSummary(db *gorm.DB) *gorm.DB {
	return db.Select("id, name, code")
}

// selectStudentSummary omits large base64 student photos when preloading
// Student on secondary lists such as parent reflections.
func selectStudentSummary(db *gorm.DB) *gorm.DB {
	return db.Select("id, nama, nisn, class_id, school_id")
}

// resolveClassStudentIDs verifies classID belongs to schoolID (tenant isolation)
// and resolves the class's student IDs from active student_enrollments (scoped
// by academicYear/semester when provided), falling back to students.class_id
// when no matching enrollments exist.
// Returns classAllowed=false when the class does not exist or belongs to another
// school so callers can safely return an empty list with zero cross-tenant leak.
func resolveClassStudentIDs(db database.Database, schoolID *string, rawClassID, academicYear, semesterStr string) ([]string, bool, error) {
	rawClassID = strings.TrimSpace(rawClassID)
	if rawClassID == "" {
		return nil, false, nil
	}

	var class models.Class
	if err := whereByIDOrUUID(db, rawClassID, schoolID).First(&class).Error(); err != nil {
		return nil, false, nil
	}

	effectiveSchoolID := schoolID
	if effectiveSchoolID == nil {
		effectiveSchoolID = class.SchoolID
	}

	enrollQuery := db.Model(&models.StudentEnrollment{}).
		Joins("JOIN students ON students.id = student_enrollments.student_id AND students.deleted_at IS NULL").
		Where("student_enrollments.class_id = ? AND student_enrollments.is_active = ?", class.ID, true)
	if effectiveSchoolID != nil {
		enrollQuery = enrollQuery.Where("student_enrollments.school_id = ?", *effectiveSchoolID)
	}
	if academicYear = strings.TrimSpace(academicYear); academicYear != "" {
		enrollQuery = enrollQuery.Where("student_enrollments.academic_year = ?", academicYear)
	}
	if semesterStr = strings.TrimSpace(semesterStr); semesterStr != "" {
		sem, err := strconv.Atoi(semesterStr)
		if err != nil {
			return []string{}, true, nil
		}
		enrollQuery = enrollQuery.Where("student_enrollments.semester = ?", sem)
	}

	var studentIDs []string
	if err := enrollQuery.Pluck("DISTINCT student_enrollments.student_id", &studentIDs).Error; err != nil {
		return nil, true, err
	}
	if len(studentIDs) > 0 {
		return studentIDs, true, nil
	}

	studentQuery := db.Model(&models.Student{}).Where("class_id = ?", class.ID)
	if effectiveSchoolID != nil {
		studentQuery = studentQuery.Where("school_id = ?", *effectiveSchoolID)
	}
	if err := studentQuery.Pluck("id", &studentIDs).Error; err != nil {
		return nil, true, err
	}
	return studentIDs, true, nil
}
