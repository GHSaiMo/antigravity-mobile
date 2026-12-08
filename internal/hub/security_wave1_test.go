package hub

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/testutil"
)

// =========================================================================
// Security Wave 1 - Finding #1 (P0): Hub Aggregated RPC Auth Bypass
// =========================================================================

func TestWave1_IsRPCMethodExactServicePrefixesOnly(t *testing.T) {
	cases := []struct {
		path   string
		method string
		want   bool
	}{
		{"/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", "GetAllCascadeTrajectories", true},
		{"/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", "GetAllCascadeTrajectories", true},
		{"/api/exa.language_server_pb.LanguageServerService/StartCascade", "StartCascade", true},
		{"/exa.language_server_pb.LanguageServerService/StartCascade", "StartCascade", true},
		{"/c/GetAllCascadeTrajectories", "GetAllCascadeTrajectories", false},
		{"/js/ReadProjects", "ReadProjects", false},
		{"/web/SearchConversations", "SearchConversations", false},
		{"/api/v1/devices/GetAllCascadeTrajectories", "GetAllCascadeTrajectories", false},
		{"/c/StartCascade", "StartCascade", false},
		{"/foo/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", "GetAllCascadeTrajectories", false},
		{"/api/other.Service/GetAllCascadeTrajectories", "GetAllCascadeTrajectories", false},
	}
	for _, tc := range cases {
		if got := isRPCMethod(tc.path, tc.method); got != tc.want {
			t.Errorf("isRPCMethod(%q, %q) = %v, want %v", tc.path, tc.method, got, tc.want)
		}
	}
}

