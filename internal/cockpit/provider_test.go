package cockpit

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestGetQuotas(t *testing.T) {
	resp, err := GetQuotas()
	if err != nil {
		t.Skipf("Local Cockpit installation not available: %v, skipping local integration test", err)
		return
	}
	if resp.CurrentAccount == nil || len(resp.Accounts) == 0 {
		t.Skip("No active accounts found in local Cockpit, skipping local integration test")
		return
	}
	t.Logf("Current Account: %s (%s)", resp.CurrentAccount.Email, resp.CurrentAccount.Name)
	t.Logf("Total Accounts: %d", len(resp.Accounts))
	for i, a := range resp.Accounts {
		argonStr := "—"
		if a.Gemini4Argon != nil {
			argonStr = a.Gemini4Argon.ResetFriendly
		}
		g5hStr := "—"
		if a.Gemini5h != nil {
			g5hStr = fmt.Sprintf("%.1f%% (%s)", a.Gemini5h.RemainingPercent, a.Gemini5h.ResetFriendly)
		}
		c5hStr := "—"
		if a.Claude5h != nil {
			c5hStr = fmt.Sprintf("%.1f%% (%s)", a.Claude5h.RemainingPercent, a.Claude5h.ResetFriendly)
		}
		gWkStr := "—"
		if a.GeminiWeekly != nil {
			gWkStr = fmt.Sprintf("%.1f%% (%s)", a.GeminiWeekly.RemainingPercent, a.GeminiWeekly.ResetFriendly)
		}
		cWkStr := "—"
		if a.ClaudeWeekly != nil {
			cWkStr = fmt.Sprintf("%.1f%% (%s)", a.ClaudeWeekly.RemainingPercent, a.ClaudeWeekly.ResetFriendly)
		}
		t.Logf("[%d] %s [tier=%s] (current: %v) | Gemini 5h: %s | Claude 5h: %s | Argon: %v (%s)",
			i, a.Email, a.SubscriptionTier, a.IsCurrent, g5hStr, c5hStr, a.Gemini4Argon != nil, argonStr)
		t.Logf("    Weekly -> Gemini: %s | Claude: %s", gWkStr, cWkStr)
	}
}

func TestGetQuotas_Hermetic(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("COCKPIT_DATA_DIR", tmpDir)
	InvalidateQuotaCache()

	// 1. Create accounts.json
	accountsJSON := `{
		"current_account_id": "acc-mock-1",
		"accounts": [
			{"id": "acc-mock-1", "email": "hermetic@example.com", "name": "Hermetic Tester"}
		]
	}`
	if err := os.WriteFile(filepath.Join(tmpDir, "accounts.json"), []byte(accountsJSON), 0644); err != nil {
		t.Fatal(err)
	}

	// 2. Create mock cache
	cacheDir := filepath.Join(tmpDir, "cache", "quota_api_v1_desktop", "authorized")
	if err := os.MkdirAll(cacheDir, 0755); err != nil {
		t.Fatal(err)
	}

	emailNorm := "hermetic@example.com"
	h := sha256.Sum256([]byte(emailNorm))
	hashHex := hex.EncodeToString(h[:])
	cacheFile := filepath.Join(cacheDir, hashHex+".json")

	mockCache := `{
		"updatedAt": 1720000000,
		"payload": {
			"quota_summary": {
				"groups": [
					{
						"buckets": [
							{"bucketId": "gemini-5h", "remainingFraction": 0.85, "resetTime": "2026-09-14T20:00:00Z"},
							{"bucketId": "3p-5h", "remainingFraction": 0.42, "resetTime": "2026-09-14T21:00:00Z"}
						]
					}
				]
			}
		}
	}`
	if err := os.WriteFile(cacheFile, []byte(mockCache), 0644); err != nil {
		t.Fatal(err)
	}

	resp, err := GetQuotas()
	if err != nil {
		t.Fatalf("GetQuotas failed in hermetic test: %v", err)
	}

	if resp.CurrentAccount == nil {
		t.Fatalf("expected CurrentAccount to be non-nil")
	}
	if resp.CurrentAccount.Email != "hermetic@example.com" {
		t.Errorf("expected email hermetic@example.com, got %s", resp.CurrentAccount.Email)
	}
	if len(resp.Accounts) != 1 {
		t.Fatalf("expected 1 account, got %d", len(resp.Accounts))
	}
	acc := resp.Accounts[0]
	if acc.Gemini5h == nil || acc.Gemini5h.RemainingPercent != 85.0 {
		t.Errorf("expected Gemini5h 85%%, got %+v", acc.Gemini5h)
	}
	if acc.Claude5h == nil || acc.Claude5h.RemainingPercent != 42.0 {
		t.Errorf("expected Claude5h 42%%, got %+v", acc.Claude5h)
	}
}

