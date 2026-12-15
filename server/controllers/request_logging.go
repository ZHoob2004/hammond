package controllers

import (
	"log"
	"net/http"
	"runtime/debug"

	"github.com/gin-gonic/gin"
)

// The request path template is registered by the server, not supplied by
// the requester. Never log cookies, headers, bodies, IDs, or query strings
// (in particular the OIDC callback code and state).
func SafeRequestLogger(logger *log.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Next()
		route := c.FullPath()
		if route == "" {
			route = "(unmatched)"
		}
		logger.Printf("http %q %s %d", c.Request.Method, route, c.Writer.Status())
	}
}

// Gin's built-in recovery can dump the full request including Cookie in
// debug mode or on a broken connection. Disable that dump and never log
// the panic value itself, which can contain credentials.
func SafeRecovery(logger *log.Logger) gin.HandlerFunc {
	return gin.CustomRecoveryWithWriter(nil, func(c *gin.Context, _ interface{}) {
		logger.Printf("panic on %s\n%s", c.FullPath(), debug.Stack())
		c.AbortWithStatus(http.StatusInternalServerError)
	})
}
