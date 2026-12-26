package cockpit

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"antigravity-mobile/internal/testutil"
)

func TestWave6_QuotaWarmupRejectsPlaceholderStaleAndEmailMismatch(t *testing.T) {
	isolateQuotaWarmupTestEnv(t)

	enabled := true
	if _, err := UpdateQuotaWarmupConfig(QuotaWarmupConfigPatch{Enabled: &enabled}); err != nil {
		t.Fatalf("enable warmup: %v", err)
	}

	baseTime := time.Date(2026, 12, 26, 9, 0, 0, 0, time.Local)
	calls := 0
	rt := QuotaWarmupRuntime{
		Now: func() time.Time { return baseTime },
		ExecuteWarmup: func(_ context.Context, modelID string) (QuotaWarmupExecResult, error) {
			calls++
			return QuotaWarmupExecResult{ModelID: modelID, CleanupOK: true}, nil
		},
	}

	// Placeholder and cached-fallback 5h metrics must never be considered idle.
	if isGemini5hWindowIdle(&QuotaMetric{RemainingPercent: 100, IsPlaceholder: true}, baseTime) {
		t.Fatal("placeholder 5h metric must not be treated as idle")
	}
	if isGemini5hWindowIdle(&QuotaMetric{RemainingPercent: 100, IsCachedFallback: true}, baseTime) {
		t.Fatal("cached-fallback 5h metric must not be treated as idle")
	}

	// 1. Empty liveEmail -> watching, 0 warmups.
	qValid := &CockpitQuotaResponse{
		CurrentAccount: &AccountQuota{
			Email:            "user@example.com",
			SubscriptionTier: "PRO",
			Gemini5h:         &QuotaMetric{RemainingPercent: 100},
			GeminiWeekly:     &QuotaMetric{RemainingPercent: 80},
		},
	}
	if st := EvaluateQuotaWarmup(context.Background(), qValid, "", rt); st.State != "watching" || calls != 0 {
		t.Fatalf("empty liveEmail: st=%+v calls=%d", st, calls)
	}

	// 2. Mismatched liveEmail -> watching (active_email_mismatch), 0 warmups.
	if st := EvaluateQuotaWarmup(context.Background(), qValid, "other@example.com", rt); st.State != "watching" || st.Reason != "active_email_mismatch" || calls != 0 {
		t.Fatalf("mismatched liveEmail: st=%+v calls=%d", st, calls)
	}

	// 3. Placeholder Gemini5h -> watching, 0 warmups.
	qPlaceholder5h := &CockpitQuotaResponse{
		CurrentAccount: &AccountQuota{
			Email:            "user@example.com",
			SubscriptionTier: "PRO",
			Gemini5h:         &QuotaMetric{RemainingPercent: 100, IsPlaceholder: true},
			GeminiWeekly:     &QuotaMetric{RemainingPercent: 80},
		},
	}
	if st := EvaluateQuotaWarmup(context.Background(), qPlaceholder5h, "user@example.com", rt); st.State != "watching" || calls != 0 {
		t.Fatalf("placeholder 5h: st=%+v calls=%d", st, calls)
	}

	// 4. CachedFallback GeminiWeekly -> watching, 0 warmups (when MinWeeklyRemainingPct > 0).
	qFallbackWeekly := &CockpitQuotaResponse{
		CurrentAccount: &AccountQuota{
			Email:            "user@example.com",
			SubscriptionTier: "PRO",
			Gemini5h:         &QuotaMetric{RemainingPercent: 100},
			GeminiWeekly:     &QuotaMetric{RemainingPercent: 80, IsCachedFallback: true},
		},
	}
	if st := EvaluateQuotaWarmup(context.Background(), qFallbackWeekly, "user@example.com", rt); st.State != "watching" || calls != 0 {
		t.Fatalf("cached fallback weekly: st=%+v calls=%d", st, calls)
	}
}

func TestWave6_VerifyAndQueryReportRejectsUnownedPort(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	port := srv.Listener.Addr().(*net.TCPAddr).Port
	origCheck := checkPortOwnerFn
	origFind := findCockpitPIDsFn
	checkPortOwnerFn = func(int, []int) bool { return false }
	findCockpitPIDsFn = func() []int { return nil }
	t.Cleanup(func() {
		checkPortOwnerFn = origCheck
		findCockpitPIDsFn = origFind
	})

	if err := verifyAndQueryReport(port, "super-secret-report-token"); err == nil {
		t.Fatal("expected verifyAndQueryReport to reject unowned local port")
	}
	if hits.Load() != 0 {
		t.Fatalf("unowned port received %d HTTP requests (report_token leaked!)", hits.Load())
	}
}

