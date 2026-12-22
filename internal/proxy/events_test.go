package proxy

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"antigravity-mobile/internal/cockpit"
	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/testutil"
)

func TestListSignature(t *testing.T) {
	a := []byte(`{"trajectorySummaries":{"a":{"status":"IDLE","stepCount":1},"b":{"status":"IDLE","stepCount":2}}}`)
	reordered := []byte(`{"trajectorySummaries":{"b":{"status":"IDLE","stepCount":2},"a":{"status":"IDLE","stepCount":1}}}`)
	changed := []byte(`{"trajectorySummaries":{"a":{"status":"RUNNING","stepCount":1},"b":{"status":"IDLE","stepCount":2}}}`)

	sa, ok := listSignature(a)
	if !ok {
		t.Fatal("signature failed")
	}
	if sb, _ := listSignature(reordered); sb != sa {
		t.Fatal("signature must not depend on key order")
	}
	if sc, _ := listSignature(changed); sc == sa {
		t.Fatal("signature must change when a status changes")
	}
	if _, ok := listSignature([]byte(`not json`)); ok {
		t.Fatal("invalid body must not produce a signature")
	}
}

func TestListSignatureIgnoresDeletedCascades(t *testing.T) {
	RecordDeletedCascade("evt-deleted")
	with := []byte(`{"trajectorySummaries":{"keep":{"status":"IDLE"},"evt-deleted":{"status":"IDLE"}}}`)
	without := []byte(`{"trajectorySummaries":{"keep":{"status":"IDLE"}}}`)
	s1, _ := listSignature(with)
	s2, _ := listSignature(without)
	if s1 != s2 {
		t.Fatal("tombstoned cascades must not affect the signature")
	}
}

func TestEventsHubBaselineAndCoalescing(t *testing.T) {
	var h eventsHub
	sub, unsub := h.subscribe(func(ctx context.Context, _ <-chan struct{}) { <-ctx.Done() })
	defer unsub()

	h.observe(1) // baseline only
	select {
	case <-sub.wake:
		t.Fatal("first observation must only set the baseline")
	default:
	}
	h.observe(1)
	select {
	case <-sub.wake:
		t.Fatal("unchanged signature must not notify")
	default:
	}

	// Two changes before the subscriber drains coalesce into one wake-up, with the latest revision.
	h.observe(2)
	h.observe(3)
	<-sub.wake
	select {
	case <-sub.wake:
		t.Fatal("changes must coalesce into a single wake-up")
	default:
	}
	if got := h.currentRev(); got != 2 {
		t.Fatalf("rev = %d, want 2", got)
	}
}

func TestEventsHubDetectorLifecycle(t *testing.T) {
	var h eventsHub
	running := make(chan struct{})
	stopped := make(chan struct{})
	_, unsub := h.subscribe(func(ctx context.Context, _ <-chan struct{}) {
		close(running)
		<-ctx.Done()
		close(stopped)
	})
	<-running
	_, unsub2 := h.subscribe(func(context.Context, <-chan struct{}) { t.Error("detector must start once, for the first subscriber") })
	unsub()
	select {
	case <-stopped:
		t.Fatal("detector stopped while a subscriber remained")
	case <-time.After(50 * time.Millisecond):
	}
	unsub2()
	select {
	case <-stopped:
	case <-time.After(time.Second):
		t.Fatal("detector must stop with the last subscriber")
	}
}

