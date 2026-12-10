package api

import (
	"context"
	"errors"
	"fmt"
	"golang-rest-api-template/pkg/auth"
	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/models"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type classRepository struct {
	DB  database.Database
	Ctx *context.Context
}

func NewClassRepository(db database.Database, ctx *context.Context) *classRepository {
	return &classRepository{DB: db, Ctx: ctx}
}

// FindClasses godoc
// @Summary Get all classes with pagination
// @Description Get a list of all classes with optional pagination
// @Tags classes
// @Security ApiKeyAuth
// @Produce json
// @Param offset query int false "Offset for pagination" default(0)
// @Param limit query int false "Limit for pagination" default(10)
// @Success 200 {array} models.Class "Successfully retrieved list of classes"
// @Router /classes [get]
func (r *classRepository) FindClasses(c *gin.Context) {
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

	allInSchool, scopedClassIDs, err := ScopedClassIDs(ctxDB, actor)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to resolve class scope"})
		return
	}
	if !allInSchool && len(scopedClassIDs) == 0 {
		c.JSON(http.StatusOK, gin.H{
			"data": []models.Class{},
			"meta": gin.H{
				"offset": offset,
				"limit":  limit,
				"total":  int64(0),
				"count":  0,
			},
		})
		return
	}

	query := ctxDB.Model(&models.Class{})
	if schoolID != nil {
		query = query.Where("school_id = ?", *schoolID)
	}
	if !allInSchool {
		query = query.Where("id IN ?", scopedClassIDs)
	}
	if uuid := c.Query("uuid"); uuid != "" {
		query = query.Where("uuid = ?", uuid)
	}
	if ayID := strings.TrimSpace(c.Query("academic_year_id")); ayID != "" {
		query = query.Where("academic_year_id = ?", ayID)
	}
	if fase := strings.TrimSpace(c.Query("fase")); fase != "" {
		query = query.Where("fase = ?", models.NormalizeFase(fase))
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to count classes"})
		return
	}

	var classes []models.Class
	dataQuery := ctxDB.Model(&models.Class{}).Offset(offset).Limit(limit).Order("name asc")
	if schoolID != nil {
		dataQuery = dataQuery.Where("school_id = ?", *schoolID)
	}
	if !allInSchool {
		dataQuery = dataQuery.Where("id IN ?", scopedClassIDs)
	}
	if ayID := strings.TrimSpace(c.Query("academic_year_id")); ayID != "" {
		dataQuery = dataQuery.Where("academic_year_id = ?", ayID)
	}
	if fase := strings.TrimSpace(c.Query("fase")); fase != "" {
		dataQuery = dataQuery.Where("fase = ?", models.NormalizeFase(fase))
	}
	dataQuery.Find(&classes)
	c.JSON(http.StatusOK, gin.H{
		"data": classes,
		"meta": gin.H{
			"offset": offset,
			"limit":  limit,
			"total":  total,
			"count":  len(classes),
		},
	})
}

func resolveClassGradeAndFase(db database.Database, schoolID *string, level string, gradeLevel *int16, fase *string) (string, *int16, *string, int, string) {
	trimmedLevel := strings.TrimSpace(level)
	var normalizedFase *string
	if fase != nil && strings.TrimSpace(*fase) != "" {
		f := models.NormalizeFase(*fase)
		if !models.IsValidFase(f) {
			return "", nil, nil, http.StatusUnprocessableEntity, "invalid fase: must be one of A, B, C, D, E, F"
		}
		normalizedFase = &f
	}

	if gradeLevel != nil {
		schoolJenjang := lookupSchoolJenjang(db, schoolID)
		derived, err := models.GradeLevelToFase(schoolJenjang, int(*gradeLevel))
		if err != nil {
			return "", nil, nil, http.StatusUnprocessableEntity, err.Error()
		}
		if normalizedFase != nil && *normalizedFase != derived {
			return "", nil, nil, http.StatusUnprocessableEntity, fmt.Sprintf("fase %s does not match grade_level %d (expected %s)", *normalizedFase, *gradeLevel, derived)
		}
		normalizedFase = &derived
		if trimmedLevel == "" {
			trimmedLevel = fmt.Sprintf("Kelas %d", *gradeLevel)
		}
	}

	return trimmedLevel, gradeLevel, normalizedFase, 0, ""
}

