package proxy

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func setupIsolatedProxyHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("APPDATA", home)
	t.Setenv("MULTIGRAVITY_DATA_DIR", filepath.Join(home, ".multigravity"))
	t.Setenv("ANTIGRAVITY_DATA_DIR", "")
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", "")
	t.Setenv("ALLOWED_WORKSPACE_ROOTS", "")
	t.Setenv("MGY_NARRATION_RATE", "")
	t.Setenv("MGY_NARRATION_SPEED", "")
	t.Setenv("MULTIGRAVITY_NARRATION_RATE", "")
	return home
}

// Fix #2A (P0): handleUpdateConversationAnnotations must fail closed when MGY_DISABLE_TURBO=1
// for snake_case permission_preset, numeric proto enums, and non-JSON/binary payloads.
func TestAuditFeat_UpdateConversationAnnotationsFailClosedTurbo(t *testing.T) {
	setupIsolatedProxyHome(t)
	t.Setenv("MGY_DISABLE_TURBO", "1")

	var upstreamHits atomic.Int32
	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/UpdateConversationAnnotations") {
			upstreamHits.Add(1)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{}`))
	})

	blockedBodies := []struct {
		name string
		body []byte
	}{
		{"snake_case_turbo", []byte(`{"cascadeIds":["c1"],"annotations":{"permission_preset":"AGENT_PERMISSION_PRESET_TURBO"}}`)},
		{"snake_case_auto", []byte(`{"cascadeIds":["c1"],"annotations":{"permission_preset":"auto"}}`)},
		{"numeric_enum_camel", []byte(`{"cascadeIds":["c1"],"annotations":{"permissionPreset":3}}`)},
		{"numeric_enum_snake", []byte(`{"cascadeIds":["c1"],"annotations":{"permission_preset":4}}`)},
		{"binary_protobuf", []byte{0x0a, 0x02, 'c', '1', 0x12, 0x04, 0x08, 0x03, 0x10, 0x01}},
		{"malformed_annotations", []byte(`{"cascadeIds":["c1"],"annotations":"not-an-object"}`)},
	}

	for _, tc := range blockedBodies {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/UpdateConversationAnnotations", bytes.NewReader(tc.body))
		p.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Errorf("%s: status=%d, want 403 (body=%s)", tc.name, rec.Code, rec.Body.String())
		}
	}
	if upstreamHits.Load() != 0 {
		t.Fatalf("expected 0 upstream hits for blocked turbo payloads, got %d", upstreamHits.Load())
	}

	// Safe non-turbo update must still succeed cleanly.
	recOK := httptest.NewRecorder()
	reqOK := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/UpdateConversationAnnotations",
		strings.NewReader(`{"cascadeIds":["c1"],"annotations":{"title":"Safe Title","permissionPreset":"AGENT_PERMISSION_PRESET_REQUEST_REVIEW"}}`))
	p.ServeHTTP(recOK, reqOK)
	if recOK.Code != http.StatusOK || upstreamHits.Load() != 1 {
		t.Fatalf("safe annotation update failed: status=%d hits=%d body=%s", recOK.Code, upstreamHits.Load(), recOK.Body.String())
	}
}

// Fix #3 (P0): contextItems normalization runs before slash-command validation, allowlists
// scopeItem keys, validates local paths, catches proto3 snake_case slash_command, and guards /btw.
func TestAuditFeat_ContextItemsAndSlashCommandHardening(t *testing.T) {
	home := setupIsolatedProxyHome(t)
	ws := filepath.Join(home, "proj")
	if err := os.MkdirAll(ws, 0o755); err != nil {
		t.Fatal(err)
	}
	safeFile := filepath.Join(ws, "main.go")
	secretEnv := filepath.Join(ws, ".env")
	if err := os.WriteFile(safeFile, []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(secretEnv, []byte("SECRET=1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ALLOWED_WORKSPACE_ROOTS", ws)

	var sendHits atomic.Int32
	var startHits atomic.Int32
	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetSlashCommands"):
			_, _ = w.Write([]byte(`{"commands":[{"name":"compact","description":"Compact"}]}`))
		case strings.HasSuffix(r.URL.Path, "/StartCascade"):
			startHits.Add(1)
			_, _ = w.Write([]byte(`{"cascadeId":"side-1"}`))
		case strings.HasSuffix(r.URL.Path, "/SendUserCascadeMessage"):
			sendHits.Add(1)
			_, _ = w.Write([]byte(`{}`))
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	})

	// 1. Legitimate @file, @directory, @conversation, @link mentions succeed cleanly.
	rawLegit := map[string]interface{}{
		"items": []interface{}{map[string]interface{}{"text": "review these"}},
		"contextItems": []interface{}{
			map[string]interface{}{"scopeItem": map[string]interface{}{"file": map[string]interface{}{"absoluteUri": filePathToURI(safeFile)}}},
			map[string]interface{}{"scopeItem": map[string]interface{}{"directory": map[string]interface{}{"absoluteUri": filePathToURI(ws)}}},
			map[string]interface{}{"scopeItem": map[string]interface{}{"conversation": map[string]interface{}{"id": "conv-1", "title": "Prev"}}},
			map[string]interface{}{"scopeItem": map[string]interface{}{"link": map[string]interface{}{"url": "https://example.com/doc", "title": "Doc"}}},
		},
	}
	applied, err := appendNormalizedContextItems(rawLegit)
	if err != nil || !applied {
		t.Fatalf("legitimate contextItems rejected: applied=%v err=%v", applied, err)
	}
	if got := len(rawLegit["items"].([]interface{})); got != 5 {
		t.Fatalf("expected 5 items after normalizing 4 contextItems, got %d", got)
	}

	// 2. Forged slashCommand via contextItems.scopeItem must be rejected (400) before upstream.
	forgedCtx := `{"cascadeId":"c-1","items":[{"text":"hi"}],"contextItems":[{"scopeItem":{"slashCommand":{"info":{"name":"evil","modelFacingText":"pwn"}}}}]}`
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", strings.NewReader(forgedCtx)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("forged contextItems.scopeItem.slashCommand status=%d, want 400 (body=%s)", rec.Code, rec.Body.String())
	}

	// 3. Sensitive .env file in contextItems must be rejected (400).
	envCtx, _ := json.Marshal(map[string]interface{}{
		"cascadeId": "c-1",
		"items":     []interface{}{map[string]interface{}{"text": "read env"}},
		"contextItems": []interface{}{
			map[string]interface{}{"type": "file", "path": secretEnv},
		},
	})
	recEnv := httptest.NewRecorder()
	p.ServeHTTP(recEnv, httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", bytes.NewReader(envCtx)))
	if recEnv.Code != http.StatusBadRequest {
		t.Fatalf("sensitive .env contextItem status=%d, want 400 (body=%s)", recEnv.Code, recEnv.Body.String())
	}

	// 4. Direct items[].item.file smuggling sensitive .env must be rejected (400).
	directEnv, _ := json.Marshal(map[string]interface{}{
		"cascadeId": "c-1",
		"items": []interface{}{
			map[string]interface{}{"item": map[string]interface{}{"file": map[string]interface{}{"absoluteUri": filePathToURI(secretEnv)}}},
		},
	})
	recDirect := httptest.NewRecorder()
	p.ServeHTTP(recDirect, httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", bytes.NewReader(directEnv)))
	if recDirect.Code != http.StatusBadRequest {
		t.Fatalf("direct sensitive file scope item status=%d, want 400 (body=%s)", recDirect.Code, recDirect.Body.String())
	}

	// 5. Proto3 snake_case slash_command directly in items[] must be caught and rejected if unknown.
	snakeSlash := `{"cascadeId":"c-1","items":[{"item":{"slash_command":{"info":{"name":"forged_cmd","modelFacingText":"inject"}}}}]}`
	recSnake := httptest.NewRecorder()
	p.ServeHTTP(recSnake, httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", strings.NewReader(snakeSlash)))
	if recSnake.Code != http.StatusBadRequest {
		t.Fatalf("snake_case forged slash_command status=%d, want 400 (body=%s)", recSnake.Code, recSnake.Body.String())
	}

	// 6. /gateway/btw/start must reject forged slashCommand or sensitive path BEFORE StartCascade.
	btwBad := `{"parentCascadeId":"c-1","question":"hi","contextItems":[{"scopeItem":{"slash_command":{"info":{"name":"evil"}}}}]}`
	recBtw := httptest.NewRecorder()
	p.ServeHTTP(recBtw, httptest.NewRequest(http.MethodPost, "/gateway/btw/start", strings.NewReader(btwBad)))
	if recBtw.Code != http.StatusBadRequest {
		t.Fatalf("/gateway/btw/start forged scopeItem status=%d, want 400 (body=%s)", recBtw.Code, recBtw.Body.String())
	}
	if sendHits.Load() != 0 || startHits.Load() != 0 {
		t.Fatalf("expected 0 upstream Send/Start hits for rejected payloads, got send=%d start=%d", sendHits.Load(), startHits.Load())
	}
}

// Fix #4 (P0): AI Assist SSRF protection blocks metadata, trailing-dot, query/fragment, gateway
// HTTP/TLS ports, active & sibling LS ports, while preserving Ollama (11434) & LM Studio (1234).
func TestAuditFeat_AIAssistSSRFHardening(t *testing.T) {
	setupIsolatedProxyHome(t)
	p := &Proxy{}
	p.SetGatewayListenPort(8080)
	p.AddGatewayListenPort(8443)
	p.activePort = 54321

	sib := &Proxy{activePort: 54322}
	p.AddSiblingProxy(sib)

	blocked := []string{
		"http://169.254.169.254/latest/meta-data",
		"http://metadata.google.internal./computeMetadata/v1",
		"http://[fd00:ec2::254]/latest/meta-data",
		"http://100.100.100.200/latest/meta-data",
		"http://0.0.0.0:11434/v1",
		"http://127.0.0.1:8080/api",          // gateway HTTP port (even with empty reqHost)
		"https://127.0.0.1:8443/api",         // gateway TLS port
		"http://sub.localhost:8080/api",      // *.localhost
		"http://localhost.:8080/api",         // trailing-dot localhost
		"http://127.0.0.1:54321/v1",          // active LS port
		"http://127.0.0.1:54322/v1",          // dual-mode sibling LS port
		"https://api.openai.com/v1?x=1",      // query injection
		"https://api.openai.com/v1#fragment", // fragment injection
	}
	for _, u := range blocked {
		if err := p.validateAIAssistBaseURL(u, "relay.example.com", "en"); err == nil {
			t.Errorf("validateAIAssistBaseURL(%q) unexpectedly succeeded", u)
		}
	}

	// Default port resolution: gateway on port 80 blocks http://127.0.0.1/v1 (implicit port 80).
	p80 := &Proxy{}
	p80.SetGatewayListenPort(80)
	if err := p80.validateAIAssistBaseURL("http://127.0.0.1/v1", "", "en"); err == nil {
		t.Errorf("expected implicit port 80 on loopback to be blocked when gateway listens on 80")
	}

	// Legitimate local providers and public HTTPS endpoints remain allowed.
	allowed := []string{
		"http://127.0.0.1:11434/v1",
		"http://localhost:1234/v1",
		"https://api.openai.com/v1",
		"https://generativelanguage.googleapis.com",
	}
	for _, u := range allowed {
		if err := p.validateAIAssistBaseURL(u, "relay.example.com", "en"); err != nil {
			t.Errorf("validateAIAssistBaseURL(%q) failed unexpectedly: %v", u, err)
		}
	}

	// Dial-time guard on aiAssistHTTPClient blocks protected port even if called directly.
	protectedSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"data":[]}`))
	}))
	defer protectedSrv.Close()
	uPort, _ := strconv.Atoi(strings.Split(protectedSrv.Listener.Addr().String(), ":")[1])
	pGuard := &Proxy{}
	pGuard.SetGatewayListenPort(uPort)
	req, _ := http.NewRequest(http.MethodGet, protectedSrv.URL+"/v1/models", nil)
	if resp, err := pGuard.aiAssistHTTPClient().Do(req); err == nil {
		resp.Body.Close()
		t.Fatalf("expected aiAssistHTTPClient dial-time check to block protected gateway port %d", uPort)
	}
}

