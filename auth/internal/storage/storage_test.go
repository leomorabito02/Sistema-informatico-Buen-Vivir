package storage

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"auth/internal/crypto"
)

func TestResolveStorageClientOptions_Emulator(t *testing.T) {
	// Arrange
	emulatorHost := "http://localhost:4443"

	// Act
	opts, err := resolveStorageClientOptions(emulatorHost, "")

	// Assert
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if len(opts) != 2 {
		t.Fatalf("expected 2 emulator options, got %d", len(opts))
	}
}

func TestResolveStorageClientOptions_Base64EnvFallback(t *testing.T) {
	// Arrange
	rawJSON := `{"type":"service_account","project_id":"ceibuenvivir"}`
	encoded := base64.StdEncoding.EncodeToString([]byte(rawJSON))
	t.Setenv("GOOGLE_APPLICATION_CREDENTIALS_BASE64", "")
	t.Setenv("FIREBASE_CREDENTIALS_BASE64", encoded)

	// Act
	opts, err := resolveStorageClientOptions("", "")

	// Assert
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if len(opts) != 1 {
		t.Fatalf("expected 1 credentials option, got %d", len(opts))
	}
}

func TestResolveStorageClientOptions_InvalidBase64(t *testing.T) {
	// Arrange
	t.Setenv("GOOGLE_APPLICATION_CREDENTIALS_BASE64", "not-valid-base64!!!")
	t.Setenv("FIREBASE_CREDENTIALS_BASE64", "")

	// Act
	_, err := resolveStorageClientOptions("", "")

	// Assert
	if err == nil {
		t.Fatal("expected error for invalid base64 credentials")
	}
}

func TestResolveGoogleClientOptions_Base64OverridesLegacyPath(t *testing.T) {
	// Arrange
	rawJSON := `{"type":"service_account","project_id":"ceibuenvivir"}`
	encoded := base64.StdEncoding.EncodeToString([]byte(rawJSON))
	t.Setenv("GOOGLE_APPLICATION_CREDENTIALS_BASE64", encoded)
	t.Setenv("FIREBASE_CREDENTIALS_BASE64", "")
	t.Setenv("FIREBASE_CREDENTIALS_JSON", "")
	t.Setenv("GOOGLE_APPLICATION_CREDENTIALS", "./nonexistent-service-account.json")

	// Act
	opts, err := ResolveGoogleClientOptions("./nonexistent-service-account.json")

	// Assert
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if len(opts) != 1 {
		t.Fatalf("expected 1 credentials option, got %d", len(opts))
	}
}

func TestResolveGoogleClientOptions_EmptyFallsBackToADC(t *testing.T) {
	// Arrange
	t.Setenv("GOOGLE_APPLICATION_CREDENTIALS_BASE64", "")
	t.Setenv("FIREBASE_CREDENTIALS_BASE64", "")
	t.Setenv("FIREBASE_CREDENTIALS_JSON", "")
	t.Setenv("GOOGLE_APPLICATION_CREDENTIALS", "")

	// Act
	opts, err := ResolveGoogleClientOptions("")

	// Assert
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if opts != nil {
		t.Fatalf("expected nil options for ADC fallback, got %d", len(opts))
	}
}

func TestResolveFirestoreDatabase(t *testing.T) {
	for _, tc := range []struct {
		name string
		val  string
		want string
	}{
		{"unset or empty defaults to default db", "", ""},
		{"whitespace defaults to default db", "   ", ""},
		{"explicit default marker", "(default)", ""},
		{"literal null string", "null", ""},
		{"uppercase NULL string", "NULL", ""},
		{"custom database name", "buenvivir-prod", "buenvivir-prod"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("FIRESTORE_DATABASE", tc.val)
			if got := resolveFirestoreDatabase(); got != tc.want {
				t.Fatalf("resolveFirestoreDatabase() = %q, want %q", got, tc.want)
			}
		})
	}
}

type fakeGCSObject struct {
	data     []byte
	metadata map[string]string
}

func newFakeGCSServer(t *testing.T) (*httptest.Server, *sync.Map) {
	t.Helper()
	var objects sync.Map
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && strings.Contains(r.URL.Path, "/upload/storage/v1/b/"):
			handleFakeGCSUpload(w, r, &objects)
		case r.Method == http.MethodGet && (strings.Contains(r.URL.Path, "/o/") || strings.HasPrefix(r.URL.Path, "/test-bucket/")):
			handleFakeGCSDownload(w, r, &objects)
		case r.Method == http.MethodDelete && strings.Contains(r.URL.Path, "/o/"):
			name, _ := url.PathUnescape(strings.SplitN(r.URL.Path, "/o/", 2)[1])
			objects.Delete(name)
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, &objects
}

func handleFakeGCSUpload(w http.ResponseWriter, r *http.Request, objects *sync.Map) {
	mediaType, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || !strings.HasPrefix(mediaType, "multipart/") {
		http.Error(w, "bad multipart", http.StatusBadRequest)
		return
	}
	name, metadata, body, err := readFakeGCSMultipart(r, params["boundary"])
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	objects.Store(name, fakeGCSObject{data: body, metadata: metadata})
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"name": name, "bucket": "test-bucket", "metadata": metadata})
}

