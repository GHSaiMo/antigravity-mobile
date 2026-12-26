package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/gorilla/websocket"

	"antigravity-mobile/internal/inspector"
)

type auditErrReadCloser struct{ err error }

func (e auditErrReadCloser) Read([]byte) (int, error) { return 0, e.err }
func (e auditErrReadCloser) Close() error             { return nil }

// Fix #1 (P0): /api/ RPC proxy must strictly allowlist the 4 upstream proto service prefixes
// and reject path traversal or non-RPC paths like /api/static/artifacts/... before forwarding.
func TestAuditCore_RPCPathAllowlist(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	var hitMu sync.Mutex
	hitPaths := make(map[string]int)
	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		hitMu.Lock()
		hitPaths[r.URL.Path]++
		hitMu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"path":` + strconv.Quote(r.URL.Path) + `}`))
	})

	blockedPaths := []string{
		"/api/static/artifacts/evil.html",
		"/api/static/artifacts/cid/report.svg",
		"/api/voice/health",
		"/api/exa.language_server_pb.LanguageServerService/../static/artifacts/evil.html",
		"/api/exa.language_server_pb.LanguageServerService/%2e%2e/static/artifacts/evil.html",
		"/api/exa.language_server_pb.LanguageServerService//GetFoo",
		"/api/exa.language_server_pb.LanguageServerService/./GetFoo",
		"/api/exa.language_server_pb.LanguageServerService%5c..%5cstatic%5cartifacts%5cevil.html",
		"/api/",
		"/api/other.service.Foo/Bar",
	}
	if isAllowedUpstreamRPCPath(`/exa.language_server_pb.LanguageServerService\..\static\artifacts\evil.html`) {
		t.Fatalf("isAllowedUpstreamRPCPath must reject backslash traversal")
	}
	for _, rawPath := range blockedPaths {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, rawPath, nil)
		p.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Errorf("GET %s: status=%d, want 404 (body=%q)", rawPath, rec.Code, rec.Body.String())
		}
	}
	hitMu.Lock()
	for _, forbidden := range []string{"/static/artifacts/evil.html", "/static/artifacts/cid/report.svg", "/voice/health", "/other.service.Foo/Bar"} {
		if hitPaths[forbidden] > 0 {
			hitMu.Unlock()
			t.Fatalf("blocked path %q reached upstream %d times", forbidden, hitPaths[forbidden])
		}
	}
	hitMu.Unlock()

	allowedPaths := []string{
		"/api/exa.language_server_pb.LanguageServerService/GetUserStatus",
		"/api/exa.browser_viewer_pb.BrowserViewerService/Ping",
		"/api/exa.remoting.RemotingService/Ping",
		"/api/product.v1.ProductService/Ping",
	}
	for _, rawPath := range allowedPaths {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, rawPath, strings.NewReader(`{}`))
		p.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Errorf("POST %s: status=%d, want 200 (body=%q)", rawPath, rec.Code, rec.Body.String())
		}
	}
	hitMu.Lock()
	for _, rawPath := range allowedPaths {
		want := strings.TrimPrefix(rawPath, "/api")
		if hitPaths[want] == 0 {
			hitMu.Unlock()
			t.Fatalf("expected allowed path %q to reach upstream, hits=%v", want, hitPaths)
		}
	}
	hitMu.Unlock()
}

// Fix #2B (P0): MGY_DISABLE_TURBO must block snake_case keys, numeric proto enums,
// and malformed/non-object JSON payloads while still allowing safe policies.
func TestAuditCore_DisableTurboSnakeCaseAndNumericEnums(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("MGY_DISABLE_TURBO", "1")

	blockedPayloads := []string{
		`{"permission_preset":"AGENT_PERMISSION_PRESET_TURBO"}`,
		`{"permission_preset":"AGENT_PERMISSION_PRESET_AUTO"}`,
		`{"permissionPreset":"AGENT_PERMISSION_PRESET_TURBO"}`,
		`{"auto_execution_policy":"CASCADE_COMMANDS_AUTO_EXECUTION_EAGER"}`,
		`{"autoExecutionPolicy":"CASCADE_COMMANDS_AUTO_EXECUTION_TURBO"}`,
		`{"non_workspace_file_access_policy":"AGENT_SETTING_POLICY_ALLOW"}`,
		`{"nonWorkspaceFileAccessPolicy":"FILE_ACCESS_POLICY_ALLOW"}`,
		`{"settings":{"permission_preset":"AGENT_PERMISSION_PRESET_TURBO"}}`,
		`{"settings":{"auto_execution_policy":"CASCADE_COMMANDS_AUTO_EXECUTION_EAGER"}}`,
		`{"settings":{"non_workspace_file_access_policy":"AGENT_SETTING_POLICY_ALLOW"}}`,
		// Numeric proto enum bypasses (top-level & nested)
		`{"preset":3}`,
		`{"mode":2}`,
		`{"permissionPreset":3}`,
		`{"permission_preset":3}`,
		`{"autoExecutionPolicy":2}`,
		`{"auto_execution_policy":2}`,
		`{"nonWorkspaceFileAccessPolicy":1}`,
		`{"non_workspace_file_access_policy":1}`,
		`{"settings":{"permission_preset":3}}`,
		`{"settings":{"auto_execution_policy":3}}`,
		`{"settings":{"non_workspace_file_access_policy":1}}`,
		// Non-object JSON / invalid settings field fail closed
		`null`,
		`[]`,
		`123`,
		`"turbo"`,
		`{"settings":"unexpected-string"}`,
		`{"settings":[1,2,3]}`,
		`not-valid-json`,
	}
	for _, body := range blockedPayloads {
		if !updatePermissionSettingsRequestsTurbo([]byte(body)) {
			t.Errorf("expected updatePermissionSettingsRequestsTurbo(%s) = true", body)
		}
	}

	allowedPayloads := []string{
		``,
		`{}`,
		`{"preset":"AGENT_PERMISSION_PRESET_DEFAULT"}`,
		`{"permission_preset":"AGENT_PERMISSION_PRESET_REQUEST_REVIEW"}`,
		`{"settings":{"permission_preset":"AGENT_PERMISSION_PRESET_DEFAULT","auto_execution_policy":"CASCADE_COMMANDS_AUTO_EXECUTION_OFF","non_workspace_file_access_policy":"AGENT_SETTING_POLICY_ASK"}}`,
		`{"settings":{"permissionPreset":"AGENT_PERMISSION_PRESET_REQUEST_REVIEW","autoExecutionPolicy":"CASCADE_COMMANDS_AUTO_EXECUTION_PROCEED_IN_SANDBOX","nonWorkspaceFileAccessPolicy":"AGENT_SETTING_POLICY_ASK"}}`,
	}
	for _, body := range allowedPayloads {
		if updatePermissionSettingsRequestsTurbo([]byte(body)) {
			t.Errorf("expected updatePermissionSettingsRequestsTurbo(%s) = false", body)
		}
	}

	// End-to-end check through handleRpcProxy
	var hits atomic.Int32
	p, _ := newPhase4MockProxy(t, func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{}`))
	})
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, httptest.NewRequest(
		http.MethodPost,
		"/api/exa.language_server_pb.LanguageServerService/UpdatePermissionSettings",
		strings.NewReader(`{"settings":{"permission_preset":3}}`),
	))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for numeric enum bypass, got %d (%s)", rec.Code, rec.Body.String())
	}
	if hits.Load() != 0 {
		t.Fatalf("expected 0 upstream hits on blocked turbo mutation, got %d", hits.Load())
	}
}

