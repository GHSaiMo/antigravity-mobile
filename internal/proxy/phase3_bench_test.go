package proxy

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/cockpit"
	"antigravity-mobile/internal/testutil"
	"github.com/gorilla/websocket"
)

// --- #9.11: Context cancellation & HTTP keep-alive connection reuse on non-200 errors ---

func TestPhase3ContextCancellationAbortsUpstreamRPCs(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real-time context cancellation timing test in short mode")
	}
	testutil.TempHome(t)

	stopSrv := make(chan struct{})
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Hold the response open until the client cancels the request context or test finishes.
		select {
		case <-r.Context().Done():
		case <-stopSrv:
		case <-time.After(5 * time.Second):
		}
	}))
	defer func() {
		close(stopSrv)
		srv.Close()
	}()

	_, portStr, _ := net.SplitHostPort(srv.Listener.Addr().String())
	port, _ := strconv.Atoi(portStr)

	p := &Proxy{
		shortClient:  srv.Client(),
		mediumClient: srv.Client(),
		longClient:   srv.Client(),
		activePort:   port,
		activeToken:  "tok",
	}
	t.Cleanup(p.Shutdown)

	assertAbortsFast := func(name string, fn func(ctx context.Context)) {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 35*time.Millisecond)
		defer cancel()
		start := time.Now()
		fn(ctx)
		if elapsed := time.Since(start); elapsed > 500*time.Millisecond {
			t.Fatalf("%s did not respect context cancellation (took %v)", name, elapsed)
		}
	}

	assertAbortsFast("GetActiveUserStatusContext", func(ctx context.Context) {
		_, _, err := p.GetActiveUserStatusContext(ctx)
		if err == nil {
			t.Errorf("expected context cancellation error")
		}
	})
	assertAbortsFast("LoadTrajectoryContext", func(ctx context.Context) {
		if err := p.LoadTrajectoryContext(ctx, "cid-cancel-1", port, "tok"); err == nil {
			t.Errorf("expected context cancellation error")
		}
	})
	assertAbortsFast("CancelCascadeStepContext", func(ctx context.Context) {
		if err := p.CancelCascadeStepContext(ctx, "cid-cancel-1", 2, port, "tok"); err == nil {
			t.Errorf("expected context cancellation error")
		}
	})
	assertAbortsFast("GetRevertPreviewContext", func(ctx context.Context) {
		if _, err := p.GetRevertPreviewContext(ctx, "cid-cancel-1", 1, nil, port, "tok"); err == nil {
			t.Errorf("expected context cancellation error")
		}
	})
	assertAbortsFast("ExecuteRevertContext", func(ctx context.Context) {
		if _, err := p.ExecuteRevertContext(ctx, "cid-cancel-1", 1, nil, true, port, "tok"); err == nil {
			t.Errorf("expected context cancellation error")
		}
	})
	assertAbortsFast("callForceStopCascadeTree", func(ctx context.Context) {
		if _, err := p.callForceStopCascadeTree(ctx, "cid-cancel-sub", port, "tok"); err == nil {
			t.Errorf("expected context cancellation error")
		}
	})
	assertAbortsFast("sendCascadeTextMessage", func(ctx context.Context) {
		if err := p.sendCascadeTextMessage(ctx, "cid-cancel-1", "hello"); err == nil {
			t.Errorf("expected context cancellation error")
		}
	})
	assertAbortsFast("fetchUpstreamGeneratorMetadataContext", func(ctx context.Context) {
		if got := p.fetchUpstreamGeneratorMetadataContext(ctx, "cid-cancel-meta", port, "tok"); got != nil {
			t.Errorf("expected nil ContextMeter on cancelled ctx, got %+v", got)
		}
	})
}

