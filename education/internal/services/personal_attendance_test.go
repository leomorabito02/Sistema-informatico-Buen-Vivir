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

type courseRepoWithManagement struct {
	MockCourseRepository
	drafts map[string]*models.Course
}

func (m *courseRepoWithManagement) GetFromManagement(_ context.Context, id string) (*models.Course, error) {
	if c, ok := m.drafts[id]; ok {
		return c, nil
	}
	return nil, repositories.ErrNotFound
}

func TestParticipanteService_AsistenciaPersonal_ValidatesInput(t *testing.T) {
	// Arrange
	svc := services.NewParticipanteService(nil, new(MockEnrollmentRepository), new(MockActivityRepository), new(MockAttendanceRepository), new(MockCourseRepository))

	// Act & Assert
	_, err := svc.AsistenciaPersonal(context.Background(), "   ", "", "", "")
	assert.Error(t, err)

	_, err = svc.AsistenciaPersonal(context.Background(), "p-1", "bad-date", "", "")
	assert.Error(t, err)

	_, err = svc.AsistenciaPersonal(context.Background(), "p-1", "2026-10-10", "2026-10-01", "")
	assert.Error(t, err)
}

func TestParticipanteService_AsistenciaPersonal_ConsolidatesCenterAndCourses(t *testing.T) {
	// Arrange
	enrollments := new(MockEnrollmentRepository)
	activities := new(MockActivityRepository)
	attendance := new(MockAttendanceRepository)
	courses := new(MockCourseRepository)
	generalRepo := new(MockGeneralAttendanceRepository)
	submissionRepo := new(MockSubmissionRepository)

	svc := services.NewParticipanteService(nil, enrollments, activities, attendance, courses)
	services.SetPersonalAttendanceRepos(svc, generalRepo, submissionRepo)

	fechaSub := time.Date(2026, 9, 12, 15, 0, 0, 0, time.UTC)
	generalRepo.On("ListByParticipant", mock.Anything, "p-1").Return([]models.GeneralAttendance{
		{Fecha: "2026-08-20", ParticipanteID: "p-1", Presente: true},
		{Fecha: "2026-09-01", ParticipanteID: "p-1", Presente: true, Observacion: "Puntual"},
		{Fecha: "2026-09-10", ParticipanteID: "p-1", Presente: false, Observacion: "Avisó"},
	}, nil)
	enrollments.On("ListByParticipant", mock.Anything, "p-1").Return([]models.Enrollment{
		{CursoID: "c-1", Estado: models.EnrollmentEstadoActiva, FechaInscripcion: time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)},
	}, nil)
	attendance.On("ListByParticipant", mock.Anything, "p-1").Return([]models.Attendance{
		{ActividadID: "a-1", ParticipanteID: "p-1", Presente: true},
	}, nil)
	courses.On("Get", mock.Anything, "c-1").Return(&models.Course{ID: "c-1", Title: "Huerta"}, nil)
	activities.On("ListByCourse", mock.Anything, "c-1").Return([]models.Activity{
		{ID: "a-1", CursoID: "c-1", Titulo: "Siembra", Fecha: time.Date(2026, 9, 5, 0, 0, 0, 0, time.UTC)},
		{ID: "a-2", CursoID: "c-1", Titulo: "Riego", Fecha: time.Date(2026, 9, 20, 0, 0, 0, 0, time.UTC)},
		{ID: "a-old", CursoID: "c-1", Titulo: "Intro", Fecha: time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)},
	}, nil)
	submissionRepo.On("GetForParticipant", mock.Anything, "p-1", []string{"a-old", "a-1", "a-2"}).Return(map[string]*models.Submission{
		"a-1": {ID: "a-1_p-1", ActividadID: "a-1", ParticipanteID: "p-1", FechaEntrega: fechaSub},
	}, nil)

	// Act
	report, err := svc.AsistenciaPersonal(context.Background(), "p-1", "2026-09-01", "2026-09-30", "")

	// Assert
	require.NoError(t, err)
	assert.Equal(t, 2, report.ResumenCentro.Total)
	assert.Equal(t, 1, report.ResumenCentro.Presentes)
	assert.Equal(t, 1, report.ResumenCentro.Ausentes)
	assert.Equal(t, 50.0, report.ResumenCentro.Porcentaje)
	assert.Equal(t, "2026-09-10", report.AsistenciaCentro[0].Fecha)
	assert.Equal(t, "2026-09-01", report.AsistenciaCentro[1].Fecha)

	require.Len(t, report.Cursos, 1)
	assert.Equal(t, "Huerta", report.Cursos[0].CursoTitulo)
	assert.Equal(t, 2, report.Cursos[0].ActividadesTotal)
	assert.Equal(t, 1, report.Cursos[0].ActividadesEntregadas)
	assert.Equal(t, 50.0, report.Cursos[0].PorcentajeEntrega)
	assert.True(t, report.Cursos[0].Actividades[0].Entregado)
	require.NotNil(t, report.Cursos[0].Actividades[0].FechaEntrega)
	assert.Equal(t, fechaSub, *report.Cursos[0].Actividades[0].FechaEntrega)
	assert.False(t, report.Cursos[0].Actividades[1].Entregado)
}

