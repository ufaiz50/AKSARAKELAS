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

type cbtExamRepository struct {
	DB database.Database
}

func NewCBTExamRepository(db database.Database) *cbtExamRepository {
	return &cbtExamRepository{DB: db}
}

func isValidCBTAssessmentCategory(v string) bool {
	switch v {
	case models.CBTCategoryFormatif, models.CBTCategorySumatif, models.CBTCategorySASSAT:
		return true
	default:
		return false
	}
}

func isValidCBTShowResultMode(v string) bool {
	switch v {
	case models.CBTShowResultNever, models.CBTShowResultAfterSubmit, models.CBTShowResultAfterClose:
		return true
	default:
		return false
	}
}

func isValidCBTExamStatus(v string) bool {
	switch v {
	case models.CBTExamStatusDraft, models.CBTExamStatusPublished, models.CBTExamStatusClosed:
		return true
	default:
		return false
	}
}

// loadCBTExamForActor loads a CBTExam with tenant & RBAC authorization.
// Enforces F3-SEC-01 strict target_entity_id binding for cbt_exam token sessions.
func loadCBTExamForActor(db database.Database, c *gin.Context, examID string, requireManage bool) (*models.CBTExam, *models.TeachingAssignment, ActorContext, bool) {
	actor, ok := resolveActor(db, c)
	if !ok {
		return nil, nil, ActorContext{}, false
	}
	examID = strings.TrimSpace(examID)
	if !isValidUUID(examID) {
		c.JSON(http.StatusNotFound, gin.H{"error": "exam not found"})
		return nil, nil, actor, false
	}

	// F3-SEC-01: Enforce strict exam target binding BEFORE DB probe for cbt_exam tokens.
	if strings.EqualFold(strings.TrimSpace(actor.TokenScope), models.SessionTypeCBTExam) {
		if requireManage {
			c.JSON(http.StatusForbidden, gin.H{"error": "forbidden"})
			return nil, nil, actor, false
		}
		if strings.TrimSpace(actor.TargetEntityID) == "" || strings.TrimSpace(actor.TargetEntityID) != examID {
			c.JSON(http.StatusForbidden, gin.H{"error": "token sesi CBT hanya berlaku untuk ujian yang ditentukan"})
			return nil, nil, actor, false
		}
	}

	var exam models.CBTExam
	q := db.Where("id = ?", examID)
	if actor.Role != auth.RoleSuperAdmin {
		if actor.SchoolID == nil || strings.TrimSpace(*actor.SchoolID) == "" {
			c.JSON(http.StatusNotFound, gin.H{"error": "exam not found"})
			return nil, nil, actor, false
		}
		q = q.Where("school_id = ?", strings.TrimSpace(*actor.SchoolID))
	}
	if err := q.First(&exam).Error(); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "exam not found"})
			return nil, nil, actor, false
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load exam"})
		return nil, nil, actor, false
	}

	var (
		allowed bool
		ta      *models.TeachingAssignment
		err     error
	)
	if requireManage {
		allowed, ta, err = CanManageTeachingAssignment(db, actor, exam.TeachingAssignmentID)
	} else {
		allowed, ta, err = CanAccessTeachingAssignment(db, actor, exam.TeachingAssignmentID)
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to verify exam authorization"})
		return nil, nil, actor, false
	}
	if !allowed || ta == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "exam not found"})
		return nil, nil, actor, false
	}
	return &exam, ta, actor, true
}

// StudentCBTExamMetaDTO is the sanitized exam summary returned to siswa / orang_tua.
// Physically contains no questions, no answer keys, and no explanations.
type StudentCBTExamMetaDTO struct {
	ID                  string    `json:"id"`
	SchoolID            string    `json:"school_id"`
	TeachingAssignmentID string   `json:"teaching_assignment_id"`
	Title               string    `json:"title"`
	InstructionsHTML    string    `json:"instructions_html,omitempty"`
	AssessmentCategory  string    `json:"assessment_category"`
	DurationMinutes     int       `json:"duration_minutes"`
	OpensAt             time.Time `json:"opens_at"`
	ClosesAt            time.Time `json:"closes_at"`
	GraceSeconds        int       `json:"grace_seconds"`
	MaxAttempts         int       `json:"max_attempts"`
	RequireSessionToken bool      `json:"require_session_token"`
	ShowResultMode      string    `json:"show_result_mode"`
	Status              string    `json:"status"`
	QuestionCount       int       `json:"question_count"`
	TotalPoints         float64   `json:"total_points"`
}

type StudentCBTAttemptSummaryDTO struct {
	ID                string     `json:"id"`
	ExamID            string     `json:"exam_id"`
	AttemptNo         int        `json:"attempt_no"`
	Status            string     `json:"status"`
	StartedAt         time.Time  `json:"started_at"`
	ExpiresAt         time.Time  `json:"expires_at"`
	SubmittedAt       *time.Time `json:"submitted_at,omitempty"`
	FinalScore        *float64   `json:"final_score,omitempty"`
	NeedsEssayGrading bool       `json:"needs_essay_grading"`
}

