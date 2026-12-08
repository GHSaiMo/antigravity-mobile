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
)

func TestFetchAllTrajectoriesCompletePrefersFresherGATOverStaleHub(t *testing.T) {
	t1 := time.Date(2026, 12, 8, 1, 0, 0, 0, time.UTC).Format(time.RFC3339Nano)
	t2 := time.Date(2026, 12, 8, 2, 0, 0, 0, time.UTC).Format(time.RFC3339Nano)
	t3 := time.Date(2026, 12, 8, 3, 0, 0, 0, time.UTC).Format(time.RFC3339Nano)

	gatPayload := fmt.Sprintf(`{"trajectorySummaries":{
		"conv-reuse":{"summary":"Daily Digest","stepCount":12,"status":"CASCADE_RUN_STATUS_IDLE","lastModifiedTime":%q},
		"conv-rich":{"summary":"Live Cron","stepCount":8,"status":"CASCADE_RUN_STATUS_IDLE","lastModifiedTime":%q},
		"conv-cloud":{"summary":"Local Collision","stepCount":99,"status":"CASCADE_RUN_STATUS_IDLE","lastModifiedTime":%q}
	}}`, t3, t2, t3)

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(gatPayload))
	}))
	defer srv.Close()

	_, portStr, _ := net.SplitHostPort(srv.Listener.Addr().String())
	port, _ := strconv.Atoi(portStr)

	p := &Proxy{
		mediumClient: srv.Client(),
		activePort:   port,
		activeToken:  "tok",
	}

	// Seed summariesHub directly to simulate a live JetboxSubscribeToSummaries snapshot
	// where conv-reuse missed a desktop/sidecar update, conv-rich has richer streaming fields,
	// and conv-cloud belongs to a cloud backend.
	_, hubCancel := context.WithCancel(context.Background())
	t.Cleanup(hubCancel)
	p.summariesHub.mu.Lock()
	p.summariesHub.port = port
	p.summariesHub.ready = true
	p.summariesHub.keepAlive = true
	p.summariesHub.cancel = hubCancel
	p.summariesHub.entriesByBackend = map[string]map[string]json.RawMessage{
		backendTypeLocal: {
			"conv-reuse": json.RawMessage(fmt.Sprintf(`{"summary":"Daily Digest","stepCount":5,"status":"CASCADE_RUN_STATUS_IDLE","lastModifiedTime":%q}`, t1)),
			"conv-rich":  json.RawMessage(fmt.Sprintf(`{"summary":"Live Cron","stepCount":8,"status":"CASCADE_RUN_STATUS_IDLE","lastModifiedTime":%q,"backgroundTaskCount":1,"notFullyIdle":true}`, t2)),
		},
		backendTypeRemoteAICode: {
			"conv-cloud": json.RawMessage(fmt.Sprintf(`{"summary":"Cloud Job","stepCount":4,"status":"CASCADE_RUN_STATUS_IDLE","lastModifiedTime":%q,"cloud":true}`, t1)),
		},
	}
	p.summariesHub.cloudIDs = map[string]string{"conv-cloud": backendTypeRemoteAICode}
	p.summariesHub.rebuildMergedEntriesLocked()
	p.summariesHub.mu.Unlock()

	entries, _, err := p.fetchAllTrajectoriesComplete(context.Background(), port, "tok")
	if err != nil {
		t.Fatalf("fetchAllTrajectoriesComplete failed: %v", err)
	}

	// 1. conv-reuse must adopt the fresher GetAllCascadeTrajectories summary (stepCount=12, t3)
	// even though it was NOT mutated through mgy (isCascadeRecentlyMutated == false).
	var gotReuse summaryFreshnessProbe
	if err := json.Unmarshal(entries["conv-reuse"], &gotReuse); err != nil {
		t.Fatalf("unmarshal conv-reuse: %v", err)
	}
	if gotReuse.StepCount != 12 {
		t.Fatalf("expected conv-reuse stepCount=12 from fresher GAT, got %d (%s)", gotReuse.StepCount, string(entries["conv-reuse"]))
	}
	// Must also be promoted back into summariesHub so LookupSummaryRaw sees stepCount=12 immediately.
	rawHubReuse := p.LookupSummaryRaw("conv-reuse")
	var hubReuse summaryFreshnessProbe
	if err := json.Unmarshal(rawHubReuse, &hubReuse); err != nil || hubReuse.StepCount != 12 {
		t.Fatalf("expected summariesHub conv-reuse promoted to stepCount=12, got %s (err=%v)", string(rawHubReuse), err)
	}

	// 2. conv-rich had equal freshness, so richer JetboxSubscribeToSummaries fields must be preserved.
	if !strings.Contains(string(entries["conv-rich"]), `"backgroundTaskCount":1`) {
		t.Fatalf("expected conv-rich to preserve backgroundTaskCount from summariesHub, got %s", string(entries["conv-rich"]))
	}

	// 3. conv-cloud must never be clobbered by a non-cloud local summary.
	if !summaryJSONHasCloudFlag(entries["conv-cloud"]) {
		t.Fatalf("expected conv-cloud to remain cloud=true, got %s", string(entries["conv-cloud"]))
	}
}

