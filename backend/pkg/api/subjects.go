package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"golang-rest-api-template/pkg/auth"
	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type subjectResponse struct {
	ID                string                 `json:"id"`
	Name              string                 `json:"name"`
	Title             string                 `json:"title"`
	ParentID          *string                `json:"parent_id,omitempty"`
	ReferenceID       *string                `json:"reference_id,omitempty"`
	Children          []subjectResponse      `json:"children,omitempty"`
	TeacherID         *string                `json:"teacher_id,omitempty"`
	Teacher           *models.User           `json:"teacher,omitempty"`
	SchoolID          *string                `json:"school_id,omitempty"`
	School            *models.School         `json:"school,omitempty"`
	AssessmentTypeID  *string                `json:"assessment_type_id,omitempty"`
	AssessmentType    *models.AssessmentType `json:"assessment_type,omitempty"`
	Code              string                 `json:"code"`
	Category          string                 `json:"category"`
	NodeType          string                 `json:"node_type"`
	OrderNo           int                    `json:"order_no"`
	Semester          int                    `json:"semester"`
	Phase             string                 `json:"phase"`
	SubjectGroup      string                 `json:"subject_group"`
	Jenjang           *string                `json:"jenjang,omitempty"`
	ReportVisible     bool                   `json:"report_visible"`
	NarrativeTemplate string                 `json:"narrative_template"`
	CreatedAt         time.Time              `json:"created_at"`
	UpdatedAt         time.Time              `json:"updated_at"`
}

type subjectPayload struct {
	Name              string  `json:"name"`
	Title             string  `json:"title"`
	ParentID          *string `json:"parent_id"`
	ReferenceID       *string `json:"reference_id"`
	TeacherID         *string `json:"teacher_id"`
	SchoolID          *string `json:"school_id"`
	AssessmentTypeID  *string `json:"assessment_type_id"`
	Code              string  `json:"code"`
	Category          string  `json:"category"`
	NodeType          string  `json:"node_type"`
	OrderNo           int     `json:"order_no"`
	Semester          int     `json:"semester" binding:"min=0,max=2"`
	Phase             string  `json:"phase"`
	SubjectGroup      string  `json:"subject_group"`
	Jenjang           *string `json:"jenjang"`
	ReportVisible     *bool   `json:"report_visible"`
	NarrativeTemplate string  `json:"narrative_template"`

	teacherIDProvided bool
}

type subjectPayloadAlias subjectPayload

func (p *subjectPayload) UnmarshalJSON(data []byte) error {
	var alias subjectPayloadAlias
	if err := json.Unmarshal(data, &alias); err != nil {
		return err
	}
	*p = subjectPayload(alias)
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err == nil {
		_, p.teacherIDProvided = raw["teacher_id"]
	}
	return nil
}

func normalizeOptionalID(ptr *string) *string {
	if ptr == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*ptr)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func lookupValidGuru(db database.Database, teacherID string, schoolID *string) (*models.User, error) {
	teacherID = strings.TrimSpace(teacherID)
	if teacherID == "" {
		return nil, gorm.ErrRecordNotFound
	}
	var teacher models.User
	allowedRoles := []string{auth.RoleGuruMapel, auth.RoleWaliKelas, auth.RoleKepsek, auth.LegacyRoleGuru}
	teacherQuery := db.Where("id = ? AND role IN (?)", teacherID, allowedRoles)
	if schoolID != nil {
		teacherQuery = teacherQuery.Where("school_id = ?", *schoolID)
	}
	if err := teacherQuery.First(&teacher).Error(); err != nil {
		return nil, err
	}
	return &teacher, nil
}

func loadBookTeacher(db database.Database, book *models.Book, schoolID *string) {
	if book == nil || book.TeacherID == nil {
		return
	}
	teacherID := strings.TrimSpace(*book.TeacherID)
	if teacherID == "" {
		book.TeacherID = nil
		return
	}
	effectiveSchoolID := schoolID
	if effectiveSchoolID == nil {
		effectiveSchoolID = book.SchoolID
	}
	var teacher models.User
	teacherQuery := db.Where("id = ?", teacherID)
	if effectiveSchoolID != nil {
		teacherQuery = teacherQuery.Where("school_id = ?", *effectiveSchoolID)
	}
	if err := teacherQuery.First(&teacher).Error(); err == nil {
		teacher.Password = ""
		book.Teacher = &teacher
	}
}

