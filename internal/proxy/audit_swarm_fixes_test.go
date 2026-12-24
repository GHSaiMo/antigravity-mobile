package proxy

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"
)

func TestSwarmFix_DanglingSymlinkEscapeAndFileSlug(t *testing.T) {
	home := setupIsolatedProxyHome(t)
	outside := filepath.Join(t.TempDir(), "outside-secret.md")

	memRoot := filepath.Join(home, ".gemini", "antigravity", "memories")
	if err := os.MkdirAll(memRoot, 0o700); err != nil {
		t.Fatalf("mkdir memRoot: %v", err)
	}
	danglingMem := filepath.Join(memRoot, "escape.md")
	if err := os.Symlink(outside, danglingMem); err != nil {
		if runtime.GOOS == "windows" {
			return
		}
		t.Fatalf("symlink danglingMem: %v", err)
	}
	if isWithinMemoryRoots(danglingMem, []string{memRoot}) {
		t.Fatalf("isWithinMemoryRoots allowed dangling symlink escaping memory root")
	}

	p := &Proxy{}
	body := fmt.Sprintf(`{"path":%q,"content":"pwned"}`, danglingMem)
	req := httptest.NewRequest(http.MethodPost, "/gateway/memories", strings.NewReader(body))
	rec := httptest.NewRecorder()
	p.HandleMemories(rec, req)
	if rec.Code == http.StatusOK {
		t.Fatalf("HandleMemories allowed writing through dangling symlink (status 200)")
	}
	if _, err := os.Stat(outside); err == nil {
		t.Fatalf("HandleMemories created outside target file through dangling symlink")
	}

	// Repo subpath dangling parent symlink rejection (leaf symlinks are unlinked safely by removeUntrackedWithinRepo,
	// whereas a dangling parent directory symlink must never resolve to a child path).
	repoRoot := filepath.Join(home, "repo")
	if err := os.MkdirAll(repoRoot, 0o700); err != nil {
		t.Fatalf("mkdir repoRoot: %v", err)
	}
	danglingDir := filepath.Join(repoRoot, "dangling_dir")
	if err := os.Symlink(filepath.Join(t.TempDir(), "missing-outside-dir"), danglingDir); err != nil {
		t.Fatalf("symlink danglingDir: %v", err)
	}
	if got := resolveRepoSubpath(repoRoot, "dangling_dir/escape.txt"); got != "" {
		t.Fatalf("resolveRepoSubpath allowed dangling parent symlink escape: %q", got)
	}

	// sanitizeFileSlug bounds & control-char stripping
	longSlug := strings.Repeat("a", 200) + "\u202e\x00\u0007"
	clean := sanitizeFileSlug(longSlug)
	if utf8.RuneCountInString(clean) > 96 {
		t.Fatalf("sanitizeFileSlug exceeded 96 runes: len=%d", utf8.RuneCountInString(clean))
	}
	if strings.ContainsAny(clean, "\x00\x07\u202e") {
		t.Fatalf("sanitizeFileSlug retained control/format chars: %q", clean)
	}
}

func TestSwarmFix_BrowserWhitelistValidation(t *testing.T) {
	invalid := []string{
		"",
		"*",
		"file:///etc/passwd",
		"javascript:alert(1)",
		"chrome://settings",
		"data:text/html,<h1>x</h1>",
		"https://user:pass@example.com",
		"https://example.com/a\nb",
		"https://" + strings.Repeat("a", 520) + ".com",
	}
	for _, raw := range invalid {
		if got, err := validateBrowserWhitelistEntry(raw); err == nil {
			t.Fatalf("validateBrowserWhitelistEntry(%q) succeeded with %q, want error", raw, got)
		}
	}

	valid := []string{
		"https://example.com/docs",
		"http://localhost:3000",
		"*.example.com",
		"api.github.com",
	}
	for _, raw := range valid {
		if got, err := validateBrowserWhitelistEntry(raw); err != nil || got == "" {
			t.Fatalf("validateBrowserWhitelistEntry(%q) failed: got=%q err=%v", raw, got, err)
		}
	}
}

func TestSwarmFix_StripGatewayAuthQueryFailClosed(t *testing.T) {
	cases := []struct {
		name      string
		rawQuery  string
		mustKeep  string
		mustStrip []string
	}{
		{
			name:      "standard_amp",
			rawQuery:  "cascadeId=abc&token=sec1&ticket=sec2&auth_token=sec3&view=1",
			mustKeep:  "cascadeId=abc",
			mustStrip: []string{"sec1", "sec2", "sec3"},
		},
		{
			name:      "legacy_semicolon",
			rawQuery:  "cascadeId=abc;token=sec1;ticket=sec2;auth_token=sec3",
			mustKeep:  "cascadeId=abc",
			mustStrip: []string{"sec1", "sec2", "sec3"},
		},
		{
			name:      "malformed_percent_encoding",
			rawQuery:  "bad=%ZZ&token=sec1&ticket=sec2&ok=1",
			mustKeep:  "ok=1",
			mustStrip: []string{"sec1", "sec2"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := stripGatewayAuthQuery(tc.rawQuery)
			if !strings.Contains(got, tc.mustKeep) {
				t.Fatalf("stripGatewayAuthQuery(%q) = %q, missing %q", tc.rawQuery, got, tc.mustKeep)
			}
			for _, s := range tc.mustStrip {
				if strings.Contains(got, s) {
					t.Fatalf("stripGatewayAuthQuery(%q) leaked credential %q in %q", tc.rawQuery, s, got)
				}
			}
		})
	}
}

