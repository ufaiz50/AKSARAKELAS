package api

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"golang-rest-api-template/pkg/auth"
	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/models"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm/clause"
)

const (
	refreshGraceWindow        = 15 * time.Second
	refreshUncheckedTTL       = 24 * time.Hour
	refreshUncheckedCookieMax = 86400
	refreshSlidingTTL         = 7 * 24 * time.Hour
	refreshWebMaxTTL          = 14 * 24 * time.Hour
	refreshMobileMaxTTL       = 30 * 24 * time.Hour
)

var refreshNow = time.Now

type UserRepository interface {
	LoginHandler(c *gin.Context)
	RefreshTokenHandler(c *gin.Context)
	LogoutHandler(c *gin.Context)
	LogoutAllHandler(c *gin.Context)
	RegisterHandler(c *gin.Context)
	MeHandler(c *gin.Context)
	UpdateMeHandler(c *gin.Context)
	ListTeachers(c *gin.Context)
	UpdateTeacher(c *gin.Context)
	DeleteTeacher(c *gin.Context)
	ImpersonateTeacher(c *gin.Context)
}

// bookRepository holds shared resources like database and Redis client
type userRepository struct {
	DB  database.Database
	Ctx *context.Context
}

func NewUserRepository(db database.Database, ctx *context.Context) *userRepository {
	return &userRepository{
		DB:  db,
		Ctx: ctx,
	}
}

func refreshCookieOptions() (maxAge int, secure bool, sameSite http.SameSite) {
	maxAge = int(refreshSlidingTTL.Seconds())
	secure = os.Getenv("COOKIE_SECURE") == "true"
	sameSite = http.SameSiteLaxMode
	if os.Getenv("COOKIE_SAMESITE") == "none" {
		sameSite = http.SameSiteNoneMode
	}
	return
}

func setRefreshCookie(c *gin.Context, token string, maxAge int) {
	if maxAge < 1 {
		maxAge = 1
	}
	_, secure, sameSite := refreshCookieOptions()
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     "refresh_token",
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   secure,
		SameSite: sameSite,
		MaxAge:   maxAge,
	})
}

func clearRefreshCookie(c *gin.Context) {
	_, secure, sameSite := refreshCookieOptions()
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     "refresh_token",
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   secure,
		SameSite: sameSite,
		MaxAge:   -1,
	})
}

func computeRefreshPolicy(now time.Time, rememberMe bool, clientType string) (expiresAt, absoluteExpiresAt time.Time, cookieMaxAge int) {
	if !rememberMe {
		abs := now.Add(refreshUncheckedTTL)
		return abs, abs, refreshUncheckedCookieMax
	}
	if clientType == models.RefreshClientMobile {
		return now.Add(refreshSlidingTTL), now.Add(refreshMobileMaxTTL), 0
	}
	exp := now.Add(refreshSlidingTTL)
	abs := now.Add(refreshWebMaxTTL)
	return exp, abs, int(exp.Sub(now).Seconds())
}

func computeNextRefreshExpiry(now time.Time, rememberMe bool, absoluteExpiresAt time.Time) (nextExp time.Time, cookieMaxAge int) {
	if !rememberMe {
		nextExp = absoluteExpiresAt
	} else {
		candidate := now.Add(refreshSlidingTTL)
		if candidate.Before(absoluteExpiresAt) {
			nextExp = candidate
		} else {
			nextExp = absoluteExpiresAt
		}
	}
	secs := int(nextExp.Sub(now).Seconds())
	if secs < 1 {
		secs = 1
	}
	return nextExp, secs
}

func extractClientMetadata(c *gin.Context) (*string, *string) {
	if c == nil || c.Request == nil {
		return nil, nil
	}
	var ipPtr, uaPtr *string
	if ip := strings.TrimSpace(c.ClientIP()); ip != "" {
		if len(ip) > 64 {
			ip = ip[:64]
		}
		ipPtr = &ip
	}
	if ua := strings.TrimSpace(c.GetHeader("User-Agent")); ua != "" {
		if len(ua) > 255 {
			ua = ua[:255]
		}
		uaPtr = &ua
	}
	return ipPtr, uaPtr
}

