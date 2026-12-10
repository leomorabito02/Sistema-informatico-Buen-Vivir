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

func TestCalendarEventEncryption_Roundtrip(t *testing.T) {
	kr, err := crypto.NewKeyRingFromSingleKey("k1", make([]byte, crypto.KeySize), false)
	if err != nil {
		t.Fatal(err)
	}
	orig := &models.CalendarEvent{
		ID: "evt-1", Title: "Entrevista", CreatorName: "Ana",
		Recipients: []models.CalendarEventRecipient{{EventID: "evt-1", UserID: "u-1", Name: "Paula"}},
	}

	enc, err := EncryptEvent(kr, orig)
	if err != nil {
		t.Fatal(err)
	}
	if enc.Title == "Entrevista" || enc.Recipients[0].Name == "Paula" || orig.Recipients[0].Name != "Paula" {
		t.Fatalf("expected an encrypted copy, got %+v (orig %+v)", enc, orig)
	}

	evs := []models.CalendarEvent{*enc}
	if err := DecryptEvents(kr, evs); err != nil {
		t.Fatal(err)
	}
	if evs[0].Title != "Entrevista" || evs[0].CreatorName != "Ana" || evs[0].Recipients[0].Name != "Paula" || evs[0].Location != "" {
		t.Fatalf("unexpected decrypted event %+v", evs[0])
	}
}

func TestDecryptPendingRecipients_SharedPointerAndPoisonPill(t *testing.T) {
	// Arrange
	key1 := make([]byte, crypto.KeySize)
	key2 := make([]byte, crypto.KeySize)
	for i := range key1 {
		key1[i] = byte(i + 10)
		key2[i] = byte(i + 90)
	}
	kr1, err := crypto.NewKeyRingFromSingleKey("k1", key1, false)
	if err != nil {
		t.Fatalf("NewKeyRingFromSingleKey kr1: %v", err)
	}
	kr2, err := crypto.NewKeyRingFromSingleKey("k2", key2, false)
	if err != nil {
		t.Fatalf("NewKeyRingFromSingleKey kr2: %v", err)
	}

	sharedEnc, err := EncryptNotificationCopy(kr1, &models.Notification{
		ID:      "ntf-shared",
		Title:   "Nuevo usuario pendiente",
		Message: "Requiere aprobación",
	})
	if err != nil {
		t.Fatalf("EncryptNotificationCopy shared: %v", err)
	}
	poisonEnc, err := EncryptNotificationCopy(kr2, &models.Notification{
		ID:      "ntf-poison",
		Title:   "Clave distinta",
		Message: "No descifrable con kr1",
	})
	if err != nil {
		t.Fatalf("EncryptNotificationCopy poison: %v", err)
	}
	recoveryEnc, err := EncryptNotificationCopy(kr1, &models.Notification{
		ID:         "ntf-recovery",
		Title:      "Recuperación de contraseña - Buen Vivir",
		Message:    "Recibimos una solicitud para restablecer tu contraseña.",
		Data:       `{"request_id":"pr-123","template_id":"password_recovery","tipo":"recuperacion_password"}`,
		IsCritical: true,
	})
	if err != nil {
		t.Fatalf("EncryptNotificationCopy recovery: %v", err)
	}
	badErrMsg, err := kr2.Encrypt("stale error", recipientErrorAAD("rcp-recovery"))
	if err != nil {
		t.Fatalf("Encrypt stale error: %v", err)
	}

	pending := []models.NotificationRecipient{
		{RecipientID: "rcp-1", NotificationID: sharedEnc.ID, Notification: sharedEnc},
		{RecipientID: "rcp-2", NotificationID: sharedEnc.ID, Notification: sharedEnc},
		{RecipientID: "rcp-poison", NotificationID: poisonEnc.ID, Notification: poisonEnc},
		{RecipientID: "rcp-recovery", NotificationID: recoveryEnc.ID, Notification: recoveryEnc, ErrorMessage: &badErrMsg},
	}

	// Act
	DecryptPendingRecipients(kr1, pending)

	// Assert
	if pending[0].DecryptError != "" || pending[1].DecryptError != "" {
		t.Fatalf("expected shared notification recipients to decrypt without error, got %q and %q", pending[0].DecryptError, pending[1].DecryptError)
	}
	if pending[0].Notification == nil || pending[1].Notification == nil || pending[0].Notification == pending[1].Notification {
		t.Fatalf("expected distinct decrypted Notification copies for shared preload pointer")
	}
	if pending[0].Notification.Title != "Nuevo usuario pendiente" || pending[1].Notification.Title != "Nuevo usuario pendiente" {
		t.Fatalf("unexpected shared notification titles: %q, %q", pending[0].Notification.Title, pending[1].Notification.Title)
	}
	if pending[2].DecryptError == "" || pending[2].Notification != nil {
		t.Fatalf("expected poison recipient quarantined with DecryptError and nil Notification, got err=%q notif=%+v", pending[2].DecryptError, pending[2].Notification)
	}
	if pending[3].DecryptError != "" || pending[3].Notification == nil || pending[3].ErrorMessage != nil {
		t.Fatalf("expected recovery recipient decrypted and stale ErrorMessage cleared, got err=%q errMsg=%v", pending[3].DecryptError, pending[3].ErrorMessage)
	}
	if !strings.Contains(pending[3].Notification.Data, `"recuperacion_password"`) {
		t.Fatalf("expected decrypted recovery Data, got %q", pending[3].Notification.Data)
	}
}