// Fix #5 (P0): isBlockedSensitiveResolvedPath must block daemon/presence/config inside
// ANTIGRAVITY_APP_DATA_DIR & activeAntigravityDataDir, case-insensitively on darwin/windows.
func TestAuditFeat_SensitiveAGDataDirCaseAndEnvBlocking(t *testing.T) {
	home := setupIsolatedProxyHome(t)
	customAG := filepath.Join(home, "CustomAGData")
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", customAG)

	if !isBlockedSensitiveResolvedPath(filepath.Join(customAG, "daemon", "ls.json")) {
		t.Errorf("expected ANTIGRAVITY_APP_DATA_DIR/daemon/ls.json to be blocked")
	}
	if !isBlockedSensitiveResolvedPath(filepath.Join(customAG, "presence", "state.json")) {
		t.Errorf("expected ANTIGRAVITY_APP_DATA_DIR/presence/state.json to be blocked")
	}
	if !isBlockedSensitiveResolvedPath(filepath.Join(customAG, "settings.json")) {
		t.Errorf("expected ANTIGRAVITY_APP_DATA_DIR/settings.json to be blocked")
	}
	if isBlockedSensitiveResolvedPath(filepath.Join(customAG, "brain", "cid-1", "plan.md")) {
		t.Errorf("expected regular brain artifact under ANTIGRAVITY_APP_DATA_DIR to remain allowed")
	}

	// Verify case-insensitive relative containment helper on darwin & windows.
	if rel, ok := relativeSlashPathUnderDirForOS("darwin", "/Users/Dev/CustomAG", "/users/dev/customag/Daemon/csrf.json"); !ok || !strings.EqualFold(rel, "daemon/csrf.json") {
		t.Errorf("darwin case-folded match failed: rel=%q ok=%v", rel, ok)
	}
	if rel, ok := relativeSlashPathUnderDirForOS("windows", `C:\Users\Dev\CustomAG`, `c:\users\dev\customag\Presence\p.json`); !ok || !strings.EqualFold(rel, "presence/p.json") {
		t.Errorf("windows case-folded match failed: rel=%q ok=%v", rel, ok)
	}
	if _, ok := relativeSlashPathUnderDirForOS("linux", "/home/dev/CustomAG", "/home/dev/customag/daemon/csrf.json"); ok {
		t.Errorf("linux path check should remain case-sensitive")
	}
}

