package cockpit

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"antigravity-mobile/internal/config"
)

func TestApplyQuotaTokenEstimates_UnchangedReadingNoRewriteOrEMADrift(t *testing.T) {
	isolateEnhancementTestEnv(t)
	ResetQuotaEstimateCaches()
	t.Cleanup(ResetQuotaEstimateCaches)

	now := time.Now().UTC().Truncate(time.Second)
	resetAt := now.Add(3 * time.Hour).Format(time.RFC3339)
	cycleStart := now.Add(-2 * time.Hour)

	makeResp := func(frac float64) *CockpitQuotaResponse {
		return &CockpitQuotaResponse{
			CurrentAccount: &AccountQuota{
				ID:               "acc-stable",
				Email:            "stable@example.com",
				SubscriptionTier: "PRO",
				Gemini5h: &QuotaMetric{
					RemainingFraction: frac,
					RemainingPercent:  frac * 100.0,
					ResetTime:         resetAt,
				},
			},
		}
	}

	// Establish cycle start and initial calibration (400K used at 60% remaining => 1,000,000 total).
	ApplyQuotaTokenEstimates(makeResp(1.0), cycleStart.Add(time.Minute))
	RecordPoolUsageEvent(cycleStart.Add(30*time.Minute), "Gemini 4 Neon", 400_000, 0, 0, "stable-ev-1")
	ApplyQuotaTokenEstimates(makeResp(0.60), now)

	// Record a second distinct reading to establish blended EMA (so any subsequent re-blend would visibly drift).
	RecordPoolUsageEvent(cycleStart.Add(45*time.Minute), "Gemini 4 Neon", 200_000, 0, 0, "stable-ev-2")
	ApplyQuotaTokenEstimates(makeResp(0.50), now.Add(time.Minute))

	calPath := filepath.Join(config.GetDataDir(), quotaCalFilename)
	fiBefore, err := os.Stat(calPath)
	if err != nil {
		t.Fatalf("expected quota_calibration.json to exist: %v", err)
	}
	rawBefore, err := os.ReadFile(calPath)
	if err != nil {
		t.Fatal(err)
	}
	var stateBefore quotaCalibrationDiskState
	if err := json.Unmarshal(rawBefore, &stateBefore); err != nil {
		t.Fatal(err)
	}
	entryBefore := stateBefore.Entries["stable@example.com|gemini_5h"]
	if entryBefore.CalibratedSampleCnt != 2 {
		t.Fatalf("expected CalibratedSampleCnt=2 before steady-state polls, got %d", entryBefore.CalibratedSampleCnt)
	}

	// Sleep past filesystem mtime granularity and invoke 10 identical steady-state polls.
	time.Sleep(25 * time.Millisecond)
	for i := 1; i <= 10; i++ {
		r := makeResp(0.50)
		ApplyQuotaTokenEstimates(r, now.Add(time.Duration(i+1)*time.Minute))
		if !r.CurrentAccount.Gemini5h.EstReliable || r.CurrentAccount.Gemini5h.EstTotalTokens != entryBefore.CalibratedTotalToks {
			t.Fatalf("poll %d drifted estimate: got %d want %d", i, r.CurrentAccount.Gemini5h.EstTotalTokens, entryBefore.CalibratedTotalToks)
		}
	}

	fiAfter, err := os.Stat(calPath)
	if err != nil {
		t.Fatal(err)
	}
	if !fiAfter.ModTime().Equal(fiBefore.ModTime()) {
		t.Fatalf("expected unchanged steady-state readings NOT to rewrite quota_calibration.json (mtime %v -> %v)", fiBefore.ModTime(), fiAfter.ModTime())
	}

	quotaCalMu.Lock()
	entryAfter := quotaCalEntries["stable@example.com|gemini_5h"]
	quotaCalMu.Unlock()
	if entryAfter.CalibratedSampleCnt != entryBefore.CalibratedSampleCnt || entryAfter.CalibratedTotalToks != entryBefore.CalibratedTotalToks {
		t.Fatalf("expected no EMA drift on unchanged readings: before=%+v after=%+v", entryBefore, entryAfter)
	}
}

func TestRecordPoolUsageEvent_PrunesSeenRIDsOnTrim(t *testing.T) {
	isolateEnhancementTestEnv(t)
	ResetQuotaEstimateCaches()
	t.Cleanup(ResetQuotaEstimateCaches)

	now := time.Now()
	totalEvents := poolUsageMaxEvents + 50
	for i := 0; i < totalEvents; i++ {
		RecordPoolUsageEvent(now.Add(time.Duration(i)*time.Millisecond), "Gemini 4 Neon", 100, 0, 0, fmt.Sprintf("rid-%d", i))
	}

	poolUsageMu.Lock()
	evCount := len(poolUsageState.Events)
	ridCount := len(poolUsageSeenRIDs)
	_, oldestPresent := poolUsageSeenRIDs["rid-0"]
	_, newestPresent := poolUsageSeenRIDs[fmt.Sprintf("rid-%d", totalEvents-1)]
	poolUsageMu.Unlock()

	if evCount > poolUsageMaxEvents {
		t.Fatalf("events exceeded cap: %d > %d", evCount, poolUsageMaxEvents)
	}
	if ridCount > poolUsageMaxEvents {
		t.Fatalf("poolUsageSeenRIDs was not pruned on trim: %d > %d", ridCount, poolUsageMaxEvents)
	}
	if oldestPresent {
		t.Fatal("expected oldest trimmed rid-0 to be evicted from poolUsageSeenRIDs")
	}
	if !newestPresent {
		t.Fatal("expected newest rid to remain in poolUsageSeenRIDs")
	}
}

