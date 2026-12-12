package api

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"time"

	"golang-rest-api-template/pkg/auth"
	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/middleware"
	"golang-rest-api-template/pkg/models"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jung-kurt/gofpdf"
	"github.com/skip2/go-qrcode"
	"gorm.io/gorm"
)

const (
	// Unambiguous Base32 alphabet (omits 0, 1, I, O to prevent misreading on printed cards).
	studentTokenAlphabet = "23456789ABCDEFGHJKLMNPQRSTUVWXYZ"
	studentTokenRawLen   = 10
	studentSessionMaxJWT = 4 * time.Hour
)

var studentTokenNow = time.Now

type studentTokenRepository struct {
	DB database.Database
}

func NewStudentTokenRepository(db database.Database) *studentTokenRepository {
	return &studentTokenRepository{DB: db}
}

// NewStudentSessionDBChecker returns a DB fallback revocation checker used by middleware.JWTAuth()
// whenever Redis is not configured or unavailable.
func NewStudentSessionDBChecker(db database.Database) middleware.StudentSessionDBChecker {
	return func(_ context.Context, stID, sessionID string) bool {
		if db == nil {
			return false
		}
		now := studentTokenNow().UTC()
		if strings.TrimSpace(stID) != "" {
			var tok models.StudentSessionToken
			if err := db.Where("id = ?", strings.TrimSpace(stID)).First(&tok).Error(); err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return true
				}
				return false
			}
			if tok.RevokedAt != nil || now.After(tok.ExpiresAt) {
				return true
			}
		}
		if strings.TrimSpace(sessionID) != "" {
			var sess models.StudentAccessSession
			if err := db.Where("id = ?", strings.TrimSpace(sessionID)).First(&sess).Error(); err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return true
				}
				return false
			}
			if sess.Status != models.StudentSessionStatusActive || now.After(sess.ExpiresAt) {
				return true
			}
		}
		return false
	}
}

func studentTokenPepper() []byte {
	if p := strings.TrimSpace(os.Getenv("STUDENT_TOKEN_PEPPER")); p != "" {
		return []byte(p)
	}
	if key, err := auth.SigningKey(); err == nil && len(key) > 0 {
		return key
	}
	return []byte("aksarakelas-dev-student-token-pepper")
}

// NormalizeStudentTokenCode strips spaces/hyphens, uppercases, and validates length & alphabet.
func NormalizeStudentTokenCode(raw string) (string, bool) {
	cleaned := strings.ToUpper(strings.TrimSpace(raw))
	cleaned = strings.ReplaceAll(cleaned, "-", "")
	cleaned = strings.ReplaceAll(cleaned, " ", "")
	cleaned = strings.ReplaceAll(cleaned, "\t", "")
	if len(cleaned) != studentTokenRawLen {
		return "", false
	}
	for i := 0; i < len(cleaned); i++ {
		if !strings.ContainsRune(studentTokenAlphabet, rune(cleaned[i])) {
			return "", false
		}
	}
	return cleaned, true
}

// FormatStudentTokenCode formats canonical 10-char token as XXXXX-XXXXX.
func FormatStudentTokenCode(canonical string) string {
	if len(canonical) != studentTokenRawLen {
		return canonical
	}
	return canonical[:5] + "-" + canonical[5:]
}

// BuildStudentTokenHint produces a non-sensitive display hint ("XXXX-*****").
func BuildStudentTokenHint(canonical string) string {
	if len(canonical) < 4 {
		return "****-*****"
	}
	return canonical[:4] + "-*****"
}

// HashStudentSessionToken computes HMAC-SHA256(pepper, canonical10) as 64-char lowercase hex.
func HashStudentSessionToken(canonical string) string {
	mac := hmac.New(sha256.New, studentTokenPepper())
	_, _ = mac.Write([]byte(canonical))
	return hex.EncodeToString(mac.Sum(nil))
}

func generateRandomStudentToken() (canonical, formatted, hint, hash string, err error) {
	maxIdx := big.NewInt(int64(len(studentTokenAlphabet)))
	var b strings.Builder
	b.Grow(studentTokenRawLen)
	for i := 0; i < studentTokenRawLen; i++ {
		n, rErr := rand.Int(rand.Reader, maxIdx)
		if rErr != nil {
			return "", "", "", "", rErr
		}
		b.WriteByte(studentTokenAlphabet[n.Int64()])
	}
	canonical = b.String()
	formatted = FormatStudentTokenCode(canonical)
	hint = BuildStudentTokenHint(canonical)
	hash = HashStudentSessionToken(canonical)
	return canonical, formatted, hint, hash, nil
}

func buildStudentJoinURL(tokenPlain string) string {
	base := strings.TrimRight(strings.TrimSpace(os.Getenv("APP_PUBLIC_URL")), "/")
	if base == "" {
		base = "https://aksarakelas.my.id"
	}
	return fmt.Sprintf("%s/join?token=%s", base, url.QueryEscape(tokenPlain))
}

type studentTokenCard struct {
	StudentID   string    `json:"student_id"`
	StudentName string    `json:"student_name"`
	NIS         string    `json:"nis,omitempty"`
	NISN        string    `json:"nisn,omitempty"`
	TokenID     string    `json:"token_id"`
	TokenPlain  string    `json:"token_plain"`
	TokenHint   string    `json:"token_hint"`
	JoinURL     string    `json:"join_url"`
	ExpiresAt   time.Time `json:"expires_at"`
}

