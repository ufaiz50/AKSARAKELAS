package api

import (
	"errors"
	"fmt"
	"net/http"
	"regexp"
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

type lmsMaterialRepository struct {
	DB database.Database
}

func NewLMSMaterialRepository(db database.Database) *lmsMaterialRepository {
	return &lmsMaterialRepository{DB: db}
}

type createLMSMaterialRequest struct {
	ModuleID      *string    `json:"module_id"`
	Title         string     `json:"title" binding:"required"`
	ContentType   string     `json:"content_type"`
	BodyHTML      string     `json:"body_html"`
	ExternalURL   string     `json:"external_url"`
	MediaObjectID *string    `json:"media_object_id"`
	Status        string     `json:"status"`
	PublishAt     *time.Time `json:"publish_at"`
	SortOrder     int        `json:"sort_order"`
}

func isValidMaterialContentType(ct string) bool {
	switch ct {
	case models.LMSMaterialTypeRichText, models.LMSMaterialTypeFile, models.LMSMaterialTypeLink, models.LMSMaterialTypeVideoEmbed:
		return true
	default:
		return false
	}
}

func isValidMaterialStatus(st string) bool {
	switch st {
	case models.LMSMaterialStatusDraft, models.LMSMaterialStatusScheduled, models.LMSMaterialStatusPublished, models.LMSMaterialStatusArchived:
		return true
	default:
		return false
	}
}

var reInlineMediaStreamID = regexp.MustCompile(`(?i)/api/v1/media/([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})/stream`)

// extractInlineMediaIDs extracts deduplicated internal media UUIDs referenced via
// /api/v1/media/<uuid>/stream inside sanitized rich-text HTML.
func extractInlineMediaIDs(html string) []string {
	matches := reInlineMediaStreamID.FindAllStringSubmatch(html, -1)
	if len(matches) == 0 {
		return nil
	}
	ids := make([]string, 0, len(matches))
	for _, m := range matches {
		if len(m) == 2 {
			id := strings.ToLower(strings.TrimSpace(m[1]))
			if isValidUUID(id) {
				ids = append(ids, id)
			}
		}
	}
	return dedupStrings(ids)
}

// canActorBindLMSMedia verifies F2-SEC-05 ownership before rebinding a media object:
// allowed ONLY when (1) unowned AND uploaded by actor (or admin-like), OR
// (2) already owned by the exact same target entity.
func canActorBindLMSMedia(obj models.MediaObject, actor ActorContext, targetOwnerType, targetOwnerID string) bool {
	ownerType := strings.ToLower(strings.TrimSpace(obj.OwnerEntityType))
	ownerID := ""
	if obj.OwnerEntityID != nil {
		ownerID = strings.TrimSpace(*obj.OwnerEntityID)
	}
	if ownerID == "" || ownerType == "" {
		if auth.IsAdminLike(actor.Role) {
			return true
		}
		return obj.UploaderUserID != nil &&
			strings.TrimSpace(actor.UserID) != "" &&
			strings.TrimSpace(*obj.UploaderUserID) == strings.TrimSpace(actor.UserID)
	}
	return strings.TrimSpace(targetOwnerID) != "" &&
		ownerType == strings.ToLower(strings.TrimSpace(targetOwnerType)) &&
		ownerID == strings.TrimSpace(targetOwnerID)
}

// validateBindableLMSMedia validates explicit media_object_id and inline rich-text
// media references for school membership, lms_material scope, and F2-SEC-05 ownership.
func validateBindableLMSMedia(
	db database.Database,
	schoolID string,
	actor ActorContext,
	explicitMediaID *string,
	htmlContent string,
	targetOwnerType string,
	targetOwnerID string,
) ([]string, int, string) {
	candidates := make([]string, 0, 4)
	if explicitMediaID != nil && strings.TrimSpace(*explicitMediaID) != "" {
		if !isValidUUID(*explicitMediaID) {
			return nil, http.StatusBadRequest, "invalid media_object_id"
		}
		candidates = append(candidates, strings.TrimSpace(*explicitMediaID))
	}
	if strings.TrimSpace(htmlContent) != "" {
		candidates = append(candidates, extractInlineMediaIDs(htmlContent)...)
	}
	candidates = dedupStrings(candidates)
	if len(candidates) == 0 {
		return nil, 0, ""
	}
	for _, mid := range candidates {
		var obj models.MediaObject
		if err := db.Where("id = ? AND school_id = ?", mid, schoolID).First(&obj).Error(); err != nil {
			return nil, http.StatusBadRequest, "media_object_id not found in school"
		}
		if strings.ToLower(strings.TrimSpace(obj.Scope)) != models.MediaScopeLMSMaterial {
			return nil, http.StatusBadRequest, "media_object_id must have scope lms_material"
		}
		if !canActorBindLMSMedia(obj, actor, targetOwnerType, targetOwnerID) {
			return nil, http.StatusForbidden, "forbidden: media object belongs to another user or entity"
		}
	}
	return candidates, 0, ""
}

// isMaterialParentModulePublished checks INFO 2: if a material belongs to a module,
// learners may only access it when the parent module has is_published = true.
func isMaterialParentModulePublished(db database.Database, mat models.LMSMaterial) bool {
	if mat.ModuleID == nil || strings.TrimSpace(*mat.ModuleID) == "" {
		return true
	}
	var mod models.LMSModule
	if err := db.Where("id = ? AND school_id = ?", strings.TrimSpace(*mat.ModuleID), mat.SchoolID).First(&mod).Error(); err != nil {
		return false
	}
	return mod.IsPublished
}

func rebindMediaOwner(tx database.Database, schoolID, mediaID, expectedScope, ownerType, ownerID string) error {
	var obj models.MediaObject
	if err := tx.Where("id = ? AND school_id = ?", mediaID, schoolID).First(&obj).Error(); err != nil {
		return fmt.Errorf("media object not found")
	}
	if expectedScope != "" && strings.ToLower(strings.TrimSpace(obj.Scope)) != expectedScope {
		return fmt.Errorf("media object has incompatible scope")
	}
	res := updateModelWhere(
		tx,
		&models.MediaObject{},
		"id = ? AND school_id = ?",
		[]interface{}{obj.ID, schoolID},
		map[string]interface{}{
			"owner_entity_type": ownerType,
			"owner_entity_id":   ownerID,
		},
	)
	if res != nil && res.Error != nil {
		return res.Error
	}
	return nil
}

// CreateMaterial handles POST /api/v1/lms/classrooms/:ta_id/materials
func (r *lmsMaterialRepository) CreateMaterial(c *gin.Context) {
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

	var req createLMSMaterialRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	title := strings.TrimSpace(req.Title)
	if title == "" || len(title) > 255 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "title is required (max 255 chars)"})
		return
	}

	contentType := strings.ToLower(strings.TrimSpace(req.ContentType))
	if contentType == "" {
		contentType = models.LMSMaterialTypeRichText
	}
	if !isValidMaterialContentType(contentType) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid content_type"})
		return
	}

	status := strings.ToLower(strings.TrimSpace(req.Status))
	if status == "" {
		status = models.LMSMaterialStatusDraft
	}
	if !isValidMaterialStatus(status) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid status"})
		return
	}
	if status == models.LMSMaterialStatusScheduled && (req.PublishAt == nil || req.PublishAt.IsZero()) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "publish_at is required when status is scheduled"})
		return
	}

	extURL := strings.TrimSpace(req.ExternalURL)
	if extURL != "" && !sanitize.IsSafeExternalURL(extURL) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "external_url must use http or https"})
		return
	}

	modID := normalizeOptionalID(req.ModuleID)
	if modID != nil {
		if !isValidUUID(*modID) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid module_id"})
			return
		}
		var mod models.LMSModule
		if err := ctxDB.Where("id = ? AND school_id = ? AND teaching_assignment_id = ?", *modID, ta.SchoolID, ta.ID).First(&mod).Error(); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "module_id not found in this classroom"})
			return
		}
	}

	cleanBody := sanitize.HTML(req.BodyHTML)
	mediaID := normalizeOptionalID(req.MediaObjectID)
	bindMediaIDs, mediaStatus, mediaErr := validateBindableLMSMedia(ctxDB, ta.SchoolID, actor, mediaID, cleanBody, "lms_material", "")
	if mediaStatus != 0 {
		c.JSON(mediaStatus, gin.H{"error": mediaErr})
		return
	}

	var createdBy *string
	if isValidUUID(actor.UserID) {
		uid := actor.UserID
		createdBy = &uid
	}

	mat := models.LMSMaterial{
		UUIDPrimaryKey:       models.UUIDPrimaryKey{ID: uuid.NewString()},
		SchoolID:             ta.SchoolID,
		TeachingAssignmentID: ta.ID,
		ModuleID:             modID,
		Title:                title,
		ContentType:          contentType,
		BodyHTML:             cleanBody,
		ExternalURL:          extURL,
		MediaObjectID:        mediaID,
		Status:               status,
		PublishAt:            req.PublishAt,
		SortOrder:            req.SortOrder,
		CreatedBy:            createdBy,
	}

	if err := ctxDB.Transaction(func(tx database.Database) error {
		if err := tx.Create(&mat).Error; err != nil {
			return err
		}
		for _, mid := range bindMediaIDs {
			if err := rebindMediaOwner(tx, ta.SchoolID, mid, models.MediaScopeLMSMaterial, "lms_material", mat.ID); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create material"})
		return
	}

	if mat.Status == models.LMSMaterialStatusPublished {
		NotifyClassLearnersAndParents(ctxDB, ta.SchoolID, ta.ClassID, false, NotificationPayload{
			Category:   models.NotificationCategoryMaterialPublished,
			Title:      "Materi baru: " + mat.Title,
			Body:       "Guru telah mempublikasikan materi pembelajaran baru.",
			EntityType: "lms_material",
			EntityID:   mat.ID,
			ActionURL:  "/kelas/" + ta.ID + "?tab=materials",
			Metadata: map[string]any{
				"teaching_assignment_id": ta.ID,
				"material_id":            mat.ID,
			},
		})
	}

	c.JSON(http.StatusCreated, gin.H{"data": mat})
}

// GetMaterial handles GET /api/v1/lms/materials/:id
func (r *lmsMaterialRepository) GetMaterial(c *gin.Context) {
	ctxDB := requestDB(r.DB, c)
	actor, ok := resolveActor(ctxDB, c)
	if !ok {
		return
	}
	matID := strings.TrimSpace(c.Param("id"))
	if !isValidUUID(matID) {
		c.JSON(http.StatusNotFound, gin.H{"error": "material not found"})
		return
	}

	var mat models.LMSMaterial
	q := ctxDB.Where("id = ?", matID)
	if actor.Role != auth.RoleSuperAdmin {
		if actor.SchoolID == nil || strings.TrimSpace(*actor.SchoolID) == "" {
			c.JSON(http.StatusNotFound, gin.H{"error": "material not found"})
			return
		}
		q = q.Where("school_id = ?", strings.TrimSpace(*actor.SchoolID))
	}
	if err := q.First(&mat).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "material not found"})
		return
	}

	allowed, _, err := CanAccessTeachingAssignment(ctxDB, actor, mat.TeachingAssignmentID)
	if err != nil || !allowed {
		c.JSON(http.StatusNotFound, gin.H{"error": "material not found"})
		return
	}

	if actor.Role == auth.RoleSiswa || actor.Role == auth.RoleOrangTua {
		if !mat.IsVisibleToLearners(time.Now().UTC()) || !isMaterialParentModulePublished(ctxDB, mat) {
			c.JSON(http.StatusNotFound, gin.H{"error": "material not found"})
			return
		}
	}

	c.JSON(http.StatusOK, gin.H{"data": mat})
}

