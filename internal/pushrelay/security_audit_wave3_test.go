package pushrelay

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestThrottleStore_IPv6Prefix64Normalization(t *testing.T) {
	if got := normalizeThrottleIP("2001:db8:abcd:0001::1"); got != "2001:db8:abcd:1::/64" {
		t.Fatalf("normalizeThrottleIP(v6 #1) = %q, want 2001:db8:abcd:1::/64", got)
	}
	if got := normalizeThrottleIP("[2001:db8:abcd:1:dead:beef::99]"); got != "2001:db8:abcd:1::/64" {
		t.Fatalf("normalizeThrottleIP(v6 #2) = %q, want 2001:db8:abcd:1::/64", got)
	}
	if got := normalizeThrottleIP("::ffff:203.0.113.9"); got != "203.0.113.9" {
		t.Fatalf("normalizeThrottleIP(v4-mapped) = %q, want 203.0.113.9", got)
	}

	ts := newThrottleStore(nil)
	if !ts.checkIPBucket("2001:db8:abcd:1::1", "fcm", 2) {
		t.Fatal("first request in /64 should be allowed")
	}
	if !ts.checkIPBucket("2001:db8:abcd:1::2", "fcm", 2) {
		t.Fatal("second request from sibling /128 in same /64 should be allowed")
	}
	if ts.checkIPBucket("2001:db8:abcd:1::3", "fcm", 2) {
		t.Fatal("third request from sibling /128 in same /64 must be rate-limited")
	}
	if !ts.checkIPBucket("2001:db8:abcd:2::1", "fcm", 2) {
		t.Fatal("distinct /64 prefix must have its own bucket")
	}
}

func TestServer_FCMSanitizesCollapseKeyBeforeBgSigDedup(t *testing.T) {
	var oauthCalls atomic.Int32
	oauthSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		oauthCalls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"ya29.test-token","expires_in":3600}`))
	}))
	t.Cleanup(oauthSrv.Close)

	var fcmCalls atomic.Int32
	fcmSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fcmCalls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"name":"projects/multigravity-test-proj/messages/1"}`))
	}))
	t.Cleanup(fcmSrv.Close)

	_, p8PEM := generateTestP8Key(t)
	_, saJSON := generateTestServiceAccount(t, oauthSrv.URL)

	srv, err := NewServer(Config{
		NodeName:  "test-node",
		AuthToken: "test-push-secret",
		APNs: APNsConfig{
			PrivateKeyPEM: p8PEM,
			KeyID:         "KEY1234567",
			TeamID:        "TEAM123456",
			BundleID:      "com.ghsaimo.antigravity",
		},
		FCM: FCMConfig{
			ServiceAccountJSON: saJSON,
			TokenURL:           oauthSrv.URL,
			APIBaseURL:         fcmSrv.URL,
		},
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}

	sendSilent := func(collapseKey string) *httptest.ResponseRecorder {
		payload := map[string]any{
			"device_token": "fcm_device_token_1234567890_abcdefghij",
			"silent":       true,
			"collapse_key": collapseKey,
			"data": map[string]string{
				"silent":    "true",
				"action":    "dismiss_approval",
				"cascadeId": "cas_123",
			},
		}
		raw, _ := json.Marshal(payload)
		req := httptest.NewRequest(http.MethodPost, "/v1/push/fcm", bytes.NewReader(raw))
		req.RemoteAddr = "198.51.100.10:1234"
		req.Header.Set("Authorization", "Bearer test-push-secret")
		req.Header.Set("Content-Type", "application/json")
		rr := httptest.NewRecorder()
		srv.ServeHTTP(rr, req)
		return rr
	}

	// Two silent requests with distinct invalid collapse_key values (containing spaces/newlines)
	// sanitize to "" before bgSig computation, so the second request MUST coalesce instead of bypassing throttle.
	rr1 := sendSilent("invalid key one")
	if rr1.Code != http.StatusOK {
		t.Fatalf("first silent FCM status = %d, body=%s, want 200", rr1.Code, rr1.Body.String())
	}
	rr2 := sendSilent("invalid\nkey\ttwo")
	if rr2.Code != http.StatusOK {
		t.Fatalf("second silent FCM status = %d, body=%s, want 200", rr2.Code, rr2.Body.String())
	}
	if fcmCalls.Load() != 1 {
		t.Fatalf("expected second silent FCM with invalid collapse_key to coalesce (1 upstream FCM call), got %d calls", fcmCalls.Load())
	}
}
