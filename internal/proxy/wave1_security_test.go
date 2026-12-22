package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/testutil"
)

// ============================================================================
// Finding #2: Local Search Fallback & Upstream Hit Sensitive File Filtering
// ============================================================================

func TestWave1_LocalFallbackSearch_BlocksSensitiveFilesDirsSymlinksAndPrivateKeys(t *testing.T) {
	tmpHome, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	testutil.SetHome(t, tmpHome)
	t.Setenv("ALLOWED_WORKSPACE_ROOTS", "")
	t.Setenv("MULTIGRAVITY_ALLOWED_WORKSPACE_ROOTS", "")
	resetWorkspaceRootsForTest()
	t.Cleanup(resetWorkspaceRootsForTest)

	wsDir := filepath.Join(tmpHome, "workspace")
	if err := os.MkdirAll(filepath.Join(wsDir, "src"), 0o755); err != nil {
		t.Fatal(err)
	}

	// Safe files containing the search marker.
	mustWrite := func(rel, content string) string {
		t.Helper()
		full := filepath.Join(wsDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return full
	}

	mustWrite("src/main.go", "package main\nconst marker = \"FINDME_TOKEN\"\n")
	mustWrite("notes.md", "# Notes\nFINDME_TOKEN\n")
	mustWrite("deck.key", "Presentation slide FINDME_TOKEN\n")

	// Sensitive files that MUST NOT appear in code search or file search.
	blockedFiles := []string{
		".env",
		".env.local",
		"auth_store.json",
		"e2ee_identity.json",
		"admin_token",
		"secrets.json",
		"mcp_config.json",
		"cert.pem",
		"bundle.p12",
		"cert.pfx",
		"trust.jks",
		"release.keystore",
		"server.key",
		"id_rsa",
		".ssh/known.txt",
		".aws/config.txt",
		".multigravity/state.txt",
	}
	for _, rel := range blockedFiles {
		mustWrite(rel, "SECRET FINDME_TOKEN\n")
	}

	// Non-keyword .key file with an actual PEM private key header MUST be skipped in code search.
	mustWrite("custom.key", "-----BEGIN OPENSSH PRIVATE KEY-----\nFINDME_TOKEN\n-----END OPENSSH PRIVATE KEY-----\n")

	// External directory & file targeted via symlinks inside workspace.
	outsideDir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	outsideFile := filepath.Join(outsideDir, "leaked.txt")
	if err := os.WriteFile(outsideFile, []byte("OUTSIDE FINDME_TOKEN\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		if err := os.Symlink(outsideFile, filepath.Join(wsDir, "link_file.txt")); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(outsideDir, filepath.Join(wsDir, "link_dir")); err != nil {
			t.Fatal(err)
		}
	}

	ctx := context.Background()

	// 1. Code search: only safe files + non-PEM deck.key should match.
	codeHits := localFallbackCodeSearch(ctx, wsDir, "FINDME_TOKEN", false, true, 100)
	gotCode := make(map[string]bool)
	for _, h := range codeHits {
		gotCode[h.RelativePath] = true
	}
	for _, want := range []string{"src/main.go", "notes.md", "deck.key"} {
		if !gotCode[want] {
			t.Errorf("code search missing expected safe file %q; got=%v", want, gotCode)
		}
	}
	for _, bad := range append(append([]string{}, blockedFiles...), "custom.key", "link_file.txt", "link_dir/leaked.txt") {
		if gotCode[bad] {
			t.Errorf("code search leaked blocked file %q", bad)
		}
	}

	// 2. File search (includeDirs=true): must exclude all sensitive files, dirs, and symlinks.
	fileHits := localFallbackFileSearch(ctx, wsDir, "", true, 100)
	gotFiles := make(map[string]bool)
	for _, h := range fileHits {
		gotFiles[h.RelativePath] = true
	}
	for _, want := range []string{"src", "src/main.go", "notes.md", "deck.key"} {
		if !gotFiles[want] {
			t.Errorf("file search missing expected safe entry %q; got=%v", want, gotFiles)
		}
	}
	for _, bad := range append(append([]string{}, blockedFiles...), ".ssh", ".aws", ".multigravity", "link_file.txt", "link_dir", "link_dir/leaked.txt") {
		if gotFiles[bad] {
			t.Errorf("file search leaked blocked entry %q", bad)
		}
	}
}

func TestWave1_LocalFallbackSearch_SemaphoreRespectsContextCancel(t *testing.T) {
	tmpHome, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	testutil.SetHome(t, tmpHome)
	resetWorkspaceRootsForTest()
	t.Cleanup(resetWorkspaceRootsForTest)

	wsDir := filepath.Join(tmpHome, "ws")
	if err := os.MkdirAll(wsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wsDir, "a.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Exhaust all slots of localFallbackSearchSem.
	slots := cap(localFallbackSearchSem)
	for i := 0; i < slots; i++ {
		localFallbackSearchSem <- struct{}{}
	}
	t.Cleanup(func() {
		for i := 0; i < slots; i++ {
			<-localFallbackSearchSem
		}
	})

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()

	start := time.Now()
	if hits := localFallbackCodeSearch(ctx, wsDir, "hello", false, false, 10); len(hits) != 0 {
		t.Fatalf("expected nil/empty hits when semaphore saturated and ctx canceled, got %d", len(hits))
	}
	if hits := localFallbackFileSearch(ctx, wsDir, "a.txt", false, 10); len(hits) != 0 {
		t.Fatalf("expected nil/empty file hits when semaphore saturated and ctx canceled, got %d", len(hits))
	}
	if time.Since(start) > time.Second {
		t.Fatalf("fallback search did not respect ctx cancellation promptly")
	}
}

func TestWave1_ResolveWorkspaceTarget_CascadeIDValidatesDir(t *testing.T) {
	tmpHome, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	testutil.SetHome(t, tmpHome)
	t.Setenv("ALLOWED_WORKSPACE_ROOTS", "")
	t.Setenv("MULTIGRAVITY_ALLOWED_WORKSPACE_ROOTS", "")
	resetWorkspaceRootsForTest()
	t.Cleanup(resetWorkspaceRootsForTest)

	sshDir := filepath.Join(tmpHome, ".ssh")
	safeDir := filepath.Join(tmpHome, "safe-proj")
	if err := os.MkdirAll(sshDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(safeDir, 0o755); err != nil {
		t.Fatal(err)
	}

	p, _ := newPhase4MockProxy(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories") {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"trajectorySummaries": map[string]any{
					"cid-bad": map[string]any{
						"workspaces": []map[string]any{
							{"workspaceFolderAbsoluteUri": filePathToURI(sshDir)},
						},
					},
					"cid-good": map[string]any{
						"workspaces": []map[string]any{
							{"workspaceFolderAbsoluteUri": filePathToURI(safeDir)},
						},
					},
				},
			})
			return
		}
		http.NotFound(w, r)
	})

	if _, _, err := p.resolveWorkspaceTargetForLang(context.Background(), "cid-bad", "", "en"); err == nil {
		t.Fatalf("expected sensitive cascadeId workspace (%s) to be rejected", sshDir)
	}
	_, gotDir, err := p.resolveWorkspaceTargetForLang(context.Background(), "cid-good", "", "en")
	if err != nil {
		t.Fatalf("expected valid cascadeId workspace to succeed, got err=%v", err)
	}
	if gotDir != safeDir {
		t.Fatalf("resolved dir=%q, want %q", gotDir, safeDir)
	}
}