func (r *studentTokenRepository) loadSessionForActor(c *gin.Context, requireWrite bool) (*models.StudentAccessSession, ActorContext, bool) {
	ctxDB := requestDB(r.DB, c)
	actor, ok := resolveActor(ctxDB, c)
	if !ok {
		return nil, ActorContext{}, false
	}

	sessionID := strings.TrimSpace(c.Param("id"))
	if !isValidUUID(sessionID) {
		c.JSON(http.StatusNotFound, gin.H{"error": "student access session not found"})
		return nil, actor, false
	}

	var sess models.StudentAccessSession
	q := ctxDB.Where("id = ?", sessionID)
	if actor.Role != auth.RoleSuperAdmin {
		if actor.SchoolID == nil || strings.TrimSpace(*actor.SchoolID) == "" {
			c.JSON(http.StatusNotFound, gin.H{"error": "student access session not found"})
			return nil, actor, false
		}
		q = q.Where("school_id = ?", strings.TrimSpace(*actor.SchoolID))
	}
	if err := q.First(&sess).Error(); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "student access session not found"})
			return nil, actor, false
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load student access session"})
		return nil, actor, false
	}

	if requireWrite {
		if actor.Role == auth.RoleKepsek || actor.Role == auth.RoleSiswa || actor.Role == auth.RoleOrangTua {
			c.JSON(http.StatusForbidden, gin.H{"error": "forbidden"})
			return nil, actor, false
		}
		if !auth.IsAdminLike(actor.Role) {
			if sess.TeachingAssignmentID != nil && strings.TrimSpace(*sess.TeachingAssignmentID) != "" {
				allowed, _, err := CanManageTeachingAssignment(ctxDB, actor, *sess.TeachingAssignmentID)
				if err != nil || !allowed {
					c.JSON(http.StatusNotFound, gin.H{"error": "student access session not found"})
					return nil, actor, false
				}
			} else {
				allowed, err := CanManageHomeroomClass(ctxDB, actor, sess.ClassID)
				if err != nil || !allowed {
					c.JSON(http.StatusNotFound, gin.H{"error": "student access session not found"})
					return nil, actor, false
				}
			}
		}
	} else {
		if !auth.IsSchoolOversightRole(actor.Role) {
			if sess.TeachingAssignmentID != nil && strings.TrimSpace(*sess.TeachingAssignmentID) != "" {
				allowed, _, err := CanAccessTeachingAssignment(ctxDB, actor, *sess.TeachingAssignmentID)
				if err != nil || !allowed {
					c.JSON(http.StatusNotFound, gin.H{"error": "student access session not found"})
					return nil, actor, false
				}
			} else {
				allowed, err := CanAccessClass(ctxDB, actor, sess.ClassID)
				if err != nil || !allowed {
					c.JSON(http.StatusNotFound, gin.H{"error": "student access session not found"})
					return nil, actor, false
				}
			}
		}
	}

	return &sess, actor, true
}

func (r *studentTokenRepository) loadClassStudents(db database.Database, schoolID, classID string) ([]models.Student, error) {
	studentIDs := []string{}
	var enrollments []models.StudentEnrollment
	if err := db.Model(&models.StudentEnrollment{}).
		Where("school_id = ? AND class_id = ? AND is_active = ?", schoolID, classID, true).
		Find(&enrollments).Error; err == nil {
		for _, e := range enrollments {
			studentIDs = append(studentIDs, e.StudentID)
		}
	}
	var direct []models.Student
	if err := db.Model(&models.Student{}).
		Where("school_id = ? AND class_id = ?", schoolID, classID).
		Find(&direct).Error; err == nil {
		for _, s := range direct {
			studentIDs = append(studentIDs, s.ID)
		}
	}
	studentIDs = dedupStrings(studentIDs)
	if len(studentIDs) == 0 {
		return []models.Student{}, nil
	}
	var students []models.Student
	if err := db.Model(&models.Student{}).
		Where("school_id = ? AND id IN ?", schoolID, studentIDs).
		Find(&students).Error; err != nil {
		return nil, err
	}
	sort.Slice(students, func(i, j int) bool {
		return strings.ToLower(students[i].Nama) < strings.ToLower(students[j].Nama)
	})
	return students, nil
}

// ListSessions handles GET /api/v1/student-sessions
func (r *studentTokenRepository) ListSessions(c *gin.Context) {
	ctxDB := requestDB(r.DB, c)
	actor, ok := resolveActor(ctxDB, c)
	if !ok {
		return
	}
	offset, limit, ok := parsePagination(c)
	if !ok {
		return
	}

	q := ctxDB.Model(&models.StudentAccessSession{})
	if actor.SchoolID != nil && strings.TrimSpace(*actor.SchoolID) != "" {
		q = q.Where("school_id = ?", strings.TrimSpace(*actor.SchoolID))
	}
	if classID := strings.TrimSpace(c.Query("class_id")); classID != "" {
		q = q.Where("class_id = ?", classID)
	}
	if taID := strings.TrimSpace(c.Query("teaching_assignment_id")); taID != "" {
		q = q.Where("teaching_assignment_id = ?", taID)
	}
	if status := strings.TrimSpace(c.Query("status")); status != "" {
		q = q.Where("status = ?", status)
	}
	if st := strings.TrimSpace(c.Query("session_type")); st != "" {
		q = q.Where("session_type = ?", st)
	}

	if !auth.IsSchoolOversightRole(actor.Role) {
		allInSchool, classIDs, err := ScopedClassIDs(ctxDB, actor)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to resolve class scope"})
			return
		}
		if !allInSchool {
			if len(classIDs) == 0 {
				c.JSON(http.StatusOK, gin.H{
					"data": []models.StudentAccessSession{},
					"meta": gin.H{"offset": offset, "limit": limit, "total": int64(0), "count": 0},
				})
				return
			}
			q = q.Where("class_id IN ?", classIDs)
		}
	}

	var sessions []models.StudentAccessSession
	if err := q.Order("created_at desc").Find(&sessions).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load student access sessions"})
		return
	}

	// For guru_mapel, further filter sessions locked to another teacher's TA.
	if actor.Role == auth.RoleGuruMapel {
		filtered := make([]models.StudentAccessSession, 0, len(sessions))
		for _, s := range sessions {
			if s.TeachingAssignmentID != nil && strings.TrimSpace(*s.TeachingAssignmentID) != "" {
				allowed, _, _ := CanAccessTeachingAssignment(ctxDB, actor, *s.TeachingAssignmentID)
				if !allowed {
					continue
				}
			}
			filtered = append(filtered, s)
		}
		sessions = filtered
	}

	total := int64(len(sessions))
	start := offset
	if start > len(sessions) {
		start = len(sessions)
	}
	end := start + limit
	if end > len(sessions) {
		end = len(sessions)
	}
	page := sessions[start:end]

	c.JSON(http.StatusOK, gin.H{
		"data": page,
		"meta": gin.H{"offset": offset, "limit": limit, "total": total, "count": len(page)},
	})
}