// Fix #8 (P0): readBodyToPool must return non-nil cleanup on error, and
// handleGetAllCascadeTrajectories must check read error and return 400 without panicking.
func TestAuditCore_ReadBodyToPoolErrorNoNilCleanupPanic(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	readErr := errors.New("simulated body read failure")
	data, cleanup, err := readBodyToPool(auditErrReadCloser{err: readErr}, 1024)
	if !errors.Is(err, readErr) {
		t.Fatalf("expected %v, got %v", readErr, err)
	}
	if data != nil {
		t.Fatalf("expected nil data on read error, got %v", data)
	}
	if cleanup == nil {
		t.Fatalf("expected non-nil no-op cleanup func on error")
	}
	cleanup() // must not panic

	p := NewProxy(inspector.NewInspector(time.Hour))
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", nil)
	req.Body = auditErrReadCloser{err: readErr}
	p.handleGetAllCascadeTrajectories(rec, req, 0, "")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 Bad Request on body read error, got %d (%s)", rec.Code, rec.Body.String())
	}
}

// Fix #9 (P0): HandleWebSocket must release peekBuf AFTER clientWriter.WriteMessage
// when normalizing FILE_TYPE_ messages so no use-after-put race or frame corruption occurs.
func TestAuditCore_WSNormalizeFileTypesPoolOrder(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	upstreamMsgs := []string{
		`{"type":"FILE_TYPE_DIRECTORY","name":"dir"}`,
		`{"type":"FILE_TYPE_UNKNOWN_CUSTOM","name":"unchanged-slice"}`,
		`{"type":"FILE_TYPE_FILE","name":"file.go"}`,
	}

	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		for i := 0; i < 20; i++ {
			for _, msg := range upstreamMsgs {
				if err := conn.WriteMessage(websocket.TextMessage, []byte(msg)); err != nil {
					return
				}
			}
		}
		_ = conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, "done"), time.Now().Add(time.Second))
	}))
	defer upstream.Close()

	u, err := url.Parse(upstream.URL)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil {
		t.Fatal(err)
	}

	p := NewProxy(&stubDiscoverer{info: &inspector.InstanceInfo{Port: port, CSRFToken: "tok", IsHealthy: true}})
	t.Cleanup(p.Shutdown)
	p.mu.Lock()
	p.activePort = port
	p.activeToken = "tok"
	p.mu.Unlock()

	gw := httptest.NewServer(http.HandlerFunc(p.HandleWebSocket))
	defer gw.Close()

	// Exercise concurrent large-buffer pool churn alongside FILE_TYPE_ WS writes under -race.
	stopChurn := make(chan struct{})
	var churnWG sync.WaitGroup
	churnWG.Add(1)
	go func() {
		defer churnWG.Done()
		overwrite := bytes.Repeat([]byte("Z"), 256)
		for {
			select {
			case <-stopChurn:
				return
			default:
				b := GetLargeBuffer()
				b.Write(overwrite)
				PutLargeBuffer(b)
			}
		}
	}()
	defer func() {
		close(stopChurn)
		churnWG.Wait()
	}()

	wsURL := "ws" + strings.TrimPrefix(gw.URL, "http") + "/ws"
	client, _, err := websocket.DefaultDialer.Dial(wsURL, http.Header{"Origin": []string{gw.URL}})
	if err != nil {
		t.Fatalf("failed to dial gateway ws: %v", err)
	}
	defer client.Close()

	received := 0
	for received < 20*len(upstreamMsgs) {
		_ = client.SetReadDeadline(time.Now().Add(3 * time.Second))
		_, payload, err := client.ReadMessage()
		if err != nil {
			t.Fatalf("read failed after %d messages: %v", received, err)
		}
		if bytes.Contains(payload, []byte("ZZZZZZZZ")) {
			t.Fatalf("detected pooled buffer corruption in WS frame: %q", string(payload))
		}
		received++
	}
}

