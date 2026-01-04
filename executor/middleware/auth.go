package middleware

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/lingcetech/visiobotclient/executor/global"
)

// AuthMiddleware validates the security token
func AuthMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		// Skip auth for health check
		if c.Request.URL.Path == "/api/v1/health" {
			c.Next()
			return
		}

		token := c.GetHeader("X-Executor-Token")
		if token == "" {
			token = c.Query("token")
		}

		if token != global.ExecutorToken {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"error": "invalid or missing token",
			})
			return
		}

		c.Next()
	}
}
