package proxy

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func muxFrameBytes(typ byte, id uint32, payload []byte) []byte {
	b := make([]byte, 5+len(payload))
	b[0] = typ
	binary.BigEndian.PutUint32(b[1:5], id)
	copy(b[5:], payload)
	return b
}

func muxOpenFrame(t *testing.T, id uint32, path string, body []byte) []byte {
	t.Helper()
	meta, _ := json.Marshal(muxOpenMeta{Path: path, Headers: map[string]string{"Content-Type": "application/connect+json"}})
	payload := make([]byte, 4, 4+len(meta)+len(body))
	binary.BigEndian.PutUint32(payload, uint32(len(meta)))
	payload = append(payload, meta...)
	payload = append(payload, body...)
	return muxFrameBytes(muxOpen, id, payload)
}

func TestHandleRPCMuxStreamsResponse(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/connect+json")
		w.WriteHeader(http.StatusOK)
		fl := w.(http.Flusher)
		_, _ = w.Write([]byte("echo:" + string(b)))
		fl.Flush()
		_, _ = w.Write([]byte("|second"))
		fl.Flush()
	}))
	defer upstream.Close()
	u, _ := url.Parse(upstream.URL)

	p := &Proxy{wsConns: make(map[*websocket.Conn]struct{})}
	p.activeProxy = httputil.NewSingleHostReverseProxy(u)

	gw := httptest.NewServer(http.HandlerFunc(p.HandleRPCMux))
	defer gw.Close()

	wsURL := "ws" + strings.TrimPrefix(gw.URL, "http") + "/gateway/rpc-mux"
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	if err := conn.WriteMessage(websocket.BinaryMessage, muxOpenFrame(t, 7, "/exa.language_server_pb.LanguageServerService/SubscribeToPlugins", []byte("hi"))); err != nil {
		t.Fatalf("write: %v", err)
	}

	var (
		status int
		body   bytes.Buffer
		ended  bool
	)
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	for !ended {
		_, msg, err := conn.ReadMessage()
		if err != nil {
			t.Fatalf("read: %v", err)
		}
		if binary.BigEndian.Uint32(msg[1:5]) != 7 {
			t.Fatalf("unexpected stream id in frame")
		}
		switch msg[0] {
		case muxHead:
			var h struct {
				Status int `json:"status"`
			}
			if err := json.Unmarshal(msg[5:], &h); err != nil {
				t.Fatalf("head json: %v", err)
			}
			status = h.Status
		case muxChunk:
			body.Write(msg[5:])
		case muxEnd:
			ended = true
		case muxErr:
			t.Fatalf("mux error: %s", msg[5:])
		}
	}
	if status != http.StatusOK {
		t.Errorf("status = %d, want 200", status)
	}
	if got := body.String(); got != "echo:hi|second" {
		t.Errorf("body = %q", got)
	}
}

func TestHandleRPCMuxRejectsForeignPath(t *testing.T) {
	p := &Proxy{wsConns: make(map[*websocket.Conn]struct{})}
	gw := httptest.NewServer(http.HandlerFunc(p.HandleRPCMux))
	defer gw.Close()

	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(gw.URL, "http")+"/gateway/rpc-mux", nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	for i, badPath := range []string{
		"/gateway/projects",
		"/exa.language_server_pb.LanguageServerService/../../gateway/projects",
		"/exa.language_server_pb.LanguageServerService/GetStatus?foo=bar",
	} {
		_ = conn.WriteMessage(websocket.BinaryMessage, muxOpenFrame(t, uint32(i+1), badPath, nil))
		_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
		_, msg, err := conn.ReadMessage()
		if err != nil {
			t.Fatalf("read (%s): %v", badPath, err)
		}
		if msg[0] != muxErr {
			t.Errorf("expected error frame for %q, got type %d", badPath, msg[0])
		}
	}
}