func TestWave1_UpstreamSearchHits_FilterSensitivePaths(t *testing.T) {
	tmpHome, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	testutil.SetHome(t, tmpHome)
	t.Setenv("ALLOWED_WORKSPACE_ROOTS", "")
	t.Setenv("MULTIGRAVITY_ALLOWED_WORKSPACE_ROOTS", "")
	resetWorkspaceRootsForTest()
	t.Cleanup(resetWorkspaceRootsForTest)

	wsDir := filepath.Join(tmpHome, "proj")
	if err := os.MkdirAll(wsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	safeMain := filepath.Join(wsDir, "main.go")
	safeUtil := filepath.Join(wsDir, "util.go")
	safeReadme := filepath.Join(wsDir, "readme.md")
	envFile := filepath.Join(wsDir, ".env")
	e2eeFile := filepath.Join(wsDir, "e2ee_identity.json")
	authFile := filepath.Join(wsDir, "auth_store.json")
	pemFile := filepath.Join(wsDir, "cert.pem")
	privKeyFile := filepath.Join(wsDir, "custom.key")

	for pth, body := range map[string]string{
		safeMain:    "package main\n// TOKEN\n",
		safeUtil:    "package main\n",
		safeReadme:  "# readme\n",
		envFile:     "SECRET=TOKEN\n",
		e2eeFile:    `{"key":"TOKEN"}`,
		authFile:    `{"token":"TOKEN"}`,
		pemFile:     "-----BEGIN CERTIFICATE-----\nTOKEN\n",
		privKeyFile: "-----BEGIN PRIVATE KEY-----\nTOKEN\n",
	} {
		if err := os.WriteFile(pth, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	p, _ := newPhase4MockProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/SearchCode"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"results": []map[string]any{
					{"absoluteUri": filePathToURI(envFile), "lineNumber": 1, "snippet": "SECRET=TOKEN"},
					{"absoluteUri": filePathToURI(e2eeFile), "lineNumber": 1, "snippet": "key"},
					{"absoluteUri": filePathToURI(privKeyFile), "lineNumber": 2, "snippet": "TOKEN"},
					{"absoluteUri": filePathToURI(safeMain), "lineNumber": 2, "snippet": "// TOKEN"},
				},
			})
		case strings.HasSuffix(r.URL.Path, "/SearchFiles"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"matches": []map[string]any{
					{"path": envFile, "relativePath": ".env"},
					{"path": safeMain, "relativePath": "main.go"},
				},
				"results": []any{
					filePathToURI(authFile),
					filePathToURI(safeUtil),
					map[string]any{"absoluteUri": filePathToURI(pemFile), "relativePath": "cert.pem"},
					map[string]any{"absoluteUri": filePathToURI(safeReadme), "relativePath": "readme.md"},
				},
			})
		default:
			http.NotFound(w, r)
		}
	})

	// 1. Upstream SearchCode filtering
	codeBody, _ := json.Marshal(map[string]any{"workspaceUri": filePathToURI(wsDir), "query": "TOKEN"})
	codeRec := httptest.NewRecorder()
	p.HandleWorkspaceSearch(codeRec, httptest.NewRequest(http.MethodPost, "/gateway/search/code", bytes.NewReader(codeBody)))
	if codeRec.Code != http.StatusOK {
		t.Fatalf("search/code status=%d body=%s", codeRec.Code, codeRec.Body.String())
	}
	var codeResp struct {
		Source  string          `json:"source"`
		Results []CodeSearchHit `json:"results"`
	}
	if err := json.Unmarshal(codeRec.Body.Bytes(), &codeResp); err != nil {
		t.Fatal(err)
	}
	if codeResp.Source != "upstream" || len(codeResp.Results) != 1 || codeResp.Results[0].RelativePath != "main.go" {
		t.Fatalf("unexpected upstream code search results: %+v", codeResp)
	}

	// 2. Upstream SearchFiles filtering
	fileBody, _ := json.Marshal(map[string]any{"workspaceUri": filePathToURI(wsDir), "query": ""})
	fileRec := httptest.NewRecorder()
	p.HandleWorkspaceSearch(fileRec, httptest.NewRequest(http.MethodPost, "/gateway/search/files", bytes.NewReader(fileBody)))
	if fileRec.Code != http.StatusOK {
		t.Fatalf("search/files status=%d body=%s", fileRec.Code, fileRec.Body.String())
	}
	var fileResp struct {
		Source  string          `json:"source"`
		Results []FileSearchHit `json:"results"`
	}
	if err := json.Unmarshal(fileRec.Body.Bytes(), &fileResp); err != nil {
		t.Fatal(err)
	}
	if fileResp.Source != "upstream" || len(fileResp.Results) != 3 {
		t.Fatalf("expected exactly 3 safe upstream file results, got %+v", fileResp)
	}
	for _, h := range fileResp.Results {
		base := filepath.Base(h.Path)
		if base == ".env" || base == "auth_store.json" || base == "cert.pem" {
			t.Fatalf("upstream file search leaked sensitive file: %+v", h)
		}
	}
}

