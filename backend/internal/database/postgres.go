package database

import (
	"context"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type DB struct {
	Pool *pgxpool.Pool
}

type migrationFile struct {
	name    string
	content []byte
}

func ConnectPostgres(databaseURL string) (*DB, error) {
	if databaseURL == "" {
		return nil, fmt.Errorf("database connection string is empty")
	}

	config, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("failed to parse database config: %w", err)
	}

	// Tune pool limits for serverless runtimes vs long-lived containers.
	if os.Getenv("VERCEL") == "1" {
		config.MaxConns = 4
		config.MinConns = 0
		config.MaxConnLifetime = 15 * time.Minute
		config.MaxConnIdleTime = 1 * time.Minute
	} else {
		config.MaxConns = 10
		config.MinConns = 2
		config.MaxConnLifetime = 30 * time.Minute
		config.MaxConnIdleTime = 5 * time.Minute
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return nil, fmt.Errorf("failed to create connection pool: %w", err)
	}

	if err := pool.Ping(ctx); err != nil {
		return nil, fmt.Errorf("failed to ping neon postgres database: %w", err)
	}

	log.Println("[Database] Successfully connected to Neon PostgreSQL pool")
	return &DB{Pool: pool}, nil
}

func (db *DB) executeMigrationFiles(files []migrationFile) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	sort.Slice(files, func(i, j int) bool {
		return files[i].name < files[j].name
	})

	for _, file := range files {
		if _, err := db.Pool.Exec(ctx, string(file.content)); err != nil {
			return fmt.Errorf("failed to execute migration script %s: %w", file.name, err)
		}
		log.Printf("[Database] Executed migration: %s", file.name)
	}

	log.Println("[Database] All schema migrations executed successfully")
	return nil
}

func (db *DB) RunEmbeddedMigrations() error {
	entries, err := fs.ReadDir(EmbeddedMigrations, "migrations")
	if err != nil {
		return fmt.Errorf("failed to read embedded migrations: %w", err)
	}

	var files []migrationFile
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".sql" {
			continue
		}
		sqlContent, err := fs.ReadFile(EmbeddedMigrations, "migrations/"+entry.Name())
		if err != nil {
			return fmt.Errorf("failed to read embedded migration %s: %w", entry.Name(), err)
		}
		files = append(files, migrationFile{name: entry.Name(), content: sqlContent})
	}

	return db.executeMigrationFiles(files)
}

func (db *DB) RunMigrations(migrationDir string) error {
	// If a file was passed directly, get its directory
	info, err := os.Stat(migrationDir)
	if err == nil && !info.IsDir() {
		migrationDir = filepath.Dir(migrationDir)
	}

	entries, err := os.ReadDir(migrationDir)
	if err != nil {
		// Fallback to internal/database/migrations
		migrationDir = filepath.Join("internal", "database", "migrations")
		entries, err = os.ReadDir(migrationDir)
		if err != nil {
			return fmt.Errorf("failed to read migrations directory: %w", err)
		}
	}

	var files []migrationFile
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".sql" {
			continue
		}
		filePath := filepath.Join(migrationDir, entry.Name())
		sqlContent, err := os.ReadFile(filePath)
		if err != nil {
			return fmt.Errorf("failed to read migration file %s: %w", entry.Name(), err)
		}
		files = append(files, migrationFile{name: entry.Name(), content: sqlContent})
	}

	return db.executeMigrationFiles(files)
}

func (db *DB) Close() {
	if db.Pool != nil {
		db.Pool.Close()
	}
}
