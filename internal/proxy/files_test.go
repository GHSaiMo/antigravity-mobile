package proxy

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestResolveLocalFilePath(t *testing.T) {
	home, _ := os.UserHomeDir()

	// 1. Static artifact path
	p, err := ResolveLocalFilePath("/static/artifacts/test-casc-1/plan.md", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	expected := filepath.Join(home, ".gemini/antigravity/brain/test-casc-1/plan.md")
	if p != expected {
		t.Errorf("expected %s, got %s", expected, p)
	}

	// 2. file:// protocol
	p, err = ResolveLocalFilePath("file://"+expected, "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if p != expected {
		t.Errorf("expected %s, got %s", expected, p)
	}

	// 3. Bare filename with cascadeID
	p, err = ResolveLocalFilePath("implementation_plan.md", "my-casc-42")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	expected = filepath.Join(home, ".gemini/antigravity/brain/my-casc-42/implementation_plan.md")
	if p != expected {
		t.Errorf("expected %s, got %s", expected, p)
	}
}

func TestIsSafeFilePath(t *testing.T) {
	resetWorkspaceRootsForTest()
	t.Cleanup(resetWorkspaceRootsForTest)
	home, _ := os.UserHomeDir()

	if IsSafeFilePath(filepath.Join(home, ".ssh/id_rsa")) {
		t.Errorf("expected sensitive ssh key to be rejected")
	}

	if IsSafeFilePath("/etc/passwd") {
		t.Errorf("expected /etc/passwd to be rejected")
	}

	if !IsSafeFilePath(filepath.Join(home, ".gemini/antigravity/brain/abc/plan.md")) {
		t.Errorf("expected artifact file to be safe")
	}

	if !IsSafeFilePath(filepath.Join(home, "Downloads/sample.png")) {
		t.Errorf("expected Downloads files to be safe by default")
	}

	if IsSafeFilePath(filepath.Join(home, "Downloads/.env")) {
		t.Errorf("expected Downloads .env to be blocked")
	}

	if !IsSafeFilePath(filepath.Join(home, ".agents/skills/xueqiu-radar/data/discovered_cubes_full.json")) {
		t.Errorf("expected .agents skill output to be safe")
	}
	if !IsSafeFilePath(filepath.Join(home, "Websites/Persia-Live/report.pdf")) {
		t.Errorf("expected home project documents to be safe")
	}
	if !IsSafeFilePath(filepath.Join(home, "Desktop/客户清单.xlsx")) {
		t.Errorf("expected Desktop documents to be safe")
	}
	if !IsSafeFilePath(filepath.Join(home, "Projects/demo/deck.key")) {
		t.Errorf("expected Keynote .key under Projects to be safe")
	}
	if IsSafeFilePath(filepath.Join(home, "Library/Application Support/Antigravity/User/globalStorage/storage.json")) {
		t.Errorf("expected Application Support to be blocked")
	}
	if !IsSafeFilePath(filepath.Join(home, ".gemini/config/skills/my-skill/SKILL.md")) {
		t.Errorf("expected .gemini/config skill file to be safe")
	}
	if !IsSafeFilePath(filepath.Join(home, "Projects/demo/readme.md")) {
		t.Errorf("expected Projects files to be safe")
	}

	// M-2: Check server.key, domain.key, and acme.sh
	if IsSafeFilePath(filepath.Join(home, "Projects/demo/server.key")) {
		t.Errorf("expected server.key to be rejected")
	}
	if IsSafeFilePath(filepath.Join(home, "Projects/demo/domain.key")) {
		t.Errorf("expected domain.key to be rejected")
	}
	if IsSafeFilePath(filepath.Join(home, "Projects/demo/tls.key")) {
		t.Errorf("expected tls.key to be rejected")
	}
	if IsSafeFilePath(filepath.Join(home, ".acme.sh/example.com/fullchain.cer")) {
		t.Errorf("expected .acme.sh directory to be rejected")
	}

	// Verify sensitive auth files are blocked even in allowed dirs
	if IsSafeFilePath(filepath.Join(home, ".gemini/oauth_creds.json")) {
		t.Errorf("expected oauth_creds.json to be blocked")
	}
	if IsSafeFilePath(filepath.Join(home, ".gemini/jetski-standalone-oauth-token")) {
		t.Errorf("expected jetski-standalone-oauth-token to be blocked")
	}
	if IsSafeFilePath(filepath.Join(home, ".antigravity-mobile/auth_store.json")) {
		t.Errorf("expected auth_store.json to be blocked")
	}
	if IsSafeFilePath(filepath.Join(home, ".multigravity/auth_store.json")) {
		t.Errorf("expected .multigravity/auth_store.json to be blocked")
	}
}

func TestResolveLocalFilePathUnsafePathsRejected(t *testing.T) {
	resetWorkspaceRootsForTest()
	t.Cleanup(resetWorkspaceRootsForTest)
	home, _ := os.UserHomeDir()

	// M-1: ResolveLocalFilePath must reject /etc/passwd and ~/.ssh/id_rsa directly
	if _, err := ResolveLocalFilePath("/etc/passwd", ""); err == nil {
		t.Errorf("expected error resolving /etc/passwd")
	}
	if _, err := ResolveLocalFilePath(filepath.Join(home, ".ssh/id_rsa"), ""); err == nil {
		t.Errorf("expected error resolving ~/.ssh/id_rsa")
	}
	if _, err := ResolveLocalFilePath(filepath.Join(home, ".antigravity-mobile/auth_store.json"), ""); err == nil {
		t.Errorf("expected error resolving auth_store.json")
	}
	if _, err := ResolveLocalFilePath(filepath.Join(home, ".multigravity/auth_store.json"), ""); err == nil {
		t.Errorf("expected error resolving .multigravity/auth_store.json")
	}
}

func TestPrivateKeyHeaderDetection(t *testing.T) {
	// Create a temporary .key file containing private key banner
	tmpDir := t.TempDir()
	keyFile := filepath.Join(tmpDir, "presentation.key")
	if err := os.WriteFile(keyFile, []byte("-----BEGIN RSA PRIVATE KEY-----\nMIIEowIBAAKCAQEA...\n"), 0600); err != nil {
		t.Fatalf("failed to write dummy key file: %v", err)
	}

	f, err := os.Open(keyFile)
	if err != nil {
		t.Fatalf("failed to open dummy key file: %v", err)
	}
	defer f.Close()

	if !isPrivateKeyFileHeader(f) {
		t.Errorf("expected isPrivateKeyFileHeader to detect PEM private key banner")
	}

	// Normal text / binary should not trigger
	normFile := filepath.Join(tmpDir, "normal.key")
	if err := os.WriteFile(normFile, []byte("Keynote dummy slide data"), 0600); err != nil {
		t.Fatalf("failed to write dummy file: %v", err)
	}
	fNorm, err := os.Open(normFile)
	if err != nil {
		t.Fatalf("failed to open dummy file: %v", err)
	}
	defer fNorm.Close()

	if isPrivateKeyFileHeader(fNorm) {
		t.Errorf("expected isPrivateKeyFileHeader to be false for non-key data")
	}
}

func TestGetFileContentAndHandler(t *testing.T) {
	// Create temporary test artifact within the whitelisted brain directory
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	brainBase := filepath.Join(home, ".gemini", "antigravity", "brain")
	if err := os.MkdirAll(brainBase, 0755); err != nil {
		t.Fatal(err)
	}
	tmpDir, err := os.MkdirTemp(brainBase, "antigravity-test-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	testMD := filepath.Join(tmpDir, "implementation_plan.md")
	testMeta := filepath.Join(tmpDir, "implementation_plan.md.metadata.json")

	if err := os.WriteFile(testMD, []byte("# Test Plan\nHello world"), 0644); err != nil {
		t.Fatal(err)
	}
	metaData := `{"summary":"Test Plan Summary","requestFeedback":true,"userFacing":true}`
	if err := os.WriteFile(testMeta, []byte(metaData), 0644); err != nil {
		t.Fatal(err)
	}

	// Test GetFileContent
	res, err := GetFileContent(testMD, "")
	if err != nil {
		t.Fatalf("GetFileContent failed: %v", err)
	}
	if res.Filename != "implementation_plan.md" {
		t.Errorf("expected filename implementation_plan.md, got %s", res.Filename)
	}
	if res.Summary != "Test Plan Summary" {
		t.Errorf("expected summary 'Test Plan Summary', got %s", res.Summary)
	}
	if !res.RequestFeedback {
		t.Errorf("expected RequestFeedback true")
	}

	// Test HTTP Handler
	proxy := &Proxy{}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/files/content?uri="+testMD, nil)
	rr := httptest.NewRecorder()
	proxy.HandleFileContent(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body.String())
	}

	var jsonRes FileContentResult
	if err := json.Unmarshal(rr.Body.Bytes(), &jsonRes); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if jsonRes.Content != "# Test Plan\nHello world" {
		t.Errorf("expected content match, got %s", jsonRes.Content)
	}

	// Test HandleFileRaw
	rawReq := httptest.NewRequest(http.MethodGet, "/api/v1/files/raw?uri="+testMD, nil)
	rawRR := httptest.NewRecorder()
	proxy.HandleFileRaw(rawRR, rawReq)

	if rawRR.Code != http.StatusOK {
		t.Fatalf("expected 200 for raw file, got %d: %s", rawRR.Code, rawRR.Body.String())
	}
	if !strings.Contains(rawRR.Header().Get("Content-Disposition"), "implementation_plan.md") {
		t.Errorf("expected Content-Disposition header with filename, got: %s", rawRR.Header().Get("Content-Disposition"))
	}
	if rawRR.Header().Get("Cache-Control") != "private, no-cache" {
		t.Errorf("expected Cache-Control private, no-cache, got: %s", rawRR.Header().Get("Cache-Control"))
	}
	etag := rawRR.Header().Get("ETag")
	if etag == "" {
		t.Errorf("expected non-empty ETag header")
	}
	if rawRR.Body.String() != "# Test Plan\nHello world" {
		t.Errorf("expected raw body '# Test Plan\\nHello world', got %s", rawRR.Body.String())
	}

	// Test 304 Not Modified with If-None-Match
	req304 := httptest.NewRequest(http.MethodGet, "/api/v1/files/raw?uri="+testMD, nil)
	req304.Header.Set("If-None-Match", etag)
	rr304 := httptest.NewRecorder()
	proxy.HandleFileRaw(rr304, req304)
	if rr304.Code != http.StatusNotModified {
		t.Errorf("expected 304 Not Modified, got: %d", rr304.Code)
	}

	// Test in-place overwrite invalidates ETag even with old If-None-Match
	if err := os.WriteFile(testMD, []byte("# Test Plan v2\nUpdated content"), 0644); err != nil {
		t.Fatalf("failed to overwrite test file: %v", err)
	}
	reqUpdated := httptest.NewRequest(http.MethodGet, "/api/v1/files/raw?uri="+testMD, nil)
	reqUpdated.Header.Set("If-None-Match", etag)
	rrUpdated := httptest.NewRecorder()
	proxy.HandleFileRaw(rrUpdated, reqUpdated)
	if rrUpdated.Code != http.StatusOK {
		t.Fatalf("expected 200 OK after overwrite, got: %d", rrUpdated.Code)
	}
	if rrUpdated.Header().Get("ETag") == etag {
		t.Errorf("expected new ETag after file overwrite, still got %s", etag)
	}
	if rrUpdated.Body.String() != "# Test Plan v2\nUpdated content" {
		t.Errorf("expected updated body, got: %s", rrUpdated.Body.String())
	}

	// Test same filename in two different directories with identical content, size, and mtime gets distinct ETags
	dirA := filepath.Join(tmpDir, "dirA")
	dirB := filepath.Join(tmpDir, "dirB")
	if err := os.MkdirAll(dirA, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dirB, 0755); err != nil {
		t.Fatal(err)
	}
	fileA := filepath.Join(dirA, "pasteplus-autocam.mp4")
	fileB := filepath.Join(dirB, "pasteplus-autocam.mp4")
	samePayload := []byte("0000ftypmp42-identical-size-payload")
	if err := os.WriteFile(fileA, samePayload, 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fileB, samePayload, 0644); err != nil {
		t.Fatal(err)
	}
	fixedTime := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	if err := os.Chtimes(fileA, fixedTime, fixedTime); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(fileB, fixedTime, fixedTime); err != nil {
		t.Fatal(err)
	}

	reqA := httptest.NewRequest(http.MethodGet, "/api/v1/files/raw?uri="+url.QueryEscape(fileA), nil)
	rrA := httptest.NewRecorder()
	proxy.HandleFileRaw(rrA, reqA)
	if rrA.Code != http.StatusOK {
		t.Fatalf("expected 200 for dirA file, got %d", rrA.Code)
	}
	etagA := rrA.Header().Get("ETag")

	reqB := httptest.NewRequest(http.MethodGet, "/api/v1/files/raw?uri="+url.QueryEscape(fileB), nil)
	reqB.Header.Set("If-None-Match", etagA)
	rrB := httptest.NewRecorder()
	proxy.HandleFileRaw(rrB, reqB)
	if rrB.Code != http.StatusOK {
		t.Fatalf("expected 200 for dirB file when passing dirA ETag, got %d", rrB.Code)
	}
	if rrB.Header().Get("ETag") == etagA {
		t.Errorf("expected distinct ETags for same filename in different directories, both got %s", etagA)
	}
}

func TestHandleFileRawChineseFilename(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	// Use ~/Projects/ which is in the whitelist
	projectsBase := filepath.Join(home, "Projects")
	if err := os.MkdirAll(projectsBase, 0755); err != nil {
		t.Fatal(err)
	}
	tempDir, err := os.MkdirTemp(projectsBase, "antigravity-filetest-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tempDir)
	chineseFileName := "五矿证券转训课件测试.pptx"
	filePath := filepath.Join(tempDir, chineseFileName)
	content := []byte("PK\x03\x04test_zip_content")
	if err := os.WriteFile(filePath, content, 0644); err != nil {
		t.Fatalf("failed to write test file: %v", err)
	}

	proxy := &Proxy{}
	// Test with percent-encoded URI
	uri := "file://" + filepath.ToSlash(filepath.Join(tempDir, "五矿证券转训课件测试.pptx"))
	req := httptest.NewRequest(http.MethodGet, "/api/v1/files/raw?uri="+uri, nil)
	rr := httptest.NewRecorder()
	proxy.HandleFileRaw(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body.String())
	}
	disp := rr.Header().Get("Content-Disposition")
	if !strings.Contains(disp, "filename*=UTF-8''") {
		t.Errorf("expected RFC 5987 UTF-8 Content-Disposition header, got: %s", disp)
	}
	for i := 0; i < len(disp); i++ {
		if disp[i] < 0x20 || disp[i] > 0x7e {
			t.Fatalf("Content-Disposition must be strictly printable US-ASCII, found byte 0x%02x at %d in %q", disp[i], i, disp)
		}
	}
	if idx := strings.Index(disp, "filename*=UTF-8''"); idx >= 0 {
		decoded, err := url.PathUnescape(disp[idx+len("filename*=UTF-8''"):])
		if err != nil || decoded != chineseFileName {
			t.Errorf("filename* decoded=%q (err=%v), want %q", decoded, err, chineseFileName)
		}
	}
	if rr.Body.String() != string(content) {
		t.Errorf("expected body to match written content")
	}
}

func TestFormatContentDisposition_StrictASCIIAndRFC5987(t *testing.T) {
	cases := []struct {
		name             string
		disposition      string
		fileName         string
		wantDisp         string
		wantASCII        string
		wantDecodedUTF8  string
	}{
		{
			name:            "mixed chinese html",
			disposition:     "attachment",
			fileName:        "Article_80_雷电9_Antigravity_0刀开通GeminiPro教程.html",
			wantDisp:        "attachment",
			wantASCII:       "Article_80_9_Antigravity_0_GeminiPro.html",
			wantDecodedUTF8: "Article_80_雷电9_Antigravity_0刀开通GeminiPro教程.html",
		},
		{
			name:            "pure chinese pptx",
			disposition:     "inline",
			fileName:        "五矿证券转训课件测试.pptx",
			wantDisp:        "inline",
			wantASCII:       "file.pptx",
			wantDecodedUTF8: "五矿证券转训课件测试.pptx",
		},
		{
			name:            "pure ascii preserved",
			disposition:     "inline",
			fileName:        "discovered_cubes_full.json",
			wantDisp:        "inline",
			wantASCII:       "discovered_cubes_full.json",
			wantDecodedUTF8: "discovered_cubes_full.json",
		},
		{
			name:            "quotes semicolons and crlf sanitized",
			disposition:     "attachment",
			fileName:        "bad\"name;semi\r\n.html",
			wantDisp:        "attachment",
			wantASCII:       "bad_name_semi.html",
			wantDecodedUTF8: "bad\"name;semi.html",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := formatContentDisposition(tc.disposition, tc.fileName)
			for i := 0; i < len(got); i++ {
				if got[i] < 0x20 || got[i] > 0x7e {
					t.Fatalf("non-ASCII or control byte 0x%02x at %d in %q", got[i], i, got)
				}
			}
			wantPrefix := tc.wantDisp + `; filename="` + tc.wantASCII + `"; filename*=UTF-8''`
			if !strings.HasPrefix(got, wantPrefix) {
				t.Fatalf("got %q, want prefix %q", got, wantPrefix)
			}
			encoded := strings.TrimPrefix(got, wantPrefix)
			if strings.ContainsAny(encoded, ";\"' ") {
				t.Fatalf("filename* contains unescaped unsafe char in %q", encoded)
			}
			decoded, err := url.PathUnescape(encoded)
			if err != nil {
				t.Fatalf("PathUnescape(%q) failed: %v", encoded, err)
			}
			if decoded != tc.wantDecodedUTF8 {
				t.Fatalf("decoded=%q, want %q", decoded, tc.wantDecodedUTF8)
			}
		})
	}
}

