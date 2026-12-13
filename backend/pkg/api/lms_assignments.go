package api

import (
	"encoding/json"
	"errors"
	"fmt"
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

const maxSubmissionAttachments = 5

type lmsAssignmentRepository struct {
	DB database.Database
}

func NewLMSAssignmentRepository(db database.Database) *lmsAssignmentRepository {
	return &lmsAssignmentRepository{DB: db}
}

type rubricItem struct {
	Criterion string   `json:"criterion"`
	Title     string   `json:"title,omitempty"`
	MaxPoints *float64 `json:"max_points,omitempty"`
	Points    *float64 `json:"points,omitempty"`
}

func validateRubricJSON(raw json.RawMessage, maxScore float64) (*string, int, string) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return nil, 0, ""
	}
	var items []rubricItem
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, http.StatusBadRequest, "rubric_json must be a JSON array of rubric items"
	}
	sum := 0.0
	for _, it := range items {
		pts := 0.0
		if it.MaxPoints != nil {
			pts = *it.MaxPoints
		} else if it.Points != nil {
			pts = *it.Points
		}
		if pts <= 0 {
			return nil, http.StatusUnprocessableEntity, "each rubric item max_points must be > 0"
		}
		sum += pts
	}
	if sum > maxScore+1e-6 {
		return nil, http.StatusUnprocessableEntity, "sum of rubric points exceeds assignment max_score"
	}
	canonical, err := json.Marshal(items)
	if err != nil {
		return nil, http.StatusBadRequest, "invalid rubric_json"
	}
	s := string(canonical)
	return &s, 0, ""
}

func isValidAssignmentStatus(st string) bool {
	switch st {
	case models.LMSAssignmentStatusDraft, models.LMSAssignmentStatusPublished, models.LMSAssignmentStatusClosed:
		return true
	default:
		return false
	}
}

func isValidAssignmentCategory(cat string) bool {
	switch cat {
	case models.LMSAssignmentCategoryFormatif, models.LMSAssignmentCategorySumatif:
		return true
	default:
		return false
	}
}

func validateLearningObjectiveInSchool(db database.Database, schoolID string, raw *string) (*string, int, string) {
	loID := normalizeOptionalID(raw)
	if loID == nil {
		return nil, 0, ""
	}
	if !isValidUUID(*loID) {
		return nil, http.StatusBadRequest, "invalid learning_objective_id"
	}
	var lo models.Book
	if err := db.Where("id = ? AND school_id = ?", *loID, schoolID).First(&lo).Error(); err != nil {
		return nil, http.StatusBadRequest, "learning_objective_id not found in school"
	}
	return loID, 0, ""
}

// ListAssignments handles GET /api/v1/lms/classrooms/:ta_id/assignments
func (r *lmsAssignmentRepository) ListAssignments(c *gin.Context) {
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

	var all []models.LMSAssignment
	q := ctxDB.Model(&models.LMSAssignment{}).
		Where("school_id = ? AND teaching_assignment_id = ?", ta.SchoolID, ta.ID)
	if cat := strings.ToLower(strings.TrimSpace(c.Query("assessment_category"))); cat != "" {
		q = q.Where("assessment_category = ?", cat)
	}
	if err := q.Find(&all).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load assignments"})
		return
	}

	isLearner := actor.Role == auth.RoleSiswa || actor.Role == auth.RoleOrangTua
	visible := make([]models.LMSAssignment, 0, len(all))
	for _, a := range all {
		if a.AssessmentCategory == "" {
			a.AssessmentCategory = models.LMSAssignmentCategoryFormatif
		}
		if isLearner && a.Status == models.LMSAssignmentStatusDraft {
			continue
		}
		visible = append(visible, a)
	}
	sort.Slice(visible, func(i, j int) bool {
		return visible[i].CreatedAt.After(visible[j].CreatedAt)
	})

	c.JSON(http.StatusOK, gin.H{"data": visible})
}

type createLMSAssignmentRequest struct {
	ModuleID            *string         `json:"module_id"`
	Title               string          `json:"title" binding:"required"`
	InstructionsHTML    string          `json:"instructions_html"`
	AssessmentCategory  string          `json:"assessment_category"`
	LearningObjectiveID *string         `json:"learning_objective_id"`
	MaxScore            *float64        `json:"max_score"`
	DueAt               *time.Time      `json:"due_at"`
	AllowLate           bool            `json:"allow_late"`
	RubricJSON          json.RawMessage `json:"rubric_json"`
	Status              string          `json:"status"`
}