func TestSwarmFix_AIAssistSSRFAndStreamRateLimit(t *testing.T) {
	setupIsolatedProxyHome(t)
	p := &Proxy{}

	// Zoned IPv6 must parse cleanly (stripping zone) so link-local is blocked and loopback is recognized.
	if ip, ok := parseAIAssistIP("fe80::1%en0"); !ok || !isBlockedAIAssistIP(ip) {
		t.Fatalf("parseAIAssistIP(fe80::1%%en0) = (%v, %v), want blocked IP", ip, ok)
	}
	if ip, ok := parseAIAssistIP("::1%lo0"); !ok || !ip.IsLoopback() {
		t.Fatalf("parseAIAssistIP(::1%%lo0) = (%v, %v), want loopback IP", ip, ok)
	}

	// Non-canonical numeric IPv4 encodings must be rejected.
	for _, h := range []string{"2852039166", "2130706433", "0177.0.0.1", "127.1", "0x7f000001"} {
		if !isNonCanonicalNumericIPv4Host(h) {
			t.Fatalf("expected isNonCanonicalNumericIPv4Host(%q) == true", h)
		}
	}
	for _, okHost := range []string{"api.openai.com", "8.8.8.8", "127.0.0.1"} {
		if isNonCanonicalNumericIPv4Host(okHost) {
			t.Fatalf("unexpected isNonCanonicalNumericIPv4Host(%q) == true", okHost)
		}
	}

	for _, badURL := range []string{
		"http://2852039166/v1",
		"http://0177.0.0.1/v1",
		"http://127.1/v1",
		"http://[fe80::1%25en0]/v1",
	} {
		if err := p.validateAIAssistBaseURL(badURL, "example.com", "en"); err == nil {
			t.Fatalf("validateAIAssistBaseURL(%q) succeeded, want SSRF block", badURL)
		}
	}

	// Under HTTP_PROXY, unresolvable host must fail closed AND validated public IP must be pinned
	// (proxy receives pinned IP literal in request-line with original Host header preserved on the wire).
	var rawWireReq atomic.Value
	proxyLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen fake proxy: %v", err)
	}
	defer proxyLn.Close()
	go func() {
		conn, err := proxyLn.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		buf := make([]byte, 4096)
		n, _ := conn.Read(buf)
		rawWireReq.Store(string(buf[:n]))
		_, _ = conn.Write([]byte("HTTP/1.1 200 OK\r\nContent-Length: 11\r\nConnection: close\r\n\r\n{\"ok\":true}"))
	}()

	fakeProxyURL, err := url.Parse("http://" + proxyLn.Addr().String())
	if err != nil {
		t.Fatalf("parse fakeProxy URL: %v", err)
	}
	guarded := newGuardedAIAssistClient(nil)
	guarded.Transport.(*guardedAIAssistRoundTripper).proxyFunc = http.ProxyURL(fakeProxyURL)

	badReq, _ := http.NewRequest(http.MethodGet, "http://nonexistent.invalid/v1/chat/completions", nil)
	if resp, err := guarded.Do(badReq); err == nil {
		_ = resp.Body.Close()
		t.Fatalf("guarded AI assist client failed open for unresolvable host under HTTP_PROXY")
	}

	// Public IP literal with query string routed through HTTP_PROXY succeeds and pins IP in request-line
	// without duplicating the query string, while preserving Host header.
	pubReq, _ := http.NewRequest(http.MethodGet, "http://1.1.1.1/v1/models?key=123", nil)
	pubReq.Host = "api.example.test"
	resp, err := guarded.Do(pubReq)
	if err != nil {
		t.Fatalf("guarded AI assist client failed on validated public IP via HTTP_PROXY: %v", err)
	}
	_ = resp.Body.Close()
	wire, _ := rawWireReq.Load().(string)
	if !strings.Contains(wire, "GET http://1.1.1.1:80/v1/models?key=123 HTTP/1.1\r\n") || !strings.Contains(wire, "Host: api.example.test\r\n") {
		t.Fatalf("proxied request not pinned cleanly on the wire:\n%s", wire)
	}

	// CallLSModelResponseStream must enforce aiAssistRateGuard.
	_, _ = p.aiAssistPrefs.Update(AIAssistPrefsPatch{
		EngineMode: strPtrForTest("builtin"),
	})
	p.lsModelResponseHook = func(ctx context.Context, prompt string, modelEnum string) (string, error) {
		return "ok", nil
	}
	p.aiAssistRateGuard.mu.Lock()
	p.aiAssistRateGuard.maxPerMin = 1
	p.aiAssistRateGuard.enforceOnHook = true
	p.aiAssistRateGuard.timestamps = nil
	p.aiAssistRateGuard.mu.Unlock()

	if _, _, err := p.CallLSModelResponseStream(context.Background(), "hello", nil, nil); err != nil {
		t.Fatalf("first streaming call should succeed: %v", err)
	}
	if _, _, err := p.CallLSModelResponseStream(context.Background(), "hello 2", nil, nil); err == nil || !strings.Contains(err.Error(), ErrAIAssistRateLimited.Error()) {
		t.Fatalf("second streaming call should hit ErrAIAssistRateLimited, got: %v", err)
	}
}

func TestSwarmFix_TrajectoriesInvalidationRaceNeverReturnsNilEntries(t *testing.T) {
	setupIsolatedProxyHome(t)
	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"trajectorySummaries":{"c1":{"summary":"Hello","status":"CASCADE_RUN_STATUS_IDLE","stepCount":2}}}`))
	})
	port, token := p.ActiveUpstream()

	var wg sync.WaitGroup
	stop := make(chan struct{})
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			select {
			case <-stop:
				return
			default:
				p.invalidateAllTrajectories()
			}
		}
	}()

	for g := 0; g < 4; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 40; i++ {
				entries, idx, err := p.fetchAllTrajectoriesEntriesMaxAge(context.Background(), port, token, 0)
				if err == nil && entries == nil {
					t.Errorf("fetchAllTrajectoriesEntriesMaxAge returned (nil, %v, nil) during concurrent invalidation", idx)
					return
				}
			}
		}()
	}

	time.Sleep(80 * time.Millisecond)
	close(stop)
	wg.Wait()
}

func TestSwarmFix_VoiceWSNilInspectorAndCascadeValidationAndChunked413(t *testing.T) {
	setupIsolatedProxyHome(t)
	p := &Proxy{} // p.insp == nil

	// 1. HandleVoiceWebSocket with nil inspector must not panic.
	req := httptest.NewRequest(http.MethodGet, "/gateway/voice/ws?cascadeId=11111111-2222-3333-4444-555555555555", nil)
	rec := httptest.NewRecorder()
	p.HandleVoiceWebSocket(rec, req)
	if rec.Code == http.StatusOK {
		t.Fatalf("expected non-200 when upstream/inspector unavailable, got %d", rec.Code)
	}

	// 2. isValidCascade and handleFocusSession must reject traversal IDs.
	if isValidCascade("../etc/passwd") {
		t.Fatalf("isValidCascade allowed path traversal ID")
	}
	reqFocus := httptest.NewRequest(http.MethodPost, "/gateway/desktop/focus-session", strings.NewReader(`{"cascadeId":"../etc/passwd"}`))
	recFocus := httptest.NewRecorder()
	p.handleFocusSession(recFocus, reqFocus)
	if recFocus.Code != http.StatusBadRequest {
		t.Fatalf("handleFocusSession status=%d, want 400", recFocus.Code)
	}

	// 3. Chunked (ContentLength == -1) oversized SendUserCascadeMessage body must return 413.
	var sendHits atomic.Int32
	p2 := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/SendUserCascadeMessage") {
			sendHits.Add(1)
		}
		w.WriteHeader(http.StatusOK)
	})
	const sendMaxBody = 50 * 1024 * 1024
	oversized := bytes.Repeat([]byte("A"), sendMaxBody+1024)
	pr, pw := io.Pipe()
	go func() {
		_, _ = pw.Write(oversized)
		_ = pw.Close()
	}()
	reqChunked := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", pr)
	reqChunked.ContentLength = -1
	recChunked := httptest.NewRecorder()
	port2, tok2 := p2.ActiveUpstream()
	p2.handleSendUserCascadeMessage(recChunked, reqChunked, http.NotFoundHandler(), "/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", port2, tok2)
	if recChunked.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("chunked oversized SendUserCascadeMessage status=%d, want 413", recChunked.Code)
	}
	if sendHits.Load() != 0 {
		t.Fatalf("oversized chunked SendUserCascadeMessage reached upstream (%d hits)", sendHits.Load())
	}
}

func TestSwarmFix_MediaEXIFAndGzipDoubleCloseAndDeltaPerf(t *testing.T) {
	// 1. EXIF orientation 6 (90 deg CW) on RGBA image swaps 60x20 -> 20x60 and preserves corner pixel.
	src := image.NewRGBA(image.Rect(0, 0, 60, 20))
	src.SetRGBA(0, 0, color.RGBA{R: 255, G: 10, B: 20, A: 255})
	rotated := applyEXIFOrientation(src, 6)
	if rotated.Bounds().Dx() != 20 || rotated.Bounds().Dy() != 60 {
		t.Fatalf("rotated dims = %dx%d, want 20x60", rotated.Bounds().Dx(), rotated.Bounds().Dy())
	}
	r, g, b, _ := rotated.At(19, 0).RGBA()
	if r>>8 != 255 || g>>8 != 10 || b>>8 != 20 {
		t.Fatalf("rotated top-right pixel = (%d,%d,%d), want (255,10,20)", r>>8, g>>8, b>>8)
	}

	// 2. pooledGzipReadCloser.Close must be idempotent.
	var gzBuf bytes.Buffer
	gw := gzip.NewWriter(&gzBuf)
	_, _ = gw.Write([]byte("hello gzip pool"))
	_ = gw.Close()
	gz, err := GetGzipReader(bytes.NewReader(gzBuf.Bytes()))
	if err != nil {
		t.Fatalf("GetGzipReader: %v", err)
	}
	rc := &pooledGzipReadCloser{gz: gz, body: io.NopCloser(bytes.NewReader(nil))}
	if err := rc.Close(); err != nil {
		t.Fatalf("first Close: %v", err)
	}
	if err := rc.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}

	// 3. Subagent Waiting flag & VoiceChat hashing + cached UTF-16 delta append lengths.
	h1, h2 := newFNV64(), newFNV64()
	hashSubagentItem(&h1, &SubagentItem{ConversationID: "sa1", Status: "running", Waiting: false})
	hashSubagentItem(&h2, &SubagentItem{ConversationID: "sa1", Status: "running", Waiting: true})
	if h1 == h2 {
		t.Fatalf("hashSubagentItem ignored Waiting flag")
	}

	hv1, hv2 := newFNV64(), newFNV64()
	hashVoiceChatItem(&hv1, &VoiceChatItem{StartedAt: "2026-01-01T00:00:00Z", Summary: "hi"})
	hashVoiceChatItem(&hv2, &VoiceChatItem{StartedAt: "2026-01-01T00:00:00Z", Summary: "updated"})
	if hv1 == hv2 {
		t.Fatalf("hashVoiceChatItem produced identical hash for changed voice chat")
	}

	baseText := strings.Repeat("Hello 😀 ", 25) // > delta2MinBaseBytes with surrogate-pair emojis
	ds := &streamDeltaState{deltaVersion: 2}
	p1 := &StreamUpdatePayload{
		Messages: []CascadeMessageItem{{ID: "m1", Type: "agent", Text: baseText}},
	}
	ds.apply(p1)
	p2 := &StreamUpdatePayload{
		Messages: []CascadeMessageItem{{ID: "m1", Type: "agent", Text: baseText + " world 🚀"}},
	}
	ds.apply(p2)
	if !p2.Delta || len(p2.Messages) != 1 || p2.Messages[0].TextBaseLen == nil {
		t.Fatalf("expected delta=2 TextAppend frame, got delta=%v msgs=%+v", p2.Delta, p2.Messages)
	}
	wantLen := utf16Len(baseText)
	if *p2.Messages[0].TextBaseLen != wantLen || p2.Messages[0].TextAppend != " world 🚀" {
		t.Fatalf("delta=2 append mismatch: TextBaseLen=%d (want %d), TextAppend=%q", *p2.Messages[0].TextBaseLen, wantLen, p2.Messages[0].TextAppend)
	}
	// Third tick verifies cached incremental UTF-16 length (bl + utf16Len(app)) matches full utf16Len.
	p3 := &StreamUpdatePayload{
		Messages: []CascadeMessageItem{{ID: "m1", Type: "agent", Text: baseText + " world 🚀!"}},
	}
	ds.apply(p3)
	wantLen2 := utf16Len(baseText + " world 🚀")
	if !p3.Delta || len(p3.Messages) != 1 || p3.Messages[0].TextBaseLen == nil || *p3.Messages[0].TextBaseLen != wantLen2 || p3.Messages[0].TextAppend != "!" {
		t.Fatalf("second delta=2 append mismatch: got %+v, want TextBaseLen=%d", p3.Messages, wantLen2)
	}
}

func TestSwarmFix_AdminControlsCachePoisoningAndRemotePluginsEnforced(t *testing.T) {
	setupIsolatedProxyHome(t)

	var mode atomic.Int32 // 0 = PluginsDisabled:true, 1 = HTTP 500
	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/FetchAdminControls") {
			if mode.Load() == 1 {
				http.Error(w, "temporary upstream failure", http.StatusInternalServerError)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"adminControlsApplicable":true,"pluginControls":{"pluginsDisabled":true}}`))
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{}`))
	})
	t.Cleanup(func() { invalidateAdminControlsCache(p) })

	// 1. Initial fetch loads PluginsDisabled=true.
	snap1 := p.fetchAdminControls(context.Background())
	if !snap1.Applicable || !snap1.PluginsDisabled {
		t.Fatalf("initial fetchAdminControls = %+v, want Applicable=true PluginsDisabled=true", snap1)
	}

	// Expire cache TTL and return HTTP 500; prior enforced snapshot MUST be preserved (no fail-open poison).
	adminControlsMu.Lock()
	entry := adminControlsCache[p]
	entry.fetchedAt = time.Now().Add(-2 * adminControlsCacheTTL)
	adminControlsCache[p] = entry
	adminControlsMu.Unlock()
	mode.Store(1)

	snap2 := p.fetchAdminControls(context.Background())
	if !snap2.Applicable || !snap2.PluginsDisabled {
		t.Fatalf("transient 500 poisoned adminControlsCache to fail-open: %+v", snap2)
	}

	// 2. HandleRemotePlugins POST must return 403 when PluginsDisabled=true.
	req := httptest.NewRequest(http.MethodPost, "/gateway/plugins/remote", strings.NewReader(`{"action":"set_default","pluginId":"p1"}`))
	rec := httptest.NewRecorder()
	p.HandleRemotePlugins(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("HandleRemotePlugins POST status=%d, want 403", rec.Code)
	}

	// 3. Fresh proxy experiencing initial transient 500 must NOT cache the failure.
	mode2 := atomic.Int32{}
	mode2.Store(1)
	pFresh := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		if mode2.Load() == 1 {
			http.Error(w, "boom", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"adminControlsApplicable":true,"pluginControls":{"pluginsDisabled":true}}`))
	})
	t.Cleanup(func() { invalidateAdminControlsCache(pFresh) })

	_ = pFresh.fetchAdminControls(context.Background())
	mode2.Store(0)
	snapRecovered := pFresh.fetchAdminControls(context.Background())
	if !snapRecovered.Applicable || !snapRecovered.PluginsDisabled {
		t.Fatalf("transient initial 500 was cached; recovered fetch returned %+v", snapRecovered)
	}
}

