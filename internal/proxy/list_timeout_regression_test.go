package proxy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/cockpit"
	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/testutil"
)

func waitFlightIdle[T any](fg *flightGroup[T]) {
	for {
		fg.mu.Lock()
		var done chan struct{}
		for _, c := range fg.calls {
			done = c.done
			break
		}
		fg.mu.Unlock()
		if done == nil {
			return
		}
		<-done
	}
}

func TestGetAllCascadeTrajectories_EnrichmentTimeoutReturns504NotEmpty200(t *testing.T) {
	home := testutil.TempHome(t)
	resetHierarchyStoreForTest(t)

	agDir := filepath.Join(home, ".gemini", "antigravity")
	if err := os.MkdirAll(agDir, 0o700); err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(agDir, "conversation_summaries.db")
	if err := os.WriteFile(dbPath, []byte("stub-db"), 0o600); err != nil {
		t.Fatal(err)
	}

	origBudget := getAllTrajectoriesListBudget
	getAllTrajectoriesListBudget = 45 * time.Millisecond
	t.Cleanup(func() { getAllTrajectoriesListBudget = origBudget })

	origReader := readConversationSummariesPureGo
	unblock := make(chan struct{})
	var unblocked atomic.Bool
	release := func() {
		if unblocked.CompareAndSwap(false, true) {
			close(unblock)
		}
	}
	readConversationSummariesPureGo = func(string) ([]cockpit.PureConversationSummaryRow, error) {
		<-unblock
		return nil, nil
	}

	p := NewProxy(&stubDiscoverer{info: &inspector.InstanceInfo{
		PID:          1010,
		Port:         12345,
		CSRFToken:    "tok-504",
		DiscoveredAt: time.Now(),
		IsHealthy:    true,
	}})
	t.Cleanup(func() {
		release()
		waitFlightIdle(&hierarchyFlights)
		waitFlightIdle(&p.enrichedListFlights)
		readConversationSummariesPureGo = origReader
	})
	p.mu.Lock()
	p.activePort = 12345
	p.activeToken = "tok-504"
	p.mu.Unlock()

	rawBody := []byte(`{"trajectorySummaries":{"c-timeout-1":{"status":"CASCADE_RUN_STATUS_IDLE","stepCount":2,"summary":"Slow DB"}}}`)
	entries, parsed := parseAllTrajectoriesWithEntries(rawBody)
	p.allTrajectories.mu.Lock()
	p.allTrajectories.port = 12345
	p.allTrajectories.token = "tok-504"
	p.allTrajectories.entries = entries
	p.allTrajectories.body = rawBody
	p.allTrajectories.parsed = parsed
	p.allTrajectories.fetchedAt = time.Now()
	p.allTrajectories.mu.Unlock()

	// Client request context remains alive while internal 45ms listCtx expires during enrichment.
	req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader(`{}`))
	rec := httptest.NewRecorder()
	start := time.Now()
	p.handleGetAllCascadeTrajectories(rec, req, 12345, "tok-504")
	elapsed := time.Since(start)
	release()
	waitFlightIdle(&hierarchyFlights)
	waitFlightIdle(&p.enrichedListFlights)

	if elapsed > 500*time.Millisecond {
		t.Fatalf("expected request to finish near listBudget, took %v", elapsed)
	}
	if rec.Code != http.StatusGatewayTimeout {
		t.Fatalf("expected HTTP 504 Gateway Timeout on internal list enrichment timeout (never silent empty 200), got %d body=%q", rec.Code, rec.Body.String())
	}
	var errResp map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &errResp); err != nil {
		t.Fatalf("expected valid JSON error body on 504, got err=%v body=%q", err, rec.Body.String())
	}
	if msg, _ := errResp["error"].(string); strings.TrimSpace(msg) == "" {
		t.Fatalf("expected non-empty error field in 504 JSON body, got %+v", errResp)
	}
}