// CreateAssignment handles POST /api/v1/lms/classrooms/:ta_id/assignments
func (r *lmsAssignmentRepository) CreateAssignment(c *gin.Context) {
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

	var req createLMSAssignmentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	title := strings.TrimSpace(req.Title)
	if title == "" || len(title) > 255 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "title is required (max 255 chars)"})
		return
	}

	maxScore := 100.0
	if req.MaxScore != nil {
		maxScore = *req.MaxScore
	}
	if maxScore <= 0 || maxScore > 1000 {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "max_score must be > 0 and <= 1000"})
		return
	}

	rubricPtr, rStatus, rErr := validateRubricJSON(req.RubricJSON, maxScore)
	if rStatus != 0 {
		c.JSON(rStatus, gin.H{"error": rErr})
		return
	}

	status := strings.ToLower(strings.TrimSpace(req.Status))
	if status == "" {
		status = models.LMSAssignmentStatusDraft
	}
	if !isValidAssignmentStatus(status) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid status (allowed: draft, published, closed)"})
		return
	}

	category := strings.ToLower(strings.TrimSpace(req.AssessmentCategory))
	if category == "" {
		category = models.LMSAssignmentCategoryFormatif
	}
	if !isValidAssignmentCategory(category) {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "invalid assessment_category (allowed: formatif, sumatif)"})
		return
	}

	loID, loStatus, loErr := validateLearningObjectiveInSchool(ctxDB, ta.SchoolID, req.LearningObjectiveID)
	if loStatus != 0 {
		c.JSON(loStatus, gin.H{"error": loErr})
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

	cleanInstructions := sanitize.HTML(req.InstructionsHTML)
	bindMediaIDs, mediaStatus, mediaErr := validateBindableLMSMedia(ctxDB, ta.SchoolID, actor, nil, cleanInstructions, "lms_assignment", "")
	if mediaStatus != 0 {
		c.JSON(mediaStatus, gin.H{"error": mediaErr})
		return
	}

	var createdBy *string
	if isValidUUID(actor.UserID) {
		uid := actor.UserID
		createdBy = &uid
	}

	asgn := models.LMSAssignment{
		UUIDPrimaryKey:       models.UUIDPrimaryKey{ID: uuid.NewString()},
		SchoolID:             ta.SchoolID,
		TeachingAssignmentID: ta.ID,
		ModuleID:             modID,
		Title:                title,
		InstructionsHTML:     cleanInstructions,
		AssessmentCategory:   category,
		LearningObjectiveID:  loID,
		MaxScore:             maxScore,
		DueAt:                req.DueAt,
		AllowLate:            req.AllowLate,
		RubricJSON:           rubricPtr,
		Status:               status,
		CreatedBy:            createdBy,
	}

	if err := ctxDB.Transaction(func(tx database.Database) error {
		if err := tx.Create(&asgn).Error; err != nil {
			return err
		}
		for _, mid := range bindMediaIDs {
			if err := rebindMediaOwner(tx, ta.SchoolID, mid, models.MediaScopeLMSMaterial, "lms_assignment", asgn.ID); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create assignment"})
		return
	}

	if asgn.Status == models.LMSAssignmentStatusPublished {
		NotifyClassLearnersAndParents(ctxDB, ta.SchoolID, ta.ClassID, true, NotificationPayload{
			Category:   models.NotificationCategoryAssignmentPublished,
			Title:      "Tugas baru: " + asgn.Title,
			Body:       "Tugas baru telah dipublikasikan di kelas Anda.",
			EntityType: "lms_assignment",
			EntityID:   asgn.ID,
			ActionURL:  "/kelas/" + ta.ID + "?tab=assignments",
			Metadata: map[string]any{
				"teaching_assignment_id": ta.ID,
				"assignment_id":          asgn.ID,
			},
		})
	}

	c.JSON(http.StatusCreated, gin.H{"data": asgn})
}

func (r *lmsAssignmentRepository) loadAssignmentForActor(c *gin.Context, requireWrite bool) (*models.LMSAssignment, ActorContext, bool) {
	ctxDB := requestDB(r.DB, c)
	actor, ok := resolveActor(ctxDB, c)
	if !ok {
		return nil, ActorContext{}, false
	}
	asgnID := strings.TrimSpace(c.Param("id"))
	if !isValidUUID(asgnID) {
		c.JSON(http.StatusNotFound, gin.H{"error": "assignment not found"})
		return nil, actor, false
	}

	var asgn models.LMSAssignment
	q := ctxDB.Where("id = ?", asgnID)
	if actor.Role != auth.RoleSuperAdmin {
		if actor.SchoolID == nil || strings.TrimSpace(*actor.SchoolID) == "" {
			c.JSON(http.StatusNotFound, gin.H{"error": "assignment not found"})
			return nil, actor, false
		}
		q = q.Where("school_id = ?", strings.TrimSpace(*actor.SchoolID))
	}
	if err := q.First(&asgn).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "assignment not found"})
		return nil, actor, false
	}

	if requireWrite {
		allowed, _, err := CanManageTeachingAssignment(ctxDB, actor, asgn.TeachingAssignmentID)
		if err != nil || !allowed {
			c.JSON(http.StatusNotFound, gin.H{"error": "assignment not found"})
			return nil, actor, false
		}
	} else {
		allowed, _, err := CanAccessTeachingAssignment(ctxDB, actor, asgn.TeachingAssignmentID)
		if err != nil || !allowed {
			c.JSON(http.StatusNotFound, gin.H{"error": "assignment not found"})
			return nil, actor, false
		}
	}

	return &asgn, actor, true
}

