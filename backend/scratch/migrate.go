package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/joho/godotenv"
)

func main() {
	if err := godotenv.Load("../.env"); err != nil {
		// Try loading from current dir .env
		if err = godotenv.Load(); err != nil {
			log.Println("[WARN] No .env file loaded, checking system env...")
		}
	}

	dbUrl := os.Getenv("DATABASE_URL")
	if dbUrl == "" {
		log.Fatal("DATABASE_URL is not set in environment")
	}

	ctx := context.Background()
	conn, err := pgx.Connect(ctx, dbUrl)
	if err != nil {
		log.Fatalf("Unable to connect to database: %v", err)
	}
	defer conn.Close(ctx)

	log.Println("[SUCCESS] Connected to database for migrations.")

	// Target migrations directory
	migrationsDir := "../migrations"
	if _, err := os.Stat(migrationsDir); os.IsNotExist(err) {
		migrationsDir = "migrations"
	}

	files, err := os.ReadDir(migrationsDir)
	if err != nil {
		log.Fatalf("Failed to read migrations directory: %v", err)
	}

	for _, file := range files {
		if file.IsDir() || !strings.HasSuffix(file.Name(), ".sql") {
			continue
		}

		filePath := filepath.Join(migrationsDir, file.Name())
		contentBytes, err := os.ReadFile(filePath)
		if err != nil {
			log.Fatalf("Failed to read migration %s: %v", file.Name(), err)
		}

		content := string(contentBytes)
		
		// Split on goose down marker
		parts := strings.Split(content, "-- +goose Down")
		upSQL := parts[0]
		
		// Remove "-- +goose Up" if present
		upSQL = strings.Replace(upSQL, "-- +goose Up", "", 1)
		upSQL = strings.TrimSpace(upSQL)

		if upSQL == "" {
			continue
		}

		log.Printf("Executing migration: %s...", file.Name())
		
		// Execute SQL statement
		_, err = conn.Exec(ctx, upSQL)
		if err != nil {
			// If it already exists, just continue
			if strings.Contains(err.Error(), "already exists") {
				log.Printf("Migration %s already applied (table/index exists).", file.Name())
				continue
			}
			log.Fatalf("Migration %s failed: %v", file.Name(), err)
		}
		
		log.Printf("Migration %s applied successfully.", file.Name())
	}

	fmt.Println("\n[SUCCESS] All migrations successfully applied!")
}