func TestIsSafeFilePath_SymlinkAndSensitiveFiles(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}

	// 1. Check direct sensitive files rejection
	sensitiveFiles := []string{
		filepath.Join(home, ".bash_history"),
		filepath.Join(home, ".zsh_history"),
		filepath.Join(home, ".git-credentials"),
		filepath.Join(home, ".netrc"),
		filepath.Join(home, ".docker", "config.json"),
		filepath.Join(home, ".config", "gcloud", "credentials.db"),
		filepath.Join(home, ".ssh", "id_ed25519"),
		"/etc/passwd",
		"/etc/shadow",
	}

	for _, sf := range sensitiveFiles {
		if IsSafeFilePath(sf) {
			t.Errorf("expected sensitive file to be rejected: %s", sf)
		}
	}

	// 2. Test Symlink escape attempt from inside whitelisted dir
	projectsBase := filepath.Join(home, "Projects")
	if err := os.MkdirAll(projectsBase, 0755); err == nil {
		tempDir, err := os.MkdirTemp(projectsBase, "symlink-test-*")
		if err == nil {
			defer os.RemoveAll(tempDir)
			targetFile := "/etc/hosts"
			linkPath := filepath.Join(tempDir, "evil_symlink_hosts")
			if os.Symlink(targetFile, linkPath) == nil {
				if IsSafeFilePath(linkPath) {
					t.Errorf("expected symlink pointing outside whitelist to be rejected: %s -> %s", linkPath, targetFile)
				}
			}
		}
	}
}

func TestJoinUnderRejectsDotDot(t *testing.T) {
	home, _ := os.UserHomeDir()
	root := filepath.Join(home, ".gemini", "antigravity", "brain")
	if _, err := joinUnder(root, "../../../.ssh/id_rsa"); err == nil {
		t.Fatalf("expected joinUnder to reject .. escape")
	}
}

func TestAllowedWorkspaceRootsEnv(t *testing.T) {
	home, _ := os.UserHomeDir()
	t.Setenv("ALLOWED_WORKSPACE_ROOTS", filepath.Join(home, "Downloads"))
	resetWorkspaceRootsForTest()
	t.Cleanup(resetWorkspaceRootsForTest)

	if !IsSafeFilePath(filepath.Join(home, "Downloads/sample.png")) {
		t.Errorf("expected Downloads to be allowed when listed in ALLOWED_WORKSPACE_ROOTS")
	}
	if IsSafeFilePath(filepath.Join(home, "Movies/secret.mov")) {
		t.Errorf("expected Movies to remain blocked")
	}
}

