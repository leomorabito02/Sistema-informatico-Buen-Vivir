package repositories

import (
	"context"
	"fmt"
	"time"

	"cloud.google.com/go/firestore"
	"google.golang.org/api/iterator"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"buenvivir/education/internal/audit"
	"buenvivir/education/internal/crypto"
	"buenvivir/education/internal/events/producers"
	"buenvivir/education/internal/models"
)

const generalAttendanceCollection = "asistencia_general"

type GeneralAttendanceRepository interface {
	ListByDate(ctx context.Context, fecha string) ([]models.GeneralAttendance, error)
	// ListByRange devuelve los registros con fecha entre desde y hasta
	// (YYYY-MM-DD, ambas incluidas).
	ListByRange(ctx context.Context, desde, hasta string) ([]models.GeneralAttendance, error)
	// ListByParticipant returns all daily center attendance records for a participant.
	ListByParticipant(ctx context.Context, participanteID string) ([]models.GeneralAttendance, error)
	// GetByID returns a single daily center attendance record (with decrypted observacion), or nil if not found.
	GetByID(ctx context.Context, id string) (*models.GeneralAttendance, error)
	RegisterBatch(ctx context.Context, fecha string, inputs []models.GeneralAttendanceInput) error
}

type generalAttendanceRepository struct {
	client *firestore.Client
	events *producers.Educacion
	cipher crypto.Cipher
}

func NewGeneralAttendanceRepository(client *firestore.Client, events ...*producers.Educacion) GeneralAttendanceRepository {
	return &generalAttendanceRepository{client: client, events: firstProducer(events)}
}

// SetGeneralAttendanceCipher attaches field encryption for observacion notes.
func SetGeneralAttendanceCipher(repo GeneralAttendanceRepository, c crypto.Cipher) {
	if r, ok := repo.(*generalAttendanceRepository); ok {
		r.cipher = c
	}
}

func generalAttendanceObsAAD(docID string) string {
	return generalAttendanceCollection + ":" + docID + ":observacion"
}

func (r *generalAttendanceRepository) ListByDate(ctx context.Context, fecha string) ([]models.GeneralAttendance, error) {
	return r.list(ctx, r.client.Collection(generalAttendanceCollection).Where("fecha", "==", fecha))
}

// ListByRange filtra por rango sobre un solo campo: no necesita índice
// compuesto. La fecha AAAA-MM-DD ordena bien como texto.
func (r *generalAttendanceRepository) ListByRange(ctx context.Context, desde, hasta string) ([]models.GeneralAttendance, error) {
	return r.list(ctx, r.client.Collection(generalAttendanceCollection).
		Where("fecha", ">=", desde).Where("fecha", "<=", hasta))
}

// ListByParticipant queries daily center attendance using a single equality filter
// so no composite Firestore index is required.
func (r *generalAttendanceRepository) ListByParticipant(ctx context.Context, participanteID string) ([]models.GeneralAttendance, error) {
	return r.list(ctx, r.client.Collection(generalAttendanceCollection).
		Where("participante_id", "==", participanteID))
}

func (r *generalAttendanceRepository) GetByID(ctx context.Context, id string) (*models.GeneralAttendance, error) {
	doc, err := r.client.Collection(generalAttendanceCollection).Doc(id).Get(ctx)
	if status.Code(err) == codes.NotFound || (err == nil && !doc.Exists()) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("error leyendo asistencia general %s: %w", id, err)
	}
	var a models.GeneralAttendance
	if err := doc.DataTo(&a); err != nil {
		return nil, fmt.Errorf("error decodificando asistencia general %s: %w", id, err)
	}
	a.ID = doc.Ref.ID
	if r.cipher != nil && a.Observacion != "" {
		dec, decErr := r.cipher.DecryptOrPlaintext(a.Observacion, generalAttendanceObsAAD(a.ID))
		if decErr != nil {
			return nil, fmt.Errorf("error descifrando observación de asistencia %s: %w", a.ID, decErr)
		}
		a.Observacion = dec
	}
	return &a, nil
}

