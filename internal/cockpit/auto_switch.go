package cockpit

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/logx"
)

const (
	AutoSwitchBucketGemini5h     = "gemini_5h"
	AutoSwitchBucketGeminiWeekly = "gemini_weekly"
	AutoSwitchBucketClaude5h     = "claude_5h"
	AutoSwitchBucketClaudeWeekly = "claude_weekly"

	AutoSwitchStrategyHighestQuota   = "highest_quota"
	AutoSwitchStrategyCandidateOrder = "candidate_order"

	autoSwitchConfigFilename = "auto_switch_config.json"
	autoSwitchStateFilename  = "auto_switch_state.json"
	autoSwitchFloatEps       = 1e-6
)

// AutoSwitchConfig stores user-configured threshold auto-switching preferences (default disabled).
type AutoSwitchConfig struct {
	Enabled          bool     `json:"enabled"`
	TargetBucket     string   `json:"target_bucket"`     // gemini_5h | gemini_weekly | claude_5h | claude_weekly
	ThresholdPercent float64  `json:"threshold_percent"` // 1..50, default 10
	WaitUntilIdle    bool     `json:"wait_until_idle"`   // default true
	Strategy         string   `json:"strategy"`          // highest_quota | candidate_order
	Candidates       []string `json:"candidates"`        // optional list of account IDs or emails; empty = all backups
	DebounceSec      int      `json:"debounce_sec"`      // default 15
	CooldownSec      int      `json:"cooldown_sec"`      // default 180
}

// AutoSwitchConfigPatch supports partial updates from mobile/web settings.
type AutoSwitchConfigPatch struct {
	Enabled          *bool     `json:"enabled,omitempty"`
	TargetBucket     *string   `json:"target_bucket,omitempty"`
	ThresholdPercent *float64  `json:"threshold_percent,omitempty"`
	WaitUntilIdle    *bool     `json:"wait_until_idle,omitempty"`
	Strategy         *string   `json:"strategy,omitempty"`
	Candidates       *[]string `json:"candidates,omitempty"`
	DebounceSec      *int      `json:"debounce_sec,omitempty"`
	CooldownSec      *int      `json:"cooldown_sec,omitempty"`
}

// AutoSwitchStatus reflects the live evaluation state of the auto-switch engine.
type AutoSwitchStatus struct {
	State              string  `json:"state"` // disabled | watching | pending_debounce | waiting_idle | cooldown | no_candidates | switched | error
	Reason             string  `json:"reason,omitempty"`
	LastCheckAt        int64   `json:"last_check_at,omitempty"`
	LastSwitchAt       int64   `json:"last_switch_at,omitempty"`
	LastFromEmail      string  `json:"last_from_email,omitempty"`
	LastToEmail        string  `json:"last_to_email,omitempty"`
	LastToRemainingPct float64 `json:"last_to_remaining_pct,omitempty"`
	LastSwitchNoticeID string  `json:"last_switch_notice_id,omitempty"`
}

// AutoSwitchResponse is returned by GET and POST /api/v1/cockpit/auto-switch.
type AutoSwitchResponse struct {
	Config           AutoSwitchConfig `json:"config"`
	Status           AutoSwitchStatus `json:"status"`
	CockpitInstalled bool             `json:"cockpit_installed"`
}

// AutoSwitchRuntime injects side-effect dependencies (switching, busy check, push notification).
type AutoSwitchRuntime struct {
	IsBusy        func() bool
	SwitchAccount func(accountID string) error
	Notify        func(QuotaAlert)
	Now           func() time.Time
}

type autoSwitchStore struct {
	mu            sync.Mutex
	loaded        bool
	cfgPath       string
	statePath     string
	cfg           AutoSwitchConfig
	status        AutoSwitchStatus
	debounceKey   string
	debounceSince time.Time
	lastFailureAt time.Time
	switching     bool
	cfgSeq        uint64
	stateSeq      uint64

	saveMu        sync.Mutex
	savedCfgSeq   uint64
	savedStateSeq uint64
}

func autoSwitchDurableEqual(a, b AutoSwitchStatus) bool {
	return a.State == b.State &&
		a.Reason == b.Reason &&
		a.LastSwitchAt == b.LastSwitchAt &&
		a.LastFromEmail == b.LastFromEmail &&
		a.LastToEmail == b.LastToEmail &&
		math.Abs(a.LastToRemainingPct-b.LastToRemainingPct) <= autoSwitchFloatEps &&
		a.LastSwitchNoticeID == b.LastSwitchNoticeID
}