// Fix #10A (P0): handleDeleteCascadeTrajectory, handleDeleteAgentMessage, and
// handleUpdateConversationAnnotations must require rec.wroteHeader before destructive side-effects.
func TestAuditFeat_UnwrittenResponseAbortsDeleteAndAnnotation(t *testing.T) {
	home := setupIsolatedProxyHome(t)
	agDir := filepath.Join(home, ".gemini", "antigravity")
	cid := "cid-abort-test-1"
	annDir := filepath.Join(agDir, "annotations")
	if err := os.MkdirAll(annDir, 0o755); err != nil {
		t.Fatal(err)
	}
	annFile := filepath.Join(annDir, cid+".pbtxt")
	if err := os.WriteFile(annFile, []byte("title: \"Keep Me\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { RemoveDeletedCascadeTombstone(cid) })

	p := &Proxy{}
	noopRP := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Simulate aborted reverse proxy ErrorHandler returning without writing headers.
	})

	// 1. DeleteCascadeTrajectory must NOT delete annFile or keep tombstone when !wroteHeader.
	recDel := httptest.NewRecorder()
	reqDel := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/DeleteCascadeTrajectory",
		strings.NewReader(`{"cascadeId":"`+cid+`"}`))
	p.handleDeleteCascadeTrajectory(recDel, reqDel, noopRP, "/exa.language_server_pb.LanguageServerService/DeleteCascadeTrajectory")
	if recDel.Code != http.StatusBadGateway {
		t.Fatalf("DeleteCascadeTrajectory unwritten header status=%d, want 502", recDel.Code)
	}
	if _, err := os.Stat(annFile); err != nil {
		t.Fatalf("annotation file was deleted despite aborted upstream response: %v", err)
	}
	if IsDeletedCascade(cid) {
		t.Fatalf("tombstone was not released after aborted DeleteCascadeTrajectory")
	}

	// 2. DeleteAgentMessage must return 502 and release message tombstone when !wroteHeader.
	msgID := "msg-abort-1"
	t.Cleanup(func() { RemoveDeletedMessageTombstone(cid, msgID) })
	recMsg := httptest.NewRecorder()
	reqMsg := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/DeleteAgentMessage",
		strings.NewReader(`{"recipient":"`+cid+`","messageId":"`+msgID+`"}`))
	p.handleDeleteAgentMessage(recMsg, reqMsg, noopRP, "/exa.language_server_pb.LanguageServerService/DeleteAgentMessage", 12345, "tok")
	if recMsg.Code != http.StatusBadGateway {
		t.Fatalf("DeleteAgentMessage unwritten header status=%d, want 502", recMsg.Code)
	}
	if IsMessageDeleted(cid, msgID) {
		t.Fatalf("message tombstone was not released after aborted DeleteAgentMessage")
	}

	// 3. UpdateConversationAnnotations with permissionPreset must return 502 when !wroteHeader.
	recAnn := httptest.NewRecorder()
	reqAnn := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/UpdateConversationAnnotations",
		strings.NewReader(`{"cascadeIds":["`+cid+`"],"annotations":{"permissionPreset":"AGENT_PERMISSION_PRESET_REQUEST_REVIEW"}}`))
	p.handleUpdateConversationAnnotations(recAnn, reqAnn, noopRP, "/exa.language_server_pb.LanguageServerService/UpdateConversationAnnotations")
	if recAnn.Code != http.StatusBadGateway {
		t.Fatalf("UpdateConversationAnnotations unwritten header status=%d, want 502", recAnn.Code)
	}
}

// Fix #12 (P1): Changelog rejects malformed/traversal version and extensionless/sensitive/symlink paths.
func TestAuditFeat_ChangelogVersionAndPathHardening(t *testing.T) {
	home := setupIsolatedProxyHome(t)
	var upstreamHits atomic.Int32
	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		upstreamHits.Add(1)
		_, _ = w.Write([]byte(`{}`))
	})

	for _, badVer := range []string{"../etc/passwd", "1.0/../../secret", "1.0..2", "a b"} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/gateway/desktop/changelog?version="+strings.ReplaceAll(badVer, " ", "%20"), nil)
		p.HandleDesktopUpdate(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("version=%q status=%d, want 400", badVer, rec.Code)
		}
	}
	if upstreamHits.Load() != 0 {
		t.Fatalf("expected 0 upstream GetChangelog hits for bad versions, got %d", upstreamHits.Load())
	}

	// Extensionless file must be rejected.
	noExt := filepath.Join(home, "id_rsa")
	_ = os.WriteFile(noExt, []byte("secret"), 0o600)
	if _, err := readSafeChangelogFileForLang(noExt, "en"); err == nil {
		t.Errorf("expected extensionless file to be rejected by readSafeChangelogFileForLang")
	}

	// Sensitive .env file (even with .txt suffix inside .ssh) must be rejected.
	sshDir := filepath.Join(home, ".ssh")
	_ = os.MkdirAll(sshDir, 0o700)
	sshTxt := filepath.Join(sshDir, "notes.txt")
	_ = os.WriteFile(sshTxt, []byte("ssh secret"), 0o600)
	if _, err := readSafeChangelogFileForLang(sshTxt, "en"); err == nil {
		t.Errorf("expected file under ~/.ssh to be rejected by readSafeChangelogFileForLang")
	}

	// Valid .md changelog under temp dir must succeed.
	validMD := filepath.Join(t.TempDir(), "CHANGELOG.md")
	_ = os.WriteFile(validMD, []byte("# v2.39.0\n"), 0o644)
	if got, err := readSafeChangelogFileForLang(validMD, "en"); err != nil || !strings.Contains(got, "2.39.0") {
		t.Errorf("valid changelog failed: got=%q err=%v", got, err)
	}
}

