package api

import (
	"crypto/rand"
	"encoding/binary"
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

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"golang.org/x/text/unicode/norm"
	"gorm.io/gorm"
)

type cbtAttemptRepository struct {
	DB database.Database
}

func NewCBTAttemptRepository(db database.Database) *cbtAttemptRepository {
	return &cbtAttemptRepository{DB: db}
}

// --- Compile-Time Answer-Key-Stripped Student DTOs (F3-SEC-02) ---
// These structs physically DO NOT HAVE is_correct, answer_key_json, accepted_answers,
// rubric, or explanation_html fields.

type StudentCBTOptionDTO struct {
	Key           string  `json:"key"`
	TextHTML      string  `json:"text_html"`
	MediaObjectID *string `json:"media_object_id,omitempty"`
}

type StudentCBTQuestionDTO struct {
	ExamQuestionID string                `json:"exam_question_id"`
	QuestionID     string                `json:"question_id"`
	Order          int                   `json:"order"`
	QuestionType   string                `json:"question_type"`
	StemHTML       string                `json:"stem_html"`
	MediaObjectID  *string               `json:"media_object_id,omitempty"`
	Points         float64               `json:"points"`
	Options        []StudentCBTOptionDTO `json:"options,omitempty"`
}

type StudentCBTSavedAnswerDTO struct {
	ExamQuestionID string          `json:"exam_question_id"`
	Answer         json.RawMessage `json:"answer,omitempty"`
	ClientSeq      int64           `json:"client_seq"`
	IsFlagged      bool            `json:"is_flagged"`
}

type StudentCBTAttemptDTO struct {
	ID           string                     `json:"id"`
	ExamID       string                     `json:"exam_id"`
	ExamTitle    string                     `json:"exam_title"`
	AttemptNo    int                        `json:"attempt_no"`
	Status       string                     `json:"status"`
	StartedAt    time.Time                  `json:"started_at"`
	ExpiresAt    time.Time                  `json:"expires_at"`
	GraceSeconds int                        `json:"grace_seconds"`
	SubmittedAt  *time.Time                 `json:"submitted_at,omitempty"`
	Questions    []StudentCBTQuestionDTO    `json:"questions"`
	SavedAnswers []StudentCBTSavedAnswerDTO `json:"saved_answers"`
	ServerNow    time.Time                  `json:"server_now"`
}

type cbtFrozenQuestionOrderItem struct {
	ExamQuestionID string   `json:"exam_question_id"`
	OptionKeys     []string `json:"option_keys,omitempty"`
}

// deterministicPRNG implements SplitMix64 for reproducible Fisher-Yates shuffling from a 63-bit seed.
type deterministicPRNG struct {
	state uint64
}

func newDeterministicPRNG(seed int64) *deterministicPRNG {
	s := uint64(seed)
	if s == 0 {
		s = 1
	}
	return &deterministicPRNG{state: s}
}

func (p *deterministicPRNG) nextUint64() uint64 {
	p.state += 0x9e3779b97f4a7c15
	z := p.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (p *deterministicPRNG) intn(n int) int {
	if n <= 1 {
		return 0
	}
	return int(p.nextUint64() % uint64(n))
}

func generateCSPRNGSeed() (int64, error) {
	var buf [8]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return 0, err
	}
	v := int64(binary.BigEndian.Uint64(buf[:]) & 0x7fffffffffffffff)
	if v == 0 {
		v = 1
	}
	return v, nil
}

func buildFrozenQuestionOrder(
	exam *models.CBTExam,
	eqs []models.CBTExamQuestion,
	qMap map[string]models.CBTQuestion,
	seed int64,
) ([]cbtFrozenQuestionOrderItem, string) {
	ordered := make([]models.CBTExamQuestion, len(eqs))
	copy(ordered, eqs)
	sort.Slice(ordered, func(i, j int) bool {
		if ordered[i].SortOrder == ordered[j].SortOrder {
			return ordered[i].ID < ordered[j].ID
		}
		return ordered[i].SortOrder < ordered[j].SortOrder
	})

	rng := newDeterministicPRNG(seed)
	if exam.ShuffleQuestions && len(ordered) > 1 {
		for i := len(ordered) - 1; i > 0; i-- {
			j := rng.intn(i + 1)
			ordered[i], ordered[j] = ordered[j], ordered[i]
		}
	}

	frozen := make([]cbtFrozenQuestionOrderItem, 0, len(ordered))
	for _, eq := range ordered {
		item := cbtFrozenQuestionOrderItem{ExamQuestionID: eq.ID}
		if q, ok := qMap[eq.QuestionID]; ok && q.OptionsJSON != nil && strings.TrimSpace(*q.OptionsJSON) != "" {
			var opts []cbtQuestionOptionStored
			if err := json.Unmarshal([]byte(*q.OptionsJSON), &opts); err == nil && len(opts) > 0 {
				keys := make([]string, 0, len(opts))
				for _, o := range opts {
					keys = append(keys, o.Key)
				}
				if exam.ShuffleOptions && len(keys) > 1 {
					for i := len(keys) - 1; i > 0; i-- {
						j := rng.intn(i + 1)
						keys[i], keys[j] = keys[j], keys[i]
					}
				}
				item.OptionKeys = keys
			}
		}
		frozen = append(frozen, item)
	}
	b, _ := json.Marshal(frozen)
	return frozen, string(b)
}

