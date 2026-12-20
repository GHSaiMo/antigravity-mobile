package web

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func get(t *testing.T, h http.Handler, path string, hdr map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestHandlerETagAndGzip(t *testing.T) {
	h := Handler()

	plain := get(t, h, "/style.css", nil)
	if plain.Code != 200 || plain.Header().Get("ETag") == "" || plain.Header().Get("Content-Encoding") != "" {
		t.Fatalf("plain: code=%d etag=%q enc=%q", plain.Code, plain.Header().Get("ETag"), plain.Header().Get("Content-Encoding"))
	}

	gz := get(t, h, "/style.css", map[string]string{"Accept-Encoding": "gzip"})
	if gz.Header().Get("Content-Encoding") != "gzip" || gz.Header().Get("Content-Length") == "" {
		t.Fatalf("gzip headers: %v", gz.Header())
	}
	zr, err := gzip.NewReader(gz.Body)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(zr)
	if string(got) != plain.Body.String() {
		t.Fatal("gunzipped body differs from identity body")
	}
	if gz.Header().Get("ETag") == plain.Header().Get("ETag") {
		t.Fatal("gzip and identity representations must have distinct ETags")
	}

	// Conditional request -> 304 with no body.
	cond := get(t, h, "/style.css", map[string]string{"Accept-Encoding": "gzip", "If-None-Match": gz.Header().Get("ETag")})
	if cond.Code != http.StatusNotModified || cond.Body.Len() != 0 {
		t.Fatalf("conditional: code=%d bodyLen=%d", cond.Code, cond.Body.Len())
	}

	// Range bypasses gzip.
	rng := get(t, h, "/style.css", map[string]string{"Accept-Encoding": "gzip", "Range": "bytes=0-9"})
	if rng.Code != http.StatusPartialContent || rng.Header().Get("Content-Encoding") != "" {
		t.Fatalf("range: code=%d enc=%q", rng.Code, rng.Header().Get("Content-Encoding"))
	}
}

func TestHandlerFallbackAnd404(t *testing.T) {
	h := Handler()
	if rec := get(t, h, "/some/spa/route", nil); rec.Code != 200 {
		t.Fatalf("spa fallback: %d", rec.Code)
	}
	if rec := get(t, h, "/missing.js", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("missing asset: %d", rec.Code)
	}
	if rec := get(t, h, "/", nil); rec.Header().Get("Cache-Control") != "no-cache, must-revalidate" {
		t.Fatalf("index cache-control: %q", rec.Header().Get("Cache-Control"))
	}
	for _, p := range []string{"/js/boot.js", "/js/embed_sandbox.html", "/manifest.json", "/manifest-zh-hant.json", "/manifest-en.json", "/manifest-ja.json", "/manifest-tr.json", "/manifest-vi.json", "/manifest-ko.json", "/manifest-pt-br.json", "/manifest-ru.json", "/manifest-es.json", "/manifest-de.json", "/manifest-fr.json", "/manifest-id.json", "/manifest-th.json", "/manifest-it.json", "/manifest-pl.json", "/manifest-ar.json", "/manifest-uk.json", "/manifest-he.json", "/manifest-ms.json", "/js/i18n.js", "/mgy-i18n/en.json", "/mgy-i18n/ja.json", "/mgy-i18n/zh-Hant.json", "/mgy-i18n/tr.json", "/mgy-i18n/vi.json", "/mgy-i18n/ko.json", "/mgy-i18n/pt-BR.json", "/mgy-i18n/ru.json", "/mgy-i18n/es.json", "/mgy-i18n/de.json", "/mgy-i18n/fr.json", "/mgy-i18n/id.json", "/mgy-i18n/th.json", "/mgy-i18n/it.json", "/mgy-i18n/pl.json", "/mgy-i18n/ar.json", "/mgy-i18n/uk.json", "/mgy-i18n/he.json", "/mgy-i18n/ms.json"} {
		if rec := get(t, h, p, nil); rec.Code != http.StatusOK {
			t.Fatalf("expected 200 for %s, got %d", p, rec.Code)
		}
	}
	// `/i18n/*` must never be served by the PWA embedded handler (reserved for upstream Antigravity Desktop catalogs).
	for _, reserved := range []string{"/i18n/en.json", "/i18n/ja.json", "/i18n/zh-Hant.json"} {
		if rec := get(t, h, reserved, nil); rec.Code != http.StatusNotFound {
			t.Fatalf("expected 404 for upstream-reserved %s on web.Handler, got %d", reserved, rec.Code)
		}
	}

	// Verify strict CSP headers on PWA index.html, guest share.html, and sandbox CSP on /js/embed_sandbox.html
	idxRec := get(t, h, "/", nil)
	idxCSP := idxRec.Header().Get("Content-Security-Policy")
	if !strings.Contains(idxCSP, "script-src 'self';") || strings.Contains(idxCSP, "'unsafe-eval'") {
		t.Fatalf("index.html expected strict script-src 'self' CSP, got %q", idxCSP)
	}
	shareRec := get(t, h, "/share.html", nil)
	if shareRec.Code != http.StatusOK {
		t.Fatalf("share.html status=%d, want 200", shareRec.Code)
	}
	shareCSP := shareRec.Header().Get("Content-Security-Policy")
	if !strings.Contains(shareCSP, "script-src 'self';") || strings.Contains(shareCSP, "'unsafe-eval'") {
		t.Fatalf("share.html expected strict script-src 'self' CSP, got %q", shareCSP)
	}
	if cc := shareRec.Header().Get("Cache-Control"); cc != "no-cache, must-revalidate" {
		t.Fatalf("share.html Cache-Control=%q, want no-cache, must-revalidate", cc)
	}
	sbRec := get(t, h, "/js/embed_sandbox.html", nil)
	sbCSP := sbRec.Header().Get("Content-Security-Policy")
	if !strings.Contains(sbCSP, "sandbox allow-scripts;") || !strings.Contains(sbCSP, "connect-src 'none'") {
		t.Fatalf("embed_sandbox.html expected sandbox CSP, got %q", sbCSP)
	}
	if got := sbRec.Header().Get("X-Frame-Options"); got != "SAMEORIGIN" {
		t.Fatalf("embed_sandbox.html X-Frame-Options = %q, want SAMEORIGIN", got)
	}
}

func TestPrecompressedWebI18nPacksMatchSources(t *testing.T) {
	h := Handler()
	entries, err := filepath.Glob("i18n/*.json")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) < 19 {
		t.Fatalf("expected at least 19 web/i18n/*.json packs, got %v", entries)
	}

	for _, srcPath := range entries {
		rawSrc, err := os.ReadFile(srcPath)
		if err != nil {
			t.Fatalf("read %s: %v", srcPath, err)
		}
		urlPath := "/mgy-" + filepath.ToSlash(srcPath)

		// 1. Gzip clients get the pre-compressed embedded payload directly with JSON content type.
		gzRec := get(t, h, urlPath+"?v=1", map[string]string{"Accept-Encoding": "gzip"})
		if gzRec.Code != http.StatusOK {
			t.Fatalf("gzip GET %s: status=%d", urlPath, gzRec.Code)
		}
		if gzRec.Header().Get("Content-Encoding") != "gzip" {
			t.Fatalf("gzip GET %s: expected Content-Encoding=gzip, got %q", urlPath, gzRec.Header().Get("Content-Encoding"))
		}
		if !strings.Contains(gzRec.Header().Get("Content-Type"), "application/json") {
			t.Fatalf("gzip GET %s: expected application/json, got %q", urlPath, gzRec.Header().Get("Content-Type"))
		}
		if gzRec.Header().Get("Cache-Control") != "public, max-age=31536000, immutable" {
			t.Fatalf("gzip GET %s?v=1: unexpected Cache-Control %q", urlPath, gzRec.Header().Get("Cache-Control"))
		}
		zr, err := gzip.NewReader(bytes.NewReader(gzRec.Body.Bytes()))
		if err != nil {
			t.Fatalf("gunzip %s: %v", urlPath, err)
		}
		gunzipped, err := io.ReadAll(zr)
		_ = zr.Close()
		if err != nil {
			t.Fatalf("read gunzipped %s: %v", urlPath, err)
		}
		if !bytes.Equal(gunzipped, rawSrc) {
			t.Fatalf("web/%s.gz is out of sync with web/%s — run: python3 scripts/sync-web-i18n-gz.py", srcPath, srcPath)
		}

		// 2. Plain (non-gzip) clients lazily gunzip to exact source JSON bytes.
		plainRec := get(t, h, urlPath, nil)
		if plainRec.Code != http.StatusOK || plainRec.Header().Get("Content-Encoding") != "" {
			t.Fatalf("plain GET %s: status=%d enc=%q", urlPath, plainRec.Code, plainRec.Header().Get("Content-Encoding"))
		}
		if !bytes.Equal(plainRec.Body.Bytes(), rawSrc) {
			t.Fatalf("plain GET %s body differs from %s", urlPath, srcPath)
		}
		if gzRec.Header().Get("ETag") == plainRec.Header().Get("ETag") {
			t.Fatalf("expected distinct ETags for gzip vs plain %s", urlPath)
		}

		// 3. Conditional 304 on pre-compressed ETag.
		cond := get(t, h, urlPath, map[string]string{"Accept-Encoding": "gzip", "If-None-Match": gzRec.Header().Get("ETag")})
		if cond.Code != http.StatusNotModified || cond.Body.Len() != 0 {
			t.Fatalf("304 check %s: code=%d body=%d", urlPath, cond.Code, cond.Body.Len())
		}
	}
}

