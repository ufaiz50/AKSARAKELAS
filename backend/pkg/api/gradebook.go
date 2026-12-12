package api

import (
	"encoding/json"
	"errors"
	"math"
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
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type gradebookRepository struct {
	DB      database.Database
	Copilot *ai.CopilotService
}

func NewGradebookRepository(db database.Database) *gradebookRepository {
	cfg := ai.LoadConfigFromEnv()
	return &gradebookRepository{
		DB:      db,
		Copilot: ai.NewCopilotService(cfg),
	}
}

// --- Pure Deterministic Weighted Math Helpers (Zero Float Drift) ---

func gradebookRoundHalfUpInt(val float64) int {
	if math.IsNaN(val) || math.IsInf(val, 0) {
		return 0
	}
	return int(math.Floor(val + 0.5 + 1e-9))
}

func gradebookRoundHalfUp2DP(val float64) float64 {
	if math.IsNaN(val) || math.IsInf(val, 0) {
		return 0
	}
	return math.Floor(val*100.0+0.5+1e-9) / 100.0
}

func gradebookNormalizeScore(rawScore, maxScore float64) float64 {
	if maxScore <= 0 {
		return 0
	}
	norm := (rawScore / maxScore) * 100.0
	if norm < 0 {
		norm = 0
	}
	if norm > 100 {
		norm = 100
	}
	return gradebookRoundHalfUp2DP(norm)
}

func gradebookPredicate(score float64, kktp float64) string {
	if kktp <= 0 {
		kktp = models.DefaultKKTPThreshold
	}
	if score >= 90 {
		return "A"
	}
	if kktp <= 80 {
		if score >= 80 {
			return "B"
		}
		if score >= kktp {
			return "C"
		}
		return "D"
	}
	if score >= kktp {
		return "B"
	}
	if score >= 70 {
		return "C"
	}
	return "D"
}

func isValidGradebookComponent(comp string) bool {
	switch comp {
	case models.GradebookComponentFormatif, models.GradebookComponentSumatif, models.GradebookComponentSASSAT:
		return true
	default:
		return false
	}
}

func isValidGradebookRoundingMode(mode string) bool {
	switch mode {
	case models.GradebookRoundingHalfUpInt, models.GradebookRoundingHalfUp2DP:
		return true
	default:
		return false
	}
}

func gradebookComponentOrder(comp string) int {
	switch comp {
	case models.GradebookComponentFormatif:
		return 1
	case models.GradebookComponentSumatif:
		return 2
	case models.GradebookComponentSASSAT:
		return 3
	default:
		return 99
	}
}

type effectiveWeightConfig struct {
	Config models.GradebookWeightConfig
	Source string // "teaching_assignment" | "school_default" | "system_default"
}

func resolveEffectiveWeightConfig(
	db database.Database,
	schoolID string,
	academicYearID string,
	semesterID string,
	taID *string,
) (effectiveWeightConfig, error) {
	var rows []models.GradebookWeightConfig
	if err := db.Model(&models.GradebookWeightConfig{}).
		Where("school_id = ? AND academic_year_id = ? AND semester_id = ?", schoolID, academicYearID, semesterID).
		Find(&rows).Error; err != nil {
		return effectiveWeightConfig{}, err
	}

	var schoolDef *models.GradebookWeightConfig
	var taDef *models.GradebookWeightConfig
	targetTA := ""
	if taID != nil {
		targetTA = strings.TrimSpace(*taID)
	}
	for i := range rows {
		r := rows[i]
		if r.TeachingAssignmentID == nil || strings.TrimSpace(*r.TeachingAssignmentID) == "" {
			cp := r
			schoolDef = &cp
		} else if targetTA != "" && strings.TrimSpace(*r.TeachingAssignmentID) == targetTA {
			cp := r
			taDef = &cp
		}
	}

	if taDef != nil {
		return effectiveWeightConfig{Config: *taDef, Source: "teaching_assignment"}, nil
	}
	if schoolDef != nil {
		return effectiveWeightConfig{Config: *schoolDef, Source: "school_default"}, nil
	}

	return effectiveWeightConfig{
		Config: models.GradebookWeightConfig{
			SchoolID:             schoolID,
			AcademicYearID:       academicYearID,
			SemesterID:           semesterID,
			TeachingAssignmentID: taID,
			FormatifWeight:       models.DefaultFormatifWeight,
			SumatifWeight:        models.DefaultSumatifWeight,
			SasSatWeight:         models.DefaultSASSATWeight,
			RoundingMode:         models.GradebookRoundingHalfUpInt,
			KKTPThreshold:        models.DefaultKKTPThreshold,
		},
		Source: "system_default",
	}, nil
}

type computedStudentGrade struct {
	FormatifAvg          *float64
	SumatifAvg           *float64
	SasSatAvg            *float64
	FinalScore           *float64
	FinalScoreRounded    *int
	Predicate            *string
	IncompleteComponents []string
	WeightSnapshotJSON   *string
}

type weightSnapshotPayload struct {
	Source               string   `json:"source"`
	FormatifWeight       int      `json:"formatif_weight"`
	SumatifWeight        int      `json:"sumatif_weight"`
	SasSatWeight         int      `json:"sas_sat_weight"`
	RoundingMode         string   `json:"rounding_mode"`
	KKTPThreshold        float64  `json:"kktp_threshold"`
	IncompleteComponents []string `json:"incomplete_components"`
	Renormalized         bool     `json:"renormalized"`
}

func computeStudentWeightedGrade(
	eff effectiveWeightConfig,
	columns []models.GradebookColumn,
	scoresByColID map[string]models.GradebookScore,
) computedStudentGrade {
	type accum struct {
		weightedSum float64
		weightTotal float64
		count       int
	}
	accums := map[string]*accum{
		models.GradebookComponentFormatif: {},
		models.GradebookComponentSumatif:  {},
		models.GradebookComponentSASSAT:   {},
	}

	for _, col := range columns {
		if !col.IsIncludedInFinal {
			continue
		}
		acc, ok := accums[col.Component]
		if !ok {
			continue
		}
		sc, exists := scoresByColID[col.ID]
		if !exists || sc.NormalizedScore == nil {
			continue
		}
		w := col.ColumnWeight
		if w <= 0 {
			w = 1
		}
		acc.weightedSum += (*sc.NormalizedScore) * w
		acc.weightTotal += w
		acc.count++
	}

	exactAvg := map[string]*float64{}
	roundedAvg := map[string]*float64{}
	for _, comp := range []string{models.GradebookComponentFormatif, models.GradebookComponentSumatif, models.GradebookComponentSASSAT} {
		acc := accums[comp]
		if acc.count > 0 && acc.weightTotal > 0 {
			raw := acc.weightedSum / acc.weightTotal
			r2 := gradebookRoundHalfUp2DP(raw)
			exactAvg[comp] = &raw
			roundedAvg[comp] = &r2
		}
	}

	cfg := eff.Config
	compWeights := []struct {
		name   string
		weight int
	}{
		{models.GradebookComponentFormatif, cfg.FormatifWeight},
		{models.GradebookComponentSumatif, cfg.SumatifWeight},
		{models.GradebookComponentSASSAT, cfg.SasSatWeight},
	}

	incomplete := make([]string, 0, 3)
	activeWeightSum := 0
	weightedScoreSum := 0.0
	for _, cw := range compWeights {
		if cw.weight <= 0 {
			continue
		}
		avgPtr := exactAvg[cw.name]
		if avgPtr == nil {
			incomplete = append(incomplete, cw.name)
			continue
		}
		activeWeightSum += cw.weight
		weightedScoreSum += (*avgPtr) * float64(cw.weight)
	}

	res := computedStudentGrade{
		FormatifAvg:          roundedAvg[models.GradebookComponentFormatif],
		SumatifAvg:           roundedAvg[models.GradebookComponentSumatif],
		SasSatAvg:            roundedAvg[models.GradebookComponentSASSAT],
		IncompleteComponents: incomplete,
	}

	if activeWeightSum > 0 {
		rawFinal := weightedScoreSum / float64(activeWeightSum)
		final2DP := gradebookRoundHalfUp2DP(rawFinal)
		finalInt := gradebookRoundHalfUpInt(rawFinal)
		predBasis := float64(finalInt)
		if cfg.RoundingMode == models.GradebookRoundingHalfUp2DP {
			predBasis = final2DP
		}
		pred := gradebookPredicate(predBasis, cfg.KKTPThreshold)
		res.FinalScore = &final2DP
		res.FinalScoreRounded = &finalInt
		res.Predicate = &pred
	}

	snap := weightSnapshotPayload{
		Source:               eff.Source,
		FormatifWeight:       cfg.FormatifWeight,
		SumatifWeight:        cfg.SumatifWeight,
		SasSatWeight:         cfg.SasSatWeight,
		RoundingMode:         cfg.RoundingMode,
		KKTPThreshold:        cfg.KKTPThreshold,
		IncompleteComponents: incomplete,
		Renormalized:         activeWeightSum > 0 && activeWeightSum < 100,
	}
	if b, err := json.Marshal(snap); err == nil {
		s := string(b)
		res.WeightSnapshotJSON = &s
	}

	return res
}

// --- Shared Classroom Context & Lock Helpers ---

type gradebookTAContext struct {
	TA          models.TeachingAssignment
	AY          models.AcademicYear
	Sem         models.Semester
	Class       models.Class
	Subject     models.Book
	School      models.School
	EnrolledMap map[string]models.Student
	Enrolled    []models.Student
}

func loadGradebookTAContext(db database.Database, ta models.TeachingAssignment) (*gradebookTAContext, error) {
	var ay models.AcademicYear
	if err := db.Where("id = ? AND school_id = ?", ta.AcademicYearID, ta.SchoolID).First(&ay).Error(); err != nil {
		return nil, err
	}
	var sem models.Semester
	if err := db.Where("id = ? AND school_id = ?", ta.SemesterID, ta.SchoolID).First(&sem).Error(); err != nil {
		return nil, err
	}
	var cls models.Class
	_ = db.Where("id = ? AND school_id = ?", ta.ClassID, ta.SchoolID).First(&cls).Error()
	var subj models.Book
	_ = db.Where("id = ? AND school_id = ?", ta.SubjectID, ta.SchoolID).First(&subj).Error()
	var school models.School
	_ = db.Where("id = ?", ta.SchoolID).First(&school).Error()

	enrolledMap := loadEnrolledClassStudentSet(db, ta.SchoolID, ta.ClassID)
	enrolled := make([]models.Student, 0, len(enrolledMap))
	for _, st := range enrolledMap {
		enrolled = append(enrolled, st)
	}
	sort.Slice(enrolled, func(i, j int) bool {
		li := strings.ToLower(enrolled[i].Nama)
		lj := strings.ToLower(enrolled[j].Nama)
		if li != lj {
			return li < lj
		}
		return enrolled[i].ID < enrolled[j].ID
	})

	return &gradebookTAContext{
		TA:          ta,
		AY:          ay,
		Sem:         sem,
		Class:       cls,
		Subject:     subj,
		School:      school,
		EnrolledMap: enrolledMap,
		Enrolled:    enrolled,
	}, nil
}

func rejectCBTExamTokenForGradebook(c *gin.Context, actor ActorContext) bool {
	if strings.EqualFold(strings.TrimSpace(actor.TokenScope), models.SessionTypeCBTExam) {
		c.JSON(http.StatusForbidden, gin.H{"error": "token sesi CBT tidak dapat mengakses buku nilai"})
		return true
	}
	return false
}

func findLockedStudentIDs(db database.Database, schoolID string, studentIDs []string, academicYear string, semester int) []string {
	sid := strings.TrimSpace(schoolID)
	locked := make([]string, 0)
	for _, stID := range studentIDs {
		if err := ensureGradeEditable(db, &sid, stID, academicYear, semester); err != nil {
			locked = append(locked, stID)
		}
	}
	return locked
}

func sortGradebookColumns(cols []models.GradebookColumn) {
	sort.Slice(cols, func(i, j int) bool {
		ci := gradebookComponentOrder(cols[i].Component)
		cj := gradebookComponentOrder(cols[j].Component)
		if ci != cj {
			return ci < cj
		}
		if cols[i].SortOrder != cols[j].SortOrder {
			return cols[i].SortOrder < cols[j].SortOrder
		}
		if !cols[i].CreatedAt.Equal(cols[j].CreatedAt) {
			return cols[i].CreatedAt.Before(cols[j].CreatedAt)
		}
		return cols[i].ID < cols[j].ID
	})
}

func recalculateSubjectFinalGradesForTA(
	tx database.Database,
	taCtx *gradebookTAContext,
	studentIDs []string,
	updatedBy *string,
) ([]models.SubjectFinalGrade, []string, error) {
	if len(studentIDs) == 0 {
		return []models.SubjectFinalGrade{}, []string{}, nil
	}

	taID := taCtx.TA.ID
	eff, err := resolveEffectiveWeightConfig(tx, taCtx.TA.SchoolID, taCtx.TA.AcademicYearID, taCtx.TA.SemesterID, &taID)
	if err != nil {
		return nil, nil, err
	}

	var cols []models.GradebookColumn
	if err := tx.Model(&models.GradebookColumn{}).
		Where("school_id = ? AND teaching_assignment_id = ?", taCtx.TA.SchoolID, taCtx.TA.ID).
		Find(&cols).Error; err != nil {
		return nil, nil, err
	}

	colIDs := make([]string, 0, len(cols))
	for _, col := range cols {
		colIDs = append(colIDs, col.ID)
	}

	var scores []models.GradebookScore
	if len(colIDs) > 0 {
		if err := tx.Model(&models.GradebookScore{}).
			Where("school_id = ? AND column_id IN ?", taCtx.TA.SchoolID, colIDs).
			Find(&scores).Error; err != nil {
			return nil, nil, err
		}
	}

	scoresByStudent := make(map[string]map[string]models.GradebookScore, len(studentIDs))
	for _, sc := range scores {
		if scoresByStudent[sc.StudentID] == nil {
			scoresByStudent[sc.StudentID] = make(map[string]models.GradebookScore)
		}
		scoresByStudent[sc.StudentID][sc.ColumnID] = sc
	}

	var existingRows []models.SubjectFinalGrade
	if err := tx.Model(&models.SubjectFinalGrade{}).
		Where("school_id = ? AND teaching_assignment_id = ?", taCtx.TA.SchoolID, taCtx.TA.ID).
		Find(&existingRows).Error; err != nil {
		return nil, nil, err
	}
	existingByStudent := make(map[string]models.SubjectFinalGrade, len(existingRows))
	for _, r := range existingRows {
		existingByStudent[r.StudentID] = r
	}

	now := time.Now().UTC()
	sid := taCtx.TA.SchoolID
	updated := make([]models.SubjectFinalGrade, 0, len(studentIDs))
	lockedIDs := make([]string, 0)

	for _, stID := range studentIDs {
		if lockErr := ensureGradeEditable(tx, &sid, stID, taCtx.AY.Year, taCtx.Sem.OrderNo); lockErr != nil {
			lockedIDs = append(lockedIDs, stID)
			continue
		}

		comp := computeStudentWeightedGrade(eff, cols, scoresByStudent[stID])

		var enrollmentID *string
		if enr, enrErr := resolveEnrollmentForTerm(tx, &sid, nil, stID, taCtx.AY.Year, taCtx.Sem.OrderNo); enrErr == nil && enr != nil {
			eid := enr.ID
			enrollmentID = &eid
		}

		if ex, exists := existingByStudent[stID]; exists {
			updates := map[string]interface{}{
				"enrollment_id":        enrollmentID,
				"formatif_avg":         comp.FormatifAvg,
				"sumatif_avg":          comp.SumatifAvg,
				"sas_sat_avg":          comp.SasSatAvg,
				"final_score":          comp.FinalScore,
				"final_score_rounded":  comp.FinalScoreRounded,
				"predicate":            comp.Predicate,
				"weight_snapshot_json": comp.WeightSnapshotJSON,
				"computed_at":          now,
				"updated_by":           updatedBy,
				"updated_at":           now,
			}
			res := updateModelWhere(tx, &models.SubjectFinalGrade{}, "id = ? AND school_id = ?", []interface{}{ex.ID, sid}, updates)
			if res != nil && res.Error != nil {
				return nil, nil, res.Error
			}
			ex.EnrollmentID = enrollmentID
			ex.FormatifAvg = comp.FormatifAvg
			ex.SumatifAvg = comp.SumatifAvg
			ex.SasSatAvg = comp.SasSatAvg
			ex.FinalScore = comp.FinalScore
			ex.FinalScoreRounded = comp.FinalScoreRounded
			ex.Predicate = comp.Predicate
			ex.WeightSnapshotJSON = comp.WeightSnapshotJSON
			ex.ComputedAt = now
			ex.UpdatedBy = updatedBy
			updated = append(updated, ex)
		} else {
			row := models.SubjectFinalGrade{
				UUIDPrimaryKey:       models.UUIDPrimaryKey{ID: uuid.NewString()},
				SchoolID:             sid,
				TeachingAssignmentID: taCtx.TA.ID,
				ClassID:              taCtx.TA.ClassID,
				SubjectID:            taCtx.TA.SubjectID,
				StudentID:            stID,
				EnrollmentID:         enrollmentID,
				AcademicYear:         taCtx.AY.Year,
				Semester:             taCtx.Sem.OrderNo,
				FormatifAvg:          comp.FormatifAvg,
				SumatifAvg:           comp.SumatifAvg,
				SasSatAvg:            comp.SasSatAvg,
				FinalScore:           comp.FinalScore,
				FinalScoreRounded:    comp.FinalScoreRounded,
				Predicate:            comp.Predicate,
				WeightSnapshotJSON:   comp.WeightSnapshotJSON,
				ComputedAt:           now,
				UpdatedBy:            updatedBy,
			}
			if err := tx.Create(&row).Error; err != nil {
				return nil, nil, err
			}
			updated = append(updated, row)
		}
	}

	return updated, lockedIDs, nil
}

// --- Weight Configuration Handlers ---

// GetWeights handles GET /api/v1/gradebook/weights
func (r *gradebookRepository) GetWeights(c *gin.Context) {
	ctxDB := requestDB(r.DB, c)
	actor, ok := resolveActor(ctxDB, c)
	if !ok {
		return
	}
	if rejectCBTExamTokenForGradebook(c, actor) {
		return
	}

	taIDParam := strings.TrimSpace(c.Query("teaching_assignment_id"))
	if taIDParam != "" {
		if !isValidUUID(taIDParam) {
			c.JSON(http.StatusNotFound, gin.H{"error": "classroom not found"})
			return
		}
		allowed, ta, err := CanAccessTeachingAssignment(ctxDB, actor, taIDParam)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to verify authorization"})
			return
		}
		if !allowed || ta == nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "classroom not found"})
			return
		}
		eff, err := resolveEffectiveWeightConfig(ctxDB, ta.SchoolID, ta.AcademicYearID, ta.SemesterID, &ta.ID)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to resolve weight configuration"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"data": eff.Config, "source": eff.Source})
		return
	}

	ayID := strings.TrimSpace(c.Query("academic_year_id"))
	semID := strings.TrimSpace(c.Query("semester_id"))
	if !isValidUUID(ayID) || !isValidUUID(semID) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "teaching_assignment_id or (academic_year_id and semester_id) required"})
		return
	}
	schoolID := ""
	if actor.SchoolID != nil {
		schoolID = strings.TrimSpace(*actor.SchoolID)
	}
	if actor.Role == auth.RoleSuperAdmin {
		if qSID := strings.TrimSpace(c.Query("school_id")); qSID != "" {
			schoolID = qSID
		}
	}
	if !isValidUUID(schoolID) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "school_id is required"})
		return
	}

	eff, err := resolveEffectiveWeightConfig(ctxDB, schoolID, ayID, semID, nil)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to resolve weight configuration"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": eff.Config, "source": eff.Source})
}