func callerUsernameFromContext(c *gin.Context) string {
	if val, exists := c.Get("username"); exists {
		if s, ok := val.(string); ok && strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	if claimsAny, exists := c.Get("user"); exists {
		if claims, ok := claimsAny.(map[string]any); ok {
			if s, _ := claims["username"].(string); strings.TrimSpace(s) != "" {
				return strings.TrimSpace(s)
			}
		}
	}
	return ""
}

func callerSchoolContext(c *gin.Context) (*string, bool) {
	if val, exists := c.Get("school_id"); exists {
		schoolID, _ := tenantContext(c)
		if schoolID != nil {
			trimmed := strings.TrimSpace(*schoolID)
			if trimmed == "" {
				return nil, true
			}
			return &trimmed, true
		}
		if sidStr, ok := val.(string); ok {
			trimmed := strings.TrimSpace(sidStr)
			if trimmed == "" {
				return nil, true
			}
			return &trimmed, true
		}
		return nil, true
	}
	if claimsAny, exists := c.Get("user"); exists {
		if claims, ok := claimsAny.(map[string]any); ok {
			if val, hasKey := claims["school_id"]; hasKey {
				if sid, ok := val.(*string); ok && sid != nil {
					trimmed := strings.TrimSpace(*sid)
					if trimmed == "" {
						return nil, true
					}
					return &trimmed, true
				}
				if sidStr, ok := val.(string); ok {
					trimmed := strings.TrimSpace(sidStr)
					if trimmed == "" {
						return nil, true
					}
					return &trimmed, true
				}
				return nil, true
			}
		}
	}
	return nil, false
}

func callerUserIDFromContext(c *gin.Context) string {
	if val, exists := c.Get("user_id"); exists {
		if s, ok := val.(string); ok && strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	if claimsAny, exists := c.Get("user"); exists {
		if claims, ok := claimsAny.(map[string]any); ok {
			if s, _ := claims["user_id"].(string); strings.TrimSpace(s) != "" {
				return strings.TrimSpace(s)
			}
		}
	}
	return ""
}

func callerImpersonatedBy(c *gin.Context) string {
	if val, exists := c.Get("impersonated_by"); exists {
		if s, ok := val.(string); ok && strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	if claimsAny, exists := c.Get("user"); exists {
		if claims, ok := claimsAny.(map[string]any); ok {
			if s, _ := claims["impersonated_by"].(string); strings.TrimSpace(s) != "" {
				return strings.TrimSpace(s)
			}
		}
	}
	return ""
}

func callerTokenScope(c *gin.Context) string {
	if val, exists := c.Get("token_scope"); exists {
		if s, ok := val.(string); ok && strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	if claimsAny, exists := c.Get("user"); exists {
		if claims, ok := claimsAny.(map[string]any); ok {
			if s, _ := claims["token_scope"].(string); strings.TrimSpace(s) != "" {
				return strings.TrimSpace(s)
			}
		}
	}
	return ""
}

func findCallerUser(db database.Database, c *gin.Context, username string) (models.User, error) {
	var user models.User
	schoolID, hasSchool := callerSchoolContext(c)

	if uid := callerUserIDFromContext(c); uid != "" && isValidUUID(uid) {
		q := db.Where("id = ?", uid)
		if hasSchool {
			if schoolID != nil {
				q = q.Where("school_id = ?", *schoolID)
			} else {
				q = q.Where("school_id IS NULL")
			}
		}
		if err := q.First(&user).Error(); err == nil {
			return user, nil
		}
	}

	query := db.Where("LOWER(username) = LOWER(?)", strings.TrimSpace(username))
	if hasSchool {
		if schoolID != nil {
			query = query.Where("school_id = ?", *schoolID)
		} else {
			query = query.Where("school_id IS NULL")
		}
	}
	err := query.First(&user).Error()
	return user, err
}

var (
	reAvatarMediaStream = regexp.MustCompile(`^/api/v1/media/[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}/stream$`)
	reAvatarDataURL     = regexp.MustCompile(`^data:image/(jpeg|png|webp);base64,([A-Za-z0-9+/=\s]+)$`)
	reSchoolLogoDataURL = regexp.MustCompile(`(?i)^data:image/(jpeg|jpg|png|webp);base64,([A-Za-z0-9+/=\s]+)$`)
)

const maxAvatarDecodedBytes = 2 << 20 // 2 MB

// validateSchoolLogoValue enforces F3-AUD-06 on School.Logo and report image URLs:
// allows empty string, private /api/v1/media/<uuid>/stream URL, or base64 data:image/(png|jpeg|jpg|webp)
// verified against file magic bytes and capped at 2 MB decoded. Rejects SVG, javascript:, external URLs, and HTML/script payloads.
func validateSchoolLogoValue(raw string) (int, string) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 0, ""
	}
	if reAvatarMediaStream.MatchString(trimmed) {
		return 0, ""
	}
	m := reSchoolLogoDataURL.FindStringSubmatch(trimmed)
	if len(m) != 3 {
		return http.StatusUnsupportedMediaType, "format logo tidak didukung; hanya PNG, JPEG, WEBP, atau URL media internal yang diperbolehkan"
	}
	declaredType := strings.ToLower(m[1])
	if declaredType == "jpg" {
		declaredType = "jpeg"
	}
	declaredType = "image/" + declaredType
	b64Payload := strings.Join(strings.Fields(m[2]), "")
	if len(b64Payload) > 2_800_000 {
		return http.StatusRequestEntityTooLarge, "logo terlalu besar, maksimal 2 MB"
	}
	decoded, err := base64.StdEncoding.DecodeString(b64Payload)
	if err != nil {
		decoded, err = base64.RawStdEncoding.DecodeString(strings.TrimRight(b64Payload, "="))
		if err != nil {
			return http.StatusUnsupportedMediaType, "logo base64 tidak valid"
		}
	}
	if len(decoded) == 0 {
		return http.StatusUnsupportedMediaType, "logo kosong"
	}
	if len(decoded) > maxAvatarDecodedBytes {
		return http.StatusRequestEntityTooLarge, "logo terlalu besar, maksimal 2 MB"
	}
	headLen := len(decoded)
	if headLen > 512 {
		headLen = 512
	}
	headLower := strings.ToLower(string(bytes.TrimSpace(decoded[:headLen])))
	if strings.Contains(headLower, "<svg") || strings.Contains(headLower, "<html") || strings.Contains(headLower, "<!doctype html") || strings.Contains(headLower, "<script") {
		return http.StatusUnsupportedMediaType, "konten markup atau script tidak diperbolehkan pada logo"
	}
	detected := http.DetectContentType(decoded[:headLen])
	switch declaredType {
	case "image/jpeg":
		if len(decoded) < 3 || decoded[0] != 0xFF || decoded[1] != 0xD8 || decoded[2] != 0xFF || detected != "image/jpeg" {
			return http.StatusUnsupportedMediaType, "magic bytes logo tidak cocok dengan gambar JPEG"
		}
	case "image/png":
		pngSig := []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}
		if len(decoded) < 8 || !bytes.Equal(decoded[:8], pngSig) || detected != "image/png" {
			return http.StatusUnsupportedMediaType, "magic bytes logo tidak cocok dengan gambar PNG"
		}
	case "image/webp":
		if len(decoded) < 12 || !bytes.Equal(decoded[:4], []byte("RIFF")) || !bytes.Equal(decoded[8:12], []byte("WEBP")) || detected != "image/webp" {
			return http.StatusUnsupportedMediaType, "magic bytes logo tidak cocok dengan gambar WEBP"
		}
	default:
		return http.StatusUnsupportedMediaType, "format logo tidak didukung"
	}
	return 0, ""
}

// validateAvatarValue enforces SEC-17 on user profile avatars:
// allows empty string, private /api/v1/media/<uuid>/stream URL, or base64 data:image/(jpeg|png|webp)
// verified against file magic bytes and capped at 2 MB decoded.
func validateAvatarValue(raw string) (int, string) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 0, ""
	}
	if reAvatarMediaStream.MatchString(trimmed) {
		return 0, ""
	}
	m := reAvatarDataURL.FindStringSubmatch(trimmed)
	if len(m) != 3 {
		return http.StatusUnsupportedMediaType, "format avatar tidak didukung; hanya JPEG, PNG, WEBP, atau URL media internal yang diperbolehkan"
	}
	declaredType := "image/" + strings.ToLower(m[1])
	b64Payload := strings.Join(strings.Fields(m[2]), "")
	if len(b64Payload) > 2_800_000 {
		return http.StatusRequestEntityTooLarge, "avatar terlalu besar, maksimal 2 MB"
	}
	decoded, err := base64.StdEncoding.DecodeString(b64Payload)
	if err != nil {
		decoded, err = base64.RawStdEncoding.DecodeString(strings.TrimRight(b64Payload, "="))
		if err != nil {
			return http.StatusUnsupportedMediaType, "avatar base64 tidak valid"
		}
	}
	if len(decoded) == 0 {
		return http.StatusUnsupportedMediaType, "avatar kosong"
	}
	if len(decoded) > maxAvatarDecodedBytes {
		return http.StatusRequestEntityTooLarge, "avatar terlalu besar, maksimal 2 MB"
	}
	headLen := len(decoded)
	if headLen > 512 {
		headLen = 512
	}
	headLower := strings.ToLower(string(bytes.TrimSpace(decoded[:headLen])))
	if strings.Contains(headLower, "<svg") || strings.Contains(headLower, "<html") || strings.Contains(headLower, "<!doctype html") || strings.Contains(headLower, "<script") {
		return http.StatusUnsupportedMediaType, "konten markup atau script tidak diperbolehkan pada avatar"
	}
	detected := http.DetectContentType(decoded[:headLen])
	switch declaredType {
	case "image/jpeg":
		if len(decoded) < 3 || decoded[0] != 0xFF || decoded[1] != 0xD8 || decoded[2] != 0xFF || detected != "image/jpeg" {
			return http.StatusUnsupportedMediaType, "magic bytes avatar tidak cocok dengan gambar JPEG"
		}
	case "image/png":
		pngSig := []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}
		if len(decoded) < 8 || !bytes.Equal(decoded[:8], pngSig) || detected != "image/png" {
			return http.StatusUnsupportedMediaType, "magic bytes avatar tidak cocok dengan gambar PNG"
		}
	case "image/webp":
		if len(decoded) < 12 || !bytes.Equal(decoded[:4], []byte("RIFF")) || !bytes.Equal(decoded[8:12], []byte("WEBP")) || detected != "image/webp" {
			return http.StatusUnsupportedMediaType, "magic bytes avatar tidak cocok dengan gambar WEBP"
		}
	default:
		return http.StatusUnsupportedMediaType, "format avatar tidak didukung"
	}
	return 0, ""
}

