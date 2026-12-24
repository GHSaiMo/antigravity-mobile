package proxy

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"antigravity-mobile/internal/testutil"
)

func TestSecPaths_VideoMagicAndFormatWhitelist(t *testing.T) {
	// 1. Crafted DASH MPD disguised with "<!--skip-->" must be rejected.
	dashMPD := []byte("<!--skip-->\n<MPD xmlns=\"urn:mpeg:dash:schema:mpd:2011\"><Period><AdaptationSet><Representation><BaseURL>file:///Users/victim/Library/Messages/secret.mov</BaseURL></Representation></AdaptationSet></Period></MPD>")
	if isSafeVideoMagicHeader(dashMPD) {
		t.Fatal("expected isSafeVideoMagicHeader to reject <!--skip--> DASH MPD payload")
	}

	// 2. Leading whitespace before skip/moov/mdat + XML or HLS must be rejected.
	wsSkipMPD := []byte("\n\n\n\nskip\n<MPD><BaseURL>file:///etc/passwd</BaseURL></MPD>")
	if isSafeVideoMagicHeader(wsSkipMPD) {
		t.Fatal("expected isSafeVideoMagicHeader to reject whitespace-padded skip DASH payload")
	}
	wsMoov := []byte("    moov0123456789abcdef")
	if isSafeVideoMagicHeader(wsMoov) {
		t.Fatal("expected isSafeVideoMagicHeader to reject ASCII-whitespace-prefixed moov")
	}
	xmlFtyp := []byte("<?xmftyp<?xml version=\"1.0\"?>")
	if isSafeVideoMagicHeader(xmlFtyp) {
		t.Fatal("expected isSafeVideoMagicHeader to reject XML-prefixed ftyp")
	}
	hlsMdat := []byte("\x00\x00\x00\x10mdat#EXTM3U\n#EXTINF:1,\nfile:///etc/passwd")
	if isSafeVideoMagicHeader(hlsMdat) {
		t.Fatal("expected isSafeVideoMagicHeader to reject #EXTM3U inside ISO BMFF head")
	}

	// 3. Genuine binary container headers must still pass.
	validFtyp := make([]byte, 24)
	binary.BigEndian.PutUint32(validFtyp[0:4], 24)
	copy(validFtyp[4:8], "ftyp")
	copy(validFtyp[8:12], "isom")
	if !isSafeVideoMagicHeader(validFtyp) {
		t.Fatal("expected valid MP4 ftyp header to pass")
	}

	validWide := make([]byte, 16)
	binary.BigEndian.PutUint32(validWide[0:4], 8)
	copy(validWide[4:8], "wide")
	if !isSafeVideoMagicHeader(validWide) {
		t.Fatal("expected valid MOV wide header to pass")
	}

	validExtMdat := make([]byte, 20)
	binary.BigEndian.PutUint32(validExtMdat[0:4], 1)
	copy(validExtMdat[4:8], "mdat")
	binary.BigEndian.PutUint64(validExtMdat[8:16], 1024)
	if !isSafeVideoMagicHeader(validExtMdat) {
		t.Fatal("expected valid 64-bit extended mdat header to pass")
	}

	// 4. Format whitelist must exclude dangerous manifest/concat demuxers and retain standard video demuxers.
	parts := strings.Split(safeVideoFormatWhitelist, ",")
	allowed := make(map[string]bool, len(parts))
	for _, p := range parts {
		allowed[strings.TrimSpace(p)] = true
	}
	for _, forbidden := range []string{"dash", "hls", "concat", "crypto", "tty", "image2"} {
		if allowed[forbidden] {
			t.Fatalf("safeVideoFormatWhitelist must not include %q", forbidden)
		}
	}
	for _, required := range []string{"mov", "mp4", "matroska", "webm", "avi", "flv", "asf", "mpeg", "mpegts", "ogg"} {
		if !allowed[required] {
			t.Fatalf("safeVideoFormatWhitelist missing required demuxer %q", required)
		}
	}
}