type createStudentSessionRequest struct {
	SchoolID             *string    `json:"school_id"`
	AcademicYearID       string     `json:"academic_year_id" binding:"required"`
	SemesterID           string     `json:"semester_id" binding:"required"`
	ClassID              string     `json:"class_id" binding:"required"`
	TeachingAssignmentID *string    `json:"teaching_assignment_id"`
	SessionType          string     `json:"session_type"`
	TargetEntityType     string     `json:"target_entity_type"`
	TargetEntityID       *string    `json:"target_entity_id"`
	Title                string     `json:"title" binding:"required"`
	StartsAt             *time.Time `json:"starts_at"`
	ExpiresAt            time.Time  `json:"expires_at" binding:"required"`
	AllowMultiRedeem     *bool      `json:"allow_multi_redeem"`
}

// CreateSession handles POST /api/v1/student-sessions
func (r *studentTokenRepository) CreateSession(c *gin.Context) {
	ctxDB := requestDB(r.DB, c)
	actor, ok := resolveActor(ctxDB, c)
	if !ok {
		return
	}
	var req createStudentSessionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	schoolID, _, ok := resolveWriteSchoolID(c, req.SchoolID)
	if !ok {
		return
	}
	if !isValidUUID(req.AcademicYearID) || !isValidUUID(req.SemesterID) || !isValidUUID(req.ClassID) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid academic_year_id, semester_id, or class_id"})
		return
	}

	sessionType := strings.ToLower(strings.TrimSpace(req.SessionType))
	if sessionType == "" {
		sessionType = models.SessionTypeLMSClass
	}
	switch sessionType {
	case models.SessionTypeLMSClass, models.SessionTypeLMSAssignment, models.SessionTypeCBTExam:
	default:
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid session_type (allowed: lms_class, lms_assignment, cbt_exam)"})
		return
	}

	title := strings.TrimSpace(req.Title)
	if title == "" || len(title) > 200 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "title is required (max 200 chars)"})
		return
	}

	now := studentTokenNow().UTC()
	startsAt := now
	if req.StartsAt != nil && !req.StartsAt.IsZero() {
		startsAt = req.StartsAt.UTC()
	}
	expiresAt := req.ExpiresAt.UTC()
	if !expiresAt.After(startsAt) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "expires_at must be after starts_at"})
		return
	}
	if expiresAt.Sub(startsAt) > 30*24*time.Hour {
		c.JSON(http.StatusBadRequest, gin.H{"error": "session duration cannot exceed 30 days"})
		return
	}

	// Verify class belongs to school
	var cls models.Class
	if err := ctxDB.Where("id = ? AND school_id = ?", req.ClassID, *schoolID).First(&cls).Error(); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "class not found in school"})
		return
	}

	taID := normalizeOptionalID(req.TeachingAssignmentID)
	targetID := normalizeOptionalID(req.TargetEntityID)
	targetEntityType := strings.TrimSpace(req.TargetEntityType)
	allowMulti := true
	if req.AllowMultiRedeem != nil {
		allowMulti = *req.AllowMultiRedeem
	}

	if sessionType == models.SessionTypeCBTExam {
		// F3-AUD-02: Strict CBT exam binding, authorization, class match, and single-use enforcement.
		if targetID == nil || !isValidUUID(*targetID) {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "target_entity_id (UUID ujian CBT) wajib diisi untuk session_type cbt_exam"})
			return
		}
		if req.AllowMultiRedeem != nil && *req.AllowMultiRedeem {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "allow_multi_redeem harus false untuk sesi ujian CBT (single-use)"})
			return
		}
		var exam models.CBTExam
		if err := ctxDB.Where("id = ? AND school_id = ?", *targetID, *schoolID).First(&exam).Error(); err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				c.JSON(http.StatusNotFound, gin.H{"error": "cbt exam not found in school"})
				return
			}
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load cbt exam"})
			return
		}
		allowed, examTA, err := CanManageTeachingAssignment(ctxDB, actor, exam.TeachingAssignmentID)
		if err != nil || !allowed || examTA == nil {
			c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: not authorized to manage this CBT exam"})
			return
		}
		if strings.TrimSpace(examTA.ClassID) != strings.TrimSpace(req.ClassID) {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "cbt exam does not belong to class_id"})
			return
		}
		if taID != nil && strings.TrimSpace(*taID) != strings.TrimSpace(exam.TeachingAssignmentID) {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "teaching_assignment_id does not match cbt exam"})
			return
		}
		boundTAID := strings.TrimSpace(exam.TeachingAssignmentID)
		taID = &boundTAID
		targetEntityType = models.SessionTypeCBTExam
		allowMulti = false
	} else {
		if taID != nil {
			if !isValidUUID(*taID) {
				c.JSON(http.StatusBadRequest, gin.H{"error": "invalid teaching_assignment_id"})
				return
			}
			allowed, ta, err := CanManageTeachingAssignment(ctxDB, actor, *taID)
			if err != nil || !allowed || ta == nil {
				c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: not authorized for teaching_assignment_id"})
				return
			}
			if strings.TrimSpace(ta.ClassID) != strings.TrimSpace(req.ClassID) {
				c.JSON(http.StatusBadRequest, gin.H{"error": "teaching_assignment_id does not belong to class_id"})
				return
			}
		} else if !auth.IsAdminLike(actor.Role) {
			allowed, err := CanManageHomeroomClass(ctxDB, actor, req.ClassID)
			if err != nil || !allowed {
				c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: homeroom teacher, admin, or teaching_assignment_id required"})
				return
			}
		}
		if targetID != nil && !isValidUUID(*targetID) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid target_entity_id"})
			return
		}
	}

	var createdBy *string
	if isValidUUID(actor.UserID) {
		uid := actor.UserID
		createdBy = &uid
	}

	sess := models.StudentAccessSession{
		UUIDPrimaryKey:       models.UUIDPrimaryKey{ID: uuid.NewString()},
		SchoolID:             strings.TrimSpace(*schoolID),
		AcademicYearID:       strings.TrimSpace(req.AcademicYearID),
		SemesterID:           strings.TrimSpace(req.SemesterID),
		ClassID:              strings.TrimSpace(req.ClassID),
		TeachingAssignmentID: taID,
		SessionType:          sessionType,
		TargetEntityType:     targetEntityType,
		TargetEntityID:       targetID,
		Title:                title,
		StartsAt:             startsAt,
		ExpiresAt:            expiresAt,
		Status:               models.StudentSessionStatusActive,
		AllowMultiRedeem:     allowMulti,
		CreatedBy:            createdBy,
	}

	if err := ctxDB.Transaction(func(tx database.Database) error {
		if err := tx.Create(&sess).Error; err != nil {
			return err
		}
		// GORM omits false bools on columns with `default:true`; persist explicit false inside tx.
		if !allowMulti {
			if res := updateModelWhere(tx, &models.StudentAccessSession{}, "id = ? AND school_id = ?", []interface{}{sess.ID, sess.SchoolID}, map[string]interface{}{
				"allow_multi_redeem": false,
			}); res != nil && res.Error != nil {
				return res.Error
			}
			sess.AllowMultiRedeem = false
		}
		return writeAuditLogChecked(tx, c, models.AuditLog{
			SchoolID:   schoolID,
			Action:     "student_access_session_created",
			EntityType: "student_access_session",
			EntityID:   sess.ID,
			AfterJSON: auditJSON(map[string]any{
				"id":                     sess.ID,
				"class_id":               sess.ClassID,
				"teaching_assignment_id": sess.TeachingAssignmentID,
				"session_type":           sess.SessionType,
				"expires_at":             sess.ExpiresAt,
			}),
		})
	}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create student access session"})
		return
	}

	c.JSON(http.StatusCreated, gin.H{"data": sess})
}

