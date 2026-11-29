package repositories

import (
	"bytes"
	"testing"

	"buenvivir/campaigns/internal/crypto"
)

func TestAuditRepository_ConstructorAndIPAAD(t *testing.T) {
	// Arrange
	kr, err := crypto.NewKeyRingFromSingleKey("k1", bytes.Repeat([]byte{0x44}, 32), true)
	if err != nil {
		t.Fatalf("NewKeyRingFromSingleKey: %v", err)
	}

	// Act
	repo := NewAuditRepository(nil, kr)
	aad := campaignsAuditIPAAD("campana.creada", "camp-1")
	enc, err := kr.Encrypt("190.10.20.30", aad)
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	dec, err := kr.DecryptOrPlaintext(enc, aad)

	// Assert
	if repo == nil {
		t.Fatal("expected non-nil AuditRepository")
	}
	if err != nil || dec != "190.10.20.30" {
		t.Fatalf("roundtrip failed: dec=%q err=%v", dec, err)
	}
	if aad != "auditoria_campanas:campana.creada:camp-1:ip" {
		t.Fatalf("unexpected AAD: %q", aad)
	}
}