func TestSwarmFix_AutomationsHardening(t *testing.T) {
	home := setupIsolatedProxyHome(t)

	for _, bad := range []string{
		"", ".", "..", ".hidden", "trailing.", "a..b",
		"a/b", `a\b`, "foo:bar", "bad\nid", "bad\x00id", "bad\rid",
		" bad", "bad ", "schedule 保活", "schedule\u00a0保活", "schedule\u3000保活",
		"schedule-\u202e保活", "schedule-\u200b保活", "schedule-\u2066保活",
		"schedule／保活", "schedule＼保活", "schedule．保活",
		"\u0301leading", string([]byte{0xff, 0xfe}),
		"CON", "nul.json", "com1",
		strings.Repeat("a", 129),
		strings.Repeat("保", 86), // 258 UTF-8 bytes > 255
	} {
		if isSafeSidecarID(bad) {
			t.Fatalf("isSafeSidecarID(%q) = true, want false", bad)
		}
	}
	for _, good := range []string{
		"daily-digest_v1.2",
		"schedule-保活",
		"每日简报",
		"schedule-日報_v2",
		"schedule-알림",
		"cafe\u0301-job",
		"タスク-カ\u3099",
	} {
		if !isSafeSidecarID(good) {
			t.Fatalf("isSafeSidecarID(%q) = false, want true", good)
		}
	}

	// Log filename validator must stay strictly ASCII-only and never inherit Unicode relaxation.
	for _, goodLog := range []string{"sidecar.log", "sidecar.log.1", "stderr_2026-12-24.log"} {
		if !isSafeLogFilename(goodLog) {
			t.Fatalf("isSafeLogFilename(%q) = false, want true", goodLog)
		}
	}
	for _, badLog := range []string{
		"", ".", "..", ".env", "trailing.", "../sidecar.log", "a/b.log",
		"保活.log", "sidecar\x00.log", "sidecar\n.log", "CON.log", strings.Repeat("a", 129),
	} {
		if isSafeLogFilename(badLog) {
			t.Fatalf("isSafeLogFilename(%q) = true, want false", badLog)
		}
	}

	var upstreamHits atomic.Int32
	var lastManagedSID atomic.Value
	var upstreamFail400 atomic.Bool
	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		upstreamHits.Add(1)
		var body map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if sid, ok := body["sidecarId"].(string); ok {
			lastManagedSID.Store(sid)
		}
		if upstreamFail400.Load() {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"code":"invalid_argument","message":"upstream rejected sidecar"}`))
			return
		}
		w.WriteHeader(http.StatusOK)
	})
	for _, badAction := range []string{"SIDECAR_ACTION_DELETE", "destroy"} {
		req := httptest.NewRequest(http.MethodPost, "/gateway/automations/manage",
			strings.NewReader(fmt.Sprintf(`{"sidecarId":"daily-digest","action":%q}`, badAction)))
		rec := httptest.NewRecorder()
		p.HandleManageAutomation(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("HandleManageAutomation(%q) status=%d, want 400", badAction, rec.Code)
		}
		if got := rec.Header().Get(HeaderMgyError); got != "unsupported_action" {
			t.Fatalf("HandleManageAutomation(%q) X-Mgy-Error=%q, want unsupported_action", badAction, got)
		}
	}
	if upstreamHits.Load() != 0 {
		t.Fatalf("unknown automation actions reached upstream (%d hits)", upstreamHits.Load())
	}

	// Gateway-local invalid sidecarId returns 400 with structured code + X-Mgy-Error header.
	reqBadSID := httptest.NewRequest(http.MethodPost, "/gateway/automations/manage",
		strings.NewReader(`{"sidecarId":"../escape","action":"run_now"}`))
	recBadSID := httptest.NewRecorder()
	p.HandleManageAutomation(recBadSID, reqBadSID)
	if recBadSID.Code != http.StatusBadRequest || recBadSID.Header().Get(HeaderMgyError) != "invalid_sidecar_id" {
		t.Fatalf("invalid sidecarId got status=%d header=%q body=%s, want 400 invalid_sidecar_id",
			recBadSID.Code, recBadSID.Header().Get(HeaderMgyError), recBadSID.Body.String())
	}

	// Chinese sidecarId (e.g. "schedule-保活") succeeds on HandleManageAutomation -> upstream.
	reqCN := httptest.NewRequest(http.MethodPost, "/gateway/automations/manage",
		strings.NewReader(`{"sidecarId":"schedule-保活","action":"run_now"}`))
	recCN := httptest.NewRecorder()
	p.HandleManageAutomation(recCN, reqCN)
	if recCN.Code != http.StatusOK {
		t.Fatalf("HandleManageAutomation Chinese sidecarId status=%d body=%s, want 200", recCN.Code, recCN.Body.String())
	}
	if got, _ := lastManagedSID.Load().(string); got != "schedule-保活" {
		t.Fatalf("upstream received sidecarId=%q, want schedule-保活", got)
	}

	// Actual upstream 400 carries upstream_invalid_argument header to distinguish from gateway validation.
	upstreamFail400.Store(true)
	reqUp400 := httptest.NewRequest(http.MethodPost, "/gateway/automations/manage",
		strings.NewReader(`{"sidecarId":"schedule-保活","action":"run_now"}`))
	recUp400 := httptest.NewRecorder()
	p.HandleManageAutomation(recUp400, reqUp400)
	upstreamFail400.Store(false)
	if recUp400.Code != http.StatusBadRequest || recUp400.Header().Get(HeaderMgyError) != ErrCodeUpstreamInvalidArg {
		t.Fatalf("upstream 400 got status=%d header=%q body=%s, want 400 %s",
			recUp400.Code, recUp400.Header().Get(HeaderMgyError), recUp400.Body.String(), ErrCodeUpstreamInvalidArg)
	}

	// Offline HandleUpdateAutomation must still work when ALLOWED_WORKSPACE_ROOTS is restricted
	// (matching Windows openRegularNoFollowWithValidator containment against sidecars dir),
	// for both ASCII and Chinese sidecar IDs.
	t.Setenv("ALLOWED_WORKSPACE_ROOTS", filepath.Join(t.TempDir(), "unrelated-workspace"))
	for _, sid := range []string{"legit-job", "schedule-保活"} {
		legitDir := filepath.Join(home, ".gemini", "config", "sidecars", sid)
		if err := os.MkdirAll(legitDir, 0o700); err != nil {
			t.Fatalf("mkdir %s: %v", sid, err)
		}
		legitPath := filepath.Join(legitDir, "sidecar.json")
		if err := os.WriteFile(legitPath, []byte(`{"builtin":"schedule","args":["schedule","0 * * * *","--","hello"]}`), 0o600); err != nil {
			t.Fatalf("write %s sidecar.json: %v", sid, err)
		}
	}
	pOffline := &Proxy{}
	for _, sid := range []string{"legit-job", "schedule-保活"} {
		reqLegit := httptest.NewRequest(http.MethodPost, "/gateway/automations/update",
			strings.NewReader(fmt.Sprintf(`{"sidecarId":%q,"cron":"30 * * * *","prompt":"updated"}`, sid)))
		recLegit := httptest.NewRecorder()
		pOffline.HandleUpdateAutomation(recLegit, reqLegit)
		if recLegit.Code != http.StatusOK {
			t.Fatalf("HandleUpdateAutomation %q status=%d body=%s, want 200", sid, recLegit.Code, recLegit.Body.String())
		}
	}

	// HandleGetAutomationLogs allows Chinese sidecarId with ASCII log file, rejects non-ASCII log file.
	cnLogsDir := filepath.Join(home, ".gemini", "antigravity", "sidecar_data", "schedule-保活", "logs")
	if err := os.MkdirAll(cnLogsDir, 0o700); err != nil {
		t.Fatalf("mkdir cnLogsDir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(cnLogsDir, "sidecar.log"), []byte("ok-line\n"), 0o600); err != nil {
		t.Fatalf("write sidecar.log: %v", err)
	}
	recLogOK := httptest.NewRecorder()
	pOffline.HandleGetAutomationLogs(recLogOK, httptest.NewRequest(http.MethodGet,
		"/gateway/automations/logs?sidecarId="+url.QueryEscape("schedule-保活")+"&file=sidecar.log", nil))
	if recLogOK.Code != http.StatusOK || !strings.Contains(recLogOK.Body.String(), "ok-line") {
		t.Fatalf("HandleGetAutomationLogs Chinese sidecarId status=%d body=%s", recLogOK.Code, recLogOK.Body.String())
	}
	recLogBadFile := httptest.NewRecorder()
	pOffline.HandleGetAutomationLogs(recLogBadFile, httptest.NewRequest(http.MethodGet,
		"/gateway/automations/logs?sidecarId="+url.QueryEscape("schedule-保活")+"&file="+url.QueryEscape("保活.log"), nil))
	if recLogBadFile.Code != http.StatusBadRequest || recLogBadFile.Header().Get(HeaderMgyError) != "invalid_log_filename" {
		t.Fatalf("HandleGetAutomationLogs non-ASCII filename status=%d header=%q, want 400 invalid_log_filename",
			recLogBadFile.Code, recLogBadFile.Header().Get(HeaderMgyError))
	}

	// projects_sources inspectSidecarAutomationByID recognizes Chinese sidecarId on disk.
	configDir := filepath.Join(home, ".gemini", "config")
	if isAuto, stamp, _ := inspectSidecarAutomationByID(configDir, "schedule-保活"); !isAuto || stamp == nil || !stamp.exists {
		t.Fatalf("inspectSidecarAutomationByID(schedule-保活) = (%v, %+v), want existing automation", isAuto, stamp)
	}

	// Symlinked sidecar.json must be rejected with 403 in HandleUpdateAutomation and skipped in readLocalSidecars.
	outside := filepath.Join(t.TempDir(), "outside.json")
	_ = os.WriteFile(outside, []byte(`{"builtin":"schedule","args":["schedule","* * * * *","--","hi"]}`), 0o600)
	scDir := filepath.Join(home, ".gemini", "config", "sidecars", "sym-job")
	if err := os.MkdirAll(scDir, 0o700); err != nil {
		t.Fatalf("mkdir scDir: %v", err)
	}
	if err := os.Symlink(outside, filepath.Join(scDir, "sidecar.json")); err != nil {
		if runtime.GOOS == "windows" {
			return
		}
		t.Fatalf("symlink sidecar.json: %v", err)
	}
	reqUpd := httptest.NewRequest(http.MethodPost, "/gateway/automations/update",
		strings.NewReader(`{"sidecarId":"sym-job","cron":"0 * * * *","prompt":"updated"}`))
	recUpd := httptest.NewRecorder()
	pOffline.HandleUpdateAutomation(recUpd, reqUpd)
	if recUpd.Code != http.StatusForbidden {
		t.Fatalf("HandleUpdateAutomation on symlinked sidecar.json status=%d, want 403", recUpd.Code)
	}
	localMap := readLocalSidecars()
	if _, leaked := localMap["sym-job"]; leaked {
		t.Fatalf("readLocalSidecars loaded symlinked sidecar.json")
	}
	if _, ok := localMap["legit-job"]; !ok {
		t.Fatalf("readLocalSidecars missed legitimate sidecar.json")
	}
	if _, ok := localMap["schedule-保活"]; !ok {
		t.Fatalf("readLocalSidecars missed Chinese sidecarId schedule-保活")
	}

	// Create/Delete automation with Chinese name & punctuation produces a safe sidecarId and deletes cleanly.
	recCreateCN := httptest.NewRecorder()
	pOffline.HandleAutomationCreateDelete(recCreateCN, httptest.NewRequest(http.MethodPost, "/gateway/automations/create",
		strings.NewReader(`{"name":"保活（早）","cron":"0 8 * * *","prompt":"ping"}`)))
	if recCreateCN.Code != http.StatusOK {
		t.Fatalf("create Chinese automation status=%d body=%s, want 200", recCreateCN.Code, recCreateCN.Body.String())
	}
	var createdResp struct {
		OK        bool   `json:"ok"`
		SidecarID string `json:"sidecarId"`
	}
	_ = json.Unmarshal(recCreateCN.Body.Bytes(), &createdResp)
	if !createdResp.OK || !isSafeSidecarID(createdResp.SidecarID) {
		t.Fatalf("created Chinese automation returned unsafe sidecarId: %+v", createdResp)
	}
	if _, ok := readLocalSidecars()[createdResp.SidecarID]; !ok {
		t.Fatalf("readLocalSidecars missed newly created Chinese sidecar %q", createdResp.SidecarID)
	}
	recDelBad := httptest.NewRecorder()
	pOffline.HandleAutomationCreateDelete(recDelBad, httptest.NewRequest(http.MethodPost, "/gateway/automations/delete",
		strings.NewReader(`{"sidecarId":"../escape"}`)))
	if recDelBad.Code != http.StatusBadRequest || recDelBad.Header().Get(HeaderMgyError) != "invalid_sidecar_id" {
		t.Fatalf("delete invalid sidecarId status=%d header=%q body=%s, want 400 invalid_sidecar_id",
			recDelBad.Code, recDelBad.Header().Get(HeaderMgyError), recDelBad.Body.String())
	}
	recDelCN := httptest.NewRecorder()
	pOffline.HandleAutomationCreateDelete(recDelCN, httptest.NewRequest(http.MethodPost, "/gateway/automations/delete",
		strings.NewReader(fmt.Sprintf(`{"sidecarId":%q}`, createdResp.SidecarID))))
	if recDelCN.Code != http.StatusOK {
		t.Fatalf("delete Chinese sidecar %q status=%d body=%s, want 200", createdResp.SidecarID, recDelCN.Code, recDelCN.Body.String())
	}
}

func TestSwarmFix_QueueModeNilPayloadCapAndJanitor(t *testing.T) {
	setupIsolatedProxyHome(t)

	// 1. cloneRawPayloadMap(nil) must return a non-nil writable map.
	cloned := cloneRawPayloadMap(nil)
	if cloned == nil {
		t.Fatalf("cloneRawPayloadMap(nil) returned nil")
	}
	cloned["k"] = "v"

	// 2. Per-cascade cap at maxManagedQueueItemsPerCascade.
	p := &Proxy{}
	cid := "11111111-2222-3333-4444-555555555555"
	t.Cleanup(func() { ClearManagedQueueStateForCascade(cid) })
	for i := 0; i < maxManagedQueueItemsPerCascade+10; i++ {
		p.EnqueueManagedQueueItem(cid, fmt.Sprintf("cmid-%d", i), "", map[string]interface{}{
			"items": []interface{}{map[string]interface{}{"text": fmt.Sprintf("msg-%d", i)}},
		})
	}
	items := p.GetManagedQueuedMessages(cid)
	if len(items) > maxManagedQueueItemsPerCascade {
		t.Fatalf("managed queue length = %d, want <= %d", len(items), maxManagedQueueItemsPerCascade)
	}

	// 3. SweepManagedQueueMaps prunes expired dispatchBackoff & recentlyDispatchedMap.
	queueCoordMu.Lock()
	dispatchBackoff["expired-cid"] = time.Now().Add(-time.Minute)
	recentlyDispatchedMap["expired-cid"] = []dispatchedQueueMarker{{
		ID:           "m1",
		DispatchedAt: time.Now().Add(-2 * dispatchedQueueMarkerTTL),
	}}
	queueCoordMu.Unlock()
	if pruned := SweepManagedQueueMaps(time.Now()); pruned < 2 {
		t.Fatalf("SweepManagedQueueMaps pruned %d entries, want >= 2", pruned)
	}
}

func TestSwarmFix_DesktopStaticXSSMultiFaviconAndCacheGen(t *testing.T) {
	setupIsolatedProxyHome(t)

	// 1. marshalSafeInlineJSString escapes </script> and $ safely.
	safe := marshalSafeInlineJSString(`tok</script>$&1`)
	if strings.Contains(strings.ToLower(safe), "</script>") {
		t.Fatalf("marshalSafeInlineJSString leaked </script>: %s", safe)
	}

	// 2. Multi-favicon index HTML + crafted token injects multigravityIconsMeta ONCE and never breaks </script>.
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><html lang="en"><head><title>AG</title><link rel="icon" href="/a.ico"><link rel="shortcut icon" href="/b.ico"><script>window.__APP_CONFIG__={"csrfToken":"old","productName":"ag"};</script></head><body></body></html>`))
	}))
	defer upstream.Close()
	u, _ := url.Parse(upstream.URL)
	port, _ := strconv.Atoi(u.Port())

	p := &Proxy{}
	p.mediumClient = upstream.Client()
	p.shortClient = upstream.Client()
	p.SetTestUpstream(port, `evil</script>$&token`)
	ClearDesktopStaticCache()

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	p.HandleDesktopIndex(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("ServeDesktopIndex status=%d body=%s", rec.Code, rec.Body.String())
	}
	html := rec.Body.String()
	if strings.Count(html, `id="mgy-system-fonts-css"`) != 1 {
		t.Fatalf("expected multigravityIconsMeta injected exactly once, got %d", strings.Count(html, `id="mgy-system-fonts-css"`))
	}
	if strings.Contains(html, `evil</script>`) {
		t.Fatalf("token </script> was not escaped in desktop index HTML")
	}
	if !strings.Contains(html, `evil\u003c/script\u003e$\u0026token`) {
		t.Fatalf("expected JSON-escaped literal token in desktop index HTML")
	}

	// 3. Cache generation prevents stale in-flight write after ClearDesktopStaticCache.
	ClearDesktopStaticCache()
	staleGen := desktopStaticCacheGen.Load()
	ClearDesktopStaticCache()
	putDesktopStaticCacheIfGen("/stale.js", &desktopStaticCacheItem{contentType: "application/javascript"}, staleGen)
	desktopStaticCacheMu.RLock()
	_, found := desktopStaticCache["/stale.js"]
	desktopStaticCacheMu.RUnlock()
	if found {
		t.Fatalf("stale in-flight putDesktopStaticCacheIfGen repopulated cache after ClearDesktopStaticCache")
	}
}