func TestWave6_ParseWindowsTasklistCockpitPIDsExactImageMatch(t *testing.T) {
	csvOut := strings.Join([]string{
		`"cockpit-tools.exe","1234","Console","1","45,120 K"`,
		`"COCKPIT-TOOLS.EXE","2345","Console","1","45,120 K"`,
		`"evil-cockpit-tools.exe","5678","Console","1","12,000 K"`,
		`"cockpit-tools-helper.exe","6789","Console","1","12,000 K"`,
		`"cockpit-tools.exe","1234","Console","1","45,120 K"`,
		`INFO: No tasks are running which match the specified criteria.`,
	}, "\r\n")

	pids := parseWindowsTasklistCockpitPIDs([]byte(csvOut))
	if len(pids) != 2 || pids[0] != 1234 || pids[1] != 2345 {
		t.Fatalf("parseWindowsTasklistCockpitPIDs = %v, want [1234 2345]", pids)
	}
}

func TestWave6_AutoSwitchUsesPostSwitchTimestampForCooldown(t *testing.T) {
	home := testutil.TempHome(t)
	t.Setenv("MULTIGRAVITY_DATA_DIR", filepath.Join(home, ".multigravity"))
	ResetAutoSwitchForTest()
	t.Cleanup(ResetAutoSwitchForTest)

	enabled := true
	threshold := 20.0
	cooldown := 30
	debounce := 0
	waitIdle := false
	if _, err := UpdateAutoSwitchConfig(AutoSwitchConfigPatch{
		Enabled:          &enabled,
		ThresholdPercent: &threshold,
		CooldownSec:      &cooldown,
		DebounceSec:      &debounce,
		WaitUntilIdle:    &waitIdle,
	}); err != nil {
		t.Fatalf("UpdateAutoSwitchConfig: %v", err)
	}

	curTime := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	switchCalls := 0
	rt := AutoSwitchRuntime{
		Now: func() time.Time { return curTime },
		SwitchAccount: func(accountID string) error {
			switchCalls++
			// Simulate a slow 45s switch (exceeds 30s CooldownSec!) that fails.
			curTime = curTime.Add(45 * time.Second)
			return errors.New("relaunch timeout")
		},
	}

	resp := &CockpitQuotaResponse{
		CockpitInstalled: true,
		CurrentAccount: &AccountQuota{
			ID:        "a1",
			Email:     "a1@example.com",
			Claude5h:  &QuotaMetric{RemainingPercent: 5},
			Gemini5h:  &QuotaMetric{RemainingPercent: 5},
		},
		Accounts: []AccountQuota{
			{ID: "a1", Email: "a1@example.com", Claude5h: &QuotaMetric{RemainingPercent: 5}, Gemini5h: &QuotaMetric{RemainingPercent: 5}},
			{ID: "a2", Email: "a2@example.com", Claude5h: &QuotaMetric{RemainingPercent: 90}, Gemini5h: &QuotaMetric{RemainingPercent: 90}},
		},
	}

	st1 := EvaluateAutoSwitch(resp, "a1@example.com", rt)
	if st1.State != "error" || switchCalls != 1 {
		t.Fatalf("first slow switch failed: st=%+v calls=%d", st1, switchCalls)
	}

	// 10s AFTER switch completed (55s after start), 30s cooldown must STILL be active!
	curTime = curTime.Add(10 * time.Second)
	st2 := EvaluateAutoSwitch(resp, "a1@example.com", rt)
	if st2.State != "cooldown" || switchCalls != 1 {
		t.Fatalf("expected error cooldown to be anchored on post-switch time: st=%+v calls=%d", st2, switchCalls)
	}
}

func TestWave6_SlashUsageCapRetainsNewestByModTime(t *testing.T) {
	dir := t.TempDir()
	baseTime := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	dummy := make([]byte, 128) // >= 100 bytes so scanSlashUsageUnlocked accepts it

	// Create 400 old files whose names sort BEFORE "zzz_newest.db".
	for i := 0; i < maxSlashUsageFiles; i++ {
		p := filepath.Join(dir, fmt.Sprintf("aaa_%04d.db", i))
		if err := os.WriteFile(p, dummy, 0o600); err != nil {
			t.Fatalf("write old db: %v", err)
		}
		ts := baseTime.Add(time.Duration(i) * time.Minute)
		_ = os.Chtimes(p, ts, ts)
	}
	newestPath := filepath.Join(dir, "zzz_newest.db")
	if err := os.WriteFile(newestPath, dummy, 0o600); err != nil {
		t.Fatalf("write newest db: %v", err)
	}
	newestTime := baseTime.Add(1000 * time.Hour)
	_ = os.Chtimes(newestPath, newestTime, newestTime)

	_, seen := scanSlashUsageUnlocked([]string{dir}, nil)
	if !seen[newestPath] {
		t.Fatalf("newest file %s was dropped by maxSlashUsageFiles cap", newestPath)
	}
	oldestPath := filepath.Join(dir, "aaa_0000.db")
	if seen[oldestPath] {
		t.Fatalf("oldest file %s should have been evicted by maxSlashUsageFiles cap", oldestPath)
	}
	if len(seen) != maxSlashUsageFiles {
		t.Fatalf("seen count = %d, want %d", len(seen), maxSlashUsageFiles)
	}
}

