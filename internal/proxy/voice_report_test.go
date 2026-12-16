package proxy

import (
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"antigravity-mobile/internal/inspector"

	"github.com/gorilla/websocket"
)

func TestEncodeDecodeVoiceTaskReportFrame(t *testing.T) {
	in := VoiceTaskReportEvent{
		CascadeID: "cid-report-1",
		EventType: "completed",
		Title:     "Fix Voice Background Keep-Alive",
		Summary:   "已完成语音后台保活与混音压低。",
		StepCount: 12,
	}
	frame := encodeVoiceTaskReportFrame(in)
	if len(frame) < 4 || frame[0] != 0x7A {
		t.Fatalf("expected outer tag 0x7A (field 15, wireType 2), got %x", frame)
	}

	got, ok := decodeVoiceTaskReportFrame(frame)
	if !ok {
		t.Fatalf("decodeVoiceTaskReportFrame returned ok=false")
	}
	if got.CascadeID != in.CascadeID || got.EventType != in.EventType || got.Title != in.Title || got.Summary != in.Summary || got.StepCount != in.StepCount {
		t.Fatalf("round-trip mismatch: got=%+v want=%+v", got, in)
	}

	// Verify legacy/existing frame inspector ignores field 15 cleanly.
	cid, hasActivity, hasAudio := inspectVoiceServerFrameEx(frame)
	if cid != "" || hasActivity || hasAudio {
		t.Fatalf("expected inspector to ignore field 15, got cid=%q activity=%v audio=%v", cid, hasActivity, hasAudio)
	}
}

func TestSanitizeVoiceSpokenSummary(t *testing.T) {
	raw := "### 总结\n**重构已完成**，详见 [文档](https://example.com/doc) 和 https://foo.bar/baz 。\n```go\nfmt.Println(\"hello\")\n```\n下一步可验证。"
	got := SanitizeVoiceSpokenSummary(raw, 40)
	if strings.Contains(got, "```") || strings.Contains(got, "https://") || strings.Contains(got, "**") || strings.Contains(got, "###") {
		t.Fatalf("unexpected markdown/url residue in sanitized summary: %q", got)
	}
	if !strings.Contains(got, "重构已完成") || !strings.Contains(got, "文档") {
		t.Fatalf("expected readable content preserved, got: %q", got)
	}
}

func TestVoiceTaskReportFallback_DeliversWhenUpstreamSilent(t *testing.T) {
	prevWin := voiceTaskReportObserveWindow
	prevGrace := voiceTaskReportRecentAudioGrace
	voiceTaskReportObserveWindow = 40 * time.Millisecond
	voiceTaskReportRecentAudioGrace = 20 * time.Millisecond
	defer func() {
		voiceTaskReportObserveWindow = prevWin
		voiceTaskReportRecentAudioGrace = prevGrace
	}()

	upgrader := websocket.Upgrader{CheckOrigin: func(r *http.Request) bool { return true }}
	upstreamReady := make(chan struct{})
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, http.Header{"Sec-WebSocket-Protocol": []string{"jetski-voice-proto"}})
		if err != nil {
			return
		}
		defer conn.Close()
		close(upstreamReady)
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	}))
	defer upstream.Close()

	p := NewProxy(inspector.NewInspector(5 * time.Second))
	p.updateUpstream(inspector.InstanceInfo{
		Port:      upstream.Listener.Addr().(*net.TCPAddr).Port,
		CSRFToken: "voice-tok",
		IsHealthy: true,
	})

	gw := httptest.NewServer(http.HandlerFunc(p.HandleVoiceWebSocket))
	defer gw.Close()

	const cid = "cid-silent-fallback"
	wsURL := "ws" + strings.TrimPrefix(gw.URL, "http") + "/voice/ws?conversation_id=" + cid + "&sample_rate=16000"
	clientConn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial voice ws: %v", err)
	}
	defer clientConn.Close()

	<-upstreamReady
	// Wait briefly for proxy session registration.
	deadline := time.Now().Add(time.Second)
	for !IsVoiceCallActive(cid) && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}

	ev := VoiceTaskReportEvent{
		CascadeID: cid,
		EventType: "completed",
		Title:     "Build Release",
		Summary:   "全部测试已通过。",
		StepCount: 9,
		DedupKey:  "completed:9",
	}
	p.NotifyVoiceTaskEvent(ev)
	// Duplicate call with same DedupKey must not send a second frame.
	p.NotifyVoiceTaskEvent(ev)

	_ = clientConn.SetReadDeadline(time.Now().Add(2 * time.Second))
	mt, data, err := clientConn.ReadMessage()
	if err != nil {
		t.Fatalf("expected fallback VoiceTaskReport frame, got read error: %v", err)
	}
	if mt != websocket.BinaryMessage {
		t.Fatalf("expected binary message, got %d", mt)
	}
	got, ok := decodeVoiceTaskReportFrame(data)
	if !ok {
		t.Fatalf("failed to decode VoiceTaskReport frame: %x", data)
	}
	if got.EventType != "completed" || got.StepCount != 9 || got.CascadeID != cid {
		t.Fatalf("unexpected VoiceTaskReport payload: %+v", got)
	}

	// Ensure no duplicate second frame arrives.
	_ = clientConn.SetReadDeadline(time.Now().Add(120 * time.Millisecond))
	if _, extra, err := clientConn.ReadMessage(); err == nil {
		t.Fatalf("unexpected duplicate frame received: %x", extra)
	}
}

