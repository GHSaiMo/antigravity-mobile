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
