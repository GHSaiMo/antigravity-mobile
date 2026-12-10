package cockpit

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"antigravity-mobile/internal/testutil"
)

func seedFakeCockpitToolsDir(t *testing.T, home string) (cockpitDir, configPath string) {
	t.Helper()
	cockpitDir = filepath.Join(home, ".cockpit_tools")
	if err := os.MkdirAll(cockpitDir, 0o700); err != nil {
		t.Fatalf("mkdir cockpit dir: %v", err)
	}
	accountsJSON := `{
		"current_account_id": "acc-primary",
		"accounts": [
			{"id": "acc-primary", "email": "primary@example.com", "name": "Primary"},
			{"id": "acc-backup", "email": "backup@example.com", "name": "Backup"}
		]
	}`
	if err := os.WriteFile(filepath.Join(cockpitDir, "accounts.json"), []byte(accountsJSON), 0o600); err != nil {
		t.Fatalf("write accounts.json: %v", err)
	}
	configPath = filepath.Join(cockpitDir, "config.json")
	cfgJSON := `{"antigravity_launch_on_switch":true,"antigravity_app_path":""}`
	if err := os.WriteFile(configPath, []byte(cfgJSON), 0o600); err != nil {
		t.Fatalf("write config.json: %v", err)
	}
	return cockpitDir, configPath
}

func clearStrictProfileEnv(t *testing.T) {
	t.Helper()
	for _, k := range []string{
		"MGY_PROFILE",
		"MULTIGRAVITY_PROFILE",
		"MGY_ANTIGRAVITY_DATA_DIR",
		"MULTIGRAVITY_ANTIGRAVITY_DATA_DIR",
		"MGY_STRICT_DATA_DIR",
		"MULTIGRAVITY_STRICT_DATA_DIR",
		"MULTIGRAVITY_DATA_DIR",
		"COCKPIT_DATA_DIR",
	} {
		t.Setenv(k, "")
	}
}

func TestStrictProfileIsolation_SwitchAndConfigNoOp(t *testing.T) {
	home := testutil.TempHome(t)
	clearStrictProfileEnv(t)
	_, configPath := seedFakeCockpitToolsDir(t, home)
	origBytes, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatalf("read config.json: %v", err)
	}

	t.Setenv("MGY_PROFILE", "work")
	t.Setenv("MGY_STRICT_DATA_DIR", "1")
	invalidateCockpitConfigCache()
	InvalidateQuotaCache()

	if err := SwitchAccount("acc-backup"); !errors.Is(err, ErrSwitchProfileIsolated) {
		t.Fatalf("SwitchAccount() = %v, want ErrSwitchProfileIsolated", err)
	}
	if err := EnsureCockpitAntigravityConfig(); err != nil {
		t.Fatalf("EnsureCockpitAntigravityConfig() = %v, want nil no-op", err)
	}
	afterBytes, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatalf("re-read config.json: %v", err)
	}
	if string(afterBytes) != string(origBytes) {
		t.Fatalf("EnsureCockpitAntigravityConfig mutated ~/.cockpit_tools/config.json in strict mode:\ngot:  %s\nwant: %s", afterBytes, origBytes)
	}
}

