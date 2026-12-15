package controllers

import (
	"context"
	"crypto/subtle"
	"net/http"
	"net/url"
	"strings"
	"time"

	"hammond/db"
	"hammond/service"

	"github.com/gin-gonic/gin"
)

type oidcLoader func() (*service.OIDCClient, error)

func registerOIDCRoutes(router *gin.RouterGroup) {
	registerOIDCRoutesWithClient(router, func() (*service.OIDCClient, error) {
		cfg, err := service.LoadOIDCConfig()
		if err != nil {
			return nil, err
		}
		return service.NewOIDCClient(cfg), nil
	})
}

func registerOIDCRoutesWithClient(router *gin.RouterGroup, load oidcLoader) {
	router.GET("/auth/oidc/config", func(c *gin.Context) {
		client, err := load()
		c.Header("Cache-Control", "no-store")
		if err != nil {
			c.JSON(http.StatusOK, gin.H{"enabled": false})
			return
		}
		c.JSON(http.StatusOK, gin.H{"enabled": true, "label": client.Config.Label, "autoLink": client.Config.AutoLink, "autoProvision": client.Config.AutoProvision})
	})
	router.POST("/auth/oidc/start", func(c *gin.Context) {
		startOIDC(c, load, false)
	})
	router.GET("/auth/oidc/callback", func(c *gin.Context) {
		finishOIDC(c, load)
	})
	router.GET("/auth/oidc/link", AuthMiddleware(true), func(c *gin.Context) {
		client, err := load()
		if err != nil {
			c.JSON(http.StatusOK, gin.H{"enabled": false})
			return
		}
		linked, canLink, err := service.OIDCLinkStatus(client.Config.Issuer, c.MustGet("userModel").(db.User))
		if err != nil {
			c.Status(http.StatusServiceUnavailable)
			return
		}
		c.JSON(http.StatusOK, gin.H{"enabled": true, "label": client.Config.Label, "linked": linked, "canLink": canLink})
	})
	router.POST("/auth/oidc/link/start", AuthMiddleware(true), func(c *gin.Context) {
		startOIDC(c, load, true)
	})
}

func safeOIDCReturn(raw string) string {
	if raw == "" || len(raw) > 2048 || !strings.HasPrefix(raw, "/") || strings.ContainsAny(raw, "\\\r\n\t") {
		return "/"
	}
	u, err := url.ParseRequestURI(raw)
	if err != nil || u.IsAbs() || u.Host != "" || strings.HasPrefix(u.Path, "//") ||
		strings.ContainsAny(u.Path, "\\\r\n\t") || strings.HasPrefix(u.Path, "/api/") ||
		u.Path == "/logout" || u.Path == "/login" || u.Path == "/initialize" {
		return "/"
	}
	return raw
}