// ListExams handles GET /api/v1/cbt/classrooms/:ta_id/exams
func (r *cbtExamRepository) ListExams(c *gin.Context) {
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

	var exams []models.CBTExam
	if err := ctxDB.Model(&models.CBTExam{}).
		Where("school_id = ? AND teaching_assignment_id = ?", ta.SchoolID, ta.ID).
		Find(&exams).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load exams"})
		return
	}

	isLearner := actor.Role == auth.RoleSiswa || actor.Role == auth.RoleOrangTua
	visible := make([]models.CBTExam, 0, len(exams))
	for _, ex := range exams {
		if isLearner && ex.Status == models.CBTExamStatusDraft {
			continue
		}
		visible = append(visible, ex)
	}
	sort.Slice(visible, func(i, j int) bool {
		if visible[i].OpensAt.Equal(visible[j].OpensAt) {
			return visible[i].CreatedAt.After(visible[j].CreatedAt)
		}
		return visible[i].OpensAt.After(visible[j].OpensAt)
	})

	if isLearner {
		out := make([]StudentCBTExamMetaDTO, 0, len(visible))
		for _, ex := range visible {
			var eqs []models.CBTExamQuestion
			_ = ctxDB.Model(&models.CBTExamQuestion{}).
				Where("school_id = ? AND exam_id = ?", ex.SchoolID, ex.ID).
				Find(&eqs).Error
			totalPts := 0.0
			for _, eq := range eqs {
				totalPts += eq.Points
			}
			out = append(out, StudentCBTExamMetaDTO{
				ID:                   ex.ID,
				SchoolID:             ex.SchoolID,
				TeachingAssignmentID: ex.TeachingAssignmentID,
				Title:                ex.Title,
				InstructionsHTML:     ex.InstructionsHTML,
				AssessmentCategory:   ex.AssessmentCategory,
				DurationMinutes:      ex.DurationMinutes,
				OpensAt:              ex.OpensAt,
				ClosesAt:             ex.ClosesAt,
				GraceSeconds:         ex.GraceSeconds,
				MaxAttempts:          ex.MaxAttempts,
				RequireSessionToken:  ex.RequireSessionToken,
				ShowResultMode:       ex.ShowResultMode,
				Status:               ex.Status,
				QuestionCount:        len(eqs),
				TotalPoints:          cbtRoundHalfUp(totalPts, 2),
			})
		}
		c.JSON(http.StatusOK, gin.H{"data": out, "server_now": cbtNow().UTC()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": visible, "server_now": cbtNow().UTC()})
}

type createCBTExamRequest struct {
	Title               string    `json:"title" binding:"required"`
	InstructionsHTML    string    `json:"instructions_html"`
	AssessmentCategory  string    `json:"assessment_category"`
	DurationMinutes     int       `json:"duration_minutes"`
	OpensAt             time.Time `json:"opens_at" binding:"required"`
	ClosesAt            time.Time `json:"closes_at" binding:"required"`
	GraceSeconds        *int      `json:"grace_seconds"`
	ShuffleQuestions    *bool     `json:"shuffle_questions"`
	ShuffleOptions      *bool     `json:"shuffle_options"`
	MaxAttempts         *int      `json:"max_attempts"`
	RequireSessionToken *bool     `json:"require_session_token"`
	ShowResultMode      string    `json:"show_result_mode"`
	ShowCorrectAnswers  *bool     `json:"show_correct_answers"`
}

// CreateExam handles POST /api/v1/cbt/classrooms/:ta_id/exams
func (r *cbtExamRepository) CreateExam(c *gin.Context) {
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

	var req createCBTExamRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	title := strings.TrimSpace(req.Title)
	if title == "" || len(title) > 255 {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "title is required (max 255 chars)"})
		return
	}

	category := strings.ToLower(strings.TrimSpace(req.AssessmentCategory))
	if category == "" {
		category = models.CBTCategoryFormatif
	}
	if !isValidCBTAssessmentCategory(category) {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "invalid assessment_category (allowed: formatif, sumatif, sas_sat)"})
		return
	}

	duration := req.DurationMinutes
	if duration == 0 {
		duration = 60
	}
	if duration < 1 || duration > 360 {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "duration_minutes must be between 1 and 360"})
		return
	}

	opensAt := req.OpensAt.UTC()
	closesAt := req.ClosesAt.UTC()
	if !closesAt.After(opensAt) {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "closes_at must be after opens_at"})
		return
	}

	grace := 15
	if req.GraceSeconds != nil {
		grace = *req.GraceSeconds
	}
	if grace < 0 || grace > 120 {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "grace_seconds must be between 0 and 120"})
		return
	}

	maxAttempts := 1
	if req.MaxAttempts != nil {
		maxAttempts = *req.MaxAttempts
	}
	if maxAttempts < 1 || maxAttempts > 5 {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "max_attempts must be between 1 and 5"})
		return
	}

	showResultMode := strings.ToLower(strings.TrimSpace(req.ShowResultMode))
	if showResultMode == "" {
		showResultMode = models.CBTShowResultAfterClose
	}
	if !isValidCBTShowResultMode(showResultMode) {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "invalid show_result_mode (allowed: never, after_submit, after_close)"})
		return
	}

	shuffleQ := true
	if req.ShuffleQuestions != nil {
		shuffleQ = *req.ShuffleQuestions
	}
	shuffleO := true
	if req.ShuffleOptions != nil {
		shuffleO = *req.ShuffleOptions
	}
	requireTok := false
	if req.RequireSessionToken != nil {
		requireTok = *req.RequireSessionToken
	}
	showCorrect := false
	if req.ShowCorrectAnswers != nil {
		showCorrect = *req.ShowCorrectAnswers
	}

	var createdBy *string
	if isValidUUID(actor.UserID) {
		uid := actor.UserID
		createdBy = &uid
	}

	exam := models.CBTExam{
		UUIDPrimaryKey:       models.UUIDPrimaryKey{ID: uuid.NewString()},
		SchoolID:             ta.SchoolID,
		TeachingAssignmentID: ta.ID,
		Title:                title,
		InstructionsHTML:     sanitize.HTML(req.InstructionsHTML),
		AssessmentCategory:   category,
		DurationMinutes:      duration,
		OpensAt:              opensAt,
		ClosesAt:             closesAt,
		GraceSeconds:         grace,
		ShuffleQuestions:     shuffleQ,
		ShuffleOptions:       shuffleO,
		MaxAttempts:          maxAttempts,
		RequireSessionToken:  requireTok,
		ShowResultMode:       showResultMode,
		ShowCorrectAnswers:   showCorrect,
		Status:               models.CBTExamStatusDraft,
		CreatedBy:            createdBy,
	}

	if err := ctxDB.Transaction(func(tx database.Database) error {
		if err := tx.Create(&exam).Error; err != nil {
			return err
		}
		// GORM omits false bools on columns with default:true; explicitly persist false booleans.
		boolOverrides := map[string]interface{}{}
		if !shuffleQ {
			boolOverrides["shuffle_questions"] = false
		}
		if !shuffleO {
			boolOverrides["shuffle_options"] = false
		}
		if grace == 0 {
			boolOverrides["grace_seconds"] = 0
		}
		if len(boolOverrides) > 0 {
			if res := updateModelWhere(tx, &models.CBTExam{}, "id = ? AND school_id = ?", []interface{}{exam.ID, exam.SchoolID}, boolOverrides); res != nil && res.Error != nil {
				return res.Error
			}
			exam.ShuffleQuestions = shuffleQ
			exam.ShuffleOptions = shuffleO
			exam.GraceSeconds = grace
		}
		sid := ta.SchoolID
		return writeAuditLogChecked(tx, c, models.AuditLog{
			SchoolID:   &sid,
			Action:     "cbt_exam_created",
			EntityType: "cbt_exam",
			EntityID:   exam.ID,
			AfterJSON: auditJSON(map[string]any{
				"id":                     exam.ID,
				"teaching_assignment_id": exam.TeachingAssignmentID,
				"title":                  exam.Title,
				"assessment_category":    exam.AssessmentCategory,
				"status":                 exam.Status,
			}),
		})
	}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create exam"})
		return
	}

	c.JSON(http.StatusCreated, gin.H{"data": exam})
}

