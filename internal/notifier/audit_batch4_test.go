package notifier

import (
	"context"
	"encoding/json"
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
	"antigravity-mobile/internal/proxy"
)

type batch4CaptureSender struct {
	mu       sync.Mutex
	payloads []PushPayload
}

func (c *batch4CaptureSender) Name() string { return "capture" }

func (c *batch4CaptureSender) Send(_ context.Context, payload PushPayload) error {
	c.mu.Lock()
	c.payloads = append(c.payloads, payload)
	c.mu.Unlock()
	return nil
}

func (c *batch4CaptureSender) snapshot() []PushPayload {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]PushPayload, len(c.payloads))
	copy(out, c.payloads)
	return out
}

func TestAuditBatch4_CIAlertURLRedactionGatewayParamAndRelayClients(t *testing.T) {
	// 1. Redacted CI alert with empty cascadeID MUST NOT leak private GitHub URL.
	capRed := &batch4CaptureSender{}
	nRed := NewNotifierWithSender(config.NotificationConfig{Enabled: true, PushRedact: true}, capRed)
	nRed.SetGatewayIdentity("gw-hub-123", "MyMac")
	t.Cleanup(nRed.CloseDeferredApprovals)

	run := proxy.CIRunItem{
		RunID:        4242,
		WorkflowName: "Deploy Secret Prod",
		Owner:        "private-org",
		Repo:         "secret-repo",
		HeadBranch:   "main",
		Status:       "completed",
		Conclusion:   "failure",
		URL:          "https://github.com/private-org/secret-repo/actions/runs/4242",
		TotalJobs:    3,
	}
	if err := nRed.NotifyCIRunCompleted("", run); err != nil {
		t.Fatalf("NotifyCIRunCompleted (redacted): %v", err)
	}
	gotRed := capRed.snapshot()
	if len(gotRed) != 1 {
		t.Fatalf("expected 1 redacted CI push, got %d", len(gotRed))
	}
	if gotRed[0].URL != "" {
		t.Fatalf("redacted CI push leaked external URL: %q", gotRed[0].URL)
	}

	// 2. Unredacted CI alert with empty cascadeID keeps raw GitHub URL WITHOUT appending gw=.
	capOpen := &batch4CaptureSender{}
	nOpen := NewNotifierWithSender(config.NotificationConfig{Enabled: true, PushRedact: false}, capOpen)
	nOpen.SetGatewayIdentity("gw-hub-123", "MyMac")
	t.Cleanup(nOpen.CloseDeferredApprovals)
	if err := nOpen.NotifyCIRunCompleted("", run); err != nil {
		t.Fatalf("NotifyCIRunCompleted (unredacted): %v", err)
	}
	gotOpen := capOpen.snapshot()
	if len(gotOpen) != 1 {
		t.Fatalf("expected 1 unredacted CI push, got %d", len(gotOpen))
	}
	if gotOpen[0].URL != run.URL {
		t.Fatalf("unredacted CI push URL = %q, want %q (must not append gw=)", gotOpen[0].URL, run.URL)
	}

	// 3. Forwarded redaction clears external URLs and maps question/workflow action kinds properly.
	redFwd := redactForwardedPushPayload(PushPayload{
		Category: "antigravity_action",
		URL:      "https://github.com/private-org/secret-repo/actions/runs/4242",
		Meta: &PushMeta{
			EventType:   "ask_question",
			ActionLabel: "question",
			RiskLevel:   "normal",
		},
	})
	if redFwd.URL != "" {
		t.Fatalf("redactForwardedPushPayload leaked external URL %q", redFwd.URL)
	}
	if _, bodyQ := redFwd.Localize("en"); bodyQ != msgRedactedActionBodyFor("en", "ask_question", false) {
		t.Fatalf("question redacted body = %q, want %q", bodyQ, msgRedactedActionBodyFor("en", "ask_question", false))
	}
	redWf := redactForwardedPushPayload(PushPayload{
		Category: "antigravity_action",
		Meta: &PushMeta{
			EventType:   "workflow_approval",
			ActionLabel: "workflow",
			RiskLevel:   "normal",
		},
	})
	if _, bodyW := redWf.Localize("en"); bodyW != msgRedactedActionBodyFor("en", "workflow_approval", false) {
		t.Fatalf("workflow redacted body = %q, want %q", bodyW, msgRedactedActionBodyFor("en", "workflow_approval", false))
	}

	// 4. APNsRelayClient & FCMRelayClient must omit non-app-deeplink https:// URLs so pushrelay never 400s.
	var apnsSeenURL string
	var fcmSeenData map[string]string
	relaySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/push/alert":
			var req APNsRelayAlertRequest
			_ = json.NewDecoder(r.Body).Decode(&req)
			apnsSeenURL = req.URL
		case "/v1/push/fcm":
			var req FCMRelayRequest
			_ = json.NewDecoder(r.Body).Decode(&req)
			fcmSeenData = req.Data
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(APNsRelayResponse{OK: true, Status: 200})
	}))
	defer relaySrv.Close()

	store, err := NewPushDeviceStore("")
	if err != nil {
		t.Fatalf("NewPushDeviceStore: %v", err)
	}
	_ = store.UpsertAlertToken("ios-1", "ios", sampleHexToken("aaaa"), "production", nil, nil)
	_ = store.UpsertFCMToken("and-1", "fcm-token-ci-1234567890", "en", nil)

	ciPayload := PushPayload{
		Title:    "CI Failed",
		Body:     "build failed",
		URL:      "https://github.com/org/repo/actions/runs/99",
		Category: "antigravity_error",
	}
	apns := NewAPNsRelayClient(relaySrv.URL, store)
	if err := apns.Send(context.Background(), ciPayload); err != nil {
		t.Fatalf("APNs Send: %v", err)
	}
	if apnsSeenURL != "" {
		t.Fatalf("APNsRelayClient sent disallowed https URL %q to pushrelay", apnsSeenURL)
	}
	fcm := NewFCMClient(config.NotificationConfig{
		FCMRelayURL:    relaySrv.URL,
		FCMDeviceToken: "fcm-token-ci-1234567890",
	})
	if err := fcm.Send(context.Background(), ciPayload); err != nil {
		t.Fatalf("FCM Send: %v", err)
	}
	if fcmSeenData["url"] != "" || fcmSeenData["deeplink"] != "" {
		t.Fatalf("FCMRelayClient sent disallowed https URL in data: %+v", fcmSeenData)
	}
}

