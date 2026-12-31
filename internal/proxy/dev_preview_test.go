package proxy

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

func TestDevPreviewPortPolicy(t *testing.T) {
	p := &Proxy{}
	p.activePort = 5179
	p.activeToken = "csrf-test"

	allowed := []int{3000, 3010, 4173, 4200, 4321, 5173, 6006, 8080, 8888, 9000}
	for _, port := range allowed {
		if !p.isDevPreviewPortAllowed(port, nil) {
			t.Errorf("expected port %d to be allowed", port)
		}
	}

	blocked := []int{
		0, 22, 80, 443, 1023,
		1080, 2375, 2376, 3306, 5432, 6379, 7890, 7891,
		9222, 9229, 10808, 10809, 11211, 11434, 27017, 50051,
		5179, // active upstream language_server port must always be blocked
	}
	for _, port := range blocked {
		if p.isDevPreviewPortAllowed(port, nil) {
			t.Errorf("expected port %d to be blocked", port)
		}
	}

	// Self-gateway loopback port must be blocked.
	selfReq := httptest.NewRequest(http.MethodGet, "/gateway/dev-preview/8080/", nil)
	selfReq.Host = "127.0.0.1:8080"
	if p.isDevPreviewPortAllowed(8080, selfReq) {
		t.Errorf("expected gateway's own loopback port 8080 to be blocked")
	}

	// Env override extends allowed ports, but NEVER overrides hard-blocked infra/debugger ports.
	t.Setenv("MULTIGRAVITY_DEV_PREVIEW_PORTS", "1420,9222,2375,18000-18005")
	if !p.isDevPreviewPortAllowed(1420, nil) {
		t.Errorf("expected env-extended port 1420 to be allowed")
	}
	if !p.isDevPreviewPortAllowed(18003, nil) {
		t.Errorf("expected env-extended range port 18003 to be allowed")
	}
	if p.isDevPreviewPortAllowed(9222, nil) || p.isDevPreviewPortAllowed(2375, nil) {
		t.Errorf("hard-blocked infra/debug ports must remain blocked even when set in env")
	}
}

