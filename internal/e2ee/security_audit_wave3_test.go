package e2ee

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestHandleWS_BlocksCrossDeviceTicketAndStripsSidecarCookie(t *testing.T) {
	keyA := make([]byte, KeySize)
	for i := range keyA {
		keyA[i] = byte(i + 71)
	}
	const (
		devA    = "dev-ws-a"
		devB    = "dev-ws-b"
		tokA    = "tok_ws_a_secret"
		ticketA = "ticket_owned_by_a"
		ticketB = "ticket_owned_by_b"
	)

	var innerDials atomic.Int32
	gotCookies := make(chan string, 4)
	inner := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		innerDials.Add(1)
		gotCookies <- r.Header.Get("Cookie")
		up := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
		conn, err := up.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		_, _, _ = conn.ReadMessage()
	}))
	defer inner.Close()

	h := &Handler{
		LookupKey: func(id string) ([]byte, bool) {
			if id == devA {
				return keyA, true
			}
			return nil, false
		},
		ValidateToken: func(tok string) (string, bool) {
			if tok == tokA {
				return devA, true
			}
			return "", false
		},
		PeekTicketDevice: func(ticket string) (string, bool) {
			switch ticket {
			case ticketA:
				return devA, true
			case ticketB:
				return devB, true
			default:
				return "", false
			}
		},
		LocalWSAddr: func() string { return strings.TrimPrefix(inner.URL, "http://") },
	}

	outerSrv := httptest.NewServer(http.HandlerFunc(h.HandleWS))
	defer outerSrv.Close()
	wsURL := "ws" + strings.TrimPrefix(outerSrv.URL, "http") + "/api/v1/e2ee/ws?d=" + devA

	dialAndSendOpen := func(frame WSOpenFrame) (*websocket.Conn, error) {
		c, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
		if err != nil {
			return nil, err
		}
		openRaw, _ := json.Marshal(frame)
		enc0, err := Encrypt(keyA, openRaw, FrameAAD(devA, "ws-open"))
		if err != nil {
			c.Close()
			return nil, err
		}
		if err := c.WriteMessage(websocket.BinaryMessage, enc0); err != nil {
			c.Close()
			return nil, err
		}
		return c, nil
	}

	// 1. Ticket-only cross-device hijack must be rejected BEFORE dialing loopback.
	c1, err := dialAndSendOpen(WSOpenFrame{Path: "/gateway/events?ticket=" + ticketB})
	if err != nil {
		t.Fatalf("dial c1: %v", err)
	}
	_ = c1.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, _, err = c1.ReadMessage()
	c1.Close()
	if ce, ok := err.(*websocket.CloseError); !ok || ce.Text != "invalid_auth" {
		t.Fatalf("cross-device ticket-only: got %v, want invalid_auth close", err)
	}

	// 2. Bearer tokA + smuggled ?ticket=ticketB must ALSO be rejected BEFORE dialing loopback.
	c2, err := dialAndSendOpen(WSOpenFrame{
		Path:    "/gateway/events?ticket=" + ticketB,
		Headers: map[string]string{"Authorization": "Bearer " + tokA},
	})
	if err != nil {
		t.Fatalf("dial c2: %v", err)
	}
	_ = c2.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, _, err = c2.ReadMessage()
	c2.Close()
	if ce, ok := err.(*websocket.CloseError); !ok || ce.Text != "invalid_auth" {
		t.Fatalf("bearer+cross-ticket: got %v, want invalid_auth close", err)
	}
	if innerDials.Load() != 0 {
		t.Fatalf("cross-device ticket attempts dialed loopback %d times", innerDials.Load())
	}

	// 3. Valid Bearer tokA with smuggled agy_sidecar_st cookie strips agy_sidecar_st before loopback.
	c3, err := dialAndSendOpen(WSOpenFrame{
		Path: "/gateway/sidecar-ui/ws",
		Headers: map[string]string{
			"Authorization": "Bearer " + tokA,
			"Cookie":        "agy_dt=" + tokA + "; agy_sidecar_st=victim_sidecar_session",
		},
	})
	if err != nil {
		t.Fatalf("dial c3: %v", err)
	}
	defer c3.Close()
	select {
	case cookieHdr := <-gotCookies:
		if strings.Contains(cookieHdr, "agy_sidecar_st") {
			t.Fatalf("agy_sidecar_st was not stripped from forwarded E2EE WS Cookie: %q", cookieHdr)
		}
		if !strings.Contains(cookieHdr, "agy_dt="+tokA) {
			t.Fatalf("expected agy_dt preserved in Cookie, got %q", cookieHdr)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for inner WS dial")
	}

	// 4. Own ticket succeeds.
	c4, err := dialAndSendOpen(WSOpenFrame{Path: "/gateway/events?ticket=" + ticketA})
	if err != nil {
		t.Fatalf("dial c4: %v", err)
	}
	defer c4.Close()
	select {
	case <-gotCookies:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for own-ticket WS dial")
	}
}

func TestHandleWS_PreAuthNonBinaryFrameTripsDecryptRateLimit(t *testing.T) {
	key := make([]byte, KeySize)
	for i := range key {
		key[i] = byte(i + 83)
	}
	const devID = "dev-ws-preauth-rl"

	h := &Handler{
		LookupKey: func(id string) ([]byte, bool) {
			if id == devID {
				return key, true
			}
			return nil, false
		},
		LocalWSAddr:          func() string { return "127.0.0.1:1" },
		DecryptFailLimitPerMin: 2,
	}

	srv := httptest.NewServer(http.HandlerFunc(h.HandleWS))
	defer srv.Close()
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/api/v1/e2ee/ws?d=" + devID

	for i := 0; i < 2; i++ {
		c, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
		if err != nil {
			t.Fatalf("attempt %d dial: %v", i+1, err)
		}
		_ = c.WriteMessage(websocket.TextMessage, []byte("not-binary"))
		_ = c.SetReadDeadline(time.Now().Add(2 * time.Second))
		_, _, _ = c.ReadMessage()
		c.Close()
	}

	_, resp, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err == nil || resp == nil || resp.StatusCode != http.StatusTooManyRequests {
		status := 0
		if resp != nil {
			status = resp.StatusCode
		}
		t.Fatalf("expected 3rd dial after 2 pre-auth non-binary failures to be 429, got status=%d err=%v", status, err)
	}
}