type upsertWeightsRequest struct {
	SchoolID             *string  `json:"school_id"`
	AcademicYearID       string   `json:"academic_year_id"`
	SemesterID           string   `json:"semester_id"`
	TeachingAssignmentID *string  `json:"teaching_assignment_id"`
	FormatifWeight       int      `json:"formatif_weight"`
	SumatifWeight        int      `json:"sumatif_weight"`
	SasSatWeight         int      `json:"sas_sat_weight"`
	RoundingMode         string   `json:"rounding_mode"`
	KKTPThreshold        *float64 `json:"kktp_threshold"`
}

// UpsertWeights handles PUT /api/v1/gradebook/weights
func (r *gradebookRepository) UpsertWeights(c *gin.Context) {
	ctxDB := requestDB(r.DB, c)
	actor, ok := resolveActor(ctxDB, c)
	if !ok {
		return
	}
	if rejectCBTExamTokenForGradebook(c, actor) {
		return
	}

	var req upsertWeightsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Deterministic weight validation (422)
	if req.FormatifWeight < 0 || req.FormatifWeight > 100 ||
		req.SumatifWeight < 0 || req.SumatifWeight > 100 ||
		req.SasSatWeight < 0 || req.SasSatWeight > 100 {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "each component weight must be between 0 and 100"})
		return
	}
	if req.FormatifWeight+req.SumatifWeight+req.SasSatWeight != 100 {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "formatif_weight + sumatif_weight + sas_sat_weight must equal 100"})
		return
	}

	roundingMode := strings.ToLower(strings.TrimSpace(req.RoundingMode))
	if roundingMode == "" {
		roundingMode = models.GradebookRoundingHalfUpInt
	}
	if !isValidGradebookRoundingMode(roundingMode) {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "invalid rounding_mode (allowed: half_up_int, half_up_2dp)"})
		return
	}

	kktp := models.DefaultKKTPThreshold
	if req.KKTPThreshold != nil {
		kktp = *req.KKTPThreshold
	}
	if kktp < 0 || kktp > 100 {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "kktp_threshold must be between 0 and 100"})
		return
	}

	taID := normalizeOptionalID(req.TeachingAssignmentID)
	var (
		schoolID       string
		academicYearID string
		semesterID     string
		targetTAs      []models.TeachingAssignment
		ay             models.AcademicYear
		sem            models.Semester
	)

	if taID != nil {
		if !isValidUUID(*taID) {
			c.JSON(http.StatusNotFound, gin.H{"error": "classroom not found"})
			return
		}
		allowed, ta, err := CanManageTeachingAssignment(ctxDB, actor, *taID)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to verify authorization"})
			return
		}
		if !allowed || ta == nil {
			c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: not authorized to manage weights for this classroom"})
			return
		}
		schoolID = ta.SchoolID
		academicYearID = ta.AcademicYearID
		semesterID = ta.SemesterID
		targetTAs = []models.TeachingAssignment{*ta}

		if err := ctxDB.Where("id = ? AND school_id = ?", academicYearID, schoolID).First(&ay).Error(); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "academic_year not found"})
			return
		}
		if err := ctxDB.Where("id = ? AND school_id = ?", semesterID, schoolID).First(&sem).Error(); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "semester not found"})
			return
		}

		// 423 Locked if ANY enrolled student in this TA is finalized
		enrolledMap := loadEnrolledClassStudentSet(ctxDB, schoolID, ta.ClassID)
		studentIDs := make([]string, 0, len(enrolledMap))
		for id := range enrolledMap {
			studentIDs = append(studentIDs, id)
		}
		sort.Strings(studentIDs)
		if lockedIDs := findLockedStudentIDs(ctxDB, schoolID, studentIDs, ay.Year, sem.OrderNo); len(lockedIDs) > 0 {
			c.JSON(http.StatusLocked, gin.H{
				"error":              "report card is finalized; weight configuration is locked",
				"locked_count":       len(lockedIDs),
				"locked_student_ids": lockedIDs,
			})
			return
		}
	} else {
		// School-level default requires admin or super_admin
		if !auth.IsAdminLike(actor.Role) {
			c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: admin role required for school-default weight configuration"})
			return
		}
		sidPtr, _, ok := resolveWriteSchoolID(c, req.SchoolID)
		if !ok {
			return
		}
		schoolID = strings.TrimSpace(*sidPtr)
		academicYearID = strings.TrimSpace(req.AcademicYearID)
		semesterID = strings.TrimSpace(req.SemesterID)
		if !isValidUUID(academicYearID) || !isValidUUID(semesterID) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "academic_year_id and semester_id are required"})
			return
		}
		if err := ctxDB.Where("id = ? AND school_id = ?", academicYearID, schoolID).First(&ay).Error(); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "academic_year not found"})
			return
		}
		if err := ctxDB.Where("id = ? AND school_id = ?", semesterID, schoolID).First(&sem).Error(); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "semester not found"})
			return
		}

		// 423 Locked if ANY report card in this school + term is finalized
		var finalizedReports []models.ReportCard
		if err := ctxDB.Model(&models.ReportCard{}).
			Where("school_id = ? AND academic_year = ? AND semester = ? AND status = ?",
				schoolID, ay.Year, sem.OrderNo, models.ReportCardFinalized).
			Find(&finalizedReports).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to check report lock status"})
			return
		}
		if len(finalizedReports) > 0 {
			lockedIDs := make([]string, 0, len(finalizedReports))
			for _, rc := range finalizedReports {
				lockedIDs = append(lockedIDs, rc.StudentID)
			}
			lockedIDs = dedupStrings(lockedIDs)
			sort.Strings(lockedIDs)
			c.JSON(http.StatusLocked, gin.H{
				"error":              "report card is finalized; school weight configuration is locked",
				"locked_count":       len(lockedIDs),
				"locked_student_ids": lockedIDs,
			})
			return
		}

		_ = ctxDB.Model(&models.TeachingAssignment{}).
			Where("school_id = ? AND academic_year_id = ? AND semester_id = ?", schoolID, academicYearID, semesterID).
			Find(&targetTAs).Error
	}

	var updatedBy *string
	if isValidUUID(actor.UserID) {
		uid := actor.UserID
		updatedBy = &uid
	}

	var saved models.GradebookWeightConfig
	recalculatedCount := 0
	now := time.Now().UTC()

	if err := ctxDB.Transaction(func(tx database.Database) error {
		var existingRows []models.GradebookWeightConfig
		if err := tx.Model(&models.GradebookWeightConfig{}).
			Where("school_id = ? AND academic_year_id = ? AND semester_id = ?", schoolID, academicYearID, semesterID).
			Find(&existingRows).Error; err != nil {
			return err
		}

		var existing *models.GradebookWeightConfig
		for i := range existingRows {
			row := existingRows[i]
			if taID == nil {
				if row.TeachingAssignmentID == nil || strings.TrimSpace(*row.TeachingAssignmentID) == "" {
					cp := row
					existing = &cp
					break
				}
			} else if row.TeachingAssignmentID != nil && strings.TrimSpace(*row.TeachingAssignmentID) == *taID {
				cp := row
				existing = &cp
				break
			}
		}

		if existing == nil {
			saved = models.GradebookWeightConfig{
				UUIDPrimaryKey:       models.UUIDPrimaryKey{ID: uuid.NewString()},
				SchoolID:             schoolID,
				AcademicYearID:       academicYearID,
				SemesterID:           semesterID,
				TeachingAssignmentID: taID,
				FormatifWeight:       req.FormatifWeight,
				SumatifWeight:        req.SumatifWeight,
				SasSatWeight:         req.SasSatWeight,
				RoundingMode:         roundingMode,
				KKTPThreshold:        gradebookRoundHalfUp2DP(kktp),
				UpdatedBy:            updatedBy,
			}
			if err := tx.Create(&saved).Error; err != nil {
				return err
			}
		} else {
			res := updateModelWhere(
				tx,
				&models.GradebookWeightConfig{},
				"id = ? AND school_id = ?",
				[]interface{}{existing.ID, schoolID},
				map[string]interface{}{
					"formatif_weight": req.FormatifWeight,
					"sumatif_weight":  req.SumatifWeight,
					"sas_sat_weight":  req.SasSatWeight,
					"rounding_mode":   roundingMode,
					"kktp_threshold":  gradebookRoundHalfUp2DP(kktp),
					"updated_by":      updatedBy,
					"updated_at":      now,
				},
			)
			if res != nil && res.Error != nil {
				return res.Error
			}
			existing.FormatifWeight = req.FormatifWeight
			existing.SumatifWeight = req.SumatifWeight
			existing.SasSatWeight = req.SasSatWeight
			existing.RoundingMode = roundingMode
			existing.KKTPThreshold = gradebookRoundHalfUp2DP(kktp)
			existing.UpdatedBy = updatedBy
			saved = *existing
		}

		// Recalculate unlocked subject_final_grades for impacted teaching assignments
		for _, ta := range targetTAs {
			taCtx, ctxErr := loadGradebookTAContext(tx, ta)
			if ctxErr != nil {
				continue
			}
			stIDs := make([]string, 0, len(taCtx.Enrolled))
			for _, st := range taCtx.Enrolled {
				stIDs = append(stIDs, st.ID)
			}
			upd, _, recErr := recalculateSubjectFinalGradesForTA(tx, taCtx, stIDs, updatedBy)
			if recErr != nil {
				return recErr
			}
			recalculatedCount += len(upd)
		}

		sidCopy := schoolID
		entityType := "school"
		entityID := schoolID
		if taID != nil {
			entityType = "teaching_assignment"
			entityID = *taID
		}
		return writeAuditLogChecked(tx, c, models.AuditLog{
			SchoolID:   &sidCopy,
			Action:     "gradebook_weights_updated",
			EntityType: entityType,
			EntityID:   entityID,
			AfterJSON: auditJSON(map[string]any{
				"config_id":              saved.ID,
				"teaching_assignment_id": taID,
				"formatif_weight":        saved.FormatifWeight,
				"sumatif_weight":         saved.SumatifWeight,
				"sas_sat_weight":         saved.SasSatWeight,
				"rounding_mode":          saved.RoundingMode,
				"kktp_threshold":         saved.KKTPThreshold,
				"recalculated_count":     recalculatedCount,
			}),
		})
	}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to save weight configuration"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"data":               saved,
		"recalculated_count": recalculatedCount,
	})
}

