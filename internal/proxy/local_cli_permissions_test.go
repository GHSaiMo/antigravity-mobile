package proxy

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/testutil"
)

type fakeCLIReloader struct {
	mu           sync.Mutex
	preferCLI    bool
	status       inspector.CLISupervisorStatus
	restartCalls int
	restartRet   bool
}

func (f *fakeCLIReloader) Wakeup()         {}
func (f *fakeCLIReloader) PreferCLI() bool { return f.preferCLI }
func (f *fakeCLIReloader) Status() inspector.CLISupervisorStatus {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.status
}
func (f *fakeCLIReloader) RestartManaged() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.restartCalls++
	return f.restartRet
}
func (f *fakeCLIReloader) calls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.restartCalls
}

func TestDesktopPermissions_UsesLocalConfigAndJetboxWriteState_NeverCallsCloudRPCs(t *testing.T) {
	home := testutil.TempHome(t)
	t.Setenv("MGY_DISABLE_TURBO", "")

	// Seed local Desktop config.json with TURBO.
	cfgDir := filepath.Join(home, ".gemini", "config")
	if err := os.MkdirAll(cfgDir, 0o700); err != nil {
		t.Fatalf("mkdir config dir: %v", err)
	}
	cfgPath := filepath.Join(cfgDir, "config.json")
	if err := os.WriteFile(cfgPath, []byte(`{"userSettings":{"permissionPreset":"AGENT_PERMISSION_PRESET_TURBO","enableTerminalSandbox":false}}`), 0o600); err != nil {
		t.Fatalf("write config.json: %v", err)
	}

	var (
		mu             sync.Mutex
		cloudRPCHits   atomic.Int32
		jetboxStatus   = http.StatusOK
		jetboxRespBody = `{}`
		lastJetboxUS   map[string]interface{}
	)

	p := newFakeTypedLSProxy(t, inspector.InstanceInfo{
		PID:        5001,
		Version:    "2.41.2",
		AppDataDir: filepath.Join(home, ".gemini", "antigravity"),
		IsCLI:      false,
	}, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetPermissionSettings"),
			strings.HasSuffix(r.URL.Path, "/UpdatePermissionSettings"):
			cloudRPCHits.Add(1)
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"code":"failed_precondition","message":"cloud conversations are not enabled for this user"}`))
		case strings.HasSuffix(r.URL.Path, "/JetboxWriteState"):
			var body map[string]interface{}
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			if uc, ok := body["userConfig"].(map[string]interface{}); ok {
				if us, ok := uc["userSettings"].(map[string]interface{}); ok {
					lastJetboxUS = us
				}
			}
			st := jetboxStatus
			resp := jetboxRespBody
			mu.Unlock()
			w.WriteHeader(st)
			_, _ = w.Write([]byte(resp))
		case strings.HasSuffix(r.URL.Path, "/GetUserStatus"):
			_, _ = w.Write([]byte(`{"userStatus":{"email":"desktop-user@example.com"}}`))
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	})

	// 1. GET /gateway/permissions reads local config.json without calling cloud GetPermissionSettings.
	recGet := httptest.NewRecorder()
	p.HandlePermissions(recGet, httptest.NewRequest(http.MethodGet, "/gateway/permissions", nil))
	if recGet.Code != http.StatusOK {
		t.Fatalf("GET /gateway/permissions status=%d body=%s", recGet.Code, recGet.Body.String())
	}
	var got PermissionState
	if err := json.Unmarshal(recGet.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode GET response: %v", err)
	}
	if got.Mode != "turbo" || got.Source != "local" || got.EnableTerminalSandbox {
		t.Fatalf("unexpected GET state: %+v", got)
	}

	// 2. POST /gateway/permissions pushes local "This computer" settings via JetboxWriteState.
	recPost := httptest.NewRecorder()
	p.HandlePermissions(recPost, httptest.NewRequest(http.MethodPost, "/gateway/permissions", bytes.NewBufferString(`{"mode":"auto"}`)))
	if recPost.Code != http.StatusOK {
		t.Fatalf("POST /gateway/permissions status=%d body=%s", recPost.Code, recPost.Body.String())
	}
	var postState PermissionState
	if err := json.Unmarshal(recPost.Body.Bytes(), &postState); err != nil {
		t.Fatalf("decode POST response: %v", err)
	}
	if postState.Mode != "auto" || postState.Source != "upstream" {
		t.Fatalf("unexpected POST state: %+v", postState)
	}
	mu.Lock()
	gotUS := lastJetboxUS
	mu.Unlock()
	if gotUS["permissionPreset"] != "AGENT_PERMISSION_PRESET_AUTO" ||
		gotUS["autoExecutionPolicy"] != "CASCADE_COMMANDS_AUTO_EXECUTION_AUTO" ||
		gotUS["nonWorkspaceFileAccessPolicy"] != "AGENT_SETTING_POLICY_ASK" ||
		gotUS["enableTerminalSandbox"] != true {
		t.Fatalf("unexpected JetboxWriteState userSettings payload: %#v", gotUS)
	}

	// 3. When JetboxWriteState returns 403 policy rejection, return 403 and do NOT overwrite config.json.
	mu.Lock()
	jetboxStatus = http.StatusForbidden
	jetboxRespBody = `{"code":"permission_denied","message":"blocked by admin policy"}`
	mu.Unlock()
	recDeny := httptest.NewRecorder()
	p.HandlePermissions(recDeny, httptest.NewRequest(http.MethodPost, "/gateway/permissions", bytes.NewBufferString(`{"mode":"strict"}`)))
	if recDeny.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on policy rejection, got %d body=%s", recDeny.Code, recDeny.Body.String())
	}
	if st := readLocalPermissionState(); st.Mode != "turbo" {
		t.Fatalf("config.json must remain untouched on 403, got mode=%q", st.Mode)
	}

	// 4. When JetboxWriteState fails with 500, fall back to atomic local config.json write.
	mu.Lock()
	jetboxStatus = http.StatusInternalServerError
	jetboxRespBody = `{"code":"internal","message":"temporary error"}`
	mu.Unlock()
	recFallback := httptest.NewRecorder()
	p.HandlePermissions(recFallback, httptest.NewRequest(http.MethodPost, "/gateway/permissions", bytes.NewBufferString(`{"mode":"strict"}`)))
	if recFallback.Code != http.StatusOK {
		t.Fatalf("expected 200 on local fallback, got %d body=%s", recFallback.Code, recFallback.Body.String())
	}
	var fbState PermissionState
	if err := json.Unmarshal(recFallback.Body.Bytes(), &fbState); err != nil {
		t.Fatalf("decode fallback response: %v", err)
	}
	if fbState.Mode != "strict" || fbState.Source != "local" {
		t.Fatalf("unexpected fallback state: %+v", fbState)
	}
	if st := readLocalPermissionState(); st.Mode != "strict" {
		t.Fatalf("expected local config.json updated to strict, got %q", st.Mode)
	}

	if hits := cloudRPCHits.Load(); hits != 0 {
		t.Fatalf("expected 0 cloud GetPermissionSettings/UpdatePermissionSettings calls, got %d", hits)
	}
}

func TestCLIPermissions_ReadWriteSettingsJSONAndSafeReload(t *testing.T) {
	home := testutil.TempHome(t)
	t.Setenv("MGY_DISABLE_TURBO", "")

	// Seed Desktop config.json with TURBO to ensure CLI upstream never reads/mutates Desktop's config.json.
	desktopCfgDir := filepath.Join(home, ".gemini", "config")
	if err := os.MkdirAll(desktopCfgDir, 0o700); err != nil {
		t.Fatalf("mkdir desktop config dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(desktopCfgDir, "config.json"),
		[]byte(`{"userSettings":{"permissionPreset":"AGENT_PERMISSION_PRESET_TURBO"}}`), 0o600); err != nil {
		t.Fatalf("write desktop config.json: %v", err)
	}

	cliDir := filepath.Join(home, ".gemini", "antigravity-cli")
	if err := os.MkdirAll(cliDir, 0o700); err != nil {
		t.Fatalf("mkdir cli dir: %v", err)
	}
	settingsPath := filepath.Join(cliDir, "settings.json")
	initialSettings := `{
  "$schema": "https://antigravity.google/schemas/cli-settings.json",
  "toolPermission": "request-review",
  "enableTerminalSandbox": false,
  "agentMode": "fast",
  "permissions": {
    "allow": ["Bash(ls)"]
  }
}`
	if err := os.WriteFile(settingsPath, []byte(initialSettings), 0o600); err != nil {
		t.Fatalf("write cli settings.json: %v", err)
	}

	var (
		cloudHits     atomic.Int32
		jetboxHits    atomic.Int32
		runningActive atomic.Bool
		adminLocked   atomic.Bool
	)

	p := newFakeTypedLSProxy(t, inspector.InstanceInfo{
		PID:        5101,
		Version:    "2.41.1",
		AppDataDir: cliDir,
		IsCLI:      true,
	}, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetPermissionSettings"),
			strings.HasSuffix(r.URL.Path, "/UpdatePermissionSettings"):
			cloudHits.Add(1)
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"code":"failed_precondition","message":"failed_precondition: failed precondition: cloud conversations are not enabled for this user","details":[{"type":"google.rpc.ErrorInfo","debug":{"reason":"REMOTE_AGENT_NOT_AVAILABLE","domain":"jetski.corp.google.com"}}]}`))
		case strings.HasSuffix(r.URL.Path, "/JetboxWriteState"):
			jetboxHits.Add(1)
			_, _ = w.Write([]byte(`{}`))
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			if runningActive.Load() {
				_, _ = w.Write([]byte(`{"trajectorySummaries":{"cas-running-1":{"status":"CASCADE_RUN_STATUS_RUNNING","summary":"Active build"}}}`))
				return
			}
			_, _ = w.Write([]byte(`{"trajectorySummaries":{}}`))
		case strings.HasSuffix(r.URL.Path, "/FetchAdminControls"):
			if adminLocked.Load() {
				_, _ = w.Write([]byte(`{"adminControlsApplicable":true,"agentControls":{"permissionPresetLocked":true}}`))
				return
			}
			_, _ = w.Write([]byte(`{"adminControlsApplicable":false}`))
		case strings.HasSuffix(r.URL.Path, "/GetUserStatus"):
			_, _ = w.Write([]byte(`{"userStatus":{"email":"cli@example.com"}}`))
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	})

	reloader := &fakeCLIReloader{
		preferCLI: true,
		status: inspector.CLISupervisorStatus{
			State: inspector.CLISupervisorRunning,
			PID:   5101,
		},
		restartRet: true,
	}
	p.SetUpstreamLaunchConfig(UpstreamLaunchConfig{
		CLISupervisor: reloader,
	})
	cliMethods := map[string]bool{"SetDefaultRemotePlugin": true, "JetboxWriteState": true}
	p.compat.setWithMethods("5101|2.41.1", evaluateCompatibility(cliMethods, "2.41.1"), cliMethods)

	// 1. GET /gateway/permissions reads CLI settings.json (NOT Desktop config.json and NOT cloud RPC).
	// Because enableTerminalSandbox is false on CLI, label must NOT claim "(沙箱)".
	recGet := httptest.NewRecorder()
	p.HandlePermissions(recGet, httptest.NewRequest(http.MethodGet, "/gateway/permissions", nil))
	if recGet.Code != http.StatusOK {
		t.Fatalf("GET /gateway/permissions status=%d body=%s", recGet.Code, recGet.Body.String())
	}
	var got PermissionState
	if err := json.Unmarshal(recGet.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode GET response: %v", err)
	}
	if got.Mode != "strict" || got.Source != "cli-settings" || got.EnableTerminalSandbox || !got.ConsolidatedPresets {
		t.Fatalf("unexpected CLI GET state: %+v", got)
	}
	if got.Label != "严格审批" {
		t.Fatalf("CLI strict label with enableTerminalSandbox=false = %q, want 严格审批", got.Label)
	}

	// 1b. When CLI settings.json explicitly enables terminal sandbox, consolidated strict label reflects sandbox.
	sandboxed, _ := readCLISettingsPermissionStateDetailed(settingsPath, true)
	sandboxed.EnableTerminalSandbox = true
	foldedSandboxed := foldConsolidatedPermissionState(sandboxed, true)
	if foldedSandboxed.Label != "请求审批 (沙箱)" || !foldedSandboxed.EnableTerminalSandbox {
		t.Fatalf("CLI strict label with enableTerminalSandbox=true = %+v, want 请求审批 (沙箱)", foldedSandboxed)
	}

	// 1c. CLI proceed-in-sandbox (auto) with enableTerminalSandbox=false must NOT claim "(沙箱)",
	// while enableTerminalSandbox=true keeps "智能自动 (沙箱)".
	cliAutoUnsandboxed := PermissionState{
		OK:                    true,
		Preset:                "auto",
		Mode:                  "auto",
		GlobalMode:            "auto",
		Label:                 "智能自动 (沙箱)",
		GlobalLabel:           "智能自动 (沙箱)",
		Source:                "cli-settings",
		EnableTerminalSandbox: false,
	}
	foldedAutoUnsandboxed := foldConsolidatedPermissionState(cliAutoUnsandboxed, true)
	if foldedAutoUnsandboxed.Label != "智能自动" || foldedAutoUnsandboxed.GlobalLabel != "智能自动" {
		t.Fatalf("CLI auto label with enableTerminalSandbox=false = %+v, want 智能自动", foldedAutoUnsandboxed)
	}
	cliAutoSandboxed := cliAutoUnsandboxed
	cliAutoSandboxed.EnableTerminalSandbox = true
	foldedAutoSandboxed := foldConsolidatedPermissionState(cliAutoSandboxed, true)
	if foldedAutoSandboxed.Label != "智能自动 (沙箱)" || foldedAutoSandboxed.GlobalLabel != "智能自动 (沙箱)" {
		t.Fatalf("CLI auto label with enableTerminalSandbox=true = %+v, want 智能自动 (沙箱)", foldedAutoSandboxed)
	}

	// 2. Managed CLI + idle: POST turbo writes always-proceed, preserves unrelated keys, triggers reload.
	recTurbo := httptest.NewRecorder()
	p.HandlePermissions(recTurbo, httptest.NewRequest(http.MethodPost, "/gateway/permissions", bytes.NewBufferString(`{"mode":"turbo"}`)))
	if recTurbo.Code != http.StatusOK {
		t.Fatalf("POST turbo status=%d body=%s", recTurbo.Code, recTurbo.Body.String())
	}
	var turboState PermissionState
	if err := json.Unmarshal(recTurbo.Body.Bytes(), &turboState); err != nil {
		t.Fatalf("decode POST turbo response: %v", err)
	}
	if turboState.Mode != "turbo" || turboState.Source != "cli-settings" || turboState.RestartRequired {
		t.Fatalf("unexpected CLI turbo state: %+v", turboState)
	}
	if reloader.calls() != 1 {
		t.Fatalf("expected 1 RestartManaged() call when managed CLI is idle, got %d", reloader.calls())
	}

	rawAfter, err := os.ReadFile(settingsPath)
	if err != nil {
		t.Fatalf("read settings.json: %v", err)
	}
	var docAfter map[string]interface{}
	if err := json.Unmarshal(rawAfter, &docAfter); err != nil {
		t.Fatalf("parse settings.json: %v", err)
	}
	if docAfter["toolPermission"] != "always-proceed" ||
		docAfter["enableTerminalSandbox"] != false ||
		docAfter["agentMode"] != "fast" ||
		docAfter["$schema"] != "https://antigravity.google/schemas/cli-settings.json" {
		t.Fatalf("settings.json did not preserve unrelated fields: %#v", docAfter)
	}
	permsMap, ok := docAfter["permissions"].(map[string]interface{})
	if !ok || permsMap["allow"] == nil {
		t.Fatalf("settings.json lost permissions.allow: %#v", docAfter)
	}

	// 2b. Re-writing the identical mode must NOT restart agy needlessly.
	recSame := httptest.NewRecorder()
	p.HandlePermissions(recSame, httptest.NewRequest(http.MethodPost, "/gateway/permissions", bytes.NewBufferString(`{"mode":"turbo"}`)))
	if recSame.Code != http.StatusOK {
		t.Fatalf("POST unchanged status=%d body=%s", recSame.Code, recSame.Body.String())
	}
	if reloader.calls() != 1 {
		t.Fatalf("expected unchanged mode NOT to trigger extra RestartManaged(), got %d calls", reloader.calls())
	}

	// 3. Managed CLI + active running task: must write settings.json, defer reload (do NOT kill task), set restartRequired=true.
	runningActive.Store(true)
	p.invalidateAllTrajectories()
	recBusy := httptest.NewRecorder()
	p.HandlePermissions(recBusy, httptest.NewRequest(http.MethodPost, "/gateway/permissions", bytes.NewBufferString(`{"mode":"auto"}`)))
	if recBusy.Code != http.StatusOK {
		t.Fatalf("POST busy status=%d body=%s", recBusy.Code, recBusy.Body.String())
	}
	var busyState PermissionState
	if err := json.Unmarshal(recBusy.Body.Bytes(), &busyState); err != nil {
		t.Fatalf("decode POST busy response: %v", err)
	}
	if busyState.Mode != "auto" || !busyState.RestartRequired {
		t.Fatalf("expected mode=auto and restartRequired=true while task running, got %+v", busyState)
	}
	if reloader.calls() != 1 {
		t.Fatalf("must NOT call RestartManaged() while a cascade is running, got %d calls", reloader.calls())
	}
	rawBusy, _ := os.ReadFile(settingsPath)
	if !strings.Contains(string(rawBusy), `"proceed-in-sandbox"`) {
		t.Fatalf("expected settings.json updated to proceed-in-sandbox, got %s", string(rawBusy))
	}

	// 4. External CLI (supervisor PID mismatch): must NOT restart, set restartRequired=true.
	runningActive.Store(false)
	p.invalidateAllTrajectories()
	reloader.mu.Lock()
	reloader.status.PID = 9999 // does not match active upstream PID 5101
	reloader.mu.Unlock()
	recExt := httptest.NewRecorder()
	p.HandlePermissions(recExt, httptest.NewRequest(http.MethodPost, "/gateway/permissions", bytes.NewBufferString(`{"mode":"strict"}`)))
	if recExt.Code != http.StatusOK {
		t.Fatalf("POST external status=%d body=%s", recExt.Code, recExt.Body.String())
	}
	var extState PermissionState
	if err := json.Unmarshal(recExt.Body.Bytes(), &extState); err != nil {
		t.Fatalf("decode POST external response: %v", err)
	}
	if extState.Mode != "strict" || !extState.RestartRequired {
		t.Fatalf("expected mode=strict and restartRequired=true for external CLI, got %+v", extState)
	}
	if reloader.calls() != 1 {
		t.Fatalf("must NOT call RestartManaged() for external CLI PID mismatch, got %d calls", reloader.calls())
	}

	// 5. MGY_DISABLE_TURBO blocks turbo/auto on CLI without modifying settings.json.
	t.Setenv("MGY_DISABLE_TURBO", "1")
	recBlocked := httptest.NewRecorder()
	p.HandlePermissions(recBlocked, httptest.NewRequest(http.MethodPost, "/gateway/permissions", bytes.NewBufferString(`{"mode":"turbo"}`)))
	if recBlocked.Code != http.StatusForbidden {
		t.Fatalf("expected 403 under MGY_DISABLE_TURBO=1, got %d body=%s", recBlocked.Code, recBlocked.Body.String())
	}
	t.Setenv("MGY_DISABLE_TURBO", "")

	// 6. Enterprise AdminControls lock blocks CLI writes with 403 without modifying settings.json.
	adminLocked.Store(true)
	adminControlsMu.Lock()
	delete(adminControlsCache, p)
	adminControlsMu.Unlock()
	recAdmin := httptest.NewRecorder()
	p.HandlePermissions(recAdmin, httptest.NewRequest(http.MethodPost, "/gateway/permissions", bytes.NewBufferString(`{"mode":"turbo"}`)))
	if recAdmin.Code != http.StatusForbidden {
		t.Fatalf("expected 403 when enterprise admin locks preset, got %d body=%s", recAdmin.Code, recAdmin.Body.String())
	}

	if cloudHits.Load() != 0 || jetboxHits.Load() != 0 {
		t.Fatalf("CLI permissions must never call cloud RPCs or JetboxWriteState: cloud=%d jetbox=%d", cloudHits.Load(), jetboxHits.Load())
	}
}

