package cockpit

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"antigravity-mobile/internal/inspector"
)

func TestPackageDefaultPreSwitchLaunchCheckWired(t *testing.T) {
	if packageDefaultPreSwitchLaunchCheck == nil {
		t.Fatal("package default preSwitchLaunchCheckFn must be wired")
	}
}

func TestCheckSwitchDesktopLaunchCapabilityForOS(t *testing.T) {
	cases := []struct {
		name    string
		goos    string
		capInfo inspector.DesktopLaunchCapability
		wantErr error
	}{
		{
			name:    "windows_session_0_blocked",
			goos:    "windows",
			capInfo: inspector.DesktopLaunchCapability{CanLaunch: false, Reason: inspector.LaunchReasonNonInteractiveSession},
			wantErr: inspector.ErrDesktopNonInteractiveSession,
		},
		{
			name:    "darwin_gui_unavailable_blocked",
			goos:    "darwin",
			capInfo: inspector.DesktopLaunchCapability{CanLaunch: false, Reason: inspector.LaunchReasonGUISessionUnavailable},
			wantErr: inspector.ErrDesktopGUISessionUnavailable,
		},
		{
			name:    "unsupported_os_blocked",
			goos:    "freebsd",
			capInfo: inspector.DesktopLaunchCapability{CanLaunch: false, Reason: inspector.LaunchReasonUnsupportedOS},
			wantErr: inspector.ErrDesktopUnsupportedOS,
		},
		{
			name:    "profile_isolated_blocked",
			goos:    "windows",
			capInfo: inspector.DesktopLaunchCapability{CanLaunch: false, Reason: inspector.LaunchReasonProfileIsolated},
			wantErr: ErrSwitchProfileIsolated,
		},
		{
			name:    "windows_app_not_found_allowed_for_running_custom_path",
			goos:    "windows",
			capInfo: inspector.DesktopLaunchCapability{CanLaunch: false, Reason: inspector.LaunchReasonAppNotFound},
			wantErr: nil,
		},
		{
			name:    "darwin_app_not_found_allowed_for_running_custom_path",
			goos:    "darwin",
			capInfo: inspector.DesktopLaunchCapability{CanLaunch: false, Reason: inspector.LaunchReasonAppNotFound},
			wantErr: nil,
		},
		{
			name:    "linux_headless_uses_systemd_or_ls",
			goos:    "linux",
			capInfo: inspector.DesktopLaunchCapability{CanLaunch: false, Reason: inspector.LaunchReasonGUISessionUnavailable},
			wantErr: nil,
		},
		{
			name:    "windows_interactive_ready",
			goos:    "windows",
			capInfo: inspector.DesktopLaunchCapability{CanLaunch: true, AppPath: `C:\Users\Alice\AppData\Local\Programs\antigravity\Antigravity.exe`},
			wantErr: nil,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := checkSwitchDesktopLaunchCapabilityForOS(tc.goos, tc.capInfo)
			if tc.wantErr == nil {
				if err != nil {
					t.Fatalf("got error %v, want nil", err)
				}
				return
			}
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("got error %v, want %v", err, tc.wantErr)
			}
		})
	}
}

