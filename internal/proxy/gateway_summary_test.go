package proxy

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/cockpit"
	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/testutil"
)

func TestGatewayStatusIncludesIdentityAndSummary(t *testing.T) {
	insp := inspector.NewInspector(10 * time.Second)
	p := NewProxy(insp)
	p.SetGatewayIdentity("gw_0123456789abcdef", "Mac-mini")

	// Seed a warm trajectories snapshot for active port 12345 so handleStatus computes summary with zero network I/O.
	p.mu.Lock()
	p.activePort = 12345
	p.activeToken = "tok"
	p.mu.Unlock()

	raw := []byte(`{
		"trajectorySummaries": {
			"c-action": {"status":"CASCADE_RUN_STATUS_RUNNING","needsInput":true,"stepCount":4,"summary":"Approve cmd"},
			"c-run": {"status":"CASCADE_RUN_STATUS_RUNNING","stepCount":2,"summary":"Building"},
			"c-unread": {"status":"CASCADE_RUN_STATUS_IDLE","stepCount":3,"summary":"Finished","annotations":{"markedAsUnread":true}},
			"c-unread-ts": {"status":"CASCADE_RUN_STATUS_IDLE","stepCount":3,"summary":"Updated","lastModifiedTime":"2026-11-25T10:00:00Z","annotations":{"lastUserViewTime":"2026-11-25T09:00:00Z"}},
			"c-read": {"status":"CASCADE_RUN_STATUS_IDLE","stepCount":3,"summary":"Read","lastModifiedTime":"2026-11-25T08:00:00Z","annotations":{"lastUserViewTime":"2026-11-25T09:00:00Z"}},
			"c-arch": {"status":"CASCADE_RUN_STATUS_IDLE","stepCount":3,"summary":"Archived","annotations":{"archived":true,"markedAsUnread":true}}
		}
	}`)
	p.allTrajectories.mu.Lock()
	p.allTrajectories.port = 12345
	p.allTrajectories.token = "tok"
	p.allTrajectories.body = raw
	p.allTrajectories.fetchedAt = time.Now()
	p.allTrajectories.mu.Unlock()

	sum := p.computeGatewaySummary(t.Context(), false)
	if sum == nil {
		t.Fatal("expected non-nil GatewaySummary")
	}
	if sum.ActionCount != 1 {
		t.Errorf("expected ActionCount=1, got %d", sum.ActionCount)
	}
	if sum.RunningCount != 1 {
		t.Errorf("expected RunningCount=1, got %d", sum.RunningCount)
	}
	if sum.UnreadCount != 2 {
		t.Errorf("expected UnreadCount=2, got %d", sum.UnreadCount)
	}
	if sum.TotalActive != 5 {
		t.Errorf("expected TotalActive=5 (excluding archived), got %d", sum.TotalActive)
	}

	req := httptest.NewRequest(http.MethodGet, "/gateway/status", nil)
	rr := httptest.NewRecorder()
	p.handleStatus(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
	var st GatewayStatus
	if err := json.Unmarshal(rr.Body.Bytes(), &st); err != nil {
		t.Fatalf("unmarshal GatewayStatus: %v", err)
	}
	if st.GatewayID != "gw_0123456789abcdef" || st.GatewayName != "Mac-mini" {
		t.Errorf("unexpected gateway identity: id=%q name=%q", st.GatewayID, st.GatewayName)
	}
	if st.Summary != nil {
		t.Errorf("expected nil summary on plain /gateway/status without summary=1, got %+v", st.Summary)
	}
}

func TestGatewayStatusWithoutSummarySkipsComputeSummaryAndSQLite(t *testing.T) {
	testutil.TempHome(t)
	resetHierarchyStoreForTest(t)

	var sqliteCalls atomic.Int32
	origReader := readConversationSummariesPureGo
	readConversationSummariesPureGo = func(string) ([]cockpit.PureConversationSummaryRow, error) {
		sqliteCalls.Add(1)
		return nil, nil
	}
	t.Cleanup(func() { readConversationSummariesPureGo = origReader })

	p := NewProxy(&stubDiscoverer{info: &inspector.InstanceInfo{
		PID:          1002,
		Port:         12345,
		CSRFToken:    "tok",
		DiscoveredAt: time.Now(),
		IsHealthy:    true,
	}})
	p.mu.Lock()
	p.activePort = 12345
	p.activeToken = "tok"
	p.mu.Unlock()

	p.allTrajectories.mu.Lock()
	p.allTrajectories.port = 12345
	p.allTrajectories.token = "tok"
	p.allTrajectories.body = []byte(`{"trajectorySummaries":{"c-plain":{"status":"CASCADE_RUN_STATUS_RUNNING","stepCount":2,"summary":"Busy"},"c-action":{"status":"CASCADE_RUN_STATUS_RUNNING","needsInput":true,"stepCount":4,"summary":"Approve"}}}`)
	p.allTrajectories.fetchedAt = time.Now()
	p.allTrajectories.mu.Unlock()

	rec := httptest.NewRecorder()
	p.handleStatus(rec, httptest.NewRequest(http.MethodGet, "/gateway/status", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /gateway/status = %d", rec.Code)
	}
	var st GatewayStatus
	if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if st.Status != "connected" {
		t.Fatalf("expected connected status, got %q", st.Status)
	}
	if st.Summary != nil {
		t.Fatalf("expected nil summary without ?summary=1, got %+v", st.Summary)
	}
	if sqliteCalls.Load() != 0 {
		t.Fatalf("plain /gateway/status must not invoke SQLite hierarchy scans, got %d calls", sqliteCalls.Load())
	}

	// Explicit ?summary=1 MUST still compute and return GatewaySummary.
	recSum := httptest.NewRecorder()
	p.handleStatus(recSum, httptest.NewRequest(http.MethodGet, "/gateway/status?summary=1", nil))
	if recSum.Code != http.StatusOK {
		t.Fatalf("GET /gateway/status?summary=1 = %d", recSum.Code)
	}
	var stSum GatewayStatus
	if err := json.Unmarshal(recSum.Body.Bytes(), &stSum); err != nil {
		t.Fatalf("unmarshal(?summary=1): %v", err)
	}
	if stSum.Summary == nil || stSum.Summary.TotalActive != 2 || stSum.Summary.ActionCount != 1 || stSum.Summary.RunningCount != 1 {
		t.Fatalf("expected populated summary on ?summary=1, got %+v", stSum.Summary)
	}
}
