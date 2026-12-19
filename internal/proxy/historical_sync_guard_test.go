package proxy

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/inspector"
)

func seedHistoricalTestConversations(t *testing.T, ids []string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	setActiveAntigravityDataDir("")
	t.Cleanup(func() { setActiveAntigravityDataDir("") })

	convDir := filepath.Join(home, ".gemini", "antigravity", "conversations")
	if err := os.MkdirAll(convDir, 0o700); err != nil {
		t.Fatalf("mkdir conversations: %v", err)
	}
	payload := bytes.Repeat([]byte("x"), 64*1024)
	baseTime := time.Now().Add(-time.Hour)
	for i, id := range ids {
		dbPath := filepath.Join(convDir, id+".db")
		if err := os.WriteFile(dbPath, payload, 0o600); err != nil {
			t.Fatalf("write %s: %v", dbPath, err)
		}
		mt := baseTime.Add(time.Duration(i) * time.Minute)
		_ = os.Chtimes(dbPath, mt, mt)
	}
}

type staleForceScanDiscoverer struct {
	forceInfo *inspector.InstanceInfo
}

func (d *staleForceScanDiscoverer) Current() *inspector.InstanceInfo      { return nil }
func (d *staleForceScanDiscoverer) Scan() *inspector.InstanceInfo         { return nil }
func (d *staleForceScanDiscoverer) ForceScan() *inspector.InstanceInfo    { return d.forceInfo }
func (d *staleForceScanDiscoverer) Start()                                {}
func (d *staleForceScanDiscoverer) Stop()                                 {}
func (d *staleForceScanDiscoverer) OnUpdate(func(inspector.InstanceInfo)) {}

