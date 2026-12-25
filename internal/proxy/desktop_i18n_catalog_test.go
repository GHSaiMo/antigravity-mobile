package proxy

import (
	"compress/gzip"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"antigravity-mobile/internal/i18n"
)

func TestLocalizeDesktopI18nCatalogForLang(t *testing.T) {
	rawCatalog := `{
		"1006144710795670375": {"message": "Add MCP Servers"},
		"1081293549197705125": {"message": "Thinking…"},
		"2000000000000000001": {"message": "Agent Settings", "description": "Settings section header"},
		"2000000000000000002": {"message": "Hello $USER$ in $1", "placeholders": {"user": {"content": "$1"}}},
		"2000000000000000003": {"message": "Untranslated Unique Phrase 9981"},
		"_meta": "v2.41.1"
	}`

	// English returns original bytes untouched.
	enOut := LocalizeDesktopI18nCatalogForLang([]byte(rawCatalog), i18n.LangEn)
	if string(enOut) != rawCatalog {
		t.Fatalf("expected English catalog to remain verbatim")
	}

	// Fallback-bundled Arabic and Hebrew translate full English chrome.i18n catalogs
	// (including Unicode ellipsis \u2026) while preserving metadata, placeholders, and unknown keys.
	arOut := LocalizeDesktopI18nCatalogForLang([]byte(rawCatalog), i18n.LangAr)
	var arMap map[string]json.RawMessage
	if err := json.Unmarshal(arOut, &arMap); err != nil {
		t.Fatalf("ar catalog invalid JSON: %v (raw=%s)", err, string(arOut))
	}
	assertMsg := func(m map[string]json.RawMessage, id, want string) {
		t.Helper()
		var entry map[string]any
		if err := json.Unmarshal(m[id], &entry); err != nil {
			t.Fatalf("entry %s invalid JSON: %v", id, err)
		}
		if got, _ := entry["message"].(string); got != want {
			t.Errorf("entry %s message = %q, want %q", id, got, want)
		}
	}
	assertMsg(arMap, "1006144710795670375", l10nAnywhereAr["Add MCP Servers"])
	assertMsg(arMap, "1081293549197705125", l10nAnywhereAr["Thinking..."])
	assertMsg(arMap, "2000000000000000001", l10nAnywhereAr["Agent Settings"])
	assertMsg(arMap, "2000000000000000002", "Hello $USER$ in $1")
	assertMsg(arMap, "2000000000000000003", "Untranslated Unique Phrase 9981")

	var settingsEntry map[string]any
	if err := json.Unmarshal(arMap["2000000000000000001"], &settingsEntry); err != nil {
		t.Fatalf("settings entry invalid JSON: %v", err)
	}
	if settingsEntry["description"] != "Settings section header" {
		t.Errorf("expected description metadata preserved, got %v", settingsEntry["description"])
	}
	var meta string
	if err := json.Unmarshal(arMap["_meta"], &meta); err != nil || meta != "v2.41.1" {
		t.Errorf("expected non-object _meta preserved, got %s", string(arMap["_meta"]))
	}

	heOut := LocalizeDesktopI18nCatalogForLang([]byte(rawCatalog), i18n.LangHe)
	var heMap map[string]json.RawMessage
	if err := json.Unmarshal(heOut, &heMap); err != nil {
		t.Fatalf("he catalog invalid JSON: %v", err)
	}
	var heEntry map[string]any
	if err := json.Unmarshal(heMap["2000000000000000001"], &heEntry); err != nil {
		t.Fatalf("he entry invalid: %v", err)
	}
	if got, _ := heEntry["message"].(string); got == "" || got == "Agent Settings" {
		t.Errorf("expected he translation for Agent Settings, got %q", got)
	}

	// Native-covered languages (zh, ja, ...) apply only their lightweight supplement map on fallback catalogs.
	zhSupp := LocalizeDesktopI18nCatalogForLang([]byte(`{"1":{"message":"Learn more"},"2":{"message":"Untranslated Unique Phrase 9981"}}`), i18n.LangZh)
	var zhSuppMap map[string]map[string]any
	if err := json.Unmarshal(zhSupp, &zhSuppMap); err != nil {
		t.Fatalf("zh supplement catalog invalid JSON: %v", err)
	}
	if got := zhSuppMap["1"]["message"]; got != "了解更多" {
		t.Errorf("zh supplement expected 了解更多, got %q", got)
	}
	if got := zhSuppMap["2"]["message"]; got != "Untranslated Unique Phrase 9981" {
		t.Errorf("zh supplement should leave unrelated key untouched, got %q", got)
	}

	// Malformed JSON fails open without panicking or corrupting payload.
	bad := []byte("{not-json")
	if got := LocalizeDesktopI18nCatalogForLang(bad, i18n.LangZh); string(got) != string(bad) {
		t.Fatalf("malformed JSON should fail open, got %q", string(got))
	}
}

