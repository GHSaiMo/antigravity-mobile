package hub

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"antigravity-mobile/internal/proxy"

	"github.com/gorilla/websocket"
)

func TestDHCPMigrationVerifyProofV2BlocksReflectionAndPortSweep(t *testing.T) {
	nodeDir := t.TempDir()
	hubDir := t.TempDir()

	nodeAgent, err := NewNodeAgent(NodeAgentOptions{
		DataDir:           nodeDir,
		NodeName:          "MacBook",
		HTTPPort:          58931,
		DisableDiscovery:  true,
		PassiveStandalone: true,
		OnPairPrompt:      func(string, string, string) {},
	})
	if err != nil {
		t.Fatalf("NewNodeAgent: %v", err)
	}

	const hubID = "hub-reflect-01"
	const sharedToken = "mgy_node_abcdef0123456789abcdef0123456789abcdef0123456789abcdef01234567"
	if err := nodeAgent.UpsertHubLink(HubLink{
		HubID:     hubID,
		HubName:   "HomeHub",
		HubURL:    "http://127.0.0.1:58900",
		NodeToken: sharedToken,
	}); err != nil {
		t.Fatalf("UpsertHubLink: %v", err)
	}

	genuineServer := httptest.NewServer(nodeAgent.WrapHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"status": "connected"})
	})))
	defer genuineServer.Close()

	// Attacker runs on a different port and blindly reflects /api/v1/hub/verify to genuineServer.
	attackerProxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		req, _ := http.NewRequestWithContext(r.Context(), http.MethodPost, genuineServer.URL+"/api/v1/hub/verify", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		defer resp.Body.Close()
		w.WriteHeader(resp.StatusCode)
		_, _ = io.Copy(w, resp.Body)
	}))
	defer attackerProxy.Close()

	hubMgr, err := NewHub(Options{
		HubID:            hubID,
		HubName:          "HomeHub",
		Headless:         true,
		DataDir:          hubDir,
		DisableDiscovery: true,
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer hubMgr.Stop()

	oldURL := "http://127.0.0.1:59992"
	saved, err := hubMgr.Store().UpsertNode(NodeConfig{
		ID:      nodeAgent.NodeID(),
		Name:    "MacBook",
		BaseURL: oldURL,
		Token:   sharedToken,
		Enabled: true,
	})
	if err != nil {
		t.Fatalf("UpsertNode: %v", err)
	}

	// Reflection attack MUST fail because proof is bound to genuineServer's local IP:port, not attackerProxy's.
	if ok := hubMgr.verifyAndMigrateNodeIP(saved, attackerProxy.URL, "MacBook"); ok {
		t.Fatalf("SECURITY VIOLATION: reflection proxy passed verifyAndMigrateNodeIP!")
	}
	cur, _ := hubMgr.Store().GetNode(saved.ID)
	if cur.BaseURL != oldURL {
		t.Fatalf("BaseURL must remain %s after reflection attack, got %s", oldURL, cur.BaseURL)
	}

	// Port-sweep rate-limit check: keying strictly on existing.ID caps probes across varying ports
	// to maxHubVerifyPerNodePerWindow (1 already used above; 2 more allowed, 4th rejected before dialing).
	var dialCount int
	var dialMu sync.Mutex
	dummySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		dialMu.Lock()
		dialCount++
		dialMu.Unlock()
		writeJSON(w, http.StatusOK, HubVerifyResponse{NodeID: saved.ID, Proof: "bad"})
	}))
	defer dummySrv.Close()

	// Create 4 distinct port servers to simulate port sweeping against the same node ID.
	for i := 0; i < 4; i++ {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			dialMu.Lock()
			dialCount++
			dialMu.Unlock()
			writeJSON(w, http.StatusOK, HubVerifyResponse{NodeID: saved.ID, Proof: "bad"})
		}))
		_ = hubMgr.verifyAndMigrateNodeIP(saved, srv.URL, "MacBook")
		srv.Close()
	}

	dialMu.Lock()
	gotDials := dialCount
	dialMu.Unlock()
	if gotDials > maxHubVerifyPerNodePerWindow-1 {
		t.Fatalf("expected port-sweep cap (%d remaining probes), but dialed %d times", maxHubVerifyPerNodePerWindow-1, gotDials)
	}
	hubMgr.verifyMu.Lock()
	mapSize := len(hubMgr.verifyCooldown)
	hubMgr.verifyMu.Unlock()
	if mapSize != 1 {
		t.Fatalf("expected verifyCooldown map to stay keyed strictly by node ID (size 1), got %d", mapSize)
	}
}

