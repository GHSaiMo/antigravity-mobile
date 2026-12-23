package pushrelay

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestPushRelayTokenThrottleSHA256CaseInsensitiveAndProxyTrust(t *testing.T) {
	// 1. Token throttle key uses full SHA-256: same prefix/suffix with different middle must NOT collide.
	tokA := strings.Repeat("a", 16) + strings.Repeat("1", 40) + strings.Repeat("b", 8)
	tokB := strings.Repeat("a", 16) + strings.Repeat("2", 40) + strings.Repeat("b", 8)
	if tokenThrottleKey("bg", tokA) == tokenThrottleKey("bg", tokB) {
		t.Fatalf("tokenThrottleKey collided for distinct tokens sharing prefix and suffix")
	}

	// 2. isTrustedProxyPeer rejects loopback/private IPs unless explicitly configured in TrustedProxyCIDRs.
	srvDefault, err := NewServer(Config{})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	if srvDefault.isTrustedProxyPeer("127.0.0.1:40000") {
		t.Fatalf("loopback must NOT be implicitly trusted for CF-Connecting-IP")
	}
	if srvDefault.isTrustedProxyPeer("10.0.0.5:40000") {
		t.Fatalf("private LAN IP must NOT be implicitly trusted for CF-Connecting-IP")
	}
	if !srvDefault.isTrustedProxyPeer("173.245.48.10:443") {
		t.Fatalf("default Cloudflare CIDR should remain trusted")
	}

	_, customCIDR, _ := net.ParseCIDR("10.0.0.0/24")
	srvCustom, err := NewServer(Config{TrustedProxyCIDRs: []*net.IPNet{customCIDR}})
	if err != nil {
		t.Fatalf("NewServer custom: %v", err)
	}
	if !srvCustom.isTrustedProxyPeer("10.0.0.5:40000") {
		t.Fatalf("explicitly configured TrustedProxyCIDRs should be trusted")
	}

	// 3. Uppercase and lowercase APNs hex tokens normalize to lowercase and share throttle state.
	_, p8PEM := generateTestP8Key(t)
	var apnsCalls atomic.Int32
	var lastCollapseMu sync.Mutex
	var lastCollapseID string
	mockAPNs := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		apnsCalls.Add(1)
		lastCollapseMu.Lock()
		lastCollapseID = r.Header.Get("apns-collapse-id")
		lastCollapseMu.Unlock()
		w.WriteHeader(http.StatusOK)
	}))
	defer mockAPNs.Close()

	fakeNow := time.Unix(1_800_000_000, 0)
	srv, err := NewServer(Config{
		NowFunc: func() time.Time { return fakeNow },
		APNs: APNsConfig{
			PrivateKeyPEM:  p8PEM,
			KeyID:          "KEY1234567",
			TeamID:         "TEAM123456",
			BundleID:       "com.ghsaimo.antigravity",
			ProdBaseURL:    mockAPNs.URL,
			SandboxBaseURL: mockAPNs.URL,
		},
	})
	if err != nil {
		t.Fatalf("NewServer apns: %v", err)
	}

	lowerTok := strings.Repeat("ab", 32)
	upperTok := strings.ToUpper(lowerTok)
	post := func(path string, body map[string]any) *httptest.ResponseRecorder {
		b, _ := json.Marshal(body)
		req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(b))
		req.RemoteAddr = "198.51.100.50:12345"
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		return rec
	}

	r1 := post("/v1/push/background", map[string]any{"device_token": lowerTok, "action": "dismiss_approval", "cascade_id": "c1"})
	r2 := post("/v1/push/background", map[string]any{"device_token": upperTok, "action": "dismiss_approval", "cascade_id": "c1"})
	if r1.Code != http.StatusOK || r2.Code != http.StatusOK {
		t.Fatalf("expected 200s, got %d / %d", r1.Code, r2.Code)
	}
	if apnsCalls.Load() != 1 {
		t.Fatalf("expected mixed-case duplicate APNs token to coalesce to 1 upstream call, got %d", apnsCalls.Load())
	}

	// 4. Control-char / CRLF / oversized (>256B) collapse_id rejected with 400 across alert, background, and live-activity.
	for _, badCID := range []string{"bad\r\nid", "bad\nid", "bad\x00id", strings.Repeat("x", 257)} {
		if rec := post("/v1/push/alert", map[string]any{"device_token": lowerTok, "title": "T", "body": "B", "collapse_id": badCID}); rec.Code != http.StatusBadRequest {
			t.Fatalf("alert bad collapse_id %q: expected 400, got %d", badCID, rec.Code)
		}
		if rec := post("/v1/push/background", map[string]any{"device_token": lowerTok, "action": "dismiss_approval", "collapse_id": badCID}); rec.Code != http.StatusBadRequest {
			t.Fatalf("background bad collapse_id %q: expected 400, got %d", badCID, rec.Code)
		}
		if rec := post("/v1/push/live-activity", map[string]any{"push_token": lowerTok, "event": "update", "collapse_id": badCID, "content_state": map[string]any{"status": "RUNNING"}}); rec.Code != http.StatusBadRequest {
			t.Fatalf("live-activity bad collapse_id %q: expected 400, got %d", badCID, rec.Code)
		}
	}

	// 5. Benign legacy printable collapse_id (e.g. <=v1.3.8 slash/space/>64B) is deterministically normalized to norm-<32hex>.
	legacyTok := strings.Repeat("cd", 32)
	for _, legacyCID := range []string{"la-projects/foo/locations/us/sessions/1", "bad id with space", strings.Repeat("x", 65)} {
		want, ok := normalizeAPNsCollapseID(legacyCID)
		if !ok || !strings.HasPrefix(want, "norm-") || !safeCollapseKeyRe.MatchString(want) {
			t.Fatalf("normalizeAPNsCollapseID(%q) = (%q, %v), want safe norm-<32hex>", legacyCID, want, ok)
		}
		rec := post("/v1/push/live-activity", map[string]any{
			"push_token":    legacyTok,
			"event":         "end",
			"collapse_id":   legacyCID,
			"content_state": map[string]any{"status": "IDLE"},
		})
		if rec.Code != http.StatusOK {
			t.Fatalf("live-activity legacy collapse_id %q: expected 200, got %d (%s)", legacyCID, rec.Code, rec.Body.String())
		}
		lastCollapseMu.Lock()
		gotHdr := lastCollapseID
		lastCollapseMu.Unlock()
		if gotHdr != want {
			t.Fatalf("live-activity legacy collapse_id %q: header = %q, want %q", legacyCID, gotHdr, want)
		}
	}
}