func TestCascadePermissions_DisabledUpstreamReturns501CleanLocalizedError(t *testing.T) {
	home := testutil.TempHome(t)
	cliDir := filepath.Join(home, ".gemini", "antigravity-cli")
	if err := os.MkdirAll(cliDir, 0o700); err != nil {
		t.Fatalf("mkdir cli dir: %v", err)
	}
	settingsPath := filepath.Join(cliDir, "settings.json")
	origSettings := `{"toolPermission":"request-review","enableTerminalSandbox":false}`
	if err := os.WriteFile(settingsPath, []byte(origSettings), 0o600); err != nil {
		t.Fatalf("write cli settings.json: %v", err)
	}

	var (
		mu          sync.Mutex
		upstreamErr = `{"code":"failed_precondition","message":"failed_precondition: permission_preset: conversation-scoped permissions are not enabled (error ID: deadbeef)"}`
	)

	p := newFakeTypedLSProxy(t, inspector.InstanceInfo{
		PID:        5201,
		Version:    "2.41.1",
		AppDataDir: cliDir,
		IsCLI:      true,
	}, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/UpdateConversationAnnotations"):
			mu.Lock()
			body := upstreamErr
			mu.Unlock()
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(body))
		case strings.HasSuffix(r.URL.Path, "/GetUserStatus"):
			_, _ = w.Write([]byte(`{"userStatus":{"email":"cli@example.com"}}`))
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	})

	const cid = "11111111-2222-3333-4444-555555555555"

	// 1. English response: HTTP 501, clean message without raw JSON or "failed_precondition".
	reqEN := httptest.NewRequest(http.MethodPost, "/gateway/cascade/permissions",
		bytes.NewBufferString(`{"cascadeId":"`+cid+`","mode":"turbo"}`))
	reqEN.Header.Set("Accept-Language", "en-US,en;q=0.9")
	recEN := httptest.NewRecorder()
	p.HandleCascadePermissions(recEN, reqEN)
	if recEN.Code != http.StatusNotImplemented {
		t.Fatalf("expected HTTP 501 for disabled conversation-scoped permissions, got %d body=%s", recEN.Code, recEN.Body.String())
	}
	var respEN map[string]interface{}
	if err := json.Unmarshal(recEN.Body.Bytes(), &respEN); err != nil {
		t.Fatalf("decode EN response: %v", err)
	}
	errMsgEN, _ := respEN["error"].(string)
	if strings.Contains(strings.ToLower(errMsgEN), "failed_precondition") || strings.Contains(errMsgEN, `"code"`) {
		t.Fatalf("error message must not contain raw JSON or failed_precondition: %q", errMsgEN)
	}
	if !strings.Contains(errMsgEN, "Per-conversation permissions are not enabled") {
		t.Fatalf("unexpected EN localized message: %q", errMsgEN)
	}

	// 2. Chinese response: HTTP 501, localized ZH message.
	reqZH := httptest.NewRequest(http.MethodPost, "/gateway/cascade/permissions",
		bytes.NewBufferString(`{"cascadeId":"`+cid+`","mode":"strict"}`))
	reqZH.Header.Set("Accept-Language", "zh-CN,zh;q=0.9")
	recZH := httptest.NewRecorder()
	p.HandleCascadePermissions(recZH, reqZH)
	if recZH.Code != http.StatusNotImplemented {
		t.Fatalf("expected HTTP 501 (ZH), got %d body=%s", recZH.Code, recZH.Body.String())
	}
	var respZH map[string]interface{}
	_ = json.Unmarshal(recZH.Body.Bytes(), &respZH)
	errMsgZH, _ := respZH["error"].(string)
	if !strings.Contains(errMsgZH, "未启用单会话权限") {
		t.Fatalf("unexpected ZH localized message: %q", errMsgZH)
	}

	// Must never silently fall back to mutating global settings.json.
	afterBytes, _ := os.ReadFile(settingsPath)
	if string(afterBytes) != origSettings {
		t.Fatalf("per-conversation failure must not mutate global settings.json: got %s", string(afterBytes))
	}

	// 3. Other upstream ConnectRPC JSON errors must extract clean message without double-encoding.
	mu.Lock()
	upstreamErr = `{"code":"invalid_argument","message":"unknown cascade id"}`
	mu.Unlock()
	recOther := httptest.NewRecorder()
	p.HandleCascadePermissions(recOther, httptest.NewRequest(http.MethodPost, "/gateway/cascade/permissions",
		bytes.NewBufferString(`{"cascadeId":"`+cid+`","mode":"strict"}`)))
	if recOther.Code != http.StatusBadRequest {
		t.Fatalf("expected HTTP 400 passthrough for generic invalid_argument, got %d body=%s", recOther.Code, recOther.Body.String())
	}
	var respOther map[string]interface{}
	_ = json.Unmarshal(recOther.Body.Bytes(), &respOther)
	if respOther["error"] != "unknown cascade id" {
		t.Fatalf("expected extracted clean message 'unknown cascade id', got %#v", respOther["error"])
	}
}

