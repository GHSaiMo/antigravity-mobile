package relay

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/hashicorp/yamux"
)

func TestRelayServer_ClosesSessionOnUnsolicitedClientStream(t *testing.T) {
	const secret = "wave6-unsolicited-stream-secret-0123456789"
	const badDomain = "r-dead1111.relay.example"
	const goodDomain = "r-cafe2222.relay.example"

	srv, err := NewServer(ServerConfig{
		SigningSecret:       secret,
		ControlHosts:        []string{"ctl.relay.example"},
		AllowedSuffixes:     []string{".relay.example"},
		MaxStreamsPerTunnel: 32,
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	t.Cleanup(srv.Close)

	relayHTTP := httptest.NewServer(srv)
	t.Cleanup(relayHTTP.Close)

	badTok, err := SignToken(secret, TokenClaims{
		ShortID:   "dead1111",
		OwnerHash: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		Domain:    badDomain,
		Region:    "us",
	})
	if err != nil {
		t.Fatalf("SignToken bad: %v", err)
	}

	wsURL := "ws" + strings.TrimPrefix(relayHTTP.URL, "http") + TunnelUpgradePath
	hdr := http.Header{"Authorization": []string{"Bearer " + badTok}}
	cliWS, resp, err := websocket.DefaultDialer.Dial(wsURL, hdr)
	if err != nil {
		t.Fatalf("dial tunnel: %v", err)
	}
	if resp != nil && resp.Body != nil {
		_ = resp.Body.Close()
	}
	wsc := newWSNetConn(cliWS)
	defer wsc.Close()

	cliSess, err := yamux.Client(wsc, defaultYamuxConfig())
	if err != nil {
		t.Fatalf("yamux.Client: %v", err)
	}
	defer cliSess.Close()

	waitDeadline := time.Now().Add(3 * time.Second)
	for srv.ActiveTunnels() < 1 && time.Now().Before(waitDeadline) {
		time.Sleep(15 * time.Millisecond)
	}
	if srv.ActiveTunnels() != 1 {
		t.Fatalf("expected 1 active tunnel before attack, got %d", srv.ActiveTunnels())
	}

	// Malicious client attempts to open an unsolicited reverse yamux stream toward the relay server.
	st, err := cliSess.OpenStream()
	if err == nil {
		_, _ = st.Write(bytes.Repeat([]byte("A"), 4096))
		_ = st.Close()
	}

	select {
	case <-cliSess.CloseChan():
	case <-time.After(3 * time.Second):
		t.Fatal("relay server failed to close session after unsolicited client-initiated yamux stream")
	}

	waitDeadline = time.Now().Add(3 * time.Second)
	for (srv.ActiveTunnels() > 0 || srv.ActiveConns() > 0) && time.Now().Before(waitDeadline) {
		time.Sleep(15 * time.Millisecond)
	}
	if srv.ActiveTunnels() != 0 || srv.ActiveConns() != 0 {
		t.Fatalf("expected malicious tunnel cleaned up, got tunnels=%d conns=%d", srv.ActiveTunnels(), srv.ActiveConns())
	}

	// Verify a legitimate gateway using server-opened streams still works cleanly.
	goodTok, err := SignToken(secret, TokenClaims{
		ShortID:   "cafe2222",
		OwnerHash: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
		Domain:    goodDomain,
		Region:    "us",
	})
	if err != nil {
		t.Fatalf("SignToken good: %v", err)
	}
	streamLn := NewStreamListener()
	t.Cleanup(func() { _ = streamLn.Close() })
	gwSrv := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("healthy"))
		}),
	}
	go func() { _ = gwSrv.Serve(streamLn) }()
	t.Cleanup(func() { _ = gwSrv.Close() })

	pool, err := NewPoolProvider(PoolConfig{
		Nodes: []NodeConfig{{
			ID:        "node-1",
			Region:    "us",
			Endpoint:  wsURL,
			HealthURL: relayHTTP.URL + "/healthz",
			Subdomain: goodDomain,
			URL:       "https://" + goodDomain,
			Token:     goodTok,
		}},
		Listener:     streamLn,
		ConnsPerNode: 1,
	})
	if err != nil {
		t.Fatalf("NewPoolProvider: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := pool.Start(ctx); err != nil {
		t.Fatalf("pool.Start: %v", err)
	}
	defer pool.Stop()

	waitDeadline = time.Now().Add(3 * time.Second)
	for srv.ActiveTunnels() < 1 && time.Now().Before(waitDeadline) {
		time.Sleep(15 * time.Millisecond)
	}
	req, _ := http.NewRequest(http.MethodGet, relayHTTP.URL+"/ping", nil)
	req.Host = goodDomain
	pubResp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("proxied GET failed: %v", err)
	}
	body, _ := io.ReadAll(pubResp.Body)
	_ = pubResp.Body.Close()
	if pubResp.StatusCode != http.StatusOK || string(body) != "healthy" {
		t.Fatalf("legitimate tunnel proxy got status=%d body=%q, want 200 healthy", pubResp.StatusCode, string(body))
	}
}

