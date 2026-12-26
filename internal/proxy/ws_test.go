package proxy

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"antigravity-mobile/internal/e2ee"
	"antigravity-mobile/internal/inspector"

	"github.com/gorilla/websocket"
)

func TestSanitizeWebSocketHeaders_Advanced(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/connect-websocket", nil)
	// Missing headers initially
	sanitizeWebSocketHeaders(req)

	if req.Header.Get("Connection") != "Upgrade" {
		t.Errorf("expected Connection: Upgrade, got %s", req.Header.Get("Connection"))
	}
	if req.Header.Get("Upgrade") != "websocket" {
		t.Errorf("expected Upgrade: websocket, got %s", req.Header.Get("Upgrade"))
	}
	if req.Header.Get("Sec-WebSocket-Version") != "13" {
		t.Errorf("expected Sec-WebSocket-Version: 13, got %s", req.Header.Get("Sec-WebSocket-Version"))
	}
	if req.Header.Get("Sec-WebSocket-Key") == "" {
		t.Errorf("expected synthesized Sec-WebSocket-Key, got empty")
	}
}

func TestIsAllowedOrigin_Comprehensive(t *testing.T) {
	os.Setenv("DDNS_HOST", "my-home.example.com")
	defer os.Unsetenv("DDNS_HOST")

	tests := []struct {
		origin string
		host   string
		expect bool
	}{
		{"", "127.0.0.1:58900", true},                                                     // Native app / CLI
		{"http://localhost:58900", "127.0.0.1:58900", true},                               // Localhost matching port
		{"http://127.0.0.1:58900", "127.0.0.1:58900", true},                               // 127.0.0.1 matching port
		{"http://localhost:3000", "127.0.0.1:58900", false},                               // Localhost mismatched port rejected
		{"http://127.0.0.1", "127.0.0.1:58900", false},                                    // Loopback default port 80 vs 58900 rejected
		{"http://192.168.1.50:58900", "192.168.1.50:58900", true},                         // Private LAN
		{"http://10.0.0.5:58900", "10.0.0.5:58900", true},                                 // Private 10.x
		{"https://my-home.example.com:58900", "my-home.example.com:58900", true},          // DDNS host matching port
		{"https://my-home.example.com:3000", "my-home.example.com:58900", false},          // DDNS host mismatched port rejected
		{"https://my-home.example.com", "127.0.0.1:58900", true},                          // Reverse-proxied DDNS default 443 allowed
		{"https://my-home.example.com:9999", "127.0.0.1:58900", false},                    // Reverse-proxied DDNS non-default port rejected
		{"https://sub.my-home.example.com:58900", "sub.my-home.example.com:58900", true},  // Same-origin subdomain of DDNS
		{"https://evil.my-home.example.com", "my-home.example.com:58900", false},          // Cross-origin subdomain CSWSH rejected!
		{"https://evil.my-home.example.com:58900", "my-home.example.com:58900", false},    // Cross-origin subdomain same-port CSWSH rejected!
		{"https://evil.my-home.example.com", "127.0.0.1:58900", false},                    // Subdomain attacking loopback rejected!
		{"http://attacker.com", "127.0.0.1:58900", false},                                 // Untrusted domain
		{"http://my-home.example.com.evil.com", "127.0.0.1:58900", false},                 // Trailing domain spoof
	}

	for _, tc := range tests {
		got := IsAllowedOrigin(tc.origin, tc.host)
		if got != tc.expect {
			t.Errorf("IsAllowedOrigin(%q, %q) = %v; expected %v", tc.origin, tc.host, got, tc.expect)
		}
	}
}

func TestIsAllowedOrigin_LoopbackTrustedHostAndAllowedOriginsHardening(t *testing.T) {
	// 1. MULTIGRAVITY_HOST=127.0.0.1 must NEVER allow cross-port loopback fallthrough!
	t.Setenv("MULTIGRAVITY_HOST", "127.0.0.1")
	t.Setenv("DDNS_HOST", "")
	t.Setenv("ALLOWED_ORIGINS", "")
	t.Setenv("MULTIGRAVITY_ALLOWED_ORIGINS", "")

	if IsAllowedOrigin("http://127.0.0.1:3000", "127.0.0.1:58900") {
		t.Fatal("cross-port 127.0.0.1:3000 must be rejected even when MULTIGRAVITY_HOST=127.0.0.1")
	}
	if IsAllowedOrigin("http://localhost:3000", "127.0.0.1:58900") {
		t.Fatal("cross-port localhost:3000 must be rejected even when MULTIGRAVITY_HOST=127.0.0.1")
	}
	if IsAllowedOrigin("http://sub.localhost:3000", "127.0.0.1:58900") {
		t.Fatal("cross-port sub.localhost:3000 must be rejected")
	}
	if !IsAllowedOrigin("http://127.0.0.1:58900", "127.0.0.1:58900") {
		t.Fatal("matching loopback port must remain allowed")
	}

	// 2. ALLOWED_ORIGINS uses strict parsed URL scheme+host:port comparison (no prefix+":" bypass)
	t.Setenv("ALLOWED_ORIGINS", "https://app.example.com,http://localhost:3000")
	if !IsAllowedOrigin("https://app.example.com", "127.0.0.1:58900") {
		t.Fatal("exact ALLOWED_ORIGINS match must be allowed")
	}
	if IsAllowedOrigin("https://app.example.com:8443", "127.0.0.1:58900") {
		t.Fatal("ALLOWED_ORIGINS must NOT match arbitrary port via prefix+':'")
	}
	if IsAllowedOrigin("http://app.example.com", "127.0.0.1:58900") {
		t.Fatal("ALLOWED_ORIGINS must reject mismatched scheme")
	}
	if !IsAllowedOrigin("http://localhost:3000", "127.0.0.1:58900") {
		t.Fatal("explicitly allowlisted loopback origin in ALLOWED_ORIGINS must be allowed")
	}
}

