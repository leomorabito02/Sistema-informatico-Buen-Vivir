package crypto

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"strconv"
)

const (
	// StreamFormatVersion identifies chunked AES-256-GCM client-side envelope encryption.
	StreamFormatVersion = "v2-chunked"
	// StreamChunkSize is the plaintext chunk size (64 KiB) used per GCM frame.
	StreamChunkSize = 64 * 1024

	// GCS object custom metadata keys for encrypted binaries.
	MetaEncVersion         = "enc-v"
	MetaEncKeyID           = "enc-kid"
	MetaEncWrappedDEK      = "enc-dek"
	MetaEncChunkSize       = "enc-chunk-size"
	MetaEncOrigContentType = "enc-orig-content-type"
)

const (
	flagIntermediate byte = 0x00
	flagFinal        byte = 0x01
)

// StreamHeader stores the non-secret envelope metadata written alongside an encrypted blob.
type StreamHeader struct {
	Version         string
	KeyID           string
	WrappedDEK      string
	ChunkSize       int
	OrigContentType string
}

// ToMetadata converts the envelope header into GCS custom object metadata.
func (h StreamHeader) ToMetadata() map[string]string {
	meta := map[string]string{
		MetaEncVersion:    h.Version,
		MetaEncKeyID:      h.KeyID,
		MetaEncWrappedDEK: h.WrappedDEK,
		MetaEncChunkSize:  strconv.Itoa(h.ChunkSize),
	}
	if h.OrigContentType != "" {
		meta[MetaEncOrigContentType] = h.OrigContentType
	}
	return meta
}

// StreamHeaderFromMetadata extracts an envelope header from GCS object metadata.
func StreamHeaderFromMetadata(meta map[string]string) (StreamHeader, bool) {
	if meta == nil || meta[MetaEncVersion] != StreamFormatVersion {
		return StreamHeader{}, false
	}
	chunkSize, err := strconv.Atoi(meta[MetaEncChunkSize])
	if err != nil || chunkSize <= 0 {
		chunkSize = StreamChunkSize
	}
	return StreamHeader{
		Version:         meta[MetaEncVersion],
		KeyID:           meta[MetaEncKeyID],
		WrappedDEK:      meta[MetaEncWrappedDEK],
		ChunkSize:       chunkSize,
		OrigContentType: meta[MetaEncOrigContentType],
	}, true
}

// EncryptStream encrypts r into w using a random per-object AES-256-GCM DEK wrapped by c.
func EncryptStream(c Cipher, aad, origContentType string, r io.Reader, w io.Writer) (StreamHeader, error) {
	if c == nil {
		return StreamHeader{}, errors.New("cipher is required")
	}
	dek := make([]byte, KeySize)
	if _, err := rand.Read(dek); err != nil {
		return StreamHeader{}, fmt.Errorf("failed generating object DEK: %w", err)
	}
	defer clear(dek)

	kid, wrappedDEK, err := c.WrapDEK(dek, "gcs-dek:"+aad)
	if err != nil {
		return StreamHeader{}, fmt.Errorf("failed wrapping object DEK: %w", err)
	}

	block, err := aes.NewCipher(dek)
	if err != nil {
		return StreamHeader{}, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return StreamHeader{}, err
	}

	buf := make([]byte, StreamChunkSize+1)
	var chunkIndex uint64
	var lengthPrefix [4]byte

	for {
		n, readErr := readUpTo(r, buf)
		if readErr != nil && !errors.Is(readErr, io.EOF) {
			return StreamHeader{}, fmt.Errorf("failed reading plaintext stream: %w", readErr)
		}

		isFinal := false
		chunk := buf[:n]
		var carry []byte
		if n <= StreamChunkSize {
			isFinal = true
		} else {
			chunk = buf[:StreamChunkSize]
			carry = append([]byte(nil), buf[StreamChunkSize:n]...)
		}

		if err := writeChunkFrame(w, aead, aad, chunkIndex, isFinal, chunk, &lengthPrefix); err != nil {
			return StreamHeader{}, err
		}
		chunkIndex++

		if isFinal {
			break
		}
		r = io.MultiReader(bytes.NewReader(carry), r)
	}

	return StreamHeader{
		Version:         StreamFormatVersion,
		KeyID:           kid,
		WrappedDEK:      wrappedDEK,
		ChunkSize:       StreamChunkSize,
		OrigContentType: origContentType,
	}, nil
}

// DecryptStream decrypts a chunked encrypted stream from r into w verifying chunk order and termination.
func DecryptStream(c Cipher, aad string, header StreamHeader, r io.Reader, w io.Writer) error {
	aead, maxFrameLen, err := prepareStreamDecrypt(c, aad, header)
	if err != nil {
		return err
	}

	var lengthPrefix [4]byte
	var chunkIndex uint64
	seenFinal := false

	for {
		plain, isFinal, eof, err := readAndDecryptFrame(r, aead, aad, chunkIndex, maxFrameLen, seenFinal, &lengthPrefix)
		if eof {
			break
		}
		if err != nil {
			return err
		}
		if err := writeNonEmpty(w, plain); err != nil {
			return err
		}
		chunkIndex++
		seenFinal = isFinal
	}

	if !seenFinal {
		return ErrInvalidCiphertext
	}
	return nil
}