var defaultAutoSwitch = &autoSwitchStore{}

// DefaultAutoSwitchConfig returns the safe opt-in defaults.
func DefaultAutoSwitchConfig() AutoSwitchConfig {
	return AutoSwitchConfig{
		Enabled:          false,
		TargetBucket:     AutoSwitchBucketGemini5h,
		ThresholdPercent: 10,
		WaitUntilIdle:    true,
		Strategy:         AutoSwitchStrategyHighestQuota,
		Candidates:       []string{},
		DebounceSec:      15,
		CooldownSec:      180,
	}
}

// IsValidAutoSwitchBucket validates one of the 4 supported quota pool windows.
func IsValidAutoSwitchBucket(b string) bool {
	switch strings.TrimSpace(strings.ToLower(b)) {
	case AutoSwitchBucketGemini5h, AutoSwitchBucketGeminiWeekly,
		AutoSwitchBucketClaude5h, AutoSwitchBucketClaudeWeekly:
		return true
	default:
		return false
	}
}

func normalizeAutoSwitchConfig(c AutoSwitchConfig) AutoSwitchConfig {
	def := DefaultAutoSwitchConfig()
	b := strings.TrimSpace(strings.ToLower(c.TargetBucket))
	if !IsValidAutoSwitchBucket(b) {
		b = def.TargetBucket
	}
	c.TargetBucket = b
	if c.ThresholdPercent < 1 || c.ThresholdPercent > 50 {
		c.ThresholdPercent = def.ThresholdPercent
	}
	st := strings.TrimSpace(strings.ToLower(c.Strategy))
	if st != AutoSwitchStrategyCandidateOrder {
		st = AutoSwitchStrategyHighestQuota
	}
	c.Strategy = st
	if c.DebounceSec < 0 || c.DebounceSec > 600 {
		c.DebounceSec = def.DebounceSec
	}
	if c.CooldownSec < 30 || c.CooldownSec > 3600 {
		c.CooldownSec = def.CooldownSec
	}
	if c.Candidates == nil {
		c.Candidates = []string{}
	} else {
		seen := make(map[string]bool, len(c.Candidates))
		cleaned := make([]string, 0, len(c.Candidates))
		for _, item := range c.Candidates {
			t := strings.TrimSpace(item)
			if t == "" {
				continue
			}
			key := strings.ToLower(t)
			if !seen[key] {
				seen[key] = true
				cleaned = append(cleaned, t)
			}
		}
		c.Candidates = cleaned
	}
	return c
}

func (s *autoSwitchStore) ensureLoadedLocked() {
	dir := strings.TrimSpace(config.GetDataDir())
	wantCfg := ""
	wantState := ""
	if dir != "" {
		wantCfg = filepath.Join(dir, autoSwitchConfigFilename)
		wantState = filepath.Join(dir, autoSwitchStateFilename)
	}
	if s.loaded && s.cfgPath == wantCfg && s.statePath == wantState {
		return
	}
	s.loaded = true
	s.cfgPath = wantCfg
	s.statePath = wantState
	s.cfg = DefaultAutoSwitchConfig()
	s.status = AutoSwitchStatus{State: "disabled"}
	s.debounceKey = ""
	s.debounceSince = time.Time{}
	s.lastFailureAt = time.Time{}

	if wantCfg != "" {
		if raw, err := os.ReadFile(wantCfg); err == nil {
			var disk AutoSwitchConfig
			if json.Unmarshal(raw, &disk) == nil {
				s.cfg = normalizeAutoSwitchConfig(disk)
			}
		}
	}
	if wantState != "" {
		if raw, err := os.ReadFile(wantState); err == nil {
			var st AutoSwitchStatus
			if json.Unmarshal(raw, &st) == nil && st.State != "" {
				s.status = st
			}
		}
	}
	if !s.cfg.Enabled {
		s.status.State = "disabled"
	} else if s.status.State == "" || s.status.State == "disabled" {
		s.status.State = "watching"
	}
}