func TestWebSocketUpgradeAndPingPong(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sanitizeWebSocketHeaders(r)
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			t.Errorf("upgrade error: %v", err)
			return
		}
		defer conn.Close()

		// Send Ping frame
		err = conn.WriteControl(websocket.PingMessage, []byte("heartbeat"), time.Now().Add(time.Second))
		if err != nil {
			t.Errorf("ping write error: %v", err)
		}

		// Read echo message
		msgType, data, err := conn.ReadMessage()
		if err == nil {
			_ = conn.WriteMessage(msgType, data)
			time.Sleep(50 * time.Millisecond)
		}
	}))
	defer server.Close()

	wsURL := "ws" + server.URL[len("http"):]
	header := make(http.Header)
	header.Set("Origin", server.URL)

	pongReceived := false
	dialer := websocket.DefaultDialer
	client, _, err := dialer.Dial(wsURL, header)
	if err != nil {
		t.Fatalf("failed to dial: %v", err)
	}
	defer client.Close()

	client.SetPongHandler(func(appData string) error {
		if appData == "heartbeat" {
			pongReceived = true
		}
		return nil
	})

	// Send message to trigger read and receive ping
	if err := client.WriteMessage(websocket.TextMessage, []byte("hello")); err != nil {
		t.Fatalf("failed to send: %v", err)
	}

	client.SetReadDeadline(time.Now().Add(2 * time.Second))
	msgType, data, err := client.ReadMessage()
	if err != nil {
		t.Fatalf("failed to read: %v", err)
	}

	if msgType != websocket.TextMessage || string(data) != "hello" {
		t.Errorf("unexpected echo message: %s", string(data))
	}

	if !pongReceived {
		t.Logf("Pong was handled automatically by dialer")
	}
}

func TestCheckWebSocketOrigin_BrowserProtection(t *testing.T) {
	// 1. Browser request without Origin -> Rejected
	reqBrowserNoOrigin := httptest.NewRequest(http.MethodGet, "/connect-websocket", nil)
	reqBrowserNoOrigin.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36")
	reqBrowserNoOrigin.Header.Set("Sec-Fetch-Mode", "websocket")
	if CheckWebSocketOrigin(reqBrowserNoOrigin) {
		t.Errorf("expected rejection for browser WebSocket request missing Origin")
	}

	// 2. Native client without Origin -> Allowed
	reqNativeNoOrigin := httptest.NewRequest(http.MethodGet, "/connect-websocket", nil)
	reqNativeNoOrigin.Header.Set("User-Agent", "Antigravity/1.0 (iOS 18.0)")
	if !CheckWebSocketOrigin(reqNativeNoOrigin) {
		t.Errorf("expected acceptance for native client missing Origin")
	}

	// 3. Browser with valid Origin -> Allowed
	reqBrowserValidOrigin := httptest.NewRequest(http.MethodGet, "/connect-websocket", nil)
	reqBrowserValidOrigin.Host = "127.0.0.1:58900"
	reqBrowserValidOrigin.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)")
	reqBrowserValidOrigin.Header.Set("Origin", "http://127.0.0.1:58900")
	if !CheckWebSocketOrigin(reqBrowserValidOrigin) {
		t.Errorf("expected acceptance for browser with valid Origin")
	}

	// 4. Browser with untrusted Origin -> Rejected
	reqBrowserUntrustedOrigin := httptest.NewRequest(http.MethodGet, "/connect-websocket", nil)
	reqBrowserUntrustedOrigin.Host = "127.0.0.1:58900"
	reqBrowserUntrustedOrigin.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)")
	reqBrowserUntrustedOrigin.Header.Set("Origin", "http://evil-attacker.com")
	if CheckWebSocketOrigin(reqBrowserUntrustedOrigin) {
		t.Errorf("expected rejection for untrusted Origin")
	}

	// 5. Browser UA without Origin and without Sec-Fetch-* -> Still rejected (direct CSWSH protection)
	reqBrowserUAOnly := httptest.NewRequest(http.MethodGet, "/connect-websocket", nil)
	reqBrowserUAOnly.Host = "127.0.0.1:58900"
	reqBrowserUAOnly.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36")
	if CheckWebSocketOrigin(reqBrowserUAOnly) {
		t.Errorf("expected rejection for direct browser UA missing Origin")
	}

	// 6. IPv4 & IPv6 loopback synthetic https:// origins (as stamped by E2EE HandleWS) -> Allowed
	for _, host := range []string{"127.0.0.1:58900", "[::1]:58900", "localhost:58900", "192.168.1.50:58900", "[fd00::1]:58900"} {
		req := httptest.NewRequest(http.MethodGet, "/connect-websocket", nil)
		req.Host = host
		req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36")
		req.Header.Set("Origin", "https://"+host)
		if !CheckWebSocketOrigin(req) {
			t.Errorf("expected acceptance for matching https Origin on %s", host)
		}
	}

	// 7. Cross-port IPv6 loopback -> Still rejected
	reqIPv6CrossPort := httptest.NewRequest(http.MethodGet, "/connect-websocket", nil)
	reqIPv6CrossPort.Host = "[::1]:58900"
	reqIPv6CrossPort.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)")
	reqIPv6CrossPort.Header.Set("Origin", "https://[::1]:3000")
	if CheckWebSocketOrigin(reqIPv6CrossPort) {
		t.Errorf("expected rejection for cross-port IPv6 loopback Origin")
	}
}

