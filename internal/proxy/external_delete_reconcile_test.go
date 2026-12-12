package proxy

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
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

func seedYellowEnrichmentForTest(t *testing.T, cid string, stepCount int, modTime string) {
	t.Helper()
	defaultSummaryEnrichment.RecordFromDetails(
		cid,
		stepCount,
		modTime,
		"CASCADE_RUN_STATUS_IDLE",
		TrajectoryDetails{
			CascadeID:  cid,
			Title:      "Raft Task",
			Status:     "CASCADE_RUN_STATUS_IDLE",
			TotalSteps: stepCount,
			PendingInteraction: &PendingInteraction{
				Type:      "run_command",
				StepIndex: stepCount - 1,
				Title:     "Run command",
			},
		},
		false,
	)
	if entry, ok := defaultSummaryEnrichment.GetFresh(cid, stepCount, modTime, "CASCADE_RUN_STATUS_IDLE"); !ok || !entry.NeedsInput {
		t.Fatalf("expected seeded yellow NeedsInput enrichment for %s, got ok=%v entry=%+v", cid, ok, entry)
	}
}

func TestExternalDelete_JetboxDeltaPurgesEnrichmentAndBlocksGATZombieRepromotion(t *testing.T) {
	setupIsolatedProxyHome(t)
	defaultSummaryEnrichment.ResetForTest(filepath.Join(t.TempDir(), "summary_enrichment.json"))
	t.Cleanup(func() { defaultSummaryEnrichment.ResetForTest("") })

	const (
		liveID  = "11111111-2222-4333-8444-555555555551"
		ghostID = "11111111-2222-4333-8444-555555555552"
	)
	ClearExternallyEvictedCascade(ghostID)
	t.Cleanup(func() {
		ClearExternallyEvictedCascade(ghostID)
		ClearTrajectoryCache(ghostID)
		clearSubagentLinksForCascade(ghostID)
	})

	modTime := "2026-12-12T01:00:00Z"
	seedYellowEnrichmentForTest(t, ghostID, 4, modTime)
	registerSubagentLink(liveID, ghostID)

	// Upstream GetAllCascadeTrajectories still returns the half-deleted ghost in RAM.
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories") {
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"trajectorySummaries": map[string]interface{}{
					liveID: map[string]interface{}{
						"summary":          "Live Session",
						"stepCount":        6,
						"status":           "CASCADE_RUN_STATUS_IDLE",
						"lastModifiedTime": modTime,
					},
					ghostID: map[string]interface{}{
						"summary":          "Raft Transient Session",
						"stepCount":        4,
						"status":           "CASCADE_RUN_STATUS_IDLE",
						"lastModifiedTime": modTime,
					},
				},
			})
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	_, portStr, _ := net.SplitHostPort(srv.Listener.Addr().String())
	port, _ := strconv.Atoi(portStr)
	p := &Proxy{
		mediumClient: srv.Client(),
		activePort:   port,
		activeToken:  "tok",
	}

	_, hubCancel := context.WithCancel(context.Background())
	defer hubCancel()
	p.summariesHub.mu.Lock()
	p.summariesHub.port = port
	p.summariesHub.ready = true
	p.summariesHub.live = true
	p.summariesHub.keepAlive = true
	p.summariesHub.cancel = hubCancel
	p.summariesHub.entriesByBackend = map[string]map[string]json.RawMessage{
		backendTypeLocal: {
			liveID:  json.RawMessage(fmt.Sprintf(`{"summary":"Live Session","stepCount":6,"status":"CASCADE_RUN_STATUS_IDLE","lastModifiedTime":%q}`, modTime)),
			ghostID: json.RawMessage(fmt.Sprintf(`{"summary":"Raft Transient Session","stepCount":4,"status":"CASCADE_RUN_STATUS_IDLE","lastModifiedTime":%q}`, modTime)),
		},
	}
	p.summariesHub.rebuildMergedEntriesLocked()
	p.summariesHub.mu.Unlock()

	p.allTrajectories.mu.Lock()
	p.allTrajectories.port = port
	p.allTrajectories.token = "tok"
	p.allTrajectories.entries = map[string]json.RawMessage{
		liveID:  json.RawMessage(fmt.Sprintf(`{"summary":"Live Session","stepCount":6,"status":"CASCADE_RUN_STATUS_IDLE","lastModifiedTime":%q}`, modTime)),
		ghostID: json.RawMessage(fmt.Sprintf(`{"summary":"Raft Transient Session","stepCount":4,"status":"CASCADE_RUN_STATUS_IDLE","lastModifiedTime":%q}`, modTime)),
	}
	p.allTrajectories.parsed = buildTrajectoriesIndexFromMap(p.allTrajectories.entries)
	p.allTrajectories.fetchedAt = time.Now()
	p.allTrajectories.mu.Unlock()

	// 1. Live Jetbox deletion arrives for ghostID.
	p.applyReactiveSummaryUpdates(port, "tok", map[string]json.RawMessage{
		ghostID: json.RawMessage("null"),
	}, false)

	// Persisted yellow badge enrichment must be purged immediately.
	if _, ok := defaultSummaryEnrichment.GetFresh(ghostID, 4, modTime, "CASCADE_RUN_STATUS_IDLE"); ok {
		t.Fatalf("expected SummaryEnrichment for externally deleted %s to be purged", ghostID)
	}
	if !IsExternallyEvictedCascade(ghostID) {
		t.Fatalf("expected external eviction guard set for %s", ghostID)
	}
	if kids := snapshotSubagentLinks()[liveID]; len(kids) != 0 {
		t.Fatalf("expected subagent link to deleted child %s cleared, got %v", ghostID, kids)
	}

	// 2. Subsequent GAT reconcile must NOT re-promote lagging RAM zombie back into summariesHub.
	p.allTrajectories.mu.Lock()
	p.allTrajectories.forceFullReconcile = true
	p.allTrajectories.mu.Unlock()

	entries, _, err := p.fetchAllTrajectoriesComplete(context.Background(), port, "tok")
	if err != nil {
		t.Fatalf("fetchAllTrajectoriesComplete failed: %v", err)
	}
	if _, resurrected := entries[ghostID]; resurrected {
		t.Fatalf("expected ghost %s to stay evicted despite lagging GAT RAM copy", ghostID)
	}
	if _, ok := entries[liveID]; !ok {
		t.Fatalf("expected live session %s to remain present", liveID)
	}

	// 3. If Jetbox later emits a fresh live non-null summary for ghostID, eviction clears automatically.
	newerTime := "2026-12-12T02:00:00Z"
	p.applyReactiveSummaryUpdates(port, "tok", map[string]json.RawMessage{
		ghostID: json.RawMessage(fmt.Sprintf(`{"summary":"Restored","stepCount":5,"status":"CASCADE_RUN_STATUS_IDLE","lastModifiedTime":%q}`, newerTime)),
	}, false)
	if IsExternallyEvictedCascade(ghostID) {
		t.Fatalf("expected live Jetbox update to clear external eviction guard for %s", ghostID)
	}
	if raw := p.summariesHub.LookupRaw(ghostID); len(raw) == 0 {
		t.Fatalf("expected %s restored in summariesHub after live Jetbox update", ghostID)
	}
}