func revokeUserRefreshTokens(tx database.Database, userID string, schoolID *string, reason string, now time.Time) (int64, error) {
	whereSQL := "user_id = ? AND school_id IS NULL AND revoked_at IS NULL"
	args := []interface{}{userID}
	if schoolID != nil && strings.TrimSpace(*schoolID) != "" {
		whereSQL = "user_id = ? AND school_id = ? AND revoked_at IS NULL"
		args = append(args, strings.TrimSpace(*schoolID))
	}
	res := updateModelWhere(
		tx,
		&models.RefreshToken{},
		whereSQL,
		args,
		map[string]interface{}{
			"revoked_at":    now,
			"revoke_reason": reason,
			"updated_at":    now,
		},
	)
	if res != nil && res.Error != nil {
		return 0, res.Error
	}
	if res == nil {
		return 0, nil
	}
	return res.RowsAffected, nil
}

func revokeRefreshTokenFamily(tx database.Database, familyID, reason string, now time.Time) (int64, error) {
	res := updateModelWhere(
		tx,
		&models.RefreshToken{},
		"family_id = ? AND revoked_at IS NULL",
		[]interface{}{familyID},
		map[string]interface{}{
			"revoked_at":    now,
			"revoke_reason": reason,
			"updated_at":    now,
		},
	)
	if res != nil && res.Error != nil {
		return 0, res.Error
	}
	if res == nil {
		return 0, nil
	}
	return res.RowsAffected, nil
}