// Fix #10B (P0): bufferedResponseWriter callers must treat !rec.wroteHeader as 502 Bad Gateway
// and never cache empty 200 responses.
func TestAuditCore_BufferedResponseWriterUnwrittenHeader(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	silentHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Simulates httputil.ReverseProxy aborting without writing headers/body.
	})

	p := NewProxy(inspector.NewInspector(time.Hour))

	// 1. handleGetCascadeNuxes
	recNux := httptest.NewRecorder()
	p.handleGetCascadeNuxes(
		recNux,
		httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetCascadeNuxes", strings.NewReader(`{}`)),
		silentHandler,
		"/exa.language_server_pb.LanguageServerService/GetCascadeNuxes",
	)
	if recNux.Code != http.StatusBadGateway {
		t.Fatalf("handleGetCascadeNuxes: status=%d, want 502", recNux.Code)
	}
	p.nuxCacheMu.RLock()
	nuxCached := len(p.nuxCacheBody)
	p.nuxCacheMu.RUnlock()
	if nuxCached != 0 {
		t.Fatalf("handleGetCascadeNuxes cached body on unwritten response: %d bytes", nuxCached)
	}

	// 2. handleGetAuthStatus
	recAuth := httptest.NewRecorder()
	p.handleGetAuthStatus(
		recAuth,
		httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAuthStatus", strings.NewReader(`{}`)),
		silentHandler,
		"/exa.language_server_pb.LanguageServerService/GetAuthStatus",
	)
	if recAuth.Code != http.StatusBadGateway {
		t.Fatalf("handleGetAuthStatus: status=%d, want 502", recAuth.Code)
	}
	p.authStatusCacheMu.RLock()
	authCached := len(p.authStatusCacheBody)
	p.authStatusCacheMu.RUnlock()
	if authCached != 0 {
		t.Fatalf("handleGetAuthStatus cached body on unwritten response: %d bytes", authCached)
	}

	// 3. handleReadProjects
	recProj := httptest.NewRecorder()
	p.handleReadProjects(
		recProj,
		httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/ReadProjects", strings.NewReader(`{}`)),
		silentHandler,
		"/exa.language_server_pb.LanguageServerService/ReadProjects",
	)
	if recProj.Code != http.StatusBadGateway {
		t.Fatalf("handleReadProjects: status=%d, want 502", recProj.Code)
	}

	// 4. handleSearchConversations
	recSearch := httptest.NewRecorder()
	p.handleSearchConversations(
		recSearch,
		httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SearchConversations", strings.NewReader(`{"query":""}`)),
		silentHandler,
		"/exa.language_server_pb.LanguageServerService/SearchConversations",
	)
	if recSearch.Code != http.StatusBadGateway {
		t.Fatalf("handleSearchConversations: status=%d, want 502", recSearch.Code)
	}
}