func startOIDC(c *gin.Context, load oidcLoader, link bool) {
	if !requireBrowserRequest(c) {
		return
	}
	c.Header("Cache-Control", "no-store")
	_, _, present, ok := inspectProxyRequest(c)
	if !ok { return }
	if present {
		c.JSON(http.StatusConflict, gin.H{"error": "OIDC requires a route without proxy identity headers"})
		return
	}
	client, err := load()
	if err != nil || !secureBrowserCookies() {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "OIDC unavailable"})
		return
	}
	// Local administrator bootstrap is always required.
	if canInitialize, err := db.CanInitializeSystem(); canInitialize || err != db.ErrAlreadyInitialized {
		c.JSON(http.StatusForbidden, gin.H{"error": "initialize Hammond first"})
		return
	}
	var req struct {
		ReturnTo string `json:"returnTo"`
		Password string `json:"password"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.Status(http.StatusBadRequest)
		return
	}
	flow := db.OIDCFlow{
		Issuer: client.Config.Issuer, ClientID: client.Config.ClientID, RedirectURL: client.Config.RedirectURL(),
		ReturnTo: safeOIDCReturn(req.ReturnTo), ExpiresAt: time.Now().UTC().Add(10*time.Minute),
	}
	if link {
		flow.LinkUserID = c.GetString("userId")
		refresh, _ := c.Cookie(refreshCookieName())
		if service.AuthorizeOIDCLink(flow.LinkUserID, refresh, req.Password) != nil {
			c.JSON(http.StatusForbidden, gin.H{"error": "current local password and browser session required"})
			return
		}
		flow.LinkSession = service.OIDCFlowDigest(refresh)
		flow.ReturnTo = "/settings"
	}
	state, err1 := service.RandomOIDCValue()
	browser, err2 := service.RandomOIDCValue()
	nonce, err3 := service.RandomOIDCValue()
	verifier, err4 := service.RandomOIDCValue()
	if err1 != nil || err2 != nil || err3 != nil || err4 != nil {
		c.Status(http.StatusServiceUnavailable)
		return
	}
	// Reuse a browser binding only to invalidate a previously outstanding
	// transaction. The state, nonce and PKCE verifier are always fresh.
	if old, _ := c.Cookie(flowCookieName()); len(old) == 43 {
		browser = old
	}
	flow.StateDigest, flow.BrowserDigest = service.OIDCFlowDigest(state), service.OIDCFlowDigest(browser)
	flow.Nonce, flow.Verifier = nonce, verifier
	ctx, cancel := context.WithTimeout(c.Request.Context(), 20*time.Second)
	defer cancel()
	target, err := client.AuthorizationURL(ctx, state, nonce, verifier, link)
	if err != nil || service.SaveOIDCFlow(flow) != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "OIDC provider unavailable"})
		return
	}
	setBrowserCookie(c, flowCookieName(), browser, 10*60)
	c.JSON(http.StatusOK, gin.H{"url": target})
}

func finishOIDC(c *gin.Context, load oidcLoader) {
	c.Header("Cache-Control", "no-store")
	c.Header("Referrer-Policy", "no-referrer")
	failure := "/login?oidcError=1"
	fail := func() { c.Redirect(http.StatusSeeOther, failure) }
	if !secureBrowserCookies() {
		fail()
		return
	}
	browser, _ := c.Cookie(flowCookieName())
	setBrowserCookie(c, flowCookieName(), "", -1)
	_, _, present, ok := inspectProxyRequest(c)
	if !ok { return }
	if present {
		// Do not establish an independent OIDC cookie under an
		// authoritative proxy identity, even during a pending callback.
		_ = service.RevokeBrowserSession("", "", browser)
		fail()
		return
	}
	query := c.Request.URL.Query()
	if len(query["state"]) != 1 {
		fail()
		return
	}
	flow, err := service.ConsumeOIDCFlow(query.Get("state"), browser)
	if err != nil {
		fail()
		return
	}
	if flow.LinkUserID != "" {
		failure = "/settings?oidcError=1"
	}
	client, err := load()
	if err != nil || flow.Issuer != client.Config.Issuer || flow.ClientID != client.Config.ClientID ||
		flow.RedirectURL != client.Config.RedirectURL() || query.Get("error") != "" ||
		len(query["code"]) != 1 || query.Get("code") == "" ||
		(query.Has("iss") && (len(query["iss"]) != 1 || query.Get("iss") != flow.Issuer)) {
		fail()
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 30*time.Second)
	defer cancel()
	claims, err := client.Exchange(ctx, query.Get("code"), flow.Verifier, flow.Nonce)
	if err != nil {
		fail()
		return
	}
	if flow.LinkUserID != "" {
		refresh, _ := c.Cookie(refreshCookieName())
		if subtle.ConstantTimeCompare([]byte(flow.LinkSession), []byte(service.OIDCFlowDigest(refresh))) != 1 ||
			service.LinkOIDCAccount(claims, flow.LinkUserID, refresh) != nil {
			fail()
			return
		}
		c.Redirect(http.StatusSeeOther, "/settings?oidcLinked=1")
		return
	}
	user, err := service.ResolveOIDCAccount(claims, client.Config.AutoLink, client.Config.AutoProvision)
	if err != nil {
		fail()
		return
	}
	response, err := service.IssueSession(user)
	if err != nil {
		fail()
		return
	}
	if err := establishBrowserSession(c, response); err != nil {
		fail()
		return
	}
	c.Redirect(http.StatusSeeOther, safeOIDCReturn(flow.ReturnTo))
}
