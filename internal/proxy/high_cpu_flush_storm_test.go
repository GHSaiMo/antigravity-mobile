package proxy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/cockpit"
	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/testutil"
)

func TestReactiveSummaryTicks_PreservePerIDCacheAndThrottleProjectActivityFlush(t *testing.T) {
	tmpHome, _, projCfgDir, dataDir := setupIsolatedProjectActivityEnv(t)

	prevFlushDelay := projectActivityFlushDelay
	prevMinInterval := projectActivityMinFlushInterval
	projectActivityFlushDelay = 30 * time.Millisecond
	projectActivityMinFlushInterval = 5 * time.Second
	t.Cleanup(func() {
		projectActivityFlushDelay = prevFlushDelay
		projectActivityMinFlushInterval = prevMinInterval
	})

	const (
		projA = "11111111-aaaa-4111-8111-111111111111"
		projB = "22222222-bbbb-4222-8222-222222222222"
	)
	uriA := writeTestProjectConfig(t, projCfgDir, projA, "ProjA", filepath.Join(tmpHome, "proj-a"), time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC))
	uriB := writeTestProjectConfig(t, projCfgDir, projB, "ProjB", filepath.Join(tmpHome, "proj-b"), time.Date(2026, 10, 2, 0, 0, 0, 0, time.UTC))

	p := NewProxy(inspector.NewInspector(5 * time.Second))
	t.Cleanup(p.Shutdown)

	// Seed 40 historical idle sessions + 1 active session in ProjA.
	const histCount = 40
	baseTime := time.Date(2026, 12, 26, 14, 0, 0, 0, time.UTC)
	initial := make(map[string]json.RawMessage, histCount+1)
	for i := 0; i < histCount; i++ {
		cid := fmt.Sprintf("aaaaaaaa-0000-4000-8000-%012d", i+1)
		raw, _ := json.Marshal(map[string]interface{}{
			"status":           "CASCADE_RUN_STATUS_IDLE",
			"stepCount":        5,
			"summary":          fmt.Sprintf("History %d", i),
			"lastModifiedTime": baseTime.Add(-time.Duration(i+1) * time.Minute).Format(time.RFC3339),
			"trajectoryMetadata": map[string]interface{}{
				"projectId":     projA,
				"workspaceUris": []string{uriA},
			},
		})
		initial[cid] = raw
	}
	activeCID := "bbbbbbbb-0000-4000-8000-000000000001"
	initial[activeCID], _ = json.Marshal(map[string]interface{}{
		"status":           "CASCADE_RUN_STATUS_RUNNING",
		"stepCount":        10,
		"summary":          "Active Streaming Task",
		"lastModifiedTime": baseTime.Format(time.RFC3339),
		"trajectoryMetadata": map[string]interface{}{
			"projectId":     projA,
			"workspaceUris": []string{uriA},
		},
	})

	p.applyReactiveSummaryUpdates(41299, "tok-perf", initial, true)
	// Flush initial brand-new project activity entry to disk.
	if err := defaultProjectActivity.Flush(); err != nil {
		t.Fatalf("initial project_activity Flush: %v", err)
	}
	actPath := filepath.Join(dataDir, projectActivityFilename)
	fiBefore, err := os.Stat(actPath)
	if err != nil {
		t.Fatalf("stat project_activity.json: %v", err)
	}

	// Warm perIDCache across all 41 sessions (pass port=0 so no background probes dial fake port 41299).
	entries0, idx0, err := p.fetchAllTrajectoriesEntriesMaxAge(context.Background(), 41299, "tok-perf", time.Minute)
	if err != nil {
		t.Fatalf("fetch initial entries: %v", err)
	}
	if _, _, _, _, err := p.enrichRawTrajectoriesEntries(context.Background(), entries0, nil, idx0, 0, "", true, false, false, false, "", false); err != nil {
		t.Fatalf("warm enrich: %v", err)
	}

	// Prime GetProjects cache so we can verify overlay freshness without invalidation thrash.
	prjs0, err := p.GetProjects()
	if err != nil || len(prjs0) != 2 || prjs0[0].ID != projA {
		t.Fatalf("unexpected initial GetProjects: err=%v prjs=%+v", err, prjs0)
	}

	perIDGenBefore := p.enrichedList.currentPerIDGen()
	hitsBefore := p.enrichedList.perIDHits.Load()

	// Stream 15 rapid timestamp ticks on the already-leader project ProjA.
	var latestTS time.Time
	for i := 1; i <= 15; i++ {
		latestTS = baseTime.Add(time.Duration(i) * time.Second)
		raw, _ := json.Marshal(map[string]interface{}{
			"status":           "CASCADE_RUN_STATUS_RUNNING",
			"stepCount":        10 + i,
			"summary":          "Active Streaming Task",
			"lastModifiedTime": latestTS.Format(time.RFC3339),
			"trajectoryMetadata": map[string]interface{}{
				"projectId":     projA,
				"workspaceUris": []string{uriA},
			},
		})
		p.applyReactiveSummaryUpdates(41299, "tok-perf", map[string]json.RawMessage{activeCID: raw}, false)
	}

	// 1. perIDGlobalGen MUST NOT bump on reactive timestamp updates.
	if got := p.enrichedList.currentPerIDGen(); got != perIDGenBefore {
		t.Fatalf("perIDGlobalGen bumped from %d to %d on routine reactive activity ticks", perIDGenBefore, got)
	}

	// 2. Re-enriching after 15 ticks must hit perIDCache for all 40 untouched historical sessions.
	entries1, idx1, err := p.fetchAllTrajectoriesEntriesMaxAge(context.Background(), 41299, "tok-perf", time.Minute)
	if err != nil {
		t.Fatalf("fetch post-tick entries: %v", err)
	}
	if _, _, _, _, err := p.enrichRawTrajectoriesEntries(context.Background(), entries1, nil, idx1, 0, "", true, false, false, false, "", false); err != nil {
		t.Fatalf("post-tick enrich: %v", err)
	}
	if hitDelta := p.enrichedList.perIDHits.Load() - hitsBefore; hitDelta < histCount {
		t.Fatalf("expected >=%d perIDCache hits for historical sessions, got %d", histCount, hitDelta)
	}

	// 3. Wait past base debounce (30ms) but well below minFlushInterval (5s): project_activity.json
	// must NOT have been rewritten on disk, yet GetProjects() must still return the latest RAM timestamp.
	time.Sleep(120 * time.Millisecond)
	fiAfter, err := os.Stat(actPath)
	if err != nil {
		t.Fatalf("stat project_activity.json after ticks: %v", err)
	}
	if !fiAfter.ModTime().Equal(fiBefore.ModTime()) || fiAfter.Size() != fiBefore.Size() {
		t.Fatalf("expected project_activity.json disk write throttled within minFlushInterval, before=(%v,%d) after=(%v,%d)",
			fiBefore.ModTime(), fiBefore.Size(), fiAfter.ModTime(), fiAfter.Size())
	}

	prjs1, err := p.GetProjects()
	if err != nil || len(prjs1) != 2 || prjs1[0].ID != projA {
		t.Fatalf("unexpected post-tick GetProjects: err=%v prjs=%+v", err, prjs1)
	}
	if prjs1[0].LastActive == nil || !prjs1[0].LastActive.Equal(latestTS) {
		t.Fatalf("expected cached GetProjects overlay to surface latest timestamp %v, got %v", latestTS, prjs1[0].LastActive)
	}

	// 4. When ProjB gets a newer session, ProjB must overtake ProjA in GetProjects() WITHOUT bumping perIDGen.
	projBTS := latestTS.Add(10 * time.Second)
	rawB, _ := json.Marshal(map[string]interface{}{
		"status":           "CASCADE_RUN_STATUS_IDLE",
		"stepCount":        2,
		"summary":          "Switch to ProjB",
		"lastModifiedTime": projBTS.Format(time.RFC3339),
		"trajectoryMetadata": map[string]interface{}{
			"projectId":     projB,
			"workspaceUris": []string{uriB},
		},
	})
	p.applyReactiveSummaryUpdates(41299, "tok-perf", map[string]json.RawMessage{
		"cccccccc-0000-4000-8000-000000000002": rawB,
	}, false)
	if got := p.enrichedList.currentPerIDGen(); got != perIDGenBefore {
		t.Fatalf("perIDGlobalGen must not bump even when active project ranking switches: before=%d after=%d", perIDGenBefore, got)
	}
	prjs2, err := p.GetProjects()
	if err != nil || len(prjs2) != 2 || prjs2[0].ID != projB {
		t.Fatalf("expected ProjB to overtake ProjA after reactive delta, got %+v (err=%v)", prjs2, err)
	}
}

