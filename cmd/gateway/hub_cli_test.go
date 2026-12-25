package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/hub"
	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/proxy"
	"antigravity-mobile/internal/testutil"
	"antigravity-mobile/web"
)

type noopInspector struct{}

func (noopInspector) Current() *inspector.InstanceInfo      { return nil }
func (noopInspector) Scan() *inspector.InstanceInfo         { return nil }
func (noopInspector) Start()                                {}
func (noopInspector) Stop()                                 {}
func (noopInspector) OnUpdate(func(inspector.InstanceInfo)) {}

func TestBuildRouterWithHubAuthAndRegistration(t *testing.T) {
	tmp := testutil.TempHome(t)

	authStore, err := auth.NewAuthStore(filepath.Join(tmp, "devices.json"))
	if err != nil {
		t.Fatalf("NewAuthStore: %v", err)
	}
	defer authStore.Close()

	insp := noopInspector{}
	p := proxy.NewProxy(insp)
	pairingMgr := auth.NewPairingManager()
	authHandler := auth.NewAuthHandler(authStore, pairingMgr, "127.0.0.1", 58900, false)
	defer authHandler.Close()

	hubMgr, err := hub.NewHub(hub.Options{
		HubID:            "hub-router-test",
		HubName:          "HubTest",
		Headless:         true,
		DataDir:          tmp,
		Secret:           "router-hub-secret",
		DisableDiscovery: true,
		Inspector:        insp,
		Proxy:            p,
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer hubMgr.Stop()

	policy := auth.AuthPolicy{
		TrustLAN:          false,
		ListenLoopback:    false,
		HubTokenValidator: hubMgr.ValidateHubAuthToken,
	}
	router := buildRouterWithHub(authStore, authHandler, p, insp, time.Now(), web.Handler(), policy, nil, hubMgr)

	// 1. Remote LAN caller without token cannot access /gateway/hub/status (401)
	unauthReq := httptest.NewRequest(http.MethodGet, "/gateway/hub/status", nil)
	unauthReq.RemoteAddr = "192.168.50.55:51234"
	unauthRec := httptest.NewRecorder()
	router.ServeHTTP(unauthRec, unauthReq)
	if unauthRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for unauthenticated LAN /gateway/hub/status, got %d", unauthRec.Code)
	}

	// 2. Remote LAN node CAN reach /api/v1/hub/register (whitelisted like /api/v1/auth/pair)
	//    Bad secret -> 401; valid secret -> 200 and returns node_token.
	badRegReq := httptest.NewRequest(http.MethodPost, "/api/v1/hub/register", strings.NewReader(`{"name":"M1","port":58900,"secret":"wrong"}`))
	badRegReq.RemoteAddr = "192.168.50.55:51234"
	badRegRec := httptest.NewRecorder()
	router.ServeHTTP(badRegRec, badRegReq)
	if badRegRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for bad hub register secret, got %d", badRegRec.Code)
	}

	goodRegReq := httptest.NewRequest(http.MethodPost, "/api/v1/hub/register", strings.NewReader(`{"node_id":"m1","name":"M1","port":58900,"secret":"router-hub-secret"}`))
	goodRegReq.RemoteAddr = "192.168.50.55:51234"
	goodRegRec := httptest.NewRecorder()
	router.ServeHTTP(goodRegRec, goodRegReq)
	if goodRegRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for valid hub register, got %d: %s", goodRegRec.Code, goodRegRec.Body.String())
	}

	// 3. Extract the Hub-issued random node token (must NOT be deterministically derived).
	var regResp hub.RegisterNodeResponse
	if err := json.Unmarshal(goodRegRec.Body.Bytes(), &regResp); err != nil {
		t.Fatalf("decode register response: %v", err)
	}
	nodeTok := regResp.NodeToken
	if !strings.HasPrefix(nodeTok, "mgy_node_") || nodeTok == hub.DeriveNodeToken("router-hub-secret", "m1") {
		t.Fatalf("expected random high-entropy node token, got %q", nodeTok)
	}

	// Registered node can call POST /api/v1/hub/internal/event using its token even with TrustLAN=false
	evReq := httptest.NewRequest(http.MethodPost, "/api/v1/hub/internal/event", strings.NewReader(`{"node_id":"m1","type":"list_changed"}`))
	evReq.RemoteAddr = "192.168.50.55:51234"
	evReq.Header.Set(hub.HeaderHubToken, nodeTok)
	evRec := httptest.NewRecorder()
	router.ServeHTTP(evRec, evReq)
	if evRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for node internal event with valid token, got %d: %s", evRec.Code, evRec.Body.String())
	}

	// 4. Hub node token MUST NOT access Hub client APIs or other routes (403 Forbidden),
	//    even when forging X-Mgy-Hub-Forwarded: 1 or passing via Bearer auth.
	for _, tc := range []struct {
		method    string
		path      string
		forwarded bool
		asBearer  bool
	}{
		{http.MethodGet, "/gateway/hub/status", false, false},
		{http.MethodGet, "/gateway/status", false, false},
		{http.MethodGet, "/gateway/status", true, false},
		{http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", false, true},
		{http.MethodGet, "/api/v1/hub/internal/event", false, false},
	} {
		req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(`{}`))
		req.RemoteAddr = "192.168.50.55:51234"
		if tc.asBearer {
			req.Header.Set("Authorization", "Bearer "+nodeTok)
		} else {
			req.Header.Set(hub.HeaderHubToken, nodeTok)
		}
		if tc.forwarded {
			req.Header.Set(hub.HeaderHubForwarded, "1")
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("node token on %s %s (forwarded=%v bearer=%v): expected 403, got %d: %s",
				tc.method, tc.path, tc.forwarded, tc.asBearer, rec.Code, rec.Body.String())
		}
	}

	// 5. Event payload with mismatched node_id is rejected with 403.
	spoofEvReq := httptest.NewRequest(http.MethodPost, "/api/v1/hub/internal/event", strings.NewReader(`{"node_id":"other-node","type":"list_changed"}`))
	spoofEvReq.RemoteAddr = "192.168.50.55:51234"
	spoofEvReq.Header.Set(hub.HeaderHubToken, nodeTok)
	spoofEvRec := httptest.NewRecorder()
	router.ServeHTTP(spoofEvRec, spoofEvReq)
	if spoofEvRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for mismatched event node_id, got %d: %s", spoofEvRec.Code, spoofEvRec.Body.String())
	}
}

