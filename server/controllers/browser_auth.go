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

func establishBrowserSession(c *gin.Context, response models.LoginResponse) error {
	previousRefresh, _ := c.Cookie(refreshCookieName())
	previousAccess, _ := c.Cookie(accessCookieName())
	flow, _ := c.Cookie(flowCookieName())
	if previousRefresh == response.RefreshToken {
		previousRefresh = ""
	}
	if previousAccess == response.Token {
		previousAccess = ""
	}
	if err := service.RevokeBrowserSession(previousRefresh, previousAccess, flow); err != nil {
		// Do not silently replace a browser session whose revocation
		// failed. The newly issued credentials have not been exposed.
		_ = service.LogoutSession(response.RefreshToken)
		return err
	}
	setBrowserCookie(c, flowCookieName(), "", -1)
	setBrowserCookie(c, refreshCookieName(), response.RefreshToken, 20*24*60*60)
	setBrowserCookie(c, accessCookieName(), response.Token, 72*60*60)
	c.Header("Cache-Control", "no-store")
	c.Header("Referrer-Policy", "no-referrer")
	return nil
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
	cfg, assertion, present, ok := inspectProxyRequest(c)
	if !ok { return }
	if present {
		// A password entered on a trusted proxy route is an explicit
		// proof-of-possession link, not an independent local session.
		if c.GetHeader("Authorization") != "" {
			forbidden(c)
			return
		}
		verified, ok := passwordUser(c)
		if !ok { return }
		user, err := service.LinkProxyAccount(cfg, assertion, verified)
		if err != nil {
			proxyAccountError(c, err)
			return
		}
		establishProxyBrowser(c, cfg, assertion, user)
		return
	}
	if response, ok := passwordSession(c); ok {
		if err := establishBrowserSession(c, response); err != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": "previous browser session could not be revoked"})
			return
		}
		c.JSON(http.StatusOK, browserResponse(response))
	}
}

func browserSession(c *gin.Context) {
	if !requireBrowserRequest(c) {
		return
	}
	c.Header("Cache-Control", "no-store")
	cfg, assertion, present, ok := inspectProxyRequest(c)
	if !ok { return }
	if present {
		if c.GetHeader("Authorization") != "" {
			forbidden(c)
			return
		}
		user, err := service.ResolveProxyAccount(cfg, assertion, true)
		if err != nil {
			proxyAccountError(c, err)
			return
		}
		establishProxyBrowser(c, cfg, assertion, user)
		return
	}
	if strings.HasPrefix(c.GetHeader(proxyContextHeader), "proxy_") {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "proxy authentication no longer present"})
		return
	}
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
	cfg, _, present, ok := inspectProxyRequest(c)
	if !ok { return }
	refresh, _ := c.Cookie(refreshCookieName())
	access, _ := c.Cookie(accessCookieName())
	flow, _ := c.Cookie(flowCookieName())
	c.Header("Cache-Control", "no-store")
	if err := service.RevokeBrowserSession(refresh, access, flow); err != nil {
		// Keep the HttpOnly credentials on failure so a retry can revoke
		// the actual session. Do not claim success after losing the handle.
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "session revocation failed"})
		return
	}
	clearBrowserCookies(c)
	setBrowserCookie(c, flowCookieName(), "", -1)
	if present {
		// Hammond has no authority to end the proxy's session. Return
		// an explicit instruction rather than claim that SSO has ended.
		c.JSON(http.StatusOK, gin.H{"proxyManaged": true, "logoutUrl": cfg.LogoutURL})
		return
	}
	c.Status(http.StatusNoContent)
}
