package api

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang-rest-api-template/pkg/auth"
	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/models"
	"golang-rest-api-template/pkg/storage"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

const (
	mediaMaxImageBytes = 5 << 20  // 5 MB
	mediaMaxDocBytes   = 10 << 20 // 10 MB
	mediaMaxPresignSec = 900      // 15 minutes
	mediaMinPresignSec = 60
)

type mediaRepository struct {
	DB         database.Database
	Storage    storage.Driver
	DriverName string
	InitErr    error
}

func isReleaseOrProductionMode() bool {
	return gin.Mode() == gin.ReleaseMode || strings.EqualFold(strings.TrimSpace(os.Getenv("ENV")), "production")
}

// NewMediaRepositoryChecked validates storage configuration and connectivity without silent fallback.
func NewMediaRepositoryChecked(ctx context.Context, db database.Database) (*mediaRepository, error) {
	driverName := storage.ActiveDriverName()
	drv, err := storage.ValidateFromEnv(ctx)
	if err != nil {
		return nil, err
	}
	return &mediaRepository{
		DB:         db,
		Storage:    drv,
		DriverName: driverName,
	}, nil
}

func NewMediaRepository(db database.Database) *mediaRepository {
	driverName := storage.ActiveDriverName()
	drv, err := storage.NewFromEnv()
	if err != nil {
		// SEC-13: Never silently fall back to local filesystem in release/production mode
		// when STORAGE_DRIVER explicitly selects an external object store (s3/r2/minio) or invalid driver.
		if isReleaseOrProductionMode() && driverName != "filesystem" {
			return &mediaRepository{
				DB:         db,
				Storage:    nil,
				DriverName: driverName,
				InitErr:    err,
			}
		}
		drv = storage.NewFilesystem("data/uploads")
		driverName = "filesystem"
	}
	return &mediaRepository{
		DB:         db,
		Storage:    drv,
		DriverName: driverName,
	}
}

func (r *mediaRepository) storageDriver() (storage.Driver, error) {
	if r.InitErr != nil {
		return nil, r.InitErr
	}
	if r.Storage != nil {
		return r.Storage, nil
	}
	if isReleaseOrProductionMode() && strings.TrimSpace(r.DriverName) != "" && r.DriverName != "filesystem" {
		return nil, fmt.Errorf("object storage driver %q is not initialized", r.DriverName)
	}
	return storage.NewFilesystem("data/uploads"), nil
}

func (r *mediaRepository) driverName() string {
	if strings.TrimSpace(r.DriverName) != "" {
		return strings.TrimSpace(r.DriverName)
	}
	return storage.ActiveDriverName()
}

func isAllowedMediaScope(scope string) bool {
	switch scope {
	case models.MediaScopeSchoolLogo,
		models.MediaScopeSchoolStamp,
		models.MediaScopeHeadmasterSign,
		models.MediaScopeCoverDocx,
		models.MediaScopeStudentPhoto,
		models.MediaScopeUserAvatar,
		models.MediaScopeEvidence,
		models.MediaScopeLMSMaterial,
		models.MediaScopeAssignment,
		models.MediaScopeCBTQuestion:
		return true
	default:
		return false
	}
}

func canUploadMediaScope(role, scope string) bool {
	role = strings.ToLower(strings.TrimSpace(role))
	if auth.IsAdminLike(role) {
		return true
	}
	switch scope {
	case models.MediaScopeSchoolLogo, models.MediaScopeSchoolStamp, models.MediaScopeHeadmasterSign, models.MediaScopeCoverDocx:
		return false
	case models.MediaScopeStudentPhoto:
		return role == auth.RoleWaliKelas || role == auth.LegacyRoleGuru
	case models.MediaScopeUserAvatar:
		return auth.IsValidRole(role) || role == auth.LegacyRoleGuru
	case models.MediaScopeEvidence, models.MediaScopeLMSMaterial, models.MediaScopeCBTQuestion:
		return auth.IsTeacherRole(role)
	case models.MediaScopeAssignment:
		return auth.IsTeacherRole(role) || role == auth.RoleSiswa
	default:
		return false
	}
}

