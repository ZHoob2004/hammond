package controllers_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"hammond/internal/testfixture"
)

func TestBrowserSessionCookiesAndCSRF(t *testing.T) {
	t.Setenv("HAMMOND_INSECURE_HTTP", "")
	t.Setenv("HAMMOND_PUBLIC_URL", "https://hammond.example.test")
	t.Setenv("HAMMOND_OIDC_ENABLED", "")
	h := newAPIHarness(t, true)
	call := func(method, path string, body any, cookies []*http.Cookie, csrf, origin string, want int) *httptest.ResponseRecorder {
		t.Helper()
		data, _ := json.Marshal(body)
		req := httptest.NewRequest(method, "https://hammond.example.test/api"+path, bytes.NewReader(data))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Hammond-CSRF", csrf)
		req.Header.Set("Origin", origin)
		for _, cookie := range cookies {
			req.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		h.router.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s %s: got %d want %d: %s", method, path, w.Code, want, w.Body.String())
		}
		return w
	}
	origin := "https://hammond.example.test"
	credentials := map[string]string{"email": testfixture.AdminEmail, "password": testfixture.Password}
	call("POST", "/auth/browser/login", credentials, nil, "", origin, 403)
	call("POST", "/auth/browser/login", credentials, nil, "1", "https://other.example.test", 403)
	login := call("POST", "/auth/browser/login", credentials, nil, "1", origin, 200)
	meta := decode[map[string]any](t, login.Body.Bytes())
	if meta["sessionId"] == nil || meta["token"] != nil || meta["refreshToken"] != nil || meta["role"] != "ADMIN" {
		t.Fatal("browser response leaked credentials or omitted session identity")
	}
	var access, refresh *http.Cookie
	for _, cookie := range login.Result().Cookies() {
		if !cookie.HttpOnly || !cookie.Secure || cookie.Domain != "" || cookie.Path != "/" || cookie.SameSite != http.SameSiteLaxMode {
			t.Fatalf("unsafe cookie attributes: %s", cookie.Name)
		}
		switch cookie.Name {
		case "__Host-hammond_access":
			access = cookie
		case "__Host-hammond_refresh":
			refresh = cookie
		}
	}
	if access == nil || refresh == nil || access.MaxAge != 72*60*60 || refresh.MaxAge != 20*24*60*60 {
		t.Fatal("missing session cookies")
	}
	cookies := []*http.Cookie{access, refresh}
	call("GET", "/me", nil, cookies, "", "", 200)
	settings := map[string]any{"currency": "USD", "distanceUnit": 0}
	call("POST", "/settings", settings, cookies, "", origin, 403)
	call("POST", "/settings", settings, cookies, "1", "https://evil.example.test", 403)
	call("POST", "/settings", settings, cookies, "1", origin, 200)
	call("POST", "/auth/browser/session", nil, cookies, "", origin, 403)
	renewed := call("POST", "/auth/browser/session", nil, []*http.Cookie{refresh}, "1", origin, 200)
	if got := decode[map[string]any](t, renewed.Body.Bytes()); got["sessionId"] != meta["sessionId"] {
		t.Fatal("cache ID changed during refresh")
	}
	for _, cookie := range renewed.Result().Cookies() {
		if cookie.Name == refresh.Name {
			t.Fatal("absolute refresh lifetime was renewed")
		}
	}
	call("POST", "/auth/browser/logout", nil, cookies, "", origin, 403)
	logout := call("POST", "/auth/browser/logout", nil, cookies, "1", origin, 204)
	if len(logout.Result().Cookies()) < 2 {
		t.Fatal("logout failed to clear browser cookies")
	}
	h.request(t, "GET", "/me", access.Value, nil, 401)
	h.request(t, "POST", "/refresh", "", map[string]string{"refreshToken": refresh.Value}, 401)
	call("POST", "/auth/browser/session", nil, cookies, "1", origin, 401)
	config := call("GET", "/auth/oidc/config", nil, nil, "", "", 200)
	if got := decode[map[string]any](t, config.Body.Bytes()); got["enabled"] != false {
		t.Fatal("OIDC must be disabled by default")
	}
	t.Setenv("HAMMOND_OIDC_ENABLED", "true")
	t.Setenv("HAMMOND_OIDC_ISSUER", "http://provider.example.test")
	call("POST", "/auth/oidc/start", map[string]string{}, nil, "1", origin, 503)
	// Invalid provider configuration must not break local password auth.
	call("POST", "/auth/browser/login", credentials, nil, "1", origin, 200)
}