func TestGetQuotas_LiveEmailOverridesCockpitCurrent(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("COCKPIT_DATA_DIR", tmpDir)
	InvalidateQuotaCache()

	accountsJSON := `{
		"current_account_id": "acc-cockpit",
		"accounts": [
			{"id": "acc-cockpit", "email": "cockpit@example.com", "name": "Cockpit"},
			{"id": "acc-live", "email": "live@example.com", "name": "Live"}
		]
	}`
	if err := os.WriteFile(filepath.Join(tmpDir, "accounts.json"), []byte(accountsJSON), 0644); err != nil {
		t.Fatal(err)
	}

	resp, err := GetQuotas("live@example.com")
	if err != nil {
		t.Fatalf("GetQuotas: %v", err)
	}
	if resp.CurrentAccount == nil {
		t.Fatal("expected CurrentAccount")
	}
	if resp.CurrentAccount.Email != "live@example.com" {
		t.Fatalf("current email = %s, want live@example.com (runtime identity must beat Cockpit current_account_id)", resp.CurrentAccount.Email)
	}
}

func TestFormatResetFriendly(t *testing.T) {
	now := time.Now()

	// 1. Empty string
	if got := formatResetFriendly(""); got != "未知" {
		t.Errorf("expected '未知', got '%s'", got)
	}

	// 2. Past time (already reset)
	past := now.Add(-5 * time.Minute).Format(time.RFC3339)
	if got := formatResetFriendly(past); got != "已就绪" {
		t.Errorf("expected '已就绪', got '%s'", got)
	}

	// 3. Less than 24h: 7h 3m
	under24h := now.Add(7*time.Hour + 3*time.Minute + 10*time.Second).Format(time.RFC3339)
	if got := formatResetFriendly(under24h); got != "7h 3m" {
		t.Errorf("expected '7h 3m', got '%s'", got)
	}

	// 4. More than 24h: 3d 11h 34m
	over24h := now.Add(3*24*time.Hour + 11*time.Hour + 34*time.Minute + 10*time.Second).Format(time.RFC3339)
	if got := formatResetFriendly(over24h); got != "3d 11h 34m" {
		t.Errorf("expected '3d 11h 34m', got '%s'", got)
	}

	// 5. Less than 1h: 34m
	under1h := now.Add(34*time.Minute + 10*time.Second).Format(time.RFC3339)
	if got := formatResetFriendly(under1h); got != "34m" {
		t.Errorf("expected '34m', got '%s'", got)
	}

	// 6. Less than 1m
	under1m := now.Add(20 * time.Second).Format(time.RFC3339)
	if got := formatResetFriendly(under1m); got != "<1m" {
		t.Errorf("expected '<1m', got '%s'", got)
	}
}

