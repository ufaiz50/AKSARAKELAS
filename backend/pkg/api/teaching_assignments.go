package api

import (
	"errors"
	"net/http"
	"strings"

	"golang-rest-api-template/pkg/auth"
	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type teachingAssignmentRepository struct {
	DB database.Database
}

func NewTeachingAssignmentRepository(db database.Database) *teachingAssignmentRepository {
	return &teachingAssignmentRepository{DB: db}
}

func selectTeacherSummary(db *gorm.DB) *gorm.DB {
	return db.Select("id, username, nama_lengkap, role")
}

func sanitizeTeacherProjection(u *models.User) {
	if u == nil {
		return
	}
	u.Password = ""
	u.Email = ""
	u.NIP = ""
	u.NoHP = ""
	u.JenisKelamin = ""
	u.TempatLahir = ""
	u.TanggalLahir = nil
	u.Alamat = ""
	u.Avatar = ""
	u.School = nil
	u.SchoolID = nil
}

func isTeachingAssignableRole(role string) bool {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case auth.RoleGuruMapel, auth.RoleWaliKelas, auth.RoleKepsek:
		return true
	default:
		return false
	}
}

func (r *teachingAssignmentRepository) List(c *gin.Context) {
	ctxDB := requestDB(r.DB, c)
	actor, ok := resolveActor(ctxDB, c)
	if !ok {
		return
	}
	offset, limit, ok := parsePagination(c)
	if !ok {
		return
	}

	query := ctxDB.Model(&models.TeachingAssignment{})
	if actor.SchoolID != nil {
		query = query.Where("school_id = ?", *actor.SchoolID)
	}

	if !auth.IsSchoolOversightRole(actor.Role) {
		switch actor.Role {
		case auth.RoleGuruMapel, auth.RoleWaliKelas, auth.LegacyRoleGuru:
			if strings.TrimSpace(actor.UserID) == "" {
				c.JSON(http.StatusOK, gin.H{"data": []models.TeachingAssignment{}, "meta": gin.H{"offset": offset, "limit": limit, "total": 0, "count": 0}})
				return
			}
			_, classIDs, err := ScopedClassIDs(ctxDB, actor)
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to resolve scope"})
				return
			}
			if len(classIDs) > 0 {
				query = query.Where("teacher_id = ? OR class_id IN ?", actor.UserID, classIDs)
			} else {
				query = query.Where("teacher_id = ?", actor.UserID)
			}
		case auth.RoleSiswa, auth.RoleOrangTua:
			_, classIDs, err := ScopedClassIDs(ctxDB, actor)
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to resolve scope"})
				return
			}
			if len(classIDs) == 0 {
				c.JSON(http.StatusOK, gin.H{"data": []models.TeachingAssignment{}, "meta": gin.H{"offset": offset, "limit": limit, "total": 0, "count": 0}})
				return
			}
			query = query.Where("class_id IN ?", classIDs)
		default:
			c.JSON(http.StatusForbidden, gin.H{"error": "forbidden"})
			return
		}
	}

	for param, col := range map[string]string{
		"academic_year_id": "academic_year_id",
		"semester_id":      "semester_id",
		"class_id":         "class_id",
		"subject_id":       "subject_id",
		"teacher_id":       "teacher_id",
	} {
		if val := strings.TrimSpace(c.Query(param)); val != "" {
			query = query.Where(col+" = ?", val)
		}
	}
	if activeParam := strings.TrimSpace(c.Query("is_active")); activeParam != "" {
		if strings.EqualFold(activeParam, "true") {
			query = query.Where("is_active = ?", true)
		} else if strings.EqualFold(activeParam, "false") {
			query = query.Where("is_active = ?", false)
		}
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to count teaching assignments"})
		return
	}

	var items []models.TeachingAssignment
	if err := query.Preload("Class").Preload("Subject").Preload("Teacher", selectTeacherSummary).
		Offset(offset).Limit(limit).Order("created_at desc").Find(&items).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load teaching assignments"})
		return
	}
	for i := range items {
		sanitizeTeacherProjection(items[i].Teacher)
	}

	c.JSON(http.StatusOK, gin.H{
		"data": items,
		"meta": gin.H{
			"offset": offset,
			"limit":  limit,
			"total":  total,
			"count":  len(items),
		},
	})
}