func TestVoiceTaskReportFallback_SuppressedWhenUpstreamSpeaks(t *testing.T) {
	prevWin := voiceTaskReportObserveWindow
	prevGrace := voiceTaskReportRecentAudioGrace
	voiceTaskReportObserveWindow = 90 * time.Millisecond
	voiceTaskReportRecentAudioGrace = 50 * time.Millisecond
	defer func() {
		voiceTaskReportObserveWindow = prevWin
		voiceTaskReportRecentAudioGrace = prevGrace
	}()

	upgrader := websocket.Upgrader{CheckOrigin: func(r *http.Request) bool { return true }}
	sendAudioCh := make(chan struct{})
	upstreamReady := make(chan struct{})
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, http.Header{"Sec-WebSocket-Protocol": []string{"jetski-voice-proto"}})
		if err != nil {
			return
		}
		defer conn.Close()
		close(upstreamReady)
		go func() {
			<-sendAudioCh
			// VoiceServerMessage: field 1 (voice_audio), 4 bytes PCM
			audioFrame := []byte{0x0A, 0x04, 0x01, 0x02, 0x03, 0x04}
			_ = conn.WriteMessage(websocket.BinaryMessage, audioFrame)
		}()
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	}))
	defer upstream.Close()

	p := NewProxy(inspector.NewInspector(5 * time.Second))
	p.updateUpstream(inspector.InstanceInfo{
		Port:      upstream.Listener.Addr().(*net.TCPAddr).Port,
		CSRFToken: "voice-tok",
		IsHealthy: true,
	})

	gw := httptest.NewServer(http.HandlerFunc(p.HandleVoiceWebSocket))
	defer gw.Close()

	const cid = "cid-upstream-speaks"
	wsURL := "ws" + strings.TrimPrefix(gw.URL, "http") + "/voice/ws?conversation_id=" + cid + "&sample_rate=16000"
	clientConn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial voice ws: %v", err)
	}
	defer clientConn.Close()

	<-upstreamReady
	deadline := time.Now().Add(time.Second)
	for !IsVoiceCallActive(cid) && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}

	// Trigger task completion, then upstream starts sending voice_audio within the observation window.
	p.NotifyVoiceTaskEvent(VoiceTaskReportEvent{
		CascadeID: cid,
		EventType: "completed",
		Title:     "Upstream Speaks",
		StepCount: 5,
		DedupKey:  "completed:5",
	})
	time.Sleep(15 * time.Millisecond)
	close(sendAudioCh)

	// First frame should be upstream's voice_audio (field 1), NOT field 15.
	_ = clientConn.SetReadDeadline(time.Now().Add(time.Second))
	_, data, err := clientConn.ReadMessage()
	if err != nil {
		t.Fatalf("read upstream audio frame: %v", err)
	}
	if _, isReport := decodeVoiceTaskReportFrame(data); isReport {
		t.Fatalf("expected upstream voice_audio frame, got fallback report")
	}

	// Wait past observation window and verify no fallback report frame is sent.
	_ = clientConn.SetReadDeadline(time.Now().Add(180 * time.Millisecond))
	if _, extra, err := clientConn.ReadMessage(); err == nil {
		if _, isReport := decodeVoiceTaskReportFrame(extra); isReport {
			t.Fatalf("expected fallback report suppressed when upstream spoke, but received one")
		}
	}
}

