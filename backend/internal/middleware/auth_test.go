package middleware_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"peerlearn/backend/internal/domain"
	"peerlearn/backend/internal/middleware"
	"peerlearn/backend/internal/security"
)

func TestOptionalJWTMiddleware(t *testing.T) {
	secret := "test-optional-jwt-secret"
	app := fiber.New(fiber.Config{DisableStartupMessage: true})
	app.Get("/check", middleware.OptionalJWTMiddleware(secret), func(c *fiber.Ctx) error {
		uid, _ := c.Locals("userID").(uuid.UUID)
		role, _ := c.Locals("role").(domain.UserRole)
		return c.JSON(fiber.Map{
			"hasUser": uid != uuid.Nil,
			"role":    role,
		})
	})

	decode := func(resp *http.Response) (bool, string) {
		defer func() { _ = resp.Body.Close() }()
		var out struct {
			HasUser bool   `json:"hasUser"`
			Role    string `json:"role"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
			t.Fatalf("decode response failed: %v", err)
		}
		return out.HasUser, out.Role
	}

	// 1. Guest without token passes through with no user
	resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/check", nil))
	if err != nil {
		t.Fatalf("guest request failed: %v", err)
	}
	hasUser, role := decode(resp)
	if hasUser || role != "" {
		t.Errorf("expected guest hasUser=false role='', got hasUser=%v role=%q", hasUser, role)
	}

	// 2. Invalid token does not block public endpoint or attach user
	badReq := httptest.NewRequest(http.MethodGet, "/check", nil)
	badReq.Header.Set("Authorization", "Bearer invalid.token.value")
	badResp, err := app.Test(badReq)
	if err != nil {
		t.Fatalf("invalid-token request failed: %v", err)
	}
	hasUser, role = decode(badResp)
	if hasUser || role != "" {
		t.Errorf("expected invalid token hasUser=false role='', got hasUser=%v role=%q", hasUser, role)
	}

	// 3. Valid token populates locals
	uid := uuid.New()
	tok, err := security.GenerateToken(uid, "mahasiswa@student.uinsgd.ac.id", domain.RoleStudent, secret, time.Hour)
	if err != nil {
		t.Fatalf("GenerateToken failed: %v", err)
	}
	authReq := httptest.NewRequest(http.MethodGet, "/check", nil)
	authReq.Header.Set("Authorization", "Bearer "+tok)
	authResp, err := app.Test(authReq)
	if err != nil {
		t.Fatalf("authenticated request failed: %v", err)
	}
	hasUser, role = decode(authResp)
	if !hasUser || role != string(domain.RoleStudent) {
		t.Errorf("expected valid token hasUser=true role='student', got hasUser=%v role=%q", hasUser, role)
	}
}

func TestSetupCORSNormalizesOrigins(t *testing.T) {
	app := fiber.New(fiber.Config{DisableStartupMessage: true})
	app.Use(middleware.SetupCORS(" https://peerlearn.vercel.app/ , , https://preview.vercel.app// "))
	app.Get("/ping", func(c *fiber.Ctx) error {
		return c.SendString("ok")
	})

	req := httptest.NewRequest(http.MethodGet, "/ping", nil)
	req.Header.Set("Origin", "https://peerlearn.vercel.app")
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("CORS GET failed: %v", err)
	}
	_ = resp.Body.Close()
	if got := resp.Header.Get("Access-Control-Allow-Origin"); got != "https://peerlearn.vercel.app" {
		t.Errorf("expected normalized origin header, got %q", got)
	}

	pre := httptest.NewRequest(http.MethodOptions, "/ping", nil)
	pre.Header.Set("Origin", "https://preview.vercel.app")
	pre.Header.Set("Access-Control-Request-Method", http.MethodPost)
	preResp, err := app.Test(pre)
	if err != nil {
		t.Fatalf("CORS preflight failed: %v", err)
	}
	_ = preResp.Body.Close()
	if got := preResp.Header.Get("Access-Control-Allow-Origin"); got != "https://preview.vercel.app" {
		t.Errorf("expected second normalized origin header, got %q", got)
	}

	disallowed := httptest.NewRequest(http.MethodGet, "/ping", nil)
	disallowed.Header.Set("Origin", "https://evil.example.com")
	badResp, err := app.Test(disallowed)
	if err != nil {
		t.Fatalf("disallowed CORS GET failed: %v", err)
	}
	_ = badResp.Body.Close()
	if got := badResp.Header.Get("Access-Control-Allow-Origin"); got != "" {
		t.Errorf("expected empty Access-Control-Allow-Origin for disallowed origin, got %q", got)
	}
}
