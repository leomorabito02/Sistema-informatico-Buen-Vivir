package crypto

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"sort"
	"strings"
	"time"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
)

const (
	// KeySize is the required AES-256 key length in bytes.
	KeySize = 32
	// PrefixV1 identifies legacy unauthenticated-AAD AES-256-GCM ciphertexts.
	PrefixV1 = "v1:"
	// PrefixV2 identifies versioned AES-256-GCM+AAD ciphertexts with key ID.
	PrefixV2 = "v2:"
)

var (
	// ErrInvalidCiphertext indicates malformed or tampered ciphertext.
	ErrInvalidCiphertext = errors.New("invalid ciphertext")
	// ErrKeyNotFound indicates a ciphertext references an unknown key ID.
	ErrKeyNotFound = errors.New("encryption key id not found")
	// ErrInvalidKeyConfig indicates malformed key configuration.
	ErrInvalidKeyConfig = errors.New("invalid encryption key configuration")
	// ErrPlaintextForbidden indicates unencrypted data was read while plaintext fallback is disabled.
	ErrPlaintextForbidden = errors.New("plaintext value rejected when fallback is disabled")
)

var secretNamePattern = regexp.MustCompile(`^projects/[A-Za-z0-9._-]+/secrets/[A-Za-z0-9._-]+/versions/[A-Za-z0-9._-]+$`)

// Cipher defines authenticated encryption, blind indexing, and DEK wrapping operations.
type Cipher interface {
	Encrypt(plaintext, aad string) (string, error)
	Decrypt(stored, aad string) (string, error)
	DecryptOrPlaintext(stored, aad string) (string, error)
	BlindIndex(value, purpose string) string
	ActiveKeyID() string
	IsEncrypted(value string) bool
	NeedsReencrypt(value string) bool
	WrapDEK(dek []byte, aad string) (kid string, wrapped string, err error)
	UnwrapDEK(kid, wrapped, aad string) ([]byte, error)
}

// KeyRingConfig holds multi-version symmetric key material for rotation.
type KeyRingConfig struct {
	Active        string            `json:"active"`
	BlindIndexKey string            `json:"blind_index_key,omitempty"`
	Keys          map[string]string `json:"keys"`
}

type keyEntry struct {
	aead       cipher.AEAD
	legacyAEAD cipher.AEAD
	blindKey   []byte
}

// KeyRing implements Cipher using AES-256-GCM with HKDF-SHA256 key separation.
type KeyRing struct {
	activeKeyID            string
	blindIndexKeyID        string
	entries                map[string]*keyEntry
	orderedIDs             []string
	allowPlaintextFallback bool
}

// NewKeyRing builds a KeyRing from multi-version base64-encoded 32-byte master keys.
func NewKeyRing(cfg KeyRingConfig, allowPlaintextFallback bool) (*KeyRing, error) {
	if len(cfg.Keys) == 0 {
		return nil, fmt.Errorf("%w: keys map cannot be empty", ErrInvalidKeyConfig)
	}
	if strings.TrimSpace(cfg.Active) == "" {
		return nil, fmt.Errorf("%w: active key id is required", ErrInvalidKeyConfig)
	}
	if _, ok := cfg.Keys[cfg.Active]; !ok {
		return nil, fmt.Errorf("%w: active key id %q not present in keys", ErrInvalidKeyConfig, cfg.Active)
	}

	entries := make(map[string]*keyEntry, len(cfg.Keys))
	ids := make([]string, 0, len(cfg.Keys))
	for kid, encoded := range cfg.Keys {
		if strings.TrimSpace(kid) == "" || strings.Contains(kid, ":") {
			return nil, fmt.Errorf("%w: invalid key id %q", ErrInvalidKeyConfig, kid)
		}
		masterKey, err := decodeKey(encoded)
		if err != nil {
			return nil, fmt.Errorf("%w: key %q: %v", ErrInvalidKeyConfig, kid, err)
		}
		entry, err := deriveEntry(kid, masterKey)
		clear(masterKey)
		if err != nil {
			return nil, fmt.Errorf("%w: key %q: %v", ErrInvalidKeyConfig, kid, err)
		}
		entries[kid] = entry
		ids = append(ids, kid)
	}
	sort.Strings(ids)

	blindKeyID := strings.TrimSpace(cfg.BlindIndexKey)
	if blindKeyID == "" {
		if _, hasK1 := entries["k1"]; hasK1 {
			blindKeyID = "k1"
		} else {
			blindKeyID = ids[0]
		}
	}
	if _, ok := entries[blindKeyID]; !ok {
		return nil, fmt.Errorf("%w: blind_index_key %q not present in keys", ErrInvalidKeyConfig, blindKeyID)
	}

	return &KeyRing{
		activeKeyID:            cfg.Active,
		blindIndexKeyID:        blindKeyID,
		entries:                entries,
		orderedIDs:             ids,
		allowPlaintextFallback: allowPlaintextFallback,
	}, nil
}