var subjectCategories = map[string]bool{
	"foundation_element": true, "graduate_profile": true, "kokurikuler": true,
	"ppra": true, "pai": true, "local_content": true, "extracurricular": true,
}

var subjectNodeTypes = map[string]bool{
	"subject": true, "element": true, "learning_outcome": true,
	"learning_objective": true, "indicator": true, "program": true,
}

func normalizeSubjectMetadata(input *subjectPayload) string {
	return normalizeSubjectMetadataForJenjang(input, "")
}

func normalizeSubjectMetadataForJenjang(input *subjectPayload, schoolJenjang string) string {
	input.Code = strings.TrimSpace(input.Code)
	input.Category = strings.TrimSpace(input.Category)
	input.NodeType = strings.TrimSpace(input.NodeType)
	input.Phase = strings.TrimSpace(input.Phase)
	input.SubjectGroup = strings.ToLower(strings.TrimSpace(input.SubjectGroup))
	if input.Category == "" {
		input.Category = "foundation_element"
	}
	categoryLower := strings.ToLower(input.Category)
	switch categoryLower {
	case "cp-agama", "cp-jatidiri", "cp-literasi", "intikurikulum", "fase_pondasi", "elemen_fase_pondasi":
		input.Category = "foundation_element"
	case "p5", "projek":
		input.Category = "kokurikuler"
	case "ekstrakurikuler":
		input.Category = "extracurricular"
	default:
		input.Category = categoryLower
	}
	if input.NodeType == "" {
		input.NodeType = "subject"
	}
	if input.SubjectGroup == "" {
		switch input.Category {
		case "local_content":
			input.SubjectGroup = models.SubjectGroupMuatanLokal
		case "kokurikuler":
			input.SubjectGroup = models.SubjectGroupKokurikuler
		case "extracurricular":
			input.SubjectGroup = models.SubjectGroupEkstrakurikuler
		default:
			input.SubjectGroup = models.SubjectGroupWajib
		}
	}
	if !models.IsValidSubjectGroup(input.SubjectGroup) {
		return "invalid subject_group"
	}

	if input.Jenjang != nil {
		normJ := models.NormalizeJenjang(*input.Jenjang)
		if normJ == "" {
			input.Jenjang = nil
		} else if !models.IsValidJenjang(normJ) {
			return "invalid subject jenjang"
		} else {
			input.Jenjang = &normJ
		}
	}
	effectiveJenjang := models.NormalizeJenjang(schoolJenjang)
	if input.Jenjang != nil && *input.Jenjang != "" {
		effectiveJenjang = *input.Jenjang
	}

	if input.Phase == "" {
		if models.IsValidJenjang(effectiveJenjang) {
			fases := models.SupportedFases(effectiveJenjang)
			if len(fases) > 0 {
				input.Phase = fases[0]
			}
		} else {
			input.Phase = "pondasi"
		}
	} else {
		input.Phase = models.NormalizeFase(input.Phase)
	}
	if !subjectCategories[input.Category] {
		return "invalid subject category"
	}
	if !subjectNodeTypes[input.NodeType] {
		return "invalid subject node_type"
	}
	return ""
}

func buildSubjectResponse(book models.Book) subjectResponse {
	sg := book.SubjectGroup
	if sg == "" {
		sg = models.SubjectGroupWajib
	}
	resp := subjectResponse{
		ID:                book.ID,
		Name:              book.Title,
		Title:             book.Title,
		ParentID:          book.ParentID,
		ReferenceID:       book.ReferenceID,
		TeacherID:         book.TeacherID,
		Teacher:           book.Teacher,
		SchoolID:          book.SchoolID,
		School:            book.School,
		AssessmentTypeID:  book.AssessmentTypeID,
		AssessmentType:    book.AssessmentType,
		Code:              book.Code,
		Category:          book.Category,
		NodeType:          book.NodeType,
		OrderNo:           book.OrderNo,
		Semester:          book.Semester,
		Phase:             book.Phase,
		SubjectGroup:      sg,
		Jenjang:           book.Jenjang,
		ReportVisible:     book.ReportVisible,
		NarrativeTemplate: book.NarrativeTemplate,
		CreatedAt:         book.CreatedAt,
		UpdatedAt:         book.UpdatedAt,
	}
	if len(book.Children) > 0 {
		resp.Children = make([]subjectResponse, 0, len(book.Children))
		for _, child := range book.Children {
			resp.Children = append(resp.Children, buildSubjectResponse(child))
		}
	}
	return resp
}