// GetExam handles GET /api/v1/cbt/exams/:id
func (r *cbtExamRepository) GetExam(c *gin.Context) {
	ctxDB := requestDB(r.DB, c)
	exam, _, actor, ok := loadCBTExamForActor(ctxDB, c, c.Param("id"), false)
	if !ok {
		return
	}

	isLearner := actor.Role == auth.RoleSiswa || actor.Role == auth.RoleOrangTua
	if isLearner && exam.Status == models.CBTExamStatusDraft {
		c.JSON(http.StatusNotFound, gin.H{"error": "exam not found"})
		return
	}

	var eqs []models.CBTExamQuestion
	_ = ctxDB.Model(&models.CBTExamQuestion{}).
		Where("school_id = ? AND exam_id = ?", exam.SchoolID, exam.ID).
		Find(&eqs).Error
	sort.Slice(eqs, func(i, j int) bool {
		if eqs[i].SortOrder == eqs[j].SortOrder {
			return eqs[i].ID < eqs[j].ID
		}
		return eqs[i].SortOrder < eqs[j].SortOrder
	})

	totalPts := 0.0
	for _, eq := range eqs {
		totalPts += eq.Points
	}
	now := cbtNow().UTC()

	if isLearner {
		// Return ONLY sanitized exam metadata + learner's own attempt summaries (NO questions, NO keys, NO explanations).
		meta := StudentCBTExamMetaDTO{
			ID:                   exam.ID,
			SchoolID:             exam.SchoolID,
			TeachingAssignmentID: exam.TeachingAssignmentID,
			Title:                exam.Title,
			InstructionsHTML:     exam.InstructionsHTML,
			AssessmentCategory:   exam.AssessmentCategory,
			DurationMinutes:      exam.DurationMinutes,
			OpensAt:              exam.OpensAt,
			ClosesAt:             exam.ClosesAt,
			GraceSeconds:         exam.GraceSeconds,
			MaxAttempts:          exam.MaxAttempts,
			RequireSessionToken:  exam.RequireSessionToken,
			ShowResultMode:       exam.ShowResultMode,
			Status:               exam.Status,
			QuestionCount:        len(eqs),
			TotalPoints:          cbtRoundHalfUp(totalPts, 2),
		}

		myAttempts := []StudentCBTAttemptSummaryDTO{}
		var studentIDs []string
		if actor.Role == auth.RoleSiswa {
			if sid, err := resolveActorStudentID(ctxDB, actor); err == nil && sid != "" {
				studentIDs = []string{sid}
			}
		} else {
			_, ids, _ := ScopedStudentIDs(ctxDB, actor)
			studentIDs = ids
		}
		if len(studentIDs) > 0 {
			var attempts []models.CBTAttempt
			_ = ctxDB.Model(&models.CBTAttempt{}).
				Where("school_id = ? AND exam_id = ? AND student_id IN ?", exam.SchoolID, exam.ID, studentIDs).
				Find(&attempts).Error
			sort.Slice(attempts, func(i, j int) bool { return attempts[i].AttemptNo < attempts[j].AttemptNo })
			canShowScore := exam.ShowResultMode == models.CBTShowResultAfterSubmit ||
				(exam.ShowResultMode == models.CBTShowResultAfterClose && now.After(exam.ClosesAt))
			for _, a := range attempts {
				var fs *float64
				if canShowScore && a.Status != models.CBTAttemptStatusInProgress {
					fs = a.FinalScore
				}
				myAttempts = append(myAttempts, StudentCBTAttemptSummaryDTO{
					ID:                a.ID,
					ExamID:            a.ExamID,
					AttemptNo:         a.AttemptNo,
					Status:            a.Status,
					StartedAt:         a.StartedAt,
					ExpiresAt:         a.ExpiresAt,
					SubmittedAt:       a.SubmittedAt,
					FinalScore:        fs,
					NeedsEssayGrading: a.NeedsEssayGrading,
				})
			}
		}

		c.JSON(http.StatusOK, gin.H{
			"data": gin.H{
				"exam":        meta,
				"my_attempts": myAttempts,
				"server_now":  now,
			},
		})
		return
	}

	// Teacher/Admin/Kepsek view: full config + attached questions + attempt stats.
	questionIDs := make([]string, 0, len(eqs))
	for _, eq := range eqs {
		questionIDs = append(questionIDs, eq.QuestionID)
	}
	qMap := map[string]models.CBTQuestion{}
	if len(questionIDs) > 0 {
		var qs []models.CBTQuestion
		_ = ctxDB.Model(&models.CBTQuestion{}).
			Where("school_id = ? AND id IN ?", exam.SchoolID, dedupStrings(questionIDs)).
			Find(&qs).Error
		for _, q := range qs {
			qMap[q.ID] = q
		}
	}

	type examQuestionItem struct {
		models.CBTExamQuestion
		Question *models.CBTQuestion `json:"question,omitempty"`
	}
	items := make([]examQuestionItem, 0, len(eqs))
	for _, eq := range eqs {
		var qPtr *models.CBTQuestion
		if q, ok := qMap[eq.QuestionID]; ok {
			qCopy := q
			qPtr = &qCopy
		}
		items = append(items, examQuestionItem{
			CBTExamQuestion: eq,
			Question:        qPtr,
		})
	}

	var attempts []models.CBTAttempt
	_ = ctxDB.Model(&models.CBTAttempt{}).
		Where("school_id = ? AND exam_id = ?", exam.SchoolID, exam.ID).
		Find(&attempts).Error
	inProgressCount, submittedCount, gradedCount, essayPendingCount := 0, 0, 0, 0
	for _, a := range attempts {
		switch a.Status {
		case models.CBTAttemptStatusInProgress:
			inProgressCount++
		case models.CBTAttemptStatusSubmitted, models.CBTAttemptStatusAutoSubmitted:
			submittedCount++
		case models.CBTAttemptStatusGraded:
			gradedCount++
		}
		if a.NeedsEssayGrading {
			essayPendingCount++
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"data": gin.H{
			"exam":        exam,
			"questions":   items,
			"total_points": cbtRoundHalfUp(totalPts, 2),
			"stats": gin.H{
				"question_count":      len(items),
				"total_attempts":      len(attempts),
				"in_progress_count":   inProgressCount,
				"submitted_count":     submittedCount,
				"graded_count":        gradedCount,
				"essay_pending_count": essayPendingCount,
			},
			"server_now": now,
		},
	})
}