func TestStrictProfileIsolation_BuildQuotaResponseOmitsCockpitAndBackups(t *testing.T) {
	home := testutil.TempHome(t)
	clearStrictProfileEnv(t)
	seedFakeCockpitToolsDir(t, home)
	t.Setenv("MULTIGRAVITY_DATA_DIR", filepath.Join(home, ".multigravity", "profiles", "work"))
	t.Setenv("MGY_PROFILE", "work")
	t.Setenv("MGY_STRICT_DATA_DIR", "1")
	invalidateCockpitConfigCache()
	InvalidateQuotaCache()
	ResetQuotaEstimateCaches()
	t.Cleanup(ResetQuotaEstimateCaches)

	if !IsCockpitInstalled() {
		t.Fatalf("expected fake ~/.cockpit_tools to look installed on host")
	}

	live := &AccountQuota{
		ID:        "live-work",
		Email:     "work@example.com",
		Name:      "Work",
		IsCurrent: true,
		Gemini5h:  &QuotaMetric{RemainingFraction: 0.75, RemainingPercent: 75},
		UpdatedAt: time.Now().UnixMilli(),
	}
	resp, err := BuildQuotaResponse(live, "work@example.com")
	if err != nil {
		t.Fatalf("BuildQuotaResponse(live) error: %v", err)
	}
	if resp.Source != "live" || resp.CockpitInstalled || !resp.ProfileIsolated || resp.CockpitHint != "" {
		t.Fatalf("unexpected strict quota metadata: source=%q installed=%v isolated=%v hint=%q",
			resp.Source, resp.CockpitInstalled, resp.ProfileIsolated, resp.CockpitHint)
	}
	if resp.CurrentAccount == nil || resp.CurrentAccount.Email != "work@example.com" {
		t.Fatalf("CurrentAccount = %+v, want work@example.com", resp.CurrentAccount)
	}
	if len(resp.Accounts) != 0 {
		t.Fatalf("expected machine-wide backup accounts hidden in strict mode, got %+v", resp.Accounts)
	}

	raw, err := json.Marshal(resp)
	if err != nil {
		t.Fatalf("json.Marshal(resp): %v", err)
	}
	var payload map[string]any
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatalf("json.Unmarshal: %v", err)
	}
	if _, hasInstalled := payload["cockpit_installed"]; hasInstalled {
		t.Fatalf("strict profile JSON must omit cockpit_installed so clients do not render install-hint card: %s", string(raw))
	}
	if _, hasHint := payload["cockpit_hint"]; hasHint {
		t.Fatalf("strict profile JSON must omit cockpit_hint: %s", string(raw))
	}

	// Nil live quota must also never fall back to primary Cockpit accounts.
	respNil, err := BuildQuotaResponse(nil, "")
	if err != nil {
		t.Fatalf("BuildQuotaResponse(nil) error: %v", err)
	}
	if respNil.CurrentAccount != nil || len(respNil.Accounts) != 0 || !respNil.ProfileIsolated {
		t.Fatalf("unexpected strict nil-live response: %+v", respNil)
	}

	// RefreshBackupQuotas must also short-circuit to no_backups in strict mode.
	_, outcome := RefreshBackupQuotas(RefreshModeManual, "work@example.com")
	if outcome.Status != RefreshStatusNoBackups {
		t.Fatalf("RefreshBackupQuotas() status = %q, want %q", outcome.Status, RefreshStatusNoBackups)
	}

	// Non-strict mode still serializes cockpit_installed explicitly (regression check).
	t.Setenv("MGY_PROFILE", "")
	t.Setenv("MGY_STRICT_DATA_DIR", "")
	nonStrict := &CockpitQuotaResponse{
		Accounts:         []AccountQuota{},
		Source:           "live",
		CockpitInstalled: false,
		CockpitHint:      CockpitInstallHint,
	}
	rawNormal, err := json.Marshal(nonStrict)
	if err != nil {
		t.Fatalf("json.Marshal(nonStrict): %v", err)
	}
	var normalPayload map[string]any
	if err := json.Unmarshal(rawNormal, &normalPayload); err != nil {
		t.Fatalf("json.Unmarshal(nonStrict): %v", err)
	}
	val, hasInstalled := normalPayload["cockpit_installed"]
	if !hasInstalled || val != false {
		t.Fatalf("non-strict live-only JSON must retain cockpit_installed=false, got %s", string(rawNormal))
	}
}

func TestStrictProfileIsolation_AutoSwitchDisabledAndRefused(t *testing.T) {
	home := testutil.TempHome(t)
	clearStrictProfileEnv(t)
	seedFakeCockpitToolsDir(t, home)
	profileDir := filepath.Join(home, ".multigravity", "profiles", "work")
	if err := os.MkdirAll(profileDir, 0o700); err != nil {
		t.Fatalf("mkdir profileDir: %v", err)
	}
	// Pre-seed an enabled auto_switch_config.json on disk to prove strict mode refuses to honor it.
	if err := os.WriteFile(filepath.Join(profileDir, autoSwitchConfigFilename), []byte(`{"enabled":true,"target_bucket":"gemini_5h","threshold_percent":20}`), 0o600); err != nil {
		t.Fatalf("write auto_switch_config.json: %v", err)
	}
	t.Setenv("MULTIGRAVITY_DATA_DIR", profileDir)
	t.Setenv("MGY_PROFILE", "work")
	t.Setenv("MGY_STRICT_DATA_DIR", "1")
	ResetAutoSwitchForTest()
	t.Cleanup(ResetAutoSwitchForTest)

	got := GetAutoSwitchResponse()
	if got.Config.Enabled || got.CockpitInstalled || got.Status.State != "disabled" || got.Status.Reason != "profile_isolated" {
		t.Fatalf("GetAutoSwitchResponse() = %+v, want disabled/profile_isolated", got)
	}

	enable := true
	if _, err := UpdateAutoSwitchConfig(AutoSwitchConfigPatch{Enabled: &enable}); !errors.Is(err, ErrSwitchProfileIsolated) {
		t.Fatalf("UpdateAutoSwitchConfig() = %v, want ErrSwitchProfileIsolated", err)
	}

	switchCalled := false
	st := EvaluateAutoSwitch(&CockpitQuotaResponse{
		CurrentAccount: &AccountQuota{
			ID:       "acc-primary",
			Email:    "primary@example.com",
			Gemini5h: &QuotaMetric{RemainingFraction: 0.05, RemainingPercent: 5},
		},
		Accounts: []AccountQuota{
			{
				ID:       "acc-backup",
				Email:    "backup@example.com",
				Gemini5h: &QuotaMetric{RemainingFraction: 0.95, RemainingPercent: 95},
			},
		},
		CockpitInstalled: true,
	}, "primary@example.com", AutoSwitchRuntime{
		SwitchAccount: func(string) error {
			switchCalled = true
			return nil
		},
	})
	if switchCalled {
		t.Fatal("EvaluateAutoSwitch must never trigger SwitchAccount in strict profile mode")
	}
	if st.State != "disabled" || st.Reason != "profile_isolated" {
		t.Fatalf("EvaluateAutoSwitch() = %+v, want disabled/profile_isolated", st)
	}
}
