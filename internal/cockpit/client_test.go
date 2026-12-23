package cockpit

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/gorilla/websocket"
)

func TestSwitchAccountMockWS(t *testing.T) {
	origQuit := quitAntigravityBeforeSwitch
	quitCalled := 0
	quitAntigravityBeforeSwitch = func() error {
		quitCalled++
		return nil
	}
	t.Cleanup(func() { quitAntigravityBeforeSwitch = origQuit })

	origApply := applyLanguageServerOAuth
	applyLanguageServerOAuth = func(string) error { return nil }
	t.Cleanup(func() { applyLanguageServerOAuth = origApply })

	upgrader := websocket.Upgrader{}

	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()

		// 1. Send ready
		_ = conn.WriteJSON(map[string]any{
			"type":    "event.ready",
			"payload": map[string]any{"version": "1.3.47"},
		})

		// 2. Read request
		_, msg, err := conn.ReadMessage()
		if err != nil {
			return
		}

		var req wsMessage
		_ = json.Unmarshal(msg, &req)
		if req.Type != "request.switch_account" {
			t.Errorf("unexpected req type: %s", req.Type)
			return
		}

		var p switchAccountPayload
		_ = json.Unmarshal(req.Payload, &p)
		if p.RuntimeTarget != "antigravity" && p.RuntimeTargetCamel != "antigravity" {
			t.Errorf("expected runtime_target=antigravity, got %q / %q", p.RuntimeTarget, p.RuntimeTargetCamel)
		}

		if p.AccountID == "valid-id" {
			_ = conn.WriteJSON(map[string]any{
				"type": "event.account_switched",
				"payload": map[string]any{
					"account_id": "valid-id",
					"email":      "test@example.com",
				},
			})
			_ = conn.WriteJSON(map[string]any{
				"type": "response.success",
				"payload": map[string]any{
					"request_id": p.RequestID,
					"message":    "切换账号成功",
				},
			})
		} else {
			_ = conn.WriteJSON(map[string]any{
				"type": "event.switch_error",
				"payload": map[string]any{
					"message": "ACCOUNT_NOT_FOUND",
				},
			})
			_ = conn.WriteJSON(map[string]any{
				"type": "response.error",
				"payload": map[string]any{
					"request_id": p.RequestID,
					"error":      "ACCOUNT_NOT_FOUND",
				},
			})
		}
	}))
	defer s.Close()

	u, _ := url.Parse(s.URL)
	port, _ := strconv.Atoi(u.Port())

	// Create temp home dir for server.json
	tmpDir := t.TempDir()
	cockpitDir := filepath.Join(tmpDir, ".antigravity_cockpit")
	_ = os.MkdirAll(cockpitDir, 0755)

	origChecker := cockpitProcessChecker
	cockpitProcessChecker = func() bool { return false }
	t.Cleanup(func() { cockpitProcessChecker = origChecker })

	fakeApp := filepath.Join(tmpDir, "Applications", "Antigravity.app")
	macOSDir := filepath.Join(fakeApp, "Contents", "MacOS")
	_ = os.MkdirAll(macOSDir, 0o755)
	_ = os.WriteFile(filepath.Join(macOSDir, "Antigravity"), []byte("#!/bin/sh\n"), 0o755)
	origDetect := detectAntigravityAppPathFn
	detectAntigravityAppPathFn = func() string { return fakeApp }
	t.Cleanup(func() { detectAntigravityAppPathFn = origDetect })

	configPath := filepath.Join(cockpitDir, "config.json")
	_ = os.WriteFile(configPath, []byte(`{"antigravity_launch_on_switch":true,"antigravity_app_path":""}`), 0644)

	serverInfo := CockpitServerInfo{
		WsPort:    port,
		Version:   "1.3.47",
		PID:       1234,
		AuthToken: "test",
	}
	bytes, _ := json.Marshal(serverInfo)
	_ = os.WriteFile(filepath.Join(cockpitDir, "server.json"), bytes, 0644)

	// Override HOME, USERPROFILE, and COCKPIT_DATA_DIR for cross-platform isolation
	t.Setenv("HOME", tmpDir)
	t.Setenv("USERPROFILE", tmpDir)
	t.Setenv("APPDATA", filepath.Join(tmpDir, "AppData", "Roaming"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(tmpDir, ".config"))
	t.Setenv("COCKPIT_DATA_DIR", cockpitDir)
	t.Setenv("COCKPIT_TOOLS_DATA_DIR", cockpitDir)

	// Test success
	err := SwitchAccount("valid-id")
	if err != nil {
		t.Fatalf("expected nil error on valid switch, got: %v", err)
	}
	if quitCalled == 0 {
		t.Fatal("expected Antigravity to be quit before switch")
	}

	// Verify WS fallback aligned config.json without mutating the .app bundle
	cfgRaw, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatalf("read config.json: %v", err)
	}
	var alignedCfg map[string]any
	if err := json.Unmarshal(cfgRaw, &alignedCfg); err != nil {
		t.Fatalf("unmarshal config.json: %v", err)
	}
	if val, ok := alignedCfg["antigravity_launch_on_switch"].(bool); !ok || val {
		t.Fatalf("expected WS fallback to set antigravity_launch_on_switch=false, got %v", alignedCfg["antigravity_launch_on_switch"])
	}
	if alignedCfg["antigravity_app_path"] != fakeApp {
		t.Fatalf("expected WS fallback to set antigravity_app_path=%q, got %v", fakeApp, alignedCfg["antigravity_app_path"])
	}
	if _, lErr := os.Lstat(filepath.Join(macOSDir, "Electron")); !os.IsNotExist(lErr) {
		t.Fatalf("expected WS fallback not to create Electron symlink inside app bundle, got err=%v", lErr)
	}

	// Test failure with rollback verification
	legacyPath := filepath.Join(cockpitDir, "antigravity_legacy_instances.json")
	_ = os.WriteFile(legacyPath, []byte(`{
		"instances": [],
		"defaultSettings": {
			"bindAccountId": "original-id"
		}
	}`), 0644)

	err = SwitchAccount("invalid-id")
	if err == nil || err.Error() != "ACCOUNT_NOT_FOUND" {
		t.Fatalf("expected ACCOUNT_NOT_FOUND, got: %v", err)
	}

	// Verify legacy instance bindAccountId was rolled back to original-id
	if got := getLegacyBindAccount(); got != "original-id" {
		t.Fatalf("expected rollback to original-id, got %q", got)
	}
}

