package api

import (
	"errors"
	"net/http"
	"sort"
	"strings"
	"time"

	"golang-rest-api-template/pkg/auth"
	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/models"
	"golang-rest-api-template/pkg/sanitize"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type lmsClassroomRepository struct {
	DB database.Database
}

func NewLMSClassroomRepository(db database.Database) *lmsClassroomRepository {
	return &lmsClassroomRepository{DB: db}
}

type classroomSummaryDTO struct {
	ID              string `json:"id"`
	SchoolID        string `json:"school_id"`
	AcademicYearID  string `json:"academic_year_id"`
	SemesterID      string `json:"semester_id"`
	ClassID         string `json:"class_id"`
	ClassName       string `json:"class_name,omitempty"`
	SubjectID       string `json:"subject_id"`
	SubjectTitle    string `json:"subject_title,omitempty"`
	TeacherID       string `json:"teacher_id"`
	TeacherName     string `json:"teacher_name,omitempty"`
	IsActive        bool   `json:"is_active"`
	ModuleCount     int    `json:"module_count"`
	MaterialCount   int    `json:"material_count"`
	AssignmentCount int    `json:"assignment_count"`
}

// ListClassrooms handles GET /api/v1/lms/classrooms
func (r *lmsClassroomRepository) ListClassrooms(c *gin.Context) {
	ctxDB := requestDB(r.DB, c)
	actor, ok := resolveActor(ctxDB, c)
	if !ok {
		return
	}

	q := ctxDB.Model(&models.TeachingAssignment{}).Where("is_active = ?", true)
	if actor.SchoolID != nil && strings.TrimSpace(*actor.SchoolID) != "" {
		q = q.Where("school_id = ?", strings.TrimSpace(*actor.SchoolID))
	}
	if ayID := strings.TrimSpace(c.Query("academic_year_id")); ayID != "" {
		q = q.Where("academic_year_id = ?", ayID)
	}
	if semID := strings.TrimSpace(c.Query("semester_id")); semID != "" {
		q = q.Where("semester_id = ?", semID)
	}
	if classID := strings.TrimSpace(c.Query("class_id")); classID != "" {
		q = q.Where("class_id = ?", classID)
	}

	var allTAs []models.TeachingAssignment
	if err := q.Find(&allTAs).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load classrooms"})
		return
	}

	visible := make([]models.TeachingAssignment, 0, len(allTAs))
	for _, ta := range allTAs {
		allowed, _, err := CanAccessTeachingAssignment(ctxDB, actor, ta.ID)
		if err == nil && allowed {
			visible = append(visible, ta)
		}
	}

	isLearner := actor.Role == auth.RoleSiswa || actor.Role == auth.RoleOrangTua
	now := time.Now().UTC()

	out := make([]classroomSummaryDTO, 0, len(visible))
	for _, ta := range visible {
		dto := classroomSummaryDTO{
			ID:             ta.ID,
			SchoolID:       ta.SchoolID,
			AcademicYearID: ta.AcademicYearID,
			SemesterID:     ta.SemesterID,
			ClassID:        ta.ClassID,
			SubjectID:      ta.SubjectID,
			TeacherID:      ta.TeacherID,
			IsActive:       ta.IsActive,
		}
		var cls models.Class
		if err := ctxDB.Where("id = ?", ta.ClassID).First(&cls).Error(); err == nil {
			dto.ClassName = cls.Name
		}
		var subj models.Book
		if err := ctxDB.Where("id = ?", ta.SubjectID).First(&subj).Error(); err == nil {
			dto.SubjectTitle = subj.Title
		}
		var teacher models.User
		if err := ctxDB.Where("id = ?", ta.TeacherID).First(&teacher).Error(); err == nil {
			dto.TeacherName = firstNonEmpty(teacher.NamaLengkap, teacher.Username)
		}

		var mods []models.LMSModule
		_ = ctxDB.Model(&models.LMSModule{}).Where("school_id = ? AND teaching_assignment_id = ?", ta.SchoolID, ta.ID).Find(&mods).Error
		publishedModIDs := make(map[string]bool, len(mods))
		for _, m := range mods {
			if m.IsPublished {
				publishedModIDs[m.ID] = true
			}
			if !isLearner || m.IsPublished {
				dto.ModuleCount++
			}
		}

		var mats []models.LMSMaterial
		_ = ctxDB.Model(&models.LMSMaterial{}).Where("school_id = ? AND teaching_assignment_id = ?", ta.SchoolID, ta.ID).Find(&mats).Error
		for _, m := range mats {
			if !isLearner || (m.IsVisibleToLearners(now) && (m.ModuleID == nil || strings.TrimSpace(*m.ModuleID) == "" || publishedModIDs[strings.TrimSpace(*m.ModuleID)])) {
				dto.MaterialCount++
			}
		}

		var asgns []models.LMSAssignment
		_ = ctxDB.Model(&models.LMSAssignment{}).Where("school_id = ? AND teaching_assignment_id = ?", ta.SchoolID, ta.ID).Find(&asgns).Error
		for _, a := range asgns {
			if !isLearner || a.Status != models.LMSAssignmentStatusDraft {
				dto.AssignmentCount++
			}
		}

		out = append(out, dto)
	}

	c.JSON(http.StatusOK, gin.H{"data": out})
}