// detectAndValidateMedia validates file extension, magic bytes, and size limits.
// Strictly rejects .svg, .html, .js, executables, and disguised files (HTTP 415).
func detectAndValidateMedia(filename string, raw []byte) (canonicalExt string, canonicalMIME string, httpStatus int, errMsg string) {
	if len(raw) == 0 {
		return "", "", http.StatusBadRequest, "uploaded file is empty"
	}

	ext := strings.ToLower(strings.TrimSpace(filepath.Ext(filename)))
	// Explicit blocklist for active/script/vector/executable extensions
	switch ext {
	case ".svg", ".svgz", ".html", ".htm", ".xhtml", ".js", ".mjs", ".cjs", ".css", ".xml", ".php", ".sh", ".exe", ".dll", ".bat", ".cmd", ".ps1", ".msi":
		return "", "", http.StatusUnsupportedMediaType, fmt.Sprintf("file type %s is not allowed", ext)
	}

	// Quick content check to reject embedded HTML/SVG/JS payloads regardless of extension
	headLen := len(raw)
	if headLen > 512 {
		headLen = 512
	}
	detected := http.DetectContentType(raw[:headLen])
	headLower := strings.ToLower(string(bytes.TrimSpace(raw[:headLen])))
	if strings.Contains(headLower, "<svg") || strings.Contains(headLower, "<html") || strings.Contains(headLower, "<!doctype html") || strings.Contains(headLower, "<script") {
		return "", "", http.StatusUnsupportedMediaType, "disguised markup or script content is not allowed"
	}

	switch ext {
	case ".jpg", ".jpeg":
		if len(raw) > mediaMaxImageBytes {
			return "", "", http.StatusRequestEntityTooLarge, "image file exceeds maximum size of 5 MB"
		}
		if len(raw) < 3 || raw[0] != 0xFF || raw[1] != 0xD8 || raw[2] != 0xFF || detected != "image/jpeg" {
			return "", "", http.StatusUnsupportedMediaType, "file magic bytes do not match JPEG image"
		}
		return ".jpg", "image/jpeg", 0, ""

	case ".png":
		if len(raw) > mediaMaxImageBytes {
			return "", "", http.StatusRequestEntityTooLarge, "image file exceeds maximum size of 5 MB"
		}
		pngSig := []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}
		if len(raw) < 8 || !bytes.Equal(raw[:8], pngSig) || detected != "image/png" {
			return "", "", http.StatusUnsupportedMediaType, "file magic bytes do not match PNG image"
		}
		return ".png", "image/png", 0, ""

	case ".webp":
		if len(raw) > mediaMaxImageBytes {
			return "", "", http.StatusRequestEntityTooLarge, "image file exceeds maximum size of 5 MB"
		}
		if len(raw) < 12 || !bytes.Equal(raw[:4], []byte("RIFF")) || !bytes.Equal(raw[8:12], []byte("WEBP")) || detected != "image/webp" {
			return "", "", http.StatusUnsupportedMediaType, "file magic bytes do not match WEBP image"
		}
		return ".webp", "image/webp", 0, ""

	case ".pdf":
		if len(raw) > mediaMaxDocBytes {
			return "", "", http.StatusRequestEntityTooLarge, "document file exceeds maximum size of 10 MB"
		}
		if len(raw) < 5 || !bytes.Equal(raw[:5], []byte("%PDF-")) {
			return "", "", http.StatusUnsupportedMediaType, "file magic bytes do not match PDF document"
		}
		return ".pdf", "application/pdf", 0, ""

	case ".docx":
		if len(raw) > mediaMaxDocBytes {
			return "", "", http.StatusRequestEntityTooLarge, "document file exceeds maximum size of 10 MB"
		}
		if len(raw) < 4 || raw[0] != 0x50 || raw[1] != 0x4B || raw[2] != 0x03 || raw[3] != 0x04 {
			return "", "", http.StatusUnsupportedMediaType, "file magic bytes do not match DOCX document"
		}
		zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
		if err != nil {
			return "", "", http.StatusUnsupportedMediaType, "invalid DOCX archive"
		}
		hasContentTypes := false
		hasWordDoc := false
		for _, f := range zr.File {
			if f.Name == "[Content_Types].xml" {
				hasContentTypes = true
			}
			if strings.HasPrefix(f.Name, "word/") {
				hasWordDoc = true
			}
		}
		if !hasContentTypes || !hasWordDoc {
			return "", "", http.StatusUnsupportedMediaType, "archive does not contain a valid DOCX structure"
		}
		return ".docx", "application/vnd.openxmlformats-officedocument.wordprocessingml.document", 0, ""

	default:
		return "", "", http.StatusUnsupportedMediaType, "unsupported file extension (allowed: .jpg, .jpeg, .png, .webp, .pdf, .docx)"
	}
}

