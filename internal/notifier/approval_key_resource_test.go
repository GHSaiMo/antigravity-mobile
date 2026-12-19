package notifier

import (
	"strings"
	"testing"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/proxy"
)

func TestPendingInteractionApprovalKey_DistinctResourcesOnSameStep(t *testing.T) {
	piRead := &proxy.PendingInteraction{
		Type:      "permission",
		StepIndex: 7,
		Action:    "read_file",
		Target:    "/etc/secret-token-a",
	}
	piWrite := &proxy.PendingInteraction{
		Type:      "permission",
		StepIndex: 7,
		Action:    "write_file",
		Target:    "/etc/secret-token-a",
	}
	piReadOther := &proxy.PendingInteraction{
		Type:        "permission",
		StepIndex:   7,
		Action:      "read_file",
		Target:      "/etc/secret-token-b",
		Description: "Read second file",
	}
	piReadSameDiffDesc := &proxy.PendingInteraction{
		Type:        "permission",
		StepIndex:   7,
		Action:      "read_file",
		Target:      "/etc/secret-token-a",
		Description: "Rephrased description must not duplicate notifications",
	}

	kRead := approvalKeyForDetails(&proxy.TrajectoryDetails{PendingInteraction: piRead})
	kWrite := approvalKeyForDetails(&proxy.TrajectoryDetails{PendingInteraction: piWrite})
	kOther := approvalKeyForDetails(&proxy.TrajectoryDetails{PendingInteraction: piReadOther})
	kSame := approvalKeyForDetails(&proxy.TrajectoryDetails{PendingInteraction: piReadSameDiffDesc})

	if kRead == "" || !strings.HasPrefix(kRead, "pi:7:permission:") {
		t.Fatalf("unexpected resource-scoped key: %q", kRead)
	}
	if strings.Contains(kRead, "secret-token") {
		t.Fatalf("approval key must not leak raw resource target: %q", kRead)
	}
	if kRead == kWrite {
		t.Fatalf("different actions on same step & target must have distinct keys: %q", kRead)
	}
	if kRead == kOther {
		t.Fatalf("different targets on same step & action must have distinct keys: %q", kRead)
	}
	if kRead != kSame {
		t.Fatalf("same (step, type, action, target) with different description should share key: %q vs %q", kRead, kSame)
	}

	// Bare PendingInteraction with no resource metadata preserves legacy key shape.
	piBare := &proxy.PendingInteraction{Type: "permission", StepIndex: 7}
	if got := pendingInteractionApprovalKey(piBare); got != "pi:7:permission" {
		t.Fatalf("bare approvalKey = %q, want %q", got, "pi:7:permission")
	}
	if got := pendingInteractionDedupKey("casc-1", piBare); got != "action:casc-1:7:permission" {
		t.Fatalf("bare dedupKey = %q, want %q", got, "action:casc-1:7:permission")
	}
}

func TestNotifyAction_SameStepDifferentResourcesNotSuppressed(t *testing.T) {
	sender := &presenceRecordingSender{}
	n := NewNotifier(config.NotificationConfig{Enabled: true})
	n.senders = []NotificationSender{sender}

	pi1 := &proxy.PendingInteraction{
		Type:      "permission",
		StepIndex: 4,
		Action:    "read_file",
		Target:    "/tmp/first.txt",
	}
	pi2 := &proxy.PendingInteraction{
		Type:      "permission",
		StepIndex: 4,
		Action:    "read_file",
		Target:    "/tmp/second.txt",
	}

	if err := n.NotifyAction("casc-same-step", "Refactor", pi1); err != nil {
		t.Fatalf("NotifyAction pi1: %v", err)
	}
	if err := n.NotifyAction("casc-same-step", "Refactor", pi2); err != nil {
		t.Fatalf("NotifyAction pi2: %v", err)
	}
	// Exact duplicate of pi2 must still be suppressed by dedup.
	if err := n.NotifyAction("casc-same-step", "Refactor", pi2); err != nil {
		t.Fatalf("NotifyAction pi2 dup: %v", err)
	}

	if got := sender.count(); got != 2 {
		t.Fatalf("expected 2 pushes for 2 distinct resources on the same step (and 1 dup suppressed), got %d", got)
	}
}

func TestApprovalDismissKeyMatches_ResourceScopedAndCoarseCompat(t *testing.T) {
	k1 := pendingInteractionApprovalKey(&proxy.PendingInteraction{
		Type: "permission", StepIndex: 5, Action: "read_file", Target: "/a",
	})
	k2 := pendingInteractionApprovalKey(&proxy.PendingInteraction{
		Type: "permission", StepIndex: 5, Action: "read_file", Target: "/b",
	})
	k50 := pendingInteractionApprovalKey(&proxy.PendingInteraction{
		Type: "permission", StepIndex: 50, Action: "read_file", Target: "/a",
	})

	if !approvalDismissKeyMatches(k1, k1) {
		t.Fatalf("exact match failed for %q", k1)
	}
	if approvalDismissKeyMatches(k2, k1) {
		t.Fatalf("resource-scoped dismiss key %q must not cancel sibling resource %q", k1, k2)
	}
	if !approvalDismissKeyMatches(k1, "pi:5:permission") {
		t.Fatalf("coarse legacy dismiss key should match %q", k1)
	}
	if approvalDismissKeyMatches(k50, "pi:5:permission") {
		t.Fatalf("coarse dismiss key pi:5:permission must not match step 50 (%q)", k50)
	}
	if approvalDismissKeyMatches(k1, "pi:5") {
		t.Fatalf("partial prefix pi:5 must not match %q", k1)
	}

	// Verify deferred approval for sibling resource survives when resource 1 is dismissed specifically.
	sender := &presenceRecordingSender{}
	n := NewNotifier(config.NotificationConfig{Enabled: true})
	n.senders = []NotificationSender{sender}
	delay := 60
	desktopMute := true
	muteApprovals := true
	_, _ = n.UpdateAlertPreferences(AlertPreferencesPatch{
		DesktopActiveMute:           &desktopMute,
		DesktopActiveMuteApprovals:  &muteApprovals,
		DesktopApprovalDelaySeconds: &delay,
	})
	n.SetDesktopPresenceDetector(NewDesktopPresenceDetectorWithProbe(func() DesktopPresenceSnapshot {
		return DesktopPresenceSnapshot{
			Supported:               true,
			IdleDuration:            time.Second,
			ForegroundSupported:     true,
			ForegroundApp:           "Antigravity",
			ForegroundIsAntigravity: true,
		}
	}))

	_ = n.NotifyAction("casc-defer-res", "Task", &proxy.PendingInteraction{
		Type: "permission", StepIndex: 5, Action: "read_file", Target: "/a",
	})
	_ = n.NotifyAction("casc-defer-res", "Task", &proxy.PendingInteraction{
		Type: "permission", StepIndex: 5, Action: "read_file", Target: "/b",
	})
	if err := n.NotifyDismissApproval("casc-defer-res", k1); err != nil {
		t.Fatalf("NotifyDismissApproval k1: %v", err)
	}
	if !n.HasDeferredApprovals() {
		t.Fatalf("expected sibling deferred approval %q to remain pending after dismissing %q", k2, k1)
	}
	if err := n.NotifyDismissApproval("casc-defer-res", k2); err != nil {
		t.Fatalf("NotifyDismissApproval k2: %v", err)
	}
	if n.HasDeferredApprovals() {
		t.Fatalf("expected all deferred approvals cleared after dismissing %q", k2)
	}
}
