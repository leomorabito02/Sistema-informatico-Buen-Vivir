package services

import (
	"context"
	"sort"
	"strings"
	"time"

	"buenvivir/education/internal/models"
	"buenvivir/education/internal/repositories"
)

// MaxResultadosParticipantes acota la respuesta del buscador: es un
// selector, no un listado.
const MaxResultadosParticipantes = 20

// ParticipanteService reúne lo que admin y voluntario consultan de un
// participante en Educación: el buscador del selector de inscripciones
// y su historial de asistencia (HU-19).
type ParticipanteService interface {
	// Buscar devuelve hasta 20 participantes aprobados cuyo nombre,
	// apellido o DNI contiene q (sin distinguir mayúsculas ni tildes).
	// Con cursoID, deja afuera a quienes ya tienen una inscripción
	// activa en ese curso.
	Buscar(ctx context.Context, q, cursoID, bearerToken string) ([]models.ParticipanteResumen, error)
	// HistorialAsistencia arma, por cada curso en el que se inscribió,
	// la lista de actividades con su asistencia.
	HistorialAsistencia(ctx context.Context, participanteID string) ([]models.HistorialCurso, error)
	// AsistenciaPersonal consolidates daily center attendance and course activity submissions
	// for a participant, optionally filtered by an inclusive YYYY-MM-DD date range.
	AsistenciaPersonal(ctx context.Context, participanteID, desde, hasta, bearerToken string) (*models.PersonalAttendanceReport, error)
	// AsistenciaPersonalEnCursos es la asistencia personal que ve un docente interno:
	// solo las entregas en los cursos indicados (los suyos), sin la asistencia diaria al
	// centro. Si el participante no está inscripto en ninguno, responde prohibido.
	AsistenciaPersonalEnCursos(ctx context.Context, participanteID, desde, hasta, bearerToken string, cursoIDs []string) (*models.PersonalAttendanceReport, error)
}

type participanteService struct {
	authClient            *repositories.AuthServiceClient
	enrollmentRepo        repositories.EnrollmentRepository
	activityRepo          repositories.ActivityRepository
	attendanceRepo        repositories.AttendanceRepository
	courseRepo            repositories.CourseRepository
	generalAttendanceRepo repositories.GeneralAttendanceRepository
	submissionRepo        repositories.SubmissionRepository
	finalizadosRepo       repositories.CursoFinalizadoRepository
}

// SetPersonalAttendanceRepos attaches repositories required for consolidated personal attendance reports.
func SetPersonalAttendanceRepos(
	svc ParticipanteService,
	generalAttendanceRepo repositories.GeneralAttendanceRepository,
	submissionRepo repositories.SubmissionRepository,
) {
	if s, ok := svc.(*participanteService); ok {
		s.generalAttendanceRepo = generalAttendanceRepo
		s.submissionRepo = submissionRepo
	}
}

// SetParticipanteFinalizadosRepo attaches finalized course snapshots as a title fallback
// when a course is no longer available in Contentful.
func SetParticipanteFinalizadosRepo(
	svc ParticipanteService,
	finalizadosRepo repositories.CursoFinalizadoRepository,
) {
	if s, ok := svc.(*participanteService); ok {
		s.finalizadosRepo = finalizadosRepo
	}
}

func NewParticipanteService(
	authClient *repositories.AuthServiceClient,
	enrollmentRepo repositories.EnrollmentRepository,
	activityRepo repositories.ActivityRepository,
	attendanceRepo repositories.AttendanceRepository,
	courseRepo repositories.CourseRepository,
) ParticipanteService {
	return &participanteService{
		authClient:     authClient,
		enrollmentRepo: enrollmentRepo,
		activityRepo:   activityRepo,
		attendanceRepo: attendanceRepo,
		courseRepo:     courseRepo,
	}
}

