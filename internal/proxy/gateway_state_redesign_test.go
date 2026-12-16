package proxy

import (
	"encoding/json"
	"fmt"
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
	"antigravity-mobile/internal/testutil"

	"github.com/gorilla/websocket"
)

// QA-1: 500-conversation stress fixture with .pbtxt annotations and 100 old requestFeedback plans.
// Verifies fast list serving (<100ms warm) and zero infinite probe loops across repeated fetches.
func TestQA1_500Sessions_FastListAndZeroProbeStorm(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping 500-session stress fixture test in short mode")
	}
	tmpHome := testutil.TempHome(t)
	defaultSummaryEnrichment.ResetForTest(filepath.Join(tmpHome, ".multigravity", "summary_enrichment.json"))
	t.Cleanup(func() { defaultSummaryEnrichment.ResetForTest("") })

	agRoot := filepath.Join(tmpHome, ".gemini", "antigravity")
	if err := os.MkdirAll(filepath.Join(agRoot, "annotations"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(agRoot, "brain"), 0700); err != nil {
		t.Fatal(err)
	}

	const totalSessions = 500
	summariesMap := make(map[string]map[string]any, totalSessions)
	baseTime := time.Now().UTC().Add(-1 * time.Hour).Truncate(time.Second)
	for i := 0; i < totalSessions; i++ {
		cid := fmt.Sprintf("qa1-sess-%04d", i)
		modTime := baseTime.Add(-time.Duration(i) * time.Minute)
		viewTime := modTime.Add(5 * time.Second) // already read
		summariesMap[cid] = map[string]any{
			"summary":          fmt.Sprintf("Session Title %04d", i),
			"status":           "CASCADE_RUN_STATUS_IDLE",
			"stepCount":        10,
			"lastModifiedTime": modTime.Format(time.RFC3339),
			"annotations": map[string]any{
				"title":            fmt.Sprintf("Session Title %04d", i),
				"lastUserViewTime": viewTime.Format(time.RFC3339),
			},
		}
		// 20 conversations have .pbtxt files; 480 do not (verifies annotationDirIndex avoids 480*3 syscalls)
		if i < 20 {
			_ = os.WriteFile(
				filepath.Join(agRoot, "annotations", cid+".pbtxt"),
				[]byte(fmt.Sprintf("title: %q\nstarred:true\n", fmt.Sprintf("Session Title %04d", i))),
				0600,
			)
		}
		// 100 older conversations have stale requestFeedback: true in implementation_plan.md.metadata.json
		if i >= 100 && i < 200 {
			brainDir := filepath.Join(agRoot, "brain", cid)
			_ = os.MkdirAll(brainDir, 0700)
			_ = os.WriteFile(
				filepath.Join(brainDir, "implementation_plan.md.metadata.json"),
				[]byte(`{"requestFeedback":true,"summary":"Old approved plan"}`),
				0600,
			)
		}
	}
	listPayload, err := json.Marshal(map[string]any{"trajectorySummaries": summariesMap})
	if err != nil {
		t.Fatal(err)
	}

	var trajProbes atomic.Int64
	p, _ := newMockTLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			_, _ = w.Write(listPayload)
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
			trajProbes.Add(1)
			var req struct {
				CascadeID string `json:"cascadeId"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			_, _ = fmt.Fprintf(w, `{"status":"CASCADE_RUN_STATUS_IDLE","numTotalSteps":10,"trajectory":{"cascadeId":%q,"summary":"Session Title","steps":[{"type":"CORTEX_STEP_TYPE_USER_INPUT","status":"CORTEX_STEP_STATUS_DONE"},{"type":"CORTEX_STEP_TYPE_PLANNER_RESPONSE","status":"CORTEX_STEP_STATUS_DONE","plannerResponse":{"response":"Done"}}]}}`, req.CascadeID)
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	})

	// Wait for any async notifications without triggering spurious wakeups.

	callList := func() (time.Duration, int) {
		t0 := time.Now()
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader(`{}`))
		p.ServeHTTP(rec, req)
		dur := time.Since(t0)
		if rec.Code != http.StatusOK {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
		var out struct {
			TrajectorySummaries map[string]json.RawMessage `json:"trajectorySummaries"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode 500-session response: %v", err)
		}
		return dur, len(out.TrajectorySummaries)
	}

	// Cold call
	coldDur, count := callList()
	if count != totalSessions {
		t.Fatalf("expected %d sessions, got %d", totalSessions, count)
	}
	t.Logf("QA-1 500-session cold call: %v (probes so far=%d)", coldDur, trajProbes.Load())

	// Allow first wave of background probes to finish
	time.Sleep(250 * time.Millisecond)

	// Warm cached calls must be ultra-fast (<100ms) and trigger 0 additional probes
	probesBeforeWarm := trajProbes.Load()
	for i := 0; i < 5; i++ {
		dur, n := callList()
		if n != totalSessions {
			t.Fatalf("warm call %d count=%d, want %d", i, n, totalSessions)
		}
		if dur > 100*time.Millisecond {
			t.Fatalf("warm 500-session call %d took %v (expected <100ms)", i, dur)
		}
	}
	if delta := trajProbes.Load() - probesBeforeWarm; delta != 0 {
		t.Fatalf("expected 0 probes on cached 500-session calls, got %d", delta)
	}

	// Even if we explicitly pre-populate enrichment for all 100 old plan sessions and clear
	// the 50-slot trajCache + invalidate enrichedListCache, a fresh full enrichment pass must NOT re-probe them!
	for i := 100; i < 200; i++ {
		cid := fmt.Sprintf("qa1-sess-%04d", i)
		modTime := baseTime.Add(-time.Duration(i) * time.Minute).Format(time.RFC3339)
		defaultSummaryEnrichment.RecordFromDetails(cid, 10, modTime, "CASCADE_RUN_STATUS_IDLE", TrajectoryDetails{
			CascadeID:  cid,
			Title:      fmt.Sprintf("Session Title %04d", i),
			Status:     "CASCADE_RUN_STATUS_IDLE",
			TotalSteps: 10,
		}, false)
	}
	for i := 0; i < 5; i++ {
		cid := fmt.Sprintf("qa1-sess-%04d", i)
		modTime := baseTime.Add(-time.Duration(i) * time.Minute).Format(time.RFC3339)
		defaultSummaryEnrichment.RecordFromDetails(cid, 10, modTime, "CASCADE_RUN_STATUS_IDLE", TrajectoryDetails{
			CascadeID:  cid,
			Title:      fmt.Sprintf("Session Title %04d", i),
			Status:     "CASCADE_RUN_STATUS_IDLE",
			TotalSteps: 10,
		}, false)
	}
	defaultTrajCache.trajCacheMu.Lock()
	clear(defaultTrajCache.trajCache)
	defaultTrajCache.trajCacheMu.Unlock()
	p.invalidateEnrichedListCache()

	probesBeforeReEnrich := trajProbes.Load()
	reDur, reCount := callList()
	time.Sleep(100 * time.Millisecond)
	if reCount != totalSessions {
		t.Fatalf("re-enrich count=%d, want %d", reCount, totalSessions)
	}
	if reDur > 250*time.Millisecond {
		t.Fatalf("full 500-session re-enrichment took %v (expected <250ms)", reDur)
	}
	if delta := trajProbes.Load() - probesBeforeReEnrich; delta != 0 {
		t.Fatalf("expected 0 re-probes after SummaryEnrichmentStore converged (even with empty 50-slot trajCache), got %d", delta)
	}
}

