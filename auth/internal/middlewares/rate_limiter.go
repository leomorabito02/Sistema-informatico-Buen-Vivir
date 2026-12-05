package middlewares

import (
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"auth/internal/transport"

	"github.com/go-chi/httprate"
)

const (
	defaultRateLimitPerMinute       = 100
	defaultStrictRateLimitPerMinute = 10
)

// RateLimiter returns a middleware that limits requests by IP.
// Useful as a fallback for DDoS protection if the API Gateway lets some traffic through.
// The limit can be raised with RATE_LIMIT_POR_MINUTO only outside testing/production.
func RateLimiter() func(next http.Handler) http.Handler {
	return httprate.LimitByIP( //nolint:staticcheck // LimitByIP is valid for basic IP rate limiting
		LimitPerMinute("RATE_LIMIT_POR_MINUTO", defaultRateLimitPerMinute),
		1*time.Minute,
	)
}

// StrictRateLimiter is for sensitive endpoints like login.
// The limit can be raised with RATE_LIMIT_ESTRICTO_POR_MINUTO only outside testing/production.
func StrictRateLimiter() func(next http.Handler) http.Handler {
	return httprate.LimitByIP( //nolint:staticcheck // LimitByIP is valid for login rate limiting
		LimitPerMinute("RATE_LIMIT_ESTRICTO_POR_MINUTO", defaultStrictRateLimitPerMinute),
		1*time.Minute,
	)
}

// LimitPerMinute devuelve el límite configurado en envKey, o def si la variable no
// está, no es un entero positivo o APP_ENV es un ambiente estricto (testing,
// production): ahí el límite no se puede cambiar. Sirve para el stack e2e, donde
// una suite de pruebas supera en un minuto el límite pensado para una persona.
func LimitPerMinute(envKey string, def int) int {
	if transport.IsStrictEnvironment(os.Getenv("APP_ENV")) {
		return def
	}
	n, err := strconv.Atoi(strings.TrimSpace(os.Getenv(envKey)))
	if err != nil || n <= 0 {
		return def
	}
	return n
}
