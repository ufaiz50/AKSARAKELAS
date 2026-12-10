package api

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"golang-rest-api-template/pkg/auth"
	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/models"
	"golang-rest-api-template/pkg/storage"
)

const maxEvidenceFileSize = 5 << 20

type studentEvidenceRepository struct {
	DB         database.Database
	UploadRoot string
	Storage    storage.Driver
}

func NewStudentEvidenceRepository(db database.Database) *studentEvidenceRepository {
	root := strings.TrimSpace(os.Getenv("UPLOAD_DIR"))
	if root == "" {
		root = "data/uploads"
	}
	driver, err := storage.NewFromEnv()
	if err != nil {
		// Keep local deployments available when object storage is not configured.
		driver = storage.NewFilesystem(root)
	}
	return &studentEvidenceRepository{DB: db, UploadRoot: root, Storage: driver}
}

func (r *studentEvidenceRepository) storageDriver() storage.Driver {
	if r.Storage != nil {
		return r.Storage
	}
	return storage.NewFilesystem(r.UploadRoot)
}

func (r *studentEvidenceRepository) List(c *gin.Context) {
	ctxDB := requestDB(r.DB, c)
	actor, ok := resolveActor(ctxDB, c)
	if !ok {
		return
	}
	schoolID := actor.SchoolID
	query := ctxDB.Model(&models.StudentEvidence{}).
		Joins("JOIN books b ON b.id = student_evidences.book_id AND b.deleted_at IS NULL").
		Joins("JOIN students st ON st.id = student_evidences.student_id AND st.deleted_at IS NULL")
	if schoolID != nil {
		query = query.Where("student_evidences.school_id = ?", *schoolID)
	}
	requestedStudentID := strings.TrimSpace(c.Query("student_id"))
	requestedClassID := strings.TrimSpace(c.Query("class_id"))
	allInSchool := auth.IsSchoolOversightRole(actor.Role)
	var scopedStudentIDs []string
	if !allInSchool {
		var err error
		allInSchool, scopedStudentIDs, err = ScopedStudentIDs(ctxDB, actor)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to resolve student scope"})
			return
		}
		if !allInSchool {
			if requestedStudentID != "" && !containsString(scopedStudentIDs, requestedStudentID) {
				c.JSON(http.StatusNotFound, gin.H{"error": "student not found"})
				return
			}
			if requestedClassID != "" {
				allowed, cErr := CanAccessClass(ctxDB, actor, requestedClassID)
				if cErr != nil {
					c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to verify class access"})
					return
				}
				if !allowed {
					c.JSON(http.StatusNotFound, gin.H{"error": "class not found"})
					return
				}
			}
			if len(scopedStudentIDs) == 0 {
				c.JSON(http.StatusOK, gin.H{"data": []models.StudentEvidence{}})
				return
			}
			query = query.Where("student_evidences.student_id IN ?", scopedStudentIDs)
		}
	}
	academicYear := c.Query("academic_year")
	semester := c.Query("semester")
	if requestedClassID != "" {
		classStudentIDs, classAllowed, err := resolveClassStudentIDs(ctxDB, schoolID, requestedClassID, academicYear, semester)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to resolve class students"})
			return
		}
		if !allInSchool {
			classStudentIDs = intersectStrings(classStudentIDs, scopedStudentIDs)
		}
		if !classAllowed || len(classStudentIDs) == 0 {
			c.JSON(http.StatusOK, gin.H{"data": []models.StudentEvidence{}})
			return
		}
		query = query.Where("student_evidences.student_id IN ?", classStudentIDs)
	}
	for key, column := range map[string]string{"student_id": "student_evidences.student_id", "book_id": "student_evidences.book_id", "academic_year": "student_evidences.academic_year", "semester": "student_evidences.semester"} {
		if value := c.Query(key); value != "" {
			query = query.Where(column+" = ?", value)
		}
	}
	var items []models.StudentEvidence
	if err := query.Select("student_evidences.*").Preload("Book").Order("student_evidences.student_id asc, student_evidences.book_id asc, student_evidences.display_order asc").Find(&items).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch evidence"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": items})
}