func loadSubmissionAttachments(db database.Database, schoolID, submissionID string) []gin.H {
	var links []models.LMSSubmissionAttachment
	_ = db.Model(&models.LMSSubmissionAttachment{}).
		Where("school_id = ? AND submission_id = ?", schoolID, submissionID).
		Find(&links).Error
	sort.Slice(links, func(i, j int) bool { return links[i].SortOrder < links[j].SortOrder })

	out := make([]gin.H, 0, len(links))
	for _, lk := range links {
		item := gin.H{
			"id":              lk.ID,
			"media_object_id": lk.MediaObjectID,
			"sort_order":      lk.SortOrder,
			"stream_url":      "/api/v1/media/" + lk.MediaObjectID + "/stream",
		}
		var obj models.MediaObject
		if err := db.Where("id = ? AND school_id = ?", lk.MediaObjectID, schoolID).First(&obj).Error(); err == nil {
			item["original_name"] = obj.OriginalName
			item["mime_type"] = obj.MimeType
			item["size_bytes"] = obj.SizeBytes
		}
		out = append(out, item)
	}
	return out
}

// GetAssignment handles GET /api/v1/lms/assignments/:id
func (r *lmsAssignmentRepository) GetAssignment(c *gin.Context) {
	asgn, actor, ok := r.loadAssignmentForActor(c, false)
	if !ok {
		return
	}
	if (actor.Role == auth.RoleSiswa || actor.Role == auth.RoleOrangTua) && asgn.Status == models.LMSAssignmentStatusDraft {
		c.JSON(http.StatusNotFound, gin.H{"error": "assignment not found"})
		return
	}

	ctxDB := requestDB(r.DB, c)
	resp := gin.H{"data": asgn}
	if actor.Role == auth.RoleSiswa {
		if studentID, err := resolveActorStudentID(ctxDB, actor); err == nil && studentID != "" {
			var sub models.LMSAssignmentSubmission
			if err := ctxDB.Where("school_id = ? AND assignment_id = ? AND student_id = ?", asgn.SchoolID, asgn.ID, studentID).First(&sub).Error(); err == nil {
				resp["my_submission"] = gin.H{
					"submission":  sub,
					"attachments": loadSubmissionAttachments(ctxDB, asgn.SchoolID, sub.ID),
				}
			}
		}
	}
	c.JSON(http.StatusOK, resp)
}

type updateLMSAssignmentRequest struct {
	ModuleID            *string         `json:"module_id"`
	Title               *string         `json:"title"`
	InstructionsHTML    *string         `json:"instructions_html"`
	AssessmentCategory  *string         `json:"assessment_category"`
	LearningObjectiveID *string         `json:"learning_objective_id"`
	MaxScore            *float64        `json:"max_score"`
	DueAt               *time.Time      `json:"due_at"`
	AllowLate           *bool           `json:"allow_late"`
	RubricJSON          json.RawMessage `json:"rubric_json"`
	Status              *string         `json:"status"`
}