func TestExternalDelete_LocalJetboxReburstDropsVanishedNormalSessionButPreservesBtw(t *testing.T) {
	setupIsolatedProxyHome(t)
	defaultSummaryEnrichment.ResetForTest(filepath.Join(t.TempDir(), "summary_enrichment.json"))
	t.Cleanup(func() { defaultSummaryEnrichment.ResetForTest("") })

	const (
		liveID  = "22222222-2222-4333-8444-555555555551"
		ghostID = "22222222-2222-4333-8444-555555555552"
		btwID   = "22222222-2222-4333-8444-555555555553"
	)
	modTime := "2026-12-12T01:00:00Z"
	seedYellowEnrichmentForTest(t, ghostID, 3, modTime)

	// Mock local Jetbox re-burst that only returns liveID (ghostID was deleted externally;
	// btwID is an ephemeral /btw side question intentionally omitted by Jetbox).
	framePayload, _ := json.Marshal(map[string]interface{}{
		"updates": map[string]interface{}{
			liveID: map[string]interface{}{
				"summary":          "Live Task",
				"stepCount":        5,
				"status":           "CASCADE_RUN_STATUS_IDLE",
				"lastModifiedTime": modTime,
			},
		},
	})
	frame := encodeConnectEnvelope(framePayload)

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/JetboxSubscribeToSummaries") {
			w.Header().Set("Content-Type", "application/connect+json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(frame)
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	_, portStr, _ := net.SplitHostPort(srv.Listener.Addr().String())
	port, _ := strconv.Atoi(portStr)
	p := &Proxy{
		mediumClient: srv.Client(),
		streamClient: srv.Client(),
		activePort:   port,
		activeToken:  "tok",
	}

	liveRaw := json.RawMessage(fmt.Sprintf(`{"summary":"Live Task","stepCount":5,"status":"CASCADE_RUN_STATUS_IDLE","lastModifiedTime":%q}`, modTime))
	ghostRaw := json.RawMessage(fmt.Sprintf(`{"summary":"Deleted Raft Session","stepCount":3,"status":"CASCADE_RUN_STATUS_IDLE","lastModifiedTime":%q}`, modTime))
	btwRaw := json.RawMessage(fmt.Sprintf(`{"summary":"Side Question","stepCount":2,"status":"CASCADE_RUN_STATUS_IDLE","isSideQuestion":true,"lastModifiedTime":%q}`, modTime))

	p.summariesHub.mu.Lock()
	p.summariesHub.port = port
	p.summariesHub.runGen = 3
	p.summariesHub.ready = true
	p.summariesHub.entriesByBackend = map[string]map[string]json.RawMessage{
		backendTypeLocal: {
			liveID:  liveRaw,
			ghostID: ghostRaw,
			btwID:   btwRaw,
		},
	}
	p.summariesHub.gatOnlyIDs = map[string]struct{}{
		btwID: {},
	}
	p.summariesHub.rebuildMergedEntriesLocked()
	p.summariesHub.mu.Unlock()

	p.allTrajectories.mu.Lock()
	p.allTrajectories.port = port
	p.allTrajectories.token = "tok"
	p.allTrajectories.entries = map[string]json.RawMessage{
		liveID:  liveRaw,
		ghostID: ghostRaw,
		btwID:   btwRaw,
	}
	p.allTrajectories.parsed = buildTrajectoriesIndexFromMap(p.allTrajectories.entries)
	p.allTrajectories.fetchedAt = time.Now()
	p.allTrajectories.mu.Unlock()

	_, _ = p.summariesHub.streamSummariesOnce(context.Background(), p, port, "tok", 3)

	p.allTrajectories.mu.Lock()
	_, hasLive := p.allTrajectories.entries[liveID]
	_, hasGhost := p.allTrajectories.entries[ghostID]
	_, hasBtw := p.allTrajectories.entries[btwID]
	p.allTrajectories.mu.Unlock()

	if !hasLive {
		t.Fatalf("expected %s retained after local Jetbox re-burst", liveID)
	}
	if hasGhost {
		t.Fatalf("expected vanished normal session %s NOT to be resurrected by local Jetbox re-burst", ghostID)
	}
	if !hasBtw {
		t.Fatalf("expected /btw side question %s preserved across local Jetbox re-burst", btwID)
	}
	if _, ok := defaultSummaryEnrichment.GetFresh(ghostID, 3, modTime, "CASCADE_RUN_STATUS_IDLE"); ok {
		t.Fatalf("expected persisted yellow badge enrichment for vanished %s to be purged", ghostID)
	}
}

func TestExternalDelete_GATOnlyTransientSessionPrunedWhenMissingFromGAT(t *testing.T) {
	setupIsolatedProxyHome(t)
	defaultSummaryEnrichment.ResetForTest(filepath.Join(t.TempDir(), "summary_enrichment.json"))
	t.Cleanup(func() { defaultSummaryEnrichment.ResetForTest("") })

	const (
		histID      = "33333333-2222-4333-8444-555555555551"
		transientID = "33333333-2222-4333-8444-555555555552"
	)
	ClearExternallyEvictedCascade(transientID)
	t.Cleanup(func() { ClearExternallyEvictedCascade(transientID) })

	modTime := "2026-12-12T01:00:00Z"
	var includeTransient atomic.Bool
	includeTransient.Store(true)

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories") {
			sums := map[string]interface{}{}
			if includeTransient.Load() {
				sums[transientID] = map[string]interface{}{
					"summary":          "Raft Ephemeral Agent",
					"stepCount":        2,
					"status":           "CASCADE_RUN_STATUS_IDLE",
					"lastModifiedTime": modTime,
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"trajectorySummaries": sums})
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	_, portStr, _ := net.SplitHostPort(srv.Listener.Addr().String())
	port, _ := strconv.Atoi(portStr)
	p := &Proxy{
		mediumClient: srv.Client(),
		activePort:   port,
		activeToken:  "tok",
	}

	_, hubCancel := context.WithCancel(context.Background())
	defer hubCancel()
	p.summariesHub.mu.Lock()
	p.summariesHub.port = port
	p.summariesHub.ready = true
	p.summariesHub.live = true
	p.summariesHub.keepAlive = true
	p.summariesHub.cancel = hubCancel
	p.summariesHub.entriesByBackend = map[string]map[string]json.RawMessage{
		backendTypeLocal: {
			// Unloaded historical Jetbox entry that is NOT present in GetAllCascadeTrajectories RAM.
			histID: json.RawMessage(fmt.Sprintf(`{"summary":"Historical Jetbox","stepCount":12,"status":"CASCADE_RUN_STATUS_IDLE","lastModifiedTime":%q}`, modTime)),
		},
	}
	p.summariesHub.rebuildMergedEntriesLocked()
	p.summariesHub.mu.Unlock()

	// 1. First reconcile promotes transientID from GAT (tracked as gatOnly) while keeping histID.
	entries1, _, err := p.fetchAllTrajectoriesComplete(context.Background(), port, "tok")
	if err != nil {
		t.Fatalf("first reconcile failed: %v", err)
	}
	if _, ok := entries1[transientID]; !ok {
		t.Fatalf("expected transientID promoted from GAT on reconcile #1")
	}
	if _, ok := entries1[histID]; !ok {
		t.Fatalf("expected Jetbox historical session preserved on reconcile #1")
	}

	seedYellowEnrichmentForTest(t, transientID, 2, modTime)

	// 2. raft.build deletes transientID -> GAT no longer returns it.
	includeTransient.Store(false)
	p.allTrajectories.mu.Lock()
	p.allTrajectories.forceFullReconcile = true
	p.allTrajectories.mu.Unlock()

	entries2, _, err := p.fetchAllTrajectoriesComplete(context.Background(), port, "tok")
	if err != nil {
		t.Fatalf("second reconcile failed: %v", err)
	}
	if _, ok := entries2[transientID]; ok {
		t.Fatalf("expected vanished GAT-only transient session %s to be pruned", transientID)
	}
	if raw := p.summariesHub.LookupRaw(transientID); len(raw) != 0 {
		t.Fatalf("expected %s removed from summariesHub, still got %s", transientID, string(raw))
	}
	if _, ok := entries2[histID]; !ok {
		t.Fatalf("expected Jetbox-owned unloaded historical session %s NEVER to be pruned", histID)
	}
	if _, ok := defaultSummaryEnrichment.GetFresh(transientID, 2, modTime, "CASCADE_RUN_STATUS_IDLE"); ok {
		t.Fatalf("expected persisted yellow badge enrichment for pruned %s to be cleared", transientID)
	}
}

func TestExternalDelete_ConfirmedNotFoundSelfHealsAndPushesSummariesDelta(t *testing.T) {
	home := setupIsolatedProxyHome(t)
	defaultSummaryEnrichment.ResetForTest(filepath.Join(t.TempDir(), "summary_enrichment.json"))
	t.Cleanup(func() { defaultSummaryEnrichment.ResetForTest("") })

	const (
		liveID     = "44444444-2222-4333-8444-555555555551"
		ghostID    = "44444444-2222-4333-8444-555555555552"
		diskSafeID = "44444444-2222-4333-8444-555555555553"
	)
	ClearExternallyEvictedCascade(ghostID)
	ClearExternallyEvictedCascade(diskSafeID)
	t.Cleanup(func() {
		ClearExternallyEvictedCascade(ghostID)
		ClearExternallyEvictedCascade(diskSafeID)
		ClearTrajectoryCache(ghostID)
		ClearTrajectoryCache(diskSafeID)
	})

	convDir := filepath.Join(home, ".gemini", "antigravity", "conversations")
	if err := os.MkdirAll(convDir, 0o755); err != nil {
		t.Fatalf("mkdir conversations: %v", err)
	}
	// liveID and diskSafeID have backing .db files; ghostID does NOT (deleted externally by raft.build).
	if err := os.WriteFile(filepath.Join(convDir, liveID+".db"), []byte("sqlite-live"), 0o644); err != nil {
		t.Fatalf("write live .db: %v", err)
	}
	if err := os.WriteFile(filepath.Join(convDir, diskSafeID+".db"), []byte("sqlite-safe"), 0o644); err != nil {
		t.Fatalf("write diskSafe .db: %v", err)
	}

	modTime := time.Now().UTC().Format(time.RFC3339) // Fresh (< 10s grace period), so zombie filter hasn't run yet.
	seedYellowEnrichmentForTest(t, ghostID, 3, modTime)

	var (
		mu             sync.Mutex
		failMode       = "connect_not_found" // or "route_404" or "http_500"
		gatHasGhost    = true
		gatHasDiskSafe = true
	)

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			mu.Lock()
			incGhost := gatHasGhost
			incSafe := gatHasDiskSafe
			mu.Unlock()
			sums := map[string]interface{}{
				liveID: map[string]interface{}{
					"summary":          "Live Task",
					"stepCount":        5,
					"status":           "CASCADE_RUN_STATUS_IDLE",
					"lastModifiedTime": modTime,
				},
			}
			if incGhost {
				sums[ghostID] = map[string]interface{}{
					"summary":          "Raft Ghost With Yellow Badge",
					"stepCount":        3,
					"status":           "CASCADE_RUN_STATUS_IDLE",
					"lastModifiedTime": modTime,
				}
			}
			if incSafe {
				sums[diskSafeID] = map[string]interface{}{
					"summary":          "Disk Backed Session",
					"stepCount":        3,
					"status":           "CASCADE_RUN_STATUS_IDLE",
					"lastModifiedTime": modTime,
				}
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"trajectorySummaries": sums})
			return

		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"),
			strings.HasSuffix(r.URL.Path, "/LoadTrajectory"):
			mu.Lock()
			mode := failMode
			mu.Unlock()
			switch mode {
			case "connect_not_found":
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write([]byte(`{"code":"not_found","message":"cascade not found"}`))
			case "route_404":
				http.NotFound(w, r)
			default:
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte(`{"code":"internal","message":"temporary backend busy"}`))
			}
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	port := srv.Listener.Addr().(*net.TCPAddr).Port
	p := NewProxy(inspector.NewInspector(5 * time.Second))
	p.mediumClient = srv.Client()
	p.shortClient = srv.Client()
	p.longClient = srv.Client()
	p.updateUpstream(inspector.InstanceInfo{
		PID:       1234,
		Port:      port,
		CSRFToken: "tok",
		IsHealthy: true,
	})
	t.Cleanup(func() { p.summariesHub.StopAll() })

	// 1. Negative safety checks first:
	//    (a) Generic HTTP 500 must NOT evict ghostID.
	mu.Lock()
	failMode = "http_500"
	mu.Unlock()
	req500 := httptest.NewRequest(http.MethodGet, "/gateway/cascade/messages?cascadeId="+ghostID, nil)
	rec500 := httptest.NewRecorder()
	p.handleCascadeMessages(rec500, req500)
	if rec500.Code != http.StatusBadGateway {
		t.Fatalf("transient 500 expected 502, got %d: %s", rec500.Code, rec500.Body.String())
	}
	if IsExternallyEvictedCascade(ghostID) {
		t.Fatalf("transient 500 must NOT externally evict %s", ghostID)
	}

	//    (b) Generic HTTP route miss ("404 page not found") must NOT evict ghostID.
	mu.Lock()
	failMode = "route_404"
	mu.Unlock()
	reqRoute404 := httptest.NewRequest(http.MethodGet, "/gateway/cascade/messages?cascadeId="+ghostID, nil)
	recRoute404 := httptest.NewRecorder()
	p.handleCascadeMessages(recRoute404, reqRoute404)
	if IsExternallyEvictedCascade(ghostID) {
		t.Fatalf("generic route 404 must NOT externally evict %s", ghostID)
	}

	//    (c) Session whose .db still exists on disk must NOT be evicted even on Connect not_found.
	mu.Lock()
	failMode = "connect_not_found"
	mu.Unlock()
	reqDiskSafe := httptest.NewRequest(http.MethodGet, "/gateway/cascade/messages?cascadeId="+diskSafeID, nil)
	recDiskSafe := httptest.NewRecorder()
	p.handleCascadeMessages(recDiskSafe, reqDiskSafe)
	if IsExternallyEvictedCascade(diskSafeID) {
		t.Fatalf("session %s backed by non-empty local .db must NOT be evicted", diskSafeID)
	}

	// 2. Seed baseline list + delta subscriber (simulating open Web/iOS/Android sidebar).
	listReq := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader(`{}`))
	listReq.Header.Set("Content-Type", "application/json")
	listRec := httptest.NewRecorder()
	p.ServeHTTP(listRec, listReq)
	if listRec.Code != http.StatusOK || !strings.Contains(listRec.Body.String(), ghostID) {
		t.Fatalf("expected initial list to include fresh ghost %s, got code=%d body=%s", ghostID, listRec.Code, listRec.Body.String())
	}

	sub, unsub := p.events.subscribeWithOptions(func(ctx context.Context, _ <-chan struct{}) { <-ctx.Done() }, true, false, "")
	defer unsub()
	// Establish initial signature baseline matching current allTrajectories.
	p.checkEventsOnce(context.Background())

	// 3. Click into ghostID -> both GetCascadeTrajectory & LoadTrajectory return Connect not_found,
	//    and no local .db file exists -> must return 404 upstream_not_found, purge yellow enrichment,
	//    evict from snapshot, and push summaries_delta removal to connected sidebar subscriber!
	msgReq := httptest.NewRequest(http.MethodGet, "/gateway/cascade/messages?cascadeId="+ghostID, nil)
	msgRec := httptest.NewRecorder()
	p.handleCascadeMessages(msgRec, msgReq)
	if msgRec.Code != http.StatusNotFound {
		t.Fatalf("confirmed not_found expected HTTP 404, got %d: %s", msgRec.Code, msgRec.Body.String())
	}
	if gotErr := msgRec.Header().Get(HeaderMgyError); gotErr != ErrCodeUpstreamNotFound {
		t.Fatalf("expected %s=%s, got %q", HeaderMgyError, ErrCodeUpstreamNotFound, gotErr)
	}

	stepsReq := httptest.NewRequest(http.MethodGet, "/gateway/cascade/steps?cascadeId="+ghostID, nil)
	stepsRec := httptest.NewRecorder()
	p.HandleCascadeSteps(stepsRec, stepsReq)
	if stepsRec.Code != http.StatusNotFound || stepsRec.Header().Get(HeaderMgyError) != ErrCodeUpstreamNotFound {
		t.Fatalf("HandleCascadeSteps expected 404 %s, got %d hdr=%q", ErrCodeUpstreamNotFound, stepsRec.Code, stepsRec.Header().Get(HeaderMgyError))
	}

	if !IsExternallyEvictedCascade(ghostID) {
		t.Fatalf("expected %s to be externally evicted after confirmed not_found", ghostID)
	}
	if _, ok := defaultSummaryEnrichment.GetFresh(ghostID, 3, modTime, "CASCADE_RUN_STATUS_IDLE"); ok {
		t.Fatalf("expected yellow SummaryEnrichment for %s purged on self-heal", ghostID)
	}

	select {
	case d := <-sub.deltas:
		foundRemoved := false
		if d.delta != nil {
			for _, rid := range d.delta.Removed {
				if rid == ghostID {
					foundRemoved = true
					break
				}
			}
		}
		if !foundRemoved {
			t.Fatalf("expected summaries_delta.Removed to contain %s, got %+v", ghostID, d.delta)
		}
	case <-sub.wake:
		// Acceptable fallback to full-list "changed" wake if baseline shifted.
	case <-time.After(2 * time.Second):
		t.Fatalf("expected /gateway/events subscriber to receive removal notification after not_found self-heal")
	}

	// 4. Subsequent list poll no longer returns ghostID even though mock GAT still has it in RAM.
	listReq2 := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader(`{}`))
	listReq2.Header.Set("Content-Type", "application/json")
	listRec2 := httptest.NewRecorder()
	p.ServeHTTP(listRec2, listReq2)
	if listRec2.Code != http.StatusOK || strings.Contains(listRec2.Body.String(), ghostID) {
		t.Fatalf("expected %s absent from list after self-heal, got code=%d body=%s", ghostID, listRec2.Code, listRec2.Body.String())
	}
}

