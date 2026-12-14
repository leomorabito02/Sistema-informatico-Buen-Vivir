package controllers_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"buenvivir/education/internal/controllers"
	"buenvivir/education/internal/models"
	"buenvivir/education/internal/services"
)

type MockSubmissionCommentService struct {
	mock.Mock
}

func (m *MockSubmissionCommentService) Create(ctx context.Context, sub *models.Submission, autorID, autorRol, texto string) (*models.SubmissionComment, error) {
	args := m.Called(ctx, sub, autorID, autorRol, texto)
	if c := args.Get(0); c != nil {
		return c.(*models.SubmissionComment), args.Error(1)
	}
	return nil, args.Error(1)
}

func (m *MockSubmissionCommentService) List(ctx context.Context, entregaID string) ([]models.SubmissionComment, error) {
	args := m.Called(ctx, entregaID)
	if l := args.Get(0); l != nil {
		return l.([]models.SubmissionComment), args.Error(1)
	}
	return nil, args.Error(1)
}

func newCommentController() (*controllers.SubmissionController, *MockCourseService, *MockActivityService, *MockSubmissionService, *MockSubmissionCommentService) {
	ctrl, courseSvc, activitySvc, submissionSvc := newSubmissionController()
	comments := new(MockSubmissionCommentService)
	nombres := services.NewTeacherNames(func(_ context.Context, ids []string) (map[string]string, error) {
		return map[string]string{"teacher-1": "Laura Díaz"}, nil
	})
	return ctrl.WithTeacherNames(nombres).WithComments(comments), courseSvc, activitySvc, submissionSvc, comments
}

func commentRequest(method, body, userID, role string) *http.Request {
	req := httptest.NewRequest(method, "/api/entregas/a1_p1/comentarios", strings.NewReader(body))
	return withChiURLParams(withAuth(req, userID, role, false), "entregaId", "a1_p1")
}

func TestSubmissionController_CreateComment_ResponsibleTeacher(t *testing.T) {
	ctrl, courseSvc, activitySvc, svc, comments := newCommentController()
	svc.On("GetSubmission", mock.Anything, "a1_p1").Return(entregaConArchivo, nil)
	activitySvc.On("GetActivity", mock.Anything, "a1").Return(&models.Activity{ID: "a1", CursoID: "c1"}, nil)
	courseSvc.On("VerifyOwnership", mock.Anything, "c1", "teacher-1").Return(nil)
	comments.On("Create", mock.Anything, entregaConArchivo, "teacher-1", "role_teacher", "Muy buen trabajo").
		Return(&models.SubmissionComment{ID: "c1", EntregaID: "a1_p1", AutorID: "teacher-1", AutorRol: "role_teacher", Texto: "Muy buen trabajo", Fecha: time.Now()}, nil)

	w := httptest.NewRecorder()
	ctrl.CreateComment(w, commentRequest("POST", `{"texto":"Muy buen trabajo"}`, "teacher-1", "role_teacher"))

	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	var got models.SubmissionComment
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
	assert.Equal(t, "Laura Díaz", got.AutorNombre)
}

func TestSubmissionController_CreateComment_AdminAndVolunteer(t *testing.T) {
	for _, role := range []string{"role_admin", "role_volunteer"} {
		ctrl, _, _, svc, comments := newCommentController()
		svc.On("GetSubmission", mock.Anything, "a1_p1").Return(entregaConArchivo, nil)
		comments.On("Create", mock.Anything, entregaConArchivo, "u9", role, "Revisá el punto 2").
			Return(&models.SubmissionComment{ID: "c1", AutorID: "u9"}, nil)

		w := httptest.NewRecorder()
		ctrl.CreateComment(w, commentRequest("POST", `{"texto":"Revisá el punto 2"}`, "u9", role))

		assert.Equal(t, http.StatusCreated, w.Code, role)
	}
}

func TestSubmissionController_CreateComment_OtherTeacherForbidden(t *testing.T) {
	ctrl, courseSvc, activitySvc, svc, comments := newCommentController()
	svc.On("GetSubmission", mock.Anything, "a1_p1").Return(entregaConArchivo, nil)
	activitySvc.On("GetActivity", mock.Anything, "a1").Return(&models.Activity{ID: "a1", CursoID: "c1"}, nil)
	courseSvc.On("VerifyOwnership", mock.Anything, "c1", "teacher-2").Return(services.NewForbiddenError("no"))

	w := httptest.NewRecorder()
	ctrl.CreateComment(w, commentRequest("POST", `{"texto":"hola"}`, "teacher-2", "role_teacher"))

	assert.Equal(t, http.StatusForbidden, w.Code)
	comments.AssertNotCalled(t, "Create", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything)
}

func TestSubmissionController_CreateComment_ParticipantCannotComment(t *testing.T) {
	ctrl, _, _, svc, comments := newCommentController()

	w := httptest.NewRecorder()
	ctrl.CreateComment(w, commentRequest("POST", `{"texto":"hola"}`, "u1", "role_participant"))

	assert.Equal(t, http.StatusForbidden, w.Code)
	svc.AssertNotCalled(t, "GetSubmission", mock.Anything, mock.Anything)
	comments.AssertNotCalled(t, "Create", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything)
}

func TestSubmissionController_CreateComment_EmptyText(t *testing.T) {
	ctrl, _, _, svc, comments := newCommentController()
	svc.On("GetSubmission", mock.Anything, "a1_p1").Return(entregaConArchivo, nil)
	comments.On("Create", mock.Anything, entregaConArchivo, "u9", "role_admin", "  ").
		Return(nil, services.NewValidationError("escribí el comentario"))

	w := httptest.NewRecorder()
	ctrl.CreateComment(w, commentRequest("POST", `{"texto":"  "}`, "u9", "role_admin"))

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestSubmissionController_ListComments_OwnerParticipant(t *testing.T) {
	ctrl, _, _, svc, comments := newCommentController()
	svc.On("GetSubmission", mock.Anything, "a1_p1").Return(entregaConArchivo, nil)
	svc.On("ResolveParticipantID", mock.Anything, "tok").Return("p1", nil)
	comments.On("List", mock.Anything, "a1_p1").Return([]models.SubmissionComment{
		{ID: "c1", AutorID: "teacher-1", Texto: "Muy bien"},
	}, nil)

	w := httptest.NewRecorder()
	ctrl.ListComments(w, commentRequest("GET", "", "u1", "role_participant"))

	require.Equal(t, http.StatusOK, w.Code)
	var got []models.SubmissionComment
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
	require.Len(t, got, 1)
	assert.Equal(t, "Laura Díaz", got[0].AutorNombre)
}

func TestSubmissionController_ListComments_OtherParticipantForbidden(t *testing.T) {
	ctrl, _, _, svc, comments := newCommentController()
	svc.On("GetSubmission", mock.Anything, "a1_p1").Return(entregaConArchivo, nil)
	svc.On("ResolveParticipantID", mock.Anything, "tok").Return("p2", nil)

	w := httptest.NewRecorder()
	ctrl.ListComments(w, commentRequest("GET", "", "u2", "role_participant"))

	assert.Equal(t, http.StatusForbidden, w.Code)
	comments.AssertNotCalled(t, "List", mock.Anything, mock.Anything)
}
