package api

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/models"
)

type reportCategoryRepository struct{ DB database.Database }

func NewReportCategoryRepository(db database.Database) *reportCategoryRepository {
	return &reportCategoryRepository{DB: db}
}

type ReportCategoryInput struct {
	SchoolID *string `json:"school_id"`
	Code     string  `json:"code"`
	Name     string  `json:"name"`
}

type ReportCategoryUpdateInput struct {
	SchoolID *string `json:"school_id"`
	Code     *string `json:"code"`
	Name     *string `json:"name"`
}

func (r *reportCategoryRepository) List(c *gin.Context) {
	schoolID, ok := requireSchoolScope(c)
	if !ok {
		return
	}
	var rows []models.ReportCategory
	if err := r.DB.Where("school_id = ?", schoolID).Order("code asc").Find(&rows).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to list report categories"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": rows})
}

func (r *reportCategoryRepository) Create(c *gin.Context) {
	var input ReportCategoryInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	schoolID, ok := requireWriteSchoolScope(c, input.SchoolID)
	if !ok {
		return
	}
	code, msg := normalizeMasterCode(input.Code)
	if msg != "" {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": msg})
		return
	}
	name, msg := normalizeMasterName(input.Name, 255)
	if msg != "" {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": msg})
		return
	}
	var existing models.ReportCategory
	if err := r.DB.Where("school_id = ? AND code = ?", schoolID, code).First(&existing).Error(); err == nil {
		c.JSON(http.StatusConflict, gin.H{"error": "code already exists in this school"})
		return
	}
	row := models.ReportCategory{SchoolID: schoolID, Code: code, Name: name}
	if err := r.DB.Create(&row).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create report category"})
		return
	}
	auditMasterData(r.DB, c, schoolID, "report_category_created", "report_category", row.ID, nil, row)
	c.JSON(http.StatusCreated, gin.H{"data": row})
}

func (r *reportCategoryRepository) Update(c *gin.Context) {
	var input ReportCategoryUpdateInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	schoolID, ok := requireWriteSchoolScope(c, input.SchoolID)
	if !ok {
		return
	}
	var row models.ReportCategory
	if err := whereByIDOrUUID(r.DB, c.Param("id"), &schoolID).First(&row).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "report category not found"})
		return
	}
	before := row
	updates := map[string]interface{}{}
	if input.Code != nil {
		code, msg := normalizeMasterCode(*input.Code)
		if msg != "" {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": msg})
			return
		}
		if code != row.Code {
			var dup models.ReportCategory
			if err := r.DB.Where("school_id = ? AND code = ? AND id <> ?", schoolID, code, row.ID).First(&dup).Error(); err == nil {
				c.JSON(http.StatusConflict, gin.H{"error": "code already exists in this school"})
				return
			}
			updates["code"] = code
			row.Code = code
		}
	}
	if input.Name != nil {
		name, msg := normalizeMasterName(*input.Name, 255)
		if msg != "" {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": msg})
			return
		}
		updates["name"] = name
		row.Name = name
	}
	if len(updates) > 0 {
		if err := r.DB.Model(&models.ReportCategory{}).Where("id = ? AND school_id = ?", row.ID, schoolID).Updates(updates).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update report category"})
			return
		}
		auditMasterData(r.DB, c, schoolID, "report_category_updated", "report_category", row.ID, before, row)
	}
	c.JSON(http.StatusOK, gin.H{"data": row})
}

func (r *reportCategoryRepository) Delete(c *gin.Context) {
	schoolID, ok := requireSchoolScope(c)
	if !ok {
		return
	}
	var row models.ReportCategory
	if err := whereByIDOrUUID(r.DB, c.Param("id"), &schoolID).First(&row).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "report category not found"})
		return
	}
	if err := r.DB.Where("id = ? AND school_id = ?", row.ID, schoolID).Delete(&models.ReportCategory{}).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete report category"})
		return
	}
	auditMasterData(r.DB, c, schoolID, "report_category_deleted", "report_category", row.ID, row, nil)
	c.Status(http.StatusNoContent)
}
