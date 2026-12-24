package proxy

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/testutil"
)

func newBenchLSProxy(tb testing.TB, handler http.HandlerFunc) *Proxy {
	tb.Helper()
	srv := httptest.NewTLSServer(handler)
	p := &Proxy{
		shortClient:  srv.Client(),
		mediumClient: srv.Client(),
		longClient:   srv.Client(),
		activePort:   srv.Listener.Addr().(*net.TCPAddr).Port,
		activeScheme: "https",
		activeToken:  "test-token",
	}
	tb.Cleanup(func() {
		p.Shutdown()
		srv.Close()
	})
	return p
}

func buildBenchTrajectoriesJSON(n int, parentID, sideID string) []byte {
	summaries := make(map[string]interface{}, n+2)
	for i := 0; i < n; i++ {
		id := fmt.Sprintf("00000000-0000-0000-0000-%012d", i+1)
		summaries[id] = map[string]interface{}{
			"status":           "CASCADE_RUN_STATUS_IDLE",
			"stepCount":        12 + i%50,
			"summary":          fmt.Sprintf("Historical conversation title %d with some realistic length", i),
			"createdTime":      "2026-10-01T10:00:00Z",
			"lastModifiedTime": "2026-10-02T10:00:00Z",
			"archived":         i >= 100,
			"annotations": map[string]interface{}{
				"title": fmt.Sprintf("Historical conversation title %d", i),
			},
		}
	}
	if parentID != "" {
		ann := map[string]interface{}{
			"title": "Active Parent Session",
		}
		if sideID != "" {
			ann["sideQuestionCascadeIds"] = []string{sideID}
			ann["sideQuestionTitles"] = map[string]string{sideID: "Quick check on locking"}
			summaries[sideID] = map[string]interface{}{
				"status":           "CASCADE_RUN_STATUS_IDLE",
				"stepCount":        4,
				"summary":          "Quick check on locking",
				"trajectoryType":   "CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION",
				"createdTime":      "2026-12-20T10:00:00Z",
				"lastModifiedTime": "2026-12-20T10:01:00Z",
			}
		}
		summaries[parentID] = map[string]interface{}{
			"status":           "CASCADE_RUN_STATUS_RUNNING",
			"stepCount":        25,
			"summary":          "Active Parent Session",
			"createdTime":      "2026-12-20T09:00:00Z",
			"lastModifiedTime": "2026-12-20T10:02:00Z",
			"annotations":      ann,
		}
	}
	b, _ := json.Marshal(map[string]interface{}{"trajectorySummaries": summaries})
	return b
}

func TestSideQuestionLiveSignature_ReusesCacheAndHonorsContext(t *testing.T) {
	setupIsolatedProxyHome(t)
	parentID := "11111111-aaaa-bbbb-cccc-000000000001"
	sideID := "22222222-aaaa-bbbb-cccc-000000000002"
	body := buildBenchTrajectoriesJSON(20, parentID, sideID)

	var rpcHits atomic.Int64
	p := newBenchLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories") {
			rpcHits.Add(1)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(body)
			return
		}
		http.NotFound(w, r)
	})

	// 1. Repeated calls within allTrajectoriesTTL must hit upstream only once and preserve cached raw body.
	sig1 := p.sideQuestionLiveSignatureContext(context.Background(), parentID)
	if !strings.Contains(sig1, sideID+":CASCADE_RUN_STATUS_IDLE:4:Quick check on locking;") {
		t.Fatalf("unexpected sig1: %q", sig1)
	}
	for i := 0; i < 5; i++ {
		if sig := p.sideQuestionLiveSignatureContext(context.Background(), parentID); sig != sig1 {
			t.Fatalf("call %d signature drift: got %q want %q", i, sig, sig1)
		}
	}
	if got := rpcHits.Load(); got != 1 {
		t.Fatalf("upstream GetAllCascadeTrajectories RPC hits = %d, want 1 (cache bypass regression)", got)
	}

	// 2. Cold call with an already-canceled context must return immediately without blocking on a slow upstream.
	blockCh := make(chan struct{})
	defer close(blockCh)
	pSlow := newBenchLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-blockCh:
		case <-r.Context().Done():
		}
	})
	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	start := time.Now()
	if sig := pSlow.sideQuestionLiveSignatureContext(canceledCtx, parentID); sig != "" {
		t.Fatalf("expected empty sig on canceled context, got %q", sig)
	}
	if elapsed := time.Since(start); elapsed > 200*time.Millisecond {
		t.Fatalf("sideQuestionLiveSignatureContext ignored canceled ctx (took %v)", elapsed)
	}
}