// GetClassroom handles GET /api/v1/lms/classrooms/:ta_id
func (r *lmsClassroomRepository) GetClassroom(c *gin.Context) {
	ctxDB := requestDB(r.DB, c)
	actor, ok := resolveActor(ctxDB, c)
	if !ok {
		return
	}
	taID := strings.TrimSpace(c.Param("ta_id"))
	if !isValidUUID(taID) {
		c.JSON(http.StatusNotFound, gin.H{"error": "classroom not found"})
		return
	}

	allowed, ta, err := CanAccessTeachingAssignment(ctxDB, actor, taID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to verify classroom access"})
		return
	}
	if !allowed || ta == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "classroom not found"})
		return
	}

	isLearner := actor.Role == auth.RoleSiswa || actor.Role == auth.RoleOrangTua
	now := time.Now().UTC()

	var cls models.Class
	_ = ctxDB.Where("id = ?", ta.ClassID).First(&cls).Error()
	var subj models.Book
	_ = ctxDB.Where("id = ?", ta.SubjectID).First(&subj).Error()
	var teacher models.User
	_ = ctxDB.Where("id = ?", ta.TeacherID).First(&teacher).Error()

	var allMods []models.LMSModule
	_ = ctxDB.Model(&models.LMSModule{}).
		Where("school_id = ? AND teaching_assignment_id = ?", ta.SchoolID, ta.ID).
		Find(&allMods).Error
	publishedModIDs := make(map[string]bool, len(allMods))
	mods := make([]models.LMSModule, 0, len(allMods))
	for _, m := range allMods {
		if m.IsPublished {
			publishedModIDs[m.ID] = true
		}
		if !isLearner || m.IsPublished {
			mods = append(mods, m)
		}
	}
	sort.Slice(mods, func(i, j int) bool {
		if mods[i].SortOrder != mods[j].SortOrder {
			return mods[i].SortOrder < mods[j].SortOrder
		}
		return mods[i].CreatedAt.Before(mods[j].CreatedAt)
	})

	var allMats []models.LMSMaterial
	_ = ctxDB.Model(&models.LMSMaterial{}).
		Where("school_id = ? AND teaching_assignment_id = ?", ta.SchoolID, ta.ID).
		Find(&allMats).Error
	mats := make([]models.LMSMaterial, 0, len(allMats))
	visibleMatIDs := make([]string, 0, len(allMats))
	for _, m := range allMats {
		if !isLearner || (m.IsVisibleToLearners(now) && (m.ModuleID == nil || strings.TrimSpace(*m.ModuleID) == "" || publishedModIDs[strings.TrimSpace(*m.ModuleID)])) {
			mats = append(mats, m)
			visibleMatIDs = append(visibleMatIDs, m.ID)
		}
	}
	sort.Slice(mats, func(i, j int) bool {
		if mats[i].SortOrder != mats[j].SortOrder {
			return mats[i].SortOrder < mats[j].SortOrder
		}
		return mats[i].CreatedAt.Before(mats[j].CreatedAt)
	})

	completedMaterialIDs := []string{}
	if actor.Role == auth.RoleSiswa && len(visibleMatIDs) > 0 {
		if studentID, sErr := resolveActorStudentID(ctxDB, actor); sErr == nil && studentID != "" {
			var progs []models.LMSMaterialProgress
			_ = ctxDB.Model(&models.LMSMaterialProgress{}).
				Where("school_id = ? AND student_id = ? AND status = ? AND material_id IN ?",
					ta.SchoolID, studentID, models.LMSProgressCompleted, visibleMatIDs).
				Find(&progs).Error
			for _, p := range progs {
				completedMaterialIDs = append(completedMaterialIDs, p.MaterialID)
			}
			completedMaterialIDs = dedupStrings(completedMaterialIDs)
			sort.Strings(completedMaterialIDs)
		}
	}

	var announcements []models.LMSAnnouncement
	_ = ctxDB.Model(&models.LMSAnnouncement{}).
		Where("school_id = ? AND teaching_assignment_id = ?", ta.SchoolID, ta.ID).
		Find(&announcements).Error
	sort.Slice(announcements, func(i, j int) bool {
		if announcements[i].IsPinned != announcements[j].IsPinned {
			return announcements[i].IsPinned
		}
		return announcements[i].CreatedAt.After(announcements[j].CreatedAt)
	})

	c.JSON(http.StatusOK, gin.H{
		"data": gin.H{
			"classroom": gin.H{
				"id":               ta.ID,
				"school_id":        ta.SchoolID,
				"academic_year_id": ta.AcademicYearID,
				"semester_id":      ta.SemesterID,
				"class_id":         ta.ClassID,
				"class_name":       cls.Name,
				"subject_id":       ta.SubjectID,
				"subject_title":    subj.Title,
				"teacher_id":       ta.TeacherID,
				"teacher_name":     firstNonEmpty(teacher.NamaLengkap, teacher.Username),
				"is_active":        ta.IsActive,
			},
			"modules":                mods,
			"materials":              mats,
			"announcements":          announcements,
			"completed_material_ids": completedMaterialIDs,
		},
	})
}

