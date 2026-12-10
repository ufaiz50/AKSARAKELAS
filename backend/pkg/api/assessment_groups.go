package api

import (
	"errors"
	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/models"
	"net/http"
	"sort"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type assessmentGroupRepository struct {
	DB database.Database
}

func NewAssessmentGroupRepository(db database.Database) *assessmentGroupRepository {
	return &assessmentGroupRepository{DB: db}
}

func (r *assessmentGroupRepository) ListClassAssessmentGroups(c *gin.Context) {
	schoolID, role, ok := requireTenant(c)
	if !ok {
		return
	}
	classID := c.Param("class_id")

	// Verify class belongs to the school
	var class models.Class
	classQuery := r.DB.Where("id = ?", classID)
	if role != "super_admin" {
		classQuery = classQuery.Where("school_id = ?", *schoolID)
	}
	if err := classQuery.First(&class).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "class not found"})
		return
	}

	var groups []models.AssessmentGroup
	// Elemen & Capaian tree traversal order at every parent-child level:
	// order_no, then created_at, then title. NEVER fall back to code.
	orderedBooks := func(db *gorm.DB) *gorm.DB { return db.Order("order_no asc, created_at asc, title asc") }
	groupQuery := r.DB.Where("class_id = ?", classID)
	if class.SchoolID != nil && strings.TrimSpace(*class.SchoolID) != "" {
		groupQuery = groupQuery.Where("school_id = ?", strings.TrimSpace(*class.SchoolID))
	}
	groupQuery.
		Preload("Subjects.Book.Children", orderedBooks).
		Preload("Subjects.Book.Children.Children", orderedBooks).
		Preload("Subjects.Book.Children.Children.Children", orderedBooks).
		Order("created_at asc").
		Find(&groups)

	var tree *schoolBookTree
	if class.SchoolID != nil && strings.TrimSpace(*class.SchoolID) != "" {
		if loadedTree, err := loadSchoolBookTree(r.DB, strings.TrimSpace(*class.SchoolID)); err == nil {
			tree = loadedTree
		}
	}

	// Prune any orphan container rows (containers with 0 assigned leaf
	// descendants) and sort each group's subjects in Elemen & Capaian tree order.
	for i := range groups {
		if tree != nil {
			groups[i].Subjects = pruneOrphanGroupSubjects(tree, groups[i].Subjects)
		}
		sortAssessmentGroupSubjects(groups[i].Subjects)
	}

	c.JSON(http.StatusOK, gin.H{"data": groups})
}

func sortAssessmentGroupSubjects(subjects []models.AssessmentGroupSubject) {
	sort.SliceStable(subjects, func(a, b int) bool {
		bookA, bookB := subjects[a].Book, subjects[b].Book
		if bookA == nil || bookB == nil {
			if bookA == nil && bookB == nil {
				return false
			}
			return bookA != nil
		}
		if bookA.OrderNo != bookB.OrderNo {
			return bookA.OrderNo < bookB.OrderNo
		}
		if !bookA.CreatedAt.Equal(bookB.CreatedAt) {
			return bookA.CreatedAt.Before(bookB.CreatedAt)
		}
		return bookA.Title < bookB.Title
	})
}

func (r *assessmentGroupRepository) CreateAssessmentGroup(c *gin.Context) {
	var input models.CreateAssessmentGroup
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if strings.TrimSpace(input.Name) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "name is required"})
		return
	}

	schoolID, _, ok := resolveWriteSchoolID(c, input.SchoolID)
	if !ok {
		return
	}

	// Verify class belongs to the resolved school
	var class models.Class
	if err := r.DB.Where("id = ? AND school_id = ?", input.ClassID, *schoolID).First(&class).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "class not found"})
		return
	}

	// Check duplicates in that class
	var existing models.AssessmentGroup
	if err := r.DB.Where("class_id = ? AND name = ?", input.ClassID, input.Name).First(&existing).Error(); err == nil {
		c.JSON(http.StatusConflict, gin.H{"error": "group name already exists in this class"})
		return
	}

	group := models.AssessmentGroup{
		SchoolID: schoolID,
		ClassID:  input.ClassID,
		Name:     input.Name,
	}

	if err := r.DB.Create(&group).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "failed to create assessment group"})
		return
	}

	c.JSON(http.StatusCreated, gin.H{"data": group})
}