func (s *participanteService) activeCourseEnrollments(ctx context.Context, cursoID string) (map[string]bool, error) {
	inscriptos := map[string]bool{}
	if strings.TrimSpace(cursoID) == "" {
		return inscriptos, nil
	}
	enrollments, err := s.enrollmentRepo.ListByCourse(ctx, cursoID)
	if err != nil {
		return nil, err
	}
	for _, e := range enrollments {
		if e.Estado == models.EnrollmentEstadoActiva {
			inscriptos[e.ParticipanteID] = true
		}
	}
	return inscriptos, nil
}

func filterAndSortParticipants(directorio map[string]participanteDirectorio, inscriptos map[string]bool, q string) []models.ParticipanteResumen {
	out := []models.ParticipanteResumen{}
	for id, p := range directorio {
		if !p.Aprobado || inscriptos[id] || !coincideParticipante(p, q) {
			continue
		}
		out = append(out, models.ParticipanteResumen{ParticipanteID: id, Nombre: p.Nombre, Apellido: p.Apellido})
	}
	sort.Slice(out, func(i, j int) bool {
		a := normalizar(out[i].Apellido + " " + out[i].Nombre)
		b := normalizar(out[j].Apellido + " " + out[j].Nombre)
		if a != b {
			return a < b
		}
		return out[i].ParticipanteID < out[j].ParticipanteID
	})
	if len(out) > MaxResultadosParticipantes {
		return out[:MaxResultadosParticipantes]
	}
	return out
}

func (s *participanteService) Buscar(ctx context.Context, q, cursoID, bearerToken string) ([]models.ParticipanteResumen, error) {
	q = normalizar(q)
	if len([]rune(q)) < 2 {
		return nil, NewValidationError("Escribí al menos 2 letras del nombre o del DNI")
	}
	if len([]rune(q)) > MaxBusquedaCursos {
		return nil, NewValidationError("La búsqueda admite hasta 100 caracteres")
	}

	directorio, err := directorioParticipantes(ctx, s.authClient, bearerToken)
	if err != nil {
		return nil, err
	}
	inscriptos, err := s.activeCourseEnrollments(ctx, cursoID)
	if err != nil {
		return nil, err
	}
	return filterAndSortParticipants(directorio, inscriptos, q), nil
}

// coincideParticipante: q (ya normalizado) en "nombre apellido",
// "apellido nombre" o el DNI.
func coincideParticipante(p participanteDirectorio, q string) bool {
	return strings.Contains(normalizar(p.Nombre+" "+p.Apellido), q) ||
		strings.Contains(normalizar(p.Apellido+" "+p.Nombre), q) ||
		(p.DNI != "" && strings.Contains(p.DNI, q))
}

func (s *participanteService) buildHistorialCurso(ctx context.Context, e models.Enrollment, presente map[string]bool) (models.HistorialCurso, error) {
	activities, err := s.activityRepo.ListByCourse(ctx, e.CursoID)
	if err != nil {
		return models.HistorialCurso{}, err
	}
	sort.Slice(activities, func(i, j int) bool { return activities[i].Fecha.Before(activities[j].Fecha) })

	h := models.HistorialCurso{
		CursoID:           e.CursoID,
		CursoTitulo:       s.tituloCurso(ctx, e.CursoID),
		EstadoInscripcion: e.Estado,
		FechaInscripcion:  e.FechaInscripcion,
		ActividadesTotal:  len(activities),
		Actividades:       make([]models.HistorialActividad, 0, len(activities)),
	}
	for _, a := range activities {
		if presente[a.ID] {
			h.ActividadesAsistidas++
		}
		h.Actividades = append(h.Actividades, models.HistorialActividad{
			ActividadID: a.ID, Titulo: a.Titulo, Fecha: a.Fecha, Presente: presente[a.ID],
		})
	}
	if h.ActividadesTotal > 0 {
		h.PorcentajeAsistencia = float64(h.ActividadesAsistidas) / float64(h.ActividadesTotal) * 100
	}
	return h, nil
}

