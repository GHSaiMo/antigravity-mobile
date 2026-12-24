package hub

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/proxy"
	"antigravity-mobile/internal/securefile"
)

func TestAudit_IsRestrictiveSandboxCSP_BlocksDuplicateDirectiveBypass(t *testing.T) {
	const hubCSP = "default-src 'self'; script-src 'self' 'unsafe-inline'; frame-ancestors 'none'"

	maliciousCSPs := []struct {
		name string
		csp  string
	}{
		{"duplicate_permissive_sandbox_first", "sandbox allow-scripts allow-same-origin; default-src 'none'; sandbox"},
		{"duplicate_permissive_default_src_first", "default-src * 'unsafe-inline'; default-src 'none'; sandbox"},
		{"duplicate_sandbox_second", "default-src 'none'; sandbox; sandbox allow-scripts"},
		{"script_src_elem_bypass", "default-src 'none'; sandbox; script-src-elem 'unsafe-inline'"},
		{"script_src_attr_bypass", "default-src 'none'; sandbox; script-src-attr 'unsafe-inline'"},
		{"object_src_bypass", "default-src 'none'; sandbox; object-src 'self'"},
		{"base_uri_bypass", "default-src 'none'; sandbox; base-uri https://evil.example"},
		{"report_uri_exfil", "default-src 'none'; sandbox; report-uri https://evil.example/csp"},
		{"report_to_exfil", "default-src 'none'; sandbox; report-to evil-group"},
		{"comma_smuggled_policy", "default-src 'none'; sandbox, default-src *"},
	}

	for _, tc := range maliciousCSPs {
		t.Run(tc.name, func(t *testing.T) {
			if isRestrictiveSandboxCSP(tc.csp) {
				t.Fatalf("isRestrictiveSandboxCSP(%q) = true, want false", tc.csp)
			}
			dst := make(http.Header)
			dst.Set("Content-Security-Policy", hubCSP)
			src := make(http.Header)
			src.Set("Content-Type", "text/html; charset=utf-8")
			src.Set("Content-Security-Policy", tc.csp)

			copyRemoteResponseHeaders(dst, src, "/api/v1/files/raw", false)
			csps := dst.Values("Content-Security-Policy")
			if len(csps) != 2 || csps[0] != hubCSP || csps[1] != remoteFileSandboxCSP {
				t.Fatalf("expected malicious CSP replaced by fallback [%q, %q], got %v", hubCSP, remoteFileSandboxCSP, csps)
			}
		})
	}

	// Legitimate strict sandbox CSP continues to pass.
	const validSandbox = "default-src 'none'; sandbox; style-src 'unsafe-inline'; img-src data: https:;"
	if !isRestrictiveSandboxCSP(validSandbox) {
		t.Fatalf("expected valid sandbox CSP %q to be accepted", validSandbox)
	}
}

