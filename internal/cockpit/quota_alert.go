package cockpit

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/i18n"
)

// 全池智能额度守护（当前账号：Gemini 5h / Gemini Weekly / Claude 5h / Claude Weekly / Gemini 4 Argon）。
//
// 口径：
//   - 低水位预警：两档阈值（默认 ≤20% 提醒、≤5% 紧急，可由 QUOTA_ALERT_*_PERCENT 覆盖）；
//     需同周期连续确认（默认 ≥2 次观测且跨度 ≥60s，拒绝空 resetTime 的异常低值），
//     每个「账号 × 额度池 × 重置周期」每档仅推一次并落盘；5h/Argon 池附带近 60 分钟耗尽 ETA（仅早于重置时显示），
//     周池仅显示剩余与重置时间；同轮多池同时跌破时合并为一条通知；
//   - 官方临时重置喜报（Bonus Reset）：仅按当前账号的 Gemini 周额度口径判断；明显早于原定重置时间（提前 ≥2h）
//     且大幅跃升（≥25%）并接近回满（≥95%）后进入跨缓存确认窗（默认 ≥6 分钟，跨越 language_server 约 5 分钟本地缓存，
//     防止上游副本闪切假 100% 误报），确认稳定（≥90% 且未回退旧重置时间）后推送；
//     最近一次周额度前值随当前账号落盘防重启丢失，切换账号时自动清零重锚绝不误报；
//   - 短时异常骤降（Rapid Anomaly）：仅在同一 resetTime 周期内检测 15 分钟内剧烈突降（周池 ≥15%、5h/Argon ≥45%），
//     同样需连续确认（≥2 次观测且跨度 ≥60s），同池 4h 冷却；若同轮已触发低水位告警或发生 resetTime 回退则不推；
//     空闲期掉额告警已移除，避免云端延迟结算与副本闪切造成夜间误打扰；
//   - 文案按网关原生语言（zh / zh-Hant / en / ja / tr / vi / ko / pt-BR / ru / es / de / fr / id / th / it / pl / ar / uk / he / ms）输出。

const (
	defaultWarnFraction     = 0.20
	defaultCriticalFraction = 0.05

	// 预测窗口与可信度门槛：样本太少、跨度太短或几乎没消耗时宁可不预测。
	predictWindow     = 60 * time.Minute
	predictMinSamples = 3
	predictMinSpan    = 15 * time.Minute
	predictMinDrop    = 0.005 // 窗口内至少掉了 0.5 个百分点

	// 官方提前回满（Bonus Reset）防误报门槛。
	bonusMinFinalFraction       = 0.95
	bonusConfirmMinFraction     = 0.90
	bonusJumpMinShort           = 0.30
	bonusJumpMinWeekly          = 0.25
	bonusEarlyMarginShort       = 20 * time.Minute
	bonusEarlyMarginWeekly      = 2 * time.Hour
	bonusMaxPrevAgeShort        = 24 * time.Hour
	bonusMaxPrevAgeWeekly       = 7 * 24 * time.Hour
	defaultBonusConfirmDuration = 6 * time.Minute

	// 异常骤降与低水位防毛刺确认门槛。
	anomalyRapidWindow          = 15 * time.Minute
	anomalyCooldown             = 4 * time.Hour
	rapidDropMinShort           = 0.45
	rapidDropMinWeekly          = 0.15
	defaultLowConfirmDuration   = 60 * time.Second
	defaultRapidConfirmDuration = 60 * time.Second
	resetRollbackTolerance      = 2 * time.Minute

	// 采样保留时长与默认轮询节奏。
	sampleRetention = 3 * time.Hour
	alertPollEvery  = 30 * time.Second

	// 当前账号 Gemini 周额度前值基准落盘键（防网关重启丢失前值，切号立即替换清零）。
	activeWeeklyBaselineStateKey   = "__baseline__|gemini_weekly"
	baselinePersistMinFractionDiff = 0.005
	baselinePersistRefreshInterval = 5 * time.Minute
)

// QuotaAlert is one notification to deliver.
type QuotaAlert struct {
	Level    string // "warn" | "critical" | "bonus_reset" | "anomaly"
	Title    string
	Body     string
	StateKey string                                 // 唯一去重键，通知端可据此再去重
	Localize func(lang string) (title, body string) // 可选按目标设备语言重算文案
}

// QuotaAlertConfig configures the alerter.
type QuotaAlertConfig struct {
	WarnFraction      float64
	CriticalFraction  float64
	DisableBonusReset bool
	DisableAnomaly    bool
	// BonusConfirmDuration is how long an early Gemini Weekly refill must remain confirmed
	// across language_server's ~5m cache TTL before firing (0 = default 6m, <0 = immediate).
	BonusConfirmDuration time.Duration
	// LowConfirmDuration is the minimum span (>=2 consecutive readings) before firing a
	// low-quota warn/critical alert (0 = default 60s, <0 = immediate).
	LowConfirmDuration time.Duration
	// RapidConfirmDuration is the minimum span (>=2 consecutive readings) before firing a
	// rapid-drop anomaly alert (0 = default 60s, <0 = immediate).
	RapidConfirmDuration time.Duration
	// StatePath persists alert dedup state across gateway restarts ("" = memory only).
	StatePath string
	// LiveEmail returns the account the running language_server is really using ("" = trust Cockpit's current account).
	LiveEmail func() string
	// FetchQuota optionally provides quota snapshots directly (e.g. live language_server + Cockpit overlay),
	// enabling alerts even when Cockpit Tools is not installed.
	FetchQuota func() (*CockpitQuotaResponse, string, error)
	// Lang optionally overrides the active UI language ("zh", "zh-Hant", "en", "ja", "tr", "vi", "ko", "pt-BR", "ru", "es", "de", "fr", "id", "th", "it", "pl", "ar", "uk", "he", "ms"); defaults to i18n.GetLang.
	Lang         func() string
	PollInterval time.Duration
	Notify       func(QuotaAlert)
	OnSnapshot   func(q *CockpitQuotaResponse, liveEmail string)
	Now          func() time.Time
}

// QuotaAlertConfigFromEnv reads QUOTA_ALERT_WARN_PERCENT / QUOTA_ALERT_CRITICAL_PERCENT /
// QUOTA_ALERT_BONUS_RESET_ENABLED / QUOTA_ALERT_ANOMALY_ENABLED.
// Invalid or inconsistent values fall back to the defaults (20% / 5%, bonus reset & anomaly enabled).
func QuotaAlertConfigFromEnv() QuotaAlertConfig {
	cfg := QuotaAlertConfig{
		WarnFraction:      defaultWarnFraction,
		CriticalFraction:  defaultCriticalFraction,
		DisableBonusReset: envBoolDisabled("QUOTA_ALERT_BONUS_RESET_ENABLED"),
		DisableAnomaly:    envBoolDisabled("QUOTA_ALERT_ANOMALY_ENABLED"),
	}
	w, wOK := envPercent("QUOTA_ALERT_WARN_PERCENT")
	c, cOK := envPercent("QUOTA_ALERT_CRITICAL_PERCENT")
	switch {
	case wOK && cOK && w > c:
		cfg.WarnFraction, cfg.CriticalFraction = w, c
	case wOK && !cOK && w > cfg.CriticalFraction:
		cfg.WarnFraction = w
	case cOK && !wOK && c < cfg.WarnFraction:
		cfg.CriticalFraction = c
	case wOK || cOK:
		slog.Warn("[QuotaAlert] 阈值环境变量无效（需 0 < 紧急 < 提醒 < 100），使用默认 20% / 5%")
	}
	return cfg
}

func envPercent(name string) (float64, bool) {
	raw := strings.TrimSpace(os.Getenv(name))
	if raw == "" {
		return 0, false
	}
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil || v <= 0 || v >= 100 {
		return 0, false
	}
	return v / 100, true
}

func envBoolDisabled(name string) bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv(name)))
	return v == "0" || v == "false" || v == "no" || v == "off"
}

type bucketSpec struct {
	id           string
	isWeekly     bool
	predictETA   bool
	earlyMargin  time.Duration
	bonusJumpMin float64
	maxPrevAge   time.Duration
	rapidDropMin float64
	get          func(*AccountQuota) *QuotaMetric
	label        func(lang string) string
}

