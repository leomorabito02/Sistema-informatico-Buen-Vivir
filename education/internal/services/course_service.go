package services

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"buenvivir/education/internal/events"
	"buenvivir/education/internal/events/producers"
	"buenvivir/education/internal/models"
	"buenvivir/education/internal/repositories"
)

// CourseService valida las reglas de negocio de los cursos antes de delegar en el repository.
type CourseService interface {
	ListCourses(ctx context.Context) ([]models.Course, error)
	GetCourse(ctx context.Context, id string) (*models.Course, error)
	CreateCourse(ctx context.Context, input models.CourseInput) (*models.Course, error)
	UpdateCourse(ctx context.Context, id string, input models.CourseInput) (*models.Course, error)
	// DeleteCourse es la baja lógica del curso (HU-16): no lo borra de
	// Contentful. Lo marca como dado de baja (sale del catálogo y no
	// acepta inscripciones), con su registro de auditoría, y lo deja
	// publicado para que quien lo cursó lo siga viendo en "Mis cursos".
	DeleteCourse(ctx context.Context, id string) error
	PublishCourse(ctx context.Context, id string) error
	UnpublishCourse(ctx context.Context, id string) error

	// ListCoursesByTeacher lista los cursos publicados del docente.
	ListCoursesByTeacher(ctx context.Context, teacherID string) ([]models.Course, error)
	// ListDraftCoursesByTeacher lista los borradores del docente (CMA).
	ListDraftCoursesByTeacher(ctx context.Context, teacherID string) ([]models.Course, error)
	// ListAllDraftCourses lista todos los cursos en borrador (para administración).
	ListAllDraftCourses(ctx context.Context) ([]models.Course, error)
	// CreateCourseAsTeacher crea el curso en borrador a nombre del docente autenticado;
	// queda pendiente de que un role_admin lo publique.
	CreateCourseAsTeacher(ctx context.Context, teacherID string, input models.CourseInput) (*models.Course, error)
	// UpdateCourseAsTeacher es el PUT restringido para el docente
	// responsable: verifica ownership antes de delegar y no permite
	// reasignar responsibleTeacher a otro id.
	UpdateCourseAsTeacher(ctx context.Context, id, teacherID string, input models.CourseInput) (*models.Course, error)
	// DeleteCourseAsTeacher da de baja un curso propio en borrador. Uno publicado lo da
	// de baja el administrador.
	DeleteCourseAsTeacher(ctx context.Context, id, teacherID string) error
	// VerifyOwnership confirma que cursoID esté publicado y que
	// teacherID sea su responsibleTeacher. La usan también los
	// endpoints de actividades/asistencia/inscriptos/progreso del
	// docente antes de operar sobre un curso.
	VerifyOwnership(ctx context.Context, cursoID, teacherID string) error
	// VerifyExists confirma que el curso exista, publicado o en
	// borrador (consulta la CMA). Lo usan admin/voluntario antes de
	// crear actividades, que se pueden armar antes de publicar.
	VerifyExists(ctx context.Context, cursoID string) error
	// SetCourseStatus changes a published course's lifecycle status ("en_curso" or "finalizado").
	SetCourseStatus(ctx context.Context, id, estado string) (*models.Course, error)
	// SetCourseStatusAsTeacher changes the lifecycle status of a course owned by teacherID.
	SetCourseStatusAsTeacher(ctx context.Context, id, teacherID, estado string) (*models.Course, error)
}

// CourseLifecycleDeps bundles optional repositories/services used for manual course finalization.
type CourseLifecycleDeps struct {
	Finalizados repositories.CursoFinalizadoRepository
	Activities  repositories.ActivityRepository
	Submissions repositories.SubmissionRepository
	Skills      SkillService
}