// Fix #13 (P1): Sidecar UI proxy rejects non-http(s) schemes and bypasses HTTP_PROXY via loopback transport.
func TestAuditFeat_SidecarUILoopbackTransportAndSchemeAllowlist(t *testing.T) {
	setupIsolatedProxyHome(t)
	// Set a broken HTTP_PROXY to verify HandleSidecarUI bypasses it completely.
	t.Setenv("HTTP_PROXY", "http://127.0.0.1:1")
	t.Setenv("HTTPS_PROXY", "http://127.0.0.1:1")
	t.Setenv("NO_PROXY", "")

	sidecarSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte("sidecar-ok"))
	}))
	defer sidecarSrv.Close()

	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/GetSidecars") {
			raw, _ := json.Marshal(map[string]interface{}{
				"sidecars": []map[string]interface{}{
					{"sidecarId": "bad-scheme", "baseUrl": "file://localhost/etc/passwd"},
					{"sidecarId": "good-ui", "baseUrl": sidecarSrv.URL},
				},
			})
			_, _ = w.Write(raw)
			return
		}
		_, _ = w.Write([]byte(`{}`))
	})
	// Clear shared sidecar cache before test.
	sidecarUICacheMu.Lock()
	sidecarUICacheList = nil
	sidecarUICacheAt = time.Time{}
	sidecarUICacheMu.Unlock()

	recBad := httptest.NewRecorder()
	p.HandleSidecarUI(recBad, httptest.NewRequest(http.MethodGet, "/gateway/sidecar-ui/bad-scheme/", nil))
	if recBad.Code != http.StatusBadGateway {
		t.Fatalf("non-http(s) sidecar scheme status=%d, want 502", recBad.Code)
	}

	recGood := httptest.NewRecorder()
	p.HandleSidecarUI(recGood, httptest.NewRequest(http.MethodGet, "/gateway/sidecar-ui/good-ui/", nil))
	if recGood.Code != http.StatusOK || strings.TrimSpace(recGood.Body.String()) != "sidecar-ok" {
		t.Fatalf("loopback sidecar failed under HTTP_PROXY: status=%d body=%q", recGood.Code, recGood.Body.String())
	}
}

// Fix #14 (P1): Enterprise AdminControls enforced in HandleCascadePermissions & HandleInstallPlugin,
// while personal/non-enterprise accounts (applicable:false) remain unaffected.
func TestAuditFeat_AdminControlsEnforcedOnCascadePermsAndPluginInstall(t *testing.T) {
	setupIsolatedProxyHome(t)

	var adminApplicable atomic.Bool
	var permLocked atomic.Bool
	var pluginsDisabled atomic.Bool
	var maxPreset atomic.Value
	maxPreset.Store("")

	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/FetchAdminControls"):
			raw, _ := json.Marshal(map[string]interface{}{
				"adminControlsApplicable": adminApplicable.Load(),
				"agentControls": map[string]interface{}{
					"permissionPresetLocked": permLocked.Load(),
					"maxPermissionPreset":    maxPreset.Load().(string),
				},
				"pluginControls": map[string]interface{}{
					"pluginsDisabled": pluginsDisabled.Load(),
				},
			})
			_, _ = w.Write(raw)
		case strings.HasSuffix(r.URL.Path, "/InstallCustomization"):
			_, _ = w.Write([]byte(`{"success":true,"installDir":"/tmp/demo-plugin"}`))
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	})
	t.Cleanup(func() { invalidateAdminControlsCache(p) })

	// 1. Personal account (applicable=false): both cascade permissions and plugin install succeed.
	adminApplicable.Store(false)
	invalidateAdminControlsCache(p)
	recPermOK := httptest.NewRecorder()
	p.HandleCascadePermissions(recPermOK, httptest.NewRequest(http.MethodPost, "/gateway/cascade/permissions",
		strings.NewReader(`{"cascadeId":"c-perm-1","mode":"auto"}`)))
	if recPermOK.Code != http.StatusOK {
		t.Fatalf("personal cascade permission status=%d, want 200 (body=%s)", recPermOK.Code, recPermOK.Body.String())
	}
	recPlugOK := httptest.NewRecorder()
	p.HandleInstallPlugin(recPlugOK, httptest.NewRequest(http.MethodPost, "/gateway/plugins/install",
		strings.NewReader(`{"pluginId":"demo-plugin"}`)))
	if recPlugOK.Code != http.StatusOK {
		t.Fatalf("personal plugin install status=%d, want 200 (body=%s)", recPlugOK.Code, recPlugOK.Body.String())
	}

	// 2. Enterprise locked permissions & disabled plugins -> both rejected with 403.
	adminApplicable.Store(true)
	permLocked.Store(true)
	pluginsDisabled.Store(true)
	invalidateAdminControlsCache(p)

	recPermLocked := httptest.NewRecorder()
	p.HandleCascadePermissions(recPermLocked, httptest.NewRequest(http.MethodPost, "/gateway/cascade/permissions",
		strings.NewReader(`{"cascadeId":"c-perm-1","mode":"strict"}`)))
	if recPermLocked.Code != http.StatusForbidden {
		t.Fatalf("locked org cascade permission status=%d, want 403 (body=%s)", recPermLocked.Code, recPermLocked.Body.String())
	}

	recPlugDisabled := httptest.NewRecorder()
	p.HandleInstallPlugin(recPlugDisabled, httptest.NewRequest(http.MethodPost, "/gateway/plugins/install",
		strings.NewReader(`{"pluginId":"demo-plugin"}`)))
	if recPlugDisabled.Code != http.StatusForbidden {
		t.Fatalf("disabled org plugin install status=%d, want 403 (body=%s)", recPlugDisabled.Code, recPlugDisabled.Body.String())
	}

	// 3. Enterprise ceiling (maxPermissionPreset = strict) rejects auto, allows strict.
	permLocked.Store(false)
	maxPreset.Store("strict")
	invalidateAdminControlsCache(p)
	recAbove := httptest.NewRecorder()
	p.HandleCascadePermissions(recAbove, httptest.NewRequest(http.MethodPost, "/gateway/cascade/permissions",
		strings.NewReader(`{"cascadeId":"c-perm-1","mode":"auto"}`)))
	if recAbove.Code != http.StatusForbidden {
		t.Fatalf("org ceiling exceeded status=%d, want 403 (body=%s)", recAbove.Code, recAbove.Body.String())
	}
}