func buildStudentCBTAttemptDTO(
	db database.Database,
	exam *models.CBTExam,
	attempt *models.CBTAttempt,
	now time.Time,
) StudentCBTAttemptDTO {
	var eqs []models.CBTExamQuestion
	_ = db.Model(&models.CBTExamQuestion{}).
		Where("school_id = ? AND exam_id = ?", exam.SchoolID, exam.ID).
		Find(&eqs).Error
	eqMap := make(map[string]models.CBTExamQuestion, len(eqs))
	qIDs := make([]string, 0, len(eqs))
	for _, eq := range eqs {
		eqMap[eq.ID] = eq
		qIDs = append(qIDs, eq.QuestionID)
	}

	qMap := map[string]models.CBTQuestion{}
	if len(qIDs) > 0 {
		var qs []models.CBTQuestion
		_ = db.Model(&models.CBTQuestion{}).
			Where("school_id = ? AND id IN ?", exam.SchoolID, dedupStrings(qIDs)).
			Find(&qs).Error
		for _, q := range qs {
			qMap[q.ID] = q
		}
	}

	var frozen []cbtFrozenQuestionOrderItem
	if attempt.QuestionOrderJSON != nil && strings.TrimSpace(*attempt.QuestionOrderJSON) != "" {
		_ = json.Unmarshal([]byte(*attempt.QuestionOrderJSON), &frozen)
	}
	if len(frozen) == 0 {
		frozen, _ = buildFrozenQuestionOrder(exam, eqs, qMap, attempt.Seed)
	}

	questions := make([]StudentCBTQuestionDTO, 0, len(frozen))
	for idx, f := range frozen {
		eq, ok := eqMap[f.ExamQuestionID]
		if !ok {
			continue
		}
		q, ok := qMap[eq.QuestionID]
		if !ok {
			continue
		}
		var studentOpts []StudentCBTOptionDTO
		if q.OptionsJSON != nil && strings.TrimSpace(*q.OptionsJSON) != "" {
			var storedOpts []cbtQuestionOptionStored
			if err := json.Unmarshal([]byte(*q.OptionsJSON), &storedOpts); err == nil && len(storedOpts) > 0 {
				optByKey := make(map[string]cbtQuestionOptionStored, len(storedOpts))
				for _, o := range storedOpts {
					optByKey[o.Key] = o
				}
				keysOrder := f.OptionKeys
				if len(keysOrder) == 0 {
					for _, o := range storedOpts {
						keysOrder = append(keysOrder, o.Key)
					}
				}
				studentOpts = make([]StudentCBTOptionDTO, 0, len(keysOrder))
				for _, k := range keysOrder {
					if o, exists := optByKey[k]; exists {
						studentOpts = append(studentOpts, StudentCBTOptionDTO{
							Key:           o.Key,
							TextHTML:      o.TextHTML,
							MediaObjectID: o.MediaObjectID,
						})
					}
				}
			}
		}

		questions = append(questions, StudentCBTQuestionDTO{
			ExamQuestionID: eq.ID,
			QuestionID:     q.ID,
			Order:          idx + 1,
			QuestionType:   q.QuestionType,
			StemHTML:       q.StemHTML,
			MediaObjectID:  q.MediaObjectID,
			Points:         eq.Points,
			Options:        studentOpts,
		})
	}

	var saved []models.CBTAttemptAnswer
	_ = db.Model(&models.CBTAttemptAnswer{}).
		Where("school_id = ? AND attempt_id = ?", attempt.SchoolID, attempt.ID).
		Find(&saved).Error
	savedDTOs := make([]StudentCBTSavedAnswerDTO, 0, len(saved))
	for _, s := range saved {
		var raw json.RawMessage
		if s.AnswerJSON != nil && strings.TrimSpace(*s.AnswerJSON) != "" {
			raw = json.RawMessage(*s.AnswerJSON)
		}
		savedDTOs = append(savedDTOs, StudentCBTSavedAnswerDTO{
			ExamQuestionID: s.ExamQuestionID,
			Answer:         raw,
			ClientSeq:      s.ClientSeq,
			IsFlagged:      s.IsFlagged,
		})
	}

	return StudentCBTAttemptDTO{
		ID:           attempt.ID,
		ExamID:       attempt.ExamID,
		ExamTitle:    exam.Title,
		AttemptNo:    attempt.AttemptNo,
		Status:       attempt.Status,
		StartedAt:    attempt.StartedAt,
		ExpiresAt:    attempt.ExpiresAt,
		GraceSeconds: exam.GraceSeconds,
		SubmittedAt:  attempt.SubmittedAt,
		Questions:    questions,
		SavedAnswers: savedDTOs,
		ServerNow:    now,
	}
}

// normalizeShortAnswer applies Unicode NFC, trim, internal whitespace collapse, and optional case-folding.
func normalizeShortAnswer(raw string, caseSensitive bool) string {
	s := norm.NFC.String(raw)
	fields := strings.Fields(strings.TrimSpace(s))
	joined := strings.Join(fields, " ")
	if !caseSensitive {
		joined = strings.ToLower(joined)
	}
	return joined
}

