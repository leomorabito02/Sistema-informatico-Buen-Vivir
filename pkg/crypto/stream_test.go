package crypto_test

import (
	"bytes"
	"errors"
	"testing"

	"buenvivir/pkg/crypto"
)

func TestStreamEncryption_RoundtripVariousSizes(t *testing.T) {
	// Arrange
	kr, err := crypto.NewKeyRingFromSingleKey("k1", testKey(42), false)
	if err != nil {
		t.Fatalf("NewKeyRingFromSingleKey: %v", err)
	}
	sizes := []int{0, 1, 17, crypto.StreamChunkSize - 1, crypto.StreamChunkSize, crypto.StreamChunkSize + 1, 2*crypto.StreamChunkSize + 513}

	for _, size := range sizes {
		plain := make([]byte, size)
		for i := range plain {
			plain[i] = byte(i % 251)
		}

		// Act
		enc, hdr, err := crypto.EncryptBytes(kr, "bucket/doc.pdf", "application/pdf", plain)
		if err != nil {
			t.Fatalf("size=%d EncryptBytes: %v", size, err)
		}
		meta := hdr.ToMetadata()
		parsedHdr, ok := crypto.StreamHeaderFromMetadata(meta)
		if !ok {
			t.Fatalf("size=%d StreamHeaderFromMetadata returned false", size)
		}
		dec, err := crypto.DecryptBytes(kr, "bucket/doc.pdf", parsedHdr, enc)
		if err != nil {
			t.Fatalf("size=%d DecryptBytes: %v", size, err)
		}

		// Assert
		if !bytes.Equal(dec, plain) {
			t.Fatalf("size=%d decrypted bytes mismatch", size)
		}
		if parsedHdr.OrigContentType != "application/pdf" {
			t.Fatalf("expected original content type, got %q", parsedHdr.OrigContentType)
		}
	}
}

func TestStreamEncryption_DetectsTamperingTruncationAndTrailingBytes(t *testing.T) {
	// Arrange
	kr, _ := crypto.NewKeyRingFromSingleKey("k1", testKey(55), false)
	plain := bytes.Repeat([]byte("chunk-data-"), 15000) // > 2 chunks
	enc, hdr, err := crypto.EncryptBytes(kr, "bucket/report.xlsx", "application/octet-stream", plain)
	if err != nil {
		t.Fatalf("EncryptBytes: %v", err)
	}

	// Act & Assert: wrong AAD
	if _, err := crypto.DecryptBytes(kr, "bucket/other.xlsx", hdr, enc); err == nil {
		t.Fatal("expected failure on wrong AAD")
	}

	// Act & Assert: flipped bit inside ciphertext
	tampered := append([]byte(nil), enc...)
	tampered[len(tampered)-5] ^= 0xFF
	if _, err := crypto.DecryptBytes(kr, "bucket/report.xlsx", hdr, tampered); !errors.Is(err, crypto.ErrInvalidCiphertext) {
		t.Fatalf("expected ErrInvalidCiphertext on tampered stream, got %v", err)
	}

	// Act & Assert: truncated stream (missing final chunk)
	truncated := enc[:len(enc)/2]
	if _, err := crypto.DecryptBytes(kr, "bucket/report.xlsx", hdr, truncated); !errors.Is(err, crypto.ErrInvalidCiphertext) {
		t.Fatalf("expected ErrInvalidCiphertext on truncated stream, got %v", err)
	}

	// Act & Assert: trailing bytes appended after final chunk
	extended := append(append([]byte(nil), enc...), 0x00, 0x00, 0x00, 0x01, 0x00)
	if _, err := crypto.DecryptBytes(kr, "bucket/report.xlsx", hdr, extended); !errors.Is(err, crypto.ErrInvalidCiphertext) {
		t.Fatalf("expected ErrInvalidCiphertext on trailing bytes, got %v", err)
	}
}
