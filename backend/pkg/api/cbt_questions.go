package api

import (
	"encoding/json"
	"errors"
	"math"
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

var cbtNow = time.Now

func cbtRoundHalfUp(val float64, decimals int) float64 {
	if math.IsNaN(val) || math.IsInf(val, 0) {
		return 0
	}
	pow := math.Pow(10, float64(decimals))
	return math.Floor(val*pow+0.5+1e-12) / pow
}

type cbtQuestionOptionStored struct {
	Key           string  `json:"key"`
	TextHTML      string  `json:"text_html"`
	MediaObjectID *string `json:"media_object_id,omitempty"`
	IsCorrect     bool    `json:"is_correct,omitempty"`
}

type cbtTrueFalseAnswerKey struct {
	Value *bool `json:"value"`
}

type cbtShortAnswerKey struct {
	Accepted      []string `json:"accepted"`
	CaseSensitive bool     `json:"case_sensitive"`
}

type cbtEssayAnswerKey struct {
	Rubric       string `json:"rubric,omitempty"`
	SampleAnswer string `json:"sample_answer,omitempty"`
}

type cbtQuestionRepository struct {
	DB database.Database
}

func NewCBTQuestionRepository(db database.Database) *cbtQuestionRepository {
	return &cbtQuestionRepository{DB: db}
}

func isValidCBTQuestionType(qt string) bool {
	switch qt {
	case models.CBTQuestionTypeMCQSingle,
		models.CBTQuestionTypeMCQMulti,
		models.CBTQuestionTypeTrueFalse,
		models.CBTQuestionTypeShortAnswer,
		models.CBTQuestionTypeEssay:
		return true
	default:
		return false
	}
}

func isValidCBTDifficulty(d string) bool {
	switch d {
	case models.CBTDifficultyEasy, models.CBTDifficultyMedium, models.CBTDifficultyHard:
		return true
	default:
		return false
	}
}

// validateAndCanonicalizeCBTQuestionPayload validates question options & answer_key per question_type,
// sanitizes option HTML, and returns canonical nullable JSON strings + option media IDs.
func validateAndCanonicalizeCBTQuestionPayload(
	questionType string,
	rawOptions json.RawMessage,
	rawAnswerKey json.RawMessage,
) (optionsJSON *string, answerKeyJSON *string, optionMediaIDs []string, optionHTMLs []string, errStatus int, errMsg string) {
	switch questionType {
	case models.CBTQuestionTypeMCQSingle, models.CBTQuestionTypeMCQMulti:
		trimmedOpts := strings.TrimSpace(string(rawOptions))
		if trimmedOpts == "" || trimmedOpts == "null" {
			return nil, nil, nil, nil, http.StatusUnprocessableEntity, "options_json is required for MCQ questions"
		}
		var opts []cbtQuestionOptionStored
		if err := json.Unmarshal(rawOptions, &opts); err != nil {
			return nil, nil, nil, nil, http.StatusUnprocessableEntity, "options_json must be a valid JSON array"
		}
		if len(opts) < 2 {
			return nil, nil, nil, nil, http.StatusUnprocessableEntity, "MCQ questions require at least 2 options"
		}

		// Optional fallback answer_key_json ({correct_key} / {correct_keys}) when options omit is_correct
		keySetFromAK := map[string]bool{}
		if trimmedAK := strings.TrimSpace(string(rawAnswerKey)); trimmedAK != "" && trimmedAK != "null" {
			var akObj struct {
				CorrectKey  string   `json:"correct_key"`
				CorrectKeys []string `json:"correct_keys"`
			}
			if err := json.Unmarshal(rawAnswerKey, &akObj); err == nil {
				if k := strings.TrimSpace(akObj.CorrectKey); k != "" {
					keySetFromAK[strings.ToUpper(k)] = true
				}
				for _, k := range akObj.CorrectKeys {
					if tk := strings.TrimSpace(k); tk != "" {
						keySetFromAK[strings.ToUpper(tk)] = true
					}
				}
			}
		}

		seenKeys := map[string]bool{}
		correctKeys := make([]string, 0, len(opts))
		for i := range opts {
			k := strings.TrimSpace(opts[i].Key)
			if k == "" {
				k = string(rune('A' + i))
			}
			upperK := strings.ToUpper(k)
			if seenKeys[upperK] {
				return nil, nil, nil, nil, http.StatusUnprocessableEntity, "duplicate option key in options_json"
			}
			seenKeys[upperK] = true
			opts[i].Key = k

			opts[i].TextHTML = sanitize.HTML(opts[i].TextHTML)
			opts[i].MediaObjectID = normalizeOptionalID(opts[i].MediaObjectID)
			if opts[i].TextHTML == "" && opts[i].MediaObjectID == nil {
				return nil, nil, nil, nil, http.StatusUnprocessableEntity, "each option must have text_html or media_object_id"
			}
			if opts[i].MediaObjectID != nil {
				optionMediaIDs = append(optionMediaIDs, *opts[i].MediaObjectID)
			}
			if opts[i].TextHTML != "" {
				optionHTMLs = append(optionHTMLs, opts[i].TextHTML)
			}
			if !opts[i].IsCorrect && keySetFromAK[upperK] {
				opts[i].IsCorrect = true
			}
			if opts[i].IsCorrect {
				correctKeys = append(correctKeys, k)
			}
		}

		if questionType == models.CBTQuestionTypeMCQSingle && len(correctKeys) != 1 {
			return nil, nil, nil, nil, http.StatusUnprocessableEntity, "mcq_single must have exactly 1 option with is_correct=true"
		}
		if questionType == models.CBTQuestionTypeMCQMulti && len(correctKeys) < 1 {
			return nil, nil, nil, nil, http.StatusUnprocessableEntity, "mcq_multi must have at least 1 option with is_correct=true"
		}

		optBytes, err := json.Marshal(opts)
		if err != nil {
			return nil, nil, nil, nil, http.StatusBadRequest, "failed to encode options_json"
		}
		optStr := string(optBytes)
		var akBytes []byte
		if questionType == models.CBTQuestionTypeMCQSingle {
			akBytes, _ = json.Marshal(map[string]any{"correct_key": correctKeys[0]})
		} else {
			akBytes, _ = json.Marshal(map[string]any{"correct_keys": correctKeys})
		}
		akStr := string(akBytes)
		return &optStr, &akStr, optionMediaIDs, optionHTMLs, 0, ""

	case models.CBTQuestionTypeTrueFalse:
		trimmedAK := strings.TrimSpace(string(rawAnswerKey))
		if trimmedAK == "" || trimmedAK == "null" {
			return nil, nil, nil, nil, http.StatusUnprocessableEntity, "answer_key_json with boolean 'value' is required for true_false"
		}
		var ak cbtTrueFalseAnswerKey
		if err := json.Unmarshal(rawAnswerKey, &ak); err != nil || ak.Value == nil {
			return nil, nil, nil, nil, http.StatusUnprocessableEntity, "true_false answer_key_json must contain boolean 'value'"
		}
		akBytes, _ := json.Marshal(map[string]bool{"value": *ak.Value})
		akStr := string(akBytes)
		return nil, &akStr, nil, nil, 0, ""

	case models.CBTQuestionTypeShortAnswer:
		trimmedAK := strings.TrimSpace(string(rawAnswerKey))
		if trimmedAK == "" || trimmedAK == "null" {
			return nil, nil, nil, nil, http.StatusUnprocessableEntity, "answer_key_json with 'accepted' array is required for short_answer"
		}
		var ak cbtShortAnswerKey
		if err := json.Unmarshal(rawAnswerKey, &ak); err != nil {
			return nil, nil, nil, nil, http.StatusUnprocessableEntity, "short_answer answer_key_json must be a valid JSON object"
		}
		cleaned := make([]string, 0, len(ak.Accepted))
		for _, a := range ak.Accepted {
			if t := strings.TrimSpace(a); t != "" {
				cleaned = append(cleaned, t)
			}
		}
		if len(cleaned) == 0 {
			return nil, nil, nil, nil, http.StatusUnprocessableEntity, "short_answer requires at least 1 non-empty accepted answer"
		}
		ak.Accepted = dedupStrings(cleaned)
		akBytes, _ := json.Marshal(ak)
		akStr := string(akBytes)
		return nil, &akStr, nil, nil, 0, ""

	case models.CBTQuestionTypeEssay:
		trimmedAK := strings.TrimSpace(string(rawAnswerKey))
		if trimmedAK == "" || trimmedAK == "null" {
			return nil, nil, nil, nil, 0, ""
		}
		var ak cbtEssayAnswerKey
		if err := json.Unmarshal(rawAnswerKey, &ak); err != nil {
			return nil, nil, nil, nil, http.StatusUnprocessableEntity, "essay answer_key_json must be a valid JSON object"
		}
		ak.Rubric = sanitize.HTML(ak.Rubric)
		ak.SampleAnswer = sanitize.HTML(ak.SampleAnswer)
		if ak.Rubric == "" && ak.SampleAnswer == "" {
			return nil, nil, nil, nil, 0, ""
		}
		akBytes, _ := json.Marshal(ak)
		akStr := string(akBytes)
		return nil, &akStr, nil, nil, 0, ""

	default:
		return nil, nil, nil, nil, http.StatusUnprocessableEntity, "invalid question_type"
	}
}

func validateBindableCBTMedia(
	db database.Database,
	schoolID string,
	actor ActorContext,
	explicitIDs []string,
	htmlBlobs []string,
	targetQuestionID string,
) ([]string, int, string) {
	candidates := make([]string, 0, len(explicitIDs)+2)
	for _, rawID := range explicitIDs {
		id := strings.TrimSpace(rawID)
		if id == "" {
			continue
		}
		if !isValidUUID(id) {
			return nil, http.StatusBadRequest, "invalid media_object_id"
		}
		candidates = append(candidates, id)
	}
	for _, h := range htmlBlobs {
		if strings.TrimSpace(h) != "" {
			candidates = append(candidates, extractInlineMediaIDs(h)...)
		}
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
		if strings.ToLower(strings.TrimSpace(obj.Scope)) != models.MediaScopeCBTQuestion {
			return nil, http.StatusBadRequest, "media_object_id must have scope cbt_question_media"
		}
		if !canActorBindLMSMedia(obj, actor, "cbt_question", targetQuestionID) {
			return nil, http.StatusForbidden, "forbidden: media object belongs to another user or entity"
		}
	}
	return candidates, 0, ""
}

func canManageCBTQuestion(actor ActorContext, q models.CBTQuestion) bool {
	if auth.IsAdminLike(actor.Role) {
		return true
	}
	return q.AuthorUserID != nil &&
		strings.TrimSpace(actor.UserID) != "" &&
		strings.TrimSpace(*q.AuthorUserID) == strings.TrimSpace(actor.UserID)
}

func isCBTQuestionInActiveAttempt(db database.Database, schoolID, questionID string) (bool, error) {
	var eqs []models.CBTExamQuestion
	if err := db.Model(&models.CBTExamQuestion{}).
		Where("school_id = ? AND question_id = ?", schoolID, questionID).
		Find(&eqs).Error; err != nil {
		return false, err
	}
	if len(eqs) == 0 {
		return false, nil
	}
	examIDs := make([]string, 0, len(eqs))
	for _, eq := range eqs {
		examIDs = append(examIDs, eq.ExamID)
	}
	examIDs = dedupStrings(examIDs)
	var count int64
	if err := db.Model(&models.CBTAttempt{}).
		Where("school_id = ? AND exam_id IN ? AND status = ?", schoolID, examIDs, models.CBTAttemptStatusInProgress).
		Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

func isCBTQuestionInPublishedOrActiveExam(db database.Database, schoolID, questionID string) (bool, error) {
	var eqs []models.CBTExamQuestion
	if err := db.Model(&models.CBTExamQuestion{}).
		Where("school_id = ? AND question_id = ?", schoolID, questionID).
		Find(&eqs).Error; err != nil {
		return false, err
	}
	if len(eqs) == 0 {
		return false, nil
	}
	examIDs := make([]string, 0, len(eqs))
	for _, eq := range eqs {
		examIDs = append(examIDs, eq.ExamID)
	}
	examIDs = dedupStrings(examIDs)
	var exams []models.CBTExam
	if err := db.Model(&models.CBTExam{}).
		Where("school_id = ? AND id IN ?", schoolID, examIDs).
		Find(&exams).Error; err != nil {
		return false, err
	}
	for _, ex := range exams {
		if ex.Status == models.CBTExamStatusPublished || ex.Status == models.CBTExamStatusClosed {
			return true, nil
		}
	}
	return isCBTQuestionInActiveAttempt(db, schoolID, questionID)
}

// ListQuestions handles GET /api/v1/cbt/questions
func (r *cbtQuestionRepository) ListQuestions(c *gin.Context) {
	ctxDB := requestDB(r.DB, c)
	actor, ok := resolveActor(ctxDB, c)
	if !ok {
		return
	}
	offset, limit, ok := parsePagination(c)
	if !ok {
		return
	}

	q := ctxDB.Model(&models.CBTQuestion{})
	if actor.Role != auth.RoleSuperAdmin {
		if actor.SchoolID == nil || strings.TrimSpace(*actor.SchoolID) == "" {
			c.JSON(http.StatusOK, gin.H{
				"data": []models.CBTQuestion{},
				"meta": gin.H{"offset": offset, "limit": limit, "total": int64(0), "count": 0},
			})
			return
		}
		q = q.Where("school_id = ?", strings.TrimSpace(*actor.SchoolID))
	} else if sid := strings.TrimSpace(c.Query("school_id")); sid != "" {
		q = q.Where("school_id = ?", sid)
	}

	if subjectID := strings.TrimSpace(c.Query("subject_id")); subjectID != "" {
		q = q.Where("subject_id = ?", subjectID)
	}
	if loID := strings.TrimSpace(c.Query("learning_objective_id")); loID != "" {
		q = q.Where("learning_objective_id = ?", loID)
	}
	if qType := strings.ToLower(strings.TrimSpace(c.Query("question_type"))); qType != "" {
		q = q.Where("question_type = ?", qType)
	}
	if diff := strings.ToLower(strings.TrimSpace(c.Query("difficulty"))); diff != "" {
		q = q.Where("difficulty = ?", diff)
	}

	var all []models.CBTQuestion
	if err := q.Find(&all).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load questions"})
		return
	}

	searchQuery := strings.ToLower(strings.TrimSpace(c.Query("q")))
	filtered := make([]models.CBTQuestion, 0, len(all))
	for _, item := range all {
		if !auth.IsSchoolOversightRole(actor.Role) {
			isOwn := item.AuthorUserID != nil && strings.TrimSpace(*item.AuthorUserID) == strings.TrimSpace(actor.UserID)
			if !item.IsSharedSchool && !isOwn {
				continue
			}
		}
		if searchQuery != "" {
			plain := strings.ToLower(sanitize.PlainText(item.StemHTML))
			if !strings.Contains(plain, searchQuery) && !strings.Contains(strings.ToLower(item.StemHTML), searchQuery) {
				continue
			}
		}
		filtered = append(filtered, item)
	}

	sort.Slice(filtered, func(i, j int) bool {
		if filtered[i].CreatedAt.Equal(filtered[j].CreatedAt) {
			return filtered[i].ID < filtered[j].ID
		}
		return filtered[i].CreatedAt.After(filtered[j].CreatedAt)
	})

	total := int64(len(filtered))
	start := offset
	if start > len(filtered) {
		start = len(filtered)
	}
	end := start + limit
	if end > len(filtered) {
		end = len(filtered)
	}
	page := filtered[start:end]

	c.JSON(http.StatusOK, gin.H{
		"data": page,
		"meta": gin.H{"offset": offset, "limit": limit, "total": total, "count": len(page)},
	})
}

type createCBTQuestionRequest struct {
	SchoolID            *string         `json:"school_id"`
	SubjectID           string          `json:"subject_id" binding:"required"`
	LearningObjectiveID *string         `json:"learning_objective_id"`
	QuestionType        string          `json:"question_type" binding:"required"`
	StemHTML            string          `json:"stem_html" binding:"required"`
	MediaObjectID       *string         `json:"media_object_id"`
	OptionsJSON         json.RawMessage `json:"options_json"`
	AnswerKeyJSON       json.RawMessage `json:"answer_key_json"`
	ExplanationHTML     string          `json:"explanation_html"`
	Difficulty          string          `json:"difficulty"`
	DefaultPoints       *float64        `json:"default_points"`
	IsSharedSchool      *bool           `json:"is_shared_school"`
}

// CreateQuestion handles POST /api/v1/cbt/questions
func (r *cbtQuestionRepository) CreateQuestion(c *gin.Context) {
	ctxDB := requestDB(r.DB, c)
	actor, ok := resolveActor(ctxDB, c)
	if !ok {
		return
	}

	var req createCBTQuestionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	schoolID, _, ok := resolveWriteSchoolID(c, req.SchoolID)
	if !ok {
		return
	}

	subjectID := strings.TrimSpace(req.SubjectID)
	if !isValidUUID(subjectID) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid subject_id"})
		return
	}
	var subj models.Book
	if err := ctxDB.Where("id = ? AND school_id = ?", subjectID, *schoolID).First(&subj).Error(); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "subject_id not found in school"})
		return
	}

	loID := normalizeOptionalID(req.LearningObjectiveID)
	if loID != nil {
		if !isValidUUID(*loID) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid learning_objective_id"})
			return
		}
		var lo models.Book
		if err := ctxDB.Where("id = ? AND school_id = ?", *loID, *schoolID).First(&lo).Error(); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "learning_objective_id not found in school"})
			return
		}
	}

	qType := strings.ToLower(strings.TrimSpace(req.QuestionType))
	if !isValidCBTQuestionType(qType) {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "invalid question_type (allowed: mcq_single, mcq_multi, true_false, short_answer, essay)"})
		return
	}

	stemHTML := sanitize.HTML(req.StemHTML)
	if stemHTML == "" {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "stem_html is required"})
		return
	}
	explanationHTML := sanitize.HTML(req.ExplanationHTML)

	difficulty := strings.ToLower(strings.TrimSpace(req.Difficulty))
	if difficulty == "" {
		difficulty = models.CBTDifficultyMedium
	}
	if !isValidCBTDifficulty(difficulty) {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "invalid difficulty (allowed: easy, medium, hard)"})
		return
	}

	defaultPoints := 1.0
	if req.DefaultPoints != nil {
		if *req.DefaultPoints <= 0 || *req.DefaultPoints > 1000 {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "default_points must be > 0 and <= 1000"})
			return
		}
		defaultPoints = cbtRoundHalfUp(*req.DefaultPoints, 2)
	}

	optsJSON, akJSON, optMediaIDs, optHTMLs, valStatus, valErr := validateAndCanonicalizeCBTQuestionPayload(qType, req.OptionsJSON, req.AnswerKeyJSON)
	if valStatus != 0 {
		c.JSON(valStatus, gin.H{"error": valErr})
		return
	}

	mediaID := normalizeOptionalID(req.MediaObjectID)
	explicitMedia := make([]string, 0, len(optMediaIDs)+1)
	if mediaID != nil {
		explicitMedia = append(explicitMedia, *mediaID)
	}
	explicitMedia = append(explicitMedia, optMediaIDs...)
	htmlBlobs := append([]string{stemHTML, explanationHTML}, optHTMLs...)
	bindMediaIDs, mStatus, mErr := validateBindableCBTMedia(ctxDB, *schoolID, actor, explicitMedia, htmlBlobs, "")
	if mStatus != 0 {
		c.JSON(mStatus, gin.H{"error": mErr})
		return
	}

	isShared := false
	if req.IsSharedSchool != nil {
		isShared = *req.IsSharedSchool
	}
	var authorID *string
	if isValidUUID(actor.UserID) {
		uid := actor.UserID
		authorID = &uid
	}

	question := models.CBTQuestion{
		UUIDPrimaryKey:      models.UUIDPrimaryKey{ID: uuid.NewString()},
		SchoolID:            strings.TrimSpace(*schoolID),
		SubjectID:           subjectID,
		LearningObjectiveID: loID,
		AuthorUserID:        authorID,
		QuestionType:        qType,
		StemHTML:            stemHTML,
		MediaObjectID:       mediaID,
		OptionsJSON:         optsJSON,
		AnswerKeyJSON:       akJSON,
		ExplanationHTML:     explanationHTML,
		Difficulty:          difficulty,
		DefaultPoints:       defaultPoints,
		IsSharedSchool:      isShared,
	}

	if err := ctxDB.Transaction(func(tx database.Database) error {
		if err := tx.Create(&question).Error; err != nil {
			return err
		}
		for _, mid := range bindMediaIDs {
			if err := rebindMediaOwner(tx, question.SchoolID, mid, models.MediaScopeCBTQuestion, "cbt_question", question.ID); err != nil {
				return err
			}
		}
		return writeAuditLogChecked(tx, c, models.AuditLog{
			SchoolID:   schoolID,
			Action:     "cbt_question_created",
			EntityType: "cbt_question",
			EntityID:   question.ID,
			AfterJSON: auditJSON(map[string]any{
				"id":            question.ID,
				"subject_id":    question.SubjectID,
				"question_type": question.QuestionType,
				"difficulty":    question.Difficulty,
			}),
		})
	}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create question"})
		return
	}

	c.JSON(http.StatusCreated, gin.H{"data": question})
}