func TestUDPDiscoverySourceIPAndHubProofAuth(t *testing.T) {
	// 1. hubURLMatchesUDPSource rejects mismatched source IP and accepts matching source IP.
	if hubURLMatchesUDPSource("http://192.168.50.10:58900", net.ParseIP("192.168.50.99")) {
		t.Fatalf("expected mismatched UDP source IP to be rejected")
	}
	if !hubURLMatchesUDPSource("http://192.168.50.10:58900", net.ParseIP("192.168.50.10")) {
		t.Fatalf("expected matching UDP source IP to be accepted")
	}
	if !hubURLMatchesUDPSource("http://127.0.0.1:58900", net.ParseIP("127.0.0.1")) {
		t.Fatalf("expected matching loopback IP to be accepted")
	}
	if hubURLMatchesUDPSource("http://evil.local:58900", net.ParseIP("192.168.50.10")) {
		t.Fatalf("expected non-IP hostname in UDP discovery URL to be rejected")
	}

	// 2. Spoofed Hub that does not know the real Hub secret/join code must fail verifyDiscoveredHub
	//    and must NEVER receive hub_secret or join_code.
	var rogueReceivedSecret bool
	rogueHub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req RegisterNodeRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		if req.Secret != "" || req.JoinCode != "" {
			rogueReceivedSecret = true
		}
		writeJSON(w, http.StatusOK, RegisterNodeResponse{
			Status:         "challenge",
			HubID:          "rogue-hub",
			HubProofSecret: "0000000000000000000000000000000000000000000000000000000000000000",
		})
	}))
	defer rogueHub.Close()

	nodeDir := t.TempDir()
	agent, err := NewNodeAgent(NodeAgentOptions{
		DataDir:          nodeDir,
		NodeName:         "Worker1",
		HubSecret:        "super-secret-hub-key-1234",
		HTTPPort:         58932,
		DisableDiscovery: true,
	})
	if err != nil {
		t.Fatalf("NewNodeAgent: %v", err)
	}
	if err := agent.verifyDiscoveredHub(context.Background(), rogueHub.URL); err == nil {
		t.Fatalf("expected spoofed Hub without secret proof to fail verifyDiscoveredHub")
	}
	if rogueReceivedSecret {
		t.Fatalf("SECURITY VIOLATION: hub_secret or join_code was leaked to unauthenticated discovered Hub!")
	}

	// 3. Genuine Hub answering HubChallengeNonce with valid HMAC proof succeeds.
	hubDir := t.TempDir()
	realHub, err := NewHub(Options{
		HubID:            "hub-real-auth",
		HubName:          "RealHub",
		Secret:           "super-secret-hub-key-1234",
		Headless:         true,
		DataDir:          hubDir,
		DisableDiscovery: true,
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer realHub.Stop()

	realHubSrv := httptest.NewServer(realHub.WrapHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	})))
	defer realHubSrv.Close()

	if err := agent.verifyDiscoveredHub(context.Background(), realHubSrv.URL); err != nil {
		t.Fatalf("expected genuine Hub to pass verifyDiscoveredHub, got: %v", err)
	}
}