func TestExternalDelete_EventsSweepPushesRemovalWhenZombieAgesPastGracePeriod(t *testing.T) {
	home := setupIsolatedProxyHome(t)
	defaultSummaryEnrichment.ResetForTest(filepath.Join(t.TempDir(), "summary_enrichment.json"))
	t.Cleanup(func() { defaultSummaryEnrichment.ResetForTest("") })

	const (
		liveID   = "55555555-2222-4333-8444-555555555551"
		zombieID = "55555555-2222-4333-8444-555555555552"
	)
	ClearExternallyEvictedCascade(zombieID)
	t.Cleanup(func() { ClearExternallyEvictedCascade(zombieID) })

	convDir := filepath.Join(home, ".gemini", "antigravity", "conversations")
	if err := os.MkdirAll(convDir, 0o755); err != nil {
		t.Fatalf("mkdir conversations: %v", err)
	}
	if err := os.WriteFile(filepath.Join(convDir, liveID+".db"), []byte("sqlite-live"), 0o644); err != nil {
		t.Fatalf("write live .db: %v", err)
	}
	// Start with zombieID.db present, then delete it externally to simulate raft.build cleanup.
	zombieDB := filepath.Join(convDir, zombieID+".db")
	if err := os.WriteFile(zombieDB, []byte("sqlite-zombie"), 0o644); err != nil {
		t.Fatalf("write zombie .db: %v", err)
	}
	// Reset disk cache so the new temp dir is read fresh.
	diskConvIDsMu.Lock()
	diskConvIDsMap = nil
	diskConvIDsMu.Unlock()

	oldTime := time.Now().Add(-2 * time.Minute).UTC().Format(time.RFC3339)
	seedYellowEnrichmentForTest(t, zombieID, 4, oldTime)

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories") {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"trajectorySummaries": map[string]interface{}{
					liveID: map[string]interface{}{
						"summary":          "Live Task",
						"stepCount":        5,
						"status":           "CASCADE_RUN_STATUS_IDLE",
						"lastModifiedTime": oldTime,
					},
					zombieID: map[string]interface{}{
						"summary":          "Raft Deleted Task",
						"stepCount":        4,
						"status":           "CASCADE_RUN_STATUS_IDLE",
						"lastModifiedTime": oldTime,
					},
				},
			})
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	port := srv.Listener.Addr().(*net.TCPAddr).Port
	p := NewProxy(inspector.NewInspector(5 * time.Second))
	p.mediumClient = srv.Client()
	p.updateUpstream(inspector.InstanceInfo{
		PID:       1234,
		Port:      port,
		CSRFToken: "tok",
		IsHealthy: true,
	})
	t.Cleanup(func() { p.summariesHub.StopAll() })

	// 1. Seed initial list while zombieDB still exists on disk.
	listReq := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader(`{}`))
	listReq.Header.Set("Content-Type", "application/json")
	listRec := httptest.NewRecorder()
	p.ServeHTTP(listRec, listReq)
	if listRec.Code != http.StatusOK || !strings.Contains(listRec.Body.String(), zombieID) {
		t.Fatalf("expected initial list to contain %s while .db exists", zombieID)
	}

	sub, unsub := p.events.subscribeWithOptions(func(ctx context.Context, _ <-chan struct{}) { <-ctx.Done() }, true, false, "")
	defer unsub()
	p.checkEventsOnce(context.Background())

	// 2. External tool deletes zombieID.db while upstream GAT still holds the RAM zombie.
	if err := os.Remove(zombieDB); err != nil {
		t.Fatalf("remove zombie .db: %v", err)
	}
	diskConvIDsMu.Lock()
	diskConvIDsMap = nil
	diskConvIDsMu.Unlock()

	// 3. Events detector tick sweeps the aged zombie and pushes summaries_delta removal automatically.
	p.checkEventsOnce(context.Background())

	if !IsExternallyEvictedCascade(zombieID) {
		t.Fatalf("expected %s evicted by events zombie sweep", zombieID)
	}
	if _, ok := defaultSummaryEnrichment.GetFresh(zombieID, 4, oldTime, "CASCADE_RUN_STATUS_IDLE"); ok {
		t.Fatalf("expected persisted yellow badge enrichment for %s purged on zombie sweep", zombieID)
	}

	select {
	case d := <-sub.deltas:
		found := false
		if d.delta != nil {
			for _, rid := range d.delta.Removed {
				if rid == zombieID {
					found = true
					break
				}
			}
		}
		if !found {
			t.Fatalf("expected summaries_delta.Removed to include %s, got %+v", zombieID, d.delta)
		}
	case <-sub.wake:
		// Acceptable fallback wake.
	case <-time.After(2 * time.Second):
		t.Fatalf("expected /gateway/events subscriber notified when aged zombie swept")
	}
}