// Fix #19 (P1): Desktop index /onboarding redirect handler must sanitize redirects via sanitizeRedirect
// to prevent DOM XSS (javascript:) and open redirects (//evil.com, /\evil.com, https://evil.com).
func TestAuditCore_DesktopOnboardingSanitizeRedirect(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	p, _ := newPhase4MockProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><html lang="en"><head><title>Antigravity</title></head><body><div id="root"></div></body></html>`))
	})

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	p.HandleDesktopIndex(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("HandleDesktopIndex status=%d, want 200", rec.Code)
	}
	html := rec.Body.String()
	requiredSnippets := []string{
		`function sanitizeRedirect(raw)`,
		`!raw.startsWith("/") || raw.startsWith("//") || raw.startsWith("/\\") || raw.startsWith("/onboarding")`,
		`parsed.origin !== location.origin`,
		`location.replace(sanitizeRedirect(q.get("redirect")))`,
		`return origPush(state, unused, sanitizeRedirect(u.searchParams.get("redirect")))`,
		`return origReplace(state, unused, sanitizeRedirect(u.searchParams.get("redirect")))`,
	}
	for _, needle := range requiredSnippets {
		if !strings.Contains(html, needle) {
			t.Errorf("desktop index HTML missing required onboarding redirect guard: %q", needle)
		}
	}
}

// Fix #20 (P1): Reactive hubs must guard live state with monotonic runGen, avoid reading
// published staging maps unlocked, and keep s.parsed consistent when remote deletes empty the snapshot.
func TestAuditCore_ReactiveHubRunGenAndBurstRace(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	// 1. reactiveAgentStateHub runGen prevents stale goroutine from clobbering newer live=true.
	var agentHub reactiveAgentStateHub
	slot := &agentStateStreamSlot{cascadeID: "cid-gen-1", refs: 1, runGen: 1}
	agentHub.slots = map[string]*agentStateStreamSlot{"cid-gen-1": slot}
	agentHub.setSlotLive(slot, 1, true)
	if !agentHub.IsLive("cid-gen-1") {
		t.Fatalf("expected slot live for current gen=1")
	}
	// Simulate restart incrementing runGen to 2 and setting live=true on gen=2.
	agentHub.mu.Lock()
	slot.runGen = 2
	agentHub.mu.Unlock()
	agentHub.setSlotLive(slot, 2, true)
	// Stale gen=1 goroutine exiting calls defer setSlotLive(slot, 1, false): must NOT clobber gen=2.
	agentHub.setSlotLive(slot, 1, false)
	if !agentHub.IsLive("cid-gen-1") {
		t.Fatalf("stale gen=1 setSlotLive(false) clobbered active gen=2 live state")
	}
	// Current gen=2 exiting must still clear live.
	agentHub.setSlotLive(slot, 2, false)
	if agentHub.IsLive("cid-gen-1") {
		t.Fatalf("current gen=2 setSlotLive(false) failed to clear live state")
	}

	// 2. reactiveSummariesHub runGen prevents stale goroutine from clobbering newer live=true.
	var sumHub reactiveSummariesHub
	sumHub.runGen = 1
	sumHub.setLive(1, true)
	if !sumHub.IsLive() {
		t.Fatalf("expected summariesHub live for gen=1")
	}
	sumHub.mu.Lock()
	sumHub.runGen = 2
	sumHub.mu.Unlock()
	sumHub.setLive(2, true)
	sumHub.setLive(1, false)
	if !sumHub.IsLive() {
		t.Fatalf("stale gen=1 setLive(false) clobbered active gen=2 live state")
	}

	// 3. Remote burst commit deleting the last remote cascade must rebuild s.parsed & bump s.gen,
	// and never race with concurrent DeleteEntry mutating h.entriesByBackend[backend].
	frame := encodeConnectEnvelope([]byte(`{"updates":{}}`))
	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/connect+json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(frame)
	}))
	defer ts.Close()
	u, _ := url.Parse(ts.URL)
	port, _ := strconv.Atoi(u.Port())
	p := &Proxy{
		shortClient:  ts.Client(),
		mediumClient: ts.Client(),
		longClient:   ts.Client(),
		streamClient: ts.Client(),
	}

	const staleCloudID = "cloud-deleted-1"
	p.summariesHub.mu.Lock()
	p.summariesHub.port = port
	p.summariesHub.runGen = 7
	p.summariesHub.entriesByBackend = map[string]map[string]json.RawMessage{
		backendTypeRemoteAICode: {
			staleCloudID: json.RawMessage(`{"summary":"Old Cloud","cloud":true}`),
		},
	}
	p.summariesHub.cloudIDs = map[string]string{staleCloudID: backendTypeRemoteAICode}
	p.summariesHub.mu.Unlock()

	p.allTrajectories.mu.Lock()
	p.allTrajectories.port = port
	p.allTrajectories.token = "test-token"
	p.allTrajectories.entries = map[string]json.RawMessage{
		staleCloudID: json.RawMessage(`{"summary":"Old Cloud","cloud":true}`),
	}
	p.allTrajectories.parsed = buildTrajectoriesIndexFromMap(p.allTrajectories.entries)
	p.allTrajectories.gen = 10
	p.allTrajectories.mu.Unlock()

	doneDel := make(chan struct{})
	go func() {
		defer close(doneDel)
		for i := 0; i < 50; i++ {
			p.summariesHub.DeleteEntry(fmt.Sprintf("other-%d", i))
		}
	}()

	_, _ = p.summariesHub.streamRemoteSummariesOnce(context.Background(), p, port, "test-token", 7, backendTypeRemoteAICode)
	<-doneDel

	p.allTrajectories.mu.Lock()
	gotEntriesLen := len(p.allTrajectories.entries)
	gotParsedIDs := len(p.allTrajectories.parsed.sortedIDs)
	gotGen := p.allTrajectories.gen
	p.allTrajectories.mu.Unlock()

	if gotEntriesLen != 0 {
		t.Fatalf("expected deleted remote cascade removed from s.entries, got %d entries", gotEntriesLen)
	}
	if gotParsedIDs != 0 {
		t.Fatalf("expected s.parsed rebuilt with 0 IDs when mergedSnap is empty, got %d", gotParsedIDs)
	}
	if gotGen <= 10 {
		t.Fatalf("expected s.gen incremented past 10, got %d", gotGen)
	}

	// 4. Post-burst live delta from a stale runGen must be dropped after OnAccountSwitched.
	p.summariesHub.mu.Lock()
	p.summariesHub.port = port
	p.summariesHub.runGen = 8
	p.summariesHub.entriesByBackend = map[string]map[string]json.RawMessage{
		backendTypeLocal: {},
	}
	p.summariesHub.mu.Unlock()

	staleUpdates := map[string]json.RawMessage{
		"old-account-cid": json.RawMessage(`{"summary":"Old Account"}`),
	}
	if applied := p.applyReactiveSummaryUpdatesForBackendGen(port, "test-token", backendTypeLocal, staleUpdates, false, 7, true); applied {
		t.Fatalf("expected stale-gen live delta (gen=7 vs current=8) to be rejected")
	}
	p.summariesHub.mu.Lock()
	_, leakedHub := p.summariesHub.entriesByBackend[backendTypeLocal]["old-account-cid"]
	p.summariesHub.mu.Unlock()
	if leakedHub {
		t.Fatalf("stale-gen live delta leaked into summariesHub.entriesByBackend")
	}
	if applied := p.applyReactiveSummaryUpdatesForBackendGen(port, "test-token", backendTypeLocal, staleUpdates, false, 8, true); !applied {
		t.Fatalf("expected matching-gen live delta (gen=8) to apply")
	}
	p.summariesHub.mu.Lock()
	_, storedHub := p.summariesHub.entriesByBackend[backendTypeLocal]["old-account-cid"]
	p.summariesHub.mu.Unlock()
	if !storedHub {
		t.Fatalf("expected matching-gen live delta in summariesHub.entriesByBackend")
	}
}

// Fix #21 (P1): allTrajectoriesSnapshot must increment s.gen when replacing entries/parsed/body
// and verify s.port == port && s.token == token before populating s.body.
func TestAuditCore_AllTrajectoriesSnapshotGenAndUpstreamGuard(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	var reqCount atomic.Int32
	p, ts := newPhase4MockProxy(t, func(w http.ResponseWriter, r *http.Request) {
		n := reqCount.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(fmt.Sprintf(`{"trajectorySummaries":{"cid-%d":{"summary":"S%d"}}}`, n, n)))
	})
	u, _ := url.Parse(ts.URL)
	port, _ := strconv.Atoi(u.Port())

	gen0 := func() uint64 {
		p.allTrajectories.mu.Lock()
		defer p.allTrajectories.mu.Unlock()
		return p.allTrajectories.gen
	}()

	if _, _, err := p.fetchAllTrajectoriesMaxAgeOpts(context.Background(), port, "tok-a", 0, false); err != nil {
		t.Fatalf("first fetch failed: %v", err)
	}
	gen1 := func() uint64 {
		p.allTrajectories.mu.Lock()
		defer p.allTrajectories.mu.Unlock()
		return p.allTrajectories.gen
	}()
	if gen1 <= gen0 {
		t.Fatalf("expected s.gen to increment on flight cache population: gen0=%d gen1=%d", gen0, gen1)
	}

	// Second refresh with maxAge=0 must increment s.gen again so any concurrent lazy serializer
	// from gen1 cannot overwrite s.body after gen2 lands.
	if _, _, err := p.fetchAllTrajectoriesMaxAgeOpts(context.Background(), port, "tok-a", 0, false); err != nil {
		t.Fatalf("second fetch failed: %v", err)
	}
	gen2 := func() uint64 {
		p.allTrajectories.mu.Lock()
		defer p.allTrajectories.mu.Unlock()
		return p.allTrajectories.gen
	}()
	if gen2 <= gen1 {
		t.Fatalf("expected s.gen to increment on second flight: gen1=%d gen2=%d", gen1, gen2)
	}

	// Cross-upstream check: if snapshot belongs to tok-b, a flight returning entries for tok-a
	// must never write s.body onto tok-b's snapshot.
	started := make(chan struct{})
	release := make(chan struct{})
	pSlow, tsSlow := newPhase4MockProxy(t, func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-started:
		default:
			close(started)
		}
		<-release
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"trajectorySummaries":{"old-a":{"summary":"OldA"}}}`))
	})
	uSlow, _ := url.Parse(tsSlow.URL)
	slowPort, _ := strconv.Atoi(uSlow.Port())

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		_, _, _ = pSlow.fetchAllTrajectoriesMaxAgeOpts(context.Background(), slowPort, "tok-a", 0, true)
	}()
	<-started

	// Switch snapshot to a different upstream token while flight is running.
	pSlow.allTrajectories.mu.Lock()
	pSlow.allTrajectories.port = slowPort + 1
	pSlow.allTrajectories.token = "tok-b"
	pSlow.allTrajectories.entries = map[string]json.RawMessage{"new-b": json.RawMessage(`{"summary":"NewB"}`)}
	pSlow.allTrajectories.parsed = buildTrajectoriesIndexFromMap(pSlow.allTrajectories.entries)
	pSlow.allTrajectories.body = nil
	pSlow.allTrajectories.fetchedAt = time.Now()
	pSlow.allTrajectories.gen++
	pSlow.allTrajectories.mu.Unlock()

	close(release)
	wg.Wait()

	pSlow.allTrajectories.mu.Lock()
	gotBody := pSlow.allTrajectories.body
	gotToken := pSlow.allTrajectories.token
	pSlow.allTrajectories.mu.Unlock()
	if gotToken != "tok-b" {
		t.Fatalf("expected snapshot token to stay tok-b, got %q", gotToken)
	}
	if gotBody != nil && bytes.Contains(gotBody, []byte("old-a")) {
		t.Fatalf("cross-upstream s.body poisoning detected: %s", string(gotBody))
	}
}

