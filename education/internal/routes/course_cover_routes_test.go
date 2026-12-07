package routes

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"buenvivir/education/internal/config"
)

func TestRegisterRoutes_PortadaSoloGestionDeCursos(t *testing.T) {
	for _, rol := range []string{"role_participant", "role_volunteer", "role_company"} {
		jwtSvc := new(mockJWTService)
		jwtSvc.On("ValidateToken", mock.Anything).Return(jwt.MapClaims{"sub": "u1", "role_id": rol, "role": rol}, nil)
		r := chi.NewRouter()
		RegisterRoutes(r, jwtSvc, newTestControllers(&config.Config{}))
		req := httptest.NewRequest(http.MethodPost, "/api/cursos/portada", nil)
		req.Header.Set("Authorization", "Bearer t")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		assert.Equal(t, http.StatusForbidden, w.Code, rol)
	}
}