func (r *teachingAssignmentRepository) Create(c *gin.Context) {
	var input models.CreateTeachingAssignment
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	schoolID, _, ok := resolveWriteSchoolID(c, input.SchoolID)
	if !ok {
		return
	}

	ayID := strings.TrimSpace(input.AcademicYearID)
	semID := strings.TrimSpace(input.SemesterID)
	classID := strings.TrimSpace(input.ClassID)
	subjectID := strings.TrimSpace(input.SubjectID)
	teacherID := strings.TrimSpace(input.TeacherID)

	for name, val := range map[string]string{
		"academic_year_id": ayID,
		"semester_id":      semID,
		"class_id":         classID,
		"subject_id":       subjectID,
		"teacher_id":       teacherID,
	} {
		if !isValidUUID(val) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid " + name})
			return
		}
	}

	// Validate same-school FKs
	var ay models.AcademicYear
	if err := r.DB.Where("id = ? AND school_id = ?", ayID, *schoolID).First(&ay).Error(); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "academic_year not found in this school"})
		return
	}
	var sem models.Semester
	if err := r.DB.Where("id = ? AND school_id = ? AND academic_year_id = ?", semID, *schoolID, ayID).First(&sem).Error(); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "semester not found in this school and academic year"})
		return
	}
	var cls models.Class
	if err := r.DB.Where("id = ? AND school_id = ?", classID, *schoolID).First(&cls).Error(); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "class not found in this school"})
		return
	}
	var subj models.Book
	if err := r.DB.Where("id = ? AND school_id = ?", subjectID, *schoolID).First(&subj).Error(); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "subject not found in this school"})
		return
	}
	var teacher models.User
	if err := r.DB.Where("id = ? AND school_id = ?", teacherID, *schoolID).First(&teacher).Error(); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "teacher not found in this school"})
		return
	}
	if !isTeachingAssignableRole(teacher.Role) {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "teacher must have role guru_mapel, wali_kelas, or kepsek"})
		return
	}

	// Duplicate slot check -> 409 Conflict
	var dupCount int64
	if err := r.DB.Model(&models.TeachingAssignment{}).
		Where("school_id = ? AND academic_year_id = ? AND semester_id = ? AND class_id = ? AND subject_id = ?",
			*schoolID, ayID, semID, classID, subjectID).
		Count(&dupCount).Error; err == nil && dupCount > 0 {
		c.JSON(http.StatusConflict, gin.H{"error": "teaching assignment already exists for this class, subject, and term"})
		return
	}

	isActive := true
	if input.IsActive != nil {
		isActive = *input.IsActive
	}

	assignment := models.TeachingAssignment{
		SchoolID:       *schoolID,
		AcademicYearID: ayID,
		SemesterID:     semID,
		ClassID:        classID,
		SubjectID:      subjectID,
		TeacherID:      teacherID,
		IsActive:       isActive,
	}

	if err := r.DB.Transaction(func(tx database.Database) error {
		if err := tx.Create(&assignment).Error; err != nil {
			return err
		}
		return writeAuditLogChecked(tx, c, models.AuditLog{
			SchoolID:   schoolID,
			Action:     "teaching_assignment_created",
			EntityType: "teaching_assignment",
			EntityID:   assignment.ID,
			AfterJSON: auditJSON(map[string]any{
				"id":               assignment.ID,
				"academic_year_id": assignment.AcademicYearID,
				"semester_id":      assignment.SemesterID,
				"class_id":         assignment.ClassID,
				"subject_id":       assignment.SubjectID,
				"teacher_id":       assignment.TeacherID,
				"is_active":        assignment.IsActive,
			}),
		})
	}); err != nil {
		if isUniqueConstraintError(err) {
			c.JSON(http.StatusConflict, gin.H{"error": "teaching assignment already exists for this class, subject, and term"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create teaching assignment"})
		return
	}

	c.JSON(http.StatusCreated, gin.H{"data": assignment})
}

func (r *teachingAssignmentRepository) Update(c *gin.Context) {
	var input models.UpdateTeachingAssignment
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	schoolID, _, ok := resolveWriteSchoolID(c, input.SchoolID)
	if !ok {
		return
	}
	id := strings.TrimSpace(c.Param("id"))
	if !isValidUUID(id) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid teaching assignment id"})
		return
	}

	var existing models.TeachingAssignment
	if err := r.DB.Where("id = ? AND school_id = ?", id, *schoolID).First(&existing).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "teaching assignment not found"})
		return
	}

	updates := map[string]interface{}{}
	if tid := strings.TrimSpace(input.TeacherID); tid != "" {
		if !isValidUUID(tid) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid teacher_id"})
			return
		}
		var teacher models.User
		if err := r.DB.Where("id = ? AND school_id = ?", tid, *schoolID).First(&teacher).Error(); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "teacher not found in this school"})
			return
		}
		if !isTeachingAssignableRole(teacher.Role) {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "teacher must have role guru_mapel, wali_kelas, or kepsek"})
			return
		}
		updates["teacher_id"] = tid
	}
	if input.IsActive != nil {
		updates["is_active"] = *input.IsActive
	}

	if len(updates) == 0 {
		c.JSON(http.StatusOK, gin.H{"data": existing})
		return
	}

	if err := r.DB.Transaction(func(tx database.Database) error {
		if res := updateModelWhere(tx, &models.TeachingAssignment{}, "id = ? AND school_id = ?", []interface{}{existing.ID, *schoolID}, updates); res != nil && res.Error != nil {
			return res.Error
		}
		if newTID, ok := updates["teacher_id"].(string); ok && newTID != existing.TeacherID {
			if res := updateModelWhere(tx, &models.ClassSchedule{}, "teaching_assignment_id = ? AND school_id = ?", []interface{}{existing.ID, *schoolID}, map[string]interface{}{"teacher_id": newTID}); res != nil && res.Error != nil {
				return res.Error
			}
		}
		return writeAuditLogChecked(tx, c, models.AuditLog{
			SchoolID:   schoolID,
			Action:     "teaching_assignment_updated",
			EntityType: "teaching_assignment",
			EntityID:   existing.ID,
			BeforeJSON: auditJSON(map[string]any{"teacher_id": existing.TeacherID, "is_active": existing.IsActive}),
			AfterJSON:  auditJSON(updates),
		})
	}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update teaching assignment"})
		return
	}

	_ = r.DB.Where("id = ? AND school_id = ?", existing.ID, *schoolID).First(&existing).Error()
	c.JSON(http.StatusOK, gin.H{"data": existing})
}