var monitoredBuckets = []bucketSpec{
	{
		id:           "gemini_5h",
		isWeekly:     false,
		predictETA:   true,
		earlyMargin:  bonusEarlyMarginShort,
		bonusJumpMin: bonusJumpMinShort,
		maxPrevAge:   bonusMaxPrevAgeShort,
		rapidDropMin: rapidDropMinShort,
		get:          func(a *AccountQuota) *QuotaMetric { return a.Gemini5h },
		label:        func(lang string) string { return "Gemini 5h" },
	},
	{
		id:           "gemini_weekly",
		isWeekly:     true,
		predictETA:   false,
		earlyMargin:  bonusEarlyMarginWeekly,
		bonusJumpMin: bonusJumpMinWeekly,
		maxPrevAge:   bonusMaxPrevAgeWeekly,
		rapidDropMin: rapidDropMinWeekly,
		get:          func(a *AccountQuota) *QuotaMetric { return a.GeminiWeekly },
		label: func(lang string) string {
			return i18n.T20For(lang, "Gemini 周额度", "Gemini 週額度", "Gemini Weekly", "Gemini 週間", "Gemini Haftalık", "Gemini hàng tuần", "Gemini 주간", "Gemini Semanal", "Gemini (неделя)", "Gemini semanal", "Gemini wöchentlich", "Gemini hebdomadaire", "Gemini Mingguan", "Gemini รายสัปดาห์", "Gemini settimanale", "Gemini (tydzień)", "Gemini الأسبوعي", "Gemini (тиждень)", "Gemini שבועי", "Gemini Mingguan")
		},
	},
	{
		id:           "claude_5h",
		isWeekly:     false,
		predictETA:   true,
		earlyMargin:  bonusEarlyMarginShort,
		bonusJumpMin: bonusJumpMinShort,
		maxPrevAge:   bonusMaxPrevAgeShort,
		rapidDropMin: rapidDropMinShort,
		get:          func(a *AccountQuota) *QuotaMetric { return a.Claude5h },
		label:        func(lang string) string { return "Claude 5h" },
	},
	{
		id:           "claude_weekly",
		isWeekly:     true,
		predictETA:   false,
		earlyMargin:  bonusEarlyMarginWeekly,
		bonusJumpMin: bonusJumpMinWeekly,
		maxPrevAge:   bonusMaxPrevAgeWeekly,
		rapidDropMin: rapidDropMinWeekly,
		get:          func(a *AccountQuota) *QuotaMetric { return a.ClaudeWeekly },
		label: func(lang string) string {
			return i18n.T20For(lang, "Claude 周额度", "Claude 週額度", "Claude Weekly", "Claude 週間", "Claude Haftalık", "Claude hàng tuần", "Claude 주간", "Claude Semanal", "Claude (неделя)", "Claude semanal", "Claude wöchentlich", "Claude hebdomadaire", "Claude Mingguan", "Claude รายสัปดาห์", "Claude settimanale", "Claude (tydzień)", "Claude الأسبوعي", "Claude (тиждень)", "Claude שבועי", "Claude Mingguan")
		},
	},
	{
		id:           "gemini_4_argon",
		isWeekly:     false,
		predictETA:   true,
		earlyMargin:  bonusEarlyMarginShort,
		bonusJumpMin: bonusJumpMinShort,
		maxPrevAge:   bonusMaxPrevAgeShort,
		rapidDropMin: rapidDropMinShort,
		get:          func(a *AccountQuota) *QuotaMetric { return a.Gemini4Argon },
		label:        func(lang string) string { return "Gemini 4 Argon" },
	},
}

type quotaSample struct {
	at       time.Time // when Cockpit/Live captured this reading
	fraction float64
}

type pendingBonusReset struct {
	bonusKey    string
	anchorFrac  float64
	anchorReset time.Time
	anchorRaw   string
	candReset   time.Time
	candRaw     string
	peakFrac    float64
	firstSeenAt time.Time
}

type pendingLowQuota struct {
	level       string // "warn" | "critical"
	cycleKey    string
	firstSeenAt time.Time
	samples     int
}

type pendingRapidDrop struct {
	cycleKey    string
	fromFrac    float64
	fromAt      time.Time
	firstSeenAt time.Time
	samples     int
}

type bucketTracker struct {
	samples      []quotaSample
	sampleKey    string // cycleKey the samples belong to
	hasPrev      bool
	prevFrac     float64
	prevReset    time.Time
	prevRaw      string
	prevAt       time.Time
	pendingBonus *pendingBonusReset
	pendingLow   *pendingLowQuota
	pendingRapid *pendingRapidDrop
}

type alertState struct {
	Level     string  `json:"level"`                // "warn" | "critical" | "bonus_reset" | "anomaly" | "baseline"
	ResetTime string  `json:"reset_time,omitempty"` // RFC3339 for pruning & persisted baseline prevReset
	FiredAt   int64   `json:"fired_at,omitempty"`   // unix seconds for cooldown, pruning & baseline prevAt
	Account   string  `json:"account,omitempty"`    // normalized account identity for baseline ownership
	Fraction  float64 `json:"fraction,omitempty"`   // last observed remaining fraction (0..1) for baseline
	UpdatedMs int64   `json:"updated_ms,omitempty"` // exact capture timestamp (unix ms) for baseline monotonic guard
}

