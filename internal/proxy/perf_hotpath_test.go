package proxy

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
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

func TestAutoTitleEnabled_PerIDCacheInvalidatesOnSideQuestionTitleTranslation(t *testing.T) {
	setupIsolatedProxyHome(t)
	p := &Proxy{
		lsModelResponseHook: func(ctx context.Context, prompt, modelEnum string) (string, error) {
			return "默认译文", nil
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

	parentID := "22222222-3333-1111-1111-000000000001"
	sideID := "22222222-3333-1111-1111-000000000002"
	origSideTitle := "Explain OAuth2 PKCE Flow"
	translatedSideTitle := "解释 OAuth2 PKCE 流程"

	rawEntries := map[string]json.RawMessage{}
	rawEntries[parentID], _ = json.Marshal(map[string]interface{}{
		"status":           "CASCADE_RUN_STATUS_IDLE",
		"stepCount":        12,
		"summary":          "Historical Parent Session",
		"createdTime":      enabledAt.Add(-2 * time.Hour).Format(time.RFC3339),
		"lastModifiedTime": enabledAt.Add(-1 * time.Hour).Format(time.RFC3339),
		"annotations": map[string]interface{}{
			"title":                  "历史主对话",
			"sideQuestionCascadeIds": []string{sideID},
			"sideQuestionTitles": map[string]string{
				sideID: origSideTitle,
			},
		},
	})
	idx := buildTrajectoriesIndexFromMap(rawEntries)

	extractParentSideTitle := func(perID map[string]json.RawMessage) string {
		t.Helper()
		raw, ok := perID[parentID]
		if !ok {
			t.Fatalf("missing parent %q in enriched perID output", parentID)
		}
		var doc map[string]interface{}
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatalf("unmarshal parent: %v", err)
		}
		ann, _ := doc["annotations"].(map[string]interface{})
		sqt, _ := ann["sideQuestionTitles"].(map[string]interface{})
		got, _ := sqt[sideID].(string)
		return got
	}

	// Pass 1: warms perIDCache with untranslated sideQuestionTitles.
	_, perID1, _, _, err := p.enrichRawTrajectoriesEntries(context.Background(), rawEntries, nil, idx, 0, "", true, false, false, false, "zh-CN", false)
	if err != nil {
		t.Fatalf("pass 1 enrich: %v", err)
	}
	if got := extractParentSideTitle(perID1); got != origSideTitle {
		t.Fatalf("pass 1 sideQuestionTitles[%s] = %q, want %q", sideID, got, origSideTitle)
	}

	// Pass 2: unchanged -> historical parent must hit perIDCache.
	hitsBefore := p.enrichedList.perIDHits.Load()
	if _, _, _, _, err := p.enrichRawTrajectoriesEntries(context.Background(), rawEntries, nil, idx, 0, "", true, false, false, false, "zh-CN", false); err != nil {
		t.Fatalf("pass 2 enrich: %v", err)
	}
	if got := p.enrichedList.perIDHits.Load() - hitsBefore; got != 1 {
		t.Fatalf("pass 2 expected 1 perIDCache hit for historical parent, got %d", got)
	}

	// Populate liveTextTranslator cache for the side question title without bumping perIDGen or changing raw JSON.
	reqTitleLang, _, active := p.resolveLiveSummaryTitleTargetLang("zh-CN")
	if !active || reqTitleLang == "" {
		t.Fatalf("expected active live summary title target lang, got active=%v lang=%q", active, reqTitleLang)
	}
	p.liveTextTranslator.mu.Lock()
	p.liveTextTranslator.ensureLoadedLocked()
	p.liveTextTranslator.putLocked(makeLiveTextCacheKey(liveTextKindStep, reqTitleLang, origSideTitle), translatedSideTitle)
	p.liveTextTranslator.mu.Unlock()

	// Pass 3: enrichSig must change so stale perIDCache entry is bypassed and translated sideQuestionTitles is returned.
	hitsBefore = p.enrichedList.perIDHits.Load()
	_, perID3, _, _, err := p.enrichRawTrajectoriesEntries(context.Background(), rawEntries, nil, idx, 0, "", true, false, false, false, "zh-CN", false)
	if err != nil {
		t.Fatalf("pass 3 enrich: %v", err)
	}
	if got := p.enrichedList.perIDHits.Load() - hitsBefore; got != 0 {
		t.Fatalf("pass 3 expected perIDCache miss after sideQuestionTitles translation arrived, got %d hits", got)
	}
	if got := extractParentSideTitle(perID3); got != translatedSideTitle {
		t.Fatalf("pass 3 sideQuestionTitles[%s] = %q, want %q", sideID, got, translatedSideTitle)
	}

	// Pass 4: steady state -> perIDCache hits again and continues serving translated sideQuestionTitles.
	hitsBefore = p.enrichedList.perIDHits.Load()
	_, perID4, _, _, err := p.enrichRawTrajectoriesEntries(context.Background(), rawEntries, nil, idx, 0, "", true, false, false, false, "zh-CN", false)
	if err != nil {
		t.Fatalf("pass 4 enrich: %v", err)
	}
	if got := p.enrichedList.perIDHits.Load() - hitsBefore; got != 1 {
		t.Fatalf("pass 4 expected 1 perIDCache hit on translated parent, got %d", got)
	}
	if got := extractParentSideTitle(perID4); got != translatedSideTitle {
		t.Fatalf("pass 4 sideQuestionTitles[%s] = %q, want %q", sideID, got, translatedSideTitle)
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

func BenchmarkAIAssistPrefsGet_Parallel(b *testing.B) {
	testutil.TempHome(b)
	p := &Proxy{}
	on := true
	zh := "zh-Hans"
	_, _ = p.aiAssistPrefs.Update(AIAssistPrefsPatch{
		TitleTranslateEnabled: &on,
		TitleTranslateLang:    &zh,
	})
	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			prefs := p.AIAssistPrefs()
			if !prefs.TitleTranslateEnabled {
				b.Fatal("expected TitleTranslateEnabled=true")
			}
		}
	})
}