func TestSwarmFix_DraftsIgnoreClientGatewayPathAndWeChatAndGitPRCaps(t *testing.T) {
	home := setupIsolatedProxyHome(t)

	// 1. sanitizeDraftAttachments must ignore attacker-supplied GatewayPath.
	san := sanitizeDraftAttachments([]DraftAttachment{
		{
			AttachmentID: "aabbccdd11223344",
			Filename:     "note.txt",
			MimeType:     "text/plain",
			Kind:         "file",
			SizeBytes:    12,
			GatewayPath:  "/etc/passwd",
		},
	})
	if len(san) != 1 || san[0].GatewayPath != "" {
		t.Fatalf("sanitizeDraftAttachments trusted client GatewayPath: %+v", san)
	}

	// 2. SweepVoiceChatsCache prunes expired maps.
	defaultVoiceChatsCache.mu.Lock()
	defaultVoiceChatsCache.recentUntil["old-voice-cid"] = time.Now().Add(-time.Minute)
	defaultVoiceChatsCache.storageDisabledUntil[59999] = time.Now().Add(-time.Minute)
	defaultVoiceChatsCache.mu.Unlock()
	if pruned := SweepVoiceChatsCache(time.Now()); pruned < 2 {
		t.Fatalf("SweepVoiceChatsCache pruned %d entries, want >= 2", pruned)
	}

	// 3. ParseWeChatZipFile rejects ZIP with > maxWeChatZipEntries.
	zipPath := filepath.Join(t.TempDir(), "many-entries.zip")
	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatalf("create zip: %v", err)
	}
	zw := zip.NewWriter(f)
	for i := 0; i < maxWeChatZipEntries+5; i++ {
		w, err := zw.Create(fmt.Sprintf("f_%05d.txt", i))
		if err != nil {
			t.Fatalf("zip create: %v", err)
		}
		_, _ = w.Write(nil)
	}
	_ = zw.Close()
	_ = f.Close()
	if _, err := ParseWeChatZipFile(zipPath); err == nil {
		t.Fatalf("ParseWeChatZipFile accepted ZIP with %d entries (limit %d)", maxWeChatZipEntries+5, maxWeChatZipEntries)
	}

	// 4. gitPRRefCache real cap eviction via storeGitPRRefCacheLocked.
	gitPRRefCacheMu.Lock()
	origPRCache := gitPRRefCache
	gitPRRefCache = make(map[string]gitPRRefCacheEntry, 270)
	nowPR := time.Now()
	for i := 0; i < 260; i++ {
		gitPRRefCache[fmt.Sprintf("org/repo-%d#1", i)] = gitPRRefCacheEntry{fetchedAt: nowPR}
	}
	newRef := GitHubPullRequestRef{Owner: "org", Repo: "fresh", Number: 99}
	newKey := prRefCacheKey(newRef)
	storeGitPRRefCacheLocked([]GitHubPullRequestRef{newRef}, map[string]GitPullRequestItem{
		newKey: {Number: 99, Title: "Fresh PR"},
	}, nowPR)
	afterLen := len(gitPRRefCache)
	gotNew, hasNew := gitPRRefCache[newKey]
	gitPRRefCache = origPRCache
	gitPRRefCacheMu.Unlock()
	if afterLen > 129 || !hasNew || gotNew.item.Title != "Fresh PR" {
		t.Fatalf("storeGitPRRefCacheLocked failed to evict/store: len=%d hasNew=%v item=%+v", afterLen, hasNew, gotNew.item)
	}

	// 5. projects_clone active-job cap (429) and retained-job hard cap eviction.
	pClone := &Proxy{
		cloneJobs:          make(map[string]*cloneRepoJob),
		activeCloneTargets: make(map[string]string),
	}
	for i := 0; i < maxActiveCloneJobs; i++ {
		id := fmt.Sprintf("active-%d", i)
		pClone.cloneJobs[id] = &cloneRepoJob{id: id, status: "cloning", createdAt: time.Now()}
	}
	cloneParent := filepath.Join(home, "clones")
	if err := os.MkdirAll(cloneParent, 0o700); err != nil {
		t.Fatalf("mkdir cloneParent: %v", err)
	}
	cloneReq := httptest.NewRequest(http.MethodPost, "/gateway/projects/clone",
		strings.NewReader(`{"repoUrl":"https://github.com/octocat/Hello-World","parentDir":`+strconv.Quote(cloneParent)+`}`))
	cloneRec := httptest.NewRecorder()
	pClone.HandleCloneGitHubRepo(cloneRec, cloneReq)
	if cloneRec.Code != http.StatusTooManyRequests {
		t.Fatalf("HandleCloneGitHubRepo with %d active jobs status=%d, want 429", maxActiveCloneJobs, cloneRec.Code)
	}

	pRetain := &Proxy{cloneJobs: make(map[string]*cloneRepoJob)}
	baseFin := time.Now().Add(-time.Minute)
	for i := 0; i < maxRetainedCloneJobs+10; i++ {
		id := fmt.Sprintf("done-%03d", i)
		pRetain.cloneJobs[id] = &cloneRepoJob{
			id:         id,
			status:     "done",
			finishedAt: baseFin.Add(time.Duration(i) * time.Millisecond),
		}
	}
	pRetain.pruneExpiredCloneJobsLocked(time.Now())
	if len(pRetain.cloneJobs) >= maxRetainedCloneJobs {
		t.Fatalf("pruneExpiredCloneJobsLocked retained %d jobs, want < %d", len(pRetain.cloneJobs), maxRetainedCloneJobs)
	}
	if _, ok := pRetain.cloneJobs[fmt.Sprintf("done-%03d", maxRetainedCloneJobs+9)]; !ok {
		t.Fatalf("pruneExpiredCloneJobsLocked evicted newest completed job instead of oldest")
	}
}