func parseEvidenceTerm(c *gin.Context) (string, string, string, int, *string, error) {
	studentID, bookID, academicYear := strings.TrimSpace(c.PostForm("student_id")), strings.TrimSpace(c.PostForm("book_id")), strings.TrimSpace(c.PostForm("academic_year"))
	semester, err := strconv.Atoi(c.PostForm("semester"))
	if err != nil || semester < 1 || semester > 2 || studentID == "" || bookID == "" || academicYear == "" {
		return "", "", "", 0, nil, fmt.Errorf("student_id, book_id, academic_year, and semester are required")
	}
	var enrollmentID *string
	if value := strings.TrimSpace(c.PostForm("enrollment_id")); value != "" {
		enrollmentID = &value
	}
	return studentID, bookID, academicYear, semester, enrollmentID, nil
}

func isEvidenceSlotConflict(err error) bool {
	if err == nil {
		return false
	}
	if isUniqueConstraintError(err) {
		return true
	}
	return strings.Contains(strings.ToLower(err.Error()), "uq_student_evidence_slot")
}

func evidenceAuditPayload(item models.StudentEvidence) map[string]interface{} {
	return map[string]interface{}{
		"id":            item.ID,
		"school_id":     item.SchoolID,
		"enrollment_id": item.EnrollmentID,
		"student_id":    item.StudentID,
		"book_id":       item.BookID,
		"academic_year": item.AcademicYear,
		"semester":      item.Semester,
		"display_order": item.DisplayOrder,
		"mime_type":     item.MimeType,
		"file_size":     item.FileSize,
	}
}

