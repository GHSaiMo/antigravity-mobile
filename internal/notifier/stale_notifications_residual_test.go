package notifier

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/proxy"
	"antigravity-mobile/internal/testutil"
)

type failOnceSender struct {
	mu       sync.Mutex
	failLeft int
	payloads []PushPayload
}

func (f *failOnceSender) Send(_ context.Context, p PushPayload) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failLeft > 0 {
		f.failLeft--
		return errors.New("transient push error")
	}
	f.payloads = append(f.payloads, p)
	return nil
}

func (f *failOnceSender) snapshot() []PushPayload {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]PushPayload, len(f.payloads))
	copy(out, f.payloads)
	return out
}

func setupStaleResidualEnv(t *testing.T) string {
	t.Helper()
	home := testutil.TempHome(t)
	t.Setenv("MGY_DESKTOP_ACTIVE_MUTE", "0")
	t.Setenv("MGY_DESKTOP_ACTIVE_MUTE_APPROVALS", "0")
	t.Setenv("MGY_QUIET_HOURS_ENABLED", "0")
	t.Setenv("STALL_ALERT_MINUTES", "8")
	t.Setenv("CACHE_MISS_ALERT_MODE", "off")
	return home
}

// Fix 1: Pre-restart <12h RUNNING session holding an unclicked PendingInteraction WITHOUT
// waitingSteps (real Antigravity LS shape) must NOT re-blast NotifyAction or Push-to-Start on
// Tick 2 after restart, while still updating an existing Live Activity token, firing on a
// brand-new approval/resource change, and preserving normal completion pushes on <12h runs.
func TestWatcher_SuppressesPreRestartRunningApprovalWithoutWaitingSteps(t *testing.T) {
	tmpHome := setupStaleResidualEnv(t)
	const (
		preWaitCID  = "cid-prerestart-running-nowaitingsteps"
		liveRunCID  = "cid-live-running-then-approves"
		healProcCID = "cid-prerestart-running-heals-proceed"
		healDoneCID = "cid-prerestart-running-heals-done"
	)
	for _, cid := range []string{preWaitCID, liveRunCID, healProcCID, healDoneCID} {
		proxy.ClearTrajectoryCache(cid)
		id := cid
		t.Cleanup(func() { proxy.ClearTrajectoryCache(id) })
	}

	baseNow := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	var mu sync.Mutex
	curNow := baseNow
	preWaitCmd := "go test ./..."
	preWaitSteps := 2
	preWaitMod := baseNow.Add(-15 * time.Minute)
	liveRunHasPI := false
	liveRunSteps := 2
	liveRunMod := baseNow.Add(-2 * time.Minute)

	mockUpstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		mu.Lock()
		pwCmd, pwSteps, pwMod := preWaitCmd, preWaitSteps, preWaitMod
		lrPI, lrSteps, lrMod := liveRunHasPI, liveRunSteps, liveRunMod
		mu.Unlock()

		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"trajectorySummaries": map[string]any{
					preWaitCID: map[string]any{
						"summary":          "Pre-Restart Running Approval (No waitingSteps)",
						"status":           "CASCADE_RUN_STATUS_RUNNING",
						"stepCount":        pwSteps,
						"lastModifiedTime": pwMod.Format(time.RFC3339),
					},
					liveRunCID: map[string]any{
						"summary":          "Live Running Session",
						"status":           "CASCADE_RUN_STATUS_RUNNING",
						"stepCount":        lrSteps,
						"lastModifiedTime": lrMod.Format(time.RFC3339),
					},
					healProcCID: map[string]any{
						"summary":          "Pre-Restart Stuck Running With Plan",
						"status":           "CASCADE_RUN_STATUS_RUNNING",
						"stepCount":        2,
						"lastModifiedTime": baseNow.Add(-30 * time.Minute).Format(time.RFC3339),
					},
					healDoneCID: map[string]any{
						"summary":          "Recent Running Session Finished During Restart",
						"status":           "CASCADE_RUN_STATUS_RUNNING",
						"stepCount":        2,
						"lastModifiedTime": baseNow.Add(-3 * time.Minute).Format(time.RFC3339),
					},
				},
			})
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
			var req struct {
				CascadeID string `json:"cascadeId"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			switch req.CascadeID {
			case preWaitCID:
				_ = json.NewEncoder(w).Encode(map[string]any{
					"status":        "CASCADE_RUN_STATUS_RUNNING",
					"numTotalSteps": pwSteps,
					"trajectory": map[string]any{
						"trajectoryId": preWaitCID,
						"cascadeId":    preWaitCID,
						"steps": []any{
							map[string]any{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE"},
							map[string]any{
								"type":                 "CORTEX_STEP_TYPE_RUN_COMMAND",
								"status":               "CORTEX_STEP_STATUS_WAITING",
								"requestedInteraction": map[string]any{"runCommand": map[string]any{"commandLine": pwCmd}},
							},
						},
					},
				})
			case liveRunCID:
				step2 := map[string]any{
					"type":            "CORTEX_STEP_TYPE_PLANNER_RESPONSE",
					"status":          "CORTEX_STEP_STATUS_RUNNING",
					"plannerResponse": map[string]any{"thinking": "working..."},
				}
				if lrPI {
					step2 = map[string]any{
						"type":                 "CORTEX_STEP_TYPE_RUN_COMMAND",
						"status":               "CORTEX_STEP_STATUS_WAITING",
						"requestedInteraction": map[string]any{"runCommand": map[string]any{"commandLine": "npm run lint"}},
					}
				}
				_ = json.NewEncoder(w).Encode(map[string]any{
					"status":        "CASCADE_RUN_STATUS_RUNNING",
					"numTotalSteps": lrSteps,
					"trajectory": map[string]any{
						"trajectoryId": liveRunCID,
						"cascadeId":    liveRunCID,
						"steps": []any{
							map[string]any{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE"},
							step2,
						},
					},
				})
			case healProcCID:
				_ = json.NewEncoder(w).Encode(map[string]any{
					"status":        "CASCADE_RUN_STATUS_IDLE",
					"numTotalSteps": 2,
					"trajectory": map[string]any{
						"trajectoryId": healProcCID,
						"cascadeId":    healProcCID,
						"steps": []any{
							map[string]any{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE"},
							map[string]any{
								"type":   "CORTEX_STEP_TYPE_CODE_ACTION",
								"status": "CORTEX_STEP_STATUS_DONE",
								"codeAction": map[string]any{
									"isArtifactFile":   true,
									"artifactMetadata": map[string]any{"requestFeedback": true, "userFacing": true},
									"actionResult":     map[string]any{"edit": map[string]any{"absoluteUri": "file:///tmp/implementation_plan.md", "createFile": true}},
								},
							},
						},
					},
				})
			case healDoneCID:
				_ = json.NewEncoder(w).Encode(map[string]any{
					"status":        "CASCADE_RUN_STATUS_IDLE",
					"numTotalSteps": 2,
					"trajectory": map[string]any{
						"trajectoryId": healDoneCID,
						"cascadeId":    healDoneCID,
						"steps": []any{
							map[string]any{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE"},
							map[string]any{"type": "CORTEX_STEP_TYPE_PLANNER_RESPONSE", "status": "CORTEX_STEP_STATUS_DONE", "plannerResponse": map[string]any{"response": "Finished cleanly."}},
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
	var laReqs []APNsLiveActivityRequest
	apnsSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req APNsLiveActivityRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		laMu.Lock()
		laReqs = append(laReqs, req)
		laMu.Unlock()
		w.WriteHeader(http.StatusOK)
	}))
	defer apnsSrv.Close()

	store, err := NewPushDeviceStore(filepath.Join(tmpHome, "push_devices.json"))
	if err != nil {
		t.Fatalf("NewPushDeviceStore: %v", err)
	}
	// Device 1 has only PushToStartToken (must NOT start for pre-restart approvals).
	_ = store.UpsertLiveActivityStartToken("dev-start-only", "ios", sampleHexToken("aa11"), "production", nil)
	// Device 2 holds an existing update token for preWaitCID (MUST still receive update via SyncExistingFromDetails).
	_ = store.UpsertLiveActivityToken("dev-existing", "ios", preWaitCID, sampleHexToken("bb22"), "production")

	port := mockUpstream.Listener.Addr().(*net.TCPAddr).Port
	p := proxy.NewProxy(inspector.NewInspector(time.Hour))
	defer p.Shutdown()
	p.SetTestUpstream(port, "test-token")

	sender := &mockSender{}
	notif := NewNotifierWithSender(config.NotificationConfig{
		Enabled:                 true,
		APNSEnabled:             true,
		APNSRelayURL:            apnsSrv.URL,
		LiveActivityPushEnabled: true,
	}, sender)
	notif.AttachPushStore(store)
	notif.AttachAPNsClient(NewAPNsRelayClient(apnsSrv.URL, store), true)
	notif.LiveActivity().SetStartDelay(0)
	notif.LiveActivity().nowFunc = func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return curNow
	}

	w := NewWatcher(p, notif)
	w.nowFunc = func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return curNow
	}

	// Tick 1: Baseline sync.
	w.scanOnceWithMaxAge(0)

	// Tick 2: Pre-restart approvals (preWaitCID, healProcCID) must be silently seeded with 0 alert
	// and 0 Push-to-Start; healDoneCID (<12h completed) still fires NotifyCompleted normally.
	mu.Lock()
	curNow = curNow.Add(5 * time.Second)
	mu.Unlock()
	w.scanOnceWithMaxAge(0)

	for _, pl := range sender.snapshot() {
		if pl.CascadeID == preWaitCID || pl.CascadeID == healProcCID {
			t.Fatalf("pre-restart approval/proceed must NOT alert on Tick 2, got %+v", pl)
		}
	}
	doneCount := 0
	for _, pl := range sender.snapshot() {
		if pl.CascadeID == healDoneCID && pl.Category == "antigravity_complete" {
			doneCount++
		}
	}
	if doneCount != 1 {
		t.Fatalf("expected <12h completed session %s to still emit NotifyCompleted, got %d (%+v)", healDoneCID, doneCount, sender.snapshot())
	}

	laMu.Lock()
	preWaitStarts, preWaitUpdates := 0, 0
	for _, req := range laReqs {
		if req.Attributes != nil && req.Attributes.CascadeID == preWaitCID && req.Event == "start" {
			preWaitStarts++
		}
		if req.Event == "update" && req.CollapseID == liveActivityCollapseID(preWaitCID) {
			preWaitUpdates++
		}
		if req.Attributes != nil && req.Attributes.CascadeID == healProcCID && req.Event == "start" {
			t.Fatalf("expected 0 Push-to-Start for pre-restart healed plan %s, got %+v", healProcCID, req)
		}
	}
	laMu.Unlock()
	if preWaitStarts != 0 {
		t.Fatalf("expected 0 Push-to-Start for pre-restart approval %s, got %d", preWaitCID, preWaitStarts)
	}
	if preWaitUpdates != 1 {
		t.Fatalf("expected existing Live Activity update token for %s to receive 1 update, got %d", preWaitCID, preWaitUpdates)
	}

	// Tick 3 (Positive controls):
	// (a) liveRunCID cleared baselineRunning on Tick 2 (had no PI); now a brand-new PI arrives -> MUST alert!
	// (b) preWaitCID gets a brand-new command target on the SAME step (b546d20b resource change) -> MUST alert!
	mu.Lock()
	curNow = curNow.Add(5 * time.Second)
	liveRunHasPI = true
	preWaitCmd = "git status"
	mu.Unlock()
	proxy.ClearTrajectoryCache(liveRunCID)
	proxy.ClearTrajectoryCache(preWaitCID)
	w.scanOnceWithMaxAge(0)

	liveAlerts, preNewResourceAlerts := 0, 0
	for _, pl := range sender.snapshot() {
		if pl.CascadeID == liveRunCID && strings.Contains(pl.Category, "action") {
			liveAlerts++
		}
		if pl.CascadeID == preWaitCID && strings.Contains(pl.Category, "action") {
			preNewResourceAlerts++
		}
	}
	if liveAlerts != 1 {
		t.Fatalf("expected live RUNNING session hitting new approval after baseline to alert once, got %d", liveAlerts)
	}
	if preNewResourceAlerts != 1 {
		t.Fatalf("expected same-step new resource fingerprint (b546d20b) on %s to alert once, got %d", preWaitCID, preNewResourceAlerts)
	}
}

// Fix 2: Live Activity Push-to-Start must NOT repeat every 2h (liveActivityStartRunTTL) for an
// unchanged abandoned approval or frozen run, while still allowing Push-to-Start on a new
// same-step different-resource approval (b546d20b), after EndSession, and preserving allowStart=true
// under monotonic coalescer merging.
func TestWatcher_LiveActivityDoesNotRepeatPushToStartPast2hTTLAndMergesCoalescer(t *testing.T) {
	tmpHome := setupStaleResidualEnv(t)
	const cid = "cid-la-no-2h-repeat"
	proxy.ClearTrajectoryCache(cid)
	t.Cleanup(func() { proxy.ClearTrajectoryCache(cid) })

	baseNow := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	var mu sync.Mutex
	curNow := baseNow
	status := "CASCADE_RUN_STATUS_IDLE"
	steps := 2
	cmd := "go test ./..."
	hasPI := false

	mockUpstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		mu.Lock()
		st, sc, c, pi := status, steps, cmd, hasPI
		mu.Unlock()
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"trajectorySummaries": map[string]any{
					cid: map[string]any{
						"summary":          "LA 2h Repeat Guard",
						"status":           st,
						"stepCount":        sc,
						"lastModifiedTime": baseNow.Format(time.RFC3339),
					},
				},
			})
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
			step2 := map[string]any{"type": "CORTEX_STEP_TYPE_PLANNER_RESPONSE", "status": "CORTEX_STEP_STATUS_DONE", "plannerResponse": map[string]any{"response": "Done"}}
			if pi {
				step2 = map[string]any{
					"type":                 "CORTEX_STEP_TYPE_RUN_COMMAND",
					"status":               "CORTEX_STEP_STATUS_WAITING",
					"requestedInteraction": map[string]any{"runCommand": map[string]any{"commandLine": c}},
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status":        st,
				"numTotalSteps": sc,
				"trajectory": map[string]any{
					"trajectoryId": cid,
					"cascadeId":    cid,
					"steps": []any{
						map[string]any{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE"},
						step2,
					},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer mockUpstream.Close()

	var laMu sync.Mutex
	startCount := 0
	apnsSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req APNsLiveActivityRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		if req.Event == "start" {
			laMu.Lock()
			startCount++
			laMu.Unlock()
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer apnsSrv.Close()

	store, err := NewPushDeviceStore(filepath.Join(tmpHome, "push_devices.json"))
	if err != nil {
		t.Fatalf("NewPushDeviceStore: %v", err)
	}
	store.nowFunc = func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return curNow
	}
	_ = store.UpsertLiveActivityStartToken("dev-la-2h", "ios", sampleHexToken("cc44"), "production", nil)

	port := mockUpstream.Listener.Addr().(*net.TCPAddr).Port
	p := proxy.NewProxy(inspector.NewInspector(time.Hour))
	defer p.Shutdown()
	p.SetTestUpstream(port, "test-token")

	sender := &mockSender{}
	notif := NewNotifierWithSender(config.NotificationConfig{
		Enabled:                 true,
		APNSEnabled:             true,
		APNSRelayURL:            apnsSrv.URL,
		LiveActivityPushEnabled: true,
	}, sender)
	notif.AttachPushStore(store)
	notif.AttachAPNsClient(NewAPNsRelayClient(apnsSrv.URL, store), true)
	la := notif.LiveActivity()
	la.SetStartDelay(0)
	la.nowFunc = func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return curNow
	}

	w := NewWatcher(p, notif)
	w.nowFunc = func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return curNow
	}

	// 1. Baseline sync while IDLE.
	w.scanOnceWithMaxAge(0)

	// 2. Live RUNNING + PendingInteraction arrives -> Push-to-Start #1 fires.
	mu.Lock()
	curNow = curNow.Add(5 * time.Second)
	status = "CASCADE_RUN_STATUS_RUNNING"
	hasPI = true
	mu.Unlock()
	proxy.ClearTrajectoryCache(cid)
	w.scanOnceWithMaxAge(0)

	laMu.Lock()
	gotStarts := startCount
	laMu.Unlock()
	if gotStarts != 1 {
		t.Fatalf("expected 1 initial Push-to-Start, got %d", gotStarts)
	}

	// 3. Advance 2h15m past liveActivityStartRunTTL (user swiped card away -> still only PushToStartToken).
	// Both Watcher polling AND direct SyncFromDetails on the unchanged track must NOT re-start!
	mu.Lock()
	curNow = curNow.Add(2*time.Hour + 15*time.Minute)
	mu.Unlock()
	proxy.ClearTrajectoryCache(cid)
	w.scanOnceWithMaxAge(0)
	w.scanOnceWithMaxAge(0)

	det, err := p.FetchTrajectoryDetails(cid, 0)
	if err != nil || det == nil {
		t.Fatalf("FetchTrajectoryDetails: %v", err)
	}
	la.SyncFromDetails(context.Background(), det)

	laMu.Lock()
	gotStarts = startCount
	laMu.Unlock()
	if gotStarts != 1 {
		t.Fatalf("Push-to-Start must NOT repeat past 2h TTL for unchanged approval, got %d starts", gotStarts)
	}

	// 4. Same-step different resource approval (b546d20b) arrives >2h later -> Push-to-Start #2 MUST fire!
	mu.Lock()
	curNow = curNow.Add(5 * time.Second)
	cmd = "git diff --stat"
	mu.Unlock()
	proxy.ClearTrajectoryCache(cid)
	w.scanOnceWithMaxAge(0)

	laMu.Lock()
	gotStarts = startCount
	laMu.Unlock()
	if gotStarts != 2 {
		t.Fatalf("expected Push-to-Start #2 on same-step different resource past 2h, got %d", gotStarts)
	}

	// 5. EndSession clears startedSteps/startedPendingKey -> new run on same step count Push-to-Starts cleanly!
	mu.Lock()
	curNow = curNow.Add(10 * time.Second)
	status = "CASCADE_RUN_STATUS_IDLE"
	hasPI = false
	mu.Unlock()
	proxy.ClearTrajectoryCache(cid)
	w.scanOnceWithMaxAge(0)

	mu.Lock()
	curNow = curNow.Add(10 * time.Second)
	status = "CASCADE_RUN_STATUS_RUNNING"
	hasPI = true
	mu.Unlock()
	proxy.ClearTrajectoryCache(cid)
	w.scanOnceWithMaxAge(0)

	laMu.Lock()
	gotStarts = startCount
	laMu.Unlock()
	if gotStarts != 3 {
		t.Fatalf("expected Push-to-Start #3 after EndSession cleared run markers, got %d", gotStarts)
	}

	// 6. Coalescer monotonic merge: EnqueueLatest(true) followed by EnqueueExistingLatest(false)
	// while in-flight must preserve allowStart=true.
	la.coalesceMu.Lock()
	la.coalesceInFlight["cid-merge"] = true
	la.coalesceMu.Unlock()
	la.EnqueueLatest(&proxy.TrajectoryDetails{CascadeID: "cid-merge", Status: "CASCADE_RUN_STATUS_RUNNING"})
	la.EnqueueExistingLatest(&proxy.TrajectoryDetails{CascadeID: "cid-merge", Status: "CASCADE_RUN_STATUS_RUNNING"})
	la.coalesceMu.Lock()
	slot := la.pendingLatest["cid-merge"]
	delete(la.pendingLatest, "cid-merge")
	delete(la.coalesceInFlight, "cid-merge")
	la.coalesceMu.Unlock()
	if !slot.allowStart {
		t.Fatalf("expected monotonic coalescer merge to preserve allowStart=true after EnqueueExistingLatest")
	}
}

// Fix 3: Live-started stuck RUNNING fires at most 1 stall alert per frozen progress signature
// (retries on transient error, re-arms after real progress), AND 14d baselineStaleRunning probes
// details at most once until summaryProgressed (retrying if probe failed transiently).
func TestWatcher_StallAlertFiresOncePerFrozenSignatureAndSkipsZombiePolling(t *testing.T) {
	setupStaleResidualEnv(t)
	const (
		liveCID   = "cid-live-stall-once"
		zombieCID = "cid-zombie-running-no-5s-poll"
	)
	for _, cid := range []string{liveCID, zombieCID} {
		proxy.ClearTrajectoryCache(cid)
		id := cid
		t.Cleanup(func() { proxy.ClearTrajectoryCache(id) })
	}

	baseNow := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	var mu sync.Mutex
	curNow := baseNow
	liveThinking := "initial analysis"
	zombieSteps := 2
	zombieMod := baseNow.Add(-14 * 24 * time.Hour)
	zombieFailNext := 1
	var zombieDetailFetches atomic.Int32

	mockUpstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		mu.Lock()
		lt := liveThinking
		zs, zm := zombieSteps, zombieMod
		mu.Unlock()
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"trajectorySummaries": map[string]any{
					liveCID: map[string]any{
						"summary":          "Live Stall Session",
						"status":           "CASCADE_RUN_STATUS_RUNNING",
						"stepCount":        2,
						"lastModifiedTime": baseNow.Format(time.RFC3339),
					},
					zombieCID: map[string]any{
						"summary":          "14d Zombie Running Both",
						"status":           "CASCADE_RUN_STATUS_RUNNING",
						"stepCount":        zs,
						"lastModifiedTime": zm.Format(time.RFC3339),
					},
				},
			})
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
			var req struct {
				CascadeID string `json:"cascadeId"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			if req.CascadeID == zombieCID {
				zombieDetailFetches.Add(1)
				mu.Lock()
				shouldFail := zombieFailNext > 0
				if shouldFail {
					zombieFailNext--
				}
				mu.Unlock()
				if shouldFail {
					http.Error(w, "transient error", http.StatusInternalServerError)
					return
				}
				steps := []any{
					map[string]any{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE"},
					map[string]any{"type": "CORTEX_STEP_TYPE_PLANNER_RESPONSE", "status": "CORTEX_STEP_STATUS_RUNNING", "plannerResponse": map[string]any{"thinking": "hung 14d ago"}},
				}
				for len(steps) < zs {
					steps = append(steps, map[string]any{"type": "CORTEX_STEP_TYPE_VIEW_FILE", "status": "CORTEX_STEP_STATUS_DONE"})
				}
				_ = json.NewEncoder(w).Encode(map[string]any{
					"status":        "CASCADE_RUN_STATUS_RUNNING",
					"numTotalSteps": zs,
					"trajectory": map[string]any{
						"trajectoryId": zombieCID,
						"cascadeId":    zombieCID,
						"steps":        steps,
					},
				})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status":        "CASCADE_RUN_STATUS_RUNNING",
				"numTotalSteps": 2,
				"trajectory": map[string]any{
					"trajectoryId": liveCID,
					"cascadeId":    liveCID,
					"steps": []any{
						map[string]any{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE"},
						map[string]any{"type": "CORTEX_STEP_TYPE_PLANNER_RESPONSE", "status": "CORTEX_STEP_STATUS_RUNNING", "plannerResponse": map[string]any{"thinking": lt}},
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

	// First stall alert send fails transiently to verify lastStallAlertedSig rollback + retry!
	sender := &failOnceSender{failLeft: 1}
	notif := NewNotifierWithSender(config.NotificationConfig{Enabled: true}, sender)
	w := NewWatcher(p, notif)
	w.stallThreshold = 8 * time.Minute
	w.nowFunc = func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return curNow
	}

	// Tick 1: baseline sync.
	w.scanOnceWithMaxAge(0)

	// Tick 2: liveCID records progress baseline; zombieCID probe fails transiently (must NOT latch baselineStaleProbed).
	mu.Lock()
	curNow = curNow.Add(10 * time.Second)
	mu.Unlock()
	w.scanOnceWithMaxAge(0)
	if got := zombieDetailFetches.Load(); got != 1 {
		t.Fatalf("expected 1 failed zombie probe on Tick 2, got %d", got)
	}

	// Tick 3: zombieCID retries probe and SUCCEEDS -> latches baselineStaleProbed = true.
	mu.Lock()
	curNow = curNow.Add(10 * time.Second)
	mu.Unlock()
	proxy.ClearTrajectoryCache(zombieCID)
	w.scanOnceWithMaxAge(0)
	if got := zombieDetailFetches.Load(); got != 2 {
		t.Fatalf("expected zombieCID to retry probe after transient error (total 2), got %d", got)
	}

	// Tick 4 (+8m): liveCID triggers stall alert #1 -> fails transiently -> rolls back lastStallAlertedSig!
	mu.Lock()
	curNow = curNow.Add(8 * time.Minute)
	mu.Unlock()
	proxy.ClearTrajectoryCache(liveCID)
	w.scanOnceWithMaxAge(0)
	if got := len(sender.snapshot()); got != 0 {
		t.Fatalf("expected 0 delivered alerts on transient send failure, got %d", got)
	}

	// Tick 5 (+5s): liveCID retries stall alert #1 -> SUCCEEDS and latches lastStallAlertedSig!
	mu.Lock()
	curNow = curNow.Add(5 * time.Second)
	mu.Unlock()
	proxy.ClearTrajectoryCache(liveCID)
	w.scanOnceWithMaxAge(0)
	if got := len(sender.snapshot()); got != 1 || sender.snapshot()[0].Category != "task_stall_alert" {
		t.Fatalf("expected 1 retried task_stall_alert, got %+v", sender.snapshot())
	}

	// Ticks 6 & 7 (+1h05m, +2h10m with DedupCache wiped): liveCID stays frozen -> MUST NOT re-alert!
	// Also zombieCID MUST have 0 additional GetCascadeTrajectory polls!
	for i := 0; i < 2; i++ {
		mu.Lock()
		curNow = curNow.Add(1*time.Hour + 5*time.Minute)
		mu.Unlock()
		notif.Dedup().Cleanup(0)
		proxy.ClearTrajectoryCache(liveCID)
		w.scanOnceWithMaxAge(0)
	}
	if got := len(sender.snapshot()); got != 1 {
		t.Fatalf("frozen stall signature must NOT spam hourly stall alerts, got %d pushes", got)
	}
	if got := zombieDetailFetches.Load(); got != 2 {
		t.Fatalf("probed baselineStaleRunning zombie must NOT be polled on subsequent ticks, got %d fetches (want 2)", got)
	}

	// Real progress occurs on liveCID -> clears lastStallAlertedSig -> stalls 8m again -> MUST fire 2nd alert!
	mu.Lock()
	curNow = curNow.Add(5 * time.Second)
	liveThinking = "initial analysis + second wave of reasoning"
	mu.Unlock()
	proxy.ClearTrajectoryCache(liveCID)
	w.scanOnceWithMaxAge(0)

	mu.Lock()
	curNow = curNow.Add(8 * time.Minute)
	mu.Unlock()
	notif.Dedup().Cleanup(0)
	proxy.ClearTrajectoryCache(liveCID)
	w.scanOnceWithMaxAge(0)
	if got := len(sender.snapshot()); got != 2 {
		t.Fatalf("expected 2nd stall alert after genuine progress followed by a new 8m stall, got %d", got)
	}

	// Resuming zombieCID (stepCount + lastModifiedTime advance) clears baselineStaleProbed -> polls again!
	mu.Lock()
	curNow = curNow.Add(5 * time.Second)
	zombieSteps = 3
	zombieMod = curNow
	mu.Unlock()
	proxy.ClearTrajectoryCache(zombieCID)
	w.scanOnceWithMaxAge(0)
	if got := zombieDetailFetches.Load(); got != 3 {
		t.Fatalf("expected resumed zombieCID to immediately resume detail polling (want 3), got %d", got)
	}
}

// 660211b4 off-by-1 bug fix: when a 14d-old stuck RUNNING summary lags 1 step behind details
// (summary.stepCount=4, details.TotalSteps=5), 660211b4 mutates local `steps=5` before checking
// suppressStaleTerminal. Checking `job.steps <= job.prevSteps` prevents a spurious NotifyCompleted!
func TestWatcher_SuppressesZombieRunningHealWhenDetailsTotalStepsExceedsSummaryStepCount(t *testing.T) {
	setupStaleResidualEnv(t)
	const cid = "cid-zombie-660211b4-offby1"
	proxy.ClearTrajectoryCache(cid)
	t.Cleanup(func() { proxy.ClearTrajectoryCache(cid) })

	baseNow := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	var mu sync.Mutex
	curNow := baseNow
	summaryStatus := "CASCADE_RUN_STATUS_RUNNING"
	summarySteps := 4
	summaryMod := baseNow.Add(-14 * 24 * time.Hour)
	detailStatus := "CASCADE_RUN_STATUS_IDLE"
	detailSteps := 5

	mockUpstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		mu.Lock()
		sSt, sSc, sMod, dSt, dSc := summaryStatus, summarySteps, summaryMod, detailStatus, detailSteps
		mu.Unlock()
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"trajectorySummaries": map[string]any{
					cid: map[string]any{
						"summary":          "14d Lagging Running Summary",
						"status":           sSt,
						"stepCount":        sSc,
						"lastModifiedTime": sMod.Format(time.RFC3339),
					},
				},
			})
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
			steps := make([]any, dSc)
			steps[0] = map[string]any{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE"}
			for i := 1; i < dSc-1; i++ {
				steps[i] = map[string]any{"type": "CORTEX_STEP_TYPE_VIEW_FILE", "status": "CORTEX_STEP_STATUS_DONE"}
			}
			steps[dSc-1] = map[string]any{"type": "CORTEX_STEP_TYPE_PLANNER_RESPONSE", "status": "CORTEX_STEP_STATUS_DONE", "plannerResponse": map[string]any{"response": "Finished 2 weeks ago."}}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status":        dSt,
				"numTotalSteps": dSc,
				"trajectory": map[string]any{
					"trajectoryId": cid,
					"cascadeId":    cid,
					"steps":        steps,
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

	sender := &mockSender{}
	notif := NewNotifierWithSender(config.NotificationConfig{Enabled: true}, sender)
	w := NewWatcher(p, notif)
	w.nowFunc = func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return curNow
	}

	// Tick 1 (baseline sync) + Tick 2 (660211b4 heals RUNNING(4) -> IDLE(5)): MUST emit 0 pushes!
	w.scanOnceWithMaxAge(0)
	mu.Lock()
	curNow = curNow.Add(5 * time.Second)
	mu.Unlock()
	if running := w.scanOnceWithMaxAge(0); running != 0 {
		t.Fatalf("expected 0 running after off-by-1 zombie heal, got %d", running)
	}
	if got := sender.snapshot(); len(got) != 0 {
		t.Fatalf("expected 0 completion notifications when 14d RUNNING(4) heals to IDLE(5), got %+v", got)
	}

	// User resumes the 14d chat today -> RUNNING(6) -> IDLE(7) -> MUST emit 1 NotifyCompleted!
	mu.Lock()
	curNow = curNow.Add(10 * time.Second)
	summaryStatus = "CASCADE_RUN_STATUS_RUNNING"
	summarySteps = 6
	summaryMod = curNow
	detailStatus = "CASCADE_RUN_STATUS_RUNNING"
	detailSteps = 6
	mu.Unlock()
	proxy.ClearTrajectoryCache(cid)
	w.scanOnceWithMaxAge(0)

	mu.Lock()
	curNow = curNow.Add(10 * time.Second)
	summaryStatus = "CASCADE_RUN_STATUS_IDLE"
	summarySteps = 7
	summaryMod = curNow
	detailStatus = "CASCADE_RUN_STATUS_IDLE"
	detailSteps = 7
	mu.Unlock()
	proxy.ClearTrajectoryCache(cid)
	w.scanOnceWithMaxAge(0)

	if got := sender.snapshot(); len(got) != 1 || got[0].Category != "antigravity_complete" {
		t.Fatalf("expected 1 NotifyCompleted after genuinely resuming 14d session, got %+v", got)
	}
}

// Verifies that when a 14d-old baselineStaleRunning session is probed while still RUNNING on
// Tick 2 (setting baselineStaleProbed=true) and its upstream summary LATER flips RUNNING -> IDLE
// at unchanged stepCount and lastModifiedTime, Pass 3 suppresses the stale terminal transition
// (0 pushes) and cleanly clears baselineStaleRunning & baselineStaleProbed.
func TestWatcher_SuppressesProbedZombieRunningSummaryReconcileToIdle(t *testing.T) {
	setupStaleResidualEnv(t)
	const cid = "cid-zombie-probed-then-reconciles-idle"
	proxy.ClearTrajectoryCache(cid)
	t.Cleanup(func() { proxy.ClearTrajectoryCache(cid) })

	baseNow := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	staleMod := baseNow.Add(-14 * 24 * time.Hour)
	var mu sync.Mutex
	curNow := baseNow
	status := "CASCADE_RUN_STATUS_RUNNING"

	mockUpstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		mu.Lock()
		st := status
		mu.Unlock()
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"trajectorySummaries": map[string]any{
					cid: map[string]any{
						"summary":          "14d Probed Zombie Reconciling To Idle",
						"status":           st,
						"stepCount":        2,
						"lastModifiedTime": staleMod.Format(time.RFC3339),
					},
				},
			})
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
			lastStepStatus := "CORTEX_STEP_STATUS_RUNNING"
			if st != "CASCADE_RUN_STATUS_RUNNING" {
				lastStepStatus = "CORTEX_STEP_STATUS_DONE"
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status":        st,
				"numTotalSteps": 2,
				"trajectory": map[string]any{
					"trajectoryId": cid,
					"cascadeId":    cid,
					"steps": []any{
						map[string]any{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE"},
						map[string]any{"type": "CORTEX_STEP_TYPE_PLANNER_RESPONSE", "status": lastStepStatus, "plannerResponse": map[string]any{"response": "Old reply."}},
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

	sender := &mockSender{}
	notif := NewNotifierWithSender(config.NotificationConfig{Enabled: true}, sender)
	w := NewWatcher(p, notif)
	w.nowFunc = func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return curNow
	}

	// Tick 1 (baseline sync) + Tick 2 (probed while still RUNNING -> baselineStaleProbed = true).
	w.scanOnceWithMaxAge(0)
	mu.Lock()
	curNow = curNow.Add(5 * time.Second)
	mu.Unlock()
	w.scanOnceWithMaxAge(0)

	w.mu.RLock()
	stBefore := *w.knownSessions[cid]
	w.mu.RUnlock()
	if !stBefore.baselineStaleRunning || !stBefore.baselineStaleProbed {
		t.Fatalf("expected baselineStaleRunning=true and baselineStaleProbed=true after Tick 2, got %+v", stBefore)
	}

	// Tick 3: upstream summary reconciles RUNNING -> IDLE at unchanged stepCount=2 and stale lastModifiedTime.
	mu.Lock()
	curNow = curNow.Add(5 * time.Second)
	status = "CASCADE_RUN_STATUS_IDLE"
	mu.Unlock()
	proxy.ClearTrajectoryCache(cid)
	if r := w.scanOnceWithMaxAge(0); r != 0 {
		t.Fatalf("expected 0 running after zombie reconcile to IDLE, got %d", r)
	}
	if got := sender.snapshot(); len(got) != 0 {
		t.Fatalf("expected 0 notifications when 14d probed zombie reconciles RUNNING -> IDLE, got %+v", got)
	}

	w.mu.RLock()
	stAfter := *w.knownSessions[cid]
	w.mu.RUnlock()
	if stAfter.baselineStaleRunning || stAfter.baselineStaleProbed || stAfter.lastStatus != "CASCADE_RUN_STATUS_IDLE" {
		t.Fatalf("expected baselineStaleRunning & baselineStaleProbed cleared and lastStatus=IDLE, got %+v", stAfter)
	}
}

// Fixes 4 & 6: A 14-day-old stuck RUNNING child subagent (with or without waitingSteps) must NOT
// wedge the parent in waitingForBackground, must NOT trigger NotifyProceed/NotifyAction, and must
// NOT fire spurious NotifyCompleted when cleared. Also verifies else if job.hasSubagent honors
// nextBaselineWaiting.
func TestWatcher_Suppresses14dRunningChildSubagentAndHasSubagentBaseline(t *testing.T) {
	setupStaleResidualEnv(t)
	const (
		parentID = "cid-h3a-14d-parent"
		childID  = "cid-h3a-14d-running-child"
		baseCID  = "cid-has-subagent-baseline"
	)
	for _, cid := range []string{parentID, childID, baseCID} {
		proxy.ClearTrajectoryCache(cid)
		id := cid
		t.Cleanup(func() { proxy.ClearTrajectoryCache(id) })
	}

	baseNow := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	staleMod := baseNow.Add(-14 * 24 * time.Hour).Format(time.RFC3339)
	recentMod := baseNow.Add(-2 * time.Minute).Format(time.RFC3339)
	var mu sync.Mutex
	curNow := baseNow
	childStatus := "CASCADE_RUN_STATUS_RUNNING"
	baseSubActive := false

	mockUpstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		mu.Lock()
		cSt := childStatus
		bSub := baseSubActive
		mu.Unlock()
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"trajectorySummaries": map[string]any{
					parentID: map[string]any{
						"summary":          "14d Parent With 14d Running Child",
						"status":           "CASCADE_RUN_STATUS_IDLE",
						"stepCount":        2,
						"lastModifiedTime": staleMod,
					},
					childID: map[string]any{
						"summary":              "14d Stuck Running Child",
						"status":               cSt,
						"stepCount":            2,
						"parentConversationId": parentID,
						"waitingSteps":         []any{map[string]any{"stepIndex": 1}},
						"lastModifiedTime":     staleMod,
					},
					baseCID: map[string]any{
						"summary":             "Recent Baseline Waiting Parent",
						"status":              "CASCADE_RUN_STATUS_WAITING_FOR_USER",
						"stepCount":           2,
						"hasRunningSubagents": bSub,
						"lastModifiedTime":    recentMod,
					},
				},
			})
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
			var req struct {
				CascadeID string `json:"cascadeId"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			switch req.CascadeID {
			case parentID:
				_ = json.NewEncoder(w).Encode(map[string]any{
					"status":        "CASCADE_RUN_STATUS_IDLE",
					"numTotalSteps": 2,
					"trajectory": map[string]any{
						"trajectoryId": parentID,
						"cascadeId":    parentID,
						"steps": []any{
							map[string]any{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE"},
							map[string]any{
								"type":   "CORTEX_STEP_TYPE_CODE_ACTION",
								"status": "CORTEX_STEP_STATUS_DONE",
								"codeAction": map[string]any{
									"isArtifactFile":   true,
									"artifactMetadata": map[string]any{"requestFeedback": true, "userFacing": true},
									"actionResult":     map[string]any{"edit": map[string]any{"absoluteUri": "file:///tmp/implementation_plan.md", "createFile": true}},
								},
							},
						},
					},
				})
			case childID:
				_ = json.NewEncoder(w).Encode(map[string]any{
					"status":        cSt,
					"numTotalSteps": 2,
					"trajectory": map[string]any{
						"trajectoryId": childID,
						"cascadeId":    childID,
						"metadata":     map[string]any{"parentConversationId": parentID},
						"steps": []any{
							map[string]any{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE"},
							map[string]any{
								"type":                 "CORTEX_STEP_TYPE_RUN_COMMAND",
								"status":               "CORTEX_STEP_STATUS_WAITING",
								"requestedInteraction": map[string]any{"runCommand": map[string]any{"commandLine": "echo stale-child"}},
							},
						},
					},
				})
			case baseCID:
				_ = json.NewEncoder(w).Encode(map[string]any{
					"status":        "CASCADE_RUN_STATUS_WAITING_FOR_USER",
					"numTotalSteps": 2,
					"trajectory": map[string]any{
						"trajectoryId": baseCID,
						"cascadeId":    baseCID,
						"steps": []any{
							map[string]any{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE"},
							map[string]any{
								"type":                 "CORTEX_STEP_TYPE_RUN_COMMAND",
								"status":               "CORTEX_STEP_STATUS_WAITING",
								"requestedInteraction": map[string]any{"runCommand": map[string]any{"commandLine": "echo pre-restart"}},
							},
						},
					},
				})
			default:
				http.NotFound(w, r)
			}
		case strings.HasSuffix(r.URL.Path, "/ListBackgroundTasks"):
			_, _ = w.Write([]byte(`{}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer mockUpstream.Close()

	port := mockUpstream.Listener.Addr().(*net.TCPAddr).Port
	p := proxy.NewProxy(inspector.NewInspector(time.Hour))
	defer p.Shutdown()
	p.SetTestUpstream(port, "test-token")

	sender := &mockSender{}
	notif := NewNotifierWithSender(config.NotificationConfig{Enabled: true}, sender)
	w := NewWatcher(p, notif)
	w.nowFunc = func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return curNow
	}

	// Tick 1: baseline sync — 14d RUNNING child must NOT wedge parent or block IdleSince().
	w.scanOnceWithMaxAge(0)
	if _, idle := w.IdleSince(); !idle {
		t.Fatalf("expected 14d RUNNING child subagent NOT to block IdleSince()")
	}

	// Tick 2: parent stays calm (0 running, 0 pushes).
	mu.Lock()
	curNow = curNow.Add(5 * time.Second)
	mu.Unlock()
	if r := w.scanOnceWithMaxAge(0); r != 0 {
		t.Fatalf("expected 0 running for 14d RUNNING child subagent, got %d", r)
	}

	// Tick 3: child reconciles to IDLE (no spurious NotifyCompleted), and baseCID toggles
	// hasRunningSubagents=true while still baselineWaiting with unchanged summary -> 0 alerts!
	mu.Lock()
	curNow = curNow.Add(5 * time.Second)
	childStatus = "CASCADE_RUN_STATUS_IDLE"
	baseSubActive = true
	mu.Unlock()
	proxy.ClearTrajectoryCache(parentID)
	proxy.ClearTrajectoryCache(baseCID)
	w.scanOnceWithMaxAge(0)

	if got := sender.snapshot(); len(got) != 0 {
		t.Fatalf("expected 0 pushes for 14d RUNNING child clear & baseline hasSubagent, got %+v", got)
	}
}

// Fix 7: OnTrajectoryUpdate must honor Watcher's guards for baselineStaleRunning, already-notified
// approvals past 2h DedupCache expiry, and st == nil stale step timestamps (>6h), while keeping
// zero-latency live approval alerts when a brand-new approval arrives before Watcher's next tick.
func TestNotifier_OnTrajectoryUpdateRespectsWatcherGuardsAndStaleStepTimestamps(t *testing.T) {
	tmpHome := setupStaleResidualEnv(t)
	baseNow := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	var mu sync.Mutex
	curNow := baseNow

	var laMu sync.Mutex
	var laEvents []string
	apnsSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req APNsLiveActivityRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		laMu.Lock()
		laEvents = append(laEvents, req.Event)
		laMu.Unlock()
		w.WriteHeader(http.StatusOK)
	}))
	defer apnsSrv.Close()

	store, err := NewPushDeviceStore(filepath.Join(tmpHome, "push_devices.json"))
	if err != nil {
		t.Fatalf("NewPushDeviceStore: %v", err)
	}
	_ = store.UpsertLiveActivityStartToken("dev-ws-guard", "ios", sampleHexToken("dd55"), "production", nil)

	p := proxy.NewProxy(inspector.NewInspector(time.Hour))
	defer p.Shutdown()
	sender := &mockSender{}
	notif := NewNotifierWithSender(config.NotificationConfig{
		Enabled:                 true,
		APNSEnabled:             true,
		APNSRelayURL:            apnsSrv.URL,
		LiveActivityPushEnabled: true,
	}, sender)
	notif.AttachPushStore(store)
	notif.AttachAPNsClient(NewAPNsRelayClient(apnsSrv.URL, store), true)
	notif.LiveActivity().SetStartDelay(0)
	notif.LiveActivity().nowFunc = func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return curNow
	}

	w := NewWatcher(p, notif)
	w.nowFunc = func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return curNow
	}

	pi := &proxy.PendingInteraction{Type: "run_command", Target: "echo ok", StepIndex: 1}
	appKey := pendingInteractionApprovalKey(pi)

	// Seed Watcher state directly for (a) zombie RUNNING and (b) already-notified approval.
	w.mu.Lock()
	w.knownSessions["cid-ws-zombie"] = &sessionTrackingState{
		lastStatus:           "CASCADE_RUN_STATUS_RUNNING",
		baselineStaleRunning: true,
	}
	w.knownSessions["cid-ws-already-notified"] = &sessionTrackingState{
		lastStatus:         "CASCADE_RUN_STATUS_RUNNING",
		pendingApprovalKey: appKey,
	}
	w.mu.Unlock()

	// (a) baselineStaleRunning -> 0 alert & 0 Live Activity.
	notif.OnTrajectoryUpdate(&proxy.TrajectoryDetails{
		CascadeID:          "cid-ws-zombie",
		Title:              "Zombie",
		Status:             "CASCADE_RUN_STATUS_RUNNING",
		TotalSteps:         2,
		PendingInteraction: pi,
	})

	// (b) Already notified approval past 2h DedupCache expiry -> 0 alert & 0 Push-to-Start.
	notif.Dedup().Cleanup(0)
	notif.OnTrajectoryUpdate(&proxy.TrajectoryDetails{
		CascadeID:          "cid-ws-already-notified",
		Title:              "Abandoned",
		Status:             "CASCADE_RUN_STATUS_RUNNING",
		TotalSteps:         2,
		PendingInteraction: pi,
	})

	// (c) st == nil (evicted >300 cap or pre-hasInitialSync) with 14d-old step timestamp -> 0 alert & 0 Push-to-Start.
	oldStep := proxy.TrajectoryStep{Type: "CORTEX_STEP_TYPE_RUN_COMMAND", Status: "CORTEX_STEP_STATUS_WAITING"}
	oldStep.Metadata.CreatedAt = baseNow.Add(-14 * 24 * time.Hour).Format(time.RFC3339)
	notif.OnTrajectoryUpdate(&proxy.TrajectoryDetails{
		CascadeID:          "cid-ws-evicted-14d",
		Title:              "Evicted 14d",
		Status:             "CASCADE_RUN_STATUS_RUNNING",
		TotalSteps:         2,
		Steps:              []proxy.TrajectoryStep{{Type: "CORTEX_STEP_TYPE_USER_INPUT"}, oldStep},
		PendingInteraction: pi,
	})

	// Give async workers a moment to verify nothing leaks through.
	time.Sleep(80 * time.Millisecond)
	if got := sender.snapshot(); len(got) != 0 {
		t.Fatalf("expected 0 alerts from guarded OnTrajectoryUpdate cases, got %+v", got)
	}
	laMu.Lock()
	if len(laEvents) != 0 {
		laMu.Unlock()
		t.Fatalf("expected 0 Live Activity pushes from guarded OnTrajectoryUpdate cases, got %+v", laEvents)
	}
	laMu.Unlock()

	// (d) Brand-new live approval arriving via WS before Watcher's next scan tick -> MUST fire immediately!
	freshStep := proxy.TrajectoryStep{Type: "CORTEX_STEP_TYPE_RUN_COMMAND", Status: "CORTEX_STEP_STATUS_WAITING"}
	freshStep.Metadata.CreatedAt = baseNow.Add(-3 * time.Second).Format(time.RFC3339)
	notif.OnTrajectoryUpdate(&proxy.TrajectoryDetails{
		CascadeID:          "cid-ws-fresh-live",
		Title:              "Fresh Live",
		Status:             "CASCADE_RUN_STATUS_RUNNING",
		TotalSteps:         2,
		Steps:              []proxy.TrajectoryStep{{Type: "CORTEX_STEP_TYPE_USER_INPUT"}, freshStep},
		PendingInteraction: pi,
	})

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if len(sender.snapshot()) == 1 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("expected fresh live OnTrajectoryUpdate approval to fire immediately, got %+v", sender.snapshot())
}

