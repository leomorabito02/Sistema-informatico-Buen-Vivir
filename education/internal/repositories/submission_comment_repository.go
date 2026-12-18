package repositories

import (
	"context"
	"fmt"

	"cloud.google.com/go/firestore"

	"buenvivir/education/internal/crypto"
	"buenvivir/education/internal/events"
	"buenvivir/education/internal/events/producers"
	"buenvivir/education/internal/models"
)

const submissionCommentsSubcollection = "comentarios"

// SubmissionCommentRepository guarda los comentarios de una entrega en
// entregas/{entregaId}/comentarios.
type SubmissionCommentRepository interface {
	// Create guarda el comentario y, en la misma transacción, el evento
	// que le avisa al participante.
	Create(ctx context.Context, sub *models.Submission, activity *models.Activity, c models.SubmissionComment) (*models.SubmissionComment, error)
	// ListBySubmission devuelve los comentarios de la entrega, del más
	// viejo al más nuevo.
	ListBySubmission(ctx context.Context, entregaID string) ([]models.SubmissionComment, error)
}

type submissionCommentRepository struct {
	client *firestore.Client
	events *producers.Educacion
	cipher crypto.Cipher
}

// NewSubmissionCommentRepository recibe el cifrado del texto y el productor
// de eventos; los dos pueden ser nil.
func NewSubmissionCommentRepository(client *firestore.Client, cipher crypto.Cipher, events *producers.Educacion) SubmissionCommentRepository {
	return &submissionCommentRepository{client: client, events: events, cipher: cipher}
}

func submissionCommentAAD(entregaID, comentarioID string) string {
	return submissionsCollection + ":" + entregaID + ":" + submissionCommentsSubcollection + ":" + comentarioID + ":texto"
}

func (r *submissionCommentRepository) comments(entregaID string) *firestore.CollectionRef {
	return r.client.Collection(submissionsCollection).Doc(entregaID).Collection(submissionCommentsSubcollection)
}

func (r *submissionCommentRepository) Create(ctx context.Context, sub *models.Submission, activity *models.Activity, c models.SubmissionComment) (*models.SubmissionComment, error) {
	ref := r.comments(sub.ID).NewDoc()
	c.ID = ref.ID
	c.EntregaID = sub.ID

	stored := c
	if r.cipher != nil {
		enc, err := r.cipher.Encrypt(c.Texto, submissionCommentAAD(sub.ID, c.ID))
		if err != nil {
			return nil, fmt.Errorf("error cifrando el comentario: %w", err)
		}
		stored.Texto = enc
	}

	err := r.client.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		if err := tx.Create(ref, stored); err != nil {
			return err
		}
		return r.events.EntregaComentada(ctx, tx, events.EntregaComentadaPayload{
			ComentarioID:    c.ID,
			EntregaID:       sub.ID,
			ActividadID:     activity.ID,
			CursoID:         activity.CursoID,
			ParticipanteID:  sub.ParticipanteID,
			ActividadTitulo: activity.Titulo,
		})
	})
	if err != nil {
		return nil, fmt.Errorf("error guardando el comentario: %w", err)
	}
	r.events.Notify()
	return &c, nil
}

func (r *submissionCommentRepository) ListBySubmission(ctx context.Context, entregaID string) ([]models.SubmissionComment, error) {
	docs, err := r.comments(entregaID).OrderBy("fecha", firestore.Asc).Documents(ctx).GetAll()
	if err != nil {
		return nil, fmt.Errorf("error listando los comentarios: %w", err)
	}
	out := make([]models.SubmissionComment, 0, len(docs))
	for _, d := range docs {
		var c models.SubmissionComment
		if err := d.DataTo(&c); err != nil {
			return nil, fmt.Errorf("error leyendo el comentario: %w", err)
		}
		c.ID = d.Ref.ID
		if r.cipher != nil {
			if c.Texto, err = r.cipher.DecryptOrPlaintext(c.Texto, submissionCommentAAD(entregaID, c.ID)); err != nil {
				return nil, fmt.Errorf("error descifrando el comentario %s: %w", c.ID, err)
			}
		}
		out = append(out, c)
	}
	return out, nil
}