func TestMakeMetricFullQuotaWithoutResetTimeIsReady(t *testing.T) {
	full := 1.0
	m := makeMetric(&full, "")
	if m == nil {
		t.Fatal("expected non-nil metric")
	}
	if m.RemainingPercent != 100.0 {
		t.Errorf("expected RemainingPercent 100.0, got %v", m.RemainingPercent)
	}
	if m.ResetFriendly != "已就绪" {
		t.Errorf("expected ResetFriendly '已就绪' for full bucket without resetTime, got %q", m.ResetFriendly)
	}
	if m.ResetTime != "" {
		t.Errorf("expected empty ResetTime, got %q", m.ResetTime)
	}

	// Whitespace-only resetTime at full quota should also resolve to ready.
	mWS := makeMetric(&full, "   ")
	if mWS == nil || mWS.ResetFriendly != "已就绪" || mWS.ResetTime != "" {
		t.Errorf("expected whitespace resetTime at 100%% to normalize to ready, got %+v", mWS)
	}

	// Partial quota without resetTime must still report unknown.
	partial := 0.8
	mPartial := makeMetric(&partial, "")
	if mPartial == nil || mPartial.ResetFriendly != "未知" {
		t.Errorf("expected ResetFriendly '未知' for partial bucket without resetTime, got %+v", mPartial)
	}

	// Full quota with an explicit future resetTime preserves the formatted countdown.
	future := time.Now().Add(2*time.Hour + 15*time.Minute + 20*time.Second).Format(time.RFC3339)
	mFuture := makeMetric(&full, future)
	if mFuture == nil || mFuture.ResetFriendly != "2h 15m" || mFuture.ResetTime != future {
		t.Errorf("expected explicit future resetTime to be preserved, got %+v", mFuture)
	}
}

