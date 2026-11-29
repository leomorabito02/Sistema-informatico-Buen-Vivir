package config

import (
	"encoding/base64"
	"log"
	"os"
	"strings"
)

// Config contains configuration parameters for rxresume microservice.
type Config struct {
	Port               string
	DatabaseURL        string
	RendererURL        string
	RendererGRPCTarget string
	GCPProjectID       string
	GCPBucketName    string
	ApplicationCreds string
	// JWTSecret: con valor, la identidad sale del JWT verificado y no de
	// los headers X-User-* (ver routes/security.go).
	JWTSecret string
	// CORSAllowedOrigins: orígenes extra, separados por comas.
	CORSAllowedOrigins string
	AppEnv             string
}

// LoadConfig reads configuration settings from environment variables with safe defaults.
func LoadConfig() *Config {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	// DATABASE_URL_RXRESUME tiene prioridad; si no está se usa DATABASE_URL (la del CD de
	// Cloud Run y del .env local).
	dbURL := cleanDSN(os.Getenv("DATABASE_URL_RXRESUME"))
	if dbURL == "" {
		dbURL = cleanDSN(os.Getenv("DATABASE_URL"))
	}
	if dbURL == "" {
		dbURL = "postgres://postgres:postgres@localhost:5432/buenvivir_rxresume?sslmode=disable"
	}

	rendererGRPCTarget := strings.TrimSpace(os.Getenv("RENDERER_GRPC_TARGET"))
	rendererURL := strings.TrimSpace(os.Getenv("RENDERER_URL"))
	if rendererGRPCTarget == "" {
		if rendererURL != "" {
			rendererGRPCTarget = rendererURL
		} else {
			rendererGRPCTarget = "cv-renderer:50056"
		}
	}
	if rendererURL == "" {
		rendererURL = rendererGRPCTarget
	}

	gcpProjectID := os.Getenv("GCP_PROJECT_ID")
	if gcpProjectID == "" {
		gcpProjectID = "ceibuenvivir"
	}

	gcpBucketName := os.Getenv("GCP_BUCKET_NAME")
	if gcpBucketName == "" {
		gcpBucketName = "buenvivir-resumes-bucket"
	}

	appCreds := resolveGoogleCredentials()

	return &Config{
		Port:               port,
		DatabaseURL:        dbURL,
		RendererURL:        rendererURL,
		RendererGRPCTarget: rendererGRPCTarget,
		GCPProjectID:       gcpProjectID,
		GCPBucketName:      gcpBucketName,
		ApplicationCreds:   appCreds,
		JWTSecret:          os.Getenv("JWT_SECRET"),
		CORSAllowedOrigins: os.Getenv("CORS_ALLOWED_ORIGINS"),
		AppEnv:             os.Getenv("APP_ENV"),
	}
}

// cleanDSN saca espacios y comillas que envuelvan la cadena de conexión (por ejemplo,
// un secret copiado del comando psql de Neon).
func cleanDSN(v string) string {
	v = strings.TrimSpace(v)
	for len(v) >= 2 && (v[0] == '\'' && v[len(v)-1] == '\'' || v[0] == '"' && v[len(v)-1] == '"') {
		v = strings.TrimSpace(v[1 : len(v)-1])
	}
	return v
}

// resolveGoogleCredentials returns GCP service account JSON or file path, prioritizing
// GOOGLE_APPLICATION_CREDENTIALS_BASE64 (used in Cloud Run CD) over GOOGLE_APPLICATION_CREDENTIALS.
func resolveGoogleCredentials() string {
	if b64 := strings.TrimSpace(os.Getenv("GOOGLE_APPLICATION_CREDENTIALS_BASE64")); b64 != "" {
		decoded, err := base64.StdEncoding.DecodeString(b64)
		if err == nil {
			return strings.TrimSpace(string(decoded))
		}
		log.Printf("Warning: invalid GOOGLE_APPLICATION_CREDENTIALS_BASE64: %v", err)
	}
	return strings.TrimSpace(os.Getenv("GOOGLE_APPLICATION_CREDENTIALS"))
}
