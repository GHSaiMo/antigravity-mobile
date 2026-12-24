package main

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/tunnel"
)

type stubTunnelProvider struct {
	mode   string
	onStop func()
	stops  atomic.Int32
}

func (p *stubTunnelProvider) Start(context.Context) error { return nil }
func (p *stubTunnelProvider) Stop() {
	p.stops.Add(1)
	if p.onStop != nil {
		p.onStop()
	}
}
func (p *stubTunnelProvider) PublicURL() string { return "https://example.test" }
func (p *stubTunnelProvider) Subdomain() string { return "example.test" }
func (p *stubTunnelProvider) Mode() string      { return p.mode }

func TestGatewayTunnelStateReplaceSecondaryStopsOldOutsideLock(t *testing.T) {
	ts := &gatewayTunnelState{}
	oldProv := &stubTunnelProvider{
		mode: tunnel.ModeCloudflare,
		onStop: func() {
			// Acquiring ts.mu inside Stop() would deadlock if replaceSecondary held ts.mu
			// across prev.Stop().
			ts.mu.Lock()
			_ = ts.secondary
			ts.mu.Unlock()
		},
	}
	newProv := &stubTunnelProvider{mode: tunnel.ModeCloudflare}
	ts.secondary = oldProv

	done := make(chan bool, 1)
	go func() {
		done <- ts.replaceSecondary(context.Background(), newProv)
	}()

	select {
	case ok := <-done:
		if !ok {
			t.Fatalf("expected replaceSecondary to succeed")
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("replaceSecondary deadlocked while stopping previous secondary provider")
	}

	if oldProv.stops.Load() != 1 {
		t.Fatalf("old secondary Stop() count = %d, want 1", oldProv.stops.Load())
	}
	if ts.secondary != newProv {
		t.Fatalf("expected secondary to be replaced with newProv")
	}

	// Cancelled context stops incoming provider without replacing current secondary.
	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	lateProv := &stubTunnelProvider{mode: tunnel.ModeCloudflare}
	if ts.replaceSecondary(canceledCtx, lateProv) {
		t.Fatalf("expected replaceSecondary to return false for cancelled context")
	}
	if lateProv.stops.Load() != 1 {
		t.Fatalf("lateProv Stop() count = %d, want 1", lateProv.stops.Load())
	}
	if ts.secondary != newProv {
		t.Fatalf("secondary should remain unchanged when context is cancelled")
	}
}

func TestCFRetireCoordinatorRetriesAfterDrainWindowAbort(t *testing.T) {
	coord := &cfRetireCoordinator{delay: 15 * time.Millisecond}

	var hasLegacy atomic.Bool
	hasLegacy.Store(true)

	var retireCount atomic.Int32
	if !coord.Trigger(context.Background(), "first", hasLegacy.Load, func(string) bool {
		retireCount.Add(1)
		return true
	}) {
		t.Fatalf("expected first Trigger to schedule")
	}

	// Wait for the first attempt to finish and abort because hasLegacy is still true.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		coord.mu.Lock()
		inFlight := coord.inFlight
		coord.mu.Unlock()
		if !inFlight {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if coord.Retired() || retireCount.Load() != 0 {
		t.Fatalf("expected aborted retirement when legacy devices remain: retired=%v count=%d", coord.Retired(), retireCount.Load())
	}

	// Once legacy devices are gone, a subsequent Trigger must succeed instead of being
	// permanently blocked by a spent sync.Once.
	hasLegacy.Store(false)
	retiredCh := make(chan string, 1)
	if !coord.Trigger(context.Background(), "second", hasLegacy.Load, func(reason string) bool {
		retireCount.Add(1)
		retiredCh <- reason
		return true
	}) {
		t.Fatalf("expected second Trigger to schedule after earlier abort")
	}

	select {
	case gotReason := <-retiredCh:
		if gotReason != "second" {
			t.Fatalf("retire reason = %q, want second", gotReason)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for retry retirement")
	}

	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if coord.Retired() {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if !coord.Retired() || retireCount.Load() != 1 {
		t.Fatalf("expected single completed retirement: retired=%v count=%d", coord.Retired(), retireCount.Load())
	}

	// Once retired, further triggers are no-ops.
	if coord.Trigger(context.Background(), "third", hasLegacy.Load, func(string) bool {
		retireCount.Add(1)
		return true
	}) {
		t.Fatalf("expected Trigger to return false once retired")
	}
}
