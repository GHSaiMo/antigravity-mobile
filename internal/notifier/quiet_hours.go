package notifier

import (
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"
	_ "time/tzdata"
)

var quietHoursLocCache sync.Map // clean IANA tz name -> *time.Location

const (
	DefaultQuietHoursStart   = "23:00"
	DefaultQuietHoursEnd     = "08:00"
	QuietHoursAllowHighRisk  = "high_risk_only"
	QuietHoursAllowApprovals = "approvals"
	QuietHoursAllowNone      = "none"
)

// ParseQuietHoursClock parses an "HH:MM" 24-hour clock string (00:00..23:59)
// into minutes since midnight and canonical zero-padded "HH:MM".
func ParseQuietHoursClock(raw string) (int, string, bool) {
	raw = strings.TrimSpace(raw)
	parts := strings.Split(raw, ":")
	if len(parts) != 2 {
		return 0, "", false
	}
	h, errH := strconv.Atoi(strings.TrimSpace(parts[0]))
	m, errM := strconv.Atoi(strings.TrimSpace(parts[1]))
	if errH != nil || errM != nil || h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, "", false
	}
	return h*60 + m, fmt.Sprintf("%02d:%02d", h, m), true
}

// NormalizeQuietHoursAllow canonicalizes quiet-hours bypass policy values.
func NormalizeQuietHoursAllow(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case QuietHoursAllowApprovals:
		return QuietHoursAllowApprovals
	case QuietHoursAllowNone, "all", "mute_all":
		return QuietHoursAllowNone
	default:
		return QuietHoursAllowHighRisk
	}
}

func loadQuietHoursLocation(raw string) (string, *time.Location) {
	clean := strings.TrimSpace(raw)
	if clean == "" || strings.EqualFold(clean, "local") {
		return "", nil
	}
	if len(clean) > 64 || strings.Contains(clean, "..") || strings.HasPrefix(clean, "/") || strings.ContainsRune(clean, 0) {
		return "", nil
	}
	if cached, ok := quietHoursLocCache.Load(clean); ok {
		if loc, ok := cached.(*time.Location); ok && loc != nil {
			return clean, loc
		}
	}
	loc, err := time.LoadLocation(clean)
	if err != nil || loc == nil {
		return "", nil
	}
	quietHoursLocCache.Store(clean, loc)
	return clean, loc
}

// SanitizeQuietHoursTZ validates an optional IANA timezone name (empty = gateway host time.Local).
func SanitizeQuietHoursTZ(raw string) string {
	clean, _ := loadQuietHoursLocation(raw)
	return clean
}

// ResolveQuietHoursLocation returns the time.Location used to evaluate Quiet Hours.
func ResolveQuietHoursLocation(tz string) *time.Location {
	if _, loc := loadQuietHoursLocation(tz); loc != nil {
		return loc
	}
	return time.Local
}

// IsWithinQuietHours reports whether now falls inside the configured [start, end) quiet window
// in the configured IANA timezone (supporting both overnight and same-day windows).
func IsWithinQuietHours(prefs AlertPreferences, now time.Time) bool {
	if !prefs.QuietHoursEnabled {
		return false
	}
	startMin, _, okS := ParseQuietHoursClock(prefs.QuietHoursStart)
	if !okS {
		startMin, _, _ = ParseQuietHoursClock(DefaultQuietHoursStart)
	}
	endMin, _, okE := ParseQuietHoursClock(prefs.QuietHoursEnd)
	if !okE {
		endMin, _, _ = ParseQuietHoursClock(DefaultQuietHoursEnd)
	}
	if startMin == endMin {
		// Equal start and end defines an empty/ambiguous window; fail-open rather than muting 24/7.
		return false
	}
	if now.IsZero() {
		now = time.Now()
	}
	localNow := now.In(ResolveQuietHoursLocation(prefs.QuietHoursTZ))
	curMin := localNow.Hour()*60 + localNow.Minute()
	if startMin < endMin {
		return curMin >= startMin && curMin < endMin
	}
	return curMin >= startMin || curMin < endMin
}

func isHighRiskPushPayload(payload PushPayload) bool {
	if strings.EqualFold(strings.TrimSpace(payload.Level), "critical") {
		return true
	}
	if payload.Meta != nil {
		if strings.EqualFold(strings.TrimSpace(payload.Meta.RiskLevel), "high") {
			return true
		}
		if payload.Category == "antigravity_action_high" {
			// Under MGY_PUSH_REDACT=1, routine approvals and NotifyProceed reuse category
			// "antigravity_action_high" solely to suppress lock-screen quick-approve buttons;
			// sanitized PushMeta still carries RiskLevel="high" only for genuine high-risk actions.
			return false
		}
	}
	return payload.Category == "antigravity_action_high"
}

// ShouldSuppressForQuietHours evaluates whether a push notification should be silenced
// during active Quiet Hours. Silent control pushes (e.g. approval dismissals) are never suppressed.
func ShouldSuppressForQuietHours(prefs AlertPreferences, payload PushPayload, now time.Time) (bool, string) {
	if payload.Silent {
		return false, ""
	}
	if !IsWithinQuietHours(prefs, now) {
		return false, ""
	}
	switch NormalizeQuietHoursAllow(prefs.QuietHoursAllow) {
	case QuietHoursAllowNone:
		return true, "quiet_hours_all"
	case QuietHoursAllowApprovals:
		if isApprovalPushCategory(payload.Category) {
			return false, ""
		}
		return true, "quiet_hours_non_approval"
	default: // QuietHoursAllowHighRisk
		if isHighRiskPushPayload(payload) {
			return false, ""
		}
		return true, "quiet_hours_non_high_risk"
	}
}

func (n *Notifier) currentTime() time.Time {
	if n != nil {
		n.mu.RLock()
		fn := n.nowFunc
		n.mu.RUnlock()
		if fn != nil {
			return fn()
		}
	}
	return time.Now()
}

func (n *Notifier) shouldSuppressForQuietHours(payload PushPayload) (bool, string) {
	if n == nil || payload.Silent {
		return false, ""
	}
	return ShouldSuppressForQuietHours(n.AlertPreferences(), payload, n.currentTime())
}
