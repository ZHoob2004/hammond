package controllers_test

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
	"time"

	"hammond/db"
	"hammond/internal/testfixture"
	"hammond/models"
)

func TestSessionTypeExpiryAndRevocation(t *testing.T) {
	h := newAPIHarness(t, true)
	admin := h.login(t, testfixture.AdminEmail, testfixture.Password)
	driver := h.login(t, testfixture.DriverEmail, testfixture.Password)
	if !strings.HasPrefix(admin.Token, "ha_") || !strings.HasPrefix(admin.RefreshToken, "hr_") ||
		len(admin.Token) != 46 || len(admin.RefreshToken) != 46 || admin.Token == driver.Token {
		t.Fatal("unexpected credential type or length")
	}
	// Use the real API and database to check type separation and storage.
	refresh := func(auth models.LoginResponse, header string, want int) []byte {
		t.Helper()
		return h.request(t, "POST", "/refresh", header, map[string]string{"refreshToken": auth.RefreshToken}, want)
	}
	h.request(t, "GET", "/me", "Bearer "+admin.Token, nil, 200)
	h.request(t, "GET", "/me", admin.RefreshToken, nil, 401)
	h.request(t, "GET", "/me?access_token="+admin.Token, "", nil, 401)
	h.request(t, "GET", "/me", "invalid-token", nil, 401)
	h.request(t, "GET", "/me", "", nil, 401)
	h.request(t, "POST", "/refresh", admin.Token, map[string]string{"refreshToken": admin.Token}, 401)
	h.request(t, "POST", "/refresh", "", map[string]string{}, 401)
	h.send(t, "POST", "/refresh", "", "application/json", []byte("{"), 401)
	h.request(t, "POST", "/logout", "", map[string]string{"refreshToken": admin.Token}, 401)
	hash := func(value string) string {
		sum := sha256.Sum256([]byte(value))
		return hex.EncodeToString(sum[:])
	}
	var session db.AuthSession
	if err := db.DB.Where("digest = ?", hash(admin.RefreshToken)).Take(&session).Error; err != nil {
		t.Fatal(err)
	}
	if session.UserID != h.fixture.Admin.ID || !session.ExpiresAt.After(time.Now()) {
		t.Fatal("session belongs to wrong account or is expired")
	}
	var grant db.AuthAccessToken
	if err := db.DB.Where("digest = ?", hash(admin.Token)).Take(&grant).Error; err != nil {
		t.Fatal(err)
	}
	if grant.SessionDigest != session.Digest || grant.ExpiresAt.After(session.ExpiresAt) {
		t.Fatal("invalid grant relationship")
	}

	// A header from another account cannot determine refresh identity.
	reused := decode[models.LoginResponse](t, refresh(admin, admin.Token, 200))
	if reused.Token != admin.Token || reused.RefreshToken != admin.RefreshToken {
		t.Fatal("valid same-session grant was not reused")
	}
	otherHeader := decode[models.LoginResponse](t, refresh(admin, driver.Token, 200))
	if otherHeader.Email != admin.Email {
		t.Fatal("refresh identity came from the access header")
	}
	if err := db.DB.Model(&db.AuthAccessToken{}).Where("digest = ?", grant.Digest).
		Update("expires_at", time.Now().Add(-time.Hour)).Error; err != nil {
		t.Fatal(err)
	}
	h.request(t, "GET", "/me", admin.Token, nil, 401)
	renewed := decode[models.LoginResponse](t, refresh(admin, "", 200))
	if renewed.Token == admin.Token || renewed.RefreshToken != admin.RefreshToken {
		t.Fatal("expired access was not renewed")
	}
	h.request(t, "GET", "/me", renewed.Token, nil, 200)
	h.request(t, "POST", "/logout", "", map[string]string{"refreshToken": admin.RefreshToken}, 204)
	h.request(t, "POST", "/logout", "", map[string]string{"refreshToken": admin.RefreshToken}, 204)
	h.request(t, "GET", "/me", renewed.Token, nil, 401)
	h.request(t, "GET", "/me", otherHeader.Token, nil, 401)
	refresh(admin, "", 401)

	// Revoking one session must not affect a different account/session.
	h.request(t, "GET", "/me", driver.Token, nil, 200)
	admin = h.login(t, testfixture.AdminEmail, testfixture.Password)
	second := h.login(t, testfixture.AdminEmail, testfixture.Password)
	h.request(t, "POST", "/changePassword", admin.Token, map[string]string{
		"oldPassword": testfixture.Password, "newPassword": "changed-security-test-password",
	}, 200)
	h.request(t, "GET", "/me", admin.Token, nil, 401)
	h.request(t, "GET", "/me", second.Token, nil, 401)
	refresh(second, "", 401)
	admin = h.login(t, testfixture.AdminEmail, "changed-security-test-password")
	h.request(t, "POST", "/users/"+h.fixture.Driver.ID+"/disable", admin.Token, nil, 200)
	h.request(t, "GET", "/me", driver.Token, nil, 401)
	refresh(driver, "", 401)
	h.request(t, "POST", "/users/"+h.fixture.Driver.ID+"/enable", admin.Token, nil, 200)
	h.request(t, "GET", "/me", driver.Token, nil, 401)
	driver = h.login(t, testfixture.DriverEmail, testfixture.Password)

	// Current roles, not roles cached in a credential, govern access.
	h.request(t, "POST", "/settings", driver.Token, map[string]any{"currency": "USD", "distanceUnit": 0}, 403)
	if err := db.DB.Model(&db.User{}).Where("id = ?", h.fixture.Driver.ID).Update("role", db.ADMIN).Error; err != nil {
		t.Fatal(err)
	}
	h.request(t, "POST", "/settings", driver.Token, map[string]any{"currency": "USD", "distanceUnit": 0}, 200)
	if err := db.DB.Model(&db.AuthSession{}).Where("digest = ?", hash(driver.RefreshToken)).
		Update("expires_at", time.Now().Add(-time.Hour)).Error; err != nil {
		t.Fatal(err)
	}
	h.request(t, "GET", "/me", driver.Token, nil, 401)
	refresh(driver, "", 401)
	driver = h.login(t, testfixture.DriverEmail, testfixture.Password)
	if err := db.DB.Model(&db.User{}).Where("id = ?", h.fixture.Driver.ID).Update("deleted_at", time.Now()).Error; err != nil {
		t.Fatal(err)
	}
	h.request(t, "GET", "/me", driver.Token, nil, 401)
	refresh(driver, "", 401)
	h.request(t, "POST", "/login", "", map[string]string{"email": testfixture.DriverEmail, "password": testfixture.Password}, 403)
}