func TestPhase3Non200DrainsBodyForKeepAliveReuse(t *testing.T) {
	testutil.TempHome(t)

	errPayload := []byte(`{"code":"internal","message":"` + strings.Repeat("upstream busy ", 40) + `"}`)
	var mu sync.Mutex
	seenAddrs := make(map[string]int)

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seenAddrs[r.RemoteAddr]++
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Length", strconv.Itoa(len(errPayload)))
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write(errPayload)
	}))
	defer srv.Close()

	_, portStr, _ := net.SplitHostPort(srv.Listener.Addr().String())
	port, _ := strconv.Atoi(portStr)

	// Force HTTP/1.1 keep-alive transport so undrained bodies would immediately close & re-dial TCP sockets.
	tr := &http.Transport{
		TLSClientConfig:     &tls.Config{InsecureSkipVerify: true},
		MaxIdleConnsPerHost: 4,
		ForceAttemptHTTP2:   false,
	}
	defer tr.CloseIdleConnections()
	client := &http.Client{Transport: tr, Timeout: 3 * time.Second}

	p := &Proxy{
		shortClient:  client,
		mediumClient: client,
		longClient:   client,
		streamClient: client,
		activePort:   port,
		activeToken:  "tok",
	}
	t.Cleanup(p.Shutdown)

	// Exercise all drained non-200 paths sequentially on the same pooled connection.
	for i := 0; i < 2; i++ {
		_, _ = p.fetchAllTrajectoriesUpstream(context.Background(), port, "tok")
		_, _ = p.fetchUpstreamModels(context.Background(), port, "tok")
		_, _ = p.fetchOrchestratorRoles(context.Background(), port, "tok")
		_, _, _ = p.GetActiveUserStatusContext(context.Background())
		_ = p.fetchUpstreamGeneratorMetadataContext(context.Background(), "cid-drain-meta", port, "tok")
		_ = p.probeRemoteBackendSupported(context.Background(), port, "tok", "cloud")
		_ = p.sendCascadeTextMessage(context.Background(), "cid-drain-msg", "hi")
	}

	mu.Lock()
	uniqueConns := len(seenAddrs)
	totalReqs := 0
	for _, c := range seenAddrs {
		totalReqs += c
	}
	mu.Unlock()

	if totalReqs < 12 {
		t.Fatalf("expected >=12 upstream requests, got %d", totalReqs)
	}
	if uniqueConns != 1 {
		t.Fatalf("expected all %d non-200 error responses to reuse 1 keep-alive TCP connection (drained body), but saw %d distinct connections: %v",
			totalReqs, uniqueConns, seenAddrs)
	}
}

// --- #9.13: Zero-parse browser frames & HandleWSProxy write deadline coordination ---