func (r *assessmentGroupRepository) UpdateAssessmentGroup(c *gin.Context) {
	schoolID, _, ok := requireTenant(c)
	if !ok {
		return
	}

	var input models.UpdateAssessmentGroup
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if strings.TrimSpace(input.Name) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "name is required"})
		return
	}

	var group models.AssessmentGroup
	if err := whereByIDOrUUID(r.DB, c.Param("id"), schoolID).First(&group).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "assessment group not found"})
		return
	}

	var existing models.AssessmentGroup
	if err := r.DB.Where("class_id = ? AND name = ? AND id <> ?", group.ClassID, input.Name, group.ID).First(&existing).Error(); err == nil {
		c.JSON(http.StatusConflict, gin.H{"error": "group name already exists in this class"})
		return
	}

	r.DB.Model(&group).Updates(models.AssessmentGroup{Name: input.Name})
	c.JSON(http.StatusOK, gin.H{"data": group})
}

func (r *assessmentGroupRepository) DeleteAssessmentGroup(c *gin.Context) {
	schoolID, _, ok := requireTenant(c)
	if !ok {
		return
	}
	groupID := strings.TrimSpace(c.Param("id"))
	if !isValidUUID(groupID) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid assessment group id"})
		return
	}
	var group models.AssessmentGroup
	if err := whereByIDOrUUID(r.DB, groupID, schoolID).First(&group).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "assessment group not found"})
		return
	}
	effectiveSchoolID := schoolID
	if effectiveSchoolID == nil {
		effectiveSchoolID = group.SchoolID
	}
	err := r.DB.Transaction(func(tx database.Database) error {
		if err := tx.Where("assessment_group_id = ?", group.ID).Delete(&models.AssessmentGroupSubject{}).Error; err != nil {
			return err
		}
		delQ := tx.Where("id = ?", group.ID)
		if effectiveSchoolID != nil && strings.TrimSpace(*effectiveSchoolID) != "" {
			delQ = delQ.Where("school_id = ?", strings.TrimSpace(*effectiveSchoolID))
		}
		res := delQ.Delete(&models.AssessmentGroup{})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		return writeAuditLogChecked(tx, c, models.AuditLog{
			SchoolID:   effectiveSchoolID,
			Action:     "assessment_group_deleted",
			EntityType: "assessment_group",
			EntityID:   group.ID,
			BeforeJSON: auditJSON(map[string]any{
				"id":       group.ID,
				"name":     group.Name,
				"class_id": group.ClassID,
			}),
		})
	})
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "assessment group not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete assessment group"})
		return
	}
	c.Status(http.StatusNoContent)
}

