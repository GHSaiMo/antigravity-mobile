package pushrelay

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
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
	defaultFCMTokenURL       = "https://oauth2.googleapis.com/token"
	defaultFCMAPIBaseURL     = "https://fcm.googleapis.com"
	fcmMessagingScope        = "https://www.googleapis.com/auth/firebase.messaging"
	fcmTokenCacheTTL         = 50 * time.Minute // < Google OAuth2 60m access token TTL
	fcmUpstreamRetryAfterSec = 60
	maxFCMPayloadBytes       = 4096
)

type serviceAccountFile struct {
	ProjectID   string `json:"project_id"`
	ClientEmail string `json:"client_email"`
	PrivateKey  string `json:"private_key"`
	TokenURI    string `json:"token_uri"`
}

type fcmRefreshFlight struct {
	done  chan struct{}
	token string
	err   error
}

type fcmDispatcher struct {
	projectID   string
	clientEmail string
	privateKey  *rsa.PrivateKey
	tokenURL    string
	apiBaseURL  string
	client      *http.Client
	nowFunc     func() time.Time

	tokenMu       sync.Mutex
	cachedToken   string
	tokenExpireAt time.Time
	inflight      *fcmRefreshFlight
}

func newFCMDispatcher(cfg FCMConfig, client *http.Client, nowFunc func() time.Time) (*fcmDispatcher, error) {
	rawJSON := strings.TrimSpace(cfg.ServiceAccountJSON)
	if rawJSON == "" {
		return nil, nil
	}
	var sa serviceAccountFile
	if err := json.Unmarshal([]byte(rawJSON), &sa); err != nil {
		return nil, fmt.Errorf("parse FCM service account JSON: %w", err)
	}
	sa.ProjectID = strings.TrimSpace(sa.ProjectID)
	sa.ClientEmail = strings.TrimSpace(sa.ClientEmail)
	sa.PrivateKey = strings.TrimSpace(sa.PrivateKey)
	if sa.ProjectID == "" || sa.ClientEmail == "" || sa.PrivateKey == "" {
		return nil, errors.New("incomplete FCM service account JSON: project_id, client_email, and private_key are required")
	}
	privKey, err := parseRSAPrivateKey(sa.PrivateKey)
	if err != nil {
		return nil, fmt.Errorf("parse FCM service account private_key: %w", err)
	}

	tokenURL := strings.TrimSpace(cfg.TokenURL)
	if tokenURL == "" {
		tokenURL = strings.TrimSpace(sa.TokenURI)
	}
	if tokenURL == "" {
		tokenURL = defaultFCMTokenURL
	}
	apiBaseURL := strings.TrimRight(strings.TrimSpace(cfg.APIBaseURL), "/")
	if apiBaseURL == "" {
		apiBaseURL = defaultFCMAPIBaseURL
	}
	if nowFunc == nil {
		nowFunc = time.Now
	}

	return &fcmDispatcher{
		projectID:   sa.ProjectID,
		clientEmail: sa.ClientEmail,
		privateKey:  privKey,
		tokenURL:    tokenURL,
		apiBaseURL:  apiBaseURL,
		client:      client,
		nowFunc:     nowFunc,
	}, nil
}

func parseRSAPrivateKey(raw string) (*rsa.PrivateKey, error) {
	normalized := strings.ReplaceAll(strings.TrimSpace(raw), `\n`, "\n")
	block, _ := pem.Decode([]byte(normalized))
	if block == nil {
		return nil, errors.New("invalid PEM block")
	}
	if k, err := x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
		rsaKey, ok := k.(*rsa.PrivateKey)
		if !ok {
			return nil, fmt.Errorf("expected RSA private key, got %T", k)
		}
		return rsaKey, nil
	}
	if rsaKey, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		return rsaKey, nil
	}
	return nil, errors.New("failed to parse PKCS8/PKCS1 RSA private key")
}

