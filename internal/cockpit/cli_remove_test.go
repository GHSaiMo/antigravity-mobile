package cockpit

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"antigravity-mobile/internal/i18n"
)

func seedMockCockpitVault(t *testing.T, cockpitDir string) (vaultFile, keyFile, sqliteFile, configFile string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(cockpitDir, "accounts"), 0o700); err != nil {
		t.Fatal(err)
	}
	configFile = filepath.Join(cockpitDir, "config.json")
	cfgJSON := `{
  "ws_port": 19528,
  "report_enabled": true,
  "report_port": 18081,
  "report_token": "super-secret-token-1234567890",
  "auto_refresh_minutes": -1,
  "antigravity_launch_on_switch": false,
  "global_proxy_enabled": true,
  "global_proxy_url": "http://127.0.0.1:7890"
}
`
	if err := os.WriteFile(configFile, []byte(cfgJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cockpitDir, "accounts.json"), []byte(`{"current_account_id":"acc-1","accounts":[{"id":"acc-1","email":"primary@example.com"},{"id":"acc-2","email":"backup@example.com"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cockpitDir, "current_account.json"), []byte(`{"email":"primary@example.com"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cockpitDir, "server.json"), []byte(`{"ws_port":19531,"version":"1.5.0","pid":424242,"auth_token":"ws-tok"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	keyFile = filepath.Join(cockpitDir, "secure-account-storage.key")
	if err := os.WriteFile(keyFile, []byte("mock-aes-key-bytes-keep-intact"), 0o600); err != nil {
		t.Fatal(err)
	}
	vaultFile = filepath.Join(cockpitDir, "accounts", "acc-1.json")
	if err := os.WriteFile(vaultFile, []byte(`{"encrypted":"vault-must-survive"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	sqliteFile = filepath.Join(cockpitDir, "antigravity_accounts.sqlite")
	if err := os.WriteFile(sqliteFile, []byte("mock-multi-client-sqlite-codex-cursor-antigravity"), 0o600); err != nil {
		t.Fatal(err)
	}
	return vaultFile, keyFile, sqliteFile, configFile
}

func TestAccountBackendModeNonePlugsAllCockpitLeaks(t *testing.T) {
	home := t.TempDir()
	mgyDataDir := filepath.Join(home, ".multigravity")
	cockpitDir := filepath.Join(home, ".cockpit_tools")
	legacyDir := filepath.Join(home, ".antigravity_cockpit")
	seedMockCockpitVault(t, cockpitDir)

	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("MULTIGRAVITY_DATA_DIR", mgyDataDir)
	t.Setenv("MULTIGRAVITY_ENV", "")
	t.Setenv("COCKPIT_DATA_DIR", "")
	t.Setenv("COCKPIT_TOOLS_DATA_DIR", "")
	t.Setenv("MGY_STRICT_DATA_DIR", "")
	t.Setenv("MGY_ANTIGRAVITY_DATA_DIR", "")
	t.Setenv("MULTIGRAVITY_ACCOUNT_BACKEND", "")

	for _, rawVal := range []string{"none", "NONE", "off", "disabled", "disable", "false"} {
		t.Setenv("MGY_ACCOUNT_BACKEND", rawVal)
		if got := ConfiguredAccountBackendMode(); got != AccountBackendModeNone {
			t.Fatalf("ConfiguredAccountBackendMode(%q) = %q, want %q", rawVal, got, AccountBackendModeNone)
		}
		if !IsAccountBackendDisabled() {
			t.Fatalf("IsAccountBackendDisabled() = false for %q", rawVal)
		}
	}

	t.Setenv("MGY_ACCOUNT_BACKEND", "none")

	if ActiveAccountBackend() != nil {
		t.Fatalf("ActiveAccountBackend must be nil when MGY_ACCOUNT_BACKEND=none")
	}
	if IsCockpitInstalled() {
		t.Fatalf("IsCockpitInstalled must be false when MGY_ACCOUNT_BACKEND=none")
	}
	if name := ActiveAccountBackendDisplayName(); name != "" {
		t.Fatalf("ActiveAccountBackendDisplayName = %q, want empty", name)
	}
	if hint := AccountInstallHint(); hint != "" {
		t.Fatalf("AccountInstallHint = %q, want empty", hint)
	}

	// Leak 1: GetQuotas must not fall through to Cockpit storage.
	if _, err := GetQuotas("primary@example.com"); !errors.Is(err, ErrAccountBackendDisabled) {
		t.Fatalf("GetQuotas error = %v, want ErrAccountBackendDisabled", err)
	}

	// Leak 2: RefreshBackupQuotas must return no_backups without probing Cockpit.
	if _, outcome := RefreshBackupQuotas(RefreshModeManual, "primary@example.com"); outcome.Status != RefreshStatusNoBackups {
		t.Fatalf("RefreshBackupQuotas status = %q, want %q", outcome.Status, RefreshStatusNoBackups)
	}

	// Leak 3: EnsureCockpitAntigravityConfig must not mutate config.json.
	cfgPath := filepath.Join(cockpitDir, "config.json")
	origCfg := `{"report_enabled":true,"antigravity_launch_on_switch":true}`
	if err := os.WriteFile(cfgPath, []byte(origCfg), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := EnsureCockpitAntigravityConfig(); err != nil {
		t.Fatalf("EnsureCockpitAntigravityConfig returned err: %v", err)
	}
	afterCfg, _ := os.ReadFile(cfgPath)
	if string(afterCfg) != origCfg {
		t.Fatalf("EnsureCockpitAntigravityConfig mutated config.json in none mode:\ngot:  %s\nwant: %s", afterCfg, origCfg)
	}

	// Leak 4: SwitchAccount must refuse with ErrAccountBackendDisabled.
	if err := SwitchAccount("acc-2"); !errors.Is(err, ErrAccountBackendDisabled) {
		t.Fatalf("SwitchAccount error = %v, want ErrAccountBackendDisabled", err)
	}

	// Leak 5: CurrentAccountEmailHint & resolveAccountEmail must not fall back to Cockpit dir.
	if got := CurrentAccountEmailHint(); got != "" {
		t.Fatalf("CurrentAccountEmailHint = %q, want empty", got)
	}
	if got := resolveAccountEmail("acc-1"); got != "" {
		t.Fatalf("resolveAccountEmail = %q, want empty", got)
	}

	// Leak 6: tokenLedgerFilePath must route to ~/.multigravity/, not ~/.cockpit_tools/.
	ledgerPath, err := tokenLedgerFilePath()
	if err != nil {
		t.Fatalf("tokenLedgerFilePath failed: %v", err)
	}
	wantLedger := filepath.Join(mgyDataDir, "token_history_ledger.json")
	if ledgerPath != wantLedger {
		t.Fatalf("tokenLedgerFilePath = %q, want %q", ledgerPath, wantLedger)
	}

	// BuildQuotaResponse must return live-only payload and omit cockpit_installed / cockpit_hint in JSON.
	live := &AccountQuota{Email: "live@example.com", IsCurrent: true}
	resp, err := BuildQuotaResponse(live, "live@example.com")
	if err != nil {
		t.Fatalf("BuildQuotaResponse failed: %v", err)
	}
	if resp.Source != "live" || resp.CockpitInstalled || !resp.BackendDisabled || len(resp.Accounts) != 0 {
		t.Fatalf("unexpected BuildQuotaResponse: %+v", resp)
	}
	rawJSON, err := json.Marshal(resp)
	if err != nil {
		t.Fatalf("json.Marshal failed: %v", err)
	}
	if strings.Contains(string(rawJSON), "cockpit_installed") || strings.Contains(string(rawJSON), "cockpit_hint") {
		t.Fatalf("disabled backend JSON must omit cockpit_installed & cockpit_hint, got: %s", rawJSON)
	}

	// AutoSwitch must stay disabled and refuse config updates.
	asResp := GetAutoSwitchResponse()
	if asResp.CockpitInstalled || asResp.Status.Reason != "backend_disabled" {
		t.Fatalf("unexpected GetAutoSwitchResponse: %+v", asResp)
	}
	if _, err := UpdateAutoSwitchConfig(AutoSwitchConfigPatch{}); !errors.Is(err, ErrAccountBackendDisabled) {
		t.Fatalf("UpdateAutoSwitchConfig error = %v, want ErrAccountBackendDisabled", err)
	}
	if st := EvaluateAutoSwitch(resp, "live@example.com", AutoSwitchRuntime{}); st.Reason != "backend_disabled" {
		t.Fatalf("EvaluateAutoSwitch reason = %q, want backend_disabled", st.Reason)
	}

	// Verify read-only checks never created ~/.antigravity_cockpit symlink!
	if _, lErr := os.Lstat(legacyDir); !os.IsNotExist(lErr) {
		t.Fatalf("disabled/read-only paths must NOT create legacy symlink %s", legacyDir)
	}
}

func TestResetCockpitIntegrationSettingsPreservesVaultAndThirdPartyKeys(t *testing.T) {
	home := t.TempDir()
	cockpitDir := filepath.Join(home, ".cockpit_tools")
	legacyDir := filepath.Join(home, ".antigravity_cockpit")
	vaultFile, keyFile, sqliteFile, configFile := seedMockCockpitVault(t, cockpitDir)

	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("COCKPIT_DATA_DIR", "")
	t.Setenv("COCKPIT_TOOLS_DATA_DIR", "")

	// Dry run previews changes without writing disk or creating backup.
	dryRes, err := ResetCockpitIntegrationSettings(true)
	if err != nil {
		t.Fatalf("ResetCockpitIntegrationSettings(dryRun=true) failed: %v", err)
	}
	if !dryRes.ConfigFound || !dryRes.Changed || len(dryRes.ChangedFields) != 3 {
		t.Fatalf("unexpected dry run result: %+v", dryRes)
	}
	if _, err := os.Stat(configFile + ".bak"); !os.IsNotExist(err) {
		t.Fatalf("dry run must not create config.json.bak")
	}

	// Real reset reverts only mgy-managed fields.
	res, err := ResetCockpitIntegrationSettings(false)
	if err != nil {
		t.Fatalf("ResetCockpitIntegrationSettings(dryRun=false) failed: %v", err)
	}
	if !res.Changed || res.BackupPath != configFile+".bak" {
		t.Fatalf("unexpected reset result: %+v", res)
	}
	if !res.HasAutoRefresh || res.AutoRefreshMinutes != -1 {
		t.Fatalf("expected AutoRefreshMinutes=-1 preserved, got has=%v val=%d", res.HasAutoRefresh, res.AutoRefreshMinutes)
	}

	rawAfter, err := os.ReadFile(configFile)
	if err != nil {
		t.Fatal(err)
	}
	var parsed map[string]any
	if err := json.Unmarshal(rawAfter, &parsed); err != nil {
		t.Fatalf("updated config.json invalid JSON: %v", err)
	}
	if parsed["report_enabled"] != false {
		t.Errorf("report_enabled = %v, want false", parsed["report_enabled"])
	}
	if parsed["report_token"] != "" {
		t.Errorf("report_token = %v, want empty string", parsed["report_token"])
	}
	if parsed["antigravity_launch_on_switch"] != true {
		t.Errorf("antigravity_launch_on_switch = %v, want true", parsed["antigravity_launch_on_switch"])
	}
	if parsed["auto_refresh_minutes"] != float64(-1) {
		t.Errorf("auto_refresh_minutes = %v, want -1 untouched", parsed["auto_refresh_minutes"])
	}
	if parsed["global_proxy_enabled"] != true || parsed["global_proxy_url"] != "http://127.0.0.1:7890" {
		t.Errorf("third-party proxy settings were altered: %+v", parsed)
	}

	// All third-party vault files must remain byte-for-byte intact.
	for _, p := range []string{vaultFile, keyFile, sqliteFile} {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("third-party vault file %s was removed or damaged: %v", p, err)
		}
	}
	// No symlink side effect.
	if _, lErr := os.Lstat(legacyDir); !os.IsNotExist(lErr) {
		t.Fatalf("ResetCockpitIntegrationSettings must NOT create legacy symlink %s", legacyDir)
	}
}

func TestCockpitRemoveCLI_DryRunExecuteKeepRunningAndRebind(t *testing.T) {
	origChecker := cockpitProcessChecker
	origQuit := quitCockpitAppFn
	origListen := cockpitPortListeningFn
	origGOOS := cockpitRemoveGOOS
	t.Cleanup(func() {
		cockpitProcessChecker = origChecker
		quitCockpitAppFn = origQuit
		cockpitPortListeningFn = origListen
		cockpitRemoveGOOS = origGOOS
	})

	t.Run("dry_run_and_execute_en_no_han", func(t *testing.T) {
		setTestLang(t, i18n.LangEn)
		home := t.TempDir()
		mgyDataDir := filepath.Join(home, ".multigravity")
		cockpitDir := filepath.Join(home, ".cockpit_tools")
		vaultFile, keyFile, sqliteFile, configFile := seedMockCockpitVault(t, cockpitDir)

		if err := os.MkdirAll(mgyDataDir, 0o700); err != nil {
			t.Fatal(err)
		}
		envFile := filepath.Join(mgyDataDir, ".env")
		initialEnv := "# keep comment\nMULTIGRAVITY_PORT=58900\nCOCKPIT_REPORT_TOKEN=old-tok\nCOCKPIT_REPORT_PORT=18081\n"
		if err := os.WriteFile(envFile, []byte(initialEnv), 0o600); err != nil {
			t.Fatal(err)
		}

		t.Setenv("HOME", home)
		t.Setenv("USERPROFILE", home)
		t.Setenv("MULTIGRAVITY_DATA_DIR", mgyDataDir)
		t.Setenv("MULTIGRAVITY_ENV", "")
		t.Setenv("MGY_ACCOUNT_BACKEND", "")
		t.Setenv("MULTIGRAVITY_ACCOUNT_BACKEND", "")
		t.Setenv("COCKPIT_DATA_DIR", "")
		t.Setenv("COCKPIT_TOOLS_DATA_DIR", "")
		t.Setenv("COCKPIT_REPORT_TOKEN", "")
		t.Setenv("COCKPIT_REPORT_PORT", "")

		running := true
		quitCalls := 0
		cockpitProcessChecker = func() bool { return running }
		quitCockpitAppFn = func() error {
			quitCalls++
			running = false
			return nil
		}
		cockpitPortListeningFn = func(port int, _ time.Duration) bool {
			return running && (port == 19531 || port == 18081)
		}
		cockpitRemoveGOOS = func() string { return "windows" }

		// 1. Dry run
		var dryOut, dryErr bytes.Buffer
		if err := runCockpitRemoveIO([]string{"--dry-run"}, strings.NewReader(""), &dryOut, &dryErr); err != nil {
			t.Fatalf("dry-run failed: %v (stderr: %s)", err, dryErr.String())
		}
		assertNoHan(t, "remove --dry-run (en)", dryOut.String())
		if quitCalls != 0 {
			t.Fatalf("dry-run must not stop process, quitCalls=%d", quitCalls)
		}
		if b, _ := os.ReadFile(envFile); string(b) != initialEnv {
			t.Fatalf("dry-run mutated .env:\n%s", string(b))
		}
		if !strings.Contains(dryOut.String(), "19531") || !strings.Contains(dryOut.String(), "18081") {
			t.Fatalf("dry-run output missing port checks:\n%s", dryOut.String())
		}

		// 2. Execute with -y
		var out, errOut bytes.Buffer
		if err := runCockpitRemoveIO([]string{"-y"}, strings.NewReader(""), &out, &errOut); err != nil {
			t.Fatalf("remove -y failed: %v (stderr: %s)", err, errOut.String())
		}
		assertNoHan(t, "remove -y (en)", out.String())
		if quitCalls != 1 {
			t.Fatalf("expected quitCockpitAppFn called once, got %d", quitCalls)
		}

		afterEnvBytes, err := os.ReadFile(envFile)
		if err != nil {
			t.Fatal(err)
		}
		afterEnv := string(afterEnvBytes)
		if !strings.Contains(afterEnv, "MGY_ACCOUNT_BACKEND=none\n") || !strings.Contains(afterEnv, "MULTIGRAVITY_PORT=58900\n") {
			t.Fatalf("unexpected .env after remove:\n%s", afterEnv)
		}
		if strings.Contains(afterEnv, "COCKPIT_REPORT_TOKEN=") || strings.Contains(afterEnv, "COCKPIT_REPORT_PORT=") {
			t.Fatalf("legacy Cockpit keys were not stripped from .env:\n%s", afterEnv)
		}
		if !strings.Contains(out.String(), "Windows Settings -> Apps -> Installed apps") {
			t.Fatalf("missing Windows uninstall hint:\n%s", out.String())
		}
		if !strings.Contains(out.String(), "Not listening") {
			t.Fatalf("missing port verification summary:\n%s", out.String())
		}
		for _, p := range []string{vaultFile, keyFile, sqliteFile, configFile} {
			if _, err := os.Stat(p); err != nil {
				t.Fatalf("expected %s to remain intact after remove: %v", p, err)
			}
		}

		// 3. mgy cockpit status shows clean disconnected state in English
		var statusOut, statusErr bytes.Buffer
		runCockpitStatusIO(&statusOut, &statusErr)
		assertNoHan(t, "status disconnected (en)", statusOut.String())
		if !strings.Contains(statusOut.String(), "MGY_ACCOUNT_BACKEND=none") || !strings.Contains(statusOut.String(), "disconnected") {
			t.Fatalf("unexpected status output in disconnected mode:\n%s", statusOut.String())
		}

		// 4. Symmetric re-bind clears MGY_ACCOUNT_BACKEND=none
		var rebindOut, rebindErr bytes.Buffer
		ensureCockpitBackendReenabledIO(&rebindOut, &rebindErr)
		assertNoHan(t, "rebind (en)", rebindOut.String())
		if IsAccountBackendDisabled() {
			t.Fatalf("expected backend to be re-enabled after ensureCockpitBackendReenabledIO")
		}
		reboundEnv, _ := os.ReadFile(envFile)
		if strings.Contains(string(reboundEnv), "MGY_ACCOUNT_BACKEND=none") {
			t.Fatalf("MGY_ACCOUNT_BACKEND=none should be removed on re-bind:\n%s", string(reboundEnv))
		}
	})

	t.Run("interactive_cancel_and_keep_running", func(t *testing.T) {
		setTestLang(t, i18n.LangZh)
		home := t.TempDir()
		mgyDataDir := filepath.Join(home, ".multigravity")
		cockpitDir := filepath.Join(home, ".cockpit_tools")
		seedMockCockpitVault(t, cockpitDir)

		t.Setenv("HOME", home)
		t.Setenv("USERPROFILE", home)
		t.Setenv("MULTIGRAVITY_DATA_DIR", mgyDataDir)
		t.Setenv("MULTIGRAVITY_ENV", "")
		t.Setenv("MGY_ACCOUNT_BACKEND", "")
		t.Setenv("COCKPIT_DATA_DIR", "")
		t.Setenv("COCKPIT_TOOLS_DATA_DIR", "")

		quitCalls := 0
		cockpitProcessChecker = func() bool { return true }
		quitCockpitAppFn = func() error {
			quitCalls++
			return nil
		}
		cockpitPortListeningFn = func(int, time.Duration) bool { return true }
		cockpitRemoveGOOS = func() string { return "darwin" }

		// Cancel interactively -> no .env written, no quit
		var cancelOut, cancelErr bytes.Buffer
		if err := runCockpitRemoveIO(nil, strings.NewReader("n\n"), &cancelOut, &cancelErr); err != nil {
			t.Fatalf("interactive cancel failed: %v", err)
		}
		if quitCalls != 0 {
			t.Fatalf("cancelled run must not stop process")
		}
		if _, err := os.Stat(filepath.Join(mgyDataDir, ".env")); !os.IsNotExist(err) {
			t.Fatalf("cancelled run must not create .env")
		}

		// --keep-running -y -> writes none, does not stop process, shows macOS Trash hint
		var keepOut, keepErr bytes.Buffer
		if err := runCockpitRemoveIO([]string{"-y", "--keep-running"}, strings.NewReader(""), &keepOut, &keepErr); err != nil {
			t.Fatalf("--keep-running failed: %v", err)
		}
		if quitCalls != 0 {
			t.Fatalf("--keep-running must not call quitCockpitAppFn, got %d", quitCalls)
		}
		if !strings.Contains(keepOut.String(), "/Applications/Cockpit Tools.app") {
			t.Fatalf("expected macOS uninstall guidance:\n%s", keepOut.String())
		}
	})

	t.Run("help_mentions_remove_in_en_and_zh", func(t *testing.T) {
		for _, lang := range []string{i18n.LangZh, i18n.LangEn} {
			setTestLang(t, lang)
			var buf bytes.Buffer
			writeCockpitHelp(&buf)
			if !strings.Contains(buf.String(), "mgy cockpit remove") {
				t.Fatalf("help (%s) missing mgy cockpit remove:\n%s", lang, buf.String())
			}
			if lang == i18n.LangEn {
				assertNoHan(t, "cockpit help (en)", buf.String())
			}
		}
	})

	t.Run("dual_backend_can_switch_to_powertools", func(t *testing.T) {
		setTestLang(t, i18n.LangEn)
		home := t.TempDir()
		mgyDataDir := filepath.Join(home, ".multigravity")
		cockpitDir := filepath.Join(home, ".cockpit_tools")
		seedMockCockpitVault(t, cockpitDir)

		ptDir := filepath.Join(home, ".gemini", "antigravity", "plugin_data", "agy-powertools")
		if err := os.MkdirAll(ptDir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(ptDir, "accounts.json"), []byte(`{"activeAccountId":"pt-1","accounts":[{"id":"pt-1","email":"pt@example.com"}]}`), 0o600); err != nil {
			t.Fatal(err)
		}

		t.Setenv("HOME", home)
		t.Setenv("USERPROFILE", home)
		t.Setenv("MULTIGRAVITY_DATA_DIR", mgyDataDir)
		t.Setenv("MULTIGRAVITY_ENV", "")
		t.Setenv("MGY_ACCOUNT_BACKEND", "")
		t.Setenv("COCKPIT_DATA_DIR", "")
		t.Setenv("COCKPIT_TOOLS_DATA_DIR", "")
		t.Setenv("MGY_POWERTOOLS_DATA_DIR", ptDir)

		cockpitProcessChecker = func() bool { return false }
		cockpitPortListeningFn = func(int, time.Duration) bool { return false }
		cockpitRemoveGOOS = func() string { return "linux" }

		var out, errOut bytes.Buffer
		if err := runCockpitRemoveIO(nil, strings.NewReader("2\ny\n"), &out, &errOut); err != nil {
			t.Fatalf("dual backend remove failed: %v (stderr: %s)", err, errOut.String())
		}
		assertNoHan(t, "dual backend switch to powertools (en)", out.String())
		envBytes, err := os.ReadFile(filepath.Join(mgyDataDir, ".env"))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(envBytes), "MGY_ACCOUNT_BACKEND=powertools\n") {
			t.Fatalf("expected MGY_ACCOUNT_BACKEND=powertools in .env, got:\n%s", string(envBytes))
		}
		if !strings.Contains(out.String(), "AppImage") {
			t.Fatalf("expected Linux uninstall hint:\n%s", out.String())
		}
	})
}
