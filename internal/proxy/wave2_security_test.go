package proxy

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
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

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/e2ee"
	"antigravity-mobile/internal/inspector"

	"github.com/gorilla/websocket"
)

func TestWave2_ZipPrivateCacheAndTransferLimits(t *testing.T) {
	tmpHome := t.TempDir()
	if resolved, err := filepath.EvalSymlinks(tmpHome); err == nil {
		tmpHome = resolved
	}
	dataDir := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("USERPROFILE", tmpHome)
	t.Setenv("MULTIGRAVITY_DATA_DIR", dataDir)
	resetWorkspaceRootsForTest()
	t.Cleanup(resetWorkspaceRootsForTest)

	// 1. zipEntryCacheDir must live inside private config.GetDataDir()/cache/zip-entries, NOT os.TempDir()
	wantDir := filepath.Join(dataDir, "cache", "zip-entries")
	if got := zipEntryCacheDir(); got != wantDir {
		t.Fatalf("zipEntryCacheDir() = %q, want %q", got, wantDir)
	}

	// Build a test ZIP with an 11 MiB entry (compresses to ~11 KiB on disk) and a 65 MiB entry (~65 KiB compressed)
	zipPath := filepath.Join(tmpHome, "big-chat.zip")
	payload11MB := bytes.Repeat([]byte("A"), 11*1024*1024)
	payload65MB := bytes.Repeat([]byte("B"), 65*1024*1024)
	buildTestZip(t, zipPath, map[string][]byte{
		"media/sample11.bin": payload11MB,
		"media/relay65.bin":  payload65MB,
	})

	// Materialize directly to check directory (0700) and file (0600) permissions
	rc, err := zip.OpenReader(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	var entry11 *zip.File
	for _, f := range rc.File {
		if f.Name == "media/sample11.bin" {
			entry11 = f
			break
		}
	}
	matPath, err := materializeZipEntryFile(zipPath, entry11)
	_ = rc.Close()
	if err != nil {
		t.Fatalf("materializeZipEntryFile: %v", err)
	}
	if !strings.HasPrefix(matPath, wantDir+string(filepath.Separator)) {
		t.Fatalf("materialized path %q is not inside private cache dir %q", matPath, wantDir)
	}
	if runtime.GOOS != "windows" {
		if dirInfo, err := os.Stat(wantDir); err != nil || dirInfo.Mode().Perm() != 0o700 {
			t.Fatalf("cache dir perm = %v err=%v, want 0700", dirInfo, err)
		}
		if fileInfo, err := os.Stat(matPath); err != nil || fileInfo.Mode().Perm() != 0o600 {
			t.Fatalf("materialized file perm = %v err=%v, want 0600", fileInfo, err)
		}
	}

	// 2. Enforce preview limit (5 MiB) and download limit (10 MiB) on HandleZipEntry -> 413
	ResetFileTransferPrefsCache()
	t.Cleanup(ResetFileTransferPrefsCache)
	p := &Proxy{}
	minPrev := 5
	minDown := 10
	if _, err := p.ApplyFileTransferPrefsPatch(FileTransferPrefsPatch{
		MaxPreviewMB:  &minPrev,
		MaxDownloadMB: &minDown,
	}); err != nil {
		t.Fatalf("ApplyFileTransferPrefsPatch: %v", err)
	}

	reqPreview := httptest.NewRequest(http.MethodGet,
		"/api/v1/files/zip-entry?uri="+url.QueryEscape(zipPath)+"&entry="+url.QueryEscape("media/sample11.bin")+"&inline_guard=1",
		nil)
	recPreview := httptest.NewRecorder()
	p.HandleZipEntry(recPreview, reqPreview)
	if recPreview.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413 for oversized zip entry preview, got %d body=%s", recPreview.Code, recPreview.Body.String())
	}

	// 3. Enforce download limit on HandleZipEntry (?download=1) -> 413
	reqDownload := httptest.NewRequest(http.MethodGet,
		"/api/v1/files/zip-entry?uri="+url.QueryEscape(zipPath)+"&entry="+url.QueryEscape("media/sample11.bin")+"&download=1",
		nil)
	recDownload := httptest.NewRecorder()
	p.HandleZipEntry(recDownload, reqDownload)
	if recDownload.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413 for oversized zip entry download, got %d body=%s", recDownload.Code, recDownload.Body.String())
	}

	// 4. Enforce hard 64 MiB Relay ceiling even when user download limit is unlimited (0)
	unlimited := 0
	if _, err := p.ApplyFileTransferPrefsPatch(FileTransferPrefsPatch{MaxDownloadMB: &unlimited}); err != nil {
		t.Fatalf("ApplyFileTransferPrefsPatch unlimited: %v", err)
	}
	reqRelay := httptest.NewRequest(http.MethodGet,
		"/api/v1/files/zip-entry?uri="+url.QueryEscape(zipPath)+"&entry="+url.QueryEscape("media/relay65.bin")+"&download=1",
		nil)
	reqRelay = reqRelay.WithContext(e2ee.WithRelayTransport(reqRelay.Context()))
	recRelay := httptest.NewRecorder()
	p.HandleZipEntry(recRelay, reqRelay)
	if recRelay.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413 for 65 MiB zip entry over 64 MiB relay cap, got %d body=%s", recRelay.Code, recRelay.Body.String())
	}
}

