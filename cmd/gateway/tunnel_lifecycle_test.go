package main

import (
	"path/filepath"
	"sync"
	"testing"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/relay"
)

type fakeLifecycleTarget struct {
	mu          sync.Mutex
	dormant     bool
	dormantWhy  string
	ecoStandby  bool
	enterCalls  int
	wakeCalls   int
	lastWakeWhy string
	bizActCalls int
}

func (f *fakeLifecycleTarget) NoteBusinessActivity() {
	f.mu.Lock()
	f.bizActCalls++
	f.ecoStandby = false
	f.mu.Unlock()
}

func (f *fakeLifecycleTarget) EnterDormant(reason string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.dormant {
		return false
	}
	f.dormant = true
	f.dormantWhy = reason
	f.enterCalls++
	return true
}

func (f *fakeLifecycleTarget) Wake(reason string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	was := f.dormant
	f.dormant = false
	f.dormantWhy = ""
	f.wakeCalls++
	f.lastWakeWhy = reason
	return was
}

func (f *fakeLifecycleTarget) IsDormant() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.dormant
}

func (f *fakeLifecycleTarget) IsEcoStandby() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.ecoStandby
}

func newTestAuthStoreWithDevices(t *testing.T, count int, lastSeen time.Time) *auth.AuthStore {
	t.Helper()
	dir := t.TempDir()
	store, err := auth.NewAuthStore(filepath.Join(dir, "auth_store.json"))
	if err != nil {
		t.Fatalf("NewAuthStore: %v", err)
	}
	t.Cleanup(store.Close)
	for i := 0; i < count; i++ {
		err := store.AddDevice(auth.PairedDevice{
			DeviceID:   "dev-" + string(rune('a'+i)),
			DeviceName: "iPhone",
			Platform:   "ios",
			TokenHash:  auth.HashToken("tok-" + string(rune('a'+i))),
			CreatedAt:  lastSeen,
			LastSeenAt: lastSeen,
			E2EEReady:  true,
		})
		if err != nil {
			t.Fatalf("AddDevice: %v", err)
		}
	}
	return store
}

func TestTunnelLifecycle_UnpairedSleepAndPairingWake(t *testing.T) {
	dir := t.TempDir()
	store := newTestAuthStoreWithDevices(t, 0, time.Time{})

	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	agRunning := false
	cfg := tunnelLifecycleConfig{
		Mode:                tunnelIdleModeAuto,
		EcoIdleDelay:        30 * time.Minute,
		UnpairedSleepAfter:  24 * time.Hour,
		AbandonRemoteAfter:  14 * 24 * time.Hour,
		AbandonLocalAGAfter: 7 * 24 * time.Hour,
		MaxRemoteIdleAfter:  30 * 24 * time.Hour,
		UpgradeGraceWindow:  24 * time.Hour,
	}

	ctrl := newTunnelLifecycleController(tunnelLifecycleDeps{
		StatePath:   filepath.Join(dir, tunnelActivityFilename),
		Config:      cfg,
		AuthStore:   store,
		IsAGRunning: func() bool { return agRunning },
		NowFunc:     func() time.Time { return now },
	})
	target := &fakeLifecycleTarget{}
	ctrl.AttachProvider(target)

	// Within 24h: must remain online so user can scan QR.
	now = now.Add(23 * time.Hour)
	ctrl.Step()
	if target.IsDormant() {
		t.Fatalf("unpaired gateway should not sleep before 24h")
	}

	// Past 24h unpaired: enters dormant.
	now = now.Add(2 * time.Hour)
	ctrl.Step()
	if !target.IsDormant() || target.dormantWhy != "unpaired_idle" {
		t.Fatalf("expected unpaired_idle dormant, got dormant=%v reason=%q", target.IsDormant(), target.dormantWhy)
	}

	// Restarting with persisted activity file should cold-boot directly in dormant mode.
	ctrlReboot := newTunnelLifecycleController(tunnelLifecycleDeps{
		StatePath:   filepath.Join(dir, tunnelActivityFilename),
		Config:      cfg,
		AuthStore:   store,
		IsAGRunning: func() bool { return agRunning },
		NowFunc:     func() time.Time { return now },
	})
	if startDormant, why := ctrlReboot.ShouldStartDormant(); !startDormant || why != "unpaired_idle" {
		t.Fatalf("expected cold boot StartDormant(unpaired_idle), got (%v, %q)", startDormant, why)
	}

	// `mgy pair` triggers Wake("pair_session") and resets unpaired grace so it stays awake for scanning.
	ctrl.Wake("pair_session")
	if target.IsDormant() {
		t.Fatalf("expected Wake(pair_session) to wake dormant tunnel")
	}
	now = now.Add(10 * time.Minute)
	ctrl.Step()
	if target.IsDormant() {
		t.Fatalf("tunnel woken for pairing should not immediately fall back asleep")
	}
}

