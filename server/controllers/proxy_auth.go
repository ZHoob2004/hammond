package controllers

import (
	"errors"
	"net/http"

	"hammond/db"
	"hammond/service"

	"github.com/gin-gonic/gin"
)

const proxyContextHeader = "X-Hammond-Session"

func inspectProxyRequest(c *gin.Context) (service.ProxyAuthConfig, service.ProxyAssertion, bool, bool) {
	cfg, err := service.LoadProxyAuthConfig()
	if err != nil {
		c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"error": "invalid proxy authentication configuration"})
		return cfg, service.ProxyAssertion{}, false, false
	}
	assertion, present, err := cfg.InspectProxyAssertion(c.Request)
	if err != nil {
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "untrusted or invalid proxy identity"})
		return cfg, assertion, false, false
	}
	return cfg, assertion, present, true
}

func proxyAccountError(c *gin.Context, err error) {
	status := http.StatusServiceUnavailable
	code := "proxy_unavailable"
	message := "proxy account resolution unavailable"
	switch {
	case errors.Is(err, service.ErrProxyLinkRequired):
		status, code, message = http.StatusForbidden, "proxy_link_required", "sign in with your local password to link this proxy account"
	case errors.Is(err, service.ErrProxyLinkConflict):
		status, code, message = http.StatusForbidden, "proxy_link_conflict", "proxy identity conflicts with an existing account link"
	case errors.Is(err, service.ErrProxyAccount), errors.Is(err, service.ErrProxyAssertion):
		status, code, message = http.StatusForbidden, "proxy_account_unavailable", "proxy account unavailable"
	}
	c.AbortWithStatusJSON(status, gin.H{"error": message, "code": code})
}

func proxyAuthConfig(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	cfg, _, present, ok := inspectProxyRequest(c)
	if !ok { return }
	c.JSON(http.StatusOK, gin.H{"enabled": cfg.Enabled, "asserted": present})
}

// Headers are the authority on a proxy-authenticated request. This
// marker is only a consistency check against the UI's current account,
// never a credential. Require it on every protected API request.
func authenticateProxyRequest(c *gin.Context, cfg service.ProxyAuthConfig, assertion service.ProxyAssertion) {
	if c.GetHeader("Authorization") != "" {
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "mixed proxy and bearer authentication"})
		return
	}
	user, err := service.ResolveProxyAccount(cfg, assertion, false)
	if err != nil {
		proxyAccountError(c, err)
		return
	}
	context := c.Request.Header.Values(proxyContextHeader)
	if len(context) != 1 || context[0] != service.ProxyCacheID(cfg, assertion, user.ID) {
		c.AbortWithStatusJSON(http.StatusConflict, gin.H{"error": "proxy account changed; validate browser session again"})
		return
	}
	if c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead && c.Request.Method != http.MethodOptions {
		if !requireBrowserRequest(c) { return }
	}
	c.Set("userId", user.ID)
	c.Set("userModel", user)
	c.Header("Cache-Control", "no-store")
	c.Next()
}

func establishProxyBrowser(c *gin.Context, cfg service.ProxyAuthConfig, assertion service.ProxyAssertion, user db.User) {
	// Remove any independent browser session and pending OIDC flow before
	// switching the UI to a proxy-managed identity. Never mint a token.
	refresh, _ := c.Cookie(refreshCookieName())
	access, _ := c.Cookie(accessCookieName())
	flow, _ := c.Cookie(flowCookieName())
	if err := service.RevokeBrowserSession(refresh, access, flow); err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "previous browser session could not be revoked"})
		return
	}
	if refresh != "" || access != "" { clearBrowserCookies(c) }
	if flow != "" { setBrowserCookie(c, flowCookieName(), "", -1) }
	c.Header("Cache-Control", "no-store")
	c.Header("Referrer-Policy", "no-referrer")
	c.JSON(http.StatusOK, gin.H{
		"name": user.Name, "email": user.Email, "role": user.RoleDetail().Key,
		"sessionId": service.ProxyCacheID(cfg, assertion, user.ID),
		"authMethod": "proxy", "logoutUrl": cfg.LogoutURL,
	})
}