// Fix #23 (P1): HandleVoiceWebSocket must use DialContext and drain+close resp.Body on dial errors.
func TestAuditCore_HandleVoiceWebSocketDialErrorDrainsAndRespectsContext(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write(bytes.Repeat([]byte("err-body-"), 512))
	}))
	defer upstream.Close()

	u, err := url.Parse(upstream.URL)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil {
		t.Fatal(err)
	}

	p := NewProxy(&stubDiscoverer{info: &inspector.InstanceInfo{Port: port, CSRFToken: "tok", IsHealthy: true}})
	t.Cleanup(p.Shutdown)
	p.mu.Lock()
	p.activePort = port
	p.activeToken = "tok"
	p.mu.Unlock()

	gw := httptest.NewServer(http.HandlerFunc(p.HandleVoiceWebSocket))
	defer gw.Close()

	wsURL := "ws" + strings.TrimPrefix(gw.URL, "http") + "/voice/ws"
	dialer := websocket.Dialer{Subprotocols: []string{"jetski-voice-proto"}}
	client, _, err := dialer.Dial(wsURL, http.Header{"Origin": []string{gw.URL}})
	if err != nil {
		t.Fatalf("failed to dial gateway voice ws: %v", err)
	}
	defer client.Close()

	_ = client.SetReadDeadline(time.Now().Add(3 * time.Second))
	_, _, err = client.ReadMessage()
	ce, ok := err.(*websocket.CloseError)
	if !ok {
		t.Fatalf("expected CloseError on upstream 500 dial failure, got %T (%v)", err, err)
	}
	if ce.Code != websocket.CloseInternalServerErr {
		t.Fatalf("expected close code %d, got %d", websocket.CloseInternalServerErr, ce.Code)
	}
}

