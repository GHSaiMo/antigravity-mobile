package cockpit

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/i18n"
)

var t0 = time.Date(2026, 10, 9, 8, 0, 0, 0, time.UTC)

func samples(start time.Time, step time.Duration, fractions ...float64) []quotaSample {
	out := make([]quotaSample, len(fractions))
	for i, f := range fractions {
		out[i] = quotaSample{at: start.Add(time.Duration(i) * step), fraction: f}
	}
	return out
}

func TestPredictExhaustion(t *testing.T) {
	reset := t0.Add(5 * time.Hour)

	// 每 10 分钟掉 5 个点（0.5%/分钟）：剩 40% → 还能撑 80 分钟
	s := samples(t0, 10*time.Minute, 0.60, 0.55, 0.50, 0.45)
	now := t0.Add(30 * time.Minute)
	eta, ok := predictExhaustion(s, now, reset)
	if !ok {
		t.Fatal("steady consumption must produce a prediction")
	}
	want := t0.Add(30 * time.Minute).Add(90 * time.Minute) // 最后样本 +30min 时 0.45，再撑 90 分钟
	if d := eta.Sub(want); d < -time.Minute || d > time.Minute {
		t.Errorf("eta = %v, want ≈ %v", eta, want)
	}

	cases := map[string][]quotaSample{
		"too few samples": samples(t0, 10*time.Minute, 0.60, 0.50),
		"span too short":  samples(t0, 3*time.Minute, 0.60, 0.55, 0.50),
		"no consumption":  samples(t0, 10*time.Minute, 0.50, 0.50, 0.50, 0.50),
		"negligible drop": samples(t0, 10*time.Minute, 0.500, 0.499, 0.498),
		"quota rising":    samples(t0, 10*time.Minute, 0.30, 0.40, 0.50, 0.60),
		"empty":           nil,
	}
	for name, sm := range cases {
		if _, ok := predictExhaustion(sm, t0.Add(30*time.Minute), reset); ok {
			t.Errorf("%s: must not predict", name)
		}
	}
}

func TestPredictExhaustionOnlyWhenBeforeReset(t *testing.T) {
	s := samples(t0, 10*time.Minute, 0.60, 0.58, 0.56, 0.54) // 0.2%/分钟，剩 54% 要 270 分钟
	now := t0.Add(30 * time.Minute)
	if _, ok := predictExhaustion(s, now, now.Add(60*time.Minute)); ok {
		t.Error("quota outlasts the reset: warning about running out would be wrong")
	}
	if _, ok := predictExhaustion(s, now, now.Add(6*time.Hour)); !ok {
		t.Error("runs out before a distant reset: should predict")
	}
	if _, ok := predictExhaustion(s, now, time.Time{}); !ok {
		t.Error("unknown reset time should not block the prediction")
	}
}

func TestPredictExhaustionIgnoresSamplesOlderThanWindow(t *testing.T) {
	// 90 分钟前有一次剧烈消耗，最近 60 分钟几乎没动：不应被旧数据带偏
	old := samples(t0, 10*time.Minute, 0.90, 0.60, 0.30)
	recent := samples(t0.Add(100*time.Minute), 10*time.Minute, 0.30, 0.30, 0.30, 0.30)
	now := t0.Add(140 * time.Minute)
	if _, ok := predictExhaustion(append(old, recent...), now, time.Time{}); ok {
		t.Error("stale samples must not drive the prediction")
	}
}

func TestFriendlyDuration(t *testing.T) {
	cases := map[time.Duration]string{
		35 * time.Minute:                "35m",
		60 * time.Minute:                "1h 0m",
		101 * time.Minute:               "1h 41m",
		4*time.Hour + 29*time.Second:    "4h 0m",
		89*time.Minute + 40*time.Second: "1h 30m",
	}
	for d, want := range cases {
		if got := friendlyDuration(d); got != want {
			t.Errorf("friendlyDuration(%v) = %q, want %q", d, got, want)
		}
	}
}

// ---- alerter ------------------------------------------------------------------

func quotaFor(id, email string, frac float64, updated time.Time, reset time.Time) *CockpitQuotaResponse {
	acc := AccountQuota{
		ID: id, Email: email, IsCurrent: true, UpdatedAt: updated.UnixMilli(),
		Gemini5h: &QuotaMetric{RemainingFraction: frac, RemainingPercent: frac * 100, ResetTime: reset.Format(time.RFC3339), ResetFriendly: "1h 47m"},
	}
	return &CockpitQuotaResponse{CurrentAccount: &acc, Accounts: []AccountQuota{acc}}
}

type harness struct {
	a     *quotaAlerter
	sent  []QuotaAlert
	now   time.Time
	reset time.Time
}

func newHarness(t *testing.T, statePath string) *harness {
	h := &harness{now: t0, reset: t0.Add(4 * time.Hour)}
	h.a = newQuotaAlerter(QuotaAlertConfig{
		WarnFraction: 0.20, CriticalFraction: 0.05, StatePath: statePath,
		LowConfirmDuration:   -1,
		BonusConfirmDuration: -1,
		RapidConfirmDuration: -1,
		Now:                  func() time.Time { return h.now },
		Notify:               func(a QuotaAlert) { h.sent = append(h.sent, a) },
	})
	return h
}

// feed delivers one Cockpit refresh: time advances by `step`, and UpdatedAt moves with it.
func (h *harness) feed(frac float64, step time.Duration) {
	h.now = h.now.Add(step)
	h.a.Observe(quotaFor("acc-1", "taojiuzhen@gmail.com", frac, h.now, h.reset), "")
}

func TestAlertFiresOncePerLevelPerCycle(t *testing.T) {
	h := newHarness(t, "")
	h.feed(0.90, 10*time.Minute)
	h.feed(0.50, 10*time.Minute)
	if len(h.sent) != 0 {
		t.Fatalf("no alert above thresholds, got %d", len(h.sent))
	}
	h.feed(0.20, 10*time.Minute) // 恰好等于阈值也要提醒
	if len(h.sent) != 1 || h.sent[0].Level != "warn" {
		t.Fatalf("expected one warn at exactly 20%%, got %+v", h.sent)
	}
	h.feed(0.15, 10*time.Minute)
	h.feed(0.10, 10*time.Minute)
	if len(h.sent) != 1 {
		t.Errorf("warn must not repeat within the cycle, got %d", len(h.sent))
	}
	h.feed(0.05, 10*time.Minute)
	if len(h.sent) != 2 || h.sent[1].Level != "critical" {
		t.Fatalf("expected critical at 5%%, got %+v", h.sent)
	}
	h.feed(0.02, 10*time.Minute)
	h.feed(0.00, 10*time.Minute)
	if len(h.sent) != 2 {
		t.Errorf("critical must not repeat within the cycle, got %d", len(h.sent))
	}
}

func TestAlertSkipsWarnWhenQuotaJumpsStraightToCritical(t *testing.T) {
	h := newHarness(t, "")
	h.feed(0.60, 10*time.Minute)
	h.feed(0.03, 10*time.Minute) // 一个采样间隔内从 60% 掉到 3%
	if len(h.sent) != 1 || h.sent[0].Level != "critical" {
		t.Fatalf("expected a single critical alert, got %+v", h.sent)
	}
	h.feed(0.18, 10*time.Minute) // 不应再补发已被覆盖的「提醒」档
	if len(h.sent) != 1 {
		t.Errorf("lower level after critical must not fire, got %d", len(h.sent))
	}
}

func TestAlertRearmsAfterReset(t *testing.T) {
	h := newHarness(t, "")
	h.feed(0.15, 10*time.Minute)
	if len(h.sent) != 1 {
		t.Fatalf("first cycle warn missing: %+v", h.sent)
	}
	// 正常到期重置（推进到原定 reset 之后）：不应误报提前回满，新周期用到 18% 应再次提醒
	h.reset = h.reset.Add(5 * time.Hour)
	h.feed(1.00, 4*time.Hour)
	if len(h.sent) != 1 {
		t.Fatalf("on-time reset must not trigger bonus_reset, got %+v", h.sent)
	}
	h.feed(0.18, 10*time.Minute)
	if len(h.sent) != 2 {
		t.Errorf("a new reset cycle must be able to alert again, got %d", len(h.sent))
	}
}

func TestAlertDoesNotRepeatAfterRestartWithinSameCycle(t *testing.T) {
	state := filepath.Join(t.TempDir(), "state", "quota_alert_state.json")
	h1 := newHarness(t, state)
	h1.feed(0.15, 10*time.Minute)
	if len(h1.sent) != 1 {
		t.Fatal("setup: warn expected")
	}

	// 网关重启：新的 alerter 从磁盘读回已推送状态
	h2 := newHarness(t, state)
	h2.now, h2.reset = h1.now, h1.reset
	h2.feed(0.14, 10*time.Minute)
	if len(h2.sent) != 0 {
		t.Errorf("restart must not re-send the same level, got %+v", h2.sent)
	}
	h2.feed(0.04, 10*time.Minute)
	if len(h2.sent) != 1 || h2.sent[0].Level != "critical" {
		t.Errorf("a higher level after restart must still alert, got %+v", h2.sent)
	}
}

