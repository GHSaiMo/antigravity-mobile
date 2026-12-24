package notifier

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/proxy"
)

func TestQuietHoursPreferencesPersistenceAndValidation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notification_prefs.json")
	store := NewAlertPreferencesStore(path)

	def := store.Get()
	if def.QuietHoursEnabled || def.QuietHoursStart != DefaultQuietHoursStart || def.QuietHoursEnd != DefaultQuietHoursEnd || def.QuietHoursAllow != QuietHoursAllowHighRisk {
		t.Fatalf("unexpected quiet hours defaults: %+v", def)
	}

	on := true
	start := "22:30"
	end := "07:15"
	allow := QuietHoursAllowApprovals
	tz := "Asia/Tokyo"
	updated, err := store.Update(AlertPreferencesPatch{
		QuietHoursEnabled: &on,
		QuietHoursStart:   &start,
		QuietHoursEnd:     &end,
		QuietHoursAllow:   &allow,
		QuietHoursTZ:      &tz,
	})
	if err != nil {
		t.Fatalf("Update failed: %v", err)
	}
	if !updated.QuietHoursEnabled || updated.QuietHoursStart != "22:30" || updated.QuietHoursEnd != "07:15" || updated.QuietHoursAllow != QuietHoursAllowApprovals || updated.QuietHoursTZ != "Asia/Tokyo" {
		t.Fatalf("updated prefs mismatch: %+v", updated)
	}

	// Reload from disk.
	store2 := NewAlertPreferencesStore(path)
	reloaded := store2.Get()
	if !reloaded.QuietHoursEnabled || reloaded.QuietHoursStart != "22:30" || reloaded.QuietHoursEnd != "07:15" || reloaded.QuietHoursAllow != QuietHoursAllowApprovals || reloaded.QuietHoursTZ != "Asia/Tokyo" {
		t.Fatalf("reloaded prefs mismatch: %+v", reloaded)
	}

	// Invalid times are ignored; invalid timezone clears cleanly to local fallback.
	badStart := "25:99"
	badTZ := "../../etc/passwd"
	afterBad, err := store2.Update(AlertPreferencesPatch{
		QuietHoursStart: &badStart,
		QuietHoursTZ:    &badTZ,
	})
	if err != nil {
		t.Fatalf("Update with invalid fields failed: %v", err)
	}
	if afterBad.QuietHoursStart != "22:30" {
		t.Fatalf("invalid start time should keep previous value, got %q", afterBad.QuietHoursStart)
	}
	if afterBad.QuietHoursTZ != "" {
		t.Fatalf("invalid timezone should sanitize to empty, got %q", afterBad.QuietHoursTZ)
	}
}

func TestIsWithinQuietHoursOvernightSameDayAndTimezone(t *testing.T) {
	shanghai, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		t.Fatalf("load Asia/Shanghai: %v", err)
	}

	overnight := AlertPreferences{
		QuietHoursEnabled: true,
		QuietHoursStart:   "23:00",
		QuietHoursEnd:     "08:00",
		QuietHoursTZ:      "Asia/Shanghai",
	}

	// 22:59 Shanghai -> outside
	if IsWithinQuietHours(overnight, time.Date(2026, 12, 21, 22, 59, 0, 0, shanghai).UTC()) {
		t.Fatalf("22:59 should be outside 23:00-08:00")
	}
	// 23:00 Shanghai (15:00 UTC) -> inside
	if !IsWithinQuietHours(overnight, time.Date(2026, 12, 21, 23, 0, 0, 0, shanghai).UTC()) {
		t.Fatalf("23:00 should be inside 23:00-08:00")
	}
	// 02:30 Shanghai -> inside
	if !IsWithinQuietHours(overnight, time.Date(2026, 12, 22, 2, 30, 0, 0, shanghai).UTC()) {
		t.Fatalf("02:30 should be inside 23:00-08:00")
	}
	// 07:59 Shanghai -> inside
	if !IsWithinQuietHours(overnight, time.Date(2026, 12, 22, 7, 59, 0, 0, shanghai).UTC()) {
		t.Fatalf("07:59 should be inside 23:00-08:00")
	}
	// 08:00 Shanghai -> outside (exclusive end)
	if IsWithinQuietHours(overnight, time.Date(2026, 12, 22, 8, 0, 0, 0, shanghai).UTC()) {
		t.Fatalf("08:00 should be outside 23:00-08:00")
	}

	// Same-day window 12:30 - 14:00
	sameDay := AlertPreferences{
		QuietHoursEnabled: true,
		QuietHoursStart:   "12:30",
		QuietHoursEnd:     "14:00",
		QuietHoursTZ:      "Asia/Shanghai",
	}
	if IsWithinQuietHours(sameDay, time.Date(2026, 12, 21, 12, 29, 0, 0, shanghai)) {
		t.Fatalf("12:29 should be outside 12:30-14:00")
	}
	if !IsWithinQuietHours(sameDay, time.Date(2026, 12, 21, 13, 15, 0, 0, shanghai)) {
		t.Fatalf("13:15 should be inside 12:30-14:00")
	}
	if IsWithinQuietHours(sameDay, time.Date(2026, 12, 21, 14, 0, 0, 0, shanghai)) {
		t.Fatalf("14:00 should be outside 12:30-14:00")
	}

	// Equal start/end window fails open (never mutes 24/7)
	equalWin := overnight
	equalWin.QuietHoursStart = "23:00"
	equalWin.QuietHoursEnd = "23:00"
	if IsWithinQuietHours(equalWin, time.Date(2026, 12, 21, 23, 0, 0, 0, shanghai)) {
		t.Fatalf("equal start/end should not suppress")
	}
}