type generateStudentTokensRequest struct {
	StudentIDs         []string `json:"student_ids"`
	RegenerateExisting bool     `json:"regenerate_existing"`
}

func (r *studentTokenRepository) generateCardsForSession(
	c *gin.Context,
	sess *models.StudentAccessSession,
	actor ActorContext,
	req generateStudentTokensRequest,
	autoRotateIfAllExist bool,
) ([]studentTokenCard, int, string) {
	ctxDB := requestDB(r.DB, c)
	now := studentTokenNow().UTC()
	if sess.Status != models.StudentSessionStatusActive || now.After(sess.ExpiresAt) {
		return nil, http.StatusConflict, "sesi akses siswa sudah tidak aktif atau berakhir"
	}

	students, err := r.loadClassStudents(ctxDB, sess.SchoolID, sess.ClassID)
	if err != nil {
		return nil, http.StatusInternalServerError, "failed to load enrolled students"
	}

	if len(req.StudentIDs) > 0 {
		allowedSet := make(map[string]bool, len(req.StudentIDs))
		for _, id := range req.StudentIDs {
			allowedSet[strings.TrimSpace(id)] = true
		}
		filtered := make([]models.Student, 0, len(students))
		for _, st := range students {
			if allowedSet[st.ID] {
				filtered = append(filtered, st)
			}
		}
		students = filtered
	}

	if len(students) == 0 {
		return []studentTokenCard{}, 0, ""
	}

	// Load existing active tokens for this session
	var existing []models.StudentSessionToken
	_ = ctxDB.Model(&models.StudentSessionToken{}).
		Where("school_id = ? AND session_id = ? AND revoked_at IS NULL", sess.SchoolID, sess.ID).
		Find(&existing).Error
	existingByStudent := make(map[string][]models.StudentSessionToken, len(existing))
	for _, t := range existing {
		existingByStudent[t.StudentID] = append(existingByStudent[t.StudentID], t)
	}

	rotateExisting := req.RegenerateExisting
	if !rotateExisting && autoRotateIfAllExist {
		missingCount := 0
		for _, st := range students {
			if len(existingByStudent[st.ID]) == 0 {
				missingCount++
			}
		}
		if missingCount == 0 {
			rotateExisting = true
		}
	}

	var revokedBy *string
	if isValidUUID(actor.UserID) {
		uid := actor.UserID
		revokedBy = &uid
	}

	cards := make([]studentTokenCard, 0, len(students))
	revokedOldIDs := make([]string, 0)

	if err := ctxDB.Transaction(func(tx database.Database) error {
		for _, st := range students {
			prevTokens := existingByStudent[st.ID]
			if len(prevTokens) > 0 {
				if !rotateExisting {
					continue
				}
				for _, pt := range prevTokens {
					res := updateModelWhere(
						tx,
						&models.StudentSessionToken{},
						"id = ? AND school_id = ? AND revoked_at IS NULL",
						[]interface{}{pt.ID, sess.SchoolID},
						map[string]interface{}{
							"revoked_at":    now,
							"revoked_by":    revokedBy,
							"revoke_reason": "regenerated",
						},
					)
					if res != nil && res.Error != nil {
						return res.Error
					}
					revokedOldIDs = append(revokedOldIDs, pt.ID)
				}
			}

			_, formatted, hint, hashHex, genErr := generateRandomStudentToken()
			if genErr != nil {
				return genErr
			}

			tok := models.StudentSessionToken{
				UUIDPrimaryKey: models.UUIDPrimaryKey{ID: uuid.NewString()},
				SchoolID:       sess.SchoolID,
				SessionID:      sess.ID,
				StudentID:      st.ID,
				TokenHash:      hashHex,
				TokenHint:      hint,
				ExpiresAt:      sess.ExpiresAt,
				RedeemCount:    0,
			}
			if err := tx.Create(&tok).Error; err != nil {
				return err
			}

			cards = append(cards, studentTokenCard{
				StudentID:   st.ID,
				StudentName: st.Nama,
				NIS:         st.NIS,
				NISN:        st.NISN,
				TokenID:     tok.ID,
				TokenPlain:  formatted,
				TokenHint:   hint,
				JoinURL:     buildStudentJoinURL(formatted),
				ExpiresAt:   tok.ExpiresAt,
			})
		}

		sid := sess.SchoolID
		return writeAuditLogChecked(tx, c, models.AuditLog{
			SchoolID:   &sid,
			Action:     "student_session_tokens_generated",
			EntityType: "student_access_session",
			EntityID:   sess.ID,
			AfterJSON: auditJSON(map[string]any{
				"session_id":      sess.ID,
				"generated_count": len(cards),
				"revoked_count":   len(revokedOldIDs),
			}),
		})
	}); err != nil {
		return nil, http.StatusInternalServerError, "failed to generate student session tokens"
	}

	remainingTTL := time.Until(sess.ExpiresAt)
	if remainingTTL < time.Minute {
		remainingTTL = studentSessionMaxJWT
	}
	for _, oldID := range revokedOldIDs {
		middleware.MarkStudentTokenRevoked(c.Request.Context(), oldID, remainingTTL)
	}

	return cards, 0, ""
}

