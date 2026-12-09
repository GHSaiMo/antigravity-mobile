package relay

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestIsWebSocketUpgradeTightenedAndBodyLimitAndSSEAndWS(t *testing.T) {
	// 1. Unit checks on isWebSocketUpgrade.
	postUpgrade := httptest.NewRequest(http.MethodPost, "/api/upload", strings.NewReader("payload"))
	postUpgrade.Header.Set("Upgrade", "websocket")
	postUpgrade.Header.Set("Connection", "Upgrade")
	postUpgrade.Header.Set("Sec-WebSocket-Version", "13")
	postUpgrade.Header.Set("Sec-WebSocket-Key", "dGhlIHNhbXBsZSBub25jZQ==")
	if isWebSocketUpgrade(postUpgrade) {
		t.Fatalf("POST with Upgrade: websocket must NOT be treated as WS upgrade")
	}

	chunkedGet := httptest.NewRequest(http.MethodGet, "/ws", nil)
	chunkedGet.TransferEncoding = []string{"chunked"}
	chunkedGet.Header.Set("Upgrade", "websocket")
	chunkedGet.Header.Set("Connection", "Upgrade")
	chunkedGet.Header.Set("Sec-WebSocket-Version", "13")
	chunkedGet.Header.Set("Sec-WebSocket-Key", "dGhlIHNhbXBsZSBub25jZQ==")
	if isWebSocketUpgrade(chunkedGet) {
		t.Fatalf("GET with chunked Transfer-Encoding must NOT be treated as WS upgrade")
	}

	missingKey := httptest.NewRequest(http.MethodGet, "/ws", nil)
	missingKey.Header.Set("Upgrade", "websocket")
	missingKey.Header.Set("Connection", "Upgrade")
	missingKey.Header.Set("Sec-WebSocket-Version", "13")
	if isWebSocketUpgrade(missingKey) {
		t.Fatalf("GET missing Sec-WebSocket-Key must NOT be treated as WS upgrade")
	}

	validWS := httptest.NewRequest(http.MethodGet, "/gateway/events", nil)
	validWS.Header.Set("Upgrade", "websocket")
	validWS.Header.Set("Connection", "keep-alive, Upgrade")
	validWS.Header.Set("Sec-WebSocket-Version", "13")
	validWS.Header.Set("Sec-WebSocket-Key", "dGhlIHNhbXBsZSBub25jZQ==")
	if !isWebSocketUpgrade(validWS) {
		t.Fatalf("valid RFC 6455 GET WebSocket upgrade should be recognized")
	}

	// 2. End-to-end relay check:
	//    (a) Spoofed POST with Upgrade: websocket still enforces MaxRequestBodyBytes (413).
	//    (b) Genuine SSE stream (text/event-stream) streams cleanly.
	//    (c) Genuine WebSocket upgrade exchanges frames cleanly.
	const secret = "phase2-relay-secret-0123456789abcdef"
	const domain = "r-a1b2c3d4.test.relay.local"

	srv, err := NewServer(ServerConfig{
		SigningSecret:       secret,
		ControlHosts:        []string{"ctl.test.relay.local"},
		AllowedSuffixes:     []string{".test.relay.local"},
		MaxRequestBodyBytes: 128,
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	defer srv.Close()

	relayHTTP := httptest.NewServer(srv)
	defer relayHTTP.Close()

	// Upstream gateway served locally.
	wsUpgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	gwMux := http.NewServeMux()
	gwMux.HandleFunc("/upload", func(w http.ResponseWriter, r *http.Request) {
		b, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusRequestEntityTooLarge)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = fmt.Fprintf(w, "got:%d", len(b))
	})
	gwMux.HandleFunc("/gateway/sse", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.WriteHeader(http.StatusOK)
		fl, _ := w.(http.Flusher)
		for i := 1; i <= 2; i++ {
			_, _ = fmt.Fprintf(w, "data: event-%d\n\n", i)
			if fl != nil {
				fl.Flush()
			}
			time.Sleep(25 * time.Millisecond)
		}
	})
	gwMux.HandleFunc("/gateway/ws", func(w http.ResponseWriter, r *http.Request) {
		c, err := wsUpgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer c.Close()
		mt, msg, err := c.ReadMessage()
		if err == nil {
			_ = c.WriteMessage(mt, append([]byte("echo:"), msg...))
		}
	})
	gwSrv := httptest.NewServer(gwMux)
	defer gwSrv.Close()
	localAddr := strings.TrimPrefix(gwSrv.URL, "http://")

	tok, err := SignToken(secret, TokenClaims{
		ShortID:   "a1b2c3d4",
		OwnerHash: "0123456789abcdef0123456789abcdef",
		Domain:    domain,
		Region:    "us",
	})
	if err != nil {
		t.Fatalf("SignToken: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	wsCtlURL := "ws" + strings.TrimPrefix(relayHTTP.URL, "http") + TunnelUpgradePath
	client, err := NewClient(ClientConfig{
		RelayEndpoint: wsCtlURL,
		Token:         tok,
		LocalAddr:     localAddr,
		PublicURL:     "https://" + domain,
		Subdomain:     domain,
	})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	if err := client.Start(ctx); err != nil {
		t.Fatalf("client.Start: %v", err)
	}
	defer client.Stop()

	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		if srv.ActiveTunnels() > 0 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if srv.ActiveTunnels() == 0 {
		t.Fatalf("tunnel did not connect in time")
	}

	// (a) Spoofed POST with Upgrade: websocket + >128B body must fail with 413.
	spoofReq, _ := http.NewRequest(http.MethodPost, relayHTTP.URL+"/upload", bytes.NewReader(bytes.Repeat([]byte("A"), 512)))
	spoofReq.Host = domain
	spoofReq.Header.Set("Upgrade", "websocket")
	spoofReq.Header.Set("Connection", "Upgrade")
	spoofReq.Header.Set("Sec-WebSocket-Version", "13")
	spoofReq.Header.Set("Sec-WebSocket-Key", "dGhlIHNhbXBsZSBub25jZQ==")
	spoofResp, err := http.DefaultClient.Do(spoofReq)
	if err != nil {
		t.Fatalf("spoofed POST failed: %v", err)
	}
	_ = spoofResp.Body.Close()
	if spoofResp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413 for oversized POST with spoofed Upgrade header, got %d", spoofResp.StatusCode)
	}

	// (b) Legitimate SSE stream works cleanly.
	sseReq, _ := http.NewRequest(http.MethodGet, relayHTTP.URL+"/gateway/sse", nil)
	sseReq.Host = domain
	sseReq.Header.Set("Accept", "text/event-stream")
	sseResp, err := http.DefaultClient.Do(sseReq)
	if err != nil {
		t.Fatalf("SSE request failed: %v", err)
	}
	defer sseResp.Body.Close()
	if sseResp.StatusCode != http.StatusOK {
		t.Fatalf("SSE expected 200, got %d", sseResp.StatusCode)
	}
	var lines []string
	sc := bufio.NewScanner(sseResp.Body)
	for sc.Scan() {
		if txt := sc.Text(); strings.HasPrefix(txt, "data: ") {
			lines = append(lines, txt)
		}
	}
	if len(lines) != 2 || lines[0] != "data: event-1" || lines[1] != "data: event-2" {
		t.Fatalf("unexpected SSE stream events: %v", lines)
	}

	// (c) Legitimate WebSocket upgrade works cleanly.
	wsHeaders := http.Header{"Host": []string{domain}}
	wsConn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(relayHTTP.URL, "http")+"/gateway/ws", wsHeaders)
	if err != nil {
		t.Fatalf("WebSocket dial through relay failed: %v", err)
	}
	defer wsConn.Close()
	if err := wsConn.WriteMessage(websocket.TextMessage, []byte("ping-ws")); err != nil {
		t.Fatalf("WS write failed: %v", err)
	}
	_, echoMsg, err := wsConn.ReadMessage()
	if err != nil {
		t.Fatalf("WS read failed: %v", err)
	}
	if string(echoMsg) != "echo:ping-ws" {
		t.Fatalf("unexpected WS echo: %q", string(echoMsg))
	}
}

