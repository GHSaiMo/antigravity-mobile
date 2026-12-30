package hub

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/notifier"
	"antigravity-mobile/internal/proxy"
	"antigravity-mobile/internal/testutil"

	"github.com/gorilla/websocket"
)

func withTestHubAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := auth.DeviceFromContext(r.Context()); !ok {
			r = r.WithContext(context.WithValue(r.Context(), auth.DeviceContextKey, &auth.PairedDevice{
				DeviceID:   "test-device",
				DeviceName: "Test Device",
				Platform:   "test",
			}))
		}
		next.ServeHTTP(w, r)
	})
}

type stubInspector struct {
	healthy bool
	port    int
}

func (s *stubInspector) Current() *inspector.InstanceInfo {
	if !s.healthy {
		return nil
	}
	return &inspector.InstanceInfo{PID: 1234, Port: s.port, IsHealthy: true}
}
func (s *stubInspector) Scan() *inspector.InstanceInfo         { return s.Current() }
func (s *stubInspector) Start()                                {}
func (s *stubInspector) Stop()                                 {}
func (s *stubInspector) OnUpdate(func(inspector.InstanceInfo)) {}

type captureSender struct {
	mu       sync.Mutex
	payloads []notifier.PushPayload
	ch       chan notifier.PushPayload
}

func newCaptureSender() *captureSender {
	return &captureSender{ch: make(chan notifier.PushPayload, 16)}
}

func (c *captureSender) Send(_ context.Context, p notifier.PushPayload) error {
	c.mu.Lock()
	c.payloads = append(c.payloads, p)
	c.mu.Unlock()
	select {
	case c.ch <- p:
	default:
	}
	return nil
}

