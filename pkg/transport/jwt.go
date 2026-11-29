package transport

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

const serviceJWTClockSkew = 30 * time.Second

// ServiceClaims represents internal service-to-service HS256 JWT claims.
type ServiceClaims struct {
	Issuer    string `json:"iss"`
	Subject   string `json:"sub"`
	Audience  string `json:"aud"`
	IssuedAt  int64  `json:"iat"`
	NotBefore int64  `json:"nbf"`
	ExpiresAt int64  `json:"exp"`
}

type jwtHeader struct {
	Alg string `json:"alg"`
	Typ string `json:"typ"`
}

// SignServiceJWT mints a short-lived HS256 JWT for internal service-to-service gRPC calls.
func SignServiceJWT(secret, issuer, audience string, ttl time.Duration) (string, error) {
	if strings.TrimSpace(secret) == "" {
		return "", errors.New("service JWT secret is empty")
	}
	if ttl <= 0 {
		ttl = 60 * time.Second
	}
	now := time.Now().UTC()
	headerBytes, err := json.Marshal(jwtHeader{Alg: "HS256", Typ: "JWT"})
	if err != nil {
		return "", err
	}
	claimsBytes, err := json.Marshal(ServiceClaims{
		Issuer:    issuer,
		Subject:   issuer,
		Audience:  audience,
		IssuedAt:  now.Unix(),
		NotBefore: now.Unix(),
		ExpiresAt: now.Add(ttl).Unix(),
	})
	if err != nil {
		return "", err
	}

	encodedHeader := base64.RawURLEncoding.EncodeToString(headerBytes)
	encodedClaims := base64.RawURLEncoding.EncodeToString(claimsBytes)
	signingInput := encodedHeader + "." + encodedClaims

	sig := computeHS256(signingInput, secret)
	return signingInput + "." + base64.RawURLEncoding.EncodeToString(sig), nil
}

// VerifyServiceJWT validates signature, algorithm, timestamps, audience, and optional issuer allowlist.
func VerifyServiceJWT(token, secret, expectedAudience string, allowedIssuers []string) (*ServiceClaims, error) {
	if strings.TrimSpace(secret) == "" {
		return nil, errors.New("service JWT secret is empty")
	}
	parts := strings.Split(strings.TrimSpace(token), ".")
	if len(parts) != 3 {
		return nil, errors.New("malformed JWT")
	}

	headerBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil, errors.New("invalid JWT header encoding")
	}
	var hdr jwtHeader
	if err := json.Unmarshal(headerBytes, &hdr); err != nil {
		return nil, errors.New("invalid JWT header JSON")
	}
	if hdr.Alg != "HS256" {
		return nil, fmt.Errorf("unexpected JWT algorithm %q", hdr.Alg)
	}

	actualSig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return nil, errors.New("invalid JWT signature encoding")
	}
	expectedSig := computeHS256(parts[0]+"."+parts[1], secret)
	if !hmac.Equal(actualSig, expectedSig) {
		return nil, errors.New("invalid JWT signature")
	}

	claimsBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, errors.New("invalid JWT claims encoding")
	}
	var claims ServiceClaims
	if err := json.Unmarshal(claimsBytes, &claims); err != nil {
		return nil, errors.New("invalid JWT claims JSON")
	}

	now := time.Now().UTC().Unix()
	skew := int64(serviceJWTClockSkew.Seconds())
	if claims.ExpiresAt == 0 || now > claims.ExpiresAt+skew {
		return nil, errors.New("JWT expired")
	}
	if claims.NotBefore != 0 && now+skew < claims.NotBefore {
		return nil, errors.New("JWT not yet valid")
	}
	if expectedAudience != "" && claims.Audience != expectedAudience {
		return nil, fmt.Errorf("unexpected JWT audience %q", claims.Audience)
	}
	if len(allowedIssuers) > 0 && !slices.Contains(allowedIssuers, claims.Issuer) {
		return nil, fmt.Errorf("unauthorized JWT issuer %q", claims.Issuer)
	}
	return &claims, nil
}

func computeHS256(signingInput, secret string) []byte {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(signingInput))
	return mac.Sum(nil)
}
