package proxy

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func newSnapshotProxy(t *testing.T) (*Proxy, int, *int32) {
	t.Helper()
	var hits int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		w.Write([]byte(`{"trajectorySummaries":{"a":{"summary":"x"}}}`))
	}))
	t.Cleanup(srv.Close)
	_, portStr, _ := net.SplitHostPort(srv.Listener.Addr().String())
	port, _ := strconv.Atoi(portStr)
	p := &Proxy{mediumClient: srv.Client()}
	return p, port, &hits
}

func TestFetchAllTrajectoriesRawSharesAndInvalidates(t *testing.T) {
	p, port, hits := newSnapshotProxy(t)

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := p.fetchAllTrajectoriesRaw(context.Background(), port, "tok"); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if _, err := p.fetchAllTrajectoriesRaw(context.Background(), port, "tok"); err != nil {
		t.Fatal(err)
	}
	if n := atomic.LoadInt32(hits); n != 1 {
		t.Fatalf("expected 1 upstream call for concurrent+cached reads, got %d", n)
	}

	p.invalidateAllTrajectories()
	if _, err := p.fetchAllTrajectoriesRaw(context.Background(), port, "tok"); err != nil {
		t.Fatal(err)
	}
	if n := atomic.LoadInt32(hits); n != 2 {
		t.Fatalf("expected refetch after invalidate, got %d calls", n)
	}
}

func TestIsReadOnlyRPC(t *testing.T) {
	for path, want := range map[string]bool{
		"/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories": true,
		"/api/exa.language_server_pb.LanguageServerService/StartCascade":              false,
		"/api/exa.language_server_pb.LanguageServerService/DeleteCascadeTrajectory":   false,
	} {
		if got := isReadOnlyRPC(path); got != want {
			t.Errorf("%s: got %v want %v", path, got, want)
		}
	}
}

func TestCompactSummariesForWidget(t *testing.T) {
	in := map[string]map[string]interface{}{
		"active-1": {
			"summary":              "Fix widget skeleton",
			"stepCount":            12,
			"status":               "CASCADE_RUN_STATUS_RUNNING",
			"workspaceName":        "antigravity-mobile",
			"needsInput":           true,
			"trajectoryMetadata":   map[string]interface{}{"huge": "payload"},
			"latestNotifyUserStep": map[string]interface{}{"markdown": "big step"},
			"annotations": map[string]interface{}{
				"title":          "Widget Fix",
				"markedAsUnread": true,
				"extraBlob":      "drop-me",
			},
		},
		"archived-1": {
			"summary": "Old archived",
			"annotations": map[string]interface{}{
				"archived": true,
			},
		},
	}
	got := compactSummariesForWidget(in)
	if _, exists := got["archived-1"]; exists {
		t.Fatalf("expected archived session to be excluded")
	}
	item, ok := got["active-1"]
	if !ok {
		t.Fatalf("expected active-1 to be kept")
	}
	if _, leaked := item["trajectoryMetadata"]; leaked {
		t.Fatalf("expected trajectoryMetadata to be stripped")
	}
	if _, leaked := item["latestNotifyUserStep"]; leaked {
		t.Fatalf("expected latestNotifyUserStep to be stripped")
	}
	ann, _ := item["annotations"].(map[string]interface{})
	if ann["title"] != "Widget Fix" {
		t.Fatalf("expected title preserved, got %v", ann["title"])
	}
	if _, leaked := ann["extraBlob"]; leaked {
		t.Fatalf("expected extraBlob stripped from annotations")
	}
}