// Positive controls: DesktopActiveMute deferred escalation, post-startup /btw side question,
// /compact silencing, and active session with zero/missing lastModifiedTime all remain intact.
func TestWatcher_PositiveControlsUnaffected(t *testing.T) {
	setupStaleResidualEnv(t)

	t.Run("zero_lastModifiedTime_running_approval_alerts_normally", func(t *testing.T) {
		const cid = "cid-pos-zero-mod"
		proxy.ClearTrajectoryCache(cid)
		t.Cleanup(func() { proxy.ClearTrajectoryCache(cid) })

		srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch {
			case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
				_ = json.NewEncoder(w).Encode(map[string]any{
					"trajectorySummaries": map[string]any{
						cid: map[string]any{"summary": "No Timestamp Session", "status": "CASCADE_RUN_STATUS_RUNNING", "stepCount": 2},
					},
				})
			case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
				_ = json.NewEncoder(w).Encode(map[string]any{
					"status": "CASCADE_RUN_STATUS_RUNNING", "numTotalSteps": 2,
					"trajectory": map[string]any{
						"cascadeId": cid,
						"steps": []any{
							map[string]any{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE"},
							map[string]any{"type": "CORTEX_STEP_TYPE_RUN_COMMAND", "status": "CORTEX_STEP_STATUS_WAITING", "requestedInteraction": map[string]any{"runCommand": map[string]any{"commandLine": "echo ok"}}},
						},
					},
				})
			default:
				http.NotFound(w, r)
			}
		}))
		defer srv.Close()

		p := proxy.NewProxy(inspector.NewInspector(time.Hour))
		defer p.Shutdown()
		p.SetTestUpstream(srv.Listener.Addr().(*net.TCPAddr).Port, "tok")
		sender := &mockSender{}
		n := NewNotifierWithSender(config.NotificationConfig{Enabled: true}, sender)
		w := NewWatcher(p, n)

		w.scanOnceWithMaxAge(0)
		w.scanOnceWithMaxAge(0)
		if got := len(sender.snapshot()); got != 1 {
			t.Fatalf("expected zero-lastModifiedTime active session to alert on Tick 2, got %d", got)
		}
	})

	t.Run("desktop_active_mute_deferred_approval_escalates_on_timeout", func(t *testing.T) {
		const cid = "cid-pos-defer"
		proxy.ClearTrajectoryCache(cid)
		t.Cleanup(func() { proxy.ClearTrajectoryCache(cid) })

		baseNow := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
		var mu sync.Mutex
		curNow := baseNow
		st := "CASCADE_RUN_STATUS_IDLE"

		srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			mu.Lock()
			curSt := st
			mu.Unlock()
			switch {
			case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
				_ = json.NewEncoder(w).Encode(map[string]any{
					"trajectorySummaries": map[string]any{
						cid: map[string]any{"summary": "Deferred Approval", "status": curSt, "stepCount": 2, "lastModifiedTime": curNow.Format(time.RFC3339)},
					},
				})
			case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
				_ = json.NewEncoder(w).Encode(map[string]any{
					"status": curSt, "numTotalSteps": 2,
					"trajectory": map[string]any{
						"cascadeId": cid,
						"steps": []any{
							map[string]any{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE"},
							map[string]any{"type": "CORTEX_STEP_TYPE_RUN_COMMAND", "status": "CORTEX_STEP_STATUS_WAITING", "requestedInteraction": map[string]any{"runCommand": map[string]any{"commandLine": "go build"}}},
						},
					},
				})
			default:
				http.NotFound(w, r)
			}
		}))
		defer srv.Close()

		p := proxy.NewProxy(inspector.NewInspector(time.Hour))
		defer p.Shutdown()
		p.SetTestUpstream(srv.Listener.Addr().(*net.TCPAddr).Port, "tok")
		sender := &mockSender{}
		n := NewNotifierWithSender(config.NotificationConfig{Enabled: true}, sender)
		n.nowFunc = func() time.Time { mu.Lock(); defer mu.Unlock(); return curNow }
		n.SetDesktopPresenceDetector(NewDesktopPresenceDetectorWithProbe(func() DesktopPresenceSnapshot {
			return DesktopPresenceSnapshot{Supported: true, IdleDuration: 5 * time.Second, ForegroundSupported: true, ForegroundIsAntigravity: true}
		}))
		delaySec := 10
		muteOn := true
		_, _ = n.UpdateAlertPreferences(AlertPreferencesPatch{
			DesktopActiveMute:           &muteOn,
			DesktopActiveMuteApprovals:  &muteOn,
			DesktopApprovalDelaySeconds: &delaySec,
		})
		t.Cleanup(n.CloseDeferredApprovals)

		w := NewWatcher(p, n)
		w.nowFunc = func() time.Time { mu.Lock(); defer mu.Unlock(); return curNow }

		w.scanOnceWithMaxAge(0)
		mu.Lock()
		st = "CASCADE_RUN_STATUS_RUNNING"
		curNow = curNow.Add(2 * time.Second)
		mu.Unlock()
		proxy.ClearTrajectoryCache(cid)
		w.scanOnceWithMaxAge(0)
		if got := len(sender.snapshot()); got != 0 || !n.HasDeferredApprovals() {
			t.Fatalf("expected approval to defer while desktop active, got sent=%d deferred=%v", len(sender.snapshot()), n.HasDeferredApprovals())
		}

		mu.Lock()
		curNow = curNow.Add(15 * time.Second)
		mu.Unlock()
		n.CheckDeferredApprovals()
		if got := len(sender.snapshot()); got != 1 {
			t.Fatalf("expected deferred approval to escalate after delay, got %d", got)
		}
	})

	t.Run("btw_side_question_and_compact_silencing_intact", func(t *testing.T) {
		const (
			btwID     = "cid-pos-btw"
			compactID = "cid-pos-compact"
		)
		proxy.ClearTrajectoryCache(btwID)
		proxy.ClearTrajectoryCache(compactID)
		t.Cleanup(func() {
			proxy.ClearTrajectoryCache(btwID)
			proxy.ClearTrajectoryCache(compactID)
		})

		baseNow := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
		var mu sync.Mutex
		curNow := baseNow
		showBtw := false
		compactSt := "CASCADE_RUN_STATUS_RUNNING"
		compactSteps := 2

		srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			mu.Lock()
			sBtw, cSt, cSc, nowT := showBtw, compactSt, compactSteps, curNow
			mu.Unlock()
			switch {
			case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
				sums := map[string]any{
					compactID: map[string]any{
						"summary":          "Compact Session",
						"status":           cSt,
						"stepCount":        cSc,
						"lastModifiedTime": nowT.Format(time.RFC3339),
					},
				}
				if sBtw {
					sums[btwID] = map[string]any{
						"summary":          "Side Check",
						"status":           "CASCADE_RUN_STATUS_IDLE",
						"stepCount":        2,
						"trajectoryType":   "CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION",
						"lastModifiedTime": nowT.Format(time.RFC3339),
					}
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"trajectorySummaries": sums})
			case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
				var req struct {
					CascadeID string `json:"cascadeId"`
				}
				_ = json.NewDecoder(r.Body).Decode(&req)
				if req.CascadeID == btwID {
					_ = json.NewEncoder(w).Encode(map[string]any{
						"status": "CASCADE_RUN_STATUS_IDLE", "numTotalSteps": 2,
						"trajectory": map[string]any{
							"cascadeId": btwID, "trajectoryType": "CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION",
							"steps": []any{
								map[string]any{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE", "userInput": map[string]any{"items": []any{map[string]any{"text": "quick question"}}}},
								map[string]any{"type": "CORTEX_STEP_TYPE_PLANNER_RESPONSE", "status": "CORTEX_STEP_STATUS_DONE", "plannerResponse": map[string]any{"response": "Here is the answer."}},
							},
						},
					})
					return
				}
				cSteps := []any{
					map[string]any{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE", "userInput": map[string]any{"userResponse": "/compact"}},
					map[string]any{"type": "CORTEX_STEP_TYPE_PLANNER_RESPONSE", "status": "CORTEX_STEP_STATUS_DONE", "plannerResponse": map[string]any{"response": "Compacted."}},
				}
				for len(cSteps) < cSc {
					cSteps = append(cSteps, map[string]any{"type": "CORTEX_STEP_TYPE_PLANNER_RESPONSE", "status": "CORTEX_STEP_STATUS_DONE", "plannerResponse": map[string]any{"response": "Compacted."}})
				}
				_ = json.NewEncoder(w).Encode(map[string]any{
					"status": cSt, "numTotalSteps": cSc,
					"trajectory": map[string]any{
						"cascadeId": compactID,
						"steps":     cSteps,
					},
				})
			default:
				http.NotFound(w, r)
			}
		}))
		defer srv.Close()

		p := proxy.NewProxy(inspector.NewInspector(time.Hour))
		defer p.Shutdown()
		p.SetTestUpstream(srv.Listener.Addr().(*net.TCPAddr).Port, "tok")
		sender := &mockSender{}
		n := NewNotifierWithSender(config.NotificationConfig{Enabled: true}, sender)
		w := NewWatcher(p, n)
		w.nowFunc = func() time.Time { mu.Lock(); defer mu.Unlock(); return curNow }

		w.scanOnceWithMaxAge(0)
		mu.Lock()
		curNow = curNow.Add(5 * time.Second)
		showBtw = true
		compactSt = "CASCADE_RUN_STATUS_IDLE"
		compactSteps = 3
		mu.Unlock()
		proxy.ClearTrajectoryCache(btwID)
		proxy.ClearTrajectoryCache(compactID)
		w.scanOnceWithMaxAge(0)

		got := sender.snapshot()
		if len(got) != 1 || got[0].CascadeID != btwID || got[0].Category != "antigravity_complete" {
			t.Fatalf("expected only /btw completion alert (and /compact silenced), got %+v", got)
		}
	})
}

