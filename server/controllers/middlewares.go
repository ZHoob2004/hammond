package controllers

import (
	"net/http"
	"strings"

	"hammond/service"

	"github.com/gin-gonic/gin"
)

// Accept the historical raw Authorization value and standard Bearer syntax.
// Resources require either an explicit bearer header or a browser cookie.
// Cookie-authenticated writes also require the same-origin CSRF header.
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
		cfg, assertion, present, ok := inspectProxyRequest(c)
		if !ok { return }
		if present {
			authenticateProxyRequest(c, cfg, assertion)
			return
		}
		// A page that was authenticated by a proxy must never silently
		// fall back to a stale local cookie if its assertion disappears.
		if strings.HasPrefix(c.GetHeader(proxyContextHeader), "proxy_") {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "proxy authentication no longer present"})
			return
		}
		token := authorizationToken(c)
		if c.GetHeader("Authorization") == "" {
			token, _ = c.Cookie(accessCookieName())
			if token != "" && c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead && c.Request.Method != http.MethodOptions {
				if !requireBrowserRequest(c) {
					return
				}
			}
		}
		user, err := service.AuthenticateAccess(token)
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