func TestGetAllCascadeTrajectories_SurvivesInFlightInvalidation(t *testing.T) {
	inFlight := make(chan struct{})
	release := make(chan struct{})
	var callCount atomic.Int32

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories") {
			if callCount.Add(1) == 1 {
				close(inFlight)
				<-release
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"trajectorySummaries":{"conv-1":{"status":"CASCADE_RUN_STATUS_IDLE","stepCount":3,"summary":"Hello"}}}`))
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(srv.Close)

	_, portStr, _ := net.SplitHostPort(srv.Listener.Addr().String())
	port, _ := strconv.Atoi(portStr)
	p := &Proxy{
		mediumClient: srv.Client(),
		activePort:   port,
		activeToken:  "tok-inval",
	}

	done := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader(`{}`))
		req.Header.Set("X-Exclude-Archived", "1")
		rec := httptest.NewRecorder()
		p.handleGetAllCascadeTrajectories(rec, req, port, "tok-inval")
		done <- rec
	}()

	<-inFlight
	p.invalidateAllTrajectories()
	close(release)

	rec1 := <-done
	if rec1.Code != http.StatusOK {
		t.Fatalf("first request status = %d, body = %s", rec1.Code, rec1.Body.String())
	}
	var body1 struct {
		TrajectorySummaries map[string]json.RawMessage `json:"trajectorySummaries"`
	}
	if err := json.Unmarshal(rec1.Body.Bytes(), &body1); err != nil {
		t.Fatalf("unmarshal first response: %v (body=%s)", err, rec1.Body.String())
	}
	if len(body1.TrajectorySummaries) != 1 || body1.TrajectorySummaries["conv-1"] == nil {
		t.Fatalf("expected conv-1 in first response, got body=%s", rec1.Body.String())
	}

	req2 := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader(`{}`))
	req2.Header.Set("X-Exclude-Archived", "1")
	rec2 := httptest.NewRecorder()
	p.handleGetAllCascadeTrajectories(rec2, req2, port, "tok-inval")
	if rec2.Code != http.StatusOK {
		t.Fatalf("second request status = %d, body = %s", rec2.Code, rec2.Body.String())
	}
	var body2 struct {
		TrajectorySummaries map[string]json.RawMessage `json:"trajectorySummaries"`
	}
	if err := json.Unmarshal(rec2.Body.Bytes(), &body2); err != nil {
		t.Fatalf("unmarshal second response: %v (body=%s)", err, rec2.Body.String())
	}
	if len(body2.TrajectorySummaries) != 1 || body2.TrajectorySummaries["conv-1"] == nil {
		t.Fatalf("expected conv-1 in second response, got body=%s", rec2.Body.String())
	}
}

func TestFetchAllTrajectoriesEntries_BreaksReactiveDeltaLivelockAfterInvalidate(t *testing.T) {
	inFlight := make(chan struct{})
	release := make(chan struct{})
	var upstreamHits atomic.Int32

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories") {
			if upstreamHits.Add(1) == 1 {
				close(inFlight)
				<-release
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"trajectorySummaries":{"conv-1":{"status":"CASCADE_RUN_STATUS_RUNNING","stepCount":4,"summary":"Old"}}}`))
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(srv.Close)

	_, portStr, _ := net.SplitHostPort(srv.Listener.Addr().String())
	port, _ := strconv.Atoi(portStr)
	p := &Proxy{
		mediumClient: srv.Client(),
		activePort:   port,
		activeToken:  "tok-livelock",
	}

	p.summariesHub.mu.Lock()
	p.summariesHub.port = port
	p.summariesHub.ready = true
	p.summariesHub.live = true
	p.summariesHub.cancel = func() {}
	p.summariesHub.mu.Unlock()
	p.applyReactiveSummaryUpdates(port, "tok-livelock", map[string]json.RawMessage{
		"conv-1": json.RawMessage(`{"status":"CASCADE_RUN_STATUS_RUNNING","stepCount":4,"summary":"Old"}`),
	}, true)
	p.invalidateAllTrajectories()

	type res struct {
		entries map[string]json.RawMessage
		err     error
	}
	done := make(chan res, 1)
	go func() {
		entries, _, err := p.fetchAllTrajectoriesEntriesMaxAge(context.Background(), port, "tok-livelock", 10*time.Second)
		done <- res{entries: entries, err: err}
	}()

	<-inFlight
	p.applyReactiveSummaryUpdates(port, "tok-livelock", map[string]json.RawMessage{
		"conv-1": json.RawMessage(`{"status":"CASCADE_RUN_STATUS_RUNNING","stepCount":5,"summary":"Updated"}`),
	}, false)
	close(release)

	r1 := <-done
	if r1.err != nil {
		t.Fatalf("fetchAllTrajectoriesEntriesMaxAge failed: %v", r1.err)
	}
	if r1.entries == nil || !strings.Contains(string(r1.entries["conv-1"]), `"stepCount":5`) {
		t.Fatalf("expected merged latest reactive entry with stepCount 5, got %s", string(r1.entries["conv-1"]))
	}

	r2Entries, _, err := p.fetchAllTrajectoriesEntriesMaxAge(context.Background(), port, "tok-livelock", 10*time.Second)
	if err != nil {
		t.Fatalf("second fetch failed: %v", err)
	}
	if len(r2Entries) != 1 || !strings.Contains(string(r2Entries["conv-1"]), `"stepCount":5`) {
		t.Fatalf("expected cached entry with stepCount 5, got %s", string(r2Entries["conv-1"]))
	}
	if hits := upstreamHits.Load(); hits != 1 {
		t.Fatalf("expected second fetch to hit populated cache (1 upstream call), got %d", hits)
	}
}

