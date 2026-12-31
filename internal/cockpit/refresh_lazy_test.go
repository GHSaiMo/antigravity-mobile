package cockpit

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestGetAutoRefreshInterval_RespectsDisabled(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("COCKPIT_DATA_DIR", tmpDir)
	t.Setenv("COCKPIT_TOOLS_DATA_DIR", tmpDir)

	// Missing config falls back to default.
	if got := GetAutoRefreshInterval(10 * time.Minute); got != 10*time.Minute {
		t.Fatalf("missing config = %v, want 10m", got)
	}

	// Explicit -1 disables auto-refresh (returns 0, never falls back to 10m).
	if err := SaveCockpitAutoRefreshMinutes(-1); err != nil {
		t.Fatalf("SaveCockpitAutoRefreshMinutes(-1): %v", err)
	}
	if got := GetAutoRefreshInterval(10 * time.Minute); got != 0 {
		t.Fatalf("auto_refresh_minutes=-1 returned %v, want 0 (disabled)", got)
	}

	// Positive value returns configured duration.
	if err := SaveCockpitAutoRefreshMinutes(30); err != nil {
		t.Fatalf("SaveCockpitAutoRefreshMinutes(30): %v", err)
	}
	if got := GetAutoRefreshInterval(10 * time.Minute); got != 30*time.Minute {
		t.Fatalf("auto_refresh_minutes=30 returned %v, want 30m", got)
	}
}

