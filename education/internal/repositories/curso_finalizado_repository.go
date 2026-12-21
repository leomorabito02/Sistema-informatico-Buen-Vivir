package repositories

import (
	"context"
	"errors"
	"fmt"

	"cloud.google.com/go/firestore"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"buenvivir/education/internal/audit"
	"buenvivir/education/internal/models"
)

const cursosFinalizadosCollection = "cursos_finalizados"

// ErrCursoYaFinalizado indicates that the course is already finalized.
var ErrCursoYaFinalizado = errors.New("el curso ya está finalizado")

// CursoFinalizadoRepository stores manual course finalization snapshots in Firestore.
type CursoFinalizadoRepository interface {
	Finalizar(ctx context.Context, fin models.CursoFinalizado) error
	Reabrir(ctx context.Context, cursoID string) error
	EstaFinalizado(ctx context.Context, cursoID string) (bool, error)
	Obtener(ctx context.Context, cursoID string) (*models.CursoFinalizado, error)
	Todos(ctx context.Context) (map[string]models.CursoFinalizado, error)
}

type cursoFinalizadoRepository struct {
	client *firestore.Client
}

func NewCursoFinalizadoRepository(client *firestore.Client) CursoFinalizadoRepository {
	return &cursoFinalizadoRepository{client: client}
}

func (r *cursoFinalizadoRepository) Finalizar(ctx context.Context, fin models.CursoFinalizado) error {
	ref := r.client.Collection(cursosFinalizadosCollection).Doc(fin.CursoID)
	err := r.client.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		if err := tx.Create(ref, fin); err != nil {
			return err
		}
		return audit.RecordTx(ctx, r.client, tx, audit.AccionFinalizar, audit.RecursoCurso, fin.CursoID)
	})
	if status.Code(err) == codes.AlreadyExists {
		return ErrCursoYaFinalizado
	}
	if err != nil {
		return fmt.Errorf("error finalizando el curso: %w", err)
	}
	return nil
}

func (r *cursoFinalizadoRepository) Reabrir(ctx context.Context, cursoID string) error {
	ref := r.client.Collection(cursosFinalizadosCollection).Doc(cursoID)
	err := r.client.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		doc, err := tx.Get(ref)
		if status.Code(err) == codes.NotFound || (err == nil && !doc.Exists()) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := tx.Delete(ref); err != nil {
			return err
		}
		return audit.RecordTx(ctx, r.client, tx, audit.AccionReabrir, audit.RecursoCurso, cursoID)
	})
	if err != nil {
		return fmt.Errorf("error reabriendo el curso: %w", err)
	}
	return nil
}

func (r *cursoFinalizadoRepository) EstaFinalizado(ctx context.Context, cursoID string) (bool, error) {
	fin, err := r.Obtener(ctx, cursoID)
	if err != nil {
		return false, err
	}
	return fin != nil, nil
}

func (r *cursoFinalizadoRepository) Obtener(ctx context.Context, cursoID string) (*models.CursoFinalizado, error) {
	doc, err := r.client.Collection(cursosFinalizadosCollection).Doc(cursoID).Get(ctx)
	if status.Code(err) == codes.NotFound || (err == nil && !doc.Exists()) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("error leyendo finalización del curso: %w", err)
	}
	var fin models.CursoFinalizado
	if err := doc.DataTo(&fin); err != nil {
		return nil, fmt.Errorf("error decodificando finalización del curso: %w", err)
	}
	if fin.CursoID == "" {
		fin.CursoID = doc.Ref.ID
	}
	return &fin, nil
}

func (r *cursoFinalizadoRepository) Todos(ctx context.Context) (map[string]models.CursoFinalizado, error) {
	docs, err := r.client.Collection(cursosFinalizadosCollection).Documents(ctx).GetAll()
	if err != nil {
		return nil, fmt.Errorf("error leyendo cursos finalizados: %w", err)
	}
	out := make(map[string]models.CursoFinalizado, len(docs))
	for _, doc := range docs {
		var fin models.CursoFinalizado
		if err := doc.DataTo(&fin); err != nil {
			return nil, fmt.Errorf("error decodificando curso finalizado: %w", err)
		}
		if fin.CursoID == "" {
			fin.CursoID = doc.Ref.ID
		}
		out[fin.CursoID] = fin
	}
	return out, nil
}
