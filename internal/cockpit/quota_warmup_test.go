package cockpit

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"antigravity-mobile/internal/testutil"
)

func isolateQuotaWarmupTestEnv(t *testing.T) {
	t.Helper()
	home := testutil.TempHome(t)
	t.Setenv("MULTIGRAVITY_DATA_DIR", filepath.Join(home, ".multigravity"))
	ResetQuotaWarmupForTest()
	t.Cleanup(ResetQuotaWarmupForTest)
}

func TestQuotaWarmup_DefaultsAndNormalization(t *testing.T) {
	isolateQuotaWarmupTestEnv(t)

	resp := GetQuotaWarmupResponse()
	if resp.Config.Enabled {
		t.Fatalf("expected default enabled=false")
	}
	if resp.Config.Mode != QuotaWarmupModeSmart {
		t.Fatalf("default mode=%q, want %q", resp.Config.Mode, QuotaWarmupModeSmart)
	}
	if resp.Config.ModelID != DefaultQuotaWarmupModelID {
		t.Fatalf("default model=%q, want %q", resp.Config.ModelID, DefaultQuotaWarmupModelID)
	}
	if resp.Status.State != "disabled" {
		t.Fatalf("default status=%q, want disabled", resp.Status.State)
	}

	// Flash-lite / flash aliases must be rejected back to gemini-4-hydrogen-low (M527).
	badModel := "gemini-3.5-flash-lite"
	badSlots := []string{"17:40", "bad", "07:30", "07:30", "12:35", "19:00", "21:00"}
	capVal := 99
	mode := "scheduled"
	updated, err := UpdateQuotaWarmupConfig(QuotaWarmupConfigPatch{
		Mode:              &mode,
		ScheduledTimes:    &badSlots,
		MaxTriggersPerDay: &capVal,
		ModelID:           &badModel,
	})
	if err != nil {
		t.Fatalf("UpdateQuotaWarmupConfig: %v", err)
	}
	if updated.Config.ModelID != DefaultQuotaWarmupModelID {
		t.Fatalf("model=%q, want %q", updated.Config.ModelID, DefaultQuotaWarmupModelID)
	}
	if updated.Config.MaxTriggersPerDay != 2 {
		t.Fatalf("clamped cap=%d, want default 2", updated.Config.MaxTriggersPerDay)
	}
	wantSlots := []string{"07:30", "12:35", "17:40", "19:00"}
	if len(updated.Config.ScheduledTimes) != len(wantSlots) {
		t.Fatalf("slots=%v, want %v", updated.Config.ScheduledTimes, wantSlots)
	}
	for i, s := range wantSlots {
		if updated.Config.ScheduledTimes[i] != s {
			t.Fatalf("slot[%d]=%q, want %q", i, updated.Config.ScheduledTimes[i], s)
		}
	}
}