// End to end against a fake upstream: hello on connect, one "changed" frame when the list changes,
// and silence while it does not.
func TestHandleEventsEndToEnd(t *testing.T) {
	oldPoll, oldNudge, oldTTL := eventsPollInterval, eventsNudgeSpacing, allTrajectoriesTTL
	eventsPollInterval, eventsNudgeSpacing, allTrajectoriesTTL = 30*time.Millisecond, 0, 80*time.Millisecond
	defer func() { eventsPollInterval, eventsNudgeSpacing, allTrajectoriesTTL = oldPoll, oldNudge, oldTTL }()

	var mu sync.Mutex
	status := "IDLE"
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		w.Write([]byte(`{"trajectorySummaries":{"evt-e2e":{"status":"` + status + `","stepCount":1}}}`))
	}))
	defer upstream.Close()
	_, portStr, _ := net.SplitHostPort(upstream.Listener.Addr().String())
	port, _ := strconv.Atoi(portStr)

	p := &Proxy{mediumClient: upstream.Client(), wsConns: map[*websocket.Conn]struct{}{}, activePort: port}
	gw := httptest.NewServer(http.HandlerFunc(p.HandleEvents))
	defer gw.Close()

	c, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(gw.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	// gorilla connections are unusable after a read timeout, so frames are pumped into a channel.
	frames := make(chan eventsFrame, 8)
	go func() {
		defer close(frames)
		for {
			var f eventsFrame
			if err := c.ReadJSON(&f); err != nil {
				return
			}
			frames <- f
		}
	}()
	next := func(d time.Duration) (eventsFrame, bool) {
		select {
		case f, ok := <-frames:
			return f, ok
		case <-time.After(d):
			return eventsFrame{}, false
		}
	}

	hello, ok := next(2 * time.Second)
	if !ok || hello.Type != "hello" {
		t.Fatalf("hello: %+v ok=%v", hello, ok)
	}

	// Unchanged upstream (several poll cycles beyond the shortened 80ms snapshot TTL) -> no frame.
	if f, got := next(180 * time.Millisecond); got {
		t.Fatalf("unexpected frame while nothing changed: %+v", f)
	}

	mu.Lock()
	status = "RUNNING"
	mu.Unlock()
	f, ok := next(4 * time.Second)
	if !ok || f.Type != "changed" || f.Rev != hello.Rev+1 {
		t.Fatalf("changed: %+v ok=%v (hello rev %d)", f, ok, hello.Rev)
	}
}

type fakeDiscoverer struct {
	mu  sync.Mutex
	cur *inspector.InstanceInfo
}

func (f *fakeDiscoverer) Current() *inspector.InstanceInfo {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.cur
}
func (f *fakeDiscoverer) set(c *inspector.InstanceInfo)            { f.mu.Lock(); f.cur = c; f.mu.Unlock() }
func (f *fakeDiscoverer) Scan() *inspector.InstanceInfo            { return f.Current() }
func (f *fakeDiscoverer) Start()                                   {}
func (f *fakeDiscoverer) Stop()                                    {}
func (f *fakeDiscoverer) OnUpdate(fn func(inspector.InstanceInfo)) {}

