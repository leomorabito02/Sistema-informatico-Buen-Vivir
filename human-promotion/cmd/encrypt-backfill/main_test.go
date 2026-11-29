package main

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"strings"
	"testing"

	"buenvivir/human-promotion/internal/crypto"
)

func TestHumanPromotionBackfill_UpgradesLegacyV1AndEncryptsPlaintext(t *testing.T) {
	// Arrange: legacy v1 ciphertext created with raw key k0, plus new active key k1.
	k0 := bytes.Repeat([]byte{0x41}, 32)
	k1 := bytes.Repeat([]byte{0x42}, 32)
	block, _ := aes.NewCipher(k0)
	gcm, _ := cipher.NewGCM(block)
	nonce := make([]byte, gcm.NonceSize())
	_, _ = rand.Read(nonce)
	v1Situacion := "v1:" + base64.StdEncoding.EncodeToString(gcm.Seal(nonce, nonce, []byte("situacion confidencial"), nil))

	kr, err := crypto.NewKeyRing(crypto.KeyRingConfig{
		Active: "k1",
		Keys: map[string]string{
			"k0": base64.StdEncoding.EncodeToString(k0),
			"k1": base64.StdEncoding.EncodeToString(k1),
		},
	}, true)
	if err != nil {
		t.Fatalf("NewKeyRing: %v", err)
	}

	// Act & Assert: ficha v1 -> v2:k1 with AAD
	fichaDoc := map[string]any{
		"participante_id":  "part-1",
		"situacion_actual": v1Situacion,
		"avances":          "avance inicial",
	}
	updates, changed, err := transformFichaDoc(kr, crypto.BackfillModeEncrypt, "f1", fichaDoc)
	if err != nil || !changed || len(updates) != 2 {
		t.Fatalf("transformFichaDoc: changed=%v updates=%v err=%v", changed, updates, err)
	}
	if !strings.HasPrefix(updates["situacion_actual"].(string), "v2:k1:") {
		t.Fatalf("expected v2:k1 prefix, got %q", updates["situacion_actual"])
	}
	fichaDoc["situacion_actual"] = updates["situacion_actual"]
	fichaDoc["avances"] = updates["avances"]
	if _, _, err := transformFichaDoc(kr, crypto.BackfillModeVerify, "f1", fichaDoc); err != nil {
		t.Fatalf("verify ficha failed: %v", err)
	}

	// Hito, linea_tiempo, audit
	hitoUp, ch, err := transformHitoDoc(kr, crypto.BackfillModeEncrypt, "h1", map[string]any{"ficha_id": "f1", "descripcion": "hito 1"})
	if err != nil || !ch || !strings.HasPrefix(hitoUp["descripcion"].(string), "v2:k1:") {
		t.Fatalf("transformHitoDoc failed: ch=%v err=%v", ch, err)
	}
	ltUp, ch, err := transformLineaTiempoDoc(kr, crypto.BackfillModeEncrypt, "ev-1", map[string]any{"descripcion": "inscripto"})
	if err != nil || !ch || !strings.HasPrefix(ltUp["descripcion"].(string), "v2:k1:") {
		t.Fatalf("transformLineaTiempoDoc failed: ch=%v err=%v", ch, err)
	}
	audUp, ch, err := transformAuditDoc(kr, crypto.BackfillModeEncrypt, "a1", map[string]any{"accion": "ficha.ver", "recurso": "f1", "ip": "127.0.0.1"})
	if err != nil || !ch || !strings.HasPrefix(audUp["ip"].(string), "v2:k1:") {
		t.Fatalf("transformAuditDoc failed: ch=%v err=%v", ch, err)
	}
	if _, _, err := transformAuditDoc(kr, crypto.BackfillModeEncrypt, "edu-1", map[string]any{"accion": "baja", "recurso": "curso", "ip": "127.0.0.1"}); err == nil {
		t.Fatal("expected error when encountering unmigrated education audit record")
	}
}