func (r *generalAttendanceRepository) list(ctx context.Context, q firestore.Query) ([]models.GeneralAttendance, error) {
	iter := q.Documents(ctx)
	defer iter.Stop()

	out := make([]models.GeneralAttendance, 0)
	for {
		doc, err := iter.Next()
		if err == iterator.Done {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("error listando asistencia general: %w", err)
		}
		var a models.GeneralAttendance
		if err := doc.DataTo(&a); err != nil {
			return nil, fmt.Errorf("error leyendo asistencia general: %w", err)
		}
		a.ID = doc.Ref.ID
		if r.cipher != nil && a.Observacion != "" {
			dec, decErr := r.cipher.DecryptOrPlaintext(a.Observacion, generalAttendanceObsAAD(a.ID))
			if decErr != nil {
				return nil, fmt.Errorf("error descifrando observación de asistencia %s: %w", a.ID, decErr)
			}
			a.Observacion = dec
		}
		out = append(out, a)
	}
	return out, nil
}

func (r *generalAttendanceRepository) RegisterBatch(ctx context.Context, fecha string, inputs []models.GeneralAttendanceInput) error {
	if len(inputs) == 0 {
		return nil
	}

	refs, plainDocs, storedDocs, err := r.buildBatchDocs(fecha, inputs, time.Now().UTC())
	if err != nil {
		return err
	}

	err = r.client.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		previous, err := tx.GetAll(refs)
		if err != nil {
			return err
		}
		return r.writeAttendanceBatchTx(ctx, tx, refs, plainDocs, storedDocs, previous)
	})
	if err != nil {
		return fmt.Errorf("error registrando asistencia general: %w", err)
	}
	r.events.Notify()
	return nil
}

func (r *generalAttendanceRepository) buildBatchDocs(
	fecha string,
	inputs []models.GeneralAttendanceInput,
	now time.Time,
) ([]*firestore.DocumentRef, []models.GeneralAttendance, []models.GeneralAttendance, error) {
	refs := make([]*firestore.DocumentRef, len(inputs))
	plainDocs := make([]models.GeneralAttendance, len(inputs))
	storedDocs := make([]models.GeneralAttendance, len(inputs))
	for i, in := range inputs {
		docID := fecha + "_" + in.ParticipanteID
		refs[i] = r.client.Collection(generalAttendanceCollection).Doc(docID)
		plainDocs[i] = models.GeneralAttendance{
			ParticipanteID: in.ParticipanteID,
			Fecha:          fecha,
			Presente:       in.Presente,
			Observacion:    in.Observacion,
			UpdatedAt:      now,
		}
		storedDocs[i] = plainDocs[i]
		if r.cipher != nil && storedDocs[i].Observacion != "" {
			enc, err := r.cipher.Encrypt(storedDocs[i].Observacion, generalAttendanceObsAAD(docID))
			if err != nil {
				return nil, nil, nil, fmt.Errorf("error cifrando observación de asistencia: %w", err)
			}
			storedDocs[i].Observacion = enc
		}
	}
	return refs, plainDocs, storedDocs, nil
}

func (r *generalAttendanceRepository) writeAttendanceBatchTx(
	ctx context.Context,
	tx *firestore.Transaction,
	refs []*firestore.DocumentRef,
	plainDocs, storedDocs []models.GeneralAttendance,
	previous []*firestore.DocumentSnapshot,
) error {
	for i, ref := range refs {
		if err := tx.Set(ref, storedDocs[i]); err != nil {
			return err
		}
		nueva := !previous[i].Exists()
		if !nueva && !changed(previous[i], plainDocs[i], r.cipher, ref.ID) {
			continue
		}
		accion := audit.AccionActualizar
		if nueva {
			accion = audit.AccionRegistrar
		}
		if err := audit.RecordTx(ctx, r.client, tx, accion, audit.RecursoAsistenciaGeneral, ref.ID); err != nil {
			return err
		}
		if err := r.events.AsistenciaGeneral(ctx, tx, ref.ID, plainDocs[i], nueva); err != nil {
			return err
		}
	}
	return nil
}

func changed(prev *firestore.DocumentSnapshot, next models.GeneralAttendance, c crypto.Cipher, docID string) bool {
	var old models.GeneralAttendance
	if err := prev.DataTo(&old); err != nil {
		return true
	}
	if c != nil && old.Observacion != "" {
		dec, err := c.DecryptOrPlaintext(old.Observacion, generalAttendanceObsAAD(docID))
		if err != nil {
			return true
		}
		old.Observacion = dec
	}
	return old.Presente != next.Presente || old.Observacion != next.Observacion
}
