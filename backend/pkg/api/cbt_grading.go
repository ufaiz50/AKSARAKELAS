package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strings"

	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/models"
	"golang-rest-api-template/pkg/sanitize"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type cbtGradingRepository struct {
	DB database.Database
}

func NewCBTGradingRepository(db database.Database) *cbtGradingRepository {
	return &cbtGradingRepository{DB: db}
}

// ListEssayQueue handles GET /api/v1/cbt/exams/:id/essay-queue
func (r *cbtGradingRepository) ListEssayQueue(c *gin.Context) {
	ctxDB := requestDB(r.DB, c)
	exam, ta, _, ok := loadCBTExamForActor(ctxDB, c, c.Param("id"), true)
	if !ok {
		return
	}

	var eqs []models.CBTExamQuestion
	if err := ctxDB.Model(&models.CBTExamQuestion{}).
		Where("school_id = ? AND exam_id = ?", exam.SchoolID, exam.ID).
		Find(&eqs).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load exam questions"})
		return
	}
	if len(eqs) == 0 {
		c.JSON(http.StatusOK, gin.H{"data": []any{}})
		return
	}

	qIDs := make([]string, 0, len(eqs))
	for _, eq := range eqs {
		qIDs = append(qIDs, eq.QuestionID)
	}
	var qs []models.CBTQuestion
	_ = ctxDB.Model(&models.CBTQuestion{}).
		Where("school_id = ? AND id IN ?", exam.SchoolID, dedupStrings(qIDs)).
		Find(&qs).Error
	essayQMap := map[string]models.CBTQuestion{}
	for _, q := range qs {
		if q.QuestionType == models.CBTQuestionTypeEssay {
			essayQMap[q.ID] = q
		}
	}

	essayEQMap := map[string]models.CBTExamQuestion{}
	for _, eq := range eqs {
		if _, isEssay := essayQMap[eq.QuestionID]; isEssay {
			essayEQMap[eq.ID] = eq
		}
	}
	if len(essayEQMap) == 0 {
		c.JSON(http.StatusOK, gin.H{"data": []any{}})
		return
	}

	var attempts []models.CBTAttempt
	_ = ctxDB.Model(&models.CBTAttempt{}).
		Where("school_id = ? AND exam_id = ?", exam.SchoolID, exam.ID).
		Find(&attempts).Error

	now := cbtNow().UTC()
	enrolledMap := loadEnrolledClassStudentSet(ctxDB, exam.SchoolID, ta.ClassID)
	onlyPending := strings.EqualFold(strings.TrimSpace(c.Query("pending_only")), "true")

	type essayQueueItem struct {
		AnswerID       string          `json:"answer_id"`
		AttemptID      string          `json:"attempt_id"`
		AttemptNo      int             `json:"attempt_no"`
		AttemptStatus  string          `json:"attempt_status"`
		StudentID      string          `json:"student_id"`
		StudentName    string          `json:"student_name"`
		NIS            string          `json:"nis,omitempty"`
		ExamQuestionID string          `json:"exam_question_id"`
		QuestionID     string          `json:"question_id"`
		StemHTML       string          `json:"stem_html"`
		AnswerKeyJSON  *string         `json:"answer_key_json,omitempty"`
		MaxPoints      float64         `json:"max_points"`
		StudentAnswer  json.RawMessage `json:"student_answer,omitempty"`
		PointsAwarded  *float64        `json:"points_awarded,omitempty"`
		GraderFeedback string          `json:"grader_feedback,omitempty"`
		IsGraded       bool            `json:"is_graded"`
	}

	items := make([]essayQueueItem, 0)
	for _, att := range attempts {
		if att.Status == models.CBTAttemptStatusInProgress {
			continue
		}
		var answers []models.CBTAttemptAnswer
		_ = ctxDB.Model(&models.CBTAttemptAnswer{}).
			Where("school_id = ? AND attempt_id = ?", exam.SchoolID, att.ID).
			Find(&answers).Error
		st := enrolledMap[att.StudentID]
		for _, ans := range answers {
			eq, isEssayEQ := essayEQMap[ans.ExamQuestionID]
			if !isEssayEQ {
				continue
			}
			isGraded := ans.PointsAwarded != nil && ans.GradedAt != nil
			if onlyPending && isGraded {
				continue
			}
			q := essayQMap[eq.QuestionID]
			var rawAns json.RawMessage
			if ans.AnswerJSON != nil && strings.TrimSpace(*ans.AnswerJSON) != "" {
				rawAns = json.RawMessage(*ans.AnswerJSON)
			}
			items = append(items, essayQueueItem{
				AnswerID:       ans.ID,
				AttemptID:      att.ID,
				AttemptNo:      att.AttemptNo,
				AttemptStatus:  att.Status,
				StudentID:      att.StudentID,
				StudentName:    st.Nama,
				NIS:            st.NIS,
				ExamQuestionID: eq.ID,
				QuestionID:     q.ID,
				StemHTML:       q.StemHTML,
				AnswerKeyJSON:  q.AnswerKeyJSON,
				MaxPoints:      eq.Points,
				StudentAnswer:  rawAns,
				PointsAwarded:  ans.PointsAwarded,
				GraderFeedback: ans.GraderFeedback,
				IsGraded:       isGraded,
			})
		}
	}

	sort.Slice(items, func(i, j int) bool {
		if items[i].IsGraded != items[j].IsGraded {
			return !items[i].IsGraded
		}
		if items[i].StudentName != items[j].StudentName {
			return strings.ToLower(items[i].StudentName) < strings.ToLower(items[j].StudentName)
		}
		return items[i].ExamQuestionID < items[j].ExamQuestionID
	})

	c.JSON(http.StatusOK, gin.H{"data": items, "count": len(items), "server_now": now})
}