func TestHandleFileRaw_JSONAndLog(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	projectsBase := filepath.Join(home, "Projects")
	tempDir, err := os.MkdirTemp(projectsBase, "antigravity-jsonlogtest-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tempDir)

	// 1. Test JSON file
	jsonFile := filepath.Join(tempDir, "discovered_cubes_full.json")
	jsonContent := `[{"symbol":"ZH123","name":"Test Cube"}]`
	if err := os.WriteFile(jsonFile, []byte(jsonContent), 0644); err != nil {
		t.Fatalf("failed to write json: %v", err)
	}

	proxy := &Proxy{}
	uriJSON := "file://" + filepath.ToSlash(jsonFile)
	reqJSON := httptest.NewRequest(http.MethodGet, "/api/v1/files/raw?uri="+uriJSON, nil)
	rrJSON := httptest.NewRecorder()
	proxy.HandleFileRaw(rrJSON, reqJSON)

	if rrJSON.Code != http.StatusOK {
		t.Fatalf("expected 200 for json download, got %d: %s", rrJSON.Code, rrJSON.Body.String())
	}
	if ct := rrJSON.Header().Get("Content-Type"); !strings.Contains(ct, "application/json") {
		t.Errorf("expected application/json, got: %s", ct)
	}
	disp := rrJSON.Header().Get("Content-Disposition")
	if !strings.Contains(disp, `filename="discovered_cubes_full.json"`) {
		t.Errorf("expected filename in Content-Disposition, got: %s", disp)
	}

	// 2. Test Log file
	logFile := filepath.Join(tempDir, "scanner.log")
	logContent := "2026-09-15 00:00:01 INFO: scan progress 92%"
	if err := os.WriteFile(logFile, []byte(logContent), 0644); err != nil {
		t.Fatalf("failed to write log: %v", err)
	}

	uriLog := "file://" + filepath.ToSlash(logFile)
	reqLog := httptest.NewRequest(http.MethodGet, "/api/v1/files/raw?uri="+uriLog, nil)
	rrLog := httptest.NewRecorder()
	proxy.HandleFileRaw(rrLog, reqLog)

	if rrLog.Code != http.StatusOK {
		t.Fatalf("expected 200 for log download, got %d: %s", rrLog.Code, rrLog.Body.String())
	}
	if ct := rrLog.Header().Get("Content-Type"); !strings.Contains(ct, "text/plain") {
		t.Errorf("expected text/plain, got: %s", ct)
	}
}

func TestIsSafeFilePath_CaseInsensitiveSensitiveDirs(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	for _, p := range []string{".aws/credentials", ".AWS/credentials", ".SSH/config", "Library/Application Support/x", "library/application support/x"} {
		if IsSafeFilePath(filepath.Join(home, p)) {
			t.Errorf("%s must be restricted", p)
		}
	}
}

func TestIsSafeFilePath_MoreCredentialStores(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	resetWorkspaceRootsForTest()
	t.Cleanup(resetWorkspaceRootsForTest)
	for _, p := range []string{".config/gh/hosts.yml", ".zshrc", ".pgpass", ".vault-token", ".azure/accessTokens.json", ".cargo/credentials.toml", ".mozilla/firefox/x/logins.json"} {
		if IsSafeFilePath(filepath.Join(home, p)) {
			t.Errorf("%s must be restricted", p)
		}
	}
	if !IsSafeFilePath(filepath.Join(home, "Desktop", "report.pdf")) {
		t.Error("ordinary Desktop file must stay readable")
	}
}

func TestGetFileContent_RejectsBinaryFiles(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	brainBase := filepath.Join(home, ".gemini", "antigravity", "brain")
	if err := os.MkdirAll(brainBase, 0755); err != nil {
		t.Fatal(err)
	}
	tmpDir, err := os.MkdirTemp(brainBase, "antigravity-bin-test-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	jpgFile := filepath.Join(tmpDir, "sample.jpg")
	// Write dummy JPEG magic bytes
	if err := os.WriteFile(jpgFile, []byte("\xFF\xD8\xFF\xE0\x00\x10JFIF\x00\x01\x01"), 0644); err != nil {
		t.Fatal(err)
	}

	// 1. GetFileContent must reject .jpg
	_, err = GetFileContent(jpgFile, "")
	if err == nil {
		t.Fatalf("expected GetFileContent to reject binary .jpg file, got nil error")
	}
	if !strings.Contains(err.Error(), "binary file") {
		t.Errorf("expected error mentioning binary file, got: %v", err)
	}

	// 2. HandleFileContent HTTP handler must return 404/error instead of 200
	proxy := &Proxy{}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/files/content?uri="+jpgFile, nil)
	rr := httptest.NewRecorder()
	proxy.HandleFileContent(rr, req)
	if rr.Code == http.StatusOK {
		t.Fatalf("expected HTTP error for binary file content request, got 200: %s", rr.Body.String())
	}

	// 3. HandleFileRaw must still succeed and stream the image
	rawReq := httptest.NewRequest(http.MethodGet, "/api/v1/files/raw?uri="+jpgFile, nil)
	rawRR := httptest.NewRecorder()
	proxy.HandleFileRaw(rawRR, rawReq)
	if rawRR.Code != http.StatusOK {
		t.Fatalf("expected 200 for HandleFileRaw on .jpg, got %d", rawRR.Code)
	}
	if ct := rawRR.Header().Get("Content-Type"); ct != "image/jpeg" {
		t.Errorf("expected Content-Type image/jpeg, got: %s", ct)
	}
}

func TestIsSafeFilePath_CockpitAndToolCredentialsAndXmlSandbox(t *testing.T) {
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	resetWorkspaceRootsForTest()
	t.Cleanup(resetWorkspaceRootsForTest)

	blocked := []string{
		".antigravity_cockpit/secure-account-storage.key",
		".cockpit-tools/accounts.json",
		".hal9000/cf_tunnel.json",
		".claude/credentials.json",
		".codex/auth.json",
		".cursor/state.vscdb",
		".gemini/antigravity/mcp_config.json",
		".gemini/settings.json",
		".gemini/config/config.json",
		".gitconfig",
		"Library/Cookies/Cookies.binarycookies",
		"Library/Safari/History.db",
		"Library/Messages/chat.db",
		"Desktop/release.keystore",
		"Desktop/admin_token",
		"Desktop/private.key",
	}
	for _, rel := range blocked {
		if IsSafeFilePath(filepath.Join(home, rel)) {
			t.Errorf("expected %s to be blocked by IsSafeFilePath", rel)
		}
	}

	// Ordinary presentation .key file without sensitive keywords must remain allowed.
	if !IsSafeFilePath(filepath.Join(home, "Desktop", "deck.key")) {
		t.Error("expected ordinary presentation Desktop/deck.key to remain allowed")
	}

	// Verify HandleFileRaw forces attachment + sandbox CSP on .xml files (SEC-04).
	desktopDir := filepath.Join(home, "Desktop")
	if err := os.MkdirAll(desktopDir, 0755); err != nil {
		t.Fatal(err)
	}
	xmlFile := filepath.Join(desktopDir, "payload.xml")
	if err := os.WriteFile(xmlFile, []byte(`<?xml version="1.0"?><svg xmlns="http://www.w3.org/2000/svg"/>`), 0644); err != nil {
		t.Fatal(err)
	}

	p := &Proxy{}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/files/raw?uri="+xmlFile, nil)
	rr := httptest.NewRecorder()
	p.HandleFileRaw(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200 for HandleFileRaw on .xml, got %d", rr.Code)
	}
	if cd := rr.Header().Get("Content-Disposition"); !strings.HasPrefix(cd, "attachment") {
		t.Errorf("expected Content-Disposition attachment for .xml, got %q", cd)
	}
	if csp := rr.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "sandbox") {
		t.Errorf("expected Content-Security-Policy containing 'sandbox' for .xml, got %q", csp)
	}
}

func TestTempDirReadableFilesAndWorkspaceConfinement(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("ALLOWED_WORKSPACE_ROOTS", "")
	t.Setenv("MULTIGRAVITY_ALLOWED_WORKSPACE_ROOTS", "")
	resetWorkspaceRootsForTest()
	t.Cleanup(resetWorkspaceRootsForTest)

	// Prepare temp directories to test: os.TempDir() (via t.TempDir()) and /tmp on Unix.
	tmpDirs := []string{t.TempDir()}
	if runtime.GOOS != "windows" {
		slashTmpDir, err := os.MkdirTemp("/tmp", "mgy-tmp-readable-*")
		if err != nil {
			t.Fatalf("failed to create dir in /tmp: %v", err)
		}
		t.Cleanup(func() { _ = os.RemoveAll(slashTmpDir) })
		tmpDirs = append(tmpDirs, slashTmpDir)
	}

	p := &Proxy{}
	videoBytes := []byte("\x00\x00\x00\x18ftypmp42\x00\x00\x00\x00mp42isom")

	for _, dir := range tmpDirs {
		mp4Path := filepath.Join(dir, "minimax_h3_preview.mp4")
		if err := os.WriteFile(mp4Path, videoBytes, 0o644); err != nil {
			t.Fatalf("failed to write temp mp4: %v", err)
		}

		// Temp dirs remain outside workspace roots (validateWorkspaceDir / IsSafeFilePath must reject them).
		if IsSafeFilePath(mp4Path) {
			t.Errorf("expected temp file %s to remain outside workspace roots", mp4Path)
		}
		if _, err := validateWorkspaceDir(dir, true); err == nil {
			t.Errorf("expected validateWorkspaceDir to reject temp dir %s", dir)
		}

		// Read-only file preview/download must allow regular non-sensitive files in temp dirs.
		if !IsSafeReadableFilePath(mp4Path) {
			t.Fatalf("expected temp video %s to be readable", mp4Path)
		}

		for _, rawURI := range []string{mp4Path, "file://" + filepath.ToSlash(mp4Path)} {
			req := httptest.NewRequest(http.MethodGet, "/api/v1/files/raw?uri="+url.QueryEscape(rawURI), nil)
			rr := httptest.NewRecorder()
			p.HandleFileRaw(rr, req)
			if rr.Code != http.StatusOK {
				t.Fatalf("expected 200 downloading %s, got %d: %s", rawURI, rr.Code, rr.Body.String())
			}
			if ct := rr.Header().Get("Content-Type"); ct != "video/mp4" {
				t.Errorf("expected Content-Type video/mp4 for %s, got %q", rawURI, ct)
			}
			if rr.Body.String() != string(videoBytes) {
				t.Errorf("downloaded bytes mismatch for %s", rawURI)
			}
		}

		// Verify HTTP Range requests work cleanly for video streaming.
		rangeReq := httptest.NewRequest(http.MethodGet, "/api/v1/files/raw?uri="+url.QueryEscape(mp4Path), nil)
		rangeReq.Header.Set("Range", "bytes=4-11")
		rangeRR := httptest.NewRecorder()
		p.HandleFileRaw(rangeRR, rangeReq)
		if rangeRR.Code != http.StatusPartialContent {
			t.Fatalf("expected 206 Partial Content for range request on %s, got %d", mp4Path, rangeRR.Code)
		}
		if rangeRR.Body.String() != "ftypmp42" {
			t.Errorf("expected range body ftypmp42, got %q", rangeRR.Body.String())
		}

		// Text content preview should also work for non-sensitive files in temp dir.
		txtPath := filepath.Join(dir, "notes.txt")
		if err := os.WriteFile(txtPath, []byte("verify ok"), 0o644); err != nil {
			t.Fatal(err)
		}
		res, err := GetFileContent(txtPath, "")
		if err != nil {
			t.Fatalf("expected GetFileContent to allow temp text file %s: %v", txtPath, err)
		}
		if res.Content != "verify ok" {
			t.Errorf("unexpected GetFileContent body: %q", res.Content)
		}

		// Sensitive filenames inside temp dir must still be rejected.
		for _, badName := range []string{".env", "server.key", "id_rsa", "secrets.json", "cert.pem"} {
			badPath := filepath.Join(dir, badName)
			if err := os.WriteFile(badPath, []byte("secret"), 0o600); err != nil {
				t.Fatal(err)
			}
			if IsSafeReadableFilePath(badPath) {
				t.Errorf("expected sensitive temp file %s to be rejected", badPath)
			}
			req := httptest.NewRequest(http.MethodGet, "/api/v1/files/raw?uri="+url.QueryEscape(badPath), nil)
			rr := httptest.NewRecorder()
			p.HandleFileRaw(rr, req)
			if rr.Code != http.StatusForbidden {
				t.Errorf("expected 403 for sensitive temp file %s, got %d", badPath, rr.Code)
			}
		}

		// Symlink inside temp dir pointing outside allowed roots must be rejected.
		if runtime.GOOS != "windows" {
			linkPath := filepath.Join(dir, "escape.mp4")
			if err := os.Symlink("/etc/hosts", linkPath); err == nil {
				if IsSafeReadableFilePath(linkPath) {
					t.Errorf("expected temp symlink %s -> /etc/hosts to be rejected", linkPath)
				}
				req := httptest.NewRequest(http.MethodGet, "/api/v1/files/raw?uri="+url.QueryEscape(linkPath), nil)
				rr := httptest.NewRecorder()
				p.HandleFileRaw(rr, req)
				if rr.Code != http.StatusForbidden {
					t.Errorf("expected 403 for temp symlink escape %s, got %d", linkPath, rr.Code)
				}
			}
		}
	}

	// Explicit ALLOWED_WORKSPACE_ROOTS must override default temp dir access.
	downloadsDir := filepath.Join(home, "Downloads")
	if err := os.MkdirAll(downloadsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ALLOWED_WORKSPACE_ROOTS", downloadsDir)
	resetWorkspaceRootsForTest()

	mp4InTmp := filepath.Join(tmpDirs[0], "minimax_h3_preview.mp4")
	if IsSafeReadableFilePath(mp4InTmp) {
		t.Errorf("expected temp file %s to be blocked when ALLOWED_WORKSPACE_ROOTS is explicitly set", mp4InTmp)
	}
	reqBlocked := httptest.NewRequest(http.MethodGet, "/api/v1/files/raw?uri="+url.QueryEscape(mp4InTmp), nil)
	rrBlocked := httptest.NewRecorder()
	p.HandleFileRaw(rrBlocked, reqBlocked)
	if rrBlocked.Code != http.StatusForbidden {
		t.Errorf("expected 403 when ALLOWED_WORKSPACE_ROOTS excludes temp dir, got %d", rrBlocked.Code)
	}
}

func TestResolveLocalFilePathFragmentsQueriesAndLineLocators(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("ALLOWED_WORKSPACE_ROOTS", "")
	t.Setenv("MULTIGRAVITY_ALLOWED_WORKSPACE_ROOTS", "")
	resetWorkspaceRootsForTest()
	t.Cleanup(resetWorkspaceRootsForTest)

	docsDir := filepath.Join(home, "Projects", "demo", "private-docs")
	if err := os.MkdirAll(docsDir, 0o755); err != nil {
		t.Fatal(err)
	}

	guidePath := filepath.Join(docsDir, "relay_pool_and_e2ee_ops_guide.md")
	const guideBody = "# Relay Pool & E2EE Ops Guide\nSection 9\n"
	if err := os.WriteFile(guidePath, []byte(guideBody), 0o644); err != nil {
		t.Fatal(err)
	}

	hashFilePath := filepath.Join(docsDir, "Report #1.md")
	const hashBody = "# Report #1\n"
	if err := os.WriteFile(hashFilePath, []byte(hashBody), 0o644); err != nil {
		t.Fatal(err)
	}

	envPath := filepath.Join(docsDir, ".env")
	if err := os.WriteFile(envPath, []byte("SECRET=1\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	p := &Proxy{}

	// 1. Standard file:// URI with GitHub-style line range fragment (#L748-L779), query, and :line locators
	guideCases := []string{
		"file://" + filepath.ToSlash(guidePath) + "#L748-L779",
		"file://" + filepath.ToSlash(guidePath) + "#section-9",
		"file://" + filepath.ToSlash(guidePath) + "?v=1#L748-L779",
		"file://" + filepath.ToSlash(guidePath) + "%23L748-L779",
		guidePath + "#L748-L779",
		guidePath + ":748",
		guidePath + ":748:12",
		guidePath + ":L748-L779",
	}
	for _, rawURI := range guideCases {
		got, err := ResolveLocalFilePath(rawURI, "test-cascade")
		if err != nil {
			t.Fatalf("ResolveLocalFilePath(%q) failed: %v", rawURI, err)
		}
		if got != guidePath {
			t.Errorf("ResolveLocalFilePath(%q) = %q, want %q", rawURI, got, guidePath)
		}

		req := httptest.NewRequest(http.MethodGet, "/api/v1/files/content?uri="+url.QueryEscape(rawURI)+"&cascade_id=test-cascade", nil)
		rr := httptest.NewRecorder()
		p.HandleFileContent(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("HandleFileContent(%q) returned %d: %s", rawURI, rr.Code, rr.Body.String())
		}
		var res FileContentResult
		if err := json.Unmarshal(rr.Body.Bytes(), &res); err != nil {
			t.Fatalf("HandleFileContent(%q) invalid json: %v", rawURI, err)
		}
		if res.Content != guideBody {
			t.Errorf("HandleFileContent(%q) content = %q, want %q", rawURI, res.Content, guideBody)
		}
		if res.Filename != "relay_pool_and_e2ee_ops_guide.md" {
			t.Errorf("HandleFileContent(%q) filename = %q", rawURI, res.Filename)
		}
	}

	// 2. Real filenames containing '#' (percent-encoded or pre-unescaped, with or without #L fragment)
	hashCases := []string{
		"file://" + filepath.ToSlash(filepath.Join(docsDir, "Report%20%231.md")),
		"file://" + filepath.ToSlash(filepath.Join(docsDir, "Report%20%231.md")) + "#L10-L20",
		"file://" + filepath.ToSlash(hashFilePath),
		"file://" + filepath.ToSlash(hashFilePath) + "#L10-L20",
		hashFilePath,
		hashFilePath + "#L10-L20",
	}
	for _, rawURI := range hashCases {
		got, err := ResolveLocalFilePath(rawURI, "")
		if err != nil {
			t.Fatalf("ResolveLocalFilePath(%q) failed: %v", rawURI, err)
		}
		if got != hashFilePath {
			t.Errorf("ResolveLocalFilePath(%q) = %q, want %q", rawURI, got, hashFilePath)
		}
		res, err := GetFileContent(rawURI, "")
		if err != nil {
			t.Fatalf("GetFileContent(%q) failed: %v", rawURI, err)
		}
		if res.Content != hashBody {
			t.Errorf("GetFileContent(%q) content = %q, want %q", rawURI, res.Content, hashBody)
		}
	}

	// 3. Static artifact & bare filename with cascadeID + fragment
	gotStatic, err := ResolveLocalFilePath("/static/artifacts/casc-99/plan.md#L1-L20", "")
	if err != nil {
		t.Fatalf("static artifact with fragment failed: %v", err)
	}
	wantStatic := filepath.Join(home, ".gemini", "antigravity", "brain", "casc-99", "plan.md")
	if gotStatic != wantStatic {
		t.Errorf("got %q, want %q", gotStatic, wantStatic)
	}

	gotBare, err := ResolveLocalFilePath("implementation_plan.md#L5-L12", "casc-99")
	if err != nil {
		t.Fatalf("bare filename with fragment failed: %v", err)
	}
	wantBare := filepath.Join(home, ".gemini", "antigravity", "brain", "casc-99", "implementation_plan.md")
	if gotBare != wantBare {
		t.Errorf("got %q, want %q", gotBare, wantBare)
	}

	// 4. Security: fragments must never bypass sensitive file restrictions
	unsafeCases := []string{
		"file://" + filepath.ToSlash(envPath) + "#L1-L5",
		"file://" + filepath.ToSlash(envPath) + "#safe.md",
		"file:///etc/passwd#L1-L5",
		"file://" + filepath.ToSlash(filepath.Join(home, ".ssh", "id_rsa")) + "#notes.md",
	}
	for _, rawURI := range unsafeCases {
		if got, err := ResolveLocalFilePath(rawURI, ""); err == nil {
			t.Errorf("expected ResolveLocalFilePath(%q) to reject sensitive path, got %q", rawURI, got)
		}
	}
}

func TestHasPathPrefixForOS_CaseSensitivity(t *testing.T) {
	cases := []struct {
		name   string
		goos   string
		path   string
		prefix string
		sep    string
		want   bool
	}{
		{"windows_drive_case_diff", "windows", `c:\users\alice\yiju_9000`, `C:\Users\Alice\`, `\`, true},
		{"windows_exact_dir_case_diff", "windows", `d:\yiju_9000`, `D:\Yiju_9000\`, `\`, true},
		{"windows_sibling_prefix_rejected", "windows", `d:\yiju_9000_evil`, `D:\yiju_9000\`, `\`, false},
		{"darwin_case_diff", "darwin", "/Users/Hal9000/yiju_9000", "/Users/hal9000/", "/", true},
		{"darwin_sibling_prefix_rejected", "darwin", "/Volumes/SSD/yiju_9000_other", "/Volumes/SSD/yiju_9000/", "/", false},
		{"linux_case_sensitive_reject", "linux", "/home/Alice/yiju_9000", "/home/alice/", "/", false},
		{"linux_exact_match", "linux", "/data/yiju_9000", "/data/yiju_9000/", "/", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := hasPathPrefixForOS(tc.goos, tc.path, tc.prefix, tc.sep); got != tc.want {
				t.Errorf("hasPathPrefixForOS(%q, %q, %q, %q) = %v, want %v", tc.goos, tc.path, tc.prefix, tc.sep, got, tc.want)
			}
		})
	}
}

func TestIsBlockedAutoWorkspaceRoot(t *testing.T) {
	blocked := []string{
		"/",
		"/etc",
		"/etc/nginx",
		"/private/etc",
		"/System/Library",
		"/proc",
		"/sys",
		"/dev",
		"/tmp",
		"/var",
		"/Users",
		"/Volumes",
		os.TempDir(),
		"C:\\",
		"D:\\",
		"C:\\Windows",
		"C:\\Windows\\System32",
		"C:\\Users",
		"/Users/alice/.ssh",
		"/Users/alice/.hal9000/yiju_9000",
	}
	for _, p := range blocked {
		if !isBlockedAutoWorkspaceRoot(p) {
			t.Errorf("expected %q to be blocked as auto workspace root", p)
		}
	}

	allowed := []string{
		"/Volumes/ExternalSSD/yiju_9000",
		"/data/yiju_9000",
		"/opt/apps/yiju_9000",
		"D:\\yiju_9000",
		"E:\\Projects\\yiju_9000",
	}
	for _, p := range allowed {
		if isBlockedAutoWorkspaceRoot(p) {
			t.Errorf("expected %q to be allowed as auto workspace root", p)
		}
	}
}

func TestFilePathToURI_WindowsAndUNC(t *testing.T) {
	if got := filePathToURI("D:/Projects/yiju_9000"); got != "file:///D:/Projects/yiju_9000" {
		t.Errorf("got %q, want file:///D:/Projects/yiju_9000", got)
	}
	if got := filePathToURI("//wsl.localhost/Ubuntu/home/alice/yiju_9000"); got != "file://wsl.localhost/Ubuntu/home/alice/yiju_9000" {
		t.Errorf("got %q, want file://wsl.localhost/Ubuntu/home/alice/yiju_9000", got)
	}
}

func TestAutoRegisteredWorkspaceRoots_GeminiConfigAndWorkspaceStorage(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("APPDATA", "")
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", "")
	t.Setenv("ALLOWED_WORKSPACE_ROOTS", "")
	t.Setenv("MULTIGRAVITY_ALLOWED_WORKSPACE_ROOTS", "")
	resetWorkspaceRootsForTest()
	t.Cleanup(resetWorkspaceRootsForTest)

	// External directories completely outside $HOME (simulates D:\, /Volumes/SSD, /data)
	extRoot := t.TempDir()
	projA := filepath.Join(extRoot, "yiju_9000")
	projA2 := filepath.Join(extRoot, "yiju_9000_sub")
	projB := filepath.Join(extRoot, "legacy_ws_proj")
	projSymTarget := filepath.Join(extRoot, "symlink_target_proj")
	unregistered := filepath.Join(extRoot, "unregistered_secret")
	for _, d := range []string{projA, projA2, projB, projSymTarget, unregistered} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	readmeA := filepath.Join(projA, "README.md")
	envA := filepath.Join(projA, ".env")
	if err := os.WriteFile(readmeA, []byte("# yiju_9000\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(envA, []byte("SECRET=1\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Register multi-folder project (projA + projA2) and a malicious /etc entry in ~/.gemini/config/projects/
	cfgDir := filepath.Join(home, ".gemini", "config", "projects")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	projAJSON := `{
		"id": "yiju-project-id",
		"name": "yiju_9000",
		"projectResources": {
			"resources": [
				{"folderUri": "` + filePathToURI(projA) + `"},
				{"gitFolder": {"folderUri": "` + filePathToURI(projA2) + `"}}
			]
		}
	}`
	if err := os.WriteFile(filepath.Join(cfgDir, "yiju-project-id.json"), []byte(projAJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfgDir, "bad-etc.json"), []byte(`{"id":"bad-etc","name":"etc","projectResources":{"resources":[{"folderUri":"file:///etc"}]}}`), 0o644); err != nil {
		t.Fatal(err)
	}

	// Register symlink project inside $HOME pointing to external volume
	var linkedProj string
	if runtime.GOOS != "windows" {
		linkedProj = filepath.Join(home, "Projects", "linked-yiju")
		if err := os.MkdirAll(filepath.Dir(linkedProj), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(projSymTarget, linkedProj); err != nil {
			t.Fatal(err)
		}
		symJSON := `{"id":"sym-id","name":"linked-yiju","projectResources":{"resources":[{"folderUri":"` + filePathToURI(linkedProj) + `"}]}}`
		if err := os.WriteFile(filepath.Join(cfgDir, "sym-id.json"), []byte(symJSON), 0o644); err != nil {
			t.Fatal(err)
		}
		// Symlink inside projA escaping to unregistered directory must still be blocked
		if err := os.Symlink(unregistered, filepath.Join(projA, "escape_link")); err != nil {
			t.Fatal(err)
		}
	}

	// Register projB via workspaceStorage/*/workspace.json
	wsStorageDir := filepath.Join(home, ".config", "Antigravity", "User", "workspaceStorage", "hash-proj-b")
	if err := os.MkdirAll(wsStorageDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wsStorageDir, "workspace.json"), []byte(`{"folder":"`+filePathToURI(projB)+`"}`), 0o644); err != nil {
		t.Fatal(err)
	}

	resetWorkspaceRootsForTest()

	// 1. Registered external projects must pass validateWorkspaceDir & file checks
	for _, d := range []string{projA, projA2, projB} {
		if _, err := validateWorkspaceDir(d, true); err != nil {
			t.Errorf("expected registered external project %q to pass validateWorkspaceDir, got: %v", d, err)
		}
		if _, err := validateWorkspaceDir(filePathToURI(d), true); err != nil {
			t.Errorf("expected registered external project URI %q to pass validateWorkspaceDir, got: %v", filePathToURI(d), err)
		}
	}
	if linkedProj != "" {
		if _, err := validateWorkspaceDir(linkedProj, true); err != nil {
			t.Errorf("expected registered symlinked project %q to pass validateWorkspaceDir, got: %v", linkedProj, err)
		}
	}

	// Regular files inside registered external project must be readable, while secrets remain blocked
	if !IsSafeFilePath(readmeA) || !IsSafeReadableFilePath(readmeA) {
		t.Errorf("expected regular file %q in registered external project to be allowed", readmeA)
	}
	if IsSafeFilePath(envA) || IsSafeReadableFilePath(envA) {
		t.Errorf("expected sensitive file %q in registered external project to stay blocked", envA)
	}
	if runtime.GOOS != "windows" {
		if IsSafeFilePath(filepath.Join(projA, "escape_link")) {
			t.Errorf("expected symlink inside registered project escaping to unregistered dir to be blocked")
		}
	}

	// 2. Unregistered external directory and blocked system roots must remain rejected
	if _, err := validateWorkspaceDir(unregistered, true); err == nil {
		t.Errorf("expected unregistered external dir %q to be rejected", unregistered)
	}
	if runtime.GOOS != "windows" {
		if _, err := validateWorkspaceDir("/etc", true); err == nil {
			t.Errorf("expected /etc to remain rejected even if listed in project config")
		}
	}

	// 3. Explicit ALLOWED_WORKSPACE_ROOTS must still strictly override auto-registered projects
	t.Setenv("ALLOWED_WORKSPACE_ROOTS", filepath.Join(home, "OnlyHere"))
	resetWorkspaceRootsForTest()
	if _, err := validateWorkspaceDir(projA, true); err == nil {
		t.Errorf("expected explicit ALLOWED_WORKSPACE_ROOTS to override auto-registered external project %q", projA)
	}
}

func TestHandleFileContentAndRaw_CascadeRelativeAndRepoRootPaths(t *testing.T) {
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("APPDATA", "")
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", "")
	t.Setenv("ALLOWED_WORKSPACE_ROOTS", "")
	t.Setenv("MULTIGRAVITY_ALLOWED_WORKSPACE_ROOTS", "")
	resetWorkspaceRootsForTest()
	t.Cleanup(resetWorkspaceRootsForTest)

	// Set up two distinct repos: one as process CWD (must NEVER be read for another chat's workspace)
	// and one as the conversation's actual workspace.
	cwdRepo := filepath.Join(home, "Projects", "wrong-cwd-repo")
	chatRepo := filepath.Join(home, "Projects", "my-app")
	docsDir := filepath.Join(chatRepo, "docs")
	for _, d := range []string{cwdRepo, docsDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	if err := os.WriteFile(filepath.Join(cwdRepo, "AGENTS.md"), []byte("# WRONG CWD AGENTS\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	const wantAgents = "# RIGHT CHAT AGENTS\n"
	const wantGuide = "# Guide\nSection 1\n"
	const wantBrainPlan = "# Brain Implementation Plan\n"
	if err := os.WriteFile(filepath.Join(chatRepo, "AGENTS.md"), []byte(wantAgents), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(docsDir, "guide.md"), []byte(wantGuide), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(chatRepo, ".env"), []byte("SECRET=topsecret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(chatRepo, "implementation_plan.md"), []byte("# Repo Plan\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		if err := os.Symlink("/etc/hosts", filepath.Join(chatRepo, "escape_hosts.md")); err != nil {
			t.Fatal(err)
		}
	}

	const cascadeID = "11111111-2222-3333-4444-555555555555"
	const metaOnlyCascadeID = "66666666-7777-8888-9999-aaaaaaaaaaaa"
	const noWorkspaceCascadeID = "bbbbbbbb-cccc-dddd-eeee-ffffffffffff"

	brainDir := filepath.Join(home, ".gemini", "antigravity", "brain", cascadeID)
	if err := os.MkdirAll(brainDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(brainDir, "implementation_plan.md"), []byte(wantBrainPlan), 0o644); err != nil {
		t.Fatal(err)
	}

	// Switch CWD to cwdRepo to prove conversation relative paths ignore gateway CWD.
	origWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(cwdRepo); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(origWD) })

	chatRepoURI := filePathToURI(chatRepo)
	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories") {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"trajectorySummaries": map[string]interface{}{
				cascadeID: map[string]interface{}{
					"workspaces": []map[string]interface{}{{"workspaceFolderAbsoluteUri": chatRepoURI}},
				},
				metaOnlyCascadeID: map[string]interface{}{
					"trajectoryMetadata": map[string]interface{}{
						"workspaceUris": []string{chatRepoURI},
					},
				},
				noWorkspaceCascadeID: map[string]interface{}{},
			},
		})
	})

	// 1. All relative, bare, repo-root, file://, and fragment variants resolve to chatRepo (NOT cwdRepo).
	okCases := []struct {
		uri      string
		cid      string
		wantBody string
		wantName string
	}{
		{"AGENTS.md", cascadeID, wantAgents, "AGENTS.md"},
		{"AGENTS.md#L1-L5", cascadeID, wantAgents, "AGENTS.md"},
		{"AGENTS.md:1", cascadeID, wantAgents, "AGENTS.md"},
		{"./AGENTS.md", cascadeID, wantAgents, "AGENTS.md"},
		{"./AGENTS.md#L1-L5", cascadeID, wantAgents, "AGENTS.md"},
		{"/AGENTS.md", cascadeID, wantAgents, "AGENTS.md"},
		{"file:///AGENTS.md", cascadeID, wantAgents, "AGENTS.md"},
		{"file://AGENTS.md", cascadeID, wantAgents, "AGENTS.md"},
		{"file://./AGENTS.md", cascadeID, wantAgents, "AGENTS.md"},
		{"my-app/AGENTS.md", cascadeID, wantAgents, "AGENTS.md"},
		{"docs/guide.md", cascadeID, wantGuide, "guide.md"},
		{"./docs/guide.md#section-1", cascadeID, wantGuide, "guide.md"},
		{"/docs/guide.md#L1-L2", cascadeID, wantGuide, "guide.md"},
		{"file:///docs/guide.md", cascadeID, wantGuide, "guide.md"},
		// trajectoryMetadata.workspaceUris fallback works even when workspaces[] is omitted.
		{"./AGENTS.md", metaOnlyCascadeID, wantAgents, "AGENTS.md"},
		// Brain artifact still takes priority over same-named file in workspace.
		{"implementation_plan.md", cascadeID, wantBrainPlan, "implementation_plan.md"},
	}

	for _, tc := range okCases {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/files/content?uri="+url.QueryEscape(tc.uri)+"&cascade_id="+tc.cid, nil)
		rr := httptest.NewRecorder()
		p.HandleFileContent(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("HandleFileContent(%q, %s) status=%d body=%s", tc.uri, tc.cid, rr.Code, rr.Body.String())
		}
		var res FileContentResult
		if err := json.Unmarshal(rr.Body.Bytes(), &res); err != nil {
			t.Fatalf("HandleFileContent(%q) invalid json: %v", tc.uri, err)
		}
		if res.Content != tc.wantBody || res.Filename != tc.wantName {
			t.Errorf("HandleFileContent(%q) = (%q, %q), want (%q, %q)", tc.uri, res.Filename, res.Content, tc.wantName, tc.wantBody)
		}

		rawReq := httptest.NewRequest(http.MethodGet, "/api/v1/files/raw?uri="+url.QueryEscape(tc.uri)+"&cascade_id="+tc.cid, nil)
		rawRR := httptest.NewRecorder()
		p.HandleFileRaw(rawRR, rawReq)
		if rawRR.Code != http.StatusOK {
			t.Fatalf("HandleFileRaw(%q, %s) status=%d body=%s", tc.uri, tc.cid, rawRR.Code, rawRR.Body.String())
		}
		if rawRR.Body.String() != tc.wantBody {
			t.Errorf("HandleFileRaw(%q) body=%q, want %q", tc.uri, rawRR.Body.String(), tc.wantBody)
		}
	}

	// 2. Non-existent benign relative files return 404 (not 403), even when CWD is "/" on Unix.
	if runtime.GOOS != "windows" {
		if err := os.Chdir("/"); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		uri string
		cid string
	}{
		{"./missing.md", cascadeID},
		{"./AGENTS.md", noWorkspaceCascadeID},
	} {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/files/content?uri="+url.QueryEscape(tc.uri)+"&cascade_id="+tc.cid, nil)
		rr := httptest.NewRecorder()
		p.HandleFileContent(rr, req)
		if rr.Code != http.StatusNotFound {
			t.Errorf("HandleFileContent(%q, %s) expected 404 not found, got %d: %s", tc.uri, tc.cid, rr.Code, rr.Body.String())
		}
		if strings.Contains(rr.Body.String(), "access to file is restricted") {
			t.Errorf("HandleFileContent(%q, %s) should not report restricted for missing benign file: %s", tc.uri, tc.cid, rr.Body.String())
		}
	}

	// 3. Security: traversal, sensitive files, symlinks escaping workspace, and system paths must return 403.
	forbiddenURIs := []string{
		"../../etc/passwd",
		"../wrong-cwd-repo/AGENTS.md",
		".env",
		"./.env",
		"/.env",
		"file:///.env",
		"./.env.local",
		"/etc/passwd",
		"file:///etc/passwd",
		filepath.Join(home, ".codex", "AGENTS.md"),
	}
	if runtime.GOOS != "windows" {
		forbiddenURIs = append(forbiddenURIs, "./escape_hosts.md", "escape_hosts.md", "/escape_hosts.md")
	}
	for _, badURI := range forbiddenURIs {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/files/content?uri="+url.QueryEscape(badURI)+"&cascade_id="+cascadeID, nil)
		rr := httptest.NewRecorder()
		p.HandleFileContent(rr, req)
		if rr.Code != http.StatusForbidden {
			t.Errorf("HandleFileContent(%q) expected 403 Forbidden, got %d: %s", badURI, rr.Code, rr.Body.String())
		}

		rawReq := httptest.NewRequest(http.MethodGet, "/api/v1/files/raw?uri="+url.QueryEscape(badURI)+"&cascade_id="+cascadeID, nil)
		rawRR := httptest.NewRecorder()
		p.HandleFileRaw(rawRR, rawReq)
		if rawRR.Code != http.StatusForbidden {
			t.Errorf("HandleFileRaw(%q) expected 403 Forbidden, got %d: %s", badURI, rawRR.Code, rawRR.Body.String())
		}
	}

	// 4. External workspace outside $HOME (e.g. D:\ or /Volumes) bound to a cascade also resolves relative & absolute links.
	extDir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	extRepo := filepath.Join(extDir, "ext-app")
	if err := os.MkdirAll(extRepo, 0o755); err != nil {
		t.Fatal(err)
	}
	const wantExtAgents = "# EXTERNAL AGENTS\n"
	extAgentsPath := filepath.Join(extRepo, "AGENTS.md")
	if err := os.WriteFile(extAgentsPath, []byte(wantExtAgents), 0o644); err != nil {
		t.Fatal(err)
	}
	const extCascadeID = "77777777-8888-9999-aaaa-bbbbbbbbbbbb"
	extProxy := fakeLSWithWorkspace(t, extCascadeID, filePathToURI(extRepo))
	for _, u := range []string{"AGENTS.md", "./AGENTS.md", "/AGENTS.md", filePathToURI(extAgentsPath)} {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/files/content?uri="+url.QueryEscape(u)+"&cascade_id="+extCascadeID, nil)
		rr := httptest.NewRecorder()
		extProxy.HandleFileContent(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("external workspace HandleFileContent(%q) status=%d body=%s", u, rr.Code, rr.Body.String())
		}
		var res FileContentResult
		if err := json.Unmarshal(rr.Body.Bytes(), &res); err != nil {
			t.Fatalf("external workspace invalid json: %v", err)
		}
		if res.Content != wantExtAgents {
			t.Errorf("external workspace HandleFileContent(%q) content=%q, want %q", u, res.Content, wantExtAgents)
		}
	}

	// 5. Explicit ALLOWED_WORKSPACE_ROOTS must still block workspaces outside it.
	onlyDir := filepath.Join(home, "OnlyHere")
	if err := os.MkdirAll(onlyDir, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ALLOWED_WORKSPACE_ROOTS", onlyDir)
	resetWorkspaceRootsForTest()

	reqBlocked := httptest.NewRequest(http.MethodGet, "/api/v1/files/content?uri="+url.QueryEscape("/AGENTS.md")+"&cascade_id="+cascadeID, nil)
	rrBlocked := httptest.NewRecorder()
	p.HandleFileContent(rrBlocked, reqBlocked)
	if rrBlocked.Code != http.StatusForbidden {
		t.Errorf("expected 403 when ALLOWED_WORKSPACE_ROOTS excludes cascade workspace, got %d: %s", rrBlocked.Code, rrBlocked.Body.String())
	}
}

func TestParseLocalWorkspaceURIs(t *testing.T) {
	got := parseLocalWorkspaceURIs(`["file:///a/b", " file:///c/d "]`)
	if len(got) != 2 || got[0] != "file:///a/b" || got[1] != "file:///c/d" {
		t.Fatalf("unexpected JSON array parse: %#v", got)
	}
	gotSingle := parseLocalWorkspaceURIs(`"file:///only/one"`)
	if len(gotSingle) != 1 || gotSingle[0] != "file:///only/one" {
		t.Fatalf("unexpected JSON string parse: %#v", gotSingle)
	}
	gotPlain := parseLocalWorkspaceURIs("file:///plain/path")
	if len(gotPlain) != 1 || gotPlain[0] != "file:///plain/path" {
		t.Fatalf("unexpected plain parse: %#v", gotPlain)
	}
	if empty := parseLocalWorkspaceURIs("   "); len(empty) != 0 {
		t.Fatalf("expected empty slice, got %#v", empty)
	}
}

func TestResolveLocalFilePath_DoesNotHijackArbitraryBrainPathsOrBrainHome(t *testing.T) {
	// Test both a plain "$HOME" containing "/brain/" and a sandboxed "$HOME" nested
	// under "/.gemini/antigravity/brain/" (e.g. agent scratch homes).
	cases := []struct {
		name      string
		homeParts []string
	}{
		{"plain_brain_home", []string{"fake", "brain", "home"}},
		{"nested_antigravity_brain_home", []string{".gemini", "antigravity", "brain", "session-1", "scratch", "home"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			home := filepath.Join(append([]string{root}, tc.homeParts...)...)
			if err := os.MkdirAll(home, 0o755); err != nil {
				t.Fatal(err)
			}
			t.Setenv("HOME", home)
			t.Setenv("USERPROFILE", home)
			t.Setenv("ALLOWED_WORKSPACE_ROOTS", "")
			t.Setenv("MULTIGRAVITY_ALLOWED_WORKSPACE_ROOTS", "")
			resetWorkspaceRootsForTest()
			t.Cleanup(resetWorkspaceRootsForTest)

			// 1. Legitimate workspace file under a "brain/" project directory must NOT be hijacked.
			robotBrainDir := filepath.Join(home, "work", "robot", "brain")
			if err := os.MkdirAll(robotBrainDir, 0o755); err != nil {
				t.Fatal(err)
			}
			robotReadme := filepath.Join(robotBrainDir, "readme.md")
			const wantBody = "# Robot Brain Architecture\n"
			if err := os.WriteFile(robotReadme, []byte(wantBody), 0o644); err != nil {
				t.Fatal(err)
			}

			got, err := ResolveLocalFilePath(robotReadme, "")
			if err != nil {
				t.Fatalf("ResolveLocalFilePath(%q) unexpected error: %v", robotReadme, err)
			}
			if got != robotReadme {
				t.Fatalf("ResolveLocalFilePath(%q) = %q, want %q (hijacked!)", robotReadme, got, robotReadme)
			}

			// Verify HTTP handlers serve the legitimate /brain/ workspace file (200, not 404).
			p := &Proxy{}
			for _, ep := range []string{"/api/v1/files/content?uri=", "/api/v1/files/raw?uri="} {
				rr := httptest.NewRecorder()
				req := httptest.NewRequest(http.MethodGet, ep+url.QueryEscape(robotReadme), nil)
				if strings.Contains(ep, "/content") {
					p.HandleFileContent(rr, req)
				} else {
					p.HandleFileRaw(rr, req)
				}
				if rr.Code != http.StatusOK {
					t.Fatalf("%s returned %d for %q: %s", ep, rr.Code, robotReadme, rr.Body.String())
				}
			}

			// 2. Unsafe paths under $HOME containing "/brain/" must ALWAYS be rejected by ResolveLocalFilePath.
			for _, unsafeRel := range []string{
				".ssh/id_rsa",
				".multigravity/auth_store.json",
				".antigravity-mobile/auth_store.json",
				".gemini/antigravity/brain/casc-1/.env",
			} {
				unsafePath := filepath.Join(home, filepath.FromSlash(unsafeRel))
				if resolved, rerr := ResolveLocalFilePath(unsafePath, ""); rerr == nil {
					t.Errorf("expected unsafe path %q to be rejected, got %q", unsafePath, resolved)
				}
			}
			if resolved, rerr := ResolveLocalFilePath("~/.ssh/id_rsa", ""); rerr == nil {
				t.Errorf("expected ~/.ssh/id_rsa to be rejected, got %q", resolved)
			}

			// 3. Genuine local & cross-user Antigravity brain artifact paths still resolve cleanly.
			localArtifact := filepath.Join(home, ".gemini", "antigravity", "brain", "casc-42", "plan.md")
			gotLocal, err := ResolveLocalFilePath(localArtifact, "")
			if err != nil || gotLocal != localArtifact {
				t.Errorf("local brain artifact: got (%q, %v), want (%q, nil)", gotLocal, err, localArtifact)
			}
			crossUserArtifact := "/Users/other-host/.gemini/antigravity/brain/casc-42/plan.md"
			gotCross, err := ResolveLocalFilePath(crossUserArtifact, "")
			if err != nil || gotCross != localArtifact {
				t.Errorf("cross-user brain artifact: got (%q, %v), want (%q, nil)", gotCross, err, localArtifact)
			}
			// Traversal inside a cross-user Antigravity brain path must still be rejected.
			if resolved, rerr := ResolveLocalFilePath("/Users/other-host/.gemini/antigravity/brain/casc-42/../../../../.ssh/id_rsa", ""); rerr == nil {
				t.Errorf("expected brain traversal to be rejected, got %q", resolved)
			}
		})
	}
}

func TestStripWindowsLeadingSlashForOS(t *testing.T) {
	cases := []struct {
		goos string
		in   string
		want string
	}{
		{"windows", "/D:/Projects/SillyFaceMirror/Saved/shot.png", "D:/Projects/SillyFaceMirror/Saved/shot.png"},
		{"windows", `\C:\Users\Eano\Pictures\shot.png`, `C:\Users\Eano\Pictures\shot.png`},
		{"windows", "/d:/capture.jpg", "d:/capture.jpg"},
		{"windows", "D:/Projects/shot.png", "D:/Projects/shot.png"},
		{"windows", "/AGENTS.md", "/AGENTS.md"},
		{"windows", "//server/share/shot.png", "//server/share/shot.png"},
		{"windows", "/etc/passwd", "/etc/passwd"},
		{"darwin", "/D:/Projects/shot.png", "/D:/Projects/shot.png"},
		{"linux", "/D:/Projects/shot.png", "/D:/Projects/shot.png"},
	}
	for _, tc := range cases {
		if got := stripWindowsLeadingSlashForOS(tc.goos, tc.in); got != tc.want {
			t.Errorf("stripWindowsLeadingSlashForOS(%q, %q) = %q, want %q", tc.goos, tc.in, got, tc.want)
		}
	}
}

func TestRestrictedFileHandlersSetStructuredMgyErrorHeader(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("ALLOWED_WORKSPACE_ROOTS", "")
	t.Setenv("MULTIGRAVITY_ALLOWED_WORKSPACE_ROOTS", "")
	resetWorkspaceRootsForTest()
	t.Cleanup(resetWorkspaceRootsForTest)

	p := &Proxy{}
	secretURI := filepath.Join(home, ".ssh", "id_rsa")

	rawRR := httptest.NewRecorder()
	p.HandleFileRaw(rawRR, httptest.NewRequest(http.MethodGet, "/api/v1/files/raw?uri="+url.QueryEscape(secretURI), nil))
	if rawRR.Code != http.StatusForbidden {
		t.Fatalf("HandleFileRaw status = %d, want 403", rawRR.Code)
	}
	if got := rawRR.Header().Get(HeaderMgyError); got != ErrCodeFileAccessRestricted {
		t.Fatalf("HandleFileRaw X-Mgy-Error = %q, want %q", got, ErrCodeFileAccessRestricted)
	}

	contentRR := httptest.NewRecorder()
	p.HandleFileContent(contentRR, httptest.NewRequest(http.MethodGet, "/api/v1/files/content?uri="+url.QueryEscape(secretURI), nil))
	if contentRR.Code != http.StatusForbidden {
		t.Fatalf("HandleFileContent status = %d, want 403", contentRR.Code)
	}
	if got := contentRR.Header().Get(HeaderMgyError); got != ErrCodeFileAccessRestricted {
		t.Fatalf("HandleFileContent X-Mgy-Error = %q, want %q", got, ErrCodeFileAccessRestricted)
	}

	chatRR := httptest.NewRecorder()
	p.HandleWeChatChatArchive(chatRR, httptest.NewRequest(http.MethodGet, "/api/v1/files/wechat-chat?uri="+url.QueryEscape(secretURI), nil))
	if chatRR.Code != http.StatusForbidden {
		t.Fatalf("HandleWeChatChatArchive status = %d, want 403", chatRR.Code)
	}
	if got := chatRR.Header().Get(HeaderMgyError); got != ErrCodeFileAccessRestricted {
		t.Fatalf("HandleWeChatChatArchive X-Mgy-Error = %q, want %q", got, ErrCodeFileAccessRestricted)
	}

	zipRR := httptest.NewRecorder()
	p.HandleZipEntry(zipRR, httptest.NewRequest(http.MethodGet, "/api/v1/files/zip-entry?uri="+url.QueryEscape(secretURI)+"&entry=a.txt", nil))
	if zipRR.Code != http.StatusForbidden {
		t.Fatalf("HandleZipEntry status = %d, want 403", zipRR.Code)
	}
	if got := zipRR.Header().Get(HeaderMgyError); got != ErrCodeFileAccessRestricted {
		t.Fatalf("HandleZipEntry X-Mgy-Error = %q, want %q", got, ErrCodeFileAccessRestricted)
	}
}

func TestStripFileSchemePrefix(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"file:///Users/alice/a.mp4", "/Users/alice/a.mp4"},
		{"file://localhost/Users/alice/a.mp4", "/Users/alice/a.mp4"},
		{"FILE://LOCALHOST/Users/alice/a.mp4", "/Users/alice/a.mp4"},
		{"file://localhost/D:/Projects/a.mp4", "/D:/Projects/a.mp4"},
		{`file://localhost\D:\Projects\a.mp4`, `\D:\Projects\a.mp4`},
		{"file://localhost-dir/a.mp4", "localhost-dir/a.mp4"},
		{"localhost/a.mp4", "localhost/a.mp4"},
		{"file://~/a.mp4", "~/a.mp4"},
		{"file://server/share/a.mp4", "server/share/a.mp4"},
	}
	for _, tc := range cases {
		if got := stripFileSchemePrefix(tc.in); got != tc.want {
			t.Errorf("stripFileSchemePrefix(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestHandleFileRaw_FileLocalhostURI(t *testing.T) {
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("APPDATA", "")
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", "")
	t.Setenv("ALLOWED_WORKSPACE_ROOTS", "")
	t.Setenv("MULTIGRAVITY_ALLOWED_WORKSPACE_ROOTS", "")
	resetWorkspaceRootsForTest()
	t.Cleanup(resetWorkspaceRootsForTest)

	samplePath := filepath.Join(home, "clip.txt")
	const wantBody = "localhost-uri-ok\n"
	if err := os.WriteFile(samplePath, []byte(wantBody), 0o644); err != nil {
		t.Fatal(err)
	}

	slashPath := filepath.ToSlash(samplePath)
	if !strings.HasPrefix(slashPath, "/") {
		slashPath = "/" + slashPath
	}
	localhostURI := "file://localhost" + slashPath

	p := &Proxy{}
	rawRR := httptest.NewRecorder()
	p.HandleFileRaw(rawRR, httptest.NewRequest(http.MethodGet, "/api/v1/files/raw?uri="+url.QueryEscape(localhostURI), nil))
	if rawRR.Code != http.StatusOK {
		t.Fatalf("HandleFileRaw(%q) status=%d body=%s", localhostURI, rawRR.Code, rawRR.Body.String())
	}
	if rawRR.Body.String() != wantBody {
		t.Errorf("HandleFileRaw(%q) body=%q, want %q", localhostURI, rawRR.Body.String(), wantBody)
	}

	contentRR := httptest.NewRecorder()
	p.HandleFileContent(contentRR, httptest.NewRequest(http.MethodGet, "/api/v1/files/content?uri="+url.QueryEscape(localhostURI), nil))
	if contentRR.Code != http.StatusOK {
		t.Fatalf("HandleFileContent(%q) status=%d body=%s", localhostURI, contentRR.Code, contentRR.Body.String())
	}

	if runtime.GOOS != "windows" {
		badRR := httptest.NewRecorder()
		p.HandleFileRaw(badRR, httptest.NewRequest(http.MethodGet, "/api/v1/files/raw?uri="+url.QueryEscape("file://localhost/etc/passwd"), nil))
		if badRR.Code != http.StatusForbidden {
			t.Errorf("expected 403 for file://localhost/etc/passwd, got %d: %s", badRR.Code, badRR.Body.String())
		}
	}
}

func TestAutoWorkspaceRoots_CodeWorkspaceMultiRoot(t *testing.T) {
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	extRoot, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("APPDATA", "")
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", "")
	t.Setenv("ALLOWED_WORKSPACE_ROOTS", "")
	t.Setenv("MULTIGRAVITY_ALLOWED_WORKSPACE_ROOTS", "")
	t.Cleanup(resetWorkspaceRootsForTest)

	wsDir := filepath.Join(extRoot, "workspaces")
	repoRel := filepath.Join(extRoot, "repo-rel")
	repoURI := filepath.Join(extRoot, "repo-uri")
	unregistered := filepath.Join(extRoot, "unregistered")
	for _, d := range []string{wsDir, repoRel, repoURI, unregistered} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	relFile := filepath.Join(repoRel, "clip.txt")
	uriFile := filepath.Join(repoURI, "meta.json")
	unregFile := filepath.Join(unregistered, "secret.txt")
	if err := os.WriteFile(relFile, []byte("from-rel\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(uriFile, []byte(`{"ok":true}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(unregFile, []byte("nope\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// JSONC .code-workspace containing comments, trailing commas, relative path, file:// URI, and blocked system dir.
	codeWSFile := filepath.Join(wsDir, "studio.code-workspace")
	codeWSJSONC := `{
		// Multi-root studio workspace
		"folders": [
			{ "path": "../repo-rel", },
			/* URI entry with file:// slashes inside string literal */
			{ "uri": "` + filePathToURI(repoURI) + `" },
			{ "path": "/etc" },
		],
	}`
	if err := os.WriteFile(codeWSFile, []byte(codeWSJSONC), 0o644); err != nil {
		t.Fatal(err)
	}

	wsStorageDir := filepath.Join(home, ".config", "Antigravity", "User", "workspaceStorage", "hash-multi-root")
	if err := os.MkdirAll(wsStorageDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wsStorageDir, "workspace.json"), []byte(`{"workspace":"`+filePathToURI(codeWSFile)+`"}`), 0o644); err != nil {
		t.Fatal(err)
	}

	resetWorkspaceRootsForTest()

	// Both relative and URI member folders of .code-workspace must be auto-registered as workspace roots
	// (IsSafeFilePath / validateWorkspaceDir exclude /tmp & os.TempDir, so this strictly tests .code-workspace discovery).
	for _, dir := range []string{repoRel, repoURI} {
		if _, err := validateWorkspaceDir(dir, true); err != nil {
			t.Fatalf("expected .code-workspace folder %q to pass validateWorkspaceDir, got: %v", dir, err)
		}
		if !IsSafeFilePath(dir) {
			t.Fatalf("expected .code-workspace folder %q to pass IsSafeFilePath", dir)
		}
	}
	if _, err := validateWorkspaceDir(unregistered, true); err == nil {
		t.Errorf("expected unregistered sibling dir %q to be rejected by validateWorkspaceDir", unregistered)
	}
	if IsSafeFilePath(unregFile) {
		t.Errorf("expected unregistered file %q to be rejected by IsSafeFilePath", unregFile)
	}

	p := &Proxy{}
	for _, tc := range []struct {
		path string
		want string
	}{
		{relFile, "from-rel\n"},
		{uriFile, `{"ok":true}`},
	} {
		rr := httptest.NewRecorder()
		p.HandleFileRaw(rr, httptest.NewRequest(http.MethodGet, "/api/v1/files/raw?uri="+url.QueryEscape(tc.path), nil))
		if rr.Code != http.StatusOK {
			t.Fatalf("HandleFileRaw(%q) status=%d body=%s", tc.path, rr.Code, rr.Body.String())
		}
		if rr.Body.String() != tc.want {
			t.Errorf("HandleFileRaw(%q) body=%q, want %q", tc.path, rr.Body.String(), tc.want)
		}
	}

	// Blocked /etc must remain rejected despite being listed in .code-workspace.
	if runtime.GOOS != "windows" {
		if IsSafeReadableFilePath("/etc/passwd") || IsSafeFilePath("/etc") {
			t.Errorf("expected /etc to remain blocked despite .code-workspace entry")
		}
	}

	// syncDiscoveredWorkspaceRoots must also expand a .code-workspace URI cleanly.
	if err := os.RemoveAll(wsStorageDir); err != nil {
		t.Fatal(err)
	}
	resetWorkspaceRootsForTest()
	if IsSafeFilePath(relFile) {
		t.Fatalf("expected %q to be outside workspace roots after removing workspaceStorage entry", relFile)
	}
	syncDiscoveredWorkspaceRoots([]string{filePathToURI(codeWSFile)})
	if !IsSafeFilePath(relFile) || !IsSafeFilePath(uriFile) {
		t.Fatalf("expected syncDiscoveredWorkspaceRoots(.code-workspace) to register member folders")
	}

	// Explicit ALLOWED_WORKSPACE_ROOTS still overrides .code-workspace roots.
	t.Setenv("ALLOWED_WORKSPACE_ROOTS", filepath.Join(home, "OnlyHere"))
	resetWorkspaceRootsForTest()
	rrBlocked := httptest.NewRecorder()
	p.HandleFileRaw(rrBlocked, httptest.NewRequest(http.MethodGet, "/api/v1/files/raw?uri="+url.QueryEscape(relFile), nil))
	if rrBlocked.Code != http.StatusForbidden {
		t.Errorf("expected 403 when ALLOWED_WORKSPACE_ROOTS overrides .code-workspace, got %d", rrBlocked.Code)
	}
}

func TestHandleFileRaw_TildeSymlinkToExternalCascadeWorkspace(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX symlink test")
	}
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	extRoot, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("APPDATA", "")
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", "")
	t.Setenv("ALLOWED_WORKSPACE_ROOTS", "")
	t.Setenv("MULTIGRAVITY_ALLOWED_WORKSPACE_ROOTS", "")
	resetWorkspaceRootsForTest()
	t.Cleanup(resetWorkspaceRootsForTest)

	extRepo := filepath.Join(extRoot, "ext-studio")
	sshDir := filepath.Join(home, ".ssh")
	for _, d := range []string{extRepo, sshDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	const wantBody = "tilde-symlink-ok\n"
	if err := os.WriteFile(filepath.Join(extRepo, "render.txt"), []byte(wantBody), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sshDir, "id_rsa"), []byte("PRIVATE"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(extRepo, filepath.Join(home, "studio-link")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/etc", filepath.Join(home, "etc-link")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(sshDir, filepath.Join(home, "ssh-link")); err != nil {
		t.Fatal(err)
	}

	// Verify lookup gate directly: ~/ symlink hitting errAccessRestricted retries cascade workspaces,
	// while normal missing files (nil error) and symlinks targeting sensitive dirs do not.
	if !shouldTryCascadeWorkspaceLookup("~/studio-link/render.txt", errAccessRestricted) {
		t.Fatalf("expected ~/ symlink hitting errAccessRestricted to trigger cascade workspace lookup")
	}
	if !shouldTryCascadeWorkspaceLookup("file://~/studio-link/render.txt", errAccessRestricted) {
		t.Fatalf("expected file://~/ symlink hitting errAccessRestricted to trigger cascade workspace lookup")
	}
	if shouldTryCascadeWorkspaceLookup("~/studio-link/missing.txt", nil) {
		t.Fatalf("expected ~/ non-403 lookup to skip cascade workspace lookup")
	}
	if shouldTryCascadeWorkspaceLookup("~/.ssh/id_rsa", errAccessRestricted) {
		t.Fatalf("expected ~/.ssh/id_rsa to skip cascade workspace lookup")
	}
	if shouldTryCascadeWorkspaceLookup("~/ssh-link/id_rsa", errAccessRestricted) {
		t.Fatalf("expected ~/ symlink to ~/.ssh to skip cascade workspace lookup")
	}

	const cid = "88888888-9999-aaaa-bbbb-cccccccccccc"
	p := fakeLSWithWorkspace(t, cid, filePathToURI(extRepo))

	for _, uri := range []string{"~/studio-link/render.txt", "file://~/studio-link/render.txt"} {
		resetWorkspaceRootsForTest()
		rr := httptest.NewRecorder()
		p.HandleFileRaw(rr, httptest.NewRequest(http.MethodGet, "/api/v1/files/raw?uri="+url.QueryEscape(uri)+"&cascade_id="+cid, nil))
		if rr.Code != http.StatusOK {
			t.Fatalf("HandleFileRaw(%q) status=%d body=%s", uri, rr.Code, rr.Body.String())
		}
		if rr.Body.String() != wantBody {
			t.Errorf("HandleFileRaw(%q) body=%q, want %q", uri, rr.Body.String(), wantBody)
		}
	}

	// Symlinks escaping to /etc or sensitive ~/.ssh must remain 403.
	for _, badURI := range []string{"~/etc-link/passwd", "~/ssh-link/id_rsa", "~/.ssh/id_rsa"} {
		rr := httptest.NewRecorder()
		p.HandleFileRaw(rr, httptest.NewRequest(http.MethodGet, "/api/v1/files/raw?uri="+url.QueryEscape(badURI)+"&cascade_id="+cid, nil))
		if rr.Code != http.StatusForbidden {
			t.Errorf("HandleFileRaw(%q) expected 403, got %d: %s", badURI, rr.Code, rr.Body.String())
		}
	}
}

func TestIsSafeCodeWorkspaceTargetPath(t *testing.T) {
	winAllowed := []string{
		`C:\Work\studio.code-workspace`,
		`D:\dotfiles\studio.json`,
		`\\wsl.localhost\Ubuntu\home\dev\app.code-workspace`,
	}
	for _, p := range winAllowed {
		if !isSafeCodeWorkspaceTargetPathForOS("windows", p) {
			t.Errorf("expected Windows path %q to be allowed", p)
		}
	}

	winBlocked := []string{
		"",
		`relative\studio.code-workspace`,
		`C:relative.code-workspace`,
		`C:\Windows\System32\studio.code-workspace`,
		`C:\Work\..\Windows\System32\studio.code-workspace`,
		`C:\ProgramData\studio.code-workspace`,
		`C:\Program Files\App\studio.code-workspace`,
		`C:\Users\dev\.ssh\studio.code-workspace`,
		`C:\Work\.env`,
		`C:\Work\studio.code-workspace::$DATA`,
		`C:\Work\CON.code-workspace`,
	}
	for _, p := range winBlocked {
		if isSafeCodeWorkspaceTargetPathForOS("windows", p) {
			t.Errorf("expected Windows path %q to be blocked", p)
		}
	}

	unixAllowed := []string{
		"/data/work/studio.code-workspace",
		"/home/dev/dotfiles/studio.json",
	}
	for _, p := range unixAllowed {
		if !isSafeCodeWorkspaceTargetPathForOS("linux", p) {
			t.Errorf("expected Unix path %q to be allowed", p)
		}
	}

	unixBlocked := []string{
		"",
		"relative/studio.code-workspace",
		"/etc/studio.code-workspace",
		"/private/etc/studio.code-workspace",
		"/system/studio.code-workspace",
		"/home/dev/.ssh/studio.code-workspace",
		"/home/dev/proj/.env",
		"/home/dev/proj/auth_store.json",
	}
	for _, p := range unixBlocked {
		if isSafeCodeWorkspaceTargetPathForOS("linux", p) {
			t.Errorf("expected Unix path %q to be blocked", p)
		}
	}
}

func TestExtractCodeWorkspaceFolderPaths_SymlinkAndValidator(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	wsDir := filepath.Join(root, "workspaces")
	dotfilesDir := filepath.Join(root, "dotfiles")
	repoDir := filepath.Join(root, "repo-linked")
	sshDir := filepath.Join(root, ".ssh")
	for _, d := range []string{wsDir, dotfilesDir, repoDir, sshDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	targetJSON := filepath.Join(dotfilesDir, "studio.json")
	if err := os.WriteFile(targetJSON, []byte(`{"folders":[{"path":"../repo-linked"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}

	// Verify readRegularFileLimitedNoFollowWithValidator enforces custom final-path validator.
	if _, err := readRegularFileLimitedNoFollowWithValidator(targetJSON, maxCodeWorkspaceFileBytes, func(string) bool { return false }); err == nil {
		t.Fatalf("expected readRegularFileLimitedNoFollowWithValidator to fail when validator rejects path")
	}
	if data, err := readRegularFileLimitedNoFollowWithValidator(targetJSON, maxCodeWorkspaceFileBytes, func(string) bool { return true }); err != nil || len(data) == 0 {
		t.Fatalf("expected readRegularFileLimitedNoFollowWithValidator to succeed when validator allows path, got len=%d err=%v", len(data), err)
	}

	if runtime.GOOS == "windows" {
		t.Skip("POSIX symlink test")
	}

	// Symlinked .code-workspace whose target uses a different filename (.json) must remain readable.
	aliasWS := filepath.Join(wsDir, "studio.code-workspace")
	if err := os.Symlink(targetJSON, aliasWS); err != nil {
		t.Fatal(err)
	}
	folders := extractCodeWorkspaceFolderPaths(aliasWS)
	if len(folders) != 1 || folders[0] != repoDir {
		t.Fatalf("extractCodeWorkspaceFolderPaths(symlink -> .json) = %v, want [%q]", folders, repoDir)
	}

	// Symlinks pointing to sensitive files or directories must remain blocked.
	envFile := filepath.Join(dotfilesDir, ".env")
	sshFile := filepath.Join(sshDir, "ws.json")
	for _, p := range []string{envFile, sshFile} {
		if err := os.WriteFile(p, []byte(`{"folders":[{"path":"../repo-linked"}]}`), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	evilEnvWS := filepath.Join(wsDir, "evil-env.code-workspace")
	evilSSHWS := filepath.Join(wsDir, "evil-ssh.code-workspace")
	if err := os.Symlink(envFile, evilEnvWS); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(sshFile, evilSSHWS); err != nil {
		t.Fatal(err)
	}
	if got := extractCodeWorkspaceFolderPaths(evilEnvWS); len(got) != 0 {
		t.Errorf("expected symlink targeting .env to be rejected, got %v", got)
	}
	if got := extractCodeWorkspaceFolderPaths(evilSSHWS); len(got) != 0 {
		t.Errorf("expected symlink targeting .ssh to be rejected, got %v", got)
	}
}

func TestIsWindowsDriveRelativePath(t *testing.T) {
	rejected := []string{
		"/etc/passwd",
		"/etc/shadow",
		"/./etc/passwd",
		"/foo/../etc/passwd",
		`\etc\passwd`,
		`/\etc/passwd`,
		`\/etc/passwd`,
		"/usr/bin/sh",
		"/",
		`\`,
	}
	for _, p := range rejected {
		if !isWindowsDriveRelativePath(p, "windows") {
			t.Errorf("expected isWindowsDriveRelativePath(%q, windows) == true", p)
		}
		if isWindowsDriveRelativePath(p, "linux") || isWindowsDriveRelativePath(p, "darwin") {
			t.Errorf("expected isWindowsDriveRelativePath(%q, unix) == false", p)
		}
	}

	allowed := []string{
		`C:\Users\alice\file.txt`,
		`D:\Projects\etc`,
		`D:\Projects\etc\config.yaml`,
		`\\server\share\proj\readme.md`,
		`//server/share/proj/readme.md`,
		`relative\path.txt`,
		"",
	}
	for _, p := range allowed {
		if isWindowsDriveRelativePath(p, "windows") {
			t.Errorf("expected isWindowsDriveRelativePath(%q, windows) == false", p)
		}
	}
}

func TestIsBlockedWorkspaceTempPathForOS(t *testing.T) {
	winTempDirs := []string{`C:\Users\alice\AppData\Local\Temp`}
	defaultWinRoots := []string{`C:\Users\alice\`, `D:\`}

	if !isBlockedWorkspaceTempPathForOS("windows", `C:\Users\alice\AppData\Local\Temp`, defaultWinRoots, winTempDirs) {
		t.Errorf("expected Windows system temp root itself to be blocked")
	}
	if !isBlockedWorkspaceTempPathForOS("windows", `C:\Users\alice\AppData\Local\Temp\sub\file.txt`, defaultWinRoots, winTempDirs) {
		t.Errorf("expected file under Windows system temp dir to be blocked")
	}
	if isBlockedWorkspaceTempPathForOS("windows", `C:\Users\alice\AppData\Local\Temp2\file.txt`, defaultWinRoots, winTempDirs) {
		t.Errorf("expected sibling Temp2 directory not to be blocked")
	}
	if isBlockedWorkspaceTempPathForOS("windows", `C:\Users\alice\Projects\app.go`, defaultWinRoots, winTempDirs) {
		t.Errorf("expected regular home directory path not to be blocked")
	}
	if isBlockedWorkspaceTempPathForOS("windows", `D:\Projects\app.go`, defaultWinRoots, winTempDirs) {
		t.Errorf("expected non-system drive directory not to be blocked")
	}

	explicitTempRoots := []string{`C:\Users\alice\AppData\Local\Temp\allowed-ws`}
	if isBlockedWorkspaceTempPathForOS("windows", `C:\Users\alice\AppData\Local\Temp\allowed-ws\main.go`, explicitTempRoots, winTempDirs) {
		t.Errorf("expected explicit workspace root inside temp dir to remain allowed")
	}
	if !isBlockedWorkspaceTempPathForOS("windows", `C:\Users\alice\AppData\Local\Temp\other-ws\main.go`, explicitTempRoots, winTempDirs) {
		t.Errorf("expected sibling dir in temp outside explicit temp root to remain blocked")
	}

	if isBlockedWorkspaceTempPathForOS("linux", `C:\Users\alice\AppData\Local\Temp\sub\file.txt`, defaultWinRoots, winTempDirs) {
		t.Errorf("expected linux to always return false")
	}
	if isBlockedWorkspaceTempPathForOS("darwin", `C:\Users\alice\AppData\Local\Temp\sub\file.txt`, defaultWinRoots, winTempDirs) {
		t.Errorf("expected darwin to always return false")
	}
}

func TestIsSafeFilePath_WindowsBypassAndDanglingSymlink(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows-specific path normalization and dangling symlink test")
	}

	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("ALLOWED_WORKSPACE_ROOTS", "")
	t.Setenv("MULTIGRAVITY_ALLOWED_WORKSPACE_ROOTS", "")
	resetWorkspaceRootsForTest()
	t.Cleanup(resetWorkspaceRootsForTest)

	for _, bad := range []string{"/./etc/passwd", "/foo/../etc/passwd", `\etc\passwd`} {
		if IsSafeFilePath(bad) {
			t.Errorf("expected IsSafeFilePath(%q) to be false", bad)
		}
		if IsSafeReadableFilePath(bad) {
			t.Errorf("expected IsSafeReadableFilePath(%q) to be false", bad)
		}
	}

	userEtcFile := filepath.Join(home, "Projects", "etc", "config.yaml")
	if err := os.MkdirAll(filepath.Dir(userEtcFile), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(userEtcFile, []byte("ok: true\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !IsSafeFilePath(userEtcFile) {
		t.Errorf("expected user project etc file %q to remain allowed", userEtcFile)
	}

	workDir := filepath.Join(home, "Projects", "symlink-checks")
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		t.Fatal(err)
	}

	singleHop1 := filepath.Join(workDir, "dangling_hosts")
	if err := os.Symlink("/etc/hosts", singleHop1); err != nil {
		t.Skipf("symlinks unavailable on this Windows host: %v", err)
	}
	singleHop2 := filepath.Join(workDir, "dangling_dot_hosts")
	if err := os.Symlink("/./etc/hosts", singleHop2); err != nil {
		t.Fatal(err)
	}
	hop2 := filepath.Join(workDir, "hop2")
	hop1 := filepath.Join(workDir, "hop1")
	if err := os.Symlink("/etc/hosts", hop2); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(hop2, hop1); err != nil {
		t.Fatal(err)
	}
	danglingDir := filepath.Join(workDir, "dangling_dir")
	if err := os.Symlink("/etc", danglingDir); err != nil {
		t.Fatal(err)
	}

	for _, link := range []string{
		singleHop1,
		singleHop2,
		hop1,
		filepath.Join(danglingDir, "sub", "file.txt"),
	} {
		if IsSafeFilePath(link) {
			t.Errorf("expected dangling symlink path %q to be rejected by IsSafeFilePath", link)
		}
		if IsSafeReadableFilePath(link) {
			t.Errorf("expected dangling symlink path %q to be rejected by IsSafeReadableFilePath", link)
		}
	}

	validTargetDir := filepath.Join(workDir, "real_dir")
	if err := os.MkdirAll(validTargetDir, 0o755); err != nil {
		t.Fatal(err)
	}
	validDirLink := filepath.Join(workDir, "valid_dir_link")
	if err := os.Symlink(validTargetDir, validDirLink); err != nil {
		t.Fatal(err)
	}
	newFileUnderValidLink := filepath.Join(validDirLink, "newfile.txt")
	if !IsSafeFilePath(newFileUnderValidLink) {
		t.Errorf("expected uncreated file %q under valid directory symlink to be allowed", newFileUnderValidLink)
	}
}

func TestHandleFileContent_StatusCodesAndLiteralHashPaths(t *testing.T) {
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	resetWorkspaceRootsForTest()
	t.Cleanup(resetWorkspaceRootsForTest)

	hashDir := filepath.Join(home, "结构CAD", "1#厂房")
	if err := os.MkdirAll(hashDir, 0o755); err != nil {
		t.Fatal(err)
	}
	dwgFile := filepath.Join(hashDir, "祁东经典科技1#厂房-基础及地梁部分结构图.dwg")
	dwgPayload := []byte("AC1032\x00\x00\x00\x00\xFF\xFEbinary-dwg-payload")
	if err := os.WriteFile(dwgFile, dwgPayload, 0o644); err != nil {
		t.Fatal(err)
	}
	unknownBinFile := filepath.Join(hashDir, "payload.custombin")
	if err := os.WriteFile(unknownBinFile, []byte{0xff, 0xfe, 0x00, 0x80, 0x81}, 0o644); err != nil {
		t.Fatal(err)
	}
	hashNoteFile := filepath.Join(hashDir, "1#说明.md")
	if err := os.WriteFile(hashNoteFile, []byte("# 1#厂房说明\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	p := &Proxy{}

	// 1. Binary .dwg and non-UTF8 binary file return 415 Unsupported Media Type + structured error code.
	for _, binPath := range []string{dwgFile, unknownBinFile} {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/files/content?uri="+url.QueryEscape("file://"+filepath.ToSlash(binPath)), nil)
		rr := httptest.NewRecorder()
		p.HandleFileContent(rr, req)
		if rr.Code != http.StatusUnsupportedMediaType {
			t.Fatalf("HandleFileContent(%q) status = %d, want 415; body=%s", binPath, rr.Code, rr.Body.String())
		}
		if got := rr.Header().Get(HeaderMgyError); got != ErrCodeFileBinaryNotPreviewable {
			t.Fatalf("HandleFileContent(%q) %s = %q, want %q", binPath, HeaderMgyError, got, ErrCodeFileBinaryNotPreviewable)
		}
	}

	// 2. Missing file returns 404 + file_not_found.
	missingPath := filepath.Join(hashDir, "does-not-exist.md")
	missingReq := httptest.NewRequest(http.MethodGet, "/api/v1/files/content?uri="+url.QueryEscape(missingPath), nil)
	missingRR := httptest.NewRecorder()
	p.HandleFileContent(missingRR, missingReq)
	if missingRR.Code != http.StatusNotFound || missingRR.Header().Get(HeaderMgyError) != ErrCodeFileNotFound {
		t.Fatalf("missing HandleFileContent got %d hdr=%q, want 404 + %s", missingRR.Code, missingRR.Header().Get(HeaderMgyError), ErrCodeFileNotFound)
	}

	// 3. Literal '#' in both directory and filename works on HandleFileRaw (raw & percent-encoded).
	for _, rawURI := range []string{
		"file://" + filepath.ToSlash(dwgFile),
		strings.ReplaceAll("file://"+filepath.ToSlash(dwgFile), "#", "%23"),
		"file://" + filepath.ToSlash(dwgFile) + "#L1-L5",
	} {
		rawReq := httptest.NewRequest(http.MethodGet, "/api/v1/files/raw?uri="+url.QueryEscape(rawURI), nil)
		rawRR := httptest.NewRecorder()
		p.HandleFileRaw(rawRR, rawReq)
		if rawRR.Code != http.StatusOK {
			t.Fatalf("HandleFileRaw(%q) status = %d, want 200; body=%s", rawURI, rawRR.Code, rawRR.Body.String())
		}
		if rawRR.Body.String() != string(dwgPayload) {
			t.Fatalf("HandleFileRaw(%q) payload mismatch", rawURI)
		}
	}

	// 4. Text markdown file under literal '#' directory + trailing #L1-L2 still loads via HandleFileContent.
	noteReq := httptest.NewRequest(http.MethodGet, "/api/v1/files/content?uri="+url.QueryEscape("file://"+filepath.ToSlash(hashNoteFile)+"#L1-L2"), nil)
	noteRR := httptest.NewRecorder()
	p.HandleFileContent(noteRR, noteReq)
	if noteRR.Code != http.StatusOK {
		t.Fatalf("HandleFileContent(1#说明.md#L1-L2) status = %d, want 200; body=%s", noteRR.Code, noteRR.Body.String())
	}

	// 5. diagnosticFileLabel preserves literal '#' in filenames while stripping line locators.
	if got := diagnosticFileLabel("file:///Users/a/1#厂房/祁东经典科技1#厂房-结构图.dwg"); got != "祁东经典科技1#厂房-结构图.dwg" {
		t.Errorf("diagnosticFileLabel literal # = %q", got)
	}
	if got := diagnosticFileLabel("file:///Users/a/1#厂房/1#说明.md#L10-L20"); got != "1#说明.md" {
		t.Errorf("diagnosticFileLabel literal # + #L10-L20 = %q", got)
	}
}

func TestIsWindowsNetworkOrRemotePathForOS(t *testing.T) {
	mockDriveType := func(root string) uint32 {
		switch strings.ToUpper(root) {
		case `C:\`, `D:\`:
			return winDriveFixed
		case `R:\`:
			return winDriveRAMDisk
		case `Z:\`:
			return winDriveRemote
		case `E:\`:
			return winDriveCDROM
		case `Y:\`:
			return winDriveNoRootDir
		default:
			return 0
		}
	}

	cases := []struct {
		name string
		goos string
		path string
		want bool
	}{
		{"win UNC server", "windows", `\\nas\share\repo`, true},
		{"win WSL localhost", "windows", `\\wsl.localhost\Ubuntu\home\dev`, true},
		{"win forward UNC", "windows", `//192.168.50.39/vol1/app`, true},
		{"win mapped network drive", "windows", `Z:\work\proj`, true},
		{"win mapped network lowercase leading slash", "windows", `/z:/work/proj`, true},
		{"win optical drive", "windows", `E:\media`, true},
		{"win disconnected drive", "windows", `Y:\offline`, true},
		{"win local fixed drive", "windows", `D:\Projects\demo`, false},
		{"win local system drive", "windows", `C:\Users\alice\img.png`, false},
		{"win ram disk", "windows", `R:\scratch`, false},
		{"darwin ignores UNC helper", "darwin", `\\nas\share\repo`, false},
		{"linux ignores mapped drive helper", "linux", `Z:\work\proj`, false},
	}

	for _, tc := range cases {
		if got := isWindowsNetworkOrRemotePathForOS(tc.goos, tc.path, mockDriveType); got != tc.want {
			t.Errorf("%s: isWindowsNetworkOrRemotePathForOS(%q, %q) = %v, want %v", tc.name, tc.goos, tc.path, got, tc.want)
		}
	}
}

func TestIsSafeReadableFilePath_FastPathSkipsWorkspaceScan(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("ALLOWED_WORKSPACE_ROOTS", "")
	t.Setenv("MULTIGRAVITY_ALLOWED_WORKSPACE_ROOTS", "")

	var scanCalls atomic.Int32
	origDrivesFn := listWindowsNonSystemDrivesFn
	listWindowsNonSystemDrivesFn = func(string) []string {
		scanCalls.Add(1)
		return nil
	}
	t.Cleanup(func() {
		listWindowsNonSystemDrivesFn = origDrivesFn
		resetWorkspaceRootsForTest()
	})
	resetWorkspaceRootsForTest()

	imgPath := filepath.Join(home, ".gemini", "antigravity", "brain", "casc-1", "final_step_6.png")
	if err := os.MkdirAll(filepath.Dir(imgPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(imgPath, []byte("png"), 0o644); err != nil {
		t.Fatal(err)
	}

	if !IsSafeReadableFilePath(imgPath) {
		t.Fatalf("expected %q to be readable via fast path", imgPath)
	}
	if !IsSafeFilePath(imgPath) {
		t.Fatalf("expected %q to be allowed workspace path via fast path", imgPath)
	}
	if got := scanCalls.Load(); got != 0 {
		t.Fatalf("expected fast base path to skip full workspace root scan, got %d scan calls", got)
	}

	// Sensitive paths under $HOME must still be rejected immediately without scanning workspaces.
	if IsSafeReadableFilePath(filepath.Join(home, ".ssh", "id_rsa")) {
		t.Fatalf("expected ~/.ssh/id_rsa to remain blocked")
	}
	if got := scanCalls.Load(); got != 0 {
		t.Fatalf("expected sensitive path rejection to skip workspace scan, got %d scan calls", got)
	}

	// Explicit ALLOWED_WORKSPACE_ROOTS must bypass the fast path and stay strictly enforced.
	allowedSub := filepath.Join(home, "AllowedOnly")
	if err := os.MkdirAll(allowedSub, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ALLOWED_WORKSPACE_ROOTS", allowedSub)
	resetWorkspaceRootsForTest()
	if IsSafeReadableFilePath(filepath.Join(home, "Desktop", "outside.png")) {
		t.Fatalf("expected path outside explicit ALLOWED_WORKSPACE_ROOTS to be blocked")
	}
	if !IsSafeReadableFilePath(filepath.Join(allowedSub, "inside.png")) {
		t.Fatalf("expected path inside explicit ALLOWED_WORKSPACE_ROOTS to be allowed")
	}
}

func TestAllowedWorkspaceRoots_SingleflightAndSlowNegCache(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("ALLOWED_WORKSPACE_ROOTS", "")
	t.Setenv("MULTIGRAVITY_ALLOWED_WORKSPACE_ROOTS", "")

	var calls atomic.Int32
	gate := make(chan struct{})
	started := make(chan struct{}, 1)
	origDrivesFn := listWindowsNonSystemDrivesFn
	listWindowsNonSystemDrivesFn = func(string) []string {
		if calls.Add(1) == 1 {
			started <- struct{}{}
			<-gate
		}
		return nil
	}
	t.Cleanup(func() {
		listWindowsNonSystemDrivesFn = origDrivesFn
		resetWorkspaceRootsForTest()
	})
	resetWorkspaceRootsForTest()

	const workers = 6
	var wg sync.WaitGroup
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func() {
			defer wg.Done()
			roots := AllowedWorkspaceRoots()
			if len(roots) == 0 {
				t.Errorf("expected non-empty AllowedWorkspaceRoots")
			}
		}()
	}
	<-started
	time.Sleep(20 * time.Millisecond)
	close(gate)
	wg.Wait()

	if got := calls.Load(); got != 1 {
		t.Fatalf("expected singleflight to coalesce concurrent AllowedWorkspaceRoots rebuilds into 1 call, got %d", got)
	}

	// Verify slow-failure negative cache suppresses repeated probes and clears on reset.
	slowKey := filepath.Join(home, "nonexistent-slow-mount")
	now := time.Now()
	recordSlowAutoWorkspaceRootFailure(slowKey, 50*time.Millisecond, now)
	if isSlowAutoWorkspaceRootNegativeCached(slowKey, now) {
		t.Fatalf("fast failure (<%v) must not enter negative cache", slowAutoWorkspaceRootDelay)
	}
	recordSlowAutoWorkspaceRootFailure(slowKey, slowAutoWorkspaceRootDelay+10*time.Millisecond, now)
	if !isSlowAutoWorkspaceRootNegativeCached(slowKey, now.Add(time.Second)) {
		t.Fatalf("slow failure (>=%v) must enter negative cache", slowAutoWorkspaceRootDelay)
	}
	resetWorkspaceRootsForTest()
	if isSlowAutoWorkspaceRootNegativeCached(slowKey, now.Add(time.Second)) {
		t.Fatalf("resetWorkspaceRootsForTest must clear slow failure negative cache")
	}
}

func TestHandleFileRaw_CrossSessionParentLineageFallback(t *testing.T) {
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("USERPROFILE", tmpHome)
	resetWorkspaceRootsForTest()
	t.Cleanup(resetWorkspaceRootsForTest)

	parentCID := "parent-lineage-1111"
	childCID := "child-lineage-2222"
	parentBrain := filepath.Join(tmpHome, ".gemini", "antigravity", "brain", parentCID)
	if err := os.MkdirAll(parentBrain, 0o755); err != nil {
		t.Fatal(err)
	}
	imgBytes := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0x01, 0x02}
	if err := os.WriteFile(filepath.Join(parentBrain, "diagram.png"), imgBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	p := &Proxy{}
	p.allTrajectories.entries = map[string]json.RawMessage{
		childCID: json.RawMessage(`{"forkParentConversationId":"` + parentCID + `"}`),
	}

	// 1. Bare relative image referenced from forked child session resolves safely via parent brain.
	req := httptest.NewRequest(http.MethodGet, "/api/v1/files/raw?uri=diagram.png&cascade_id="+childCID, nil)
	rr := httptest.NewRecorder()
	p.HandleFileRaw(rr, req)
	if rr.Code != http.StatusOK || string(rr.Body.Bytes()) != string(imgBytes) {
		t.Fatalf("child->parent bare image expected 200, got %d body=%q", rr.Code, rr.Body.String())
	}

	// 2. Missing file still returns 404 + X-Mgy-Error: file_not_found.
	reqMiss := httptest.NewRequest(http.MethodGet, "/api/v1/files/raw?uri=missing.png&cascade_id="+childCID, nil)
	rrMiss := httptest.NewRecorder()
	p.HandleFileRaw(rrMiss, reqMiss)
	if rrMiss.Code != http.StatusNotFound || rrMiss.Header().Get(HeaderMgyError) != ErrCodeFileNotFound {
		t.Fatalf("missing file expected 404 + %s, got %d hdr=%q", ErrCodeFileNotFound, rrMiss.Code, rrMiss.Header().Get(HeaderMgyError))
	}

	// 3. Traversal still rejected with 403 file_access_restricted.
	reqBad := httptest.NewRequest(http.MethodGet, "/api/v1/files/raw?uri="+url.QueryEscape("../../.ssh/id_rsa")+"&cascade_id="+childCID, nil)
	rrBad := httptest.NewRecorder()
	p.HandleFileRaw(rrBad, reqBad)
	if rrBad.Code != http.StatusForbidden || rrBad.Header().Get(HeaderMgyError) != ErrCodeFileAccessRestricted {
		t.Fatalf("traversal expected 403 + %s, got %d hdr=%q", ErrCodeFileAccessRestricted, rrBad.Code, rrBad.Header().Get(HeaderMgyError))
	}
}