func TestTunnelLifecycle_AbandonedAGSleepAndAutoWakeOnAGStart(t *testing.T) {
	dir := t.TempDir()
	base := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	now := base
	store := newTestAuthStoreWithDevices(t, 1, base)

	agRunning := true
	cfg := tunnelLifecycleConfig{
		Mode:                tunnelIdleModeAuto,
		EcoIdleDelay:        30 * time.Minute,
		UnpairedSleepAfter:  24 * time.Hour,
		AbandonRemoteAfter:  14 * 24 * time.Hour,
		AbandonLocalAGAfter: 7 * 24 * time.Hour,
		MaxRemoteIdleAfter:  30 * 24 * time.Hour,
		UpgradeGraceWindow:  24 * time.Hour,
	}

	ctrl := newTunnelLifecycleController(tunnelLifecycleDeps{
		StatePath:   filepath.Join(dir, tunnelActivityFilename),
		Config:      cfg,
		AuthStore:   store,
		IsAGRunning: func() bool { return agRunning },
		NowFunc:     func() time.Time { return now },
	})
	target := &fakeLifecycleTarget{}
	ctrl.AttachProvider(target)

	// 15 days without mobile use, BUT Antigravity is still running locally -> MUST NOT sleep.
	now = base.Add(15 * 24 * time.Hour)
	ctrl.Step()
	if target.IsDormant() {
		t.Fatalf("must not enter abandoned_ag_and_remote while Antigravity is actively running")
	}

	// User stops running Antigravity for 6 days -> still within 7d local threshold.
	agRunning = false
	now = now.Add(6 * 24 * time.Hour)
	ctrl.Step()
	if target.IsDormant() {
		t.Fatalf("must not sleep after only 6d without local Antigravity")
	}

	// Day 8 without local Antigravity (and >14d without mobile) -> enters L2 dormant.
	now = now.Add(2 * 24 * time.Hour)
	ctrl.Step()
	if !target.IsDormant() || target.dormantWhy != "abandoned_ag_and_remote" {
		t.Fatalf("expected abandoned_ag_and_remote dormant, got dormant=%v reason=%q", target.IsDormant(), target.dormantWhy)
	}

	// User opens Antigravity IDE again (within 30d max remote idle) -> automatically wakes!
	agRunning = true
	now = now.Add(1 * time.Hour)
	ctrl.Step()
	if target.IsDormant() || target.lastWakeWhy != "antigravity_started" {
		t.Fatalf("expected auto-wake on Antigravity restart, got dormant=%v wakeWhy=%q", target.IsDormant(), target.lastWakeWhy)
	}
}

func TestTunnelLifecycle_PushAndHubExemptionsAndLANWake(t *testing.T) {
	dir := t.TempDir()
	base := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	now := base
	store := newTestAuthStoreWithDevices(t, 1, base)

	agRunning := true
	hasPush := true
	cfg := tunnelLifecycleConfig{
		Mode:                tunnelIdleModeAuto,
		UnpairedSleepAfter:  24 * time.Hour,
		AbandonRemoteAfter:  14 * 24 * time.Hour,
		AbandonLocalAGAfter: 7 * 24 * time.Hour,
		MaxRemoteIdleAfter:  30 * 24 * time.Hour,
		UpgradeGraceWindow:  24 * time.Hour,
	}

	ctrl := newTunnelLifecycleController(tunnelLifecycleDeps{
		StatePath:            filepath.Join(dir, tunnelActivityFilename),
		Config:               cfg,
		AuthStore:            store,
		IsAGRunning:          func() bool { return agRunning },
		HasActivePushDevices: func() bool { return hasPush },
		NowFunc:              func() time.Time { return now },
	})
	target := &fakeLifecycleTarget{}
	ctrl.AttachProvider(target)

	// 35 days without mobile use, but local AG is running AND push approval devices are active -> stays in L1, no dormant.
	now = base.Add(35 * 24 * time.Hour)
	ctrl.Step()
	if target.IsDormant() {
		t.Fatalf("active desktop AG + active push devices must be exempted from 30d dormant")
	}

	// Once push devices are gone, 35d inactivity enters long_remote_idle.
	hasPush = false
	ctrl.Step()
	if !target.IsDormant() || target.dormantWhy != "long_remote_idle" {
		t.Fatalf("expected long_remote_idle once push protection disabled, got dormant=%v reason=%q", target.IsDormant(), target.dormantWhy)
	}

	// Authenticated LAN device request refreshes LastRemoteAt and immediately wakes cloud relay.
	ctrl.NoteDeviceActivity()
	if target.IsDormant() || target.lastWakeWhy != "device_activity" {
		t.Fatalf("expected NoteDeviceActivity to wake dormant tunnel, got dormant=%v wakeWhy=%q", target.IsDormant(), target.lastWakeWhy)
	}

	// Headless Hub mode: exempted while child Hub nodes are online, sleeps when all child nodes are offline.
	hubDir := t.TempDir()
	hubOnline := true
	hubNow := base
	hubCfg := cfg
	hubCfg.Headless = true
	hubCtrl := newTunnelLifecycleController(tunnelLifecycleDeps{
		StatePath:         filepath.Join(hubDir, tunnelActivityFilename),
		Config:            hubCfg,
		AuthStore:         store,
		HasOnlineHubNodes: func() bool { return hubOnline },
		NowFunc:           func() time.Time { return hubNow },
	})
	hubTarget := &fakeLifecycleTarget{}
	hubCtrl.AttachProvider(hubTarget)

	hubNow = base.Add(35 * 24 * time.Hour)
	hubCtrl.Step()
	if hubTarget.IsDormant() {
		t.Fatalf("headless Hub with online child nodes must not enter dormant")
	}
	hubOnline = false
	hubCtrl.Step()
	if !hubTarget.IsDormant() || hubTarget.dormantWhy != "long_remote_idle" {
		t.Fatalf("headless Hub with 0 online child nodes after 35d must enter dormant")
	}
}