type gradeCBTEssayRequest struct {
	PointsAwarded  *float64 `json:"points_awarded" binding:"required"`
	GraderFeedback string   `json:"grader_feedback"`
}

// GradeEssayAnswer handles PUT /api/v1/cbt/attempts/:id/answers/:answer_id/grade
// Validates 0 <= points_awarded <= eq.Points (422), atomically recalculates manual_score,
// final_score, needs_essay_grading, flips status='graded' when all essays are graded,
// and appends an audit_logs entry.
func (r *cbtGradingRepository) GradeEssayAnswer(c *gin.Context) {
	ctxDB := requestDB(r.DB, c)
	actor, ok := resolveActor(ctxDB, c)
	if !ok {
		return
	}

	attemptID := strings.TrimSpace(c.Param("id"))
	answerID := strings.TrimSpace(c.Param("answer_id"))
	if !isValidUUID(attemptID) || !isValidUUID(answerID) {
		c.JSON(http.StatusNotFound, gin.H{"error": "attempt answer not found"})
		return
	}

	var attempt models.CBTAttempt
	q := ctxDB.Where("id = ?", attemptID)
	if actor.Role != "super_admin" {
		if actor.SchoolID == nil || strings.TrimSpace(*actor.SchoolID) == "" {
			c.JSON(http.StatusNotFound, gin.H{"error": "attempt not found"})
			return
		}
		q = q.Where("school_id = ?", strings.TrimSpace(*actor.SchoolID))
	}
	if err := q.First(&attempt).Error(); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "attempt not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load attempt"})
		return
	}

	var exam models.CBTExam
	if err := ctxDB.Where("id = ? AND school_id = ?", attempt.ExamID, attempt.SchoolID).First(&exam).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "exam not found"})
		return
	}
	allowed, _, err := CanManageTeachingAssignment(ctxDB, actor, exam.TeachingAssignmentID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to verify authorization"})
		return
	}
	if !allowed {
		c.JSON(http.StatusNotFound, gin.H{"error": "attempt not found"})
		return
	}

	if attempt.Status == models.CBTAttemptStatusInProgress {
		c.JSON(http.StatusConflict, gin.H{"error": "tidak dapat menilai jawaban karena ujian masih berlangsung"})
		return
	}

	var ans models.CBTAttemptAnswer
	if err := ctxDB.Where("id = ? AND attempt_id = ? AND school_id = ?", answerID, attempt.ID, attempt.SchoolID).First(&ans).Error(); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "attempt answer not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load attempt answer"})
		return
	}

	var eq models.CBTExamQuestion
	if err := ctxDB.Where("id = ? AND exam_id = ? AND school_id = ?", ans.ExamQuestionID, exam.ID, exam.SchoolID).First(&eq).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "exam question not found"})
		return
	}
	var question models.CBTQuestion
	if err := ctxDB.Where("id = ? AND school_id = ?", eq.QuestionID, exam.SchoolID).First(&question).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "question not found"})
		return
	}
	if question.QuestionType != models.CBTQuestionTypeEssay {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "manual grading is only permitted for essay questions"})
		return
	}

	var req gradeCBTEssayRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if req.PointsAwarded == nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "points_awarded is required"})
		return
	}
	pts := cbtRoundHalfUp(*req.PointsAwarded, 2)
	if pts < 0 || pts > eq.Points+1e-6 {
		c.JSON(http.StatusUnprocessableEntity, gin.H{
			"error":      "points_awarded must be between 0 and question max points",
			"max_points": eq.Points,
		})
		return
	}

	feedback := sanitize.HTML(req.GraderFeedback)
	now := cbtNow().UTC()
	var gradedBy *string
	if isValidUUID(actor.UserID) {
		uid := actor.UserID
		gradedBy = &uid
	}

	var updatedAttempt models.CBTAttempt
	if txErr := ctxDB.Transaction(func(tx database.Database) error {
		isFull := pts >= eq.Points-1e-6 && eq.Points > 0
		if res := updateModelWhere(
			tx,
			&models.CBTAttemptAnswer{},
			"id = ? AND school_id = ?",
			[]interface{}{ans.ID, attempt.SchoolID},
			map[string]interface{}{
				"points_awarded":  pts,
				"is_correct":      isFull,
				"grader_feedback": feedback,
				"graded_by":       gradedBy,
				"graded_at":       now,
				"updated_at":      now,
			},
		); res != nil && res.Error != nil {
			return res.Error
		}

		// Recalculate attempt manual_score, final_score, and needs_essay_grading atomically.
		var allEQs []models.CBTExamQuestion
		if err := tx.Model(&models.CBTExamQuestion{}).
			Where("school_id = ? AND exam_id = ?", exam.SchoolID, exam.ID).
			Find(&allEQs).Error; err != nil {
			return err
		}
		qIDs := make([]string, 0, len(allEQs))
		maxScore := 0.0
		for _, itemEQ := range allEQs {
			qIDs = append(qIDs, itemEQ.QuestionID)
			maxScore += itemEQ.Points
		}
		var allQs []models.CBTQuestion
		if err := tx.Model(&models.CBTQuestion{}).
			Where("school_id = ? AND id IN ?", exam.SchoolID, dedupStrings(qIDs)).
			Find(&allQs).Error; err != nil {
			return err
		}
		qTypeByID := make(map[string]string, len(allQs))
		for _, itemQ := range allQs {
			qTypeByID[itemQ.ID] = itemQ.QuestionType
		}

		var allAnswers []models.CBTAttemptAnswer
		if err := tx.Model(&models.CBTAttemptAnswer{}).
			Where("school_id = ? AND attempt_id = ?", attempt.SchoolID, attempt.ID).
			Find(&allAnswers).Error; err != nil {
			return err
		}
		ansByEQ := make(map[string]models.CBTAttemptAnswer, len(allAnswers))
		for _, a := range allAnswers {
			ansByEQ[a.ExamQuestionID] = a
		}

		manualScore := 0.0
		autoScore := 0.0
		remainingEssays := 0
		for _, itemEQ := range allEQs {
			a, hasA := ansByEQ[itemEQ.ID]
			if qTypeByID[itemEQ.QuestionID] == models.CBTQuestionTypeEssay {
				if !hasA || a.PointsAwarded == nil || a.GradedAt == nil {
					remainingEssays++
				} else {
					manualScore += *a.PointsAwarded
				}
			} else if hasA && a.PointsAwarded != nil {
				autoScore += *a.PointsAwarded
			}
		}

		maxScore = cbtRoundHalfUp(maxScore, 2)
		autoScore = cbtRoundHalfUp(autoScore, 2)
		manualScore = cbtRoundHalfUp(manualScore, 2)
		finalScore := 0.0
		if maxScore > 0 {
			finalScore = cbtRoundHalfUp(((autoScore + manualScore) / maxScore) * 100.0, 2)
			if finalScore > 100 {
				finalScore = 100
			}
			if finalScore < 0 {
				finalScore = 0
			}
		}

		needsEssay := remainingEssays > 0
		nextStatus := attempt.Status
		if !needsEssay {
			nextStatus = models.CBTAttemptStatusGraded
		}

		if res := updateModelWhere(
			tx,
			&models.CBTAttempt{},
			"id = ? AND school_id = ?",
			[]interface{}{attempt.ID, attempt.SchoolID},
			map[string]interface{}{
				"auto_score":          autoScore,
				"manual_score":        manualScore,
				"max_score":           maxScore,
				"final_score":         finalScore,
				"needs_essay_grading": needsEssay,
				"status":              nextStatus,
				"updated_at":          now,
			},
		); res != nil && res.Error != nil {
			return res.Error
		}

		updatedAttempt = attempt
		updatedAttempt.AutoScore = autoScore
		updatedAttempt.ManualScore = manualScore
		updatedAttempt.MaxScore = maxScore
		fsCopy := finalScore
		updatedAttempt.FinalScore = &fsCopy
		updatedAttempt.NeedsEssayGrading = needsEssay
		updatedAttempt.Status = nextStatus
		updatedAttempt.UpdatedAt = now

		sid := attempt.SchoolID
		return writeAuditLogChecked(tx, c, models.AuditLog{
			SchoolID:   &sid,
			Action:     "cbt_essay_graded",
			EntityType: "cbt_attempt_answer",
			EntityID:   ans.ID,
			StudentID:  studentIDPtr(attempt.StudentID),
			AfterJSON: auditJSON(map[string]any{
				"attempt_id":          attempt.ID,
				"exam_id":             exam.ID,
				"answer_id":           ans.ID,
				"points_awarded":      pts,
				"max_points":          eq.Points,
				"manual_score":        manualScore,
				"final_score":         finalScore,
				"needs_essay_grading": needsEssay,
				"attempt_status":      nextStatus,
			}),
		})
	}); txErr != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to grade essay answer"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"data": gin.H{
			"answer_id":       ans.ID,
			"points_awarded":  pts,
			"grader_feedback": feedback,
			"graded_at":       now,
			"attempt":         updatedAttempt,
		},
	})
}