func BenchmarkApplyLiveTextTranslations_Cached(b *testing.B) {
	testutil.TempHome(b)
	p := &Proxy{
		lsModelResponseHook: func(ctx context.Context, prompt, modelEnum string) (string, error) {
			return "ok", nil
		},
	}
	b.Cleanup(p.Shutdown)
	on := true
	zh := "zh-Hans"
	builtin := AIAssistEngineBuiltin
	_, _ = p.aiAssistPrefs.Update(AIAssistPrefsPatch{
		EngineMode:               &builtin,
		StepPlanTranslateEnabled: &on,
		FocusTranslateEnabled:    &on,
		TitleTranslateEnabled:    &on,
		TitleTranslateLang:       &zh,
	})

	msgs := make([]CascadeMessageItem, 0, 30)
	p.liveTextTranslator.mu.Lock()
	p.liveTextTranslator.ensureLoadedLocked()
	for i := 0; i < 30; i++ {
		title := fmt.Sprintf("Inspect and benchmark hot path module %d", i)
		focus := fmt.Sprintf("Running benchmark verification %d", i)
		p.liveTextTranslator.cache[makeLiveTextCacheKey(liveTextKindStep, "zh-Hans", title)] = liveTextCacheEntry{
			Translated: fmt.Sprintf("检查并压测热路径模块 %d", i),
		}
		p.liveTextTranslator.cache[makeLiveTextCacheKey(liveTextKindFocus, "zh-Hans", focus)] = liveTextCacheEntry{
			Translated: fmt.Sprintf("正在运行基准验证 %d", i),
		}
		msgs = append(msgs, CascadeMessageItem{
			ID:        fmt.Sprintf("msg-%d", i),
			Type:      "step_plan",
			FocusText: focus,
			StepPlan: &StepPlanItem{
				Items: []StepPlanItemEntry{{Key: fmt.Sprintf("k-%d", i), Title: title}},
			},
		})
	}
	p.liveTextTranslator.mu.Unlock()

	baseDetails := TrajectoryDetails{
		CascadeID:   "44444444-1111-1111-1111-000000000001",
		Title:       "Inspect and benchmark hot path module 0",
		Status:      "CASCADE_RUN_STATUS_RUNNING",
		ActiveFocus: "Running benchmark verification 0",
		AllMessages: msgs,
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		det := baseDetails
		applied := p.ApplyLiveTextTranslations(det.CascadeID, &det, "zh-CN", true)
		if len(applied) == 0 {
			b.Fatal("expected cached translations applied")
		}
	}
}