// Fix #24 (P1): SyncHistoricalTrajectories must perform disk I/O outside loadedCascadesMu
// and guard all writes to loadedCascades with lastSyncedPort == port.
func TestAuditCore_SyncHistoricalTrajectoriesPortSwitchRace(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("MGY_MAX_HISTORICAL_SYNC", "1")
	setActiveAntigravityDataDir("")
	defer setActiveAntigravityDataDir("")

	convDir := filepath.Join(home, ".gemini", "antigravity", "conversations")
	annDir := filepath.Join(home, ".gemini", "antigravity", "annotations")
	if err := os.MkdirAll(convDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(annDir, 0o700); err != nil {
		t.Fatal(err)
	}

	// Create 3 DBs: one archived, two active (cap=1 so one active is skipped, one is loaded).
	archivedID := "11111111-1111-1111-1111-111111111111"
	activeNewID := "22222222-2222-2222-2222-222222222222"
	activeOldID := "33333333-3333-3333-3333-333333333333"
	payload := bytes.Repeat([]byte("x"), 60*1024)
	for _, id := range []string{archivedID, activeNewID, activeOldID} {
		if err := os.WriteFile(filepath.Join(convDir, id+".db"), payload, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now()
	_ = os.Chtimes(filepath.Join(convDir, activeOldID+".db"), now.Add(-2*time.Hour), now.Add(-2*time.Hour))
	_ = os.Chtimes(filepath.Join(convDir, activeNewID+".db"), now, now)
	if err := os.WriteFile(filepath.Join(annDir, archivedID+".pbtxt"), []byte("archived: true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	invalidateAnnotationCache(archivedID)

	// Reset global historical sync state.
	defaultTrajCache.loadedCascadesMu.Lock()
	defaultTrajCache.loadedCascades = make(map[string]bool)
	defaultTrajCache.lastSyncedPort = 0
	defaultTrajCache.syncingPort = 0
	defaultTrajCache.syncingDone = nil
	defaultTrajCache.loadedCascadesMu.Unlock()

	loadStarted := make(chan struct{})
	loadRelease := make(chan struct{})
	p, ts := newPhase4MockProxy(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/LoadTrajectory") {
			select {
			case <-loadStarted:
			default:
				close(loadStarted)
			}
			<-loadRelease
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{}`))
			return
		}
		w.WriteHeader(http.StatusOK)
	})
	u, _ := url.Parse(ts.URL)
	port1, _ := strconv.Atoi(u.Port())
	port2 := port1 + 1000

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		_ = p.SyncHistoricalTrajectories(port1, "tok1")
	}()
	<-loadStarted

	// Simulate port switch to port2 while port1's LoadTrajectory is in flight.
	defaultTrajCache.loadedCascadesMu.Lock()
	defaultTrajCache.lastSyncedPort = port2
	defaultTrajCache.loadedCascades = make(map[string]bool)
	defaultTrajCache.loadedCascadesMu.Unlock()

	close(loadRelease)
	wg.Wait()

	defaultTrajCache.loadedCascadesMu.RLock()
	gotLastPort := defaultTrajCache.lastSyncedPort
	polluted := defaultTrajCache.loadedCascades[activeNewID] || defaultTrajCache.loadedCascades[activeOldID] || defaultTrajCache.loadedCascades[archivedID]
	defaultTrajCache.loadedCascadesMu.RUnlock()

	if gotLastPort != port2 {
		t.Fatalf("expected lastSyncedPort=%d, got %d", port2, gotLastPort)
	}
	if polluted {
		t.Fatalf("port1 sync polluted port2's loadedCascades map")
	}
}

// Fix #37 (P2): Core correctness, cross-platform, UTF-8 truncation, FTS NULL snippet, and .pbtxt parsing.
func TestAuditCore_CoreCorrectnessFixes(t *testing.T) {
	t.Run("CursorSetMobileFocusClearsOldTitleOnCascadeChange", func(t *testing.T) {
		p := NewProxy(inspector.NewInspector(time.Hour))
		p.SetMobileFocus("cascade-a", "Alpha Title")
		p.SetMobileFocus("cascade-b", "")
		p.cursorMu.RLock()
		gotID := p.mobileCascadeID
		gotTitle := p.mobileTitle
		p.cursorMu.RUnlock()
		if gotID != "cascade-b" {
			t.Fatalf("expected mobileCascadeID=cascade-b, got %q", gotID)
		}
		if gotTitle != "" {
			t.Fatalf("expected mobileTitle cleared when switching to new cascade with empty title, got %q", gotTitle)
		}
		// Same cascade with empty title should still preserve existing non-empty title.
		p.SetMobileFocus("cascade-b", "Beta Title")
		p.SetMobileFocus("cascade-b", "")
		p.cursorMu.RLock()
		gotTitle = p.mobileTitle
		p.cursorMu.RUnlock()
		if gotTitle != "Beta Title" {
			t.Fatalf("expected same cascade empty title to preserve Beta Title, got %q", gotTitle)
		}
	})

	t.Run("SummaryEnrichmentFlushRestoresDirtyOnError", func(t *testing.T) {
		tmp := t.TempDir()
		blockerFile := filepath.Join(tmp, "not-a-dir")
		if err := os.WriteFile(blockerFile, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		var store SummaryEnrichmentStore
		store.ResetForTest(filepath.Join(blockerFile, "summary_enrichment.json"))
		store.mu.Lock()
		store.entries["cid-1"] = SummaryEnrichment{CascadeID: "cid-1", FallbackTitle: "Hello"}
		store.dirty = true
		store.mu.Unlock()

		if err := store.Flush(); err == nil {
			t.Fatalf("expected Flush() to fail when parent path is a regular file")
		}
		store.mu.Lock()
		stillDirty := store.dirty
		store.mu.Unlock()
		if !stillDirty {
			t.Fatalf("expected s.dirty restored to true after failed Flush()")
		}

		// Redirect to writable path and verify atomic write succeeds and clears dirty.
		goodPath := filepath.Join(tmp, "ok", "summary_enrichment.json")
		store.mu.Lock()
		store.customPath = goodPath
		store.loadedPath = goodPath
		store.mu.Unlock()
		if err := store.Flush(); err != nil {
			t.Fatalf("expected Flush() to succeed on writable path, got %v", err)
		}
		if _, err := os.Stat(goodPath); err != nil {
			t.Fatalf("expected persisted file at %s: %v", goodPath, err)
		}
	})

	t.Run("LocalStoreFTSNullSnippetGuard", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("HOME", home)
		t.Setenv("USERPROFILE", home)

		pyBin, err := findPythonExecutable()
		if err != nil || pyBin == "" {
			t.Skip("python3 not installed in environment")
		}
		dbPath := filepath.Join(home, "fts_null.db")
		setupScript := `
import sqlite3, sys
conn = sqlite3.connect(sys.argv[1])
conn.execute("CREATE TABLE conversation_summaries (conversation_id TEXT, title TEXT, last_modified_time TEXT)")
conn.execute("CREATE VIRTUAL TABLE conversations_fts USING fts5(conversation_id, title, project, workspace, c4, c5, c6, c7, c8, c9, c10, c11, c12, body, chunk_first_step)")
conn.execute("INSERT INTO conversation_summaries VALUES ('cid-null', 'Alpha', '2026-01-01T00:00:00Z')")
conn.execute("INSERT INTO conversations_fts VALUES ('cid-null', 'AlphaToken', 'proj', 'ws', '', '', '', '', '', '', '', '', '', NULL, 0)")
conn.commit()
conn.close()
`
		if out, err := exec.Command(pyBin, "-c", setupScript, dbPath).CombinedOutput(); err != nil {
			t.Fatalf("failed to create test FTS5 DB: %v (%s)", err, string(out))
		}
		results, err := searchConversationsFTS5ViaPython(context.Background(), dbPath, "AlphaToken", 5)
		if err != nil {
			t.Fatalf("searchConversationsFTS5ViaPython failed on NULL snippet column: %v", err)
		}
		if len(results) != 1 || results[0].CascadeID != "cid-null" {
			t.Fatalf("unexpected FTS results: %+v", results)
		}
	})

	t.Run("TrajectoryParseURIAndWindowsSlashes", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("HOME", home)
		t.Setenv("USERPROFILE", home)

		if !isBrainArtifactURI(`C:\Users\Alice\.gemini\antigravity\brain\cid-1\implementation_plan.md`) {
			t.Fatalf("expected Windows backslash brain path to be recognized as brain artifact")
		}
		if isBrainArtifactURI(`C:\Users\Alice\.gemini\antigravity\brain\cid-1\scratch\note.md`) {
			t.Fatalf("expected Windows backslash scratch path to be excluded")
		}

		// Percent-encoded space in file:// URI must decode via uriToFilePath when extracting artifacts.
		brainDir := filepath.Join(home, ".gemini", "antigravity", "brain", "cid space")
		if err := os.MkdirAll(brainDir, 0o700); err != nil {
			t.Fatal(err)
		}
		mdFile := filepath.Join(brainDir, "design doc.md")
		if err := os.WriteFile(mdFile, []byte("# Design\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(mdFile+".metadata.json", []byte(`{"summary":"My Design","userFacing":true}`), 0o600); err != nil {
			t.Fatal(err)
		}
		encodedURI := filePathToURI(mdFile)
		arts := extractArtifactsFromText(fmt.Sprintf("See [Design](%s)", encodedURI))
		if len(arts) != 1 || arts[0].Summary != "My Design" {
			t.Fatalf("expected percent-encoded brain artifact to load metadata via uriToFilePath, got %+v", arts)
		}
	})

	t.Run("AntigravityPathsIsPathWithinHomeWindowsCaseFold", func(t *testing.T) {
		if !isPathWithinHomeForOS("windows", "/Users/Alice", "/users/alice/.gemini/antigravity") {
			t.Fatalf("expected Windows case-folded path within home to return true")
		}
		if isPathWithinHomeForOS("windows", "/Users/Alice", "/users/bob/.gemini/antigravity") {
			t.Fatalf("expected different user path to return false on Windows")
		}
		if isPathWithinHomeForOS("linux", "/Users/Alice", "/users/alice/.gemini/antigravity") {
			t.Fatalf("expected case-sensitive check on Linux to return false")
		}
	})

	t.Run("TruncateDiagnosticUTF8ValidOutput", func(t *testing.T) {
		samples := []string{
			"你好世界",
			"prefix-😀🎉-中文-Ω-end",
			"hello\uFFFDworld",
			"αβγδεζηθ",
		}
		for _, s := range samples {
			for limit := 1; limit <= len(s); limit++ {
				out := truncateDiagnosticUTF8(s, limit)
				if len(out) > limit {
					t.Fatalf("truncateDiagnosticUTF8(%q, %d) exceeded limit: len=%d", s, limit, len(out))
				}
				if !utf8.ValidString(out) {
					t.Fatalf("truncateDiagnosticUTF8(%q, %d) produced invalid UTF-8: %x", s, limit, []byte(out))
				}
			}
		}
		// Ensure literal U+FFFD at exact rune boundary is preserved, while cut U+FFFD is dropped.
		s := "a\uFFFDb" // bytes: 'a' (1) + U+FFFD (3) + 'b' (1)
		if got := truncateDiagnosticUTF8(s, 4); got != "a\uFFFD" {
			t.Fatalf("expected complete U+FFFD preserved at boundary, got %q (%x)", got, []byte(got))
		}
		if got := truncateDiagnosticUTF8(s, 3); got != "a" {
			t.Fatalf("expected truncated U+FFFD dropped cleanly, got %q (%x)", got, []byte(got))
		}
	})

	t.Run("PbtxtAnnotationsIgnoreQuotedStringsAndTrimCRLF", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("HOME", home)
		t.Setenv("USERPROFILE", home)
		setActiveAntigravityDataDir("")
		defer setActiveAntigravityDataDir("")

		cid := "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"
		annDir := filepath.Join(home, ".gemini", "antigravity", "annotations")
		if err := os.MkdirAll(annDir, 0o700); err != nil {
			t.Fatal(err)
		}
		annPath := filepath.Join(annDir, cid+".pbtxt")
		trickyTitle := `Fix archived:true pinned:true starred:true permission_preset:AGENT_PERMISSION_PRESET_TURBO`
		initial := fmt.Sprintf("title: %q\r\n", trickyTitle)
		if err := os.WriteFile(annPath, []byte(initial), 0o600); err != nil {
			t.Fatal(err)
		}
		invalidateAnnotationCache(cid)

		// Reading must ignore field-like substrings inside the quoted title.
		if archived, found := readAnnotationArchived(cid); found || archived {
			t.Fatalf("readAnnotationArchived matched inside quoted title: found=%v archived=%v", found, archived)
		}
		if pinned, found := readAnnotationPinned(cid); found || pinned {
			t.Fatalf("readAnnotationPinned matched inside quoted title: found=%v pinned=%v", found, pinned)
		}
		if starred, found := readAnnotationStarred(cid); found || starred {
			t.Fatalf("readAnnotationStarred matched inside quoted title: found=%v starred=%v", found, starred)
		}
		if preset := readAnnotationPermissionPreset(cid); preset != "" {
			t.Fatalf("readAnnotationPermissionPreset matched inside quoted title: %q", preset)
		}

		// Writing top-level fields must trim \r\n cleanly and keep the quoted title intact.
		writeAnnotationArchived(cid, true)
		writeAnnotationPinned(cid, true)
		writeAnnotationStarred(cid, true)
		writeAnnotationPermissionPreset(cid, "AGENT_PERMISSION_PRESET_REQUEST_REVIEW")

		rawBytes, err := os.ReadFile(annPath)
		if err != nil {
			t.Fatal(err)
		}
		rawStr := string(rawBytes)
		if strings.Contains(rawStr, "\r") {
			t.Fatalf("expected CRLF trimmed before appending fields, got %q", rawStr)
		}
		if gotTitle := readAnnotationTitle(cid); gotTitle != trickyTitle {
			t.Fatalf("quoted title corrupted after field writes:\ngot:  %q\nwant: %q\nraw:  %q", gotTitle, trickyTitle, rawStr)
		}
		if archived, found := readAnnotationArchived(cid); !found || !archived {
			t.Fatalf("expected archived=true, got found=%v archived=%v (raw=%q)", found, archived, rawStr)
		}
		if pinned, found := readAnnotationPinned(cid); !found || !pinned {
			t.Fatalf("expected pinned=true, got found=%v pinned=%v (raw=%q)", found, pinned, rawStr)
		}
		if starred, found := readAnnotationStarred(cid); !found || !starred {
			t.Fatalf("expected starred=true, got found=%v starred=%v (raw=%q)", found, starred, rawStr)
		}
		if preset := readAnnotationPermissionPreset(cid); preset != "AGENT_PERMISSION_PRESET_REQUEST_REVIEW" {
			t.Fatalf("expected preset=AGENT_PERMISSION_PRESET_REQUEST_REVIEW, got %q (raw=%q)", preset, rawStr)
		}

		// Updating & clearing permission_preset must only touch the top-level field, never the title.
		writeAnnotationArchived(cid, false)
		writeAnnotationPinned(cid, false)
		writeAnnotationPermissionPreset(cid, "AGENT_PERMISSION_PRESET_DEFAULT")
		if preset := readAnnotationPermissionPreset(cid); preset != "AGENT_PERMISSION_PRESET_DEFAULT" {
			t.Fatalf("expected updated preset=AGENT_PERMISSION_PRESET_DEFAULT, got %q", preset)
		}
		writeAnnotationPermissionPreset(cid, "")
		if preset := readAnnotationPermissionPreset(cid); preset != "" {
			t.Fatalf("expected cleared preset='', got %q", preset)
		}
		if gotTitle := readAnnotationTitle(cid); gotTitle != trickyTitle {
			t.Fatalf("quoted title corrupted after clearing permission_preset: got %q, want %q", gotTitle, trickyTitle)
		}
		if archived, found := readAnnotationArchived(cid); !found || archived {
			t.Fatalf("expected archived=false after update, got found=%v archived=%v", found, archived)
		}
		if pinned, found := readAnnotationPinned(cid); !found || pinned {
			t.Fatalf("expected pinned=false after update, got found=%v pinned=%v", found, pinned)
		}
	})
}

var _ io.ReadCloser = auditErrReadCloser{}