func TestPhase3BrowserFrameZeroParseSpliceAndFallbacks(t *testing.T) {
	testutil.TempHome(t)

	// 1. Large 1 MiB base64 payload + nested "ok":false + URL with \u0026 must take zero-parse fast path.
	bigB64 := strings.Repeat("QUJDREVGR0hJSktMTU5PUFFSU1RVVldYWVo0NTY3ODkw", 24000) // ~1 MiB
	largeBody := []byte(`{"imageBase64":"` + bigB64 + `","width":960,"height":1440,"url":"https://example.com/?a=1\u0026b=2","meta":{"ok":false,"note":"nested \"ok\" text"}}`)

	prefix, inner, suffix, fallback := spliceJSONObjectOKTrue(largeBody)
	if fallback != nil {
		t.Fatalf("expected zero-parse fast path (fallback==nil) for large frame with nested ok, got fallback len=%d", len(fallback))
	}
	var outBuf bytes.Buffer
	outBuf.Write(prefix)
	outBuf.Write(inner)
	outBuf.Write(suffix)

	var decoded struct {
		OK          bool   `json:"ok"`
		ImageBase64 string `json:"imageBase64"`
		Width       int    `json:"width"`
		Meta        struct {
			OK bool `json:"ok"`
		} `json:"meta"`
	}
	if err := json.Unmarshal(outBuf.Bytes(), &decoded); err != nil {
		t.Fatalf("spliced output is invalid JSON: %v", err)
	}
	if !decoded.OK || decoded.Width != 960 || decoded.ImageBase64 != bigB64 || decoded.Meta.OK != false {
		t.Fatalf("spliced output mismatch: ok=%v width=%d b64Len=%d metaOK=%v",
			decoded.OK, decoded.Width, len(decoded.ImageBase64), decoded.Meta.OK)
	}

	// 2. Existing top-level "ok":false falls back cleanly and overrides ok -> true without duplicate keys.
	rec := httptest.NewRecorder()
	writeJSONObjectWithOKTrue(rec, []byte(`{"ok":false,"width":640}`))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d", rec.Code)
	}
	if strings.Count(rec.Body.String(), `"ok"`) != 1 {
		t.Fatalf("expected exactly one top-level ok key, got %s", rec.Body.String())
	}
	var m map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil || m["ok"] != true || m["width"] != float64(640) {
		t.Fatalf("unexpected existing-ok override: %s", rec.Body.String())
	}

	// 3. Escaped top-level key "\u006fk" falls back cleanly and overrides ok -> true.
	recEsc := httptest.NewRecorder()
	writeJSONObjectWithOKTrue(recEsc, []byte(`{"\u006fk":false,"tab":"1"}`))
	var mEsc map[string]interface{}
	if err := json.Unmarshal(recEsc.Body.Bytes(), &mEsc); err != nil || mEsc["ok"] != true || mEsc["tab"] != "1" {
		t.Fatalf("unexpected escaped-ok override: %s", recEsc.Body.String())
	}

	// 4. Empty object, whitespace-only object, malformed JSON, and non-object JSON all return {"ok":true}.
	for _, tc := range []string{`{}`, ` {  } `, `{"broken":`, `[1,2,3]`, `"str"`, ``} {
		r := httptest.NewRecorder()
		writeJSONObjectWithOKTrue(r, []byte(tc))
		if r.Body.String() != `{"ok":true}` {
			t.Fatalf("input %q -> got %q, want {\"ok\":true}", tc, r.Body.String())
		}
	}

	// 5. End-to-end /gateway/browser/frame through Proxy.ServeHTTP
	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/ReadBrowserFrame") {
			_, _ = w.Write(largeBody)
			return
		}
		_, _ = w.Write([]byte(`{}`))
	})
	t.Cleanup(p.Shutdown)

	frameRec := httptest.NewRecorder()
	frameReq := httptest.NewRequest(http.MethodPost, "/gateway/browser/frame", strings.NewReader(`{"sessionId":"s1"}`))
	p.ServeHTTP(frameRec, frameReq)
	if frameRec.Code != http.StatusOK {
		t.Fatalf("/gateway/browser/frame status=%d body=%s", frameRec.Code, frameRec.Body.String())
	}
	if frameRec.Header().Get("Content-Length") != strconv.Itoa(frameRec.Body.Len()) {
		t.Fatalf("Content-Length mismatch: header=%q actual=%d", frameRec.Header().Get("Content-Length"), frameRec.Body.Len())
	}
	var endDecoded struct {
		OK          bool   `json:"ok"`
		ImageBase64 string `json:"imageBase64"`
	}
	if err := json.Unmarshal(frameRec.Body.Bytes(), &endDecoded); err != nil || !endDecoded.OK || endDecoded.ImageBase64 != bigB64 {
		t.Fatalf("end-to-end /gateway/browser/frame decode failed: err=%v ok=%v len=%d", err, endDecoded.OK, len(endDecoded.ImageBase64))
	}
}

