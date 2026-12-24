package pushrelay

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	defaultAPNsProdBaseURL    = "https://api.push.apple.com"
	defaultAPNsSandboxBaseURL = "https://api.sandbox.push.apple.com"
	apnsJWTCacheTTL           = 45 * time.Minute // < Apple 50-minute refresh ceiling
	apnsUpstreamRetryAfterSec = 60
	maxAPNsPayloadBytes       = 4096

	apnsTTLAlertSec      = 3600
	apnsTTLBackgroundSec = 300
	apnsTTLLACriticalSec = 900
	apnsTTLLARoutineSec  = 120
)

type apnsDispatcher struct {
	key        *ecdsa.PrivateKey
	keyID      string
	teamID     string
	bundleID   string
	prodURL    string
	sandboxURL string
	client     *http.Client
	nowFunc    func() time.Time

	jwtMu       sync.Mutex
	cachedJWT   string
	jwtIssuedAt time.Time
}

func newAPNsDispatcher(cfg APNsConfig, client *http.Client, nowFunc func() time.Time) (*apnsDispatcher, error) {
	privPEM := strings.TrimSpace(cfg.PrivateKeyPEM)
	keyID := strings.TrimSpace(cfg.KeyID)
	teamID := strings.TrimSpace(cfg.TeamID)
	bundleID := strings.TrimSpace(cfg.BundleID)
	if privPEM == "" && keyID == "" && teamID == "" && bundleID == "" {
		return nil, nil
	}
	if privPEM == "" || keyID == "" || teamID == "" || bundleID == "" {
		return nil, errors.New("incomplete APNs config: private key, key ID, team ID, and bundle ID are all required")
	}
	privKey, err := parseP8ECDSAPrivateKey(privPEM)
	if err != nil {
		return nil, fmt.Errorf("parse APNs .p8 private key: %w", err)
	}
	prodURL := strings.TrimRight(strings.TrimSpace(cfg.ProdBaseURL), "/")
	if prodURL == "" {
		prodURL = defaultAPNsProdBaseURL
	}
	sandboxURL := strings.TrimRight(strings.TrimSpace(cfg.SandboxBaseURL), "/")
	if sandboxURL == "" {
		sandboxURL = defaultAPNsSandboxBaseURL
	}
	if nowFunc == nil {
		nowFunc = time.Now
	}
	return &apnsDispatcher{
		key:        privKey,
		keyID:      keyID,
		teamID:     teamID,
		bundleID:   bundleID,
		prodURL:    prodURL,
		sandboxURL: sandboxURL,
		client:     client,
		nowFunc:    nowFunc,
	}, nil
}

func parseP8ECDSAPrivateKey(raw string) (*ecdsa.PrivateKey, error) {
	normalized := strings.ReplaceAll(strings.TrimSpace(raw), `\n`, "\n")
	block, _ := pem.Decode([]byte(normalized))
	if block == nil {
		return nil, errors.New("invalid PEM block")
	}
	if k, err := x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
		ec, ok := k.(*ecdsa.PrivateKey)
		if !ok {
			return nil, fmt.Errorf("expected ECDSA private key, got %T", k)
		}
		if ec.Curve != elliptic.P256() {
			return nil, fmt.Errorf("APNs ES256 requires P-256 curve, got %s", ec.Curve.Params().Name)
		}
		return ec, nil
	}
	if ec, err := x509.ParseECPrivateKey(block.Bytes); err == nil {
		if ec.Curve != elliptic.P256() {
			return nil, fmt.Errorf("APNs ES256 requires P-256 curve, got %s", ec.Curve.Params().Name)
		}
		return ec, nil
	}
	return nil, errors.New("failed to parse PKCS8/EC private key")
}

func (a *apnsDispatcher) getOrMintJWT(failedToken string) (string, error) {
	a.jwtMu.Lock()
	defer a.jwtMu.Unlock()

	now := a.nowFunc()
	if a.cachedJWT != "" && now.Sub(a.jwtIssuedAt) < apnsJWTCacheTTL && (failedToken == "" || a.cachedJWT != failedToken) {
		return a.cachedJWT, nil
	}

	headerBytes, err := json.Marshal(map[string]string{
		"alg": "ES256",
		"kid": a.keyID,
	})
	if err != nil {
		return "", err
	}
	payloadBytes, err := json.Marshal(map[string]any{
		"iss": a.teamID,
		"iat": now.Unix(),
	})
	if err != nil {
		return "", err
	}

	signingInput := base64.RawURLEncoding.EncodeToString(headerBytes) + "." + base64.RawURLEncoding.EncodeToString(payloadBytes)
	digest := sha256.Sum256([]byte(signingInput))
	r, s, err := ecdsa.Sign(rand.Reader, a.key, digest[:])
	if err != nil {
		return "", err
	}

	// ES256 JWS signature is fixed-width 64-byte IEEE P1363 format (r || s).
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	s.FillBytes(sig[32:])

	jwt := signingInput + "." + base64.RawURLEncoding.EncodeToString(sig)
	a.cachedJWT = jwt
	a.jwtIssuedAt = now
	return jwt, nil
}

