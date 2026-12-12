package middleware

import (
	"context"
	"fmt"
	"golang-rest-api-template/pkg/auth"
	"log"
	"net/http"
	pathpkg "path"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-redis/redis/v8"
	"github.com/golang-jwt/jwt"
)

// StudentSessionDBChecker is an optional DB fallback invoked to confirm a student session
// token (stID, sessionID) has not been revoked or closed.
// Returns true if the token/session is revoked or inactive.
type StudentSessionDBChecker func(ctx context.Context, stID, sessionID string) (revoked bool)

type activeTokenCacheEntry struct {
	stID      string
	sessionID string
	expiresAt time.Time
}

var (
	revocationMu               sync.RWMutex
	revocationRedis            *redis.Client
	revocationDBChecker        StudentSessionDBChecker
	revokedTokenMem            = map[string]time.Time{}
	revokedSessionMem          = map[string]time.Time{}
	activeTokenMem             = map[string]activeTokenCacheEntry{}
	studentTokenActiveCacheTTL = 15 * time.Second
)

// ConfigureStudentTokenRevocation wires optional Redis client and DB checker
// used by JWTAuth() for instant student session token revocation.
func ConfigureStudentTokenRevocation(redisClient *redis.Client, dbChecker StudentSessionDBChecker) {
	revocationMu.Lock()
	defer revocationMu.Unlock()
	revocationRedis = redisClient
	revocationDBChecker = dbChecker
	activeTokenMem = map[string]activeTokenCacheEntry{}
}

// ResetStudentTokenRevocationForTest clears in-memory revocation and active-state entries in tests.
func ResetStudentTokenRevocationForTest() {
	revocationMu.Lock()
	defer revocationMu.Unlock()
	revokedTokenMem = map[string]time.Time{}
	revokedSessionMem = map[string]time.Time{}
	activeTokenMem = map[string]activeTokenCacheEntry{}
}

// MarkStudentTokenRevoked marks a student_session_tokens.id as revoked in Redis + local memory.
func MarkStudentTokenRevoked(ctx context.Context, stID string, ttl time.Duration) {
	stID = strings.TrimSpace(stID)
	if stID == "" {
		return
	}
	if ttl <= 0 {
		ttl = 4 * time.Hour
	}

	revocationMu.Lock()
	revokedTokenMem[stID] = time.Now().Add(ttl)
	for k, entry := range activeTokenMem {
		if entry.stID == stID {
			delete(activeTokenMem, k)
		}
	}
	rc := revocationRedis
	revocationMu.Unlock()

	if rc != nil {
		if ctx == nil {
			ctx = context.Background()
		}
		rctx, cancel := context.WithTimeout(ctx, 400*time.Millisecond)
		defer cancel()
		if err := rc.Set(rctx, "ak:revoked:st:"+stID, "1", ttl).Err(); err != nil {
			log.Printf("WARN: failed to record student token revocation in Redis (st_id=%s): %v", stID, err)
		}
	}
}

// MarkStudentSessionRevoked marks a student_access_sessions.id as closed/revoked in Redis + local memory.
func MarkStudentSessionRevoked(ctx context.Context, sessionID string, ttl time.Duration) {
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		return
	}
	if ttl <= 0 {
		ttl = 24 * time.Hour
	}

	revocationMu.Lock()
	revokedSessionMem[sessionID] = time.Now().Add(ttl)
	for k, entry := range activeTokenMem {
		if entry.sessionID == sessionID {
			delete(activeTokenMem, k)
		}
	}
	rc := revocationRedis
	revocationMu.Unlock()

	if rc != nil {
		if ctx == nil {
			ctx = context.Background()
		}
		rctx, cancel := context.WithTimeout(ctx, 400*time.Millisecond)
		defer cancel()
		if err := rc.Set(rctx, "ak:revoked:sess:"+sessionID, "1", ttl).Err(); err != nil {
			log.Printf("WARN: failed to record student session revocation in Redis (session_id=%s): %v", sessionID, err)
		}
	}
}