func TestWave6_ForEachJSONLLineBoundedSkipsOversizedLine(t *testing.T) {
	input := strings.Join([]string{
		`{"seq":1,"ok":true}`,
		`{"seq":2,"blob":"` + strings.Repeat("X", 2000) + `"}`,
		`{"seq":3,"ok":true}`,
	}, "\n") + "\n"

	var kept []string
	forEachJSONLLineBounded(strings.NewReader(input), 256, func(line []byte) {
		kept = append(kept, string(line))
	})

	if len(kept) != 2 || kept[0] != `{"seq":1,"ok":true}` || kept[1] != `{"seq":3,"ok":true}` {
		t.Fatalf("expected oversized line 2 to be skipped while keeping lines 1 & 3, got %v", kept)
	}
}

func TestWave6_FetchAccountOAuthFailsFastOnResponseError(t *testing.T) {
	home := testutil.TempHome(t)
	cockpitDir := filepath.Join(home, ".antigravity_cockpit")
	if err := os.MkdirAll(cockpitDir, 0o700); err != nil {
		t.Fatalf("mkdir cockpit dir: %v", err)
	}

	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		_, raw, err := conn.ReadMessage()
		if err != nil {
			return
		}
		var env wsMessage
		if json.Unmarshal(raw, &env) != nil {
			return
		}
		var req map[string]string
		_ = json.Unmarshal(env.Payload, &req)
		errPayload, _ := json.Marshal(responseErrorPayload{
			RequestID: req["request_id"],
			Error:     "unauthorized auth_token",
		})
		reply, _ := json.Marshal(wsMessage{Type: "response.error", Payload: errPayload})
		_ = conn.WriteMessage(websocket.TextMessage, reply)
		// Keep connection open so old code would hang for 8s read deadline.
		time.Sleep(3 * time.Second)
	}))
	defer srv.Close()

	wsPort := srv.Listener.Addr().(*net.TCPAddr).Port
	srvInfo, _ := json.Marshal(CockpitServerInfo{WsPort: wsPort, AuthToken: "tok", PID: os.Getpid()})
	if err := os.WriteFile(filepath.Join(cockpitDir, "server.json"), srvInfo, 0o600); err != nil {
		t.Fatalf("write server.json: %v", err)
	}
	InvalidatePortCache()
	t.Cleanup(InvalidatePortCache)

	start := time.Now()
	_, err := fetchAccountOAuth("missing@example.com")
	elapsed := time.Since(start)
	if err == nil || !strings.Contains(err.Error(), "unauthorized auth_token") {
		t.Fatalf("expected immediate response.error propagation, got err=%v", err)
	}
	if elapsed > 2*time.Second {
		t.Fatalf("fetchAccountOAuth took %v on response.error; expected immediate fail-fast", elapsed)
	}
}

func TestWave6_ClearStandaloneJetskiOAuthRemovesAntigravityTargetPaths(t *testing.T) {
	home := testutil.TempHome(t)
	agDir := filepath.Join(home, ".gemini", "antigravity")
	t.Setenv("ANTIGRAVITY_DATA_DIR", agDir)
	if err := os.MkdirAll(agDir, 0o700); err != nil {
		t.Fatalf("mkdir agDir: %v", err)
	}
	jetskiFile := filepath.Join(home, ".gemini", "jetski-standalone-oauth-token")
	agTokenFile := filepath.Join(agDir, "antigravity-oauth-token")
	if err := os.WriteFile(jetskiFile, []byte("old-jetski"), 0o600); err != nil {
		t.Fatalf("write jetski file: %v", err)
	}
	if err := os.WriteFile(agTokenFile, []byte("old-ag"), 0o600); err != nil {
		t.Fatalf("write ag token file: %v", err)
	}

	clearStandaloneJetskiOAuthFile()

	if _, err := os.Stat(jetskiFile); !os.IsNotExist(err) {
		t.Fatalf("expected %s to be removed, err=%v", jetskiFile, err)
	}
	if _, err := os.Stat(agTokenFile); !os.IsNotExist(err) {
		t.Fatalf("expected %s to be removed, err=%v", agTokenFile, err)
	}
}
