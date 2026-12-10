package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"golang-rest-api-template/pkg/auth"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
)

func TestAPIKeyAuth_FailClosedAndConstantTime(t *testing.T) {
	gin.SetMode(gin.TestMode)

	r := gin.New()
	r.GET("/ping", APIKeyAuth(), func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})

	t.Run("fails_closed_503_when_API_SECRET_KEY_empty", func(t *testing.T) {
		t.Setenv("API_SECRET_KEY", "")
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/ping", nil)
		r.ServeHTTP(w, req)
		assert.Equal(t, http.StatusServiceUnavailable, w.Code)
	})

	t.Run("rejects_wrong_or_missing_key_401", func(t *testing.T) {
		t.Setenv("API_SECRET_KEY", "super-secret-api-key")
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/ping", nil)
		req.Header.Set("X-API-Key", "wrong-key")
		r.ServeHTTP(w, req)
		assert.Equal(t, http.StatusUnauthorized, w.Code)
	})

	t.Run("accepts_matching_key_200", func(t *testing.T) {
		t.Setenv("API_SECRET_KEY", "super-secret-api-key")
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/ping", nil)
		req.Header.Set("X-API-Key", "super-secret-api-key")
		r.ServeHTTP(w, req)
		assert.Equal(t, http.StatusOK, w.Code)
	})

	t.Run("SEC-15_rejects_query_param_api_key_fallback_401", func(t *testing.T) {
		t.Setenv("API_SECRET_KEY", "super-secret-api-key")
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/ping?api_key=super-secret-api-key", nil)
		r.ServeHTTP(w, req)
		assert.Equal(t, http.StatusUnauthorized, w.Code)
	})
}

func TestCors_AllowsLocalhost3001AndEnvOrigins(t *testing.T) {
	gin.SetMode(gin.TestMode)
	t.Setenv("CORS_ALLOWED_ORIGINS", "https://aksarakelas.my.id, https://portal.aksarakelas.my.id")

	r := gin.New()
	r.Use(Cors())
	r.GET("/test", func(c *gin.Context) { c.Status(http.StatusOK) })

	for _, origin := range []string{"http://localhost:3001", "http://localhost:3000", "https://aksarakelas.my.id"} {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodOptions, "/test", nil)
		req.Header.Set("Origin", origin)
		req.Header.Set("Access-Control-Request-Method", "GET")
		r.ServeHTTP(w, req)
		assert.Equal(t, origin, w.Header().Get("Access-Control-Allow-Origin"), "origin=%s", origin)
	}
}

func TestCors_ReleaseModeOmitsLocalhostDefaults(t *testing.T) {
	origMode := gin.Mode()
	t.Cleanup(func() { gin.SetMode(origMode) })
	gin.SetMode(gin.ReleaseMode)
	t.Setenv("CORS_ALLOWED_ORIGINS", "https://aksarakelas.my.id")

	origins := allowedCorsOrigins()
	assert.Contains(t, origins, "https://aksarakelas.my.id")
	assert.NotContains(t, origins, "http://localhost:3001")
	assert.NotContains(t, origins, "http://127.0.0.1:3000")
}

func TestJWTAuth_SetsUserIDAndRejectsQueryToken(t *testing.T) {
	gin.SetMode(gin.TestMode)
	origKey := auth.JwtKey
	t.Cleanup(func() { auth.JwtKey = origKey })
	auth.JwtKey = []byte("fase1-jwt-test-secret-key-32bytes")

	sid := "11111111-1111-1111-1111-111111111111"
	tok, err := auth.GenerateAccessTokenWithUserID("user-uuid-123", "wali.satu", auth.RoleWaliKelas, &sid)
	assert.NoError(t, err)

	r := gin.New()
	r.GET("/whoami", JWTAuth(), func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"user_id":  c.GetString("user_id"),
			"username": c.GetString("username"),
			"role":     c.GetString("role"),
		})
	})

	// Bearer header works and populates user_id
	w1 := httptest.NewRecorder()
	req1 := httptest.NewRequest(http.MethodGet, "/whoami", nil)
	req1.Header.Set("Authorization", "Bearer "+tok)
	r.ServeHTTP(w1, req1)
	assert.Equal(t, http.StatusOK, w1.Code)
	assert.Contains(t, w1.Body.String(), `"user_id":"user-uuid-123"`)
	assert.Contains(t, w1.Body.String(), `"role":"wali_kelas"`)

	// Query param ?token= is rejected
	w2 := httptest.NewRecorder()
	req2 := httptest.NewRequest(http.MethodGet, "/whoami?token="+tok, nil)
	r.ServeHTTP(w2, req2)
	assert.Equal(t, http.StatusUnauthorized, w2.Code)

	// SEC-16: Refresh JWT (Subject == "refresh") is rejected on access-token endpoints
	refreshTok, err := auth.GenerateRefreshToken("wali.satu", auth.RoleWaliKelas, &sid)
	assert.NoError(t, err)
	w3 := httptest.NewRecorder()
	req3 := httptest.NewRequest(http.MethodGet, "/whoami", nil)
	req3.Header.Set("Authorization", "Bearer "+refreshTok)
	r.ServeHTTP(w3, req3)
	assert.Equal(t, http.StatusUnauthorized, w3.Code)
}