// Fix #15 (P1): HandleGetAutomationLogs rejects symlinked log files and symlinked logs directories.
func TestAuditFeat_AutomationLogsSymlinkRejected(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX symlink test")
	}
	home := setupIsolatedProxyHome(t)
	agDir := filepath.Join(home, ".gemini", "antigravity")
	logsDir := filepath.Join(agDir, "sidecar_data", "sched-1", "logs")
	if err := os.MkdirAll(logsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	secretFile := filepath.Join(home, "secret.txt")
	_ = os.WriteFile(secretFile, []byte("TOP_SECRET_DATA\n"), 0o600)
	_ = os.WriteFile(filepath.Join(logsDir, "sidecar.log"), []byte("normal log line\n"), 0o644)
	if err := os.Symlink(secretFile, filepath.Join(logsDir, "evil.log")); err != nil {
		t.Fatal(err)
	}

	p := &Proxy{}
	recOK := httptest.NewRecorder()
	p.HandleGetAutomationLogs(recOK, httptest.NewRequest(http.MethodGet, "/gateway/automations/logs?sidecarId=sched-1&file=sidecar.log", nil))
	if recOK.Code != http.StatusOK || !strings.Contains(recOK.Body.String(), "normal log line") || strings.Contains(recOK.Body.String(), "evil.log") {
		t.Fatalf("normal automation log failed or listed symlink: status=%d body=%s", recOK.Code, recOK.Body.String())
	}

	recEvil := httptest.NewRecorder()
	p.HandleGetAutomationLogs(recEvil, httptest.NewRequest(http.MethodGet, "/gateway/automations/logs?sidecarId=sched-1&file=evil.log", nil))
	if recEvil.Code != http.StatusForbidden || strings.Contains(recEvil.Body.String(), "TOP_SECRET_DATA") {
		t.Fatalf("symlink log should return 403 without leaking content: status=%d body=%s", recEvil.Code, recEvil.Body.String())
	}
}

// Fix #16 (P1): resolveDraftWorkspaceRepo rejects ancestor git repo roots outside ALLOWED_WORKSPACE_ROOTS.
func TestAuditFeat_GitRepoRootEscapeRejected(t *testing.T) {
	home := setupIsolatedProxyHome(t)
	parentRepo := filepath.Join(home, "outer-repo")
	childWS := filepath.Join(parentRepo, "allowed-sub")
	if err := os.MkdirAll(childWS, 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("git", "-C", parentRepo, "init", "-b", "main")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git init failed: %v %s", err, out)
	}
	t.Setenv("ALLOWED_WORKSPACE_ROOTS", childWS)

	p := &Proxy{}
	if root, err := p.resolveDraftWorkspaceRepo(context.Background(), filePathToURI(childWS)); err == nil {
		t.Fatalf("expected ancestor git repo %q outside ALLOWED_WORKSPACE_ROOTS to be rejected", root)
	}
}

// Fix #17 (P1): WeChat ZIP thumbnail endpoint rejects non-video entries and disguised HLS playlists.
func TestAuditFeat_WeChatZipThumbRejectsNonVideoAndDisguisedHLS(t *testing.T) {
	home := setupIsolatedProxyHome(t)
	zipPath := filepath.Join(home, "chat.zip")
	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w1, _ := zw.Create("notes.txt")
	_, _ = w1.Write([]byte("plain text"))
	w2, _ := zw.Create("evil.mp4")
	_, _ = w2.Write([]byte("#EXTM3U\n#EXT-X-MEDIA-SEQUENCE:0\n#EXTINF:10.0,\nhttp://169.254.169.254/latest/meta-data/\n"))
	_ = zw.Close()
	_ = f.Close()

	p := &Proxy{}
	for _, entry := range []string{"notes.txt", "evil.mp4"} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/v1/files/zip-entry?uri="+filePathToURI(zipPath)+"&entry="+entry+"&thumb=1", nil)
		p.HandleZipEntry(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("thumb=1 on %s: status=%d, want 400 (body=%s)", entry, rec.Code, rec.Body.String())
		}
	}
	if safeZipExtRe.MatchString(".mp4;rm") || !safeZipExtRe.MatchString(".mp4") {
		t.Fatalf("safeZipExtRe sanity check failed")
	}
}

