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