func TestWSNetConn_RejectsNonBinaryFrameAndEnforcesReadLimit(t *testing.T) {
	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}

	t.Run("non-binary text frame rejected immediately", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			conn, err := upgrader.Upgrade(w, r, nil)
			if err != nil {
				return
			}
			defer conn.Close()
			_ = conn.WriteMessage(websocket.TextMessage, []byte("unexpected-text-flood"))
			time.Sleep(200 * time.Millisecond)
		}))
		defer srv.Close()

		cliWS, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http"), nil)
		if err != nil {
			t.Fatalf("dial ws: %v", err)
		}
		wsc := newWSNetConn(cliWS)
		defer wsc.Close()

		buf := make([]byte, 64)
		_, err = wsc.Read(buf)
		if err == nil {
			t.Fatal("expected error when receiving TextMessage on binary yamux wsNetConn")
		}
		if !strings.Contains(err.Error(), "non-binary") {
			t.Fatalf("expected non-binary protocol error, got: %v", err)
		}
	})

	t.Run("oversized binary frame hits read limit", func(t *testing.T) {
		oversized := make([]byte, wsMaxReadMessageBytes+1024)
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			conn, err := upgrader.Upgrade(w, r, nil)
			if err != nil {
				return
			}
			defer conn.Close()
			_ = conn.WriteMessage(websocket.BinaryMessage, oversized)
		}))
		defer srv.Close()

		cliWS, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http"), nil)
		if err != nil {
			t.Fatalf("dial ws: %v", err)
		}
		wsc := newWSNetConn(cliWS)
		defer wsc.Close()

		_, err = io.Copy(io.Discard, wsc)
		if !errors.Is(err, websocket.ErrReadLimit) {
			t.Fatalf("expected websocket.ErrReadLimit for oversized frame, got: %v", err)
		}
	})
}

