package api

import (
	"errors"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"

	"golang-rest-api-template/pkg/ai"
	"golang-rest-api-template/pkg/auth"
	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/models"
	"golang-rest-api-template/pkg/sanitize"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const maxCompetencyDescriptionChars = 5000

type generateDescriptionsRequest struct {
	StudentIDs      []string `json:"student_ids"`
	UseAI           bool     `json:"use_ai"`
	OverwriteManual bool     `json:"overwrite_manual"`
	Strict          bool     `json:"strict"`
}

type tpScoreSummary struct {
	BookID  string
	Title   string
	OrderNo int
	Avg     float64
}

func computeStudentTPSummaries(
	cols []models.GradebookColumn,
	scoresByColID map[string]models.GradebookScore,
	tpBookMap map[string]models.Book,
) []tpScoreSummary {
	type accum struct {
		wSum float64
		wTot float64
	}
	byTP := map[string]*accum{}
	for _, col := range cols {
		if !col.IsIncludedInFinal || col.LearningObjectiveID == nil || strings.TrimSpace(*col.LearningObjectiveID) == "" {
			continue
		}
		sc, ok := scoresByColID[col.ID]
		if !ok || sc.NormalizedScore == nil {
			continue
		}
		tpID := strings.TrimSpace(*col.LearningObjectiveID)
		if _, exists := tpBookMap[tpID]; !exists {
			continue
		}
		w := col.ColumnWeight
		if w <= 0 {
			w = 1
		}
		if byTP[tpID] == nil {
			byTP[tpID] = &accum{}
		}
		byTP[tpID].wSum += (*sc.NormalizedScore) * w
		byTP[tpID].wTot += w
	}

	summaries := make([]tpScoreSummary, 0, len(byTP))
	for tpID, acc := range byTP {
		if acc.wTot <= 0 {
			continue
		}
		book := tpBookMap[tpID]
		summaries = append(summaries, tpScoreSummary{
			BookID:  tpID,
			Title:   strings.TrimSpace(book.Title),
			OrderNo: book.OrderNo,
			Avg:     gradebookRoundHalfUp2DP(acc.wSum / acc.wTot),
		})
	}
	return summaries
}

// selectHighestAndLowestTP selects highest and lowest TP deterministically with
// tie-break order: books.order_no ASC, id ASC.
func selectHighestAndLowestTP(summaries []tpScoreSummary) (highest *tpScoreSummary, lowest *tpScoreSummary) {
	if len(summaries) == 0 {
		return nil, nil
	}

	// Highest: max Avg, tie-break order_no ASC, id ASC
	highSorted := make([]tpScoreSummary, len(summaries))
	copy(highSorted, summaries)
	sort.Slice(highSorted, func(i, j int) bool {
		if highSorted[i].Avg != highSorted[j].Avg {
			return highSorted[i].Avg > highSorted[j].Avg
		}
		if highSorted[i].OrderNo != highSorted[j].OrderNo {
			return highSorted[i].OrderNo < highSorted[j].OrderNo
		}
		return highSorted[i].BookID < highSorted[j].BookID
	})
	h := highSorted[0]
	highest = &h

	if len(summaries) == 1 {
		return highest, nil
	}

	// Lowest: min Avg, tie-break order_no ASC, id ASC
	lowSorted := make([]tpScoreSummary, len(summaries))
	copy(lowSorted, summaries)
	sort.Slice(lowSorted, func(i, j int) bool {
		if lowSorted[i].Avg != lowSorted[j].Avg {
			return lowSorted[i].Avg < lowSorted[j].Avg
		}
		if lowSorted[i].OrderNo != lowSorted[j].OrderNo {
			return lowSorted[i].OrderNo < lowSorted[j].OrderNo
		}
		return lowSorted[i].BookID < lowSorted[j].BookID
	})
	l := lowSorted[0]
	if l.BookID == highest.BookID {
		// All TPs share the exact same score; no lower TP to contrast against.
		return highest, nil
	}
	lowest = &l
	return highest, lowest
}

func extractStudentExtraNames(st models.Student) []string {
	out := make([]string, 0, 3)
	for _, n := range []string{st.NamaAyah, st.NamaIbu, st.NamaWali} {
		if trimmed := strings.TrimSpace(n); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

// GenerateDescriptions handles POST /api/v1/gradebook/classrooms/:ta_id/descriptions/generate
// Groups student scores by learning_objective_id (TP), selects highest/lowest TP with
// deterministic tie-break (books.order_no ASC, id ASC), synthesizes Kurikulum Merdeka
// competency descriptions (optionally AI-assisted with UU PDP PII scrubbing), preserves
// manually edited descriptions unless overwrite_manual=true, and strictly enforces 423 Locked.
func (r *gradebookRepository) GenerateDescriptions(c *gin.Context) {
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
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: not authorized to generate descriptions for this classroom"})
		return
	}

	var req generateDescriptionsRequest
	if err := c.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	taCtx, err := loadGradebookTAContext(ctxDB, *ta)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load classroom context"})
		return
	}

	targetStudents := make([]models.Student, 0, len(taCtx.Enrolled))
	if len(req.StudentIDs) > 0 {
		for _, sid := range dedupStrings(req.StudentIDs) {
			if !isValidUUID(sid) {
				c.JSON(http.StatusBadRequest, gin.H{"error": "invalid student_id"})
				return
			}
			st, enrolled := taCtx.EnrolledMap[sid]
			if !enrolled {
				c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "student_id is not enrolled in this classroom"})
				return
			}
			targetStudents = append(targetStudents, st)
		}
	} else {
		targetStudents = append(targetStudents, taCtx.Enrolled...)
	}

	targetIDs := make([]string, 0, len(targetStudents))
	for _, st := range targetStudents {
		targetIDs = append(targetIDs, st.ID)
	}
	lockedIDs := findLockedStudentIDs(ctxDB, ta.SchoolID, targetIDs, taCtx.AY.Year, taCtx.Sem.OrderNo)
	lockedSet := make(map[string]bool, len(lockedIDs))
	for _, id := range lockedIDs {
		lockedSet[id] = true
	}

	unlockedStudents := make([]models.Student, 0, len(targetStudents)-len(lockedIDs))
	unlockedIDs := make([]string, 0, len(targetStudents)-len(lockedIDs))
	for _, st := range targetStudents {
		if !lockedSet[st.ID] {
			unlockedStudents = append(unlockedStudents, st)
			unlockedIDs = append(unlockedIDs, st.ID)
		}
	}

	if (len(req.StudentIDs) == 1 && len(lockedIDs) > 0) ||
		(req.Strict && len(lockedIDs) > 0) ||
		(len(targetStudents) > 0 && len(unlockedStudents) == 0 && len(lockedIDs) == len(targetStudents)) {
		sort.Strings(lockedIDs)
		c.JSON(http.StatusLocked, gin.H{
			"error":              "report card is finalized; competency descriptions are locked",
			"generated_count":    0,
			"locked_count":       len(lockedIDs),
			"locked_student_ids": lockedIDs,
		})
		return
	}

	eff, err := resolveEffectiveWeightConfig(ctxDB, ta.SchoolID, ta.AcademicYearID, ta.SemesterID, &ta.ID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load weight configuration"})
		return
	}

	var cols []models.GradebookColumn
	if err := ctxDB.Model(&models.GradebookColumn{}).
		Where("school_id = ? AND teaching_assignment_id = ?", ta.SchoolID, ta.ID).
		Find(&cols).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load gradebook columns"})
		return
	}

	colIDs := make([]string, 0, len(cols))
	tpIDs := make([]string, 0)
	for _, col := range cols {
		colIDs = append(colIDs, col.ID)
		if col.LearningObjectiveID != nil && strings.TrimSpace(*col.LearningObjectiveID) != "" {
			tpIDs = append(tpIDs, strings.TrimSpace(*col.LearningObjectiveID))
		}
	}
	tpIDs = dedupStrings(tpIDs)

	tpBookMap := map[string]models.Book{}
	if len(tpIDs) > 0 {
		var tpBooks []models.Book
		if err := ctxDB.Model(&models.Book{}).
			Where("school_id = ? AND id IN ?", ta.SchoolID, tpIDs).
			Find(&tpBooks).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load learning objectives"})
			return
		}
		for _, b := range tpBooks {
			tpBookMap[b.ID] = b
		}
	}

	var allScores []models.GradebookScore
	if len(colIDs) > 0 {
		_ = ctxDB.Model(&models.GradebookScore{}).
			Where("school_id = ? AND column_id IN ?", ta.SchoolID, colIDs).
			Find(&allScores).Error
	}
	scoresByStudent := make(map[string]map[string]models.GradebookScore, len(unlockedStudents))
	for _, sc := range allScores {
		if scoresByStudent[sc.StudentID] == nil {
			scoresByStudent[sc.StudentID] = map[string]models.GradebookScore{}
		}
		scoresByStudent[sc.StudentID][sc.ColumnID] = sc
	}

	var actorUserID *string
	if isValidUUID(actor.UserID) {
		uid := actor.UserID
		actorUserID = &uid
	}

	copilot := r.Copilot
	if copilot == nil {
		copilot = ai.NewCopilotService(ai.LoadConfigFromEnv())
	}

	jenjang := ""
	if taCtx.School.Jenjang != nil {
		jenjang = strings.TrimSpace(*taCtx.School.Jenjang)
	}
	fase := ""
	if taCtx.Class.Fase != nil {
		fase = strings.TrimSpace(*taCtx.Class.Fase)
	}

	// Ensure SubjectFinalGrade rows are fresh first, then generate descriptions (AI calls outside DB tx).
	var freshFinals []models.SubjectFinalGrade
	if err := ctxDB.Transaction(func(tx database.Database) error {
		var recErr error
		freshFinals, _, recErr = recalculateSubjectFinalGradesForTA(tx, taCtx, unlockedIDs, actorUserID)
		return recErr
	}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to compute subject final grades"})
		return
	}
	finalByStudent := make(map[string]models.SubjectFinalGrade, len(freshFinals))
	for _, fg := range freshFinals {
		finalByStudent[fg.StudentID] = fg
	}

	type preparedDesc struct {
		sfg         models.SubjectFinalGrade
		highestTPID *string
		lowestTPID  *string
		generated   string
		aiAssisted  bool
		keepManual  bool
	}
	prepared := make([]preparedDesc, 0, len(unlockedStudents))
	aiAssistedCount := 0
	skippedManualCount := 0

	for _, st := range unlockedStudents {
		fg, exists := finalByStudent[st.ID]
		if !exists {
			continue
		}
		summaries := computeStudentTPSummaries(cols, scoresByStudent[st.ID], tpBookMap)
		highest, lowest := selectHighestAndLowestTP(summaries)

		var highestID, lowestID *string
		var highestTitle, lowestTitle string
		var highestScore, lowestScore *float64
		if highest != nil {
			id := highest.BookID
			highestID = &id
			highestTitle = highest.Title
			sc := highest.Avg
			highestScore = &sc
		}
		if lowest != nil {
			id := lowest.BookID
			lowestID = &id
			lowestTitle = lowest.Title
			sc := lowest.Avg
			lowestScore = &sc
		}

		finalScoreVal := 0.0
		if fg.FinalScore != nil {
			finalScoreVal = *fg.FinalScore
		}

		descReq := ai.CompetencyDescriptionRequest{
			StudentName:     st.Nama,
			StudentNickname: st.NamaPanggilan,
			NIS:             st.NIS,
			NISN:            st.NISN,
			ExtraNames:      extractStudentExtraNames(st),
			SubjectName:     taCtx.Subject.Title,
			Jenjang:         jenjang,
			Fase:            fase,
			FinalScore:      finalScoreVal,
			KKTPThreshold:   eff.Config.KKTPThreshold,
			HighestTPTitle:  highestTitle,
			HighestTPScore:  highestScore,
			LowestTPTitle:   lowestTitle,
			LowestTPScore:   lowestScore,
		}

		var desc string
		var usedAI bool
		if req.UseAI {
			desc, usedAI = copilot.GenerateCompetencyDescription(c.Request.Context(), descReq)
		} else {
			desc = copilot.ComposeDeterministicCompetencyDescription(descReq)
			usedAI = false
		}
		desc = sanitize.PlainText(desc)
		if len([]rune(desc)) > maxCompetencyDescriptionChars {
			runes := []rune(desc)
			desc = string(runes[:maxCompetencyDescriptionChars])
		}
		if usedAI {
			aiAssistedCount++
		}

		keepManual := fg.ManuallyEditedDescription && !req.OverwriteManual
		if keepManual {
			skippedManualCount++
		}

		prepared = append(prepared, preparedDesc{
			sfg:         fg,
			highestTPID: highestID,
			lowestTPID:  lowestID,
			generated:   desc,
			aiAssisted:  usedAI,
			keepManual:  keepManual,
		})
	}

	errStrictLocked := errors.New("strict_desc_locked")
	now := time.Now().UTC()
	updatedRows := make([]models.SubjectFinalGrade, 0, len(prepared))

	if err := ctxDB.Transaction(func(tx database.Database) error {
		sidCopy := ta.SchoolID
		for _, p := range prepared {
			if lockErr := ensureGradeEditable(tx, &sidCopy, p.sfg.StudentID, taCtx.AY.Year, taCtx.Sem.OrderNo); lockErr != nil {
				lockedIDs = append(lockedIDs, p.sfg.StudentID)
				if req.Strict || len(req.StudentIDs) == 1 {
					return errStrictLocked
				}
				continue
			}

			updates := map[string]interface{}{
				"highest_tp_id":         p.highestTPID,
				"lowest_tp_id":          p.lowestTPID,
				"generated_description": p.generated,
				"ai_assisted":           p.aiAssisted,
				"updated_by":            actorUserID,
				"updated_at":            now,
			}
			row := p.sfg
			row.HighestTPID = p.highestTPID
			row.LowestTPID = p.lowestTPID
			row.GeneratedDescription = p.generated
			row.AIAssisted = p.aiAssisted
			row.UpdatedBy = actorUserID

			if !p.keepManual {
				updates["final_description"] = p.generated
				updates["manually_edited_description"] = false
				row.FinalDescription = p.generated
				row.ManuallyEditedDescription = false
			}

			res := updateModelWhere(tx, &models.SubjectFinalGrade{}, "id = ? AND school_id = ?", []interface{}{row.ID, sidCopy}, updates)
			if res != nil && res.Error != nil {
				return res.Error
			}
			updatedRows = append(updatedRows, row)
		}

		lockedIDs = dedupStrings(lockedIDs)
		sort.Strings(lockedIDs)
		return writeAuditLogChecked(tx, c, models.AuditLog{
			SchoolID:   &sidCopy,
			Action:     "gradebook_descriptions_generated",
			EntityType: "teaching_assignment",
			EntityID:   ta.ID,
			AfterJSON: auditJSON(map[string]any{
				"teaching_assignment_id": ta.ID,
				"use_ai":                 req.UseAI,
				"overwrite_manual":       req.OverwriteManual,
				"generated_count":        len(updatedRows),
				"ai_assisted_count":      aiAssistedCount,
				"skipped_manual_count":   skippedManualCount,
				"locked_count":           len(lockedIDs),
				"locked_student_ids":     lockedIDs,
			}),
		})
	}); err != nil {
		if errors.Is(err, errStrictLocked) {
			lockedIDs = dedupStrings(lockedIDs)
			sort.Strings(lockedIDs)
			c.JSON(http.StatusLocked, gin.H{
				"error":              "report card is finalized; competency descriptions are locked",
				"generated_count":    0,
				"locked_count":       len(lockedIDs),
				"locked_student_ids": lockedIDs,
			})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to save generated descriptions"})
		return
	}

	lockedIDs = dedupStrings(lockedIDs)
	sort.Strings(lockedIDs)
	c.JSON(http.StatusOK, gin.H{
		"data":                 updatedRows,
		"generated_count":      len(updatedRows),
		"skipped_manual_count": skippedManualCount,
		"ai_assisted_count":    aiAssistedCount,
		"locked_count":         len(lockedIDs),
		"locked_student_ids":   lockedIDs,
	})
}

