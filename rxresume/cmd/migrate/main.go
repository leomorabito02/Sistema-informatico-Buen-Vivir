package main

import (
	"bufio"
	"log/slog"
	"os"
	"strings"

	"buenvivir/rxresume/internal/models"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func main() {
	loadEnvFile()

	dsn := resolveDatabaseURL()
	if dsn == "" {
		slog.Error("DATABASE_URL_RXRESUME or DATABASE_URL is required")
		os.Exit(1)
	}

	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		slog.Error("Failed to connect to database", "error", err)
		os.Exit(1)
	}

	slog.Info("Migrating rxresume models to PostgreSQL...")

	if err := db.AutoMigrate(&models.Resume{}, &models.AuditEntry{}); err != nil {
		slog.Error("AutoMigrate failed", "error", err)
		os.Exit(1)
	}

	slog.Info("Migration finished successfully")
}

func resolveDatabaseURL() string {
	if dsn := cleanEnvValue(os.Getenv("DATABASE_URL_RXRESUME")); dsn != "" {
		return dsn
	}
	return cleanEnvValue(os.Getenv("DATABASE_URL"))
}

func loadEnvFile() {
	f, err := os.Open(".env")
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, found := strings.Cut(line, "=")
		if !found {
			continue
		}
		key = strings.TrimSpace(key)
		if key == "" {
			continue
		}
		if _, exists := os.LookupEnv(key); exists {
			continue
		}
		_ = os.Setenv(key, cleanEnvValue(value))
	}
}

func cleanEnvValue(value string) string {
	value = strings.TrimSpace(value)
	for len(value) >= 2 && ((value[0] == '"' && value[len(value)-1] == '"') || (value[0] == '\'' && value[len(value)-1] == '\'')) {
		value = strings.TrimSpace(value[1 : len(value)-1])
	}
	return value
}
