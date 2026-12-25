package hub

import (
	"bytes"
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/auth"

	"github.com/gorilla/websocket"
)

func TestHubWrapHandler_GuestShareIsolationBlocksNodeOverrideAndRemoteForwarding(t *testing.T) {
	var remoteHits atomic.Int32
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		remoteHits.Add(1)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"from":"remote"}`))
	}))
	defer remote.Close()

	h, err := NewHub(Options{
		HubID:            "hub-guest-iso",
		HubName:          "GuestIsoHub",
		Headless:         false,
		DataDir:          t.TempDir(),
		DisableDiscovery: true,
		StaticNodes:      []string{"Remote1=" + remote.URL + "|tok-r1"},
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()

	// Seed cascadeIndex so "cid-remote" maps to the remote node and "cid-shared" also points
	// to the remote node (verifying Hub NEVER forwards a guest request to a remote node).
	nodes := h.store.ListNodes()
	if len(nodes) != 1 {
		t.Fatalf("expected 1 static node, got %d", len(nodes))
	}
	remoteNodeID := nodes[0].ID
	h.indexMu.Lock()
	h.cascadeIndex["cid-remote"] = remoteNodeID
	h.cascadeIndex["cid-shared"] = remoteNodeID
	h.indexMu.Unlock()

	var localHits atomic.Int32
	local := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		localHits.Add(1)
		if sh, ok := auth.GuestShareFromContext(r.Context()); !ok || sh == nil || sh.CascadeID != "cid-shared" {
			t.Errorf("local handler missing intact GuestShareFromContext on %s", r.URL.Path)
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"from":"local"}`))
	})
	handler := h.WrapHandler(local)

	guestShare := &auth.GuestShare{
		ShareID:       "sh-1",
		CascadeID:     "cid-shared",
		GuestDeviceID: auth.GuestDevicePrefix + "1",
		Mode:          auth.GuestShareModeCollaborate,
		Status:        auth.GuestShareStatusActive,
	}
	withGuest := func(req *http.Request) *http.Request {
		ctx := context.WithValue(req.Context(), auth.DeviceContextKey, &auth.PairedDevice{
			DeviceID: guestShare.GuestDeviceID,
			Platform: "guest",
		})
		ctx = context.WithValue(ctx, auth.GuestShareContextKey, guestShare)
		return req.WithContext(ctx)
	}

	blockedCases := []struct {
		name   string
		method string
		target string
		body   string
	}{
		{"hub_status", http.MethodGet, "/gateway/hub/status", ""},
		{"hub_events", http.MethodGet, "/gateway/events", ""},
		{"files_content", http.MethodGet, "/api/v1/files/content?path=/etc/hosts", ""},
		{"node_override_steps", http.MethodGet, "/gateway/cascade/steps?cascadeId=cid-shared&node=" + remoteNodeID, ""},
		{"mgy_node_override_state", http.MethodGet, "/gateway/guest/state?mgy_node=" + remoteNodeID, ""},
		{"steps_wrong_cascade", http.MethodGet, "/gateway/cascade/steps?cascadeId=cid-remote", ""},
		{"interaction_wrong_cascade", http.MethodPost, "/gateway/cascade/interaction", `{"cascadeId":"cid-remote","interaction":{"type":"run_command"}}`},
		{"drafts_route", http.MethodGet, "/gateway/drafts", ""},
	}
	for _, tc := range blockedCases {
		t.Run("blocked_"+tc.name, func(t *testing.T) {
			req := withGuest(httptest.NewRequest(tc.method, tc.target, strings.NewReader(tc.body)))
			rr := httptest.NewRecorder()
			handler.ServeHTTP(rr, req)
			if rr.Code != http.StatusForbidden {
				t.Fatalf("%s: status = %d body=%s, want 403", tc.name, rr.Code, rr.Body.String())
			}
		})
	}

	// Allowed guest requests MUST be pinned strictly to local (never forwarded to remoteNodeID).
	allowedCases := []struct {
		name   string
		method string
		target string
		body   string
	}{
		{"guest_state", http.MethodGet, "/gateway/guest/state", ""},
		{"guest_message", http.MethodPost, "/gateway/guest/message", `{"text":"hello"}`},
		{"shared_steps", http.MethodGet, "/gateway/cascade/steps?cascadeId=cid-shared", ""},
		{"shared_interaction", http.MethodPost, "/gateway/cascade/interaction", `{"cascadeId":"cid-shared","interaction":{"type":"ask_question"}}`},
	}
	for _, tc := range allowedCases {
		t.Run("allowed_"+tc.name, func(t *testing.T) {
			req := withGuest(httptest.NewRequest(tc.method, tc.target, bytes.NewBufferString(tc.body)))
			rr := httptest.NewRecorder()
			handler.ServeHTTP(rr, req)
			if rr.Code != http.StatusOK {
				t.Fatalf("%s: status = %d body=%s, want 200", tc.name, rr.Code, rr.Body.String())
			}
		})
	}

	if got := remoteHits.Load(); got != 0 {
		t.Fatalf("remote node received %d guest requests, want 0", got)
	}
	if got := localHits.Load(); got != int32(len(allowedCases)) {
		t.Fatalf("local handler received %d requests, want %d", got, len(allowedCases))
	}

	// Headless Hub has no local handler: guest requests must fail closed with 403.
	hHeadless, err := NewHub(Options{
		HubID:            "hub-guest-headless",
		HubName:          "HeadlessHub",
		Headless:         true,
		DataDir:          t.TempDir(),
		DisableDiscovery: true,
		StaticNodes:      []string{"Remote1=" + remote.URL + "|tok-r1"},
	})
	if err != nil {
		t.Fatalf("NewHub(headless): %v", err)
	}
	defer hHeadless.Stop()
	rrHeadless := httptest.NewRecorder()
	hHeadless.WrapHandler(local).ServeHTTP(rrHeadless, withGuest(httptest.NewRequest(http.MethodGet, "/gateway/guest/state", nil)))
	if rrHeadless.Code != http.StatusForbidden {
		t.Fatalf("headless hub guest state: status = %d, want 403", rrHeadless.Code)
	}
	if got := remoteHits.Load(); got != 0 {
		t.Fatalf("headless hub forwarded guest request to remote (%d hits)", got)
	}
}