func (s *autoSwitchStore) persistConfig(path string, cfg AutoSwitchConfig, seq uint64) error {
	if path == "" {
		return nil
	}
	s.saveMu.Lock()
	defer s.saveMu.Unlock()
	if seq > 0 && seq <= s.savedCfgSeq {
		return nil
	}
	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	_ = os.MkdirAll(filepath.Dir(path), 0700)
	if err := writeFileAtomic0600(path, append(b, '\n')); err != nil {
		return err
	}
	if seq > s.savedCfgSeq {
		s.savedCfgSeq = seq
	}
	return nil
}

func (s *autoSwitchStore) persistState(path string, st AutoSwitchStatus, seq uint64) {
	if path == "" {
		return
	}
	s.saveMu.Lock()
	defer s.saveMu.Unlock()
	if seq > 0 && seq <= s.savedStateSeq {
		return
	}
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return
	}
	_ = os.MkdirAll(filepath.Dir(path), 0700)
	if writeFileAtomic0600(path, append(b, '\n')) == nil && seq > s.savedStateSeq {
		s.savedStateSeq = seq
	}
}

// ResetAutoSwitchForTest resets in-memory auto-switch state for isolated unit tests.
func ResetAutoSwitchForTest() {
	defaultAutoSwitch.mu.Lock()
	defaultAutoSwitch.loaded = false
	defaultAutoSwitch.cfgPath = ""
	defaultAutoSwitch.statePath = ""
	defaultAutoSwitch.debounceKey = ""
	defaultAutoSwitch.debounceSince = time.Time{}
	defaultAutoSwitch.lastFailureAt = time.Time{}
	defaultAutoSwitch.switching = false
	defaultAutoSwitch.cfgSeq = 0
	defaultAutoSwitch.stateSeq = 0
	defaultAutoSwitch.mu.Unlock()

	defaultAutoSwitch.saveMu.Lock()
	defaultAutoSwitch.savedCfgSeq = 0
	defaultAutoSwitch.savedStateSeq = 0
	defaultAutoSwitch.saveMu.Unlock()
}

func cloneAutoSwitchCandidates(src []string) []string {
	if len(src) == 0 {
		return []string{}
	}
	out := make([]string, len(src))
	copy(out, src)
	return out
}

// GetAutoSwitchResponse returns the current auto-switch configuration and status snapshot.
func GetAutoSwitchResponse() AutoSwitchResponse {
	if config.StrictAntigravityDataDirEnabled() {
		cfg := DefaultAutoSwitchConfig()
		cfg.Enabled = false
		return AutoSwitchResponse{
			Config:           cfg,
			Status:           AutoSwitchStatus{State: "disabled", Reason: "profile_isolated"},
			CockpitInstalled: false,
		}
	}
	if IsAccountBackendDisabled() {
		cfg := DefaultAutoSwitchConfig()
		cfg.Enabled = false
		return AutoSwitchResponse{
			Config:           cfg,
			Status:           AutoSwitchStatus{State: "disabled", Reason: "backend_disabled"},
			CockpitInstalled: false,
		}
	}
	defaultAutoSwitch.mu.Lock()
	defaultAutoSwitch.ensureLoadedLocked()
	cfg := defaultAutoSwitch.cfg
	cfg.Candidates = cloneAutoSwitchCandidates(cfg.Candidates)
	st := defaultAutoSwitch.status
	defaultAutoSwitch.mu.Unlock()
	return AutoSwitchResponse{
		Config:           cfg,
		Status:           st,
		CockpitInstalled: IsCockpitInstalled(),
	}
}