type courseService struct {
	repo          repositories.CourseRepository
	kvSync        KVSyncService
	events        *producers.Educacion
	bajas         repositories.CursoBajaRepository
	inscripciones repositories.EnrollmentRepository
	finalizados   repositories.CursoFinalizadoRepository
	activities    repositories.ActivityRepository
	submissions   repositories.SubmissionRepository
	skills        SkillService
}

// SetCourseLifecycleDeps attaches manual course finalization dependencies.
func SetCourseLifecycleDeps(svc CourseService, deps CourseLifecycleDeps) {
	if s, ok := svc.(*courseService); ok {
		s.finalizados = deps.Finalizados
		s.activities = deps.Activities
		s.submissions = deps.Submissions
		s.skills = deps.Skills
	}
}

func NewCourseService(repo repositories.CourseRepository, kvSync ...KVSyncService) CourseService {
	return NewCourseServiceWithEvents(repo, nil, kvSync...)
}

// NewCourseServiceWithEvents es NewCourseService publicando los eventos
// de cursos (curso.*, contenido_docente.*). events nil = no publica.
func NewCourseServiceWithEvents(repo repositories.CourseRepository, events *producers.Educacion, kvSync ...KVSyncService) CourseService {
	var sync KVSyncService
	if len(kvSync) > 0 {
		sync = kvSync[0]
	}
	return &courseService{repo: repo, kvSync: sync, events: events}
}

// NewCourseServiceConBaja suma la baja lógica (HU-16): bajas guarda la
// marca y inscripciones permite contar los inscriptos activos al darlo
// de baja. Sin bajas, DeleteCourse falla y el catálogo no filtra nada.
func NewCourseServiceConBaja(repo repositories.CourseRepository, events *producers.Educacion, bajas repositories.CursoBajaRepository, inscripciones repositories.EnrollmentRepository, kvSync ...KVSyncService) CourseService {
	s := NewCourseServiceWithEvents(repo, events, kvSync...).(*courseService)
	s.bajas = bajas
	s.inscripciones = inscripciones
	return s
}

// errBajaNoConfigurada: el servicio se armó sin el repositorio de bajas.
var errBajaNoConfigurada = errors.New("la baja de cursos no está configurada")

// sinBajas saca de la lista los cursos dados de baja (HU-16).
func (s *courseService) sinBajas(ctx context.Context, courses []models.Course, err error) ([]models.Course, error) {
	if err != nil || s.bajas == nil {
		return courses, err
	}
	bajas, err := s.bajas.IDs(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]models.Course, 0, len(courses))
	for _, c := range courses {
		if !bajas[c.ID] {
			out = append(out, c)
		}
	}
	return out, nil
}

// publish registra un evento de curso. Los cursos viven en Contentful,
// sin transacción compartida con el outbox: el evento se escribe
// después de que Contentful confirmó el cambio. Si esa escritura falla,
// el cambio ya está hecho y no se revierte: se deja en el log (con el
// correlation id) para poder reenviarlo. Ver docs/eventos/README.md.
func (s *courseService) publish(ctx context.Context, eventType, cursoID string, emit func() error) {
	if err := emit(); err != nil {
		slog.ErrorContext(ctx, "no se pudo registrar el evento de curso",
			slog.String("event_type", eventType),
			slog.String("curso_id", cursoID),
			slog.String("correlation_id", events.CorrelationIDFrom(ctx)),
			slog.String("resultado", "error"),
			slog.String("error", err.Error()))
	}
}

func (s *courseService) syncKV() {
	if s.kvSync != nil {
		s.kvSync.SyncCourseStatsAsync()
	}
}

func (s *courseService) ListCourses(ctx context.Context) ([]models.Course, error) {
	courses, err := s.repo.List(ctx)
	courses, err = s.sinBajas(ctx, courses, err)
	if err != nil {
		return nil, err
	}
	return s.enrichCoursesStatus(ctx, courses)
}

const (
	errCourseIDRequired      = "el id del curso es requerido"
	errTeacherIDMissing      = "falta el id del docente autenticado"
	errNotResponsibleTeacher = "no sos el docente responsable de este curso"
)

