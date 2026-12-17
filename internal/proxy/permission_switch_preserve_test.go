package proxy

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/cockpit"
)

func setFastPermissionVerifyDelays(t *testing.T, delays ...time.Duration) {
	t.Helper()
	orig := permissionRestoreVerifyDelays
	permissionRestoreVerifyDelays = delays
	t.Cleanup(func() {
		permissionRestoreVerifyDelays = orig
	})
}

func newPermSwitchMockProxy(t *testing.T, handler http.HandlerFunc) *Proxy {
	t.Helper()
	ts := httptest.NewTLSServer(handler)
	t.Cleanup(ts.Close)
	u, err := url.Parse(ts.URL)
	if err != nil {
		t.Fatalf("parse url: %v", err)
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil {
		t.Fatalf("parse port: %v", err)
	}
	client := ts.Client()
	tr, _ := client.Transport.(*http.Transport)
	p := &Proxy{
		transport:    tr,
		shortClient:  client,
		mediumClient: client,
		longClient:   client,
		streamClient: client,
	}
	p.SetTestUpstream(port, "test-csrf")
	t.Cleanup(func() {
		p.Shutdown()
		invalidateAdminControlsCache(p)
	})
	return p
}

func TestPermissionPresetProfile_Canonical238EnumsAndNoDoubleWrite(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	// 1. Canonical Antigravity 2.38 proto enum values for all 4 presets.
	cases := []struct {
		in         string
		wantPreset string
		wantExec   string
		wantFile   string
		wantSand   bool
	}{
		{"turbo", "AGENT_PERMISSION_PRESET_TURBO", "CASCADE_COMMANDS_AUTO_EXECUTION_EAGER", "AGENT_SETTING_POLICY_ALLOW", false},
		{"agent_permission_preset_auto", "AGENT_PERMISSION_PRESET_AUTO", "CASCADE_COMMANDS_AUTO_EXECUTION_AUTO", "AGENT_SETTING_POLICY_ASK", true},
		{"default", "AGENT_PERMISSION_PRESET_DEFAULT", "CASCADE_COMMANDS_AUTO_EXECUTION_PROCEED_IN_SANDBOX", "AGENT_SETTING_POLICY_ASK", true},
		{"strict", "AGENT_PERMISSION_PRESET_REQUEST_REVIEW", "CASCADE_COMMANDS_AUTO_EXECUTION_OFF", "AGENT_SETTING_POLICY_ASK", true},
	}
	for _, tc := range cases {
		_, upPreset, execPol, filePol, sandbox := permissionPresetProfile(tc.in)
		if upPreset != tc.wantPreset || execPol != tc.wantExec || filePol != tc.wantFile || sandbox != tc.wantSand {
			t.Fatalf("permissionPresetProfile(%q) = (%q, %q, %q, %v), want (%q, %q, %q, %v)",
				tc.in, upPreset, execPol, filePol, sandbox, tc.wantPreset, tc.wantExec, tc.wantFile, tc.wantSand)
		}
	}

	// 2. Legacy enum classification remains backward-compatible when permissionPreset is absent.
	if _, mode, _, _ := classifyPermissionPreset("", "CASCADE_COMMANDS_AUTO_EXECUTION_TURBO", ""); mode != "turbo" {
		t.Fatalf("expected legacy TURBO execPolicy to classify as turbo, got %q", mode)
	}
	if _, mode, _, _ := classifyPermissionPreset("", "CASCADE_COMMANDS_AUTO_EXECUTION_EAGER", ""); mode != "turbo" {
		t.Fatalf("expected canonical EAGER execPolicy to classify as turbo, got %q", mode)
	}
	if _, mode, _, _ := classifyPermissionPreset("", "", "FILE_ACCESS_POLICY_ALLOW"); mode != "turbo" {
		t.Fatalf("expected legacy FILE_ACCESS_POLICY_ALLOW to classify as turbo, got %q", mode)
	}
	if _, mode, _, _ := classifyPermissionPreset("", "", "AGENT_SETTING_POLICY_ALLOW"); mode != "turbo" {
		t.Fatalf("expected canonical AGENT_SETTING_POLICY_ALLOW to classify as turbo, got %q", mode)
	}
	if _, mode, _, _ := classifyPermissionPreset("", "CASCADE_COMMANDS_AUTO_EXECUTION_PROCEED_IN_SANDBOX", ""); mode != "default" {
		t.Fatalf("expected PROCEED_IN_SANDBOX execPolicy to classify as default, got %q", mode)
	}

	// 3. When upstream JetboxWriteState returns 200 OK, HandlePermissions must push local
	// userConfig.userSettings (never cloud UpdatePermissionSettings) and must NOT double-write
	// ~/.gemini/config/config.json on top of language_server.
	var seenPreset, seenExec, seenFile string
	var seenSandbox *bool
	var cloudUpdateHits atomic.Int32
	p := newPermSwitchMockProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/exa.language_server_pb.LanguageServerService/FetchAdminControls":
			_, _ = w.Write([]byte(`{}`))
		case "/exa.language_server_pb.LanguageServerService/UpdatePermissionSettings":
			cloudUpdateHits.Add(1)
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"code":"failed_precondition","message":"cloud conversations are not enabled for this user"}`))
		case "/exa.language_server_pb.LanguageServerService/JetboxWriteState":
			var body struct {
				UserConfig struct {
					UserSettings struct {
						PermissionPreset             string `json:"permissionPreset"`
						AutoExecutionPolicy          string `json:"autoExecutionPolicy"`
						NonWorkspaceFileAccessPolicy string `json:"nonWorkspaceFileAccessPolicy"`
						EnableTerminalSandbox        *bool  `json:"enableTerminalSandbox"`
					} `json:"userSettings"`
				} `json:"userConfig"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			seenPreset = body.UserConfig.UserSettings.PermissionPreset
			seenExec = body.UserConfig.UserSettings.AutoExecutionPolicy
			seenFile = body.UserConfig.UserSettings.NonWorkspaceFileAccessPolicy
			seenSandbox = body.UserConfig.UserSettings.EnableTerminalSandbox
			_, _ = w.Write([]byte(`{}`))
		default:
			http.NotFound(w, r)
		}
	})

	rec := httptest.NewRecorder()
	p.HandlePermissions(rec, httptest.NewRequest(http.MethodPost, "/gateway/permissions", strings.NewReader(`{"mode":"turbo"}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d: %s", rec.Code, rec.Body.String())
	}
	if cloudUpdateHits.Load() != 0 {
		t.Fatalf("HandlePermissions must NOT call cloud UpdatePermissionSettings, got %d hits", cloudUpdateHits.Load())
	}
	if seenPreset != "AGENT_PERMISSION_PRESET_TURBO" || seenExec != "CASCADE_COMMANDS_AUTO_EXECUTION_EAGER" || seenFile != "AGENT_SETTING_POLICY_ALLOW" || seenSandbox == nil || *seenSandbox {
		t.Fatalf("unexpected upstream JetboxWriteState payload: preset=%q exec=%q file=%q sandbox=%v", seenPreset, seenExec, seenFile, seenSandbox)
	}
	if _, err := os.Stat(resolveLocalGeminiConfigPath()); !os.IsNotExist(err) {
		t.Fatalf("expected HandlePermissions NOT to double-write local config.json when upstream JetboxWriteState succeeded")
	}
}

func TestCaptureGlobalPermissionForSwitch_EmptyWhenUnconfigured(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	// Offline + missing config.json -> must return "" (never fabricate "strict").
	p := &Proxy{}
	if got := p.CaptureGlobalPermissionForSwitch(context.Background()); got != "" {
		t.Fatalf("expected empty capture when offline and config.json missing, got %q", got)
	}

	// config.json exists with unrelated userSettings only -> still "".
	cfgPath := resolveLocalGeminiConfigPath()
	if err := os.MkdirAll(filepath.Dir(cfgPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfgPath, []byte(`{"userSettings":{"theme":"dark"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := p.CaptureGlobalPermissionForSwitch(context.Background()); got != "" {
		t.Fatalf("expected empty capture when config.json has no permission fields, got %q", got)
	}

	// config.json with explicit permissionPreset -> returns canonical mode.
	if err := os.WriteFile(cfgPath, []byte(`{"userSettings":{"permissionPreset":"AGENT_PERMISSION_PRESET_TURBO"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := p.CaptureGlobalPermissionForSwitch(context.Background()); got != "turbo" {
		t.Fatalf("expected turbo from explicit local config.json, got %q", got)
	}

	// config.json with AGENT_PERMISSION_PRESET_UNSPECIFIED only -> still "".
	if err := os.WriteFile(cfgPath, []byte(`{"userSettings":{"permissionPreset":"AGENT_PERMISSION_PRESET_UNSPECIFIED"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := p.CaptureGlobalPermissionForSwitch(context.Background()); got != "" {
		t.Fatalf("expected empty capture for UNSPECIFIED permissionPreset, got %q", got)
	}

	// config.json with only autoExecutionPolicy (no permissionPreset) -> must NOT be masked by default REQUEST_REVIEW.
	if err := os.WriteFile(cfgPath, []byte(`{"userSettings":{"autoExecutionPolicy":"CASCADE_COMMANDS_AUTO_EXECUTION_EAGER"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := p.CaptureGlobalPermissionForSwitch(context.Background()); got != "turbo" {
		t.Fatalf("expected turbo when config.json specifies EAGER without permissionPreset, got %q", got)
	}
}

func writeTestLocalPresetConfig(t *testing.T, preset string) {
	t.Helper()
	cfgPath := resolveLocalGeminiConfigPath()
	if err := os.MkdirAll(filepath.Dir(cfgPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfgPath, []byte(`{"userSettings":{"permissionPreset":"`+preset+`"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
}

func decodeJetboxWriteStatePreset(r *http.Request) string {
	var body struct {
		UserConfig struct {
			UserSettings struct {
				PermissionPreset string `json:"permissionPreset"`
			} `json:"userSettings"`
		} `json:"userConfig"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	return body.UserConfig.UserSettings.PermissionPreset
}

func TestAccountSwitchPreservesGlobalPermission_ImmediateAndDelayedReapply(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	setFastPermissionVerifyDelays(t, 20*time.Millisecond, 35*time.Millisecond)
	writeTestLocalPresetConfig(t, "AGENT_PERMISSION_PRESET_TURBO")

	var mu sync.Mutex
	currentPreset := "AGENT_PERMISSION_PRESET_TURBO"
	var updates []string

	p := newPermSwitchMockProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/exa.language_server_pb.LanguageServerService/JetboxWriteState":
			preset := decodeJetboxWriteStatePreset(r)
			if preset != "" {
				mu.Lock()
				updates = append(updates, preset)
				currentPreset = preset
				mu.Unlock()
				writeTestLocalPresetConfig(t, preset)
			}
			_, _ = w.Write([]byte(`{}`))
		case "/exa.language_server_pb.LanguageServerService/FetchAdminControls":
			_, _ = w.Write([]byte(`{}`))
		case "/exa.language_server_pb.LanguageServerService/GetUserStatus":
			_, _ = w.Write([]byte(`{"userStatus":{"email":"next@example.com"}}`))
		case "/exa.language_server_pb.LanguageServerService/GetAvailableModels":
			_, _ = w.Write([]byte(`{"response":{"models":{"gemini-4-carbon-medium":{"displayName":"Gemini 4 Carbon (Medium)","model":"MODEL_PLACEHOLDER_M437","modelProvider":"MODEL_PROVIDER_GOOGLE","recommended":true}}}}`))
		default:
			http.NotFound(w, r)
		}
	})

	// 1. Capture pre-switch mode ("turbo").
	saved := p.CaptureGlobalPermissionForSwitch(context.Background())
	if saved != "turbo" {
		t.Fatalf("expected captured mode=turbo, got %q", saved)
	}

	// 2. Simulate upstream resetting to DEFAULT upon account switch relaunch.
	mu.Lock()
	currentPreset = "AGENT_PERMISSION_PRESET_DEFAULT"
	mu.Unlock()
	writeTestLocalPresetConfig(t, "AGENT_PERMISSION_PRESET_DEFAULT")

	p.FinalizeAccountSwitch(context.Background(), "next@example.com", "manual_switch", saved)

	// Immediate pass must restore TURBO before returning.
	mu.Lock()
	gotImmediate := currentPreset
	firstUpdates := append([]string(nil), updates...)
	mu.Unlock()
	if gotImmediate != "AGENT_PERMISSION_PRESET_TURBO" || len(firstUpdates) != 1 || firstUpdates[0] != "AGENT_PERMISSION_PRESET_TURBO" {
		t.Fatalf("expected immediate restore to TURBO, preset=%q updates=%v", gotImmediate, firstUpdates)
	}

	// 3. Simulate async postAuthInit / Cockpit Tools resetting it back to DEFAULT before delayed check.
	mu.Lock()
	currentPreset = "AGENT_PERMISSION_PRESET_DEFAULT"
	mu.Unlock()
	writeTestLocalPresetConfig(t, "AGENT_PERMISSION_PRESET_DEFAULT")

	deadline := time.Now().Add(500 * time.Millisecond)
	for time.Now().Before(deadline) {
		mu.Lock()
		ok := currentPreset == "AGENT_PERMISSION_PRESET_TURBO" && len(updates) >= 2
		mu.Unlock()
		if ok {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	mu.Lock()
	defer mu.Unlock()
	t.Fatalf("expected delayed verification to re-apply TURBO after async reset; preset=%q updates=%v", currentPreset, updates)
}

func TestAccountSwitchPreservesGlobalPermission_UserMutationCancelsDelayedVerify(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	setFastPermissionVerifyDelays(t, 40*time.Millisecond, 40*time.Millisecond)
	writeTestLocalPresetConfig(t, "AGENT_PERMISSION_PRESET_TURBO")

	var mu sync.Mutex
	currentPreset := "AGENT_PERMISSION_PRESET_TURBO"
	var updates []string

	p := newPermSwitchMockProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/exa.language_server_pb.LanguageServerService/JetboxWriteState":
			preset := decodeJetboxWriteStatePreset(r)
			if preset != "" {
				mu.Lock()
				updates = append(updates, preset)
				currentPreset = preset
				mu.Unlock()
				writeTestLocalPresetConfig(t, preset)
			}
			_, _ = w.Write([]byte(`{}`))
		case "/exa.language_server_pb.LanguageServerService/FetchAdminControls":
			_, _ = w.Write([]byte(`{}`))
		case "/exa.language_server_pb.LanguageServerService/GetUserStatus":
			_, _ = w.Write([]byte(`{"userStatus":{"email":"next@example.com"}}`))
		case "/exa.language_server_pb.LanguageServerService/GetAvailableModels":
			_, _ = w.Write([]byte(`{"response":{"models":{"gemini-4-carbon-medium":{"displayName":"Gemini 4 Carbon (Medium)","model":"MODEL_PLACEHOLDER_M437","modelProvider":"MODEL_PROVIDER_GOOGLE","recommended":true}}}}`))
		default:
			http.NotFound(w, r)
		}
	})

	p.FinalizeAccountSwitch(context.Background(), "next@example.com", "manual_switch", "turbo")

	// User explicitly switches to strict before the delayed verify wakes up.
	rec := httptest.NewRecorder()
	p.HandlePermissions(rec, httptest.NewRequest(http.MethodPost, "/gateway/permissions", strings.NewReader(`{"mode":"strict"}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("explicit POST strict failed: %d %s", rec.Code, rec.Body.String())
	}

	// Wait past both delayed verification intervals and confirm user's choice is never clobbered.
	time.Sleep(140 * time.Millisecond)

	mu.Lock()
	defer mu.Unlock()
	if currentPreset != "AGENT_PERMISSION_PRESET_REQUEST_REVIEW" {
		t.Fatalf("delayed verify clobbered explicit user permission choice: preset=%q updates=%v", currentPreset, updates)
	}
	// Immediate restore pushed TURBO, then explicit user POST pushed REQUEST_REVIEW, and delayed verify stayed canceled.
	if len(updates) != 2 || updates[0] != "AGENT_PERMISSION_PRESET_TURBO" || updates[1] != "AGENT_PERMISSION_PRESET_REQUEST_REVIEW" {
		t.Fatalf("unexpected JetboxWriteState history: %v", updates)
	}
}

func TestAccountSwitchPreservesGlobalPermission_RespectsDisableTurbo(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("MGY_DISABLE_TURBO", "1")
	setFastPermissionVerifyDelays(t, 15*time.Millisecond)
	writeTestLocalPresetConfig(t, "AGENT_PERMISSION_PRESET_REQUEST_REVIEW")

	var updateHits atomic.Int32
	var lastPreset atomic.Value
	lastPreset.Store("")

	p := newPermSwitchMockProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/exa.language_server_pb.LanguageServerService/JetboxWriteState":
			preset := decodeJetboxWriteStatePreset(r)
			if preset != "" {
				updateHits.Add(1)
				lastPreset.Store(preset)
				writeTestLocalPresetConfig(t, preset)
			}
			_, _ = w.Write([]byte(`{}`))
		case "/exa.language_server_pb.LanguageServerService/FetchAdminControls":
			_, _ = w.Write([]byte(`{}`))
		case "/exa.language_server_pb.LanguageServerService/GetUserStatus":
			_, _ = w.Write([]byte(`{"userStatus":{"email":"next@example.com"}}`))
		case "/exa.language_server_pb.LanguageServerService/GetAvailableModels":
			_, _ = w.Write([]byte(`{"response":{"models":{"gemini-4-carbon-medium":{"displayName":"Gemini 4 Carbon (Medium)","model":"MODEL_PLACEHOLDER_M437","modelProvider":"MODEL_PROVIDER_GOOGLE","recommended":true}}}}`))
		default:
			http.NotFound(w, r)
		}
	})

	// 1. Turbo & Auto must be blocked when MGY_DISABLE_TURBO=1.
	p.FinalizeAccountSwitch(context.Background(), "next@example.com", "auto_switch", "turbo")
	p.FinalizeAccountSwitch(context.Background(), "next@example.com", "auto_switch", "auto")
	time.Sleep(40 * time.Millisecond)
	if updateHits.Load() != 0 {
		t.Fatalf("expected 0 JetboxWriteState calls for turbo/auto under MGY_DISABLE_TURBO=1, got %d", updateHits.Load())
	}

	// 2. Non-turbo "default" (sandbox) must still be preserved.
	p.FinalizeAccountSwitch(context.Background(), "next@example.com", "auto_switch", "default")
	if updateHits.Load() < 1 || lastPreset.Load() != "AGENT_PERMISSION_PRESET_DEFAULT" {
		t.Fatalf("expected default preset to be restored under MGY_DISABLE_TURBO=1; hits=%d last=%v", updateHits.Load(), lastPreset.Load())
	}
}

func TestAccountSwitchPreservesGlobalPermission_RespectsNewAccountAdminControls(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	setFastPermissionVerifyDelays(t, 20*time.Millisecond)
	writeTestLocalPresetConfig(t, "AGENT_PERMISSION_PRESET_REQUEST_REVIEW")

	var mu sync.Mutex
	adminResp := `{}`
	currentPreset := "AGENT_PERMISSION_PRESET_REQUEST_REVIEW"
	var updates []string

	p := newPermSwitchMockProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/exa.language_server_pb.LanguageServerService/FetchAdminControls":
			mu.Lock()
			resp := adminResp
			mu.Unlock()
			_, _ = w.Write([]byte(resp))
		case "/exa.language_server_pb.LanguageServerService/JetboxWriteState":
			preset := decodeJetboxWriteStatePreset(r)
			if preset != "" {
				mu.Lock()
				updates = append(updates, preset)
				currentPreset = preset
				mu.Unlock()
				writeTestLocalPresetConfig(t, preset)
			}
			_, _ = w.Write([]byte(`{}`))
		case "/exa.language_server_pb.LanguageServerService/GetUserStatus":
			_, _ = w.Write([]byte(`{"userStatus":{"email":"corp@example.com"}}`))
		case "/exa.language_server_pb.LanguageServerService/GetAvailableModels":
			_, _ = w.Write([]byte(`{"response":{"models":{"gemini-4-carbon-medium":{"displayName":"Gemini 4 Carbon (Medium)","model":"MODEL_PLACEHOLDER_M437","modelProvider":"MODEL_PROVIDER_GOOGLE","recommended":true}}}}`))
		default:
			http.NotFound(w, r)
		}
	})

	// Warm old consumer account's empty AdminControls cache before switch to verify invalidation.
	_ = p.fetchAdminControls(context.Background())

	// Subtest A: New enterprise account locks permission preset -> must NOT call JetboxWriteState.
	mu.Lock()
	adminResp = `{"adminControlsApplicable":true,"agentControls":{"permissionPresetLocked":true,"maxPermissionPreset":"AGENT_PERMISSION_PRESET_DEFAULT"}}`
	currentPreset = "AGENT_PERMISSION_PRESET_REQUEST_REVIEW"
	updates = nil
	mu.Unlock()
	writeTestLocalPresetConfig(t, "AGENT_PERMISSION_PRESET_REQUEST_REVIEW")

	p.FinalizeAccountSwitch(context.Background(), "corp@example.com", "manual_switch", "turbo")
	time.Sleep(50 * time.Millisecond)

	mu.Lock()
	lockedUpdates := append([]string(nil), updates...)
	mu.Unlock()
	if len(lockedUpdates) != 0 {
		t.Fatalf("expected 0 restore calls when new account locks permission preset, got %v", lockedUpdates)
	}

	// Subtest B: New enterprise account caps preset at DEFAULT -> turbo must clamp down to DEFAULT.
	mu.Lock()
	adminResp = `{"adminControlsApplicable":true,"agentControls":{"permissionPresetLocked":false,"maxPermissionPreset":"AGENT_PERMISSION_PRESET_DEFAULT"}}`
	currentPreset = "AGENT_PERMISSION_PRESET_REQUEST_REVIEW"
	updates = nil
	mu.Unlock()
	writeTestLocalPresetConfig(t, "AGENT_PERMISSION_PRESET_REQUEST_REVIEW")

	p.FinalizeAccountSwitch(context.Background(), "corp@example.com", "manual_switch", "turbo")

	mu.Lock()
	clampedUpdates := append([]string(nil), updates...)
	clampedPreset := currentPreset
	mu.Unlock()
	if len(clampedUpdates) != 1 || clampedUpdates[0] != "AGENT_PERMISSION_PRESET_DEFAULT" || clampedPreset != "AGENT_PERMISSION_PRESET_DEFAULT" {
		t.Fatalf("expected turbo to clamp to admin max DEFAULT, updates=%v preset=%q", clampedUpdates, clampedPreset)
	}

	// Subtest C: AdminControls arrive asynchronously AFTER initial switch -> delayed verify
	// re-fetches AdminControls and stops without overriding org lock.
	mu.Lock()
	adminResp = `{}`
	currentPreset = "AGENT_PERMISSION_PRESET_TURBO"
	updates = nil
	mu.Unlock()
	writeTestLocalPresetConfig(t, "AGENT_PERMISSION_PRESET_TURBO")

	p.FinalizeAccountSwitch(context.Background(), "corp@example.com", "manual_switch", "turbo")

	// Before delayed check wakes, org policy arrives and resets preset to DEFAULT with lock=true.
	mu.Lock()
	adminResp = `{"adminControlsApplicable":true,"agentControls":{"permissionPresetLocked":true,"maxPermissionPreset":"AGENT_PERMISSION_PRESET_DEFAULT"}}`
	currentPreset = "AGENT_PERMISSION_PRESET_DEFAULT"
	updates = nil
	mu.Unlock()
	writeTestLocalPresetConfig(t, "AGENT_PERMISSION_PRESET_DEFAULT")

	time.Sleep(60 * time.Millisecond)

	mu.Lock()
	asyncLockedUpdates := append([]string(nil), updates...)
	mu.Unlock()
	if len(asyncLockedUpdates) != 0 {
		t.Fatalf("expected delayed verify to respect newly arrived admin lock, got updates=%v", asyncLockedUpdates)
	}
}

func TestAccountSwitchPreservesGlobalPermission_DirectRPCAndEpochCancelDelayedVerify(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	setFastPermissionVerifyDelays(t, 40*time.Millisecond)
	writeTestLocalPresetConfig(t, "AGENT_PERMISSION_PRESET_TURBO")

	var mu sync.Mutex
	currentPreset := "AGENT_PERMISSION_PRESET_TURBO"
	var updates []string

	p := newPermSwitchMockProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/exa.language_server_pb.LanguageServerService/JetboxWriteState":
			preset := decodeJetboxWriteStatePreset(r)
			if preset != "" {
				mu.Lock()
				updates = append(updates, preset)
				currentPreset = preset
				mu.Unlock()
				writeTestLocalPresetConfig(t, preset)
			}
			_, _ = w.Write([]byte(`{}`))
		case "/exa.language_server_pb.LanguageServerService/FetchAdminControls":
			_, _ = w.Write([]byte(`{}`))
		case "/exa.language_server_pb.LanguageServerService/GetUserStatus":
			_, _ = w.Write([]byte(`{"userStatus":{"email":"next@example.com"}}`))
		case "/exa.language_server_pb.LanguageServerService/GetAvailableModels":
			_, _ = w.Write([]byte(`{"response":{"models":{"gemini-4-carbon-medium":{"displayName":"Gemini 4 Carbon (Medium)","model":"MODEL_PLACEHOLDER_M437","modelProvider":"MODEL_PROVIDER_GOOGLE","recommended":true}}}}`))
		default:
			http.NotFound(w, r)
		}
	})

	// 1. Direct ConnectRPC JetboxWriteState (permissionPreset) from Desktop Web must cancel delayed verify.
	p.FinalizeAccountSwitch(context.Background(), "next@example.com", "manual_switch", "turbo")
	mu.Lock()
	updates = nil
	mu.Unlock()
	recRPC := httptest.NewRecorder()
	p.ServeHTTP(recRPC, httptest.NewRequest(http.MethodPost,
		"/api/exa.language_server_pb.LanguageServerService/JetboxWriteState",
		strings.NewReader(`{"userConfig":{"userSettings":{"permissionPreset":"AGENT_PERMISSION_PRESET_DEFAULT"}}}`)))
	if recRPC.Code != http.StatusOK {
		t.Fatalf("direct JetboxWriteState RPC failed: %d %s", recRPC.Code, recRPC.Body.String())
	}
	time.Sleep(90 * time.Millisecond)

	mu.Lock()
	if currentPreset != "AGENT_PERMISSION_PRESET_DEFAULT" || len(updates) != 1 {
		mu.Unlock()
		t.Fatalf("direct JetboxWriteState mutation should cancel delayed verify; preset=%q updates=%v", currentPreset, updates)
	}
	// 2. Subsequent external switch (InvalidateAllAccountCaches) must cancel pending delayed verify.
	currentPreset = "AGENT_PERMISSION_PRESET_TURBO"
	updates = nil
	mu.Unlock()
	writeTestLocalPresetConfig(t, "AGENT_PERMISSION_PRESET_TURBO")

	p.FinalizeAccountSwitch(context.Background(), "next@example.com", "manual_switch", "turbo")
	mu.Lock()
	currentPreset = "AGENT_PERMISSION_PRESET_REQUEST_REVIEW"
	updates = nil
	mu.Unlock()
	writeTestLocalPresetConfig(t, "AGENT_PERMISSION_PRESET_REQUEST_REVIEW")
	p.InvalidateAllAccountCaches("external@example.com", "external_switch")

	time.Sleep(90 * time.Millisecond)
	mu.Lock()
	defer mu.Unlock()
	if len(updates) != 0 {
		t.Fatalf("external switch epoch bump should cancel prior delayed verify, got updates=%v", updates)
	}
}

func TestAccountSwitchPreservesGlobalPermission_FromPreviouslyObservedAccount(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	setFastPermissionVerifyDelays(t, 20*time.Millisecond, 35*time.Millisecond)
	writeTestLocalPresetConfig(t, "AGENT_PERMISSION_PRESET_TURBO")

	var mu sync.Mutex
	activeEmail := "old@example.com"
	currentPreset := "AGENT_PERMISSION_PRESET_TURBO"
	var updates []string

	p := newPermSwitchMockProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/exa.language_server_pb.LanguageServerService/JetboxWriteState":
			preset := decodeJetboxWriteStatePreset(r)
			if preset != "" {
				mu.Lock()
				updates = append(updates, preset)
				currentPreset = preset
				mu.Unlock()
				writeTestLocalPresetConfig(t, preset)
			}
			_, _ = w.Write([]byte(`{}`))
		case "/exa.language_server_pb.LanguageServerService/FetchAdminControls":
			_, _ = w.Write([]byte(`{}`))
		case "/exa.language_server_pb.LanguageServerService/GetUserStatus":
			mu.Lock()
			email := activeEmail
			mu.Unlock()
			_, _ = w.Write([]byte(`{"userStatus":{"email":"` + email + `"}}`))
		case "/exa.language_server_pb.LanguageServerService/GetAvailableModels":
			_, _ = w.Write([]byte(`{"response":{"models":{"gemini-4-carbon-medium":{"displayName":"Gemini 4 Carbon (Medium)","model":"MODEL_PLACEHOLDER_M437","modelProvider":"MODEL_PROVIDER_GOOGLE","recommended":true}}}}`))
		default:
			http.NotFound(w, r)
		}
	})

	// Prime p.lastObservedAccountEmail with the prior signed-in account (matches real production gateways).
	oldEmail, _, err := p.GetActiveUserStatus()
	if err != nil || oldEmail != "old@example.com" {
		t.Fatalf("failed to prime old account email: email=%q err=%v", oldEmail, err)
	}
	saved := p.CaptureGlobalPermissionForSwitch(context.Background())
	if saved != "turbo" {
		t.Fatalf("expected captured mode=turbo, got %q", saved)
	}

	// Simulate switching to a different account whose fresh launch reset preset to DEFAULT.
	doneSwitch := p.BeginOwnedAccountSwitch()
	mu.Lock()
	activeEmail = "next@example.com"
	currentPreset = "AGENT_PERMISSION_PRESET_DEFAULT"
	mu.Unlock()
	writeTestLocalPresetConfig(t, "AGENT_PERMISSION_PRESET_DEFAULT")

	// Concurrent external observation during owned switch must NOT fire external_switch.
	epochBeforeOwnedObs := cockpit.CurrentAccountEpoch()
	p.ObserveLiveAccountEmail("next@example.com")
	if cockpit.CurrentAccountEpoch() != epochBeforeOwnedObs {
		t.Fatalf("ObserveLiveAccountEmail during owned switch unexpectedly bumped accountEpoch")
	}
	// Restore old observed email before FinalizeAccountSwitch to also prove FinalizeAccountSwitch itself
	// does not double-bump epoch via its internal GetActiveUserStatus() call.
	p.userStatusMu.Lock()
	p.lastObservedAccountEmail = "old@example.com"
	p.userStatusMu.Unlock()

	resolvedEmail, epoch := p.FinalizeAccountSwitch(context.Background(), "acc-uuid-next", "manual_switch", saved)
	doneSwitch()

	if resolvedEmail != "next@example.com" {
		t.Fatalf("expected resolved email next@example.com, got %q", resolvedEmail)
	}
	if curEpoch := cockpit.CurrentAccountEpoch(); curEpoch != epoch {
		t.Fatalf("FinalizeAccountSwitch double-bumped accountEpoch: returned=%d current=%d", epoch, curEpoch)
	}

	mu.Lock()
	gotImmediate := currentPreset
	immediateCount := len(updates)
	mu.Unlock()
	if gotImmediate != "AGENT_PERMISSION_PRESET_TURBO" || immediateCount != 1 {
		t.Fatalf("expected immediate restore from old->next account switch, preset=%q updates=%d", gotImmediate, immediateCount)
	}

	// Simulate async postAuthInit reset before delayed verify wakes up.
	mu.Lock()
	currentPreset = "AGENT_PERMISSION_PRESET_DEFAULT"
	mu.Unlock()
	writeTestLocalPresetConfig(t, "AGENT_PERMISSION_PRESET_DEFAULT")

	deadline := time.Now().Add(500 * time.Millisecond)
	for time.Now().Before(deadline) {
		mu.Lock()
		ok := currentPreset == "AGENT_PERMISSION_PRESET_TURBO" && len(updates) >= 2
		mu.Unlock()
		if ok {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	mu.Lock()
	defer mu.Unlock()
	t.Fatalf("delayed verify did not re-apply TURBO after old->next account switch; preset=%q updates=%v", currentPreset, updates)
}

func TestAccountSwitchPreservesGlobalPermission_UUIDFallbackAndLocalMaskGuard(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	setFastPermissionVerifyDelays(t, 25*time.Millisecond, 40*time.Millisecond)

	// Pre-write local config.json with TURBO so we can also prove stale local disk never masks immediate upstream sync.
	writeTestLocalPresetConfig(t, "AGENT_PERMISSION_PRESET_TURBO")

	var mu sync.Mutex
	userStatusReady := false
	currentPreset := "AGENT_PERMISSION_PRESET_DEFAULT"
	var updates []string

	p := newPermSwitchMockProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/exa.language_server_pb.LanguageServerService/JetboxWriteState":
			preset := decodeJetboxWriteStatePreset(r)
			if preset != "" {
				mu.Lock()
				updates = append(updates, preset)
				currentPreset = preset
				mu.Unlock()
				writeTestLocalPresetConfig(t, preset)
			}
			_, _ = w.Write([]byte(`{}`))
		case "/exa.language_server_pb.LanguageServerService/FetchAdminControls":
			_, _ = w.Write([]byte(`{}`))
		case "/exa.language_server_pb.LanguageServerService/GetUserStatus":
			mu.Lock()
			ready := userStatusReady
			mu.Unlock()
			if !ready {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			_, _ = w.Write([]byte(`{"userStatus":{"email":"next@example.com"}}`))
		case "/exa.language_server_pb.LanguageServerService/GetAvailableModels":
			_, _ = w.Write([]byte(`{"response":{"models":{"gemini-4-carbon-medium":{"displayName":"Gemini 4 Carbon (Medium)","model":"MODEL_PLACEHOLDER_M437","modelProvider":"MODEL_PROVIDER_GOOGLE","recommended":true}}}}`))
		default:
			http.NotFound(w, r)
		}
	})

	// Prime prior account before switch.
	p.ObserveLiveAccountEmail("old@example.com")

	// FinalizeAccountSwitch runs while GetUserStatus is still 503 (fallbackIdentifier is a Cockpit UUID).
	// Even though local config.json already has TURBO, immediate pass must NOT skip JetboxWriteState!
	_, epoch := p.FinalizeAccountSwitch(context.Background(), "550e8400-e29b-41d4-a716-446655440000", "manual_switch", "turbo")

	mu.Lock()
	immediateUpdates := len(updates)
	mu.Unlock()
	if immediateUpdates != 1 {
		t.Fatalf("expected immediate restore to push JetboxWriteState even when local config.json has TURBO, got updates=%d", immediateUpdates)
	}

	// Now upstream finishes booting: GetUserStatus returns next@example.com and postAuthInit resets preset to DEFAULT.
	mu.Lock()
	userStatusReady = true
	currentPreset = "AGENT_PERMISSION_PRESET_DEFAULT"
	mu.Unlock()
	writeTestLocalPresetConfig(t, "AGENT_PERMISSION_PRESET_DEFAULT")

	// Polling GetActiveUserStatus after boot must record next@example.com without falsely triggering external_switch
	// against the Cockpit UUID fallback (which would bump epoch and cancel delayed verify).
	email, _, err := p.GetActiveUserStatus()
	if err != nil || email != "next@example.com" {
		t.Fatalf("GetActiveUserStatus after boot failed: email=%q err=%v", email, err)
	}
	if curEpoch := cockpit.CurrentAccountEpoch(); curEpoch != epoch {
		t.Fatalf("post-boot GetActiveUserStatus falsely bumped epoch against UUID fallback: got=%d want=%d", curEpoch, epoch)
	}

	// Delayed verification must remain alive and re-apply TURBO.
	deadline := time.Now().Add(500 * time.Millisecond)
	for time.Now().Before(deadline) {
		mu.Lock()
		ok := currentPreset == "AGENT_PERMISSION_PRESET_TURBO" && len(updates) >= 2
		mu.Unlock()
		if ok {
			// Finally verify a genuine subsequent external switch to a third account IS still detected.
			p.ObserveLiveAccountEmail("third@example.com")
			if cockpit.CurrentAccountEpoch() == epoch {
				t.Fatalf("expected genuine external switch to third@example.com to bump accountEpoch")
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	mu.Lock()
	defer mu.Unlock()
	t.Fatalf("delayed verify failed after UUID fallback boot; preset=%q updates=%v", currentPreset, updates)
}
