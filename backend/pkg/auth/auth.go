package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt"
	"golang.org/x/crypto/bcrypt"
)

// Claims struct to be encoded to JWT
type Claims struct {
	UserID   string  `json:"user_id,omitempty"`
	Username string  `json:"username"`
	Role     string  `json:"role"`
	SchoolID *string `json:"school_id,omitempty"`
	// ImpersonatedBy holds the username of the admin who obtained this token via impersonation.
	ImpersonatedBy string `json:"impersonated_by,omitempty"`
	// Student session token claims (Fase 2.1+, optional — omitted for standard password logins).
	StudentID        string `json:"student_id,omitempty"`
	SessionID        string `json:"session_id,omitempty"`
	StudentTokenID   string `json:"st_id,omitempty"`
	TokenScope       string `json:"token_scope,omitempty"`
	TargetEntityType string `json:"target_entity_type,omitempty"`
	TargetEntityID   string `json:"target_entity_id,omitempty"`
	jwt.StandardClaims
}

const (
	// AccessTokenTTL is the lifetime of a standard JWT access token.
	AccessTokenTTL = 15 * time.Minute
	// ImpersonationTTL is the lifetime of an impersonated access token.
	ImpersonationTTL = 30 * time.Minute
	// RefreshTokenPrefix identifies opaque refresh tokens issued by this service.
	RefreshTokenPrefix = "ert_"
)

// LoadJwtKeyFromEnv reads JWT_SECRET_KEY and falls back to JWT_SECRET when
// JWT_SECRET_KEY is unset or whitespace-only.
func LoadJwtKeyFromEnv() []byte {
	if key := os.Getenv("JWT_SECRET_KEY"); strings.TrimSpace(key) != "" {
		return []byte(key)
	}
	if key := os.Getenv("JWT_SECRET"); strings.TrimSpace(key) != "" {
		return []byte(key)
	}
	return nil
}

func isProductionMode() bool {
	return gin.Mode() == gin.ReleaseMode || strings.EqualFold(strings.TrimSpace(os.Getenv("ENV")), "production")
}

// ValidateJwtKey verifies that JwtKey is populated when running in production
// or gin.ReleaseMode. If JwtKey is currently empty it reloads from environment
// variables (covering delayed .env loading).
func ValidateJwtKey() error {
	if len(JwtKey) == 0 {
		JwtKey = LoadJwtKeyFromEnv()
	}
	if len(JwtKey) == 0 && isProductionMode() {
		return errors.New("JWT secret is not configured: set JWT_SECRET_KEY or JWT_SECRET")
	}
	return nil
}

// MustEnsureJwtKey terminates the process if ValidateJwtKey fails.
func MustEnsureJwtKey() {
	if err := ValidateJwtKey(); err != nil {
		log.Fatal(err)
	}
}

// SigningKey returns the active HMAC signing key, rejecting an empty secret in
// production / release mode.
func SigningKey() ([]byte, error) {
	if err := ValidateJwtKey(); err != nil {
		return nil, err
	}
	return JwtKey, nil
}

var JwtKey = LoadJwtKeyFromEnv()

func init() {
	MustEnsureJwtKey()
}

// GenerateImpersonatedAccessToken issues a short-lived access token for the target
// user that carries the impersonating admin's username in the impersonated_by claim.
func GenerateImpersonatedAccessToken(username, role string, schoolID *string, impersonatedBy string) (string, error) {
	return GenerateImpersonatedAccessTokenWithUserID("", username, role, schoolID, impersonatedBy)
}

