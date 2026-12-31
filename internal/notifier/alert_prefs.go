package notifier

import (
	"encoding/json"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/securefile"
)

const (
	defaultStallAlertMinutes        = 8
	defaultStallBgAlertMinutes      = 15
	stallAlertCooldown              = 1 * time.Hour
	defaultRetryFailureGraceSeconds = 45
	maxRetryFailureGraceSeconds     = 300
)

// AlertPreferences controls which push notification categories are enabled on the gateway.
type AlertPreferences struct {
	TaskApproval               bool   `json:"task_approval"`
	TaskCompletion             bool   `json:"task_completion"`
	TaskError                  bool   `json:"task_error"`
	TaskStall                  bool   `json:"task_stall"`
	CacheMiss                  bool   `json:"cache_miss"`
	CacheMissMode              string `json:"cache_miss_mode,omitempty"` // "shadow" | "live" | "off"
	QuotaLow                   bool   `json:"quota_low"`
	QuotaBonusReset            bool   `json:"quota_bonus_reset"`
	QuotaAnomaly               bool   `json:"quota_anomaly"`
	StallMinutes               int    `json:"stall_minutes,omitempty"`
	DesktopActiveMute           bool   `json:"desktop_active_mute"`
	DesktopIdleSeconds          int    `json:"desktop_idle_seconds,omitempty"`
	DesktopActiveMuteApprovals  bool   `json:"desktop_active_mute_approvals"`
	DesktopApprovalDelaySeconds int    `json:"desktop_approval_delay_seconds"`
	DesktopPresenceSupported      *bool  `json:"desktop_presence_supported,omitempty"`
	DesktopForegroundSupported    *bool  `json:"desktop_foreground_supported,omitempty"`
	MuteAppPushWhenExternalActive bool   `json:"mute_app_push_when_external_active"`
	QuietHoursEnabled             bool   `json:"quiet_hours_enabled"`
	QuietHoursStart               string `json:"quiet_hours_start"`
	QuietHoursEnd                 string `json:"quiet_hours_end"`
	QuietHoursAllow               string `json:"quiet_hours_allow"`
	QuietHoursTZ                  string `json:"quiet_hours_tz,omitempty"`
}

// AlertPreferencesPatch supports partial updates from mobile/web settings clients.
type AlertPreferencesPatch struct {
	TaskApproval                  *bool   `json:"task_approval,omitempty"`
	TaskCompletion                *bool   `json:"task_completion,omitempty"`
	TaskError                     *bool   `json:"task_error,omitempty"`
	TaskStall                     *bool   `json:"task_stall,omitempty"`
	CacheMiss                     *bool   `json:"cache_miss,omitempty"`
	QuotaLow                      *bool   `json:"quota_low,omitempty"`
	QuotaBonusReset               *bool   `json:"quota_bonus_reset,omitempty"`
	QuotaAnomaly                  *bool   `json:"quota_anomaly,omitempty"`
	DesktopActiveMute             *bool   `json:"desktop_active_mute,omitempty"`
	DesktopIdleSeconds            *int    `json:"desktop_idle_seconds,omitempty"`
	DesktopActiveMuteApprovals    *bool   `json:"desktop_active_mute_approvals,omitempty"`
	DesktopApprovalDelaySeconds   *int    `json:"desktop_approval_delay_seconds,omitempty"`
	MuteAppPushWhenExternalActive *bool   `json:"mute_app_push_when_external_active,omitempty"`
	QuietHoursEnabled             *bool   `json:"quiet_hours_enabled,omitempty"`
	QuietHoursStart               *string `json:"quiet_hours_start,omitempty"`
	QuietHoursEnd                 *string `json:"quiet_hours_end,omitempty"`
	QuietHoursAllow               *string `json:"quiet_hours_allow,omitempty"`
	QuietHoursTZ                  *string `json:"quiet_hours_tz,omitempty"`
}