func TestSwarmFix_ReactiveHubForceRestartOnCoalescedDisconnectSamePort(t *testing.T) {
	setupIsolatedProxyHome(t)
	p := &Proxy{}

	// Attach a live summariesHub stream on port 41234 and verify:
	// (a) forceRestart=false with same port keeps existing cancel intact,
	// (b) forceRestart=true (or coalesced disconnect->same-port reconnect) cancels old stream and bumps runGen.
	origCtx, origCancel := context.WithCancel(context.Background())
	defer origCancel()
	p.summariesHub.mu.Lock()
	p.summariesHub.port = 41234
	p.summariesHub.cancel = origCancel
	p.summariesHub.runGen = 1
	p.summariesHub.mu.Unlock()

	p.summariesHub.OnUpstreamChanged(p, 41234, false)
	if origCtx.Err() != nil {
		t.Fatalf("OnUpstreamChanged(samePort, forceRestart=false) unexpectedly cancelled active stream")
	}

	// Simulate coalesced disconnect (port=0) immediately superseded by same-port reconnect (port=41234)
	// while hubTransitionMu is held so the disconnect goroutine gets skipped by generation check.
	p.hubTransitionMu.Lock()
	p.scheduleUpstreamHubTransition(0, false, true)
	p.scheduleUpstreamHubTransition(41234, false, false)
	p.hubTransitionMu.Unlock()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if origCtx.Err() != nil {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if origCtx.Err() == nil {
		t.Fatalf("coalesced disconnect->same-port reconnect failed to cancel old-token reactive stream")
	}
	p.summariesHub.mu.Lock()
	genAfter := p.summariesHub.runGen
	p.summariesHub.mu.Unlock()
	if genAfter <= 1 {
		t.Fatalf("expected summariesHub runGen > 1 after forced restart, got %d", genAfter)
	}
}

func TestSwarmFix_BtwPluralCascadeIDsAndSiblingPreservation(t *testing.T) {
	setupIsolatedProxyHome(t)
	parentID := "11111111-2222-3333-4444-555555555555"
	desktopSiblingID := "22222222-2222-3333-4444-555555555555"
	newSideID := "33333333-2222-3333-4444-555555555555"

	annCh := make(chan map[string]interface{}, 2)
	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			_, _ = w.Write([]byte(fmt.Sprintf(`{"trajectorySummaries":{%q:{"summary":"Parent","status":"CASCADE_RUN_STATUS_IDLE","annotations":{"sideQuestionCascadeIds":[%q],"sideQuestionTitles":{%q:"Desktop Sibling"}}},%q:{"summary":"Desktop Sibling","status":"CASCADE_RUN_STATUS_IDLE","stepCount":3}}}`,
				parentID, desktopSiblingID, desktopSiblingID, desktopSiblingID)))
		case strings.HasSuffix(r.URL.Path, "/UpdateConversationAnnotations"):
			var body map[string]interface{}
			_ = json.NewDecoder(r.Body).Decode(&body)
			select {
			case annCh <- body:
			default:
			}
			_, _ = w.Write([]byte(`{}`))
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	})

	// 1. sideQuestionLiveSignature reads parent + active side question without full-map unmarshal.
	sig := p.sideQuestionLiveSignature(parentID)
	if !strings.Contains(sig, desktopSiblingID+":CASCADE_RUN_STATUS_IDLE:3:Desktop Sibling;") {
		t.Fatalf("unexpected sideQuestionLiveSignature: %q", sig)
	}

	// 2. collectMergedParentSideQuestions preserves desktop-created sibling alongside new side question.
	ids, titles := p.collectMergedParentSideQuestions(context.Background(), parentID, "", &BtwSideQuestionEntry{
		CascadeID: newSideID,
		Title:     "Mobile Side Q",
	})
	if len(ids) != 2 || titles[desktopSiblingID] != "Desktop Sibling" || titles[newSideID] != "Mobile Side Q" {
		t.Fatalf("merged side questions lost sibling: ids=%v titles=%v", ids, titles)
	}

	// 3. notifySideQuestionDeleted sends plural "cascadeIds" array and preserves sibling.
	defaultBtwTracker.record(BtwSideQuestionEntry{
		CascadeID:       newSideID,
		ParentCascadeID: parentID,
		Title:           "Mobile Side Q",
	})
	p.notifySideQuestionDeleted(newSideID)
	select {
	case ann := <-annCh:
		if _, hasSingular := ann["cascadeId"]; hasSingular {
			t.Fatalf("UpdateConversationAnnotations sent legacy singular cascadeId: %+v", ann)
		}
		cids, ok := ann["cascadeIds"].([]interface{})
		if !ok || len(cids) != 1 || cids[0] != parentID {
			t.Fatalf("UpdateConversationAnnotations cascadeIds = %+v, want [%q]", ann["cascadeIds"], parentID)
		}
		aMap, _ := ann["annotations"].(map[string]interface{})
		keepIDs, _ := aMap["sideQuestionCascadeIds"].([]interface{})
		if len(keepIDs) != 1 || keepIDs[0] != desktopSiblingID {
			t.Fatalf("notifySideQuestionDeleted clobbered desktop sibling: %+v", keepIDs)
		}
	case <-time.After(3 * time.Second):
		t.Fatalf("timed out waiting for UpdateConversationAnnotations from notifySideQuestionDeleted")
	}
}