// UpdateAutoSwitchConfig applies a partial patch, persists to disk, and returns the updated snapshot.
func UpdateAutoSwitchConfig(patch AutoSwitchConfigPatch) (AutoSwitchResponse, error) {
	if config.StrictAntigravityDataDirEnabled() {
		return AutoSwitchResponse{}, ErrSwitchProfileIsolated
	}
	if IsAccountBackendDisabled() {
		return AutoSwitchResponse{}, ErrAccountBackendDisabled
	}
	defaultAutoSwitch.mu.Lock()
	defaultAutoSwitch.ensureLoadedLocked()

	cfg := defaultAutoSwitch.cfg
	if patch.Enabled != nil {
		cfg.Enabled = *patch.Enabled
	}
	if patch.TargetBucket != nil {
		cfg.TargetBucket = *patch.TargetBucket
	}
	if patch.ThresholdPercent != nil {
		cfg.ThresholdPercent = *patch.ThresholdPercent
	}
	if patch.WaitUntilIdle != nil {
		cfg.WaitUntilIdle = *patch.WaitUntilIdle
	}
	if patch.Strategy != nil {
		cfg.Strategy = *patch.Strategy
	}
	if patch.Candidates != nil {
		cfg.Candidates = append([]string(nil), (*patch.Candidates)...)
	}
	if patch.DebounceSec != nil {
		cfg.DebounceSec = *patch.DebounceSec
	}
	if patch.CooldownSec != nil {
		cfg.CooldownSec = *patch.CooldownSec
	}
	cfg = normalizeAutoSwitchConfig(cfg)
	defaultAutoSwitch.cfg = cfg

	// Reset debounce and error cooldown when rule changes.
	defaultAutoSwitch.debounceKey = ""
	defaultAutoSwitch.debounceSince = time.Time{}
	defaultAutoSwitch.lastFailureAt = time.Time{}
	if !cfg.Enabled {
		defaultAutoSwitch.status.State = "disabled"
		defaultAutoSwitch.status.Reason = ""
	} else {
		defaultAutoSwitch.status.State = "watching"
		defaultAutoSwitch.status.Reason = ""
	}

	defaultAutoSwitch.cfgSeq++
	defaultAutoSwitch.stateSeq++
	cfgPath := defaultAutoSwitch.cfgPath
	statePath := defaultAutoSwitch.statePath
	cfgCopy := defaultAutoSwitch.cfg
	cfgCopy.Candidates = cloneAutoSwitchCandidates(cfgCopy.Candidates)
	stCopy := defaultAutoSwitch.status
	cfgSeq := defaultAutoSwitch.cfgSeq
	stateSeq := defaultAutoSwitch.stateSeq
	defaultAutoSwitch.mu.Unlock()

	if err := defaultAutoSwitch.persistConfig(cfgPath, cfgCopy, cfgSeq); err != nil {
		return AutoSwitchResponse{}, err
	}
	defaultAutoSwitch.persistState(statePath, stCopy, stateSeq)
	return AutoSwitchResponse{
		Config:           cfgCopy,
		Status:           stCopy,
		CockpitInstalled: IsCockpitInstalled(),
	}, nil
}

func quotaMetricForBucketKey(acc *AccountQuota, bucketKey string) *QuotaMetric {
	if acc == nil {
		return nil
	}
	switch bucketKey {
	case AutoSwitchBucketGemini5h:
		return acc.Gemini5h
	case AutoSwitchBucketGeminiWeekly:
		return acc.GeminiWeekly
	case AutoSwitchBucketClaude5h:
		return acc.Claude5h
	case AutoSwitchBucketClaudeWeekly:
		return acc.ClaudeWeekly
	default:
		return nil
	}
}

func autoSwitchBucketDisplayTitle(bucketKey string) string {
	switch bucketKey {
	case AutoSwitchBucketGemini5h:
		return "Gemini · 5h"
	case AutoSwitchBucketGeminiWeekly:
		return "Gemini · Weekly"
	case AutoSwitchBucketClaude5h:
		return "Claude · 5h"
	case AutoSwitchBucketClaudeWeekly:
		return "Claude · Weekly"
	default:
		return bucketKey
	}
}

