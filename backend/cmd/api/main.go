package main

import (
	"log"
	"os"
	"os/signal"
	"syscall"

	"peerlearn/backend/internal/config"
	"peerlearn/backend/internal/server"
)

func main() {
	cfg, err := config.LoadConfigWithError()
	if err != nil {
		log.Fatalf("[Config] %v", err)
	}

	runMigrations := os.Getenv("VERCEL") != "1" || os.Getenv("RUN_MIGRATIONS") == "true"
	app, db, err := server.NewApp(cfg, server.Options{RunMigrations: runMigrations})
	if err != nil {
		log.Fatalf("[Server] Initialization failed: %v", err)
	}
	defer db.Close()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGTERM)

	go func() {
		log.Printf("[Server] PeerLearn API active on port %s (%s)", cfg.Port, cfg.AppEnv)
		if err := app.Listen(":" + cfg.Port); err != nil {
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