func TestFCMTokenCacheTTLAndConcurrentRefreshCoalescing(t *testing.T) {
	if got := computeFCMTokenCacheTTL(300); got != 250*time.Second {
		t.Fatalf("computeFCMTokenCacheTTL(300) = %v, want 250s", got)
	}
	if got := computeFCMTokenCacheTTL(10); got != 30*time.Second {
		t.Fatalf("computeFCMTokenCacheTTL(10) = %v, want 30s", got)
	}
	if got := computeFCMTokenCacheTTL(3600); got != 50*time.Minute {
		t.Fatalf("computeFCMTokenCacheTTL(3600) = %v, want 50m", got)
	}

	var oauthCalls atomic.Int32
	oauthSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := oauthCalls.Add(1)
		time.Sleep(60 * time.Millisecond)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token": "ya29.coalesced-" + string(rune('0'+n)),
			"expires_in":   300,
		})
	}))
	defer oauthSrv.Close()

	_, saJSON := generateTestServiceAccount(t, oauthSrv.URL)
	f, err := newFCMDispatcher(FCMConfig{ServiceAccountJSON: saJSON, TokenURL: oauthSrv.URL}, oauthSrv.Client(), nil)
	if err != nil {
		t.Fatalf("newFCMDispatcher: %v", err)
	}

	// Launch 8 concurrent getAccessToken calls -> singleflight coalesces to exactly 1 OAuth call.
	var wg sync.WaitGroup
	tokens := make([]string, 8)
	errs := make([]error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			tokens[idx], errs[idx] = f.getAccessToken(context.Background(), "")
		}(i)
	}
	wg.Wait()

	if oauthCalls.Load() != 1 {
		t.Fatalf("expected 1 coalesced OAuth refresh call, got %d", oauthCalls.Load())
	}
	for i := 0; i < 8; i++ {
		if errs[i] != nil || tokens[i] != "ya29.coalesced-1" {
			t.Fatalf("caller %d got token=%q err=%v", i, tokens[i], errs[i])
		}
	}
}