func TestAlertIgnoresUnchangedReadingAndOtherAccounts(t *testing.T) {
	h := newHarness(t, "")
	q := quotaFor("acc-1", "a@x.com", 0.10, t0, h.reset)
	h.a.Observe(q, "")
	h.a.Observe(q, "") // Cockpit 还没刷新：同一读数
	if len(h.sent) != 1 {
		t.Fatalf("same reading must be processed once, got %d", len(h.sent))
	}

	// 备用账号额度很低，但当前账号正常：不打扰
	other := &CockpitQuotaResponse{
		CurrentAccount: &AccountQuota{ID: "acc-1", Email: "a@x.com", UpdatedAt: t0.Add(time.Hour).UnixMilli(),
			Gemini5h: &QuotaMetric{RemainingFraction: 0.9, ResetTime: h.reset.Format(time.RFC3339)}},
		Accounts: []AccountQuota{
			{ID: "acc-2", Email: "b@x.com", Gemini5h: &QuotaMetric{RemainingFraction: 0.01, ResetTime: h.reset.Format(time.RFC3339)}},
		},
	}
	h2 := newHarness(t, "")
	h2.a.Observe(other, "")
	if len(h2.sent) != 0 {
		t.Errorf("only the current account is monitored, got %+v", h2.sent)
	}
}

func TestAlertFollowsLiveAccount(t *testing.T) {
	h := newHarness(t, "")
	a1 := AccountQuota{ID: "acc-1", Email: "a@x.com", UpdatedAt: t0.UnixMilli(), Gemini5h: &QuotaMetric{RemainingFraction: 0.9, ResetTime: h.reset.Format(time.RFC3339)}}
	a2 := AccountQuota{ID: "acc-2", Email: "b@x.com", UpdatedAt: t0.UnixMilli(), Gemini5h: &QuotaMetric{RemainingFraction: 0.1, ResetTime: h.reset.Format(time.RFC3339)}}
	q := &CockpitQuotaResponse{CurrentAccount: &a1, Accounts: []AccountQuota{a1, a2}}
	// Cockpit 记录的当前账号是 a，但 language_server 实际在用 b：以实际在用的为准
	h.a.Observe(q, "B@x.com")
	if len(h.sent) != 1 || !strings.Contains(h.sent[0].Body, "Account b***@x.com") || strings.Contains(h.sent[0].Body, "a***@x.com") {
		t.Errorf("expected an English-default alert for the live account b@x.com only, got %+v", h.sent)
	}
}

func TestAlertMissingGemini5hIsIgnored(t *testing.T) {
	h := newHarness(t, "")
	h.a.Observe(nil, "")
	h.a.Observe(&CockpitQuotaResponse{}, "")
	h.a.Observe(&CockpitQuotaResponse{CurrentAccount: &AccountQuota{ID: "x"}}, "")
	if len(h.sent) != 0 {
		t.Errorf("no data must not alert: %+v", h.sent)
	}
}

func TestAlertMessageContent(t *testing.T) {
	prevLang := i18n.GetLang()
	defer i18n.SetLang(prevLang)

	// 1. Default English alert
	i18n.SetLang(i18n.LangEn)
	hEn := newHarness(t, "")
	hEn.feed(0.40, 10*time.Minute)
	hEn.feed(0.32, 10*time.Minute)
	hEn.feed(0.24, 10*time.Minute)
	hEn.feed(0.18, 10*time.Minute)
	if len(hEn.sent) != 1 {
		t.Fatalf("expected one English alert, got %+v", hEn.sent)
	}
	aEn := hEn.sent[0]
	if aEn.Title != "⚠️ Gemini 5h quota down to 18%" {
		t.Errorf("en title = %q", aEn.Title)
	}
	if !strings.Contains(aEn.Body, "Account ta***@gmail.com") || strings.Contains(aEn.Body, "taojiuzhen@gmail.com") {
		t.Errorf("email prefix must be masked in push body: %q", aEn.Body)
	}
	if !strings.Contains(aEn.Body, "resets in 3h 20m (12:00)") {
		t.Errorf("en body should state reset countdown: %q", aEn.Body)
	}
	if !strings.Contains(aEn.Body, "runs out around") {
		t.Errorf("en body should carry exhaustion prediction: %q", aEn.Body)
	}

	// 2. Explicit Chinese alert
	i18n.SetLang(i18n.LangZh)
	h := newHarness(t, "")
	// 先有 3 个稳定消耗的样本，再触发 20%：正文应带预测
	h.feed(0.40, 10*time.Minute)
	h.feed(0.32, 10*time.Minute)
	h.feed(0.24, 10*time.Minute)
	h.feed(0.18, 10*time.Minute)
	if len(h.sent) != 1 {
		t.Fatalf("expected one alert, got %+v", h.sent)
	}
	a := h.sent[0]
	if a.Title != "⚠️ Gemini 5h 额度仅剩 18%" {
		t.Errorf("title = %q", a.Title)
	}
	if !strings.Contains(a.Body, "账号 ta***@gmail.com") || strings.Contains(a.Body, "taojiuzhen@gmail.com") {
		t.Errorf("email prefix must be masked in push body: %q", a.Body)
	}
	// 最后一次读数在 t0+40min，重置在 t0+4h → 还剩 3h 20m，且按当前时间现算而不是用快照里的文本
	if !strings.Contains(a.Body, "3h 20m后重置（12:00）") {
		t.Errorf("body should state the reset countdown computed from now: %q", a.Body)
	}
	if !strings.Contains(a.Body, "预计") || !strings.Contains(a.Body, "用完（早于重置）") {
		t.Errorf("body should carry the exhaustion prediction: %q", a.Body)
	}
}

func TestAlertMessageOmitsPredictionWithoutEnoughData(t *testing.T) {
	h := newHarness(t, "")
	h.feed(0.15, 10*time.Minute) // 刚启动就已经低于阈值：只有一个样本
	if len(h.sent) != 1 {
		t.Fatalf("expected one alert, got %d", len(h.sent))
	}
	if strings.Contains(h.sent[0].Body, "预计") || strings.Contains(h.sent[0].Body, "runs out") {
		t.Errorf("a single sample must not produce a prediction: %q", h.sent[0].Body)
	}
}

func TestAlertTitleWhenExhausted(t *testing.T) {
	prevLang := i18n.GetLang()
	defer i18n.SetLang(prevLang)

	i18n.SetLang(i18n.LangEn)
	if got := alertTitle("critical", 0); got != "🚨 Gemini 5h quota exhausted" {
		t.Errorf("en title = %q", got)
	}
	if got := alertTitle("critical", 0.04); got != "🚨 Gemini 5h quota down to 4%" {
		t.Errorf("en title = %q", got)
	}

	i18n.SetLang(i18n.LangZh)
	if got := alertTitle("critical", 0); got != "🚨 Gemini 5h 额度已用完" {
		t.Errorf("zh title = %q", got)
	}
	if got := alertTitle("critical", 0.04); got != "🚨 Gemini 5h 额度仅剩 4%" {
		t.Errorf("zh title = %q", got)
	}
}

func TestQuotaAlertConfigFromEnv(t *testing.T) {
	cases := []struct {
		warn, crit   string
		wantW, wantC float64
	}{
		{"", "", 0.20, 0.05},
		{"30", "10", 0.30, 0.10},
		{"25", "", 0.25, 0.05},
		{"", "2", 0.20, 0.02},
		{"5", "20", 0.20, 0.05}, // 反了：回退默认
		{"abc", "", 0.20, 0.05}, // 非法：回退默认
		{"0", "0", 0.20, 0.05},
		{"150", "", 0.20, 0.05},
		{"10", "10", 0.20, 0.05}, // 相等无意义
	}
	for _, c := range cases {
		t.Setenv("QUOTA_ALERT_WARN_PERCENT", c.warn)
		t.Setenv("QUOTA_ALERT_CRITICAL_PERCENT", c.crit)
		cfg := QuotaAlertConfigFromEnv()
		if cfg.WarnFraction != c.wantW || cfg.CriticalFraction != c.wantC {
			t.Errorf("warn=%q crit=%q => %.2f/%.2f, want %.2f/%.2f", c.warn, c.crit, cfg.WarnFraction, cfg.CriticalFraction, c.wantW, c.wantC)
		}
	}

	t.Setenv("QUOTA_ALERT_BONUS_RESET_ENABLED", "0")
	t.Setenv("QUOTA_ALERT_ANOMALY_ENABLED", "false")
	cfg := QuotaAlertConfigFromEnv()
	if !cfg.DisableBonusReset || !cfg.DisableAnomaly {
		t.Errorf("expected bonus reset and anomaly disabled via env, got %+v", cfg)
	}
}

func makeMultiBucketQuota(id, email string, updated time.Time, mutate func(*AccountQuota)) *CockpitQuotaResponse {
	acc := AccountQuota{
		ID:        id,
		Email:     email,
		IsCurrent: true,
		UpdatedAt: updated.UnixMilli(),
	}
	if mutate != nil {
		mutate(&acc)
	}
	return &CockpitQuotaResponse{CurrentAccount: &acc, Accounts: []AccountQuota{acc}}
}

func metricAt(frac float64, reset time.Time) *QuotaMetric {
	return &QuotaMetric{
		RemainingFraction: frac,
		RemainingPercent:  frac * 100,
		ResetTime:         reset.Format(time.RFC3339),
	}
}

