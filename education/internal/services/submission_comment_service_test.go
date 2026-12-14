package services_test

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"buenvivir/education/internal/models"
	"buenvivir/education/internal/services"
)

type mockSubmissionCommentRepo struct {
	mock.Mock
}

func (m *mockSubmissionCommentRepo) Create(ctx context.Context, sub *models.Submission, activity *models.Activity, c models.SubmissionComment) (*models.SubmissionComment, error) {
	args := m.Called(ctx, sub, activity, c)
	if v := args.Get(0); v != nil {
		return v.(*models.SubmissionComment), args.Error(1)
	}
	return nil, args.Error(1)
}

func (m *mockSubmissionCommentRepo) ListBySubmission(ctx context.Context, entregaID string) ([]models.SubmissionComment, error) {
	args := m.Called(ctx, entregaID)
	if v := args.Get(0); v != nil {
		return v.([]models.SubmissionComment), args.Error(1)
	}
	return nil, args.Error(1)
}

var entregaComentada = &models.Submission{ID: "a1_p1", ActividadID: "a1", ParticipanteID: "p1"}

func TestSubmissionCommentService_Create_TrimsAndSaves(t *testing.T) {
	repo := new(mockSubmissionCommentRepo)
	activities := new(MockActivityRepository)
	activity := &models.Activity{ID: "a1", CursoID: "c1", Titulo: "Armado de canteros"}
	activities.On("Get", mock.Anything, "a1").Return(activity, nil)
	repo.On("Create", mock.Anything, entregaComentada, activity, mock.MatchedBy(func(c models.SubmissionComment) bool {
		return c.Texto == "Muy buen trabajo" && c.AutorID == "t1" && c.AutorRol == "role_teacher" && !c.Fecha.IsZero()
	})).Return(&models.SubmissionComment{ID: "c1"}, nil)

	got, err := services.NewSubmissionCommentService(repo, activities).
		Create(t.Context(), entregaComentada, "t1", "role_teacher", "  Muy buen trabajo \n")

	require.NoError(t, err)
	assert.Equal(t, "c1", got.ID)
	repo.AssertExpectations(t)
}

func TestSubmissionCommentService_Create_RejectsEmptyAndTooLong(t *testing.T) {
	repo := new(mockSubmissionCommentRepo)
	svc := services.NewSubmissionCommentService(repo, new(MockActivityRepository))

	for _, texto := range []string{"   ", strings.Repeat("a", 2001)} {
		_, err := svc.Create(t.Context(), entregaComentada, "t1", "role_teacher", texto)
		assert.True(t, services.IsValidationError(err), "texto de %d caracteres", len(texto))
	}
	repo.AssertNotCalled(t, "Create", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
}

func TestSubmissionCommentService_List(t *testing.T) {
	repo := new(mockSubmissionCommentRepo)
	repo.On("ListBySubmission", mock.Anything, "a1_p1").Return([]models.SubmissionComment{{ID: "c1"}, {ID: "c2"}}, nil)

	got, err := services.NewSubmissionCommentService(repo, new(MockActivityRepository)).List(t.Context(), "a1_p1")

	require.NoError(t, err)
	assert.Len(t, got, 2)
}
