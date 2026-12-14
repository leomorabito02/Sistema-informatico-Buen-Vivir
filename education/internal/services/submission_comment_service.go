package services

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"buenvivir/education/internal/models"
	"buenvivir/education/internal/repositories"
)

const maxSubmissionCommentRunes = 2000

// SubmissionCommentService maneja los comentarios del docente y del equipo
// sobre una entrega. Quién puede leer o comentar lo decide el controller.
type SubmissionCommentService interface {
	Create(ctx context.Context, sub *models.Submission, autorID, autorRol, texto string) (*models.SubmissionComment, error)
	List(ctx context.Context, entregaID string) ([]models.SubmissionComment, error)
}

type submissionCommentService struct {
	repo         repositories.SubmissionCommentRepository
	activityRepo repositories.ActivityRepository
	now          func() time.Time
}

func NewSubmissionCommentService(repo repositories.SubmissionCommentRepository, activityRepo repositories.ActivityRepository) SubmissionCommentService {
	return &submissionCommentService{repo: repo, activityRepo: activityRepo, now: func() time.Time { return time.Now().UTC() }}
}

func (s *submissionCommentService) Create(ctx context.Context, sub *models.Submission, autorID, autorRol, texto string) (*models.SubmissionComment, error) {
	texto = strings.TrimSpace(texto)
	if texto == "" {
		return nil, NewValidationError("escribí el comentario")
	}
	if utf8.RuneCountInString(texto) > maxSubmissionCommentRunes {
		return nil, NewValidationError("el comentario no puede superar los 2000 caracteres")
	}
	activity, err := s.activityRepo.Get(ctx, sub.ActividadID)
	if err != nil {
		return nil, err
	}
	return s.repo.Create(ctx, sub, activity, models.SubmissionComment{
		AutorID:  autorID,
		AutorRol: autorRol,
		Texto:    texto,
		Fecha:    s.now(),
	})
}

func (s *submissionCommentService) List(ctx context.Context, entregaID string) ([]models.SubmissionComment, error) {
	return s.repo.ListBySubmission(ctx, entregaID)
}