func sanitizeOriginalFilename(name string) string {
	base := filepath.Base(strings.TrimSpace(name))
	base = strings.ReplaceAll(base, "\x00", "")
	base = strings.ReplaceAll(base, "\"", "")
	base = strings.ReplaceAll(base, "\r", "")
	base = strings.ReplaceAll(base, "\n", "")
	if base == "" || base == "." || base == "/" {
		return "file"
	}
	if len(base) > 200 {
		base = base[:200]
	}
	return base
}

func (r *mediaRepository) Upload(c *gin.Context) {
	ctxDB := requestDB(r.DB, c)
	actor, ok := resolveActor(ctxDB, c)
	if !ok {
		return
	}

	schoolID, _, ok := resolveWriteSchoolID(c, postFormPtr(c, "school_id"))
	if !ok {
		return
	}

	scope := strings.ToLower(strings.TrimSpace(c.PostForm("scope")))
	if !isAllowedMediaScope(scope) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid or missing media scope"})
		return
	}
	if !canUploadMediaScope(actor.Role, scope) {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden for this media scope"})
		return
	}
	// F2-SEC-01: Token-session students may upload ONLY assignment_submission files.
	if (strings.TrimSpace(actor.TokenScope) != "" || strings.TrimSpace(actor.SessionID) != "") && scope != models.MediaScopeAssignment {
		c.JSON(http.StatusForbidden, gin.H{"error": "token sesi siswa hanya diperbolehkan mengunggah lampiran tugas"})
		return
	}

	ownerType := strings.ToLower(strings.TrimSpace(c.PostForm("owner_entity_type")))
	ownerID := normalizeOptionalID(postFormPtr(c, "owner_entity_id"))
	// F2-SEC-09: Reject unknown owner_entity_type on direct upload.
	switch ownerType {
	case "", "student", "class", "user":
	default:
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid owner_entity_type (allowed: student, class, user)"})
		return
	}
	// For siswa uploading assignment_submission files, enforce ownership to their own student_id.
	if actor.Role == auth.RoleSiswa && scope == models.MediaScopeAssignment {
		ownStudentID, sErr := resolveActorStudentID(ctxDB, actor)
		if sErr != nil || ownStudentID == "" {
			c.JSON(http.StatusForbidden, gin.H{"error": "student identity could not be verified"})
			return
		}
		if ownerType == "" && ownerID == nil {
			ownerType = "student"
			ownerID = &ownStudentID
		} else if ownerType != "student" || ownerID == nil || strings.TrimSpace(*ownerID) != ownStudentID {
			c.JSON(http.StatusForbidden, gin.H{"error": "siswa may only upload assignment files for themselves"})
			return
		}
	}
	if ownerID != nil {
		if !isValidUUID(*ownerID) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid owner_entity_id"})
			return
		}
		switch ownerType {
		case "student":
			if !auth.IsAdminLike(actor.Role) {
				allowed, err := CanAccessStudent(ctxDB, actor, *ownerID)
				if err != nil || !allowed {
					c.JSON(http.StatusForbidden, gin.H{"error": "forbidden owner_entity_id"})
					return
				}
			}
		case "class":
			if !auth.IsAdminLike(actor.Role) {
				allowed, err := CanAccessClass(ctxDB, actor, *ownerID)
				if err != nil || !allowed {
					c.JSON(http.StatusForbidden, gin.H{"error": "forbidden owner_entity_id"})
					return
				}
			}
		case "user":
			if !auth.IsAdminLike(actor.Role) && *ownerID != actor.UserID {
				c.JSON(http.StatusForbidden, gin.H{"error": "cannot upload media for another user"})
				return
			}
		default:
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid owner_entity_type (allowed: student, class, user)"})
			return
		}
	}

	fileHeader, err := c.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "multipart field 'file' is required"})
		return
	}
	if fileHeader.Size > mediaMaxDocBytes+1 {
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "file exceeds maximum allowed size"})
		return
	}

	f, err := fileHeader.Open()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "failed to read uploaded file"})
		return
	}
	defer f.Close()

	// Cap read at mediaMaxDocBytes+1 bytes to prevent memory exhaustion
	raw, err := io.ReadAll(io.LimitReader(f, mediaMaxDocBytes+1))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "failed to read uploaded file"})
		return
	}
	if int64(len(raw)) > mediaMaxDocBytes {
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "file exceeds maximum allowed size of 10 MB"})
		return
	}

	canonicalExt, canonicalMIME, errStatus, errMsg := detectAndValidateMedia(fileHeader.Filename, raw)
	if errStatus != 0 {
		c.JSON(errStatus, gin.H{"error": errMsg})
		return
	}
	if scope == models.MediaScopeCBTQuestion {
		switch canonicalMIME {
		case "image/jpeg", "image/png", "image/webp":
		default:
			c.JSON(http.StatusUnsupportedMediaType, gin.H{"error": "cbt_question_media only allows JPEG, PNG, or WEBP images"})
			return
		}
	}

	sum := sha256.Sum256(raw)
	hashHex := hex.EncodeToString(sum[:])

	objectID := uuid.NewString()
	objectKey := fmt.Sprintf("%s/%s/%s%s", strings.TrimSpace(*schoolID), scope, objectID, canonicalExt)

	drv, drvErr := r.storageDriver()
	if drvErr != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "object storage unavailable"})
		return
	}

	if err := drv.Put(c.Request.Context(), objectKey, bytes.NewReader(raw), int64(len(raw)), canonicalMIME); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to store media object"})
		return
	}

	var uploaderID *string
	if isValidUUID(actor.UserID) {
		uid := actor.UserID
		uploaderID = &uid
	}

	obj := models.MediaObject{
		UUIDPrimaryKey:  models.UUIDPrimaryKey{ID: objectID},
		SchoolID:        strings.TrimSpace(*schoolID),
		UploaderUserID:  uploaderID,
		Scope:           scope,
		OwnerEntityType: ownerType,
		OwnerEntityID:   ownerID,
		StorageDriver:   r.driverName(),
		ObjectKey:       objectKey,
		OriginalName:    sanitizeOriginalFilename(fileHeader.Filename),
		MimeType:        canonicalMIME,
		SizeBytes:       int64(len(raw)),
		SHA256:          hashHex,
	}

	if err := ctxDB.Transaction(func(tx database.Database) error {
		if err := tx.Create(&obj).Error; err != nil {
			return err
		}
		return writeAuditLogChecked(tx, c, models.AuditLog{
			SchoolID:   schoolID,
			Action:     "media_uploaded",
			EntityType: "media_object",
			EntityID:   obj.ID,
			AfterJSON: auditJSON(map[string]any{
				"id":                obj.ID,
				"scope":             obj.Scope,
				"owner_entity_type": obj.OwnerEntityType,
				"owner_entity_id":   obj.OwnerEntityID,
				"mime_type":         obj.MimeType,
				"size_bytes":        obj.SizeBytes,
				"sha256":            obj.SHA256,
				"storage_driver":    obj.StorageDriver,
			}),
		})
	}); err != nil {
		_ = drv.Delete(context.WithoutCancel(c.Request.Context()), objectKey)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to save media metadata"})
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"data":       obj,
		"stream_url": "/api/v1/media/" + obj.ID + "/stream",
	})
}