// GenerateTokens handles POST /api/v1/student-sessions/:id/tokens/generate
func (r *studentTokenRepository) GenerateTokens(c *gin.Context) {
	sess, actor, ok := r.loadSessionForActor(c, true)
	if !ok {
		return
	}
	var req generateStudentTokensRequest
	_ = c.ShouldBindJSON(&req)

	cards, errStatus, errMsg := r.generateCardsForSession(c, sess, actor, req, false)
	if errStatus != 0 {
		c.JSON(errStatus, gin.H{"error": errMsg})
		return
	}

	c.Header("Cache-Control", "no-store")
	c.Header("Pragma", "no-cache")
	c.JSON(http.StatusCreated, gin.H{
		"data": gin.H{
			"session_id": sess.ID,
			"title":      sess.Title,
			"expires_at": sess.ExpiresAt,
			"count":      len(cards),
			"cards":      cards,
		},
	})
}

// GenerateTokensPDF handles POST /api/v1/student-sessions/:id/tokens/generate-pdf
func (r *studentTokenRepository) GenerateTokensPDF(c *gin.Context) {
	sess, actor, ok := r.loadSessionForActor(c, true)
	if !ok {
		return
	}
	var req generateStudentTokensRequest
	_ = c.ShouldBindJSON(&req)

	cards, errStatus, errMsg := r.generateCardsForSession(c, sess, actor, req, true)
	if errStatus != 0 {
		c.JSON(errStatus, gin.H{"error": errMsg})
		return
	}

	pdfBytes, err := renderStudentTokenCardsPDF(sess, cards)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to render access cards PDF"})
		return
	}

	c.Header("Cache-Control", "no-store")
	c.Header("Pragma", "no-cache")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%q", "kartu-akses-"+sess.ID[:8]+".pdf"))
	c.Data(http.StatusOK, "application/pdf", pdfBytes)
}

func renderStudentTokenCardsPDF(sess *models.StudentAccessSession, cards []studentTokenCard) ([]byte, error) {
	pdf := gofpdf.New("P", "mm", "A4", "")
	pdf.SetMargins(10, 10, 10)
	pdf.SetAutoPageBreak(false, 10)

	const (
		cols   = 2
		rows   = 4
		perPg  = cols * rows
		cardW  = 92.0
		cardH  = 64.0
		gapX   = 6.0
		gapY   = 5.0
		startX = 10.0
		startY = 14.0
	)

	if len(cards) == 0 {
		pdf.AddPage()
		pdf.SetFont("Arial", "B", 12)
		pdf.Cell(190, 10, "Aksara Kelas - Kartu Akses Sesi: "+sess.Title)
		pdf.Ln(12)
		pdf.SetFont("Arial", "", 10)
		pdf.Cell(190, 8, "Belum ada siswa terdaftar di kelas ini.")
	} else {
		for idx, card := range cards {
			pos := idx % perPg
			if pos == 0 {
				pdf.AddPage()
				pdf.SetFont("Arial", "B", 10)
				pdf.SetXY(10, 5)
				pdf.Cell(190, 6, fmt.Sprintf("Aksara Kelas - Kartu Akses Siswa | %s", truncatePDFText(sess.Title, 55)))
			}
			col := pos % cols
			row := pos / cols
			x := startX + float64(col)*(cardW+gapX)
			y := startY + float64(row)*(cardH+gapY)

			// Card border
			pdf.SetDrawColor(180, 180, 180)
			pdf.Rect(x, y, cardW, cardH, "D")

			// Header strip
			pdf.SetFont("Arial", "B", 8)
			pdf.SetXY(x+3, y+3)
			pdf.Cell(cardW-6, 5, "AKSARA KELAS - KARTU AKSES SESI")

			// Student info
			pdf.SetFont("Arial", "B", 10)
			pdf.SetXY(x+3, y+10)
			pdf.Cell(55, 6, truncatePDFText(card.StudentName, 26))

			pdf.SetFont("Arial", "", 8)
			pdf.SetXY(x+3, y+16)
			idLabel := card.NIS
			if card.NISN != "" {
				if idLabel != "" {
					idLabel += " / " + card.NISN
				} else {
					idLabel = card.NISN
				}
			}
			if idLabel == "" {
				idLabel = "-"
			}
			pdf.Cell(55, 5, "NIS/NISN: "+truncatePDFText(idLabel, 22))

			pdf.SetXY(x+3, y+22)
			pdf.Cell(55, 5, "Sesi: "+truncatePDFText(sess.Title, 24))

			// Prominent access code box
			pdf.SetFont("Courier", "B", 13)
			pdf.SetXY(x+3, y+31)
			pdf.CellFormat(54, 10, card.TokenPlain, "1", 0, "C", false, 0, "")

			pdf.SetFont("Arial", "", 7)
			pdf.SetXY(x+3, y+44)
			pdf.Cell(55, 4, "Berlaku s/d: "+card.ExpiresAt.Local().Format("02 Jan 2006 15:04"))
			pdf.SetXY(x+3, y+49)
			pdf.Cell(55, 4, "Pindai QR atau masukkan kode di atas.")

			// QR code on right side of card
			qrPNG, err := qrcode.Encode(card.JoinURL, qrcode.Medium, 256)
			if err == nil {
				imgName := fmt.Sprintf("qr_%d_%s", idx, card.TokenID)
				opt := gofpdf.ImageOptions{ImageType: "PNG", ReadDpi: true}
				pdf.RegisterImageOptionsReader(imgName, opt, bytes.NewReader(qrPNG))
				pdf.ImageOptions(imgName, x+cardW-31, y+12, 28, 28, false, opt, 0, "")
			}
		}
	}

	var out bytes.Buffer
	if err := pdf.Output(&out); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func truncatePDFText(s string, max int) string {
	s = strings.TrimSpace(s)
	if len(s) <= max {
		return s
	}
	if max <= 3 {
		return s[:max]
	}
	return s[:max-3] + "..."
}

// ListSessionTokens handles GET /api/v1/student-sessions/:id/tokens
// Returns ONLY token_hint & status metadata — NEVER plaintext or hash.
func (r *studentTokenRepository) ListSessionTokens(c *gin.Context) {
	sess, _, ok := r.loadSessionForActor(c, false)
	if !ok {
		return
	}
	ctxDB := requestDB(r.DB, c)

	var tokens []models.StudentSessionToken
	if err := ctxDB.Model(&models.StudentSessionToken{}).
		Where("school_id = ? AND session_id = ?", sess.SchoolID, sess.ID).
		Order("created_at desc").
		Find(&tokens).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load session tokens"})
		return
	}

	students, _ := r.loadClassStudents(ctxDB, sess.SchoolID, sess.ClassID)
	studentMap := make(map[string]models.Student, len(students))
	for _, st := range students {
		studentMap[st.ID] = st
	}

	now := studentTokenNow().UTC()
	type tokenStatusItem struct {
		ID           string     `json:"id"`
		SessionID    string     `json:"session_id"`
		StudentID    string     `json:"student_id"`
		StudentName  string     `json:"student_name"`
		NIS          string     `json:"nis,omitempty"`
		TokenHint    string     `json:"token_hint"`
		ExpiresAt    time.Time  `json:"expires_at"`
		RedeemedAt   *time.Time `json:"redeemed_at,omitempty"`
		LastUsedAt   *time.Time `json:"last_used_at,omitempty"`
		RedeemCount  int        `json:"redeem_count"`
		RevokedAt    *time.Time `json:"revoked_at,omitempty"`
		RevokeReason string     `json:"revoke_reason,omitempty"`
		IsActive     bool       `json:"is_active"`
		CreatedAt    time.Time  `json:"created_at"`
	}

	items := make([]tokenStatusItem, 0, len(tokens))
	for _, t := range tokens {
		st := studentMap[t.StudentID]
		isActive := t.RevokedAt == nil && sess.Status == models.StudentSessionStatusActive && !now.After(t.ExpiresAt)
		items = append(items, tokenStatusItem{
			ID:           t.ID,
			SessionID:    t.SessionID,
			StudentID:    t.StudentID,
			StudentName:  st.Nama,
			NIS:          st.NIS,
			TokenHint:    t.TokenHint,
			ExpiresAt:    t.ExpiresAt,
			RedeemedAt:   t.RedeemedAt,
			LastUsedAt:   t.LastUsedAt,
			RedeemCount:  t.RedeemCount,
			RevokedAt:    t.RevokedAt,
			RevokeReason: t.RevokeReason,
			IsActive:     isActive,
			CreatedAt:    t.CreatedAt,
		})
	}

	c.JSON(http.StatusOK, gin.H{"data": items})
}