func (r *classRepository) CreateClass(c *gin.Context) {
	var input models.CreateClass
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	schoolID, _, ok := resolveWriteSchoolID(c, input.SchoolID)
	if !ok {
		return
	}
	if strings.TrimSpace(input.Level) == "" && input.GradeLevel == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "level or grade_level is required"})
		return
	}
	if input.Capacity != nil && *input.Capacity <= 0 {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "capacity must be greater than 0"})
		return
	}

	resolvedLevel, resolvedGradeLevel, resolvedFase, statusCode, errMsg := resolveClassGradeAndFase(r.DB, schoolID, input.Level, input.GradeLevel, input.Fase)
	if statusCode != 0 {
		c.JSON(statusCode, gin.H{"error": errMsg})
		return
	}

	ayID := normalizeOptionalID(input.AcademicYearID)
	if ayID != nil {
		var ay models.AcademicYear
		if err := r.DB.Where("id = ? AND school_id = ?", *ayID, *schoolID).First(&ay).Error(); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "academic_year_id not found in this school"})
			return
		}
	}

	class := models.Class{
		Name:              strings.TrimSpace(input.Name),
		Level:             resolvedLevel,
		GradeLevel:        resolvedGradeLevel,
		Fase:              resolvedFase,
		Jurusan:           strings.TrimSpace(input.Jurusan),
		AcademicYearID:    ayID,
		Capacity:          input.Capacity,
		HomeroomTeacherID: normalizeOptionalID(input.HomeroomTeacherID),
		SchoolID:          schoolID,
	}
	if class.HomeroomTeacherID != nil {
		var teacher models.User
		if err := r.DB.Where("id = ? AND school_id = ? AND role IN (?)", *class.HomeroomTeacherID, *schoolID, auth.HomeroomEligibleRoles()).First(&teacher).Error(); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "homeroom teacher not found or not a teacher"})
			return
		}
	}
	if err := r.DB.Create(&class).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "failed to create class: " + err.Error()})
		return
	}

	if len(input.StudentIDs) > 0 {
		studentUpdateQ := r.DB.Model(&models.Student{}).Where("id IN ?", input.StudentIDs)
		if schoolID != nil {
			studentUpdateQ = studentUpdateQ.Where("school_id = ?", *schoolID)
		}
		studentUpdateQ.Update("class_id", class.ID)
	}

	c.JSON(http.StatusCreated, gin.H{"data": class})
}

func (r *classRepository) UpdateClass(c *gin.Context) {
	var input models.UpdateClass
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	schoolID, _, ok := resolveWriteSchoolID(c, input.SchoolID)
	if !ok {
		return
	}

	var class models.Class
	if err := whereByIDOrUUID(r.DB, c.Param("id"), schoolID).First(&class).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "class not found"})
		return
	}
	if input.Capacity != nil && *input.Capacity <= 0 {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "capacity must be greater than 0"})
		return
	}

	effectiveGradeLevel := input.GradeLevel
	if effectiveGradeLevel == nil {
		effectiveGradeLevel = class.GradeLevel
	}
	resolvedLevel, resolvedGradeLevel, resolvedFase, statusCode, errMsg := resolveClassGradeAndFase(r.DB, schoolID, input.Level, effectiveGradeLevel, input.Fase)
	if statusCode != 0 {
		c.JSON(statusCode, gin.H{"error": errMsg})
		return
	}

	ayID := normalizeOptionalID(input.AcademicYearID)
	if ayID != nil {
		var ay models.AcademicYear
		if err := r.DB.Where("id = ? AND school_id = ?", *ayID, *schoolID).First(&ay).Error(); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "academic_year_id not found in this school"})
			return
		}
	}

	homeroomID := normalizeOptionalID(input.HomeroomTeacherID)
	if homeroomID != nil {
		var teacher models.User
		if err := r.DB.Where("id = ? AND school_id = ? AND role IN (?)", *homeroomID, *schoolID, auth.HomeroomEligibleRoles()).First(&teacher).Error(); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "homeroom teacher not found or not a teacher"})
			return
		}
	}

	updateModel := models.Class{
		Name:              input.Name,
		Level:             resolvedLevel,
		GradeLevel:        resolvedGradeLevel,
		Fase:              resolvedFase,
		Jurusan:           strings.TrimSpace(input.Jurusan),
		AcademicYearID:    ayID,
		Capacity:          input.Capacity,
		HomeroomTeacherID: homeroomID,
		SchoolID:          schoolID,
	}
	if err := r.DB.Model(&class).Updates(updateModel).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "failed to update class"})
		return
	}

	// Detach previous students physically
	detachQ := r.DB.Model(&models.Student{}).Where("class_id = ?", class.ID)
	if schoolID != nil {
		detachQ = detachQ.Where("school_id = ?", *schoolID)
	}
	if len(input.StudentIDs) > 0 {
		detachQ.Where("id NOT IN ?", input.StudentIDs).Update("class_id", nil)
	} else {
		detachQ.Update("class_id", nil)
	}
	// Attach new students
	if len(input.StudentIDs) > 0 {
		attachQ := r.DB.Model(&models.Student{}).Where("id IN ?", input.StudentIDs)
		if schoolID != nil {
			attachQ = attachQ.Where("school_id = ?", *schoolID)
		}
		attachQ.Update("class_id", class.ID)
	}

	c.JSON(http.StatusOK, gin.H{"data": class})
}