func TestAlertAllFiveBucketsAndWeeklyOmitsETA(t *testing.T) {
	now := t0
	reset5h := t0.Add(4 * time.Hour)
	resetWeekly := t0.Add(3*24*time.Hour + 5*time.Hour)
	var sent []QuotaAlert

	a := newQuotaAlerter(QuotaAlertConfig{
		WarnFraction: 0.20, CriticalFraction: 0.05,
		LowConfirmDuration:   -1,
		BonusConfirmDuration: -1,
		RapidConfirmDuration: -1,
		Lang:                 func() string { return "zh" },
		Now:                  func() time.Time { return now },
		Notify:               func(al QuotaAlert) { sent = append(sent, al) },
	})

	// 1. Weekly bucket drops steadily (4 samples) down to 18% -> must alert WITHOUT 60m ETA prediction, with day countdown
	for _, f := range []float64{0.30, 0.26, 0.22, 0.18} {
		now = now.Add(10 * time.Minute)
		a.Observe(makeMultiBucketQuota("acc-1", "dev@example.com", now, func(acc *AccountQuota) {
			acc.Gemini5h = metricAt(0.80, reset5h)
			acc.GeminiWeekly = metricAt(f, resetWeekly)
			acc.Claude5h = metricAt(0.90, reset5h)
			acc.ClaudeWeekly = metricAt(0.90, resetWeekly)
			acc.Gemini4Argon = metricAt(0.90, reset5h)
		}), "")
	}
	if len(sent) != 1 || sent[0].Level != "warn" {
		t.Fatalf("expected 1 weekly warn alert, got %+v", sent)
	}
	if !strings.Contains(sent[0].Title, "Gemini 周额度") || !strings.Contains(sent[0].Title, "18%") {
		t.Errorf("unexpected weekly title: %q", sent[0].Title)
	}
	if strings.Contains(sent[0].Body, "预计") {
		t.Errorf("weekly alert must not include 60m linear ETA: %q", sent[0].Body)
	}
	if !strings.Contains(sent[0].Body, "3d 4h") {
		t.Errorf("weekly alert should display day+hour reset countdown: %q", sent[0].Body)
	}

	// 2. Claude 5h & Gemini 4 Argon simultaneously cross low thresholds -> aggregated into ONE push
	now = now.Add(10 * time.Minute)
	a.Observe(makeMultiBucketQuota("acc-1", "dev@example.com", now, func(acc *AccountQuota) {
		acc.Gemini5h = metricAt(0.80, reset5h)
		acc.GeminiWeekly = metricAt(0.17, resetWeekly)
		acc.Claude5h = metricAt(0.15, reset5h)
		acc.ClaudeWeekly = metricAt(0.90, resetWeekly)
		acc.Gemini4Argon = metricAt(0.04, reset5h)
	}), "")
	if len(sent) != 2 {
		t.Fatalf("expected 1 aggregated alert for simultaneous Claude 5h + Argon drop, got %+v", sent)
	}
	if sent[1].Level != "critical" || !strings.Contains(sent[1].Body, "Claude 5h") || !strings.Contains(sent[1].Body, "Gemini 4 Argon") {
		t.Errorf("aggregated alert should escalate to critical and list both buckets: %+v", sent[1])
	}

	// 3. Claude Weekly on a FREE tier account (nil 5h pools)
	now = now.Add(10 * time.Minute)
	a.Observe(makeMultiBucketQuota("acc-free", "free@example.com", now, func(acc *AccountQuota) {
		acc.SubscriptionTier = "FREE"
		acc.ClaudeWeekly = metricAt(0.12, resetWeekly)
	}), "")
	if len(sent) != 3 || !strings.Contains(sent[2].Title, "Claude 周额度") {
		t.Fatalf("expected Claude Weekly alert for FREE tier account, got %+v", sent)
	}
}

func TestAlertLegacyStateFileCompatibility(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "quota_alert_state.json")
	reset := t0.Add(4 * time.Hour)
	legacy := `{"acc-1|` + reset.Format(time.RFC3339) + `":{"level":"warn","reset_time":"` + reset.Format(time.RFC3339) + `"}}`
	if err := os.WriteFile(statePath, []byte(legacy), 0600); err != nil {
		t.Fatal(err)
	}

	var sent []QuotaAlert
	now := t0.Add(10 * time.Minute)
	a := newQuotaAlerter(QuotaAlertConfig{
		WarnFraction: 0.20, CriticalFraction: 0.05,
		StatePath:            statePath,
		LowConfirmDuration:   -1,
		BonusConfirmDuration: -1,
		RapidConfirmDuration: -1,
		Lang:                 func() string { return "zh" },
		Now:                  func() time.Time { return now },
		Notify:               func(al QuotaAlert) { sent = append(sent, al) },
	})
	a.Observe(quotaFor("acc-1", "a@x.com", 0.15, now, reset), "")
	if len(sent) != 0 {
		t.Fatalf("legacy state entry must suppress duplicate gemini_5h warn, got %+v", sent)
	}
}

func TestAlertBonusResetEarlyRefillAndGuards(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	now := t0
	reset5h := t0.Add(4 * time.Hour)
	resetWeekly := t0.Add(5 * 24 * time.Hour)
	var sent []QuotaAlert

	a := newQuotaAlerter(QuotaAlertConfig{
		WarnFraction: 0.20, CriticalFraction: 0.05,
		StatePath:            statePath,
		LowConfirmDuration:   -1,
		BonusConfirmDuration: -1,
		RapidConfirmDuration: -1,
		Lang:                 func() string { return "zh" },
		Now:                  func() time.Time { return now },
		Notify:               func(al QuotaAlert) { sent = append(sent, al) },
	})

	// Initial reading: 5h at 18% (fires warn), weekly at 12% (fires warn), claude weekly at 30%
	now = now.Add(5 * time.Minute)
	a.Observe(makeMultiBucketQuota("acc-1", "dev@example.com", now, func(acc *AccountQuota) {
		acc.Gemini5h = metricAt(0.18, reset5h)
		acc.GeminiWeekly = metricAt(0.12, resetWeekly)
		acc.Claude5h = metricAt(0.25, reset5h)
		acc.ClaudeWeekly = metricAt(0.30, resetWeekly)
	}), "")
	if len(sent) != 1 || sent[0].Level != "warn" {
		t.Fatalf("expected initial warn, got %+v", sent)
	}

	// Non-weekly buckets (Gemini 5h, Claude 5h, Claude Weekly) early-refilling must NOT trigger bonus_reset.
	now = now.Add(5 * time.Minute)
	a.Observe(makeMultiBucketQuota("acc-1", "dev@example.com", now, func(acc *AccountQuota) {
		acc.Gemini5h = metricAt(1.00, reset5h.Add(5*time.Hour))
		acc.GeminiWeekly = metricAt(0.12, resetWeekly)
		acc.Claude5h = metricAt(1.00, reset5h.Add(5*time.Hour))
		acc.ClaudeWeekly = metricAt(1.00, resetWeekly.Add(24*time.Hour))
	}), "")
	if len(sent) != 1 {
		t.Fatalf("only Gemini Weekly should trigger bonus_reset, got %+v", sent)
	}

	// Official Gemini Weekly bonus reset 4d+ BEFORE scheduled reset (even in-place with same resetTime):
	// fires single Gemini Weekly bonus_reset showing 12% -> 99%.
	now = now.Add(10 * time.Minute)
	a.Observe(makeMultiBucketQuota("acc-1", "dev@example.com", now, func(acc *AccountQuota) {
		acc.Gemini5h = metricAt(0.98, reset5h.Add(5*time.Hour))
		acc.GeminiWeekly = metricAt(0.99, resetWeekly) // in-place refill with identical resetTime
	}), "")
	if len(sent) != 2 || sent[1].Level != "bonus_reset" {
		t.Fatalf("expected 1 Gemini Weekly bonus_reset alert, got %+v", sent)
	}
	if !strings.Contains(sent[1].Title, "Gemini 周额度") || !strings.Contains(sent[1].Body, "12% → 99%") {
		t.Errorf("unexpected Gemini Weekly bonus_reset alert: title=%q body=%q", sent[1].Title, sent[1].Body)
	}

	// After in-place refill (same resetTime), dropping to 18% again must re-arm Gemini Weekly warn!
	now = now.Add(30 * time.Minute)
	a.Observe(makeMultiBucketQuota("acc-1", "dev@example.com", now, func(acc *AccountQuota) {
		acc.Gemini5h = metricAt(0.90, reset5h.Add(5*time.Hour))
		acc.GeminiWeekly = metricAt(0.18, resetWeekly)
	}), "")
	if len(sent) != 3 || sent[2].Level != "warn" {
		t.Fatalf("in-place refill must re-arm low-quota warn, got %+v", sent)
	}

	// Guard 1: Switching accounts (acc-1 18% -> acc-2 100%) must NOT fire bonus_reset
	now = now.Add(5 * time.Minute)
	a.Observe(makeMultiBucketQuota("acc-2", "other@example.com", now, func(acc *AccountQuota) {
		acc.GeminiWeekly = metricAt(1.00, resetWeekly)
	}), "")
	if len(sent) != 3 {
		t.Fatalf("switching accounts must never fire bonus_reset, got %+v", sent)
	}

	// Guard 2: Small jump (+15% from 0.85 -> 1.00) on Gemini Weekly must NOT fire bonus_reset
	// Advance 20m (> anomalyRapidWindow) so 1.00 -> 0.85 does not trigger rapid-drop anomaly.
	now = now.Add(20 * time.Minute)
	a.Observe(makeMultiBucketQuota("acc-2", "other@example.com", now, func(acc *AccountQuota) {
		acc.GeminiWeekly = metricAt(0.85, resetWeekly)
	}), "")
	now = now.Add(5 * time.Minute)
	a.Observe(makeMultiBucketQuota("acc-2", "other@example.com", now, func(acc *AccountQuota) {
		acc.GeminiWeekly = metricAt(1.00, resetWeekly)
	}), "")
	if len(sent) != 3 {
		t.Fatalf("small refill (+15%%) must not trigger bonus_reset, got %+v", sent)
	}

	// Guard 3: Refill within 2h of scheduled weekly reset (on-time reset) must NOT fire bonus_reset
	now = resetWeekly.Add(-90 * time.Minute)
	a.Observe(makeMultiBucketQuota("acc-2", "other@example.com", now, func(acc *AccountQuota) {
		acc.GeminiWeekly = metricAt(0.40, resetWeekly)
	}), "")
	now = resetWeekly.Add(-30 * time.Minute)
	a.Observe(makeMultiBucketQuota("acc-2", "other@example.com", now, func(acc *AccountQuota) {
		acc.GeminiWeekly = metricAt(1.00, resetWeekly.Add(7*24*time.Hour))
	}), "")
	if len(sent) != 3 {
		t.Fatalf("refill near scheduled weekly reset must not fire bonus_reset, got %+v", sent)
	}
}