func BenchmarkLiveStreamAuxSignature_Cached(b *testing.B) {
	testutil.TempHome(b)
	p := &Proxy{}
	cfgPath := resolveLocalGeminiConfigPath()
	_ = os.MkdirAll(filepath.Dir(cfgPath), 0o700)
	_ = os.WriteFile(cfgPath, []byte(`{"userSettings":{"queuedMessageDeliveryStrategy":"MESSAGE_DELIVERY_STRATEGY_WHEN_IDLE","orchestratorExecutorModel":"MODEL_PLACEHOLDER_M525"}}`), 0o600)
	// Age file mtime slightly past racy-mtime window.
	past := time.Now().Add(-2 * time.Second)
	_ = os.Chtimes(cfgPath, past, past)
	invalidateDesktopDeliveryStrategyCache()
	cid := "55555555-1111-1111-1111-000000000001"
	_ = p.liveStreamAuxSignature(cid)

	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			if sig := p.liveStreamAuxSignature(cid); sig == "" {
				b.Fatal("empty aux sig")
			}
		}
	})
}

func BenchmarkReadDesktopOrchestratorExecutorModel(b *testing.B) {
	testutil.TempHome(b)
	cfgPath := resolveLocalGeminiConfigPath()
	_ = os.MkdirAll(filepath.Dir(cfgPath), 0o700)
	_ = os.WriteFile(cfgPath, []byte(`{"userSettings":{"queuedMessageDeliveryStrategy":"MESSAGE_DELIVERY_STRATEGY_WHEN_IDLE","orchestratorExecutorModel":"MODEL_PLACEHOLDER_M525"}}`), 0o600)
	past := time.Now().Add(-2 * time.Second)
	_ = os.Chtimes(cfgPath, past, past)
	invalidateDesktopDeliveryStrategyCache()

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if got := readDesktopOrchestratorExecutorModel(); got != "MODEL_PLACEHOLDER_M525" {
			b.Fatalf("got %q, want MODEL_PLACEHOLDER_M525", got)
		}
	}
}

