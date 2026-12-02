package handler

import (
	"encoding/json"
	"net/http"
	"os"
	"sync"

	"github.com/gofiber/fiber/v2/middleware/adaptor"

	"peerlearn/backend/internal/config"
	"peerlearn/backend/internal/domain"
	"peerlearn/backend/internal/server"
)

var (
	initMu      sync.Mutex
	httpHandler http.HandlerFunc
)

func getHTTPHandler() (http.HandlerFunc, error) {
	initMu.Lock()
	defer initMu.Unlock()

	if httpHandler != nil {
		return httpHandler, nil
	}

	cfg, err := config.LoadConfigWithError()
	if err != nil {
		return nil, err
	}

	app, _, err := server.NewApp(cfg, server.Options{
		RunMigrations: os.Getenv("RUN_MIGRATIONS") == "true",
	})
	if err != nil {
		return nil, err
	}

	httpHandler = adaptor.FiberApp(app)
	return httpHandler, nil
}

// Handler is the entrypoint invoked by Vercel's Go serverless runtime.
func Handler(w http.ResponseWriter, r *http.Request) {
	h, err := getHTTPHandler()
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(domain.FailureResponse(
			"SERVER_CONFIG_ERROR",
			"Server configuration is incomplete: "+server.SanitizeInitError(err),
			nil,
		))
		return
	}

	// Preserve original incoming URL path and query parameters across Vercel rewrites.
	r.RequestURI = r.URL.String()
	h.ServeHTTP(w, r)
}