func TestSanitizeNodeQueryAndCleanPathAndUIPreferencesPinning(t *testing.T) {
	// 1. sanitizeNodeQuery strips sensitive/routing keys case-insensitively and fails closed on invalid query.
	sanitized, err := sanitizeNodeQuery("foo=bar&Token=secret1&auth_token=secret2&TICKET=t1&node=n1&mgy_node=n2&keep=1")
	if err != nil {
		t.Fatalf("sanitizeNodeQuery unexpected error: %v", err)
	}
	vals, _ := url.ParseQuery(sanitized)
	for _, stripped := range []string{"token", "Token", "auth_token", "ticket", "TICKET", "node", "mgy_node"} {
		if vals.Has(stripped) {
			t.Fatalf("expected %q to be stripped from query %q", stripped, sanitized)
		}
	}
	if vals.Get("foo") != "bar" || vals.Get("keep") != "1" {
		t.Fatalf("expected safe params preserved, got %q", sanitized)
	}

	if _, err := sanitizeNodeQuery("a=%ZZ&token=leak"); err == nil {
		t.Fatalf("expected malformed query to fail closed")
	}

	// 2. buildNodeURL & buildNodeWSURL reject dirty paths and malformed queries.
	if _, err := buildNodeURL("http://127.0.0.1:58900", "/gateway/../api/v1/auth/status", ""); err == nil {
		t.Fatalf("expected path traversal to be rejected by buildNodeURL")
	}
	if _, err := buildNodeWSURL("http://127.0.0.1:58900", "/gateway/events", "token=abc&a=%ZZ"); err == nil {
		t.Fatalf("expected malformed WS query to be rejected by buildNodeWSURL")
	}

	// 3. WrapHandler rejects dirty paths with 400 and pins /gateway/ui-preferences locally.
	remoteHit := false
	remoteSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		remoteHit = true
		writeJSON(w, http.StatusOK, map[string]any{"remote": true})
	}))
	defer remoteSrv.Close()

	hubMgr, err := NewHub(Options{
		HubID:            "hub-pin-test",
		HubName:          "PinHub",
		DataDir:          t.TempDir(),
		DisableDiscovery: true,
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer hubMgr.Stop()

	_, _ = hubMgr.Store().UpsertNode(NodeConfig{
		ID:      "node-r1",
		Name:    "Remote1",
		BaseURL: remoteSrv.URL,
		Token:   "tok-r1",
		Enabled: true,
	})

	localHit := false
	handler := hubMgr.WrapHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		localHit = true
		writeJSON(w, http.StatusOK, map[string]any{"local": true, "path": r.URL.Path})
	}))

	// Dirty path rejected with 400.
	recBad := httptest.NewRecorder()
	reqBad := httptest.NewRequest(http.MethodGet, "/gateway/../api/v1/auth/status", nil)
	handler.ServeHTTP(recBad, reqBad)
	if recBad.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for traversal path, got %d", recBad.Code)
	}

	// /gateway/ui-preferences pinned locally even when ?node=node-r1 is supplied.
	recPin := httptest.NewRecorder()
	reqPin := httptest.NewRequest(http.MethodGet, "/gateway/ui-preferences?node=node-r1", nil)
	handler.ServeHTTP(recPin, reqPin)
	if recPin.Code != http.StatusOK || !localHit || remoteHit {
		t.Fatalf("expected /gateway/ui-preferences pinned locally (code=%d local=%v remote=%v)", recPin.Code, localHit, remoteHit)
	}
}

func TestRegisterRejectsLoopbackFromRemoteAndDisabledNodeReRegister(t *testing.T) {
	hubMgr, err := NewHub(Options{
		HubID:            "hub-reg-sec",
		HubName:          "RegSecHub",
		Secret:           "reg-secret-0123456789",
		Headless:         true,
		DataDir:          t.TempDir(),
		DisableDiscovery: true,
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer hubMgr.Stop()

	handler := hubMgr.WrapHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))

	// 1. Non-loopback peer claiming 127.0.0.1 base_url must be rejected.
	body1, _ := json.Marshal(RegisterNodeRequest{
		Secret:    "reg-secret-0123456789",
		NodeID:    "evil-loopback",
		Name:      "EvilLoopback",
		BaseURL:   "http://127.0.0.1:58900",
		NodeToken: "mgy_node_111111111111111111111111",
	})
	req1 := httptest.NewRequest(http.MethodPost, "/api/v1/hub/register", bytes.NewReader(body1))
	req1.RemoteAddr = "192.168.50.88:44444"
	rec1 := httptest.NewRecorder()
	handler.ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusForbidden {
		t.Fatalf("expected 403 when non-loopback peer registers loopback base_url, got %d: %s", rec1.Code, rec1.Body.String())
	}

	// 2. Disabled node cannot re-enable itself via re-register even with valid node_token.
	_, err = hubMgr.Store().UpsertNode(NodeConfig{
		ID:      "disabled-node",
		Name:    "DisabledNode",
		BaseURL: "http://192.168.50.20:58900",
		Token:   "mgy_node_222222222222222222222222",
		Enabled: false,
		Static:  true,
	})
	if err != nil {
		t.Fatalf("UpsertNode: %v", err)
	}
	body2, _ := json.Marshal(RegisterNodeRequest{
		Secret:    "reg-secret-0123456789",
		NodeID:    "disabled-node",
		Name:      "DisabledNode",
		BaseURL:   "http://192.168.50.20:58900",
		NodeToken: "mgy_node_222222222222222222222222",
	})
	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/hub/register", bytes.NewReader(body2))
	req2.RemoteAddr = "192.168.50.20:45555"
	rec2 := httptest.NewRecorder()
	handler.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusForbidden {
		t.Fatalf("expected 403 when disabled node attempts re-registration, got %d: %s", rec2.Code, rec2.Body.String())
	}
	after, _ := hubMgr.Store().GetNode("disabled-node")
	if after.Enabled || !after.Static {
		t.Fatalf("expected disabled/static flags preserved, got enabled=%v static=%v", after.Enabled, after.Static)
	}
}

