package handler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/adaptor"

	"peerlearn/backend/internal/server"
)

func TestHandlerReturnsJSON500WhenConfigIncomplete(t *testing.T) {
	initMu.Lock()
	httpHandler = nil
	initMu.Unlock()

	t.Setenv("DATABASE_URL", "")
	t.Setenv("APP_ENV", "production")
	t.Setenv("JWT_SECRET", "")

	req := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
	rec := httptest.NewRecorder()
	Handler(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected status 500, got %d", rec.Code)
	}

	var body struct {
		Success bool `json:"success"`
		Error   struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("failed to decode JSON response: %v", err)
	}
	if body.Success || body.Error.Code != "SERVER_CONFIG_ERROR" {
		t.Fatalf("unexpected error payload: %+v", body)
	}
}

func TestFiberAdaptorPreservesPathAndQuery(t *testing.T) {
	app := fiber.New(fiber.Config{DisableStartupMessage: true})
	app.Get("/api/v1/groups", func(c *fiber.Ctx) error {
		return c.JSON(fiber.Map{
			"path":     c.Path(),
			"category": c.Query("category"),
		})
	})

	wrapped := adaptor.FiberApp(app)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/groups?category=Teknologi", nil)
	req.RequestURI = req.URL.String()
	rec := httptest.NewRecorder()
	wrapped.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rec.Code)
	}

	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if body["path"] != "/api/v1/groups" || body["category"] != "Teknologi" {
		t.Fatalf("unexpected adapted path/query: %+v", body)
	}
}

func TestSanitizeInitErrorRedactsPostgresCredentials(t *testing.T) {
	raw := fmt.Errorf("database connection failed: failed to ping neon postgres database: postgres://user:secretpass@host/db")
	sanitized := server.SanitizeInitError(raw)
	if strings.Contains(sanitized, "secretpass") || strings.Contains(sanitized, "user:") {
		t.Fatalf("sanitized error leaked credentials: %q", sanitized)
	}
	if !strings.Contains(sanitized, "DATABASE_URL") {
		t.Fatalf("expected helpful DATABASE_URL hint, got %q", sanitized)
	}
}

func TestRestoreOriginalPathForVercelRewrites(t *testing.T) {
	app := fiber.New(fiber.Config{DisableStartupMessage: true})
	app.Get("/", func(c *fiber.Ctx) error {
		return c.JSON(fiber.Map{"route": "root", "path": c.Path()})
	})
	app.Get("/api/v1/health", func(c *fiber.Ctx) error {
		return c.JSON(fiber.Map{"route": "health", "path": c.Path()})
	})
	app.Get("/api/v1/groups", func(c *fiber.Ctx) error {
		return c.JSON(fiber.Map{
			"route":    "groups",
			"path":     c.Path(),
			"category": c.Query("category"),
			"format":   c.Query("format"),
			"extra":    c.Query("origPath") + c.Query("__path"),
		})
	})

	wrapped := adaptor.FiberApp(app)

	tests := []struct {
		rawURL    string
		wantRoute string
		wantPath  string
		wantCat   string
		wantFmt   string
	}{
		{rawURL: "/api/index", wantRoute: "root", wantPath: "/"},
		{rawURL: "/api/index?origPath=api/v1/health", wantRoute: "health", wantPath: "/api/v1/health"},
		{rawURL: "/api/index?origPath=api&origPath=v1&origPath=groups&category=Teknologi&format=online", wantRoute: "groups", wantPath: "/api/v1/groups", wantCat: "Teknologi", wantFmt: "online"},
		{rawURL: "/api/index?__path=/api/v1/health", wantRoute: "health", wantPath: "/api/v1/health"},
	}

	for _, tc := range tests {
		req := httptest.NewRequest(http.MethodGet, tc.rawURL, nil)
		restoreOriginalPath(req)
		rec := httptest.NewRecorder()
		wrapped.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("%s: expected 200 OK, got %d (%s)", tc.rawURL, rec.Code, rec.Body.String())
		}
		var body map[string]string
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("%s: decode JSON failed: %v", tc.rawURL, err)
		}
		if body["route"] != tc.wantRoute || body["path"] != tc.wantPath {
			t.Fatalf("%s: unexpected route/path %+v", tc.rawURL, body)
		}
		if body["category"] != tc.wantCat || body["format"] != tc.wantFmt || body["extra"] != "" {
			t.Fatalf("%s: unexpected query values %+v", tc.rawURL, body)
		}
	}
}