func TestHandleRPCMux_RevokedDeviceRejectedOnOpen(t *testing.T) {
	var valid atomic.Bool
	valid.Store(true)
	checkedOnUpgrade := make(chan struct{}, 1)

	p := &Proxy{wsConns: make(map[*websocket.Conn]struct{})}
	p.SetDeviceIDResolver(func(r *http.Request) string { return "dev-revoked-1" })
	p.SetDeviceValidator(func(deviceID string) bool {
		ok := valid.Load()
		select {
		case checkedOnUpgrade <- struct{}{}:
		default:
		}
		return ok
	})

	gw := httptest.NewServer(http.HandlerFunc(p.HandleRPCMux))
	defer gw.Close()

	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(gw.URL, "http")+"/gateway/rpc-mux", nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	// Wait for HandleRPCMux's initial post-upgrade device check to complete while valid=true.
	// Without this barrier, valid.Store(false) + muxOpen can race ahead of that initial check,
	// causing the server to close the socket with unread muxOpen bytes still buffered (which
	// triggers WSAECONNABORTED on Windows before muxErr is ever written).
	select {
	case <-checkedOnUpgrade:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for initial post-upgrade device validation")
	}

	// Revoke device while WS stays open, then send muxOpen -> must receive muxErr and connection close.
	valid.Store(false)
	if err := conn.WriteMessage(websocket.BinaryMessage, muxOpenFrame(t, 1, "/exa.language_server_pb.LanguageServerService/SubscribeToPlugins", nil)); err != nil {
		t.Fatalf("write muxOpen: %v", err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	_, msg, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("read muxErr: %v", err)
	}
	if len(msg) < 5 || msg[0] != muxErr {
		t.Fatalf("expected muxErr frame for revoked device, got %x", msg)
	}
	_, _, closeErr := conn.ReadMessage()
	if closeErr == nil {
		t.Fatal("expected WS connection to close after revoked device muxOpen")
	}
	if !websocket.IsCloseError(closeErr, websocket.ClosePolicyViolation) {
		t.Fatalf("expected ClosePolicyViolation (1008), got %v", closeErr)
	}
}

func TestHandleRPCMux_RevokedDeviceRejectedOnOpen_RepeatedGracefulClose(t *testing.T) {
	for i := 0; i < 20; i++ {
		var valid atomic.Bool
		valid.Store(true)
		checkedOnUpgrade := make(chan struct{}, 1)

		p := &Proxy{wsConns: make(map[*websocket.Conn]struct{})}
		p.SetDeviceIDResolver(func(r *http.Request) string { return "dev-revoked-loop" })
		p.SetDeviceValidator(func(deviceID string) bool {
			ok := valid.Load()
			select {
			case checkedOnUpgrade <- struct{}{}:
			default:
			}
			return ok
		})

		gw := httptest.NewServer(http.HandlerFunc(p.HandleRPCMux))
		conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(gw.URL, "http")+"/gateway/rpc-mux", nil)
		if err != nil {
			gw.Close()
			t.Fatalf("iter %d dial: %v", i, err)
		}
		select {
		case <-checkedOnUpgrade:
		case <-time.After(2 * time.Second):
			_ = conn.Close()
			gw.Close()
			t.Fatalf("iter %d timed out waiting for initial post-upgrade device validation", i)
		}
		valid.Store(false)
		if err := conn.WriteMessage(websocket.BinaryMessage, muxOpenFrame(t, 1, "/exa.language_server_pb.LanguageServerService/SubscribeToPlugins", nil)); err != nil {
			_ = conn.Close()
			gw.Close()
			t.Fatalf("iter %d write muxOpen: %v", i, err)
		}
		_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
		_, msg, err := conn.ReadMessage()
		if err != nil {
			_ = conn.Close()
			gw.Close()
			t.Fatalf("iter %d read muxErr: %v", i, err)
		}
		if len(msg) < 5 || msg[0] != muxErr || string(msg[5:]) != "device revoked" {
			_ = conn.Close()
			gw.Close()
			t.Fatalf("iter %d unexpected muxErr: %q", i, string(msg))
		}
		_, _, closeErr := conn.ReadMessage()
		if closeErr == nil {
			_ = conn.Close()
			gw.Close()
			t.Fatalf("iter %d expected close error after muxErr", i)
		}
		if !websocket.IsCloseError(closeErr, websocket.ClosePolicyViolation) {
			_ = conn.Close()
			gw.Close()
			t.Fatalf("iter %d expected ClosePolicyViolation (1008), got %v", i, closeErr)
		}
		_ = conn.Close()
		gw.Close()
	}
}