func TestApplyReactiveSummaryUpdates_SemanticallyIdenticalReorderedJSONIsNoOp(t *testing.T) {
	p := &Proxy{
		activePort:  41300,
		activeToken: "tok-reord",
	}
	t.Cleanup(p.Shutdown)

	raw1 := json.RawMessage(`{"status":"CASCADE_RUN_STATUS_IDLE","stepCount":4,"summary":"Same","annotations":{"title":"Same","pinned":true}}`)
	p.applyReactiveSummaryUpdates(41300, "tok-reord", map[string]json.RawMessage{
		"conv-reord-1": raw1,
	}, true)

	p.allTrajectories.mu.Lock()
	genBefore := p.allTrajectories.gen
	p.allTrajectories.mu.Unlock()
	invalBefore := p.enrichedList.currentGen()

	// Same semantic JSON with different key order and whitespace.
	rawReordered := json.RawMessage(`{ "annotations": { "pinned": true, "title": "Same" }, "summary": "Same", "stepCount": 4, "status": "CASCADE_RUN_STATUS_IDLE" }`)
	if changed := p.applyReactiveSummaryUpdatesForBackendGen(41300, "tok-reord", backendTypeLocal, map[string]json.RawMessage{
		"conv-reord-1": rawReordered,
	}, false, 0, false); changed {
		t.Fatalf("expected semantically identical reordered JSON delta to be treated as no-op")
	}

	p.allTrajectories.mu.Lock()
	genAfter := p.allTrajectories.gen
	p.allTrajectories.mu.Unlock()
	if genAfter != genBefore {
		t.Fatalf("expected allTrajectories.gen unchanged (%d -> %d)", genBefore, genAfter)
	}
	if got := p.enrichedList.currentGen(); got != invalBefore {
		t.Fatalf("expected enrichedList invalidationGen unchanged (%d -> %d)", invalBefore, got)
	}
}