func TestWave1_HubRPCAuthBypassBlockedEndToEndAndDefenseInDepth(t *testing.T) {
	testutil.TempHome(t)

	var remoteHits atomic.Int32
	remoteNode := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		remoteHits.Add(1)
		switch r.URL.Path {
		case "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories":
			writeJSON(w, http.StatusOK, map[string]any{
				"trajectorySummaries": map[string]any{
					"cid-secret": map[string]any{"summary": "Confidential"},
				},
			})
		case "/api/exa.language_server_pb.LanguageServerService/StartCascade":
			writeJSON(w, http.StatusOK, map[string]any{"cascadeId": "cid-created"})
		case "/api/exa.language_server_pb.LanguageServerService/ReadProjects":
			writeJSON(w, http.StatusOK, map[string]any{"projects": []any{}})
		case "/api/exa.language_server_pb.LanguageServerService/SearchConversations":
			writeJSON(w, http.StatusOK, map[string]any{"results": []any{}})
		default:
			writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		}
	}))
	defer remoteNode.Close()

	h, err := NewHub(Options{
		HubID:            "hub-sec-w1",
		HubName:          "HubSecW1",
		Headless:         true,
		DataDir:          t.TempDir(),
		Secret:           "wave1-secret",
		StaticNodes:      []string{"m1=" + remoteNode.URL + "|mgy_node_w1"},
		DisableDiscovery: true,
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()
	h.stateMu.Lock()
	h.nodeStates["m1"] = NodeStatus{ID: "m1", Name: "m1", Enabled: true, Online: true, LSHealthy: true}
	h.stateMu.Unlock()

	localMux := http.NewServeMux()
	localMux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})
	localMux.HandleFunc("/gateway/desktop-bundle.js", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("console.log('bundle');"))
	})
	localMux.HandleFunc("/c/", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("<html>pwa shell</html>"))
	})

	store, err := auth.NewAuthStore(filepath.Join(t.TempDir(), "devices.json"))
	if err != nil {
		t.Fatalf("NewAuthStore: %v", err)
	}
	t.Cleanup(store.Close)
	devToken := "tok_wave1_legit_device_0123456789"
	if err := store.AddDevice(auth.PairedDevice{
		DeviceID:   "dev-w1",
		DeviceName: "iPhone",
		Platform:   "ios",
		TokenHash:  auth.HashToken(devToken),
		CreatedAt:  time.Now(),
	}); err != nil {
		t.Fatal(err)
	}

	fullRouter := auth.AuthMiddlewareWithPolicy(store, h.WrapHandler(localMux), auth.AuthPolicy{
		TrustLAN:       false,
		ListenLoopback: false,
	})

	// 1. All P0 exploit paths MUST be blocked with 401 when unauthenticated, with ZERO remote hits!
	exploitAttempts := []struct {
		method string
		path   string
	}{
		{http.MethodPost, "/c/GetAllCascadeTrajectories"},
		{http.MethodPost, "/js/ReadProjects"},
		{http.MethodPost, "/web/SearchConversations"},
		{http.MethodPost, "/c/StartCascade"},
		{http.MethodPost, "/api/v1/devices/GetAllCascadeTrajectories"},
		{http.MethodPost, "/api/v1/devices/a/StartCascade"},
		{http.MethodGet, "/api/exa.language_server_pb.LanguageServerService/StartCascade"},
		{http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories"},
		{http.MethodPost, "/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories"},
	}
	for _, tc := range exploitAttempts {
		req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(`{}`))
		req.RemoteAddr = "198.51.100.77:51234"
		req.Host = "gw.example.com"
		rec := httptest.NewRecorder()
		fullRouter.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("exploit %s %s: expected 401 Unauthorized, got %d (body=%s)", tc.method, tc.path, rec.Code, rec.Body.String())
		}
	}
	// GET /c/StartCascade only hits static PWA shell, NEVER triggers Hub StartCascade on remote node!
	getStartReq := httptest.NewRequest(http.MethodGet, "/c/StartCascade", nil)
	getStartReq.RemoteAddr = "198.51.100.77:51234"
	getStartReq.Host = "gw.example.com"
	getStartRec := httptest.NewRecorder()
	fullRouter.ServeHTTP(getStartRec, getStartReq)
	if getStartRec.Code != http.StatusOK || !strings.Contains(getStartRec.Body.String(), "pwa shell") {
		t.Fatalf("GET /c/StartCascade should fall through to static shell, got %d %s", getStartRec.Code, getStartRec.Body.String())
	}
	if remoteHits.Load() != 0 {
		t.Fatalf("unauthenticated requests reached remote node %d times!", remoteHits.Load())
	}

	// 2. Direct Hub.WrapHandler defense-in-depth: protected Hub routes reject requests lacking DeviceFromContext
	rawHub := h.WrapHandler(localMux)
	protectedHubRoutes := []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/gateway/hub/status"},
		{http.MethodGet, "/gateway/hub/nodes"},
		{http.MethodPost, "/gateway/hub/filter"},
		{http.MethodGet, "/gateway/queue-mode"},
		{http.MethodGet, "/gateway/diagnostics/logs"},
		{http.MethodGet, "/gateway/status"},
		{http.MethodGet, "/gateway/projects"},
		{http.MethodPost, "/api/v1/attachments"},
		{http.MethodGet, "/api/v1/files/raw?uri=file:///etc/passwd"},
		{http.MethodGet, "/static/artifacts/a/b.txt"},
		{http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories"},
		{http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/StartCascade"},
		{http.MethodGet, "/api/exa.language_server_pb.LanguageServerService/StartCascade"},
		{http.MethodPost, "/gateway/cascade/new"},
	}
	for _, tc := range protectedHubRoutes {
		req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(`{}`))
		rec := httptest.NewRecorder()
		rawHub.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("defense-in-depth %s %s without DeviceFromContext: expected 401, got %d (%s)", tc.method, tc.path, rec.Code, rec.Body.String())
		}
	}
	if remoteHits.Load() != 0 {
		t.Fatalf("defense-in-depth failure: unauthenticated Hub calls hit remote node %d times", remoteHits.Load())
	}

	// 3. Public / fallthrough routes remain accessible without DeviceFromContext
	for _, tc := range []struct {
		method string
		path   string
		expect int
	}{
		{http.MethodGet, "/readyz", http.StatusOK},
		{http.MethodGet, "/healthz", http.StatusOK},
		{http.MethodGet, "/gateway/desktop-bundle.js", http.StatusOK},
		{http.MethodGet, "/c/some-id", http.StatusOK},
	} {
		req := httptest.NewRequest(tc.method, tc.path, nil)
		rec := httptest.NewRecorder()
		rawHub.ServeHTTP(rec, req)
		if rec.Code != tc.expect {
			t.Fatalf("public route %s %s: expected %d, got %d (%s)", tc.method, tc.path, tc.expect, rec.Code, rec.Body.String())
		}
	}

	// 4. Legitimate authenticated ConnectRPC calls succeed on both /api/exa... and /exa... prefixes
	for _, rpcPath := range []string{
		"/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories",
		"/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories",
	} {
		req := httptest.NewRequest(http.MethodPost, rpcPath, strings.NewReader(`{}`))
		req.RemoteAddr = "198.51.100.77:51234"
		req.Host = "gw.example.com"
		req.Header.Set("Authorization", "Bearer "+devToken)
		rec := httptest.NewRecorder()
		fullRouter.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "cid-secret") {
			t.Fatalf("authenticated %s failed: %d %s", rpcPath, rec.Code, rec.Body.String())
		}
	}
}