func TestHandleDevPreviewProxy_HTMLJSCSSAndSecurityHeaders(t *testing.T) {
	t.Setenv("MULTIGRAVITY_DATA_DIR", t.TempDir())
	ResetDevPreviewRememberedPortsCache()
	t.Cleanup(ResetDevPreviewRememberedPortsCache)

	// Start a real local mock Vite dev server on an ephemeral loopback port and allow it via env.
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	t.Setenv("MULTIGRAVITY_DEV_PREVIEW_PORTS", strconv.Itoa(port))

	var gotHost, gotOrigin, gotAuth, gotCookie string
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		gotHost = r.Host
		gotOrigin = r.Header.Get("Origin")
		gotAuth = r.Header.Get("Authorization")
		gotCookie = r.Header.Get("Cookie")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Set-Cookie", "evil=1; Path=/")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'")
		_, _ = w.Write([]byte(`<!doctype html><html><head><title>Vite Demo App</title><script type="module" src="/@vite/client"></script><link rel="stylesheet" href="/src/app.css"></head><body><script type="module">import "/src/main.tsx";</script></body></html>`))
	})
	mux.HandleFunc("/src/main.tsx", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/javascript")
		_, _ = w.Write([]byte(`import React from "/node_modules/.vite/deps/react.js"; import("/src/lazy.tsx");`))
	})
	mux.HandleFunc("/src/app.css", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/css")
		_, _ = w.Write([]byte(`@import "/src/tokens.css"; body { background: url("/assets/bg.png"); }`))
	})
	mux.HandleFunc("/redir", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, fmt.Sprintf("http://localhost:%d/login?next=1", port), http.StatusFound)
	})
	srv := &httptest.Server{Listener: ln, Config: &http.Server{Handler: mux}}
	srv.Start()
	defer srv.Close()

	p := &Proxy{}
	prefix := fmt.Sprintf("/gateway/dev-preview/%d", port)

	// 1. Bare /gateway/dev-preview/<port> redirects to trailing slash and strips ?ticket=
	bareRec := httptest.NewRecorder()
	bareReq := httptest.NewRequest(http.MethodGet, prefix+"?ticket=secret123&tab=1", nil)
	p.HandleDevPreviewProxy(bareRec, bareReq)
	if bareRec.Code != http.StatusTemporaryRedirect {
		t.Fatalf("bare status=%d, want 307", bareRec.Code)
	}
	if loc := bareRec.Header().Get("Location"); loc != prefix+"/?tab=1" {
		t.Fatalf("bare Location=%q, want %q", loc, prefix+"/?tab=1")
	}

	// 2. HTML proxy strips auth headers/cookies, sets localhost Host/Origin, rewrites attrs & inline imports, adapts CSP.
	htmlRec := httptest.NewRecorder()
	htmlReq := httptest.NewRequest(http.MethodGet, prefix+"/?ticket=t1", nil)
	htmlReq.Header.Set("Authorization", "Bearer gw-secret")
	htmlReq.Header.Set("Origin", "https://r-demo.multigravity.app")
	htmlReq.Header.Set("Cookie", "agy_dt=secret; agy_devpreview_st=sess; app_pref=dark")
	p.HandleDevPreviewProxy(htmlRec, htmlReq)
	if htmlRec.Code != http.StatusOK {
		t.Fatalf("html status=%d body=%s", htmlRec.Code, htmlRec.Body.String())
	}
	if gotHost != fmt.Sprintf("localhost:%d", port) {
		t.Errorf("upstream Host=%q, want localhost:%d", gotHost, port)
	}
	if gotOrigin != fmt.Sprintf("http://localhost:%d", port) {
		t.Errorf("upstream Origin=%q", gotOrigin)
	}
	if gotAuth != "" {
		t.Errorf("expected Authorization header stripped, got %q", gotAuth)
	}
	if strings.Contains(gotCookie, "agy_dt") || strings.Contains(gotCookie, "agy_devpreview_st") || !strings.Contains(gotCookie, "app_pref=dark") {
		t.Errorf("unexpected upstream Cookie=%q", gotCookie)
	}
	if htmlRec.Header().Get("Set-Cookie") != "" || htmlRec.Header().Get("X-Frame-Options") != "" {
		t.Errorf("Set-Cookie and X-Frame-Options must be stripped")
	}
	csp := htmlRec.Header().Get("Content-Security-Policy")
	if !strings.Contains(csp, "frame-ancestors 'self'") || !strings.Contains(csp, "'sha256-") {
		t.Errorf("unexpected adapted CSP: %q", csp)
	}
	body := htmlRec.Body.String()
	if !strings.Contains(body, `src="`+prefix+`/@vite/client"`) ||
		!strings.Contains(body, `href="`+prefix+`/src/app.css"`) ||
		!strings.Contains(body, `import "`+prefix+`/src/main.tsx"`) ||
		!strings.Contains(body, `data-mgy-dev-preview-base`) {
		t.Errorf("HTML rewrite missing expected prefixes/shim:\n%s", body)
	}

	// 3. JS module specifier rewrite
	jsRec := httptest.NewRecorder()
	p.HandleDevPreviewProxy(jsRec, httptest.NewRequest(http.MethodGet, prefix+"/src/main.tsx", nil))
	jsBody := jsRec.Body.String()
	if !strings.Contains(jsBody, `from "`+prefix+`/node_modules/.vite/deps/react.js"`) ||
		!strings.Contains(jsBody, `import("`+prefix+`/src/lazy.tsx")`) {
		t.Errorf("JS module rewrite failed: %s", jsBody)
	}

	// 4. CSS url/@import rewrite
	cssRec := httptest.NewRecorder()
	p.HandleDevPreviewProxy(cssRec, httptest.NewRequest(http.MethodGet, prefix+"/src/app.css", nil))
	cssBody := cssRec.Body.String()
	if !strings.Contains(cssBody, `@import "`+prefix+`/src/tokens.css"`) ||
		!strings.Contains(cssBody, `url("`+prefix+`/assets/bg.png")`) {
		t.Errorf("CSS rewrite failed: %s", cssBody)
	}

	// 5. Same-port redirect rewrite
	redirRec := httptest.NewRecorder()
	p.HandleDevPreviewProxy(redirRec, httptest.NewRequest(http.MethodGet, prefix+"/redir", nil))
	if loc := redirRec.Header().Get("Location"); loc != prefix+"/login?next=1" {
		t.Errorf("redirect Location=%q, want %q", loc, prefix+"/login?next=1")
	}

	// 6. Discovery endpoint detects our running mock Vite server
	portsRec := httptest.NewRecorder()
	p.HandleDevPreviewPorts(portsRec, httptest.NewRequest(http.MethodGet, fmt.Sprintf("/gateway/dev-preview/ports?extraPorts=%d&refresh=1", port), nil))
	if portsRec.Code != http.StatusOK {
		t.Fatalf("ports status=%d body=%s", portsRec.Code, portsRec.Body.String())
	}
	var payload struct {
		OK    bool                 `json:"ok"`
		Ports []DevPreviewPortItem `json:"ports"`
	}
	if err := json.Unmarshal(portsRec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode ports json: %v", err)
	}
	found := false
	for _, it := range payload.Ports {
		if it.Port == port {
			found = true
			if it.Framework != "Vite" || !it.HmrLikely || it.Title != "Vite Demo App" {
				t.Errorf("unexpected discovered item: %+v", it)
			}
		}
	}
	if !found {
		t.Fatalf("expected mock dev server port %d in discovery output: %+v", port, payload.Ports)
	}

	// 7. Blocked port returns 403
	forbidRec := httptest.NewRecorder()
	p.HandleDevPreviewProxy(forbidRec, httptest.NewRequest(http.MethodGet, "/gateway/dev-preview/9222/", nil))
	if forbidRec.Code != http.StatusForbidden {
		t.Errorf("blocked port status=%d, want 403", forbidRec.Code)
	}
}

