package notifier

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/proxy"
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
	t.Setenv("MGY_DESKTOP_ACTIVE_MUTE", "")
	t.Setenv("MGY_DESKTOP_IDLE_SECONDS", "")
	t.Setenv("MGY_DESKTOP_ACTIVE_MUTE_APPROVALS", "")
	t.Setenv("MGY_DESKTOP_APPROVAL_DELAY_SECONDS", "")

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
	if got.DesktopApprovalDelaySeconds != defaultDesktopApprovalDelaySeconds {
		t.Fatalf("expected DesktopApprovalDelaySeconds=%d, got %d", defaultDesktopApprovalDelaySeconds, got.DesktopApprovalDelaySeconds)
	}

	mute := true
	idle := 180
	muteApprovals := true
	delay := 0
	updated, err := store.Update(AlertPreferencesPatch{
		DesktopActiveMute:           &mute,
		DesktopIdleSeconds:          &idle,
		DesktopActiveMuteApprovals:  &muteApprovals,
		DesktopApprovalDelaySeconds: &delay,
	})
	if err != nil {
		t.Fatalf("Update failed: %v", err)
	}
	if !updated.DesktopActiveMute || updated.DesktopIdleSeconds != 180 || !updated.DesktopActiveMuteApprovals || updated.DesktopApprovalDelaySeconds != 0 {
		t.Fatalf("unexpected updated prefs: %+v", updated)
	}

	reloaded := NewAlertPreferencesStore(path).Get()
	if !reloaded.DesktopActiveMute || reloaded.DesktopIdleSeconds != 180 || !reloaded.DesktopActiveMuteApprovals || reloaded.DesktopApprovalDelaySeconds != 0 {
		t.Fatalf("expected persisted desktop mute prefs (including explicit delay=0), got %+v", reloaded)
	}

	// Ensure runtime-only desktop_presence_supported / desktop_foreground_supported are never persisted to disk.
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile failed: %v", err)
	}
	var diskMap map[string]any
	if err := json.Unmarshal(raw, &diskMap); err != nil {
		t.Fatalf("Unmarshal persisted prefs failed: %v", err)
	}
	if _, exists := diskMap["desktop_presence_supported"]; exists {
		t.Fatalf("expected desktop_presence_supported omitted from disk JSON, got %s", string(raw))
	}
	if _, exists := diskMap["desktop_foreground_supported"]; exists {
		t.Fatalf("expected desktop_foreground_supported omitted from disk JSON, got %s", string(raw))
	}
	if _, exists := diskMap["desktop_approval_delay_seconds"]; !exists {
		t.Fatalf("expected desktop_approval_delay_seconds persisted even when 0, got %s", string(raw))
	}

	// Legacy JSON without desktop_approval_delay_seconds must default cleanly to 30s.
	legacyPath := filepath.Join(t.TempDir(), "legacy_prefs.json")
	if err := os.WriteFile(legacyPath, []byte(`{"desktop_active_mute":true,"desktop_active_mute_approvals":true}`), 0600); err != nil {
		t.Fatalf("WriteFile legacy failed: %v", err)
	}
	legacyLoaded := NewAlertPreferencesStore(legacyPath).Get()
	if legacyLoaded.DesktopApprovalDelaySeconds != defaultDesktopApprovalDelaySeconds {
		t.Fatalf("expected legacy JSON to default DesktopApprovalDelaySeconds=%d, got %d", defaultDesktopApprovalDelaySeconds, legacyLoaded.DesktopApprovalDelaySeconds)
	}
}

func TestDesktopIdleSecondsClamping(t *testing.T) {
	cases := []struct {
		in   int
		want int
	}{
		{-100, defaultDesktopIdleSeconds},
		{0, defaultDesktopIdleSeconds},
		{1, minDesktopIdleSeconds},
		{9, minDesktopIdleSeconds},
		{10, 10},
		{45, 45},
		{3600, 3600},
		{9999, maxDesktopIdleSeconds},
	}
	for _, tc := range cases {
		if got := clampDesktopIdleSeconds(tc.in); got != tc.want {
			t.Errorf("clampDesktopIdleSeconds(%d) = %d, want %d", tc.in, got, tc.want)
		}
	}

	t.Setenv("MGY_DESKTOP_IDLE_SECONDS", "5")
	if got := DefaultDesktopIdleSeconds(); got != minDesktopIdleSeconds {
		t.Fatalf("DefaultDesktopIdleSeconds(5) = %d, want %d", got, minDesktopIdleSeconds)
	}
	t.Setenv("MGY_DESKTOP_IDLE_SECONDS", "99999")
	if got := DefaultDesktopIdleSeconds(); got != maxDesktopIdleSeconds {
		t.Fatalf("DefaultDesktopIdleSeconds(99999) = %d, want %d", got, maxDesktopIdleSeconds)
	}
	t.Setenv("MGY_DESKTOP_IDLE_SECONDS", "not-a-number")
	if got := DefaultDesktopIdleSeconds(); got != defaultDesktopIdleSeconds {
		t.Fatalf("DefaultDesktopIdleSeconds(invalid) = %d, want %d", got, defaultDesktopIdleSeconds)
	}
}