// QA-2: 25 unread errored conversations must surface hasError=true + CASCADE_RUN_STATUS_ERROR
// on BOTH /api/ (iOS/PWA) and /exa... (Desktop Web) WITHOUT opening them, and MUST survive
// >120s idle time, 50-slot trajCache eviction, and full gateway restart via disk reload.
func TestQA2_UnreadErrorsDetectedWithoutOpeningAndPersistedAcrossRestart(t *testing.T) {
	tmpHome := testutil.TempHome(t)
	storePath := filepath.Join(tmpHome, ".multigravity", "summary_enrichment.json")
	defaultSummaryEnrichment.ResetForTest(storePath)
	t.Cleanup(func() { defaultSummaryEnrichment.ResetForTest("") })

	const errCount = 25
	summariesMap := make(map[string]map[string]any, errCount)
	baseTime := time.Now().UTC().Add(-1 * time.Hour).Truncate(time.Second)
	for i := 0; i < errCount; i++ {
		cid := fmt.Sprintf("qa2-unread-err-%02d", i)
		summariesMap[cid] = map[string]any{
			"summary":          fmt.Sprintf("Unread Broken Task %02d", i),
			"status":           "CASCADE_RUN_STATUS_IDLE", // Upstream omits error status in list!
			"stepCount":        3,
			"lastModifiedTime": baseTime.Add(-time.Duration(i) * time.Minute).Format(time.RFC3339),
			"annotations": map[string]any{
				"title": fmt.Sprintf("Unread Broken Task %02d", i),
				// No lastUserViewTime -> unread!
			},
		}
	}
	listPayload, _ := json.Marshal(map[string]any{"trajectorySummaries": summariesMap})

	var trajFetches atomic.Int64
	p, _ := newMockTLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			_, _ = w.Write(listPayload)
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
			trajFetches.Add(1)
			var req struct {
				CascadeID string `json:"cascadeId"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			_, _ = fmt.Fprintf(w, `{
				"status": "CASCADE_RUN_STATUS_IDLE",
				"numTotalSteps": 3,
				"trajectory": {
					"cascadeId": %q,
					"steps": [
						{"type":"CORTEX_STEP_TYPE_USER_INPUT","status":"CORTEX_STEP_STATUS_DONE"},
						{"type":"CORTEX_STEP_TYPE_PLANNER_RESPONSE","status":"CORTEX_STEP_STATUS_DONE"},
						{"type":"CORTEX_STEP_TYPE_ERROR_MESSAGE","status":"CORTEX_STEP_STATUS_ERROR","errorMessage":{"error":{"shortError":"upstream tool crash %s"}}}
					]
				}
			}`, req.CascadeID, req.CascadeID)
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	})

	fetchAndCountErrors := func(path string) int {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{}`))
		p.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status=%d", path, rec.Code)
		}
		var out struct {
			TrajectorySummaries map[string]struct {
				Status       string `json:"status"`
				HasError     bool   `json:"hasError"`
				ErrorMessage string `json:"errorMessage"`
			} `json:"trajectorySummaries"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, item := range out.TrajectorySummaries {
			if item.HasError && item.Status == "CASCADE_RUN_STATUS_ERROR" && item.ErrorMessage != "" {
				n++
			}
		}
		return n
	}

	// 1. Trigger via Desktop Web path (/exa.language_server_pb..., NOT /api/!)
	_ = fetchAndCountErrors("/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories")

	// Wait for priority P2 unread waves (12 + 12 + 1) to drain automatically
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		p.invalidateEnrichedListCache()
		if fetchAndCountErrors("/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories") == errCount {
			break
		}
		time.Sleep(40 * time.Millisecond)
	}

	if got := fetchAndCountErrors("/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories"); got != errCount {
		t.Fatalf("Desktop Web: expected all %d unread errors detected without opening, got %d", errCount, got)
	}
	if got := fetchAndCountErrors("/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories"); got != errCount {
		t.Fatalf("API client: expected all %d unread errors detected without opening, got %d", errCount, got)
	}

	// 2. Simulate >120s idle expiry + complete 50-slot trajCache eviction
	past := time.Now().Add(-180 * time.Second)
	for i := 0; i < errCount; i++ {
		defaultSummaryEnrichment.SetFetchedAtForTest(fmt.Sprintf("qa2-unread-err-%02d", i), past)
	}
	defaultTrajCache.trajCacheMu.Lock()
	clear(defaultTrajCache.trajCache)
	defaultTrajCache.trajCacheMu.Unlock()
	p.invalidateEnrichedListCache()

	fetchesAfter120s := trajFetches.Load()
	if got := fetchAndCountErrors("/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories"); got != errCount {
		t.Fatalf("After 180s idle + trajCache eviction: expected %d errors preserved, got %d", errCount, got)
	}
	if delta := trajFetches.Load() - fetchesAfter120s; delta != 0 {
		t.Fatalf("expected 0 upstream fetches after 180s idle (SummaryEnrichmentStore hit), got %d", delta)
	}

	// 3. Flush to disk and simulate full gateway restart (reload SummaryEnrichmentStore from summary_enrichment.json)
	if err := defaultSummaryEnrichment.Flush(); err != nil {
		t.Fatalf("Flush failed: %v", err)
	}
	defaultSummaryEnrichment.ResetForTest(storePath) // drops RAM entries, forces reload from storePath
	p.invalidateEnrichedListCache()

	fetchesAfterRestart := trajFetches.Load()
	if got := fetchAndCountErrors("/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories"); got != errCount {
		t.Fatalf("After simulated restart: expected %d errors restored from disk, got %d", errCount, got)
	}
	if delta := trajFetches.Load() - fetchesAfterRestart; delta != 0 {
		t.Fatalf("expected 0 upstream fetches after restart reload, got %d", delta)
	}
}

// QA-4: Account switch invalidates all caches, bumps AccountEpoch, and pushes account_switched
// immediately over /gateway/events (for both manual switch and external IDE switch detection).
func TestQA4_AccountSwitchInvalidatesAllCachesAndBroadcastsEvent(t *testing.T) {
	p := &Proxy{wsConns: map[*websocket.Conn]struct{}{}}
	gw := httptest.NewServer(http.HandlerFunc(p.HandleEvents))
	defer gw.Close()

	c, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(gw.URL, "http")+"?delta=1", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	frames := make(chan eventsFrame, 16)
	go func() {
		defer close(frames)
		for {
			var f eventsFrame
			if err := c.ReadJSON(&f); err != nil {
				return
			}
			frames <- f
		}
	}()

	// Consume hello
	select {
	case h := <-frames:
		if h.Type != "hello" {
			t.Fatalf("expected hello, got %+v", h)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for hello")
	}

	// Warm gateway caches
	p.authStatusCacheMu.Lock()
	p.authStatusCacheBody = []byte(`{"email":"old@example.com"}`)
	p.authStatusCachedAt = time.Now()
	p.authStatusCacheMu.Unlock()
	p.nuxCacheMu.Lock()
	p.nuxCacheBody = []byte(`{"nux":true}`)
	p.nuxCachedAt = time.Now()
	p.nuxCacheMu.Unlock()
	p.userStatusMu.Lock()
	p.cachedUserEmail = "old@example.com"
	p.cachedUserAt = time.Now()
	p.userStatusMu.Unlock()

	epochBefore := cockpit.CurrentAccountEpoch()
	newEpoch := p.InvalidateAllAccountCaches("new-user@example.com", "manual_switch")
	if newEpoch <= epochBefore {
		t.Fatalf("expected epoch to advance beyond %d, got %d", epochBefore, newEpoch)
	}

	// Verify caches were wiped
	p.authStatusCacheMu.RLock()
	authCleared := len(p.authStatusCacheBody) == 0
	p.authStatusCacheMu.RUnlock()
	p.nuxCacheMu.RLock()
	nuxCleared := len(p.nuxCacheBody) == 0
	p.nuxCacheMu.RUnlock()
	p.userStatusMu.RLock()
	userCleared := p.cachedUserEmail == ""
	p.userStatusMu.RUnlock()
	if !authCleared || !nuxCleared || !userCleared {
		t.Fatalf("caches not cleared: auth=%v nux=%v user=%v", authCleared, nuxCleared, userCleared)
	}

	// Verify account_switched WS frame pushed immediately
	select {
	case f := <-frames:
		if f.Type != "account_switched" || f.Account == nil || f.Account.Email != "new-user@example.com" || f.Account.Epoch != newEpoch || f.Account.Reason != "manual_switch" {
			t.Fatalf("unexpected account_switched frame: %+v", f)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for account_switched frame")
	}

	// Verify external switch auto-detection via ObserveLiveAccountEmail
	p.ObserveLiveAccountEmail("external-user@example.com")
	select {
	case f := <-frames:
		if f.Type != "account_switched" || f.Account == nil || f.Account.Email != "external-user@example.com" || f.Account.Reason != "external_switch" {
			t.Fatalf("unexpected external_switch frame: %+v", f)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for external_switch account_switched frame")
	}

	// Ensure HandleEvents unsubscribes cleanly before returning so subsequent tests mutating
	// package-level eventsPollInterval do not race with this test's detector goroutine.
	_ = c.Close()
	gw.Close()
	for range frames {
	}
}

// QA-6: ETag / 304 Not Modified on GetAllCascadeTrajectories AND /gateway/events?delta=1
// incremental summaries_delta push while legacy clients keep receiving standard "changed" frames.
func TestQA6_ETag304AndSummariesDeltaWithLegacyFallback(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping multi-session ETag/delta polling test in short mode")
	}
	tmpHome := testutil.TempHome(t)
	defaultSummaryEnrichment.ResetForTest(filepath.Join(tmpHome, ".multigravity", "summary_enrichment.json"))
	t.Cleanup(func() { defaultSummaryEnrichment.ResetForTest("") })

	// Note: invalidateAllTrajectories() nudges the events detector immediately (<=400ms),
	// so we do not need to mutate package-level eventsPollInterval/eventsNudgeSpacing.

	var mu sync.Mutex
	summaries := make(map[string]map[string]any, 20)
	baseTime := time.Now().UTC().Add(-1 * time.Hour).Truncate(time.Second)
	for i := 0; i < 20; i++ {
		cid := fmt.Sprintf("qa6-cid-%02d", i)
		mod := baseTime.Add(-time.Duration(i) * time.Minute)
		summaries[cid] = map[string]any{
			"summary":          fmt.Sprintf("Item %02d", i),
			"status":           "CASCADE_RUN_STATUS_IDLE",
			"stepCount":        4,
			"lastModifiedTime": mod.Format(time.RFC3339),
			"annotations": map[string]any{
				"title":            fmt.Sprintf("Item %02d", i),
				"lastUserViewTime": mod.Add(5 * time.Second).Format(time.RFC3339),
			},
		}
	}

	p, _ := newMockTLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories") {
			mu.Lock()
			b, _ := json.Marshal(map[string]any{"trajectorySummaries": summaries})
			mu.Unlock()
			_, _ = w.Write(b)
			return
		}
		_, _ = w.Write([]byte(`{"status":"CASCADE_RUN_STATUS_IDLE","numTotalSteps":4,"trajectory":{"steps":[]}}`))
	})

	// 1. First list fetch returns 200 OK with ETag
	rec1 := httptest.NewRecorder()
	p.ServeHTTP(rec1, httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader(`{}`)))
	if rec1.Code != http.StatusOK {
		t.Fatalf("first fetch status=%d", rec1.Code)
	}
	etag1 := rec1.Header().Get("ETag")
	if !strings.HasPrefix(etag1, `W/"mgy-`) {
		t.Fatalf("expected weak mgy ETag, got %q", etag1)
	}

	// 2. Conditional fetch with matching If-None-Match returns 304 Not Modified with 0 bytes
	req304 := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader(`{}`))
	req304.Header.Set("If-None-Match", etag1)
	rec304 := httptest.NewRecorder()
	p.ServeHTTP(rec304, req304)
	if rec304.Code != http.StatusNotModified || rec304.Body.Len() != 0 {
		t.Fatalf("expected 304 with 0 body bytes, got code=%d len=%d", rec304.Code, rec304.Body.Len())
	}

	// 3. Connect BOTH a ?delta=1 client AND a legacy client to /gateway/events
	gw := httptest.NewServer(http.HandlerFunc(p.HandleEvents))
	defer gw.Close()

	dial := func(query string) (*websocket.Conn, chan eventsFrame) {
		c, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(gw.URL, "http")+query, nil)
		if err != nil {
			t.Fatal(err)
		}
		ch := make(chan eventsFrame, 16)
		go func() {
			defer close(ch)
			for {
				var f eventsFrame
				if err := c.ReadJSON(&f); err != nil {
					return
				}
				ch <- f
			}
		}()
		return c, ch
	}

	deltaConn, deltaFrames := dial("?delta=1")
	defer deltaConn.Close()
	legacyConn, legacyFrames := dial("")
	defer legacyConn.Close()

	// Drain initial hello frames
	hDelta := <-deltaFrames
	hLegacy := <-legacyFrames
	if hDelta.Type != "hello" || hLegacy.Type != "hello" {
		t.Fatalf("expected hello frames, got delta=%+v legacy=%+v", hDelta, hLegacy)
	}

	// Seed baseline via /api/ list call at current rev
	recSeed := httptest.NewRecorder()
	p.ServeHTTP(recSeed, httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader(`{}`)))
	if recSeed.Code != http.StatusOK {
		t.Fatalf("seed fetch failed: %d", recSeed.Code)
	}

	// Wait briefly for detector baseline to settle
	time.Sleep(120 * time.Millisecond)

	// 4. Mutate 1 session (qa6-cid-05) and remove 1 session (qa6-cid-19)
	mu.Lock()
	summaries["qa6-cid-05"]["status"] = "CASCADE_RUN_STATUS_RUNNING"
	summaries["qa6-cid-05"]["stepCount"] = 5
	delete(summaries, "qa6-cid-19")
	mu.Unlock()
	p.invalidateAllTrajectories()

	// Delta client MUST receive summaries_delta with ONLY qa6-cid-05 upserted and qa6-cid-19 removed
	var gotDelta *eventsFrame
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case f := <-deltaFrames:
			if f.Type == "summaries_delta" {
				cp := f
				gotDelta = &cp
				goto checkDelta
			}
		case <-time.After(100 * time.Millisecond):
		}
	}