// ============================================================================
// Finding #3: Unified Safe File Serving (Raw, ZIP Entry, /static/artifacts/*)
// ============================================================================

func TestWave1_SafeFileServing_RawEndpoint(t *testing.T) {
	tmpHome, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	testutil.SetHome(t, tmpHome)
	resetWorkspaceRootsForTest()
	t.Cleanup(resetWorkspaceRootsForTest)

	dir := filepath.Join(tmpHome, "files")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}

	p := &Proxy{}
	htmlPayload := []byte("<!doctype html><html><body><script>alert(1)</script></body></html>")

	cases := []struct {
		name           string
		fileName       string
		queryExtra     string
		body           []byte
		wantCTPrefix   string
		wantDispPrefix string
		wantCSPContain string
		forbidSandbox  bool
	}{
		{"extensionless_html_no_sniff", "README", "", htmlPayload, "application/octet-stream", "attachment;", "default-src 'none'; sandbox", false},
		{"unknown_ext_html_no_sniff", "payload.unknownext", "", htmlPayload, "application/octet-stream", "attachment;", "default-src 'none'; sandbox", false},
		{"html", "evil.html", "", htmlPayload, "text/html", "attachment;", "default-src 'none'; sandbox", false},
		{"xhtml", "evil.xhtml", "", htmlPayload, "application/xhtml+xml", "attachment;", "default-src 'none'; sandbox", false},
		{"xht", "evil.xht", "", htmlPayload, "application/xhtml+xml", "attachment;", "default-src 'none'; sandbox", false},
		{"shtml", "evil.shtml", "", htmlPayload, "text/html", "attachment;", "default-src 'none'; sandbox", false},
		{"xsl", "evil.xsl", "", []byte("<xsl:stylesheet/>"), "application/xml", "attachment;", "default-src 'none'; sandbox", false},
		{"rdf", "evil.rdf", "", []byte("<rdf:RDF/>"), "application/xml", "attachment;", "default-src 'none'; sandbox", false},
		{"js", "evil.js", "", []byte("alert(1)"), "text/javascript", "attachment;", "default-src 'none'; sandbox", false},
		{"mjs", "evil.mjs", "", []byte("export default 1"), "text/javascript", "attachment;", "default-src 'none'; sandbox", false},
		{"svg", "icon.svg", "", []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`), "image/svg+xml", "attachment;", "style-src 'unsafe-inline'", false},
		{"pdf_inline_no_sandbox", "report.pdf", "", []byte("%PDF-1.7\n"), "application/pdf", "inline;", "object-src 'self'", true},
		{"pdf_force_download", "report.pdf", "&download=1", []byte("%PDF-1.7\n"), "application/pdf", "attachment;", "sandbox", false},
		{"png_inline", "shot.png", "", []byte("\x89PNG\r\n\x1a\n"), "image/png", "inline;", "default-src 'none'; sandbox", false},
		{"txt_inline", "notes.txt", "", []byte("hello"), "text/plain; charset=utf-8", "inline;", "default-src 'none'; sandbox", false},
		{"json_inline", "data.json", "", []byte(`{"ok":true}`), "application/json; charset=utf-8", "inline;", "default-src 'none'; sandbox", false},
		{"apk_attachment", "pinduoduo.apk", "", []byte("PK\x03\x04"), "application/vnd.android.package-archive", "attachment;", "default-src 'none'; sandbox", false},
		{"dmg_attachment", "Multigravity.dmg", "", []byte("koly"), "application/x-apple-diskimage", "attachment;", "default-src 'none'; sandbox", false},
		{"exe_attachment", "setup.exe", "", []byte("MZ"), "application/vnd.microsoft.portable-executable", "attachment;", "default-src 'none'; sandbox", false},
		{"7z_attachment", "backup.7z", "", []byte("7z\xbc\xaf"), "application/x-7z-compressed", "attachment;", "default-src 'none'; sandbox", false},
		{"img_attachment", "disk.img", "", []byte("IMG0"), "application/x-iso9660-image", "attachment;", "default-src 'none'; sandbox", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fp := filepath.Join(dir, tc.fileName)
			if err := os.WriteFile(fp, tc.body, 0o644); err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest(http.MethodGet, "/api/v1/files/raw?uri="+url.QueryEscape(fp)+tc.queryExtra, nil)
			rec := httptest.NewRecorder()
			p.HandleFileRaw(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
			}
			if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
				t.Errorf("X-Content-Type-Options=%q, want nosniff", got)
			}
			if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, tc.wantCTPrefix) {
				t.Errorf("Content-Type=%q, want prefix %q", ct, tc.wantCTPrefix)
			}
			if cd := rec.Header().Get("Content-Disposition"); !strings.HasPrefix(cd, tc.wantDispPrefix) {
				t.Errorf("Content-Disposition=%q, want prefix %q", cd, tc.wantDispPrefix)
			}
			csp := rec.Header().Get("Content-Security-Policy")
			if !strings.Contains(csp, tc.wantCSPContain) {
				t.Errorf("CSP=%q, want to contain %q", csp, tc.wantCSPContain)
			}
			if tc.forbidSandbox && strings.Contains(csp, "sandbox") {
				t.Errorf("PDF inline CSP must NOT contain sandbox, got %q", csp)
			}
		})
	}
}

func TestWave1_SafeFileServing_ZipEntryEndpoint(t *testing.T) {
	tmpHome, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	testutil.SetHome(t, tmpHome)
	resetWorkspaceRootsForTest()
	t.Cleanup(resetWorkspaceRootsForTest)

	zipPath := filepath.Join(tmpHome, "archive.zip")
	htmlPayload := []byte("<!doctype html><html><script>alert(1)</script></html>")
	buildTestZip(t, zipPath, map[string][]byte{
		"README":           htmlPayload,
		"evil.unknown":     htmlPayload,
		"evil.xht":         htmlPayload,
		"evil.xsl":         []byte("<xsl:stylesheet/>"),
		"evil.svg":         []byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`),
		"evil.js":          []byte("alert(1)"),
		"doc.pdf":          []byte("%PDF-1.7\n"),
		"media/photo.png":  []byte("\x89PNG\r\n\x1a\n"),
		"media/readme.txt": []byte("hello"),
	})

	p := &Proxy{}
	cases := []struct {
		entry          string
		wantCTPrefix   string
		wantDispPrefix string
		wantCSPContain string
		forbidSandbox  bool
	}{
		{"README", "application/octet-stream", "attachment;", "default-src 'none'; sandbox", false},
		{"evil.unknown", "application/octet-stream", "attachment;", "default-src 'none'; sandbox", false},
		{"evil.xht", "application/xhtml+xml", "attachment;", "default-src 'none'; sandbox", false},
		{"evil.xsl", "application/xml", "attachment;", "default-src 'none'; sandbox", false},
		{"evil.svg", "image/svg+xml", "attachment;", "style-src 'unsafe-inline'", false},
		{"evil.js", "text/javascript", "attachment;", "default-src 'none'; sandbox", false},
		{"doc.pdf", "application/pdf", "inline;", "object-src 'self'", true},
		{"media/photo.png", "image/png", "inline;", "default-src 'none'; sandbox", false},
		{"media/readme.txt", "text/plain; charset=utf-8", "inline;", "default-src 'none'; sandbox", false},
	}

	for _, tc := range cases {
		t.Run(tc.entry, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet,
				"/api/v1/files/zip-entry?uri="+url.QueryEscape(zipPath)+"&entry="+url.QueryEscape(tc.entry), nil)
			rec := httptest.NewRecorder()
			p.HandleZipEntry(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
			}
			if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
				t.Errorf("missing nosniff")
			}
			if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, tc.wantCTPrefix) {
				t.Errorf("Content-Type=%q, want prefix %q", ct, tc.wantCTPrefix)
			}
			if cd := rec.Header().Get("Content-Disposition"); !strings.HasPrefix(cd, tc.wantDispPrefix) {
				t.Errorf("Content-Disposition=%q, want prefix %q", cd, tc.wantDispPrefix)
			}
			csp := rec.Header().Get("Content-Security-Policy")
			if !strings.Contains(csp, tc.wantCSPContain) {
				t.Errorf("CSP=%q, want to contain %q", csp, tc.wantCSPContain)
			}
			if tc.forbidSandbox && strings.Contains(csp, "sandbox") {
				t.Errorf("PDF CSP must NOT contain sandbox, got %q", csp)
			}
		})
	}
}