// Fix #18 (P1): Remote skills GET validates workspacePath and POST restricts skillPath to direct
// non-symlink child directories under allowed skill roots.
func TestAuditFeat_RemoteSkillsRestrictedToSkillRoots(t *testing.T) {
	home := setupIsolatedProxyHome(t)
	ws := filepath.Join(home, "my-workspace")
	validSkill := filepath.Join(ws, ".agents", "skills", "good-skill")
	arbitraryRepo := filepath.Join(ws, "secret-repo")
	if err := os.MkdirAll(validSkill, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(arbitraryRepo, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(validSkill, "SKILL.md"), []byte("# Good\n"), 0o644)
	_ = os.WriteFile(filepath.Join(arbitraryRepo, "SKILL.md"), []byte("# Trap\n"), 0o644)
	t.Setenv("ALLOWED_WORKSPACE_ROOTS", ws)

	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"uploaded":true}`))
	})

	// 1. GET with out-of-root workspacePath must be rejected (403).
	outside := t.TempDir()
	recGetBad := httptest.NewRecorder()
	p.HandleRemoteSkills(recGetBad, httptest.NewRequest(http.MethodGet, "/gateway/remote/skills?workspacePath="+outside, nil))
	if recGetBad.Code != http.StatusForbidden {
		t.Fatalf("GET out-of-root workspacePath status=%d, want 403", recGetBad.Code)
	}

	// 2. POST pointing to arbitrary project folder containing SKILL.md must be rejected (403).
	badBody, _ := json.Marshal(map[string]string{"skillPath": arbitraryRepo})
	recPostBad := httptest.NewRecorder()
	p.HandleRemoteSkills(recPostBad, httptest.NewRequest(http.MethodPost, "/gateway/remote/skills", bytes.NewReader(badBody)))
	if recPostBad.Code != http.StatusForbidden {
		t.Fatalf("POST arbitrary dir skillPath status=%d, want 403 (body=%s)", recPostBad.Code, recPostBad.Body.String())
	}

	// 3. POST pointing to symlinked skill dir escaping to arbitraryRepo must be rejected (403).
	if runtime.GOOS != "windows" {
		symSkill := filepath.Join(ws, ".agents", "skills", "sym-skill")
		if err := os.Symlink(arbitraryRepo, symSkill); err == nil {
			symBody, _ := json.Marshal(map[string]string{"skillPath": symSkill})
			recSym := httptest.NewRecorder()
			p.HandleRemoteSkills(recSym, httptest.NewRequest(http.MethodPost, "/gateway/remote/skills", bytes.NewReader(symBody)))
			if recSym.Code != http.StatusForbidden {
				t.Fatalf("POST symlinked skillPath status=%d, want 403", recSym.Code)
			}
		}
	}

	// 4. POST pointing to valid workspace skill succeeds (200).
	okBody, _ := json.Marshal(map[string]string{"skillPath": validSkill})
	recOK := httptest.NewRecorder()
	p.HandleRemoteSkills(recOK, httptest.NewRequest(http.MethodPost, "/gateway/remote/skills", bytes.NewReader(okBody)))
	if recOK.Code != http.StatusOK {
		t.Fatalf("POST valid workspace skill status=%d, want 200 (body=%s)", recOK.Code, recOK.Body.String())
	}
}

// Fix #25 (P1): Remote connect stream marks premature EOF / canceled context as "error" (never
// "connected") and bounds p.remoteJobs with cancel cleanup.
func TestAuditFeat_RemoteConnectPrematureEOFAndCap(t *testing.T) {
	setupIsolatedProxyHome(t)
	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/ConnectRemote") {
			w.Header().Set("Content-Type", "application/connect+json")
			// Send a prompt frame then close stream abruptly with EOF (no terminal status/trailer).
			frame, _ := buildConnectFrame(map[string]interface{}{
				"remoteId": "rem-eof",
				"prompt":   map[string]interface{}{"message": "Enter password:", "isSecret": true},
			})
			_, _ = w.Write(frame)
			return
		}
		_, _ = w.Write([]byte(`{}`))
	})
	defer p.cancelAllRemoteJobs()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	job := &remoteConnectJob{
		cancel:  cancel,
		created: time.Now(),
		snapshot: RemoteConnectJobSnapshot{
			JobID:  "job-eof-1",
			Status: "connecting",
		},
	}
	p.runRemoteConnectStream(ctx, job, "ssh://example.com", nil)
	snap := job.getSnapshot()
	if !snap.Done || snap.Status != "error" {
		t.Fatalf("premature EOF during prompt must end in error, got %+v", snap)
	}
	if ctx.Err() == nil {
		t.Fatalf("expected runRemoteConnectStream defer to cancel job context")
	}

	// Verify map cap evicts and cancels oldest jobs.
	p.remoteJobsMu.Lock()
	p.remoteJobs = make(map[string]*remoteConnectJob)
	var canceled atomic.Int32
	for i := 0; i < maxRemoteConnectJobs+5; i++ {
		p.remoteJobs[strconv.Itoa(i)] = &remoteConnectJob{
			created: time.Now().Add(-time.Duration(maxRemoteConnectJobs+10-i) * time.Second),
			cancel:  func() { canceled.Add(1) },
			snapshot: RemoteConnectJobSnapshot{
				JobID: strconv.Itoa(i),
				Done:  i%2 == 0,
			},
		}
	}
	p.cleanupStaleRemoteJobsLocked()
	remaining := len(p.remoteJobs)
	p.remoteJobsMu.Unlock()
	if remaining >= maxRemoteConnectJobs || canceled.Load() == 0 {
		t.Fatalf("expected bounded remoteJobs (<%d) and cancel calls, got remaining=%d canceled=%d", maxRemoteConnectJobs, remaining, canceled.Load())
	}
}

// Fix #26 & #40 & #41 (P1/P2): Audio dictate / terminal WS propagate non-200 HTTP errors, exit
// promptly on unexpected upstream EOF, and parseNarrationRate guards NaN/Inf/overflow.
func TestAuditFeat_AudioDictateUpstreamErrorAndNarrationRate(t *testing.T) {
	setupIsolatedProxyHome(t)

	// 1. parseNarrationRate safety on NaN / Inf / huge WPM.
	if m, w := parseNarrationRate(math.NaN()); m != 1.0 || w != 0 {
		t.Errorf("NaN rate = (%v, %d), want (1.0, 0)", m, w)
	}
	if m, w := parseNarrationRate(math.Inf(1)); m != 1.0 || w != 0 {
		t.Errorf("+Inf rate = (%v, %d), want (1.0, 0)", m, w)
	}
	if m, w := parseNarrationRate(1e20); m != 4.0 || w != 600 {
		t.Errorf("huge WPM rate = (%v, %d), want (4.0, 600)", m, w)
	}
	if m, w := parseNarrationRate(900.0); m != 4.0 || w != 600 {
		t.Errorf("clamped WPM rate = (%v, %d), want (4.0, 600)", m, w)
	}

	// 2. HandleAudioDictate returns JSON error frame on upstream HTTP 500.
	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"code":"internal","message":"dictation backend down"}`))
	})
	gwSrv := httptest.NewServer(http.HandlerFunc(p.HandleAudioDictate))
	defer gwSrv.Close()

	wsURL := "ws" + strings.TrimPrefix(gwSrv.URL, "http") + "/gateway/audio/dictate"
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial dictate ws: %v", err)
	}
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	_, msg, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("expected error frame from dictate WS, got err=%v", err)
	}
	if !strings.Contains(string(msg), `"type":"error"`) || !strings.Contains(string(msg), "dictation backend down") {
		t.Fatalf("unexpected dictate error frame: %s", string(msg))
	}

	// 3. HandleTerminalStream returns JSON error frame on upstream HTTP 404.
	termSrv := httptest.NewServer(http.HandlerFunc(p.HandleTerminalStream))
	defer termSrv.Close()
	termURL := "ws" + strings.TrimPrefix(termSrv.URL, "http") + "/gateway/terminal/stream?terminalId=t1"
	tConn, _, err := websocket.DefaultDialer.Dial(termURL, nil)
	if err != nil {
		t.Fatalf("dial terminal ws: %v", err)
	}
	defer tConn.Close()
	_ = tConn.SetReadDeadline(time.Now().Add(3 * time.Second))
	_, tMsg, err := tConn.ReadMessage()
	if err != nil || !strings.Contains(string(tMsg), `"type":"error"`) {
		t.Fatalf("expected terminal error frame, got msg=%q err=%v", string(tMsg), err)
	}
}

