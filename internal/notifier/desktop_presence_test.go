package notifier

import (
	"context"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"antigravity-mobile/internal/config"
)

type presenceRecordingSender struct {
	mu       sync.Mutex
	payloads []PushPayload
}

func (r *presenceRecordingSender) Send(_ context.Context, payload PushPayload) error {
	r.mu.Lock()
	r.payloads = append(r.payloads, payload)
	r.mu.Unlock()
	return nil
}

func (r *presenceRecordingSender) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.payloads)
}

func TestDesktopActiveMutePreferencesPersistence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notification_prefs.json")
	store := NewAlertPreferencesStore(path)

	got := store.Get()
	if got.DesktopActiveMute {
		t.Fatalf("expected DesktopActiveMute default false")
	}
	if got.DesktopIdleSeconds != defaultDesktopIdleSeconds {
		t.Fatalf("expected DesktopIdleSeconds=%d, got %d", defaultDesktopIdleSeconds, got.DesktopIdleSeconds)
	}
	if got.DesktopActiveMuteApprovals {
		t.Fatalf("expected DesktopActiveMuteApprovals default false")
	}

	mute := true
	idle := 180
	muteApprovals := true
	updated, err := store.Update(AlertPreferencesPatch{
		DesktopActiveMute:          &mute,
		DesktopIdleSeconds:         &idle,
		DesktopActiveMuteApprovals: &muteApprovals,
	})
	if err != nil {
		t.Fatalf("Update failed: %v", err)
	}
	if !updated.DesktopActiveMute || updated.DesktopIdleSeconds != 180 || !updated.DesktopActiveMuteApprovals {
		t.Fatalf("unexpected updated prefs: %+v", updated)
	}

	reloaded := NewAlertPreferencesStore(path).Get()
	if !reloaded.DesktopActiveMute || reloaded.DesktopIdleSeconds != 180 || !reloaded.DesktopActiveMuteApprovals {
		t.Fatalf("expected persisted desktop mute prefs, got %+v", reloaded)
	}
}

func TestDesktopActivePushSuppressionBehavior(t *testing.T) {
	cfg := config.NotificationConfig{Enabled: true}
	sender := &presenceRecordingSender{}
	n := NewNotifierWithSender(cfg, sender)

	var snap DesktopPresenceSnapshot
	n.SetDesktopPresenceDetector(NewDesktopPresenceDetectorWithProbe(func() DesktopPresenceSnapshot {
		return snap
	}))

	enableMute := true
	idleSec := 60
	muteApprovals := true
	if _, err := n.UpdateAlertPreferences(AlertPreferencesPatch{
		DesktopActiveMute:          &enableMute,
		DesktopIdleSeconds:         &idleSec,
		DesktopActiveMuteApprovals: &muteApprovals,
	}); err != nil {
		t.Fatalf("UpdateAlertPreferences failed: %v", err)
	}

	// 1. Desktop active (idle 5s < 60s, unlocked) -> suppresses completion & approval, keeps silent dismiss.
	snap = DesktopPresenceSnapshot{Supported: true, ScreenLocked: false, IdleDuration: 5 * time.Second}
	if err := n.sendToAll(context.Background(), PushPayload{Category: "antigravity_complete", Title: "Done"}); err != nil {
		t.Fatalf("sendToAll complete err: %v", err)
	}
	if err := n.sendToAll(context.Background(), PushPayload{Category: "antigravity_action", Title: "Approve"}); err != nil {
		t.Fatalf("sendToAll action err: %v", err)
	}
	if sender.count() != 0 {
		t.Fatalf("expected 0 pushes while desktop active, got %d", sender.count())
	}
	if err := n.sendToAll(context.Background(), PushPayload{Category: "dismiss_approval", Silent: true}); err != nil {
		t.Fatalf("sendToAll silent err: %v", err)
	}
	if sender.count() != 1 {
		t.Fatalf("expected silent dismiss push to pass through, got %d", sender.count())
	}

	// 2. Keep urgent approvals enabled while desktop is active (DesktopActiveMuteApprovals = false).
	keepApprovals := false
	if _, err := n.UpdateAlertPreferences(AlertPreferencesPatch{
		DesktopActiveMuteApprovals: &keepApprovals,
	}); err != nil {
		t.Fatalf("UpdateAlertPreferences failed: %v", err)
	}
	_ = n.sendToAll(context.Background(), PushPayload{Category: "antigravity_complete", Title: "Done 2"})
	_ = n.sendToAll(context.Background(), PushPayload{Category: "antigravity_action", Title: "Approve 2"})
	if sender.count() != 2 {
		t.Fatalf("expected approval push delivered while completion suppressed, got total=%d", sender.count())
	}

	// 3. Screen locked -> delivers all pushes even if IdleDuration is small.
	snap = DesktopPresenceSnapshot{Supported: true, ScreenLocked: true, IdleDuration: 2 * time.Second}
	_ = n.sendToAll(context.Background(), PushPayload{Category: "antigravity_complete", Title: "Locked"})
	if sender.count() != 3 {
		t.Fatalf("expected push delivered when screen locked, got total=%d", sender.count())
	}

	// 4. Desktop idle >= threshold -> delivers all pushes.
	snap = DesktopPresenceSnapshot{Supported: true, ScreenLocked: false, IdleDuration: 90 * time.Second}
	_ = n.sendToAll(context.Background(), PushPayload{Category: "antigravity_complete", Title: "Away"})
	if sender.count() != 4 {
		t.Fatalf("expected push delivered when desktop idle >= threshold, got total=%d", sender.count())
	}

	// 5. Unsupported / headless host -> fail-open, delivers all pushes.
	snap = DesktopPresenceSnapshot{Supported: false}
	_ = n.sendToAll(context.Background(), PushPayload{Category: "antigravity_complete", Title: "Headless"})
	if sender.count() != 5 {
		t.Fatalf("expected fail-open push on unsupported host, got total=%d", sender.count())
	}
}
