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
}

func NewMediaRepository(db database.Database) *mediaRepository {
	drv, err := storage.NewFromEnv()
	driverName := storage.ActiveDriverName()
	if err != nil {
		drv = storage.NewFilesystem("data/uploads")
		driverName = "filesystem"
	}
	return &mediaRepository{
		DB:         db,
		Storage:    drv,
		DriverName: driverName,
	}
}

func (r *mediaRepository) storageDriver() storage.Driver {
	if r.Storage != nil {
		return r.Storage
	}
	return storage.NewFilesystem("data/uploads")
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
		models.MediaScopeAssignment:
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
	case models.MediaScopeEvidence, models.MediaScopeLMSMaterial:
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

	ownerType := strings.ToLower(strings.TrimSpace(c.PostForm("owner_entity_type")))
	ownerID := normalizeOptionalID(postFormPtr(c, "owner_entity_id"))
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

	sum := sha256.Sum256(raw)
	hashHex := hex.EncodeToString(sum[:])

	objectID := uuid.NewString()
	objectKey := fmt.Sprintf("%s/%s/%s%s", strings.TrimSpace(*schoolID), scope, objectID, canonicalExt)

	if err := r.storageDriver().Put(c.Request.Context(), objectKey, bytes.NewReader(raw), int64(len(raw)), canonicalMIME); err != nil {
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
		_ = r.storageDriver().Delete(context.WithoutCancel(c.Request.Context()), objectKey)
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

	// School logo is readable by any authenticated member of the same school.
	// Sensitive signing/template assets (school_stamp, headmaster_sign, cover_docx)
	// are restricted to super_admin, admin, kepsek (above) and wali_kelas.
	switch obj.Scope {
	case models.MediaScopeSchoolLogo:
		return true
	case models.MediaScopeSchoolStamp, models.MediaScopeHeadmasterSign, models.MediaScopeCoverDocx:
		return actor.Role == auth.RoleWaliKelas
	}

	// Object-level ownership enforcement
	if obj.OwnerEntityID != nil && strings.TrimSpace(*obj.OwnerEntityID) != "" {
		ownerID := strings.TrimSpace(*obj.OwnerEntityID)
		switch strings.ToLower(strings.TrimSpace(obj.OwnerEntityType)) {
		case "student":
			allowed, err := CanAccessStudent(db, actor, ownerID)
			return err == nil && allowed
		case "class":
			allowed, err := CanAccessClass(db, actor, ownerID)
			return err == nil && allowed
		case "user":
			return actor.UserID != "" && ownerID == actor.UserID
		}
	}

	// Fallback: uploader may access own unowned object; otherwise fail closed.
	if obj.UploaderUserID != nil && actor.UserID != "" && strings.TrimSpace(*obj.UploaderUserID) == actor.UserID {
		return true
	}
	return false
}

func (r *mediaRepository) Stream(c *gin.Context) {
	obj, ok := r.loadAuthorizedMedia(c)
	if !ok {
		return
	}

	reader, err := r.storageDriver().Open(c.Request.Context(), obj.ObjectKey)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "media file not found"})
		return
	}
	defer reader.Close()

	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Cache-Control", "private, max-age=300")
	disposition := "attachment"
	switch obj.Scope {
	case models.MediaScopeLMSMaterial, models.MediaScopeAssignment, models.MediaScopeCoverDocx:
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

	presignedURL, err := r.storageDriver().PresignedGetURL(c.Request.Context(), obj.ObjectKey, time.Duration(ttlSec)*time.Second)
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