func selectAutoSwitchCandidate(resp *CockpitQuotaResponse, cfg AutoSwitchConfig, curRemPct float64) (*AccountQuota, float64) {
	if resp == nil || resp.CurrentAccount == nil {
		return nil, 0
	}
	cur := resp.CurrentAccount
	minRequired := cfg.ThresholdPercent + 10.0
	if curRemPct+10.0 > minRequired {
		minRequired = curRemPct + 10.0
	}

	byKey := make(map[string]*AccountQuota, len(resp.Accounts)*2)
	eligible := make([]AccountQuota, 0, len(resp.Accounts))
	for i := range resp.Accounts {
		acc := resp.Accounts[i]
		if acc.IsCurrent || acc.ID == cur.ID || (cur.Email != "" && strings.EqualFold(acc.Email, cur.Email)) {
			continue
		}
		m := quotaMetricForBucketKey(&acc, cfg.TargetBucket)
		if m == nil || m.IsPlaceholder {
			continue
		}
		if m.RemainingPercent+autoSwitchFloatEps < minRequired {
			continue
		}
		eligible = append(eligible, acc)
		accCopy := acc
		byKey[strings.ToLower(strings.TrimSpace(acc.ID))] = &accCopy
		if acc.Email != "" {
			byKey[strings.ToLower(strings.TrimSpace(acc.Email))] = &accCopy
		}
	}
	if len(eligible) == 0 {
		return nil, 0
	}

	// Filter to explicit candidates when user configured a non-empty list.
	var pool []AccountQuota
	if len(cfg.Candidates) > 0 {
		for _, want := range cfg.Candidates {
			if matched, ok := byKey[strings.ToLower(strings.TrimSpace(want))]; ok && matched != nil {
				pool = append(pool, *matched)
			}
		}
		if len(pool) == 0 {
			return nil, 0
		}
	} else {
		pool = eligible
	}

	if cfg.Strategy == AutoSwitchStrategyCandidateOrder && len(cfg.Candidates) > 0 {
		chosen := pool[0]
		m := quotaMetricForBucketKey(&chosen, cfg.TargetBucket)
		return &chosen, m.RemainingPercent
	}

	// Default strategy: highest remaining quota on the target bucket, tie-break by tier rank (ULTRA > PRO > FREE).
	sort.SliceStable(pool, func(i, j int) bool {
		mi := quotaMetricForBucketKey(&pool[i], cfg.TargetBucket)
		mj := quotaMetricForBucketKey(&pool[j], cfg.TargetBucket)
		if mi.RemainingPercent != mj.RemainingPercent {
			return mi.RemainingPercent > mj.RemainingPercent
		}
		return accountTierSortRank(pool[i]) < accountTierSortRank(pool[j])
	})
	chosen := pool[0]
	return &chosen, quotaMetricForBucketKey(&chosen, cfg.TargetBucket).RemainingPercent
}