func TestLiveTextTranslator_FocusDebounceCleanedAfterFire(t *testing.T) {
	setupIsolatedProxyHome(t)
	prevDebounce := liveTextFocusDebounce
	liveTextFocusDebounce = 15 * time.Millisecond
	t.Cleanup(func() { liveTextFocusDebounce = prevDebounce })

	p := &Proxy{
		lsModelResponseHook: func(ctx context.Context, prompt, modelEnum string) (string, error) {
			return "处理中", nil
		},
	}
	t.Cleanup(p.Shutdown)
	on := true
	zh := "zh-Hans"
	builtin := AIAssistEngineBuiltin
	_, _ = p.aiAssistPrefs.Update(AIAssistPrefsPatch{
		EngineMode:            &builtin,
		FocusTranslateEnabled: &on,
		TitleTranslateLang:    &zh,
	})

	for i := 0; i < 20; i++ {
		cid := fmt.Sprintf("66666666-1111-1111-1111-%012d", i+1)
		p.scheduleFocusTranslationDebounced(cid, fmt.Sprintf("Inspecting module %d", i), "zh-Hans", "Simplified Chinese")
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		p.liveTextTranslator.mu.RLock()
		remaining := len(p.liveTextTranslator.focusDebounce)
		p.liveTextTranslator.mu.RUnlock()
		if remaining == 0 {
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	p.liveTextTranslator.mu.RLock()
	remaining := len(p.liveTextTranslator.focusDebounce)
	p.liveTextTranslator.mu.RUnlock()
	t.Fatalf("expected focusDebounce map to drain to 0 after timers fire, still has %d entries", remaining)
}

func TestAIAssistPrefs_ConcurrentReadWriteAndCorruptRecovery(t *testing.T) {
	setupIsolatedProxyHome(t)
	p := &Proxy{}
	t.Cleanup(p.Shutdown)

	// 1. Concurrent readers + writers under -race (verifies RLock fast path + writeMu serialization).
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for i := 0; i < 50; i++ {
				_ = p.AIAssistPrefs()
				_, _, _ = p.aiAssistPrefs.GetWithSecret()
				_, _, _ = p.aiAssistPrefs.GetProfiles()
				_ = p.aiAssistPrefs.GetMachineProfiles()
				_ = p.aiAssistPrefs.GetKeyForSlot("openai", "https://api.openai.com/v1")
			}
		}(g)
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 10; i++ {
			v := i%2 == 0
			_, _ = p.aiAssistPrefs.Update(AIAssistPrefsPatch{FocusTranslateEnabled: &v})
			_ = p.aiAssistPrefs.SetKeyForSlot("openai", "https://api.openai.com/v1", fmt.Sprintf("sk-test-%d", i))
		}
	}()
	wg.Wait()

	// 2. Corrupt file sets loadErr + backoff, and fixing the file immediately recovers on next read/write.
	prefsPath := aiAssistPrefsFilePath()
	if err := os.MkdirAll(filepath.Dir(prefsPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(prefsPath, []byte("{corrupt json"), 0o600); err != nil {
		t.Fatal(err)
	}
	var s2 aiAssistPrefsStore
	_ = s2.Get()
	s2.mu.RLock()
	hasErr := s2.loadErr != nil
	checkedAt := s2.loadErrCheckedAt
	s2.mu.RUnlock()
	if !hasErr || checkedAt.IsZero() {
		t.Fatalf("expected loadErr + checkedAt recorded for corrupt file (hasErr=%v checkedAt=%v)", hasErr, checkedAt)
	}
	// Second read while file is unchanged should hit backoff without re-reading/resetting checkedAt.
	_ = s2.Get()
	s2.mu.RLock()
	checkedAt2 := s2.loadErrCheckedAt
	s2.mu.RUnlock()
	if !checkedAt2.Equal(checkedAt) {
		t.Fatalf("expected loadErr backoff to avoid re-reading unchanged corrupt file")
	}

	// Repair file with valid JSON -> next read immediately recovers (different size/mtime).
	if err := os.WriteFile(prefsPath, []byte(`{"engineSchemaVersion":2,"focusTranslateEnabled":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	got := s2.Get()
	if !got.FocusTranslateEnabled {
		t.Fatalf("expected immediate recovery after corrupt prefs file was repaired, got %+v", got)
	}
}

func TestDesktopUserSettingsCache_CorruptAndExternalUpdate(t *testing.T) {
	setupIsolatedProxyHome(t)
	cfgPath := resolveLocalGeminiConfigPath()
	if err := os.MkdirAll(filepath.Dir(cfgPath), 0o700); err != nil {
		t.Fatal(err)
	}
	invalidateDesktopDeliveryStrategyCache()

	// Corrupt config.json should still populate cache entry to avoid per-tick ReadFile storms.
	if err := os.WriteFile(cfgPath, []byte("{not valid json"), 0o600); err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-2 * time.Second)
	_ = os.Chtimes(cfgPath, past, past)
	strat, explicit, execModel := readDesktopUserSettingsCached()
	if strat != "" || explicit || execModel != "" {
		t.Fatalf("expected empty values on corrupt config, got (%q, %v, %q)", strat, explicit, execModel)
	}
	desktopDeliveryMu.RLock()
	cachedPath := desktopDeliveryCachedPath
	cachedExists := desktopDeliveryCachedExists
	desktopDeliveryMu.RUnlock()
	if cachedPath != cfgPath || !cachedExists {
		t.Fatalf("expected corrupt config.json to be cached by (modTime, size)")
	}

	// Overwriting with valid JSON must be picked up immediately (racy-fresh guard + changed size).
	if err := os.WriteFile(cfgPath, []byte(`{"userSettings":{"queuedMessageDeliveryStrategy":"MESSAGE_DELIVERY_STRATEGY_NEXT_INVOCATION","orchestratorExecutorModel":"MODEL_PLACEHOLDER_M535"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	strat, explicit, execModel = readDesktopUserSettingsCached()
	if strat != MessageDeliveryStrategyImmediate || !explicit || execModel != "MODEL_PLACEHOLDER_M535" {
		t.Fatalf("unexpected updated settings: (%q, %v, %q)", strat, explicit, execModel)
	}
}

func TestTitleTranslator_ConcurrentAutoAndLiveOverlay(t *testing.T) {
	setupIsolatedProxyHome(t)
	p := &Proxy{
		lsModelResponseHook: func(ctx context.Context, prompt, modelEnum string) (string, error) {
			return "翻译结果", nil
		},
	}
	t.Cleanup(p.Shutdown)
	on := true
	zh := "zh-Hans"
	builtin := AIAssistEngineBuiltin
	_, _ = p.aiAssistPrefs.Update(AIAssistPrefsPatch{
		EngineMode:            &builtin,
		TitleTranslateEnabled: &on,
		TitleTranslateLang:    &zh,
	})
	nowStr := time.Now().Add(time.Second).UTC().Format(time.RFC3339)

	var wg sync.WaitGroup
	for g := 0; g < 6; g++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for i := 0; i < 15; i++ {
				cid := fmt.Sprintf("77777777-1111-1111-1111-%012d", (id*100)+i+1)
				sums := map[string]map[string]interface{}{
					cid: {
						"summary":          fmt.Sprintf("Investigate lock contention %d-%d", id, i),
						"createdTime":      nowStr,
						"lastModifiedTime": nowStr,
					},
				}
				p.maybeAutoTranslateSummariesWithSideHints(sums, nil, nil, nil)
				p.ApplyLiveSummaryTitleTranslationsForLang(sums, "zh-CN")
			}
		}(g)
	}
	wg.Wait()
}

func BenchmarkSwarmSnapshot_ETag304(b *testing.B) {
	home := testutil.TempHome(b)
	coordID := "88888888-1111-2222-3333-444444444444"
	swarmDir := filepath.Join(home, ".gemini", "antigravity", "brain", coordID, ".system_generated", "swarm")
	if err := os.MkdirAll(swarmDir, 0o755); err != nil {
		b.Fatal(err)
	}
	members := make(map[string]interface{}, 8)
	for i := 0; i < 8; i++ {
		wID := fmt.Sprintf("88888888-1111-2222-3333-%012d", i+1)
		members[fmt.Sprintf("worker-%d", i)] = map[string]interface{}{
			"conversation_id": wID,
			"role":            "worker",
			"model":           "gemini-4-neon-xhigh",
			"wake_mode":       "waiting",
		}
	}
	membersJSON, _ := json.Marshal(map[string]interface{}{"title": "Bench Swarm", "members": members})
	_ = os.WriteFile(filepath.Join(swarmDir, "members.json"), membersJSON, 0o600)
	planJSON := `{"goal":{"title":"Optimize hot path","summary":"Benchmark 304 fast path"},"phases":[{"id":"p1","title":"Phase 1","status":"done"},{"id":"p2","title":"Phase 2","status":"active"}]}`
	_ = os.WriteFile(filepath.Join(swarmDir, "plan.json"), []byte(planJSON), 0o600)
	_ = os.WriteFile(filepath.Join(swarmDir, "board.jsonl"), []byte(`{"seq":1,"agent":"coordinator","text":"start"}`+"\n"), 0o600)

	snap, notMod, err := GetSwarmSnapshotPagedWithUpstream(coordID, 0, 0, 50, "", "", nil)
	if err != nil || notMod || snap == nil || snap.ETag == "" {
		b.Fatalf("warm snapshot failed: err=%v notMod=%v snap=%v", err, notMod, snap)
	}
	etag := snap.ETag

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, nm, err := GetSwarmSnapshotPagedWithUpstream(coordID, 0, 0, 50, etag, "", nil)
		if err != nil || !nm {
			b.Fatalf("expected 304 hit: err=%v notMod=%v", err, nm)
		}
	}
}

func BenchmarkReadMemberTranscriptSummary_60Steps(b *testing.B) {
	dir := b.TempDir()
	tPath := filepath.Join(dir, "transcript.jsonl")
	var sb strings.Builder
	sb.WriteString(`{"step_index":0,"type":"PLANNER_RESPONSE","status":"DONE","thinking":"**Analyzing lock contention**\nchecking","tool_calls":[{"name":"read_file","args":{"Path":"/tmp/a.go"}}]}` + "\n")
	for i := 1; i < 60; i++ {
		fmt.Fprintf(&sb, `{"step_index":%d,"type":"GENERIC","status":"DONE","content":"tool output payload %s"}`+"\n", i, strings.Repeat("x", 512))
	}
	if err := os.WriteFile(tPath, []byte(sb.String()), 0o600); err != nil {
		b.Fatal(err)
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		// Force fresh parse on each iteration by clearing transcript cache entry.
		swarmTranscriptCacheMu.Lock()
		delete(swarmTranscriptCache, tPath)
		swarmTranscriptCacheMu.Unlock()
		sum := readMemberTranscriptSummary(tPath)
		if sum.steps != 60 {
			b.Fatalf("steps=%d, want 60", sum.steps)
		}
	}
}

func BenchmarkReadSwarmBoardWindow_LargeFallback(b *testing.B) {
	dir := b.TempDir()
	boardPath := filepath.Join(dir, "board.jsonl")
	var sb strings.Builder
	for seq := 1; seq <= 4500; seq++ {
		fmt.Fprintf(&sb, `{"seq":%d,"agent":"worker-1","text":"message payload number %d with some body text"}`+"\n", seq, seq)
	}
	if err := os.WriteFile(boardPath, []byte(sb.String()), 0o600); err != nil {
		b.Fatal(err)
	}
	fi, err := os.Stat(boardPath)
	if err != nil {
		b.Fatal(err)
	}
	// Warm swarmBoardCache so truncatedHead=true (4500 > 4000).
	_, _, _, _, _, _ = readSwarmBoardWindow(boardPath, fi.ModTime().UnixNano(), fi.Size(), 0, 0, 50)

	b.Run("beforeSeq_ring", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			msgs, _, _, hasMore, _, _ := readSwarmBoardWindow(boardPath, fi.ModTime().UnixNano(), fi.Size(), 0, 4200, 20)
			if len(msgs) != 20 || !hasMore || msgs[0].Seq != 4180 || msgs[19].Seq != 4199 {
				b.Fatalf("unexpected beforeSeq result: len=%d hasMore=%v first=%d last=%d", len(msgs), hasMore, msgs[0].Seq, msgs[len(msgs)-1].Seq)
			}
		}
	})
	b.Run("afterSeq_early_exit", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			msgs, _, _, _, _, _ := readSwarmBoardWindow(boardPath, fi.ModTime().UnixNano(), fi.Size(), 100, 0, 20)
			if len(msgs) != 20 || msgs[0].Seq != 101 || msgs[19].Seq != 120 {
				b.Fatalf("unexpected afterSeq result: len=%d", len(msgs))
			}
		}
	})
}