func TestHandleDesktopStaticI18nCatalogAndHardening(t *testing.T) {
	ClearDesktopStaticCache()
	t.Cleanup(ClearDesktopStaticCache)

	var upstreamHits atomic.Int32
	var lastPath string
	mockLS := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upstreamHits.Add(1)
		lastPath = r.URL.Path
		switch r.URL.Path {
		case "/i18n/en.json":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"1006144710795670375":{"message":"Add MCP Servers"},"1006144710795670376":{"message":"Skill"}}`))
		case "/i18n/ja.json":
			w.Header().Set("Content-Type", "text/html") // intentionally dangerous upstream MIME to verify override
			_, _ = w.Write([]byte(`{"1006144710795670375":{"message":"MCP サーバーを追加"}}`))
		case "/i18n/redirect.json":
			http.Redirect(w, r, "https://evil.example/payload.json", http.StatusFound)
		case "/i18n/huge.json":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(make([]byte, maxDesktopI18nBytes+64))
		default:
			http.NotFound(w, r)
		}
	}))
	defer mockLS.Close()

	lsPort := mockLS.Listener.Addr().(*net.TCPAddr).Port
	p := &Proxy{
		mediumClient: mockLS.Client(),
		shortClient:  mockLS.Client(),
		activePort:   lsPort,
		activeToken:  "tok-i18n",
	}

	// 1. Malicious/malformed /i18n/ paths MUST return 400 and NEVER reach upstream.
	badReqs := []*http.Request{
		httptest.NewRequest(http.MethodGet, "/i18n/../main.js", nil),
		httptest.NewRequest(http.MethodGet, "/i18n/%2e%2e/secret.json", nil),
		httptest.NewRequest(http.MethodGet, "/i18n/%252e%252e/secret.json", nil),
		httptest.NewRequest(http.MethodGet, "/i18n/a%5cb.json", nil),
		httptest.NewRequest(http.MethodGet, "/i18n/evil.html", nil),
		httptest.NewRequest(http.MethodGet, "/i18n/evil.js", nil),
		httptest.NewRequest(http.MethodGet, "/i18n/noext", nil),
		httptest.NewRequest(http.MethodGet, "/i18n/.hidden.json", nil),
		httptest.NewRequest(http.MethodGet, "/i18n/", nil),
		httptest.NewRequest(http.MethodGet, "/i18n/a/b/c.json", nil),
		{Method: http.MethodGet, URL: &url.URL{Path: "/i18n/a/b.json", RawPath: "/i18n/a%2fb.json"}},
		{Method: http.MethodGet, URL: &url.URL{Path: "/i18n/a\x00.json"}},
	}
	for _, req := range badReqs {
		rec := httptest.NewRecorder()
		p.HandleDesktopStatic(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("bad /i18n path %q (raw=%q): status=%d, want 400", req.URL.Path, req.URL.RawPath, rec.Code)
		}
	}
	if upstreamHits.Load() != 0 {
		t.Fatalf("malicious /i18n requests hit upstream %d times, want 0", upstreamHits.Load())
	}

	// 2. Valid /i18n/en.json?v=hash&lang=en returns verbatim English upstream catalog with Vary + no-cache.
	recEn := httptest.NewRecorder()
	reqEn := httptest.NewRequest(http.MethodGet, "/i18n/en.json?v=deadbeef&lang=en&_mgy_i18n=1", nil)
	p.HandleDesktopStatic(recEn, reqEn)
	if recEn.Code != http.StatusOK {
		t.Fatalf("GET /i18n/en.json?lang=en status=%d, want 200", recEn.Code)
	}
	if lastPath != "/i18n/en.json" {
		t.Errorf("upstream path = %q, want /i18n/en.json", lastPath)
	}
	if ct := recEn.Header().Get("Content-Type"); ct != "application/json; charset=utf-8" {
		t.Errorf("Content-Type = %q, want application/json; charset=utf-8", ct)
	}
	if cc := recEn.Header().Get("Cache-Control"); cc != "no-cache" {
		t.Errorf("Cache-Control = %q, want no-cache", cc)
	}
	if vary := recEn.Header().Get("Vary"); !strings.Contains(vary, "Cookie") || !strings.Contains(vary, "Accept-Language") {
		t.Errorf("Vary = %q, want Cookie & Accept-Language", vary)
	}
	if !strings.Contains(recEn.Body.String(), `"Add MCP Servers"`) || strings.Contains(recEn.Body.String(), `"dict"`) {
		t.Errorf("unexpected English catalog body: %s", recEn.Body.String())
	}

	// 3. Valid /i18n/en.json?lang=ar falls back to /i18n/en.json + Arabic dictionary with distinct ETag, gzip + 304.
	recAr := httptest.NewRecorder()
	reqAr := httptest.NewRequest(http.MethodGet, "/i18n/en.json?v=deadbeef&lang=ar&_mgy_i18n=1", nil)
	reqAr.Header.Set("Accept-Encoding", "gzip")
	p.HandleDesktopStatic(recAr, reqAr)
	if recAr.Code != http.StatusOK {
		t.Fatalf("GET /i18n/en.json?lang=ar status=%d, want 200", recAr.Code)
	}
	if recAr.Header().Get("ETag") == recEn.Header().Get("ETag") {
		t.Errorf("expected distinct ETag for ar vs en catalog")
	}
	if recAr.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("expected gzip Content-Encoding, got %q", recAr.Header().Get("Content-Encoding"))
	}
	zr, err := gzip.NewReader(recAr.Body)
	if err != nil {
		t.Fatalf("gzip reader: %v", err)
	}
	arBodyBytes, err := io.ReadAll(zr)
	_ = zr.Close()
	if err != nil {
		t.Fatalf("read gunzipped ar body: %v", err)
	}
	if !strings.Contains(string(arBodyBytes), l10nSafeAr["Add MCP Servers"]) || !strings.Contains(string(arBodyBytes), `"1006144710795670376"`) {
		t.Errorf("expected localized ar catalog preserving numeric IDs, got: %s", string(arBodyBytes))
	}

	// Conditional 304 for ar ETag.
	rec304 := httptest.NewRecorder()
	req304 := httptest.NewRequest(http.MethodGet, "/i18n/en.json?lang=ar", nil)
	req304.Header.Set("If-None-Match", recAr.Header().Get("ETag"))
	p.HandleDesktopStatic(rec304, req304)
	if rec304.Code != http.StatusNotModified {
		t.Errorf("conditional 304 status=%d, want 304", rec304.Code)
	}

	// 4. Upstream native non-English /i18n/ja.json passes through verbatim with safe forced JSON Content-Type.
	recJa := httptest.NewRecorder()
	p.HandleDesktopStatic(recJa, httptest.NewRequest(http.MethodGet, "/i18n/ja.json?v=abc", nil))
	if recJa.Code != http.StatusOK {
		t.Fatalf("GET /i18n/ja.json status=%d, want 200", recJa.Code)
	}
	if ct := recJa.Header().Get("Content-Type"); ct != "application/json; charset=utf-8" {
		t.Errorf("Content-Type = %q, want forced application/json; charset=utf-8", ct)
	}
	if !strings.Contains(recJa.Body.String(), `"MCP サーバーを追加"`) {
		t.Errorf("expected native upstream ja.json verbatim, got %s", recJa.Body.String())
	}

	// 5. Redirect (302), oversized (>4 MiB), and upstream 404 are handled safely.
	recRedir := httptest.NewRecorder()
	p.HandleDesktopStatic(recRedir, httptest.NewRequest(http.MethodGet, "/i18n/redirect.json", nil))
	if recRedir.Code != http.StatusBadGateway {
		t.Errorf("upstream redirect status=%d, want 502", recRedir.Code)
	}

	recHuge := httptest.NewRecorder()
	p.HandleDesktopStatic(recHuge, httptest.NewRequest(http.MethodGet, "/i18n/huge.json", nil))
	if recHuge.Code != http.StatusBadGateway {
		t.Errorf("oversized /i18n/huge.json status=%d, want 502", recHuge.Code)
	}

	rec404 := httptest.NewRecorder()
	p.HandleDesktopStatic(rec404, httptest.NewRequest(http.MethodGet, "/i18n/missing.json", nil))
	if rec404.Code != http.StatusNotFound {
		t.Errorf("upstream 404 status=%d, want 404", rec404.Code)
	}
}

func TestHandleDesktopIndexInjectsI18nCacheBuster(t *testing.T) {
	ClearDesktopStaticCache()
	t.Cleanup(ClearDesktopStaticCache)

	mockLS := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><html lang="en"><head><title>Antigravity</title><link rel="icon" href="/icon.png" /><script>window.__APP_CONFIG__={"csrfToken":"old","productName":"antigravity"};</script></head><body><script src="/main.js"></script></body></html>`))
	}))
	defer mockLS.Close()

	lsPort := mockLS.Listener.Addr().(*net.TCPAddr).Port
	p := &Proxy{
		mediumClient: mockLS.Client(),
		shortClient:  mockLS.Client(),
		activePort:   lsPort,
		activeToken:  "tok-idx",
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/?lang=zh-Hant", nil)
	p.HandleDesktopIndex(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("HandleDesktopIndex status=%d, want 200", rec.Code)
	}
	html := rec.Body.String()
	if !strings.Contains(html, `parsed.pathname.startsWith('/i18n/')`) || !strings.Contains(html, `parsed.searchParams.set('_mgy_i18n', '1')`) {
		t.Errorf("HandleDesktopIndex missing /i18n/*.json cache-buster fetch shim")
	}
	if !strings.Contains(html, `"locale":"zh-TW"`) {
		t.Errorf("HandleDesktopIndex missing synced window.__APP_CONFIG__.locale=zh-TW, html=%s", html)
	}
	if strings.Contains(html, `"devMode"`) {
		t.Errorf("HandleDesktopIndex must never inject devMode into window.__APP_CONFIG__")
	}
}

