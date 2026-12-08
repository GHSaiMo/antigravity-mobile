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

	"antigravity-mobile/internal/testutil"
)

func TestJetboxChunkedBurstMergesWithGetAllCascadeTrajectoriesAndSurvivesInvalidate(t *testing.T) {
	pushLiveCh := make(chan map[string]interface{}, 2)
	doneStream := make(chan struct{})
	t.Cleanup(func() { close(doneStream) })

	var gatHits int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/JetboxSubscribeToSummaries"):
			w.Header().Set("Content-Type", "application/connect+json")
			w.WriteHeader(http.StatusOK)
			flusher, _ := w.(http.Flusher)

			// Stream 250 summaries in 3 chunks: 100 + 100 + 50 (mirrors Antigravity 2.35+ 100-item chunking).
			chunks := [][2]int{{0, 100}, {100, 200}, {200, 250}}
			for _, rng := range chunks {
				updates := make(map[string]interface{}, rng[1]-rng[0])
				for i := rng[0]; i < rng[1]; i++ {
					id := fmt.Sprintf("cid-%03d", i)
					item := map[string]interface{}{
						"summary":          fmt.Sprintf("Task %d", i),
						"stepCount":        3,
						"status":           "CASCADE_RUN_STATUS_IDLE",
						"lastModifiedTime": "2026-12-03T01:00:00Z",
					}
					if i == 0 {
						item["backgroundTaskCount"] = 1
						item["notFullyIdle"] = true
					}
					updates[id] = item
				}
				payload, _ := json.Marshal(map[string]interface{}{"updates": updates})
				_, _ = w.Write(encodeConnectEnvelope(payload))
				if flusher != nil {
					flusher.Flush()
				}
			}

			for {
				select {
				case upd := <-pushLiveCh:
					payload, _ := json.Marshal(map[string]interface{}{"updates": upd})
					_, _ = w.Write(encodeConnectEnvelope(payload))
					if flusher != nil {
						flusher.Flush()
					}
				case <-r.Context().Done():
					return
				case <-doneStream:
					return
				}
			}

		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			atomic.AddInt32(&gatHits, 1)
			// Upstream RAM only holds 20 items (without backgroundTaskCount) + 2 /btw side questions.
			sums := make(map[string]interface{}, 22)
			for i := 0; i < 20; i++ {
				id := fmt.Sprintf("cid-%03d", i)
				sums[id] = map[string]interface{}{
					"summary":          fmt.Sprintf("Task %d", i),
					"stepCount":        3,
					"status":           "CASCADE_RUN_STATUS_IDLE",
					"lastModifiedTime": "2026-12-03T01:00:00Z",
				}
			}
			sums["btw-001"] = map[string]interface{}{
				"summary":          "Side question 1",
				"stepCount":        2,
				"status":           "CASCADE_RUN_STATUS_IDLE",
				"isSideQuestion":   true,
				"lastModifiedTime": "2026-12-03T02:00:00Z",
			}
			sums["btw-002"] = map[string]interface{}{
				"summary":          "Side question 2",
				"stepCount":        2,
				"status":           "CASCADE_RUN_STATUS_IDLE",
				"isSideQuestion":   true,
				"lastModifiedTime": "2026-12-03T02:01:00Z",
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"trajectorySummaries": sums})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	_, portStr, _ := net.SplitHostPort(srv.Listener.Addr().String())
	port, _ := strconv.Atoi(portStr)

	p := &Proxy{
		mediumClient: srv.Client(),
		streamClient: func() *http.Client {
			cp := *srv.Client()
			cp.Timeout = 0
			return &cp
		}(),
		activePort:  port,
		activeToken: "tok",
	}
	t.Cleanup(func() { p.summariesHub.StopAll() })

	parseCount := func(raw []byte) map[string]map[string]interface{} {
		t.Helper()
		var env struct {
			TrajectorySummaries map[string]map[string]interface{} `json:"trajectorySummaries"`
		}
		if err := json.Unmarshal(raw, &env); err != nil {
			t.Fatalf("unmarshal response: %v", err)
		}
		return env.TrajectorySummaries
	}

	// 1. Initial fetch must merge all 250 Jetbox entries + 2 /btw entries = 252.
	raw, err := p.fetchAllTrajectoriesRaw(context.Background(), port, "tok")
	if err != nil {
		t.Fatalf("initial fetch failed: %v", err)
	}
	got := parseCount(raw)
	if len(got) != 252 {
		t.Fatalf("expected 252 merged trajectories (250 Jetbox + 2 /btw), got %d", len(got))
	}
	if got["cid-000"]["backgroundTaskCount"] != float64(1) {
		t.Fatalf("expected Jetbox rich field backgroundTaskCount=1 preserved, got %v", got["cid-000"]["backgroundTaskCount"])
	}
	if _, ok := got["cid-249"]; !ok {
		t.Fatalf("expected rank-249 historical conversation from 3rd Jetbox chunk")
	}
	if _, ok := got["btw-001"]; !ok {
		t.Fatalf("expected /btw side question merged from GetAllCascadeTrajectories")
	}

	// 2. After invalidateAllTrajectories(), snapshot MUST STILL contain all 252 entries (never regress to 22).
	p.invalidateAllTrajectories()
	raw2, err := p.fetchAllTrajectoriesRaw(context.Background(), port, "tok")
	if err != nil {
		t.Fatalf("post-invalidate fetch failed: %v", err)
	}
	got2 := parseCount(raw2)
	if len(got2) != 252 {
		t.Fatalf("expected 252 trajectories after invalidate, got %d", len(got2))
	}

	// 3. Live reactive delta: add cid-250 and remove cid-249.
	pushLiveCh <- map[string]interface{}{
		"cid-250": map[string]interface{}{
			"summary":          "Brand new live task",
			"stepCount":        1,
			"status":           "CASCADE_RUN_STATUS_RUNNING",
			"lastModifiedTime": "2026-12-03T03:00:00Z",
		},
		"cid-249": nil,
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		snap, ok := p.summariesHub.SnapshotEntries(port)
		if ok {
			_, hasNew := snap["cid-250"]
			_, hasOld := snap["cid-249"]
			if hasNew && !hasOld {
				break
			}
		}
		time.Sleep(15 * time.Millisecond)
	}
	p.invalidateAllTrajectories()
	raw3, err := p.fetchAllTrajectoriesRaw(context.Background(), port, "tok")
	if err != nil {
		t.Fatalf("post-delta fetch failed: %v", err)
	}
	got3 := parseCount(raw3)
	if _, ok := got3["cid-250"]; !ok {
		t.Fatalf("expected cid-250 from live Jetbox delta")
	}
	if _, ok := got3["cid-249"]; ok {
		t.Fatalf("expected cid-249 deleted by live Jetbox null tombstone")
	}
	if len(got3) != 252 {
		t.Fatalf("expected 252 trajectories after +1/-1 delta, got %d", len(got3))
	}
}

