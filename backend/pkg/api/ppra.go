package api

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/models"
)

type ppraRepository struct{ DB database.Database }

func NewPPRARepository(db database.Database) *ppraRepository { return &ppraRepository{DB: db} }

type setupPPRAInput struct {
	SchoolID *string `json:"school_id"`
	ClassID  string  `json:"class_id" binding:"required"`
}

type ppraValue struct {
	Code, Name, Indicator string
}

var ppraValues = []ppraValue{
	{"PPRA-01", "Berkeadaban (Ta'addub)", "Membiasakan akhlak mulia, sopan santun, dan menghormati orang lain"},
	{"PPRA-02", "Keteladanan (Qudwah)", "Menunjukkan perilaku baik yang dapat diteladani dalam kegiatan sehari-hari"},
	{"PPRA-03", "Kewarganegaraan dan Kebangsaan (Muwatanah)", "Mengenal identitas diri, lingkungan, bangsa, dan mencintai tanah air"},
	{"PPRA-04", "Mengambil Jalan Tengah (Tawassut)", "Memilih sikap tengah dan menghindari perilaku yang berlebihan"},
	{"PPRA-05", "Berimbang (Tawazun)", "Menyeimbangkan kepentingan diri, orang lain, dan lingkungan"},
	{"PPRA-06", "Lurus dan Tegas (I'tidal)", "Bersikap jujur, adil, konsisten, dan bertanggung jawab"},
	{"PPRA-07", "Kesetaraan (Musawah)", "Menghargai setiap orang tanpa membedakan latar belakang dan kemampuan"},
	{"PPRA-08", "Musyawarah (Syura)", "Menyampaikan pendapat, mendengarkan orang lain, dan menerima kesepakatan"},
	{"PPRA-09", "Toleransi (Tasamuh)", "Menghargai perbedaan serta hidup rukun dengan orang lain"},
	{"PPRA-10", "Dinamis dan Inovatif (Tatawwur wa Ibtikar)", "Menunjukkan rasa ingin tahu, kreativitas, dan kesiapan menghadapi perubahan"},
}

func (r *ppraRepository) Setup(c *gin.Context) {
	var input setupPPRAInput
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
	if err := r.DB.Where("school_id = ? AND category = ? AND name = ?", *schoolID, "ppra", "PPRA (BB / MB / BSH / BSB)").First(&assessmentType).Error(); err != nil {
		assessmentType = models.AssessmentType{SchoolID: schoolID, Name: "PPRA (BB / MB / BSH / BSB)", InputType: "select", Options: `["BB","MB","BSH","BSB"]`, Category: "ppra"}
		if err := r.DB.Create(&assessmentType).Error; err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "failed to create PPRA assessment type"})
			return
		}
	}

	root := models.Book{}
	if err := r.DB.Where("school_id = ? AND class_id = ? AND category = ? AND code = ?", *schoolID, input.ClassID, "ppra", "PPRA").First(&root).Error(); err != nil {
		root = models.Book{Title: "Profil Pelajar Rahmatan lil 'Alamin (PPRA)", Author: "Kurikulum Merdeka RA", SchoolID: schoolID, ClassID: &input.ClassID, Code: "PPRA", Category: "ppra", NodeType: "subject", Phase: "pondasi", ReportVisible: true}
		if err := r.DB.Create(&root).Error; err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "failed to create PPRA root"})
			return
		}
	}

	bookIDs := []string{root.ID}
	for order, definition := range ppraValues {
		value := models.Book{}
		if err := r.DB.Where("school_id = ? AND class_id = ? AND category = ? AND code = ?", *schoolID, input.ClassID, "ppra", definition.Code).First(&value).Error(); err != nil {
			value = models.Book{Title: definition.Name, Author: "Kurikulum Merdeka RA", SchoolID: schoolID, ClassID: &input.ClassID, ParentID: &root.ID, Code: definition.Code, Category: "ppra", NodeType: "element", OrderNo: order + 1, Phase: "pondasi", ReportVisible: true}
			if err := r.DB.Create(&value).Error; err != nil {
				continue
			}
		}
		bookIDs = append(bookIDs, value.ID)
		indicatorCode := definition.Code + "-I1"
		indicator := models.Book{}
		if err := r.DB.Where("school_id = ? AND class_id = ? AND category = ? AND code = ?", *schoolID, input.ClassID, "ppra", indicatorCode).First(&indicator).Error(); err != nil {
			indicator = models.Book{Title: definition.Indicator, Author: "Kurikulum Merdeka RA", SchoolID: schoolID, ClassID: &input.ClassID, ParentID: &value.ID, AssessmentTypeID: &assessmentType.ID, Code: indicatorCode, Category: "ppra", NodeType: "indicator", OrderNo: 1, Phase: "pondasi", ReportVisible: true}
			if err := r.DB.Create(&indicator).Error; err != nil {
				continue
			}
		}
		bookIDs = append(bookIDs, indicator.ID)
	}

	var group models.AssessmentGroup
	if err := r.DB.Where("school_id = ? AND class_id = ? AND name = ?", *schoolID, input.ClassID, "PPRA").First(&group).Error(); err != nil {
		group = models.AssessmentGroup{SchoolID: schoolID, ClassID: input.ClassID, Name: "PPRA"}
		if err := r.DB.Create(&group).Error; err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "failed to create PPRA assessment group"})
			return
		}
	}
	for _, bookID := range bookIDs {
		var link models.AssessmentGroupSubject
		if r.DB.Where("assessment_group_id = ? AND book_id = ?", group.ID, bookID).First(&link).Error() != nil {
			r.DB.Create(&models.AssessmentGroupSubject{AssessmentGroupID: group.ID, BookID: bookID})
		}
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"group_id": group.ID, "root_id": root.ID, "values": len(ppraValues), "indicators": len(ppraValues)}})
}
