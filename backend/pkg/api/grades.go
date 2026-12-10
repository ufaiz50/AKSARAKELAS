package api

import (
	"context"
	"encoding/json"
	"fmt"
	"golang-rest-api-template/pkg/auth"
	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/models"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

type GradeRepository interface {
	FindGrades(c *gin.Context)
	CreateGrade(c *gin.Context)
	UpdateGrade(c *gin.Context)
	DeleteGrade(c *gin.Context)
	GenerateGrades(c *gin.Context)
	BulkUpdateGrades(c *gin.Context)
	GradeCompleteness(c *gin.Context)
}

func ensureGradeEditable(db database.Database, schoolID *string, studentID, academicYear string, semester int) error {
	var report models.ReportCard
	if schoolID != nil && strings.TrimSpace(*schoolID) != "" {
		if err := db.Where("school_id = ? AND student_id = ? AND academic_year = ? AND semester = ? AND status = ?", *schoolID, studentID, academicYear, semester, models.ReportCardFinalized).First(&report).Error(); err == nil {
			return fmt.Errorf("report card is finalized; grades are locked")
		}
		return nil
	}
	if err := db.Where("student_id = ? AND academic_year = ? AND semester = ? AND status = ?", studentID, academicYear, semester, models.ReportCardFinalized).First(&report).Error(); err == nil {
		return fmt.Errorf("report card is finalized; grades are locked")
	}
	return nil
}

// isAcademicYearActive memastikan tahun ajaran milik sekolah masih aktif.
// Penilaian hanya boleh diubah pada tahun ajaran aktif. Bila informasi tenant
// atau tahun ajaran tidak tersedia, pemeriksaan dilewati (kompatibilitas data
// lama) dan dianggap aktif.
func isAcademicYearActive(db database.Database, schoolID *string, academicYear string) bool {
	if schoolID == nil || academicYear == "" {
		return true
	}
	var count int64
	if err := db.Model(&models.AcademicYear{}).Where("school_id = ? AND year = ? AND is_active = ?", *schoolID, academicYear, true).Count(&count).Error; err != nil || count == 0 {
		return false
	}
	return true
}

// resolveAssessmentTypeForBook mencari assessment type yang berlaku untuk
// sebuah book. Elemen induk teratas (root) adalah otoritas skala penilaian
// untuk seluruh subtree: turunan yang assessment_type_id -nya kosong atau
// masih menyimpan skala lama mewarisi tipe root tersebut. Bila root tidak
// memiliki tipe, fungsi jatuh kembali ke tipe eksplisit terdekat di rantai
// leluhur (kompatibilitas dengan data lama). Mengembalikan nil bila tidak ada
// tipe penilaian (nilai bebas).
func resolveAssessmentTypeForBook(db database.Database, book models.Book) *models.AssessmentType {
	if db == nil {
		return nil
	}

	const maxDepth = 16
	visited := map[string]bool{}
	if book.ID != "" {
		visited[book.ID] = true
	}
	chain := []models.Book{book}
	root := book
	current := book
	for depth := 0; depth < maxDepth; depth++ {
		if current.ParentID == nil || strings.TrimSpace(*current.ParentID) == "" {
			break
		}
		parentID := strings.TrimSpace(*current.ParentID)
		if visited[parentID] {
			break // cycle guard
		}
		visited[parentID] = true
		var parent models.Book
		if err := db.Where("id = ?", parentID).First(&parent).Error(); err != nil {
			break
		}
		chain = append(chain, parent)
		root = parent
		current = parent
	}

	if root.AssessmentTypeID != nil && strings.TrimSpace(*root.AssessmentTypeID) != "" {
		if assessmentType := lookupAssessmentType(db, *root.AssessmentTypeID); assessmentType != nil {
			return assessmentType
		}
	}

	// Legacy fallback: nearest explicit type starting from the book itself.
	for i := range chain {
		assessmentTypeID := chain[i].AssessmentTypeID
		if assessmentTypeID != nil && strings.TrimSpace(*assessmentTypeID) != "" {
			if assessmentType := lookupAssessmentType(db, *assessmentTypeID); assessmentType != nil {
				return assessmentType
			}
		}
	}
	return nil
}

func lookupAssessmentType(db database.Database, assessmentTypeID string) *models.AssessmentType {
	var assessmentType models.AssessmentType
	if err := db.Where("id = ?", strings.TrimSpace(assessmentTypeID)).First(&assessmentType).Error(); err != nil {
		return nil
	}
	return &assessmentType
}

// validateScoreForBook memastikan final_score sesuai tipe penilaian book:
//   - select  : harus salah satu opsi (case-insensitive)
//   - number  : harus angka 0-100
//   - kosong  : selalu boleh (dipakai untuk mengosongkan nilai)
func validateScoreForBook(db database.Database, book models.Book, score string) error {
	score = strings.TrimSpace(score)
	if score == "" {
		return nil
	}

	if book.Category == "extracurricular" {
		value, err := strconv.ParseFloat(score, 64)
		if err != nil {
			return fmt.Errorf("final_score %q harus berupa angka", score)
		}
		if value < 0 || value > 100 {
			return fmt.Errorf("final_score %q harus berada di antara 0 dan 100", score)
		}
		return nil
	}

	assessmentType := resolveAssessmentTypeForBook(db, book)
	if assessmentType == nil {
		return nil
	}

	switch assessmentType.InputType {
	case "select":
		var options []string
		if err := json.Unmarshal([]byte(assessmentType.Options), &options); err != nil || len(options) == 0 {
			// Opsi tidak terbaca: jangan blokir pengisian nilai.
			return nil
		}
		for _, option := range options {
			if strings.EqualFold(strings.TrimSpace(option), score) {
				return nil
			}
		}
		return fmt.Errorf("final_score %q tidak termasuk opsi penilaian %q (%s)", score, assessmentType.Name, strings.Join(options, ", "))
	case "number":
		value, err := strconv.ParseFloat(score, 64)
		if err != nil {
			return fmt.Errorf("final_score %q harus berupa angka", score)
		}
		if value < 0 || value > 100 {
			return fmt.Errorf("final_score %q harus berada di antara 0 dan 100", score)
		}
	}
	return nil
}

type gradeRepository struct {
	DB  database.Database
	Ctx *context.Context
}

type gradeResponse struct {
	models.Grade
	SubjectID   string `json:"subject_id"`
	SubjectName string `json:"subject_name,omitempty"`
}

func NewGradeRepository(db database.Database, ctx *context.Context) *gradeRepository {
	return &gradeRepository{DB: db, Ctx: ctx}
}

// Removed computeFinalScore

func resolveTermBySemesterID(r *gradeRepository, schoolID *string, semesterID *string) (*models.Semester, *models.AcademicYear, error) {
	if semesterID == nil || *semesterID == "" {
		return nil, nil, nil
	}
	var sem models.Semester
	if err := r.DB.Where("id = ? AND school_id = ?", *semesterID, *schoolID).First(&sem).Error(); err != nil {
		return nil, nil, err
	}
	var ay models.AcademicYear
	if err := r.DB.Where("id = ? AND school_id = ?", sem.AcademicYearID, *schoolID).First(&ay).Error(); err != nil {
		return nil, nil, err
	}
	return &sem, &ay, nil
}

func (r *gradeRepository) FindGrades(c *gin.Context) {
	ctxDB := requestDB(r.DB, c)
	actor, ok := resolveActor(ctxDB, c)
	if !ok {
		return
	}
	schoolID := actor.SchoolID

	offset, limit, ok := parsePagination(c)
	if !ok {
		return
	}

	semester := c.Query("semester")
	academicYear := c.Query("academic_year")

	query := ctxDB.Model(&models.Grade{}).
		Joins("JOIN books b ON b.id = grades.book_id AND b.deleted_at IS NULL").
		Joins("JOIN students st ON st.id = grades.student_id AND st.deleted_at IS NULL")
	if schoolID != nil {
		query = query.Where("grades.school_id = ?", *schoolID)
	}

	if !auth.IsSchoolOversightRole(actor.Role) {
		allInSchool, scopedStudentIDs, err := ScopedStudentIDs(ctxDB, actor)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to resolve student scope"})
			return
		}
		if !allInSchool {
			if len(scopedStudentIDs) == 0 {
				c.JSON(http.StatusOK, gin.H{
					"data": []gradeResponse{},
					"meta": gin.H{
						"offset": offset,
						"limit":  limit,
						"total":  int64(0),
						"count":  0,
					},
				})
				return
			}
			query = query.Where("grades.student_id IN ?", scopedStudentIDs)
		}
	}

	if classID := strings.TrimSpace(c.Query("class_id")); classID != "" {
		classStudentIDs, classAllowed, err := resolveClassStudentIDs(ctxDB, schoolID, classID, academicYear, semester)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to resolve class students"})
			return
		}
		if !classAllowed || len(classStudentIDs) == 0 {
			c.JSON(http.StatusOK, gin.H{
				"data": []gradeResponse{},
				"meta": gin.H{
					"offset": offset,
					"limit":  limit,
					"total":  int64(0),
					"count":  0,
				},
			})
			return
		}
		query = query.Where("grades.student_id IN ?", classStudentIDs)
	}

	if studentID := c.Query("student_id"); studentID != "" {
		resolvedStudentID, err := resolveStudentID(ctxDB, schoolID, studentID)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		query = query.Where("grades.student_id = ?", resolvedStudentID)
	}
	if semester != "" {
		query = query.Where("grades.semester = ?", semester)
	}
	if academicYear != "" {
		query = query.Where("grades.academic_year = ?", academicYear)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to count grades"})
		return
	}

	var grades []models.Grade
	if err := query.Select("grades.*").Offset(offset).Limit(limit).Order("grades.book_id asc").Find(&grades).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch grades"})
		return
	}

	bookTitleByID := make(map[string]string, len(grades))
	if len(grades) > 0 {
		seenBookIDs := make(map[string]struct{}, len(grades))
		bookIDs := make([]string, 0, len(grades))
		for _, grade := range grades {
			if grade.BookID == "" {
				continue
			}
			if _, exists := seenBookIDs[grade.BookID]; !exists {
				seenBookIDs[grade.BookID] = struct{}{}
				bookIDs = append(bookIDs, grade.BookID)
			}
		}
		if len(bookIDs) > 0 {
			var books []models.Book
			bookQuery := ctxDB.Model(&models.Book{}).Select("id, title").Where("id IN ?", bookIDs)
			if schoolID != nil {
				bookQuery = bookQuery.Where("school_id = ?", *schoolID)
			}
			if err := bookQuery.Find(&books).Error; err == nil {
				for _, book := range books {
					bookTitleByID[book.ID] = book.Title
				}
			}
		}
	}

	responses := make([]gradeResponse, 0, len(grades))
	for _, grade := range grades {
		responses = append(responses, gradeResponse{
			Grade:       grade,
			SubjectID:   grade.BookID,
			SubjectName: bookTitleByID[grade.BookID],
		})
	}

	c.JSON(http.StatusOK, gin.H{
		"data": responses,
		"meta": gin.H{
			"offset": offset,
			"limit":  limit,
			"total":  total,
			"count":  len(responses),
		},
	})
}

