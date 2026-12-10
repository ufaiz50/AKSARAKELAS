package api

import (
	"errors"
	"net/http"
	"strings"

	"golang-rest-api-template/pkg/auth"
	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type parentLinkRepository struct {
	DB database.Database
}

func NewParentLinkRepository(db database.Database) *parentLinkRepository {
	return &parentLinkRepository{DB: db}
}

// List returns parent-student links within the tenant school (admin / super_admin).
func (r *parentLinkRepository) List(c *gin.Context) {
	schoolID, _, ok := requireTenant(c)
	if !ok {
		return
	}
	offset, limit, ok := parsePagination(c)
	if !ok {
		return
	}

	ctxDB := requestDB(r.DB, c)
	query := ctxDB.Model(&models.ParentStudentLink{})
	if schoolID != nil {
		query = query.Where("school_id = ?", *schoolID)
	}
	if parentID := strings.TrimSpace(c.Query("parent_user_id")); parentID != "" {
		query = query.Where("parent_user_id = ?", parentID)
	}
	if studentID := strings.TrimSpace(c.Query("student_id")); studentID != "" {
		query = query.Where("student_id = ?", studentID)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to count parent links"})
		return
	}

	var links []models.ParentStudentLink
	if err := query.Preload("ParentUser").Preload("Student").Offset(offset).Limit(limit).Order("created_at desc").Find(&links).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load parent links"})
		return
	}
	for i := range links {
		if links[i].ParentUser != nil {
			links[i].ParentUser.Password = ""
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"data": links,
		"meta": gin.H{
			"offset": offset,
			"limit":  limit,
			"total":  total,
			"count":  len(links),
		},
	})
}

// ListMyChildren returns linked children for an authenticated orang_tua user.
func (r *parentLinkRepository) ListMyChildren(c *gin.Context) {
	ctxDB := requestDB(r.DB, c)
	actor, ok := resolveActor(ctxDB, c)
	if !ok {
		return
	}
	if actor.Role != auth.RoleOrangTua {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden"})
		return
	}
	if strings.TrimSpace(actor.UserID) == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "missing user identity"})
		return
	}

	var links []models.ParentStudentLink
	q := ctxDB.Model(&models.ParentStudentLink{}).
		Preload("Student").
		Preload("Student.Class").
		Where("parent_user_id = ?", actor.UserID)
	if actor.SchoolID != nil && strings.TrimSpace(*actor.SchoolID) != "" {
		q = q.Where("school_id = ?", strings.TrimSpace(*actor.SchoolID))
	}
	if err := q.Order("is_primary desc, created_at asc").Find(&links).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load linked children"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": links})
}

// Create links an orang_tua user to a student within the same school.
func (r *parentLinkRepository) Create(c *gin.Context) {
	var input models.CreateParentStudentLink
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	schoolID, _, ok := resolveWriteSchoolID(c, input.SchoolID)
	if !ok {
		return
	}

	parentUserID := strings.TrimSpace(input.ParentUserID)
	studentID := strings.TrimSpace(input.StudentID)
	relationship := strings.ToLower(strings.TrimSpace(input.Relationship))

	if !isValidUUID(parentUserID) || !isValidUUID(studentID) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid parent_user_id or student_id"})
		return
	}
	if !models.IsValidParentRelationship(relationship) {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "relationship must be one of ayah, ibu, wali"})
		return
	}

	// Verify parent user belongs to same school and has role == orang_tua
	var parentUser models.User
	if err := r.DB.Where("id = ? AND school_id = ?", parentUserID, *schoolID).First(&parentUser).Error(); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "parent user not found in this school"})
		return
	}
	if parentUser.Role != auth.RoleOrangTua {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "parent_user_id must have role orang_tua"})
		return
	}

	// Verify student belongs to same school
	var student models.Student
	if err := r.DB.Where("id = ? AND school_id = ?", studentID, *schoolID).First(&student).Error(); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "student not found in this school"})
		return
	}

	// Check for duplicate active link
	var existingCount int64
	if err := r.DB.Model(&models.ParentStudentLink{}).
		Where("school_id = ? AND parent_user_id = ? AND student_id = ?", *schoolID, parentUserID, studentID).
		Count(&existingCount).Error; err == nil && existingCount > 0 {
		c.JSON(http.StatusConflict, gin.H{"error": "parent-student link already exists"})
		return
	}

	link := models.ParentStudentLink{
		SchoolID:     *schoolID,
		ParentUserID: parentUserID,
		StudentID:    studentID,
		Relationship: relationship,
		IsPrimary:    input.IsPrimary,
	}

	if err := r.DB.Transaction(func(tx database.Database) error {
		if err := tx.Create(&link).Error; err != nil {
			return err
		}
		return writeAuditLogChecked(tx, c, models.AuditLog{
			SchoolID:   schoolID,
			Action:     "parent_link_created",
			EntityType: "parent_student_link",
			EntityID:   link.ID,
			StudentID:  studentIDPtr(link.StudentID),
			AfterJSON: auditJSON(map[string]any{
				"id":             link.ID,
				"parent_user_id": link.ParentUserID,
				"student_id":     link.StudentID,
				"relationship":   link.Relationship,
				"is_primary":     link.IsPrimary,
			}),
		})
	}); err != nil {
		if isUniqueConstraintError(err) {
			c.JSON(http.StatusConflict, gin.H{"error": "parent-student link already exists"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create parent link"})
		return
	}

	c.JSON(http.StatusCreated, gin.H{"data": link})
}

// Delete soft-deletes a parent-student link within the tenant school.
func (r *parentLinkRepository) Delete(c *gin.Context) {
	schoolID, _, ok := requireTenant(c)
	if !ok {
		return
	}
	id := strings.TrimSpace(c.Param("id"))
	if !isValidUUID(id) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid parent link id"})
		return
	}

	var link models.ParentStudentLink
	q := r.DB.Where("id = ?", id)
	if schoolID != nil {
		q = q.Where("school_id = ?", *schoolID)
	}
	if err := q.First(&link).Error(); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "parent link not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load parent link"})
		return
	}

	effectiveSchoolID := schoolID
	if effectiveSchoolID == nil {
		sid := link.SchoolID
		effectiveSchoolID = &sid
	}

	if err := r.DB.Transaction(func(tx database.Database) error {
		if err := tx.Delete(&link).Error; err != nil {
			return err
		}
		return writeAuditLogChecked(tx, c, models.AuditLog{
			SchoolID:   effectiveSchoolID,
			Action:     "parent_link_deleted",
			EntityType: "parent_student_link",
			EntityID:   link.ID,
			StudentID:  studentIDPtr(link.StudentID),
			BeforeJSON: auditJSON(map[string]any{
				"id":             link.ID,
				"parent_user_id": link.ParentUserID,
				"student_id":     link.StudentID,
				"relationship":   link.Relationship,
			}),
		})
	}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete parent link"})
		return
	}

	c.Status(http.StatusNoContent)
}
