package cockpit

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type fakePowerToolsVault struct {
	supported bool
	active    []byte
	saved     map[string][]byte
	readErr   error
	writeErr  error
	savedOps  []string
}

func (f *fakePowerToolsVault) Supported() bool { return f.supported }
func (f *fakePowerToolsVault) ReadActive() ([]byte, bool, error) {
	if f.readErr != nil {
		return nil, false, f.readErr
	}
	if len(f.active) == 0 {
		return nil, false, nil
	}
	cp := append([]byte(nil), f.active...)
	return cp, true, nil
}
func (f *fakePowerToolsVault) WriteActive(data []byte) error {
	if f.writeErr != nil {
		return f.writeErr
	}
	f.active = append([]byte(nil), data...)
	return nil
}
func (f *fakePowerToolsVault) ReadSaved(accountID string) ([]byte, bool, error) {
	if f.readErr != nil {
		return nil, false, f.readErr
	}
	b, ok := f.saved[accountID]
	if !ok || len(b) == 0 {
		return nil, false, nil
	}
	return append([]byte(nil), b...), true, nil
}
func (f *fakePowerToolsVault) WriteSaved(accountID string, data []byte) error {
	if f.writeErr != nil {
		return f.writeErr
	}
	if f.saved == nil {
		f.saved = make(map[string][]byte)
	}
	f.saved[accountID] = append([]byte(nil), data...)
	f.savedOps = append(f.savedOps, accountID)
	return nil
}

