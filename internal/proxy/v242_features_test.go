package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/testutil"
)

func TestV242DesktopStaticPlainHTTPAndWorkers(t *testing.T) {
	ClearDesktopStaticCache()
	t.Cleanup(ClearDesktopStaticCache)

	// Plain HTTP upstream (Antigravity 2.42.0 Desktop runs httpsPort=0, httpPort>0)
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/workers/pdfjs_loader.mjs":
			w.Header().Set("Content-Type", "application/javascript")
			_, _ = w.Write([]byte("export const ok = true;\n"))
		case "/antigravityCascadeDone.mp3":
			w.Header().Set("Content-Type", "audio/mpeg")
			_, _ = w.Write([]byte("ID3mockmp3"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer up.Close()

	u, err := url.Parse(up.URL)
	if err != nil {
		t.Fatalf("parse upstream url: %v", err)
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil {
		t.Fatalf("parse upstream port: %v", err)
	}

	p := NewProxy(inspector.NewInspector(time.Second))
	p.mu.Lock()
	p.activePort = port
	p.activeScheme = "http"
	p.activeToken = "tok-242"
	p.mu.Unlock()

	if !IsDesktopStaticPath("/workers/pdfjs_loader.mjs") || !IsDesktopStaticPath("/antigravityCascadeDone.mp3") || !IsDesktopStaticPath("/antigravityActionRequired.mp3") {
		t.Fatal("expected /workers/* and alert .mp3 paths to be recognized by IsDesktopStaticPath")
	}

	// Valid worker .mjs over plain HTTP upstream
	rec := httptest.NewRecorder()
	p.HandleDesktopStatic(rec, httptest.NewRequest(http.MethodGet, "/workers/pdfjs_loader.mjs", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /workers/pdfjs_loader.mjs over plain HTTP = %d (%s)", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "javascript") {
		t.Fatalf("unexpected worker Content-Type = %q", ct)
	}

	// Valid completion sound .mp3 over plain HTTP upstream
	recAudio := httptest.NewRecorder()
	p.HandleDesktopStatic(recAudio, httptest.NewRequest(http.MethodGet, "/antigravityCascadeDone.mp3", nil))
	if recAudio.Code != http.StatusOK {
		t.Fatalf("GET /antigravityCascadeDone.mp3 = %d (%s)", recAudio.Code, recAudio.Body.String())
	}
	if ct := recAudio.Header().Get("Content-Type"); !strings.Contains(ct, "audio/mpeg") {
		t.Fatalf("unexpected mp3 Content-Type = %q", ct)
	}

	// Security: reject traversal and disallowed extensions under /workers/
	for _, bad := range []string{"/workers/../etc/passwd", "/workers/secret.json", "/workers/.hidden.js", "/workers/a/b/c.js"} {
		recBad := httptest.NewRecorder()
		p.HandleDesktopStatic(recBad, httptest.NewRequest(http.MethodGet, bad, nil))
		if recBad.Code != http.StatusBadRequest {
			t.Errorf("GET %s = %d, want 400", bad, recBad.Code)
		}
	}
}

func TestV242DesktopIndexHashedAssetRewrite(t *testing.T) {
	ClearDesktopStaticCache()
	t.Cleanup(ClearDesktopStaticCache)

	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html>
<html lang="en">
  <head>
    <title>Jetski Web</title>
    <script>window.__APP_CONFIG__ = {"csrfToken":"","productName":"antigravity"};</script>
    <link rel="stylesheet" href="/jetbox.css?v=4374f81b" />
    <link rel="stylesheet" href="/compiled_tailwind.css?v=54483aac" />
  </head>
  <body>
    <div id="root"></div>
    <script defer src="/prism_bundle.js?v=87de4f69"></script>
    <script src="/main.js?v=99440909"></script>
  </body>
</html>`))
	}))
	defer up.Close()

	u, _ := url.Parse(up.URL)
	port, _ := strconv.Atoi(u.Port())

	p := NewProxy(inspector.NewInspector(time.Second))
	p.mu.Lock()
	p.activePort = port
	p.activeScheme = "http"
	p.activeToken = "live-csrf-242"
	p.mu.Unlock()

	rec := httptest.NewRecorder()
	p.HandleDesktopIndex(rec, httptest.NewRequest(http.MethodGet, "/desktop?lang=zh", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("HandleDesktopIndex = %d (%s)", rec.Code, rec.Body.String())
	}
	html := rec.Body.String()
	for _, want := range []string{
		`"csrfToken":"live-csrf-242"`,
		`src="/main.js?v=` + desktopAssetVersion + `&lang=zh"`,
		`src="/prism_bundle.js?v=` + desktopAssetVersion + `"`,
		`href="/jetbox.css?v=` + desktopAssetVersion + `"`,
		`href="/compiled_tailwind.css?v=` + desktopAssetVersion + `"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("rewritten 2.42 index.html missing %q", want)
		}
	}
}

func TestV242DesktopFileLimitsPatch(t *testing.T) {
	snippet242 := strings.Join([]string{
		`let k,l=CC(a.toString(),d),m=zib.test(a.path.split("#")[0].split("?")[0]);d=m?209715200:20971520;try{k=h(await g(b.stat(l,{...c,maxContentBytes:m?0:20971520})))}`,
		`if(k&&k.size>d)return{type:"error",error:chrome.i18n.getMessage("4945442819310020669",[String(Math.ceil(k.size/` + "\n" + `1048576)),String(d/1048576)])};`,
		`if(f+h.byteLength>209715200)throw Error("File exceeds the 200MB display limit, so it can't be opened or downloaded here.");`,
		`a.type==="error"&&a.error&&H.createElement("p",{className:" text-secondary-foreground mt-4 max-w-full px-16"},a.error)`,
		`if(x?.type==="exists"&&x.data.kind==="binary"&&a){var y=fn1(fn2(a))}`,
	}, "\n")

	patched := string(patchDesktopFileLimits([]byte(snippet242)))
	for _, want := range []string{
		`window.__mgyPreviewLimitBytes`,
		`window.__mgyPreviewBlockedMsg`,
		`mgyDownloadUri:a.toString()`,
		`_mgySrbCap`,
		`window.__mgyRenderDirectDownloadBtn(H,a.mgyDownloadUri`,
		`window.__mgyTriggerDirectDownload`,
	} {
		if !strings.Contains(patched, want) {
			t.Errorf("2.42 desktop file limits patch missing %q", want)
		}
	}
}

func TestV242RealMainJSBundlePatches(t *testing.T) {
	realPath := strings.TrimSpace(os.Getenv("MGY_TEST_REAL_MAIN_JS"))
	if realPath == "" {
		t.Skip("set MGY_TEST_REAL_MAIN_JS to verify against a real Antigravity main.js bundle")
	}
	raw, err := os.ReadFile(realPath)
	if err != nil {
		t.Fatalf("read real main.js: %v", err)
	}

	// Verify all 5 file-limit patches match cleanly
	for _, p := range desktopFileLimitPatches {
		matches := p.re.FindAllSubmatchIndex(raw, 2)
		if len(matches) != 1 {
			t.Errorf("desktopFileLimitPatches[%s] matched %d times (want 1)", p.name, len(matches))
		}
	}

	// Verify all required conversation-order patches match cleanly
	for _, p := range desktopConversationOrderPatches {
		matches := p.re.FindAllSubmatchIndex(raw, 2)
		if len(matches) != 1 && p.altRe != nil {
			matches = p.altRe.FindAllSubmatchIndex(raw, 2)
		}
		if len(matches) != 1 {
			if p.optional && len(matches) == 0 {
				continue
			}
			t.Errorf("desktopConversationOrderPatches[%s] matched %d times (want 1)", p.name, len(matches))
		}
	}

	patchedLimits := patchDesktopFileLimits(raw)
	patchedAll := patchDesktopConversationOrder(patchedLimits, "zh")
	if bytes.Equal(patchedAll, patchedLimits) {
		t.Fatal("patchDesktopConversationOrder returned unpatched bundle on real 2.42 main.js")
	}
	if !bytes.Contains(patchedAll, []byte("mgyDesktopConversationOrder.control(")) {
		t.Fatal("patched real main.js missing General settings control injection")
	}
	if outPath := strings.TrimSpace(os.Getenv("MGY_TEST_REAL_MAIN_JS_OUT")); outPath != "" {
		if err := os.WriteFile(outPath, patchedAll, 0600); err != nil {
			t.Fatalf("write patched output: %v", err)
		}
	}
}

func TestV242PluginsNeedsReviewAndHooks(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllPlugins"):
			_, _ = w.Write([]byte(`{
				"plugins": [
					{
						"id": "partner/hooked",
						"name": "hooked",
						"displayName": "Hooked Plugin",
						"disabled": true,
						"hooksJson": "{\"PreToolUse\":[{\"command\":\"echo hi\"}]}",
						"userConfig": {"disabledForReview": true}
					},
					{
						"id": "partner/manual-off",
						"name": "manual-off",
						"displayName": "Manual Off",
						"disabled": true,
						"userConfig": {"disabledForReview": false}
					}
				]
			}`))
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	defer up.Close()

	u, _ := url.Parse(up.URL)
	port, _ := strconv.Atoi(u.Port())

	p := NewProxy(inspector.NewInspector(time.Second))
	p.mu.Lock()
	p.activePort = port
	p.activeScheme = "http"
	p.activeToken = "tok"
	p.mu.Unlock()

	rec := httptest.NewRecorder()
	p.HandleGetPlugins(rec, httptest.NewRequest(http.MethodGet, "/gateway/plugins", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /gateway/plugins = %d (%s)", rec.Code, rec.Body.String())
	}
	var out PluginListResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode plugins: %v", err)
	}
	if len(out.Plugins) != 2 {
		t.Fatalf("expected 2 plugins, got %d", len(out.Plugins))
	}
	if !out.Plugins[0].NeedsReview || out.Plugins[0].Enabled || !out.Plugins[0].HasHooks || !strings.Contains(out.Plugins[0].HooksJSON, "PreToolUse") {
		t.Fatalf("unexpected paused-for-review plugin: %+v", out.Plugins[0])
	}
	if out.Plugins[1].NeedsReview || out.Plugins[1].Enabled || out.Plugins[1].HasHooks {
		t.Fatalf("unexpected manually disabled plugin: %+v", out.Plugins[1])
	}
}

func TestV242InteractionToolArgumentsForMcpAndElicitation(t *testing.T) {
	raw := &upstreamTrajectoryResp{
		Status: "CASCADE_RUN_STATUS_WAITING_FOR_USER",
	}
	raw.Trajectory.TrajectoryID = "traj-242"

	// 1. MCP elicitation step carrying tool arguments
	var stepElicit TrajectoryStep
	if err := json.Unmarshal([]byte(`{
		"type": "CORTEX_STEP_TYPE_MCP_TOOL",
		"status": "CORTEX_STEP_STATUS_WAITING",
		"mcpTool": {
			"serverName": "github",
			"toolName": "create_issue",
			"argumentsJson": "{\"repo\":\"antigravity-mobile\",\"title\":\"Test 2.42\"}"
		},
		"requestedInteraction": {
			"elicitation": {
				"serverName": "github",
				"message": "Confirm target milestone",
				"requestedSchemaJson": "{\"properties\":{\"milestone\":{\"type\":\"string\",\"title\":\"Milestone\"}}}"
			}
		}
	}`), &stepElicit); err != nil {
		t.Fatalf("unmarshal elicitation step: %v", err)
	}
	pi := buildPendingInteraction(raw, []TrajectoryStep{stepElicit})
	if pi == nil || pi.Type != "elicitation" {
		t.Fatalf("expected elicitation interaction, got %+v", pi)
	}
	if !strings.Contains(pi.ToolArguments, `"repo": "antigravity-mobile"`) {
		t.Fatalf("expected formatted toolArguments on elicitation, got %q", pi.ToolArguments)
	}

	// 2. MCP tool confirmation step carrying tool arguments
	var stepMcp TrajectoryStep
	if err := json.Unmarshal([]byte(`{
		"type": "CORTEX_STEP_TYPE_MCP_TOOL",
		"status": "CORTEX_STEP_STATUS_WAITING",
		"mcpTool": {
			"serverName": "github",
			"toolName": "create_issue",
			"argumentsJson": "{\"repo\":\"antigravity-mobile\",\"title\":\"Test 2.42\"}"
		},
		"requestedInteraction": {
			"mcp": {}
		}
	}`), &stepMcp); err != nil {
		t.Fatalf("unmarshal mcp step: %v", err)
	}
	piMcp := buildPendingInteraction(raw, []TrajectoryStep{stepMcp})
	if piMcp == nil || piMcp.Type != "mcp" {
		t.Fatalf("expected mcp interaction, got %+v", piMcp)
	}
	if !strings.Contains(piMcp.ToolArguments, `"title": "Test 2.42"`) {
		t.Fatalf("expected formatted toolArguments on mcp, got %q", piMcp.ToolArguments)
	}
}

func TestV242NextPromptNativeSuggestedUserInput(t *testing.T) {
	t.Setenv("MULTIGRAVITY_DATA_DIR", t.TempDir())
	testutil.TempHome(t)

	var nativeCalls atomic.Int32
	var nativeReply atomic.Value
	nativeReply.Store("运行完整单测验证修改")

	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/GetSuggestedUserInput") {
			nativeCalls.Add(1)
			v, _ := nativeReply.Load().(string)
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"suggestedUserInput": v,
				"stepIndex":          4,
			})
			return
		}
		http.NotFound(w, r)
	}))
	defer up.Close()

	u, _ := url.Parse(up.URL)
	port, _ := strconv.Atoi(u.Port())

	p := NewProxy(inspector.NewInspector(time.Second))
	p.mu.Lock()
	p.activePort = port
	p.activeScheme = "http"
	p.activeToken = "tok"
	p.mu.Unlock()

	enabled := true
	builtin := AIAssistEngineBuiltin
	if _, err := p.aiAssistPrefs.Update(AIAssistPrefsPatch{NextPromptEnabled: &enabled, EngineMode: &builtin}); err != nil {
		t.Fatalf("enable next prompt: %v", err)
	}
	var llmCalls atomic.Int32
	p.lsModelResponseHook = func(ctx context.Context, prompt, modelEnum string) (string, error) {
		llmCalls.Add(1)
		return "LLM fallback suggestion", nil
	}

	details := TrajectoryDetails{
		CascadeID:  "11111111-1111-4111-8111-111111111111",
		Status:     "CASCADE_RUN_STATUS_IDLE",
		TotalSteps: 4,
		AllMessages: []CascadeMessageItem{
			{ID: "u1", Role: "user", Text: "帮我修一下登录逻辑"},
			{ID: "a1", Role: "agent", Text: "已经修改完登录逻辑。"},
		},
	}

	// Trigger async native lookup
	p.ResolveOrScheduleNextPrompt(details.CascadeID, &details, nil, true)

	deadline := time.Now().Add(3 * time.Second)
	var sugs []string
	var src string
	for time.Now().Before(deadline) {
		sugs, src = p.ResolveOrScheduleNextPrompt(details.CascadeID, &details, nil, false)
		if len(sugs) == 1 {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if len(sugs) != 1 || sugs[0] != "运行完整单测验证修改" || src != SuggestionSourceNative {
		t.Fatalf("expected native GetSuggestedUserInput suggestion, got sugs=%v src=%q", sugs, src)
	}
	if llmCalls.Load() != 0 {
		t.Fatalf("expected 0 fallback LLM calls when native RPC succeeded, got %d", llmCalls.Load())
	}
	if nativeCalls.Load() != 1 {
		t.Fatalf("expected exactly 1 GetSuggestedUserInput call, got %d", nativeCalls.Load())
	}

	// Fallback test: when upstream returns empty, fall back to MGY predictor
	nativeReply.Store("")
	details2 := details
	details2.CascadeID = "22222222-2222-4222-8222-222222222222"
	p.ResolveOrScheduleNextPrompt(details2.CascadeID, &details2, nil, true)

	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		sugs, src = p.ResolveOrScheduleNextPrompt(details2.CascadeID, &details2, nil, false)
		if len(sugs) == 1 {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if len(sugs) != 1 || sugs[0] != "LLM fallback suggestion" || src != SuggestionSourcePredicted {
		t.Fatalf("expected LLM fallback when native RPC empty, got sugs=%v src=%q", sugs, src)
	}
}

func TestV242ClassifyDictationErrors(t *testing.T) {
	cases := []struct {
		raw      string
		wantCode string
	}{
		{"x509: certificate signed by unknown authority", "dictation_network_blocked"},
		{"tls_inspection blocked voice stream", "dictation_network_blocked"},
		{"proxyconnect tcp: proxy_refused", "dictation_network_blocked"},
		{"enterprise_quota exceeded", "dictation_daily_limit"},
		{"spend_limit reached for voice", "dictation_daily_limit"},
		{"service_unavailable: high demand right now", "dictation_rate_limited"},
	}
	for _, tc := range cases {
		msg, code := classifyDictationError("zh", tc.raw)
		if code != tc.wantCode || strings.TrimSpace(msg) == "" {
			t.Errorf("classifyDictationError(%q) = (%q, %q), want code %q", tc.raw, msg, code, tc.wantCode)
		}
	}
}
