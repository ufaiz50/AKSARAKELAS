package middleware

import (
	"crypto/subtle"
	"net/http"
	"os"
	"strings"

	"github.com/gin-gonic/gin"
)

func APIKeyAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		expected := strings.TrimSpace(os.Getenv("API_SECRET_KEY"))
		if expected == "" {
			c.JSON(http.StatusServiceUnavailable, gin.H{
				"error": "API key authentication is not configured",
			})
			c.Abort()
			return
		}

		apiKey := strings.TrimSpace(c.GetHeader("X-API-Key"))
		if len(apiKey) > 0 && subtle.ConstantTimeCompare([]byte(apiKey), []byte(expected)) == 1 {
			c.Next()
			return
		}
		c.JSON(http.StatusUnauthorized, gin.H{
			"error": "Unauthorized",
		})
		c.Abort()
	}
}