// DefaultStallAlertMinutes reads STALL_ALERT_MINUTES (default 8; <=0 disables).
func DefaultStallAlertMinutes() int {
	raw := strings.TrimSpace(os.Getenv("STALL_ALERT_MINUTES"))
	if raw == "" {
		return defaultStallAlertMinutes
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		return defaultStallAlertMinutes
	}
	if v <= 0 {
		return 0
	}
	return v
}

// DefaultStallBgAlertMinutes returns the relaxed threshold when background terminal tasks are active.
func DefaultStallBgAlertMinutes() int {
	base := DefaultStallAlertMinutes()
	if base <= 0 {
		return 0
	}
	if base*2 > defaultStallBgAlertMinutes {
		return base * 2
	}
	return defaultStallBgAlertMinutes
}

func envBoolDefaultTrue(key string) bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv(key)))
	switch v {
	case "0", "false", "off", "no":
		return false
	default:
		return true
	}
}

func envBoolDefaultFalse(key string) bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv(key)))
	switch v {
	case "1", "true", "on", "yes":
		return true
	default:
		return false
	}
}

// DefaultDesktopIdleSeconds reads MGY_DESKTOP_IDLE_SECONDS (default 60s, clamped [10, 3600]).
func DefaultDesktopIdleSeconds() int {
	raw := strings.TrimSpace(os.Getenv("MGY_DESKTOP_IDLE_SECONDS"))
	if raw == "" {
		return defaultDesktopIdleSeconds
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		return defaultDesktopIdleSeconds
	}
	return clampDesktopIdleSeconds(v)
}

// DefaultDesktopApprovalDelaySeconds reads MGY_DESKTOP_APPROVAL_DELAY_SECONDS (default 30s, clamped [0, 600]).
// 0 explicitly disables delayed fallback pushes (permanent mute while desktop is active).
func DefaultDesktopApprovalDelaySeconds() int {
	raw := strings.TrimSpace(os.Getenv("MGY_DESKTOP_APPROVAL_DELAY_SECONDS"))
	if raw == "" {
		return defaultDesktopApprovalDelaySeconds
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		return defaultDesktopApprovalDelaySeconds
	}
	return clampDesktopApprovalDelaySeconds(v)
}

// DefaultRetryFailureGrace reads MGY_RETRY_FAILURE_GRACE_SECONDS (default 45s, clamped [0, 300]).
// 0 explicitly disables the recoverable-failure observation window.
func DefaultRetryFailureGrace() time.Duration {
	raw := strings.TrimSpace(os.Getenv("MGY_RETRY_FAILURE_GRACE_SECONDS"))
	if raw == "" {
		return defaultRetryFailureGraceSeconds * time.Second
	}
	v, err := strconv.Atoi(raw)
	if err != nil || v < 0 {
		return defaultRetryFailureGraceSeconds * time.Second
	}
	if v > maxRetryFailureGraceSeconds {
		v = maxRetryFailureGraceSeconds
	}
	return time.Duration(v) * time.Second
}

// DefaultAlertPreferences returns the baseline preferences honoring legacy env toggles.
func DefaultAlertPreferences() AlertPreferences {
	stallMins := DefaultStallAlertMinutes()
	cacheMissMode := CacheMissAlertMode()
	return AlertPreferences{
		TaskApproval:                true,
		TaskCompletion:              true,
		TaskError:                   true,
		TaskStall:                   stallMins > 0,
		CacheMiss:                   cacheMissMode != CacheMissModeOff,
		CacheMissMode:               cacheMissMode,
		QuotaLow:                    envBoolDefaultTrue("QUOTA_ALERT_ENABLED"),
		QuotaBonusReset:             envBoolDefaultTrue("QUOTA_ALERT_ENABLED") && envBoolDefaultTrue("QUOTA_ALERT_BONUS_RESET_ENABLED"),
		QuotaAnomaly:                envBoolDefaultTrue("QUOTA_ALERT_ENABLED") && envBoolDefaultTrue("QUOTA_ALERT_ANOMALY_ENABLED"),
		StallMinutes:                stallMins,
		DesktopActiveMute:           envBoolDefaultFalse("MGY_DESKTOP_ACTIVE_MUTE"),
		DesktopIdleSeconds:          DefaultDesktopIdleSeconds(),
		DesktopActiveMuteApprovals:    envBoolDefaultFalse("MGY_DESKTOP_ACTIVE_MUTE_APPROVALS"),
		DesktopApprovalDelaySeconds:   DefaultDesktopApprovalDelaySeconds(),
		MuteAppPushWhenExternalActive: envBoolDefaultFalse("MGY_MUTE_APP_PUSH_WHEN_EXTERNAL_ACTIVE"),
		QuietHoursEnabled:             envBoolDefaultFalse("MGY_QUIET_HOURS_ENABLED"),
		QuietHoursStart:               DefaultQuietHoursStart,
		QuietHoursEnd:                 DefaultQuietHoursEnd,
		QuietHoursAllow:               QuietHoursAllowHighRisk,
		QuietHoursTZ:                  "",
	}
}