func TestParticipanteService_AsistenciaPersonal_ResolvesUnpublishedCourseTitle(t *testing.T) {
	// Arrange
	enrollments := new(MockEnrollmentRepository)
	activities := new(MockActivityRepository)
	attendance := new(MockAttendanceRepository)
	courses := &courseRepoWithManagement{
		drafts: map[string]*models.Course{
			"c-draft": {ID: "c-draft", Title: "Panadería artesanal"},
		},
	}
	generalRepo := new(MockGeneralAttendanceRepository)
	submissionRepo := new(MockSubmissionRepository)

	svc := services.NewParticipanteService(nil, enrollments, activities, attendance, courses)
	services.SetPersonalAttendanceRepos(svc, generalRepo, submissionRepo)

	generalRepo.On("ListByParticipant", mock.Anything, "p-1").Return([]models.GeneralAttendance{}, nil)
	enrollments.On("ListByParticipant", mock.Anything, "p-1").Return([]models.Enrollment{
		{CursoID: "c-draft", Estado: models.EnrollmentEstadoActiva, FechaInscripcion: time.Date(2026, 9, 2, 0, 0, 0, 0, time.UTC)},
		{CursoID: "c-gone", Estado: models.EnrollmentEstadoBaja, FechaInscripcion: time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)},
	}, nil)
	attendance.On("ListByParticipant", mock.Anything, "p-1").Return([]models.Attendance{}, nil)
	courses.On("Get", mock.Anything, "c-draft").Return(nil, repositories.ErrNotFound)
	courses.On("Get", mock.Anything, "c-gone").Return(nil, repositories.ErrNotFound)
	activities.On("ListByCourse", mock.Anything, "c-draft").Return([]models.Activity{}, nil)
	activities.On("ListByCourse", mock.Anything, "c-gone").Return([]models.Activity{}, nil)

	// Act
	report, err := svc.AsistenciaPersonal(context.Background(), "p-1", "", "", "")

	// Assert
	require.NoError(t, err)
	require.Len(t, report.Cursos, 2)
	assert.Equal(t, "Panadería artesanal (despublicado)", report.Cursos[0].CursoTitulo)
	assert.Equal(t, "Curso no disponible", report.Cursos[1].CursoTitulo)
}

func TestParticipanteService_AsistenciaPersonalEnCursos_SoloLosCursosDelDocente(t *testing.T) {
	enrollments := new(MockEnrollmentRepository)
	activities := new(MockActivityRepository)
	attendance := new(MockAttendanceRepository)
	courses := new(MockCourseRepository)
	generalRepo := new(MockGeneralAttendanceRepository)
	submissionRepo := new(MockSubmissionRepository)

	svc := services.NewParticipanteService(nil, enrollments, activities, attendance, courses)
	services.SetPersonalAttendanceRepos(svc, generalRepo, submissionRepo)

	enrollments.On("ListByParticipant", mock.Anything, "p-1").Return([]models.Enrollment{
		{CursoID: "c-mio", Estado: models.EnrollmentEstadoActiva, FechaInscripcion: time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)},
		{CursoID: "c-otro", Estado: models.EnrollmentEstadoActiva, FechaInscripcion: time.Date(2026, 9, 2, 0, 0, 0, 0, time.UTC)},
	}, nil)
	attendance.On("ListByParticipant", mock.Anything, "p-1").Return([]models.Attendance{}, nil)
	courses.On("Get", mock.Anything, "c-mio").Return(&models.Course{ID: "c-mio", Title: "Huerta"}, nil)
	activities.On("ListByCourse", mock.Anything, "c-mio").Return([]models.Activity{}, nil)

	report, err := svc.AsistenciaPersonalEnCursos(context.Background(), "p-1", "", "", "", []string{"c-mio"})

	require.NoError(t, err)
	require.Len(t, report.Cursos, 1, "el curso de otro docente no aparece")
	assert.Equal(t, "Huerta", report.Cursos[0].CursoTitulo)
	assert.Equal(t, 1, report.ResumenCursos.CursosTotal)
	assert.Empty(t, report.AsistenciaCentro, "el docente no ve la asistencia diaria al centro")
	generalRepo.AssertNotCalled(t, "ListByParticipant", mock.Anything, mock.Anything)
	courses.AssertNotCalled(t, "Get", mock.Anything, "c-otro")
}

func TestParticipanteService_AsistenciaPersonalEnCursos_ParticipanteAjeno(t *testing.T) {
	enrollments := new(MockEnrollmentRepository)
	attendance := new(MockAttendanceRepository)
	svc := services.NewParticipanteService(nil, enrollments, new(MockActivityRepository), attendance, new(MockCourseRepository))

	enrollments.On("ListByParticipant", mock.Anything, "p-2").Return([]models.Enrollment{
		{CursoID: "c-otro", Estado: models.EnrollmentEstadoActiva},
	}, nil)
	attendance.On("ListByParticipant", mock.Anything, "p-2").Return([]models.Attendance{}, nil)

	_, err := svc.AsistenciaPersonalEnCursos(context.Background(), "p-2", "", "", "", []string{"c-mio"})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "no está inscripto en tus cursos")
}