func (f *fcmDispatcher) mintAssertionJWT(now time.Time) (string, error) {
	headerBytes, err := json.Marshal(map[string]string{
		"alg": "RS256",
		"typ": "JWT",
	})
	if err != nil {
		return "", err
	}
	iat := now.Unix()
	payloadBytes, err := json.Marshal(map[string]any{
		"iss":   f.clientEmail,
		"sub":   f.clientEmail,
		"scope": fcmMessagingScope,
		"aud":   f.tokenURL,
		"iat":   iat,
		"exp":   iat + 3600,
	})
	if err != nil {
		return "", err
	}

	signingInput := base64.RawURLEncoding.EncodeToString(headerBytes) + "." + base64.RawURLEncoding.EncodeToString(payloadBytes)
	digest := sha256.Sum256([]byte(signingInput))
	sig, err := rsa.SignPKCS1v15(rand.Reader, f.privateKey, crypto.SHA256, digest[:])
	if err != nil {
		return "", err
	}
	return signingInput + "." + base64.RawURLEncoding.EncodeToString(sig), nil
}

func computeFCMTokenCacheTTL(expiresIn int) time.Duration {
	ttl := fcmTokenCacheTTL
	if expiresIn > 0 {
		margin := expiresIn / 6
		if margin > 600 {
			margin = 600
		}
		candidate := time.Duration(expiresIn-margin) * time.Second
		if candidate < 30*time.Second {
			candidate = 30 * time.Second
		}
		if candidate < ttl {
			ttl = candidate
		}
	}
	return ttl
}

