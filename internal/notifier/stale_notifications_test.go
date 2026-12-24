package notifier

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/proxy"
	"antigravity-mobile/internal/testutil"
)

func TestWatcher_SuppressesPreExistingWaitingApprovalAtStartupAndLateArrival(t *testing.T) {
	tmpHome := testutil.TempHome(t)
	const (
		oldWaitID    = "cid-stale-wait-startup-14d"
		recentWaitID = "cid-recent-wait-startup-2h"
		lateWaitID   = "cid-stale-wait-late-14d"
	)
	for _, cid := range []string{oldWaitID, recentWaitID, lateWaitID} {
		proxy.ClearTrajectoryCache(cid)
		id := cid
		t.Cleanup(func() { proxy.ClearTrajectoryCache(id) })
	}

	baseNow := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	var mu sync.Mutex
	curNow := baseNow
	includeLate := false
	oldWaitStatus := "CASCADE_RUN_STATUS_WAITING_FOR_USER"
	oldWaitSteps := 8
	oldWaitMod := baseNow.Add(-14 * 24 * time.Hour)
	oldWaitCmd := "echo old-command"

	mockUpstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		mu.Lock()
		incLate := includeLate
		owSt, owSteps, owMod, owCmd := oldWaitStatus, oldWaitSteps, oldWaitMod, oldWaitCmd
		mu.Unlock()

		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			summaries := map[string]any{
				oldWaitID: map[string]any{
					"summary":          "Old Abandoned Waiting Task",
					"status":           owSt,
					"stepCount":        owSteps,
					"waitingSteps":     []any{map[string]any{"stepIndex": owSteps - 1}},
					"lastModifiedTime": owMod.Format(time.RFC3339),
				},
				recentWaitID: map[string]any{
					"summary":          "Pre-Restart Waiting Plan",
					"status":           "CASCADE_RUN_STATUS_WAITING_FOR_USER",
					"stepCount":        6,
					"waitingSteps":     []any{map[string]any{"stepIndex": 5}},
					"lastModifiedTime": baseNow.Add(-2 * time.Hour).Format(time.RFC3339),
				},
			}
			if incLate {
				summaries[lateWaitID] = map[string]any{
					"summary":          "Delayed Cloud Stale Waiting Task",
					"status":           "CASCADE_RUN_STATUS_WAITING_FOR_USER",
					"stepCount":        11,
					"waitingSteps":     []any{map[string]any{"stepIndex": 10}},
					"lastModifiedTime": baseNow.Add(-12 * 24 * time.Hour).Format(time.RFC3339),
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"trajectorySummaries": summaries})
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
			var req struct {
				CascadeID string `json:"cascadeId"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			switch req.CascadeID {
			case oldWaitID:
				if owSt == "CASCADE_RUN_STATUS_IDLE" {
					_ = json.NewEncoder(w).Encode(map[string]any{
						"status":        "CASCADE_RUN_STATUS_IDLE",
						"numTotalSteps": owSteps,
						"trajectory": map[string]any{
							"trajectoryId": oldWaitID,
							"cascadeId":    oldWaitID,
							"summary":      "Old Abandoned Waiting Task",
							"steps": []any{
								map[string]any{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE"},
								map[string]any{"type": "CORTEX_STEP_TYPE_PLANNER_RESPONSE", "status": "CORTEX_STEP_STATUS_DONE", "plannerResponse": map[string]any{"response": "Resumed and completed."}},
							},
						},
					})
					return
				}
				_ = json.NewEncoder(w).Encode(map[string]any{
					"status":        owSt,
					"numTotalSteps": owSteps,
					"trajectory": map[string]any{
						"trajectoryId": oldWaitID,
						"cascadeId":    oldWaitID,
						"summary":      "Old Abandoned Waiting Task",
						"steps": []any{
							map[string]any{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE"},
							map[string]any{
								"type":                 "CORTEX_STEP_TYPE_RUN_COMMAND",
								"status":               "CORTEX_STEP_STATUS_WAITING",
								"requestedInteraction": map[string]any{"runCommand": map[string]any{"commandLine": owCmd}},
							},
						},
					},
				})
			case recentWaitID, lateWaitID:
				_ = json.NewEncoder(w).Encode(map[string]any{
					"status":        "CASCADE_RUN_STATUS_WAITING_FOR_USER",
					"numTotalSteps": 6,
					"trajectory": map[string]any{
						"trajectoryId": req.CascadeID,
						"cascadeId":    req.CascadeID,
						"summary":      "Waiting Task",
						"steps": []any{
							map[string]any{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE"},
							map[string]any{
								"type":                 "CORTEX_STEP_TYPE_RUN_COMMAND",
								"status":               "CORTEX_STEP_STATUS_WAITING",
								"requestedInteraction": map[string]any{"runCommand": map[string]any{"commandLine": "npm test"}},
							},
						},
					},
				})
			default:
				http.NotFound(w, r)
			}
		default:
			http.NotFound(w, r)
		}
	}))
	defer mockUpstream.Close()

	var laMu sync.Mutex
	var laRequests []APNsLiveActivityRequest
	apnsSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req APNsLiveActivityRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		laMu.Lock()
		laRequests = append(laRequests, req)
		laMu.Unlock()
		w.WriteHeader(http.StatusOK)
	}))
	defer apnsSrv.Close()

	store, err := NewPushDeviceStore(filepath.Join(tmpHome, "push_devices.json"))
	if err != nil {
		t.Fatalf("NewPushDeviceStore: %v", err)
	}
	if err := store.UpsertLiveActivityStartToken("dev-stale-test", "ios", sampleHexToken("aa11"), "production", nil); err != nil {
		t.Fatalf("UpsertLiveActivityStartToken: %v", err)
	}

	port := mockUpstream.Listener.Addr().(*net.TCPAddr).Port
	p := proxy.NewProxy(inspector.NewInspector(time.Hour))
	defer p.Shutdown()
	p.SetTestUpstream(port, "test-token")

	sender := &capturePushSender{}
	notif := NewNotifierWithSender(config.NotificationConfig{
		Enabled:                 true,
		APNSEnabled:             true,
		APNSRelayURL:            apnsSrv.URL,
		LiveActivityPushEnabled: true,
	}, sender)
	notif.AttachPushStore(store)
	notif.AttachAPNsClient(NewAPNsRelayClient(apnsSrv.URL, store), true)
	notif.LiveActivity().SetStartDelay(0)

	w := NewWatcher(p, notif)
	w.nowFunc = func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return curNow
	}

	// 1. Initial baseline sync + several steady-state scans must send 0 alerts & 0 Push-to-Start.
	w.scanOnce()
	for i := 0; i < 3; i++ {
		mu.Lock()
		curNow = curNow.Add(5 * time.Second)
		mu.Unlock()
		w.scanOnce()
	}

	// 2. Late-arriving 12-day-old WAITING_FOR_USER session (e.g. delayed cloud burst) must also be silent.
	mu.Lock()
	includeLate = true
	curNow = curNow.Add(5 * time.Second)
	mu.Unlock()
	w.scanOnce()
	w.scanOnce()

	if got := sender.snapshot(); len(got) != 0 {
		t.Fatalf("expected 0 pushes for pre-existing & late-arriving stale waiting sessions, got %d: %+v", len(got), got)
	}
	laMu.Lock()
	laCount := len(laRequests)
	laMu.Unlock()
	if laCount != 0 {
		t.Fatalf("expected 0 Live Activity Push-to-Start requests for stale waiting sessions, got %d", laCount)
	}

	// 3. User genuinely resumes oldWaitID with a new prompt/step -> MUST notify on new approval and completion.
	mu.Lock()
	curNow = curNow.Add(10 * time.Second)
	oldWaitSteps = 10
	oldWaitMod = curNow
	oldWaitCmd = "go test ./..."
	mu.Unlock()
	proxy.ClearTrajectoryCache(oldWaitID)
	w.scanOnce()

	got := sender.snapshot()
	if len(got) != 1 || got[0].CascadeID != oldWaitID || !strings.Contains(got[0].Category, "action") {
		t.Fatalf("expected 1 action push after user resumed old session, got %+v", got)
	}

	mu.Lock()
	curNow = curNow.Add(5 * time.Second)
	oldWaitStatus = "CASCADE_RUN_STATUS_RUNNING"
	oldWaitSteps = 11
	oldWaitMod = curNow
	mu.Unlock()
	proxy.ClearTrajectoryCache(oldWaitID)
	w.scanOnce()

	mu.Lock()
	curNow = curNow.Add(5 * time.Second)
	oldWaitStatus = "CASCADE_RUN_STATUS_IDLE"
	oldWaitSteps = 12
	oldWaitMod = curNow
	mu.Unlock()
	proxy.ClearTrajectoryCache(oldWaitID)
	w.scanOnce()

	var completedCount int
	for _, pl := range sender.snapshot() {
		if pl.CascadeID == oldWaitID && pl.Category == "antigravity_complete" {
			completedCount++
		}
	}
	if completedCount != 1 {
		t.Fatalf("expected 1 completion push after resumed old session finished, got %d (%+v)", completedCount, sender.snapshot())
	}
}

func TestWatcher_DoesNotRetriggerAbandonedWaitingApprovalAfter2hCleanup(t *testing.T) {
	testutil.TempHome(t)
	const (
		waitingCID = "cid-abandoned-waiting-2h"
		runningCID = "cid-abandoned-running-wait-2h"
	)
	proxy.ClearTrajectoryCache(waitingCID)
	proxy.ClearTrajectoryCache(runningCID)
	t.Cleanup(func() {
		proxy.ClearTrajectoryCache(waitingCID)
		proxy.ClearTrajectoryCache(runningCID)
	})

	baseNow := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	var mu sync.Mutex
	curNow := baseNow
	waitStatus := "CASCADE_RUN_STATUS_IDLE"
	waitSteps := 2
	waitMod := baseNow
	waitPending := false

	runStatus := "CASCADE_RUN_STATUS_IDLE"
	runSteps := 2
	runMod := baseNow
	runPending := false

	mockUpstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		mu.Lock()
		wSt, wSteps, wMod, wPend := waitStatus, waitSteps, waitMod, waitPending
		rSt, rSteps, rMod, rPend := runStatus, runSteps, runMod, runPending
		mu.Unlock()

		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			wEntry := map[string]any{
				"summary":          "Abandoned Waiting Session",
				"status":           wSt,
				"stepCount":        wSteps,
				"lastModifiedTime": wMod.Format(time.RFC3339),
			}
			if wPend {
				wEntry["waitingSteps"] = []any{map[string]any{"stepIndex": 1}}
			}
			rEntry := map[string]any{
				"summary":          "Abandoned Running Approval Session",
				"status":           rSt,
				"stepCount":        rSteps,
				"lastModifiedTime": rMod.Format(time.RFC3339),
			}
			if rPend {
				rEntry["waitingSteps"] = []any{map[string]any{"stepIndex": 1}}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"trajectorySummaries": map[string]any{
					waitingCID: wEntry,
					runningCID: rEntry,
				},
			})
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
			var req struct {
				CascadeID string `json:"cascadeId"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			isPending := false
			st := "CASCADE_RUN_STATUS_IDLE"
			steps := 2
			if req.CascadeID == waitingCID {
				isPending, st, steps = wPend, wSt, wSteps
			} else if req.CascadeID == runningCID {
				isPending, st, steps = rPend, rSt, rSteps
			}
			stepList := []any{
				map[string]any{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE"},
			}
			if isPending {
				stepList = append(stepList, map[string]any{
					"type":                 "CORTEX_STEP_TYPE_RUN_COMMAND",
					"status":               "CORTEX_STEP_STATUS_WAITING",
					"requestedInteraction": map[string]any{"runCommand": map[string]any{"commandLine": "git push"}},
				})
			} else {
				stepList = append(stepList, map[string]any{
					"type":            "CORTEX_STEP_TYPE_PLANNER_RESPONSE",
					"status":          "CORTEX_STEP_STATUS_DONE",
					"plannerResponse": map[string]any{"response": "Done."},
				})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status":        st,
				"numTotalSteps": steps,
				"trajectory": map[string]any{
					"trajectoryId": req.CascadeID,
					"cascadeId":    req.CascadeID,
					"steps":        stepList,
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer mockUpstream.Close()

	port := mockUpstream.Listener.Addr().(*net.TCPAddr).Port
	p := proxy.NewProxy(inspector.NewInspector(time.Hour))
	defer p.Shutdown()
	p.SetTestUpstream(port, "test-token")

	sender := &capturePushSender{}
	notif := NewNotifierWithSender(config.NotificationConfig{Enabled: true}, sender)
	w := NewWatcher(p, notif)
	w.nowFunc = func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return curNow
	}

	// 1. Initial baseline sync while both sessions are IDLE.
	w.scanOnce()

	// 2. Both sessions enter live approval-wait states (one WAITING_FOR_USER, one RUNNING+waiting).
	mu.Lock()
	curNow = curNow.Add(10 * time.Second)
	waitStatus = "CASCADE_RUN_STATUS_WAITING_FOR_USER"
	waitSteps = 3
	waitMod = curNow
	waitPending = true

	runStatus = "CASCADE_RUN_STATUS_RUNNING"
	runSteps = 3
	runMod = curNow
	runPending = true
	mu.Unlock()
	proxy.ClearTrajectoryCache(waitingCID)
	proxy.ClearTrajectoryCache(runningCID)
	w.scanOnce()

	countAlertsFor := func(cid string) int {
		n := 0
		for _, pl := range sender.snapshot() {
			if pl.CascadeID == cid && !pl.Silent && strings.Contains(pl.Category, "action") {
				n++
			}
		}
		return n
	}
	if countAlertsFor(waitingCID) != 1 || countAlertsFor(runningCID) != 1 {
		t.Fatalf("expected 1 initial alert each, got waiting=%d running=%d (%+v)",
			countAlertsFor(waitingCID), countAlertsFor(runningCID), sender.snapshot())
	}

	// 3. Advance past pendingApprovalPollTTL (2h) + trigger cleanupKnownSessions AND wipe DedupCache
	// (simulating the 2-hour DedupCache TTL expiry that previously caused infinite re-pushes).
	mu.Lock()
	curNow = curNow.Add(2*time.Hour + 20*time.Minute)
	mu.Unlock()
	w.cleanupKnownSessions()
	notif.Dedup().Cleanup(0)
	proxy.ClearTrajectoryCache(waitingCID)
	proxy.ClearTrajectoryCache(runningCID)

	for i := 0; i < 3; i++ {
		mu.Lock()
		curNow = curNow.Add(5 * time.Second)
		mu.Unlock()
		w.scanOnce()
	}

	if countAlertsFor(waitingCID) != 1 || countAlertsFor(runningCID) != 1 {
		t.Fatalf("abandoned approvals must NOT re-trigger after 2h cleanup + dedup expiry: waiting=%d running=%d",
			countAlertsFor(waitingCID), countAlertsFor(runningCID))
	}

	// 4. Fill knownSessions > 300, advance past 24h so waitingCID is evicted cleanly, and verify
	// subsequent scans still do NOT re-insert or re-push waitingCID.
	w.mu.Lock()
	for i := 0; i < 305; i++ {
		w.knownSessions[fmt.Sprintf("dummy-idle-%03d", i)] = &sessionTrackingState{
			lastStatus:  "CASCADE_RUN_STATUS_IDLE",
			lastSteps:   2,
			lastUpdated: curNow.Add(-26 * time.Hour),
		}
	}
	w.mu.Unlock()
	mu.Lock()
	curNow = curNow.Add(25 * time.Hour)
	mu.Unlock()
	w.cleanupKnownSessions()
	notif.Dedup().Cleanup(0)
	proxy.ClearTrajectoryCache(waitingCID)
	w.scanOnce()
	w.scanOnce()

	if countAlertsFor(waitingCID) != 1 {
		t.Fatalf("evicted >24h waiting session must NOT re-trigger on subsequent scans, got %d", countAlertsFor(waitingCID))
	}
}

func TestWatcher_SuppressesStaleZombieRunningSummaryHealAtStartup(t *testing.T) {
	tmpHome := testutil.TempHome(t)
	const zombieCID = "cid-zombie-running-14d"
	proxy.ClearTrajectoryCache(zombieCID)
	t.Cleanup(func() { proxy.ClearTrajectoryCache(zombieCID) })

	baseNow := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	var mu sync.Mutex
	curNow := baseNow
	summaryStatus := "CASCADE_RUN_STATUS_RUNNING"
	summarySteps := 10
	summaryMod := baseNow.Add(-14 * 24 * time.Hour)
	detailStatus := "CASCADE_RUN_STATUS_IDLE"
	detailSteps := 10

	mockUpstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		mu.Lock()
		sSt, sSteps, sMod, dSt, dSteps := summaryStatus, summarySteps, summaryMod, detailStatus, detailSteps
		mu.Unlock()
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"trajectorySummaries": map[string]any{
					zombieCID: map[string]any{
						"summary":          "Two-Week-Old Zombie Running Task",
						"status":           sSt,
						"stepCount":        sSteps,
						"lastModifiedTime": sMod.Format(time.RFC3339),
					},
				},
			})
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status":        dSt,
				"numTotalSteps": dSteps,
				"trajectory": map[string]any{
					"trajectoryId": zombieCID,
					"cascadeId":    zombieCID,
					"summary":      "Two-Week-Old Zombie Running Task",
					"steps": []any{
						map[string]any{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE"},
						map[string]any{"type": "CORTEX_STEP_TYPE_PLANNER_RESPONSE", "status": "CORTEX_STEP_STATUS_DONE", "plannerResponse": map[string]any{"response": "Old reply."}},
					},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer mockUpstream.Close()

	var laMu sync.Mutex
	var laRequests []APNsLiveActivityRequest
	apnsSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req APNsLiveActivityRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		laMu.Lock()
		laRequests = append(laRequests, req)
		laMu.Unlock()
		w.WriteHeader(http.StatusOK)
	}))
	defer apnsSrv.Close()

	store, err := NewPushDeviceStore(filepath.Join(tmpHome, "push_devices.json"))
	if err != nil {
		t.Fatalf("NewPushDeviceStore: %v", err)
	}
	_ = store.UpsertLiveActivityStartToken("dev-zombie", "ios", sampleHexToken("cc33"), "production", nil)

	port := mockUpstream.Listener.Addr().(*net.TCPAddr).Port
	p := proxy.NewProxy(inspector.NewInspector(time.Hour))
	defer p.Shutdown()
	p.SetTestUpstream(port, "test-token")

	sender := &capturePushSender{}
	notif := NewNotifierWithSender(config.NotificationConfig{
		Enabled:                 true,
		APNSEnabled:             true,
		APNSRelayURL:            apnsSrv.URL,
		LiveActivityPushEnabled: true,
	}, sender)
	notif.AttachPushStore(store)
	notif.AttachAPNsClient(NewAPNsRelayClient(apnsSrv.URL, store), true)
	notif.LiveActivity().SetStartDelay(0)

	w := NewWatcher(p, notif)
	w.nowFunc = func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return curNow
	}

	// 1. Initial sync sees 14-day-old stuck RUNNING summary -> host still considered idle (no false lock).
	w.scanOnce()
	if _, idle := w.IdleSince(); !idle {
		t.Fatalf("expected 14-day-old zombie RUNNING baseline NOT to block IdleSince()")
	}

	// 2. Tick 2 fetches details (IDLE, 10 steps) -> heals knownSessions silently without completion alert or Live Activity!
	mu.Lock()
	curNow = curNow.Add(5 * time.Second)
	mu.Unlock()
	if running := w.scanOnce(); running != 0 {
		t.Fatalf("expected 0 running after zombie RUNNING self-heal, got %d", running)
	}
	if got := sender.snapshot(); len(got) != 0 {
		t.Fatalf("expected 0 completion notifications on zombie RUNNING self-heal, got %+v", got)
	}
	laMu.Lock()
	laCount := len(laRequests)
	laMu.Unlock()
	if laCount != 0 {
		t.Fatalf("expected 0 Live Activity pushes on zombie RUNNING self-heal, got %d", laCount)
	}

	// 3. User later wakes up the session with a real new turn -> MUST fire completion push!
	mu.Lock()
	curNow = curNow.Add(10 * time.Second)
	summaryStatus = "CASCADE_RUN_STATUS_RUNNING"
	summarySteps = 11
	summaryMod = curNow
	detailStatus = "CASCADE_RUN_STATUS_RUNNING"
	detailSteps = 11
	mu.Unlock()
	proxy.ClearTrajectoryCache(zombieCID)
	if running := w.scanOnce(); running != 1 {
		t.Fatalf("expected 1 running on real resumed turn, got %d", running)
	}

	mu.Lock()
	curNow = curNow.Add(5 * time.Second)
	summaryStatus = "CASCADE_RUN_STATUS_IDLE"
	summarySteps = 12
	summaryMod = curNow
	detailStatus = "CASCADE_RUN_STATUS_IDLE"
	detailSteps = 12
	mu.Unlock()
	proxy.ClearTrajectoryCache(zombieCID)
	w.scanOnce()

	if got := sender.snapshot(); len(got) != 1 || got[0].Category != "antigravity_complete" {
		t.Fatalf("expected 1 completion notification after real resumed turn, got %+v", got)
	}
}