func TestPhase3WSConnWriterNoPingDeadlineRace(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real-time websocket ping deadline test in short mode")
	}
	testutil.TempHome(t)

	// 1. Direct wsConnWriter unit & -race verification:
	// - Mid-frame SendPing defers without racing or shortening active write deadline.
	// - EndWrite flushes deferred ping.
	// - Idle SendPing clears socket write deadline afterward so subsequent writes do not time out.
	var receivedMsgs atomic.Int32
	var receivedPings atomic.Int32

	upgraderLocal := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := upgraderLocal.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer c.Close()
		c.SetPingHandler(func(appData string) error {
			receivedPings.Add(1)
			return c.WriteControl(websocket.PongMessage, []byte(appData), time.Now().Add(time.Second))
		})
		for {
			if _, _, err := c.ReadMessage(); err != nil {
				return
			}
			receivedMsgs.Add(1)
		}
	}))
	defer srv.Close()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	cw := newWSConnWriter(conn, 2*time.Second)

	// Idle ping with short 40ms deadline must clear deadline afterward.
	if err := cw.SendPing(40 * time.Millisecond); err != nil {
		t.Fatalf("idle SendPing failed: %v", err)
	}
	time.Sleep(70 * time.Millisecond)
	if err := conn.WriteMessage(websocket.TextMessage, []byte("after-idle-ping")); err != nil {
		t.Fatalf("write after idle ping failed (stale ping deadline leaked!): %v", err)
	}

	// Concurrent heartbeat pings while streaming multi-chunk frames under -race.
	stopPings := make(chan struct{})
	var pingWG sync.WaitGroup
	pingWG.Add(1)
	go func() {
		defer pingWG.Done()
		tk := time.NewTicker(8 * time.Millisecond)
		defer tk.Stop()
		for {
			select {
			case <-stopPings:
				return
			case <-tk.C:
				_ = cw.SendPing(50 * time.Millisecond)
			}
		}
	}()

	chunk := bytes.Repeat([]byte("A"), 16*1024)
	for frame := 0; frame < 6; frame++ {
		cw.BeginWrite()
		w, err := conn.NextWriter(websocket.BinaryMessage)
		if err != nil {
			t.Fatalf("NextWriter frame %d: %v", frame, err)
		}
		dw := &deadlineRefreshingWriter{cw: cw, w: w}
		for c := 0; c < 4; c++ {
			if _, err := dw.Write(chunk); err != nil {
				t.Fatalf("chunk write frame %d.%d: %v", frame, c, err)
			}
			time.Sleep(10 * time.Millisecond)
		}
		cw.RefreshDeadline()
		closeErr := w.Close()
		cw.EndWrite(closeErr == nil)
		if closeErr != nil {
			t.Fatalf("Close frame %d: %v", frame, closeErr)
		}
	}

	close(stopPings)
	pingWG.Wait()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && (receivedMsgs.Load() < 7 || receivedPings.Load() < 2) {
		time.Sleep(10 * time.Millisecond)
	}
	if receivedMsgs.Load() < 7 {
		t.Fatalf("expected 7 messages delivered, got %d", receivedMsgs.Load())
	}
	if receivedPings.Load() < 2 {
		t.Fatalf("expected >=2 coordinated Ping frames delivered, got %d", receivedPings.Load())
	}
}