func TestCollectSideQuestionEntries_SubsetDecodeParity(t *testing.T) {
	setupIsolatedProxyHome(t)
	parentID := "33333333-aaaa-bbbb-cccc-000000000003"
	activeSideID := "44444444-aaaa-bbbb-cccc-000000000004"
	staleSideID := "55555555-aaaa-bbbb-cccc-000000000005"
	promotedSideID := "66666666-aaaa-bbbb-cccc-000000000006"

	t.Cleanup(func() {
		defaultBtwTracker.remove(activeSideID)
		defaultBtwTracker.remove(staleSideID)
		defaultBtwTracker.remove(promotedSideID)
	})

	defaultBtwTracker.record(BtwSideQuestionEntry{
		CascadeID:       staleSideID,
		ParentCascadeID: parentID,
		Title:           "Deleted upstream",
		CreatedAt:       "2026-01-01T00:00:00Z",
	})
	defaultBtwTracker.record(BtwSideQuestionEntry{
		CascadeID:       promotedSideID,
		ParentCascadeID: parentID,
		Title:           "Promoted standalone",
		CreatedAt:       time.Now().UTC().Format(time.RFC3339),
	})

	body, _ := json.Marshal(map[string]interface{}{
		"trajectorySummaries": map[string]interface{}{
			parentID: map[string]interface{}{
				"status":  "CASCADE_RUN_STATUS_IDLE",
				"summary": "Parent",
				"annotations": map[string]interface{}{
					"sideQuestionCascadeIds": []string{activeSideID},
					"sideQuestionTitles":     map[string]string{activeSideID: "Active side question"},
				},
			},
			activeSideID: map[string]interface{}{
				"status":         "CASCADE_RUN_STATUS_RUNNING",
				"stepCount":      2,
				"summary":        "Active side question",
				"trajectoryType": "CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION",
				"createdTime":    "2026-12-20T10:00:00Z",
			},
			promotedSideID: map[string]interface{}{
				"status":         "CASCADE_RUN_STATUS_IDLE",
				"stepCount":      5,
				"summary":        "Promoted standalone",
				"trajectoryType": "CORTEX_TRAJECTORY_TYPE_CASCADE",
			},
		},
	})
	var rpcHits atomic.Int64
	p := newBenchLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories") {
			rpcHits.Add(1)
			_, _ = w.Write(body)
			return
		}
		_, _ = w.Write([]byte(`{"status":"CASCADE_RUN_STATUS_RUNNING","trajectory":{"steps":[]}}`))
	})
	port, token := p.ActiveUpstream()
	items := p.collectSideQuestionEntries(context.Background(), parentID, port, token)
	if len(items) != 1 || items[0].CascadeID != activeSideID {
		t.Fatalf("expected only active side question %q, got %+v", activeSideID, items)
	}
	if items[0].Status != "CASCADE_RUN_STATUS_RUNNING" || items[0].Title != "Active side question" {
		t.Fatalf("unexpected item metadata: %+v", items[0])
	}
	if _, ok := defaultBtwTracker.getSide(staleSideID); ok {
		t.Fatal("stale deleted side question should have been pruned from tracker")
	}
	if _, ok := defaultBtwTracker.getSide(promotedSideID); ok {
		t.Fatal("promoted standalone side question should have been pruned from tracker")
	}
	if rpcHits.Load() != 1 {
		t.Fatalf("expected 1 GetAllCascadeTrajectories RPC, got %d", rpcHits.Load())
	}
}

func BenchmarkSideQuestionLiveSignature_500Convs(b *testing.B) {
	parentID := "aaaaaaaa-1111-2222-3333-444444444444"
	sideID := "bbbbbbbb-1111-2222-3333-444444444444"
	body := buildBenchTrajectoriesJSON(500, parentID, sideID)
	var rpcHits atomic.Int64
	p := newBenchLSProxy(b, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories") {
			rpcHits.Add(1)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(body)
			return
		}
		http.NotFound(w, r)
	})
	if sig := p.sideQuestionLiveSignature(parentID); sig == "" {
		b.Fatal("expected non-empty sideQuestionLiveSignature")
	}
	rpcHits.Store(0)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if sig := p.sideQuestionLiveSignature(parentID); sig == "" {
			b.Fatal("expected non-empty signature")
		}
	}
	b.StopTimer()
	b.ReportMetric(float64(rpcHits.Load())/float64(b.N), "rpcs/op")
}