func (r *studentEvidenceRepository) Upload(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxEvidenceFileSize+(1<<20))
	if err := c.Request.ParseMultipartForm(maxEvidenceFileSize + (1 << 20)); err != nil {
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "photo must be 5 MB or smaller"})
		return
	}
	requestedSchool := stringPointer(c.PostForm("school_id"))
	schoolID, _, ok := resolveWriteSchoolID(c, requestedSchool)
	if !ok {
		return
	}
	studentID, bookID, academicYear, semester, enrollmentID, err := parseEvidenceTerm(c)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	ctxDB := requestDB(r.DB, c)
	if actor, actorOK := resolveActor(ctxDB, c); actorOK && !auth.IsAdminLike(actor.Role) {
		allowedStudent, sErr := CanAccessStudent(ctxDB, actor, studentID)
		if sErr != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to verify student authorization"})
			return
		}
		if !allowedStudent {
			c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: not authorized for this student"})
			return
		}
		preClassID := resolveStudentActiveClassID(ctxDB, schoolID, studentID, enrollmentID, academicYear, semester)
		if !requireGradeSubjectWrite(ctxDB, c, preClassID, bookID) {
			return
		}
	}
	if err := ensureGradeEditable(ctxDB, schoolID, studentID, academicYear, semester); err != nil {
		c.JSON(http.StatusLocked, gin.H{"error": err.Error()})
		return
	}
	var student models.Student
	if err := ctxDB.Where("id = ? AND school_id = ?", studentID, *schoolID).First(&student).Error(); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "student not found"})
		return
	}
	var book models.Book
	bookQuery := ctxDB.Where("id = ?", bookID)
	if schoolID != nil {
		bookQuery = bookQuery.Where("school_id = ?", *schoolID)
	}
	if err := bookQuery.First(&book).Error(); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "book/element not found"})
		return
	}
	enrollment, err := resolveEnrollmentForTerm(ctxDB, schoolID, enrollmentID, studentID, academicYear, semester)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	var existing []models.StudentEvidence
	if err := ctxDB.Where("school_id = ? AND student_id = ? AND book_id = ? AND academic_year = ? AND semester = ?", *schoolID, studentID, bookID, academicYear, semester).Find(&existing).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to check existing evidence"})
		return
	}
	used := map[int]bool{}
	for _, item := range existing {
		used[item.DisplayOrder] = true
	}
	slot := 0
	for i := 1; i <= 3; i++ {
		if !used[i] {
			slot = i
			break
		}
	}
	if slot == 0 {
		c.JSON(http.StatusConflict, gin.H{"error": "maximum 3 photos per element has been reached"})
		return
	}
	file, header, err := c.Request.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "file is required"})
		return
	}
	defer file.Close()
	buffer := make([]byte, 512)
	n, _ := file.Read(buffer)
	mime := http.DetectContentType(buffer[:n])
	extensions := map[string]string{"image/jpeg": ".jpg", "image/png": ".png", "image/webp": ".webp"}
	ext, valid := extensions[mime]
	if !valid {
		c.JSON(http.StatusUnsupportedMediaType, gin.H{"error": "only JPEG, PNG, and WebP are allowed"})
		return
	}
	if _, err = file.Seek(0, io.SeekStart); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to read upload"})
		return
	}
	contents, err := io.ReadAll(io.LimitReader(file, maxEvidenceFileSize+1))
	if err != nil || len(contents) > maxEvidenceFileSize {
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "photo must be 5 MB or smaller"})
		return
	}
	var activityDate *time.Time
	if value := strings.TrimSpace(c.PostForm("activity_date")); value != "" {
		parsed, err := time.Parse("2006-01-02", value)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "activity_date must use YYYY-MM-DD"})
			return
		}
		activityDate = &parsed
	}
	key := filepath.ToSlash(filepath.Join("evidence", *schoolID, studentID, uuid.NewString()+ext))
	if err := r.storageDriver().Put(c.Request.Context(), key, bytes.NewReader(contents), int64(len(contents)), mime); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to store upload"})
		return
	}
	evidenceID := uuid.NewString()
	item := models.StudentEvidence{
		UUIDPrimaryKey: models.UUIDPrimaryKey{ID: evidenceID},
		SchoolID:       schoolID,
		EnrollmentID:   &enrollment.ID,
		StudentID:      studentID,
		BookID:         bookID,
		Semester:       semester,
		AcademicYear:   academicYear,
		FilePath:       key,
		FileURL:        "/api/v1/student-evidences/" + evidenceID + "/file",
		OriginalName:   filepath.Base(header.Filename),
		MimeType:       mime,
		FileSize:       int64(len(contents)),
		Caption:        strings.TrimSpace(c.PostForm("caption")),
		ActivityDate:   activityDate,
		DisplayOrder:   slot,
	}
	err = ctxDB.Transaction(func(tx database.Database) error {
		if err := tx.Create(&item).Error; err != nil {
			return err
		}
		return writeAuditLogChecked(tx, c, models.AuditLog{
			SchoolID:     schoolID,
			Action:       "student_evidence_uploaded",
			EntityType:   "student_evidence",
			EntityID:     item.ID,
			StudentID:    studentIDPtr(item.StudentID),
			Semester:     item.Semester,
			AcademicYear: item.AcademicYear,
			AfterJSON:    auditJSON(evidenceAuditPayload(item)),
		})
	})
	if err != nil {
		_ = r.storageDriver().Delete(context.WithoutCancel(c.Request.Context()), key)
		if isEvidenceSlotConflict(err) {
			c.JSON(http.StatusConflict, gin.H{"error": "photo slot is already occupied; please retry"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to save evidence metadata"})
		return
	}
	item.Book = &book
	c.JSON(http.StatusCreated, gin.H{"data": item})
}

func stringPointer(value string) *string {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	return &value
}

func (r *studentEvidenceRepository) File(c *gin.Context) {
	ctxDB := requestDB(r.DB, c)
	actor, ok := resolveActor(ctxDB, c)
	if !ok {
		return
	}
	var item models.StudentEvidence
	if err := whereByIDOrUUID(ctxDB, c.Param("id"), actor.SchoolID).First(&item).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "evidence not found"})
		return
	}
	if !auth.IsSchoolOversightRole(actor.Role) {
		allowed, err := CanAccessStudent(ctxDB, actor, item.StudentID)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to verify evidence access"})
			return
		}
		if !allowed {
			c.JSON(http.StatusNotFound, gin.H{"error": "evidence not found"})
			return
		}
	}
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Content-Disposition", fmt.Sprintf("inline; filename=%q", item.OriginalName))
	reader, err := r.storageDriver().Open(c.Request.Context(), item.FilePath)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "evidence file not found"})
		return
	}
	defer reader.Close()
	c.DataFromReader(http.StatusOK, item.FileSize, item.MimeType, reader, nil)
}