func (s *participanteService) HistorialAsistencia(ctx context.Context, participanteID string) ([]models.HistorialCurso, error) {
	if strings.TrimSpace(participanteID) == "" {
		return nil, NewValidationError("participanteId es obligatorio")
	}
	enrollments, err := s.enrollmentRepo.ListByParticipant(ctx, participanteID)
	if err != nil {
		return nil, err
	}
	attendances, err := s.attendanceRepo.ListByParticipant(ctx, participanteID)
	if err != nil {
		return nil, err
	}
	presente := make(map[string]bool, len(attendances))
	for _, a := range attendances {
		if a.Presente {
			presente[a.ActividadID] = true
		}
	}

	out := make([]models.HistorialCurso, 0, len(enrollments))
	for _, e := range enrollments {
		h, err := s.buildHistorialCurso(ctx, e, presente)
		if err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].FechaInscripcion.After(out[j].FechaInscripcion) })
	return out, nil
}

// tituloCurso resolves the course title from CDA (published), falling back to
// CMA (unpublished draft) and finalized course snapshots before returning
// "Curso no disponible".
func (s *participanteService) tituloCurso(ctx context.Context, cursoID string) string {
	if c, err := s.courseRepo.Get(ctx, cursoID); err == nil && c != nil && strings.TrimSpace(c.Title) != "" {
		return c.Title
	}
	if mg, ok := s.courseRepo.(courseManagementGetter); ok {
		if draft, err := mg.GetFromManagement(ctx, cursoID); err == nil && draft != nil && strings.TrimSpace(draft.Title) != "" {
			return draft.Title + " (despublicado)"
		}
	}
	if s.finalizadosRepo != nil {
		if fin, err := s.finalizadosRepo.Obtener(ctx, cursoID); err == nil && fin != nil && strings.TrimSpace(fin.Titulo) != "" {
			return fin.Titulo
		}
	}
	return "Curso no disponible"
}

func parseOptionalDateRange(desde, hasta string) (string, string, error) {
	desde = strings.TrimSpace(desde)
	hasta = strings.TrimSpace(hasta)
	var d, h time.Time
	var err error
	if desde != "" {
		if d, err = time.Parse(fechaLayout, desde); err != nil {
			return "", "", NewValidationError("fecha 'desde' inválida: se espera YYYY-MM-DD")
		}
	}
	if hasta != "" {
		if h, err = time.Parse(fechaLayout, hasta); err != nil {
			return "", "", NewValidationError("fecha 'hasta' inválida: se espera YYYY-MM-DD")
		}
	}
	if desde != "" && hasta != "" && h.Before(d) {
		return "", "", NewValidationError("la fecha 'desde' no puede ser posterior a 'hasta'")
	}
	return desde, hasta, nil
}

func dateInRange(dateYMD, desde, hasta string) bool {
	if desde != "" && dateYMD < desde {
		return false
	}
	if hasta != "" && dateYMD > hasta {
		return false
	}
	return true
}

func percentage(part, total int) float64 {
	if total <= 0 {
		return 0
	}
	return float64(part) / float64(total) * 100
}

func (s *participanteService) loadCenterAttendance(
	ctx context.Context,
	participanteID, desde, hasta string,
) ([]models.GeneralAttendance, models.PersonalCenterSummary, error) {
	if s.generalAttendanceRepo == nil {
		return []models.GeneralAttendance{}, models.PersonalCenterSummary{}, nil
	}
	all, err := s.generalAttendanceRepo.ListByParticipant(ctx, participanteID)
	if err != nil {
		return nil, models.PersonalCenterSummary{}, err
	}
	filtered := make([]models.GeneralAttendance, 0, len(all))
	presentes := 0
	for _, rec := range all {
		if !dateInRange(rec.Fecha, desde, hasta) {
			continue
		}
		if rec.Presente {
			presentes++
		}
		filtered = append(filtered, rec)
	}
	sort.Slice(filtered, func(i, j int) bool { return filtered[i].Fecha > filtered[j].Fecha })
	summary := models.PersonalCenterSummary{
		Total:      len(filtered),
		Presentes:  presentes,
		Ausentes:   len(filtered) - presentes,
		Porcentaje: percentage(presentes, len(filtered)),
	}
	return filtered, summary, nil
}