func TestSaveCockpitAutoRefreshMinutes_PreservesOtherFields(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("COCKPIT_DATA_DIR", tmpDir)
	t.Setenv("COCKPIT_TOOLS_DATA_DIR", tmpDir)

	cfgPath := filepath.Join(tmpDir, "config.json")
	if err := os.WriteFile(cfgPath, []byte(`{"ws_port":19528,"report_enabled":true,"custom_keep":"ok","auto_refresh_minutes":10}`), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := SaveCockpitAutoRefreshMinutes(-1); err != nil {
		t.Fatalf("SaveCockpitAutoRefreshMinutes: %v", err)
	}

	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	if got, ok := m["auto_refresh_minutes"].(float64); !ok || int(got) != -1 {
		t.Fatalf("auto_refresh_minutes = %v, want -1", m["auto_refresh_minutes"])
	}
	if m["custom_keep"] != "ok" {
		t.Fatalf("custom_keep not preserved: %v", m["custom_keep"])
	}
	if v, ok := GetCockpitAutoRefreshMinutes(); !ok || v != -1 {
		t.Fatalf("GetCockpitAutoRefreshMinutes = (%d, %v), want (-1, true)", v, ok)
	}
}

func TestParseAutoRefreshWizardInput(t *testing.T) {
	cases := []struct {
		in      string
		cur     int
		hasCur  bool
		wantVal int
		wantChg bool
		wantErr bool
	}{
		{"", 10, true, -1, true, false},
		{"y", 10, true, -1, true, false},
		{"YES", 10, true, -1, true, false},
		{"-1", 10, true, -1, true, false},
		{"off", 10, true, -1, true, false},
		{"n", 10, true, 10, false, false},
		{"30", 10, true, 30, true, false},
		{"0", 10, true, -1, true, false},
		{"abc", 10, true, 0, false, true},
	}
	for _, tc := range cases {
		gotVal, gotChg, err := parseAutoRefreshWizardInput(tc.in, tc.cur, tc.hasCur)
		if tc.wantErr {
			if err == nil {
				t.Errorf("input %q: expected error, got nil", tc.in)
			}
			continue
		}
		if err != nil {
			t.Errorf("input %q: unexpected err: %v", tc.in, err)
			continue
		}
		if gotVal != tc.wantVal || gotChg != tc.wantChg {
			t.Errorf("input %q: got (%d, %v), want (%d, %v)", tc.in, gotVal, gotChg, tc.wantVal, tc.wantChg)
		}
	}
}

func writeTestAccountCache(t *testing.T, dataDir, email string, updatedAtMs int64) {
	t.Helper()
	cacheDir := filepath.Join(dataDir, "cache", "quota_api_v1_desktop", "authorized")
	if err := os.MkdirAll(cacheDir, 0o700); err != nil {
		t.Fatal(err)
	}
	h := sha256.Sum256([]byte(email))
	path := filepath.Join(cacheDir, hex.EncodeToString(h[:])+".json")
	payload := map[string]any{
		"updatedAt": updatedAtMs,
		"payload": map[string]any{
			"quota_summary": map[string]any{
				"groups": []any{
					map[string]any{
						"buckets": []any{
							map[string]any{"bucketId": "gemini-5h", "remainingFraction": 0.9, "resetTime": "2026-12-01T00:00:00Z"},
						},
					},
				},
			},
		},
	}
	b, _ := json.Marshal(payload)
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestRefreshBackupQuotas_LazyCooldownAndManualOverride(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("COCKPIT_DATA_DIR", tmpDir)
	t.Setenv("COCKPIT_TOOLS_DATA_DIR", tmpDir)
	t.Setenv("COCKPIT_LAZY_REFRESH_COOLDOWN_SEC", "600")
	InvalidateQuotaCache()
	ResetRefreshStateForTest()

	origWS := refreshBackupAccountsViaWS
	origNow := cockpitNowFunc
	origManualDebounce := manualRefreshDebounce
	t.Cleanup(func() {
		refreshBackupAccountsViaWS = origWS
		cockpitNowFunc = origNow
		manualRefreshDebounce = origManualDebounce
		ResetRefreshStateForTest()
		InvalidateQuotaCache()
	})
	manualRefreshDebounce = 0

	accountsJSON := `{
		"current_account_id": "acc-main",
		"accounts": [
			{"id": "acc-main", "email": "main@example.com", "name": "Main"},
			{"id": "acc-b1", "email": "b1@example.com", "name": "Backup 1"},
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
	_ = os.WriteFile(filepath.Join(accDir, "acc-main.json"), []byte(`{"id":"acc-main","email":"main@example.com"}`), 0o600)
	_ = os.WriteFile(filepath.Join(accDir, "acc-b1.json"), []byte(`{"id":"acc-b1","email":"b1@example.com"}`), 0o600)
	_ = os.WriteFile(filepath.Join(accDir, "acc-disabled.json"), []byte(`{"id":"acc-disabled","email":"disabled@example.com","disabled":true}`), 0o600)
	_ = os.WriteFile(filepath.Join(accDir, "acc-forbidden.json"), []byte(`{"id":"acc-forbidden","email":"forbidden@example.com","quota":{"is_forbidden":true}}`), 0o600)

	baseNow := time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC)
	cockpitNowFunc = func() time.Time { return baseNow }

	// Active account cache is brand new (10s ago), but backup account cache is 15m old.
	// Lazy refresh must evaluate backup cache age (not active account age) and trigger refresh.
	writeTestAccountCache(t, tmpDir, "main@example.com", baseNow.Add(-10*time.Second).UnixMilli())
	writeTestAccountCache(t, tmpDir, "b1@example.com", baseNow.Add(-15*time.Minute).UnixMilli())

	var calls int32
	var receivedIDs []string
	refreshBackupAccountsViaWS = func(ids []string) (int, bool, error) {
		atomic.AddInt32(&calls, 1)
		receivedIDs = append([]string(nil), ids...)
		writeTestAccountCache(t, tmpDir, "b1@example.com", cockpitNowFunc().UnixMilli())
		return len(ids), true, nil
	}

	// 1. First lazy open: cache is 15m old (>= 10m cooldown) -> refreshes ONLY acc-b1.
	_, out1 := RefreshBackupQuotas(RefreshModeLazy, "main@example.com")
	if out1.Status != RefreshStatusRefreshed {
		t.Fatalf("first lazy status = %q, want %q (err=%v)", out1.Status, RefreshStatusRefreshed, out1.Err)
	}
	if atomic.LoadInt32(&calls) != 1 {
		t.Fatalf("expected 1 WS refresh call, got %d", calls)
	}
	if len(receivedIDs) != 1 || receivedIDs[0] != "acc-b1" {
		t.Fatalf("expected only healthy backup [acc-b1], got %v", receivedIDs)
	}

	// 2. Second lazy open 3 minutes later: inside 10m cooldown -> skipped with cooldown status.
	cockpitNowFunc = func() time.Time { return baseNow.Add(3 * time.Minute) }
	_, out2 := RefreshBackupQuotas(RefreshModeLazy, "main@example.com")
	if out2.Status != RefreshStatusCooldown {
		t.Fatalf("second lazy status = %q, want %q", out2.Status, RefreshStatusCooldown)
	}
	if out2.CooldownRemainingSec < 400 || out2.CooldownRemainingSec > 425 {
		t.Fatalf("expected ~420s remaining cooldown, got %d", out2.CooldownRemainingSec)
	}
	if atomic.LoadInt32(&calls) != 1 {
		t.Fatalf("cooldown hit must not invoke WS refresh; calls=%d", calls)
	}

	// 3. Explicit manual refresh inside cooldown: bypasses 10m lazy cooldown immediately.
	_, out3 := RefreshBackupQuotas(RefreshModeManual, "main@example.com")
	if out3.Status != RefreshStatusRefreshed {
		t.Fatalf("manual refresh status = %q, want %q", out3.Status, RefreshStatusRefreshed)
	}
	if atomic.LoadInt32(&calls) != 2 {
		t.Fatalf("expected manual refresh to invoke WS refresh; calls=%d", calls)
	}

	// 4. Lazy open 11 minutes after manual refresh: cooldown expired -> refreshes again.
	cockpitNowFunc = func() time.Time { return baseNow.Add(14 * time.Minute) }
	_, out4 := RefreshBackupQuotas(RefreshModeLazy, "main@example.com")
	if out4.Status != RefreshStatusRefreshed {
		t.Fatalf("lazy after cooldown status = %q, want %q", out4.Status, RefreshStatusRefreshed)
	}
	if atomic.LoadInt32(&calls) != 3 {
		t.Fatalf("expected 3 WS refresh calls after cooldown expiry, got %d", calls)
	}
}

func TestRefreshBackupQuotas_SingleAccountAndOfflineFallback(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("COCKPIT_DATA_DIR", tmpDir)
	t.Setenv("COCKPIT_TOOLS_DATA_DIR", tmpDir)
	InvalidateQuotaCache()
	ResetRefreshStateForTest()

	origWS := refreshBackupAccountsViaWS
	t.Cleanup(func() {
		refreshBackupAccountsViaWS = origWS
		ResetRefreshStateForTest()
		InvalidateQuotaCache()
	})

	// Single account -> no_backups, zero WS calls.
	singleJSON := `{"current_account_id":"acc-only","accounts":[{"id":"acc-only","email":"only@example.com"}]}`
	if err := os.WriteFile(filepath.Join(tmpDir, "accounts.json"), []byte(singleJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	wsCalled := false
	refreshBackupAccountsViaWS = func(ids []string) (int, bool, error) {
		wsCalled = true
		return 0, true, nil
	}
	_, out := RefreshBackupQuotas(RefreshModeManual, "only@example.com")
	if out.Status != RefreshStatusNoBackups || wsCalled {
		t.Fatalf("single account: status=%q wsCalled=%v, want no_backups & false", out.Status, wsCalled)
	}

	// Two accounts + Cockpit offline -> cockpit_offline without erroring or calling Google directly.
	twoJSON := `{"current_account_id":"acc-1","accounts":[{"id":"acc-1","email":"a1@example.com"},{"id":"acc-2","email":"a2@example.com"}]}`
	if err := os.WriteFile(filepath.Join(tmpDir, "accounts.json"), []byte(twoJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	InvalidateQuotaCache()
	ResetRefreshStateForTest()
	refreshBackupAccountsViaWS = func(ids []string) (int, bool, error) {
		return 0, false, nil
	}
	_, outOffline := RefreshBackupQuotas(RefreshModeManual, "a1@example.com")
	if outOffline.Status != RefreshStatusCockpitOffline {
		t.Fatalf("offline status = %q, want %q", outOffline.Status, RefreshStatusCockpitOffline)
	}
	if outOffline.Err != nil {
		t.Fatalf("offline fallback should degrade cleanly without error, got %v", outOffline.Err)
	}
}

func TestRefreshBackupAccountsViaWSImpl_WireProtocol(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("COCKPIT_DATA_DIR", tmpDir)
	t.Setenv("COCKPIT_TOOLS_DATA_DIR", tmpDir)
	InvalidatePortCache()

	const wantToken = "test-ws-automation-secret-token"
	var seenAccountIDs []string

	upgrader := websocket.Upgrader{CheckOrigin: func(r *http.Request) bool { return true }}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()

		// Send an unrelated event first to verify client ignores broadcasts.
		_ = conn.WriteJSON(map[string]any{
			"type":    "event.ready",
			"payload": map[string]any{"version": "1.5.3"},
		})

		for {
			_, raw, err := conn.ReadMessage()
			if err != nil {
				return
			}
			var env struct {
				Type    string              `json:"type"`
				Payload wsAutomationRequest `json:"payload"`
			}
			if err := json.Unmarshal(raw, &env); err != nil {
				t.Errorf("unmarshal request: %v", err)
				return
			}
			if env.Type != "request.automation" {
				t.Errorf("type = %q, want request.automation", env.Type)
			}
			if env.Payload.Version != 1 || env.Payload.AuthToken != wantToken {
				t.Errorf("unexpected version/token: v=%d tok=%q", env.Payload.Version, env.Payload.AuthToken)
			}
			if env.Payload.Command.Operation != "quota" || env.Payload.Command.Platform != "antigravity" || !env.Payload.Command.Refresh {
				t.Errorf("unexpected command: %+v", env.Payload.Command)
			}
			seenAccountIDs = append(seenAccountIDs, env.Payload.Command.AccountID)

			status := "ok"
			if env.Payload.Command.AccountID == "backup-bad" {
				status = "error"
			}
			_ = conn.WriteJSON(map[string]any{
				"type": "response.automation",
				"payload": map[string]any{
					"version":   1,
					"requestId": env.Payload.RequestID,
					"status":    status,
					"code":      "quota_refresh_failed",
					"message":   "simulated single-account failure",
				},
			})
		}
	}))
	defer srv.Close()

	u, _ := url.Parse(srv.URL)
	_, portStr, _ := net.SplitHostPort(u.Host)
	wsPort, _ := strconv.Atoi(portStr)

	serverInfo := CockpitServerInfo{
		WsPort:            wsPort,
		Version:           "1.5.3",
		PID:               os.Getpid(),
		AuthToken:         wantToken,
		AutomationVersion: 1,
	}
	b, _ := json.Marshal(serverInfo)
	if err := os.WriteFile(filepath.Join(tmpDir, "server.json"), b, 0o600); err != nil {
		t.Fatal(err)
	}

	refreshed, supported, err := refreshBackupAccountsViaWSImpl([]string{"backup-1", "backup-bad", "backup-2"})
	if err != nil {
		t.Fatalf("refreshBackupAccountsViaWSImpl error: %v", err)
	}
	if !supported {
		t.Fatalf("expected automation supported=true")
	}
	if refreshed != 2 {
		t.Fatalf("refreshed = %d, want 2 (1 simulated failure should not abort remaining backups)", refreshed)
	}
	if len(seenAccountIDs) != 3 || seenAccountIDs[0] != "backup-1" || seenAccountIDs[1] != "backup-bad" || seenAccountIDs[2] != "backup-2" {
		t.Fatalf("unexpected serial order: %v", seenAccountIDs)
	}
}

func TestRefreshBackupQuotas_LazyCooldownUsesStoredAccountQuota(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("COCKPIT_DATA_DIR", tmpDir)
	t.Setenv("COCKPIT_TOOLS_DATA_DIR", tmpDir)
	t.Setenv("COCKPIT_LAZY_REFRESH_COOLDOWN_SEC", "600")
	InvalidateQuotaCache()
	ResetRefreshStateForTest()

	origWS := refreshBackupAccountsViaWS
	origNow := cockpitNowFunc
	origManualDebounce := manualRefreshDebounce
	t.Cleanup(func() {
		refreshBackupAccountsViaWS = origWS
		cockpitNowFunc = origNow
		manualRefreshDebounce = origManualDebounce
		ResetRefreshStateForTest()
		InvalidateQuotaCache()
	})
	manualRefreshDebounce = 0

	accountsJSON := `{
		"current_account_id": "acc-main",
		"accounts": [
			{"id": "acc-main", "email": "main@example.com", "name": "Main"},
			{"id": "acc-b1", "email": "b1@example.com", "name": "Backup 1"}
		]
	}`
	if err := os.WriteFile(filepath.Join(tmpDir, "accounts.json"), []byte(accountsJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	accDir := filepath.Join(tmpDir, "accounts")
	if err := os.MkdirAll(accDir, 0o700); err != nil {
		t.Fatal(err)
	}

	writeStoredQuota := func(id, email string, lastUpdatedSec int64, gemini5hPct int, stale bool) {
		doc := map[string]any{
			"id":    id,
			"email": email,
			"quota": map[string]any{
				"subscription_tier":        "g1-pro-tier",
				"last_updated":             lastUpdatedSec,
				"quota_summary_updated_at": lastUpdatedSec,
				"quota_data_stale":         stale,
				"quota_summary_groups": []any{
					map[string]any{
						"id":   "gemini",
						"name": "Gemini Models",
						"windows": []any{
							map[string]any{"id": "gemini-5h", "period": "5h", "percentage": gemini5hPct, "reset_time": "2026-12-06T20:00:00Z"},
							map[string]any{"id": "gemini-weekly", "period": "weekly", "percentage": 80, "reset_time": "2026-12-12T20:00:00Z"},
						},
					},
				},
			},
		}
		b, _ := json.Marshal(doc)
		if err := os.WriteFile(filepath.Join(accDir, id+".json"), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	baseNow := time.Date(2026, 12, 6, 18, 30, 0, 0, time.UTC)
	cockpitNowFunc = func() time.Time { return baseNow }

	// No legacy cache/quota_api_v1_desktop/authorized/ exists at all.
	// Backup account was refreshed in accounts/acc-b1.json 2 minutes ago -> must hit cooldown!
	writeStoredQuota("acc-main", "main@example.com", baseNow.Add(-1*time.Minute).Unix(), 50, false)
	writeStoredQuota("acc-b1", "b1@example.com", baseNow.Add(-2*time.Minute).Unix(), 42, false)

	var wsCalls int32
	refreshBackupAccountsViaWS = func(ids []string) (int, bool, error) {
		atomic.AddInt32(&wsCalls, 1)
		// Simulate Cockpit Tools v1.5.9 writing fresh quota ONLY to accounts/acc-b1.json.
		writeStoredQuota("acc-b1", "b1@example.com", cockpitNowFunc().Unix(), 37, false)
		return len(ids), true, nil
	}

	quotas1, out1 := RefreshBackupQuotas(RefreshModeLazy, "main@example.com")
	if out1.Status != RefreshStatusCooldown {
		t.Fatalf("recent stored account quota should trigger cooldown, got status=%q (wsCalls=%d)", out1.Status, wsCalls)
	}
	if out1.CooldownRemainingSec < 460 || out1.CooldownRemainingSec > 490 {
		t.Fatalf("expected ~480s remaining cooldown, got %d", out1.CooldownRemainingSec)
	}
	if atomic.LoadInt32(&wsCalls) != 0 {
		t.Fatalf("expected 0 WS calls during cooldown, got %d", wsCalls)
	}
	if quotas1 == nil || len(quotas1.Accounts) != 2 || quotas1.Accounts[1].Gemini5h == nil || quotas1.Accounts[1].Gemini5h.RemainingPercent != 42.0 {
		t.Fatalf("expected backup real stored quota 42%% during cooldown, got %+v", quotas1)
	}

	// Advance past 10m cooldown -> WS refresh runs and updates ONLY accounts/acc-b1.json -> GetQuotas returns 37%!
	cockpitNowFunc = func() time.Time { return baseNow.Add(9 * time.Minute) }
	quotas2, out2 := RefreshBackupQuotas(RefreshModeLazy, "main@example.com")
	if out2.Status != RefreshStatusRefreshed {
		t.Fatalf("after cooldown expiry expected refreshed, got %q (err=%v)", out2.Status, out2.Err)
	}
	if atomic.LoadInt32(&wsCalls) != 1 {
		t.Fatalf("expected 1 WS call after cooldown expiry, got %d", wsCalls)
	}
	if quotas2 == nil || len(quotas2.Accounts) != 2 || quotas2.Accounts[1].Gemini5h == nil || quotas2.Accounts[1].Gemini5h.RemainingPercent != 37.0 {
		t.Fatalf("expected updated backup quota 37%% from accounts/acc-b1.json after refresh, got %+v", quotas2)
	}

	// Verify quota_data_stale=true does NOT suppress lazy refresh after a fresh restart (zero in-memory state).
	ResetRefreshStateForTest()
	InvalidateQuotaCache()
	cockpitNowFunc = func() time.Time { return baseNow.Add(30 * time.Minute) }
	writeStoredQuota("acc-b1", "b1@example.com", cockpitNowFunc().Add(-1*time.Minute).Unix(), 37, true)
	_, out3 := RefreshBackupQuotas(RefreshModeLazy, "main@example.com")
	if out3.Status != RefreshStatusRefreshed {
		t.Fatalf("stale stored quota must not trigger cooldown, got %q", out3.Status)
	}
	if atomic.LoadInt32(&wsCalls) != 2 {
		t.Fatalf("expected 2nd WS call when stored quota is stale, got %d", wsCalls)
	}
}

func TestRefreshBackupQuotas_AccountSwitchClearsCooldownForOutgoingAccount(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("COCKPIT_DATA_DIR", tmpDir)
	t.Setenv("COCKPIT_TOOLS_DATA_DIR", tmpDir)
	t.Setenv("COCKPIT_LAZY_REFRESH_COOLDOWN_SEC", "600")
	InvalidateQuotaCache()
	ResetRefreshStateForTest()

	origWS := refreshBackupAccountsViaWS
	origNow := cockpitNowFunc
	origManualDebounce := manualRefreshDebounce
	t.Cleanup(func() {
		refreshBackupAccountsViaWS = origWS
		cockpitNowFunc = origNow
		manualRefreshDebounce = origManualDebounce
		ResetRefreshStateForTest()
		InvalidateQuotaCache()
	})
	manualRefreshDebounce = 0

	accountsJSON := `{
		"current_account_id": "acc-a",
		"accounts": [
			{"id": "acc-a", "email": "a@example.com", "name": "Account A"},
			{"id": "acc-b", "email": "b@example.com", "name": "Account B"}
		]
	}`
	if err := os.WriteFile(filepath.Join(tmpDir, "accounts.json"), []byte(accountsJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	accDir := filepath.Join(tmpDir, "accounts")
	if err := os.MkdirAll(accDir, 0o700); err != nil {
		t.Fatal(err)
	}
	writeStored := func(id, email string, updatedSec int64, pct int) {
		doc := map[string]any{
			"id":    id,
			"email": email,
			"quota": map[string]any{
				"subscription_tier":        "Google AI Pro",
				"last_updated":             updatedSec,
				"quota_summary_updated_at": updatedSec,
				"quota_summary_groups": []any{
					map[string]any{
						"id": "gemini",
						"windows": []any{
							map[string]any{"id": "gemini-5h", "period": "5h", "percentage": pct, "reset_time": "2026-12-27T00:00:00Z"},
						},
					},
				},
			},
		}
		b, _ := json.Marshal(doc)
		if err := os.WriteFile(filepath.Join(accDir, id+".json"), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	baseNow := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	cockpitNowFunc = func() time.Time { return baseNow }

	// Both accounts start with stale 2-hour-old disk snapshots.
	writeStored("acc-a", "a@example.com", baseNow.Add(-2*time.Hour).Unix(), 100)
	writeStored("acc-b", "b@example.com", baseNow.Add(-2*time.Hour).Unix(), 90)

	var lastRefreshedIDs []string
	var wsCalls int32
	refreshBackupAccountsViaWS = func(ids []string) (int, bool, error) {
		atomic.AddInt32(&wsCalls, 1)
		lastRefreshedIDs = append([]string(nil), ids...)
		for _, id := range ids {
			if id == "acc-b" {
				writeStored("acc-b", "b@example.com", cockpitNowFunc().Unix(), 88)
			} else if id == "acc-a" {
				writeStored("acc-a", "a@example.com", cockpitNowFunc().Unix(), 15)
			}
		}
		return len(ids), true, nil
	}

	// 1. User opens quota sheet while A is active -> lazy refresh updates B and sets lastBackupRefreshAt.
	_, out1 := RefreshBackupQuotas(RefreshModeLazy, "a@example.com")
	if out1.Status != RefreshStatusRefreshed {
		t.Fatalf("step 1 status = %q, want %q", out1.Status, RefreshStatusRefreshed)
	}
	if len(lastRefreshedIDs) != 1 || lastRefreshedIDs[0] != "acc-b" {
		t.Fatalf("step 1 refreshed %v, want [acc-b]", lastRefreshedIDs)
	}

	// 2. One minute later user switches from A -> B (bumps account epoch).
	// A is now the inactive second account with its 2-hour-old stale disk snapshot!
	cockpitNowFunc = func() time.Time { return baseNow.Add(1 * time.Minute) }
	BumpAccountEpoch()
	InvalidateQuotaCache()

	// 3. Lazy refresh on B must NOT be blocked by the pre-switch lastBackupRefreshAt cooldown;
	// it must refresh the newly inactive A immediately.
	quotas2, out2 := RefreshBackupQuotas(RefreshModeLazy, "b@example.com")
	if out2.Status != RefreshStatusRefreshed {
		t.Fatalf("post-switch lazy refresh status = %q, want %q (pre-switch cooldown must be cleared)", out2.Status, RefreshStatusRefreshed)
	}
	if atomic.LoadInt32(&wsCalls) != 2 {
		t.Fatalf("expected 2 WS calls across switch, got %d", wsCalls)
	}
	if len(lastRefreshedIDs) != 1 || lastRefreshedIDs[0] != "acc-a" {
		t.Fatalf("post-switch refreshed %v, want [acc-a]", lastRefreshedIDs)
	}
	if quotas2 == nil || len(quotas2.Accounts) != 2 || quotas2.Accounts[1].ID != "acc-a" || quotas2.Accounts[1].Gemini5h == nil || quotas2.Accounts[1].Gemini5h.RemainingPercent != 15.0 {
		t.Fatalf("expected newly inactive acc-a refreshed to 15%%, got %+v", quotas2)
	}
}

func TestRefreshBackupQuotas_OldestBackupDrivesLazyCooldownAndExpiredResetRefreshes(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("COCKPIT_DATA_DIR", tmpDir)
	t.Setenv("COCKPIT_TOOLS_DATA_DIR", tmpDir)
	t.Setenv("COCKPIT_LAZY_REFRESH_COOLDOWN_SEC", "600")
	InvalidateQuotaCache()
	ResetRefreshStateForTest()

	origWS := refreshBackupAccountsViaWS
	origNow := cockpitNowFunc
	origManualDebounce := manualRefreshDebounce
	t.Cleanup(func() {
		refreshBackupAccountsViaWS = origWS
		cockpitNowFunc = origNow
		manualRefreshDebounce = origManualDebounce
		ResetRefreshStateForTest()
		InvalidateQuotaCache()
	})
	manualRefreshDebounce = 0

	accountsJSON := `{
		"current_account_id": "acc-main",
		"accounts": [
			{"id": "acc-main", "email": "main@example.com", "name": "Main"},
			{"id": "acc-fresh", "email": "fresh@example.com", "name": "Fresh Backup"},
			{"id": "acc-stale", "email": "stale@example.com", "name": "Stale Backup"}
		]
	}`
	if err := os.WriteFile(filepath.Join(tmpDir, "accounts.json"), []byte(accountsJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	accDir := filepath.Join(tmpDir, "accounts")
	if err := os.MkdirAll(accDir, 0o700); err != nil {
		t.Fatal(err)
	}
	writeStored := func(id, email string, updatedSec int64, pct int, resetISO string) {
		doc := map[string]any{
			"id":    id,
			"email": email,
			"quota": map[string]any{
				"subscription_tier":        "Google AI Pro",
				"last_updated":             updatedSec,
				"quota_summary_updated_at": updatedSec,
				"quota_summary_groups": []any{
					map[string]any{
						"id": "gemini",
						"windows": []any{
							map[string]any{"id": "gemini-5h", "period": "5h", "percentage": pct, "reset_time": resetISO},
						},
					},
				},
			},
		}
		b, _ := json.Marshal(doc)
		if err := os.WriteFile(filepath.Join(accDir, id+".json"), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	baseNow := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	cockpitNowFunc = func() time.Time { return baseNow }

	// Case 1: One fresh backup (2m old) + one stale backup (25m old) -> oldest backup is 25m old,
	// so lazy refresh MUST run instead of letting the fresh backup starve the stale one.
	writeStored("acc-main", "main@example.com", baseNow.Add(-1*time.Minute).Unix(), 80, "2026-12-26T16:00:00Z")
	writeStored("acc-fresh", "fresh@example.com", baseNow.Add(-2*time.Minute).Unix(), 90, "2026-12-26T16:00:00Z")
	writeStored("acc-stale", "stale@example.com", baseNow.Add(-25*time.Minute).Unix(), 50, "2026-12-26T16:00:00Z")

	var wsCalls int32
	refreshBackupAccountsViaWS = func(ids []string) (int, bool, error) {
		atomic.AddInt32(&wsCalls, 1)
		return len(ids), true, nil
	}

	_, out1 := RefreshBackupQuotas(RefreshModeLazy, "main@example.com")
	if out1.Status != RefreshStatusRefreshed || atomic.LoadInt32(&wsCalls) != 1 {
		t.Fatalf("expected stale second backup to trigger lazy refresh, got status=%q calls=%d", out1.Status, wsCalls)
	}

	// Case 2: Fresh start where BOTH backups were updated 3 minutes ago, but acc-stale had a
	// reset_time 1 minute ago (11:59Z < 12:00Z) with <100% remaining -> must bypass disk cooldown and refresh.
	ResetRefreshStateForTest()
	InvalidateQuotaCache()
	writeStored("acc-fresh", "fresh@example.com", baseNow.Add(-3*time.Minute).Unix(), 90, "2026-12-26T16:00:00Z")
	writeStored("acc-stale", "stale@example.com", baseNow.Add(-3*time.Minute).Unix(), 20, "2026-12-26T11:59:00Z")

	_, out2 := RefreshBackupQuotas(RefreshModeLazy, "main@example.com")
	if out2.Status != RefreshStatusRefreshed || atomic.LoadInt32(&wsCalls) != 2 {
		t.Fatalf("expected unrefreshed expired reset_time to trigger lazy refresh, got status=%q calls=%d", out2.Status, wsCalls)
	}
}

func TestRefreshBackupAccountsViaWSImpl_TimeoutContinuesRemainingBackups(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("COCKPIT_DATA_DIR", tmpDir)
	t.Setenv("COCKPIT_TOOLS_DATA_DIR", tmpDir)
	InvalidatePortCache()

	origTimeout := wsAutomationPerAccountTimeout
	wsAutomationPerAccountTimeout = 120 * time.Millisecond
	t.Cleanup(func() {
		wsAutomationPerAccountTimeout = origTimeout
		InvalidatePortCache()
	})

	const wantToken = "test-ws-timeout-token"
	var seenAccountIDs []string
	var seenMu sync.Mutex

	upgrader := websocket.Upgrader{CheckOrigin: func(r *http.Request) bool { return true }}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()

		for {
			_, raw, err := conn.ReadMessage()
			if err != nil {
				return
			}
			var env struct {
				Type    string              `json:"type"`
				Payload wsAutomationRequest `json:"payload"`
			}
			if err := json.Unmarshal(raw, &env); err != nil {
				return
			}
			seenMu.Lock()
			seenAccountIDs = append(seenAccountIDs, env.Payload.Command.AccountID)
			seenMu.Unlock()

			// Simulate a hung agy CLI on backup-hang (never replies before client timeout).
			if env.Payload.Command.AccountID == "backup-hang" {
				time.Sleep(400 * time.Millisecond)
				return
			}
			_ = conn.WriteJSON(map[string]any{
				"type": "response.automation",
				"payload": map[string]any{
					"version":   1,
					"requestId": env.Payload.RequestID,
					"status":    "ok",
				},
			})
		}
	}))
	defer srv.Close()

	u, _ := url.Parse(srv.URL)
	_, portStr, _ := net.SplitHostPort(u.Host)
	wsPort, _ := strconv.Atoi(portStr)

	serverInfo := CockpitServerInfo{
		WsPort:            wsPort,
		Version:           "1.6.9",
		PID:               os.Getpid(),
		AuthToken:         wantToken,
		AutomationVersion: 1,
	}
	b, _ := json.Marshal(serverInfo)
	if err := os.WriteFile(filepath.Join(tmpDir, "server.json"), b, 0o600); err != nil {
		t.Fatal(err)
	}

	refreshed, supported, err := refreshBackupAccountsViaWSImpl([]string{"backup-1", "backup-hang", "backup-2"})
	if err != nil {
		t.Fatalf("refreshBackupAccountsViaWSImpl unexpected error when 2/3 backups succeeded: %v", err)
	}
	if !supported {
		t.Fatalf("expected supported=true")
	}
	if refreshed != 2 {
		t.Fatalf("refreshed = %d, want 2 (hung backup must not abort remaining backups)", refreshed)
	}
	seenMu.Lock()
	gotIDs := append([]string(nil), seenAccountIDs...)
	seenMu.Unlock()
	if len(gotIDs) != 3 || gotIDs[0] != "backup-1" || gotIDs[1] != "backup-hang" || gotIDs[2] != "backup-2" {
		t.Fatalf("unexpected seen account IDs: %v", gotIDs)
	}
}

func TestRefreshBackupQuotas_SkipsPendingOAuthAndPreservesCooldown(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("COCKPIT_DATA_DIR", tmpDir)
	t.Setenv("COCKPIT_TOOLS_DATA_DIR", tmpDir)
	t.Setenv("COCKPIT_LAZY_REFRESH_COOLDOWN_SEC", "600")
	t.Setenv("MGY_ACCOUNT_BACKEND", "cockpit")
	InvalidateQuotaCache()
	ResetRefreshStateForTest()

	origWS := refreshBackupAccountsViaWS
	origNow := cockpitNowFunc
	origManualDebounce := manualRefreshDebounce
	t.Cleanup(func() {
		refreshBackupAccountsViaWS = origWS
		cockpitNowFunc = origNow
		manualRefreshDebounce = origManualDebounce
		ResetRefreshStateForTest()
		InvalidateQuotaCache()
	})
	manualRefreshDebounce = 0

	accountsJSON := `{
		"current_account_id": "acc-main",
		"accounts": [
			{"id": "acc-main", "email": "main@example.com", "name": "Main"},
			{"id": "acc-b1", "email": "b1@example.com", "name": "Healthy Backup"},
			{"id": "acc-pending", "email": "hef@example.com", "name": "Pending OAuth"},
			{"id": "acc-empty-tok", "email": "empty@example.com", "name": "Empty Refresh"}
		]
	}`
	if err := os.WriteFile(filepath.Join(tmpDir, "accounts.json"), []byte(accountsJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	accDir := filepath.Join(tmpDir, "accounts")
	if err := os.MkdirAll(accDir, 0o700); err != nil {
		t.Fatal(err)
	}
	baseNow := time.Date(2026, 12, 31, 10, 30, 0, 0, time.UTC)
	cockpitNowFunc = func() time.Time { return baseNow }

	// acc-b1 was refreshed 2 minutes ago (well inside 10-minute lazy cooldown).
	freshSec := baseNow.Add(-2 * time.Minute).Unix()
	_ = os.WriteFile(filepath.Join(accDir, "acc-main.json"), []byte(`{"id":"acc-main","email":"main@example.com","token":{"refresh_token":"1//main"}}`), 0o600)
	_ = os.WriteFile(filepath.Join(accDir, "acc-b1.json"), []byte(fmt.Sprintf(`{
		"id":"acc-b1",
		"email":"b1@example.com",
		"pending_oauth":false,
		"disabled":false,
		"token":{"access_token":"ya29.b1","refresh_token":"1//b1"},
		"quota":{
			"subscription_tier":"g1-pro-tier",
			"last_updated":%d,
			"quota_summary_updated_at":%d,
			"quota_summary_groups":[
				{"id":"gemini","windows":[{"id":"gemini-5h","period":"5h","percentage":80,"reset_time":"2026-12-31T15:00:00Z"}]}
			]
		}
	}`, freshSec, freshSec)), 0o600)
	// Unauthenticated cards have zero quota data and must NOT zero out oldestCacheAt or be sent to WS.
	_ = os.WriteFile(filepath.Join(accDir, "acc-pending.json"), []byte(`{"id":"acc-pending","email":"hef@example.com","pending_oauth":true,"disabled":false,"token":{"access_token":"","refresh_token":""},"quota":null}`), 0o600)
	_ = os.WriteFile(filepath.Join(accDir, "acc-empty-tok.json"), []byte(`{"id":"acc-empty-tok","email":"empty@example.com","pending_oauth":false,"disabled":false,"token":{"access_token":"expired","refresh_token":"   "},"quota":null}`), 0o600)

	var wsCalls int32
	var seenIDs []string
	refreshBackupAccountsViaWS = func(ids []string) (int, bool, error) {
		atomic.AddInt32(&wsCalls, 1)
		seenIDs = append([]string(nil), ids...)
		return len(ids), true, nil
	}

	// 1. Lazy refresh must hit cooldown (acc-b1 is fresh; unauth backups must not poison oldestCacheAt).
	_, lazyOut := RefreshBackupQuotas(RefreshModeLazy, "main@example.com")
	if lazyOut.Status != RefreshStatusCooldown {
		t.Fatalf("lazy refresh status = %q, want %q (unauth backup poisoned cooldown)", lazyOut.Status, RefreshStatusCooldown)
	}
	if atomic.LoadInt32(&wsCalls) != 0 {
		t.Fatalf("expected 0 WS refresh calls during cooldown, got %d (ids=%v)", wsCalls, seenIDs)
	}

	// 2. Manual refresh must target ONLY acc-b1, excluding pending_oauth and empty refresh_token cards.
	_, manualOut := RefreshBackupQuotas(RefreshModeManual, "main@example.com")
	if manualOut.Status != RefreshStatusRefreshed {
		t.Fatalf("manual refresh status = %q, want %q", manualOut.Status, RefreshStatusRefreshed)
	}
	if atomic.LoadInt32(&wsCalls) != 1 || len(seenIDs) != 1 || seenIDs[0] != "acc-b1" {
		t.Fatalf("manual refresh WS calls=%d ids=%v, want 1 call with [acc-b1]", wsCalls, seenIDs)
	}
}

