package notifier

import (
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/proxy"
)

// TestWatcherWaitingForBackgroundTransitionResetsIdleSince verifies that transitioning
// waitingForBackground from true -> false resets prev.idleSince to now even when a stale
// non-zero idleSince was previously recorded (preventing premature auto-compact).
func TestWatcherWaitingForBackgroundTransitionResetsIdleSince(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	mockUpstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories") {
			_, _ = w.Write([]byte(`{
				"trajectorySummaries": {
					"cas_bg_idle": {
						"summary": "Background task transition session",
						"status": "CASCADE_RUN_STATUS_IDLE",
						"stepCount": 4,
						"lastModifiedTime": "2026-12-22T00:00:00Z"
					}
				}
			}`))
			return
		}
		if strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory") {
			_, _ = w.Write([]byte(`{
				"status": "CASCADE_RUN_STATUS_IDLE",
				"trajectory": {
					"trajectoryId": "cas_bg_idle",
					"cascadeId": "cas_bg_idle",
					"steps": [
						{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE"},
						{"type": "CORTEX_STEP_TYPE_PLANNER_RESPONSE", "status": "CORTEX_STEP_STATUS_DONE", "plannerResponse": {"response": "Background task finished."}}
					]
				}
			}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer mockUpstream.Close()

	port := mockUpstream.Listener.Addr().(*net.TCPAddr).Port
	p := proxy.NewProxy(inspector.NewInspector(10 * time.Second))
	p.SetTestUpstream(port, "test-token")

	sender := &mockSender{}
	notif := NewNotifierWithSender(config.NotificationConfig{Enabled: true}, sender)
	w := NewWatcher(p, notif)

	staleIdle := time.Now().Add(-2 * time.Hour)
	w.mu.Lock()
	w.hasInitialSync = true
	w.knownSessions["cas_bg_idle"] = &sessionTrackingState{
		lastStatus:           "CASCADE_RUN_STATUS_IDLE",
		lastSteps:            4,
		title:                "Background task transition session",
		lastUpdated:          staleIdle,
		waitingForBackground: true,
		waitingBgSince:       time.Now().Add(-5 * time.Second),
		idleSince:            staleIdle,
	}
	w.mu.Unlock()

	before := time.Now()
	w.scanOnce()

	w.mu.RLock()
	st := w.knownSessions["cas_bg_idle"]
	gotWaitingBg := st.waitingForBackground
	gotIdleSince := st.idleSince
	w.mu.RUnlock()

	if gotWaitingBg {
		t.Fatalf("expected waitingForBackground to clear after background task completed")
	}
	if gotIdleSince.Before(before) {
		t.Fatalf("expected idleSince to reset to >= %v on waitingForBackground true->false transition, got stale %v", before, gotIdleSince)
	}
}