func (r *bookRepository) FindSubjects(c *gin.Context) {
	schoolID, _, ok := requireTenant(c)
	if !ok {
		return
	}
	offset, limit, ok := parsePagination(c)
	if !ok {
		return
	}

	query := r.DB.Model(&models.Book{})
	if schoolID != nil {
		query = query.Where("school_id = ?", *schoolID)
	}
	if teacherID := strings.TrimSpace(c.Query("teacher_id")); teacherID != "" {
		query = query.Where("teacher_id = ?", teacherID)
	}
	if q := c.Query("q"); q != "" {
		query = query.Where("title ILIKE ?", "%"+q+"%")
	}
	if category := c.Query("category"); category != "" {
		query = query.Where("category = ?", category)
	}
	if nodeType := c.Query("node_type"); nodeType != "" {
		query = query.Where("node_type = ?", nodeType)
	}
	if subjectGroup := strings.TrimSpace(c.Query("subject_group")); subjectGroup != "" {
		query = query.Where("subject_group = ?", strings.ToLower(subjectGroup))
	}
	if phase := strings.TrimSpace(c.Query("phase")); phase != "" {
		query = query.Where("phase = ?", models.NormalizeFase(phase))
	} else if fase := strings.TrimSpace(c.Query("fase")); fase != "" {
		query = query.Where("phase = ?", models.NormalizeFase(fase))
	}
	if semester := c.Query("semester"); semester != "" {
		query = query.Where("semester IN (0, ?)", semester)
	}
	if visible := c.Query("report_visible"); visible == "true" {
		query = query.Where("report_visible = ?", true)
	}

	// Parent-child filters
	if parentID := c.Query("parent_id"); parentID != "" {
		query = query.Where("parent_id = ?", parentID)
	}
	if c.Query("roots_only") == "true" {
		query = query.Where("parent_id IS NULL")
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to count subjects"})
		return
	}

	// CATATAN: jangan Preload("School") di sini. Setiap baris Book akan
	// menyertakan School lengkap (logo & stamp base64) sehingga respons bisa
	// mencapai ratusan MB. Frontend sudah punya fallback: memakai school_id
	// lalu mencocokkan dengan daftar /schools. Detail satu mapel tetap memuat
	// School lewat FindSubject.
	var books []models.Book
	if err := query.Preload("AssessmentType").Preload("Children", orderedSubjects).Preload("Children.Children", orderedSubjects).Preload("Children.Children.Children", orderedSubjects).Preload("Children.Children.Children.Children", orderedSubjects).Preload("Children.AssessmentType").Offset(offset).Limit(limit).Order("order_no asc, created_at asc, title asc").Find(&books).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch subjects"})
		return
	}

	for i := range books {
		loadBookTeacher(r.DB, &books[i], schoolID)
		// Also load teacher for children
		for j := range books[i].Children {
			loadBookTeacher(r.DB, &books[i].Children[j], schoolID)
		}
	}

	items := make([]subjectResponse, 0, len(books))
	for _, book := range books {
		items = append(items, buildSubjectResponse(book))
	}

	c.JSON(http.StatusOK, gin.H{"data": items, "meta": gin.H{"offset": offset, "limit": limit, "total": total, "count": len(items)}})
}

func orderedSubjects(db *gorm.DB) *gorm.DB {
	return db.Order("order_no asc, created_at asc, title asc")
}

