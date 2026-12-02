package config_test

import (
	"testing"

	"peerlearn/backend/internal/config"
)

func TestLoadConfigWithErrorDerivesVercelOriginAndRequiresProdSecret(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	t.Setenv("JWT_SECRET", "")
	if _, err := config.LoadConfigWithError(); err == nil {
		t.Fatal("expected error when JWT_SECRET is empty in production")
	}

	t.Setenv("JWT_SECRET", "super-secret-jwt-value-for-testing")
	t.Setenv("CORS_ALLOWED_ORIGINS", "")
	t.Setenv("APP_BASE_URL", "")
	t.Setenv("VERCEL_PROJECT_PRODUCTION_URL", "peerlearn.vercel.app")
	t.Setenv("VERCEL_URL", "peerlearn-git-main.vercel.app")

	cfg, err := config.LoadConfigWithError()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.AppBaseURL != "https://peerlearn.vercel.app" {
		t.Fatalf("expected AppBaseURL https://peerlearn.vercel.app, got %q", cfg.AppBaseURL)
	}
	wantCORS := "https://peerlearn.vercel.app,https://peerlearn-git-main.vercel.app"
	if cfg.AllowedOrigins != wantCORS {
		t.Fatalf("expected AllowedOrigins %q, got %q", wantCORS, cfg.AllowedOrigins)
	}
}