// Regression test for PR #235 review patch 1:
// Both wasWaitingBg and hasSubagent baseline-seeded approvals must suppress Live Activity
// Push-to-Start not only on Tick 2 (initial seed) but also on Tick 3+ while the approval
// remains unchanged, while still firing alert + Push-to-Start when a new resource arrives.
func TestWatcher_WasWaitingBgAndHasSubagentDoNotPushToStartOnTick3(t *testing.T) {
	tmpHome := setupStaleResidualEnv(t)
	const (
		bgWaitCID  = "cid-patch-bgwait-tick3"
		subWaitCID = "cid-patch-subagent-tick3"
	)
	for _, cid := range []string{bgWaitCID, subWaitCID} {
		proxy.ClearTrajectoryCache(cid)
		id := cid
		t.Cleanup(func() { proxy.ClearTrajectoryCache(id) })
	}

	baseNow := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	recentMod := baseNow.Add(-2 * time.Minute).Format(time.RFC3339)
	var mu sync.Mutex
	curNow := baseNow
	subActive := false
	bgCmd := "echo baseline-bg"
	subCmd := "echo baseline-sub"

	mockUpstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		mu.Lock()
		sActive, bCmd, sCmd := subActive, bgCmd, subCmd
		mu.Unlock()
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"trajectorySummaries": map[string]any{
					bgWaitCID: map[string]any{
						"summary":             "Baseline Waiting BG Parent",
						"status":              "CASCADE_RUN_STATUS_WAITING_FOR_USER",
						"stepCount":           2,
						"hasRunningSubagents": true,
						"lastModifiedTime":    recentMod,
					},
					subWaitCID: map[string]any{
						"summary":             "Baseline Waiting HasSubagent Parent",
						"status":              "CASCADE_RUN_STATUS_WAITING_FOR_USER",
						"stepCount":           2,
						"hasRunningSubagents": sActive,
						"lastModifiedTime":    recentMod,
					},
				},
			})
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
			var req struct {
				CascadeID string `json:"cascadeId"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			cmdLine := bCmd
			if req.CascadeID == subWaitCID {
				cmdLine = sCmd
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status":        "CASCADE_RUN_STATUS_WAITING_FOR_USER",
				"numTotalSteps": 2,
				"trajectory": map[string]any{
					"trajectoryId": req.CascadeID,
					"cascadeId":    req.CascadeID,
					"steps": []any{
						map[string]any{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE"},
						map[string]any{
							"type":                 "CORTEX_STEP_TYPE_RUN_COMMAND",
							"status":               "CORTEX_STEP_STATUS_WAITING",
							"requestedInteraction": map[string]any{"runCommand": map[string]any{"commandLine": cmdLine}},
						},
					},
				},
			})
		case strings.HasSuffix(r.URL.Path, "/ListBackgroundTasks"):
			_, _ = w.Write([]byte(`{}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer mockUpstream.Close()

	var laMu sync.Mutex
	var laReqs []APNsLiveActivityRequest
	apnsSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req APNsLiveActivityRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		laMu.Lock()
		laReqs = append(laReqs, req)
		laMu.Unlock()
		w.WriteHeader(http.StatusOK)
	}))
	defer apnsSrv.Close()

	store, err := NewPushDeviceStore(filepath.Join(tmpHome, "push_devices.json"))
	if err != nil {
		t.Fatalf("NewPushDeviceStore: %v", err)
	}
	_ = store.UpsertLiveActivityStartToken("dev-start-only", "ios", sampleHexToken("ee11"), "production", nil)
	_ = store.UpsertLiveActivityToken("dev-existing", "ios", bgWaitCID, sampleHexToken("ee22"), "production")

	port := mockUpstream.Listener.Addr().(*net.TCPAddr).Port
	p := proxy.NewProxy(inspector.NewInspector(time.Hour))
	defer p.Shutdown()
	p.SetTestUpstream(port, "test-token")

	sender := &mockSender{}
	notif := NewNotifierWithSender(config.NotificationConfig{
		Enabled:                 true,
		APNSEnabled:             true,
		APNSRelayURL:            apnsSrv.URL,
		LiveActivityPushEnabled: true,
	}, sender)
	notif.AttachPushStore(store)
	notif.AttachAPNsClient(NewAPNsRelayClient(apnsSrv.URL, store), true)
	notif.LiveActivity().SetStartDelay(0)
	notif.LiveActivity().nowFunc = func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return curNow
	}

	w := NewWatcher(p, notif)
	w.nowFunc = func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return curNow
	}

	// Tick 1: baseline sync (bgWaitCID enters waitingForBackground=true & baselineWaiting=true;
	// subWaitCID enters baselineWaiting=true with waitingForBackground=false).
	w.scanOnceWithMaxAge(0)

	// Tick 2: bgWaitCID seeds silently via wasWaitingBg; subWaitCID toggles hasRunningSubagents=true
	// and seeds silently via else if job.hasSubagent (transitioning into waitingForBackground=true).
	mu.Lock()
	curNow = curNow.Add(5 * time.Second)
	subActive = true
	mu.Unlock()
	w.scanOnceWithMaxAge(0)

	// Ticks 3 & 4: BOTH sessions are now in wasWaitingBg with unchanged pendingApprovalKey ->
	// MUST emit 0 alerts and 0 Push-to-Start events!
	for i := 0; i < 2; i++ {
		mu.Lock()
		curNow = curNow.Add(5 * time.Second)
		mu.Unlock()
		proxy.ClearTrajectoryCache(bgWaitCID)
		proxy.ClearTrajectoryCache(subWaitCID)
		w.scanOnceWithMaxAge(0)
	}

	if got := sender.snapshot(); len(got) != 0 {
		t.Fatalf("expected 0 alerts on baseline-seeded wasWaitingBg/hasSubagent ticks 2-4, got %+v", got)
	}
	laMu.Lock()
	bgUpdates := 0
	for _, req := range laReqs {
		if req.Event == "start" {
			laMu.Unlock()
			t.Fatalf("expected 0 Push-to-Start on baseline-seeded wasWaitingBg/hasSubagent ticks 2-4, got %+v", req)
		}
		if req.Event == "update" && req.CollapseID == liveActivityCollapseID(bgWaitCID) {
			bgUpdates++
		}
	}
	laMu.Unlock()
	if bgUpdates == 0 {
		t.Fatal("expected existing update token for bgWaitCID to still receive live update")
	}

	// Tick 5 (Positive control): brand-new approval resource on bgWaitCID MUST alert + Push-to-Start!
	mu.Lock()
	curNow = curNow.Add(5 * time.Second)
	bgCmd = "git push --dry-run"
	mu.Unlock()
	proxy.ClearTrajectoryCache(bgWaitCID)
	w.scanOnceWithMaxAge(0)

	if got := sender.snapshot(); len(got) != 1 || got[0].CascadeID != bgWaitCID {
		t.Fatalf("expected 1 alert for new resource on bgWaitCID, got %+v", got)
	}
	laMu.Lock()
	bgStarts := 0
	for _, req := range laReqs {
		if req.Event == "start" && req.Attributes != nil && req.Attributes.CascadeID == bgWaitCID {
			bgStarts++
		}
	}
	laMu.Unlock()
	if bgStarts != 1 {
		t.Fatalf("expected 1 Push-to-Start for new resource on bgWaitCID, got %d", bgStarts)
	}
}

