package tunnel

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"antigravity-mobile/internal/config"
)

func TestCloudflareTunnel_ProbeOutsideLockAndStderrPipeDrain(t *testing.T) {
	// 1. Verify ProbeEdge runs outside t.mu so PublicURL/Subdomain/Stop never block on slow network probes.
	probeStarted := make(chan struct{})
	probeCanceled := make(chan struct{})

	origProbe := probeEdgeFn
	probeEdgeFn = func(ctx context.Context, _ edgeResolver, _ edgeDialer) EdgeProbe {
		close(probeStarted)
		<-ctx.Done()
		close(probeCanceled)
		return EdgeProbe{Chosen: "4"}
	}
	t.Cleanup(func() { probeEdgeFn = origProbe })

	tun := NewCloudflareTunnel(&CFTunnelResult{
		URL:       "https://demo.example.com",
		Subdomain: "demo",
		Token:     "test-token",
	}, &config.CloudflareConfig{
		EdgeProbe:     true,
		EdgeIPVersion: "auto",
	})

	startDone := make(chan error, 1)
	go func() {
		startDone <- tun.Start(context.Background(), "/nonexistent/cloudflared")
	}()

	select {
	case <-probeStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for ProbeEdge to start")
	}

	// While ProbeEdge is blocked, PublicURL() and Subdomain() must NOT block on t.mu!
	urlCh := make(chan string, 1)
	go func() {
		urlCh <- tun.PublicURL() + "|" + tun.Subdomain()
	}()
	select {
	case got := <-urlCh:
		if got != "https://demo.example.com|demo" {
			t.Fatalf("unexpected url|subdomain while probing: %q", got)
		}
	case <-time.After(500 * time.Millisecond):
		t.Fatal("PublicURL/Subdomain blocked on t.mu during ProbeEdge")
	}

	// Stop() must cancel the in-flight probe cleanly without deadlock.
	tun.Stop()
	select {
	case <-probeCanceled:
	case <-time.After(2 * time.Second):
		t.Fatal("Stop() failed to cancel in-flight ProbeEdge")
	}
	select {
	case err := <-startDone:
		if err == nil {
			t.Fatal("expected Start to return cancellation error after Stop during ProbeEdge")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Start did not return after Stop during ProbeEdge")
	}

	// 2. Verify io.Pipe stderr reader drains final output cleanly after cmd.Wait() with zero race.
	if runtime.GOOS == "windows" {
		return
	}
	fakeBin := filepath.Join(t.TempDir(), "fake-cloudflared")
	script := "#!/bin/sh\necho 'INF Registered tunnel connection connIndex=0 event=0 ip=198.41.192.7 location=sjc01 protocol=quic' >&2\nsleep 0.05\n"
	if err := os.WriteFile(fakeBin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	tun2 := NewCloudflareTunnel(&CFTunnelResult{
		URL:       "https://demo2.example.com",
		Subdomain: "demo2",
		Token:     "test-token-2",
	}, &config.CloudflareConfig{
		EdgeProbe:     false,
		EdgeIPVersion: "4",
	})
	if err := tun2.Start(context.Background(), fakeBin); err != nil {
		t.Fatalf("tun2.Start: %v", err)
	}

	// Wait until the short-lived fake binary exits and supervise drains stderrDone.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		locs := tun2.Locations()
		if len(locs) == 1 && locs[0] == "sjc01" {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	tun2.Stop()

	locs := tun2.Locations()
	if len(locs) != 1 || locs[0] != "sjc01" {
		t.Fatalf("expected stderr io.Pipe to capture location 'sjc01' without cmd.Wait race, got %v", locs)
	}
}