func activityMatchesRange(activityDate time.Time, sub *models.Submission, desde, hasta string) bool {
	if desde == "" && hasta == "" {
		return true
	}
	if !activityDate.IsZero() && dateInRange(activityDate.Format(fechaLayout), desde, hasta) {
		return true
	}
	return sub != nil && !sub.FechaEntrega.IsZero() && dateInRange(sub.FechaEntrega.Format(fechaLayout), desde, hasta)
}

func (s *participanteService) loadSubmissionsByActivity(ctx context.Context, participanteID string, activities []models.Activity) map[string]*models.Submission {
	subs := map[string]*models.Submission{}
	if s.submissionRepo == nil || len(activities) == 0 {
		return subs
	}
	ids := make([]string, len(activities))
	for i, a := range activities {
		ids[i] = a.ID
	}
	if loaded, err := s.submissionRepo.GetForParticipant(ctx, participanteID, ids); err == nil {
		return loaded
	}
	return subs
}

func toPersonalActivityStatus(a models.Activity, sub *models.Submission, isPresent bool) models.PersonalActivityStatus {
	var fechaEntrega *time.Time
	if sub != nil && !sub.FechaEntrega.IsZero() {
		t := sub.FechaEntrega
		fechaEntrega = &t
	}
	return models.PersonalActivityStatus{
		ActividadID:    a.ID,
		Titulo:         a.Titulo,
		FechaActividad: a.Fecha,
		Entregado:      sub != nil || isPresent,
		FechaEntrega:   fechaEntrega,
	}
}

func (s *participanteService) buildCourseSubmissionView(
	ctx context.Context,
	participanteID string,
	enrollment models.Enrollment,
	presente map[string]bool,
	desde, hasta string,
) (models.PersonalCourseSubmissionView, error) {
	activities, err := s.activityRepo.ListByCourse(ctx, enrollment.CursoID)
	if err != nil {
		return models.PersonalCourseSubmissionView{}, err
	}
	sort.Slice(activities, func(i, j int) bool { return activities[i].Fecha.Before(activities[j].Fecha) })
	subs := s.loadSubmissionsByActivity(ctx, participanteID, activities)

	view := models.PersonalCourseSubmissionView{
		CursoID:           enrollment.CursoID,
		CursoTitulo:       s.tituloCurso(ctx, enrollment.CursoID),
		EstadoInscripcion: enrollment.Estado,
		FechaInscripcion:  enrollment.FechaInscripcion,
		Actividades:       make([]models.PersonalActivityStatus, 0, len(activities)),
	}
	for _, a := range activities {
		sub := subs[a.ID]
		if !activityMatchesRange(a.Fecha, sub, desde, hasta) {
			continue
		}
		item := toPersonalActivityStatus(a, sub, presente[a.ID])
		if item.Entregado {
			view.ActividadesEntregadas++
		}
		view.Actividades = append(view.Actividades, item)
	}
	view.ActividadesTotal = len(view.Actividades)
	view.PorcentajeEntrega = percentage(view.ActividadesEntregadas, view.ActividadesTotal)
	return view, nil
}