// NewKeyRingFromSingleKey builds a single-key KeyRing from raw 32-byte key material.
func NewKeyRingFromSingleKey(kid string, key []byte, allowPlaintextFallback bool) (*KeyRing, error) {
	if len(key) != KeySize {
		return nil, fmt.Errorf("%w: key must be %d bytes, got %d", ErrInvalidKeyConfig, KeySize, len(key))
	}
	if strings.TrimSpace(kid) == "" {
		kid = "k1"
	}
	return NewKeyRing(KeyRingConfig{
		Active:        kid,
		BlindIndexKey: kid,
		Keys: map[string]string{
			kid: base64.StdEncoding.EncodeToString(key),
		},
	}, allowPlaintextFallback)
}

// ParseKeyRingPayload parses either a KeyRingConfig JSON document or a legacy single base64 key.
func ParseKeyRingPayload(payload string, allowPlaintextFallback bool) (*KeyRing, error) {
	trimmed := strings.TrimSpace(payload)
	if trimmed == "" {
		return nil, fmt.Errorf("%w: empty key payload", ErrInvalidKeyConfig)
	}
	if strings.HasPrefix(trimmed, "{") {
		var cfg KeyRingConfig
		if err := json.Unmarshal([]byte(trimmed), &cfg); err != nil {
			return nil, fmt.Errorf("%w: invalid JSON keyring: %v", ErrInvalidKeyConfig, err)
		}
		return NewKeyRing(cfg, allowPlaintextFallback)
	}
	raw, err := decodeKey(trimmed)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidKeyConfig, err)
	}
	defer clear(raw)
	return NewKeyRingFromSingleKey("k1", raw, allowPlaintextFallback)
}

func decodeKey(encoded string) ([]byte, error) {
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(encoded))
	if err != nil {
		return nil, fmt.Errorf("invalid base64 key: %w", err)
	}
	if len(raw) != KeySize {
		clear(raw)
		return nil, fmt.Errorf("key must be %d bytes, got %d", KeySize, len(raw))
	}
	return raw, nil
}

func deriveEntry(kid string, masterKey []byte) (*keyEntry, error) {
	aeadKey, err := hkdf.Key(sha256.New, masterKey, nil, "buenvivir:aead:"+kid, KeySize)
	if err != nil {
		return nil, fmt.Errorf("hkdf aead derivation failed: %w", err)
	}
	defer clear(aeadKey)

	blindKey, err := hkdf.Key(sha256.New, masterKey, nil, "buenvivir:blind-index", KeySize)
	if err != nil {
		return nil, fmt.Errorf("hkdf blind-index derivation failed: %w", err)
	}

	aeadBlock, err := aes.NewCipher(aeadKey)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(aeadBlock)
	if err != nil {
		return nil, err
	}

	legacyBlock, err := aes.NewCipher(masterKey)
	if err != nil {
		return nil, err
	}
	legacyAEAD, err := cipher.NewGCM(legacyBlock)
	if err != nil {
		return nil, err
	}

	return &keyEntry{
		aead:       aead,
		legacyAEAD: legacyAEAD,
		blindKey:   blindKey,
	}, nil
}

