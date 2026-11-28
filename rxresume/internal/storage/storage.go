package storage

import (
	"bytes"
	"context"
	"fmt"
	"io"

	"buenvivir/rxresume/internal/crypto"

	"cloud.google.com/go/storage"
	"google.golang.org/api/option"
)

type ObjectStorageService interface {
	UploadFile(ctx context.Context, objectName string, content io.Reader, contentType string) (string, error)
	DownloadFile(ctx context.Context, objectName string) (io.ReadCloser, error)
	DeleteFile(ctx context.Context, objectName string) error
}

type gcsStorageService struct {
	client     *storage.Client
	bucketName string
	cipher     crypto.Cipher
}

// WithCipher attaches client-side S2 stream envelope encryption to a GCS storage service.
func WithCipher(svc ObjectStorageService, c crypto.Cipher) ObjectStorageService {
	if g, ok := svc.(*gcsStorageService); ok {
		g.cipher = c
	}
	return svc
}

// NewObjectStorageService initializes a real GCP Cloud Storage client.
func NewObjectStorageService(ctx context.Context, projectID, bucketName, credsPath string) (ObjectStorageService, error) {
	var opts []option.ClientOption

	if credsPath != "" {
		if credsPath[0] == '{' {
			opts = append(opts, option.WithCredentialsJSON([]byte(credsPath))) //nolint:staticcheck // inline service account JSON
		} else {
			opts = append(opts, option.WithCredentialsFile(credsPath)) //nolint:staticcheck // credential file path
		}
	}

	client, err := storage.NewClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("failed to create storage client: %w", err)
	}

	return &gcsStorageService{
		client:     client,
		bucketName: bucketName,
	}, nil
}

// UploadFile uploads a reader stream to GCP Object Storage with optional S2 client-side encryption.
func (s *gcsStorageService) UploadFile(ctx context.Context, objectName string, content io.Reader, contentType string) (string, error) {
	bucket := s.client.Bucket(s.bucketName)
	obj := bucket.Object(objectName)

	wc := obj.NewWriter(ctx)
	if s.cipher != nil {
		var encBuf bytes.Buffer
		hdr, err := crypto.EncryptStream(s.cipher, s.bucketName+"/"+objectName, contentType, content, &encBuf)
		if err != nil {
			_ = wc.Close()
			return "", fmt.Errorf("failed to encrypt object stream: %w", err)
		}
		wc.ContentType = "application/octet-stream"
		wc.Metadata = hdr.ToMetadata()
		if _, err := io.Copy(wc, &encBuf); err != nil {
			_ = wc.Close()
			return "", fmt.Errorf("failed to write encrypted object bytes: %w", err)
		}
	} else {
		wc.ContentType = contentType
		if _, err := io.Copy(wc, content); err != nil {
			_ = wc.Close()
			return "", fmt.Errorf("failed to write object bytes: %w", err)
		}
	}

	if err := wc.Close(); err != nil {
		return "", fmt.Errorf("failed to close object writer: %w", err)
	}

	return fmt.Sprintf("https://storage.googleapis.com/%s/%s", s.bucketName, objectName), nil
}

// DeleteFile removes an object from GCP Object Storage.
func (s *gcsStorageService) DeleteFile(ctx context.Context, objectName string) error {
	bucket := s.client.Bucket(s.bucketName)
	return bucket.Object(objectName).Delete(ctx)
}

// DownloadFile gets a reader stream from GCP Object Storage, transparently decrypting S2 envelopes.
func (s *gcsStorageService) DownloadFile(ctx context.Context, objectName string) (io.ReadCloser, error) {
	obj := s.client.Bucket(s.bucketName).Object(objectName)
	if s.cipher == nil {
		return obj.NewReader(ctx)
	}
	attrs, err := obj.Attrs(ctx)
	if err != nil {
		return nil, err
	}
	rc, err := obj.NewReader(ctx)
	if err != nil {
		return nil, err
	}

	hdr, encrypted := crypto.StreamHeaderFromMetadata(attrs.Metadata)
	if !encrypted {
		if _, fbErr := s.cipher.DecryptOrPlaintext("probe", "probe"); fbErr != nil {
			_ = rc.Close()
			return nil, crypto.ErrPlaintextForbidden
		}
		return rc, nil
	}

	pr, pw := io.Pipe()
	go func() {
		defer func() { _ = rc.Close() }()
		if decErr := crypto.DecryptStream(s.cipher, s.bucketName+"/"+objectName, hdr, rc, pw); decErr != nil {
			_ = pw.CloseWithError(decErr)
			return
		}
		_ = pw.Close()
	}()
	return pr, nil
}