func makeTestGoKeyringBlob(t *testing.T, email, accessToken, refreshToken, jwtEmail string) []byte {
	t.Helper()
	var idTok string
	if jwtEmail != "" {
		hdr := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"RS256"}`))
		pay := base64.RawURLEncoding.EncodeToString([]byte(`{"email":"` + jwtEmail + `","exp":2000000000}`))
		idTok = hdr + "." + pay + ".sig"
	}
	env := map[string]any{
		"auth_method": "consumer",
		"token": map[string]any{
			"access_token":  accessToken,
			"token_type":    "Bearer",
			"refresh_token": refreshToken,
			"expiry":        "2033-05-18T03:33:20Z",
			"expires_in":    3500,
		},
	}
	if email != "" {
		env["id_token_email"] = email
	}
	if idTok != "" {
		env["id_token"] = idTok
	}
	raw, err := json.Marshal(env)
	if err != nil {
		t.Fatal(err)
	}
	return []byte(powerToolsGoKeyringPrefix + base64.StdEncoding.EncodeToString(raw))
}

func setupIsolatedBackendEnv(t *testing.T) (tmpDir, cockpitDir, ptDir string) {
	t.Helper()
	tmpDir = t.TempDir()
	cockpitDir = filepath.Join(tmpDir, ".cockpit_tools")
	ptDir = filepath.Join(tmpDir, ".gemini", "antigravity", "plugin_data", "agy-powertools")

	t.Setenv("HOME", tmpDir)
	t.Setenv("USERPROFILE", tmpDir)
	t.Setenv("APPDATA", filepath.Join(tmpDir, "AppData", "Roaming"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(tmpDir, ".config"))
	t.Setenv("COCKPIT_TOOLS_DATA_DIR", cockpitDir)
	t.Setenv("COCKPIT_DATA_DIR", cockpitDir)
	t.Setenv("AGY_POWERTOOLS_DATA_DIR", ptDir)
	t.Setenv("MGY_ACCOUNT_BACKEND", "")
	t.Setenv("MULTIGRAVITY_ACCOUNT_BACKEND", "")
	t.Setenv("MGY_STRICT_DATA_DIR", "")
	t.Setenv("MGY_ANTIGRAVITY_DATA_DIR", "")
	t.Setenv("MULTIGRAVITY_ANTIGRAVITY_DATA_DIR", "")
	InvalidateQuotaCache()
	ResetQuotaEstimateCaches()
	t.Cleanup(func() {
		ResetQuotaEstimateCaches()
		InvalidateQuotaCache()
	})
	return tmpDir, cockpitDir, ptDir
}

func seedCockpitAccountsFile(t *testing.T, cockpitDir string) {
	t.Helper()
	if err := os.MkdirAll(cockpitDir, 0o700); err != nil {
		t.Fatal(err)
	}
	raw := `{"current_account_id":"ck-1","accounts":[{"id":"ck-1","email":"cockpit@example.com","name":"Cockpit One"}]}`
	if err := os.WriteFile(filepath.Join(cockpitDir, "accounts.json"), []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
}

func seedPowerToolsAccountsFile(t *testing.T, ptDir string, content string) {
	t.Helper()
	if err := os.MkdirAll(ptDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ptDir, "accounts.json"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestBackendSelection_FixedCockpitPriorityAndEnvOverride(t *testing.T) {
	_, cockpitDir, ptDir := setupIsolatedBackendEnv(t)

	// 1. Neither installed
	if IsCockpitInstalled() || ActiveAccountBackend() != nil {
		t.Fatal("expected no backend when neither Cockpit nor Power Tools is installed")
	}
	resp, err := BuildQuotaResponse(nil, "")
	if err != nil || resp.CockpitInstalled || resp.CockpitHint != CockpitInstallHint {
		t.Fatalf("unexpected empty BuildQuotaResponse: %+v err=%v", resp, err)
	}

	// 2. Only Power Tools installed -> auto detects Power Tools
	seedPowerToolsAccountsFile(t, ptDir, `{
		"version": 2,
		"activeId": "acct-pt1",
		"accounts": [
			{"id": "acct-pt1", "email": "pt1@example.com", "name": "PT One", "tier": {"id": "g1-ultra-tier", "name": "Ultra"}, "hasCredential": true}
		]
	}`)
	InvalidateQuotaCache()
	if ActiveAccountBackendKind() != BackendPowerTools || !IsCockpitInstalled() {
		t.Fatalf("expected auto to pick Power Tools when Cockpit absent, got %q installed=%v", ActiveAccountBackendKind(), IsCockpitInstalled())
	}

	// 3. Explicit MGY_ACCOUNT_BACKEND=cockpit when Cockpit is missing -> strictly nil (no fallback to Power Tools)
	t.Setenv("MGY_ACCOUNT_BACKEND", "cockpit")
	if ActiveAccountBackend() != nil || IsCockpitInstalled() {
		t.Fatal("expected MGY_ACCOUNT_BACKEND=cockpit not to fall back to Power Tools")
	}

	// 4. Both installed + auto -> fixed priority Cockpit > Power Tools
	t.Setenv("MGY_ACCOUNT_BACKEND", "")
	seedCockpitAccountsFile(t, cockpitDir)
	InvalidateQuotaCache()
	if ActiveAccountBackendKind() != BackendCockpit {
		t.Fatalf("expected fixed Cockpit > Power Tools priority in auto mode, got %q", ActiveAccountBackendKind())
	}

	// 5. Both installed + MGY_ACCOUNT_BACKEND=powertools -> switches cleanly to Power Tools
	t.Setenv("MGY_ACCOUNT_BACKEND", "powertools")
	if ActiveAccountBackendKind() != BackendPowerTools {
		t.Fatalf("expected MGY_ACCOUNT_BACKEND=powertools to select Power Tools, got %q", ActiveAccountBackendKind())
	}
	// EnsureCockpitAntigravityConfig must not mutate Cockpit config.json when Power Tools is active.
	cockpitCfgPath := filepath.Join(cockpitDir, "config.json")
	origCfg := `{"antigravity_launch_on_switch":true}`
	if err := os.WriteFile(cockpitCfgPath, []byte(origCfg), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := EnsureCockpitAntigravityConfig(); err != nil {
		t.Fatalf("EnsureCockpitAntigravityConfig err: %v", err)
	}
	gotCfg, _ := os.ReadFile(cockpitCfgPath)
	if string(gotCfg) != origCfg {
		t.Fatalf("expected Cockpit config.json untouched under Power Tools mode, got %q", string(gotCfg))
	}

	// 6. Explicit MGY_ACCOUNT_BACKEND=powertools when Power Tools missing -> strictly nil + PowerToolsInstallHint
	_ = os.Remove(filepath.Join(ptDir, "accounts.json"))
	InvalidateQuotaCache()
	if ActiveAccountBackend() != nil || IsCockpitInstalled() {
		t.Fatal("expected MGY_ACCOUNT_BACKEND=powertools not to fall back to Cockpit")
	}
	resp, err = BuildQuotaResponse(nil, "")
	if err != nil || resp.CockpitInstalled || resp.CockpitHint != PowerToolsInstallHint {
		t.Fatalf("expected PowerToolsInstallHint, got resp=%+v err=%v", resp, err)
	}

	// 7. Strict profile isolation hides Power Tools backups and blocks switching even when MGY_ACCOUNT_BACKEND=powertools
	seedPowerToolsAccountsFile(t, ptDir, `{"version":2,"activeId":"acct-pt1","accounts":[{"id":"acct-pt1","email":"pt1@example.com"},{"id":"acct-pt2","email":"pt2@example.com"}]}`)
	t.Setenv("MGY_STRICT_DATA_DIR", "1")
	InvalidateQuotaCache()
	strictResp, strictErr := BuildQuotaResponse(nil, "")
	if strictErr != nil || strictResp.CockpitInstalled || !strictResp.ProfileIsolated || len(strictResp.Accounts) != 0 {
		t.Fatalf("expected strict profile isolation to hide Power Tools backups, got resp=%+v err=%v", strictResp, strictErr)
	}
	if _, out := RefreshBackupQuotas(RefreshModeManual, ""); out.Status != RefreshStatusNoBackups {
		t.Fatalf("expected RefreshBackupQuotas in strict mode = no_backups, got %+v", out)
	}
	if err := SwitchAccount("acct-pt2"); !errors.Is(err, ErrSwitchProfileIsolated) {
		t.Fatalf("SwitchAccount in strict mode err = %v, want ErrSwitchProfileIsolated", err)
	}
}

func TestPowerToolsStore_QuotasLocalResetAndSymlinkRejection(t *testing.T) {
	tmpDir, _, ptDir := setupIsolatedBackendEnv(t)
	t.Setenv("MGY_ACCOUNT_BACKEND", "powertools")

	fixedNow := time.Date(2026, 12, 16, 14, 0, 0, 0, time.UTC)
	origNow := cockpitNowFunc
	cockpitNowFunc = func() time.Time { return fixedNow }
	t.Cleanup(func() { cockpitNowFunc = origNow })

	syncedBeforeReset := fixedNow.Add(-2 * time.Hour).UnixMilli()
	expiredReset := fixedNow.Add(-10 * time.Minute).UnixMilli()
	futureReset := fixedNow.Add(3 * time.Hour).UnixMilli()

	doc := map[string]any{
		"version":  2,
		"activeId": "acct-cur",
		"accounts": []any{
			map[string]any{
				"id": "preview-demo", "email": "preview@example.com", "source": "preview",
			},
			map[string]any{
				"id": "acct-cur", "email": "cur@example.com", "name": "Cur Name", "alias": "主力号",
				"tier":              map[string]any{"id": "g1-pro-tier", "name": "Pro"},
				"syncedAtMs":        syncedBeforeReset,
				"quotaObservedAtMs": syncedBeforeReset,
				"groups": []any{
					map[string]any{
						"displayName": "Gemini",
						"buckets": []any{
							map[string]any{"bucketId": "gemini-5h", "window": "5h", "remainingFraction": 0.4, "resetTimeMs": futureReset},
							map[string]any{"bucketId": "gemini-weekly", "window": "weekly", "remainingFraction": 0.8, "resetTimeMs": futureReset},
						},
					},
					map[string]any{
						"displayName": "Claude / GPT",
						"buckets": []any{
							map[string]any{"bucketId": "3p-5h", "window": "5h", "remainingFraction": 0.6, "resetTimeMs": futureReset},
							map[string]any{"bucketId": "3p-weekly", "window": "weekly", "remainingFraction": 0.9, "resetTimeMs": futureReset},
						},
					},
				},
			},
			map[string]any{
				"id": "acct-free", "email": "free@example.com", "name": "Free User",
				"tier":       map[string]any{"id": "free-tier", "name": "Free"},
				"syncedAtMs": syncedBeforeReset,
				"groups": []any{
					map[string]any{
						"displayName": "Gemini",
						"buckets": []any{
							map[string]any{"bucketId": "gemini-weekly", "window": "weekly", "remainingFraction": 0.2, "resetTimeMs": expiredReset},
						},
					},
				},
			},
			map[string]any{
				"id": "acct-ultra", "email": "ultra@example.com", "name": "Ultra User",
				"tier":       map[string]any{"id": "", "name": "", "multiplier": 20},
				"syncedAtMs": syncedBeforeReset,
				"groups": []any{
					map[string]any{
						"displayName": "Gemini",
						"buckets": []any{
							map[string]any{"bucketId": "gemini-5h", "window": "5h", "remainingFraction": 0.25, "resetTimeMs": expiredReset},
						},
					},
				},
			},
			map[string]any{"id": "acct-disabled", "email": "dis@example.com", "disabled": true},
			map[string]any{"id": "acct-quarantined", "email": "quar@example.com", "quarantined": true},
			map[string]any{"id": "acct-nocred", "email": "nocred@example.com", "hasCredential": false},
		},
	}
	raw, _ := json.Marshal(doc)
	seedPowerToolsAccountsFile(t, ptDir, string(raw))

	liveRem := 0.77
	liveAcc := &AccountQuota{
		ID:               "live:cur@example.com",
		Email:            "cur@example.com",
		Name:             "Cur Live",
		SubscriptionTier: "PRO",
		IsCurrent:        true,
		Gemini5h:         makeMetric(&liveRem, fixedNow.Add(2*time.Hour).UTC().Format(time.RFC3339)),
		UpdatedAt:        fixedNow.UnixMilli(),
	}
	resp, err := BuildQuotaResponse(liveAcc, "cur@example.com")
	if err != nil {
		t.Fatalf("BuildQuotaResponse failed: %v", err)
	}
	if resp.Source != "powertools" || !resp.CockpitInstalled {
		t.Fatalf("got source=%q installed=%v, want powertools/true", resp.Source, resp.CockpitInstalled)
	}
	// Expect 3 accounts: current (acct-cur), then ULTRA (acct-ultra), then FREE (acct-free).
	// Preview, disabled, quarantined, and hasCredential=false must be excluded.
	if len(resp.Accounts) != 3 {
		t.Fatalf("accounts len = %d, want 3: %+v", len(resp.Accounts), resp.Accounts)
	}
	if resp.Accounts[0].ID != "acct-cur" || resp.Accounts[0].Name != "主力号" || !resp.Accounts[0].IsCurrent {
		t.Fatalf("first account = %+v, want acct-cur/主力号", resp.Accounts[0])
	}
	// Live overlay applied to active account
	if resp.Accounts[0].Gemini5h == nil || resp.Accounts[0].Gemini5h.RemainingPercent != 77.0 {
		t.Fatalf("expected live overlay 77%% on current gemini_5h, got %+v", resp.Accounts[0].Gemini5h)
	}
	// ULTRA backup sorted before FREE backup, and expired 5h bucket replenished to 100%
	if resp.Accounts[1].ID != "acct-ultra" || resp.Accounts[1].SubscriptionTier != "ULTRA" {
		t.Fatalf("second account = %+v, want acct-ultra/ULTRA", resp.Accounts[1])
	}
	if resp.Accounts[1].Gemini5h == nil || resp.Accounts[1].Gemini5h.RemainingPercent != 100.0 {
		t.Fatalf("expected expired backup gemini_5h replenished to 100%%, got %+v", resp.Accounts[1].Gemini5h)
	}
	// FREE backup has nil 5h buckets and replenished weekly bucket
	if resp.Accounts[2].ID != "acct-free" || resp.Accounts[2].Gemini5h != nil || resp.Accounts[2].Claude5h != nil {
		t.Fatalf("third account = %+v, want acct-free with nil 5h buckets", resp.Accounts[2])
	}
	if resp.Accounts[2].GeminiWeekly == nil || resp.Accounts[2].GeminiWeekly.RemainingPercent != 100.0 {
		t.Fatalf("expected expired free gemini_weekly replenished to 100%%, got %+v", resp.Accounts[2].GeminiWeekly)
	}

	// RefreshBackupQuotas returns refreshed without network calls
	refreshed, outcome := RefreshBackupQuotas(RefreshModeManual, "cur@example.com")
	if outcome.Err != nil || outcome.Status != RefreshStatusRefreshed || refreshed == nil || len(refreshed.Accounts) != 3 {
		t.Fatalf("RefreshBackupQuotas = (%+v, %+v)", refreshed, outcome)
	}

	// Symlink accounts.json must be rejected fail-closed
	realTarget := filepath.Join(tmpDir, "real_accounts.json")
	_ = os.WriteFile(realTarget, raw, 0o600)
	_ = os.Remove(filepath.Join(ptDir, "accounts.json"))
	if err := os.Symlink(realTarget, filepath.Join(ptDir, "accounts.json")); err == nil {
		InvalidateQuotaCache()
		if isPowerToolsInstalled() {
			t.Fatal("expected symlink accounts.json to be rejected")
		}
	}
}

func TestPowerToolsCredentialMeta_AndConflictDetection(t *testing.T) {
	blob := makeTestGoKeyringBlob(t, "Alice@Example.com", "ya29.access1", "1//refresh1", "alice@example.com")
	meta := extractPowerToolsCredentialMeta(blob)
	if meta.EmailConflict || meta.Email != "alice@example.com" {
		t.Fatalf("unexpected meta: %+v", meta)
	}
	if len(meta.Hash) != 12 || meta.Hash != strings.ToUpper(meta.Hash) {
		t.Fatalf("unexpected short hash: %q", meta.Hash)
	}
	if len(meta.RefreshHash) != 12 || meta.RefreshHash != strings.ToLower(meta.RefreshHash) {
		t.Fatalf("unexpected refresh hash: %q", meta.RefreshHash)
	}
	if meta.OAuth == nil || meta.OAuth.AccessToken != "ya29.access1" || meta.OAuth.RefreshToken != "1//refresh1" {
		t.Fatalf("unexpected oauth: %+v", meta.OAuth)
	}

	// Mismatched id_token_email vs JWT email must flag EmailConflict
	badBlob := makeTestGoKeyringBlob(t, "alice@example.com", "ya29.access1", "1//refresh1", "bob@example.com")
	badMeta := extractPowerToolsCredentialMeta(badBlob)
	if !badMeta.EmailConflict || badMeta.Email != "" {
		t.Fatalf("expected EmailConflict, got %+v", badMeta)
	}
}

func TestSwitchAccountViaPowerTools_SuccessBackupAndGuards(t *testing.T) {
	tmpDir, _, ptDir := setupIsolatedBackendEnv(t)
	t.Setenv("MGY_ACCOUNT_BACKEND", "powertools")

	origQuit := quitAntigravityBeforeSwitch
	origLaunch := launchAntigravityFn
	origWait := waitLiveUserEmailFn
	origDelay := relaunchSettleDelay
	origVaultFactory := powerToolsVaultFactory
	t.Cleanup(func() {
		quitAntigravityBeforeSwitch = origQuit
		launchAntigravityFn = origLaunch
		waitLiveUserEmailFn = origWait
		relaunchSettleDelay = origDelay
		powerToolsVaultFactory = origVaultFactory
	})

	relaunchSettleDelay = 0
	quitCalls := 0
	launchCalls := 0
	liveEmailReturn := "bob@example.com"
	quitAntigravityBeforeSwitch = func() error { quitCalls++; return nil }
	launchAntigravityFn = func() error { launchCalls++; return nil }
	waitLiveUserEmailFn = func(time.Duration) (string, error) { return liveEmailReturn, nil }

	aliceOldBlob := makeTestGoKeyringBlob(t, "alice@example.com", "ya29.alice-old", "1//alice-ref-old", "alice@example.com")
	aliceRotatedBlob := makeTestGoKeyringBlob(t, "alice@example.com", "ya29.alice-new", "1//alice-ref-new", "alice@example.com")
	bobBlob := makeTestGoKeyringBlob(t, "bob@example.com", "ya29.bob", "1//bob-ref", "bob@example.com")
	bobHash := powerToolsShortHash(bobBlob)
	bobRefHash := powerToolsRefreshHash("1//bob-ref")

	vault := &fakePowerToolsVault{
		supported: true,
		active:    aliceRotatedBlob,
		saved: map[string][]byte{
			"acct-alice": aliceOldBlob,
			"acct-bob":   bobBlob,
		},
	}
	powerToolsVaultFactory = func() powerToolsVault { return vault }

	// Seed app_storage.json to verify onboarding sync
	appDir := antigravityUserDataDirs()[0]
	_ = os.MkdirAll(appDir, 0o700)
	appStoragePath := filepath.Join(appDir, "app_storage.json")
	_ = os.WriteFile(appStoragePath, []byte(`{"agy.onboarding.lastLoginUsername":"alice@example.com","agy.onboarding.lastLoginIsGcpTos":"false"}`), 0o600)

	// Seed accounts.json with unknown extra fields that must be preserved on write-back
	accountsDoc := map[string]any{
		"version":            2,
		"activeId":           "acct-alice",
		"lastAutoSwitchAtMs": 1700000000000,
		"pendingSwitch":      nil,
		"accounts": []any{
			map[string]any{
				"id": "acct-alice", "email": "alice@example.com", "name": "Alice", "note": "keep-me",
				"credHash": powerToolsShortHash(aliceOldBlob), "refreshHash": powerToolsRefreshHash("1//alice-ref-old"),
				"hasCredential": true,
			},
			map[string]any{
				"id": "acct-bob", "email": "bob@example.com", "name": "Bob", "tags": []string{"work"},
				"credHash": bobHash, "refreshHash": bobRefHash, "isGcpTos": true,
				"hasCredential": true,
			},
			map[string]any{
				"id": "acct-dis", "email": "dis@example.com", "disabled": true, "hasCredential": true,
			},
			map[string]any{
				"id": "acct-quar", "email": "quar@example.com", "quarantined": true, "hasCredential": true,
			},
		},
	}
	rawDoc, _ := json.MarshalIndent(accountsDoc, "", "  ")
	seedPowerToolsAccountsFile(t, ptDir, string(rawDoc))

	// Pre-flight guard tests must fail WITHOUT quitting Antigravity
	if err := SwitchAccount("acct-dis"); !errors.Is(err, ErrSwitchAccountDisabled) {
		t.Fatalf("disabled err = %v, want ErrSwitchAccountDisabled", err)
	}
	if err := SwitchAccount("acct-quar"); !errors.Is(err, ErrSwitchAccountQuarantined) {
		t.Fatalf("quarantined err = %v, want ErrSwitchAccountQuarantined", err)
	}
	if quitCalls != 0 {
		t.Fatalf("expected 0 quit calls on pre-flight rejection, got %d", quitCalls)
	}

	// Successful switch to acct-bob
	beforeEpoch := CurrentAccountEpoch()
	if err := SwitchAccount("acct-bob"); err != nil {
		t.Fatalf("SwitchAccount(acct-bob) failed: %v", err)
	}
	if quitCalls != 1 || launchCalls != 1 {
		t.Fatalf("quit=%d launch=%d, want 1/1", quitCalls, launchCalls)
	}
	if CurrentAccountEpoch() <= beforeEpoch {
		t.Fatal("expected AccountEpoch to advance")
	}
	// Active credential must now equal bobBlob
	if string(vault.active) != string(bobBlob) {
		t.Fatal("active credential was not restored to bobBlob")
	}
	// Outgoing rotated alice credential must have been backed up into acct-alice
	if string(vault.saved["acct-alice"]) != string(aliceRotatedBlob) {
		t.Fatal("expected outgoing rotated alice credential to be backed up")
	}
	// Verify jetski-standalone-oauth-token synced for CLI
	jetskiRaw, err := os.ReadFile(filepath.Join(tmpDir, ".gemini", "jetski-standalone-oauth-token"))
	if err != nil || !strings.Contains(string(jetskiRaw), "bob@example.com") {
		t.Fatalf("jetski oauth file not synced: err=%v body=%q", err, string(jetskiRaw))
	}
	// Verify app_storage.json onboarding updated with bob + isGcpTos=true
	asRaw, _ := os.ReadFile(appStoragePath)
	if !strings.Contains(string(asRaw), `"bob@example.com"`) || !strings.Contains(string(asRaw), `"true"`) {
		t.Fatalf("app_storage.json not updated: %s", string(asRaw))
	}
	// Verify accounts.json updated activeId & preserved unknown fields ("note", "tags", "lastAutoSwitchAtMs")
	updatedRaw, err := os.ReadFile(filepath.Join(ptDir, "accounts.json"))
	if err != nil {
		t.Fatal(err)
	}
	var updatedMap map[string]any
	if err := json.Unmarshal(updatedRaw, &updatedMap); err != nil {
		t.Fatal(err)
	}
	if updatedMap["activeId"] != "acct-bob" {
		t.Fatalf("activeId = %v, want acct-bob", updatedMap["activeId"])
	}
	if !strings.Contains(string(updatedRaw), `"keep-me"`) || !strings.Contains(string(updatedRaw), `"work"`) || !strings.Contains(string(updatedRaw), `1700000000000`) {
		t.Fatalf("accounts.json lost unknown fields:\n%s", string(updatedRaw))
	}
}

func TestSwitchAccountViaPowerTools_PendingSwitchAndChimeraGuards(t *testing.T) {
	_, _, ptDir := setupIsolatedBackendEnv(t)
	t.Setenv("MGY_ACCOUNT_BACKEND", "powertools")

	origQuit := quitAntigravityBeforeSwitch
	origVaultFactory := powerToolsVaultFactory
	t.Cleanup(func() {
		quitAntigravityBeforeSwitch = origQuit
		powerToolsVaultFactory = origVaultFactory
	})

	quitCalls := 0
	quitAntigravityBeforeSwitch = func() error { quitCalls++; return nil }

	bobBlob := makeTestGoKeyringBlob(t, "bob@example.com", "ya29.bob", "1//bob-ref", "bob@example.com")
	wrongEmailBlob := makeTestGoKeyringBlob(t, "evil@example.com", "ya29.evil", "1//evil-ref", "evil@example.com")
	vault := &fakePowerToolsVault{
		supported: true,
		saved: map[string][]byte{
			"acct-bob": wrongEmailBlob,
		},
	}
	powerToolsVaultFactory = func() powerToolsVault { return vault }

	// 1. Active pendingSwitch blocks switch without quitting IDE
	nowMs := time.Now().UnixMilli()
	pendingDoc, _ := json.Marshal(map[string]any{
		"version":  2,
		"activeId": "acct-alice",
		"pendingSwitch": map[string]any{
			"targetId":    "acct-bob",
			"targetEmail": "bob@example.com",
			"atMs":        nowMs,
			"switchId":    "11111111-2222-3333-4444-555555555555",
		},
		"accounts": []any{
			map[string]any{"id": "acct-alice", "email": "alice@example.com", "hasCredential": true},
			map[string]any{"id": "acct-bob", "email": "bob@example.com", "hasCredential": true},
		},
	})
	seedPowerToolsAccountsFile(t, ptDir, string(pendingDoc))
	if err := SwitchAccount("acct-bob"); !errors.Is(err, ErrSwitchPowerToolsPending) {
		t.Fatalf("pendingSwitch err = %v, want ErrSwitchPowerToolsPending", err)
	}
	if quitCalls != 0 {
		t.Fatalf("expected 0 quit calls while pendingSwitch active, got %d", quitCalls)
	}

	// 2. Failed relaunch-ack.json clears live pendingSwitch; then anti-chimera email mismatch blocks switch
	ackBytes := []byte(`{"switchId":"11111111-2222-3333-4444-555555555555","failedSwitchId":"11111111-2222-3333-4444-555555555555","ok":false}`)
	_ = os.WriteFile(filepath.Join(ptDir, powerToolsReceiptFileName), ackBytes, 0o600)
	if err := SwitchAccount("acct-bob"); !errors.Is(err, ErrSwitchOAuthUnavailable) {
		t.Fatalf("chimera mismatch err = %v, want ErrSwitchOAuthUnavailable", err)
	}
	if quitCalls != 0 {
		t.Fatalf("expected 0 quit calls on chimera mismatch, got %d", quitCalls)
	}

	// 3. Stored credHash mismatch also blocks before quitting IDE
	vault.saved["acct-bob"] = bobBlob
	hashMismatchDoc, _ := json.Marshal(map[string]any{
		"version":  2,
		"activeId": "acct-alice",
		"accounts": []any{
			map[string]any{"id": "acct-alice", "email": "alice@example.com", "hasCredential": true},
			map[string]any{"id": "acct-bob", "email": "bob@example.com", "credHash": "DEADBEEF0000", "hasCredential": true},
		},
	})
	seedPowerToolsAccountsFile(t, ptDir, string(hashMismatchDoc))
	if err := SwitchAccount("acct-bob"); !errors.Is(err, ErrSwitchOAuthUnavailable) {
		t.Fatalf("credHash mismatch err = %v, want ErrSwitchOAuthUnavailable", err)
	}
	if quitCalls != 0 {
		t.Fatalf("expected 0 quit calls on credHash mismatch, got %d", quitCalls)
	}
}

func makeTestUnifiedGoKeyringBlob(t *testing.T, email, accessToken, refreshToken string) []byte {
	t.Helper()
	hdr := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"RS256"}`))
	pay := base64.RawURLEncoding.EncodeToString([]byte(`{"email":"` + email + `","exp":2000000000}`))
	env := map[string]any{
		"auth_method":    "consumer",
		"unified":        true,
		"id_token_email": email,
		"id_token":       hdr + "." + pay + ".sig",
		"token": map[string]any{
			"access_token":  accessToken,
			"token_type":    "Bearer",
			"refresh_token": refreshToken,
			"expiry":        "2033-05-18T03:33:20Z",
			"expires_in":    3500,
		},
	}
	raw, err := json.Marshal(env)
	if err != nil {
		t.Fatal(err)
	}
	return []byte(powerToolsGoKeyringPrefix + base64.StdEncoding.EncodeToString(raw))
}

