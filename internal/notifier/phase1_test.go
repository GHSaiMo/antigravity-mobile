package notifier

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/proxy"
)

func TestDesktopPresenceDetector_SingleflightCoalescesConcurrentMisses(t *testing.T) {
	var probeCalls atomic.Int32
	gate := make(chan struct{})
	probeEntered := make(chan struct{})
	var enteredOnce sync.Once

	det := &DesktopPresenceDetector{
		probe: func() DesktopPresenceSnapshot {
			probeCalls.Add(1)
			enteredOnce.Do(func() { close(probeEntered) })
			<-gate
			return DesktopPresenceSnapshot{
				Supported:           true,
				IdleDuration:        4 * time.Second,
				ForegroundSupported: true,
				ForegroundApp:       "Antigravity",
			}
		},
		now:      time.Now,
		cacheTTL: 3 * time.Second,
	}

	const callers = 16
	snaps := make([]DesktopPresenceSnapshot, callers)
	var wg sync.WaitGroup
	wg.Add(callers)
	for i := 0; i < callers; i++ {
		go func(idx int) {
			defer wg.Done()
			snaps[idx] = det.Snapshot()
		}(i)
	}

	<-probeEntered
	time.Sleep(20 * time.Millisecond)
	close(gate)
	wg.Wait()

	if got := probeCalls.Load(); got != 1 {
		t.Fatalf("expected singleflight to execute probe exactly once, got %d", got)
	}
	for i, s := range snaps {
		if !s.Supported || s.ForegroundApp != "Antigravity" || s.IdleDuration != 4*time.Second {
			t.Fatalf("caller %d got unexpected snapshot: %+v", i, s)
		}
	}
}

func TestApprovalDispatch_InFlightClaimPreventsDuplicateProbeAndPush(t *testing.T) {
	t.Setenv("MGY_DESKTOP_ACTIVE_MUTE", "")
	t.Setenv("MGY_DESKTOP_IDLE_SECONDS", "")
	t.Setenv("MGY_DESKTOP_ACTIVE_MUTE_APPROVALS", "")
	t.Setenv("MGY_DESKTOP_APPROVAL_DELAY_SECONDS", "")

	sender := &presenceRecordingSender{}
	n := NewNotifierWithSender(config.NotificationConfig{Enabled: true}, sender)
	defer n.CloseDeferredApprovals()

	var webCount atomic.Int32
	n.SetWebAlertSink(func(kind, cascadeID, title, body string) {
		webCount.Add(1)
	})

	var probeCalls atomic.Int32
	n.SetDesktopPresenceDetector(NewDesktopPresenceDetectorWithProbe(func() DesktopPresenceSnapshot {
		probeCalls.Add(1)
		time.Sleep(50 * time.Millisecond)
		return DesktopPresenceSnapshot{
			Supported:               true,
			IdleDuration:            2 * time.Second,
			ForegroundSupported:     true,
			ForegroundApp:           "Antigravity",
			ForegroundIsAntigravity: true,
		}
	}))

	enable := true
	muteApprovals := true
	delaySec := 60
	if _, err := n.UpdateAlertPreferences(AlertPreferencesPatch{
		DesktopActiveMute:           &enable,
		DesktopActiveMuteApprovals:  &muteApprovals,
		DesktopApprovalDelaySeconds: &delaySec,
	}); err != nil {
		t.Fatalf("UpdateAlertPreferences: %v", err)
	}

	pi := &proxy.PendingInteraction{StepIndex: 7, Type: "run_command", Target: "go test"}
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = n.NotifyAction("casc-inflight-dedup", "Concurrent Action", pi)
		}()
	}
	wg.Wait()

	if got := probeCalls.Load(); got != 1 {
		t.Fatalf("expected in-flight claim to invoke presence probe once, got %d", got)
	}
	if got := webCount.Load(); got != 1 {
		t.Fatalf("expected side-channel alert once, got %d", got)
	}
	if !n.HasDeferredApprovals() {
		t.Fatal("expected deferred approval entry registered")
	}
}