func (r *teachingAssignmentRepository) Delete(c *gin.Context) {
	schoolID, _, ok := requireTenant(c)
	if !ok {
		return
	}
	id := strings.TrimSpace(c.Param("id"))
	if !isValidUUID(id) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid teaching assignment id"})
		return
	}

	var existing models.TeachingAssignment
	q := r.DB.Where("id = ?", id)
	if schoolID != nil {
		q = q.Where("school_id = ?", *schoolID)
	}
	if err := q.First(&existing).Error(); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "teaching assignment not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load teaching assignment"})
		return
	}

	effectiveSchoolID := schoolID
	if effectiveSchoolID == nil {
		sid := existing.SchoolID
		effectiveSchoolID = &sid
	}

	if err := r.DB.Transaction(func(tx database.Database) error {
		if err := tx.Where("teaching_assignment_id = ? AND school_id = ?", existing.ID, *effectiveSchoolID).Delete(&models.ClassSchedule{}).Error; err != nil {
			return err
		}
		if err := tx.Delete(&existing).Error; err != nil {
			return err
		}
		return writeAuditLogChecked(tx, c, models.AuditLog{
			SchoolID:   effectiveSchoolID,
			Action:     "teaching_assignment_deleted",
			EntityType: "teaching_assignment",
			EntityID:   existing.ID,
			BeforeJSON: auditJSON(map[string]any{
				"id":         existing.ID,
				"class_id":   existing.ClassID,
				"subject_id": existing.SubjectID,
				"teacher_id": existing.TeacherID,
			}),
		})
	}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete teaching assignment"})
		return
	}

	c.Status(http.StatusNoContent)
}
