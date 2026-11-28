package utils

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"os"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

const defaultBcryptCost = 12

// BcryptCost returns the configured bcrypt work factor (defaults to 12 in runtime,
// or bcrypt.MinCost during `go test` unless BCRYPT_COST is explicitly set).
func BcryptCost() int {
	if raw := strings.TrimSpace(os.Getenv("BCRYPT_COST")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n >= bcrypt.DefaultCost && n <= 14 {
			return n
		}
	}
	if testing.Testing() {
		return bcrypt.MinCost
	}
	return defaultBcryptCost
}

// HashPassword generates a bcrypt hash from the given password using BcryptCost().
func HashPassword(password string) (string, error) {
	bytes, err := bcrypt.GenerateFromPassword([]byte(password), BcryptCost())
	return string(bytes), err
}

// CheckPasswordHash compares a bcrypt hashed password with its possible plaintext equivalent.
func CheckPasswordHash(password, hash string) bool {
	err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
	return err == nil
}

// GenerateSecureToken generates a random URL-safe base64 string of the specified byte length.
func GenerateSecureToken(length int) (string, error) {
	b := make([]byte, length)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.URLEncoding.WithPadding(base64.NoPadding).EncodeToString(b), nil
}

// HashToken generates a SHA-256 hash of the given token string and returns it as a hex string.
func HashToken(token string) string {
	hash := sha256.Sum256([]byte(token))
	return hex.EncodeToString(hash[:])
}
