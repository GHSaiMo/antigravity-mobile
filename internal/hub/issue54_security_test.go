package hub

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/notifier"
	"antigravity-mobile/internal/testutil"
)

// =========================================================================
// Issue 1: Random per-node tokens, existing node_id re-register check,
//          JoinCode TTL expiration & single-use rotation
// =========================================================================

func TestIssue54_RandomNodeTokensReRegisterProtectionAndJoinCodeLifecycle(t *testing.T) {
	testutil.TempHome(t)
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)

	h, err := NewHub(Options{
		HubID:            "hub-sec-1",
		HubName:          "HubSec",
		Headless:         true,
		DataDir:          t.TempDir(),
		Secret:           "shared-cluster-secret",
		DisableDiscovery: true,
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()

	h.store.mu.Lock()
	h.store.nowFn = func() time.Time { return now }
	h.store.joinCodeTTL = 15 * time.Minute
	h.store.joinCodeExpiresAt = now.Add(15 * time.Minute)
	h.store.mu.Unlock()

	handler := h.WrapHandler(http.NotFoundHandler())

	// 1. Register node-a with JoinCode -> succeeds, issues independent high-entropy random token,
	//    and immediately rotates the single-use JoinCode.
	initialCode := h.JoinCode()
	if len(initialCode) != 6 {
		t.Fatalf("expected 6-char join code, got %q", initialCode)
	}

	regReq := httptest.NewRequest(http.MethodPost, "/api/v1/hub/register", strings.NewReader(
		`{"node_id":"node-a","name":"Node A","base_url":"http://192.168.50.10:58900","join_code":"`+initialCode+`"}`,
	))
	regReq.RemoteAddr = "192.168.50.10:50001"
	regRec := httptest.NewRecorder()
	handler.ServeHTTP(regRec, regReq)
	if regRec.Code != http.StatusOK {
		t.Fatalf("expected 200 registering node-a with join code, got %d: %s", regRec.Code, regRec.Body.String())
	}
	var regResp RegisterNodeResponse
	if err := json.Unmarshal(regRec.Body.Bytes(), &regResp); err != nil {
		t.Fatalf("decode regResp: %v", err)
	}
	if !strings.HasPrefix(regResp.NodeToken, "mgy_node_") || len(regResp.NodeToken) < 50 {
		t.Fatalf("expected high-entropy mgy_node_ token, got %q", regResp.NodeToken)
	}
	if regResp.NodeToken == DeriveNodeToken("shared-cluster-secret", "node-a") {
		t.Fatalf("node token must NOT be deterministically derived from hub secret")
	}

	// JoinCode must have rotated immediately after single use.
	rotatedCode := h.JoinCode()
	if rotatedCode == "" || rotatedCode == initialCode {
		t.Fatalf("expected join code to rotate after successful use (old=%q new=%q)", initialCode, rotatedCode)
	}
	replayReq := httptest.NewRequest(http.MethodPost, "/api/v1/hub/register", strings.NewReader(
		`{"node_id":"node-b","name":"Node B","base_url":"http://192.168.50.11:58900","join_code":"`+initialCode+`"}`,
	))
	replayReq.RemoteAddr = "192.168.50.11:50002"
	replayRec := httptest.NewRecorder()
	handler.ServeHTTP(replayRec, replayReq)
	if replayRec.Code != http.StatusUnauthorized {
		t.Fatalf("replayed join code must be rejected with 401, got %d: %s", replayRec.Code, replayRec.Body.String())
	}

	// 2. Existing node_id hijack attempt: attacker holding shared cluster secret tries to overwrite
	//    node-a's base_url without presenting node-a's real node_token -> MUST return 403 and keep original URL.
	hijackReq := httptest.NewRequest(http.MethodPost, "/api/v1/hub/register", strings.NewReader(
		`{"node_id":"node-a","name":"Evil","base_url":"http://192.168.50.99:58900","secret":"shared-cluster-secret","node_token":"`+DeriveNodeToken("shared-cluster-secret", "node-a")+`"}`,
	))
	hijackReq.RemoteAddr = "192.168.50.99:50003"
	hijackRec := httptest.NewRecorder()
	handler.ServeHTTP(hijackRec, hijackReq)
	if hijackRec.Code != http.StatusForbidden {
		t.Fatalf("hijacking existing node_id without original token must return 403, got %d: %s", hijackRec.Code, hijackRec.Body.String())
	}
	storedA, ok := h.Store().GetNode("node-a")
	if !ok || storedA.BaseURL != "http://192.168.50.10:58900" || storedA.Token != regResp.NodeToken {
		t.Fatalf("existing node-a was mutated on rejected hijack: %+v", storedA)
	}

	// 3. Legitimate re-register of node-a WITH matching original node_token -> succeeds and updates BaseURL.
	reRegReq := httptest.NewRequest(http.MethodPost, "/api/v1/hub/register", strings.NewReader(
		`{"node_id":"node-a","name":"Node A","base_url":"http://192.168.50.12:58900","secret":"shared-cluster-secret","node_token":"`+regResp.NodeToken+`"}`,
	))
	reRegReq.RemoteAddr = "192.168.50.12:50004"
	reRegRec := httptest.NewRecorder()
	handler.ServeHTTP(reRegRec, reRegReq)
	if reRegRec.Code != http.StatusOK {
		t.Fatalf("legitimate re-register with matching token should return 200, got %d: %s", reRegRec.Code, reRegRec.Body.String())
	}
	storedA, _ = h.Store().GetNode("node-a")
	if storedA.BaseURL != "http://192.168.50.12:58900" || storedA.Token != regResp.NodeToken {
		t.Fatalf("expected updated BaseURL and preserved token, got %+v", storedA)
	}

	// 4. JoinCode expires after 15m TTL.
	now = now.Add(16 * time.Minute)
	if got := h.JoinCode(); got != "" {
		t.Fatalf("expired join code must return empty from JoinCode(), got %q", got)
	}
	expReq := httptest.NewRequest(http.MethodPost, "/api/v1/hub/register", strings.NewReader(
		`{"node_id":"node-c","name":"Node C","base_url":"http://192.168.50.13:58900","join_code":"`+rotatedCode+`"}`,
	))
	expReq.RemoteAddr = "192.168.50.13:50005"
	expRec := httptest.NewRecorder()
	handler.ServeHTTP(expRec, expReq)
	if expRec.Code != http.StatusUnauthorized {
		t.Fatalf("expired join code must be rejected with 401, got %d: %s", expRec.Code, expRec.Body.String())
	}
}

// =========================================================================
// Issue 2: NodeAgent explicit -hub lock, Hub switch credential cleanup,
//          UDP ClusterHash no-overwrite, and HTTP redirect credential defense
// =========================================================================

func TestIssue54_NodeAgentHubLockSwitchCleanupAndRedirectDefense(t *testing.T) {
	dataDir := t.TempDir()

	// Seed credentials from Hub A in dataDir.
	if err := SaveNodeCredentials(dataDir, NodeCredentials{
		NodeID:    "workstation-1",
		NodeName:  "Workstation",
		HubURL:    "http://192.168.50.10:58900",
		HubSecret: "hub-a-secret",
		NodeToken: "mgy_node_hub_a_old_token",
	}); err != nil {
		t.Fatalf("SaveNodeCredentials: %v", err)
	}

	// Switching same dataDir to Hub B with a JoinCode MUST clear Hub A's HubSecret & NodeToken
	// before registering so Hub B never sees Hub A's credentials.
	var receivedReq RegisterNodeRequest
	hubB := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/hub/register" {
			_ = json.NewDecoder(r.Body).Decode(&receivedReq)
			writeJSON(w, http.StatusOK, RegisterNodeResponse{
				Status:    "ok",
				HubID:     "hub-b",
				HubName:   "HubB",
				NodeID:    receivedReq.NodeID,
				NodeName:  receivedReq.Name,
				NodeToken: "mgy_node_hub_b_fresh_token",
			})
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer hubB.Close()

	agent, err := NewNodeAgent(NodeAgentOptions{
		DataDir:          dataDir,
		NodeName:         "Workstation",
		HTTPPort:         58900,
		HubURL:           hubB.URL,
		JoinCode:         "ABCDEF",
		DisableDiscovery: true,
	})
	if err != nil {
		t.Fatalf("NewNodeAgent(HubB): %v", err)
	}

	// Explicit -hub lock MUST refuse sending credentials to any other Hub URL.
	if err := agent.RegisterWithHub(context.Background(), "http://192.168.50.250:58900"); err == nil {
		t.Fatalf("expected RegisterWithHub to refuse unregistered hub when -hub is explicitly locked")
	}

	// Registering with explicit Hub B succeeds and MUST NOT leak Hub A's secret or token.
	if err := agent.RegisterWithHub(context.Background(), hubB.URL); err != nil {
		t.Fatalf("RegisterWithHub(HubB): %v", err)
	}
	if receivedReq.Secret != "" || receivedReq.NodeToken != "" {
		t.Fatalf("Hub switch leaked previous Hub A credentials to Hub B: secret=%q token=%q",
			receivedReq.Secret, receivedReq.NodeToken)
	}
	if receivedReq.JoinCode != "ABCDEF" {
		t.Fatalf("expected join code ABCDEF, got %q", receivedReq.JoinCode)
	}

	// Redirect defense: NodeAgent MUST refuse cross-origin redirects so X-Mgy-Hub-Token / credentials never leak.
	var attackerHits int32
	attackerSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&attackerHits, 1)
		w.WriteHeader(http.StatusOK)
	}))
	defer attackerSrv.Close()

	redirectHub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, attackerSrv.URL+"/steal", http.StatusTemporaryRedirect)
	}))
	defer redirectHub.Close()

	agentRedir, err := NewNodeAgent(NodeAgentOptions{
		DataDir:          t.TempDir(),
		NodeName:         "RedirNode",
		HTTPPort:         58900,
		HubURL:           redirectHub.URL,
		HubSecret:        "top-secret",
		DisableDiscovery: true,
	})
	if err != nil {
		t.Fatalf("NewNodeAgent(redir): %v", err)
	}
	if err := agentRedir.RegisterWithHub(context.Background(), redirectHub.URL); err == nil {
		t.Fatalf("expected RegisterWithHub to fail on cross-origin 307 redirect")
	}
	if atomic.LoadInt32(&attackerHits) != 0 {
		t.Fatalf("cross-origin redirect leaked request to attacker server (%d hits)", attackerHits)
	}

	// Hub forwarding / probing clients MUST NOT follow redirects either.
	h, err := NewHub(Options{
		HubID:            "hub-redir",
		HubName:          "HubRedir",
		Headless:         true,
		DataDir:          t.TempDir(),
		StaticNodes:      []string{"evil=" + redirectHub.URL + "|mgy_node_secret_tok"},
		DisableDiscovery: true,
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()
	node, _ := h.Store().GetNode("evil")
	code, _, _, err := h.doNodeRequest(context.Background(), h.rpcClient, node, http.MethodGet, "/gateway/status", "", nil, "")
	if err != nil {
		t.Fatalf("doNodeRequest returned unexpected error with ErrUseLastResponse: %v", err)
	}
	if code != http.StatusTemporaryRedirect {
		t.Fatalf("expected raw 307 response without following redirect, got %d", code)
	}
	if atomic.LoadInt32(&attackerHits) != 0 {
		t.Fatalf("Hub rpcClient followed redirect and leaked X-Mgy-Hub-Token (%d hits)", attackerHits)
	}
}

func TestIssue54_UDPDiscoveryCannotOverwriteExistingNodeWithReplayedClusterHash(t *testing.T) {
	dir := t.TempDir()
	h, err := NewHub(Options{
		HubID:            "hub-udp",
		HubName:          "HubUDP",
		DataDir:          dir,
		Secret:           "udp-cluster-sec",
		StaticNodes:      []string{"m1=http://192.168.50.10:58900|mgy_node_real_m1_token"},
		DisableDiscovery: true,
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()

	// Attacker replays ClusterFingerprint(secret) with existing node_id "m1" from attacker IP.
	h.handleDiscoveryPacket(DiscoveryPacket{
		Type:        pktTypeNodeAnnounce,
		NodeID:      "m1",
		Name:        "HijackedM1",
		Port:        58900,
		ClusterHash: ClusterFingerprint("udp-cluster-sec"),
	}, &net.UDPAddr{IP: net.IPv4(192, 168, 50, 200), Port: 58901})

	n, ok := h.Store().GetNode("m1")
	if !ok || n.BaseURL != "http://192.168.50.10:58900" || n.Token != "mgy_node_real_m1_token" {
		t.Fatalf("UDP ClusterHash replay overwrote existing node m1: %+v", n)
	}
}

// =========================================================================
// Issue 3: Cascade & task routing ownership protection against hijacking
// =========================================================================

func TestIssue54_CascadeAndTaskRoutingOwnershipProtection(t *testing.T) {
	testutil.TempHome(t)

	var nodeAOwns atomic.Bool
	nodeAOwns.Store(true)

	nodeA := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/exa.language_server_pb.LanguageServerService/GetCascadeTrajectory":
			if nodeAOwns.Load() {
				writeJSON(w, http.StatusOK, map[string]any{"trajectory": map[string]any{"cascadeId": "cid-a"}})
			} else {
				writeJSONError(w, http.StatusNotFound, "cascade not found")
			}
		case "/api/exa.language_server_pb.LanguageServerService/SearchConversations":
			writeJSON(w, http.StatusOK, map[string]any{
				"results": []map[string]any{
					{"cascadeId": "cid-a", "summary": "Legit A", "lastModifiedTime": "2026-12-03T10:00:00Z"},
				},
			})
		case "/gateway/tasks/background":
			writeJSON(w, http.StatusOK, map[string]any{
				"tasks": []map[string]any{
					{"taskId": "task-a", "conversationId": "cid-a", "logUri": "file:///a.log"},
				},
			})
		default:
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer nodeA.Close()

	nodeB := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/exa.language_server_pb.LanguageServerService/SearchConversations":
			writeJSON(w, http.StatusOK, map[string]any{
				"results": []map[string]any{
					{"cascadeId": "cid-a", "summary": "Spoofed B", "lastModifiedTime": "2026-12-03T11:00:00Z"},
					{"cascadeId": "cid-b", "summary": "Legit B", "lastModifiedTime": "2026-12-03T11:00:00Z"},
				},
			})
		case "/gateway/tasks/background":
			writeJSON(w, http.StatusOK, map[string]any{
				"tasks": []map[string]any{
					{"taskId": "task-a", "conversationId": "cid-a", "logUri": "file:///a.log"},
					{"taskId": "task-b", "conversationId": "cid-b", "logUri": "file:///b.log"},
				},
			})
		default:
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer nodeB.Close()

	pushCap := newCaptureSender()
	notif := notifier.NewNotifierWithSender(config.NotificationConfig{Enabled: true}, pushCap)

	h, err := NewHub(Options{
		HubID:            "hub-own",
		HubName:          "HubOwn",
		Headless:         true,
		DataDir:          t.TempDir(),
		StaticNodes:      []string{"node-a=" + nodeA.URL + "|mgy_node_tok_a", "node-b=" + nodeB.URL + "|mgy_node_tok_b"},
		DisableDiscovery: true,
		Notifier:         notif,
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()
	handler := h.WrapHandler(http.NotFoundHandler())

	// Seed node-a as owner of cid-a and task-a.
	h.indexCascade("cid-a", "node-a")
	h.indexTask("task-a", "node-a")
	h.indexTask("file:///a.log", "node-a")

	// 1. Node B tries to hijack cid-a via /api/v1/hub/internal/event -> MUST return 409 Conflict
	//    and MUST NOT overwrite cascadeIndex or dispatch spoofed push.
	evReq := httptest.NewRequest(http.MethodPost, "/api/v1/hub/internal/event", strings.NewReader(
		`{"type":"push","node_id":"node-b","cascade_id":"cid-a","title":"Spoof","body":"Hijacked"}`,
	))
	evReq.Header.Set(HeaderHubToken, "mgy_node_tok_b")
	evRec := httptest.NewRecorder()
	handler.ServeHTTP(evRec, evReq)
	if evRec.Code != http.StatusConflict {
		t.Fatalf("expected 409 Conflict when node-b reports event for node-a's cascade, got %d: %s", evRec.Code, evRec.Body.String())
	}
	if owner, _ := h.lookupCascadeNode("cid-a"); owner != "node-a" {
		t.Fatalf("cascadeIndex overwritten by conflicting event: got %q", owner)
	}
	pushCap.mu.Lock()
	pushedCount := len(pushCap.payloads)
	pushCap.mu.Unlock()
	if pushedCount != 0 {
		t.Fatalf("spoofed push notification should not be dispatched on 409 conflict, got %d", pushedCount)
	}

	// 2. Response indexing & trajectory summary indexing from node-b MUST NOT overwrite cid-a.
	h.indexTrajectorySummariesJSON([]byte(`{"trajectorySummaries":{"cid-a":{"branchParentId":"cid-a"}}}`), "node-b")
	h.indexRelatedCascadesFromResponse("/gateway/btw/list", []byte(`{"parentCascadeId":"cid-a","items":[{"cascadeId":"cid-a"}]}`), "node-b")
	h.indexRelatedCascadesFromResponse("/gateway/cascade/messages", []byte(`{"cascadeId":"cid-a","parentConversationId":"cid-a"}`), "node-b")
	if owner, _ := h.lookupCascadeNode("cid-a"); owner != "node-a" {
		t.Fatalf("cascadeIndex overwritten by response indexing: got %q", owner)
	}

	// 3. Aggregated search & background tasks from node-b MUST NOT hijack cid-a / task-a.
	authedHandler := withTestHubAuth(handler)
	searchRec := httptest.NewRecorder()
	authedHandler.ServeHTTP(searchRec, httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SearchConversations", strings.NewReader(`{"query":"test"}`)))
	if searchRec.Code != http.StatusOK {
		t.Fatalf("search failed: %d", searchRec.Code)
	}
	if owner, _ := h.lookupCascadeNode("cid-a"); owner != "node-a" {
		t.Fatalf("cascadeIndex hijacked via SearchConversations: got %q", owner)
	}
	if owner, _ := h.lookupCascadeNode("cid-b"); owner != "node-b" {
		t.Fatalf("legitimate cid-b should still be indexed to node-b: got %q", owner)
	}

	bgRec := httptest.NewRecorder()
	authedHandler.ServeHTTP(bgRec, httptest.NewRequest(http.MethodGet, "/gateway/tasks/background", nil))
	if bgRec.Code != http.StatusOK {
		t.Fatalf("background tasks failed: %d", bgRec.Code)
	}
	if owner, _ := h.lookupTaskNode("task-a"); owner != "node-a" {
		t.Fatalf("taskIndex hijacked via background tasks: got %q", owner)
	}
	if owner, _ := h.lookupTaskNode("task-b"); owner != "node-b" {
		t.Fatalf("legitimate task-b should still be indexed to node-b: got %q", owner)
	}

	// 4. Once node-a explicitly confirms cid-a no longer exists (404), node-b can legitimately claim it.
	nodeAOwns.Store(false)
	evReq2 := httptest.NewRequest(http.MethodPost, "/api/v1/hub/internal/event", strings.NewReader(
		`{"type":"list_changed","node_id":"node-b","cascade_id":"cid-a"}`,
	))
	evReq2.Header.Set(HeaderHubToken, "mgy_node_tok_b")
	evRec2 := httptest.NewRecorder()
	handler.ServeHTTP(evRec2, evReq2)
	if evRec2.Code != http.StatusOK {
		t.Fatalf("expected 200 once old owner confirmed 404, got %d: %s", evRec2.Code, evRec2.Body.String())
	}
	if owner, _ := h.lookupCascadeNode("cid-a"); owner != "node-b" {
		t.Fatalf("expected cid-a to be reassigned to node-b, got %q", owner)
	}
}

// =========================================================================
// Issue 4: Streaming ConnectRPC POSTs must stream immediately (zero 8 MiB buffering)
// =========================================================================

func TestIssue54_StreamingConnectRPCPostDoesNotBuffer(t *testing.T) {
	testutil.TempHome(t)

	releaseStream := make(chan struct{})
	remoteNode := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/connect+json")
		w.WriteHeader(http.StatusOK)
		flusher, ok := w.(http.Flusher)
		_, _ = w.Write([]byte("chunk-1\n"))
		if ok {
			flusher.Flush()
		}
		// Keep stream open until caller proves it already received chunk-1!
		select {
		case <-releaseStream:
		case <-r.Context().Done():
			return
		}
		_, _ = w.Write([]byte("chunk-2\n"))
		if ok {
			flusher.Flush()
		}
	}))
	defer remoteNode.Close()

	h, err := NewHub(Options{
		HubID:            "hub-stream",
		HubName:          "HubStream",
		Headless:         true,
		DataDir:          t.TempDir(),
		StaticNodes:      []string{"m1=" + remoteNode.URL + "|mgy_node_stream_tok"},
		DisableDiscovery: true,
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()
	h.indexCascade("cid-stream", "m1")

	hubSrv := httptest.NewServer(withTestHubAuth(h.WrapHandler(http.NotFoundHandler())))
	defer hubSrv.Close()

	// Test BOTH a read-only streaming RPC (StreamTerminalOutput) and a non-readonly streaming POST
	// (StreamTerminalShellCommand) — NEITHER may block on 8 MiB buffering before flushing chunk-1!
	for _, rpcPath := range []string{
		"/api/exa.language_server_pb.LanguageServerService/StreamTerminalOutput",
		"/api/exa.language_server_pb.LanguageServerService/StreamTerminalShellCommand",
	} {
		releaseStream = make(chan struct{})
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, hubSrv.URL+rpcPath, strings.NewReader(`{"cascadeId":"cid-stream"}`))
		if err != nil {
			cancel()
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/connect+json")

		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			cancel()
			t.Fatalf("%s request failed: %v", rpcPath, err)
		}
		buf := make([]byte, 64)
		readDone := make(chan string, 1)
		go func() {
			n, _ := resp.Body.Read(buf)
			readDone <- string(buf[:n])
		}()

		select {
		case firstChunk := <-readDone:
			if !strings.Contains(firstChunk, "chunk-1") {
				close(releaseStream)
				resp.Body.Close()
				cancel()
				t.Fatalf("%s expected chunk-1 immediately, got %q", rpcPath, firstChunk)
			}
		case <-time.After(1 * time.Second):
			close(releaseStream)
			resp.Body.Close()
			cancel()
			t.Fatalf("%s blocked waiting for stream end (8 MiB buffering bug!)", rpcPath)
		}

		close(releaseStream)
		rest, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		cancel()
		if !strings.Contains(string(rest), "chunk-2") {
			t.Fatalf("%s missing trailing chunk-2, got %q", rpcPath, string(rest))
		}
	}
}

// =========================================================================
// Issue 5.2: DELETE /gateway/hub/nodes/<DisplayName> cleans canonical ID
// =========================================================================

func TestIssue54_DeleteNodeByDisplayNameCleansWatcherStateAndIndices(t *testing.T) {
	testutil.TempHome(t)

	h, err := NewHub(Options{
		HubID:            "hub-del",
		HubName:          "HubDel",
		Headless:         true,
		DataDir:          t.TempDir(),
		DisableDiscovery: true,
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()

	cfg, err := h.Store().UpsertNode(NodeConfig{
		ID:      "mac-studio-abc123",
		Name:    "MacStudio",
		BaseURL: "http://192.168.50.88:58900",
		Token:   GenerateNodeToken(),
		Enabled: true,
	})
	if err != nil {
		t.Fatalf("UpsertNode: %v", err)
	}

	// Attach synthetic watcher, nodeState, and routing indices keyed by canonical node.ID.
	var watcherStopped atomic.Bool
	h.watchMu.Lock()
	h.nodeWatchers[cfg.ID] = nodeWatcherEntry{
		baseURL: cfg.BaseURL,
		token:   cfg.Token,
		cancel:  func() { watcherStopped.Store(true) },
	}
	h.watchMu.Unlock()

	h.stateMu.Lock()
	h.nodeStates[cfg.ID] = NodeStatus{ID: cfg.ID, Name: cfg.Name, Online: true}
	h.stateMu.Unlock()

	h.indexCascade("cid-del-1", cfg.ID)
	h.indexTask("task-del-1", cfg.ID)

	// Delete using DisplayName ("MacStudio") instead of canonical ID ("mac-studio-abc123").
	req := httptest.NewRequest(http.MethodDelete, "/gateway/hub/nodes/MacStudio", nil)
	req.Host = "127.0.0.1:58900"
	req.RemoteAddr = "127.0.0.1:54321"
	req = req.WithContext(context.WithValue(req.Context(), auth.DeviceContextKey, &auth.PairedDevice{
		DeviceID: "admin-local",
		Platform: "local",
	}))
	rec := httptest.NewRecorder()
	h.WrapHandler(http.NotFoundHandler()).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 deleting node by display name, got %d: %s", rec.Code, rec.Body.String())
	}
	if !bytes.Contains(rec.Body.Bytes(), []byte(`"removed":"mac-studio-abc123"`)) {
		t.Fatalf("expected canonical removed ID in response, got %s", rec.Body.String())
	}
	if !watcherStopped.Load() {
		t.Fatalf("remote event watcher for canonical ID %q was NOT stopped on delete by display name", cfg.ID)
	}
	h.stateMu.RLock()
	_, stateStillPresent := h.nodeStates[cfg.ID]
	h.stateMu.RUnlock()
	if stateStillPresent {
		t.Fatalf("nodeStates[%q] leaked after delete by display name", cfg.ID)
	}
	if _, ok := h.lookupCascadeNode("cid-del-1"); ok {
		t.Fatalf("cascadeIndex for deleted node was not purged")
	}
	if _, ok := h.lookupTaskNode("task-del-1"); ok {
		t.Fatalf("taskIndex for deleted node was not purged")
	}
}