type updateCBTExamRequest struct {
	Title               *string    `json:"title"`
	InstructionsHTML    *string    `json:"instructions_html"`
	AssessmentCategory  *string    `json:"assessment_category"`
	DurationMinutes     *int       `json:"duration_minutes"`
	OpensAt             *time.Time `json:"opens_at"`
	ClosesAt            *time.Time `json:"closes_at"`
	GraceSeconds        *int       `json:"grace_seconds"`
	ShuffleQuestions    *bool      `json:"shuffle_questions"`
	ShuffleOptions      *bool      `json:"shuffle_options"`
	MaxAttempts         *int       `json:"max_attempts"`
	RequireSessionToken *bool      `json:"require_session_token"`
	ShowResultMode      *string    `json:"show_result_mode"`
	ShowCorrectAnswers  *bool      `json:"show_correct_answers"`
	Status              *string    `json:"status"`
}

// UpdateExam handles PUT /api/v1/cbt/exams/:id
func (r *cbtExamRepository) UpdateExam(c *gin.Context) {
	ctxDB := requestDB(r.DB, c)
	exam, ta, _, ok := loadCBTExamForActor(ctxDB, c, c.Param("id"), true)
	if !ok {
		return
	}
	prevStatus := exam.Status

	var req updateCBTExamRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var attemptCount int64
	_ = ctxDB.Model(&models.CBTAttempt{}).
		Where("school_id = ? AND exam_id = ?", exam.SchoolID, exam.ID).
		Count(&attemptCount).Error

	// Breaking edits are blocked (409) once attempts exist.
	if attemptCount > 0 {
		if (req.DurationMinutes != nil && *req.DurationMinutes != exam.DurationMinutes) ||
			(req.ShuffleQuestions != nil && *req.ShuffleQuestions != exam.ShuffleQuestions) ||
			(req.ShuffleOptions != nil && *req.ShuffleOptions != exam.ShuffleOptions) ||
			(req.MaxAttempts != nil && *req.MaxAttempts < exam.MaxAttempts) ||
			(req.Status != nil && strings.EqualFold(strings.TrimSpace(*req.Status), models.CBTExamStatusDraft)) {
			c.JSON(http.StatusConflict, gin.H{"error": "tidak dapat mengubah konfigurasi inti ujian karena sudah ada percobaan siswa"})
			return
		}
	}

	title := exam.Title
	if req.Title != nil {
		title = strings.TrimSpace(*req.Title)
		if title == "" || len(title) > 255 {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "title is required (max 255 chars)"})
			return
		}
	}
	instructions := exam.InstructionsHTML
	if req.InstructionsHTML != nil {
		instructions = sanitize.HTML(*req.InstructionsHTML)
	}
	category := exam.AssessmentCategory
	if req.AssessmentCategory != nil {
		category = strings.ToLower(strings.TrimSpace(*req.AssessmentCategory))
		if !isValidCBTAssessmentCategory(category) {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "invalid assessment_category"})
			return
		}
	}
	duration := exam.DurationMinutes
	if req.DurationMinutes != nil {
		if *req.DurationMinutes < 1 || *req.DurationMinutes > 360 {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "duration_minutes must be between 1 and 360"})
			return
		}
		duration = *req.DurationMinutes
	}
	opensAt := exam.OpensAt
	if req.OpensAt != nil && !req.OpensAt.IsZero() {
		opensAt = req.OpensAt.UTC()
	}
	closesAt := exam.ClosesAt
	if req.ClosesAt != nil && !req.ClosesAt.IsZero() {
		closesAt = req.ClosesAt.UTC()
	}
	if !closesAt.After(opensAt) {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "closes_at must be after opens_at"})
		return
	}
	grace := exam.GraceSeconds
	if req.GraceSeconds != nil {
		if *req.GraceSeconds < 0 || *req.GraceSeconds > 120 {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "grace_seconds must be between 0 and 120"})
			return
		}
		grace = *req.GraceSeconds
	}
	shuffleQ := exam.ShuffleQuestions
	if req.ShuffleQuestions != nil {
		shuffleQ = *req.ShuffleQuestions
	}
	shuffleO := exam.ShuffleOptions
	if req.ShuffleOptions != nil {
		shuffleO = *req.ShuffleOptions
	}
	maxAttempts := exam.MaxAttempts
	if req.MaxAttempts != nil {
		if *req.MaxAttempts < 1 || *req.MaxAttempts > 5 {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "max_attempts must be between 1 and 5"})
			return
		}
		maxAttempts = *req.MaxAttempts
	}
	requireTok := exam.RequireSessionToken
	if req.RequireSessionToken != nil {
		requireTok = *req.RequireSessionToken
	}
	showResultMode := exam.ShowResultMode
	if req.ShowResultMode != nil {
		showResultMode = strings.ToLower(strings.TrimSpace(*req.ShowResultMode))
		if !isValidCBTShowResultMode(showResultMode) {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "invalid show_result_mode"})
			return
		}
	}
	showCorrect := exam.ShowCorrectAnswers
	if req.ShowCorrectAnswers != nil {
		showCorrect = *req.ShowCorrectAnswers
	}
	status := exam.Status
	if req.Status != nil {
		status = strings.ToLower(strings.TrimSpace(*req.Status))
		if !isValidCBTExamStatus(status) {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "invalid status (allowed: draft, published, closed)"})
			return
		}
	}

	// Reject publishing an exam with 0 attached questions -> 422.
	if status == models.CBTExamStatusPublished {
		var qCount int64
		_ = ctxDB.Model(&models.CBTExamQuestion{}).
			Where("school_id = ? AND exam_id = ?", exam.SchoolID, exam.ID).
			Count(&qCount).Error
		if qCount == 0 {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "tidak dapat mempublikasikan ujian tanpa soal"})
			return
		}
	}

	now := cbtNow().UTC()
	updates := map[string]interface{}{
		"title":                 title,
		"instructions_html":     instructions,
		"assessment_category":   category,
		"duration_minutes":      duration,
		"opens_at":              opensAt,
		"closes_at":             closesAt,
		"grace_seconds":         grace,
		"shuffle_questions":     shuffleQ,
		"shuffle_options":       shuffleO,
		"max_attempts":          maxAttempts,
		"require_session_token": requireTok,
		"show_result_mode":      showResultMode,
		"show_correct_answers":  showCorrect,
		"status":                status,
		"updated_at":            now,
	}

	if err := ctxDB.Transaction(func(tx database.Database) error {
		if res := updateModelWhere(tx, &models.CBTExam{}, "id = ? AND school_id = ?", []interface{}{exam.ID, exam.SchoolID}, updates); res != nil && res.Error != nil {
			return res.Error
		}
		sid := exam.SchoolID
		return writeAuditLogChecked(tx, c, models.AuditLog{
			SchoolID:   &sid,
			Action:     "cbt_exam_updated",
			EntityType: "cbt_exam",
			EntityID:   exam.ID,
			AfterJSON: auditJSON(map[string]any{
				"id":     exam.ID,
				"status": status,
			}),
		})
	}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update exam"})
		return
	}

	exam.Title = title
	exam.InstructionsHTML = instructions
	exam.AssessmentCategory = category
	exam.DurationMinutes = duration
	exam.OpensAt = opensAt
	exam.ClosesAt = closesAt
	exam.GraceSeconds = grace
	exam.ShuffleQuestions = shuffleQ
	exam.ShuffleOptions = shuffleO
	exam.MaxAttempts = maxAttempts
	exam.RequireSessionToken = requireTok
	exam.ShowResultMode = showResultMode
	exam.ShowCorrectAnswers = showCorrect
	exam.Status = status
	exam.UpdatedAt = now

	if prevStatus != models.CBTExamStatusPublished && exam.Status == models.CBTExamStatusPublished && ta != nil {
		NotifyClassLearnersAndParents(ctxDB, ta.SchoolID, ta.ClassID, true, NotificationPayload{
			Category:   models.NotificationCategoryCBTPublished,
			Title:      "Ujian CBT dijadwalkan: " + exam.Title,
			Body:       "Ujian CBT baru telah dipublikasikan. Periksa jadwal ujian Anda.",
			EntityType: "cbt_exam",
			EntityID:   exam.ID,
			ActionURL:  "/cbt/" + exam.ID,
			Metadata: map[string]any{
				"teaching_assignment_id": ta.ID,
				"exam_id":                exam.ID,
				"opens_at":               exam.OpensAt,
				"closes_at":              exam.ClosesAt,
			},
		})
	}

	c.JSON(http.StatusOK, gin.H{"data": exam})
}