func TestStoreAndDiscoveryPacket(t *testing.T) {
	dir := t.TempDir()
	store, err := NewStore(dir, "top-secret-cluster")
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	if store.Secret() != "top-secret-cluster" {
		t.Fatalf("unexpected secret: %q", store.Secret())
	}
	if !store.AuthorizeJoin("top-secret-cluster", "") {
		t.Fatalf("expected secret authorization to succeed")
	}
	if !store.AuthorizeJoin("", store.JoinCode()) {
		t.Fatalf("expected join code authorization to succeed")
	}
	if store.AuthorizeJoin("wrong", "BADCOD") {
		t.Fatalf("expected wrong secret/code to be rejected")
	}

	fp := ClusterFingerprint("top-secret-cluster")
	if len(fp) != 16 || strings.Contains(fp, "top-secret") {
		t.Fatalf("invalid cluster fingerprint: %q", fp)
	}

	nc, err := ParseStaticNodeSpec("M1=http://192.168.50.12:58900/|tok123")
	if err != nil {
		t.Fatalf("ParseStaticNodeSpec failed: %v", err)
	}
	if nc.Name != "M1" || nc.BaseURL != "http://192.168.50.12:58900" || nc.Token != "tok123" {
		t.Fatalf("unexpected parsed node: %+v", nc)
	}

	// Verify discovery packet handling: unauthenticated UDP packets (even carrying a replayed
	// ClusterHash) MUST stay in the pending Discovered list and NEVER auto-join.
	h, err := NewHub(Options{
		HubID:            "hub-1",
		HubName:          "HubMac",
		DataDir:          dir,
		Secret:           "top-secret-cluster",
		DisableDiscovery: true,
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()

	rawGood, _ := json.Marshal(DiscoveryPacket{
		Type:        pktTypeNodeAnnounce,
		NodeID:      "mac-m1",
		Name:        "M1",
		OS:          "darwin",
		Port:        58900,
		LSHealthy:   true,
		ClusterHash: fp,
	})
	pktGood, ok := ParseDiscoveryPacket(rawGood)
	if !ok {
		t.Fatalf("ParseDiscoveryPacket rejected valid packet")
	}
	h.handleDiscoveryPacket(pktGood, &net.UDPAddr{IP: net.IPv4(192, 168, 50, 12), Port: 58901})

	if _, exists := h.Store().GetNode("mac-m1"); exists {
		t.Fatalf("UDP discovery with ClusterHash must NOT auto-join without authenticated registration")
	}

	// Non-matching cluster hash should also stay pending in Discovered, NOT auto-joined.
	h.handleDiscoveryPacket(DiscoveryPacket{
		Type:        pktTypeNodeAnnounce,
		NodeID:      "stranger-box",
		Name:        "Stranger",
		Port:        58900,
		ClusterHash: "0000000000000000",
	}, &net.UDPAddr{IP: net.IPv4(192, 168, 50, 99), Port: 58901})

	if _, exists := h.Store().GetNode("stranger-box"); exists {
		t.Fatalf("stranger node must NOT auto-join without matching secret")
	}
	status := h.BuildStatusResponse(false)
	if len(status.Discovered) != 2 {
		t.Fatalf("expected 2 pending discovered candidates, got %+v", status.Discovered)
	}
	for _, d := range status.Discovered {
		if d.HasSecretMatch || !d.RequiresPairCode {
			t.Fatalf("discovered candidate must require pairing and never auto-trust ClusterHash: %+v", d)
		}
	}
}

func TestPhase1TrajectoriesAggregationOfflineIsolationAndFilter(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real-time hub offline timeout isolation test in short mode")
	}
	testutil.TempHome(t)

	// Remote node M1
	m1Token := DeriveNodeToken("cluster-sec", "m1")
	m1 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(HeaderHubToken) != m1Token {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/gateway/status":
			writeJSON(w, http.StatusOK, proxy.GatewayStatus{
				Status:      "connected",
				GatewayName: "M1",
				Summary:     &proxy.GatewaySummary{RunningCount: 2, ActionCount: 1, UnreadCount: 3, TotalActive: 5},
			})
		case "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories":
			writeJSON(w, http.StatusOK, map[string]any{
				"trajectorySummaries": map[string]any{
					"cid-m1-repo": map[string]any{"summary": "M1 Repo Task", "workspaceName": "repo-b"},
					"cid-m1-chat": map[string]any{"summary": "M1 Chat", "workspaceName": ""},
				},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer m1.Close()

	// Slow/sleeping dead node that blocks until test finishes — must NOT stall Hub!
	stopSlow := make(chan struct{})
	slowNode := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-stopSlow:
		case <-time.After(5 * time.Second):
		}
	}))
	defer func() {
		close(stopSlow)
		slowNode.Close()
	}()

	// Local handler wrapped with gzip when Accept-Encoding: gzip is present (verifies Hub strips Accept-Encoding for local capture!)
	localMux := http.NewServeMux()
	localMux.HandleFunc("/gateway/status", func(w http.ResponseWriter, r *http.Request) {
		writeMaybeGzip(w, r, proxy.GatewayStatus{
			Status:      "connected",
			GatewayName: "HubMac",
			Summary:     &proxy.GatewaySummary{RunningCount: 1, ActionCount: 2, UnreadCount: 0, TotalActive: 3},
		})
	})
	localMux.HandleFunc("/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", func(w http.ResponseWriter, r *http.Request) {
		writeMaybeGzip(w, r, map[string]any{
			"trajectorySummaries": map[string]any{
				"cid-local-1": map[string]any{"summary": "Local Repo Task", "workspaceName": "repo-a"},
				"cid-local-2": map[string]any{"summary": "Local Chat", "workspaceName": "Chat"},
			},
		})
	})

	h, err := NewHub(Options{
		HubID:            "hub-test",
		HubName:          "HubMac",
		DataDir:          t.TempDir(),
		Secret:           "cluster-sec",
		StaticNodes:      []string{"m1=" + m1.URL + "|" + m1Token, "slow=" + slowNode.URL},
		DisableDiscovery: true,
		ProbeTimeout:     250 * time.Millisecond,
		ListTimeout:      350 * time.Millisecond,
		Inspector:        &stubInspector{healthy: true, port: 44444},
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()
	handler := withTestHubAuth(h.WrapHandler(localMux))

	// 1. Aggregated GetAllCascadeTrajectories must complete fast despite slowNode hanging
	start := time.Now()
	req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader("{}"))
	req.Header.Set("Accept-Encoding", "gzip")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	elapsed := time.Since(start)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if elapsed > 2*time.Second {
		t.Fatalf("slow node stalled Hub aggregation: took %v", elapsed)
	}

	var listResp struct {
		TrajectorySummaries map[string]map[string]any `json:"trajectorySummaries"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &listResp); err != nil {
		t.Fatalf("unmarshal trajectories: %v", err)
	}
	if len(listResp.TrajectorySummaries) != 4 {
		t.Fatalf("expected 4 merged trajectories, got %d: %+v", len(listResp.TrajectorySummaries), listResp.TrajectorySummaries)
	}
	if got := listResp.TrajectorySummaries["cid-local-1"]["workspaceName"]; got != "[HubMac] repo-a" {
		t.Fatalf("expected [HubMac] repo-a, got %v", got)
	}
	if got := listResp.TrajectorySummaries["cid-local-2"]["workspaceName"]; got != "[HubMac] Chat" {
		t.Fatalf("expected [HubMac] Chat, got %v", got)
	}
	if got := listResp.TrajectorySummaries["cid-m1-repo"]["workspaceName"]; got != "[m1] repo-b" {
		t.Fatalf("expected [m1] repo-b, got %v", got)
	}
	if got := listResp.TrajectorySummaries["cid-m1-chat"]["workspaceName"]; got != "[m1] Chat" {
		t.Fatalf("expected [m1] Chat, got %v", got)
	}

	// 2. Aggregated /gateway/status?summary=1 sums counters across Local + M1
	stReq := httptest.NewRequest(http.MethodGet, "/gateway/status?summary=1", nil)
	stReq.Header.Set("Accept-Encoding", "gzip")
	stRec := httptest.NewRecorder()
	handler.ServeHTTP(stRec, stReq)
	if stRec.Code != http.StatusOK {
		t.Fatalf("status HTTP %d", stRec.Code)
	}
	var st proxy.GatewayStatus
	if err := json.Unmarshal(stRec.Body.Bytes(), &st); err != nil {
		t.Fatalf("unmarshal status: %v", err)
	}
	if st.Status != "connected" || st.Summary == nil || st.Summary.RunningCount != 3 || st.Summary.ActionCount != 3 || st.Summary.TotalActive != 8 {
		t.Fatalf("unexpected aggregated status: %+v summary=%+v", st, st.Summary)
	}

	// 3. Hub filter switches view to M1 only
	fReq := httptest.NewRequest(http.MethodPost, "/gateway/hub/filter", strings.NewReader(`{"node_id":"m1"}`))
	fRec := httptest.NewRecorder()
	handler.ServeHTTP(fRec, fReq)
	if fRec.Code != http.StatusOK {
		t.Fatalf("filter HTTP %d: %s", fRec.Code, fRec.Body.String())
	}

	req2 := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader("{}"))
	rec2 := httptest.NewRecorder()
	handler.ServeHTTP(rec2, req2)
	var listResp2 struct {
		TrajectorySummaries map[string]map[string]any `json:"trajectorySummaries"`
	}
	_ = json.Unmarshal(rec2.Body.Bytes(), &listResp2)
	if len(listResp2.TrajectorySummaries) != 2 {
		t.Fatalf("expected 2 M1-only trajectories after filter, got %d", len(listResp2.TrajectorySummaries))
	}
}

func TestPhase1CascadeHTTPRoutingAndWSBridge(t *testing.T) {
	testutil.TempHome(t)

	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	m1Token := "node-tok-m1"
	var remoteGotForwarded bool

	m1 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(HeaderHubToken) != m1Token {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.Header.Get(HeaderHubForwarded) == "1" {
			remoteGotForwarded = true
		}
		switch r.URL.Path {
		case "/api/exa.language_server_pb.LanguageServerService/GetCascadeTrajectory":
			writeJSON(w, http.StatusOK, map[string]any{"source": "remote-m1"})
		case "/gateway/cascade/stream":
			conn, err := upgrader.Upgrade(w, r, nil)
			if err != nil {
				return
			}
			defer conn.Close()
			mt, msg, err := conn.ReadMessage()
			if err == nil {
				_ = conn.WriteMessage(mt, append([]byte("m1-echo:"), msg...))
			}
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer m1.Close()

	localMux := http.NewServeMux()
	localMux.HandleFunc("/api/exa.language_server_pb.LanguageServerService/GetCascadeTrajectory", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"source": "local-hub"})
	})

	h, err := NewHub(Options{
		HubID:            "hub-ws",
		HubName:          "HubMac",
		DataDir:          t.TempDir(),
		StaticNodes:      []string{"m1=" + m1.URL + "|" + m1Token},
		DisableDiscovery: true,
		Inspector:        &stubInspector{healthy: true, port: 44444},
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()
	h.indexCascade("cid-remote-1", "m1")
	h.indexCascade("cid-local-1", LocalNodeID)

	hubSrv := httptest.NewServer(withTestHubAuth(h.WrapHandler(localMux)))
	defer hubSrv.Close()

	// 1. Remote cascade routes to M1
	resp, err := http.Post(hubSrv.URL+"/api/exa.language_server_pb.LanguageServerService/GetCascadeTrajectory", "application/json", strings.NewReader(`{"cascadeId":"cid-remote-1"}`))
	if err != nil {
		t.Fatalf("POST remote cascade: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if !strings.Contains(string(body), "remote-m1") || !remoteGotForwarded {
		t.Fatalf("expected remote-m1 with X-Mgy-Hub-Forwarded, got body=%s forwarded=%v", body, remoteGotForwarded)
	}

	// 2. Loop prevention: X-Mgy-Hub-Forwarded: 1 stays strictly local even for a remote cascadeId
	loopReq, _ := http.NewRequest(http.MethodPost, hubSrv.URL+"/api/exa.language_server_pb.LanguageServerService/GetCascadeTrajectory", strings.NewReader(`{"cascadeId":"cid-remote-1"}`))
	loopReq.Header.Set(HeaderHubForwarded, "1")
	loopResp, err := http.DefaultClient.Do(loopReq)
	if err != nil {
		t.Fatalf("loop guard req: %v", err)
	}
	loopBody, _ := io.ReadAll(loopResp.Body)
	loopResp.Body.Close()
	if !strings.Contains(string(loopBody), "local-hub") {
		t.Fatalf("expected loop guard to route locally, got %s", loopBody)
	}

	// 3. Bidirectional WebSocket bridge to M1
	wsURL := "ws" + strings.TrimPrefix(hubSrv.URL, "http") + "/gateway/cascade/stream?cascadeId=cid-remote-1"
	wsConn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("WS dial through Hub failed: %v", err)
	}
	defer wsConn.Close()
	if err := wsConn.WriteMessage(websocket.TextMessage, []byte("hello-hub")); err != nil {
		t.Fatalf("WS write failed: %v", err)
	}
	_ = wsConn.SetReadDeadline(time.Now().Add(3 * time.Second))
	_, reply, err := wsConn.ReadMessage()
	if err != nil {
		t.Fatalf("WS read failed: %v", err)
	}
	if string(reply) != "m1-echo:hello-hub" {
		t.Fatalf("unexpected WS bridged reply: %q", string(reply))
	}
}

func TestPhase1EventsFanInAndPushRelay(t *testing.T) {
	testutil.TempHome(t)

	// Mock remote node with /gateway/events WS that emits a "changed" frame on trigger.
	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	remoteChangeCh := make(chan struct{}, 4)
	remoteEventsSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/gateway/status":
			writeJSON(w, http.StatusOK, proxy.GatewayStatus{Status: "connected", GatewayName: "M1"})
		case "/gateway/events":
			conn, err := upgrader.Upgrade(w, r, nil)
			if err != nil {
				return
			}
			defer conn.Close()
			_ = conn.WriteJSON(hubEventsFrame{Type: "hello", Rev: 1, Desktop: "ok"})
			for range remoteChangeCh {
				_ = conn.WriteJSON(hubEventsFrame{Type: "changed", Rev: 2})
			}
		}
	}))
	defer remoteEventsSrv.Close()

	// Setup Hub notifier with captureSender
	sender := newCaptureSender()
	hubNotif := notifier.NewNotifierWithSender(config.NotificationConfig{Enabled: true}, sender)
	hubNotif.SetGatewayIdentity("hub-gw-id", "MyHub")

	h, err := NewHub(Options{
		HubID:            "hub-gw-id",
		HubName:          "MyHub",
		DataDir:          t.TempDir(),
		Secret:           "shared-secret-xyz",
		DisableDiscovery: true,
		Notifier:         hubNotif,
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()

	hubSrv := httptest.NewServer(withTestHubAuth(h.WrapHandler(http.NewServeMux())))
	defer hubSrv.Close()

	// 1. Reject unauthorized registration
	badReg, _ := http.Post(hubSrv.URL+"/api/v1/hub/register", "application/json", strings.NewReader(`{"name":"Evil","port":58900,"secret":"wrong"}`))
	if badReg.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for bad secret, got %d", badReg.StatusCode)
	}
	badReg.Body.Close()

	// 2. Reject unauthorized internal event
	badEv, _ := http.Post(hubSrv.URL+"/api/v1/hub/internal/event", "application/json", strings.NewReader(`{"type":"list_changed"}`))
	if badEv.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for unauthorized internal event, got %d", badEv.StatusCode)
	}
	badEv.Body.Close()

	// 3. NodeAgent registers cleanly with Hub using remoteEventsSrv as its advertised URL
	nodeNotif := notifier.NewNotifier(config.NotificationConfig{})
	nodeAgent, err := NewNodeAgent(NodeAgentOptions{
		DataDir:          t.TempDir(),
		NodeName:         "M1-Studio",
		AdvertiseBaseURL: remoteEventsSrv.URL,
		HubURL:           hubSrv.URL,
		HubSecret:        "shared-secret-xyz",
		DisableDiscovery: true,
		Notifier:         nodeNotif,
	})
	if err != nil {
		t.Fatalf("NewNodeAgent: %v", err)
	}
	if err := nodeAgent.RegisterWithHub(context.Background(), hubSrv.URL); err != nil {
		t.Fatalf("RegisterWithHub failed: %v", err)
	}

	// Connect client to Hub /gateway/events
	wsURL := "ws" + strings.TrimPrefix(hubSrv.URL, "http") + "/gateway/events"
	wsConn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("Hub /gateway/events dial failed: %v", err)
	}
	defer wsConn.Close()

	var hello hubEventsFrame
	_ = wsConn.SetReadDeadline(time.Now().Add(3 * time.Second))
	if err := wsConn.ReadJSON(&hello); err != nil || hello.Type != "hello" {
		t.Fatalf("expected hello frame, got %+v err=%v", hello, err)
	}

	// Ensure remote event watcher is attached, then fire remote change
	time.Sleep(150 * time.Millisecond)
	remoteChangeCh <- struct{}{}

	var changed hubEventsFrame
	_ = wsConn.SetReadDeadline(time.Now().Add(3 * time.Second))
	if err := wsConn.ReadJSON(&changed); err != nil || changed.Type != "changed" || changed.Rev <= hello.Rev {
		t.Fatalf("expected changed frame with rev > %d, got %+v err=%v", hello.Rev, changed, err)
	}

	// 4. Node's Notifier triggers NotifyCompleted -> relayed to Hub -> Hub's captureSender receives it!
	if err := nodeNotif.NotifyCompleted("cid-m1-done", "Build Backend", 12); err != nil {
		t.Fatalf("node NotifyCompleted failed: %v", err)
	}
	select {
	case p := <-sender.ch:
		if p.CascadeID != "cid-m1-done" {
			t.Fatalf("unexpected cascade_id: %q", p.CascadeID)
		}
		if p.GatewayID != "hub-gw-id" || !strings.Contains(p.URL, "gw=hub-gw-id") {
			t.Fatalf("expected Hub gateway ID in relayed push, got gw=%q url=%q", p.GatewayID, p.URL)
		}
		if !strings.Contains(p.Body, "[M1-Studio]") {
			t.Fatalf("expected [M1-Studio] prefix in relayed push body, got %q", p.Body)
		}
		if p.Localize != nil {
			_, enBody := p.Localize("en")
			if !strings.Contains(enBody, "[M1-Studio]") {
				t.Fatalf("expected [M1-Studio] prefix in localized body, got %q", enBody)
			}
		}
	case <-time.After(3 * time.Second):
		t.Fatalf("timed out waiting for relayed push notification on Hub")
	}

	// Verify cascadeId from push was indexed on Hub -> routes to M1!
	if nid, ok := h.lookupCascadeNode("cid-m1-done"); !ok || nid != nodeAgent.NodeID() {
		t.Fatalf("expected cid-m1-done indexed to %s, got ok=%v nid=%q", nodeAgent.NodeID(), ok, nid)
	}
}

func TestPhase2ProjectsAndStartCascadeRouting(t *testing.T) {
	testutil.TempHome(t)

	const collidingPath = "/Users/dev/Projects/shared-app"
	const collidingURI = "file:///Users/dev/Projects/shared-app"

	var remoteStartReq map[string]any
	var remoteSentMessage bool

	m1 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/gateway/projects":
			writeJSON(w, http.StatusOK, []proxy.ProjectItem{
				{ID: "proj-same", Name: "shared-app", URI: collidingURI, Path: collidingPath, IsWorkspace: true, SessionCount: 5},
			})
		case "/gateway/cascade/new":
			_ = json.NewDecoder(r.Body).Decode(&remoteStartReq)
			writeJSON(w, http.StatusOK, proxy.CreateCascadeResponse{CascadeID: "cid-new-m1", Status: "ok"})
		case "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage":
			remoteSentMessage = true
			writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer m1.Close()

	localMux := http.NewServeMux()
	localMux.HandleFunc("/gateway/projects", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, []proxy.ProjectItem{
			{ID: "proj-same", Name: "shared-app", URI: collidingURI, Path: collidingPath, IsWorkspace: true, SessionCount: 3},
		})
	})

	h, err := NewHub(Options{
		HubID:            "hub-p2",
		HubName:          "HubMac",
		DataDir:          t.TempDir(),
		StaticNodes:      []string{"m1=" + m1.URL},
		DisableDiscovery: true,
		Inspector:        &stubInspector{healthy: true, port: 44444},
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()
	handler := withTestHubAuth(h.WrapHandler(localMux))

	// 1. GET /gateway/projects merges both colliding workspaces cleanly with distinct node hints
	pRec := httptest.NewRecorder()
	handler.ServeHTTP(pRec, httptest.NewRequest(http.MethodGet, "/gateway/projects", nil))
	if pRec.Code != http.StatusOK {
		t.Fatalf("projects HTTP %d", pRec.Code)
	}
	var projects []proxy.ProjectItem
	if err := json.Unmarshal(pRec.Body.Bytes(), &projects); err != nil {
		t.Fatalf("unmarshal projects: %v", err)
	}
	if len(projects) != 2 {
		t.Fatalf("expected 2 merged projects, got %d", len(projects))
	}
	var m1Proj proxy.ProjectItem
	for _, prj := range projects {
		if strings.HasPrefix(prj.Name, "[m1] ") {
			m1Proj = prj
		}
	}
	if m1Proj.URI == "" || !strings.Contains(m1Proj.URI, "mgy_node=m1") || m1Proj.ID != "mgy-node:m1:proj-same" {
		t.Fatalf("expected node-tagged M1 project, got %+v", m1Proj)
	}

	// 2. POST /gateway/cascade/new with M1's project URI/ID routes to M1 and strips Hub hints
	createPayload, _ := json.Marshal(map[string]any{
		"workspaceUri": m1Proj.URI,
		"projectId":    m1Proj.ID,
		"prompt":       "hello remote workspace",
	})
	cRec := httptest.NewRecorder()
	handler.ServeHTTP(cRec, httptest.NewRequest(http.MethodPost, "/gateway/cascade/new", bytes.NewReader(createPayload)))
	if cRec.Code != http.StatusOK {
		t.Fatalf("cascade/new HTTP %d: %s", cRec.Code, cRec.Body.String())
	}
	if remoteStartReq["workspaceUri"] != collidingURI {
		t.Fatalf("expected stripped workspaceUri %q forwarded to M1, got %v", collidingURI, remoteStartReq["workspaceUri"])
	}
	if remoteStartReq["projectId"] != "proj-same" {
		t.Fatalf("expected stripped projectId proj-same forwarded to M1, got %v", remoteStartReq["projectId"])
	}

	// 3. Subsequent SendUserCascadeMessage for cid-new-m1 routes straight to M1!
	msgRec := httptest.NewRecorder()
	handler.ServeHTTP(msgRec, httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
		strings.NewReader(`{"cascadeId":"cid-new-m1","text":"follow up"}`)))
	if msgRec.Code != http.StatusOK || !remoteSentMessage {
		t.Fatalf("expected follow-up message routed to M1, code=%d sent=%v", msgRec.Code, remoteSentMessage)
	}
}

func TestPhase2AttachmentLazyReplication(t *testing.T) {
	hubInbox := filepath.Join(t.TempDir(), "hub-inbox")
	t.Setenv("MGY_INBOX_DIR", hubInbox)
	testutil.TempHome(t)

	// Remote node M1 receives replicated attachment upload and SendUserCascadeMessage
	var remoteUploadedBytes []byte
	var remoteUploadedName string
	var remoteMessageBody map[string]any

	m1 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/attachments":
			rawName := r.Header.Get("X-File-Name")
			if unescaped, err := url.PathUnescape(rawName); err == nil {
				rawName = unescaped
			}
			remoteUploadedName = rawName
			remoteUploadedBytes, _ = io.ReadAll(r.Body)
			// Mirror real gateway content-addressed path on remote node
			writeJSON(w, http.StatusOK, proxy.Attachment{
				ID:   "replicated-id",
				Name: remoteUploadedName,
				Path: "/remote/m1/Inbox/2026-11/replicated-" + remoteUploadedName,
				Size: int64(len(remoteUploadedBytes)),
			})
		case "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage":
			_ = json.NewDecoder(r.Body).Decode(&remoteMessageBody)
			writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer m1.Close()

	// Real proxy.HandleAttachmentUpload for Hub's local inbox!
	localProxy := proxy.NewProxy(&stubInspector{healthy: false})
	defer localProxy.Shutdown()
	localMux := http.NewServeMux()
	localMux.HandleFunc("POST /api/v1/attachments", localProxy.HandleAttachmentUpload)

	h, err := NewHub(Options{
		HubID:            "hub-att",
		HubName:          "HubMac",
		DataDir:          t.TempDir(),
		StaticNodes:      []string{"m1=" + m1.URL},
		DisableDiscovery: true,
		Inspector:        &stubInspector{healthy: true, port: 44444},
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()
	h.indexCascade("cid-remote-att", "m1")
	handler := withTestHubAuth(h.WrapHandler(localMux))

	// 1. Mobile uploads file (with CJK filename) to Hub before targeting M1
	fileContent := []byte("hello cross-node attachment content!")
	upReq := httptest.NewRequest(http.MethodPost, "/api/v1/attachments", bytes.NewReader(fileContent))
	upReq.Header.Set("X-File-Name", url.PathEscape("研究报告.txt"))
	upReq.Header.Set("Content-Type", "text/plain")
	upRec := httptest.NewRecorder()
	handler.ServeHTTP(upRec, upReq)
	if upRec.Code != http.StatusOK {
		t.Fatalf("hub attachment upload HTTP %d: %s", upRec.Code, upRec.Body.String())
	}
	var hubAtt proxy.Attachment
	if err := json.Unmarshal(upRec.Body.Bytes(), &hubAtt); err != nil || hubAtt.ID == "" {
		t.Fatalf("invalid hub attachment response: %s", upRec.Body.String())
	}

	// 2. Mobile sends message referencing hubAtt.ID (and embedded Hub path) to remote M1 cascade
	msgPayload, _ := json.Marshal(map[string]any{
		"cascadeId":   "cid-remote-att",
		"attachments": []string{hubAtt.ID},
		"text":        "please read " + hubAtt.Path,
	})
	msgRec := httptest.NewRecorder()
	handler.ServeHTTP(msgRec, httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", bytes.NewReader(msgPayload)))
	if msgRec.Code != http.StatusOK {
		t.Fatalf("send message HTTP %d: %s", msgRec.Code, msgRec.Body.String())
	}

	if string(remoteUploadedBytes) != string(fileContent) || remoteUploadedName != "研究报告.txt" {
		t.Fatalf("remote node did not receive replicated attachment: name=%q bytes=%q", remoteUploadedName, string(remoteUploadedBytes))
	}
	if txt, _ := remoteMessageBody["text"].(string); !strings.Contains(txt, "/remote/m1/Inbox/2026-11/replicated-研究报告.txt") {
		t.Fatalf("expected Hub path rewritten to remote node path, got %q", txt)
	}
}

func TestPhase2CrossNodeFilesSearchTasksAndPermissions(t *testing.T) {
	testutil.TempHome(t)

	var remotePermPreset string
	m1 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/files/content":
			uri := r.URL.Query().Get("uri")
			if strings.Contains(uri, "only-on-m1.md") || strings.Contains(uri, "aaaaaaaa-1111-2222-3333-444444444444") {
				writeJSON(w, http.StatusOK, map[string]any{"uri": uri, "filename": "plan.md", "content": "from-m1"})
				return
			}
			w.WriteHeader(http.StatusNotFound)
		case "/api/exa.language_server_pb.LanguageServerService/SearchConversations":
			writeJSON(w, http.StatusOK, proxy.ConversationSearchResponse{
				Results: []proxy.ConversationSearchResult{
					{CascadeID: "cid-search-m1", Title: "M1 Hit", WorkspaceName: "backend", LastModifiedTime: "2026-11-26T10:00:00Z"},
				},
			})
		case "/gateway/tasks/background":
			writeJSON(w, http.StatusOK, map[string]any{
				"tasks": []proxy.GlobalBackgroundTaskItem{
					{ConversationID: "cid-bg-m1", TaskID: "task-m1-9", WorkspaceName: "backend", LogURI: "file:///tmp/m1.log", StartTime: "2026-11-26T10:05:00Z"},
				},
			})
		case "/gateway/tasks/background/log":
			writeJSON(w, http.StatusOK, map[string]any{"taskId": "task-m1-9", "content": "remote-log-tail"})
		case "/gateway/permissions":
			var req map[string]string
			_ = json.NewDecoder(r.Body).Decode(&req)
			remotePermPreset = req["mode"]
			writeJSON(w, http.StatusOK, map[string]any{"mode": remotePermPreset})
		case "/gateway/cascade/permissions":
			var req map[string]string
			_ = json.NewDecoder(r.Body).Decode(&req)
			writeJSON(w, http.StatusOK, map[string]any{
				"ok":                true,
				"cascadeId":         req["cascadeId"],
				"mode":              req["mode"],
				"isCascadeOverride": req["mode"] != "inherit",
				"source":            "m1-remote",
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer m1.Close()

	var localPermPreset string
	localMux := http.NewServeMux()
	localMux.HandleFunc("/api/v1/files/content", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})
	localMux.HandleFunc("/api/exa.language_server_pb.LanguageServerService/SearchConversations", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, proxy.ConversationSearchResponse{
			Results: []proxy.ConversationSearchResult{
				{CascadeID: "cid-search-local", Title: "Local Hit", WorkspaceName: "frontend", LastModifiedTime: "2026-11-26T09:00:00Z"},
			},
		})
	})
	localMux.HandleFunc("/gateway/tasks/background", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"tasks": []proxy.GlobalBackgroundTaskItem{}})
	})
	localMux.HandleFunc("/gateway/permissions", func(w http.ResponseWriter, r *http.Request) {
		var req map[string]string
		_ = json.NewDecoder(r.Body).Decode(&req)
		localPermPreset = req["mode"]
		writeJSON(w, http.StatusOK, map[string]any{"mode": localPermPreset})
	})

	h, err := NewHub(Options{
		HubID:            "hub-p2-ops",
		HubName:          "HubMac",
		DataDir:          t.TempDir(),
		StaticNodes:      []string{"m1=" + m1.URL},
		DisableDiscovery: true,
		Inspector:        &stubInspector{healthy: true, port: 44444},
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()
	h.indexCascade("aaaaaaaa-1111-2222-3333-444444444444", "m1")
	handler := withTestHubAuth(h.WrapHandler(localMux))

	// 1. File reading via brain/<cascadeId>
	f1 := httptest.NewRecorder()
	handler.ServeHTTP(f1, httptest.NewRequest(http.MethodGet, "/api/v1/files/content?uri="+url.QueryEscape("file:///Users/m1/.gemini/antigravity/brain/aaaaaaaa-1111-2222-3333-444444444444/plan.md"), nil))
	if f1.Code != http.StatusOK || !strings.Contains(f1.Body.String(), "from-m1") {
		t.Fatalf("expected file routed via brain/<cid>, code=%d body=%s", f1.Code, f1.Body.String())
	}

	// 2. File reading via parallel fallback probe when missing locally
	f2 := httptest.NewRecorder()
	handler.ServeHTTP(f2, httptest.NewRequest(http.MethodGet, "/api/v1/files/content?uri="+url.QueryEscape("file:///Users/m1/only-on-m1.md"), nil))
	if f2.Code != http.StatusOK || !strings.Contains(f2.Body.String(), "from-m1") {
		t.Fatalf("expected fallback probe hit on M1, code=%d body=%s", f2.Code, f2.Body.String())
	}

	// 3. Cross-node SearchConversations merges & sorts
	sRec := httptest.NewRecorder()
	handler.ServeHTTP(sRec, httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SearchConversations", strings.NewReader(`{"query":"hit","limit":10}`)))
	var searchResp proxy.ConversationSearchResponse
	if err := json.Unmarshal(sRec.Body.Bytes(), &searchResp); err != nil || len(searchResp.Results) != 2 {
		t.Fatalf("expected 2 merged search hits, got %+v", searchResp.Results)
	}
	if searchResp.Results[0].CascadeID != "cid-search-m1" || searchResp.Results[0].WorkspaceName != "[m1] backend" {
		t.Fatalf("unexpected top search result: %+v", searchResp.Results[0])
	}

	// 4. Cross-node background tasks aggregation + log routing
	tRec := httptest.NewRecorder()
	handler.ServeHTTP(tRec, httptest.NewRequest(http.MethodGet, "/gateway/tasks/background", nil))
	if tRec.Code != http.StatusOK || !strings.Contains(tRec.Body.String(), "[m1] backend") {
		t.Fatalf("unexpected background tasks response: %d %s", tRec.Code, tRec.Body.String())
	}
	logRec := httptest.NewRecorder()
	handler.ServeHTTP(logRec, httptest.NewRequest(http.MethodPost, "/gateway/tasks/background/log", strings.NewReader(`{"taskId":"task-m1-9"}`)))
	if logRec.Code != http.StatusOK || !strings.Contains(logRec.Body.String(), "remote-log-tail") {
		t.Fatalf("expected background task log routed to M1, code=%d body=%s", logRec.Code, logRec.Body.String())
	}

	// 5. Permission preset broadcast to both Local and M1
	permRec := httptest.NewRecorder()
	handler.ServeHTTP(permRec, httptest.NewRequest(http.MethodPost, "/gateway/permissions", strings.NewReader(`{"mode":"turbo"}`)))
	if permRec.Code != http.StatusOK || localPermPreset != "turbo" || remotePermPreset != "turbo" {
		t.Fatalf("expected permissions synced to both local and M1, code=%d local=%q remote=%q", permRec.Code, localPermPreset, remotePermPreset)
	}

	// 6. Per-conversation permissions route exclusively to owning node (M1) without broadcasting locally
	var localCascadePermHit bool
	localMux.HandleFunc("/gateway/cascade/permissions", func(w http.ResponseWriter, r *http.Request) {
		localCascadePermHit = true
		writeJSON(w, http.StatusOK, map[string]any{"source": "local"})
	})
	cPermRec := httptest.NewRecorder()
	handler.ServeHTTP(cPermRec, httptest.NewRequest(http.MethodPost, "/gateway/cascade/permissions",
		strings.NewReader(`{"cascadeId":"aaaaaaaa-1111-2222-3333-444444444444","mode":"strict"}`)))
	if cPermRec.Code != http.StatusOK || !strings.Contains(cPermRec.Body.String(), `"source":"m1-remote"`) || localCascadePermHit {
		t.Fatalf("expected /gateway/cascade/permissions routed strictly to M1, code=%d localHit=%v body=%s", cPermRec.Code, localCascadePermHit, cPermRec.Body.String())
	}
}

func TestHeadlessHubMode(t *testing.T) {
	testutil.TempHome(t)

	m1 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/gateway/status":
			writeJSON(w, http.StatusOK, proxy.GatewayStatus{
				Status:      "connected",
				GatewayName: "M1",
				Summary:     &proxy.GatewaySummary{RunningCount: 1, TotalActive: 2},
			})
		case "/api/exa.language_server_pb.LanguageServerService/StartCascade":
			writeJSON(w, http.StatusOK, map[string]any{"cascadeId": "cid-headless-chat"})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer m1.Close()

	h, err := NewHub(Options{
		HubID:            "hub-nas",
		HubName:          "NAS-Hub",
		Headless:         true,
		DataDir:          t.TempDir(),
		StaticNodes:      []string{"m1=" + m1.URL},
		DisableDiscovery: true,
		Inspector:        &stubInspector{healthy: false},
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()
	h.ProbeAllNodes(context.Background())

	localMux := http.NewServeMux()
	localMux.HandleFunc("/readyz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	})
	handler := withTestHubAuth(h.WrapHandler(localMux))

	// /readyz returns 200 because M1 is healthy even though Hub has no local LS
	rRec := httptest.NewRecorder()
	handler.ServeHTTP(rRec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if rRec.Code != http.StatusOK {
		t.Fatalf("expected headless Hub /readyz 200, got %d: %s", rRec.Code, rRec.Body.String())
	}

	// /gateway/status reports connected
	sRec := httptest.NewRecorder()
	handler.ServeHTTP(sRec, httptest.NewRequest(http.MethodGet, "/gateway/status?summary=1", nil))
	var st proxy.GatewayStatus
	_ = json.Unmarshal(sRec.Body.Bytes(), &st)
	if st.Status != "connected" || st.Summary == nil || st.Summary.RunningCount != 1 {
		t.Fatalf("expected connected headless status, got %+v summary=%+v", st, st.Summary)
	}

	// Pure chat StartCascade on headless Hub routes to M1 and indexes the new cascadeId
	cRec := httptest.NewRecorder()
	handler.ServeHTTP(cRec, httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/StartCascade", strings.NewReader(`{}`)))
	if cRec.Code != http.StatusOK || !strings.Contains(cRec.Body.String(), "cid-headless-chat") {
		t.Fatalf("expected headless StartCascade routed to M1, code=%d body=%s", cRec.Code, cRec.Body.String())
	}
	if nid, ok := h.lookupCascadeNode("cid-headless-chat"); !ok || nid != "m1" {
		t.Fatalf("expected cid-headless-chat indexed to m1, got ok=%v nid=%q", ok, nid)
	}
}

func writeMaybeGzip(w http.ResponseWriter, r *http.Request, v any) {
	data, _ := json.Marshal(v)
	w.Header().Set("Content-Type", "application/json")
	if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		w.Header().Set("Content-Encoding", "gzip")
		gz := gzip.NewWriter(w)
		_, _ = gz.Write(data)
		_ = gz.Close()
		return
	}
	_, _ = w.Write(data)
}

func TestHubMachineCapabilities(t *testing.T) {
	testutil.TempHome(t)
	const header = "X-MGY-AI-Assist-Capabilities"
	for _, tc := range []struct {
		name                      string
		headless, missing, single bool
	}{
		{"broadcast", true, false, false}, {"legacy", true, true, false}, {"single", true, false, true}, {"local", false, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			nodes := []string{}
			for _, name := range []string{"one", "two"} {
				node := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if r.URL.Path == "/gateway/status" {
						writeJSON(w, 200, proxy.GatewayStatus{Status: "connected", GatewayName: name})
						return
					}
					if r.URL.Path != "/gateway/ai-assist/prefs" {
						http.NotFound(w, r)
						return
					}
					if r.Header.Get(header) != "client" {
						t.Error("request capability lost")
					}
					if !tc.missing || name == "two" {
						w.Header().Set(header, name)
					}
					if tc.missing && name == "two" {
						w.WriteHeader(503)
						return
					}
					writeJSON(w, 200, name)
				}))
				defer node.Close()
				nodes = append(nodes, name+"="+node.URL)
			}
			h, err := NewHub(Options{HubID: "caps", DataDir: t.TempDir(), Headless: tc.headless, StaticNodes: nodes, DisableDiscovery: true, Inspector: &stubInspector{healthy: true, port: 59001}})
			if err != nil {
				t.Fatal(err)
			}
			defer h.Stop()
			h.ProbeAllNodes(context.Background())
			body := `{"focusTranslateEnabled":true}`
			if tc.single {
				body = `{"translateEngineMode":"google_translate"}`
			}
			req := httptest.NewRequest("POST", "/gateway/ai-assist/prefs", strings.NewReader(body))
			req.Header.Set(header, "client")
			rec := httptest.NewRecorder()
			h.handleHubAIAssistPrefs(rec, req, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set(header, "local")
				writeJSON(w, 200, "local")
			}))
			var name string
			if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &name) != nil {
				t.Fatalf("%d: %s", rec.Code, rec.Body.String())
			}
			if !tc.headless && name != "local" {
				t.Fatal(name)
			}
			if tc.missing {
				name = ""
			}
			if rec.Header().Get(header) != name {
				t.Fatalf("headers %v, body %s", rec.Header(), rec.Body.String())
			}
		})
	}
}

func TestHub_AIAssistPrefsBroadcastAndWSAcceptLanguage(t *testing.T) {
	testutil.TempHome(t)

	var mu sync.Mutex
	var gotPrefsBody, gotPrefsAL, gotWSAL string
	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	remoteNode := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/gateway/status":
			writeJSON(w, http.StatusOK, proxy.GatewayStatus{Status: "connected", GatewayName: "Remote1"})
		case "/gateway/ai-assist/prefs":
			b, _ := io.ReadAll(r.Body)
			mu.Lock()
			gotPrefsBody = string(b)
			gotPrefsAL = r.Header.Get("Accept-Language")
			mu.Unlock()
			writeJSON(w, http.StatusOK, map[string]any{"ok": true, "resolvedLang": "fr-FR"})
		case "/gateway/stream":
			mu.Lock()
			gotWSAL = r.Header.Get("Accept-Language")
			mu.Unlock()
			conn, err := upgrader.Upgrade(w, r, nil)
			if err != nil {
				return
			}
			defer conn.Close()
			_ = conn.WriteMessage(websocket.TextMessage, []byte(`{"type":"noop"}`))
			time.Sleep(50 * time.Millisecond)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer remoteNode.Close()

	h, err := NewHub(Options{
		HubID:            "hub-locale-test",
		HubName:          "HubLocale",
		DataDir:          t.TempDir(),
		StaticNodes:      []string{"n1=" + remoteNode.URL},
		DisableDiscovery: true,
		Inspector:        &stubInspector{healthy: true, port: 59001},
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()
	h.ProbeAllNodes(context.Background())
	h.indexCascade("cid-ws-fr", "n1")

	localMux := http.NewServeMux()
	localMux.HandleFunc("/gateway/ai-assist/prefs", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "local": true})
	})
	handler := withTestHubAuth(h.WrapHandler(localMux))

	// 1. POST /gateway/ai-assist/prefs broadcasts to enabled remote nodes preserving Accept-Language
	req := httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/prefs", strings.NewReader(`{"titleTranslateEnabled":true}`))
	req.Header.Set("Accept-Language", "fr-FR,fr;q=0.9")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /gateway/ai-assist/prefs status=%d body=%s", rec.Code, rec.Body.String())
	}
	mu.Lock()
	pb, pal := gotPrefsBody, gotPrefsAL
	mu.Unlock()
	if !strings.Contains(pb, `"titleTranslateEnabled":true`) || pal != "fr-FR,fr;q=0.9" {
		t.Fatalf("remote node did not receive AI Assist broadcast with Accept-Language: body=%q al=%q", pb, pal)
	}

	// 2. WebSocket bridge forwards Accept-Language to remote node
	hubSrv := httptest.NewServer(handler)
	defer hubSrv.Close()
	wsURL := "ws" + strings.TrimPrefix(hubSrv.URL, "http") + "/gateway/stream?cascadeId=cid-ws-fr"
	hdr := http.Header{"Accept-Language": []string{"fr-FR,fr;q=0.9"}}
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, hdr)
	if err != nil {
		t.Fatalf("dial hub ws: %v", err)
	}
	_, _, _ = conn.ReadMessage()
	_ = conn.Close()
	mu.Lock()
	wsal := gotWSAL
	mu.Unlock()
	if wsal != "fr-FR,fr;q=0.9" {
		t.Fatalf("WS bridge did not forward Accept-Language: got %q", wsal)
	}
}

func TestNodePushRelaySender_FourLanguages(t *testing.T) {
	var got NodeEventPayload
	hubSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/hub/internal/event" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer hubSrv.Close()

	agent, err := NewNodeAgent(NodeAgentOptions{
		DataDir:          t.TempDir(),
		NodeName:         "Node-TW",
		HubURL:           hubSrv.URL,
		HubSecret:        "test-hub-secret",
		DisableDiscovery: true,
	})
	if err != nil {
		t.Fatalf("NewNodeAgent: %v", err)
	}
	agent.mu.Lock()
	agent.nodeToken = GenerateNodeToken()
	agent.mu.Unlock()

	sender := &nodePushRelaySender{agent: agent}
	err = sender.Send(context.Background(), notifier.PushPayload{
		CascadeID: "cid-4lang",
		Title:     "Task Complete",
		Body:      "Done",
		Localize: func(lang string) (string, string) {
			return i18n.T20For(lang, "任务完成", "任務完成", "Task Complete", "タスク完了", "Görev Tamamlandı", "Hoàn thành tác vụ", "작업 완료", "Tarefa concluída", "Задача выполнена", "Tarea completada", "Aufgabe abgeschlossen", "Tâche terminée", "Tugas selesai", "งานเสร็จสิ้น", "Attività completata", "Zadanie ukończone", "اكتملت المهمة", "Завдання виконано", "המשימה הושלמה", "Tugas Selesai"),
				i18n.T20For(lang, "请查看终端输出", "請檢視終端機輸出", "Check terminal output", "ターミナル出力を確認してください", "Terminal çıktısını kontrol edin", "Kiểm tra đầu ra terminal", "터미널 출력을 확인하세요", "Verifique a saída do terminal", "Проверьте вывод терминала", "Revisa la salida del terminal", "Terminalausgabe prüfen", "Vérifiez la sortie du terminal", "Periksa output terminal", "ตรวจสอบเอาต์พุตเทอร์มินัล", "Controlla l'output del terminale", "Sprawdź wyjście terminala", "تحقق من مخرجات الطرفية", "Перевірте вивід термінала", "בדקו את פלט המסוף", "Semak output terminal")
		},
	})
	if err != nil {
		t.Fatalf("nodePushRelaySender.Send failed: %v", err)
	}

	for _, wantLang := range []string{i18n.LangZh, i18n.LangZhHant, i18n.LangEn, i18n.LangJa, i18n.LangTr, i18n.LangVi, i18n.LangKo, i18n.LangPtBR, i18n.LangRu, i18n.LangEs, i18n.LangDe, i18n.LangFr, i18n.LangId, i18n.LangTh, i18n.LangIt, i18n.LangPl, i18n.LangAr, i18n.LangUk, i18n.LangHe, i18n.LangMs} {
		if _, ok := got.Localized[wantLang]; !ok {
			t.Fatalf("missing language %q in relayed event Localized map: %+v", wantLang, got.Localized)
		}
	}
	if pair := got.Localized[i18n.LangZhHant]; pair[0] != "任務完成" || pair[1] != "請檢視終端機輸出" {
		t.Fatalf("unexpected zh-Hant localized relay payload: %+v", pair)
	}
	if pair := got.Localized[i18n.LangTr]; pair[0] != "Görev Tamamlandı" || pair[1] != "Terminal çıktısını kontrol edin" {
		t.Fatalf("unexpected tr localized relay payload: %+v", pair)
	}
	if pair := got.Localized[i18n.LangVi]; pair[0] != "Hoàn thành tác vụ" || pair[1] != "Kiểm tra đầu ra terminal" {
		t.Fatalf("unexpected vi localized relay payload: %+v", pair)
	}
	if pair := got.Localized[i18n.LangKo]; pair[0] != "작업 완료" || pair[1] != "터미널 출력을 확인하세요" {
		t.Fatalf("unexpected ko localized relay payload: %+v", pair)
	}
	if pair := got.Localized[i18n.LangPtBR]; pair[0] != "Tarefa concluída" || pair[1] != "Verifique a saída do terminal" {
		t.Fatalf("unexpected pt-BR localized relay payload: %+v", pair)
	}
	if pair := got.Localized[i18n.LangRu]; pair[0] != "Задача выполнена" || pair[1] != "Проверьте вывод терминала" {
		t.Fatalf("unexpected ru localized relay payload: %+v", pair)
	}
	if pair := got.Localized[i18n.LangEs]; pair[0] != "Tarea completada" || pair[1] != "Revisa la salida del terminal" {
		t.Fatalf("unexpected es localized relay payload: %+v", pair)
	}
	if pair := got.Localized[i18n.LangDe]; pair[0] != "Aufgabe abgeschlossen" || pair[1] != "Terminalausgabe prüfen" {
		t.Fatalf("unexpected de localized relay payload: %+v", pair)
	}
	if pair := got.Localized[i18n.LangFr]; pair[0] != "Tâche terminée" || pair[1] != "Vérifiez la sortie du terminal" {
		t.Fatalf("unexpected fr localized relay payload: %+v", pair)
	}
	if pair := got.Localized[i18n.LangId]; pair[0] != "Tugas selesai" || pair[1] != "Periksa output terminal" {
		t.Fatalf("unexpected id localized relay payload: %+v", pair)
	}
	if pair := got.Localized[i18n.LangTh]; pair[0] != "งานเสร็จสิ้น" || pair[1] != "ตรวจสอบเอาต์พุตเทอร์มินัล" {
		t.Fatalf("unexpected th localized relay payload: %+v", pair)
	}
	if pair := got.Localized[i18n.LangIt]; pair[0] != "Attività completata" || pair[1] != "Controlla l'output del terminale" {
		t.Fatalf("unexpected it localized relay payload: %+v", pair)
	}
	if pair := got.Localized[i18n.LangPl]; pair[0] != "Zadanie ukończone" || pair[1] != "Sprawdź wyjście terminala" {
		t.Fatalf("unexpected pl localized relay payload: %+v", pair)
	}
	if pair := got.Localized[i18n.LangAr]; pair[0] != "اكتملت المهمة" || pair[1] != "تحقق من مخرجات الطرفية" {
		t.Fatalf("unexpected ar localized relay payload: %+v", pair)
	}
	if pair := got.Localized[i18n.LangUk]; pair[0] != "Завдання виконано" || pair[1] != "Перевірте вивід термінала" {
		t.Fatalf("unexpected uk localized relay payload: %+v", pair)
	}
	if pair := got.Localized[i18n.LangHe]; pair[0] != "המשימה הושלמה" || pair[1] != "בדקו את פלט המסוף" {
		t.Fatalf("unexpected he localized relay payload: %+v", pair)
	}
	if pair := got.Localized[i18n.LangMs]; pair[0] != "Tugas Selesai" || pair[1] != "Semak output terminal" {
		t.Fatalf("unexpected ms localized relay payload: %+v", pair)
	}
}

func TestHeadlessHubRoutesAIAssistTranslateToRemoteNode(t *testing.T) {
	testutil.TempHome(t)

	m1Token := DeriveNodeToken("cluster-sec", "m1")
	var remoteHits int32
	m1 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(HeaderHubToken) != m1Token {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/gateway/status":
			writeJSON(w, http.StatusOK, proxy.GatewayStatus{Status: "connected", GatewayName: "M1"})
		case "/gateway/ai-assist/translate":
			atomic.AddInt32(&remoteHits, 1)
			writeJSON(w, http.StatusOK, map[string]any{
				"targetLang":   "zh-Hans",
				"translations": map[string]string{"p0": "已转发至远端节点翻译"},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer m1.Close()

	var localHits int32
	localMux := http.NewServeMux()
	localMux.HandleFunc("/gateway/ai-assist/translate", func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&localHits, 1)
		writeJSON(w, http.StatusOK, map[string]any{"translations": map[string]string{}})
	})

	h, err := NewHub(Options{
		HubID:            "hub-headless",
		HubName:          "NAS-Hub",
		DataDir:          t.TempDir(),
		Secret:           "cluster-sec",
		Headless:         true,
		StaticNodes:      []string{"m1=" + m1.URL + "|" + m1Token},
		DisableDiscovery: true,
		ProbeTimeout:     250 * time.Millisecond,
		ListTimeout:      350 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()
	handler := withTestHubAuth(h.WrapHandler(localMux))

	req := httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/translate", strings.NewReader(`{"targetLang":"zh-Hans","items":[{"id":"p0","kind":"thought","text":"Hello world"}]}`))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 from remote node via headless hub, got %d body=%s", rec.Code, rec.Body.String())
	}
	if atomic.LoadInt32(&remoteHits) != 1 || atomic.LoadInt32(&localHits) != 0 {
		t.Fatalf("expected translate routed to remote node (remote=%d local=%d)", atomic.LoadInt32(&remoteHits), atomic.LoadInt32(&localHits))
	}
	if !strings.Contains(rec.Body.String(), "已转发至远端节点翻译") {
		t.Fatalf("unexpected translate response body: %s", rec.Body.String())
	}
}

func TestHubCascadeMissDoesNotMisrouteAndProbesHiddenSubagent(t *testing.T) {
	testutil.TempHome(t)

	var localDefaultHits atomic.Int32
	var remoteSubagentHits atomic.Int32
	m1 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories":
			// Hidden subagent "sub-m1-only" is intentionally absent (filtered by proxy).
			writeJSON(w, http.StatusOK, map[string]any{
				"trajectorySummaries": map[string]any{
					"parent-m1": map[string]any{"summary": "Parent on M1"},
				},
			})
		case "/api/exa.language_server_pb.LanguageServerService/GetCascadeTrajectory":
			var req struct {
				CascadeID string `json:"cascadeId"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			if req.CascadeID == "sub-m1-only" || req.CascadeID == "parent-m1" {
				writeJSON(w, http.StatusOK, map[string]any{"trajectory": map[string]any{"cascadeId": req.CascadeID}})
				return
			}
			writeJSONError(w, http.StatusNotFound, "not found")
		case "/gateway/cascade/messages":
			cid := r.URL.Query().Get("cascadeId")
			if cid == "sub-m1-only" {
				remoteSubagentHits.Add(1)
				writeJSON(w, http.StatusOK, map[string]any{"cascadeId": cid, "status": "IDLE"})
				return
			}
			if cid == "parent-m1" {
				writeJSON(w, http.StatusOK, map[string]any{
					"cascadeId":     "parent-m1",
					"subagents":     []map[string]any{{"conversationId": "sub-from-parent"}},
					"sideQuestions": []map[string]any{{"cascadeId": "side-from-parent"}},
					"swarm":         map[string]any{"coordinatorId": "swarm-coord-m1"},
				})
				return
			}
			writeJSONError(w, http.StatusNotFound, "not found")
		case "/gateway/swarm":
			writeJSON(w, http.StatusOK, map[string]any{
				"cascadeId":     "parent-m1",
				"coordinatorId": "swarm-coord-m1",
				"members":       []map[string]any{{"conversationId": "swarm-worker-m1"}},
			})
		default:
			writeJSONError(w, http.StatusNotFound, "not found")
		}
	}))
	defer m1.Close()

	localMux := http.NewServeMux()
	localMux.HandleFunc("/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"trajectorySummaries": map[string]any{}})
	})
	localMux.HandleFunc("/api/exa.language_server_pb.LanguageServerService/GetCascadeTrajectory", func(w http.ResponseWriter, r *http.Request) {
		writeJSONError(w, http.StatusNotFound, "not found")
	})
	localMux.HandleFunc("/gateway/btw/start", func(w http.ResponseWriter, r *http.Request) {
		localDefaultHits.Add(1)
		writeJSON(w, http.StatusOK, map[string]any{"cascadeId": "wrong-local"})
	})

	h, err := NewHub(Options{
		HubID:            "hub-miss",
		HubName:          "HubMac",
		DataDir:          t.TempDir(),
		StaticNodes:      []string{"m1=" + m1.URL},
		DisableDiscovery: true,
		Inspector:        &stubInspector{healthy: true, port: 44444},
		ListTimeout:      800 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()
	handler := withTestHubAuth(h.WrapHandler(localMux))

	// 1. Unknown parentCascadeId must return 404 and NEVER fall back to default local node.
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/gateway/btw/start", strings.NewReader(`{"parentCascadeId":"ghost-cid","question":"hi"}`)))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unknown cascadeId should return 404, got %d %s", rec.Code, rec.Body.String())
	}
	if localDefaultHits.Load() != 0 {
		t.Fatalf("unknown cascadeId must not hit default local node, hits=%d", localDefaultHits.Load())
	}

	// 2. Hidden subagent not in GetAllCascadeTrajectories is discovered via probeCascadeOwner and routed to m1.
	subRec := httptest.NewRecorder()
	handler.ServeHTTP(subRec, httptest.NewRequest(http.MethodGet, "/gateway/cascade/messages?cascadeId=sub-m1-only", nil))
	if subRec.Code != http.StatusOK || remoteSubagentHits.Load() != 1 {
		t.Fatalf("hidden subagent probe failed: code=%d hits=%d body=%s", subRec.Code, remoteSubagentHits.Load(), subRec.Body.String())
	}
	if nid, ok := h.lookupCascadeNode("sub-m1-only"); !ok || nid != "m1" {
		t.Fatalf("expected sub-m1-only indexed to m1, got (%q, %v)", nid, ok)
	}

	// 3. Parent /gateway/cascade/messages and /gateway/swarm responses passively index child IDs.
	h.indexCascade("parent-m1", "m1")
	msgRec := httptest.NewRecorder()
	handler.ServeHTTP(msgRec, httptest.NewRequest(http.MethodGet, "/gateway/cascade/messages?cascadeId=parent-m1", nil))
	if msgRec.Code != http.StatusOK {
		t.Fatalf("parent messages => %d %s", msgRec.Code, msgRec.Body.String())
	}
	swarmRec := httptest.NewRecorder()
	handler.ServeHTTP(swarmRec, httptest.NewRequest(http.MethodGet, "/gateway/swarm?cascadeId=parent-m1", nil))
	if swarmRec.Code != http.StatusOK {
		t.Fatalf("parent swarm => %d %s", swarmRec.Code, swarmRec.Body.String())
	}
	for _, wantCID := range []string{"sub-from-parent", "side-from-parent", "swarm-coord-m1", "swarm-worker-m1"} {
		if nid, ok := h.lookupCascadeNode(wantCID); !ok || nid != "m1" {
			t.Errorf("expected child %s indexed to m1, got (%q, %v)", wantCID, nid, ok)
		}
	}
}