func BenchmarkCollectSideQuestionEntries_500Convs(b *testing.B) {
	parentID := "cccccccc-1111-2222-3333-444444444444"
	body := buildBenchTrajectoriesJSON(500, parentID, "")
	p := newBenchLSProxy(b, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(body)
	})
	port, token := p.ActiveUpstream()
	_ = p.collectSideQuestionEntries(context.Background(), parentID, port, token)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		items := p.collectSideQuestionEntries(context.Background(), parentID, port, token)
		if len(items) != 0 {
			b.Fatalf("expected 0 side questions, got %d", len(items))
		}
	}
}

func BenchmarkSummariesDeltaSingleChange_AutoTitleEnabled(b *testing.B) {
	testutil.TempHome(b)
	p := &Proxy{
		lsModelResponseHook: func(ctx context.Context, prompt, modelEnum string) (string, error) {
			return "翻译标题", nil
		},
	}
	on := true
	zh := "zh-Hans"
	builtin := AIAssistEngineBuiltin
	if _, err := p.aiAssistPrefs.Update(AIAssistPrefsPatch{
		EngineMode:            &builtin,
		TitleTranslateEnabled: &on,
		TitleTranslateLang:    &zh,
	}); err != nil {
		b.Fatalf("enable title translation: %v", err)
	}

	const totalConvs = 100
	baseEntries := make(map[string]json.RawMessage, totalConvs)
	for i := 0; i < totalConvs; i++ {
		id := fmt.Sprintf("11111111-1111-1111-1111-%012d", i+1)
		raw, _ := json.Marshal(map[string]interface{}{
			"status":           "CASCADE_RUN_STATUS_IDLE",
			"stepCount":        10 + i,
			"summary":          fmt.Sprintf("Benchmark Conversation %d", i),
			"createdTime":      "2026-01-01T10:00:00Z",
			"lastModifiedTime": fmt.Sprintf("2026-01-02T10:%02d:%02dZ", i/60, i%60),
			"archived":         i >= 80,
		})
		baseEntries[id] = raw
	}
	// Toggle 1 entry each iteration while 99 historical entries remain unchanged.
	toggleA := json.RawMessage(`{"status":"CASCADE_RUN_STATUS_RUNNING","stepCount":101,"summary":"Active A","createdTime":"2026-01-01T10:00:00Z","lastModifiedTime":"2026-01-02T12:00:01Z"}`)
	toggleB := json.RawMessage(`{"status":"CASCADE_RUN_STATUS_RUNNING","stepCount":102,"summary":"Active B","createdTime":"2026-01-01T10:00:00Z","lastModifiedTime":"2026-01-02T12:00:02Z"}`)
	warmIdx := buildTrajectoriesIndexFromMap(baseEntries)
	_, _, _, _, err := p.enrichRawTrajectoriesEntries(
		context.Background(), baseEntries, nil, warmIdx, 0, "", true, false, false, false, "zh-CN", true,
	)
	if err != nil {
		b.Fatalf("warm enrich failed: %v", err)
	}

	entries := make(map[string]json.RawMessage, totalConvs)
	for k, v := range baseEntries {
		entries[k] = v
	}
	sigA := hashRawSummaryBytes(toggleA)
	sigB := hashRawSummaryBytes(toggleB)
	toggledID := "11111111-1111-1111-1111-000000000001"
	idxA := &allTrajectoriesParsed{sigByID: make(map[string]uint64, len(warmIdx.sigByID))}
	idxB := &allTrajectoriesParsed{sigByID: make(map[string]uint64, len(warmIdx.sigByID))}
	for k, v := range warmIdx.sigByID {
		idxA.sigByID[k] = v
		idxB.sigByID[k] = v
	}
	idxA.sigByID[toggledID] = sigA
	idxB.sigByID[toggledID] = sigB

	hitsBefore := p.enrichedList.perIDHits.Load()
	b.ReportAllocs()
	b.ResetTimer()
	for n := 0; n < b.N; n++ {
		var curIdx *allTrajectoriesParsed
		if n%2 == 0 {
			entries[toggledID] = toggleA
			curIdx = idxA
		} else {
			entries[toggledID] = toggleB
			curIdx = idxB
		}
		_, _, _, _, err := p.enrichRawTrajectoriesEntries(
			context.Background(), entries, nil, curIdx, 0, "", true, false, false, false, "zh-CN", true,
		)
		if err != nil {
			b.Fatal(err)
		}
	}
	b.StopTimer()
	p.Shutdown()
	b.ReportMetric(float64(p.enrichedList.perIDHits.Load()-hitsBefore)/float64(b.N), "perid_hits/op")
}

