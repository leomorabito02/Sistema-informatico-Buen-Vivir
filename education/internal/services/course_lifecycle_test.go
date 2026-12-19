package services_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"buenvivir/education/internal/models"
	"buenvivir/education/internal/repositories"
	"buenvivir/education/internal/services"
)

type fakeFinalizados struct {
	items map[string]models.CursoFinalizado
}

func newFakeFinalizados() *fakeFinalizados {
	return &fakeFinalizados{items: map[string]models.CursoFinalizado{}}
}

func (f *fakeFinalizados) Finalizar(_ context.Context, fin models.CursoFinalizado) error {
	if _, exists := f.items[fin.CursoID]; exists {
		return repositories.ErrCursoYaFinalizado
	}
	f.items[fin.CursoID] = fin
	return nil
}

func (f *fakeFinalizados) Reabrir(_ context.Context, cursoID string) error {
	delete(f.items, cursoID)
	return nil
}

func (f *fakeFinalizados) EstaFinalizado(_ context.Context, cursoID string) (bool, error) {
	_, ok := f.items[cursoID]
	return ok, nil
}

func (f *fakeFinalizados) Obtener(_ context.Context, cursoID string) (*models.CursoFinalizado, error) {
	fin, ok := f.items[cursoID]
	if !ok {
		return nil, nil
	}
	cp := fin
	return &cp, nil
}

func (f *fakeFinalizados) Todos(_ context.Context) (map[string]models.CursoFinalizado, error) {
	out := make(map[string]models.CursoFinalizado, len(f.items))
	for k, v := range f.items {
		out[k] = v
	}
	return out, nil
}

func TestCourseService_SetCourseStatus_FinalizeOnly100PercentCompleted(t *testing.T) {
	// Arrange
	repo := new(MockCourseRepository)
	enrollments := new(MockEnrollmentRepository)
	activities := new(MockActivityRepository)
	submissions := new(MockSubmissionRepository)
	skillRepo := new(MockSkillRepository)
	skillSvc := services.NewSkillService(skillRepo, submissions)
	finalizados := newFakeFinalizados()

	svc := services.NewCourseServiceConBaja(repo, nil, &fakeBajas{}, enrollments)
	services.SetCourseLifecycleDeps(svc, services.CourseLifecycleDeps{
		Finalizados: finalizados,
		Activities:  activities,
		Submissions: submissions,
		Skills:      skillSvc,
	})

	course := &models.Course{ID: "c1", Title: "Huerta", ResponsibleTeacher: "doc-1", TrainingArea: &models.TrainingArea{Name: "Agro"}}
	repo.On("Get", mock.Anything, "c1").Return(course, nil)
	activities.On("ListByCourse", mock.Anything, "c1").Return([]models.Activity{{ID: "a1"}, {ID: "a2"}}, nil)
	enrollments.On("ListByCourse", mock.Anything, "c1").Return([]models.Enrollment{
		{ParticipanteID: "p1", Estado: models.EnrollmentEstadoActiva},
		{ParticipanteID: "p2", Estado: models.EnrollmentEstadoActiva},
		{ParticipanteID: "p3", Estado: models.EnrollmentEstadoBaja},
	}, nil)
	submissions.On("ListByActivity", mock.Anything, "a1").Return([]models.Submission{
		{ParticipanteID: "p1"}, {ParticipanteID: "p2"}, {ParticipanteID: "p3"},
	}, nil)
	submissions.On("ListByActivity", mock.Anything, "a2").Return([]models.Submission{
		{ParticipanteID: "p1"},
	}, nil)
	enrollments.On("FinalizeParticipantsByCourse", mock.Anything, "c1", "Huerta", []string{"p1"}, mock.Anything).Return(1, nil)
	skillRepo.On("ListCourseLinks", mock.Anything, "c1").Return([]models.CourseSkill{{CursoID: "c1", HabilidadID: "compost"}}, nil)
	skillRepo.On("GrantToParticipants", mock.Anything, []string{"p1"}, []string{"compost"}, mock.MatchedBy(func(g models.SkillGrant) bool {
		return g.Origen == models.SkillOrigenCurso && g.CursoID == "c1"
	})).Return(nil)

	// Act
	updated, err := svc.SetCourseStatusAsTeacher(context.Background(), "c1", "doc-1", models.CourseEstadoFinalizado)

	// Assert
	require.NoError(t, err)
	assert.True(t, updated.Finalizado)
	assert.Equal(t, models.CourseEstadoFinalizado, updated.EstadoCurso)
	enrollments.AssertExpectations(t)
	skillRepo.AssertExpectations(t)
}

