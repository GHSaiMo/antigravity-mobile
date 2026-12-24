package proxy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestSecSSRF_GitHubActionsClientRedirectsAndIPGuards(t *testing.T) {
	t.Run("CheckRedirect blocks cross-origin, downgrade, metadata, creds, port-hop, and excessive hops", func(t *testing.T) {
		client := newGuardedCIHTTPClient()
		origReq, _ := http.NewRequest(http.MethodGet, "https://api.github.com/repos/org/old/actions/runs/1", nil)
		origReq.Header.Set("Authorization", "Bearer ghp_supersecret_token")

		blockedNext := []string{
			"https://evil.example.com/steal",
			"https://evil.api.github.com/steal",
			"http://api.github.com/repos/org/new/actions/runs/1",
			"https://api.github.com:8443/repos/org/new/actions/runs/1",
			"https://user:pass@api.github.com/repos/org/new/actions/runs/1",
			"http://169.254.169.254/latest/meta-data/",
			"https://169.254.169.254/latest/meta-data/",
			"http://127.0.0.1:8080/internal",
		}
		for _, target := range blockedNext {
			nextReq, _ := http.NewRequest(http.MethodGet, target, nil)
			if err := client.CheckRedirect(nextReq, []*http.Request{origReq}); err == nil {
				t.Errorf("CheckRedirect unexpectedly allowed redirect to %q", target)
			}
		}

		// Same-origin HTTPS redirect within hop limit is allowed (e.g. renamed repository).
		sameOriginReq, _ := http.NewRequest(http.MethodGet, "https://api.github.com/repositories/12345/actions/runs/1", nil)
		if err := client.CheckRedirect(sameOriginReq, []*http.Request{origReq}); err != nil {
			t.Errorf("CheckRedirect rejected valid same-origin HTTPS redirect: %v", err)
		}

		// More than 3 redirects is rejected even on same origin.
		if err := client.CheckRedirect(sameOriginReq, []*http.Request{origReq, origReq, origReq}); err == nil {
			t.Errorf("CheckRedirect unexpectedly allowed >3 hops")
		}
	})

	t.Run("redirect never leaks Authorization header to third-party host", func(t *testing.T) {
		var thirdPartyAuth atomic.Value
		var thirdPartyHits atomic.Int32
		thirdParty := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			thirdPartyHits.Add(1)
			thirdPartyAuth.Store(r.Header.Get("Authorization"))
			w.WriteHeader(http.StatusOK)
		}))
		defer thirdParty.Close()

		redirector := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, thirdParty.URL+"/capture", http.StatusFound)
		}))
		defer redirector.Close()

		// Reuse CheckRedirect from newGuardedCIHTTPClient on a TLS test client pointing at loopback httptest.
		guarded := newGuardedCIHTTPClient()
		testClient := redirector.Client()
		testClient.CheckRedirect = guarded.CheckRedirect

		req, _ := http.NewRequest(http.MethodGet, redirector.URL+"/repos/a/b/actions/runs/1", nil)
		req.Header.Set("Authorization", "Bearer ghp_leaked_token_123456")
		resp, err := testClient.Do(req)
		if err == nil {
			resp.Body.Close()
			t.Fatalf("expected cross-origin redirect to be rejected")
		}
		if thirdPartyHits.Load() != 0 {
			t.Fatalf("third-party redirect target was hit %d times (auth=%v)", thirdPartyHits.Load(), thirdPartyAuth.Load())
		}
	})

	t.Run("guardedCIRoundTripper blocks metadata, loopback, IPv6, non-canonical IPv4, and DNS rebinding", func(t *testing.T) {
		client := newGuardedCIHTTPClient()
		rt := client.Transport.(*guardedCIRoundTripper)
		rt.proxyFunc = func(*http.Request) (*url.URL, error) { return nil, nil }

		blockedURLs := []string{
			"http://api.github.com/repos/a/b",
			"https://user:pass@api.github.com/repos/a/b",
			"https://127.0.0.1/api/v3",
			"https://[::1]/api/v3",
			"https://localhost/api/v3",
			"https://169.254.169.254/latest/meta-data/",
			"https://[fd00:ec2::254]/latest/meta-data/",
			"https://100.100.100.200/latest/meta-data/",
			"https://192.0.0.192/opc/v2/instance/",
			"https://[fe80::1]/api/v3",
			"https://0.0.0.0/api/v3",
			"https://[::]/api/v3",
			"https://metadata.google.internal/computeMetadata/v1/",
			"https://0177.0.0.1/api/v3",
			"https://2852039166/api/v3",
			"https://0x7f000001/api/v3",
			"https://127.1/api/v3",
		}
		for _, raw := range blockedURLs {
			req, _ := http.NewRequest(http.MethodGet, raw, nil)
			if resp, err := client.Do(req); err == nil {
				resp.Body.Close()
				t.Errorf("guarded CI client unexpectedly succeeded for %q", raw)
			}
		}

		// DNS resolving to loopback or metadata must be blocked before dial.
		var dialAttempted atomic.Bool
		rt.dialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
			dialAttempted.Store(true)
			return nil, errors.New("should not dial")
		}
		for _, badIP := range []string{"127.0.0.1", "::1", "169.254.169.254", "100.100.100.200", "fd00:ec2::254", "fe80::1", "0.0.0.0"} {
			ip := net.ParseIP(badIP)
			rt.lookupIP = func(ctx context.Context, host string) ([]net.IPAddr, error) {
				return []net.IPAddr{{IP: ip}}, nil
			}
			dialAttempted.Store(false)
			req, _ := http.NewRequest(http.MethodGet, "https://ghe.example.com/api/v3/repos/o/r", nil)
			if resp, err := client.Do(req); err == nil {
				resp.Body.Close()
				t.Errorf("expected DNS answer %s to be blocked", badIP)
			}
			if dialAttempted.Load() {
				t.Errorf("dial was attempted for blocked DNS answer %s", badIP)
			}
		}

		// DNS rebinding protection: resolve once and pin validated IP literal directly to DialContext.
		var lookups atomic.Int32
		var dialedAddr atomic.Value
		rt.lookupIP = func(ctx context.Context, host string) ([]net.IPAddr, error) {
			if lookups.Add(1) == 1 {
				return []net.IPAddr{{IP: net.ParseIP("93.184.216.34")}}, nil
			}
			// Second lookup simulates TTL=0 rebinding to IMDS — must never be called.
			return []net.IPAddr{{IP: net.ParseIP("169.254.169.254")}}, nil
		}
		rt.dialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
			dialedAddr.Store(addr)
			return nil, errors.New("synthetic dial stop")
		}
		req, _ := http.NewRequest(http.MethodGet, "https://rebind.example.com/api/v3/repos/o/r", nil)
		_, _ = client.Do(req)
		if lookups.Load() != 1 {
			t.Fatalf("expected exactly 1 DNS lookup (pinned dial), got %d", lookups.Load())
		}
		if got, _ := dialedAddr.Load().(string); got != "93.184.216.34:443" {
			t.Fatalf("expected pinned dial to 93.184.216.34:443, got %q", got)
		}

		// Explicit HTTP proxy must NOT bypass local DNS IP guard (blocked before proxy handoff).
		var proxyHits atomic.Int32
		fakeProxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			proxyHits.Add(1)
			w.WriteHeader(http.StatusOK)
		}))
		defer fakeProxy.Close()
		proxyURL, _ := url.Parse(fakeProxy.URL)
		rt.proxyFunc = func(*http.Request) (*url.URL, error) { return proxyURL, nil }
		rt.lookupIP = func(ctx context.Context, host string) ([]net.IPAddr, error) {
			return []net.IPAddr{{IP: net.ParseIP("169.254.169.254")}}, nil
		}
		reqProxy, _ := http.NewRequest(http.MethodGet, "https://imds-via-proxy.example.com/api/v3/repos/o/r", nil)
		if resp, err := client.Do(reqProxy); err == nil {
			resp.Body.Close()
			t.Fatalf("expected proxy handoff to block IMDS DNS resolution")
		}
		if proxyHits.Load() != 0 {
			t.Fatalf("proxy was unexpectedly contacted %d times for blocked IMDS IP", proxyHits.Load())
		}
	})

	t.Run("isSafeCIHost blocks malicious GITHUB_ENTERPRISE_HOST values", func(t *testing.T) {
		for _, badGHE := range []string{
			"169.254.169.254",
			"127.0.0.1",
			"localhost",
			"::1",
			"metadata.google.internal",
			"0177.0.0.1",
			"2852039166",
			"evil.com/path",
			"user@evil.com",
			"evil.com?x=1",
		} {
			t.Setenv("GITHUB_ENTERPRISE_HOST", badGHE)
			if isSafeCIHost(badGHE) {
				t.Errorf("isSafeCIHost unexpectedly allowed %q", badGHE)
			}
		}
		t.Setenv("GITHUB_ENTERPRISE_HOST", "ghe.corp.internal")
		if !isSafeCIHost("ghe.corp.internal") {
			t.Errorf("isSafeCIHost rejected legitimate GHE host")
		}
	})

	t.Run("buildCIRunItem sanitizes non-http(s) html_url", func(t *testing.T) {
		raw := ghWorkflowRunPayload{
			ID:      42,
			Name:    "CI",
			HTMLURL: "javascript:alert(document.cookie)",
			Status:  "completed",
		}
		jobs := &ghWorkflowJobsPayload{}
		jobs.Jobs = append(jobs.Jobs, struct {
			ID          int64  `json:"id"`
			Name        string `json:"name"`
			Status      string `json:"status"`
			Conclusion  string `json:"conclusion"`
			HTMLURL     string `json:"html_url"`
			StartedAt   string `json:"started_at"`
			CompletedAt string `json:"completed_at"`
			Steps       []struct {
				Name        string `json:"name"`
				Status      string `json:"status"`
				Conclusion  string `json:"conclusion"`
				Number      int    `json:"number"`
				StartedAt   string `json:"started_at"`
				CompletedAt string `json:"completed_at"`
			} `json:"steps"`
		}{
			ID:      7,
			Name:    "test",
			Status:  "completed",
			HTMLURL: "data:text/html,<script>alert(1)</script>",
		})
		item := buildCIRunItem("github.com", "org", "repo", raw, jobs)
		if item.URL != "https://github.com/org/repo/actions/runs/42" {
			t.Fatalf("expected fallback canonical run URL, got %q", item.URL)
		}
		if item.Jobs[0].URL != "" {
			t.Fatalf("expected malicious job html_url to be stripped, got %q", item.Jobs[0].URL)
		}
	})

	t.Run("HandleGitHubActionsRuns caps explicit ref fan-out", func(t *testing.T) {
		var runFetches atomic.Int32
		ghSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !strings.HasSuffix(r.URL.Path, "/jobs") {
				runFetches.Add(1)
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"id":100,"name":"CI","status":"completed","conclusion":"success"}`))
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"jobs":[]}`))
		}))
		defer ghSrv.Close()

		p := &Proxy{}
		p.ciActions.apiBaseOverride = ghSrv.URL
		p.ciActions.httpClientOverride = ghSrv.Client()
		p.ciActions.tokenOverride = "tok"

		urls := make([]string, 25)
		for i := range urls {
			urls[i] = fmt.Sprintf("https://github.com/org/repo/actions/runs/%d", 1000+i)
		}
		body, _ := json.Marshal(map[string]interface{}{"urls": urls})
		rec := httptest.NewRecorder()
		p.HandleGitHubActionsRuns(rec, httptest.NewRequest(http.MethodPost, "/gateway/github/actions/runs", strings.NewReader(string(body))))
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d body=%s", rec.Code, rec.Body.String())
		}
		if got := runFetches.Load(); got > ciMaxExplicitRefsPerRequest {
			t.Fatalf("outbound run fetches = %d, exceeded cap %d", got, ciMaxExplicitRefsPerRequest)
		}
	})
}