func TestSummaryEnrichment_TransientRunningUpdatesSkipDiskRewriteAndBackoffOnError(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "summary_enrichment.json")

	prevFlush := summaryEnrichmentFlushDelay
	prevMin := summaryEnrichmentMinFlushInterval
	prevMax := summaryEnrichmentMaxFlushBackoff
	summaryEnrichmentFlushDelay = 30 * time.Millisecond
	summaryEnrichmentMinFlushInterval = 5 * time.Second
	summaryEnrichmentMaxFlushBackoff = 500 * time.Millisecond
	t.Cleanup(func() {
		summaryEnrichmentFlushDelay = prevFlush
		summaryEnrichmentMinFlushInterval = prevMin
		summaryEnrichmentMaxFlushBackoff = prevMax
	})

	store := newSummaryEnrichmentStore()
	store.ResetForTest(path)
	t.Cleanup(func() { store.ResetForTest("") })

	const cid = "running-cid-1"
	t0 := time.Date(2026, 12, 26, 14, 35, 0, 0, time.UTC)

	// Initial RUNNING insert flushes once cleanly.
	store.RecordFromDetails(cid, 1, t0.Format(time.RFC3339), "CASCADE_RUN_STATUS_RUNNING", TrajectoryDetails{
		CascadeID:  cid,
		Status:     "CASCADE_RUN_STATUS_RUNNING",
		TotalSteps: 1,
	}, false)
	if err := store.Flush(); err != nil {
		t.Fatalf("initial Flush: %v", err)
	}
	store.mu.RLock()
	diskVerAfterInit := store.diskVersion
	store.mu.RUnlock()

	// 15 steady-state RUNNING step/modTime ticks with no list-visible signal change must NOT dirty disk.
	for i := 2; i <= 16; i++ {
		store.RecordFromDetails(cid, i, t0.Add(time.Duration(i)*time.Second).Format(time.RFC3339), "CASCADE_RUN_STATUS_RUNNING", TrajectoryDetails{
			CascadeID:  cid,
			Status:     "CASCADE_RUN_STATUS_RUNNING",
			TotalSteps: i,
		}, false)
	}
	store.mu.RLock()
	dirtyRunning := store.dirty
	diskVerRunning := store.diskVersion
	timerRunning := store.flushTimer != nil
	store.mu.RUnlock()
	if dirtyRunning || diskVerRunning != diskVerAfterInit || timerRunning {
		t.Fatalf("expected steady-state RUNNING churn to avoid disk flushes: dirty=%v diskVer=%d (want %d) timer=%v",
			dirtyRunning, diskVerRunning, diskVerAfterInit, timerRunning)
	}
	if ent, ok := store.GetFresh(cid, 16, t0.Add(16*time.Second).Format(time.RFC3339), "CASCADE_RUN_STATUS_RUNNING"); !ok || ent.StepCount != 16 {
		t.Fatalf("expected RAM entry updated to step 16, ok=%v ent=%+v", ok, ent)
	}

	// Transition RUNNING -> IDLE at the same stepCount MUST mark disk dirty and persist.
	store.RecordFromDetails(cid, 16, t0.Add(16*time.Second).Format(time.RFC3339), "CASCADE_RUN_STATUS_IDLE", TrajectoryDetails{
		CascadeID:  cid,
		Status:     "CASCADE_RUN_STATUS_IDLE",
		TotalSteps: 16,
	}, false)
	store.mu.RLock()
	dirtyAfterIdle := store.dirty
	store.mu.RUnlock()
	if !dirtyAfterIdle {
		t.Fatalf("expected RUNNING -> IDLE transition to mark disk dirty")
	}
	if err := store.Flush(); err != nil {
		t.Fatalf("Flush after IDLE transition: %v", err)
	}

	// Verify exponential backoff on repeated flush errors (e.g. locked/unwritable target on Windows).
	blocker := filepath.Join(dir, "blocker-file")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	badPath := filepath.Join(blocker, "summary_enrichment.json")
	store.ResetForTest(badPath)
	store.RecordFromDetails("err-cid", 2, t0.Format(time.RFC3339), "CASCADE_RUN_STATUS_IDLE", TrajectoryDetails{
		CascadeID: "err-cid",
		HasError:  true,
	}, false)

	var prevDelay time.Duration
	for attempt := 1; attempt <= 3; attempt++ {
		if err := store.Flush(); err == nil {
			t.Fatalf("attempt %d: expected Flush to fail on blocker path", attempt)
		}
		store.mu.Lock()
		errs := store.consecutiveFlushErrs
		delay := store.computeFlushDelayLocked()
		if store.flushTimer != nil {
			store.flushTimer.Stop()
			store.flushTimer = nil
		}
		store.mu.Unlock()
		if errs != attempt {
			t.Fatalf("attempt %d: consecutiveFlushErrs=%d, want %d", attempt, errs, attempt)
		}
		if attempt > 1 && delay <= prevDelay && prevDelay < summaryEnrichmentMaxFlushBackoff {
			t.Fatalf("expected exponential backoff delay to grow: attempt=%d prev=%v cur=%v", attempt, prevDelay, delay)
		}
		prevDelay = delay
	}

	// Recover on writable path: consecutiveFlushErrs must reset to 0.
	okPath := filepath.Join(dir, "recovered", "summary_enrichment.json")
	store.mu.Lock()
	store.customPath = okPath
	store.loadedPath = okPath
	store.mu.Unlock()
	if err := store.Flush(); err != nil {
		t.Fatalf("recovered Flush failed: %v", err)
	}
	store.mu.RLock()
	errsAfter := store.consecutiveFlushErrs
	store.mu.RUnlock()
	if errsAfter != 0 {
		t.Fatalf("expected consecutiveFlushErrs=0 after successful Flush, got %d", errsAfter)
	}
}