// loadCourseSubmissions arma las entregas por curso. Con soloCursos, deja afuera los
// cursos que no están en ese conjunto.
func (s *participanteService) loadCourseSubmissions(
	ctx context.Context,
	participanteID, desde, hasta string,
	soloCursos map[string]bool,
) ([]models.PersonalCourseSubmissionView, models.PersonalCoursesSummary, error) {
	enrollments, err := s.enrollmentRepo.ListByParticipant(ctx, participanteID)
	if err != nil {
		return nil, models.PersonalCoursesSummary{}, err
	}
	presente := make(map[string]bool)
	if s.attendanceRepo != nil {
		attendances, attErr := s.attendanceRepo.ListByParticipant(ctx, participanteID)
		if attErr != nil {
			return nil, models.PersonalCoursesSummary{}, attErr
		}
		for _, a := range attendances {
			if a.Presente {
				presente[a.ActividadID] = true
			}
		}
	}

	cursos := make([]models.PersonalCourseSubmissionView, 0, len(enrollments))
	totalAct := 0
	totalEnt := 0
	for _, e := range enrollments {
		if soloCursos != nil && !soloCursos[e.CursoID] {
			continue
		}
		view, viewErr := s.buildCourseSubmissionView(ctx, participanteID, e, presente, desde, hasta)
		if viewErr != nil {
			return nil, models.PersonalCoursesSummary{}, viewErr
		}
		totalAct += view.ActividadesTotal
		totalEnt += view.ActividadesEntregadas
		cursos = append(cursos, view)
	}
	sort.Slice(cursos, func(i, j int) bool { return cursos[i].FechaInscripcion.After(cursos[j].FechaInscripcion) })
	summary := models.PersonalCoursesSummary{
		CursosTotal:           len(cursos),
		ActividadesTotal:      totalAct,
		ActividadesEntregadas: totalEnt,
		Porcentaje:            percentage(totalEnt, totalAct),
	}
	return cursos, summary, nil
}

func (s *participanteService) AsistenciaPersonal(
	ctx context.Context,
	participanteID, desde, hasta, bearerToken string,
) (*models.PersonalAttendanceReport, error) {
	participanteID = strings.TrimSpace(participanteID)
	if participanteID == "" {
		return nil, NewValidationError("participanteId es obligatorio")
	}
	desde, hasta, err := parseOptionalDateRange(desde, hasta)
	if err != nil {
		return nil, err
	}

	centerRows, centerSummary, err := s.loadCenterAttendance(ctx, participanteID, desde, hasta)
	if err != nil {
		return nil, err
	}
	courses, coursesSummary, err := s.loadCourseSubmissions(ctx, participanteID, desde, hasta, nil)
	if err != nil {
		return nil, err
	}

	report := &models.PersonalAttendanceReport{
		ParticipanteID:   participanteID,
		Desde:            desde,
		Hasta:            hasta,
		ResumenCentro:    centerSummary,
		AsistenciaCentro: centerRows,
		ResumenCursos:    coursesSummary,
		Cursos:           courses,
	}
	s.completarNombre(ctx, report, bearerToken)
	return report, nil
}

func (s *participanteService) AsistenciaPersonalEnCursos(
	ctx context.Context,
	participanteID, desde, hasta, bearerToken string,
	cursoIDs []string,
) (*models.PersonalAttendanceReport, error) {
	participanteID = strings.TrimSpace(participanteID)
	if participanteID == "" {
		return nil, NewValidationError("participanteId es obligatorio")
	}
	desde, hasta, err := parseOptionalDateRange(desde, hasta)
	if err != nil {
		return nil, err
	}
	solo := make(map[string]bool, len(cursoIDs))
	for _, id := range cursoIDs {
		solo[id] = true
	}
	courses, coursesSummary, err := s.loadCourseSubmissions(ctx, participanteID, desde, hasta, solo)
	if err != nil {
		return nil, err
	}
	if len(courses) == 0 {
		return nil, NewForbiddenError("Ese participante no está inscripto en tus cursos.")
	}
	report := &models.PersonalAttendanceReport{
		ParticipanteID:   participanteID,
		Desde:            desde,
		Hasta:            hasta,
		AsistenciaCentro: []models.GeneralAttendance{},
		ResumenCursos:    coursesSummary,
		Cursos:           courses,
	}
	s.completarNombre(ctx, report, bearerToken)
	return report, nil
}

func (s *participanteService) completarNombre(ctx context.Context, report *models.PersonalAttendanceReport, bearerToken string) {
	if s.authClient == nil {
		return
	}
	if u, err := s.authClient.GetParticipantName(ctx, report.ParticipanteID, bearerToken); err == nil {
		report.Nombre = u.FirstName
		report.Apellido = u.LastName
	}
}
