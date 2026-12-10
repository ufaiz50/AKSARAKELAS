package api

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"golang-rest-api-template/pkg/auth"
	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type enrollmentRepository struct {
	DB  database.Database
	Ctx *context.Context
}

func NewEnrollmentRepository(db database.Database, ctx *context.Context) *enrollmentRepository {
	return &enrollmentRepository{DB: db, Ctx: ctx}
}

func (r *enrollmentRepository) FindEnrollments(c *gin.Context) {
	actor, ok := resolveActor(r.DB, c)
	if !ok {
		return
	}
	schoolID := actor.SchoolID
	offset, limit, ok := parsePagination(c)
	if !ok {
		return
	}

	query := r.DB.Model(&models.StudentEnrollment{}).
		Joins("JOIN students ON students.id = student_enrollments.student_id AND students.deleted_at IS NULL")
	if schoolID != nil {
		query = query.Where("student_enrollments.school_id = ?", *schoolID)
	}

	var scopedStudentIDs []string
	allInSchool := auth.IsSchoolOversightRole(actor.Role)
	if !allInSchool {
		var err error
		allInSchool, scopedStudentIDs, err = ScopedStudentIDs(r.DB, actor)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to resolve student scope"})
			return
		}
	}

	if uuid := c.Query("uuid"); uuid != "" {
		query = query.Where("student_enrollments.uuid = ?", uuid)
	}
	if studentID := strings.TrimSpace(c.Query("student_id")); studentID != "" {
		resolvedStudentID, err := resolveStudentID(r.DB, schoolID, studentID)
		if err != nil {
			if !allInSchool {
				c.JSON(http.StatusNotFound, gin.H{"error": "student not found"})
				return
			}
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		if !allInSchool && !containsString(scopedStudentIDs, resolvedStudentID) {
			c.JSON(http.StatusNotFound, gin.H{"error": "student not found"})
			return
		}
		query = query.Where("student_enrollments.student_id = ?", resolvedStudentID)
	}
	if classID := strings.TrimSpace(c.Query("class_id")); classID != "" {
		resolvedClassID, err := resolveClassID(r.DB, schoolID, classID)
		targetClassID := classID
		if err == nil {
			targetClassID = resolvedClassID
		}
		if !allInSchool {
			allowed, cErr := CanAccessClass(r.DB, actor, targetClassID)
			if cErr != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to verify class access"})
				return
			}
			if !allowed {
				c.JSON(http.StatusNotFound, gin.H{"error": "class not found"})
				return
			}
		}
		query = query.Where("student_enrollments.class_id = ?", targetClassID)
	}
	if !allInSchool {
		if len(scopedStudentIDs) == 0 {
			c.JSON(http.StatusOK, gin.H{"data": []models.StudentEnrollment{}, "meta": gin.H{"offset": offset, "limit": limit, "total": int64(0), "count": 0}})
			return
		}
		query = query.Where("student_enrollments.student_id IN ?", scopedStudentIDs)
	}
	if academicYear := c.Query("academic_year"); academicYear != "" {
		query = query.Where("student_enrollments.academic_year = ?", academicYear)
	}
	if semester := c.Query("semester"); semester != "" {
		query = query.Where("student_enrollments.semester = ?", semester)
	}
	if active := c.Query("is_active"); active != "" {
		query = query.Where("student_enrollments.is_active = ?", active == "true")
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to count enrollments"})
		return
	}

	var rows []models.StudentEnrollment
	if err := query.Select("student_enrollments.*").
		Offset(offset).Limit(limit).Order("students.nama asc").Find(&rows).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch enrollments"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": rows, "meta": gin.H{"offset": offset, "limit": limit, "total": total, "count": len(rows)}})
}

func (r *enrollmentRepository) CreateEnrollment(c *gin.Context) {
	var input models.CreateEnrollment
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	schoolID, _, ok := resolveWriteSchoolID(c, input.SchoolID)
	if !ok {
		return
	}

	var student models.Student
	if err := r.DB.Where("id = ? AND school_id = ?", input.StudentID, *schoolID).First(&student).Error(); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "student not found"})
		return
	}
	var class models.Class
	if err := r.DB.Where("id = ? AND school_id = ?", input.ClassID, *schoolID).First(&class).Error(); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "class not found"})
		return
	}

	now := time.Now()
	r.DB.Model(&models.StudentEnrollment{}).
		Where("student_id = ? AND school_id = ? AND is_active = ?", input.StudentID, *schoolID, true).
		Updates(map[string]interface{}{"is_active": false, "end_date": now})

	var existing models.StudentEnrollment
	errExisting := r.DB.Where("student_id = ? AND school_id = ? AND academic_year = ? AND semester = ?", input.StudentID, *schoolID, input.AcademicYear, input.Semester).First(&existing).Error()
	fmt.Printf("DEBUG CREATE_ENROLLMENT: errExisting=%v. student=%s, school=%s, year=%s, sem=%d\n", errExisting, input.StudentID, *schoolID, input.AcademicYear, input.Semester)

	if errExisting == nil {
		r.DB.Model(&existing).Updates(map[string]interface{}{
			"is_active": true,
			"class_id":  input.ClassID,
		})
		r.DB.Model(&student).Updates(models.Student{ClassID: &input.ClassID})
		c.JSON(http.StatusCreated, gin.H{"data": existing})
		return
	} else if errExisting != gorm.ErrRecordNotFound {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "first query failed: " + fmt.Sprintf("%v", errExisting)})
		return
	}

	startDate := now
	if input.StartDate != nil {
		startDate = *input.StartDate
	}

	enrollment := models.StudentEnrollment{
		SchoolID:     schoolID,
		StudentID:    input.StudentID,
		ClassID:      input.ClassID,
		AcademicYear: input.AcademicYear,
		Semester:     input.Semester,
		IsActive:     true,
		StartDate:    startDate,
	}
	if err := r.DB.Create(&enrollment).Error; err != nil {
		fmt.Printf("DEBUG CREATE_ENROLLMENT FAILED: %v\n", err)
		c.JSON(http.StatusBadRequest, gin.H{"error": "failed to create enrollment: " + err.Error() + " (not found err: " + fmt.Sprintf("%v", errExisting) + ")"})
		return
	}

	r.DB.Model(&student).Updates(models.Student{ClassID: &input.ClassID})
	c.JSON(http.StatusCreated, gin.H{"data": enrollment})
}

func (r *enrollmentRepository) CloseEnrollment(c *gin.Context) {
	schoolID, _, ok := requireTenant(c)
	if !ok {
		return
	}

	var enrollment models.StudentEnrollment
	resolvedEnrollmentID, err := resolveEnrollmentID(r.DB, schoolID, c.Param("id"))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	enrollmentQuery := r.DB.Where("id = ?", resolvedEnrollmentID)
	if schoolID != nil {
		enrollmentQuery = enrollmentQuery.Where("school_id = ?", *schoolID)
	}
	if err := enrollmentQuery.First(&enrollment).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "enrollment not found"})
		return
	}

	now := time.Now()
	if err := r.DB.Model(&enrollment).Updates(map[string]interface{}{"is_active": false, "end_date": now}).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to close enrollment"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": enrollment})
}