func TestHandleDevPreviewProxy_RootMountAndLargeSubpathJS(t *testing.T) {
	t.Setenv("MULTIGRAVITY_DATA_DIR", t.TempDir())
	ResetDevPreviewRememberedPortsCache()
	t.Cleanup(ResetDevPreviewRememberedPortsCache)

	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	t.Setenv("MULTIGRAVITY_DEV_PREVIEW_PORTS", strconv.Itoa(port))

	var gotMountHdr string
	largePad := strings.Repeat("/*p*/", 1024*1024) // ~5 MiB (> old 4 MiB cap)
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		gotMountHdr = r.Header.Get(devPreviewMountHeader)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'")
		w.Header().Set(devPreviewUpstreamSetCookiesHeader, `["spoofed=1"]`)
		w.Header().Add("Set-Cookie", "app_sid=ok123; Path=/; HttpOnly")
		w.Header().Add("Set-Cookie", "agy_dt=forged; Path=/")
		w.Header().Add("Set-Cookie", "mgy_session=forged; Path=/")
		w.Header().Add("Set-Cookie", "__mgy_loopback_sid=forged; Path=/")
		w.Header().Add("Set-Cookie", "csrftoken=forged; Path=/")
		w.Header().Add("Set-Cookie", "theme=light; Path=/")
		_, _ = w.Write([]byte(`<!doctype html><html><head><title>新星交易</title><script type="module" src="/@vite/client"></script><link rel="stylesheet" href="/src/app.css"></head><body><script type="module">import "/src/main.tsx";</script></body></html>`))
	})
	mux.HandleFunc("/src/large.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/javascript")
		_, _ = w.Write([]byte(`import React from "/node_modules/.vite/deps/chunk-1.js"; import(/* @vite-ignore */ "/src/lazy.tsx"); import(` + "`/src/${page}.tsx`" + `);` + largePad))
	})
	mux.HandleFunc("/src/app.css", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/css")
		_, _ = w.Write([]byte(`@import "/src/tokens.css"; body { background: url("/assets/bg.png"); }`))
	})
	mux.HandleFunc("/redir", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/login?next=1", http.StatusFound)
	})
	srv := &httptest.Server{Listener: ln, Config: &http.Server{Handler: mux}}
	srv.Start()
	defer srv.Close()

	p := &Proxy{}
	prefix := fmt.Sprintf("/gateway/dev-preview/%d", port)

	// 1. Root-mount HTML keeps root paths untouched, injects root shim only, encodes safe cookies into custom header.
	rootReq := httptest.NewRequest(http.MethodGet, prefix+"/", nil)
	rootReq.Header.Set(devPreviewMountHeader, "root")
	rootRec := httptest.NewRecorder()
	p.HandleDevPreviewProxy(rootRec, rootReq)
	if rootRec.Code != http.StatusOK {
		t.Fatalf("root html status=%d body=%s", rootRec.Code, rootRec.Body.String())
	}
	if gotMountHdr != "" {
		t.Errorf("X-Mgy-Dev-Preview-Mount must be stripped before upstream, got %q", gotMountHdr)
	}
	if rootRec.Header().Get("Set-Cookie") != "" {
		t.Errorf("gateway HTTP response must never emit Set-Cookie, got %q", rootRec.Header().Get("Set-Cookie"))
	}
	var forwardedCookies []string
	if err := json.Unmarshal([]byte(rootRec.Header().Get(devPreviewUpstreamSetCookiesHeader)), &forwardedCookies); err != nil {
		t.Fatalf("expected valid JSON in %s, got %q err=%v", devPreviewUpstreamSetCookiesHeader, rootRec.Header().Get(devPreviewUpstreamSetCookiesHeader), err)
	}
	if len(forwardedCookies) != 2 || forwardedCookies[0] != "app_sid=ok123; Path=/; HttpOnly" || forwardedCookies[1] != "theme=light; Path=/" {
		t.Errorf("unexpected forwarded cookies: %+v", forwardedCookies)
	}
	rootBody := rootRec.Body.String()
	if !strings.Contains(rootBody, `src="/@vite/client"`) ||
		!strings.Contains(rootBody, `href="/src/app.css"`) ||
		!strings.Contains(rootBody, `import "/src/main.tsx"`) ||
		strings.Contains(rootBody, prefix+"/") ||
		!strings.Contains(rootBody, `data-mgy-dev-preview-root`) ||
		strings.Contains(rootBody, `data-mgy-dev-preview-base`) ||
		strings.Contains(rootBody, `history.pushState`) {
		t.Errorf("root-mount HTML must preserve original paths and avoid history patching:\n%s", rootBody)
	}
	if csp := rootRec.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "'sha256-") || !strings.Contains(csp, "frame-ancestors 'self'") {
		t.Errorf("unexpected root-mount CSP: %q", csp)
	}

	// 2. Root-mount JS & CSS are streamed untouched without prefix rewriting.
	rootJSReq := httptest.NewRequest(http.MethodGet, prefix+"/src/large.js", nil)
	rootJSReq.Header.Set(devPreviewMountHeader, "root")
	rootJSRec := httptest.NewRecorder()
	p.HandleDevPreviewProxy(rootJSRec, rootJSReq)
	if !strings.HasPrefix(rootJSRec.Body.String(), `import React from "/node_modules/.vite/deps/chunk-1.js";`) {
		t.Errorf("root-mount JS should stay untouched, got prefix %q", rootJSRec.Body.String()[:120])
	}

	rootCSSReq := httptest.NewRequest(http.MethodGet, prefix+"/src/app.css", nil)
	rootCSSReq.Header.Set(devPreviewMountHeader, "root")
	rootCSSRec := httptest.NewRecorder()
	p.HandleDevPreviewProxy(rootCSSRec, rootCSSReq)
	if got := rootCSSRec.Body.String(); got != `@import "/src/tokens.css"; body { background: url("/assets/bg.png"); }` {
		t.Errorf("root-mount CSS should stay untouched, got %q", got)
	}

	// 3. Root-mount redirect keeps Location scoped to /gateway/dev-preview/<port>/... for transport safety.
	rootRedirReq := httptest.NewRequest(http.MethodGet, prefix+"/redir", nil)
	rootRedirReq.Header.Set(devPreviewMountHeader, "root")
	rootRedirRec := httptest.NewRecorder()
	p.HandleDevPreviewProxy(rootRedirRec, rootRedirReq)
	if loc := rootRedirRec.Header().Get("Location"); loc != prefix+"/login?next=1" {
		t.Errorf("root-mount redirect Location=%q, want %q", loc, prefix+"/login?next=1")
	}

	// 4. Subpath mode rewrites >4 MiB JS chunks, commented dynamic imports, and template-literal dynamic imports.
	subJSRec := httptest.NewRecorder()
	p.HandleDevPreviewProxy(subJSRec, httptest.NewRequest(http.MethodGet, prefix+"/src/large.js", nil))
	subHead := subJSRec.Body.String()[:260]
	if !strings.Contains(subHead, `from "`+prefix+`/node_modules/.vite/deps/chunk-1.js"`) ||
		!strings.Contains(subHead, `import(/* @vite-ignore */ "`+prefix+`/src/lazy.tsx")`) ||
		!strings.Contains(subHead, "import(`"+prefix+"/src/${page}.tsx`)") {
		t.Errorf("subpath large/comment/template JS rewrite failed:\n%s", subHead)
	}
}