// --- Classroom Gradebook Matrix Read ---

type gradebookStudentRowDTO struct {
	StudentID            string                    `json:"student_id"`
	StudentName          string                    `json:"student_name"`
	NIS                  string                    `json:"nis,omitempty"`
	NISN                 string                    `json:"nisn,omitempty"`
	ReportLocked         bool                      `json:"report_locked"`
	IncompleteComponents []string                  `json:"incomplete_components"`
	Scores               []models.GradebookScore   `json:"scores"`
	FinalGrade           *models.SubjectFinalGrade `json:"final_grade,omitempty"`
}

// GetClassroomGradebook handles GET /api/v1/gradebook/classrooms/:ta_id
func (r *gradebookRepository) GetClassroomGradebook(c *gin.Context) {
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

	allowed, ta, err := CanAccessTeachingAssignment(ctxDB, actor, taID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to verify classroom access"})
		return
	}
	if !allowed || ta == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "classroom not found"})
		return
	}

	taCtx, err := loadGradebookTAContext(ctxDB, *ta)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load classroom context"})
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
	sortGradebookColumns(cols)

	targetStudents := taCtx.Enrolled
	isLearner := actor.Role == auth.RoleSiswa || actor.Role == auth.RoleOrangTua
	if isLearner {
		_, scopedIDs, scopeErr := ScopedStudentIDs(ctxDB, actor)
		if scopeErr != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to resolve student scope"})
			return
		}
		filtered := make([]models.Student, 0, len(scopedIDs))
		for _, st := range taCtx.Enrolled {
			if containsString(scopedIDs, st.ID) {
				filtered = append(filtered, st)
			}
		}
		targetStudents = filtered
	}

	targetStudentSet := make(map[string]bool, len(targetStudents))
	for _, st := range targetStudents {
		targetStudentSet[st.ID] = true
	}

	colIDs := make([]string, 0, len(cols))
	for _, col := range cols {
		colIDs = append(colIDs, col.ID)
	}

	var allScores []models.GradebookScore
	if len(colIDs) > 0 {
		_ = ctxDB.Model(&models.GradebookScore{}).
			Where("school_id = ? AND column_id IN ?", ta.SchoolID, colIDs).
			Find(&allScores).Error
	}

	scopedScores := make([]models.GradebookScore, 0, len(allScores))
	scoresByStudentMap := make(map[string]map[string]models.GradebookScore, len(targetStudents))
	scoresListByStudent := make(map[string][]models.GradebookScore, len(targetStudents))
	for _, sc := range allScores {
		if !targetStudentSet[sc.StudentID] {
			continue
		}
		scopedScores = append(scopedScores, sc)
		if scoresByStudentMap[sc.StudentID] == nil {
			scoresByStudentMap[sc.StudentID] = map[string]models.GradebookScore{}
		}
		scoresByStudentMap[sc.StudentID][sc.ColumnID] = sc
		scoresListByStudent[sc.StudentID] = append(scoresListByStudent[sc.StudentID], sc)
	}

	var allFinals []models.SubjectFinalGrade
	_ = ctxDB.Model(&models.SubjectFinalGrade{}).
		Where("school_id = ? AND teaching_assignment_id = ?", ta.SchoolID, ta.ID).
		Find(&allFinals).Error

	finalByStudent := make(map[string]models.SubjectFinalGrade, len(targetStudents))
	scopedFinals := make([]models.SubjectFinalGrade, 0, len(targetStudents))
	for _, fg := range allFinals {
		if !targetStudentSet[fg.StudentID] {
			continue
		}
		finalByStudent[fg.StudentID] = fg
		scopedFinals = append(scopedFinals, fg)
	}

	sid := ta.SchoolID
	rows := make([]gradebookStudentRowDTO, 0, len(targetStudents))
	for _, st := range targetStudents {
		locked := ensureGradeEditable(ctxDB, &sid, st.ID, taCtx.AY.Year, taCtx.Sem.OrderNo) != nil
		comp := computeStudentWeightedGrade(eff, cols, scoresByStudentMap[st.ID])
		var fgPtr *models.SubjectFinalGrade
		if fg, exists := finalByStudent[st.ID]; exists {
			cp := fg
			fgPtr = &cp
		} else if comp.FinalScore != nil {
			preview := models.SubjectFinalGrade{
				SchoolID:             sid,
				TeachingAssignmentID: ta.ID,
				ClassID:              ta.ClassID,
				SubjectID:            ta.SubjectID,
				StudentID:            st.ID,
				AcademicYear:         taCtx.AY.Year,
				Semester:             taCtx.Sem.OrderNo,
				FormatifAvg:          comp.FormatifAvg,
				SumatifAvg:           comp.SumatifAvg,
				SasSatAvg:            comp.SasSatAvg,
				FinalScore:           comp.FinalScore,
				FinalScoreRounded:    comp.FinalScoreRounded,
				Predicate:            comp.Predicate,
				WeightSnapshotJSON:   comp.WeightSnapshotJSON,
			}
			fgPtr = &preview
		}
		stScores := scoresListByStudent[st.ID]
		if stScores == nil {
			stScores = []models.GradebookScore{}
		}
		rows = append(rows, gradebookStudentRowDTO{
			StudentID:            st.ID,
			StudentName:          st.Nama,
			NIS:                  st.NIS,
			NISN:                 st.NISN,
			ReportLocked:         locked,
			IncompleteComponents: comp.IncompleteComponents,
			Scores:               stScores,
			FinalGrade:           fgPtr,
		})
	}

	c.JSON(http.StatusOK, gin.H{
		"data": gin.H{
			"teaching_assignment":  taCtx.TA,
			"academic_year":        taCtx.AY.Year,
			"semester":             taCtx.Sem.OrderNo,
			"class_name":           taCtx.Class.Name,
			"subject_title":        taCtx.Subject.Title,
			"weight_config":        eff.Config,
			"weight_source":        eff.Source,
			"columns":              cols,
			"students":             rows,
			"scores":               scopedScores,
			"subject_final_grades": scopedFinals,
			"is_learner_view":      isLearner,
		},
	})
}