// UpdateAssignment handles PUT /api/v1/lms/assignments/:id
func (r *lmsAssignmentRepository) UpdateAssignment(c *gin.Context) {
	asgn, actor, ok := r.loadAssignmentForActor(c, true)
	if !ok {
		return
	}
	ctxDB := requestDB(r.DB, c)
	prevStatus := asgn.Status

	var req updateLMSAssignmentRequest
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
		asgn.Title = t
	}
	if req.InstructionsHTML != nil {
		clean := sanitize.HTML(*req.InstructionsHTML)
		updates["instructions_html"] = clean
		asgn.InstructionsHTML = clean
	}
	if req.MaxScore != nil {
		if *req.MaxScore <= 0 || *req.MaxScore > 1000 {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "max_score must be > 0 and <= 1000"})
			return
		}
		updates["max_score"] = *req.MaxScore
		asgn.MaxScore = *req.MaxScore
	}
	if len(req.RubricJSON) > 0 {
		rubricPtr, rStatus, rErr := validateRubricJSON(req.RubricJSON, asgn.MaxScore)
		if rStatus != 0 {
			c.JSON(rStatus, gin.H{"error": rErr})
			return
		}
		if rubricPtr == nil {
			updates["rubric_json"] = nil
		} else {
			updates["rubric_json"] = *rubricPtr
		}
		asgn.RubricJSON = rubricPtr
	} else if asgn.RubricJSON != nil && strings.TrimSpace(*asgn.RubricJSON) != "" {
		// Re-validate existing rubric if max_score decreased
		if _, rStatus, rErr := validateRubricJSON(json.RawMessage(*asgn.RubricJSON), asgn.MaxScore); rStatus != 0 {
			c.JSON(rStatus, gin.H{"error": rErr})
			return
		}
	}
	if req.DueAt != nil {
		updates["due_at"] = req.DueAt
		asgn.DueAt = req.DueAt
	}
	if req.AllowLate != nil {
		updates["allow_late"] = *req.AllowLate
		asgn.AllowLate = *req.AllowLate
	}
	if req.Status != nil {
		st := strings.ToLower(strings.TrimSpace(*req.Status))
		if !isValidAssignmentStatus(st) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid status"})
			return
		}
		updates["status"] = st
		asgn.Status = st
	}
	if req.AssessmentCategory != nil {
		cat := strings.ToLower(strings.TrimSpace(*req.AssessmentCategory))
		if !isValidAssignmentCategory(cat) {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "invalid assessment_category (allowed: formatif, sumatif)"})
			return
		}
		updates["assessment_category"] = cat
		asgn.AssessmentCategory = cat
	}
	if req.LearningObjectiveID != nil {
		loID, loStatus, loErr := validateLearningObjectiveInSchool(ctxDB, asgn.SchoolID, req.LearningObjectiveID)
		if loStatus != 0 {
			c.JSON(loStatus, gin.H{"error": loErr})
			return
		}
		updates["learning_objective_id"] = loID
		asgn.LearningObjectiveID = loID
	}
	if req.ModuleID != nil {
		mid := normalizeOptionalID(req.ModuleID)
		if mid != nil {
			if !isValidUUID(*mid) {
				c.JSON(http.StatusBadRequest, gin.H{"error": "invalid module_id"})
				return
			}
			var mod models.LMSModule
			if err := ctxDB.Where("id = ? AND school_id = ? AND teaching_assignment_id = ?", *mid, asgn.SchoolID, asgn.TeachingAssignmentID).First(&mod).Error(); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "module_id not found in this classroom"})
				return
			}
		}
		updates["module_id"] = mid
		asgn.ModuleID = mid
	}

	inlineHTMLToValidate := ""
	if req.InstructionsHTML != nil {
		inlineHTMLToValidate = asgn.InstructionsHTML
	}
	bindMediaIDs, mediaStatus, mediaErr := validateBindableLMSMedia(ctxDB, asgn.SchoolID, actor, nil, inlineHTMLToValidate, "lms_assignment", asgn.ID)
	if mediaStatus != 0 {
		c.JSON(mediaStatus, gin.H{"error": mediaErr})
		return
	}

	if err := ctxDB.Transaction(func(tx database.Database) error {
		if res := updateModelWhere(tx, &models.LMSAssignment{}, "id = ? AND school_id = ?", []interface{}{asgn.ID, asgn.SchoolID}, updates); res != nil && res.Error != nil {
			return res.Error
		}
		for _, mid := range bindMediaIDs {
			if err := rebindMediaOwner(tx, asgn.SchoolID, mid, models.MediaScopeLMSMaterial, "lms_assignment", asgn.ID); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update assignment"})
		return
	}

	if prevStatus != models.LMSAssignmentStatusPublished && asgn.Status == models.LMSAssignmentStatusPublished {
		var ta models.TeachingAssignment
		if err := ctxDB.Where("id = ? AND school_id = ?", asgn.TeachingAssignmentID, asgn.SchoolID).First(&ta).Error(); err == nil {
			NotifyClassLearnersAndParents(ctxDB, ta.SchoolID, ta.ClassID, true, NotificationPayload{
				Category:   models.NotificationCategoryAssignmentPublished,
				Title:      "Tugas baru: " + asgn.Title,
				Body:       "Tugas baru telah dipublikasikan di kelas Anda.",
				EntityType: "lms_assignment",
				EntityID:   asgn.ID,
				ActionURL:  "/kelas/" + ta.ID + "?tab=assignments",
				Metadata: map[string]any{
					"teaching_assignment_id": ta.ID,
					"assignment_id":          asgn.ID,
				},
			})
		}
	}

	c.JSON(http.StatusOK, gin.H{"data": asgn})
}

// DeleteAssignment handles DELETE /api/v1/lms/assignments/:id
func (r *lmsAssignmentRepository) DeleteAssignment(c *gin.Context) {
	asgn, _, ok := r.loadAssignmentForActor(c, true)
	if !ok {
		return
	}
	ctxDB := requestDB(r.DB, c)
	if err := ctxDB.Where("id = ? AND school_id = ?", asgn.ID, asgn.SchoolID).Delete(&models.LMSAssignment{}).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete assignment"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "assignment deleted"})
}

type submitAssignmentRequest struct {
	TextAnswer     string   `json:"text_answer"`
	MediaObjectIDs []string `json:"media_object_ids"`
	SaveAsDraft    bool     `json:"save_as_draft"`
}

// SubmitAssignment handles POST /api/v1/lms/assignments/:id/submissions (siswa only)
func (r *lmsAssignmentRepository) SubmitAssignment(c *gin.Context) {
	ctxDB := requestDB(r.DB, c)
	actor, ok := resolveActor(ctxDB, c)
	if !ok {
		return
	}
	if actor.Role != auth.RoleSiswa {
		c.JSON(http.StatusForbidden, gin.H{"error": "only students can submit assignments"})
		return
	}
	studentID, err := resolveActorStudentID(ctxDB, actor)
	if err != nil || studentID == "" {
		c.JSON(http.StatusForbidden, gin.H{"error": "student identity not found"})
		return
	}

	asgnID := strings.TrimSpace(c.Param("id"))
	if !isValidUUID(asgnID) {
		c.JSON(http.StatusNotFound, gin.H{"error": "assignment not found"})
		return
	}
	var asgn models.LMSAssignment
	if err := ctxDB.Where("id = ? AND school_id = ?", asgnID, strings.TrimSpace(*actor.SchoolID)).First(&asgn).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "assignment not found"})
		return
	}

	allowed, _, err := CanAccessTeachingAssignment(ctxDB, actor, asgn.TeachingAssignmentID)
	if err != nil || !allowed {
		c.JSON(http.StatusNotFound, gin.H{"error": "assignment not found"})
		return
	}

	if asgn.Status == models.LMSAssignmentStatusDraft {
		c.JSON(http.StatusNotFound, gin.H{"error": "assignment not found"})
		return
	}
	if asgn.Status == models.LMSAssignmentStatusClosed {
		c.JSON(http.StatusConflict, gin.H{"error": "tugas telah ditutup dan tidak menerima pengumpulan baru"})
		return
	}

	var req submitAssignmentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	mediaIDs := dedupStrings(req.MediaObjectIDs)
	if len(mediaIDs) > maxSubmissionAttachments {
		c.JSON(http.StatusBadRequest, gin.H{"error": "maksimal 5 lampiran per pengumpulan tugas"})
		return
	}

	cleanText := sanitize.HTML(req.TextAnswer)
	if cleanText == "" && len(mediaIDs) == 0 && !req.SaveAsDraft {
		c.JSON(http.StatusBadRequest, gin.H{"error": "jawaban teks atau lampiran file wajib diisi"})
		return
	}

	now := time.Now().UTC()
	isLate := false
	if asgn.DueAt != nil && now.After(asgn.DueAt.UTC()) {
		if !asgn.AllowLate {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "batas waktu pengumpulan tugas telah berakhir"})
			return
		}
		isLate = true
	}

	var existing models.LMSAssignmentSubmission
	hasExisting := false
	if err := ctxDB.Where("school_id = ? AND assignment_id = ? AND student_id = ?", asgn.SchoolID, asgn.ID, studentID).First(&existing).Error(); err == nil {
		hasExisting = true
		if existing.Status == models.LMSSubmissionStatusGraded {
			c.JSON(http.StatusConflict, gin.H{"error": "pengumpulan tugas sudah dinilai dan terkunci"})
			return
		}
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to check existing submission"})
		return
	}

	// Validate every attached media object belongs to school, scope="assignment_submission", and this student!
	for _, mid := range mediaIDs {
		if !isValidUUID(mid) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid media_object_id"})
			return
		}
		var obj models.MediaObject
		if err := ctxDB.Where("id = ? AND school_id = ?", mid, asgn.SchoolID).First(&obj).Error(); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "media_object_id not found in school"})
			return
		}
		if strings.ToLower(strings.TrimSpace(obj.Scope)) != models.MediaScopeAssignment {
			c.JSON(http.StatusBadRequest, gin.H{"error": "media_object_id must have scope assignment_submission"})
			return
		}
		ownerOK := false
		ownerType := strings.ToLower(strings.TrimSpace(obj.OwnerEntityType))
		ownerID := ""
		if obj.OwnerEntityID != nil {
			ownerID = strings.TrimSpace(*obj.OwnerEntityID)
		}
		if ownerType == "student" && ownerID == studentID {
			ownerOK = true
		} else if hasExisting && ownerType == "assignment_submission" && ownerID == existing.ID {
			ownerOK = true
		} else if ownerType == "" && ownerID == "" && obj.UploaderUserID != nil && actor.UserID != "" && strings.TrimSpace(*obj.UploaderUserID) == actor.UserID {
			ownerOK = true
		}
		if !ownerOK {
			c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: media attachment does not belong to this student"})
			return
		}
	}

	nextStatus := models.LMSSubmissionStatusSubmitted
	var submittedAt *time.Time
	if req.SaveAsDraft {
		nextStatus = models.LMSSubmissionStatusDraft
	} else {
		if isLate {
			nextStatus = models.LMSSubmissionStatusLate
		}
		submittedAt = &now
	}

	var saved models.LMSAssignmentSubmission
	if err := ctxDB.Transaction(func(tx database.Database) error {
		if !hasExisting {
			saved = models.LMSAssignmentSubmission{
				UUIDPrimaryKey: models.UUIDPrimaryKey{ID: uuid.NewString()},
				SchoolID:       asgn.SchoolID,
				AssignmentID:   asgn.ID,
				StudentID:      studentID,
				TextAnswer:     cleanText,
				Status:         nextStatus,
				SubmittedAt:    submittedAt,
				IsLate:         isLate,
			}
			if err := tx.Create(&saved).Error; err != nil {
				return err
			}
		} else {
			updates := map[string]interface{}{
				"text_answer":  cleanText,
				"status":       nextStatus,
				"submitted_at": submittedAt,
				"is_late":      isLate,
				"updated_at":   now,
			}
			if res := updateModelWhere(tx, &models.LMSAssignmentSubmission{}, "id = ? AND school_id = ?", []interface{}{existing.ID, asgn.SchoolID}, updates); res != nil && res.Error != nil {
				return res.Error
			}
			existing.TextAnswer = cleanText
			existing.Status = nextStatus
			existing.SubmittedAt = submittedAt
			existing.IsLate = isLate
			saved = existing
		}

		// Replace attachment links and re-bind media_objects ownership strictly to assignment_submission
		_ = tx.Where("school_id = ? AND submission_id = ?", asgn.SchoolID, saved.ID).Delete(&models.LMSSubmissionAttachment{}).Error
		for idx, mid := range mediaIDs {
			att := models.LMSSubmissionAttachment{
				UUIDPrimaryKey: models.UUIDPrimaryKey{ID: uuid.NewString()},
				SchoolID:       asgn.SchoolID,
				SubmissionID:   saved.ID,
				MediaObjectID:  mid,
				SortOrder:      idx,
			}
			if err := tx.Create(&att).Error; err != nil {
				return err
			}
			if err := rebindMediaOwner(tx, asgn.SchoolID, mid, models.MediaScopeAssignment, "assignment_submission", saved.ID); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to save submission"})
		return
	}

	httpCode := http.StatusOK
	if !hasExisting {
		httpCode = http.StatusCreated
	}
	c.JSON(httpCode, gin.H{
		"data":        saved,
		"attachments": loadSubmissionAttachments(ctxDB, asgn.SchoolID, saved.ID),
	})
}

// ListSubmissions handles GET /api/v1/lms/assignments/:id/submissions (staff grading queue)
func (r *lmsAssignmentRepository) ListSubmissions(c *gin.Context) {
	ctxDB := requestDB(r.DB, c)
	actor, ok := resolveActor(ctxDB, c)
	if !ok {
		return
	}
	if actor.Role == auth.RoleSiswa || actor.Role == auth.RoleOrangTua {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden"})
		return
	}

	asgnID := strings.TrimSpace(c.Param("id"))
	if !isValidUUID(asgnID) {
		c.JSON(http.StatusNotFound, gin.H{"error": "assignment not found"})
		return
	}
	var asgn models.LMSAssignment
	q := ctxDB.Where("id = ?", asgnID)
	if actor.Role != auth.RoleSuperAdmin {
		if actor.SchoolID == nil || strings.TrimSpace(*actor.SchoolID) == "" {
			c.JSON(http.StatusNotFound, gin.H{"error": "assignment not found"})
			return
		}
		q = q.Where("school_id = ?", strings.TrimSpace(*actor.SchoolID))
	}
	if err := q.First(&asgn).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "assignment not found"})
		return
	}

	var ta *models.TeachingAssignment
	if auth.IsSchoolOversightRole(actor.Role) {
		var loaded models.TeachingAssignment
		if err := ctxDB.Where("id = ? AND school_id = ?", asgn.TeachingAssignmentID, asgn.SchoolID).First(&loaded).Error(); err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "assignment not found"})
			return
		}
		ta = &loaded
	} else {
		allowed, loaded, err := CanManageTeachingAssignment(ctxDB, actor, asgn.TeachingAssignmentID)
		if err != nil || !allowed || loaded == nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "assignment not found"})
			return
		}
		ta = loaded
	}

	// Load enrolled students in the class
	studentIDs := []string{}
	var enrollments []models.StudentEnrollment
	_ = ctxDB.Model(&models.StudentEnrollment{}).
		Where("school_id = ? AND class_id = ? AND is_active = ?", ta.SchoolID, ta.ClassID, true).
		Find(&enrollments).Error
	for _, e := range enrollments {
		studentIDs = append(studentIDs, e.StudentID)
	}
	var direct []models.Student
	_ = ctxDB.Model(&models.Student{}).Where("school_id = ? AND class_id = ?", ta.SchoolID, ta.ClassID).Find(&direct).Error
	for _, s := range direct {
		studentIDs = append(studentIDs, s.ID)
	}
	studentIDs = dedupStrings(studentIDs)

	var students []models.Student
	if len(studentIDs) > 0 {
		_ = ctxDB.Model(&models.Student{}).Where("school_id = ? AND id IN ?", ta.SchoolID, studentIDs).Find(&students).Error
	}
	sort.Slice(students, func(i, j int) bool {
		return strings.ToLower(students[i].Nama) < strings.ToLower(students[j].Nama)
	})

	var subs []models.LMSAssignmentSubmission
	_ = ctxDB.Model(&models.LMSAssignmentSubmission{}).
		Where("school_id = ? AND assignment_id = ?", asgn.SchoolID, asgn.ID).
		Find(&subs).Error
	subByStudent := make(map[string]models.LMSAssignmentSubmission, len(subs))
	for _, s := range subs {
		subByStudent[s.StudentID] = s
	}

	queue := make([]gin.H, 0, len(students))
	for _, st := range students {
		if sub, exists := subByStudent[st.ID]; exists {
			queue = append(queue, gin.H{
				"student_id":   st.ID,
				"student_name": st.Nama,
				"nis":          st.NIS,
				"status":       sub.Status,
				"submission":   sub,
				"attachments":  loadSubmissionAttachments(ctxDB, asgn.SchoolID, sub.ID),
			})
		} else {
			queue = append(queue, gin.H{
				"student_id":   st.ID,
				"student_name": st.Nama,
				"nis":          st.NIS,
				"status":       "not_submitted",
				"submission":   nil,
				"attachments":  []gin.H{},
			})
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"data":       queue,
		"assignment": asgn,
	})
}