func TestHubWSBridge_RejectsBadOriginBeforeDialingRemoteNode(t *testing.T) {
	var upstreamDialHits atomic.Int32
	remoteNode := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upstreamDialHits.Add(1)
		upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		_, _, _ = conn.ReadMessage()
	}))
	defer remoteNode.Close()

	h, err := NewHub(Options{
		HubID:            "hub-ws-origin-precheck",
		HubName:          "WSPrecheckHub",
		Headless:         true,
		DataDir:          t.TempDir(),
		DisableDiscovery: true,
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()

	node := NodeConfig{
		ID:      "node-precheck",
		Name:    "NodePrecheck",
		BaseURL: remoteNode.URL,
		Token:   "tok-secret-hub",
		Enabled: true,
	}
	hubSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.bridgeWSToNode(w, r, node, "/gateway/events")
	}))
	defer hubSrv.Close()

	wsURL := "ws" + strings.TrimPrefix(hubSrv.URL, "http") + "/gateway/events"
	dialer := websocket.Dialer{HandshakeTimeout: 3 * time.Second}
	_, resp, err := dialer.Dial(wsURL, http.Header{
		"Origin":     []string{"https://evil.example"},
		"User-Agent": []string{"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) Chrome/131.0.0.0"},
	})
	if resp != nil && resp.Body != nil {
		_ = resp.Body.Close()
	}
	if err == nil || resp == nil || resp.StatusCode != http.StatusForbidden {
		t.Fatalf("cross-origin WS dial: err=%v resp=%v, want 403", err, resp)
	}
	if got := upstreamDialHits.Load(); got != 0 {
		t.Fatalf("remote node was dialed %d times before Origin check rejected request, want 0", got)
	}
}

func TestHubRemoteEventWatcher_PreservesLastRevAcrossReconnect(t *testing.T) {
	var connCount atomic.Int32
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		n := connCount.Add(1)
		if n == 1 {
			_ = conn.WriteJSON(hubEventsFrame{Type: "hello", Rev: 5})
			time.Sleep(40 * time.Millisecond)
			// Simulate transient drop.
			return
		}
		// Second connection reports advanced revision (events occurred while disconnected).
		_ = conn.WriteJSON(hubEventsFrame{Type: "hello", Rev: 9})
		time.Sleep(2 * time.Second)
	}))
	defer remote.Close()

	h, err := NewHub(Options{
		HubID:            "hub-rev-reconnect",
		HubName:          "RevReconnectHub",
		Headless:         true,
		DataDir:          t.TempDir(),
		DisableDiscovery: true,
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()

	getRev := func() uint64 {
		h.events.mu.Lock()
		defer h.events.mu.Unlock()
		return h.events.rev
	}
	revBefore := getRev()
	revNode, err := h.store.UpsertNode(NodeConfig{
		ID:      "node-rev-1",
		Name:    "NodeRev",
		BaseURL: remote.URL,
		Token:   "tok-rev",
		Enabled: true,
	})
	if err != nil {
		t.Fatalf("UpsertNode: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go h.runRemoteEventWatcher(ctx, revNode)

	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		if getRev() > revBefore {
			return
		}
		time.Sleep(30 * time.Millisecond)
	}
	t.Fatalf("expected BumpEvents on reconnect hello rev 5 -> 9 (connCount=%d, rev=%d)", connCount.Load(), getRev())
}

func TestNodeAgentPostEvent_KeepAliveReusedAfterBodyDrain(t *testing.T) {
	var acceptedConns atomic.Int32
	hubSrv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		// Send a non-trivial response body so premature ctx cancel before body drain would
		// abort the stream and prevent HTTP/1.1 keep-alive connection reuse.
		_, _ = w.Write([]byte(`{"ok":true,"padding":"` + strings.Repeat("x", 1024) + `"}`))
	}))
	hubSrv.Config.ConnState = func(_ net.Conn, st http.ConnState) {
		if st == http.StateNew {
			acceptedConns.Add(1)
		}
	}
	hubSrv.Start()
	defer hubSrv.Close()

	agent, err := NewNodeAgent(NodeAgentOptions{
		DataDir:           t.TempDir(),
		NodeName:          "TestNode",
		PassiveStandalone: true,
	})
	if err != nil {
		t.Fatalf("NewNodeAgent: %v", err)
	}
	agent.mu.Lock()
	agent.hubURL = hubSrv.URL
	agent.nodeToken = "mgy_node_keepalive_test_token_01234567"
	agent.mu.Unlock()

	for i := 0; i < 3; i++ {
		if err := agent.postEvent(context.Background(), NodeEventPayload{Type: "push_alert"}); err != nil {
			t.Fatalf("postEvent #%d: %v", i+1, err)
		}
	}
	if got := acceptedConns.Load(); got != 1 {
		t.Fatalf("expected 1 reused HTTP keep-alive connection across 3 postEvent calls, got %d", got)
	}
}
