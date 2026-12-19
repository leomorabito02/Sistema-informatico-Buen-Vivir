package controllers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"

	"buenvivir/education/internal/models"
)

type fakeSubmissionService struct {
	courses      []models.Course
	listErr      error
	detailsByID  map[string]*models.ParticipantCourseDetail
	detailErrIDs map[string]error
}

func (f *fakeSubmissionService) ResolveParticipantID(context.Context, string) (string, error) {
	return "", nil
}

func (f *fakeSubmissionService) Submit(context.Context, string, string, string, []models.SubmissionUpload) (*models.Submission, error) {
	return nil, nil
}

func (f *fakeSubmissionService) ListByActivity(context.Context, *models.Activity, string) ([]models.SubmissionStatusRow, error) {
	return nil, nil
}

func (f *fakeSubmissionService) GetSubmission(context.Context, string) (*models.Submission, error) {
	return nil, nil
}

func (f *fakeSubmissionService) OpenFile(context.Context, *models.Submission, int) (models.SubmissionFile, io.ReadCloser, error) {
	return models.SubmissionFile{}, nil, nil
}

func (f *fakeSubmissionService) ListParticipantCourses(context.Context, string) ([]models.Course, error) {
	return f.courses, f.listErr
}

func (f *fakeSubmissionService) GetParticipantCourse(_ context.Context, _, cursoID string) (*models.ParticipantCourseDetail, error) {
	if err, ok := f.detailErrIDs[cursoID]; ok {
		return nil, err
	}
	return f.detailsByID[cursoID], nil
}

func (f *fakeSubmissionService) VerifyParticipantEnrolled(context.Context, string, string) error {
	return nil
}

func withParticipantIDParam(r *http.Request, id string) *http.Request {
	rc := chi.NewRouteContext()
	rc.URLParams.Add("id", id)
	return r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, rc))
}

func TestSubmissionController_ListParticipantCoursesDetail_EmptyID(t *testing.T) {
	// Arrange
	ctrl := NewSubmissionController(nil, nil, &fakeSubmissionService{})
	req := withParticipantIDParam(httptest.NewRequest(http.MethodGet, "/api/participants//cursos", nil), "   ")
	w := httptest.NewRecorder()

	// Act
	ctrl.ListParticipantCoursesDetail(w, req)

	// Assert
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusBadRequest)
	}
}

func TestSubmissionController_ListParticipantCoursesDetail_NoCourses(t *testing.T) {
	// Arrange
	ctrl := NewSubmissionController(nil, nil, &fakeSubmissionService{courses: []models.Course{}})
	req := withParticipantIDParam(httptest.NewRequest(http.MethodGet, "/api/participants/p-1/cursos", nil), "p-1")
	w := httptest.NewRecorder()

	// Act
	ctrl.ListParticipantCoursesDetail(w, req)

	// Assert
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
	}
	var got []models.ParticipantCourseDetail
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("len(got) = %d, want 0", len(got))
	}
}

func TestSubmissionController_ListParticipantCoursesDetail_WithFallbackOnDetailError(t *testing.T) {
	// Arrange
	svc := &fakeSubmissionService{
		courses: []models.Course{
			{ID: "c-1", Title: "Agroecología"},
			{ID: "c-2", Title: "Compostaje"},
		},
		detailsByID: map[string]*models.ParticipantCourseDetail{
			"c-1": {
				Curso: models.Course{ID: "c-1", Title: "Agroecología"},
				Actividades: []models.ParticipantActivity{
					{Activity: models.Activity{ID: "a-1", Titulo: "Suelo vivo"}},
				},
				Progreso: models.ParticipantProgress{
					ParticipanteID:       "p-1",
					ActividadesTotal:     1,
					ActividadesAsistidas: 1,
					PorcentajeAsistencia: 100,
				},
			},
		},
		detailErrIDs: map[string]error{
			"c-2": errors.New("temporary error"),
		},
	}
	ctrl := NewSubmissionController(nil, nil, svc)
	req := withParticipantIDParam(httptest.NewRequest(http.MethodGet, "/api/participants/p-1/cursos", nil), "p-1")
	w := httptest.NewRecorder()

	// Act
	ctrl.ListParticipantCoursesDetail(w, req)

	// Assert
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
	}
	var got []models.ParticipantCourseDetail
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("len(got) = %d, want 2", len(got))
	}
	if got[0].Curso.ID != "c-1" || len(got[0].Actividades) != 1 || got[0].Progreso.PorcentajeAsistencia != 100 {
		t.Fatalf("unexpected detail for c-1: %+v", got[0])
	}
	if got[1].Curso.ID != "c-2" || len(got[1].Actividades) != 0 {
		t.Fatalf("unexpected fallback detail for c-2: %+v", got[1])
	}
}