type setCBTExamQuestionsRequest struct {
	Items []struct {
		QuestionID          string   `json:"question_id" binding:"required"`
		LearningObjectiveID *string  `json:"learning_objective_id"`
		SortOrder           *int     `json:"sort_order"`
		Points              *float64 `json:"points"`
	} `json:"items" binding:"required"`
}

// SetExamQuestions handles PUT /api/v1/cbt/exams/:id/questions
func (r *cbtExamRepository) SetExamQuestions(c *gin.Context) {
	ctxDB := requestDB(r.DB, c)
	exam, _, actor, ok := loadCBTExamForActor(ctxDB, c, c.Param("id"), true)
	if !ok {
		return
	}

	var attemptCount int64
	_ = ctxDB.Model(&models.CBTAttempt{}).
		Where("school_id = ? AND exam_id = ?", exam.SchoolID, exam.ID).
		Count(&attemptCount).Error
	if attemptCount > 0 {
		c.JSON(http.StatusConflict, gin.H{"error": "daftar soal tidak dapat diubah karena sudah ada percobaan siswa"})
		return
	}

	var req setCBTExamQuestionsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if len(req.Items) == 0 {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "items cannot be empty"})
		return
	}

	seenQ := map[string]bool{}
	newRows := make([]models.CBTExamQuestion, 0, len(req.Items))
	for idx, it := range req.Items {
		qid := strings.TrimSpace(it.QuestionID)
		if !isValidUUID(qid) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid question_id"})
			return
		}
		if seenQ[qid] {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "duplicate question_id in exam"})
			return
		}
		seenQ[qid] = true

		var q models.CBTQuestion
		if err := ctxDB.Where("id = ? AND school_id = ?", qid, exam.SchoolID).First(&q).Error(); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "question_id not found in school"})
			return
		}
		// F3-AUD-04: Prevent attaching another teacher's private bank question.
		if !auth.IsSchoolOversightRole(actor.Role) && !q.IsSharedSchool && !canManageCBTQuestion(actor, q) {
			c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: question is private to another teacher"})
			return
		}

		pts := q.DefaultPoints
		if it.Points != nil {
			if *it.Points <= 0 || *it.Points > 1000 {
				c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "points must be > 0 and <= 1000"})
				return
			}
			pts = cbtRoundHalfUp(*it.Points, 2)
		}
		loID := q.LearningObjectiveID
		if it.LearningObjectiveID != nil {
			validatedLOID, loStatus, loErr := validateLearningObjectiveInSchool(ctxDB, exam.SchoolID, it.LearningObjectiveID)
			if loStatus != 0 {
				if loErr == "learning_objective_id not found in school" {
					c.JSON(http.StatusUnprocessableEntity, gin.H{"error": loErr})
					return
				}
				c.JSON(loStatus, gin.H{"error": loErr})
				return
			}
			loID = validatedLOID
		}
		sortOrder := idx + 1
		if it.SortOrder != nil {
			sortOrder = *it.SortOrder
		}
		newRows = append(newRows, models.CBTExamQuestion{
			UUIDPrimaryKey:      models.UUIDPrimaryKey{ID: uuid.NewString()},
			SchoolID:            exam.SchoolID,
			ExamID:              exam.ID,
			QuestionID:          q.ID,
			LearningObjectiveID: loID,
			SortOrder:           sortOrder,
			Points:              pts,
		})
	}

	if err := ctxDB.Transaction(func(tx database.Database) error {
		if err := tx.Where("school_id = ? AND exam_id = ?", exam.SchoolID, exam.ID).Delete(&models.CBTExamQuestion{}).Error; err != nil {
			return err
		}
		for i := range newRows {
			if err := tx.Create(&newRows[i]).Error; err != nil {
				return err
			}
		}
		sid := exam.SchoolID
		return writeAuditLogChecked(tx, c, models.AuditLog{
			SchoolID:   &sid,
			Action:     "cbt_exam_questions_set",
			EntityType: "cbt_exam",
			EntityID:   exam.ID,
			AfterJSON: auditJSON(map[string]any{
				"exam_id":        exam.ID,
				"question_count": len(newRows),
			}),
		})
	}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to attach exam questions"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": newRows, "count": len(newRows)})
}