func TestJetboxExactMultipleOf100CommitsAfterIdleDelay(t *testing.T) {
	origDelay := summariesBurstIdleDelay
	summariesBurstIdleDelay = 40 * time.Millisecond
	t.Cleanup(func() { summariesBurstIdleDelay = origDelay })

	doneStream := make(chan struct{})
	t.Cleanup(func() { close(doneStream) })

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/JetboxSubscribeToSummaries") {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/connect+json")
		w.WriteHeader(http.StatusOK)
		flusher, _ := w.(http.Flusher)

		for chunk := 0; chunk < 2; chunk++ {
			updates := make(map[string]interface{}, 100)
			for i := 0; i < 100; i++ {
				id := fmt.Sprintf("exact-%03d", chunk*100+i)
				updates[id] = map[string]interface{}{"summary": id, "stepCount": 1, "status": "CASCADE_RUN_STATUS_IDLE"}
			}
			payload, _ := json.Marshal(map[string]interface{}{"updates": updates})
			_, _ = w.Write(encodeConnectEnvelope(payload))
			if flusher != nil {
				flusher.Flush()
			}
		}
		select {
		case <-r.Context().Done():
		case <-doneStream:
		}
	}))
	t.Cleanup(srv.Close)

	_, portStr, _ := net.SplitHostPort(srv.Listener.Addr().String())
	port, _ := strconv.Atoi(portStr)
	p := &Proxy{
		streamClient: func() *http.Client {
			cp := *srv.Client()
			cp.Timeout = 0
			return &cp
		}(),
		activePort:  port,
		activeToken: "tok",
	}
	t.Cleanup(func() { p.summariesHub.StopAll() })

	p.summariesHub.EnsureStarted(p, port)
	if !p.summariesHub.WaitReady(context.Background(), port, 1500*time.Millisecond) {
		t.Fatalf("expected WaitReady to commit exact 200-item burst after idle delay")
	}
	snap, ok := p.summariesHub.SnapshotEntries(port)
	if !ok || len(snap) != 200 {
		t.Fatalf("expected 200 snapshot entries, ok=%v len=%d", ok, len(snap))
	}
}