type updateCBTQuestionRequest struct {
	LearningObjectiveID *string         `json:"learning_objective_id"`
	QuestionType        *string         `json:"question_type"`
	StemHTML            *string         `json:"stem_html"`
	MediaObjectID       *string         `json:"media_object_id"`
	OptionsJSON         json.RawMessage `json:"options_json"`
	AnswerKeyJSON       json.RawMessage `json:"answer_key_json"`
	ExplanationHTML     *string         `json:"explanation_html"`
	Difficulty          *string         `json:"difficulty"`
	DefaultPoints       *float64        `json:"default_points"`
	IsSharedSchool      *bool           `json:"is_shared_school"`
}

// UpdateQuestion handles PUT /api/v1/cbt/questions/:id
func (r *cbtQuestionRepository) UpdateQuestion(c *gin.Context) {
	ctxDB := requestDB(r.DB, c)
	actor, ok := resolveActor(ctxDB, c)
	if !ok {
		return
	}

	id := strings.TrimSpace(c.Param("id"))
	if !isValidUUID(id) {
		c.JSON(http.StatusNotFound, gin.H{"error": "question not found"})
		return
	}

	var existing models.CBTQuestion
	q := ctxDB.Where("id = ?", id)
	if actor.Role != auth.RoleSuperAdmin {
		if actor.SchoolID == nil || strings.TrimSpace(*actor.SchoolID) == "" {
			c.JSON(http.StatusNotFound, gin.H{"error": "question not found"})
			return
		}
		q = q.Where("school_id = ?", strings.TrimSpace(*actor.SchoolID))
	}
	if err := q.First(&existing).Error(); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "question not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load question"})
		return
	}

	if !canManageCBTQuestion(actor, existing) {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: only question author or admin may edit this question"})
		return
	}

	inActive, err := isCBTQuestionInActiveAttempt(ctxDB, existing.SchoolID, existing.ID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to verify active attempts"})
		return
	}
	if inActive {
		c.JSON(http.StatusConflict, gin.H{"error": "soal sedang digunakan pada ujian yang berlangsung"})
		return
	}

	var req updateCBTQuestionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	qType := existing.QuestionType
	if req.QuestionType != nil && strings.TrimSpace(*req.QuestionType) != "" {
		qType = strings.ToLower(strings.TrimSpace(*req.QuestionType))
		if !isValidCBTQuestionType(qType) {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "invalid question_type"})
			return
		}
	}

	stemHTML := existing.StemHTML
	if req.StemHTML != nil {
		stemHTML = sanitize.HTML(*req.StemHTML)
		if stemHTML == "" {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "stem_html cannot be empty"})
			return
		}
	}

	explanationHTML := existing.ExplanationHTML
	if req.ExplanationHTML != nil {
		explanationHTML = sanitize.HTML(*req.ExplanationHTML)
	}

	difficulty := existing.Difficulty
	if req.Difficulty != nil && strings.TrimSpace(*req.Difficulty) != "" {
		difficulty = strings.ToLower(strings.TrimSpace(*req.Difficulty))
		if !isValidCBTDifficulty(difficulty) {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "invalid difficulty"})
			return
		}
	}

	defaultPoints := existing.DefaultPoints
	if req.DefaultPoints != nil {
		if *req.DefaultPoints <= 0 || *req.DefaultPoints > 1000 {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "default_points must be > 0 and <= 1000"})
			return
		}
		defaultPoints = cbtRoundHalfUp(*req.DefaultPoints, 2)
	}

	loID := existing.LearningObjectiveID
	if req.LearningObjectiveID != nil {
		loID = normalizeOptionalID(req.LearningObjectiveID)
		if loID != nil {
			if !isValidUUID(*loID) {
				c.JSON(http.StatusBadRequest, gin.H{"error": "invalid learning_objective_id"})
				return
			}
			var lo models.Book
			if err := ctxDB.Where("id = ? AND school_id = ?", *loID, existing.SchoolID).First(&lo).Error(); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "learning_objective_id not found in school"})
				return
			}
		}
	}

	rawOpts := req.OptionsJSON
	if len(rawOpts) == 0 && existing.OptionsJSON != nil {
		rawOpts = json.RawMessage(*existing.OptionsJSON)
	}
	rawAK := req.AnswerKeyJSON
	if len(rawAK) == 0 && existing.AnswerKeyJSON != nil {
		rawAK = json.RawMessage(*existing.AnswerKeyJSON)
	}

	optsJSON, akJSON, optMediaIDs, optHTMLs, valStatus, valErr := validateAndCanonicalizeCBTQuestionPayload(qType, rawOpts, rawAK)
	if valStatus != 0 {
		c.JSON(valStatus, gin.H{"error": valErr})
		return
	}

	mediaID := existing.MediaObjectID
	if req.MediaObjectID != nil {
		mediaID = normalizeOptionalID(req.MediaObjectID)
	}
	explicitMedia := make([]string, 0, len(optMediaIDs)+1)
	if mediaID != nil {
		explicitMedia = append(explicitMedia, *mediaID)
	}
	explicitMedia = append(explicitMedia, optMediaIDs...)
	htmlBlobs := append([]string{stemHTML, explanationHTML}, optHTMLs...)
	bindMediaIDs, mStatus, mErr := validateBindableCBTMedia(ctxDB, existing.SchoolID, actor, explicitMedia, htmlBlobs, existing.ID)
	if mStatus != 0 {
		c.JSON(mStatus, gin.H{"error": mErr})
		return
	}

	isShared := existing.IsSharedSchool
	if req.IsSharedSchool != nil {
		isShared = *req.IsSharedSchool
	}

	now := cbtNow().UTC()
	updates := map[string]interface{}{
		"learning_objective_id": loID,
		"question_type":         qType,
		"stem_html":             stemHTML,
		"media_object_id":       mediaID,
		"options_json":          optsJSON,
		"answer_key_json":       akJSON,
		"explanation_html":      explanationHTML,
		"difficulty":            difficulty,
		"default_points":        defaultPoints,
		"is_shared_school":      isShared,
		"updated_at":            now,
	}

	if err := ctxDB.Transaction(func(tx database.Database) error {
		if res := updateModelWhere(tx, &models.CBTQuestion{}, "id = ? AND school_id = ?", []interface{}{existing.ID, existing.SchoolID}, updates); res != nil && res.Error != nil {
			return res.Error
		}
		for _, mid := range bindMediaIDs {
			if err := rebindMediaOwner(tx, existing.SchoolID, mid, models.MediaScopeCBTQuestion, "cbt_question", existing.ID); err != nil {
				return err
			}
		}
		sid := existing.SchoolID
		return writeAuditLogChecked(tx, c, models.AuditLog{
			SchoolID:   &sid,
			Action:     "cbt_question_updated",
			EntityType: "cbt_question",
			EntityID:   existing.ID,
			AfterJSON: auditJSON(map[string]any{
				"id":            existing.ID,
				"question_type": qType,
				"difficulty":    difficulty,
			}),
		})
	}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update question"})
		return
	}

	existing.LearningObjectiveID = loID
	existing.QuestionType = qType
	existing.StemHTML = stemHTML
	existing.MediaObjectID = mediaID
	existing.OptionsJSON = optsJSON
	existing.AnswerKeyJSON = akJSON
	existing.ExplanationHTML = explanationHTML
	existing.Difficulty = difficulty
	existing.DefaultPoints = defaultPoints
	existing.IsSharedSchool = isShared
	existing.UpdatedAt = now

	c.JSON(http.StatusOK, gin.H{"data": existing})
}

