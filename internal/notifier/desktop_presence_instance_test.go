package notifier

import (
	"sync"
	"testing"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/proxy"
)

const (
	primaryBundle = "/Applications/Antigravity.app"
	workBundle    = "/Users/a/Library/Application Support/Antigravity work/Runtimes.noindex/Antigravity work.app"
)

func TestParseDarwinLSAppInfoPID(t *testing.T) {
	raw := `"Antigravity" ASN:0x0-0x1d01d:
    bundleID="com.google.antigravity"
    bundle path="/Applications/Antigravity.app"
    executable path="/Applications/Antigravity.app/Contents/MacOS/Antigravity"
    pid = 2416 type="Foreground" flavor=3 Version="1.0" fileType="APPL"`
	if got := parseDarwinLSAppInfoPID(raw); got != 2416 {
		t.Fatalf("parseDarwinLSAppInfoPID = %d, want 2416", got)
	}
	if got := parseDarwinLSAppInfoPID(`"pid"=77`); got != 77 {
		t.Fatalf("quoted form: got %d", got)
	}
	if got := parseDarwinLSAppInfoPID(`parentpid = 12 bundleID="x"`); got != 0 {
		t.Fatalf("must not read parentpid, got %d", got)
	}
	if got := parseDarwinLSAppInfoPID(""); got != 0 {
		t.Fatalf("empty: got %d", got)
	}
}

func TestForegroundIsOwnAntigravity(t *testing.T) {
	agy := func(bundlePath string, pid int) DesktopPresenceSnapshot {
		return DesktopPresenceSnapshot{
			Supported: true, ForegroundSupported: true, ForegroundIsAntigravity: true,
			ForegroundApp: "Antigravity", ForegroundBundlePath: bundlePath, ForegroundPID: pid,
		}
	}
	workID := proxy.DesktopAppIdentity{BundlePath: workBundle, AncestorPIDs: []int{5100}}

	cases := []struct {
		name string
		snap DesktopPresenceSnapshot
		id   *proxy.DesktopAppIdentity // nil: no resolver registered
		want bool
	}{
		{"no resolver keeps bundle-id behavior", agy(primaryBundle, 2416), nil, true},
		{"empty identity keeps bundle-id behavior", agy(primaryBundle, 2416), &proxy.DesktopAppIdentity{}, true},
		{"own instance by pid", agy(workBundle, 5100), &workID, true},
		{"other instance by pid", agy(primaryBundle, 2416), &workID, false},
		{"same bundle, other instance (open -n)", agy(workBundle, 5200), &workID, false},
		{"own instance by bundle path when pid unknown", agy(workBundle, 0), &workID, true},
		{"bundle path ignores case", agy("/users/a/library/application support/antigravity work/runtimes.noindex/antigravity work.app/", 0), &proxy.DesktopAppIdentity{BundlePath: workBundle}, true},
		{"other instance by bundle path", agy(primaryBundle, 0), &proxy.DesktopAppIdentity{BundlePath: workBundle}, false},
		{"nothing comparable falls back", agy("", 0), &workID, true},
		{"non-antigravity app stays false", DesktopPresenceSnapshot{Supported: true, ForegroundSupported: true, ForegroundApp: "Chrome"}, &workID, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			n := NewNotifierWithSender(config.NotificationConfig{}, &presenceRecordingSender{})
			defer n.CloseDeferredApprovals()
			if tc.id != nil {
				id := *tc.id
				n.SetUpstreamAppIdentityResolver(func() proxy.DesktopAppIdentity { return id })
			}
			if got := n.foregroundIsOwnAntigravity(tc.snap); got != tc.want {
				t.Fatalf("foregroundIsOwnAntigravity = %v, want %v", got, tc.want)
			}
		})
	}
}