func TestEnsureCockpitAntigravityConfig_AlignsConfig(t *testing.T) {
	origChecker := cockpitProcessChecker
	cockpitProcessChecker = func() bool { return false }
	t.Cleanup(func() { cockpitProcessChecker = origChecker })

	tmpRoot := t.TempDir()
	cockpitDir := filepath.Join(tmpRoot, "cockpit")
	if err := os.MkdirAll(cockpitDir, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", tmpRoot)
	t.Setenv("USERPROFILE", tmpRoot)
	t.Setenv("APPDATA", filepath.Join(tmpRoot, "AppData", "Roaming"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(tmpRoot, ".config"))
	t.Setenv("COCKPIT_DATA_DIR", cockpitDir)
	t.Setenv("COCKPIT_TOOLS_DATA_DIR", cockpitDir)

	fakeApp := filepath.Join(tmpRoot, "Applications", "Antigravity.app")
	macOSDir := filepath.Join(fakeApp, "Contents", "MacOS")
	if err := os.MkdirAll(macOSDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(macOSDir, "Antigravity"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	origDetect := detectAntigravityAppPathFn
	detectAntigravityAppPathFn = func() string { return fakeApp }
	t.Cleanup(func() { detectAntigravityAppPathFn = origDetect })

	configFile := filepath.Join(cockpitDir, "config.json")
	initialConfig := map[string]any{
		"antigravity_launch_on_switch": true,
		"antigravity_app_path":        "",
		"other_field":                 "keep_me",
	}
	b, err := json.Marshal(initialConfig)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(configFile, b, 0644); err != nil {
		t.Fatal(err)
	}

	if err := EnsureCockpitAntigravityConfig(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	readBytes, err := os.ReadFile(configFile)
	if err != nil {
		t.Fatal(err)
	}
	var updated map[string]any
	if err := json.Unmarshal(readBytes, &updated); err != nil {
		t.Fatal(err)
	}

	if val, ok := updated["antigravity_launch_on_switch"].(bool); !ok || val {
		t.Errorf("expected antigravity_launch_on_switch to be false, got %v", updated["antigravity_launch_on_switch"])
	}
	if updated["antigravity_app_path"] != fakeApp {
		t.Errorf("expected antigravity_app_path %q, got %v", fakeApp, updated["antigravity_app_path"])
	}
	if updated["other_field"] != "keep_me" {
		t.Errorf("expected other_field to be preserved, got %v", updated["other_field"])
	}

	// Verify .app bundle was never mutated (no legacy Electron symlink created inside Contents/MacOS)
	elBin := filepath.Join(macOSDir, "Electron")
	if _, lErr := os.Lstat(elBin); !os.IsNotExist(lErr) {
		t.Errorf("expected no Electron symlink inside app bundle %s, got err=%v", elBin, lErr)
	}
	entries, err := os.ReadDir(macOSDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "Antigravity" {
		t.Errorf("expected Contents/MacOS to remain untouched with only Antigravity, got %d entries", len(entries))
	}

	// Verify .bak file created and 0600 permissions enforced on POSIX
	bakInfo, err := os.Stat(configFile + ".bak")
	if err != nil {
		t.Errorf("expected config.json.bak to exist: %v", err)
	} else if runtime.GOOS != "windows" && bakInfo.Mode().Perm() != 0o600 {
		t.Errorf("expected 0600 on config.json.bak, got %o", bakInfo.Mode().Perm())
	}
	if cfgInfo, sErr := os.Stat(configFile); sErr == nil && runtime.GOOS != "windows" && cfgInfo.Mode().Perm() != 0o600 {
		t.Errorf("expected 0600 on config.json after EnsureCockpitAntigravityConfig, got %o", cfgInfo.Mode().Perm())
	}

	// Second call when config is already aligned must not restart Cockpit Tools or mutate the app bundle.
	cockpitProcessChecker = func() bool {
		t.Error("expected cockpitProcessChecker not to be called when config is already aligned")
		return false
	}
	if err := EnsureCockpitAntigravityConfig(); err != nil {
		t.Fatalf("unexpected error on idempotent call: %v", err)
	}
	if _, lErr := os.Lstat(elBin); !os.IsNotExist(lErr) {
		t.Errorf("expected no Electron symlink after second call, got err=%v", lErr)
	}
}

func TestEnsureCockpitAntigravityConfig_NoConfig(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)
	t.Setenv("USERPROFILE", tmpDir)
	t.Setenv("COCKPIT_DATA_DIR", tmpDir)
	t.Setenv("COCKPIT_TOOLS_DATA_DIR", tmpDir)

	if err := EnsureCockpitAntigravityConfig(); err != nil {
		t.Fatalf("expected nil when config.json is absent, got: %v", err)
	}
}

func TestGetQuotas_ArgonAndSubscriptionTier(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("COCKPIT_DATA_DIR", tmpDir)
	t.Setenv("COCKPIT_TOOLS_DATA_DIR", tmpDir)
	InvalidateQuotaCache()

	accountsJSON := `{
		"current_account_id": "acc-ultra",
		"accounts": [
			{"id": "acc-ultra", "email": "ultra@example.com", "name": "Ultra User"},
			{"id": "acc-pro", "email": "pro@example.com", "name": "Pro User"},
			{"id": "acc-free", "email": "free@example.com", "name": "Free User"}
		]
	}`
	if err := os.WriteFile(filepath.Join(tmpDir, "accounts.json"), []byte(accountsJSON), 0644); err != nil {
		t.Fatal(err)
	}

	accountsDir := filepath.Join(tmpDir, "accounts")
	if err := os.MkdirAll(accountsDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(accountsDir, "acc-ultra.json"), []byte(`{"id":"acc-ultra","email":"ultra@example.com","quota":{"subscription_tier":"g1-ultra-tier"}}`), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(accountsDir, "acc-pro.json"), []byte(`{"id":"acc-pro","email":"pro@example.com","quota":{"subscription_tier":"g1-pro-tier"}}`), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(accountsDir, "acc-free.json"), []byte(`{"id":"acc-free","email":"free@example.com","quota":{"subscription_tier":"free-tier"}}`), 0644); err != nil {
		t.Fatal(err)
	}

	cacheDir := filepath.Join(tmpDir, "cache", "quota_api_v1_desktop", "authorized")
	if err := os.MkdirAll(cacheDir, 0755); err != nil {
		t.Fatal(err)
	}

	writeCache := func(email, content string) {
		h := sha256.Sum256([]byte(email))
		hashHex := hex.EncodeToString(h[:])
		if err := os.WriteFile(filepath.Join(cacheDir, hashHex+".json"), []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}

	// Ultra account: has gemini-4-argon-high in models
	writeCache("ultra@example.com", `{
		"updatedAt": 1720000100,
		"payload": {
			"models": {
				"gemini-4-argon-high": {
					"displayName": "Gemini 4 Argon (High)",
					"quotaInfo": {"remainingFraction": 0.92, "resetTime": "2026-09-20T06:00:00Z"}
				}
			},
			"quota_summary": {
				"groups": [{
					"buckets": [
						{"bucketId": "gemini-5h", "remainingFraction": 1.0, "resetTime": "2026-09-14T20:00:00Z"}
					]
				}]
			}
		}
	}`)

	// Pro account: only has gemini-4-argon-disabled with empty quotaInfo (no Argon quota)
	writeCache("pro@example.com", `{
		"updatedAt": 1720000100,
		"payload": {
			"models": {
				"gemini-4-argon-disabled": {
					"displayName": "",
					"quotaInfo": {}
				}
			},
			"quota_summary": {
				"groups": [{
					"buckets": [
						{"bucketId": "gemini-5h", "remainingFraction": 0.8, "resetTime": "2026-09-14T20:00:00Z"}
					]
				}]
			}
		}
	}`)

	// Free account: only has weekly quotas via models, no 5h
	writeCache("free@example.com", `{
		"updatedAt": 1720000100,
		"payload": {
			"models": {
				"claude-opus-4-6-thinking": {
					"displayName": "Claude Opus 4.6 (Thinking)",
					"quotaInfo": {"remainingFraction": 1.0, "resetTime": "2026-09-21T06:00:00Z"}
				},
				"gemini-3.8-flash-high": {
					"displayName": "Gemini 3.8 Flash (High)",
					"quotaInfo": {"remainingFraction": 0.95, "resetTime": "2026-09-21T06:00:00Z"}
				}
			}
		}
	}`)

	resp, err := GetQuotas()
	if err != nil {
		t.Fatalf("GetQuotas failed: %v", err)
	}
	if len(resp.Accounts) != 3 {
		t.Fatalf("expected 3 accounts, got %d", len(resp.Accounts))
	}

	ultra := resp.Accounts[0]
	if ultra.SubscriptionTier != "ULTRA" {
		t.Errorf("expected ultra tier ULTRA, got %q", ultra.SubscriptionTier)
	}
	if ultra.Gemini4Argon == nil || ultra.Gemini4Argon.RemainingPercent != 92.0 {
		t.Errorf("expected ultra Gemini4Argon 92.0%%, got %+v", ultra.Gemini4Argon)
	}
	if ultra.Gemini5h == nil || ultra.Claude5h == nil {
		t.Errorf("expected ultra 5h quotas, got %+v", ultra)
	}

	pro := resp.Accounts[1]
	if pro.SubscriptionTier != "PRO" {
		t.Errorf("expected pro tier PRO, got %q", pro.SubscriptionTier)
	}
	if pro.Gemini4Argon != nil {
		t.Errorf("expected pro Gemini4Argon to be nil (dynamically hidden), got %+v", pro.Gemini4Argon)
	}
	if pro.Gemini5h == nil || pro.Claude5h == nil {
		t.Errorf("expected pro 5h quotas, got %+v", pro)
	}

	freeAcc := resp.Accounts[2]
	if freeAcc.SubscriptionTier != "FREE" {
		t.Errorf("expected free tier FREE, got %q", freeAcc.SubscriptionTier)
	}
	if freeAcc.Gemini4Argon != nil {
		t.Errorf("expected free Gemini4Argon to be nil, got %+v", freeAcc.Gemini4Argon)
	}
	if freeAcc.Claude5h != nil {
		t.Errorf("expected free Claude5h to be nil, got %+v", freeAcc.Claude5h)
	}
	if freeAcc.Gemini5h != nil {
		t.Errorf("expected free Gemini5h to be nil, got %+v", freeAcc.Gemini5h)
	}
	if freeAcc.ClaudeWeekly == nil || freeAcc.ClaudeWeekly.RemainingPercent != 100.0 {
		t.Errorf("expected free ClaudeWeekly to be 100%%, got %+v", freeAcc.ClaudeWeekly)
	}
	if freeAcc.GeminiWeekly == nil || freeAcc.GeminiWeekly.RemainingPercent != 95.0 {
		t.Errorf("expected free GeminiWeekly to be 95%%, got %+v", freeAcc.GeminiWeekly)
	}
}

func TestGetQuotas_BackupAccountTierPriority(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("COCKPIT_DATA_DIR", tmpDir)
	t.Setenv("COCKPIT_TOOLS_DATA_DIR", tmpDir)
	InvalidateQuotaCache()

	// Intentionally mix tiers in Cockpit index order, with a FREE account active
	// so we verify current stays at index 0 while backups sort ULTRA -> PRO/unknown -> FREE
	// stably preserving original relative order within each tier group.
	accountsJSON := `{
		"current_account_id": "acc-free-cur",
		"accounts": [
			{"id": "acc-pro-1", "email": "pro1@example.com", "name": "Pro 1"},
			{"id": "acc-free-1", "email": "free1@example.com", "name": "Free 1"},
			{"id": "acc-ultra-1", "email": "ultra1@example.com", "name": "Ultra 1"},
			{"id": "acc-unknown-1", "email": "unk1@example.com", "name": "Unknown 1"},
			{"id": "acc-free-cur", "email": "freecur@example.com", "name": "Current Free"},
			{"id": "acc-pro-2", "email": "pro2@example.com", "name": "Pro 2"},
			{"id": "acc-free-2", "email": "free2@example.com", "name": "Free 2"},
			{"id": "acc-ultra-2", "email": "ultra2@example.com", "name": "Ultra 2"}
		]
	}`
	if err := os.WriteFile(filepath.Join(tmpDir, "accounts.json"), []byte(accountsJSON), 0644); err != nil {
		t.Fatal(err)
	}

	accountsDir := filepath.Join(tmpDir, "accounts")
	if err := os.MkdirAll(accountsDir, 0755); err != nil {
		t.Fatal(err)
	}
	accountTiers := map[string]string{
		"acc-pro-1":     "g1-pro-tier",
		"acc-free-1":    "free-tier",
		"acc-ultra-1":   "g1-ultra-tier",
		"acc-unknown-1": "",
		"acc-free-cur":  "free-tier",
		"acc-pro-2":     "g1-pro-tier",
		"acc-free-2":    "free-tier",
		"acc-ultra-2":   "g1-ultra-tier",
	}
	for id, tier := range accountTiers {
		body := `{"id":"` + id + `","email":"` + id + `@example.com","quota":{"subscription_tier":"` + tier + `"}}`
		if err := os.WriteFile(filepath.Join(accountsDir, id+".json"), []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}

	resp, err := GetQuotas()
	if err != nil {
		t.Fatalf("GetQuotas failed: %v", err)
	}

	wantOrder := []string{
		"acc-free-cur",  // active account always first
		"acc-ultra-1",   // ULTRA backups first, preserving original order
		"acc-ultra-2",
		"acc-pro-1",     // PRO / unknown backups in the middle, preserving original order
		"acc-unknown-1",
		"acc-pro-2",
		"acc-free-1",    // FREE backups last, preserving original order
		"acc-free-2",
	}
	if len(resp.Accounts) != len(wantOrder) {
		t.Fatalf("expected %d accounts, got %d", len(wantOrder), len(resp.Accounts))
	}
	for i, wantID := range wantOrder {
		if resp.Accounts[i].ID != wantID {
			got := make([]string, len(resp.Accounts))
			for j, a := range resp.Accounts {
				got[j] = a.ID + "(" + a.SubscriptionTier + ")"
			}
			t.Fatalf("accounts order mismatch at index %d: want %q, got full order %v", i, wantID, got)
		}
	}
}

func TestGetQuotas_ArgonMergedIntoGeminiSuppressed(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("COCKPIT_DATA_DIR", tmpDir)
	InvalidateQuotaCache()

	accountsJSON := `{
		"current_account_id": "acc-merged-desc",
		"accounts": [
			{"id": "acc-merged-desc", "email": "merged-desc@example.com", "name": "MergedDesc"},
			{"id": "acc-merged-mirror", "email": "merged-mirror@example.com", "name": "MergedMirror"},
			{"id": "acc-fallback-neon", "email": "fallback-neon@example.com", "name": "FallbackNeon"}
		]
	}`
	if err := os.WriteFile(filepath.Join(tmpDir, "accounts.json"), []byte(accountsJSON), 0644); err != nil {
		t.Fatal(err)
	}
	accountsDir := filepath.Join(tmpDir, "accounts")
	if err := os.MkdirAll(accountsDir, 0755); err != nil {
		t.Fatal(err)
	}
	for id, email := range map[string]string{
		"acc-merged-desc":   "merged-desc@example.com",
		"acc-merged-mirror": "merged-mirror@example.com",
		"acc-fallback-neon": "fallback-neon@example.com",
	} {
		body := `{"id":"` + id + `","email":"` + email + `","quota":{"subscription_tier":"g1-ultra-tier"}}`
		if err := os.WriteFile(filepath.Join(accountsDir, id+".json"), []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}

	cacheDir := filepath.Join(tmpDir, "cache", "quota_api_v1_desktop", "authorized")
	if err := os.MkdirAll(cacheDir, 0755); err != nil {
		t.Fatal(err)
	}
	writeCache := func(email, content string) {
		h := sha256.Sum256([]byte(email))
		if err := os.WriteFile(filepath.Join(cacheDir, hex.EncodeToString(h[:])+".json"), []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}

	// 1. Explicit upstream signal: Gemini Models group description lists Gemini 4 Argon + mirrors 5h bucket
	writeCache("merged-desc@example.com", `{
		"updatedAt": 1720000200,
		"payload": {
			"models": {
				"gemini-4-argon-high": {"displayName": "Gemini 4 Argon (High)", "quotaInfo": {"remainingFraction": 0.959, "resetTime": "2026-11-24T02:00:56Z"}}
			},
			"quota_summary": {
				"groups": [{
					"displayName": "Gemini Models",
					"description": "Models within this group: Gemini 4 Neon, Gemini 4 Carbon, Gemini 4 Argon, Gemini 4 Hydrogen, Gemini 3.8 Flash",
					"buckets": [
						{"bucketId": "gemini-5h", "remainingFraction": 0.959, "resetTime": "2026-11-24T02:00:56Z"},
						{"bucketId": "gemini-weekly", "remainingFraction": 0.987, "resetTime": "2026-11-30T21:00:56Z"}
					]
				}]
			}
		}
	}`)

	// 2. No group description, but Argon model quotaInfo mirrors gemini-5h with 1-second server jitter
	writeCache("merged-mirror@example.com", `{
		"updatedAt": 1720000200,
		"payload": {
			"models": {
				"gemini-4-argon-medium": {"displayName": "Gemini 4 Argon (Medium)", "quotaInfo": {"remainingFraction": 0.64, "resetTime": "2026-11-24T03:47:09Z"}}
			},
			"quota_summary": {
				"groups": [{
					"buckets": [
						{"bucketId": "gemini-5h", "remainingFraction": 0.64, "resetTime": "2026-11-24T03:47:10Z"}
					]
				}]
			}
		}
	}`)

	// 3. No quota_summary at all: falls back to gemini-4-neon-high for Gemini5h and suppresses mirrored Argon
	writeCache("fallback-neon@example.com", `{
		"updatedAt": 1720000200,
		"payload": {
			"models": {
				"gemini-4-neon-high": {"displayName": "Gemini 4 Neon (High)", "quotaInfo": {"remainingFraction": 0.72, "resetTime": "2026-11-24T04:00:00Z"}},
				"gemini-4-argon-high": {"displayName": "Gemini 4 Argon (High)", "quotaInfo": {"remainingFraction": 0.72, "resetTime": "2026-11-24T04:00:00Z"}}
			}
		}
	}`)

	resp, err := GetQuotas()
	if err != nil {
		t.Fatalf("GetQuotas failed: %v", err)
	}
	byID := map[string]AccountQuota{}
	for _, a := range resp.Accounts {
		byID[a.ID] = a
	}

	if got := byID["acc-merged-desc"]; got.Gemini4Argon != nil {
		t.Errorf("expected Gemini4Argon=nil when listed in Gemini Models group description, got %+v", got.Gemini4Argon)
	}
	if got := byID["acc-merged-mirror"]; got.Gemini4Argon != nil {
		t.Errorf("expected Gemini4Argon=nil when mirroring gemini-5h within ±1s jitter, got %+v", got.Gemini4Argon)
	}
	if got := byID["acc-fallback-neon"]; got.Gemini5h == nil || got.Gemini5h.RemainingPercent != 72 || got.Gemini4Argon != nil {
		t.Errorf("expected Gemini5h=72%% fallback from gemini-4-neon-high and Gemini4Argon=nil, got 5h=%+v argon=%+v", got.Gemini5h, got.Gemini4Argon)
	}
}