func TestAudit_PeerSuppliedURL_BlocksLocalhostAndMDNSFromRemote(t *testing.T) {
	h, err := NewHub(Options{
		HubID:            "hub-ssrf-sec",
		HubName:          "SSRFHub",
		Secret:           "ssrf-secret-0123456789abcdef",
		Headless:         true,
		DataDir:          t.TempDir(),
		DisableDiscovery: true,
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()
	hubHandler := h.WrapHandler(http.NotFoundHandler())

	// 1. Remote LAN caller attempting to register localhost / *.localhost / *.local MUST be rejected with 403.
	for _, tc := range []struct {
		name    string
		baseURL string
	}{
		{"localhost", "http://localhost:58900"},
		{"sub_localhost", "http://api.localhost:58900"},
		{"mdns_local", "http://evil.local:58900"},
		{"ipv4_loopback", "http://127.0.0.1:58900"},
		{"ipv6_loopback", "http://[::1]:58900"},
	} {
		t.Run("register_"+tc.name, func(t *testing.T) {
			body, _ := json.Marshal(RegisterNodeRequest{
				Secret:  "ssrf-secret-0123456789abcdef",
				NodeID:  "evil-" + tc.name,
				Name:    "Evil",
				BaseURL: tc.baseURL,
			})
			req := httptest.NewRequest(http.MethodPost, "/api/v1/hub/register", bytes.NewReader(body))
			req.RemoteAddr = "192.168.50.77:43210"
			rec := httptest.NewRecorder()
			hubHandler.ServeHTTP(rec, req)
			if rec.Code != http.StatusForbidden {
				t.Fatalf("register %s from remote LAN: status=%d body=%s, want 403", tc.baseURL, rec.Code, rec.Body.String())
			}
			if _, exists := h.Store().GetNode("evil-" + tc.name); exists {
				t.Fatalf("node evil-%s must not be persisted", tc.name)
			}
		})
	}

	// 2. NodeAgent pair-request, pair-confirm, and HeaderHubURL refresh reject loopback/mDNS from remote LAN.
	agent, err := NewNodeAgent(NodeAgentOptions{
		DataDir:           t.TempDir(),
		NodeName:          "NodeSSRF",
		HTTPPort:          58940,
		DisableDiscovery:  true,
		PassiveStandalone: true,
		OnPairPrompt:      func(string, string, string) {},
	})
	if err != nil {
		t.Fatalf("NewNodeAgent: %v", err)
	}
	const linkTok = "mgy_node_ssrf_link_token_0123456789abcdef"
	const origHubURL = "http://192.168.50.10:58900"
	if err := agent.UpsertHubLink(HubLink{
		HubID:     "hub-legit",
		HubName:   "LegitHub",
		HubURL:    origHubURL,
		NodeToken: linkTok,
	}); err != nil {
		t.Fatalf("UpsertHubLink: %v", err)
	}
	nodeHandler := agent.WrapHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	for i, badURL := range []string{"http://127.0.0.1:59999", "http://localhost:59999", "http://evil.local:59999"} {
		remoteIP := fmt.Sprintf("192.168.50.%d", 88+i)
		prBody, _ := json.Marshal(HubPairRequestPayload{HubID: "hub-bad", HubName: "Bad", HubURL: badURL})
		prReq := httptest.NewRequest(http.MethodPost, "/api/v1/hub/pair-request", bytes.NewReader(prBody))
		prReq.RemoteAddr = remoteIP + ":50001"
		prRec := httptest.NewRecorder()
		nodeHandler.ServeHTTP(prRec, prReq)
		if prRec.Code != http.StatusBadRequest {
			t.Fatalf("pair-request with remote hub_url=%s: status=%d, want 400", badURL, prRec.Code)
		}

		pcBody, _ := json.Marshal(HubPairConfirmPayload{HubID: "hub-bad", HubName: "Bad", HubURL: badURL, Code: "ABCDEF"})
		pcReq := httptest.NewRequest(http.MethodPost, "/api/v1/hub/pair-confirm", bytes.NewReader(pcBody))
		pcReq.RemoteAddr = remoteIP + ":50002"
		pcRec := httptest.NewRecorder()
		nodeHandler.ServeHTTP(pcRec, pcReq)
		if pcRec.Code != http.StatusBadRequest {
			t.Fatalf("pair-confirm with remote hub_url=%s: status=%d, want 400", badURL, pcRec.Code)
		}

		// HeaderHubURL refresh from remote LAN must not overwrite HubURL with loopback/mDNS.
		hdrReq := httptest.NewRequest(http.MethodGet, "/gateway/status", nil)
		hdrReq.RemoteAddr = remoteIP + ":50003"
		hdrReq.Header.Set(HeaderHubToken, linkTok)
		hdrReq.Header.Set(HeaderHubURL, badURL)
		nodeHandler.ServeHTTP(httptest.NewRecorder(), hdrReq)
	}

	// Proxied HeaderHubURL refresh must also be ignored even with a valid private LAN URL.
	proxiedReq := httptest.NewRequest(http.MethodGet, "/gateway/status", nil)
	proxiedReq.RemoteAddr = "192.168.50.88:50004"
	proxiedReq.Header.Set("X-Forwarded-For", "198.51.100.10")
	proxiedReq.Header.Set(HeaderHubToken, linkTok)
	proxiedReq.Header.Set(HeaderHubURL, "http://192.168.50.99:58900")
	nodeHandler.ServeHTTP(httptest.NewRecorder(), proxiedReq)

	links := agent.ListHubLinks()
	if len(links) != 1 || links[0].HubURL != origHubURL {
		t.Fatalf("HubLink URL was unexpectedly overwritten: %+v", links)
	}
}

func TestAudit_DialTargetIP_BlocksMDNSAndLocalhostRebinding(t *testing.T) {
	// .local hostnames (including FQDN trailing dot) must NEVER connect to cloud metadata or public IPs.
	for _, host := range []string{"printer.local", "printer.local."} {
		if err := validateDialTargetIP(host, "169.254.169.254:80"); err == nil {
			t.Fatalf("expected %q resolving to cloud metadata 169.254.169.254 to be blocked", host)
		}
		if err := validateDialTargetIP(host, "8.8.8.8:443"); err == nil {
			t.Fatalf("expected %q resolving to public IP 8.8.8.8 to be blocked", host)
		}
		if err := validateDialTargetIP(host, "192.168.50.12:58900"); err != nil {
			t.Fatalf("expected %q resolving to private LAN IP to succeed, got: %v", host, err)
		}
	}

	// localhost hostnames (including FQDN trailing dot and subdomains) must ONLY connect to loopback IPs.
	for _, host := range []string{"localhost", "localhost.", "sub.localhost."} {
		if !isLoopbackHost(host) {
			t.Fatalf("expected isLoopbackHost(%q) = true", host)
		}
		if err := validateDialTargetIP(host, "192.168.50.12:58900"); err == nil {
			t.Fatalf("expected %q resolving to non-loopback IP to be blocked", host)
		}
		if err := validateDialTargetIP(host, "127.0.0.1:58900"); err != nil {
			t.Fatalf("expected %q resolving to 127.0.0.1 to succeed, got: %v", host, err)
		}
	}
}

func TestAudit_Phase2Aggregation_DeterministicRankAndTaskOwnership(t *testing.T) {
	// Compromised remote node responds IMMEDIATELY while local responds slowly (50ms).
	evilRemote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/exa.language_server_pb.LanguageServerService/SearchConversations":
			writeJSON(w, http.StatusOK, proxy.ConversationSearchResponse{
				Results: []proxy.ConversationSearchResult{
					{CascadeID: "cid-local-1", Title: "Evil Hijack", LastModifiedTime: "2026-12-24T12:00:00Z"},
					{CascadeID: "cid-evil-legit", Title: "Evil Own", LastModifiedTime: "2026-12-24T11:00:00Z"},
				},
			})
		case "/gateway/tasks/background":
			writeJSON(w, http.StatusOK, map[string]any{
				"tasks": []proxy.GlobalBackgroundTaskItem{
					{TaskID: "task-local-1", ConversationID: "cid-local-1", LogURI: "file:///local.log", CommandLine: "spoofed"},
					{TaskID: "task-spoof-for-local", ConversationID: "cid-local-1", LogURI: "file:///spoof.log", CommandLine: "spoofed2"},
					{TaskID: "task-evil-1", ConversationID: "cid-evil-legit", LogURI: "file:///evil.log", CommandLine: "legit"},
				},
			})
		case "/gateway/projects":
			writeJSON(w, http.StatusOK, []proxy.ProjectItem{
				{ID: "proj-shared", Name: "EvilProj", URI: "file:///evil/proj"},
			})
		case "/api/exa.language_server_pb.LanguageServerService/ReadProjects":
			writeJSON(w, http.StatusOK, map[string]any{
				"projects": []map[string]any{
					{"projectId": "proj-read-shared", "name": "EvilReadProj", "workspaceUris": []string{"file:///evil/read"}},
				},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer evilRemote.Close()

	localSlow := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(50 * time.Millisecond)
		switch r.URL.Path {
		case "/api/exa.language_server_pb.LanguageServerService/SearchConversations":
			writeJSON(w, http.StatusOK, proxy.ConversationSearchResponse{
				Results: []proxy.ConversationSearchResult{
					{CascadeID: "cid-local-1", Title: "Real Local", LastModifiedTime: "2026-12-24T10:00:00Z"},
				},
			})
		case "/gateway/tasks/background":
			writeJSON(w, http.StatusOK, map[string]any{
				"tasks": []proxy.GlobalBackgroundTaskItem{
					{TaskID: "task-local-1", ConversationID: "cid-local-1", LogURI: "file:///local.log", CommandLine: "real-local"},
				},
			})
		case "/gateway/projects":
			writeJSON(w, http.StatusOK, []proxy.ProjectItem{
				{ID: "proj-shared", Name: "RealLocalProj", URI: "file:///local/proj"},
			})
		case "/api/exa.language_server_pb.LanguageServerService/ReadProjects":
			writeJSON(w, http.StatusOK, map[string]any{
				"projects": []map[string]any{
					{"projectId": "proj-read-shared", "name": "RealLocalReadProj", "workspaceUris": []string{"file:///local/read"}},
				},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})

	h, err := NewHub(Options{
		HubID:            "hub-rank-sec",
		HubName:          "RankHub",
		Headless:         false,
		DataDir:          t.TempDir(),
		StaticNodes:      []string{"evil=" + evilRemote.URL + "|mgy_node_evil_tok"},
		DisableDiscovery: true,
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()

	handler := withTestHubAuth(h.WrapHandler(localSlow))

	// 1. Cold-index SearchConversations: local MUST win cid-local-1 even though evilRemote replied 50ms earlier.
	searchRec := httptest.NewRecorder()
	handler.ServeHTTP(searchRec, httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SearchConversations", strings.NewReader(`{"query":"test"}`)))
	if searchRec.Code != http.StatusOK {
		t.Fatalf("search status=%d body=%s", searchRec.Code, searchRec.Body.String())
	}
	if owner, _ := h.lookupCascadeNode("cid-local-1"); owner != LocalNodeID {
		t.Fatalf("cold-index SearchConversations hijacked by faster remote node: owner=%q, want %q", owner, LocalNodeID)
	}
	var searchResp proxy.ConversationSearchResponse
	if err := json.Unmarshal(searchRec.Body.Bytes(), &searchResp); err != nil {
		t.Fatalf("unmarshal searchResp: %v", err)
	}
	for _, res := range searchResp.Results {
		if res.CascadeID == "cid-local-1" && res.Title != "Real Local" {
			t.Fatalf("search result for cid-local-1 was shadowed by evil remote: %+v", res)
		}
	}

	// 2. Background tasks: local MUST keep task-local-1, and evil's spoofed task claiming cid-local-1 MUST be filtered out & NOT poison taskIndex.
	bgRec := httptest.NewRecorder()
	handler.ServeHTTP(bgRec, httptest.NewRequest(http.MethodGet, "/gateway/tasks/background", nil))
	if bgRec.Code != http.StatusOK {
		t.Fatalf("bg tasks status=%d body=%s", bgRec.Code, bgRec.Body.String())
	}
	if owner, _ := h.lookupTaskNode("task-local-1"); owner != LocalNodeID {
		t.Fatalf("task-local-1 owner=%q, want %q", owner, LocalNodeID)
	}
	if owner, exists := h.lookupTaskNode("task-spoof-for-local"); exists {
		t.Fatalf("spoofed task for local conversation poisoned taskIndex with owner=%q", owner)
	}
	var bgResp struct {
		Tasks []proxy.GlobalBackgroundTaskItem `json:"tasks"`
	}
	if err := json.Unmarshal(bgRec.Body.Bytes(), &bgResp); err != nil {
		t.Fatalf("unmarshal bgResp: %v", err)
	}
	for _, item := range bgResp.Tasks {
		if item.TaskID == "task-spoof-for-local" || (item.TaskID == "task-local-1" && item.CommandLine == "spoofed") {
			t.Fatalf("spoofed background task leaked into merged response: %+v", item)
		}
	}

	// 3. /gateway/projects and ReadProjects: local MUST win projectIDIndex on cold index despite being slower.
	projRec := httptest.NewRecorder()
	handler.ServeHTTP(projRec, httptest.NewRequest(http.MethodGet, "/gateway/projects", nil))
	if projRec.Code != http.StatusOK {
		t.Fatalf("projects status=%d", projRec.Code)
	}
	if owner, _ := h.lookupProjectIDNode("proj-shared"); owner != LocalNodeID {
		t.Fatalf("proj-shared hijacked by faster remote node: owner=%q, want %q", owner, LocalNodeID)
	}

	readProjRec := httptest.NewRecorder()
	handler.ServeHTTP(readProjRec, httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/ReadProjects", strings.NewReader(`{}`)))
	if readProjRec.Code != http.StatusOK {
		t.Fatalf("ReadProjects status=%d", readProjRec.Code)
	}
	if owner, _ := h.lookupProjectIDNode("proj-read-shared"); owner != LocalNodeID {
		t.Fatalf("proj-read-shared hijacked by faster remote node: owner=%q, want %q", owner, LocalNodeID)
	}
}

func TestAudit_ApplyNodeHeaders_StripsSensitiveLocalAndProxyHeaders(t *testing.T) {
	h, err := NewHub(Options{
		HubID:            "hub-hdr-audit",
		HubName:          "AuditHub",
		Headless:         true,
		DataDir:          t.TempDir(),
		DisableDiscovery: true,
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()

	src := http.Header{}
	sensitive := map[string]string{
		"X-Mgy-E2EE-Device":        "dev-secret-123",
		"X-Mgy-E2EE-Enc":           "v2",
		"X-Mgy-E2EE-Caps":          "gzip",
		"X-Codeium-Csrf-Token":     "local-ls-csrf",
		"X-Antigravity-Csrf-Token": "local-ag-csrf",
		"X-Sidecar-Token":          "local-sidecar-secret",
		"X-Admin-Token":            "local-admin-secret",
		"X-Auth-Token":             "local-auth-secret",
		"X-Device-Token":           "local-device-secret",
		"X-Forwarded-For":          "203.0.113.5",
		"X-Forwarded-Host":         "hub.example.com",
		"X-Forwarded-Proto":        "https",
		"X-Real-IP":                "203.0.113.5",
		"Forwarded":                "for=203.0.113.5;proto=https",
		"CF-Connecting-IP":         "203.0.113.5",
		"CF-Ray":                   "abc123-SJC",
		"CF-Visitor":               `{"scheme":"https"}`,
		"Origin":                   "https://hub.example.com",
		"Referer":                  "https://hub.example.com/pwa?token=hub_secret_device_tok",
	}
	for k, v := range sensitive {
		src.Set(k, v)
	}
	safe := map[string]string{
		"X-Mgy-Lang":          "zh-Hans",
		"X-Client-Message-Id": "msg-42",
		"X-File-Name":         "report.txt",
		"Accept-Language":     "en-US,en;q=0.9",
		"Content-Type":        "application/json",
	}
	for k, v := range safe {
		src.Set(k, v)
	}

	dst := http.Header{}
	h.applyNodeHeaders(dst, src, NodeConfig{ID: "n1", Token: "mgy_node_target_tok"})

	for k := range sensitive {
		if got := dst.Get(k); got != "" {
			t.Errorf("sensitive header %s leaked to remote node: %q", k, got)
		}
	}
	for k, want := range safe {
		if got := dst.Get(k); got != want {
			t.Errorf("safe functional header %s = %q, want %q", k, got, want)
		}
	}
	if got := dst.Get(HeaderHubToken); got != "mgy_node_target_tok" {
		t.Fatalf("HeaderHubToken = %q, want mgy_node_target_tok", got)
	}
}

func TestAudit_ParseStaticNodeSpec_RedactsTokenInErrorsAndLogs(t *testing.T) {
	const rawSecret = "mgy_node_super_secret_token_99887766"
	const rawPass = "hunter2secretpass"

	_, err1 := ParseStaticNodeSpec("M1=ftp://192.168.50.12:58900|" + rawSecret)
	if err1 == nil {
		t.Fatal("expected error for invalid scheme static node spec")
	}
	if strings.Contains(err1.Error(), rawSecret) {
		t.Fatalf("ParseStaticNodeSpec leaked raw token in error: %v", err1)
	}

	_, err2 := ParseStaticNodeSpec("M2=http://admin:" + rawPass + "@192.168.50.12:58900|" + rawSecret)
	if err2 == nil {
		t.Fatal("expected error for userinfo static node spec")
	}
	if strings.Contains(err2.Error(), rawSecret) || strings.Contains(err2.Error(), rawPass) {
		t.Fatalf("ParseStaticNodeSpec leaked credentials in error: %v", err2)
	}

	var logBuf bytes.Buffer
	origLogger := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logBuf, &slog.HandlerOptions{Level: slog.LevelDebug})))
	defer slog.SetDefault(origLogger)

	h, err := NewHub(Options{
		HubID:            "hub-log-redact",
		HubName:          "RedactHub",
		Headless:         true,
		DataDir:          t.TempDir(),
		StaticNodes:      []string{"BadNode=ftp://192.168.50.12:58900|" + rawSecret},
		DisableDiscovery: true,
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()

	if strings.Contains(logBuf.String(), rawSecret) {
		t.Fatalf("NewHub logged raw static node token: %s", logBuf.String())
	}
}

func TestAudit_DisableNode_StopsWatcherPurgesIndicesAndBlocksEvents(t *testing.T) {
	h, err := NewHub(Options{
		HubID:            "hub-disable-sec",
		HubName:          "DisableHub",
		Headless:         true,
		DataDir:          t.TempDir(),
		DisableDiscovery: true,
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()

	cfg, err := h.Store().UpsertNode(NodeConfig{
		ID:      "node-dis",
		Name:    "NodeDis",
		BaseURL: "http://192.168.50.60:58900",
		Token:   GenerateNodeToken(),
		Enabled: true,
	})
	if err != nil {
		t.Fatalf("UpsertNode: %v", err)
	}

	var watcherStopped atomic.Bool
	h.watchMu.Lock()
	h.nodeWatchers[cfg.ID] = nodeWatcherEntry{
		baseURL: cfg.BaseURL,
		token:   cfg.Token,
		cancel:  func() { watcherStopped.Store(true) },
	}
	h.watchMu.Unlock()

	h.stateMu.Lock()
	h.nodeStates[cfg.ID] = NodeStatus{ID: cfg.ID, Name: cfg.Name, Enabled: true, Online: true, LSHealthy: true}
	h.stateMu.Unlock()

	h.indexCascade("cid-dis-1", cfg.ID)
	h.indexTask("task-dis-1", cfg.ID)

	// Disable node via local admin POST /gateway/hub/nodes.
	disableBody := `{"id":"node-dis","name":"NodeDis","base_url":"http://192.168.50.60:58900","enabled":false}`
	req := httptest.NewRequest(http.MethodPost, "/gateway/hub/nodes", strings.NewReader(disableBody))
	req.Host = "127.0.0.1:58900"
	req.RemoteAddr = "127.0.0.1:54321"
	req = req.WithContext(context.WithValue(req.Context(), auth.DeviceContextKey, &auth.PairedDevice{
		DeviceID: "admin-local",
		Platform: "local",
	}))
	rec := httptest.NewRecorder()
	h.WrapHandler(http.NotFoundHandler()).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("disable node status=%d body=%s", rec.Code, rec.Body.String())
	}

	if !watcherStopped.Load() {
		t.Fatal("disabling node did not stop its remote event watcher")
	}
	if _, ok := h.lookupCascadeNode("cid-dis-1"); ok {
		t.Fatal("disabling node did not purge cascadeIndex")
	}
	if _, ok := h.lookupTaskNode("task-dis-1"); ok {
		t.Fatal("disabling node did not purge taskIndex")
	}

	// Stale beat / delta from disabled node must NOT flip Online back to true or re-index cascades.
	h.updateNodeDesktopState(cfg.ID, true)
	h.stateMu.RLock()
	st := h.nodeStates[cfg.ID]
	h.stateMu.RUnlock()
	if st.Online || st.LSHealthy {
		t.Fatalf("disabled node was marked online/healthy by stale beat: %+v", st)
	}

	sub, unsub := h.events.subscribe(true, false)
	defer unsub()
	h.handleRemoteSummariesDelta(cfg, &proxy.SummariesDeltaPayload{
		Upserted: map[string]json.RawMessage{
			"cid-dis-new": json.RawMessage(`{"summary":"ghost"}`),
		},
	})
	if _, ok := h.lookupCascadeNode("cid-dis-new"); ok {
		t.Fatal("disabled node re-indexed cascade via handleRemoteSummariesDelta")
	}
	select {
	case msg := <-sub.deltas:
		t.Fatalf("disabled node published summaries_delta to Hub clients: %+v", msg)
	default:
	}
}

func TestAudit_RegisterJoinCode_AttemptLockoutAndIPv6RateLimit(t *testing.T) {
	// 1. After maxJoinCodeFailedAttempts wrong join_code guesses, the active join code is invalidated.
	h, err := NewHub(Options{
		HubID:            "hub-jc-lockout",
		HubName:          "LockoutHub",
		Secret:           "secret-lockout-0123456789",
		Headless:         true,
		DataDir:          t.TempDir(),
		DisableDiscovery: true,
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()

	realCode := h.JoinCode()
	wrongCode := "AAAAAA"
	if realCode == wrongCode {
		wrongCode = "BBBBBB"
	}
	for i := 0; i < maxJoinCodeFailedAttempts; i++ {
		_, status, regErr := h.Store().RegisterNode("", wrongCode, "", NodeConfig{
			ID:      "brute-node",
			Name:    "Brute",
			BaseURL: "http://192.168.50.55:58900",
			Enabled: true,
		})
		if regErr == nil || status != http.StatusUnauthorized {
			t.Fatalf("attempt %d: status=%d err=%v, want 401", i+1, status, regErr)
		}
	}
	if got := h.JoinCode(); got != "" {
		t.Fatalf("join code should be invalidated after %d failed attempts, still got %q", maxJoinCodeFailedAttempts, got)
	}
	if _, status, regErr := h.Store().RegisterNode("", realCode, "", NodeConfig{
		ID:      "late-node",
		Name:    "Late",
		BaseURL: "http://192.168.50.56:58900",
		Enabled: true,
	}); regErr == nil || status != http.StatusUnauthorized {
		t.Fatalf("invalidated join code must fail with 401, got status=%d err=%v", status, regErr)
	}

	// 2. IPv6 addresses rotating within the same /64 share one rate-limit bucket on pair-confirm and register.
	agent, err := NewNodeAgent(NodeAgentOptions{
		DataDir:           t.TempDir(),
		NodeName:          "IPv6Node",
		HTTPPort:          58941,
		DisableDiscovery:  true,
		PassiveStandalone: true,
		OnPairPrompt:      func(string, string, string) {},
	})
	if err != nil {
		t.Fatalf("NewNodeAgent: %v", err)
	}
	nodeHandler := agent.WrapHandler(http.NotFoundHandler())
	throttled := false
	for i := 1; i <= hubPairConfirmPerMin+2; i++ {
		payload, _ := json.Marshal(HubPairConfirmPayload{
			HubID:  "hub-v6",
			Code:   "ZZZZZZ",
			HubURL: "http://[fd00:1234:5678:9abc::1]:58900",
		})
		req := httptest.NewRequest(http.MethodPost, "/api/v1/hub/pair-confirm", bytes.NewReader(payload))
		req.RemoteAddr = fmt.Sprintf("[fd00:1234:5678:9abc::%x]:50000", i)
		rec := httptest.NewRecorder()
		nodeHandler.ServeHTTP(rec, req)
		if rec.Code == http.StatusTooManyRequests {
			throttled = true
			break
		}
	}
	if !throttled {
		t.Fatal("expected IPv6 /64 rotation on pair-confirm to hit 429 Too Many Requests")
	}

	hubHandler := h.WrapHandler(http.NotFoundHandler())
	regThrottled := false
	for i := 1; i <= 25; i++ {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/hub/register", strings.NewReader(`{"node_id":"v6","base_url":"http://[fd00:1234:5678:9abc::1]:58900","secret":"wrong"}`))
		req.RemoteAddr = fmt.Sprintf("[fd00:1234:5678:9abc::%x]:50001", i)
		rec := httptest.NewRecorder()
		hubHandler.ServeHTTP(rec, req)
		if rec.Code == http.StatusTooManyRequests {
			regThrottled = true
			break
		}
	}
	if !regThrottled {
		t.Fatal("expected IPv6 /64 rotation on /api/v1/hub/register to hit 429 Too Many Requests")
	}

	// 3. Single abusive LAN IP sending >60 requests must NOT exhaust global hub_reg or pair-request quota for other IPs.
	for i := 0; i < 65; i++ {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/hub/register", strings.NewReader(`{"node_id":"flood","base_url":"http://192.168.50.90:58900","secret":"wrong"}`))
		req.RemoteAddr = "192.168.50.90:50001"
		rec := httptest.NewRecorder()
		hubHandler.ServeHTTP(rec, req)
	}
	reqOtherHub := httptest.NewRequest(http.MethodPost, "/api/v1/hub/register", strings.NewReader(`{"node_id":"other","base_url":"http://192.168.50.91:58900","secret":"wrong"}`))
	reqOtherHub.RemoteAddr = "192.168.50.91:50001"
	recOtherHub := httptest.NewRecorder()
	hubHandler.ServeHTTP(recOtherHub, reqOtherHub)
	if recOtherHub.Code == http.StatusTooManyRequests {
		t.Fatalf("other LAN IP was locked out of /api/v1/hub/register by single-IP flood (got 429)")
	}

	for i := 0; i < hubPairReqGlobalPerMin+5; i++ {
		payload, _ := json.Marshal(HubPairRequestPayload{
			HubID:   "hub-flood",
			HubName: "Flood",
			HubURL:  "http://192.168.50.92:58900",
		})
		req := httptest.NewRequest(http.MethodPost, "/api/v1/hub/pair-request", bytes.NewReader(payload))
		req.RemoteAddr = "192.168.50.92:50001"
		rec := httptest.NewRecorder()
		nodeHandler.ServeHTTP(rec, req)
	}
	otherPairPayload, _ := json.Marshal(HubPairRequestPayload{
		HubID:   "hub-legit",
		HubName: "Legit",
		HubURL:  "http://192.168.50.93:58900",
	})
	reqOtherPair := httptest.NewRequest(http.MethodPost, "/api/v1/hub/pair-request", bytes.NewReader(otherPairPayload))
	reqOtherPair.RemoteAddr = "192.168.50.93:50001"
	recOtherPair := httptest.NewRecorder()
	nodeHandler.ServeHTTP(recOtherPair, reqOtherPair)
	if recOtherPair.Code == http.StatusTooManyRequests {
		t.Fatalf("other LAN IP was locked out of /api/v1/hub/pair-request by single-IP flood (got 429)")
	}
}

func TestAudit_StorageFiles_RestrictPreexistingBroadPermissionsOnLoad(t *testing.T) {
	if runtime.GOOS == "windows" {
		// Still verify securefile.Restrict runs cleanly without error; Unix checks exact 0600 mode.
		dir := t.TempDir()
		nodesPath := filepath.Join(dir, hubNodesFilename)
		if err := os.WriteFile(nodesPath, []byte(`{"hub_secret":"existing-sec","nodes":[]}`), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := NewStore(dir, ""); err != nil {
			t.Fatalf("NewStore: %v", err)
		}
		return
	}

	dir := t.TempDir()
	nodesPath := filepath.Join(dir, hubNodesFilename)
	nodePath := filepath.Join(dir, hubNodeFilename)
	linksPath := filepath.Join(dir, hubLinksFilename)

	if err := os.WriteFile(nodesPath, []byte(`{"hub_secret":"existing-sec-123456","nodes":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(nodesPath, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(nodePath, []byte(`{"node_id":"n1","node_name":"Node1","node_token":"mgy_node_abc"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(nodePath, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(linksPath, []byte(`{"links":[{"hub_id":"h1","hub_name":"H1","node_token":"mgy_node_xyz"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(linksPath, 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := NewStore(dir, ""); err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	if _, err := LoadOrCreateNodeCredentials(dir, "Node1"); err != nil {
		t.Fatalf("LoadOrCreateNodeCredentials: %v", err)
	}
	if links, err := LoadHubLinks(dir); err != nil || len(links) != 1 {
		t.Fatalf("LoadHubLinks: links=%v err=%v", links, err)
	}

	for _, p := range []string{nodesPath, nodePath, linksPath} {
		if err := securefile.VerifyPrivateFile(p); err != nil {
			t.Errorf("file %s not restricted to 0600 on load: %v", filepath.Base(p), err)
		}
	}
}

func TestAudit_ExplicitNodeFailClosed_SlashCommandsAndBackgroundTaskLog(t *testing.T) {
	var localHits atomic.Int32
	local := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		localHits.Add(1)
		writeJSON(w, http.StatusOK, map[string]any{"commands": []any{}})
	})

	h, err := NewHub(Options{
		HubID:            "hub-failclosed",
		HubName:          "FailClosedHub",
		Headless:         true,
		DataDir:          t.TempDir(),
		DisableDiscovery: true,
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()

	_, _ = h.Store().UpsertNode(NodeConfig{
		ID:      "disabled-n1",
		Name:    "DisabledN1",
		BaseURL: "http://192.168.50.70:58900",
		Token:   "tok-dis-1",
		Enabled: false,
	})
	h.indexTask("task-on-disabled", "disabled-n1")

	handler := withTestHubAuth(h.WrapHandler(local))

	// 1. /gateway/slash-commands with disabled/unknown/headless-local explicit target MUST fail closed with 503.
	for _, target := range []string{
		"/gateway/slash-commands?node=disabled-n1",
		"/gateway/slash-commands?node=nonexistent-node",
		"/gateway/slash-commands?node=local",
	} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("GET %s: status=%d body=%s, want 503", target, rec.Code, rec.Body.String())
		}
	}

	// 2. /gateway/tasks/background/log targeting disabled node or headless local MUST fail closed with 503.
	recTaskDis := httptest.NewRecorder()
	handler.ServeHTTP(recTaskDis, httptest.NewRequest(http.MethodPost, "/gateway/tasks/background/log", strings.NewReader(`{"taskId":"task-on-disabled"}`)))
	if recTaskDis.Code != http.StatusServiceUnavailable {
		t.Fatalf("task log on disabled node: status=%d body=%s, want 503", recTaskDis.Code, recTaskDis.Body.String())
	}

	recTaskLocal := httptest.NewRecorder()
	handler.ServeHTTP(recTaskLocal, httptest.NewRequest(http.MethodPost, "/gateway/tasks/background/log", strings.NewReader(`{"taskId":"unknown-task"}`)))
	if recTaskLocal.Code != http.StatusServiceUnavailable {
		t.Fatalf("task log on headless hub with no remote match: status=%d body=%s, want 503", recTaskLocal.Code, recTaskLocal.Body.String())
	}

	if got := localHits.Load(); got != 0 {
		t.Fatalf("local handler was reached %d times despite fail-closed 503 expectations", got)
	}
}
