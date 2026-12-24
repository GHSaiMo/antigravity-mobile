package pushrelay

import (
	"bytes"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestAPNsUpstreamErrorRedactsDeviceToken(t *testing.T) {
	_, p8PEM := generateTestP8Key(t)
	tok := sampleHexToken("de4d")

	// 1. Transport error (*url.Error) must not leak the APNs device token or URL path.
	failingClient := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return nil, errors.New("connection refused")
		}),
	}
	srv, err := NewServer(Config{
		HTTPClient: failingClient,
		APNs: APNsConfig{
			PrivateKeyPEM:  p8PEM,
			KeyID:          "KEY1234567",
			TeamID:         "TEAM123456",
			BundleID:       "com.ghsaimo.antigravity",
			ProdBaseURL:    "https://apns.invalid",
			SandboxBaseURL: "https://apns.invalid",
		},
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}

	raw, _ := json.Marshal(map[string]any{
		"device_token": tok,
		"title":        "Alert",
		"body":         "Body",
	})
	req := httptest.NewRequest(http.MethodPost, "/v1/push/alert", bytes.NewReader(raw))
	req.RemoteAddr = "198.51.100.10:1234"
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadGateway {
		t.Fatalf("status = %d, want 502, body=%s", rec.Code, rec.Body.String())
	}
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	errStr, _ := out["error"].(string)
	if errStr == "" {
		t.Fatalf("expected non-empty error string, got %+v", out)
	}
	if strings.Contains(errStr, tok) || strings.Contains(errStr, "/3/device/") || strings.Contains(errStr, "apns.invalid") {
		t.Fatalf("APNs 502 error leaked device token or upstream URL: %q", errStr)
	}
	if !strings.Contains(errStr, "connection refused") {
		t.Fatalf("expected underlying transport cause to be preserved, got %q", errStr)
	}

	// 2. Request construction error (invalid URL) must also strip the token-bearing endpoint.
	srvBadURL, err := NewServer(Config{
		APNs: APNsConfig{
			PrivateKeyPEM:  p8PEM,
			KeyID:          "KEY1234567",
			TeamID:         "TEAM123456",
			BundleID:       "com.ghsaimo.antigravity",
			ProdBaseURL:    "https://apns.invalid\x7f",
			SandboxBaseURL: "https://apns.invalid\x7f",
		},
	})
	if err != nil {
		t.Fatalf("NewServer bad URL: %v", err)
	}
	req2 := httptest.NewRequest(http.MethodPost, "/v1/push/alert", bytes.NewReader(raw))
	req2.RemoteAddr = "198.51.100.11:1234"
	rec2 := httptest.NewRecorder()
	srvBadURL.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusInternalServerError {
		t.Fatalf("bad URL status = %d, want 500, body=%s", rec2.Code, rec2.Body.String())
	}
	if strings.Contains(rec2.Body.String(), tok) || strings.Contains(rec2.Body.String(), "/3/device/") {
		t.Fatalf("APNs 500 error leaked device token or upstream URL: %s", rec2.Body.String())
	}

	// 3. Nested/wrapped *url.Error and nil-inner *url.Error do not leak URLs.
	nested := fmt.Errorf("outer: %w", &url.Error{
		Op:  "Post",
		URL: "https://api.push.apple.com/3/device/" + tok,
		Err: &url.Error{Op: "Dial", URL: "https://proxy.internal/?secret=xyz", Err: errors.New("i/o timeout")},
	})
	if got := redactUpstreamErr(nested); strings.Contains(got, tok) || strings.Contains(got, "secret=xyz") || !strings.Contains(got, "i/o timeout") {
		t.Fatalf("redactUpstreamErr(nested) = %q", got)
	}
	nilInner := &url.Error{Op: "Post", URL: "https://api.push.apple.com/3/device/" + tok}
	if got := redactUpstreamErr(nilInner); strings.Contains(got, tok) {
		t.Fatalf("redactUpstreamErr(nilInner) leaked token: %q", got)
	}
}

