package relay

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

type deadlineRecordingResponseWriter struct {
	httptest.ResponseRecorder
	mu             sync.Mutex
	readDeadlines  []time.Time
	writeDeadlines []time.Time
}

func (w *deadlineRecordingResponseWriter) SetReadDeadline(d time.Time) error {
	w.mu.Lock()
	w.readDeadlines = append(w.readDeadlines, d)
	w.mu.Unlock()
	return nil
}

func (w *deadlineRecordingResponseWriter) SetWriteDeadline(d time.Time) error {
	w.mu.Lock()
	w.writeDeadlines = append(w.writeDeadlines, d)
	w.mu.Unlock()
	return nil
}

func TestRelayServer_TrustedProxyPeerStrictCloudflareOnly(t *testing.T) {
	srv, err := NewServer(ServerConfig{
		ControlHosts:    []string{"ctl.relay.example"},
		AllowedSuffixes: []string{".relay.example"},
		SigningSecret:   "0123456789abcdef0123456789abcdef",
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	t.Cleanup(srv.Close)

	// 1. Loopback and RFC1918 peers must NOT be implicitly trusted when not in TrustedProxyCIDRs.
	for _, peer := range []string{"127.0.0.1:4444", "10.0.0.8:4444", "192.168.1.9:4444"} {
		if srv.isTrustedProxyPeer(peer) {
			t.Fatalf("peer %s must NOT be implicitly trusted without TrustedProxyCIDRs", peer)
		}
		req := httptest.NewRequest(http.MethodGet, "https://ctl.relay.example/healthz", nil)
		req.RemoteAddr = peer
		req.Header.Set("CF-Connecting-IP", "198.51.100.77")
		req.Header.Set("CF-Ray", "8abc1234-SJC")
		hostOnly, _, _ := net.SplitHostPort(peer)
		if got := srv.extractClientIP(req); got != hostOnly {
			t.Fatalf("extractClientIP(%s) = %q, want peer IP %q (must ignore spoofed CF headers)", peer, got, hostOnly)
		}
	}

	// 2. Cloudflare edge IP is trusted ONLY when CF-Ray is present.
	cfNoRay := httptest.NewRequest(http.MethodGet, "https://ctl.relay.example/healthz", nil)
	cfNoRay.RemoteAddr = "173.245.48.10:443"
	cfNoRay.Header.Set("CF-Connecting-IP", "198.51.100.88")
	if got := srv.extractClientIP(cfNoRay); got != "173.245.48.10" {
		t.Fatalf("extractClientIP(CF peer without CF-Ray) = %q, want peer IP 173.245.48.10", got)
	}

	cfWithRay := httptest.NewRequest(http.MethodGet, "https://ctl.relay.example/healthz", nil)
	cfWithRay.RemoteAddr = "173.245.48.10:443"
	cfWithRay.Header.Set("CF-Connecting-IP", "198.51.100.88")
	cfWithRay.Header.Set("CF-Ray", "8abc1234-SJC")
	if got := srv.extractClientIP(cfWithRay); got != "198.51.100.88" {
		t.Fatalf("extractClientIP(CF peer with CF-Ray) = %q, want 198.51.100.88", got)
	}
}

func TestRelayServer_BodylessGETDoesNotSetFiniteConnReadDeadline(t *testing.T) {
	srv, err := NewServer(ServerConfig{
		ControlHosts:    []string{"ctl.relay.example"},
		AllowedSuffixes: []string{".relay.example"},
		SigningSecret:   "0123456789abcdef0123456789abcdef",
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	t.Cleanup(srv.Close)

	// 1. Bodyless GET /healthz must NOT set a finite read deadline (protects HTTP/1.1 backgroundRead).
	recGET := &deadlineRecordingResponseWriter{ResponseRecorder: *httptest.NewRecorder()}
	reqGET := httptest.NewRequest(http.MethodGet, "https://ctl.relay.example/healthz", nil)
	reqGET.Body = http.NoBody
	srv.ServeHTTP(recGET, reqGET)
	if recGET.Code != http.StatusOK {
		t.Fatalf("GET /healthz status = %d, want 200", recGET.Code)
	}
	recGET.mu.Lock()
	for _, dl := range recGET.readDeadlines {
		if !dl.IsZero() {
			recGET.mu.Unlock()
			t.Fatalf("bodyless GET must not set a finite conn read deadline, got %v", dl)
		}
	}
	recGET.mu.Unlock()

	// 2. Body-bearing POST must set bounded request AND bounded drain read deadlines (never zero).
	recPOST := &deadlineRecordingResponseWriter{ResponseRecorder: *httptest.NewRecorder()}
	reqPOST := httptest.NewRequest(http.MethodPost, "https://ctl.relay.example/healthz", strings.NewReader("ignored-body"))
	srv.ServeHTTP(recPOST, reqPOST)
	recPOST.mu.Lock()
	readDLs := append([]time.Time(nil), recPOST.readDeadlines...)
	recPOST.mu.Unlock()
	if len(readDLs) < 2 {
		t.Fatalf("expected at least 2 read deadline calls (request + bounded drain) for body-bearing request, got %d", len(readDLs))
	}
	for i, dl := range readDLs {
		if dl.IsZero() {
			t.Fatalf("read deadline[%d] for body-bearing request must stay bounded (non-zero)", i)
		}
	}
}

func TestWSNetConn_CloseDoesNotBlockWhileWriteMuHeld(t *testing.T) {
	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	srvDone := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		<-srvDone
	}))
	t.Cleanup(func() {
		close(srvDone)
		srv.Close()
	})

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")
	clientWS, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("ws dial: %v", err)
	}
	wsc := newWSNetConnWithOptions(clientWS, wsConnOptions{
		writeWait: 5 * time.Second,
		pongWait:  5 * time.Second,
	})

	// Simulate a stalled Write/sendPing holding writeMu.
	wsc.writeMu.Lock()
	closedCh := make(chan error, 1)
	go func() {
		closedCh <- wsc.Close()
	}()

	select {
	case <-closedCh:
		// Success: Close did not block on writeMu.
	case <-time.After(500 * time.Millisecond):
		wsc.writeMu.Unlock()
		t.Fatal("wsNetConn.Close() deadlocked/blocked while writeMu was held")
	}
	wsc.writeMu.Unlock()

	if !wsc.closed.Load() {
		t.Fatal("expected wsc.closed to be true after Close()")
	}
}