// RotateStudentToken handles POST /api/v1/student-sessions/:id/tokens/:student_id/rotate
func (r *studentTokenRepository) RotateStudentToken(c *gin.Context) {
	sess, actor, ok := r.loadSessionForActor(c, true)
	if !ok {
		return
	}
	ctxDB := requestDB(r.DB, c)
	now := studentTokenNow().UTC()
	if sess.Status != models.StudentSessionStatusActive || now.After(sess.ExpiresAt) {
		c.JSON(http.StatusConflict, gin.H{"error": "sesi akses siswa sudah tidak aktif atau berakhir"})
		return
	}

	studentID := strings.TrimSpace(c.Param("student_id"))
	if !isValidUUID(studentID) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid student_id"})
		return
	}

	enrolledMap := loadEnrolledClassStudentSet(ctxDB, sess.SchoolID, sess.ClassID)
	student, enrolled := enrolledMap[studentID]
	if !enrolled {
		c.JSON(http.StatusNotFound, gin.H{"error": "student not found"})
		return
	}

	var activeTokens []models.StudentSessionToken
	_ = ctxDB.Model(&models.StudentSessionToken{}).
		Where("school_id = ? AND session_id = ? AND student_id = ? AND revoked_at IS NULL", sess.SchoolID, sess.ID, studentID).
		Find(&activeTokens).Error

	var revokedBy *string
	if isValidUUID(actor.UserID) {
		uid := actor.UserID
		revokedBy = &uid
	}

	var card studentTokenCard
	revokedOldIDs := make([]string, 0, len(activeTokens))

	if err := ctxDB.Transaction(func(tx database.Database) error {
		for _, oldTok := range activeTokens {
			res := updateModelWhere(
				tx,
				&models.StudentSessionToken{},
				"id = ? AND school_id = ? AND revoked_at IS NULL",
				[]interface{}{oldTok.ID, sess.SchoolID},
				map[string]interface{}{
					"revoked_at":    now,
					"revoked_by":    revokedBy,
					"revoke_reason": "rotated",
				},
			)
			if res != nil && res.Error != nil {
				return res.Error
			}
			revokedOldIDs = append(revokedOldIDs, oldTok.ID)
		}

		_, formatted, hint, hashHex, genErr := generateRandomStudentToken()
		if genErr != nil {
			return genErr
		}
		tok := models.StudentSessionToken{
			UUIDPrimaryKey: models.UUIDPrimaryKey{ID: uuid.NewString()},
			SchoolID:       sess.SchoolID,
			SessionID:      sess.ID,
			StudentID:      student.ID,
			TokenHash:      hashHex,
			TokenHint:      hint,
			ExpiresAt:      sess.ExpiresAt,
			RedeemCount:    0,
		}
		if err := tx.Create(&tok).Error; err != nil {
			return err
		}
		card = studentTokenCard{
			StudentID:   student.ID,
			StudentName: student.Nama,
			NIS:         student.NIS,
			NISN:        student.NISN,
			TokenID:     tok.ID,
			TokenPlain:  formatted,
			TokenHint:   hint,
			JoinURL:     buildStudentJoinURL(formatted),
			ExpiresAt:   tok.ExpiresAt,
		}

		sid := sess.SchoolID
		return writeAuditLogChecked(tx, c, models.AuditLog{
			SchoolID:   &sid,
			Action:     "student_session_token_rotated",
			EntityType: "student_session_token",
			EntityID:   tok.ID,
			StudentID:  studentIDPtr(student.ID),
			AfterJSON: auditJSON(map[string]any{
				"session_id":        sess.ID,
				"student_id":        student.ID,
				"new_token_id":      tok.ID,
				"revoked_token_ids": revokedOldIDs,
			}),
		})
	}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to rotate student token"})
		return
	}

	remainingTTL := time.Until(sess.ExpiresAt)
	if remainingTTL < time.Minute {
		remainingTTL = studentSessionMaxJWT
	}
	for _, oldID := range revokedOldIDs {
		middleware.MarkStudentTokenRevoked(c.Request.Context(), oldID, remainingTTL)
	}

	c.Header("Cache-Control", "no-store")
	c.Header("Pragma", "no-cache")
	c.JSON(http.StatusOK, gin.H{"data": card})
}

