package services_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"buenvivir/education/internal/models"
	"buenvivir/education/internal/services"
)

type stubParticipantIDResolver struct {
	participantID string
	err           error
}

func (r *stubParticipantIDResolver) ResolveParticipantIDByUserID(_ context.Context, _ string) (string, error) {
	return r.participantID, r.err
}

func TestCVAchievementsService_GetPublicCVByUserID_ReturnsAchievementsWithoutPII(t *testing.T) {
	// Arrange
	skillRepo := new(MockSkillRepository)
	subRepo := new(MockSubmissionRepository)
	enrollRepo := new(MockEnrollmentRepository)
	skillSvc := services.NewSkillService(skillRepo, subRepo)
	finalizados := newFakeFinalizados()
	start := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	end := time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)
	finalizados.items["c1"] = models.CursoFinalizado{
		CursoID:           "c1",
		Titulo:            "Huerta Orgánica",
		Area:              "Agroecología",
		Duracion:          "12 semanas",
		FechaFinalizacion: end,
	}

	resolver := &stubParticipantIDResolver{participantID: "part-1"}
	svc := services.NewCVAchievementsService(resolver, skillSvc, enrollRepo, nil, finalizados)

	skillRepo.On("ListByParticipant", mock.Anything, "part-1").Return([]models.ParticipantSkill{
		{HabilidadID: "compost"},
		{HabilidadID: "riego"},
	}, nil)
	skillRepo.On("GetCatalog", mock.Anything, []string{"compost", "riego"}).Return(map[string]models.Skill{
		"compost": {ID: "compost", Nombre: "Compostaje"},
		"riego":   {ID: "riego", Nombre: "Riego por goteo"},
	}, nil)
	enrollRepo.On("ListByParticipant", mock.Anything, "part-1").Return([]models.Enrollment{
		{CursoID: "c1", Estado: models.EnrollmentEstadoFinalizada, FechaInscripcion: start, FechaFinalizacion: &end},
		{CursoID: "c2", Estado: models.EnrollmentEstadoActiva, FechaInscripcion: start},
	}, nil)

	// Act
	res, err := svc.GetPublicCVByUserID(context.Background(), "usr-1")

	// Assert
	require.NoError(t, err)
	assert.Equal(t, []string{"Compostaje", "Riego por goteo"}, res.Habilidades)
	require.Len(t, res.CursosFinalizados, 1)
	assert.Equal(t, "Huerta Orgánica", res.CursosFinalizados[0].Titulo)
	assert.Equal(t, "Agroecología", res.CursosFinalizados[0].Area)
}

func TestCVAchievementsService_GetPublicCVByUserID_MissingUserReturnsEmpty(t *testing.T) {
	// Arrange
	svc := services.NewCVAchievementsService(&stubParticipantIDResolver{participantID: ""}, nil, nil, nil, nil)

	// Act
	res, err := svc.GetPublicCVByUserID(context.Background(), "usr-missing")

	// Assert
	require.NoError(t, err)
	assert.Empty(t, res.Habilidades)
	assert.Empty(t, res.CursosFinalizados)
}

func TestSkillService_SetCourseSkills_GrantsRetroactivelyToFinalized(t *testing.T) {
	// Arrange
	skillRepo := new(MockSkillRepository)
	enrollRepo := new(MockEnrollmentRepository)
	svc := services.NewSkillService(skillRepo, nil)
	services.SetSkillEnrollmentRepo(svc, enrollRepo)

	savedSkills := []models.Skill{{ID: "compostaje", Nombre: "Compostaje", Categoria: models.SkillCategoryNaturaleza}}
	skillRepo.On("SetCourseSkills", mock.Anything, "c1", savedSkills).Return(savedSkills, nil)
	enrollRepo.On("ListByCourse", mock.Anything, "c1").Return([]models.Enrollment{
		{ParticipanteID: "p1", Estado: models.EnrollmentEstadoFinalizada},
		{ParticipanteID: "p2", Estado: models.EnrollmentEstadoActiva},
	}, nil)
	skillRepo.On("GrantToParticipants", mock.Anything, []string{"p1"}, []string{"compostaje"}, mock.MatchedBy(func(g models.SkillGrant) bool {
		return g.Origen == models.SkillOrigenCurso && g.CursoID == "c1"
	})).Return(nil)

	// Act
	res, err := svc.SetCourseSkills(context.Background(), "c1", []models.SkillInput{
		{Nombre: "Compostaje", Categoria: models.SkillCategoryNaturaleza},
	})

	// Assert
	require.NoError(t, err)
	assert.Equal(t, savedSkills, res)
	skillRepo.AssertExpectations(t)
}
