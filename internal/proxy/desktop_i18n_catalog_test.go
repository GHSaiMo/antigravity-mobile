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
		"1081293549197705125": {"message": "Loading…"},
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

	// Simplified Chinese translates known entries (including Unicode ellipsis \u2026) and preserves metadata/placeholders/unknown keys.
	zhOut := LocalizeDesktopI18nCatalogForLang([]byte(rawCatalog), i18n.LangZh)
	var zhMap map[string]json.RawMessage
	if err := json.Unmarshal(zhOut, &zhMap); err != nil {
		t.Fatalf("zh catalog invalid JSON: %v (raw=%s)", err, string(zhOut))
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
	assertMsg(zhMap, "1006144710795670375", "添加 MCP 服务")
	assertMsg(zhMap, "1081293549197705125", "加载中…")
	assertMsg(zhMap, "2000000000000000001", "智能体设置")
	assertMsg(zhMap, "2000000000000000002", "Hello $USER$ in $1")
	assertMsg(zhMap, "2000000000000000003", "Untranslated Unique Phrase 9981")

	var settingsEntry map[string]any
	if err := json.Unmarshal(zhMap["2000000000000000001"], &settingsEntry); err != nil {
		t.Fatalf("settings entry invalid JSON: %v", err)
	}
	if settingsEntry["description"] != "Settings section header" {
		t.Errorf("expected description metadata preserved, got %v", settingsEntry["description"])
	}
	var meta string
	if err := json.Unmarshal(zhMap["_meta"], &meta); err != nil || meta != "v2.41.1" {
		t.Errorf("expected non-object _meta preserved, got %s", string(zhMap["_meta"]))
	}

	// Traditional Chinese & Japanese translate via l10nLangBundles.
	zhHantOut := LocalizeDesktopI18nCatalogForLang([]byte(rawCatalog), i18n.LangZhHant)
	var zhHantMap map[string]json.RawMessage
	if err := json.Unmarshal(zhHantOut, &zhHantMap); err != nil {
		t.Fatalf("zh-Hant catalog invalid JSON: %v", err)
	}
	var hantEntry map[string]any
	if err := json.Unmarshal(zhHantMap["2000000000000000001"], &hantEntry); err != nil {
		t.Fatalf("zh-Hant entry invalid: %v", err)
	}
	if got, _ := hantEntry["message"].(string); got == "" || got == "Agent Settings" {
		t.Errorf("expected zh-Hant translation for Agent Settings, got %q", got)
	}

	jaOut := LocalizeDesktopI18nCatalogForLang([]byte(rawCatalog), i18n.LangJa)
	var jaMap map[string]json.RawMessage
	if err := json.Unmarshal(jaOut, &jaMap); err != nil {
		t.Fatalf("ja catalog invalid JSON: %v", err)
	}
	var jaEntry map[string]any
	if err := json.Unmarshal(jaMap["2000000000000000001"], &jaEntry); err != nil {
		t.Fatalf("ja entry invalid: %v", err)
	}
	if got, _ := jaEntry["message"].(string); got == "" || got == "Agent Settings" {
		t.Errorf("expected ja translation for Agent Settings, got %q", got)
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

	// 3. Valid /i18n/en.json?lang=zh returns localized catalog with distinct ETag and supports gzip + 304.
	recZh := httptest.NewRecorder()
	reqZh := httptest.NewRequest(http.MethodGet, "/i18n/en.json?v=deadbeef&lang=zh&_mgy_i18n=1", nil)
	reqZh.Header.Set("Accept-Encoding", "gzip")
	p.HandleDesktopStatic(recZh, reqZh)
	if recZh.Code != http.StatusOK {
		t.Fatalf("GET /i18n/en.json?lang=zh status=%d, want 200", recZh.Code)
	}
	if recZh.Header().Get("ETag") == recEn.Header().Get("ETag") {
		t.Errorf("expected distinct ETag for zh vs en catalog")
	}
	if recZh.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("expected gzip Content-Encoding, got %q", recZh.Header().Get("Content-Encoding"))
	}
	zr, err := gzip.NewReader(recZh.Body)
	if err != nil {
		t.Fatalf("gzip reader: %v", err)
	}
	zhBodyBytes, err := io.ReadAll(zr)
	_ = zr.Close()
	if err != nil {
		t.Fatalf("read gunzipped zh body: %v", err)
	}
	if !strings.Contains(string(zhBodyBytes), `"添加 MCP 服务"`) || !strings.Contains(string(zhBodyBytes), `"1006144710795670376"`) {
		t.Errorf("expected localized zh catalog preserving numeric IDs, got: %s", string(zhBodyBytes))
	}

	// Conditional 304 for zh ETag.
	rec304 := httptest.NewRecorder()
	req304 := httptest.NewRequest(http.MethodGet, "/i18n/en.json?lang=zh", nil)
	req304.Header.Set("If-None-Match", recZh.Header().Get("ETag"))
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
}