// ActiveKeyID returns the key identifier currently used for new encryptions.
func (r *KeyRing) ActiveKeyID() string {
	return r.activeKeyID
}

// IsEncrypted reports whether value carries a recognized ciphertext version prefix.
func (r *KeyRing) IsEncrypted(value string) bool {
	return strings.HasPrefix(value, PrefixV2) || strings.HasPrefix(value, PrefixV1)
}

// NeedsReencrypt reports whether a non-empty value should be encrypted or rotated to the active key.
func (r *KeyRing) NeedsReencrypt(value string) bool {
	if value == "" {
		return false
	}
	return !strings.HasPrefix(value, PrefixV2+r.activeKeyID+":")
}

// Encrypt seals plaintext using AES-256-GCM bound to aad. Empty plaintext returns empty string.
func (r *KeyRing) Encrypt(plaintext, aad string) (string, error) {
	if plaintext == "" {
		return "", nil
	}
	entry := r.entries[r.activeKeyID]
	sealed, err := sealBytes(entry.aead, []byte(plaintext), []byte(aad))
	if err != nil {
		return "", err
	}
	return PrefixV2 + r.activeKeyID + ":" + base64.StdEncoding.EncodeToString(sealed), nil
}

// Decrypt opens v2 (with AAD) or legacy v1 (without AAD) ciphertexts. Empty input returns empty string.
func (r *KeyRing) Decrypt(stored, aad string) (string, error) {
	if stored == "" {
		return "", nil
	}
	if rest, ok := strings.CutPrefix(stored, PrefixV2); ok {
		kid, encoded, found := strings.Cut(rest, ":")
		if !found || kid == "" || encoded == "" {
			return "", ErrInvalidCiphertext
		}
		entry, exists := r.entries[kid]
		if !exists {
			return "", fmt.Errorf("%w: %s", ErrKeyNotFound, kid)
		}
		plain, err := openBase64(entry.aead, encoded, []byte(aad))
		if err != nil {
			return "", err
		}
		return string(plain), nil
	}
	if encoded, ok := strings.CutPrefix(stored, PrefixV1); ok {
		for _, kid := range r.orderedIDs {
			entry := r.entries[kid]
			if plain, err := openBase64(entry.legacyAEAD, encoded, nil); err == nil {
				return string(plain), nil
			}
		}
		return "", ErrInvalidCiphertext
	}
	return "", ErrInvalidCiphertext
}

// DecryptOrPlaintext decrypts encrypted payloads strictly and optionally passes through legacy plaintext.
func (r *KeyRing) DecryptOrPlaintext(stored, aad string) (string, error) {
	if stored == "" {
		return "", nil
	}
	if r.IsEncrypted(stored) {
		return r.Decrypt(stored, aad)
	}
	if r.allowPlaintextFallback {
		return stored, nil
	}
	return "", ErrPlaintextForbidden
}

// BlindIndex computes a deterministic keyed HMAC-SHA256 hex digest scoped by purpose.
func (r *KeyRing) BlindIndex(value, purpose string) string {
	if value == "" {
		return ""
	}
	entry := r.entries[r.blindIndexKeyID]
	mac := hmac.New(sha256.New, entry.blindKey)
	_, _ = mac.Write([]byte(purpose))
	_, _ = mac.Write([]byte{0})
	_, _ = mac.Write([]byte(value))
	return hex.EncodeToString(mac.Sum(nil))
}

// WrapDEK encrypts a raw data encryption key using the active KEK bound to aad.
func (r *KeyRing) WrapDEK(dek []byte, aad string) (string, string, error) {
	if len(dek) != KeySize {
		return "", "", fmt.Errorf("dek must be %d bytes, got %d", KeySize, len(dek))
	}
	entry := r.entries[r.activeKeyID]
	sealed, err := sealBytes(entry.aead, dek, []byte(aad))
	if err != nil {
		return "", "", err
	}
	return r.activeKeyID, base64.StdEncoding.EncodeToString(sealed), nil
}