func TestAuditBatch4_DirectCacheMissPushRedactsStreakAndTokens(t *testing.T) {
	capSender := &batch4CaptureSender{}
	n := NewNotifierWithSender(config.NotificationConfig{Enabled: true, PushRedact: true}, capSender)
	t.Cleanup(n.CloseDeferredApprovals)

	if err := n.sendCacheMissPush("cid-cm-red", "Secret Project Alpha", 7, 185000); err != nil {
		t.Fatalf("sendCacheMissPush: %v", err)
	}
	got := capSender.snapshot()
	if len(got) != 1 {
		t.Fatalf("expected 1 push, got %d", len(got))
	}
	_, bodyEn := got[0].Localize("en")
	if bodyEn != msgRedactedCacheMissBodyFor("en") {
		t.Fatalf("redacted cache-miss body = %q, want %q", bodyEn, msgRedactedCacheMissBodyFor("en"))
	}
	if strings.Contains(bodyEn, "7") || strings.Contains(bodyEn, "185") || strings.Contains(bodyEn, "Secret") {
		t.Fatalf("redacted cache-miss body leaked sensitive details: %q", bodyEn)
	}
}

func TestAuditBatch4_WebhookSSRFBlocksNAT64AndSIITEmbeddedIPs(t *testing.T) {
	blockedCases := []string{
		"64:ff9b::169.254.169.254",
		"64:ff9b:1::169.254.169.254",
		"::ffff:0:169.254.169.254",
		"64:ff9b::100.100.100.200",
		"::169.254.169.254",
		"64:ff9b::0.0.0.1",
	}
	for _, raw := range blockedCases {
		ip := net.ParseIP(raw)
		if ip == nil {
			t.Fatalf("failed to parse IP %q", raw)
		}
		if !isBlockedSSRFIP(ip) {
			t.Fatalf("isBlockedSSRFIP(%q) = false, want true", raw)
		}
	}

	selfHostCases := []string{
		"64:ff9b::127.0.0.1",
		"64:ff9b:1::127.0.0.1",
		"::ffff:0:127.0.0.1",
	}
	for _, raw := range selfHostCases {
		ip := net.ParseIP(raw)
		if !isSelfHostIP(ip) {
			t.Fatalf("isSelfHostIP(%q) = false, want true", raw)
		}
	}

	privateCases := []string{
		"64:ff9b::10.0.0.1",
		"64:ff9b:1::1.1.1.1",
		"::ffff:0:100.64.0.1",
	}
	for _, raw := range privateCases {
		ip := net.ParseIP(raw)
		if !isPrivateOrTailscaleIP(ip) {
			t.Fatalf("isPrivateOrTailscaleIP(%q) = false, want true", raw)
		}
	}

	// Normal public IPv6 & public NAT64 remain permitted.
	for _, pub := range []string{"2606:4700:4700::1111", "64:ff9b::1.1.1.1"} {
		ip := net.ParseIP(pub)
		if isBlockedSSRFIP(ip) || isSelfHostIP(ip) || isPrivateOrTailscaleIP(ip) {
			t.Fatalf("public IP %q unexpectedly blocked", pub)
		}
	}
}

