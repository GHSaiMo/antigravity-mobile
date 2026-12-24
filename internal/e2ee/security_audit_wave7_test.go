package e2ee

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestReplayGuard_EvictionFloorBlocksCrossDeviceFloodReplay(t *testing.T) {
	now := time.Unix(1_760_000_000, 0)
	guard := NewReplayGuardWithOptions(5*time.Minute, 16, func() time.Time { return now })

	victimTS := now.UnixMilli()
	// 1. Victim submits a valid request.
	if code, _ := guard.Check("dev_victim", "victim-req-0001", victimTS); code != "" {
		t.Fatalf("initial victim request failed: %q", code)
	}

	// 2. Another device (e.g. guest share) floods maxEntries valid requests to evict victim's entry.
	for i := 0; i < 32; i++ {
		if code, _ := guard.Check("guest_attacker", fmt.Sprintf("guest-flood-%04d", i), now.UnixMilli()+int64(i+1)); code != "" {
			t.Fatalf("guest flood %d failed unexpectedly: %q", i, code)
		}
	}

	// 3. Replaying victim's captured request (still inside ±5m window) MUST be rejected via evictFloor.
	if code, _ := guard.Check("dev_victim", "victim-req-0001", victimTS); code != ErrReplayDetected {
		t.Fatalf("replayed evicted victim request = %q, want %q", code, ErrReplayDetected)
	}
	// Any older timestamp for victim <= evicted floor must also be rejected.
	if code, _ := guard.Check("dev_victim", "victim-req-older", victimTS-1000); code != ErrReplayDetected {
		t.Fatalf("older victim request <= evicted floor = %q, want %q", code, ErrReplayDetected)
	}

	// 4. Fresh victim request with strictly newer timestamp succeeds immediately.
	if code, _ := guard.Check("dev_victim", "victim-req-0002", victimTS+1); code != "" {
		t.Fatalf("fresh victim request after eviction failed: %q", code)
	}

	// 5. After acceptance window passes, victim's stale floor is pruned automatically.
	now = now.Add(6 * time.Minute)
	if code, _ := guard.Check("dev_other", "other-req-00001", now.UnixMilli()); code != "" {
		t.Fatalf("other device after window advance failed: %q", code)
	}
	guard.mu.Lock()
	_, stillPresent := guard.evictFloor["dev_victim"]
	guard.mu.Unlock()
	if stillPresent {
		t.Fatalf("expected expired evictFloor for dev_victim to be pruned after window elapsed")
	}
}

func TestExtractClientIP_MultiHeaderXFFAndDuplicateCF(t *testing.T) {
	// 1. Multiple X-Forwarded-For header lines must be combined in order so attacker's first line
	// cannot override the proxy-appended second line.
	reqXFF := httptest.NewRequest(http.MethodPost, "/api/v1/e2ee/pair", nil)
	reqXFF.RemoteAddr = "127.0.0.1:45000"
	reqXFF.Header.Add("X-Forwarded-For", "198.51.100.1")
	reqXFF.Header.Add("X-Forwarded-For", "203.0.113.88")
	if got := extractClientIP(reqXFF); got != "203.0.113.88" {
		t.Fatalf("extractClientIP(multi XFF) = %q, want 203.0.113.88", got)
	}

	// 2. Duplicate conflicting CF-Connecting-IP with CF-Ray must fail closed to peer IP.
	reqDupCF := httptest.NewRequest(http.MethodPost, "/api/v1/e2ee/pair", nil)
	reqDupCF.RemoteAddr = "127.0.0.1:45001"
	reqDupCF.Header.Add("CF-Ray", "8abc1234-LAX")
	reqDupCF.Header.Add("CF-Connecting-IP", "198.51.100.1")
	reqDupCF.Header.Add("CF-Connecting-IP", "203.0.113.88")
	if got := extractClientIP(reqDupCF); got != "127.0.0.1" {
		t.Fatalf("extractClientIP(dup CF-Connecting-IP) = %q, want 127.0.0.1", got)
	}

	// 3. HandleRPC forwards combined multi-line X-Forwarded-For to inner handler instead of truncating to first line.
	key := bytes.Repeat([]byte{0x33}, KeySize)
	const devID = "dev-wave7-xff"
	var gotInnerXFF string
	h := &Handler{
		LookupKey: func(id string) ([]byte, bool) { return key, id == devID },
		InnerHandler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotInnerXFF = r.Header.Get("X-Forwarded-For")
			w.WriteHeader(http.StatusOK)
		}),
	}
	innerPlain, _ := json.Marshal(InnerHTTPRequest{Method: http.MethodGet, Path: "/ok"})
	encBody, err := Encrypt(key, innerPlain, FrameAAD(devID, "c2s"))
	if err != nil {
		t.Fatal(err)
	}
	reqRPC := httptest.NewRequest(http.MethodPost, "/api/v1/e2ee/rpc", bytes.NewReader(encBody))
	reqRPC.RemoteAddr = "127.0.0.1:45002"
	reqRPC.Header.Set(HeaderDeviceID, devID)
	reqRPC.Header.Add("X-Forwarded-For", "198.51.100.1")
	reqRPC.Header.Add("X-Forwarded-For", "203.0.113.88")
	rr := httptest.NewRecorder()
	h.HandleRPC(rr, reqRPC)
	if rr.Code != http.StatusOK {
		t.Fatalf("HandleRPC status = %d, want 200", rr.Code)
	}
	if gotInnerXFF != "198.51.100.1, 203.0.113.88" {
		t.Fatalf("inner X-Forwarded-For = %q, want %q", gotInnerXFF, "198.51.100.1, 203.0.113.88")
	}
}

