package services

import (
	"context"
	"sort"
	"strings"
	"time"

	"buenvivir/education/internal/models"
	"buenvivir/education/internal/repositories"
)

// CVAchievementsService aggregates finalized courses and acquired skills for CV views.
type CVAchievementsService interface {
	GetPublicCVByUserID(ctx context.Context, userID string) (models.PublicCVAchievements, error)
	ListCompletedCoursesByParticipant(ctx context.Context, participantID string) ([]models.CompletedCourseItem, error)
}

type participantIDResolver interface {
	ResolveParticipantIDByUserID(ctx context.Context, userID string) (string, error)
}

type cvAchievementsService struct {
	authClient     participantIDResolver
	skillService   SkillService
	enrollmentRepo repositories.EnrollmentRepository
	courseRepo     repositories.CourseRepository
	finalizados    repositories.CursoFinalizadoRepository
}

func NewCVAchievementsService(
	authClient participantIDResolver,
	skillService SkillService,
	enrollmentRepo repositories.EnrollmentRepository,
	courseRepo repositories.CourseRepository,
	finalizados repositories.CursoFinalizadoRepository,
) CVAchievementsService {
	return &cvAchievementsService{
		authClient:     authClient,
		skillService:   skillService,
		enrollmentRepo: enrollmentRepo,
		courseRepo:     courseRepo,
		finalizados:    finalizados,
	}
}

func (s *cvAchievementsService) GetPublicCVByUserID(ctx context.Context, userID string) (models.PublicCVAchievements, error) {
	empty := models.PublicCVAchievements{
		Habilidades:       []string{},
		CursosFinalizados: []models.CompletedCourseItem{},
	}
	uid := strings.TrimSpace(userID)
	if uid == "" || s.authClient == nil {
		return empty, nil
	}
	participantID, err := s.authClient.ResolveParticipantIDByUserID(ctx, uid)
	if err != nil {
		return empty, err
	}
	if strings.TrimSpace(participantID) == "" {
		return empty, nil
	}

	skills, err := s.collectSkillNames(ctx, participantID)
	if err != nil {
		return empty, err
	}
	courses, err := s.ListCompletedCoursesByParticipant(ctx, participantID)
	if err != nil {
		return empty, err
	}
	return models.PublicCVAchievements{
		Habilidades:       skills,
		CursosFinalizados: courses,
	}, nil
}

func (s *cvAchievementsService) collectSkillNames(ctx context.Context, participantID string) ([]string, error) {
	if s.skillService == nil {
		return []string{}, nil
	}
	views, err := s.skillService.ListParticipantSkills(ctx, participantID)
	if err != nil {
		return nil, err
	}
	seen := make(map[string]bool, len(views))
	names := make([]string, 0, len(views))
	for _, v := range views {
		name := strings.TrimSpace(v.Nombre)
		key := models.SkillKey(name)
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		names = append(names, name)
	}
	sort.SliceStable(names, func(i, j int) bool {
		return strings.ToLower(names[i]) < strings.ToLower(names[j])
	})
	return names, nil
}

func (s *cvAchievementsService) ListCompletedCoursesByParticipant(ctx context.Context, participantID string) ([]models.CompletedCourseItem, error) {
	pid := strings.TrimSpace(participantID)
	if pid == "" || s.enrollmentRepo == nil {
		return []models.CompletedCourseItem{}, nil
	}
	enrollments, err := s.enrollmentRepo.ListByParticipant(ctx, pid)
	if err != nil {
		return nil, err
	}
	snapshots, err := s.loadFinalizedSnapshots(ctx)
	if err != nil {
		return nil, err
	}

	items := make([]models.CompletedCourseItem, 0)
	seen := make(map[string]bool)
	for _, e := range enrollments {
		if e.Estado != models.EnrollmentEstadoFinalizada || seen[e.CursoID] {
			continue
		}
		seen[e.CursoID] = true
		items = append(items, s.buildCompletedCourseItem(ctx, e, snapshots))
	}
	sort.SliceStable(items, func(i, j int) bool {
		return completedSortTime(items[i]).After(completedSortTime(items[j]))
	})
	return items, nil
}

func (s *cvAchievementsService) loadFinalizedSnapshots(ctx context.Context) (map[string]models.CursoFinalizado, error) {
	if s.finalizados == nil {
		return map[string]models.CursoFinalizado{}, nil
	}
	return s.finalizados.Todos(ctx)
}

func (s *cvAchievementsService) buildCompletedCourseItem(
	ctx context.Context,
	e models.Enrollment,
	snapshots map[string]models.CursoFinalizado,
) models.CompletedCourseItem {
	item := models.CompletedCourseItem{CursoID: e.CursoID}
	if !e.FechaInscripcion.IsZero() {
		start := e.FechaInscripcion
		item.FechaInscripcion = &start
	}
	if e.FechaFinalizacion != nil {
		end := *e.FechaFinalizacion
		item.FechaFinalizacion = &end
	}
	if snap, ok := snapshots[e.CursoID]; ok {
		item.Titulo = snap.Titulo
		item.Area = snap.Area
		item.Duracion = snap.Duracion
		if item.FechaFinalizacion == nil && !snap.FechaFinalizacion.IsZero() {
			end := snap.FechaFinalizacion
			item.FechaFinalizacion = &end
		}
		return item
	}
	if s.courseRepo != nil {
		if course, err := s.courseRepo.Get(ctx, e.CursoID); err == nil && course != nil {
			item.Titulo = course.Title
			item.Duracion = course.Duration
			if course.TrainingArea != nil {
				item.Area = course.TrainingArea.Name
			}
		}
	}
	if item.Titulo == "" {
		item.Titulo = "Curso " + e.CursoID
	}
	return item
}

func completedSortTime(item models.CompletedCourseItem) time.Time {
	if item.FechaFinalizacion != nil {
		return *item.FechaFinalizacion
	}
	if item.FechaInscripcion != nil {
		return *item.FechaInscripcion
	}
	return time.Time{}
}