func TestAuditBatch4_DispatchApprovalPushRaceWithDismissAndClose(t *testing.T) {
	runCase := func(t *testing.T, triggerAction func(n *Notifier)) {
		t.Helper()
		capSender := &batch4CaptureSender{}
		n := NewNotifierWithSender(config.NotificationConfig{Enabled: true}, capSender)
		t.Cleanup(n.CloseDeferredApprovals)
		muteOn := true
		delaySec := 30
		_, _ = n.UpdateAlertPreferences(AlertPreferencesPatch{
			DesktopActiveMute:           &muteOn,
			DesktopActiveMuteApprovals:  &muteOn,
			DesktopApprovalDelaySeconds: &delaySec,
		})

		probeEntered := make(chan struct{}, 1)
		releaseProbe := make(chan struct{})
		n.SetDesktopPresenceDetector(NewDesktopPresenceDetectorWithProbe(func() DesktopPresenceSnapshot {
			select {
			case probeEntered <- struct{}{}:
			default:
			}
			<-releaseProbe
			return DesktopPresenceSnapshot{
				Supported:               true,
				IdleDuration:            1 * time.Second,
				ScreenLocked:            false,
				ForegroundSupported:     true,
				ForegroundApp:           "Antigravity",
				ForegroundIsAntigravity: true,
			}
		}))

		done := make(chan error, 1)
		go func() {
			done <- n.dispatchApprovalPush("action:cid-race:k1", "cid-race", "k1", PushPayload{
				Title:     "Approval",
				Body:      "Run cmd",
				Category:  "antigravity_action",
				CascadeID: "cid-race",
			})
		}()

		select {
		case <-probeEntered:
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for desktop probe")
		}

		triggerAction(n)
		close(releaseProbe)

		select {
		case err := <-done:
			if err != nil {
				t.Fatalf("dispatchApprovalPush: %v", err)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for dispatchApprovalPush")
		}

		if n.HasDeferredApprovals() {
			t.Fatal("deferred approval timer was scheduled despite concurrent dismiss/close")
		}
		if got := capSender.snapshot(); len(got) != 0 {
			t.Fatalf("expected 0 pushes after concurrent dismiss/close, got %d", len(got))
		}
	}

	t.Run("dismiss_during_probe", func(t *testing.T) {
		runCase(t, func(n *Notifier) {
			_ = n.NotifyDismissApproval("cid-race", "k1")
		})
	})
	t.Run("close_during_probe", func(t *testing.T) {
		runCase(t, func(n *Notifier) {
			n.CloseDeferredApprovals()
		})
	})
}

func TestAuditBatch4_LiveActivityEndSessionCleansUpWhenTargetsGone(t *testing.T) {
	relaySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(APNsRelayResponse{OK: true, Status: 200})
	}))
	defer relaySrv.Close()

	store, err := NewPushDeviceStore("")
	if err != nil {
		t.Fatalf("NewPushDeviceStore: %v", err)
	}
	startTok := sampleHexToken("7777")
	_ = store.UpsertLiveActivityStartToken("dev-1", "ios", startTok, "production", nil)
	store.MarkLiveActivityStarted("dev-1", "cid-cleanup", time.Now())

	apns := NewAPNsRelayClient(relaySrv.URL, store)
	disp := NewLiveActivityDispatcher(apns, true)
	disp.mu.Lock()
	disp.tracks["cid-cleanup"] = &liveActivityTrack{firstSeenAt: time.Now()}
	disp.members["cid-cleanup"] = &liveActivityMember{}
	disp.mu.Unlock()
	disp.coalesceMu.Lock()
	disp.pendingLatest["cid-cleanup"] = liveActivityPendingSlot{}
	disp.coalesceMu.Unlock()

	// Unregister the last device so disp.IsActive() becomes false.
	store.ClearLiveActivityStartToken("dev-1", startTok)
	if disp.IsActive() {
		t.Fatal("expected disp.IsActive() == false after clearing all targets")
	}
	if !disp.HasStateForCascade("cid-cleanup") {
		t.Fatal("expected HasStateForCascade to detect lingering state even when IsActive() is false")
	}

	disp.EndSession(context.Background(), "cid-cleanup", "Done", "COMPLETED", 5)

	disp.mu.Lock()
	_, hasTrack := disp.tracks["cid-cleanup"]
	_, hasMember := disp.members["cid-cleanup"]
	disp.mu.Unlock()
	disp.coalesceMu.Lock()
	_, hasPending := disp.pendingLatest["cid-cleanup"]
	disp.coalesceMu.Unlock()
	if hasTrack || hasMember || hasPending || store.HasLiveActivityStateForCascade("cid-cleanup") {
		t.Fatalf("EndSession leaked state when IsActive()==false: track=%v member=%v pending=%v store=%v",
			hasTrack, hasMember, hasPending, store.HasLiveActivityStateForCascade("cid-cleanup"))
	}
}