func buildAutoSwitchAlert(lang, bucketKey, fromEmail, toEmail string, toRemPct float64, noticeID string) QuotaAlert {
	bucketTitle := autoSwitchBucketDisplayTitle(bucketKey)
	formatFor := func(l string) (string, string) {
		switch i18n.ResolveLang(l) {
		case i18n.LangZh:
			return fmt.Sprintf("已自动切换账号 · %s", bucketTitle),
				fmt.Sprintf("%s 额度低于阈值，已在空闲时自动切至 %s（剩余 %.0f%%）。", fromEmail, toEmail, toRemPct)
		case i18n.LangZhHant:
			return fmt.Sprintf("已自動切換帳號 · %s", bucketTitle),
				fmt.Sprintf("%s 額度低於閾值，已在閒置時自動切換至 %s（剩餘 %.0f%%）。", fromEmail, toEmail, toRemPct)
		case i18n.LangJa:
			return fmt.Sprintf("アカウント自動切替 · %s", bucketTitle),
				fmt.Sprintf("%s の枠が閾値以下になったため、%s（残り %.0f%%）へ自動切替しました。", fromEmail, toEmail, toRemPct)
		case i18n.LangTr:
			return fmt.Sprintf("Hesap Otomatik Değiştirildi · %s", bucketTitle),
				fmt.Sprintf("%s kotası eşiğin altına düştü; boşta iken %s hesabına geçildi (%%%.0f kalan).", fromEmail, toEmail, toRemPct)
		case i18n.LangVi:
			return fmt.Sprintf("Đã tự động chuyển tài khoản · %s", bucketTitle),
				fmt.Sprintf("Hạn mức của %s dưới ngưỡng; đã tự động chuyển sang %s khi rảnh (còn %.0f%%).", fromEmail, toEmail, toRemPct)
		case i18n.LangKo:
			return fmt.Sprintf("계정 자동 전환 · %s", bucketTitle),
				fmt.Sprintf("%s 할당량이 임계치 아래로 내려가 유휴 시 %s 계정으로 전환했습니다(잔여 %.0f%%).", fromEmail, toEmail, toRemPct)
		case i18n.LangPtBR:
			return fmt.Sprintf("Conta alternada automaticamente · %s", bucketTitle),
				fmt.Sprintf("A cota de %s ficou abaixo do limite; alternado para %s no tempo ocioso (%.0f%% restante).", fromEmail, toEmail, toRemPct)
		case i18n.LangRu:
			return fmt.Sprintf("Аккаунт переключён автоматически · %s", bucketTitle),
				fmt.Sprintf("Квота %s ниже порога; в режиме ожидания выполнено переключение на %s (осталось %.0f%%).", fromEmail, toEmail, toRemPct)
		case i18n.LangEs:
			return fmt.Sprintf("Cuenta cambiada automáticamente · %s", bucketTitle),
				fmt.Sprintf("La cuota de %s bajó del umbral; se cambió a %s en inactividad (%.0f%% restante).", fromEmail, toEmail, toRemPct)
		case i18n.LangDe:
			return fmt.Sprintf("Konto automatisch gewechselt · %s", bucketTitle),
				fmt.Sprintf("Kontingent von %s unter Schwellenwert; im Leerlauf auf %s gewechselt (%.0f%% verbleibend).", fromEmail, toEmail, toRemPct)
		case i18n.LangFr:
			return fmt.Sprintf("Compte basculé automatiquement · %s", bucketTitle),
				fmt.Sprintf("Quota de %s sous le seuil ; bascule automatique vers %s à l'inactivité (%.0f%% restants).", fromEmail, toEmail, toRemPct)
		case i18n.LangId:
			return fmt.Sprintf("Akun dialihkan otomatis · %s", bucketTitle),
				fmt.Sprintf("Kuota %s di bawah ambang; otomatis beralih ke %s saat idle (tersisa %.0f%%).", fromEmail, toEmail, toRemPct)
		case i18n.LangTh:
			return fmt.Sprintf("สลับบัญชีอัตโนมัติ · %s", bucketTitle),
				fmt.Sprintf("โควตาของ %s ต่ำกว่าเกณฑ์ สลับไปยัง %s อัตโนมัติขณะว่าง (คงเหลือ %.0f%%)", fromEmail, toEmail, toRemPct)
		case i18n.LangIt:
			return fmt.Sprintf("Account cambiato automaticamente · %s", bucketTitle),
				fmt.Sprintf("La quota di %s è scesa sotto la soglia; passaggio automatico a %s in inattività (%.0f%% rimanente).", fromEmail, toEmail, toRemPct)
		case i18n.LangPl:
			return fmt.Sprintf("Automatycznie przełączono konto · %s", bucketTitle),
				fmt.Sprintf("Limit konta %s spadł poniżej progu; przełączono na %s w stanie bezczynności (pozostało %.0f%%).", fromEmail, toEmail, toRemPct)
		case i18n.LangAr:
			return fmt.Sprintf("تم تبديل الحساب تلقائياً · %s", bucketTitle),
				fmt.Sprintf("انخفضت حصة %s دون الحد المحدد؛ تم التبديل بسلاسة إلى %s عند الخمول (المتبقي %.0f%%).", fromEmail, toEmail, toRemPct)
		case i18n.LangUk:
			return fmt.Sprintf("Обліковий запис автоматично перемкнено · %s", bucketTitle),
				fmt.Sprintf("Квота %s знизилася нижче порога; під час простою виконано перемикання на %s (залишилося %.0f%%).", fromEmail, toEmail, toRemPct)
		case i18n.LangHe:
			return fmt.Sprintf("החשבון הוחלף אוטומטית · %s", bucketTitle),
				fmt.Sprintf("המכסה של %s ירדה מתחת לסף; בוצע מעבר חלק אל %s במצב המתנה (נותרו %.0f%%).", fromEmail, toEmail, toRemPct)
		case i18n.LangMs:
			return fmt.Sprintf("Akaun ditukar secara automatik · %s", bucketTitle),
				fmt.Sprintf("Kuota %s jatuh di bawah ambang; ditukar secara automatik kepada %s semasa melahu (baki %.0f%%).", fromEmail, toEmail, toRemPct)
		default:
			return fmt.Sprintf("Switched Account · %s", bucketTitle),
				fmt.Sprintf("Quota dropped below threshold on %s; switched cleanly to %s (%.0f%% remaining).", fromEmail, toEmail, toRemPct)
		}
	}
	title, body := formatFor(lang)
	return QuotaAlert{
		Level:    "info",
		Title:    title,
		Body:     body,
		StateKey: "auto_switch:" + noticeID,
		Localize: func(targetLang string) (string, string) {
			return formatFor(targetLang)
		},
	}
}

