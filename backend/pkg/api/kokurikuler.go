package api

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/models"
)

type kokurikulerRepository struct{ DB database.Database }

func NewKokurikulerRepository(db database.Database) *kokurikulerRepository {
	return &kokurikulerRepository{DB: db}
}

type setupKokurikulerInput struct {
	SchoolID *string `json:"school_id"`
	ClassID  string  `json:"class_id" binding:"required"`
}

func (r *kokurikulerRepository) Setup(c *gin.Context) {
	var input setupKokurikulerInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	schoolID, _, ok := resolveWriteSchoolID(c, input.SchoolID)
	if !ok {
		return
	}
	var class models.Class
	if err := r.DB.Where("id = ? AND school_id = ?", input.ClassID, *schoolID).First(&class).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "class not found"})
		return
	}

	var books []models.Book
	if err := r.DB.Where("school_id = ? AND class_id = ? AND category = ?", *schoolID, input.ClassID, "graduate_profile").Order("order_no asc, created_at asc").Find(&books).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load graduate profile subjects"})
		return
	}
	if len(books) == 0 {
		c.JSON(http.StatusConflict, gin.H{"error": "apply the Kurmer Pondasi curriculum template to this class before setting up kokurikuler"})
		return
	}

	var assessmentType models.AssessmentType
	if err := r.DB.Where("school_id = ? AND category = ? AND name = ?", *schoolID, "graduate_profile", "Kokurikuler (BB / MB / BSH / BSB)").First(&assessmentType).Error(); err != nil {
		assessmentType = models.AssessmentType{SchoolID: schoolID, Name: "Kokurikuler (BB / MB / BSH / BSB)", InputType: "select", Options: `["BB","MB","BSH","BSB"]`, Category: "graduate_profile"}
		if err := r.DB.Create(&assessmentType).Error; err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "failed to create kokurikuler assessment type"})
			return
		}
	}

	var group models.AssessmentGroup
	if err := r.DB.Where("school_id = ? AND class_id = ? AND name = ?", *schoolID, input.ClassID, "Kokurikuler/P5 & 7 KAIH").First(&group).Error(); err != nil {
		group = models.AssessmentGroup{SchoolID: schoolID, ClassID: input.ClassID, Name: "Kokurikuler/P5 & 7 KAIH"}
		if err := r.DB.Create(&group).Error; err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "failed to create kokurikuler assessment group"})
			return
		}
	}

	indicators := 0
	for i := range books {
		book := &books[i]
		if book.NodeType == "indicator" {
			indicators++
			if book.AssessmentTypeID == nil || *book.AssessmentTypeID != assessmentType.ID {
				if err := r.DB.Model(book).Update("assessment_type_id", assessmentType.ID).Error; err != nil {
					c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to configure kokurikuler indicator"})
					return
				}
			}
		}
		var link models.AssessmentGroupSubject
		if r.DB.Where("assessment_group_id = ? AND book_id = ?", group.ID, book.ID).First(&link).Error() != nil {
			if err := r.DB.Create(&models.AssessmentGroupSubject{AssessmentGroupID: group.ID, BookID: book.ID}).Error; err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to assign kokurikuler subjects"})
				return
			}
		}
	}

	c.JSON(http.StatusOK, gin.H{"data": gin.H{"group_id": group.ID, "nodes": len(books), "indicators": indicators}})
}
