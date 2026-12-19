package controllers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"buenvivir/labor-integration/internal/models"
	"buenvivir/labor-integration/internal/repositories"
	"buenvivir/labor-integration/internal/services"
)

// appsRepo es un JobApplicationRepository mínimo: GetByID devuelve err.
type appsRepo struct{ err error }

func (f *appsRepo) Create(context.Context, *models.JobApplication) error { return nil }
func (f *appsRepo) ListByOffer(context.Context, string) ([]*models.JobApplication, error) {
	return nil, nil
}
func (f *appsRepo) HasApplicationsForOffer(context.Context, string) (bool, error) { return false, nil }
func (f *appsRepo) HasApplied(context.Context, string, []string) (bool, error)    { return false, nil }
func (f *appsRepo) ListByParticipant(context.Context, []string) ([]*models.JobApplication, error) {
	return nil, nil
}
func (f *appsRepo) UpdateStatus(context.Context, string, string) error { return nil }
func (f *appsRepo) GetByID(context.Context, string) (*models.JobApplication, error) {
	return nil, f.err
}
func (f *appsRepo) Delete(context.Context, string) error { return nil }

func withID(r *http.Request, id string) *http.Request {
	rc := chi.NewRouteContext()
	rc.URLParams.Add("id", id)
	return r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, rc))
}

func newAppController(err error) *JobApplicationController {
	return NewJobApplicationController(services.NewJobApplicationService(&appsRepo{err: err}, nil, nil))
}

// ZAP llamaba a /applications/id (postulación inexistente) y recibía 500 con
// el texto del error. Tiene que ser 404.
func TestJobApplicationController_PostulacionInexistenteDa404(t *testing.T) {
	c := newAppController(repositories.ErrApplicationNotFound)

	req := withID(httptest.NewRequest(http.MethodDelete, "/applications/id", nil), "id")
	req.Header.Set(headerUserRole, "role_admin")
	w := httptest.NewRecorder()
	c.Delete(w, req)
	if w.Code != http.StatusNotFound {
		t.Errorf("Delete: código %d, quiero 404", w.Code)
	}

	req = withID(httptest.NewRequest(http.MethodPut, "/applications/id/status", strings.NewReader(`{"status":"aceptado"}`)), "id")
	req.Header.Set(headerUserID, "empresa-1")
	w = httptest.NewRecorder()
	c.UpdateStatus(w, req)
	if w.Code != http.StatusNotFound {
		t.Errorf("UpdateStatus: código %d, quiero 404", w.Code)
	}
}

// Un error interno responde 500 sin exponer el detalle.
func TestJobApplicationController_ErrorInternoNoExponeDetalle(t *testing.T) {
	const secreto = "rpc error: code = Unavailable desc = firestore.googleapis.com"
	c := newAppController(errors.New(secreto))

	req := withID(httptest.NewRequest(http.MethodDelete, "/applications/a-1", nil), "a-1")
	req.Header.Set(headerUserRole, "role_admin")
	w := httptest.NewRecorder()
	c.Delete(w, req)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("código %d, quiero 500", w.Code)
	}
	if strings.Contains(w.Body.String(), "firestore") {
		t.Errorf("la respuesta expone el error interno: %q", w.Body.String())
	}
}

func listByParticipantReq(participantID, userID, role string) *httptest.ResponseRecorder {
	req := withID(httptest.NewRequest(http.MethodGet, "/participants/target/applications", nil), participantID)
	if userID != "" {
		req.Header.Set(headerUserID, userID)
	}
	req.Header.Set(headerUserRole, role)
	w := httptest.NewRecorder()
	newAppController(nil).ListByParticipant(w, req)
	return w
}

func assertEmptyApplicationArray(t *testing.T, role string, w *httptest.ResponseRecorder) {
	t.Helper()
	if w.Code != http.StatusOK {
		t.Fatalf("role %q: status = %d, want %d", role, w.Code, http.StatusOK)
	}
	var got []*models.JobApplication
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatalf("role %q: invalid json %q: %v", role, w.Body.String(), err)
	}
	if got == nil {
		t.Fatalf("role %q: expected non-nil empty slice", role)
	}
}

func TestJobApplicationController_ListByParticipant_MissingUserReturns401(t *testing.T) {
	w := listByParticipantReq("usr-1", "", "role_admin")
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusUnauthorized)
	}
}

func TestJobApplicationController_ListByParticipant_NonStaffReturns403(t *testing.T) {
	for _, role := range []string{"role_participant", "role_company", "role_teacher", ""} {
		w := listByParticipantReq("usr-1", "actor-1", role)
		if w.Code != http.StatusForbidden {
			t.Errorf("role %q: status = %d, want %d", role, w.Code, http.StatusForbidden)
		}
	}
}

func TestJobApplicationController_ListByParticipant_EmptyIDReturns400(t *testing.T) {
	w := listByParticipantReq("   ", "admin-1", "role_admin")
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusBadRequest)
	}
}

func TestJobApplicationController_ListByParticipant_StaffReturns200Array(t *testing.T) {
	for _, role := range []string{"role_admin", "role_dev", "role_volunteer"} {
		w := listByParticipantReq("usr-1", "staff-1", role)
		assertEmptyApplicationArray(t, role, w)
	}
}
