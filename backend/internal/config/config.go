package config

import (
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/joho/godotenv"
)

type Config struct {
	Port           string
	DatabaseURL    string
	AppEnv         string
	JWTSecret      string
	AllowedOrigins string
	SMTPHost       string
	SMTPPort       string
	SMTPUser       string
	SMTPPass       string
	SMTPFrom       string
	AppBaseURL     string
}

func LoadConfig() *Config {
	cfg, err := LoadConfigWithError()
	if err != nil {
		log.Fatalf("[Config] %v", err)
	}
	return cfg
}

func vercelDerivedOrigins() []string {
	var origins []string
	seen := make(map[string]struct{})
	for _, key := range []string{"VERCEL_PROJECT_PRODUCTION_URL", "VERCEL_URL"} {
		raw := strings.TrimRight(strings.TrimSpace(os.Getenv(key)), "/")
		if raw == "" {
			continue
		}
		if !strings.HasPrefix(raw, "https://") && !strings.HasPrefix(raw, "http://") {
			raw = "https://" + raw
		}
		if _, exists := seen[raw]; !exists {
			seen[raw] = struct{}{}
			origins = append(origins, raw)
		}
	}
	return origins
}

func LoadConfigWithError() (*Config, error) {
	_ = godotenv.Load(".env")
	_ = godotenv.Load("../.env.local")

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	dbURL := os.Getenv("DATABASE_URL")

	appEnv := os.Getenv("APP_ENV")
	if appEnv == "" {
		appEnv = "development"
	}

	jwtSecret := os.Getenv("JWT_SECRET")
	if jwtSecret == "" {
		if strings.EqualFold(appEnv, "production") {
			return nil, fmt.Errorf("JWT_SECRET environment variable is required when APP_ENV=production")
		}
		jwtSecret = "peerlearn-secure-jwt-secret-dev-2026"
	}

	vercelOrigins := vercelDerivedOrigins()

	allowedOrigins := os.Getenv("CORS_ALLOWED_ORIGINS")
	if allowedOrigins == "" {
		if len(vercelOrigins) > 0 {
			allowedOrigins = strings.Join(vercelOrigins, ",")
		} else {
			allowedOrigins = "http://localhost:5173,http://localhost:4173,http://localhost:3000,http://127.0.0.1:5173,http://127.0.0.1:4173"
		}
	}

	appBaseURL := strings.TrimRight(os.Getenv("APP_BASE_URL"), "/")
	if appBaseURL == "" {
		if len(vercelOrigins) > 0 {
			appBaseURL = vercelOrigins[0]
		} else {
			appBaseURL = "http://localhost:5173"
		}
	}

	smtpPort := os.Getenv("SMTP_PORT")
	if smtpPort == "" {
		smtpPort = "587"
	}

	return &Config{
		Port:           port,
		DatabaseURL:    dbURL,
		AppEnv:         appEnv,
		JWTSecret:      jwtSecret,
		AllowedOrigins: allowedOrigins,
		SMTPHost:       strings.TrimSpace(os.Getenv("SMTP_HOST")),
		SMTPPort:       smtpPort,
		SMTPUser:       strings.TrimSpace(os.Getenv("SMTP_USER")),
		SMTPPass:       os.Getenv("SMTP_PASS"),
		SMTPFrom:       strings.TrimSpace(os.Getenv("SMTP_FROM")),
		AppBaseURL:     appBaseURL,
	}, nil
}
