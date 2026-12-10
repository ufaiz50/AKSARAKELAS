package middleware

import "github.com/gin-gonic/gin"

func Xss() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Next()
	}
}