func TestNotifierQuietHoursEnforcementPolicies(t *testing.T) {
	shanghai, _ := time.LoadLocation("Asia/Shanghai")
	nightTime := time.Date(2026, 12, 22, 1, 30, 0, 0, shanghai)

	sender := &capturePushSender{}
	n := NewNotifierWithSender(config.NotificationConfig{Enabled: true}, sender)
	store := NewAlertPreferencesStore("")
	n.SetAlertPreferencesStore(store)
	n.mu.Lock()
	n.nowFunc = func() time.Time { return nightTime }
	n.mu.Unlock()

	on := true
	tz := "Asia/Shanghai"
	highRiskOnly := QuietHoursAllowHighRisk
	_, _ = store.Update(AlertPreferencesPatch{
		QuietHoursEnabled: &on,
		QuietHoursAllow:   &highRiskOnly,
		QuietHoursTZ:      &tz,
	})

	// 1. high_risk_only: completion & normal approval suppressed; high-risk approval & silent dismiss allowed!
	_ = n.sendToAll(context.Background(), PushPayload{Category: "antigravity_complete", Title: "Done", Body: "ok", CascadeID: "c1"})
	_ = n.sendToAll(context.Background(), PushPayload{Category: "antigravity_action", Title: "Approve", Body: "cmd", CascadeID: "c1"})
	_ = n.sendToAll(context.Background(), PushPayload{Category: "antigravity_action_high", Title: "High Risk", Body: "rm -rf", CascadeID: "c1"})
	_ = n.sendToAll(context.Background(), PushPayload{Category: "antigravity_dismiss", Silent: true, CascadeID: "c1"})

	got := sender.snapshot()
	if len(got) != 2 || got[0].Category != "antigravity_action_high" || !got[1].Silent {
		t.Fatalf("high_risk_only unexpected deliveries: %+v", got)
	}

	// 2. approvals: normal approval & question break through, completion stays muted.
	approvals := QuietHoursAllowApprovals
	_, _ = store.Update(AlertPreferencesPatch{QuietHoursAllow: &approvals})
	_ = n.sendToAll(context.Background(), PushPayload{Category: "antigravity_complete", Title: "Done2", CascadeID: "c2"})
	_ = n.sendToAll(context.Background(), PushPayload{Category: "antigravity_action", Title: "Approve2", CascadeID: "c2"})
	_ = n.sendToAll(context.Background(), PushPayload{Category: "antigravity_action_question", Title: "Q", CascadeID: "c2"})
	got = sender.snapshot()
	if len(got) != 4 || got[2].Category != "antigravity_action" || got[3].Category != "antigravity_action_question" {
		t.Fatalf("approvals policy unexpected deliveries: %+v", got)
	}

	// 3. none: even high-risk approval is muted, but silent control push still delivers.
	allowNone := QuietHoursAllowNone
	_, _ = store.Update(AlertPreferencesPatch{QuietHoursAllow: &allowNone})
	_ = n.sendToAll(context.Background(), PushPayload{Category: "antigravity_action_high", Title: "High Risk 2", CascadeID: "c3"})
	_ = n.sendToAll(context.Background(), PushPayload{Category: "antigravity_dismiss", Silent: true, CascadeID: "c3"})
	got = sender.snapshot()
	if len(got) != 5 || !got[4].Silent {
		t.Fatalf("none policy unexpected deliveries: %+v", got)
	}
}