func TestSwitchAccount_DirectNativeSwitch(t *testing.T) {
	origQuit := quitAntigravityBeforeSwitch
	quitCalled := 0
	quitAntigravityBeforeSwitch = func() error {
		quitCalled++
		return nil
	}
	t.Cleanup(func() { quitAntigravityBeforeSwitch = origQuit })

	origApply := applyLanguageServerOAuth
	applyCalled := 0
	var appliedID string
	applyLanguageServerOAuth = func(id string) error {
		applyCalled++
		appliedID = id
		return nil
	}
	t.Cleanup(func() { applyLanguageServerOAuth = origApply })

	tmpDir := t.TempDir()
	cockpitDir := filepath.Join(tmpDir, ".antigravity_cockpit")
	_ = os.MkdirAll(cockpitDir, 0755)

	t.Setenv("HOME", tmpDir)
	t.Setenv("USERPROFILE", tmpDir)
	t.Setenv("APPDATA", filepath.Join(tmpDir, "AppData", "Roaming"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(tmpDir, ".config"))
	t.Setenv("COCKPIT_DATA_DIR", cockpitDir)
	t.Setenv("COCKPIT_TOOLS_DATA_DIR", cockpitDir)

	// Seed config.json with antigravity_launch_on_switch=true and guard config-alignment seams:
	// direct native switch must not rewrite Cockpit Tools config or inspect/restart Cockpit Tools.
	configPath := filepath.Join(cockpitDir, "config.json")
	if err := os.WriteFile(configPath, []byte(`{"antigravity_launch_on_switch":true}`), 0644); err != nil {
		t.Fatal(err)
	}
	origDetect := detectAntigravityAppPathFn
	detectAntigravityAppPathFn = func() string {
		t.Fatal("direct native switch must not invoke EnsureCockpitAntigravityConfig / DetectAntigravityAppPath")
		return ""
	}
	t.Cleanup(func() { detectAntigravityAppPathFn = origDetect })

	origChecker := cockpitProcessChecker
	cockpitProcessChecker = func() bool {
		t.Fatal("direct native switch must not inspect or restart Cockpit Tools")
		return false
	}
	t.Cleanup(func() { cockpitProcessChecker = origChecker })

	// Setup AES key
	rawKey := make([]byte, 32)
	for i := range rawKey {
		rawKey[i] = byte(i + 1)
	}
	_ = os.WriteFile(filepath.Join(cockpitDir, storageKeyFile), []byte(base64.StdEncoding.EncodeToString(rawKey)), 0600)

	// Setup accounts.json
	idx := accountsIndex{
		CurrentAccountID: "acc-old",
		Accounts: []struct {
			ID    string `json:"id"`
			Email string `json:"email"`
			Name  string `json:"name"`
		}{
			{ID: "acc-old", Email: "old@example.com", Name: "Old User"},
			{ID: "acc-native-1", Email: "native@example.com", Name: "Native User"},
		},
	}
	idxBytes, _ := json.Marshal(idx)
	_ = os.WriteFile(filepath.Join(cockpitDir, "accounts.json"), idxBytes, 0644)

	// Save target account details in encrypted format
	targetAcc := &CockpitAccountDetail{
		ID:        "acc-native-1",
		Email:     "native@example.com",
		CreatedAt: 1791000000,
		Token: CockpitTokenData{
			AccessToken:     "ya29.native-access",
			RefreshToken:    "1//native-refresh",
			ExpiryTimestamp: 9999999999, // Fresh
		},
	}
	if err := SaveAccountDetail(targetAcc); err != nil {
		t.Fatalf("SaveAccountDetail failed: %v", err)
	}

	// NO server.json or mock WS server created! Direct native switch must work completely offline.
	if err := SwitchAccount("native@example.com"); err != nil {
		t.Fatalf("SwitchAccount failed on direct native path: %v", err)
	}

	if quitCalled != 1 {
		t.Fatalf("expected quitAntigravityBeforeSwitch to be called once, got %d", quitCalled)
	}
	if applyCalled != 1 || appliedID != "acc-native-1" {
		t.Fatalf("expected applyLanguageServerOAuth to be called for acc-native-1, got count=%d id=%q", applyCalled, appliedID)
	}

	// Verify local state was synchronized
	var curDoc struct {
		Email string `json:"email"`
	}
	curBytes, err := os.ReadFile(filepath.Join(cockpitDir, "current_account.json"))
	if err != nil {
		t.Fatalf("current_account.json not written: %v", err)
	}
	_ = json.Unmarshal(curBytes, &curDoc)
	if curDoc.Email != "native@example.com" {
		t.Fatalf("current_account.json email mismatch: got %q", curDoc.Email)
	}

	// Verify accounts.json was updated
	updatedAccBytes, _ := os.ReadFile(filepath.Join(cockpitDir, "accounts.json"))
	var updatedIdx accountsIndex
	_ = json.Unmarshal(updatedAccBytes, &updatedIdx)
	if updatedIdx.CurrentAccountID != "acc-native-1" {
		t.Fatalf("accounts.json current_account_id mismatch: got %q", updatedIdx.CurrentAccountID)
	}

	// Verify legacy bind account was updated
	if got := getLegacyBindAccount(); got != "acc-native-1" {
		t.Fatalf("legacy bind account mismatch: got %q", got)
	}

	// Verify Cockpit config.json was left untouched by direct native switch
	cfgBytes, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatalf("read config.json: %v", err)
	}
	var cfgDoc map[string]any
	if err := json.Unmarshal(cfgBytes, &cfgDoc); err != nil {
		t.Fatalf("unmarshal config.json: %v", err)
	}
	if val, ok := cfgDoc["antigravity_launch_on_switch"].(bool); !ok || !val {
		t.Fatalf("expected direct native switch not to rewrite config.json, got %v", cfgDoc["antigravity_launch_on_switch"])
	}
	if _, err := os.Stat(configPath + ".bak"); !os.IsNotExist(err) {
		t.Fatalf("expected no config.json.bak on direct native switch, got err=%v", err)
	}
}

