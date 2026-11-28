package storage

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"os"
	"strings"

	"auth/internal/crypto"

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
	emulator   string
	cipher     crypto.Cipher
}

// WithCipher attaches client-side stream envelope encryption (S2) to an ObjectStorageService.
func WithCipher(svc ObjectStorageService, c crypto.Cipher) ObjectStorageService {
	if g, ok := svc.(*gcsStorageService); ok {
		g.cipher = c
	}
	return svc
}

// NewObjectStorageService initializes a GCP Cloud Storage client with local emulator fallback support.
func NewObjectStorageService(ctx context.Context, projectID, bucketName, emulatorHost, credsPath string) (ObjectStorageService, error) {
	opts, err := resolveStorageClientOptions(emulatorHost, credsPath)
	if err != nil {
		return nil, err
	}

	client, err := storage.NewClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("failed to create storage client: %w", err)
	}

	return &gcsStorageService{
		client:     client,
		bucketName: bucketName,
		emulator:   emulatorHost,
	}, nil
}

// ResolveGoogleClientOptions resolves Google Cloud client options giving priority to
// base64-encoded inline service account credentials (injected by Cloud Run CD) over
// legacy GOOGLE_APPLICATION_CREDENTIALS values, falling back to ADC when none are set.
func ResolveGoogleClientOptions(credsPath string) ([]option.ClientOption, error) {
	for _, envKey := range []string{"GOOGLE_APPLICATION_CREDENTIALS_BASE64", "FIREBASE_CREDENTIALS_BASE64"} {
		if b64 := strings.TrimSpace(os.Getenv(envKey)); b64 != "" {
			decoded, err := base64.StdEncoding.DecodeString(b64)
			if err != nil {
				return nil, fmt.Errorf("error decoding %s: %w", envKey, err)
			}
			if creds := strings.TrimSpace(string(decoded)); creds != "" {
				return clientOptionsFromCredentials(creds), nil
			}
		}
	}

	if inlineJSON := strings.TrimSpace(os.Getenv("FIREBASE_CREDENTIALS_JSON")); inlineJSON != "" {
		return clientOptionsFromCredentials(inlineJSON), nil
	}

	creds := strings.TrimSpace(credsPath)
	if creds == "" {
		creds = strings.TrimSpace(os.Getenv("GOOGLE_APPLICATION_CREDENTIALS"))
	}
	if creds == "" {
		return nil, nil
	}
	return clientOptionsFromCredentials(creds), nil
}

func clientOptionsFromCredentials(creds string) []option.ClientOption {
	if strings.HasPrefix(creds, "{") {
		return []option.ClientOption{option.WithCredentialsJSON([]byte(creds))} //nolint:staticcheck // inline service account credentials
	}
	return []option.ClientOption{option.WithCredentialsFile(creds)} //nolint:staticcheck // credential file path
}

// resolveStorageClientOptions builds Google Storage client options from emulator settings
// or shared Google Cloud credential resolution.
func resolveStorageClientOptions(emulatorHost, credsPath string) ([]option.ClientOption, error) {
	if emulatorHost != "" {
		return []option.ClientOption{
			option.WithEndpoint(emulatorHost),
			option.WithoutAuthentication(),
		}, nil
	}
	return ResolveGoogleClientOptions(credsPath)
}

// UploadFile uploads a reader stream to GCP Object Storage with optional S2 client-side envelope encryption.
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

	if s.emulator != "" {
		return fmt.Sprintf("%s/%s/%s", s.emulator, s.bucketName, objectName), nil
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
		// Allow legacy unencrypted objects only when plaintext fallback is enabled.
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