func TestSwarmFix_LiveTextFocusDebounceGenAndConcurrentFlush(t *testing.T) {
	setupIsolatedProxyHome(t)
	origDebounce := liveTextFocusDebounce
	liveTextFocusDebounce = 25 * time.Millisecond
	t.Cleanup(func() { liveTextFocusDebounce = origDebounce })

	p := &Proxy{}
	_, _ = p.aiAssistPrefs.Update(AIAssistPrefsPatch{
		FocusTranslateEnabled: boolPtrForTest(true),
		TitleTranslateLang:    strPtrForTest("zh"),
	})
	var seenMu sync.Mutex
	var seenPrompts []string
	p.lsModelResponseHook = func(ctx context.Context, prompt string, modelEnum string) (string, error) {
		seenMu.Lock()
		seenPrompts = append(seenPrompts, prompt)
		seenMu.Unlock()
		return "翻译结果", nil
	}

	cid := "44444444-2222-3333-4444-555555555555"
	p.scheduleFocusTranslationDebounced(cid, "First ephemeral focus phrase", "zh", "Chinese")
	time.Sleep(5 * time.Millisecond)
	p.scheduleFocusTranslationDebounced(cid, "Second final focus phrase", "zh", "Chinese")
	time.Sleep(80 * time.Millisecond)

	seenMu.Lock()
	promptsCopy := append([]string(nil), seenPrompts...)
	seenMu.Unlock()
	for _, pr := range promptsCopy {
		if strings.Contains(pr, "First ephemeral focus phrase") {
			t.Fatalf("stale focus debounce timer fired superseded phrase: %q", pr)
		}
	}

	// Concurrent flushToDisk under -race must serialize atomically without tmp-file races.
	var wg sync.WaitGroup
	for g := 0; g < 6; g++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for i := 0; i < 10; i++ {
				p.liveTextTranslator.mu.Lock()
				p.liveTextTranslator.putLocked(fmt.Sprintf("k-%d-%d", id, i), "v")
				p.liveTextTranslator.mu.Unlock()
				p.liveTextTranslator.flushToDisk()

				p.stepDetailTranslator.mu.Lock()
				p.stepDetailTranslator.ensureLoadedLocked()
				p.stepDetailTranslator.cache[fmt.Sprintf("s-%d-%d", id, i)] = liveTextCacheEntry{Translated: "v", UpdatedAt: time.Now().UTC().Format(time.RFC3339)}
				p.stepDetailTranslator.dirty = true
				p.stepDetailTranslator.mu.Unlock()
				p.stepDetailTranslator.flushToDisk()
			}
		}(g)
	}
	wg.Wait()
}

