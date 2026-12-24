package relay

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

const (
	DefaultTokenPrefix = "mgyr1"
	tokenPrefix        = DefaultTokenPrefix
)

var (
	reTokenPrefix = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{1,15}$`)
	reShortID     = regexp.MustCompile(`^[0-9a-f]{8}$`)
	reOwnerHash   = regexp.MustCompile(`^[0-9a-f]{16,64}$`)
	reHostname    = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)+$`)
)

// ValidateTokenPrefix normalizes and validates a relay bearer token prefix (e.g. "mgyr1", "mdxr1").
// Empty input defaults to DefaultTokenPrefix ("mgyr1").
func ValidateTokenPrefix(prefix string) (string, error) {
	p := strings.ToLower(strings.TrimSpace(prefix))
	if p == "" {
		return DefaultTokenPrefix, nil
	}
	if !reTokenPrefix.MatchString(p) {
		return "", fmt.Errorf("invalid token prefix %q", prefix)
	}
	return p, nil
}

// TokenClaims matches the stateless HMAC-SHA256 token payload signed by scripts/cloudflare-worker/worker.js.
type TokenClaims struct {
	Version   int    `json:"v"`
	ShortID   string `json:"sid"`
	OwnerHash string `json:"oh"`
	Domain    string `json:"dom"`
	Region    string `json:"reg,omitempty"`
	IssuedAt  int64  `json:"iat"`
}

// SignToken creates a wire-compatible `mgyr1.<payload_b64url>.<sig_b64url>` bearer token.
func SignToken(secret string, claims TokenClaims) (string, error) {
	return SignTokenWithPrefix(DefaultTokenPrefix, secret, claims)
}

// SignTokenWithPrefix creates a `<prefix>.<payload_b64url>.<sig_b64url>` bearer token.
func SignTokenWithPrefix(prefix, secret string, claims TokenClaims) (string, error) {
	cleanPrefix, err := ValidateTokenPrefix(prefix)
	if err != nil {
		return "", err
	}
	secret = strings.TrimSpace(secret)
	if secret == "" {
		return "", errors.New("relay signing secret is empty")
	}
	if claims.Version == 0 {
		claims.Version = 1
	}
	claims.ShortID = strings.ToLower(strings.TrimSpace(claims.ShortID))
	claims.OwnerHash = strings.ToLower(strings.TrimSpace(claims.OwnerHash))
	claims.Domain = strings.ToLower(strings.TrimSpace(claims.Domain))
	if claims.IssuedAt == 0 {
		claims.IssuedAt = time.Now().Unix()
	}

	rawJSON, err := json.Marshal(claims)
	if err != nil {
		return "", fmt.Errorf("marshal token claims: %w", err)
	}
	payloadB64 := base64.RawURLEncoding.EncodeToString(rawJSON)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(payloadB64))
	sigB64 := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return cleanPrefix + "." + payloadB64 + "." + sigB64, nil
}

// VerifyToken validates a `mgyr1.<payload_b64url>.<sig_b64url>` token in constant time.
// If maxAge > 0, tokens older than maxAge are rejected.
func VerifyToken(secret, rawToken string, now time.Time, maxAge time.Duration) (*TokenClaims, error) {
	return VerifyTokenWithPrefixAny(DefaultTokenPrefix, secret, nil, rawToken, now, maxAge)
}

// VerifyTokenAny validates a `mgyr1.<payload_b64url>.<sig_b64url>` token against
// primarySecret first and then any non-empty extraSecrets (used during zero-downtime
// key rotation or shared-fallback-endpoint node migrations). All signature comparisons
// run in constant time.
func VerifyTokenAny(primarySecret string, extraSecrets []string, rawToken string, now time.Time, maxAge time.Duration) (*TokenClaims, error) {
	return VerifyTokenWithPrefixAny(DefaultTokenPrefix, primarySecret, extraSecrets, rawToken, now, maxAge)
}