func TestFCMUpstreamAndOAuthErrorRedactsURLProjectAndRawBody(t *testing.T) {
	fcmToken := "fcm_token_example_1234567890:APA91bF_valid_registration_token"
	payload, _ := json.Marshal(map[string]any{
		"device_token": fcmToken,
		"data": map[string]string{
			"title": "Hello",
			"body":  "World",
		},
	})
	post := func(srv *Server, ip string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/v1/push/fcm", bytes.NewReader(payload))
		req.RemoteAddr = ip + ":1234"
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		return rec
	}

	// 1. OAuth transport error must not leak token_uri or its query string.
	secretTokenURL := "https://oauth.invalid/token?client_secret=top-secret-query"
	_, saJSON := generateTestServiceAccount(t, secretTokenURL)
	srvOAuthNetErr, err := NewServer(Config{
		HTTPClient: &http.Client{
			Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				return nil, errors.New("dial timeout")
			}),
		},
		FCM: FCMConfig{
			ServiceAccountJSON: saJSON,
			TokenURL:           secretTokenURL,
			APIBaseURL:         "https://fcm.invalid",
		},
	})
	if err != nil {
		t.Fatalf("NewServer oauth net err: %v", err)
	}
	rec1 := post(srvOAuthNetErr, "198.51.100.21")
	if rec1.Code != http.StatusBadGateway {
		t.Fatalf("oauth net err status = %d, want 502", rec1.Code)
	}
	if strings.Contains(rec1.Body.String(), "top-secret-query") || strings.Contains(rec1.Body.String(), "oauth.invalid") {
		t.Fatalf("oauth transport error leaked token URL/query: %s", rec1.Body.String())
	}

	// 2. OAuth non-200 JSON error returns only RFC 6749 error code, never error_description or raw body.
	oauthErrSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"invalid_grant","error_description":"sensitive-sa@proj.iam.gserviceaccount.com rejected"}`))
	}))
	defer oauthErrSrv.Close()
	_, saJSON2 := generateTestServiceAccount(t, oauthErrSrv.URL)
	srvOAuth400, err := NewServer(Config{
		FCM: FCMConfig{
			ServiceAccountJSON: saJSON2,
			TokenURL:           oauthErrSrv.URL,
			APIBaseURL:         "https://fcm.invalid",
		},
	})
	if err != nil {
		t.Fatalf("NewServer oauth 400: %v", err)
	}
	rec2 := post(srvOAuth400, "198.51.100.22")
	if rec2.Code != http.StatusBadGateway {
		t.Fatalf("oauth 400 status = %d, want 502", rec2.Code)
	}
	if !strings.Contains(rec2.Body.String(), "invalid_grant") {
		t.Fatalf("expected sanitized oauth error code in response, got %s", rec2.Body.String())
	}
	if strings.Contains(rec2.Body.String(), "sensitive-sa@proj.iam.gserviceaccount.com") {
		t.Fatalf("oauth error response leaked error_description: %s", rec2.Body.String())
	}

	// 3. OAuth non-200 non-JSON body must not be echoed back to callers.
	oauthHTMLSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte(`<html>Proxy-Authorization: secret-proxy-cred</html>`))
	}))
	defer oauthHTMLSrv.Close()
	_, saJSON3 := generateTestServiceAccount(t, oauthHTMLSrv.URL)
	srvOAuthHTML, err := NewServer(Config{
		FCM: FCMConfig{
			ServiceAccountJSON: saJSON3,
			TokenURL:           oauthHTMLSrv.URL,
			APIBaseURL:         "https://fcm.invalid",
		},
	})
	if err != nil {
		t.Fatalf("NewServer oauth html: %v", err)
	}
	rec3 := post(srvOAuthHTML, "198.51.100.23")
	if rec3.Code != http.StatusBadGateway {
		t.Fatalf("oauth html status = %d, want 502", rec3.Code)
	}
	if strings.Contains(rec3.Body.String(), "secret-proxy-cred") {
		t.Fatalf("oauth non-JSON error leaked raw body: %s", rec3.Body.String())
	}

	// 4. FCM send transport error must not leak internal project_id or API base URL.
	oauthOKSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"ya29.ok","expires_in":3600}`))
	}))
	defer oauthOKSrv.Close()
	_, saJSON4 := generateTestServiceAccount(t, oauthOKSrv.URL)
	srvFCMNetErr, err := NewServer(Config{
		HTTPClient: &http.Client{
			Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				if strings.HasPrefix(r.URL.String(), oauthOKSrv.URL) {
					return http.DefaultTransport.RoundTrip(r)
				}
				return nil, errors.New("reset by peer")
			}),
		},
		FCM: FCMConfig{
			ServiceAccountJSON: saJSON4,
			TokenURL:           oauthOKSrv.URL,
			APIBaseURL:         "https://fcm.invalid",
		},
	})
	if err != nil {
		t.Fatalf("NewServer fcm net err: %v", err)
	}
	rec4 := post(srvFCMNetErr, "198.51.100.24")
	if rec4.Code != http.StatusBadGateway {
		t.Fatalf("fcm net err status = %d, want 502", rec4.Code)
	}
	if strings.Contains(rec4.Body.String(), "multigravity-test-proj") || strings.Contains(rec4.Body.String(), "fcm.invalid") || strings.Contains(rec4.Body.String(), "messages:send") {
		t.Fatalf("FCM 502 error leaked project ID or upstream URL: %s", rec4.Body.String())
	}
}