func TestAuditBatch4_LiveActivitySyncForegroundCallbackOutsideLock(t *testing.T) {
	relaySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(APNsRelayResponse{OK: true, Status: 200})
	}))
	defer relaySrv.Close()

	store, err := NewPushDeviceStore("")
	if err != nil {
		t.Fatalf("NewPushDeviceStore: %v", err)
	}
	_ = store.UpsertLiveActivityToken("dev-fg", "ios", "cid-fg", sampleHexToken("8888"), "production")

	apns := NewAPNsRelayClient(relaySrv.URL, store)
	disp := NewLiveActivityDispatcher(apns, true)
	// Seed an initial sent track so the second update takes the non-critical foreground check branch.
	disp.mu.Lock()
	disp.tracks["cid-fg"] = &liveActivityTrack{
		firstSeenAt:         time.Now().Add(-time.Minute),
		routineAnchorAt:     time.Now().Add(-time.Minute),
		hasSentOnce:         true,
		hasSentOnceByDevice: map[string]bool{"dev-fg": true},
		lastStatusByDevice:  map[string]string{"dev-fg": "RUNNING"},
		lastPendingByDevice: map[string]bool{"dev-fg": false},
		lastHashByDevice:    map[string]string{},
		lastSentAtByDevice:  map[string]time.Time{},
		deferredSyncByDevice: map[string]bool{},
		startedAt:           map[string]time.Time{},
		startedSteps:        map[string]int{},
		startedPendingKey:   map[string]string{},
		retryAfter:          map[string]time.Time{},
		failCount:           map[string]int{},
	}
	disp.mu.Unlock()

	var fgCalled atomic.Bool
	disp.SetActiveDeviceChecker(func(deviceID string) bool {
		fgCalled.Store(true)
		// Acquire d.mu inside callback; would deadlock immediately if syncFromDetails held d.mu!
		disp.mu.Lock()
		disp.mu.Unlock()
		return true
	})

	done := make(chan struct{})
	go func() {
		defer close(done)
		disp.SyncFromDetails(context.Background(), &proxy.TrajectoryDetails{
			CascadeID:  "cid-fg",
			Title:      "FG Check",
			Status:     "CASCADE_RUN_STATUS_RUNNING",
			TotalSteps: 3,
		})
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("deadlock detected: isForegroundDevice callback ran while d.mu was held")
	}
	if !fgCalled.Load() {
		t.Fatal("expected foreground checker callback to be invoked")
	}
}

func TestAuditBatch4_SafeDialContextOrdersIPv4First(t *testing.T) {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("Listen tcp4: %v", err)
	}
	defer ln.Close()
	go func() {
		for {
			c, aErr := ln.Accept()
			if aErr != nil {
				return
			}
			_ = c.Close()
		}
	}()
	_, portStr, _ := net.SplitHostPort(ln.Addr().String())

	origLookup := lookupIPAddrFn
	t.Cleanup(func() { lookupIPAddrFn = origLookup })
	lookupIPAddrFn = func(_ context.Context, _ string) ([]net.IPAddr, error) {
		// Return unreachable IPv6 first, then listening IPv4.
		return []net.IPAddr{
			{IP: net.ParseIP("2001:db8::1")},
			{IP: net.ParseIP("127.0.0.1")},
		}, nil
	}

	disp := &WebhookDispatcher{}
	dialFn := disp.safeDialContext(&net.Dialer{Timeout: 2 * time.Second})

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	conn, err := dialFn(ctx, "tcp", net.JoinHostPort("dualstack.example", portStr))
	if err != nil {
		t.Fatalf("safeDialContext failed: %v", err)
	}
	defer conn.Close()
	if !strings.HasPrefix(conn.RemoteAddr().String(), "127.0.0.1:") {
		t.Fatalf("expected IPv4-first dial to 127.0.0.1, got %s", conn.RemoteAddr().String())
	}
}