func TestTunnelLifecycle_ServerClose4000DecisionAndConfigModes(t *testing.T) {
	dir := t.TempDir()
	base := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	now := base
	store := newTestAuthStoreWithDevices(t, 1, base)

	agRunning := true
	cfg := tunnelLifecycleConfig{
		Mode:                tunnelIdleModeAuto,
		UnpairedSleepAfter:  24 * time.Hour,
		AbandonRemoteAfter:  14 * 24 * time.Hour,
		AbandonLocalAGAfter: 7 * 24 * time.Hour,
		MaxRemoteIdleAfter:  30 * 24 * time.Hour,
		UpgradeGraceWindow:  24 * time.Hour,
	}

	ctrl := newTunnelLifecycleController(tunnelLifecycleDeps{
		StatePath:   filepath.Join(dir, tunnelActivityFilename),
		Config:      cfg,
		AuthStore:   store,
		IsAGRunning: func() bool { return agRunning },
		NowFunc:     func() time.Time { return now },
	})

	// While Antigravity is running locally, Close 4000 backs off ~60m before single-slot reconnect.
	now = base.Add(48 * time.Hour)
	retry := ctrl.HandleServerIdleStandby(relay.NodeConfig{ID: "hk2"}, "idle_timeout")
	if retry < 60*time.Minute || retry > 75*time.Minute {
		t.Fatalf("expected ~60m jittered retry while AG running, got %v", retry)
	}

	// When Antigravity is NOT running and remote idle >= 24h, Close 4000 enters L2 dormant (returns 0).
	agRunning = false
	retry = ctrl.HandleServerIdleStandby(relay.NodeConfig{ID: "hk2"}, "idle_timeout")
	if retry != 0 {
		t.Fatalf("expected 0 (L2 dormant) when AG stopped and remote idle >=24h, got %v", retry)
	}

	// Verify env parsing & BYO-Relay eco default.
	t.Setenv("MGY_TUNNEL_IDLE_MODE", "")
	t.Setenv("MGY_RELAY_ECO_IDLE", "")
	byo := loadTunnelLifecycleConfig(false, true)
	if byo.Mode != tunnelIdleModeEco {
		t.Fatalf("BYO-Relay default mode = %q, want %q", byo.Mode, tunnelIdleModeEco)
	}
	official := loadTunnelLifecycleConfig(false, false)
	if official.Mode != tunnelIdleModeAuto || official.EcoIdleDelay != 30*time.Minute {
		t.Fatalf("official default = (%q, %v), want (auto, 30m)", official.Mode, official.EcoIdleDelay)
	}

	t.Setenv("MGY_TUNNEL_IDLE_MODE", "off")
	offCfg := loadTunnelLifecycleConfig(false, false)
	if offCfg.Mode != tunnelIdleModeOff {
		t.Fatalf("MGY_TUNNEL_IDLE_MODE=off parsed as %q", offCfg.Mode)
	}
}
