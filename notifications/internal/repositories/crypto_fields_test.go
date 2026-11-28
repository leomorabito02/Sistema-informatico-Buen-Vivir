package repositories

import (
	"strings"
	"testing"

	"buenvivir/notifications/internal/crypto"
	"buenvivir/notifications/internal/models"
)

func TestNotificationEncryption_Roundtrip(t *testing.T) {
	// Arrange
	key := make([]byte, crypto.KeySize)
	for i := range key {
		key[i] = byte(i + 50)
	}
	kr, err := crypto.NewKeyRingFromSingleKey("k1", key, false)
	if err != nil {
		t.Fatalf("NewKeyRingFromSingleKey: %v", err)
	}
	actionURL := "https://app.ceibuenvivir.org/verify?token=secret123"
	orig := &models.Notification{
		ID:        "ntf-1",
		Title:     "Código de verificación",
		Message:   "Tu código es 123456",
		ActionURL: &actionURL,
		Data:      `{"code":"123456","email":"user@example.com"}`,
	}

	// Act
	enc, err := EncryptNotificationCopy(kr, orig)
	if err != nil {
		t.Fatalf("EncryptNotificationCopy: %v", err)
	}

	// Assert encrypted copy & untouched original
	if !strings.HasPrefix(enc.Title, "v2:k1:") || !strings.HasPrefix(enc.Message, "v2:k1:") || !strings.HasPrefix(enc.DataEnc, "v2:k1:") {
		t.Fatalf("expected encrypted fields, got %+v", enc)
	}
	if enc.Data != "{}" {
		t.Fatalf("expected JSONB Data cleared to '{}', got %q", enc.Data)
	}
	if orig.Message != "Tu código es 123456" {
		t.Fatal("original notification mutated")
	}

	// Decrypt back
	if err := DecryptNotificationInPlace(kr, enc); err != nil {
		t.Fatalf("DecryptNotificationInPlace: %v", err)
	}
	if enc.Title != orig.Title || enc.Message != orig.Message || enc.Data != orig.Data || enc.ActionURL == nil || *enc.ActionURL != actionURL {
		t.Fatalf("decrypted notification mismatch: %+v", enc)
	}
}