func TestAlertRapidDropAndIdleRemoved(t *testing.T) {
	now := t0
	reset5h := t0.Add(4 * time.Hour)
	resetWeekly := t0.Add(5 * 24 * time.Hour)
	var sent []QuotaAlert

	// Uses real production defaults: 60s confirmation for low/rapid, 6m for bonus.
	a := newQuotaAlerter(QuotaAlertConfig{
		WarnFraction: 0.20, CriticalFraction: 0.05,
		Lang:   func() string { return "zh" },
		Now:    func() time.Time { return now },
		Notify: func(al QuotaAlert) { sent = append(sent, al) },
	})

	// 1. Active mode: Weekly drops 18% in 10 minutes (82% -> 64%).
	// First sample below peak enters pending confirmation (does not fire immediately).
	now = now.Add(5 * time.Minute)
	a.Observe(makeMultiBucketQuota("acc-1", "dev@example.com", now, func(acc *AccountQuota) {
		acc.Gemini5h = metricAt(0.95, reset5h)
		acc.GeminiWeekly = metricAt(0.82, resetWeekly)
	}), "")
	now = now.Add(10 * time.Minute)
	a.Observe(makeMultiBucketQuota("acc-1", "dev@example.com", now, func(acc *AccountQuota) {
		acc.Gemini5h = metricAt(0.65, reset5h) // 30% drop on 5h is below 45% rapid threshold -> silent
		acc.GeminiWeekly = metricAt(0.64, resetWeekly)
	}), "")
	if len(sent) != 0 {
		t.Fatalf("first rapid-drop sample must wait for 60s confirmation, got %+v", sent)
	}
	// Confirmed 60s later -> fires rapid drop anomaly.
	now = now.Add(60 * time.Second)
	a.Observe(makeMultiBucketQuota("acc-1", "dev@example.com", now, func(acc *AccountQuota) {
		acc.Gemini5h = metricAt(0.65, reset5h)
		acc.GeminiWeekly = metricAt(0.64, resetWeekly)
	}), "")
	if len(sent) != 1 || sent[0].Level != "anomaly" || !strings.Contains(sent[0].Title, "短时骤降") {
		t.Fatalf("expected confirmed rapid drop anomaly for weekly -18%%, got %+v", sent)
	}

	// Cooldown guard: another rapid weekly drop 10m later must be suppressed (4h cooldown)
	now = now.Add(10 * time.Minute)
	a.Observe(makeMultiBucketQuota("acc-1", "dev@example.com", now, func(acc *AccountQuota) {
		acc.Gemini5h = metricAt(0.60, reset5h)
		acc.GeminiWeekly = metricAt(0.45, resetWeekly)
	}), "")
	now = now.Add(60 * time.Second)
	a.Observe(makeMultiBucketQuota("acc-1", "dev@example.com", now, func(acc *AccountQuota) {
		acc.Gemini5h = metricAt(0.60, reset5h)
		acc.GeminiWeekly = metricAt(0.45, resetWeekly)
	}), "")
	if len(sent) != 1 {
		t.Fatalf("rapid drop must obey 4h cooldown, got %+v", sent)
	}

	// 2. Idle-drop alerts are permanently removed (Option A): a moderate 18% drop on 5h over 35m
	// (below 45% rapid threshold) must NOT fire any idle alert.
	now = now.Add(25 * time.Minute)
	a.Observe(makeMultiBucketQuota("acc-1", "dev@example.com", now, func(acc *AccountQuota) {
		acc.Gemini5h = metricAt(0.42, reset5h)
		acc.GeminiWeekly = metricAt(0.45, resetWeekly)
	}), "")
	now = now.Add(10 * time.Minute)
	a.Observe(makeMultiBucketQuota("acc-1", "dev@example.com", now, func(acc *AccountQuota) {
		acc.Gemini5h = metricAt(0.24, reset5h)
		acc.GeminiWeekly = metricAt(0.45, resetWeekly)
	}), "")
	if len(sent) != 1 {
		t.Fatalf("idle drop alerts must stay removed, got %+v", sent)
	}
}

func TestAlertTrilingualLocalization(t *testing.T) {
	reset5h := t0.Add(3 * time.Hour)
	for _, tc := range []struct {
		lang      string
		wantWarn  string
		wantBonus string
		wantRapid string
	}{
		{"zh", "⚠️ Gemini 5h 额度仅剩 18%", "🎁 Gemini 周额度已提前回满", "⚡ Gemini 周额度短时骤降 20%"},
		{"zh-Hant", "⚠️ Gemini 5h 額度僅剩 18%", "🎁 Gemini 週額度已提前回滿", "⚡ Gemini 週額度短時驟降 20%"},
		{"en", "⚠️ Gemini 5h quota down to 18%", "🎁 Gemini Weekly refilled early", "⚡ Gemini Weekly quota dropped 20% rapidly"},
		{"ja", "⚠️ Gemini 5h クォータ残り 18%", "🎁 Gemini 週間枠が早期回復", "⚡ Gemini 週間クォータが短時間で 20% 急減"},
		{"tr", "⚠️ Gemini 5h kotası: %18 kaldı", "🎁 Gemini Haftalık kotası erken yenilendi", "⚡ Gemini Haftalık kotası hızla %20 düştü"},
		{"it", "⚠️ Quota Gemini 5h al 18%", "🎁 Quota Gemini settimanale rinnovata in anticipo", "⚡ Quota Gemini settimanale calata rapidamente del 20%"},
		{"pl", "⚠️ Limit Gemini 5h: pozostało 18%", "🎁 Limit Gemini (tydzień) odnowiony wcześniej", "⚡ Limit Gemini (tydzień) gwałtownie spadł o 20%"},
		{"ar", "⚠️ انخفضت حصة Gemini 5h إلى 18%", "🎁 أُعيدت تعبئة حصة Gemini الأسبوعي مبكراً", "⚡ انخفضت حصة Gemini الأسبوعي بنسبة 20% بسرعة"},
		{"uk", "⚠️ Квота Gemini 5h: залишилося 18%", "🎁 Квота Gemini (тиждень) оновилася достроково", "⚡ Квота Gemini (тиждень) різко впала на 20%"},
		{"he", "⚠️ מכסת Gemini 5h ירדה ל-18%", "🎁 מכסת Gemini שבועי התחדשה מוקדם", "⚡ מכסת Gemini שבועי ירדה בחדות ב-20%"},
		{"iw-IL", "⚠️ מכסת Gemini 5h ירדה ל-18%", "🎁 מכסת Gemini שבועי התחדשה מוקדם", "⚡ מכסת Gemini שבועי ירדה בחדות ב-20%"},
		{"ms", "⚠️ Kuota Gemini 5h tinggal 18%", "🎁 Kuota Gemini Mingguan diisi semula lebih awal", "⚡ Kuota Gemini Mingguan menurun mendadak sebanyak 20%"},
	} {
		now := t0
		var sent []QuotaAlert
		a := newQuotaAlerter(QuotaAlertConfig{
			WarnFraction: 0.20, CriticalFraction: 0.05,
			Lang:   func() string { return tc.lang },
			Now:    func() time.Time { return now },
			Notify: func(al QuotaAlert) { sent = append(sent, al) },
		})

		// Warn (Gemini 5h at 18%, Gemini Weekly at 40%) -> confirmed after 60s
		now = now.Add(5 * time.Minute)
		a.Observe(makeMultiBucketQuota("acc-1", "dev@example.com", now, func(acc *AccountQuota) {
			acc.Gemini5h = metricAt(0.18, reset5h)
			acc.GeminiWeekly = metricAt(0.40, t0.Add(5*24*time.Hour))
		}), "")
		now = now.Add(60 * time.Second)
		a.Observe(makeMultiBucketQuota("acc-1", "dev@example.com", now, func(acc *AccountQuota) {
			acc.Gemini5h = metricAt(0.18, reset5h)
			acc.GeminiWeekly = metricAt(0.40, t0.Add(5*24*time.Hour))
		}), "")

		// Bonus reset on Gemini Weekly (40% -> 100%) -> confirmed across 6m LS cache window
		now = now.Add(5 * time.Minute)
		a.Observe(makeMultiBucketQuota("acc-1", "dev@example.com", now, func(acc *AccountQuota) {
			acc.Gemini5h = metricAt(1.00, reset5h.Add(5*time.Hour))
			acc.GeminiWeekly = metricAt(1.00, t0.Add(7*24*time.Hour))
		}), "")
		now = now.Add(6 * time.Minute)
		a.Observe(makeMultiBucketQuota("acc-1", "dev@example.com", now, func(acc *AccountQuota) {
			acc.Gemini5h = metricAt(1.00, reset5h.Add(5*time.Hour))
			acc.GeminiWeekly = metricAt(1.00, t0.Add(7*24*time.Hour))
		}), "")

		// Rapid drop on weekly (-20%: 100% -> 80%) -> confirmed after 60s
		now = now.Add(5 * time.Minute)
		a.Observe(makeMultiBucketQuota("acc-1", "dev@example.com", now, func(acc *AccountQuota) {
			acc.Gemini5h = metricAt(0.90, reset5h.Add(5*time.Hour))
			acc.GeminiWeekly = metricAt(0.80, t0.Add(7*24*time.Hour))
		}), "")
		now = now.Add(60 * time.Second)
		a.Observe(makeMultiBucketQuota("acc-1", "dev@example.com", now, func(acc *AccountQuota) {
			acc.Gemini5h = metricAt(0.90, reset5h.Add(5*time.Hour))
			acc.GeminiWeekly = metricAt(0.80, t0.Add(7*24*time.Hour))
		}), "")

		if len(sent) != 3 {
			t.Fatalf("[%s] expected 3 alerts, got %d: %+v", tc.lang, len(sent), sent)
		}
		if sent[0].Title != tc.wantWarn {
			t.Errorf("[%s] warn title = %q, want %q", tc.lang, sent[0].Title, tc.wantWarn)
		}
		if sent[1].Title != tc.wantBonus {
			t.Errorf("[%s] bonus title = %q, want %q", tc.lang, sent[1].Title, tc.wantBonus)
		}
		if sent[2].Title != tc.wantRapid {
			t.Errorf("[%s] rapid title = %q, want %q", tc.lang, sent[2].Title, tc.wantRapid)
		}
	}
}