func TestAuditBatch4_RedactedRoutineApprovalNotRenderedHighRiskOnWebhooks(t *testing.T) {
	routineRedacted := PushPayload{
		Title:    "Approval Required",
		Body:     "Terminal command awaits approval.",
		Category: "antigravity_action_high", // set under MGY_PUSH_REDACT=1 to hide quick-approve buttons
		Meta: &PushMeta{
			EventType: "run_command",
			RiskLevel: "normal",
		},
	}
	proceedRedacted := PushPayload{
		Title:    "Plan Ready",
		Body:     "Plan ready. Open app to confirm Proceed.",
		Category: "antigravity_action_high",
		Meta: &PushMeta{
			EventType: "proceed",
			RiskLevel: "normal",
		},
	}
	highRisk := PushPayload{
		Title:    "High Risk Approval",
		Body:     "High-risk action awaits approval.",
		Category: "antigravity_action_high",
		Meta: &PushMeta{
			EventType: "run_command",
			RiskLevel: "high",
		},
	}

	if _, sound := resolveBarkLevelAndSound(routineRedacted); sound != "alarm" {
		t.Fatalf("routine redacted Bark sound = %q, want alarm", sound)
	}
	if _, sound := resolveBarkLevelAndSound(highRisk); sound != "suspense" {
		t.Fatalf("true high-risk Bark sound = %q, want suspense", sound)
	}
	highLabel := msgRiskHighLabelFor("en")
	if md := buildBarkMarkdown(routineRedacted, "en", true); strings.Contains(md, highLabel) {
		t.Fatalf("routine redacted Bark markdown rendered High Risk badge: %q", md)
	}
	if tpl := feishuCardTemplate(routineRedacted); tpl != "orange" {
		t.Fatalf("routine redacted Feishu template = %q, want orange", tpl)
	}
	if tpl := feishuCardTemplate(proceedRedacted); tpl != "blue" {
		t.Fatalf("proceed redacted Feishu template = %q, want blue", tpl)
	}
	if tpl := feishuCardTemplate(highRisk); tpl != "red" {
		t.Fatalf("true high-risk Feishu template = %q, want red", tpl)
	}
	if card := buildCardMarkdownFields(routineRedacted, "en", true); strings.Contains(card, highLabel) {
		t.Fatalf("routine redacted Feishu/DingTalk card rendered High Risk: %q", card)
	}
	if tg := buildTelegramHTML(routineRedacted, "en", true); strings.Contains(tg, highLabel) {
		t.Fatalf("routine redacted Telegram HTML rendered High Risk: %q", tg)
	}
	if !strings.Contains(buildTelegramHTML(highRisk, "en", true), highLabel) {
		t.Fatal("true high-risk Telegram HTML missing High Risk badge")
	}
}

