package main

import (
	"bytes"
	"strings"
	"testing"

	"buenvivir/notifications/internal/crypto"
	"buenvivir/notifications/internal/models"
)

func TestNotificationsBackfillTransforms_EncryptVerifyAndCutover(t *testing.T) {
	// Arrange
	kr, err := crypto.NewKeyRingFromSingleKey("k1", bytes.Repeat([]byte{0x81}, 32), true)
	if err != nil {
		t.Fatalf("NewKeyRingFromSingleKey: %v", err)
	}
	url := "https://ceibuenvivir.org/cursos/1"
	n := &models.Notification{
		ID:        "n-1",
		Title:     "Nueva inscripcion",
		Message:   "Hola Ana, te inscribiste al curso",
		ActionURL: &url,
		Data:      `{"email":"ana@test.com"}`,
	}

	// Act: encrypt notification
	up, ch, err := transformNotificationRow(kr, crypto.BackfillModeEncrypt, n)
	// Assert
	if err != nil || !ch || up["title"] == nil || up["message"] == nil || up["action_url"] == nil || up["data_enc"] == nil {
		t.Fatalf("transformNotificationRow: ch=%v up=%v err=%v", ch, up, err)
	}
	encURL := up["action_url"].(string)
	n.Title = up["title"].(string)
	n.Message = up["message"].(string)
	n.ActionURL = &encURL
	n.DataEnc = up["data_enc"].(string)
	n.Data = "{}"

	// Idempotent & verify
	if _, ch, err := transformNotificationRow(kr, crypto.BackfillModeEncrypt, n); err != nil || ch {
		t.Fatalf("expected idempotent notification, ch=%v err=%v", ch, err)
	}
	if _, _, err := transformNotificationRow(kr, crypto.BackfillModeVerify, n); err != nil {
		t.Fatalf("verify notification failed: %v", err)
	}

	// Recipient error_message
	errMsg := "smtp bounce for ana@test.com"
	rec := &models.NotificationRecipient{RecipientID: "rec-1", ErrorMessage: &errMsg}
	rUp, rCh, err := transformRecipientRow(kr, crypto.BackfillModeEncrypt, rec)
	if err != nil || !rCh {
		t.Fatalf("transformRecipientRow: ch=%v err=%v", rCh, err)
	}
	encErr := rUp["error_message"].(string)
	rec.ErrorMessage = &encErr
	if _, _, err := transformRecipientRow(kr, crypto.BackfillModeVerify, rec); err != nil {
		t.Fatalf("verify recipient failed: %v", err)
	}

	if !strings.Contains(cutoverSQL(), "data_enc") {
		t.Fatal("cutoverSQL missing data_enc")
	}
}