func (r *bookRepository) CreateSubject(c *gin.Context) {
	var input subjectPayload
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	name := input.Name
	if name == "" {
		name = input.Title
	}
	if name == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "name is required"})
		return
	}
	schoolID, _, ok := resolveWriteSchoolID(c, input.SchoolID)
	if !ok {
		return
	}

	input.ParentID = normalizeOptionalID(input.ParentID)
	input.ReferenceID = normalizeOptionalID(input.ReferenceID)
	input.TeacherID = normalizeOptionalID(input.TeacherID)
	input.AssessmentTypeID = normalizeOptionalID(input.AssessmentTypeID)

	inheritedAuthor := ""
	// Validate parent_id if provided
	if input.ParentID != nil {
		var parent models.Book
		parentQuery := r.DB.Where("id = ?", *input.ParentID)
		if schoolID != nil {
			parentQuery = parentQuery.Where("school_id = ?", *schoolID)
		}
		if err := parentQuery.First(&parent).Error(); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "parent subject not found"})
			return
		}
		// Metadata yang tidak diberikan secara eksplisit diwariskan dari induk.
		if input.Category == "" {
			input.Category = parent.Category
		}
		// Hanya wariskan teacher_id saat field tidak dikirim di JSON dan guru
		// induk valid pada sekolah yang sama; abaikan jika yatim/lintas sekolah.
		if !input.teacherIDProvided && input.TeacherID == nil {
			if parentTeacherID := normalizeOptionalID(parent.TeacherID); parentTeacherID != nil {
				if teacher, err := lookupValidGuru(r.DB, *parentTeacherID, schoolID); err == nil {
					input.TeacherID = parentTeacherID
					inheritedAuthor = teacher.Username
				}
			}
		}
		if input.AssessmentTypeID == nil {
			input.AssessmentTypeID = normalizeOptionalID(parent.AssessmentTypeID)
		}
	}
	// Normalisasi dilakukan setelah pewarisan agar kategori kosong tidak
	// terisi nilai default sebelum sempat diwariskan dari induk.
	schoolJenjang := lookupSchoolJenjang(r.DB, schoolID)
	if metadataErr := normalizeSubjectMetadataForJenjang(&input, schoolJenjang); metadataErr != "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": metadataErr})
		return
	}

	author := "-"
	if input.TeacherID != nil {
		if inheritedAuthor != "" {
			author = inheritedAuthor
		} else {
			teacher, err := lookupValidGuru(r.DB, *input.TeacherID, schoolID)
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "teacher not found"})
				return
			}
			author = teacher.Username
		}
	}

	// Validate reference_id if provided
	if input.ReferenceID != nil {
		var ref models.Book
		refQuery := r.DB.Where("id = ?", *input.ReferenceID)
		if schoolID != nil {
			refQuery = refQuery.Where("school_id = ?", *schoolID)
		}
		if err := refQuery.First(&ref).Error(); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "reference subject not found"})
			return
		}
	}

	assessmentTypeID := input.AssessmentTypeID

	reportVisible := true
	if input.ReportVisible != nil {
		reportVisible = *input.ReportVisible
	}

	// When the client does not supply an explicit order_no (e.g. subjects and
	// sub-elements created through the web modal), place the new sibling at the
	// end of its parent's list. Scoping by school_id and parent_id keeps the
	// sequence isolated per tenant and per sibling group.
	if input.OrderNo <= 0 {
		var maxOrder int
		sibQuery := r.DB.Model(&models.Book{})
		if schoolID != nil {
			sibQuery = sibQuery.Where("school_id = ?", *schoolID)
		}
		if input.ParentID != nil {
			sibQuery = sibQuery.Where("parent_id = ?", *input.ParentID)
		} else {
			sibQuery = sibQuery.Where("parent_id IS NULL")
		}
		_ = sibQuery.Select("COALESCE(MAX(order_no), 0)").Scan(&maxOrder).Error
		input.OrderNo = maxOrder + 1
	}

	book := models.Book{Title: name, Author: author, SchoolID: schoolID, ParentID: input.ParentID, ReferenceID: input.ReferenceID, TeacherID: input.TeacherID, AssessmentTypeID: assessmentTypeID, Code: input.Code, Category: input.Category, NodeType: input.NodeType, OrderNo: input.OrderNo, Semester: input.Semester, Phase: input.Phase, SubjectGroup: input.SubjectGroup, Jenjang: input.Jenjang, ReportVisible: reportVisible, NarrativeTemplate: input.NarrativeTemplate}
	if err := r.DB.Create(&book).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create subject"})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"data": buildSubjectResponse(book)})
}

func (r *bookRepository) FindSubject(c *gin.Context) {
	schoolID, _, ok := requireTenant(c)
	if !ok {
		return
	}
	var book models.Book
	if err := whereByIDOrUUID(r.DB, c.Param("id"), schoolID).Preload("School").Preload("AssessmentType").Preload("Children").Preload("Children.School").Preload("Children.AssessmentType").First(&book).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "subject not found"})
		return
	}
	loadBookTeacher(r.DB, &book, schoolID)
	for j := range book.Children {
		loadBookTeacher(r.DB, &book.Children[j], schoolID)
	}
	c.JSON(http.StatusOK, gin.H{"data": buildSubjectResponse(book)})
}