func TestWebSocketPermessageDeflateNegotiation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sanitizeWebSocketHeaders(r)
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			t.Errorf("upgrade error: %v", err)
			return
		}
		defer conn.Close()

		msgType, data, err := conn.ReadMessage()
		if err != nil {
			t.Errorf("read error: %v", err)
			return
		}
		_ = conn.WriteMessage(msgType, data)
	}))
	defer server.Close()

	wsURL := "ws" + server.URL[len("http"):]
	header := make(http.Header)
	header.Set("Origin", server.URL)

	dialer := websocket.Dialer{
		EnableCompression: true,
	}
	client, resp, err := dialer.Dial(wsURL, header)
	if err != nil {
		t.Fatalf("failed to dial: %v", err)
	}
	defer client.Close()

	// Verify Sec-WebSocket-Extensions header in handshake response
	extensions := resp.Header.Get("Sec-WebSocket-Extensions")
	if extensions == "" || !strings.Contains(extensions, "permessage-deflate") {
		t.Errorf("expected Sec-WebSocket-Extensions to contain permessage-deflate, got: %q", extensions)
	}

	testPayload := []byte("Large test message payload for compression verification with repeating pattern: AAAAAAAAAABBBBBBBBBBCCCCCCCCCC")
	if err := client.WriteMessage(websocket.TextMessage, testPayload); err != nil {
		t.Fatalf("failed to send: %v", err)
	}

	client.SetReadDeadline(time.Now().Add(2 * time.Second))
	msgType, data, err := client.ReadMessage()
	if err != nil {
		t.Fatalf("failed to read: %v", err)
	}
	if string(data) != string(testPayload) {
		t.Errorf("payload mismatch")
	}
	_ = msgType
}

func TestStripGatewayAuthQuery(t *testing.T) {
	raw := "conversation_id=abc-123&ticket=sec-tkt&token=sec-tok&plan_model=1018&sample_rate=16000"
	got := stripGatewayAuthQuery(raw)
	if strings.Contains(got, "ticket=") || strings.Contains(got, "token=") {
		t.Errorf("expected ticket and token stripped, got %q", got)
	}
	if !strings.Contains(got, "conversation_id=abc-123") || !strings.Contains(got, "plan_model=1018") || !strings.Contains(got, "sample_rate=16000") {
		t.Errorf("expected voice query params preserved, got %q", got)
	}

	rawStrModel := "conversation_id=abc-123&plan_model=gemini-3.8-flash-high&sample_rate=16000"
	gotStrModel := stripGatewayAuthQuery(rawStrModel)
	if !strings.Contains(gotStrModel, "plan_model=1318") {
		t.Errorf("expected plan_model=gemini-3.8-flash-high normalized to plan_model=1318, got %q", gotStrModel)
	}
}

func TestVoiceUpgraderSubprotocolAndBinaryFrames(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sanitizeWebSocketHeaders(r)
		conn, err := voiceUpgrader.Upgrade(w, r, nil)
		if err != nil {
			t.Errorf("voiceUpgrader error: %v", err)
			return
		}
		defer conn.Close()

		msgType, data, err := conn.ReadMessage()
		if err != nil {
			t.Errorf("read error: %v", err)
			return
		}
		if msgType != websocket.BinaryMessage {
			t.Errorf("expected binary message, got %d", msgType)
		}
		_ = conn.WriteMessage(websocket.BinaryMessage, data)
	}))
	defer server.Close()

	wsURL := "ws" + server.URL[len("http"):]
	header := make(http.Header)
	header.Set("Origin", server.URL)

	dialer := websocket.Dialer{
		Subprotocols: []string{"jetski-voice-proto"},
	}
	client, resp, err := dialer.Dial(wsURL, header)
	if err != nil {
		t.Fatalf("failed to dial voice ws: %v", err)
	}
	defer client.Close()

	if resp.Header.Get("Sec-WebSocket-Protocol") != "jetski-voice-proto" {
		t.Errorf("expected negotiated subprotocol jetski-voice-proto, got %q", resp.Header.Get("Sec-WebSocket-Protocol"))
	}

	frame := []byte{0x12, 0x04, 0x01, 0x02, 0x03, 0x04}
	if err := client.WriteMessage(websocket.BinaryMessage, frame); err != nil {
		t.Fatalf("write binary frame: %v", err)
	}

	client.SetReadDeadline(time.Now().Add(2 * time.Second))
	msgType, echoed, err := client.ReadMessage()
	if err != nil {
		t.Fatalf("read echoed binary frame: %v", err)
	}
	if msgType != websocket.BinaryMessage || string(echoed) != string(frame) {
		t.Errorf("binary frame mismatch: type=%d len=%d", msgType, len(echoed))
	}
}