func muxOpenFrameWithMeta(t *testing.T, id uint32, meta muxOpenMeta, body []byte) []byte {
	t.Helper()
	mb, _ := json.Marshal(meta)
	payload := make([]byte, 4, 4+len(mb)+len(body))
	binary.BigEndian.PutUint32(payload, uint32(len(mb)))
	payload = append(payload, mb...)
	payload = append(payload, body...)
	return muxFrameBytes(muxOpen, id, payload)
}

func TestHandleRPCMux_SidecarSSEStreamAndCancel(t *testing.T) {
	invalidateSidecarUICache()
	t.Cleanup(invalidateSidecarUICache)

	canceledCh := make(chan struct{}, 1)
	var seenMethod, seenPath, seenChannel, seenToken, seenSidecarHdr, seenLastEventID, seenAcceptEnc, seenSpoof, seenCookie string

	sidecarSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenMethod = r.Method
		seenPath = r.URL.Path
		seenChannel = r.URL.Query().Get("channel")
		seenToken = r.URL.Query().Get("token")
		seenSidecarHdr = r.Header.Get("X-Sidecar-Token")
		seenLastEventID = r.Header.Get("Last-Event-ID")
		seenAcceptEnc = r.Header.Get("Accept-Encoding")
		seenSpoof = r.Header.Get("X-Mgy-Spoof")
		seenCookie = r.Header.Get("Cookie")

		w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		w.WriteHeader(http.StatusOK)
		fl := w.(http.Flusher)
		_, _ = w.Write([]byte("id: 42\ndata: hello\n\n"))
		fl.Flush()
		_, _ = w.Write([]byte("event: status\ndata: ok\n\n"))
		fl.Flush()

		<-r.Context().Done()
		select {
		case canceledCh <- struct{}{}:
		default:
		}
	}))
	defer sidecarSrv.Close()
	sidecarPort := sidecarSrv.Listener.Addr().(*net.TCPAddr).Port
	baseURL := "http://127.0.0.1:" + strconv.Itoa(sidecarPort) + "?token=upstream-sse-secret"

	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/GetSidecars") {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"sidecars": []map[string]any{
					{
						"sidecarId": "sse-demo/live_panel",
						"status":    "SIDECAR_STATUS_RUNNING",
						"webPort":   sidecarPort,
						"baseUrl":   baseURL,
					},
				},
			})
			return
		}
		http.NotFound(w, r)
	})
	p.wsConns = make(map[*websocket.Conn]struct{})

	gw := httptest.NewServer(http.HandlerFunc(p.HandleRPCMux))
	defer gw.Close()

	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(gw.URL, "http")+"/gateway/rpc-mux", nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	openFrame := muxOpenFrameWithMeta(t, 11, muxOpenMeta{
		Method: http.MethodGet,
		Path:   "/gateway/sidecar-ui/sse-demo/live_panel/events?channel=live",
		Headers: map[string]string{
			"Accept":          "text/event-stream",
			"Last-Event-ID":   "41",
			"X-Mgy-Spoof":     "evil",
			"X-Sidecar-Token": "spoofed",
			"Cookie":          "mgy_auth=bad",
		},
	}, nil)
	if err := conn.WriteMessage(websocket.BinaryMessage, openFrame); err != nil {
		t.Fatalf("write muxOpen: %v", err)
	}

	var gotStatus int
	var gotCT string
	var body bytes.Buffer
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	for !strings.Contains(body.String(), "event: status\ndata: ok\n\n") {
		_, msg, err := conn.ReadMessage()
		if err != nil {
			t.Fatalf("read frame: %v", err)
		}
		if binary.BigEndian.Uint32(msg[1:5]) != 11 {
			t.Fatalf("unexpected stream id %d", binary.BigEndian.Uint32(msg[1:5]))
		}
		switch msg[0] {
		case muxHead:
			var h struct {
				Status  int               `json:"status"`
				Headers map[string]string `json:"headers"`
			}
			if err := json.Unmarshal(msg[5:], &h); err != nil {
				t.Fatalf("unmarshal head: %v", err)
			}
			gotStatus = h.Status
			gotCT = h.Headers["Content-Type"]
		case muxChunk:
			body.Write(msg[5:])
		case muxErr:
			t.Fatalf("unexpected muxErr: %s", msg[5:])
		case muxEnd:
			t.Fatalf("unexpected early muxEnd before cancel; body=%q", body.String())
		}
	}

	if gotStatus != http.StatusOK || !strings.HasPrefix(strings.ToLower(gotCT), "text/event-stream") {
		t.Fatalf("unexpected head status=%d ct=%q", gotStatus, gotCT)
	}
	if seenMethod != http.MethodGet || seenPath != "/events" || seenChannel != "live" {
		t.Fatalf("unexpected upstream request: %s %s channel=%q", seenMethod, seenPath, seenChannel)
	}
	if seenToken != "upstream-sse-secret" || seenSidecarHdr != "upstream-sse-secret" {
		t.Fatalf("expected authoritative upstream token, got query=%q header=%q", seenToken, seenSidecarHdr)
	}
	if seenLastEventID != "41" || seenAcceptEnc != "identity" {
		t.Fatalf("expected Last-Event-ID=41 and Accept-Encoding=identity, got %q / %q", seenLastEventID, seenAcceptEnc)
	}
	if seenSpoof != "" || seenCookie != "" {
		t.Fatalf("expected sensitive headers stripped, got spoof=%q cookie=%q", seenSpoof, seenCookie)
	}

	// Cancel stream and verify upstream context cancels promptly.
	if err := conn.WriteMessage(websocket.BinaryMessage, muxFrameBytes(muxCancel, 11, nil)); err != nil {
		t.Fatalf("write muxCancel: %v", err)
	}
	select {
	case <-canceledCh:
	case <-time.After(3 * time.Second):
		t.Fatal("upstream sidecar SSE handler did not observe cancellation after muxCancel")
	}
}