func TestFetchLocalConversationSummariesForDB_RespectsContextDeadline(t *testing.T) {
	testutil.TempHome(t)
	resetHierarchyStoreForTest(t)

	localStoreMu.Lock()
	cachedSummariesMap = nil
	cachedSummariesAt = time.Time{}
	cachedSummariesStamp = ""
	cachedSummariesDBPath = ""
	clear(cachedSummariesByPath)
	localStoreMu.Unlock()
	t.Cleanup(func() {
		localStoreMu.Lock()
		cachedSummariesMap = nil
		cachedSummariesAt = time.Time{}
		cachedSummariesStamp = ""
		cachedSummariesDBPath = ""
		clear(cachedSummariesByPath)
		localStoreMu.Unlock()
	})

	dbPath := filepath.Join(t.TempDir(), "slow_summaries.db")
	if err := os.WriteFile(dbPath, []byte("stub-db"), 0o600); err != nil {
		t.Fatal(err)
	}

	origReader := readConversationSummariesPureGo
	unblock := make(chan struct{})
	var unblocked atomic.Bool
	release := func() {
		if unblocked.CompareAndSwap(false, true) {
			close(unblock)
		}
	}
	readConversationSummariesPureGo = func(string) ([]cockpit.PureConversationSummaryRow, error) {
		<-unblock
		return nil, fmt.Errorf("slow reader finished")
	}
	t.Cleanup(func() {
		release()
		waitFlightIdle(&summariesFlights)
		readConversationSummariesPureGo = origReader
	})
	t.Setenv("PATH", t.TempDir())

	shortCtx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := FetchLocalConversationSummariesForDB(shortCtx, dbPath)
	elapsed := time.Since(start)
	release()
	waitFlightIdle(&summariesFlights)

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected context.DeadlineExceeded, got %v", err)
	}
	if elapsed > 400*time.Millisecond {
		t.Fatalf("FetchLocalConversationSummariesForDB ignored ctx deadline: took %v", elapsed)
	}
}

func TestSnapshotLocalVisibilityMetaCtx_RespectsContextAndFailureCooldown(t *testing.T) {
	testutil.TempHome(t)
	resetHierarchyStoreForTest(t)

	dbPath := filepath.Join(t.TempDir(), "vis_meta.db")
	if err := os.WriteFile(dbPath, []byte("stub-db"), 0o600); err != nil {
		t.Fatal(err)
	}

	// 1. Respect caller context deadline instead of blocking behind slow pure-Go reader.
	origReader := readConversationSummariesPureGo
	unblock := make(chan struct{})
	var unblocked atomic.Bool
	release := func() {
		if unblocked.CompareAndSwap(false, true) {
			close(unblock)
		}
	}
	readConversationSummariesPureGo = func(string) ([]cockpit.PureConversationSummaryRow, error) {
		<-unblock
		return nil, nil
	}
	t.Cleanup(func() {
		release()
		waitFlightIdle(&hierarchyFlights)
		readConversationSummariesPureGo = origReader
	})

	shortCtx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
	defer cancel()
	start := time.Now()
	_ = snapshotLocalVisibilityMetaCtx(shortCtx, dbPath)
	elapsed := time.Since(start)
	release()
	waitFlightIdle(&hierarchyFlights)
	if elapsed > 400*time.Millisecond {
		t.Fatalf("snapshotLocalVisibilityMetaCtx ignored ctx deadline: took %v", elapsed)
	}

	// 2. Respect hierarchyFailureCooldown when pure-Go reader fails repeatedly.
	resetHierarchyStoreForTest(t)
	hierarchyFailureCooldown = 5 * time.Second
	var failCalls atomic.Int32
	readConversationSummariesPureGo = func(string) ([]cockpit.PureConversationSummaryRow, error) {
		failCalls.Add(1)
		return nil, fmt.Errorf("simulated db read error")
	}

	_ = snapshotLocalVisibilityMetaCtx(context.Background(), dbPath)
	_ = snapshotLocalVisibilityMetaCtx(context.Background(), dbPath)
	if got := failCalls.Load(); got != 1 {
		t.Fatalf("expected failure cooldown to suppress repeated visibility scans (got %d, want 1)", got)
	}
}