// ListModules handles GET /api/v1/lms/classrooms/:ta_id/modules
func (r *lmsClassroomRepository) ListModules(c *gin.Context) {
	ctxDB := requestDB(r.DB, c)
	actor, ok := resolveActor(ctxDB, c)
	if !ok {
		return
	}
	taID := strings.TrimSpace(c.Param("ta_id"))
	if !isValidUUID(taID) {
		c.JSON(http.StatusNotFound, gin.H{"error": "classroom not found"})
		return
	}
	allowed, ta, err := CanAccessTeachingAssignment(ctxDB, actor, taID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to verify classroom access"})
		return
	}
	if !allowed || ta == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "classroom not found"})
		return
	}

	var allMods []models.LMSModule
	if err := ctxDB.Model(&models.LMSModule{}).
		Where("school_id = ? AND teaching_assignment_id = ?", ta.SchoolID, ta.ID).
		Find(&allMods).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load modules"})
		return
	}

	isLearner := actor.Role == auth.RoleSiswa || actor.Role == auth.RoleOrangTua
	mods := make([]models.LMSModule, 0, len(allMods))
	for _, m := range allMods {
		if !isLearner || m.IsPublished {
			mods = append(mods, m)
		}
	}
	sort.Slice(mods, func(i, j int) bool {
		if mods[i].SortOrder != mods[j].SortOrder {
			return mods[i].SortOrder < mods[j].SortOrder
		}
		return mods[i].CreatedAt.Before(mods[j].CreatedAt)
	})

	c.JSON(http.StatusOK, gin.H{"data": mods})
}

type createLMSModuleRequest struct {
	Title       string `json:"title" binding:"required"`
	Description string `json:"description"`
	SortOrder   int    `json:"sort_order"`
	IsPublished *bool  `json:"is_published"`
}

// CreateModule handles POST /api/v1/lms/classrooms/:ta_id/modules
func (r *lmsClassroomRepository) CreateModule(c *gin.Context) {
	ctxDB := requestDB(r.DB, c)
	actor, ok := resolveActor(ctxDB, c)
	if !ok {
		return
	}
	taID := strings.TrimSpace(c.Param("ta_id"))
	if !isValidUUID(taID) {
		c.JSON(http.StatusNotFound, gin.H{"error": "classroom not found"})
		return
	}
	allowed, ta, err := CanManageTeachingAssignment(ctxDB, actor, taID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to verify authorization"})
		return
	}
	if !allowed || ta == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "classroom not found"})
		return
	}

	var req createLMSModuleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	title := strings.TrimSpace(req.Title)
	if title == "" || len(title) > 200 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "title is required (max 200 chars)"})
		return
	}

	isPublished := true
	if req.IsPublished != nil {
		isPublished = *req.IsPublished
	}
	var createdBy *string
	if isValidUUID(actor.UserID) {
		uid := actor.UserID
		createdBy = &uid
	}

	mod := models.LMSModule{
		UUIDPrimaryKey:       models.UUIDPrimaryKey{ID: uuid.NewString()},
		SchoolID:             ta.SchoolID,
		TeachingAssignmentID: ta.ID,
		Title:                title,
		Description:          sanitize.HTML(req.Description),
		SortOrder:            req.SortOrder,
		IsPublished:          isPublished,
		CreatedBy:            createdBy,
	}

	if err := ctxDB.Create(&mod).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create module"})
		return
	}
	// GORM omits false bools on columns with `default:true`; persist explicit false.
	if !isPublished {
		if res := updateModelWhere(ctxDB, &models.LMSModule{}, "id = ? AND school_id = ?", []interface{}{mod.ID, mod.SchoolID}, map[string]interface{}{
			"is_published": false,
		}); res != nil && res.Error != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to save module publish state"})
			return
		}
		mod.IsPublished = false
	}
	c.JSON(http.StatusCreated, gin.H{"data": mod})
}

