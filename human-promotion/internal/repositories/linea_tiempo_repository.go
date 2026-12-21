package repositories

import (
	"context"
	"fmt"
	"time"

	"cloud.google.com/go/firestore"
	"google.golang.org/api/iterator"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"buenvivir/human-promotion/internal/crypto"
)

const lineaTiempoCollection = "linea_tiempo"

// Tipos de entrada de la línea de tiempo que llegan por eventos de
// Educación (HU-33, HU-34, HU-19bis).
const (
	LineaTiempoInscripcion           = "inscripcion"
	LineaTiempoActividadCompletada   = "actividad_completada"
	LineaTiempoCursoCompletado       = "curso_completado"
	LineaTiempoAsistenciaGeneral     = "asistencia_general"
	LineaTiempoObservacionAsistencia = "observacion_asistencia"
)

type EntradaLineaTiempo struct {
	ID             string    `firestore:"-"`
	ParticipanteID string    `firestore:"participante_id"`
	Tipo           string    `firestore:"tipo"`
	Descripcion    string    `firestore:"descripcion"`
	Fecha          string    `firestore:"fecha"`
	CursoID        string    `firestore:"curso_id,omitempty"`
	CursoTitulo    string    `firestore:"curso_titulo,omitempty"`
	Confidencial   bool      `firestore:"confidencial,omitempty"`
	ResponsableID  string    `firestore:"responsable_id,omitempty"`
	EventType      string    `firestore:"event_type"`
	CreadoEn       time.Time `firestore:"creado_en"`
}

type LineaTiempoRepository interface {
	Add(ctx context.Context, eventID string, e EntradaLineaTiempo) error
	Delete(ctx context.Context, docID string) error
	DeleteCursoCompletado(ctx context.Context, cursoID string) error
	ListByParticipante(ctx context.Context, participanteID string) ([]EntradaLineaTiempo, error)
}

type lineaTiempoRepository struct {
	client *firestore.Client
	cipher crypto.Cipher
}

func NewLineaTiempoRepository(client *firestore.Client, c ...crypto.Cipher) LineaTiempoRepository {
	var cip crypto.Cipher
	if len(c) > 0 {
		cip = c[0]
	}
	return &lineaTiempoRepository{client: client, cipher: cip}
}

func lineaTiempoDescAAD(eventID string) string {
	return "linea_tiempo:" + eventID + ":descripcion"
}

func (r *lineaTiempoRepository) Add(ctx context.Context, eventID string, e EntradaLineaTiempo) error {
	toStore := e
	if r.cipher != nil && toStore.Descripcion != "" {
		enc, err := r.cipher.Encrypt(toStore.Descripcion, lineaTiempoDescAAD(eventID))
		if err != nil {
			return fmt.Errorf("error cifrando la línea de tiempo: %w", err)
		}
		toStore.Descripcion = enc
	}
	if _, err := r.client.Collection(lineaTiempoCollection).Doc(eventID).Set(ctx, toStore); err != nil {
		return fmt.Errorf("error guardando la línea de tiempo: %w", err)
	}
	return nil
}

func (r *lineaTiempoRepository) Delete(ctx context.Context, docID string) error {
	_, err := r.client.Collection(lineaTiempoCollection).Doc(docID).Delete(ctx)
	if err != nil && status.Code(err) != codes.NotFound {
		return fmt.Errorf("error eliminando entrada de línea de tiempo: %w", err)
	}
	return nil
}

func (r *lineaTiempoRepository) DeleteCursoCompletado(ctx context.Context, cursoID string) error {
	docs, err := r.client.Collection(lineaTiempoCollection).
		Where("curso_id", "==", cursoID).
		Documents(ctx).GetAll()
	if err != nil {
		return fmt.Errorf("error buscando cursos completados en línea de tiempo: %w", err)
	}
	var refs []*firestore.DocumentRef
	for _, snap := range docs {
		var e EntradaLineaTiempo
		if err := snap.DataTo(&e); err != nil {
			continue
		}
		if e.Tipo == LineaTiempoCursoCompletado {
			refs = append(refs, snap.Ref)
		}
	}
	if len(refs) == 0 {
		return nil
	}
	batch := r.client.Batch() //nolint:staticcheck // bounded per-course cleanup
	for _, ref := range refs {
		batch.Delete(ref)
	}
	if _, err := batch.Commit(ctx); err != nil {
		return fmt.Errorf("error eliminando cursos completados de línea de tiempo: %w", err)
	}
	return nil
}

func (r *lineaTiempoRepository) ListByParticipante(ctx context.Context, participanteID string) ([]EntradaLineaTiempo, error) {
	iter := r.client.Collection(lineaTiempoCollection).Where("participante_id", "==", participanteID).Documents(ctx)
	defer iter.Stop()

	out := []EntradaLineaTiempo{}
	for {
		snap, err := iter.Next()
		if err == iterator.Done {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("error listando la línea de tiempo: %w", err)
		}
		var e EntradaLineaTiempo
		if err := snap.DataTo(&e); err != nil {
			return nil, fmt.Errorf("error leyendo la línea de tiempo: %w", err)
		}
		e.ID = snap.Ref.ID
		if r.cipher != nil && e.Descripcion != "" {
			dec, decErr := r.cipher.DecryptOrPlaintext(e.Descripcion, lineaTiempoDescAAD(e.ID))
			if decErr != nil {
				return nil, fmt.Errorf("error descifrando la línea de tiempo %s: %w", e.ID, decErr)
			}
			e.Descripcion = dec
		}
		out = append(out, e)
	}
	return out, nil
}