type createCBTExamTokenSessionRequest struct {
	Title          string     `json:"title"`
	StartsAt       *time.Time `json:"starts_at"`
	ExpiresAt      *time.Time `json:"expires_at"`
	GenerateTokens *bool      `json:"generate_tokens"`
	StudentIDs     []string   `json:"student_ids"`
}

// CreateExamTokenSession handles POST /api/v1/cbt/exams/:id/token-session
// Creates a strict single-use cbt_exam StudentAccessSession bound to target_entity_id = exam.ID
// and optionally generates one-time printable access cards immediately (Cache-Control: no-store).
func (r *cbtExamRepository) CreateExamTokenSession(c *gin.Context) {
	ctxDB := requestDB(r.DB, c)
	exam, ta, actor, ok := loadCBTExamForActor(ctxDB, c, c.Param("id"), true)
	if !ok {
		return
	}

	var req createCBTExamTokenSessionRequest
	_ = c.ShouldBindJSON(&req)

	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = "Sesi CBT: " + exam.Title
	}
	if len(title) > 200 {
		title = title[:200]
	}

	startsAt := exam.OpensAt.UTC()
	if req.StartsAt != nil && !req.StartsAt.IsZero() {
		startsAt = req.StartsAt.UTC()
	}
	expiresAt := exam.ClosesAt.UTC()
	if req.ExpiresAt != nil && !req.ExpiresAt.IsZero() {
		expiresAt = req.ExpiresAt.UTC()
	}
	if !expiresAt.After(startsAt) {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "expires_at must be after starts_at"})
		return
	}

	var createdBy *string
	if isValidUUID(actor.UserID) {
		uid := actor.UserID
		createdBy = &uid
	}
	taID := ta.ID
	examID := exam.ID

	sess := models.StudentAccessSession{
		UUIDPrimaryKey:       models.UUIDPrimaryKey{ID: uuid.NewString()},
		SchoolID:             exam.SchoolID,
		AcademicYearID:       ta.AcademicYearID,
		SemesterID:           ta.SemesterID,
		ClassID:              ta.ClassID,
		TeachingAssignmentID: &taID,
		SessionType:          models.SessionTypeCBTExam,
		TargetEntityType:     models.SessionTypeCBTExam,
		TargetEntityID:       &examID,
		Title:                title,
		StartsAt:             startsAt,
		ExpiresAt:            expiresAt,
		Status:               models.StudentSessionStatusActive,
		AllowMultiRedeem:     false,
		CreatedBy:            createdBy,
	}

	if err := ctxDB.Transaction(func(tx database.Database) error {
		if err := tx.Create(&sess).Error; err != nil {
			return err
		}
		// Explicitly persist allow_multi_redeem=false (GORM omits false on default:true columns).
		if res := updateModelWhere(tx, &models.StudentAccessSession{}, "id = ? AND school_id = ?", []interface{}{sess.ID, sess.SchoolID}, map[string]interface{}{
			"allow_multi_redeem": false,
		}); res != nil && res.Error != nil {
			return res.Error
		}
		sess.AllowMultiRedeem = false
		sid := exam.SchoolID
		return writeAuditLogChecked(tx, c, models.AuditLog{
			SchoolID:   &sid,
			Action:     "cbt_exam_token_session_created",
			EntityType: "student_access_session",
			EntityID:   sess.ID,
			AfterJSON: auditJSON(map[string]any{
				"session_id":       sess.ID,
				"exam_id":          exam.ID,
				"session_type":     sess.SessionType,
				"allow_multi":      false,
				"starts_at":        sess.StartsAt,
				"expires_at":       sess.ExpiresAt,
			}),
		})
	}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create CBT token session"})
		return
	}

	genTokens := true
	if req.GenerateTokens != nil {
		genTokens = *req.GenerateTokens
	}

	var cards []studentTokenCard
	if genTokens {
		stRepo := NewStudentTokenRepository(r.DB)
		genCards, errStatus, errMsg := stRepo.generateCardsForSession(c, &sess, actor, generateStudentTokensRequest{
			StudentIDs: req.StudentIDs,
		}, false)
		if errStatus != 0 {
			c.JSON(errStatus, gin.H{"error": errMsg})
			return
		}
		cards = genCards
		c.Header("Cache-Control", "no-store")
		c.Header("Pragma", "no-cache")
	}

	c.JSON(http.StatusCreated, gin.H{
		"data": gin.H{
			"session": sess,
			"count":   len(cards),
			"cards":   cards,
		},
	})
}