func TestSwitchAccount_PreFlightBlocksDirectBeforeQuitAndMutation(t *testing.T) {
	origPre := preSwitchLaunchCheckFn
	preSwitchLaunchCheckFn = func() error {
		return checkSwitchDesktopLaunchCapabilityForOS("windows", inspector.DesktopLaunchCapability{
			CanLaunch: false,
			Reason:    inspector.LaunchReasonNonInteractiveSession,
		})
	}
	t.Cleanup(func() { preSwitchLaunchCheckFn = origPre })

	origQuit := quitAntigravityBeforeSwitch
	quitCalled := 0
	quitAntigravityBeforeSwitch = func() error {
		quitCalled++
		return nil
	}
	t.Cleanup(func() { quitAntigravityBeforeSwitch = origQuit })

	origApply := applyLanguageServerOAuth
	applyCalled := 0
	applyLanguageServerOAuth = func(string) error {
		applyCalled++
		return nil
	}
	t.Cleanup(func() { applyLanguageServerOAuth = origApply })

	tmpDir := t.TempDir()
	cockpitDir := filepath.Join(tmpDir, ".antigravity_cockpit")
	if err := os.MkdirAll(cockpitDir, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", tmpDir)
	t.Setenv("USERPROFILE", tmpDir)
	t.Setenv("APPDATA", filepath.Join(tmpDir, "AppData", "Roaming"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(tmpDir, ".config"))
	t.Setenv("COCKPIT_DATA_DIR", cockpitDir)
	t.Setenv("COCKPIT_TOOLS_DATA_DIR", cockpitDir)
	t.Setenv("MGY_ACCOUNT_BACKEND", "cockpit")

	rawKey := make([]byte, 32)
	for i := range rawKey {
		rawKey[i] = byte(i + 3)
	}
	_ = os.WriteFile(filepath.Join(cockpitDir, storageKeyFile), []byte(base64.StdEncoding.EncodeToString(rawKey)), 0o600)

	idx := accountsIndex{
		CurrentAccountID: "acc-old",
		Accounts: []struct {
			ID    string `json:"id"`
			Email string `json:"email"`
			Name  string `json:"name"`
		}{
			{ID: "acc-old", Email: "old@example.com", Name: "Old"},
			{ID: "acc-new", Email: "new@example.com", Name: "New"},
		},
	}
	idxBytes, _ := json.Marshal(idx)
	_ = os.WriteFile(filepath.Join(cockpitDir, "accounts.json"), idxBytes, 0o600)
	_ = os.WriteFile(filepath.Join(cockpitDir, "antigravity_legacy_instances.json"), []byte(`{"instances":[],"defaultSettings":{"bindAccountId":"acc-old"}}`), 0o600)

	if err := SaveAccountDetail(&CockpitAccountDetail{
		ID:        "acc-new",
		Email:     "new@example.com",
		CreatedAt: 1791000000,
		Token: CockpitTokenData{
			AccessToken:     "ya29.new-access",
			RefreshToken:    "1//new-refresh",
			ExpiryTimestamp: 9999999999,
		},
	}); err != nil {
		t.Fatal(err)
	}

	err := SwitchAccount("acc-new")
	if !errors.Is(err, inspector.ErrDesktopNonInteractiveSession) {
		t.Fatalf("SwitchAccount error = %v, want ErrDesktopNonInteractiveSession", err)
	}
	if quitCalled != 0 {
		t.Fatalf("quitAntigravityBeforeSwitch called %d times, want 0", quitCalled)
	}
	if applyCalled != 0 {
		t.Fatalf("applyLanguageServerOAuth called %d times, want 0", applyCalled)
	}

	// Verify local account state and legacy bind remained completely untouched.
	var gotIdx accountsIndex
	rawIdx, _ := os.ReadFile(filepath.Join(cockpitDir, "accounts.json"))
	_ = json.Unmarshal(rawIdx, &gotIdx)
	if gotIdx.CurrentAccountID != "acc-old" {
		t.Fatalf("accounts.json current_account_id mutated to %q, want acc-old", gotIdx.CurrentAccountID)
	}
	if _, statErr := os.Stat(filepath.Join(cockpitDir, "current_account.json")); !os.IsNotExist(statErr) {
		t.Fatalf("current_account.json should not be created when pre-flight blocks")
	}
	if got := getLegacyBindAccount(); got != "acc-old" {
		t.Fatalf("legacy bind mutated to %q, want acc-old", got)
	}
}

func TestSwitchAccount_PreFlightBlocksWSFallbackBeforeDialAndQuit(t *testing.T) {
	origPre := preSwitchLaunchCheckFn
	preSwitchLaunchCheckFn = func() error {
		return inspector.ErrDesktopNonInteractiveSession
	}
	t.Cleanup(func() { preSwitchLaunchCheckFn = origPre })

	origQuit := quitAntigravityBeforeSwitch
	quitCalled := 0
	quitAntigravityBeforeSwitch = func() error {
		quitCalled++
		return nil
	}
	t.Cleanup(func() { quitAntigravityBeforeSwitch = origQuit })

	dialed := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		dialed++
		http.Error(w, "must not dial", http.StatusInternalServerError)
	}))
	defer srv.Close()

	u, _ := url.Parse(srv.URL)
	port, _ := strconv.Atoi(u.Port())

	tmpDir := t.TempDir()
	cockpitDir := filepath.Join(tmpDir, ".antigravity_cockpit")
	_ = os.MkdirAll(cockpitDir, 0o700)
	t.Setenv("HOME", tmpDir)
	t.Setenv("USERPROFILE", tmpDir)
	t.Setenv("COCKPIT_DATA_DIR", cockpitDir)
	t.Setenv("COCKPIT_TOOLS_DATA_DIR", cockpitDir)
	t.Setenv("MGY_ACCOUNT_BACKEND", "cockpit")

	rawSrv, _ := json.Marshal(CockpitServerInfo{WsPort: port, PID: os.Getpid(), AuthToken: "tok"})
	_ = os.WriteFile(filepath.Join(cockpitDir, "server.json"), rawSrv, 0o600)

	err := SwitchAccount("ws-fallback-acc")
	if !errors.Is(err, inspector.ErrDesktopNonInteractiveSession) {
		t.Fatalf("SwitchAccount WS fallback error = %v, want ErrDesktopNonInteractiveSession", err)
	}
	if quitCalled != 0 || dialed != 0 {
		t.Fatalf("expected zero quits (%d) and zero WS dials (%d) when pre-flight blocks", quitCalled, dialed)
	}
}