func TestHistoricalSyncGuard_StalePortAndTokenRejected(t *testing.T) {
	seedHistoricalTestConversations(t, []string{"hist-a", "hist-b"})
	ResetHistoricalSyncState()
	t.Cleanup(ResetHistoricalSyncState)

	var loadCalls atomic.Int32
	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/LoadTrajectory") {
			loadCalls.Add(1)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"trajectorySummaries":{}}`))
	}))
	t.Cleanup(ts.Close)

	u, err := url.Parse(ts.URL)
	if err != nil {
		t.Fatalf("parse url: %v", err)
	}
	activePort, err := strconv.Atoi(u.Port())
	if err != nil {
		t.Fatalf("parse port: %v", err)
	}
	stalePort := activePort + 100

	p := &Proxy{
		shortClient:  ts.Client(),
		mediumClient: ts.Client(),
		longClient:   ts.Client(),
		streamClient: ts.Client(),
	}
	p.mu.Lock()
	p.activePort = activePort
	p.activeToken = "tok-active"
	p.activeScheme = "https"
	p.lastConnectedPort = activePort
	p.lastConnectedToken = "tok-active"
	p.lastConnectedScheme = "https"
	p.mu.Unlock()

	defaultTrajCache.loadedCascadesMu.Lock()
	defaultTrajCache.loadedCascades = map[string]bool{"existing-active": true}
	defaultTrajCache.lastSyncedPort = activePort
	defaultTrajCache.lastSyncedToken = "tok-active"
	defaultTrajCache.loadedCascadesMu.Unlock()

	// 1. Stale port or rotated token must neither reset state nor trigger LoadTrajectory.
	if p.resetHistoricalSyncStateIfActive(stalePort, "tok-active") {
		t.Fatal("resetHistoricalSyncStateIfActive must reject stale port")
	}
	if p.resetHistoricalSyncStateIfActive(activePort, "tok-stale") {
		t.Fatal("resetHistoricalSyncStateIfActive must reject stale token on same port")
	}
	if err := p.syncHistoricalTrajectories(stalePort, "tok-active", true); err != nil {
		t.Fatalf("stale port sync returned error: %v", err)
	}
	if err := p.syncHistoricalTrajectories(activePort, "tok-stale", true); err != nil {
		t.Fatalf("stale token sync returned error: %v", err)
	}

	// 2. handleGetAllCascadeTrajectories with stale (port, token) must not spawn sync.
	req := httptest.NewRequest(http.MethodPost, "/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", bytes.NewBufferString(`{}`))
	rec := httptest.NewRecorder()
	p.handleGetAllCascadeTrajectories(rec, req, activePort, "tok-stale")

	if got := loadCalls.Load(); got != 0 {
		t.Fatalf("expected 0 LoadTrajectory calls for stale port/token, got %d", got)
	}
	defaultTrajCache.loadedCascadesMu.RLock()
	gotPort := defaultTrajCache.lastSyncedPort
	gotToken := defaultTrajCache.lastSyncedToken
	preserved := defaultTrajCache.loadedCascades["existing-active"]
	defaultTrajCache.loadedCascadesMu.RUnlock()
	if gotPort != activePort || gotToken != "tok-active" || !preserved {
		t.Fatalf("active historical sync state was polluted: port=%d token=%q preserved=%v", gotPort, gotToken, preserved)
	}
}

func TestHistoricalSyncGuard_HandleRescanStaleInfoDoesNotResetNewActiveUpstream(t *testing.T) {
	seedHistoricalTestConversations(t, []string{"rescan-conv-1"})
	ResetHistoricalSyncState()
	t.Cleanup(ResetHistoricalSyncState)

	var staleLoads atomic.Int32
	staleSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/LoadTrajectory") {
			staleLoads.Add(1)
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{}`))
	}))
	t.Cleanup(staleSrv.Close)
	staleURL, _ := url.Parse(staleSrv.URL)
	stalePort, _ := strconv.Atoi(staleURL.Port())

	activePort := stalePort + 200
	disc := &staleForceScanDiscoverer{
		forceInfo: &inspector.InstanceInfo{
			PID:       101,
			Port:      stalePort,
			CSRFToken: "tok-old",
			IsHealthy: true,
		},
	}
	p := NewProxy(disc)
	t.Cleanup(p.Shutdown)
	p.shortClient = staleSrv.Client()
	p.mediumClient = staleSrv.Client()

	// Simulate that upstream concurrently switched to a newer instance (activePort, tok-new).
	p.mu.Lock()
	p.activePort = activePort
	p.activeToken = "tok-new"
	p.activeScheme = "https"
	p.lastConnectedPID = 202
	p.lastConnectedPort = activePort
	p.lastConnectedToken = "tok-new"
	p.lastConnectedScheme = "https"
	p.mu.Unlock()

	defaultTrajCache.loadedCascadesMu.Lock()
	defaultTrajCache.loadedCascades = map[string]bool{"sess-new": true}
	defaultTrajCache.lastSyncedPort = activePort
	defaultTrajCache.lastSyncedToken = "tok-new"
	defaultTrajCache.loadedCascadesMu.Unlock()

	rec := httptest.NewRecorder()
	p.handleRescan(rec, httptest.NewRequest(http.MethodPost, "/gateway/rescan", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("handleRescan HTTP status = %d, want 200", rec.Code)
	}

	if got := staleLoads.Load(); got != 0 {
		t.Fatalf("expected 0 LoadTrajectory calls to stale rescan port, got %d", got)
	}
	defaultTrajCache.loadedCascadesMu.RLock()
	gotPort := defaultTrajCache.lastSyncedPort
	gotToken := defaultTrajCache.lastSyncedToken
	preserved := defaultTrajCache.loadedCascades["sess-new"]
	defaultTrajCache.loadedCascadesMu.RUnlock()
	if gotPort != activePort || gotToken != "tok-new" || !preserved {
		t.Fatalf("stale handleRescan wiped active sync state: port=%d token=%q preserved=%v", gotPort, gotToken, preserved)
	}
}