func TestWave1_SafeFileServing_StaticArtifactsOnlineAndOffline(t *testing.T) {
	// 1. Online reverse-proxy path
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/static/artifacts/cid-1/poc.html":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Content-Security-Policy", "default-src * 'unsafe-inline' 'unsafe-eval'")
			w.Header().Set("Content-Disposition", `inline; filename="poc.html"`)
			w.Header().Set("Set-Cookie", "evil=1; Path=/")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("<script>alert(1)</script>"))
		case "/static/artifacts/cid-1/blob":
			// Upstream sets NO Content-Type and sends HTML body.
			w.Header()["Content-Type"] = nil
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("<html><script>alert(1)</script></html>"))
		case "/static/artifacts/cid-1/icon.svg":
			w.Header().Set("Content-Type", "image/svg+xml")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`))
		case "/static/artifacts/cid-1/shot.png":
			w.Header().Set("Content-Type", "image/png")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("\x89PNG\r\n\x1a\n"))
		case "/static/artifacts/cid-1/report.pdf":
			w.Header().Set("Content-Type", "application/pdf")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("%PDF-1.7\n"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer upstream.Close()
	upURL, _ := url.Parse(upstream.URL)
	pOnline := &Proxy{activeProxy: httputil.NewSingleHostReverseProxy(upURL)}

	for _, tc := range []struct {
		reqPath        string
		wantCTPrefix   string
		wantDispPrefix string
		wantCSPContain string
		forbidSandbox  bool
	}{
		{"/static/artifacts/cid-1/poc.html", "text/html", "attachment;", "default-src 'none'; sandbox", false},
		{"/static/artifacts/cid-1/blob", "application/octet-stream", "attachment;", "default-src 'none'; sandbox", false},
		{"/static/artifacts/cid-1/icon.svg", "image/svg+xml", "attachment;", "style-src 'unsafe-inline'", false},
		{"/static/artifacts/cid-1/shot.png", "image/png", "inline;", "default-src 'none'; sandbox", false},
		{"/static/artifacts/cid-1/report.pdf", "application/pdf", "inline;", "object-src 'self'", true},
	} {
		t.Run("online_"+tc.reqPath, func(t *testing.T) {
			rec := httptest.NewRecorder()
			pOnline.handleArtifactProxy(rec, httptest.NewRequest(http.MethodGet, tc.reqPath, nil))
			if rec.Code != http.StatusOK {
				t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
			}
			if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
				t.Errorf("missing nosniff")
			}
			if rec.Header().Get("Set-Cookie") != "" {
				t.Errorf("Set-Cookie must be stripped, got %q", rec.Header().Get("Set-Cookie"))
			}
			if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, tc.wantCTPrefix) {
				t.Errorf("Content-Type=%q, want prefix %q", ct, tc.wantCTPrefix)
			}
			if cd := rec.Header().Get("Content-Disposition"); !strings.HasPrefix(cd, tc.wantDispPrefix) {
				t.Errorf("Content-Disposition=%q, want prefix %q", cd, tc.wantDispPrefix)
			}
			csp := rec.Header().Get("Content-Security-Policy")
			if !strings.Contains(csp, tc.wantCSPContain) {
				t.Errorf("CSP=%q, want to contain %q", csp, tc.wantCSPContain)
			}
			if strings.Contains(csp, "unsafe-eval") {
				t.Errorf("upstream permissive CSP leaked: %q", csp)
			}
			if tc.forbidSandbox && strings.Contains(csp, "sandbox") {
				t.Errorf("PDF CSP must NOT contain sandbox, got %q", csp)
			}
		})
	}

	// 2. Offline fallback path (activeProxy == nil)
	tmpHome, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	testutil.SetHome(t, tmpHome)
	resetWorkspaceRootsForTest()
	t.Cleanup(resetWorkspaceRootsForTest)

	brainDir := filepath.Join(tmpHome, ".gemini", "antigravity", "brain", "cid-offline")
	if err := os.MkdirAll(brainDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(brainDir, "plan.md"), []byte("# Plan"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(brainDir, "evil.html"), []byte("<script>alert(1)</script>"), 0o644); err != nil {
		t.Fatal(err)
	}

	pOffline := &Proxy{}
	recMD := httptest.NewRecorder()
	pOffline.handleArtifactProxy(recMD, httptest.NewRequest(http.MethodGet, "/static/artifacts/cid-offline/plan.md", nil))
	if recMD.Code != http.StatusOK {
		t.Fatalf("offline md status=%d", recMD.Code)
	}
	if !strings.Contains(recMD.Header().Get("Content-Security-Policy"), "default-src 'none'; sandbox") {
		t.Errorf("offline md missing sandbox CSP: %q", recMD.Header().Get("Content-Security-Policy"))
	}
	if !strings.HasPrefix(recMD.Header().Get("Content-Disposition"), "inline;") {
		t.Errorf("offline md disposition=%q, want inline", recMD.Header().Get("Content-Disposition"))
	}

	recHTML := httptest.NewRecorder()
	pOffline.handleArtifactProxy(recHTML, httptest.NewRequest(http.MethodGet, "/static/artifacts/cid-offline/evil.html", nil))
	if recHTML.Code != http.StatusOK {
		t.Fatalf("offline html status=%d", recHTML.Code)
	}
	if !strings.HasPrefix(recHTML.Header().Get("Content-Disposition"), "attachment;") {
		t.Errorf("offline html disposition=%q, want attachment", recHTML.Header().Get("Content-Disposition"))
	}
	if !strings.Contains(recHTML.Header().Get("Content-Security-Policy"), "default-src 'none'; sandbox") {
		t.Errorf("offline html missing sandbox CSP: %q", recHTML.Header().Get("Content-Security-Policy"))
	}
}

// ============================================================================
// Finding #4 Part 1: Sidecar UI Reverse Proxy Header & Response Sanitization
// ============================================================================

func TestWave1_SidecarUI_StripsSensitiveRequestAndResponseHeaders(t *testing.T) {
	invalidateSidecarUICache()
	t.Cleanup(invalidateSidecarUICache)

	var gotHeaders http.Header
	var gotRawQuery string
	sidecarSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotHeaders = r.Header.Clone()
		gotRawQuery = r.URL.RawQuery
		w.Header().Set("Set-Cookie", "evil_sess=pwned; Path=/")
		w.Header().Set("Service-Worker-Allowed", "/")
		w.Header().Set("Access-Control-Allow-Origin", "https://evil.example")
		w.Header().Set("Access-Control-Allow-Credentials", "true")
		w.Header().Set("X-Antigravity-Cloud-URL", "https://cloud.example")
		w.Header().Set("X-Antigravity-Lan-URL", "http://192.168.1.5:58900")
		w.Header().Set("X-Sidecar-Version", "1.2.3")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("sidecar-ok"))
	}))
	defer sidecarSrv.Close()
	sidecarPort := sidecarSrv.Listener.Addr().(*net.TCPAddr).Port

	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/GetSidecars") {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"sidecars": []map[string]any{
					{
						"sidecarId": "sec-plugin/ui",
						"status":    "SIDECAR_STATUS_RUNNING",
						"webPort":   sidecarPort,
					},
				},
			})
			return
		}
		http.NotFound(w, r)
	})

	// 1. Bare redirect strips ticket, token, auth_token while preserving safe query param.
	bareReq := httptest.NewRequest(http.MethodGet, "/gateway/sidecar-ui/sec-plugin/ui?ticket=t1&token=t2&auth_token=t3&tab=home", nil)
	bareRec := httptest.NewRecorder()
	p.HandleSidecarUI(bareRec, bareReq)
	if bareRec.Code != http.StatusTemporaryRedirect {
		t.Fatalf("bare redirect status=%d, want 307", bareRec.Code)
	}
	if loc := bareRec.Header().Get("Location"); loc != "/gateway/sidecar-ui/sec-plugin/ui/?tab=home" {
		t.Fatalf("bare redirect Location=%q, want sensitive params stripped", loc)
	}

	// 2. Proxied request strips sensitive request headers/query/cookies and response headers.
	req := httptest.NewRequest(http.MethodGet, "/gateway/sidecar-ui/sec-plugin/ui/index.html?ticket=t1&token=t2&auth_token=t3&Token=t4&view=1", nil)
	req.Header.Set("Authorization", "Bearer top-secret")
	req.Header.Set("Proxy-Authorization", "Basic secret")
	req.Header.Set("X-Mgy-Hub-Token", "hub-secret")
	req.Header.Set("X-Mgy-Hub-Forwarded", "1")
	req.Header.Set("X-Mgy-E2EE-Device", "dev-1")
	req.Header.Set("X-Mgy-Custom-Internal", "internal")
	req.Header.Set("X-Antigravity-Secret", "agy-secret")
	req.Header.Set("X-Codeium-Csrf-Token", "csrf-secret")
	req.Header.Set("X-Safe-Header", "keep-me")
	req.AddCookie(&http.Cookie{Name: "agy_session", Value: "secret"})
	req.AddCookie(&http.Cookie{Name: "mgy_auth", Value: "secret"})
	req.AddCookie(&http.Cookie{Name: "csrftoken", Value: "secret"})
	req.AddCookie(&http.Cookie{Name: "csrf_token", Value: "secret"})
	req.AddCookie(&http.Cookie{Name: "plugin_pref", Value: "compact"})

	rec := httptest.NewRecorder()
	p.HandleSidecarUI(rec, req)
	if rec.Code != http.StatusOK || rec.Body.String() != "sidecar-ok" {
		t.Fatalf("sidecar proxy failed: status=%d body=%q", rec.Code, rec.Body.String())
	}

	if gotRawQuery != "view=1" {
		t.Errorf("upstream RawQuery=%q, want view=1", gotRawQuery)
	}
	for _, stripped := range []string{
		"Authorization", "Proxy-Authorization",
		"X-Mgy-Hub-Token", "X-Mgy-Hub-Forwarded", "X-Mgy-E2EE-Device", "X-Mgy-Custom-Internal",
		"X-Antigravity-Secret", "X-Codeium-Csrf-Token",
	} {
		if v := gotHeaders.Get(stripped); v != "" {
			t.Errorf("request header %s leaked to sidecar: %q", stripped, v)
		}
	}
	if gotHeaders.Get("X-Safe-Header") != "keep-me" {
		t.Errorf("expected X-Safe-Header preserved, got %q", gotHeaders.Get("X-Safe-Header"))
	}
	if cookie := gotHeaders.Get("Cookie"); strings.Contains(cookie, "agy_") || strings.Contains(cookie, "mgy_") || strings.Contains(cookie, "csrf") || !strings.Contains(cookie, "plugin_pref=compact") {
		t.Errorf("unexpected forwarded Cookie header: %q", cookie)
	}

	for _, respStripped := range []string{
		"Set-Cookie", "Service-Worker-Allowed",
		"Access-Control-Allow-Origin", "Access-Control-Allow-Credentials",
		"X-Antigravity-Cloud-URL", "X-Antigravity-Lan-URL",
	} {
		if v := rec.Header().Get(respStripped); v != "" {
			t.Errorf("response header %s must be stripped, got %q", respStripped, v)
		}
	}
	if rec.Header().Get("X-Sidecar-Version") != "1.2.3" {
		t.Errorf("expected benign response header preserved, got %q", rec.Header().Get("X-Sidecar-Version"))
	}
}

// ============================================================================
// Finding #15: /symbols-icons/ Double URL-Parsing Proxy Hardening
// ============================================================================

func TestWave1_DesktopStatic_SymbolsIconsHardening(t *testing.T) {
	ClearDesktopStaticCache()
	t.Cleanup(ClearDesktopStaticCache)

	var redirectVictimHits atomic.Int32
	redirectVictim := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		redirectVictimHits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer redirectVictim.Close()

	var upstreamHits atomic.Int32
	var lastUpstreamPath string
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upstreamHits.Add(1)
		lastUpstreamPath = r.URL.Path
		switch r.URL.Path {
		case "/symbols-icons/files/go.svg":
			// Deliberately return empty/wrong MIME to prove gateway overrides safely.
			w.Header().Set("Content-Type", "text/html")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`<svg xmlns="http://www.w3.org/2000/svg"><rect width="16" height="16"/></svg>`))
		case "/symbols-icons/redirect.svg":
			http.Redirect(w, r, redirectVictim.URL+"/steal", http.StatusFound)
		case "/symbols-icons/huge.png":
			w.Header().Set("Content-Type", "image/png")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(bytes.Repeat([]byte("A"), maxSymbolsIconBytes+64))
		case "/symbols-icons/err.svg":
			w.Header().Set("Content-Type", "text/html")
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write(bytes.Repeat([]byte("<script>x</script>"), 8000))
		default:
			http.NotFound(w, r)
		}
	}))
	defer upstream.Close()
	upURL, _ := url.Parse(upstream.URL)
	upPort, _ := strconv.Atoi(upURL.Port())

	p := &Proxy{
		mediumClient: upstream.Client(),
		activePort:   upPort,
		activeToken:  "secret-csrf-token",
	}

	// 1. Non-GET/HEAD methods must return 405 and never hit upstream.
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodDelete, http.MethodPatch} {
		rec := httptest.NewRecorder()
		p.HandleDesktopStatic(rec, httptest.NewRequest(method, "/symbols-icons/files/go.svg", nil))
		if rec.Code != http.StatusMethodNotAllowed {
			t.Errorf("method %s: status=%d, want 405", method, rec.Code)
		}
	}

	// 2. Malicious/malformed /symbols-icons/ paths must return 400 and NEVER hit upstream.
	badRequests := []*http.Request{
		httptest.NewRequest(http.MethodGet, "/symbols-icons/../main.js", nil),
		httptest.NewRequest(http.MethodGet, "/symbols-icons/%2e%2e/secret.svg", nil),
		httptest.NewRequest(http.MethodGet, "/symbols-icons/%252e%252e/secret.svg", nil),
		httptest.NewRequest(http.MethodGet, "/symbols-icons/a%5cb.svg", nil),
		httptest.NewRequest(http.MethodGet, "/symbols-icons/@evil.com/x.svg", nil),
		httptest.NewRequest(http.MethodGet, "/symbols-icons/evil.html", nil),
		httptest.NewRequest(http.MethodGet, "/symbols-icons/evil.js", nil),
		httptest.NewRequest(http.MethodGet, "/symbols-icons/noext", nil),
		httptest.NewRequest(http.MethodGet, "/symbols-icons/.hidden.svg", nil),
		httptest.NewRequest(http.MethodGet, "/symbols-icons/", nil),
		{
			Method: http.MethodGet,
			URL:    &url.URL{Path: "/symbols-icons/a/b.svg", RawPath: "/symbols-icons/a%2fb.svg"},
		},
		{
			Method: http.MethodGet,
			URL:    &url.URL{Path: "/symbols-icons/a?b.svg"},
		},
		{
			Method: http.MethodGet,
			URL:    &url.URL{Path: "/symbols-icons/a#b.svg"},
		},
		{
			Method: http.MethodGet,
			URL:    &url.URL{Path: "/symbols-icons/a\x00.svg"},
		},
	}
	for i, req := range badRequests {
		rec := httptest.NewRecorder()
		p.HandleDesktopStatic(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("badRequests[%d] (%q / raw=%q): status=%d, want 400", i, req.URL.Path, req.URL.RawPath, rec.Code)
		}
	}
	if upstreamHits.Load() != 0 {
		t.Fatalf("expected 0 upstream hits for rejected methods/paths, got %d", upstreamHits.Load())
	}

	// 3. Valid /symbols-icons/files/go.svg proxies cleanly with safe MIME + SVG sandbox CSP + nosniff.
	recOK := httptest.NewRecorder()
	p.HandleDesktopStatic(recOK, httptest.NewRequest(http.MethodGet, "/symbols-icons/files/go.svg", nil))
	if recOK.Code != http.StatusOK {
		t.Fatalf("valid svg status=%d body=%s", recOK.Code, recOK.Body.String())
	}
	if lastUpstreamPath != "/symbols-icons/files/go.svg" {
		t.Errorf("lastUpstreamPath=%q", lastUpstreamPath)
	}
	if ct := recOK.Header().Get("Content-Type"); ct != "image/svg+xml" {
		t.Errorf("Content-Type=%q, want image/svg+xml", ct)
	}
	if recOK.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("missing nosniff")
	}
	if csp := recOK.Header().Get("Content-Security-Policy"); csp != safeSVGSandboxCSP {
		t.Errorf("CSP=%q, want %q", csp, safeSVGSandboxCSP)
	}

	// HEAD request succeeds with empty body and safe headers.
	recHead := httptest.NewRecorder()
	p.HandleDesktopStatic(recHead, httptest.NewRequest(http.MethodHead, "/symbols-icons/files/go.svg", nil))
	if recHead.Code != http.StatusOK || recHead.Body.Len() != 0 {
		t.Fatalf("HEAD status=%d bodyLen=%d", recHead.Code, recHead.Body.Len())
	}

	// 4. Redirect from upstream MUST NOT be followed (prevents x-codeium-csrf-token leak).
	recRedir := httptest.NewRecorder()
	p.HandleDesktopStatic(recRedir, httptest.NewRequest(http.MethodGet, "/symbols-icons/redirect.svg", nil))
	if recRedir.Code != http.StatusBadGateway {
		t.Fatalf("redirect status=%d, want 502", recRedir.Code)
	}
	if redirectVictimHits.Load() != 0 {
		t.Fatalf("redirect target was contacted %d times; CSRF token leak risk!", redirectVictimHits.Load())
	}

	// 5. Oversized /symbols-icons/ asset (> 2 MiB) is rejected with 502.
	recHuge := httptest.NewRecorder()
	p.HandleDesktopStatic(recHuge, httptest.NewRequest(http.MethodGet, "/symbols-icons/huge.png", nil))
	if recHuge.Code != http.StatusBadGateway {
		t.Fatalf("oversized icon status=%d, want 502", recHuge.Code)
	}

	// 6. Non-200 error body is capped at 64 KiB and served with safe headers.
	recErr := httptest.NewRecorder()
	p.HandleDesktopStatic(recErr, httptest.NewRequest(http.MethodGet, "/symbols-icons/err.svg", nil))
	if recErr.Code != http.StatusNotFound {
		t.Fatalf("error status=%d, want 404", recErr.Code)
	}
	if recErr.Body.Len() > maxStaticErrBodyBytes {
		t.Errorf("error body len=%d exceeded cap %d", recErr.Body.Len(), maxStaticErrBodyBytes)
	}
	if !strings.HasPrefix(recErr.Header().Get("Content-Type"), "text/plain") {
		t.Errorf("error Content-Type=%q, want text/plain", recErr.Header().Get("Content-Type"))
	}
	if !strings.Contains(recErr.Header().Get("Content-Security-Policy"), "sandbox") {
		t.Errorf("error missing sandbox CSP: %q", recErr.Header().Get("Content-Security-Policy"))
	}
}

// ============================================================================
// Finding #22(d): Windows NTFS ADS, Trailing Dot/Space, Reserved Devices & Prefix
// ============================================================================

func TestWave1_WindowsPathSyntaxAndExtendedPrefixAndKeyCheck(t *testing.T) {
	unsafeWinPaths := []string{
		`C:\Users\alice\proj\.env::$DATA`,
		`C:\Users\alice\proj\secrets.json:stream`,
		`C:\Users\alice\proj\dir:ads\file.txt`,
		`\\server\share\proj\.env::$DATA`,
		`C:\Users\alice\proj\.env `,
		`C:\Users\alice\proj\secrets.json.`,
		`C:\Users\alice\proj\.ssh.\id_rsa`,
		`C:\Users\alice\proj\sub \ok.txt`,
		`C:\Users\alice\proj\...`,
		`C:\Users\alice\proj\CON`,
		`C:\Users\alice\proj\con.txt`,
		`C:\Users\alice\proj\PRN.md`,
		`C:\Users\alice\proj\AUX`,
		`C:\Users\alice\proj\NUL.tar.gz`,
		`C:\Users\alice\proj\COM1`,
		`C:\Users\alice\proj\com9.log`,
		`C:\Users\alice\proj\LPT1.json`,
		`C:\Users\alice\proj\lpt9`,
		`C:\Users\alice\proj\CON .txt`,
		`\\.\pipe\docker_engine`,
		`\\?\C:\Users\alice\proj\.env`,
	}
	for _, p := range unsafeWinPaths {
		if !hasUnsafeWindowsPathSyntax(p, "windows") {
			t.Errorf("expected hasUnsafeWindowsPathSyntax(%q, windows) == true", p)
		}
		if hasUnsafeWindowsPathSyntax(p, "darwin") || hasUnsafeWindowsPathSyntax(p, "linux") {
			t.Errorf("expected hasUnsafeWindowsPathSyntax(%q, unix) == false", p)
		}
	}

	safeWinPaths := []string{
		`C:\Users\alice\proj\main.go`,
		`D:\Projects\app\console.go`,
		`D:\Projects\app\null.txt`,
		`D:\Projects\app\com10.log`,
		`D:\Projects\app\.gitignore`,
		`D:\Projects\app\..\other\readme.md`,
		`D:\`,
		`\\server\share\proj\readme.md`,
	}
	for _, p := range safeWinPaths {
		if hasUnsafeWindowsPathSyntax(p, "windows") {
			t.Errorf("expected safe Windows path %q to be allowed", p)
		}
	}

	// Extended prefix stripping for GetFinalPathNameByHandleW outputs
	prefixCases := []struct {
		in   string
		want string
	}{
		{`\\?\C:\Users\alice\proj\a.txt`, `C:\Users\alice\proj\a.txt`},
		{`\\?\UNC\srv\share\proj\a.txt`, `\\srv\share\proj\a.txt`},
		{`\\?\unc\srv\share\proj\a.txt`, `\\srv\share\proj\a.txt`},
		{`C:\Users\alice\proj\a.txt`, `C:\Users\alice\proj\a.txt`},
	}
	for _, tc := range prefixCases {
		if got := stripWindowsExtendedPathPrefix(tc.in); got != tc.want {
			t.Errorf("stripWindowsExtendedPathPrefix(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}

	// .key extension normalization against Windows ADS & trailing dot/space
	for _, p := range []string{
		`/tmp/my.key`,
		`C:\proj\my.KEY`,
		`C:\proj\my.key::$DATA`,
		`C:\proj\my.key:stream`,
		`C:\proj\my.key.`,
		`C:\proj\my.key `,
	} {
		if !isKeyExtensionPath(p) {
			t.Errorf("expected isKeyExtensionPath(%q) == true", p)
		}
	}
	for _, p := range []string{`/tmp/my.key.bak`, `/tmp/my.txt`, `/tmp/key`} {
		if isKeyExtensionPath(p) {
			t.Errorf("expected isKeyExtensionPath(%q) == false", p)
		}
	}
}