func TestPairConfirmCountsAttemptsOnLocalPreIssuedWithExplicitChallengeID(t *testing.T) {
	agent, err := NewNodeAgent(NodeAgentOptions{
		DataDir:           t.TempDir(),
		NodeName:          "PairTarget",
		HTTPPort:          58933,
		DisableDiscovery:  true,
		PassiveStandalone: true,
		OnPairPrompt:      func(string, string, string) {},
	})
	if err != nil {
		t.Fatalf("NewNodeAgent: %v", err)
	}

	handler := agent.WrapHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))

	// Issue a local pre-issued code (`mgy pair -hub`) via local admin endpoint.
	issueReq := httptest.NewRequest(http.MethodPost, "/api/v1/hub/pair-code", nil)
	issueReq.Host = "127.0.0.1:58900"
	issueReq.RemoteAddr = "127.0.0.1:49999"
	issueRec := httptest.NewRecorder()
	handler.ServeHTTP(issueRec, issueReq)
	if issueRec.Code != http.StatusOK {
		t.Fatalf("POST /api/v1/hub/pair-code failed: %d %s", issueRec.Code, issueRec.Body.String())
	}
	var issueResp struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(issueRec.Body.Bytes(), &issueResp); err != nil || issueResp.Code == "" {
		t.Fatalf("failed to parse issued pair code: %v body=%s", err, issueRec.Body.String())
	}
	localCode := issueResp.Code
	wrongCode := "AAAAAA"
	if localCode == wrongCode {
		wrongCode = "BBBBBB"
	}

	// Submit hubPairMaxAttempts wrong guesses with a bogus challenge_id.
	for i := 0; i < hubPairMaxAttempts; i++ {
		payload, _ := json.Marshal(HubPairConfirmPayload{
			ChallengeID: "non-existent-challenge-id",
			Code:        wrongCode,
			HubID:       "hub-bruteforce",
			HubName:     "BruteHub",
			HubURL:      "http://192.168.50.10:58900",
		})
		req := httptest.NewRequest(http.MethodPost, "/api/v1/hub/pair-confirm", bytes.NewReader(payload))
		req.RemoteAddr = "192.168.50.10:50001"
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code == http.StatusOK {
			t.Fatalf("wrong code should never succeed")
		}
	}

	// Now submitting the REAL local pre-issued code MUST fail because it was evicted after max attempts!
	realPayload, _ := json.Marshal(HubPairConfirmPayload{
		Code:    localCode,
		HubID:   "hub-bruteforce",
		HubName: "BruteHub",
		HubURL:  "http://192.168.50.10:58900",
	})
	reqReal := httptest.NewRequest(http.MethodPost, "/api/v1/hub/pair-confirm", bytes.NewReader(realPayload))
	reqReal.RemoteAddr = "192.168.50.10:50002"
	recReal := httptest.NewRecorder()
	handler.ServeHTTP(recReal, reqReal)
	if recReal.Code == http.StatusOK {
		t.Fatalf("SECURITY VIOLATION: LocalPreIssued code survived %d failed attempts with explicit challenge_id!", hubPairMaxAttempts)
	}
}

