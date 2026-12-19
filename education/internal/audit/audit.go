// Package audit escribe el registro de auditoría de Educación (HU-16 y HU-19bis).
// Cada registro se guarda en la misma transacción que el cambio y es de solo lectura.
package audit

import (
	"context"
	"fmt"
	"net"
	"sync"
	"time"

	"cloud.google.com/go/firestore"

	"buenvivir/education/internal/crypto"
	"buenvivir/education/internal/events"
)

// Collection isolates education audit records from human-promotion's legacy collection.
const Collection = "auditoria_educacion"

// LegacyCollection identifies the historical shared audit collection migrated during backfill.
const LegacyCollection = "auditoria"

const (
	AccionBaja       = "baja"
	AccionRegistrar  = "registrar"
	AccionActualizar = "actualizar"
	AccionFinalizar  = "finalizar"
	AccionReabrir    = "reabrir"
)

const (
	RecursoCurso             = "curso"
	RecursoAsistenciaGeneral = "asistencia_general"
)

type Entry struct {
	UsuarioID     string    `firestore:"usuario_id"`
	Accion        string    `firestore:"accion"`
	Recurso       string    `firestore:"recurso"`
	RecursoID     string    `firestore:"recurso_id"`
	Timestamp     time.Time `firestore:"timestamp"`
	IP            string    `firestore:"ip"`
	CorrelationID string    `firestore:"correlation_id"`
}

var (
	cipherMu      sync.RWMutex
	defaultCipher crypto.Cipher
)

// SetCipher configures the cipher used to encrypt client IP addresses on new audit records.
func SetCipher(c crypto.Cipher) {
	cipherMu.Lock()
	defaultCipher = c
	cipherMu.Unlock()
}

func currentCipher() crypto.Cipher {
	cipherMu.RLock()
	c := defaultCipher
	cipherMu.RUnlock()
	return c
}

// IPAAD returns the authenticated data string binding an audit IP to its action and resource.
func IPAAD(accion, recurso string) string {
	return "auditoria:" + accion + ":" + recurso + ":ip"
}

type ipKey struct{}

func WithClientIP(ctx context.Context, remoteAddr string) context.Context {
	ip := remoteAddr
	if host, _, err := net.SplitHostPort(remoteAddr); err == nil {
		ip = host
	}
	return context.WithValue(ctx, ipKey{}, ip)
}

func ClientIP(ctx context.Context) string {
	v, _ := ctx.Value(ipKey{}).(string)
	return v
}

func NewEntry(ctx context.Context, accion, recurso, recursoID string) Entry {
	ip := ClientIP(ctx)
	if c := currentCipher(); c != nil && ip != "" {
		if enc, err := c.Encrypt(ip, IPAAD(accion, recurso)); err == nil {
			ip = enc
		}
	}
	return Entry{
		UsuarioID:     events.ActorFrom(ctx),
		Accion:        accion,
		Recurso:       recurso,
		RecursoID:     recursoID,
		Timestamp:     time.Now().UTC(),
		IP:            ip,
		CorrelationID: events.CorrelationIDFrom(ctx),
	}
}

func RecordTx(ctx context.Context, client *firestore.Client, tx *firestore.Transaction, accion, recurso, recursoID string) error {
	if err := tx.Create(client.Collection(Collection).NewDoc(), NewEntry(ctx, accion, recurso, recursoID)); err != nil {
		return fmt.Errorf("error registrando auditoría: %w", err)
	}
	return nil
}