func TestPowerToolsCredentialMeta_DetectsUnifiedFlag(t *testing.T) {
	legacyBlob := makeTestGoKeyringBlob(t, "legacy@example.com", "ya29.legacy", "1//legacy", "legacy@example.com")
	if meta := extractPowerToolsCredentialMeta(legacyBlob); meta.Unified || (meta.OAuth != nil && meta.OAuth.Unified) {
		t.Fatalf("expected legacy blob Unified=false, got %+v", meta)
	}

	unifiedBlob := makeTestUnifiedGoKeyringBlob(t, "unified@example.com", "ya29.uni", "1//uni")
	meta := extractPowerToolsCredentialMeta(unifiedBlob)
	if !meta.Unified || meta.OAuth == nil || !meta.OAuth.Unified || meta.Email != "unified@example.com" {
		t.Fatalf("expected unified blob Unified=true, got %+v", meta)
	}
}

func TestOSPowerToolsVault_DualSlotWindowsRouting(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)
	t.Setenv("USERPROFILE", tmpDir)
	t.Setenv("MGY_PROFILE", "")
	t.Setenv("MULTIGRAVITY_PROFILE", "")
	t.Setenv("MGY_STRICT_DATA_DIR", "")
	t.Setenv("MULTIGRAVITY_STRICT_DATA_DIR", "")
	t.Setenv("MGY_ANTIGRAVITY_DATA_DIR", "")
	t.Setenv("MULTIGRAVITY_ANTIGRAVITY_DATA_DIR", "")
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", "")

	origRead := winCredReadFn
	origWrite := winCredWriteFn
	origDelete := winCredDeleteFn
	t.Cleanup(func() {
		winCredReadFn = origRead
		winCredWriteFn = origWrite
		winCredDeleteFn = origDelete
	})

	store := map[string][]byte{}
	winCredReadFn = func(target string) ([]byte, bool, error) {
		b, ok := store[target]
		if !ok {
			return nil, false, nil
		}
		return append([]byte(nil), b...), true, nil
	}
	winCredWriteFn = func(target, _ string, blob []byte) error {
		store[target] = append([]byte(nil), blob...)
		return nil
	}
	winCredDeleteFn = func(target string) error {
		delete(store, target)
		return nil
	}

	aliceUnified := makeTestUnifiedGoKeyringBlob(t, "alice@example.com", "ya29.alice-uni", "1//alice-uni")
	staleLegacy := makeTestGoKeyringBlob(t, "stale@example.com", "ya29.stale", "1//stale", "stale@example.com")
	bobLegacy := makeTestGoKeyringBlob(t, "bob@example.com", "ya29.bob", "1//bob", "bob@example.com")

	flagPath := filepath.Join(tmpDir, ".gemini", "antigravity-unified-session")
	if err := os.MkdirAll(filepath.Dir(flagPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(flagPath, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	store["gemini:antigravity-unified"] = aliceUnified
	store["gemini:antigravity"] = staleLegacy

	vault := osPowerToolsVault{goos: "windows"}

	// 1. With unified session flag present, ReadActive must read gemini:antigravity-unified.
	got, ok, err := vault.ReadActive()
	if err != nil || !ok || string(got) != string(aliceUnified) {
		t.Fatalf("ReadActive (unified active) = (%q, %v, %v), want aliceUnified", string(got), ok, err)
	}

	// 2. Writing a legacy blob must write gemini:antigravity, delete gemini:antigravity-unified, and remove the flag.
	if err := vault.WriteActive(bobLegacy); err != nil {
		t.Fatalf("WriteActive(bobLegacy) failed: %v", err)
	}
	if string(store["gemini:antigravity"]) != string(bobLegacy) {
		t.Fatal("expected gemini:antigravity to hold bobLegacy")
	}
	if _, exists := store["gemini:antigravity-unified"]; exists {
		t.Fatal("expected gemini:antigravity-unified to be deleted when writing legacy credential")
	}
	if _, err := os.Lstat(flagPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected unified flag file to be removed, stat err=%v", err)
	}
	got, ok, err = vault.ReadActive()
	if err != nil || !ok || string(got) != string(bobLegacy) {
		t.Fatalf("ReadActive after legacy write = (%q, %v, %v), want bobLegacy", string(got), ok, err)
	}

	// 3. Writing a unified blob must write gemini:antigravity-unified and recreate the unified session flag.
	if err := vault.WriteActive(aliceUnified); err != nil {
		t.Fatalf("WriteActive(aliceUnified) failed: %v", err)
	}
	if string(store["gemini:antigravity-unified"]) != string(aliceUnified) {
		t.Fatal("expected gemini:antigravity-unified to hold aliceUnified")
	}
	if _, err := os.Stat(flagPath); err != nil {
		t.Fatalf("expected unified flag file to be recreated, stat err=%v", err)
	}
	got, ok, err = vault.ReadActive()
	if err != nil || !ok || string(got) != string(aliceUnified) {
		t.Fatalf("ReadActive after unified write = (%q, %v, %v), want aliceUnified", string(got), ok, err)
	}
}

func TestSwitchAccountViaPowerTools_ClearsStaleUnifiedFlagOnLegacySwitch(t *testing.T) {
	tmpDir, _, ptDir := setupIsolatedBackendEnv(t)
	t.Setenv("MGY_ACCOUNT_BACKEND", "powertools")

	origQuit := quitAntigravityBeforeSwitch
	origLaunch := launchAntigravityFn
	origWait := waitLiveUserEmailFn
	origDelay := relaunchSettleDelay
	origVaultFactory := powerToolsVaultFactory
	t.Cleanup(func() {
		quitAntigravityBeforeSwitch = origQuit
		launchAntigravityFn = origLaunch
		waitLiveUserEmailFn = origWait
		relaunchSettleDelay = origDelay
		powerToolsVaultFactory = origVaultFactory
	})

	relaunchSettleDelay = 0
	quitAntigravityBeforeSwitch = func() error { return nil }
	launchAntigravityFn = func() error { return nil }
	waitLiveUserEmailFn = func(time.Duration) (string, error) { return "bob@example.com", nil }

	bobBlob := makeTestGoKeyringBlob(t, "bob@example.com", "ya29.bob", "1//bob-ref", "bob@example.com")
	vault := &fakePowerToolsVault{
		supported: true,
		saved: map[string][]byte{
			"acct-bob": bobBlob,
		},
	}
	powerToolsVaultFactory = func() powerToolsVault { return vault }

	accountsDoc := map[string]any{
		"version":  2,
		"activeId": "acct-alice",
		"accounts": []any{
			map[string]any{"id": "acct-alice", "email": "alice@example.com", "hasCredential": true},
			map[string]any{
				"id": "acct-bob", "email": "bob@example.com",
				"credHash": powerToolsShortHash(bobBlob), "refreshHash": powerToolsRefreshHash("1//bob-ref"),
				"hasCredential": true,
			},
		},
	}
	rawDoc, _ := json.Marshal(accountsDoc)
	seedPowerToolsAccountsFile(t, ptDir, string(rawDoc))

	flagPath := filepath.Join(tmpDir, ".gemini", "antigravity-unified-session")
	unifiedTokenPath := filepath.Join(tmpDir, ".gemini", "jetski-standalone-oauth-token-unified")
	_ = os.MkdirAll(filepath.Dir(flagPath), 0o700)
	_ = os.WriteFile(flagPath, nil, 0o600)
	_ = os.WriteFile(unifiedTokenPath, []byte(`{"unified":true}`), 0o600)

	if err := SwitchAccount("acct-bob"); err != nil {
		t.Fatalf("SwitchAccount(acct-bob) failed: %v", err)
	}
	if _, err := os.Lstat(flagPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected stale unified flag to be removed, stat err=%v", err)
	}
	if _, err := os.Lstat(unifiedTokenPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected stale unified token file to be removed, stat err=%v", err)
	}
}
