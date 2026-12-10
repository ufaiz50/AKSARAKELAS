package api

import (
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"

	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type academicRepository struct {
	DB database.Database
}

func NewAcademicRepository(db database.Database) *academicRepository {
	return &academicRepository{DB: db}
}

var academicYearPattern = regexp.MustCompile(`^(\d{4})/(\d{4})$`)

func validateAcademicYearFormat(year string) error {
	year = strings.TrimSpace(year)
	matches := academicYearPattern.FindStringSubmatch(year)
	if len(matches) != 3 {
		return fmt.Errorf("academic year must use format YYYY/YYYY")
	}
	if matches[2] != fmt.Sprintf("%04d", atoiSafe(matches[1])+1) {
		return fmt.Errorf("academic year range is invalid")
	}
	return nil
}

func atoiSafe(s string) int {
	var n int
	fmt.Sscanf(s, "%d", &n)
	return n
}

func (r *academicRepository) deactivateOtherAcademicYears(schoolID *string, keepID string) {
	r.DB.Model(&models.AcademicYear{}).Where("school_id = ? AND id <> ?", *schoolID, keepID).Updates(map[string]interface{}{"is_active": false})
}

func (r *academicRepository) deactivateOtherSemesters(schoolID *string, keepID string) {
	r.DB.Model(&models.Semester{}).Where("school_id = ? AND id <> ?", *schoolID, keepID).Updates(map[string]interface{}{"is_active": false})
}

func (r *academicRepository) ListAcademicYears(c *gin.Context) {
	schoolID, _, ok := requireTenant(c)
	if !ok {
		return
	}
	offset, limit, ok := parsePagination(c)
	if !ok {
		return
	}
	query := r.DB.Model(&models.AcademicYear{})
	if schoolID != nil {
		query = query.Where("school_id = ?", *schoolID)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to count academic years"})
		return
	}
	var rows []models.AcademicYear
	if err := query.Offset(offset).Limit(limit).Order("created_at desc").Find(&rows).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch academic years"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": rows, "meta": gin.H{"offset": offset, "limit": limit, "total": total, "count": len(rows)}})
}

func (r *academicRepository) CreateAcademicYear(c *gin.Context) {
	var input models.AcademicYear
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	schoolID, _, ok := resolveWriteSchoolID(c, input.SchoolID)
	if !ok {
		return
	}
	if err := validateAcademicYearFormat(input.Year); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	var existing models.AcademicYear
	if err := r.DB.Where("school_id = ? AND year = ?", *schoolID, input.Year).First(&existing).Error(); err == nil {
		c.JSON(http.StatusConflict, gin.H{"error": "academic year already exists"})
		return
	}
	input.SchoolID = schoolID
	if err := r.DB.Create(&input).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "failed to create academic year"})
		return
	}
	if input.IsActive {
		r.deactivateOtherAcademicYears(schoolID, input.ID)
	}
	c.JSON(http.StatusCreated, gin.H{"data": input})
}

func (r *academicRepository) UpdateAcademicYear(c *gin.Context) {
	var input models.AcademicYear
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	schoolID, _, ok := resolveWriteSchoolID(c, input.SchoolID)
	if !ok {
		return
	}
	if err := validateAcademicYearFormat(input.Year); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	var row models.AcademicYear
	if err := whereByIDOrUUID(r.DB, c.Param("id"), schoolID).First(&row).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "academic year not found"})
		return
	}
	var existing models.AcademicYear
	if err := r.DB.Where("school_id = ? AND year = ? AND id <> ?", *schoolID, input.Year, row.ID).First(&existing).Error(); err == nil {
		c.JSON(http.StatusConflict, gin.H{"error": "academic year already exists"})
		return
	}
	r.DB.Model(&row).Updates(models.AcademicYear{Year: input.Year, IsActive: input.IsActive, SchoolID: schoolID})
	if input.IsActive {
		r.deactivateOtherAcademicYears(schoolID, row.ID)
	}
	c.JSON(http.StatusOK, gin.H{"data": row})
}

func (r *academicRepository) DeleteAcademicYear(c *gin.Context) {
	schoolID, _, ok := requireTenant(c)
	if !ok {
		return
	}
	id := strings.TrimSpace(c.Param("id"))
	if !isValidUUID(id) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid academic year id"})
		return
	}
	var row models.AcademicYear
	if err := whereByIDOrUUID(r.DB, id, schoolID).First(&row).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "academic year not found"})
		return
	}
	if row.IsActive {
		c.JSON(http.StatusConflict, gin.H{"error": "Tahun ajaran aktif tidak dapat dihapus."})
		return
	}
	effectiveSchoolID := schoolID
	if effectiveSchoolID == nil {
		effectiveSchoolID = row.SchoolID
	}
	err := r.DB.Transaction(func(tx database.Database) error {
		delQ := tx.Where("id = ?", row.ID)
		if effectiveSchoolID != nil && strings.TrimSpace(*effectiveSchoolID) != "" {
			delQ = delQ.Where("school_id = ?", strings.TrimSpace(*effectiveSchoolID))
		}
		res := delQ.Delete(&models.AcademicYear{})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		return writeAuditLogChecked(tx, c, models.AuditLog{
			SchoolID:   effectiveSchoolID,
			Action:     "academic_year_deleted",
			EntityType: "academic_year",
			EntityID:   row.ID,
			BeforeJSON: auditJSON(map[string]any{"id": row.ID, "year": row.Year}),
		})
	})
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "academic year not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete academic year"})
		return
	}
	c.Status(http.StatusNoContent)
}