func TestHandleRPCMux_SidecarPathMethodBodyAndCrossNodeGuards(t *testing.T) {
	p := &Proxy{wsConns: make(map[*websocket.Conn]struct{})}
	gw := httptest.NewServer(http.HandlerFunc(p.HandleRPCMux))
	defer gw.Close()

	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(gw.URL, "http")+"/gateway/rpc-mux", nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	cases := []struct {
		name    string
		meta    muxOpenMeta
		body    []byte
		wantErr string
	}{
		{
			name:    "sidecar POST rejected",
			meta:    muxOpenMeta{Method: http.MethodPost, Path: "/gateway/sidecar-ui/demo/events"},
			wantErr: "method not allowed",
		},
		{
			name:    "sidecar default method (POST) rejected",
			meta:    muxOpenMeta{Path: "/gateway/sidecar-ui/demo/events"},
			wantErr: "method not allowed",
		},
		{
			name:    "sidecar GET with body rejected",
			meta:    muxOpenMeta{Method: http.MethodGet, Path: "/gateway/sidecar-ui/demo/events"},
			body:    []byte("illegal"),
			wantErr: "request body not allowed",
		},
		{
			name:    "sidecar empty id rejected",
			meta:    muxOpenMeta{Method: http.MethodGet, Path: "/gateway/sidecar-ui/"},
			wantErr: "path not allowed",
		},
		{
			name:    "sidecar dot-dot traversal rejected",
			meta:    muxOpenMeta{Method: http.MethodGet, Path: "/gateway/sidecar-ui/demo/../../projects"},
			wantErr: "path not allowed",
		},
		{
			name:    "sidecar encoded dot-dot rejected",
			meta:    muxOpenMeta{Method: http.MethodGet, Path: "/gateway/sidecar-ui/demo/%2e%2e/secret"},
			wantErr: "path not allowed",
		},
		{
			name:    "sidecar double slash rejected",
			meta:    muxOpenMeta{Method: http.MethodGet, Path: "/gateway/sidecar-ui/demo//events"},
			wantErr: "path not allowed",
		},
		{
			name:    "sidecar fragment rejected",
			meta:    muxOpenMeta{Method: http.MethodGet, Path: "/gateway/sidecar-ui/demo/events#frag"},
			wantErr: "path not allowed",
		},
		{
			name:    "sidecar cross-node mgy_node mismatch rejected",
			meta:    muxOpenMeta{Method: http.MethodGet, Path: "/gateway/sidecar-ui/demo/events?mgy_node=remote2"},
			wantErr: "cross-node sidecar stream not allowed",
		},
		{
			name:    "connectrpc GET rejected",
			meta:    muxOpenMeta{Method: http.MethodGet, Path: "/exa.language_server_pb.LanguageServerService/SubscribeToPlugins"},
			wantErr: "method not allowed",
		},
	}

	for i, tc := range cases {
		id := uint32(i + 1)
		if err := conn.WriteMessage(websocket.BinaryMessage, muxOpenFrameWithMeta(t, id, tc.meta, tc.body)); err != nil {
			t.Fatalf("%s: write: %v", tc.name, err)
		}
		_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
		_, msg, err := conn.ReadMessage()
		if err != nil {
			t.Fatalf("%s: read: %v", tc.name, err)
		}
		if len(msg) < 5 || msg[0] != muxErr {
			t.Fatalf("%s: expected muxErr, got %x", tc.name, msg)
		}
		if got := string(msg[5:]); got != tc.wantErr {
			t.Errorf("%s: err = %q, want %q", tc.name, got, tc.wantErr)
		}
	}
}

