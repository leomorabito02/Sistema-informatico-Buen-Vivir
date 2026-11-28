package repositories

import (
	"context"
	"fmt"
	"time"

	"cloud.google.com/go/firestore"

	"buenvivir/education/internal/audit"
	"buenvivir/education/internal/crypto"
	"buenvivir/education/internal/models"
)

type AuditRepository interface {
	List(ctx context.Context, desde, hasta time.Time, limit int) ([]models.RegistroAuditoria, error)
}

type auditRepository struct {
	client *firestore.Client
	cipher crypto.Cipher
}

func NewAuditRepository(client *firestore.Client, c ...crypto.Cipher) AuditRepository {
	var cip crypto.Cipher
	if len(c) > 0 {
		cip = c[0]
	}
	return &auditRepository{client: client, cipher: cip}
}

func (r *auditRepository) List(ctx context.Context, desde, hasta time.Time, limit int) ([]models.RegistroAuditoria, error) {
	docs, err := r.client.Collection(audit.Collection).
		Where("timestamp", ">=", desde).
		Where("timestamp", "<", hasta).
		OrderBy("timestamp", firestore.Desc).
		Limit(limit).
		Documents(ctx).GetAll()
	if err != nil {
		return nil, fmt.Errorf("error leyendo la auditoría: %w", err)
	}
	out := make([]models.RegistroAuditoria, 0, len(docs))
	for _, d := range docs {
		var e audit.Entry
		if err := d.DataTo(&e); err != nil {
			return nil, fmt.Errorf("error leyendo el registro %s: %w", d.Ref.ID, err)
		}
		ip := e.IP
		if r.cipher != nil && ip != "" {
			dec, decErr := r.cipher.DecryptOrPlaintext(ip, audit.IPAAD(e.Accion, e.Recurso))
			if decErr != nil {
				return nil, fmt.Errorf("error descifrando IP de auditoría %s: %w", d.Ref.ID, decErr)
			}
			ip = dec
		}
		out = append(out, models.RegistroAuditoria{
			ID:        d.Ref.ID,
			UsuarioID: e.UsuarioID,
			Accion:    e.Accion,
			Recurso:   e.Recurso,
			RecursoID: e.RecursoID,
			Fecha:     e.Timestamp,
			IP:        ip,
		})
	}
	return out, nil
}