func TestStartQuotaAlerterUsesCustomFetchQuotaWithoutCockpit(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var notified atomic.Int32
	done := make(chan QuotaAlert, 1)
	reset := time.Now().Add(3 * time.Hour)

	StartQuotaAlerter(ctx, QuotaAlertConfig{
		WarnFraction:       0.20,
		CriticalFraction:   0.05,
		LowConfirmDuration: 40 * time.Millisecond,
		PollInterval:       20 * time.Millisecond,
		Lang:               func() string { return "en" },
		FetchQuota: func() (*CockpitQuotaResponse, string, error) {
			return makeMultiBucketQuota("live:u@example.com", "u@example.com", time.Now(), func(acc *AccountQuota) {
				acc.Gemini5h = metricAt(0.12, reset)
			}), "u@example.com", nil
		},
		Notify: func(a QuotaAlert) {
			if notified.Add(1) == 1 {
				done <- a
			}
		},
	})

	select {
	case a := <-done:
		if a.Level != "warn" || !strings.Contains(a.Title, "Gemini 5h quota down to 12%") {
			t.Errorf("unexpected alert from custom FetchQuota: %+v", a)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for StartQuotaAlerter custom FetchQuota alert")
	}
}

func TestBonusResetCompactTitlesForLockScreen(t *testing.T) {
	acc := &AccountQuota{ID: "acc-1", Email: "kenji@gmail.com"}
	weeklySpec := monitoredBuckets[1] // gemini_weekly
	fiveHSpec := monitoredBuckets[0]  // gemini_5h
	resetAt := time.Date(2026, 11, 28, 17, 40, 3, 0, time.UTC)
	now := time.Date(2026, 11, 23, 20, 7, 42, 0, time.UTC)

	singleHit := []bonusResetHit{{
		spec:      weeklySpec,
		bonusKey:  "k1",
		prevFrac:  0.52,
		curFrac:   0.99,
		prevReset: resetAt,
	}}
	multiHits := []bonusResetHit{
		singleHit[0],
		{spec: fiveHSpec, bonusKey: "k2", prevFrac: 0.40, curFrac: 1.00, prevReset: now.Add(3 * time.Hour)},
	}

	for _, tc := range []struct {
		lang       string
		wantSingle string
		wantMulti  string
	}{
		{"zh", "🎁 Gemini 周额度已提前回满", "🎁 Antigravity 额度已提前回满"},
		{"zh-Hant", "🎁 Gemini 週額度已提前回滿", "🎁 Antigravity 額度已提前回滿"},
		{"en", "🎁 Gemini Weekly refilled early", "🎁 Antigravity refilled early"},
		{"ja", "🎁 Gemini 週間枠が早期回復", "🎁 Antigravity 枠が早期回復"},
		{"tr", "🎁 Gemini Haftalık kotası erken yenilendi", "🎁 Antigravity kotası erken yenilendi"},
		{"uk", "🎁 Квота Gemini (тиждень) оновилася достроково", "🎁 Квоту Antigravity оновлено достроково"},
		{"he", "🎁 מכסת Gemini שבועי התחדשה מוקדם", "🎁 מכסת Antigravity התחדשה מוקדם"},
		{"ms", "🎁 Kuota Gemini Mingguan diisi semula lebih awal", "🎁 Kuota Antigravity diisi semula lebih awal"},
	} {
		gotSingle := buildBonusResetAlert(tc.lang, acc, singleHit, now)
		if gotSingle.Title != tc.wantSingle {
			t.Errorf("[%s] single weekly bonus title = %q, want %q", tc.lang, gotSingle.Title, tc.wantSingle)
		}
		gotMulti := buildBonusResetAlert(tc.lang, acc, multiHits, now)
		if gotMulti.Title != tc.wantMulti {
			t.Errorf("[%s] multi bonus title = %q, want %q", tc.lang, gotMulti.Title, tc.wantMulti)
		}
	}
}

func TestAlertSuppressesMirroredArgonAcrossAllAlertTypes(t *testing.T) {
	now := t0
	reset5h := t0.Add(4 * time.Hour)
	reset5hJitter := reset5h.Add(-1 * time.Second) // real 1s model-vs-bucket jitter
	resetWeekly := t0.Add(5 * 24 * time.Hour)

	var sent []QuotaAlert
	a := newQuotaAlerter(QuotaAlertConfig{
		WarnFraction:         0.20,
		CriticalFraction:     0.05,
		LowConfirmDuration:   -1,
		BonusConfirmDuration: -1,
		RapidConfirmDuration: -1,
		Lang:                 func() string { return "zh" },
		Now:                  func() time.Time { return now },
		Notify:               func(al QuotaAlert) { sent = append(sent, al) },
	})

	// 1. Steady drop to 18%: both Gemini5h and mirrored Gemini4Argon cross warn threshold.
	// Only Gemini 5h should alert (single-bucket title, no phantom "Gemini 4 Argon").
	for _, f := range []float64{0.60, 0.45, 0.18} {
		now = now.Add(5 * time.Minute)
		a.Observe(makeMultiBucketQuota("acc-1", "dev@example.com", now, func(acc *AccountQuota) {
			acc.Gemini5h = metricAt(f, reset5h)
			acc.GeminiWeekly = metricAt(0.45, resetWeekly)
			acc.Gemini4Argon = metricAt(f, reset5hJitter)
		}), "")
	}
	if len(sent) != 1 {
		t.Fatalf("expected 1 low-quota alert (not duplicated for Argon), got %d: %+v", len(sent), sent)
	}
	if strings.Contains(sent[0].Title, "Argon") || strings.Contains(sent[0].Body, "Argon") {
		t.Errorf("mirrored Argon must not appear in low-quota alert: title=%q body=%q", sent[0].Title, sent[0].Body)
	}

	// 2. Official early refill on GeminiWeekly (45% -> 100%) alongside Gemini5h & mirrored Argon (new 5h cycle):
	// must emit single-bucket Gemini Weekly bonus reset without Argon.
	reset5hNext := reset5h.Add(5 * time.Hour)
	reset5hNextJitter := reset5hNext.Add(-1 * time.Second)
	now = now.Add(10 * time.Minute)
	a.Observe(makeMultiBucketQuota("acc-1", "dev@example.com", now, func(acc *AccountQuota) {
		acc.Gemini5h = metricAt(1.0, reset5hNext)
		acc.GeminiWeekly = metricAt(1.0, resetWeekly.Add(24*time.Hour))
		acc.Gemini4Argon = metricAt(1.0, reset5hNextJitter)
	}), "")
	if len(sent) != 2 || sent[1].Level != "bonus_reset" {
		t.Fatalf("expected 1 bonus_reset alert, got %+v", sent)
	}
	if strings.Contains(sent[1].Title, "Argon") || strings.Contains(sent[1].Body, "Argon") || !strings.Contains(sent[1].Title, "Gemini 周额度") {
		t.Errorf("expected single-bucket Gemini Weekly bonus reset without Argon, got title=%q body=%q", sent[1].Title, sent[1].Body)
	}

	// 3. Rapid 15m drop (100% -> 50%, >=45% threshold) on both Gemini5h and mirrored Argon:
	// must emit single-bucket anomaly without Argon.
	now = now.Add(5 * time.Minute)
	a.Observe(makeMultiBucketQuota("acc-1", "dev@example.com", now, func(acc *AccountQuota) {
		acc.Gemini5h = metricAt(0.50, reset5hNext)
		acc.GeminiWeekly = metricAt(0.95, resetWeekly.Add(24*time.Hour))
		acc.Gemini4Argon = metricAt(0.50, reset5hNextJitter)
	}), "")
	if len(sent) != 3 || sent[2].Level != "anomaly" {
		t.Fatalf("expected 1 rapid anomaly alert, got %+v", sent)
	}
	if strings.Contains(sent[2].Title, "Argon") || strings.Contains(sent[2].Body, "Argon") {
		t.Errorf("mirrored Argon must not appear in anomaly alert: title=%q body=%q", sent[2].Title, sent[2].Body)
	}
}

func TestAlertIgnoresPlaceholderAndNormalizesMissingFraction(t *testing.T) {
	p := placeholderReadyMetric()
	if p.RemainingFraction != 1.0 || p.RemainingPercent != 100 || !p.IsPlaceholder {
		t.Fatalf("unexpected placeholderReadyMetric: %+v", p)
	}

	now := t0
	reset5h := t0.Add(4 * time.Hour)
	resetWeekly := t0.Add(5 * 24 * time.Hour)

	var sent []QuotaAlert
	a := newQuotaAlerter(QuotaAlertConfig{
		WarnFraction:         0.20,
		CriticalFraction:     0.05,
		LowConfirmDuration:   -1,
		BonusConfirmDuration: -1,
		RapidConfirmDuration: -1,
		Lang:                 func() string { return "zh" },
		Now:                  func() time.Time { return now },
		Notify:               func(al QuotaAlert) { sent = append(sent, al) },
	})

	// 1. Real reading at 40% weekly.
	a.Observe(makeMultiBucketQuota("acc-1", "dev@example.com", now, func(acc *AccountQuota) {
		acc.Gemini5h = metricAt(0.95, reset5h)
		acc.GeminiWeekly = metricAt(0.40, resetWeekly)
		acc.ClaudeWeekly = metricAt(0.50, resetWeekly)
	}), "")

	// 2. Transient Cockpit fallback omits weekly buckets -> synthetic placeholders must NOT trigger
	// false critical (0%), false bonus_reset (40% -> 100%), or pollute previous-value tracker.
	now = now.Add(30 * time.Second)
	a.Observe(makeMultiBucketQuota("acc-1", "dev@example.com", now, func(acc *AccountQuota) {
		acc.Gemini5h = metricAt(0.95, reset5h)
		acc.GeminiWeekly = placeholderReadyMetric()
		acc.ClaudeWeekly = placeholderReadyMetric()
	}), "")

	// 3. Next live poll restores real readings -> must NOT trigger false rapid anomaly drop (100% -> 39%).
	now = now.Add(30 * time.Second)
	a.Observe(makeMultiBucketQuota("acc-1", "dev@example.com", now, func(acc *AccountQuota) {
		acc.Gemini5h = metricAt(0.94, reset5h)
		acc.GeminiWeekly = metricAt(0.39, resetWeekly)
		acc.ClaudeWeekly = metricAt(0.49, resetWeekly)
	}), "")

	// 4. Defensive normalization: a non-placeholder metric with RemainingPercent=100 but unset
	// RemainingFraction=0 must normalize to 1.0 and never fire a false critical exhausted alert.
	now = now.Add(30 * time.Second)
	a.Observe(makeMultiBucketQuota("acc-1", "dev@example.com", now, func(acc *AccountQuota) {
		acc.Gemini5h = &QuotaMetric{RemainingPercent: 100, ResetFriendly: "就绪"}
		acc.GeminiWeekly = metricAt(0.39, resetWeekly)
		acc.ClaudeWeekly = metricAt(0.49, resetWeekly)
	}), "")

	if len(sent) != 0 {
		t.Fatalf("expected 0 alerts across placeholder & missing-fraction snapshots, got %d: %+v", len(sent), sent)
	}
}

func TestAlertIgnoresOutOfOrderStaleSnapshot(t *testing.T) {
	now := t0
	reset5h := t0.Add(4 * time.Hour)
	resetWeekly := t0.Add(3 * 24 * time.Hour)

	var sent []QuotaAlert
	a := newQuotaAlerter(QuotaAlertConfig{
		WarnFraction:         0.20,
		CriticalFraction:     0.05,
		LowConfirmDuration:   -1,
		BonusConfirmDuration: -1,
		RapidConfirmDuration: -1,
		Lang:                 func() string { return "zh" },
		Now:                  func() time.Time { return now },
		Notify:               func(al QuotaAlert) { sent = append(sent, al) },
	})

	// 1. Fresh live snapshot: Gemini Weekly is at 12% (fires warn).
	a.Observe(makeMultiBucketQuota("acc-1", "taojiuzhen@gmail.com", now, func(acc *AccountQuota) {
		acc.Gemini5h = metricAt(0.40, reset5h)
		acc.GeminiWeekly = metricAt(0.12, resetWeekly)
	}), "taojiuzhen@gmail.com")
	if len(sent) != 1 || sent[0].Level != "warn" {
		t.Fatalf("expected initial warn, got %+v", sent)
	}

	// 2. Stale Cockpit cache snapshot from 28 hours earlier (33% weekly, 93% 5h) arrives out of order:
	// MUST be ignored so prevFrac stays 12%, NOT overwritten with 33%.
	staleAt := now.Add(-28 * time.Hour)
	now = now.Add(30 * time.Second)
	a.Observe(makeMultiBucketQuota("acc-1", "taojiuzhen@gmail.com", staleAt, func(acc *AccountQuota) {
		acc.Gemini5h = metricAt(0.93, staleAt.Add(3*time.Hour))
		acc.GeminiWeekly = metricAt(0.33, resetWeekly)
	}), "taojiuzhen@gmail.com")
	if len(sent) != 1 {
		t.Fatalf("stale snapshot must not fire any alert, got %+v", sent)
	}

	// 3. Official early refill on Gemini Weekly: must report 12% -> 99% (not 33% -> 99%).
	now = now.Add(30 * time.Second)
	a.Observe(makeMultiBucketQuota("acc-1", "taojiuzhen@gmail.com", now, func(acc *AccountQuota) {
		acc.Gemini5h = metricAt(0.98, now.Add(5*time.Hour))
		acc.GeminiWeekly = metricAt(0.99, now.Add(7*24*time.Hour))
	}), "taojiuzhen@gmail.com")
	if len(sent) != 2 || sent[1].Level != "bonus_reset" {
		t.Fatalf("expected 1 bonus_reset alert, got %+v", sent)
	}
	if !strings.Contains(sent[1].Body, "12% → 99%") {
		t.Fatalf("bonus_reset body must preserve live baseline 12%% -> 99%%, got %q", sent[1].Body)
	}
}

func TestAlertPersistsWeeklyBaselineAcrossRestartAndResetsOnAccountSwitch(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "quota_alert_state.json")
	now := t0
	resetWeeklyA := t0.Add(3 * 24 * time.Hour)
	resetWeeklyB := t0.Add(4 * 24 * time.Hour)

	// Phase 1: Account A observed at 12% Gemini Weekly before gateway restart (confirmed after 60s).
	var sent1 []QuotaAlert
	a1 := newQuotaAlerter(QuotaAlertConfig{
		WarnFraction:     0.20,
		CriticalFraction: 0.05,
		StatePath:        statePath,
		Lang:             func() string { return "zh" },
		Now:              func() time.Time { return now },
		Notify:           func(al QuotaAlert) { sent1 = append(sent1, al) },
	})
	a1.Observe(makeMultiBucketQuota("acc-a", "a@example.com", now, func(acc *AccountQuota) {
		acc.GeminiWeekly = metricAt(0.12, resetWeeklyA)
	}), "a@example.com")
	now = now.Add(60 * time.Second)
	a1.Observe(makeMultiBucketQuota("acc-a", "a@example.com", now, func(acc *AccountQuota) {
		acc.GeminiWeekly = metricAt(0.12, resetWeeklyA)
	}), "a@example.com")
	if len(sent1) != 1 || sent1[0].Level != "warn" {
		t.Fatalf("phase 1 expected warn, got %+v", sent1)
	}

	// Phase 2: Gateway restarts on SAME account A; stale pre-restart snapshot is ignored,
	// then fresh early reset (99%) stays stable across 6m LS cache window and triggers 12% -> 99%!
	now = now.Add(5 * time.Minute)
	var sent2 []QuotaAlert
	a2 := newQuotaAlerter(QuotaAlertConfig{
		WarnFraction:     0.20,
		CriticalFraction: 0.05,
		StatePath:        statePath,
		Lang:             func() string { return "zh" },
		Now:              func() time.Time { return now },
		Notify:           func(al QuotaAlert) { sent2 = append(sent2, al) },
	})
	// Out-of-order stale snapshot right after restart must be ignored.
	a2.Observe(makeMultiBucketQuota("acc-a", "a@example.com", t0.Add(-10*time.Hour), func(acc *AccountQuota) {
		acc.GeminiWeekly = metricAt(0.33, resetWeeklyA)
	}), "a@example.com")
	if len(sent2) != 0 {
		t.Fatalf("stale snapshot after restart must be ignored, got %+v", sent2)
	}
	newResetA := now.Add(7 * 24 * time.Hour)
	a2.Observe(makeMultiBucketQuota("acc-a", "a@example.com", now, func(acc *AccountQuota) {
		acc.GeminiWeekly = metricAt(0.99, newResetA)
	}), "a@example.com")
	if len(sent2) != 0 {
		t.Fatalf("bonus_reset must wait for 6m cross-cache confirmation, got %+v", sent2)
	}
	now = now.Add(6 * time.Minute)
	a2.Observe(makeMultiBucketQuota("acc-a", "a@example.com", now, func(acc *AccountQuota) {
		acc.GeminiWeekly = metricAt(0.99, newResetA)
	}), "a@example.com")
	if len(sent2) != 1 || sent2[0].Level != "bonus_reset" || !strings.Contains(sent2[0].Body, "12% → 99%") {
		t.Fatalf("phase 2 expected 12%% -> 99%% bonus_reset across restart, got %+v", sent2)
	}

	// Phase 3: Account A drops to 15% (new cycle) -> persisted on disk; then gateway restarts
	// while user switched to Account B (100% weekly) -> MUST NOT fire false bonus_reset!
	now = now.Add(10 * time.Minute)
	a2.Observe(makeMultiBucketQuota("acc-a", "a@example.com", now, func(acc *AccountQuota) {
		acc.GeminiWeekly = metricAt(0.15, newResetA)
	}), "a@example.com")

	now = now.Add(5 * time.Minute)
	var sent3 []QuotaAlert
	a3 := newQuotaAlerter(QuotaAlertConfig{
		WarnFraction:     0.20,
		CriticalFraction: 0.05,
		StatePath:        statePath,
		Lang:             func() string { return "zh" },
		Now:              func() time.Time { return now },
		Notify:           func(al QuotaAlert) { sent3 = append(sent3, al) },
	})
	a3.Observe(makeMultiBucketQuota("acc-b", "b@example.com", now, func(acc *AccountQuota) {
		acc.GeminiWeekly = metricAt(1.00, resetWeeklyB)
	}), "b@example.com")
	now = now.Add(6 * time.Minute)
	a3.Observe(makeMultiBucketQuota("acc-b", "b@example.com", now, func(acc *AccountQuota) {
		acc.GeminiWeekly = metricAt(1.00, resetWeeklyB)
	}), "b@example.com")
	if len(sent3) != 0 {
		t.Fatalf("switching from account A (15%%) to account B (100%%) across restart must NOT false-alert, got %+v", sent3)
	}

	// Phase 4: Account B drops to 22%, restarts again, then B early-resets to 99% (confirmed after 6m) -> fires 22% -> 99% for B!
	now = now.Add(10 * time.Minute)
	a3.Observe(makeMultiBucketQuota("acc-b", "b@example.com", now, func(acc *AccountQuota) {
		acc.GeminiWeekly = metricAt(0.22, resetWeeklyB)
	}), "b@example.com")

	now = now.Add(5 * time.Minute)
	var sent4 []QuotaAlert
	a4 := newQuotaAlerter(QuotaAlertConfig{
		WarnFraction:     0.20,
		CriticalFraction: 0.05,
		StatePath:        statePath,
		Lang:             func() string { return "zh" },
		Now:              func() time.Time { return now },
		Notify:           func(al QuotaAlert) { sent4 = append(sent4, al) },
	})
	newResetB := now.Add(7 * 24 * time.Hour)
	a4.Observe(makeMultiBucketQuota("acc-b", "b@example.com", now, func(acc *AccountQuota) {
		acc.GeminiWeekly = metricAt(0.99, newResetB)
	}), "b@example.com")
	now = now.Add(6 * time.Minute)
	a4.Observe(makeMultiBucketQuota("acc-b", "b@example.com", now, func(acc *AccountQuota) {
		acc.GeminiWeekly = metricAt(0.99, newResetB)
	}), "b@example.com")
	if len(sent4) != 1 || sent4[0].Level != "bonus_reset" ||
		!strings.Contains(sent4[0].Body, "22% → 99%") || !strings.Contains(sent4[0].Body, "b***@example.com") {
		t.Fatalf("phase 4 expected 22%% -> 99%% bonus_reset for account B, got %+v", sent4)
	}

	// Phase 5: Switching back from B to A (100%) while running must NOT false-alert either.
	now = now.Add(10 * time.Minute)
	a4.Observe(makeMultiBucketQuota("acc-b", "b@example.com", now, func(acc *AccountQuota) {
		acc.GeminiWeekly = metricAt(0.25, newResetB)
	}), "b@example.com")
	now = now.Add(5 * time.Minute)
	a4.Observe(makeMultiBucketQuota("acc-a", "a@example.com", now, func(acc *AccountQuota) {
		acc.GeminiWeekly = metricAt(1.00, newResetA)
	}), "a@example.com")
	now = now.Add(6 * time.Minute)
	a4.Observe(makeMultiBucketQuota("acc-a", "a@example.com", now, func(acc *AccountQuota) {
		acc.GeminiWeekly = metricAt(1.00, newResetA)
	}), "a@example.com")
	if len(sent4) != 1 {
		t.Fatalf("switching back to account A must not trigger false bonus_reset, got %+v", sent4)
	}

	// Phase 6: Mismatched liveEmail absent from snapshot must be ignored (never fall back to wrong account).
	now = now.Add(5 * time.Minute)
	a4.Observe(makeMultiBucketQuota("acc-a", "a@example.com", now, func(acc *AccountQuota) {
		acc.GeminiWeekly = metricAt(0.02, newResetA)
	}), "unlisted@example.com")
	now = now.Add(60 * time.Second)
	a4.Observe(makeMultiBucketQuota("acc-a", "a@example.com", now, func(acc *AccountQuota) {
		acc.GeminiWeekly = metricAt(0.02, newResetA)
	}), "unlisted@example.com")
	if len(sent4) != 1 {
		t.Fatalf("mismatched liveEmail must not evaluate wrong account, got %+v", sent4)
	}
}