// gradeObjectiveQuestion deterministically evaluates a student's answer for an objective question.
// Returns (isCorrect, pointsAwarded, isObjective).
func gradeObjectiveQuestion(q models.CBTQuestion, eq models.CBTExamQuestion, answerJSON *string) (bool, float64, bool) {
	if q.QuestionType == models.CBTQuestionTypeEssay {
		return false, 0, false
	}

	rawAns := ""
	if answerJSON != nil {
		rawAns = strings.TrimSpace(*answerJSON)
	}
	if rawAns == "" || rawAns == "null" {
		return false, 0, true
	}

	switch q.QuestionType {
	case models.CBTQuestionTypeMCQSingle:
		var ans struct {
			SelectedKey  string   `json:"selected_key"`
			Key          string   `json:"key"`
			SelectedKeys []string `json:"selected_keys"`
		}
		if err := json.Unmarshal([]byte(rawAns), &ans); err != nil {
			return false, 0, true
		}
		chosen := strings.TrimSpace(ans.SelectedKey)
		if chosen == "" {
			chosen = strings.TrimSpace(ans.Key)
		}
		if chosen == "" && len(ans.SelectedKeys) == 1 {
			chosen = strings.TrimSpace(ans.SelectedKeys[0])
		}
		if chosen == "" {
			return false, 0, true
		}
		correctKey := ""
		if q.AnswerKeyJSON != nil && strings.TrimSpace(*q.AnswerKeyJSON) != "" {
			var ak struct {
				CorrectKey string `json:"correct_key"`
			}
			_ = json.Unmarshal([]byte(*q.AnswerKeyJSON), &ak)
			correctKey = strings.TrimSpace(ak.CorrectKey)
		}
		if correctKey == "" && q.OptionsJSON != nil {
			var opts []cbtQuestionOptionStored
			_ = json.Unmarshal([]byte(*q.OptionsJSON), &opts)
			for _, o := range opts {
				if o.IsCorrect {
					correctKey = strings.TrimSpace(o.Key)
					break
				}
			}
		}
		if correctKey != "" && strings.EqualFold(chosen, correctKey) {
			return true, eq.Points, true
		}
		return false, 0, true

	case models.CBTQuestionTypeMCQMulti:
		var ans struct {
			SelectedKeys []string `json:"selected_keys"`
		}
		if err := json.Unmarshal([]byte(rawAns), &ans); err != nil {
			return false, 0, true
		}
		chosenSet := map[string]bool{}
		for _, k := range ans.SelectedKeys {
			if tk := strings.ToUpper(strings.TrimSpace(k)); tk != "" {
				chosenSet[tk] = true
			}
		}
		correctSet := map[string]bool{}
		if q.AnswerKeyJSON != nil && strings.TrimSpace(*q.AnswerKeyJSON) != "" {
			var ak struct {
				CorrectKeys []string `json:"correct_keys"`
			}
			_ = json.Unmarshal([]byte(*q.AnswerKeyJSON), &ak)
			for _, k := range ak.CorrectKeys {
				if tk := strings.ToUpper(strings.TrimSpace(k)); tk != "" {
					correctSet[tk] = true
				}
			}
		}
		if len(correctSet) == 0 && q.OptionsJSON != nil {
			var opts []cbtQuestionOptionStored
			_ = json.Unmarshal([]byte(*q.OptionsJSON), &opts)
			for _, o := range opts {
				if o.IsCorrect {
					correctSet[strings.ToUpper(strings.TrimSpace(o.Key))] = true
				}
			}
		}
		if len(correctSet) == 0 || len(chosenSet) != len(correctSet) {
			return false, 0, true
		}
		for k := range correctSet {
			if !chosenSet[k] {
				return false, 0, true
			}
		}
		return true, eq.Points, true

	case models.CBTQuestionTypeTrueFalse:
		var ans struct {
			Value *bool `json:"value"`
		}
		if err := json.Unmarshal([]byte(rawAns), &ans); err != nil || ans.Value == nil {
			return false, 0, true
		}
		if q.AnswerKeyJSON == nil {
			return false, 0, true
		}
		var ak cbtTrueFalseAnswerKey
		if err := json.Unmarshal([]byte(*q.AnswerKeyJSON), &ak); err != nil || ak.Value == nil {
			return false, 0, true
		}
		if *ans.Value == *ak.Value {
			return true, eq.Points, true
		}
		return false, 0, true

	case models.CBTQuestionTypeShortAnswer:
		var ans struct {
			Text string `json:"text"`
		}
		if err := json.Unmarshal([]byte(rawAns), &ans); err != nil {
			return false, 0, true
		}
		if q.AnswerKeyJSON == nil {
			return false, 0, true
		}
		var ak cbtShortAnswerKey
		if err := json.Unmarshal([]byte(*q.AnswerKeyJSON), &ak); err != nil {
			return false, 0, true
		}
		got := normalizeShortAnswer(ans.Text, ak.CaseSensitive)
		if got == "" {
			return false, 0, true
		}
		for _, acc := range ak.Accepted {
			if normalizeShortAnswer(acc, ak.CaseSensitive) == got {
				return true, eq.Points, true
			}
		}
		return false, 0, true

	default:
		return false, 0, true
	}
}

