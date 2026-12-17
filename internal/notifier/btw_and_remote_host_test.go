package notifier

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/proxy"
)

func TestWatcherNotifiesBtwSideQuestionAskQuestionAndCompletion(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	var (
		mu          sync.Mutex
		sideStatus  = "CASCADE_RUN_STATUS_IDLE"
		sideSteps   = 2
		sideWaiting = false
		sideAskStep = false
		sideModTime = "2026-12-17T08:00:00Z"
	)

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		mu.Lock()
		st, steps, waitFlag, askStep, modStr := sideStatus, sideSteps, sideWaiting, sideAskStep, sideModTime
		mu.Unlock()

		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			waitingJSON := ""
			if waitFlag {
				waitingJSON = `,"waitingSteps":[{"stepIndex":2}]`
			}
			_, _ = w.Write([]byte(`{"trajectorySummaries":{
				"main-parent":{"summary":"Main Task","status":"CASCADE_RUN_STATUS_IDLE","stepCount":4,"lastModifiedTime":"2026-12-17T07:59:00Z"},
				"btw-side-1":{"summary":"测试你的问题","status":"` + st + `","stepCount":` + strconv.Itoa(steps) + `,"lastModifiedTime":"` + modStr + `","trajectoryType":"CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION"` + waitingJSON + `}
			}}`))
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
			var req struct {
				CascadeID string `json:"cascadeId"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			if req.CascadeID != "btw-side-1" {
				_, _ = w.Write([]byte(`{"status":"CASCADE_RUN_STATUS_IDLE","trajectory":{"cascadeId":"` + req.CascadeID + `","steps":[]}}`))
				return
			}
			if askStep {
				_, _ = w.Write([]byte(`{"status":"CASCADE_RUN_STATUS_WAITING_FOR_USER","trajectory":{"cascadeId":"btw-side-1","trajectoryType":"CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION","steps":[
					{"type":"CORTEX_STEP_TYPE_USER_INPUT","status":"CORTEX_STEP_STATUS_DONE","userInput":{"items":[{"text":"帮我看一下"}]}},
					{"type":"CORTEX_STEP_TYPE_ASK_QUESTION","status":"CORTEX_STEP_STATUS_WAITING","askQuestion":{"questions":[{"id":"q1","question":"要改哪个文件？","options":[{"id":"o1","text":"A"}]}]},"requestedInteraction":{"askQuestion":{"questions":[{"id":"q1","question":"要改哪个文件？","options":[{"id":"o1","text":"A"}]}]}}}
				]}}`))
				return
			}
			_, _ = w.Write([]byte(`{"status":"` + st + `","trajectory":{"cascadeId":"btw-side-1","trajectoryType":"CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION","steps":[
				{"type":"CORTEX_STEP_TYPE_USER_INPUT","status":"CORTEX_STEP_STATUS_DONE","userInput":{"items":[{"text":"帮我看一下"}]}},
				{"type":"CORTEX_STEP_TYPE_PLANNER_RESPONSE","status":"CORTEX_STEP_STATUS_DONE","plannerResponse":{"response":"已经看完了，结论如下。"}},
				{"type":"CORTEX_STEP_TYPE_USER_INPUT","status":"CORTEX_STEP_STATUS_DONE","userInput":{"items":[{"text":"再确认下"}]}},
				{"type":"CORTEX_STEP_TYPE_PLANNER_RESPONSE","status":"CORTEX_STEP_STATUS_DONE","plannerResponse":{"response":"确认完毕。"}}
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
	notif.SetGatewayIdentity("gw-local-1", "Mac-mini")
	w := NewWatcher(p, notif)

	// 1. Initial baseline sync: historical idle /btw must NOT spam.
	w.scanOnce()
	time.Sleep(50 * time.Millisecond)
	if got := len(sender.snapshot()); got != 0 {
		t.Fatalf("expected 0 notifications on initial baseline sync, got %d", got)
	}

	// 2. /btw jumps directly to WAITING_FOR_USER with ask_question (even without an observed RUNNING tick).
	mu.Lock()
	sideStatus = "CASCADE_RUN_STATUS_WAITING_FOR_USER"
	sideSteps = 3
	sideWaiting = true
	sideAskStep = true
	sideModTime = "2026-12-17T08:05:00Z"
	mu.Unlock()

	w.scanOnce()
	deadline := time.Now().Add(2 * time.Second)
	for len(sender.snapshot()) < 1 && time.Now().Before(deadline) {
		time.Sleep(15 * time.Millisecond)
	}
	sent := sender.snapshot()
	if len(sent) < 1 {
		t.Fatalf("expected ask_question action notification for /btw side question, got 0")
	}
	if sent[0].CascadeID != "btw-side-1" || !strings.Contains(strings.ToLower(sent[0].Category), "action") {
		t.Fatalf("unexpected first /btw notification: %+v", sent[0])
	}

	// 3. User answers and /btw runs -> finishes -> must fire completion notification.
	mu.Lock()
	sideStatus = "CASCADE_RUN_STATUS_RUNNING"
	sideSteps = 3
	sideWaiting = false
	sideAskStep = false
	mu.Unlock()
	proxy.ClearTrajectoryCache("btw-side-1")
	w.scanOnce()

	mu.Lock()
	sideStatus = "CASCADE_RUN_STATUS_IDLE"
	sideSteps = 4
	sideModTime = "2026-12-17T08:06:00Z"
	mu.Unlock()
	proxy.ClearTrajectoryCache("btw-side-1")
	w.scanOnce()

	deadline = time.Now().Add(2 * time.Second)
	for {
		var hasComplete bool
		for _, msg := range sender.snapshot() {
			if msg.CascadeID == "btw-side-1" && !msg.Silent && strings.Contains(strings.ToLower(msg.Category), "complete") {
				hasComplete = true
				break
			}
		}
		if hasComplete {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("expected completion notification for /btw side question, got %+v", sender.snapshot())
		}
		time.Sleep(15 * time.Millisecond)
	}
}

func TestNotifierOverridesGatewayNameWithRemoteControlHostWhilePreservingGatewayID(t *testing.T) {
	sender := &recordingSender{}
	notif := NewNotifierWithSender(config.NotificationConfig{Enabled: true}, sender)
	notif.SetGatewayIdentity("gw-mac-mini", "Mac-mini")
	notif.SetRemoteHostResolver(func(cascadeID string) string {
		if strings.HasPrefix(cascadeID, "rc~gb-42~") {
			return "Googlebook"
		}
		return ""
	})

	rcCID := "rc~gb-42~550e8400-e29b-41d4-a716-446655440000"
	if err := notif.NotifyCompleted(rcCID, "Googlebook Task", 5); err != nil {
		t.Fatalf("NotifyCompleted failed: %v", err)
	}
	sent := sender.snapshot()
	if len(sent) != 1 {
		t.Fatalf("expected 1 push payload, got %d", len(sent))
	}
	if sent[0].GatewayID != "gw-mac-mini" {
		t.Fatalf("expected relaying GatewayID=gw-mac-mini preserved for deep-link routing, got %q", sent[0].GatewayID)
	}
	if sent[0].GatewayName != "Googlebook" || sent[0].RemoteHost != "Googlebook" {
		t.Fatalf("expected GatewayName & RemoteHost=Googlebook, got GatewayName=%q RemoteHost=%q",
			sent[0].GatewayName, sent[0].RemoteHost)
	}
}

func TestWatcherNotifiesRemoteControlBtwSideQuestionWithPeerHostLabel(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("MGY_INCLUDE_REMOTE_CONTROL", "1")

	const rcSideID = "rc~gb-42~btw-rc-1"

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			// Upstream GetAllCascadeTrajectories omits remote /btw side questions (only parent is listed).
			_, _ = w.Write([]byte(`{"trajectorySummaries":{
				"rc~gb-42~parent-1":{"summary":"EmbodiedAI Training","status":"CASCADE_RUN_STATUS_IDLE","stepCount":10,"lastModifiedTime":"2026-12-17T08:10:00Z"}
			}}`))
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
			var req struct {
				CascadeID string `json:"cascadeId"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			if req.CascadeID == rcSideID {
				_, _ = w.Write([]byte(`{"status":"CASCADE_RUN_STATUS_WAITING_FOR_USER","trajectory":{"cascadeId":"` + rcSideID + `","trajectoryType":"CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION","steps":[
					{"type":"CORTEX_STEP_TYPE_USER_INPUT","status":"CORTEX_STEP_STATUS_DONE","userInput":{"items":[{"text":"帮我确认 GPU 显存"}]}},
					{"type":"CORTEX_STEP_TYPE_ASK_QUESTION","status":"CORTEX_STEP_STATUS_WAITING","askQuestion":{"questions":[{"id":"q1","question":"要切到哪张卡？","options":[{"id":"o1","text":"GPU 0"}]}]},"requestedInteraction":{"askQuestion":{"questions":[{"id":"q1","question":"要切到哪张卡？","options":[{"id":"o1","text":"GPU 0"}]}]}}}
				]}}`))
				return
			}
			_, _ = w.Write([]byte(`{"status":"CASCADE_RUN_STATUS_IDLE","trajectory":{"cascadeId":"` + req.CascadeID + `","steps":[]}}`))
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
	notif.SetGatewayIdentity("gw-mac-mini", "Mac-mini")
	w := NewWatcher(p, notif)
	notif.SetRemoteHostResolver(func(cascadeID string) string {
		if strings.HasPrefix(cascadeID, "rc~gb-42~") {
			return "Googlebook"
		}
		return ""
	})

	// 1. Initial baseline sync before /btw exists.
	w.scanOnce()
	time.Sleep(50 * time.Millisecond)
	if got := len(sender.snapshot()); got != 0 {
		t.Fatalf("expected 0 notifications on initial baseline sync, got %d", got)
	}

	// 2. Parent stream discovers new remote /btw side question -> NoteActiveSideQuestion.
	p.NoteActiveSideQuestion(rcSideID)
	w.scanOnce()

	deadline := time.Now().Add(2 * time.Second)
	for len(sender.snapshot()) < 1 && time.Now().Before(deadline) {
		time.Sleep(15 * time.Millisecond)
	}
	sent := sender.snapshot()
	if len(sent) < 1 {
		t.Fatalf("expected action notification for remote /btw side question, got 0")
	}
	if sent[0].CascadeID != rcSideID {
		t.Fatalf("expected CascadeID=%q, got %q", rcSideID, sent[0].CascadeID)
	}
	if !strings.Contains(strings.ToLower(sent[0].Category), "action") {
		t.Fatalf("expected action category, got %+v", sent[0])
	}
	if sent[0].GatewayName != "Googlebook" || sent[0].RemoteHost != "Googlebook" || sent[0].GatewayID != "gw-mac-mini" {
		t.Fatalf("expected RemoteHost/GatewayName=Googlebook with GatewayID=gw-mac-mini, got %+v", sent[0])
	}
}