// GetSubmission handles GET /api/v1/lms/submissions/:id (strict anti-IDOR)
func (r *lmsAssignmentRepository) GetSubmission(c *gin.Context) {
	ctxDB := requestDB(r.DB, c)
	actor, ok := resolveActor(ctxDB, c)
	if !ok {
		return
	}
	subID := strings.TrimSpace(c.Param("id"))
	if !isValidUUID(subID) {
		c.JSON(http.StatusNotFound, gin.H{"error": "submission not found"})
		return
	}

	var sub models.LMSAssignmentSubmission
	q := ctxDB.Where("id = ?", subID)
	if actor.Role != auth.RoleSuperAdmin {
		if actor.SchoolID == nil || strings.TrimSpace(*actor.SchoolID) == "" {
			c.JSON(http.StatusNotFound, gin.H{"error": "submission not found"})
			return
		}
		q = q.Where("school_id = ?", strings.TrimSpace(*actor.SchoolID))
	}
	if err := q.First(&sub).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "submission not found"})
		return
	}

	if !canAccessAssignmentSubmission(ctxDB, actor, sub) {
		c.JSON(http.StatusNotFound, gin.H{"error": "submission not found"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"data":        sub,
		"attachments": loadSubmissionAttachments(ctxDB, sub.SchoolID, sub.ID),
	})
}