func TestPhase3HandleWSProxyLargeStreamWithRapidHeartbeats(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real-time websocket large stream heartbeat test in short mode")
	}
	testutil.TempHome(t)
	oldHB := wsProxyHeartbeatInterval
	wsProxyHeartbeatInterval = 25 * time.Millisecond
	defer func() { wsProxyHeartbeatInterval = oldHB }()

	// Upstream WS server sends a 300 KB frame (>128 KB maxNormalizeSize streaming threshold) slowly in chunks.
	bigPayload := bytes.Repeat([]byte("X"), 300*1024)
	upgraderLocal := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := upgraderLocal.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer c.Close()
		mw, err := c.NextWriter(websocket.BinaryMessage)
		if err != nil {
			return
		}
		for off := 0; off < len(bigPayload); off += 30 * 1024 {
			end := off + 30*1024
			if end > len(bigPayload) {
				end = len(bigPayload)
			}
			if _, err := mw.Write(bigPayload[off:end]); err != nil {
				return
			}
			time.Sleep(12 * time.Millisecond)
		}
		_ = mw.Close()
		// Keep open briefly for ping/pong exchange
		time.Sleep(100 * time.Millisecond)
	}))
	defer upstream.Close()

	_, portStr, _ := net.SplitHostPort(upstream.Listener.Addr().String())
	port, _ := strconv.Atoi(portStr)

	p := &Proxy{
		shortClient:  upstream.Client(),
		mediumClient: upstream.Client(),
		longClient:   upstream.Client(),
		wsConns:      map[*websocket.Conn]struct{}{},
		activePort:   port,
		activeToken:  "tok",
	}
	t.Cleanup(p.Shutdown)

	gw := httptest.NewServer(http.HandlerFunc(p.HandleWebSocket))
	defer gw.Close()

	wsURL := "ws" + strings.TrimPrefix(gw.URL, "http") + "/ws"
	client, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("WS proxy dial failed: %v", err)
	}
	defer client.Close()

	var clientPings atomic.Int32
	client.SetPingHandler(func(appData string) error {
		clientPings.Add(1)
		return client.WriteControl(websocket.PongMessage, []byte(appData), time.Now().Add(time.Second))
	})

	_ = client.SetReadDeadline(time.Now().Add(5 * time.Second))
	msgType, got, err := client.ReadMessage()
	if err != nil {
		t.Fatalf("read streamed large frame failed: %v", err)
	}
	if msgType != websocket.BinaryMessage || !bytes.Equal(got, bigPayload) {
		t.Fatalf("streamed large frame mismatch: type=%d len=%d want=%d", msgType, len(got), len(bigPayload))
	}
	// Let at least one idle/deferred ping arrive on client
	_ = client.SetReadDeadline(time.Now().Add(200 * time.Millisecond))
	_, _, _ = client.ReadMessage()
	if clientPings.Load() < 1 {
		t.Fatalf("expected >=1 deferred/idle heartbeat ping after large frame, got %d", clientPings.Load())
	}
}

// --- Quantified Phase 3 Regression Benchmarks ---