func TestReadMemberTranscriptSummary_SwarmWaitOrderAndOversizedTailCache(t *testing.T) {
	dir := t.TempDir()

	// 1. Multi-tool call with swarm_wait at index 1 must inspect the matching chronological GENERIC step.
	tPath := filepath.Join(dir, "wait_order.jsonl")
	lines := strings.Join([]string{
		`{"step_index":0,"type":"PLANNER_RESPONSE","status":"DONE","tool_calls":[{"name":"post_message"},{"name":"swarm_wait"}]}`,
		`{"step_index":1,"type":"GENERIC","status":"RUNNING","content":"posting"}`,
		`{"step_index":2,"type":"GENERIC","status":"DONE","content":"parked"}`,
	}, "\n") + "\n"
	if err := os.WriteFile(tPath, []byte(lines), 0o600); err != nil {
		t.Fatal(err)
	}
	sum := readMemberTranscriptSummary(tPath)
	if sum.status != "waiting" {
		t.Fatalf("expected status=waiting when swarm_wait (idx 1) trailing generic is DONE, got %+v", sum)
	}

	// Flip idx 1 (swarm_wait result) to RUNNING while idx 0 is DONE -> must stay working.
	tPath2 := filepath.Join(dir, "wait_running.jsonl")
	lines2 := strings.Join([]string{
		`{"step_index":0,"type":"PLANNER_RESPONSE","status":"DONE","tool_calls":[{"name":"post_message"},{"name":"swarm_wait"}]}`,
		`{"step_index":1,"type":"GENERIC","status":"DONE","content":"posted"}`,
		`{"step_index":2,"type":"GENERIC","status":"RUNNING","content":"waiting"}`,
	}, "\n") + "\n"
	if err := os.WriteFile(tPath2, []byte(lines2), 0o600); err != nil {
		t.Fatal(err)
	}
	sum2 := readMemberTranscriptSummary(tPath2)
	if sum2.status != "working" {
		t.Fatalf("expected status=working when swarm_wait (idx 1) trailing generic is RUNNING, got %+v", sum2)
	}

	// 2. Oversized single tail line (>256KB) discarded by tail-seek must still populate swarmTranscriptCache.
	tPathBig := filepath.Join(dir, "oversized_tail.jsonl")
	bigLine := `{"step_index":0,"type":"GENERIC","status":"DONE","content":"` + strings.Repeat("a", 300*1024) + `"}` + "\n"
	if err := os.WriteFile(tPathBig, []byte(bigLine), 0o600); err != nil {
		t.Fatal(err)
	}
	_ = readMemberTranscriptSummary(tPathBig)
	swarmTranscriptCacheMu.RLock()
	_, cached := swarmTranscriptCache[tPathBig]
	swarmTranscriptCacheMu.RUnlock()
	if !cached {
		t.Fatal("expected oversized tail line result to be cached in swarmTranscriptCache")
	}
}