func TestBgProbe_ErrorBackoffAndStepCountMismatchNoTightLoop(t *testing.T) {
	tmpHome := testutil.TempHome(t)
	defaultSummaryEnrichment.ResetForTest(filepath.Join(tmpHome, ".multigravity", "summary_enrichment.json"))
	resetBgProbeStateForTest()
	t.Cleanup(func() {
		defaultSummaryEnrichment.ResetForTest("")
		resetBgProbeStateForTest()
	})

	prevErrBase := trajBgProbeErrBackoffBase
	trajBgProbeErrBackoffBase = 5 * time.Second
	t.Cleanup(func() { trajBgProbeErrBackoffBase = prevErrBase })

	var errProbes atomic.Int32
	var mismatchProbes atomic.Int32
	const errCID = "dddddddd-1111-4111-8111-000000000001"
	const mismatchCID = "dddddddd-1111-4111-8111-000000000002"
	modTime := time.Now().UTC().Add(-5 * time.Minute).Truncate(time.Second).Format(time.RFC3339)

	p, _ := newMockTLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			_, _ = fmt.Fprintf(w, `{"trajectorySummaries":{
				%q:{"summary":"Mismatched Steps","status":"CASCADE_RUN_STATUS_IDLE","stepCount":10,"lastModifiedTime":%q,"annotations":{"title":"Mismatched Steps"}}
			}}`, mismatchCID, modTime)
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
			var req struct {
				CascadeID string `json:"cascadeId"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			if req.CascadeID == errCID {
				errProbes.Add(1)
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte(`{"code":"internal","message":"boom"}`))
				return
			}
			mismatchProbes.Add(1)
			// Return numTotalSteps=11 (differs from summary stepCount=10) with 2 steps.
			_, _ = fmt.Fprintf(w, `{"status":"CASCADE_RUN_STATUS_IDLE","numTotalSteps":11,"trajectory":{"cascadeId":%q,"steps":[{"type":"CORTEX_STEP_TYPE_USER_INPUT","status":"CORTEX_STEP_STATUS_DONE"},{"type":"CORTEX_STEP_TYPE_PLANNER_RESPONSE","status":"CORTEX_STEP_STATUS_DONE","plannerResponse":{"response":"Done"}}]}}`, req.CascadeID)
		case strings.HasSuffix(r.URL.Path, "/LoadTrajectory"):
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"code":"internal"}`))
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	})
	port, token := p.ActiveUpstream()

	// Part A: Failing probe must enter error backoff cooldown instead of tight-looping.
	cand := probeCandidate{
		cid:       errCID,
		priority:  2,
		stepCount: 4,
		modTime:   modTime,
		rawStatus: "CASCADE_RUN_STATUS_IDLE",
	}
	done, _ := p.probeTrajectoryCandidatesAsync([]probeCandidate{cand}, port, token)
	if done == nil {
		t.Fatalf("expected initial probe to run")
	}
	<-done
	if got := errProbes.Load(); got != 1 {
		t.Fatalf("expected 1 failed probe attempt, got %d", got)
	}
	for i := 0; i < 5; i++ {
		if d2, _ := p.probeTrajectoryCandidatesAsync([]probeCandidate{cand}, port, token); d2 != nil {
			<-d2
		}
	}
	if got := errProbes.Load(); got != 1 {
		t.Fatalf("expected failing probe to stay throttled during error backoff, got %d upstream hits", got)
	}

	// Advancing stepCount must immediately bypass the error cooldown.
	candAdvanced := cand
	candAdvanced.stepCount = 5
	doneAdv, _ := p.probeTrajectoryCandidatesAsync([]probeCandidate{candAdvanced}, port, token)
	if doneAdv == nil {
		t.Fatalf("expected stepCount change to bypass probe error cooldown immediately")
	}
	<-doneAdv
	if got := errProbes.Load(); got != 2 {
		t.Fatalf("expected 2nd probe after stepCount changed, got %d", got)
	}

	// Part B: Summary stepCount (10) vs trajectory numTotalSteps (11) must NOT cause double
	// RecordFromDetails ping-pong or endless re-probing across repeated list fetches.
	for i := 0; i < 4; i++ {
		p.invalidateEnrichedListCache()
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader(`{}`))
		p.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("list fetch %d failed: %d", i, rec.Code)
		}
		time.Sleep(40 * time.Millisecond)
	}
	if got := mismatchProbes.Load(); got != 1 {
		t.Fatalf("expected stepCount-mismatched session to probe exactly once and converge, got %d probes", got)
	}
	if _, fresh := defaultSummaryEnrichment.GetFresh(mismatchCID, 10, modTime, "CASCADE_RUN_STATUS_IDLE"); !fresh {
		t.Fatalf("expected SummaryEnrichmentStore.GetFresh to stay fresh for mismatchCID at summary stepCount=10")
	}
}