func TestSecPaths_WeChatZipHeadNoMaterializeAndTotalLimitAndErrorSanitize(t *testing.T) {
	home := testutil.TempHome(t)
	dataDir := filepath.Join(home, "mgy-data")
	t.Setenv("MULTIGRAVITY_DATA_DIR", dataDir)
	resetWorkspaceRootsForTest()
	t.Cleanup(resetWorkspaceRootsForTest)

	// 1. HEAD /api/v1/files/zip-entry on a >16 MiB entry must NOT materialize cache files to disk.
	bigZip := filepath.Join(home, "big-head.zip")
	{
		var buf bytes.Buffer
		zw := zip.NewWriter(&buf)
		w, err := zw.Create("big.bin")
		if err != nil {
			t.Fatal(err)
		}
		chunk := make([]byte, 1024*1024) // 1 MiB of zeros (compresses tiny)
		for i := 0; i < 18; i++ {
			if _, err := w.Write(chunk); err != nil {
				t.Fatal(err)
			}
		}
		if err := zw.Close(); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(bigZip, buf.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	p := &Proxy{}
	headReq := httptest.NewRequest(http.MethodHead, "/api/v1/files/zip-entry?uri="+url.QueryEscape(bigZip)+"&entry=big.bin", nil)
	headRec := httptest.NewRecorder()
	p.HandleZipEntry(headRec, headReq)
	if headRec.Code != http.StatusOK {
		t.Fatalf("HEAD zip-entry status=%d body=%s", headRec.Code, headRec.Body.String())
	}
	if headRec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("missing nosniff header on HEAD zip-entry")
	}
	if gotCL := headRec.Header().Get("Content-Length"); gotCL != strconv.Itoa(18*1024*1024) {
		t.Fatalf("HEAD Content-Length = %q, want %d", gotCL, 18*1024*1024)
	}
	if entries, err := os.ReadDir(zipEntryCacheDir()); err == nil && len(entries) > 0 {
		t.Fatalf("HEAD zip-entry materialized %d cache files to disk; expected 0", len(entries))
	}

	// 2. Archive exceeding total declared uncompressed cap (2 GiB) is rejected by openZipNoFollow.
	bombZip := filepath.Join(home, "declared-bomb.zip")
	{
		var buf bytes.Buffer
		zw := zip.NewWriter(&buf)
		for i := 0; i < 9; i++ {
			w, err := zw.Create("e" + strconv.Itoa(i) + ".bin")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := w.Write([]byte("x")); err != nil {
				t.Fatal(err)
			}
		}
		if err := zw.Close(); err != nil {
			t.Fatal(err)
		}
		raw := buf.Bytes()
		// Patch each Central Directory file header's UncompressedSize (offset +24 from PK\x01\x02) to 300 MiB (9 * 300 MiB > 2 GiB).
		sig := []byte{0x50, 0x4b, 0x01, 0x02}
		patched := 0
		for off := 0; off+46 <= len(raw); {
			idx := bytes.Index(raw[off:], sig)
			if idx < 0 {
				break
			}
			pos := off + idx
			binary.LittleEndian.PutUint32(raw[pos+24:pos+28], 300*1024*1024)
			patched++
			off = pos + 46
		}
		if patched != 9 {
			t.Fatalf("expected to patch 9 CD headers, patched %d", patched)
		}
		if err := os.WriteFile(bombZip, raw, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := openZipNoFollow(bombZip); err == nil || !strings.Contains(err.Error(), "total uncompressed size limit") {
		t.Fatalf("expected total uncompressed size limit error, got %v", err)
	}

	// 3. openZipNoFollowWithValidator enforces post-open validator (closing intermediate symlink TOCTOU).
	okZip := filepath.Join(home, "ok.zip")
	buildTestZip(t, okZip, map[string][]byte{"note.txt": []byte("hello")})
	if _, _, err := openZipNoFollowWithValidator(okZip, func(string) bool { return false }); err == nil {
		t.Fatal("expected openZipNoFollowWithValidator to fail when validator returns false")
	}

	// 4. HandleWeChatChatArchive must NOT leak host absolute path in error response.
	badZip := filepath.Join(home, "corrupt.zip")
	if err := os.WriteFile(badZip, []byte("not-a-zip"), 0o600); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	p.HandleWeChatChatArchive(rec, httptest.NewRequest(http.MethodGet, "/api/v1/files/wechat-chat?uri="+url.QueryEscape(badZip), nil))
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("corrupt zip status=%d, want 422", rec.Code)
	}
	if strings.Contains(rec.Body.String(), home) || strings.Contains(rec.Body.String(), "corrupt.zip") {
		t.Fatalf("HandleWeChatChatArchive leaked internal path: %s", rec.Body.String())
	}

	// 5. maybePruneZipEntryCache triggers immediate eviction when written bytes reach threshold, ignoring 5-minute cooldown.
	cacheDir := zipEntryCacheDir()
	if err := ensurePrivateCacheDir(cacheDir); err != nil {
		t.Fatal(err)
	}
	oldFile := filepath.Join(cacheDir, "old-entry.bin")
	if err := os.WriteFile(oldFile, []byte("stale"), 0o600); err != nil {
		t.Fatal(err)
	}
	expiredTime := time.Now().Add(-24 * time.Hour)
	_ = os.Chtimes(oldFile, expiredTime, expiredTime)

	zipPruneMu.Lock()
	lastZipPruneAt = time.Now() // simulate just-pruned 5-minute cooldown
	zipCacheWrittenSincePrune = 0
	zipPruneMu.Unlock()

	maybePruneZipEntryCache(defaultZipCacheMaxBytes / 2)
	if _, err := os.Stat(oldFile); !os.IsNotExist(err) {
		t.Fatalf("expected maybePruneZipEntryCache to synchronously evict expired cache entry during cooldown")
	}
}

func TestSecPaths_CreateProjectNoPreStatOracleOrPathLeak(t *testing.T) {
	home := testutil.TempHome(t)
	allowedDir := filepath.Join(home, "allowed")
	validSub := filepath.Join(allowedDir, "my-repo")
	allowedFile := filepath.Join(allowedDir, "note.txt")
	sshDir := filepath.Join(home, ".ssh")
	sshKey := filepath.Join(sshDir, "id_rsa")
	for _, d := range []string{validSub, sshDir} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(allowedFile, []byte("ok"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sshKey, []byte("PRIVATE"), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Setenv("ALLOWED_WORKSPACE_ROOTS", allowedDir)
	t.Setenv("MULTIGRAVITY_DATA_DIR", filepath.Join(home, "mgy-data"))
	resetWorkspaceRootsForTest()
	t.Cleanup(resetWorkspaceRootsForTest)

	p := &Proxy{}

	// 1. Probing ~/__probe_nonexistent__, ~/.ssh (dir), ~/.ssh/id_rsa (file), ~/.ssh/missing must all return identical 403 without leaking $HOME.
	var firstBody string
	for i, probe := range []string{"~/__probe_nonexistent__", "~/.ssh", "~/.ssh/id_rsa", "~/.ssh/missing"} {
		body, _ := json.Marshal(map[string]string{"path": probe})
		rec := httptest.NewRecorder()
		p.HandleCreateProject(rec, httptest.NewRequest(http.MethodPost, "/gateway/projects/create", bytes.NewReader(body)))
		if rec.Code != http.StatusForbidden {
			t.Fatalf("probe %q: status=%d, want 403 (body=%s)", probe, rec.Code, rec.Body.String())
		}
		if strings.Contains(rec.Body.String(), home) {
			t.Fatalf("probe %q leaked host home path: %s", probe, rec.Body.String())
		}
		if i == 0 {
			firstBody = rec.Body.String()
		} else if rec.Body.String() != firstBody {
			t.Fatalf("probe %q returned distinguishable oracle response %q vs %q", probe, rec.Body.String(), firstBody)
		}
	}

	// 2. Existing regular file & missing dir inside allowed root return 400 without echoing host path.
	for _, inRootBad := range []string{allowedFile, filepath.Join(allowedDir, "does-not-exist")} {
		body, _ := json.Marshal(map[string]string{"path": inRootBad})
		rec := httptest.NewRecorder()
		p.HandleCreateProject(rec, httptest.NewRequest(http.MethodPost, "/gateway/projects/create", bytes.NewReader(body)))
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("in-root invalid %q: status=%d, want 400 (body=%s)", inRootBad, rec.Code, rec.Body.String())
		}
		if strings.Contains(rec.Body.String(), home) {
			t.Fatalf("in-root invalid %q leaked internal path: %s", inRootBad, rec.Body.String())
		}
	}
}

func TestSecPaths_ValidateRawScopeItemsAndPrivateKeyHeader(t *testing.T) {
	home := testutil.TempHome(t)
	ws := filepath.Join(home, "workspace")
	sshDir := filepath.Join(home, ".ssh")
	for _, d := range []string{ws, sshDir} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	safeFile := filepath.Join(ws, "main.go")
	sshKey := filepath.Join(sshDir, "id_rsa")
	envFile := filepath.Join(ws, ".env")
	deployKey := filepath.Join(ws, "deploy.key")
	keynoteDeck := filepath.Join(ws, "slides.key")
	for path, data := range map[string]string{
		safeFile:    "package main\n",
		sshKey:      "-----BEGIN OPENSSH PRIVATE KEY-----\nsecret\n",
		envFile:     "SECRET=1\n",
		deployKey:   "-----BEGIN PRIVATE KEY-----\nMIIE...\n",
		keynoteDeck: "PK\x03\x04not-a-private-key",
	} {
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	resetWorkspaceRootsForTest()
	t.Cleanup(resetWorkspaceRootsForTest)

	// 1. validateContextLocalURI rejects relative paths and non-keyword PEM .key files, while allowing Keynote .key.
	if _, err := validateContextLocalURI("relative/main.go"); err == nil {
		t.Fatal("expected validateContextLocalURI to reject relative path")
	}
	if _, err := validateContextLocalURI(filePathToURI(deployKey)); err == nil {
		t.Fatal("expected validateContextLocalURI to reject PEM private key in deploy.key")
	}
	if _, err := validateContextLocalURI(filePathToURI(keynoteDeck)); err != nil {
		t.Fatalf("expected non-PEM Keynote deck slides.key to pass, got %v", err)
	}

	// 2. validateRawScopeItems rejects sensitive files across alternate ContextScopeItem oneof variants & unknown keys.
	badItems := []struct {
		name string
		item map[string]interface{}
	}{
		{"fileLineRange_ssh", map[string]interface{}{"fileLineRange": map[string]interface{}{"absoluteUri": filePathToURI(sshKey), "startLine": 1, "endLine": 5}}},
		{"file_line_range_env", map[string]interface{}{"file_line_range": map[string]interface{}{"absolute_uri": filePathToURI(envFile)}}},
		{"codeContext_deployKey", map[string]interface{}{"codeContext": map[string]interface{}{"absoluteUri": filePathToURI(deployKey)}}},
		{"cciWithSubrange_nested", map[string]interface{}{"cciWithSubrange": map[string]interface{}{"cci": map[string]interface{}{"absoluteUri": filePathToURI(sshKey)}}}},
		{"rule_env", map[string]interface{}{"rule": map[string]interface{}{"rulePath": filePathToURI(envFile)}}},
		{"recipe_ssh", map[string]interface{}{"recipe": map[string]interface{}{"uri": filePathToURI(sshKey)}}},
		{"dynamicContext_env", map[string]interface{}{"dynamicContext": map[string]interface{}{"uri": filePathToURI(envFile)}}},
		{"browserPage_smuggled_file", map[string]interface{}{"browserPage": map[string]interface{}{"url": "file://" + sshKey}}},
		{"unknownVariant", map[string]interface{}{"customSmuggle": map[string]interface{}{"absoluteUri": filePathToURI(sshKey)}}},
	}
	for _, tc := range badItems {
		t.Run(tc.name, func(t *testing.T) {
			raw := map[string]interface{}{
				"items": []interface{}{map[string]interface{}{"item": tc.item}},
			}
			if err := validateRawScopeItems(raw); err == nil {
				t.Fatalf("expected validateRawScopeItems to reject %s", tc.name)
			}
		})
	}

	// 3. Valid workspace items across supported Desktop Web variants must still pass.
	goodRaw := map[string]interface{}{
		"items": []interface{}{
			map[string]interface{}{"item": map[string]interface{}{"fileLineRange": map[string]interface{}{"absoluteUri": filePathToURI(safeFile), "startLine": 1, "endLine": 1}}},
			map[string]interface{}{"item": map[string]interface{}{"cciWithSubrange": map[string]interface{}{"cci": map[string]interface{}{"absoluteUri": filePathToURI(safeFile)}}}},
			map[string]interface{}{"item": map[string]interface{}{"rule": map[string]interface{}{"rulePath": filePathToURI(safeFile)}}},
			map[string]interface{}{"item": map[string]interface{}{"browserPage": map[string]interface{}{"title": "Docs", "url": "https://example.com"}}},
			map[string]interface{}{"item": map[string]interface{}{"conversation": map[string]interface{}{"id": "conv-1", "title": "Prev"}}},
			map[string]interface{}{"item": map[string]interface{}{"slashCommand": map[string]interface{}{"info": map[string]interface{}{"name": "plan"}}}},
		},
	}
	if err := validateRawScopeItems(goodRaw); err != nil {
		t.Fatalf("expected valid scope items to pass, got: %v", err)
	}
}

func TestSecPaths_RemoteWorkspaceRegistrationAndSearchFilter(t *testing.T) {
	home := testutil.TempHome(t)
	localWS := filepath.Join(home, "app")
	if err := os.MkdirAll(localWS, 0o700); err != nil {
		t.Fatal(err)
	}
	resetWorkspaceRootsForTest()
	t.Cleanup(resetWorkspaceRootsForTest)

	// 1. matchProjectIDFromProjects must NEVER cross-match a remote URI against a local project or different remote host.
	projects := []ProjectItem{
		{ID: "local-1", URI: filePathToURI(localWS), Path: localWS},
		{ID: "remote-1", URI: "vscode-remote://ssh-remote+trusted/home/user/app", Path: "/home/user/app"},
	}
	if got := matchProjectIDFromProjects([]string{"vscode-remote://ssh-remote+evil" + filepath.ToSlash(localWS)}, projects, nil); got != "" {
		t.Fatalf("remote URI cross-matched local project: %q", got)
	}
	if got := matchProjectIDFromProjects([]string{"vscode-remote://ssh-remote+evil/home/user/app"}, projects, nil); got != "" {
		t.Fatalf("remote URI cross-matched different remote host: %q", got)
	}
	if got := matchProjectIDFromProjects([]string{"vscode-remote://ssh-remote%2Btrusted/home/user/app"}, projects, nil); got != "remote-1" {
		t.Fatalf("expected percent-encoded registered remote URI to match remote-1, got %q", got)
	}
	if !isSafeRemoteSearchPath("vscode-remote://ssh-remote%2B7b22686f73744e616d65223a224e4153227d/home/jiuzai/projects") {
		t.Fatal("expected legitimate percent-encoded vscode-remote URI to pass isSafeRemoteSearchPath")
	}
	if isSafeRemoteSearchPath("vscode-remote://ssh-remote%2Btrusted/home/user/.ssh/id_rsa") {
		t.Fatal("expected remote .ssh/id_rsa URI to fail isSafeRemoteSearchPath")
	}

	// 2. Setup mock upstream with 1 registered remote project, search results containing sensitive remote files, and mentions.
	registeredRemote := "vscode-remote://ssh-remote+trusted/home/user/app"
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/ListProjects"):
			_, _ = w.Write([]byte(`{"projectIds":["remote-1"]}`))
		case strings.HasSuffix(r.URL.Path, "/ReadProjects"):
			_, _ = w.Write([]byte(`{"projects":[{"id":"remote-1","name":"app","projectResources":{"resources":[{"folderUri":"` + registeredRemote + `"}]}}]}`))
		case strings.HasSuffix(r.URL.Path, "/StartCascade"):
			_, _ = w.Write([]byte(`{"cascadeId":"cid-1"}`))
		case strings.HasSuffix(r.URL.Path, "/SearchCode"):
			_, _ = w.Write([]byte(`{"results":[
				{"absoluteUri":"` + registeredRemote + `/main.go","lineNumber":1,"snippet":"package main"},
				{"absoluteUri":"` + registeredRemote + `/.env","lineNumber":1,"snippet":"SECRET=leaked"},
				{"absoluteUri":"vscode-remote://ssh-remote+trusted/home/user/.ssh/id_rsa","lineNumber":1,"snippet":"BEGIN PRIVATE KEY"}
			]}`))
		case strings.HasSuffix(r.URL.Path, "/SearchFiles"):
			_, _ = w.Write([]byte(`{"results":[
				{"absoluteUri":"` + registeredRemote + `/main.go","relativePath":"main.go"},
				{"absoluteUri":"` + registeredRemote + `/.env","relativePath":".env"},
				{"absoluteUri":"` + registeredRemote + `/mcp_config.json","relativePath":"mcp_config.json"}
			]}`))
		case strings.HasSuffix(r.URL.Path, "/GetMatchingContextScopeItems"):
			_, _ = w.Write([]byte(`{"items":[
				{"file":{"absoluteUri":"` + registeredRemote + `/main.go"}},
				{"file":{"absoluteUri":"` + registeredRemote + `/.env"}},
				{"directory":{"absoluteUri":"vscode-remote://ssh-remote+trusted/home/user/.ssh"}}
			]}`))
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	t.Cleanup(srv.Close)
	_, portStr, _ := net.SplitHostPort(srv.Listener.Addr().String())
	port, _ := strconv.Atoi(portStr)
	p := &Proxy{
		shortClient:  srv.Client(),
		mediumClient: srv.Client(),
		streamClient: srv.Client(),
		activePort:   port,
		activeToken:  "tok",
	}
	t.Cleanup(p.Shutdown)

	// 2a. HandleCreateCascade must reject unregistered remote URI EVEN WHEN client supplies a non-empty projectId.
	forgedCreate := `{"workspaceUri":"vscode-remote://ssh-remote+evil/etc","projectId":"forged-id"}`
	recCreate := httptest.NewRecorder()
	p.HandleCreateCascade(recCreate, httptest.NewRequest(http.MethodPost, "/gateway/cascade/new", strings.NewReader(forgedCreate)))
	if recCreate.Code != http.StatusForbidden {
		t.Fatalf("HandleCreateCascade with forged projectId+unregistered remote status=%d, want 403 (body=%s)", recCreate.Code, recCreate.Body.String())
	}

	// 2b. HandleWorkspaceSearch rejects unregistered remote workspaceUri (e.g. ~/.ssh).
	badSearch := `{"workspaceUri":"vscode-remote://ssh-remote+trusted/home/user/.ssh","query":"KEY"}`
	recBadSearch := httptest.NewRecorder()
	p.HandleWorkspaceSearch(recBadSearch, httptest.NewRequest(http.MethodPost, "/gateway/search/code", strings.NewReader(badSearch)))
	if recBadSearch.Code != http.StatusBadRequest && recBadSearch.Code != http.StatusForbidden {
		t.Fatalf("unregistered remote search status=%d, want 400/403", recBadSearch.Code)
	}

	// 2c. HandleWorkspaceSearch (/code and /files) on registered remote filters sensitive remote hits (.env, .ssh, mcp_config.json).
	for _, ep := range []string{"/gateway/search/code", "/gateway/search/files"} {
		reqBody, _ := json.Marshal(map[string]string{"workspaceUri": registeredRemote, "query": "main"})
		rec := httptest.NewRecorder()
		p.HandleWorkspaceSearch(rec, httptest.NewRequest(http.MethodPost, ep, bytes.NewReader(reqBody)))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status=%d body=%s", ep, rec.Code, rec.Body.String())
		}
		out := rec.Body.String()
		if !strings.Contains(out, "main.go") {
			t.Fatalf("%s expected safe remote hit main.go, got: %s", ep, out)
		}
		if strings.Contains(out, ".env") || strings.Contains(out, "id_rsa") || strings.Contains(out, "mcp_config.json") {
			t.Fatalf("%s leaked sensitive remote hits: %s", ep, out)
		}
	}

	// 2d. HandleContextMentions filters sensitive remote hits while keeping safe remote hits.
	recM := httptest.NewRecorder()
	p.HandleContextMentions(recM, httptest.NewRequest(http.MethodPost, "/gateway/context/mentions", strings.NewReader(`{"query":""}`)))
	if recM.Code != http.StatusOK {
		t.Fatalf("HandleContextMentions status=%d body=%s", recM.Code, recM.Body.String())
	}
	mOut := recM.Body.String()
	if !strings.Contains(mOut, "main.go") {
		t.Fatalf("HandleContextMentions expected safe remote hit main.go, got: %s", mOut)
	}
	if strings.Contains(mOut, ".env") || strings.Contains(mOut, ".ssh") {
		t.Fatalf("HandleContextMentions leaked sensitive remote hits: %s", mOut)
	}
}

func TestSecPaths_InboxSymlinkContainmentUploadErrorsAndDesktopStaticError(t *testing.T) {
	home := testutil.TempHome(t)
	inbox := filepath.Join(home, "inbox")
	outside := filepath.Join(home, "outside")
	if err := os.MkdirAll(inbox, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(outside, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MGY_INBOX_DIR", inbox)

	// 1. Intermediate symlink directory inside inbox pointing outside must be rejected by findAttachment and HandleAttachmentRead.
	sum := sha256.Sum256([]byte("secret-outside"))
	id := hex.EncodeToString(sum[:])[:attachmentIDLen]
	outsideSecret := filepath.Join(outside, id+"-secret.txt")
	if err := os.WriteFile(outsideSecret, []byte("secret-outside"), 0o600); err != nil {
		t.Fatal(err)
	}
	symMonthDir := filepath.Join(inbox, "2026-12")
	if err := os.Symlink(outside, symMonthDir); err != nil {
		t.Fatalf("symlink failed: %v", err)
	}
	if _, ok := findAttachment(inbox, id); ok {
		t.Fatal("expected findAttachment to reject attachment inside symlinked directory escaping inbox")
	}
	p := &Proxy{}
	recRead := httptest.NewRecorder()
	p.HandleAttachmentRead(recRead, httptest.NewRequest(http.MethodGet, "/api/v1/attachments/"+id, nil))
	if recRead.Code != http.StatusNotFound && recRead.Code != http.StatusForbidden {
		t.Fatalf("HandleAttachmentRead on symlink-escaped inbox dir status=%d, want 404/403", recRead.Code)
	}

	// 2. sanitizeAttachmentName must not leave trailing dots/spaces after truncating long names.
	longBad := strings.Repeat("a", maxAttachmentNameLen-2) + " ." + "." + strings.Repeat("b", 24)
	sanitized := sanitizeAttachmentName(longBad)
	if strings.HasSuffix(sanitized, ".") || strings.HasSuffix(sanitized, " ") {
		t.Fatalf("sanitizeAttachmentName left trailing dot/space: %q", sanitized)
	}

	// 3. HandleAttachmentUpload must not leak internal inbox path on 500 error.
	blockingFile := filepath.Join(home, "not-a-dir")
	if err := os.WriteFile(blockingFile, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MGY_INBOX_DIR", blockingFile)
	upReq := httptest.NewRequest(http.MethodPost, "/api/v1/attachments", strings.NewReader("hello"))
	upReq.Header.Set("X-File-Name", "test.txt")
	upRec := httptest.NewRecorder()
	p.HandleAttachmentUpload(upRec, upReq)
	if upRec.Code != http.StatusInternalServerError {
		t.Fatalf("upload to invalid inbox status=%d, want 500", upRec.Code)
	}
	if strings.Contains(upRec.Body.String(), home) || strings.Contains(upRec.Body.String(), "not-a-dir") {
		t.Fatalf("HandleAttachmentUpload leaked internal host path: %s", upRec.Body.String())
	}

	// 4. HandleDesktopStatic must not leak internal 127.0.0.1:<port> in upstream transport error response.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	closedPort := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	desktopStaticCacheMu.Lock()
	delete(desktopStaticCache, "/symbols-icons/sec_paths_dead_port.svg")
	desktopStaticCacheMu.Unlock()
	pDead := &Proxy{
		shortClient:  &http.Client{Timeout: 500 * time.Millisecond},
		mediumClient: &http.Client{Timeout: 500 * time.Millisecond},
		activePort:   closedPort,
		activeToken:  "tok",
	}
	stRec := httptest.NewRecorder()
	pDead.HandleDesktopStatic(stRec, httptest.NewRequest(http.MethodGet, "/symbols-icons/sec_paths_dead_port.svg", nil))
	if stRec.Code < 500 {
		t.Fatalf("HandleDesktopStatic against dead port status=%d, want 5xx", stRec.Code)
	}
	if strings.Contains(stRec.Body.String(), "127.0.0.1") || strings.Contains(stRec.Body.String(), strconv.Itoa(closedPort)) {
		t.Fatalf("HandleDesktopStatic leaked internal upstream address/port: %s", stRec.Body.String())
	}
}