// IsStudentSessionTokenRevoked checks local negative cache, Redis revocation keys,
// short positive active-state cache (15s), and DB authoritative checker so a Redis
// restart or eviction can never resurrect a revoked student token.
func IsStudentSessionTokenRevoked(ctx context.Context, stID, sessionID string) bool {
	stID = strings.TrimSpace(stID)
	sessionID = strings.TrimSpace(sessionID)
	if stID == "" && sessionID == "" {
		return false
	}

	now := time.Now()
	cacheKey := stID + "|" + sessionID

	revocationMu.RLock()
	if stID != "" {
		if exp, ok := revokedTokenMem[stID]; ok && now.Before(exp) {
			revocationMu.RUnlock()
			return true
		}
	}
	if sessionID != "" {
		if exp, ok := revokedSessionMem[sessionID]; ok && now.Before(exp) {
			revocationMu.RUnlock()
			return true
		}
	}
	rc := revocationRedis
	dbCheck := revocationDBChecker
	activeEntry, hasActive := activeTokenMem[cacheKey]
	revocationMu.RUnlock()

	// Always check Redis revocation keys first so cross-replica revocations take effect immediately.
	if rc != nil {
		if ctx == nil {
			ctx = context.Background()
		}
		rctx, cancel := context.WithTimeout(ctx, 400*time.Millisecond)
		defer cancel()
		keys := make([]string, 0, 2)
		if stID != "" {
			keys = append(keys, "ak:revoked:st:"+stID)
		}
		if sessionID != "" {
			keys = append(keys, "ak:revoked:sess:"+sessionID)
		}
		if len(keys) > 0 {
			existsCount, err := rc.Exists(rctx, keys...).Result()
			if err != nil {
				log.Printf("WARN: Redis revocation lookup failed (st_id=%s session_id=%s): %v", stID, sessionID, err)
			} else if existsCount > 0 {
				return true
			}
		}
	}

	// Short positive cache hit avoids per-request DB load while still bounded to 15s and
	// immediately invalidated on MarkStudentTokenRevoked / MarkStudentSessionRevoked.
	if hasActive && now.Before(activeEntry.expiresAt) {
		return false
	}

	// Never fail open on Redis cache miss/eviction: verify authoritative state against DB.
	if dbCheck != nil {
		if dbCheck(ctx, stID, sessionID) {
			return true
		}
		if studentTokenActiveCacheTTL > 0 {
			revocationMu.Lock()
			if len(activeTokenMem) > 4096 {
				for k, v := range activeTokenMem {
					if !now.Before(v.expiresAt) {
						delete(activeTokenMem, k)
					}
				}
			}
			// Re-verify it was not revoked concurrently while dbCheck ran.
			revokedNow := false
			if stID != "" {
				if exp, ok := revokedTokenMem[stID]; ok && now.Before(exp) {
					revokedNow = true
				}
			}
			if !revokedNow && sessionID != "" {
				if exp, ok := revokedSessionMem[sessionID]; ok && now.Before(exp) {
					revokedNow = true
				}
			}
			if !revokedNow {
				activeTokenMem[cacheKey] = activeTokenCacheEntry{
					stID:      stID,
					sessionID: sessionID,
					expiresAt: now.Add(studentTokenActiveCacheTTL),
				}
			}
			revocationMu.Unlock()
			if revokedNow {
				return true
			}
		}
	}
	return false
}

