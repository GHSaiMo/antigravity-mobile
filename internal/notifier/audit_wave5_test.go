package notifier

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/proxy"
)

func TestAuditWave5_LiveActivityRecoversAfter410UnregisteredOnPushToStart(t *testing.T) {
	var (
		mu             sync.Mutex
		receivedTokens []string
		callCount      int
	)
	relaySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req APNsLiveActivityRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		mu.Lock()
		callCount++
		n := callCount
		receivedTokens = append(receivedTokens, req.PushToken)
		mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		if n == 1 {
			_ = json.NewEncoder(w).Encode(APNsRelayResponse{
				OK:           false,
				Status:       410,
				Reason:       "Unregistered",
				Unregistered: true,
			})
			return
		}
		_ = json.NewEncoder(w).Encode(APNsRelayResponse{OK: true, Status: 200, APNsID: "apns-ok-2"})
	}))
	defer relaySrv.Close()

	store, err := NewPushDeviceStore("")
	if err != nil {
		t.Fatal(err)
	}
	oldStartTok := sampleHexToken("aaaa")
	newStartTok := sampleHexToken("bbbb")
	if err := store.UpsertLiveActivityStartToken("dev-rot", "ios", oldStartTok, "production", nil); err != nil {
		t.Fatal(err)
	}

	curNow := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	apns := NewAPNsRelayClient(relaySrv.URL, store)
	apns.nowFunc = func() time.Time { return curNow }
	disp := NewLiveActivityDispatcher(apns, true)
	disp.nowFunc = func() time.Time { return curNow }
	disp.startDelay = 0

	details := &proxy.TrajectoryDetails{
		CascadeID:   "casc-rot-1",
		Title:       "Refactor engine",
		Status:      "CASCADE_RUN_STATUS_RUNNING",
		TotalSteps:  3,
		ActiveFocus: "Running tests",
	}

	// 1. Initial Push-to-Start gets 410 Unregistered -> stale token AND startedAt markers must be cleared without backoff.
	disp.SyncFromDetails(context.Background(), details)

	if targets := store.ListLiveActivityTargetsAt("casc-rot-1", true, curNow); len(targets) != 0 {
		t.Fatalf("expected unregistered start token cleared, got %d targets", len(targets))
	}

	// 2. iOS immediately registers a rotated Push-to-Start token during the same run (1 second later).
	curNow = curNow.Add(1 * time.Second)
	if err := store.UpsertLiveActivityStartToken("dev-rot", "ios", newStartTok, "production", nil); err != nil {
		t.Fatal(err)
	}
	if targets := store.ListLiveActivityTargetsAt("casc-rot-1", true, curNow); len(targets) != 1 {
		t.Fatalf("expected rotated start token eligible immediately (ActivityStartedAt rolled back), got %d targets", len(targets))
	}

	disp.SyncFromDetails(context.Background(), details)

	mu.Lock()
	defer mu.Unlock()
	if len(receivedTokens) != 2 {
		t.Fatalf("expected 2 Push-to-Start calls (old 410 + rotated recovery), got %d: %v", len(receivedTokens), receivedTokens)
	}
	if receivedTokens[0] != oldStartTok || receivedTokens[1] != newStartTok {
		t.Fatalf("unexpected Push-to-Start token sequence: %v", receivedTokens)
	}
}

type flakyApprovalSender struct {
	mu       sync.Mutex
	failNext int
	sent     []PushPayload
}

func (s *flakyApprovalSender) Name() string { return "flaky" }
func (s *flakyApprovalSender) Send(_ context.Context, p PushPayload) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failNext > 0 {
		s.failNext--
		return errors.New("transient relay timeout")
	}
	s.sent = append(s.sent, p)
	return nil
}
func (s *flakyApprovalSender) snapshot() []PushPayload {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]PushPayload(nil), s.sent...)
}

