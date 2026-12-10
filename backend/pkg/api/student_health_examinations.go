package api

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"golang-rest-api-template/pkg/auth"
	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/models"
)

type studentHealthRepository struct{ DB database.Database }

func NewStudentHealthRepository(db database.Database) *studentHealthRepository {
	return &studentHealthRepository{DB: db}
}

func (r *studentHealthRepository) List(c *gin.Context) {
	actor, ok := resolveActor(r.DB, c)
	if !ok {
		return
	}
	schoolID := actor.SchoolID
	query := r.DB.Model(&models.StudentHealthExamination{})
	if schoolID != nil {
		query = query.Where("school_id = ?", *schoolID)
	}

	studentID := strings.TrimSpace(c.Query("student_id"))
	classID := strings.TrimSpace(c.Query("class_id"))
	allInSchool := auth.IsSchoolOversightRole(actor.Role)
	var scopedStudentIDs []string
	if !allInSchool {
		var err error
		allInSchool, scopedStudentIDs, err = ScopedStudentIDs(r.DB, actor)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to resolve student scope"})
			return
		}
		if !allInSchool {
			if studentID != "" && !containsString(scopedStudentIDs, studentID) {
				c.JSON(http.StatusNotFound, gin.H{"error": "student not found"})
				return
			}
			if classID != "" {
				allowed, cErr := CanAccessClass(r.DB, actor, classID)
				if cErr != nil {
					c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to verify class access"})
					return
				}
				if !allowed {
					c.JSON(http.StatusNotFound, gin.H{"error": "class not found"})
					return
				}
			}
			if len(scopedStudentIDs) == 0 {
				c.JSON(http.StatusOK, gin.H{"data": []models.StudentHealthExamination{}})
				return
			}
			query = query.Where("student_id IN ?", scopedStudentIDs)
		}
	}

	filters := map[string]string{"student_id": "student_id", "academic_year": "academic_year", "semester": "semester", "period": "period"}
	for param, column := range filters {
		if value := strings.TrimSpace(c.Query(param)); value != "" {
			query = query.Where(column+" = ?", value)
		}
	}
	if classID != "" {
		var enrollments []models.StudentEnrollment
		enrollmentQuery := r.DB.Where("class_id = ?", classID)
		if schoolID != nil {
			enrollmentQuery = enrollmentQuery.Where("school_id = ?", *schoolID)
		}
		enrollmentQuery.Find(&enrollments)
		ids := make([]string, 0, len(enrollments))
		for _, enrollment := range enrollments {
			ids = append(ids, enrollment.StudentID)
		}
		if !allInSchool {
			ids = intersectStrings(ids, scopedStudentIDs)
		}
		if len(ids) == 0 {
			c.JSON(http.StatusOK, gin.H{"data": []models.StudentHealthExamination{}})
			return
		}
		query = query.Where("student_id IN ?", ids)
	}
	var items []models.StudentHealthExamination
	if err := query.Order("period asc, student_id asc").Find(&items).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch health examinations"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": items})
}

func healthUpdates(input models.UpsertStudentHealthExamination, enrollmentID string) map[string]interface{} {
	return map[string]interface{}{"enrollment_id": enrollmentID, "examination_date": input.ExaminationDate, "nutrition_status": input.NutritionStatus, "hair_head": input.HairHead, "vision_eyes": input.VisionEyes, "hearing_ears": input.HearingEars, "nose": input.Nose, "mouth_teeth": input.MouthTeeth, "skin": input.Skin, "nails": input.Nails, "body_hygiene": input.BodyHygiene, "clothing_hygiene": input.ClothingHygiene, "weight_kg": input.WeightKg, "height_cm": input.HeightCm, "head_circumference": input.HeadCircumference, "notes": input.Notes}
}