// finalizeCBTAttempt atomically grades objective questions and transitions an in_progress attempt
// to submitted / auto_submitted / graded. Idempotent on already-finalized attempts.
func finalizeCBTAttempt(
	db database.Database,
	exam *models.CBTExam,
	attempt *models.CBTAttempt,
	autoSubmitted bool,
	now time.Time,
) (*models.CBTAttempt, error) {
	if attempt.Status != models.CBTAttemptStatusInProgress {
		return attempt, nil
	}

	var eqs []models.CBTExamQuestion
	if err := db.Model(&models.CBTExamQuestion{}).
		Where("school_id = ? AND exam_id = ?", exam.SchoolID, exam.ID).
		Find(&eqs).Error; err != nil {
		return nil, err
	}
	qIDs := make([]string, 0, len(eqs))
	for _, eq := range eqs {
		qIDs = append(qIDs, eq.QuestionID)
	}
	qMap := map[string]models.CBTQuestion{}
	if len(qIDs) > 0 {
		var qs []models.CBTQuestion
		if err := db.Model(&models.CBTQuestion{}).
			Where("school_id = ? AND id IN ?", exam.SchoolID, dedupStrings(qIDs)).
			Find(&qs).Error; err != nil {
			return nil, err
		}
		for _, q := range qs {
			qMap[q.ID] = q
		}
	}

	var resultAttempt models.CBTAttempt
	err := db.Transaction(func(tx database.Database) error {
		var fresh models.CBTAttempt
		if err := tx.Where("id = ? AND school_id = ?", attempt.ID, attempt.SchoolID).First(&fresh).Error(); err != nil {
			return err
		}
		if fresh.Status != models.CBTAttemptStatusInProgress {
			resultAttempt = fresh
			return nil
		}

		var answers []models.CBTAttemptAnswer
		if err := tx.Model(&models.CBTAttemptAnswer{}).
			Where("school_id = ? AND attempt_id = ?", fresh.SchoolID, fresh.ID).
			Find(&answers).Error; err != nil {
			return err
		}
		ansByEQ := make(map[string]models.CBTAttemptAnswer, len(answers))
		for _, a := range answers {
			ansByEQ[a.ExamQuestionID] = a
		}

		maxScore := 0.0
		autoScore := 0.0
		needsEssay := false

		for _, eq := range eqs {
			maxScore += eq.Points
			q, hasQ := qMap[eq.QuestionID]
			if !hasQ {
				continue
			}
			existingAns, hasAns := ansByEQ[eq.ID]

			if q.QuestionType == models.CBTQuestionTypeEssay {
				needsEssay = true
				// Ensure an answer row exists so essay grading queue lists every essay item for this attempt.
				if !hasAns {
					blankRow := models.CBTAttemptAnswer{
						UUIDPrimaryKey: models.UUIDPrimaryKey{ID: uuid.NewString()},
						SchoolID:       fresh.SchoolID,
						AttemptID:      fresh.ID,
						ExamQuestionID: eq.ID,
						QuestionID:     eq.QuestionID,
						AnswerJSON:     nil,
						ClientSeq:      0,
						IsFlagged:      false,
					}
					if err := tx.Create(&blankRow).Error; err != nil {
						return err
					}
				}
				continue
			}

			var ansPtr *string
			if hasAns {
				ansPtr = existingAns.AnswerJSON
			}
			isCorrect, awarded, _ := gradeObjectiveQuestion(q, eq, ansPtr)
			awarded = cbtRoundHalfUp(awarded, 2)
			autoScore += awarded

			if hasAns {
				if res := updateModelWhere(
					tx,
					&models.CBTAttemptAnswer{},
					"id = ? AND school_id = ?",
					[]interface{}{existingAns.ID, fresh.SchoolID},
					map[string]interface{}{
						"is_correct":     isCorrect,
						"points_awarded": awarded,
						"graded_at":      now,
						"updated_at":     now,
					},
				); res != nil && res.Error != nil {
					return res.Error
				}
			}
		}

		maxScore = cbtRoundHalfUp(maxScore, 2)
		autoScore = cbtRoundHalfUp(autoScore, 2)
		finalScore := 0.0
		if maxScore > 0 {
			finalScore = cbtRoundHalfUp((autoScore/maxScore)*100.0, 2)
			if finalScore > 100 {
				finalScore = 100
			}
			if finalScore < 0 {
				finalScore = 0
			}
		}

		nextStatus := models.CBTAttemptStatusGraded
		if autoSubmitted {
			nextStatus = models.CBTAttemptStatusAutoSubmitted
		} else if needsEssay {
			nextStatus = models.CBTAttemptStatusSubmitted
		}

		res := updateModelWhere(
			tx,
			&models.CBTAttempt{},
			"id = ? AND school_id = ? AND status = ?",
			[]interface{}{fresh.ID, fresh.SchoolID, models.CBTAttemptStatusInProgress},
			map[string]interface{}{
				"status":              nextStatus,
				"submitted_at":        now,
				"auto_score":          autoScore,
				"manual_score":        0.0,
				"max_score":           maxScore,
				"final_score":         finalScore,
				"needs_essay_grading": needsEssay,
				"updated_at":          now,
			},
		)
		if res != nil && res.Error != nil {
			return res.Error
		}
		if res != nil && res.RowsAffected == 0 {
			// Concurrent submit won; reload authoritative state.
			if err := tx.Where("id = ? AND school_id = ?", fresh.ID, fresh.SchoolID).First(&fresh).Error(); err != nil {
				return err
			}
			resultAttempt = fresh
			return nil
		}

		fresh.Status = nextStatus
		subAt := now
		fresh.SubmittedAt = &subAt
		fresh.AutoScore = autoScore
		fresh.ManualScore = 0
		fresh.MaxScore = maxScore
		fsCopy := finalScore
		fresh.FinalScore = &fsCopy
		fresh.NeedsEssayGrading = needsEssay
		fresh.UpdatedAt = now
		resultAttempt = fresh
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &resultAttempt, nil
}

// StartAttempt handles POST /api/v1/cbt/exams/:id/attempts
func (r *cbtAttemptRepository) StartAttempt(c *gin.Context) {
	ctxDB := requestDB(r.DB, c)
	exam, ta, actor, ok := loadCBTExamForActor(ctxDB, c, c.Param("id"), false)
	if !ok {
		return
	}
	if actor.Role != auth.RoleSiswa {
		c.JSON(http.StatusForbidden, gin.H{"error": "only students may start CBT attempts"})
		return
	}
	if exam.Status != models.CBTExamStatusPublished {
		c.JSON(http.StatusForbidden, gin.H{"error": "ujian belum dipublikasikan atau sudah ditutup"})
		return
	}

	// Enforce require_session_token when enabled on exam.
	if exam.RequireSessionToken {
		if !hasValidCBTExamToken(actor, exam.ID) {
			c.JSON(http.StatusForbidden, gin.H{"error": "ujian ini mewajibkan token sesi CBT khusus"})
			return
		}
	}

	studentID, err := resolveActorStudentID(ctxDB, actor)
	if err != nil || studentID == "" {
		c.JSON(http.StatusForbidden, gin.H{"error": "student identity could not be verified"})
		return
	}
	enrolled := loadEnrolledClassStudentSet(ctxDB, exam.SchoolID, ta.ClassID)
	if _, isEnrolled := enrolled[studentID]; !isEnrolled {
		c.JSON(http.StatusForbidden, gin.H{"error": "siswa tidak terdaftar pada kelas ujian ini"})
		return
	}

	now := cbtNow().UTC()
	if now.Before(exam.OpensAt) {
		c.JSON(http.StatusForbidden, gin.H{"error": "ujian belum dibuka", "opens_at": exam.OpensAt, "server_now": now})
		return
	}

	var existing []models.CBTAttempt
	if err := ctxDB.Model(&models.CBTAttempt{}).
		Where("school_id = ? AND exam_id = ? AND student_id = ?", exam.SchoolID, exam.ID, studentID).
		Find(&existing).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load attempts"})
		return
	}
	sort.Slice(existing, func(i, j int) bool { return existing[i].AttemptNo < existing[j].AttemptNo })

	graceDur := time.Duration(exam.GraceSeconds) * time.Second
	maxAttemptNo := 0
	for i := range existing {
		if existing[i].AttemptNo > maxAttemptNo {
			maxAttemptNo = existing[i].AttemptNo
		}
		if existing[i].Status == models.CBTAttemptStatusInProgress {
			if now.After(existing[i].ExpiresAt.Add(graceDur)) {
				if updated, fErr := finalizeCBTAttempt(ctxDB, exam, &existing[i], true, now); fErr == nil && updated != nil {
					existing[i] = *updated
				}
				continue
			}
			// Idempotent resume of active attempt (including after 1-click token rotation!)
			dto := buildStudentCBTAttemptDTO(ctxDB, exam, &existing[i], now)
			c.JSON(http.StatusOK, gin.H{"data": dto})
			return
		}
	}

	if now.After(exam.ClosesAt) {
		c.JSON(http.StatusConflict, gin.H{"error": "waktu ujian telah berakhir", "closes_at": exam.ClosesAt, "server_now": now})
		return
	}
	if len(existing) >= exam.MaxAttempts {
		c.JSON(http.StatusConflict, gin.H{"error": "batas maksimal percobaan ujian telah tercapai"})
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
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "ujian belum memiliki soal"})
		return
	}
	qIDs := make([]string, 0, len(eqs))
	maxScore := 0.0
	for _, eq := range eqs {
		qIDs = append(qIDs, eq.QuestionID)
		maxScore += eq.Points
	}
	var qs []models.CBTQuestion
	_ = ctxDB.Model(&models.CBTQuestion{}).
		Where("school_id = ? AND id IN ?", exam.SchoolID, dedupStrings(qIDs)).
		Find(&qs).Error
	qMap := make(map[string]models.CBTQuestion, len(qs))
	for _, q := range qs {
		qMap[q.ID] = q
	}

	seed, err := generateCSPRNGSeed()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to initialize exam seed"})
		return
	}
	_, orderJSON := buildFrozenQuestionOrder(exam, eqs, qMap, seed)

	expiresAt := now.Add(time.Duration(exam.DurationMinutes) * time.Minute)
	if exam.ClosesAt.Before(expiresAt) {
		expiresAt = exam.ClosesAt.UTC()
	}

	var sessionIDPtr *string
	if isValidUUID(actor.SessionID) {
		sid := actor.SessionID
		sessionIDPtr = &sid
	}

	attempt := models.CBTAttempt{
		UUIDPrimaryKey:    models.UUIDPrimaryKey{ID: uuid.NewString()},
		SchoolID:          exam.SchoolID,
		ExamID:            exam.ID,
		StudentID:         studentID,
		SessionID:         sessionIDPtr,
		AttemptNo:         maxAttemptNo + 1,
		Seed:              seed,
		QuestionOrderJSON: &orderJSON,
		Status:            models.CBTAttemptStatusInProgress,
		StartedAt:         now,
		ExpiresAt:         expiresAt,
		MaxScore:          cbtRoundHalfUp(maxScore, 2),
	}

	if err := ctxDB.Create(&attempt).Error; err != nil {
		if isUniqueConstraintError(err) {
			var raced models.CBTAttempt
			if rErr := ctxDB.Where(
				"school_id = ? AND exam_id = ? AND student_id = ? AND status = ?",
				exam.SchoolID, exam.ID, studentID, models.CBTAttemptStatusInProgress,
			).First(&raced).Error(); rErr == nil && raced.ID != "" {
				dto := buildStudentCBTAttemptDTO(ctxDB, exam, &raced, now)
				c.JSON(http.StatusOK, gin.H{"data": dto})
				return
			}
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to start exam attempt"})
		return
	}

	dto := buildStudentCBTAttemptDTO(ctxDB, exam, &attempt, now)
	c.JSON(http.StatusCreated, gin.H{"data": dto})
}

