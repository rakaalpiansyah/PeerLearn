package server_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"peerlearn/backend/internal/server"
)

func TestSanitizeInitErrorRedactsPostgresCredentials(t *testing.T) {
	raw := fmt.Errorf("database connection failed: failed to ping neon postgres database: postgres://user:secretpass@host/db")
	sanitized := server.SanitizeInitError(raw)
	if strings.Contains(sanitized, "secretpass") || strings.Contains(sanitized, "user:") {
		t.Fatalf("sanitized error leaked credentials: %q", sanitized)
	}
	if !strings.Contains(sanitized, "DATABASE_URL") {
		t.Fatalf("expected helpful DATABASE_URL hint, got %q", sanitized)
	}

	plain := fmt.Errorf("JWT_SECRET environment variable is required when APP_ENV=production")
	if got := server.SanitizeInitError(plain); got != plain.Error() {
		t.Fatalf("expected plain error unchanged, got %q", got)
	}
}

func TestNewDiagnosticAppReturnsSanitizedJSON500(t *testing.T) {
	app := server.NewDiagnosticApp(fmt.Errorf("failed to parse database config: postgres://u:pw@host/db"))
	req := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test failed: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", resp.StatusCode)
	}

	var body struct {
		Success bool `json:"success"`
		Error   struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode JSON failed: %v", err)
	}
	if body.Success || body.Error.Code != "SERVER_CONFIG_ERROR" {
		t.Fatalf("unexpected diagnostic payload: %+v", body)
	}
	if strings.Contains(body.Error.Message, "pw@host") {
		t.Fatalf("diagnostic payload leaked password: %q", body.Error.Message)
	}
}