// Two gateways on one Mac: the user works in the primary Antigravity window, and the "work" profile's
// gateway gets an approval. It must reach the phone at once instead of being deferred as if the user
// were looking at it; once the work window is in front, the usual deferral applies.
func TestApprovalNotDeferredWhileAnotherInstanceIsInFront(t *testing.T) {
	t.Setenv("MGY_DESKTOP_ACTIVE_MUTE", "")
	t.Setenv("MGY_DESKTOP_IDLE_SECONDS", "")
	t.Setenv("MGY_DESKTOP_ACTIVE_MUTE_APPROVALS", "")
	t.Setenv("MGY_DESKTOP_APPROVAL_DELAY_SECONDS", "")

	sender := &presenceRecordingSender{}
	n := NewNotifierWithSender(config.NotificationConfig{Enabled: true}, sender)
	defer n.CloseDeferredApprovals()

	var mu sync.Mutex
	snap := DesktopPresenceSnapshot{
		Supported: true, IdleDuration: 2 * time.Second,
		ForegroundSupported: true, ForegroundIsAntigravity: true, ForegroundApp: "Antigravity",
		ForegroundBundlePath: primaryBundle, ForegroundPID: 2416,
	}
	n.SetDesktopPresenceDetector(NewDesktopPresenceDetectorWithProbe(func() DesktopPresenceSnapshot {
		mu.Lock()
		defer mu.Unlock()
		return snap
	}))
	n.SetUpstreamCLIChecker(func() bool { return false })
	n.SetUpstreamAppIdentityResolver(func() proxy.DesktopAppIdentity {
		return proxy.DesktopAppIdentity{BundlePath: workBundle, AncestorPIDs: []int{5100}}
	})
	n.SetApprovalPendingVerifier(func(string, string) (bool, *proxy.TrajectoryDetails) { return true, nil })

	enable, idleSec, mute, delay := true, 60, true, 60
	if _, err := n.UpdateAlertPreferences(AlertPreferencesPatch{
		DesktopActiveMute: &enable, DesktopIdleSeconds: &idleSec,
		DesktopActiveMuteApprovals: &mute, DesktopApprovalDelaySeconds: &delay,
	}); err != nil {
		t.Fatal(err)
	}

	_ = n.NotifyAction("casc-other", "Work task", &proxy.PendingInteraction{StepIndex: 1, Type: "run_command", Target: "ls"})
	if sender.count() != 1 || n.HasDeferredApprovals() {
		t.Fatalf("approval must be delivered while another instance is in front (sent=%d deferred=%v)", sender.count(), n.HasDeferredApprovals())
	}
	if _, fg, _, _ := n.evaluateLiveActivityDesktopRoutine(); fg {
		t.Fatalf("Live Activity cadence must not treat another instance as this gateway's foreground")
	}

	mu.Lock()
	snap.ForegroundBundlePath, snap.ForegroundPID = workBundle, 5100
	mu.Unlock()
	_ = n.NotifyAction("casc-own", "Work task 2", &proxy.PendingInteraction{StepIndex: 2, Type: "run_command", Target: "pwd"})
	if sender.count() != 1 || !n.HasDeferredApprovals() {
		t.Fatalf("approval must be deferred while this gateway's own window is in front (sent=%d deferred=%v)", sender.count(), n.HasDeferredApprovals())
	}
	if _, fg, _, _ := n.evaluateLiveActivityDesktopRoutine(); !fg {
		t.Fatalf("Live Activity cadence should see this gateway's own window in front")
	}
}

func TestForegroundIsOwnAntigravityShortCircuitsResolver(t *testing.T) {
	sender := &presenceRecordingSender{}
	n := NewNotifierWithSender(config.NotificationConfig{Enabled: true}, sender)
	defer n.CloseDeferredApprovals()

	resolveCalls := 0
	n.SetUpstreamAppIdentityResolver(func() proxy.DesktopAppIdentity {
		resolveCalls++
		return proxy.DesktopAppIdentity{BundlePath: workBundle, AncestorPIDs: []int{5100}}
	})

	// Windows-like snapshot (no PID, no bundle path): must short-circuit without invoking resolver.
	winSnap := DesktopPresenceSnapshot{
		Supported: true, IdleDuration: 2 * time.Second,
		ForegroundSupported: true, ForegroundIsAntigravity: true, ForegroundApp: "Antigravity.exe",
	}
	if !n.foregroundIsOwnAntigravity(winSnap) {
		t.Fatalf("expected true fallback for snapshot without PID or bundle path")
	}
	n.SetDesktopPresenceDetector(NewDesktopPresenceDetectorWithProbe(func() DesktopPresenceSnapshot {
		return winSnap
	}))
	if _, fg, _, _ := n.evaluateLiveActivityDesktopRoutine(); !fg {
		t.Fatalf("expected foreground=true on Windows-like snapshot")
	}
	if resolveCalls != 0 {
		t.Fatalf("expected 0 resolver calls when snapshot has no PID/bundle path, got %d", resolveCalls)
	}

	// Idle macOS snapshot (!active): evaluateOwnPresence must skip resolver since callers bail out on !active.
	idleSnap := DesktopPresenceSnapshot{
		Supported: true, IdleDuration: 120 * time.Second,
		ForegroundSupported: true, ForegroundIsAntigravity: true, ForegroundApp: "Antigravity",
		ForegroundBundlePath: primaryBundle, ForegroundPID: 2416,
	}
	det := NewDesktopPresenceDetectorWithProbe(func() DesktopPresenceSnapshot { return idleSnap })
	active, _, _, _, _, _, _ := n.evaluateOwnPresence(det, 60*time.Second)
	if active {
		t.Fatalf("expected active=false for idle snapshot")
	}
	if resolveCalls != 0 {
		t.Fatalf("expected 0 resolver calls for idle snapshot, got %d", resolveCalls)
	}
}