func TestQuotaWarmup_SmartModeGuardrailsAndTrigger(t *testing.T) {
	isolateQuotaWarmupTestEnv(t)

	enabled := true
	capVal := 2
	if _, err := UpdateQuotaWarmupConfig(QuotaWarmupConfigPatch{
		Enabled:           &enabled,
		MaxTriggersPerDay: &capVal,
	}); err != nil {
		t.Fatalf("enable warmup: %v", err)
	}

	baseTime := time.Date(2026, 12, 26, 8, 0, 0, 0, time.Local)
	makeQuota := func(tier string, g5h float64, resetTime string, gWeekly float64) *CockpitQuotaResponse {
		var m5h *QuotaMetric
		if g5h >= 0 {
			m5h = &QuotaMetric{RemainingPercent: g5h, RemainingFraction: g5h / 100.0, ResetTime: resetTime}
		}
		return &CockpitQuotaResponse{
			CurrentAccount: &AccountQuota{
				Email:            "user@example.com",
				SubscriptionTier: tier,
				Gemini5h:         m5h,
				GeminiWeekly:     &QuotaMetric{RemainingPercent: gWeekly, RemainingFraction: gWeekly / 100.0},
			},
		}
	}

	calls := 0
	refreshes := 0
	rt := QuotaWarmupRuntime{
		Now: func() time.Time { return baseTime },
		ExecuteWarmup: func(_ context.Context, modelID string) (QuotaWarmupExecResult, error) {
			calls++
			return QuotaWarmupExecResult{ModelID: modelID, ModelEnum: "MODEL_PLACEHOLDER_M527", DurationMs: 3200, CleanupOK: true}, nil
		},
		RefreshAfter: func(_ context.Context) { refreshes++ },
	}

	// 1. Free tier skipped.
	if st := EvaluateQuotaWarmup(context.Background(), makeQuota("FREE", -1, "", 80), "user@example.com", rt); st.State != "free_tier" || calls != 0 {
		t.Fatalf("free tier: state=%q calls=%d", st.State, calls)
	}

	// 2. Weekly low (<=5%) skipped.
	if st := EvaluateQuotaWarmup(context.Background(), makeQuota("PRO", 100, "", 4.5), "user@example.com", rt); st.State != "weekly_low" || calls != 0 {
		t.Fatalf("weekly low: state=%q calls=%d", st.State, calls)
	}

	// 3. Active 5h countdown (future resetTime) skipped even at 100%.
	futureReset := baseTime.Add(4 * time.Hour).Format(time.RFC3339)
	if st := EvaluateQuotaWarmup(context.Background(), makeQuota("PRO", 100, futureReset, 80), "user@example.com", rt); st.State != "window_active" || calls != 0 {
		t.Fatalf("active countdown: state=%q calls=%d", st.State, calls)
	}

	// 4. Outside active window (06:00 < 07:30) skipped.
	rtEarly := rt
	rtEarly.Now = func() time.Time { return time.Date(2026, 12, 26, 6, 0, 0, 0, time.Local) }
	if st := EvaluateQuotaWarmup(context.Background(), makeQuota("PRO", 100, "", 80), "user@example.com", rtEarly); st.State != "outside_window" || calls != 0 {
		t.Fatalf("outside window: state=%q calls=%d", st.State, calls)
	}

	// 5. Busy session skipped.
	rtBusy := rt
	rtBusy.IsBusy = func() bool { return true }
	if st := EvaluateQuotaWarmup(context.Background(), makeQuota("PRO", 100, "", 80), "user@example.com", rtBusy); st.State != "watching" || calls != 0 {
		t.Fatalf("busy skip: state=%q calls=%d", st.State, calls)
	}

	// 6. Idle 5h window inside active range -> triggers once!
	st := EvaluateQuotaWarmup(context.Background(), makeQuota("PRO", 100, "", 80), "user@example.com", rt)
	if st.State != "triggered" || calls != 1 || refreshes != 1 || st.TriggersToday != 1 || !st.LastCleanupOK {
		t.Fatalf("expected trigger: st=%+v calls=%d refreshes=%d", st, calls, refreshes)
	}

	// 7. Immediate next poll within 10m settle cooldown must NOT double-fire.
	rtSoon := rt
	rtSoon.Now = func() time.Time { return baseTime.Add(2 * time.Minute) }
	if st2 := EvaluateQuotaWarmup(context.Background(), makeQuota("PRO", 100, "", 80), "user@example.com", rtSoon); st2.State != "cooldown" || calls != 1 {
		t.Fatalf("cooldown skip: st=%+v calls=%d", st2, calls)
	}

	// 8. After cooldown + window replenished again -> second trigger hits daily cap=2.
	rtLater := rt
	rtLater.Now = func() time.Time { return baseTime.Add(5*time.Hour + 5*time.Minute) }
	if st3 := EvaluateQuotaWarmup(context.Background(), makeQuota("PRO", 100, "", 75), "user@example.com", rtLater); st3.State != "triggered" || calls != 2 || st3.TriggersToday != 2 {
		t.Fatalf("second trigger: st=%+v calls=%d", st3, calls)
	}

	// 9. Third attempt same day blocked by daily cap.
	rtCap := rt
	rtCap.Now = func() time.Time { return baseTime.Add(11 * time.Hour) }
	if st4 := EvaluateQuotaWarmup(context.Background(), makeQuota("PRO", 100, "", 70), "user@example.com", rtCap); st4.State != "daily_cap_reached" || calls != 2 {
		t.Fatalf("daily cap: st=%+v calls=%d", st4, calls)
	}
}