// Regression test for PR #235 review patch 3:
// A >12h zombie RUNNING summary carrying stale waitingSteps whose details have no active
// PendingInteraction must probe details at most once (not bypass baselineStaleProbed via
// waitingNeedsDetail on Tick 3+) and must not keep bumping lastActivityAt.
func TestWatcher_StaleRunningWithStaleWaitingStepsDoesNotRepollWhenDetailsHasNoPending(t *testing.T) {
	setupStaleResidualEnv(t)
	const cid = "cid-patch-zombie-stale-waitingsteps"
	proxy.ClearTrajectoryCache(cid)
	t.Cleanup(func() { proxy.ClearTrajectoryCache(cid) })

	baseNow := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	var mu sync.Mutex
	curNow := baseNow
	steps := 2
	modTime := baseNow.Add(-14 * 24 * time.Hour)
	var detailFetches atomic.Int32

	mockUpstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		mu.Lock()
		sc, mt := steps, modTime
		mu.Unlock()
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"trajectorySummaries": map[string]any{
					cid: map[string]any{
						"summary":          "14d Zombie Running With Stale WaitingSteps",
						"status":           "CASCADE_RUN_STATUS_RUNNING",
						"stepCount":        sc,
						"waitingSteps":     []any{map[string]any{"stepIndex": 1}},
						"lastModifiedTime": mt.Format(time.RFC3339),
					},
				},
			})
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
			detailFetches.Add(1)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status":        "CASCADE_RUN_STATUS_RUNNING",
				"numTotalSteps": sc,
				"trajectory": map[string]any{
					"trajectoryId": cid,
					"cascadeId":    cid,
					"steps": []any{
						map[string]any{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE"},
						map[string]any{"type": "CORTEX_STEP_TYPE_PLANNER_RESPONSE", "status": "CORTEX_STEP_STATUS_RUNNING", "plannerResponse": map[string]any{"thinking": "hung"}},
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

	sender := &mockSender{}
	notif := NewNotifierWithSender(config.NotificationConfig{Enabled: true}, sender)
	w := NewWatcher(p, notif)
	w.nowFunc = func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return curNow
	}

	// Tick 1: baseline sync.
	w.scanOnceWithMaxAge(0)
	idleAt1, isIdle1 := w.IdleSince()
	if !isIdle1 {
		t.Fatal("expected 14d zombie RUNNING session not to block IdleSince()")
	}

	// Tick 2: single initial detail probe finds no PendingInteraction -> latches baselineStaleProbed.
	mu.Lock()
	curNow = curNow.Add(5 * time.Second)
	mu.Unlock()
	w.scanOnceWithMaxAge(0)
	if got := detailFetches.Load(); got != 1 {
		t.Fatalf("expected exactly 1 detail fetch on Tick 2, got %d", got)
	}

	// Ticks 3 & 4: waitingNeedsDetail MUST NOT re-poll details or bump lastActivityAt.
	for i := 0; i < 2; i++ {
		mu.Lock()
		curNow = curNow.Add(5 * time.Second)
		mu.Unlock()
		proxy.ClearTrajectoryCache(cid)
		if r := w.scanOnceWithMaxAge(0); r != 0 {
			t.Fatalf("expected 0 running on probed zombie tick, got %d", r)
		}
	}
	if got := detailFetches.Load(); got != 1 {
		t.Fatalf("expected probed zombie with stale waitingSteps NOT to repoll (want 1), got %d", got)
	}
	idleAt4, isIdle4 := w.IdleSince()
	if !isIdle4 || !idleAt4.Equal(idleAt1) {
		t.Fatalf("expected IdleSince() to stay anchored at %v without activity bump, got %v (idle=%v)", idleAt1, idleAt4, isIdle4)
	}

	// Positive control: genuine summary progress clears baselineStaleProbed and resumes polling.
	mu.Lock()
	curNow = curNow.Add(5 * time.Second)
	steps = 3
	modTime = curNow
	mu.Unlock()
	proxy.ClearTrajectoryCache(cid)
	w.scanOnceWithMaxAge(0)
	if got := detailFetches.Load(); got != 2 {
		t.Fatalf("expected resumed zombie session to poll again (want 2), got %d", got)
	}
}

// Regression test for PR #235 review patch 2 (Notifier side):
// EmitExistingLiveUpdate must route exclusively to the existing-only Hub hook and must never
// fall back to the Push-to-Start-capable hubLiveUpdate hook.
func TestNotifier_EmitExistingLiveUpdateUsesExistingOnlyHubHook(t *testing.T) {
	setupStaleResidualEnv(t)
	n := NewNotifierWithSender(config.NotificationConfig{Enabled: true}, &mockSender{})

	fullCalls := 0
	existingCalls := 0
	n.EnableHubRelay(nil, func(*proxy.TrajectoryDetails) {
		fullCalls++
	}, nil)

	snap := &proxy.TrajectoryDetails{CascadeID: "cid-hub-existing-hook", Status: "CASCADE_RUN_STATUS_RUNNING"}

	// Without SetHubExistingLiveUpdateHook, EmitExistingLiveUpdate must NOT fall back to hubLiveUpdate.
	n.EmitExistingLiveUpdate(snap)
	if fullCalls != 0 {
		t.Fatalf("EmitExistingLiveUpdate must not fall back to Push-to-Start hubLiveUpdate, got %d calls", fullCalls)
	}

	// With SetHubExistingLiveUpdateHook wired, EmitExistingLiveUpdate uses it exclusively.
	n.SetHubExistingLiveUpdateHook(func(*proxy.TrajectoryDetails) {
		existingCalls++
	})
	n.EmitExistingLiveUpdate(snap)
	if fullCalls != 0 || existingCalls != 1 {
		t.Fatalf("expected fullCalls=0 existingCalls=1 after EmitExistingLiveUpdate, got full=%d existing=%d", fullCalls, existingCalls)
	}

	n.EmitLiveUpdate(snap)
	if fullCalls != 1 || existingCalls != 1 {
		t.Fatalf("expected fullCalls=1 existingCalls=1 after EmitLiveUpdate, got full=%d existing=%d", fullCalls, existingCalls)
	}
}