func readFakeGCSMultipart(r *http.Request, boundary string) (string, map[string]string, []byte, error) {
	mr := multipart.NewReader(r.Body, boundary)
	var metaPayload struct {
		Name     string            `json:"name"`
		Metadata map[string]string `json:"metadata"`
	}
	var body []byte
	for i := 0; ; i++ {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return "", nil, nil, err
		}
		b, _ := io.ReadAll(part)
		if i == 0 {
			_ = json.Unmarshal(b, &metaPayload)
		} else {
			body = b
		}
	}
	return metaPayload.Name, metaPayload.Metadata, body, nil
}

func handleFakeGCSDownload(w http.ResponseWriter, r *http.Request, objects *sync.Map) {
	rawName := strings.TrimPrefix(r.URL.Path, "/test-bucket/")
	if strings.Contains(r.URL.Path, "/o/") {
		rawName = strings.SplitN(r.URL.Path, "/o/", 2)[1]
	}
	name, _ := url.PathUnescape(rawName)
	val, ok := objects.Load(name)
	if !ok {
		http.NotFound(w, r)
		return
	}
	obj := val.(fakeGCSObject)
	if r.URL.Query().Get("alt") == "media" || strings.HasPrefix(r.URL.Path, "/test-bucket/") {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(obj.data)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"name": name, "bucket": "test-bucket", "metadata": obj.metadata})
}

func TestGCSStorageService_S2EncryptedUploadDownloadAndFallback(t *testing.T) {
	// Arrange
	srv, store := newFakeGCSServer(t)
	ctx := context.Background()
	krAllow, err := crypto.NewKeyRingFromSingleKey("k1", bytes.Repeat([]byte{0x55}, 32), true)
	if err != nil {
		t.Fatalf("NewKeyRingFromSingleKey: %v", err)
	}
	krStrict, _ := crypto.NewKeyRingFromSingleKey("k1", bytes.Repeat([]byte{0x55}, 32), false)

	baseSvc, err := NewObjectStorageService(ctx, "test-proj", "test-bucket", srv.URL, "")
	if err != nil {
		t.Fatalf("NewObjectStorageService: %v", err)
	}
	encSvc := WithCipher(baseSvc, krAllow)

	// Act 1: Upload encrypted PDF & verify ciphertext on wire
	plainPDF := []byte("%PDF-1.7 confidential DNI scan payload")
	url, err := encSvc.UploadFile(ctx, "documents/p1/abc.pdf", bytes.NewReader(plainPDF), "application/pdf")
	if err != nil {
		t.Fatalf("UploadFile encrypted: %v", err)
	}
	if !strings.Contains(url, "documents/p1/abc.pdf") {
		t.Fatalf("unexpected url: %q", url)
	}
	rawStored, ok := store.Load("documents/p1/abc.pdf")
	if !ok {
		t.Fatal("object not stored in fake GCS")
	}
	storedObj := rawStored.(fakeGCSObject)
	if bytes.Contains(storedObj.data, []byte("confidential")) {
		t.Fatal("stored GCS bytes must not contain plaintext")
	}
	if storedObj.metadata[crypto.MetaEncVersion] != crypto.StreamFormatVersion {
		t.Fatalf("missing S2 metadata: %+v", storedObj.metadata)
	}

	// Act 2: Download transparently decrypts
	rc, err := encSvc.DownloadFile(ctx, "documents/p1/abc.pdf")
	if err != nil {
		t.Fatalf("DownloadFile encrypted: %v", err)
	}
	got, _ := io.ReadAll(rc)
	_ = rc.Close()
	if !bytes.Equal(got, plainPDF) {
		t.Fatalf("decrypted mismatch: got %q", string(got))
	}

	// Act 3: Legacy plaintext object allowed with fallback=true, rejected with fallback=false
	store.Store("documents/p1/legacy.pdf", fakeGCSObject{data: []byte("legacy-plain-pdf"), metadata: nil})
	rcLegacy, err := encSvc.DownloadFile(ctx, "documents/p1/legacy.pdf")
	if err != nil {
		t.Fatalf("DownloadFile legacy fallback: %v", err)
	}
	gotLegacy, _ := io.ReadAll(rcLegacy)
	_ = rcLegacy.Close()
	if string(gotLegacy) != "legacy-plain-pdf" {
		t.Fatalf("legacy mismatch: %q", string(gotLegacy))
	}

	strictSvc := WithCipher(baseSvc, krStrict)
	if _, err := strictSvc.DownloadFile(ctx, "documents/p1/legacy.pdf"); !errors.Is(err, crypto.ErrPlaintextForbidden) {
		t.Fatalf("expected ErrPlaintextForbidden on legacy object in strict mode, got %v", err)
	}

	// Act 4: Plaintext service upload/download/delete
	plainSvc, _ := NewObjectStorageService(ctx, "test-proj", "test-bucket", srv.URL, "")
	if _, err := plainSvc.UploadFile(ctx, "documents/p1/plain.txt", strings.NewReader("hello"), "text/plain"); err != nil {
		t.Fatalf("UploadFile plain: %v", err)
	}
	rcPlain, err := plainSvc.DownloadFile(ctx, "documents/p1/plain.txt")
	if err != nil {
		t.Fatalf("DownloadFile plain: %v", err)
	}
	_ = rcPlain.Close()
	if err := plainSvc.DeleteFile(ctx, "documents/p1/plain.txt"); err != nil {
		t.Fatalf("DeleteFile: %v", err)
	}
}
