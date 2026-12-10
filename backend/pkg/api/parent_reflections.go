package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"golang-rest-api-template/pkg/auth"
	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/models"
)

type parentReflectionRepository struct{ DB database.Database }

func NewParentReflectionRepository(db database.Database) *parentReflectionRepository {
	return &parentReflectionRepository{DB: db}
}

type parentReflectionHistoryItem struct {
	At         time.Time `json:"at"`
	Action     string    `json:"action"`
	Reflection string    `json:"reflection"`
	Status     string    `json:"status"`
}

func appendParentReflectionHistory(item models.ParentReflection, action, reflection, status string) string {
	history := []parentReflectionHistoryItem{}
	if item.HistoryJSON != "" {
		_ = json.Unmarshal([]byte(item.HistoryJSON), &history)
	}
	history = append(history, parentReflectionHistoryItem{At: time.Now(), Action: action, Reflection: reflection, Status: status})
	data, _ := json.Marshal(history)
	return string(data)
}

func (r *parentReflectionRepository) List(c *gin.Context) {
	ctxDB := requestDB(r.DB, c)
	actor, ok := resolveActor(ctxDB, c)
	if !ok {
		return
	}
	schoolID := actor.SchoolID
	offset, limit, ok := parsePagination(c)
	if !ok {
		return
	}
	query := ctxDB.Model(&models.ParentReflection{})
	if schoolID != nil {
		query = query.Where("school_id = ?", *schoolID)
	}
	studentID := strings.TrimSpace(c.Query("student_id"))
	if !auth.IsSchoolOversightRole(actor.Role) {
		allInSchool, scopedStudentIDs, err := ScopedStudentIDs(ctxDB, actor)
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
				c.JSON(http.StatusOK, gin.H{"data": []models.ParentReflection{}, "meta": gin.H{"offset": offset, "limit": limit, "total": int64(0), "count": 0}})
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
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to count parent reflections"})
		return
	}
	var items []models.ParentReflection
	if err := query.Preload("Student", selectStudentSummary).Offset(offset).Limit(limit).Order("created_at desc").Find(&items).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load parent reflections"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": items, "meta": gin.H{"offset": offset, "limit": limit, "total": total, "count": len(items)}})
}

func (r *parentReflectionRepository) Upsert(c *gin.Context) {
	var input models.UpsertParentReflection
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	schoolID, _, ok := resolveWriteSchoolID(c, input.SchoolID)
	if !ok {
		return
	}
	if actor, actorOK := resolveActor(r.DB, c); actorOK && !auth.IsAdminLike(actor.Role) {
		classID := resolveStudentActiveClassID(r.DB, schoolID, input.StudentID, input.EnrollmentID, input.AcademicYear, input.Semester)
		if !requireHomeroomStudentWrite(r.DB, c, input.StudentID, classID) {
			return
		}
	}
	if err := ensureGradeEditable(r.DB, schoolID, input.StudentID, input.AcademicYear, input.Semester); err != nil {
		c.JSON(http.StatusLocked, gin.H{"error": err.Error()})
		return
	}
	var student models.Student
	if err := r.DB.Where("id = ? AND school_id = ?", input.StudentID, *schoolID).First(&student).Error(); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "student not found"})
		return
	}
	enrollment, err := resolveEnrollmentForTerm(r.DB, schoolID, input.EnrollmentID, input.StudentID, input.AcademicYear, input.Semester)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if actor, actorOK := resolveActor(r.DB, c); actorOK && !auth.IsAdminLike(actor.Role) && strings.TrimSpace(enrollment.ClassID) != "" {
		if !requireHomeroomStudentWrite(r.DB, c, input.StudentID, enrollment.ClassID) {
			return
		}
	}
	var item models.ParentReflection
	if err := r.DB.Where("school_id = ? AND student_id = ? AND semester = ? AND academic_year = ?", *schoolID, input.StudentID, input.Semester, input.AcademicYear).First(&item).Error(); err != nil {
		item = models.ParentReflection{SchoolID: schoolID, EnrollmentID: &enrollment.ID, StudentID: input.StudentID, Semester: input.Semester, AcademicYear: input.AcademicYear, Reflection: input.Reflection, Status: models.ParentReflectionDraft}
		item.HistoryJSON = appendParentReflectionHistory(item, "created", input.Reflection, string(item.Status))
		if err := r.DB.Create(&item).Error; err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "failed to save parent reflection"})
			return
		}
		c.JSON(http.StatusCreated, gin.H{"data": item})
		return
	}
	item.Reflection = input.Reflection
	item.Status = models.ParentReflectionDraft
	item.ConfirmedAt = nil
	item.EnrollmentID = &enrollment.ID
	item.HistoryJSON = appendParentReflectionHistory(item, "updated", input.Reflection, string(item.Status))
	if err := r.DB.Model(&item).Updates(map[string]interface{}{"enrollment_id": item.EnrollmentID, "reflection": item.Reflection, "status": item.Status, "confirmed_at": item.ConfirmedAt, "history_json": item.HistoryJSON}).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "failed to save parent reflection"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": item})
}

func (r *parentReflectionRepository) Confirm(c *gin.Context) {
	schoolID, _, ok := requireTenant(c)
	if !ok {
		return
	}
	var item models.ParentReflection
	query := r.DB.Where("id = ?", c.Param("id"))
	if schoolID != nil {
		query = query.Where("school_id = ?", *schoolID)
	}
	if err := query.First(&item).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "parent reflection not found"})
		return
	}
	if schoolID == nil {
		schoolID = item.SchoolID
	}
	if actor, actorOK := resolveActor(r.DB, c); actorOK && !auth.IsAdminLike(actor.Role) {
		classID := resolveStudentActiveClassID(r.DB, schoolID, item.StudentID, item.EnrollmentID, item.AcademicYear, item.Semester)
		if !requireHomeroomStudentWrite(r.DB, c, item.StudentID, classID) {
			return
		}
	}
	if err := ensureGradeEditable(r.DB, schoolID, item.StudentID, item.AcademicYear, item.Semester); err != nil {
		c.JSON(http.StatusLocked, gin.H{"error": err.Error()})
		return
	}
	now := time.Now()
	item.Status = models.ParentReflectionConfirmed
	item.ConfirmedAt = &now
	item.HistoryJSON = appendParentReflectionHistory(item, "confirmed", item.Reflection, string(item.Status))
	if err := r.DB.Model(&item).Updates(map[string]interface{}{"status": item.Status, "confirmed_at": item.ConfirmedAt, "history_json": item.HistoryJSON}).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "failed to confirm parent reflection"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": item})
}
