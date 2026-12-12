package api

import (
	"errors"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"

	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/models"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type syncLMSRequest struct {
	AssignmentIDs   []string `json:"assignment_ids"`
	StudentID       *string  `json:"student_id"`
	OverwriteManual bool     `json:"overwrite_manual"`
	Strict          bool     `json:"strict"`
}

// SyncLMSAssignments handles POST /api/v1/gradebook/classrooms/:ta_id/sync-lms
// Idempotently upserts gradebook_columns for graded LMS assignments and syncs graded
// submission scores into gradebook_scores while strictly enforcing HTTP 423 Locked
// report immutability and preserving manual overrides unless overwrite_manual=true.
func (r *gradebookRepository) SyncLMSAssignments(c *gin.Context) {
	ctxDB := requestDB(r.DB, c)
	actor, ok := resolveActor(ctxDB, c)
	if !ok {
		return
	}
	if rejectCBTExamTokenForGradebook(c, actor) {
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
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: not authorized to sync gradebook for this classroom"})
		return
	}

	var req syncLMSRequest
	if err := c.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	taCtx, err := loadGradebookTAContext(ctxDB, *ta)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load classroom context"})
		return
	}

	singleStudentID := normalizeOptionalID(req.StudentID)
	targetStudentIDs := make([]string, 0, len(taCtx.Enrolled))
	if singleStudentID != nil {
		if !isValidUUID(*singleStudentID) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid student_id"})
			return
		}
		if _, enrolled := taCtx.EnrolledMap[*singleStudentID]; !enrolled {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "student_id is not enrolled in this classroom"})
			return
		}
		targetStudentIDs = append(targetStudentIDs, *singleStudentID)
	} else {
		for _, st := range taCtx.Enrolled {
			targetStudentIDs = append(targetStudentIDs, st.ID)
		}
	}

	lockedIDs := findLockedStudentIDs(ctxDB, ta.SchoolID, targetStudentIDs, taCtx.AY.Year, taCtx.Sem.OrderNo)
	lockedSet := make(map[string]bool, len(lockedIDs))
	for _, id := range lockedIDs {
		lockedSet[id] = true
	}
	unlockedStudentIDs := make([]string, 0, len(targetStudentIDs)-len(lockedIDs))
	for _, id := range targetStudentIDs {
		if !lockedSet[id] {
			unlockedStudentIDs = append(unlockedStudentIDs, id)
		}
	}

	// Enforce 423 Locked on single-target locked, strict with any locked, or all targets locked
	if (singleStudentID != nil && len(lockedIDs) > 0) ||
		(req.Strict && len(lockedIDs) > 0) ||
		(len(targetStudentIDs) > 0 && len(unlockedStudentIDs) == 0 && len(lockedIDs) == len(targetStudentIDs)) {
		sort.Strings(lockedIDs)
		c.JSON(http.StatusLocked, gin.H{
			"error":              "report card is finalized; gradebook sync is locked",
			"synced_count":       0,
			"locked_count":       len(lockedIDs),
			"locked_student_ids": lockedIDs,
		})
		return
	}

	var assignments []models.LMSAssignment
	aq := ctxDB.Model(&models.LMSAssignment{}).
		Where("school_id = ? AND teaching_assignment_id = ?", ta.SchoolID, ta.ID)
	if len(req.AssignmentIDs) > 0 {
		cleanIDs := dedupStrings(req.AssignmentIDs)
		aq = aq.Where("id IN ?", cleanIDs)
	}
	if err := aq.Find(&assignments).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load LMS assignments"})
		return
	}
	sort.Slice(assignments, func(i, j int) bool {
		if !assignments[i].CreatedAt.Equal(assignments[j].CreatedAt) {
			return assignments[i].CreatedAt.Before(assignments[j].CreatedAt)
		}
		return assignments[i].ID < assignments[j].ID
	})

	explicitFilter := len(req.AssignmentIDs) > 0
	var actorUserID *string
	if isValidUUID(actor.UserID) {
		uid := actor.UserID
		actorUserID = &uid
	}

	errStrictLocked := errors.New("strict_gradebook_locked")
	now := time.Now().UTC()
	syncedColumns := 0
	syncedScores := 0
	skippedManual := 0
	var finalGrades []models.SubjectFinalGrade

	if err := ctxDB.Transaction(func(tx database.Database) error {
		sidCopy := ta.SchoolID
		var existingCols []models.GradebookColumn
		if err := tx.Model(&models.GradebookColumn{}).
			Where("school_id = ? AND teaching_assignment_id = ?", sidCopy, ta.ID).
			Find(&existingCols).Error; err != nil {
			return err
		}
		colBySourceID := make(map[string]models.GradebookColumn)
		maxSort := len(existingCols)
		for _, col := range existingCols {
			if col.SourceType == models.GradebookSourceLMSAssignment && col.SourceID != nil {
				colBySourceID[strings.TrimSpace(*col.SourceID)] = col
			}
			if col.SortOrder > maxSort {
				maxSort = col.SortOrder
			}
		}

		unlockedSet := make(map[string]bool, len(unlockedStudentIDs))
		for _, id := range unlockedStudentIDs {
			unlockedSet[id] = true
		}
		touchedStudents := make([]string, 0, len(unlockedStudentIDs))

		for _, asgn := range assignments {
			var subs []models.LMSAssignmentSubmission
			if err := tx.Model(&models.LMSAssignmentSubmission{}).
				Where("school_id = ? AND assignment_id = ? AND status = ?", sidCopy, asgn.ID, models.LMSSubmissionStatusGraded).
				Find(&subs).Error; err != nil {
				return err
			}

			gradedSubs := make([]models.LMSAssignmentSubmission, 0, len(subs))
			for _, sub := range subs {
				if sub.Score != nil {
					gradedSubs = append(gradedSubs, sub)
				}
			}
			if len(gradedSubs) == 0 && !explicitFilter {
				continue
			}

			comp := strings.ToLower(strings.TrimSpace(asgn.AssessmentCategory))
			if !isValidGradebookComponent(comp) {
				comp = models.GradebookComponentFormatif
			}
			maxScore := asgn.MaxScore
			if maxScore <= 0 {
				maxScore = 100
			}

			col, exists := colBySourceID[asgn.ID]
			if !exists {
				maxSort++
				srcID := asgn.ID
				syncTS := now
				col = models.GradebookColumn{
					UUIDPrimaryKey:       models.UUIDPrimaryKey{ID: uuid.NewString()},
					SchoolID:             sidCopy,
					TeachingAssignmentID: ta.ID,
					Title:                asgn.Title,
					Component:            comp,
					LearningObjectiveID:  asgn.LearningObjectiveID,
					SourceType:           models.GradebookSourceLMSAssignment,
					SourceID:             &srcID,
					MaxScore:             gradebookRoundHalfUp2DP(maxScore),
					ColumnWeight:         1,
					SortOrder:            maxSort,
					IsIncludedInFinal:    true,
					LastSyncedAt:         &syncTS,
					CreatedBy:            actorUserID,
				}
				if err := tx.Create(&col).Error; err != nil {
					return err
				}
				colBySourceID[asgn.ID] = col
			} else {
				syncTS := now
				updates := map[string]interface{}{
					"title":                 asgn.Title,
					"component":             comp,
					"learning_objective_id": asgn.LearningObjectiveID,
					"max_score":             gradebookRoundHalfUp2DP(maxScore),
					"last_synced_at":        &syncTS,
					"updated_at":            now,
				}
				res := updateModelWhere(tx, &models.GradebookColumn{}, "id = ? AND school_id = ?", []interface{}{col.ID, sidCopy}, updates)
				if res != nil && res.Error != nil {
					return res.Error
				}
				col.Title = asgn.Title
				col.Component = comp
				col.LearningObjectiveID = asgn.LearningObjectiveID
				col.MaxScore = gradebookRoundHalfUp2DP(maxScore)
				col.LastSyncedAt = &syncTS
			}
			syncedColumns++

			for _, sub := range gradedSubs {
				if !unlockedSet[sub.StudentID] {
					continue
				}
				if lockErr := ensureGradeEditable(tx, &sidCopy, sub.StudentID, taCtx.AY.Year, taCtx.Sem.OrderNo); lockErr != nil {
					lockedSet[sub.StudentID] = true
					lockedIDs = append(lockedIDs, sub.StudentID)
					if req.Strict || singleStudentID != nil {
						return errStrictLocked
					}
					continue
				}

				rawVal := gradebookRoundHalfUp2DP(*sub.Score)
				normVal := gradebookNormalizeScore(*sub.Score, col.MaxScore)
				gradedAt := sub.GradedAt
				if gradedAt == nil {
					t := now
					gradedAt = &t
				}

				var existingScore models.GradebookScore
				if err := tx.Where("school_id = ? AND column_id = ? AND student_id = ?", sidCopy, col.ID, sub.StudentID).First(&existingScore).Error(); err != nil {
					if !errors.Is(err, gorm.ErrRecordNotFound) {
						return err
					}
					rec := models.GradebookScore{
						UUIDPrimaryKey:   models.UUIDPrimaryKey{ID: uuid.NewString()},
						SchoolID:         sidCopy,
						ColumnID:         col.ID,
						StudentID:        sub.StudentID,
						RawScore:         &rawVal,
						NormalizedScore:  &normVal,
						IsManualOverride: false,
						GradedBy:         sub.GradedBy,
						GradedAt:         gradedAt,
					}
					if err := tx.Create(&rec).Error; err != nil {
						return err
					}
					syncedScores++
					touchedStudents = append(touchedStudents, sub.StudentID)
				} else {
					if existingScore.IsManualOverride && !req.OverwriteManual {
						skippedManual++
						continue
					}
					res := updateModelWhere(
						tx,
						&models.GradebookScore{},
						"id = ? AND school_id = ?",
						[]interface{}{existingScore.ID, sidCopy},
						map[string]interface{}{
							"raw_score":          &rawVal,
							"normalized_score":   &normVal,
							"is_manual_override": false,
							"graded_by":          sub.GradedBy,
							"graded_at":          gradedAt,
							"updated_at":         now,
						},
					)
					if res != nil && res.Error != nil {
						return res.Error
					}
					syncedScores++
					touchedStudents = append(touchedStudents, sub.StudentID)
				}
			}
		}

		recalcTarget := unlockedStudentIDs
		if len(touchedStudents) > 0 {
			recalcTarget = dedupStrings(append(recalcTarget, touchedStudents...))
		}
		var recErr error
		finalGrades, _, recErr = recalculateSubjectFinalGradesForTA(tx, taCtx, recalcTarget, actorUserID)
		if recErr != nil {
			return recErr
		}

		lockedIDs = dedupStrings(lockedIDs)
		sort.Strings(lockedIDs)
		return writeAuditLogChecked(tx, c, models.AuditLog{
			SchoolID:   &sidCopy,
			Action:     "gradebook_synced_lms",
			EntityType: "teaching_assignment",
			EntityID:   ta.ID,
			AfterJSON: auditJSON(map[string]any{
				"teaching_assignment_id": ta.ID,
				"synced_columns":         syncedColumns,
				"synced_count":           syncedScores,
				"skipped_manual_count":   skippedManual,
				"overwrite_manual":       req.OverwriteManual,
				"locked_count":           len(lockedIDs),
				"locked_student_ids":     lockedIDs,
			}),
		})
	}); err != nil {
		if errors.Is(err, errStrictLocked) {
			lockedIDs = dedupStrings(lockedIDs)
			sort.Strings(lockedIDs)
			c.JSON(http.StatusLocked, gin.H{
				"error":              "report card is finalized; gradebook sync is locked",
				"synced_count":       0,
				"locked_count":       len(lockedIDs),
				"locked_student_ids": lockedIDs,
			})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to sync LMS assignments to gradebook"})
		return
	}

	lockedIDs = dedupStrings(lockedIDs)
	sort.Strings(lockedIDs)
	c.JSON(http.StatusOK, gin.H{
		"synced_columns":       syncedColumns,
		"synced_count":         syncedScores,
		"skipped_manual_count": skippedManual,
		"locked_count":         len(lockedIDs),
		"locked_student_ids":   lockedIDs,
		"final_grades":         finalGrades,
	})
}