func TestHandleDevPreviewPorts_FiltersAirTunesAndNonHTMLNoise(t *testing.T) {
	t.Setenv("MULTIGRAVITY_DATA_DIR", t.TempDir())
	ResetDevPreviewRememberedPortsCache()
	t.Cleanup(ResetDevPreviewRememberedPortsCache)

	startMock := func(h http.HandlerFunc) (int, func()) {
		ln, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			t.Fatalf("listen: %v", err)
		}
		port := ln.Addr().(*net.TCPAddr).Port
		srv := &httptest.Server{Listener: ln, Config: &http.Server{Handler: h}}
		srv.Start()
		return port, srv.Close
	}

	// 1. macOS AirPlay Receiver style 403 Server: AirTunes/...
	airplayPort, closeAirplay := startMock(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Server", "AirTunes/1015.8.1")
		w.WriteHeader(http.StatusForbidden)
	})
	defer closeAirplay()

	// 2. Express API returning 403 JSON with misleading Content-Type: text/html (e.g. NapCat :3000)
	express403Port, closeExpress403 := startMock(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Powered-By", "Express")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"message":"token verify failed!"}`))
	})
	defer closeExpress403()

	// 3. Local API returning 404 plain text / JSON
	api404Port, closeAPI404 := startMock(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"ok":false,"error":"not_found"}`))
	})
	defer closeAPI404()

	// 4. Express API default 404 HTML stub ("Cannot GET /")
	express404Port, closeExpress404 := startMock(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`<!DOCTYPE html><html lang="en"><head><title>Error</title></head><body><pre>Cannot GET /</pre></body></html>`))
	})
	defer closeExpress404()

	// 5. Genuine 200 HTML web app (should be discovered)
	webPort, closeWeb := startMock(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><html><head><title>Real Local App</title></head><body><h1>Hello</h1></body></html>`))
	})
	defer closeWeb()

	// 6. Genuine 302 redirect web app (should be discovered)
	redirPort, closeRedir := startMock(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/login", http.StatusFound)
	})
	defer closeRedir()

	// 7. Vite dev server returning 500 compile overlay (should still be discovered)
	viteErrPort, closeViteErr := startMock(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`<!doctype html><html><head><title>Vite Error</title><script type="module" src="/@vite/client"></script></head><body>error</body></html>`))
	})
	defer closeViteErr()

	allPorts := []string{
		strconv.Itoa(airplayPort),
		strconv.Itoa(express403Port),
		strconv.Itoa(api404Port),
		strconv.Itoa(express404Port),
		strconv.Itoa(webPort),
		strconv.Itoa(redirPort),
		strconv.Itoa(viteErrPort),
	}
	portCSV := strings.Join(allPorts, ",")
	t.Setenv("MULTIGRAVITY_DEV_PREVIEW_PORTS", portCSV)

	p := &Proxy{}
	rec := httptest.NewRecorder()
	p.HandleDevPreviewPorts(rec, httptest.NewRequest(http.MethodGet, "/gateway/dev-preview/ports?extraPorts="+portCSV+"&refresh=1", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var payload struct {
		OK    bool                 `json:"ok"`
		Ports []DevPreviewPortItem `json:"ports"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode json: %v", err)
	}
	found := make(map[int]DevPreviewPortItem, len(payload.Ports))
	for _, it := range payload.Ports {
		found[it.Port] = it
	}
	for _, blockedPort := range []int{airplayPort, express403Port, api404Port, express404Port} {
		if it, ok := found[blockedPort]; ok {
			t.Errorf("expected noisy port %d to be filtered out, but got %+v", blockedPort, it)
		}
	}
	for _, wantPort := range []int{webPort, redirPort, viteErrPort} {
		if _, ok := found[wantPort]; !ok {
			t.Errorf("expected real dev port %d to be discovered, got ports=%+v", wantPort, payload.Ports)
		}
	}
	if got := found[webPort].Title; got != "Real Local App" {
		t.Errorf("webPort title=%q, want Real Local App", got)
	}
	if got := found[viteErrPort].Framework; got != "Vite" {
		t.Errorf("viteErrPort framework=%q, want Vite", got)
	}
}

func TestBrowserSlashCommandVisibleAndLocalized(t *testing.T) {
	raw := []upstreamSlashCommand{
		{
			Info:        json.RawMessage(`{"name":"browser","type":"SLASH_COMMAND_TYPE_SYSTEM","icon":"globe"}`),
			Title:       "Browser",
			Description: "Use browser",
		},
		{
			Info:        json.RawMessage(`{"name":"schedule","type":"SLASH_COMMAND_TYPE_SYSTEM"}`),
			Title:       "Schedule",
			Description: "Timer",
		},
	}
	opts, _, sysByName, _ := buildSlashCommandTablesFull(raw)
	if _, ok := sysByName["browser"]; !ok {
		t.Fatalf("expected /browser to be present in systemInfoByName")
	}
	locZH := localizeSlashCommandsForLang(opts, "zh-CN")
	var zhBrowser *SlashCommandOption
	for i := range locZH {
		if locZH[i].Name == "browser" {
			zhBrowser = &locZH[i]
		}
		if locZH[i].Name == "schedule" {
			t.Errorf("expected /schedule to stay hidden")
		}
	}
	if zhBrowser == nil {
		t.Fatalf("expected /browser option in localized slash menu")
	}
	if zhBrowser.Title != "浏览器代理" || !strings.Contains(zhBrowser.Description, "非手机实时预览") {
		t.Errorf("unexpected zh-CN /browser copy: title=%q desc=%q", zhBrowser.Title, zhBrowser.Description)
	}

	locEN := localizeSlashCommandsForLang(opts, "en")
	for _, opt := range locEN {
		if opt.Name == "browser" && (opt.Title != "Browser Agent" || !strings.Contains(opt.Description, "not mobile live preview")) {
			t.Errorf("unexpected en /browser copy: title=%q desc=%q", opt.Title, opt.Description)
		}
	}
}

func TestHandleDevPreviewProxy_PreservesViteVueQueriesAndTokensAndRewritesCSSInJS(t *testing.T) {
	t.Setenv("MULTIGRAVITY_DATA_DIR", t.TempDir())
	ResetDevPreviewRememberedPortsCache()
	t.Cleanup(ResetDevPreviewRememberedPortsCache)

	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	t.Setenv("MULTIGRAVITY_DEV_PREVIEW_PORTS", strconv.Itoa(port))

	var lastRequestURI string
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		lastRequestURI = r.URL.RequestURI()
		if r.URL.Path == "/src/font.css" {
			w.Header().Set("Content-Type", "text/javascript")
			_, _ = w.Write([]byte(`import { updateStyle as __vite__updateStyle } from "/@vite/client";
const __vite__id = "/src/font.css";
const __vite__css = "@font-face{src:url(/node_modules/.pnpm/@fontsource-variable+inter@6.0.0/files/inter.woff2) format('woff2');background:url(\"/assets/bg.png\");}";
__vite__updateStyle(__vite__id, __vite__css);`))
			return
		}
		if r.URL.Path == "/src/plain.js" {
			w.Header().Set("Content-Type", "text/javascript")
			_, _ = w.Write([]byte(`const sample = "url(/untouched/in-plain-js.png)"; export default sample;`))
			return
		}
		w.Header().Set("Content-Type", "text/javascript")
		_, _ = w.Write([]byte(`export default "ok";`))
	})
	srv := &httptest.Server{Listener: ln, Config: &http.Server{Handler: mux}}
	srv.Start()
	defer srv.Close()

	p := &Proxy{}
	prefix := fmt.Sprintf("/gateway/dev-preview/%d", port)

	// 1. Vue 3 SFC <style> query and Vite asset flags (?raw, ?url, ?html-proxy) MUST keep exact order and no trailing '='.
	for _, rawTarget := range []string{
		"/src/App.vue?vue&type=style&index=0&scoped=7a7a37b1&lang.css",
		"/src/style.css?raw",
		"/src/style.css?url",
		"/index.html?html-proxy&index=0.js",
	} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, prefix+rawTarget, nil)
		req.Header.Set(devPreviewMountHeader, "root")
		p.HandleDevPreviewProxy(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status=%d", rawTarget, rec.Code)
		}
		if lastRequestURI != rawTarget {
			t.Errorf("upstream URI mutated for %q: got %q", rawTarget, lastRequestURI)
		}
	}

	// 2. Vite 6 HMR WebSocket ?token=<wsToken> is preserved while gateway ticket/mgy_node/auth_token/tok_ credentials are stripped.
	t.Run("preserve_vite_ws_token_and_strip_gateway_secrets", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, prefix+"/?ticket=t1&token=vT39wxKH8INW&mgy_node=n1&auth_token=dropme", nil)
		req.Header.Set("Authorization", "Bearer tok_device_secret_123")
		p.HandleDevPreviewProxy(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status=%d", rec.Code)
		}
		if lastRequestURI != "/?token=vT39wxKH8INW" {
			t.Errorf("got upstream URI %q, want %q", lastRequestURI, "/?token=vT39wxKH8INW")
		}

		// Gateway tok_ credential passed as ?token= MUST still be stripped.
		rec2 := httptest.NewRecorder()
		req2 := httptest.NewRequest(http.MethodGet, prefix+"/?token=tok_leaked_device_secret&keep=1", nil)
		p.HandleDevPreviewProxy(rec2, req2)
		if lastRequestURI != "/?keep=1" {
			t.Errorf("tok_ query param must be stripped, got %q", lastRequestURI)
		}

		// Same custom token as Authorization: Bearer MUST be stripped.
		rec3 := httptest.NewRecorder()
		req3 := httptest.NewRequest(http.MethodGet, prefix+"/?token=custom-bearer-val&keep=1", nil)
		req3.Header.Set("Authorization", "Bearer custom-bearer-val")
		p.HandleDevPreviewProxy(rec3, req3)
		if lastRequestURI != "/?keep=1" {
			t.Errorf("bearer-matching query token must be stripped, got %q", lastRequestURI)
		}

		// Bare redirect strips ticket but preserves valueless flags & Vite token.
		bareRec := httptest.NewRecorder()
		bareReq := httptest.NewRequest(http.MethodGet, prefix+"?ticket=t1&vue&token=vT39wxKH8INW", nil)
		p.HandleDevPreviewProxy(bareRec, bareReq)
		if bareRec.Code != http.StatusTemporaryRedirect {
			t.Fatalf("bare status=%d, want 307", bareRec.Code)
		}
		if gotLoc := bareRec.Header().Get("Location"); gotLoc != prefix+"/?vue&token=vT39wxKH8INW" {
			t.Errorf("bare Location=%q, want %q", gotLoc, prefix+"/?vue&token=vT39wxKH8INW")
		}
	})

	// 3. Percent-encoded path characters (e.g. %2B) are preserved via RawPath.
	t.Run("preserve_raw_path", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, prefix+"/node_modules/.pnpm/pkg%2Bname/index.js", nil)
		p.HandleDevPreviewProxy(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status=%d", rec.Code)
		}
		if lastRequestURI != "/node_modules/.pnpm/pkg%2Bname/index.js" {
			t.Errorf("got upstream URI %q, want %q", lastRequestURI, "/node_modules/.pnpm/pkg%2Bname/index.js")
		}
	})

	// 4. Subpath mode rewrites url(/...) inside Vite CSS-in-JS modules (__vite__css / __vite__updateStyle),
	// while leaving normal JS modules and root-mount responses untouched.
	t.Run("subpath_vite_css_in_js_url_rewrite", func(t *testing.T) {
		subRec := httptest.NewRecorder()
		p.HandleDevPreviewProxy(subRec, httptest.NewRequest(http.MethodGet, prefix+"/src/font.css", nil))
		subBody := subRec.Body.String()
		if !strings.Contains(subBody, `url(`+prefix+`/node_modules/.pnpm/@fontsource-variable+inter@6.0.0/files/inter.woff2)`) ||
			!strings.Contains(subBody, `url(\"`+prefix+`/assets/bg.png\")`) {
			t.Errorf("subpath Vite CSS-in-JS rewrite failed:\n%s", subBody)
		}

		// Plain JS without __vite__css / __vite__updateStyle must not be touched.
		plainRec := httptest.NewRecorder()
		p.HandleDevPreviewProxy(plainRec, httptest.NewRequest(http.MethodGet, prefix+"/src/plain.js", nil))
		if !strings.Contains(plainRec.Body.String(), `url(/untouched/in-plain-js.png)`) {
			t.Errorf("plain JS url() should not be rewritten:\n%s", plainRec.Body.String())
		}

		// Root-mount mode leaves Vite CSS-in-JS untouched.
		rootRec := httptest.NewRecorder()
		rootReq := httptest.NewRequest(http.MethodGet, prefix+"/src/font.css", nil)
		rootReq.Header.Set(devPreviewMountHeader, "root")
		p.HandleDevPreviewProxy(rootRec, rootReq)
		if strings.Contains(rootRec.Body.String(), prefix+"/") {
			t.Errorf("root-mount Vite CSS-in-JS must not add prefix:\n%s", rootRec.Body.String())
		}
	})
}

