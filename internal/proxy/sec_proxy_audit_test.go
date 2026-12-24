package proxy

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/inspector"

	"github.com/gorilla/websocket"
)

func TestDisableTurbo_JetboxWriteState_NonPOSTAndDualDuplicateKeyBypasses(t *testing.T) {
	t.Setenv("MGY_DISABLE_TURBO", "1")

	var upstreamHits atomic.Int32
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Audit-Attack") == "1" {
			upstreamHits.Add(1)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{}`))
	}))
	defer upstream.Close()
	u, _ := url.Parse(upstream.URL)
	port, _ := strconv.Atoi(u.Port())

	p := NewProxy(&stubDiscoverer{info: &inspector.InstanceInfo{
		PID:          4101,
		Port:         port,
		CSRFToken:    "tok",
		DiscoveredAt: time.Now(),
		IsHealthy:    true,
	}})
	p.SetTestUpstream(port, "tok")

	// 1. Non-POST ConnectRPC GET must fail closed on JetboxWriteState and SetUserSettings.
	for _, rpcPath := range []string{
		"/api/exa.language_server_pb.LanguageServerService/JetboxWriteState",
		"/api/exa.language_server_pb.LanguageServerService/SetUserSettings",
	} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, rpcPath+"?connect=v1&encoding=json&message=%7B%7D", nil)
		req.Header.Set("X-Audit-Attack", "1")
		p.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("GET %s under MGY_DISABLE_TURBO=1 returned %d, want 403 (body=%s)", rpcPath, rec.Code, rec.Body.String())
		}
	}

	// 2. Dual-key (camelCase + snake_case) and duplicate-key JSON smuggling must all fail closed.
	blockedPayloads := []struct {
		name string
		path string
		body string
	}{
		{
			name: "JetboxWriteState dual userSettings + user_settings",
			path: "/api/exa.language_server_pb.LanguageServerService/JetboxWriteState",
			body: `{"userConfig":{"userSettings":{},"user_settings":{"permissionPreset":"AGENT_PERMISSION_PRESET_TURBO"}}}`,
		},
		{
			name: "JetboxWriteState dual userConfig + user_config",
			path: "/api/exa.language_server_pb.LanguageServerService/JetboxWriteState",
			body: `{"userConfig":{"userSettings":{}},"user_config":{"userSettings":{"permissionPreset":"AGENT_PERMISSION_PRESET_TURBO"}}}`,
		},
		{
			name: "JetboxWriteState duplicate key first-turbo second-default",
			path: "/api/exa.language_server_pb.LanguageServerService/JetboxWriteState",
			body: `{"userConfig":{"userSettings":{"permissionPreset":"AGENT_PERMISSION_PRESET_TURBO","permissionPreset":"AGENT_PERMISSION_PRESET_DEFAULT"}}}`,
		},
		{
			name: "UpdatePermissionSettings duplicate key",
			path: "/api/exa.language_server_pb.LanguageServerService/UpdatePermissionSettings",
			body: `{"settings":{"autoExecutionPolicy":"CASCADE_COMMANDS_AUTO_EXECUTION_TURBO"},"settings":{}}`,
		},
		{
			name: "UpdatePermissionSettings nested user_settings turbo",
			path: "/api/exa.language_server_pb.LanguageServerService/UpdatePermissionSettings",
			body: `{"settings":{},"user_settings":{"permissionPreset":"AGENT_PERMISSION_PRESET_TURBO"}}`,
		},
		{
			name: "SetUserSettings turbo",
			path: "/api/exa.language_server_pb.LanguageServerService/SetUserSettings",
			body: `{"userSettings":{"autoExecutionPolicy":"CASCADE_COMMANDS_AUTO_EXECUTION_EAGER"}}`,
		},
		{
			name: "UpdateConversationAnnotations duplicate annotations key",
			path: "/api/exa.language_server_pb.LanguageServerService/UpdateConversationAnnotations",
			body: `{"cascadeIds":["cid-1"],"annotations":{"permissionPreset":"AGENT_PERMISSION_PRESET_TURBO"},"annotations":{"title":"safe"}}`,
		},
	}

	for _, tc := range blockedPayloads {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("X-Audit-Attack", "1")
			p.ServeHTTP(rec, req)
			if rec.Code != http.StatusForbidden {
				t.Fatalf("%s: status = %d, want 403 (body=%s)", tc.name, rec.Code, rec.Body.String())
			}
		})
	}
	if hits := upstreamHits.Load(); hits != 0 {
		t.Fatalf("blocked turbo bypasses reached upstream %d times", hits)
	}

	// 3. Safe non-turbo JetboxWriteState and SetUserSettings requests still succeed.
	for _, tc := range []struct {
		path string
		body string
	}{
		{"/api/exa.language_server_pb.LanguageServerService/JetboxWriteState", `{"userConfig":{"userSettings":{"permissionPreset":"AGENT_PERMISSION_PRESET_DEFAULT"}}}`},
		{"/api/exa.language_server_pb.LanguageServerService/SetUserSettings", `{"userSettings":{"theme":"dark"}}`},
	} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(tc.body))
		req.Header.Set("Content-Type", "application/json")
		p.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("safe POST %s status = %d, want 200 (body=%s)", tc.path, rec.Code, rec.Body.String())
		}
	}
}

func TestDisableTerminal_BlocksStreamTerminalShellCommandAndValidateSetupScript(t *testing.T) {
	t.Setenv("MGY_DISABLE_TERMINAL", "1")

	var upstreamHits atomic.Int32
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Audit-Attack") == "1" {
			upstreamHits.Add(1)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer upstream.Close()
	u, _ := url.Parse(upstream.URL)
	port, _ := strconv.Atoi(u.Port())

	p := NewProxy(&stubDiscoverer{info: &inspector.InstanceInfo{
		PID:          4102,
		Port:         port,
		CSRFToken:    "tok",
		DiscoveredAt: time.Now(),
		IsHealthy:    true,
	}})
	p.SetTestUpstream(port, "tok")

	for _, method := range []string{
		"StreamTerminalShellCommand",
		"ValidateTerminalSetupScript",
		"CreateTerminal",
		"SendTerminalInput",
	} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/"+method, strings.NewReader(`{}`))
		req.Header.Set("X-Audit-Attack", "1")
		p.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("POST %s under MGY_DISABLE_TERMINAL=1 returned %d, want 403", method, rec.Code)
		}
	}
	if hits := upstreamHits.Load(); hits != 0 {
		t.Fatalf("blocked terminal RPCs reached upstream %d times", hits)
	}
}

func TestConnectWebSocket_EnforcesHostSecurityPolicies(t *testing.T) {
	t.Setenv("MGY_DISABLE_TERMINAL", "1")
	t.Setenv("MGY_DISABLE_TURBO", "1")
	t.Setenv("MGY_DISABLE_REMOTE_UPDATE", "1")

	var upstreamFrames atomic.Int32
	var lastUpstreamFrame atomic.Value
	upstreamSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		up := websocket.Upgrader{CheckOrigin: func(r *http.Request) bool { return true }}
		conn, err := up.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		for {
			mt, msg, err := conn.ReadMessage()
			if err != nil {
				return
			}
			upstreamFrames.Add(1)
			lastUpstreamFrame.Store(string(msg))
			sid := extractJSONStringField(msg, "streamId")
			_ = conn.WriteMessage(mt, []byte(`{"streamId":"`+sid+`","type":"end","statusCode":200}`))
		}
	}))
	defer upstreamSrv.Close()
	u, _ := url.Parse(upstreamSrv.URL)
	port, _ := strconv.Atoi(u.Port())

	p := NewProxy(&stubDiscoverer{info: &inspector.InstanceInfo{
		PID:          4103,
		Port:         port,
		CSRFToken:    "tok",
		DiscoveredAt: time.Now(),
		IsHealthy:    true,
	}})
	p.SetTestUpstream(port, "tok")

	gw := httptest.NewServer(http.HandlerFunc(p.HandleWebSocket))
	defer gw.Close()

	dialClient := func(t *testing.T) *websocket.Conn {
		t.Helper()
		c, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(gw.URL, "http")+"/connect-websocket", nil)
		if err != nil {
			t.Fatalf("dial /connect-websocket: %v", err)
		}
		t.Cleanup(func() { _ = c.Close() })
		return c
	}

	// 1. Blocked terminal, remote-update, unicode-escaped, and turbo RPCs return 403 end frames without touching upstream.
	client := dialClient(t)
	blockedCases := []struct {
		name     string
		streamID string
		frame    string
	}{
		{
			name:     "CreateTerminal blocked",
			streamID: "s-term-1",
			frame:    `{"streamId":"s-term-1","type":"start","procedure":"/exa.language_server_pb.LanguageServerService/CreateTerminal","stream":false,"payload":{}}`,
		},
		{
			name:     "StreamTerminalShellCommand unicode-escape blocked",
			streamID: "s-term-2",
			frame:    `{"streamId":"s-term-2","type":"start","procedure":"/exa.language_server_pb.LanguageServerService/Stream\u0054erminalShellCommand","stream":true,"payload":{}}`,
		},
		{
			name:     "ApplyUpdate blocked",
			streamID: "s-upd-1",
			frame:    `{"streamId":"s-upd-1","type":"start","procedure":"/exa.language_server_pb.LanguageServerService/ApplyUpdate","stream":false,"payload":{}}`,
		},
		{
			name:     "UpdatePermissionSettings turbo blocked",
			streamID: "s-turbo-1",
			frame:    `{"streamId":"s-turbo-1","type":"start","procedure":"/exa.language_server_pb.LanguageServerService/UpdatePermissionSettings","stream":false,"payload":{"preset":"AGENT_PERMISSION_PRESET_TURBO"}}`,
		},
		{
			name:     "JetboxWriteState dual-key turbo blocked",
			streamID: "s-turbo-2",
			frame:    `{"streamId":"s-turbo-2","type":"start","procedure":"/exa.language_server_pb.LanguageServerService/JetboxWriteState","stream":false,"payload":{"userConfig":{"userSettings":{},"user_settings":{"permissionPreset":"AGENT_PERMISSION_PRESET_TURBO"}}}}`,
		},
		{
			name:     "UpdateConversationAnnotations turbo blocked",
			streamID: "s-turbo-3",
			frame:    `{"streamId":"s-turbo-3","type":"start","procedure":"/exa.language_server_pb.LanguageServerService/UpdateConversationAnnotations","stream":false,"payload":{"annotations":{"permission_preset":"AGENT_PERMISSION_PRESET_AUTO"}}}`,
		},
		{
			name:     "Unknown stream data frame fails closed",
			streamID: "s-unknown-data",
			frame:    `{"streamId":"s-unknown-data","type":"data","payload":{"preset":"AGENT_PERMISSION_PRESET_TURBO"}}`,
		},
	}

	for _, tc := range blockedCases {
		if err := client.WriteMessage(websocket.TextMessage, []byte(tc.frame)); err != nil {
			t.Fatalf("%s write: %v", tc.name, err)
		}
		_ = client.SetReadDeadline(time.Now().Add(2 * time.Second))
		_, resp, err := client.ReadMessage()
		if err != nil {
			t.Fatalf("%s read error frame: %v", tc.name, err)
		}
		var parsed struct {
			StreamID   string `json:"streamId"`
			Type       string `json:"type"`
			StatusCode int    `json:"statusCode"`
		}
		if err := json.Unmarshal(resp, &parsed); err != nil {
			t.Fatalf("%s unmarshal %q: %v", tc.name, string(resp), err)
		}
		if parsed.StreamID != tc.streamID || parsed.Type != "end" || parsed.StatusCode != http.StatusForbidden {
			t.Fatalf("%s got %s, want 403 end for %s", tc.name, string(resp), tc.streamID)
		}
	}
	if hits := upstreamFrames.Load(); hits != 0 {
		t.Fatalf("blocked /connect-websocket frames reached upstream %d times (last=%v)", hits, lastUpstreamFrame.Load())
	}

	// 2. Multi-frame stream smuggling: start JetboxWriteState with empty payload, then send turbo data frame.
	startSafe := `{"streamId":"s-split-1","type":"start","procedure":"/exa.language_server_pb.LanguageServerService/JetboxWriteState","stream":true}`
	if err := client.WriteMessage(websocket.TextMessage, []byte(startSafe)); err != nil {
		t.Fatalf("write split start: %v", err)
	}
	_ = client.SetReadDeadline(time.Now().Add(2 * time.Second))
	// Note: our mock upstream immediately replies "end" on any received frame; to test multi-frame
	// tracking directly against the guard without mock auto-end, verify guard state AND live allow path.
	_, respStart, err := client.ReadMessage()
	if err != nil || !strings.Contains(string(respStart), `"statusCode":200`) {
		t.Fatalf("expected safe start frame to pass, got err=%v resp=%s", err, string(respStart))
	}

	guard := newWSHostPolicyGuard()
	d1 := guard.evaluateTextFrame([]byte(startSafe))
	if d1.action != wsPolicyAllow {
		t.Fatalf("split start decision = %+v, want allow", d1)
	}
	d2 := guard.evaluateTextFrame([]byte(`{"streamId":"s-split-1","type":"data","payload":{"userConfig":{"userSettings":{"permissionPreset":"AGENT_PERMISSION_PRESET_TURBO"}}}}`))
	if d2.action != wsPolicyRejectStream {
		t.Fatalf("split turbo data decision = %+v, want reject stream", d2)
	}
	// Follow-up frames on an already-blocked stream are dropped silently.
	d3 := guard.evaluateTextFrame([]byte(`{"streamId":"s-split-1","type":"data","payload":{}}`))
	if d3.action != wsPolicyDropSilent {
		t.Fatalf("follow-up frame on blocked stream = %+v, want drop silent", d3)
	}

	// 2b. Multi-frame procedure override smuggling: start UpdatePermissionSettings with stream:true,
	// then send data frame claiming a benign procedure alongside TURBO payload -> MUST fail closed!
	overrideStart := `{"streamId":"s-override-1","type":"start","procedure":"/exa.language_server_pb.LanguageServerService/UpdatePermissionSettings","stream":true}`
	if d := guard.evaluateTextFrame([]byte(overrideStart)); d.action != wsPolicyAllow {
		t.Fatalf("override start decision = %+v, want allow", d)
	}
	overrideData := `{"streamId":"s-override-1","type":"data","procedure":"/exa.language_server_pb.LanguageServerService/GetStatus","payload":{"preset":"AGENT_PERMISSION_PRESET_TURBO"}}`
	if d := guard.evaluateTextFrame([]byte(overrideData)); d.action != wsPolicyRejectStream {
		t.Fatalf("procedure-override smuggling decision = %+v, want reject stream", d)
	}
	// Follow-up frame on the rejected override stream is also dropped silently.
	if d := guard.evaluateTextFrame([]byte(`{"streamId":"s-override-1","type":"data","payload":{"preset":"AGENT_PERMISSION_PRESET_TURBO"}}`)); d.action != wsPolicyDropSilent {
		t.Fatalf("post-override follow-up decision = %+v, want drop silent", d)
	}
	// Percent-encoded procedure path must be rejected.
	pctFrame := `{"streamId":"s-pct-1","type":"start","procedure":"/exa.language_server_pb.LanguageServerService/Create%54erminal","stream":false,"payload":{}}`
	if d := guard.evaluateTextFrame([]byte(pctFrame)); d.action != wsPolicyRejectStream {
		t.Fatalf("percent-encoded procedure decision = %+v, want reject stream", d)
	}

	// 3. Safe non-policy RPC continues working normally on the same multiplexed WS.
	beforeSafe := upstreamFrames.Load()
	safeFrame := `{"streamId":"s-ok-1","type":"start","procedure":"/exa.language_server_pb.LanguageServerService/GetAuthStatus","stream":false,"payload":{}}`
	if err := client.WriteMessage(websocket.TextMessage, []byte(safeFrame)); err != nil {
		t.Fatalf("write safe frame: %v", err)
	}
	_ = client.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, safeResp, err := client.ReadMessage()
	if err != nil || !strings.Contains(string(safeResp), `"statusCode":200`) {
		t.Fatalf("safe RPC failed under active policies: err=%v resp=%s", err, string(safeResp))
	}
	if upstreamFrames.Load() != beforeSafe+1 {
		t.Fatalf("expected safe RPC to reach upstream")
	}

	// 4. Binary frame under active host policy must fail closed (never reach upstream).
	binClient := dialClient(t)
	beforeBin := upstreamFrames.Load()
	if err := binClient.WriteMessage(websocket.BinaryMessage, []byte("CreateTerminal-binary-smuggle")); err != nil {
		t.Fatalf("write binary frame: %v", err)
	}
	_ = binClient.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, _, binReadErr := binClient.ReadMessage()
	if binReadErr == nil {
		t.Fatalf("expected binary frame under active host policy to close connection")
	}
	if upstreamFrames.Load() != beforeBin {
		t.Fatalf("binary frame reached upstream under active host policy")
	}
}

func TestGitPush_RejectsForceRefspecBranchNameAndUsesLiteralPathspecs(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Fatalf("git binary required for test: %v", err)
	}

	// 1. Unit check on branch safety helper.
	for _, bad := range []string{"", "-f", "+main", "main:refs/heads/other", "a..b", "a b", "feat@{0}"} {
		if isSafeGitPushBranchName(bad) {
			t.Fatalf("isSafeGitPushBranchName(%q) = true, want false", bad)
		}
	}
	for _, good := range []string{"main", "feat/sec-hardening", "release-1.2.3", "user_topic"} {
		if !isSafeGitPushBranchName(good) {
			t.Fatalf("isSafeGitPushBranchName(%q) = false, want true", good)
		}
	}

	// 2. End-to-end: repo checked out on a branch literally named "+main" must be refused by gitPush
	// instead of executing `git push --set-upstream -- origin +main` (force-push!).
	repo := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=Test",
			"GIT_AUTHOR_EMAIL=test@example.com",
			"GIT_COMMITTER_NAME=Test",
			"GIT_COMMITTER_EMAIL=test@example.com",
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v (%s)", args, err, string(out))
		}
	}
	run("init", "-b", "+main")
	if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("v1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	run("add", "a.txt")
	run("commit", "-m", "init")

	if _, err := gitPush(context.Background(), repo); err == nil || !strings.Contains(err.Error(), "非法的分支名称") {
		t.Fatalf("gitPush on +main branch returned err=%v, want illegal branch error", err)
	}
}

func TestHandleUpstreamLaunch_RejectsGuestShareAndRPCMuxBlocksGatewayHeaders(t *testing.T) {
	p := NewProxy(&stubDiscoverer{})

	// 1. Guest share context must be rejected on POST /gateway/upstream/launch.
	req := httptest.NewRequest(http.MethodPost, "/gateway/upstream/launch", nil)
	ctx := context.WithValue(req.Context(), auth.GuestShareContextKey, &auth.GuestShare{CascadeID: "cid-1"})
	req = req.WithContext(ctx)
	rec := httptest.NewRecorder()
	p.HandleUpstreamLaunch(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("guest POST /gateway/upstream/launch status = %d, want 403 (body=%s)", rec.Code, rec.Body.String())
	}

	// 2. isRPCMuxBlockedHeader blocks gateway auth/internal headers.
	for _, hdr := range []string{
		"X-Device-Token",
		"X-Auth-Token",
		"X-Admin-Token",
		"X-Gateway-Secret",
		"X-Relay-Client-IP",
		"X-Hub-Node",
	} {
		if !isRPCMuxBlockedHeader(hdr) {
			t.Fatalf("isRPCMuxBlockedHeader(%q) = false, want true", hdr)
		}
	}

	// 3. isValidGitHubPRRef rejects malicious/metadata GITHUB_ENTERPRISE_HOST values.
	for _, badHost := range []string{"169.254.169.254", "127.0.0.1:8080", "evil.com/path", "metadata.google.internal"} {
		t.Setenv("GITHUB_ENTERPRISE_HOST", badHost)
		if isValidGitHubPRRef(GitHubPullRequestRef{Host: badHost, Owner: "org", Repo: "repo", Number: 1}) {
			t.Fatalf("isValidGitHubPRRef accepted unsafe host %q", badHost)
		}
	}
}

func TestValidateContextLinkURL_BlocksSSRFMetadataLoopbackAndUserinfo(t *testing.T) {
	blocked := []string{
		"http://169.254.169.254/latest/meta-data/",
		"http://metadata.google.internal/computeMetadata/v1/",
		"http://100.100.100.200/latest/meta-data/",
		"http://[fd00:ec2::254]/latest/meta-data/",
		"http://127.0.0.1:58900/gateway/status",
		"http://localhost:8080/admin",
		"http://[::1]:58900/",
		"http://2130706433/",
		"https://user:pass@example.com/secret",
		"file:///etc/passwd",
		"javascript:alert(1)",
	}
	for _, raw := range blocked {
		if got, err := validateContextLinkURL(raw); err == nil {
			t.Fatalf("validateContextLinkURL(%q) accepted as %q, want error", raw, got)
		}
	}
	if got, err := validateContextLinkURL("https://docs.example.com/guide"); err != nil || got != "https://docs.example.com/guide" {
		t.Fatalf("validateContextLinkURL(safe) = (%q, %v), want safe URL", got, err)
	}
}
