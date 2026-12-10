package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
)

func TestSecurityMiddlewareCSPAllowsEmbeddedPreviewMediaAndStyles(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(Security())
	r.GET("/preview", func(c *gin.Context) {
		c.String(http.StatusOK, "ok")
	})

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/preview", nil)
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
	csp := w.Header().Get("Content-Security-Policy")
	assert.Contains(t, csp, "default-src 'self'")
	assert.Contains(t, csp, "img-src 'self' data: blob:")
	assert.Contains(t, csp, "style-src 'self' 'unsafe-inline'")
}
