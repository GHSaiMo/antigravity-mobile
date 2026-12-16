package e2ee

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestHandleWS_SendsCloseFrameOnDecryptFailure(t *testing.T) {
	key := make([]byte, KeySize)
	for i := range key {
		key[i] = byte(i + 1)
	}
	const devID = "dev-decrypt-close"

	// Local inner WS echo target
	inner := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		up := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
		conn, err := up.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	}))
	defer inner.Close()

	h := &Handler{
		LookupKey: func(id string) ([]byte, bool) {
			if id == devID {
				return key, true
			}
			return nil, false
		},
		LocalWSAddr: func() string {
			return strings.TrimPrefix(inner.URL, "http://")
		},
	}

	outerSrv := httptest.NewServer(http.HandlerFunc(h.HandleWS))
	defer outerSrv.Close()

	wsURL := "ws" + strings.TrimPrefix(outerSrv.URL, "http") + "/api/v1/e2ee/ws?d=" + devID
	client, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial outer ws: %v", err)
	}
	defer client.Close()

	// Send valid encrypted Frame 0
	openRaw, _ := json.Marshal(WSOpenFrame{Path: "/gateway/events"})
	frame0, err := Encrypt(key, openRaw, FrameAAD(devID, "ws-open"))
	if err != nil {
		t.Fatal(err)
	}
	if err := client.WriteMessage(websocket.BinaryMessage, frame0); err != nil {
		t.Fatal(err)
	}

	// Send corrupted ciphertext frame -> server MUST emit a WebSocket ClosePolicyViolation frame with reason
	if err := client.WriteMessage(websocket.BinaryMessage, []byte("corrupted-ciphertext-not-valid-aesgcm")); err != nil {
		t.Fatal(err)
	}

	_ = client.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, _, err = client.ReadMessage()
	ce, ok := err.(*websocket.CloseError)
	if !ok {
		t.Fatalf("expected WebSocket CloseError on decrypt failure, got %T (%v)", err, err)
	}
	if ce.Code != websocket.ClosePolicyViolation || ce.Text != "e2ee_decrypt_failed" {
		t.Fatalf("expected ClosePolicyViolation/e2ee_decrypt_failed, got %d/%q", ce.Code, ce.Text)
	}
}

func TestHandleWS_DisconnectDeviceAndAllWS(t *testing.T) {
	keyA := make([]byte, KeySize)
	keyB := make([]byte, KeySize)
	for i := range keyA {
		keyA[i] = byte(i + 1)
		keyB[i] = byte(i + 101)
	}

	inner := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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
			if err := conn.WriteMessage(mt, data); err != nil {
				return
			}
		}
	}))
	defer inner.Close()

	h := &Handler{
		LookupKey: func(id string) ([]byte, bool) {
			switch id {
			case "dev-a":
				return keyA, true
			case "dev-b":
				return keyB, true
			default:
				return nil, false
			}
		},
		LocalWSAddr: func() string {
			return strings.TrimPrefix(inner.URL, "http://")
		},
	}

	outerSrv := httptest.NewServer(http.HandlerFunc(h.HandleWS))
	defer outerSrv.Close()

	dialAuthed := func(devID string, key []byte) *websocket.Conn {
		t.Helper()
		wsURL := "ws" + strings.TrimPrefix(outerSrv.URL, "http") + "/api/v1/e2ee/ws?d=" + devID
		c, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
		if err != nil {
			t.Fatalf("dial %s: %v", devID, err)
		}
		openRaw, _ := json.Marshal(WSOpenFrame{Path: "/gateway/events"})
		frame0, err := Encrypt(key, openRaw, FrameAAD(devID, "ws-open"))
		if err != nil {
			t.Fatal(err)
		}
		if err := c.WriteMessage(websocket.BinaryMessage, frame0); err != nil {
			t.Fatal(err)
		}
		// Send one echo frame to guarantee HandleWS finished Frame 0 + registration + loopback dial.
		plain := append([]byte{byte(websocket.TextMessage)}, []byte("ping-"+devID)...)
		enc, err := Encrypt(key, plain, FrameAAD(devID, "ws-c2s"))
		if err != nil {
			t.Fatal(err)
		}
		if err := c.WriteMessage(websocket.BinaryMessage, enc); err != nil {
			t.Fatal(err)
		}
		_ = c.SetReadDeadline(time.Now().Add(2 * time.Second))
		_, gotEnc, err := c.ReadMessage()
		if err != nil {
			t.Fatalf("read echo %s: %v", devID, err)
		}
		gotPlain, err := Decrypt(key, gotEnc, FrameAAD(devID, "ws-s2c"))
		if err != nil || string(gotPlain[1:]) != "ping-"+devID {
			t.Fatalf("unexpected echo for %s: %q err=%v", devID, string(gotPlain), err)
		}
		return c
	}

	connA := dialAuthed("dev-a", keyA)
	defer connA.Close()
	connB := dialAuthed("dev-b", keyB)
	defer connB.Close()

	// DisconnectDevice("dev-a") must close connA while leaving connB intact.
	h.DisconnectDevice("dev-a")
	_ = connA.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, _, err := connA.ReadMessage(); err == nil {
		t.Fatalf("expected connA to be closed after DisconnectDevice")
	}

	plainB := append([]byte{byte(websocket.TextMessage)}, []byte("still-alive")...)
	encB, err := Encrypt(keyB, plainB, FrameAAD("dev-b", "ws-c2s"))
	if err != nil {
		t.Fatal(err)
	}
	if err := connB.WriteMessage(websocket.BinaryMessage, encB); err != nil {
		t.Fatalf("write to surviving connB failed: %v", err)
	}
	_ = connB.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, gotB, err := connB.ReadMessage()
	if err != nil {
		t.Fatalf("expected connB to stay alive after revoking dev-a, got err=%v", err)
	}
	if decB, err := Decrypt(keyB, gotB, FrameAAD("dev-b", "ws-s2c")); err != nil || string(decB[1:]) != "still-alive" {
		t.Fatalf("unexpected connB echo: %q err=%v", string(decB), err)
	}

	// DisconnectAllWS() must close remaining connB.
	h.DisconnectAllWS()
	_ = connB.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, _, err := connB.ReadMessage(); err == nil {
		t.Fatalf("expected connB to be closed after DisconnectAllWS")
	}

	// Shutdown() must close active E2EE WS connections with CloseGoingAway (1001) instead of PolicyViolation.
	connC := dialAuthed("dev-b", keyB)
	defer connC.Close()
	h.Shutdown()
	_ = connC.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, _, shutdownErr := connC.ReadMessage()
	if shutdownErr == nil {
		t.Fatalf("expected connC to be closed after Shutdown")
	}
	if !websocket.IsCloseError(shutdownErr, websocket.CloseGoingAway) {
		t.Fatalf("expected CloseGoingAway (1001) on Shutdown, got %v", shutdownErr)
	}
}