// --- Column CRUD Handlers ---

type createGradebookColumnRequest struct {
	Title               string   `json:"title" binding:"required"`
	Component           string   `json:"component" binding:"required"`
	LearningObjectiveID *string  `json:"learning_objective_id"`
	MaxScore            *float64 `json:"max_score"`
	ColumnWeight        *float64 `json:"column_weight"`
	SortOrder           *int     `json:"sort_order"`
	IsIncludedInFinal   *bool    `json:"is_included_in_final"`
}

// CreateColumn handles POST /api/v1/gradebook/classrooms/:ta_id/columns
func (r *gradebookRepository) CreateColumn(c *gin.Context) {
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
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: not authorized to manage gradebook columns"})
		return
	}

	taCtx, err := loadGradebookTAContext(ctxDB, *ta)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load classroom context"})
		return
	}

	// 423 Locked if ALL enrolled students in TA are finalized
	if len(taCtx.Enrolled) > 0 {
		allIDs := make([]string, 0, len(taCtx.Enrolled))
		for _, st := range taCtx.Enrolled {
			allIDs = append(allIDs, st.ID)
		}
		lockedIDs := findLockedStudentIDs(ctxDB, ta.SchoolID, allIDs, taCtx.AY.Year, taCtx.Sem.OrderNo)
		if len(lockedIDs) == len(allIDs) {
			c.JSON(http.StatusLocked, gin.H{
				"error":              "all report cards in this classroom are finalized; gradebook columns are locked",
				"locked_count":       len(lockedIDs),
				"locked_student_ids": lockedIDs,
			})
			return
		}
	}

	var req createGradebookColumnRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	title := sanitize.PlainText(req.Title)
	if title == "" || len([]rune(title)) > 255 {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "title is required (max 255 chars)"})
		return
	}

	component := strings.ToLower(strings.TrimSpace(req.Component))
	if !isValidGradebookComponent(component) {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "invalid component (allowed: formatif, sumatif, sas_sat)"})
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

	colWeight := 1.0
	if req.ColumnWeight != nil {
		colWeight = *req.ColumnWeight
	}
	if colWeight <= 0 || colWeight > 100 {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "column_weight must be > 0 and <= 100"})
		return
	}

	loID, loStatus, loErr := validateLearningObjectiveInSchool(ctxDB, ta.SchoolID, req.LearningObjectiveID)
	if loStatus != 0 {
		c.JSON(loStatus, gin.H{"error": loErr})
		return
	}

	isIncluded := true
	if req.IsIncludedInFinal != nil {
		isIncluded = *req.IsIncludedInFinal
	}

	sortOrder := 0
	if req.SortOrder != nil {
		sortOrder = *req.SortOrder
	} else {
		var existingCols []models.GradebookColumn
		_ = ctxDB.Model(&models.GradebookColumn{}).
			Where("school_id = ? AND teaching_assignment_id = ?", ta.SchoolID, ta.ID).
			Find(&existingCols).Error
		sortOrder = len(existingCols) + 1
	}

	var createdBy *string
	if isValidUUID(actor.UserID) {
		uid := actor.UserID
		createdBy = &uid
	}

	col := models.GradebookColumn{
		UUIDPrimaryKey:       models.UUIDPrimaryKey{ID: uuid.NewString()},
		SchoolID:             ta.SchoolID,
		TeachingAssignmentID: ta.ID,
		Title:                title,
		Component:            component,
		LearningObjectiveID:  loID,
		SourceType:           models.GradebookSourceManual,
		MaxScore:             gradebookRoundHalfUp2DP(maxScore),
		ColumnWeight:         gradebookRoundHalfUp2DP(colWeight),
		SortOrder:            sortOrder,
		IsIncludedInFinal:    isIncluded,
		CreatedBy:            createdBy,
	}

	if err := ctxDB.Create(&col).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create gradebook column"})
		return
	}

	c.JSON(http.StatusCreated, gin.H{"data": col})
}

