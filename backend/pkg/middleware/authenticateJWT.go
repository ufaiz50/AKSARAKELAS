package middleware

import (
	"fmt"
	"golang-rest-api-template/pkg/auth"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt"
)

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

		c.Set("user_id", claims.UserID)
		c.Set("username", claims.Username)
		c.Set("role", claims.Role)
		c.Set("school_id", claims.SchoolID)
		c.Set("impersonated_by", claims.ImpersonatedBy)
		c.Set("user", map[string]any{
			"user_id":         claims.UserID,
			"username":        claims.Username,
			"role":            claims.Role,
			"school_id":       claims.SchoolID,
			"impersonated_by": claims.ImpersonatedBy,
		})
		c.Next()
	}
}