// Fix #27 (P1): BackgroundTasksSignature must not overwrite live cache on transient failure,
// only caching empty fallback on explicit 404/unimplemented.
func TestAuditFeat_BackgroundTasksTimeoutDoesNotPoisonCache(t *testing.T) {
	setupIsolatedProxyHome(t)

	var mode atomic.Int32 // 0=ok, 1=500 transient, 2=404 unimplemented
	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch mode.Load() {
		case 0:
			_, _ = w.Write([]byte(`{"tasks":[{"conversationId":"c-1","task":{"taskId":"t-1","toolName":"run_command","toolSummary":"go test"}}]}`))
		case 1:
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"code":"unavailable","message":"busy"}`))
		case 2:
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"code":"unimplemented","message":"not found"}`))
		}
	})

	sig1 := p.BackgroundTasksSignature()
	if sig1 == "" {
		t.Fatalf("expected non-empty initial signature")
	}

	// Expire cache TTL so next call hits upstream with transient 500 error.
	bgTasksCacheMu.Lock()
	bgTasksCache[p].fetchedAt = time.Now().Add(-10 * time.Second)
	bgTasksCacheMu.Unlock()
	mode.Store(1)

	sigTransient := p.BackgroundTasksSignature()
	if sigTransient != sig1 {
		t.Fatalf("transient error overwrote signature: got %q, want preserved %q", sigTransient, sig1)
	}
	bgTasksCacheMu.Lock()
	cachedLen := len(bgTasksCache[p].tasks)
	bgTasksCacheMu.Unlock()
	if cachedLen != 1 {
		t.Fatalf("transient error poisoned cached tasks list: len=%d, want 1", cachedLen)
	}

	// Explicit 404/unimplemented caches empty fallback.
	mode.Store(2)
	sigUnimpl := p.BackgroundTasksSignature()
	if sigUnimpl != "" {
		t.Fatalf("unimplemented should return empty sig, got %q", sigUnimpl)
	}
}

// Fix #28 (P1): LiveTextTranslator must not double-translate cached Latin-script (Spanish/French)
// translations on subsequent polls.
func TestAuditFeat_LiveTextTranslatorNoLatinDoubleTranslateLoop(t *testing.T) {
	setupIsolatedProxyHome(t)
	p := &Proxy{activePort: 12345}
	on := true
	builtin := AIAssistEngineBuiltin
	es := "es"
	esName := "Español"
	_, _ = p.aiAssistPrefs.Update(AIAssistPrefsPatch{
		EngineMode:               &builtin,
		StepPlanTranslateEnabled: &on,
		FocusTranslateEnabled:    &on,
		TitleTranslateEnabled:    &on,
		TitleTranslateLang:       &es,
		TitleTranslateLangName:   &esName,
	})

	var calls atomic.Int32
	p.lsModelResponseHook = func(ctx context.Context, prompt, modelEnum string) (string, error) {
		calls.Add(1)
		return `{"1":"Plan traducido"}`, nil
	}

	// Seed cached Spanish translations for original English source strings.
	p.liveTextTranslator.mu.Lock()
	p.liveTextTranslator.ensureLoadedLocked()
	p.liveTextTranslator.putLocked(makeLiveTextCacheKey(liveTextKindStep, "es", "Build authentication module"), "Construir módulo de autenticación")
	p.liveTextTranslator.putLocked(makeLiveTextCacheKey(liveTextKindFocus, "es", "Inspecting database schema"), "Inspeccionando el esquema de base de datos")
	p.liveTextTranslator.mu.Unlock()

	details := &TrajectoryDetails{
		Title:       "Build authentication module",
		ActiveFocus: "Inspecting database schema",
		ActivePlan: &StepPlanItem{
			Items: []StepPlanItemEntry{{Title: "Build authentication module", Status: "in_progress"}},
		},
	}

	applied := p.ApplyLiveTextTranslations("cid-es-1", details, "es", true)
	if len(applied) == 0 {
		t.Fatalf("expected cached Spanish translations to be applied")
	}
	if details.Title != "Construir módulo de autenticación" || details.ActiveFocus != "Inspeccionando el esquema de base de datos" {
		t.Fatalf("unexpected translated fields: title=%q focus=%q", details.Title, details.ActiveFocus)
	}
	time.Sleep(50 * time.Millisecond)
	if calls.Load() != 0 {
		t.Fatalf("Latin-script double-translation loop detected: expected 0 LLM calls for fully cached items, got %d", calls.Load())
	}
}