func TestCrossNodeCascadeOwnershipFilteringAndExplicitNodeFailClosed(t *testing.T) {
	hubMgr, err := NewHub(Options{
		HubID:            "hub-owner-test",
		HubName:          "OwnerHub",
		DataDir:          t.TempDir(),
		DisableDiscovery: true,
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer hubMgr.Stop()

	// Seed ownership: cid-local belongs to local; cid-node-a belongs to node-a.
	hubMgr.indexCascade("cid-local", LocalNodeID)
	hubMgr.indexCascade("cid-node-a", "node-a")

	// Remote node-b tries to hijack cid-local and remove cid-node-a via handleRemoteSummariesDelta.
	nodeB, err := hubMgr.Store().UpsertNode(NodeConfig{
		ID:      "node-b",
		Name:    "NodeB",
		BaseURL: "http://192.168.50.22:58900",
		Token:   "tok-node-b",
		Enabled: true,
	})
	if err != nil {
		t.Fatalf("UpsertNode node-b: %v", err)
	}
	sub, unsub := hubMgr.events.subscribe(true, false)
	defer unsub()

	hubMgr.handleRemoteSummariesDelta(nodeB, &proxy.SummariesDeltaPayload{
		Upserted: map[string]json.RawMessage{
			"cid-local":  json.RawMessage(`{"summary":"hijacked"}`),
			"cid-node-b": json.RawMessage(`{"summary":"legit"}`),
		},
		Removed: []string{"cid-node-a"},
	})

	select {
	case msg := <-sub.deltas:
		if _, hijacked := msg.delta.Upserted["cid-local"]; hijacked {
			t.Fatalf("SECURITY VIOLATION: non-owner node-b upserted cid-local!")
		}
		if _, ok := msg.delta.Upserted["cid-node-b"]; !ok {
			t.Fatalf("expected legitimate cid-node-b upsert to pass through")
		}
		for _, rem := range msg.delta.Removed {
			if rem == "cid-node-a" {
				t.Fatalf("SECURITY VIOLATION: non-owner node-b removed cid-node-a!")
			}
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for filtered summaries_delta")
	}

	// Explicit disabled node target must fail closed with 503 instead of falling back locally.
	_, _ = hubMgr.Store().UpsertNode(NodeConfig{
		ID:      "node-disabled",
		Name:    "Disabled",
		BaseURL: "http://192.168.50.99:58900",
		Token:   "tok-dis",
		Enabled: false,
	})
	localFallbackHit := false
	handler := withTestHubAuth(hubMgr.WrapHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		localFallbackHit = true
		writeJSON(w, http.StatusOK, map[string]any{"local": true})
	})))

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/StartCascade?node=node-disabled", strings.NewReader(`{}`))
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable || localFallbackHit {
		t.Fatalf("expected 503 fail-closed for disabled explicit node, got code=%d localFallback=%v", rec.Code, localFallbackHit)
	}
}

func TestHubEventsWatermarksAndBroadcasts(t *testing.T) {
	hubMgr, err := NewHub(Options{
		HubID:            "hub-events-test",
		HubName:          "EventsHub",
		Headless:         true,
		DataDir:          t.TempDir(),
		DisableDiscovery: true,
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer hubMgr.Stop()

	hubMgr.SetInitialEventWatermarks(11, 22, 33, 44)

	srv := httptest.NewServer(withTestHubAuth(hubMgr.WrapHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))))
	defer srv.Close()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/gateway/events"
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial /gateway/events: %v", err)
	}
	defer conn.Close()

	readFrame := func() hubEventsFrame {
		t.Helper()
		_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
		_, raw, err := conn.ReadMessage()
		if err != nil {
			t.Fatalf("ReadMessage: %v", err)
		}
		var f hubEventsFrame
		if err := json.Unmarshal(raw, &f); err != nil {
			t.Fatalf("Unmarshal frame %s: %v", string(raw), err)
		}
		return f
	}

	hello := readFrame()
	if hello.Type != "hello" || hello.OrderRev != 11 || hello.UIPrefsRev != 22 || hello.DraftsRev != 33 || hello.AccountEpoch != 44 {
		t.Fatalf("unexpected hello watermarks: %+v", hello)
	}

	hubMgr.BroadcastUIPreferencesChanged(1700000000123)
	uiFrame := readFrame()
	if uiFrame.Type != "ui_preferences_changed" || uiFrame.UIPrefsRev != 23 || uiFrame.TS != 1700000000123 {
		t.Fatalf("unexpected ui_preferences_changed frame: %+v", uiFrame)
	}

	hubMgr.BroadcastAccountSwitched("alice@example.com", 45, "switch")
	accFrame := readFrame()
	if accFrame.Type != "account_switched" || accFrame.AccountEpoch != 45 || accFrame.Account == nil || accFrame.Account.Email != "alice@example.com" {
		t.Fatalf("unexpected account_switched frame: %+v", accFrame)
	}

	hubMgr.BroadcastQuotaChanged("alice@example.com", 45, "refresh")
	quotaFrame := readFrame()
	if quotaFrame.Type != "quota_changed" || quotaFrame.AccountEpoch != 45 || quotaFrame.Account == nil || quotaFrame.Account.Reason != "refresh" {
		t.Fatalf("unexpected quota_changed frame: %+v", quotaFrame)
	}
}

func TestMemPipeListenerConcurrentDialAndClose(t *testing.T) {
	for iter := 0; iter < 50; iter++ {
		ln := newMemPipeListener("virtual-race-test")
		var wg sync.WaitGroup
		for i := 0; i < 8; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				c, err := ln.DialContext(context.Background())
				if err == nil && c != nil {
					_ = c.Close()
				}
			}()
		}
		_ = ln.Close()
		wg.Wait()
	}
}
