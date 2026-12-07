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

	// Ensure runtime-only desktop_presence_supported is never persisted to disk.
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

	// 2. Desktop becomes locked mid-task -> next SyncFromDetails seamlessly fires Push-to-Start!
	snap = DesktopPresenceSnapshot{Supported: true, ScreenLocked: true, IdleDuration: 2 * time.Second}
	curTime = curTime.Add(5 * time.Second)
	disp.SyncFromDetails(context.Background(), runningDetails)
	mu.Lock()
	if len(requests) != 1 || requests[0].Event != "start" {
		mu.Unlock()
		t.Fatalf("expected Push-to-Start once desktop locked, got %+v", requests)
	}
	mu.Unlock()

	// 3. Once a Live Activity update token is registered, desktop becoming active again MUST NOT block update or end.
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
	if len(requests) != 2 || requests[1].Event != "update" {
		mu.Unlock()
		t.Fatalf("expected existing Live Activity update to pass while desktop active, got %+v", requests)
	}
	mu.Unlock()

	curTime = curTime.Add(10 * time.Second)
	disp.EndSession(context.Background(), "casc-mute-1", "Build Feature", "COMPLETED", 4)
	mu.Lock()
	if len(requests) != 3 || requests[2].Event != "end" {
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
	if len(requests) != 4 || requests[3].Event != "start" {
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
	if len(requests) != 4 {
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