func TestAuditBatch4_AutoCompactMemoizesStaticIdleMeterRPC(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("MGY_AI_ASSIST_PREFS_PATH", filepath.Join(t.TempDir(), "ai_assist_prefs.json"))
	var meterCalls atomic.Int32
	lsSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectoryGeneratorMetadata") {
			meterCalls.Add(1)
			// Below threshold: 10_000 / 200_000 = 5%
			_, _ = w.Write([]byte(`{"generatorMetadata":[{"chatModel":{"model":"MODEL_PLACEHOLDER_M318","chatStartMetadata":{"contextWindowMetadata":{"maxContextTokens":"200000"}},"usage":{"inputTokens":"8000","outputTokens":"2000"}}}]}`))
			return
		}
		_, _ = w.Write([]byte(`{}`))
	}))
	defer lsSrv.Close()

	p := newTestProxyForNotifier(t, lsSrv)
	patchReq := httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/prefs", strings.NewReader(`{"autoCompactMode":"auto","autoCompactThresholdPercent":80,"autoCompactThresholdTokens":200000,"autoCompactSettleSec":60,"autoCompactIdleEnabled":false}`))
	patchRec := httptest.NewRecorder()
	p.HandleAIAssistPrefs(patchRec, patchReq)
	if patchRec.Code != http.StatusOK {
		t.Fatalf("HandleAIAssistPrefs failed: %d %s", patchRec.Code, patchRec.Body.String())
	}

	baseNow := time.Now().UTC().Add(10 * time.Minute)
	w := NewWatcher(p, NewNotifierWithSender(config.NotificationConfig{Enabled: true}, &batch4CaptureSender{}))
	w.autoCompactEvalInterval = 15 * time.Second

	summaries := map[string]map[string]interface{}{
		"cid-static-idle": {
			"status":           "CASCADE_RUN_STATUS_IDLE",
			"stepCount":        float64(25),
			"lastModifiedTime": baseNow.Add(-5 * time.Minute).Format(time.RFC3339Nano),
			"summary":          "Static idle chat",
		},
	}

	// Pass 1..3: unchanged steps & lastModifiedTime -> memoized entry stays at fetchedAt=baseNow (zero extra FetchContextMeter calls).
	w.evaluateAutoCompact(baseNow, summaries, nil, nil, nil, nil)
	w.evaluateAutoCompact(baseNow.Add(20*time.Second), summaries, nil, nil, nil, nil)
	w.evaluateAutoCompact(baseNow.Add(40*time.Second), summaries, nil, nil, nil, nil)
	if got := meterCalls.Load(); got != 1 {
		t.Fatalf("static idle session triggered %d FetchContextMeter RPCs across 3 passes, want 1", got)
	}
	w.mu.RLock()
	entryBefore := w.autoCompactMeterCache["cid-static-idle"]
	w.mu.RUnlock()
	if entryBefore.steps != 25 || !entryBefore.fetchedAt.Equal(baseNow) {
		t.Fatalf("unexpected memoized cache entry before step change: %+v", entryBefore)
	}

	// Pass 4: stepCount advances -> cache entry invalidates and refreshes fetchedAt to baseNow+60s.
	summaries["cid-static-idle"]["stepCount"] = float64(26)
	t4 := baseNow.Add(60 * time.Second)
	w.evaluateAutoCompact(t4, summaries, nil, nil, nil, nil)
	w.mu.RLock()
	entryAfter := w.autoCompactMeterCache["cid-static-idle"]
	w.mu.RUnlock()
	if entryAfter.steps != 26 || !entryAfter.fetchedAt.Equal(t4) {
		t.Fatalf("expected cache invalidation on stepCount change: got %+v, want steps=26 fetchedAt=%v", entryAfter, t4)
	}

	// Verify per-pass RPC cap bounds cold scans across many idle sessions.
	for i := 0; i < 12; i++ {
		summaries["cid-cap-"+string(rune('a'+i))] = map[string]interface{}{
			"status":           "CASCADE_RUN_STATUS_IDLE",
			"stepCount":        float64(25),
			"lastModifiedTime": baseNow.Add(-5 * time.Minute).Format(time.RFC3339Nano),
			"summary":          "Idle chat",
		}
	}
	beforeCap := meterCalls.Load()
	w.evaluateAutoCompact(baseNow.Add(80*time.Second), summaries, nil, nil, nil, nil)
	delta := meterCalls.Load() - beforeCap
	if delta > maxAutoCompactMeterRPCsPerPass {
		t.Fatalf("single pass issued %d fresh FetchContextMeter RPCs, exceeding cap %d", delta, maxAutoCompactMeterRPCsPerPass)
	}
}

func TestAuditBatch4_ResolveQuietHoursLocationCachesParsedLocation(t *testing.T) {
	loc1 := ResolveQuietHoursLocation("America/New_York")
	loc2 := ResolveQuietHoursLocation("America/New_York")
	if loc1 == nil || loc1 == time.Local {
		t.Fatalf("expected America/New_York location, got %v", loc1)
	}
	if loc1 != loc2 {
		t.Fatal("expected ResolveQuietHoursLocation to reuse cached *time.Location pointer")
	}
	if SanitizeQuietHoursTZ("../etc/passwd") != "" {
		t.Fatal("expected traversal timezone to be rejected")
	}
	if ResolveQuietHoursLocation("Invalid/Zone_Does_Not_Exist") != time.Local {
		t.Fatal("expected invalid timezone to fall back to time.Local")
	}
}
