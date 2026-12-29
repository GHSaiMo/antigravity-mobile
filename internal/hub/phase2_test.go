package hub

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/proxy"
	"antigravity-mobile/internal/testutil"

	"github.com/gorilla/websocket"
)

func TestHubAggregatedTrajectories_SingleflightRevETag304AndInvalidation(t *testing.T) {
	testutil.TempHome(t)

	var remoteCalls atomic.Int32
	var localCalls atomic.Int32

	remoteSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isRPCMethod(r.URL.Path, "GetAllCascadeTrajectories") {
			remoteCalls.Add(1)
			time.Sleep(40 * time.Millisecond)
			writeJSON(w, http.StatusOK, map[string]any{
				"trajectorySummaries": map[string]any{
					"remote-c1": map[string]any{"summary": "Remote Task", "workspaceName": "repoR"},
				},
				"archivedCount": 2,
			})
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer remoteSrv.Close()

	h, err := NewHub(Options{
		HubID:            "hub-p2-sf",
		HubName:          "HubMac",
		DataDir:          t.TempDir(),
		Secret:           "sec-p2-sf",
		DisableDiscovery: true,
		Inspector:        &stubInspector{healthy: true, port: 12345},
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()

	if _, err := h.Store().UpsertNode(NodeConfig{
		ID:      "m1",
		Name:    "M1",
		BaseURL: remoteSrv.URL,
		Token:   "tok-m1",
		Enabled: true,
	}); err != nil {
		t.Fatalf("UpsertNode: %v", err)
	}

	localHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isRPCMethod(r.URL.Path, "GetAllCascadeTrajectories") {
			localCalls.Add(1)
			time.Sleep(40 * time.Millisecond)
			writeJSON(w, http.StatusOK, map[string]any{
				"trajectorySummaries": map[string]any{
					"local-c1": map[string]any{"summary": "Local Task", "workspaceName": "repoL"},
				},
				"archivedCount": 3,
			})
			return
		}
		w.WriteHeader(http.StatusNotFound)
	})
	wrapped := withTestHubAuth(h.WrapHandler(localHandler))

	// 1. Six concurrent callers coalesce into 1 upstream fan-out via singleflight.
	const concurrency = 6
	var wg sync.WaitGroup
	etags := make([]string, concurrency)
	bodies := make([]string, concurrency)
	codes := make([]int, concurrency)
	for i := 0; i < concurrency; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader("{}"))
			rec := httptest.NewRecorder()
			wrapped.ServeHTTP(rec, req)
			codes[idx] = rec.Code
			etags[idx] = rec.Header().Get("ETag")
			bodies[idx] = rec.Body.String()
		}(i)
	}
	wg.Wait()

	if got := remoteCalls.Load(); got != 1 {
		t.Fatalf("expected singleflight to coalesce 6 concurrent requests into 1 remote call, got %d", got)
	}
	if got := localCalls.Load(); got != 1 {
		t.Fatalf("expected singleflight to coalesce 6 concurrent requests into 1 local call, got %d", got)
	}
	firstETag := etags[0]
	if !strings.HasPrefix(firstETag, `W/"mgy-hub-`) {
		t.Fatalf("expected Hub weak ETag, got %q", firstETag)
	}
	for i := 0; i < concurrency; i++ {
		if codes[i] != http.StatusOK {
			t.Fatalf("caller %d expected 200, got %d", i, codes[i])
		}
		if etags[i] != firstETag {
			t.Fatalf("caller %d ETag mismatch: %q vs %q", i, etags[i], firstETag)
		}
		if !strings.Contains(bodies[i], "local-c1") || !strings.Contains(bodies[i], "remote-c1") {
			t.Fatalf("caller %d missing aggregated cascades: %s", i, bodies[i])
		}
	}

	// 2. Conditional If-None-Match returns 304 Not Modified with 0 extra upstream fan-outs.
	req304 := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader("{}"))
	req304.Header.Set("If-None-Match", firstETag)
	rec304 := httptest.NewRecorder()
	wrapped.ServeHTTP(rec304, req304)
	if rec304.Code != http.StatusNotModified {
		t.Fatalf("expected 304 Not Modified, got %d", rec304.Code)
	}
	if rec304.Body.Len() != 0 {
		t.Fatalf("expected empty 304 body, got %d bytes", rec304.Body.Len())
	}
	if got := remoteCalls.Load(); got != 1 {
		t.Fatalf("expected 0 upstream calls on 304 hit, remoteCalls=%d", got)
	}

	// 3. Warm unconditional request hits rev-keyed cache without upstream fan-out.
	reqWarm := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader("{}"))
	recWarm := httptest.NewRecorder()
	wrapped.ServeHTTP(recWarm, reqWarm)
	if recWarm.Code != http.StatusOK || recWarm.Header().Get("ETag") != firstETag {
		t.Fatalf("expected cached 200 with ETag %q, got code=%d etag=%q", firstETag, recWarm.Code, recWarm.Header().Get("ETag"))
	}
	if got := remoteCalls.Load(); got != 1 {
		t.Fatalf("expected warm cache hit without remote fan-out, remoteCalls=%d", got)
	}

	// 4. BumpEvents() advances Hub rev, invalidating snapshot cache and triggering fresh fan-out.
	h.BumpEvents()
	reqFresh := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader("{}"))
	recFresh := httptest.NewRecorder()
	wrapped.ServeHTTP(recFresh, reqFresh)
	if recFresh.Code != http.StatusOK {
		t.Fatalf("expected 200 after BumpEvents, got %d", recFresh.Code)
	}
	if got := remoteCalls.Load(); got != 2 {
		t.Fatalf("expected fresh remote fan-out after BumpEvents, remoteCalls=%d", got)
	}
}