func (s *courseService) GetCourse(ctx context.Context, id string) (*models.Course, error) {
	if strings.TrimSpace(id) == "" {
		return nil, NewValidationError(errCourseIDRequired)
	}
	course, err := s.repo.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := s.enrichCourseStatus(ctx, course); err != nil {
		return nil, err
	}
	return course, nil
}

func (s *courseService) CreateCourse(ctx context.Context, input models.CourseInput) (*models.Course, error) {
	if err := validateCourseInput(input); err != nil {
		return nil, err
	}
	course, err := s.repo.Create(ctx, input)
	if err == nil {
		s.publish(ctx, events.CursoCreado, course.ID, func() error { return s.events.CursoCreado(ctx, course) })
	}
	return course, err
}

func (s *courseService) UpdateCourse(ctx context.Context, id string, input models.CourseInput) (*models.Course, error) {
	if strings.TrimSpace(id) == "" {
		return nil, NewValidationError(errCourseIDRequired)
	}
	if err := validateCourseInput(input); err != nil {
		return nil, err
	}
	course, err := s.repo.Update(ctx, id, input)
	if err == nil {
		s.syncKV()
		s.publish(ctx, events.CursoActualizado, course.ID, func() error { return s.events.CursoActualizado(ctx, course) })
	}
	return course, err
}

// courseManagementGetter is optionally implemented by CourseRepository
// implementations that can resolve unpublished entries directly from CMA.
type courseManagementGetter interface {
	GetFromManagement(ctx context.Context, id string) (*models.Course, error)
}

func (s *courseService) DeleteCourse(ctx context.Context, id string) error {
	if strings.TrimSpace(id) == "" {
		return NewValidationError(errCourseIDRequired)
	}
	if s.bajas == nil || s.inscripciones == nil {
		return errBajaNoConfigurada
	}
	exists, err := s.repo.ExistsInManagement(ctx, id)
	if err != nil {
		return err
	}
	if !exists {
		return repositories.ErrNotFound
	}
	inscripciones, err := s.inscripciones.ListByCourse(ctx, id)
	if err != nil {
		return err
	}
	// Persist the course title in the soft-delete record; fall back to CMA for unpublished drafts.
	titulo := ""
	if c, err := s.repo.Get(ctx, id); err == nil && c != nil {
		titulo = c.Title
	} else if mg, ok := s.repo.(courseManagementGetter); ok {
		if draft, draftErr := mg.GetFromManagement(ctx, id); draftErr == nil && draft != nil {
			titulo = draft.Title
		}
	}
	err = s.bajas.DarDeBaja(ctx, models.CursoBaja{
		CursoID:           id,
		Titulo:            titulo,
		FechaBaja:         time.Now().UTC(),
		UsuarioID:         events.ActorFrom(ctx),
		InscriptosActivos: ContarInscripcionesActivas(inscripciones),
	})
	if errors.Is(err, repositories.ErrCursoYaDadoDeBaja) {
		return NewValidationError("El curso ya fue dado de baja")
	}
	if err != nil {
		return err
	}
	s.syncKV()
	s.publish(ctx, events.CursoEliminado, id, func() error { return s.events.CursoEliminado(ctx, id) })
	return nil
}

// ContarInscripcionesActivas cuenta las inscripciones en estado
// "activa": es el aviso de HU-16 antes de dar de baja un curso.
func ContarInscripcionesActivas(inscripciones []models.Enrollment) int {
	n := 0
	for _, e := range inscripciones {
		if e.Estado == models.EnrollmentEstadoActiva {
			n++
		}
	}
	return n
}