func TestFetchUpstreamTrajectoryBypassesIdleCacheWhenSummaryFresher(t *testing.T) {
	const cid = "sched-reuse-cache-bust-test"
	ClearTrajectoryCache(cid)
	t.Cleanup(func() { ClearTrajectoryCache(cid) })

	var upstreamHits int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&upstreamHits, 1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"status":"CASCADE_RUN_STATUS_IDLE",
			"numTotalSteps":6,
			"trajectory":{
				"cascadeId":"` + cid + `",
				"summary":"Scheduled Digest",
				"steps":[
					{"type":"CORTEX_STEP_TYPE_USER_INPUT","status":"CORTEX_STEP_STATUS_DONE","userInput":{"userResponse":"run 1"}},
					{"type":"CORTEX_STEP_TYPE_PLANNER_RESPONSE","status":"CORTEX_STEP_STATUS_DONE","plannerResponse":{"response":"resp 1"}},
					{"type":"CORTEX_STEP_TYPE_USER_INPUT","status":"CORTEX_STEP_STATUS_DONE","userInput":{"userResponse":"run 2"}},
					{"type":"CORTEX_STEP_TYPE_PLANNER_RESPONSE","status":"CORTEX_STEP_STATUS_DONE","plannerResponse":{"response":"resp 2"}},
					{"type":"CORTEX_STEP_TYPE_USER_INPUT","status":"CORTEX_STEP_STATUS_DONE","userInput":{"userResponse":"run 3"}},
					{"type":"CORTEX_STEP_TYPE_PLANNER_RESPONSE","status":"CORTEX_STEP_STATUS_DONE","plannerResponse":{"response":"resp 3"}}
				]
			}
		}`))
	}))
	defer srv.Close()

	_, portStr, _ := net.SplitHostPort(srv.Listener.Addr().String())
	port, _ := strconv.Atoi(portStr)

	p := &Proxy{
		mediumClient: srv.Client(),
		shortClient:  srv.Client(),
		activePort:   port,
		activeToken:  "tok",
	}

	fetchedAt := time.Now().Add(-5 * time.Second)
	cachedResp := &upstreamTrajectoryResp{
		Status:        "CASCADE_RUN_STATUS_IDLE",
		NumTotalSteps: 2,
	}
	cachedResp.Trajectory.CascadeID = cid
	cachedResp.Trajectory.Summary = "Scheduled Digest"
	cachedResp.Trajectory.Steps = []TrajectoryStep{
		{Type: "CORTEX_STEP_TYPE_USER_INPUT", Status: "CORTEX_STEP_STATUS_DONE"},
		{Type: "CORTEX_STEP_TYPE_PLANNER_RESPONSE", Status: "CORTEX_STEP_STATUS_DONE"},
	}

	defaultTrajCache.trajCacheMu.Lock()
	defaultTrajCache.trajCache[cid] = &trajectoryCacheEntry{
		fetchedAt: fetchedAt,
		port:      port,
		data:      cachedResp,
	}
	defaultTrajCache.trajCacheMu.Unlock()

	// Seed summariesHub with matching 2-step summary (older than fetchedAt): 60s idle cache should HIT.
	oldMod := fetchedAt.Add(-2 * time.Second).UTC().Format(time.RFC3339Nano)
	p.summariesHub.mu.Lock()
	p.summariesHub.port = port
	p.summariesHub.ready = true
	p.summariesHub.entries = map[string]json.RawMessage{
		cid: json.RawMessage(fmt.Sprintf(`{"summary":"Scheduled Digest","stepCount":2,"status":"CASCADE_RUN_STATUS_IDLE","lastModifiedTime":%q}`, oldMod)),
	}
	p.summariesHub.mu.Unlock()

	got1, err := p.fetchUpstreamTrajectoryWithContext(context.Background(), cid, port, "tok")
	if err != nil {
		t.Fatalf("first fetch failed: %v", err)
	}
	if atomic.LoadInt32(&upstreamHits) != 0 || len(got1.Trajectory.Steps) != 2 {
		t.Fatalf("expected 60s idle cache hit (0 upstream hits, 2 steps), got hits=%d steps=%d", atomic.LoadInt32(&upstreamHits), len(got1.Trajectory.Steps))
	}

	// Simulate an external scheduled task advancing the session to 6 steps: cache MUST bust immediately.
	newMod := time.Now().Add(1 * time.Second).UTC().Format(time.RFC3339Nano)
	p.summariesHub.mu.Lock()
	p.summariesHub.entries[cid] = json.RawMessage(fmt.Sprintf(`{"summary":"Scheduled Digest","stepCount":6,"status":"CASCADE_RUN_STATUS_IDLE","lastModifiedTime":%q}`, newMod))
	p.summariesHub.mu.Unlock()

	got2, err := p.fetchUpstreamTrajectoryWithContext(context.Background(), cid, port, "tok")
	if err != nil {
		t.Fatalf("second fetch failed: %v", err)
	}
	if atomic.LoadInt32(&upstreamHits) != 1 || len(got2.Trajectory.Steps) != 6 {
		t.Fatalf("expected immediate cache bust on fresher summary (1 hit, 6 steps), got hits=%d steps=%d", atomic.LoadInt32(&upstreamHits), len(got2.Trajectory.Steps))
	}
}

func TestAutomationsGetSidecarEventsRPCMergeAndReusePayload(t *testing.T) {
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("USERPROFILE", tmpHome)
	t.Setenv("MGY_ANTIGRAVITY_DATA_DIR", "")
	t.Setenv("MULTIGRAVITY_ANTIGRAVITY_DATA_DIR", "")
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", "")

	// Only write a single disk event for "merge-job"; "rpc-only-job" has NO disk events.
	eventsDir := filepath.Join(tmpHome, ".gemini", "antigravity", "sidecar_data", "merge-job", "events")
	if err := os.MkdirAll(eventsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(eventsDir, "20261208_080000_disk.json"),
		[]byte(`{"timestampMs":"1796688000000","payload":{"newConversation":{"conversationId":"conv-disk-1","prompt":"Disk run"}}}`),
		0o644,
	); err != nil {
		t.Fatal(err)
	}

	mockUpstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/exa.language_server_pb.LanguageServerService/GetSidecars":
			_, _ = w.Write([]byte(`{"sidecars":[
				{"sidecarId":"rpc-only-job","status":"SIDECAR_STATUS_RUNNING","config":{"builtin":"schedule","displayName":"RPC Reuse Job","args":["0 8 * * *","--reuse-conversation","agentapi","new-conversation","--","Daily check"]}},
				{"sidecarId":"merge-job","status":"SIDECAR_STATUS_RUNNING","config":{"builtin":"schedule","displayName":"Merge Job","args":["0 9 * * *","agentapi","new-conversation","--","Merge check"]}}
			]}`))
		case "/exa.language_server_pb.LanguageServerService/GetSidecarEvents":
			var body struct {
				SidecarID string `json:"sidecarId"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			switch body.SidecarID {
			case "rpc-only-job":
				// Ascending order (matching real language_server), with reuseConversation + sendMessage payload variants.
				_, _ = w.Write([]byte(`{"events":[
					{"timestampMs":"1796601600000","payload":{"reuseConversation":{"conversationId":"conv-reuse-shared","prompt":"First reuse run"}}},
					{"timestampMs":"1796691600000","payload":{"sendMessage":{"conversation_id":"conv-reuse-shared","message":"Second reuse run"}}}
				]}`))
			case "merge-job":
				// Contains duplicate of the disk event (same timestampMs) + a newer RPC-only event.
				_, _ = w.Write([]byte(`{"events":[
					{"timestampMs":"1796688000000","payload":{"newConversation":{"conversationId":"conv-disk-1","prompt":"Disk run"}}},
					{"timestampMs":"1796695200000","payload":{"newConversation":{"conversationId":"conv-rpc-2","prompt":"Newer RPC run"}}}
				]}`))
			default:
				_, _ = w.Write([]byte(`{"events":[]}`))
			}
		case "/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories":
			_, _ = w.Write([]byte(`{"trajectorySummaries":{
				"conv-reuse-shared":{"status":"CASCADE_RUN_STATUS_IDLE","stepCount":10,"summary":"Shared Reuse Chat"},
				"conv-disk-1":{"status":"CASCADE_RUN_STATUS_IDLE","stepCount":4,"summary":"Disk Run"},
				"conv-rpc-2":{"status":"CASCADE_RUN_STATUS_IDLE","stepCount":6,"summary":"RPC Run"}
			}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer mockUpstream.Close()

	tcpAddr := mockUpstream.Listener.Addr().(*net.TCPAddr)
	p := &Proxy{
		mediumClient: mockUpstream.Client(),
		activePort:   tcpAddr.Port,
		activeToken:  "tok",
	}
	defer p.summariesHub.StopAll()

	req := httptest.NewRequest(http.MethodGet, "/gateway/automations", nil)
	w := httptest.NewRecorder()
	p.HandleGetAutomations(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("HandleGetAutomations returned %d: %s", w.Code, w.Body.String())
	}

	var resp AutomationsResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}

	// Verify rpc-only-job received both reuse runs with conversationId extracted & sorted newest-first.
	var rpcOnlyEvs, mergeEvs []AutomationEvent
	for _, ev := range resp.Events {
		switch ev.SidecarID {
		case "rpc-only-job":
			rpcOnlyEvs = append(rpcOnlyEvs, ev)
		case "merge-job":
			mergeEvs = append(mergeEvs, ev)
		}
	}
	if len(rpcOnlyEvs) != 2 {
		t.Fatalf("expected 2 RPC-only reuse events, got %d: %+v", len(rpcOnlyEvs), rpcOnlyEvs)
	}
	if rpcOnlyEvs[0].ConversationID != "conv-reuse-shared" || rpcOnlyEvs[0].Message != "Second reuse run" {
		t.Fatalf("expected newest reuse event first with conversationId=conv-reuse-shared, got %+v", rpcOnlyEvs[0])
	}
	if rpcOnlyEvs[1].ConversationID != "conv-reuse-shared" || rpcOnlyEvs[1].Message != "First reuse run" {
		t.Fatalf("expected older reuse event second, got %+v", rpcOnlyEvs[1])
	}

	// Verify merge-job deduplicated the disk/RPC overlap and kept the newer RPC event (2 total, not 3).
	if len(mergeEvs) != 2 {
		t.Fatalf("expected 2 merged events (deduped disk+RPC), got %d: %+v", len(mergeEvs), mergeEvs)
	}
	if mergeEvs[0].ConversationID != "conv-rpc-2" {
		t.Fatalf("expected newest merge-job event to be conv-rpc-2, got %+v", mergeEvs[0])
	}
	if mergeEvs[1].ID != "20261208_080000_disk.json" {
		t.Fatalf("expected disk event filename preserved on dedup, got %q", mergeEvs[1].ID)
	}
}

func TestCapAutomationEventsFairlyPreservesLowFrequencySchedules(t *testing.T) {
	base := time.Date(2026, 12, 8, 12, 0, 0, 0, time.Local)
	events := make([]AutomationEvent, 0, 66)
	// 3 high-frequency hourly schedules with 20 recent runs each (60 events total).
	for s := 0; s < 3; s++ {
		sid := fmt.Sprintf("hourly-%d", s)
		for i := 0; i < 20; i++ {
			ts := base.Add(-time.Duration(i*3+s) * time.Minute).Format("2006-01-02 15:04:05")
			events = append(events, AutomationEvent{
				ID:         fmt.Sprintf("%s-%d", sid, i),
				SidecarID:  sid,
				ScheduleID: sid,
				Timestamp:  ts,
				Status:     "success",
			})
		}
	}
	// 2 low-frequency weekly schedules with 3 older runs each (days earlier).
	for _, sid := range []string{"weekly-a", "weekly-b"} {
		for i := 1; i <= 3; i++ {
			ts := base.Add(-time.Duration(i*24) * time.Hour).Format("2006-01-02 15:04:05")
			events = append(events, AutomationEvent{
				ID:         fmt.Sprintf("%s-%d", sid, i),
				SidecarID:  sid,
				ScheduleID: sid,
				Timestamp:  ts,
				Status:     "success",
			})
		}
	}

	capped := capAutomationEventsFairly(events, 60, 5, 200)
	if len(capped) != 60 {
		t.Fatalf("expected 60 capped events, got %d", len(capped))
	}
	counts := make(map[string]int)
	for _, ev := range capped {
		counts[ev.SidecarID]++
	}
	if counts["weekly-a"] != 3 || counts["weekly-b"] != 3 {
		t.Fatalf("expected low-frequency schedules to retain all 3 runs each, got counts=%v", counts)
	}
}

func TestInvalidateAllAccountCachesRestartsSummariesHubForNewAccount(t *testing.T) {
	var mu sync.Mutex
	accountPhase := 1
	var remoteConnects int32
	stopStreams := make(chan struct{})

	writeFrame := func(w http.ResponseWriter, flusher http.Flusher, payload string) {
		_, _ = w.Write(encodeConnectEnvelope([]byte(payload)))
		flusher.Flush()
	}

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/ListProjects"):
			w.Header().Set("Content-Type", "application/json")
			var req struct {
				Backend string `json:"backend"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			if req.Backend == backendTypeRemoteAICode {
				_, _ = w.Write([]byte(`{}`))
				return
			}
			w.WriteHeader(http.StatusNotImplemented)
			_, _ = w.Write([]byte(`{"code":"unimplemented"}`))
		case strings.HasSuffix(r.URL.Path, "/JetboxSubscribeToSummaries"):
			w.Header().Set("Content-Type", "application/connect+json")
			w.WriteHeader(http.StatusOK)
			flusher := w.(http.Flusher)

			// Decode single Connect frame request payload to see backend.
			_, reqBody, _ := readConnectEnvelope(r.Body)
			var req struct {
				Backend string `json:"backend"`
			}
			_ = json.Unmarshal(reqBody, &req)

			mu.Lock()
			phase := accountPhase
			mu.Unlock()

			if req.Backend == backendTypeRemoteAICode {
				atomic.AddInt32(&remoteConnects, 1)
				if phase == 1 {
					writeFrame(w, flusher, `{"updates":{"cloud-acct-a":{"summary":"Cloud A","cloud":true,"status":"CASCADE_RUN_STATUS_IDLE"}}}`)
				} else {
					writeFrame(w, flusher, `{"updates":{"cloud-acct-b":{"summary":"Cloud B","cloud":true,"status":"CASCADE_RUN_STATUS_IDLE"}}}`)
				}
			} else {
				writeFrame(w, flusher, `{"updates":{"local-1":{"summary":"Local","stepCount":2,"status":"CASCADE_RUN_STATUS_IDLE"}}}`)
			}
			select {
			case <-r.Context().Done():
			case <-stopStreams:
			}
		default:
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	defer srv.Close()

	_, portStr, _ := net.SplitHostPort(srv.Listener.Addr().String())
	port, _ := strconv.Atoi(portStr)

	p := &Proxy{
		mediumClient: srv.Client(),
		shortClient:  srv.Client(),
		streamClient: srv.Client(),
		activePort:   port,
		activeToken:  "tok",
	}
	// LIFO defer order: stop active streaming clients and unblock handlers BEFORE srv.Close().
	defer func() {
		p.summariesHub.StopAll()
		close(stopStreams)
		srv.CloseClientConnections()
	}()

	p.summariesHub.EnsureStarted(p, port)

	waitFor := func(desc string, cond func() bool) {
		t.Helper()
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			if cond() {
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatalf("timed out waiting for %s", desc)
	}

	waitFor("account A cloud summary", func() bool {
		snap, ok := p.summariesHub.SnapshotEntries(port)
		if !ok {
			return false
		}
		_, hasA := snap["cloud-acct-a"]
		return hasA && p.IsCloudCascade("cloud-acct-a")
	})

	// Switch active account on the SAME port (in-place account switch).
	mu.Lock()
	accountPhase = 2
	mu.Unlock()
	p.InvalidateAllAccountCaches("acct-b@example.com", "external_switch")

	waitFor("account B cloud summary after switch", func() bool {
		snap, ok := p.summariesHub.SnapshotEntries(port)
		if !ok {
			return false
		}
		_, hasA := snap["cloud-acct-a"]
		_, hasB := snap["cloud-acct-b"]
		return !hasA && hasB && p.IsCloudCascade("cloud-acct-b") && !p.IsCloudCascade("cloud-acct-a")
	})

	if atomic.LoadInt32(&remoteConnects) < 2 {
		t.Fatalf("expected remote summaries stream to reconnect on account switch, connects=%d", atomic.LoadInt32(&remoteConnects))
	}
}