func (a *apnsDispatcher) dispatch(ctx context.Context, apnsEnv, token string, extraHeaders map[string]string, payload []byte) (int, map[string]any, map[string]string) {
	jwt, err := a.getOrMintJWT("")
	if err != nil {
		return http.StatusInternalServerError, map[string]any{
			"ok":    false,
			"error": "jwt sign failed: " + err.Error(),
		}, nil
	}

	baseURL := a.prodURL
	if apnsEnv == "sandbox" {
		baseURL = a.sandboxURL
	}
	endpoint := baseURL + "/3/device/" + token

	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
		if err != nil {
			return http.StatusInternalServerError, map[string]any{
				"ok":    false,
				"error": "create apns request failed: " + redactUpstreamErr(err),
			}, nil
		}
		req.Header.Set("Authorization", "bearer "+jwt)
		req.Header.Set("Content-Type", "application/json")
		for k, v := range extraHeaders {
			req.Header.Set(k, v)
		}

		resp, err := a.client.Do(req)
		if err != nil {
			lastErr = err
			if attempt == 0 {
				continue
			}
			break
		}

		respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 16*1024))
		resp.Body.Close()

		apnsID := strings.TrimSpace(resp.Header.Get("apns-id"))
		if resp.StatusCode == http.StatusOK {
			return http.StatusOK, map[string]any{
				"ok":      true,
				"status":  http.StatusOK,
				"apns_id": apnsID,
				"env":     apnsEnv,
			}, nil
		}

		var reason string
		var parsedErr struct {
			Reason string `json:"reason"`
		}
		if json.Unmarshal(respBody, &parsedErr) == nil && strings.TrimSpace(parsedErr.Reason) != "" {
			reason = strings.TrimSpace(parsedErr.Reason)
		} else {
			reason = strings.TrimSpace(string(respBody))
			if len(reason) > 200 {
				reason = reason[:200]
			}
		}

		if attempt == 0 && (resp.StatusCode >= 500 || reason == "ExpiredProviderToken") {
			if reason == "ExpiredProviderToken" {
				refreshed, refErr := a.getOrMintJWT(jwt)
				if refErr != nil {
					lastErr = refErr
					break
				}
				jwt = refreshed
			}
			continue
		}

		unregistered := resp.StatusCode == http.StatusGone || isAPNsUnregisteredReason(reason)
		outStatus := resp.StatusCode
		if outStatus < 400 || outStatus >= 600 {
			outStatus = http.StatusBadGateway
		}
		outPayload := map[string]any{
			"ok":           false,
			"status":       resp.StatusCode,
			"apns_id":      apnsID,
			"reason":       reason,
			"source":       "apns",
			"unregistered": unregistered,
			"env":          apnsEnv,
		}
		var outHeaders map[string]string
		if resp.StatusCode == http.StatusTooManyRequests {
			retrySec := parseRetryAfterSeconds(resp.Header.Get("Retry-After"), a.nowFunc())
			if retrySec <= 0 {
				retrySec = apnsUpstreamRetryAfterSec
			}
			outPayload["retry_after"] = retrySec
			outHeaders = map[string]string{"Retry-After": strconv.Itoa(retrySec)}
		}
		return outStatus, outPayload, outHeaders
	}

	errMsg := "unknown"
	if lastErr != nil {
		errMsg = redactUpstreamErr(lastErr)
	}
	return http.StatusBadGateway, map[string]any{
		"ok":     false,
		"status": http.StatusBadGateway,
		"source": "apns",
		"error":  "apns upstream error: " + errMsg,
	}, nil
}

// redactUpstreamErr drops the request URL embedded in *url.Error chains so transport failures
// never echo APNs device tokens (URL path), FCM project paths, or OAuth URLs/queries back to
// callers and their logs.
func redactUpstreamErr(err error) string {
	if err == nil {
		return "unknown"
	}
	var (
		uerr  *url.Error
		op    string
		cur   = err
		found bool
	)
	for errors.As(cur, &uerr) {
		found = true
		if uerr.Op != "" {
			op = uerr.Op
		}
		if uerr.Err == nil {
			if op == "" {
				return "transport error"
			}
			return op + ": transport error"
		}
		cur = uerr.Err
	}
	if found {
		if op == "" {
			return cur.Error()
		}
		return op + ": " + cur.Error()
	}
	return err.Error()
}

func isAPNsUnregisteredReason(reason string) bool {
	switch strings.TrimSpace(reason) {
	case "Unregistered", "BadDeviceToken", "DeviceTokenNotForTopic", "BadEnvironmentKeyInToken", "TopicDisallowed", "ExpiredToken":
		return true
	default:
		return false
	}
}

func normalizeAPNsEnv(raw string) string {
	if strings.EqualFold(strings.TrimSpace(raw), "sandbox") {
		return "sandbox"
	}
	return "production"
}

func normalizeInterruptionLevel(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "time-sensitive", "timesensitive":
		return "time-sensitive"
	case "passive":
		return "passive"
	case "active":
		return "active"
	default:
		return ""
	}
}

func parseRetryAfterSeconds(raw string, now time.Time) int {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0
	}
	if sec, err := strconv.Atoi(raw); err == nil && sec > 0 {
		if sec > 3600 {
			return 3600
		}
		return sec
	}
	if ts, err := http.ParseTime(raw); err == nil {
		diff := int(ts.Sub(now).Seconds())
		if diff > 0 {
			if diff > 3600 {
				return 3600
			}
			return diff
		}
	}
	return 0
}