func findRefreshTokenForUpdate(tx database.Database, tokenHash string) (models.RefreshToken, error) {
	var row models.RefreshToken
	if gdb, ok := tx.(*database.GormDatabase); ok && gdb != nil && gdb.DB != nil {
		q := gdb.DB
		if q.Dialector != nil && q.Dialector.Name() == "postgres" {
			q = q.Clauses(clause.Locking{Strength: "UPDATE"})
		}
		err := q.Where("token_hash = ?", tokenHash).First(&row).Error
		return row, err
	}
	err := tx.Where("token_hash = ?", tokenHash).First(&row).Error()
	return row, err
}

// @BasePath /api/v1

// LoginHandler godoc
// @Summary Authenticate a user
// @Schemes
// @Description Authenticates a user using username and password, returns a JWT token if successful
// @Tags user
// @Security ApiKeyAuth
// @Accept  json
// @Produce  json
// @Param   user     body    models.LoginUser     true        "User login object"
// @Success 200 {string} string "JWT Token"
// @Failure 400 {string} string "Bad Request"
// @Failure 401 {string} string "Unauthorized"
// @Failure 500 {string} string "Internal Server Error"
// @Router /login [post]
func (r *userRepository) LoginHandler(c *gin.Context) {
	var incomingUser models.LoginUser
	var dbUser models.User

	// Get JSON body
	if err := c.ShouldBindJSON(&incomingUser); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Bad Request"})
		return
	}

	if incomingUser.ClientType != "" &&
		incomingUser.ClientType != models.RefreshClientWeb &&
		incomingUser.ClientType != models.RefreshClientMobile {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid client_type"})
		return
	}
	clientType := incomingUser.ClientType
	if clientType == "" {
		clientType = models.RefreshClientWeb
	}
	rememberMe := true
	if incomingUser.RememberMe != nil {
		rememberMe = *incomingUser.RememberMe
	}

	// Fetch the user from the database (case-insensitive global username)
	if err := r.DB.Where("LOWER(username) = LOWER(?)", strings.TrimSpace(incomingUser.Username)).First(&dbUser).Error(); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid username or password"})
		} else {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Internal Server Error"})
		}
		return
	}

	// Verify password
	if err := bcrypt.CompareHashAndPassword([]byte(dbUser.Password), []byte(incomingUser.Password)); err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid username or password"})
		return
	}

	accessToken, err := auth.GenerateAccessTokenWithUserID(dbUser.ID, dbUser.Username, dbUser.Role, dbUser.SchoolID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error generating token"})
		return
	}

	rawRefreshToken, err := auth.GenerateOpaqueRefreshToken()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error generating refresh token"})
		return
	}

	now := refreshNow().UTC()
	expiresAt, absoluteExpiresAt, cookieMaxAge := computeRefreshPolicy(now, rememberMe, clientType)
	ipPtr, uaPtr := extractClientMetadata(c)

	rt := models.RefreshToken{
		UUIDPrimaryKey:    models.UUIDPrimaryKey{ID: uuid.NewString()},
		UserID:            dbUser.ID,
		SchoolID:          dbUser.SchoolID,
		FamilyID:          uuid.NewString(),
		TokenHash:         auth.HashRefreshToken(rawRefreshToken),
		ClientType:        clientType,
		RememberMe:        rememberMe,
		ExpiresAt:         expiresAt,
		AbsoluteExpiresAt: absoluteExpiresAt,
		CreatedIP:         ipPtr,
		UserAgent:         uaPtr,
	}
	if err := r.DB.Create(&rt).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error saving refresh token"})
		return
	}

	if clientType == models.RefreshClientWeb {
		setRefreshCookie(c, rawRefreshToken, cookieMaxAge)
	}
	resp := gin.H{
		"token":              accessToken,
		"access_token":       accessToken,
		"expires_in":         int(auth.AccessTokenTTL.Seconds()),
		"remember_me":        rememberMe,
		"client_type":        clientType,
		"refresh_expires_at": expiresAt.UTC(),
	}
	if clientType == models.RefreshClientMobile {
		resp["refresh_token"] = rawRefreshToken
	}
	c.JSON(http.StatusOK, resp)
}