func TestWatcher_SuppressesStaleWaitingSubagentAndStaleHasRunningSubagentsFlag(t *testing.T) {
	testutil.TempHome(t)
	const (
		parentSubID  = "cid-old-parent-with-stale-waiting-sub"
		childSubID   = "cid-old-stale-waiting-sub"
		parentFlagID = "cid-old-parent-with-stale-flag"
	)
	for _, cid := range []string{parentSubID, childSubID, parentFlagID} {
		proxy.ClearTrajectoryCache(cid)
		id := cid
		t.Cleanup(func() { proxy.ClearTrajectoryCache(id) })
	}

	baseNow := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	staleMod := baseNow.Add(-10 * 24 * time.Hour).Format(time.RFC3339)

	mockUpstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"trajectorySummaries": map[string]any{
					parentSubID: map[string]any{
						"summary":          "Old Parent With Stale Waiting Subagent",
						"status":           "CASCADE_RUN_STATUS_IDLE",
						"stepCount":        5,
						"lastModifiedTime": staleMod,
					},
					childSubID: map[string]any{
						"summary":              "Stale Waiting Subagent",
						"status":               "CASCADE_RUN_STATUS_WAITING_FOR_USER",
						"stepCount":            3,
						"parentConversationId": parentSubID,
						"waitingSteps":         []any{map[string]any{"stepIndex": 2}},
						"lastModifiedTime":     staleMod,
					},
					parentFlagID: map[string]any{
						"summary":             "Old Parent With Stale Subagent Flag",
						"status":              "CASCADE_RUN_STATUS_IDLE",
						"stepCount":           7,
						"hasRunningSubagents": true,
						"lastModifiedTime":    staleMod,
					},
				},
			})
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
			var req struct {
				CascadeID string `json:"cascadeId"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status":        "CASCADE_RUN_STATUS_IDLE",
				"numTotalSteps": 5,
				"trajectory": map[string]any{
					"trajectoryId": req.CascadeID,
					"cascadeId":    req.CascadeID,
					"steps": []any{
						map[string]any{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE"},
						map[string]any{"type": "CORTEX_STEP_TYPE_PLANNER_RESPONSE", "status": "CORTEX_STEP_STATUS_DONE", "plannerResponse": map[string]any{"response": "Old done."}},
					},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer mockUpstream.Close()

	port := mockUpstream.Listener.Addr().(*net.TCPAddr).Port
	p := proxy.NewProxy(inspector.NewInspector(time.Hour))
	defer p.Shutdown()
	p.SetTestUpstream(port, "test-token")

	sender := &capturePushSender{}
	notif := NewNotifierWithSender(config.NotificationConfig{Enabled: true}, sender)
	curNow := baseNow
	w := NewWatcher(p, notif)
	w.nowFunc = func() time.Time { return curNow }

	// Baseline sync + follow-up ticks must report 0 running and emit 0 notifications.
	w.scanOnce()
	curNow = curNow.Add(5 * time.Second)
	if running := w.scanOnce(); running != 0 {
		t.Fatalf("expected 0 running for stale subagent/flag sessions, got %d", running)
	}
	curNow = curNow.Add(5 * time.Second)
	w.scanOnce()

	if got := sender.snapshot(); len(got) != 0 {
		t.Fatalf("expected 0 pushes for stale waiting subagent & stale hasRunningSubagents flag, got %+v", got)
	}
}

func TestWatcher_AutoCompactNotifySkipsStaleAndPreRestartSessions(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	prefsPath := filepath.Join(t.TempDir(), "ai_assist_prefs.json")
	t.Setenv("MGY_AI_ASSIST_PREFS_PATH", prefsPath)

	// Simulate notify mode enabled 14 days before this gateway restart.
	baseNow := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	enabledAt := baseNow.Add(-14 * 24 * time.Hour).Format(time.RFC3339)

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"trajectorySummaries": map[string]any{
					"cid-ac-stale-10d": map[string]any{
						"status":           "CASCADE_RUN_STATUS_IDLE",
						"stepCount":        12,
						"summary":          "10-Day-Old Heavy Chat",
						"lastModifiedTime": baseNow.Add(-10 * 24 * time.Hour).Format(time.RFC3339),
					},
					"cid-ac-prerestart-4h": map[string]any{
						"status":           "CASCADE_RUN_STATUS_IDLE",
						"stepCount":        12,
						"summary":          "4-Hour-Old Already-Notified Chat",
						"lastModifiedTime": baseNow.Add(-4 * time.Hour).Format(time.RFC3339),
					},
					"cid-ac-fresh-3m": map[string]any{
						"status":           "CASCADE_RUN_STATUS_IDLE",
						"stepCount":        12,
						"summary":          "Fresh Active Chat",
						"lastModifiedTime": baseNow.Add(-3 * time.Minute).Format(time.RFC3339),
					},
				},
			})
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
			var req struct {
				CascadeID string `json:"cascadeId"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status":        "CASCADE_RUN_STATUS_IDLE",
				"numTotalSteps": 12,
				"trajectory": map[string]any{
					"trajectoryId": "traj-" + req.CascadeID,
					"steps": []any{
						map[string]any{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE"},
						map[string]any{"type": "CORTEX_STEP_TYPE_PLANNER_RESPONSE", "status": "CORTEX_STEP_STATUS_DONE", "plannerResponse": map[string]any{"response": "Done 1."}},
						map[string]any{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE"},
						map[string]any{"type": "CORTEX_STEP_TYPE_PLANNER_RESPONSE", "status": "CORTEX_STEP_STATUS_DONE", "plannerResponse": map[string]any{"response": "Done 2."}},
						map[string]any{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE"},
						map[string]any{"type": "CORTEX_STEP_TYPE_PLANNER_RESPONSE", "status": "CORTEX_STEP_STATUS_DONE", "plannerResponse": map[string]any{"response": "All done."}},
					},
				},
			})
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectoryGeneratorMetadata"):
			_, _ = w.Write([]byte(`{"generatorMetadata":[{"chatModel":{"model":"MODEL_PLACEHOLDER_M318","chatStartMetadata":{"contextWindowMetadata":{"maxContextTokens":"200000"}},"usage":{"inputTokens":"165000","outputTokens":"1500"}}}]}`))
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	defer srv.Close()

	// Pre-write persisted prefs with AutoCompactEnabledAt 14 days ago before starting Proxy/Watcher.
	prefsJSON := fmt.Sprintf(`{"autoCompactMode":"notify","autoCompactEnabledAt":%q,"autoCompactThresholdPercent":75,"autoCompactThresholdTokens":200000,"autoCompactSettleSec":90}`, enabledAt)
	if err := os.WriteFile(prefsPath, []byte(prefsJSON), 0o600); err != nil {
		t.Fatalf("write prefs: %v", err)
	}

	p := newTestProxyForNotifier(t, srv)
	defer p.Shutdown()
	sender := &capturePushSender{}
	n := NewNotifierWithSender(config.NotificationConfig{Enabled: true}, sender)

	curNow := baseNow
	w := NewWatcher(p, n)
	w.nowFunc = func() time.Time { return curNow }
	w.autoCompactEvalInterval = time.Millisecond

	// Initial baseline sync (at baseNow), first steady tick seeds idleSince, then tick 2m later (>90s settle).
	w.scanOnce()
	curNow = curNow.Add(5 * time.Second)
	w.scanOnce()
	curNow = curNow.Add(2 * time.Minute)
	w.scanOnce()

	pushes := sender.snapshot()
	if len(pushes) != 1 {
		t.Fatalf("expected only fresh 3m session to notify on restart (not 10d or 4h pre-restart sessions), got %d: %+v", len(pushes), pushes)
	}
	if pushes[0].CascadeID != "cid-ac-fresh-3m" || pushes[0].Category != "antigravity_auto_compact" {
		t.Fatalf("unexpected auto_compact push: %+v", pushes[0])
	}
}