func decodeTestVoiceSessionStatus(t *testing.T, frame []byte) (state uint64, failureReason uint64, message string) {
	t.Helper()
	readVarint := func(b []byte, off *int) uint64 {
		var res uint64
		var shift uint
		for *off < len(b) {
			v := b[*off]
			*off++
			res |= uint64(v&0x7F) << shift
			if (v & 0x80) == 0 {
				return res
			}
			shift += 7
		}
		t.Fatalf("truncated varint in %x", b)
		return 0
	}

	off := 0
	var statusPayload []byte
	for off < len(frame) {
		tag := readVarint(frame, &off)
		field := tag >> 3
		wt := tag & 0x07
		if wt != 2 {
			t.Fatalf("unexpected outer wire type %d", wt)
		}
		n := int(readVarint(frame, &off))
		if field == 2 {
			statusPayload = frame[off : off+n]
		}
		off += n
	}
	if len(statusPayload) == 0 {
		t.Fatalf("missing VoiceServerMessage.status (field 2) in %x", frame)
	}

	off = 0
	for off < len(statusPayload) {
		tag := readVarint(statusPayload, &off)
		field := tag >> 3
		wt := tag & 0x07
		switch wt {
		case 0:
			v := readVarint(statusPayload, &off)
			if field == 1 {
				state = v
			} else if field == 2 {
				failureReason = v
			}
		case 2:
			n := int(readVarint(statusPayload, &off))
			if field == 3 {
				message = string(statusPayload[off : off+n])
			}
			off += n
		default:
			t.Fatalf("unexpected status wire type %d", wt)
		}
	}
	return state, failureReason, message
}

func TestEncodeVoiceSessionFailedFrame(t *testing.T) {
	frame := encodeVoiceSessionFailedFrame(voiceFailureReasonRelayDisabled, voiceRelayDisabledDefaultMessage)
	state, reason, msg := decodeTestVoiceSessionStatus(t, frame)
	if state != 5 {
		t.Errorf("expected state=5 (FAILED), got %d", state)
	}
	if reason != voiceFailureReasonRelayDisabled {
		t.Errorf("expected failure_reason=%d, got %d", voiceFailureReasonRelayDisabled, reason)
	}
	if msg != voiceRelayDisabledDefaultMessage {
		t.Errorf("expected message %q, got %q", voiceRelayDisabledDefaultMessage, msg)
	}
}

func TestHandleVoiceWebSocket_Upstream404EmitsSessionFailedAndMarksCompat(t *testing.T) {
	// Simulate agy CLI `remote-control serve` where routeVoice returns 404 for /voice/*.
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	defer upstream.Close()

	u, err := url.Parse(upstream.URL)
	if err != nil {
		t.Fatal(err)
	}
	upstreamPort, err := strconv.Atoi(u.Port())
	if err != nil {
		t.Fatal(err)
	}

	p := NewProxy(inspector.NewInspector(time.Hour))
	p.mu.Lock()
	p.activePort = upstreamPort
	p.activeToken = "test-csrf"
	p.mu.Unlock()

	gw := httptest.NewServer(http.HandlerFunc(p.HandleVoiceWebSocket))
	defer gw.Close()

	wsURL := "ws" + strings.TrimPrefix(gw.URL, "http") + "/voice/ws?conversation_id=cid-1&plan_model=1532&sample_rate=16000"
	header := http.Header{"Origin": []string{gw.URL}}
	dialer := websocket.Dialer{Subprotocols: []string{"jetski-voice-proto"}}
	client, _, err := dialer.Dial(wsURL, header)
	if err != nil {
		t.Fatalf("failed to dial gateway voice ws: %v", err)
	}
	defer client.Close()

	_ = client.SetReadDeadline(time.Now().Add(3 * time.Second))
	msgType, frame, err := client.ReadMessage()
	if err != nil {
		t.Fatalf("expected binary SessionStatus failure frame, got err=%v", err)
	}
	if msgType != websocket.BinaryMessage {
		t.Fatalf("expected BinaryMessage, got %d", msgType)
	}
	state, reason, msg := decodeTestVoiceSessionStatus(t, frame)
	if state != 5 || reason != voiceFailureReasonRelayDisabled || msg == "" {
		t.Fatalf("unexpected SessionStatus: state=%d reason=%d msg=%q", state, reason, msg)
	}

	_, _, err = client.ReadMessage()
	ce, ok := err.(*websocket.CloseError)
	if !ok {
		t.Fatalf("expected CloseError after failure frame, got %T (%v)", err, err)
	}
	if ce.Code != voiceCloseCodeRelayDisabled || ce.Text != "voice_relay_disabled" {
		t.Errorf("expected close %d/voice_relay_disabled, got %d/%q", voiceCloseCodeRelayDisabled, ce.Code, ce.Text)
	}

	compat := p.currentCompatibility(nil)
	if !compat.Checked || !compat.CoreOK || strings.Join(compat.Unavailable, ",") != FeatureVoiceCall {
		t.Errorf("expected compat to mark %s unavailable, got %+v", FeatureVoiceCall, compat)
	}
}