func (r *mediaRepository) loadAuthorizedMedia(c *gin.Context) (*models.MediaObject, bool) {
	ctxDB := requestDB(r.DB, c)
	actor, ok := resolveActor(ctxDB, c)
	if !ok {
		return nil, false
	}

	id := strings.TrimSpace(c.Param("id"))
	if !isValidUUID(id) {
		c.JSON(http.StatusNotFound, gin.H{"error": "media not found"})
		return nil, false
	}

	var obj models.MediaObject
	q := ctxDB.Where("id = ?", id)
	if actor.Role != auth.RoleSuperAdmin {
		if actor.SchoolID == nil || strings.TrimSpace(*actor.SchoolID) == "" {
			c.JSON(http.StatusNotFound, gin.H{"error": "media not found"})
			return nil, false
		}
		q = q.Where("school_id = ?", strings.TrimSpace(*actor.SchoolID))
	}
	if err := q.First(&obj).Error(); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "media not found"})
			return nil, false
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load media"})
		return nil, false
	}

	if !canAccessMediaObject(ctxDB, actor, obj) {
		c.JSON(http.StatusNotFound, gin.H{"error": "media not found"})
		return nil, false
	}
	return &obj, true
}

func canAccessMediaObject(db database.Database, actor ActorContext, obj models.MediaObject) bool {
	if auth.IsSchoolOversightRole(actor.Role) {
		return true
	}

	// F3-SEC-01: Strict cbt_exam token-session media isolation.
	// Allow ONLY school_logo OR cbt_question_media bound to a question in actor.TargetEntityID exam.
	if strings.EqualFold(strings.TrimSpace(actor.TokenScope), models.SessionTypeCBTExam) {
		if obj.Scope == models.MediaScopeSchoolLogo {
			return true
		}
		if obj.Scope == models.MediaScopeCBTQuestion &&
			strings.EqualFold(strings.TrimSpace(obj.OwnerEntityType), "cbt_question") &&
			obj.OwnerEntityID != nil && strings.TrimSpace(*obj.OwnerEntityID) != "" &&
			strings.TrimSpace(actor.TargetEntityID) != "" {
			var eq models.CBTExamQuestion
			if err := db.Where(
				"school_id = ? AND exam_id = ? AND question_id = ?",
				obj.SchoolID,
				strings.TrimSpace(actor.TargetEntityID),
				strings.TrimSpace(*obj.OwnerEntityID),
			).First(&eq).Error(); err == nil && eq.ID != "" {
				return true
			}
		}
		return false
	}

	// School logo is readable by any authenticated member of the same school.
	// Sensitive signing/template assets (school_stamp, headmaster_sign, cover_docx)
	// are restricted to super_admin, admin, kepsek (above) and wali_kelas.
	switch obj.Scope {
	case models.MediaScopeSchoolLogo:
		return true
	case models.MediaScopeSchoolStamp, models.MediaScopeHeadmasterSign, models.MediaScopeCoverDocx:
		return actor.Role == auth.RoleWaliKelas
	case models.MediaScopeReportExport, models.MediaScopeLegerExport:
		// System-generated export artifacts must always be bound to a background_job
		// and are strictly accessible only to oversight roles (above) or the job creator.
		if strings.ToLower(strings.TrimSpace(obj.OwnerEntityType)) != "background_job" || obj.OwnerEntityID == nil || strings.TrimSpace(*obj.OwnerEntityID) == "" {
			return false
		}
	}

	// Object-level ownership enforcement
	if obj.OwnerEntityID != nil && strings.TrimSpace(*obj.OwnerEntityID) != "" {
		ownerID := strings.TrimSpace(*obj.OwnerEntityID)
		switch strings.ToLower(strings.TrimSpace(obj.OwnerEntityType)) {
		case "student":
			// Unbound assignment_submission media owned by "student" is accessible ONLY by that student,
			// their linked parent, or the uploader (prevents cross-subject teachers snooping draft files).
			if obj.Scope == models.MediaScopeAssignment {
				if actor.Role == auth.RoleSiswa {
					ownID, err := resolveActorStudentID(db, actor)
					return err == nil && ownID != "" && ownID == ownerID
				}
				if actor.Role == auth.RoleOrangTua {
					allowed, err := CanAccessStudent(db, actor, ownerID)
					return err == nil && allowed
				}
				if obj.UploaderUserID != nil && actor.UserID != "" && strings.TrimSpace(*obj.UploaderUserID) == actor.UserID {
					return true
				}
				return false
			}
			allowed, err := CanAccessStudent(db, actor, ownerID)
			return err == nil && allowed
		case "class":
			allowed, err := CanAccessClass(db, actor, ownerID)
			return err == nil && allowed
		case "user":
			return actor.UserID != "" && ownerID == actor.UserID
		case "lms_material":
			var mat models.LMSMaterial
			if err := db.Where("id = ? AND school_id = ?", ownerID, obj.SchoolID).First(&mat).Error(); err != nil {
				return false
			}
			allowed, _, err := CanAccessTeachingAssignment(db, actor, mat.TeachingAssignmentID)
			if err != nil || !allowed {
				return false
			}
			if actor.Role == auth.RoleSiswa || actor.Role == auth.RoleOrangTua {
				return mat.IsVisibleToLearners(time.Now().UTC()) && isMaterialParentModulePublished(db, mat)
			}
			return true
		case "lms_announcement":
			var ann models.LMSAnnouncement
			if err := db.Where("id = ? AND school_id = ?", ownerID, obj.SchoolID).First(&ann).Error(); err != nil {
				return false
			}
			allowed, _, err := CanAccessTeachingAssignment(db, actor, ann.TeachingAssignmentID)
			return err == nil && allowed
		case "lms_assignment":
			var asgn models.LMSAssignment
			if err := db.Where("id = ? AND school_id = ?", ownerID, obj.SchoolID).First(&asgn).Error(); err != nil {
				return false
			}
			allowed, _, err := CanAccessTeachingAssignment(db, actor, asgn.TeachingAssignmentID)
			if err != nil || !allowed {
				return false
			}
			if actor.Role == auth.RoleSiswa || actor.Role == auth.RoleOrangTua {
				return asgn.Status != models.LMSAssignmentStatusDraft
			}
			return true
		case "assignment_submission":
			return canAccessAssignmentSubmissionByID(db, actor, obj.SchoolID, ownerID)
		case "background_job":
			// Oversight roles (super_admin/admin/kepsek) already returned true above.
			// Students and parents may never download bulk school/class exports.
			if actor.UserID == "" || actor.Role == auth.RoleSiswa || actor.Role == auth.RoleOrangTua {
				return false
			}
			var job models.BackgroundJob
			if err := db.Where("id = ? AND school_id = ?", ownerID, obj.SchoolID).First(&job).Error(); err != nil {
				return false
			}
			return strings.TrimSpace(job.CreatedByUserID) == actor.UserID
		case "cbt_question":
			if auth.IsTeacherRole(actor.Role) {
				return true
			}
			if actor.Role == auth.RoleSiswa || actor.Role == auth.RoleOrangTua {
				now := cbtNow().UTC()
				var eqs []models.CBTExamQuestion
				if err := db.Model(&models.CBTExamQuestion{}).
					Where("school_id = ? AND question_id = ?", obj.SchoolID, ownerID).
					Find(&eqs).Error; err != nil || len(eqs) == 0 {
					return false
				}
				for _, eq := range eqs {
					var exam models.CBTExam
					if err := db.Where("id = ? AND school_id = ?", eq.ExamID, obj.SchoolID).First(&exam).Error(); err != nil {
						continue
					}
					if exam.Status != models.CBTExamStatusPublished && exam.Status != models.CBTExamStatusClosed {
						continue
					}
					// F3-AUD-05: Block pre-open access to cbt_question_media for siswa/orang_tua.
					if exam.Status == models.CBTExamStatusPublished && now.Before(exam.OpensAt) {
						continue
					}
					// F3-AUD-05: During active exam window of token-gated exams, require cbt_exam session token.
					if exam.RequireSessionToken && exam.Status == models.CBTExamStatusPublished && !now.After(exam.ClosesAt) {
						continue
					}
					if allowed, _, err := CanAccessTeachingAssignment(db, actor, exam.TeachingAssignmentID); err == nil && allowed {
						return true
					}
				}
			}
			return false
		}
	}

	// Fallback: uploader may access own unowned object; otherwise fail closed.
	if obj.UploaderUserID != nil && actor.UserID != "" && strings.TrimSpace(*obj.UploaderUserID) == actor.UserID {
		return true
	}
	return false
}