func TestAutoTitleEnabled_PerIDCacheHitsHistoricalAndTranslatesNew(t *testing.T) {
	setupIsolatedProxyHome(t)
	var translateCalls atomic.Int32
	p := &Proxy{
		lsModelResponseHook: func(ctx context.Context, prompt, modelEnum string) (string, error) {
			translateCalls.Add(1)
			return "新会话中文标题", nil
		},
	}
	t.Cleanup(p.Shutdown)
	on := true
	zh := "zh-Hans"
	builtin := AIAssistEngineBuiltin
	if _, err := p.aiAssistPrefs.Update(AIAssistPrefsPatch{
		EngineMode:            &builtin,
		TitleTranslateEnabled: &on,
		TitleTranslateLang:    &zh,
	}); err != nil {
		t.Fatalf("enable title translation: %v", err)
	}
	enabledAt, err := time.Parse(time.RFC3339, p.AIAssistPrefs().TitleTranslateEnabledAt)
	if err != nil {
		t.Fatalf("parse enabledAt: %v", err)
	}

	rawEntries := make(map[string]json.RawMessage, 12)
	for i := 0; i < 10; i++ {
		id := fmt.Sprintf("22222222-1111-1111-1111-%012d", i+1)
		raw, _ := json.Marshal(map[string]interface{}{
			"status":           "CASCADE_RUN_STATUS_IDLE",
			"stepCount":        5 + i,
			"summary":          fmt.Sprintf("Old Historical English Session %d", i),
			"createdTime":      enabledAt.Add(-2 * time.Hour).Format(time.RFC3339),
			"lastModifiedTime": enabledAt.Add(-1 * time.Hour).Format(time.RFC3339),
		})
		rawEntries[id] = raw
	}
	// Post-enablement already-Chinese conversation should also be perID-cacheable.
	zhID := "22222222-1111-1111-1111-000000000099"
	rawEntries[zhID], _ = json.Marshal(map[string]interface{}{
		"status":           "CASCADE_RUN_STATUS_IDLE",
		"stepCount":        3,
		"summary":          "已经是中文标题的会话",
		"createdTime":      enabledAt.Add(time.Minute).Format(time.RFC3339),
		"lastModifiedTime": enabledAt.Add(2 * time.Minute).Format(time.RFC3339),
	})
	idx := buildTrajectoriesIndexFromMap(rawEntries)

	// 1st pass warms perIDCache.
	if _, _, _, _, err := p.enrichRawTrajectoriesEntries(context.Background(), rawEntries, nil, idx, 0, "", true, false, false, false, "zh-CN", false); err != nil {
		t.Fatalf("warm enrich: %v", err)
	}
	hitsBefore := p.enrichedList.perIDHits.Load()

	// Add a brand-new post-enablement English conversation and re-enrich.
	newID := "22222222-1111-1111-1111-000000000100"
	rawEntries[newID], _ = json.Marshal(map[string]interface{}{
		"status":           "CASCADE_RUN_STATUS_IDLE",
		"stepCount":        2,
		"summary":          "Brand New English Debugging Session",
		"createdTime":      enabledAt.Add(3 * time.Minute).Format(time.RFC3339),
		"lastModifiedTime": enabledAt.Add(4 * time.Minute).Format(time.RFC3339),
	})
	idx2 := buildTrajectoriesIndexFromMap(rawEntries)
	if _, _, _, _, err := p.enrichRawTrajectoriesEntries(context.Background(), rawEntries, nil, idx2, 0, "", true, false, false, false, "zh-CN", false); err != nil {
		t.Fatalf("second enrich: %v", err)
	}
	hitsDelta := p.enrichedList.perIDHits.Load() - hitsBefore
	if hitsDelta < 11 {
		t.Fatalf("expected all 11 historical/Chinese entries to hit perIDCache, got %d hits", hitsDelta)
	}

	// Verify the brand-new English conversation was queued into titleTranslator.pendingAuto.
	p.titleTranslator.mu.Lock()
	_, queued := p.titleTranslator.pendingAuto[newID]
	_, inFlight := p.titleTranslator.inFlightAuto[newID]
	_, handled := p.titleTranslator.handled[newID]
	p.titleTranslator.mu.Unlock()
	if !queued && !inFlight && !handled {
		t.Fatalf("expected new post-enablement English conversation %q to be scheduled for auto-title translation", newID)
	}
}