// DeleteQuestion handles DELETE /api/v1/cbt/questions/:id
func (r *cbtQuestionRepository) DeleteQuestion(c *gin.Context) {
	ctxDB := requestDB(r.DB, c)
	actor, ok := resolveActor(ctxDB, c)
	if !ok {
		return
	}

	id := strings.TrimSpace(c.Param("id"))
	if !isValidUUID(id) {
		c.JSON(http.StatusNotFound, gin.H{"error": "question not found"})
		return
	}

	var existing models.CBTQuestion
	q := ctxDB.Where("id = ?", id)
	if actor.Role != auth.RoleSuperAdmin {
		if actor.SchoolID == nil || strings.TrimSpace(*actor.SchoolID) == "" {
			c.JSON(http.StatusNotFound, gin.H{"error": "question not found"})
			return
		}
		q = q.Where("school_id = ?", strings.TrimSpace(*actor.SchoolID))
	}
	if err := q.First(&existing).Error(); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "question not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load question"})
		return
	}

	if !canManageCBTQuestion(actor, existing) {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: only question author or admin may delete this question"})
		return
	}

	inPublished, err := isCBTQuestionInPublishedOrActiveExam(ctxDB, existing.SchoolID, existing.ID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to check exam references"})
		return
	}
	if inPublished {
		c.JSON(http.StatusConflict, gin.H{"error": "soal tidak dapat dihapus karena sedang digunakan pada ujian terpublikasi/aktif"})
		return
	}

	if err := ctxDB.Transaction(func(tx database.Database) error {
		if err := tx.Where("id = ? AND school_id = ?", existing.ID, existing.SchoolID).Delete(&models.CBTQuestion{}).Error; err != nil {
			return err
		}
		sid := existing.SchoolID
		return writeAuditLogChecked(tx, c, models.AuditLog{
			SchoolID:   &sid,
			Action:     "cbt_question_deleted",
			EntityType: "cbt_question",
			EntityID:   existing.ID,
			BeforeJSON: auditJSON(map[string]any{
				"id":            existing.ID,
				"question_type": existing.QuestionType,
			}),
		})
	}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete question"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "question deleted"})
}
