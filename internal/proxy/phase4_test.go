package proxy

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"antigravity-mobile/internal/testutil"
)

func newPhase4MockProxy(t *testing.T, handler http.HandlerFunc) (*Proxy, *httptest.Server) {
	t.Helper()
	ts := httptest.NewTLSServer(handler)
	t.Cleanup(ts.Close)
	u, err := url.Parse(ts.URL)
	if err != nil {
		t.Fatalf("parse url: %v", err)
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil {
		t.Fatalf("parse port: %v", err)
	}
	p := &Proxy{
		shortClient:  ts.Client(),
		mediumClient: ts.Client(),
		longClient:   ts.Client(),
		streamClient: ts.Client(),
	}
	p.SetTestUpstream(port, "test-csrf")
	return p, ts
}

func TestPhase4BrowserViewerEndpoints(t *testing.T) {
	var mu sync.Mutex
	var gotPaths []string
	var lastControlBody map[string]interface{}

	p, _ := newPhase4MockProxy(t, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		gotPaths = append(gotPaths, r.URL.Path)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/exa.browser_viewer_pb.BrowserViewerService/ListBrowserTabs":
			_, _ = w.Write([]byte(`{"hasBrowserHost":true,"tabs":[{"tabId":"tab-1","title":"Login","url":"https://example.com","widthPx":1280,"heightPx":800,"agentOwned":true}]}`))
		case "/exa.browser_viewer_pb.BrowserViewerService/OpenBrowserView":
			_, _ = w.Write([]byte(`{"sessionId":"sess-1","expiresUnixMs":1999999999000,"tab":{"tabId":"tab-1","url":"https://example.com"}}`))
		case "/exa.browser_viewer_pb.BrowserViewerService/ReadBrowserFrame":
			_, _ = w.Write([]byte(`{"imageData":"iVBORw0KGgo=","mimeType":"image/png","widthPx":960,"heightPx":600}`))
		case "/exa.browser_viewer_pb.BrowserViewerService/TakeBrowserControl":
			_, _ = w.Write([]byte(`{"controlToken":"tok-abc","controlExpiresUnixMs":1999999999000}`))
		case "/exa.browser_viewer_pb.BrowserViewerService/ControlBrowserTab":
			mu.Lock()
			_ = json.NewDecoder(r.Body).Decode(&lastControlBody)
			mu.Unlock()
			_, _ = w.Write([]byte(`{"tab":{"tabId":"tab-1","url":"https://example.com/ok"}}`))
		case "/exa.browser_viewer_pb.BrowserViewerService/ReleaseBrowserControl":
			_, _ = w.Write([]byte(`{}`))
		case "/exa.browser_viewer_pb.BrowserViewerService/CloseBrowserView":
			_, _ = w.Write([]byte(`{}`))
		default:
			http.NotFound(w, r)
		}
	})

	// 1. List tabs
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/gateway/browser/tabs?cascadeId=cid-1", nil)
	p.HandleBrowserViewer(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"tab-1"`) {
		t.Fatalf("tabs failed: %d %s", rec.Code, rec.Body.String())
	}

	// 2. Open + Frame + Takeover
	for _, tc := range []struct {
		path string
		body string
		want string
	}{
		{"/gateway/browser/open", `{"cascadeId":"cid-1","tabId":"tab-1"}`, `"sess-1"`},
		{"/gateway/browser/frame", `{"cascadeId":"cid-1","sessionId":"sess-1","tabId":"tab-1"}`, `"image/png"`},
		{"/gateway/browser/takeover", `{"cascadeId":"cid-1","sessionId":"sess-1","tabId":"tab-1"}`, `"tok-abc"`},
	} {
		rec = httptest.NewRecorder()
		req = httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(tc.body))
		p.HandleBrowserViewer(rec, req)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), tc.want) {
			t.Fatalf("%s failed: %d %s", tc.path, rec.Code, rec.Body.String())
		}
	}

	// 3. Batched tap input events (including legacy xPx/yPx normalization & default button)
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/gateway/browser/control", strings.NewReader(`{
		"cascadeId":"cid-1","sessionId":"sess-1","tabId":"tab-1","controlToken":"tok-abc",
		"inputEvents":[{"kind":"pointer_down","xPx":100,"yPx":200,"buttons":1},{"kind":"pointer_up","xPx":100,"yPx":200,"buttons":0}]
	}`))
	p.HandleBrowserViewer(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("control failed: %d %s", rec.Code, rec.Body.String())
	}
	mu.Lock()
	ev, _ := lastControlBody["inputEvent"].(map[string]interface{})
	mu.Unlock()
	if ev["kind"] != "KIND_POINTER_UP" {
		t.Fatalf("expected normalized KIND_POINTER_UP, got %#v", ev)
	}
	if ev["x"] != float64(100) || ev["y"] != float64(200) {
		t.Fatalf("expected xPx/yPx normalized to x/y, got %#v", ev)
	}
	if _, hasXPx := ev["xPx"]; hasXPx {
		t.Fatalf("expected legacy xPx stripped, got %#v", ev)
	}
	if ev["button"] != "MOUSE_BUTTON_LEFT" {
		t.Fatalf("expected default MOUSE_BUTTON_LEFT for pointer_up, got %#v", ev)
	}
}

func TestPhase4BrowserViewerDraftSanitizationAndHostFlag(t *testing.T) {
	var mu sync.Mutex
	var lastTabsBody map[string]interface{}
	var returnMissingRootErr bool

	p, _ := newPhase4MockProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/exa.browser_viewer_pb.BrowserViewerService/ListBrowserTabs" {
			var body map[string]interface{}
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			lastTabsBody = body
			shouldErr := returnMissingRootErr
			mu.Unlock()
			if shouldErr {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"code":"invalid_argument","message":"root_conversation_id is empty or invalid"}`))
				return
			}
			// Proto3 JSON omits default false hasBrowserHost and empty tabs
			_, _ = w.Write([]byte(`{}`))
			return
		}
		if r.URL.Path == "/exa.browser_viewer_pb.BrowserViewerService/OpenBrowserView" {
			// Proto3 JSON encodes int64 expiresUnixMs as string
			_, _ = w.Write([]byte(`{"sessionId":"sess-str","expiresUnixMs":"1999999999000","tab":{"tabId":"builtin-browser:cid-1:t1"}}`))
			return
		}
		http.NotFound(w, r)
	})

	// 1. Draft conversation ID must be stripped and omitted hasBrowserHost defaults to false
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/gateway/browser/tabs?cascadeId=local_draft_abc123", nil)
	p.HandleBrowserViewer(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d %s", rec.Code, rec.Body.String())
	}
	mu.Lock()
	_, sentRoot := lastTabsBody["rootConversationId"]
	mu.Unlock()
	if sentRoot {
		t.Fatalf("expected local_draft_ cascadeId stripped before upstream call, got %#v", lastTabsBody)
	}
	var tabsResp map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &tabsResp); err != nil {
		t.Fatalf("decode tabs resp: %v", err)
	}
	if hasHost, ok := tabsResp["hasBrowserHost"].(bool); !ok || hasHost {
		t.Fatalf("expected explicit hasBrowserHost=false, got %#v", tabsResp)
	}

	// 2. Upstream root_conversation_id required error when rootID empty degrades cleanly to needsConversation=true
	mu.Lock()
	returnMissingRootErr = true
	mu.Unlock()
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/gateway/browser/tabs?cascadeId=draft_xyz", nil)
	p.HandleBrowserViewer(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 degraded response, got %d %s", rec.Code, rec.Body.String())
	}
	var degraded map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &degraded); err != nil {
		t.Fatalf("decode degraded resp: %v", err)
	}
	if degraded["needsConversation"] != true || degraded["hasBrowserHost"] != false {
		t.Fatalf("expected needsConversation=true and hasBrowserHost=false, got %#v", degraded)
	}

	// 3. OpenBrowserView preserves proto3 string int64 expiresUnixMs without mangling
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/gateway/browser/open", strings.NewReader(`{"cascadeId":"cid-1","tabId":"builtin-browser:cid-1:t1"}`))
	p.HandleBrowserViewer(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"expiresUnixMs":"1999999999000"`) {
		t.Fatalf("expected string expiresUnixMs preserved, got %d %s", rec.Code, rec.Body.String())
	}
}

func TestPhase4RemotesConnectAndPrompt(t *testing.T) {
	promptAnswered := make(chan string, 1)

	p, _ := newPhase4MockProxy(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/exa.remoting.RemotingService/ListRemotes":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"remotes":[{"name":"dev-linux","description":"Ubuntu dev"}]}`))
		case "/exa.remoting.RemotingService/ListConnectedRemotes":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"remotes":[]}`))
		case "/exa.language_server_pb.LanguageServerService/ListEnvironments":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"environments":[{"id":"env-1","name":"default"}]}`))
		case "/exa.remoting.RemotingService/ConnectRemote":
			w.Header().Set("Content-Type", "application/connect+json")
			writeEnv := func(flag byte, payload string) {
				var hdr [5]byte
				hdr[0] = flag
				binary.BigEndian.PutUint32(hdr[1:5], uint32(len(payload)))
				_, _ = w.Write(hdr[:])
				_, _ = w.Write([]byte(payload))
				if f, ok := w.(http.Flusher); ok {
					f.Flush()
				}
			}
			writeEnv(0, `{"remoteId":"rem-42","prompt":{"message":"Enter passphrase:","isSecret":true}}`)
			select {
			case <-promptAnswered:
			case <-time.After(3 * time.Second):
			}
			writeEnv(0, `{"remoteId":"rem-42","status":"CONNECTED"}`)
			writeEnv(2, `{}`)
		case "/exa.remoting.RemotingService/RespondToPrompt":
			var req struct {
				RemoteID string `json:"remoteId"`
				Response string `json:"response"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			promptAnswered <- req.RemoteID + ":" + req.Response
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{}`))
		default:
			http.NotFound(w, r)
		}
	})
	defer p.cancelAllRemoteJobs()

	// List remotes
	rec := httptest.NewRecorder()
	p.HandleRemotes(rec, httptest.NewRequest(http.MethodGet, "/gateway/remotes", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"dev-linux"`) {
		t.Fatalf("list remotes failed: %d %s", rec.Code, rec.Body.String())
	}

	// Start connect
	rec = httptest.NewRecorder()
	p.HandleRemotes(rec, httptest.NewRequest(http.MethodPost, "/gateway/remotes/connect", strings.NewReader(`{"name":"dev-linux","host":"10.0.0.5"}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("connect failed: %d %s", rec.Code, rec.Body.String())
	}
	var startResp struct {
		Job RemoteConnectJobSnapshot `json:"job"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &startResp)

	// Wait for prompt
	deadline := time.Now().Add(2 * time.Second)
	var snap RemoteConnectJobSnapshot
	for time.Now().Before(deadline) {
		rec = httptest.NewRecorder()
		p.HandleRemotes(rec, httptest.NewRequest(http.MethodGet, "/gateway/remotes/connect/status?jobId="+startResp.Job.JobID, nil))
		var st struct {
			Job RemoteConnectJobSnapshot `json:"job"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &st)
		snap = st.Job
		if snap.Status == "prompt" {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if snap.Status != "prompt" || snap.Prompt == nil || !snap.Prompt.IsSecret || snap.RemoteID != "rem-42" {
		t.Fatalf("expected secret prompt for rem-42, got %+v", snap)
	}

	// Answer prompt
	rec = httptest.NewRecorder()
	p.HandleRemotes(rec, httptest.NewRequest(http.MethodPost, "/gateway/remotes/prompt", strings.NewReader(`{"jobId":"`+startResp.Job.JobID+`","response":"s3cr3t"}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("prompt answer failed: %d %s", rec.Code, rec.Body.String())
	}
	// Wait for connected
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		rec = httptest.NewRecorder()
		p.HandleRemotes(rec, httptest.NewRequest(http.MethodGet, "/gateway/remotes/connect/status?jobId="+startResp.Job.JobID, nil))
		var st struct {
			Job RemoteConnectJobSnapshot `json:"job"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &st)
		if st.Job.Status == "connected" {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("remote connect job did not reach connected state")
}

func TestPhase4LoopbackOAuthCallbackForwardSecurity(t *testing.T) {
	// Spin up a second server that must NEVER be hit via HTTP redirect
	redirectTargetHit := false
	redirectTarget := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		redirectTargetHit = true
		w.WriteHeader(http.StatusOK)
	}))
	defer redirectTarget.Close()

	// Spin up local OAuth callback listeners (normal + redirecting)
	cbHit := false
	cbServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/oauth/cb" && r.URL.Query().Get("code") == "xyz" {
			cbHit = true
		}
		if r.URL.Path == "/oauth/redir" {
			http.Redirect(w, r, redirectTarget.URL+"/leaked", http.StatusFound)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer cbServer.Close()

	// Spin up a mock "gateway" server to ensure own-port rejection works even without port in r.Host
	gwHit := false
	gwServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gwHit = true
		w.WriteHeader(http.StatusOK)
	}))
	defer gwServer.Close()
	gwURL, _ := url.Parse(gwServer.URL)
	gwPort, _ := strconv.Atoi(gwURL.Port())

	p, _ := newPhase4MockProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/exa.language_server_pb.LanguageServerService/StartMcpOAuthSignIn":
			redirectURI := cbServer.URL + "/oauth/cb"
			if strings.Contains(r.Header.Get("X-Test-Target"), "redir") {
				redirectURI = cbServer.URL + "/oauth/redir"
			}
			_ = json.NewEncoder(w).Encode(map[string]string{
				"authUrl": "https://auth.example.com/authorize?redirect_uri=" + url.QueryEscape(redirectURI),
			})
		case "/exa.language_server_pb.LanguageServerService/StartPluginAuthSignIn":
			// Even if upstream returned gateway's own port as redirect_uri, gateway must still block it
			_ = json.NewEncoder(w).Encode(map[string]string{
				"authUrl": "https://auth.example.com/authorize?redirect_uri=" + url.QueryEscape(gwServer.URL+"/api/v1/devices"),
			})
		default:
			w.WriteHeader(http.StatusOK)
		}
	})
	p.SetGatewayListenPort(gwPort)

	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	p.oauthLoopbackNow = func() time.Time { return now }

	// 1. Reject external host
	rec := httptest.NewRecorder()
	p.HandleMcpOAuth(rec, httptest.NewRequest(http.MethodPost, "/gateway/oauth/callback-forward", strings.NewReader(`{"callbackUrl":"http://evil.com:8080/cb"}`)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for external host, got %d", rec.Code)
	}

	// 2. Reject language_server port itself
	lsPort, _ := p.ActiveUpstream()
	rec = httptest.NewRecorder()
	p.HandleMcpOAuth(rec, httptest.NewRequest(http.MethodPost, "/gateway/oauth/callback-forward", strings.NewReader(`{"callbackUrl":"http://127.0.0.1:`+strconv.Itoa(lsPort)+`/cb"}`)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for lsPort, got %d", rec.Code)
	}

	// 3. Reject UNREGISTERED loopback port/path
	rec = httptest.NewRecorder()
	body := `{"callbackUrl":"` + cbServer.URL + `/oauth/cb?code=xyz"}`
	req := httptest.NewRequest(http.MethodPost, "/gateway/oauth/callback-forward", strings.NewReader(body))
	req.Host = "127.0.0.1:58900"
	p.HandleMcpOAuth(rec, req)
	if rec.Code != http.StatusBadRequest || cbHit {
		t.Fatalf("expected 400 for unregistered loopback target, code=%d hit=%v body=%s", rec.Code, cbHit, rec.Body.String())
	}

	// 4. Reject gateway's own listening port EVEN when r.Host has NO explicit port (Relay / CF Tunnel / 443)
	startPluginRec := httptest.NewRecorder()
	p.HandlePluginManageExtra(startPluginRec, httptest.NewRequest(http.MethodPost, "/gateway/plugins/auth/start", strings.NewReader(`{"plugin":"demo","provider":"oauth"}`)))
	if startPluginRec.Code != http.StatusOK {
		t.Fatalf("StartPluginAuthSignIn status = %d body=%s", startPluginRec.Code, startPluginRec.Body.String())
	}
	rec = httptest.NewRecorder()
	selfReq := httptest.NewRequest(http.MethodPost, "/gateway/oauth/callback-forward", strings.NewReader(`{"callbackUrl":"`+gwServer.URL+`/api/v1/devices"}`))
	selfReq.Host = "r-deadbeef.multigravity.app" // no explicit port!
	p.HandleMcpOAuth(rec, selfReq)
	if rec.Code != http.StatusBadRequest || gwHit {
		t.Fatalf("expected 400 rejecting gateway own port without port in Host, code=%d gwHit=%v body=%s", rec.Code, gwHit, rec.Body.String())
	}

	// 5. Start MCP OAuth to register (cbServer port, /oauth/cb)
	startRec := httptest.NewRecorder()
	p.HandleMcpOAuth(startRec, httptest.NewRequest(http.MethodPost, "/gateway/mcp/oauth/start", strings.NewReader(`{"serverName":"linear"}`)))
	if startRec.Code != http.StatusOK {
		t.Fatalf("StartMcpOAuthSignIn status = %d body=%s", startRec.Code, startRec.Body.String())
	}

	// 6. Wrong path on the registered port MUST be rejected
	rec = httptest.NewRecorder()
	wrongPathReq := httptest.NewRequest(http.MethodPost, "/gateway/oauth/callback-forward", strings.NewReader(`{"callbackUrl":"`+cbServer.URL+`/other/path?code=xyz"}`))
	wrongPathReq.Host = "r-deadbeef.multigravity.app"
	p.HandleMcpOAuth(rec, wrongPathReq)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for unregistered path on registered port, got %d body=%s", rec.Code, rec.Body.String())
	}

	// 7. Registered (port, path) MUST succeed
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/gateway/oauth/callback-forward", strings.NewReader(body))
	req.Host = "r-deadbeef.multigravity.app"
	p.HandleMcpOAuth(rec, req)
	if rec.Code != http.StatusOK || !cbHit {
		t.Fatalf("expected valid loopback callback forward, code=%d hit=%v body=%s", rec.Code, cbHit, rec.Body.String())
	}

	// 8. Redirect blocking: register /oauth/redir and ensure 302 is NOT followed
	p.registerLoopbackOAuthTargetsFromAuthURL("https://auth.example.com/authorize?redirect_uri=" + url.QueryEscape(cbServer.URL+"/oauth/redir"))
	rec = httptest.NewRecorder()
	redirReq := httptest.NewRequest(http.MethodPost, "/gateway/oauth/callback-forward", strings.NewReader(`{"callbackUrl":"`+cbServer.URL+`/oauth/redir?code=abc"}`))
	redirReq.Host = "r-deadbeef.multigravity.app"
	p.HandleMcpOAuth(rec, redirReq)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 wrapper for 302 OAuth callback, got %d body=%s", rec.Code, rec.Body.String())
	}
	if redirectTargetHit {
		t.Fatalf("loopback OAuth forwarder followed 302 redirect to external target")
	}

	// 9. Verify shared proxy-less loopback client reuse
	c1 := p.getOAuthLoopbackClient()
	c2 := p.getOAuthLoopbackClient()
	if c1 != c2 {
		t.Fatalf("expected shared loopback http.Client instance")
	}
	if tr, ok := c1.Transport.(*http.Transport); !ok || tr.Proxy != nil {
		t.Fatalf("expected loopback Transport with Proxy == nil")
	}

	// 10. TTL expiry (>15 minutes) must reject previously registered target
	now = now.Add(16 * time.Minute)
	cbHit = false
	rec = httptest.NewRecorder()
	expiredReq := httptest.NewRequest(http.MethodPost, "/gateway/oauth/callback-forward", strings.NewReader(body))
	expiredReq.Host = "r-deadbeef.multigravity.app"
	p.HandleMcpOAuth(rec, expiredReq)
	if rec.Code != http.StatusBadRequest || cbHit {
		t.Fatalf("expected 400 after 15m TTL expiry, code=%d hit=%v body=%s", rec.Code, cbHit, rec.Body.String())
	}
}