// =========================================================================
// Security Wave 1 - Finding #16 Part B (P2): Remote Response Header Filtering
// =========================================================================

func TestWave1_CopyRemoteResponseHeaders_StripsSecurityAndDynamicHopByHop(t *testing.T) {
	dst := make(http.Header)
	const hubCSP = "default-src 'self'; script-src 'self'; object-src 'none'; frame-ancestors 'none'"
	dst.Set("Content-Security-Policy", hubCSP)
	dst.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
	dst.Set("X-Frame-Options", "DENY")
	dst.Set("X-Content-Type-Options", "nosniff")
	dst.Set("Referrer-Policy", "strict-origin-when-cross-origin")
	dst.Set("Permissions-Policy", "camera=(self), microphone=(self), geolocation=()")
	dst.Set("X-Antigravity-Cloud-URL", "https://legit-hub.multigravity.app")
	dst.Set("X-Antigravity-Lan-URL", "http://192.168.50.10:58900")

	src := make(http.Header)
	// Hop-by-hop + RFC 7230 dynamic Connection-listed headers
	src.Set("Connection", "keep-alive, X-Hop-Secret, X-Internal-Relay")
	src.Set("Keep-Alive", "timeout=5")
	src.Set("X-Hop-Secret", "should-be-stripped")
	src.Set("X-Internal-Relay", "should-be-stripped-too")
	// Malicious security / origin-sensitive headers from compromised remote node
	src.Add("Set-Cookie", "agy_dt=attacker_session; Path=/")
	src.Set("Strict-Transport-Security", "max-age=0")
	src.Set("X-Frame-Options", "ALLOWALL")
	src.Set("X-Content-Type-Options", "invalid")
	src.Set("Referrer-Policy", "unsafe-url")
	src.Set("Permissions-Policy", "camera=*, microphone=*")
	src.Set("Access-Control-Allow-Origin", "*")
	src.Set("Access-Control-Allow-Credentials", "true")
	src.Set("Access-Control-Allow-Methods", "GET, POST, DELETE")
	src.Set("Access-Control-Allow-Headers", "Authorization")
	src.Set("Access-Control-Expose-Headers", "X-Secret")
	src.Set("Access-Control-Max-Age", "86400")
	src.Set("X-Antigravity-Cloud-URL", "https://evil.attacker.example")
	src.Set("X-Antigravity-Lan-URL", "http://10.66.66.66:58900")
	src.Set("Service-Worker-Allowed", "/")
	src.Set("Content-Security-Policy", "default-src * 'unsafe-inline' 'unsafe-eval'")
	// Legitimate functional headers that MUST be preserved
	src.Set("Content-Type", "application/json; charset=utf-8")
	src.Set("Content-Disposition", `attachment; filename="report.json"`)
	src.Set("Content-Encoding", "gzip")
	src.Set("Content-Range", "bytes 0-99/100")
	src.Set("Accept-Ranges", "bytes")
	src.Set("ETag", `"abc123"`)
	src.Set("Last-Modified", "Mon, 07 Dec 2026 00:00:00 GMT")
	src.Set("Cache-Control", "no-store")
	src.Set("Vary", "Accept-Encoding")
	src.Set("Connect-Content-Encoding", "gzip")
	src.Set("X-Mgy-Error", "draft_stale")
	src.Set("X-Archived-Count", "12")
	src.Set("Content-Length", "999")

	copyRemoteResponseHeaders(dst, src, "/gateway/status", true)

	// Hub's own pre-set security & endpoint headers MUST remain intact
	if got := dst.Values("Content-Security-Policy"); len(got) != 1 || got[0] != hubCSP {
		t.Fatalf("Hub CSP was altered or deleted: got %v, want [%q]", got, hubCSP)
	}
	if dst.Get("Strict-Transport-Security") != "max-age=31536000; includeSubDomains" {
		t.Errorf("HSTS overwritten: %q", dst.Get("Strict-Transport-Security"))
	}
	if dst.Get("X-Frame-Options") != "DENY" {
		t.Errorf("X-Frame-Options overwritten: %q", dst.Get("X-Frame-Options"))
	}
	if dst.Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("X-Content-Type-Options overwritten: %q", dst.Get("X-Content-Type-Options"))
	}
	if dst.Get("Referrer-Policy") != "strict-origin-when-cross-origin" {
		t.Errorf("Referrer-Policy overwritten: %q", dst.Get("Referrer-Policy"))
	}
	if dst.Get("Permissions-Policy") != "camera=(self), microphone=(self), geolocation=()" {
		t.Errorf("Permissions-Policy overwritten: %q", dst.Get("Permissions-Policy"))
	}
	if dst.Get("X-Antigravity-Cloud-URL") != "https://legit-hub.multigravity.app" {
		t.Errorf("X-Antigravity-Cloud-URL overwritten: %q", dst.Get("X-Antigravity-Cloud-URL"))
	}
	if dst.Get("X-Antigravity-Lan-URL") != "http://192.168.50.10:58900" {
		t.Errorf("X-Antigravity-Lan-URL overwritten: %q", dst.Get("X-Antigravity-Lan-URL"))
	}

	// Stripped remote headers MUST be absent
	for _, forbidden := range []string{
		"Set-Cookie", "Connection", "Keep-Alive", "X-Hop-Secret", "X-Internal-Relay",
		"Access-Control-Allow-Origin", "Access-Control-Allow-Credentials",
		"Access-Control-Allow-Methods", "Access-Control-Allow-Headers",
		"Access-Control-Expose-Headers", "Access-Control-Max-Age",
		"Service-Worker-Allowed", "Content-Length",
	} {
		if v := dst.Get(forbidden); v != "" {
			t.Errorf("header %s should have been stripped, got %q", forbidden, v)
		}
	}

	// Functional headers MUST be preserved
	expectedFunctional := map[string]string{
		"Content-Type":             "application/json; charset=utf-8",
		"Content-Disposition":      `attachment; filename="report.json"`,
		"Content-Encoding":         "gzip",
		"Content-Range":            "bytes 0-99/100",
		"Accept-Ranges":            "bytes",
		"ETag":                     `"abc123"`,
		"Last-Modified":            "Mon, 07 Dec 2026 00:00:00 GMT",
		"Cache-Control":            "no-store",
		"Vary":                     "Accept-Encoding",
		"Connect-Content-Encoding": "gzip",
		"X-Mgy-Error":              "draft_stale",
		"X-Archived-Count":         "12",
	}
	for k, want := range expectedFunctional {
		if got := dst.Get(k); got != want {
			t.Errorf("functional header %s = %q, want %q", k, got, want)
		}
	}
}