func TestHubEvents_RemoteSummariesDeltaPropagationAndLegacyFallback(t *testing.T) {
	testutil.TempHome(t)

	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	remotePushCh := make(chan hubEventsFrame, 4)
	remoteConnectedCh := make(chan string, 2)

	remoteSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/gateway/status":
			writeJSON(w, http.StatusOK, proxy.GatewayStatus{Status: "connected", GatewayName: "M1"})
			return
		case "/gateway/events":
			deltaParam := r.URL.Query().Get("delta")
			conn, err := upgrader.Upgrade(w, r, nil)
			if err != nil {
				return
			}
			defer conn.Close()
			select {
			case remoteConnectedCh <- deltaParam:
			default:
			}
			_ = conn.WriteJSON(hubEventsFrame{Type: "hello", Rev: 1})
			for frame := range remotePushCh {
				if err := conn.WriteJSON(frame); err != nil {
					return
				}
			}
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer remoteSrv.Close()
	defer close(remotePushCh)

	h, err := NewHub(Options{
		HubID:            "hub-p2-delta",
		HubName:          "HubMac",
		DataDir:          t.TempDir(),
		Secret:           "sec-p2-delta",
		DisableDiscovery: true,
		ProbeInterval:    10 * time.Minute,
		Inspector:        &stubInspector{healthy: true, port: 12345},
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	if _, err := h.Store().UpsertNode(NodeConfig{
		ID:      "m1",
		Name:    "M1",
		BaseURL: remoteSrv.URL,
		Token:   "tok-m1",
		Enabled: true,
	}); err != nil {
		t.Fatalf("UpsertNode: %v", err)
	}
	h.Start(context.Background())
	defer h.Stop()

	select {
	case deltaParam := <-remoteConnectedCh:
		if deltaParam != "1" {
			t.Fatalf("expected remote node watcher to subscribe with ?delta=1, got %q", deltaParam)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for Hub remote watcher to connect to /gateway/events")
	}

	hubSrv := httptest.NewServer(withTestHubAuth(h.WrapHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))))
	defer hubSrv.Close()
	hubWSBase := "ws" + strings.TrimPrefix(hubSrv.URL, "http")

	deltaClient, _, err := websocket.DefaultDialer.Dial(hubWSBase+"/gateway/events?delta=1", nil)
	if err != nil {
		t.Fatalf("dial delta client: %v", err)
	}
	defer deltaClient.Close()

	legacyClient, _, err := websocket.DefaultDialer.Dial(hubWSBase+"/gateway/events", nil)
	if err != nil {
		t.Fatalf("dial legacy client: %v", err)
	}
	defer legacyClient.Close()

	readHubFrame := func(conn *websocket.Conn, label string) hubEventsFrame {
		t.Helper()
		_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
		var f hubEventsFrame
		if err := conn.ReadJSON(&f); err != nil {
			t.Fatalf("read %s frame: %v", label, err)
		}
		return f
	}

	helloDelta := readHubFrame(deltaClient, "delta hello")
	if helloDelta.Type != "hello" {
		t.Fatalf("expected delta hello, got %+v", helloDelta)
	}
	helloLegacy := readHubFrame(legacyClient, "legacy hello")
	if helloLegacy.Type != "hello" {
		t.Fatalf("expected legacy hello, got %+v", helloLegacy)
	}

	// Push summaries_delta from remote node M1.
	archCount := 7
	remotePushCh <- hubEventsFrame{
		Type: "summaries_delta",
		Rev:  2,
		SummariesDelta: &proxy.SummariesDeltaPayload{
			BaseRev: 1,
			Upserted: map[string]json.RawMessage{
				"rc-delta-1": json.RawMessage(`{"summary":"Remote Delta Task","workspaceName":"projA","status":"IDLE"}`),
			},
			ArchivedCount: &archCount,
		},
	}

	// Delta client receives rewritten summaries_delta with [M1] prefix, Hub baseRev, and nil multi-node ArchivedCount.
	gotDelta := readHubFrame(deltaClient, "delta propagation")
	if gotDelta.Type != "summaries_delta" || gotDelta.SummariesDelta == nil {
		t.Fatalf("expected summaries_delta on delta client, got %+v", gotDelta)
	}
	if gotDelta.SummariesDelta.BaseRev != helloDelta.Rev {
		t.Fatalf("expected Hub-aligned BaseRev=%d, got %d", helloDelta.Rev, gotDelta.SummariesDelta.BaseRev)
	}
	if gotDelta.SummariesDelta.ArchivedCount != nil {
		t.Fatalf("expected multi-node delta ArchivedCount to be cleared, got %v", *gotDelta.SummariesDelta.ArchivedCount)
	}
	var upserted map[string]any
	if err := json.Unmarshal(gotDelta.SummariesDelta.Upserted["rc-delta-1"], &upserted); err != nil {
		t.Fatalf("unmarshal upserted summary: %v", err)
	}
	if wsName, _ := upserted["workspaceName"].(string); wsName != "[M1] projA" {
		t.Fatalf("expected prefixed workspaceName '[M1] projA', got %q", wsName)
	}
	if owner, ok := h.lookupCascadeNode("rc-delta-1"); !ok || owner != "m1" {
		t.Fatalf("expected rc-delta-1 to be indexed to m1 from summaries_delta, got owner=%q ok=%v", owner, ok)
	}

	// Legacy client receives coarse "changed" instead of summaries_delta.
	gotLegacy := readHubFrame(legacyClient, "legacy fallback")
	if gotLegacy.Type != "changed" {
		t.Fatalf("expected legacy client to receive 'changed', got %+v", gotLegacy)
	}

	// Remote legacy "changed" frame degrades cleanly to "changed" even for delta subscribers.
	remotePushCh <- hubEventsFrame{Type: "changed", Rev: 3}
	gotDegraded := readHubFrame(deltaClient, "remote changed fallback")
	if gotDegraded.Type != "changed" {
		t.Fatalf("expected remote 'changed' to propagate as 'changed', got %+v", gotDegraded)
	}
}

func TestHubProbeCascadeOwner_SingleflightAndNegativeCache(t *testing.T) {
	testutil.TempHome(t)

	var remoteListCalls atomic.Int32
	var remoteProbeCalls atomic.Int32

	remoteSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case isRPCMethod(r.URL.Path, "GetAllCascadeTrajectories"):
			remoteListCalls.Add(1)
			time.Sleep(25 * time.Millisecond)
			writeJSON(w, http.StatusOK, map[string]any{"trajectorySummaries": map[string]any{}})
		case isRPCMethod(r.URL.Path, "GetCascadeTrajectory"):
			remoteProbeCalls.Add(1)
			time.Sleep(35 * time.Millisecond)
			writeJSONError(w, http.StatusNotFound, "cascade not found")
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer remoteSrv.Close()

	h, err := NewHub(Options{
		HubID:            "hub-p2-probe",
		HubName:          "HubMac",
		DataDir:          t.TempDir(),
		Secret:           "sec-p2-probe",
		DisableDiscovery: true,
		Inspector:        &stubInspector{healthy: true, port: 12345},
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()

	if _, err := h.Store().UpsertNode(NodeConfig{
		ID:      "m1",
		Name:    "M1",
		BaseURL: remoteSrv.URL,
		Token:   "tok-m1",
		Enabled: true,
	}); err != nil {
		t.Fatalf("UpsertNode: %v", err)
	}

	localHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case isRPCMethod(r.URL.Path, "GetAllCascadeTrajectories"):
			writeJSON(w, http.StatusOK, map[string]any{"trajectorySummaries": map[string]any{}})
		case isRPCMethod(r.URL.Path, "GetCascadeTrajectory"):
			writeJSONError(w, http.StatusNotFound, "cascade not found")
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})
	wrapped := withTestHubAuth(h.WrapHandler(localHandler))

	// 1. Five concurrent probes for the same unknown cascade coalesce into 1 list refresh + 1 probe.
	var wg sync.WaitGroup
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetCascadeTrajectory", strings.NewReader(`{"cascadeId":"missing-cid-999"}`))
			rec := httptest.NewRecorder()
			wrapped.ServeHTTP(rec, req)
			if rec.Code != http.StatusNotFound {
				t.Errorf("expected 404 for unknown cascade, got %d", rec.Code)
			}
		}()
	}
	wg.Wait()

	if got := remoteProbeCalls.Load(); got != 1 {
		t.Fatalf("expected singleflight to coalesce 5 concurrent probes into 1 remote probe, got %d", got)
	}
	if got := remoteListCalls.Load(); got != 1 {
		t.Fatalf("expected singleflight to coalesce 5 concurrent index refreshes into 1 remote list call, got %d", got)
	}

	// 2. Immediate follow-up hits 5s negative cache (0 extra list refreshes, 0 extra probes).
	reqCached := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetCascadeTrajectory", strings.NewReader(`{"cascadeId":"missing-cid-999"}`))
	recCached := httptest.NewRecorder()
	wrapped.ServeHTTP(recCached, reqCached)
	if recCached.Code != http.StatusNotFound {
		t.Fatalf("expected 404 from negative cache, got %d", recCached.Code)
	}
	if got := remoteProbeCalls.Load(); got != 1 {
		t.Fatalf("expected 0 extra probes during negative TTL, got %d", got)
	}
	if got := remoteListCalls.Load(); got != 1 {
		t.Fatalf("expected 0 extra list refreshes during negative TTL, got %d", got)
	}

	// 3. BumpEvents invalidates negative cache, allowing a fresh probe.
	h.BumpEvents()
	reqAfterBump := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetCascadeTrajectory", strings.NewReader(`{"cascadeId":"missing-cid-999"}`))
	recAfterBump := httptest.NewRecorder()
	wrapped.ServeHTTP(recAfterBump, reqAfterBump)
	if recAfterBump.Code != http.StatusNotFound {
		t.Fatalf("expected 404 after rev bump, got %d", recAfterBump.Code)
	}
	if got := remoteProbeCalls.Load(); got != 2 {
		t.Fatalf("expected fresh probe after BumpEvents, got %d", got)
	}
}