func TestDesktopPresenceParsersAndCacheTTL(t *testing.T) {
	// Darwin HIDIdleTime parser
	if d, ok := parseDarwinHIDIdleTime(`    | | "HIDIdleTime" = 4250000000`); !ok || d != 4250*time.Millisecond {
		t.Fatalf("parseDarwinHIDIdleTime valid failed: (%v, %v)", d, ok)
	}
	if _, ok := parseDarwinHIDIdleTime(`no idle time here`); ok {
		t.Fatalf("expected parseDarwinHIDIdleTime to fail on missing key")
	}

	// Darwin lock parsers (both IOConsoleLocked and IOConsoleUsers/CGSSessionScreenIsLocked)
	if !parseDarwinScreenLocked(`"IOConsoleLocked" = Yes`) {
		t.Fatalf("expected IOConsoleLocked=Yes to report locked")
	}
	if !parseDarwinScreenLocked(`"IOConsoleUsers" = ({"CGSSessionScreenIsLocked"=Yes})`) {
		t.Fatalf("expected CGSSessionScreenIsLocked=Yes to report locked")
	}
	if !parseDarwinScreenLocked(`"CGSSessionScreenIsLocked" = 1`) {
		t.Fatalf("expected CGSSessionScreenIsLocked=1 to report locked")
	}
	if parseDarwinScreenLocked(`"IOConsoleLocked" = No\n"IOConsoleUsers" = ({"kCGSSessionOnConsoleKey"=Yes})`) {
		t.Fatalf("expected unlocked Root snippet to report unlocked")
	}

	// Windows input desktop name lock classifier
	if parseWindowsDesktopNameLocked("Default") || parseWindowsDesktopNameLocked("default") || parseWindowsDesktopNameLocked("") {
		t.Fatalf("expected Default/empty desktop name to report unlocked")
	}
	if !parseWindowsDesktopNameLocked("Winlogon") || !parseWindowsDesktopNameLocked("Screen-saver") {
		t.Fatalf("expected Winlogon/Screen-saver desktop names to report locked")
	}

	// Cache TTL behavior
	cur := time.Date(2026, 12, 7, 14, 0, 0, 0, time.UTC)
	calls := 0
	det := &DesktopPresenceDetector{
		probe: func() DesktopPresenceSnapshot {
			calls++
			return DesktopPresenceSnapshot{Supported: true, IdleDuration: time.Duration(calls) * time.Second}
		},
		now:      func() time.Time { return cur },
		cacheTTL: 3 * time.Second,
	}

	s1 := det.Snapshot()
	if calls != 1 || s1.IdleDuration != 1*time.Second {
		t.Fatalf("first snapshot unexpected: calls=%d snap=%+v", calls, s1)
	}
	cur = cur.Add(2 * time.Second)
	s2 := det.Snapshot()
	if calls != 1 || s2.IdleDuration != 1*time.Second {
		t.Fatalf("expected cached snapshot within TTL: calls=%d snap=%+v", calls, s2)
	}
	cur = cur.Add(2 * time.Second) // total 4s >= 3s TTL
	s3 := det.Snapshot()
	if calls != 2 || s3.IdleDuration != 2*time.Second {
		t.Fatalf("expected refreshed snapshot after TTL: calls=%d snap=%+v", calls, s3)
	}
}