// BenchmarkStreamDeltaV2Append compares delta=1 vs delta=2 wire bytes, ns/op, and allocs/op
// across a realistic 25 KB 60-chunk streaming answer (both messages and steps.plannerResponse modes,
// including CJK and UTF-16 surrogate-pair emoji).
func BenchmarkStreamDeltaV2Append(b *testing.B) {
	const chunks = 60
	// ~420 bytes per chunk -> ~25.2 KB final response with ASCII, CJK, and SMP emoji.
	chunkUnit := "Streaming token segment with 中文分析 and emoji 🚀✨ verifying UTF-16 code-unit offsets across multi-paragraph markdown output. " +
		"Lorem ipsum dolor sit amet, consectetur adipiscing elit, sed do eiusmod tempor incididunt ut labore et dolore magna aliqua. " +
		"Additional technical details about incremental delta encoding, memory pooling, and low-latency framing.\n"

	prefixes := make([]string, chunks)
	var sb strings.Builder
	for i := 0; i < chunks; i++ {
		sb.WriteString(chunkUnit)
		prefixes[i] = sb.String()
	}

	b.Run("delta1_messages_25KB_60chunks", func(b *testing.B) {
		var totalWireBytes int64
		b.ReportAllocs()
		b.ResetTimer()
		for n := 0; n < b.N; n++ {
			d := streamDeltaState{deltaVersion: 1}
			var streamBytes int64
			for i := 0; i < chunks; i++ {
				tType := "update"
				if i == 0 {
					tType = "init"
				}
				pl := StreamUpdatePayload{
					Type:      tType,
					CascadeID: "bench-cid",
					Status:    "CASCADE_RUN_STATUS_RUNNING",
					Messages: []CascadeMessageItem{
						{ID: "u-0", Type: "user", Role: "user", Text: "Explain the architecture"},
						{ID: "a-1", Type: "agent", Role: "assistant", Text: prefixes[i], Content: prefixes[i]},
					},
				}
				d.apply(&pl)
				raw, _ := json.Marshal(&pl)
				streamBytes += int64(len(raw))
			}
			totalWireBytes = streamBytes
		}
		b.ReportMetric(float64(totalWireBytes), "wire_B/stream")
	})

	b.Run("delta2_messages_25KB_60chunks", func(b *testing.B) {
		var totalWireBytes int64
		b.ReportAllocs()
		b.ResetTimer()
		for n := 0; n < b.N; n++ {
			d := streamDeltaState{deltaVersion: 2}
			var streamBytes int64
			for i := 0; i < chunks; i++ {
				tType := "update"
				if i == 0 {
					tType = "init"
				}
				pl := StreamUpdatePayload{
					Type:      tType,
					CascadeID: "bench-cid",
					Status:    "CASCADE_RUN_STATUS_RUNNING",
					Messages: []CascadeMessageItem{
						{ID: "u-0", Type: "user", Role: "user", Text: "Explain the architecture"},
						{ID: "a-1", Type: "agent", Role: "assistant", Text: prefixes[i], Content: prefixes[i]},
					},
				}
				d.apply(&pl)
				raw, _ := json.Marshal(&pl)
				streamBytes += int64(len(raw))
			}
			totalWireBytes = streamBytes
		}
		b.ReportMetric(float64(totalWireBytes), "wire_B/stream")
	})

	b.Run("delta1_steps_25KB_60chunks", func(b *testing.B) {
		var totalWireBytes int64
		b.ReportAllocs()
		b.ResetTimer()
		for n := 0; n < b.N; n++ {
			d := streamDeltaState{deltaVersion: 1}
			var streamBytes int64
			for i := 0; i < chunks; i++ {
				tType := "update"
				if i == 0 {
					tType = "init"
				}
				pl := StreamUpdatePayload{
					Type:      tType,
					CascadeID: "bench-cid",
					Status:    "CASCADE_RUN_STATUS_RUNNING",
					Steps: []TrajectoryStep{
						{Type: "CORTEX_STEP_TYPE_USER_INPUT", Status: "CORTEX_STEP_STATUS_DONE"},
						{
							Type:            "CORTEX_STEP_TYPE_PLANNER_RESPONSE",
							Status:          "CORTEX_STEP_STATUS_GENERATING",
							PlannerResponse: &TrajectoryPlannerResponse{Response: prefixes[i]},
						},
					},
				}
				d.apply(&pl)
				raw, _ := json.Marshal(&pl)
				streamBytes += int64(len(raw))
			}
			totalWireBytes = streamBytes
		}
		b.ReportMetric(float64(totalWireBytes), "wire_B/stream")
	})

	b.Run("delta2_steps_25KB_60chunks", func(b *testing.B) {
		var totalWireBytes int64
		b.ReportAllocs()
		b.ResetTimer()
		for n := 0; n < b.N; n++ {
			d := streamDeltaState{deltaVersion: 2}
			var streamBytes int64
			for i := 0; i < chunks; i++ {
				tType := "update"
				if i == 0 {
					tType = "init"
				}
				pl := StreamUpdatePayload{
					Type:      tType,
					CascadeID: "bench-cid",
					Status:    "CASCADE_RUN_STATUS_RUNNING",
					Steps: []TrajectoryStep{
						{Type: "CORTEX_STEP_TYPE_USER_INPUT", Status: "CORTEX_STEP_STATUS_DONE"},
						{
							Type:            "CORTEX_STEP_TYPE_PLANNER_RESPONSE",
							Status:          "CORTEX_STEP_STATUS_GENERATING",
							PlannerResponse: &TrajectoryPlannerResponse{Response: prefixes[i]},
						},
					},
				}
				d.apply(&pl)
				raw, _ := json.Marshal(&pl)
				streamBytes += int64(len(raw))
			}
			totalWireBytes = streamBytes
		}
		b.ReportMetric(float64(totalWireBytes), "wire_B/stream")
	})
}

