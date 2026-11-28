package main

import (
	"bytes"
	"testing"

	"buenvivir/campaigns/internal/crypto"
)

func TestTransformAuditEntry_EncryptIdempotentAndVerify(t *testing.T) {
	// Arrange
	kr, err := crypto.NewKeyRingFromSingleKey("k1", bytes.Repeat([]byte{0x12}, 32), true)
	if err != nil {
		t.Fatalf("NewKeyRingFromSingleKey: %v", err)
	}
	doc := map[string]any{"accion": "campana.creada", "recurso": "camp-1", "ip": "190.10.20.30"}

	// Act: encrypt plaintext
	updates, changed, err := transformAuditEntry(kr, crypto.BackfillModeEncrypt, doc)
	// Assert
	if err != nil || !changed {
		t.Fatalf("expected change, changed=%v err=%v", changed, err)
	}
	encIP, _ := updates["ip"].(string)
	if encIP == "" || encIP == "190.10.20.30" {
		t.Fatalf("expected encrypted ip, got %q", encIP)
	}

	// Act: second pass is idempotent no-op
	doc["ip"] = encIP
	_, changed, err = transformAuditEntry(kr, crypto.BackfillModeEncrypt, doc)
	if err != nil || changed {
		t.Fatalf("expected no-op on encrypted doc, changed=%v err=%v", changed, err)
	}

	// Act: verify mode succeeds on encrypted doc and fails on plaintext
	if _, _, err := transformAuditEntry(kr, crypto.BackfillModeVerify, doc); err != nil {
		t.Fatalf("verify encrypted failed: %v", err)
	}
	if _, _, err := transformAuditEntry(kr, crypto.BackfillModeVerify, map[string]any{"accion": "a", "recurso": "r", "ip": "1.2.3.4"}); err == nil {
		t.Fatal("expected verify failure on plaintext ip")
	}
	// Empty ip is no-op
	if _, changed, err := transformAuditEntry(kr, crypto.BackfillModeEncrypt, map[string]any{}); err != nil || changed {
		t.Fatalf("expected empty ip no-op, changed=%v err=%v", changed, err)
	}
}