func (r *userRepository) RefreshTokenHandler(c *gin.Context) {
	// Block student session token JWTs from calling refresh endpoint (Slice 2.1).
	if header := c.GetHeader("Authorization"); strings.HasPrefix(header, "Bearer ") {
		rawJWT := strings.TrimSpace(header[len("Bearer "):])
		if rawJWT != "" {
			if claims, err := auth.ParseAccessTokenUncheckedSession(rawJWT); err == nil && strings.TrimSpace(claims.TokenScope) != "" {
				c.JSON(http.StatusForbidden, gin.H{"error": "token sesi siswa tidak mendukung refresh"})
				return
			}
		}
	}
	var req models.RefreshTokenRequest
	if err := c.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	rawToken := strings.TrimSpace(req.RefreshToken)
	usedCookie := false
	if rawToken == "" {
		if cookie, err := c.Cookie("refresh_token"); err == nil {
			rawToken = strings.TrimSpace(cookie)
			if rawToken != "" {
				usedCookie = true
			}
		}
	}
	if rawToken == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "missing refresh token"})
		return
	}

	tokenHash := auth.HashRefreshToken(rawToken)
	now := refreshNow().UTC()
	ipPtr, uaPtr := extractClientMetadata(c)

	var (
		statusCode   = http.StatusOK
		errMsg       string
		clearCookie  bool
		setCookie    bool
		cookieMaxAge int
		nextRawToken string
		respPayload  gin.H
	)

	txErr := r.DB.Transaction(func(tx database.Database) error {
		row, err := findRefreshTokenForUpdate(tx, tokenHash)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				statusCode = http.StatusUnauthorized
				errMsg = "invalid refresh token"
				clearCookie = true
				return nil
			}
			return err
		}

		if row.RevokedAt != nil || !now.Before(row.ExpiresAt) || !now.Before(row.AbsoluteExpiresAt) {
			statusCode = http.StatusUnauthorized
			errMsg = "refresh token expired or revoked"
			clearCookie = true
			return nil
		}

		var dbUser models.User
		if err := tx.Where("id = ?", row.UserID).First(&dbUser).Error(); err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				if _, revErr := revokeRefreshTokenFamily(tx, row.FamilyID, models.RefreshRevokeUserNotFound, now); revErr != nil {
					return revErr
				}
				statusCode = http.StatusUnauthorized
				errMsg = "user not found"
				clearCookie = true
				return nil
			}
			return err
		}

		if row.UsedAt != nil {
			if now.Sub(*row.UsedAt) > refreshGraceWindow {
				if _, revErr := revokeRefreshTokenFamily(tx, row.FamilyID, models.RefreshRevokeReuseDetected, now); revErr != nil {
					return revErr
				}
				if auditErr := writeAuditLogChecked(tx, c, models.AuditLog{
					SchoolID:   dbUser.SchoolID,
					Action:     "refresh_token_reuse_detected",
					EntityType: "refresh_token",
					EntityID:   row.ID,
					AfterJSON: auditJSON(map[string]any{
						"user_id":     dbUser.ID,
						"username":    dbUser.Username,
						"family_id":   row.FamilyID,
						"client_type": row.ClientType,
					}),
				}); auditErr != nil {
					return auditErr
				}
				statusCode = http.StatusUnauthorized
				errMsg = "refresh token reuse detected"
				clearCookie = true
				return nil
			}
		}

		nextExp, maxAge := computeNextRefreshExpiry(now, row.RememberMe, row.AbsoluteExpiresAt)
		newRaw, genErr := auth.GenerateOpaqueRefreshToken()
		if genErr != nil {
			return genErr
		}
		accessToken, accErr := auth.GenerateAccessTokenWithUserID(dbUser.ID, dbUser.Username, dbUser.Role, dbUser.SchoolID)
		if accErr != nil {
			return accErr
		}

		parentID := row.ID
		child := models.RefreshToken{
			UUIDPrimaryKey:    models.UUIDPrimaryKey{ID: uuid.NewString()},
			UserID:            row.UserID,
			SchoolID:          row.SchoolID,
			FamilyID:          row.FamilyID,
			ParentID:          &parentID,
			TokenHash:         auth.HashRefreshToken(newRaw),
			ClientType:        row.ClientType,
			RememberMe:        row.RememberMe,
			ExpiresAt:         nextExp,
			AbsoluteExpiresAt: row.AbsoluteExpiresAt,
			CreatedIP:         ipPtr,
			UserAgent:         uaPtr,
		}
		if err := tx.Create(&child).Error; err != nil {
			return err
		}

		// Only stamp used_at and replaced_by_id on first use; within the 15s grace
		// window used_at MUST NOT be overwritten so the window cannot be extended.
		if row.UsedAt == nil {
			res := updateModelWhere(
				tx,
				&models.RefreshToken{},
				"id = ? AND used_at IS NULL AND revoked_at IS NULL",
				[]interface{}{row.ID},
				map[string]interface{}{
					"used_at":        now,
					"replaced_by_id": child.ID,
					"updated_at":     now,
				},
			)
			if res != nil && res.Error != nil {
				return res.Error
			}
		}

		if row.ClientType == models.RefreshClientWeb {
			setCookie = true
			cookieMaxAge = maxAge
			nextRawToken = newRaw
		}
		respPayload = gin.H{
			"token":              accessToken,
			"access_token":       accessToken,
			"expires_in":         int(auth.AccessTokenTTL.Seconds()),
			"remember_me":        row.RememberMe,
			"client_type":        row.ClientType,
			"refresh_expires_at": nextExp.UTC(),
		}
		if row.ClientType == models.RefreshClientMobile && !usedCookie {
			respPayload["refresh_token"] = newRaw
		}
		return nil
	})
	if txErr != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to refresh token"})
		return
	}
	if clearCookie {
		clearRefreshCookie(c)
	}
	if statusCode != http.StatusOK {
		c.JSON(statusCode, gin.H{"error": errMsg})
		return
	}
	if setCookie {
		setRefreshCookie(c, nextRawToken, cookieMaxAge)
	}
	c.JSON(http.StatusOK, respPayload)
}

func (r *userRepository) LogoutHandler(c *gin.Context) {
	var req models.RefreshTokenRequest
	if err := c.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
		req.RefreshToken = ""
	}
	rawToken := strings.TrimSpace(req.RefreshToken)
	if rawToken == "" {
		if cookie, err := c.Cookie("refresh_token"); err == nil {
			rawToken = strings.TrimSpace(cookie)
		}
	}
	if rawToken != "" {
		tokenHash := auth.HashRefreshToken(rawToken)
		now := refreshNow().UTC()
		_ = r.DB.Transaction(func(tx database.Database) error {
			var row models.RefreshToken
			if err := tx.Where("token_hash = ?", tokenHash).First(&row).Error(); err != nil {
				return nil
			}
			_, err := revokeRefreshTokenFamily(tx, row.FamilyID, models.RefreshRevokeLogout, now)
			return err
		})
	}
	clearRefreshCookie(c)
	c.JSON(http.StatusOK, gin.H{"message": "logout successful"})
}