func TestVoiceTaskReportFallback_RebindAndConcurrentWrites(t *testing.T) {
	prevWin := voiceTaskReportObserveWindow
	prevGrace := voiceTaskReportRecentAudioGrace
	voiceTaskReportObserveWindow = 25 * time.Millisecond
	voiceTaskReportRecentAudioGrace = 10 * time.Millisecond
	defer func() {
		voiceTaskReportObserveWindow = prevWin
		voiceTaskReportRecentAudioGrace = prevGrace
	}()

	upgrader := websocket.Upgrader{CheckOrigin: func(r *http.Request) bool { return true }}
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, http.Header{"Sec-WebSocket-Protocol": []string{"jetski-voice-proto"}})
		if err != nil {
			return
		}
		defer conn.Close()
		// Send SessionStatus (field 2 -> field 6 cascade_id="cid-rebound")
		cidBytes := []byte("cid-rebound")
		statusSub := append([]byte{0x08, 0x02, 0x32, byte(len(cidBytes))}, cidBytes...)
		statusFrame := append([]byte{0x12, byte(len(statusSub))}, statusSub...)
		_ = conn.WriteMessage(websocket.BinaryMessage, statusFrame)
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	}))
	defer upstream.Close()

	p := NewProxy(inspector.NewInspector(5 * time.Second))
	p.updateUpstream(inspector.InstanceInfo{
		Port:      upstream.Listener.Addr().(*net.TCPAddr).Port,
		CSRFToken: "voice-tok",
		IsHealthy: true,
	})

	gw := httptest.NewServer(http.HandlerFunc(p.HandleVoiceWebSocket))
	defer gw.Close()

	// Connect without initial conversation_id; upstream binds it to "cid-rebound".
	wsURL := "ws" + strings.TrimPrefix(gw.URL, "http") + "/voice/ws?sample_rate=16000"
	clientConn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial voice ws: %v", err)
	}
	defer clientConn.Close()

	// Read initial SessionStatus frame.
	_ = clientConn.SetReadDeadline(time.Now().Add(time.Second))
	if _, _, err := clientConn.ReadMessage(); err != nil {
		t.Fatalf("read status frame: %v", err)
	}

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		p.NotifyVoiceTaskEvent(VoiceTaskReportEvent{
			CascadeID: "cid-rebound",
			EventType: "action",
			Title:     "Deploy",
			Summary:   "run git push",
			StepCount: 4,
			DedupKey:  "pi:4:run_command",
		})
	}()
	wg.Wait()

	_ = clientConn.SetReadDeadline(time.Now().Add(time.Second))
	_, data, err := clientConn.ReadMessage()
	if err != nil {
		t.Fatalf("expected rebound fallback report: %v", err)
	}
	got, ok := decodeVoiceTaskReportFrame(data)
	if !ok || got.EventType != "action" || got.CascadeID != "cid-rebound" || got.Summary != "run git push" {
		t.Fatalf("unexpected rebound report: ok=%v got=%+v", ok, got)
	}
}