func TestReadSwarmBoardWindow_DiskFallbackRingAndEarlyExit(t *testing.T) {
	dir := t.TempDir()
	boardPath := filepath.Join(dir, "board.jsonl")
	var sb strings.Builder
	for seq := 1; seq <= 4100; seq++ {
		fmt.Fprintf(&sb, `{"seq":%d,"agent":"a","text":"m%d"}`+"\n", seq, seq)
	}
	if err := os.WriteFile(boardPath, []byte(sb.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(boardPath)
	if err != nil {
		t.Fatal(err)
	}
	// Populate cache (truncatedHead=true since 4100 > 4000).
	_, latest, total, hasMoreHead, _, _ := readSwarmBoardWindow(boardPath, fi.ModTime().UnixNano(), fi.Size(), 0, 0, 50)
	if latest != 4100 || total != 4100 || !hasMoreHead {
		t.Fatalf("unexpected head read: latest=%d total=%d hasMore=%v", latest, total, hasMoreHead)
	}

	// 1. beforeSeq with >limit matches uses ring buffer and preserves exact order + hasMoreBefore=true.
	msgs, _, _, hasMore, _, _ := readSwarmBoardWindow(boardPath, fi.ModTime().UnixNano(), fi.Size(), 0, 3500, 15)
	if len(msgs) != 15 || !hasMore || msgs[0].Seq != 3485 || msgs[14].Seq != 3499 {
		t.Fatalf("beforeSeq ring mismatch: len=%d hasMore=%v first=%d last=%d", len(msgs), hasMore, msgs[0].Seq, msgs[len(msgs)-1].Seq)
	}

	// 2. beforeSeq with <=limit matches returns exact prefix + hasMoreBefore=false.
	msgsSmall, _, _, hasMoreSmall, _, _ := readSwarmBoardWindow(boardPath, fi.ModTime().UnixNano(), fi.Size(), 0, 10, 15)
	if len(msgsSmall) != 9 || hasMoreSmall || msgsSmall[0].Seq != 1 || msgsSmall[8].Seq != 9 {
		t.Fatalf("beforeSeq small mismatch: len=%d hasMore=%v", len(msgsSmall), hasMoreSmall)
	}

	// 3. afterSeq with limit exits early and returns exact forward slice.
	msgsAfter, _, _, hasMoreAfter, _, _ := readSwarmBoardWindow(boardPath, fi.ModTime().UnixNano(), fi.Size(), 50, 0, 10)
	if len(msgsAfter) != 10 || hasMoreAfter || msgsAfter[0].Seq != 51 || msgsAfter[9].Seq != 60 {
		t.Fatalf("afterSeq early-exit mismatch: len=%d hasMore=%v first=%d last=%d", len(msgsAfter), hasMoreAfter, msgsAfter[0].Seq, msgsAfter[len(msgsAfter)-1].Seq)
	}
}

func TestIndexBytesExactFast_ParityAndAdversarialFallback(t *testing.T) {
	cases := []struct {
		name string
		s    []byte
		sep  []byte
	}{
		{"empty_sep", []byte("abc"), nil},
		{"empty_src", nil, []byte("abc")},
		{"sep_longer_than_src", []byte("ab"), []byte("abc")},
		{"single_byte_hit", []byte("xyzA123"), []byte("A")},
		{"single_byte_miss", []byte("xyz123"), []byte("A")},
		{"long_pattern_hit", append(bytes.Repeat([]byte("function f(a){return a;}"), 50), []byte(`one:"less than a second",other:"less than {{count}} seconds"`)...), []byte(`one:"less than a second",other:"less than {{count}} seconds"`)},
		{"long_pattern_miss", bytes.Repeat([]byte("function f(a){return a;}"), 50), []byte(`one:"less than a second",other:"less than {{count}} seconds"`)},
		{"rare_byte_saturated_adversarial", append(bytes.Repeat([]byte("?"), 4096), []byte("?needle!")...), []byte("?needle!")},
		{"rare_byte_saturated_miss", bytes.Repeat([]byte("?"), 4096), []byte("?needle!")},
		{"utf8_non_ascii_hit", []byte("abc中文needle结束"), []byte("中文needle")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			want := bytes.Index(tc.s, tc.sep)
			got := indexBytesExactFast(tc.s, tc.sep)
			if got != want {
				t.Fatalf("indexBytesExactFast = %d, want %d", got, want)
			}
		})
	}
}

func TestPatchMainJS_WindowedParityAllRules(t *testing.T) {
	// Verify every PatchMainJS rule (including consecutive occurrences & J4 state) still matches cleanly.
	input := []byte(
		`@import url('https://fonts.googleapis.com/css2?family=Inter:wght@400;600');` +
			`@import url("https://fonts.googleapis.com/css2?family=JetBrains+Mono");` +
			`c.gcTimer=setTimeout(()=>{a.states.get(b)===c&&c.holds<=0&&fn(a,b)},3E4);` +
			`var q=!p?.length||p.includes(2);return{hasOnboardingScreens:g,onboarding:{feature:{enabled:!0,screens:[2,7]}}};` +
			`const s={startIndex:-50},b={startIndex:-1},c={startIndex:0,endIndexExclusive:0},d={expansion:{minBatchSize:15,multiplier:.5,maxBatchSize:50}};` +
			`var [x,setX]=(0,R.useState)(init);l=typeof l==="function"?l(x):l;var z=y??(typeof l==="string"?l:void 0);y=(0,R.useRef)(z);x&&(y.current=!0);var [o,setO]=(0,R.useState)(!1);p!==void 0&&p!==o&&(setO(p),setX(p));` +
			`var [vis,setVis]=(0,R.useState)(initVis);(0,R.useEffect)(()=>{open?requestAnimationFrame(()=>setVis(!0)):setVis(!1)},[open]);`,
	)
	out := PatchMainJS(input)
	if bytes.Contains(out, []byte("fonts.googleapis.com/")) {
		t.Fatalf("expected all Google Fonts imports stripped: %s", string(out))
	}
	if bytes.Contains(out, []byte(",3E4)")) {
		t.Fatalf("expected gcTimer 3E4 patched to 0: %s", string(out))
	}
	if !bytes.Contains(out, []byte("q=!1")) || !bytes.Contains(out, []byte("hasOnboardingScreens:!1")) || !bytes.Contains(out, []byte("enabled:!1,screens:[]")) {
		t.Fatalf("expected onboarding checks neutralized: %s", string(out))
	}
	if !bytes.Contains(out, []byte("startIndex:-250")) || !bytes.Contains(out, []byte("maxBatchSize:250")) {
		t.Fatalf("expected initial steps slice expanded: %s", string(out))
	}
	if !bytes.Contains(out, []byte("var _j4i=")) {
		t.Fatalf("expected J4 init state patched: %s", string(out))
	}
	if !bytes.Contains(out, []byte("useState)(open)")) {
		t.Fatalf("expected J4 opacity init patched: %s", string(out))
	}
}

func TestGuardedAIAssistClient_ReusesPooledProxyTransport(t *testing.T) {
	// Start a local HTTPS backend + HTTP CONNECT proxy and verify 3 sequential requests
	// to the same host reuse the pooled http.Transport and establish only 1 CONNECT tunnel.
	backendSrv, pool := newSelfSignedHTTPSServerForHost(t, "edge.microsoft.com", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`["ok"]`))
	}))
	backendAddr := backendSrv.Listener.Addr().String()

	var connectCount atomic.Int32
	proxyLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer proxyLn.Close()
	go func() {
		for {
			clientConn, aErr := proxyLn.Accept()
			if aErr != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				br := bufio.NewReader(c)
				req, rErr := http.ReadRequest(br)
				if rErr != nil || req.Method != http.MethodConnect {
					return
				}
				connectCount.Add(1)
				up, dErr := net.Dial("tcp", backendAddr)
				if dErr != nil {
					return
				}
				defer up.Close()
				_, _ = io.WriteString(c, "HTTP/1.1 200 Connection Established\r\n\r\n")
				done := make(chan struct{}, 2)
				go func() { _, _ = io.Copy(up, br); done <- struct{}{} }()
				go func() { _, _ = io.Copy(c, up); done <- struct{}{} }()
				<-done
			}(clientConn)
		}
	}()

	proxyURL, _ := url.Parse("http://" + proxyLn.Addr().String())
	c := newGuardedAIAssistClient(nil)
	rt := c.Transport.(*guardedAIAssistRoundTripper)
	rt.proxyFunc = http.ProxyURL(proxyURL)
	rt.directTransport.TLSClientConfig = &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}
	t.Cleanup(c.CloseIdleConnections)

	for i := 0; i < 3; i++ {
		req, _ := http.NewRequest(http.MethodPost, "https://edge.microsoft.com/translate/translatetext", strings.NewReader(`["Hello"]`))
		resp, err := c.Do(req)
		if err != nil {
			t.Fatalf("req %d failed: %v", i, err)
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("req %d status=%d", i, resp.StatusCode)
		}
	}
	if got := connectCount.Load(); got != 1 {
		t.Fatalf("expected 1 pooled CONNECT tunnel reused across 3 requests, got %d", got)
	}
	rt.proxyTrMu.Lock()
	pooledCount := len(rt.proxyTransports)
	rt.proxyTrMu.Unlock()
	if pooledCount != 1 {
		t.Fatalf("expected 1 pooled proxy transport, got %d", pooledCount)
	}
}