type updateLMSMaterialRequest struct {
	ModuleID      *string    `json:"module_id"`
	Title         *string    `json:"title"`
	ContentType   *string    `json:"content_type"`
	BodyHTML      *string    `json:"body_html"`
	ExternalURL   *string    `json:"external_url"`
	MediaObjectID *string    `json:"media_object_id"`
	Status        *string    `json:"status"`
	PublishAt     *time.Time `json:"publish_at"`
	SortOrder     *int       `json:"sort_order"`
}

// UpdateMaterial handles PUT /api/v1/lms/materials/:id
func (r *lmsMaterialRepository) UpdateMaterial(c *gin.Context) {
	ctxDB := requestDB(r.DB, c)
	actor, ok := resolveActor(ctxDB, c)
	if !ok {
		return
	}
	matID := strings.TrimSpace(c.Param("id"))
	if !isValidUUID(matID) {
		c.JSON(http.StatusNotFound, gin.H{"error": "material not found"})
		return
	}

	var mat models.LMSMaterial
	q := ctxDB.Where("id = ?", matID)
	if actor.Role != auth.RoleSuperAdmin {
		if actor.SchoolID == nil || strings.TrimSpace(*actor.SchoolID) == "" {
			c.JSON(http.StatusNotFound, gin.H{"error": "material not found"})
			return
		}
		q = q.Where("school_id = ?", strings.TrimSpace(*actor.SchoolID))
	}
	if err := q.First(&mat).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "material not found"})
		return
	}

	allowed, ta, err := CanManageTeachingAssignment(ctxDB, actor, mat.TeachingAssignmentID)
	if err != nil || !allowed || ta == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "material not found"})
		return
	}

	prevStatus := mat.Status
	var req updateLMSMaterialRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	updates := map[string]interface{}{"updated_at": time.Now().UTC()}
	if req.Title != nil {
		t := strings.TrimSpace(*req.Title)
		if t == "" || len(t) > 255 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "title must be 1..255 chars"})
			return
		}
		updates["title"] = t
		mat.Title = t
	}
	if req.ContentType != nil {
		ct := strings.ToLower(strings.TrimSpace(*req.ContentType))
		if !isValidMaterialContentType(ct) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid content_type"})
			return
		}
		updates["content_type"] = ct
		mat.ContentType = ct
	}
	if req.BodyHTML != nil {
		clean := sanitize.HTML(*req.BodyHTML)
		updates["body_html"] = clean
		mat.BodyHTML = clean
	}
	if req.ExternalURL != nil {
		ext := strings.TrimSpace(*req.ExternalURL)
		if ext != "" && !sanitize.IsSafeExternalURL(ext) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "external_url must use http or https"})
			return
		}
		updates["external_url"] = ext
		mat.ExternalURL = ext
	}
	if req.ModuleID != nil {
		mid := normalizeOptionalID(req.ModuleID)
		if mid != nil {
			if !isValidUUID(*mid) {
				c.JSON(http.StatusBadRequest, gin.H{"error": "invalid module_id"})
				return
			}
			var mod models.LMSModule
			if err := ctxDB.Where("id = ? AND school_id = ? AND teaching_assignment_id = ?", *mid, mat.SchoolID, mat.TeachingAssignmentID).First(&mod).Error(); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "module_id not found in this classroom"})
				return
			}
		}
		updates["module_id"] = mid
		mat.ModuleID = mid
	}
	if req.Status != nil {
		st := strings.ToLower(strings.TrimSpace(*req.Status))
		if !isValidMaterialStatus(st) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid status"})
			return
		}
		updates["status"] = st
		mat.Status = st
	}
	if req.PublishAt != nil {
		updates["publish_at"] = req.PublishAt
		mat.PublishAt = req.PublishAt
	}
	if mat.Status == models.LMSMaterialStatusScheduled && (mat.PublishAt == nil || mat.PublishAt.IsZero()) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "publish_at is required when status is scheduled"})
		return
	}
	if req.SortOrder != nil {
		updates["sort_order"] = *req.SortOrder
		mat.SortOrder = *req.SortOrder
	}

	var newMediaID *string
	if req.MediaObjectID != nil {
		newMediaID = normalizeOptionalID(req.MediaObjectID)
		updates["media_object_id"] = newMediaID
		mat.MediaObjectID = newMediaID
	}

	inlineHTMLToValidate := ""
	if req.BodyHTML != nil {
		inlineHTMLToValidate = mat.BodyHTML
	}
	bindMediaIDs, mediaStatus, mediaErr := validateBindableLMSMedia(ctxDB, mat.SchoolID, actor, newMediaID, inlineHTMLToValidate, "lms_material", mat.ID)
	if mediaStatus != 0 {
		c.JSON(mediaStatus, gin.H{"error": mediaErr})
		return
	}

	if err := ctxDB.Transaction(func(tx database.Database) error {
		if res := updateModelWhere(tx, &models.LMSMaterial{}, "id = ? AND school_id = ?", []interface{}{mat.ID, mat.SchoolID}, updates); res != nil && res.Error != nil {
			return res.Error
		}
		for _, mid := range bindMediaIDs {
			if err := rebindMediaOwner(tx, mat.SchoolID, mid, models.MediaScopeLMSMaterial, "lms_material", mat.ID); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update material"})
		return
	}

	if prevStatus != models.LMSMaterialStatusPublished && mat.Status == models.LMSMaterialStatusPublished {
		NotifyClassLearnersAndParents(ctxDB, ta.SchoolID, ta.ClassID, false, NotificationPayload{
			Category:   models.NotificationCategoryMaterialPublished,
			Title:      "Materi baru: " + mat.Title,
			Body:       "Guru telah mempublikasikan materi pembelajaran baru.",
			EntityType: "lms_material",
			EntityID:   mat.ID,
			ActionURL:  "/kelas/" + ta.ID + "?tab=materials",
			Metadata: map[string]any{
				"teaching_assignment_id": ta.ID,
				"material_id":            mat.ID,
			},
		})
	}

	c.JSON(http.StatusOK, gin.H{"data": mat})
}

// DeleteMaterial handles DELETE /api/v1/lms/materials/:id
func (r *lmsMaterialRepository) DeleteMaterial(c *gin.Context) {
	ctxDB := requestDB(r.DB, c)
	actor, ok := resolveActor(ctxDB, c)
	if !ok {
		return
	}
	matID := strings.TrimSpace(c.Param("id"))
	if !isValidUUID(matID) {
		c.JSON(http.StatusNotFound, gin.H{"error": "material not found"})
		return
	}

	var mat models.LMSMaterial
	q := ctxDB.Where("id = ?", matID)
	if actor.Role != auth.RoleSuperAdmin {
		if actor.SchoolID == nil || strings.TrimSpace(*actor.SchoolID) == "" {
			c.JSON(http.StatusNotFound, gin.H{"error": "material not found"})
			return
		}
		q = q.Where("school_id = ?", strings.TrimSpace(*actor.SchoolID))
	}
	if err := q.First(&mat).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "material not found"})
		return
	}
	allowed, _, err := CanManageTeachingAssignment(ctxDB, actor, mat.TeachingAssignmentID)
	if err != nil || !allowed {
		c.JSON(http.StatusNotFound, gin.H{"error": "material not found"})
		return
	}

	if err := ctxDB.Where("id = ? AND school_id = ?", mat.ID, mat.SchoolID).Delete(&models.LMSMaterial{}).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete material"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "material deleted"})
}