func TestSecSSRF_BrowserViewerNavigateURLHardening(t *testing.T) {
	var upstreamHits atomic.Int32
	p, _ := newPhase4MockProxy(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/ControlBrowserTab") {
			upstreamHits.Add(1)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"tab":{"tabId":"t1"}}`))
			return
		}
		http.NotFound(w, r)
	})
	gwPort := 58901
	p.SetGatewayListenPort(gwPort)
	lsPort, _ := p.ActiveUpstream()
	sib := &Proxy{}
	sib.SetTestUpstream(59111, "sib-csrf")
	p.AddSiblingProxy(sib)

	blockedURLs := []string{
		"file:///etc/passwd",
		"file:///Users/alice/.ssh/id_rsa",
		"chrome://settings",
		"chrome-extension://abcdef/popup.html",
		"devtools://devtools/bundled/inspector.html",
		"javascript:alert(1)",
		"data:text/html,<script>alert(1)</script>",
		"view-source:file:///etc/passwd",
		"ftp://example.com/file",
		"http://169.254.169.254/latest/meta-data/",
		"http://metadata.google.internal/computeMetadata/v1/",
		"http://[fd00:ec2::254]/latest/meta-data/",
		"http://100.100.100.200/latest/meta-data/",
		"http://192.0.0.192/opc/v2/instance/",
		"http://[fe80::1]/",
		"http://0.0.0.0:3000/",
		"http://[::]:3000/",
		"http://2852039166/",
		"http://0177.0.0.1:3000/",
		"http://0x7f000001:3000/",
		"http://127.1:3000/",
		"https://user:pass@example.com/",
		fmt.Sprintf("http://127.0.0.1:%d/api/v1/devices", gwPort),
		fmt.Sprintf("http://localhost:%d/", gwPort),
		fmt.Sprintf("https://127.0.0.1:%d/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", lsPort),
		"https://127.0.0.1:59111/",
	}
	for _, bad := range blockedURLs {
		payload, _ := json.Marshal(map[string]string{
			"sessionId": "s1",
			"tabId":     "t1",
			"action":    "NAVIGATE",
			"url":       bad,
		})
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/gateway/browser/control", strings.NewReader(string(payload)))
		req.Host = fmt.Sprintf("127.0.0.1:%d", gwPort)
		p.HandleBrowserViewer(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("expected 400 for blocked browser URL %q, got %d body=%s", bad, rec.Code, rec.Body.String())
		}
	}
	if upstreamHits.Load() != 0 {
		t.Fatalf("ControlBrowserTab was unexpectedly invoked %d times for blocked URLs", upstreamHits.Load())
	}

	// Legitimate public & local dev URLs remain allowed.
	for _, good := range []string{
		"https://example.com/docs?q=1#top",
		"http://localhost:3000/dashboard?tab=1",
		"http://127.0.0.1:5173/",
	} {
		payload, _ := json.Marshal(map[string]string{
			"sessionId": "s1",
			"tabId":     "t1",
			"action":    "NAVIGATE",
			"url":       good,
		})
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/gateway/browser/control", strings.NewReader(string(payload)))
		req.Host = fmt.Sprintf("127.0.0.1:%d", gwPort)
		p.HandleBrowserViewer(rec, req)
		if rec.Code != http.StatusOK {
			t.Errorf("expected 200 for allowed browser URL %q, got %d body=%s", good, rec.Code, rec.Body.String())
		}
	}

	// Transport failure in callServiceRPC must not leak internal loopback port/URL.
	closedPort := reserveClosedLoopbackPort(t)
	pClosed := &Proxy{shortClient: &http.Client{Timeout: time.Second}}
	pClosed.SetTestUpstream(closedPort, "csrf")
	rec := httptest.NewRecorder()
	pClosed.HandleBrowserViewer(rec, httptest.NewRequest(http.MethodGet, "/gateway/browser/tabs", nil))
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("expected 502 on closed upstream, got %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), strconv.Itoa(closedPort)) || strings.Contains(rec.Body.String(), "127.0.0.1") {
		t.Fatalf("internal upstream port/host leaked in error response: %s", rec.Body.String())
	}
}

func TestSecSSRF_OAuthAuthURLStateBindingDialGuardAndErrorRedaction(t *testing.T) {
	var cbHits atomic.Int32
	cbSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cbHits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer cbSrv.Close()

	var mu sync.Mutex
	upstreamAuthURL := ""
	p, _ := newPhase4MockProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		mu.Lock()
		u := upstreamAuthURL
		mu.Unlock()
		switch r.URL.Path {
		case "/exa.language_server_pb.LanguageServerService/StartMcpOAuthSignIn",
			"/exa.language_server_pb.LanguageServerService/StartPluginAuthSignIn":
			_ = json.NewEncoder(w).Encode(map[string]string{"authUrl": u})
		default:
			http.NotFound(w, r)
		}
	})
	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	p.oauthLoopbackNow = func() time.Time { return now }

	// 1. Unsafe upstream authUrl schemes/hosts are rejected on both MCP and Plugin OAuth start.
	for _, badAuth := range []string{
		"javascript:alert(1)?redirect_uri=" + url.QueryEscape(cbSrv.URL+"/oauth/cb"),
		"file:///etc/passwd",
		"data:text/html,<script>alert(1)</script>",
		"http://169.254.169.254/authorize?redirect_uri=" + url.QueryEscape(cbSrv.URL+"/oauth/cb"),
		"https://user:pass@auth.example.com/authorize",
	} {
		mu.Lock()
		upstreamAuthURL = badAuth
		mu.Unlock()

		recMCP := httptest.NewRecorder()
		p.HandleMcpOAuth(recMCP, httptest.NewRequest(http.MethodPost, "/gateway/mcp/oauth/start", strings.NewReader(`{"serverName":"srv"}`)))
		if recMCP.Code != http.StatusBadGateway {
			t.Errorf("MCP oauth/start unexpectedly accepted %q: status=%d body=%s", badAuth, recMCP.Code, recMCP.Body.String())
		}

		recPlug := httptest.NewRecorder()
		p.HandlePluginManageExtra(recPlug, httptest.NewRequest(http.MethodPost, "/gateway/plugins/auth/start", strings.NewReader(`{"plugin":"p","provider":"oauth"}`)))
		if recPlug.Code != http.StatusBadGateway {
			t.Errorf("Plugin auth/start unexpectedly accepted %q: status=%d body=%s", badAuth, recPlug.Code, recPlug.Body.String())
		}
	}
	cbURLParsed, _ := url.Parse(cbSrv.URL)
	cbPort, _ := strconv.Atoi(cbURLParsed.Port())
	if p.isRegisteredLoopbackOAuthTarget(cbPort, "/oauth/cb") {
		t.Fatalf("unsafe authUrl must not register loopback OAuth target")
	}

	// 2. OAuth state binding: when authUrl contains state=, callback MUST carry exact matching state.
	mu.Lock()
	upstreamAuthURL = "https://auth.example.com/authorize?redirect_uri=" + url.QueryEscape(cbSrv.URL+"/oauth/cb") + "&state=secret-nonce-42"
	mu.Unlock()
	startRec := httptest.NewRecorder()
	p.HandleMcpOAuth(startRec, httptest.NewRequest(http.MethodPost, "/gateway/mcp/oauth/start", strings.NewReader(`{"serverName":"linear"}`)))
	if startRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on valid OAuth start, got %d body=%s", startRec.Code, startRec.Body.String())
	}

	// Missing state -> 400
	recNoState := httptest.NewRecorder()
	p.HandleMcpOAuth(recNoState, httptest.NewRequest(http.MethodPost, "/gateway/oauth/callback-forward",
		strings.NewReader(`{"callbackUrl":"`+cbSrv.URL+`/oauth/cb?code=abc"}`)))
	if recNoState.Code != http.StatusBadRequest || cbHits.Load() != 0 {
		t.Fatalf("expected 400 when state is missing, got %d hits=%d body=%s", recNoState.Code, cbHits.Load(), recNoState.Body.String())
	}

	// Wrong state -> 400
	recWrongState := httptest.NewRecorder()
	p.HandleMcpOAuth(recWrongState, httptest.NewRequest(http.MethodPost, "/gateway/oauth/callback-forward",
		strings.NewReader(`{"callbackUrl":"`+cbSrv.URL+`/oauth/cb?code=abc&state=wrong-nonce"}`)))
	if recWrongState.Code != http.StatusBadRequest || cbHits.Load() != 0 {
		t.Fatalf("expected 400 when state mismatches, got %d hits=%d body=%s", recWrongState.Code, cbHits.Load(), recWrongState.Body.String())
	}

	// Duplicate state query param (?state=valid&state=forged) -> 400
	recDupState := httptest.NewRecorder()
	p.HandleMcpOAuth(recDupState, httptest.NewRequest(http.MethodPost, "/gateway/oauth/callback-forward",
		strings.NewReader(`{"callbackUrl":"`+cbSrv.URL+`/oauth/cb?code=abc&state=secret-nonce-42&state=forged"}`)))
	if recDupState.Code != http.StatusBadRequest || cbHits.Load() != 0 {
		t.Fatalf("expected 400 when duplicate state params are sent, got %d hits=%d body=%s", recDupState.Code, cbHits.Load(), recDupState.Body.String())
	}

	// Exact matching state -> 200
	recGoodState := httptest.NewRecorder()
	p.HandleMcpOAuth(recGoodState, httptest.NewRequest(http.MethodPost, "/gateway/oauth/callback-forward",
		strings.NewReader(`{"callbackUrl":"`+cbSrv.URL+`/oauth/cb?code=abc&state=secret-nonce-42"}`)))
	if recGoodState.Code != http.StatusOK || cbHits.Load() != 1 {
		t.Fatalf("expected 200 when state matches, got %d hits=%d body=%s", recGoodState.Code, cbHits.Load(), recGoodState.Body.String())
	}

	// Expired bound states must fail closed (never degrade to state-less allow) even if target expiry was refreshed.
	p.oauthLoopbackMu.Lock()
	cbKey := oauthLoopbackKey{port: cbPort, path: "/oauth/cb"}
	p.oauthLoopbackTargets[cbKey] = now.Add(30 * time.Minute)
	if binding := p.oauthLoopbackStates[cbKey]; binding != nil {
		for st := range binding.states {
			binding.states[st] = now.Add(-1 * time.Second)
		}
	}
	p.oauthLoopbackMu.Unlock()
	if p.verifyLoopbackOAuthState(cbPort, "/oauth/cb", "secret-nonce-42") {
		t.Fatalf("expected expired state binding to fail closed, not fall back to state-less")
	}
	if p.isRegisteredLoopbackOAuthTarget(cbPort, "/oauth/cb") {
		t.Fatalf("expected target with all expired bound states to be purged on verification")
	}

	// Evicting oldest target at oauthLoopbackMaxTargets capacity removes target and state together (no state-less leak).
	p.registerLoopbackOAuthTargetsFromAuthURL(
		"https://auth.example.com/authorize?redirect_uri=" + url.QueryEscape(cbSrv.URL+"/oauth/evict") + "&state=evict-state-1",
	)
	for i := 0; i < oauthLoopbackMaxTargets; i++ {
		now = now.Add(time.Second)
		p.registerLoopbackOAuthTargetsFromAuthURL(fmt.Sprintf(
			"https://auth.example.com/authorize?redirect_uri=%s&state=fill-%d",
			url.QueryEscape(fmt.Sprintf("http://127.0.0.1:%d/oauth/fill-%d", 40000+i, i)),
			i,
		))
	}
	if p.isRegisteredLoopbackOAuthTarget(cbPort, "/oauth/evict") || p.verifyLoopbackOAuthState(cbPort, "/oauth/evict", "evict-state-1") {
		t.Fatalf("expected evicted OAuth target and its state binding to be removed together")
	}

	// 3. Forward error MUST NOT leak OAuth code or state from callback URL query.
	closedPort := reserveClosedLoopbackPort(t)
	p.registerLoopbackOAuthTargetsFromAuthURL(fmt.Sprintf(
		"https://auth.example.com/authorize?redirect_uri=%s&state=SECRET_STATE_888",
		url.QueryEscape(fmt.Sprintf("http://127.0.0.1:%d/oauth/cb", closedPort)),
	))
	recFail := httptest.NewRecorder()
	p.HandleMcpOAuth(recFail, httptest.NewRequest(http.MethodPost, "/gateway/oauth/callback-forward",
		strings.NewReader(fmt.Sprintf(`{"callbackUrl":"http://127.0.0.1:%d/oauth/cb?code=SUPER_SECRET_CODE_999&state=SECRET_STATE_888"}`, closedPort))))
	if recFail.Code != http.StatusBadGateway {
		t.Fatalf("expected 502 on closed callback port, got %d body=%s", recFail.Code, recFail.Body.String())
	}
	if strings.Contains(recFail.Body.String(), "SUPER_SECRET_CODE_999") || strings.Contains(recFail.Body.String(), "SECRET_STATE_888") {
		t.Fatalf("OAuth callback code/state leaked in forward error response: %s", recFail.Body.String())
	}

	// 4. getOAuthLoopbackClient() dial-time guard blocks non-loopback, hostnames, low ports, and protected ports.
	gwPort := 58909
	p.SetGatewayListenPort(gwPort)
	oauthClient := p.getOAuthLoopbackClient()
	for _, u := range []string{
		"http://169.254.169.254:8080/cb",
		"http://example.com:8080/cb",
		"http://127.0.0.1:80/cb",
		fmt.Sprintf("http://127.0.0.1:%d/cb", gwPort),
	} {
		req, _ := http.NewRequest(http.MethodGet, u, nil)
		if resp, err := oauthClient.Do(req); err == nil {
			resp.Body.Close()
			t.Errorf("getOAuthLoopbackClient unexpectedly connected to %q", u)
		}
	}

	// 5. Marketplace URL sanitization strips javascript:/file:/data: homepage & repository fields.
	items, _ := parseMarketplaceCustomizations([]byte(`{
		"customizations": [{
			"id": "demo",
			"name": "Demo",
			"homepage": "javascript:alert(1)",
			"repository": "file:///etc/passwd"
		},{
			"id": "good",
			"name": "Good",
			"homepage": "https://example.com/plugin",
			"repository": "https://github.com/org/repo"
		}]
	}`), map[string]bool{})
	if len(items) != 2 {
		t.Fatalf("expected 2 marketplace items, got %d", len(items))
	}
	if items[0].Homepage != "" || items[0].Repository != "" {
		t.Fatalf("expected unsafe marketplace URLs stripped, got homepage=%q repo=%q", items[0].Homepage, items[0].Repository)
	}
	if items[1].Homepage != "https://example.com/plugin" || items[1].Repository != "https://github.com/org/repo" {
		t.Fatalf("expected valid marketplace URLs preserved, got %+v", items[1])
	}
}

func TestSecSSRF_CustomSTTKeyOptionalAndSecretRedaction(t *testing.T) {
	// 1. isKeyOptionalSTTEndpoint must reject cloud IMDS (including Alibaba 100.100.100.200 inside CGNAT),
	// non-http(s) schemes, non-canonical numeric IPv4, and embedded credentials.
	for _, bad := range []string{
		"http://100.100.100.200/v1",
		"http://[::ffff:100.100.100.200]/v1",
		"http://169.254.169.254/v1",
		"http://metadata.google.internal/v1",
		"http://[fd00:ec2::254]/v1",
		"file://127.0.0.1/v1",
		"ftp://127.0.0.1/v1",
		"gopher://127.0.0.1:8000/v1",
		"http://0177.0.0.1:8000/v1",
		"http://2130706433:8000/v1",
		"http://user:pass@127.0.0.1:8000/v1",
	} {
		if isKeyOptionalSTTEndpoint(bad) {
			t.Errorf("isKeyOptionalSTTEndpoint unexpectedly returned true for %q", bad)
		}
	}
	for _, good := range []string{
		"http://127.0.0.1:8000/v1",
		"http://localhost:8080/v1",
		"http://192.168.1.50:8000/v1",
		"http://100.64.0.10:8000/v1",
	} {
		if !isKeyOptionalSTTEndpoint(good) {
			t.Errorf("isKeyOptionalSTTEndpoint unexpectedly returned false for %q", good)
		}
	}

	// 2. callCustomSTTTranscription & callDictationRefineLLM must redact echoed API keys even on direct calls.
	const secretKey = "sk-stt-supersecret-987654321"
	echoErrSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = fmt.Fprintf(w, `{"error":{"message":"upstream rejected Authorization: Bearer %s"}}`, secretKey)
	}))
	defer echoErrSrv.Close()

	p := &Proxy{}
	_, sttErr := p.callCustomSTTTranscription(context.Background(), customDictationConfig{
		BaseURL: echoErrSrv.URL + "/v1",
		Model:   "whisper-1",
		APIKey:  secretKey,
	}, make([]byte, 3200), 16000, "127.0.0.1:58900", "en")
	if sttErr == nil {
		t.Fatalf("expected STT error on HTTP 500")
	}
	if strings.Contains(sttErr.Error(), secretKey) {
		t.Fatalf("STT API key leaked in returned error: %s", sttErr.Error())
	}
	if !strings.Contains(sttErr.Error(), "HTTP 500") {
		t.Fatalf("expected HTTP 500 preserved in STT error, got: %s", sttErr.Error())
	}

	_, refErr := p.callDictationRefineLLM(context.Background(), customDictationRefineConfig{
		Mode:    DictationRefineModeCustom,
		BaseURL: echoErrSrv.URL + "/v1",
		Model:   "gpt-4o-mini",
		APIKey:  secretKey,
	}, "", "hello world", "127.0.0.1:58900", "en")
	if refErr == nil {
		t.Fatalf("expected refine error on HTTP 500")
	}
	if strings.Contains(refErr.Error(), secretKey) {
		t.Fatalf("Refine API key leaked in returned error: %s", refErr.Error())
	}
	if !strings.Contains(refErr.Error(), "HTTP 500") {
		t.Fatalf("expected HTTP 500 preserved in Refine error, got: %s", refErr.Error())
	}
}

func TestSecSSRF_AutomationsPluginsAndCloudFilesErrorSanitizationAndRemoteURI(t *testing.T) {
	closedPort := reserveClosedLoopbackPort(t)
	closedPortStr := strconv.Itoa(closedPort)
	pClosed := &Proxy{
		shortClient:  &http.Client{Timeout: time.Second},
		mediumClient: &http.Client{Timeout: time.Second},
		longClient:   &http.Client{Timeout: time.Second},
	}
	pClosed.SetTestUpstream(closedPort, "csrf-tok")

	// 1. Automations: upstream transport errors do not leak loopback LS port.
	recManage := httptest.NewRecorder()
	pClosed.HandleManageAutomation(recManage, httptest.NewRequest(http.MethodPost, "/gateway/automations/manage",
		strings.NewReader(`{"sidecarId":"daily-job","action":"run_now"}`)))
	if recManage.Code != http.StatusBadGateway {
		t.Fatalf("expected 502 from HandleManageAutomation on closed upstream, got %d body=%s", recManage.Code, recManage.Body.String())
	}
	if strings.Contains(recManage.Body.String(), closedPortStr) || strings.Contains(recManage.Body.String(), "127.0.0.1") {
		t.Fatalf("HandleManageAutomation leaked internal upstream URL/port: %s", recManage.Body.String())
	}

	// Automations offline: symlink/write error must not leak absolute HOME directory path.
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("USERPROFILE", tmpHome)
	scDir := filepath.Join(tmpHome, ".gemini", "config", "sidecars", "ro-job")
	if err := os.MkdirAll(scDir, 0o700); err != nil {
		t.Fatal(err)
	}
	scFile := filepath.Join(scDir, "sidecar.json")
	if err := os.WriteFile(scFile, []byte(`{"builtin":"schedule","args":["0 * * * *","agentapi","new-conversation","--","hi"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	// Force writeFileAtomicSync to fail with an OS path error containing tmpHome
	// while keeping sidecar.json readable by readLocalSidecarJSON.
	if runtime.GOOS == "windows" {
		// On Windows, os.Chmod on a directory does not block file creation, whereas
		// keeping an os.Open handle (no FILE_SHARE_DELETE) and setting read-only on
		// sidecar.json allows shared reads while causing os.Rename replacement to fail.
		lockF, err := os.Open(scFile)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(scFile, 0o400); err != nil {
			_ = lockF.Close()
			t.Fatal(err)
		}
		t.Cleanup(func() {
			_ = lockF.Close()
			_ = os.Chmod(scFile, 0o600)
		})
	} else {
		if err := os.Chmod(scDir, 0o500); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(scDir, 0o700) })
	}

	pOffline := &Proxy{}
	recUpd := httptest.NewRecorder()
	pOffline.HandleUpdateAutomation(recUpd, httptest.NewRequest(http.MethodPost, "/gateway/automations/update",
		strings.NewReader(`{"sidecarId":"ro-job","cron":"15 * * * *","prompt":"updated"}`)))
	if recUpd.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500 on unwritable sidecar dir, got %d body=%s", recUpd.Code, recUpd.Body.String())
	}
	if strings.Contains(recUpd.Body.String(), tmpHome) {
		t.Fatalf("HandleUpdateAutomation leaked host filesystem path %q in response: %s", tmpHome, recUpd.Body.String())
	}

	// 2. Plugins: SetupURL strips javascript:/file: and transport failures do not leak internal port.
	giantErrPayload := strings.Repeat("A", 4096)
	pPlug, _ := newPhase4MockProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/ListPluginAuthProviders"):
			_, _ = w.Write([]byte(`{"providers":[{"id":"p1","name":"Bad","setupUrl":"javascript:alert(1)"},{"id":"p2","name":"Good","setupUrl":"https://docs.example.com/setup"}]}`))
		case strings.HasSuffix(r.URL.Path, "/RevokePluginPermissionGrant"):
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"code":"internal","message":"grant revoke denied"}`))
		case strings.HasSuffix(r.URL.Path, "/ManageSidecar"):
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(giantErrPayload))
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	})
	recGiant := httptest.NewRecorder()
	pPlug.HandleManageAutomation(recGiant, httptest.NewRequest(http.MethodPost, "/gateway/automations/manage",
		strings.NewReader(`{"sidecarId":"daily-job","action":"run_now"}`)))
	if recGiant.Code != http.StatusInternalServerError || len(recGiant.Body.Bytes()) > 1024 {
		t.Fatalf("expected truncated upstream error from HandleManageAutomation, status=%d len=%d", recGiant.Code, len(recGiant.Body.Bytes()))
	}
	recRevokeErr := httptest.NewRecorder()
	pPlug.HandleRevokePluginPermissionGrant(recRevokeErr, httptest.NewRequest(http.MethodPost, "/gateway/plugins/grants/revoke",
		strings.NewReader(`{"grant":"g1"}`)))
	if recRevokeErr.Code != http.StatusInternalServerError || !strings.Contains(recRevokeErr.Body.String(), "grant revoke denied") || strings.Contains(recRevokeErr.Body.String(), `"code":"internal"`) {
		t.Fatalf("expected clean Connect error message from revoke, got status=%d body=%s", recRevokeErr.Code, recRevokeErr.Body.String())
	}
	recList := httptest.NewRecorder()
	pPlug.HandleGetPlugins(recList, httptest.NewRequest(http.MethodGet, "/gateway/plugins", nil))
	if recList.Code != http.StatusOK {
		t.Fatalf("HandleGetPlugins status=%d body=%s", recList.Code, recList.Body.String())
	}
	var plugResp PluginListResponse
	if err := json.Unmarshal(recList.Body.Bytes(), &plugResp); err != nil {
		t.Fatalf("decode plugins: %v", err)
	}
	if len(plugResp.Providers) != 2 || plugResp.Providers[0].SetupURL != "" || plugResp.Providers[1].SetupURL != "https://docs.example.com/setup" {
		t.Fatalf("unexpected sanitized plugin provider SetupURLs: %+v", plugResp.Providers)
	}

	for _, tc := range []struct {
		fn   http.HandlerFunc
		path string
		body string
	}{
		{pClosed.HandleInstallPlugin, "/gateway/plugins/install", `{"pluginId":"demo"}`},
		{pClosed.HandleRevokePluginPermissionGrant, "/gateway/plugins/grants/revoke", `{"grant":"g1"}`},
		{pClosed.HandleDismissPluginUpdates, "/gateway/plugins/updates/dismiss", `{"ids":["u1"]}`},
	} {
		rec := httptest.NewRecorder()
		tc.fn(rec, httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(tc.body)))
		if rec.Code != http.StatusBadGateway {
			t.Fatalf("%s expected 502 on closed upstream, got %d body=%s", tc.path, rec.Code, rec.Body.String())
		}
		if strings.Contains(rec.Body.String(), closedPortStr) || strings.Contains(rec.Body.String(), "127.0.0.1") {
			t.Fatalf("%s leaked internal upstream port/host: %s", tc.path, rec.Body.String())
		}
	}

	// 3. Cloud files: validateCloudReadPath blocks metadata/non-canonical/embedded-password remote URIs,
	// while allowing normal ssh://user@host and vscode-remote:// URIs; transport error hides internal port.
	for _, badURI := range []string{
		"ssh://169.254.169.254/home/u/a.txt",
		"ssh://metadata.google.internal/home/u/a.txt",
		"ssh://100.100.100.200/home/u/a.txt",
		"ssh://[fd00:ec2::254]/home/u/a.txt",
		"ssh://0177.0.0.1/home/u/a.txt",
		"ssh://user:secretpass@10.0.0.5/home/u/a.txt",
	} {
		if _, err := validateCloudReadPath(badURI); err == nil {
			t.Errorf("validateCloudReadPath unexpectedly allowed %q", badURI)
		}
	}
	for _, goodURI := range []string{
		"ssh://ubuntu@10.0.0.5/home/ubuntu/app.go",
		"vscode-remote://ssh-remote+devbox/home/u/app.go",
	} {
		if _, err := validateCloudReadPath(goodURI); err != nil {
			t.Errorf("validateCloudReadPath rejected valid remote URI %q: %v", goodURI, err)
		}
	}

	_, cfErr := pClosed.readSingleCloudURI(context.Background(), "c1a2b3c4-1111-4222-8333-444455556666", "file:///home/antigravity/a.md", 1024)
	if cfErr == nil {
		t.Fatalf("expected error reading cloud URI from closed upstream")
	}
	if strings.Contains(cfErr.Error(), closedPortStr) || strings.Contains(cfErr.Error(), "127.0.0.1") {
		t.Fatalf("readSingleCloudURI leaked internal upstream port/host: %s", cfErr.Error())
	}
}

func reserveClosedLoopbackPort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen ephemeral port: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	return port
}