// EvaluateAutoSwitch runs one safe evaluation tick against a fresh CockpitQuotaResponse.
func EvaluateAutoSwitch(resp *CockpitQuotaResponse, liveEmail string, rt AutoSwitchRuntime) AutoSwitchStatus {
	if config.StrictAntigravityDataDirEnabled() {
		return AutoSwitchStatus{State: "disabled", Reason: "profile_isolated"}
	}
	if IsAccountBackendDisabled() {
		return AutoSwitchStatus{State: "disabled", Reason: "backend_disabled"}
	}
	nowFn := rt.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	now := nowFn()
	nowMs := now.UnixMilli()

	defaultAutoSwitch.mu.Lock()
	defaultAutoSwitch.ensureLoadedLocked()
	cfg := defaultAutoSwitch.cfg

	if !cfg.Enabled {
		defaultAutoSwitch.status.State = "disabled"
		defaultAutoSwitch.status.Reason = ""
		st := defaultAutoSwitch.status
		defaultAutoSwitch.mu.Unlock()
		return st
	}
	if defaultAutoSwitch.switching {
		st := defaultAutoSwitch.status
		defaultAutoSwitch.mu.Unlock()
		return st
	}

	prevStatus := defaultAutoSwitch.status
	defaultAutoSwitch.status.LastCheckAt = nowMs

	finishLocked := func() AutoSwitchStatus {
		st := defaultAutoSwitch.status
		changed := !autoSwitchDurableEqual(prevStatus, st)
		var statePath string
		var seq uint64
		if changed && defaultAutoSwitch.statePath != "" {
			defaultAutoSwitch.stateSeq++
			statePath = defaultAutoSwitch.statePath
			seq = defaultAutoSwitch.stateSeq
		}
		defaultAutoSwitch.mu.Unlock()
		if statePath != "" {
			defaultAutoSwitch.persistState(statePath, st, seq)
		}
		return st
	}

	if resp == nil || resp.CurrentAccount == nil || !resp.CockpitInstalled {
		defaultAutoSwitch.status.State = "watching"
		defaultAutoSwitch.status.Reason = "cockpit_or_snapshot_unavailable"
		defaultAutoSwitch.debounceKey = ""
		defaultAutoSwitch.debounceSince = time.Time{}
		return finishLocked()
	}

	cur := resp.CurrentAccount
	if strings.TrimSpace(liveEmail) != "" && cur.Email != "" && !strings.EqualFold(strings.TrimSpace(liveEmail), strings.TrimSpace(cur.Email)) {
		defaultAutoSwitch.status.State = "watching"
		defaultAutoSwitch.status.Reason = "active_email_mismatch"
		defaultAutoSwitch.debounceKey = ""
		defaultAutoSwitch.debounceSince = time.Time{}
		return finishLocked()
	}

	metric := quotaMetricForBucketKey(cur, cfg.TargetBucket)
	if metric == nil || metric.IsPlaceholder || metric.IsCachedFallback {
		defaultAutoSwitch.status.State = "watching"
		defaultAutoSwitch.status.Reason = "target_bucket_missing"
		defaultAutoSwitch.debounceKey = ""
		defaultAutoSwitch.debounceSince = time.Time{}
		return finishLocked()
	}

	if metric.RemainingPercent-autoSwitchFloatEps > cfg.ThresholdPercent {
		defaultAutoSwitch.debounceKey = ""
		defaultAutoSwitch.debounceSince = time.Time{}
		defaultAutoSwitch.status.State = "watching"
		defaultAutoSwitch.status.Reason = ""
		return finishLocked()
	}

	// Cooldown guard (applies after both successful switches and failed attempts to avoid tight retry loops)
	cooldownDur := time.Duration(cfg.CooldownSec) * time.Second
	if defaultAutoSwitch.status.LastSwitchAt > 0 && now.Sub(time.UnixMilli(defaultAutoSwitch.status.LastSwitchAt)) < cooldownDur {
		defaultAutoSwitch.status.State = "cooldown"
		defaultAutoSwitch.status.Reason = "cooldown_active"
		return finishLocked()
	}
	if !defaultAutoSwitch.lastFailureAt.IsZero() && now.Sub(defaultAutoSwitch.lastFailureAt) < cooldownDur {
		defaultAutoSwitch.status.State = "cooldown"
		defaultAutoSwitch.status.Reason = "error_cooldown_active"
		return finishLocked()
	}

	// Debounce guard
	dbKey := strings.ToLower(cur.Email) + "|" + cfg.TargetBucket
	if defaultAutoSwitch.debounceKey != dbKey || defaultAutoSwitch.debounceSince.IsZero() {
		defaultAutoSwitch.debounceKey = dbKey
		defaultAutoSwitch.debounceSince = now
		if cfg.DebounceSec > 0 {
			defaultAutoSwitch.status.State = "pending_debounce"
			defaultAutoSwitch.status.Reason = "threshold_debounce"
			return finishLocked()
		}
	} else if cfg.DebounceSec > 0 && now.Sub(defaultAutoSwitch.debounceSince) < time.Duration(cfg.DebounceSec)*time.Second {
		defaultAutoSwitch.status.State = "pending_debounce"
		defaultAutoSwitch.status.Reason = "threshold_debounce"
		return finishLocked()
	}

	// Idle-safe guard: never interrupt an in-flight generation.
	if cfg.WaitUntilIdle && rt.IsBusy != nil && rt.IsBusy() {
		defaultAutoSwitch.status.State = "waiting_idle"
		defaultAutoSwitch.status.Reason = "generation_in_progress"
		return finishLocked()
	}

	target, targetRem := selectAutoSwitchCandidate(resp, cfg, metric.RemainingPercent)
	if target == nil {
		defaultAutoSwitch.status.State = "no_candidates"
		defaultAutoSwitch.status.Reason = "no_healthy_backup_account"
		return finishLocked()
	}

	switchFn := rt.SwitchAccount
	if switchFn == nil {
		switchFn = SwitchAccount
	}

	defaultAutoSwitch.switching = true
	fromEmail := cur.Email
	toID := target.ID
	toEmail := target.Email
	defaultAutoSwitch.mu.Unlock()

	completed := false
	defer func() {
		if !completed {
			panicNow := nowFn()
			defaultAutoSwitch.mu.Lock()
			defaultAutoSwitch.switching = false
			defaultAutoSwitch.debounceKey = ""
			defaultAutoSwitch.debounceSince = time.Time{}
			defaultAutoSwitch.lastFailureAt = panicNow
			defaultAutoSwitch.mu.Unlock()
		}
	}()

	err := switchFn(toID)
	finishNow := nowFn()
	finishMs := finishNow.UnixMilli()

	defaultAutoSwitch.mu.Lock()
	completed = true
	defaultAutoSwitch.switching = false
	defaultAutoSwitch.debounceKey = ""
	defaultAutoSwitch.debounceSince = time.Time{}
	defaultAutoSwitch.status.LastCheckAt = finishMs

	if err != nil {
		defaultAutoSwitch.lastFailureAt = finishNow
		slog.Warn("[AutoSwitch] account switch failed", "from", logx.MaskEmail(fromEmail), "to", logx.MaskEmail(toEmail), "err", err)
		if !defaultAutoSwitch.cfg.Enabled {
			defaultAutoSwitch.status.State = "disabled"
			defaultAutoSwitch.status.Reason = ""
		} else {
			defaultAutoSwitch.status.State = "error"
			defaultAutoSwitch.status.Reason = err.Error()
		}
		return finishLocked()
	}

	defaultAutoSwitch.lastFailureAt = time.Time{}
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s|%s|%d", fromEmail, toEmail, finishMs)))
	noticeID := hex.EncodeToString(sum[:8])

	nextState := "switched"
	if !defaultAutoSwitch.cfg.Enabled {
		nextState = "disabled"
	}
	defaultAutoSwitch.status = AutoSwitchStatus{
		State:              nextState,
		Reason:             "",
		LastCheckAt:        finishMs,
		LastSwitchAt:       finishMs,
		LastFromEmail:      fromEmail,
		LastToEmail:        toEmail,
		LastToRemainingPct: targetRem,
		LastSwitchNoticeID: noticeID,
	}
	st := finishLocked()

	slog.Info("[AutoSwitch] switched account automatically",
		"bucket", cfg.TargetBucket,
		"from", logx.MaskEmail(fromEmail),
		"to", logx.MaskEmail(toEmail),
		"to_remaining_pct", targetRem,
	)

	if rt.Notify != nil {
		rt.Notify(buildAutoSwitchAlert(i18n.GetLang(), cfg.TargetBucket, fromEmail, toEmail, targetRem, noticeID))
	}
	return st
}