func TestHistoricalSyncGuard_MidFlightTokenRotationAbortsOldAndDoesNotCoalesceNew(t *testing.T) {
	ids := []string{"rot-01", "rot-02", "rot-03", "rot-04", "rot-05", "rot-06"}
	seedHistoricalTestConversations(t, ids)
	t.Setenv("MGY_MAX_HISTORICAL_SYNC", "6")
	ResetHistoricalSyncState()
	t.Cleanup(ResetHistoricalSyncState)

	oldStarted := make(chan struct{})
	var oldStartedOnce sync.Once
	oldRelease := make(chan struct{})

	var oldCalls atomic.Int32
	var newMu sync.Mutex
	newLoaded := make(map[string]bool)

	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/LoadTrajectory") {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{}`))
			return
		}
		var body struct {
			CascadeID string `json:"cascadeId"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		tok := r.Header.Get("x-codeium-csrf-token")
		if tok == "tok-old" {
			oldCalls.Add(1)
			oldStartedOnce.Do(func() { close(oldStarted) })
			<-oldRelease
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{}`))
			return
		}
		newMu.Lock()
		newLoaded[body.CascadeID] = true
		newMu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{}`))
	}))
	t.Cleanup(ts.Close)

	u, _ := url.Parse(ts.URL)
	port, _ := strconv.Atoi(u.Port())

	p := &Proxy{
		shortClient:  ts.Client(),
		mediumClient: ts.Client(),
		longClient:   ts.Client(),
		streamClient: ts.Client(),
	}
	p.mu.Lock()
	p.activePort = port
	p.activeToken = "tok-old"
	p.activeScheme = "https"
	p.lastConnectedPort = port
	p.lastConnectedToken = "tok-old"
	p.lastConnectedScheme = "https"
	p.mu.Unlock()

	var oldWG sync.WaitGroup
	oldWG.Add(1)
	go func() {
		defer oldWG.Done()
		_ = p.syncHistoricalTrajectories(port, "tok-old", true)
	}()

	// Wait until the stale token's worker is actively in-flight on LoadTrajectory.
	<-oldStarted

	// Rotate CSRF token on the exact same port while old sync is blocked mid-flight.
	p.mu.Lock()
	p.activeToken = "tok-new"
	p.lastConnectedToken = "tok-new"
	p.mu.Unlock()
	if !p.resetHistoricalSyncStateIfActive(port, "tok-new") {
		t.Fatal("resetHistoricalSyncStateIfActive should succeed for new active token")
	}

	// New token's sync must NOT coalesce onto or block behind the dying old-token sync.
	newDone := make(chan error, 1)
	go func() {
		newDone <- p.syncHistoricalTrajectories(port, "tok-new", true)
	}()
	select {
	case err := <-newDone:
		if err != nil {
			t.Fatalf("new-token sync failed: %v", err)
		}
	case <-time.After(5 * time.Second):
		close(oldRelease)
		t.Fatal("new-token sync deadlocked/coalesced behind stale old-token sync on the same port")
	}

	// Now unblock old sync and verify its workers abort remaining items without polluting new state.
	close(oldRelease)
	oldWG.Wait()

	if got := oldCalls.Load(); got >= int32(len(ids)) {
		t.Fatalf("expected stale workers to abort early after token rotation, got %d/%d LoadTrajectory calls", got, len(ids))
	}
	newMu.Lock()
	gotNewCount := len(newLoaded)
	newMu.Unlock()
	if gotNewCount != len(ids) {
		t.Fatalf("expected new-token sync to load all %d sessions, got %d", len(ids), gotNewCount)
	}
	defaultTrajCache.loadedCascadesMu.RLock()
	gotPort := defaultTrajCache.lastSyncedPort
	gotToken := defaultTrajCache.lastSyncedToken
	gotLoadedCount := len(defaultTrajCache.loadedCascades)
	defaultTrajCache.loadedCascadesMu.RUnlock()
	if gotPort != port || gotToken != "tok-new" || gotLoadedCount != len(ids) {
		t.Fatalf("post-rotation state corrupted: port=%d token=%q loaded=%d", gotPort, gotToken, gotLoadedCount)
	}
}
