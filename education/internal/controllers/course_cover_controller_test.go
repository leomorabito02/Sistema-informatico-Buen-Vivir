package controllers_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"buenvivir/education/internal/controllers"
	"buenvivir/education/internal/services"
)

type fakeCovers struct{ err error }

func (f fakeCovers) UploadCover(context.Context, string, []byte) (string, error) {
	return "asset-1", f.err
}

func TestCourseController_UploadCover(t *testing.T) {
	casos := []struct {
		nombre, archivo, contenido string
		err                        error
		status                     int
	}{
		{"sube", "foto.jpg", "x", nil, http.StatusCreated},
		{"sin archivo", "", "", nil, http.StatusBadRequest},
		{"imagen inválida", "foto.jpg", "x", services.NewValidationError("no"), http.StatusBadRequest},
		{"demasiado grande", "foto.jpg", strings.Repeat("x", 7<<20), nil, http.StatusBadRequest},
	}
	for _, tc := range casos {
		t.Run(tc.nombre, func(t *testing.T) {
			ctrl := controllers.NewCourseController(nil).WithCovers(fakeCovers{err: tc.err})
			w := httptest.NewRecorder()
			ctrl.UploadCover(w, newMultipartUploadRequest(t, "", "", tc.archivo, tc.contenido))
			assert.Equal(t, tc.status, w.Code)
			if tc.status == http.StatusCreated {
				assert.JSONEq(t, `{"id":"asset-1"}`, w.Body.String())
			}
		})
	}
}