func TestSwitchAccount_PreFlightBlocksPowerToolsBeforeQuitAndVaultWrite(t *testing.T) {
	_, _, ptDir := setupIsolatedBackendEnv(t)
	t.Setenv("MGY_ACCOUNT_BACKEND", "powertools")

	origPre := preSwitchLaunchCheckFn
	preSwitchLaunchCheckFn = func() error {
		return inspector.ErrDesktopNonInteractiveSession
	}
	t.Cleanup(func() { preSwitchLaunchCheckFn = origPre })

	origQuit := quitAntigravityBeforeSwitch
	quitCalls := 0
	quitAntigravityBeforeSwitch = func() error { quitCalls++; return nil }
	t.Cleanup(func() { quitAntigravityBeforeSwitch = origQuit })

	origLaunch := launchAntigravityFn
	launchCalls := 0
	launchAntigravityFn = func() error { launchCalls++; return nil }
	t.Cleanup(func() { launchAntigravityFn = origLaunch })

	aliceBlob := makeTestGoKeyringBlob(t, "alice@example.com", "ya29.alice", "1//alice", "alice@example.com")
	bobBlob := makeTestGoKeyringBlob(t, "bob@example.com", "ya29.bob", "1//bob", "bob@example.com")
	aliceMeta := extractPowerToolsCredentialMeta(aliceBlob)
	bobMeta := extractPowerToolsCredentialMeta(bobBlob)

	vault := &fakePowerToolsVault{
		supported: true,
		active:    append([]byte(nil), aliceBlob...),
		saved: map[string][]byte{
			"acct-alice": append([]byte(nil), aliceBlob...),
			"acct-bob":   append([]byte(nil), bobBlob...),
		},
	}
	origVault := powerToolsVaultFactory
	powerToolsVaultFactory = func() powerToolsVault { return vault }
	t.Cleanup(func() { powerToolsVaultFactory = origVault })

	accountsJSON := `{
		"activeId": "acct-alice",
		"accounts": [
			{"id":"acct-alice","email":"alice@example.com","hasCredential":true,"credHash":"` + aliceMeta.Hash + `","refreshHash":"` + aliceMeta.RefreshHash + `"},
			{"id":"acct-bob","email":"bob@example.com","hasCredential":true,"credHash":"` + bobMeta.Hash + `","refreshHash":"` + bobMeta.RefreshHash + `"}
		]
	}`
	seedPowerToolsAccountsFile(t, ptDir, accountsJSON)

	err := SwitchAccount("acct-bob")
	if !errors.Is(err, inspector.ErrDesktopNonInteractiveSession) {
		t.Fatalf("PowerTools SwitchAccount error = %v, want ErrDesktopNonInteractiveSession", err)
	}
	if quitCalls != 0 || launchCalls != 0 {
		t.Fatalf("expected zero quit (%d) and launch (%d) calls", quitCalls, launchCalls)
	}
	if !bytes.Equal(vault.active, aliceBlob) {
		t.Fatal("active vault credential was mutated despite pre-flight rejection")
	}
	invalidatePowerToolsStoreCache()
	st, sErr := loadPowerToolsAccountsState(ptDir)
	if sErr != nil || st == nil || st.ActiveID != "acct-alice" {
		t.Fatalf("powertools activeId mutated: st=%+v err=%v", st, sErr)
	}
}

func TestApplyJetskiOAuthAndRelaunch_PreFlightBlocksBeforeQuitAndKeychain(t *testing.T) {
	origPre := preSwitchLaunchCheckFn
	origFetch := fetchAccountOAuthFn
	origQuit := quitBeforeRelaunchFn
	origKeychain := writeGeminiKeychainFn
	origLaunch := launchAntigravityFn
	origDelay := relaunchSettleDelay
	t.Cleanup(func() {
		preSwitchLaunchCheckFn = origPre
		fetchAccountOAuthFn = origFetch
		quitBeforeRelaunchFn = origQuit
		writeGeminiKeychainFn = origKeychain
		launchAntigravityFn = origLaunch
		relaunchSettleDelay = origDelay
	})

	preSwitchLaunchCheckFn = func() error { return inspector.ErrDesktopNonInteractiveSession }
	fetchAccountOAuthFn = func(string) (*parsedOAuth, error) {
		return &parsedOAuth{
			AccessToken:  "ya29.preflight",
			RefreshToken: "1//preflight",
			Email:        "target@example.com",
			Expiry:       time.Now().Add(45 * time.Minute),
		}, nil
	}
	quitCalled := false
	keychainCalled := false
	launchCalled := false
	quitBeforeRelaunchFn = func() error { quitCalled = true; return nil }
	writeGeminiKeychainFn = func(*parsedOAuth) error { keychainCalled = true; return nil }
	launchAntigravityFn = func() error { launchCalled = true; return nil }
	relaunchSettleDelay = 0

	err := applyJetskiOAuthAndRelaunch("target@example.com")
	if !errors.Is(err, inspector.ErrDesktopNonInteractiveSession) {
		t.Fatalf("applyJetskiOAuthAndRelaunch error = %v, want ErrDesktopNonInteractiveSession", err)
	}
	if quitCalled || keychainCalled || launchCalled {
		t.Fatalf("must not quit (%v), write keychain (%v), or launch (%v) when pre-flight blocks", quitCalled, keychainCalled, launchCalled)
	}
}
