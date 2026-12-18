package notifier

import (
	"testing"
	"time"

	"antigravity-mobile/internal/config"
)

func TestNotifier_ActiveGuestShareBypassesDesktopApprovalMuteAndDelay(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	n := NewNotifier(config.NotificationConfig{Enabled: true})
	mute := true
	delay := 30
	_, _ = n.UpdateAlertPreferences(AlertPreferencesPatch{
		DesktopActiveMute:           &mute,
		DesktopActiveMuteApprovals:  &mute,
		DesktopApprovalDelaySeconds: &delay,
	})
	// Simulate an active Antigravity Desktop foreground host where approvals would normally be muted/deferred.
	n.desktopPresence = NewDesktopPresenceDetectorWithProbe(func() DesktopPresenceSnapshot {
		return DesktopPresenceSnapshot{
			Supported:           true,
			IdleDuration:        2 * time.Second,
			ForegroundSupported: true,
			ForegroundApp:           "Antigravity",
			ForegroundIsAntigravity: true,
		}
	})

	// Without active share -> suppressed while Antigravity is foreground.
	if dec := n.evaluateApprovalDesktopSuppressionForCascade(false, "cas-normal"); !dec.suppressed {
		t.Fatalf("expected normal cascade approval suppressed while desktop active")
	}

	// With active guest share -> NEVER suppressed or delayed for the shared cascade!
	n.SetActiveGuestShareChecker(func(cascadeID string) bool {
		return cascadeID == "cas-shared"
	})
	if dec := n.evaluateApprovalDesktopSuppressionForCascade(false, "cas-shared"); dec.suppressed {
		t.Fatalf("expected active guest share cascade approval to bypass desktop mute/delay, got %+v", dec)
	}
	if dec := n.evaluateApprovalDesktopSuppressionForCascade(false, "cas-normal"); !dec.suppressed {
		t.Fatalf("expected unshared cascade to remain subject to desktop active mute")
	}
}