// cascadeAssessmentTypeToDescendants mewariskan assessment_type_id dari sebuah
// elemen induk ke seluruh turunannya (sub-elemen dan TP). Tanpa cascade ini,
// leaf menyimpan skala lama sehingga validasi nilai menolak opsi yang sesuai
// dengan skala yang baru dipilih pada induk (mis. BT/MT/ST vs BB/MB/BSH/BSB).
func cascadeAssessmentTypeToDescendants(db database.Database, rootID string, assessmentTypeID *string) error {
	query := `
	WITH RECURSIVE tree AS (
		SELECT id FROM books WHERE parent_id = ? AND deleted_at IS NULL
		UNION ALL
		SELECT b.id FROM books b JOIN tree t ON b.parent_id = t.id WHERE b.deleted_at IS NULL
	)
	UPDATE books SET assessment_type_id = ?, updated_at = NOW() WHERE deleted_at IS NULL AND id IN (SELECT id FROM tree)
	`
	return db.Model(&models.Book{}).Exec(query, rootID, assessmentTypeID).Error
}

func (r *bookRepository) UpdateSubject(c *gin.Context) {
	var input subjectPayload
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	name := input.Name
	if name == "" {
		name = input.Title
	}
	if name == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "name is required"})
		return
	}
	schoolID, _, ok := resolveWriteSchoolID(c, input.SchoolID)
	if !ok {
		return
	}
	input.ParentID = normalizeOptionalID(input.ParentID)
	input.ReferenceID = normalizeOptionalID(input.ReferenceID)
	input.TeacherID = normalizeOptionalID(input.TeacherID)
	input.AssessmentTypeID = normalizeOptionalID(input.AssessmentTypeID)

	var book models.Book
	if err := whereByIDOrUUID(r.DB, c.Param("id"), schoolID).First(&book).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "subject not found"})
		return
	}

	// Validate parent_id if provided
	if input.ParentID != nil {
		if *input.ParentID == book.ID {
			c.JSON(http.StatusBadRequest, gin.H{"error": "subject cannot be its own parent"})
			return
		}
		var parent models.Book
		parentQuery := r.DB.Where("id = ?", *input.ParentID)
		if schoolID != nil {
			parentQuery = parentQuery.Where("school_id = ?", *schoolID)
		}
		if err := parentQuery.First(&parent).Error(); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "parent subject not found"})
			return
		}
		ancestor := parent
		for ancestor.ParentID != nil && *ancestor.ParentID != "" {
			if *ancestor.ParentID == book.ID {
				c.JSON(http.StatusBadRequest, gin.H{"error": "subject parent would create a cycle"})
				return
			}
			var next models.Book
			nextQuery := r.DB.Where("id = ?", *ancestor.ParentID)
			if schoolID != nil {
				nextQuery = nextQuery.Where("school_id = ?", *schoolID)
			}
			if err := nextQuery.First(&next).Error(); err != nil {
				break
			}
			ancestor = next
		}
		// Metadata yang tidak diberikan secara eksplisit diwariskan dari induk.
		// teacher_id TIDAK diwariskan ulang pada update agar penghapusan guru
		// pada anak tidak tertimpa secara diam-diam.
		if input.Category == "" {
			input.Category = parent.Category
		}
		if input.AssessmentTypeID == nil {
			input.AssessmentTypeID = normalizeOptionalID(parent.AssessmentTypeID)
		}
	}
	// Normalisasi dilakukan setelah pewarisan agar kategori kosong tidak
	// terisi nilai default sebelum sempat diwariskan dari induk.
	if input.SubjectGroup == "" {
		input.SubjectGroup = book.SubjectGroup
	}
	if input.Jenjang == nil {
		input.Jenjang = book.Jenjang
	}
	schoolJenjang := lookupSchoolJenjang(r.DB, schoolID)
	if metadataErr := normalizeSubjectMetadataForJenjang(&input, schoolJenjang); metadataErr != "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": metadataErr})
		return
	}

	if input.TeacherID != nil {
		teacher, err := lookupValidGuru(r.DB, *input.TeacherID, schoolID)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "teacher not found"})
			return
		}
		book.Author = teacher.Username
	} else {
		book.Author = "-"
	}

	// Validate reference_id if provided
	if input.ReferenceID != nil {
		if *input.ReferenceID == book.ID {
			c.JSON(http.StatusBadRequest, gin.H{"error": "subject cannot reference itself"})
			return
		}
		var ref models.Book
		refQuery := r.DB.Where("id = ?", *input.ReferenceID)
		if schoolID != nil {
			refQuery = refQuery.Where("school_id = ?", *schoolID)
		}
		if err := refQuery.First(&ref).Error(); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "reference subject not found"})
			return
		}
	}

	assessmentTypeID := input.AssessmentTypeID

	// Deteksi perubahan tipe penilaian sebelum baris induk ditimpa.
	assessmentTypeChanged := (assessmentTypeID == nil) != (book.AssessmentTypeID == nil)
	if !assessmentTypeChanged && assessmentTypeID != nil && book.AssessmentTypeID != nil {
		assessmentTypeChanged = *assessmentTypeID != *book.AssessmentTypeID
	}

	reportVisible := book.ReportVisible
	if input.ReportVisible != nil {
		reportVisible = *input.ReportVisible
	}
	var teacherIDUpdate interface{}
	if input.TeacherID != nil {
		teacherIDUpdate = *input.TeacherID
	}
	updates := map[string]interface{}{"title": name, "author": book.Author, "school_id": schoolID, "parent_id": input.ParentID, "reference_id": input.ReferenceID, "teacher_id": teacherIDUpdate, "assessment_type_id": assessmentTypeID, "code": input.Code, "category": input.Category, "node_type": input.NodeType, "order_no": input.OrderNo, "semester": input.Semester, "phase": input.Phase, "subject_group": input.SubjectGroup, "jenjang": input.Jenjang, "report_visible": reportVisible, "narrative_template": input.NarrativeTemplate}
	if err := r.DB.Model(&book).Updates(updates).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update subject"})
		return
	}
	// Skala penilaian elemen induk berlaku untuk semua keturunannya.
	if assessmentTypeChanged {
		if err := cascadeAssessmentTypeToDescendants(r.DB, book.ID, assessmentTypeID); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to cascade assessment type to children"})
			return
		}
	}
	if err := whereByIDOrUUID(r.DB, book.ID, schoolID).Preload("School").Preload("AssessmentType").Preload("Children").First(&book).Error(); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to reload updated subject"})
		return
	}
	loadBookTeacher(r.DB, &book, schoolID)
	for j := range book.Children {
		loadBookTeacher(r.DB, &book.Children[j], schoolID)
	}
	c.JSON(http.StatusOK, gin.H{"data": buildSubjectResponse(book)})
}

