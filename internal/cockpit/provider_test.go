package cockpit

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"antigravity-mobile/internal/securefile"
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

	// Verify .bak and config.json exist with owner-only permissions (0600 on Unix; protected DACL on Windows)
	securefile.AssertPrivateFile(t, configFile+".bak")
	securefile.AssertPrivateFile(t, configFile)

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
	origNow := cockpitNowFunc
	cockpitNowFunc = func() time.Time { return time.Date(2026, 9, 14, 10, 0, 0, 0, time.UTC) }
	t.Cleanup(func() {
		cockpitNowFunc = origNow
		InvalidateQuotaCache()
	})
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
	origNow := cockpitNowFunc
	cockpitNowFunc = func() time.Time { return time.Date(2026, 11, 24, 1, 0, 0, 0, time.UTC) }
	t.Cleanup(func() {
		cockpitNowFunc = origNow
		InvalidateQuotaCache()
	})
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

func TestGetQuotas_StoredAccountQuotaSummaryWithoutLegacyCache(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("COCKPIT_DATA_DIR", tmpDir)
	t.Setenv("COCKPIT_TOOLS_DATA_DIR", tmpDir)
	origNow := cockpitNowFunc
	cockpitNowFunc = func() time.Time { return time.Date(2026, 12, 6, 11, 0, 0, 0, time.UTC) }
	InvalidateQuotaCache()
	t.Cleanup(func() {
		cockpitNowFunc = origNow
		InvalidateQuotaCache()
	})

	accountsJSON := `{
		"current_account_id": "acc-agy-pro",
		"accounts": [
			{"id": "acc-agy-pro", "email": "agy-pro@example.com", "name": "Agy Pro"},
			{"id": "acc-colon-ultra", "email": "colon-ultra@example.com", "name": "Colon Ultra"},
			{"id": "acc-free-models", "email": "free-models@example.com", "name": "Free Models"}
		]
	}`
	if err := os.WriteFile(filepath.Join(tmpDir, "accounts.json"), []byte(accountsJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	accountsDir := filepath.Join(tmpDir, "accounts")
	if err := os.MkdirAll(accountsDir, 0o700); err != nil {
		t.Fatal(err)
	}

	// Intentionally leave cache/quota_api_v1_desktop/authorized/ absent (Cockpit Tools v1.5.9 + agy v1.5.25).
	updatedSec := time.Date(2026, 12, 6, 10, 23, 35, 0, time.UTC).Unix()

	// 1. Cockpit Tools v1.5.9 agy-queried PRO account: all 4 buckets in quota_summary_groups.
	agyPro := fmt.Sprintf(`{
		"id": "acc-agy-pro",
		"email": "agy-pro@example.com",
		"quota": {
			"subscription_tier": "g1-pro-tier",
			"last_updated": %d,
			"queried_with_agy": true,
			"quota_summary_stale": false,
			"quota_summary_updated_at": %d,
			"quota_summary_groups": [
				{
					"id": "gemini",
					"name": "Gemini Models",
					"models": ["Gemini 4 Neon", "Gemini 4 Carbon", "Gemini 4 Hydrogen"],
					"windows": [
						{"id": "gemini-5h", "period": "5h", "percentage": 9, "reset_time": "2026-12-06T15:23:35Z", "summary_exhausted": false},
						{"id": "gemini-weekly", "period": "weekly", "percentage": 77, "reset_time": "2026-12-12T23:05:37Z", "summary_exhausted": false}
					]
				},
				{
					"id": "claude",
					"name": "Claude and GPT models",
					"models": ["Claude Opus 5.5", "Claude Sonnet 5.5"],
					"windows": [
						{"id": "3p-5h", "period": "5h", "percentage": 59, "reset_time": "2026-12-06T13:31:00Z", "summary_exhausted": false},
						{"id": "3p-weekly", "period": "weekly", "percentage": 22, "reset_time": "2026-12-12T07:35:55Z", "summary_exhausted": false}
					]
				}
			],
			"models": []
		}
	}`, updatedSec, updatedSec)
	if err := os.WriteFile(filepath.Join(accountsDir, "acc-agy-pro.json"), []byte(agyPro), 0o600); err != nil {
		t.Fatal(err)
	}

	// 2. Colon bucket aliases + exhausted 0% bucket + Argon merged into Gemini group + tier_id fallback.
	colonUltra := fmt.Sprintf(`{
		"id": "acc-colon-ultra",
		"email": "colon-ultra@example.com",
		"quota": {
			"tier_id": "g1-ultra-tier",
			"last_updated": %d,
			"quota_summary_updated_at": %d,
			"quota_summary_groups": [
				{
					"id": "gemini",
					"name": "Gemini Models",
					"models": ["Gemini 4 Neon", "Orchestrator (Argon)"],
					"windows": [
						{"id": "gemini:5h", "period": "5h", "percentage": 0, "reset_time": "2026-12-06T15:23:35Z", "summary_exhausted": true},
						{"id": "gemini:weekly", "period": "weekly", "percentage": 85, "reset_time": "2026-12-12T21:58:44Z", "summary_exhausted": false}
					]
				},
				{
					"id": "claude",
					"name": "Claude and GPT models",
					"windows": [
						{"id": "claude:5h", "period": "5h", "percentage": 40, "reset_time": "2026-12-06T14:00:00Z", "summary_exhausted": false},
						{"id": "claude:weekly", "period": "weekly", "percentage": 64, "reset_time": "2026-12-12T07:00:00Z", "summary_exhausted": false}
					]
				}
			],
			"models": [
				{"name": "gemini-4-argon-high", "display_name": "Gemini 4 Argon (High)", "percentage": 0, "reset_time": "2026-12-06T15:23:35Z"}
			]
		}
	}`, updatedSec, updatedSec)
	if err := os.WriteFile(filepath.Join(accountsDir, "acc-colon-ultra.json"), []byte(colonUltra), 0o600); err != nil {
		t.Fatal(err)
	}

	// 3. FREE account with quota_summary_stale=true (no groups) and model-level weekly fallback.
	freeModels := fmt.Sprintf(`{
		"id": "acc-free-models",
		"email": "free-models@example.com",
		"quota": {
			"subscription_tier": "free-tier",
			"last_updated": %d,
			"quota_summary_stale": true,
			"models": [
				{"name": "gemini-3-flash", "display_name": "Gemini 3 Flash", "percentage": 100, "reset_time": "2026-12-06T15:23:06Z"},
				{"name": "gemini-4-hydrogen-high", "display_name": "Gemini 4 Hydrogen (High)", "percentage": 84, "reset_time": "2026-12-13T10:23:06Z"}
			]
		}
	}`, updatedSec)
	if err := os.WriteFile(filepath.Join(accountsDir, "acc-free-models.json"), []byte(freeModels), 0o600); err != nil {
		t.Fatal(err)
	}

	resp, err := GetQuotas()
	if err != nil {
		t.Fatalf("GetQuotas failed: %v", err)
	}
	byID := map[string]AccountQuota{}
	for _, a := range resp.Accounts {
		byID[a.ID] = a
	}

	pro := byID["acc-agy-pro"]
	if pro.SubscriptionTier != "PRO" {
		t.Errorf("pro tier = %q, want PRO", pro.SubscriptionTier)
	}
	if pro.UpdatedAt != updatedSec*1000 {
		t.Errorf("pro UpdatedAt = %d, want %d (unix ms)", pro.UpdatedAt, updatedSec*1000)
	}
	if pro.Gemini5h == nil || pro.Gemini5h.RemainingPercent != 9.0 || pro.Gemini5h.IsPlaceholder {
		t.Errorf("pro Gemini5h = %+v, want 9.0%% non-placeholder", pro.Gemini5h)
	}
	if pro.GeminiWeekly == nil || pro.GeminiWeekly.RemainingPercent != 77.0 || pro.GeminiWeekly.IsPlaceholder {
		t.Errorf("pro GeminiWeekly = %+v, want 77.0%% non-placeholder", pro.GeminiWeekly)
	}
	if pro.Claude5h == nil || pro.Claude5h.RemainingPercent != 59.0 || pro.Claude5h.IsPlaceholder {
		t.Errorf("pro Claude5h = %+v, want 59.0%% non-placeholder", pro.Claude5h)
	}
	if pro.ClaudeWeekly == nil || pro.ClaudeWeekly.RemainingPercent != 22.0 || pro.ClaudeWeekly.IsPlaceholder {
		t.Errorf("pro ClaudeWeekly = %+v, want 22.0%% non-placeholder", pro.ClaudeWeekly)
	}

	ultra := byID["acc-colon-ultra"]
	if ultra.SubscriptionTier != "ULTRA" {
		t.Errorf("ultra tier = %q, want ULTRA (via tier_id)", ultra.SubscriptionTier)
	}
	if ultra.Gemini5h == nil || ultra.Gemini5h.RemainingPercent != 0.0 || ultra.Gemini5h.IsPlaceholder {
		t.Errorf("ultra exhausted Gemini5h = %+v, want 0.0%% non-placeholder", ultra.Gemini5h)
	}
	if ultra.GeminiWeekly == nil || ultra.GeminiWeekly.RemainingPercent != 85.0 {
		t.Errorf("ultra GeminiWeekly = %+v, want 85.0%%", ultra.GeminiWeekly)
	}
	if ultra.Claude5h == nil || ultra.Claude5h.RemainingPercent != 40.0 {
		t.Errorf("ultra Claude5h = %+v, want 40.0%%", ultra.Claude5h)
	}
	if ultra.ClaudeWeekly == nil || ultra.ClaudeWeekly.RemainingPercent != 64.0 {
		t.Errorf("ultra ClaudeWeekly = %+v, want 64.0%%", ultra.ClaudeWeekly)
	}
	if ultra.Gemini4Argon != nil {
		t.Errorf("ultra Gemini4Argon should be suppressed when merged in Gemini group, got %+v", ultra.Gemini4Argon)
	}

	freeAcc := byID["acc-free-models"]
	if freeAcc.SubscriptionTier != "FREE" {
		t.Errorf("free tier = %q, want FREE", freeAcc.SubscriptionTier)
	}
	if freeAcc.Gemini5h != nil || freeAcc.Claude5h != nil {
		t.Errorf("free account must omit 5h buckets, got g5h=%+v c5h=%+v", freeAcc.Gemini5h, freeAcc.Claude5h)
	}
	if freeAcc.GeminiWeekly == nil || freeAcc.GeminiWeekly.RemainingPercent != 84.0 || freeAcc.GeminiWeekly.IsPlaceholder {
		t.Errorf("free GeminiWeekly = %+v, want 84.0%% from gemini-4-hydrogen-high", freeAcc.GeminiWeekly)
	}
}

func TestGetQuotas_FreshnessPrefersNewerSource(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("COCKPIT_DATA_DIR", tmpDir)
	t.Setenv("COCKPIT_TOOLS_DATA_DIR", tmpDir)
	origNow := cockpitNowFunc
	cockpitNowFunc = func() time.Time { return time.Date(2026, 12, 6, 19, 0, 0, 0, time.UTC) }
	InvalidateQuotaCache()
	t.Cleanup(func() {
		cockpitNowFunc = origNow
		InvalidateQuotaCache()
	})

	accountsJSON := `{
		"current_account_id": "acc-stored-newer",
		"accounts": [
			{"id": "acc-stored-newer", "email": "stored-newer@example.com", "name": "Stored Newer"},
			{"id": "acc-cache-newer", "email": "cache-newer@example.com", "name": "Cache Newer"}
		]
	}`
	if err := os.WriteFile(filepath.Join(tmpDir, "accounts.json"), []byte(accountsJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	accountsDir := filepath.Join(tmpDir, "accounts")
	if err := os.MkdirAll(accountsDir, 0o700); err != nil {
		t.Fatal(err)
	}
	cacheDir := filepath.Join(tmpDir, "cache", "quota_api_v1_desktop", "authorized")
	if err := os.MkdirAll(cacheDir, 0o700); err != nil {
		t.Fatal(err)
	}

	writeCache := func(email, content string) {
		h := sha256.Sum256([]byte(email))
		if err := os.WriteFile(filepath.Join(cacheDir, hex.EncodeToString(h[:])+".json"), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	oldTs := time.Date(2026, 12, 4, 0, 13, 0, 0, time.UTC)
	newTs := time.Date(2026, 12, 6, 18, 23, 35, 0, time.UTC)

	// Account A: frozen Dec 4 cache (100% Claude) vs fresh Dec 6 accounts/<id>.json (56% / 36% Claude).
	writeCache("stored-newer@example.com", fmt.Sprintf(`{
		"updatedAt": %d,
		"payload": {
			"quota_summary": {
				"groups": [{
					"buckets": [
						{"bucketId": "gemini-5h", "remainingFraction": 0.97, "resetTime": "2026-12-03T11:36:22Z"},
						{"bucketId": "gemini-weekly", "remainingFraction": 0.96, "resetTime": "2026-12-08T06:33:40Z"},
						{"bucketId": "3p-5h", "remainingFraction": 1.0, "resetTime": ""},
						{"bucketId": "3p-weekly", "remainingFraction": 1.0, "resetTime": ""}
					]
				}]
			}
		}
	}`, oldTs.UnixMilli()))
	storedNewerDoc := fmt.Sprintf(`{
		"id": "acc-stored-newer",
		"email": "stored-newer@example.com",
		"quota": {
			"subscription_tier": "g1-ultra-tier",
			"last_updated": %d,
			"quota_summary_updated_at": %d,
			"quota_summary_groups": [
				{
					"id": "gemini",
					"name": "Gemini Models",
					"windows": [
						{"id": "gemini-5h", "period": "5h", "percentage": 100, "reset_time": "2026-12-06T15:23:35Z"},
						{"id": "gemini-weekly", "period": "weekly", "percentage": 97, "reset_time": "2026-12-12T23:05:37Z"}
					]
				},
				{
					"id": "claude",
					"name": "Claude and GPT models",
					"windows": [
						{"id": "3p-5h", "period": "5h", "percentage": 56, "reset_time": "2026-12-06T13:31:00Z"},
						{"id": "3p-weekly", "period": "weekly", "percentage": 36, "reset_time": "2026-12-12T07:35:55Z"}
					]
				}
			]
		}
	}`, newTs.Unix(), newTs.Unix())
	if err := os.WriteFile(filepath.Join(accountsDir, "acc-stored-newer.json"), []byte(storedNewerDoc), 0o600); err != nil {
		t.Fatal(err)
	}

	// Account B: older Dec 4 accounts/<id>.json (90%) vs newer Dec 6 cache (98.4% + bankedResets).
	storedOlderDoc := fmt.Sprintf(`{
		"id": "acc-cache-newer",
		"email": "cache-newer@example.com",
		"quota": {
			"subscription_tier": "g1-pro-tier",
			"last_updated": %d,
			"quota_summary_updated_at": %d,
			"quota_summary_groups": [
				{
					"id": "gemini",
					"name": "Gemini Models",
					"windows": [
						{"id": "gemini-5h", "period": "5h", "percentage": 90, "reset_time": "2026-12-04T05:00:00Z"},
						{"id": "gemini-weekly", "period": "weekly", "percentage": 70, "reset_time": "2026-12-08T05:00:00Z"}
					]
				}
			]
		}
	}`, oldTs.Unix(), oldTs.Unix())
	if err := os.WriteFile(filepath.Join(accountsDir, "acc-cache-newer.json"), []byte(storedOlderDoc), 0o600); err != nil {
		t.Fatal(err)
	}
	writeCache("cache-newer@example.com", fmt.Sprintf(`{
		"updatedAt": %d,
		"payload": {
			"quota_summary": {
				"groups": [{
					"buckets": [
						{"bucketId": "gemini-5h", "remainingFraction": 0.984, "resetTime": "2026-12-06T23:00:00Z"},
						{"bucketId": "gemini-weekly", "remainingFraction": 0.769, "resetTime": "2026-12-12T23:00:00Z"}
					]
				}],
				"bankedResets": [
					{"resetId": "r1", "displayLabel": "Bonus Reset", "claimable": true, "remainingCount": 1, "bucketIds": ["gemini-5h"]}
				]
			}
		}
	}`, newTs.UnixMilli()))

	resp, err := GetQuotas()
	if err != nil {
		t.Fatalf("GetQuotas failed: %v", err)
	}
	byID := map[string]AccountQuota{}
	for _, a := range resp.Accounts {
		byID[a.ID] = a
	}

	accA := byID["acc-stored-newer"]
	if accA.Claude5h == nil || accA.Claude5h.RemainingPercent != 56.0 {
		t.Errorf("acc-stored-newer Claude5h = %+v, want 56.0%% from newer accounts/<id>.json", accA.Claude5h)
	}
	if accA.ClaudeWeekly == nil || accA.ClaudeWeekly.RemainingPercent != 36.0 {
		t.Errorf("acc-stored-newer ClaudeWeekly = %+v, want 36.0%% from newer accounts/<id>.json", accA.ClaudeWeekly)
	}
	if accA.UpdatedAt != newTs.UnixMilli() {
		t.Errorf("acc-stored-newer UpdatedAt = %d, want %d", accA.UpdatedAt, newTs.UnixMilli())
	}

	accB := byID["acc-cache-newer"]
	if accB.Gemini5h == nil || accB.Gemini5h.RemainingPercent != 98.4 {
		t.Errorf("acc-cache-newer Gemini5h = %+v, want 98.4%% from newer cache", accB.Gemini5h)
	}
	if len(accB.BankedResets) != 1 || accB.BankedResets[0].ResetID != "r1" {
		t.Errorf("acc-cache-newer BankedResets = %+v, want 1 banked reset from newer cache", accB.BankedResets)
	}
}

func TestSelectAutoSwitchCandidate_SkipsPlaceholderBackup(t *testing.T) {
	cfg := DefaultAutoSwitchConfig()
	cfg.TargetBucket = AutoSwitchBucketClaude5h
	cfg.ThresholdPercent = 10

	cur := AccountQuota{
		ID: "cur", Email: "cur@example.com", IsCurrent: true, SubscriptionTier: "PRO",
		Claude5h: &QuotaMetric{RemainingFraction: 0.05, RemainingPercent: 5},
	}
	placeholderBackup := AccountQuota{
		ID: "placeholder", Email: "placeholder@example.com", SubscriptionTier: "ULTRA",
		Claude5h: placeholderReadyMetric(), // synthetic 100% — must be skipped!
	}
	realBackup := AccountQuota{
		ID: "real", Email: "real@example.com", SubscriptionTier: "PRO",
		Claude5h: &QuotaMetric{RemainingFraction: 0.65, RemainingPercent: 65},
	}

	resp := &CockpitQuotaResponse{
		CockpitInstalled: true,
		CurrentAccount:   &cur,
		Accounts:         []AccountQuota{cur, placeholderBackup, realBackup},
	}
	chosen, pct := selectAutoSwitchCandidate(resp, cfg, 5)
	if chosen == nil || chosen.ID != "real" || pct != 65 {
		t.Fatalf("selectAutoSwitchCandidate = (%+v, %.1f), want real @ 65%% (must skip placeholder 100%%)", chosen, pct)
	}

	// Only placeholder backup available -> no eligible candidate.
	respOnlyPlaceholder := &CockpitQuotaResponse{
		CockpitInstalled: true,
		CurrentAccount:   &cur,
		Accounts:         []AccountQuota{cur, placeholderBackup},
	}
	if chosen2, _ := selectAutoSwitchCandidate(respOnlyPlaceholder, cfg, 5); chosen2 != nil {
		t.Fatalf("expected nil candidate when only placeholder backup exists, got %+v", chosen2)
	}
}

func TestGetQuotas_InactiveBackupReconcilesExpiredResetWindows(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("COCKPIT_DATA_DIR", tmpDir)
	t.Setenv("COCKPIT_TOOLS_DATA_DIR", tmpDir)

	fixedNow := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	origNow := cockpitNowFunc
	cockpitNowFunc = func() time.Time { return fixedNow }
	InvalidateQuotaCache()
	t.Cleanup(func() {
		cockpitNowFunc = origNow
		InvalidateQuotaCache()
	})

	accountsJSON := `{
		"current_account_id": "acc-active",
		"accounts": [
			{"id": "acc-active", "email": "active@example.com", "name": "Active"},
			{"id": "acc-expired", "email": "expired@example.com", "name": "Expired Backup"},
			{"id": "acc-post-reset", "email": "postreset@example.com", "name": "Post-Reset Snapshot"}
		]
	}`
	if err := os.WriteFile(filepath.Join(tmpDir, "accounts.json"), []byte(accountsJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	accountsDir := filepath.Join(tmpDir, "accounts")
	if err := os.MkdirAll(accountsDir, 0o700); err != nil {
		t.Fatal(err)
	}

	// Snapshot captured at 05:00Z, before 09:00Z reset_time (while now is 12:00Z).
	preResetSec := time.Date(2026, 12, 26, 5, 0, 0, 0, time.UTC).Unix()
	// Snapshot captured at 10:00Z, AFTER 09:00Z reset_time (e.g. lagging reset_time from upstream).
	postResetSec := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC).Unix()

	mkDoc := func(id, email string, updatedSec int64, g5hPct int, g5hReset string, gWkPct int, gWkReset string, c5hPct int, c5hReset string) string {
		return fmt.Sprintf(`{
			"id": %q,
			"email": %q,
			"quota": {
				"subscription_tier": "Google AI Ultra",
				"last_updated": %d,
				"quota_summary_updated_at": %d,
				"quota_summary_groups": [
					{
						"id": "gemini",
						"name": "Gemini Models",
						"windows": [
							{"id": "gemini-5h", "period": "5h", "percentage": %d, "reset_time": %q},
							{"id": "gemini-weekly", "period": "weekly", "percentage": %d, "reset_time": %q}
						]
					},
					{
						"id": "claude",
						"name": "Claude and GPT models",
						"windows": [
							{"id": "3p-5h", "period": "5h", "percentage": %d, "reset_time": %q},
							{"id": "3p-weekly", "period": "weekly", "percentage": 55, "reset_time": "2026-12-30T00:00:00Z"}
						]
					}
				]
			}
		}`, id, email, updatedSec, updatedSec, g5hPct, g5hReset, gWkPct, gWkReset, c5hPct, c5hReset)
	}

	// 1. Active account with expired reset_time must NOT be locally reconciled (live LS owns active).
	if err := os.WriteFile(filepath.Join(accountsDir, "acc-active.json"), []byte(mkDoc(
		"acc-active", "active@example.com", preResetSec,
		15, "2026-12-26T09:00:00Z", 70, "2026-12-29T00:00:00Z", 20, "2026-12-26T09:00:00Z",
	)), 0o600); err != nil {
		t.Fatal(err)
	}
	// 2. Inactive backup captured before expired 5h resets (09:00Z < 12:00Z), with future weekly reset.
	if err := os.WriteFile(filepath.Join(accountsDir, "acc-expired.json"), []byte(mkDoc(
		"acc-expired", "expired@example.com", preResetSec,
		0, "2026-12-26T09:00:00Z", 62, "2026-12-29T00:00:00Z", 35, "2026-12-26T08:30:00Z",
	)), 0o600); err != nil {
		t.Fatal(err)
	}
	// 3. Inactive backup captured AFTER reset_time (10:00Z >= 09:00Z) must NOT be overwritten to 100%.
	if err := os.WriteFile(filepath.Join(accountsDir, "acc-post-reset.json"), []byte(mkDoc(
		"acc-post-reset", "postreset@example.com", postResetSec,
		40, "2026-12-26T09:00:00Z", 80, "2026-12-29T00:00:00Z", 45, "2026-12-26T09:00:00Z",
	)), 0o600); err != nil {
		t.Fatal(err)
	}

	resp, err := GetQuotas("active@example.com")
	if err != nil {
		t.Fatalf("GetQuotas failed: %v", err)
	}
	byID := map[string]AccountQuota{}
	for _, a := range resp.Accounts {
		byID[a.ID] = a
	}

	active := byID["acc-active"]
	if active.Gemini5h == nil || active.Gemini5h.RemainingPercent != 15.0 {
		t.Errorf("active account should not be locally reconciled, got Gemini5h=%+v", active.Gemini5h)
	}

	expired := byID["acc-expired"]
	if expired.Gemini5h == nil || expired.Gemini5h.RemainingPercent != 100.0 || expired.Gemini5h.ResetTime != "" || expired.Gemini5h.ResetFriendly != "已就绪" || expired.Gemini5h.IsPlaceholder {
		t.Errorf("expired backup Gemini5h should replenish to 100%% ready, got %+v", expired.Gemini5h)
	}
	if expired.Claude5h == nil || expired.Claude5h.RemainingPercent != 100.0 || expired.Claude5h.ResetTime != "" || expired.Claude5h.ResetFriendly != "已就绪" || expired.Claude5h.IsPlaceholder {
		t.Errorf("expired backup Claude5h should replenish to 100%% ready, got %+v", expired.Claude5h)
	}
	if expired.GeminiWeekly == nil || expired.GeminiWeekly.RemainingPercent != 62.0 {
		t.Errorf("future weekly bucket on backup must remain 62%%, got %+v", expired.GeminiWeekly)
	}
	if expired.ClaudeWeekly == nil || expired.ClaudeWeekly.RemainingPercent != 55.0 {
		t.Errorf("future Claude weekly bucket on backup must remain 55%%, got %+v", expired.ClaudeWeekly)
	}

	postReset := byID["acc-post-reset"]
	if postReset.Gemini5h == nil || postReset.Gemini5h.RemainingPercent != 40.0 {
		t.Errorf("snapshot captured after reset_time must retain 40%%, got %+v", postReset.Gemini5h)
	}
	if postReset.Claude5h == nil || postReset.Claude5h.RemainingPercent != 45.0 {
		t.Errorf("snapshot captured after reset_time must retain 45%%, got %+v", postReset.Claude5h)
	}
}

func TestGetQuotas_StarterTierNormalizedAsFree(t *testing.T) {
	if got := NormalizeSubscriptionTier("Antigravity Starter Quota"); got != "FREE" {
		t.Fatalf("NormalizeSubscriptionTier(Antigravity Starter Quota) = %q, want FREE", got)
	}

	tmpDir := t.TempDir()
	t.Setenv("COCKPIT_DATA_DIR", tmpDir)
	t.Setenv("COCKPIT_TOOLS_DATA_DIR", tmpDir)

	fixedNow := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	origNow := cockpitNowFunc
	cockpitNowFunc = func() time.Time { return fixedNow }
	InvalidateQuotaCache()
	t.Cleanup(func() {
		cockpitNowFunc = origNow
		InvalidateQuotaCache()
	})

	accountsJSON := `{
		"current_account_id": "acc-pro",
		"accounts": [
			{"id": "acc-pro", "email": "pro@example.com", "name": "Pro"},
			{"id": "acc-starter", "email": "starter@example.com", "name": "Starter"}
		]
	}`
	if err := os.WriteFile(filepath.Join(tmpDir, "accounts.json"), []byte(accountsJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	accountsDir := filepath.Join(tmpDir, "accounts")
	if err := os.MkdirAll(accountsDir, 0o700); err != nil {
		t.Fatal(err)
	}

	updatedSec := fixedNow.Add(-5 * time.Minute).Unix()
	proDoc := fmt.Sprintf(`{"id":"acc-pro","email":"pro@example.com","quota":{"subscription_tier":"Google AI Pro","last_updated":%d}}`, updatedSec)
	starterDoc := fmt.Sprintf(`{
		"id": "acc-starter",
		"email": "starter@example.com",
		"quota": {
			"subscription_tier": "Antigravity Starter Quota",
			"tier_id": null,
			"last_updated": %d,
			"quota_summary_updated_at": %d,
			"quota_summary_groups": [
				{
					"id": "gemini",
					"name": "Gemini Models",
					"windows": [
						{"id": "gemini-weekly", "period": "weekly", "percentage": 73, "reset_time": "2026-12-30T11:37:08Z"}
					]
				}
			]
		}
	}`, updatedSec, updatedSec)
	if err := os.WriteFile(filepath.Join(accountsDir, "acc-pro.json"), []byte(proDoc), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(accountsDir, "acc-starter.json"), []byte(starterDoc), 0o600); err != nil {
		t.Fatal(err)
	}

	resp, err := GetQuotas("pro@example.com")
	if err != nil {
		t.Fatalf("GetQuotas failed: %v", err)
	}
	var starter *AccountQuota
	for i := range resp.Accounts {
		if resp.Accounts[i].ID == "acc-starter" {
			starter = &resp.Accounts[i]
			break
		}
	}
	if starter == nil {
		t.Fatal("expected acc-starter in accounts")
	}
	if starter.SubscriptionTier != "FREE" {
		t.Errorf("starter SubscriptionTier = %q, want FREE", starter.SubscriptionTier)
	}
	if starter.Gemini5h != nil || starter.Claude5h != nil {
		t.Errorf("starter FREE backup must omit 5h placeholder buckets, got g5h=%+v c5h=%+v", starter.Gemini5h, starter.Claude5h)
	}
	if starter.GeminiWeekly == nil || starter.GeminiWeekly.RemainingPercent != 73.0 {
		t.Errorf("starter GeminiWeekly = %+v, want 73.0%%", starter.GeminiWeekly)
	}
}

func TestQuotaMetric_IsPlaceholderJSONSerialization(t *testing.T) {
	placeholder := placeholderReadyMetric()
	bPlaceholder, err := json.Marshal(placeholder)
	if err != nil {
		t.Fatalf("marshal placeholder failed: %v", err)
	}
	if !strings.Contains(string(bPlaceholder), `"is_placeholder":true`) {
		t.Errorf("placeholder metric JSON must export is_placeholder:true, got %s", string(bPlaceholder))
	}

	frac := 0.75
	realMetric := makeMetric(&frac, "2030-01-01T05:00:00Z")
	bReal, err := json.Marshal(realMetric)
	if err != nil {
		t.Fatalf("marshal real metric failed: %v", err)
	}
	if strings.Contains(string(bReal), "is_placeholder") {
		t.Errorf("real metric JSON must omit is_placeholder, got %s", string(bReal))
	}
}

func TestGetQuotas_ExcludesUnswitchableCockpitBackups(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("COCKPIT_DATA_DIR", tmpDir)
	t.Setenv("COCKPIT_TOOLS_DATA_DIR", tmpDir)
	t.Setenv("MGY_ACCOUNT_BACKEND", "cockpit")
	InvalidateQuotaCache()
	t.Cleanup(InvalidateQuotaCache)

	accountsJSON := `{
		"current_account_id": "acc-active",
		"accounts": [
			{"id": "acc-active", "email": "active@example.com", "name": "Active"},
			{"id": "acc-healthy", "email": "healthy@example.com", "name": "Healthy"},
			{"id": "acc-legacy", "email": "legacy@example.com", "name": "Legacy No Token Key"},
			{"id": "acc-pending", "email": "hef@example.com", "name": "Pending OAuth"},
			{"id": "acc-empty-refresh", "email": "empty@example.com", "name": "Empty Refresh"},
			{"id": "acc-disabled", "email": "disabled@example.com", "name": "Disabled"},
			{"id": "acc-forbidden", "email": "forbidden@example.com", "name": "Forbidden"}
		]
	}`
	if err := os.WriteFile(filepath.Join(tmpDir, "accounts.json"), []byte(accountsJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	accDir := filepath.Join(tmpDir, "accounts")
	if err := os.MkdirAll(accDir, 0o700); err != nil {
		t.Fatal(err)
	}
	cacheDir := filepath.Join(tmpDir, "cache", "quota_api_v1_desktop", "authorized")
	if err := os.MkdirAll(cacheDir, 0o700); err != nil {
		t.Fatal(err)
	}

	nowSec := time.Now().Unix()
	writeAcc := func(id, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(accDir, id+".json"), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	writeAcc("acc-active", fmt.Sprintf(`{
		"id":"acc-active","email":"active@example.com","pending_oauth":true,"disabled":false,
		"token":{"access_token":"","refresh_token":""},
		"quota":{"subscription_tier":"free-tier","last_updated":%d,"quota_summary_updated_at":%d,"quota_summary_groups":[
			{"id":"gemini","windows":[{"id":"gemini-weekly","period":"weekly","percentage":0,"reset_time":"2030-01-01T17:05:00Z"}]},
			{"id":"claude","windows":[{"id":"3p-weekly","period":"weekly","percentage":100,"reset_time":""}]}
		]}
	}`, nowSec, nowSec))
	writeAcc("acc-healthy", fmt.Sprintf(`{
		"id":"acc-healthy","email":"healthy@example.com","pending_oauth":false,"disabled":false,
		"token":{"access_token":"ya29.h","refresh_token":"1//healthy"},
		"quota":{"subscription_tier":"g1-pro-tier","last_updated":%d,"quota_summary_updated_at":%d,"quota_summary_groups":[
			{"id":"gemini","windows":[{"id":"gemini-5h","period":"5h","percentage":62,"reset_time":"2030-01-01T05:00:00Z"}]}
		]}
	}`, nowSec, nowSec))
	// Minimal legacy/test fixture omitting the "token" key altogether must stay visible.
	writeAcc("acc-legacy", fmt.Sprintf(`{
		"id":"acc-legacy","email":"legacy@example.com",
		"quota":{"subscription_tier":"g1-pro-tier","last_updated":%d,"quota_summary_updated_at":%d,"quota_summary_groups":[
			{"id":"gemini","windows":[{"id":"gemini-5h","period":"5h","percentage":45,"reset_time":"2030-01-01T05:00:00Z"}]}
		]}
	}`, nowSec, nowSec))
	// Four unswitchable backup cards that previously produced synthetic 100% Ready placeholders.
	writeAcc("acc-pending", `{"id":"acc-pending","email":"hef@example.com","pending_oauth":true,"disabled":false,"token":{"access_token":"","refresh_token":""},"quota":null}`)
	writeAcc("acc-empty-refresh", `{"id":"acc-empty-refresh","email":"empty@example.com","pending_oauth":false,"disabled":false,"token":{"access_token":"ya29.old","refresh_token":""},"quota":null}`)
	writeAcc("acc-disabled", `{"id":"acc-disabled","email":"disabled@example.com","pending_oauth":false,"disabled":true,"token":{"access_token":"ya29.d","refresh_token":"1//revoked"},"quota":null}`)
	writeAcc("acc-forbidden", `{"id":"acc-forbidden","email":"forbidden@example.com","pending_oauth":false,"disabled":false,"token":{"access_token":"ya29.f","refresh_token":"1//forb"},"quota":{"is_forbidden":true}}`)

	// Even if a stale desktop cache file lingers for a pending_oauth account, it must not resurrect it.
	sum := sha256.Sum256([]byte("hef@example.com"))
	staleCachePath := filepath.Join(cacheDir, hex.EncodeToString(sum[:])+".json")
	staleCache := fmt.Sprintf(`{"updatedAt":%d,"payload":{"subscription_tier":"g1-pro-tier","quota_summary":{"groups":[{"buckets":[{"bucketId":"gemini-5h","remainingFraction":1.0,"resetTime":""}]}]}}}`, time.Now().UnixMilli())
	if err := os.WriteFile(staleCachePath, []byte(staleCache), 0o600); err != nil {
		t.Fatal(err)
	}

	resp, err := GetQuotas("active@example.com")
	if err != nil {
		t.Fatalf("GetQuotas failed: %v", err)
	}
	if resp.CurrentAccount == nil || resp.CurrentAccount.ID != "acc-active" {
		t.Fatalf("CurrentAccount = %+v, want acc-active (current account must never be filtered out)", resp.CurrentAccount)
	}

	gotIDs := make(map[string]AccountQuota, len(resp.Accounts))
	for _, acc := range resp.Accounts {
		gotIDs[acc.ID] = acc
	}
	for _, want := range []string{"acc-active", "acc-healthy", "acc-legacy"} {
		if _, ok := gotIDs[want]; !ok {
			t.Errorf("expected account %q to be present, got %v", want, gotIDs)
		}
	}
	for _, excluded := range []string{"acc-pending", "acc-empty-refresh", "acc-disabled", "acc-forbidden"} {
		if acc, found := gotIDs[excluded]; found {
			t.Errorf("unswitchable backup %q must be excluded from GetQuotas, but appeared: %+v", excluded, acc)
		}
	}

	// Once acc-pending completes OAuth in Cockpit Tools, the updated file must surface automatically.
	writeAcc("acc-pending", fmt.Sprintf(`{
		"id":"acc-pending","email":"hef@example.com","pending_oauth":false,"disabled":false,
		"token":{"access_token":"ya29.fresh","refresh_token":"1//fresh"},
		"quota":{"subscription_tier":"g1-pro-tier","last_updated":%d,"quota_summary_updated_at":%d,"quota_summary_groups":[
			{"id":"gemini","windows":[{"id":"gemini-5h","period":"5h","percentage":88,"reset_time":"2030-01-01T05:00:00Z"}]}
		]}
	}`, nowSec+10, nowSec+10))
	InvalidateQuotaCache()

	resp2, err := GetQuotas("active@example.com")
	if err != nil {
		t.Fatalf("GetQuotas after OAuth failed: %v", err)
	}
	var recovered *AccountQuota
	for i := range resp2.Accounts {
		if resp2.Accounts[i].ID == "acc-pending" {
			recovered = &resp2.Accounts[i]
			break
		}
	}
	if recovered == nil {
		t.Fatal("expected acc-pending to reappear after completing OAuth")
	}
	if recovered.Gemini5h == nil || recovered.Gemini5h.RemainingPercent != 88.0 || recovered.Gemini5h.IsPlaceholder {
		t.Errorf("recovered acc-pending Gemini5h = %+v, want real 88.0%%", recovered.Gemini5h)
	}
}

func TestGetQuotas_FreeAccountOmitsFakeClaudePlaceholderAndLiveClearsStaleClaude(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("COCKPIT_DATA_DIR", tmpDir)
	t.Setenv("COCKPIT_TOOLS_DATA_DIR", tmpDir)
	t.Setenv("MGY_ACCOUNT_BACKEND", "cockpit")
	InvalidateQuotaCache()
	t.Cleanup(InvalidateQuotaCache)

	accountsJSON := `{
		"current_account_id": "acc-free-cur",
		"accounts": [
			{"id": "acc-free-cur", "email": "free-cur@example.com", "name": "Free Cur"},
			{"id": "acc-free-bak", "email": "free-bak@example.com", "name": "Free Bak"}
		]
	}`
	if err := os.WriteFile(filepath.Join(tmpDir, "accounts.json"), []byte(accountsJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	accDir := filepath.Join(tmpDir, "accounts")
	if err := os.MkdirAll(accDir, 0o700); err != nil {
		t.Fatal(err)
	}
	nowSec := time.Now().Unix()

	// Free account with only Gemini Weekly (no Claude bucket in Cockpit storage) must NOT get a fake 100% ClaudeWeekly placeholder.
	freeCur := fmt.Sprintf(`{
		"id":"acc-free-cur","email":"free-cur@example.com",
		"token":{"access_token":"ya29.a","refresh_token":"1//a"},
		"quota":{"subscription_tier":"free-tier","last_updated":%d,"quota_summary_updated_at":%d,"quota_summary_groups":[
			{"id":"gemini","windows":[{"id":"gemini-weekly","period":"weekly","percentage":0,"reset_time":"2030-01-01T17:05:00Z"}]}
		]}
	}`, nowSec, nowSec)
	// Free backup with stale/legacy 3p-weekly: 100% on disk.
	freeBak := fmt.Sprintf(`{
		"id":"acc-free-bak","email":"free-bak@example.com",
		"token":{"access_token":"ya29.b","refresh_token":"1//b"},
		"quota":{"subscription_tier":"free-tier","last_updated":%d,"quota_summary_updated_at":%d,"quota_summary_groups":[
			{"id":"gemini","windows":[{"id":"gemini-weekly","period":"weekly","percentage":84,"reset_time":"2030-01-01T17:05:00Z"}]}
		]}
	}`, nowSec, nowSec)
	if err := os.WriteFile(filepath.Join(accDir, "acc-free-cur.json"), []byte(freeCur), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(accDir, "acc-free-bak.json"), []byte(freeBak), 0o600); err != nil {
		t.Fatal(err)
	}

	resp, err := GetQuotas("free-cur@example.com")
	if err != nil {
		t.Fatalf("GetQuotas failed: %v", err)
	}
	if resp.CurrentAccount == nil {
		t.Fatal("expected CurrentAccount")
	}
	if resp.CurrentAccount.ClaudeWeekly != nil {
		t.Fatalf("expected FREE CurrentAccount.ClaudeWeekly == nil (no fake 100%% placeholder), got %+v", resp.CurrentAccount.ClaudeWeekly)
	}
	if resp.CurrentAccount.GeminiWeekly == nil || resp.CurrentAccount.GeminiWeekly.RemainingPercent != 0.0 {
		t.Fatalf("expected FREE GeminiWeekly 0.0%%, got %+v", resp.CurrentAccount.GeminiWeekly)
	}
	for _, a := range resp.Accounts {
		if a.ID == "acc-free-bak" && a.ClaudeWeekly != nil {
			t.Fatalf("expected FREE backup ClaudeWeekly == nil, got %+v", a.ClaudeWeekly)
		}
	}

	// Even if Cockpit disk had a stale 100% 3p-weekly for a FREE account, live overlay confirming
	// only GeminiWeekly must clear ClaudeWeekly instead of preserving stale 100%.
	freeCurWithStaleClaude := fmt.Sprintf(`{
		"id":"acc-free-cur","email":"free-cur@example.com",
		"token":{"access_token":"ya29.a","refresh_token":"1//a"},
		"quota":{"subscription_tier":"free-tier","last_updated":%d,"quota_summary_updated_at":%d,"quota_summary_groups":[
			{"id":"gemini","windows":[{"id":"gemini-weekly","period":"weekly","percentage":0,"reset_time":"2030-01-01T17:05:00Z"}]},
			{"id":"claude","windows":[{"id":"3p-weekly","period":"weekly","percentage":100,"reset_time":""}]}
		]}
	}`, nowSec+5, nowSec+5)
	if err := os.WriteFile(filepath.Join(accDir, "acc-free-cur.json"), []byte(freeCurWithStaleClaude), 0o600); err != nil {
		t.Fatal(err)
	}
	InvalidateQuotaCache()

	zero := 0.0
	live := &AccountQuota{
		ID:               "live:free-cur@example.com",
		Email:            "free-cur@example.com",
		Name:             "Free Cur",
		SubscriptionTier: "FREE",
		IsCurrent:        true,
		GeminiWeekly:     makeMetric(&zero, "2030-01-01T17:05:00Z"),
		UpdatedAt:        time.Now().UnixMilli(),
	}
	mergedResp, err := BuildQuotaResponse(live, "free-cur@example.com")
	if err != nil {
		t.Fatalf("BuildQuotaResponse failed: %v", err)
	}
	if mergedResp.CurrentAccount == nil {
		t.Fatal("expected merged CurrentAccount")
	}
	if mergedResp.CurrentAccount.ClaudeWeekly != nil {
		t.Fatalf("expected live FREE overlay to clear stale disk ClaudeWeekly, got %+v", mergedResp.CurrentAccount.ClaudeWeekly)
	}
	if mergedResp.CurrentAccount.GeminiWeekly == nil || mergedResp.CurrentAccount.GeminiWeekly.RemainingPercent != 0.0 {
		t.Fatalf("expected live FREE GeminiWeekly 0.0%%, got %+v", mergedResp.CurrentAccount.GeminiWeekly)
	}
}