func TestFetchWatcherCascadeSnapshot_HierarchyCacheParity(t *testing.T) {
	setupIsolatedProxyHome(t)
	parentID := "33333333-1111-1111-1111-000000000001"
	subID := "33333333-1111-1111-1111-000000000002"
	hiddenID := "33333333-1111-1111-1111-000000000003"

	hierarchyMu.Lock()
	prevSub, hadSub := hierarchyCache[subID]
	prevHidden, hadHidden := hierarchyCache[hiddenID]
	hierarchyCache[subID] = hierarchyMeta{parentID: parentID, depth: 1}
	hierarchyCache[hiddenID] = hierarchyMeta{hiddenAlways: true}
	hierarchyMu.Unlock()
	t.Cleanup(func() {
		hierarchyMu.Lock()
		if hadSub {
			hierarchyCache[subID] = prevSub
		} else {
			delete(hierarchyCache, subID)
		}
		if hadHidden {
			hierarchyCache[hiddenID] = prevHidden
		} else {
			delete(hierarchyCache, hiddenID)
		}
		hierarchyMu.Unlock()
	})

	body, _ := json.Marshal(map[string]interface{}{
		"trajectorySummaries": map[string]interface{}{
			parentID: map[string]interface{}{
				"status":           "CASCADE_RUN_STATUS_IDLE",
				"stepCount":        5,
				"summary":          "Parent Session",
				"lastModifiedTime": time.Now().UTC().Format(time.RFC3339),
			},
			subID: map[string]interface{}{
				"status":           "CASCADE_RUN_STATUS_RUNNING",
				"stepCount":        2,
				"summary":          "Subagent Session",
				"lastModifiedTime": time.Now().UTC().Format(time.RFC3339),
			},
			hiddenID: map[string]interface{}{
				"status":           "CASCADE_RUN_STATUS_IDLE",
				"stepCount":        1,
				"summary":          "Hidden Session",
				"lastModifiedTime": time.Now().UTC().Format(time.RFC3339),
			},
		},
	})
	p := newBenchLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories") {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(body)
			return
		}
		http.NotFound(w, r)
	})

	snap, err := p.FetchWatcherCascadeSnapshot(time.Minute, time.Now())
	if err != nil {
		t.Fatalf("FetchWatcherCascadeSnapshot: %v", err)
	}
	if _, ok := snap.Summaries[parentID]; !ok {
		t.Fatalf("expected parent %q in summaries", parentID)
	}
	if _, ok := snap.Summaries[subID]; ok {
		t.Fatalf("expected cached subagent %q to be filtered from root summaries", subID)
	}
	if _, ok := snap.Summaries[hiddenID]; ok {
		t.Fatalf("expected cached hidden conversation %q to be filtered from summaries", hiddenID)
	}
	if !snap.RunningSubagents[parentID] {
		t.Fatalf("expected parent %q to inherit running subagent state from cached hierarchy", parentID)
	}
}

func BenchmarkFetchWatcherCascadeSnapshot_200Cached(b *testing.B) {
	testutil.TempHome(b)
	body := buildBenchTrajectoriesJSON(200, "", "")
	p := newBenchLSProxy(b, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories") {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(body)
			return
		}
		http.NotFound(w, r)
	})
	// Warm snapshot + hierarchyCache once.
	if _, err := p.FetchWatcherCascadeSnapshot(time.Minute, time.Now()); err != nil {
		b.Fatalf("warm FetchWatcherCascadeSnapshot: %v", err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		snap, err := p.FetchWatcherCascadeSnapshot(time.Minute, time.Now())
		if err != nil || len(snap.Summaries) != 200 {
			b.Fatalf("unexpected snap: err=%v len=%d", err, len(snap.Summaries))
		}
	}
}