func TestFetchAccountOAuth_VerifiesRequestID(t *testing.T) {
	InvalidatePortCache()
	upgrader := websocket.Upgrader{}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()

		_, msg, err := conn.ReadMessage()
		if err != nil {
			return
		}
		var req wsMessage
		_ = json.Unmarshal(msg, &req)
		var rp struct {
			RequestID string `json:"request_id"`
		}
		_ = json.Unmarshal(req.Payload, &rp)

		// First send a spoofed response with wrong request_id -> must be ignored!
		_ = conn.WriteJSON(map[string]any{
			"type": "response.accounts_with_tokens",
			"payload": map[string]any{
				"request_id": "wrong-request-id",
				"accounts": []map[string]any{
					{"id": "target-acc", "email": "spoofed@example.com", "access_token": "ya29.spoof", "refresh_token": "1//spoof"},
				},
			},
		})
		// Then send the matching request_id response
		_ = conn.WriteJSON(map[string]any{
			"type": "response.accounts_with_tokens",
			"payload": map[string]any{
				"request_id": rp.RequestID,
				"accounts": []map[string]any{
					{"id": "target-acc", "email": "real@example.com", "access_token": "ya29.real", "refresh_token": "1//real"},
				},
			},
		})
	}))
	defer s.Close()

	u, _ := url.Parse(s.URL)
	port, _ := strconv.Atoi(u.Port())

	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)
	t.Setenv("USERPROFILE", tmpDir)
	t.Setenv("COCKPIT_DATA_DIR", tmpDir)

	info := CockpitServerInfo{WsPort: port, PID: os.Getpid(), AuthToken: "tok"}
	raw, _ := json.Marshal(info)
	_ = os.WriteFile(filepath.Join(tmpDir, "server.json"), raw, 0600)

	tok, err := fetchAccountOAuth("target-acc")
	if err != nil {
		t.Fatalf("fetchAccountOAuth failed: %v", err)
	}
	if tok.Email != "real@example.com" || tok.AccessToken != "ya29.real" {
		t.Fatalf("expected matching request_id token (real@example.com), got %+v", tok)
	}
	if !tok.AuthMetadataIncomplete {
		t.Fatalf("expected AuthMetadataIncomplete=true for minimal Cockpit WS token payload, got %+v", tok)
	}
}

