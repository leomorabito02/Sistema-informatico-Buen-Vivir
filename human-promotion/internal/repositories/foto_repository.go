package repositories

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"cloud.google.com/go/firestore"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"buenvivir/human-promotion/internal/audit"
	"buenvivir/human-promotion/internal/models"
)

// ErrLimiteFotos indica que el avance ya tiene el máximo de fotos.
var ErrLimiteFotos = errors.New("el avance ya tiene el máximo de fotos")

// FotoRepository mantiene la lista de fotos de cada avance y audita los cambios (HU-35).
type FotoRepository interface {
	Add(ctx context.Context, hitoID, fotoID string) error
	Remove(ctx context.Context, hitoID, fotoID string) error
}

type fotoRepository struct {
	client *firestore.Client
}

func NewFotoRepository(client *firestore.Client) FotoRepository {
	return &fotoRepository{client: client}
}

func (r *fotoRepository) Add(ctx context.Context, hitoID, fotoID string) error {
	return r.modificar(ctx, hitoID, fotoID, audit.AccionCrear, func(fotos []string) ([]string, error) {
		if len(fotos) >= models.MaxFotosHito {
			return nil, ErrLimiteFotos
		}
		return append(fotos, fotoID), nil
	})
}

func (r *fotoRepository) Remove(ctx context.Context, hitoID, fotoID string) error {
	return r.modificar(ctx, hitoID, fotoID, audit.AccionBaja, func(fotos []string) ([]string, error) {
		i := slices.Index(fotos, fotoID)
		if i < 0 {
			return nil, ErrNotFound
		}
		return slices.Delete(fotos, i, i+1), nil
	})
}

// modificar lee y reescribe la lista en una transacción, para que dos subidas
// simultáneas no superen el máximo.
func (r *fotoRepository) modificar(ctx context.Context, hitoID, fotoID, accion string, cambio func([]string) ([]string, error)) error {
	ref := r.client.Collection(hitosCollection).Doc(hitoID)
	err := r.client.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		snap, err := tx.Get(ref)
		if status.Code(err) == codes.NotFound {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		var doc models.HitoDocument
		if err := snap.DataTo(&doc); err != nil {
			return err
		}
		fotos, err := cambio(doc.Fotos)
		if err != nil {
			return err
		}
		if err := tx.Update(ref, []firestore.Update{{Path: "fotos", Value: fotos}}); err != nil {
			return err
		}
		return audit.RecordTx(ctx, r.client, tx, accion, audit.RecursoFotoHito, hitoID+"/"+fotoID)
	})
	if err != nil {
		return fmt.Errorf("error actualizando las fotos del avance: %w", err)
	}
	return nil
}