func TestAuditWave5_WatcherRetriesApprovalAndProceedAfterTransientSendFailure(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	var (
		mu          sync.Mutex
		status      = "CASCADE_RUN_STATUS_RUNNING"
		steps       = 2
		canProceed  = false
		waitingStep = false
	)
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		mu.Lock()
		st, stepCnt, proc, wait := status, steps, canProceed, waitingStep
		mu.Unlock()

		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			wJSON := ""
			if wait {
				wJSON = `,"waitingSteps":[{"stepIndex":2}]`
			}
			_, _ = w.Write([]byte(`{"trajectorySummaries":{"c-retry":{"summary":"Deploy","status":"` + st + `","stepCount":` + strconv.Itoa(stepCnt) + wJSON + `}}}`))
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
			if proc {
				_, _ = w.Write([]byte(`{"status":"` + st + `","trajectory":{"cascadeId":"c-retry","steps":[
					{"type":"CORTEX_STEP_TYPE_USER_INPUT","status":"CORTEX_STEP_STATUS_DONE","userInput":{"items":[{"text":"Plan"}]}},
					{"type":"CORTEX_STEP_TYPE_CODE_ACTION","status":"CORTEX_STEP_STATUS_DONE","codeAction":{"isArtifactFile":true,"actionResult":{"absoluteUri":"file:///tmp/implementation_plan.md"},"artifactMetadata":{"requestFeedback":true}}}
				]}}`))
				return
			}
			_, _ = w.Write([]byte(`{"status":"` + st + `","trajectory":{"cascadeId":"c-retry","steps":[
				{"type":"CORTEX_STEP_TYPE_USER_INPUT","status":"CORTEX_STEP_STATUS_DONE","userInput":{"items":[{"text":"Plan"}]}}
			]}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	u, _ := url.Parse(srv.URL)
	port, _ := strconv.Atoi(u.Port())

	p := proxy.NewProxy(inspector.NewInspector(10 * time.Second))
	p.SetTestUpstream(port, "tok")
	defer p.Shutdown()

	sender := &flakyApprovalSender{failNext: 1}
	notif := NewNotifierWithSender(config.NotificationConfig{Enabled: true}, sender)
	notif.SetDesktopPresenceDetector(NewDesktopPresenceDetectorWithProbe(func() DesktopPresenceSnapshot {
		return DesktopPresenceSnapshot{Supported: false}
	}))

	curNow := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	w := NewWatcher(p, notif)
	w.nowFunc = func() time.Time { return curNow }

	// Baseline sync while RUNNING.
	w.scanOnce()
	curNow = curNow.Add(2 * time.Second)
	w.scanOnce()

	// Transition RUNNING -> IDLE with CanProceed=true; first NotifyProceed fails transiently.
	mu.Lock()
	status = "CASCADE_RUN_STATUS_IDLE"
	canProceed = true
	mu.Unlock()
	proxy.ClearTrajectoryCache("c-retry")
	curNow = curNow.Add(2 * time.Second)
	w.scanOnce()

	if got := len(sender.snapshot()); got != 0 {
		t.Fatalf("expected 0 delivered pushes after transient failure, got %d", got)
	}

	// Within 20s cooldown: must NOT retry yet AND must NOT lock pendingApprovalKey.
	curNow = curNow.Add(5 * time.Second)
	w.scanOnce()
	if got := len(sender.snapshot()); got != 0 {
		t.Fatalf("expected 0 pushes during retry cooldown, got %d", got)
	}

	// After 20s cooldown expires: retry fires and succeeds!
	curNow = curNow.Add(actionNotifyCooldown + time.Second)
	proxy.ClearTrajectoryCache("c-retry")
	w.scanOnce()
	sent := sender.snapshot()
	if len(sent) != 1 || !strings.Contains(strings.ToLower(sent[0].Category), "proceed") {
		t.Fatalf("expected proceed notification retry to succeed after cooldown, got %+v", sent)
	}
}

func TestAuditWave5_WatcherRetriesBtwSideQuestionOnTransientFetchError(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	var (
		mu          sync.Mutex
		failDetails = true
		sidePresent = false
	)
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		mu.Lock()
		failDet, hasSide := failDetails, sidePresent
		mu.Unlock()

		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			if !hasSide {
				_, _ = w.Write([]byte(`{"trajectorySummaries":{"main-1":{"summary":"Main","status":"CASCADE_RUN_STATUS_IDLE","stepCount":2,"lastModifiedTime":"2026-12-20T09:00:00Z"}}}`))
				return
			}
			_, _ = w.Write([]byte(`{"trajectorySummaries":{
				"main-1":{"summary":"Main","status":"CASCADE_RUN_STATUS_IDLE","stepCount":2,"lastModifiedTime":"2026-12-20T09:00:00Z"},
				"btw-transient":{"summary":"Quick check","status":"CASCADE_RUN_STATUS_IDLE","stepCount":4,"lastModifiedTime":"2026-12-20T10:05:00Z","trajectoryType":"CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION"}
			}}`))
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
			if failDet {
				http.Error(w, "temporary upstream 503", http.StatusServiceUnavailable)
				return
			}
			_, _ = w.Write([]byte(`{"status":"CASCADE_RUN_STATUS_IDLE","trajectory":{"cascadeId":"btw-transient","trajectoryType":"CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION","steps":[
				{"type":"CORTEX_STEP_TYPE_USER_INPUT","status":"CORTEX_STEP_STATUS_DONE","userInput":{"items":[{"text":"check"}]}},
				{"type":"CORTEX_STEP_TYPE_PLANNER_RESPONSE","status":"CORTEX_STEP_STATUS_DONE","plannerResponse":{"response":"Done."}}
			]}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	u, _ := url.Parse(srv.URL)
	port, _ := strconv.Atoi(u.Port())

	p := proxy.NewProxy(inspector.NewInspector(10 * time.Second))
	p.SetTestUpstream(port, "tok")
	defer p.Shutdown()

	sender := &recordingSender{}
	notif := NewNotifierWithSender(config.NotificationConfig{Enabled: true}, sender)
	notif.SetDesktopPresenceDetector(NewDesktopPresenceDetectorWithProbe(func() DesktopPresenceSnapshot {
		return DesktopPresenceSnapshot{Supported: false}
	}))

	curNow := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	w := NewWatcher(p, notif)
	w.nowFunc = func() time.Time { return curNow }

	// 1. Baseline sync before /btw exists.
	w.scanOnce()

	// 2. Fresh /btw appears as IDLE, but GetCascadeTrajectory fails transiently.
	mu.Lock()
	sidePresent = true
	mu.Unlock()
	curNow = curNow.Add(5 * time.Second)
	w.scanOnce()
	if got := len(sender.snapshot()); got != 0 {
		t.Fatalf("expected 0 alerts on transient fetch error, got %d", got)
	}

	// 3. Upstream recovers on next tick -> /btw completion alert must still be delivered!
	mu.Lock()
	failDetails = false
	mu.Unlock()
	proxy.ClearTrajectoryCache("btw-transient")
	curNow = curNow.Add(5 * time.Second)
	w.scanOnce()

	sent := sender.snapshot()
	if len(sent) != 1 || sent[0].CascadeID != "btw-transient" || !strings.Contains(strings.ToLower(sent[0].Category), "complete") {
		t.Fatalf("expected /btw completion notification after transient fetch recovery, got %+v", sent)
	}
}

func TestAuditWave5_TelegramCustomURLRejectsQueryAndFragment(t *testing.T) {
	store, err := NewWebhookChannelStore("")
	if err != nil {
		t.Fatal(err)
	}
	store.SetURLValidator(func(raw string) error { return nil })

	for _, badURL := range []string{
		"https://tg-proxy.example.com/api?k=1",
		"https://tg-proxy.example.com/api#frag",
	} {
		_, err := store.Create(PushChannelInput{
			Type:     PushChannelTypeTelegram,
			Name:     "TG Bad",
			BotToken: "123456:SECRET_BOT_TOKEN",
			ChatID:   "99999",
			URL:      badURL,
		})
		if err == nil || !errors.Is(err, ErrInvalidChannel) {
			t.Fatalf("expected ErrInvalidChannel for Telegram custom URL %q, got %v", badURL, err)
		}
	}

	// Defense-in-depth in sendTelegram even for pre-existing channels loaded from disk/env.
	var hit atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hit.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	disp := NewWebhookDispatcher(store, WebhookDispatcherOptions{})
	err = disp.sendTelegram(context.Background(), PushChannel{
		Type:     PushChannelTypeTelegram,
		BotToken: "123456:SECRET_BOT_TOKEN",
		ChatID:   "99999",
		URL:      srv.URL + "/proxy?foo=bar",
	}, PushPayload{Title: "T", Body: "B"}, "en")
	if err == nil {
		t.Fatal("expected sendTelegram to reject base URL with query string")
	}
	if hit.Load() != 0 {
		t.Fatalf("sendTelegram sent request despite query string in base URL (%d hits)", hit.Load())
	}
}

func TestAuditWave5_CacheMissSummaryOmitsHostPathsFromJSON(t *testing.T) {
	tmpDir := t.TempDir()
	aud := NewCacheMissShadowAuditor(
		filepath.Join(tmpDir, "secret-user-state.json"),
		filepath.Join(tmpDir, "secret-user-report.md"),
	)
	summary := aud.Summary()
	if summary.StatePath == "" || summary.ReportPath == "" {
		t.Fatalf("expected internal Go struct fields populated, got state=%q report=%q", summary.StatePath, summary.ReportPath)
	}
	raw, err := json.Marshal(summary)
	if err != nil {
		t.Fatal(err)
	}
	jsonStr := string(raw)
	if strings.Contains(jsonStr, "state_path") || strings.Contains(jsonStr, "report_path") ||
		strings.Contains(jsonStr, "secret-user-state.json") || strings.Contains(jsonStr, "secret-user-report.md") {
		t.Fatalf("CacheMissAuditSummary JSON leaked host filesystem paths: %s", jsonStr)
	}
}

func TestAuditWave5_WebhookHasEnabledChannelsFastPath(t *testing.T) {
	store, err := NewWebhookChannelStore("")
	if err != nil {
		t.Fatal(err)
	}
	store.SetURLValidator(func(raw string) error { return nil })

	var envCalls atomic.Int32
	store.mu.Lock()
	store.envProvider = func() []config.EnvPushChannel {
		envCalls.Add(1)
		return nil
	}
	store.mu.Unlock()

	if store.HasEnabledChannels() {
		t.Fatal("expected HasEnabledChannels=false when no stored or env channels exist")
	}
	if envCalls.Load() != 1 {
		t.Fatalf("expected 1 envProvider check when store empty, got %d", envCalls.Load())
	}

	enabled := true
	_, err = store.Create(PushChannelInput{
		Type:    PushChannelTypeWebhook,
		Name:    "Hook",
		Enabled: &enabled,
		URL:     "https://hooks.example.com/test",
		Events:  []string{"action"},
	})
	if err != nil {
		t.Fatal(err)
	}

	// With an enabled stored channel, HasEnabledChannels and matching HasEnabledChannelForPayload
	// must short-circuit without invoking envProvider.
	beforeEnv := envCalls.Load()
	if !store.HasEnabledChannels() {
		t.Fatal("expected HasEnabledChannels=true with stored enabled channel")
	}
	disp := NewWebhookDispatcher(store, WebhookDispatcherOptions{})
	if !disp.HasEnabledChannelForPayload(PushPayload{Category: "action"}) {
		t.Fatal("expected HasEnabledChannelForPayload=true for matching action event")
	}
	if envCalls.Load() != beforeEnv {
		t.Fatalf("expected zero envProvider calls when stored channel already matched, got +%d", envCalls.Load()-beforeEnv)
	}
	if disp.HasEnabledChannelForPayload(PushPayload{Category: "completed"}) {
		t.Fatal("expected HasEnabledChannelForPayload=false for non-matching completed event")
	}
}

func TestAuditWave5_WatcherStartGuardsConcurrentAndAllowsRestartAfterCancel(t *testing.T) {
	p := proxy.NewProxy(inspector.NewInspector(10 * time.Second))
	defer p.Shutdown()
	notif := NewNotifierWithSender(config.NotificationConfig{Enabled: true}, &recordingSender{})
	w := NewWatcher(p, notif)

	ctx1, cancel1 := context.WithCancel(context.Background())
	w.Start(ctx1)
	// Duplicate Start while active must be a no-op (not overwrite alertCh or spawn duplicate workers).
	w.mu.RLock()
	running1 := w.running
	w.mu.RUnlock()
	if !running1 {
		t.Fatal("expected watcher running=true after Start")
	}
	w.Start(ctx1)
	cancel1()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		w.mu.RLock()
		stillRunning := w.running
		w.mu.RUnlock()
		if !stillRunning {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	w.mu.RLock()
	stillRunning := w.running
	w.mu.RUnlock()
	if stillRunning {
		t.Fatal("expected watcher running=false after ctx1 cancellation")
	}

	// Restarting after ctx1 exited must succeed cleanly.
	ctx2, cancel2 := context.WithCancel(context.Background())
	defer cancel2()
	w.Start(ctx2)
	w.mu.RLock()
	running2 := w.running
	w.mu.RUnlock()
	if !running2 {
		t.Fatal("expected watcher to restart cleanly after previous ctx exited")
	}
}

func TestAuditWave5_WatcherRetriesWhenRunningApprovalKeyCarriedIntoIdleTransition(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	var (
		mu     sync.Mutex
		status = "CASCADE_RUN_STATUS_RUNNING"
		steps  = 2
	)
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		mu.Lock()
		st, stepCnt := status, steps
		mu.Unlock()
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			_, _ = w.Write([]byte(`{"trajectorySummaries":{"c-carry":{"summary":"Carry","status":"` + st + `","stepCount":` + strconv.Itoa(stepCnt) + `}}}`))
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
			_, _ = w.Write([]byte(`{"status":"` + st + `","trajectory":{"cascadeId":"c-carry","steps":[
				{"type":"CORTEX_STEP_TYPE_USER_INPUT","status":"CORTEX_STEP_STATUS_DONE","userInput":{"items":[{"text":"run"}]}},
				{"type":"CORTEX_STEP_TYPE_ASK_QUESTION","status":"CORTEX_STEP_STATUS_WAITING","askQuestion":{"questions":[{"id":"q1","question":"Proceed?","options":[{"id":"o1","text":"Yes"}]}]},"requestedInteraction":{"askQuestion":{"questions":[{"id":"q1","question":"Proceed?","options":[{"id":"o1","text":"Yes"}]}]}}}
			]}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	u, _ := url.Parse(srv.URL)
	port, _ := strconv.Atoi(u.Port())

	p := proxy.NewProxy(inspector.NewInspector(10 * time.Second))
	p.SetTestUpstream(port, "tok")
	defer p.Shutdown()

	// Fail BOTH the initial RUNNING NotifyAction and the RUNNING -> IDLE transition NotifyAction.
	sender := &flakyApprovalSender{failNext: 2}
	notif := NewNotifierWithSender(config.NotificationConfig{Enabled: true}, sender)
	notif.SetDesktopPresenceDetector(NewDesktopPresenceDetectorWithProbe(func() DesktopPresenceSnapshot {
		return DesktopPresenceSnapshot{Supported: false}
	}))

	curNow := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	w := NewWatcher(p, notif)
	w.nowFunc = func() time.Time { return curNow }

	// 1. Baseline sync.
	w.scanOnce()

	// 2. RUNNING tick sees ask_question -> NotifyAction fails (#1), sets prev.pendingApprovalKey = appKey.
	curNow = curNow.Add(2 * time.Second)
	w.scanOnce()
	if got := len(sender.snapshot()); got != 0 {
		t.Fatalf("expected 0 pushes after RUNNING failure, got %d", got)
	}
	w.mu.RLock()
	carriedKey := w.knownSessions["c-carry"].pendingApprovalKey
	w.mu.RUnlock()
	if carriedKey == "" {
		t.Fatal("expected RUNNING tick to populate prev.pendingApprovalKey before transition")
	}

	// 3. RUNNING -> WAITING_FOR_USER transition after cooldown with the SAME appKey -> NotifyAction fails (#2).
	// dispatchApprovalAlert must record failedApprovalKey even though prev.pendingApprovalKey already matched appKey,
	// so the post-loop commit clears prev.pendingApprovalKey instead of re-committing it.
	mu.Lock()
	status = "CASCADE_RUN_STATUS_WAITING_FOR_USER"
	mu.Unlock()
	proxy.ClearTrajectoryCache("c-carry")
	curNow = curNow.Add(actionNotifyCooldown + time.Second)
	w.scanOnce()
	if got := len(sender.snapshot()); got != 0 {
		t.Fatalf("expected 0 pushes after RUNNING->WAITING_FOR_USER failure, got %d", got)
	}
	w.mu.RLock()
	afterTransitionKey := w.knownSessions["c-carry"].pendingApprovalKey
	afterTransitionRetry := w.knownSessions["c-carry"].pendingApprovalRetry
	w.mu.RUnlock()
	if afterTransitionKey != "" || !afterTransitionRetry {
		t.Fatalf("expected failed transition to clear pendingApprovalKey and arm retry, got key=%q retry=%v", afterTransitionKey, afterTransitionRetry)
	}

	// 4. After cooldown expires -> retry succeeds!
	curNow = curNow.Add(actionNotifyCooldown + time.Second)
	proxy.ClearTrajectoryCache("c-carry")
	w.scanOnce()
	sent := sender.snapshot()
	if len(sent) != 1 || !strings.Contains(strings.ToLower(sent[0].Category), "action") {
		t.Fatalf("expected carried approval key retry to succeed after cooldown, got %+v", sent)
	}
}

func TestAuditWave5_WatcherBtwKeepsSideQuestionActiveOnApprovalFailureAndResetsRetryBudget(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("MGY_INCLUDE_REMOTE_CONTROL", "1")
	const rcSideID = "rc~gb-99~btw-retry-1"

	curNow := time.Now().UTC().Truncate(time.Second)
	parentMod := curNow.Add(-time.Hour).Format(time.RFC3339)

	var (
		mu          sync.Mutex
		failDetails = false
		askStep     = true
		sideSteps   = 2
	)
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		mu.Lock()
		failDet, isAsk, stCount := failDetails, askStep, sideSteps
		mu.Unlock()

		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			_, _ = w.Write([]byte(`{"trajectorySummaries":{"parent-1":{"summary":"Parent","status":"CASCADE_RUN_STATUS_IDLE","stepCount":2,"lastModifiedTime":"` + parentMod + `"}}}`))
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
			if failDet {
				http.Error(w, "upstream 503", http.StatusServiceUnavailable)
				return
			}
			if isAsk {
				_, _ = w.Write([]byte(`{"status":"CASCADE_RUN_STATUS_WAITING_FOR_USER","trajectory":{"cascadeId":"` + rcSideID + `","trajectoryType":"CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION","steps":[
					{"type":"CORTEX_STEP_TYPE_USER_INPUT","status":"CORTEX_STEP_STATUS_DONE","userInput":{"items":[{"text":"q"}]}},
					{"type":"CORTEX_STEP_TYPE_ASK_QUESTION","status":"CORTEX_STEP_STATUS_WAITING","askQuestion":{"questions":[{"id":"q1","question":"Which?","options":[{"id":"o1","text":"A"}]}]},"requestedInteraction":{"askQuestion":{"questions":[{"id":"q1","question":"Which?","options":[{"id":"o1","text":"A"}]}]}}}
				]}}`))
				return
			}
			_, _ = w.Write([]byte(`{"status":"CASCADE_RUN_STATUS_IDLE","trajectory":{"cascadeId":"` + rcSideID + `","trajectoryType":"CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION","steps":[
				{"type":"CORTEX_STEP_TYPE_USER_INPUT","status":"CORTEX_STEP_STATUS_DONE","userInput":{"items":[{"text":"q"}]}},
				{"type":"CORTEX_STEP_TYPE_PLANNER_RESPONSE","status":"CORTEX_STEP_STATUS_DONE","plannerResponse":{"response":"Done ` + strconv.Itoa(stCount) + `"}}
			]}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	u, _ := url.Parse(srv.URL)
	port, _ := strconv.Atoi(u.Port())

	p := proxy.NewProxy(inspector.NewInspector(10 * time.Second))
	p.SetTestUpstream(port, "tok")
	defer p.Shutdown()

	sender := &flakyApprovalSender{failNext: 1}
	notif := NewNotifierWithSender(config.NotificationConfig{Enabled: true}, sender)
	notif.SetDesktopPresenceDetector(NewDesktopPresenceDetectorWithProbe(func() DesktopPresenceSnapshot {
		return DesktopPresenceSnapshot{Supported: false}
	}))

	w := NewWatcher(p, notif)
	w.nowFunc = func() time.Time { return curNow }

	// 1. Baseline sync, then register synthetic remote /btw side question.
	w.scanOnce()
	p.NoteActiveSideQuestion(rcSideID)

	// 2. /btw transitions to WAITING_FOR_USER ask_question, but NotifyAction fails transiently.
	// Side question tracking must NOT be cleared prematurely before retry!
	curNow = curNow.Add(2 * time.Second)
	w.scanOnce()
	if got := len(sender.snapshot()); got != 0 {
		t.Fatalf("expected 0 alerts after transient ask_question failure, got %d", got)
	}

	// 2b. Mid-cooldown tick must respect actionNotifyCooldown (no spam) and still keep /btw active.
	curNow = curNow.Add(5 * time.Second)
	proxy.ClearTrajectoryCache(rcSideID)
	w.scanOnce()
	if got := len(sender.snapshot()); got != 0 {
		t.Fatalf("expected 0 alerts while inside retry cooldown, got %d", got)
	}

	// 3. After cooldown, /btw is still tracked and ask_question retry succeeds.
	curNow = curNow.Add(actionNotifyCooldown + time.Second)
	proxy.ClearTrajectoryCache(rcSideID)
	w.scanOnce()
	sent := sender.snapshot()
	if len(sent) != 1 || sent[0].CascadeID != rcSideID || !strings.Contains(strings.ToLower(sent[0].Category), "action") {
		t.Fatalf("expected /btw ask_question retry to succeed without premature ClearActiveSideQuestion, got %+v", sent)
	}

	// 4. Exhaust fetch retries (4 consecutive 503s) on a regular /btw advance -> fetchRetryCount must reset to 0.
	var failBudget atomic.Bool
	failBudget.Store(true)
	budgetMod := curNow.Add(10 * time.Second).Format(time.RFC3339)
	srv2 := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			_, _ = w.Write([]byte(`{"trajectorySummaries":{"btw-budget":{"summary":"Budget","status":"CASCADE_RUN_STATUS_IDLE","stepCount":3,"lastModifiedTime":"` + budgetMod + `","trajectoryType":"CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION"}}}`))
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
			if failBudget.Load() {
				http.Error(w, "503", http.StatusServiceUnavailable)
				return
			}
			_, _ = w.Write([]byte(`{"status":"CASCADE_RUN_STATUS_IDLE","trajectory":{"cascadeId":"btw-budget","trajectoryType":"CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION","steps":[
				{"type":"CORTEX_STEP_TYPE_USER_INPUT","status":"CORTEX_STEP_STATUS_DONE","userInput":{"items":[{"text":"q"}]}},
				{"type":"CORTEX_STEP_TYPE_PLANNER_RESPONSE","status":"CORTEX_STEP_STATUS_DONE","plannerResponse":{"response":"ok"}}
			]}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv2.Close()
	u2, _ := url.Parse(srv2.URL)
	port2, _ := strconv.Atoi(u2.Port())
	p2 := proxy.NewProxy(inspector.NewInspector(10 * time.Second))
	p2.SetTestUpstream(port2, "tok")
	defer p2.Shutdown()

	w2 := NewWatcher(p2, notif)
	w2.nowFunc = func() time.Time { return curNow }
	w2.hasInitialSync = true
	w2.initialSyncAt = curNow.Add(-time.Minute)
	w2.knownSessions["btw-budget"] = &sessionTrackingState{
		lastStatus:      "CASCADE_RUN_STATUS_IDLE",
		lastSteps:       1,
		fetchRetryCount: 3,
	}
	w2.scanOnce()
	w2.mu.RLock()
	gotRetries := w2.knownSessions["btw-budget"].fetchRetryCount
	w2.mu.RUnlock()
	if gotRetries != 0 {
		t.Fatalf("expected fetchRetryCount reset to 0 after /btw retry exhaustion, got %d", gotRetries)
	}
}

func TestWatcherRetriesRunningApprovalOnQueueFullAndCarriedKeyInIdle(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	var (
		mu     sync.Mutex
		status = "CASCADE_RUN_STATUS_RUNNING"
	)
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		mu.Lock()
		st := status
		mu.Unlock()
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			_, _ = w.Write([]byte(`{"trajectorySummaries":{"c-qretry":{"summary":"QueueRetry","status":"` + st + `","stepCount":2}}}`))
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
			_, _ = w.Write([]byte(`{"status":"` + st + `","trajectory":{"cascadeId":"c-qretry","steps":[
				{"type":"CORTEX_STEP_TYPE_USER_INPUT","status":"CORTEX_STEP_STATUS_DONE","userInput":{"items":[{"text":"run"}]}},
				{"type":"CORTEX_STEP_TYPE_ASK_QUESTION","status":"CORTEX_STEP_STATUS_WAITING","askQuestion":{"questions":[{"id":"q1","question":"Continue?","options":[{"id":"o1","text":"Yes"}]}]},"requestedInteraction":{"askQuestion":{"questions":[{"id":"q1","question":"Continue?","options":[{"id":"o1","text":"Yes"}]}]}}}
			]}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	u, _ := url.Parse(srv.URL)
	port, _ := strconv.Atoi(u.Port())

	t.Run("running_queue_full_retries_next_tick", func(t *testing.T) {
		p := proxy.NewProxy(inspector.NewInspector(10 * time.Second))
		p.SetTestUpstream(port, "tok")
		defer p.Shutdown()

		sender := &flakyApprovalSender{}
		notif := NewNotifierWithSender(config.NotificationConfig{Enabled: true}, sender)
		notif.SetDesktopPresenceDetector(NewDesktopPresenceDetectorWithProbe(func() DesktopPresenceSnapshot {
			return DesktopPresenceSnapshot{Supported: false}
		}))

		curNow := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
		w := NewWatcher(p, notif)
		w.nowFunc = func() time.Time { return curNow }

		// 1. Baseline sync while RUNNING with pre-existing approval? No, start fresh post-baseline.
		w.hasInitialSync = true
		w.initialSyncAt = curNow.Add(-time.Minute)

		// 2. Simulate full alert queue on RUNNING tick discovering ask_question.
		fullCh := make(chan func(), 1)
		fullCh <- func() {}
		w.mu.Lock()
		w.alertCh = fullCh
		w.mu.Unlock()

		proxy.ClearTrajectoryCache("c-qretry")
		w.scanOnce()
		if got := len(sender.snapshot()); got != 0 {
			t.Fatalf("expected 0 pushes while alertCh is full, got %d", got)
		}

		// 3. Queue clears on the next tick -> approval must be retried immediately.
		w.mu.Lock()
		w.alertCh = nil
		w.mu.Unlock()
		curNow = curNow.Add(2 * time.Second)
		proxy.ClearTrajectoryCache("c-qretry")
		w.scanOnce()
		if got := len(sender.snapshot()); got != 1 {
			t.Fatalf("expected approval push retried after RUNNING queue-full drop, got %d pushes", got)
		}
	})

	t.Run("idle_carried_pending_key_retries_when_retry_armed", func(t *testing.T) {
		mu.Lock()
		status = "CASCADE_RUN_STATUS_WAITING_FOR_USER"
		mu.Unlock()

		p := proxy.NewProxy(inspector.NewInspector(10 * time.Second))
		p.SetTestUpstream(port, "tok")
		defer p.Shutdown()

		sender := &flakyApprovalSender{}
		notif := NewNotifierWithSender(config.NotificationConfig{Enabled: true}, sender)
		notif.SetDesktopPresenceDetector(NewDesktopPresenceDetectorWithProbe(func() DesktopPresenceSnapshot {
			return DesktopPresenceSnapshot{Supported: false}
		}))

		curNow := time.Date(2026, 12, 24, 11, 0, 0, 0, time.UTC)
		w := NewWatcher(p, notif)
		w.nowFunc = func() time.Time { return curNow }
		w.hasInitialSync = true
		w.initialSyncAt = curNow.Add(-time.Minute)

		// Fetch once to derive the exact approvalKey, then simulate the post-transition state
		// where async RUNNING NotifyAction failed after the session moved to WAITING_FOR_USER:
		// pendingApprovalKey is already populated AND pendingApprovalRetry=true after cooldown.
		proxy.ClearTrajectoryCache("c-qretry")
		det, err := p.FetchTrajectoryDetails("c-qretry", 0)
		if err != nil || det == nil {
			t.Fatalf("FetchTrajectoryDetails: %v", err)
		}
		appKey := approvalKeyForDetails(det)
		if appKey == "" {
			t.Fatal("expected non-empty approvalKey")
		}
		w.knownSessions["c-qretry"] = &sessionTrackingState{
			lastStatus:           "CASCADE_RUN_STATUS_WAITING_FOR_USER",
			lastSteps:            2,
			pendingApprovalKey:   appKey,
			pendingApprovalSince: curNow.Add(-time.Minute),
			pendingApprovalRetry: true,
			actionRetryAfter:     curNow.Add(-time.Second),
			lastUpdated:          curNow.Add(-time.Minute),
		}

		proxy.ClearTrajectoryCache("c-qretry")
		w.scanOnce()
		if got := len(sender.snapshot()); got != 1 {
			t.Fatalf("expected carried pendingApprovalKey with pendingApprovalRetry=true to retry in WAITING_FOR_USER, got %d pushes", got)
		}
	})
}