func TestQuotaAlerterHandleObserveSnapshotImmediate(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var onSnapCount atomic.Int32
	done := make(chan QuotaAlert, 2)
	resetWeekly := time.Now().Add(4 * 24 * time.Hour)

	handle := StartQuotaAlerter(ctx, QuotaAlertConfig{
		WarnFraction:         0.20,
		CriticalFraction:     0.05,
		LowConfirmDuration:   -1,
		BonusConfirmDuration: -1,
		RapidConfirmDuration: -1,
		PollInterval:         time.Hour, // long poll interval: verifies direct ObserveSnapshot acts immediately
		Lang:                 func() string { return "zh" },
		FetchQuota: func() (*CockpitQuotaResponse, string, error) {
			return nil, "", nil
		},
		OnSnapshot: func(q *CockpitQuotaResponse, email string) {
			onSnapCount.Add(1)
		},
		Notify: func(a QuotaAlert) {
			done <- a
		},
	})
	if handle == nil {
		t.Fatal("expected non-nil QuotaAlerterHandle")
	}

	t1 := time.Now()
	handle.ObserveSnapshot(makeMultiBucketQuota("acc-1", "u@example.com", t1, func(acc *AccountQuota) {
		acc.GeminiWeekly = metricAt(0.12, resetWeekly)
	}), "u@example.com")
	handle.ObserveSnapshot(makeMultiBucketQuota("acc-1", "u@example.com", t1.Add(time.Second), func(acc *AccountQuota) {
		acc.GeminiWeekly = metricAt(0.99, t1.Add(7*24*time.Hour))
	}), "u@example.com")

	var alerts []QuotaAlert
	for i := 0; i < 2; i++ {
		select {
		case a := <-done:
			alerts = append(alerts, a)
		case <-time.After(2 * time.Second):
			t.Fatalf("timed out waiting for immediate alert #%d", i+1)
		}
	}
	if alerts[0].Level != "warn" || alerts[1].Level != "bonus_reset" || !strings.Contains(alerts[1].Body, "12% → 99%") {
		t.Fatalf("unexpected immediate alerts: %+v", alerts)
	}
	if onSnapCount.Load() != 2 {
		t.Fatalf("expected OnSnapshot called 2 times, got %d", onSnapCount.Load())
	}
}

