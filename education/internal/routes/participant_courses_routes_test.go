package routes

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"

	"buenvivir/education/internal/controllers"
	"buenvivir/education/internal/models"
)

type fakeRoutesSubmissionService struct{}

func (fakeRoutesSubmissionService) ResolveParticipantID(context.Context, string) (string, error) {
	return "", nil
}

func (fakeRoutesSubmissionService) Submit(context.Context, string, string, string, []models.SubmissionUpload) (*models.Submission, error) {
	return nil, nil
}

func (fakeRoutesSubmissionService) ListByActivity(context.Context, *models.Activity, string) ([]models.SubmissionStatusRow, error) {
	return nil, nil
}

func (fakeRoutesSubmissionService) GetSubmission(context.Context, string) (*models.Submission, error) {
	return nil, nil
}

func (fakeRoutesSubmissionService) OpenFile(context.Context, *models.Submission, int) (models.SubmissionFile, io.ReadCloser, error) {
	return models.SubmissionFile{}, nil, nil
}

func (fakeRoutesSubmissionService) ListParticipantCourses(context.Context, string) ([]models.Course, error) {
	return []models.Course{}, nil
}

func (fakeRoutesSubmissionService) GetParticipantCourse(context.Context, string, string) (*models.ParticipantCourseDetail, error) {
	return nil, nil
}

func (fakeRoutesSubmissionService) VerifyParticipantEnrolled(context.Context, string, string) error {
	return nil
}

func TestParticipantCoursesDetailRoute_Permissions(t *testing.T) {
	// Arrange
	r := chi.NewRouter()
	RegisterRoutes(r, jwtPorRol{}, Controllers{
		Submission: controllers.NewSubmissionController(nil, nil, fakeRoutesSubmissionService{}),
	})

	cases := []struct {
		role string
		want int
	}{
		{role: "role_admin", want: http.StatusOK},
		{role: "role_volunteer", want: http.StatusOK},
		{role: "role_participant", want: http.StatusForbidden},
		{role: "role_teacher", want: http.StatusForbidden},
		{role: "role_company", want: http.StatusForbidden},
		{role: "", want: http.StatusUnauthorized},
	}

	for _, tc := range cases {
		// Act
		req := httptest.NewRequest(http.MethodGet, "/api/participants/p-1/cursos", nil)
		if tc.role != "" {
			req.Header.Set("Authorization", "Bearer "+tc.role)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		// Assert
		if w.Code != tc.want {
			t.Errorf("role %q: got status %d, want %d (body: %s)", tc.role, w.Code, tc.want, w.Body.String())
		}
	}
}