func (r *studentHealthRepository) upsert(schoolID *string, input models.UpsertStudentHealthExamination) (models.StudentHealthExamination, error) {
	var student models.Student
	if err := r.DB.Where("id = ? AND school_id = ?", input.StudentID, *schoolID).First(&student).Error(); err != nil {
		return models.StudentHealthExamination{}, err
	}
	enrollment, err := resolveEnrollmentForTerm(r.DB, schoolID, input.EnrollmentID, input.StudentID, input.AcademicYear, input.Semester)
	if err != nil {
		return models.StudentHealthExamination{}, err
	}
	var item models.StudentHealthExamination
	findErr := r.DB.Where("school_id = ? AND student_id = ? AND academic_year = ? AND semester = ? AND period = ?", *schoolID, input.StudentID, input.AcademicYear, input.Semester, input.Period).First(&item).Error()
	if findErr == nil {
		if err := r.DB.Model(&item).Updates(healthUpdates(input, enrollment.ID)).Error; err != nil {
			return item, err
		}
		return item, nil
	}
	item = models.StudentHealthExamination{SchoolID: schoolID, EnrollmentID: &enrollment.ID, StudentID: input.StudentID, Semester: input.Semester, AcademicYear: input.AcademicYear, Period: input.Period, ExaminationDate: input.ExaminationDate, NutritionStatus: input.NutritionStatus, HairHead: input.HairHead, VisionEyes: input.VisionEyes, HearingEars: input.HearingEars, Nose: input.Nose, MouthTeeth: input.MouthTeeth, Skin: input.Skin, Nails: input.Nails, BodyHygiene: input.BodyHygiene, ClothingHygiene: input.ClothingHygiene, WeightKg: input.WeightKg, HeightCm: input.HeightCm, HeadCircumference: input.HeadCircumference, Notes: input.Notes}
	if err := r.DB.Create(&item).Error; err != nil {
		return item, err
	}
	return item, nil
}

func (r *studentHealthRepository) Upsert(c *gin.Context) {
	var input models.UpsertStudentHealthExamination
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
	item, err := r.upsert(schoolID, input)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": item})
}

func (r *studentHealthRepository) BulkUpsert(c *gin.Context) {
	var input models.BulkUpsertStudentHealth
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	schoolID, _, ok := resolveWriteSchoolID(c, input.SchoolID)
	if !ok {
		return
	}
	if actor, actorOK := resolveActor(r.DB, c); actorOK && !auth.IsAdminLike(actor.Role) {
		for _, item := range input.Items {
			classID := resolveStudentActiveClassID(r.DB, schoolID, item.StudentID, item.EnrollmentID, item.AcademicYear, item.Semester)
			if !requireHomeroomStudentWrite(r.DB, c, item.StudentID, classID) {
				return
			}
		}
	}
	updated := 0
	for _, item := range input.Items {
		if err := ensureGradeEditable(r.DB, schoolID, item.StudentID, item.AcademicYear, item.Semester); err != nil {
			c.JSON(http.StatusLocked, gin.H{"error": err.Error(), "updated": updated})
			return
		}
		if _, err := r.upsert(schoolID, item); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error(), "updated": updated})
			return
		}
		updated++
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"updated_count": updated}})
}

func (r *studentHealthRepository) Delete(c *gin.Context) {
	schoolID, _, ok := requireTenant(c)
	if !ok {
		return
	}
	var item models.StudentHealthExamination
	if err := whereByIDOrUUID(r.DB, c.Param("id"), schoolID).First(&item).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "health examination not found"})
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
	err := r.DB.Transaction(func(tx database.Database) error {
		res := tx.Delete(&item)
		if res != nil && res.Error != nil {
			return res.Error
		}
		return writeAuditLogChecked(tx, c, models.AuditLog{
			SchoolID:     schoolID,
			Action:       "student_health_deleted",
			EntityType:   "student_health_examination",
			EntityID:     item.ID,
			StudentID:    studentIDPtr(item.StudentID),
			Semester:     item.Semester,
			AcademicYear: item.AcademicYear,
			BeforeJSON:   auditJSON(map[string]any{"id": item.ID, "period": item.Period}),
		})
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete health examination"})
		return
	}
	c.Status(http.StatusNoContent)
}