func TestHandleDesktopUpdate_BoundsSummaryTimeout(t *testing.T) {
	home := testutil.TempHome(t)
	resetHierarchyStoreForTest(t)

	agDir := filepath.Join(home, ".gemini", "antigravity")
	if err := os.MkdirAll(agDir, 0o700); err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(agDir, "conversation_summaries.db")
	if err := os.WriteFile(dbPath, []byte("stub-db"), 0o600); err != nil {
		t.Fatal(err)
	}

	origReqBudget := desktopUpdateRequestBudget
	origSumBudget := desktopUpdateSummaryBudget
	desktopUpdateRequestBudget = 3 * time.Second
	desktopUpdateSummaryBudget = 50 * time.Millisecond
	t.Cleanup(func() {
		desktopUpdateRequestBudget = origReqBudget
		desktopUpdateSummaryBudget = origSumBudget
	})

	origReader := readConversationSummariesPureGo
	unblock := make(chan struct{})
	var unblocked atomic.Bool
	release := func() {
		if unblocked.CompareAndSwap(false, true) {
			close(unblock)
		}
	}
	readConversationSummariesPureGo = func(string) ([]cockpit.PureConversationSummaryRow, error) {
		<-unblock
		return nil, nil
	}
	t.Cleanup(func() {
		release()
		waitFlightIdle(&hierarchyFlights)
		readConversationSummariesPureGo = origReader
	})

	p, _ := newPhase4MockProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/exa.language_server_pb.LanguageServerService/GetUpdateStatus" {
			_, _ = w.Write([]byte(`{"status":{"currentVersion":"2.43.1","latestVersion":"2.43.1","updateAvailable":false}}`))
			return
		}
		http.NotFound(w, r)
	})
	p.desktopRemoteUpdateCheckFn = func(ctx context.Context, curVer string, force bool) (string, error) {
		return "2.43.1", nil
	}

	port, token := p.ActiveUpstream()
	rawBody := []byte(`{"trajectorySummaries":{"c-upd-1":{"status":"CASCADE_RUN_STATUS_RUNNING","stepCount":2,"summary":"Busy"}}}`)
	entries, parsed := parseAllTrajectoriesWithEntries(rawBody)
	p.allTrajectories.mu.Lock()
	p.allTrajectories.port = port
	p.allTrajectories.token = token
	p.allTrajectories.entries = entries
	p.allTrajectories.body = rawBody
	p.allTrajectories.parsed = parsed
	p.allTrajectories.fetchedAt = time.Now()
	p.allTrajectories.mu.Unlock()

	rec := httptest.NewRecorder()
	start := time.Now()
	p.HandleDesktopUpdate(rec, httptest.NewRequest(http.MethodGet, "/gateway/desktop/update", nil))
	elapsed := time.Since(start)
	release()
	waitFlightIdle(&hierarchyFlights)

	if rec.Code != http.StatusOK {
		t.Fatalf("GET /gateway/desktop/update = %d body=%s", rec.Code, rec.Body.String())
	}
	if elapsed > 600*time.Millisecond {
		t.Fatalf("HandleDesktopUpdate waited past desktopUpdateSummaryBudget: took %v", elapsed)
	}
}

func TestHandleGatewaySelfUpdate_RunsTagCheckAndRunningCountConcurrently(t *testing.T) {
	home := testutil.TempHome(t)
	resetHierarchyStoreForTest(t)

	agDir := filepath.Join(home, ".gemini", "antigravity")
	if err := os.MkdirAll(agDir, 0o700); err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(agDir, "conversation_summaries.db")
	if err := os.WriteFile(dbPath, []byte("stub-db"), 0o600); err != nil {
		t.Fatal(err)
	}

	checkEntered := make(chan struct{})
	summaryEntered := make(chan struct{})
	origReader := readConversationSummariesPureGo
	readConversationSummariesPureGo = func(string) ([]cockpit.PureConversationSummaryRow, error) {
		select {
		case <-summaryEntered:
		default:
			close(summaryEntered)
		}
		select {
		case <-checkEntered:
		case <-time.After(500 * time.Millisecond):
		}
		return nil, nil
	}
	t.Cleanup(func() { readConversationSummariesPureGo = origReader })

	p := NewProxy(&stubDiscoverer{info: &inspector.InstanceInfo{
		PID:          1020,
		Port:         12346,
		CSRFToken:    "tok-self",
		DiscoveredAt: time.Now(),
		IsHealthy:    true,
	}})
	p.SetGatewayVersion("1.4.0")
	p.mu.Lock()
	p.activePort = 12346
	p.activeToken = "tok-self"
	p.mu.Unlock()

	rawBody := []byte(`{"trajectorySummaries":{"c-self-1":{"status":"CASCADE_RUN_STATUS_RUNNING","stepCount":2,"summary":"Busy"}}}`)
	entries, parsed := parseAllTrajectoriesWithEntries(rawBody)
	p.allTrajectories.mu.Lock()
	p.allTrajectories.port = 12346
	p.allTrajectories.token = "tok-self"
	p.allTrajectories.entries = entries
	p.allTrajectories.body = rawBody
	p.allTrajectories.parsed = parsed
	p.allTrajectories.fetchedAt = time.Now()
	p.allTrajectories.mu.Unlock()

	var concurrentHit atomic.Bool
	p.selfUpdateCheckFn = func(ctx context.Context, curVer string, force bool) (string, error) {
		close(checkEntered)
		select {
		case <-summaryEntered:
			concurrentHit.Store(true)
		case <-time.After(500 * time.Millisecond):
		}
		return "v1.4.1", nil
	}

	rec := httptest.NewRecorder()
	p.HandleGatewaySelfUpdate(rec, httptest.NewRequest(http.MethodGet, "/gateway/self/update", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /gateway/self/update = %d body=%s", rec.Code, rec.Body.String())
	}
	if !concurrentHit.Load() {
		t.Fatalf("expected checkLatestSelfTag and safeRunningCount to run concurrently")
	}
	var resp GatewaySelfUpdateStatus
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal self update status: %v", err)
	}
	if resp.RunningCount != 1 {
		t.Fatalf("expected RunningCount=1, got %d", resp.RunningCount)
	}
}