// hello carries the desktop state, "beat" frames follow periodically, and a desktop flip is pushed at once.
func TestHandleEventsBeat(t *testing.T) {
	oldBeat, oldCheck := eventsBeatInterval, eventsDesktopCheckInterval
	eventsBeatInterval, eventsDesktopCheckInterval = 80*time.Millisecond, 20*time.Millisecond
	defer func() { eventsBeatInterval, eventsDesktopCheckInterval = oldBeat, oldCheck }()

	fd := &fakeDiscoverer{}
	fd.set(&inspector.InstanceInfo{IsHealthy: true, Port: 1})
	p := &Proxy{insp: fd, wsConns: map[*websocket.Conn]struct{}{}}
	gw := httptest.NewServer(http.HandlerFunc(p.HandleEvents))
	defer gw.Close()
	c, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(gw.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	frames := make(chan eventsFrame, 64)
	go func() {
		defer close(frames)
		for {
			var f eventsFrame
			if err := c.ReadJSON(&f); err != nil {
				return
			}
			frames <- f
		}
	}()
	next := func() eventsFrame {
		select {
		case f := <-frames:
			return f
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for frame")
			return eventsFrame{}
		}
	}
	if h := next(); h.Type != "hello" || h.Desktop != "ok" || h.TS == 0 {
		t.Fatalf("hello: %+v", h)
	}
	if b := next(); b.Type != "beat" || b.Desktop != "ok" {
		t.Fatalf("beat: %+v", b)
	}
	fd.set(&inspector.InstanceInfo{IsHealthy: false})
	for i := 0; i < 20; i++ {
		if f := next(); f.Type == "beat" && f.Desktop == "down" {
			return
		}
	}
	t.Fatal("desktop flip to down was never reported")
}

func TestExtractAlertMetaAndSummary(t *testing.T) {
	doneDetails := &TrajectoryDetails{
		CascadeID:    "cid-done-1",
		Title:        "REC vNext全栈重构计划",
		WorkspaceURI: "file:///Users/baiya-mac/work/rec",
		TotalSteps:   862,
		AllMessages: []CascadeMessageItem{
			{ID: "u1", Type: "user", Role: "user", Text: "请完成 Phase 3 重构"},
			{ID: "a1", Type: "agent", Role: "assistant", Text: "### 已完成\n- **全栈接口改造**已完成并跑通 [tests.go](file:///tmp/tests.go)\n```go\nfmt.Println(\"ok\")\n```\n共通过 18 项单元测试。"},
		},
	}
	title, ws, summary, steps := extractAlertMetaFromDetails("done", doneDetails)
	if title != "REC vNext全栈重构计划" {
		t.Fatalf("unexpected title: %q", title)
	}
	if ws != "rec" {
		t.Fatalf("unexpected workspace: %q", ws)
	}
	if steps != 862 {
		t.Fatalf("unexpected steps: %d", steps)
	}
	if !strings.Contains(summary, "全栈接口改造") || !strings.Contains(summary, "18 项单元测试") || strings.Contains(summary, "```") || strings.Contains(summary, "**") {
		t.Fatalf("unexpected cleaned summary: %q", summary)
	}

	actionDetails := &TrajectoryDetails{
		CascadeID:    "cid-act-1",
		Title:        "部署网关",
		WorkspaceURI: "file:///Users/baiya-mac/work/multigravity",
		TotalSteps:   12,
		PendingInteraction: &PendingInteraction{
			Type:   "run_command",
			Target: "go build -o bin/mgy ./cmd/gateway",
		},
	}
	_, wsAct, sumAct, _ := extractAlertMetaFromDetails("action", actionDetails)
	if wsAct != "multigravity" || sumAct != "go build -o bin/mgy ./cmd/gateway" {
		t.Fatalf("unexpected action meta: ws=%q sum=%q", wsAct, sumAct)
	}

	errDetails := &TrajectoryDetails{
		CascadeID:    "cid-err-1",
		Title:        "构建失败排查",
		ErrorMessage: "compile error: undefined symbol Foo",
		TotalSteps:   5,
	}
	_, _, sumErr, _ := extractAlertMetaFromDetails("error", errDetails)
	if sumErr != "compile error: undefined symbol Foo" {
		t.Fatalf("unexpected error summary: %q", sumErr)
	}
}

func TestHandleEvents_UIPreferencesAndConversationOrderBroadcasts(t *testing.T) {
	t.Setenv("MULTIGRAVITY_DATA_DIR", t.TempDir())
	ResetUIPreferencesCache()

	p := &Proxy{wsConns: map[*websocket.Conn]struct{}{}}
	gw := httptest.NewServer(http.HandlerFunc(p.HandleEvents))
	defer gw.Close()

	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(gw.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	frames := make(chan eventsFrame, 16)
	go func() {
		defer close(frames)
		for {
			var f eventsFrame
			if err := conn.ReadJSON(&f); err != nil {
				return
			}
			frames <- f
		}
	}()

	waitType := func(want string) eventsFrame {
		t.Helper()
		deadline := time.After(2 * time.Second)
		for {
			select {
			case f, ok := <-frames:
				if !ok {
					t.Fatalf("stream closed before %q", want)
				}
				if f.Type == want {
					return f
				}
			case <-deadline:
				t.Fatalf("timed out waiting for %q frame", want)
			}
		}
	}

	waitType("hello")

	// 1. POST /gateway/ui-preferences -> ui_preferences_changed broadcast
	uiReq := httptest.NewRequest(http.MethodPost, "/gateway/ui-preferences", strings.NewReader(`{"showToolDetails":false}`))
	uiRec := httptest.NewRecorder()
	p.HandleUIPreferences(uiRec, uiReq)
	if uiRec.Code != http.StatusOK {
		t.Fatalf("HandleUIPreferences status=%d body=%s", uiRec.Code, uiRec.Body.String())
	}
	uiFrame := waitType("ui_preferences_changed")
	if uiFrame.TS <= 0 {
		t.Fatalf("expected non-zero ts in ui_preferences_changed frame: %+v", uiFrame)
	}

	// 2. POST /gateway/conversation-order -> conversation_order_changed broadcast
	ordReq := httptest.NewRequest(http.MethodPost, "/gateway/conversation-order", strings.NewReader(`{"orderMode":"creation"}`))
	ordRec := httptest.NewRecorder()
	p.HandleConversationOrder(ordRec, ordReq)
	if ordRec.Code != http.StatusOK {
		t.Fatalf("HandleConversationOrder status=%d body=%s", ordRec.Code, ordRec.Body.String())
	}
	ordFrame := waitType("conversation_order_changed")
	if ordFrame.TS <= 0 {
		t.Fatalf("expected non-zero ts in conversation_order_changed frame: %+v", ordFrame)
	}
}

func TestHandleEvents_ZeroSubRevBumpAndHelloWatermarks(t *testing.T) {
	t.Setenv("MULTIGRAVITY_DATA_DIR", t.TempDir())
	p := &Proxy{wsConns: map[*websocket.Conn]struct{}{}}
	p.events.rev = 10

	// Even with 0 subscribers, notifyEnrichedListChanged must bump rev so reconnecting sinceRev clients refetch.
	p.notifyEnrichedListChanged()
	if got := p.events.currentRev(); got != 11 {
		t.Fatalf("expected rev=11 with 0 subscribers, got %d", got)
	}

	// Watermarks advance even with 0 subscribers and are surfaced on hello frames.
	p.events.NotifyConversationOrderChanged()
	p.events.NotifyUIPreferencesChanged()
	p.BroadcastDraftEvent(DraftChangeEvent{ScopeKey: "conv:c1", Rev: 1})
	p.BroadcastAccountSwitched("user@example.com", 5, "manual")

	gw := httptest.NewServer(http.HandlerFunc(p.HandleEvents))
	defer gw.Close()
	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(gw.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	var hello eventsFrame
	if err := conn.ReadJSON(&hello); err != nil {
		t.Fatalf("read hello: %v", err)
	}
	if hello.Type != "hello" || hello.OrderRev == 0 || hello.UIPrefsRev == 0 || hello.DraftsRev == 0 || hello.AccountEpoch != 5 {
		t.Fatalf("expected hello frame with non-zero watermarks (accountEpoch=5), got %+v", hello)
	}
}

func TestProxy_WSDeviceTrackingDisconnectDeviceAndAll(t *testing.T) {
	p := &Proxy{wsConns: map[*websocket.Conn]struct{}{}}
	p.SetDeviceIDResolver(func(r *http.Request) string {
		return r.URL.Query().Get("dev")
	})
	gw := httptest.NewServer(http.HandlerFunc(p.HandleEvents))
	defer gw.Close()

	dial := func(dev string) *websocket.Conn {
		c, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(gw.URL, "http")+"?dev="+dev, nil)
		if err != nil {
			t.Fatalf("dial %s: %v", dev, err)
		}
		_ = c.SetReadDeadline(time.Now().Add(2 * time.Second))
		var hello eventsFrame
		if err := c.ReadJSON(&hello); err != nil {
			t.Fatalf("hello %s: %v", dev, err)
		}
		return c
	}

	connA := dial("dev-a")
	defer connA.Close()
	connB := dial("dev-b")
	defer connB.Close()

	// DisconnectDevice("dev-a") closes connA while leaving connB intact.
	p.DisconnectDevice("dev-a")
	_ = connA.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, _, err := connA.ReadMessage(); err == nil {
		t.Fatal("expected dev-a WS connection to be closed after DisconnectDevice")
	}

	// connB must still receive events before DisconnectAllWS.
	p.events.NotifyConversationOrderChanged()
	_ = connB.SetReadDeadline(time.Now().Add(2 * time.Second))
	var frameB eventsFrame
	if err := connB.ReadJSON(&frameB); err != nil || frameB.Type != "conversation_order_changed" {
		t.Fatalf("expected dev-b to remain open and receive event, got frame=%+v err=%v", frameB, err)
	}

	p.DisconnectAllWS()
	_ = connB.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, _, err := connB.ReadMessage(); err == nil {
		t.Fatal("expected dev-b WS connection to close after DisconnectAllWS")
	}
}

func TestGatewayStatusSummary_WaitingSubagentDismissedErrorAndBtwExclusion(t *testing.T) {
	testutil.TempHome(t)
	t.Setenv("MULTIGRAVITY_DATA_DIR", t.TempDir())
	insp := inspector.NewInspector(10 * time.Second)
	p := NewProxy(insp)
	p.mu.Lock()
	p.activePort = 12346
	p.activeToken = "tok"
	p.mu.Unlock()

	MarkAttentionDismissed("c-err-dismissed", "error", 5)
	defer ClearAttentionDismissed("c-err-dismissed", "all")

	raw := []byte(`{
		"trajectorySummaries": {
			"c-parent": {"status":"CASCADE_RUN_STATUS_IDLE","stepCount":4,"summary":"Parent"},
			"c-sub-wait": {"status":"CASCADE_RUN_STATUS_IDLE","stepCount":2,"trajectoryMetadata":{"parentConversationId":"c-parent"},"waitingSteps":[{"stepIndex":1}]},
			"c-err-dismissed": {"status":"CASCADE_RUN_STATUS_ERROR","stepCount":5,"summary":"Dismissed Err"},
			"c-btw-side": {"status":"CASCADE_RUN_STATUS_RUNNING","stepCount":1,"summary":"Side Q","trajectoryType":"CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION"}
		}
	}`)
	p.allTrajectories.mu.Lock()
	p.allTrajectories.port = 12346
	p.allTrajectories.token = "tok"
	p.allTrajectories.body = raw
	p.allTrajectories.fetchedAt = time.Now()
	p.allTrajectories.mu.Unlock()

	sum := p.computeGatewaySummary(context.Background(), false)
	if sum == nil {
		t.Fatal("expected non-nil GatewaySummary")
	}
	if sum.TotalActive != 2 {
		t.Fatalf("expected TotalActive=2 (excluding subagent and /btw), got %d", sum.TotalActive)
	}
	if sum.ActionCount != 1 {
		t.Fatalf("expected ActionCount=1 from waiting subagent propagation, got %d", sum.ActionCount)
	}
	if sum.ErrorCount != 0 {
		t.Fatalf("expected ErrorCount=0 because c-err-dismissed was dismissed, got %d", sum.ErrorCount)
	}
}

func TestNewProxyHelloEmitsCurrentAccountEpochBeforeAnySwitch(t *testing.T) {
	testutil.TempHome(t)
	t.Setenv("MULTIGRAVITY_DATA_DIR", t.TempDir())
	insp := inspector.NewInspector(10 * time.Second)
	p := NewProxy(insp)

	wantBase := cockpit.CurrentAccountEpoch()
	gw := httptest.NewServer(http.HandlerFunc(p.HandleEvents))
	defer gw.Close()

	readHello := func() eventsFrame {
		t.Helper()
		conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(gw.URL, "http"), nil)
		if err != nil {
			t.Fatalf("dial hello: %v", err)
		}
		defer conn.Close()
		_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
		var hello eventsFrame
		if err := conn.ReadJSON(&hello); err != nil {
			t.Fatalf("read hello: %v", err)
		}
		return hello
	}

	first := readHello()
	if first.Type != "hello" || first.AccountEpoch != wantBase {
		t.Fatalf("expected initial hello accountEpoch=%d before any switch, got %+v", wantBase, first)
	}

	bumped := cockpit.BumpAccountEpoch()
	second := readHello()
	if second.Type != "hello" || second.AccountEpoch != bumped {
		t.Fatalf("expected hello accountEpoch=%d after BumpAccountEpoch, got %+v", bumped, second)
	}
}
