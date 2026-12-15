package controllers

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"os"
	"strings"

	"hammond/models"
	"hammond/service"

	"github.com/gin-gonic/gin"
)

// Cookies are host-only, HttpOnly and Secure by default, including when
// HTTPS terminates at a reverse proxy. Plain HTTP is an explicit opt-in
// for local deployments and is never permitted for OIDC.
func secureBrowserCookies() bool {
	return os.Getenv("HAMMOND_INSECURE_HTTP") != "true"
}

func browserCookieName(name string) string {
	if secureBrowserCookies() {
		return "__Host-hammond_" + name
	}
	return "hammond_" + name
}

func accessCookieName() string  { return browserCookieName("access") }
func refreshCookieName() string { return browserCookieName("refresh") }
func flowCookieName() string    { return browserCookieName("oidc_flow") }

func setBrowserCookie(c *gin.Context, name, value string, maxAge int) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name: name, Value: value, Path: "/", MaxAge: maxAge,
		HttpOnly: true, Secure: secureBrowserCookies(), SameSite: http.SameSiteLaxMode,
	})
}

func clearBrowserCookies(c *gin.Context) {
	setBrowserCookie(c, accessCookieName(), "", -1)
	setBrowserCookie(c, refreshCookieName(), "", -1)
}

func browserResponse(response models.LoginResponse) gin.H {
	// This identifier is for client cache isolation, not authentication.
	// It cannot be substituted for either bearer credential.
	sum := sha256.Sum256([]byte("hammond-browser-cache:" + response.RefreshToken))
	return gin.H{
		"name": response.Name, "email": response.Email, "role": response.Role,
		"sessionId": hex.EncodeToString(sum[:]),
	}
}

func establishBrowserSession(c *gin.Context, response models.LoginResponse) {
	if previous, _ := c.Cookie(refreshCookieName()); previous != "" && previous != response.RefreshToken {
		_ = service.LogoutSession(previous)
	}
	setBrowserCookie(c, refreshCookieName(), response.RefreshToken, 20*24*60*60)
	setBrowserCookie(c, accessCookieName(), response.Token, 72*60*60)
	c.Header("Cache-Control", "no-store")
	c.Header("Referrer-Policy", "no-referrer")
}

// A cross-origin HTML form cannot supply this non-simple header. There
// is no CORS grant for API requests. Also reject cross-site fetches and
// a mismatched Origin when a canonical deployment origin is configured.
func requireBrowserRequest(c *gin.Context) bool {
	origin := strings.TrimSpace(c.GetHeader("Origin"))
	public := strings.TrimRight(os.Getenv("HAMMOND_PUBLIC_URL"), "/")
	if c.GetHeader("X-Hammond-CSRF") != "1" ||
		c.GetHeader("Sec-Fetch-Site") == "cross-site" ||
		(origin != "" && (origin == "null" || (public != "" && origin != public))) {
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "same-origin browser request required"})
		return false
	}
	return true
}

func browserLogin(c *gin.Context) {
	if !requireBrowserRequest(c) {
		return
	}
	if response, ok := passwordSession(c); ok {
		establishBrowserSession(c, response)
		c.JSON(http.StatusOK, browserResponse(response))
	}
}

func browserSession(c *gin.Context) {
	if !requireBrowserRequest(c) {
		return
	}
	c.Header("Cache-Control", "no-store")
	refresh, _ := c.Cookie(refreshCookieName())
	access, _ := c.Cookie(accessCookieName())
	response, err := service.RefreshSession(refresh, access)
	if err != nil {
		clearBrowserCookies(c)
		c.JSON(http.StatusUnauthorized, gin.H{})
		return
	}
	if response.Token != access {
		setBrowserCookie(c, accessCookieName(), response.Token, 72*60*60)
	}
	// Never renew the absolute lifetime of the refresh cookie.
	c.JSON(http.StatusOK, browserResponse(response))
}

func browserLogout(c *gin.Context) {
	if !requireBrowserRequest(c) {
		return
	}
	refresh, _ := c.Cookie(refreshCookieName())
	clearBrowserCookies(c)
	setBrowserCookie(c, flowCookieName(), "", -1)
	c.Header("Cache-Control", "no-store")
	if refresh != "" {
		if err := service.LogoutSession(refresh); err != nil && err != service.ErrInvalidSession {
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": "session revocation failed"})
			return
		}
	}
	c.Status(http.StatusNoContent)
}