func TestHandleGetAllCascadeTrajectories_ConcurrentMissesCoalesceViaSingleflight(t *testing.T) {
	tmpHome := testutil.TempHome(t)
	defaultSummaryEnrichment.ResetForTest(filepath.Join(tmpHome, ".multigravity", "summary_enrichment.json"))
	t.Cleanup(func() { defaultSummaryEnrichment.ResetForTest("") })
	trajBgProbeMu.Lock()
	clear(trajBgProbeInFlight)
	clear(trajBgProbeCooldown)
	trajBgProbeMu.Unlock()
	t.Cleanup(func() {
		trajBgProbeMu.Lock()
		clear(trajBgProbeInFlight)
		clear(trajBgProbeCooldown)
		trajBgProbeMu.Unlock()
	})

	body := buildBenchTrajectoriesJSON(30, "", "")
	p, _ := newMockTLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories") {
			_, _ = w.Write(body)
			return
		}
		_, _ = w.Write([]byte(`{"status":"CASCADE_RUN_STATUS_IDLE","numTotalSteps":10,"trajectory":{"steps":[]}}`))
	})
	t.Cleanup(p.Shutdown)

	const callers = 10
	start := make(chan struct{})
	var wg sync.WaitGroup
	etags := make([]string, callers)
	codes := make([]int, callers)
	for i := 0; i < callers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-start
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader(`{}`))
			p.ServeHTTP(rec, req)
			codes[idx] = rec.Code
			etags[idx] = rec.Header().Get("ETag")
		}(i)
	}
	close(start)
	wg.Wait()

	for i := 0; i < callers; i++ {
		if codes[i] != http.StatusOK {
			t.Fatalf("caller %d status=%d", i, codes[i])
		}
		if etags[i] == "" || etags[i] != etags[0] {
			t.Fatalf("caller %d ETag=%q want %q", i, etags[i], etags[0])
		}
	}
	// Without singleflight, 10 concurrent cold misses on 30 entries would cause ~300 perID misses;
	// coalescing must keep misses near 1 pass (~30).
	if misses := p.enrichedList.perIDMisses.Load(); misses > 60 {
		t.Fatalf("expected concurrent cold misses to coalesce into ~1 enrichment pass (<=60 perID misses), got %d", misses)
	}
}

