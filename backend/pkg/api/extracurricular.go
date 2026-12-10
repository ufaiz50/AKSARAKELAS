package api

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/models"
)

type extracurricularRepository struct{ DB database.Database }

func NewExtracurricularRepository(db database.Database) *extracurricularRepository {
	return &extracurricularRepository{DB: db}
}

type setupExtracurricularInput struct {
	SchoolID *string `json:"school_id"`
	ClassID  string  `json:"class_id" binding:"required"`
}

type extracurricularActivity struct {
	Code, Name string
	Indicators []extracurricularIndicator
}

type extracurricularIndicator struct{ Code, Name string }

var extracurricularStarterStructure = []extracurricularActivity{
	{"EKSTRA-1", "Kegiatan Ekstrakurikuler 1", []extracurricularIndicator{{"EKSTRA-1-I1", "Mengikuti kegiatan ekstrakurikuler dengan aktif dan bertanggung jawab"}, {"EKSTRA-1-I2", "Menunjukkan kerja sama, disiplin, dan sikap positif selama kegiatan"}}},
}

func (r *extracurricularRepository) Setup(c *gin.Context) {
	var input setupExtracurricularInput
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

	var assessmentType models.AssessmentType
	if err := r.DB.Where("school_id = ? AND category = ? AND name = ?", *schoolID, "extracurricular", "Ekstrakurikuler (BB / MB / BSH / BSB)").First(&assessmentType).Error(); err != nil {
		assessmentType = models.AssessmentType{SchoolID: schoolID, Name: "Ekstrakurikuler (BB / MB / BSH / BSB)", InputType: "number", Category: "extracurricular"}
		if err := r.DB.Create(&assessmentType).Error; err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "failed to create extracurricular assessment type"})
			return
		}
	} else if assessmentType.InputType != "number" || assessmentType.Options != "" {
		assessmentType.InputType = "number"
		assessmentType.Options = ""
		if err := r.DB.Model(&assessmentType).Updates(map[string]interface{}{"input_type": assessmentType.InputType, "options": assessmentType.Options}).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to migrate extracurricular assessment type"})
			return
		}
	}

	root := models.Book{}
	if err := r.DB.Where("school_id = ? AND class_id = ? AND category = ? AND code = ?", *schoolID, input.ClassID, "extracurricular", "EKSTRA").First(&root).Error(); err != nil {
		root = models.Book{Title: "Ekstrakurikuler", Author: "Sekolah", SchoolID: schoolID, ClassID: &input.ClassID, Code: "EKSTRA", Category: "extracurricular", NodeType: "subject", Phase: "pondasi", ReportVisible: true}
		if err := r.DB.Create(&root).Error; err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "failed to create extracurricular root"})
			return
		}
	}

	bookIDs := []string{root.ID}
	indicatorCount := 0
	for activityOrder, definition := range extracurricularStarterStructure {
		activity := models.Book{}
		if err := r.DB.Where("school_id = ? AND class_id = ? AND category = ? AND code = ?", *schoolID, input.ClassID, "extracurricular", definition.Code).First(&activity).Error(); err != nil {
			activity = models.Book{Title: definition.Name, Author: "Sekolah", SchoolID: schoolID, ClassID: &input.ClassID, ParentID: &root.ID, Code: definition.Code, Category: "extracurricular", NodeType: "program", OrderNo: activityOrder + 1, Phase: "pondasi", ReportVisible: true}
			if err := r.DB.Create(&activity).Error; err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "failed to create extracurricular activity"})
				return
			}
		}
		bookIDs = append(bookIDs, activity.ID)
		for order, indicatorDef := range definition.Indicators {
			indicator := models.Book{}
			if err := r.DB.Where("school_id = ? AND class_id = ? AND category = ? AND code = ?", *schoolID, input.ClassID, "extracurricular", indicatorDef.Code).First(&indicator).Error(); err != nil {
				indicator = models.Book{Title: indicatorDef.Name, Author: "Sekolah", SchoolID: schoolID, ClassID: &input.ClassID, ParentID: &activity.ID, AssessmentTypeID: &assessmentType.ID, Code: indicatorDef.Code, Category: "extracurricular", NodeType: "indicator", OrderNo: order + 1, Phase: "pondasi", ReportVisible: true}
				if err := r.DB.Create(&indicator).Error; err != nil {
					c.JSON(http.StatusBadRequest, gin.H{"error": "failed to create extracurricular indicator"})
					return
				}
			}
			bookIDs = append(bookIDs, indicator.ID)
			indicatorCount++
		}
	}

	var group models.AssessmentGroup
	if err := r.DB.Where("school_id = ? AND class_id = ? AND name = ?", *schoolID, input.ClassID, "Ekstrakurikuler").First(&group).Error(); err != nil {
		group = models.AssessmentGroup{SchoolID: schoolID, ClassID: input.ClassID, Name: "Ekstrakurikuler"}
		if err := r.DB.Create(&group).Error; err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "failed to create extracurricular assessment group"})
			return
		}
	}
	for _, bookID := range bookIDs {
		var link models.AssessmentGroupSubject
		if r.DB.Where("assessment_group_id = ? AND book_id = ?", group.ID, bookID).First(&link).Error() != nil {
			if err := r.DB.Create(&models.AssessmentGroupSubject{AssessmentGroupID: group.ID, BookID: bookID}).Error; err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to assign extracurricular subjects"})
				return
			}
		}
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"group_id": group.ID, "root_id": root.ID, "activities": len(extracurricularStarterStructure), "indicators": indicatorCount}})
}