type revokeTokenRequest struct {
	Reason string `json:"reason"`
}

// RevokeStudentToken handles POST /api/v1/student-sessions/:id/tokens/:student_id/revoke
func (r *studentTokenRepository) RevokeStudentToken(c *gin.Context) {
	sess, actor, ok := r.loadSessionForActor(c, true)
	if !ok {
		return
	}
	ctxDB := requestDB(r.DB, c)
	studentID := strings.TrimSpace(c.Param("student_id"))
	if !isValidUUID(studentID) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid student_id"})
		return
	}

	enrolledMap := loadEnrolledClassStudentSet(ctxDB, sess.SchoolID, sess.ClassID)
	if _, enrolled := enrolledMap[studentID]; !enrolled {
		c.JSON(http.StatusNotFound, gin.H{"error": "student not found"})
		return
	}

	var req revokeTokenRequest
	_ = c.ShouldBindJSON(&req)
	reason := strings.TrimSpace(req.Reason)
	if reason == "" {
		reason = "revoked_by_teacher"
	}
	if len(reason) > 120 {
		reason = reason[:120]
	}

	var activeTokens []models.StudentSessionToken
	_ = ctxDB.Model(&models.StudentSessionToken{}).
		Where("school_id = ? AND session_id = ? AND student_id = ? AND revoked_at IS NULL", sess.SchoolID, sess.ID, studentID).
		Find(&activeTokens).Error

	now := studentTokenNow().UTC()
	var revokedBy *string
	if isValidUUID(actor.UserID) {
		uid := actor.UserID
		revokedBy = &uid
	}
	revokedIDs := make([]string, 0, len(activeTokens))

	if err := ctxDB.Transaction(func(tx database.Database) error {
		for _, tok := range activeTokens {
			res := updateModelWhere(
				tx,
				&models.StudentSessionToken{},
				"id = ? AND school_id = ? AND revoked_at IS NULL",
				[]interface{}{tok.ID, sess.SchoolID},
				map[string]interface{}{
					"revoked_at":    now,
					"revoked_by":    revokedBy,
					"revoke_reason": reason,
				},
			)
			if res != nil && res.Error != nil {
				return res.Error
			}
			revokedIDs = append(revokedIDs, tok.ID)
		}

		sid := sess.SchoolID
		return writeAuditLogChecked(tx, c, models.AuditLog{
			SchoolID:   &sid,
			Action:     "student_session_token_revoked",
			EntityType: "student_access_session",
			EntityID:   sess.ID,
			StudentID:  studentIDPtr(studentID),
			AfterJSON: auditJSON(map[string]any{
				"session_id":        sess.ID,
				"student_id":        studentID,
				"revoked_token_ids": revokedIDs,
				"reason":            reason,
			}),
		})
	}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to revoke student token"})
		return
	}

	remainingTTL := time.Until(sess.ExpiresAt)
	if remainingTTL < time.Minute {
		remainingTTL = studentSessionMaxJWT
	}
	for _, oldID := range revokedIDs {
		middleware.MarkStudentTokenRevoked(c.Request.Context(), oldID, remainingTTL)
	}

	c.JSON(http.StatusOK, gin.H{
		"message":       "token revoked",
		"revoked_count": len(revokedIDs),
	})
}

// CloseSession handles POST /api/v1/student-sessions/:id/close
func (r *studentTokenRepository) CloseSession(c *gin.Context) {
	sess, actor, ok := r.loadSessionForActor(c, true)
	if !ok {
		return
	}
	ctxDB := requestDB(r.DB, c)
	now := studentTokenNow().UTC()

	var activeTokens []models.StudentSessionToken
	_ = ctxDB.Model(&models.StudentSessionToken{}).
		Where("school_id = ? AND session_id = ? AND revoked_at IS NULL", sess.SchoolID, sess.ID).
		Find(&activeTokens).Error

	var revokedBy *string
	if isValidUUID(actor.UserID) {
		uid := actor.UserID
		revokedBy = &uid
	}
	revokedIDs := make([]string, 0, len(activeTokens))

	if err := ctxDB.Transaction(func(tx database.Database) error {
		res := updateModelWhere(
			tx,
			&models.StudentAccessSession{},
			"id = ? AND school_id = ?",
			[]interface{}{sess.ID, sess.SchoolID},
			map[string]interface{}{
				"status":     models.StudentSessionStatusClosed,
				"closed_at":  now,
				"updated_at": now,
			},
		)
		if res != nil && res.Error != nil {
			return res.Error
		}

		for _, tok := range activeTokens {
			tRes := updateModelWhere(
				tx,
				&models.StudentSessionToken{},
				"id = ? AND school_id = ? AND revoked_at IS NULL",
				[]interface{}{tok.ID, sess.SchoolID},
				map[string]interface{}{
					"revoked_at":    now,
					"revoked_by":    revokedBy,
					"revoke_reason": "session_closed",
				},
			)
			if tRes != nil && tRes.Error != nil {
				return tRes.Error
			}
			revokedIDs = append(revokedIDs, tok.ID)
		}

		sid := sess.SchoolID
		return writeAuditLogChecked(tx, c, models.AuditLog{
			SchoolID:   &sid,
			Action:     "student_access_session_closed",
			EntityType: "student_access_session",
			EntityID:   sess.ID,
			AfterJSON: auditJSON(map[string]any{
				"session_id":    sess.ID,
				"revoked_count": len(revokedIDs),
			}),
		})
	}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to close student access session"})
		return
	}

	remainingTTL := time.Until(sess.ExpiresAt)
	if remainingTTL < time.Minute {
		remainingTTL = 24 * time.Hour
	}
	middleware.MarkStudentSessionRevoked(c.Request.Context(), sess.ID, remainingTTL)
	for _, oldID := range revokedIDs {
		middleware.MarkStudentTokenRevoked(c.Request.Context(), oldID, remainingTTL)
	}

	c.JSON(http.StatusOK, gin.H{
		"message":       "student access session closed",
		"session_id":    sess.ID,
		"revoked_count": len(revokedIDs),
	})
}

type redeemStudentTokenRequest struct {
	Token string `json:"token"`
	Code  string `json:"code"`
}