func (r *gradeRepository) CreateGrade(c *gin.Context) {
	var input models.CreateGrade
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	schoolID, _, ok := resolveWriteSchoolID(c, input.SchoolID)
	if !ok {
		return
	}

	var student models.Student
	if err := r.DB.Where("id = ? AND school_id = ?", input.StudentID, *schoolID).First(&student).Error(); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "student not found"})
		return
	}

	var book models.Book
	if err := r.DB.Where("id = ? AND school_id = ?", input.BookID, *schoolID).First(&book).Error(); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "subject/book not found"})
		return
	}

	if err := validateScoreForBook(r.DB, book, input.FinalScore); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	sem, ay, err := resolveTermBySemesterID(r, schoolID, input.SemesterID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid semester_id"})
		return
	}
	if sem != nil && ay != nil {
		input.Semester = sem.OrderNo
		input.AcademicYear = ay.Year
	}

	classID := resolveStudentActiveClassID(r.DB, schoolID, input.StudentID, input.EnrollmentID, input.AcademicYear, input.Semester)
	if !requireGradeSubjectWrite(r.DB, c, classID, input.BookID) {
		return
	}

	if err := ensureGradeEditable(r.DB, schoolID, input.StudentID, input.AcademicYear, input.Semester); err != nil {
		c.JSON(http.StatusLocked, gin.H{"error": err.Error()})
		return
	}
	if !isAcademicYearActive(r.DB, schoolID, input.AcademicYear) {
		c.JSON(http.StatusForbidden, gin.H{"error": "tahun ajaran " + input.AcademicYear + " tidak aktif; penilaian hanya dapat diubah pada tahun ajaran aktif"})
		return
	}

	grade := models.Grade{
		SchoolID:     schoolID,
		SemesterID:   input.SemesterID,
		EnrollmentID: input.EnrollmentID,
		StudentID:    input.StudentID,
		BookID:       input.BookID,
		Semester:     input.Semester,
		AcademicYear: input.AcademicYear,
		FinalScore:   input.FinalScore,
		Notes:        input.Notes,
	}

	enrollment, err := resolveEnrollmentForTerm(r.DB, schoolID, input.EnrollmentID, input.StudentID, input.AcademicYear, input.Semester)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if strings.TrimSpace(enrollment.ClassID) != "" && strings.TrimSpace(enrollment.ClassID) != classID {
		if !requireGradeSubjectWrite(r.DB, c, enrollment.ClassID, input.BookID) {
			return
		}
	}
	grade.EnrollmentID = &enrollment.ID

	// A single indicator (student + book + term) must have exactly one grade row.
	// Rapid re-submissions or two assessment groups referencing the same
	// indicator must update the existing row instead of inserting a duplicate.
	var existing models.Grade
	if err := r.DB.Where(
		"school_id = ? AND student_id = ? AND book_id = ? AND semester = ? AND academic_year = ?",
		*schoolID, input.StudentID, input.BookID, input.Semester, input.AcademicYear,
	).Order("updated_at desc").First(&existing).Error; err == nil {
		before := existing
		if err := r.DB.Model(&existing).Updates(map[string]interface{}{
			"final_score":   input.FinalScore,
			"notes":         input.Notes,
			"enrollment_id": enrollment.ID,
		}).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update existing grade"})
			return
		}
		// Clean up any older duplicate rows for this exact (student_id, book_id,
		// semester, academic_year) key so the report card can only ever see one
		// row per indicator.
		r.DB.Where(
			"school_id = ? AND student_id = ? AND book_id = ? AND semester = ? AND academic_year = ? AND id <> ?",
			*schoolID, input.StudentID, input.BookID, input.Semester, input.AcademicYear, existing.ID,
		).Delete(&models.Grade{})
		existing.FinalScore = input.FinalScore
		existing.Notes = input.Notes
		existing.EnrollmentID = &enrollment.ID
		writeAuditLog(r.DB, c, models.AuditLog{SchoolID: schoolID, Action: "grade_updated", EntityType: "grade", EntityID: existing.ID, StudentID: studentIDPtr(existing.StudentID), Semester: existing.Semester, AcademicYear: existing.AcademicYear, BeforeJSON: auditJSON(before), AfterJSON: auditJSON(existing)})

		c.JSON(http.StatusOK, gin.H{"data": existing})
		return
	}

	if err := r.DB.Create(&grade).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create grade"})
		return
	}
	writeAuditLog(r.DB, c, models.AuditLog{SchoolID: schoolID, Action: "grade_created", EntityType: "grade", EntityID: grade.ID, StudentID: studentIDPtr(grade.StudentID), Semester: grade.Semester, AcademicYear: grade.AcademicYear, AfterJSON: auditJSON(grade)})

	c.JSON(http.StatusCreated, gin.H{"data": grade})
}