func TestHubBtwRoutingAttachmentsAndLocalInspect(t *testing.T) {
	testutil.TempHome(t)

	var remoteAttUploaded atomic.Int32
	var remoteReplyBody map[string]any
	m1 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/attachments":
			remoteAttUploaded.Add(1)
			_, _ = io.ReadAll(r.Body)
			writeJSON(w, http.StatusOK, proxy.Attachment{
				ID:   "remote-att",
				Name: "notes.txt",
				Path: "/remote/m1/notes.txt",
			})
		case "/gateway/btw/reply":
			_ = json.NewDecoder(r.Body).Decode(&remoteReplyBody)
			writeJSON(w, http.StatusOK, map[string]any{"ok": true, "cascadeId": "side-m1"})
		case "/gateway/btw/promote":
			writeJSON(w, http.StatusOK, map[string]any{
				"ok":                    true,
				"cascadeId":             "promoted-m1-new",
				"promotedFromCascadeId": "side-m1",
				"parentCascadeId":       "parent-m1",
			})
		case "/gateway/btw/list":
			writeJSON(w, http.StatusOK, map[string]any{
				"parentCascadeId": "parent-m1",
				"items": []map[string]any{
					{"cascadeId": "hist-side-1"},
					{"cascadeId": "hist-side-2"},
				},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer m1.Close()

	localProxy := proxy.NewProxy(&stubInspector{healthy: false})
	defer localProxy.Shutdown()
	localMux := http.NewServeMux()
	localMux.HandleFunc("POST /api/v1/attachments", localProxy.HandleAttachmentUpload)
	localMux.HandleFunc("/gateway/btw/start", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "cascadeId": "local-side-new", "parentCascadeId": "parent-local"})
	})
	localMux.HandleFunc("/gateway/cascade/fork", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"cascadeId": "local-fork-new"})
	})

	h, err := NewHub(Options{
		HubID:            "hub-btw",
		HubName:          "HubMac",
		DataDir:          t.TempDir(),
		StaticNodes:      []string{"m1=" + m1.URL},
		DisableDiscovery: true,
		Inspector:        &stubInspector{healthy: true, port: 44444},
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()
	h.indexCascade("parent-m1", "m1")
	h.indexCascade("side-m1", "m1")
	h.indexCascade("parent-local", LocalNodeID)
	handler := withTestHubAuth(h.WrapHandler(localMux))

	// 1. Upload attachment to Hub inbox, then send /gateway/btw/reply to remote side-m1 -> must replicate!
	upReq := httptest.NewRequest(http.MethodPost, "/api/v1/attachments", strings.NewReader("btw reply attachment"))
	upReq.Header.Set("X-File-Name", "notes.txt")
	upRec := httptest.NewRecorder()
	handler.ServeHTTP(upRec, upReq)
	if upRec.Code != http.StatusOK {
		t.Fatalf("upload failed: %d %s", upRec.Code, upRec.Body.String())
	}
	var att proxy.Attachment
	if err := json.Unmarshal(upRec.Body.Bytes(), &att); err != nil || att.ID == "" {
		t.Fatalf("invalid upload resp: %s", upRec.Body.String())
	}

	replyPayload, _ := json.Marshal(map[string]any{
		"cascadeId":   "side-m1",
		"message":     "see " + att.Path,
		"attachments": []string{att.ID},
	})
	repRec := httptest.NewRecorder()
	handler.ServeHTTP(repRec, httptest.NewRequest(http.MethodPost, "/gateway/btw/reply", bytes.NewReader(replyPayload)))
	if repRec.Code != http.StatusOK {
		t.Fatalf("btw/reply failed: %d %s", repRec.Code, repRec.Body.String())
	}
	if remoteAttUploaded.Load() != 1 {
		t.Fatalf("expected attachment replicated for /gateway/btw/reply, count=%d", remoteAttUploaded.Load())
	}
	if msg, _ := remoteReplyBody["message"].(string); !strings.Contains(msg, "/remote/m1/notes.txt") {
		t.Fatalf("expected remote path rewrite in btw/reply message, got %q", msg)
	}

	// 2. /gateway/btw/list on remote m1 must index returned historical side questions.
	listRec := httptest.NewRecorder()
	handler.ServeHTTP(listRec, httptest.NewRequest(http.MethodGet, "/gateway/btw/list?cascadeId=parent-m1", nil))
	if listRec.Code != http.StatusOK {
		t.Fatalf("btw/list failed: %d %s", listRec.Code, listRec.Body.String())
	}
	for _, sid := range []string{"hist-side-1", "hist-side-2"} {
		if nid, ok := h.lookupCascadeNode(sid); !ok || nid != "m1" {
			t.Errorf("expected %s indexed to m1 from btw/list, got (%q, %v)", sid, nid, ok)
		}
	}

	// 3. Local /gateway/btw/start and /gateway/cascade/fork (!useRemote) must still inspect and index new cascadeId!
	localStartRec := httptest.NewRecorder()
	handler.ServeHTTP(localStartRec, httptest.NewRequest(http.MethodPost, "/gateway/btw/start", strings.NewReader(`{"parentCascadeId":"parent-local","question":"local q"}`)))
	if localStartRec.Code != http.StatusOK {
		t.Fatalf("local btw/start failed: %d %s", localStartRec.Code, localStartRec.Body.String())
	}
	if nid, ok := h.lookupCascadeNode("local-side-new"); !ok || nid != LocalNodeID {
		t.Fatalf("expected local-side-new indexed to local, got (%q, %v)", nid, ok)
	}

	localForkRec := httptest.NewRecorder()
	handler.ServeHTTP(localForkRec, httptest.NewRequest(http.MethodPost, "/gateway/cascade/fork", strings.NewReader(`{"cascadeId":"parent-local"}`)))
	if localForkRec.Code != http.StatusOK {
		t.Fatalf("local fork failed: %d %s", localForkRec.Code, localForkRec.Body.String())
	}
	if nid, ok := h.lookupCascadeNode("local-fork-new"); !ok || nid != LocalNodeID {
		t.Fatalf("expected local-fork-new indexed to local, got (%q, %v)", nid, ok)
	}

	// 4. Remote /gateway/btw/promote must route to m1, index the new standalone cascade, and evict the old side cascade.
	promoteRec := httptest.NewRecorder()
	handler.ServeHTTP(promoteRec, httptest.NewRequest(http.MethodPost, "/gateway/btw/promote", strings.NewReader(`{"cascadeId":"side-m1","parentCascadeId":"parent-m1"}`)))
	if promoteRec.Code != http.StatusOK {
		t.Fatalf("remote btw/promote failed: %d %s", promoteRec.Code, promoteRec.Body.String())
	}
	if nid, ok := h.lookupCascadeNode("promoted-m1-new"); !ok || nid != "m1" {
		t.Fatalf("expected promoted-m1-new indexed to m1, got (%q, %v)", nid, ok)
	}
	if _, stillIndexed := h.lookupCascadeNode("side-m1"); stillIndexed {
		t.Fatalf("expected side-m1 evicted from hub index after /gateway/btw/promote")
	}
}

func TestHubSlashCommandsScopedAndAggregated(t *testing.T) {
	testutil.TempHome(t)

	m1 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/gateway/slash-commands" {
			writeJSON(w, http.StatusOK, proxy.SlashCommandsResponse{
				Commands: []proxy.SlashCommandOption{
					{Name: "plan", Title: "plan", Kind: "system", UsageCount: 2},
					{Name: "m1-only-skill", Title: "M1 Skill", Kind: "skill", DefinitionPath: "/m1/SKILL.md", UsageCount: 1},
				},
			})
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer m1.Close()

	localMux := http.NewServeMux()
	localMux.HandleFunc("/gateway/slash-commands", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, proxy.SlashCommandsResponse{
			Commands: []proxy.SlashCommandOption{
				{Name: "plan", Title: "plan", Kind: "system", UsageCount: 3},
				{Name: "local-only-skill", Title: "Local Skill", Kind: "skill", DefinitionPath: "/local/SKILL.md", UsageCount: 4},
			},
		})
	})

	h, err := NewHub(Options{
		HubID:            "hub-slash",
		HubName:          "HubMac",
		DataDir:          t.TempDir(),
		StaticNodes:      []string{"m1=" + m1.URL},
		DisableDiscovery: true,
		Inspector:        &stubInspector{healthy: true, port: 44444},
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()
	h.indexCascade("cid-m1", "m1")
	h.indexCascade("cid-local", LocalNodeID)
	handler := withTestHubAuth(h.WrapHandler(localMux))

	fetchNames := func(method, urlStr, body string) map[string]proxy.SlashCommandOption {
		t.Helper()
		var rdr io.Reader
		if body != "" {
			rdr = strings.NewReader(body)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(method, urlStr, rdr))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s %s => %d %s", method, urlStr, rec.Code, rec.Body.String())
		}
		var res proxy.SlashCommandsResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
			t.Fatalf("decode %s: %v", urlStr, err)
		}
		out := make(map[string]proxy.SlashCommandOption, len(res.Commands))
		for _, c := range res.Commands {
			out[c.Name] = c
		}
		return out
	}

	// 1. Scoped to m1 via query -> ONLY m1 commands (no local-only-skill).
	m1Cmds := fetchNames(http.MethodGet, "/gateway/slash-commands?cascadeId=cid-m1", "")
	if _, ok := m1Cmds["m1-only-skill"]; !ok {
		t.Fatalf("expected m1-only-skill for cid-m1, got %+v", m1Cmds)
	}
	if _, leaked := m1Cmds["local-only-skill"]; leaked {
		t.Fatalf("local-only-skill must not leak into cid-m1 menu: %+v", m1Cmds)
	}

	// 2. Scoped to local via POST JSON body -> ONLY local commands (no m1-only-skill).
	localCmds := fetchNames(http.MethodPost, "/gateway/slash-commands", `{"cascadeId":"cid-local"}`)
	if _, ok := localCmds["local-only-skill"]; !ok {
		t.Fatalf("expected local-only-skill for cid-local, got %+v", localCmds)
	}
	if _, leaked := localCmds["m1-only-skill"]; leaked {
		t.Fatalf("m1-only-skill must not leak into cid-local menu: %+v", localCmds)
	}

	// 3. Unscoped -> union of local + m1 with summed usage counts.
	allCmds := fetchNames(http.MethodGet, "/gateway/slash-commands", "")
	if _, ok := allCmds["m1-only-skill"]; !ok {
		t.Fatalf("unscoped slash-commands missing m1-only-skill: %+v", allCmds)
	}
	if _, ok := allCmds["local-only-skill"]; !ok {
		t.Fatalf("unscoped slash-commands missing local-only-skill: %+v", allCmds)
	}
	if allCmds["plan"].UsageCount != 5 {
		t.Errorf("expected summed plan usageCount=5, got %d", allCmds["plan"].UsageCount)
	}
}

