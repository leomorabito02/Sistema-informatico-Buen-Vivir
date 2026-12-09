package repositories

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"

	"cloud.google.com/go/storage"
	"google.golang.org/api/option"

	"buenvivir/human-promotion/internal/crypto"
)

// FotoStorage guarda las fotos de los avances en un bucket privado, siempre cifradas.
type FotoStorage interface {
	Upload(ctx context.Context, path string, data []byte) error
	Download(ctx context.Context, path string) ([]byte, error)
	Delete(ctx context.Context, path string) error
}

type gcsFotoStorage struct {
	client     *storage.Client
	bucketName string
	cipher     crypto.Cipher
}

// NewGCSFotoStorage crea el cliente de Cloud Storage. credentialsJSON en nil usa las
// credenciales por defecto.
func NewGCSFotoStorage(ctx context.Context, bucketName string, credentialsJSON []byte, cipher crypto.Cipher) (FotoStorage, error) {
	var opts []option.ClientOption
	if credentialsJSON != nil {
		opts = append(opts, option.WithCredentialsJSON(credentialsJSON)) //nolint:staticcheck // mismo criterio que NewFirestoreClient
	}
	client, err := storage.NewClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("no se pudo inicializar Cloud Storage: %w", err)
	}
	return &gcsFotoStorage{client: client, bucketName: bucketName, cipher: cipher}, nil
}

func (s *gcsFotoStorage) object(path string) *storage.ObjectHandle {
	return s.client.Bucket(s.bucketName).Object(path)
}

func (s *gcsFotoStorage) aad(path string) string { return s.bucketName + "/" + path }

func (s *gcsFotoStorage) Upload(ctx context.Context, path string, data []byte) error {
	enc, header, err := crypto.EncryptBytes(s.cipher, s.aad(path), "", data)
	if err != nil {
		return fmt.Errorf("error cifrando la foto: %w", err)
	}
	// Cancelar el contexto descarta una subida a medias.
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	w := s.object(path).If(storage.Conditions{DoesNotExist: true}).NewWriter(ctx)
	w.ContentType = "application/octet-stream"
	w.Metadata = header.ToMetadata()
	if _, err := io.Copy(w, bytes.NewReader(enc)); err != nil {
		return fmt.Errorf("error subiendo la foto: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("error subiendo la foto: %w", err)
	}
	return nil
}

func (s *gcsFotoStorage) Download(ctx context.Context, path string) ([]byte, error) {
	attrs, err := s.object(path).Attrs(ctx)
	if errors.Is(err, storage.ErrObjectNotExist) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("error leyendo la foto: %w", err)
	}
	header, ok := crypto.StreamHeaderFromMetadata(attrs.Metadata)
	if !ok {
		return nil, errors.New("la foto no está cifrada")
	}
	r, err := s.object(path).NewReader(ctx)
	if err != nil {
		return nil, fmt.Errorf("error leyendo la foto: %w", err)
	}
	defer func() { _ = r.Close() }()

	var out bytes.Buffer
	if err := crypto.DecryptStream(s.cipher, s.aad(path), header, r, &out); err != nil {
		return nil, fmt.Errorf("error descifrando la foto: %w", err)
	}
	return out.Bytes(), nil
}

func (s *gcsFotoStorage) Delete(ctx context.Context, path string) error {
	if err := s.object(path).Delete(ctx); err != nil && !errors.Is(err, storage.ErrObjectNotExist) {
		return fmt.Errorf("error borrando la foto: %w", err)
	}
	return nil
}