func TestDesktopActivePushSuppressionBehavior(t *testing.T) {
	t.Setenv("MGY_DESKTOP_ACTIVE_MUTE", "")
	t.Setenv("MGY_DESKTOP_IDLE_SECONDS", "")
	t.Setenv("MGY_DESKTOP_ACTIVE_MUTE_APPROVALS", "")

	cfg := config.NotificationConfig{Enabled: true}
	sender := &presenceRecordingSender{}
	n := NewNotifierWithSender(cfg, sender)

	var webEvents []string
	n.SetWebAlertSink(func(kind, cascadeID, title, body string) {
		webEvents = append(webEvents, kind+":"+title)
	})

	relaySender := &presenceRecordingSender{}
	n.EnableHubRelay(relaySender, nil, nil)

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

	// 1. Desktop active (idle 5s < 60s, unlocked) -> suppresses mobile completion & approval,
	// keeps silent dismiss, web alert sink, and Hub relay forwarding intact.
	snap = DesktopPresenceSnapshot{Supported: true, ScreenLocked: false, IdleDuration: 5 * time.Second}
	if err := n.sendToAll(context.Background(), PushPayload{Category: "antigravity_complete", Title: "Done"}); err != nil {
		t.Fatalf("sendToAll complete err: %v", err)
	}
	if err := n.sendToAll(context.Background(), PushPayload{Category: "antigravity_action", Title: "Approve"}); err != nil {
		t.Fatalf("sendToAll action err: %v", err)
	}
	if sender.count() != 0 {
		t.Fatalf("expected 0 mobile pushes while desktop active, got %d", sender.count())
	}
	if len(webEvents) != 2 {
		t.Fatalf("expected web alert sink to receive both events while mobile muted, got %v", webEvents)
	}
	if relaySender.count() != 2 {
		t.Fatalf("expected hubRelaySender to stay exempt from local mobile mute, got %d", relaySender.count())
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

	// 5. Unsupported / headless host -> fail-open, delivers all pushes and reports capability false.
	snap = DesktopPresenceSnapshot{Supported: false}
	_ = n.sendToAll(context.Background(), PushPayload{Category: "antigravity_complete", Title: "Headless"})
	if sender.count() != 5 {
		t.Fatalf("expected fail-open push on unsupported host, got total=%d", sender.count())
	}
	apiPrefs := n.AlertPreferencesWithCapabilities()
	if apiPrefs.DesktopPresenceSupported == nil || *apiPrefs.DesktopPresenceSupported {
		t.Fatalf("expected DesktopPresenceSupported=false on unsupported host, got %v", apiPrefs.DesktopPresenceSupported)
	}

	snap = DesktopPresenceSnapshot{Supported: true, IdleDuration: 5 * time.Second}
	apiPrefs = n.AlertPreferencesWithCapabilities()
	if apiPrefs.DesktopPresenceSupported == nil || !*apiPrefs.DesktopPresenceSupported {
		t.Fatalf("expected DesktopPresenceSupported=true on supported host, got %v", apiPrefs.DesktopPresenceSupported)
	}
}

func TestDesktopActiveMuteLiveActivityStart(t *testing.T) {
	t.Setenv("MGY_DESKTOP_ACTIVE_MUTE", "")
	t.Setenv("MGY_DESKTOP_IDLE_SECONDS", "")
	t.Setenv("MGY_DESKTOP_ACTIVE_MUTE_APPROVALS", "")

	var (
		mu       sync.Mutex
		requests []APNsLiveActivityRequest
	)
	relaySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req APNsLiveActivityRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err == nil {
			mu.Lock()
			requests = append(requests, req)
			mu.Unlock()
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"status":200}`))
	}))
	defer relaySrv.Close()

	store, err := NewPushDeviceStore(filepath.Join(t.TempDir(), "push_devices.json"))
	if err != nil {
		t.Fatalf("NewPushDeviceStore failed: %v", err)
	}
	if err := store.UpsertLiveActivityStartToken("dev-1", "ios", strings.Repeat("ab", 32), "production", nil); err != nil {
		t.Fatalf("UpsertLiveActivityStartToken failed: %v", err)
	}
	apns := NewAPNsRelayClient(relaySrv.URL, store)

	n := NewNotifier(config.NotificationConfig{})
	n.SetAlertPreferencesStore(NewAlertPreferencesStore(filepath.Join(t.TempDir(), "prefs.json")))
	n.AttachAPNsClient(apns, true)

	snap := DesktopPresenceSnapshot{Supported: true, ScreenLocked: false, IdleDuration: 5 * time.Second}
	n.SetDesktopPresenceDetector(NewDesktopPresenceDetectorWithProbe(func() DesktopPresenceSnapshot {
		return snap
	}))

	enable := true
	idleSec := 60
	muteApprovals := false
	if _, err := n.UpdateAlertPreferences(AlertPreferencesPatch{
		DesktopActiveMute:          &enable,
		DesktopIdleSeconds:         &idleSec,
		DesktopActiveMuteApprovals: &muteApprovals,
	}); err != nil {
		t.Fatalf("UpdateAlertPreferences failed: %v", err)
	}

	disp := n.LiveActivity()
	if disp == nil {
		t.Fatalf("expected LiveActivityDispatcher wired on Notifier")
	}
	curTime := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	disp.nowFunc = func() time.Time { return curTime }

	runningDetails := &proxy.TrajectoryDetails{
		CascadeID:  "casc-mute-1",
		Title:      "Build Feature",
		Status:     "CASCADE_RUN_STATUS_RUNNING",
		TotalSteps: 2,
	}

	// 1. Desktop active + routine running task -> suppresses Push-to-Start and does not mark started.
	disp.SyncFromDetails(context.Background(), runningDetails)
	mu.Lock()
	if len(requests) != 0 {
		mu.Unlock()
		t.Fatalf("expected 0 Live Activity requests while desktop active, got %+v", requests)
	}
	mu.Unlock()

	// 2. Desktop becomes locked mid-task (after >15s run age) -> next SyncFromDetails seamlessly fires Push-to-Start!
	snap = DesktopPresenceSnapshot{Supported: true, ScreenLocked: true, IdleDuration: 2 * time.Second}
	curTime = curTime.Add(16 * time.Second)
	disp.SyncFromDetails(context.Background(), runningDetails)
	mu.Lock()
	if len(requests) != 1 || requests[0].Event != "start" {
		mu.Unlock()
		t.Fatalf("expected Push-to-Start once desktop locked, got %+v", requests)
	}
	mu.Unlock()

	// 3. Once a Live Activity update token is registered, desktop becoming active again pauses
	//    routine priority=5 progress updates while preserving critical WAITING_APPROVAL & end,
	//    and locking the desktop again immediately resyncs the missed routine progress.
	if err := store.UpsertLiveActivityToken("dev-1", "ios", "casc-mute-1", strings.Repeat("cd", 32), "production"); err != nil {
		t.Fatalf("UpsertLiveActivityToken failed: %v", err)
	}
	snap = DesktopPresenceSnapshot{Supported: true, ScreenLocked: false, IdleDuration: 1 * time.Second}
	curTime = curTime.Add(90 * time.Second)
	updatedDetails := &proxy.TrajectoryDetails{
		CascadeID:  "casc-mute-1",
		Title:      "Build Feature",
		Status:     "CASCADE_RUN_STATUS_RUNNING",
		TotalSteps: 4,
	}
	disp.SyncFromDetails(context.Background(), updatedDetails)
	mu.Lock()
	if len(requests) != 1 {
		mu.Unlock()
		t.Fatalf("expected routine priority=5 update to be paused while desktop active, got %+v", requests)
	}
	mu.Unlock()

	// 3b. Desktop locks again -> immediately resyncs missed step 4 even past medium backoff window.
	snap = DesktopPresenceSnapshot{Supported: true, ScreenLocked: true, IdleDuration: 2 * time.Second}
	curTime = curTime.Add(10 * time.Second)
	disp.SyncFromDetails(context.Background(), updatedDetails)
	mu.Lock()
	if len(requests) != 2 || requests[1].Event != "update" || requests[1].ContentState.StepCount != 4 {
		mu.Unlock()
		t.Fatalf("expected immediate routine resync once desktop locked, got %+v", requests)
	}
	mu.Unlock()

	// 3c. Desktop becomes active again, but EndSession MUST still pass so cards transition to
	//     COMPLETED immediately and then auto-dismiss (never stalled by DesktopActiveMute).
	snap = DesktopPresenceSnapshot{Supported: true, ScreenLocked: false, IdleDuration: 1 * time.Second}
	curTime = curTime.Add(10 * time.Second)
	disp.EndSession(context.Background(), "casc-mute-1", "Build Feature", "COMPLETED", 4)
	mu.Lock()
	if len(requests) != 3 || requests[2].Event != "update" || requests[2].ContentState.Status != "COMPLETED" {
		mu.Unlock()
		t.Fatalf("expected Live Activity retained COMPLETED update to pass while desktop active, got %+v", requests)
	}
	mu.Unlock()
	if !disp.DismissRetainedSession(context.Background(), "casc-mute-1", curTime) {
		t.Fatalf("expected retained session to dismiss immediately on read-sync while desktop active")
	}
	mu.Lock()
	if len(requests) != 4 || requests[3].Event != "end" {
		mu.Unlock()
		t.Fatalf("expected Live Activity end to pass while desktop active, got %+v", requests)
	}
	mu.Unlock()

	// 4. Desktop active + pending approval + DesktopActiveMuteApprovals=false -> Push-to-Start allowed.
	approvalDetails := &proxy.TrajectoryDetails{
		CascadeID:  "casc-mute-approval",
		Title:      "Run Migration",
		Status:     "CASCADE_RUN_STATUS_WAITING_FOR_USER",
		TotalSteps: 3,
		PendingInteraction: &proxy.PendingInteraction{
			StepIndex: 2,
			Type:      "run_command",
		},
	}
	curTime = curTime.Add(10 * time.Second)
	disp.SyncFromDetails(context.Background(), approvalDetails)
	mu.Lock()
	if len(requests) != 5 || requests[4].Event != "start" {
		mu.Unlock()
		t.Fatalf("expected approval Push-to-Start allowed when DesktopActiveMuteApprovals=false, got %+v", requests)
	}
	mu.Unlock()

	// 5. Desktop active + pending approval + DesktopActiveMuteApprovals=true -> Push-to-Start suppressed.
	muteApprovals = true
	if _, err := n.UpdateAlertPreferences(AlertPreferencesPatch{
		DesktopActiveMuteApprovals: &muteApprovals,
	}); err != nil {
		t.Fatalf("UpdateAlertPreferences failed: %v", err)
	}
	approvalDetails2 := &proxy.TrajectoryDetails{
		CascadeID:  "casc-mute-approval-2",
		Title:      "Run Migration 2",
		Status:     "CASCADE_RUN_STATUS_WAITING_FOR_USER",
		TotalSteps: 3,
		PendingInteraction: &proxy.PendingInteraction{
			StepIndex: 2,
			Type:      "run_command",
		},
	}
	curTime = curTime.Add(10 * time.Second)
	disp.SyncFromDetails(context.Background(), approvalDetails2)
	mu.Lock()
	if len(requests) != 5 {
		mu.Unlock()
		t.Fatalf("expected approval Push-to-Start suppressed when DesktopActiveMuteApprovals=true, got %+v", requests)
	}
	mu.Unlock()

	// 6. CleanupStaleTracks prunes aged desktopMuteLoggedAt entries even when EndSession is never called.
	disp.mu.Lock()
	_, loggedBefore := disp.desktopMuteLoggedAt["casc-mute-approval-2"]
	disp.mu.Unlock()
	if !loggedBefore {
		t.Fatalf("expected desktopMuteLoggedAt to record suppressed cascade")
	}
	curTime = curTime.Add(30 * time.Minute)
	disp.CleanupStaleTracks(1 * time.Hour)
	disp.mu.Lock()
	_, loggedWithinTTL := disp.desktopMuteLoggedAt["casc-mute-approval-2"]
	disp.mu.Unlock()
	if !loggedWithinTTL {
		t.Fatalf("expected desktopMuteLoggedAt entry within maxAge to be retained")
	}
	curTime = curTime.Add(31 * time.Minute)
	disp.CleanupStaleTracks(1 * time.Hour)
	disp.mu.Lock()
	_, loggedAfterTTL := disp.desktopMuteLoggedAt["casc-mute-approval-2"]
	disp.mu.Unlock()
	if loggedAfterTTL {
		t.Fatalf("expected aged desktopMuteLoggedAt entry to be pruned by CleanupStaleTracks")
	}
}

func TestDesktopForegroundParsersAndApprovalDelayClamping(t *testing.T) {
	// Delay clamping
	delayCases := []struct {
		in   int
		want int
	}{
		{-5, defaultDesktopApprovalDelaySeconds},
		{0, 0},
		{15, 15},
		{30, 30},
		{600, 600},
		{999, maxDesktopApprovalDelaySeconds},
	}
	for _, tc := range delayCases {
		if got := clampDesktopApprovalDelaySeconds(tc.in); got != tc.want {
			t.Errorf("clampDesktopApprovalDelaySeconds(%d) = %d, want %d", tc.in, got, tc.want)
		}
	}

	t.Setenv("MGY_DESKTOP_APPROVAL_DELAY_SECONDS", "0")
	if got := DefaultDesktopApprovalDelaySeconds(); got != 0 {
		t.Fatalf("expected env delay=0 preserved, got %d", got)
	}
	t.Setenv("MGY_DESKTOP_APPROVAL_DELAY_SECONDS", "120")
	if got := DefaultDesktopApprovalDelaySeconds(); got != 120 {
		t.Fatalf("expected env delay=120, got %d", got)
	}

	// Darwin lsappinfo parser
	if asn := parseDarwinLSAppInfoFrontASN("ASN:0x0-0xa6da6d:\n"); asn != "ASN:0x0-0xa6da6d:" {
		t.Fatalf("unexpected ASN: %q", asn)
	}
	sampleInfo := `"Antigravity" ASN:0x0-0xa6da6d: (in front)
    bundleID="com.google.antigravity"
    bundle path="/Applications/Antigravity.app"
    executable path="/Applications/Antigravity.app/Contents/MacOS/Antigravity"`
	bid, name, bp, ep := parseDarwinLSAppInfoDetails(sampleInfo)
	if bid != "com.google.antigravity" || name != "Antigravity" || bp != "/Applications/Antigravity.app" || !strings.HasSuffix(ep, "/Antigravity") {
		t.Fatalf("unexpected lsappinfo details: bid=%q name=%q bp=%q ep=%q", bid, name, bp, ep)
	}
	if !isDarwinAntigravityForeground(bid, name, bp, ep, "") {
		t.Fatalf("expected Antigravity.app recognized as foreground")
	}
	if isDarwinAntigravityForeground("com.google.Chrome", "Google Chrome", "/Applications/Google Chrome.app", "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome", "") {
		t.Fatalf("expected Chrome rejected")
	}
	if isDarwinAntigravityForeground("com.ghsaimo.multigravity", "Multigravity", "/Applications/Multigravity.app", "/Applications/Multigravity.app/Contents/MacOS/Multigravity", "") {
		t.Fatalf("expected Multigravity rejected (no loose substring match)")
	}
	if !isDarwinAntigravityForeground("", "CustomAgy", "/Users/me/Apps/CustomAgy.app", "/Users/me/Apps/CustomAgy.app/Contents/MacOS/CustomAgy", "/Users/me/Apps/CustomAgy.app") {
		t.Fatalf("expected custom MGY_DESKTOP_APP_PATH recognized on darwin")
	}

	// Windows foreground executable matcher
	if !isWindowsAntigravityForeground(`C:\Users\dev\AppData\Local\Programs\antigravity\Antigravity.exe`, "") {
		t.Fatalf("expected Antigravity.exe recognized on windows")
	}
	if !isWindowsAntigravityForeground(`C:\Apps\Antigravity IDE.exe`, "") {
		t.Fatalf("expected Antigravity IDE.exe recognized on windows")
	}
	if isWindowsAntigravityForeground(`C:\Users\dev\bin\mgy.exe`, "") || isWindowsAntigravityForeground(`C:\Program Files\Multigravity\Multigravity.exe`, "") {
		t.Fatalf("expected mgy.exe / Multigravity.exe rejected on windows")
	}
	if isWindowsAntigravityForeground(`C:\Program Files\Google\Chrome\Application\chrome.exe`, "") {
		t.Fatalf("expected chrome.exe rejected on windows")
	}
	if !isWindowsAntigravityForeground(`D:\Tools\MyAgy.exe`, `D:\Tools\MyAgy.exe`) {
		t.Fatalf("expected custom MGY_DESKTOP_APP_PATH recognized on windows")
	}
}

func TestDesktopForegroundApprovalDeferAndEscalation(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real-time foreground approval escalation test in short mode")
	}
	t.Setenv("MGY_DESKTOP_ACTIVE_MUTE", "")
	t.Setenv("MGY_DESKTOP_IDLE_SECONDS", "")
	t.Setenv("MGY_DESKTOP_ACTIVE_MUTE_APPROVALS", "")
	t.Setenv("MGY_DESKTOP_APPROVAL_DELAY_SECONDS", "")

	cfg := config.NotificationConfig{Enabled: true}
	sender := &presenceRecordingSender{}
	n := NewNotifierWithSender(cfg, sender)
	defer n.CloseDeferredApprovals()

	var webEvents []string
	var webMu sync.Mutex
	n.SetWebAlertSink(func(kind, cascadeID, title, body string) {
		webMu.Lock()
		webEvents = append(webEvents, kind+":"+cascadeID)
		webMu.Unlock()
	})
	relaySender := &presenceRecordingSender{}
	n.EnableHubRelay(relaySender, nil, nil)

	var (
		snapMu sync.Mutex
		snap   = DesktopPresenceSnapshot{
			Supported:               true,
			ScreenLocked:            false,
			IdleDuration:            3 * time.Second,
			ForegroundSupported:     true,
			ForegroundApp:           "Google Chrome",
			ForegroundIsAntigravity: false,
		}
		isCLI = false
	)
	n.SetDesktopPresenceDetector(NewDesktopPresenceDetectorWithProbe(func() DesktopPresenceSnapshot {
		snapMu.Lock()
		defer snapMu.Unlock()
		return snap
	}))
	n.SetUpstreamCLIChecker(func() bool {
		snapMu.Lock()
		defer snapMu.Unlock()
		return isCLI
	})

	var (
		pendingMu  sync.Mutex
		pendingMap = map[string]bool{
			"casc-fg:" + pendingInteractionApprovalKey(&proxy.PendingInteraction{StepIndex: 1, Type: "run_command", Target: "go test"}):    true,
			"casc-early:" + pendingInteractionApprovalKey(&proxy.PendingInteraction{StepIndex: 2, Type: "run_command", Target: "make"}):    true,
			"casc-done:" + pendingInteractionApprovalKey(&proxy.PendingInteraction{StepIndex: 3, Type: "run_command", Target: "pwd"}):      true,
			"casc-cli:" + pendingInteractionApprovalKey(&proxy.PendingInteraction{StepIndex: 4, Type: "run_command", Target: "git status"}): true,
			"casc-res:" + pendingInteractionApprovalKey(&proxy.PendingInteraction{StepIndex: 5, Type: "run_command", Target: "echo hi"}):   false, // already resolved before fallback fires
		}
	)
	n.SetApprovalPendingVerifier(func(cascadeID, approvalKey string) (bool, *proxy.TrajectoryDetails) {
		pendingMu.Lock()
		defer pendingMu.Unlock()
		return pendingMap[cascadeID+":"+approvalKey], nil
	})

	enable := true
	idleSec := 60
	muteApprovals := true
	delaySec := 1
	if _, err := n.UpdateAlertPreferences(AlertPreferencesPatch{
		DesktopActiveMute:           &enable,
		DesktopIdleSeconds:          &idleSec,
		DesktopActiveMuteApprovals:  &muteApprovals,
		DesktopApprovalDelaySeconds: &delaySec,
	}); err != nil {
		t.Fatalf("UpdateAlertPreferences failed: %v", err)
	}

	// 1. Desktop active, Chrome in front (Antigravity NOT foreground):
	//    - Routine completion is still muted.
	//    - Approval pushes immediately to mobile!
	_ = n.NotifyCompleted("casc-bg-done", "Build", 5)
	if sender.count() != 0 {
		t.Fatalf("expected completion still muted while desktop active in Chrome, got %d", sender.count())
	}
	_ = n.NotifyAction("casc-chrome", "Chrome Test", &proxy.PendingInteraction{StepIndex: 1, Type: "run_command", Target: "ls"})
	if sender.count() != 1 {
		t.Fatalf("expected approval delivered immediately when Antigravity is NOT in front, got %d", sender.count())
	}

	// 2. Switch Antigravity to foreground -> approval is deferred, side channels fire ONCE, timer escalates after 1s.
	snapMu.Lock()
	snap.ForegroundApp = "Antigravity"
	snap.ForegroundIsAntigravity = true
	snapMu.Unlock()

	pi1 := &proxy.PendingInteraction{StepIndex: 1, Type: "run_command", Target: "go test"}
	_ = n.NotifyAction("casc-fg", "FG Task", pi1)
	// Duplicate call while deferred must be idempotent (no duplicate web/relay event).
	_ = n.NotifyAction("casc-fg", "FG Task", pi1)
	if sender.count() != 1 {
		t.Fatalf("expected approval deferred while Antigravity in front, got %d", sender.count())
	}
	if !n.HasDeferredApprovals() {
		t.Fatalf("expected deferred approval tracked")
	}
	relayBeforeTimeout := relaySender.count()

	// Wait for 1s delayed fallback push to escalate
	deadline := time.Now().Add(3 * time.Second)
	for sender.count() < 2 && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}
	if sender.count() != 2 {
		t.Fatalf("expected delayed fallback push to fire after 1s, got count=%d", sender.count())
	}
	if relaySender.count() != relayBeforeTimeout {
		t.Fatalf("expected escalated fallback push not to re-fire hub relay side channel")
	}

	// 3. Desktop resolution cancels deferred approval AND skips redundant silent dismiss push.
	delayLong := 60
	_, _ = n.UpdateAlertPreferences(AlertPreferencesPatch{DesktopApprovalDelaySeconds: &delayLong})
	_ = n.NotifyAction("casc-done", "Quick Approve", &proxy.PendingInteraction{StepIndex: 3, Type: "run_command", Target: "pwd"})
	if !n.HasDeferredApprovals() {
		t.Fatalf("expected casc-done deferred")
	}
	_ = n.NotifyDismissApproval("casc-done", "pi:3:run_command")
	if n.HasDeferredApprovals() {
		t.Fatalf("expected casc-done cancelled on dismiss")
	}
	if sender.count() != 2 {
		t.Fatalf("expected redundant silent dismiss skipped for unpushed deferred approval, got count=%d", sender.count())
	}

	// 4. Early wakeup when user switches away from Antigravity to Chrome (agy_background).
	_ = n.NotifyAction("casc-early", "Early Wake", &proxy.PendingInteraction{StepIndex: 2, Type: "run_command", Target: "make"})
	if sender.count() != 2 {
		t.Fatalf("expected casc-early deferred initially, got %d", sender.count())
	}
	snapMu.Lock()
	snap.ForegroundApp = "Google Chrome"
	snap.ForegroundIsAntigravity = false
	snapMu.Unlock()
	n.CheckDeferredApprovals()
	if sender.count() != 3 {
		t.Fatalf("expected early wakeup when Antigravity left foreground, got %d", sender.count())
	}

	// 5. CLI upstream fallback: even when Antigravity GUI is NOT foreground, CLI upstream defers on desktop activity.
	snapMu.Lock()
	isCLI = true
	snapMu.Unlock()
	_ = n.NotifyAction("casc-cli", "CLI Task", &proxy.PendingInteraction{StepIndex: 4, Type: "run_command", Target: "git status"})
	if sender.count() != 3 {
		t.Fatalf("expected CLI upstream to defer approval on active desktop, got %d", sender.count())
	}
	// Locking screen triggers immediate early wakeup.
	snapMu.Lock()
	snap.ScreenLocked = true
	snapMu.Unlock()
	n.CheckDeferredApprovals()
	if sender.count() != 4 {
		t.Fatalf("expected lock screen early wakeup for CLI deferred approval, got %d", sender.count())
	}

	// 6. Real-time verifier prevents stale fallback push if approval was already resolved just before firing.
	snapMu.Lock()
	isCLI = false
	snap.ScreenLocked = false
	snap.ForegroundIsAntigravity = true
	snapMu.Unlock()
	delayShort := 1
	_, _ = n.UpdateAlertPreferences(AlertPreferencesPatch{DesktopApprovalDelaySeconds: &delayShort})
	_ = n.NotifyAction("casc-res", "Already Resolved", &proxy.PendingInteraction{StepIndex: 5, Type: "run_command", Target: "echo hi"})
	time.Sleep(1300 * time.Millisecond)
	if sender.count() != 4 {
		t.Fatalf("expected verifier to drop already-resolved deferred approval, got %d", sender.count())
	}

	// 7. Hub DispatchForwardedPush must NEVER suppress remote-node approvals due to Hub local Antigravity foreground.
	if err := n.DispatchForwardedPush(context.Background(), PushPayload{
		Category:  "antigravity_action",
		CascadeID: "remote-node-casc",
		Title:     "Remote Approve",
	}); err != nil {
		t.Fatalf("DispatchForwardedPush failed: %v", err)
	}
	if sender.count() != 5 {
		t.Fatalf("expected forwarded node approval delivered despite Hub Antigravity foreground, got %d", sender.count())
	}

	// 8. Delay=0 means permanent mute (no deferred entry created, no fallback push).
	zeroDelay := 0
	_, _ = n.UpdateAlertPreferences(AlertPreferencesPatch{DesktopApprovalDelaySeconds: &zeroDelay})
	_ = n.NotifyAction("casc-perm-mute", "Perm Mute", &proxy.PendingInteraction{StepIndex: 6, Type: "run_command", Target: "ls"})
	if n.HasDeferredApprovals() {
		t.Fatalf("expected delay=0 not to queue deferred approval")
	}
	if sender.count() != 5 {
		t.Fatalf("expected delay=0 to keep approval muted, got %d", sender.count())
	}

	// 9. Capabilities include desktop_foreground_supported=true.
	apiPrefs := n.AlertPreferencesWithCapabilities()
	if apiPrefs.DesktopForegroundSupported == nil || !*apiPrefs.DesktopForegroundSupported {
		t.Fatalf("expected DesktopForegroundSupported=true, got %v", apiPrefs.DesktopForegroundSupported)
	}
}

func TestDispatchApprovalPush_DoesNotClobberInFlightFireOnSideChannelReturn(t *testing.T) {
	var (
		snapMu sync.Mutex
		snap   = DesktopPresenceSnapshot{
			Supported:               true,
			IdleDuration:            5 * time.Second,
			ForegroundSupported:     true,
			ForegroundApp:           "Antigravity",
			ForegroundIsAntigravity: true,
		}
	)
	sender := &presenceRecordingSender{}
	n := NewNotifierWithSender(config.NotificationConfig{Enabled: true}, sender)
	defer n.CloseDeferredApprovals()
	n.SetDesktopPresenceDetector(NewDesktopPresenceDetectorWithProbe(func() DesktopPresenceSnapshot {
		snapMu.Lock()
		defer snapMu.Unlock()
		return snap
	}))

	on := true
	delay := 30
	_, _ = n.UpdateAlertPreferences(AlertPreferencesPatch{
		DesktopActiveMute:           &on,
		DesktopActiveMuteApprovals:  &on,
		DesktopApprovalDelaySeconds: &delay,
	})

	hubEntered := make(chan struct{})
	hubRelease := make(chan struct{})
	var hubCalls atomic.Int32
	n.EnableHubRelay(senderFunc(func(ctx context.Context, payload PushPayload) error {
		if hubCalls.Add(1) == 1 {
			close(hubEntered)
			<-hubRelease
		}
		return nil
	}), nil, nil)

	verifyEntered := make(chan struct{})
	verifyRelease := make(chan struct{})
	n.SetApprovalPendingVerifier(func(cascadeID, approvalKey string) (bool, *proxy.TrajectoryDetails) {
		close(verifyEntered)
		<-verifyRelease
		return true, nil
	})

	pi := &proxy.PendingInteraction{StepIndex: 11, Type: "run_command", Target: "echo race"}
	dedupKey := pendingInteractionDedupKey("casc-own", pi)

	g1Done := make(chan struct{})
	go func() {
		defer close(g1Done)
		_ = n.NotifyAction("casc-own", "Ownership Race", pi)
	}()
	<-hubEntered

	// User switches away from Antigravity while G1 is still blocked in Hub side-channel I/O.
	snapMu.Lock()
	snap.ForegroundIsAntigravity = false
	snap.ForegroundApp = "Chrome"
	snapMu.Unlock()

	g2Done := make(chan struct{})
	go func() {
		defer close(g2Done)
		n.CheckDeferredApprovals()
	}()
	<-verifyEntered

	// G1 returns from dispatchSideChannelsOnly while G2 is still inside verifyApprovalStillPending.
	close(hubRelease)
	<-g1Done

	if !n.isApprovalDeferredOrInFlight(dedupKey) {
		close(verifyRelease)
		<-g2Done
		t.Fatalf("expected %q to remain marked in-flight while fireDeferredApproval is verifying", dedupKey)
	}

	// Concurrent NotifyAction arriving while G2 is verifying must NOT duplicate side-channel or mobile push.
	_ = n.NotifyAction("casc-own", "Ownership Race", pi)

	close(verifyRelease)
	<-g2Done

	if got := hubCalls.Load(); got != 1 {
		t.Fatalf("expected exactly 1 Hub relay call, got %d", got)
	}
	if got := sender.count(); got != 1 {
		t.Fatalf("expected exactly 1 escalated mobile push, got %d", got)
	}
}