func TestZeroRPCExecutorTerminationErrorDetection(t *testing.T) {
	t.Setenv("MGY_MAX_HISTORICAL_SYNC", "0")
	var trajRPCHits int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"trajectorySummaries": map[string]interface{}{
					"err-unread": map[string]interface{}{
						"summary":                         "Unread crashed run",
						"stepCount":                       4,
						"status":                          "CASCADE_RUN_STATUS_IDLE",
						"latestExecutorTerminationReason": "EXECUTOR_TERMINATION_REASON_ERROR",
						"lastModifiedTime":                time.Now().Add(-5 * time.Minute).UTC().Format(time.RFC3339),
					},
					"retrying-now": map[string]interface{}{
						"summary":                         "Retrying after previous error",
						"stepCount":                       5,
						"status":                          "CASCADE_RUN_STATUS_RUNNING",
						"latestExecutorTerminationReason": "EXECUTOR_TERMINATION_REASON_ERROR",
						"lastModifiedTime":                time.Now().UTC().Format(time.RFC3339),
					},
					"archived-err": map[string]interface{}{
						"summary":                         "Old archived error",
						"stepCount":                       4,
						"status":                          "CASCADE_RUN_STATUS_IDLE",
						"latestExecutorTerminationReason": "EXECUTOR_TERMINATION_REASON_ERROR",
						"lastModifiedTime":                time.Now().Add(-48 * time.Hour).UTC().Format(time.RFC3339),
						"annotations":                     map[string]interface{}{"archived": true},
					},
				},
			})
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
			atomic.AddInt32(&trajRPCHits, 1)
			http.Error(w, "should not be called for already-resolved err-unread", http.StatusInternalServerError)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	_, portStr, _ := net.SplitHostPort(srv.Listener.Addr().String())
	port, _ := strconv.Atoi(portStr)

	p := &Proxy{
		mediumClient: srv.Client(),
		shortClient:  srv.Client(),
	}

	req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader("{}"))
	rec := httptest.NewRecorder()
	p.handleGetAllCascadeTrajectories(rec, req, port, "tok")

	if rec.Code != http.StatusOK {
		t.Fatalf("expected HTTP 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		TrajectorySummaries map[string]map[string]interface{} `json:"trajectorySummaries"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	errUnread := resp.TrajectorySummaries["err-unread"]
	if errUnread["hasError"] != true || errUnread["status"] != "CASCADE_RUN_STATUS_ERROR" {
		t.Fatalf("expected err-unread marked hasError=true & CASCADE_RUN_STATUS_ERROR in 0ms, got hasError=%v status=%v",
			errUnread["hasError"], errUnread["status"])
	}

	retrying := resp.TrajectorySummaries["retrying-now"]
	if retrying["status"] != "CASCADE_RUN_STATUS_RUNNING" || retrying["hasError"] == true {
		t.Fatalf("expected retrying-now to stay RUNNING without error override, got hasError=%v status=%v",
			retrying["hasError"], retrying["status"])
	}

	archived := resp.TrajectorySummaries["archived-err"]
	if archived["hasError"] == true {
		t.Fatalf("expected archived-err skipped from live error enrichment, got %v", archived["hasError"])
	}
}

func TestSyncHistoricalTrajectoriesSkipsArchivedSessions(t *testing.T) {
	tmpHome := testutil.TempHome(t)
	t.Setenv("MGY_ANTIGRAVITY_DATA_DIR", filepath.Join(tmpHome, ".gemini", "antigravity"))
	t.Setenv("MGY_MAX_HISTORICAL_SYNC", "3")

	convDir := filepath.Join(tmpHome, ".gemini", "antigravity", "conversations")
	annDir := filepath.Join(tmpHome, ".gemini", "antigravity", "annotations")
	if err := os.MkdirAll(convDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(annDir, 0o755); err != nil {
		t.Fatal(err)
	}

	baseTime := time.Now().Add(-10 * time.Minute)
	// Create 3 older active .db files (>48KB so not skipped as empty drafts), using realistic UUID names.
	bigBlob := make([]byte, 64*1024)
	activeIDs := []string{
		"11111111-1111-1111-1111-111111111101",
		"11111111-1111-1111-1111-111111111102",
		"11111111-1111-1111-1111-111111111103",
	}
	archivedIDs := []string{
		"22222222-2222-2222-2222-222222222201",
		"22222222-2222-2222-2222-222222222202",
		"22222222-2222-2222-2222-222222222203",
		"22222222-2222-2222-2222-222222222204",
		"22222222-2222-2222-2222-222222222205",
	}
	for i, id := range activeIDs {
		p := filepath.Join(convDir, id+".db")
		if err := os.WriteFile(p, bigBlob, 0o600); err != nil {
			t.Fatal(err)
		}
		mt := baseTime.Add(time.Duration(i+1) * time.Second)
		_ = os.Chtimes(p, mt, mt)
	}
	// Create 5 NEWER archived .db files that would starve the 3-slot cap if not skipped.
	for i, id := range archivedIDs {
		p := filepath.Join(convDir, id+".db")
		if err := os.WriteFile(p, bigBlob, 0o600); err != nil {
			t.Fatal(err)
		}
		mt := baseTime.Add(time.Duration(100+i+1) * time.Second)
		_ = os.Chtimes(p, mt, mt)
		annPath := filepath.Join(annDir, id+".pbtxt")
		if err := os.WriteFile(annPath, []byte("archived: true\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	var (
		mu     sync.Mutex
		loaded = make(map[string]bool)
	)
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/LoadTrajectory") {
			var body struct {
				CascadeID string `json:"cascadeId"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			loaded[body.CascadeID] = true
			mu.Unlock()
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{}`))
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(srv.Close)

	_, portStr, _ := net.SplitHostPort(srv.Listener.Addr().String())
	port, _ := strconv.Atoi(portStr)

	ResetHistoricalSyncState()
	t.Cleanup(ResetHistoricalSyncState)

	p := &Proxy{shortClient: srv.Client(), mediumClient: srv.Client()}
	if err := p.SyncHistoricalTrajectories(port, "tok"); err != nil {
		t.Fatalf("SyncHistoricalTrajectories failed: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(loaded) != 3 {
		t.Fatalf("expected exactly 3 active sessions loaded, got %d: %v", len(loaded), loaded)
	}
	for _, id := range activeIDs {
		if !loaded[id] {
			t.Fatalf("expected %s to be loaded, loaded=%v", id, loaded)
		}
	}
	for _, id := range archivedIDs {
		if loaded[id] {
			t.Fatalf("archived session %s must not consume preload slots", id)
		}
	}
}