// ListExamAttempts handles GET /api/v1/cbt/exams/:id/attempts (proctor monitor).
// Auto-sweeps expired in_progress attempts past grace_seconds on read.
func (r *cbtExamRepository) ListExamAttempts(c *gin.Context) {
	ctxDB := requestDB(r.DB, c)
	exam, ta, _, ok := loadCBTExamForActor(ctxDB, c, c.Param("id"), false)
	if !ok {
		return
	}

	var attempts []models.CBTAttempt
	if err := ctxDB.Model(&models.CBTAttempt{}).
		Where("school_id = ? AND exam_id = ?", exam.SchoolID, exam.ID).
		Find(&attempts).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load attempts"})
		return
	}

	now := cbtNow().UTC()
	graceDur := time.Duration(exam.GraceSeconds) * time.Second
	for i := range attempts {
		if attempts[i].Status == models.CBTAttemptStatusInProgress && now.After(attempts[i].ExpiresAt.Add(graceDur)) {
			if updated, err := finalizeCBTAttempt(ctxDB, exam, &attempts[i], true, now); err == nil && updated != nil {
				attempts[i] = *updated
			}
		}
	}

	enrolledMap := loadEnrolledClassStudentSet(ctxDB, exam.SchoolID, ta.ClassID)
	type proctorAttemptItem struct {
		models.CBTAttempt
		StudentName   string `json:"student_name"`
		NIS           string `json:"nis,omitempty"`
		AnsweredCount int    `json:"answered_count"`
	}

	out := make([]proctorAttemptItem, 0, len(attempts))
	for _, a := range attempts {
		st := enrolledMap[a.StudentID]
		var answers []models.CBTAttemptAnswer
		_ = ctxDB.Model(&models.CBTAttemptAnswer{}).
			Where("school_id = ? AND attempt_id = ?", exam.SchoolID, a.ID).
			Find(&answers).Error
		answered := 0
		for _, ans := range answers {
			if ans.AnswerJSON != nil && strings.TrimSpace(*ans.AnswerJSON) != "" && strings.TrimSpace(*ans.AnswerJSON) != "null" {
				answered++
			}
		}
		out = append(out, proctorAttemptItem{
			CBTAttempt:    a,
			StudentName:   st.Nama,
			NIS:           st.NIS,
			AnsweredCount: answered,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].StudentName == out[j].StudentName {
			return out[i].AttemptNo < out[j].AttemptNo
		}
		return strings.ToLower(out[i].StudentName) < strings.ToLower(out[j].StudentName)
	})

	c.JSON(http.StatusOK, gin.H{
		"data":       out,
		"server_now": now,
	})
}