func TestThrottleStore_DedupSigHashedAndBoundedEviction(t *testing.T) {
	fakeNow := time.Unix(1_800_000_000, 0)
	ts := newThrottleStore(func() time.Time { return fakeNow })

	// 1. dedupSig must be SHA-256 hashed in RAM (no plaintext notification content retained).
	tok := sampleHexToken("aa")
	secretContentSig := contentStateSignature(map[string]any{
		"title":  "confidential-user-prompt-12345",
		"status": "RUNNING",
	})
	if dec := ts.checkToken("la", tok, "update", "5", secretContentSig); dec.Action != actionAllow {
		t.Fatalf("first routine update = %+v, want allow", dec)
	}
	if dec := ts.checkToken("la", tok, "update", "5", secretContentSig); dec.Action != actionCoalesce || dec.Reason != "coalesced_unchanged" {
		t.Fatalf("duplicate routine update = %+v, want coalesced_unchanged", dec)
	}
	entry := ts.tokenEntries[tokenThrottleKey("la", tok)]
	if entry == nil {
		t.Fatal("missing token entry")
	}
	if len(entry.lastRoutineSig) != 64 || strings.Contains(entry.lastRoutineSig, "confidential-user-prompt-12345") {
		t.Fatalf("expected 64-hex SHA-256 lastRoutineSig without plaintext, got %q", entry.lastRoutineSig)
	}

	bgSig := "dismiss_approval|secret-cascade-id-999|collapse-1"
	if dec := ts.checkToken("bg", tok, "background", "5", bgSig); dec.Action != actionAllow {
		t.Fatalf("first bg = %+v, want allow", dec)
	}
	if dec := ts.checkToken("bg", tok, "background", "5", bgSig); dec.Action != actionCoalesce || dec.Reason != "coalesced_background" {
		t.Fatalf("duplicate bg = %+v, want coalesced_background", dec)
	}
	bgEntry := ts.tokenEntries[tokenThrottleKey("bg", tok)]
	if bgEntry == nil || len(bgEntry.lastBgSig) != 64 || strings.Contains(bgEntry.lastBgSig, "secret-cascade-id-999") {
		t.Fatalf("expected 64-hex SHA-256 lastBgSig without plaintext, got %+v", bgEntry)
	}

	// 2. Bounded LRU eviction when all entries are active (hot cache) and when oldest is idle.
	tsIP := newThrottleStore(func() time.Time { return fakeNow })
	for i := 0; i < ipThrottleMaxEntries+10; i++ {
		ip := fmt.Sprintf("10.%d.%d.%d", (i>>16)&0xff, (i>>8)&0xff, i&0xff)
		if !tsIP.checkIPBucket(ip, "g", 10) {
			t.Fatalf("ip %d unexpectedly limited", i)
		}
		fakeNow = fakeNow.Add(time.Millisecond)
	}
	if len(tsIP.ipEntries) != ipThrottleMaxEntries {
		t.Fatalf("ipEntries len = %d, want %d", len(tsIP.ipEntries), ipThrottleMaxEntries)
	}
	if _, exists := tsIP.ipEntries["g:10.0.0.0"]; exists {
		t.Fatalf("oldest IP entry should have been evicted")
	}

	tsTok := newThrottleStore(func() time.Time { return fakeNow })
	for i := 0; i < tokenThrottleMaxEntries+10; i++ {
		tKey := fmt.Sprintf("%064x", i)
		if dec := tsTok.checkToken("a", tKey, "alert", "10", ""); dec.Action != actionAllow {
			t.Fatalf("token %d unexpectedly limited: %+v", i, dec)
		}
		fakeNow = fakeNow.Add(time.Millisecond)
	}
	if len(tsTok.tokenEntries) != tokenThrottleMaxEntries {
		t.Fatalf("tokenEntries len = %d, want %d", len(tsTok.tokenEntries), tokenThrottleMaxEntries)
	}
	if _, exists := tsTok.tokenEntries[tokenThrottleKey("a", fmt.Sprintf("%064x", 0))]; exists {
		t.Fatalf("oldest token entry should have been evicted")
	}
}