type updateLMSModuleRequest struct {
	Title       *string `json:"title"`
	Description *string `json:"description"`
	SortOrder   *int    `json:"sort_order"`
	IsPublished *bool   `json:"is_published"`
}

// UpdateModule handles PUT /api/v1/lms/modules/:id
func (r *lmsClassroomRepository) UpdateModule(c *gin.Context) {
	ctxDB := requestDB(r.DB, c)
	actor, ok := resolveActor(ctxDB, c)
	if !ok {
		return
	}
	modID := strings.TrimSpace(c.Param("id"))
	if !isValidUUID(modID) {
		c.JSON(http.StatusNotFound, gin.H{"error": "module not found"})
		return
	}

	var mod models.LMSModule
	q := ctxDB.Where("id = ?", modID)
	if actor.Role != auth.RoleSuperAdmin {
		if actor.SchoolID == nil || strings.TrimSpace(*actor.SchoolID) == "" {
			c.JSON(http.StatusNotFound, gin.H{"error": "module not found"})
			return
		}
		q = q.Where("school_id = ?", strings.TrimSpace(*actor.SchoolID))
	}
	if err := q.First(&mod).Error(); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "module not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load module"})
		return
	}

	allowed, _, err := CanManageTeachingAssignment(ctxDB, actor, mod.TeachingAssignmentID)
	if err != nil || !allowed {
		c.JSON(http.StatusNotFound, gin.H{"error": "module not found"})
		return
	}

	var req updateLMSModuleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	updates := map[string]interface{}{"updated_at": time.Now().UTC()}
	if req.Title != nil {
		t := strings.TrimSpace(*req.Title)
		if t == "" || len(t) > 200 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "title must be 1..200 chars"})
			return
		}
		updates["title"] = t
		mod.Title = t
	}
	if req.Description != nil {
		cleanDesc := sanitize.HTML(*req.Description)
		updates["description"] = cleanDesc
		mod.Description = cleanDesc
	}
	if req.SortOrder != nil {
		updates["sort_order"] = *req.SortOrder
		mod.SortOrder = *req.SortOrder
	}
	if req.IsPublished != nil {
		updates["is_published"] = *req.IsPublished
		mod.IsPublished = *req.IsPublished
	}

	if res := updateModelWhere(ctxDB, &models.LMSModule{}, "id = ? AND school_id = ?", []interface{}{mod.ID, mod.SchoolID}, updates); res != nil && res.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update module"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": mod})
}

// DeleteModule handles DELETE /api/v1/lms/modules/:id
func (r *lmsClassroomRepository) DeleteModule(c *gin.Context) {
	ctxDB := requestDB(r.DB, c)
	actor, ok := resolveActor(ctxDB, c)
	if !ok {
		return
	}
	modID := strings.TrimSpace(c.Param("id"))
	if !isValidUUID(modID) {
		c.JSON(http.StatusNotFound, gin.H{"error": "module not found"})
		return
	}

	var mod models.LMSModule
	q := ctxDB.Where("id = ?", modID)
	if actor.Role != auth.RoleSuperAdmin {
		if actor.SchoolID == nil || strings.TrimSpace(*actor.SchoolID) == "" {
			c.JSON(http.StatusNotFound, gin.H{"error": "module not found"})
			return
		}
		q = q.Where("school_id = ?", strings.TrimSpace(*actor.SchoolID))
	}
	if err := q.First(&mod).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "module not found"})
		return
	}
	allowed, _, err := CanManageTeachingAssignment(ctxDB, actor, mod.TeachingAssignmentID)
	if err != nil || !allowed {
		c.JSON(http.StatusNotFound, gin.H{"error": "module not found"})
		return
	}

	if err := ctxDB.Where("id = ? AND school_id = ?", mod.ID, mod.SchoolID).Delete(&models.LMSModule{}).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete module"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "module deleted"})
}
