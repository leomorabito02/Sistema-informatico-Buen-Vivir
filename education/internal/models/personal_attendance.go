package models

import "time"

// PersonalAttendanceReport consolidates a participant's daily center attendance
// and course activity submissions for staff consultation and export.
type PersonalAttendanceReport struct {
	ParticipanteID   string                         `json:"participanteId"`
	Nombre           string                         `json:"nombre,omitempty"`
	Apellido         string                         `json:"apellido,omitempty"`
	Desde            string                         `json:"desde,omitempty"`
	Hasta            string                         `json:"hasta,omitempty"`
	ResumenCentro    PersonalCenterSummary          `json:"resumenCentro"`
	AsistenciaCentro []GeneralAttendance            `json:"asistenciaCentro"`
	ResumenCursos    PersonalCoursesSummary         `json:"resumenCursos"`
	Cursos           []PersonalCourseSubmissionView `json:"cursos"`
}

// PersonalCenterSummary aggregates daily center attendance metrics.
type PersonalCenterSummary struct {
	Total      int     `json:"total"`
	Presentes  int     `json:"presentes"`
	Ausentes   int     `json:"ausentes"`
	Porcentaje float64 `json:"porcentaje"`
}

// PersonalCoursesSummary aggregates course activity submission metrics.
type PersonalCoursesSummary struct {
	CursosTotal           int     `json:"cursosTotal"`
	ActividadesTotal      int     `json:"actividadesTotal"`
	ActividadesEntregadas int     `json:"actividadesEntregadas"`
	Porcentaje            float64 `json:"porcentaje"`
}

// PersonalCourseSubmissionView summarizes a participant's submissions for one course.
type PersonalCourseSubmissionView struct {
	CursoID               string                   `json:"cursoId"`
	CursoTitulo           string                   `json:"cursoTitulo"`
	EstadoInscripcion     string                   `json:"estadoInscripcion"`
	FechaInscripcion      time.Time                `json:"fechaInscripcion"`
	ActividadesTotal      int                      `json:"actividadesTotal"`
	ActividadesEntregadas int                      `json:"actividadesEntregadas"`
	PorcentajeEntrega     float64                  `json:"porcentajeEntrega"`
	Actividades           []PersonalActivityStatus `json:"actividades"`
}

// PersonalActivityStatus represents one course activity and whether the participant submitted it.
type PersonalActivityStatus struct {
	ActividadID    string     `json:"actividadId"`
	Titulo         string     `json:"titulo"`
	FechaActividad time.Time  `json:"fechaActividad"`
	Entregado      bool       `json:"entregado"`
	FechaEntrega   *time.Time `json:"fechaEntrega,omitempty"`
}
