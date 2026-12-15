package controllers_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"hammond/db"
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
	login = call("POST", "/auth/browser/login", credentials, nil, "1", origin, 200)
	readCookies := func(w *httptest.ResponseRecorder) (*http.Cookie, *http.Cookie) {
		t.Helper()
		var a, r *http.Cookie
		for _, cookie := range w.Result().Cookies() {
			switch cookie.Name {
			case "__Host-hammond_access":
				a = cookie
			case "__Host-hammond_refresh":
				r = cookie
			}
		}
		if a == nil || r == nil { t.Fatal("missing login cookies") }
		return a, r
	}
	access, refresh = readCookies(login)
	// Even with a missing refresh cookie, replacing the browser session
	// revokes the old access grant and its parent refresh session.
	replacement := call("POST", "/auth/browser/login", credentials, []*http.Cookie{access}, "1", origin, 200)
	h.request(t, "GET", "/me", access.Value, nil, 401)
	h.request(t, "POST", "/refresh", "", map[string]string{"refreshToken": refresh.Value}, 401)
	access, refresh = readCookies(replacement)
	call("POST", "/auth/browser/logout", nil, []*http.Cookie{access}, "1", origin, 204)
	h.request(t, "GET", "/me", access.Value, nil, 401)
	h.request(t, "POST", "/refresh", "", map[string]string{"refreshToken": refresh.Value}, 401)

	// A database failure must not destroy the browser's only means of
	// retrying revocation. The response must not advertise logout success.
	login = call("POST", "/auth/browser/login", credentials, nil, "1", origin, 200)
	access, refresh = readCookies(login)
	cookies = []*http.Cookie{access, refresh}
	if err := db.DB.Exec("CREATE TRIGGER fail_session_revocation BEFORE DELETE ON auth_sessions BEGIN SELECT RAISE(ABORT, 'test revocation failure'); END").Error; err != nil {
		t.Fatal(err)
	}
	failed := call("POST", "/auth/browser/logout", nil, cookies, "1", origin, 503)
	if len(failed.Result().Cookies()) != 0 { t.Fatal("failed logout discarded retry credentials") }
	call("GET", "/me", nil, cookies, "", "", 200)
	if err := db.DB.Exec("DROP TRIGGER fail_session_revocation").Error; err != nil { t.Fatal(err) }
	call("POST", "/auth/browser/logout", nil, cookies, "1", origin, 204)
	h.request(t, "GET", "/me", access.Value, nil, 401)
	h.request(t, "POST", "/refresh", "", map[string]string{"refreshToken": refresh.Value}, 401)
}
