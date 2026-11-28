package main

import (
	"bytes"
	"testing"

	"buenvivir/dashboard/internal/crypto"
)

func TestTransformReportDoc_EncryptIdempotentAndVerify(t *testing.T) {
	// Arrange
	kr, err := crypto.NewKeyRingFromSingleKey("k1", bytes.Repeat([]byte{0x34}, 32), true)
	if err != nil {
		t.Fatalf("NewKeyRingFromSingleKey: %v", err)
	}
	doc := map[string]any{
		"generado_por_nombre": "Admin Uno",
		"url_archivo":         "gs://bucket/reportes/r1.pdf",
	}

	// Act: encrypt
	updates, changed, err := transformReportDoc(kr, crypto.BackfillModeEncrypt, "rep-1", doc)
	// Assert
	if err != nil || !changed || len(updates) != 2 {
		t.Fatalf("expected 2 updated fields, changed=%v updates=%v err=%v", changed, updates, err)
	}
	doc["generado_por_nombre"] = updates["generado_por_nombre"]
	doc["url_archivo"] = updates["url_archivo"]

	// Second pass is idempotent no-op
	_, changed, err = transformReportDoc(kr, crypto.BackfillModeEncrypt, "rep-1", doc)
	if err != nil || changed {
		t.Fatalf("expected idempotent no-op, changed=%v err=%v", changed, err)
	}

	// Verify succeeds on encrypted doc and fails on plaintext
	if _, _, err := transformReportDoc(kr, crypto.BackfillModeVerify, "rep-1", doc); err != nil {
		t.Fatalf("verify encrypted failed: %v", err)
	}
	if _, _, err := transformReportDoc(kr, crypto.BackfillModeVerify, "rep-1", map[string]any{"url_archivo": "gs://plain"}); err == nil {
		t.Fatal("expected verify failure on plaintext url_archivo")
	}
}
