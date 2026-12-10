package hub

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/notifier"
	"antigravity-mobile/internal/proxy"

	"github.com/gorilla/websocket"
)

type capturePushSender struct {
	mu       sync.Mutex
	payloads []notifier.PushPayload
}

func (c *capturePushSender) Send(_ context.Context, p notifier.PushPayload) error {
	c.mu.Lock()
	c.payloads = append(c.payloads, p)
	c.mu.Unlock()
	return nil
}

func TestVirtualNode_DualUpstreamAggregationRoutingWSAndGracefulOffline(t *testing.T) {
	tmpDir := t.TempDir()

	var (
		mu             sync.Mutex
		cliOffline     bool
		desktopCreated []string
		cliCreated     []string
		cliCascadeHits []string
	)

	wsUpgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}

	desktopHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/gateway/status":
			writeJSON(w, http.StatusOK, proxy.GatewayStatus{
				Status: "connected",
				Summary: &proxy.GatewaySummary{
					RunningCount: 1,
					TotalActive:  1,
				},
			})
		case "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories":
			writeJSON(w, http.StatusOK, map[string]any{
				"trajectorySummaries": map[string]any{
					"desk-1111": map[string]any{
						"summary":       "Desktop Session",
						"workspaceName": "myrepo",
						"workspaces":    []any{map[string]any{"workspaceFolderAbsoluteUri": "file:///tmp/myrepo"}},
					},
				},
				"archivedCount": 0,
			})
		case "/gateway/projects":
			writeJSON(w, http.StatusOK, []proxy.ProjectItem{
				{ID: "proj-1", Name: "myrepo", Path: "/tmp/myrepo", URI: "file:///tmp/myrepo"},
			})
		case "/api/exa.language_server_pb.LanguageServerService/StartCascade":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			desktopCreated = append(desktopCreated, toString(body["workspaceUri"]))
			mu.Unlock()
			writeJSON(w, http.StatusOK, map[string]any{"cascadeId": "desk-new-1"})
		case "/gateway/models":
			writeJSON(w, http.StatusOK, map[string]any{"source": "desktop"})
		default:
			writeJSON(w, http.StatusOK, map[string]any{"handledBy": "desktop", "path": r.URL.Path})
		}
	})

	cliHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		isOffline := cliOffline
		mu.Unlock()

		switch r.URL.Path {
		case "/gateway/status":
			statusStr := "connected"
			if isOffline {
				statusStr = "disconnected"
			}
			writeJSON(w, http.StatusOK, proxy.GatewayStatus{
				Status: statusStr,
				Summary: &proxy.GatewaySummary{
					RunningCount: 2,
					TotalActive:  2,
				},
			})
		case "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories":
			if isOffline {
				http.Error(w, "upstream offline", http.StatusBadGateway)
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{
				"trajectorySummaries": map[string]any{
					"cli-2222": map[string]any{
						"summary":       "CLI Session",
						"workspaceName": "myrepo",
						"workspaces":    []any{map[string]any{"workspaceFolderAbsoluteUri": "file:///tmp/myrepo"}},
					},
				},
				"archivedCount": 0,
			})
		case "/gateway/projects":
			if isOffline {
				http.Error(w, "upstream offline", http.StatusBadGateway)
				return
			}
			writeJSON(w, http.StatusOK, []proxy.ProjectItem{
				{ID: "proj-1", Name: "myrepo", Path: "/tmp/myrepo", URI: "file:///tmp/myrepo"},
			})
		case "/api/exa.language_server_pb.LanguageServerService/StartCascade":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			cliCreated = append(cliCreated, toString(body["workspaceUri"]))
			mu.Unlock()
			writeJSON(w, http.StatusOK, map[string]any{"cascadeId": "cli-new-1"})
		case "/api/exa.language_server_pb.LanguageServerService/GetCascadeTrajectory":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			cliCascadeHits = append(cliCascadeHits, toString(body["cascadeId"]))
			mu.Unlock()
			writeJSON(w, http.StatusOK, map[string]any{"handledBy": "cli", "cascadeId": body["cascadeId"]})
		case "/gateway/models":
			writeJSON(w, http.StatusOK, map[string]any{"source": "cli"})
		case "/connect-websocket":
			conn, err := wsUpgrader.Upgrade(w, r, nil)
			if err != nil {
				return
			}
			defer conn.Close()
			mt, data, err := conn.ReadMessage()
			if err == nil {
				_ = conn.WriteMessage(mt, append([]byte("cli-echo:"), data...))
			}
		default:
			writeJSON(w, http.StatusOK, map[string]any{"handledBy": "cli", "path": r.URL.Path})
		}
	})

	desktopInsp := &stubInspector{healthy: true, port: 44444}
	cliInsp := &stubInspector{healthy: true, port: 44445}

	mainNotif := notifier.NewNotifier(config.NotificationConfig{Enabled: true})
	capSender := &capturePushSender{}
	mainNotif.AddSender(capSender)

	h, err := NewHub(Options{
		HubID:            "gw-dual-test",
		HubName:          "DevMac",
		LocalDualMode:    true,
		DisableDiscovery: true,
		DataDir:          tmpDir,
		Inspector:        desktopInsp,
		Notifier:         mainNotif,
		VirtualNodes: []VirtualNodeSpec{
			{
				ID:        LocalCLINodeID,
				Name:      "CLI",
				Handler:   cliHandler,
				Inspector: cliInsp,
			},
		},
	})
	if err != nil {
		t.Fatalf("NewHub failed: %v", err)
	}
	defer h.Stop()

	// Ephemeral store in LocalDualMode must not create hub_nodes.json on disk.
	if _, err := os.Stat(filepath.Join(tmpDir, hubNodesFilename)); !os.IsNotExist(err) {
		t.Fatalf("LocalDualMode should not persist hub_nodes.json")
	}

	h.ProbeAllNodes(context.Background())

	wrapped := withTestHubAuth(h.WrapHandler(desktopHandler))

	// 1. Trajectories aggregation: Desktop unprefixed, CLI prefixed "[CLI] ", zero partial-node warning.
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader("{}"))
	wrapped.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("trajectories status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if partial := rec.Header().Get(HeaderHubPartialNodes); partial != "" {
		t.Fatalf("unexpected partial header: %q", partial)
	}
	var trajEnv struct {
		TrajectorySummaries map[string]map[string]any `json:"trajectorySummaries"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &trajEnv); err != nil {
		t.Fatal(err)
	}
	if ws := toString(trajEnv.TrajectorySummaries["desk-1111"]["workspaceName"]); ws != "myrepo" {
		t.Fatalf("desktop workspaceName = %q, want unprefixed %q", ws, "myrepo")
	}
	if ws := toString(trajEnv.TrajectorySummaries["cli-2222"]["workspaceName"]); ws != "[CLI] myrepo" {
		t.Fatalf("cli workspaceName = %q, want %q", ws, "[CLI] myrepo")
	}

	// 2. Projects aggregation: Desktop plain "myrepo", CLI "[CLI] myrepo" with ?mgy_node=local-cli.
	rec = httptest.NewRecorder()
	wrapped.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/gateway/projects", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("projects status = %d", rec.Code)
	}
	var projs []proxy.ProjectItem
	if err := json.Unmarshal(rec.Body.Bytes(), &projs); err != nil {
		t.Fatal(err)
	}
	var deskProj, cliProj *proxy.ProjectItem
	for i := range projs {
		if projs[i].Name == "myrepo" {
			deskProj = &projs[i]
		} else if projs[i].Name == "[CLI] myrepo" {
			cliProj = &projs[i]
		}
	}
	if deskProj == nil || cliProj == nil {
		t.Fatalf("expected both plain Desktop and [CLI] projects, got %+v", projs)
	}
	if !strings.Contains(cliProj.URI, "mgy_node="+LocalCLINodeID) {
		t.Fatalf("expected CLI project URI to carry node hint, got %q", cliProj.URI)
	}

	// 3. Same-folder StartCascade disambiguation: plain URI -> Desktop, hinted URI -> CLI (hint stripped).
	startReq := func(uri string) map[string]any {
		raw, _ := json.Marshal(map[string]any{"workspaceUri": uri})
		rr := httptest.NewRecorder()
		wrapped.ServeHTTP(rr, httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/StartCascade", bytes.NewReader(raw)))
		if rr.Code != http.StatusOK {
			t.Fatalf("StartCascade(%q) HTTP %d: %s", uri, rr.Code, rr.Body.String())
		}
		var out map[string]any
		_ = json.Unmarshal(rr.Body.Bytes(), &out)
		return out
	}
	dResp := startReq(deskProj.URI)
	cResp := startReq(cliProj.URI)
	if toString(dResp["cascadeId"]) != "desk-new-1" {
		t.Fatalf("desktop StartCascade = %+v", dResp)
	}
	if toString(cResp["cascadeId"]) != "cli-new-1" {
		t.Fatalf("cli StartCascade = %+v", cResp)
	}
	mu.Lock()
	if len(desktopCreated) != 1 || desktopCreated[0] != "file:///tmp/myrepo" {
		t.Fatalf("desktopCreated = %v", desktopCreated)
	}
	if len(cliCreated) != 1 || cliCreated[0] != "file:///tmp/myrepo" {
		t.Fatalf("cliCreated = %v (expected mgy_node hint stripped)", cliCreated)
	}
	mu.Unlock()

	// 4. Cascade-scoped RPC for newly created CLI cascade routes to CLI over memPipe.
	rec = httptest.NewRecorder()
	wrapped.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetCascadeTrajectory", strings.NewReader(`{"cascadeId":"cli-new-1"}`)))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"handledBy":"cli"`) {
		t.Fatalf("expected CLI cascade RPC routed to cli, got %d: %s", rec.Code, rec.Body.String())
	}

	// 5. WebSocket bridging over in-memory memPipeListener (zero OS socket for virtual node).
	ts := httptest.NewServer(wrapped)
	defer ts.Close()
	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/connect-websocket?cascadeId=cli-2222"
	wsConn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("WS dial through hub to virtual CLI node failed: %v", err)
	}
	if err := wsConn.WriteMessage(websocket.TextMessage, []byte("ping-dual")); err != nil {
		t.Fatalf("WS write failed: %v", err)
	}
	_, msg, err := wsConn.ReadMessage()
	_ = wsConn.Close()
	if err != nil || string(msg) != "cli-echo:ping-dual" {
		t.Fatalf("WS echo = %q (err=%v), want cli-echo:ping-dual", string(msg), err)
	}

	// 6. Graceful single-side offline: CLI stops -> trajectories still 200 OK with Desktop and NO partial warning.
	mu.Lock()
	cliOffline = true
	mu.Unlock()
	h.BumpEvents()
	rec = httptest.NewRecorder()
	wrapped.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader("{}")))
	if rec.Code != http.StatusOK {
		t.Fatalf("graceful offline trajectories status = %d", rec.Code)
	}
	if partial := rec.Header().Get(HeaderHubPartialNodes); partial != "" {
		t.Fatalf("virtual node offline must NOT set partial warning header, got %q", partial)
	}

	// 7. Desktop offline + CLI healthy -> /readyz stays 200 OK and unscoped /gateway/models falls back to CLI.
	mu.Lock()
	cliOffline = false
	mu.Unlock()
	desktopInsp.healthy = false
	cliInsp.healthy = true
	h.ProbeAllNodes(context.Background())

	rec = httptest.NewRecorder()
	wrapped.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("/readyz with only CLI healthy = %d, want 200", rec.Code)
	}
	rec = httptest.NewRecorder()
	wrapped.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/gateway/models", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"source":"cli"`) {
		t.Fatalf("/gateway/models fallback when desktop offline = %d %s", rec.Code, rec.Body.String())
	}

	// 8. Virtual node cannot be removed via DELETE /gateway/hub/nodes/local-cli.
	delReq := httptest.NewRequest(http.MethodDelete, "/gateway/hub/nodes/"+LocalCLINodeID, nil)
	delReq.Host = "127.0.0.1:58900"
	delReq.RemoteAddr = "127.0.0.1:55555"
	rec = httptest.NewRecorder()
	wrapped.ServeHTTP(rec, delReq)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("DELETE virtual node status = %d, want 400", rec.Code)
	}

	// 9. Virtual node notifier relay forwards push alerts with "[CLI] " prefix directly in-process.
	cliNotif := notifier.NewNotifier(config.NotificationConfig{Enabled: false})
	h.AttachVirtualNodeNotifier(LocalCLINodeID, nil, cliNotif)
	_ = cliNotif.NotifyCompleted("cli-2222", "Build Script", 5)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		capSender.mu.Lock()
		n := len(capSender.payloads)
		capSender.mu.Unlock()
		if n > 0 {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	capSender.mu.Lock()
	defer capSender.mu.Unlock()
	if len(capSender.payloads) != 1 {
		t.Fatalf("expected 1 forwarded CLI push, got %d", len(capSender.payloads))
	}
	if !strings.HasPrefix(capSender.payloads[0].Body, "[CLI] ") {
		t.Fatalf("expected [CLI] prefix on forwarded push body, got %q", capSender.payloads[0].Body)
	}
}

func toString(v any) string {
	s, _ := v.(string)
	return s
}