func (r *gradeRepository) UpdateGrade(c *gin.Context) {
	var input models.UpdateGrade
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	schoolID, _, ok := resolveWriteSchoolID(c, input.SchoolID)
	if !ok {
		return
	}

	var grade models.Grade
	if err := whereByIDOrUUID(r.DB, c.Param("id"), schoolID).First(&grade).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "grade not found"})
		return
	}
	if schoolID == nil {
		schoolID = grade.SchoolID
	}
	if actor, actorOK := resolveActor(r.DB, c); actorOK && !auth.IsAdminLike(actor.Role) {
		classID := resolveStudentActiveClassID(r.DB, schoolID, grade.StudentID, grade.EnrollmentID, grade.AcademicYear, grade.Semester)
		if !requireGradeSubjectWrite(r.DB, c, classID, grade.BookID) {
			return
		}
	}
	if err := ensureGradeEditable(r.DB, schoolID, grade.StudentID, grade.AcademicYear, grade.Semester); err != nil {
		c.JSON(http.StatusLocked, gin.H{"error": err.Error()})
		return
	}
	if !isAcademicYearActive(r.DB, schoolID, grade.AcademicYear) {
		c.JSON(http.StatusForbidden, gin.H{"error": "tahun ajaran " + grade.AcademicYear + " tidak aktif; penilaian hanya dapat diubah pada tahun ajaran aktif"})
		return
	}
	before := grade

	if input.FinalScore != nil {
		var book models.Book
		if err := r.DB.Where("id = ? AND school_id = ?", grade.BookID, *schoolID).First(&book).Error(); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "subject/book not found"})
			return
		}
		if err := validateScoreForBook(r.DB, book, *input.FinalScore); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		grade.FinalScore = *input.FinalScore
	}
	if input.Notes != nil {
		grade.Notes = *input.Notes
	}
	if input.SemesterID != nil {
		grade.SemesterID = input.SemesterID
		sem, ay, err := resolveTermBySemesterID(r, schoolID, input.SemesterID)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid semester_id"})
			return
		}
		if sem != nil && ay != nil {
			grade.Semester = sem.OrderNo
			grade.AcademicYear = ay.Year
		}
	}

	if input.EnrollmentID != nil {
		grade.EnrollmentID = input.EnrollmentID
	}
	grade.SchoolID = schoolID
	enrollment, err := resolveEnrollmentForTerm(r.DB, schoolID, grade.EnrollmentID, grade.StudentID, grade.AcademicYear, grade.Semester)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	grade.EnrollmentID = &enrollment.ID
	// FinalScore is assigned directly from input now.

	if err := r.DB.Model(&grade).Updates(grade).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update grade"})
		return
	}
	writeAuditLog(r.DB, c, models.AuditLog{SchoolID: schoolID, Action: "grade_updated", EntityType: "grade", EntityID: grade.ID, StudentID: studentIDPtr(grade.StudentID), Semester: grade.Semester, AcademicYear: grade.AcademicYear, BeforeJSON: auditJSON(before), AfterJSON: auditJSON(grade)})

	c.JSON(http.StatusOK, gin.H{"data": grade})
}