// AlertPreferencesStore persists user-configured notification preferences atomically on disk.
type AlertPreferencesStore struct {
	mu    sync.RWMutex
	path  string
	prefs AlertPreferences
}

// NewAlertPreferencesStore creates a store backed by filePath (empty path = in-memory only).
func NewAlertPreferencesStore(filePath string) *AlertPreferencesStore {
	s := &AlertPreferencesStore{
		path:  strings.TrimSpace(filePath),
		prefs: DefaultAlertPreferences(),
	}
	s.loadFromDisk()
	return s
}

func (s *AlertPreferencesStore) loadFromDisk() {
	if s.path == "" {
		return
	}
	data, err := os.ReadFile(s.path)
	if err != nil {
		return
	}
	var patch AlertPreferencesPatch
	if err := json.Unmarshal(data, &patch); err != nil {
		slog.Warn("[AlertPrefs] Failed to parse saved notification_prefs.json, falling back to defaults", "err", err)
		return
	}
	applyAlertPreferencesPatch(&s.prefs, patch)
	// One-time legacy migration: older notification_prefs.json files used task_completion
	// to gate both completed and failed tasks. If task_error is omitted on disk, inherit task_completion.
	if patch.TaskError == nil && patch.TaskCompletion != nil {
		s.prefs.TaskError = *patch.TaskCompletion
	}
}

func applyAlertPreferencesPatch(dst *AlertPreferences, p AlertPreferencesPatch) {
	if p.TaskApproval != nil {
		dst.TaskApproval = *p.TaskApproval
	}
	if p.TaskCompletion != nil {
		dst.TaskCompletion = *p.TaskCompletion
	}
	if p.TaskError != nil {
		dst.TaskError = *p.TaskError
	}
	if p.TaskStall != nil {
		dst.TaskStall = *p.TaskStall
	}
	if p.CacheMiss != nil {
		dst.CacheMiss = *p.CacheMiss
	}
	if p.QuotaLow != nil {
		dst.QuotaLow = *p.QuotaLow
	}
	if p.QuotaBonusReset != nil {
		dst.QuotaBonusReset = *p.QuotaBonusReset
	}
	if p.QuotaAnomaly != nil {
		dst.QuotaAnomaly = *p.QuotaAnomaly
	}
	if p.DesktopActiveMute != nil {
		dst.DesktopActiveMute = *p.DesktopActiveMute
	}
	if p.DesktopIdleSeconds != nil {
		dst.DesktopIdleSeconds = clampDesktopIdleSeconds(*p.DesktopIdleSeconds)
	}
	if p.DesktopActiveMuteApprovals != nil {
		dst.DesktopActiveMuteApprovals = *p.DesktopActiveMuteApprovals
	}
	if p.DesktopApprovalDelaySeconds != nil {
		dst.DesktopApprovalDelaySeconds = clampDesktopApprovalDelaySeconds(*p.DesktopApprovalDelaySeconds)
	}
	if p.MuteAppPushWhenExternalActive != nil {
		dst.MuteAppPushWhenExternalActive = *p.MuteAppPushWhenExternalActive
	}
	if p.QuietHoursEnabled != nil {
		dst.QuietHoursEnabled = *p.QuietHoursEnabled
	}
	if p.QuietHoursStart != nil {
		if _, canon, ok := ParseQuietHoursClock(*p.QuietHoursStart); ok {
			dst.QuietHoursStart = canon
		}
	}
	if p.QuietHoursEnd != nil {
		if _, canon, ok := ParseQuietHoursClock(*p.QuietHoursEnd); ok {
			dst.QuietHoursEnd = canon
		}
	}
	if p.QuietHoursAllow != nil {
		dst.QuietHoursAllow = NormalizeQuietHoursAllow(*p.QuietHoursAllow)
	}
	if p.QuietHoursTZ != nil {
		dst.QuietHoursTZ = SanitizeQuietHoursTZ(*p.QuietHoursTZ)
	}
	if strings.TrimSpace(dst.QuietHoursStart) == "" {
		dst.QuietHoursStart = DefaultQuietHoursStart
	}
	if strings.TrimSpace(dst.QuietHoursEnd) == "" {
		dst.QuietHoursEnd = DefaultQuietHoursEnd
	}
	dst.QuietHoursAllow = NormalizeQuietHoursAllow(dst.QuietHoursAllow)
}

