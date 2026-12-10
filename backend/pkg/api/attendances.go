package api

import (
	"context"
	"golang-rest-api-template/pkg/auth"
	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/models"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

type attendanceRepository struct {
	DB  database.Database
	Ctx *context.Context
}

func NewAttendanceRepository(db database.Database, ctx *context.Context) *attendanceRepository {
	return &attendanceRepository{DB: db, Ctx: ctx}
}

func (r *attendanceRepository) FindAttendances(c *gin.Context) {
	actor, ok := resolveActor(r.DB, c)
	if !ok {
		return
	}
	schoolID := actor.SchoolID

	offset, limit, ok := parsePagination(c)
	if !ok {
		return
	}

	var attendances []models.Attendance
	query := r.DB.Model(&models.Attendance{})
	if schoolID != nil {
		query = query.Where("school_id = ?", *schoolID)
	}
	studentID := strings.TrimSpace(c.Query("student_id"))
	if !auth.IsSchoolOversightRole(actor.Role) {
		allInSchool, scopedStudentIDs, err := ScopedStudentIDs(r.DB, actor)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to resolve student scope"})
			return
		}
		if !allInSchool {
			if studentID != "" && !containsString(scopedStudentIDs, studentID) {
				c.JSON(http.StatusNotFound, gin.H{"error": "student not found"})
				return
			}
			if len(scopedStudentIDs) == 0 {
				c.JSON(http.StatusOK, gin.H{
					"data": []models.Attendance{},
					"meta": gin.H{"offset": offset, "limit": limit, "total": int64(0), "count": 0},
				})
				return
			}
			query = query.Where("student_id IN ?", scopedStudentIDs)
		}
	}
	if studentID != "" {
		query = query.Where("student_id = ?", studentID)
	}
	if semester := c.Query("semester"); semester != "" {
		query = query.Where("semester = ?", semester)
	}
	if academicYear := c.Query("academic_year"); academicYear != "" {
		query = query.Where("academic_year = ?", academicYear)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to count attendances"})
		return
	}

	query.Offset(offset).Limit(limit).Order("created_at desc").Find(&attendances)
	c.JSON(http.StatusOK, gin.H{
		"data": attendances,
		"meta": gin.H{
			"offset": offset,
			"limit":  limit,
			"total":  total,
			"count":  len(attendances),
		},
	})
}

func (r *attendanceRepository) UpsertAttendance(c *gin.Context) {
	var input models.UpsertAttendance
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

	classID := resolveStudentActiveClassID(r.DB, schoolID, input.StudentID, input.EnrollmentID, input.AcademicYear, input.Semester)
	if !requireHomeroomStudentWrite(r.DB, c, input.StudentID, classID) {
		return
	}

	if err := ensureGradeEditable(r.DB, schoolID, input.StudentID, input.AcademicYear, input.Semester); err != nil {
		c.JSON(http.StatusLocked, gin.H{"error": err.Error()})
		return
	}

	var attendance models.Attendance
	enrollment, err := resolveEnrollmentForTerm(r.DB, schoolID, input.EnrollmentID, input.StudentID, input.AcademicYear, input.Semester)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if strings.TrimSpace(enrollment.ClassID) != "" && strings.TrimSpace(enrollment.ClassID) != classID {
		if !requireHomeroomStudentWrite(r.DB, c, input.StudentID, enrollment.ClassID) {
			return
		}
	}
	if err := r.DB.Where("school_id = ? AND student_id = ? AND semester = ? AND academic_year = ?", *schoolID, input.StudentID, input.Semester, input.AcademicYear).First(&attendance).Error(); err != nil {
		attendance = models.Attendance{
			SchoolID:       schoolID,
			EnrollmentID:   &enrollment.ID,
			StudentID:      input.StudentID,
			Semester:       input.Semester,
			AcademicYear:   input.AcademicYear,
			SickDays:       input.SickDays,
			PermissionDays: input.PermissionDays,
			AbsentDays:     input.AbsentDays,
			PresentDays:    input.PresentDays,
		}
		if err := r.DB.Create(&attendance).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create attendance"})
			return
		}
		c.JSON(http.StatusCreated, gin.H{"data": attendance})
		return
	}

	if err := r.DB.Model(&attendance).Updates(models.Attendance{
		SchoolID:       schoolID,
		EnrollmentID:   &enrollment.ID,
		SickDays:       input.SickDays,
		PermissionDays: input.PermissionDays,
		AbsentDays:     input.AbsentDays,
		PresentDays:    input.PresentDays,
	}).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update attendance"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": attendance})
}