func (r *assessmentGroupRepository) AssignSubjectsToGroup(c *gin.Context) {
	schoolID, role, ok := requireTenant(c)
	if !ok {
		return
	}

	groupID := strings.TrimSpace(c.Param("id"))
	if !isValidUUID(groupID) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid assessment group id"})
		return
	}

	var input models.AssignAssessmentGroupSubject
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var group models.AssessmentGroup
	if err := whereByIDOrUUID(r.DB, groupID, schoolID).First(&group).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "assessment group not found"})
		return
	}
	if group.SchoolID == nil || strings.TrimSpace(*group.SchoolID) == "" {
		c.JSON(http.StatusForbidden, gin.H{"error": "assessment group has no school context"})
		return
	}
	groupSchoolID := strings.TrimSpace(*group.SchoolID)
	if role != "super_admin" && (schoolID == nil || groupSchoolID != strings.TrimSpace(*schoolID)) {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: assessment group outside your school"})
		return
	}

	// Validasi format UUID dan deduplikasi seluruh book_id sebelum mengubah DB.
	uniqueBookIDs := make([]string, 0, len(input.BookIDs))
	seenBookIDs := make(map[string]struct{}, len(input.BookIDs))
	for _, rawID := range input.BookIDs {
		bid := strings.TrimSpace(rawID)
		if !isValidUUID(bid) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid book_id"})
			return
		}
		if _, exists := seenBookIDs[bid]; !exists {
			seenBookIDs[bid] = struct{}{}
			uniqueBookIDs = append(uniqueBookIDs, bid)
		}
	}

	// Validasi SEMUA book_id milik sekolah grup SEBELUM menghapus assignment lama,
	// lalu normalisasi agar hanya leaf valid + leluhurnya yang tersimpan (prune container 0-leaf).
	normalizedBookIDs, _, normErr := normalizeAssignedBookIDs(r.DB, groupSchoolID, uniqueBookIDs)
	if normErr != nil {
		if errors.Is(normErr, errForeignOrUnknownBook) {
			c.JSON(http.StatusForbidden, gin.H{"error": "cannot assign subjects outside the group school"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to verify subjects"})
		return
	}

	normalizedSet := make(map[string]bool, len(normalizedBookIDs))
	for _, bid := range normalizedBookIDs {
		normalizedSet[bid] = true
	}
	prunedCount := 0
	for _, bid := range uniqueBookIDs {
		if !normalizedSet[bid] {
			prunedCount++
		}
	}

	// Hapus assignment lama lalu sisipkan assignment baru + audit log secara atomik dalam 1 transaksi.
	err := r.DB.Transaction(func(tx database.Database) error {
		if err := tx.Where("assessment_group_id = ?", group.ID).Delete(&models.AssessmentGroupSubject{}).Error; err != nil {
			return err
		}
		if len(normalizedBookIDs) > 0 {
			rows := make([]models.AssessmentGroupSubject, 0, len(normalizedBookIDs))
			for _, bid := range normalizedBookIDs {
				rows = append(rows, models.AssessmentGroupSubject{
					AssessmentGroupID: group.ID,
					BookID:            bid,
				})
			}
			const batchSize = 500
			for start := 0; start < len(rows); start += batchSize {
				end := start + batchSize
				if end > len(rows) {
					end = len(rows)
				}
				batch := rows[start:end]
				if err := tx.Create(&batch).Error; err != nil {
					return err
				}
			}
		}
		auditSchoolID := groupSchoolID
		return writeAuditLogChecked(tx, c, models.AuditLog{
			SchoolID:   &auditSchoolID,
			Action:     "assessment_group_subjects_updated",
			EntityType: "assessment_group",
			EntityID:   group.ID,
			StudentID:  nil,
			AfterJSON: auditJSON(map[string]interface{}{
				"assessment_group_id": group.ID,
				"class_id":            group.ClassID,
				"input_count":         len(uniqueBookIDs),
				"normalized_count":    len(normalizedBookIDs),
				"pruned_count":        prunedCount,
			}),
		})
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to assign subjects to assessment group"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": true})
}

// CopyAssessmentGroup menyalin satu kelompok penilaian beserta seluruh assignment TP-nya
// ke kelas tujuan di sekolah yang sama secara atomik, tanpa menyalin nilai siswa atau membuat TP baru.
func (r *assessmentGroupRepository) CopyAssessmentGroup(c *gin.Context) {
	schoolID, role, ok := requireTenant(c)
	if !ok {
		return
	}

	sourceID := strings.TrimSpace(c.Param("id"))
	if !isValidUUID(sourceID) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid assessment group id"})
		return
	}

	var input models.CopyAssessmentGroup
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	name, nameErr := normalizeMasterName(input.Name, 100)
	if nameErr != "" {
		if nameErr == "name is too long" {
			nameErr = "name must be at most 100 characters"
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": nameErr})
		return
	}

	targetClassID := strings.TrimSpace(input.ClassID)
	if targetClassID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "class_id is required"})
		return
	}
	if !isValidUUID(targetClassID) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid class_id"})
		return
	}

	// Ambil grup sumber dengan batasan tenant (kecuali super_admin).
	var sourceGroup models.AssessmentGroup
	if err := whereByIDOrUUID(r.DB, sourceID, schoolID).First(&sourceGroup).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "assessment group not found"})
		return
	}
	if sourceGroup.SchoolID == nil || strings.TrimSpace(*sourceGroup.SchoolID) == "" {
		c.JSON(http.StatusForbidden, gin.H{"error": "source assessment group has no school context"})
		return
	}
	sourceSchoolID := strings.TrimSpace(*sourceGroup.SchoolID)
	if role != "super_admin" && (schoolID == nil || sourceSchoolID != strings.TrimSpace(*schoolID)) {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: assessment group outside your school"})
		return
	}

	// Verifikasi kelas tujuan berada di sekolah yang sama dengan grup sumber.
	// Non-super_admin selalu difilter dengan school_id sumber dan mendapat 404 seragam
	// untuk menghindari cross-tenant existence oracle (SEC-01).
	var targetClass models.Class
	if err := r.DB.Where("id = ? AND school_id = ?", targetClassID, sourceSchoolID).First(&targetClass).Error(); err != nil {
		if role == "super_admin" {
			var foreignClass models.Class
			if errAny := r.DB.Where("id = ?", targetClassID).First(&foreignClass).Error(); errAny == nil {
				c.JSON(http.StatusForbidden, gin.H{"error": "target class belongs to a different school"})
				return
			}
		}
		c.JSON(http.StatusNotFound, gin.H{"error": "target class not found"})
		return
	}
	if targetClass.SchoolID == nil || strings.TrimSpace(*targetClass.SchoolID) != sourceSchoolID {
		if role == "super_admin" {
			c.JSON(http.StatusForbidden, gin.H{"error": "target class belongs to a different school"})
			return
		}
		c.JSON(http.StatusNotFound, gin.H{"error": "target class not found"})
		return
	}

	// Pastikan nama grup belum dipakai di kelas tujuan.
	var existing models.AssessmentGroup
	if err := r.DB.Where("school_id = ? AND class_id = ? AND name = ?", sourceSchoolID, targetClass.ID, name).First(&existing).Error(); err == nil {
		c.JSON(http.StatusConflict, gin.H{"error": "group name already exists in this class"})
		return
	}

	// Ambil seluruh assignment TP dari grup sumber.
	var sourceSubjects []models.AssessmentGroupSubject
	if err := r.DB.Where("assessment_group_id = ?", sourceGroup.ID).Find(&sourceSubjects).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load source assessment group subjects"})
		return
	}

	uniqueBookIDs := make([]string, 0, len(sourceSubjects))
	seenBookIDs := make(map[string]struct{}, len(sourceSubjects))
	for _, subj := range sourceSubjects {
		bid := strings.TrimSpace(subj.BookID)
		if bid == "" {
			continue
		}
		if _, exists := seenBookIDs[bid]; !exists {
			seenBookIDs[bid] = struct{}{}
			uniqueBookIDs = append(uniqueBookIDs, bid)
		}
	}

	// Validasi setiap book_id benar-benar milik sekolah sumber dan normalisasi
	// (buang container 0-leaf agar container yatim tidak pernah ikut tersalin).
	normalizedBookIDs, validBookMap, normErr := normalizeAssignedBookIDs(r.DB, sourceSchoolID, uniqueBookIDs)
	if normErr != nil {
		if errors.Is(normErr, errForeignOrUnknownBook) {
			c.JSON(http.StatusForbidden, gin.H{"error": "cannot copy subjects outside the source school"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to verify source subjects"})
		return
	}

	clonedSchoolID := sourceSchoolID
	clonedGroup := models.AssessmentGroup{
		SchoolID: &clonedSchoolID,
		ClassID:  targetClass.ID,
		Name:     name,
	}
	var clonedSubjects []models.AssessmentGroupSubject

	err := r.DB.Transaction(func(tx database.Database) error {
		if err := tx.Create(&clonedGroup).Error; err != nil {
			return err
		}
		if len(normalizedBookIDs) > 0 {
			clonedSubjects = make([]models.AssessmentGroupSubject, 0, len(normalizedBookIDs))
			for _, bookID := range normalizedBookIDs {
				clonedSubjects = append(clonedSubjects, models.AssessmentGroupSubject{
					AssessmentGroupID: clonedGroup.ID,
					BookID:            bookID,
				})
			}
			const batchSize = 500
			for start := 0; start < len(clonedSubjects); start += batchSize {
				end := start + batchSize
				if end > len(clonedSubjects) {
					end = len(clonedSubjects)
				}
				batch := clonedSubjects[start:end]
				if err := tx.Create(&batch).Error; err != nil {
					return err
				}
			}
		}
		auditSchoolID := sourceSchoolID
		return writeAuditLogChecked(tx, c, models.AuditLog{
			SchoolID:   &auditSchoolID,
			Action:     "assessment_group_copied",
			EntityType: "assessment_group",
			EntityID:   clonedGroup.ID,
			StudentID:  nil,
			BeforeJSON: "",
			AfterJSON: auditJSON(map[string]interface{}{
				"source_group_id":      sourceGroup.ID,
				"source_class_id":      sourceGroup.ClassID,
				"target_group_id":      clonedGroup.ID,
				"target_class_id":      targetClass.ID,
				"name":                 clonedGroup.Name,
				"copied_subject_count": len(normalizedBookIDs),
			}),
		})
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to copy assessment group"})
		return
	}

	for i := range clonedSubjects {
		if book, ok := validBookMap[clonedSubjects[i].BookID]; ok {
			bookCopy := book
			clonedSubjects[i].Book = &bookCopy
		}
	}
	sortAssessmentGroupSubjects(clonedSubjects)
	clonedGroup.Subjects = clonedSubjects

	c.JSON(http.StatusCreated, gin.H{"data": clonedGroup})
}