func TestSupplementNativeDesktopI18nCatalogForLang(t *testing.T) {
	// Native zh-CN catalog with official single-word "Skill", already-translated entry,
	// and genuinely untranslated multi-word English phrase.
	zhNative := `{
		"1006144710795670375": {"message": "Skill"},
		"1008120315198871779": {"message": "设置 → 常规 → 权限"},
		"1009999999999999991": {"message": "Your quota for this model is running low."},
		"1009999999999999992": {"message": "Copy Link", "description": "button"}
	}`
	zhOut := SupplementNativeDesktopI18nCatalogForLang([]byte(zhNative), i18n.LangZh)
	var zhMap map[string]map[string]any
	if err := json.Unmarshal(zhOut, &zhMap); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if got := zhMap["1006144710795670375"]["message"]; got != "Skill" {
		t.Errorf("single-word official term Skill must be preserved, got %q", got)
	}
	if got := zhMap["1008120315198871779"]["message"]; got != "设置 → 常规 → 权限" {
		t.Errorf("already-translated entry changed unexpectedly: %q", got)
	}
	if got := zhMap["1009999999999999991"]["message"]; got != "此模型的可用配额即将耗尽。" {
		t.Errorf("untranslated multi-word phrase not supplemented: %q", got)
	}
	if got := zhMap["1009999999999999992"]["message"]; got != "复制分享链接" {
		t.Errorf("untranslated Copy Link not supplemented: %q", got)
	}

	// Native German catalog: official single-word "Filter" (plural of Filter) must NOT be turned into verb "Filtern".
	deNative := `{"1":{"message":"Filter"},"2":{"message":"Copy Link"}}`
	deOut := SupplementNativeDesktopI18nCatalogForLang([]byte(deNative), i18n.LangDe)
	var deMap map[string]map[string]any
	if err := json.Unmarshal(deOut, &deMap); err != nil {
		t.Fatalf("invalid de JSON: %v", err)
	}
	if got := deMap["1"]["message"]; got != "Filter" {
		t.Errorf("German official single-word Filter must not be corrupted, got %q", got)
	}
	if got := deMap["2"]["message"]; got == "Copy Link" {
		t.Errorf("German untranslated multi-word Copy Link should be supplemented, got %q", got)
	}

	// Fully translated native catalog returns exact input bytes (zero re-serialization).
	alreadyDone := []byte(`{"1":{"message":"设置 → 常规 → 权限"}}`)
	if got := SupplementNativeDesktopI18nCatalogForLang(alreadyDone, i18n.LangZh); string(got) != string(alreadyDone) {
		t.Errorf("fully translated catalog should return input bytes verbatim")
	}
}

