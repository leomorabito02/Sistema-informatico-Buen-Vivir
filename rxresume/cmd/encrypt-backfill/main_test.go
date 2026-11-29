package main

import (
	"bytes"
	"strings"
	"testing"

	"buenvivir/rxresume/internal/crypto"
	"buenvivir/rxresume/internal/models"
)

func TestRxResumeBackfillTransforms_EncryptVerifyAndCutoverSQL(t *testing.T) {
	// Arrange
	kr, err := crypto.NewKeyRingFromSingleKey("k1", bytes.Repeat([]byte{0x61}, 32), true)
	if err != nil {
		t.Fatalf("NewKeyRingFromSingleKey: %v", err)
	}
	row := &models.Resume{
		ID:        "res-1",
		UserID:    "u-1",
		PDFURL:    "gs://b/pdfs/u-1/res-1.pdf",
		PublicURL: "https://example.com/public/res-1",
		Data:      models.ResumeData{Basics: models.Basics{Name: "Maria Gomez", Email: "maria@test.com"}},
	}

	// Act: encrypt plaintext row
	up, ch, err := transformResumeRow(kr, crypto.BackfillModeEncrypt, row)
	// Assert
	if err != nil || !ch || up["data_enc"] == nil || up["pdf_url"] == nil || up["public_url"] == nil {
		t.Fatalf("transformResumeRow: ch=%v up=%v err=%v", ch, up, err)
	}
	row.DataEnc = up["data_enc"].(string)
	row.PDFURL = up["pdf_url"].(string)
	row.PublicURL = up["public_url"].(string)
	row.Data = models.ResumeData{}

	// Idempotent second pass
	if _, ch, err := transformResumeRow(kr, crypto.BackfillModeEncrypt, row); err != nil || ch {
		t.Fatalf("expected idempotent resume row, ch=%v err=%v", ch, err)
	}
	// Verify succeeds
	if _, _, err := transformResumeRow(kr, crypto.BackfillModeVerify, row); err != nil {
		t.Fatalf("verify resume failed: %v", err)
	}

	// Audit row
	aud := &models.AuditEntry{ID: 1, Accion: "cv.ver", IP: "181.1.2.3"}
	aUp, aCh, err := transformAuditRow(kr, crypto.BackfillModeEncrypt, aud)
	if err != nil || !aCh {
		t.Fatalf("transformAuditRow: ch=%v err=%v", aCh, err)
	}
	aud.IP = aUp["ip"].(string)
	if _, _, err := transformAuditRow(kr, crypto.BackfillModeVerify, aud); err != nil {
		t.Fatalf("verify audit failed: %v", err)
	}

	if !strings.Contains(cutoverSQL(), "data_enc") {
		t.Fatal("cutoverSQL missing data_enc DDL")
	}
}
