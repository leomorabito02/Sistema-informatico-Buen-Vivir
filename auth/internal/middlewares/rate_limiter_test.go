package middlewares_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"auth/internal/middlewares"
	"github.com/stretchr/testify/assert"
)

func TestRateLimiter(t *testing.T) {
	middleware := middlewares.RateLimiter()

	handler := middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	// Enviar algunas solicitudes, no debería bloquear de inmediato (100 por min)
	for i := 0; i < 5; i++ {
		req := httptest.NewRequest("GET", "/", nil)
		req.RemoteAddr = "127.0.0.1:1234"
		w := httptest.NewRecorder()

		handler.ServeHTTP(w, req)
		assert.Equal(t, http.StatusOK, w.Code)
	}
}

func TestStrictRateLimiter(t *testing.T) {
	middleware := middlewares.StrictRateLimiter()

	handler := middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	// Enviar 11 solicitudes (el límite es 10)
	var lastCode int
	for i := 0; i < 11; i++ {
		req := httptest.NewRequest("GET", "/", nil)
		req.RemoteAddr = "192.168.0.1:1234"
		w := httptest.NewRecorder()

		handler.ServeHTTP(w, req)
		lastCode = w.Code
	}

	assert.Equal(t, http.StatusTooManyRequests, lastCode)
}

func TestLimitPerMinute(t *testing.T) {
	casos := []struct {
		nombre string
		appEnv string
		valor  string
		espera int
	}{
		{"sin variable usa el valor por defecto", "local", "", 100},
		{"local con valor válido lo usa", "local", "1000", 1000},
		{"valor no numérico usa el valor por defecto", "local", "mucho", 100},
		{"cero usa el valor por defecto", "local", "0", 100},
		{"negativo usa el valor por defecto", "local", "-5", 100},
		{"testing ignora la variable", "testing", "1000", 100},
		{"production ignora la variable", "production", "1000", 100},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			t.Setenv("APP_ENV", c.appEnv)
			t.Setenv("RATE_LIMIT_PRUEBA", c.valor)
			assert.Equal(t, c.espera, middlewares.LimitPerMinute("RATE_LIMIT_PRUEBA", 100))
		})
	}
}

func TestStrictRateLimiter_ConfiguredInLocal(t *testing.T) {
	t.Setenv("APP_ENV", "local")
	t.Setenv("RATE_LIMIT_ESTRICTO_POR_MINUTO", "20")
	handler := middlewares.StrictRateLimiter()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	// Con el límite en 20, el pedido 11 (que con el valor por defecto se
	// rechazaría) pasa y el 21 se rechaza.
	codigos := make([]int, 0, 21)
	for i := 0; i < 21; i++ {
		req := httptest.NewRequest("GET", "/", nil)
		req.RemoteAddr = "10.0.0.7:1234"
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		codigos = append(codigos, w.Code)
	}
	assert.Equal(t, http.StatusOK, codigos[10])
	assert.Equal(t, http.StatusTooManyRequests, codigos[20])
}