func (s *courseService) PublishCourse(ctx context.Context, id string) error {
	if strings.TrimSpace(id) == "" {
		return NewValidationError(errCourseIDRequired)
	}
	if s.bajas != nil {
		baja, err := s.bajas.EstaDadoDeBaja(ctx, id)
		if err != nil {
			return err
		}
		if baja {
			return NewValidationError("El curso fue dado de baja y no se puede publicar")
		}
	}
	err := s.repo.Publish(ctx, id)
	if err == nil {
		s.syncKV()
		// Publicar es la moderación editorial del curso: lo aprueba para
		// el catálogo (HU-23). No existe todavía un "rechazo" explícito.
		s.publish(ctx, events.ContenidoDocenteModerado, id, func() error {
			if !s.events.Enabled() {
				return nil
			}
			docenteID := ""
			if course, getErr := s.repo.Get(ctx, id); getErr == nil && course != nil {
				docenteID = course.ResponsibleTeacher
			}
			return s.events.ContenidoDocenteModerado(ctx, id, events.ModeracionAprobado, docenteID)
		})
	}
	return err
}

func (s *courseService) UnpublishCourse(ctx context.Context, id string) error {
	if strings.TrimSpace(id) == "" {
		return NewValidationError(errCourseIDRequired)
	}
	err := s.repo.Unpublish(ctx, id)
	if err == nil {
		s.syncKV()
	}
	return err
}

func (s *courseService) ListCoursesByTeacher(ctx context.Context, teacherID string) ([]models.Course, error) {
	if strings.TrimSpace(teacherID) == "" {
		return nil, NewValidationError(errTeacherIDMissing)
	}
	courses, err := s.repo.ListByResponsibleTeacher(ctx, teacherID)
	if err != nil {
		return nil, err
	}
	return s.enrichCoursesStatus(ctx, courses)
}

func (s *courseService) ListDraftCoursesByTeacher(ctx context.Context, teacherID string) ([]models.Course, error) {
	if strings.TrimSpace(teacherID) == "" {
		return nil, NewValidationError(errTeacherIDMissing)
	}
	return s.repo.ListDraftsByResponsibleTeacher(ctx, teacherID)
}

func (s *courseService) ListAllDraftCourses(ctx context.Context) ([]models.Course, error) {
	courses, err := s.repo.ListAllDrafts(ctx)
	return s.sinBajas(ctx, courses, err)
}

// VerifyOwnership usa la CDA: un curso en borrador o inexistente da 404 (para el
// docente "no existe" todavía). El 403 es para un curso publicado de otro docente.
func (s *courseService) VerifyOwnership(ctx context.Context, cursoID, teacherID string) error {
	if strings.TrimSpace(cursoID) == "" {
		return NewValidationError(errCourseIDRequired)
	}
	course, err := s.repo.Get(ctx, cursoID)
	if err != nil {
		return err
	}
	if course.ResponsibleTeacher != teacherID {
		return NewForbiddenError(errNotResponsibleTeacher)
	}
	return nil
}

func (s *courseService) VerifyExists(ctx context.Context, cursoID string) error {
	if strings.TrimSpace(cursoID) == "" {
		return NewValidationError(errCourseIDRequired)
	}
	exists, err := s.repo.ExistsInManagement(ctx, cursoID)
	if err != nil {
		return err
	}
	if !exists {
		return repositories.ErrNotFound
	}
	return nil
}

func (s *courseService) CreateCourseAsTeacher(ctx context.Context, teacherID string, input models.CourseInput) (*models.Course, error) {
	if strings.TrimSpace(teacherID) == "" {
		return nil, NewValidationError(errTeacherIDMissing)
	}
	// El docente solo puede crear cursos a su propio nombre: se ignora
	// cualquier valor que haya mandado el cliente en este campo.
	input.ResponsibleTeacher = teacherID
	if err := validateCourseInput(input); err != nil {
		return nil, err
	}
	// repo.Create deja la entry en borrador (no auto-publica): el curso
	// no aparece en el catálogo hasta que un role_admin lo publique.
	course, err := s.repo.Create(ctx, input)
	if err == nil {
		s.publish(ctx, events.CursoCreado, course.ID, func() error { return s.events.CursoCreado(ctx, course) })
		s.publish(ctx, events.ContenidoDocenteSubido, course.ID, func() error { return s.events.ContenidoDocenteSubido(ctx, course) })
	}
	return course, err
}