// isAllowedStudentTokenSessionRoute enforces F2-SEC-01 & F3-SEC-01 strict route allowlisting
// for student session tokens (token_scope != "" or session_id != "").
func isAllowedStudentTokenSessionRoute(tokenScope, method, fullPath, rawPath string) bool {
	cleanPath := pathpkg.Clean("/" + strings.TrimLeft(strings.TrimSpace(rawPath), "/"))
	if !strings.HasPrefix(cleanPath, "/api/v1/") {
		return false
	}
	p := strings.TrimSpace(fullPath)
	if p == "" {
		p = cleanPath
	}

	if strings.EqualFold(strings.TrimSpace(tokenScope), "cbt_exam") {
		switch {
		case p == "/api/v1/cbt/exams/:id":
			return method == http.MethodGet && strings.HasPrefix(cleanPath, "/api/v1/cbt/exams/")
		case p == "/api/v1/cbt/exams/:id/attempts":
			return method == http.MethodPost && strings.HasPrefix(cleanPath, "/api/v1/cbt/exams/") && strings.HasSuffix(cleanPath, "/attempts")
		case p == "/api/v1/cbt/attempts/:id":
			return method == http.MethodGet && strings.HasPrefix(cleanPath, "/api/v1/cbt/attempts/")
		case p == "/api/v1/cbt/attempts/:id/answers":
			return method == http.MethodPut && strings.HasPrefix(cleanPath, "/api/v1/cbt/attempts/") && strings.HasSuffix(cleanPath, "/answers")
		case p == "/api/v1/cbt/attempts/:id/submit":
			return method == http.MethodPost && strings.HasPrefix(cleanPath, "/api/v1/cbt/attempts/") && strings.HasSuffix(cleanPath, "/submit")
		case p == "/api/v1/cbt/attempts/:id/result":
			return method == http.MethodGet && strings.HasPrefix(cleanPath, "/api/v1/cbt/attempts/") && strings.HasSuffix(cleanPath, "/result")
		case p == "/api/v1/media/:id/stream" || p == "/api/v1/media/:id/presign":
			return method == http.MethodGet && strings.HasPrefix(cleanPath, "/api/v1/media/")
		case p == "/api/v1/schools/profile":
			return method == http.MethodGet && cleanPath == "/api/v1/schools/profile"
		default:
			if fullPath == "" {
				if strings.HasPrefix(cleanPath, "/api/v1/cbt/exams/") {
					parts := strings.Split(strings.TrimPrefix(cleanPath, "/api/v1/cbt/exams/"), "/")
					if len(parts) == 1 && parts[0] != "" && method == http.MethodGet {
						return true
					}
					if len(parts) == 2 && parts[0] != "" && parts[1] == "attempts" && method == http.MethodPost {
						return true
					}
				}
				if strings.HasPrefix(cleanPath, "/api/v1/cbt/attempts/") {
					parts := strings.Split(strings.TrimPrefix(cleanPath, "/api/v1/cbt/attempts/"), "/")
					if len(parts) == 1 && parts[0] != "" && method == http.MethodGet {
						return true
					}
					if len(parts) == 2 && parts[0] != "" {
						switch parts[1] {
						case "answers":
							return method == http.MethodPut
						case "submit":
							return method == http.MethodPost
						case "result":
							return method == http.MethodGet
						}
					}
				}
				if method == http.MethodGet && strings.HasPrefix(cleanPath, "/api/v1/media/") &&
					(strings.HasSuffix(cleanPath, "/stream") || strings.HasSuffix(cleanPath, "/presign")) {
					parts := strings.Split(strings.TrimPrefix(cleanPath, "/api/v1/media/"), "/")
					return len(parts) == 2 && parts[0] != ""
				}
			}
			return false
		}
	}

	switch {
	case p == "/api/v1/lms/classrooms" || strings.HasPrefix(p, "/api/v1/lms/classrooms/"):
		return cleanPath == "/api/v1/lms/classrooms" || strings.HasPrefix(cleanPath, "/api/v1/lms/classrooms/")
	case p == "/api/v1/lms/materials" || strings.HasPrefix(p, "/api/v1/lms/materials/"):
		return cleanPath == "/api/v1/lms/materials" || strings.HasPrefix(cleanPath, "/api/v1/lms/materials/")
	case p == "/api/v1/lms/assignments" || strings.HasPrefix(p, "/api/v1/lms/assignments/"):
		return cleanPath == "/api/v1/lms/assignments" || strings.HasPrefix(cleanPath, "/api/v1/lms/assignments/")
	case p == "/api/v1/lms/submissions" || strings.HasPrefix(p, "/api/v1/lms/submissions/"):
		return cleanPath == "/api/v1/lms/submissions" || strings.HasPrefix(cleanPath, "/api/v1/lms/submissions/")
	case p == "/api/v1/lms/attendance/sessions" || strings.HasPrefix(p, "/api/v1/lms/attendance/sessions/"):
		return cleanPath == "/api/v1/lms/attendance/sessions" || strings.HasPrefix(cleanPath, "/api/v1/lms/attendance/sessions/")
	case p == "/api/v1/lms/attendance/summary":
		return cleanPath == "/api/v1/lms/attendance/summary"
	case p == "/api/v1/schedules":
		return method == http.MethodGet && cleanPath == "/api/v1/schedules"
	case p == "/api/v1/schools/profile":
		return method == http.MethodGet && cleanPath == "/api/v1/schools/profile"
	case p == "/api/v1/media/upload":
		return method == http.MethodPost && cleanPath == "/api/v1/media/upload"
	case p == "/api/v1/media/:id/stream" || p == "/api/v1/media/:id/presign":
		return method == http.MethodGet && strings.HasPrefix(cleanPath, "/api/v1/media/")
	default:
		if fullPath == "" && method == http.MethodGet && strings.HasPrefix(cleanPath, "/api/v1/media/") &&
			(strings.HasSuffix(cleanPath, "/stream") || strings.HasSuffix(cleanPath, "/presign")) {
			parts := strings.Split(strings.TrimPrefix(cleanPath, "/api/v1/media/"), "/")
			return len(parts) == 2 && parts[0] != ""
		}
		return false
	}
}

func JWTAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		const BearerSchema = "Bearer "
		header := c.GetHeader("Authorization")
		var tokenStr string
		if header != "" && strings.HasPrefix(header, BearerSchema) {
			tokenStr = strings.TrimSpace(header[len(BearerSchema):])
		}

		if tokenStr == "" {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Missing Authorization Header"})
			c.Abort()
			return
		}

		claims := &auth.Claims{}

		token, err := jwt.ParseWithClaims(tokenStr, claims, func(token *jwt.Token) (interface{}, error) {
			if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
				return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
			}
			return auth.SigningKey()
		})

		if err != nil {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid token"})
			c.Abort()
			return
		}

		if !token.Valid {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid token"})
			c.Abort()
			return
		}

		if strings.EqualFold(strings.TrimSpace(claims.Subject), "refresh") {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid token"})
			c.Abort()
			return
		}

		if strings.TrimSpace(claims.StudentTokenID) != "" || strings.TrimSpace(claims.SessionID) != "" {
			if IsStudentSessionTokenRevoked(c.Request.Context(), claims.StudentTokenID, claims.SessionID) {
				c.JSON(http.StatusUnauthorized, gin.H{"error": "Token sesi siswa telah dicabut atau berakhir"})
				c.Abort()
				return
			}
		}

		if strings.TrimSpace(claims.TokenScope) != "" || strings.TrimSpace(claims.SessionID) != "" {
			if !isAllowedStudentTokenSessionRoute(claims.TokenScope, c.Request.Method, c.FullPath(), c.Request.URL.Path) {
				c.JSON(http.StatusForbidden, gin.H{"error": "Token sesi siswa tidak memiliki izin mengakses endpoint ini"})
				c.Abort()
				return
			}
		}

		c.Set("user_id", claims.UserID)
		c.Set("username", claims.Username)
		c.Set("role", claims.Role)
		c.Set("school_id", claims.SchoolID)
		c.Set("impersonated_by", claims.ImpersonatedBy)
		c.Set("student_id", claims.StudentID)
		c.Set("session_id", claims.SessionID)
		c.Set("st_id", claims.StudentTokenID)
		c.Set("token_scope", claims.TokenScope)
		c.Set("target_entity_type", claims.TargetEntityType)
		c.Set("target_entity_id", claims.TargetEntityID)
		c.Set("user", map[string]any{
			"user_id":            claims.UserID,
			"username":           claims.Username,
			"role":               claims.Role,
			"school_id":          claims.SchoolID,
			"impersonated_by":    claims.ImpersonatedBy,
			"student_id":         claims.StudentID,
			"session_id":         claims.SessionID,
			"st_id":              claims.StudentTokenID,
			"token_scope":        claims.TokenScope,
			"target_entity_type": claims.TargetEntityType,
			"target_entity_id":   claims.TargetEntityID,
		})
		c.Next()
	}
}