func TestHandleWS_PerIPPendingHandshakeCapIsolatesOtherIPs(t *testing.T) {
	key := bytes.Repeat([]byte{0x55}, KeySize)
	const devID = "dev-wave7-perip-ws"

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
		LookupKey:                   func(id string) ([]byte, bool) { return key, id == devID },
		LocalWSAddr:                 func() string { return strings.TrimPrefix(inner.URL, "http://") },
		MaxPendingWSHandshakes:      6,
		MaxPendingWSHandshakesPerIP: 2,
	}

	outerSrv := httptest.NewServer(http.HandlerFunc(h.HandleWS))
	defer outerSrv.Close()
	wsURL := "ws" + strings.TrimPrefix(outerSrv.URL, "http") + "/api/v1/e2ee/ws?d=" + devID

	attackerHdr := http.Header{"X-Forwarded-For": []string{"198.51.100.99"}}
	legitHdr := http.Header{"X-Forwarded-For": []string{"203.0.113.42"}}

	// Attacker opens 2 stalled pre-Frame-0 WS handshakes (reaches per-IP cap 2, global still 2/6).
	a1, _, err := websocket.DefaultDialer.Dial(wsURL, attackerHdr)
	if err != nil {
		t.Fatalf("attacker dial 1: %v", err)
	}
	defer a1.Close()
	a2, _, err := websocket.DefaultDialer.Dial(wsURL, attackerHdr)
	if err != nil {
		t.Fatalf("attacker dial 2: %v", err)
	}
	defer a2.Close()

	// Attacker's 3rd pending handshake MUST be rejected with 429 ws_handshake_busy.
	_, resp3, err := websocket.DefaultDialer.Dial(wsURL, attackerHdr)
	if err == nil || resp3 == nil || resp3.StatusCode != http.StatusTooManyRequests {
		status := 0
		if resp3 != nil {
			status = resp3.StatusCode
		}
		t.Fatalf("attacker 3rd pending WS handshake: got status=%d err=%v, want 429", status, err)
	}

	// Legitimate user on another IP MUST still succeed and complete Frame 0 + echo.
	legitConn, _, err := websocket.DefaultDialer.Dial(wsURL, legitHdr)
	if err != nil {
		t.Fatalf("legitimate client dial blocked by attacker IP: %v", err)
	}
	defer legitConn.Close()

	openRaw, _ := json.Marshal(WSOpenFrame{Path: "/gateway/events"})
	frame0, err := Encrypt(key, openRaw, FrameAAD(devID, "ws-open"))
	if err != nil {
		t.Fatal(err)
	}
	if err := legitConn.WriteMessage(websocket.BinaryMessage, frame0); err != nil {
		t.Fatal(err)
	}
	plainMsg := append([]byte{byte(websocket.TextMessage)}, []byte("ping-ok")...)
	encMsg, err := Encrypt(key, plainMsg, FrameAAD(devID, "ws-c2s"))
	if err != nil {
		t.Fatal(err)
	}
	if err := legitConn.WriteMessage(websocket.BinaryMessage, encMsg); err != nil {
		t.Fatal(err)
	}
	_ = legitConn.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, gotEnc, err := legitConn.ReadMessage()
	if err != nil {
		t.Fatalf("legitimate echo read: %v", err)
	}
	gotPlain, err := Decrypt(key, gotEnc, FrameAAD(devID, "ws-s2c"))
	if err != nil || string(gotPlain[1:]) != "ping-ok" {
		t.Fatalf("legitimate echo mismatch: plain=%q err=%v", string(gotPlain), err)
	}

	// Closing attacker sockets must drain wsPendingByIP cleanly (no leaked map entries).
	_ = a1.Close()
	_ = a2.Close()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		h.wsPendingMu.Lock()
		n := len(h.wsPendingByIP)
		h.wsPendingMu.Unlock()
		if n == 0 {
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	h.wsPendingMu.Lock()
	rem := len(h.wsPendingByIP)
	h.wsPendingMu.Unlock()
	t.Fatalf("expected wsPendingByIP to drain to 0 entries after close, got %d", rem)
}
