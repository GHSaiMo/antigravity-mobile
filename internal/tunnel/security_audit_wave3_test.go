package tunnel

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"antigravity-mobile/internal/config"
)

func TestCloudflareTunnelSupervise_RefreshRequestsCloudflareCapabilityAndStopsOn410(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("MULTIGRAVITY_DATA_DIR", filepath.Join(home, ".multigravity"))

	var mu sync.Mutex
	var gotCaps []string
	var calls int

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Capabilities []string `json:"capabilities"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		gotCaps = append([]string(nil), body.Capabilities...)
		calls++
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusGone)
		_, _ = w.Write([]byte(`{"error":"cloudflare_tunnel_deprecated"}`))
	}))
	t.Cleanup(srv.Close)

	origResult := &CFTunnelResult{
		Success: true,
		Mode:    ModeCloudflare,
		URL:     "https://old.example.com",
		Token:   "old-cf-token",
	}
	tun := &CloudflareTunnel{
		cfg: &config.CloudflareConfig{
			Enabled:   true,
			WorkerURL: srv.URL,
		},
		result:       origResult,
		needsRefresh: true,
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	done := make(chan struct{})
	go func() {
		tun.supervise(ctx, "")
		close(done)
	}()

	select {
	case <-done:
	case <-ctx.Done():
		t.Fatal("CloudflareTunnel.supervise() did not stop on HTTP 410 cloudflare_tunnel_deprecated")
	}

	mu.Lock()
	c := calls
	caps := gotCaps
	mu.Unlock()

	if c != 1 {
		t.Fatalf("expected exactly 1 refresh attempt before stopping on 410, got %d", c)
	}
	if len(caps) != 1 || caps[0] != ModeCloudflare {
		t.Fatalf("supervise refresh sent capabilities = %v, want [%q]", caps, ModeCloudflare)
	}
	tun.mu.Lock()
	stillNeedsRefresh := tun.needsRefresh
	curRes := tun.result
	tun.mu.Unlock()
	if stillNeedsRefresh {
		t.Fatal("expected needsRefresh to be cleared after HTTP 410")
	}
	if curRes != origResult {
		t.Fatal("expected existing tunnel result to remain untouched after HTTP 410")
	}
}

func TestCloudflareTunnelSupervise_RejectsIncompatibleRelayV1OnRefresh(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("MULTIGRAVITY_DATA_DIR", filepath.Join(home, ".multigravity"))

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"success":true,"mode":"relay_v1","url":"https://r-deadbeef.tw2.multigravity.app","subdomain":"r-deadbeef.tw2.multigravity.app","token":"mgyr1.fake.sig","relay_endpoint":"wss://ctl.tw2.multigravity.app/_mgy_tunnel"}`))
		// Cancel context right after responding so supervise exits after inspecting the incompatible response.
		go func() {
			time.Sleep(50 * time.Millisecond)
			cancel()
		}()
	}))
	t.Cleanup(srv.Close)

	origResult := &CFTunnelResult{
		Success: true,
		Mode:    ModeCloudflare,
		URL:     "https://old.example.com",
		Token:   "old-cf-token",
	}
	tun := &CloudflareTunnel{
		cfg: &config.CloudflareConfig{
			Enabled:   true,
			WorkerURL: srv.URL,
		},
		result:       origResult,
		needsRefresh: true,
	}

	done := make(chan struct{})
	go func() {
		tun.supervise(ctx, "")
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(4 * time.Second):
		t.Fatal("supervise did not exit after context cancellation")
	}

	tun.mu.Lock()
	curRes := tun.result
	tun.mu.Unlock()
	if curRes != origResult {
		t.Fatalf("supervise must NOT overwrite cloudflared token with relay_v1 response, got %+v", curRes)
	}
}