func (s *courseService) UpdateCourseAsTeacher(ctx context.Context, id, teacherID string, input models.CourseInput) (*models.Course, error) {
	if _, err := s.verifyTeacherOwnsCourse(ctx, id, teacherID); err != nil {
		return nil, err
	}
	input.ResponsibleTeacher = teacherID
	if err := validateCourseInput(input); err != nil {
		return nil, err
	}
	course, err := s.repo.Update(ctx, id, input)
	if err == nil {
		s.syncKV()
		s.publish(ctx, events.CursoActualizado, course.ID, func() error { return s.events.CursoActualizado(ctx, course) })
	}
	return course, err
}

func (s *courseService) DeleteCourseAsTeacher(ctx context.Context, id, teacherID string) error {
	publicado, err := s.verifyTeacherOwnsCourse(ctx, id, teacherID)
	if err != nil {
		return err
	}
	if publicado {
		return NewForbiddenError("el curso ya está publicado: para darlo de baja pedíselo al administrador")
	}
	return s.DeleteCourse(ctx, id)
}

// verifyTeacherOwnsCourse confirma que el curso (publicado o en
// borrador) sea del docente. Devuelve si está publicado.
func (s *courseService) verifyTeacherOwnsCourse(ctx context.Context, id, teacherID string) (bool, error) {
	if strings.TrimSpace(id) == "" {
		return false, NewValidationError(errCourseIDRequired)
	}
	if strings.TrimSpace(teacherID) == "" {
		return false, NewValidationError(errTeacherIDMissing)
	}
	course, err := s.repo.Get(ctx, id)
	if err == nil {
		if course.ResponsibleTeacher != teacherID {
			return true, NewForbiddenError(errNotResponsibleTeacher)
		}
		return true, nil
	}
	if !errors.Is(err, repositories.ErrNotFound) {
		return false, err
	}
	drafts, err := s.repo.ListDraftsByResponsibleTeacher(ctx, teacherID)
	if err != nil {
		return false, err
	}
	for _, d := range drafts {
		if d.ID == id {
			return false, nil
		}
	}
	return false, NewForbiddenError(errNotResponsibleTeacher)
}

var errFinalizacionNoConfigurada = errors.New("la finalización de cursos no está configurada")

func (s *courseService) SetCourseStatus(ctx context.Context, id, estado string) (*models.Course, error) {
	if strings.TrimSpace(id) == "" {
		return nil, NewValidationError(errCourseIDRequired)
	}
	return s.applyCourseStatus(ctx, id, estado)
}

func (s *courseService) SetCourseStatusAsTeacher(ctx context.Context, id, teacherID, estado string) (*models.Course, error) {
	if err := s.VerifyOwnership(ctx, id, teacherID); err != nil {
		return nil, err
	}
	return s.applyCourseStatus(ctx, id, estado)
}

func (s *courseService) applyCourseStatus(ctx context.Context, id, estado string) (*models.Course, error) {
	normalized := strings.TrimSpace(estado)
	if normalized != models.CourseEstadoEnCurso && normalized != models.CourseEstadoFinalizado {
		return nil, NewValidationError("el campo 'estado' debe ser 'en_curso' o 'finalizado'")
	}
	if s.finalizados == nil || s.inscripciones == nil {
		return nil, errFinalizacionNoConfigurada
	}
	course, err := s.validateStatusTargetCourse(ctx, id)
	if err != nil {
		return nil, err
	}
	if normalized == models.CourseEstadoFinalizado {
		if err := s.finalizeCourse(ctx, course); err != nil {
			return nil, err
		}
	} else {
		if err := s.reopenCourse(ctx, course); err != nil {
			return nil, err
		}
	}
	s.syncKV()
	return course, nil
}