func TestOnTrajectoryUpdate_BoundedWorkerCoalescing(t *testing.T) {
	t.Setenv("CACHE_MISS_ALERT_MODE", "shadow")
	t.Setenv("MGY_DESKTOP_ACTIVE_MUTE", "false")

	sender := &presenceRecordingSender{}
	n := NewNotifierWithSender(config.NotificationConfig{Enabled: true}, sender)
	defer n.CloseDeferredApprovals()
	aud := NewCacheMissShadowAuditor("", "")
	n.SetCacheMissAuditor(aud)

	// Burst 60 trajectory updates for the same pending interaction and cache-miss episode.
	for i := 0; i < 60; i++ {
		details := &proxy.TrajectoryDetails{
			CascadeID:  "casc-burst-1",
			Title:      "Burst Session",
			Status:     "CASCADE_RUN_STATUS_RUNNING",
			TotalSteps: 10 + i,
			PendingInteraction: &proxy.PendingInteraction{
				StepIndex: 9,
				Type:      "run_command",
				Target:    "npm test",
			},
			ContextMeter: &proxy.ContextMeterItem{
				ModelName:       "Gemini 4 Neon",
				InputTokens:     50000,
				CacheReadTokens: 0,
				CacheMissStreak: 4,
				CacheMissTokens: 180000 + int64(i*1000),
			},
		}
		n.OnTrajectoryUpdate(details)
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if sender.count() == 1 && aud.HasOngoingEpisode("casc-burst-1") {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if sender.count() != 1 {
		t.Fatalf("expected exactly 1 deduplicated action push across 60 burst frames, got %d", sender.count())
	}
	if !aud.HasOngoingEpisode("casc-burst-1") {
		t.Fatal("expected coalesced ObserveCacheMiss to record ongoing episode")
	}
}

func TestCacheMissShadowAuditor_OngoingIndexTrimAndAsyncBackgroundFlush(t *testing.T) {
	t.Setenv("CACHE_MISS_ALERT_MODE", "shadow")

	tmpDir := t.TempDir()
	statePath := filepath.Join(tmpDir, "audit.json")
	reportPath := filepath.Join(tmpDir, "report.md")

	aud := NewCacheMissShadowAuditor(statePath, reportPath)
	aud.flushDebounce = 25 * time.Millisecond
	t.Cleanup(func() { _ = aud.Close() })

	// 1. Trigger > maxEpisodes resolved episodes plus 1 ongoing episode to verify trimEpisodesLocked
	// rebuilds ongoingByCascade accurately.
	base := time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)
	for i := 0; i < cacheMissAuditMaxEpisodes+10; i++ {
		cid := fmt.Sprintf("casc-hist-%d", i)
		aud.Observe(CacheMissObservation{
			CascadeID:       cid,
			SessionTitle:    "History",
			Model:           "Gemini 4 Neon",
			Source:          "watcher",
			Streak:          3,
			MissTokens:      150_000,
			InputTokens:     50_000,
			CacheReadTokens: 0,
			Now:             base.Add(time.Duration(i) * time.Second),
		})
		if i < cacheMissAuditMaxEpisodes+9 {
			aud.FinalizeSession(cid, "CASCADE_RUN_STATUS_IDLE", 10, base.Add(time.Duration(i)*time.Second+500*time.Millisecond))
		}
	}

	lastCID := fmt.Sprintf("casc-hist-%d", cacheMissAuditMaxEpisodes+9)
	if !aud.HasOngoingEpisode(lastCID) {
		t.Fatalf("expected %s to remain indexed as ongoing after episode trimming", lastCID)
	}
	if aud.HasOngoingEpisode("casc-hist-0") {
		t.Fatal("expected finalized & trimmed casc-hist-0 not to report ongoing")
	}

	// 2. Verify async background flush writes state & report files without explicit Flush().
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		_, err1 := os.Stat(statePath)
		_, err2 := os.Stat(reportPath)
		if err1 == nil && err2 == nil {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if _, err := os.Stat(statePath); err != nil {
		t.Fatalf("expected async flusher to write state file: %v", err)
	}
	if _, err := os.Stat(reportPath); err != nil {
		t.Fatalf("expected async flusher to write report file: %v", err)
	}

	// 3. Concurrent Observe + HasOngoingEpisode + Summary + Flush under -race.
	var wg sync.WaitGroup
	for g := 0; g < 6; g++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				cid := fmt.Sprintf("casc-race-%d", id)
				aud.Observe(CacheMissObservation{
					CascadeID:       cid,
					SessionTitle:    "Race",
					Model:           "Claude Opus 5.5",
					Source:          "trajectory_update",
					Streak:          3 + (j % 3),
					MissTokens:      150_000 + int64(j*1000),
					InputTokens:     40_000,
					CacheReadTokens: 0,
				})
				_ = aud.HasOngoingEpisode(cid)
				_ = aud.Summary()
				if j%5 == 0 {
					_ = aud.Flush()
				}
			}
		}(g)
	}
	wg.Wait()
}
