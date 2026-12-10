package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/hub"
	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/notifier"
	"antigravity-mobile/internal/proxy"
	"antigravity-mobile/web"
)

type stubScopedDiscoverer struct {
	mu    sync.RWMutex
	cur   *inspector.InstanceInfo
	cb    func(inspector.InstanceInfo)
	scope inspector.TargetScope
}

func (s *stubScopedDiscoverer) TargetScope() inspector.TargetScope { return s.scope }

func (s *stubScopedDiscoverer) Current() *inspector.InstanceInfo {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.cur == nil {
		return nil
	}
	cp := *s.cur
	return &cp
}

func (s *stubScopedDiscoverer) Scan() *inspector.InstanceInfo { return s.Current() }
func (s *stubScopedDiscoverer) Start()                        {}
func (s *stubScopedDiscoverer) Stop()                         {}

func (s *stubScopedDiscoverer) OnUpdate(fn func(inspector.InstanceInfo)) {
	s.mu.Lock()
	s.cb = fn
	cur := s.cur
	s.mu.Unlock()
	if cur != nil && fn != nil {
		fn(*cur)
	}
}

func (s *stubScopedDiscoverer) Set(info *inspector.InstanceInfo) {
	s.mu.Lock()
	var cp *inspector.InstanceInfo
	if info != nil {
		v := *info
		cp = &v
	}
	s.cur = cp
	cb := s.cb
	s.mu.Unlock()
	if cb != nil {
		if cp != nil {
			cb(*cp)
		} else {
			cb(inspector.InstanceInfo{IsHealthy: false})
		}
	}
}

func startMockDualLS(t *testing.T, label, csrfToken, cascadeID, workspaceURI string, sendHits, startHits *atomic.Int32) (*httptest.Server, int) {
	t.Helper()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("x-codeium-csrf-token"); got != csrfToken {
			http.Error(w, "bad csrf token", http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"trajectorySummaries": map[string]any{
					cascadeID: map[string]any{
						"summary":          label + " session",
						"status":           "CASCADE_RUN_STATUS_IDLE",
						"stepCount":        3,
						"lastModifiedTime": "2026-12-08T10:00:00Z",
						"workspaces": []map[string]any{
							{"workspaceFolderAbsoluteUri": workspaceURI},
						},
					},
				},
			})
		case strings.HasSuffix(r.URL.Path, "/SendUserCascadeMessage"):
			sendHits.Add(1)
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "ok", "handledBy": label})
		case strings.HasSuffix(r.URL.Path, "/StartCascade"):
			startHits.Add(1)
			_ = json.NewEncoder(w).Encode(map[string]any{"cascadeId": label + "-new-cascade"})
		case strings.HasSuffix(r.URL.Path, "/GetWorkspaceInfos"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"homeDirPath": filepath.Dir(strings.TrimPrefix(workspaceURI, "file://")),
				"workspaceInfos": []map[string]any{
					{"workspaceUri": workspaceURI},
				},
			})
		case strings.HasSuffix(r.URL.Path, "/GetUserStatus"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"userStatus": map[string]any{
					"email": label + "@example.com",
					"name":  label,
				},
			})
		default:
			_ = json.NewEncoder(w).Encode(map[string]any{})
		}
	}))
	t.Cleanup(srv.Close)

	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatalf("parse mock LS url: %v", err)
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil || port <= 0 {
		t.Fatalf("parse mock LS port from %q: %v", srv.URL, err)
	}
	return srv, port
}