const maxCBTAnswerBytes = 32768

func hasValidCBTExamToken(actor ActorContext, examID string) bool {
	return strings.EqualFold(strings.TrimSpace(actor.TokenScope), models.SessionTypeCBTExam) &&
		strings.TrimSpace(actor.TargetEntityID) == strings.TrimSpace(examID) &&
		strings.TrimSpace(actor.SessionID) != ""
}

// loadCBTAttemptForActor loads an attempt and its parent exam while enforcing strict tenant,
// student ownership, cbt_exam token binding, or TA staff authorization.
func loadCBTAttemptForActor(
	db database.Database,
	c *gin.Context,
	attemptID string,
	allowParent bool,
	requireStudentOwner bool,
	requireActiveCBTExamToken bool,
) (*models.CBTAttempt, *models.CBTExam, ActorContext, bool) {
	actor, ok := resolveActor(db, c)
	if !ok {
		return nil, nil, ActorContext{}, false
	}
	attemptID = strings.TrimSpace(attemptID)
	if !isValidUUID(attemptID) {
		c.JSON(http.StatusNotFound, gin.H{"error": "attempt not found"})
		return nil, nil, actor, false
	}

	var attempt models.CBTAttempt
	q := db.Where("id = ?", attemptID)
	if actor.Role != auth.RoleSuperAdmin {
		if actor.SchoolID == nil || strings.TrimSpace(*actor.SchoolID) == "" {
			c.JSON(http.StatusNotFound, gin.H{"error": "attempt not found"})
			return nil, nil, actor, false
		}
		q = q.Where("school_id = ?", strings.TrimSpace(*actor.SchoolID))
	}
	if err := q.First(&attempt).Error(); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "attempt not found"})
			return nil, nil, actor, false
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load attempt"})
		return nil, nil, actor, false
	}

	// F3-SEC-01: Strict exam binding for cbt_exam tokens.
	if strings.EqualFold(strings.TrimSpace(actor.TokenScope), models.SessionTypeCBTExam) {
		if strings.TrimSpace(actor.TargetEntityID) == "" || strings.TrimSpace(actor.TargetEntityID) != attempt.ExamID {
			c.JSON(http.StatusForbidden, gin.H{"error": "token sesi CBT hanya berlaku untuk ujian yang ditentukan"})
			return nil, nil, actor, false
		}
	}

	var exam models.CBTExam
	if err := db.Where("id = ? AND school_id = ?", attempt.ExamID, attempt.SchoolID).First(&exam).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "exam not found"})
		return nil, nil, actor, false
	}

	if actor.Role == auth.RoleSiswa {
		ownID, err := resolveActorStudentID(db, actor)
		if err != nil || ownID == "" || ownID != attempt.StudentID {
			c.JSON(http.StatusNotFound, gin.H{"error": "attempt not found"})
			return nil, nil, actor, false
		}
		// F3-AUD-01: Enforce active cbt_exam token on in-progress / mutating endpoints when exam requires session token.
		if requireActiveCBTExamToken && exam.RequireSessionToken {
			if !hasValidCBTExamToken(actor, exam.ID) {
				c.JSON(http.StatusForbidden, gin.H{"error": "ujian ini mewajibkan token sesi CBT khusus"})
				return nil, nil, actor, false
			}
		}
		return &attempt, &exam, actor, true
	}

	if requireStudentOwner {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: student owner required"})
		return nil, nil, actor, false
	}

	if actor.Role == auth.RoleOrangTua {
		if !allowParent {
			c.JSON(http.StatusForbidden, gin.H{"error": "forbidden"})
			return nil, nil, actor, false
		}
		allowed, err := CanAccessStudent(db, actor, attempt.StudentID)
		if err != nil || !allowed {
			c.JSON(http.StatusNotFound, gin.H{"error": "attempt not found"})
			return nil, nil, actor, false
		}
		return &attempt, &exam, actor, true
	}

	allowed, _, err := CanAccessTeachingAssignment(db, actor, exam.TeachingAssignmentID)
	if err != nil || !allowed {
		c.JSON(http.StatusNotFound, gin.H{"error": "attempt not found"})
		return nil, nil, actor, false
	}
	return &attempt, &exam, actor, true
}