func TestHubSlashCommandsPreservesNodeNativeScopeParams(t *testing.T) {
	testutil.TempHome(t)

	var mu sync.Mutex
	var m1Queries []string
	var m1Bodies []map[string]any
	var m1SkillHits int
	var localBodies []map[string]any

	m1 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/gateway/slash-commands":
			mu.Lock()
			m1Queries = append(m1Queries, r.URL.RawQuery)
			if r.Method == http.MethodPost {
				var body map[string]any
				_ = json.NewDecoder(r.Body).Decode(&body)
				m1Bodies = append(m1Bodies, body)
			}
			mu.Unlock()
			writeJSON(w, http.StatusOK, proxy.SlashCommandsResponse{
				Commands: []proxy.SlashCommandOption{
					{Name: "m1-ws-skill", Title: "M1 WS Skill", Kind: "skill"},
				},
			})
		case "/api/exa.language_server_pb.LanguageServerService/GetAllSkills":
			mu.Lock()
			m1SkillHits++
			mu.Unlock()
			writeJSON(w, http.StatusOK, map[string]any{"skills": []any{}})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer m1.Close()

	localMux := http.NewServeMux()
	localMux.HandleFunc("/gateway/slash-commands", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		localBodies = append(localBodies, body)
		mu.Unlock()
		writeJSON(w, http.StatusOK, proxy.SlashCommandsResponse{
			Commands: []proxy.SlashCommandOption{
				{Name: "local-ws-skill", Title: "Local WS Skill", Kind: "skill"},
			},
		})
	})

	h, err := NewHub(Options{
		HubID:            "hub-slash-scope",
		HubName:          "HubMac",
		DataDir:          t.TempDir(),
		StaticNodes:      []string{"m1=" + m1.URL},
		DisableDiscovery: true,
		Inspector:        &stubInspector{healthy: true, port: 44444},
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()
	h.indexCascade("cid-m1", "m1")
	handler := withTestHubAuth(h.WrapHandler(localMux))

	// 1. POST to remote node m1 carrying cascadeId, Hub-encoded projectId, Hub-hinted workspaceUri, and refresh=1.
	encodedPID := EncodeNodeProjectID("m1", "proj-42")
	hintedWS := "file:///Users/remote/app?mgy_node=m1"
	postBody, _ := json.Marshal(map[string]any{
		"cascadeId":    "cid-m1",
		"projectId":    encodedPID,
		"workspaceUri": hintedWS,
	})
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/gateway/slash-commands?refresh=1", bytes.NewReader(postBody)))
	if rec.Code != http.StatusOK {
		t.Fatalf("POST remote slash-commands => %d %s", rec.Code, rec.Body.String())
	}

	// 2. GET to remote node m1 with cascadeId + hinted workspaceUri.
	rec2 := httptest.NewRecorder()
	handler.ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, "/gateway/slash-commands?cascadeId=cid-m1&workspaceUri="+url.QueryEscape(hintedWS), nil))
	if rec2.Code != http.StatusOK {
		t.Fatalf("GET remote slash-commands => %d %s", rec2.Code, rec2.Body.String())
	}

	// 3. POST to local node with Hub-encoded projectId strips local| prefix before hitting local proxy.
	localBody, _ := json.Marshal(map[string]any{
		"projectId":    EncodeNodeProjectID(LocalNodeID, "local-proj-7"),
		"workspaceUri": "file:///Users/local/app?mgy_node=" + LocalNodeID,
	})
	rec3 := httptest.NewRecorder()
	handler.ServeHTTP(rec3, httptest.NewRequest(http.MethodPost, "/gateway/slash-commands", bytes.NewReader(localBody)))
	if rec3.Code != http.StatusOK {
		t.Fatalf("POST local slash-commands => %d %s", rec3.Code, rec3.Body.String())
	}

	// 4. POST /api/.../GetAllSkills with X-Mgy-Cascade-Id routes to m1.
	req4 := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllSkills", strings.NewReader(`{}`))
	req4.Header.Set("Content-Type", "application/json")
	req4.Header.Set("X-Mgy-Cascade-Id", "cid-m1")
	rec4 := httptest.NewRecorder()
	handler.ServeHTTP(rec4, req4)
	if rec4.Code != http.StatusOK {
		t.Fatalf("POST GetAllSkills via X-Mgy-Cascade-Id => %d %s", rec4.Code, rec4.Body.String())
	}

	mu.Lock()
	defer mu.Unlock()
	if len(m1Bodies) != 1 {
		t.Fatalf("expected 1 POST to m1, got %d", len(m1Bodies))
	}
	if m1Bodies[0]["cascadeId"] != "cid-m1" || m1Bodies[0]["projectId"] != "proj-42" || m1Bodies[0]["workspaceUri"] != "file:///Users/remote/app" {
		t.Fatalf("m1 POST body lost/uncleaned scope params: %+v", m1Bodies[0])
	}
	if len(m1Queries) != 2 || m1Queries[0] != "refresh=1" {
		t.Fatalf("unexpected m1 queries: %+v", m1Queries)
	}
	getQ, _ := url.ParseQuery(m1Queries[1])
	if getQ.Get("cascadeId") != "cid-m1" || getQ.Get("workspaceUris") != "file:///Users/remote/app" {
		t.Fatalf("m1 GET query lost/uncleaned scope params: %q", m1Queries[1])
	}
	if len(localBodies) != 1 || localBodies[0]["projectId"] != "local-proj-7" || localBodies[0]["workspaceUri"] != "file:///Users/local/app" {
		t.Fatalf("local POST body did not strip Hub prefixes: %+v", localBodies)
	}
	if m1SkillHits != 1 {
		t.Fatalf("expected GetAllSkills with X-Mgy-Cascade-Id to route to m1, hits=%d", m1SkillHits)
	}
}