func TestCourseService_SetCourseStatus_Reopen(t *testing.T) {
	// Arrange
	repo := new(MockCourseRepository)
	enrollments := new(MockEnrollmentRepository)
	finalizados := newFakeFinalizados()
	finalizados.items["c1"] = models.CursoFinalizado{CursoID: "c1", Titulo: "Huerta", FechaFinalizacion: time.Now().UTC()}

	svc := services.NewCourseServiceConBaja(repo, nil, &fakeBajas{}, enrollments)
	services.SetCourseLifecycleDeps(svc, services.CourseLifecycleDeps{Finalizados: finalizados})

	course := &models.Course{ID: "c1", Title: "Huerta", ResponsibleTeacher: "doc-1"}
	repo.On("Get", mock.Anything, "c1").Return(course, nil)
	enrollments.On("ReopenByCourse", mock.Anything, "c1").Return(1, nil)

	// Act
	updated, err := svc.SetCourseStatus(context.Background(), "c1", models.CourseEstadoEnCurso)

	// Assert
	require.NoError(t, err)
	assert.False(t, updated.Finalizado)
	assert.Equal(t, models.CourseEstadoEnCurso, updated.EstadoCurso)
	assert.Empty(t, finalizados.items)
}

func TestCourseService_SetCourseStatusAsTeacher_Forbidden(t *testing.T) {
	// Arrange
	repo := new(MockCourseRepository)
	svc := services.NewCourseServiceConBaja(repo, nil, &fakeBajas{}, new(MockEnrollmentRepository))
	services.SetCourseLifecycleDeps(svc, services.CourseLifecycleDeps{Finalizados: newFakeFinalizados()})
	repo.On("Get", mock.Anything, "c1").Return(&models.Course{ID: "c1", ResponsibleTeacher: "doc-1"}, nil)

	// Act
	_, err := svc.SetCourseStatusAsTeacher(context.Background(), "c1", "doc-otro", models.CourseEstadoFinalizado)

	// Assert
	assert.Error(t, err)
	assert.True(t, services.IsForbiddenError(err))
}

func TestSubmissionService_Submit_BlockedWhenCourseFinalized(t *testing.T) {
	// Arrange
	subRepo := new(MockSubmissionRepository)
	actRepo := new(MockActivityRepository)
	enrRepo := new(MockEnrollmentRepository)
	finalizados := newFakeFinalizados()
	finalizados.items["c1"] = models.CursoFinalizado{CursoID: "c1"}

	svc := services.NewSubmissionService(subRepo, actRepo, enrRepo, nil, nil, nil)
	services.SetSubmissionFinalizadosRepo(svc, finalizados)

	actRepo.On("Get", mock.Anything, "a1").Return(&models.Activity{ID: "a1", CursoID: "c1"}, nil)
	enrRepo.On("ListByParticipant", mock.Anything, "p1").Return([]models.Enrollment{
		{CursoID: "c1", Estado: models.EnrollmentEstadoActiva},
	}, nil)

	// Act
	_, err := svc.Submit(context.Background(), "a1", "p1", "entrega", nil)

	// Assert
	assert.Error(t, err)
	assert.True(t, services.IsForbiddenError(err))
}