func TestLocalWSOrigin(t *testing.T) {
	cases := []struct {
		addr string
		want string
	}{
		{"", ""},
		{"   ", ""},
		{"127.0.0.1:58900", "https://127.0.0.1:58900"},
		{"[::1]:58900", "https://[::1]:58900"},
		{"::1", "https://[::1]"},
		{"localhost:58900", "https://localhost:58900"},
		{"192.168.1.50:58900", "https://192.168.1.50:58900"},
		{"127.0.0.1:80", "https://127.0.0.1:80"},
		{"127.0.0.1:443", "https://127.0.0.1:443"},
	}
	for _, tc := range cases {
		if got := localWSOrigin(tc.addr); got != tc.want {
			t.Errorf("localWSOrigin(%q) = %q, want %q", tc.addr, got, tc.want)
		}
	}
}

func TestHandleWS_NormalizesOriginAndStripsSecFetchForBrowserUA(t *testing.T) {
	key := make([]byte, KeySize)
	for i := range key {
		key[i] = byte(i + 29)
	}
	const (
		devID = "dev-browser-origin"
		tok   = "tok-browser-origin"
		ua    = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
	)

	gotHeaders := make(chan http.Header, 1)
	gotHosts := make(chan string, 1)
	inner := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotHeaders <- r.Header.Clone()
		gotHosts <- r.Host
		up := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
		conn, err := up.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		_, _, _ = conn.ReadMessage()
	}))
	defer inner.Close()
	localAddr := strings.TrimPrefix(inner.URL, "http://")

	h := &Handler{
		LookupKey: func(id string) ([]byte, bool) {
			return key, id == devID
		},
		ValidateToken: func(raw string) (string, bool) {
			if raw == tok {
				return devID, true
			}
			return "", false
		},
		LocalWSAddr: func() string { return localAddr },
	}

	outerSrv := httptest.NewServer(http.HandlerFunc(h.HandleWS))
	defer outerSrv.Close()

	wsURL := "ws" + strings.TrimPrefix(outerSrv.URL, "http") + "/api/v1/e2ee/ws?d=" + devID
	outerHdr := http.Header{
		"User-Agent":     []string{ua},
		"Origin":         []string{"https://r-demo.multigravity.app"},
		"Sec-Fetch-Site": []string{"same-origin"},
		"Sec-Fetch-Mode": []string{"websocket"},
		"Sec-Fetch-Dest": []string{"empty"},
	}
	c, _, err := websocket.DefaultDialer.Dial(wsURL, outerHdr)
	if err != nil {
		t.Fatalf("dial outer ws: %v", err)
	}
	defer c.Close()

	// Even if Frame 0 attempts to pass untrusted Origin / Sec-Fetch-* headers, HandleWS MUST strip
	// them and stamp the canonical localAddr Origin while preserving browser User-Agent.
	openRaw, _ := json.Marshal(WSOpenFrame{
		Path: "/connect-websocket",
		Headers: map[string]string{
			"Authorization":  "Bearer " + tok,
			"Origin":         "https://evil.example",
			"Sec-Fetch-Site": "cross-site",
			"Sec-Fetch-Mode": "websocket",
			"Sec-Fetch-Dest": "websocket",
		},
	})
	frame0, err := Encrypt(key, openRaw, FrameAAD(devID, "ws-open"))
	if err != nil {
		t.Fatal(err)
	}
	if err := c.WriteMessage(websocket.BinaryMessage, frame0); err != nil {
		t.Fatal(err)
	}

	select {
	case hdr := <-gotHeaders:
		host := <-gotHosts
		wantOrigin := "https://" + localAddr
		if got := hdr.Get("Origin"); got != wantOrigin {
			t.Fatalf("inner Origin = %q, want %q (host=%q)", got, wantOrigin, host)
		}
		if got := hdr.Get("User-Agent"); got != ua {
			t.Fatalf("inner User-Agent = %q, want %q", got, ua)
		}
		if hdr.Get("Sec-Fetch-Site") != "" || hdr.Get("Sec-Fetch-Mode") != "" || hdr.Get("Sec-Fetch-Dest") != "" {
			t.Fatalf("inner Sec-Fetch-* headers leaked: site=%q mode=%q dest=%q",
				hdr.Get("Sec-Fetch-Site"), hdr.Get("Sec-Fetch-Mode"), hdr.Get("Sec-Fetch-Dest"))
		}
		if got := hdr.Get("X-Forwarded-Proto"); got != "https" {
			t.Fatalf("inner X-Forwarded-Proto = %q, want https", got)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for inner WS headers")
	}
}