func TestStreamListenerConcurrentEnqueueAndClose(t *testing.T) {
	for iter := 0; iter < 40; iter++ {
		ln := NewStreamListener()
		ln.enqueueTimeout = 20 * time.Millisecond
		var wg sync.WaitGroup
		for i := 0; i < 8; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				c1, c2 := net.Pipe()
				defer c2.Close()
				_ = ln.EnqueueContext(context.Background(), c1)
			}()
		}
		_ = ln.Close()
		wg.Wait()
	}
}

func TestRelayServerSIDStatsHardCapAndOfflineAutoHealPinning(t *testing.T) {
	srv, err := NewServer(ServerConfig{
		SigningSecret: "cap-test-secret-0123456789abcdef",
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	defer srv.Close()

	// Insert beyond maxSIDQuotaEntries and verify hard cap is enforced.
	for i := 0; i < maxSIDQuotaEntries+25; i++ {
		key := fmt.Sprintf("sid-%06d", i)
		_ = srv.getOrCreateSIDQuota(key, key)
	}
	srv.sidStatsMu.Lock()
	gotLen := len(srv.sidStats)
	srv.sidStatsMu.Unlock()
	if gotLen > maxSIDQuotaEntries {
		t.Fatalf("sidStats exceeded hard cap: got %d > %d", gotLen, maxSIDQuotaEntries)
	}

	// Verify offline auto-heal HTML checks e2ee_pub pinning and has no fmt.Sprintf artifacts.
	rr := httptest.NewRecorder()
	writeOfflineAutoHealHTML(rr, "a1b2c3d4", "r-a1b2c3d4.tw2.multigravity.app")
	body := rr.Body.String()
	for _, want := range []string{"agy_e2ee_pinned_pub", "publicKeysEqual", "e2ee_pub", "PORTAL_URL"} {
		if !strings.Contains(body, want) {
			t.Errorf("writeOfflineAutoHealHTML missing %q", want)
		}
	}
	if strings.Contains(body, "%!") {
		t.Fatalf("writeOfflineAutoHealHTML contains broken fmt.Sprintf verb: %s", body)
	}
}
