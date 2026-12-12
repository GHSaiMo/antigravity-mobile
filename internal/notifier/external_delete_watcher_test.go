package notifier

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/proxy"
)

type captureDismissSender struct {
	mu      sync.Mutex
	dismiss []string
}

func (s *captureDismissSender) Send(_ context.Context, p PushPayload) error {
	if p.Action == "dismiss_approval" {
		s.mu.Lock()
		s.dismiss = append(s.dismiss, p.CascadeID)
		s.mu.Unlock()
	}
	return nil
}

func (s *captureDismissSender) count(cid string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, id := range s.dismiss {
		if id == cid {
			n++
		}
	}
	return n
}

func TestWatcher_ExternalEvictionImmediatelyDismissesApprovalAndSkipsDeferredVerifier(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", t.TempDir())

	const ghostID = "66666666-2222-4333-8444-555555555551"
	proxy.ClearExternallyEvictedCascade(ghostID)
	t.Cleanup(func() { proxy.ClearExternallyEvictedCascade(ghostID) })

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"trajectorySummaries": map[string]interface{}{},
			})
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"),
			strings.HasSuffix(r.URL.Path, "/LoadTrajectory"):
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"code":"not_found","message":"cascade not found"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	port := srv.Listener.Addr().(*net.TCPAddr).Port
	insp := inspector.NewInspector(5 * time.Second)
	p := proxy.NewProxy(insp)
	p.SetTestUpstream(port, "tok")

	sender := &captureDismissSender{}
	n := NewNotifierWithSender(config.NotificationConfig{Enabled: true}, sender)
	w := NewWatcher(p, n)

	// 1. Deferred approval verifier must return false (NOT fail-open) when upstream confirms NotFound.
	n.mu.RLock()
	verifier := n.approvalVerifier
	n.mu.RUnlock()
	if verifier == nil {
		t.Fatalf("expected NewWatcher to install approvalPendingVerifier")
	}
	stillPending, _ := verifier(ghostID, "pi:3:run_command")
	if stillPending {
		t.Fatalf("expected deferred approval verifier to return false for confirmed not_found cascade")
	}

	// 2. scanOnce must immediately drop externally evicted ghost from knownSessions and send dismiss_approval
	//    on the very first scan (without waiting 3 retry ticks).
	proxy.RecordExternallyEvictedCascade(ghostID)
	w.mu.Lock()
	w.hasInitialSync = true
	w.knownSessions[ghostID] = &sessionTrackingState{
		lastStatus:           "CASCADE_RUN_STATUS_IDLE",
		lastSteps:            3,
		title:                "Raft Deleted Task",
		pendingApprovalKey:   "pi:3:run_command",
		pendingApprovalSince: time.Now(),
		lastUpdated:          time.Now(),
	}
	w.mu.Unlock()

	w.scanOnce()

	w.mu.RLock()
	_, stillTracked := w.knownSessions[ghostID]
	w.mu.RUnlock()
	if stillTracked {
		t.Fatalf("expected externally evicted %s removed immediately from watcher knownSessions", ghostID)
	}
	if got := sender.count(ghostID); got != 1 {
		t.Fatalf("expected immediate dismiss_approval push for evicted %s, got count=%d", ghostID, got)
	}
}