func (s *courseService) validateStatusTargetCourse(ctx context.Context, id string) (*models.Course, error) {
	course, err := s.repo.Get(ctx, id)
	if err != nil {
		if repositories.IsNotFound(err) {
			if exists, existsErr := s.repo.ExistsInManagement(ctx, id); existsErr == nil && exists {
				return nil, NewValidationError("No se puede cambiar el estado de un curso despublicado. Publicalo primero.")
			}
		}
		return nil, err
	}
	if s.bajas != nil {
		baja, err := s.bajas.EstaDadoDeBaja(ctx, id)
		if err != nil {
			return nil, err
		}
		if baja {
			return nil, NewValidationError("El curso fue dado de baja y no puede cambiar de estado")
		}
	}
	return course, nil
}

func (s *courseService) finalizeCourse(ctx context.Context, course *models.Course) error {
	now := time.Now().UTC()
	area := ""
	if course.TrainingArea != nil {
		area = course.TrainingArea.Name
	}
	err := s.finalizados.Finalizar(ctx, models.CursoFinalizado{
		CursoID:           course.ID,
		Titulo:            course.Title,
		Area:              area,
		Duracion:          course.Duration,
		Modalidad:         course.Mode,
		FechaFinalizacion: now,
		FinalizadoPor:     events.ActorFrom(ctx),
	})
	if errors.Is(err, repositories.ErrCursoYaFinalizado) {
		return NewValidationError("El curso ya está finalizado")
	}
	if err != nil {
		return err
	}

	completedIDs, err := s.completedParticipantIDs(ctx, course.ID)
	if err != nil {
		return err
	}
	if _, err := s.inscripciones.FinalizeParticipantsByCourse(ctx, course.ID, course.Title, completedIDs, now); err != nil {
		return err
	}
	if s.skills != nil && len(completedIDs) > 0 {
		if err := s.skills.GrantCourseSkillsToParticipants(ctx, course.ID, completedIDs, now); err != nil {
			slog.ErrorContext(ctx, "failed to grant course skills on finalization",
				slog.String("curso_id", course.ID),
				slog.String("error", err.Error()))
		}
	}
	course.Finalizado = true
	course.EstadoCurso = models.CourseEstadoFinalizado
	course.FechaFinalizacion = &now
	return nil
}

func (s *courseService) reopenCourse(ctx context.Context, course *models.Course) error {
	if err := s.finalizados.Reabrir(ctx, course.ID); err != nil {
		return err
	}
	if _, err := s.inscripciones.ReopenByCourse(ctx, course.ID); err != nil {
		return err
	}
	s.publish(ctx, events.CursoReabierto, course.ID, func() error { return s.events.CursoReabierto(ctx, course.ID) })
	course.Finalizado = false
	course.EstadoCurso = models.CourseEstadoEnCurso
	course.FechaFinalizacion = nil
	return nil
}

// completedParticipantIDs returns active enrolled participant IDs who submitted
// every activity of the course. Courses with zero activities return an empty list.
func (s *courseService) completedParticipantIDs(ctx context.Context, cursoID string) ([]string, error) {
	if s.activities == nil || s.submissions == nil {
		return nil, nil
	}
	activities, err := s.activities.ListByCourse(ctx, cursoID)
	if err != nil {
		return nil, err
	}
	if len(activities) == 0 {
		return nil, nil
	}
	enrollments, err := s.inscripciones.ListByCourse(ctx, cursoID)
	if err != nil {
		return nil, err
	}
	activeIDs := collectActiveParticipants(enrollments)
	if len(activeIDs) == 0 {
		return nil, nil
	}
	counts, err := s.countSubmittedActivities(ctx, activities, activeIDs)
	if err != nil {
		return nil, err
	}
	completed := make([]string, 0, len(activeIDs))
	for pid := range activeIDs {
		if counts[pid] == len(activities) {
			completed = append(completed, pid)
		}
	}
	return completed, nil
}

