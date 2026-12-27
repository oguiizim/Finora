package auth

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

const UserIDContextKey = "userID"

func RequireAuthentication(tokens *TokenManager) gin.HandlerFunc {
	return func(c *gin.Context) {
		token, _ := c.Cookie("finora_access")
		if token == "" {
			parts := strings.Fields(c.GetHeader("Authorization"))
			if len(parts) == 2 && strings.EqualFold(parts[0], "Bearer") {
				token = parts[1]
			}
		}
		if token == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "authentication required"})
			return
		}
		userID, err := tokens.ValidateAccessToken(token)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid or expired access token"})
			return
		}
		c.Set(UserIDContextKey, userID)
		c.Next()
	}
}

func UserID(c *gin.Context) int64 { return c.MustGet(UserIDContextKey).(int64) }
