package main

import (
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/gofiber/fiber/v2"

	"peerlearn/backend/internal/config"
	"peerlearn/backend/internal/database"
	"peerlearn/backend/internal/server"
)

func main() {
	cfg, err := config.LoadConfigWithError()

	port := os.Getenv("PORT")
	if cfg != nil && cfg.Port != "" {
		port = cfg.Port
	}
	if port == "" {
		port = "8080"
	}

	var (
		app *fiber.App
		db  *database.DB
	)
	if err == nil {
		runMigrations := os.Getenv("VERCEL") != "1" || os.Getenv("RUN_MIGRATIONS") == "true"
		app, db, err = server.NewApp(cfg, server.Options{RunMigrations: runMigrations})
	}
	if err != nil {
		if os.Getenv("VERCEL") == "1" {
			log.Printf("[Server] Initialization failed on Vercel: %v", err)
			app = server.NewDiagnosticApp(err)
		} else {
			log.Fatalf("[Server] Initialization failed: %v", err)
		}
	}
	if db != nil {
		defer db.Close()
	}

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGTERM)

	go func() {
		log.Printf("[Server] PeerLearn API active on port %s", port)
		if err := app.Listen(":" + port); err != nil {
			log.Fatalf("[Server] HTTP server crash: %v", err)
		}
	}()

	<-quit
	log.Println("[Server] Gracefully shutting down server...")
	if err := app.Shutdown(); err != nil {
		log.Printf("[Server] Error during shutdown: %v", err)
	}
	log.Println("[Server] Server stopped successfully")
}