type gradeSubmissionRequest struct {
	Score    *float64 `json:"score"`
	Feedback string   `json:"feedback"`
	Status   string   `json:"status"` // "graded" or "revision_requested"
}

// GradeSubmission handles PUT /api/v1/lms/submissions/:id/grade
func (r *lmsAssignmentRepository) GradeSubmission(c *gin.Context) {
	ctxDB := requestDB(r.DB, c)
	actor, ok := resolveActor(ctxDB, c)
	if !ok {
		return
	}
	if actor.Role == auth.RoleKepsek || actor.Role == auth.RoleSiswa || actor.Role == auth.RoleOrangTua {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden"})
		return
	}

	subID := strings.TrimSpace(c.Param("id"))
	if !isValidUUID(subID) {
		c.JSON(http.StatusNotFound, gin.H{"error": "submission not found"})
		return
	}

	var sub models.LMSAssignmentSubmission
	q := ctxDB.Where("id = ?", subID)
	if actor.Role != auth.RoleSuperAdmin {
		if actor.SchoolID == nil || strings.TrimSpace(*actor.SchoolID) == "" {
			c.JSON(http.StatusNotFound, gin.H{"error": "submission not found"})
			return
		}
		q = q.Where("school_id = ?", strings.TrimSpace(*actor.SchoolID))
	}
	if err := q.First(&sub).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "submission not found"})
		return
	}

	var asgn models.LMSAssignment
	if err := ctxDB.Where("id = ? AND school_id = ?", sub.AssignmentID, sub.SchoolID).First(&asgn).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "assignment not found"})
		return
	}

	allowed, _, err := CanManageTeachingAssignment(ctxDB, actor, asgn.TeachingAssignmentID)
	if err != nil || !allowed {
		c.JSON(http.StatusNotFound, gin.H{"error": "submission not found"})
		return
	}

	var req gradeSubmissionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	nextStatus := strings.ToLower(strings.TrimSpace(req.Status))
	if nextStatus == "" {
		nextStatus = models.LMSSubmissionStatusGraded
	}
	if nextStatus != models.LMSSubmissionStatusGraded && nextStatus != models.LMSSubmissionStatusRevisionRequested {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "status must be graded or revision_requested"})
		return
	}

	if req.Score != nil {
		if *req.Score < 0 || *req.Score > asgn.MaxScore {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "score must be between 0 and assignment max_score"})
			return
		}
	} else if nextStatus == models.LMSSubmissionStatusGraded {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "score is required when status is graded"})
		return
	}

	now := time.Now().UTC()
	var gradedBy *string
	if isValidUUID(actor.UserID) {
		uid := actor.UserID
		gradedBy = &uid
	}
	cleanFeedback := sanitize.HTML(req.Feedback)

	updates := map[string]interface{}{
		"status":     nextStatus,
		"score":      req.Score,
		"feedback":   cleanFeedback,
		"graded_by":  gradedBy,
		"graded_at":  &now,
		"updated_at": now,
	}

	if err := ctxDB.Transaction(func(tx database.Database) error {
		if res := updateModelWhere(tx, &models.LMSAssignmentSubmission{}, "id = ? AND school_id = ?", []interface{}{sub.ID, sub.SchoolID}, updates); res != nil && res.Error != nil {
			return res.Error
		}
		sid := sub.SchoolID
		return writeAuditLogChecked(tx, c, models.AuditLog{
			SchoolID:   &sid,
			Action:     "assignment_submission_graded",
			EntityType: "lms_assignment_submission",
			EntityID:   sub.ID,
			StudentID:  studentIDPtr(sub.StudentID),
			AfterJSON: auditJSON(map[string]any{
				"assignment_id": asgn.ID,
				"submission_id": sub.ID,
				"student_id":    sub.StudentID,
				"status":        nextStatus,
				"score":         req.Score,
			}),
		})
	}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to grade submission"})
		return
	}

	sub.Status = nextStatus
	sub.Score = req.Score
	sub.Feedback = cleanFeedback
	sub.GradedBy = gradedBy
	sub.GradedAt = &now

	if nextStatus == models.LMSSubmissionStatusGraded {
		bodyText := "Tugas " + asgn.Title + " telah dinilai."
		meta := map[string]any{
			"assignment_id":          asgn.ID,
			"submission_id":          sub.ID,
			"teaching_assignment_id": asgn.TeachingAssignmentID,
			"student_id":             sub.StudentID,
		}
		if req.Score != nil {
			bodyText = fmt.Sprintf("Tugas %s telah dinilai dengan skor %.2f/%.0f.", asgn.Title, *req.Score, asgn.MaxScore)
			meta["score"] = *req.Score
			meta["max_score"] = asgn.MaxScore
		}
		NotifyStudentAndParents(ctxDB, sub.SchoolID, sub.StudentID, true, NotificationPayload{
			Category:   models.NotificationCategoryAssignmentGraded,
			Title:      "Tugas dinilai: " + asgn.Title,
			Body:       bodyText,
			EntityType: "lms_assignment_submission",
			EntityID:   sub.ID,
			ActionURL:  "/kelas/" + asgn.TeachingAssignmentID + "?tab=assignments",
			Metadata:   meta,
		})
	}

	c.JSON(http.StatusOK, gin.H{"data": sub})
}
