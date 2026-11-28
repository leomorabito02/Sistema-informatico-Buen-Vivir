package crypto

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"testing"
)

func newTestBackfillKeyRing(t *testing.T, activeKID string, keys map[string][]byte) *KeyRing {
	t.Helper()
	b64Keys := make(map[string]string, len(keys))
	for k, v := range keys {
		b64Keys[k] = base64.StdEncoding.EncodeToString(v)
	}
	cfg := KeyRingConfig{
		Active:        activeKID,
		BlindIndexKey: "k1",
		Keys:          b64Keys,
	}
	kr, err := NewKeyRing(cfg, true)
	if err != nil {
		t.Fatalf("NewKeyRing: %v", err)
	}
	return kr
}

func TestParseBackfillFlags_SafetyGuards(t *testing.T) {
	// Arrange & Act: default flags are dry-run=true, encrypt mode.
	opts, err := ParseBackfillFlags(nil)
	// Assert
	if err != nil {
		t.Fatalf("default flags failed: %v", err)
	}
	if !opts.DryRun || opts.Mode != BackfillModeEncrypt || opts.BatchSize != 100 {
		t.Fatalf("unexpected defaults: %+v", opts)
	}

	// Live write without --confirm-backup must fail closed.
	if _, err := ParseBackfillFlags([]string{"--dry-run=false", "--mode=encrypt"}); err == nil {
		t.Fatal("expected error refusing live write without --confirm-backup")
	}

	// Live write with --confirm-backup succeeds.
	liveOpts, err := ParseBackfillFlags([]string{"--dry-run=false", "--mode=encrypt", "--confirm-backup", "--batch-size=50"})
	if err != nil {
		t.Fatalf("live flags with confirm-backup failed: %v", err)
	}
	if liveOpts.DryRun || !liveOpts.ConfirmBackup || liveOpts.BatchSize != 50 {
		t.Fatalf("unexpected live opts: %+v", liveOpts)
	}

	// Invalid mode / invalid batch-size / unknown flag fail.
	if _, err := ParseBackfillFlags([]string{"--mode=drop-tables"}); err == nil {
		t.Fatal("expected invalid mode error")
	}
	if _, err := ParseBackfillFlags([]string{"--batch-size=0"}); err == nil {
		t.Fatal("expected invalid batch-size error")
	}
	if _, err := ParseBackfillFlags([]string{"--unknown-flag"}); err == nil {
		t.Fatal("expected unknown flag error")
	}
}

func TestReencryptString_PlaintextRotationAndVerify(t *testing.T) {
	// Arrange
	k1 := bytes.Repeat([]byte{0x11}, 32)
	k2 := bytes.Repeat([]byte{0x22}, 32)
	kr1 := newTestBackfillKeyRing(t, "k1", map[string][]byte{"k1": k1})
	kr2 := newTestBackfillKeyRing(t, "k2", map[string][]byte{"k1": k1, "k2": k2})
	aad := "users:u1:email"

	// Act 1: plaintext -> v2:k1
	enc1, changed, err := ReencryptString(kr1, "ana@example.com", aad)
	// Assert 1
	if err != nil || !changed {
		t.Fatalf("ReencryptString plaintext: changed=%v err=%v", changed, err)
	}
	if err := VerifyEncryptedString(kr1, enc1, aad); err != nil {
		t.Fatalf("VerifyEncryptedString failed: %v", err)
	}

	// Act 2: already encrypted with active key -> idempotent no-op
	same, changed, err := ReencryptString(kr1, enc1, aad)
	if err != nil || changed || same != enc1 {
		t.Fatalf("expected idempotent no-op, got changed=%v err=%v", changed, err)
	}

	// Act 3: key rotation k1 -> k2 re-encrypts
	enc2, changed, err := ReencryptString(kr2, enc1, aad)
	if err != nil || !changed {
		t.Fatalf("expected rotation re-encrypt, got changed=%v err=%v", changed, err)
	}
	if plain, err := kr2.Decrypt(enc2, aad); err != nil || plain != "ana@example.com" {
		t.Fatalf("decrypt after rotation: plain=%q err=%v", plain, err)
	}

	// Verify rejects plaintext and wrong AAD.
	if err := VerifyEncryptedString(kr2, "plaintext", aad); err == nil {
		t.Fatal("expected error for plaintext in VerifyEncryptedString")
	}
	if err := VerifyEncryptedString(kr2, enc2, "wrong:aad"); err == nil {
		t.Fatal("expected error for wrong AAD")
	}
	if err := VerifyEncryptedString(kr2, "", aad); err != nil {
		t.Fatalf("empty string should pass verify: %v", err)
	}
	if out, changed, err := ReencryptString(kr2, "", aad); err != nil || changed || out != "" {
		t.Fatalf("empty string should be no-op: out=%q changed=%v err=%v", out, changed, err)
	}
}

func TestReencryptBlob_PlaintextIdempotentAndRotation(t *testing.T) {
	// Arrange
	k1 := bytes.Repeat([]byte{0x11}, 32)
	k2 := bytes.Repeat([]byte{0x22}, 32)
	kr1 := newTestBackfillKeyRing(t, "k1", map[string][]byte{"k1": k1})
	kr2 := newTestBackfillKeyRing(t, "k2", map[string][]byte{"k1": k1, "k2": k2})
	payload := []byte("%PDF-1.7 sample confidential CV content")
	aad := "gcs:resumes/u1/r1.pdf"

	// Act 1: plaintext -> S2 encrypted with k1
	enc1, meta1, changed, err := ReencryptBlob(kr1, payload, "application/pdf", map[string]string{"owner": "u1"}, aad)
	// Assert 1
	if err != nil || !changed || meta1["owner"] != "u1" || meta1[MetaEncVersion] != StreamFormatVersion {
		t.Fatalf("ReencryptBlob plaintext: changed=%v meta=%v err=%v", changed, meta1, err)
	}

	// Act 2: already encrypted with active k1 -> no-op
	_, _, changed, err = ReencryptBlob(kr1, enc1, "application/pdf", meta1, aad)
	if err != nil || changed {
		t.Fatalf("expected blob no-op, got changed=%v err=%v", changed, err)
	}

	// Act 3: rotate k1 -> k2 re-encrypts
	enc2, meta2, changed, err := ReencryptBlob(kr2, enc1, "application/pdf", meta1, aad)
	if err != nil || !changed || meta2[MetaEncKeyID] != "k2" {
		t.Fatalf("expected blob rotation to k2, got changed=%v meta=%v err=%v", changed, meta2, err)
	}
	header, ok := StreamHeaderFromMetadata(meta2)
	if !ok {
		t.Fatalf("StreamHeaderFromMetadata failed")
	}
	var dec bytes.Buffer
	if err := DecryptStream(kr2, aad, header, bytes.NewReader(enc2), &dec); err != nil {
		t.Fatalf("DecryptStream: %v", err)
	}
	if !bytes.Equal(dec.Bytes(), payload) {
		t.Fatalf("decrypted payload mismatch")
	}

	// FormatJSON smoke test
	stats := BackfillStats{Service: "rxresume", Resource: "gcs", Mode: BackfillModeEncrypt, Scanned: 1, Updated: 1}
	var parsed map[string]any
	if err := json.Unmarshal([]byte(stats.FormatJSON()), &parsed); err != nil || parsed["service"] != "rxresume" {
		t.Fatalf("FormatJSON invalid: %s", stats.FormatJSON())
	}
}