func TestQuietHoursHighRiskOnlyWithPushRedaction(t *testing.T) {
	shanghai, _ := time.LoadLocation("Asia/Shanghai")
	nightTime := time.Date(2026, 12, 22, 2, 0, 0, 0, shanghai)

	sender := &capturePushSender{}
	n := NewNotifierWithSender(config.NotificationConfig{Enabled: true, PushRedact: true}, sender)
	n.SetDesktopPresenceDetector(NewDesktopPresenceDetectorWithProbe(func() DesktopPresenceSnapshot {
		return DesktopPresenceSnapshot{Supported: false}
	}))
	store := NewAlertPreferencesStore("")
	n.SetAlertPreferencesStore(store)
	n.mu.Lock()
	n.nowFunc = func() time.Time { return nightTime }
	n.mu.Unlock()

	on := true
	tz := "Asia/Shanghai"
	highRiskOnly := QuietHoursAllowHighRisk
	_, _ = store.Update(AlertPreferencesPatch{
		QuietHoursEnabled: &on,
		QuietHoursAllow:   &highRiskOnly,
		QuietHoursTZ:      &tz,
	})

	// 1. Under PushRedact=true, routine (non-high-risk) NotifyAction and NotifyProceed use
	// Category="antigravity_action_high" to disable lock-screen Allow/Proceed buttons,
	// but MUST still be suppressed during high_risk_only Quiet Hours.
	if err := n.NotifyAction("c-red-low", "Routine Task", &proxy.PendingInteraction{
		Type:      "run_command",
		StepIndex: 1,
		Target:    "go test ./...",
	}); err != nil {
		t.Fatalf("NotifyAction routine: %v", err)
	}
	if err := n.NotifyProceed("c-red-proc", "Plan", 3); err != nil {
		t.Fatalf("NotifyProceed: %v", err)
	}
	if got := sender.snapshot(); len(got) != 0 {
		t.Fatalf("expected redacted routine approval and proceed to be suppressed under high_risk_only quiet hours, got %+v", got)
	}

	// 2. Genuine high-risk approval (Meta.RiskLevel == "high") MUST still break through.
	if err := n.NotifyAction("c-red-high", "Prod Cleanup", &proxy.PendingInteraction{
		Type:      "run_command",
		StepIndex: 2,
		Target:    "rm -rf /tmp/prod",
		ApprovalPreview: &proxy.ApprovalPreviewDetails{
			RiskLevel: "high",
		},
	}); err != nil {
		t.Fatalf("NotifyAction high-risk: %v", err)
	}
	got := sender.snapshot()
	if len(got) != 1 || got[0].CascadeID != "c-red-high" {
		t.Fatalf("expected genuine high-risk redacted approval to break through quiet hours, got %+v", got)
	}

	// 3. Forwarded redacted normal approval (Category="antigravity_action_high", Meta.RiskLevel="")
	// from a redacted Node to a redacted Hub must NOT be escalated to High-Risk title/copy.
	redactedNorm := redactForwardedPushPayload(PushPayload{
		Category:  "antigravity_action_high",
		CascadeID: "c-fwd-norm",
		Meta:      &PushMeta{EventType: "run_command", ActionLabel: "run_command", RiskLevel: ""},
	})
	if redactedNorm.Title == msgTitleHighRiskApprovalFor("") {
		t.Fatalf("expected forwarded redacted normal approval to keep standard approval title, got high-risk title %q", redactedNorm.Title)
	}
	redactedHigh := redactForwardedPushPayload(PushPayload{
		Category:  "antigravity_action_high",
		CascadeID: "c-fwd-high",
		Meta:      &PushMeta{EventType: "run_command", ActionLabel: "run_command", RiskLevel: "high"},
	})
	if redactedHigh.Title != msgTitleHighRiskApprovalFor("") {
		t.Fatalf("expected forwarded redacted high-risk approval to preserve high-risk title, got %q", redactedHigh.Title)
	}
}
