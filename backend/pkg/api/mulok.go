package api

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/models"
)

type mulokRepository struct{ DB database.Database }

func NewMulokRepository(db database.Database) *mulokRepository { return &mulokRepository{DB: db} }

type setupMulokInput struct {
	SchoolID *string `json:"school_id"`
	ClassID  string  `json:"class_id" binding:"required"`
}

type mulokProgram struct {
	Code, Name string
	Objectives []mulokObjective
}

type mulokObjective struct{ Code, Name string }

var mulokStarterStructure = []mulokProgram{
	{"MULOK-1", "Program Muatan Lokal 1", []mulokObjective{{"MULOK-1-TP1", "Menunjukkan minat dan partisipasi dalam kegiatan muatan lokal"}, {"MULOK-1-TP2", "Mengenal praktik, kosakata, atau kebiasaan lokal sesuai program sekolah"}}},
}

func (r *mulokRepository) Setup(c *gin.Context) {
	var input setupMulokInput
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
	if err := r.DB.Where("school_id = ? AND category = ? AND name = ?", *schoolID, "local_content", "Muatan Lokal (BB / MB / BSH / BSB)").First(&assessmentType).Error(); err != nil {
		assessmentType = models.AssessmentType{SchoolID: schoolID, Name: "Muatan Lokal (BB / MB / BSH / BSB)", InputType: "select", Options: `["BB","MB","BSH","BSB"]`, Category: "local_content"}
		if err := r.DB.Create(&assessmentType).Error; err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "failed to create muatan lokal assessment type"})
			return
		}
	}

	root := models.Book{}
	if err := r.DB.Where("school_id = ? AND class_id = ? AND category = ? AND code = ?", *schoolID, input.ClassID, "local_content", "MULOK").First(&root).Error(); err != nil {
		root = models.Book{Title: "Muatan Lokal", Author: "Sekolah", SchoolID: schoolID, ClassID: &input.ClassID, Code: "MULOK", Category: "local_content", NodeType: "subject", Phase: "pondasi", ReportVisible: true}
		if err := r.DB.Create(&root).Error; err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "failed to create muatan lokal root"})
			return
		}
	}

	bookIDs := []string{root.ID}
	objectiveCount := 0
	for programOrder, definition := range mulokStarterStructure {
		program := models.Book{}
		if err := r.DB.Where("school_id = ? AND class_id = ? AND category = ? AND code = ?", *schoolID, input.ClassID, "local_content", definition.Code).First(&program).Error(); err != nil {
			program = models.Book{Title: definition.Name, Author: "Sekolah", SchoolID: schoolID, ClassID: &input.ClassID, ParentID: &root.ID, Code: definition.Code, Category: "local_content", NodeType: "element", OrderNo: programOrder + 1, Phase: "pondasi", ReportVisible: true}
			if err := r.DB.Create(&program).Error; err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "failed to create muatan lokal program"})
				return
			}
		}
		bookIDs = append(bookIDs, program.ID)
		for order, objectiveDef := range definition.Objectives {
			objective := models.Book{}
			if err := r.DB.Where("school_id = ? AND class_id = ? AND category = ? AND code = ?", *schoolID, input.ClassID, "local_content", objectiveDef.Code).First(&objective).Error(); err != nil {
				objective = models.Book{Title: objectiveDef.Name, Author: "Sekolah", SchoolID: schoolID, ClassID: &input.ClassID, ParentID: &program.ID, AssessmentTypeID: &assessmentType.ID, Code: objectiveDef.Code, Category: "local_content", NodeType: "indicator", OrderNo: order + 1, Phase: "pondasi", ReportVisible: true}
				if err := r.DB.Create(&objective).Error; err != nil {
					c.JSON(http.StatusBadRequest, gin.H{"error": "failed to create muatan lokal objective"})
					return
				}
			}
			bookIDs = append(bookIDs, objective.ID)
			objectiveCount++
		}
	}

	var group models.AssessmentGroup
	if err := r.DB.Where("school_id = ? AND class_id = ? AND name = ?", *schoolID, input.ClassID, "Muatan Lokal").First(&group).Error(); err != nil {
		group = models.AssessmentGroup{SchoolID: schoolID, ClassID: input.ClassID, Name: "Muatan Lokal"}
		if err := r.DB.Create(&group).Error; err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "failed to create muatan lokal assessment group"})
			return
		}
	}
	for _, bookID := range bookIDs {
		var link models.AssessmentGroupSubject
		if r.DB.Where("assessment_group_id = ? AND book_id = ?", group.ID, bookID).First(&link).Error() != nil {
			if err := r.DB.Create(&models.AssessmentGroupSubject{AssessmentGroupID: group.ID, BookID: bookID}).Error; err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to assign muatan lokal subjects"})
				return
			}
		}
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"group_id": group.ID, "root_id": root.ID, "programs": len(mulokStarterStructure), "objectives": objectiveCount}})
}
