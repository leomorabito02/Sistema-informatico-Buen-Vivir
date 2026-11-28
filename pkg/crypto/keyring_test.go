package crypto_test

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"strings"
	"testing"

	"buenvivir/pkg/crypto"
)

func testKey(seed byte) []byte {
	k := make([]byte, crypto.KeySize)
	for i := range k {
		k[i] = seed + byte(i)
	}
	return k
}

func testKeyB64(seed byte) string {
	return base64.StdEncoding.EncodeToString(testKey(seed))
}

func TestKeyRing_EncryptDecryptAndAAD(t *testing.T) {
	// Arrange
	kr, err := crypto.NewKeyRingFromSingleKey("k1", testKey(1), false)
	if err != nil {
		t.Fatalf("NewKeyRingFromSingleKey: %v", err)
	}

	// Act
	ct, err := kr.Encrypt("sensitive-pii@example.com", "users:u1:email")
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	pt, err := kr.Decrypt(ct, "users:u1:email")
	if err != nil {
		t.Fatalf("Decrypt: %v", err)
	}

	// Assert
	if pt != "sensitive-pii@example.com" {
		t.Fatalf("expected plaintext match, got %q", pt)
	}
	if !strings.HasPrefix(ct, "v2:k1:") {
		t.Fatalf("expected v2:k1: prefix, got %q", ct)
	}
	if _, err := kr.Decrypt(ct, "users:u2:email"); !errors.Is(err, crypto.ErrInvalidCiphertext) {
		t.Fatalf("expected ErrInvalidCiphertext on wrong AAD, got %v", err)
	}
}

func TestKeyRing_EmptyStringPassthrough(t *testing.T) {
	// Arrange
	kr, err := crypto.NewKeyRingFromSingleKey("k1", testKey(2), false)
	if err != nil {
		t.Fatalf("NewKeyRingFromSingleKey: %v", err)
	}

	// Act
	ct, err := kr.Encrypt("", "aad")
	if err != nil {
		t.Fatalf("Encrypt empty: %v", err)
	}
	pt, err := kr.Decrypt("", "aad")
	if err != nil {
		t.Fatalf("Decrypt empty: %v", err)
	}

	// Assert
	if ct != "" || pt != "" || kr.NeedsReencrypt("") {
		t.Fatalf("expected empty passthrough, got ct=%q pt=%q", ct, pt)
	}
}

func TestKeyRing_KeyRotationAndLegacyV1Compatibility(t *testing.T) {
	// Arrange
	k1 := testKey(10)
	k2 := testKey(20)
	kr1, err := crypto.NewKeyRingFromSingleKey("k1", k1, false)
	if err != nil {
		t.Fatalf("kr1: %v", err)
	}
	v2k1, err := kr1.Encrypt("old-secret", "ficha:1:avances")
	if err != nil {
		t.Fatalf("Encrypt k1: %v", err)
	}

	// Produce legacy v1 ciphertext directly using raw k1 without AAD (matches human-promotion v1).
	block, _ := aes.NewCipher(k1)
	gcm, _ := cipher.NewGCM(block)
	nonce := make([]byte, gcm.NonceSize())
	_, _ = rand.Read(nonce)
	v1Legacy := "v1:" + base64.StdEncoding.EncodeToString(gcm.Seal(nonce, nonce, []byte("legacy-v1-note"), nil))

	krRotated, err := crypto.NewKeyRing(crypto.KeyRingConfig{
		Active:        "k2",
		BlindIndexKey: "k1",
		Keys: map[string]string{
			"k1": base64.StdEncoding.EncodeToString(k1),
			"k2": base64.StdEncoding.EncodeToString(k2),
		},
	}, false)
	if err != nil {
		t.Fatalf("krRotated: %v", err)
	}

	// Act
	ptV2, err := krRotated.Decrypt(v2k1, "ficha:1:avances")
	if err != nil {
		t.Fatalf("Decrypt v2 k1: %v", err)
	}
	ptV1, err := krRotated.Decrypt(v1Legacy, "ficha:1:avances")
	if err != nil {
		t.Fatalf("Decrypt v1 legacy: %v", err)
	}
	v2k2, err := krRotated.Encrypt("new-secret", "ficha:1:avances")
	if err != nil {
		t.Fatalf("Encrypt k2: %v", err)
	}

	// Assert
	if ptV2 != "old-secret" || ptV1 != "legacy-v1-note" {
		t.Fatalf("unexpected decrypted values: v2=%q v1=%q", ptV2, ptV1)
	}
	if !krRotated.NeedsReencrypt(v2k1) || !krRotated.NeedsReencrypt(v1Legacy) {
		t.Fatal("expected old ciphertexts to require re-encryption")
	}
	if krRotated.NeedsReencrypt(v2k2) {
		t.Fatal("expected active k2 ciphertext not to require re-encryption")
	}
	if krRotated.BlindIndex("a@b.com", "users.email") != kr1.BlindIndex("a@b.com", "users.email") {
		t.Fatal("expected blind index to stay stable across active key rotation")
	}
}