func TestRelayServer_RejectsDuplicateCFConnectingIPHeader(t *testing.T) {
	_, loopbackNet, _ := net.ParseCIDR("127.0.0.0/8")
	const secret = "wave6-dup-cf-ip-secret-0123456789"
	const domain = "r-1234abcd.relay.example"

	srv, err := NewServer(ServerConfig{
		SigningSecret:     secret,
		ControlHosts:      []string{"ctl.relay.example"},
		AllowedSuffixes:   []string{".relay.example"},
		TrustedProxyCIDRs: []*net.IPNet{loopbackNet},
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	t.Cleanup(srv.Close)

	// 1. Direct unit check on extractClientIP: duplicate CF-Connecting-IP must fail closed to TCP peer IP.
	dupReq := httptest.NewRequest(http.MethodGet, "https://"+domain+"/healthz", nil)
	dupReq.RemoteAddr = "173.245.48.10:443"
	dupReq.Header.Set("CF-Ray", "8abc1234-SJC")
	dupReq.Header.Add("CF-Connecting-IP", "198.51.100.1")
	dupReq.Header.Add("CF-Connecting-IP", "198.51.100.2")
	if got := srv.extractClientIP(dupReq); got != "173.245.48.10" {
		t.Fatalf("extractClientIP with duplicate CF-Connecting-IP = %q, want peer IP 173.245.48.10", got)
	}

	// 2. End-to-end ReverseProxy.Rewrite check: duplicate CF-Connecting-IP must NOT be forwarded upstream.
	relayHTTP := httptest.NewServer(srv)
	t.Cleanup(relayHTTP.Close)

	tok, err := SignToken(secret, TokenClaims{
		ShortID:   "1234abcd",
		OwnerHash: "cccccccccccccccccccccccccccccccc",
		Domain:    domain,
		Region:    "us",
	})
	if err != nil {
		t.Fatalf("SignToken: %v", err)
	}

	streamLn := NewStreamListener()
	t.Cleanup(func() { _ = streamLn.Close() })
	gwSrv := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("X-Seen-CF-IP", r.Header.Get("CF-Connecting-IP"))
			w.WriteHeader(http.StatusOK)
		}),
	}
	go func() { _ = gwSrv.Serve(streamLn) }()
	t.Cleanup(func() { _ = gwSrv.Close() })

	wsURL := "ws" + strings.TrimPrefix(relayHTTP.URL, "http") + TunnelUpgradePath
	pool, err := NewPoolProvider(PoolConfig{
		Nodes: []NodeConfig{{
			ID:        "node-1",
			Region:    "us",
			Endpoint:  wsURL,
			HealthURL: relayHTTP.URL + "/healthz",
			Subdomain: domain,
			URL:       "https://" + domain,
			Token:     tok,
		}},
		Listener:     streamLn,
		ConnsPerNode: 1,
	})
	if err != nil {
		t.Fatalf("NewPoolProvider: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := pool.Start(ctx); err != nil {
		t.Fatalf("pool.Start: %v", err)
	}
	defer pool.Stop()

	waitDeadline := time.Now().Add(3 * time.Second)
	for srv.ActiveTunnels() < 1 && time.Now().Before(waitDeadline) {
		time.Sleep(15 * time.Millisecond)
	}

	reqDup, _ := http.NewRequest(http.MethodGet, relayHTTP.URL+"/check", nil)
	reqDup.Host = domain
	reqDup.Header.Set("CF-Ray", "8abc1234-SJC")
	reqDup.Header.Add("CF-Connecting-IP", "198.51.100.1")
	reqDup.Header.Add("CF-Connecting-IP", "198.51.100.2")
	respDup, err := http.DefaultClient.Do(reqDup)
	if err != nil {
		t.Fatalf("GET dup failed: %v", err)
	}
	_ = respDup.Body.Close()
	if got := respDup.Header.Get("X-Seen-CF-IP"); got != "" {
		t.Fatalf("upstream received CF-Connecting-IP=%q despite duplicate headers, want empty", got)
	}

	reqSingle, _ := http.NewRequest(http.MethodGet, relayHTTP.URL+"/check", nil)
	reqSingle.Host = domain
	reqSingle.Header.Set("CF-Ray", "8abc1234-SJC")
	reqSingle.Header.Set("CF-Connecting-IP", "198.51.100.9")
	respSingle, err := http.DefaultClient.Do(reqSingle)
	if err != nil {
		t.Fatalf("GET single failed: %v", err)
	}
	_ = respSingle.Body.Close()
	if got := respSingle.Header.Get("X-Seen-CF-IP"); got != "198.51.100.9" {
		t.Fatalf("upstream received CF-Connecting-IP=%q for single valid header, want 198.51.100.9", got)
	}
}