func TestPhase4MarketplaceUpdateSearchSnapshotsStar(t *testing.T) {
	tmpHome := testutil.TempHome(t)

	// Prepare a mock workspace and changelog file inside tmpHome
	wsDir := filepath.Join(tmpHome, "demo-ws")
	if err := os.MkdirAll(wsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wsDir, "hello.go"), []byte("package main\nfunc GreetingToken() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	clPath := filepath.Join(tmpHome, "changelog.md")
	if err := os.WriteFile(clPath, []byte("# v2.35.2\n- Switch models while running\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	var starredUpstream bool
	p, _ := newPhase4MockProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/exa.language_server_pb.LanguageServerService/GetAllPlugins":
			_, _ = w.Write([]byte(`{"plugins":[{"id":"p-installed","name":"Installed"}]}`))
		case "/exa.language_server_pb.LanguageServerService/GetMarketplaceFeatured":
			_, _ = w.Write([]byte(`{"featured":[{"id":"featured","memberIds":["antigravity-plugins-partners/plugin/notion","antigravity-plugins-official/plugin/firebase"]}],"customizations":[{"marketplace":"antigravity-plugins-official","id":"antigravity-plugins-official/plugin/firebase","displayName":"Firebase","description":"Build apps with Firebase.","plugin":{},"version":"1.0.3","author":{"name":"Firebase","url":"https://firebase.google.com"}},{"marketplace":"antigravity-plugins-partners","id":"antigravity-plugins-partners/plugin/notion","displayName":"Notion","description":"Connect Notion.","plugin":{},"version":"0.1.0","author":{"name":"Notion Labs","url":"https://www.notion.com"}}]}`))
		case "/exa.language_server_pb.LanguageServerService/SearchMarketplace":
			_, _ = w.Write([]byte(`{"customizations":[{"id":"p-new","displayName":"Linear","description":"Track issues","author":{"name":"Linear","url":"https://linear.app"},"installCount":"42","kind":"CUSTOMIZATION_KIND_PLUGIN"},{"id":"antigravity-plugins-official/skill/docs","displayName":"Docs Skill","description":"Read docs","author":"Google","skill":{}}]}`))
		case "/exa.language_server_pb.LanguageServerService/DeletePlugin":
			_, _ = w.Write([]byte(`{"success":true,"message":"deleted"}`))
		case "/exa.language_server_pb.LanguageServerService/StartPluginAuthSignIn":
			_, _ = w.Write([]byte(`{"authUrl":"https://auth.example.com/o?redirect_uri=http%3A%2F%2F127.0.0.1%3A9123%2Fcb","accountId":"acc-1"}`))
		case "/exa.language_server_pb.LanguageServerService/GetUpdateStatus":
			_, _ = w.Write([]byte(`{"status":{"currentVersion":"2.35.1","latestVersion":"2.35.2","updateAvailable":true}}`))
		case "/exa.language_server_pb.LanguageServerService/GetChangelog":
			raw, _ := json.Marshal(map[string]string{"path": clPath})
			_, _ = w.Write(raw)
		case "/exa.language_server_pb.LanguageServerService/ApplyUpdate":
			_, _ = w.Write([]byte(`{"notifiedHost":true}`))
		case "/exa.language_server_pb.LanguageServerService/SearchCode":
			_, _ = w.Write([]byte(`{"results":[]}`)) // force local fallback verification
		case "/exa.language_server_pb.LanguageServerService/SearchFiles":
			_, _ = w.Write([]byte(`{"results":[]}`)) // force local fallback verification
		case "/exa.language_server_pb.LanguageServerService/GetArtifactSnapshots":
			_, _ = w.Write([]byte(`{"artifactSnapshots":[{"artifactName":"plan.md","artifactAbsoluteUri":"file:///tmp/plan.md","content":"# v1","lastEdited":"2026-11-26T08:00:00Z"},{"artifactName":"plan.md","artifactAbsoluteUri":"file:///tmp/plan.md","content":"# v2","lastEdited":"2026-11-26T08:10:00Z"}]}`))
		case "/exa.language_server_pb.LanguageServerService/UpdateConversationAnnotations":
			starredUpstream = true
			_, _ = w.Write([]byte(`{}`))
		default:
			http.NotFound(w, r)
		}
	})

	// Marketplace featured (real upstream schema: featured shelf + object author)
	rec := httptest.NewRecorder()
	p.HandleMarketplace(rec, httptest.NewRequest(http.MethodGet, "/gateway/marketplace/featured", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("marketplace featured failed: %d %s", rec.Code, rec.Body.String())
	}
	var featResp struct {
		OK    bool              `json:"ok"`
		Items []MarketplaceItem `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &featResp); err != nil {
		t.Fatalf("decode featured response: %v", err)
	}
	if !featResp.OK || len(featResp.Items) != 2 {
		t.Fatalf("expected 2 featured items (without shelf header), got %d: %s", len(featResp.Items), rec.Body.String())
	}
	if featResp.Items[0].Name != "Notion" || featResp.Items[0].Author != "Notion Labs" || featResp.Items[0].Kind != "plugin" {
		t.Fatalf("unexpected first featured item (expected memberIds order): %+v", featResp.Items[0])
	}
	if featResp.Items[1].Name != "Firebase" || featResp.Items[1].Author != "Firebase" {
		t.Fatalf("unexpected second featured item: %+v", featResp.Items[1])
	}

	// Marketplace search (object author + string author + string int64 + skill oneof)
	rec = httptest.NewRecorder()
	p.HandleMarketplace(rec, httptest.NewRequest(http.MethodGet, "/gateway/marketplace/search?q=linear", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("marketplace search failed: %d %s", rec.Code, rec.Body.String())
	}
	var searchResp struct {
		OK    bool              `json:"ok"`
		Items []MarketplaceItem `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &searchResp); err != nil || len(searchResp.Items) != 2 {
		t.Fatalf("unexpected search response: err=%v body=%s", err, rec.Body.String())
	}
	if searchResp.Items[0].Name != "Linear" || searchResp.Items[0].Author != "Linear" || searchResp.Items[0].InstallCount != 42 {
		t.Fatalf("unexpected first search item: %+v", searchResp.Items[0])
	}
	if searchResp.Items[1].Kind != "skill" || searchResp.Items[1].Author != "Google" {
		t.Fatalf("unexpected second search item: %+v", searchResp.Items[1])
	}

	// Plugin auth start detects loopback redirect_uri
	rec = httptest.NewRecorder()
	p.HandlePluginManageExtra(rec, httptest.NewRequest(http.MethodPost, "/gateway/plugins/auth/start", strings.NewReader(`{"plugin":"linear","provider":"oauth"}`)))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"isLoopbackCallback":true`) {
		t.Fatalf("plugin auth start failed: %d %s", rec.Code, rec.Body.String())
	}

	// Desktop update + changelog + apply guard
	rec = httptest.NewRecorder()
	p.HandleDesktopUpdate(rec, httptest.NewRequest(http.MethodGet, "/gateway/desktop/update", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"updateAvailable":true`) {
		t.Fatalf("desktop update failed: %d %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	p.HandleDesktopUpdate(rec, httptest.NewRequest(http.MethodGet, "/gateway/desktop/changelog?version=2.35.2", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Switch models while running") {
		t.Fatalf("changelog failed: %d %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	p.HandleDesktopUpdate(rec, httptest.NewRequest(http.MethodPost, "/gateway/desktop/update/apply", strings.NewReader(`{"confirm":false}`)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 when confirm=false, got %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	p.HandleDesktopUpdate(rec, httptest.NewRequest(http.MethodPost, "/gateway/desktop/update/apply", strings.NewReader(`{"confirm":true}`)))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"notifiedHost":true`) {
		t.Fatalf("apply update failed: %d %s", rec.Code, rec.Body.String())
	}

	// Code & File search with local fallback
	wsURI := filePathToURI(wsDir)
	rec = httptest.NewRecorder()
	bodyBytes, _ := json.Marshal(map[string]interface{}{"workspaceUri": wsURI, "query": "GreetingToken"})
	p.HandleWorkspaceSearch(rec, httptest.NewRequest(http.MethodPost, "/gateway/search/code", bytes.NewReader(bodyBytes)))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "hello.go") {
		t.Fatalf("code search failed: %d %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	bodyBytes, _ = json.Marshal(map[string]interface{}{"workspaceUri": wsURI, "query": "hello"})
	p.HandleWorkspaceSearch(rec, httptest.NewRequest(http.MethodPost, "/gateway/search/files", bytes.NewReader(bodyBytes)))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "hello.go") {
		t.Fatalf("file search failed: %d %s", rec.Code, rec.Body.String())
	}

	// Artifact snapshots
	rec = httptest.NewRecorder()
	p.HandleArtifactSnapshots(rec, httptest.NewRequest(http.MethodGet, "/gateway/artifacts/snapshots?cascadeId=cid-snap&artifactName=plan.md", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "# v2") {
		t.Fatalf("artifact snapshots failed: %d %s", rec.Code, rec.Body.String())
	}

	// Star cascade persists local mirror and forwards upstream
	rec = httptest.NewRecorder()
	p.HandleStarCascade(rec, httptest.NewRequest(http.MethodPost, "/gateway/cascade/star", strings.NewReader(`{"cascadeId":"cid-star-1","starred":true}`)))
	if rec.Code != http.StatusOK || !starredUpstream {
		t.Fatalf("star cascade failed: %d upstream=%v body=%s", rec.Code, starredUpstream, rec.Body.String())
	}
	if starred, found := readAnnotationStarred("cid-star-1"); !found || !starred {
		t.Fatalf("expected starred=true in disk .pbtxt mirror, got found=%v starred=%v", found, starred)
	}

	// Regression: ServeHTTP must route /gateway/worktree/pr to HandleWorktreePR instead of HandleWorktree.
	rec = httptest.NewRecorder()
	p.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/gateway/worktree/pr", strings.NewReader(`{}`)))
	if rec.Code == http.StatusNotFound {
		t.Fatalf("expected /gateway/worktree/pr to reach HandleWorktreePR, got 404: %s", rec.Body.String())
	}
}

func TestPhase4RemotesAntigravity238Protocol(t *testing.T) {
	tmpHome := testutil.TempHome(t)
	sshDir := filepath.Join(tmpHome, ".ssh")
	incDir := filepath.Join(sshDir, "config.d")
	if err := os.MkdirAll(incDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sshDir, "config"), []byte(`
Include config.d/*.conf

Host my-ssh-alias
    HostName 10.0.0.42
    User root
    Port 22

Host nas-box
    HostName 192.168.50.39
    User jiuzai
    Port 2022

Host *
    ServerAliveInterval 60
`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(incDir, "gpu.conf"), []byte(`
Host included-gpu
    HostName gpu.internal
    User ml
    Port 2202
`), 0o600); err != nil {
		t.Fatal(err)
	}

	var mu sync.Mutex
	savedStore := map[string]map[string]interface{}{}
	envCalls := 0
	var connectMultiHops []string
	var connectFailNext bool

	p, _ := newPhase4MockProxy(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/exa.remoting.RemotingService/SaveRemote":
			var req struct {
				Descriptor map[string]interface{} `json:"descriptor"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			mh, ok := req.Descriptor["remoteMultiHop"].(string)
			if !ok {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"code":"invalid_argument","message":"unmarshal message: unmarshal into *remoting_go_proto.SaveRemoteRequest: proto: invalid value for string field remoteMultiHop: {"}`))
				return
			}
			mu.Lock()
			savedStore[hashRemoteMultiHop(mh)] = req.Descriptor
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{}`))

		case "/exa.remoting.RemotingService/ListRemotes":
			var req struct {
				IncludeAutodetected bool `json:"includeAutodetected"`
				IncludeSaved        bool `json:"includeSaved"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			mu.Lock()
			// Mirror Antigravity 2.38 RemoteDescriptorStore.ListRemotes strict type filtering.
			out := make([]map[string]interface{}, 0)
			for _, desc := range savedStore {
				typ, _ := desc["type"].(string)
				if (req.IncludeSaved && typ == "saved") || (req.IncludeAutodetected && typ == "autodetected") {
					out = append(out, desc)
				}
			}
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"remotes": out})

		case "/exa.remoting.RemotingService/ListConnectedRemotes":
			// Mirror Antigravity 2.38 map<string, RemoteDescriptor> response shape.
			rid := hashRemoteMultiHop("sshconfig://my-ssh-alias")
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"remotes": map[string]interface{}{
					rid: map[string]interface{}{
						"remoteMultiHop": "sshconfig://my-ssh-alias",
						"name":           rid,
						"type":           "connected",
					},
				},
			})

		case "/exa.language_server_pb.LanguageServerService/ListEnvironments":
			mu.Lock()
			envCalls++
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"code":"unimplemented","message":"unimplemented: local: ListEnvironments: unimplemented"}`))

		case "/exa.remoting.RemotingService/ConnectRemote":
			flag, body, err := readConnectEnvelope(r.Body)
			if err != nil || flag != 0 {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			var req map[string]interface{}
			_ = json.Unmarshal(body, &req)
			mh, ok := req["remoteMultiHop"].(string)
			if !ok {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"code":"invalid_argument","message":"invalid value for string field remoteMultiHop: {"}`))
				return
			}
			mu.Lock()
			connectMultiHops = append(connectMultiHops, mh)
			shouldFail := connectFailNext
			mu.Unlock()
			rid := hashRemoteMultiHop(mh)
			w.Header().Set("Content-Type", "application/connect+json")
			writeEnv := func(fl byte, payload string) {
				var hdr [5]byte
				hdr[0] = fl
				binary.BigEndian.PutUint32(hdr[1:5], uint32(len(payload)))
				_, _ = w.Write(hdr[:])
				_, _ = w.Write([]byte(payload))
			}
			if shouldFail {
				writeEnv(0, `{"remoteId":"`+rid+`","status":{"code":2,"message":"ssh: could not determine remote LS port"}}`)
			} else {
				writeEnv(0, `{"remoteId":"`+rid+`","status":{}}`)
			}
			writeEnv(2, `{}`)

		case "/exa.remoting.RemotingService/DeleteRemote":
			var req struct {
				RemoteID string `json:"remoteId"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			mu.Lock()
			delete(savedStore, req.RemoteID)
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{}`))

		default:
			http.NotFound(w, r)
		}
	})
	defer p.cancelAllRemoteJobs()

	// 1. Save SSH alias with user+port (exact repro from bug report) -> sends string "sshconfig://my-ssh-alias" + type:"saved"
	rec := httptest.NewRecorder()
	p.HandleRemotes(rec, httptest.NewRequest(http.MethodPost, "/gateway/remotes/save", strings.NewReader(`{"name":"test","host":"my-ssh-alias","user":"root","port":22}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("save alias failed: %d %s", rec.Code, rec.Body.String())
	}
	var saveResp struct {
		OK             bool   `json:"ok"`
		RemoteID       string `json:"remoteId"`
		RemoteMultiHop string `json:"remoteMultiHop"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &saveResp)
	if !saveResp.OK || saveResp.RemoteMultiHop != "sshconfig://my-ssh-alias" || saveResp.RemoteID != hashRemoteMultiHop("sshconfig://my-ssh-alias") {
		t.Fatalf("unexpected saveResp: %+v", saveResp)
	}

	// 2. Save direct IP with custom port -> sends "ssh://ubuntu@10.0.0.99:2222" + type:"saved"
	rec = httptest.NewRecorder()
	p.HandleRemotes(rec, httptest.NewRequest(http.MethodPost, "/gateway/remotes/save", strings.NewReader(`{"name":"custom","host":"10.0.0.99","user":"ubuntu","port":2222}`)))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"ssh://ubuntu@10.0.0.99:2222"`) {
		t.Fatalf("save custom failed: %d %s", rec.Code, rec.Body.String())
	}

	// 3. List remotes -> returns saved + ~/.ssh/config autodetected (including Include) + connected map normalized
	rec = httptest.NewRecorder()
	p.HandleRemotes(rec, httptest.NewRequest(http.MethodGet, "/gateway/remotes", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /gateway/remotes failed: %d %s", rec.Code, rec.Body.String())
	}
	var listResp struct {
		OK           bool                     `json:"ok"`
		Remotes      []map[string]interface{} `json:"remotes"`
		Connected    []map[string]interface{} `json:"connected"`
		Environments []interface{}            `json:"environments"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &listResp); err != nil {
		t.Fatalf("decode listResp: %v body=%s", err, rec.Body.String())
	}
	if !listResp.OK || len(listResp.Environments) != 0 {
		t.Fatalf("unexpected listResp envelope: %+v", listResp)
	}
	names := map[string]map[string]interface{}{}
	for _, rm := range listResp.Remotes {
		if n, _ := rm["name"].(string); n != "" {
			names[n] = rm
		}
	}
	for _, want := range []string{"test", "custom", "nas-box", "included-gpu"} {
		if names[want] == nil {
			t.Fatalf("expected remote %q in list, got keys: %v (body=%s)", want, names, rec.Body.String())
		}
	}
	if names["*"] != nil {
		t.Fatalf("wildcard Host * must not be included")
	}
	// Verify backward-compatible remoteMultiHop object + raw URI
	if raw, _ := names["nas-box"]["remoteMultiHopRaw"].(string); raw != "sshconfig://nas-box" {
		t.Fatalf("expected sshconfig://nas-box, got %q", raw)
	}
	mhObj, _ := names["nas-box"]["remoteMultiHop"].(map[string]interface{})
	hops, _ := mhObj["hops"].([]interface{})
	if len(hops) != 1 {
		t.Fatalf("expected 1 parsed hop for nas-box, got %#v", mhObj)
	}
	// Verify connected map parsed and name enriched from "test"
	if len(listResp.Connected) != 1 || listResp.Connected[0]["remoteId"] != hashRemoteMultiHop("sshconfig://my-ssh-alias") || listResp.Connected[0]["name"] != "test" {
		t.Fatalf("unexpected connected list: %#v", listResp.Connected)
	}
	// Verify environments was marked unavailable so subsequent GET /gateway/remotes skips ListEnvironments
	if !p.isEnvironmentsUnavailable() {
		t.Fatalf("expected environments to be marked unavailable after unimplemented")
	}
	rec2 := httptest.NewRecorder()
	p.HandleRemotes(rec2, httptest.NewRequest(http.MethodGet, "/gateway/remotes", nil))
	mu.Lock()
	gotEnvCalls := envCalls
	mu.Unlock()
	if gotEnvCalls != 1 {
		t.Fatalf("expected ListEnvironments to be skipped after unimplemented, got %d calls", gotEnvCalls)
	}

	// 4. ConnectRemote with google.rpc.Status error (code=2) must NOT be misclassified as connected!
	mu.Lock()
	connectFailNext = true
	mu.Unlock()
	rec = httptest.NewRecorder()
	p.HandleRemotes(rec, httptest.NewRequest(http.MethodPost, "/gateway/remotes/connect", strings.NewReader(`{"name":"test","host":"my-ssh-alias","user":"root","port":22}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("connect start failed: %d %s", rec.Code, rec.Body.String())
	}
	var jobStart struct {
		Job RemoteConnectJobSnapshot `json:"job"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &jobStart)
	deadline := time.Now().Add(2 * time.Second)
	var snap RemoteConnectJobSnapshot
	for time.Now().Before(deadline) {
		r2 := httptest.NewRecorder()
		p.HandleRemotes(r2, httptest.NewRequest(http.MethodGet, "/gateway/remotes/connect/status?jobId="+jobStart.Job.JobID, nil))
		var st struct {
			Job RemoteConnectJobSnapshot `json:"job"`
		}
		_ = json.Unmarshal(r2.Body.Bytes(), &st)
		snap = st.Job
		if snap.Done {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if snap.Status != "error" || !strings.Contains(snap.Error, "could not determine remote LS port") {
		t.Fatalf("expected status=error with google.rpc.Status message, got %+v", snap)
	}

	// 5. ConnectRemote with google.rpc.Status ok ({}) reaches connected
	mu.Lock()
	connectFailNext = false
	mu.Unlock()
	rec = httptest.NewRecorder()
	p.HandleRemotes(rec, httptest.NewRequest(http.MethodPost, "/gateway/remotes/connect", strings.NewReader(`{"name":"test","remoteMultiHop":"sshconfig://my-ssh-alias"}`)))
	_ = json.Unmarshal(rec.Body.Bytes(), &jobStart)
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		r2 := httptest.NewRecorder()
		p.HandleRemotes(r2, httptest.NewRequest(http.MethodGet, "/gateway/remotes/connect/status?jobId="+jobStart.Job.JobID, nil))
		var st struct {
			Job RemoteConnectJobSnapshot `json:"job"`
		}
		_ = json.Unmarshal(r2.Body.Bytes(), &st)
		snap = st.Job
		if snap.Done {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if snap.Status != "connected" {
		t.Fatalf("expected status=connected for empty google.rpc.Status, got %+v", snap)
	}
	mu.Lock()
	if len(connectMultiHops) != 2 || connectMultiHops[0] != "sshconfig://my-ssh-alias" || connectMultiHops[1] != "sshconfig://my-ssh-alias" {
		t.Fatalf("unexpected connectMultiHops: %#v", connectMultiHops)
	}
	mu.Unlock()

	// 6. DeleteRemote can derive remoteId from remoteMultiHop
	rec = httptest.NewRecorder()
	p.HandleRemotes(rec, httptest.NewRequest(http.MethodPost, "/gateway/remotes/delete", strings.NewReader(`{"remoteMultiHop":"ssh://ubuntu@10.0.0.99:2222"}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("delete failed: %d %s", rec.Code, rec.Body.String())
	}
	mu.Lock()
	_, stillThere := savedStore[hashRemoteMultiHop("ssh://ubuntu@10.0.0.99:2222")]
	mu.Unlock()
	if stillThere {
		t.Fatalf("expected custom host to be deleted from upstream store")
	}
}

func TestPhase4RemotesErrorPropagation(t *testing.T) {
	testutil.TempHome(t)

	t.Run("ListRemotes error is propagated instead of empty 200", func(t *testing.T) {
		p, _ := newPhase4MockProxy(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch r.URL.Path {
			case "/exa.remoting.RemotingService/ListRemotes":
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte(`{"code":"internal","message":"remoting store unavailable"}`))
			case "/exa.remoting.RemotingService/ListConnectedRemotes":
				_, _ = w.Write([]byte(`{"remotes":{}}`))
			case "/exa.language_server_pb.LanguageServerService/ListEnvironments":
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write([]byte(`{"code":"unimplemented","message":"local: ListEnvironments: unimplemented"}`))
			default:
				http.NotFound(w, r)
			}
		})
		rec := httptest.NewRecorder()
		p.HandleRemotes(rec, httptest.NewRequest(http.MethodGet, "/gateway/remotes", nil))
		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("expected HTTP 500 when ListRemotes fails, got %d body=%s", rec.Code, rec.Body.String())
		}
		var resp struct {
			OK     bool              `json:"ok"`
			Error  string            `json:"error"`
			Errors map[string]string `json:"errors"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("decode error resp: %v", err)
		}
		if resp.OK || !strings.Contains(resp.Error, "remoting store unavailable") || resp.Errors["remotes"] == "" {
			t.Fatalf("expected propagated ListRemotes error, got %+v", resp)
		}
	})

	t.Run("ListConnectedRemotes error is surfaced without hiding remotes", func(t *testing.T) {
		p, _ := newPhase4MockProxy(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch r.URL.Path {
			case "/exa.remoting.RemotingService/ListRemotes":
				_, _ = w.Write([]byte(`{"remotes":[{"name":"prod","remoteMultiHop":"ssh://prod.internal","type":"saved"}]}`))
			case "/exa.remoting.RemotingService/ListConnectedRemotes":
				w.WriteHeader(http.StatusServiceUnavailable)
				_, _ = w.Write([]byte(`{"code":"unavailable","message":"connected cache offline"}`))
			case "/exa.language_server_pb.LanguageServerService/ListEnvironments":
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write([]byte(`{"code":"unimplemented","message":"local: ListEnvironments: unimplemented"}`))
			default:
				http.NotFound(w, r)
			}
		})
		rec := httptest.NewRecorder()
		p.HandleRemotes(rec, httptest.NewRequest(http.MethodGet, "/gateway/remotes", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("expected HTTP 200 when ListRemotes succeeds, got %d body=%s", rec.Code, rec.Body.String())
		}
		var resp struct {
			OK             bool                     `json:"ok"`
			Remotes        []map[string]interface{} `json:"remotes"`
			ConnectedError string                   `json:"connectedError"`
			Errors         map[string]string        `json:"errors"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		if !resp.OK || len(resp.Remotes) != 1 || !strings.Contains(resp.ConnectedError, "connected cache offline") || resp.Errors["connected"] == "" {
			t.Fatalf("expected remotes preserved + connectedError surfaced, got %+v", resp)
		}
	})
}

func TestPhase4RemotesLegacyObjectFallback(t *testing.T) {
	testutil.TempHome(t)

	var saveAttempts, connectAttempts int
	p, _ := newPhase4MockProxy(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/exa.remoting.RemotingService/SaveRemote":
			saveAttempts++
			var req struct {
				Descriptor map[string]interface{} `json:"descriptor"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			w.Header().Set("Content-Type", "application/json")
			if _, isObj := req.Descriptor["remoteMultiHop"].(map[string]interface{}); !isObj {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"code":"invalid_argument","message":"proto: invalid value for message field remoteMultiHop: \"ssh://legacy\""}`))
				return
			}
			_, _ = w.Write([]byte(`{}`))
		case "/exa.remoting.RemotingService/ConnectRemote":
			connectAttempts++
			_, body, _ := readConnectEnvelope(r.Body)
			var req map[string]interface{}
			_ = json.Unmarshal(body, &req)
			if _, isObj := req["remoteMultiHop"].(map[string]interface{}); !isObj {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"code":"invalid_argument","message":"proto: invalid value for message field remoteMultiHop: \"ssh://legacy\""}`))
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"remoteId":"legacy-1","status":"CONNECTED"}`))
		default:
			http.NotFound(w, r)
		}
	})
	defer p.cancelAllRemoteJobs()

	rec := httptest.NewRecorder()
	p.HandleRemotes(rec, httptest.NewRequest(http.MethodPost, "/gateway/remotes/save", strings.NewReader(`{"name":"legacy","host":"10.0.0.8","user":"dev","port":22}`)))
	if rec.Code != http.StatusOK || saveAttempts != 2 {
		t.Fatalf("expected SaveRemote legacy retry to succeed in 2 attempts, got code=%d attempts=%d body=%s", rec.Code, saveAttempts, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	p.HandleRemotes(rec, httptest.NewRequest(http.MethodPost, "/gateway/remotes/connect", strings.NewReader(`{"name":"legacy","host":"10.0.0.8","user":"dev","port":22}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("connect start failed: %d %s", rec.Code, rec.Body.String())
	}
	var startResp struct {
		Job RemoteConnectJobSnapshot `json:"job"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &startResp)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		r2 := httptest.NewRecorder()
		p.HandleRemotes(r2, httptest.NewRequest(http.MethodGet, "/gateway/remotes/connect/status?jobId="+startResp.Job.JobID, nil))
		var st struct {
			Job RemoteConnectJobSnapshot `json:"job"`
		}
		_ = json.Unmarshal(r2.Body.Bytes(), &st)
		if st.Job.Done {
			if st.Job.Status != "connected" || connectAttempts != 2 {
				t.Fatalf("expected ConnectRemote legacy retry connected in 2 attempts, got snap=%+v attempts=%d", st.Job, connectAttempts)
			}
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatalf("legacy connect job did not complete")
}

func TestPhase4RemotesGracefulFallbackWhenRemotingRemoved(t *testing.T) {
	testutil.TempHome(t)

	var listCalls int
	p, _ := newPhase4MockProxy(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/exa.remoting.RemotingService/ListRemotes":
			listCalls++
			http.NotFound(w, r) // simulates Antigravity 2.43+ ServeMux plain 404
		case "/exa.remoting.RemotingService/ListConnectedRemotes":
			http.NotFound(w, r)
		case "/exa.language_server_pb.LanguageServerService/ListEnvironments":
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"code":"unimplemented","message":"local: ListEnvironments: unimplemented"}`))
		default:
			http.NotFound(w, r)
		}
	})
	defer p.cancelAllRemoteJobs()

	// 1. First GET /gateway/remotes detects 404 and returns 200 with unsupported:true + marks compat unavailable.
	rec := httptest.NewRecorder()
	p.HandleRemotes(rec, httptest.NewRequest(http.MethodGet, "/gateway/remotes", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected HTTP 200 graceful degradation on 404 RemotingService, got %d body=%s", rec.Code, rec.Body.String())
	}
	var resp struct {
		OK          bool                     `json:"ok"`
		Supported   bool                     `json:"supported"`
		Unsupported bool                     `json:"unsupported"`
		Remotes     []map[string]interface{} `json:"remotes"`
		Connected   []map[string]interface{} `json:"connected"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode resp: %v", err)
	}
	if !resp.OK || resp.Supported || !resp.Unsupported || len(resp.Remotes) != 0 || len(resp.Connected) != 0 {
		t.Fatalf("unexpected graceful response: %+v", resp)
	}
	if !p.isRemotesUnavailable() {
		t.Fatalf("expected proxy compat to mark remotes unavailable")
	}
	if listCalls != 1 {
		t.Fatalf("expected 1 upstream ListRemotes call, got %d", listCalls)
	}

	// 2. Subsequent GET /gateway/remotes short-circuits without hitting upstream again.
	rec2 := httptest.NewRecorder()
	p.HandleRemotes(rec2, httptest.NewRequest(http.MethodGet, "/gateway/remotes", nil))
	if rec2.Code != http.StatusOK || listCalls != 1 {
		t.Fatalf("expected cached unsupported short-circuit without upstream call, code=%d listCalls=%d body=%s", rec2.Code, listCalls, rec2.Body.String())
	}

	// 3. Mutation endpoints return localized HTTP 501 instead of raw 404 page not found.
	for _, tc := range []struct {
		path string
		body string
	}{
		{"/gateway/remotes/save", `{"name":"box","host":"10.0.0.5"}`},
		{"/gateway/remotes/connect", `{"name":"box","host":"10.0.0.5"}`},
		{"/gateway/remotes/disconnect", `{"remoteId":"rid-1"}`},
		{"/gateway/remotes/delete", `{"remoteId":"rid-1"}`},
		{"/gateway/remotes/prompt", `{"remoteId":"rid-1","response":"yes"}`},
	} {
		reqEn := httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(tc.body))
		reqEn.Header.Set("Accept-Language", "en-US")
		rEn := httptest.NewRecorder()
		p.HandleRemotes(rEn, reqEn)
		if rEn.Code != http.StatusNotImplemented || !strings.Contains(rEn.Body.String(), "mgy hub") || strings.Contains(rEn.Body.String(), "404 page not found") {
			t.Fatalf("%s (en) expected localized 501, got %d %s", tc.path, rEn.Code, rEn.Body.String())
		}

		reqZh := httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(tc.body))
		reqZh.Header.Set("Accept-Language", "zh-CN")
		rZh := httptest.NewRecorder()
		p.HandleRemotes(rZh, reqZh)
		if rZh.Code != http.StatusNotImplemented || !strings.Contains(rZh.Body.String(), "mgy hub") || !strings.Contains(rZh.Body.String(), "Antigravity") {
			t.Fatalf("%s (zh) expected localized 501, got %d %s", tc.path, rZh.Code, rZh.Body.String())
		}
	}

	// 4. Validation errors (400) still take precedence over 501 when payload is missing required fields.
	recBad := httptest.NewRecorder()
	p.HandleRemotes(recBad, httptest.NewRequest(http.MethodPost, "/gateway/remotes/connect", strings.NewReader(`{}`)))
	if recBad.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for empty connect payload even when remotes unavailable, got %d %s", recBad.Code, recBad.Body.String())
	}

	// 5. Domain ConnectRPC code="not_found" on an older server must NOT be misclassified as service removed.
	pDomain, _ := newPhase4MockProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"code":"not_found","message":"remote rid-missing not found"}`))
	})
	recDom := httptest.NewRecorder()
	pDomain.HandleRemotes(recDom, httptest.NewRequest(http.MethodPost, "/gateway/remotes/disconnect", strings.NewReader(`{"remoteId":"rid-missing"}`)))
	if recDom.Code != http.StatusNotFound || pDomain.isRemotesUnavailable() {
		t.Fatalf("expected domain not_found to stay 404 without marking remotes unavailable, code=%d unavail=%v body=%s", recDom.Code, pDomain.isRemotesUnavailable(), recDom.Body.String())
	}
}

