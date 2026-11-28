package crypto

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
)

const (
	// BackfillModeEncrypt encrypts plaintext and re-encrypts legacy/old-key ciphertexts.
	BackfillModeEncrypt = "encrypt"
	// BackfillModeVerify verifies all sensitive fields decrypt cleanly under the active KeyRing.
	BackfillModeVerify = "verify"
	// BackfillModeCutoverSQL emits post-backfill SQL DDL (e.g. UNIQUE blind-index indexes) without executing it.
	BackfillModeCutoverSQL = "cutover-sql"
)

// BackfillOptions holds standard CLI options shared by all per-service encrypt-backfill CLIs.
type BackfillOptions struct {
	DryRun              bool
	Mode                string
	BatchSize           int
	ConfirmBackup       bool
	IncludeAuditBypass  bool
	SkipGCS             bool
	SkipFirestore       bool
}

// ParseBackfillFlags parses standard backfill flags from args and validates safety invariants.
// Live writes (--dry-run=false in encrypt mode) are rejected unless --confirm-backup is passed.
func ParseBackfillFlags(args []string) (BackfillOptions, error) {
	fs := flag.NewFlagSet("encrypt-backfill", flag.ContinueOnError)
	fs.SetOutput(io.Discard)

	var opts BackfillOptions
	fs.BoolVar(&opts.DryRun, "dry-run", true, "Simulate changes without writing to databases or storage")
	fs.StringVar(&opts.Mode, "mode", BackfillModeEncrypt, "Operation mode: encrypt | verify | cutover-sql")
	fs.IntVar(&opts.BatchSize, "batch-size", 100, "Maximum records per batch")
	fs.BoolVar(&opts.ConfirmBackup, "confirm-backup", false, "Acknowledge that a verified backup exists before writing")
	fs.BoolVar(&opts.IncludeAuditBypass, "include-audit-with-trigger-bypass", false, "Allow auditing table backfill when immutable trigger bypass is explicitly enabled")
	fs.BoolVar(&opts.SkipGCS, "skip-gcs", false, "Skip GCS binary stream encryption backfill")
	fs.BoolVar(&opts.SkipFirestore, "skip-firestore", false, "Skip Firestore collection backfill")

	if err := fs.Parse(args); err != nil {
		return BackfillOptions{}, err
	}

	opts.Mode = strings.ToLower(strings.TrimSpace(opts.Mode))
	switch opts.Mode {
	case BackfillModeEncrypt, BackfillModeVerify, BackfillModeCutoverSQL:
	default:
		return BackfillOptions{}, fmt.Errorf("unsupported --mode %q (expected encrypt, verify, or cutover-sql)", opts.Mode)
	}
	if opts.BatchSize <= 0 {
		return BackfillOptions{}, errors.New("--batch-size must be greater than zero")
	}
	if opts.Mode == BackfillModeEncrypt && !opts.DryRun && !opts.ConfirmBackup {
		return BackfillOptions{}, errors.New("refusing live encryption write without --confirm-backup")
	}
	return opts, nil
}

// BackfillStats tracks aggregate, PII-free counters for a backfill run.
type BackfillStats struct {
	Service   string `json:"service"`
	Resource  string `json:"resource"`
	Mode      string `json:"mode"`
	DryRun    bool   `json:"dry_run"`
	Scanned   int    `json:"scanned"`
	Updated   int    `json:"updated"`
	Skipped   int    `json:"skipped"`
	Verified  int    `json:"verified"`
	Failed    int    `json:"failed"`
}

// FormatJSON returns a compact JSON line safe for structured logs (never contains PII).
func (s BackfillStats) FormatJSON() string {
	b, _ := json.Marshal(s)
	return string(b)
}

// ReencryptString decrypts an existing value (plaintext, v1, or older v2) and re-encrypts it
// under the active key with the supplied AAD, verifying a roundtrip decrypt before returning.
// Returns (newValue, changed, error). Empty strings are left untouched.
func ReencryptString(c *KeyRing, raw, aad string) (string, bool, error) {
	if raw == "" {
		return "", false, nil
	}
	if !c.NeedsReencrypt(raw) {
		// Still verify the ciphertext is valid and authenticates against this AAD.
		if _, err := c.Decrypt(raw, aad); err != nil {
			return "", false, fmt.Errorf("existing v2 ciphertext failed AAD verification: %w", err)
		}
		return raw, false, nil
	}
	plain, err := c.DecryptOrPlaintext(raw, aad)
	if err != nil {
		return "", false, fmt.Errorf("decrypt before re-encrypt: %w", err)
	}
	enc, err := c.Encrypt(plain, aad)
	if err != nil {
		return "", false, fmt.Errorf("encrypt value: %w", err)
	}
	check, err := c.Decrypt(enc, aad)
	if err != nil || check != plain {
		return "", false, errors.New("roundtrip decryption verification failed")
	}
	return enc, true, nil
}

// VerifyEncryptedString checks that a non-empty stored value is encrypted with v2
// and successfully decrypts with the expected AAD.
func VerifyEncryptedString(c *KeyRing, raw, aad string) error {
	if raw == "" {
		return nil
	}
	if !strings.HasPrefix(raw, PrefixV2) {
		return fmt.Errorf("value is not v2-encrypted")
	}
	if _, err := c.Decrypt(raw, aad); err != nil {
		return fmt.Errorf("v2 ciphertext failed verification: %w", err)
	}
	return nil
}

// ReencryptBlob transforms a plaintext binary blob into an S2 stream-encrypted blob with
// metadata, verifying roundtrip decryption before returning. Returns (nil, nil, false, nil)
// if existingMetadata already indicates S2 encryption with the active key.
func ReencryptBlob(c *KeyRing, raw []byte, origContentType string, existingMeta map[string]string, aad string) ([]byte, map[string]string, bool, error) {
	if len(raw) == 0 {
		return nil, nil, false, nil
	}
	if header, ok := StreamHeaderFromMetadata(existingMeta); ok {
		var checkBuf bytes.Buffer
		if err := DecryptStream(c, aad, header, bytes.NewReader(raw), &checkBuf); err != nil {
			return nil, nil, false, fmt.Errorf("verify existing encrypted blob: %w", err)
		}
		if header.KeyID == c.ActiveKeyID() {
			return nil, nil, false, nil
		}
		if header.OrigContentType != "" {
			origContentType = header.OrigContentType
		}
		raw = checkBuf.Bytes()
	}

	var encBuf bytes.Buffer
	header, err := EncryptStream(c, aad, origContentType, bytes.NewReader(raw), &encBuf)
	if err != nil {
		return nil, nil, false, fmt.Errorf("encrypt stream blob: %w", err)
	}

	var verifyBuf bytes.Buffer
	if err := DecryptStream(c, aad, header, bytes.NewReader(encBuf.Bytes()), &verifyBuf); err != nil {
		return nil, nil, false, fmt.Errorf("verify encrypted stream blob: %w", err)
	}
	if !bytes.Equal(verifyBuf.Bytes(), raw) {
		return nil, nil, false, errors.New("stream blob roundtrip byte mismatch")
	}

	outMeta := make(map[string]string, len(existingMeta)+5)
	for k, v := range existingMeta {
		outMeta[k] = v
	}
	for k, v := range header.ToMetadata() {
		outMeta[k] = v
	}
	return encBuf.Bytes(), outMeta, true, nil
}
