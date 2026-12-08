package main

import (
	"bytes"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/cockpit"
	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/proxy"
	"antigravity-mobile/internal/testutil"
	"antigravity-mobile/web"
)

func TestFetchLiveQuotaAndPanelSnapshot_SingleflightTTLAndInvalidate(t *testing.T) {
	testutil.TempHome(t)
	t.Setenv("MULTIGRAVITY_DATA_DIR", "")
	t.Setenv("COCKPIT_DATA_DIR", "")
	cockpit.InvalidateQuotaCache()
	t.Cleanup(cockpit.InvalidateQuotaCache)

	var statusHits atomic.Int32
	gate := make(chan struct{})
	firstEntered := make(chan struct{})
	var firstOnce sync.Once

	mockLS := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetUserStatus"):
			hit := statusHits.Add(1)
			if hit == 1 {
				firstOnce.Do(func() { close(firstEntered) })
				<-gate
			}
			_, _ = w.Write([]byte(`{
				"userStatus": {
					"name": "SF User",
					"email": "sf@example.com",
					"userTier": {"name": "Google AI Pro"}
				}
			}`))
		case strings.HasSuffix(r.URL.Path, "/RetrieveUserQuotaSummary"):
			_, _ = w.Write([]byte(`{
				"response": {
					"groups": [{
						"displayName": "Gemini",
						"buckets": [
							{"bucketId": "gemini_5h", "remainingFraction": 0.80, "resetTime": "2026-12-09T00:00:00Z"}
						]
					}]
				}
			}`))
		case strings.HasSuffix(r.URL.Path, "/HasAuthToken"):
			_, _ = w.Write([]byte(`{}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer mockLS.Close()

	port := mockLS.Listener.Addr().(*net.TCPAddr).Port
	p := proxy.NewProxy(inspector.NewInspector(10 * time.Second))
	p.SetTestUpstream(port, "csrf-sf")

	// 1. 8 concurrent callers coalesce into a single upstream GetUserStatus RPC.
	const callers = 8
	var wg sync.WaitGroup
	wg.Add(callers)
	errs := make([]error, callers)
	emails := make([]string, callers)
	for i := 0; i < callers; i++ {
		go func(idx int) {
			defer wg.Done()
			resp, email, hasLive, err := fetchQuotaPanelSnapshot(p, false)
			errs[idx] = err
			emails[idx] = email
			if err == nil && (!hasLive || resp == nil || resp.CurrentAccount == nil) {
				t.Errorf("caller %d got invalid snapshot: hasLive=%v resp=%+v", idx, hasLive, resp)
			}
		}(i)
	}
	<-firstEntered
	time.Sleep(25 * time.Millisecond)
	close(gate)
	wg.Wait()

	for i, err := range errs {
		if err != nil {
			t.Fatalf("caller %d error: %v", i, err)
		}
		if emails[i] != "sf@example.com" {
			t.Fatalf("caller %d email=%q, want sf@example.com", i, emails[i])
		}
	}
	if got := statusHits.Load(); got != 1 {
		t.Fatalf("expected singleflight to trigger 1 upstream GetUserStatus call, got %d", got)
	}

	// 2. Immediate follow-up call within 2.5s TTL hits cache (still 1 upstream call).
	resp2, email2, hasLive2, err := fetchQuotaPanelSnapshot(p, false)
	if err != nil || !hasLive2 || email2 != "sf@example.com" || resp2 == nil {
		t.Fatalf("cached follow-up failed: resp=%+v email=%q hasLive=%v err=%v", resp2, email2, hasLive2, err)
	}
	if got := statusHits.Load(); got != 1 {
		t.Fatalf("expected TTL cache hit without upstream probe, got %d calls", got)
	}

	// 3. cockpit.InvalidateQuotaCache() immediately invalidates both caches -> next call probes upstream (2nd call).
	cockpit.InvalidateQuotaCache()
	_, _, _, err = fetchQuotaPanelSnapshot(p, false)
	if err != nil {
		t.Fatalf("post-invalidate fetch failed: %v", err)
	}
	if got := statusHits.Load(); got != 2 {
		t.Fatalf("expected InvalidateQuotaCache to trigger fresh upstream probe (2 calls), got %d", got)
	}
}

func TestControlEndpoints_BodyCap64KiB(t *testing.T) {
	testutil.TempHome(t)
	tmpDir := t.TempDir()
	authStore, err := auth.NewAuthStore(filepath.Join(tmpDir, "auth.json"))
	if err != nil {
		t.Fatalf("NewAuthStore: %v", err)
	}
	t.Cleanup(authStore.Close)

	const rawToken = "tok_phase1_body_cap_test"
	if err := authStore.AddDevice(auth.PairedDevice{
		DeviceID:   "dev-body-cap",
		DeviceName: "Test Phone",
		Platform:   "ios",
		TokenHash:  auth.HashToken(rawToken),
		CreatedAt:  time.Now(),
	}); err != nil {
		t.Fatalf("AddDevice: %v", err)
	}

	pm := auth.NewPairingManager()
	authHandler := auth.NewAuthHandler(authStore, pm, "127.0.0.1", 58900, false)
	t.Cleanup(authHandler.Close)
	insp := inspector.NewInspector(10 * time.Second)
	p := proxy.NewProxy(insp)
	router := buildRouter(authStore, authHandler, p, insp, time.Now(), web.Handler(), auth.AuthPolicy{})

	// Build a valid JSON object larger than 64 KiB; io.LimitReader(r.Body, 64*1024)
	// truncates it mid-JSON so decoding rejects it with 400 Bad Request.
	oversized := `{"pad":"` + strings.Repeat("A", 70*1024) + `","account_id":"acc1","token":"tok1"}`

	endpoints := []string{
		"/api/v1/device/push-token",
		"/api/v1/push/preferences",
		"/api/v1/cockpit/switch",
	}
	for _, ep := range endpoints {
		req := httptest.NewRequest(http.MethodPost, ep, bytes.NewBufferString(oversized))
		req.RemoteAddr = "127.0.0.1:43210"
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+rawToken)
		rr := httptest.NewRecorder()
		router.ServeHTTP(rr, req)
		if rr.Code != http.StatusBadRequest {
			t.Errorf("POST %s with >64KiB body returned %d, want 400 (body=%s)", ep, rr.Code, rr.Body.String())
		}
	}
}
