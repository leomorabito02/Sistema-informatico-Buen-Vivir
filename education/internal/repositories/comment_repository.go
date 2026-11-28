package repositories

import (
	"context"
	"fmt"
	"sort"

	"cloud.google.com/go/firestore"
	"google.golang.org/api/iterator"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"buenvivir/education/internal/crypto"
	"buenvivir/education/internal/models"
)

const commentCollection = "comentarios"
const maxComentariosPorEntidad = 200

type CommentRepository interface {
	ListByEntidad(ctx context.Context, entidadTipo, entidadID string) ([]models.Comentario, error)
	Create(ctx context.Context, c *models.Comentario) error
	Delete(ctx context.Context, id string) error
}

type commentRepository struct {
	client *firestore.Client
	cipher crypto.Cipher
}

func NewCommentRepository(client *firestore.Client, c ...crypto.Cipher) CommentRepository {
	var cip crypto.Cipher
	if len(c) > 0 {
		cip = c[0]
	}
	return &commentRepository{client: client, cipher: cip}
}

func commentFieldAAD(docID, field string) string {
	return commentCollection + ":" + docID + ":" + field
}

func (r *commentRepository) ListByEntidad(ctx context.Context, entidadTipo, entidadID string) ([]models.Comentario, error) {
	iter := r.client.Collection(commentCollection).
		Where("entidad_tipo", "==", entidadTipo).
		Where("entidad_id", "==", entidadID).
		Limit(maxComentariosPorEntidad).
		Documents(ctx)
	defer iter.Stop()

	out := make([]models.Comentario, 0)
	for {
		doc, err := iter.Next()
		if err == iterator.Done {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("error listando comentarios: %w", err)
		}
		var c models.Comentario
		if err := doc.DataTo(&c); err != nil {
			return nil, fmt.Errorf("error leyendo comentario: %w", err)
		}
		c.ID = doc.Ref.ID
		if r.cipher != nil {
			if c.NombreAutor, err = r.cipher.DecryptOrPlaintext(c.NombreAutor, commentFieldAAD(c.ID, "nombre_autor")); err != nil {
				return nil, fmt.Errorf("error descifrando comentario %s: %w", c.ID, err)
			}
			if c.ApellidoAutor, err = r.cipher.DecryptOrPlaintext(c.ApellidoAutor, commentFieldAAD(c.ID, "apellido_autor")); err != nil {
				return nil, fmt.Errorf("error descifrando comentario %s: %w", c.ID, err)
			}
		}
		out = append(out, c)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Fecha.After(out[j].Fecha) })
	return out, nil
}

func (r *commentRepository) Create(ctx context.Context, c *models.Comentario) error {
	ref := r.client.Collection(commentCollection).NewDoc()
	toStore := *c
	if r.cipher != nil {
		var err error
		if toStore.NombreAutor, err = r.cipher.Encrypt(c.NombreAutor, commentFieldAAD(ref.ID, "nombre_autor")); err != nil {
			return fmt.Errorf("error cifrando comentario: %w", err)
		}
		if toStore.ApellidoAutor, err = r.cipher.Encrypt(c.ApellidoAutor, commentFieldAAD(ref.ID, "apellido_autor")); err != nil {
			return fmt.Errorf("error cifrando comentario: %w", err)
		}
	}
	if _, err := ref.Create(ctx, &toStore); err != nil {
		return fmt.Errorf("error guardando comentario: %w", err)
	}
	c.ID = ref.ID
	return nil
}

func (r *commentRepository) Delete(ctx context.Context, id string) error {
	ref := r.client.Collection(commentCollection).Doc(id)
	if _, err := ref.Get(ctx); err != nil {
		if status.Code(err) == codes.NotFound {
			return ErrNotFound
		}
		return fmt.Errorf("error buscando comentario: %w", err)
	}
	if _, err := ref.Delete(ctx); err != nil {
		return fmt.Errorf("error borrando comentario: %w", err)
	}
	return nil
}
