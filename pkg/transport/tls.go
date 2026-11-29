package transport

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// IsStrictEnvironment reports whether env represents a non-local deployment requiring strict TLS.
func IsStrictEnvironment(env string) bool {
	switch strings.ToLower(strings.TrimSpace(env)) {
	case "production", "prod", "testing", "staging":
		return true
	default:
		return false
	}
}

// ValidatePostgresDSN enforces TLS certificate and hostname verification in non-local environments.
func ValidatePostgresDSN(dsn, env string) error {
	trimmed := strings.TrimSpace(dsn)
	if trimmed == "" {
		return errors.New("database DSN is empty")
	}

	sslMode, host, err := extractPostgresSSLModeAndHost(trimmed)
	if err != nil {
		return err
	}

	if IsStrictEnvironment(env) {
		if sslMode != "verify-full" {
			return fmt.Errorf("insecure PostgreSQL sslmode=%q in %s environment: sslmode=verify-full is required", sslMode, env)
		}
		return nil
	}

	if strings.HasSuffix(strings.ToLower(host), ".neon.tech") && (sslMode == "" || sslMode == "disable" || sslMode == "allow" || sslMode == "prefer") {
		return fmt.Errorf("remote Neon PostgreSQL host %q requires sslmode=require or sslmode=verify-full, got %q", host, sslMode)
	}
	return nil
}

func extractPostgresSSLModeAndHost(dsn string) (string, string, error) {
	if strings.HasPrefix(dsn, "postgres://") || strings.HasPrefix(dsn, "postgresql://") {
		u, err := url.Parse(dsn)
		if err != nil {
			return "", "", fmt.Errorf("invalid PostgreSQL URL DSN: %w", err)
		}
		return strings.ToLower(strings.TrimSpace(u.Query().Get("sslmode"))), u.Hostname(), nil
	}

	var sslMode, host string
	for _, field := range strings.Fields(dsn) {
		k, v, ok := strings.Cut(field, "=")
		if !ok {
			continue
		}
		v = strings.Trim(v, `"'`)
		switch strings.ToLower(k) {
		case "sslmode":
			sslMode = strings.ToLower(v)
		case "host":
			host = v
		}
	}
	return sslMode, host, nil
}

// ValidateProductionEnvironment fails closed when emulator or insecure flags are present in production/testing.
func ValidateProductionEnvironment(env string) error {
	if !IsStrictEnvironment(env) {
		return nil
	}
	forbidden := []string{
		"FIRESTORE_EMULATOR_HOST",
		"PUBSUB_EMULATOR_HOST",
		"STORAGE_EMULATOR_HOST",
	}
	for _, key := range forbidden {
		if strings.TrimSpace(os.Getenv(key)) != "" {
			return fmt.Errorf("%s must not be set in %s environment", key, env)
		}
	}
	if strings.EqualFold(strings.TrimSpace(os.Getenv("GRPC_TLS_MODE")), "insecure") {
		return fmt.Errorf("GRPC_TLS_MODE=insecure is forbidden in %s environment", env)
	}
	if strings.EqualFold(strings.TrimSpace(os.Getenv("PUBSUB_PUSH_AUTH")), "disabled") {
		return fmt.Errorf("PUBSUB_PUSH_AUTH=disabled is forbidden in %s environment", env)
	}
	return nil
}

// NewHardenedHTTPClient returns an HTTP client enforcing TLS 1.2+ and bounded timeouts.
func NewHardenedHTTPClient(timeout time.Duration) *http.Client {
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	base, ok := http.DefaultTransport.(*http.Transport)
	var tr *http.Transport
	if ok {
		tr = base.Clone()
	} else {
		tr = &http.Transport{}
	}
	tr.TLSClientConfig = &tls.Config{
		MinVersion: tls.VersionTLS12,
	}
	tr.TLSHandshakeTimeout = 10 * time.Second
	tr.IdleConnTimeout = 90 * time.Second
	return &http.Client{
		Timeout:   timeout,
		Transport: tr,
	}
}

// LoadServerTLSConfig loads a TLS 1.3 server certificate and optional client CA for mTLS.
func LoadServerTLSConfig(certFile, keyFile, caFile string, requireClientCert bool) (*tls.Config, error) {
	cert, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		return nil, fmt.Errorf("failed loading server TLS keypair: %w", err)
	}
	cfg := &tls.Config{
		MinVersion:   tls.VersionTLS13,
		Certificates: []tls.Certificate{cert},
	}
	if requireClientCert {
		pool, err := loadCertPool(caFile)
		if err != nil {
			return nil, err
		}
		cfg.ClientCAs = pool
		cfg.ClientAuth = tls.RequireAndVerifyClientCert
	}
	return cfg, nil
}

// LoadClientTLSConfig loads a TLS 1.3 client configuration with optional client certificate and custom CA.
func LoadClientTLSConfig(certFile, keyFile, caFile, serverName string) (*tls.Config, error) {
	cfg := &tls.Config{
		MinVersion: tls.VersionTLS13,
		ServerName: serverName,
	}
	if caFile != "" {
		pool, err := loadCertPool(caFile)
		if err != nil {
			return nil, err
		}
		cfg.RootCAs = pool
	}
	if certFile != "" || keyFile != "" {
		cert, err := tls.LoadX509KeyPair(certFile, keyFile)
		if err != nil {
			return nil, fmt.Errorf("failed loading client TLS keypair: %w", err)
		}
		cfg.Certificates = []tls.Certificate{cert}
	}
	return cfg, nil
}

func loadCertPool(caFile string) (*x509.CertPool, error) {
	if strings.TrimSpace(caFile) == "" {
		return nil, errors.New("CA certificate file is required")
	}
	pemBytes, err := os.ReadFile(caFile) // #nosec G304 -- CA path is controlled by deployment configuration.
	if err != nil {
		return nil, fmt.Errorf("failed reading CA certificate %q: %w", caFile, err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(pemBytes) {
		return nil, fmt.Errorf("failed parsing CA certificate %q", caFile)
	}
	return pool, nil
}
