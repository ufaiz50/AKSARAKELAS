package api

import (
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
)

type lmsAnnouncementRepository struct {
	DB database.Database
}

func NewLMSAnnouncementRepository(db database.Database) *lmsAnnouncementRepository {
	return &lmsAnnouncementRepository{DB: db}
}

// ListAnnouncements handles GET /api/v1/lms/classrooms/:ta_id/announcements
func (r *lmsAnnouncementRepository) ListAnnouncements(c *gin.Context) {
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

	var list []models.LMSAnnouncement
	if err := ctxDB.Model(&models.LMSAnnouncement{}).
		Where("school_id = ? AND teaching_assignment_id = ?", ta.SchoolID, ta.ID).
		Find(&list).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load announcements"})
		return
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].IsPinned != list[j].IsPinned {
			return list[i].IsPinned
		}
		return list[i].CreatedAt.After(list[j].CreatedAt)
	})
	c.JSON(http.StatusOK, gin.H{"data": list})
}

type createLMSAnnouncementRequest struct {
	Title         string  `json:"title" binding:"required"`
	BodyHTML      string  `json:"body_html" binding:"required"`
	IsPinned      bool    `json:"is_pinned"`
	MediaObjectID *string `json:"media_object_id"`
}

// CreateAnnouncement handles POST /api/v1/lms/classrooms/:ta_id/announcements
func (r *lmsAnnouncementRepository) CreateAnnouncement(c *gin.Context) {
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
	if err != nil || !allowed || ta == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "classroom not found"})
		return
	}

	var req createLMSAnnouncementRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	title := strings.TrimSpace(req.Title)
	if title == "" || len(title) > 255 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "title is required (max 255 chars)"})
		return
	}
	cleanBody := sanitize.HTML(req.BodyHTML)
	if cleanBody == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "body_html is required"})
		return
	}

	mediaID := normalizeOptionalID(req.MediaObjectID)
	bindMediaIDs, mediaStatus, mediaErr := validateBindableLMSMedia(ctxDB, ta.SchoolID, actor, mediaID, cleanBody, "lms_announcement", "")
	if mediaStatus != 0 {
		c.JSON(mediaStatus, gin.H{"error": mediaErr})
		return
	}

	var createdBy *string
	if isValidUUID(actor.UserID) {
		uid := actor.UserID
		createdBy = &uid
	}

	ann := models.LMSAnnouncement{
		UUIDPrimaryKey:       models.UUIDPrimaryKey{ID: uuid.NewString()},
		SchoolID:             ta.SchoolID,
		TeachingAssignmentID: ta.ID,
		Title:                title,
		BodyHTML:             cleanBody,
		IsPinned:             req.IsPinned,
		MediaObjectID:        mediaID,
		CreatedBy:            createdBy,
	}

	if err := ctxDB.Transaction(func(tx database.Database) error {
		if err := tx.Create(&ann).Error; err != nil {
			return err
		}
		for _, mid := range bindMediaIDs {
			if err := rebindMediaOwner(tx, ta.SchoolID, mid, models.MediaScopeLMSMaterial, "lms_announcement", ann.ID); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create announcement"})
		return
	}

	NotifyClassLearnersAndParents(ctxDB, ta.SchoolID, ta.ClassID, true, NotificationPayload{
		Category:   models.NotificationCategoryAnnouncementPosted,
		Title:      "Pengumuman kelas: " + ann.Title,
		Body:       "Ada pengumuman baru di kelas Anda.",
		EntityType: "lms_announcement",
		EntityID:   ann.ID,
		ActionURL:  "/kelas/" + ta.ID + "?tab=stream",
		Metadata: map[string]any{
			"teaching_assignment_id": ta.ID,
			"announcement_id":        ann.ID,
		},
	})

	c.JSON(http.StatusCreated, gin.H{"data": ann})
}

type updateLMSAnnouncementRequest struct {
	Title         *string `json:"title"`
	BodyHTML      *string `json:"body_html"`
	IsPinned      *bool   `json:"is_pinned"`
	MediaObjectID *string `json:"media_object_id"`
}

// UpdateAnnouncement handles PUT /api/v1/lms/announcements/:id
func (r *lmsAnnouncementRepository) UpdateAnnouncement(c *gin.Context) {
	ctxDB := requestDB(r.DB, c)
	actor, ok := resolveActor(ctxDB, c)
	if !ok {
		return
	}
	annID := strings.TrimSpace(c.Param("id"))
	if !isValidUUID(annID) {
		c.JSON(http.StatusNotFound, gin.H{"error": "announcement not found"})
		return
	}

	var ann models.LMSAnnouncement
	q := ctxDB.Where("id = ?", annID)
	if actor.Role != auth.RoleSuperAdmin {
		if actor.SchoolID == nil || strings.TrimSpace(*actor.SchoolID) == "" {
			c.JSON(http.StatusNotFound, gin.H{"error": "announcement not found"})
			return
		}
		q = q.Where("school_id = ?", strings.TrimSpace(*actor.SchoolID))
	}
	if err := q.First(&ann).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "announcement not found"})
		return
	}

	allowed, _, err := CanManageTeachingAssignment(ctxDB, actor, ann.TeachingAssignmentID)
	if err != nil || !allowed {
		c.JSON(http.StatusNotFound, gin.H{"error": "announcement not found"})
		return
	}

	var req updateLMSAnnouncementRequest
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
		ann.Title = t
	}
	if req.BodyHTML != nil {
		clean := sanitize.HTML(*req.BodyHTML)
		if clean == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "body_html cannot be empty"})
			return
		}
		updates["body_html"] = clean
		ann.BodyHTML = clean
	}
	if req.IsPinned != nil {
		updates["is_pinned"] = *req.IsPinned
		ann.IsPinned = *req.IsPinned
	}

	var newMediaID *string
	if req.MediaObjectID != nil {
		newMediaID = normalizeOptionalID(req.MediaObjectID)
		updates["media_object_id"] = newMediaID
		ann.MediaObjectID = newMediaID
	}

	inlineHTMLToValidate := ""
	if req.BodyHTML != nil {
		inlineHTMLToValidate = ann.BodyHTML
	}
	bindMediaIDs, mediaStatus, mediaErr := validateBindableLMSMedia(ctxDB, ann.SchoolID, actor, newMediaID, inlineHTMLToValidate, "lms_announcement", ann.ID)
	if mediaStatus != 0 {
		c.JSON(mediaStatus, gin.H{"error": mediaErr})
		return
	}

	if err := ctxDB.Transaction(func(tx database.Database) error {
		if res := updateModelWhere(tx, &models.LMSAnnouncement{}, "id = ? AND school_id = ?", []interface{}{ann.ID, ann.SchoolID}, updates); res != nil && res.Error != nil {
			return res.Error
		}
		for _, mid := range bindMediaIDs {
			if err := rebindMediaOwner(tx, ann.SchoolID, mid, models.MediaScopeLMSMaterial, "lms_announcement", ann.ID); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update announcement"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": ann})
}