func TestApplyReactiveSummaryUpdates_UnchangedDeltaEarlyExit(t *testing.T) {
	p := &Proxy{
		activePort:  41235,
		activeToken: "tok-noop",
	}
	raw := json.RawMessage(`{"status":"CASCADE_RUN_STATUS_IDLE","stepCount":2,"summary":"Same"}`)
	p.applyReactiveSummaryUpdates(41235, "tok-noop", map[string]json.RawMessage{
		"conv-1": raw,
	}, true)

	p.allTrajectories.mu.Lock()
	genBefore := p.allTrajectories.gen
	p.allTrajectories.mu.Unlock()

	// Identical delta and removal of non-existent ID must exit early without bumping s.gen
	// and return false so stream callers skip redundant h.broadcast() wakeups.
	if changed := p.applyReactiveSummaryUpdatesForBackendGen(41235, "tok-noop", backendTypeLocal, map[string]json.RawMessage{
		"conv-1":      raw,
		"nonexistent": json.RawMessage(`null`),
	}, false, 0, false); changed {
		t.Fatalf("expected unchanged delta to return false to avoid redundant broadcast")
	}

	p.allTrajectories.mu.Lock()
	genAfter := p.allTrajectories.gen
	p.allTrajectories.mu.Unlock()
	if genAfter != genBefore {
		t.Fatalf("expected unchanged delta to exit early without bumping snapshot gen: before=%d after=%d", genBefore, genAfter)
	}

	// An actual summary change must still return true and bump s.gen.
	updatedRaw := json.RawMessage(`{"status":"CASCADE_RUN_STATUS_IDLE","stepCount":3,"summary":"Changed"}`)
	if changed := p.applyReactiveSummaryUpdatesForBackendGen(41235, "tok-noop", backendTypeLocal, map[string]json.RawMessage{
		"conv-1": updatedRaw,
	}, false, 0, false); !changed {
		t.Fatalf("expected real summary delta to return true")
	}
	p.allTrajectories.mu.Lock()
	genAfterChange := p.allTrajectories.gen
	p.allTrajectories.mu.Unlock()
	if genAfterChange <= genAfter {
		t.Fatalf("expected real summary delta to bump snapshot gen: before=%d after=%d", genAfter, genAfterChange)
	}
}