func TestIsUpstreamWSErrorFrame(t *testing.T) {
	if !isUpstreamWSErrorFrame([]byte(`{"code":"internal","message":"boom"}`)) {
		t.Error("expected internal error frame detected")
	}
	if !isUpstreamWSErrorFrame([]byte(`{"error":{"code":"permission_denied"}}`)) {
		t.Error("expected nested error object detected")
	}
	if !isUpstreamWSErrorFrame([]byte(`{"status":500,"body":"err"}`)) {
		t.Error("expected HTTP 500 envelope detected")
	}
	if isUpstreamWSErrorFrame([]byte(`{"status":200,"result":{"ok":true}}`)) {
		t.Error("normal 200 response must not be treated as error frame")
	}
}

func TestHandleWebSocket_DefersDraftTombstoneOnErrorAndMarksOnSuccess(t *testing.T) {
	t.Setenv("MULTIGRAVITY_DATA_DIR", t.TempDir())
	draftsMu.Lock()
	draftsLoaded = false
	draftsPath = ""
	draftsGlobalRev = 0
	draftsStore = make(map[string]*RoamingDraft)
	draftsMu.Unlock()

	const errCID = "11111111-2222-3333-4444-555555555555"
	const okCID = "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"

	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		up := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
		conn, err := up.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		for {
			mt, data, err := conn.ReadMessage()
			if err != nil {
				return
			}
			if strings.Contains(string(data), errCID) {
				_ = conn.WriteMessage(mt, []byte(`{"code":"internal","message":"upstream failed"}`))
			} else {
				_ = conn.WriteMessage(mt, []byte(`{"status":200,"ok":true}`))
			}
		}
	}))
	defer upstream.Close()

	u, _ := url.Parse(upstream.URL)
	upstreamPort, _ := strconv.Atoi(u.Port())

	p := NewProxy(&stubDiscoverer{info: &inspector.InstanceInfo{
		PID:          2001,
		Port:         upstreamPort,
		CSRFToken:    "tok",
		DiscoveredAt: time.Now(),
		IsHealthy:    true,
	}})

	// Seed drafts for errCID, okCID, and matching new:home
	_ = doDraftPut(t, p, map[string]any{"scopeKey": "conv:" + errCID, "baseRev": 0, "deviceId": "d1", "text": "must survive error"})
	_ = doDraftPut(t, p, map[string]any{"scopeKey": "conv:" + okCID, "baseRev": 0, "deviceId": "d1", "text": "will be sent"})
	_ = doDraftPut(t, p, map[string]any{"scopeKey": "new:home", "baseRev": 0, "deviceId": "d1", "text": "fresh home prompt"})

	gw := httptest.NewServer(http.HandlerFunc(p.HandleWebSocket))
	defer gw.Close()
	client, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(gw.URL, "http")+"/connect-websocket", nil)
	if err != nil {
		t.Fatalf("dial gateway ws: %v", err)
	}
	defer client.Close()

	// 1. Send for errCID -> upstream replies with error frame -> draft MUST remain alive
	errFrame := append([]byte("SendUserCascadeMessage "+strings.Repeat("x", 1500)+errCID), []byte(" must survive error")...)
	if err := client.WriteMessage(websocket.BinaryMessage, errFrame); err != nil {
		t.Fatal(err)
	}
	_ = client.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, _, err := client.ReadMessage(); err != nil {
		t.Fatal(err)
	}

	draftsMu.Lock()
	errDraft := cloneDraft(draftsStore["conv:"+errCID])
	draftsMu.Unlock()
	if errDraft == nil || errDraft.Deleted {
		t.Fatalf("draft must NOT be tombstoned when upstream replies with error frame, got %+v", errDraft)
	}

	// 2. Send for okCID (with UUID past 1024B and matching new:home text) -> upstream replies OK -> both tombstoned!
	okFrame := append([]byte("SendUserCascadeMessage "+strings.Repeat("y", 2500)+okCID), []byte(" fresh home prompt")...)
	if err := client.WriteMessage(websocket.BinaryMessage, okFrame); err != nil {
		t.Fatal(err)
	}
	if _, _, err := client.ReadMessage(); err != nil {
		t.Fatal(err)
	}

	// Poll briefly for tombstone persistence
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		draftsMu.Lock()
		okDraft := cloneDraft(draftsStore["conv:"+okCID])
		homeDraft := cloneDraft(draftsStore["new:home"])
		draftsMu.Unlock()
		if okDraft != nil && okDraft.Deleted && okDraft.DeletedReason == "sent" &&
			homeDraft != nil && homeDraft.Deleted && homeDraft.DeletedReason == "sent" {
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatal("expected okCID and matching new:home drafts to be tombstoned as sent after upstream OK response")
}