func (r *gradebookRepository) loadColumnForManage(c *gin.Context) (*models.GradebookColumn, *gradebookTAContext, ActorContext, bool) {
	ctxDB := requestDB(r.DB, c)
	actor, ok := resolveActor(ctxDB, c)
	if !ok {
		return nil, nil, ActorContext{}, false
	}
	if rejectCBTExamTokenForGradebook(c, actor) {
		return nil, nil, actor, false
	}

	colID := strings.TrimSpace(c.Param("id"))
	if !isValidUUID(colID) {
		c.JSON(http.StatusNotFound, gin.H{"error": "gradebook column not found"})
		return nil, nil, actor, false
	}

	var col models.GradebookColumn
	q := ctxDB.Where("id = ?", colID)
	if actor.Role != auth.RoleSuperAdmin {
		if actor.SchoolID == nil || strings.TrimSpace(*actor.SchoolID) == "" {
			c.JSON(http.StatusNotFound, gin.H{"error": "gradebook column not found"})
			return nil, nil, actor, false
		}
		q = q.Where("school_id = ?", strings.TrimSpace(*actor.SchoolID))
	}
	if err := q.First(&col).Error(); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "gradebook column not found"})
			return nil, nil, actor, false
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load gradebook column"})
		return nil, nil, actor, false
	}

	allowed, ta, err := CanManageTeachingAssignment(ctxDB, actor, col.TeachingAssignmentID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to verify authorization"})
		return nil, nil, actor, false
	}
	if !allowed || ta == nil {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: not authorized to manage this gradebook column"})
		return nil, nil, actor, false
	}

	taCtx, err := loadGradebookTAContext(ctxDB, *ta)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load classroom context"})
		return nil, nil, actor, false
	}
	return &col, taCtx, actor, true
}