func (r *gradeRepository) DeleteGrade(c *gin.Context) {
	schoolID, _, ok := requireTenant(c)
	if !ok {
		return
	}

	var grade models.Grade
	if err := whereByIDOrUUID(r.DB, c.Param("id"), schoolID).First(&grade).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "grade not found"})
		return
	}
	if schoolID == nil {
		schoolID = grade.SchoolID
	}
	if err := ensureGradeEditable(r.DB, schoolID, grade.StudentID, grade.AcademicYear, grade.Semester); err != nil {
		c.JSON(http.StatusLocked, gin.H{"error": err.Error()})
		return
	}
	if !isAcademicYearActive(r.DB, schoolID, grade.AcademicYear) {
		c.JSON(http.StatusForbidden, gin.H{"error": "tahun ajaran " + grade.AcademicYear + " tidak aktif; penilaian hanya dapat diubah pada tahun ajaran aktif"})
		return
	}

	if err := r.DB.Transaction(func(tx database.Database) error {
		res := tx.Delete(&grade)
		if res != nil && res.Error != nil {
			return res.Error
		}
		return writeAuditLogChecked(tx, c, models.AuditLog{SchoolID: schoolID, Action: "grade_deleted", EntityType: "grade", EntityID: grade.ID, StudentID: studentIDPtr(grade.StudentID), Semester: grade.Semester, AcademicYear: grade.AcademicYear, BeforeJSON: auditJSON(grade)})
	}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete grade"})
		return
	}
	c.Status(http.StatusNoContent)
}

