package middleware

import (
	"crypto/rand"
	"crypto/rsa"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"golang-rest-api-template/pkg/auth"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt"
	"github.com/stretchr/testify/assert"
)

func newJWTTestRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/protected", JWTAuth(), func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"username": c.GetString("username"),
			"role":     c.GetString("role"),
		})
	})
	return r
}

func TestJWTAuth_SigningMethodValidation(t *testing.T) {
	origKey := auth.JwtKey
	t.Cleanup(func() { auth.JwtKey = origKey })
	auth.JwtKey = []byte("middleware-test-secret-key-32-bytes")

	router := newJWTTestRouter()

	t.Run("accepts_valid_HS256_token", func(t *testing.T) {
		tokStr, err := auth.GenerateAccessToken("admin.tk01", "admin", nil)
		if !assert.NoError(t, err) {
			t.FailNow()
		}

		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/protected", nil)
		req.Header.Set("Authorization", "Bearer "+tokStr)
		router.ServeHTTP(w, req)

		assert.Equal(t, http.StatusOK, w.Code)
		assert.Contains(t, w.Body.String(), `"username":"admin.tk01"`)
	})

	t.Run("rejects_alg_none_token", func(t *testing.T) {
		claims := &auth.Claims{
			Username: "attacker",
			Role:     "super_admin",
			StandardClaims: jwt.StandardClaims{
				ExpiresAt: time.Now().Add(time.Hour).Unix(),
			},
		}
		tok := jwt.NewWithClaims(jwt.SigningMethodNone, claims)
		tokStr, err := tok.SignedString(jwt.UnsafeAllowNoneSignatureType)
		if !assert.NoError(t, err) {
			t.FailNow()
		}

		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/protected", nil)
		req.Header.Set("Authorization", "Bearer "+tokStr)
		router.ServeHTTP(w, req)

		assert.Equal(t, http.StatusUnauthorized, w.Code)
		assert.Contains(t, w.Body.String(), "Invalid token")
	})

	t.Run("rejects_non_HMAC_RS256_token", func(t *testing.T) {
		privKey, err := rsa.GenerateKey(rand.Reader, 2048)
		if !assert.NoError(t, err) {
			t.FailNow()
		}

		claims := &auth.Claims{
			Username: "attacker",
			Role:     "super_admin",
			StandardClaims: jwt.StandardClaims{
				ExpiresAt: time.Now().Add(time.Hour).Unix(),
			},
		}
		tok := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
		tokStr, err := tok.SignedString(privKey)
		if !assert.NoError(t, err) {
			t.FailNow()
		}

		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/protected", nil)
		req.Header.Set("Authorization", "Bearer "+tokStr)
		router.ServeHTTP(w, req)

		assert.Equal(t, http.StatusUnauthorized, w.Code)
		assert.Contains(t, w.Body.String(), "Invalid token")
	})

	t.Run("uses_JWT_SECRET_fallback_when_JWT_SECRET_KEY_empty", func(t *testing.T) {
		auth.JwtKey = nil
		t.Setenv("JWT_SECRET_KEY", "")
		t.Setenv("JWT_SECRET", "docker-compose-jwt-secret-value")

		tokStr, err := auth.GenerateAccessToken("guru.tk01", "guru", nil)
		if !assert.NoError(t, err) {
			t.FailNow()
		}

		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/protected", nil)
		req.Header.Set("Authorization", "Bearer "+tokStr)
		router.ServeHTTP(w, req)

		assert.Equal(t, http.StatusOK, w.Code)
		assert.Contains(t, w.Body.String(), `"username":"guru.tk01"`)
	})
}
