package repositories

import (
	"context"
	"time"

	"cloud.google.com/go/firestore"
	"google.golang.org/api/iterator"

	"buenvivir/labor-integration/internal/crypto"
)

const AuditCollection = "auditoria_insercion_laboral"

type AuditEntry struct {
	ID        string    `firestore:"-" json:"id"`
	UsuarioID string    `firestore:"usuario_id" json:"usuario_id"`
	Rol       string    `firestore:"rol" json:"rol,omitempty"`
	Accion    string    `firestore:"accion" json:"accion"`
	Recurso   string    `firestore:"recurso" json:"recurso"`
	RecursoID string    `firestore:"recurso_id" json:"recurso_id"`
	Fecha     time.Time `firestore:"timestamp" json:"fecha"`
	IP        string    `firestore:"ip" json:"ip,omitempty"`
}

type AuditFilter struct {
	Desde, Hasta time.Time
	Accion       string
}

type AuditRepository interface {
	Record(ctx context.Context, e AuditEntry) error
	List(ctx context.Context, f AuditFilter) ([]AuditEntry, error)
}

type firestoreAuditRepository struct {
	client *firestore.Client
	cipher crypto.Cipher
}

func NewAuditRepository(client *firestore.Client, c ...crypto.Cipher) AuditRepository {
	var cip crypto.Cipher
	if len(c) > 0 {
		cip = c[0]
	}
	return &firestoreAuditRepository{client: client, cipher: cip}
}

func laborAuditIPAAD(accion, recurso string) string {
	return AuditCollection + ":" + accion + ":" + recurso + ":ip"
}

func (r *firestoreAuditRepository) Record(ctx context.Context, e AuditEntry) error {
	if e.Fecha.IsZero() {
		e.Fecha = time.Now().UTC()
	}
	if r.cipher != nil && e.IP != "" {
		enc, err := r.cipher.Encrypt(e.IP, laborAuditIPAAD(e.Accion, e.Recurso))
		if err != nil {
			return err
		}
		e.IP = enc
	}
	_, err := r.client.Collection(AuditCollection).NewDoc().Create(ctx, e)
	return err
}

func (r *firestoreAuditRepository) List(ctx context.Context, f AuditFilter) ([]AuditEntry, error) {
	q := r.client.Collection(AuditCollection).Query
	if !f.Desde.IsZero() {
		q = q.Where("timestamp", ">=", f.Desde)
	}
	if !f.Hasta.IsZero() {
		q = q.Where("timestamp", "<", f.Hasta)
	}
	q = q.OrderBy("timestamp", firestore.Desc).Limit(500)
	it := q.Documents(ctx)
	defer it.Stop()
	out := []AuditEntry{}
	for {
		doc, err := it.Next()
		if err == iterator.Done {
			break
		}
		if err != nil {
			return nil, err
		}
		e, include, err := r.decodeAuditEntry(doc, f.Accion)
		if err != nil {
			return nil, err
		}
		if include {
			out = append(out, e)
		}
	}
	return out, nil
}

func (r *firestoreAuditRepository) decodeAuditEntry(doc *firestore.DocumentSnapshot, accionFilter string) (AuditEntry, bool, error) {
	var e AuditEntry
	if err := doc.DataTo(&e); err != nil {
		return AuditEntry{}, false, err
	}
	if accionFilter != "" && e.Accion != accionFilter {
		return AuditEntry{}, false, nil
	}
	e.ID = doc.Ref.ID
	if r.cipher != nil && e.IP != "" {
		dec, err := r.cipher.DecryptOrPlaintext(e.IP, laborAuditIPAAD(e.Accion, e.Recurso))
		if err != nil {
			return AuditEntry{}, false, err
		}
		e.IP = dec
	}
	return e, true, nil
}
