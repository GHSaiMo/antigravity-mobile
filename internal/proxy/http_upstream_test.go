package proxy

import (
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/localtls"

	"github.com/gorilla/websocket"
)

type staticDiscoverer struct {
	info *inspector.InstanceInfo
}

func (s *staticDiscoverer) Current() *inspector.InstanceInfo { return s.info }
func (s *staticDiscoverer) Scan() *inspector.InstanceInfo    { return s.info }
func (s *staticDiscoverer) Start()                           {}
func (s *staticDiscoverer) Stop()                            {}
func (s *staticDiscoverer) OnUpdate(func(inspector.InstanceInfo)) {
}

func TestProxy_HTTPOnlyUpstream_RPCReverseProxyAndWS(t *testing.T) {
	const csrf = "http-only-csrf-token"

	wsUpgrader := websocket.Upgrader{
		CheckOrigin: func(r *http.Request) bool { return true },
	}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-codeium-csrf-token") != csrf {
			http.Error(w, "missing csrf", http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/exa.language_server_pb.LanguageServerService/GetUserStatus":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"userStatus":{"email":"cli-user@example.com","name":"CLI User"}}`))
		case "/exa.language_server_pb.LanguageServerService/GetStatus":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"ok":true}`))
		case "/voice/health":
			http.NotFound(w, r)
		case "/connect-websocket":
			c, err := wsUpgrader.Upgrade(w, r, nil)
			if err != nil {
				return
			}
			defer c.Close()
			mt, msg, err := c.ReadMessage()
			if err != nil {
				return
			}
			_ = c.WriteMessage(mt, append([]byte("echo:"), msg...))
		default:
			http.NotFound(w, r)
		}
	}))
	defer upstream.Close()

	u, err := url.Parse(upstream.URL)
	if err != nil {
		t.Fatalf("parse upstream url: %v", err)
	}
	_, portStr, err := net.SplitHostPort(u.Host)
	if err != nil {
		t.Fatalf("split host port: %v", err)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		t.Fatalf("atoi port: %v", err)
	}

	info := inspector.InstanceInfo{
		PID:       98765,
		Port:      port,
		Scheme:    "http",
		CSRFToken: csrf,
		IsHealthy: true,
		IsCLI:     true,
		Version:   "2.41.1",
	}

	p := NewProxy(&staticDiscoverer{info: &info})
	t.Cleanup(p.Shutdown)
	p.updateUpstream(info)

	if got := p.ActiveUpstreamScheme(); got != "http" {
		t.Fatalf("expected ActiveUpstreamScheme=http, got %q", got)
	}
	if got := p.UpstreamBaseURL(port); got != "http://127.0.0.1:"+portStr {
		t.Fatalf("unexpected UpstreamBaseURL: %s", got)
	}
	if got := p.upstreamWSURL(port, "/connect-websocket"); got != "ws://127.0.0.1:"+portStr+"/connect-websocket" {
		t.Fatalf("unexpected upstreamWSURL: %s", got)
	}

	// 1. Direct RPC over plain HTTP
	email, name, err := p.GetActiveUserStatus()
	if err != nil {
		t.Fatalf("GetActiveUserStatus failed over HTTP: %v", err)
	}
	if email != "cli-user@example.com" || name != "CLI User" {
		t.Fatalf("unexpected user status: email=%q name=%q", email, name)
	}

	// 2. Reverse proxy passthrough over plain HTTP
	req := httptest.NewRequest(http.MethodPost, "/exa.language_server_pb.LanguageServerService/GetStatus", strings.NewReader("{}"))
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"ok":true`) {
		t.Fatalf("expected 200 OK from HTTP reverse proxy, got %d body=%s", rec.Code, rec.Body.String())
	}

	// 3. Voice health probe over plain HTTP (404 -> voiceRelayDisabled)
	probeClient := &http.Client{Transport: localtls.NewLoopbackTransport(), Timeout: 2 * time.Second}
	if res := defaultProbeVoiceRelay(probeClient, port, csrf); res != voiceRelayDisabled {
		t.Fatalf("expected voiceRelayDisabled for HTTP 404 /voice/health, got %v", res)
	}

	// 4. WebSocket proxy dialing ws:// upstream
	gwSrv := httptest.NewServer(http.HandlerFunc(p.HandleWebSocket))
	defer gwSrv.Close()
	wsURL := "ws" + strings.TrimPrefix(gwSrv.URL, "http") + "/connect-websocket"
	clientConn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial gateway ws failed: %v", err)
	}
	defer clientConn.Close()
	if err := clientConn.WriteMessage(websocket.TextMessage, []byte("ping-http-cli")); err != nil {
		t.Fatalf("write ws message: %v", err)
	}
	_, reply, err := clientConn.ReadMessage()
	if err != nil {
		t.Fatalf("read ws reply: %v", err)
	}
	if string(reply) != "echo:ping-http-cli" {
		t.Fatalf("unexpected ws reply: %q", string(reply))
	}
}
