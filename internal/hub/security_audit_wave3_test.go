package hub

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestApplyNodeHeaders_StripsSpoofedHubURLAndDynamicHopByHop(t *testing.T) {
	h, err := NewHub(Options{
		HubID:            "hub-hdr-sec",
		HubName:          "SecHub",
		Headless:         true,
		DataDir:          t.TempDir(),
		DisableDiscovery: true,
		AdvertiseURL:     "", // explicitly empty so spoofed X-Mgy-Hub-URL would survive if not stripped
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()

	src := http.Header{}
	src.Set(HeaderHubURL, "http://192.168.50.99:9999")
	src.Set(HeaderHubNodeID, "spoofed-node")
	src.Set(HeaderHubToken, "spoofed-tok")
	src.Set("Connection", "X-Dynamic-Hop, Keep-Alive")
	src.Set("X-Dynamic-Hop", "must-be-stripped")
	src.Set("X-Custom-Safe", "keep-me")

	dst := http.Header{}
	h.applyNodeHeaders(dst, src, NodeConfig{ID: "n1", Token: "real-node-token"})

	if got := dst.Get(HeaderHubURL); got != "" {
		t.Fatalf("spoofed %s leaked into upstream headers: %q", HeaderHubURL, got)
	}
	if got := dst.Get(HeaderHubNodeID); got != "" {
		t.Fatalf("spoofed %s leaked into upstream headers: %q", HeaderHubNodeID, got)
	}
	if got := dst.Get("X-Dynamic-Hop"); got != "" {
		t.Fatalf("RFC 7230 Connection-listed hop-by-hop header leaked: %q", got)
	}
	if got := dst.Get(HeaderHubToken); got != "real-node-token" {
		t.Fatalf("expected real node token, got %q", got)
	}
	if got := dst.Get("X-Custom-Safe"); got != "keep-me" {
		t.Fatalf("expected safe custom header preserved, got %q", got)
	}
}

func TestChallengeProofs_NeverExposesShortJoinCodeHMACOracle(t *testing.T) {
	h, err := NewHub(Options{
		HubID:            "hub-oracle-test",
		HubName:          "OracleHub",
		Secret:           "high-entropy-cluster-secret-0123456789abcdef",
		Headless:         true,
		DataDir:          t.TempDir(),
		DisableDiscovery: true,
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()

	if h.JoinCode() == "" {
		t.Fatal("expected Hub to have an active join code")
	}

	handler := h.WrapHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	req := httptest.NewRequest(http.MethodPost, "/api/v1/hub/register",
		strings.NewReader(`{"hub_challenge_nonce":"0123456789abcdef0123456789abcdef"}`))
	req.RemoteAddr = "192.168.50.88:55555"
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var resp RegisterNodeResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if resp.HubProofSecret == "" {
		t.Fatal("expected high-entropy HubProofSecret to be returned")
	}
	if resp.HubProofCode != "" {
		t.Fatalf("SECURITY VIOLATION: short join code HMAC oracle exposed in HubProofCode=%q", resp.HubProofCode)
	}
}

func TestSanitizeHubDisplayName_StripsANSIEscapeAndBiDi(t *testing.T) {
	raw := "\x1b]52;c;ZXZpbA==\x07\x1b[2JFake\r\n\u202eHub\tName"
	got := sanitizeHubDisplayName(raw)
	if strings.ContainsAny(got, "\x1b\x07\r\n\u202e") {
		t.Fatalf("sanitizeHubDisplayName left control/escape chars: %q", got)
	}
	if !strings.Contains(got, "Fake") || !strings.Contains(got, "Hub Name") {
		t.Fatalf("sanitizeHubDisplayName mangled printable name: %q", got)
	}
}

func TestHubWSBridge_EchoesNegotiatedSubprotocol(t *testing.T) {
	upgrader := websocket.Upgrader{
		CheckOrigin:  func(*http.Request) bool { return true },
		Subprotocols: []string{"mgy-v1"},
	}
	remoteNode := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		mt, msg, err := conn.ReadMessage()
		if err != nil {
			return
		}
		_ = conn.WriteMessage(mt, msg)
	}))
	defer remoteNode.Close()

	h, err := NewHub(Options{
		HubID:            "hub-ws-proto",
		HubName:          "ProtoHub",
		Headless:         true,
		DataDir:          t.TempDir(),
		DisableDiscovery: true,
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()

	node := NodeConfig{
		ID:      "node-ws-1",
		Name:    "NodeWS",
		BaseURL: remoteNode.URL,
		Token:   "tok-ws",
		Enabled: true,
	}

	hubSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.bridgeWSToNode(w, r, node, "/gateway/events")
	}))
	defer hubSrv.Close()

	dialer := websocket.Dialer{
		Subprotocols:     []string{"mgy-v1", "fallback"},
		HandshakeTimeout: 3 * time.Second,
	}
	wsURL := "ws" + strings.TrimPrefix(hubSrv.URL, "http") + "/gateway/events"
	conn, resp, err := dialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial hub ws bridge: %v", err)
	}
	defer conn.Close()
	if resp != nil && resp.Body != nil {
		_ = resp.Body.Close()
	}
	if got := conn.Subprotocol(); got != "mgy-v1" {
		t.Fatalf("negotiated subprotocol = %q, want mgy-v1", got)
	}
	if err := conn.WriteMessage(websocket.TextMessage, []byte("ping")); err != nil {
		t.Fatalf("write: %v", err)
	}
	_, echoed, err := conn.ReadMessage()
	if err != nil || !bytes.Equal(echoed, []byte("ping")) {
		t.Fatalf("read echoed: %q err=%v", echoed, err)
	}
}