func TestKeyRing_DecryptOrPlaintext(t *testing.T) {
	// Arrange
	krAllow, _ := crypto.NewKeyRingFromSingleKey("k1", testKey(3), true)
	krStrict, _ := crypto.NewKeyRingFromSingleKey("k1", testKey(3), false)

	// Act & Assert
	pt, err := krAllow.DecryptOrPlaintext("legacy-plain", "users:1:name")
	if err != nil || pt != "legacy-plain" {
		t.Fatalf("expected fallback plaintext, got %q err=%v", pt, err)
	}
	if _, err := krStrict.DecryptOrPlaintext("legacy-plain", "users:1:name"); !errors.Is(err, crypto.ErrPlaintextForbidden) {
		t.Fatalf("expected ErrPlaintextForbidden, got %v", err)
	}
	if _, err := krAllow.DecryptOrPlaintext("v2:k1:invalid!!", "users:1:name"); !errors.Is(err, crypto.ErrInvalidCiphertext) {
		t.Fatalf("expected tampered v2 ciphertext to fail even when fallback enabled, got %v", err)
	}
}

func TestKeyRing_BlindIndexDomainSeparation(t *testing.T) {
	// Arrange
	kr, _ := crypto.NewKeyRingFromSingleKey("k1", testKey(4), false)

	// Act
	idxEmail := kr.BlindIndex(crypto.NormalizeEmail(" User@Example.com "), "users.email")
	idxEmailSame := kr.BlindIndex("user@example.com", "users.email")
	idxOtherPurpose := kr.BlindIndex("user@example.com", "login_attempts.email")

	// Assert
	if idxEmail == "" || idxEmail != idxEmailSame {
		t.Fatalf("expected deterministic normalized blind index, got %q vs %q", idxEmail, idxEmailSame)
	}
	if idxEmail == idxOtherPurpose {
		t.Fatal("expected distinct blind indexes for different purposes")
	}
}

func TestLoadKeyRing_SecretFetcherAndJSON(t *testing.T) {
	// Arrange
	jsonPayload := `{"active":"k2","blind_index_key":"k1","keys":{"k1":"` + testKeyB64(5) + `","k2":"` + testKeyB64(6) + `"}}`
	fetcher := func(_ context.Context, name string) (string, error) {
		if name != "projects/p/secrets/s/versions/latest" {
			return "", errors.New("unexpected secret name")
		}
		return jsonPayload, nil
	}

	// Act
	kr, err := crypto.LoadKeyRing(context.Background(), crypto.LoadOptions{
		SecretName:    "projects/p/secrets/s/versions/latest",
		SecretFetcher: fetcher,
	})
	if err != nil {
		t.Fatalf("LoadKeyRing: %v", err)
	}

	// Assert
	if kr.ActiveKeyID() != "k2" {
		t.Fatalf("expected active key k2, got %q", kr.ActiveKeyID())
	}
}

func TestKeyRing_WrapUnwrapDEK(t *testing.T) {
	// Arrange
	kr, _ := crypto.NewKeyRingFromSingleKey("k1", testKey(7), false)
	dek := testKey(99)

	// Act
	kid, wrapped, err := kr.WrapDEK(dek, "gcs-dek:bucket/obj")
	if err != nil {
		t.Fatalf("WrapDEK: %v", err)
	}
	unwrapped, err := kr.UnwrapDEK(kid, wrapped, "gcs-dek:bucket/obj")
	if err != nil {
		t.Fatalf("UnwrapDEK: %v", err)
	}

	// Assert
	if string(unwrapped) != string(dek) {
		t.Fatal("unwrapped DEK mismatch")
	}
	if _, err := kr.UnwrapDEK(kid, wrapped, "gcs-dek:bucket/other"); !errors.Is(err, crypto.ErrInvalidCiphertext) {
		t.Fatalf("expected ErrInvalidCiphertext on wrong DEK AAD, got %v", err)
	}
	if _, _, err := kr.WrapDEK([]byte("short"), "aad"); err == nil {
		t.Fatal("expected error wrapping short DEK")
	}
	if _, err := kr.UnwrapDEK("unknown", wrapped, "gcs-dek:bucket/obj"); !errors.Is(err, crypto.ErrKeyNotFound) {
		t.Fatalf("expected ErrKeyNotFound, got %v", err)
	}
}

func TestKeyRing_ConfigValidationAndEnvLoading(t *testing.T) {
	testKeyRingInvalidConfigs(t)
	testKeyRingEnvAndLoadErrors(t)
}

