package repositories

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"

	"cloud.google.com/go/storage"
	"google.golang.org/api/iterator"
	"google.golang.org/api/option"

	"buenvivir/education/internal/crypto"
)

var ErrFileStorageNotConfigured = errors.New("ENTREGAS_BUCKET no está configurado")

type FileStorage interface {
	Upload(ctx context.Context, path, contentType string, data []byte) error
	Open(ctx context.Context, path string) (io.ReadCloser, error)
	DeletePrefix(ctx context.Context, prefix string) error
}

type gcsFileStorage struct {
	bucket     *storage.BucketHandle
	bucketName string
	cipher     crypto.Cipher
}

// WithFileStorageCipher attaches client-side S2 stream envelope encryption to GCS file storage.
func WithFileStorageCipher(fs FileStorage, c crypto.Cipher) FileStorage {
	if g, ok := fs.(*gcsFileStorage); ok {
		g.cipher = c
	}
	return fs
}

func NewGCSFileStorage(ctx context.Context, bucketName string, credentialsJSON []byte) (FileStorage, *storage.Client, error) {
	if bucketName == "" {
		return nil, nil, nil
	}
	var opts []option.ClientOption
	if credentialsJSON != nil {
		opts = append(opts, option.WithCredentialsJSON(credentialsJSON)) //nolint:staticcheck // mismo criterio que NewFirestoreClient
	}
	client, err := storage.NewClient(ctx, opts...)
	if err != nil {
		return nil, nil, fmt.Errorf("no se pudo inicializar Cloud Storage: %w", err)
	}
	return &gcsFileStorage{bucket: client.Bucket(bucketName), bucketName: bucketName}, client, nil
}

func (s *gcsFileStorage) Upload(ctx context.Context, path, contentType string, data []byte) error {
	w := s.bucket.Object(path).If(storage.Conditions{DoesNotExist: true}).NewWriter(ctx)
	if s.cipher != nil {
		enc, hdr, err := crypto.EncryptBytes(s.cipher, s.bucketName+"/"+path, contentType, data)
		if err != nil {
			_ = w.Close()
			return fmt.Errorf("error cifrando archivo: %w", err)
		}
		w.ContentType = "application/octet-stream"
		w.Metadata = hdr.ToMetadata()
		if _, err := io.Copy(w, bytes.NewReader(enc)); err != nil {
			_ = w.Close()
			return fmt.Errorf("error subiendo archivo: %w", err)
		}
	} else {
		w.ContentType = contentType
		if _, err := w.Write(data); err != nil {
			_ = w.Close()
			return fmt.Errorf("error subiendo archivo: %w", err)
		}
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("error subiendo archivo: %w", err)
	}
	return nil
}

func (s *gcsFileStorage) Open(ctx context.Context, path string) (io.ReadCloser, error) {
	obj := s.bucket.Object(path)
	if s.cipher == nil {
		return openPlainReader(ctx, obj)
	}

	attrs, err := obj.Attrs(ctx)
	if err != nil {
		if errors.Is(err, storage.ErrObjectNotExist) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("error leyendo metadatos del archivo: %w", err)
	}
	r, err := openPlainReader(ctx, obj)
	if err != nil {
		return nil, err
	}

	hdr, encrypted := crypto.StreamHeaderFromMetadata(attrs.Metadata)
	if !encrypted {
		if _, fbErr := s.cipher.DecryptOrPlaintext("probe", "probe"); fbErr != nil {
			_ = r.Close()
			return nil, crypto.ErrPlaintextForbidden
		}
		return r, nil
	}

	pr, pw := io.Pipe()
	go func() {
		defer func() { _ = r.Close() }()
		if decErr := crypto.DecryptStream(s.cipher, s.bucketName+"/"+path, hdr, r, pw); decErr != nil {
			_ = pw.CloseWithError(decErr)
			return
		}
		_ = pw.Close()
	}()
	return pr, nil
}

func openPlainReader(ctx context.Context, obj *storage.ObjectHandle) (io.ReadCloser, error) {
	r, err := obj.NewReader(ctx)
	if err != nil {
		if errors.Is(err, storage.ErrObjectNotExist) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("error leyendo archivo: %w", err)
	}
	return r, nil
}

func (s *gcsFileStorage) DeletePrefix(ctx context.Context, prefix string) error {
	it := s.bucket.Objects(ctx, &storage.Query{Prefix: prefix})
	for {
		attrs, err := it.Next()
		if err == iterator.Done {
			return nil
		}
		if err != nil {
			return fmt.Errorf("error listando archivos: %w", err)
		}
		if err := s.bucket.Object(attrs.Name).Delete(ctx); err != nil && !errors.Is(err, storage.ErrObjectNotExist) {
			return fmt.Errorf("error borrando archivo: %w", err)
		}
	}
}
