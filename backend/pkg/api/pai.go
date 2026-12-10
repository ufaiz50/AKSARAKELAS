package api

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/models"
)

type paiRepository struct{ DB database.Database }

func NewPAIRepository(db database.Database) *paiRepository { return &paiRepository{DB: db} }

type setupPAIInput struct {
	SchoolID *string `json:"school_id"`
	ClassID  string  `json:"class_id" binding:"required"`
}
type paiSection struct {
	Code, Name string
	Indicators []paiIndicator
}
type paiIndicator struct{ Code, Name string }

var paiWorkbookStructure = []paiSection{
	{"DQ", "Dawamul Qur'an", []paiIndicator{{"DQ-1", "QS. Al Fatihah"}, {"DQ-2", "QS. An Nas"}, {"DQ-3", "QS. Al Falaq"}, {"DQ-4", "QS. Al Ikhlas"}, {"DQ-5", "QS. Al Lahab"}}},
	{"MH", "Mutiara Hati", []paiIndicator{{"MH-1", "Hadits Tentang Niat"}, {"MH-2", "Hadits Kebersihan"}, {"MH-3", "Hadits Surga di Bawah Telapak Kaki Ibu"}, {"MH-4", "Hadits Menyebarkan Salam"}}},
	{"DD", "Doa-Doa Harian", []paiIndicator{{"DD-1", "Doa sebelum dan sesudah kegiatan"}, {"DD-2", "Doa sebelum dan sesudah makan"}, {"DD-3", "Doa sebelum tidur dan bangun tidur"}, {"DD-4", "Doa untuk kedua orang tua"}, {"DD-5", "Doa masuk dan keluar rumah"}, {"DD-6", "Doa masuk dan keluar kamar mandi"}}},
	{"DZ", "Dzikir/Kalimat Toyibah", []paiIndicator{{"DZ-1", "Tahmid"}, {"DZ-2", "Tasbih"}, {"DZ-3", "Tahlil"}, {"DZ-4", "Takbir"}, {"DZ-5", "Istigfar"}, {"DZ-6", "Hauqolah"}, {"DZ-7", "Istirja'"}}},
	{"AQ", "Aqidah", []paiIndicator{{"AQ-1", "Asmaul Husna"}, {"AQ-2", "Rukun Iman"}, {"AQ-3", "Rukun Islam"}}},
	{"F", "Fiqih", []paiIndicator{{"F-1", "Niat Wudhu"}, {"F-2", "Praktik Wudhu"}, {"F-3", "Duduk di antara dua sujud"}, {"F-4", "Tasyahud Awal"}, {"F-5", "Praktik Sholat"}, {"F-6", "Adzan"}, {"F-7", "Iqomah"}}},
	{"T", "Tarikh", []paiIndicator{{"T-1", "Nabi Adam Manusia Pertama"}}},
	{"BA", "Bahasa Arab", []paiIndicator{{"BA-1", "Mengenal Bunyi Huruf Hijaiyyah"}}},
	{"ASWAJA", "Aswaja", []paiIndicator{{"Aswaja 1", "Mengenal Lambang NU"}, {"Aswaja 2", "Mengenal Tokoh NU"}}},
}

func (r *paiRepository) Setup(c *gin.Context) {
	var input setupPAIInput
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
	if err := r.DB.Where("school_id = ? AND category = ? AND name = ?", *schoolID, "pai", "PAI (Cukup / Baik / Sangat Baik)").First(&assessmentType).Error(); err != nil {
		assessmentType = models.AssessmentType{SchoolID: schoolID, Name: "PAI (Cukup / Baik / Sangat Baik)", InputType: "select", Options: `["Cukup","Baik","Sangat Baik"]`, Category: "pai"}
		if err := r.DB.Create(&assessmentType).Error; err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "failed to create PAI assessment type"})
			return
		}
	}
	root := models.Book{}
	if err := r.DB.Where("school_id = ? AND class_id = ? AND category = ? AND code = ?", *schoolID, input.ClassID, "pai", "PAI").First(&root).Error(); err != nil {
		root = models.Book{Title: "Muatan Pendidikan Agama Islam (PAI)", Author: "Workbook Kurmer Pondasi V1.3", SchoolID: schoolID, ClassID: &input.ClassID, Code: "PAI", Category: "pai", NodeType: "subject", Phase: "pondasi", ReportVisible: true}
		if err := r.DB.Create(&root).Error; err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "failed to create PAI root"})
			return
		}
	}
	bookIDs := []string{root.ID}
	indicatorCount := 0
	for sectionOrder, definition := range paiWorkbookStructure {
		section := models.Book{}
		if err := r.DB.Where("school_id = ? AND class_id = ? AND category = ? AND code = ?", *schoolID, input.ClassID, "pai", definition.Code).First(&section).Error(); err != nil {
			section = models.Book{Title: definition.Name, Author: "Workbook Kurmer Pondasi V1.3", SchoolID: schoolID, ClassID: &input.ClassID, ParentID: &root.ID, Code: definition.Code, Category: "pai", NodeType: "element", OrderNo: sectionOrder + 1, Phase: "pondasi", ReportVisible: true}
			r.DB.Create(&section)
		}
		bookIDs = append(bookIDs, section.ID)
		for order, definition := range definition.Indicators {
			indicator := models.Book{}
			if err := r.DB.Where("school_id = ? AND class_id = ? AND category = ? AND code = ?", *schoolID, input.ClassID, "pai", definition.Code).First(&indicator).Error(); err != nil {
				indicator = models.Book{Title: definition.Name, Author: "Workbook Kurmer Pondasi V1.3", SchoolID: schoolID, ClassID: &input.ClassID, ParentID: &section.ID, AssessmentTypeID: &assessmentType.ID, Code: definition.Code, Category: "pai", NodeType: "indicator", OrderNo: order + 1, Phase: "pondasi", ReportVisible: true}
				if err := r.DB.Create(&indicator).Error; err != nil {
					continue
				}
			}
			bookIDs = append(bookIDs, indicator.ID)
			indicatorCount++
		}
	}
	var group models.AssessmentGroup
	if err := r.DB.Where("school_id = ? AND class_id = ? AND name = ?", *schoolID, input.ClassID, "PAI").First(&group).Error(); err != nil {
		group = models.AssessmentGroup{SchoolID: schoolID, ClassID: input.ClassID, Name: "PAI"}
		r.DB.Create(&group)
	}
	for _, bookID := range bookIDs {
		var link models.AssessmentGroupSubject
		if r.DB.Where("assessment_group_id = ? AND book_id = ?", group.ID, bookID).First(&link).Error() != nil {
			r.DB.Create(&models.AssessmentGroupSubject{AssessmentGroupID: group.ID, BookID: bookID})
		}
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"group_id": group.ID, "root_id": root.ID, "sections": len(paiWorkbookStructure), "indicators": indicatorCount}})
}
