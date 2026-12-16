package notifier

import (
	"bytes"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/proxy"

	"github.com/gorilla/websocket"
)

func TestWatcherVoiceTaskReportFallbackOnCompletion(t *testing.T) {
	restore := proxy.SetVoiceTaskReportObserveWindowForTest(30*time.Millisecond, 10*time.Millisecond)
	defer restore()

	var mu sync.Mutex
	curStatus := "CASCADE_RUN_STATUS_IDLE"
	curSteps := 1

	upgrader := websocket.Upgrader{CheckOrigin: func(r *http.Request) bool { return true }}
	upstreamVoiceReady := make(chan struct{})
	var voiceReadyOnce sync.Once

	mockUpstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/voice/ws" {
			conn, err := upgrader.Upgrade(w, r, http.Header{"Sec-WebSocket-Protocol": []string{"jetski-voice-proto"}})
			if err != nil {
				return
			}
			defer conn.Close()
			voiceReadyOnce.Do(func() { close(upstreamVoiceReady) })
			for {
				if _, _, err := conn.ReadMessage(); err != nil {
					return
				}
			}
		}

		w.Header().Set("Content-Type", "application/json")
		mu.Lock()
		st := curStatus
		steps := curSteps
		mu.Unlock()

		if strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories") {
			_, _ = w.Write([]byte(`{
				"trajectorySummaries": {
					"cas_voice_1": {
						"summary": "Build Production APK",
						"status": "` + st + `",
						"stepCount": ` + jsonNumber(steps) + `,
						"lastModifiedTime": "2026-12-16T06:00:00Z"
					}
				}
			}`))
			return
		}
		if strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory") {
			_, _ = w.Write([]byte(`{
				"status": "` + st + `",
				"trajectory": {
					"trajectoryId": "cas_voice_1",
					"cascadeId": "cas_voice_1",
					"steps": [
						{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE"},
						{"type": "CORTEX_STEP_TYPE_PLANNER_RESPONSE", "status": "CORTEX_STEP_STATUS_DONE", "plannerResponse": {"response": "APK 编译已完成，全部单测通过。"}}
					]
				}
			}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer mockUpstream.Close()

	port := mockUpstream.Listener.Addr().(*net.TCPAddr).Port
	p := proxy.NewProxy(inspector.NewInspector(10 * time.Second))
	p.SetTestUpstream(port, "test-token")

	// Even with push alerts disabled, active voice call must still receive fallback completion report.
	notif := NewNotifier(config.NotificationConfig{Enabled: false})
	watcher := NewWatcher(p, notif)

	// Open a live /voice/ws session bound to cas_voice_1.
	gw := httptest.NewServer(http.HandlerFunc(p.HandleVoiceWebSocket))
	defer gw.Close()
	wsURL := "ws" + strings.TrimPrefix(gw.URL, "http") + "/voice/ws?conversation_id=cas_voice_1&sample_rate=16000"
	clientConn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial voice ws: %v", err)
	}
	defer clientConn.Close()
	<-upstreamVoiceReady
	for deadline := time.Now().Add(time.Second); !proxy.IsVoiceCallActive("cas_voice_1") && time.Now().Before(deadline); {
		time.Sleep(5 * time.Millisecond)
	}

	// 1. Initial sync (IDLE)
	watcher.scanOnce()

	// 2. Transition to RUNNING
	mu.Lock()
	curStatus = "CASCADE_RUN_STATUS_RUNNING"
	curSteps = 2
	mu.Unlock()
	watcher.scanOnce()

	// Wait for trajectory cache (250ms TTL) to expire before transitioning to COMPLETED.
	time.Sleep(300 * time.Millisecond)

	// 3. Transition to COMPLETED -> triggers fallback VoiceTaskReport (field 15, tag 0x7A)
	mu.Lock()
	curStatus = "CASCADE_RUN_STATUS_COMPLETED"
	curSteps = 4
	mu.Unlock()
	watcher.scanOnce()

	_ = clientConn.SetReadDeadline(time.Now().Add(2 * time.Second))
	mt, frame, err := clientConn.ReadMessage()
	if err != nil {
		t.Fatalf("expected fallback VoiceTaskReport frame on completion, got err: %v", err)
	}
	if mt != websocket.BinaryMessage || len(frame) == 0 || frame[0] != 0x7A {
		t.Fatalf("expected binary VoiceTaskReport (0x7A), got mt=%d frame=%x", mt, frame)
	}
	if !bytes.Contains(frame, []byte("completed")) || !bytes.Contains(frame, []byte("Build Production APK")) {
		t.Fatalf("expected completed event and title in frame, got %q", string(frame))
	}
}