type GenerateGradesInput struct {
	ClassID    string  `json:"class_id" binding:"required"`
	SemesterID string  `json:"semester_id" binding:"required"`
	SchoolID   *string `json:"school_id"`
}

func (r *gradeRepository) GenerateGrades(c *gin.Context) {
	var input GenerateGradesInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	schoolID, _, ok := resolveWriteSchoolID(c, input.SchoolID)
	if !ok {
		return
	}

	actor, ok := resolveActor(r.DB, c)
	if !ok {
		return
	}
	canClass, classErr := CanAccessClass(r.DB, actor, input.ClassID)
	if classErr != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to verify class authorization"})
		return
	}
	if !canClass {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: not authorized to generate grades for this class"})
		return
	}
	allSubjects, assignedSubjectSet, assignErr := assignedSubjectIDsForClass(r.DB, actor, input.ClassID)
	if assignErr != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to verify subject teaching assignments"})
		return
	}
	if !allSubjects && len(assignedSubjectSet) == 0 {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: no active teaching assignments for this class"})
		return
	}

	// 1. Resolve semester → academic_year + order_no
	var sem models.Semester
	if err := r.DB.Where("id = ? AND school_id = ?", input.SemesterID, *schoolID).First(&sem).Error(); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "semester not found"})
		return
	}
	var ay models.AcademicYear
	if err := r.DB.Where("id = ? AND school_id = ?", sem.AcademicYearID, *schoolID).First(&ay).Error(); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "academic year not found"})
		return
	}
	academicYear := ay.Year
	semesterNo := sem.OrderNo
	var finalizedCount int64
	r.DB.Model(&models.ReportCard{}).Where("school_id = ? AND academic_year = ? AND semester = ? AND status = ?", *schoolID, academicYear, semesterNo, models.ReportCardFinalized).Count(&finalizedCount)
	if finalizedCount > 0 {
		c.JSON(http.StatusLocked, gin.H{"error": "one or more report cards are finalized; grade generation is locked"})
		return
	}
	if !isAcademicYearActive(r.DB, schoolID, academicYear) {
		c.JSON(http.StatusForbidden, gin.H{"error": "tahun ajaran " + academicYear + " tidak aktif; penilaian hanya dapat diubah pada tahun ajaran aktif"})
		return
	}

	// 2. Fetch strict leaf-explicit subjects assigned to this class & semester
	// (never create grade rows for container nodes such as element/sub_element).
	assignedScope, err := resolveClassAssignedScope(r.DB, *schoolID, input.ClassID, semesterNo, false)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "failed to fetch assessment groups"})
		return
	}

	subjectIDs := make([]string, 0, len(assignedScope.LeafBooks))
	subjectByID := make(map[string]models.Book, len(assignedScope.LeafBooks))
	if assignedScope.HasConfiguredGroups {
		for _, leaf := range assignedScope.LeafBooks {
			if leaf.NodeType == "element" || leaf.NodeType == "sub_element" {
				continue
			}
			if !allSubjects {
				allowedLeaf := assignedSubjectSet[leaf.ID]
				if !allowedLeaf {
					if rootID := resolveRootBookID(r.DB, schoolID, leaf.ID); rootID != "" {
						allowedLeaf = assignedSubjectSet[rootID]
					}
				}
				if !allowedLeaf {
					continue
				}
			}
			subjectIDs = append(subjectIDs, leaf.ID)
			subjectByID[leaf.ID] = leaf
		}
	}
	if !allSubjects && len(subjectIDs) == 0 {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: no assigned subjects in this class curriculum"})
		return
	}

	// 4. Auto-enroll missing students
	var students []models.Student
	if err := r.DB.Where("school_id = ? AND class_id = ?", *schoolID, input.ClassID).Find(&students).Error; err != nil {
		fmt.Println("Error GenerateGrades: failed to fetch students", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch students"})
		return
	}

	if len(students) == 0 {
		fmt.Println("Error GenerateGrades: no students assigned to this class")
		c.JSON(http.StatusBadRequest, gin.H{"error": "no students assigned to this class"})
		return
	}

	for _, s := range students {
		var e models.StudentEnrollment
		if err := r.DB.Where("school_id = ? AND student_id = ? AND academic_year = ? AND semester = ?", *schoolID, s.ID, academicYear, semesterNo).First(&e).Error; err != nil {
			e = models.StudentEnrollment{
				SchoolID:     schoolID,
				StudentID:    s.ID,
				ClassID:      input.ClassID,
				AcademicYear: academicYear,
				Semester:     semesterNo,
				IsActive:     true,
			}
			r.DB.Create(&e)
		} else if e.ClassID != input.ClassID {
			// Update class id if they moved? Or ignore. Let's update it to ensure consistency.
			r.DB.Model(&e).Update("class_id", input.ClassID)
		}
	}

	var enrollments []models.StudentEnrollment
	r.DB.Where("school_id = ? AND class_id = ? AND academic_year = ? AND semester = ? AND is_active = ?",
		*schoolID, input.ClassID, academicYear, semesterNo, true).Find(&enrollments)

	activeStudentSet := make(map[string]bool, len(students))
	for _, s := range students {
		activeStudentSet[s.ID] = true
	}

	studentIDs := make([]string, 0, len(enrollments))
	enrollmentMap := map[string]string{} // studentID → enrollmentID
	for _, e := range enrollments {
		if !activeStudentSet[e.StudentID] {
			continue
		}
		studentIDs = append(studentIDs, e.StudentID)
		enrollmentMap[e.StudentID] = e.ID
	}

	// 5. Generate grades: student × subject (skip duplicates)
	generatedCount := 0
	skippedCount := 0

	for _, studentID := range studentIDs {
		for _, bookID := range subjectIDs {
			// Check if grade already exists
			var existing models.Grade
			if err := r.DB.Where(
				"school_id = ? AND student_id = ? AND book_id = ? AND semester = ? AND academic_year = ?",
				*schoolID, studentID, bookID, semesterNo, academicYear,
			).First(&existing).Error(); err == nil {
				skippedCount++
				continue
			}

			enrollmentID := enrollmentMap[studentID]
			grade := models.Grade{
				SchoolID:     schoolID,
				SemesterID:   &input.SemesterID,
				EnrollmentID: &enrollmentID,
				StudentID:    studentID,
				BookID:       bookID,
				Semester:     semesterNo,
				AcademicYear: academicYear,
				FinalScore:   "",
			}
			if err := r.DB.Create(&grade).Error; err != nil {
				continue
			}
			generatedCount++
		}
	}

	// Build response summaries
	studentNames := make([]gin.H, 0, len(studentIDs))
	for _, sid := range studentIDs {
		var s models.Student
		if err := r.DB.Where("id = ?", sid).First(&s).Error(); err == nil {
			studentNames = append(studentNames, gin.H{"id": s.ID, "nama": s.Nama})
		}
	}
	subjectNames := make([]gin.H, 0, len(subjectIDs))
	for _, bid := range subjectIDs {
		if b, ok := subjectByID[bid]; ok {
			subjectNames = append(subjectNames, gin.H{"id": b.ID, "name": b.Title})
		}
	}

	c.JSON(http.StatusCreated, gin.H{
		"data": gin.H{
			"generated_count": generatedCount,
			"skipped_count":   skippedCount,
			"students":        studentNames,
			"subjects":        subjectNames,
			"academic_year":   academicYear,
			"semester":        semesterNo,
		},
	})
}