func (r *bookRepository) DeleteSubject(c *gin.Context) {
	schoolID, _, ok := requireTenant(c)
	if !ok {
		return
	}

	subjectID := strings.TrimSpace(c.Param("id"))
	if !isValidUUID(subjectID) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid subject id"})
		return
	}

	var book models.Book
	if err := whereByIDOrUUID(r.DB, subjectID, schoolID).First(&book).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "subject not found"})
		return
	}

	effectiveSchoolID := schoolID
	if effectiveSchoolID == nil {
		effectiveSchoolID = book.SchoolID
	}

	err := r.DB.Transaction(func(tx database.Database) error {
		var schoolBooks []models.Book
		bookListQ := tx.Where("1 = 1")
		if effectiveSchoolID != nil && strings.TrimSpace(*effectiveSchoolID) != "" {
			bookListQ = bookListQ.Where("school_id = ?", strings.TrimSpace(*effectiveSchoolID))
		} else {
			bookListQ = bookListQ.Where("school_id IS NULL")
		}
		if err := bookListQ.Find(&schoolBooks).Error; err != nil {
			return err
		}

		tree := buildSchoolBookTree(schoolBooks)
		subtreeSet := map[string]bool{book.ID: true}
		subtreeIDs := []string{book.ID}
		queue := []string{book.ID}
		for len(queue) > 0 {
			cur := queue[0]
			queue = queue[1:]
			for _, child := range tree.childrenByParentID[cur] {
				if subtreeSet[child.ID] {
					continue
				}
				subtreeSet[child.ID] = true
				subtreeIDs = append(subtreeIDs, child.ID)
				queue = append(queue, child.ID)
			}
		}

		// 1. Soft-delete narrative mappings referencing any deleted node.
		mapDelQ := tx.Where("subject_id IN ?", subtreeIDs)
		if effectiveSchoolID != nil && strings.TrimSpace(*effectiveSchoolID) != "" {
			mapDelQ = mapDelQ.Where("school_id = ?", strings.TrimSpace(*effectiveSchoolID))
		}
		if err := mapDelQ.Delete(&models.BookNarrativeMapping{}).Error; err != nil {
			return err
		}

		// 2. Find assessment groups referencing any deleted node, soft-delete their
		//    links, then prune any resulting 0-leaf orphan container rows.
		var affectedGroupIDs []string
		agsScopeQ := tx.Model(&models.AssessmentGroupSubject{}).
			Where("assessment_group_subjects.book_id IN ?", subtreeIDs)
		if effectiveSchoolID != nil && strings.TrimSpace(*effectiveSchoolID) != "" {
			agsScopeQ = agsScopeQ.
				Joins("JOIN assessment_groups ag ON ag.id = assessment_group_subjects.assessment_group_id AND ag.deleted_at IS NULL").
				Where("ag.school_id = ?", strings.TrimSpace(*effectiveSchoolID))
		}
		if err := agsScopeQ.Pluck("DISTINCT assessment_group_subjects.assessment_group_id", &affectedGroupIDs).Error; err != nil {
			return err
		}

		if len(affectedGroupIDs) > 0 {
			if err := tx.Where("book_id IN ? AND assessment_group_id IN ?", subtreeIDs, affectedGroupIDs).Delete(&models.AssessmentGroupSubject{}).Error; err != nil {
				return err
			}
			remainingBooks := make([]models.Book, 0, len(schoolBooks))
			for _, sb := range schoolBooks {
				if !subtreeSet[sb.ID] {
					remainingBooks = append(remainingBooks, sb)
				}
			}
			remainingTree := buildSchoolBookTree(remainingBooks)

			var remainingGroupSubjects []models.AssessmentGroupSubject
			if err := tx.Where("assessment_group_id IN ?", affectedGroupIDs).Find(&remainingGroupSubjects).Error; err != nil {
				return err
			}
			byGroup := make(map[string][]models.AssessmentGroupSubject, len(affectedGroupIDs))
			for _, ags := range remainingGroupSubjects {
				byGroup[ags.AssessmentGroupID] = append(byGroup[ags.AssessmentGroupID], ags)
			}
			var orphanRowIDs []string
			for _, gid := range affectedGroupIDs {
				rows := byGroup[gid]
				if len(rows) == 0 {
					continue
				}
				// Keep ONLY rows whose BookID was already a leaf before deletion
				// (and survived in remainingTree), plus their ancestors in remainingTree.
				// Any container (!tree.isLeaf) with 0 surviving pre-deletion leaves
				// (e.g. both SE1 and E1 in E1 -> SE1 -> TP1 when TP1 is deleted) is pruned.
				keepBookIDs := make(map[string]bool, len(rows))
				for _, rItem := range rows {
					bid := strings.TrimSpace(rItem.BookID)
					if bid == "" {
						continue
					}
					if _, exists := remainingTree.booksByID[bid]; !exists {
						continue
					}
					if !tree.isLeaf(bid) {
						continue
					}
					keepBookIDs[bid] = true
					visited := map[string]bool{bid: true}
					current := remainingTree.booksByID[bid]
					for current.ParentID != nil {
						parentID := strings.TrimSpace(*current.ParentID)
						if parentID == "" || visited[parentID] {
							break
						}
						visited[parentID] = true
						parent, ok := remainingTree.booksByID[parentID]
						if !ok {
							break
						}
						keepBookIDs[parentID] = true
						current = parent
					}
				}
				for _, rItem := range rows {
					if !keepBookIDs[strings.TrimSpace(rItem.BookID)] {
						orphanRowIDs = append(orphanRowIDs, rItem.ID)
					}
				}
			}
			if len(orphanRowIDs) > 0 {
				if err := tx.Where("id IN ?", orphanRowIDs).Delete(&models.AssessmentGroupSubject{}).Error; err != nil {
					return err
				}
			}
		}

		// 3. Soft-delete the target subject and its entire non-deleted descendant subtree.
		//    Historical grades, student_evidences, and development_narratives remain
		//    intact in DB (excluded via active books scoping).
		bookDelQ := tx.Where("id IN ?", subtreeIDs)
		if effectiveSchoolID != nil && strings.TrimSpace(*effectiveSchoolID) != "" {
			bookDelQ = bookDelQ.Where("school_id = ?", strings.TrimSpace(*effectiveSchoolID))
		}
		delRes := bookDelQ.Delete(&models.Book{})
		if delRes.Error != nil {
			return delRes.Error
		}
		if delRes.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}

		// 4. Write audit log inside the same transaction.
		return writeAuditLogChecked(tx, c, models.AuditLog{
			SchoolID:   effectiveSchoolID,
			Action:     "subject_deleted",
			EntityType: "book",
			EntityID:   book.ID,
			BeforeJSON: auditJSON(map[string]any{
				"id":            book.ID,
				"title":         book.Title,
				"code":          book.Code,
				"node_type":     book.NodeType,
				"subtree_count": len(subtreeIDs),
				"subtree_ids":   subtreeIDs,
			}),
		})
	})
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "subject not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete subject"})
		return
	}

	c.Status(http.StatusNoContent)
}