func TestDualUpstreamGatewayEndToEnd(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", "")
	t.Setenv("ANTIGRAVITY_DATA_DIR", "")
	t.Setenv("MGY_INCLUDE_WORKSPACE_CACHE", "")

	desktopDir := filepath.Join(home, ".gemini", "antigravity")
	cliDir := filepath.Join(home, ".gemini", "antigravity-cli")
	projectsDir := filepath.Join(home, ".gemini", "config", "projects")
	repoDir := filepath.Join(home, "work", "shared-repo")
	for _, d := range []string{desktopDir, cliDir, projectsDir, repoDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", d, err)
		}
	}
	workspaceURI := (&url.URL{Scheme: "file", Path: filepath.ToSlash(repoDir)}).String()
	projectCfg, _ := json.Marshal(map[string]any{
		"id":   "proj-shared-repo",
		"name": "shared-repo",
		"projectResources": map[string]any{
			"resources": []map[string]any{
				{"folderUri": workspaceURI},
			},
		},
	})
	if err := os.WriteFile(filepath.Join(projectsDir, "proj-shared-repo.json"), projectCfg, 0o644); err != nil {
		t.Fatalf("write project config: %v", err)
	}

	var desktopSendHits, cliSendHits atomic.Int32
	var desktopStartHits, cliStartHits atomic.Int32
	_, desktopPort := startMockDualLS(t, "desktop", "csrf-desktop-1", "desk-1111", workspaceURI, &desktopSendHits, &desktopStartHits)
	_, cliPort := startMockDualLS(t, "cli", "csrf-cli-2", "cli-2222", workspaceURI, &cliSendHits, &cliStartHits)

	desktopInsp := &stubScopedDiscoverer{
		scope: inspector.ScopeDesktopOnly,
		cur: &inspector.InstanceInfo{
			PID:        1001,
			Port:       desktopPort,
			CSRFToken:  "csrf-desktop-1",
			IsHealthy:  true,
			AppDataDir: desktopDir,
			IsCLI:      false,
		},
	}
	cliInsp := &stubScopedDiscoverer{
		scope: inspector.ScopeCLIOnly,
		cur: &inspector.InstanceInfo{
			PID:        2002,
			Port:       cliPort,
			CSRFToken:  "csrf-cli-2",
			IsHealthy:  true,
			AppDataDir: cliDir,
			IsCLI:      true,
		},
	}

	desktopProxy := proxy.NewProxy(desktopInsp)
	desktopProxy.SetTargetScope(inspector.ScopeDesktopOnly)
	cliProxy := proxy.NewProxy(cliInsp)
	cliProxy.SetTargetScope(inspector.ScopeCLIOnly)
	t.Cleanup(desktopProxy.Shutdown)
	t.Cleanup(cliProxy.Shutdown)

	// Verify activeQuotaProxy prefers Desktop when online and falls back to CLI when Desktop stops.
	if got := activeQuotaProxy(desktopProxy, cliProxy); got != desktopProxy {
		t.Fatalf("expected activeQuotaProxy to return desktopProxy while online")
	}

	dataDir := t.TempDir()
	authStore, err := auth.NewAuthStore(filepath.Join(dataDir, "auth.json"))
	if err != nil {
		t.Fatalf("NewAuthStore: %v", err)
	}
	t.Cleanup(authStore.Close)

	const testTok = "tok-dual-upstream-e2e"
	if err := authStore.AddDevice(auth.PairedDevice{
		DeviceID:   "dev-dual-test",
		DeviceName: "TestPhone",
		Platform:   "ios",
		TokenHash:  auth.HashToken(testTok),
		CreatedAt:  time.Now(),
	}); err != nil {
		t.Fatalf("AddDevice: %v", err)
	}

	pm := auth.NewPairingManager()
	authHandler := auth.NewAuthHandler(authStore, pm, "127.0.0.1", 58900, false)
	t.Cleanup(authHandler.Close)

	notif := notifier.NewNotifier(config.NotificationConfig{Enabled: false})
	hubMgr, err := hub.NewHub(hub.Options{
		HubID:            "gw-dual-test",
		HubName:          "MyMac",
		LocalDualMode:    true,
		DisableDiscovery: true,
		Proxy:            desktopProxy,
		Inspector:        desktopInsp,
		Notifier:         notif,
		VirtualNodes: []hub.VirtualNodeSpec{
			{
				ID:        hub.LocalCLINodeID,
				Name:      "CLI",
				Version:   Version,
				Handler:   buildVirtualNodeHandler(cliProxy, cliInsp),
				Proxy:     cliProxy,
				Inspector: cliInsp,
			},
		},
	})
	if err != nil {
		t.Fatalf("hub.NewHub(LocalDualMode): %v", err)
	}
	t.Cleanup(hubMgr.Stop)

	if !hubMgr.IsLocalDualMode() {
		t.Fatalf("expected hubMgr.IsLocalDualMode() = true")
	}

	nodeAgent, err := hub.NewNodeAgent(hub.NodeAgentOptions{
		DataDir:           dataDir,
		NodeName:          "MyMac",
		HTTPPort:          58900,
		DisableDiscovery:  true,
		ListenLoopback:    true,
		PassiveStandalone: true,
	})
	if err != nil {
		t.Fatalf("hub.NewNodeAgent: %v", err)
	}

	router := buildRouterWithOptions(authStore, authHandler, desktopProxy, desktopInsp, time.Now(), web.Handler(), auth.AuthPolicy{
		ListenLoopback:    true,
		HubTokenValidator: nodeAgent.ValidateHubRequestToken,
	}, routerOptions{
		HubMgr:    hubMgr,
		NodeAgent: nodeAgent,
		CLIProxy:  cliProxy,
		CLIInsp:   cliInsp,
	})

	doReq := func(method, target string, body []byte, headers map[string]string) *httptest.ResponseRecorder {
		var rdr *bytes.Reader
		if body != nil {
			rdr = bytes.NewReader(body)
		} else {
			rdr = bytes.NewReader(nil)
		}
		req := httptest.NewRequest(method, target, rdr)
		req.Host = "127.0.0.1:58900"
		req.RemoteAddr = "127.0.0.1:54321"
		req.Header.Set("Authorization", "Bearer "+testTok)
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		rr := httptest.NewRecorder()
		router.ServeHTTP(rr, req)
		return rr
	}

	// 1. /readyz is 200 when both are healthy.
	if rr := doReq(http.MethodGet, "/readyz", nil, nil); rr.Code != http.StatusOK {
		t.Fatalf("GET /readyz = %d, body=%s", rr.Code, rr.Body.String())
	}

	// 2. GetAllCascadeTrajectories merges Desktop (unprefixed) + CLI ([CLI] prefix).
	trajRR := doReq(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", []byte(`{}`), map[string]string{
		"Content-Type": "application/json",
	})
	if trajRR.Code != http.StatusOK {
		t.Fatalf("GetAllCascadeTrajectories = %d, body=%s", trajRR.Code, trajRR.Body.String())
	}
	if partial := trajRR.Header().Get("X-Hub-Partial-Nodes"); partial != "" {
		t.Fatalf("unexpected partial nodes header when both online: %q", partial)
	}
	var trajResp struct {
		TrajectorySummaries map[string]struct {
			Summary       string `json:"summary"`
			WorkspaceName string `json:"workspaceName"`
		} `json:"trajectorySummaries"`
	}
	if err := json.Unmarshal(trajRR.Body.Bytes(), &trajResp); err != nil {
		t.Fatalf("decode trajectories: %v", err)
	}
	deskSummary, ok := trajResp.TrajectorySummaries["desk-1111"]
	if !ok {
		t.Fatalf("missing Desktop trajectory desk-1111: %+v", trajResp.TrajectorySummaries)
	}
	cliSummary, ok := trajResp.TrajectorySummaries["cli-2222"]
	if !ok {
		t.Fatalf("missing CLI trajectory cli-2222: %+v", trajResp.TrajectorySummaries)
	}
	if !strings.HasPrefix(cliSummary.WorkspaceName, "[CLI]") {
		t.Fatalf("expected CLI trajectory workspaceName to carry [CLI] prefix, got %q", cliSummary.WorkspaceName)
	}
	if strings.HasPrefix(deskSummary.WorkspaceName, "[") {
		t.Fatalf("expected Desktop trajectory workspaceName unprefixed in single-machine dual mode, got %q", deskSummary.WorkspaceName)
	}

	// 3. SendUserCascadeMessage routes to Desktop vs CLI mock LS cleanly.
	r1 := doReq(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", []byte(`{"cascadeId":"desk-1111"}`), map[string]string{"Content-Type": "application/json"})
	if r1.Code != http.StatusOK || desktopSendHits.Load() != 1 || cliSendHits.Load() != 0 {
		t.Fatalf("Desktop SendUserCascadeMessage routing failed: code=%d deskHits=%d cliHits=%d body=%s", r1.Code, desktopSendHits.Load(), cliSendHits.Load(), r1.Body.String())
	}
	r2 := doReq(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", []byte(`{"cascadeId":"cli-2222"}`), map[string]string{"Content-Type": "application/json"})
	if r2.Code != http.StatusOK || desktopSendHits.Load() != 1 || cliSendHits.Load() != 1 {
		t.Fatalf("CLI SendUserCascadeMessage routing failed: code=%d deskHits=%d cliHits=%d body=%s", r2.Code, desktopSendHits.Load(), cliSendHits.Load(), r2.Body.String())
	}

	// 4. GET /gateway/projects returns Desktop unprefixed & CLI prefixed, and StartCascade disambiguates same folder!
	projRR := doReq(http.MethodGet, "/gateway/projects", nil, nil)
	if projRR.Code != http.StatusOK {
		t.Fatalf("GET /gateway/projects = %d, body=%s", projRR.Code, projRR.Body.String())
	}
	var projResp []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
		URI  string `json:"uri"`
	}
	if err := json.Unmarshal(projRR.Body.Bytes(), &projResp); err != nil {
		t.Fatalf("decode projects: %v (body=%s)", err, projRR.Body.String())
	}
	var cliProjectURI string
	sawDesktopProj := false
	for _, proj := range projResp {
		if proj.Name == "shared-repo" {
			sawDesktopProj = true
		}
		if proj.Name == "[CLI] shared-repo" {
			cliProjectURI = proj.URI
		}
	}
	if !sawDesktopProj || cliProjectURI == "" {
		t.Fatalf("expected both 'shared-repo' and '[CLI] shared-repo' in /gateway/projects, got %+v", projResp)
	}
	startBody, _ := json.Marshal(map[string]any{"workspaceUri": cliProjectURI})
	startRR := doReq(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/StartCascade", startBody, map[string]string{"Content-Type": "application/json"})
	if startRR.Code != http.StatusOK || cliStartHits.Load() != 1 || desktopStartHits.Load() != 0 {
		t.Fatalf("CLI StartCascade routing failed: code=%d deskStarts=%d cliStarts=%d body=%s", startRR.Code, desktopStartHits.Load(), cliStartHits.Load(), startRR.Body.String())
	}

	// 5. Upstream LAN Hub forwarding (X-Mgy-Hub-Forwarded: 1) STILL aggregates both Desktop + CLI in LocalDualMode.
	fwdTrajRR := doReq(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", []byte(`{}`), map[string]string{
		"Content-Type":         "application/json",
		hub.HeaderHubForwarded: "1",
	})
	if fwdTrajRR.Code != http.StatusOK {
		t.Fatalf("forwarded GetAllCascadeTrajectories = %d, body=%s", fwdTrajRR.Code, fwdTrajRR.Body.String())
	}
	if !strings.Contains(fwdTrajRR.Body.String(), "desk-1111") || !strings.Contains(fwdTrajRR.Body.String(), "cli-2222") {
		t.Fatalf("expected forwarded LocalDualMode aggregation to include both Desktop and CLI, got %s", fwdTrajRR.Body.String())
	}

	// 6. LocalDualMode security boundary: LAN Hub mutation endpoints are rejected with 400.
	for _, tc := range []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodPost, "/api/v1/hub/register", `{}`},
		{http.MethodPost, "/gateway/hub/nodes", `{"name":"evil","base_url":"http://192.168.1.2:58900"}`},
		{http.MethodPost, "/gateway/hub/pair/start", `{"target":"192.168.1.2"}`},
		{http.MethodDelete, "/gateway/hub/nodes/" + hub.LocalCLINodeID, ``},
	} {
		rr := doReq(tc.method, tc.path, []byte(tc.body), map[string]string{"Content-Type": "application/json"})
		if rr.Code != http.StatusBadRequest {
			t.Fatalf("%s %s in LocalDualMode = %d (want 400), body=%s", tc.method, tc.path, rr.Code, rr.Body.String())
		}
	}

	// 7. Graceful single-side offline: Desktop goes down, CLI remains up.
	desktopInsp.Set(nil)

	if got := activeQuotaProxy(desktopProxy, cliProxy); got != cliProxy {
		t.Fatalf("expected activeQuotaProxy to fall back to cliProxy when Desktop is offline")
	}
	if rr := doReq(http.MethodGet, "/readyz", nil, nil); rr.Code != http.StatusOK {
		t.Fatalf("GET /readyz when Desktop offline & CLI online = %d (want 200), body=%s", rr.Code, rr.Body.String())
	}
	statusRR := doReq(http.MethodGet, "/gateway/status", nil, nil)
	if statusRR.Code != http.StatusOK || !strings.Contains(statusRR.Body.String(), `"connected"`) {
		t.Fatalf("GET /gateway/status when Desktop offline & CLI online = %d, body=%s", statusRR.Code, statusRR.Body.String())
	}
	// Adaptive PC browser view falls back to PWA when only CLI is online.
	pcRootRR := doReq(http.MethodGet, "/", nil, map[string]string{
		"User-Agent": "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 Chrome/130.0.0.0 Safari/537.36",
	})
	if pcRootRR.Code != http.StatusOK || !strings.Contains(pcRootRR.Body.String(), "Multigravity") {
		t.Fatalf("GET / PC fallback to PWA failed: code=%d", pcRootRR.Code)
	}

	// 8. Reverse: Desktop back online, CLI goes offline -> Desktop trajectories still succeed without partial-node warning.
	desktopInsp.Set(&inspector.InstanceInfo{
		PID:        1001,
		Port:       desktopPort,
		CSRFToken:  "csrf-desktop-1",
		IsHealthy:  true,
		AppDataDir: desktopDir,
	})
	cliInsp.Set(nil)

	trajDesktopOnly := doReq(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", []byte(`{}`), map[string]string{
		"Content-Type": "application/json",
	})
	if trajDesktopOnly.Code != http.StatusOK {
		t.Fatalf("Desktop-only trajectories failed: %d body=%s", trajDesktopOnly.Code, trajDesktopOnly.Body.String())
	}
	if partial := trajDesktopOnly.Header().Get("X-Hub-Partial-Nodes"); partial != "" {
		t.Fatalf("expected no X-Hub-Partial-Nodes when virtual CLI is stopped, got %q", partial)
	}
	if !strings.Contains(trajDesktopOnly.Body.String(), "desk-1111") {
		t.Fatalf("expected Desktop trajectory desk-1111 when CLI is offline, got %s", trajDesktopOnly.Body.String())
	}
}

func TestFormatDualUpstreamBannerDesc(t *testing.T) {
	i18n.SetLang("zh")
	t.Cleanup(func() { i18n.SetLang("en") })

	desk := &inspector.InstanceInfo{PID: 111, Port: 42100, IsHealthy: true}
	cli := &inspector.InstanceInfo{PID: 222, Port: 43200, IsHealthy: true, IsCLI: true}
	sup := &inspector.CLISupervisorStatus{State: inspector.CLISupervisorRunning, PID: 222}

	both := formatDualUpstreamBannerDesc(desk, "", cli, "", sup)
	if !strings.Contains(both, "双上游") || !strings.Contains(both, "111") || !strings.Contains(both, "222") || !strings.Contains(both, "托管 CLI") {
		t.Fatalf("unexpected zh dual banner: %q", both)
	}

	i18n.SetLang("en")
	deskOnly := formatDualUpstreamBannerDesc(desk, "", nil, "", nil)
	if !strings.Contains(deskOnly, "Dual Upstream") || !strings.Contains(deskOnly, "111") || !strings.Contains(deskOnly, "Waiting") {
		t.Fatalf("unexpected en dual banner: %q", deskOnly)
	}
}
