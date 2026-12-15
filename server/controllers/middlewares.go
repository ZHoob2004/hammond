package controllers

import (
	"net/http"
	"strings"

	"hammond/service"

	"github.com/gin-gonic/gin"
)

// Accept the historical raw Authorization value and standard Bearer syntax.
// All resources, including attachments, require a header credential.
// Never accept bearer credentials from URL query parameters.
func authorizationToken(c *gin.Context) string {
	header := strings.TrimSpace(c.GetHeader("Authorization"))
	if header != "" {
		if strings.HasPrefix(strings.ToLower(header), "bearer ") {
			return strings.TrimSpace(header[7:])
		}
		return header
	}
	return ""
}

func AuthMiddleware(auto401 bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		user, err := service.AuthenticateAccess(authorizationToken(c))
		if err != nil {
			if auto401 {
				c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "authentication required"})
			}
			return
		}
		c.Set("userId", user.ID)
		c.Set("userModel", user)
		c.Header("Cache-Control", "no-store")
		c.Next()
	}
}