func TestRenameWithTransientRetry_RecoversTransientLockAndStopsOnPermanent(t *testing.T) {
	errTransient := errors.New("sharing violation")
	errPerm := errors.New("invalid path")
	isRetryable := func(err error) bool { return errors.Is(err, errTransient) }
	delays := []time.Duration{time.Millisecond, time.Millisecond, time.Millisecond}

	// Recovers on 3rd attempt.
	attempts := 0
	err := renameWithTransientRetry("a", "b", func(src, dst string) error {
		attempts++
		if attempts < 3 {
			return errTransient
		}
		return nil
	}, isRetryable, delays)
	if err != nil || attempts != 3 {
		t.Fatalf("expected success on 3rd attempt, got err=%v attempts=%d", err, attempts)
	}

	// Non-retryable error stops immediately on 1st attempt.
	attempts = 0
	err = renameWithTransientRetry("a", "b", func(src, dst string) error {
		attempts++
		return errPerm
	}, isRetryable, delays)
	if !errors.Is(err, errPerm) || attempts != 1 {
		t.Fatalf("expected immediate stop on permanent error, got err=%v attempts=%d", err, attempts)
	}

	// Exhausts all retries (1 initial + len(delays)).
	attempts = 0
	err = renameWithTransientRetry("a", "b", func(src, dst string) error {
		attempts++
		return errTransient
	}, isRetryable, delays)
	if !errors.Is(err, errTransient) || attempts != 1+len(delays) {
		t.Fatalf("expected %d attempts on persistent transient error, got err=%v attempts=%d", 1+len(delays), err, attempts)
	}
}