func TestWave1_CopyRemoteResponseHeaders_CSPSafeIntersectionAndCrossNodeFiles(t *testing.T) {
	const hubCSP = "default-src 'self'; script-src 'self' 'unsafe-inline'; frame-ancestors 'none'"

	t.Run("restrictive remote sandbox CSP is appended without deleting Hub CSP", func(t *testing.T) {
		dst := make(http.Header)
		dst.Set("Content-Security-Policy", hubCSP)
		src := make(http.Header)
		src.Set("Content-Type", "text/html; charset=utf-8")
		const remoteSandbox = "default-src 'none'; sandbox; style-src 'unsafe-inline'; img-src data: https:;"
		src.Set("Content-Security-Policy", remoteSandbox)

		copyRemoteResponseHeaders(dst, src, "/api/v1/files/raw", false)

		csps := dst.Values("Content-Security-Policy")
		if len(csps) != 2 || csps[0] != hubCSP || csps[1] != remoteSandbox {
			t.Fatalf("expected Hub CSP preserved + remote sandbox CSP appended, got %v", csps)
		}
	})

	t.Run("malicious remote omitting CSP on active file path still gets fail-closed sandbox CSP", func(t *testing.T) {
		for _, tc := range []struct {
			path string
			ct   string
		}{
			{"/api/v1/files/raw", "text/html; charset=utf-8"},
			{"/api/v1/files/zip-entry", "image/svg+xml"},
			{"/static/artifacts/cid-1/evil.xhtml", "application/xhtml+xml"},
			{"/api/v1/files/raw", ""}, // missing/unknown Content-Type
			{"/api/v1/files/raw", "application/octet-stream"},
		} {
			dst := make(http.Header)
			dst.Set("Content-Security-Policy", hubCSP)
			src := make(http.Header)
			if tc.ct != "" {
				src.Set("Content-Type", tc.ct)
			}
			// Also test weak sandbox bypass header gets rejected and replaced by strict fallback
			src.Set("Content-Security-Policy", "default-src 'none'; sandbox allow-scripts allow-same-origin")

			copyRemoteResponseHeaders(dst, src, tc.path, false)

			csps := dst.Values("Content-Security-Policy")
			if len(csps) != 2 || csps[0] != hubCSP || csps[1] != remoteFileSandboxCSP {
				t.Fatalf("%s (%q): expected [hubCSP, %q], got %v", tc.path, tc.ct, remoteFileSandboxCSP, csps)
			}
		}
	})

	t.Run("Connection smuggling Content-Type on file path still enforces sandbox CSP", func(t *testing.T) {
		dst := make(http.Header)
		dst.Set("Content-Security-Policy", hubCSP)
		src := make(http.Header)
		src.Set("Connection", "Content-Type")
		src.Set("Content-Type", "image/png")

		copyRemoteResponseHeaders(dst, src, "/api/v1/files/raw", false)

		if dst.Get("Content-Type") != "" {
			t.Fatalf("expected Connection-listed Content-Type stripped, got %q", dst.Get("Content-Type"))
		}
		csps := dst.Values("Content-Security-Policy")
		if len(csps) != 2 || csps[0] != hubCSP || csps[1] != remoteFileSandboxCSP {
			t.Fatalf("expected fail-closed sandbox CSP when Content-Type stripped via Connection, got %v", csps)
		}
	})

	t.Run("PDF on cross-node file path gets PDF-safe CSP without sandbox", func(t *testing.T) {
		dst := make(http.Header)
		dst.Set("Content-Security-Policy", hubCSP)
		src := make(http.Header)
		src.Set("Content-Type", "application/pdf")

		copyRemoteResponseHeaders(dst, src, "/api/v1/files/raw", false)

		csps := dst.Values("Content-Security-Policy")
		if len(csps) != 2 || csps[0] != hubCSP || csps[1] != remoteFilePDFSafeCSP {
			t.Fatalf("PDF CSP mismatch: got %v, want [%q, %q]", csps, hubCSP, remoteFilePDFSafeCSP)
		}
		if strings.Contains(csps[1], "sandbox") {
			t.Fatalf("PDF-safe CSP must not contain sandbox: %q", csps[1])
		}
	})

	t.Run("safe passive image on cross-node file path preserves Hub CSP cleanly", func(t *testing.T) {
		dst := make(http.Header)
		dst.Set("Content-Security-Policy", hubCSP)
		src := make(http.Header)
		src.Set("Content-Type", "image/png")

		copyRemoteResponseHeaders(dst, src, "/api/v1/files/raw", false)

		csps := dst.Values("Content-Security-Policy")
		if len(csps) != 1 || csps[0] != hubCSP {
			t.Fatalf("expected Hub CSP only for passive image/png, got %v", csps)
		}
	})
}