func TestAlertSuppressesUpstreamShardFlap100To75RollbackAndInPlaceSpike(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "quota_alert_state.json")
	now := time.Date(2026, 12, 2, 2, 57, 0, 0, time.UTC)
	realReset := time.Date(2026, 12, 8, 6, 5, 12, 0, time.UTC)
	fakeReset := time.Date(2026, 12, 8, 19, 30, 0, 0, time.UTC)

	var sent []QuotaAlert
	a := newQuotaAlerter(QuotaAlertConfig{
		WarnFraction:     0.20,
		CriticalFraction: 0.05,
		StatePath:        statePath,
		Lang:             func() string { return "zh" },
		Now:              func() time.Time { return now },
		Notify:           func(al QuotaAlert) { sent = append(sent, al) },
	})

	// Case 1: Exact replay of 2026-12-02 03:30->03:35 incident:
	// 75.3% (realReset) -> 100% (fakeReset, cached 5m across 10 polls) -> 75.3% (realReset).
	a.Observe(makeMultiBucketQuota("acc-1", "taojiuzhen@gmail.com", now, func(acc *AccountQuota) {
		acc.GeminiWeekly = metricAt(0.753, realReset)
	}), "taojiuzhen@gmail.com")

	now = now.Add(33 * time.Minute) // 03:30
	for i := 0; i < 10; i++ {
		now = now.Add(30 * time.Second)
		a.Observe(makeMultiBucketQuota("acc-1", "taojiuzhen@gmail.com", now, func(acc *AccountQuota) {
			acc.GeminiWeekly = metricAt(1.00, fakeReset)
		}), "taojiuzhen@gmail.com")
	}
	// 03:35: upstream returns real replica (75.3% + realReset rolled back by 13.5h)
	for i := 0; i < 4; i++ {
		now = now.Add(30 * time.Second)
		a.Observe(makeMultiBucketQuota("acc-1", "taojiuzhen@gmail.com", now, func(acc *AccountQuota) {
			acc.GeminiWeekly = metricAt(0.753, realReset)
		}), "taojiuzhen@gmail.com")
	}
	if len(sent) != 0 {
		t.Fatalf("case 1 (75.3%%->100%%->75.3%% shard flap) must fire 0 alerts, got %+v", sent)
	}

	// Case 2: 74% (jump +26% >= 25% bonus threshold) -> 100% (fakeReset, cached 5m) -> 74% (realReset).
	// Pending bonus_reset MUST be cancelled on rollback and persisted disk baseline must stay at 74%.
	now = now.Add(10 * time.Minute)
	a.Observe(makeMultiBucketQuota("acc-1", "taojiuzhen@gmail.com", now, func(acc *AccountQuota) {
		acc.GeminiWeekly = metricAt(0.74, realReset)
	}), "taojiuzhen@gmail.com")
	for i := 0; i < 10; i++ { // 5m total (< 6m bonus confirmation window)
		now = now.Add(30 * time.Second)
		a.Observe(makeMultiBucketQuota("acc-1", "taojiuzhen@gmail.com", now, func(acc *AccountQuota) {
			acc.GeminiWeekly = metricAt(1.00, fakeReset)
		}), "taojiuzhen@gmail.com")
	}
	if gotBase := a.state[activeWeeklyBaselineStateKey]; gotBase.Fraction >= 0.90 {
		t.Fatalf("unconfirmed pending bonus spike must not overwrite persisted baseline: %+v", gotBase)
	}
	for i := 0; i < 4; i++ {
		now = now.Add(30 * time.Second)
		a.Observe(makeMultiBucketQuota("acc-1", "taojiuzhen@gmail.com", now, func(acc *AccountQuota) {
			acc.GeminiWeekly = metricAt(0.74, realReset)
		}), "taojiuzhen@gmail.com")
	}
	if len(sent) != 0 {
		t.Fatalf("case 2 (74%%->100%% 5m flap -> 74%%) must cancel pending bonus and fire 0 alerts, got %+v", sent)
	}

	// Case 3: In-place mid-cycle spike with IDENTICAL resetTime (76% -> 100% -> 76%) must NOT fire rapid drop.
	now = now.Add(20 * time.Minute)
	a.Observe(makeMultiBucketQuota("acc-1", "taojiuzhen@gmail.com", now, func(acc *AccountQuota) {
		acc.GeminiWeekly = metricAt(0.76, realReset)
	}), "taojiuzhen@gmail.com")
	now = now.Add(2 * time.Minute)
	a.Observe(makeMultiBucketQuota("acc-1", "taojiuzhen@gmail.com", now, func(acc *AccountQuota) {
		acc.GeminiWeekly = metricAt(1.00, realReset)
	}), "taojiuzhen@gmail.com")
	for i := 0; i < 4; i++ {
		now = now.Add(30 * time.Second)
		a.Observe(makeMultiBucketQuota("acc-1", "taojiuzhen@gmail.com", now, func(acc *AccountQuota) {
			acc.GeminiWeekly = metricAt(0.76, realReset)
		}), "taojiuzhen@gmail.com")
	}
	if len(sent) != 0 {
		t.Fatalf("case 3 (in-place 76%%->100%%->76%% spike) must not fire false rapid drop, got %+v", sent)
	}
}