// canAccessAssignmentSubmissionByID enforces strict anti-IDOR for assignment submissions and their attachments:
// - super_admin / admin / kepsek: allowed within school
// - siswa: strictly own submission only (never classmates)
// - orang_tua: strictly linked child's submission only
// - guru_mapel: strictly active teacher of the assignment's teaching_assignment (other subjects in same class denied)
// - wali_kelas: homeroom teacher of class OR teacher of the assignment's teaching_assignment
func canAccessAssignmentSubmissionByID(db database.Database, actor ActorContext, schoolID, submissionID string) bool {
	if db == nil || strings.TrimSpace(submissionID) == "" {
		return false
	}
	var sub models.LMSAssignmentSubmission
	q := db.Where("id = ?", strings.TrimSpace(submissionID))
	if strings.TrimSpace(schoolID) != "" {
		q = q.Where("school_id = ?", strings.TrimSpace(schoolID))
	}
	if err := q.First(&sub).Error(); err != nil {
		return false
	}
	return canAccessAssignmentSubmission(db, actor, sub)
}

func canAccessAssignmentSubmission(db database.Database, actor ActorContext, sub models.LMSAssignmentSubmission) bool {
	role := strings.ToLower(strings.TrimSpace(actor.Role))
	if role != auth.RoleSuperAdmin {
		if actor.SchoolID == nil || strings.TrimSpace(*actor.SchoolID) != strings.TrimSpace(sub.SchoolID) {
			return false
		}
	}
	if auth.IsSchoolOversightRole(role) {
		return true
	}
	switch role {
	case auth.RoleSiswa:
		ownID, err := resolveActorStudentID(db, actor)
		if err != nil || ownID == "" || ownID != strings.TrimSpace(sub.StudentID) {
			return false
		}
		// If student uses a session token locked to a specific TA, verify assignment's TA matches.
		if strings.TrimSpace(actor.SessionID) != "" {
			var asgn models.LMSAssignment
			if err := db.Where("id = ? AND school_id = ?", sub.AssignmentID, sub.SchoolID).First(&asgn).Error(); err != nil {
				return false
			}
			allowed, _, err := CanAccessTeachingAssignment(db, actor, asgn.TeachingAssignmentID)
			return err == nil && allowed
		}
		return true
	case auth.RoleOrangTua:
		allowed, err := CanAccessStudent(db, actor, sub.StudentID)
		return err == nil && allowed
	case auth.RoleGuruMapel, auth.RoleWaliKelas, auth.LegacyRoleGuru:
		var asgn models.LMSAssignment
		if err := db.Where("id = ? AND school_id = ?", sub.AssignmentID, sub.SchoolID).First(&asgn).Error(); err != nil {
			return false
		}
		allowed, _, err := CanManageTeachingAssignment(db, actor, asgn.TeachingAssignmentID)
		return err == nil && allowed
	default:
		return false
	}
}