// RedeemToken handles POST /api/v1/student-tokens/redeem (public + APIKeyAuth + NAT-safe failure limiter).
func (r *studentTokenRepository) RedeemToken(c *gin.Context) {
	var req redeemStudentTokenRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}
	rawCode := strings.TrimSpace(req.Token)
	if rawCode == "" {
		rawCode = strings.TrimSpace(req.Code)
	}
	canonical, ok := NormalizeStudentTokenCode(rawCode)
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "format kode akses tidak valid"})
		return
	}

	ctxDB := requestDB(r.DB, c)
	now := studentTokenNow().UTC()
	hashHex := HashStudentSessionToken(canonical)

	var (
		errTokenUnauthorized      = errors.New("token_unauthorized")
		errSingleUseConflict      = errors.New("single_use_conflict")
		errSubscriptionExpired    = errors.New("subscription_expired")
		errSubscriptionCheckError = errors.New("subscription_check_error")
		errRedeemDB               = errors.New("redeem_db_error")
	)

	var tok models.StudentSessionToken
	var sess models.StudentAccessSession
	var student models.Student

	if txErr := ctxDB.Transaction(func(tx database.Database) error {
		if err := tx.Where("token_hash = ?", hashHex).First(&tok).Error(); err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errTokenUnauthorized
			}
			return errRedeemDB
		}

		if tok.RevokedAt != nil || now.After(tok.ExpiresAt) {
			return errTokenUnauthorized
		}

		if err := tx.Where("id = ? AND school_id = ?", tok.SessionID, tok.SchoolID).First(&sess).Error(); err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errTokenUnauthorized
			}
			return errRedeemDB
		}

		if sess.Status != models.StudentSessionStatusActive || now.Before(sess.StartsAt) || now.After(sess.ExpiresAt) {
			return errTokenUnauthorized
		}

		// Verify active school subscription (402 Payment Required if expired; fail closed on DB errors).
		var school models.School
		if err := tx.Where("id = ?", tok.SchoolID).First(&school).Error(); err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errTokenUnauthorized
			}
			return errSubscriptionCheckError
		}
		effStatus := syncSchoolSubscriptionStatus(tx, &school, now)
		if effStatus == models.SubscriptionStatusExpired {
			return errSubscriptionExpired
		}

		if err := tx.Where("id = ? AND school_id = ?", tok.StudentID, tok.SchoolID).First(&student).Error(); err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errTokenUnauthorized
			}
			return errRedeemDB
		}

		// Atomic conditional redemption to eliminate single-use TOCTOU and concurrent revocation races.
		whereClause := "id = ? AND school_id = ? AND revoked_at IS NULL AND expires_at > ?"
		whereArgs := []interface{}{tok.ID, tok.SchoolID, now}
		if !sess.AllowMultiRedeem {
			whereClause += " AND redeem_count = 0"
		}
		res := updateModelWhere(
			tx,
			&models.StudentSessionToken{},
			whereClause,
			whereArgs,
			map[string]interface{}{
				"redeem_count": gorm.Expr("redeem_count + 1"),
				"redeemed_at":  gorm.Expr("COALESCE(redeemed_at, ?)", now),
				"last_used_at": now,
			},
		)
		if res == nil || res.Error != nil {
			return errRedeemDB
		}
		if res.RowsAffected == 0 {
			if !sess.AllowMultiRedeem {
				var latest models.StudentSessionToken
				if err := tx.Where("id = ? AND school_id = ?", tok.ID, tok.SchoolID).First(&latest).Error(); err == nil &&
					latest.RevokedAt == nil && !now.After(latest.ExpiresAt) && latest.RedeemCount > 0 {
					return errSingleUseConflict
				}
			}
			return errTokenUnauthorized
		}
		return nil
	}); txErr != nil {
		switch {
		case errors.Is(txErr, errSingleUseConflict):
			c.JSON(http.StatusConflict, gin.H{"error": "kode akses ini hanya dapat digunakan satu kali"})
		case errors.Is(txErr, errSubscriptionExpired):
			c.JSON(http.StatusPaymentRequired, gin.H{
				"error":               "subscription_expired",
				"message":             subscriptionExpiredMessage,
				"subscription_status": models.SubscriptionStatusExpired,
			})
		case errors.Is(txErr, errSubscriptionCheckError):
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": "failed to verify school subscription"})
		case errors.Is(txErr, errTokenUnauthorized):
			c.JSON(http.StatusUnauthorized, gin.H{"error": "kode akses tidak valid atau telah berakhir"})
		default:
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to redeem token"})
		}
		return
	}

	// Short-lived JWT: min(session.ExpiresAt, token.ExpiresAt, now + 4h)
	jwtExp := now.Add(studentSessionMaxJWT)
	if sess.ExpiresAt.Before(jwtExp) {
		jwtExp = sess.ExpiresAt
	}
	if tok.ExpiresAt.Before(jwtExp) {
		jwtExp = tok.ExpiresAt
	}

	schoolID := tok.SchoolID
	targetEntityID := ""
	if sess.TargetEntityID != nil {
		targetEntityID = strings.TrimSpace(*sess.TargetEntityID)
	}
	accessToken, err := auth.GenerateStudentSessionToken(
		student.ID,
		sess.ID,
		tok.ID,
		sess.SessionType,
		&schoolID,
		jwtExp,
		sess.TargetEntityType,
		targetEntityID,
	)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to issue session token"})
		return
	}

	expiresIn := int(jwtExp.Sub(now).Seconds())
	if expiresIn < 1 {
		expiresIn = 1
	}

	c.Header("Cache-Control", "no-store")
	c.Header("Pragma", "no-cache")
	c.JSON(http.StatusOK, gin.H{
		"token":        accessToken,
		"access_token": accessToken,
		"expires_in":   expiresIn,
		"expires_at":   jwtExp.UTC(),
		"student": gin.H{
			"id":       student.ID,
			"nama":     student.Nama,
			"nis":      student.NIS,
			"nisn":     student.NISN,
			"class_id": student.ClassID,
		},
		"session": gin.H{
			"id":                     sess.ID,
			"title":                  sess.Title,
			"session_type":           sess.SessionType,
			"target_entity_type":     sess.TargetEntityType,
			"target_entity_id":       sess.TargetEntityID,
			"class_id":               sess.ClassID,
			"teaching_assignment_id": sess.TeachingAssignmentID,
			"expires_at":             sess.ExpiresAt,
		},
	})
}