func TestAlertDebounceEmptyResetAndCachedFallbackGuards(t *testing.T) {
	now := t0
	reset5h := t0.Add(4 * time.Hour)
	resetWeekly := t0.Add(5 * 24 * time.Hour)

	var sent []QuotaAlert
	a := newQuotaAlerter(QuotaAlertConfig{
		WarnFraction:     0.20,
		CriticalFraction: 0.05,
		Lang:             func() string { return "zh" },
		Now:              func() time.Time { return now },
		Notify:           func(al QuotaAlert) { sent = append(sent, al) },
	})

	// 1. Live baseline: weekly = 65%, 5h = 80%.
	a.Observe(makeMultiBucketQuota("acc-1", "u@example.com", now, func(acc *AccountQuota) {
		acc.Gemini5h = metricAt(0.80, reset5h)
		acc.GeminiWeekly = metricAt(0.65, resetWeekly)
	}), "u@example.com")

	// 2. Partial live failure: Cockpit stale cache (96% weekly) leaks with IsCachedFallback=true.
	// Must be completely ignored (no bonus_reset, no baseline overwrite, no rapid drop on recovery).
	for i := 0; i < 15; i++ { // even > 6m!
		now = now.Add(30 * time.Second)
		a.Observe(makeMultiBucketQuota("acc-1", "u@example.com", now, func(acc *AccountQuota) {
			acc.Gemini5h = metricAt(0.79, reset5h)
			stale := metricAt(0.96, resetWeekly)
			stale.IsCachedFallback = true
			acc.GeminiWeekly = stale
		}), "u@example.com")
	}
	for i := 0; i < 4; i++ {
		now = now.Add(30 * time.Second)
		a.Observe(makeMultiBucketQuota("acc-1", "u@example.com", now, func(acc *AccountQuota) {
			acc.Gemini5h = metricAt(0.78, reset5h)
			acc.GeminiWeekly = metricAt(0.65, resetWeekly)
		}), "u@example.com")
	}
	if len(sent) != 0 {
		t.Fatalf("IsCachedFallback stale metric must never trigger bonus_reset or rapid drop, got %+v", sent)
	}

	// 3. Malformed 0% reading with empty resetTime must be rejected across multiple samples.
	for i := 0; i < 4; i++ {
		now = now.Add(30 * time.Second)
		a.Observe(makeMultiBucketQuota("acc-1", "u@example.com", now, func(acc *AccountQuota) {
			acc.Gemini5h = &QuotaMetric{RemainingFraction: 0, RemainingPercent: 0, ResetTime: ""}
			acc.GeminiWeekly = metricAt(0.65, resetWeekly)
		}), "u@example.com")
	}
	if len(sent) != 0 {
		t.Fatalf("empty resetTime 0%% reading must be ignored, got %+v", sent)
	}

	// 4. Single-sample transient low-quota dip (15%) that recovers 30s later must NOT fire warn.
	now = now.Add(30 * time.Second)
	a.Observe(makeMultiBucketQuota("acc-1", "u@example.com", now, func(acc *AccountQuota) {
		acc.Gemini5h = metricAt(0.15, reset5h)
		acc.GeminiWeekly = metricAt(0.65, resetWeekly)
	}), "u@example.com")
	now = now.Add(30 * time.Second)
	a.Observe(makeMultiBucketQuota("acc-1", "u@example.com", now, func(acc *AccountQuota) {
		acc.Gemini5h = metricAt(0.75, reset5h)
		acc.GeminiWeekly = metricAt(0.65, resetWeekly)
	}), "u@example.com")
	if len(sent) != 0 {
		t.Fatalf("transient 1-sample low-quota dip must not fire, got %+v", sent)
	}

	// 5. Sustained low-quota (15% at 0s, 30s, 60s) must wait until 60s then fire once.
	now = now.Add(30 * time.Second)
	a.Observe(makeMultiBucketQuota("acc-1", "u@example.com", now, func(acc *AccountQuota) {
		acc.Gemini5h = metricAt(0.15, reset5h)
		acc.GeminiWeekly = metricAt(0.65, resetWeekly)
	}), "u@example.com")
	now = now.Add(30 * time.Second)
	a.Observe(makeMultiBucketQuota("acc-1", "u@example.com", now, func(acc *AccountQuota) {
		acc.Gemini5h = metricAt(0.15, reset5h)
		acc.GeminiWeekly = metricAt(0.65, resetWeekly)
	}), "u@example.com")
	if len(sent) != 0 {
		t.Fatalf("low-quota should not fire after only 30s, got %+v", sent)
	}
	now = now.Add(30 * time.Second)
	a.Observe(makeMultiBucketQuota("acc-1", "u@example.com", now, func(acc *AccountQuota) {
		acc.Gemini5h = metricAt(0.15, reset5h)
		acc.GeminiWeekly = metricAt(0.65, resetWeekly)
	}), "u@example.com")
	if len(sent) != 1 || sent[0].Level != "warn" {
		t.Fatalf("sustained 60s low-quota must fire warn, got %+v", sent)
	}

	// 6. Single-sample transient rapid-drop dip on weekly (65% -> 45% -> 65%) must NOT fire.
	now = now.Add(30 * time.Second)
	a.Observe(makeMultiBucketQuota("acc-1", "u@example.com", now, func(acc *AccountQuota) {
		acc.Gemini5h = metricAt(0.15, reset5h)
		acc.GeminiWeekly = metricAt(0.45, resetWeekly)
	}), "u@example.com")
	now = now.Add(30 * time.Second)
	a.Observe(makeMultiBucketQuota("acc-1", "u@example.com", now, func(acc *AccountQuota) {
		acc.Gemini5h = metricAt(0.15, reset5h)
		acc.GeminiWeekly = metricAt(0.65, resetWeekly)
	}), "u@example.com")
	if len(sent) != 1 {
		t.Fatalf("transient 1-sample rapid drop must not fire, got %+v", sent)
	}
}