func TestServer_DefaultTLSMinVersionDuplicateCFHeaderAndControlCharURL(t *testing.T) {
	_, p8PEM := generateTestP8Key(t)
	srv, err := NewServer(Config{
		TrustedProxyCIDRs: mustParseCIDRs([]string{"192.168.50.0/24"}),
		APNs: APNsConfig{
			PrivateKeyPEM: p8PEM,
			KeyID:         "KEY1234567",
			TeamID:        "TEAM123456",
			BundleID:      "com.ghsaimo.antigravity",
		},
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}

	// 1. Default outbound HTTP transport must explicitly enforce TLS 1.2+ with HTTP/2 enabled.
	tr, ok := srv.apns.client.Transport.(*http.Transport)
	if !ok || tr == nil {
		t.Fatalf("expected *http.Transport, got %T", srv.apns.client.Transport)
	}
	if tr.TLSClientConfig == nil || tr.TLSClientConfig.MinVersion < tls.VersionTLS12 {
		t.Fatalf("expected explicit TLSClientConfig.MinVersion >= TLS 1.2, got %+v", tr.TLSClientConfig)
	}
	if !tr.ForceAttemptHTTP2 {
		t.Fatalf("expected ForceAttemptHTTP2=true for APNs/FCM HTTP/2")
	}

	// 2. Duplicate/ambiguous CF-Connecting-IP headers must fail closed to TCP peer IP.
	reqDup := httptest.NewRequest(http.MethodPost, "/v1/push/alert", nil)
	reqDup.RemoteAddr = "192.168.50.10:54321"
	reqDup.Header.Set("CF-Ray", "8abc1234-SJC")
	reqDup.Header.Add("CF-Connecting-IP", "203.0.113.1")
	reqDup.Header.Add("CF-Connecting-IP", "203.0.113.2")
	if got := srv.extractClientIP(reqDup); got != "192.168.50.10" {
		t.Fatalf("extractClientIP with duplicate CF-Connecting-IP = %q, want peer IP 192.168.50.10", got)
	}

	// 3. Relative push target URLs with ASCII control chars (NUL/DEL/CR/LF) must be rejected.
	for _, bad := range []string{"/\x00/evil", "/cascade/1\x00", "/cascade/1\x1f", "/cascade/1\x7f", "/cascade/1\r\n", "\x00/cascade/1"} {
		if isSafePushTargetURL(bad) {
			t.Errorf("isSafePushTargetURL(%q) = true, want false", bad)
		}
	}
	for _, good := range []string{"/cascade/1", "multigravity://cascade/1?action=review", "antigravity://cascade/1"} {
		if !isSafePushTargetURL(good) {
			t.Errorf("isSafePushTargetURL(%q) = false, want true", good)
		}
	}
}