// GetAttempt handles GET /api/v1/cbt/attempts/:id
func (r *cbtAttemptRepository) GetAttempt(c *gin.Context) {
	ctxDB := requestDB(r.DB, c)
	attempt, exam, actor, ok := loadCBTAttemptForActor(ctxDB, c, c.Param("id"), false, false, false)
	if !ok {
		return
	}
	// F3-AUD-01: Active in-progress attempts on token-gated exams require a matching cbt_exam session token.
	if attempt.Status == models.CBTAttemptStatusInProgress && exam.RequireSessionToken && actor.Role == auth.RoleSiswa {
		if !hasValidCBTExamToken(actor, exam.ID) {
			c.JSON(http.StatusForbidden, gin.H{"error": "ujian ini mewajibkan token sesi CBT khusus"})
			return
		}
	}

	now := cbtNow().UTC()
	graceDur := time.Duration(exam.GraceSeconds) * time.Second
	if attempt.Status == models.CBTAttemptStatusInProgress && now.After(attempt.ExpiresAt.Add(graceDur)) {
		if updated, err := finalizeCBTAttempt(ctxDB, exam, attempt, true, now); err == nil && updated != nil {
			attempt = updated
		}
	}

	dto := buildStudentCBTAttemptDTO(ctxDB, exam, attempt, now)
	c.JSON(http.StatusOK, gin.H{"data": dto})
}

type cbtAutosaveItem struct {
	ExamQuestionID string          `json:"exam_question_id" binding:"required"`
	Answer         json.RawMessage `json:"answer"`
	ClientSeq      int64           `json:"client_seq"`
	IsFlagged      bool            `json:"is_flagged"`
}

type cbtAutosaveRequest struct {
	Answers []cbtAutosaveItem `json:"answers" binding:"required"`
}

// AutosaveAnswers handles PUT /api/v1/cbt/attempts/:id/answers
// High-concurrency design: NEVER updates cbt_attempts on normal autosave (zero hot-row lock).
// Uses single-statement batched PG ON CONFLICT upsert with client_seq >= monotonicity guard.
func (r *cbtAttemptRepository) AutosaveAnswers(c *gin.Context) {
	ctxDB := requestDB(r.DB, c)
	attempt, exam, _, ok := loadCBTAttemptForActor(ctxDB, c, c.Param("id"), false, true, true)
	if !ok {
		return
	}

	now := cbtNow().UTC()
	graceDur := time.Duration(exam.GraceSeconds) * time.Second
	if attempt.Status == models.CBTAttemptStatusInProgress && now.After(attempt.ExpiresAt.Add(graceDur)) {
		if updated, err := finalizeCBTAttempt(ctxDB, exam, attempt, true, now); err == nil && updated != nil {
			attempt = updated
		}
		c.JSON(http.StatusConflict, gin.H{
			"error":          "attempt_expired",
			"attempt_status": models.CBTAttemptStatusAutoSubmitted,
			"server_now":     now,
		})
		return
	}
	if attempt.Status != models.CBTAttemptStatusInProgress {
		c.JSON(http.StatusConflict, gin.H{
			"error":          "attempt_already_submitted",
			"attempt_status": attempt.Status,
			"server_now":     now,
		})
		return
	}

	var req cbtAutosaveRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if len(req.Answers) == 0 {
		c.JSON(http.StatusOK, gin.H{"saved_count": 0, "server_now": now})
		return
	}
	if len(req.Answers) > 200 {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "too many answers in single batch (max 200)"})
		return
	}

	var eqs []models.CBTExamQuestion
	if err := ctxDB.Model(&models.CBTExamQuestion{}).
		Where("school_id = ? AND exam_id = ?", exam.SchoolID, exam.ID).
		Find(&eqs).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load exam questions"})
		return
	}
	eqMap := make(map[string]models.CBTExamQuestion, len(eqs))
	for _, eq := range eqs {
		eqMap[eq.ID] = eq
	}

	// Deduplicate by exam_question_id keeping highest client_seq to guarantee PG ON CONFLICT safety.
	deduped := make(map[string]cbtAutosaveItem, len(req.Answers))
	for _, item := range req.Answers {
		eqID := strings.TrimSpace(item.ExamQuestionID)
		if _, exists := eqMap[eqID]; !exists {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "exam_question_id does not belong to this exam"})
			return
		}
		if item.ClientSeq < 0 {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "client_seq must be >= 0"})
			return
		}
		trimmedAns := strings.TrimSpace(string(item.Answer))
		if len(trimmedAns) > maxCBTAnswerBytes {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "answer payload exceeds 32768 bytes limit"})
			return
		}
		if trimmedAns != "" && trimmedAns != "null" && !json.Valid([]byte(trimmedAns)) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid answer JSON payload"})
			return
		}
		item.ExamQuestionID = eqID
		if prev, exists := deduped[eqID]; !exists || item.ClientSeq >= prev.ClientSeq {
			deduped[eqID] = item
		}
	}

	rowsToUpsert := make([]models.CBTAttemptAnswer, 0, len(deduped))
	for eqID, item := range deduped {
		eq := eqMap[eqID]
		var ansPtr *string
		trimmedAns := strings.TrimSpace(string(item.Answer))
		if trimmedAns != "" && trimmedAns != "null" {
			s := trimmedAns
			ansPtr = &s
		}
		rowsToUpsert = append(rowsToUpsert, models.CBTAttemptAnswer{
			UUIDPrimaryKey: models.UUIDPrimaryKey{ID: uuid.NewString()},
			SchoolID:       attempt.SchoolID,
			AttemptID:      attempt.ID,
			ExamQuestionID: eq.ID,
			QuestionID:     eq.QuestionID,
			AnswerJSON:     ansPtr,
			ClientSeq:      item.ClientSeq,
			IsFlagged:      item.IsFlagged,
			CreatedAt:      now,
			UpdatedAt:      now,
		})
	}
	sort.Slice(rowsToUpsert, func(i, j int) bool {
		return rowsToUpsert[i].ExamQuestionID < rowsToUpsert[j].ExamQuestionID
	})

	if err := upsertCBTAttemptAnswersMonotonic(ctxDB, rowsToUpsert); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to autosave answers"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"saved_count": len(rowsToUpsert),
		"attempt_id":  attempt.ID,
		"server_now":  now,
	})
}