// VerifyTokenWithPrefixAny validates a `<prefix>.<payload_b64url>.<sig_b64url>` token
// against primarySecret and optional extraSecrets in constant time.
func VerifyTokenWithPrefixAny(prefix, primarySecret string, extraSecrets []string, rawToken string, now time.Time, maxAge time.Duration) (*TokenClaims, error) {
	cleanPrefix, err := ValidateTokenPrefix(prefix)
	if err != nil {
		return nil, err
	}
	secrets := make([]string, 0, 1+len(extraSecrets))
	if s := strings.TrimSpace(primarySecret); s != "" {
		secrets = append(secrets, s)
	}
	for _, extra := range extraSecrets {
		s := strings.TrimSpace(extra)
		if s == "" {
			continue
		}
		dup := false
		for _, seen := range secrets {
			if seen == s {
				dup = true
				break
			}
		}
		if !dup {
			secrets = append(secrets, s)
		}
	}
	if len(secrets) == 0 {
		return nil, errors.New("relay signing secret not configured")
	}
	rawToken = strings.TrimSpace(rawToken)
	parts := strings.Split(rawToken, ".")
	if len(parts) != 3 || parts[0] != cleanPrefix || parts[1] == "" || parts[2] == "" {
		return nil, errors.New("malformed relay token")
	}

	payloadB64 := parts[1]
	sigBytes, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return nil, errors.New("invalid token signature encoding")
	}

	sigMatched := false
	for _, secret := range secrets {
		mac := hmac.New(sha256.New, []byte(secret))
		mac.Write([]byte(payloadB64))
		expectedSig := mac.Sum(nil)
		if hmac.Equal(sigBytes, expectedSig) {
			sigMatched = true
			break
		}
	}
	if !sigMatched {
		return nil, errors.New("invalid token signature")
	}

	payloadBytes, err := base64.RawURLEncoding.DecodeString(payloadB64)
	if err != nil {
		return nil, errors.New("invalid token payload encoding")
	}

	var claims TokenClaims
	if err := json.Unmarshal(payloadBytes, &claims); err != nil {
		return nil, errors.New("invalid token payload json")
	}

	claims.ShortID = strings.ToLower(strings.TrimSpace(claims.ShortID))
	claims.OwnerHash = strings.ToLower(strings.TrimSpace(claims.OwnerHash))
	claims.Domain = strings.ToLower(strings.TrimSpace(claims.Domain))
	claims.Region = strings.ToLower(strings.TrimSpace(claims.Region))

	if claims.Version != 1 {
		return nil, fmt.Errorf("unsupported token version %d", claims.Version)
	}
	if !reShortID.MatchString(claims.ShortID) {
		return nil, errors.New("invalid token short_id")
	}
	if !reOwnerHash.MatchString(claims.OwnerHash) {
		return nil, errors.New("invalid token owner_hash")
	}
	if !reHostname.MatchString(claims.Domain) {
		return nil, errors.New("invalid token domain")
	}
	if claims.IssuedAt <= 0 {
		return nil, errors.New("missing token iat")
	}

	if now.IsZero() {
		now = time.Now()
	}
	issued := time.Unix(claims.IssuedAt, 0)
	if issued.After(now.Add(5 * time.Minute)) {
		return nil, errors.New("token issued in the future")
	}
	if maxAge > 0 && now.Sub(issued) > maxAge {
		return nil, errors.New("token expired")
	}

	return &claims, nil
}

// PeekTokenClaims parses and validates the structural fields of a `mgyr1.*` token payload
// without verifying its HMAC signature (used by the gateway client to derive PublicURL/Subdomain
// from an offline-issued BYO-Relay token when MGY_CUSTOM_RELAY_PUBLIC_URL is omitted).
func PeekTokenClaims(rawToken string) (*TokenClaims, error) {
	return PeekTokenClaimsWithPrefix(DefaultTokenPrefix, rawToken)
}

// PeekTokenClaimsWithPrefix parses and validates the structural fields of a `<prefix>.*` token
// payload without verifying its HMAC signature.
func PeekTokenClaimsWithPrefix(prefix, rawToken string) (*TokenClaims, error) {
	cleanPrefix, err := ValidateTokenPrefix(prefix)
	if err != nil {
		return nil, err
	}
	rawToken = strings.TrimSpace(rawToken)
	parts := strings.Split(rawToken, ".")
	if len(parts) != 3 || parts[0] != cleanPrefix || parts[1] == "" || parts[2] == "" {
		return nil, errors.New("malformed relay token")
	}
	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, errors.New("invalid token payload encoding")
	}
	var claims TokenClaims
	if err := json.Unmarshal(payloadBytes, &claims); err != nil {
		return nil, errors.New("invalid token payload json")
	}
	claims.ShortID = strings.ToLower(strings.TrimSpace(claims.ShortID))
	claims.OwnerHash = strings.ToLower(strings.TrimSpace(claims.OwnerHash))
	claims.Domain = strings.ToLower(strings.TrimSpace(claims.Domain))
	claims.Region = strings.ToLower(strings.TrimSpace(claims.Region))
	if claims.Version != 1 {
		return nil, fmt.Errorf("unsupported token version %d", claims.Version)
	}
	if !reHostname.MatchString(claims.Domain) {
		return nil, errors.New("invalid token domain")
	}
	return &claims, nil
}
