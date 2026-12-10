package middleware

import (
	"os"
	"strings"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
)

func allowedCorsOrigins() []string {
	seen := make(map[string]struct{}, 12)
	origins := make([]string, 0, 12)
	if gin.Mode() != gin.ReleaseMode {
		defaults := []string{
			"http://127.0.0.1",
			"http://127.0.0.1:3000",
			"http://127.0.0.1:3001",
			"http://127.0.0.1:8001",
			"http://localhost",
			"http://localhost:3000",
			"http://localhost:3001",
			"http://localhost:8001",
		}
		for _, o := range defaults {
			seen[o] = struct{}{}
			origins = append(origins, o)
		}
	}
	if extra := strings.TrimSpace(os.Getenv("CORS_ALLOWED_ORIGINS")); extra != "" {
		for _, part := range strings.Split(extra, ",") {
			origin := strings.TrimSpace(part)
			if origin == "" {
				continue
			}
			if _, exists := seen[origin]; !exists {
				seen[origin] = struct{}{}
				origins = append(origins, origin)
			}
		}
	}
	return origins
}

func Cors() gin.HandlerFunc {
	return cors.New(cors.Config{
		AllowOrigins:     allowedCorsOrigins(),
		AllowMethods:     []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Accept", "Authorization", "X-API-Key", "X-Requested-With"},
		ExposeHeaders:    []string{"Set-Cookie"},
		AllowCredentials: true,
		MaxAge:           12 * time.Hour,
	})
}