// upsertCBTAttemptAnswersMonotonic executes a single-statement PostgreSQL batched upsert
// guarded by WHERE EXCLUDED.client_seq >= cbt_attempt_answers.client_seq (zero lock on cbt_attempts).
// Falls back to per-item monotonic upsert for non-GormDatabase mocks.
func upsertCBTAttemptAnswersMonotonic(db database.Database, rows []models.CBTAttemptAnswer) error {
	if len(rows) == 0 {
		return nil
	}

	if gdb, ok := db.(*database.GormDatabase); ok && gdb != nil && gdb.DB != nil {
		var sb strings.Builder
		sb.WriteString(`INSERT INTO "cbt_attempt_answers" ("id","school_id","attempt_id","exam_question_id","question_id","answer_json","client_seq","is_flagged","created_at","updated_at") VALUES `)
		args := make([]interface{}, 0, len(rows)*10)
		for i, row := range rows {
			if i > 0 {
				sb.WriteString(",")
			}
			base := i * 10
			sb.WriteString(fmt.Sprintf("($%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d)",
				base+1, base+2, base+3, base+4, base+5, base+6, base+7, base+8, base+9, base+10))
			var ansVal interface{}
			if row.AnswerJSON != nil {
				ansVal = *row.AnswerJSON
			}
			args = append(args,
				row.ID, row.SchoolID, row.AttemptID, row.ExamQuestionID, row.QuestionID,
				ansVal, row.ClientSeq, row.IsFlagged, row.CreatedAt, row.UpdatedAt,
			)
		}
		sb.WriteString(` ON CONFLICT ("attempt_id","exam_question_id") DO UPDATE SET "answer_json" = EXCLUDED."answer_json", "client_seq" = EXCLUDED."client_seq", "is_flagged" = EXCLUDED."is_flagged", "updated_at" = EXCLUDED."updated_at" WHERE EXCLUDED."client_seq" >= "cbt_attempt_answers"."client_seq"`)
		return gdb.DB.Exec(sb.String(), args...).Error
	}

	// Fallback for non-GormDatabase mock implementations.
	for _, row := range rows {
		var existing models.CBTAttemptAnswer
		err := db.Where("attempt_id = ? AND exam_question_id = ?", row.AttemptID, row.ExamQuestionID).First(&existing).Error()
		if errors.Is(err, gorm.ErrRecordNotFound) {
			if cErr := db.Create(&row).Error; cErr != nil {
				return cErr
			}
			continue
		}
		if err != nil {
			return err
		}
		if row.ClientSeq >= existing.ClientSeq {
			res := updateModelWhere(
				db,
				&models.CBTAttemptAnswer{},
				"id = ? AND school_id = ?",
				[]interface{}{existing.ID, row.SchoolID},
				map[string]interface{}{
					"answer_json": row.AnswerJSON,
					"client_seq":  row.ClientSeq,
					"is_flagged":  row.IsFlagged,
					"updated_at":  row.UpdatedAt,
				},
			)
			if res != nil && res.Error != nil {
				return res.Error
			}
		}
	}
	return nil
}

// SubmitAttempt handles POST /api/v1/cbt/attempts/:id/submit (idempotent).
func (r *cbtAttemptRepository) SubmitAttempt(c *gin.Context) {
	ctxDB := requestDB(r.DB, c)
	attempt, exam, _, ok := loadCBTAttemptForActor(ctxDB, c, c.Param("id"), false, true, true)
	if !ok {
		return
	}

	now := cbtNow().UTC()
	graceDur := time.Duration(exam.GraceSeconds) * time.Second
	autoSubmitted := now.After(attempt.ExpiresAt.Add(graceDur))

	finalized, err := finalizeCBTAttempt(ctxDB, exam, attempt, autoSubmitted, now)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to submit exam attempt"})
		return
	}

	canShowScore := exam.ShowResultMode == models.CBTShowResultAfterSubmit ||
		(exam.ShowResultMode == models.CBTShowResultAfterClose && now.After(exam.ClosesAt))

	resp := gin.H{
		"id":                  finalized.ID,
		"exam_id":             finalized.ExamID,
		"attempt_no":          finalized.AttemptNo,
		"status":              finalized.Status,
		"submitted_at":        finalized.SubmittedAt,
		"needs_essay_grading": finalized.NeedsEssayGrading,
		"show_result_mode":    exam.ShowResultMode,
		"server_now":          now,
	}
	if canShowScore {
		resp["auto_score"] = finalized.AutoScore
		resp["manual_score"] = finalized.ManualScore
		resp["max_score"] = finalized.MaxScore
		resp["final_score"] = finalized.FinalScore
	}

	c.JSON(http.StatusOK, gin.H{"data": resp})
}

type cbtResultItemDTO struct {
	ExamQuestionID  string          `json:"exam_question_id"`
	QuestionID      string          `json:"question_id"`
	Order           int             `json:"order"`
	QuestionType    string          `json:"question_type"`
	StemHTML        string          `json:"stem_html"`
	Points          float64         `json:"points"`
	StudentAnswer   json.RawMessage `json:"student_answer,omitempty"`
	IsCorrect       *bool           `json:"is_correct,omitempty"`
	PointsAwarded   *float64        `json:"points_awarded,omitempty"`
	GraderFeedback  string          `json:"grader_feedback,omitempty"`
	CorrectAnswer   json.RawMessage `json:"correct_answer,omitempty"`
	ExplanationHTML string          `json:"explanation_html,omitempty"`
}