func TestCompressibleAssetAvoidsDuplicateHeapRaw(t *testing.T) {
	a, ok := loadAsset("style.css")
	if !ok {
		t.Fatal("expected style.css to load")
	}
	if a.raw != nil {
		t.Fatalf("compressible embedded asset style.css must not retain duplicate uncompressed heap slice (len=%d)", len(a.raw))
	}
	gz := a.gzipped()
	if len(gz) == 0 || len(gz) >= a.rawLen {
		t.Fatalf("expected compressed style.css smaller than rawLen=%d, got %d", a.rawLen, len(gz))
	}
	plain := a.identityBytes()
	if len(plain) != a.rawLen {
		t.Fatalf("identityBytes len=%d, want rawLen=%d", len(plain), a.rawLen)
	}
}

func TestHandlerNosniffVaryDedupAndAcceptEncodingQValue(t *testing.T) {
	h := Handler()

	// 1. X-Content-Type-Options: nosniff is emitted on static assets.
	rec := get(t, h, "/style.css", nil)
	if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("expected X-Content-Type-Options=nosniff, got %q", got)
	}

	// 2. Accept-Encoding: gzip;q=0 (and q=0.000 / whitespace q = 0) must NOT receive gzip.
	for _, ae := range []string{"gzip;q=0", "gzip; q=0.000", "br, gzip; q = 0", "gzip;q=invalid"} {
		r := get(t, h, "/style.css", map[string]string{"Accept-Encoding": ae})
		if r.Header().Get("Content-Encoding") != "" {
			t.Fatalf("Accept-Encoding %q must serve identity, got Content-Encoding=%q", ae, r.Header().Get("Content-Encoding"))
		}
	}

	// 3. Case-insensitive GZIP and x-gzip with positive q are accepted.
	for _, ae := range []string{"GZIP", "x-gzip", "br, gzip;q=0.5", "gzip;q=0, x-gzip;q=1"} {
		r := get(t, h, "/style.css", map[string]string{"Accept-Encoding": ae})
		if r.Header().Get("Content-Encoding") != "gzip" {
			t.Fatalf("Accept-Encoding %q must serve gzip, got Content-Encoding=%q", ae, r.Header().Get("Content-Encoding"))
		}
	}

	// 4. Wrapping Handler() in GzipHandler() must not emit duplicate Vary: Accept-Encoding headers.
	wrapped := GzipHandler(h)
	wRec := get(t, wrapped, "/style.css", map[string]string{"Accept-Encoding": "gzip"})
	varyCount := 0
	for _, v := range wRec.Header().Values("Vary") {
		for _, tok := range strings.Split(v, ",") {
			if strings.EqualFold(strings.TrimSpace(tok), "Accept-Encoding") {
				varyCount++
			}
		}
	}
	if varyCount != 1 {
		t.Fatalf("expected single Vary: Accept-Encoding token, got %d (%v)", varyCount, wRec.Header().Values("Vary"))
	}
}