type bulkGradeItem struct {
	ID         string  `json:"id" binding:"required"`
	FinalScore string  `json:"final_score"`
	Notes      *string `json:"notes"`
}
type bulkGradeInput struct {
	SchoolID *string         `json:"school_id"`
	Items    []bulkGradeItem `json:"items" binding:"required,min=1,max=1000"`
}

func (r *gradeRepository) BulkUpdateGrades(c *gin.Context) {
	var input bulkGradeInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	schoolID, _, ok := resolveWriteSchoolID(c, input.SchoolID)
	if !ok {
		return
	}
	actor, ok := resolveActor(r.DB, c)
	if !ok {
		return
	}
	// Pre-authorize every target grade before mutating any rows.
	loadedGrades := make([]models.Grade, len(input.Items))
	for i, item := range input.Items {
		var grade models.Grade
		if err := whereByIDOrUUID(r.DB, item.ID, schoolID).First(&grade).Error(); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "grade not found", "grade_id": item.ID})
			return
		}
		if !auth.IsAdminLike(actor.Role) {
			effSID := schoolID
			if effSID == nil {
				effSID = grade.SchoolID
			}
			classID := resolveStudentActiveClassID(r.DB, effSID, grade.StudentID, grade.EnrollmentID, grade.AcademicYear, grade.Semester)
			allowed, authErr := CanGradeSubject(r.DB, actor, classID, grade.BookID)
			if authErr != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to verify subject grading authorization", "grade_id": item.ID})
				return
			}
			if !allowed {
				c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: not authorized to grade this subject in this class", "grade_id": item.ID})
				return
			}
		}
		loadedGrades[i] = grade
	}
	updated := 0
	for i, item := range input.Items {
		grade := loadedGrades[i]
		effSchoolID := schoolID
		if effSchoolID == nil {
			effSchoolID = grade.SchoolID
		}
		if err := ensureGradeEditable(r.DB, effSchoolID, grade.StudentID, grade.AcademicYear, grade.Semester); err != nil {
			c.JSON(http.StatusLocked, gin.H{"error": err.Error(), "grade_id": item.ID})
			return
		}
		if !isAcademicYearActive(r.DB, effSchoolID, grade.AcademicYear) {
			c.JSON(http.StatusForbidden, gin.H{"error": "tahun ajaran " + grade.AcademicYear + " tidak aktif; penilaian hanya dapat diubah pada tahun ajaran aktif", "grade_id": item.ID})
			return
		}
		before := grade
		var book models.Book
		if err := r.DB.Where("id = ? AND school_id = ?", grade.BookID, *effSchoolID).First(&book).Error(); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "subject/book not found", "grade_id": item.ID})
			return
		}
		if err := validateScoreForBook(r.DB, book, item.FinalScore); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error(), "grade_id": item.ID})
			return
		}
		updates := map[string]interface{}{"final_score": item.FinalScore}
		if item.Notes != nil {
			updates["notes"] = *item.Notes
		}
		if err := r.DB.Model(&grade).Updates(updates).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update grades", "updated": updated})
			return
		}
		grade.FinalScore = item.FinalScore
		if item.Notes != nil {
			grade.Notes = *item.Notes
		}
		writeAuditLog(r.DB, c, models.AuditLog{SchoolID: effSchoolID, Action: "grade_updated", EntityType: "grade", EntityID: grade.ID, StudentID: studentIDPtr(grade.StudentID), Semester: grade.Semester, AcademicYear: grade.AcademicYear, BeforeJSON: auditJSON(before), AfterJSON: auditJSON(grade)})
		updated++
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"updated_count": updated}})
}