type updateGradebookColumnRequest struct {
	Title               *string  `json:"title"`
	Component           *string  `json:"component"`
	LearningObjectiveID *string  `json:"learning_objective_id"`
	MaxScore            *float64 `json:"max_score"`
	ColumnWeight        *float64 `json:"column_weight"`
	SortOrder           *int     `json:"sort_order"`
	IsIncludedInFinal   *bool    `json:"is_included_in_final"`
}

// UpdateColumn handles PUT /api/v1/gradebook/columns/:id
func (r *gradebookRepository) UpdateColumn(c *gin.Context) {
	col, taCtx, actor, ok := r.loadColumnForManage(c)
	if !ok {
		return
	}
	ctxDB := requestDB(r.DB, c)

	// 423 Locked if ANY student in TA is finalized
	allIDs := make([]string, 0, len(taCtx.Enrolled))
	for _, st := range taCtx.Enrolled {
		allIDs = append(allIDs, st.ID)
	}
	if lockedIDs := findLockedStudentIDs(ctxDB, col.SchoolID, allIDs, taCtx.AY.Year, taCtx.Sem.OrderNo); len(lockedIDs) > 0 {
		c.JSON(http.StatusLocked, gin.H{
			"error":              "report card is finalized; gradebook column is locked",
			"locked_count":       len(lockedIDs),
			"locked_student_ids": lockedIDs,
		})
		return
	}

	var req updateGradebookColumnRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	now := time.Now().UTC()
	updates := map[string]interface{}{"updated_at": now}
	maxScoreChanged := false

	if req.Title != nil {
		t := sanitize.PlainText(*req.Title)
		if t == "" || len([]rune(t)) > 255 {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "title must be 1..255 chars"})
			return
		}
		updates["title"] = t
		col.Title = t
	}
	if req.Component != nil {
		comp := strings.ToLower(strings.TrimSpace(*req.Component))
		if !isValidGradebookComponent(comp) {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "invalid component (allowed: formatif, sumatif, sas_sat)"})
			return
		}
		updates["component"] = comp
		col.Component = comp
	}
	if req.LearningObjectiveID != nil {
		loID, loStatus, loErr := validateLearningObjectiveInSchool(ctxDB, col.SchoolID, req.LearningObjectiveID)
		if loStatus != 0 {
			c.JSON(loStatus, gin.H{"error": loErr})
			return
		}
		updates["learning_objective_id"] = loID
		col.LearningObjectiveID = loID
	}
	if req.MaxScore != nil {
		if *req.MaxScore <= 0 || *req.MaxScore > 1000 {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "max_score must be > 0 and <= 1000"})
			return
		}
		newMax := gradebookRoundHalfUp2DP(*req.MaxScore)
		if math.Abs(newMax-col.MaxScore) > 1e-6 {
			maxScoreChanged = true
			// Ensure no existing raw_score exceeds new max_score
			var existingScores []models.GradebookScore
			_ = ctxDB.Model(&models.GradebookScore{}).
				Where("school_id = ? AND column_id = ?", col.SchoolID, col.ID).
				Find(&existingScores).Error
			for _, sc := range existingScores {
				if sc.RawScore != nil && *sc.RawScore > newMax+1e-6 {
					c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "new max_score is lower than existing student raw_score"})
					return
				}
			}
		}
		updates["max_score"] = newMax
		col.MaxScore = newMax
	}
	if req.ColumnWeight != nil {
		if *req.ColumnWeight <= 0 || *req.ColumnWeight > 100 {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "column_weight must be > 0 and <= 100"})
			return
		}
		w := gradebookRoundHalfUp2DP(*req.ColumnWeight)
		updates["column_weight"] = w
		col.ColumnWeight = w
	}
	if req.SortOrder != nil {
		updates["sort_order"] = *req.SortOrder
		col.SortOrder = *req.SortOrder
	}
	if req.IsIncludedInFinal != nil {
		updates["is_included_in_final"] = *req.IsIncludedInFinal
		col.IsIncludedInFinal = *req.IsIncludedInFinal
	}

	var updatedBy *string
	if isValidUUID(actor.UserID) {
		uid := actor.UserID
		updatedBy = &uid
	}

	if err := ctxDB.Transaction(func(tx database.Database) error {
		res := updateModelWhere(tx, &models.GradebookColumn{}, "id = ? AND school_id = ?", []interface{}{col.ID, col.SchoolID}, updates)
		if res != nil && res.Error != nil {
			return res.Error
		}
		if maxScoreChanged {
			var scores []models.GradebookScore
			if err := tx.Model(&models.GradebookScore{}).
				Where("school_id = ? AND column_id = ?", col.SchoolID, col.ID).
				Find(&scores).Error; err != nil {
				return err
			}
			for _, sc := range scores {
				if sc.RawScore != nil {
					norm := gradebookNormalizeScore(*sc.RawScore, col.MaxScore)
					r := updateModelWhere(tx, &models.GradebookScore{}, "id = ? AND school_id = ?", []interface{}{sc.ID, col.SchoolID}, map[string]interface{}{
						"normalized_score": norm,
						"updated_at":       now,
					})
					if r != nil && r.Error != nil {
						return r.Error
					}
				}
			}
		}
		_, _, recErr := recalculateSubjectFinalGradesForTA(tx, taCtx, allIDs, updatedBy)
		return recErr
	}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update gradebook column"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": col})
}