type updateSubjectGradeDescriptionRequest struct {
	FinalDescription *string `json:"final_description"`
	ResetToDefault   bool    `json:"reset_to_default"`
}

// UpdateSubjectGradeDescription handles PUT /api/v1/gradebook/subject-grades/:id/description
// Allows teacher manual edit (max 5000 chars) or reset_to_default=true to restore generated_description.
// Strictly enforces HTTP 423 Locked when student's report card is finalized.
func (r *gradebookRepository) UpdateSubjectGradeDescription(c *gin.Context) {
	ctxDB := requestDB(r.DB, c)
	actor, ok := resolveActor(ctxDB, c)
	if !ok {
		return
	}
	if rejectCBTExamTokenForGradebook(c, actor) {
		return
	}

	sfgID := strings.TrimSpace(c.Param("id"))
	if !isValidUUID(sfgID) {
		c.JSON(http.StatusNotFound, gin.H{"error": "subject final grade not found"})
		return
	}

	var sfg models.SubjectFinalGrade
	q := ctxDB.Where("id = ?", sfgID)
	if actor.Role != auth.RoleSuperAdmin {
		if actor.SchoolID == nil || strings.TrimSpace(*actor.SchoolID) == "" {
			c.JSON(http.StatusNotFound, gin.H{"error": "subject final grade not found"})
			return
		}
		q = q.Where("school_id = ?", strings.TrimSpace(*actor.SchoolID))
	}
	if err := q.First(&sfg).Error(); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "subject final grade not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load subject final grade"})
		return
	}

	allowed, _, err := CanManageTeachingAssignment(ctxDB, actor, sfg.TeachingAssignmentID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to verify authorization"})
		return
	}
	if !allowed {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: not authorized to edit this competency description"})
		return
	}

	sidCopy := sfg.SchoolID
	if lockErr := ensureGradeEditable(ctxDB, &sidCopy, sfg.StudentID, sfg.AcademicYear, sfg.Semester); lockErr != nil {
		c.JSON(http.StatusLocked, gin.H{
			"error":              "report card is finalized; competency description is locked",
			"locked_count":       1,
			"locked_student_ids": []string{sfg.StudentID},
		})
		return
	}

	var req updateSubjectGradeDescriptionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var actorUserID *string
	if isValidUUID(actor.UserID) {
		uid := actor.UserID
		actorUserID = &uid
	}

	now := time.Now().UTC()
	var nextDesc string
	var isManual bool

	if req.ResetToDefault {
		nextDesc = sfg.GeneratedDescription
		isManual = false
	} else {
		if req.FinalDescription == nil {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "final_description is required when reset_to_default is false"})
			return
		}
		cleaned := sanitize.PlainText(*req.FinalDescription)
		if len([]rune(cleaned)) > maxCompetencyDescriptionChars {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "final_description exceeds maximum length of 5000 characters"})
			return
		}
		nextDesc = cleaned
		isManual = true
	}

	if err := ctxDB.Transaction(func(tx database.Database) error {
		// Double-check 423 inside transaction
		if lockErr := ensureGradeEditable(tx, &sidCopy, sfg.StudentID, sfg.AcademicYear, sfg.Semester); lockErr != nil {
			return lockErr
		}
		res := updateModelWhere(
			tx,
			&models.SubjectFinalGrade{},
			"id = ? AND school_id = ?",
			[]interface{}{sfg.ID, sidCopy},
			map[string]interface{}{
				"final_description":           nextDesc,
				"manually_edited_description": isManual,
				"updated_by":                  actorUserID,
				"updated_at":                  now,
			},
		)
		if res != nil && res.Error != nil {
			return res.Error
		}

		action := "gradebook_description_edited"
		if req.ResetToDefault {
			action = "gradebook_description_reset"
		}
		return writeAuditLogChecked(tx, c, models.AuditLog{
			SchoolID:   &sidCopy,
			Action:     action,
			EntityType: "subject_final_grade",
			EntityID:   sfg.ID,
			BeforeJSON: auditJSON(map[string]any{
				"final_description":           sfg.FinalDescription,
				"manually_edited_description": sfg.ManuallyEditedDescription,
			}),
			AfterJSON: auditJSON(map[string]any{
				"final_description":           nextDesc,
				"manually_edited_description": isManual,
				"reset_to_default":            req.ResetToDefault,
			}),
		})
	}); err != nil {
		if strings.Contains(err.Error(), "locked") {
			c.JSON(http.StatusLocked, gin.H{
				"error":              "report card is finalized; competency description is locked",
				"locked_count":       1,
				"locked_student_ids": []string{sfg.StudentID},
			})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update competency description"})
		return
	}

	sfg.FinalDescription = nextDesc
	sfg.ManuallyEditedDescription = isManual
	sfg.UpdatedBy = actorUserID
	c.JSON(http.StatusOK, gin.H{"data": sfg})
}