type recordMaterialProgressRequest struct {
	Status string `json:"status"` // "viewed" or "completed"
}

// RecordProgress handles POST /api/v1/lms/materials/:id/progress (siswa only)
func (r *lmsMaterialRepository) RecordProgress(c *gin.Context) {
	ctxDB := requestDB(r.DB, c)
	actor, ok := resolveActor(ctxDB, c)
	if !ok {
		return
	}
	if actor.Role != auth.RoleSiswa {
		c.JSON(http.StatusForbidden, gin.H{"error": "only students can record material progress"})
		return
	}
	studentID, err := resolveActorStudentID(ctxDB, actor)
	if err != nil || studentID == "" {
		c.JSON(http.StatusForbidden, gin.H{"error": "student identity not found"})
		return
	}

	matID := strings.TrimSpace(c.Param("id"))
	if !isValidUUID(matID) {
		c.JSON(http.StatusNotFound, gin.H{"error": "material not found"})
		return
	}
	var mat models.LMSMaterial
	if err := ctxDB.Where("id = ? AND school_id = ?", matID, strings.TrimSpace(*actor.SchoolID)).First(&mat).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "material not found"})
		return
	}

	allowed, _, err := CanAccessTeachingAssignment(ctxDB, actor, mat.TeachingAssignmentID)
	if err != nil || !allowed || !mat.IsVisibleToLearners(time.Now().UTC()) || !isMaterialParentModulePublished(ctxDB, mat) {
		c.JSON(http.StatusNotFound, gin.H{"error": "material not found"})
		return
	}

	var req recordMaterialProgressRequest
	_ = c.ShouldBindJSON(&req)
	status := strings.ToLower(strings.TrimSpace(req.Status))
	if status == "" {
		status = models.LMSProgressViewed
	}
	if status != models.LMSProgressViewed && status != models.LMSProgressCompleted {
		c.JSON(http.StatusBadRequest, gin.H{"error": "status must be viewed or completed"})
		return
	}

	now := time.Now().UTC()
	var existing models.LMSMaterialProgress
	if err := ctxDB.Where("school_id = ? AND material_id = ? AND student_id = ?", mat.SchoolID, mat.ID, studentID).First(&existing).Error(); err != nil {
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to check progress"})
			return
		}
		var completedAt *time.Time
		if status == models.LMSProgressCompleted {
			completedAt = &now
		}
		prog := models.LMSMaterialProgress{
			UUIDPrimaryKey: models.UUIDPrimaryKey{ID: uuid.NewString()},
			SchoolID:       mat.SchoolID,
			MaterialID:     mat.ID,
			StudentID:      studentID,
			Status:         status,
			ViewedAt:       now,
			CompletedAt:    completedAt,
		}
		if err := ctxDB.Create(&prog).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to save progress"})
			return
		}
		c.JSON(http.StatusCreated, gin.H{"data": prog})
		return
	}

	// Never downgrade "completed" back to "viewed"
	nextStatus := existing.Status
	completedAt := existing.CompletedAt
	if status == models.LMSProgressCompleted {
		nextStatus = models.LMSProgressCompleted
		if completedAt == nil {
			completedAt = &now
		}
	}

	updates := map[string]interface{}{
		"status":       nextStatus,
		"completed_at": completedAt,
		"updated_at":   now,
	}
	if res := updateModelWhere(ctxDB, &models.LMSMaterialProgress{}, "id = ? AND school_id = ?", []interface{}{existing.ID, mat.SchoolID}, updates); res != nil && res.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update progress"})
		return
	}
	existing.Status = nextStatus
	existing.CompletedAt = completedAt
	c.JSON(http.StatusOK, gin.H{"data": existing})
}