type studentGradeCompletedRow struct {
	StudentID string `gorm:"column:student_id"`
	Completed int    `gorm:"column:completed"`
}

func (r *gradeRepository) GradeCompleteness(c *gin.Context) {
	schoolID, _, ok := requireTenant(c)
	if !ok {
		return
	}
	classID, academicYear := c.Query("class_id"), c.Query("academic_year")
	semester, err := parseRequiredInt(c, "semester")
	if classID == "" || academicYear == "" || err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "class_id, academic_year, and semester are required"})
		return
	}
	ctxDB := requestDB(r.DB, c)
	if _, role, _ := requireTenant(c); role == auth.RoleSiswa || role == auth.RoleOrangTua {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden"})
		return
	}
	if !requireClassAccess(ctxDB, c, classID) {
		return
	}
	if schoolID == nil {
		var class models.Class
		if err := ctxDB.Where("id = ?", classID).First(&class).Error(); err != nil || class.SchoolID == nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "class school could not be resolved"})
			return
		}
		schoolID = class.SchoolID
	}
	books, err := resolveClassAssignedLeafBooks(ctxDB, *schoolID, classID, semester, true)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch required indicators"})
		return
	}
	var enrollments []models.StudentEnrollment
	if err := ctxDB.Model(&models.StudentEnrollment{}).
		Select("student_enrollments.*").
		Joins("JOIN students ON students.id = student_enrollments.student_id AND students.deleted_at IS NULL").
		Where("student_enrollments.school_id = ? AND student_enrollments.class_id = ? AND student_enrollments.academic_year = ? AND student_enrollments.semester = ? AND student_enrollments.is_active = ?", *schoolID, classID, academicYear, semester, true).
		Find(&enrollments).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch enrollments"})
		return
	}

	completedByStudent := make(map[string]int, len(enrollments))
	if len(enrollments) > 0 && len(books) > 0 {
		studentIDs := make([]string, 0, len(enrollments))
		seenStudents := make(map[string]struct{}, len(enrollments))
		for _, enrollment := range enrollments {
			if _, exists := seenStudents[enrollment.StudentID]; !exists {
				seenStudents[enrollment.StudentID] = struct{}{}
				studentIDs = append(studentIDs, enrollment.StudentID)
			}
		}
		bookIDs := make([]string, 0, len(books))
		seenBooks := make(map[string]struct{}, len(books))
		for _, book := range books {
			if _, exists := seenBooks[book.ID]; !exists {
				seenBooks[book.ID] = struct{}{}
				bookIDs = append(bookIDs, book.ID)
			}
		}

		var rows []studentGradeCompletedRow
		if err := ctxDB.Model(&models.Grade{}).
			Select("student_id, COUNT(DISTINCT book_id) AS completed").
			Where("school_id = ? AND academic_year = ? AND semester = ? AND student_id IN ? AND book_id IN ? AND final_score != ''",
				*schoolID, academicYear, semester, studentIDs, bookIDs).
			Group("student_id").
			Scan(&rows).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to compute grade completeness"})
			return
		}
		for _, row := range rows {
			completedByStudent[row.StudentID] = row.Completed
		}
	}

	requiredCount := len(books)
	items := make([]gin.H, 0, len(enrollments))
	for _, enrollment := range enrollments {
		completed := completedByStudent[enrollment.StudentID]
		items = append(items, gin.H{
			"student_id":  enrollment.StudentID,
			"required":    requiredCount,
			"completed":   completed,
			"missing":     requiredCount - completed,
			"is_complete": completed == requiredCount && requiredCount > 0,
		})
	}
	c.JSON(http.StatusOK, gin.H{"data": items, "required_indicators": requiredCount})
}

func parseRequiredInt(c *gin.Context, key string) (int, error) {
	value := c.Query(key)
	if value == "" {
		return 0, fmt.Errorf("%s is required", key)
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return 0, fmt.Errorf("%s is invalid", key)
	}
	return parsed, nil
}