func TestPhase4MarketplaceFeaturedEmptyAndDecodeFallback(t *testing.T) {
	t.Run("featured 200 empty falls back to SearchMarketplace and marks installed", func(t *testing.T) {
		var featuredCalls, searchCalls int
		p, _ := newPhase4MockProxy(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch r.URL.Path {
			case "/exa.language_server_pb.LanguageServerService/GetAllPlugins":
				_, _ = w.Write([]byte(`{"plugins":[{"id":"linear","installedFrom":{"id":"antigravity-plugins-partners/plugin/linear"}}]}`))
			case "/exa.language_server_pb.LanguageServerService/GetMarketplaceFeatured":
				featuredCalls++
				_, _ = w.Write([]byte(`{}`))
			case "/exa.language_server_pb.LanguageServerService/SearchMarketplace":
				searchCalls++
				_, _ = w.Write([]byte(`{"customizations":[{"id":"antigravity-plugins-partners/plugin/linear","displayName":"Linear","description":"Track issues","author":{"name":"Linear"}}],"nextPageToken":"tok-2"}`))
			default:
				http.NotFound(w, r)
			}
		})

		rec := httptest.NewRecorder()
		p.HandleMarketplace(rec, httptest.NewRequest(http.MethodGet, "/gateway/marketplace/featured", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 after fallback, got %d: %s", rec.Code, rec.Body.String())
		}
		if featuredCalls != 1 || searchCalls != 1 {
			t.Fatalf("expected featured=1 and search=1, got featured=%d search=%d", featuredCalls, searchCalls)
		}
		var resp struct {
			OK            bool              `json:"ok"`
			Items         []MarketplaceItem `json:"items"`
			NextPageToken string            `json:"nextPageToken"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("decode resp: %v", err)
		}
		if !resp.OK || len(resp.Items) != 1 || resp.Items[0].Name != "Linear" || !resp.Items[0].Installed || resp.NextPageToken != "tok-2" {
			t.Fatalf("unexpected fallback response: %+v", resp)
		}
	})

	t.Run("featured empty shelf card with eyebrow does not fabricate fake item and falls back", func(t *testing.T) {
		var searchCalls int
		p, _ := newPhase4MockProxy(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch r.URL.Path {
			case "/exa.language_server_pb.LanguageServerService/GetAllPlugins":
				_, _ = w.Write([]byte(`{"plugins":[]}`))
			case "/exa.language_server_pb.LanguageServerService/GetMarketplaceFeatured":
				_, _ = w.Write([]byte(`{"featured":[{"id":"featured","eyebrow":"Featured","displayName":"Staff Picks","description":"Curated plugins","memberIds":[]}],"customizations":[]}`))
			case "/exa.language_server_pb.LanguageServerService/SearchMarketplace":
				searchCalls++
				_, _ = w.Write([]byte(`{"customizations":[{"id":"antigravity-plugins-official/plugin/github","displayName":"GitHub","description":"GitHub integration"}]}`))
			default:
				http.NotFound(w, r)
			}
		})

		rec := httptest.NewRecorder()
		p.HandleMarketplace(rec, httptest.NewRequest(http.MethodGet, "/gateway/marketplace/featured", nil))
		if rec.Code != http.StatusOK || searchCalls != 1 {
			t.Fatalf("expected fallback to SearchMarketplace, code=%d searchCalls=%d body=%s", rec.Code, searchCalls, rec.Body.String())
		}
		var resp struct {
			Items []MarketplaceItem `json:"items"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil || len(resp.Items) != 1 || resp.Items[0].ID != "antigravity-plugins-official/plugin/github" {
			t.Fatalf("unexpected items: err=%v body=%s", err, rec.Body.String())
		}
	})

	t.Run("featured malformed JSON falls back to SearchMarketplace; both malformed returns 502", func(t *testing.T) {
		var searchCalls int
		p, _ := newPhase4MockProxy(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch r.URL.Path {
			case "/exa.language_server_pb.LanguageServerService/GetAllPlugins":
				_, _ = w.Write([]byte(`{"plugins":[]}`))
			case "/exa.language_server_pb.LanguageServerService/GetMarketplaceFeatured":
				_, _ = w.Write([]byte(`<html>upstream error</html>`))
			case "/exa.language_server_pb.LanguageServerService/SearchMarketplace":
				searchCalls++
				_, _ = w.Write([]byte(`not-valid-json`))
			default:
				http.NotFound(w, r)
			}
		})

		rec := httptest.NewRecorder()
		p.HandleMarketplace(rec, httptest.NewRequest(http.MethodGet, "/gateway/marketplace/featured", nil))
		if rec.Code != http.StatusBadGateway || searchCalls != 1 {
			t.Fatalf("expected 502 diagnostic error after both malformed, code=%d searchCalls=%d body=%s", rec.Code, searchCalls, rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), `"ok":false`) {
			t.Fatalf("expected structured error payload, got %s", rec.Body.String())
		}
	})

	t.Run("featured 200 empty and SearchMarketplace 500 surfaces diagnostic error", func(t *testing.T) {
		p, _ := newPhase4MockProxy(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch r.URL.Path {
			case "/exa.language_server_pb.LanguageServerService/GetAllPlugins":
				_, _ = w.Write([]byte(`{"plugins":[]}`))
			case "/exa.language_server_pb.LanguageServerService/GetMarketplaceFeatured":
				_, _ = w.Write([]byte(`{"featured":[],"customizations":[]}`))
			case "/exa.language_server_pb.LanguageServerService/SearchMarketplace":
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte(`{"code":"unavailable","message":"marketplace catalog upstream timeout"}`))
			default:
				http.NotFound(w, r)
			}
		})

		rec := httptest.NewRecorder()
		p.HandleMarketplace(rec, httptest.NewRequest(http.MethodGet, "/gateway/marketplace/featured", nil))
		if rec.Code != http.StatusInternalServerError || !strings.Contains(rec.Body.String(), "marketplace catalog upstream timeout") {
			t.Fatalf("expected 500 diagnostic error from SearchMarketplace fallback, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("featured 403 does not fall back to SearchMarketplace", func(t *testing.T) {
		var searchCalled bool
		p, _ := newPhase4MockProxy(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch r.URL.Path {
			case "/exa.language_server_pb.LanguageServerService/GetAllPlugins":
				_, _ = w.Write([]byte(`{"plugins":[]}`))
			case "/exa.language_server_pb.LanguageServerService/GetMarketplaceFeatured":
				w.WriteHeader(http.StatusForbidden)
				_, _ = w.Write([]byte(`{"code":"permission_denied","message":"marketplace disabled by admin policy"}`))
			case "/exa.language_server_pb.LanguageServerService/SearchMarketplace":
				searchCalled = true
				_, _ = w.Write([]byte(`{"customizations":[{"id":"should-not-leak","displayName":"Leak"}]}`))
			default:
				http.NotFound(w, r)
			}
		})

		rec := httptest.NewRecorder()
		p.HandleMarketplace(rec, httptest.NewRequest(http.MethodGet, "/gateway/marketplace/featured", nil))
		if rec.Code != http.StatusForbidden || searchCalled {
			t.Fatalf("expected 403 without SearchMarketplace fallback, code=%d searchCalled=%v body=%s", rec.Code, searchCalled, rec.Body.String())
		}
	})

	t.Run("direct search malformed JSON returns 502 instead of silent empty array", func(t *testing.T) {
		p, _ := newPhase4MockProxy(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch r.URL.Path {
			case "/exa.language_server_pb.LanguageServerService/GetAllPlugins":
				_, _ = w.Write([]byte(`{"plugins":[]}`))
			case "/exa.language_server_pb.LanguageServerService/SearchMarketplace":
				_, _ = w.Write([]byte(`{invalid`))
			default:
				http.NotFound(w, r)
			}
		})

		rec := httptest.NewRecorder()
		p.HandleMarketplace(rec, httptest.NewRequest(http.MethodGet, "/gateway/marketplace/search?q=notion", nil))
		if rec.Code != http.StatusBadGateway {
			t.Fatalf("expected 502 for malformed search JSON, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("parseMarketplaceCustomizationsDetailed unwraps response and falls back to bundleCustomizations", func(t *testing.T) {
		wrapped := []byte(`{"response":{"featured":[{"id":"featured","customizationIds":["pkg/b","pkg/a"]}],"customizations":[{"id":"pkg/a","displayName":"Alpha"},{"id":"pkg/b","displayName":"Beta"}]}}`)
		items, _, err := parseMarketplaceCustomizationsDetailed(wrapped, nil)
		if err != nil || len(items) != 2 || items[0].ID != "pkg/b" || items[1].ID != "pkg/a" {
			t.Fatalf("unexpected wrapped parse result: err=%v items=%+v", err, items)
		}

		bundlesOnly := []byte(`{"bundleCustomizations":[{"id":"pkg/c","displayName":"Bundle Member","skill":{}}]}`)
		items, _, err = parseMarketplaceCustomizationsDetailed(bundlesOnly, nil)
		if err != nil || len(items) != 1 || items[0].ID != "pkg/c" || items[0].Kind != "skill" {
			t.Fatalf("unexpected bundleCustomizations parse result: err=%v items=%+v", err, items)
		}

		if _, _, err := parseMarketplaceCustomizationsDetailed([]byte(`   `), nil); err == nil {
			t.Fatalf("expected error on empty response body")
		}
		if _, _, err := parseMarketplaceCustomizationsDetailed([]byte(`null`), nil); err == nil {
			t.Fatalf("expected error on null response body")
		}
	})
}
