package models

import "time"

const (
	CourseEstadoEnCurso    = "en_curso"
	CourseEstadoFinalizado = "finalizado"
)

// CursoFinalizado represents a finalized course snapshot stored in Firestore
// ("cursos_finalizados"), keyed by cursoID.
type CursoFinalizado struct {
	CursoID           string    `json:"cursoId" firestore:"curso_id"`
	Titulo            string    `json:"titulo" firestore:"titulo"`
	Area              string    `json:"area,omitempty" firestore:"area,omitempty"`
	Duracion          string    `json:"duracion,omitempty" firestore:"duracion,omitempty"`
	Modalidad         string    `json:"modalidad,omitempty" firestore:"modalidad,omitempty"`
	FechaFinalizacion time.Time `json:"fechaFinalizacion" firestore:"fecha_finalizacion"`
	FinalizadoPor     string    `json:"finalizadoPor,omitempty" firestore:"finalizado_por,omitempty"`
}

// CourseStatusInput is the request payload for changing a course's lifecycle status.
type CourseStatusInput struct {
	Estado string `json:"estado"`
}

// CompletedCourseItem is the minimized course representation exposed in CV views.
type CompletedCourseItem struct {
	CursoID           string     `json:"cursoId"`
	Titulo            string     `json:"titulo"`
	Area              string     `json:"area,omitempty"`
	Duracion          string     `json:"duracion,omitempty"`
	FechaInscripcion  *time.Time `json:"fechaInscripcion,omitempty"`
	FechaFinalizacion *time.Time `json:"fechaFinalizacion,omitempty"`
}

// PublicCVAchievements is the zero-PII payload returned by the public CV endpoint.
type PublicCVAchievements struct {
	Habilidades       []string              `json:"habilidades"`
	CursosFinalizados []CompletedCourseItem `json:"cursosFinalizados"`
}