func TestRelayServer_NormalizeHostTrailingDotAndEmptyDomain(t *testing.T) {
	srv, err := NewServer(ServerConfig{
		SigningSecret: "wave6-host-norm-secret-0123456789",
		ControlHosts:  []string{"ctl.example.com."},
		ReservedHosts: []string{"admin.example.com."},
		// Empty AllowedSuffixes (BYO-Relay open mode) to verify empty domain guard too.
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	t.Cleanup(srv.Close)

	if srv.isDomainAllowed("admin.example.com") {
		t.Fatal("non-dotted domain must still be blocked when ReservedHosts contains trailing dot")
	}
	if srv.isDomainAllowed("ctl.example.com") {
		t.Fatal("non-dotted control host must still be blocked when ControlHosts contains trailing dot")
	}
	if srv.isDomainAllowed("") {
		t.Fatal("empty domain must never be allowed even when AllowedSuffixes is empty")
	}
	if !srv.isDomainAllowed("dev.example.com") {
		t.Fatal("ordinary non-reserved domain should be allowed")
	}

	// FQDN Host header with trailing dot must still route to control /healthz.
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "https://ctl.example.com./healthz", nil)
	req.Host = "ctl.example.com."
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("FQDN control host /healthz status = %d, want 200", rec.Code)
	}

	// Trailing-dot Origin header must still be rejected by allowedRelayCORSOrigin.
	if got := allowedRelayCORSOrigin("r-a1b2c3d4.usw1.multigravity.app", "https://r-a1b2c3d4.hk2.multigravity.app."); got != "" {
		t.Fatalf("allowedRelayCORSOrigin accepted trailing-dot origin: %q", got)
	}
	if got := allowedRelayCORSOrigin("r-a1b2c3d4.usw1.multigravity.app", "https://r-a1b2c3d4.hk2.multigravity.app"); got != "https://r-a1b2c3d4.hk2.multigravity.app" {
		t.Fatalf("allowedRelayCORSOrigin rejected valid sibling origin: %q", got)
	}
}

func TestPoolProbe_DoesNotFollowRedirects(t *testing.T) {
	var targetHits atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		targetHits.Add(1)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	}))
	defer target.Close()

	redirector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL+"/secret", http.StatusFound)
	}))
	defer redirector.Close()

	p, err := NewPoolProvider(PoolConfig{
		Nodes: []NodeConfig{{
			ID:        "redir-node",
			Region:    "us",
			Endpoint:  "ws://127.0.0.1:1/_mgy_tunnel",
			HealthURL: redirector.URL + "/healthz",
			Subdomain: "r-abcd1234.relay.example",
			URL:       "https://r-abcd1234.relay.example",
			Token:     "tok",
		}},
	})
	if err != nil {
		t.Fatalf("NewPoolProvider: %v", err)
	}

	_, ok := p.probeSingle(context.Background(), p.ActiveNode())
	if ok {
		t.Fatal("probeSingle must NOT treat 302 redirect as healthy")
	}
	if hits := targetHits.Load(); hits != 0 {
		t.Fatalf("probeSingle followed redirect %d times, want 0", hits)
	}
}

func TestRedactDialErr_StripsQueryAndUserinfo(t *testing.T) {
	raw := &url.Error{
		Op:  "Get",
		URL: "wss://alice:supersecret@relay.example.com/_mgy_tunnel?token=mgyr1.secret&conn=0#frag",
		Err: errors.New("connection refused"),
	}
	redacted := redactDialErr(raw)
	msg := redacted.Error()
	for _, forbidden := range []string{"alice", "supersecret", "mgyr1.secret", "token=", "#frag"} {
		if strings.Contains(msg, forbidden) {
			t.Fatalf("redacted error leaked %q: %s", forbidden, msg)
		}
	}
	if !strings.Contains(msg, "wss://relay.example.com/_mgy_tunnel") || !strings.Contains(msg, "connection refused") {
		t.Fatalf("redacted error lost diagnostic context: %s", msg)
	}
}