func collectActiveParticipants(enrollments []models.Enrollment) map[string]bool {
	active := make(map[string]bool)
	for _, e := range enrollments {
		if e.Estado == models.EnrollmentEstadoActiva {
			active[e.ParticipanteID] = true
		}
	}
	return active
}

func (s *courseService) countSubmittedActivities(
	ctx context.Context,
	activities []models.Activity,
	activeIDs map[string]bool,
) (map[string]int, error) {
	counts := make(map[string]int, len(activeIDs))
	for _, act := range activities {
		subs, err := s.submissions.ListByActivity(ctx, act.ID)
		if err != nil {
			return nil, err
		}
		seenInAct := make(map[string]bool, len(subs))
		for _, sub := range subs {
			if activeIDs[sub.ParticipanteID] && !seenInAct[sub.ParticipanteID] {
				seenInAct[sub.ParticipanteID] = true
				counts[sub.ParticipanteID]++
			}
		}
	}
	return counts, nil
}

func (s *courseService) enrichCoursesStatus(ctx context.Context, courses []models.Course) ([]models.Course, error) {
	if s.finalizados == nil || len(courses) == 0 {
		return courses, nil
	}
	all, err := s.finalizados.Todos(ctx)
	if err != nil {
		return nil, err
	}
	for i := range courses {
		applyFinalizadoStatus(&courses[i], all)
	}
	return courses, nil
}

func (s *courseService) enrichCourseStatus(ctx context.Context, course *models.Course) error {
	if s.finalizados == nil || course == nil {
		return nil
	}
	fin, err := s.finalizados.Obtener(ctx, course.ID)
	if err != nil {
		return err
	}
	if fin != nil {
		t := fin.FechaFinalizacion
		course.Finalizado = true
		course.EstadoCurso = models.CourseEstadoFinalizado
		course.FechaFinalizacion = &t
		return nil
	}
	course.Finalizado = false
	course.EstadoCurso = models.CourseEstadoEnCurso
	course.FechaFinalizacion = nil
	return nil
}

func applyFinalizadoStatus(course *models.Course, all map[string]models.CursoFinalizado) {
	if fin, ok := all[course.ID]; ok {
		t := fin.FechaFinalizacion
		course.Finalizado = true
		course.EstadoCurso = models.CourseEstadoFinalizado
		course.FechaFinalizacion = &t
		return
	}
	course.Finalizado = false
	course.EstadoCurso = models.CourseEstadoEnCurso
	course.FechaFinalizacion = nil
}

// validateCourseInput refleja los campos requeridos y los valores de "mode" del
// Content Type "course" en Contentful.
func validateCourseInput(input models.CourseInput) error {
	if strings.TrimSpace(input.Title) == "" {
		return NewValidationError("el campo 'title' es requerido")
	}
	if len(input.Description) == 0 || string(input.Description) == "null" {
		return NewValidationError("el campo 'description' es requerido")
	}
	if strings.TrimSpace(input.ResponsibleTeacher) == "" {
		return NewValidationError("el campo 'responsibleTeacher' es requerido")
	}
	if strings.TrimSpace(input.Duration) == "" {
		return NewValidationError("el campo 'duration' es requerido")
	}
	if strings.TrimSpace(input.TrainingAreaID) == "" {
		return NewValidationError("el campo 'trainingAreaId' es requerido")
	}
	// Los materiales son opcionales (HU-14); solo se valida que no vengan ids vacíos.
	for _, id := range input.MaterialIDs {
		if strings.TrimSpace(id) == "" {
			return NewValidationError("el campo 'materialIds' tiene un id vacío")
		}
	}
	mode := models.CourseMode(input.Mode)
	if input.Mode == "" || !mode.IsValid() {
		return NewValidationError("el campo 'mode' debe ser uno de: Presencial, Virtual, Mixta")
	}
	return nil
}