func TestHubBoundedMapCaps(t *testing.T) {
	testutil.TempHome(t)

	h, err := NewHub(Options{
		HubID:            "hub-p2-caps",
		HubName:          "HubMac",
		DataDir:          t.TempDir(),
		Secret:           "sec-p2-caps",
		DisableDiscovery: true,
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()

	// 1. cascadeIndex cap + oldest eviction.
	totalCascades := maxHubCascadeIndexCap + 50
	for i := 0; i < totalCascades; i++ {
		h.indexCascade(fmt.Sprintf("cid-%05d", i), LocalNodeID)
	}
	h.indexMu.RLock()
	cidLen := len(h.cascadeIndex)
	_, oldestStillPresent := h.cascadeIndex["cid-00000"]
	_, newestPresent := h.cascadeIndex[fmt.Sprintf("cid-%05d", totalCascades-1)]
	h.indexMu.RUnlock()
	if cidLen > maxHubCascadeIndexCap {
		t.Fatalf("cascadeIndex exceeded cap: %d > %d", cidLen, maxHubCascadeIndexCap)
	}
	if oldestStillPresent || !newestPresent {
		t.Fatalf("expected oldest evicted and newest retained: oldest=%v newest=%v", oldestStillPresent, newestPresent)
	}

	// 2. workspaceIndex, projectIDIndex, taskIndex, attachments caps.
	for i := 0; i < maxHubWorkspaceIndexCap+30; i++ {
		h.indexWorkspace(fmt.Sprintf("file:///tmp/ws-%05d", i), LocalNodeID)
	}
	for i := 0; i < maxHubProjectIDIndexCap+30; i++ {
		h.indexProjectID(fmt.Sprintf("proj-%05d", i), LocalNodeID)
	}
	for i := 0; i < maxHubTaskIndexCap+30; i++ {
		h.indexTask(fmt.Sprintf("task-%05d", i), LocalNodeID)
	}
	h.indexMu.Lock()
	for i := 0; i < maxHubAttachmentsCap+30; i++ {
		id := fmt.Sprintf("att-%05d", i)
		h.recordAttachmentLocked(id, proxy.Attachment{ID: id}, "", proxy.Attachment{})
	}
	wsLen := len(h.workspaceIndex)
	projLen := len(h.projectIDIndex)
	taskLen := len(h.taskIndex)
	attLen := len(h.attachments)
	h.indexMu.Unlock()

	if wsLen > maxHubWorkspaceIndexCap {
		t.Fatalf("workspaceIndex exceeded cap: %d > %d", wsLen, maxHubWorkspaceIndexCap)
	}
	if projLen > maxHubProjectIDIndexCap {
		t.Fatalf("projectIDIndex exceeded cap: %d > %d", projLen, maxHubProjectIDIndexCap)
	}
	if taskLen > maxHubTaskIndexCap {
		t.Fatalf("taskIndex exceeded cap: %d > %d", taskLen, maxHubTaskIndexCap)
	}
	if attLen > maxHubAttachmentsCap {
		t.Fatalf("attachments exceeded cap: %d > %d", attLen, maxHubAttachmentsCap)
	}

	// 3. discovered cap via UDP discovery packets.
	for i := 0; i < maxHubDiscoveredCap+25; i++ {
		h.handleDiscoveryPacket(DiscoveryPacket{
			Type:   pktTypeNodeAnnounce,
			NodeID: fmt.Sprintf("disc-%04d", i),
			Name:   fmt.Sprintf("Node%d", i),
			Port:   58900,
		}, &net.UDPAddr{IP: net.IPv4(192, 168, 50, byte(10+(i%200))), Port: 58901})
	}
	h.discMu.RLock()
	discLen := len(h.discovered)
	h.discMu.RUnlock()
	if discLen > maxHubDiscoveredCap {
		t.Fatalf("discovered exceeded cap: %d > %d", discLen, maxHubDiscoveredCap)
	}
}

func TestHubSingleNodeFastPath_BootstrapAndStreamingWSBridge(t *testing.T) {
	testutil.TempHome(t)

	if hubWSUpgrader.WriteBufferPool == nil {
		t.Fatal("expected hubWSUpgrader.WriteBufferPool to be initialized")
	}

	// Part A: Single-node non-headless Hub passes status, bootstrap, trajectories, and cascade RPCs straight to local.
	hSingle, err := NewHub(Options{
		HubID:            "hub-p2-single",
		HubName:          "HubSingle",
		DataDir:          t.TempDir(),
		Secret:           "sec-p2-single",
		DisableDiscovery: true,
		Inspector:        &stubInspector{healthy: true, port: 12345},
	})
	if err != nil {
		t.Fatalf("NewHub single: %v", err)
	}
	defer hSingle.Stop()

	singleLocal := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Local-Direct", "1")
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "path": r.URL.Path})
	})
	singleWrapped := withTestHubAuth(hSingle.WrapHandler(singleLocal))

	for _, tc := range []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/gateway/status"},
		{http.MethodGet, "/gateway/bootstrap"},
		{http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories"},
		{http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetCascadeTrajectory"},
	} {
		req := httptest.NewRequest(tc.method, tc.path, strings.NewReader("{}"))
		rec := httptest.NewRecorder()
		singleWrapped.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || rec.Header().Get("X-Local-Direct") != "1" {
			t.Fatalf("single-node fast path failed for %s %s: code=%d direct=%q", tc.method, tc.path, rec.Code, rec.Header().Get("X-Local-Direct"))
		}
	}

	// Part B, C, D: Multi-node Hub bootstrap aggregation, query-scoped routing / draftScopeKey strip, and streaming WS bridge.
	wsUpgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	var receivedSendBody atomic.Value
	var receivedTrajBody atomic.Value

	remoteSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/gateway/status":
			writeJSON(w, http.StatusOK, proxy.GatewayStatus{
				Status: "connected",
				Summary: &proxy.GatewaySummary{
					RunningCount: 2,
					TotalActive:  4,
				},
			})
		case "/gateway/models":
			writeJSON(w, http.StatusOK, map[string]any{"models": []string{"remote-model"}})
		case "/api/exa.language_server_pb.LanguageServerService/GetCascadeTrajectory":
			b, _ := io.ReadAll(r.Body)
			receivedTrajBody.Store(string(b))
			writeJSON(w, http.StatusOK, map[string]any{"cascadeId": "rc-1", "from": "remote"})
		case "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage":
			b, _ := io.ReadAll(r.Body)
			receivedSendBody.Store(string(b))
			writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		case "/connect-websocket":
			conn, err := wsUpgrader.Upgrade(w, r, nil)
			if err != nil {
				return
			}
			defer conn.Close()
			for {
				mt, msg, err := conn.ReadMessage()
				if err != nil {
					return
				}
				if err := conn.WriteMessage(mt, msg); err != nil {
					return
				}
			}
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer remoteSrv.Close()

	hMulti, err := NewHub(Options{
		HubID:            "hub-p2-multi",
		HubName:          "HubMulti",
		DataDir:          t.TempDir(),
		Secret:           "sec-p2-multi",
		DisableDiscovery: true,
		Inspector:        &stubInspector{healthy: true, port: 12345},
	})
	if err != nil {
		t.Fatalf("NewHub multi: %v", err)
	}
	defer hMulti.Stop()

	if _, err := hMulti.Store().UpsertNode(NodeConfig{
		ID:      "m1",
		Name:    "M1",
		BaseURL: remoteSrv.URL,
		Token:   "tok-m1",
		Enabled: true,
	}); err != nil {
		t.Fatalf("UpsertNode: %v", err)
	}
	hMulti.indexCascade("rc-1", "m1")

	multiLocal := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/gateway/status":
			writeJSON(w, http.StatusOK, proxy.GatewayStatus{
				Status: "connected",
				Summary: &proxy.GatewaySummary{
					RunningCount: 1,
					TotalActive:  3,
				},
			})
		case "/gateway/models":
			writeJSON(w, http.StatusOK, map[string]any{"models": []string{"local-model"}})
		case "/gateway/file-limits":
			writeJSON(w, http.StatusOK, map[string]any{"maxUploadMB": 50})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})
	multiWrapped := withTestHubAuth(hMulti.WrapHandler(multiLocal))

	// Part B: Multi-node GET /gateway/bootstrap merges Hub aggregated status + models + fileLimits.
	bootReq := httptest.NewRequest(http.MethodGet, "/gateway/bootstrap", nil)
	bootRec := httptest.NewRecorder()
	multiWrapped.ServeHTTP(bootRec, bootReq)
	if bootRec.Code != http.StatusOK {
		t.Fatalf("multi-node /gateway/bootstrap expected 200, got %d: %s", bootRec.Code, bootRec.Body.String())
	}
	var bootEnv struct {
		OK         bool                 `json:"ok"`
		Status     *proxy.GatewayStatus `json:"status"`
		Models     map[string]any       `json:"models"`
		FileLimits map[string]any       `json:"fileLimits"`
	}
	if err := json.Unmarshal(bootRec.Body.Bytes(), &bootEnv); err != nil {
		t.Fatalf("decode bootstrap: %v", err)
	}
	if !bootEnv.OK || bootEnv.Status == nil || bootEnv.Status.Summary == nil {
		t.Fatalf("unexpected bootstrap payload: %+v", bootEnv)
	}
	if bootEnv.Status.Summary.RunningCount != 3 || bootEnv.Status.Summary.TotalActive != 7 {
		t.Fatalf("expected aggregated status summary running=3 active=7, got %+v", bootEnv.Status.Summary)
	}
	if bootEnv.Models == nil || bootEnv.FileLimits == nil {
		t.Fatalf("expected models and fileLimits in bootstrap response, got %+v", bootEnv)
	}

	// Part C1: Query-scoped POST bypasses Hub body buffering and streams straight to owning remote node.
	trajPayload := `{"cascadeId":"rc-1","largeField":"` + strings.Repeat("x", 4096) + `"}`
	trajReq := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetCascadeTrajectory?cascadeId=rc-1", strings.NewReader(trajPayload))
	trajRec := httptest.NewRecorder()
	multiWrapped.ServeHTTP(trajRec, trajReq)
	if trajRec.Code != http.StatusOK {
		t.Fatalf("query-scoped cascade POST failed: %d %s", trajRec.Code, trajRec.Body.String())
	}
	if got, _ := receivedTrajBody.Load().(string); got != trajPayload {
		t.Fatalf("expected exact streamed body on query-scoped cascade POST, got len=%d want len=%d", len(got), len(trajPayload))
	}

	// Part C2: Query-scoped SendUserCascadeMessage to remote STILL strips draftScopeKey.
	sendReq := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage?cascadeId=rc-1",
		strings.NewReader(`{"cascadeId":"rc-1","draftScopeKey":"scope-123","items":[]}`))
	sendRec := httptest.NewRecorder()
	multiWrapped.ServeHTTP(sendRec, sendReq)
	if sendRec.Code != http.StatusOK {
		t.Fatalf("remote SendUserCascadeMessage failed: %d %s", sendRec.Code, sendRec.Body.String())
	}
	gotSend, _ := receivedSendBody.Load().(string)
	if strings.Contains(gotSend, "draftScopeKey") {
		t.Fatalf("expected draftScopeKey to be stripped before forwarding to remote node, got %s", gotSend)
	}

	// Part D: Streaming WS bridge handles >128 KiB binary and text frames cleanly under -race.
	hubSrv := httptest.NewServer(multiWrapped)
	defer hubSrv.Close()
	hubWSURL := "ws" + strings.TrimPrefix(hubSrv.URL, "http") + "/connect-websocket?cascadeId=rc-1"
	wsConn, _, err := websocket.DefaultDialer.Dial(hubWSURL, nil)
	if err != nil {
		t.Fatalf("dial hub bridged ws: %v", err)
	}
	defer wsConn.Close()

	largeBin := bytes.Repeat([]byte{0xde, 0xad, 0xbe, 0xef}, 40*1024) // 160 KiB
	if err := wsConn.WriteMessage(websocket.BinaryMessage, largeBin); err != nil {
		t.Fatalf("write large binary frame: %v", err)
	}
	mt, gotBin, err := wsConn.ReadMessage()
	if err != nil || mt != websocket.BinaryMessage || !bytes.Equal(gotBin, largeBin) {
		t.Fatalf("large binary echo mismatch: err=%v mt=%d len=%d", err, mt, len(gotBin))
	}

	largeText := bytes.Repeat([]byte("hello-ws-bridge!"), 10*1024) // 160 KiB
	if err := wsConn.WriteMessage(websocket.TextMessage, largeText); err != nil {
		t.Fatalf("write large text frame: %v", err)
	}
	mt, gotText, err := wsConn.ReadMessage()
	if err != nil || mt != websocket.TextMessage || !bytes.Equal(gotText, largeText) {
		t.Fatalf("large text echo mismatch: err=%v mt=%d len=%d", err, mt, len(gotText))
	}
}