func (r *studentEvidenceRepository) Update(c *gin.Context) {
	var input models.UpdateStudentEvidence
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	schoolID, _, ok := resolveWriteSchoolID(c, input.SchoolID)
	if !ok {
		return
	}
	ctxDB := requestDB(r.DB, c)
	var item models.StudentEvidence
	if err := whereByIDOrUUID(ctxDB, c.Param("id"), schoolID).First(&item).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "evidence not found"})
		return
	}
	if actor, actorOK := resolveActor(ctxDB, c); actorOK && !auth.IsAdminLike(actor.Role) {
		allowedStudent, sErr := CanAccessStudent(ctxDB, actor, item.StudentID)
		if sErr != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to verify student authorization"})
			return
		}
		if !allowedStudent {
			c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: not authorized for this student"})
			return
		}
		classID := resolveStudentActiveClassID(ctxDB, schoolID, item.StudentID, item.EnrollmentID, item.AcademicYear, item.Semester)
		if !requireGradeSubjectWrite(ctxDB, c, classID, item.BookID) {
			return
		}
	}
	if err := ensureGradeEditable(ctxDB, schoolID, item.StudentID, item.AcademicYear, item.Semester); err != nil {
		c.JSON(http.StatusLocked, gin.H{"error": err.Error()})
		return
	}
	updates := map[string]interface{}{"caption": strings.TrimSpace(input.Caption), "activity_date": input.ActivityDate}
	if input.DisplayOrder > 0 {
		updates["display_order"] = input.DisplayOrder
	}
	if err := ctxDB.Model(&item).Updates(updates).Error; err != nil {
		if isEvidenceSlotConflict(err) {
			c.JSON(http.StatusConflict, gin.H{"error": "photo order is already used"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update evidence"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": item})
}

func (r *studentEvidenceRepository) Delete(c *gin.Context) {
	schoolID, _, ok := requireTenant(c)
	if !ok {
		return
	}
	ctxDB := requestDB(r.DB, c)
	var item models.StudentEvidence
	if err := whereByIDOrUUID(ctxDB, c.Param("id"), schoolID).First(&item).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "evidence not found"})
		return
	}
	if schoolID == nil {
		schoolID = item.SchoolID
	}
	if actor, actorOK := resolveActor(ctxDB, c); actorOK && !auth.IsAdminLike(actor.Role) {
		allowedStudent, sErr := CanAccessStudent(ctxDB, actor, item.StudentID)
		if sErr != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to verify student authorization"})
			return
		}
		if !allowedStudent {
			c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: not authorized for this student"})
			return
		}
		classID := resolveStudentActiveClassID(ctxDB, schoolID, item.StudentID, item.EnrollmentID, item.AcademicYear, item.Semester)
		if !requireGradeSubjectWrite(ctxDB, c, classID, item.BookID) {
			return
		}
	}
	if err := ensureGradeEditable(ctxDB, schoolID, item.StudentID, item.AcademicYear, item.Semester); err != nil {
		c.JSON(http.StatusLocked, gin.H{"error": err.Error()})
		return
	}
	err := ctxDB.Transaction(func(tx database.Database) error {
		if err := tx.Delete(&item).Error; err != nil {
			return err
		}
		return writeAuditLogChecked(tx, c, models.AuditLog{
			SchoolID:     schoolID,
			Action:       "student_evidence_deleted",
			EntityType:   "student_evidence",
			EntityID:     item.ID,
			StudentID:    studentIDPtr(item.StudentID),
			Semester:     item.Semester,
			AcademicYear: item.AcademicYear,
			BeforeJSON:   auditJSON(evidenceAuditPayload(item)),
		})
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete evidence"})
		return
	}
	// Soft delete preserves the physical file on disk/storage so records remain recoverable.
	c.Status(http.StatusNoContent)
}