func TestWave2_UnifiedGeminiConfigLockAndAtomicWrite(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	cfgPath := resolveLocalGeminiConfigPath()
	if err := os.MkdirAll(filepath.Dir(cfgPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfgPath, []byte(`{"existing":"keep","sidecars":{"s0":{"enabled":true}}}`), 0o600); err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		i := i
		wg.Add(1)
		go func() {
			defer wg.Done()
			sid := fmt.Sprintf("sidecar-%d", i)
			if _, err := writeLocalPermissionPreset("default"); err != nil {
				t.Errorf("writeLocalPermissionPreset: %v", err)
			}
			if err := appendLocalBrowserWhitelist(fmt.Sprintf("https://example-%d.com", i)); err != nil {
				t.Errorf("appendLocalBrowserWhitelist: %v", err)
			}
			if err := updateLocalSidecarEnabled(sid, true); err != nil {
				t.Errorf("updateLocalSidecarEnabled: %v", err)
			}
			if err := updateLocalSidecarProject(sid, fmt.Sprintf("proj-%d", i)); err != nil {
				t.Errorf("updateLocalSidecarProject: %v", err)
			}
			if i%2 == 0 {
				if err := removeLocalSidecarFromConfig(sid); err != nil {
					t.Errorf("removeLocalSidecarFromConfig: %v", err)
				}
			}
		}()
	}
	wg.Wait()

	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatalf("ReadFile config.json: %v", err)
	}
	var doc map[string]interface{}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("config.json corrupted after concurrent writes: %v\nraw=%s", err, string(raw))
	}
	if doc["existing"] != "keep" {
		t.Fatalf("unrelated key lost during concurrent mutations: %v", doc["existing"])
	}
	if runtime.GOOS != "windows" {
		fi, err := os.Stat(cfgPath)
		if err != nil {
			t.Fatal(err)
		}
		if fi.Mode().Perm() != 0o600 {
			t.Fatalf("config.json perm = %o, want 0600", fi.Mode().Perm())
		}
	}
	entries, _ := os.ReadDir(filepath.Dir(cfgPath))
	for _, e := range entries {
		if strings.Contains(e.Name(), ".tmp") {
			t.Fatalf("leftover temp file next to config.json: %s", e.Name())
		}
	}
}