// DeleteColumn handles DELETE /api/v1/gradebook/columns/:id
func (r *gradebookRepository) DeleteColumn(c *gin.Context) {
	col, taCtx, actor, ok := r.loadColumnForManage(c)
	if !ok {
		return
	}
	ctxDB := requestDB(r.DB, c)

	allIDs := make([]string, 0, len(taCtx.Enrolled))
	for _, st := range taCtx.Enrolled {
		allIDs = append(allIDs, st.ID)
	}
	if lockedIDs := findLockedStudentIDs(ctxDB, col.SchoolID, allIDs, taCtx.AY.Year, taCtx.Sem.OrderNo); len(lockedIDs) > 0 {
		c.JSON(http.StatusLocked, gin.H{
			"error":              "report card is finalized; gradebook column is locked",
			"locked_count":       len(lockedIDs),
			"locked_student_ids": lockedIDs,
		})
		return
	}

	var updatedBy *string
	if isValidUUID(actor.UserID) {
		uid := actor.UserID
		updatedBy = &uid
	}

	if err := ctxDB.Transaction(func(tx database.Database) error {
		if err := tx.Where("id = ? AND school_id = ?", col.ID, col.SchoolID).Delete(&models.GradebookColumn{}).Error; err != nil {
			return err
		}
		_, _, recErr := recalculateSubjectFinalGradesForTA(tx, taCtx, allIDs, updatedBy)
		return recErr
	}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete gradebook column"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "gradebook column deleted"})
}

// --- Bulk Score Upsert Handler ---

type bulkScoreEntry struct {
	ColumnID  string   `json:"column_id" binding:"required"`
	StudentID string   `json:"student_id" binding:"required"`
	RawScore  *float64 `json:"raw_score"`
	Notes     string   `json:"notes"`
}

type bulkUpsertScoresRequest struct {
	Scores []bulkScoreEntry `json:"scores" binding:"required"`
	Strict bool             `json:"strict"`
}

// BulkUpsertScores handles PUT /api/v1/gradebook/classrooms/:ta_id/scores/bulk
func (r *gradebookRepository) BulkUpsertScores(c *gin.Context) {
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
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: not authorized to enter scores for this classroom"})
		return
	}

	var req bulkUpsertScoresRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if len(req.Scores) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "scores cannot be empty"})
		return
	}

	taCtx, err := loadGradebookTAContext(ctxDB, *ta)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load classroom context"})
		return
	}

	var cols []models.GradebookColumn
	if err := ctxDB.Model(&models.GradebookColumn{}).
		Where("school_id = ? AND teaching_assignment_id = ?", ta.SchoolID, ta.ID).
		Find(&cols).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load columns"})
		return
	}
	colByID := make(map[string]models.GradebookColumn, len(cols))
	for _, col := range cols {
		colByID[col.ID] = col
	}

	// Validate all entries up front (422 on invalid score range / column / enrollment)
	targetStudentIDs := make([]string, 0, len(req.Scores))
	for _, entry := range req.Scores {
		cid := strings.TrimSpace(entry.ColumnID)
		sid := strings.TrimSpace(entry.StudentID)
		col, colOK := colByID[cid]
		if !colOK {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "column_id does not belong to this classroom"})
			return
		}
		if _, enrolled := taCtx.EnrolledMap[sid]; !enrolled {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "student_id is not enrolled in this classroom"})
			return
		}
		if entry.RawScore != nil {
			if math.IsNaN(*entry.RawScore) || math.IsInf(*entry.RawScore, 0) || *entry.RawScore < 0 || *entry.RawScore > col.MaxScore+1e-9 {
				c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "raw_score must be between 0 and column max_score"})
				return
			}
		}
		targetStudentIDs = append(targetStudentIDs, sid)
	}
	targetStudentIDs = dedupStrings(targetStudentIDs)
	sort.Strings(targetStudentIDs)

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

	if (req.Strict && len(lockedIDs) > 0) || (len(targetStudentIDs) > 0 && len(unlockedStudentIDs) == 0) {
		c.JSON(http.StatusLocked, gin.H{
			"error":              "report card is finalized; gradebook scores are locked",
			"saved_count":        0,
			"locked_count":       len(lockedIDs),
			"locked_student_ids": lockedIDs,
		})
		return
	}

	var gradedBy *string
	if isValidUUID(actor.UserID) {
		uid := actor.UserID
		gradedBy = &uid
	}

	errStrictLocked := errors.New("strict_gradebook_locked")
	now := time.Now().UTC()
	savedCount := 0
	var finalGrades []models.SubjectFinalGrade

	if err := ctxDB.Transaction(func(tx database.Database) error {
		sidCopy := ta.SchoolID
		txUnlocked := make([]string, 0, len(unlockedStudentIDs))

		for _, entry := range req.Scores {
			cid := strings.TrimSpace(entry.ColumnID)
			stID := strings.TrimSpace(entry.StudentID)
			if lockedSet[stID] {
				continue
			}
			// Re-verify lock inside transaction
			if lockErr := ensureGradeEditable(tx, &sidCopy, stID, taCtx.AY.Year, taCtx.Sem.OrderNo); lockErr != nil {
				lockedSet[stID] = true
				lockedIDs = append(lockedIDs, stID)
				if req.Strict {
					return errStrictLocked
				}
				continue
			}

			col := colByID[cid]
			var rawPtr *float64
			var normPtr *float64
			var gradedAt *time.Time
			if entry.RawScore != nil {
				rv := gradebookRoundHalfUp2DP(*entry.RawScore)
				nv := gradebookNormalizeScore(*entry.RawScore, col.MaxScore)
				rawPtr = &rv
				normPtr = &nv
				t := now
				gradedAt = &t
			}
			isOverride := col.SourceType != models.GradebookSourceManual
			notes := sanitize.PlainText(entry.Notes)

			var existing models.GradebookScore
			if err := tx.Where("school_id = ? AND column_id = ? AND student_id = ?", sidCopy, cid, stID).First(&existing).Error(); err != nil {
				if !errors.Is(err, gorm.ErrRecordNotFound) {
					return err
				}
				rec := models.GradebookScore{
					UUIDPrimaryKey:   models.UUIDPrimaryKey{ID: uuid.NewString()},
					SchoolID:         sidCopy,
					ColumnID:         cid,
					StudentID:        stID,
					RawScore:         rawPtr,
					NormalizedScore:  normPtr,
					IsManualOverride: isOverride,
					Notes:            notes,
					GradedBy:         gradedBy,
					GradedAt:         gradedAt,
				}
				if err := tx.Create(&rec).Error; err != nil {
					return err
				}
			} else {
				res := updateModelWhere(
					tx,
					&models.GradebookScore{},
					"id = ? AND school_id = ?",
					[]interface{}{existing.ID, sidCopy},
					map[string]interface{}{
						"raw_score":          rawPtr,
						"normalized_score":   normPtr,
						"is_manual_override": isOverride,
						"notes":              notes,
						"graded_by":          gradedBy,
						"graded_at":          gradedAt,
						"updated_at":         now,
					},
				)
				if res != nil && res.Error != nil {
					return res.Error
				}
			}
			savedCount++
			txUnlocked = append(txUnlocked, stID)
		}

		txUnlocked = dedupStrings(txUnlocked)
		var recErr error
		finalGrades, _, recErr = recalculateSubjectFinalGradesForTA(tx, taCtx, txUnlocked, gradedBy)
		return recErr
	}); err != nil {
		if errors.Is(err, errStrictLocked) {
			lockedIDs = dedupStrings(lockedIDs)
			sort.Strings(lockedIDs)
			c.JSON(http.StatusLocked, gin.H{
				"error":              "report card is finalized; gradebook scores are locked",
				"saved_count":        0,
				"locked_count":       len(lockedIDs),
				"locked_student_ids": lockedIDs,
			})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to save gradebook scores"})
		return
	}

	lockedIDs = dedupStrings(lockedIDs)
	sort.Strings(lockedIDs)
	c.JSON(http.StatusOK, gin.H{
		"saved_count":        savedCount,
		"locked_count":       len(lockedIDs),
		"locked_student_ids": lockedIDs,
		"final_grades":       finalGrades,
	})
}
