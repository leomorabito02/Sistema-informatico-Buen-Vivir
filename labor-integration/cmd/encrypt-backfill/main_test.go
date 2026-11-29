package main

import (
	"bytes"
	"testing"

	"buenvivir/labor-integration/internal/crypto"
)

func TestTransformAuditEntry_EncryptAndVerify(t *testing.T) {
	// Arrange
	kr, err := crypto.NewKeyRingFromSingleKey("k1", bytes.Repeat([]byte{0x23}, 32), true)
	if err != nil {
		t.Fatalf("NewKeyRingFromSingleKey: %v", err)
	}
	doc := map[string]any{"accion": "oferta.creada", "recurso": "off-1", "ip": "10.0.0.5"}

	// Act
	updates, changed, err := transformAuditEntry(kr, crypto.BackfillModeEncrypt, doc)
	// Assert
	if err != nil || !changed {
		t.Fatalf("expected change, changed=%v err=%v", changed, err)
	}
	doc["ip"] = updates["ip"]
	if _, _, err := transformAuditEntry(kr, crypto.BackfillModeVerify, doc); err != nil {
		t.Fatalf("verify failed: %v", err)
	}
}