func TestConnectWebSocketJSONEnvelopeExtractsRealCascadeIDNotStreamID(t *testing.T) {
	t.Setenv("MULTIGRAVITY_DATA_DIR", t.TempDir())
	draftsMu.Lock()
	draftsLoaded = false
	draftsPath = ""
	draftsGlobalRev = 0
	draftsStore = make(map[string]*RoamingDraft)
	draftsMu.Unlock()

	const (
		streamUUID       = "9d30cb89-1e81-4611-af70-6199fec34985"
		unrelatedStream  = "aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee"
		realCascadeID    = "13946c39-a613-47d0-8a8c-201a3c7b001f"
		errStreamUUID    = "dd8493d7-2170-40c9-ba83-05e8c83c20c8"
		errRealCascadeID = "ffde9c03-48e2-4c49-bdd1-eaa6f791bb12"
	)

	// Verify helper directly never confuses streamId with cascadeId
	jsonReq := `{"streamId":"` + streamUUID + `","type":"start","procedure":"/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage","stream":false,"headers":{"x-codeium-csrf-token":"tok"},"payload":{"cascadeId":"` + realCascadeID + `","items":[{"text":"queued screenshot msg"}],"deliveryStrategy":"MESSAGE_DELIVERY_STRATEGY_NEXT_INVOCATION"}}`
	if got := extractCascadeIDFromBinaryBody([]byte(jsonReq)); got != realCascadeID {
		t.Fatalf("extractCascadeIDFromBinaryBody(JSON envelope) = %q, want %q (must not return streamId)", got, realCascadeID)
	}
	partialWithoutCascadeID := `{"streamId":"` + streamUUID + `","type":"start","procedure":"/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage"}`
	if got := extractCascadeIDFromBinaryBody([]byte(partialWithoutCascadeID)); got != "" {
		t.Fatalf("extractCascadeIDFromBinaryBody(JSON envelope without cascadeId) = %q, want empty string", got)
	}

	upstreamSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upgrader := websocket.Upgrader{CheckOrigin: func(r *http.Request) bool { return true }}
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		for {
			mt, msg, err := conn.ReadMessage()
			if err != nil {
				return
			}
			sid := extractJSONStringField(msg, "streamId")
			if sid == errStreamUUID {
				// First emit an unrelated stream's OK end frame (must NOT pop errStreamUUID!)
				_ = conn.WriteMessage(mt, []byte(`{"streamId":"`+unrelatedStream+`","type":"end","statusCode":200}`))
				// Then emit error end frame for errStreamUUID
				_ = conn.WriteMessage(mt, []byte(`{"streamId":"`+errStreamUUID+`","type":"end","statusCode":500,"error":{"code":"internal","message":"boom"}}`))
				continue
			}
			// First emit unrelated stream error (must NOT abort streamUUID!)
			_ = conn.WriteMessage(mt, []byte(`{"streamId":"`+unrelatedStream+`","type":"end","statusCode":500,"error":{"code":"internal"}}`))
			// Then emit data + end for streamUUID
			_ = conn.WriteMessage(mt, []byte(`{"streamId":"`+streamUUID+`","type":"data","payload":{}}`))
			_ = conn.WriteMessage(mt, []byte(`{"streamId":"`+streamUUID+`","type":"end","statusCode":200}`))
		}
	}))
	defer upstreamSrv.Close()
	u, _ := url.Parse(upstreamSrv.URL)
	upstreamPort, _ := strconv.Atoi(u.Port())

	p := NewProxy(&stubDiscoverer{info: &inspector.InstanceInfo{
		PID:          2002,
		Port:         upstreamPort,
		CSRFToken:    "tok",
		DiscoveredAt: time.Now(),
		IsHealthy:    true,
	}})

	// Seed drafts with image attachments for both conversations
	_ = doDraftPut(t, p, map[string]any{
		"scopeKey":    "conv:" + realCascadeID,
		"baseRev":     0,
		"deviceId":    "d1",
		"text":        "queued screenshot msg",
		"attachments": []map[string]any{{"attachmentId": "0c1845a4698d0012", "kind": "image", "filename": "image.png", "mimeType": "image/png", "sizeBytes": 48335}},
	})
	_ = doDraftPut(t, p, map[string]any{
		"scopeKey":    "conv:" + errRealCascadeID,
		"baseRev":     0,
		"deviceId":    "d1",
		"text":        "must survive error",
		"attachments": []map[string]any{{"attachmentId": "f8aacba5879a0df7", "kind": "image", "filename": "err.png", "mimeType": "image/png", "sizeBytes": 12345}},
	})

	gw := httptest.NewServer(http.HandlerFunc(p.HandleWebSocket))
	defer gw.Close()
	client, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(gw.URL, "http")+"/connect-websocket", nil)
	if err != nil {
		t.Fatalf("dial gateway ws: %v", err)
	}
	defer client.Close()

	// 1. Error stream: unrelated OK end frame must NOT prematurely clear draft; error end frame preserves draft
	errReq := `{"streamId":"` + errStreamUUID + `","type":"start","procedure":"/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage","stream":false,"payload":{"cascadeId":"` + errRealCascadeID + `","items":[{"text":"must survive error"}]}}`
	if err := client.WriteMessage(websocket.TextMessage, []byte(errReq)); err != nil {
		t.Fatal(err)
	}
	_ = client.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, _, _ = client.ReadMessage()
	_, _, _ = client.ReadMessage()
	draftsMu.Lock()
	errDraft := cloneDraft(draftsStore["conv:"+errRealCascadeID])
	bogusErr := cloneDraft(draftsStore["conv:"+errStreamUUID])
	draftsMu.Unlock()
	if errDraft == nil || errDraft.Deleted || len(errDraft.Attachments) != 1 {
		t.Fatalf("errRealCascadeID draft must survive error with attachment intact, got %+v", errDraft)
	}
	if bogusErr != nil {
		t.Fatalf("ephemeral errStreamUUID must never get a tombstone, got %+v", bogusErr)
	}

	// 2. Success stream (queued message): unrelated error must NOT abort; data+end clears realCascadeID (and NOT streamUUID!)
	if err := client.WriteMessage(websocket.TextMessage, []byte(jsonReq)); err != nil {
		t.Fatal(err)
	}
	_, _, _ = client.ReadMessage()
	_, _, _ = client.ReadMessage()
	_, _, _ = client.ReadMessage()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		draftsMu.Lock()
		realDraft := cloneDraft(draftsStore["conv:"+realCascadeID])
		bogusStream := cloneDraft(draftsStore["conv:"+streamUUID])
		draftsMu.Unlock()
		if bogusStream != nil {
			t.Fatalf("ephemeral streamId %s must NEVER receive a sent tombstone", streamUUID)
		}
		if realDraft != nil && realDraft.Deleted && realDraft.DeletedReason == "sent" && len(realDraft.Attachments) == 0 {
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatalf("expected realCascadeID %s draft + image attachment to be tombstoned as sent", realCascadeID)
}