func TestSwitchAccount_DirectNativeSwitchWithCockpitStringGrantedScopes(t *testing.T) {
	origQuit := quitAntigravityBeforeSwitch
	quitAntigravityBeforeSwitch = func() error { return nil }
	t.Cleanup(func() { quitAntigravityBeforeSwitch = origQuit })

	origApply := applyLanguageServerOAuth
	var appliedID string
	applyLanguageServerOAuth = func(id string) error {
		appliedID = id
		return nil
	}
	t.Cleanup(func() { applyLanguageServerOAuth = origApply })

	tmpDir := t.TempDir()
	cockpitDir := filepath.Join(tmpDir, ".antigravity_cockpit")
	if err := os.MkdirAll(filepath.Join(cockpitDir, "accounts"), 0o700); err != nil {
		t.Fatal(err)
	}

	t.Setenv("HOME", tmpDir)
	t.Setenv("USERPROFILE", tmpDir)
	t.Setenv("APPDATA", filepath.Join(tmpDir, "AppData", "Roaming"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(tmpDir, ".config"))
	t.Setenv("COCKPIT_DATA_DIR", cockpitDir)
	t.Setenv("COCKPIT_TOOLS_DATA_DIR", cockpitDir)

	rawKey := make([]byte, 32)
	for i := range rawKey {
		rawKey[i] = byte(i + 7)
	}
	_ = os.WriteFile(filepath.Join(cockpitDir, storageKeyFile), []byte(base64.StdEncoding.EncodeToString(rawKey)), 0o600)

	// Write a Cockpit Tools v1.6 account file whose token.granted_scopes is a space-delimited string.
	accID := "antigravity_fb74798e739e5979cef685d79eb0e7cd"
	idx := accountsIndex{
		CurrentAccountID: "antigravity_01ae182fc39a7d5768cd84f09b0d237a",
		Accounts: []struct {
			ID    string `json:"id"`
			Email string `json:"email"`
			Name  string `json:"name"`
		}{
			{ID: accID, Email: "j.unified@gmail.com", Name: "J"},
		},
	}
	idxBytes, _ := json.Marshal(idx)
	_ = os.WriteFile(filepath.Join(cockpitDir, "accounts.json"), idxBytes, 0o644)

	seed := `{
  "id": "antigravity_fb74798e739e5979cef685d79eb0e7cd",
  "email": "j.unified@gmail.com",
  "disabled": false,
  "created_at": 1790000000,
  "last_used": 1798000000,
  "token": {
    "access_token": "ya29.unified-direct",
    "refresh_token": "1//unified-direct",
    "expiry_timestamp": 9999999999,
    "oauth_client_key": "antigravity_unified",
    "granted_scopes": "openid https://www.googleapis.com/auth/flexible-api"
  }
}`
	if err := os.WriteFile(filepath.Join(cockpitDir, "accounts", accID+".json"), []byte(seed), 0o600); err != nil {
		t.Fatal(err)
	}

	// No Cockpit WS server exists; direct native switch must succeed without falling back to WS.
	if err := SwitchAccount(accID); err != nil {
		t.Fatalf("SwitchAccount direct path failed for string granted_scopes: %v", err)
	}
	if appliedID != accID {
		t.Fatalf("appliedID = %q, want %q", appliedID, accID)
	}

	// fetchAccountOAuth must also succeed directly from disk with Unified=true and complete metadata.
	tok, err := fetchAccountOAuth(accID)
	if err != nil {
		t.Fatalf("fetchAccountOAuth direct path failed: %v", err)
	}
	if !tok.Unified || tok.AuthMetadataIncomplete || tok.Scope != "openid https://www.googleapis.com/auth/flexible-api" {
		t.Fatalf("unexpected direct fetchAccountOAuth result: %+v", tok)
	}
}
