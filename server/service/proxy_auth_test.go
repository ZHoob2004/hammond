package service

import (
	"net/http/httptest"
	"testing"
)

func configureProxy(t *testing.T) {
	t.Helper()
	t.Setenv("HAMMOND_PROXY_AUTH_ENABLED", "true")
	t.Setenv("HAMMOND_PROXY_AUTH_TRUSTED_PROXIES", "192.0.2.10/32, 2001:db8::10")
	t.Setenv("HAMMOND_PUBLIC_URL", "https://hammond.example.test")
	t.Setenv("HAMMOND_INSECURE_HTTP", "")
	t.Setenv("HAMMOND_PROXY_AUTH_NAMESPACE", "")
	t.Setenv("HAMMOND_PROXY_AUTH_USER_HEADER", "")
	t.Setenv("HAMMOND_PROXY_AUTH_EMAIL_HEADER", "")
	t.Setenv("HAMMOND_PROXY_AUTH_AUTO_LINK", "")
	t.Setenv("HAMMOND_PROXY_AUTH_AUTO_PROVISION", "")
	t.Setenv("HAMMOND_PROXY_AUTH_LOGOUT_URL", "")
}

func TestProxyConfigRejectsUnsafeTrust(t *testing.T) {
	configureProxy(t)
	cfg, err := LoadProxyAuthConfig()
	if err != nil || !cfg.Enabled || cfg.AutoLink || cfg.AutoProvision || cfg.Namespace != "authelia" ||
		cfg.UserHeader != "Remote-User" || cfg.EmailHeader != "Remote-Email" {
		t.Fatal("unexpected defaults", err)
	}
	for _, invalid := range []struct{ key, value string }{
		{"HAMMOND_PROXY_AUTH_TRUSTED_PROXIES", ""},
		{"HAMMOND_PROXY_AUTH_TRUSTED_PROXIES", "0.0.0.0/0"},
		{"HAMMOND_PROXY_AUTH_TRUSTED_PROXIES", "::/0"},
		{"HAMMOND_PROXY_AUTH_TRUSTED_PROXIES", "192.0.2.10/32,bad"},
		{"HAMMOND_PROXY_AUTH_TRUSTED_PROXIES", "traefik"},
		{"HAMMOND_PROXY_AUTH_USER_HEADER", "Authorization"},
		{"HAMMOND_PROXY_AUTH_USER_HEADER", "X-Forwarded-For"},
		{"HAMMOND_PROXY_AUTH_USER_HEADER", "Remote-Email"},
		{"HAMMOND_PROXY_AUTH_USER_HEADER", "Remote-User\r\n"},
		{"HAMMOND_PROXY_AUTH_NAMESPACE", "bad namespace"},
		{"HAMMOND_PUBLIC_URL", "http://hammond.example.test"},
		{"HAMMOND_PUBLIC_URL", "https://hammond.example.test/path"},
		{"HAMMOND_INSECURE_HTTP", "true"},
		{"HAMMOND_PROXY_AUTH_LOGOUT_URL", "javascript:alert(1)"},
		{"HAMMOND_PROXY_AUTH_LOGOUT_URL", "https://user@auth.example.test/logout"},
	} {
		t.Run(invalid.key+"="+invalid.value, func(t *testing.T) {
			t.Setenv(invalid.key, invalid.value)
			if _, err := LoadProxyAuthConfig(); err == nil {
				t.Fatal("unsafe configuration accepted")
			}
		})
	}
	t.Setenv("HAMMOND_PROXY_AUTH_ENABLED", "")
	t.Setenv("HAMMOND_PROXY_AUTH_TRUSTED_PROXIES", "invalid")
	cfg, err = LoadProxyAuthConfig()
	if err != nil || cfg.Enabled { t.Fatal("disabled mode did not preserve local authentication", err) }
}

func TestProxyAssertionUsesImmediatePeerAndStrictHeaders(t *testing.T) {
	configureProxy(t)
	cfg, err := LoadProxyAuthConfig()
	if err != nil { t.Fatal(err) }
	for _, tc := range []struct {
		name, addr string
		users, emails []string
		present, invalid bool
	}{
		{"trusted IPv4", "192.0.2.10:12345", []string{"Alice"}, []string{"ALICE@example.test"}, true, false},
		{"trusted mapped IPv4", "[::ffff:192.0.2.10]:12345", []string{"Alice"}, nil, true, false},
		{"trusted IPv6", "[2001:db8::10]:12345", []string{"Alice"}, nil, true, false},
		{"untrusted", "192.0.2.11:12345", []string{"Alice"}, nil, false, true},
		{"malformed peer", "192.0.2.10", []string{"Alice"}, nil, false, true},
		{"bypass", "192.0.2.10:12345", nil, nil, false, false},
		{"empty bypass", "192.0.2.10:12345", []string{""}, []string{""}, false, false},
		{"email without user", "192.0.2.10:12345", nil, []string{"alice@example.test"}, false, true},
		{"duplicate user", "192.0.2.10:12345", []string{"Alice", "Alice"}, nil, false, true},
		{"joined user", "192.0.2.10:12345", []string{"Alice,Bob"}, nil, false, true},
		{"duplicate email", "192.0.2.10:12345", []string{"Alice"}, []string{"alice@example.test", "bob@example.test"}, false, true},
		{"invalid username", "192.0.2.10:12345", []string{"Alice Bob"}, nil, false, true},
		{"invalid email", "192.0.2.10:12345", []string{"Alice"}, []string{"Alice <alice@example.test>"}, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest("GET", "https://hammond.example.test/api/me", nil)
			req.RemoteAddr = tc.addr
			req.Header.Set("X-Forwarded-For", "192.0.2.10")
			req.Header.Set("X-Real-IP", "192.0.2.10")
			req.Header.Set("Forwarded", "for=192.0.2.10")
			for _, v := range tc.users { req.Header.Add("Remote-User", v) }
			for _, v := range tc.emails { req.Header.Add("Remote-Email", v) }
			assertion, present, err := cfg.InspectProxyAssertion(req)
			if present != tc.present || (err != nil) != tc.invalid {
				t.Fatalf("presence=%v error=%v", present, err)
			}
			if present && assertion.Subject != "Alice" { t.Fatal("username case was modified") }
			if tc.name == "trusted IPv4" && assertion.Email != "alice@example.test" {
				t.Fatal("email was not normalized")
			}
		})
	}
	req := httptest.NewRequest("GET", "/api/me", nil)
	req.RemoteAddr = "192.0.2.10:12345"
	req.Header["Remote-User"] = []string{"Alice"}
	req.Header["remote-user"] = []string{"Bob"}
	if _, _, err := cfg.InspectProxyAssertion(req); err == nil { t.Fatal("case-varied duplicate accepted") }

	t.Setenv("HAMMOND_PROXY_AUTH_USER_HEADER", "X-Auth-Request-User")
	t.Setenv("HAMMOND_PROXY_AUTH_EMAIL_HEADER", "X-Auth-Request-Email")
	cfg, err = LoadProxyAuthConfig()
	if err != nil { t.Fatal(err) }
	req.Header.Set("X-Auth-Request-User", "custom-user")
	req.Header.Set("X-Auth-Request-Email", "custom@example.test")
	got, present, err := cfg.InspectProxyAssertion(req)
	if err != nil || !present || got.Subject != "custom-user" { t.Fatal("custom header configuration failed", err) }
}