func TestEvaluateAutoSwitch_UnchangedStateSkipsDiskRewrite(t *testing.T) {
	isolateEnhancementTestEnv(t)
	ResetAutoSwitchForTest()
	t.Cleanup(ResetAutoSwitchForTest)

	enabled := true
	bucket := AutoSwitchBucketGemini5h
	thresh := 10.0
	debounce := 15
	if _, err := UpdateAutoSwitchConfig(AutoSwitchConfigPatch{
		Enabled:          &enabled,
		TargetBucket:     &bucket,
		ThresholdPercent: &thresh,
		DebounceSec:      &debounce,
	}); err != nil {
		t.Fatalf("UpdateAutoSwitchConfig: %v", err)
	}

	makeResp := func(curPct float64) *CockpitQuotaResponse {
		cur := AccountQuota{
			ID: "a1", Email: "a@example.com", IsCurrent: true, SubscriptionTier: "PRO",
			Gemini5h: &QuotaMetric{RemainingPercent: curPct, RemainingFraction: curPct / 100.0},
		}
		return &CockpitQuotaResponse{
			CockpitInstalled: true,
			CurrentAccount:   &cur,
			Accounts:         []AccountQuota{cur},
		}
	}

	baseTime := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	now := baseTime
	rt := AutoSwitchRuntime{Now: func() time.Time { return now }}

	// First tick keeps State="watching", Reason="" (already persisted by UpdateAutoSwitchConfig).
	statePath := filepath.Join(config.GetDataDir(), autoSwitchStateFilename)
	fiInitial, err := os.Stat(statePath)
	if err != nil {
		t.Fatalf("expected auto_switch_state.json after config update: %v", err)
	}

	time.Sleep(25 * time.Millisecond)
	for i := 1; i <= 5; i++ {
		now = baseTime.Add(time.Duration(i*30) * time.Second)
		st := EvaluateAutoSwitch(makeResp(60), "a@example.com", rt)
		if st.State != "watching" || st.LastCheckAt != now.UnixMilli() {
			t.Fatalf("unexpected status on steady tick %d: %+v", i, st)
		}
	}

	fiAfterSteady, err := os.Stat(statePath)
	if err != nil {
		t.Fatal(err)
	}
	if !fiAfterSteady.ModTime().Equal(fiInitial.ModTime()) {
		t.Fatalf("expected steady-state watching ticks NOT to rewrite auto_switch_state.json (mtime %v -> %v)", fiInitial.ModTime(), fiAfterSteady.ModTime())
	}

	// Transition to pending_debounce MUST persist to disk.
	now = baseTime.Add(6 * 30 * time.Second)
	st := EvaluateAutoSwitch(makeResp(5), "a@example.com", rt)
	if st.State != "pending_debounce" {
		t.Fatalf("expected pending_debounce, got %+v", st)
	}
	raw, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"pending_debounce"`) {
		t.Fatalf("expected state transition persisted to disk, got: %s", string(raw))
	}
}

func TestFetchLiveQuota_ParallelRPCExecution(t *testing.T) {
	const rpcDelay = 80 * time.Millisecond
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(rpcDelay)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetUserStatus"):
			_, _ = w.Write([]byte(`{
				"userStatus": {
					"name": "Parallel User",
					"email": "parallel@example.com",
					"userTier": {"name": "Google AI Ultra"}
				}
			}`))
		case strings.HasSuffix(r.URL.Path, "/RetrieveUserQuotaSummary"):
			_, _ = w.Write([]byte(`{
				"response": {
					"groups": [{
						"displayName": "Gemini",
						"buckets": [
							{"bucketId": "gemini_5h", "remainingFraction": 0.75, "resetTime": "2026-12-09T00:00:00Z"}
						]
					}]
				}
			}`))
		case strings.HasSuffix(r.URL.Path, "/HasAuthToken"):
			_, _ = w.Write([]byte(`{"organizationName": "Acme Corp", "licenseType": "ENTERPRISE"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	start := time.Now()
	acc, err := FetchLiveQuota(srv.Client(), srv.URL, "csrf-tok")
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("FetchLiveQuota failed: %v", err)
	}
	// Serial execution would take >= 240ms (3 * 80ms); parallel should complete in ~80-160ms.
	if elapsed >= 220*time.Millisecond {
		t.Fatalf("FetchLiveQuota took %v, expected parallel execution (<220ms vs 3x%v serial)", elapsed, rpcDelay)
	}
	if acc.Email != "parallel@example.com" || acc.OrganizationName != "Acme Corp" || acc.Gemini5h == nil || acc.Gemini5h.RemainingPercent != 75 {
		t.Fatalf("unexpected parallel FetchLiveQuota result: %+v", acc)
	}
}
