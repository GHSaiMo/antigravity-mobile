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