func TestCLIPermissions_V160HotReloadSkipsRestartAndKeepsAgentViewAlive(t *testing.T) {
	home := testutil.TempHome(t)
	t.Setenv("MGY_DISABLE_TURBO", "")

	cliDir := filepath.Join(home, ".gemini", "antigravity-cli")
	if err := os.MkdirAll(cliDir, 0o700); err != nil {
		t.Fatalf("mkdir cli dir: %v", err)
	}
	settingsPath := filepath.Join(cliDir, "settings.json")
	if err := os.WriteFile(settingsPath, []byte(`{"toolPermission":"request-review","agentViewOnStart":true}`), 0o600); err != nil {
		t.Fatalf("write cli settings.json: %v", err)
	}

	p := newFakeTypedLSProxy(t, inspector.InstanceInfo{
		PID:           6201,
		Version:       "1.6.0",
		AppDataDir:    cliDir,
		IsCLI:         true,
		FromCLIServer: true,
		CLIServerMode: "local",
	}, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/FetchAdminControls"):
			_, _ = w.Write([]byte(`{"adminControlsApplicable":false}`))
		case strings.HasSuffix(r.URL.Path, "/GetUserStatus"):
			_, _ = w.Write([]byte(`{"userStatus":{"email":"cli160@example.com"}}`))
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	})

	reloader := &fakeCLIReloader{
		preferCLI: true,
		status: inspector.CLISupervisorStatus{
			State: inspector.CLISupervisorRunning,
			PID:   6201,
		},
		restartRet: true,
	}
	p.SetUpstreamLaunchConfig(UpstreamLaunchConfig{
		CLISupervisor: reloader,
	})

	// 1. Even without scanned binary RPC methods, CLI v1.6.0 (FromCLIServer=true) must use
	// consolidated 3-tier permissions.
	recGet := httptest.NewRecorder()
	p.HandlePermissions(recGet, httptest.NewRequest(http.MethodGet, "/gateway/permissions", nil))
	if recGet.Code != http.StatusOK {
		t.Fatalf("GET /gateway/permissions status=%d body=%s", recGet.Code, recGet.Body.String())
	}
	var got PermissionState
	if err := json.Unmarshal(recGet.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode GET response: %v", err)
	}
	if !got.ConsolidatedPresets || got.Mode != "strict" || got.Source != "cli-settings" {
		t.Fatalf("unexpected CLI v1.6.0 GET state: %+v", got)
	}

	// 2. Updating permission mode on CLI v1.6.0 writes settings.json, preserves agentViewOnStart,
	// does NOT restart the shared agy process, and sets RestartRequired=false.
	recPost := httptest.NewRecorder()
	p.HandlePermissions(recPost, httptest.NewRequest(http.MethodPost, "/gateway/permissions", bytes.NewBufferString(`{"mode":"turbo"}`)))
	if recPost.Code != http.StatusOK {
		t.Fatalf("POST turbo status=%d body=%s", recPost.Code, recPost.Body.String())
	}
	var postState PermissionState
	if err := json.Unmarshal(recPost.Body.Bytes(), &postState); err != nil {
		t.Fatalf("decode POST response: %v", err)
	}
	if postState.Mode != "turbo" || postState.RestartRequired {
		t.Fatalf("expected mode=turbo and RestartRequired=false on agy 1.6.0+, got %+v", postState)
	}
	if reloader.calls() != 0 {
		t.Fatalf("expected 0 RestartManaged() calls on agy 1.6.0+ hot-reload, got %d", reloader.calls())
	}

	rawAfter, err := os.ReadFile(settingsPath)
	if err != nil {
		t.Fatalf("read settings.json: %v", err)
	}
	var docAfter map[string]interface{}
	if err := json.Unmarshal(rawAfter, &docAfter); err != nil {
		t.Fatalf("parse settings.json: %v", err)
	}
	if docAfter["toolPermission"] != "always-proceed" || docAfter["agentViewOnStart"] != true {
		t.Fatalf("settings.json did not preserve 1.6.0 fields: %#v", docAfter)
	}

	// 3. External CLI v1.6.0 (supervisor PID mismatch) also needs no restart banner.
	reloader.mu.Lock()
	reloader.status.PID = 9999
	reloader.mu.Unlock()
	recExt := httptest.NewRecorder()
	p.HandlePermissions(recExt, httptest.NewRequest(http.MethodPost, "/gateway/permissions", bytes.NewBufferString(`{"mode":"auto"}`)))
	if recExt.Code != http.StatusOK {
		t.Fatalf("POST auto (external v1.6.0) status=%d body=%s", recExt.Code, recExt.Body.String())
	}
	var extState PermissionState
	if err := json.Unmarshal(recExt.Body.Bytes(), &extState); err != nil {
		t.Fatalf("decode external POST response: %v", err)
	}
	if extState.Mode != "auto" || extState.RestartRequired {
		t.Fatalf("expected mode=auto and RestartRequired=false for external agy 1.6.0+, got %+v", extState)
	}
	if reloader.calls() != 0 {
		t.Fatalf("expected 0 RestartManaged() calls for external agy 1.6.0+, got %d", reloader.calls())
	}
}