func TestHubForwardInspectedResponseOver8MiBIntact(t *testing.T) {
	testutil.TempHome(t)

	// Build a valid JSON response strictly larger than the 8 MiB passive inspection cap.
	bigBlob := strings.Repeat("A", (8<<20)+256*1024)
	payload, err := json.Marshal(map[string]any{
		"cascadeId": "cid-huge",
		"blob":      bigBlob,
		"tail":      "end-sentinel",
	})
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	if len(payload) <= 8<<20 {
		t.Fatalf("expected payload > 8 MiB, got %d", len(payload))
	}

	m1 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/gateway/cascade/messages" {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(payload)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer m1.Close()

	h, err := NewHub(Options{
		HubID:            "hub-big-resp",
		HubName:          "HubMac",
		DataDir:          t.TempDir(),
		StaticNodes:      []string{"m1=" + m1.URL},
		DisableDiscovery: true,
		Inspector:        &stubInspector{healthy: true, port: 44444},
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()
	h.indexCascade("cid-huge", "m1")

	handler := withTestHubAuth(h.WrapHandler(http.NotFoundHandler()))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/gateway/cascade/messages?cascadeId=cid-huge", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if rec.Body.Len() != len(payload) {
		t.Fatalf("response truncated: got %d bytes, want %d bytes", rec.Body.Len(), len(payload))
	}
	if gotCL := rec.Header().Get("Content-Length"); gotCL != "" && gotCL != strconv.Itoa(len(payload)) {
		t.Fatalf("unexpected Content-Length header %q, want %d", gotCL, len(payload))
	}
	var decoded struct {
		CascadeID string `json:"cascadeId"`
		Tail      string `json:"tail"`
		Blob      string `json:"blob"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &decoded); err != nil {
		t.Fatalf("large response was not valid JSON: %v", err)
	}
	if decoded.CascadeID != "cid-huge" || decoded.Tail != "end-sentinel" || len(decoded.Blob) != len(bigBlob) {
		t.Fatalf("decoded payload mismatch: cid=%q tail=%q blobLen=%d", decoded.CascadeID, decoded.Tail, len(decoded.Blob))
	}
}

func TestHubDiagnosticsLogsPinnedLocallyWithOptionalNodeOverride(t *testing.T) {
	testutil.TempHome(t)

	m1 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/gateway/diagnostics/logs" {
			writeJSON(w, http.StatusOK, map[string]any{
				"gateway_name": "RemoteM1",
				"lines":        []string{"remote-log-line"},
			})
			return
		}
		if r.URL.Path == "/gateway/status" {
			writeJSON(w, http.StatusOK, proxy.GatewayStatus{Status: "connected", GatewayName: "RemoteM1"})
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer m1.Close()

	localMux := http.NewServeMux()
	localMux.HandleFunc("/gateway/diagnostics/logs", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"gateway_name": "HeadlessHub",
			"lines":        []string{"hub-local-log-line"},
		})
	})
	localMux.HandleFunc("/gateway/diagnostics/client-reports", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":           true,
			"gateway_name": "HeadlessHub",
		})
	})

	h, err := NewHub(Options{
		HubID:            "hub-diag",
		HubName:          "HeadlessHub",
		Headless:         true,
		DataDir:          t.TempDir(),
		StaticNodes:      []string{"m1=" + m1.URL},
		DisableDiscovery: true,
		Inspector:        &stubInspector{healthy: false},
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()
	handler := withTestHubAuth(h.WrapHandler(localMux))

	// 1. Default request in headless Hub mode MUST stay on local Hub (not routed to m1).
	recLocal := httptest.NewRecorder()
	handler.ServeHTTP(recLocal, httptest.NewRequest(http.MethodGet, "/gateway/diagnostics/logs?lines=50", nil))
	if recLocal.Code != http.StatusOK {
		t.Fatalf("local diagnostics logs failed: %d %s", recLocal.Code, recLocal.Body.String())
	}
	if !strings.Contains(recLocal.Body.String(), `"HeadlessHub"`) || strings.Contains(recLocal.Body.String(), `"RemoteM1"`) {
		t.Fatalf("expected Hub local diagnostics logs, got: %s", recLocal.Body.String())
	}

	// 2. Explicit ?node=m1 forwards to remote node m1.
	recRemote := httptest.NewRecorder()
	handler.ServeHTTP(recRemote, httptest.NewRequest(http.MethodGet, "/gateway/diagnostics/logs?node=m1", nil))
	if recRemote.Code != http.StatusOK {
		t.Fatalf("remote diagnostics logs failed: %d %s", recRemote.Code, recRemote.Body.String())
	}
	if !strings.Contains(recRemote.Body.String(), `"RemoteM1"`) {
		t.Fatalf("expected remote node logs for ?node=m1, got: %s", recRemote.Body.String())
	}

	// 3. Explicit unknown node returns 503 instead of silently falling back.
	recMissing := httptest.NewRecorder()
	handler.ServeHTTP(recMissing, httptest.NewRequest(http.MethodGet, "/gateway/diagnostics/logs?node=missing-node", nil))
	if recMissing.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 for unknown ?node=, got %d %s", recMissing.Code, recMissing.Body.String())
	}

	// 4. POST /gateway/diagnostics/client-reports stays pinned to local Hub by default.
	recClientRep := httptest.NewRecorder()
	handler.ServeHTTP(recClientRep, httptest.NewRequest(http.MethodPost, "/gateway/diagnostics/client-reports", strings.NewReader(`{"id":"r1","platform":"iOS","kind":"crash","summary":"boom"}`)))
	if recClientRep.Code != http.StatusOK || !strings.Contains(recClientRep.Body.String(), `"HeadlessHub"`) {
		t.Fatalf("expected client-reports pinned to Hub local, got %d %s", recClientRep.Code, recClientRep.Body.String())
	}
}

func TestHubForwardSendUserCascadeMessageUsesStreamClient(t *testing.T) {
	testutil.TempHome(t)

	m1 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/SendUserCascadeMessage") {
			// Exceeds the tightened rpcClient timeout below to prove Hub uses streamClient.
			time.Sleep(80 * time.Millisecond)
			writeJSON(w, http.StatusOK, map[string]any{})
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer m1.Close()

	h, err := NewHub(Options{
		HubID:            "hub-slow-send",
		HubName:          "HubMac",
		DataDir:          t.TempDir(),
		StaticNodes:      []string{"m1=" + m1.URL},
		DisableDiscovery: true,
		Inspector:        &stubInspector{healthy: true},
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()
	h.rpcClient.Timeout = 30 * time.Millisecond
	h.indexCascade("cid-remote-slow-video", "m1")

	handler := withTestHubAuth(h.WrapHandler(http.NewServeMux()))
	req := httptest.NewRequest(
		http.MethodPost,
		"/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
		strings.NewReader(`{"cascadeId":"cid-remote-slow-video","items":[{"text":"slow video"}]}`),
	)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected slow remote SendUserCascadeMessage to bypass 30s rpcClient cap, got HTTP %d: %s", rec.Code, rec.Body.String())
	}
}

func TestHubSplitBrain_QueueMode_AggregatedMute_CloudDraft_AndConvOrderEvent(t *testing.T) {
	testutil.TempHome(t)
	t.Setenv("MULTIGRAVITY_DATA_DIR", t.TempDir())

	var remoteQueueMode atomic.Value
	remoteQueueMode.Store("merge")
	var remoteSendCalled atomic.Int32

	m1 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/gateway/queue-mode" && r.Method == http.MethodGet:
			writeJSON(w, http.StatusOK, map[string]any{
				"source":    "m1",
				"cascadeId": r.URL.Query().Get("cascadeId"),
				"mode":      remoteQueueMode.Load().(string),
			})
		case r.URL.Path == "/gateway/queue-mode" && (r.Method == http.MethodPut || r.Method == http.MethodPost):
			var req struct {
				CascadeID string `json:"cascadeId"`
				Mode      string `json:"mode"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			remoteQueueMode.Store(req.Mode)
			writeJSON(w, http.StatusOK, map[string]any{
				"ok":        true,
				"source":    "m1",
				"cascadeId": req.CascadeID,
				"mode":      req.Mode,
			})
		case r.URL.Path == "/gateway/cascade/mute" && r.Method == http.MethodGet:
			writeJSON(w, http.StatusOK, map[string]any{
				"ok":       true,
				"mutedIds": []string{"cid-remote-1", "cid-shared"},
			})
		case strings.HasSuffix(r.URL.Path, "/SendUserCascadeMessage"):
			remoteSendCalled.Add(1)
			writeJSON(w, http.StatusOK, map[string]any{})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer m1.Close()

	localMux := http.NewServeMux()
	localMux.HandleFunc("/gateway/queue-mode", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"source":    "local",
			"cascadeId": r.URL.Query().Get("cascadeId"),
			"mode":      "merge",
		})
	})
	localMux.HandleFunc("/gateway/cascade/mute", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":       true,
			"mutedIds": []string{"cid-local-1", "cid-shared"},
		})
	})

	h, err := NewHub(Options{
		HubID:            "hub-split-brain",
		HubName:          "HubMac",
		DataDir:          t.TempDir(),
		StaticNodes:      []string{"m1=" + m1.URL},
		DisableDiscovery: true,
		Inspector:        &stubInspector{healthy: true},
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()
	h.indexCascade("cid-remote-1", "m1")

	handler := withTestHubAuth(h.WrapHandler(localMux))

	// 1. Unscoped GET /gateway/queue-mode stays local on Hub.
	recGlobal := httptest.NewRecorder()
	handler.ServeHTTP(recGlobal, httptest.NewRequest(http.MethodGet, "/gateway/queue-mode", nil))
	if recGlobal.Code != http.StatusOK || !strings.Contains(recGlobal.Body.String(), `"source":"local"`) {
		t.Fatalf("expected unscoped queue-mode on local hub, got %d %s", recGlobal.Code, recGlobal.Body.String())
	}

	// 2. Cascade-scoped PUT & GET /gateway/queue-mode route to remote owner m1.
	putReq := httptest.NewRequest(http.MethodPut, "/gateway/queue-mode", strings.NewReader(`{"cascadeId":"cid-remote-1","mode":"sequential"}`))
	putReq.Header.Set("Content-Type", "application/json")
	recPut := httptest.NewRecorder()
	handler.ServeHTTP(recPut, putReq)
	if recPut.Code != http.StatusOK || !strings.Contains(recPut.Body.String(), `"source":"m1"`) {
		t.Fatalf("expected cascade-scoped PUT queue-mode on m1, got %d %s", recPut.Code, recPut.Body.String())
	}

	recGetRemote := httptest.NewRecorder()
	handler.ServeHTTP(recGetRemote, httptest.NewRequest(http.MethodGet, "/gateway/queue-mode?cascadeId=cid-remote-1", nil))
	if recGetRemote.Code != http.StatusOK || !strings.Contains(recGetRemote.Body.String(), `"sequential"`) || !strings.Contains(recGetRemote.Body.String(), `"source":"m1"`) {
		t.Fatalf("expected cascade-scoped GET queue-mode from m1, got %d %s", recGetRemote.Code, recGetRemote.Body.String())
	}

	// 3. GET /gateway/cascade/mute aggregates & deduplicates across local + remote nodes.
	recMute := httptest.NewRecorder()
	handler.ServeHTTP(recMute, httptest.NewRequest(http.MethodGet, "/gateway/cascade/mute", nil))
	if recMute.Code != http.StatusOK {
		t.Fatalf("aggregated mute failed: %d %s", recMute.Code, recMute.Body.String())
	}
	var muteResp struct {
		OK       bool     `json:"ok"`
		MutedIDs []string `json:"mutedIds"`
	}
	if err := json.Unmarshal(recMute.Body.Bytes(), &muteResp); err != nil {
		t.Fatalf("decode aggregated mute: %v", err)
	}
	if !muteResp.OK || strings.Join(muteResp.MutedIDs, ",") != "cid-local-1,cid-remote-1,cid-shared" {
		t.Fatalf("unexpected aggregated mutedIds: %+v", muteResp)
	}

	// 4. Remote SendUserCascadeMessage with missing/stale useCloudDraft returns 409 draft_stale directly from Hub.
	staleReq := httptest.NewRequest(
		http.MethodPost,
		"/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
		strings.NewReader(`{"cascadeId":"cid-remote-1","useCloudDraft":true,"draftScopeKey":"conv:cid-remote-1"}`),
	)
	staleReq.Header.Set("Content-Type", "application/json")
	recStale := httptest.NewRecorder()
	handler.ServeHTTP(recStale, staleReq)
	if recStale.Code != http.StatusConflict || !strings.Contains(recStale.Body.String(), `"draft_stale"`) {
		t.Fatalf("expected 409 draft_stale on missing cloud draft, got %d %s", recStale.Code, recStale.Body.String())
	}
	if remoteSendCalled.Load() != 0 {
		t.Fatalf("expected stale cloud draft not to forward to remote node")
	}

	// 5. BroadcastConversationOrderChanged delivers conversation_order_changed over Hub /gateway/events WS.
	evSrv := httptest.NewServer(handler)
	defer evSrv.Close()
	wsURL := "ws" + strings.TrimPrefix(evSrv.URL, "http") + "/gateway/events"
	wsConn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial hub events ws: %v", err)
	}
	defer wsConn.Close()

	// Consume initial hello frame
	_ = wsConn.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, _, err := wsConn.ReadMessage(); err != nil {
		t.Fatalf("read hello frame: %v", err)
	}

	wantTS := int64(1799999999000)
	h.BroadcastConversationOrderChanged(wantTS)

	_ = wsConn.SetReadDeadline(time.Now().Add(2 * time.Second))
	var gotOrder hubEventsFrame
	for {
		_, msg, err := wsConn.ReadMessage()
		if err != nil {
			t.Fatalf("read conversation_order_changed frame: %v", err)
		}
		if json.Unmarshal(msg, &gotOrder) == nil && gotOrder.Type == "conversation_order_changed" {
			break
		}
	}
	if gotOrder.TS != wantTS || gotOrder.OrderRev == 0 {
		t.Fatalf("unexpected conversation_order_changed frame: %+v", gotOrder)
	}
}