// GenerateImpersonatedAccessTokenWithUserID issues a short-lived access token carrying user_id and impersonated_by claims.
func GenerateImpersonatedAccessTokenWithUserID(userID, username, role string, schoolID *string, impersonatedBy string) (string, error) {
	key, err := SigningKey()
	if err != nil {
		return "", err
	}
	claims := &Claims{
		UserID:         userID,
		Username:       username,
		Role:           role,
		SchoolID:       schoolID,
		ImpersonatedBy: impersonatedBy,
		StandardClaims: jwt.StandardClaims{
			ExpiresAt: time.Now().Add(ImpersonationTTL).Unix(),
			Issuer:    username,
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(key)
}

func refreshJwtKey() ([]byte, error) {
	if key := os.Getenv("REFRESH_JWT_SECRET_KEY"); strings.TrimSpace(key) != "" {
		return []byte(key), nil
	}
	return SigningKey()
}

func HashPassword(password string) (string, error) {
	bytes, err := bcrypt.GenerateFromPassword([]byte(password), 14)
	return string(bytes), err
}

func GenerateAccessToken(username string, role string, schoolID *string) (string, error) {
	return GenerateAccessTokenWithUserID("", username, role, schoolID)
}

func GenerateAccessTokenWithUserID(userID string, username string, role string, schoolID *string) (string, error) {
	key, err := SigningKey()
	if err != nil {
		return "", err
	}
	expirationTime := time.Now().Add(AccessTokenTTL).Unix()

	claims := &Claims{
		UserID:   userID,
		Username: username,
		Role:     role,
		SchoolID: schoolID,
		StandardClaims: jwt.StandardClaims{
			ExpiresAt: expirationTime,
			Issuer:    username,
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	tokenString, err := token.SignedString(key)
	if err != nil {
		return "", err
	}

	return tokenString, nil
}

// GenerateStudentSessionToken issues a short-lived siswa JWT bound strictly to a
// single student_id and student_access_session (no refresh token).
// Optional target args carry (targetEntityType, targetEntityID) for strict scope isolation (e.g. cbt_exam).
func GenerateStudentSessionToken(studentID, sessionID, studentTokenID, tokenScope string, schoolID *string, expiresAt time.Time, target ...string) (string, error) {
	key, err := SigningKey()
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(tokenScope) == "" {
		tokenScope = "lms_class"
	}
	targetType := ""
	targetID := ""
	if len(target) >= 1 {
		targetType = strings.TrimSpace(target[0])
	}
	if len(target) >= 2 {
		targetID = strings.TrimSpace(target[1])
	}
	username := "student:" + strings.TrimSpace(studentID)
	claims := &Claims{
		Username:         username,
		Role:             RoleSiswa,
		SchoolID:         schoolID,
		StudentID:        strings.TrimSpace(studentID),
		SessionID:        strings.TrimSpace(sessionID),
		StudentTokenID:   strings.TrimSpace(studentTokenID),
		TokenScope:       strings.TrimSpace(tokenScope),
		TargetEntityType: targetType,
		TargetEntityID:   targetID,
		StandardClaims: jwt.StandardClaims{
			ExpiresAt: expiresAt.UTC().Unix(),
			Issuer:    username,
			Subject:   "student_session",
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(key)
}

// ParseAccessTokenUncheckedSession parses and validates signature/expiry of an access token
// without invoking HTTP middleware side effects.
func ParseAccessTokenUncheckedSession(tokenStr string) (*Claims, error) {
	claims := &Claims{}
	token, err := jwt.ParseWithClaims(tokenStr, claims, func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		return SigningKey()
	})
	if err != nil || !token.Valid {
		return nil, jwt.ErrSignatureInvalid
	}
	return claims, nil
}

// GenerateOpaqueRefreshToken creates a cryptographically random 32-byte token
// encoded with unpadded base64url and prefixed with "ert_".
func GenerateOpaqueRefreshToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("failed to generate opaque refresh token: %w", err)
	}
	return RefreshTokenPrefix + base64.RawURLEncoding.EncodeToString(buf), nil
}

// HashRefreshToken returns the 64-character lowercase SHA-256 hex digest of raw.
func HashRefreshToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func GenerateRefreshToken(username string, role string, schoolID *string) (string, error) {
	key, err := refreshJwtKey()
	if err != nil {
		return "", err
	}
	expirationTime := time.Now().Add(7 * 24 * time.Hour).Unix()

	claims := &Claims{
		Username: username,
		Role:     role,
		SchoolID: schoolID,
		StandardClaims: jwt.StandardClaims{
			ExpiresAt: expirationTime,
			Issuer:    username,
			Subject:   "refresh",
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	tokenString, err := token.SignedString(key)
	if err != nil {
		return "", err
	}

	return tokenString, nil
}

func ParseRefreshToken(tokenStr string) (*Claims, error) {
	claims := &Claims{}
	token, err := jwt.ParseWithClaims(tokenStr, claims, func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		return refreshJwtKey()
	})
	if err != nil {
		return nil, err
	}
	if !token.Valid {
		return nil, jwt.ErrSignatureInvalid
	}
	if claims.Subject != "refresh" {
		return nil, jwt.ErrSignatureInvalid
	}
	return claims, nil
}

// Backward compatibility
func GenerateToken(username string, role string, schoolID *string) (string, error) {
	return GenerateAccessToken(username, role, schoolID)
}

func GenerateRandomKey() string {
	key := make([]byte, 32)
	_, err := rand.Read(key)
	if err != nil {
		panic("Failed to generate random key: " + err.Error())
	}

	return base64.StdEncoding.EncodeToString(key)
}