func TestHandleWebSocket_PrimingHTTPProbeAndE2EERPC(t *testing.T) {
	// Upstream healthy proxy
	pHealthy := NewProxy(&stubDiscoverer{info: &inspector.InstanceInfo{
		PID:          3001,
		Port:         44444,
		CSRFToken:    "tok",
		DiscoveredAt: time.Now(),
		IsHealthy:    true,
	}})

	// 1. Plain HTTP GET /connect-websocket (Antigravity Desktop Workbench wss:// priming fetch
	//    via E2EE RPC bufferedResponseWriter or HTTP/2 stream where Hijack() is unsupported) -> 204 No Content.
	reqGet := httptest.NewRequest(http.MethodGet, "/connect-websocket", nil)
	reqGet.Header.Set("Sec-Fetch-Mode", "no-cors")
	recGet := httptest.NewRecorder()
	pHealthy.HandleWebSocket(recGet, reqGet)
	if recGet.Code != http.StatusNoContent {
		t.Fatalf("plain GET /connect-websocket priming probe = %d (%q), want 204", recGet.Code, recGet.Body.String())
	}
	if cc := recGet.Header().Get("Cache-Control"); cc != "no-store" {
		t.Errorf("priming probe Cache-Control = %q, want no-store", cc)
	}

	// 2. Plain HTTP HEAD /connect-websocket -> 204 No Content.
	reqHead := httptest.NewRequest(http.MethodHead, "/connect-websocket", nil)
	recHead := httptest.NewRecorder()
	pHealthy.HandleWebSocket(recHead, reqHead)
	if recHead.Code != http.StatusNoContent {
		t.Fatalf("plain HEAD /connect-websocket = %d, want 204", recHead.Code)
	}

	// 3. Plain GET /connect-websocket arriving via E2EE decrypted RPC context -> 204 No Content.
	reqE2EE := httptest.NewRequest(http.MethodGet, "/connect-websocket", nil)
	reqE2EE = reqE2EE.WithContext(e2ee.WithE2EEDecrypted(reqE2EE.Context(), "dev-1"))
	recE2EE := httptest.NewRecorder()
	pHealthy.HandleWebSocket(recE2EE, reqE2EE)
	if recE2EE.Code != http.StatusNoContent {
		t.Fatalf("E2EE RPC priming GET /connect-websocket = %d (%q), want 204", recE2EE.Code, recE2EE.Body.String())
	}

	// 4. Synthetic Upgrade: websocket smuggled through buffered E2EE HTTP RPC -> 426 Upgrade Required (never 500 hijack).
	reqE2EEUpgrade := httptest.NewRequest(http.MethodGet, "/connect-websocket", nil)
	reqE2EEUpgrade.Header.Set("Upgrade", "websocket")
	reqE2EEUpgrade.Header.Set("Connection", "Upgrade")
	reqE2EEUpgrade = reqE2EEUpgrade.WithContext(e2ee.WithE2EEDecrypted(reqE2EEUpgrade.Context(), "dev-1"))
	recE2EEUpgrade := httptest.NewRecorder()
	pHealthy.HandleWebSocket(recE2EEUpgrade, reqE2EEUpgrade)
	if recE2EEUpgrade.Code != http.StatusUpgradeRequired {
		t.Fatalf("E2EE RPC Upgrade /connect-websocket = %d, want 426", recE2EEUpgrade.Code)
	}

	// 5. Non-GET/HEAD plain request -> 426 Upgrade Required.
	reqPost := httptest.NewRequest(http.MethodPost, "/connect-websocket", nil)
	recPost := httptest.NewRecorder()
	pHealthy.HandleWebSocket(recPost, reqPost)
	if recPost.Code != http.StatusUpgradeRequired {
		t.Fatalf("POST /connect-websocket = %d, want 426", recPost.Code)
	}

	// 6. Upstream unavailable -> 503 Service Unavailable (so Desktop Workbench priming health gate detects outage).
	pDown := NewProxy(&stubDiscoverer{info: nil})
	reqDown := httptest.NewRequest(http.MethodGet, "/connect-websocket", nil)
	recDown := httptest.NewRecorder()
	pDown.HandleWebSocket(recDown, reqDown)
	if recDown.Code != http.StatusServiceUnavailable {
		t.Fatalf("GET /connect-websocket when upstream down = %d, want 503", recDown.Code)
	}

	// 7. Real HTTP/1.1 fetch() against live httptest.Server must receive clean 204 (not hijacked 101!).
	gw := httptest.NewServer(http.HandlerFunc(pHealthy.HandleWebSocket))
	defer gw.Close()
	resp, err := gw.Client().Get(gw.URL + "/connect-websocket")
	if err != nil {
		t.Fatalf("live HTTP GET /connect-websocket failed (must not hijack plain fetch): %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("live HTTP GET /connect-websocket status = %d, want 204", resp.StatusCode)
	}
}

func TestConnectWebSocketSlashCommandLargeModelFacingTextClearsNewDraft(t *testing.T) {
	t.Setenv("MULTIGRAVITY_DATA_DIR", t.TempDir())
	draftsMu.Lock()
	draftsLoaded = false
	draftsPath = ""
	draftsGlobalRev = 0
	draftsStore = make(map[string]*RoamingDraft)
	draftsMu.Unlock()

	const (
		streamUUID    = "77777777-8888-4999-8aaa-bbbbbbbbbbbb"
		realCascadeID = "88888888-9999-4aaa-8bbb-cccccccccccc"
	)

	upstreamSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upgrader := websocket.Upgrader{CheckOrigin: func(r *http.Request) bool { return true }}
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		for {
			mt, msg, err := conn.ReadMessage()
			if err != nil {
				return
			}
			sid := extractJSONStringField(msg, "streamId")
			_ = conn.WriteMessage(mt, []byte(`{"streamId":"`+sid+`","type":"data","payload":{}}`))
			_ = conn.WriteMessage(mt, []byte(`{"streamId":"`+sid+`","type":"end","statusCode":200}`))
		}
	}))
	defer upstreamSrv.Close()
	u, _ := url.Parse(upstreamSrv.URL)
	upstreamPort, _ := strconv.Atoi(u.Port())

	p := NewProxy(&stubDiscoverer{info: &inspector.InstanceInfo{
		PID:          2099,
		Port:         upstreamPort,
		CSRFToken:    "tok",
		DiscoveredAt: time.Now(),
		IsHealthy:    true,
	}})

	_ = doDraftPut(t, p, map[string]any{
		"scopeKey":      "new:project:linepulse",
		"baseRev":       0,
		"deviceId":      "desk-1",
		"workspaceName": "LinePulse",
		"text":          "/release 6.3.1",
	})
	_ = doDraftPut(t, p, map[string]any{
		"scopeKey": "new:project:other",
		"baseRev":  0,
		"deviceId": "desk-1",
		"text":     "/release 6.3.2",
	})

	gw := httptest.NewServer(http.HandlerFunc(p.HandleWebSocket))
	defer gw.Close()
	client, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(gw.URL, "http")+"/connect-websocket", nil)
	if err != nil {
		t.Fatalf("dial gateway ws: %v", err)
	}
	defer client.Close()

	// 90 KB modelFacingText exceeds the old 64 KB cap before the trailing {"text":" 6.3.1"} item!
	hugeSkillPrompt := strings.Repeat("release-step ", 7000)
	jsonReq := `{"streamId":"` + streamUUID + `","type":"start","procedure":"/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage","stream":false,"payload":{"cascadeId":"` + realCascadeID + `","items":[{"item":{"slashCommand":{"info":{"name":"release","modelFacingText":"` + hugeSkillPrompt + `"}}}},{"text":" 6.3.1"}]}}`
	if err := client.WriteMessage(websocket.TextMessage, []byte(jsonReq)); err != nil {
		t.Fatal(err)
	}
	_ = client.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, _, _ = client.ReadMessage()
	_, _, _ = client.ReadMessage()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		draftsMu.Lock()
		lp := cloneDraft(draftsStore["new:project:linepulse"])
		other := cloneDraft(draftsStore["new:project:other"])
		draftsMu.Unlock()
		if lp != nil && lp.Deleted && lp.DeletedReason == "sent" {
			if other == nil || other.Deleted {
				t.Fatalf("unrelated '/release 6.3.2' draft must NOT be cleared, got %+v", other)
			}
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatal("expected new:project:linepulse '/release 6.3.1' draft to be tombstoned after 90KB WS slash command send")
}