func (r *userRepository) LogoutAllHandler(c *gin.Context) {
	if callerTokenScope(c) != "" {
		c.JSON(http.StatusForbidden, gin.H{"error": "token sesi siswa tidak dapat menggunakan logout-all"})
		return
	}
	if impStr := callerImpersonatedBy(c); impStr != "" {
		c.JSON(http.StatusForbidden, gin.H{"error": "tidak dapat keluar dari semua sesi saat mode impersonate"})
		return
	}
	username := callerUsernameFromContext(c)
	if username == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	user, err := findCallerUser(r.DB, c, username)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "user not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load user"})
		return
	}

	now := refreshNow().UTC()
	var revokedCount int64
	if err := r.DB.Transaction(func(tx database.Database) error {
		cnt, err := revokeUserRefreshTokens(tx, user.ID, user.SchoolID, models.RefreshRevokeLogoutAll, now)
		if err != nil {
			return err
		}
		revokedCount = cnt
		return writeAuditLogChecked(tx, c, models.AuditLog{
			SchoolID:   user.SchoolID,
			Action:     "user_logout_all",
			EntityType: "user",
			EntityID:   user.ID,
			AfterJSON: auditJSON(map[string]any{
				"user_id":       user.ID,
				"username":      user.Username,
				"revoked_count": revokedCount,
			}),
		})
	}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to revoke sessions"})
		return
	}

	clearRefreshCookie(c)
	c.JSON(http.StatusOK, gin.H{
		"message":       "logout all successful",
		"revoked_count": revokedCount,
	})
}