func TestHandleDesktopStaticPrefersUpstreamNativeI18nWithFallback(t *testing.T) {
	ClearDesktopStaticCache()
	t.Cleanup(ClearDesktopStaticCache)

	var seenPaths []string
	mockLS := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenPaths = append(seenPaths, r.URL.Path)
		switch r.URL.Path {
		case "/i18n/en.json":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"1":{"message":"Add MCP Servers"},"2":{"message":"Settings → General → Permissions"}}`))
		case "/i18n/zh-CN.json":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"1":{"message":"官方简体中文标题"},"2":{"message":"Your quota for this model is running low."},"3":{"message":"Skill"}}`))
		case "/i18n/zh-TW.json":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"1":{"message":"官方繁體中文標題"}}`))
		case "/i18n/de.json":
			// Simulate SPA HTML 200 fallback on an unexpected server: must be rejected so /i18n/en.json fallback runs.
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(`<!doctype html><html><body>fallback</body></html>`))
		case "/i18n/fr.json":
			http.Redirect(w, r, "https://evil.example/fr.json", http.StatusFound)
		default:
			http.NotFound(w, r)
		}
	}))
	defer mockLS.Close()

	lsPort := mockLS.Listener.Addr().(*net.TCPAddr).Port
	p := &Proxy{
		mediumClient: mockLS.Client(),
		shortClient:  mockLS.Client(),
		activePort:   lsPort,
		activeToken:  "tok-native",
	}

	// 1. lang=zh requests /i18n/en.json -> fetches upstream /i18n/zh-CN.json + supplements multi-word English phrase.
	recZh := httptest.NewRecorder()
	p.HandleDesktopStatic(recZh, httptest.NewRequest(http.MethodGet, "/i18n/en.json?lang=zh&_mgy_i18n=1", nil))
	if recZh.Code != http.StatusOK {
		t.Fatalf("zh status=%d, want 200", recZh.Code)
	}
	if !strings.Contains(recZh.Header().Get("ETag"), "-native-zh") {
		t.Errorf("expected native ETag for zh, got %q", recZh.Header().Get("ETag"))
	}
	zhBody := recZh.Body.String()
	if !strings.Contains(zhBody, `"官方简体中文标题"`) || !strings.Contains(zhBody, `"此模型的可用配额即将耗尽。"`) || !strings.Contains(zhBody, `"Skill"`) {
		t.Errorf("unexpected native zh catalog body: %s", zhBody)
	}
	if len(seenPaths) != 1 || seenPaths[0] != "/i18n/zh-CN.json" {
		t.Errorf("expected single upstream fetch to /i18n/zh-CN.json, got %v", seenPaths)
	}

	// 2. lang=zh-Hant maps to /i18n/zh-TW.json.
	seenPaths = nil
	recTw := httptest.NewRecorder()
	p.HandleDesktopStatic(recTw, httptest.NewRequest(http.MethodGet, "/i18n/en.json?lang=zh-Hant", nil))
	if recTw.Code != http.StatusOK || !strings.Contains(recTw.Body.String(), `"官方繁體中文標題"`) {
		t.Errorf("expected native zh-TW catalog, status=%d body=%s", recTw.Code, recTw.Body.String())
	}
	if len(seenPaths) != 1 || seenPaths[0] != "/i18n/zh-TW.json" {
		t.Errorf("expected upstream /i18n/zh-TW.json, got %v", seenPaths)
	}

	// 3. lang=ar (404 on upstream /i18n/ar.json) gracefully falls back to /i18n/en.json + dictionary localization.
	seenPaths = nil
	recAr := httptest.NewRecorder()
	p.HandleDesktopStatic(recAr, httptest.NewRequest(http.MethodGet, "/i18n/en.json?lang=ar", nil))
	if recAr.Code != http.StatusOK {
		t.Fatalf("ar fallback status=%d, want 200", recAr.Code)
	}
	if strings.Contains(recAr.Header().Get("ETag"), "-native-") {
		t.Errorf("expected non-native fallback ETag for ar, got %q", recAr.Header().Get("ETag"))
	}
	if len(seenPaths) != 2 || seenPaths[0] != "/i18n/ar.json" || seenPaths[1] != "/i18n/en.json" {
		t.Errorf("expected ar probe then en fallback, got %v", seenPaths)
	}

	// 4. HTML 200 SPA fallback for /i18n/de.json and redirect for /i18n/fr.json both reject unsafe payload and fall back cleanly.
	for _, lang := range []string{"de", "fr"} {
		seenPaths = nil
		rec := httptest.NewRecorder()
		p.HandleDesktopStatic(rec, httptest.NewRequest(http.MethodGet, "/i18n/en.json?lang="+lang, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s fallback status=%d, want 200", lang, rec.Code)
		}
		if !isJSONObjectCatalog(rec.Body.Bytes()) {
			t.Errorf("%s fallback returned non-JSON body: %s", lang, rec.Body.String())
		}
		if len(seenPaths) != 2 || seenPaths[1] != "/i18n/en.json" {
			t.Errorf("%s expected fallback to /i18n/en.json, got %v", lang, seenPaths)
		}
	}

	// 5. MGY_L10N_DISABLE=bundle skips native rerouting and serves verbatim English.
	ClearDesktopStaticCache()
	t.Setenv("MGY_L10N_DISABLE", "bundle")
	seenPaths = nil
	recDis := httptest.NewRecorder()
	p.HandleDesktopStatic(recDis, httptest.NewRequest(http.MethodGet, "/i18n/en.json?lang=zh", nil))
	if recDis.Code != http.StatusOK || !strings.Contains(recDis.Body.String(), `"Add MCP Servers"`) {
		t.Errorf("expected verbatim English when MGY_L10N_DISABLE=bundle, status=%d body=%s", recDis.Code, recDis.Body.String())
	}
	if len(seenPaths) != 1 || seenPaths[0] != "/i18n/en.json" {
		t.Errorf("expected direct /i18n/en.json when disabled, got %v", seenPaths)
	}
}

func TestInjectDesktopAppConfigLocale(t *testing.T) {
	// Mirrors real Antigravity 2.41.2 index.html where window.__APP_CONFIG__?.devMode appears BEFORE the assignment.
	in := `<!doctype html><html><head>` +
		`<script>window.process.env.NODE_ENV = window.__APP_CONFIG__?.devMode ? "development" : "production";</script>` +
		`<script>window.__APP_CONFIG__ = {"csrfToken":"tok","nested":{"a":1},"locale":"en-US","productName":"multigravity"};</script>` +
		`</head></html>`

	out := injectDesktopAppConfigLocale(in, "zh-CN")
	if !strings.Contains(out, `window.__APP_CONFIG__?.devMode`) {
		t.Errorf("read reference to window.__APP_CONFIG__?.devMode must remain intact")
	}
	if !strings.Contains(out, `"locale":"zh-CN"`) || strings.Contains(out, `"en-US"`) {
		t.Errorf("expected locale overwritten to zh-CN, got %s", out)
	}
	if !strings.Contains(out, `"nested":{"a":1}`) || !strings.Contains(out, `"csrfToken":"tok"`) {
		t.Errorf("expected nested fields preserved, got %s", out)
	}
	if strings.Contains(out, `"devMode":`) {
		t.Errorf("must never inject devMode field, got %s", out)
	}

	// Verify all 20 supported languages map cleanly to BCP 47 upstream locales.
	wantMap := map[string]string{
		i18n.LangEn: "en", i18n.LangZh: "zh-CN", i18n.LangZhHant: "zh-TW",
		i18n.LangJa: "ja", i18n.LangKo: "ko", i18n.LangFr: "fr", i18n.LangDe: "de",
		i18n.LangIt: "it", i18n.LangEs: "es", i18n.LangPtBR: "pt-BR", i18n.LangRu: "ru",
		i18n.LangId: "id", i18n.LangTh: "th", i18n.LangTr: "tr", i18n.LangVi: "vi",
		i18n.LangPl: "pl", i18n.LangAr: "ar", i18n.LangUk: "uk", i18n.LangHe: "he", i18n.LangMs: "ms",
	}
	for lang, want := range wantMap {
		if got := upstreamDesktopI18nLocale(lang); got != want {
			t.Errorf("upstreamDesktopI18nLocale(%q) = %q, want %q", lang, got, want)
		}
	}
}