func TestSetupAndAdministrativeAuthorization(t *testing.T) {
	h := newAPIHarness(t, false)
	t.Setenv("HAMMOND_ENABLE_CLARKSON_MIGRATION", "")
	t.Setenv("HAMMOND_CLARKSON_DSN", "")
	req := map[string]any{
		"name": "Owner", "email": "owner@example.test", "password": "security-test-password", "currency": "USD",
	}
	h.request(t, "POST", "/clarkson/check", "", map[string]string{"url": "unused"}, 403)
	h.request(t, "POST", "/clarkson/migrate", "", map[string]string{"url": "unused"}, 403)
	t.Setenv("HAMMOND_ENABLE_CLARKSON_MIGRATION", "true")
	t.Setenv("HAMMOND_CLARKSON_DSN", "test-only-approved-dsn")
	h.request(t, "POST", "/clarkson/check", "", map[string]string{"url": "other-dsn"}, 403)
	h.request(t, "POST", "/auth/initialize", "", req, 422)
	req["distanceUnit"] = 99
	h.request(t, "POST", "/auth/initialize", "", req, 422)
	req["distanceUnit"] = 0
	req["password"] = strings.Repeat("a", 73)
	h.request(t, "POST", "/auth/initialize", "", req, 422)
	req["password"] = "security-test-password"
	h.request(t, "POST", "/auth/initialize", "", req, 201)
	h.request(t, "POST", "/auth/initialize", "", req, 422)
	h.request(t, "POST", "/clarkson/check", "", map[string]string{"url": "test-only-approved-dsn"}, 403)
	admin := h.login(t, "owner@example.test", "security-test-password")
	settings := decode[db.Setting](t, h.request(t, "GET", "/settings", admin.Token, nil, 200))
	if settings.DistanceUnit != db.MILES || settings.Currency != "USD" {
		t.Fatal("initialization did not preserve explicit zero-valued setting")
	}
	register := map[string]any{"email": "driver@example.test", "password": testfixture.Password}
	h.request(t, "POST", "/register", admin.Token, register, 422)
	register["role"] = 99
	h.request(t, "POST", "/register", admin.Token, register, 422)
	register["role"] = 1
	h.request(t, "POST", "/register", admin.Token, register, 201)
	driver := h.login(t, "driver@example.test", testfixture.Password)
	h.request(t, "POST", "/settings", driver.Token, map[string]any{"currency": "CAD", "distanceUnit": 1}, 403)
	h.request(t, "POST", "/register", driver.Token, register, 403)
	me := decode[db.User](t, h.request(t, "GET", "/me", admin.Token, nil, 200))
	h.request(t, "POST", "/users/"+me.ID+"/disable", driver.Token, nil, 403)
	h.request(t, "POST", "/settings", admin.Token, map[string]any{"currency": "USD"}, 422)
	directory := decode[[]map[string]any](t, h.request(t, "GET", "/users", driver.Token, nil, 200))
	if len(directory) != 2 {
		t.Fatal(directory)
	}
	for _, row := range directory {
		if len(row) != 2 || row["id"] == nil || row["name"] == nil {
			t.Fatal("private account fields leaked in directory")
		}
	}
	// A deleted account still proves initialization occurred.
	if err := db.DB.Exec("UPDATE users SET deleted_at = ?", time.Now()).Error; err != nil {
		t.Fatal(err)
	}
	h.request(t, "POST", "/auth/initialize", "", req, 422)
	status := decode[map[string]any](t, h.request(t, "GET", "/system/status", "", nil, 200))
	if status["initialized"] != true {
		t.Fatal(status)
	}
}

func TestInitializationFailsClosedOnDatabaseError(t *testing.T) {
	h := newAPIHarness(t, false)
	if err := db.DB.Exec("DROP TABLE users").Error; err != nil {
		t.Fatal(err)
	}
	h.request(t, "GET", "/system/status", "", nil, 503)
	h.request(t, "POST", "/auth/initialize", "", map[string]any{
		"email": "owner@example.test", "password": testfixture.Password, "currency": "USD", "distanceUnit": 0,
	}, 422)
}