type reorderSubjectsPayload struct {
	ParentID   *string  `json:"parent_id"`
	OrderedIDs []string `json:"ordered_ids"`
	SchoolID   *string  `json:"school_id"`
}

var errReorderInvalidSubjects = errors.New("one or more subjects not found in school or parent scope")

func (r *bookRepository) ReorderSubjects(c *gin.Context) {
	var input reorderSubjectsPayload
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	schoolID, _, ok := resolveWriteSchoolID(c, input.SchoolID)
	if !ok {
		return
	}
	if schoolID == nil || strings.TrimSpace(*schoolID) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "school_id is required"})
		return
	}
	effectiveSchoolID := strings.TrimSpace(*schoolID)

	input.ParentID = normalizeOptionalID(input.ParentID)
	if input.ParentID != nil && !isValidUUID(*input.ParentID) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid parent_id"})
		return
	}

	if len(input.OrderedIDs) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ordered_ids must not be empty"})
		return
	}
	orderedIDs := make([]string, 0, len(input.OrderedIDs))
	seen := make(map[string]bool, len(input.OrderedIDs))
	for _, rawID := range input.OrderedIDs {
		id := strings.TrimSpace(rawID)
		if !isValidUUID(id) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "ordered_ids contains invalid UUID"})
			return
		}
		if seen[id] {
			c.JSON(http.StatusBadRequest, gin.H{"error": "ordered_ids contains duplicate IDs"})
			return
		}
		seen[id] = true
		orderedIDs = append(orderedIDs, id)
	}

	err := r.DB.Transaction(func(tx database.Database) error {
		var found []models.Book
		q := tx.Where("id IN ? AND school_id = ?", orderedIDs, effectiveSchoolID)
		if input.ParentID != nil {
			q = q.Where("parent_id = ?", *input.ParentID)
		} else {
			q = q.Where("parent_id IS NULL")
		}
		if err := q.Find(&found).Error; err != nil {
			return err
		}
		if len(found) != len(orderedIDs) {
			return errReorderInvalidSubjects
		}

		for idx, id := range orderedIDs {
			res := tx.Model(&models.Book{}).
				Where("id = ? AND school_id = ?", id, effectiveSchoolID).
				Updates(map[string]interface{}{"order_no": idx + 1})
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected == 0 {
				return errReorderInvalidSubjects
			}
		}

		entityID := effectiveSchoolID
		if input.ParentID != nil {
			entityID = *input.ParentID
		}
		beforeOrders := make(map[string]int, len(found))
		for _, b := range found {
			beforeOrders[b.ID] = b.OrderNo
		}
		afterOrders := make([]map[string]any, 0, len(orderedIDs))
		for idx, id := range orderedIDs {
			afterOrders = append(afterOrders, map[string]any{
				"id":       id,
				"order_no": idx + 1,
			})
		}
		return writeAuditLogChecked(tx, c, models.AuditLog{
			SchoolID:   &effectiveSchoolID,
			Action:     "subjects_reordered",
			EntityType: "book",
			EntityID:   entityID,
			BeforeJSON: auditJSON(map[string]any{"parent_id": input.ParentID, "orders": beforeOrders}),
			AfterJSON:  auditJSON(map[string]any{"parent_id": input.ParentID, "ordered_ids": orderedIDs, "orders": afterOrders}),
		})
	})
	if err != nil {
		if errors.Is(err, errReorderInvalidSubjects) {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to reorder subjects"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": gin.H{"updated_count": len(orderedIDs)}})
}