// RegisterHandler godoc
// @Summary Register a new user
// @Schemes http
// @Description Registers a new user with the given username and password
// @Tags user
// @Security ApiKeyAuth
// @Accept  json
// @Produce  json
// @Param   user     body    models.LoginUser     true        "User registration object"
// @Success 201 {string} string	"Successfully registered"
// @Failure 400 {string} string "Bad Request"
// @Failure 500 {string} string "Internal Server Error"
// @Router /register [post]
func (r *userRepository) RegisterHandler(c *gin.Context) {
	// Ambil role & school_id pemanggil dari JWT context
	callerSchoolID, callerRoleStr, ok := requireTenant(c)
	if !ok {
		return
	}

	var user models.RegisterUser

	if err := c.ShouldBindJSON(&user); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	user.NamaLengkap = strings.TrimSpace(user.NamaLengkap)
	user.Email = strings.TrimSpace(user.Email)
	user.NIP = strings.TrimSpace(user.NIP)
	user.NoHP = strings.TrimSpace(user.NoHP)

	autoGenerateUsername := false
	var candidates []string

	// ── Enforce role rules per caller ──────────────────────────────────────
	requestedRole := auth.NormalizeLegacyRole(user.Role)
	switch callerRoleStr {
	case auth.RoleAdmin:
		// Admin may create non-admin school accounts (kepsek, wali_kelas, guru_mapel, siswa, orang_tua)
		// within own school (JWT school_id). Admin may NEVER create admin or super_admin.
		if requestedRole == "" {
			requestedRole = auth.RoleGuruMapel
		}
		if requestedRole == auth.RoleAdmin || requestedRole == auth.RoleSuperAdmin {
			c.JSON(http.StatusForbidden, gin.H{"error": "admin sekolah tidak dapat membuat akun admin atau super_admin"})
			return
		}
		if !auth.IsValidRole(requestedRole) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid role"})
			return
		}
		user.Role = requestedRole
		if callerSchoolID == nil || strings.TrimSpace(*callerSchoolID) == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "admin account has no school_id"})
			return
		}
		sid := strings.TrimSpace(*callerSchoolID)
		user.SchoolID = &sid
		autoGenerateUsername = true
	case auth.RoleSuperAdmin:
		// super_admin bebas pilih dari 7 role kanonis
		if requestedRole == "" {
			requestedRole = auth.RoleGuruMapel
		}
		if !auth.IsValidRole(requestedRole) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid role"})
			return
		}
		user.Role = requestedRole
		// Untuk super_admin yang membuat akun super_admin lain, hapus school_id
		if user.Role == auth.RoleSuperAdmin {
			user.SchoolID = nil
		} else if user.SchoolID == nil || strings.TrimSpace(*user.SchoolID) == "" {
			if callerSchoolID != nil && strings.TrimSpace(*callerSchoolID) != "" {
				sid := strings.TrimSpace(*callerSchoolID)
				user.SchoolID = &sid
			} else {
				c.JSON(http.StatusBadRequest, gin.H{"error": "school_id is required for non-super_admin users"})
				return
			}
		} else {
			sid := strings.TrimSpace(*user.SchoolID)
			user.SchoolID = &sid
		}

		trimmedUsername := strings.TrimSpace(user.Username)
		if trimmedUsername == "" {
			autoGenerateUsername = true
		} else {
			normalized := strings.ToLower(trimmedUsername)
			if !customUsernameRegex.MatchString(normalized) {
				c.JSON(http.StatusBadRequest, gin.H{"error": "username harus 3-50 karakter dan hanya boleh berisi huruf kecil, angka, titik, garis bawah, atau tanda hubung"})
				return
			}
			user.Username = normalized
		}
	default:
		c.JSON(http.StatusForbidden, gin.H{"error": "tidak memiliki izin untuk mendaftarkan pengguna baru"})
		return
	}

	// Optional student_id binding for siswa accounts
	boundStudentID := normalizeOptionalID(user.StudentID)
	if boundStudentID != nil {
		if user.Role != auth.RoleSiswa {
			c.JSON(http.StatusBadRequest, gin.H{"error": "student_id hanya dapat ditautkan untuk akun dengan role siswa"})
			return
		}
		if !isValidUUID(*boundStudentID) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid student_id"})
			return
		}
		var targetStudent models.Student
		if err := r.DB.Where("id = ? AND school_id = ?", *boundStudentID, *user.SchoolID).First(&targetStudent).Error(); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "student not found in this school"})
			return
		}
		if targetStudent.UserID != nil && strings.TrimSpace(*targetStudent.UserID) != "" {
			c.JSON(http.StatusConflict, gin.H{"error": "student is already linked to another user account"})
			return
		}
	}

	if autoGenerateUsername {
		var err error
		candidates, err = GenerateUsernameCandidates(user.NamaLengkap)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
	} else {
		taken, err := isUsernameTakenGlobally(r.DB, user.Username, nil)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Internal Server Error"})
			return
		}
		if taken {
			c.JSON(http.StatusConflict, gin.H{"error": "username already exists"})
			return
		}
	}

	// Hash the password
	hashedPassword, err := auth.HashPassword(user.Password)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not hash password"})
		return
	}

	newUser := models.User{
		NamaLengkap: user.NamaLengkap,
		Email:       user.Email,
		NIP:         user.NIP,
		NoHP:        user.NoHP,
		Password:    hashedPassword,
		Role:        user.Role,
		SchoolID:    user.SchoolID,
	}

	if autoGenerateUsername {
		exclude := make(map[string]struct{})
		var createErr error
		for attempt := 0; attempt < maxCreateRetryAttempt; attempt++ {
			resolved, err := ResolveUniqueUsername(r.DB, candidates, exclude)
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal menghasilkan username unik"})
				return
			}
			newUser.ID = ""
			newUser.Username = resolved
			createErr = r.DB.Create(&newUser).Error
			if createErr == nil {
				break
			}
			if isUniqueConstraintError(createErr) {
				exclude[strings.ToLower(resolved)] = struct{}{}
				continue
			}
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not save user"})
			return
		}
		if createErr != nil {
			c.JSON(http.StatusConflict, gin.H{"error": "Gagal menyimpan pengguna karena konflik username, silakan coba lagi"})
			return
		}
	} else {
		newUser.Username = user.Username
		if err := r.DB.Create(&newUser).Error; err != nil {
			if isUniqueConstraintError(err) {
				c.JSON(http.StatusConflict, gin.H{"error": "username already exists"})
				return
			}
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not save user"})
			return
		}
	}

	if boundStudentID != nil {
		if res := updateModelWhere(r.DB, &models.Student{}, "id = ? AND school_id = ? AND user_id IS NULL", []interface{}{*boundStudentID, *user.SchoolID}, map[string]interface{}{"user_id": newUser.ID}); res != nil && res.Error != nil {
			c.JSON(http.StatusConflict, gin.H{"error": "gagal menautkan akun siswa ke data siswa"})
			return
		}
	}

	writeAuditLog(r.DB, c, models.AuditLog{
		SchoolID:   newUser.SchoolID,
		Action:     "user_created",
		EntityType: "user",
		EntityID:   newUser.ID,
		StudentID:  boundStudentID,
		AfterJSON: auditJSON(map[string]any{
			"id":           newUser.ID,
			"username":     newUser.Username,
			"nama_lengkap": newUser.NamaLengkap,
			"role":         newUser.Role,
			"school_id":    newUser.SchoolID,
			"student_id":   boundStudentID,
			"email":        newUser.Email,
			"nip":          newUser.NIP,
			"no_hp":        newUser.NoHP,
		}),
	})

	c.JSON(http.StatusCreated, gin.H{
		"message": "Registration successful",
		"data": gin.H{
			"id":           newUser.ID,
			"username":     newUser.Username,
			"nama_lengkap": newUser.NamaLengkap,
			"role":         newUser.Role,
			"school_id":    newUser.SchoolID,
			"student_id":   boundStudentID,
			"email":        newUser.Email,
			"nip":          newUser.NIP,
			"no_hp":        newUser.NoHP,
		},
	})
}


func (r *userRepository) MeHandler(c *gin.Context) {
	claimsAny, exists := c.Get("user")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}
	claims, ok := claimsAny.(map[string]any)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid auth context"})
		return
	}
	username, _ := claims["username"].(string)
	user, err := findCallerUser(r.DB, c, username)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "user not found"})
		return
	}
	user.Password = ""
	c.JSON(http.StatusOK, gin.H{"data": user})
}

type UpdateMeRequest struct {
	// Password change
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
	// Profile fields
	NamaLengkap  string `json:"nama_lengkap"`
	Email        string `json:"email"`
	NIP          string `json:"nip"`
	NoHP         string `json:"no_hp"`
	JenisKelamin string `json:"jenis_kelamin"`
	TempatLahir  string `json:"tempat_lahir"`
	TanggalLahir string `json:"tanggal_lahir"` // ISO date string YYYY-MM-DD
	Alamat       string `json:"alamat"`
	Avatar       string `json:"avatar"` // base64 data URL
}

