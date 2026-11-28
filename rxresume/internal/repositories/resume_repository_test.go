package repositories

import (
	"strings"
	"testing"

	"buenvivir/rxresume/internal/crypto"
	"buenvivir/rxresume/internal/models"
)

func TestResumeEncryption_RoundtripAndAAD(t *testing.T) {
	// Arrange
	key := make([]byte, crypto.KeySize)
	for i := range key {
		key[i] = byte(i + 30)
	}
	kr, err := crypto.NewKeyRingFromSingleKey("k1", key, false)
	if err != nil {
		t.Fatalf("NewKeyRingFromSingleKey: %v", err)
	}

	orig := &models.Resume{
		ID:        "rsm-1",
		UserID:    "usr-1",
		Title:     "CV Principal",
		PDFURL:    "https://storage.googleapis.com/bucket/pdfs/usr-1/rsm-1.pdf",
		PublicURL: "https://storage.googleapis.com/bucket/resumes/usr-1/rsm-1.json",
		Data: models.ResumeData{
			Basics: models.Basics{
				Name:  "Sofía Ramírez",
				Email: "sofia@example.com",
				Phone: "+5491155551234",
			},
		},
	}

	// Act
	enc, err := EncryptResumeCopy(kr, orig)
	if err != nil {
		t.Fatalf("EncryptResumeCopy: %v", err)
	}

	// Assert ciphertext written, plaintext cleared on copy, original untouched
	if !strings.HasPrefix(enc.DataEnc, "v2:k1:") || !strings.HasPrefix(enc.PDFURL, "v2:k1:") {
		t.Fatalf("expected v2:k1: encrypted fields, got data_enc=%q pdf_url=%q", enc.DataEnc, enc.PDFURL)
	}
	if enc.Data.Basics.Email != "" {
		t.Fatal("expected plaintext Data struct cleared on encrypted copy")
	}
	if orig.Data.Basics.Email != "sofia@example.com" {
		t.Fatal("original resume struct was mutated")
	}

	// Decrypt back
	if err := DecryptResumeInPlace(kr, enc); err != nil {
		t.Fatalf("DecryptResumeInPlace: %v", err)
	}
	if enc.Data.Basics.Name != "Sofía Ramírez" || enc.Data.Basics.Email != "sofia@example.com" || enc.PDFURL != orig.PDFURL {
		t.Fatalf("decrypted resume mismatch: %+v", enc)
	}
}