func TestHubAggregatedTrajectories_IOSDateGEUnreadShield(t *testing.T) {
	testutil.TempHome(t)

	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isRPCMethod(r.URL.Path, "GetAllCascadeTrajectories") {
			writeJSON(w, http.StatusOK, map[string]any{
				"trajectorySummaries": map[string]any{
					"remote-u1": map[string]any{"summary": "Remote Unread", "isUnread": true, "activeTier": 3},
				},
			})
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer remote.Close()

	h, err := NewHub(Options{
		HubID:            "hub-ios-shield",
		HubName:          "HubMac",
		DataDir:          t.TempDir(),
		Secret:           "sec-ios-shield",
		DisableDiscovery: true,
		Inspector:        &stubInspector{healthy: true, port: 12345},
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()

	if _, err := h.Store().UpsertNode(NodeConfig{
		ID:      "m1",
		Name:    "Node-M1",
		BaseURL: remote.URL,
		Token:   "tok-m1",
		Enabled: true,
	}); err != nil {
		t.Fatalf("UpsertNode: %v", err)
	}
	local := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isRPCMethod(r.URL.Path, "GetAllCascadeTrajectories") {
			writeJSON(w, http.StatusOK, map[string]any{
				"trajectorySummaries": map[string]any{
					"local-u1": map[string]any{"summary": "Local Unread", "isUnread": true, "activeTier": 3},
				},
			})
			return
		}
		w.WriteHeader(http.StatusNotFound)
	})
	wrapped := withTestHubAuth(h.WrapHandler(local))

	// 1. Standard client retains isUnread on both local and remote entries.
	reqStd := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader("{}"))
	reqStd.Header.Set("User-Agent", "okhttp/4.12.0")
	recStd := httptest.NewRecorder()
	wrapped.ServeHTTP(recStd, reqStd)
	if recStd.Code != http.StatusOK || !strings.Contains(recStd.Body.String(), `"isUnread":true`) {
		t.Fatalf("standard client expected isUnread=true, got %d %s", recStd.Code, recStd.Body.String())
	}

	// 2. Vulnerable iOS Build 90 gets separate cache entry with isUnread stripped on both local & remote.
	reqIOS := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader("{}"))
	reqIOS.Header.Set("User-Agent", "Multigravity/90 CFNetwork/3826.400.120 Darwin/27.2.0")
	recIOS := httptest.NewRecorder()
	wrapped.ServeHTTP(recIOS, reqIOS)
	if recIOS.Code != http.StatusOK {
		t.Fatalf("iOS Build 90 status = %d, want 200", recIOS.Code)
	}
	if strings.Contains(recIOS.Body.String(), `"isUnread"`) {
		t.Fatalf("Hub must omit isUnread for iOS Build 90, got %s", recIOS.Body.String())
	}
	if recIOS.Header().Get("ETag") == recStd.Header().Get("ETag") {
		t.Fatalf("Hub ETag for iOS Build 90 must differ from standard ETag: %q", recIOS.Header().Get("ETag"))
	}
}