// GetAttemptResult handles GET /api/v1/cbt/attempts/:id/result
// Strictly enforces show_result_mode & show_correct_answers for siswa/orang_tua.
func (r *cbtAttemptRepository) GetAttemptResult(c *gin.Context) {
	ctxDB := requestDB(r.DB, c)
	attempt, exam, actor, ok := loadCBTAttemptForActor(ctxDB, c, c.Param("id"), true, false, false)
	if !ok {
		return
	}

	now := cbtNow().UTC()
	graceDur := time.Duration(exam.GraceSeconds) * time.Second
	if attempt.Status == models.CBTAttemptStatusInProgress && now.After(attempt.ExpiresAt.Add(graceDur)) {
		if updated, err := finalizeCBTAttempt(ctxDB, exam, attempt, true, now); err == nil && updated != nil {
			attempt = updated
		}
	}
	if attempt.Status == models.CBTAttemptStatusInProgress {
		c.JSON(http.StatusConflict, gin.H{"error": "ujian belum dikumpulkan"})
		return
	}

	isLearner := actor.Role == auth.RoleSiswa || actor.Role == auth.RoleOrangTua
	if isLearner {
		if exam.ShowResultMode == models.CBTShowResultNever {
			c.JSON(http.StatusOK, gin.H{
				"data": gin.H{
					"attempt_id":    attempt.ID,
					"exam_id":       exam.ID,
					"status":        attempt.Status,
					"submitted_at":  attempt.SubmittedAt,
					"result_hidden": true,
					"server_now":    now,
				},
			})
			return
		}
		if exam.ShowResultMode == models.CBTShowResultAfterClose && !now.After(exam.ClosesAt) {
			c.JSON(http.StatusOK, gin.H{
				"data": gin.H{
					"attempt_id":    attempt.ID,
					"exam_id":       exam.ID,
					"status":        attempt.Status,
					"submitted_at":  attempt.SubmittedAt,
					"result_hidden": true,
					"available_at":  exam.ClosesAt,
					"server_now":    now,
				},
			})
			return
		}
	}

	revealKeys := !isLearner || exam.ShowCorrectAnswers

	var eqs []models.CBTExamQuestion
	_ = ctxDB.Model(&models.CBTExamQuestion{}).
		Where("school_id = ? AND exam_id = ?", exam.SchoolID, exam.ID).
		Find(&eqs).Error
	eqMap := make(map[string]models.CBTExamQuestion, len(eqs))
	qIDs := make([]string, 0, len(eqs))
	for _, eq := range eqs {
		eqMap[eq.ID] = eq
		qIDs = append(qIDs, eq.QuestionID)
	}

	qMap := map[string]models.CBTQuestion{}
	if len(qIDs) > 0 {
		var qs []models.CBTQuestion
		_ = ctxDB.Model(&models.CBTQuestion{}).
			Where("school_id = ? AND id IN ?", exam.SchoolID, dedupStrings(qIDs)).
			Find(&qs).Error
		for _, q := range qs {
			qMap[q.ID] = q
		}
	}

	var answers []models.CBTAttemptAnswer
	_ = ctxDB.Model(&models.CBTAttemptAnswer{}).
		Where("school_id = ? AND attempt_id = ?", attempt.SchoolID, attempt.ID).
		Find(&answers).Error
	ansByEQ := make(map[string]models.CBTAttemptAnswer, len(answers))
	for _, a := range answers {
		ansByEQ[a.ExamQuestionID] = a
	}

	var frozen []cbtFrozenQuestionOrderItem
	if attempt.QuestionOrderJSON != nil && strings.TrimSpace(*attempt.QuestionOrderJSON) != "" {
		_ = json.Unmarshal([]byte(*attempt.QuestionOrderJSON), &frozen)
	}
	if len(frozen) == 0 {
		frozen, _ = buildFrozenQuestionOrder(exam, eqs, qMap, attempt.Seed)
	}

	items := make([]cbtResultItemDTO, 0, len(frozen))
	for idx, f := range frozen {
		eq, ok := eqMap[f.ExamQuestionID]
		if !ok {
			continue
		}
		q, ok := qMap[eq.QuestionID]
		if !ok {
			continue
		}
		ans := ansByEQ[eq.ID]
		var stuAns json.RawMessage
		if ans.AnswerJSON != nil && strings.TrimSpace(*ans.AnswerJSON) != "" {
			stuAns = json.RawMessage(*ans.AnswerJSON)
		}
		item := cbtResultItemDTO{
			ExamQuestionID: eq.ID,
			QuestionID:     q.ID,
			Order:          idx + 1,
			QuestionType:   q.QuestionType,
			StemHTML:       q.StemHTML,
			Points:         eq.Points,
			StudentAnswer:  stuAns,
			IsCorrect:      ans.IsCorrect,
			PointsAwarded:  ans.PointsAwarded,
			GraderFeedback: ans.GraderFeedback,
		}
		if revealKeys {
			if q.AnswerKeyJSON != nil && strings.TrimSpace(*q.AnswerKeyJSON) != "" {
				item.CorrectAnswer = json.RawMessage(*q.AnswerKeyJSON)
			}
			item.ExplanationHTML = q.ExplanationHTML
		}
		items = append(items, item)
	}

	c.JSON(http.StatusOK, gin.H{
		"data": gin.H{
			"attempt_id":          attempt.ID,
			"exam_id":             exam.ID,
			"exam_title":          exam.Title,
			"attempt_no":          attempt.AttemptNo,
			"status":              attempt.Status,
			"started_at":          attempt.StartedAt,
			"submitted_at":        attempt.SubmittedAt,
			"auto_score":          attempt.AutoScore,
			"manual_score":        attempt.ManualScore,
			"max_score":           attempt.MaxScore,
			"final_score":         attempt.FinalScore,
			"needs_essay_grading": attempt.NeedsEssayGrading,
			"result_hidden":       false,
			"items":               items,
			"server_now":          now,
		},
	})
}