func TestHub_EventsHelloWatermarksAndDeviceRevocationDisconnect(t *testing.T) {
	testutil.TempHome(t)
	dataDir := t.TempDir()
	h, err := NewHub(Options{
		HubName:          "TestHubWatermarks",
		Headless:         true,
		DataDir:          dataDir,
		Secret:           "test-secret",
		DisableDiscovery: true,
		DeviceIDResolver: func(r *http.Request) string {
			return r.Header.Get("X-Test-Device-ID")
		},
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()

	// Bump roaming order & draft watermarks before client connects.
	h.BroadcastConversationOrderChanged(1800000000000)
	h.BroadcastDraftEvent(proxy.DraftChangeEvent{ScopeKey: "conv:c1", GlobalRev: 5})

	ts := httptest.NewServer(http.HandlerFunc(h.HandleEvents))
	defer ts.Close()
	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/gateway/events?sinceRev=0"

	hdrA := http.Header{"X-Test-Device-ID": []string{"dev-a"}}
	connA, _, err := websocket.DefaultDialer.Dial(wsURL, hdrA)
	if err != nil {
		t.Fatalf("dial dev-a: %v", err)
	}
	defer connA.Close()

	_ = connA.SetReadDeadline(time.Now().Add(2 * time.Second))
	var hello hubEventsFrame
	if err := connA.ReadJSON(&hello); err != nil {
		t.Fatalf("read hello: %v", err)
	}
	if hello.Type != "hello" || !hello.Unchanged {
		t.Fatalf("expected unchanged hello, got %+v", hello)
	}
	if hello.OrderRev < 1 || hello.DraftsRev != 5 {
		t.Fatalf("expected hello watermarks orderRev>=1 draftsRev=5, got %+v", hello)
	}

	hdrB := http.Header{"X-Test-Device-ID": []string{"dev-b"}}
	connB, _, err := websocket.DefaultDialer.Dial(wsURL, hdrB)
	if err != nil {
		t.Fatalf("dial dev-b: %v", err)
	}
	defer connB.Close()
	_ = connB.SetReadDeadline(time.Now().Add(2 * time.Second))
	var helloB hubEventsFrame
	if err := connB.ReadJSON(&helloB); err != nil {
		t.Fatalf("read helloB: %v", err)
	}

	if closed := h.DisconnectDevice("dev-a"); closed != 1 {
		t.Fatalf("expected DisconnectDevice(dev-a) to close 1 conn, got %d", closed)
	}
	_ = connA.SetReadDeadline(time.Now().Add(1 * time.Second))
	if _, _, err := connA.ReadMessage(); err == nil {
		t.Fatal("expected dev-a WS to be closed after revocation")
	}

	// dev-b must still receive live updates.
	h.BumpEvents()
	_ = connB.SetReadDeadline(time.Now().Add(2 * time.Second))
	var frameB hubEventsFrame
	if err := connB.ReadJSON(&frameB); err != nil || frameB.Type != "changed" {
		t.Fatalf("expected dev-b to remain connected and receive changed frame, err=%v frame=%+v", err, frameB)
	}
}

func TestHub_RemoteDraftCompactSuppressionSentFingerprintAndInFlightLock(t *testing.T) {
	tmp := testutil.TempHome(t)
	t.Setenv("MULTIGRAVITY_DATA_DIR", tmp)
	t.Setenv("MGY_INBOX_DIR", filepath.Join(tmp, "Inbox"))

	const remoteCID = "cid-hub-draft-1"
	const scope = "conv:" + remoteCID
	upstreamStarted := make(chan struct{})
	releaseUpstream := make(chan struct{})
	var cloudCalls atomic.Int32

	remoteSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/gateway/status":
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "connected", "os": "linux"})
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"trajectorySummaries": map[string]any{
					remoteCID: map[string]any{"summary": "Remote Draft Test"},
				},
			})
		case strings.HasSuffix(r.URL.Path, "/SendUserCascadeMessage"):
			raw, _ := io.ReadAll(r.Body)
			if strings.Contains(string(raw), "hub remote cloud message") {
				if cloudCalls.Add(1) == 1 {
					close(upstreamStarted)
					<-releaseUpstream
				}
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{}`))
		default:
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	defer remoteSrv.Close()

	localProxy := proxy.NewProxy(&stubInspector{healthy: false})
	defer localProxy.Shutdown()
	localMux := http.NewServeMux()
	localMux.HandleFunc("/gateway/drafts", localProxy.HandleDrafts)

	h, err := NewHub(Options{
		HubID:            "hub-draft-locks",
		HubName:          "TestHubDraftLocks",
		Headless:         true,
		DataDir:          tmp,
		StaticNodes:      []string{"m1=" + remoteSrv.URL},
		DisableDiscovery: true,
		Inspector:        &stubInspector{healthy: true},
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()
	h.indexCascade(remoteCID, "m1")

	handler := withTestHubAuth(h.WrapHandler(localMux))

	// 1. Remote /compact on a clean conv:* must NOT create a phantom sent tombstone on Hub.
	compactReq := httptest.NewRequest(
		http.MethodPost,
		"/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
		strings.NewReader(`{"cascadeId":"`+remoteCID+`","items":[{"text":"/compact"}]}`),
	)
	compactReq.Header.Set("Content-Type", "application/json")
	compactRec := httptest.NewRecorder()
	handler.ServeHTTP(compactRec, compactReq)
	if compactRec.Code != http.StatusOK {
		t.Fatalf("remote /compact failed: %d %s", compactRec.Code, compactRec.Body.String())
	}

	getAfterCompact := httptest.NewRecorder()
	handler.ServeHTTP(getAfterCompact, httptest.NewRequest(http.MethodGet, "/gateway/drafts?scopeKey="+scope, nil))
	if getAfterCompact.Code != http.StatusOK {
		t.Fatalf("GET drafts failed: %d %s", getAfterCompact.Code, getAfterCompact.Body.String())
	}
	var compactDraftResp struct {
		Draft *proxy.RoamingDraft `json:"draft"`
	}
	if err := json.Unmarshal(getAfterCompact.Body.Bytes(), &compactDraftResp); err != nil {
		t.Fatalf("decode compactDraftResp: %v", err)
	}
	if compactDraftResp.Draft != nil {
		t.Fatalf("expected no phantom tombstone after remote /compact, got %+v", compactDraftResp.Draft)
	}

	// 2. Save a cloud draft on Hub.
	putReq := httptest.NewRequest(
		http.MethodPut,
		"/gateway/drafts",
		strings.NewReader(`{"scopeKey":"`+scope+`","baseRev":0,"deviceId":"ios-1","text":"hub remote cloud message"}`),
	)
	putReq.Header.Set("Content-Type", "application/json")
	putRec := httptest.NewRecorder()
	handler.ServeHTTP(putRec, putReq)
	if putRec.Code != http.StatusOK {
		t.Fatalf("PUT draft failed: %d %s", putRec.Code, putRec.Body.String())
	}

	// 3. Start slow cloud-draft send through Hub; concurrent duplicate send must receive 409 draft_in_flight.
	sendBody := `{"cascadeId":"` + remoteCID + `","draftScopeKey":"` + scope + `","useCloudDraft":true,"draftRev":1}`
	firstDone := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", strings.NewReader(sendBody))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		firstDone <- rec
	}()

	select {
	case <-upstreamStarted:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for Hub remote send to reach mock node")
	}

	dupReq := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", strings.NewReader(sendBody))
	dupReq.Header.Set("Content-Type", "application/json")
	dupRec := httptest.NewRecorder()
	handler.ServeHTTP(dupRec, dupReq)
	if dupRec.Code != http.StatusConflict || dupRec.Header().Get(proxy.HeaderMgyError) != proxy.ErrCodeDraftInFlight {
		t.Fatalf("expected 409 draft_in_flight from Hub, got %d hdr=%q body=%s", dupRec.Code, dupRec.Header().Get(proxy.HeaderMgyError), dupRec.Body.String())
	}

	close(releaseUpstream)
	firstRec := <-firstDone
	if firstRec.Code != http.StatusOK {
		t.Fatalf("expected first Hub cloud draft send 200 OK, got %d %s", firstRec.Code, firstRec.Body.String())
	}
	if cloudCalls.Load() != 1 {
		t.Fatalf("expected exactly 1 remote send call, got %d", cloudCalls.Load())
	}

	// 4. Verify Hub tombstoned the draft with a non-empty SentTextHash.
	getAfterSend := httptest.NewRecorder()
	handler.ServeHTTP(getAfterSend, httptest.NewRequest(http.MethodGet, "/gateway/drafts?scopeKey="+scope, nil))
	var afterSendResp struct {
		Draft *proxy.RoamingDraft `json:"draft"`
	}
	if err := json.Unmarshal(getAfterSend.Body.Bytes(), &afterSendResp); err != nil {
		t.Fatalf("decode afterSendResp: %v", err)
	}
	if afterSendResp.Draft == nil || !afterSendResp.Draft.Deleted || afterSendResp.Draft.DeletedReason != "sent" {
		t.Fatalf("expected sent tombstone on Hub, got %+v", afterSendResp.Draft)
	}
	if len(afterSendResp.Draft.SentTextHash) != 32 {
		t.Fatalf("expected 32-hex SentTextHash on Hub tombstone, got %q", afterSendResp.Draft.SentTextHash)
	}
}

func TestHub_AggregatedArchivedFallbackOnLegacyNodeAndDeepPagination(t *testing.T) {
	testutil.TempHome(t)

	// Legacy remote node (<= v1.3.2): returns 404 on /gateway/conversations/archived,
	// and serves archived entries inside GetAllCascadeTrajectories.
	legacyRemote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/gateway/conversations/archived":
			http.NotFound(w, r)
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			writeJSON(w, http.StatusOK, map[string]any{
				"trajectorySummaries": map[string]any{
					"legacy-arch-1": map[string]any{
						"summary":          "Legacy Archived Billing Fix",
						"lastModifiedTime": "2026-12-06T12:00:00Z",
						"workspaceName":    "Payments",
						"annotations": map[string]any{
							"title":    "Legacy Archived Billing Fix",
							"archived": true,
						},
					},
					"legacy-active-1": map[string]any{
						"summary":          "Legacy Active",
						"lastModifiedTime": "2026-12-06T13:00:00Z",
						"annotations":      map[string]any{"archived": false},
					},
					"legacy-sub-arch": map[string]any{
						"summary":              "Subagent Archived",
						"lastModifiedTime":     "2026-12-06T14:00:00Z",
						"parentConversationId": "legacy-active-1",
						"annotations":          map[string]any{"archived": true},
					},
				},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer legacyRemote.Close()

	// Local node has 230 archived items and enforces the single-node limit<=200 clamp.
	const localCount = 230
	localMux := http.NewServeMux()
	localMux.HandleFunc("/gateway/conversations/archived", func(w http.ResponseWriter, r *http.Request) {
		lim, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		if lim <= 0 {
			lim = 50
		}
		if lim > 200 {
			lim = 200
		}
		off, _ := strconv.Atoi(r.URL.Query().Get("offset"))
		if off < 0 {
			off = 0
		}
		search := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))

		all := make([]struct {
			id string
			ts string
		}, 0, localCount)
		base := time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
		for i := 0; i < localCount; i++ {
			id := fmt.Sprintf("local-arch-%03d", i)
			if search != "" && !strings.Contains(strings.ToLower(id), search) {
				continue
			}
			ts := base.Add(time.Duration(localCount-i) * time.Minute).Format(time.RFC3339)
			all = append(all, struct {
				id string
				ts string
			}{id: id, ts: ts})
		}
		if off > len(all) {
			off = len(all)
		}
		end := off + lim
		if end > len(all) {
			end = len(all)
		}
		summaries := make(map[string]any, end-off)
		ordered := make([]string, 0, end-off)
		for _, item := range all[off:end] {
			ordered = append(ordered, item.id)
			summaries[item.id] = map[string]any{
				"summary":          item.id,
				"lastModifiedTime": item.ts,
				"workspaceName":    "Core",
				"annotations":      map[string]any{"title": item.id, "archived": true},
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"trajectorySummaries": summaries,
			"orderedIds":          ordered,
			"total":               len(all),
			"offset":              off,
			"limit":               lim,
			"hasMore":             end < len(all),
			"nextOffset":          end,
		})
	})

	h, err := NewHub(Options{
		HubID:            "hub-archived-compat",
		HubName:          "HubMac",
		DataDir:          t.TempDir(),
		StaticNodes:      []string{"legacy=" + legacyRemote.URL},
		DisableDiscovery: true,
		Inspector:        &stubInspector{healthy: true},
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()

	handler := withTestHubAuth(h.WrapHandler(localMux))

	// 1. Page 1 must include legacy-arch-1 (newest) and total = 231.
	rec1 := httptest.NewRecorder()
	handler.ServeHTTP(rec1, httptest.NewRequest(http.MethodGet, "/gateway/conversations/archived?limit=10&offset=0", nil))
	if rec1.Code != http.StatusOK {
		t.Fatalf("page 1 status=%d body=%s", rec1.Code, rec1.Body.String())
	}
	var p1 struct {
		OrderedIDs []string `json:"orderedIds"`
		Total      int      `json:"total"`
		HasMore    bool     `json:"hasMore"`
	}
	if err := json.Unmarshal(rec1.Body.Bytes(), &p1); err != nil {
		t.Fatalf("decode p1: %v", err)
	}
	if p1.Total != localCount+1 || !p1.HasMore || len(p1.OrderedIDs) != 10 || p1.OrderedIDs[0] != "legacy-arch-1" {
		t.Fatalf("unexpected page 1: %+v", p1)
	}

	// 2. Search query must match the legacy remote node's archived entry.
	recQ := httptest.NewRecorder()
	handler.ServeHTTP(recQ, httptest.NewRequest(http.MethodGet, "/gateway/conversations/archived?limit=50&offset=0&q=billing", nil))
	var pq struct {
		OrderedIDs []string `json:"orderedIds"`
		Total      int      `json:"total"`
	}
	if err := json.Unmarshal(recQ.Body.Bytes(), &pq); err != nil {
		t.Fatalf("decode pq: %v", err)
	}
	if pq.Total != 1 || len(pq.OrderedIDs) != 1 || pq.OrderedIDs[0] != "legacy-arch-1" {
		t.Fatalf("expected legacy billing search hit, got %+v", pq)
	}

	// 3. Deep pagination past single-node 200 cap (offset=210, limit=25) must return the remaining 21 items cleanly.
	recDeep := httptest.NewRecorder()
	handler.ServeHTTP(recDeep, httptest.NewRequest(http.MethodGet, "/gateway/conversations/archived?limit=25&offset=210", nil))
	if recDeep.Code != http.StatusOK {
		t.Fatalf("deep page status=%d body=%s", recDeep.Code, recDeep.Body.String())
	}
	var pDeep struct {
		OrderedIDs []string `json:"orderedIds"`
		Total      int      `json:"total"`
		HasMore    bool     `json:"hasMore"`
	}
	if err := json.Unmarshal(recDeep.Body.Bytes(), &pDeep); err != nil {
		t.Fatalf("decode pDeep: %v", err)
	}
	if pDeep.Total != localCount+1 || len(pDeep.OrderedIDs) != 21 || pDeep.HasMore {
		t.Fatalf("expected 21 remaining items past offset 210, got total=%d len=%d hasMore=%v", pDeep.Total, len(pDeep.OrderedIDs), pDeep.HasMore)
	}
}

func TestHubRoutesVirtualProjectAliasToRemoteNode(t *testing.T) {
	var capturedAlias map[string]any
	m1 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/gateway/projects/alias":
			_ = json.NewDecoder(r.Body).Decode(&capturedAlias)
			writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer m1.Close()

	localCalled := false
	localMux := http.NewServeMux()
	localMux.HandleFunc("/gateway/projects/alias", func(w http.ResponseWriter, r *http.Request) {
		localCalled = true
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	h, err := NewHub(Options{
		HubID:            "hub-virtual-alias",
		HubName:          "HubMac",
		DataDir:          t.TempDir(),
		StaticNodes:      []string{"m1=" + m1.URL},
		DisableDiscovery: true,
		Inspector:        &stubInspector{healthy: true, port: 44444},
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()
	handler := withTestHubAuth(h.WrapHandler(localMux))

	body, _ := json.Marshal(map[string]string{
		"path":  "project:mgy-node:m1:proj-virtual-remote",
		"alias": "远端笔记",
	})
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/gateway/projects/alias", bytes.NewReader(body)))
	if rec.Code != http.StatusOK {
		t.Fatalf("alias HTTP %d: %s", rec.Code, rec.Body.String())
	}
	if localCalled {
		t.Fatalf("expected alias request to route to remote node m1, not local")
	}
	if capturedAlias["path"] != "project:proj-virtual-remote" || capturedAlias["alias"] != "远端笔记" {
		t.Fatalf("expected stripped virtual project alias key forwarded to m1, got %+v", capturedAlias)
	}
}

func TestHubRemoteDeleteCascadeTrajectory_TombstonesHubDraft(t *testing.T) {
	tmp := testutil.TempHome(t)
	t.Setenv("MULTIGRAVITY_DATA_DIR", tmp)

	const remoteCID = "cid-hub-delete-draft-1"
	const scope = "conv:" + remoteCID

	m1 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			writeJSON(w, http.StatusOK, map[string]any{
				"trajectorySummaries": map[string]any{
					remoteCID: map[string]any{"summary": "Remote conv", "stepCount": 2},
				},
			})
		case strings.HasSuffix(r.URL.Path, "/DeleteCascadeTrajectory"):
			writeJSON(w, http.StatusOK, map[string]any{})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer m1.Close()

	localProxy := proxy.NewProxy(&stubInspector{healthy: false})
	defer localProxy.Shutdown()
	localMux := http.NewServeMux()
	localMux.HandleFunc("/gateway/drafts", localProxy.HandleDrafts)
	localMux.HandleFunc("/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"trajectorySummaries": map[string]any{}})
	})

	h, err := NewHub(Options{
		HubID:            "hub-delete-draft-cleanup",
		HubName:          "HubMac",
		DataDir:          tmp,
		StaticNodes:      []string{"m1=" + m1.URL},
		DisableDiscovery: true,
		Inspector:        &stubInspector{healthy: true, port: 44445},
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()
	handler := withTestHubAuth(h.WrapHandler(localMux))

	// Populate cascade index so Hub routes DeleteCascadeTrajectory to m1.
	listRec := httptest.NewRecorder()
	handler.ServeHTTP(listRec, httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader(`{}`)))
	if listRec.Code != http.StatusOK {
		t.Fatalf("list failed: %d %s", listRec.Code, listRec.Body.String())
	}

	// Save a draft on Hub for the remote conversation.
	putBody, _ := json.Marshal(map[string]any{
		"scopeKey":    scope,
		"baseRev":     0,
		"deviceId":    "ios-hub-1",
		"deviceLabel": "iPhone",
		"text":        "draft on remote conv",
	})
	putRec := httptest.NewRecorder()
	handler.ServeHTTP(putRec, httptest.NewRequest(http.MethodPut, "/gateway/drafts", bytes.NewReader(putBody)))
	if putRec.Code != http.StatusOK {
		t.Fatalf("PUT draft failed: %d %s", putRec.Code, putRec.Body.String())
	}

	// Delete the remote conversation via Hub.
	delRec := httptest.NewRecorder()
	handler.ServeHTTP(delRec, httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/DeleteCascadeTrajectory", strings.NewReader(`{"cascadeId":"`+remoteCID+`"}`)))
	if delRec.Code != http.StatusOK {
		t.Fatalf("DeleteCascadeTrajectory failed: %d %s", delRec.Code, delRec.Body.String())
	}

	// Verify Hub tombstoned conv:<remoteCID> with reason="deleted".
	getRec := httptest.NewRecorder()
	handler.ServeHTTP(getRec, httptest.NewRequest(http.MethodGet, "/gateway/drafts?scopeKey="+scope, nil))
	if getRec.Code != http.StatusOK {
		t.Fatalf("GET draft failed: %d %s", getRec.Code, getRec.Body.String())
	}
	var got struct {
		Draft *proxy.RoamingDraft `json:"draft"`
	}
	if err := json.Unmarshal(getRec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode GET draft: %v", err)
	}
	if got.Draft == nil || !got.Draft.Deleted || got.Draft.DeletedReason != "deleted" {
		t.Fatalf("expected Hub draft tombstoned after remote DeleteCascadeTrajectory, got %+v", got.Draft)
	}
}

func TestAggregatedStatusPropagatesRemoteCloudConversations(t *testing.T) {
	tmp := t.TempDir()

	remoteSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/gateway/status" {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(proxy.GatewayStatus{
				Status:             "connected",
				GatewayID:          "m1",
				GatewayName:        "MacCloud",
				CloudConversations: true,
				CloudBackend:       "BACKEND_TYPE_REMOTE_AICODE",
			})
			return
		}
		http.NotFound(w, r)
	}))
	defer remoteSrv.Close()

	remoteNoCloudSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/gateway/status" {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(proxy.GatewayStatus{
				Status:             "connected",
				GatewayID:          "m2",
				GatewayName:        "MacLocalOnly",
				CloudConversations: false,
			})
			return
		}
		http.NotFound(w, r)
	}))
	defer remoteNoCloudSrv.Close()

	localMux := http.NewServeMux()
	localMux.HandleFunc("/gateway/status", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(proxy.GatewayStatus{
			Status:             "connected",
			GatewayID:          "local",
			GatewayName:        "Local",
			CloudConversations: false,
		})
	})

	h, err := NewHub(Options{
		HubID:            "hub-cloud-status",
		HubName:          "HubCloud",
		DataDir:          tmp,
		StaticNodes:      []string{"m1=" + remoteSrv.URL, "m2=" + remoteNoCloudSrv.URL},
		DisableDiscovery: true,
		Inspector:        &stubInspector{healthy: true},
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()
	handler := withTestHubAuth(h.WrapHandler(localMux))

	// 1. Fresh probe aggregates cloud_conversations=true from remote m1 even when local is false.
	rec1 := httptest.NewRecorder()
	handler.ServeHTTP(rec1, httptest.NewRequest(http.MethodGet, "/gateway/status?summary=1", nil))
	if rec1.Code != http.StatusOK {
		t.Fatalf("GET /gateway/status?summary=1 = %d %s", rec1.Code, rec1.Body.String())
	}
	var st1 proxy.GatewayStatus
	if err := json.Unmarshal(rec1.Body.Bytes(), &st1); err != nil {
		t.Fatalf("decode st1: %v", err)
	}
	if !st1.CloudConversations || st1.CloudBackend != "BACKEND_TYPE_REMOTE_AICODE" {
		t.Fatalf("expected aggregated cloud_conversations=true backend=BACKEND_TYPE_REMOTE_AICODE, got %+v", st1)
	}

	// 2. Immediate follow-up without summary=1 hits the 3s nodeStates fast path and must retain cloud fields.
	rec2 := httptest.NewRecorder()
	handler.ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, "/gateway/status", nil))
	if rec2.Code != http.StatusOK {
		t.Fatalf("GET /gateway/status = %d %s", rec2.Code, rec2.Body.String())
	}
	var st2 proxy.GatewayStatus
	if err := json.Unmarshal(rec2.Body.Bytes(), &st2); err != nil {
		t.Fatalf("decode st2: %v", err)
	}
	if !st2.CloudConversations || st2.CloudBackend != "BACKEND_TYPE_REMOTE_AICODE" {
		t.Fatalf("expected cached fast-path cloud_conversations=true backend=BACKEND_TYPE_REMOTE_AICODE, got %+v", st2)
	}

	// 3. Filtering strictly to non-cloud remote m2 must report cloud_conversations=false (no bleed from m1).
	h.store.SetActiveFilter("m2")
	rec3 := httptest.NewRecorder()
	handler.ServeHTTP(rec3, httptest.NewRequest(http.MethodGet, "/gateway/status", nil))
	if rec3.Code != http.StatusOK {
		t.Fatalf("filtered GET /gateway/status = %d %s", rec3.Code, rec3.Body.String())
	}
	var st3 proxy.GatewayStatus
	if err := json.Unmarshal(rec3.Body.Bytes(), &st3); err != nil {
		t.Fatalf("decode st3: %v", err)
	}
	if st3.CloudConversations || st3.CloudBackend != "" {
		t.Fatalf("expected filtered m2 cloud_conversations=false, got %+v", st3)
	}
}

func TestHub_SelfUpdateRoutesStayPinnedLocallyOnHeadlessHub(t *testing.T) {
	tmp := t.TempDir()
	var remoteSelfHits atomic.Int32
	remoteSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/healthz":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"status":"ok","version":"1.3.6"}`))
		case "/readyz":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"status":"ready"}`))
		case "/gateway/self/update", "/gateway/self/update/apply":
			remoteSelfHits.Add(1)
			http.Error(w, "remote node must not receive Hub /gateway/self/* requests", http.StatusTeapot)
		default:
			http.NotFound(w, r)
		}
	}))
	defer remoteSrv.Close()

	var localGetHits, localApplyHits atomic.Int32
	localMux := http.NewServeMux()
	localMux.HandleFunc("GET /gateway/self/update", func(w http.ResponseWriter, r *http.Request) {
		localGetHits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"currentVersion":"1.3.6","latestVersion":"1.3.7","updateAvailable":true,"canSelfUpdate":false,"installMethod":"container","hubHeadless":true,"state":"idle"}`))
	})
	localMux.HandleFunc("POST /gateway/self/update/apply", func(w http.ResponseWriter, r *http.Request) {
		localApplyHits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"Running inside a container."}`))
	})

	h, err := NewHub(Options{
		HubID:            "hub-nas-selfupdate",
		HubName:          "SynologyNAS",
		Headless:         true,
		DataDir:          tmp,
		StaticNodes:      []string{"mac=" + remoteSrv.URL},
		DisableDiscovery: true,
		Inspector:        &stubInspector{healthy: false},
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()
	handler := withTestHubAuth(h.WrapHandler(localMux))

	// Even with an explicit remote filter active, /gateway/self/* MUST stay pinned to the local Hub.
	h.store.SetActiveFilter("mac")

	recGet := httptest.NewRecorder()
	handler.ServeHTTP(recGet, httptest.NewRequest(http.MethodGet, "/gateway/self/update", nil))
	if recGet.Code != http.StatusOK || !strings.Contains(recGet.Body.String(), `"hubHeadless":true`) {
		t.Fatalf("GET /gateway/self/update = %d %s", recGet.Code, recGet.Body.String())
	}

	recApply := httptest.NewRecorder()
	handler.ServeHTTP(recApply, httptest.NewRequest(http.MethodPost, "/gateway/self/update/apply", strings.NewReader(`{"confirm":true}`)))
	if recApply.Code != http.StatusBadRequest || !strings.Contains(recApply.Body.String(), "container") {
		t.Fatalf("POST /gateway/self/update/apply = %d %s", recApply.Code, recApply.Body.String())
	}

	if localGetHits.Load() != 1 || localApplyHits.Load() != 1 || remoteSelfHits.Load() != 0 {
		t.Fatalf("expected local=(1,1) remote=0, got local=(%d,%d) remote=%d",
			localGetHits.Load(), localApplyHits.Load(), remoteSelfHits.Load())
	}
}

func TestProbeCascadeOwner_NoDataRaceOnConcurrentHitAndNodeFailure(t *testing.T) {
	testutil.TempHome(t)

	hitSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/exa.language_server_pb.LanguageServerService/GetCascadeTrajectory":
			var req map[string]string
			_ = json.NewDecoder(r.Body).Decode(&req)
			cid := req["cascadeId"]
			if strings.HasPrefix(cid, "miss-") {
				writeJSONError(w, http.StatusNotFound, "not found")
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{
				"trajectory": map[string]any{"cascadeId": cid},
			})
		default:
			writeJSONError(w, http.StatusNotFound, "not found")
		}
	}))
	defer hitSrv.Close()

	failSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/exa.language_server_pb.LanguageServerService/GetCascadeTrajectory":
			writeJSONError(w, http.StatusServiceUnavailable, "language server offline")
		default:
			writeJSONError(w, http.StatusNotFound, "not found")
		}
	}))
	defer failSrv.Close()

	h, err := NewHub(Options{
		HubID:            "hub-probe-race",
		HubName:          "HubRace",
		Headless:         true,
		DataDir:          t.TempDir(),
		StaticNodes:      []string{"n-hit=" + hitSrv.URL, "n-fail=" + failSrv.URL},
		DisableDiscovery: true,
		Inspector:        &stubInspector{healthy: false},
		ListTimeout:      2 * time.Second,
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()

	// 1. Repeatedly probe distinct cascades where one node returns 200 and another returns 503.
	//    Under -race, concurrent writes to the named return hadNodeFailure must not race with
	//    the early return and defer read on hit.
	for i := 0; i < 20; i++ {
		cid := fmt.Sprintf("hit-race-%d", i)
		nid, found, hadFail := h.probeCascadeOwner(context.Background(), cid, nil)
		if !found || nid != "n-hit" {
			t.Fatalf("iter %d: expected (n-hit, true), got (%q, %v, hadFail=%v)", i, nid, found, hadFail)
		}
		if hadFail {
			t.Fatalf("iter %d: hit probe returned hadNodeFailure=true, want false", i)
		}
	}

	// 2. When no node owns the cascade and a remote node fails with 503, probe must report
	//    hadNodeFailure=true and skip negative caching.
	nid, found, hadFail := h.probeCascadeOwner(context.Background(), "miss-503-cid", nil)
	if found || nid != "" || !hadFail {
		t.Fatalf("expected miss with failure (\"\", false, true), got (%q, %v, %v)", nid, found, hadFail)
	}
	if h.isCascadeNegativelyCached("miss-503-cid") {
		t.Fatalf("expected miss-503-cid not to be negatively cached when a node failed")
	}
}

func TestHub_ScheduledPromptsNewChatRoutingAndIndexing(t *testing.T) {
	testutil.TempHome(t)

	const remoteNewCID = "bbbbbbbb-1111-2222-3333-444444444499"
	var receivedCreate map[string]any
	var remoteListCalls atomic.Int32
	var mu sync.Mutex

	remoteSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/gateway/scheduled-prompts" && r.Method == http.MethodPost:
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			receivedCreate = body
			mu.Unlock()
			writeJSON(w, http.StatusCreated, map[string]any{
				"ok":        true,
				"cascadeId": remoteNewCID,
				"item": map[string]any{
					"id":          "sched-remote-1",
					"cascadeId":   remoteNewCID,
					"text":        "Run remote build",
					"deliverAtMs": time.Now().Add(time.Hour).UnixMilli(),
					"status":      "scheduled",
				},
			})
		case r.URL.Path == "/gateway/scheduled-prompts" && r.Method == http.MethodGet:
			remoteListCalls.Add(1)
			writeJSON(w, http.StatusOK, map[string]any{
				"items": []map[string]any{
					{
						"id":        "sched-remote-1",
						"cascadeId": remoteNewCID,
						"text":      "Run remote build",
						"status":    "scheduled",
					},
				},
			})
		default:
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	defer remoteSrv.Close()

	localMux := http.NewServeMux()
	localMux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("local handler should not receive remote project scheduled create: %s %s", r.Method, r.URL.Path)
		w.WriteHeader(http.StatusNotFound)
	})

	h, err := NewHub(Options{
		HubID:            "hub-sched-new",
		HubName:          "HubSchedNew",
		DataDir:          t.TempDir(),
		StaticNodes:      []string{"m1=" + remoteSrv.URL},
		DisableDiscovery: true,
		Inspector:        &stubInspector{healthy: true},
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()

	handler := withTestHubAuth(h.WrapHandler(localMux))

	encodedPID := EncodeNodeProjectID("m1", "proj-remote-42")
	createBody, _ := json.Marshal(map[string]any{
		"createNew":   true,
		"projectId":   encodedPID,
		"deliverAtMs": time.Now().Add(time.Hour).UnixMilli(),
		"text":        "Run remote build",
	})
	req := httptest.NewRequest(http.MethodPost, "/gateway/scheduled-prompts", bytes.NewReader(createBody))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created from Hub new-chat scheduled prompt, got %d %s", rec.Code, rec.Body.String())
	}

	mu.Lock()
	gotPID, _ := receivedCreate["projectId"].(string)
	mu.Unlock()
	if gotPID != "proj-remote-42" {
		t.Fatalf("expected decoded projectId=proj-remote-42 forwarded to m1, got %q", gotPID)
	}

	// Subsequent GET with newly minted cascadeId must route directly to m1 via Hub indexCascade.
	listRec := httptest.NewRecorder()
	handler.ServeHTTP(listRec, httptest.NewRequest(http.MethodGet, "/gateway/scheduled-prompts?cascadeId="+remoteNewCID, nil))
	if listRec.Code != http.StatusOK || remoteListCalls.Load() != 1 {
		t.Fatalf("expected GET routed to m1 (code=%d calls=%d body=%s)", listRec.Code, remoteListCalls.Load(), listRec.Body.String())
	}
}

func TestHub_NonSummaryStatusPreservesCachedRemoteSummary(t *testing.T) {
	tmp := t.TempDir()
	remoteSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/gateway/status" {
			st := proxy.GatewayStatus{
				Status:      "connected",
				GatewayID:   "m1-id",
				GatewayName: "M1",
			}
			if r.URL.Query().Get("summary") == "1" {
				st.Summary = &proxy.GatewaySummary{RunningCount: 2, TotalActive: 7}
			}
			_ = json.NewEncoder(w).Encode(st)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer remoteSrv.Close()

	localMux := http.NewServeMux()
	localMux.HandleFunc("/gateway/status", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(proxy.GatewayStatus{
			Status:      "connected",
			GatewayID:   "local-id",
			GatewayName: "Local",
		})
	})

	h, err := NewHub(Options{
		HubID:            "hub-keep-summary",
		HubName:          "HubKeepSummary",
		DataDir:          tmp,
		StaticNodes:      []string{"m1=" + remoteSrv.URL},
		DisableDiscovery: true,
		Inspector:        &stubInspector{healthy: true},
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()
	handler := withTestHubAuth(h.WrapHandler(localMux))

	// 1. Seed cached remote summary via ?summary=1.
	rec1 := httptest.NewRecorder()
	handler.ServeHTTP(rec1, httptest.NewRequest(http.MethodGet, "/gateway/status?summary=1", nil))
	if rec1.Code != http.StatusOK {
		t.Fatalf("GET /gateway/status?summary=1 = %d", rec1.Code)
	}

	// Age LastSeen past the 3s fast path so plain /gateway/status queries remote without summary=1.
	h.stateMu.Lock()
	st := h.nodeStates["m1"]
	st.LastSeen = time.Now().Add(-5 * time.Second)
	h.nodeStates["m1"] = st
	h.stateMu.Unlock()

	rec2 := httptest.NewRecorder()
	handler.ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, "/gateway/status", nil))
	if rec2.Code != http.StatusOK {
		t.Fatalf("GET /gateway/status = %d", rec2.Code)
	}

	h.stateMu.RLock()
	after := h.nodeStates["m1"].Summary
	h.stateMu.RUnlock()
	if after == nil || after.RunningCount != 2 || after.TotalActive != 7 {
		t.Fatalf("plain /gateway/status wiped cached remote summary: got %+v", after)
	}
}