func TestHubCrossSessionFileRoutingPriorityAndFallback(t *testing.T) {
	testutil.TempHome(t)

	var nodeBReceivedQueries []string
	var nodeBHits atomic.Int32
	nodeB := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/files/raw" {
			nodeBHits.Add(1)
			nodeBReceivedQueries = append(nodeBReceivedQueries, r.URL.RawQuery)
			uri := r.URL.Query().Get("uri")
			switch {
			case strings.Contains(uri, "cid-node-b") && strings.Contains(uri, "shot.png"):
				w.Header().Set("Content-Type", "image/png")
				if r.Method != http.MethodHead {
					_, _ = w.Write([]byte("PNG-FROM-NODE-B-BRAIN"))
				}
				return
			case strings.Contains(uri, "/NodeBRepo/assets/pic.png"):
				w.Header().Set("Content-Type", "image/png")
				if r.Method != http.MethodHead {
					_, _ = w.Write([]byte("PNG-FROM-NODE-B-WS"))
				}
				return
			case strings.Contains(uri, "/Users/b/Desktop/unindexed.png"):
				w.Header().Set("Content-Type", "image/png")
				if r.Method != http.MethodHead {
					_, _ = w.Write([]byte("PNG-FROM-NODE-B-FALLBACK"))
				}
				return
			}
			w.Header().Set(proxy.HeaderMgyError, proxy.ErrCodeFileNotFound)
			http.Error(w, "file not found", http.StatusNotFound)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer nodeB.Close()

	h, err := NewHub(Options{
		HubID:            "hub-cross-session-files",
		HubName:          "HubLocal",
		DataDir:          t.TempDir(),
		Secret:           "sec-cross-session",
		DisableDiscovery: true,
		Inspector:        &stubInspector{healthy: true, port: 12345},
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()

	if _, err := h.Store().UpsertNode(NodeConfig{
		ID:      "node-b",
		Name:    "Node-B",
		BaseURL: nodeB.URL,
		Token:   "tok-b",
		Enabled: true,
	}); err != nil {
		t.Fatalf("UpsertNode node-b: %v", err)
	}
	if _, err := h.Store().UpsertNode(NodeConfig{
		ID:      "node-disabled",
		Name:    "Node-Disabled",
		BaseURL: nodeB.URL,
		Token:   "tok-dis",
		Enabled: false,
	}); err != nil {
		t.Fatalf("UpsertNode node-disabled: %v", err)
	}

	h.indexCascade("cid-local-a", LocalNodeID)
	h.indexCascade("cid-node-b", "node-b")
	h.indexWorkspace("file:///D:/NodeBRepo", "node-b")

	local := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/files/raw" {
			uri := r.URL.Query().Get("uri")
			if strings.Contains(uri, ".ssh/id_rsa") {
				w.Header().Set(proxy.HeaderMgyError, proxy.ErrCodeFileAccessRestricted)
				http.Error(w, "access to file is restricted", http.StatusForbidden)
				return
			}
			w.Header().Set(proxy.HeaderMgyError, proxy.ErrCodeFileNotFound)
			http.Error(w, "file not found", http.StatusNotFound)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	})
	wrapped := withTestHubAuth(h.WrapHandler(local))

	// 1. Cross-session brain image on Node B while caller passes current session cascade_id=cid-local-a.
	uriBrain := "file:///Users/b/.gemini/antigravity/brain/cid-node-b/shot.png"
	req1 := httptest.NewRequest(http.MethodGet, "/api/v1/files/raw?uri="+url.QueryEscape(uriBrain)+"&cascade_id=cid-local-a", nil)
	rec1 := httptest.NewRecorder()
	wrapped.ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusOK || rec1.Body.String() != "PNG-FROM-NODE-B-BRAIN" {
		t.Fatalf("cross-node brain image got status=%d body=%q", rec1.Code, rec1.Body.String())
	}
	if len(nodeBReceivedQueries) == 0 || !strings.Contains(nodeBReceivedQueries[len(nodeBReceivedQueries)-1], "cascade_id=cid-node-b") {
		t.Fatalf("expected Hub to rewrite cascade_id to cid-node-b, got queries=%v", nodeBReceivedQueries)
	}

	// 2. Windows backslash brain path on Node B with caller's cascade_id=cid-local-a.
	uriWinBrain := `C:\Users\b\.gemini\antigravity\brain\cid-node-b\shot.png`
	req2 := httptest.NewRequest(http.MethodGet, "/api/v1/files/raw?uri="+url.QueryEscape(uriWinBrain)+"&cascade_id=cid-local-a", nil)
	rec2 := httptest.NewRecorder()
	wrapped.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK || rec2.Body.String() != "PNG-FROM-NODE-B-BRAIN" {
		t.Fatalf("cross-node Windows backslash brain image got status=%d body=%q", rec2.Code, rec2.Body.String())
	}

	// 3. File inside Node B's unique workspace while caller passes cascade_id=cid-local-a.
	uriWS := "file:///D:/NodeBRepo/assets/pic.png"
	req3 := httptest.NewRequest(http.MethodGet, "/api/v1/files/raw?uri="+url.QueryEscape(uriWS)+"&cascade_id=cid-local-a", nil)
	rec3 := httptest.NewRecorder()
	wrapped.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusOK || rec3.Body.String() != "PNG-FROM-NODE-B-WS" {
		t.Fatalf("cross-node workspace image got status=%d body=%q", rec3.Code, rec3.Body.String())
	}
	if strings.Contains(nodeBReceivedQueries[len(nodeBReceivedQueries)-1], "cid-local-a") {
		t.Fatalf("expected mismatched cascade_id=cid-local-a to be stripped for Node B workspace, got %q", nodeBReceivedQueries[len(nodeBReceivedQueries)-1])
	}

	// 4. Unindexed host path on Node B while caller passes cascade_id=cid-local-a: local 404 falls back to probing Node B.
	uriOther := "file:///Users/b/Desktop/unindexed.png"
	req4 := httptest.NewRequest(http.MethodGet, "/api/v1/files/raw?uri="+url.QueryEscape(uriOther)+"&cascade_id=cid-local-a", nil)
	rec4 := httptest.NewRecorder()
	wrapped.ServeHTTP(rec4, req4)
	if rec4.Code != http.StatusOK || rec4.Body.String() != "PNG-FROM-NODE-B-FALLBACK" {
		t.Fatalf("weak cascade_id 404 fallback got status=%d body=%q", rec4.Code, rec4.Body.String())
	}

	// 5. Security: 403 file_access_restricted from local MUST NOT fall back to probing remote nodes.
	hitsBefore403 := nodeBHits.Load()
	req403 := httptest.NewRequest(http.MethodGet, "/api/v1/files/raw?uri="+url.QueryEscape("file:///Users/a/.ssh/id_rsa")+"&cascade_id=cid-local-a", nil)
	rec403 := httptest.NewRecorder()
	wrapped.ServeHTTP(rec403, req403)
	if rec403.Code != http.StatusForbidden {
		t.Fatalf("403 from local expected 403, got %d", rec403.Code)
	}
	if nodeBHits.Load() != hitsBefore403 {
		t.Fatalf("403 from local must never probe remote nodes (delta=%d)", nodeBHits.Load()-hitsBefore403)
	}

	// 6. Security: explicit ?node=node-disabled still fails closed with 503.
	reqDis := httptest.NewRequest(http.MethodGet, "/api/v1/files/raw?node=node-disabled&uri="+url.QueryEscape(uriOther), nil)
	recDis := httptest.NewRecorder()
	wrapped.ServeHTTP(recDis, reqDis)
	if recDis.Code != http.StatusServiceUnavailable {
		t.Fatalf("explicit disabled node expected 503, got %d", recDis.Code)
	}
}