// DeleteAnnouncement handles DELETE /api/v1/lms/announcements/:id
func (r *lmsAnnouncementRepository) DeleteAnnouncement(c *gin.Context) {
	ctxDB := requestDB(r.DB, c)
	actor, ok := resolveActor(ctxDB, c)
	if !ok {
		return
	}
	annID := strings.TrimSpace(c.Param("id"))
	if !isValidUUID(annID) {
		c.JSON(http.StatusNotFound, gin.H{"error": "announcement not found"})
		return
	}

	var ann models.LMSAnnouncement
	q := ctxDB.Where("id = ?", annID)
	if actor.Role != auth.RoleSuperAdmin {
		if actor.SchoolID == nil || strings.TrimSpace(*actor.SchoolID) == "" {
			c.JSON(http.StatusNotFound, gin.H{"error": "announcement not found"})
			return
		}
		q = q.Where("school_id = ?", strings.TrimSpace(*actor.SchoolID))
	}
	if err := q.First(&ann).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "announcement not found"})
		return
	}
	allowed, _, err := CanManageTeachingAssignment(ctxDB, actor, ann.TeachingAssignmentID)
	if err != nil || !allowed {
		c.JSON(http.StatusNotFound, gin.H{"error": "announcement not found"})
		return
	}

	if err := ctxDB.Where("id = ? AND school_id = ?", ann.ID, ann.SchoolID).Delete(&models.LMSAnnouncement{}).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete announcement"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "announcement deleted"})
}