// ClassroomProgress handles GET /api/v1/lms/classrooms/:ta_id/progress
func (r *lmsMaterialRepository) ClassroomProgress(c *gin.Context) {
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
	if err != nil || !allowed || ta == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "classroom not found"})
		return
	}

	now := time.Now().UTC()
	var allMats []models.LMSMaterial
	_ = ctxDB.Model(&models.LMSMaterial{}).
		Where("school_id = ? AND teaching_assignment_id = ?", ta.SchoolID, ta.ID).
		Find(&allMats).Error

	var allMods []models.LMSModule
	_ = ctxDB.Model(&models.LMSModule{}).
		Where("school_id = ? AND teaching_assignment_id = ?", ta.SchoolID, ta.ID).
		Find(&allMods).Error
	publishedModIDs := make(map[string]bool, len(allMods))
	for _, mod := range allMods {
		if mod.IsPublished {
			publishedModIDs[mod.ID] = true
		}
	}

	pubMatIDs := make([]string, 0, len(allMats))
	for _, m := range allMats {
		if m.IsVisibleToLearners(now) && (m.ModuleID == nil || strings.TrimSpace(*m.ModuleID) == "" || publishedModIDs[strings.TrimSpace(*m.ModuleID)]) {
			pubMatIDs = append(pubMatIDs, m.ID)
		}
	}

	// Determine target students (learner/parent strictly scoped to own/child; staff sees class students).
	var targetStudentIDs []string
	if actor.Role == auth.RoleSiswa || actor.Role == auth.RoleOrangTua {
		_, ids, err := ScopedStudentIDs(ctxDB, actor)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to resolve student scope"})
			return
		}
		targetStudentIDs = ids
	} else {
		var enrollments []models.StudentEnrollment
		_ = ctxDB.Model(&models.StudentEnrollment{}).
			Where("school_id = ? AND class_id = ? AND is_active = ?", ta.SchoolID, ta.ClassID, true).
			Find(&enrollments).Error
		for _, e := range enrollments {
			targetStudentIDs = append(targetStudentIDs, e.StudentID)
		}
		var direct []models.Student
		_ = ctxDB.Model(&models.Student{}).Where("school_id = ? AND class_id = ?", ta.SchoolID, ta.ClassID).Find(&direct).Error
		for _, st := range direct {
			targetStudentIDs = append(targetStudentIDs, st.ID)
		}
		targetStudentIDs = dedupStrings(targetStudentIDs)
	}

	var students []models.Student
	if len(targetStudentIDs) > 0 {
		_ = ctxDB.Model(&models.Student{}).
			Where("school_id = ? AND id IN ?", ta.SchoolID, targetStudentIDs).
			Find(&students).Error
	}
	sort.Slice(students, func(i, j int) bool {
		return strings.ToLower(students[i].Nama) < strings.ToLower(students[j].Nama)
	})

	var progresses []models.LMSMaterialProgress
	if len(pubMatIDs) > 0 && len(targetStudentIDs) > 0 {
		_ = ctxDB.Model(&models.LMSMaterialProgress{}).
			Where("school_id = ? AND material_id IN ? AND student_id IN ?", ta.SchoolID, pubMatIDs, targetStudentIDs).
			Find(&progresses).Error
	}

	type studentProgressSummary struct {
		StudentID      string `json:"student_id"`
		StudentName    string `json:"student_name"`
		TotalMaterials int    `json:"total_materials"`
		ViewedCount    int    `json:"viewed_count"`
		CompletedCount int    `json:"completed_count"`
	}

	viewedByStudent := map[string]int{}
	completedByStudent := map[string]int{}
	for _, p := range progresses {
		viewedByStudent[p.StudentID]++
		if p.Status == models.LMSProgressCompleted {
			completedByStudent[p.StudentID]++
		}
	}

	rows := make([]studentProgressSummary, 0, len(students))
	for _, st := range students {
		rows = append(rows, studentProgressSummary{
			StudentID:      st.ID,
			StudentName:    st.Nama,
			TotalMaterials: len(pubMatIDs),
			ViewedCount:    viewedByStudent[st.ID],
			CompletedCount: completedByStudent[st.ID],
		})
	}

	c.JSON(http.StatusOK, gin.H{
		"data": gin.H{
			"teaching_assignment_id": ta.ID,
			"published_materials":    len(pubMatIDs),
			"students":               rows,
		},
	})
}