func TestQuotaWarmup_ScheduledSlotsAndErrorBackoff(t *testing.T) {
	isolateQuotaWarmupTestEnv(t)

	enabled := true
	mode := QuotaWarmupModeScheduled
	slots := []string{"07:30", "12:35"}
	if _, err := UpdateQuotaWarmupConfig(QuotaWarmupConfigPatch{
		Enabled:        &enabled,
		Mode:           &mode,
		ScheduledTimes: &slots,
	}); err != nil {
		t.Fatalf("config: %v", err)
	}

	idleQuota := &CockpitQuotaResponse{
		CurrentAccount: &AccountQuota{
			Email:            "u@example.com",
			SubscriptionTier: "ULTRA",
			Gemini5h:         &QuotaMetric{RemainingPercent: 100, RemainingFraction: 1.0},
			GeminiWeekly:     &QuotaMetric{RemainingPercent: 90, RemainingFraction: 0.9},
		},
	}

	calls := 0
	failNext := true
	rt := QuotaWarmupRuntime{
		ExecuteWarmup: func(_ context.Context, modelID string) (QuotaWarmupExecResult, error) {
			calls++
			if failNext {
				return QuotaWarmupExecResult{ModelID: modelID, CleanupOK: true}, errors.New("upstream timeout")
			}
			return QuotaWarmupExecResult{ModelID: modelID, ModelEnum: "MODEL_PLACEHOLDER_M527", DurationMs: 2100, CleanupOK: true}, nil
		},
	}

	// Before slot (07:20) -> watching with next hint 07:30.
	rt.Now = func() time.Time { return time.Date(2026, 12, 26, 7, 20, 0, 0, time.Local) }
	if st := EvaluateQuotaWarmup(context.Background(), idleQuota, "u@example.com", rt); st.State != "watching" || st.NextCheckHint != "07:30" || calls != 0 {
		t.Fatalf("before slot: st=%+v calls=%d", st, calls)
	}

	// Inside 07:30..07:35 slot with failure -> enters error backoff.
	rt.Now = func() time.Time { return time.Date(2026, 12, 26, 7, 31, 0, 0, time.Local) }
	if st := EvaluateQuotaWarmup(context.Background(), idleQuota, "u@example.com", rt); st.State != "error" || calls != 1 {
		t.Fatalf("slot failure: st=%+v calls=%d", st, calls)
	}

	// 2 minutes later still backed off -> must NOT retry.
	failNext = false
	rt.Now = func() time.Time { return time.Date(2026, 12, 26, 7, 33, 0, 0, time.Local) }
	if st := EvaluateQuotaWarmup(context.Background(), idleQuota, "u@example.com", rt); st.State != "error" || calls != 1 {
		t.Fatalf("error backoff violated: st=%+v calls=%d", st, calls)
	}

	// Next scheduled slot 12:35 (after backoff) -> succeeds.
	rt.Now = func() time.Time { return time.Date(2026, 12, 26, 12, 36, 0, 0, time.Local) }
	if st := EvaluateQuotaWarmup(context.Background(), idleQuota, "u@example.com", rt); st.State != "triggered" || calls != 2 || st.TriggersToday != 1 {
		t.Fatalf("12:35 slot trigger: st=%+v calls=%d", st, calls)
	}
}