func TestFetchAllTrajectoriesEntries_LivelockRecoveryDoesNotResurrectReactiveDeletion(t *testing.T) {
	inFlight := make(chan struct{})
	release := make(chan struct{})
	var upstreamHits atomic.Int32

	const delID = "conv-del-in-flight-191"
	t.Cleanup(func() {
		ClearExternallyEvictedCascade(delID)
	})

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories") {
			if upstreamHits.Add(1) == 1 {
				close(inFlight)
				<-release
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"trajectorySummaries":{"conv-1":{"status":"CASCADE_RUN_STATUS_RUNNING","stepCount":4,"summary":"Old"},"` + delID + `":{"status":"CASCADE_RUN_STATUS_IDLE","stepCount":2,"summary":"ToBeDeleted"}}}`))
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(srv.Close)

	_, portStr, _ := net.SplitHostPort(srv.Listener.Addr().String())
	port, _ := strconv.Atoi(portStr)
	p := &Proxy{
		mediumClient: srv.Client(),
		activePort:   port,
		activeToken:  "tok-livelock-del",
	}

	p.summariesHub.mu.Lock()
	p.summariesHub.port = port
	p.summariesHub.ready = true
	p.summariesHub.live = true
	p.summariesHub.cancel = func() {}
	p.summariesHub.mu.Unlock()
	p.applyReactiveSummaryUpdates(port, "tok-livelock-del", map[string]json.RawMessage{
		"conv-1": json.RawMessage(`{"status":"CASCADE_RUN_STATUS_RUNNING","stepCount":4,"summary":"Old"}`),
		delID:    json.RawMessage(`{"status":"CASCADE_RUN_STATUS_IDLE","stepCount":2,"summary":"ToBeDeleted"}`),
	}, true)
	p.invalidateAllTrajectories()

	type res struct {
		entries map[string]json.RawMessage
		err     error
	}
	done := make(chan res, 1)
	go func() {
		entries, _, err := p.fetchAllTrajectoriesEntriesMaxAge(context.Background(), port, "tok-livelock-del", 10*time.Second)
		done <- res{entries: entries, err: err}
	}()

	<-inFlight
	// While flight is in progress on an empty cache, conv-1 advances and delID is deleted via reactive delta.
	p.applyReactiveSummaryUpdates(port, "tok-livelock-del", map[string]json.RawMessage{
		"conv-1": json.RawMessage(`{"status":"CASCADE_RUN_STATUS_RUNNING","stepCount":5,"summary":"Updated"}`),
		delID:    json.RawMessage(`null`),
	}, false)
	close(release)

	r1 := <-done
	if r1.err != nil {
		t.Fatalf("fetchAllTrajectoriesEntriesMaxAge failed: %v", r1.err)
	}
	if _, resurrected := r1.entries[delID]; resurrected {
		t.Fatalf("expected deleted cascade %s not to be resurrected in first response, got %v", delID, r1.entries)
	}
	if !strings.Contains(string(r1.entries["conv-1"]), `"stepCount":5`) {
		t.Fatalf("expected updated conv-1 with stepCount 5, got %s", string(r1.entries["conv-1"]))
	}

	r2Entries, _, err := p.fetchAllTrajectoriesEntriesMaxAge(context.Background(), port, "tok-livelock-del", 10*time.Second)
	if err != nil {
		t.Fatalf("second fetch failed: %v", err)
	}
	if _, resurrected := r2Entries[delID]; resurrected {
		t.Fatalf("expected deleted cascade %s not to be resurrected in cached snapshot, got %v", delID, r2Entries)
	}
	if len(r2Entries) != 1 || !strings.Contains(string(r2Entries["conv-1"]), `"stepCount":5`) {
		t.Fatalf("expected cached snapshot with only updated conv-1, got %v", r2Entries)
	}
	if hits := upstreamHits.Load(); hits != 1 {
		t.Fatalf("expected second fetch to hit populated cache (1 upstream call), got %d", hits)
	}
}

func TestFetchAllTrajectoriesEntries_FastPathLazilyParsesBodyOnlySnapshot(t *testing.T) {
	p := &Proxy{
		activePort:  41236,
		activeToken: "tok-body-only",
	}
	p.allTrajectories.mu.Lock()
	p.allTrajectories.port = 41236
	p.allTrajectories.token = "tok-body-only"
	p.allTrajectories.fetchedAt = time.Now()
	p.allTrajectories.body = []byte(`{"trajectorySummaries":{"conv-body":{"status":"CASCADE_RUN_STATUS_IDLE","stepCount":7,"summary":"FromBody"}}}`)
	p.allTrajectories.entries = nil
	p.allTrajectories.parsed = nil
	p.allTrajectories.mu.Unlock()

	entries, idx, err := p.fetchAllTrajectoriesEntriesMaxAge(context.Background(), 41236, "tok-body-only", 10*time.Second)
	if err != nil {
		t.Fatalf("fetchAllTrajectoriesEntriesMaxAge failed: %v", err)
	}
	if entries == nil || entries["conv-body"] == nil {
		t.Fatalf("expected lazily parsed conv-body entry, got %v", entries)
	}
	if idx == nil || len(idx.sortedIDs) != 1 {
		t.Fatalf("expected lazily built parsed index with 1 entry, got %+v", idx)
	}
}

func TestIsRawSummaryFresher_PromotesTerminalStatusOverStuckRunning(t *testing.T) {
	tMod := "2026-12-22T15:00:00Z"
	tOlder := "2026-12-22T14:59:59Z"
	tViewNew := "2026-12-22T15:01:00Z"

	stuckRunning := json.RawMessage(`{"summary":"Deploy","stepCount":12,"status":"CASCADE_RUN_STATUS_RUNNING","lastModifiedTime":"` + tMod + `","backgroundTaskCount":1,"notFullyIdle":true,"annotations":{"title":"Custom Deploy","lastUserViewTime":"` + tViewNew + `"}}`)

	for _, terminalStatus := range []string{
		"CASCADE_RUN_STATUS_IDLE",
		"CASCADE_RUN_STATUS_COMPLETED",
		"CASCADE_RUN_STATUS_FAILED",
		"CASCADE_RUN_STATUS_CANCELED",
		"CASCADE_RUN_STATUS_WAITING_FOR_USER",
	} {
		cand := json.RawMessage(`{"summary":"Deploy","stepCount":12,"status":"` + terminalStatus + `","lastModifiedTime":"` + tMod + `"}`)
		if !isRawSummaryFresher(cand, stuckRunning) {
			t.Fatalf("expected fresh %s summary at equal timestamp/stepCount to replace stuck RUNNING", terminalStatus)
		}
		merged := preserveRicherStreamFields(cand, stuckRunning)
		if strings.Contains(string(merged), `"notFullyIdle"`) || strings.Contains(string(merged), `"backgroundTaskCount"`) {
			t.Fatalf("must not carry stale RUNNING stream fields onto %s summary: %s", terminalStatus, string(merged))
		}
		if !strings.Contains(string(merged), `"Custom Deploy"`) || !strings.Contains(string(merged), tViewNew) {
			t.Fatalf("expected custom title and fresher lastUserViewTime preserved on %s transition: %s", terminalStatus, string(merged))
		}
	}

	// Empty status must not override RUNNING.
	candEmptyStatus := json.RawMessage(`{"summary":"Deploy","stepCount":12,"lastModifiedTime":"` + tMod + `"}`)
	if isRawSummaryFresher(candEmptyStatus, stuckRunning) {
		t.Fatalf("candidate with empty status must not override RUNNING")
	}

	// Strictly older timestamp or lower stepCount must still be rejected.
	candOlderTime := json.RawMessage(`{"summary":"Deploy","stepCount":12,"status":"CASCADE_RUN_STATUS_IDLE","lastModifiedTime":"` + tOlder + `"}`)
	if isRawSummaryFresher(candOlderTime, stuckRunning) {
		t.Fatalf("older IDLE candidate must not override newer RUNNING summary")
	}
	candLowerSteps := json.RawMessage(`{"summary":"Deploy","stepCount":11,"status":"CASCADE_RUN_STATUS_IDLE","lastModifiedTime":"` + tMod + `"}`)
	if isRawSummaryFresher(candLowerSteps, stuckRunning) {
		t.Fatalf("lower-step IDLE candidate must not override higher-step RUNNING summary")
	}
}

func TestIsRawSummaryFresher_PromotesSummaryMatchingPatchedAnnotationTitle(t *testing.T) {
	tMod := "2026-12-23T06:00:00Z"
	// Existing cached summary had annotations.title patched locally from Desktop .pbtxt while
	// summary still holds the stale initial user prompt.
	existingPatched := json.RawMessage(`{"summary":"帮我排查一下本地网络代理分流规则为什么可以正常访问目标服务。","stepCount":2,"status":"CASCADE_RUN_STATUS_IDLE","lastModifiedTime":"` + tMod + `","annotations":{"title":"Proxy Routing Availability Check"}}`)
	candCaughtUp := json.RawMessage(`{"summary":"Proxy Routing Availability Check","stepCount":2,"status":"CASCADE_RUN_STATUS_IDLE","lastModifiedTime":"` + tMod + `","annotations":{"title":"Proxy Routing Availability Check"}}`)
	if !isRawSummaryFresher(candCaughtUp, existingPatched) {
		t.Fatalf("expected GAT summary catching up to match patched annotations.title to be considered fresher")
	}

	// Genuine manual rename: candidate summary does NOT match existing annotations.title.
	existingManual := json.RawMessage(`{"summary":"Auto Generated Summary","stepCount":2,"status":"CASCADE_RUN_STATUS_IDLE","lastModifiedTime":"` + tMod + `","annotations":{"title":"My Custom Title"}}`)
	candDivergent := json.RawMessage(`{"summary":"Some Other Summary","stepCount":2,"status":"CASCADE_RUN_STATUS_IDLE","lastModifiedTime":"` + tMod + `","annotations":{"title":"My Custom Title"}}`)
	if isRawSummaryFresher(candDivergent, existingManual) {
		t.Fatalf("must not treat divergent equal-timestamp GAT summary as fresher over existing custom title")
	}
}