func (f *fcmDispatcher) getAccessToken(ctx context.Context, failedToken string) (string, error) {
	f.tokenMu.Lock()
	now := f.nowFunc()
	if f.cachedToken != "" && now.Before(f.tokenExpireAt) && (failedToken == "" || f.cachedToken != failedToken) {
		tok := f.cachedToken
		f.tokenMu.Unlock()
		return tok, nil
	}
	if fl := f.inflight; fl != nil {
		f.tokenMu.Unlock()
		select {
		case <-fl.done:
			return fl.token, fl.err
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
	fl := &fcmRefreshFlight{done: make(chan struct{})}
	f.inflight = fl
	f.tokenMu.Unlock()

	tok, ttl, err := f.fetchAccessToken(now)

	f.tokenMu.Lock()
	if err == nil {
		f.cachedToken = tok
		f.tokenExpireAt = now.Add(ttl)
	}
	fl.token = tok
	fl.err = err
	f.inflight = nil
	close(fl.done)
	f.tokenMu.Unlock()

	if err != nil {
		return "", err
	}
	return tok, nil
}

func (f *fcmDispatcher) fetchAccessToken(now time.Time) (string, time.Duration, error) {
	assertion, err := f.mintAssertionJWT(now)
	if err != nil {
		return "", 0, fmt.Errorf("sign oauth assertion: %w", err)
	}

	form := url.Values{}
	form.Set("grant_type", "urn:ietf:params:oauth:grant-type:jwt-bearer")
	form.Set("assertion", assertion)

	// Use a detached bounded timeout context so cancelling one caller does not abort
	// a shared singleflight OAuth refresh awaited by other concurrent requests.
	refreshCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(refreshCtx, http.MethodPost, f.tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", 0, fmt.Errorf("create oauth request: %s", redactUpstreamErr(err))
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := f.client.Do(req)
	if err != nil {
		return "", 0, fmt.Errorf("oauth token request failed: %s", redactUpstreamErr(err))
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 16*1024))
	if resp.StatusCode != http.StatusOK {
		var oauthErr struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(respBody, &oauthErr) == nil {
			if code := strings.TrimSpace(oauthErr.Error); code != "" {
				return "", 0, fmt.Errorf("oauth token endpoint returned %d: %s", resp.StatusCode, sanitizeStatReason(code))
			}
		}
		return "", 0, fmt.Errorf("oauth token endpoint returned %d", resp.StatusCode)
	}

	var parsed struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.Unmarshal(respBody, &parsed); err != nil {
		return "", 0, fmt.Errorf("decode oauth token response: %w", err)
	}
	tok := strings.TrimSpace(parsed.AccessToken)
	if tok == "" {
		return "", 0, errors.New("oauth token response missing access_token")
	}

	return tok, computeFCMTokenCacheTTL(parsed.ExpiresIn), nil
}

type fcmV1Envelope struct {
	Message fcmV1Message `json:"message"`
}

type fcmV1Message struct {
	Token   string             `json:"token"`
	Data    map[string]string  `json:"data"`
	Android *fcmV1AndroidBlock `json:"android,omitempty"`
}

type fcmV1AndroidBlock struct {
	Priority    string `json:"priority,omitempty"`     // "HIGH" | "NORMAL"
	TTL         string `json:"ttl,omitempty"`          // e.g. "3600s"
	CollapseKey string `json:"collapse_key,omitempty"` // max 64 chars
}

func (f *fcmDispatcher) dispatch(ctx context.Context, payload []byte) (int, map[string]any, map[string]string) {
	accessToken, err := f.getAccessToken(ctx, "")
	if err != nil {
		return http.StatusBadGateway, map[string]any{
			"ok":     false,
			"status": http.StatusBadGateway,
			"source": "fcm",
			"error":  "fcm oauth failed: " + redactUpstreamErr(err),
		}, nil
	}

	endpoint := f.apiBaseURL + "/v1/projects/" + url.PathEscape(f.projectID) + "/messages:send"
	var lastErr error

	for attempt := 0; attempt < 2; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
		if err != nil {
			return http.StatusInternalServerError, map[string]any{
				"ok":    false,
				"error": "create fcm request failed: " + redactUpstreamErr(err),
			}, nil
		}
		req.Header.Set("Authorization", "Bearer "+accessToken)
		req.Header.Set("Content-Type", "application/json; charset=utf-8")

		resp, err := f.client.Do(req)
		if err != nil {
			lastErr = err
			if attempt == 0 {
				continue
			}
			break
		}

		respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 16*1024))
		resp.Body.Close()

		if resp.StatusCode == http.StatusOK {
			var okResp struct {
				Name string `json:"name"`
			}
			_ = json.Unmarshal(respBody, &okResp)
			return http.StatusOK, map[string]any{
				"ok":         true,
				"status":     http.StatusOK,
				"message_id": strings.TrimSpace(okResp.Name),
			}, nil
		}

		if attempt == 0 && (resp.StatusCode == http.StatusUnauthorized || resp.StatusCode >= 500) {
			if resp.StatusCode == http.StatusUnauthorized {
				refreshed, refErr := f.getAccessToken(ctx, accessToken)
				if refErr != nil {
					lastErr = refErr
					break
				}
				accessToken = refreshed
			}
			continue
		}

		reason, unregistered := parseFCMv1Error(resp.StatusCode, respBody)
		outStatus := resp.StatusCode
		if outStatus < 400 || outStatus >= 600 {
			outStatus = http.StatusBadGateway
		}
		outPayload := map[string]any{
			"ok":           false,
			"status":       resp.StatusCode,
			"reason":       reason,
			"source":       "fcm",
			"unregistered": unregistered,
		}
		var outHeaders map[string]string
		if resp.StatusCode == http.StatusTooManyRequests {
			retrySec := parseRetryAfterSeconds(resp.Header.Get("Retry-After"), f.nowFunc())
			if retrySec <= 0 {
				retrySec = fcmUpstreamRetryAfterSec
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
		"source": "fcm",
		"error":  "fcm upstream error: " + errMsg,
	}, nil
}

func parseFCMv1Error(statusCode int, body []byte) (reason string, unregistered bool) {
	var parsed struct {
		Error struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
			Status  string `json:"status"`
			Details []struct {
				Type      string `json:"@type"`
				ErrorCode string `json:"errorCode"`
			} `json:"details"`
		} `json:"error"`
	}
	if json.Unmarshal(body, &parsed) == nil {
		fcmCode := ""
		for _, d := range parsed.Error.Details {
			if c := strings.TrimSpace(d.ErrorCode); c != "" {
				fcmCode = c
				break
			}
		}
		reason = fcmCode
		if reason == "" {
			reason = strings.TrimSpace(parsed.Error.Status)
		}
		if reason == "" {
			reason = strings.TrimSpace(parsed.Error.Message)
		}
		msgLower := strings.ToLower(parsed.Error.Message)
		if fcmCode == "UNREGISTERED" ||
			fcmCode == "SENDER_ID_MISMATCH" ||
			statusCode == http.StatusNotFound ||
			(statusCode == http.StatusBadRequest && (strings.Contains(msgLower, "not a valid fcm registration token") || strings.Contains(msgLower, "registration token is not a valid"))) {
			unregistered = true
		}
	}
	if reason == "" {
		reason = strings.TrimSpace(string(body))
		if len(reason) > 200 {
			reason = reason[:200]
		}
	}
	return reason, unregistered
}