func prepareStreamDecrypt(c Cipher, aad string, header StreamHeader) (cipher.AEAD, int, error) {
	if c == nil {
		return nil, 0, errors.New("cipher is required")
	}
	if header.Version != StreamFormatVersion {
		return nil, 0, fmt.Errorf("%w: unsupported stream version %q", ErrInvalidCiphertext, header.Version)
	}
	if header.ChunkSize <= 0 || header.ChunkSize > 10*1024*1024 {
		return nil, 0, ErrInvalidCiphertext
	}
	dek, err := c.UnwrapDEK(header.KeyID, header.WrappedDEK, "gcs-dek:"+aad)
	if err != nil {
		return nil, 0, fmt.Errorf("failed unwrapping object DEK: %w", err)
	}
	defer clear(dek)

	block, err := aes.NewCipher(dek)
	if err != nil {
		return nil, 0, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, 0, err
	}
	maxFrameLen := 1 + aead.NonceSize() + header.ChunkSize + aead.Overhead()
	return aead, maxFrameLen, nil
}

func readAndDecryptFrame(
	r io.Reader,
	aead cipher.AEAD,
	aad string,
	chunkIndex uint64,
	maxFrameLen int,
	seenFinal bool,
	lengthPrefix *[4]byte,
) (plain []byte, isFinal bool, eof bool, err error) {
	_, err = io.ReadFull(r, lengthPrefix[:])
	if errors.Is(err, io.EOF) {
		return nil, false, true, nil
	}
	if err != nil || seenFinal {
		return nil, false, false, ErrInvalidCiphertext
	}

	frameLen := int(binary.BigEndian.Uint32(lengthPrefix[:]))
	minFrameLen := 1 + aead.NonceSize() + aead.Overhead()
	if frameLen < minFrameLen || frameLen > maxFrameLen {
		return nil, false, false, ErrInvalidCiphertext
	}

	frame := make([]byte, frameLen)
	if _, err := io.ReadFull(r, frame); err != nil {
		return nil, false, false, ErrInvalidCiphertext
	}

	flag := frame[0]
	if flag != flagIntermediate && flag != flagFinal {
		return nil, false, false, ErrInvalidCiphertext
	}
	isFinal = flag == flagFinal

	nonceEnd := 1 + aead.NonceSize()
	plain, err = aead.Open(nil, frame[1:nonceEnd], frame[nonceEnd:], buildChunkAAD(aad, chunkIndex, isFinal))
	if err != nil {
		return nil, false, false, ErrInvalidCiphertext
	}
	return plain, isFinal, false, nil
}

func writeNonEmpty(w io.Writer, data []byte) error {
	if len(data) == 0 {
		return nil
	}
	if _, err := w.Write(data); err != nil {
		return fmt.Errorf("failed writing decrypted stream: %w", err)
	}
	return nil
}

// EncryptBytes encrypts an in-memory binary payload using EncryptStream.
func EncryptBytes(c Cipher, aad, origContentType string, plain []byte) ([]byte, StreamHeader, error) {
	var out bytes.Buffer
	header, err := EncryptStream(c, aad, origContentType, bytes.NewReader(plain), &out)
	if err != nil {
		return nil, StreamHeader{}, err
	}
	return out.Bytes(), header, nil
}

// DecryptBytes decrypts an in-memory encrypted payload using DecryptStream.
func DecryptBytes(c Cipher, aad string, header StreamHeader, encrypted []byte) ([]byte, error) {
	var out bytes.Buffer
	if err := DecryptStream(c, aad, header, bytes.NewReader(encrypted), &out); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func readUpTo(r io.Reader, buf []byte) (int, error) {
	total := 0
	for total < len(buf) {
		n, err := r.Read(buf[total:])
		total += n
		if err != nil {
			return total, err
		}
	}
	return total, nil
}

func writeChunkFrame(w io.Writer, aead cipher.AEAD, aad string, chunkIndex uint64, isFinal bool, plaintext []byte, lengthPrefix *[4]byte) error {
	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return fmt.Errorf("failed generating chunk nonce: %w", err)
	}
	chunkAAD := buildChunkAAD(aad, chunkIndex, isFinal)
	sealed := aead.Seal(nil, nonce, plaintext, chunkAAD)

	flag := flagIntermediate
	if isFinal {
		flag = flagFinal
	}

	frameLen := 1 + len(nonce) + len(sealed)
	if frameLen < 0 || frameLen > int(^uint32(0)>>1) {
		return errors.New("frame length overflow")
	}
	binary.BigEndian.PutUint32(lengthPrefix[:], uint32(frameLen)) // #nosec G115 -- bounds verified above.
	if _, err := w.Write(lengthPrefix[:]); err != nil {
		return err
	}
	if _, err := w.Write([]byte{flag}); err != nil {
		return err
	}
	if _, err := w.Write(nonce); err != nil {
		return err
	}
	_, err := w.Write(sealed)
	return err
}

func buildChunkAAD(aad string, chunkIndex uint64, isFinal bool) []byte {
	return fmt.Appendf(nil, "%s|chunk=%d|final=%t", aad, chunkIndex, isFinal)
}