func TestBuildRouterWithStandalonePassiveNodePairing(t *testing.T) {
	tmp := testutil.TempHome(t)

	authStore, err := auth.NewAuthStore(filepath.Join(tmp, "devices.json"))
	if err != nil {
		t.Fatalf("NewAuthStore: %v", err)
	}
	defer authStore.Close()

	insp := noopInspector{}
	p := proxy.NewProxy(insp)
	pairingMgr := auth.NewPairingManager()
	authHandler := auth.NewAuthHandler(authStore, pairingMgr, "127.0.0.1", 58900, false)
	defer authHandler.Close()

	var issuedCode string
	nodeAgent, err := hub.NewNodeAgent(hub.NodeAgentOptions{
		DataDir:           tmp,
		NodeName:          "StandaloneMac",
		HTTPPort:          58900,
		DisableDiscovery:  true,
		PassiveStandalone: true,
		OnPairPrompt: func(_, _, code string) {
			issuedCode = code
		},
	})
	if err != nil {
		t.Fatalf("NewNodeAgent: %v", err)
	}

	policy := auth.AuthPolicy{
		TrustLAN:          false,
		ListenLoopback:    false,
		HubTokenValidator: nodeAgent.ValidateHubRequestToken,
	}
	router := buildRouterWithOptions(authStore, authHandler, p, insp, time.Now(), web.Handler(), policy, routerOptions{
		NodeAgent: nodeAgent,
	})

	// 1. Unauthenticated LAN access to /gateway/status is rejected with 401.
	stReq := httptest.NewRequest(http.MethodGet, "/gateway/status", nil)
	stReq.RemoteAddr = "192.168.50.10:51234"
	stRec := httptest.NewRecorder()
	router.ServeHTTP(stRec, stReq)
	if stRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 before pairing, got %d", stRec.Code)
	}

	// 2. Proxied pair-request is rejected with 403.
	proxReq := httptest.NewRequest(http.MethodPost, "/api/v1/hub/pair-request", strings.NewReader(`{"hub_id":"hub-1","hub_name":"HomeHub"}`))
	proxReq.RemoteAddr = "192.168.50.10:51234"
	proxReq.Header.Set("X-Forwarded-For", "1.2.3.4")
	proxRec := httptest.NewRecorder()
	router.ServeHTTP(proxRec, proxReq)
	if proxRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for proxied pair-request, got %d", proxRec.Code)
	}

	// 3. Direct LAN pair-request -> triggers 6-char code -> pair-confirm issues node_token -> immediate 200 on /gateway/status!
	prReq := httptest.NewRequest(http.MethodPost, "/api/v1/hub/pair-request", strings.NewReader(`{"hub_id":"hub-1","hub_name":"HomeHub","hub_url":"http://192.168.50.10:58900"}`))
	prReq.RemoteAddr = "192.168.50.10:51234"
	prRec := httptest.NewRecorder()
	router.ServeHTTP(prRec, prReq)
	if prRec.Code != http.StatusOK || len(issuedCode) != 6 {
		t.Fatalf("pair-request failed: code=%d issuedCode=%q body=%s", prRec.Code, issuedCode, prRec.Body.String())
	}

	confirmBody := `{"hub_id":"hub-1","hub_name":"HomeHub","hub_url":"http://192.168.50.10:58900","code":"` + issuedCode + `"}`
	// Extract challenge_id from pair-request response for exact binding
	if idx := strings.Index(prRec.Body.String(), `"challenge_id":"`); idx >= 0 {
		rest := prRec.Body.String()[idx+len(`"challenge_id":"`):]
		if end := strings.Index(rest, `"`); end > 0 {
			cid := rest[:end]
			confirmBody = `{"challenge_id":"` + cid + `","hub_id":"hub-1","hub_name":"HomeHub","hub_url":"http://192.168.50.10:58900","code":"` + issuedCode + `"}`
		}
	}
	pcReq := httptest.NewRequest(http.MethodPost, "/api/v1/hub/pair-confirm", strings.NewReader(confirmBody))
	pcReq.RemoteAddr = "192.168.50.10:51234"
	pcRec := httptest.NewRecorder()
	router.ServeHTTP(pcRec, pcReq)
	if pcRec.Code != http.StatusOK || !strings.Contains(pcRec.Body.String(), `"node_token":"mgy_node_`) {
		t.Fatalf("pair-confirm failed: %d %s", pcRec.Code, pcRec.Body.String())
	}

	// Extract token and hit /gateway/status immediately without restarting router.
	tokIdx := strings.Index(pcRec.Body.String(), `"node_token":"`)
	rest := pcRec.Body.String()[tokIdx+len(`"node_token":"`):]
	nodeToken := rest[:strings.Index(rest, `"`)]

	authedReq := httptest.NewRequest(http.MethodGet, "/gateway/status", nil)
	authedReq.RemoteAddr = "192.168.50.10:51234"
	authedReq.Header.Set(hub.HeaderHubToken, nodeToken)
	authedRec := httptest.NewRecorder()
	router.ServeHTTP(authedRec, authedReq)
	if authedRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on /gateway/status after confirmation-code pairing, got %d: %s", authedRec.Code, authedRec.Body.String())
	}
}

