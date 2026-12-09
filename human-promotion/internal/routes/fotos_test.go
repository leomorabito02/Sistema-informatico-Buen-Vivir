package routes

import (
	"bytes"
	"context"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"

	"buenvivir/human-promotion/internal/controllers"
	"buenvivir/human-promotion/internal/models"
	"buenvivir/human-promotion/internal/services"
)

type fotosFalsas struct{ subirErr error }

func (f fotosFalsas) Subir(context.Context, string, string, []byte) (string, error) {
	return "a1", f.subirErr
}
func (fotosFalsas) Ver(context.Context, string, string, string) (*models.Foto, error) {
	return &models.Foto{ContentType: "image/png", Data: []byte("png")}, nil
}
func (f fotosFalsas) VerPropia(ctx context.Context, _, _, _ string) (*models.Foto, error) {
	return f.Ver(ctx, "", "", "")
}
func (fotosFalsas) Quitar(context.Context, string, string, string) error { return nil }

func pedirFoto(t *testing.T, f fotosFalsas, metodo, path, rol, campo string) *httptest.ResponseRecorder {
	t.Helper()
	t.Setenv("JWT_SECRET", secretoPrueba)
	r := chi.NewRouter()
	// Los demás controladores no se usan, pero sus rutas se registran igual.
	RegisterRoutes(r, services.NewJWTService(), Controllers{Foto: controllers.NewFotoController(f)})

	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	parte, _ := form.CreateFormFile(campo, "foto.png")
	_, _ = parte.Write([]byte("png"))
	_ = form.Close()
	req := httptest.NewRequest(metodo, "/api/v1/human-promotion"+path, &body)
	req.Header.Set("Content-Type", form.FormDataContentType())
	if rol != "" {
		req.Header.Set("Authorization", "Bearer "+token(t, rol))
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func TestFotos_Permisos(t *testing.T) {
	const fotos = "/fichas/f1/hitos/h1/fotos"
	const propia = "/mi-linea-de-tiempo/hitos/h1/fotos/a1"
	for _, c := range []struct {
		metodo, path, rol string
		esperado          int
	}{
		{http.MethodPost, fotos, "role_volunteer", http.StatusCreated},
		{http.MethodPost, fotos, "role_admin", http.StatusCreated},
		{http.MethodPost, fotos, "role_participant", http.StatusForbidden},
		{http.MethodPost, fotos, "role_teacher", http.StatusForbidden},
		{http.MethodPost, fotos, "", http.StatusUnauthorized},
		{http.MethodGet, fotos + "/a1", "role_volunteer", http.StatusOK},
		{http.MethodGet, fotos + "/a1", "role_participant", http.StatusForbidden},
		{http.MethodGet, fotos + "/a1", "", http.StatusUnauthorized},
		{http.MethodDelete, fotos + "/a1", "role_volunteer", http.StatusNoContent},
		{http.MethodDelete, fotos + "/a1", "role_participant", http.StatusForbidden},
		{http.MethodGet, propia, "role_participant", http.StatusOK},
		{http.MethodGet, propia, "role_volunteer", http.StatusForbidden},
		{http.MethodGet, propia, "", http.StatusUnauthorized},
	} {
		if rec := pedirFoto(t, fotosFalsas{}, c.metodo, c.path, c.rol, "file"); rec.Code != c.esperado {
			t.Errorf("%s %s con %q: esperaba %d, obtuve %d", c.metodo, c.path, c.rol, c.esperado, rec.Code)
		}
	}
}

func TestFotos_Errores(t *testing.T) {
	const fotos = "/fichas/f1/hitos/h1/fotos"
	if rec := pedirFoto(t, fotosFalsas{}, http.MethodPost, fotos, "role_admin", "otro"); rec.Code != http.StatusBadRequest {
		t.Errorf("sin el campo file: esperaba 400, obtuve %d", rec.Code)
	}
	if rec := pedirFoto(t, fotosFalsas{subirErr: services.ErrFotosNoDisponibles}, http.MethodPost, fotos, "role_admin", "file"); rec.Code != http.StatusServiceUnavailable {
		t.Errorf("sin bucket: esperaba 503, obtuve %d", rec.Code)
	}
}