func testKeyRingInvalidConfigs(t *testing.T) {
	t.Helper()
	if _, err := crypto.NewKeyRing(crypto.KeyRingConfig{}, false); !errors.Is(err, crypto.ErrInvalidKeyConfig) {
		t.Fatalf("expected ErrInvalidKeyConfig for empty keys, got %v", err)
	}
	if _, err := crypto.NewKeyRing(crypto.KeyRingConfig{Active: "", Keys: map[string]string{"k1": testKeyB64(1)}}, false); !errors.Is(err, crypto.ErrInvalidKeyConfig) {
		t.Fatalf("expected ErrInvalidKeyConfig for missing active, got %v", err)
	}
	if _, err := crypto.NewKeyRing(crypto.KeyRingConfig{Active: "k2", Keys: map[string]string{"k1": testKeyB64(1)}}, false); !errors.Is(err, crypto.ErrInvalidKeyConfig) {
		t.Fatalf("expected ErrInvalidKeyConfig for unknown active, got %v", err)
	}
	if _, err := crypto.NewKeyRing(crypto.KeyRingConfig{Active: "k1", BlindIndexKey: "bad", Keys: map[string]string{"k1": testKeyB64(1)}}, false); !errors.Is(err, crypto.ErrInvalidKeyConfig) {
		t.Fatalf("expected ErrInvalidKeyConfig for unknown blind_index_key, got %v", err)
	}
	if _, err := crypto.ParseKeyRingPayload("not-valid-base64!!!", false); !errors.Is(err, crypto.ErrInvalidKeyConfig) {
		t.Fatalf("expected ErrInvalidKeyConfig for bad base64, got %v", err)
	}
	if _, err := crypto.ParseKeyRingPayload(`{bad json`, false); !errors.Is(err, crypto.ErrInvalidKeyConfig) {
		t.Fatalf("expected ErrInvalidKeyConfig for bad json, got %v", err)
	}
	if _, err := crypto.NewKeyRingFromSingleKey("k1", []byte("short"), false); !errors.Is(err, crypto.ErrInvalidKeyConfig) {
		t.Fatalf("expected ErrInvalidKeyConfig for short single key, got %v", err)
	}
}

func testKeyRingEnvAndLoadErrors(t *testing.T) {
	t.Helper()
	t.Setenv("ENCRYPTION_KEYS_SECRET", "")
	t.Setenv("ENCRYPTION_KEY_SECRET", "")
	t.Setenv("ENCRYPTION_KEYS_JSON", "")
	t.Setenv("ENCRYPTION_KEY", testKeyB64(11))
	t.Setenv("ALLOW_PLAINTEXT_FALLBACK", "true")
	t.Setenv("ENVIRONMENT", "development")

	kr, err := crypto.LoadKeyRingFromEnv(context.Background())
	if err != nil {
		t.Fatalf("LoadKeyRingFromEnv: %v", err)
	}
	if kr.ActiveKeyID() != "k1" {
		t.Fatalf("expected k1, got %q", kr.ActiveKeyID())
	}
	if got, err := kr.DecryptOrPlaintext("plain", "aad"); err != nil || got != "plain" {
		t.Fatalf("expected fallback plaintext, got %q err=%v", got, err)
	}
	if kr.BlindIndex("", "p") != "" {
		t.Fatal("expected empty blind index for empty input")
	}
	if _, err := kr.Decrypt("v2:missing:YWJj", "aad"); !errors.Is(err, crypto.ErrKeyNotFound) {
		t.Fatalf("expected ErrKeyNotFound, got %v", err)
	}
	if _, err := kr.Decrypt("v2:badformat", "aad"); !errors.Is(err, crypto.ErrInvalidCiphertext) {
		t.Fatalf("expected ErrInvalidCiphertext, got %v", err)
	}
	if _, err := kr.Decrypt("plain", "aad"); !errors.Is(err, crypto.ErrInvalidCiphertext) {
		t.Fatalf("expected ErrInvalidCiphertext for unprefixed value, got %v", err)
	}

	t.Setenv("ENCRYPTION_KEY", "")
	t.Setenv("ENCRYPTION_KEYS_JSON", `{"active":"k1","keys":{"k1":"`+testKeyB64(12)+`"}}`)
	krJSON, err := crypto.LoadKeyRingFromEnv(context.Background())
	if err != nil || krJSON.ActiveKeyID() != "k1" {
		t.Fatalf("LoadKeyRingFromEnv JSON failed: kr=%v err=%v", krJSON, err)
	}

	if got := crypto.NormalizeEmail("  USER@Example.COM "); got != "user@example.com" {
		t.Fatalf("NormalizeEmail: got %q", got)
	}
	if _, err := crypto.LoadKeyRing(context.Background(), crypto.LoadOptions{}); !errors.Is(err, crypto.ErrInvalidKeyConfig) {
		t.Fatalf("expected ErrInvalidKeyConfig when no sources configured, got %v", err)
	}
	if _, err := crypto.LoadKeyRing(context.Background(), crypto.LoadOptions{SecretName: "invalid/secret"}); !errors.Is(err, crypto.ErrInvalidKeyConfig) {
		t.Fatalf("expected ErrInvalidKeyConfig for invalid secret name, got %v", err)
	}
}