func TestBundledWebAssetsServeAndValidate(t *testing.T) {
	h := Handler()
	targets := []struct {
		urlPath     string
		wantCT      string
		checkSyntax bool
	}{
		{"/style.css", "text/css", false},
		{"/js/chat.js", "javascript", true},
		{"/js/nav.js", "javascript", true},
		{"/js/media.js", "javascript", true},
		{"/js/init.js", "javascript", true},
		{"/js/phase3.js", "javascript", true},
		{"/js/cockpit.js", "javascript", true},
		{"/js/e2ee.js", "javascript", true},
		{"/js/actions.js", "javascript", true},
	}

	nodeBin, _ := exec.LookPath("node")
	tmpDir := t.TempDir()

	for _, tc := range targets {
		rec := get(t, h, tc.urlPath+"?v=1", nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s: status=%d, want 200", tc.urlPath, rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); !strings.Contains(strings.ToLower(ct), tc.wantCT) {
			t.Fatalf("GET %s: Content-Type=%q, want containing %q", tc.urlPath, ct, tc.wantCT)
		}
		if rec.Body.Len() < 10_000 {
			t.Fatalf("GET %s: unexpectedly short bundled payload (%d bytes)", tc.urlPath, rec.Body.Len())
		}
		gzRec := get(t, h, tc.urlPath+"?v=1", map[string]string{"Accept-Encoding": "gzip"})
		if gzRec.Code != http.StatusOK || gzRec.Header().Get("Content-Encoding") != "gzip" {
			t.Fatalf("gzip GET %s: status=%d enc=%q", tc.urlPath, gzRec.Code, gzRec.Header().Get("Content-Encoding"))
		}
		if tc.checkSyntax && nodeBin != "" {
			p := filepath.Join(tmpDir, filepath.Base(tc.urlPath))
			if err := os.WriteFile(p, rec.Body.Bytes(), 0o600); err != nil {
				t.Fatalf("write temp %s: %v", tc.urlPath, err)
			}
			out, err := exec.Command(nodeBin, "--check", p).CombinedOutput()
			if err != nil {
				t.Fatalf("node --check failed for bundled %s: %v\n%s", tc.urlPath, err, string(out))
			}
		}
	}
}