func clampUnitFraction(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

type quotaAlerter struct {
	cfg QuotaAlertConfig

	mu          sync.Mutex
	buckets     map[string]*bucketTracker
	lastSeenAt  int64  // last metric UpdatedAt processed (unix ms)
	lastAccount string // normalized account identity (email or ID)
	state       map[string]alertState
	saveSeq     uint64

	saveMu   sync.Mutex
	savedSeq uint64
}

func newQuotaAlerter(cfg QuotaAlertConfig) *quotaAlerter {
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Lang == nil {
		cfg.Lang = i18n.GetLang
	}
	if cfg.WarnFraction <= 0 || cfg.CriticalFraction <= 0 || cfg.CriticalFraction >= cfg.WarnFraction {
		cfg.WarnFraction, cfg.CriticalFraction = defaultWarnFraction, defaultCriticalFraction
	}
	a := &quotaAlerter{
		cfg:     cfg,
		buckets: make(map[string]*bucketTracker),
		state:   map[string]alertState{},
	}
	a.loadState()
	return a
}

func (a *quotaAlerter) loadState() {
	if a.cfg.StatePath == "" {
		return
	}
	data, err := os.ReadFile(a.cfg.StatePath)
	if err != nil {
		return
	}
	var st map[string]alertState
	if json.Unmarshal(data, &st) == nil && st != nil {
		a.state = st
	}
	if base, ok := a.state[activeWeeklyBaselineStateKey]; ok && base.Level == "baseline" {
		acct := strings.TrimSpace(base.Account)
		var prevAt time.Time
		if base.UpdatedMs > 0 {
			prevAt = time.UnixMilli(base.UpdatedMs)
		} else if base.FiredAt > 0 {
			prevAt = time.Unix(base.FiredAt, 0)
		}
		if acct != "" && !prevAt.IsZero() {
			tr := &bucketTracker{
				hasPrev:  true,
				prevFrac: clampUnitFraction(base.Fraction),
				prevRaw:  base.ResetTime,
				prevAt:   prevAt,
			}
			if t, err := time.Parse(time.RFC3339, base.ResetTime); err == nil {
				tr.prevReset = t
			}
			a.lastAccount = acct
			if base.UpdatedMs > 0 {
				a.lastSeenAt = base.UpdatedMs
			}
			a.buckets["gemini_weekly"] = tr
		}
	}
}

func (a *quotaAlerter) bonusConfirmDuration() time.Duration {
	if a.cfg.BonusConfirmDuration < 0 {
		return 0
	}
	if a.cfg.BonusConfirmDuration > 0 {
		return a.cfg.BonusConfirmDuration
	}
	return defaultBonusConfirmDuration
}

func (a *quotaAlerter) lowConfirmDuration() time.Duration {
	if a.cfg.LowConfirmDuration < 0 {
		return 0
	}
	if a.cfg.LowConfirmDuration > 0 {
		return a.cfg.LowConfirmDuration
	}
	return defaultLowConfirmDuration
}

func (a *quotaAlerter) rapidConfirmDuration() time.Duration {
	if a.cfg.RapidConfirmDuration < 0 {
		return 0
	}
	if a.cfg.RapidConfirmDuration > 0 {
		return a.cfg.RapidConfirmDuration
	}
	return defaultRapidConfirmDuration
}

// prepareStateSaveLocked prunes expired alert entries and serializes a.state under a.mu,
// returning the encoded bytes and monotonic sequence number for lock-free disk persistence.
func (a *quotaAlerter) prepareStateSaveLocked() ([]byte, uint64) {
	if a.cfg.StatePath == "" {
		return nil, 0
	}
	// 清理早已过期的周期与冷却记录，文件不会无限增长
	now := a.cfg.Now()
	cutoff := now.Add(-48 * time.Hour)
	baselineCutoff := now.Add(-bonusMaxPrevAgeWeekly)
	for k, v := range a.state {
		if k == activeWeeklyBaselineStateKey || v.Level == "baseline" {
			if v.FiredAt > 0 && time.Unix(v.FiredAt, 0).Before(baselineCutoff) {
				delete(a.state, k)
			}
			continue
		}
		if v.Level == "anomaly" {
			if v.FiredAt > 0 && time.Unix(v.FiredAt, 0).Before(cutoff) {
				delete(a.state, k)
			}
			continue
		}
		if t, err := time.Parse(time.RFC3339, v.ResetTime); err == nil {
			if t.Before(cutoff) {
				delete(a.state, k)
			}
			continue
		}
		if v.FiredAt > 0 && time.Unix(v.FiredAt, 0).Before(cutoff) {
			delete(a.state, k)
		}
	}
	data, err := json.Marshal(a.state)
	if err != nil {
		return nil, 0
	}
	a.saveSeq++
	return data, a.saveSeq
}

func (a *quotaAlerter) persistStateBytes(data []byte, seq uint64) {
	if a.cfg.StatePath == "" || len(data) == 0 {
		return
	}
	a.saveMu.Lock()
	defer a.saveMu.Unlock()
	if seq > 0 && seq <= a.savedSeq {
		return
	}
	if err := writeFileAtomic0600(a.cfg.StatePath, data); err == nil && seq > a.savedSeq {
		a.savedSeq = seq
	}
}

// pickMonitoredAccount returns the account to watch: the one the running language_server uses when known,
// otherwise Cockpit's current account. When liveEmail is known but absent from the snapshot, returns nil
// instead of falling back to a mismatched account.
func pickMonitoredAccount(q *CockpitQuotaResponse, liveEmail string) *AccountQuota {
	if q == nil {
		return nil
	}
	if live := strings.ToLower(strings.TrimSpace(liveEmail)); live != "" {
		for i := range q.Accounts {
			if strings.ToLower(q.Accounts[i].Email) == live {
				return &q.Accounts[i]
			}
		}
		if q.CurrentAccount != nil && strings.ToLower(q.CurrentAccount.Email) == live {
			return q.CurrentAccount
		}
		return nil
	}
	return q.CurrentAccount
}

func accountIdentity(acc *AccountQuota) string {
	if acc == nil {
		return ""
	}
	if email := strings.ToLower(strings.TrimSpace(acc.Email)); email != "" {
		return email
	}
	return strings.TrimSpace(acc.ID)
}

func bucketCycleKey(accID string, spec bucketSpec, resetRaw string) string {
	// Keep legacy key format for gemini_5h so existing quota_alert_state.json files stay 100% compatible.
	if spec.id == "gemini_5h" {
		return accID + "|" + resetRaw
	}
	return accID + "|" + spec.id + "|" + resetRaw
}

type lowQuotaHit struct {
	spec     bucketSpec
	metric   *QuotaMetric
	level    string
	cycleKey string
	reset    time.Time
	eta      time.Time
	hasEta   bool
}

type bonusResetHit struct {
	spec      bucketSpec
	bonusKey  string
	prevFrac  float64
	curFrac   float64
	prevReset time.Time
	prevRaw   string
}

type anomalyHit struct {
	spec       bucketSpec
	kind       string // "rapid"
	anomalyKey string
	fromFrac   float64
	toFrac     float64
	span       time.Duration
	resetRaw   string
}

// Observe records the newest reading across all quota buckets and pushes alerts when warranted.
// liveEmail is the account the running language_server uses ("" when unknown).
func (a *quotaAlerter) Observe(q *CockpitQuotaResponse, liveEmail string) {
	acc := pickMonitoredAccount(q, liveEmail)
	if acc == nil {
		return
	}
	now := a.cfg.Now()
	capturedAt := now
	capturedMs := int64(0)
	if acc.UpdatedAt > 0 {
		capturedAt = parseCacheUpdatedAt(acc.UpdatedAt)
		capturedMs = capturedAt.UnixMilli()
	}
	accIdent := accountIdentity(acc)
	if accIdent == "" {
		return
	}
	lang := i18n.NormalizeLang(a.cfg.Lang())
	if lang == "" {
		lang = i18n.LangEn
	}

	a.mu.Lock()

	// 同一账号且快照未更新或时间戳倒退（如过期缓存 / 并发乱序到达）时跳过，避免重复入样或覆写前值
	if accIdent == a.lastAccount && capturedMs > 0 && a.lastSeenAt > 0 && capturedMs <= a.lastSeenAt {
		a.mu.Unlock()
		return
	}
	stateDirty := false
	// 切换账号时重置内存态采样、前值与已落盘的周额度前值基准，彻底杜绝跨账号误报
	if a.lastAccount != "" && accIdent != a.lastAccount {
		a.buckets = make(map[string]*bucketTracker)
		a.lastSeenAt = 0
		if _, hasBase := a.state[activeWeeklyBaselineStateKey]; hasBase {
			delete(a.state, activeWeeklyBaselineStateKey)
			stateDirty = true
		}
	}
	a.lastAccount = accIdent
	if capturedMs > 0 {
		a.lastSeenAt = capturedMs
	}

	var lowHits []lowQuotaHit
	var bonusHits []bonusResetHit
	var rapidHits []anomalyHit
	maskedEmail := maskEmailForAlert(acc.Email)

	for _, spec := range monitoredBuckets {
		m := spec.get(acc)
		if m == nil || m.IsPlaceholder || m.IsCachedFallback {
			continue
		}
		// Upstream folded the standalone Argon bucket into the main Gemini pool.
		// Defensively suppress gemini_4_argon whenever it mirrors gemini_5h or gemini_weekly
		// so low-quota, bonus-reset, and anomaly alerts never duplicate or pollute pushes.
		if spec.id == "gemini_4_argon" &&
			(isQuotaMetricMirrored(m, acc.Gemini5h) || isQuotaMetricMirrored(m, acc.GeminiWeekly)) {
			delete(a.buckets, spec.id)
			continue
		}
		frac := effectiveQuotaFraction(m)
		resetRaw := strings.TrimSpace(m.ResetTime)
		var reset time.Time
		if t, err := time.Parse(time.RFC3339, resetRaw); err == nil {
			reset = t
		}
		cycleKey := bucketCycleKey(acc.ID, spec, resetRaw)

		tr := a.buckets[spec.id]
		if tr == nil {
			tr = &bucketTracker{}
			a.buckets[spec.id] = tr
		}

		// 0. 上游副本闪切回滚识别：resetTime 显著倒退（例如 12-09 03:30 退回 12-08 14:05）
		// 在真实消费中不可能发生，直接清空该池待确认异常状态并记录审计日志。
		rolledBackReset := tr.hasPrev && !tr.prevReset.IsZero() && !reset.IsZero() &&
			reset.Before(tr.prevReset.Add(-resetRollbackTolerance))
		if rolledBackReset {
			slog.Info("[QuotaAlert] 检测到上游重置时间回退（疑似副本闪切回滚），跳过本轮异常判定",
				"account", maskedEmail,
				"bucket", spec.id,
				"prev_pct", pctInt(tr.prevFrac),
				"cur_pct", pctInt(frac),
				"prev_reset", tr.prevRaw,
				"cur_reset", resetRaw,
			)
			tr.pendingRapid = nil
			tr.pendingLow = nil
		}

		// 1. 官方提前回满（Bonus Reset）检测：仅按当前账号 Gemini 周额度口径判断，必须在更新 prev 之前比对；
		//    默认跨 language_server ~5 分钟本地缓存（≥6 分钟）二次确认，彻底过滤瞬态假 100% 副本闪切。
		bonusTriggeredThisTick := false
		if spec.id == "gemini_weekly" {
			if tr.pendingBonus != nil {
				pb := tr.pendingBonus
				pbRolledBack := (!pb.candReset.IsZero() && !reset.IsZero() && reset.Before(pb.candReset.Add(-resetRollbackTolerance))) ||
					(pb.anchorRaw != "" && pb.candRaw != pb.anchorRaw && resetRaw == pb.anchorRaw)
				pbDropped := frac < bonusConfirmMinFraction || (frac-pb.anchorFrac) < spec.bonusJumpMin*0.8
				if a.cfg.DisableBonusReset || pbRolledBack || pbDropped {
					slog.Info("[QuotaAlert] 拦截疑似上游副本闪切，取消提前回满待确认",
						"account", maskedEmail,
						"bucket", spec.id,
						"anchor_pct", pctInt(pb.anchorFrac),
						"peak_pct", pctInt(pb.peakFrac),
						"cur_pct", pctInt(frac),
						"cand_reset", pb.candRaw,
						"cur_reset", resetRaw,
						"elapsed", capturedAt.Sub(pb.firstSeenAt).Round(time.Second).String(),
					)
					tr.pendingBonus = nil
				} else {
					if frac > pb.peakFrac {
						pb.peakFrac = frac
					}
					if capturedAt.Sub(pb.firstSeenAt) >= a.bonusConfirmDuration() {
						if a.state[pb.bonusKey].Level == "" {
							bonusHits = append(bonusHits, bonusResetHit{
								spec:      spec,
								bonusKey:  pb.bonusKey,
								prevFrac:  pb.anchorFrac,
								curFrac:   pb.peakFrac,
								prevReset: pb.anchorReset,
								prevRaw:   pb.anchorRaw,
							})
							bonusTriggeredThisTick = true
							slog.Info("[QuotaAlert] 确认官方提前回满",
								"account", maskedEmail,
								"bucket", spec.id,
								"from_pct", pctInt(pb.anchorFrac),
								"to_pct", pctInt(pb.peakFrac),
								"prev_reset", pb.anchorRaw,
								"cur_reset", resetRaw,
								"confirmed_after", capturedAt.Sub(pb.firstSeenAt).Round(time.Second).String(),
							)
						}
						tr.pendingBonus = nil
					}
				}
			} else if !a.cfg.DisableBonusReset && tr.hasPrev {
				jump := frac - tr.prevFrac
				prevAge := capturedAt.Sub(tr.prevAt)
				if jump >= spec.bonusJumpMin &&
					frac >= bonusMinFinalFraction &&
					!tr.prevReset.IsZero() &&
					now.Before(tr.prevReset.Add(-spec.earlyMargin)) &&
					prevAge >= 0 && prevAge <= spec.maxPrevAge {
					bonusKey := acc.ID + "|bonus|" + spec.id + "|" + tr.prevRaw
					if a.state[bonusKey].Level == "" {
						confirmDur := a.bonusConfirmDuration()
						if confirmDur <= 0 {
							bonusHits = append(bonusHits, bonusResetHit{
								spec:      spec,
								bonusKey:  bonusKey,
								prevFrac:  tr.prevFrac,
								curFrac:   frac,
								prevReset: tr.prevReset,
								prevRaw:   tr.prevRaw,
							})
							bonusTriggeredThisTick = true
							slog.Info("[QuotaAlert] 触发官方提前回满",
								"account", maskedEmail,
								"bucket", spec.id,
								"from_pct", pctInt(tr.prevFrac),
								"to_pct", pctInt(frac),
								"prev_reset", tr.prevRaw,
								"cur_reset", resetRaw,
							)
						} else {
							tr.pendingBonus = &pendingBonusReset{
								bonusKey:    bonusKey,
								anchorFrac:  tr.prevFrac,
								anchorReset: tr.prevReset,
								anchorRaw:   tr.prevRaw,
								candReset:   reset,
								candRaw:     resetRaw,
								peakFrac:    frac,
								firstSeenAt: capturedAt,
							}
							slog.Info("[QuotaAlert] 检测到疑似提前回满，进入跨缓存确认窗口",
								"account", maskedEmail,
								"bucket", spec.id,
								"from_pct", pctInt(tr.prevFrac),
								"to_pct", pctInt(frac),
								"prev_reset", tr.prevRaw,
								"cur_reset", resetRaw,
								"confirm_window", confirmDur.String(),
							)
						}
					}
				}
			}
		}

		// 2. 更新本周期采样窗口（未确认的提前回满尖峰不入样，避免原地毛刺回落后反向触发短时骤降；
		//    确认回满时清空旧采样并重新布防低水位告警以兼容 resetTime 不变的原地回满）
		if bonusTriggeredThisTick {
			tr.samples = nil
			tr.sampleKey = cycleKey
			tr.pendingLow = nil
			tr.pendingRapid = nil
			delete(a.state, cycleKey)
		}
		if tr.pendingBonus == nil {
			if tr.sampleKey != cycleKey {
				tr.samples, tr.sampleKey = nil, cycleKey
				tr.pendingLow = nil
				tr.pendingRapid = nil
			}
			tr.samples = append(tr.samples, quotaSample{at: capturedAt, fraction: frac})
			cutoff := now.Add(-sampleRetention)
			kept := tr.samples[:0]
			for _, s := range tr.samples {
				if s.at.After(cutoff) {
					kept = append(kept, s)
				}
			}
			tr.samples = kept
		}

		// 3. 低水位阈值预警（每周期每档仅推一次，需连续确认且拒绝空 resetTime 的异常低值）
		lowTriggeredThisTick := false
		level := ""
		switch {
		case frac <= a.cfg.CriticalFraction:
			level = "critical"
		case frac <= a.cfg.WarnFraction:
			level = "warn"
		}
		if level != "" && resetRaw == "" {
			slog.Info("[QuotaAlert] 忽略缺少 resetTime 的异常低水位读数",
				"account", maskedEmail,
				"bucket", spec.id,
				"level", level,
				"pct", pctInt(frac),
			)
			level = ""
			tr.pendingLow = nil
		}
		if level == "" {
			tr.pendingLow = nil
		} else {
			fired := a.state[cycleKey].Level
			if fired != "critical" && fired != level {
				confirmDur := a.lowConfirmDuration()
				confirmed := false
				if confirmDur <= 0 {
					confirmed = true
					tr.pendingLow = nil
				} else if !rolledBackReset {
					if tr.pendingLow != nil && tr.pendingLow.cycleKey == cycleKey && tr.pendingLow.level == level {
						tr.pendingLow.samples++
						if tr.pendingLow.samples >= 2 && capturedAt.Sub(tr.pendingLow.firstSeenAt) >= confirmDur {
							confirmed = true
							tr.pendingLow = nil
						}
					} else {
						tr.pendingLow = &pendingLowQuota{
							level:       level,
							cycleKey:    cycleKey,
							firstSeenAt: capturedAt,
							samples:     1,
						}
					}
				}
				if confirmed {
					var eta time.Time
					var hasEta bool
					if spec.predictETA {
						eta, hasEta = predictExhaustion(tr.samples, now, reset)
					}
					lowHits = append(lowHits, lowQuotaHit{
						spec:     spec,
						metric:   m,
						level:    level,
						cycleKey: cycleKey,
						reset:    reset,
						eta:      eta,
						hasEta:   hasEta,
					})
					lowTriggeredThisTick = true
					slog.Info("[QuotaAlert] 触发低水位预警",
						"account", maskedEmail,
						"bucket", spec.id,
						"level", level,
						"pct", pctInt(frac),
						"reset", resetRaw,
						"has_eta", hasEta,
					)
				}
			} else {
				tr.pendingLow = nil
			}
		}

		// 4. 短时异常骤降检测（仅限同 resetTime 周期内、非回滚、需连续确认；同池本轮已触发低水位时不重复叠加）
		if !a.cfg.DisableAnomaly && tr.hasPrev && tr.pendingBonus == nil && !lowTriggeredThisTick && !rolledBackReset && resetRaw != "" && tr.prevRaw == resetRaw {
			peak, ok := recentCyclePeak(tr.samples, capturedAt, anomalyRapidWindow)
			confirmDur := a.rapidConfirmDuration()
			if (!ok || peak.fraction-frac < spec.rapidDropMin) &&
				tr.pendingRapid != nil && tr.pendingRapid.cycleKey == cycleKey &&
				tr.pendingRapid.fromFrac-frac >= spec.rapidDropMin &&
				capturedAt.Sub(tr.pendingRapid.fromAt) <= anomalyRapidWindow+confirmDur {
				peak = quotaSample{at: tr.pendingRapid.fromAt, fraction: tr.pendingRapid.fromFrac}
				ok = true
			}
			if ok && peak.fraction-frac >= spec.rapidDropMin {
				anomalyKey := acc.ID + "|anomaly|rapid|" + spec.id
				if !a.inCooldown(anomalyKey, now, anomalyCooldown) {
					confirmed := false
					var hitFromFrac float64
					var hitSpan time.Duration
					if confirmDur <= 0 {
						confirmed = true
						hitFromFrac = peak.fraction
						hitSpan = capturedAt.Sub(peak.at)
						tr.pendingRapid = nil
					} else if tr.pendingRapid != nil && tr.pendingRapid.cycleKey == cycleKey {
						tr.pendingRapid.samples++
						if peak.fraction > tr.pendingRapid.fromFrac {
							tr.pendingRapid.fromFrac = peak.fraction
							tr.pendingRapid.fromAt = peak.at
						}
						if tr.pendingRapid.samples >= 2 && capturedAt.Sub(tr.pendingRapid.firstSeenAt) >= confirmDur {
							confirmed = true
							hitFromFrac = tr.pendingRapid.fromFrac
							hitSpan = capturedAt.Sub(tr.pendingRapid.fromAt)
							tr.pendingRapid = nil
						}
					} else {
						tr.pendingRapid = &pendingRapidDrop{
							cycleKey:    cycleKey,
							fromFrac:    peak.fraction,
							fromAt:      peak.at,
							firstSeenAt: capturedAt,
							samples:     1,
						}
					}
					if confirmed {
						rapidHits = append(rapidHits, anomalyHit{
							spec:       spec,
							kind:       "rapid",
							anomalyKey: anomalyKey,
							fromFrac:   hitFromFrac,
							toFrac:     frac,
							span:       hitSpan,
							resetRaw:   resetRaw,
						})
						slog.Info("[QuotaAlert] 触发短时骤降预警",
							"account", maskedEmail,
							"bucket", spec.id,
							"from_pct", pctInt(hitFromFrac),
							"to_pct", pctInt(frac),
							"span", hitSpan.Round(time.Second).String(),
							"reset", resetRaw,
						)
					}
				} else {
					tr.pendingRapid = nil
				}
			} else {
				tr.pendingRapid = nil
			}
		} else if tr.pendingBonus == nil {
			tr.pendingRapid = nil
		}

		// 5. 更新前值快照与周额度基线（未确认的提前回满待确认期间保持旧锚点，防止毛刺污染内存与磁盘基线）
		if tr.pendingBonus == nil {
			tr.hasPrev = true
			tr.prevFrac = frac
			tr.prevReset = reset
			tr.prevRaw = resetRaw
			tr.prevAt = capturedAt

			// 持久化当前账号的 Gemini 周额度前值基准：防网关重启丢失前值，且切号/周期变化/显著消耗时立刻落盘
			if spec.id == "gemini_weekly" {
				prevBase, hasBase := a.state[activeWeeklyBaselineStateKey]
				needSave := !hasBase ||
					prevBase.Level != "baseline" ||
					prevBase.Account != accIdent ||
					prevBase.ResetTime != resetRaw ||
					math.Abs(prevBase.Fraction-frac) >= baselinePersistMinFractionDiff ||
					(capturedAt.Unix()-prevBase.FiredAt) >= int64(baselinePersistRefreshInterval.Seconds())
				if needSave {
					a.state[activeWeeklyBaselineStateKey] = alertState{
						Level:     "baseline",
						Account:   accIdent,
						Fraction:  frac,
						ResetTime: resetRaw,
						FiredAt:   capturedAt.Unix(),
						UpdatedMs: capturedMs,
					}
					stateDirty = true
				}
			}
		}
	}

	var toSend []QuotaAlert

	// 组装低水位推送（多池同轮触发时自动聚合为 1 条）
	if len(lowHits) > 0 {
		for _, h := range lowHits {
			a.state[h.cycleKey] = alertState{
				Level:     h.level,
				ResetTime: strings.TrimSpace(h.metric.ResetTime),
				FiredAt:   now.Unix(),
			}
		}
		stateDirty = true
		hitsCopy := append([]lowQuotaHit(nil), lowHits...)
		alert := buildLowQuotaAlert(lang, acc, hitsCopy, now)
		alert.Localize = func(targetLang string) (string, string) {
			loc := buildLowQuotaAlert(i18n.ResolveLang(targetLang), acc, hitsCopy, now)
			return loc.Title, loc.Body
		}
		toSend = append(toSend, alert)
	}

	// 组装官方提前回满喜报（多池同轮回满强制聚合为 1 条）
	if len(bonusHits) > 0 {
		for _, h := range bonusHits {
			a.state[h.bonusKey] = alertState{
				Level:     "bonus_reset",
				ResetTime: h.prevRaw,
				FiredAt:   now.Unix(),
			}
		}
		stateDirty = true
		hitsCopy := append([]bonusResetHit(nil), bonusHits...)
		alert := buildBonusResetAlert(lang, acc, hitsCopy, now)
		alert.Localize = func(targetLang string) (string, string) {
			loc := buildBonusResetAlert(i18n.ResolveLang(targetLang), acc, hitsCopy, now)
			return loc.Title, loc.Body
		}
		toSend = append(toSend, alert)
	}

	// 组装短时异常骤降告警（同轮多池聚合为 1 条）
	if len(rapidHits) > 0 {
		for _, h := range rapidHits {
			a.state[h.anomalyKey] = alertState{
				Level:     "anomaly",
				ResetTime: h.resetRaw,
				FiredAt:   now.Unix(),
			}
		}
		stateDirty = true
		hitsCopy := append([]anomalyHit(nil), rapidHits...)
		alert := buildAnomalyAlert(lang, acc, hitsCopy, now)
		alert.Localize = func(targetLang string) (string, string) {
			loc := buildAnomalyAlert(i18n.ResolveLang(targetLang), acc, hitsCopy, now)
			return loc.Title, loc.Body
		}
		toSend = append(toSend, alert)
	}

	var (
		stateBytes []byte
		stateSeq   uint64
	)
	if stateDirty {
		stateBytes, stateSeq = a.prepareStateSaveLocked()
	}
	notifyFn := a.cfg.Notify
	a.mu.Unlock()

	if len(stateBytes) > 0 {
		a.persistStateBytes(stateBytes, stateSeq)
	}

	if notifyFn != nil {
		for _, alert := range toSend {
			notifyFn(alert)
		}
	}
}

func (a *quotaAlerter) inCooldown(key string, now time.Time, cooldown time.Duration) bool {
	st, ok := a.state[key]
	if !ok || st.FiredAt <= 0 {
		return false
	}
	return now.Sub(time.Unix(st.FiredAt, 0)) < cooldown
}

func recentCyclePeak(samples []quotaSample, capturedAt time.Time, window time.Duration) (quotaSample, bool) {
	if len(samples) < 2 {
		return quotaSample{}, false
	}
	cutoff := capturedAt.Add(-window)
	var peak quotaSample
	var runningMin float64
	found := false
	hasMin := false
	// Exclude the last sample (which is the current reading itself).
	// Ignore unexplained same-cycle upward spikes (>=5% above an earlier sample in the window)
	// so a transient mid-cycle glitch (e.g. 76% -> 100% -> 76%) never triggers a false rapid drop.
	for _, s := range samples[:len(samples)-1] {
		if s.at.Before(cutoff) || !s.at.Before(capturedAt) {
			continue
		}
		if hasMin && s.fraction > runningMin+0.05 {
			continue
		}
		if !hasMin || s.fraction < runningMin {
			runningMin = s.fraction
			hasMin = true
		}
		if !found || s.fraction > peak.fraction {
			peak = s
			found = true
		}
	}
	return peak, found
}

func effectiveQuotaFraction(m *QuotaMetric) float64 {
	if m == nil {
		return 0
	}
	frac := m.RemainingFraction
	if frac == 0 && m.RemainingPercent > 0 {
		frac = m.RemainingPercent / 100.0
	}
	if frac < 0 {
		return 0
	}
	if frac > 1 {
		return 1
	}
	return frac
}

func pctInt(fraction float64) int {
	p := int(math.Floor(fraction*100 + 0.5))
	if p < 0 {
		return 0
	}
	if p > 100 {
		return 100
	}
	return p
}

// alertTitle preserves backward compatibility for existing unit tests targeting Gemini 5h.
func alertTitle(level string, fraction float64) string {
	return lowQuotaSingleTitle(i18n.GetLang(), monitoredBuckets[0], level, fraction)
}

func quotaSubject(lang string, spec bucketSpec) string {
	name := spec.label(lang)
	switch i18n.NormalizeLang(lang) {
	case i18n.LangZh:
		if strings.HasSuffix(name, "额度") {
			return name
		}
		return name + " 额度"
	case i18n.LangZhHant:
		if strings.HasSuffix(name, "額度") {
			return name
		}
		return name + " 額度"
	case i18n.LangJa:
		if strings.HasSuffix(name, "週間") {
			return name + "クォータ"
		}
		return name + " クォータ"
	case i18n.LangTr:
		return name + " kotası"
	case i18n.LangVi:
		return "Hạn mức " + name
	case i18n.LangKo:
		return name + " 할당량"
	case i18n.LangPtBR:
		return "Cota " + name
	case i18n.LangRu:
		return "Квота " + name
	case i18n.LangEs:
		return "Cuota de " + name
	case i18n.LangDe:
		return name + "-Kontingent"
	case i18n.LangFr:
		return "Quota " + name
	case i18n.LangId:
		return "Kuota " + name
	case i18n.LangTh:
		return "โควตา " + name
	case i18n.LangIt:
		return "Quota " + name
	case i18n.LangPl:
		return "Limit " + name
	case i18n.LangAr:
		return "حصة " + name
	case i18n.LangUk:
		return "Квота " + name
	case i18n.LangHe:
		return "מכסת " + name
	case i18n.LangMs:
		return "Kuota " + name
	default:
		return name + " quota"
	}
}

func lowQuotaSingleTitle(lang string, spec bucketSpec, level string, fraction float64) string {
	subj := quotaSubject(lang, spec)
	pct := pctInt(fraction)
	switch {
	case fraction <= 0:
		return fmt.Sprintf(
			i18n.T20For(lang, "🚨 %s已用完", "🚨 %s已用完", "🚨 %s exhausted", "🚨 %sを使い切りました", "🚨 %s tükendi", "🚨 %s đã cạn", "🚨 %s 소진됨", "🚨 %s esgotada", "🚨 %s исчерпана", "🚨 %s agotada", "🚨 %s erschöpft", "🚨 %s épuisé", "🚨 %s habis", "🚨 %s หมดแล้ว", "🚨 %s esaurita", "🚨 %s wyczerpany", "🚨 استُنفدت %s", "🚨 %s вичерпано", "🚨 %s אזלה", "🚨 %s telah habis"),
			subj,
		)
	case level == "critical":
		return fmt.Sprintf(
			i18n.T20For(lang, "🚨 %s仅剩 %d%%", "🚨 %s僅剩 %d%%", "🚨 %s down to %d%%", "🚨 %s残り %d%%", "🚨 %s: %%%d kaldı", "🚨 %s chỉ còn %d%%", "🚨 %s %d%% 남음", "🚨 %s em %d%%", "🚨 %s: осталось %d%%", "🚨 %s al %d%%", "🚨 %s bei %d%%", "🚨 %s à %d%%", "🚨 %s tersisa %d%%", "🚨 %s เหลือ %d%%", "🚨 %s al %d%%", "🚨 %s: pozostało %d%%", "🚨 انخفضت %s إلى %d%%", "🚨 %s: залишилося %d%%", "🚨 %s ירדה ל-%d%%", "🚨 %s tinggal %d%%"),
			subj, pct,
		)
	default:
		return fmt.Sprintf(
			i18n.T20For(lang, "⚠️ %s仅剩 %d%%", "⚠️ %s僅剩 %d%%", "⚠️ %s down to %d%%", "⚠️ %s残り %d%%", "⚠️ %s: %%%d kaldı", "⚠️ %s còn %d%%", "⚠️ %s %d%% 남음", "⚠️ %s em %d%%", "⚠️ %s: осталось %d%%", "⚠️ %s al %d%%", "⚠️ %s bei %d%%", "⚠️ %s à %d%%", "⚠️ %s tersisa %d%%", "⚠️ %s เหลือ %d%%", "⚠️ %s al %d%%", "⚠️ %s: pozostało %d%%", "⚠️ انخفضت %s إلى %d%%", "⚠️ %s: залишилося %d%%", "⚠️ %s ירדה ל-%d%%", "⚠️ %s tinggal %d%%"),
			subj, pct,
		)
	}
}

func buildLowQuotaAlert(lang string, acc *AccountQuota, hits []lowQuotaHit, now time.Time) QuotaAlert {
	if len(hits) == 1 {
		h := hits[0]
		return QuotaAlert{
			Level:    h.level,
			Title:    lowQuotaSingleTitle(lang, h.spec, h.level, effectiveQuotaFraction(h.metric)),
			Body:     lowQuotaSingleBody(lang, acc, h.reset, h.eta, h.hasEta, now),
			StateKey: h.cycleKey,
		}
	}

	level := "warn"
	keys := make([]string, 0, len(hits))
	items := make([]string, 0, len(hits))
	for _, h := range hits {
		if h.level == "critical" {
			level = "critical"
		}
		keys = append(keys, h.cycleKey)
		pct := pctInt(effectiveQuotaFraction(h.metric))
		items = append(items, fmt.Sprintf(
			i18n.T20For(lang, "%s %d%%", "%s %d%%", "%s %d%%", "%s 残り%d%%", "%s %%%d", "%s %d%%", "%s %d%%", "%s %d%%", "%s %d%%", "%s %d%%", "%s %d%%", "%s %d%%", "%s %d%%", "%s %d%%", "%s %d%%", "%s %d%%", "%s %d%%", "%s %d%%", "%s %d%%", "%s %d%%"),
			h.spec.label(lang), pct,
		))
	}
	var title string
	if level == "critical" {
		title = fmt.Sprintf(
			i18n.T20For(lang, "🚨 多项额度告急（%d 项）", "🚨 多項額度告急（%d 項）", "🚨 Multiple quotas critical (%d)", "🚨 複数のクォータが逼迫（%d件）", "🚨 Birden fazla kota kritik (%d)", "🚨 Nhiều hạn mức ở mức khẩn cấp (%d)", "🚨 여러 할당량 긴급 부족 (%d건)", "🚨 Múltiplas cotas críticas (%d)", "🚨 Критический уровень квот (%d)", "🚨 Varias cuotas críticas (%d)", "🚨 Mehrere Kontingente kritisch (%d)", "🚨 Plusieurs quotas critiques (%d)", "🚨 Beberapa kuota kritis (%d)", "🚨 หลายโควตาอยู่ในระดับวิกฤต (%d)", "🚨 Più quote critiche (%d)", "🚨 Krytyczny poziom wielu limitów (%d)", "🚨 عدة حصص في مستوى حرج (%d)", "🚨 Критичний рівень квот (%d)", "🚨 מספר מכסות במצב קריטי (%d)", "🚨 Pelbagai kuota kritikal (%d)"),
			len(hits),
		)
	} else {
		title = fmt.Sprintf(
			i18n.T20For(lang, "⚠️ 多项额度偏低（%d 项）", "⚠️ 多項額度偏低（%d 項）", "⚠️ Multiple quotas running low (%d)", "⚠️ 複数のクォータが低下（%d件）", "⚠️ Birden fazla kota düşük (%d)", "⚠️ Nhiều hạn mức đang thấp (%d)", "⚠️ 여러 할당량 부족 (%d건)", "⚠️ Múltiplas cotas baixas (%d)", "⚠️ Низкий уровень квот (%d)", "⚠️ Varias cuotas bajas (%d)", "⚠️ Mehrere Kontingente niedrig (%d)", "⚠️ Plusieurs quotas bas (%d)", "⚠️ Beberapa kuota menipis (%d)", "⚠️ หลายโควตาเหลือน้อย (%d)", "⚠️ Più quote in esaurimento (%d)", "⚠️ Niski poziom wielu limitów (%d)", "⚠️ عدة حصص منخفضة (%d)", "⚠️ Низький рівень квот (%d)", "⚠️ מספר מכסות נמוכות (%d)", "⚠️ Pelbagai kuota semakin rendah (%d)"),
			len(hits),
		)
	}
	sep := i18n.T20For(lang, "、", "、", ", ", "・", ", ", ", ", ", ", ", ", ", ", ", ", ", ", ", ", ", ", ", ", ", ", ", ", "، ", ", ", ", ", ", ")
	parts := accountPrefixParts(lang, acc)
	parts = append(parts, strings.Join(items, sep))
	return QuotaAlert{
		Level:    level,
		Title:    title,
		Body:     strings.Join(parts, " · "),
		StateKey: strings.Join(keys, "+"),
	}
}

func bonusResetSingleTitle(lang string, spec bucketSpec) string {
	switch i18n.NormalizeLang(lang) {
	case i18n.LangZh:
		return fmt.Sprintf("🎁 %s已提前回满", quotaSubject(lang, spec))
	case i18n.LangZhHant:
		return fmt.Sprintf("🎁 %s已提前回滿", quotaSubject(lang, spec))
	case i18n.LangJa:
		name := spec.label(lang)
		if strings.HasSuffix(name, "週間") {
			return fmt.Sprintf("🎁 %s枠が早期回復", name)
		}
		return fmt.Sprintf("🎁 %s 枠が早期回復", name)
	case i18n.LangTr:
		return fmt.Sprintf("🎁 %s erken yenilendi", quotaSubject(lang, spec))
	case i18n.LangVi:
		return fmt.Sprintf("🎁 %s đã đầy sớm", quotaSubject(lang, spec))
	case i18n.LangKo:
		return fmt.Sprintf("🎁 %s 조기 충전 완료", quotaSubject(lang, spec))
	case i18n.LangPtBR:
		return fmt.Sprintf("🎁 %s renovada antes do prazo", quotaSubject(lang, spec))
	case i18n.LangRu:
		return fmt.Sprintf("🎁 %s обновилась досрочно", quotaSubject(lang, spec))
	case i18n.LangEs:
		return fmt.Sprintf("🎁 %s renovada antes de lo previsto", quotaSubject(lang, spec))
	case i18n.LangDe:
		return fmt.Sprintf("🎁 %s vorzeitig aufgefüllt", quotaSubject(lang, spec))
	case i18n.LangFr:
		return fmt.Sprintf("🎁 %s renouvelé en avance", quotaSubject(lang, spec))
	case i18n.LangId:
		return fmt.Sprintf("🎁 %s terisi ulang lebih awal", quotaSubject(lang, spec))
	case i18n.LangTh:
		return fmt.Sprintf("🎁 %s รีเซ็ตเต็มก่อนกำหนด", quotaSubject(lang, spec))
	case i18n.LangIt:
		return fmt.Sprintf("🎁 %s rinnovata in anticipo", quotaSubject(lang, spec))
	case i18n.LangPl:
		return fmt.Sprintf("🎁 %s odnowiony wcześniej", quotaSubject(lang, spec))
	case i18n.LangAr:
		return fmt.Sprintf("🎁 أُعيدت تعبئة %s مبكراً", quotaSubject(lang, spec))
	case i18n.LangUk:
		return fmt.Sprintf("🎁 %s оновилася достроково", quotaSubject(lang, spec))
	case i18n.LangHe:
		return fmt.Sprintf("🎁 %s התחדשה מוקדם", quotaSubject(lang, spec))
	case i18n.LangMs:
		return fmt.Sprintf("🎁 %s diisi semula lebih awal", quotaSubject(lang, spec))
	default:
		return fmt.Sprintf("🎁 %s refilled early", spec.label(lang))
	}
}

func buildBonusResetAlert(lang string, acc *AccountQuota, hits []bonusResetHit, now time.Time) QuotaAlert {
	parts := accountPrefixParts(lang, acc)
	if len(hits) == 1 {
		h := hits[0]
		title := bonusResetSingleTitle(lang, h.spec)
		detail := fmt.Sprintf("%d%% → %d%%", pctInt(h.prevFrac), pctInt(h.curFrac))
		if !h.prevReset.IsZero() {
			resetStr := formatResetClock(h.prevReset, now)
			detail += fmt.Sprintf(
				i18n.T20For(lang, "（原定 %s 重置）", "（原定 %s 重設）", " (was due %s)", "（本来のリセット %s）", " (planlanan: %s)", " (dự kiến %s)", " (예정 %s)", " (previsto para %s)", " (ожидалось %s)", " (previsto: %s)", " (geplant: %s)", " (prévu à %s)", " (seharusnya %s)", " (เดิมกำหนด %s)", " (previsto alle %s)", " (planowano: %s)", " (كان مقرراً %s)", " (очікувалося %s)", " (היה מתוכנן ל-%s)", " (sepatutnya %s)"),
				resetStr,
			)
		}
		parts = append(parts, detail)
		return QuotaAlert{
			Level:    "bonus_reset",
			Title:    title,
			Body:     strings.Join(parts, " · "),
			StateKey: h.bonusKey,
		}
	}

	keys := make([]string, 0, len(hits))
	items := make([]string, 0, len(hits))
	for _, h := range hits {
		keys = append(keys, h.bonusKey)
		items = append(items, fmt.Sprintf("%s (%d%%→%d%%)", h.spec.label(lang), pctInt(h.prevFrac), pctInt(h.curFrac)))
	}
	sep := i18n.T20For(lang, "、", "、", ", ", "・", ", ", ", ", ", ", ", ", ", ", ", ", ", ", ", ", ", ", ", ", ", ", ", ", "، ", ", ", ", ", ", ")
	summary := fmt.Sprintf(
		i18n.T20For(lang, "%s 已早于原定时间重置", "%s 已早於原定時間重設", "%s reset ahead of schedule", "%s が予定より早くリセットされました", "%s planlanandan önce yenilendi", "%s đã được đặt lại sớm hơn dự kiến", "%s 예정보다 일찍 초기화됨", "%s renovada antes do previsto", "%s сброшена раньше графика", "%s renovada antes de lo previsto", "%s vorzeitig zurückgesetzt", "%s réinitialisé en avance", "%s direset lebih awal dari jadwal", "%s รีเซ็ตก่อนกำหนดเวลา", "%s reimpostate in anticipo", "%s zresetowano przed czasem", "تمت إعادة تعيين %s قبل الموعد", "%s скинуто раніше графіка", "%s אופסו לפני המועד", "%s ditetapkan semula lebih awal daripada jadual"),
		strings.Join(items, sep),
	)
	parts = append(parts, summary)
	return QuotaAlert{
		Level:    "bonus_reset",
		Title:    i18n.T20For(lang, "🎁 Antigravity 额度已提前回满", "🎁 Antigravity 額度已提前回滿", "🎁 Antigravity refilled early", "🎁 Antigravity 枠が早期回復", "🎁 Antigravity kotası erken yenilendi", "🎁 Hạn mức Antigravity đã đầy sớm", "🎁 Antigravity 할당량 조기 충전", "🎁 Cota do Antigravity renovada antes do prazo", "🎁 Квота Antigravity обновилась досрочно", "🎁 Cuota de Antigravity renovada antes de tiempo", "🎁 Antigravity-Kontingent vorzeitig aufgefüllt", "🎁 Quota Antigravity renouvelé en avance", "🎁 Kuota Antigravity terisi ulang lebih awal", "🎁 โควตา Antigravity รีเซ็ตเต็มก่อนกำหนด", "🎁 Quota Antigravity rinnovata in anticipo", "🎁 Limit Antigravity odnowiony wcześniej", "🎁 تمت إعادة تعبئة حصة Antigravity مبكراً", "🎁 Квоту Antigravity оновлено достроково", "🎁 מכסת Antigravity התחדשה מוקדם", "🎁 Kuota Antigravity diisi semula lebih awal"),
		Body:     strings.Join(parts, " · "),
		StateKey: strings.Join(keys, "+"),
	}
}

func buildAnomalyAlert(lang string, acc *AccountQuota, hits []anomalyHit, now time.Time) QuotaAlert {
	parts := accountPrefixParts(lang, acc)
	cooldownBucket := now.Unix() / int64(anomalyCooldown.Seconds())
	keys := make([]string, 0, len(hits))
	for _, h := range hits {
		keys = append(keys, fmt.Sprintf("%s|%d", h.anomalyKey, cooldownBucket))
	}

	// rapid drop
	if len(hits) == 1 {
		h := hits[0]
		subj := quotaSubject(lang, h.spec)
		dropPct := pctInt(h.fromFrac - h.toFrac)
		spanStr := friendlyDuration(h.span)
		if h.span < time.Minute {
			spanStr = "1m"
		}
		title := fmt.Sprintf(
			i18n.T20For(lang, "⚡ %s短时骤降 %d%%", "⚡ %s短時驟降 %d%%", "⚡ %s dropped %d%% rapidly", "⚡ %sが短時間で %d%% 急減", "⚡ %s hızla %%%d düştü", "⚡ %s giảm nhanh %d%%", "⚡ %s 단시간에 %d%% 급감", "⚡ %s caiu %d%% rapidamente", "⚡ %s резко упала на %d%%", "⚡ %s bajó un %d%% rápidamente", "⚡ %s fiel rapide um %d%%", "⚡ %s a chuté de %d%% rapidement", "⚡ %s turun drastis %d%%", "⚡ %s ลดลงอย่างรวดเร็ว %d%%", "⚡ %s calata rapidamente del %d%%", "⚡ %s gwałtownie spadł o %d%%", "⚡ انخفضت %s بنسبة %d%% بسرعة", "⚡ %s різко впала на %d%%", "⚡ %s ירדה בחדות ב-%d%%", "⚡ %s menurun mendadak sebanyak %d%%"),
			subj, dropPct,
		)
		detail := fmt.Sprintf(
			i18n.T20For(
				lang,
				"%d%% → %d%%（约 %s 内），请留意当前模型档位或缓存命中",
				"%d%% → %d%%（約 %s 內），請留意目前模型檔位或快取命中",
				"%d%% → %d%% (~%s); check active model tier or prompt cache",
				"%d%% → %d%%（約 %s）・モデル設定やキャッシュを確認してください",
				"%d%% → %d%% (~%s); aktif model katmanını veya prompt cache durumunu kontrol edin",
				"%d%% → %d%% (~%s); hãy kiểm tra bậc mô hình hoặc trạng thái prompt cache",
				"%d%% → %d%%(약 %s); 활성 모델 등급이나 프롬프트 캐시를 확인하세요",
				"%d%% → %d%% (~%s); verifique o nível do modelo ativo ou o prompt cache",
				"%d%% → %d%% (~%s); проверьте уровень модели или попадания в кэш",
				"%d%% → %d%% (~%s); revisa el nivel de modelo activo o el prompt cache",
				"%d%% → %d%% (~%s); prüfe aktives Modell-Tier oder Prompt-Cache",
				"%d%% → %d%% (~%s) ; vérifiez le niveau du modèle actif ou le prompt cache",
				"%d%% → %d%% (~%s); periksa tier model aktif atau prompt cache",
				"%d%% → %d%% (~%s) โปรดตรวจสอบระดับโมเดลหรือ prompt cache",
				"%d%% → %d%% (~%s); controlla il livello del modello attivo o la prompt cache",
				"%d%% → %d%% (~%s); sprawdź poziom aktywnego modelu lub prompt cache",
				"%d%% → %d%% (~%s)؛ تحقق من فئة النموذج النشط أو ذاكرة التخزين المؤقت",
				"%d%% → %d%% (~%s); перевірте активний рівень моделі або prompt cache",
				"%d%% → %d%% (~%s); בדקו את דרגת המודל הפעילה או את מטמון ה-prompt",
				"%d%% → %d%% (~%s); semak peringkat model aktif atau cache prompt",
			),
			pctInt(h.fromFrac), pctInt(h.toFrac), spanStr,
		)
		parts = append(parts, detail)
		return QuotaAlert{
			Level:    "anomaly",
			Title:    title,
			Body:     strings.Join(parts, " · "),
			StateKey: keys[0],
		}
	}

	items := make([]string, 0, len(hits))
	for _, h := range hits {
		items = append(items, fmt.Sprintf("%s (%d%%→%d%%)", h.spec.label(lang), pctInt(h.fromFrac), pctInt(h.toFrac)))
	}
	sep := i18n.T20For(lang, "、", "、", ", ", "・", ", ", ", ", ", ", ", ", ", ", ", ", ", ", ", ", ", ", ", ", ", ", ", ", "، ", ", ", ", ", ", ")
	parts = append(parts, fmt.Sprintf(
		i18n.T20For(
			lang,
			"%s，请留意当前模型档位或缓存命中",
			"%s，請留意目前模型檔位或快取命中",
			"%s; check active model tier or prompt cache",
			"%s・モデル設定やキャッシュを確認してください",
			"%s; aktif model katmanını veya prompt cache durumunu kontrol edin",
			"%s; hãy kiểm tra bậc mô hình hoặc trạng thái prompt cache",
			"%s; 활성 모델 등급이나 프롬프트 캐시를 확인하세요",
			"%s; verifique o nível do modelo ativo ou o prompt cache",
			"%s; проверьте уровень модели или попадания в кэш",
			"%s; revisa el nivel de modelo activo o el prompt cache",
			"%s; prüfe aktives Modell-Tier oder Prompt-Cache",
			"%s ; vérifiez le niveau du modèle actif ou le prompt cache",
			"%s; periksa tier model aktif atau prompt cache",
			"%s โปรดตรวจสอบระดับโมเดลหรือ prompt cache",
			"%s; controlla il livello del modello attivo o la prompt cache",
			"%s; sprawdź poziom aktywnego modelu lub prompt cache",
			"%s؛ تحقق من فئة النموذج النشط أو ذاكرة التخزين المؤقت",
			"%s; перевірте активний рівень моделі або prompt cache",
			"%s; בדקו את דרגת המודל הפעילה או את מטמון ה-prompt",
			"%s; semak peringkat model aktif atau cache prompt",
		),
		strings.Join(items, sep),
	))
	return QuotaAlert{
		Level:    "anomaly",
		Title:    i18n.T20For(lang, "⚡ 多项额度短时骤降", "⚡ 多項額度短時驟降", "⚡ Multiple quotas dropped rapidly", "⚡ 複数のクォータが短時間で急減", "⚡ Birden fazla kota hızla düştü", "⚡ Nhiều hạn mức giảm đột ngột", "⚡ 여러 할당량 급감", "⚡ Múltiplas cotas caíram rapidamente", "⚡ Резкое падение нескольких квот", "⚡ Varias cuotas bajaron rápidamente", "⚡ Mehrere Kontingente rapide gesunken", "⚡ Chute rapide de plusieurs quotas", "⚡ Beberapa kuota turun drastis", "⚡ หลายโควตาลดลงอย่างรวดเร็ว", "⚡ Calo rapido di più quote", "⚡ Gwałtowny spadek wielu limitów", "⚡ انخفضت عدة حصص بسرعة", "⚡ Різке падіння кількох квот", "⚡ ירידה חדה במספר מכסות", "⚡ Pelbagai kuota menurun mendadak"),
		Body:     strings.Join(parts, " · "),
		StateKey: strings.Join(keys, "+"),
	}
}

func accountPrefixParts(lang string, acc *AccountQuota) []string {
	if acc == nil || acc.Email == "" {
		return nil
	}
	masked := maskEmailForAlert(acc.Email)
	return []string{fmt.Sprintf(i18n.T20For(lang, "账号 %s", "帳號 %s", "Account %s", "アカウント %s", "Hesap %s", "Tài khoản %s", "계정 %s", "Conta %s", "Аккаунт %s", "Cuenta %s", "Konto %s", "Compte %s", "Akun %s", "บัญชี %s", "Account %s", "Konto %s", "الحساب %s", "Обліковий запис %s", "חשבון %s", "Akaun %s"), masked)}
}

func formatResetClock(reset, now time.Time) string {
	localReset := reset.In(now.Location())
	if reset.Sub(now) >= 24*time.Hour {
		return localReset.Format("01-02 15:04")
	}
	return localReset.Format("15:04")
}

func maskEmailForAlert(email string) string {
	email = strings.TrimSpace(email)
	at := strings.IndexByte(email, '@')
	if at <= 0 || at == len(email)-1 {
		return email
	}
	local := email[:at]
	domain := email[at+1:]
	runes := []rune(local)
	if len(runes) > 2 {
		return string(runes[:2]) + "***@" + domain
	}
	return string(runes[:1]) + "***@" + domain
}

func lowQuotaSingleBody(lang string, acc *AccountQuota, reset time.Time, eta time.Time, hasEta bool, now time.Time) string {
	parts := accountPrefixParts(lang, acc)
	if !reset.IsZero() {
		// 倒计时按当前时间现算：快照里的 reset_friendly 可能滞后一个刷新周期
		clock := formatResetClock(reset, now)
		if d := reset.Sub(now); d > time.Minute {
			dur := friendlyDuration(d)
			parts = append(parts, fmt.Sprintf(
				i18n.T20For(lang, "%s后重置（%s）", "%s後重設（%s）", "resets in %s (%s)", "%s後にリセット（%s）", "%s içinde yenilenir (%s)", "đặt lại sau %s (%s)", "%s 후 초기화 (%s)", "renova em %s (%s)", "сброс через %s (%s)", "se renueva en %s (%s)", "Reset in %s (%s)", "réinitialisation dans %s (%s)", "reset dalam %s (%s)", "รีเซ็ตใน %s (%s)", "si reimposta tra %s (%s)", "reset za %s (%s)", "يُعاد التعيين خلال %s (%s)", "скидання через %s (%s)", "מתאפס בעוד %s (%s)", "tetapan semula dalam %s (%s)"),
				dur, clock,
			))
		} else {
			parts = append(parts, fmt.Sprintf(
				i18n.T20For(lang, "即将重置（%s）", "即將重設（%s）", "resets soon (%s)", "まもなくリセット（%s）", "yakında yenilenir (%s)", "sắp đặt lại (%s)", "곧 초기화 (%s)", "renova em breve (%s)", "скоро сброс (%s)", "se renueva pronto (%s)", "Reset bald (%s)", "réinitialisation imminente (%s)", "segera reset (%s)", "ใกล้รีเซ็ต (%s)", "si reimposta a breve (%s)", "wkrótce reset (%s)", "يُعاد التعيين قريباً (%s)", "скоро скидання (%s)", "מתאפס בקרוב (%s)", "tetapan semula tidak lama lagi (%s)"),
				clock,
			))
		}
	}
	body := strings.Join(parts, " · ")
	if hasEta {
		etaClock := eta.In(now.Location()).Format("15:04")
		line := fmt.Sprintf(
			i18n.T20For(
				lang,
				"按最近 60 分钟的速度，预计 %s 用完（早于重置）",
				"按最近 60 分鐘的速度，預計 %s 用完（早於重設）",
				"At the last 60m pace, runs out around %s (before reset)",
				"直近60分のペースでは %s 頃に枯渇見込み（リセット前）",
				"Son 60 dk hızıyla tahmini %s civarında tükenir (yenilenmeden önce)",
				"Theo tốc độ 60 phút gần đây, dự kiến cạn khoảng %s (trước khi đặt lại)",
				"최근 60분 속도 기준 약 %s경 소진 예상 (초기화 전)",
				"No ritmo dos últimos 60 min, deve acabar por volta das %s (antes da renovação)",
				"При темпе за последние 60 мин квота закончится около %s (до сброса)",
				"Al ritmo de los últimos 60 min, se agotará cerca de las %s (antes del reinicio)",
				"Beim Tempo der letzten 60 Min. voraussichtlich um %s erschöpft (vor Reset)",
				"Au rythme des 60 dernières min, épuisement prévu vers %s (avant réinitialisation)",
				"Dengan laju 60 menit terakhir, diperkirakan habis sekitar %s (sebelum reset)",
				"ตามอัตราการใช้ 60 นาทีล่าสุด คาดว่าจะหมดราว %s (ก่อนรีเซ็ต)",
				"Al ritmo degli ultimi 60 min, si esaurirà verso le %s (prima del reset)",
				"Przy tempie z ostatnich 60 min wyczerpie się ok. %s (przed resetem)",
				"بوتيرة آخر 60 دقيقة، ستنفد نحو %s (قبل إعادة التعيين)",
				"За темпу останніх 60 хв квота вичерпається близько %s (до скидання)",
				"בקצב של 60 הדקות האחרונות, המכסה תאזל בסביבות %s (לפני האיפוס)",
				"Pada kadar 60 min terakhir, dijangka habis sekitar %s (sebelum tetapan semula)",
			),
			etaClock,
		)
		if body != "" {
			body += "\n"
		}
		body += line
	}
	return body
}

// friendlyDuration renders 35m / 1h 41m / 3d 5h.
func friendlyDuration(d time.Duration) string {
	mins := int(d.Round(time.Minute) / time.Minute)
	if mins >= 24*60 {
		days := mins / (24 * 60)
		hours := (mins % (24 * 60)) / 60
		return fmt.Sprintf("%dd %dh", days, hours)
	}
	if mins >= 60 {
		return fmt.Sprintf("%dh %dm", mins/60, mins%60)
	}
	return fmt.Sprintf("%dm", mins)
}

// predictExhaustion extrapolates the consumption speed of the last predictWindow with a least-squares fit.
// It returns false when there is too little data, nothing is being consumed, or the quota would outlast the
// reset time (in which case warning about "running out" would be wrong).
func predictExhaustion(samples []quotaSample, now time.Time, reset time.Time) (time.Time, bool) {
	cutoff := now.Add(-predictWindow)
	var win []quotaSample
	for _, s := range samples {
		if !s.at.Before(cutoff) {
			win = append(win, s)
		}
	}
	if len(win) < predictMinSamples {
		return time.Time{}, false
	}
	first, last := win[0], win[len(win)-1]
	if last.at.Sub(first.at) < predictMinSpan || first.fraction-last.fraction < predictMinDrop {
		return time.Time{}, false
	}

	// least squares: fraction = a + b·t (t in seconds since first)
	var sumT, sumF, sumTT, sumTF float64
	n := float64(len(win))
	for _, s := range win {
		t := s.at.Sub(first.at).Seconds()
		sumT += t
		sumF += s.fraction
		sumTT += t * t
		sumTF += t * s.fraction
	}
	den := n*sumTT - sumT*sumT
	if den == 0 {
		return time.Time{}, false
	}
	slope := (n*sumTF - sumT*sumF) / den // 每秒变化量，消耗时为负
	if slope >= -1e-9 {
		return time.Time{}, false
	}
	secondsLeft := last.fraction / -slope
	eta := last.at.Add(time.Duration(secondsLeft * float64(time.Second)))
	if !eta.After(now) {
		// 读数略有滞后，估算已经「过去」：说明正在见底，按当前时刻处理
		eta = now
	}
	if !reset.IsZero() && !eta.Before(reset) {
		return time.Time{}, false
	}
	return eta, true
}

// QuotaAlerterHandle allows callers (such as the quota panel HTTP endpoints) to feed fresh live
// quota snapshots directly into the running alerter and OnSnapshot hooks without waiting for the next poll tick.
type QuotaAlerterHandle struct {
	alerter    *quotaAlerter
	onSnapshot func(q *CockpitQuotaResponse, liveEmail string)
}

// ObserveSnapshot evaluates a freshly fetched live quota snapshot immediately.
func (h *QuotaAlerterHandle) ObserveSnapshot(q *CockpitQuotaResponse, liveEmail string) {
	if h == nil || h.alerter == nil || q == nil {
		return
	}
	h.alerter.Observe(q, liveEmail)
	if h.onSnapshot != nil {
		h.onSnapshot(q, liveEmail)
	}
}

// StartQuotaAlerter polls quota snapshots (via cfg.FetchQuota when provided, otherwise Cockpit snapshots)
// and pushes low-quota, Gemini Weekly early bonus-reset, and abnormal-drop alerts.
func StartQuotaAlerter(ctx context.Context, cfg QuotaAlertConfig) *QuotaAlerterHandle {
	if cfg.Notify == nil {
		return nil
	}
	pollEvery := cfg.PollInterval
	if pollEvery <= 0 {
		pollEvery = alertPollEvery
	}
	a := newQuotaAlerter(cfg)
	handle := &QuotaAlerterHandle{
		alerter:    a,
		onSnapshot: cfg.OnSnapshot,
	}
	go func() {
		observe := func() {
			if a.cfg.FetchQuota != nil {
				if q, email, err := a.cfg.FetchQuota(); err == nil && q != nil {
					handle.ObserveSnapshot(q, email)
				}
				return
			}
			email := ""
			if a.cfg.LiveEmail != nil {
				email = a.cfg.LiveEmail()
			}
			if q, err := GetQuotas(email); err == nil {
				handle.ObserveSnapshot(q, email)
			}
		}
		observe()
		t := time.NewTicker(pollEvery)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				observe()
			}
		}
	}()
	slog.Info(fmt.Sprintf(
		"[QuotaAlert] 全池额度守护已启用 (5 池)：低水位 ≤%.0f%%/≤%.0f%%（%s确认），提前回满(Gemini 周)=%v（%s跨缓存确认），短时骤降=%v",
		a.cfg.WarnFraction*100, a.cfg.CriticalFraction*100, a.lowConfirmDuration(),
		!a.cfg.DisableBonusReset, a.bonusConfirmDuration(),
		!a.cfg.DisableAnomaly,
	))
	return handle
}