func TestPoolProvider_MultiConnRapidPostUpgradeDisconnectsFailOver(t *testing.T) {
	// Node 1 accepts HTTP 101 WS upgrades (and responds 200 to /healthz) but drops the WS immediately.
	// With ConnsPerNode >= 2, runNodeEpoch must NOT reset allDownFailures on HTTP 101 and must fail over.
	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	var badUpgrades atomic.Int32
	badNode := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"status":"ok"}`))
			return
		}
		respHdr := http.Header{}
		respHdr.Set(HeaderPoolMaxConns, "2")
		conn, err := upgrader.Upgrade(w, r, respHdr)
		if err != nil {
			return
		}
		badUpgrades.Add(1)
		_ = conn.Close()
	}))
	t.Cleanup(badNode.Close)

	wsURL := "ws" + strings.TrimPrefix(badNode.URL, "http") + "/_mgy_tunnel"
	node := NodeConfig{
		ID:        "bad-node",
		Region:    "test",
		Endpoint:  wsURL,
		HealthURL: badNode.URL + "/healthz",
		Subdomain: "r-deadbeef.relay.example",
		URL:       "https://r-deadbeef.relay.example",
		Token:     "tok",
	}

	p, err := NewPoolProvider(PoolConfig{
		Nodes:        []NodeConfig{node},
		ConnsPerNode: 2,
		LocalAddr:    "127.0.0.1:1",
	})
	if err != nil {
		t.Fatalf("NewPoolProvider: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()

	// Run a single multi-conn node epoch directly: rapid post-upgrade disconnects must trigger
	// outage failover and return well before the 12s context deadline.
	done := make(chan bool, 1)
	go func() {
		outage, _ := p.runNodeEpoch(ctx, node)
		done <- outage
	}()

	select {
	case outage := <-done:
		if !outage {
			t.Fatalf("expected multi-conn runNodeEpoch to report outage=true after rapid post-upgrade disconnects (upgrades=%d)", badUpgrades.Load())
		}
	case <-ctx.Done():
		t.Fatalf("multi-conn runNodeEpoch failed to trigger failover on rapid post-upgrade disconnects (upgrades=%d)", badUpgrades.Load())
	}
}