func TestHandleDevPreviewPorts_RemembersOpenedPortUntilClosed(t *testing.T) {
	t.Setenv("MULTIGRAVITY_DATA_DIR", t.TempDir())
	ResetDevPreviewRememberedPortsCache()
	t.Cleanup(ResetDevPreviewRememberedPortsCache)

	startMock := func(h http.HandlerFunc) (int, *httptest.Server) {
		ln, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			t.Fatalf("listen: %v", err)
		}
		port := ln.Addr().(*net.TCPAddr).Port
		srv := &httptest.Server{Listener: ln, Config: &http.Server{Handler: h}}
		srv.Start()
		return port, srv
	}

	// 1. Live non-common dev server (allowed via range, NOT single-port auto-probe).
	openPort, openSrv := startMock(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><html><head><title>Custom Range Vite</title><script type="module" src="/@vite/client"></script></head><body>ok</body></html>`))
	})
	defer openSrv.Close()

	// 2. Auth-gated / subpath dev server whose "/" returns 401 while "/dashboard" serves HTML.
	authPort, authSrv := startMock(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/dashboard" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<!doctype html><html><head><title>Secret Dashboard</title></head><body>dash</body></html>`))
			return
		}
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte("unauthorized"))
	})
	defer authSrv.Close()

	// 3. Ignored macOS AirTunes system server must never be remembered.
	airplayPort, airplaySrv := startMock(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Server", "AirTunes/1015.8.1")
		w.WriteHeader(http.StatusForbidden)
	})
	defer airplaySrv.Close()

	// 4. Closed port (listener closed immediately).
	closedLn, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen closed: %v", err)
	}
	closedPort := closedLn.Addr().(*net.TCPAddr).Port
	_ = closedLn.Close()

	// Allow all four ports via inclusive RANGES (a-b) so none of them are in envSingles auto-probe.
	rangeSpec := fmt.Sprintf("%d-%d,%d-%d,%d-%d,%d-%d",
		openPort, openPort+1,
		authPort, authPort+1,
		airplayPort, airplayPort+1,
		closedPort, closedPort+1,
	)
	t.Setenv("MULTIGRAVITY_DEV_PREVIEW_PORTS", rangeSpec)

	p := &Proxy{}
	fetchPorts := func(refresh bool) map[int]DevPreviewPortItem {
		t.Helper()
		urlPath := "/gateway/dev-preview/ports"
		if refresh {
			urlPath += "?refresh=1"
		}
		rec := httptest.NewRecorder()
		p.HandleDevPreviewPorts(rec, httptest.NewRequest(http.MethodGet, urlPath, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s status=%d body=%s", urlPath, rec.Code, rec.Body.String())
		}
		var payload struct {
			OK    bool                 `json:"ok"`
			Ports []DevPreviewPortItem `json:"ports"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatalf("decode ports: %v", err)
		}
		out := make(map[int]DevPreviewPortItem, len(payload.Ports))
		for _, it := range payload.Ports {
			out[it.Port] = it
		}
		return out
	}

	// Before opening, none of the range-only ports appear in discovery (populates 2s cache too).
	initial := fetchPorts(false)
	for _, pt := range []int{openPort, authPort, airplayPort, closedPort} {
		if _, ok := initial[pt]; ok {
			t.Fatalf("port %d should not appear before user opens it: %+v", pt, initial[pt])
		}
	}

	// Opening openPort via HandleDevPreviewProxy remembers it and invalidates the 2s discovery cache.
	recOpen := httptest.NewRecorder()
	reqOpen := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/gateway/dev-preview/%d/", openPort), nil)
	reqOpen.Header.Set(devPreviewMountHeader, "root")
	p.HandleDevPreviewProxy(recOpen, reqOpen)
	if recOpen.Code != http.StatusOK {
		t.Fatalf("openPort proxy status=%d", recOpen.Code)
	}

	// Even with refresh=false right after, openPort MUST appear immediately.
	afterOpen := fetchPorts(false)
	item, ok := afterOpen[openPort]
	if !ok {
		t.Fatalf("expected opened port %d to persist in /gateway/dev-preview/ports, got %+v", openPort, afterOpen)
	}
	if item.Title != "Custom Range Vite" || item.Framework != "Vite" || !item.HmrLikely {
		t.Errorf("unexpected remembered port metadata: %+v", item)
	}

	// Opening authPort (/dashboard), airplayPort (AirTunes), and closedPort (502):
	recAuth := httptest.NewRecorder()
	p.HandleDevPreviewProxy(recAuth, httptest.NewRequest(http.MethodGet, fmt.Sprintf("/gateway/dev-preview/%d/dashboard", authPort), nil))
	if recAuth.Code != http.StatusOK {
		t.Fatalf("authPort proxy status=%d", recAuth.Code)
	}
	recAirplay := httptest.NewRecorder()
	p.HandleDevPreviewProxy(recAirplay, httptest.NewRequest(http.MethodGet, fmt.Sprintf("/gateway/dev-preview/%d/", airplayPort), nil))
	if recAirplay.Code != http.StatusForbidden {
		t.Fatalf("airplayPort proxy status=%d, want 403", recAirplay.Code)
	}
	recClosed := httptest.NewRecorder()
	p.HandleDevPreviewProxy(recClosed, httptest.NewRequest(http.MethodGet, fmt.Sprintf("/gateway/dev-preview/%d/", closedPort), nil))
	if recClosed.Code != http.StatusBadGateway {
		t.Fatalf("closedPort proxy status=%d, want 502", recClosed.Code)
	}

	// Simulate gateway restart by clearing in-memory cache; both live opened ports survive from disk.
	ResetDevPreviewRememberedPortsCache()
	afterRestart := fetchPorts(false)
	if _, ok := afterRestart[openPort]; !ok {
		t.Fatalf("expected openPort %d to persist across gateway restart", openPort)
	}
	authItem, ok := afterRestart[authPort]
	if !ok {
		t.Fatalf("expected auth-gated opened port %d to persist while open on host", authPort)
	}
	if authItem.Title != "Secret Dashboard" {
		t.Errorf("authPort title=%q, want Secret Dashboard", authItem.Title)
	}
	if _, ok := afterRestart[airplayPort]; ok {
		t.Errorf("AirTunes port %d must never be remembered", airplayPort)
	}
	if _, ok := afterRestart[closedPort]; ok {
		t.Errorf("closed port %d must never be remembered", closedPort)
	}

	// Close openSrv on host: next probe removes openPort from list AND prunes it from persisted store.
	openSrv.Close()
	afterClose := fetchPorts(true)
	if _, ok := afterClose[openPort]; ok {
		t.Fatalf("expected closed port %d to disappear once host port closes", openPort)
	}
	if _, ok := afterClose[authPort]; !ok {
		t.Fatalf("expected still-open port %d to remain listed", authPort)
	}
	ResetDevPreviewRememberedPortsCache()
	remList, _, _ := snapshotRememberedDevPreviewPorts()
	for _, r := range remList {
		if r.Port == openPort {
			t.Fatalf("expected closed port %d to be pruned from disk store, got %+v", openPort, remList)
		}
	}

	// Close authSrv and hit proxy directly: ErrorHandler returns 502 and immediately prunes authPort.
	authSrv.Close()
	recStale := httptest.NewRecorder()
	p.HandleDevPreviewProxy(recStale, httptest.NewRequest(http.MethodGet, fmt.Sprintf("/gateway/dev-preview/%d/", authPort), nil))
	if recStale.Code != http.StatusBadGateway {
		t.Fatalf("stale authPort proxy status=%d, want 502", recStale.Code)
	}
	ResetDevPreviewRememberedPortsCache()
	remList2, _, _ := snapshotRememberedDevPreviewPorts()
	if len(remList2) != 0 {
		t.Fatalf("expected all closed ports pruned from disk store, got %+v", remList2)
	}
}