func (r *userRepository) UpdateMeHandler(c *gin.Context) {
	claimsAny, exists := c.Get("user")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}
	claims, ok := claimsAny.(map[string]any)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid auth context"})
		return
	}
	username, _ := claims["username"].(string)

	// Slice 2.1: Block student session token JWTs from mutating account profile/password.
	if callerTokenScope(c) != "" {
		c.JSON(http.StatusForbidden, gin.H{"error": "token sesi siswa tidak dapat mengubah profil atau password"})
		return
	}

	// SEC-14: Block PUT /me during impersonation and record append-only audit log.
	if impBy := callerImpersonatedBy(c); impBy != "" {
		schoolID, _ := callerSchoolContext(c)
		targetEntityID := callerUserIDFromContext(c)
		if targetEntityID == "" {
			if u, findErr := findCallerUser(r.DB, c, username); findErr == nil {
				targetEntityID = u.ID
				if schoolID == nil {
					schoolID = u.SchoolID
				}
			}
		}
		writeAuditLog(r.DB, c, models.AuditLog{
			SchoolID:   schoolID,
			Action:     "impersonation_self_update_blocked",
			EntityType: "user",
			EntityID:   targetEntityID,
			IPAddress:  strings.TrimSpace(c.ClientIP()),
			AfterJSON: auditJSON(map[string]any{
				"username":        username,
				"impersonated_by": impBy,
			}),
		})
		c.JSON(http.StatusForbidden, gin.H{"error": "tidak dapat mengubah profil atau password saat mode impersonate"})
		return
	}

	var req UpdateMeRequest
	rawMap, err := bindJSONWithPresence(c, &req)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	user, err := findCallerUser(r.DB, c, username)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "user not found"})
		return
	}

	// Build update map — never update username
	// SEC-17: Strict avatar MIME / magic-byte / size validation
	if _, hasAvatar := rawMap["avatar"]; hasAvatar {
		if status, errMsg := validateAvatarValue(req.Avatar); status != 0 {
			c.JSON(status, gin.H{"error": errMsg})
			return
		}
	}

	trimmedNama := strings.TrimSpace(req.NamaLengkap)
	trimmedNIP := strings.TrimSpace(req.NIP)

	updates := map[string]interface{}{}
	setIfPresent := func(jsonKey, col, val string) {
		if _, exists := rawMap[jsonKey]; exists {
			updates[col] = val
		}
	}
	setIfPresent("nama_lengkap", "nama_lengkap", trimmedNama)
	setIfPresent("email", "email", strings.TrimSpace(req.Email))
	setIfPresent("nip", "nip", trimmedNIP)
	setIfPresent("no_hp", "no_hp", strings.TrimSpace(req.NoHP))
	setIfPresent("jenis_kelamin", "jenis_kelamin", req.JenisKelamin)
	setIfPresent("tempat_lahir", "tempat_lahir", req.TempatLahir)
	setIfPresent("alamat", "alamat", req.Alamat)
	setIfPresent("avatar", "avatar", req.Avatar)

	// Parse tanggal_lahir if provided
	if req.TanggalLahir != "" {
		t, err := time.Parse("2006-01-02", req.TanggalLahir)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "tanggal_lahir harus format YYYY-MM-DD"})
			return
		}
		updates["tanggal_lahir"] = t
	}

	passwordChanged := req.NewPassword != ""
	// Password change
	if passwordChanged {
		if req.CurrentPassword == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "current_password is required to set a new password"})
			return
		}
		if err := bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(req.CurrentPassword)); err != nil {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "current password is incorrect"})
			return
		}
		if len(req.NewPassword) < 6 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "new_password must be at least 6 characters"})
			return
		}
		hashed, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), bcrypt.DefaultCost)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "could not hash password"})
			return
		}
		updates["password"] = string(hashed)
	}

	effectiveNama := strings.TrimSpace(user.NamaLengkap)
	if _, hasNama := rawMap["nama_lengkap"]; hasNama {
		effectiveNama = trimmedNama
	}
	effectiveNIP := strings.TrimSpace(user.NIP)
	if _, hasNIP := rawMap["nip"]; hasNIP {
		effectiveNIP = trimmedNIP
	}
	_, hasNama := rawMap["nama_lengkap"]
	_, hasNIP := rawMap["nip"]

	if err := r.DB.Transaction(func(tx database.Database) error {
		if len(updates) > 0 {
			if res := updateModelWhere(tx, &models.User{}, "id = ?", []interface{}{user.ID}, updates); res != nil && res.Error != nil {
				return res.Error
			}
		}
		if (hasNama || hasNIP) && user.SchoolID != nil && strings.TrimSpace(*user.SchoolID) != "" {
			syncedName := firstNonEmpty(effectiveNama, user.Username)
			if err := syncSchoolPrincipalIdentity(tx, *user.SchoolID, user.ID, syncedName, effectiveNIP); err != nil {
				return err
			}
		}
		if passwordChanged {
			if _, err := revokeUserRefreshTokens(tx, user.ID, user.SchoolID, models.RefreshRevokePasswordChanged, refreshNow().UTC()); err != nil {
				return err
			}
			if err := writeAuditLogChecked(tx, c, models.AuditLog{
				SchoolID:   user.SchoolID,
				Action:     "password_changed",
				EntityType: "user",
				EntityID:   user.ID,
				AfterJSON: auditJSON(map[string]any{
					"user_id":                user.ID,
					"username":               user.Username,
					"revoked_refresh_tokens": true,
				}),
			}); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("could not update user: %v", err)})
		return
	}

	// Reload fresh from DB so response has updated values
	if err := r.DB.Where("id = ?", user.ID).First(&user).Error(); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not reload user"})
		return
	}
	user.Password = ""
	c.JSON(http.StatusOK, gin.H{"data": user, "message": "profile updated successfully"})
}