// Get returns a snapshot of current preferences including the active stall alert threshold in minutes.
func (s *AlertPreferencesStore) Get() AlertPreferences {
	if s == nil {
		return DefaultAlertPreferences()
	}
	s.mu.RLock()
	out := s.prefs
	s.mu.RUnlock()
	out.StallMinutes = DefaultStallAlertMinutes()
	out.CacheMissMode = CacheMissAlertMode()
	return out
}

// Update applies a partial patch and persists atomically if backed by a file path.
// Disk write failures leave in-memory preferences untouched (atomic rollback).
func (s *AlertPreferencesStore) Update(patch AlertPreferencesPatch) (AlertPreferences, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.prefs
	applyAlertPreferencesPatch(&next, patch)
	out := next
	out.StallMinutes = DefaultStallAlertMinutes()
	out.CacheMissMode = CacheMissAlertMode()
	if s.path == "" {
		s.prefs = next
		return out, nil
	}
	diskPayload := AlertPreferences{
		TaskApproval:                  next.TaskApproval,
		TaskCompletion:                next.TaskCompletion,
		TaskError:                     next.TaskError,
		TaskStall:                     next.TaskStall,
		CacheMiss:                     next.CacheMiss,
		QuotaLow:                      next.QuotaLow,
		QuotaBonusReset:               next.QuotaBonusReset,
		QuotaAnomaly:                  next.QuotaAnomaly,
		DesktopActiveMute:             next.DesktopActiveMute,
		DesktopIdleSeconds:            clampDesktopIdleSeconds(next.DesktopIdleSeconds),
		DesktopActiveMuteApprovals:    next.DesktopActiveMuteApprovals,
		DesktopApprovalDelaySeconds:   clampDesktopApprovalDelaySeconds(next.DesktopApprovalDelaySeconds),
		MuteAppPushWhenExternalActive: next.MuteAppPushWhenExternalActive,
		QuietHoursEnabled:             next.QuietHoursEnabled,
		QuietHoursStart:               next.QuietHoursStart,
		QuietHoursEnd:                 next.QuietHoursEnd,
		QuietHoursAllow:               NormalizeQuietHoursAllow(next.QuietHoursAllow),
		QuietHoursTZ:                  SanitizeQuietHoursTZ(next.QuietHoursTZ),
	}
	raw, err := json.MarshalIndent(diskPayload, "", "  ")
	if err != nil {
		cur := s.prefs
		cur.StallMinutes = DefaultStallAlertMinutes()
		cur.CacheMissMode = CacheMissAlertMode()
		return cur, err
	}
	if err := securefile.WriteFileAtomic(s.path, raw); err != nil {
		cur := s.prefs
		cur.StallMinutes = DefaultStallAlertMinutes()
		cur.CacheMissMode = CacheMissAlertMode()
		return cur, err
	}
	s.prefs = next
	return out, nil
}