// UnwrapDEK decrypts a wrapped DEK using the referenced key ID and aad.
func (r *KeyRing) UnwrapDEK(kid, wrapped, aad string) ([]byte, error) {
	entry, exists := r.entries[kid]
	if !exists {
		return nil, fmt.Errorf("%w: %s", ErrKeyNotFound, kid)
	}
	dek, err := openBase64(entry.aead, wrapped, []byte(aad))
	if err != nil {
		return nil, err
	}
	if len(dek) != KeySize {
		clear(dek)
		return nil, ErrInvalidCiphertext
	}
	return dek, nil
}

func sealBytes(aead cipher.AEAD, plaintext, aad []byte) ([]byte, error) {
	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, fmt.Errorf("failed generating nonce: %w", err)
	}
	return aead.Seal(nonce, nonce, plaintext, aad), nil
}

func openBase64(aead cipher.AEAD, encoded string, aad []byte) ([]byte, error) {
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, ErrInvalidCiphertext
	}
	nonceSize := aead.NonceSize()
	if len(raw) < nonceSize+aead.Overhead() {
		return nil, ErrInvalidCiphertext
	}
	plain, err := aead.Open(nil, raw[:nonceSize], raw[nonceSize:], aad)
	if err != nil {
		return nil, ErrInvalidCiphertext
	}
	return plain, nil
}

// NormalizeEmail lowercases and trims an email before computing a blind index.
func NormalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

// SecretFetcher retrieves a secret payload from an external secret manager.
type SecretFetcher func(ctx context.Context, secretName string) (string, error)

// LoadOptions configures how encryption keys are resolved at startup.
type LoadOptions struct {
	SecretName             string
	KeysJSON               string
	LegacyBase64Key        string
	AllowPlaintextFallback bool
	Environment            string
	SecretFetcher          SecretFetcher
}

// LoadKeyRing loads a KeyRing from Secret Manager, mounted JSON secret, or dev base64 key.
func LoadKeyRing(ctx context.Context, opts LoadOptions) (*KeyRing, error) {
	payload := strings.TrimSpace(opts.KeysJSON)
	if opts.SecretName != "" {
		fetcher := opts.SecretFetcher
		if fetcher == nil {
			fetcher = fetchSecretManagerPayload
		}
		fetched, err := fetcher(ctx, strings.TrimSpace(opts.SecretName))
		if err != nil {
			return nil, err
		}
		payload = fetched
	}
	if payload == "" && strings.TrimSpace(opts.LegacyBase64Key) != "" {
		payload = strings.TrimSpace(opts.LegacyBase64Key)
	}
	if payload == "" {
		return nil, fmt.Errorf("%w: define ENCRYPTION_KEYS_SECRET, ENCRYPTION_KEYS_JSON, or ENCRYPTION_KEY", ErrInvalidKeyConfig)
	}
	return ParseKeyRingPayload(payload, opts.AllowPlaintextFallback)
}

// LoadKeyRingFromEnv resolves LoadOptions from standard environment variables.
func LoadKeyRingFromEnv(ctx context.Context) (*KeyRing, error) {
	secretName := strings.TrimSpace(os.Getenv("ENCRYPTION_KEYS_SECRET"))
	if secretName == "" {
		secretName = strings.TrimSpace(os.Getenv("ENCRYPTION_KEY_SECRET"))
	}
	env := strings.TrimSpace(os.Getenv("ENVIRONMENT"))
	if env == "" {
		env = strings.TrimSpace(os.Getenv("ENV"))
	}
	fallbackRaw := strings.ToLower(strings.TrimSpace(os.Getenv("ALLOW_PLAINTEXT_FALLBACK")))
	allowFallback := fallbackRaw == "true" || fallbackRaw == "1"

	return LoadKeyRing(ctx, LoadOptions{
		SecretName:             secretName,
		KeysJSON:               os.Getenv("ENCRYPTION_KEYS_JSON"),
		LegacyBase64Key:        os.Getenv("ENCRYPTION_KEY"),
		AllowPlaintextFallback: allowFallback,
		Environment:            env,
	})
}