checkDelta:
	if gotDelta == nil || gotDelta.SummariesDelta == nil {
		t.Fatalf("delta client did not receive summaries_delta frame")
	}
	if _, ok := gotDelta.SummariesDelta.Upserted["qa6-cid-05"]; !ok || len(gotDelta.SummariesDelta.Upserted) != 1 {
		t.Fatalf("expected only qa6-cid-05 upserted, got keys=%v", gotDelta.SummariesDelta.Upserted)
	}
	if len(gotDelta.SummariesDelta.Removed) != 1 || gotDelta.SummariesDelta.Removed[0] != "qa6-cid-19" {
		t.Fatalf("expected removed=[qa6-cid-19], got %v", gotDelta.SummariesDelta.Removed)
	}

	// Legacy client MUST receive standard "changed" frame (never summaries_delta)
	var gotLegacyChanged bool
	deadline2 := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline2) {
		select {
		case f := <-legacyFrames:
			if f.Type == "summaries_delta" {
				t.Fatalf("legacy client unexpectedly received summaries_delta")
			}
			if f.Type == "changed" {
				gotLegacyChanged = true
				goto checkETagChange
			}
		case <-time.After(100 * time.Millisecond):
		}
	}
checkETagChange:
	if !gotLegacyChanged {
		t.Fatalf("legacy client did not receive changed frame")
	}

	// 5. Conditional fetch with old ETag must now return 200 OK with a NEW ETag
	reqAfter := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader(`{}`))
	reqAfter.Header.Set("If-None-Match", etag1)
	recAfter := httptest.NewRecorder()
	p.ServeHTTP(recAfter, reqAfter)
	if recAfter.Code != http.StatusOK {
		t.Fatalf("expected 200 after list mutation, got %d", recAfter.Code)
	}
	if etag2 := recAfter.Header().Get("ETag"); etag2 == "" || etag2 == etag1 {
		t.Fatalf("expected updated ETag different from %q, got %q", etag1, etag2)
	}
}