func TestHandleRPCMux_SidecarSubQuotaIsolation(t *testing.T) {
	invalidateSidecarUICache()
	t.Cleanup(invalidateSidecarUICache)

	sidecarSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer sidecarSrv.Close()
	sidecarPort := sidecarSrv.Listener.Addr().(*net.TCPAddr).Port

	aiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/connect+json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ai-stream-ok"))
	}))
	defer aiSrv.Close()
	aiURL, _ := url.Parse(aiSrv.URL)

	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/GetSidecars") {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"sidecars": []map[string]any{
					{
						"sidecarId": "quota-demo",
						"status":    "SIDECAR_STATUS_RUNNING",
						"webPort":   sidecarPort,
					},
				},
			})
			return
		}
		http.NotFound(w, r)
	})
	p.wsConns = make(map[*websocket.Conn]struct{})
	p.activeProxy = httputil.NewSingleHostReverseProxy(aiURL)

	gw := httptest.NewServer(http.HandlerFunc(p.HandleRPCMux))
	defer gw.Close()

	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(gw.URL, "http")+"/gateway/rpc-mux", nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	// Fill all muxMaxSidecarStreams (16) sidecar slots.
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	for i := 1; i <= muxMaxSidecarStreams; i++ {
		frame := muxOpenFrameWithMeta(t, uint32(i), muxOpenMeta{
			Method:  http.MethodGet,
			Path:    "/gateway/sidecar-ui/quota-demo/events",
			Headers: map[string]string{"Accept": "text/event-stream"},
		}, nil)
		if err := conn.WriteMessage(websocket.BinaryMessage, frame); err != nil {
			t.Fatalf("open sidecar %d: %v", i, err)
		}
		_, msg, err := conn.ReadMessage()
		if err != nil {
			t.Fatalf("read head %d: %v", i, err)
		}
		if msg[0] != muxHead {
			t.Fatalf("stream %d expected muxHead, got type=%d payload=%q", i, msg[0], string(msg[5:]))
		}
	}

	// 17th sidecar stream must be rejected by sub-quota.
	overFrame := muxOpenFrameWithMeta(t, 100, muxOpenMeta{
		Method:  http.MethodGet,
		Path:    "/gateway/sidecar-ui/quota-demo/events",
		Headers: map[string]string{"Accept": "text/event-stream"},
	}, nil)
	if err := conn.WriteMessage(websocket.BinaryMessage, overFrame); err != nil {
		t.Fatalf("open 17th sidecar: %v", err)
	}
	_, msg, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("read 17th err: %v", err)
	}
	if msg[0] != muxErr || string(msg[5:]) != "too many concurrent sidecar streams" {
		t.Fatalf("expected sidecar quota error, got type=%d payload=%q", msg[0], string(msg[5:]))
	}

	// Desktop AI ConnectRPC stream on the same WS MUST still succeed!
	aiFrame := muxOpenFrame(t, 200, "/exa.language_server_pb.LanguageServerService/SubscribeToPlugins", []byte("{}"))
	if err := conn.WriteMessage(websocket.BinaryMessage, aiFrame); err != nil {
		t.Fatalf("open AI stream: %v", err)
	}
	var aiBody bytes.Buffer
	for {
		_, m, err := conn.ReadMessage()
		if err != nil {
			t.Fatalf("read AI stream: %v", err)
		}
		if binary.BigEndian.Uint32(m[1:5]) != 200 {
			continue
		}
		if m[0] == muxChunk {
			aiBody.Write(m[5:])
		} else if m[0] == muxEnd {
			break
		} else if m[0] == muxErr {
			t.Fatalf("AI stream unexpectedly failed while sidecar quota full: %s", m[5:])
		}
	}
	if aiBody.String() != "ai-stream-ok" {
		t.Fatalf("AI stream body = %q, want ai-stream-ok", aiBody.String())
	}

	// Cancel stream 1 and verify a replacement sidecar stream succeeds once cleaned up.
	if err := conn.WriteMessage(websocket.BinaryMessage, muxFrameBytes(muxCancel, 1, nil)); err != nil {
		t.Fatalf("cancel stream 1: %v", err)
	}
	deadline := time.Now().Add(3 * time.Second)
	reopened := false
	for time.Now().Before(deadline) {
		retryFrame := muxOpenFrameWithMeta(t, 101, muxOpenMeta{
			Method:  http.MethodGet,
			Path:    "/gateway/sidecar-ui/quota-demo/events",
			Headers: map[string]string{"Accept": "text/event-stream"},
		}, nil)
		if err := conn.WriteMessage(websocket.BinaryMessage, retryFrame); err != nil {
			t.Fatalf("reopen sidecar: %v", err)
		}
		_, m, err := conn.ReadMessage()
		if err != nil {
			t.Fatalf("read reopen response: %v", err)
		}
		if binary.BigEndian.Uint32(m[1:5]) != 101 {
			continue
		}
		if m[0] == muxHead {
			reopened = true
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if !reopened {
		t.Fatal("sidecar sub-quota slot was not released after muxCancel")
	}
}

func TestHandleRPCMux_LargeChunkSplitting(t *testing.T) {
	bigPayload := bytes.Repeat([]byte("A"), muxMaxChunkBytes*2+12345)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/connect+json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(bigPayload)
	}))
	defer upstream.Close()
	u, _ := url.Parse(upstream.URL)

	p := &Proxy{wsConns: make(map[*websocket.Conn]struct{})}
	p.activeProxy = httputil.NewSingleHostReverseProxy(u)

	gw := httptest.NewServer(http.HandlerFunc(p.HandleRPCMux))
	defer gw.Close()

	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(gw.URL, "http")+"/gateway/rpc-mux", nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	if err := conn.WriteMessage(websocket.BinaryMessage, muxOpenFrame(t, 9, "/exa.language_server_pb.LanguageServerService/SubscribeToPlugins", nil)); err != nil {
		t.Fatalf("write: %v", err)
	}

	var assembled bytes.Buffer
	chunkCount := 0
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	for {
		_, msg, err := conn.ReadMessage()
		if err != nil {
			t.Fatalf("read: %v", err)
		}
		switch msg[0] {
		case muxChunk:
			chunkCount++
			if len(msg[5:]) > muxMaxChunkBytes {
				t.Fatalf("chunk size %d exceeds muxMaxChunkBytes %d", len(msg[5:]), muxMaxChunkBytes)
			}
			assembled.Write(msg[5:])
		case muxEnd:
			goto done
		case muxErr:
			t.Fatalf("unexpected muxErr: %s", msg[5:])
		}
	}
done:
	if chunkCount < 3 {
		t.Errorf("expected at least 3 split chunks, got %d", chunkCount)
	}
	if !bytes.Equal(assembled.Bytes(), bigPayload) {
		t.Fatalf("reassembled payload mismatch: got %d bytes, want %d", assembled.Len(), len(bigPayload))
	}
}