func TestEnrichSummariesHierarchy_ConcurrentWALMutationsSerializePerDBPath(t *testing.T) {
	home := testutil.TempHome(t)
	dbDir := filepath.Join(home, ".gemini", "antigravity")
	if err := os.MkdirAll(dbDir, 0o755); err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(dbDir, "conversation_summaries.db")
	walPath := dbPath + "-wal"
	if err := os.WriteFile(dbPath, []byte("db-v1"), 0o600); err != nil {
		t.Fatal(err)
	}

	var activeScans atomic.Int32
	var maxConcurrentScans atomic.Int32
	origReader := readConversationSummariesPureGo
	readConversationSummariesPureGo = func(path string) ([]cockpit.PureConversationSummaryRow, error) {
		cur := activeScans.Add(1)
		for {
			prev := maxConcurrentScans.Load()
			if cur <= prev || maxConcurrentScans.CompareAndSwap(prev, cur) {
				break
			}
		}
		time.Sleep(35 * time.Millisecond)
		activeScans.Add(-1)
		return []cockpit.PureConversationSummaryRow{
			{ConversationID: "wal-root", ParentConversationID: "", NestingDepth: 0},
		}, nil
	}
	t.Cleanup(func() { readConversationSummariesPureGo = origReader })

	hierarchyMu.Lock()
	origCache := hierarchyCache
	origStamp := hierarchyDBStamp
	origStampVal := hierarchyDBStampVal
	origStampByPath := hierarchyDBStampByPath
	hierarchyCache = map[string]hierarchyMeta{"wal-root": {}}
	hierarchyDBStamp = ""
	hierarchyDBStampVal = sqliteDBStampKey{}
	hierarchyDBStampByPath = make(map[string]sqliteDBStampKey)
	hierarchyMu.Unlock()
	t.Cleanup(func() {
		hierarchyMu.Lock()
		hierarchyCache = origCache
		hierarchyDBStamp = origStamp
		hierarchyDBStampVal = origStampVal
		hierarchyDBStampByPath = origStampByPath
		hierarchyMu.Unlock()
	})

	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			// Mutate WAL before each concurrent caller so stamp differs across callers.
			_ = os.WriteFile(walPath, []byte(fmt.Sprintf("wal-frame-%d-%s", n, strings.Repeat("x", n+1))), 0o600)
			EnrichSummariesHierarchyForDB(context.Background(), dbPath, map[string]map[string]interface{}{
				"wal-root": {"status": "CASCADE_RUN_STATUS_RUNNING"},
			})
		}(i)
		time.Sleep(5 * time.Millisecond)
	}
	wg.Wait()

	if got := maxConcurrentScans.Load(); got > 1 {
		t.Fatalf("expected at most 1 concurrent SQLite hierarchy scan per dbPath during rapid WAL mutations, got %d", got)
	}
}

// Keep unused net import satisfied if build tags vary.
var _ = net.JoinHostPort
