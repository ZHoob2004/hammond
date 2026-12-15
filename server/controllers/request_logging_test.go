package controllers

import (
	"bytes"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestCredentialSafeRequestAndRecoveryLogging(t *testing.T) {
	var buf bytes.Buffer
	logger := log.New(&buf, "", 0)
	r := gin.New()
	r.Use(SafeRequestLogger(logger), SafeRecovery(logger))
	r.GET("/api/auth/oidc/:path", func(c *gin.Context) {
		panic("panic-value-secret")
	})
	req := httptest.NewRequest(http.MethodGet, "/api/auth/oidc/private-path?code=provider-code-secret&state=state-secret", nil)
	req.Header.Set("Authorization", "Bearer authorization-secret")
	req.Header.Set("Cookie", "__Host-hammond_refresh=refresh-cookie-secret")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("panic returned %d", w.Code)
	}
	logged := buf.String()
	for _, secret := range []string{"private-path", "provider-code-secret", "state-secret", "authorization-secret", "refresh-cookie-secret", "panic-value-secret"} {
		if strings.Contains(logged, secret) {
			t.Fatal("credential-bearing request was logged")
		}
	}
	if !strings.Contains(logged, "/api/auth/oidc/:path") || !strings.Contains(logged, "500") {
		t.Fatal("missing safe diagnostic information")
	}
}