// resolveLocalCredentialsJSON extracts valid service-account JSON bytes for non-Cloud-Run
// environments, prioritizing explicit GOOGLE_APPLICATION_CREDENTIALS before base64 Firebase fallbacks.
func resolveLocalCredentialsJSON(getenv func(string) string, readFile func(string) ([]byte, error)) ([]byte, bool) {
	if credJSON, ok := resolveInlineOrFileJSON(getenv("GOOGLE_APPLICATION_CREDENTIALS"), readFile); ok {
		return credJSON, true
	}
	for _, key := range []string{"GOOGLE_APPLICATION_CREDENTIALS_BASE64", "FIREBASE_CREDENTIALS_BASE64"} {
		if decoded, ok := decodeBase64JSON(getenv(key)); ok {
			return decoded, true
		}
	}
	if raw := strings.TrimSpace(getenv("FIREBASE_CREDENTIALS_JSON")); raw != "" && json.Valid([]byte(raw)) {
		return []byte(raw), true
	}
	return nil, false
}

func isCloudRunRuntime(getenv func(string) string) bool {
	return strings.TrimSpace(getenv("K_SERVICE")) != ""
}

func decodeBase64JSON(raw string) ([]byte, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, false
	}
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding} {
		if decoded, err := enc.DecodeString(trimmed); err == nil && json.Valid(decoded) {
			return decoded, true
		}
	}
	return nil, false
}

func resolveInlineOrFileJSON(raw string, readFile func(string) ([]byte, error)) ([]byte, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, false
	}
	if json.Valid([]byte(trimmed)) {
		return []byte(trimmed), true
	}
	if data, err := readFile(trimmed); err == nil && json.Valid(data) {
		return data, true
	}
	return nil, false
}

func resolveGoogleTokenSource(ctx context.Context, scope string) (oauth2.TokenSource, error) {
	// In Cloud Run, Secret Manager access belongs to the attached Cloud Run Service Account
	// via metadata rather than legacy Firebase Admin credentials in *_CREDENTIALS_BASE64.
	if isCloudRunRuntime(os.Getenv) {
		return google.ComputeTokenSource(""), nil
	}
	if gac := strings.TrimSpace(os.Getenv("GOOGLE_APPLICATION_CREDENTIALS")); gac == "" {
		if ts, err := google.DefaultTokenSource(ctx, scope); err == nil {
			return ts, nil
		}
	}
	if credJSON, ok := resolveLocalCredentialsJSON(os.Getenv, os.ReadFile); ok {
		if creds, err := google.CredentialsFromJSON(ctx, credJSON, scope); err == nil {
			return creds.TokenSource, nil
		}
	}
	return google.ComputeTokenSource(""), nil
}

func fetchSecretManagerPayload(ctx context.Context, secretName string) (string, error) {
	if !secretNamePattern.MatchString(secretName) {
		return "", fmt.Errorf("%w: invalid secret manager resource name", ErrInvalidKeyConfig)
	}
	ts, err := resolveGoogleTokenSource(ctx, "https://www.googleapis.com/auth/cloud-platform")
	if err != nil {
		return "", fmt.Errorf("failed obtaining google credentials for secret manager: %w", err)
	}
	tok, err := ts.Token()
	if err != nil {
		return "", fmt.Errorf("failed fetching access token for secret manager: %w", err)
	}

	endpoint := "https://secretmanager.googleapis.com/v1/" + secretName + ":access"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", fmt.Errorf("failed creating secret manager request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+tok.AccessToken)

	client := &http.Client{
		Timeout: 10 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12},
		},
	}
	resp, err := client.Do(req) // #nosec G704 -- URL is pinned to secretmanager.googleapis.com with validated resource regex.
	if err != nil {
		return "", fmt.Errorf("failed calling secret manager: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("secret manager returned status %d", resp.StatusCode)
	}

	var body struct {
		Payload struct {
			Data string `json:"data"`
		} `json:"payload"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&body); err != nil {
		return "", fmt.Errorf("failed decoding secret manager response: %w", err)
	}
	decoded, err := base64.StdEncoding.DecodeString(body.Payload.Data)
	if err != nil {
		return "", fmt.Errorf("failed decoding secret manager payload: %w", err)
	}
	return string(decoded), nil
}