type syncCBTRequest struct {
	ExamIDs         []string `json:"exam_ids"`
	Policy          string   `json:"policy"` // "highest" (default) | "latest"
	StudentID       *string  `json:"student_id"`
	OverwriteManual bool     `json:"overwrite_manual"`
	Strict          bool     `json:"strict"`
}

func resolveSingleExamLearningObjectiveID(db database.Database, schoolID, examID string) *string {
	var eqs []models.CBTExamQuestion
	if err := db.Model(&models.CBTExamQuestion{}).
		Where("school_id = ? AND exam_id = ?", schoolID, examID).
		Find(&eqs).Error; err != nil || len(eqs) == 0 {
		return nil
	}
	distinct := map[string]struct{}{}
	var single string
	for _, eq := range eqs {
		if eq.LearningObjectiveID != nil && strings.TrimSpace(*eq.LearningObjectiveID) != "" {
			v := strings.TrimSpace(*eq.LearningObjectiveID)
			distinct[v] = struct{}{}
			single = v
		}
	}
	if len(distinct) == 1 && single != "" {
		return &single
	}
	return nil
}

// SyncCBTExams handles POST /api/v1/gradebook/classrooms/:ta_id/sync-cbt
// Sweeps expired in_progress CBT attempts first, then idempotently upserts gradebook_columns
// and syncs attempt scores (policy: highest|latest) while strictly honoring 423 Locked and
// preserving is_manual_override unless overwrite_manual=true.
func (r *gradebookRepository) SyncCBTExams(c *gin.Context) {
	ctxDB := requestDB(r.DB, c)
	actor, ok := resolveActor(ctxDB, c)
	if !ok {
		return
	}
	if rejectCBTExamTokenForGradebook(c, actor) {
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
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: not authorized to sync CBT scores for this classroom"})
		return
	}

	var req syncCBTRequest
	if err := c.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	policy := strings.ToLower(strings.TrimSpace(req.Policy))
	if policy == "" {
		policy = "highest"
	}
	if policy != "highest" && policy != "latest" {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "invalid policy (allowed: highest, latest)"})
		return
	}

	taCtx, err := loadGradebookTAContext(ctxDB, *ta)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load classroom context"})
		return
	}

	singleStudentID := normalizeOptionalID(req.StudentID)
	targetStudentIDs := make([]string, 0, len(taCtx.Enrolled))
	if singleStudentID != nil {
		if !isValidUUID(*singleStudentID) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid student_id"})
			return
		}
		if _, enrolled := taCtx.EnrolledMap[*singleStudentID]; !enrolled {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "student_id is not enrolled in this classroom"})
			return
		}
		targetStudentIDs = append(targetStudentIDs, *singleStudentID)
	} else {
		for _, st := range taCtx.Enrolled {
			targetStudentIDs = append(targetStudentIDs, st.ID)
		}
	}

	lockedIDs := findLockedStudentIDs(ctxDB, ta.SchoolID, targetStudentIDs, taCtx.AY.Year, taCtx.Sem.OrderNo)
	lockedSet := make(map[string]bool, len(lockedIDs))
	for _, id := range lockedIDs {
		lockedSet[id] = true
	}
	unlockedStudentIDs := make([]string, 0, len(targetStudentIDs)-len(lockedIDs))
	for _, id := range targetStudentIDs {
		if !lockedSet[id] {
			unlockedStudentIDs = append(unlockedStudentIDs, id)
		}
	}

	if (singleStudentID != nil && len(lockedIDs) > 0) ||
		(req.Strict && len(lockedIDs) > 0) ||
		(len(targetStudentIDs) > 0 && len(unlockedStudentIDs) == 0 && len(lockedIDs) == len(targetStudentIDs)) {
		sort.Strings(lockedIDs)
		c.JSON(http.StatusLocked, gin.H{
			"error":              "report card is finalized; CBT gradebook sync is locked",
			"synced_count":       0,
			"locked_count":       len(lockedIDs),
			"locked_student_ids": lockedIDs,
		})
		return
	}

	var exams []models.CBTExam
	eq := ctxDB.Model(&models.CBTExam{}).
		Where("school_id = ? AND teaching_assignment_id = ?", ta.SchoolID, ta.ID)
	if len(req.ExamIDs) > 0 {
		eq = eq.Where("id IN ?", dedupStrings(req.ExamIDs))
	}
	if err := eq.Find(&exams).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load CBT exams"})
		return
	}
	sort.Slice(exams, func(i, j int) bool {
		if !exams[i].CreatedAt.Equal(exams[j].CreatedAt) {
			return exams[i].CreatedAt.Before(exams[j].CreatedAt)
		}
		return exams[i].ID < exams[j].ID
	})

	// Sweep expired in_progress CBT attempts BEFORE syncing so auto-submitted scores are included
	now := cbtNow().UTC()
	sweptCount := 0
	for i := range exams {
		ex := exams[i]
		var inProg []models.CBTAttempt
		_ = ctxDB.Model(&models.CBTAttempt{}).
			Where("school_id = ? AND exam_id = ? AND status = ?", ta.SchoolID, ex.ID, models.CBTAttemptStatusInProgress).
			Find(&inProg).Error
		graceDur := time.Duration(ex.GraceSeconds) * time.Second
		for j := range inProg {
			if now.After(inProg[j].ExpiresAt.Add(graceDur)) {
				if updated, sweepErr := finalizeCBTAttempt(ctxDB, &ex, &inProg[j], true, now); sweepErr == nil && updated != nil {
					sweptCount++
				}
			}
		}
	}

	explicitFilter := len(req.ExamIDs) > 0
	var actorUserID *string
	if isValidUUID(actor.UserID) {
		uid := actor.UserID
		actorUserID = &uid
	}

	errStrictLocked := errors.New("strict_gradebook_locked")
	syncedColumns := 0
	syncedScores := 0
	skippedManual := 0
	var finalGrades []models.SubjectFinalGrade

	if err := ctxDB.Transaction(func(tx database.Database) error {
		sidCopy := ta.SchoolID
		var existingCols []models.GradebookColumn
		if err := tx.Model(&models.GradebookColumn{}).
			Where("school_id = ? AND teaching_assignment_id = ?", sidCopy, ta.ID).
			Find(&existingCols).Error; err != nil {
			return err
		}
		colBySourceID := make(map[string]models.GradebookColumn)
		maxSort := len(existingCols)
		for _, col := range existingCols {
			if col.SourceType == models.GradebookSourceCBTExam && col.SourceID != nil {
				colBySourceID[strings.TrimSpace(*col.SourceID)] = col
			}
			if col.SortOrder > maxSort {
				maxSort = col.SortOrder
			}
		}

		unlockedSet := make(map[string]bool, len(unlockedStudentIDs))
		for _, id := range unlockedStudentIDs {
			unlockedSet[id] = true
		}

		for _, ex := range exams {
			var attempts []models.CBTAttempt
			if err := tx.Model(&models.CBTAttempt{}).
				Where("school_id = ? AND exam_id = ? AND status IN ?", sidCopy, ex.ID, []string{
					models.CBTAttemptStatusSubmitted,
					models.CBTAttemptStatusAutoSubmitted,
					models.CBTAttemptStatusGraded,
				}).
				Find(&attempts).Error; err != nil {
				return err
			}

			// Pick best attempt per student according to policy ("highest" | "latest")
			chosenByStudent := make(map[string]models.CBTAttempt)
			for _, att := range attempts {
				if att.FinalScore == nil {
					continue
				}
				prev, exists := chosenByStudent[att.StudentID]
				if !exists {
					chosenByStudent[att.StudentID] = att
					continue
				}
				if policy == "latest" {
					if att.AttemptNo > prev.AttemptNo ||
						(att.AttemptNo == prev.AttemptNo && att.SubmittedAt != nil && (prev.SubmittedAt == nil || att.SubmittedAt.After(*prev.SubmittedAt))) {
						chosenByStudent[att.StudentID] = att
					}
				} else {
					// policy == "highest"
					if *att.FinalScore > *prev.FinalScore ||
						(*att.FinalScore == *prev.FinalScore && att.AttemptNo > prev.AttemptNo) {
						chosenByStudent[att.StudentID] = att
					}
				}
			}

			if len(chosenByStudent) == 0 && !explicitFilter {
				continue
			}

			comp := strings.ToLower(strings.TrimSpace(ex.AssessmentCategory))
			if !isValidGradebookComponent(comp) {
				comp = models.GradebookComponentFormatif
			}
			inferredLO := resolveSingleExamLearningObjectiveID(tx, sidCopy, ex.ID)

			col, exists := colBySourceID[ex.ID]
			if !exists {
				maxSort++
				srcID := ex.ID
				syncTS := now
				col = models.GradebookColumn{
					UUIDPrimaryKey:       models.UUIDPrimaryKey{ID: uuid.NewString()},
					SchoolID:             sidCopy,
					TeachingAssignmentID: ta.ID,
					Title:                ex.Title,
					Component:            comp,
					LearningObjectiveID:  inferredLO,
					SourceType:           models.GradebookSourceCBTExam,
					SourceID:             &srcID,
					MaxScore:             100,
					ColumnWeight:         1,
					SortOrder:            maxSort,
					IsIncludedInFinal:    true,
					LastSyncedAt:         &syncTS,
					CreatedBy:            actorUserID,
				}
				if err := tx.Create(&col).Error; err != nil {
					return err
				}
				colBySourceID[ex.ID] = col
			} else {
				syncTS := now
				updates := map[string]interface{}{
					"title":          ex.Title,
					"component":      comp,
					"max_score":      100.0,
					"last_synced_at": &syncTS,
					"updated_at":     now,
				}
				if col.LearningObjectiveID == nil && inferredLO != nil {
					updates["learning_objective_id"] = inferredLO
					col.LearningObjectiveID = inferredLO
				}
				res := updateModelWhere(tx, &models.GradebookColumn{}, "id = ? AND school_id = ?", []interface{}{col.ID, sidCopy}, updates)
				if res != nil && res.Error != nil {
					return res.Error
				}
				col.Title = ex.Title
				col.Component = comp
				col.MaxScore = 100
				col.LastSyncedAt = &syncTS
			}
			syncedColumns++

			studentKeys := make([]string, 0, len(chosenByStudent))
			for stID := range chosenByStudent {
				studentKeys = append(studentKeys, stID)
			}
			sort.Strings(studentKeys)

			for _, stID := range studentKeys {
				if !unlockedSet[stID] {
					continue
				}
				if lockErr := ensureGradeEditable(tx, &sidCopy, stID, taCtx.AY.Year, taCtx.Sem.OrderNo); lockErr != nil {
					lockedSet[stID] = true
					lockedIDs = append(lockedIDs, stID)
					if req.Strict || singleStudentID != nil {
						return errStrictLocked
					}
					continue
				}

				att := chosenByStudent[stID]
				rawVal := gradebookRoundHalfUp2DP(*att.FinalScore)
				normVal := gradebookNormalizeScore(*att.FinalScore, 100.0)
				gradedAt := att.SubmittedAt
				if gradedAt == nil {
					t := now
					gradedAt = &t
				}

				var existingScore models.GradebookScore
				if err := tx.Where("school_id = ? AND column_id = ? AND student_id = ?", sidCopy, col.ID, stID).First(&existingScore).Error(); err != nil {
					if !errors.Is(err, gorm.ErrRecordNotFound) {
						return err
					}
					rec := models.GradebookScore{
						UUIDPrimaryKey:   models.UUIDPrimaryKey{ID: uuid.NewString()},
						SchoolID:         sidCopy,
						ColumnID:         col.ID,
						StudentID:        stID,
						RawScore:         &rawVal,
						NormalizedScore:  &normVal,
						IsManualOverride: false,
						GradedBy:         actorUserID,
						GradedAt:         gradedAt,
					}
					if err := tx.Create(&rec).Error; err != nil {
						return err
					}
					syncedScores++
				} else {
					if existingScore.IsManualOverride && !req.OverwriteManual {
						skippedManual++
						continue
					}
					res := updateModelWhere(
						tx,
						&models.GradebookScore{},
						"id = ? AND school_id = ?",
						[]interface{}{existingScore.ID, sidCopy},
						map[string]interface{}{
							"raw_score":          &rawVal,
							"normalized_score":   &normVal,
							"is_manual_override": false,
							"graded_by":          actorUserID,
							"graded_at":          gradedAt,
							"updated_at":         now,
						},
					)
					if res != nil && res.Error != nil {
						return res.Error
					}
					syncedScores++
				}
			}
		}

		var recErr error
		finalGrades, _, recErr = recalculateSubjectFinalGradesForTA(tx, taCtx, unlockedStudentIDs, actorUserID)
		if recErr != nil {
			return recErr
		}

		lockedIDs = dedupStrings(lockedIDs)
		sort.Strings(lockedIDs)
		return writeAuditLogChecked(tx, c, models.AuditLog{
			SchoolID:   &sidCopy,
			Action:     "gradebook_synced_cbt",
			EntityType: "teaching_assignment",
			EntityID:   ta.ID,
			AfterJSON: auditJSON(map[string]any{
				"teaching_assignment_id": ta.ID,
				"policy":                 policy,
				"swept_attempts_count":   sweptCount,
				"synced_columns":         syncedColumns,
				"synced_count":           syncedScores,
				"skipped_manual_count":   skippedManual,
				"overwrite_manual":       req.OverwriteManual,
				"locked_count":           len(lockedIDs),
				"locked_student_ids":     lockedIDs,
			}),
		})
	}); err != nil {
		if errors.Is(err, errStrictLocked) {
			lockedIDs = dedupStrings(lockedIDs)
			sort.Strings(lockedIDs)
			c.JSON(http.StatusLocked, gin.H{
				"error":              "report card is finalized; CBT gradebook sync is locked",
				"synced_count":       0,
				"locked_count":       len(lockedIDs),
				"locked_student_ids": lockedIDs,
			})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to sync CBT exams to gradebook"})
		return
	}

	lockedIDs = dedupStrings(lockedIDs)
	sort.Strings(lockedIDs)
	c.JSON(http.StatusOK, gin.H{
		"policy":               policy,
		"swept_attempts_count": sweptCount,
		"synced_columns":       syncedColumns,
		"synced_count":         syncedScores,
		"skipped_manual_count": skippedManual,
		"locked_count":         len(lockedIDs),
		"locked_student_ids":   lockedIDs,
		"final_grades":         finalGrades,
	})
}