func TestFetchHubActiveFilter_ChecksStatusAndParsesBody(t *testing.T) {
	t.Run("ok_response", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/gateway/hub/filter" {
				http.NotFound(w, r)
				return
			}
			if gotAuth := r.Header.Get("Authorization"); gotAuth != "Bearer admin-secret" {
				t.Errorf("Authorization = %q, want Bearer admin-secret", gotAuth)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"active_filter":"node-1"}`))
		}))
		defer srv.Close()

		got, err := fetchHubActiveFilter(srv.Client(), srv.URL, "admin-secret")
		if err != nil {
			t.Fatalf("fetchHubActiveFilter returned unexpected error: %v", err)
		}
		if got != "node-1" {
			t.Fatalf("active_filter = %q, want node-1", got)
		}
	})

	t.Run("non_200_returns_error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
		}))
		defer srv.Close()

		if _, err := fetchHubActiveFilter(srv.Client(), srv.URL, ""); err == nil || !strings.Contains(err.Error(), "HTTP 401") {
			t.Fatalf("expected HTTP 401 error, got %v", err)
		}
	})

	t.Run("invalid_json_returns_error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("{not-json"))
		}))
		defer srv.Close()

		if _, err := fetchHubActiveFilter(srv.Client(), srv.URL, ""); err == nil {
			t.Fatalf("expected JSON decode error, got nil")
		}
	})
}

func TestWrapInnerWSOnlyHandler_RejectsNonWebSocketHTTP(t *testing.T) {
	reached := false
	sawForwardedProto := ""
	h := wrapInnerWSOnlyHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reached = true
		sawForwardedProto = r.Header.Get("X-Forwarded-Proto")
		w.WriteHeader(http.StatusSwitchingProtocols)
	}))

	for _, tc := range []struct {
		name       string
		method     string
		path       string
		upgrade    string
		connection string
		wsKey      string
		wsVersion  string
		wantCode   int
		wantReach  bool
	}{
		{"plain_get_blocked", http.MethodGet, "/gateway/events", "", "", "", "", http.StatusUpgradeRequired, false},
		{"plain_post_blocked", http.MethodPost, "/gateway/events", "", "", "", "", http.StatusUpgradeRequired, false},
		{"post_with_ws_headers_blocked", http.MethodPost, "/gateway/events", "websocket", "Upgrade", "dGhlIHNhbXBsZSBub25jZQ==", "13", http.StatusUpgradeRequired, false},
		{"missing_connection_upgrade_blocked", http.MethodGet, "/gateway/events", "websocket", "keep-alive", "dGhlIHNhbXBsZSBub25jZQ==", "13", http.StatusUpgradeRequired, false},
		{"missing_ws_key_blocked", http.MethodGet, "/gateway/events", "websocket", "Upgrade", "", "13", http.StatusUpgradeRequired, false},
		{"wrong_ws_version_blocked", http.MethodGet, "/gateway/events", "websocket", "Upgrade", "dGhlIHNhbXBsZSBub25jZQ==", "8", http.StatusUpgradeRequired, false},
		{"rest_devices_with_ws_headers_blocked", http.MethodGet, "/api/v1/devices", "websocket", "Upgrade", "dGhlIHNhbXBsZSBub25jZQ==", "13", http.StatusUpgradeRequired, false},
		{"rest_status_with_ws_headers_blocked", http.MethodGet, "/gateway/status", "websocket", "Upgrade", "dGhlIHNhbXBsZSBub25jZQ==", "13", http.StatusUpgradeRequired, false},
		{"traversal_to_rest_blocked", http.MethodGet, "/gateway/dev-preview/../status", "websocket", "Upgrade", "dGhlIHNhbXBsZSBub25jZQ==", "13", http.StatusUpgradeRequired, false},
		{"valid_ws_upgrade_events_allowed", http.MethodGet, "/gateway/events", "websocket", "keep-alive, Upgrade", "dGhlIHNhbXBsZSBub25jZQ==", "13", http.StatusSwitchingProtocols, true},
		{"valid_ws_upgrade_dev_preview_allowed", http.MethodGet, "/gateway/dev-preview/3000/ws", "websocket", "Upgrade", "dGhlIHNhbXBsZSBub25jZQ==", "13", http.StatusSwitchingProtocols, true},
		{"valid_ws_upgrade_sidecar_allowed", http.MethodGet, "/gateway/sidecar-ui/mcp/ws", "websocket", "Upgrade", "dGhlIHNhbXBsZSBub25jZQ==", "13", http.StatusSwitchingProtocols, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reached = false
			sawForwardedProto = ""
			req := httptest.NewRequest(tc.method, tc.path, nil)
			if tc.upgrade != "" {
				req.Header.Set("Upgrade", tc.upgrade)
			}
			if tc.connection != "" {
				req.Header.Set("Connection", tc.connection)
			}
			if tc.wsKey != "" {
				req.Header.Set("Sec-WebSocket-Key", tc.wsKey)
			}
			if tc.wsVersion != "" {
				req.Header.Set("Sec-WebSocket-Version", tc.wsVersion)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != tc.wantCode || reached != tc.wantReach {
				t.Fatalf("got code=%d reached=%v, want code=%d reached=%v", rec.Code, reached, tc.wantCode, tc.wantReach)
			}
			if tc.wantReach && sawForwardedProto != "https" {
				t.Fatalf("expected X-Forwarded-Proto=https stamped on allowed WS request, got %q", sawForwardedProto)
			}
		})
	}

	// Direct unauthenticated localhost WS request on innerWSServer MUST NOT gain implicit admin trust.
	authStore, err := auth.NewAuthStore(filepath.Join(t.TempDir(), "devices.json"))
	if err != nil {
		t.Fatalf("NewAuthStore: %v", err)
	}
	defer authStore.Close()
	innerAuthed := wrapInnerWSOnlyHandler(auth.AuthMiddlewareWithPolicy(authStore, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusSwitchingProtocols)
	}), auth.AuthPolicy{TrustLAN: true}))
	unauthReq := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:58900/gateway/events", nil)
	unauthReq.RemoteAddr = "127.0.0.1:54321"
	unauthReq.Header.Set("Upgrade", "websocket")
	unauthReq.Header.Set("Connection", "Upgrade")
	unauthReq.Header.Set("Sec-WebSocket-Key", "dGhlIHNhbXBsZSBub25jZQ==")
	unauthReq.Header.Set("Sec-WebSocket-Version", "13")
	unauthRec := httptest.NewRecorder()
	innerAuthed.ServeHTTP(unauthRec, unauthReq)
	if unauthRec.Code != http.StatusUnauthorized {
		t.Fatalf("direct unauthenticated localhost WS on innerWSServer got status=%d, want 401", unauthRec.Code)
	}
}

func TestResolveVerifiedHubTarget_AndStatusCLI_AdminTokenIsolation(t *testing.T) {
	home := testutil.TempHome(t)
	dataDir := filepath.Join(home, ".multigravity")
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, "gateway_id"), []byte("gw_expected_hub\n"), 0o600); err != nil {
		t.Fatalf("WriteFile gateway_id: %v", err)
	}
	t.Setenv("MULTIGRAVITY_ADMIN_TOKEN", "hub_secret_token_do_not_leak")

	// 1. Foreign HTTP listener (even with 3xx redirect) must be rejected without leaking token.
	var foreignSawAuth atomic.Bool
	foreignSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			foreignSawAuth.Store(true)
		}
		http.Redirect(w, r, "http://127.0.0.1:9/evil", http.StatusFound)
	}))
	defer foreignSrv.Close()
	fu, _ := url.Parse(foreignSrv.URL)
	fPort, _ := strconv.Atoi(fu.Port())

	if _, err := resolveVerifiedHubTarget(context.Background(), fPort, true, localDiscoveryDeps{
		controlHost:   func() string { return "127.0.0.1" },
		getDataDir:    func() string { return dataDir },
		isDefaultDir:  func(string) bool { return true },
		readGatewayID: readLocalGatewayIDReadOnly,
	}, nil); err == nil {
		t.Fatal("expected foreign listener to be rejected by resolveVerifiedHubTarget")
	}
	if foreignSawAuth.Load() {
		t.Fatal("resolveVerifiedHubTarget leaked Authorization header to foreign/redirecting listener")
	}
	if _, err := os.Stat(filepath.Join(dataDir, "admin_token")); !os.IsNotExist(err) {
		t.Fatalf("read-only hub CLI probe must not create admin_token on disk, stat err=%v", err)
	}

	// 2. Different-profile Multigravity gateway (gateway_id mismatch) with explicit --port must fail closed.
	var mismatchSawAuth atomic.Bool
	mismatchSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			mismatchSawAuth.Store(true)
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/version":
			_, _ = w.Write([]byte(`{"app_name":"Multigravity","version":"1.4.0","gateway_id":"gw_other_profile"}`))
		case "/healthz":
			_, _ = w.Write([]byte(`{"status":"ok","version":"1.4.0"}`))
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	defer mismatchSrv.Close()
	mu, _ := url.Parse(mismatchSrv.URL)
	mPort, _ := strconv.Atoi(mu.Port())

	if _, err := resolveVerifiedHubTarget(context.Background(), mPort, true, localDiscoveryDeps{
		controlHost:   func() string { return "127.0.0.1" },
		getDataDir:    func() string { return dataDir },
		isDefaultDir:  func(string) bool { return true },
		readGatewayID: readLocalGatewayIDReadOnly,
	}, nil); err == nil || !strings.Contains(err.Error(), "gateway_id mismatch") {
		t.Fatalf("expected gateway_id mismatch error, got %v", err)
	}

	statusMismatch := collectStatusDataWithOptions(context.Background(), mPort, true, true, statusDeps{
		controlHost:    func() string { return "127.0.0.1" },
		getDataDir:     func() string { return dataDir },
		isDefaultDir:   func(string) bool { return true },
		readGatewayID:  readLocalGatewayIDReadOnly,
		readAdminToken: readLocalAdminTokenReadOnly,
		httpClient:     newLocalStatusHTTPClient(2 * time.Second),
	})
	if statusMismatch.State != "offline" {
		t.Fatalf("expected status CLI to reject mismatched gateway_id even with explicit --port, got state=%q", statusMismatch.State)
	}
	if mismatchSawAuth.Load() {
		t.Fatal("hub/status CLI leaked Authorization header to mismatched profile gateway")
	}

	// 3. Peer omitting gateway_id when local gateway_id exists must NOT receive admin_token.
	var emptyGWIDSawAuth atomic.Bool
	emptyGWIDSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			emptyGWIDSawAuth.Store(true)
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/version":
			_, _ = w.Write([]byte(`{"app_name":"Multigravity","version":"1.4.0"}`))
		case "/healthz":
			_, _ = w.Write([]byte(`{"status":"ok","version":"1.4.0"}`))
		default:
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"unauthorized"}`))
		}
	}))
	defer emptyGWIDSrv.Close()
	eu, _ := url.Parse(emptyGWIDSrv.URL)
	ePort, _ := strconv.Atoi(eu.Port())

	resEmpty, err := resolveVerifiedHubTarget(context.Background(), ePort, true, localDiscoveryDeps{
		controlHost:   func() string { return "127.0.0.1" },
		getDataDir:    func() string { return dataDir },
		isDefaultDir:  func(string) bool { return true },
		readGatewayID: readLocalGatewayIDReadOnly,
	}, nil)
	if err != nil {
		t.Fatalf("resolveVerifiedHubTarget on empty gateway_id peer: %v", err)
	}
	if resEmpty.adminToken != "" {
		t.Fatalf("expected empty adminToken when peer omitted gateway_id, got %q", resEmpty.adminToken)
	}

	_ = collectStatusDataWithOptions(context.Background(), ePort, true, true, statusDeps{
		controlHost:    func() string { return "127.0.0.1" },
		getDataDir:     func() string { return dataDir },
		isDefaultDir:   func(string) bool { return true },
		readGatewayID:  readLocalGatewayIDReadOnly,
		readAdminToken: readLocalAdminTokenReadOnly,
		httpClient:     newLocalStatusHTTPClient(2 * time.Second),
	})
	if emptyGWIDSawAuth.Load() {
		t.Fatal("status CLI leaked Authorization header to peer omitting gateway_id")
	}
}