// BenchmarkSummariesDeltaSingleChange measures Phase 2 O(|Δ|) per-ID enriched summary caching
// when 1 of 100 conversations updates vs cold full-list enrichment.
func BenchmarkSummariesDeltaSingleChange(b *testing.B) {
	testutil.TempHome(b)
	p := &Proxy{}

	const totalConvs = 100
	baseEntries := make(map[string]json.RawMessage, totalConvs)
	for i := 0; i < totalConvs; i++ {
		id := fmt.Sprintf("bench-conv-%03d", i)
		raw, _ := json.Marshal(map[string]interface{}{
			"status":           "CASCADE_RUN_STATUS_IDLE",
			"stepCount":        10 + i,
			"summary":          fmt.Sprintf("Benchmark Conversation %d", i),
			"lastModifiedTime": fmt.Sprintf("2026-12-08T10:%02d:%02dZ", i/60, i%60),
			"archived":         i >= 80,
		})
		baseEntries[id] = raw
	}

	// Precompute two toggled payloads for conv-000 so each iteration mutates exactly 1 entry.
	toggleA := json.RawMessage(`{"status":"CASCADE_RUN_STATUS_RUNNING","stepCount":101,"summary":"Active A","lastModifiedTime":"2026-12-08T12:00:01Z"}`)
	toggleB := json.RawMessage(`{"status":"CASCADE_RUN_STATUS_RUNNING","stepCount":102,"summary":"Active B","lastModifiedTime":"2026-12-08T12:00:02Z"}`)

	// Warm per-ID cache once.
	warmIdx := buildTrajectoriesIndexFromMap(baseEntries)
	_, _, _, _, err := p.enrichRawTrajectoriesEntries(
		context.Background(), baseEntries, nil, warmIdx, 0, "", true, false, false, false, "", true,
	)
	if err != nil {
		b.Fatalf("warm enrich failed: %v", err)
	}

	b.Run("cached_1_of_100_changed", func(b *testing.B) {
		entries := make(map[string]json.RawMessage, totalConvs)
		for k, v := range baseEntries {
			entries[k] = v
		}
		b.ReportAllocs()
		b.ResetTimer()
		for n := 0; n < b.N; n++ {
			if n%2 == 0 {
				entries["bench-conv-000"] = toggleA
			} else {
				entries["bench-conv-000"] = toggleB
			}
			_, _, _, _, err := p.enrichRawTrajectoriesEntries(
				context.Background(), entries, nil, warmIdx, 0, "", true, false, false, false, "", true,
			)
			if err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("cold_uncached_100_entries", func(b *testing.B) {
		entries := make(map[string]json.RawMessage, totalConvs)
		for k, v := range baseEntries {
			entries[k] = v
		}
		b.ReportAllocs()
		b.ResetTimer()
		for n := 0; n < b.N; n++ {
			p.enrichedList.bumpPerIDGen()
			_, _, _, _, err := p.enrichRawTrajectoriesEntries(
				context.Background(), entries, nil, warmIdx, 0, "", true, false, false, false, "", true,
			)
			if err != nil {
				b.Fatal(err)
			}
		}
	})
}

// BenchmarkEnrichSummariesHierarchyCached measures Phase 1+3 DB+WAL stamp cache hit performance
// on EnrichSummariesHierarchy (verifying ns/op & 0 allocs/op on cached idle hit + fast stamp hit
// on running conversations).
func BenchmarkEnrichSummariesHierarchyCached(b *testing.B) {
	home := testutil.TempHome(b)

	activeAntigravityDataDirMu.RLock()
	prevDataDir := activeAntigravityDataDir
	activeAntigravityDataDirMu.RUnlock()
	setActiveAntigravityDataDir("")
	b.Cleanup(func() { setActiveAntigravityDataDir(prevDataDir) })

	dbDir := filepath.Join(home, ".gemini", "antigravity")
	if err := os.MkdirAll(dbDir, 0o755); err != nil {
		b.Fatal(err)
	}
	dbPath := filepath.Join(dbDir, "conversation_summaries.db")
	if err := os.WriteFile(dbPath, []byte("sqlite-bench-placeholder"), 0o600); err != nil {
		b.Fatal(err)
	}

	rows := make([]cockpit.PureConversationSummaryRow, 50)
	for i := 0; i < 50; i++ {
		pid := ""
		depth := 0
		if i%5 == 4 {
			pid = fmt.Sprintf("hier-bench-%02d", i-1)
			depth = 1
		}
		rows[i] = cockpit.PureConversationSummaryRow{
			ConversationID:       fmt.Sprintf("hier-bench-%02d", i),
			ParentConversationID: pid,
			NestingDepth:         depth,
		}
	}

	origReader := readConversationSummariesPureGo
	readConversationSummariesPureGo = func(string) ([]cockpit.PureConversationSummaryRow, error) {
		return rows, nil
	}
	b.Cleanup(func() { readConversationSummariesPureGo = origReader })

	hierarchyMu.Lock()
	origCache := hierarchyCache
	origStamp := hierarchyDBStamp
	origStampVal := hierarchyDBStampVal
	hierarchyCache = make(map[string]hierarchyMeta)
	hierarchyDBStamp = ""
	hierarchyDBStampVal = sqliteDBStampKey{}
	hierarchyMu.Unlock()
	b.Cleanup(func() {
		hierarchyMu.Lock()
		hierarchyCache = origCache
		hierarchyDBStamp = origStamp
		hierarchyDBStampVal = origStampVal
		hierarchyMu.Unlock()
	})

	// Warm hierarchyCache + DB+WAL stamp once.
	idleSums := make(map[string]map[string]interface{}, 50)
	for i := 0; i < 50; i++ {
		idleSums[fmt.Sprintf("hier-bench-%02d", i)] = map[string]interface{}{"status": "CASCADE_RUN_STATUS_IDLE"}
	}
	EnrichSummariesHierarchy(context.Background(), idleSums)

	b.Run("idle_50_cached_0alloc", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		for n := 0; n < b.N; n++ {
			EnrichSummariesHierarchy(context.Background(), idleSums)
		}
	})

	runningSums := make(map[string]map[string]interface{}, 50)
	for i := 0; i < 50; i++ {
		st := "CASCADE_RUN_STATUS_IDLE"
		if i == 0 {
			st = "CASCADE_RUN_STATUS_RUNNING"
		}
		runningSums[fmt.Sprintf("hier-bench-%02d", i)] = map[string]interface{}{"status": st}
	}
	// Warm once so stamp is locked in.
	EnrichSummariesHierarchy(context.Background(), runningSums)

	b.Run("running_50_db_wal_stamp_hit", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		for n := 0; n < b.N; n++ {
			EnrichSummariesHierarchy(context.Background(), runningSums)
		}
	})
}

// BenchmarkBrowserFrameZeroParse compares #9.13 zero-parse JSON splice against legacy
// json.Unmarshal + json.Marshal on a 4 MiB base64 browser frame payload.
func BenchmarkBrowserFrameZeroParse(b *testing.B) {
	bigB64 := strings.Repeat("QUJDREVGR0hJSktMTU5PUFFSU1RVVldYWVo0NTY3ODkw", 95000) // ~4.18 MiB
	frameBody := []byte(`{"imageBase64":"` + bigB64 + `","width":1280,"height":960,"mimeType":"image/jpeg"}`)

	// Reuse a lightweight io.Discard-backed ResponseWriter so benchmark measures pure splice vs JSON roundtrip.
	b.Run("zero_parse_splice_4MB", func(b *testing.B) {
		w := &benchDiscardResponseWriter{hdr: make(http.Header)}
		b.ReportAllocs()
		b.ResetTimer()
		for n := 0; n < b.N; n++ {
			writeJSONObjectWithOKTrue(w, frameBody)
		}
	})

	b.Run("legacy_unmarshal_marshal_4MB", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		for n := 0; n < b.N; n++ {
			var up map[string]interface{}
			if json.Unmarshal(frameBody, &up) != nil {
				up = map[string]interface{}{}
			}
			up["ok"] = true
			out, _ := json.Marshal(up)
			_, _ = io.Discard.Write(out)
		}
	})
}

type benchDiscardResponseWriter struct {
	hdr http.Header
}

func (w *benchDiscardResponseWriter) Header() http.Header         { return w.hdr }
func (w *benchDiscardResponseWriter) Write(p []byte) (int, error) { return len(p), nil }
func (w *benchDiscardResponseWriter) WriteHeader(int)             {}