func (r *mediaRepository) Stream(c *gin.Context) {
	obj, ok := r.loadAuthorizedMedia(c)
	if !ok {
		return
	}

	drv, drvErr := r.storageDriver()
	if drvErr != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "object storage unavailable"})
		return
	}

	reader, err := drv.Open(c.Request.Context(), obj.ObjectKey)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "media file not found"})
		return
	}
	defer reader.Close()

	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Cache-Control", "private, max-age=300")
	disposition := "attachment"
	switch obj.Scope {
	case models.MediaScopeLMSMaterial, models.MediaScopeAssignment, models.MediaScopeCoverDocx, models.MediaScopeReportExport, models.MediaScopeLegerExport:
		disposition = "attachment"
	default:
		switch strings.ToLower(strings.TrimSpace(obj.MimeType)) {
		case "image/jpeg", "image/png", "image/webp":
			disposition = "inline"
		}
	}
	c.Header("Content-Disposition", fmt.Sprintf("%s; filename=%q", disposition, sanitizeOriginalFilename(obj.OriginalName)))
	c.DataFromReader(http.StatusOK, obj.SizeBytes, obj.MimeType, reader, nil)
}

func (r *mediaRepository) Presign(c *gin.Context) {
	obj, ok := r.loadAuthorizedMedia(c)
	if !ok {
		return
	}

	ttlSec := mediaMaxPresignSec
	if rawTTL := strings.TrimSpace(c.Query("ttl")); rawTTL != "" {
		if parsed, err := strconv.Atoi(rawTTL); err == nil {
			if parsed < mediaMinPresignSec {
				parsed = mediaMinPresignSec
			}
			if parsed > mediaMaxPresignSec {
				parsed = mediaMaxPresignSec
			}
			ttlSec = parsed
		}
	}

	if r.driverName() == "filesystem" {
		c.JSON(http.StatusOK, gin.H{
			"data": gin.H{
				"id":         obj.ID,
				"driver":     "filesystem",
				"stream_url": "/api/v1/media/" + obj.ID + "/stream",
				"expires_in": ttlSec,
			},
		})
		return
	}

	drv, drvErr := r.storageDriver()
	if drvErr != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "object storage unavailable"})
		return
	}

	presignedURL, err := drv.PresignedGetURL(c.Request.Context(), obj.ObjectKey, time.Duration(ttlSec)*time.Second)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{
			"data": gin.H{
				"id":         obj.ID,
				"driver":     r.driverName(),
				"stream_url": "/api/v1/media/" + obj.ID + "/stream",
				"expires_in": ttlSec,
			},
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"data": gin.H{
			"id":         obj.ID,
			"driver":     r.driverName(),
			"url":        presignedURL,
			"expires_in": ttlSec,
		},
	})
}
