package controllers

import (
	"net/http"
	"sort"
	"strings"

	"github.com/go-chi/chi/v5"

	"buenvivir/education/internal/middlewares"
	"buenvivir/education/internal/models"
	"buenvivir/education/internal/services"
)

// DocenteAsistenciaController es la asistencia personal que consulta el docente interno:
// solo los participantes de sus cursos y solo las entregas en esos cursos.
type DocenteAsistenciaController struct {
	courseService       services.CourseService
	enrollmentService   services.EnrollmentService
	participanteService services.ParticipanteService
}

func NewDocenteAsistenciaController(
	courseService services.CourseService,
	enrollmentService services.EnrollmentService,
	participanteService services.ParticipanteService,
) *DocenteAsistenciaController {
	return &DocenteAsistenciaController{
		courseService:       courseService,
		enrollmentService:   enrollmentService,
		participanteService: participanteService,
	}
}

type participanteDeDocente struct {
	ParticipanteID string   `json:"participanteId"`
	Nombre         string   `json:"nombre,omitempty"`
	Apellido       string   `json:"apellido,omitempty"`
	Cursos         []string `json:"cursos"`
}

// ListParticipantes responde GET /api/docente/participantes: quienes están inscriptos
// (sin contar las bajas) en algún curso del docente, con los cursos en los que están.
func (c *DocenteAsistenciaController) ListParticipantes(w http.ResponseWriter, r *http.Request) {
	courses, err := c.courseService.ListCoursesByTeacher(r.Context(), teacherIDFromRequest(r))
	if err != nil {
		writeError(w, err)
		return
	}
	token, _ := r.Context().Value(middlewares.TokenKey).(string)
	porID := map[string]*participanteDeDocente{}
	for _, course := range courses {
		enrollments, err := c.enrollmentService.ListByCourseConNombres(r.Context(), course.ID, token)
		if err != nil {
			writeError(w, err)
			return
		}
		for _, e := range enrollments {
			if strings.EqualFold(e.Estado, models.EnrollmentEstadoBaja) {
				continue
			}
			p, ok := porID[e.ParticipanteID]
			if !ok {
				p = &participanteDeDocente{ParticipanteID: e.ParticipanteID, Cursos: []string{}}
				porID[e.ParticipanteID] = p
			}
			if p.Nombre == "" && p.Apellido == "" {
				p.Nombre, p.Apellido = e.Nombre, e.Apellido
			}
			p.Cursos = append(p.Cursos, course.Title)
		}
	}
	out := make([]participanteDeDocente, 0, len(porID))
	for _, p := range porID {
		out = append(out, *p)
	}
	sort.Slice(out, func(i, j int) bool {
		a := strings.ToLower(strings.TrimSpace(out[i].Nombre + " " + out[i].Apellido))
		b := strings.ToLower(strings.TrimSpace(out[j].Nombre + " " + out[j].Apellido))
		if a != b {
			return a < b
		}
		return out[i].ParticipanteID < out[j].ParticipanteID
	})
	writeJSON(w, http.StatusOK, out)
}

// AsistenciaPersonal responde GET /api/docente/participantes/{id}/asistencia-personal:
// las entregas del participante solo en los cursos del docente (?desde=&hasta= opcionales).
func (c *DocenteAsistenciaController) AsistenciaPersonal(w http.ResponseWriter, r *http.Request) {
	courses, err := c.courseService.ListCoursesByTeacher(r.Context(), teacherIDFromRequest(r))
	if err != nil {
		writeError(w, err)
		return
	}
	ids := make([]string, 0, len(courses))
	for _, course := range courses {
		ids = append(ids, course.ID)
	}
	q := r.URL.Query()
	token, _ := r.Context().Value(middlewares.TokenKey).(string)
	out, err := c.participanteService.AsistenciaPersonalEnCursos(
		r.Context(), chi.URLParam(r, "id"), q.Get("desde"), q.Get("hasta"), token, ids)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}