func boolPtrForTest(v bool) *bool    { return &v }
func strPtrForTest(v string) *string { return &v }

func TestSwarmFix_DesktopPowerToolsClipboardBridgeSecurityBehavior(t *testing.T) {
	// Behavioral JS check via Node: verifies CSP nonce attribute breakout is blocked,
	// per-frame bridge token + userActivation guard are enforced, AND iframe-side
	// bridgeWriteText preserves legitimate HTTP/LAN syncOk & HTTPS native copy flows.
	nodePath, err := exec.LookPath("node")
	if err != nil {
		// Still verify critical security guards statically if node is absent in minimal CI.
		for _, needle := range []string{
			"SAFE_CSP_NONCE_RE",
			"srcdocBridgeTokens",
			"navigator.userActivation",
			"alreadyCopied",
			"toastOnly",
		} {
			if !strings.Contains(desktopPowerToolsScriptRaw, needle) {
				t.Fatalf("desktop_power_tools.js missing %q", needle)
			}
		}
		return
	}

	// Extract the clipboard bridge snippet directly from embedded desktopPowerToolsScriptRaw.
	startIdx := strings.Index(desktopPowerToolsScriptRaw, "function generateClipboardBridgeToken()")
	endIdx := strings.Index(desktopPowerToolsScriptRaw, "// ---- Shared Utilities ----")
	if startIdx < 0 || endIdx <= startIdx {
		t.Fatalf("failed to locate clipboard bridge section in desktop_power_tools.js")
	}
	snippet := desktopPowerToolsScriptRaw[startIdx:endIdx]

	harness := `
const vm = require("vm");
const bridgeListeners = [];
let copiedToClipboard = [];
let parentExecCopyCalls = 0;
let toastCount = 0;
const fakeFrames = [];

globalThis.window = {
  isSecureContext: true,
  addEventListener(type, fn) { if (type === "message") bridgeListeners.push(fn); }
};
Object.defineProperty(globalThis, "navigator", {
  configurable: true,
  writable: true,
  value: {
    userActivation: { isActive: false },
    clipboard: {
      async writeText(txt) { copiedToClipboard.push(txt); }
    }
  }
});
globalThis.document = {
  body: null,
  execCommand(cmd) { if (cmd === "copy") parentExecCopyCalls++; return false; },
  querySelectorAll(sel) { return sel === "iframe" ? fakeFrames : []; }
};
class FakeElement {
  constructor(tag) {
    this.tagName = tag;
    this.isConnected = true;
    this._attrs = new Map();
    this.contentWindow = {
      _msgListeners: [],
      addEventListener(type, fn) { if (type === "message") this._msgListeners.push(fn); },
      postMessage(data) {
        for (const fn of this._msgListeners) fn({ source: globalThis.window, data });
      }
    };
  }
  getAttribute(k) { return this._attrs.get(k.toLowerCase()) || null; }
  hasAttribute(k) { return this._attrs.has(k.toLowerCase()); }
  setAttribute(k, v) { this._attrs.set(k.toLowerCase(), String(v)); }
}
globalThis.Element = FakeElement;
globalThis.HTMLIFrameElement = class FakeIframe extends FakeElement {
  constructor() { super("IFRAME"); }
  get srcdoc() { return this._srcdoc || ""; }
  set srcdoc(v) { this._srcdoc = v; this._attrs.set("srcdoc", String(v)); }
};
function ensureStyles() {}
function esc(s) { return String(s); }
const ICONS = { checkCircle: "" };
const T = { copiedToast: "Copied" };
const IS_RTL = false;

` + snippet + `
// Spy on showCompactCopyToast by intercepting document.body toast container creation
showCompactCopyToast = function() { toastCount++; };

// 1. Malicious CSP nonce attribute breakout must NOT inject bridge script.
const evilHtml = '<meta http-equiv="Content-Security-Policy" content="script-src \'nonce-abc\" onload=\"alert(1)\'"><html><body>hi</body></html>';
const outEvil = injectClipboardBridgeIntoSrcdoc(evilHtml, "tok1");
if (outEvil !== evilHtml) {
  throw new Error("CSP nonce breakout was not rejected: " + outEvil);
}

// 2. Valid base64 CSP nonce injects bridge with per-frame token.
const okHtml = '<meta http-equiv="Content-Security-Policy" content="script-src \'nonce-Abc123+/=\'"><html><body>hi</body></html>';
const frame1 = new HTMLIFrameElement();
frame1.setAttribute("srcdoc", okHtml);
fakeFrames.push(frame1);
const injected = frame1.getAttribute("srcdoc");
if (!injected.includes('nonce="Abc123+/="') || !injected.includes('id="mgy-iframe-clipboard-bridge"')) {
  throw new Error("valid nonce srcdoc did not inject bridge");
}
const tokMatch = injected.match(/var bridgeToken = "([^"]+)"/);
if (!tokMatch) throw new Error("bridgeToken not injected");
const validToken = tokMatch[1];

const extFrame = new HTMLIFrameElement();
extFrame.setAttribute("src", "https://evil.example");
fakeFrames.push(extFrame);

function extractInjectedScript(html) {
  const m = html.match(/<script id="mgy-iframe-clipboard-bridge"[^>]*>([\s\S]*?)<\/script>/);
  if (!m) throw new Error("missing injected bridge script");
  return m[1];
}

(async () => {
  const handler = bridgeListeners[0];
  if (!handler) throw new Error("message listener not registered");

  // 3. External non-srcdoc iframe rejected even with active gesture.
  navigator.userActivation.isActive = true;
  await handler({ source: extFrame.contentWindow, data: { type: "mgy:clipboard-write", id: "1", token: validToken, text: "steal" }, stopImmediatePropagation() {} });
  if (copiedToClipboard.length !== 0) throw new Error("external iframe bypassed srcdoc check");

  // 4. Forged/missing token from srcdoc iframe rejected.
  await handler({ source: frame1.contentWindow, data: { type: "mgy:clipboard-write", id: "2", token: "wrong", text: "steal" }, stopImmediatePropagation() {} });
  if (copiedToClipboard.length !== 0) throw new Error("wrong token bypassed clipboard bridge");

  // 5. Valid token WITHOUT userActivation rejected (both text and toastOnly).
  navigator.userActivation.isActive = false;
  await handler({ source: frame1.contentWindow, data: { type: "mgy:clipboard-write", id: "3", token: validToken, text: "silent" }, stopImmediatePropagation() {} });
  await handler({ source: frame1.contentWindow, data: { type: "mgy:clipboard-write", id: "3b", token: validToken, toastOnly: true }, stopImmediatePropagation() {} });
  if (copiedToClipboard.length !== 0 || toastCount !== 0) throw new Error("missing userActivation bypassed clipboard bridge");

  // 6. Valid token WITH userActivation succeeds.
  navigator.userActivation.isActive = true;
  await handler({ source: frame1.contentWindow, data: { type: "mgy:clipboard-write", id: "4", token: validToken, text: "legit-copy" }, stopImmediatePropagation() {} });
  if (copiedToClipboard.length !== 1 || copiedToClipboard[0] !== "legit-copy" || toastCount !== 1) {
    throw new Error("legitimate copy failed: " + JSON.stringify({ copiedToClipboard, toastCount }));
  }

  // 7. Iframe-side round-trip (A): HTTP/LAN execCopySync succeeds while parent declines -> promise STILL resolves!
  const frameSync = new HTMLIFrameElement();
  frameSync.setAttribute("srcdoc", "<html><body>sync</body></html>");
  fakeFrames.push(frameSync);
  const syncBody = extractInjectedScript(frameSync.getAttribute("srcdoc"));
  navigator.userActivation.isActive = false; // parent declines
  const syncSandbox = {
    setTimeout, clearTimeout, Promise, Error, Object, String, Array, Date,
    document: {
      body: { appendChild() {} },
      activeElement: null,
      createElement() { return { value: "", style: {}, setAttribute() {}, focus() {}, select() {}, setSelectionRange() {}, remove() {} }; },
      execCommand(cmd) { return cmd === "copy"; }
    }
  };
  syncSandbox.window = {
    navigator: { clipboard: { writeText() { return Promise.reject(new Error("non-https")); } } },
    addEventListener(type, fn) { frameSync.contentWindow.addEventListener(type, fn); },
    parent: {
      postMessage(data) {
        Promise.resolve(handler({ source: frameSync.contentWindow, data, stopImmediatePropagation() {} }));
      }
    }
  };
  vm.runInNewContext(syncBody, syncSandbox);
  await syncSandbox.window.navigator.clipboard.writeText("copied-via-execCommand");

  // 8. Iframe-side round-trip (B): HTTPS native origWriteText succeeds -> sends toastOnly, parent shows toast
  //    WITHOUT calling parent clipboard.writeText or execParentCopyFallback!
  const frameNative = new HTMLIFrameElement();
  frameNative.setAttribute("srcdoc", "<html><body>native</body></html>");
  fakeFrames.push(frameNative);
  const nativeBody = extractInjectedScript(frameNative.getAttribute("srcdoc"));
  navigator.userActivation.isActive = true;
  const beforeParentCopies = copiedToClipboard.length;
  const beforeExecFallback = parentExecCopyCalls;
  const beforeToasts = toastCount;
  let nativeCopied = null;
  let parentDone;
  const parentDoneP = new Promise((r) => { parentDone = r; });
  const nativeSandbox = {
    setTimeout, clearTimeout, Promise, Error, Object, String, Array, Date,
    document: { body: null, execCommand() { return false; } }
  };
  nativeSandbox.window = {
    navigator: { clipboard: { writeText(t) { nativeCopied = t; return Promise.resolve(); } } },
    addEventListener(type, fn) { frameNative.contentWindow.addEventListener(type, fn); },
    parent: {
      postMessage(data) {
        Promise.resolve(handler({ source: frameNative.contentWindow, data, stopImmediatePropagation() {} })).then(parentDone);
      }
    }
  };
  vm.runInNewContext(nativeBody, nativeSandbox);
  await nativeSandbox.window.navigator.clipboard.writeText("native-https-copy");
  await parentDoneP;
  if (nativeCopied !== "native-https-copy") throw new Error("native writeText not invoked");
  if (copiedToClipboard.length !== beforeParentCopies || parentExecCopyCalls !== beforeExecFallback) {
    throw new Error("native copy path triggered redundant parent clipboard write / focus steal");
  }
  if (toastCount !== beforeToasts + 1) {
    throw new Error("native copy path suppressed toast");
  }

  console.log("CLIPBOARD_BRIDGE_OK");
})().catch((err) => { console.error(err); process.exit(1); });
`
	cmd := exec.Command(nodePath, "-e", harness)
	out, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "CLIPBOARD_BRIDGE_OK") {
		t.Fatalf("clipboard bridge behavioral test failed: err=%v output=%s", err, string(out))
	}
}