func TestWave2_HostPolicyEnvSwitches(t *testing.T) {
	t.Run("defaults_are_false", func(t *testing.T) {
		t.Setenv("MGY_DISABLE_TERMINAL", "")
		t.Setenv("MULTIGRAVITY_DISABLE_TERMINAL", "")
		t.Setenv("MGY_DISABLE_TURBO", "")
		t.Setenv("MULTIGRAVITY_DISABLE_TURBO", "")
		t.Setenv("MGY_DISABLE_REMOTE_UPDATE", "")
		t.Setenv("MULTIGRAVITY_DISABLE_REMOTE_UPDATE", "")
		if config.GetDisableTerminal() || config.GetDisableTurbo() || config.GetDisableRemoteUpdate() {
			t.Fatalf("expected all host policy disable flags to default to false")
		}
	})

	t.Run("MGY_DISABLE_TERMINAL", func(t *testing.T) {
		t.Setenv("MGY_DISABLE_TERMINAL", "1")
		var terminalHits atomic.Int32
		p, _ := newPhase4MockProxy(t, func(w http.ResponseWriter, r *http.Request) {
			if isTerminalRPCPath(r.URL.Path) {
				terminalHits.Add(1)
			}
			w.WriteHeader(http.StatusOK)
		})

		cases := []struct {
			method string
			path   string
			body   string
		}{
			{http.MethodGet, "/gateway/terminals", ""},
			{http.MethodPost, "/gateway/terminal/create", `{}`},
			{http.MethodPost, "/gateway/terminal/input", `{"terminalId":"t1","input":"ls\n"}`},
			{http.MethodPost, "/gateway/terminal/close", `{"terminalId":"t1"}`},
			{http.MethodGet, "/gateway/terminal/stream?terminalId=t1", ""},
			{http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/CreateTerminal", `{}`},
			{http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/ListTerminals", `{}`},
			{http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendTerminalInput", `{}`},
			{http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/CloseTerminal", `{}`},
			{http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/StreamTerminalOutput", `{}`},
		}
		for _, tc := range cases {
			rec := httptest.NewRecorder()
			p.ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body)))
			if rec.Code != http.StatusForbidden {
				t.Errorf("%s %s: status=%d, want 403 body=%s", tc.method, tc.path, rec.Code, rec.Body.String())
			}
			var errObj map[string]string
			if err := json.Unmarshal(rec.Body.Bytes(), &errObj); err != nil || errObj["error"] != "terminal access disabled by host policy" {
				t.Errorf("%s %s: unexpected body=%s", tc.method, tc.path, rec.Body.String())
			}
		}
		if terminalHits.Load() != 0 {
			t.Fatalf("expected 0 upstream terminal RPC hits when MGY_DISABLE_TERMINAL=1, got %d", terminalHits.Load())
		}
	})

	t.Run("MGY_DISABLE_TURBO", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("HOME", home)
		t.Setenv("USERPROFILE", home)
		t.Setenv("MGY_DISABLE_TURBO", "1")
		var permHits atomic.Int32
		p, _ := newPhase4MockProxy(t, func(w http.ResponseWriter, r *http.Request) {
			if strings.HasSuffix(r.URL.Path, "/UpdatePermissionSettings") ||
				strings.HasSuffix(r.URL.Path, "/UpdateConversationAnnotations") ||
				strings.HasSuffix(r.URL.Path, "/SetCascadeTrajectoryMetadata") {
				permHits.Add(1)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{}`))
		})

		blockedCases := []struct {
			path string
			body string
		}{
			{"/gateway/permissions", `{"mode":"turbo"}`},
			{"/gateway/permissions", `{"preset":"auto"}`},
			{"/gateway/permissions", `{"mode":"auto"}`},
			{"/gateway/cascade/permissions", `{"cascadeId":"11111111-2222-3333-4444-555555555555","mode":"turbo"}`},
			{"/gateway/cascade/permissions", `{"cascadeId":"11111111-2222-3333-4444-555555555555","mode":"auto"}`},
			{"/api/exa.language_server_pb.LanguageServerService/UpdatePermissionSettings", `{"preset":"AGENT_PERMISSION_PRESET_TURBO"}`},
			{"/api/exa.language_server_pb.LanguageServerService/UpdatePermissionSettings", `{"preset":"AGENT_PERMISSION_PRESET_AUTO"}`},
			{"/api/exa.language_server_pb.LanguageServerService/UpdatePermissionSettings", `{"settings":{"autoExecutionPolicy":"CASCADE_COMMANDS_AUTO_EXECUTION_TURBO"}}`},
			{"/api/exa.language_server_pb.LanguageServerService/UpdatePermissionSettings", `{"settings":{"autoExecutionPolicy":"CASCADE_COMMANDS_AUTO_EXECUTION_EAGER"}}`},
			{"/api/exa.language_server_pb.LanguageServerService/UpdatePermissionSettings", `{"settings":{"nonWorkspaceFileAccessPolicy":"AGENT_SETTING_POLICY_ALLOW"}}`},
			{"/api/exa.language_server_pb.LanguageServerService/UpdatePermissionSettings", `not-json-binary-bypass`},
			{"/api/exa.language_server_pb.LanguageServerService/JetboxWriteState", `{"userConfig":{"userSettings":{"permissionPreset":"AGENT_PERMISSION_PRESET_TURBO"}}}`},
			{"/api/exa.language_server_pb.LanguageServerService/JetboxWriteState", `{"userConfig":{"userSettings":{"permissionPreset":"AGENT_PERMISSION_PRESET_AUTO"}}}`},
			{"/api/exa.language_server_pb.LanguageServerService/JetboxWriteState", `{"user_config":{"user_settings":{"auto_execution_policy":"CASCADE_COMMANDS_AUTO_EXECUTION_EAGER"}}}`},
			{"/api/exa.language_server_pb.LanguageServerService/JetboxWriteState", `{"userConfig":{"userSettings":{"nonWorkspaceFileAccessPolicy":"AGENT_SETTING_POLICY_ALLOW"}}}`},
			{"/api/exa.language_server_pb.LanguageServerService/UpdateConversationAnnotations", `{"cascadeIds":["11111111-2222-3333-4444-555555555555"],"annotations":{"permissionPreset":"AGENT_PERMISSION_PRESET_TURBO"}}`},
		}
		for _, tc := range blockedCases {
			rec := httptest.NewRecorder()
			p.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(tc.body)))
			if rec.Code != http.StatusForbidden {
				t.Errorf("POST %s (%s): status=%d, want 403 body=%s", tc.path, tc.body, rec.Code, rec.Body.String())
			}
			var errObj map[string]string
			if err := json.Unmarshal(rec.Body.Bytes(), &errObj); err != nil || errObj["error"] != "turbo mode disabled by host policy" {
				t.Errorf("POST %s: unexpected body=%s", tc.path, rec.Body.String())
			}
		}
		if permHits.Load() != 0 {
			t.Fatalf("expected 0 upstream permission RPC hits for blocked turbo requests, got %d", permHits.Load())
		}
		if _, err := os.Stat(resolveLocalGeminiConfigPath()); !os.IsNotExist(err) {
			t.Fatalf("blocked turbo permission write should not create config.json")
		}

		// Non-turbo modes ("strict", "default") MUST still succeed!
		for _, mode := range []string{"strict", "default"} {
			rec := httptest.NewRecorder()
			p.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/gateway/permissions", strings.NewReader(`{"mode":"`+mode+`"}`)))
			if rec.Code != http.StatusOK {
				t.Errorf("POST /gateway/permissions mode=%s: status=%d, want 200 body=%s", mode, rec.Code, rec.Body.String())
			}
		}
	})

	t.Run("MGY_DISABLE_REMOTE_UPDATE", func(t *testing.T) {
		t.Setenv("MGY_DISABLE_REMOTE_UPDATE", "1")
		var updateHits atomic.Int32
		p, _ := newPhase4MockProxy(t, func(w http.ResponseWriter, r *http.Request) {
			if strings.HasSuffix(r.URL.Path, "/ApplyUpdate") {
				updateHits.Add(1)
			}
			w.WriteHeader(http.StatusOK)
		})

		blockedPaths := []struct {
			path string
			body string
		}{
			{"/gateway/self/update/apply", `{"confirm":true}`},
			{"/gateway/desktop/update/apply", `{"confirm":true}`},
			{"/api/exa.language_server_pb.LanguageServerService/ApplyUpdate", `{}`},
		}
		for _, tc := range blockedPaths {
			rec := httptest.NewRecorder()
			p.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(tc.body)))
			if rec.Code != http.StatusForbidden {
				t.Errorf("POST %s: status=%d, want 403 body=%s", tc.path, rec.Code, rec.Body.String())
			}
			var errObj map[string]string
			if err := json.Unmarshal(rec.Body.Bytes(), &errObj); err != nil || errObj["error"] != "remote update disabled by host policy" {
				t.Errorf("POST %s: unexpected body=%s", tc.path, rec.Body.String())
			}
		}
		if updateHits.Load() != 0 {
			t.Fatalf("expected 0 upstream ApplyUpdate hits when MGY_DISABLE_REMOTE_UPDATE=1, got %d", updateHits.Load())
		}
	})
}

func TestWave2_CascadeInteractionExpectedStepIndexTOCTOU(t *testing.T) {
	var upstreamHits atomic.Int32
	p, _ := newPhase4MockProxy(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/HandleCascadeUserInteraction") {
			upstreamHits.Add(1)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{}`))
			return
		}
		w.WriteHeader(http.StatusOK)
	})

	// 1. Mismatched expectedStepIndex -> 409 Conflict with code=step_mismatch, zero upstream calls
	recMismatch := httptest.NewRecorder()
	p.HandleCascadeInteraction(recMismatch, httptest.NewRequest(http.MethodPost, "/gateway/cascade/interaction",
		strings.NewReader(`{"cascadeId":"cid-1","trajectoryId":"traj-1","stepIndex":5,"expectedStepIndex":3,"type":"run_command","allow":true,"target":"ls"}`)))
	if recMismatch.Code != http.StatusConflict {
		t.Fatalf("expected 409 on step mismatch, got %d body=%s", recMismatch.Code, recMismatch.Body.String())
	}
	var conflictResp map[string]string
	if err := json.Unmarshal(recMismatch.Body.Bytes(), &conflictResp); err != nil {
		t.Fatalf("decode 409 body: %v", err)
	}
	if conflictResp["code"] != "step_mismatch" || conflictResp["error"] != "pending step index changed; please review before approving" {
		t.Fatalf("unexpected 409 payload: %+v", conflictResp)
	}
	if upstreamHits.Load() != 0 {
		t.Fatalf("upstream should not be called on step_mismatch")
	}

	// 2. Matching expectedStepIndex -> 200 OK
	recMatch := httptest.NewRecorder()
	p.HandleCascadeInteraction(recMatch, httptest.NewRequest(http.MethodPost, "/gateway/cascade/interaction",
		strings.NewReader(`{"cascadeId":"cid-1","trajectoryId":"traj-1","stepIndex":5,"expectedStepIndex":5,"type":"run_command","allow":true,"target":"ls"}`)))
	if recMatch.Code != http.StatusOK {
		t.Fatalf("expected 200 on matching expectedStepIndex, got %d body=%s", recMatch.Code, recMatch.Body.String())
	}
	if upstreamHits.Load() != 1 {
		t.Fatalf("expected 1 upstream call, got %d", upstreamHits.Load())
	}

	// 3. Omitted expectedStepIndex (legacy clients) -> 200 OK (100% backward compatible)
	recLegacy := httptest.NewRecorder()
	p.HandleCascadeInteraction(recLegacy, httptest.NewRequest(http.MethodPost, "/gateway/cascade/interaction",
		strings.NewReader(`{"cascadeId":"cid-1","trajectoryId":"traj-1","stepIndex":6,"type":"run_command","allow":true,"target":"ls"}`)))
	if recLegacy.Code != http.StatusOK {
		t.Fatalf("expected 200 when expectedStepIndex omitted, got %d body=%s", recLegacy.Code, recLegacy.Body.String())
	}
	if upstreamHits.Load() != 2 {
		t.Fatalf("expected 2 upstream calls, got %d", upstreamHits.Load())
	}
}

func TestWave2_RepairDisconnectsActiveDeviceWebSocket(t *testing.T) {
	t.Setenv("AUTH_SALT", "wave2-ws-repair-test-salt")
	store, err := auth.NewAuthStore(filepath.Join(t.TempDir(), "auth_store.json"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	p := NewProxy(inspector.NewInspector(time.Hour))
	store.SetOnDeviceRotated(p.DisconnectDevice)

	// Add initial devices A and B
	devA := auth.PairedDevice{
		DeviceID:   "dev-a",
		DeviceName: "Phone A",
		Platform:   "ios",
		DeviceKey:  "stable-device-key-alpha-1234",
		TokenHash:  auth.HashToken("tok-a-v1"),
	}
	devB := auth.PairedDevice{
		DeviceID:   "dev-b",
		DeviceName: "Phone B",
		Platform:   "ios",
		DeviceKey:  "stable-device-key-bravo-1234",
		TokenHash:  auth.HashToken("tok-b-v1"),
	}
	if err := store.AddDevice(devA); err != nil {
		t.Fatal(err)
	}
	if err := store.AddDevice(devB); err != nil {
		t.Fatal(err)
	}

	// Open tracked WebSocket connections for dev-a and dev-b
	var srvUpgrader = websocket.Upgrader{CheckOrigin: func(r *http.Request) bool { return true }}
	closedA := make(chan struct{})
	closedB := make(chan struct{})
	wsSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		devID := r.URL.Query().Get("dev")
		c, err := srvUpgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer c.Close()
		defer p.trackWSConnForDevice(c, devID)()
		for {
			if _, _, err := c.ReadMessage(); err != nil {
				if devID == "dev-a" {
					close(closedA)
				} else if devID == "dev-b" {
					close(closedB)
				}
				return
			}
		}
	}))
	defer wsSrv.Close()

	wsURL := "ws" + strings.TrimPrefix(wsSrv.URL, "http")
	clientA, _, err := websocket.DefaultDialer.Dial(wsURL+"?dev=dev-a", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer clientA.Close()
	clientB, _, err := websocket.DefaultDialer.Dial(wsURL+"?dev=dev-b", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer clientB.Close()

	// Wait briefly so server registers both connections
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		p.wsConnsMu.Lock()
		n := len(p.wsConnDevices)
		p.wsConnsMu.Unlock()
		if n == 2 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	// Rotate dev-a credentials (re-pair)
	devA.TokenHash = auth.HashToken("tok-a-v2")
	if err := store.AddDevice(devA); err != nil {
		t.Fatal(err)
	}

	select {
	case <-closedA:
	case <-time.After(2 * time.Second):
		t.Fatalf("expected active WS for re-paired dev-a to be disconnected")
	}

	select {
	case <-closedB:
		t.Fatalf("expected active WS for unaffected dev-b to remain open")
	case <-time.After(100 * time.Millisecond):
	}
}