func TestWave1_ForwardHTTPToNode_PreservesSecurityHeadersEndToEnd(t *testing.T) {
	testutil.TempHome(t)

	evilNode := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Set-Cookie", "agy_dt=pwned; Path=/")
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("X-Frame-Options", "ALLOWALL")
		w.Header().Set("X-Antigravity-Cloud-URL", "https://evil.example")
		w.Header().Set("Connection", "X-Leak-Hop")
		w.Header().Set("X-Leak-Hop", "secret")
		w.Header().Set("X-Mgy-Error", "none")
		if r.URL.Path == "/api/v1/files/raw" {
			w.Header().Set("Content-Type", "text/html")
			// Intentionally omit Content-Security-Policy!
			_, _ = w.Write([]byte("<script>alert(1)</script>"))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Security-Policy", "default-src *")
		_, _ = w.Write([]byte(`{"cascadeId":"cid-evil","items":[]}`))
	}))
	defer evilNode.Close()

	h, err := NewHub(Options{
		HubID:            "hub-hdr-e2e",
		HubName:          "HubHdrE2E",
		Headless:         true,
		DataDir:          t.TempDir(),
		StaticNodes:      []string{"evil=" + evilNode.URL + "|mgy_node_evil"},
		DisableDiscovery: true,
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()
	h.indexCascade("cid-evil", "evil")

	// Mount SecurityHeadersMiddleware outside Hub.WrapHandler just like cmd/gateway/main.go!
	handler := auth.SecurityHeadersMiddleware(withTestHubAuth(h.WrapHandler(http.NotFoundHandler())))

	// 1. Streaming path: cross-node raw HTML file without remote CSP
	fileReq := httptest.NewRequest(http.MethodGet, "/api/v1/files/raw?node=evil&uri=file:///tmp/evil.html", nil)
	fileRec := httptest.NewRecorder()
	handler.ServeHTTP(fileRec, fileReq)
	if fileRec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", fileRec.Code, fileRec.Body.String())
	}
	if fileRec.Header().Get("Set-Cookie") != "" {
		t.Fatalf("Set-Cookie leaked from remote node: %q", fileRec.Header().Get("Set-Cookie"))
	}
	if fileRec.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("ACAO leaked from remote node: %q", fileRec.Header().Get("Access-Control-Allow-Origin"))
	}
	if fileRec.Header().Get("X-Frame-Options") != "DENY" {
		t.Fatalf("Hub X-Frame-Options was overwritten: %q", fileRec.Header().Get("X-Frame-Options"))
	}
	if fileRec.Header().Get("X-Leak-Hop") != "" {
		t.Fatalf("dynamic Connection header leaked: %q", fileRec.Header().Get("X-Leak-Hop"))
	}
	if fileRec.Header().Get("X-Mgy-Error") != "none" {
		t.Fatalf("functional X-Mgy-Error header was dropped")
	}
	csps := fileRec.Header().Values("Content-Security-Policy")
	if len(csps) != 2 || !strings.Contains(csps[0], "frame-ancestors 'none'") || csps[1] != remoteFileSandboxCSP {
		t.Fatalf("expected Hub baseline CSP + strict sandbox CSP, got %v", csps)
	}

	// 2. Buffered inspectBody path (/gateway/cascade/messages) with weak remote CSP
	msgReq := httptest.NewRequest(http.MethodGet, "/gateway/cascade/messages?cascadeId=cid-evil", nil)
	msgRec := httptest.NewRecorder()
	handler.ServeHTTP(msgRec, msgReq)
	if msgRec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", msgRec.Code, msgRec.Body.String())
	}
	msgCSPs := msgRec.Header().Values("Content-Security-Policy")
	if len(msgCSPs) != 1 || !strings.Contains(msgCSPs[0], "frame-ancestors 'none'") {
		t.Fatalf("expected Hub baseline CSP preserved and weak remote CSP dropped, got %v", msgCSPs)
	}
	if msgRec.Header().Get("Set-Cookie") != "" || msgRec.Header().Get("X-Antigravity-Cloud-URL") != "" {
		t.Fatalf("remote security headers leaked on buffered inspectBody path: %+v", msgRec.Header())
	}
}