func (r *academicRepository) ListSemesters(c *gin.Context) {
	schoolID, _, ok := requireTenant(c)
	if !ok {
		return
	}
	offset, limit, ok := parsePagination(c)
	if !ok {
		return
	}
	query := r.DB.Model(&models.Semester{})
	if schoolID != nil {
		query = query.Where("school_id = ?", *schoolID)
	}
	var total int64
	query.Count(&total)
	var rows []models.Semester
	query.Offset(offset).Limit(limit).Order("created_at desc").Find(&rows)
	c.JSON(http.StatusOK, gin.H{"data": rows, "meta": gin.H{"offset": offset, "limit": limit, "total": total, "count": len(rows)}})
}

func (r *academicRepository) CreateSemester(c *gin.Context) {
	var input models.Semester
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	schoolID, _, ok := resolveWriteSchoolID(c, input.SchoolID)
	if !ok {
		return
	}
	if strings.TrimSpace(input.Name) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "semester name is required"})
		return
	}
	if input.OrderNo < 1 || input.OrderNo > 2 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "semester order must be 1 or 2"})
		return
	}
	var year models.AcademicYear
	if err := r.DB.Where("id = ? AND school_id = ?", input.AcademicYearID, *schoolID).First(&year).Error(); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "academic year not found"})
		return
	}
	var existing models.Semester
	if err := r.DB.Where("school_id = ? AND academic_year_id = ? AND order_no = ?", *schoolID, input.AcademicYearID, input.OrderNo).First(&existing).Error(); err == nil {
		c.JSON(http.StatusConflict, gin.H{"error": "semester already exists for this academic year"})
		return
	}
	input.SchoolID = schoolID
	if err := r.DB.Create(&input).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "failed to create semester"})
		return
	}
	if input.IsActive {
		r.deactivateOtherSemesters(schoolID, input.ID)
	}
	c.JSON(http.StatusCreated, gin.H{"data": input})
}

func (r *academicRepository) UpdateSemester(c *gin.Context) {
	var input models.Semester
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	schoolID, _, ok := resolveWriteSchoolID(c, input.SchoolID)
	if !ok {
		return
	}
	if strings.TrimSpace(input.Name) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "semester name is required"})
		return
	}
	if input.OrderNo < 1 || input.OrderNo > 2 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "semester order must be 1 or 2"})
		return
	}
	var row models.Semester
	if err := whereByIDOrUUID(r.DB, c.Param("id"), schoolID).First(&row).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "semester not found"})
		return
	}
	var year models.AcademicYear
	if err := r.DB.Where("id = ? AND school_id = ?", input.AcademicYearID, *schoolID).First(&year).Error(); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "academic year not found"})
		return
	}
	var existing models.Semester
	if err := r.DB.Where("school_id = ? AND academic_year_id = ? AND order_no = ? AND id <> ?", *schoolID, input.AcademicYearID, input.OrderNo, row.ID).First(&existing).Error(); err == nil {
		c.JSON(http.StatusConflict, gin.H{"error": "semester already exists for this academic year"})
		return
	}
	r.DB.Model(&row).Updates(models.Semester{AcademicYearID: input.AcademicYearID, Name: input.Name, OrderNo: input.OrderNo, IsActive: input.IsActive, SchoolID: schoolID})
	if input.IsActive {
		r.deactivateOtherSemesters(schoolID, row.ID)
	}
	c.JSON(http.StatusOK, gin.H{"data": row})
}

func (r *academicRepository) DeleteSemester(c *gin.Context) {
	schoolID, _, ok := requireTenant(c)
	if !ok {
		return
	}
	id := strings.TrimSpace(c.Param("id"))
	if !isValidUUID(id) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid semester id"})
		return
	}
	var row models.Semester
	if err := whereByIDOrUUID(r.DB, id, schoolID).First(&row).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "semester not found"})
		return
	}
	if row.IsActive {
		c.JSON(http.StatusConflict, gin.H{"error": "Semester aktif tidak dapat dihapus."})
		return
	}
	effectiveSchoolID := schoolID
	if effectiveSchoolID == nil {
		effectiveSchoolID = row.SchoolID
	}
	err := r.DB.Transaction(func(tx database.Database) error {
		delQ := tx.Where("id = ?", row.ID)
		if effectiveSchoolID != nil && strings.TrimSpace(*effectiveSchoolID) != "" {
			delQ = delQ.Where("school_id = ?", strings.TrimSpace(*effectiveSchoolID))
		}
		res := delQ.Delete(&models.Semester{})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		return writeAuditLogChecked(tx, c, models.AuditLog{
			SchoolID:   effectiveSchoolID,
			Action:     "semester_deleted",
			EntityType: "semester",
			EntityID:   row.ID,
			BeforeJSON: auditJSON(map[string]any{"id": row.ID, "name": row.Name, "order_no": row.OrderNo}),
		})
	})
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "semester not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete semester"})
		return
	}
	c.Status(http.StatusNoContent)
}