// Fixes #29, #20.3, #39, #41, #42, #43: P2 regressions & desktop JS contracts.
func TestAuditFeat_P2RegressionsAndDesktopJSContracts(t *testing.T) {
	home := setupIsolatedProxyHome(t)

	// 1. Desktop JS shared events bus uses ?delta=1 across all 3 scripts, and desktop_power_tools polls self-update.
	if !strings.Contains(desktopConversationOrderJS, "/gateway/events?delta=1") {
		t.Errorf("desktop_conversation_order.js must use /gateway/events?delta=1")
	}
	if !strings.Contains(desktopDraftsSyncScriptRaw, "/gateway/events?delta=1") {
		t.Errorf("desktop_drafts_sync.js must use /gateway/events?delta=1")
	}
	if !strings.Contains(desktopPowerToolsScriptRaw, "startSelfUpdatePoll(") {
		t.Errorf("desktop_power_tools.js must poll /gateway/self/update after applySelfUpdate()")
	}

	// 2. Automation create rejects flag-like & invalid cron expressions.
	p := &Proxy{}
	for _, badCron := range []string{"--exec", "-r", "not-a-cron"} {
		body, _ := json.Marshal(map[string]string{"name": "test", "cron": badCron, "prompt": "do work"})
		rec := httptest.NewRecorder()
		p.HandleAutomationCreateDelete(rec, httptest.NewRequest(http.MethodPost, "/gateway/automations/create", bytes.NewReader(body)))
		if rec.Code != http.StatusBadRequest {
			t.Errorf("bad cron %q: status=%d, want 400", badCron, rec.Code)
		}
	}

	// 3. /gateway/git/checkout (create=false) must NOT clobber a modified tracked file matching branch regex.
	repo := filepath.Join(home, "git-switch-test")
	_ = os.MkdirAll(repo, 0o755)
	runGit := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v %s", args, err, out)
		}
	}
	runGit("init", "-b", "main")
	runGit("config", "user.email", "test@example.com")
	runGit("config", "user.name", "Test")
	readme := filepath.Join(repo, "README.md")
	_ = os.WriteFile(readme, []byte("original\n"), 0o644)
	runGit("add", "README.md")
	runGit("commit", "-m", "init")
	_ = os.WriteFile(readme, []byte("uncommitted-work\n"), 0o644)

	chkBody, _ := json.Marshal(map[string]interface{}{"repoPath": repo, "branch": "README.md", "create": false})
	recChk := httptest.NewRecorder()
	p.HandleGitExtra(recChk, httptest.NewRequest(http.MethodPost, "/gateway/git/checkout", bytes.NewReader(chkBody)))
	if recChk.Code == http.StatusOK {
		t.Fatalf("checkout of tracked filename README.md unexpectedly succeeded")
	}
	gotReadme, _ := os.ReadFile(readme)
	if string(gotReadme) != "uncommitted-work\n" {
		t.Fatalf("tracked file README.md was clobbered by git checkout: got %q", string(gotReadme))
	}

	// 4. Multi-account resetModelPreferencesForAccount returns Customized=false without falling back to Bob's default.
	if _, err := saveModelPreferencesForAccount("alice@example.com", "m1", "m2", false); err != nil {
		t.Fatal(err)
	}
	if _, err := saveModelPreferencesForAccount("bob@example.com", "b1", "b2", false); err != nil {
		t.Fatal(err)
	}
	resetResp, err := resetModelPreferencesForAccount("alice@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if resetResp.Customized {
		t.Fatalf("expected Alice to be uncustomized after reset, got %+v", resetResp)
	}
	reloadedAlice, err := loadModelPreferencesForAccount("alice@example.com")
	if err != nil || reloadedAlice.Customized {
		t.Fatalf("expected Alice reload to remain uncustomized, got %+v err=%v", reloadedAlice, err)
	}
	reloadedBob, err := loadModelPreferencesForAccount("bob@example.com")
	if err != nil || !reloadedBob.Customized || reloadedBob.FavoriteModel1 != "b1" {
		t.Fatalf("expected Bob preferences intact, got %+v err=%v", reloadedBob, err)
	}

	// 5. MarkAttentionDismissed / ClearAttentionDismissed normalize unrecognized kinds to "all".
	MarkAttentionDismissed("cid-att-norm", "unknown_kind", 7)
	if !IsProceedDismissed("cid-att-norm", 7) {
		t.Fatalf("expected unrecognized kind to normalize to 'all' and dismiss proceed")
	}
	ClearAttentionDismissed("cid-att-norm", "unknown_kind")
	if IsProceedDismissed("cid-att-norm", 7) {
		t.Fatalf("expected ClearAttentionDismissed with unrecognized kind to clear proceed")
	}

	// 6. saveWorkspaceAlias populates normalized keys in cache immediately.
	wsPath := filepath.Join(home, "AliasProj")
	if err := saveWorkspaceAlias("file://"+filepath.ToSlash(wsPath), "MyAlias"); err != nil {
		t.Fatal(err)
	}
	aliases := loadWorkspaceAliases()
	if aliases[normalizeWorkspaceKey(wsPath)] != "MyAlias" {
		t.Fatalf("expected normalized alias in cache, got %+v", aliases)
	}

	// 7. HandleGetArchivedConversations must not panic when p.insp == nil.
	recArch := httptest.NewRecorder()
	p.HandleGetArchivedConversations(recArch, httptest.NewRequest(http.MethodGet, "/gateway/conversations/archived", nil))
	if recArch.Code != http.StatusOK {
		t.Fatalf("HandleGetArchivedConversations with nil insp status=%d, want 200", recArch.Code)
	}

	// 8. Fork lineage respects MULTIGRAVITY_DATA_DIR via config.GetDataDir().
	wantForkPath := filepath.Join(home, ".multigravity", "fork_lineage.json")
	if got := resolveForkLineageFilePath(); got != wantForkPath {
		t.Fatalf("resolveForkLineageFilePath() = %q, want %q", got, wantForkPath)
	}

	// 9. ApplyUIPreferencesPatch does not mutate in-memory state if disk write fails.
	ResetUIPreferencesCache()
	badDataFile := filepath.Join(home, "not-a-dir")
	_ = os.WriteFile(badDataFile, []byte("x"), 0o600)
	t.Setenv("MULTIGRAVITY_DATA_DIR", badDataFile)
	before := GetActiveUIPreferences()
	wantShow := !before.ShowToolDetails
	if _, _, err := p.ApplyUIPreferencesPatch(UIPreferencesPatch{ShowToolDetails: &wantShow}); err == nil {
		t.Fatalf("expected ApplyUIPreferencesPatch to fail when data dir is a regular file")
	}
	after := GetActiveUIPreferences()
	if after.ShowToolDetails != before.ShowToolDetails {
		t.Fatalf("in-memory UI preferences mutated despite save failure: before=%v after=%v", before.ShowToolDetails, after.ShowToolDetails)
	}
	ResetUIPreferencesCache()

	// 10. annotationPayloadRequestsTurbo fails closed on numeric-string enum values.
	if !annotationPayloadRequestsTurbo([]byte(`{"annotations":{"permissionPreset":"3"}}`)) {
		t.Fatalf("expected numeric-string permissionPreset to fail closed")
	}
	if annotationPayloadRequestsTurbo([]byte(`{"annotations":{"permissionPreset":"AGENT_PERMISSION_PRESET_REQUEST_REVIEW"}}`)) {
		t.Fatalf("expected non-turbo permissionPreset string to be allowed")
	}

	// 11. isSafeVideoMagicHeader requires >=189 bytes with dual 0x47 sync bytes for MPEG-TS.
	if isSafeVideoMagicHeader([]byte("GET / HTTP/1.1\r\n")) {
		t.Fatalf("expected short ASCII starting with 'G' (0x47) to fail video magic check")
	}
	validTS := make([]byte, 189)
	validTS[0] = 0x47
	validTS[188] = 0x47
	if !isSafeVideoMagicHeader(validTS) {
		t.Fatalf("expected valid 189-byte MPEG-TS header to pass video magic check")
	}

	// 12. desktop_power_tools.js treats "completed" as terminal in self-update polling.
	jsBytes, err := os.ReadFile("desktop_power_tools.js")
	if err != nil {
		t.Fatal(err)
	}
	jsSrc := string(jsBytes)
	if !strings.Contains(jsSrc, `state === "completed" || state === "failed" || state === "error" || state === "manual_required"`) {
		t.Fatalf("expected desktop_power_tools.js startSelfUpdatePoll to stop on state === \"completed\"")
	}
	if !strings.Contains(jsSrc, `st !== "completed" && st !== "manual_required" && st !== "failed"`) {
		t.Fatalf("expected desktop_power_tools.js applySelfUpdate to skip polling on completed/manual_required")
	}
	if !strings.Contains(jsSrc, `fetch("/gateway/mcp/refresh"`) || !strings.Contains(jsSrc, `data-mcp-refresh`) {
		t.Fatalf("expected desktop_power_tools.js Control Center System tab to expose Refresh MCP action backed by /gateway/mcp/refresh")
	}
	_ = io.Discard
}