func (r *classRepository) DeleteClass(c *gin.Context) {
	schoolID, _, ok := requireTenant(c)
	if !ok {
		return
	}

	classID := strings.TrimSpace(c.Param("id"))
	if !isValidUUID(classID) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid class id"})
		return
	}

	var class models.Class
	if err := whereByIDOrUUID(r.DB, classID, schoolID).First(&class).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "class not found"})
		return
	}

	effectiveSchoolID := schoolID
	if effectiveSchoolID == nil {
		effectiveSchoolID = class.SchoolID
	}

	var activeEnrollments int64
	enrCheck := r.DB.Model(&models.StudentEnrollment{}).Where("class_id = ? AND is_active = ?", class.ID, true)
	if effectiveSchoolID != nil && strings.TrimSpace(*effectiveSchoolID) != "" {
		enrCheck = enrCheck.Where("school_id = ?", strings.TrimSpace(*effectiveSchoolID))
	}
	if err := enrCheck.Count(&activeEnrollments).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to check class enrollments"})
		return
	}
	if activeEnrollments > 0 {
		c.JSON(http.StatusConflict, gin.H{"error": "Kelas masih memiliki siswa aktif; pindahkan atau keluarkan siswa terlebih dahulu."})
		return
	}

	err := r.DB.Transaction(func(tx database.Database) error {
		var groupIDs []string
		groupListQ := tx.Model(&models.AssessmentGroup{}).Where("class_id = ?", class.ID)
		if effectiveSchoolID != nil && strings.TrimSpace(*effectiveSchoolID) != "" {
			groupListQ = groupListQ.Where("school_id = ?", strings.TrimSpace(*effectiveSchoolID))
		}
		if err := groupListQ.Pluck("id", &groupIDs).Error; err != nil {
			return err
		}
		if len(groupIDs) > 0 {
			if err := tx.Where("assessment_group_id IN ?", groupIDs).Delete(&models.AssessmentGroupSubject{}).Error; err != nil {
				return err
			}
		}

		groupDelQ := tx.Where("class_id = ?", class.ID)
		if effectiveSchoolID != nil && strings.TrimSpace(*effectiveSchoolID) != "" {
			groupDelQ = groupDelQ.Where("school_id = ?", strings.TrimSpace(*effectiveSchoolID))
		}
		if err := groupDelQ.Delete(&models.AssessmentGroup{}).Error; err != nil {
			return err
		}

		studentWhere := "class_id = ?"
		studentArgs := []interface{}{class.ID}
		if effectiveSchoolID != nil && strings.TrimSpace(*effectiveSchoolID) != "" {
			studentWhere = "class_id = ? AND school_id = ?"
			studentArgs = append(studentArgs, strings.TrimSpace(*effectiveSchoolID))
		}
		if res := updateModelWhere(tx, &models.Student{}, studentWhere, studentArgs, map[string]interface{}{"class_id": nil}); res != nil && res.Error != nil {
			return res.Error
		}

		clsDelQ := tx.Where("id = ?", class.ID)
		if effectiveSchoolID != nil && strings.TrimSpace(*effectiveSchoolID) != "" {
			clsDelQ = clsDelQ.Where("school_id = ?", strings.TrimSpace(*effectiveSchoolID))
		}
		res := clsDelQ.Delete(&models.Class{})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}

		return writeAuditLogChecked(tx, c, models.AuditLog{
			SchoolID:   effectiveSchoolID,
			Action:     "class_deleted",
			EntityType: "class",
			EntityID:   class.ID,
			BeforeJSON: auditJSON(map[string]any{
				"id":    class.ID,
				"name":  class.Name,
				"level": class.Level,
			}),
		})
	})
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "class not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete class"})
		return
	}

	c.Status(http.StatusNoContent)
}
