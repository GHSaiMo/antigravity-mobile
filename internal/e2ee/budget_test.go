package e2ee

import (
	"bytes"
	"crypto/cipher"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestHandleWS_PreAuthFrame0LimitAndPendingHandshakeCap(t *testing.T) {
	key := make([]byte, KeySize)
	for i := range key {
		key[i] = byte(i + 7)
	}
	const devID = "dev-ws-budget"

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
			if id == devID {
				return key, true
			}
			return nil, false
		},
		LocalWSAddr:            func() string { return strings.TrimPrefix(inner.URL, "http://") },
		MaxPendingWSHandshakes: 2,
	}

	outerSrv := httptest.NewServer(http.HandlerFunc(h.HandleWS))
	defer outerSrv.Close()
	wsURL := "ws" + strings.TrimPrefix(outerSrv.URL, "http") + "/api/v1/e2ee/ws?d=" + devID

	// 1. Pre-auth Frame 0 larger than 64 KiB must be rejected before authentication.
	cBig0, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial cBig0: %v", err)
	}
	defer cBig0.Close()
	oversizedFrame0 := bytes.Repeat([]byte("A"), maxE2EEWSOpenFrameBytes+1024)
	_ = cBig0.WriteMessage(websocket.BinaryMessage, oversizedFrame0)
	_ = cBig0.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, _, err := cBig0.ReadMessage(); err == nil {
		t.Fatalf("expected oversized (>64 KiB) Frame 0 to fail")
	}

	// 2. Post-auth frames > 64 KiB MUST still succeed (read limit raised to 32 MiB after Frame 0).
	cPost, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial cPost: %v", err)
	}
	defer cPost.Close()
	openRaw, _ := json.Marshal(WSOpenFrame{Path: "/gateway/events"})
	frame0, err := Encrypt(key, openRaw, FrameAAD(devID, "ws-open"))
	if err != nil {
		t.Fatal(err)
	}
	if err := cPost.WriteMessage(websocket.BinaryMessage, frame0); err != nil {
		t.Fatal(err)
	}
	largePayload := bytes.Repeat([]byte("Z"), 96<<10) // 96 KiB > 64 KiB pre-auth cap
	plainFrame := append([]byte{byte(websocket.BinaryMessage)}, largePayload...)
	encLarge, err := Encrypt(key, plainFrame, FrameAAD(devID, "ws-c2s"))
	if err != nil {
		t.Fatal(err)
	}
	if err := cPost.WriteMessage(websocket.BinaryMessage, encLarge); err != nil {
		t.Fatal(err)
	}
	_ = cPost.SetReadDeadline(time.Now().Add(3 * time.Second))
	_, gotEnc, err := cPost.ReadMessage()
	if err != nil {
		t.Fatalf("expected post-auth >64 KiB WS frame to succeed, got err=%v", err)
	}
	gotPlain, err := Decrypt(key, gotEnc, FrameAAD(devID, "ws-s2c"))
	if err != nil || !bytes.Equal(gotPlain[1:], largePayload) {
		t.Fatalf("post-auth large frame mismatch: len=%d err=%v", len(gotPlain), err)
	}

	// 3. Pending pre-Frame-0 handshake cap (2): 2 stalled handshakes block a 3rd with HTTP 429.
	p1, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial p1: %v", err)
	}
	defer p1.Close()
	p2, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial p2: %v", err)
	}
	defer p2.Close()

	_, resp3, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err == nil || resp3 == nil || resp3.StatusCode != http.StatusTooManyRequests {
		status := 0
		if resp3 != nil {
			status = resp3.StatusCode
		}
		t.Fatalf("expected 3rd concurrent pending WS handshake to fail with HTTP 429, got status=%d err=%v", status, err)
	}

	// Completing Frame 0 on p1 releases its pending handshake slot so a new dial succeeds.
	if err := p1.WriteMessage(websocket.BinaryMessage, frame0); err != nil {
		t.Fatal(err)
	}
	// Send one echo frame on p1 to wait until HandleWS has passed Frame 0 and released the handshake slot.
	pingPlain := append([]byte{byte(websocket.TextMessage)}, []byte("ok")...)
	pingEnc, _ := Encrypt(key, pingPlain, FrameAAD(devID, "ws-c2s"))
	_ = p1.WriteMessage(websocket.BinaryMessage, pingEnc)
	_ = p1.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, _, err := p1.ReadMessage(); err != nil {
		t.Fatalf("p1 echo: %v", err)
	}

	p3, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("expected new dial to succeed after p1 completed Frame 0, got %v", err)
	}
	p3.Close()
}

func TestHandleEncryptedPair_PreECDHRateLimiter(t *testing.T) {
	gwID, err := GenerateIdentity()
	if err != nil {
		t.Fatal(err)
	}
	h := &Handler{
		Identity: gwID,
		PairDispatcher: func(rawPairBody []byte, clientPubB64 string, outerReq *http.Request) ([]byte, string, int, error) {
			return []byte(`{"ok":true}`), "dev1", http.StatusOK, nil
		},
		PairRateLimitPerIP:  3,
		PairRateLimitGlobal: 5,
	}

	sendPair := func(remoteIP string) int {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/e2ee/pair", strings.NewReader(`{"client_pub":"bad","ciphertext":"bad"}`))
		req.RemoteAddr = remoteIP + ":12345"
		rr := httptest.NewRecorder()
		h.HandleEncryptedPair(rr, req)
		return rr.Code
	}

	// Same IPv6 /64 shares the per-IP bucket (limit 3).
	for i := 1; i <= 3; i++ {
		code := sendPair(fmt.Sprintf("[2001:db8:aaaa:bbbb::%x]", i))
		if code != http.StatusBadRequest {
			t.Fatalf("attempt %d from same /64: got %d, want 400 (reached validation)", i, code)
		}
	}
	if code := sendPair("[2001:db8:aaaa:bbbb::99]"); code != http.StatusTooManyRequests {
		t.Fatalf("4th attempt from same /64: got %d, want 429 pair_rate_limited", code)
	}

	// Different IPs can still consume remaining global budget (2 left -> total 5), then hit global cap.
	if code := sendPair("198.51.100.1"); code != http.StatusBadRequest {
		t.Fatalf("global 4/5: got %d, want 400", code)
	}
	if code := sendPair("198.51.100.2"); code != http.StatusBadRequest {
		t.Fatalf("global 5/5: got %d, want 400", code)
	}
	if code := sendPair("198.51.100.3"); code != http.StatusTooManyRequests {
		t.Fatalf("global 6/5: got %d, want 429 pair_rate_limited", code)
	}
}

func TestHandleRPC_DecryptFailureRateLimitAndLargeBodyBudget(t *testing.T) {
	key := make([]byte, KeySize)
	for i := range key {
		key[i] = byte(i + 13)
	}
	const devID = "dev-rpc-budget"

	h := &Handler{
		LookupKey: func(id string) ([]byte, bool) {
			if id == devID {
				return key, true
			}
			return nil, false
		},
		InnerHandler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("ok"))
		}),
		DecryptFailLimitPerMin:   3,
		MaxConcurrentLargeRPCs:   1,
		MaxInflightLargeRPCBytes: 4 << 20,
	}

	// 1. Decrypt failures from same (IP, deviceID) trip HTTP 429 after 3 failures.
	for i := 0; i < 3; i++ {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/e2ee/rpc", bytes.NewReader([]byte("not-valid-ciphertext-1234567890")))
		req.RemoteAddr = "203.0.113.5:9000"
		req.Header.Set(HeaderDeviceID, devID)
		rr := httptest.NewRecorder()
		h.HandleRPC(rr, req)
		if rr.Code != http.StatusUnauthorized {
			t.Fatalf("decrypt fail %d: got %d, want 401", i+1, rr.Code)
		}
	}
	reqBlocked := httptest.NewRequest(http.MethodPost, "/api/v1/e2ee/rpc", bytes.NewReader([]byte("not-valid-ciphertext-1234567890")))
	reqBlocked.RemoteAddr = "203.0.113.5:9001"
	reqBlocked.Header.Set(HeaderDeviceID, devID)
	rrBlocked := httptest.NewRecorder()
	h.HandleRPC(rrBlocked, reqBlocked)
	if rrBlocked.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 after decrypt fail limit reached, got %d", rrBlocked.Code)
	}

	// Different IP is unaffected by attacker's decrypt failure limit.
	innerPayload, _ := json.Marshal(InnerHTTPRequest{Method: http.MethodGet, Path: "/ok"})
	validEnc, err := Encrypt(key, innerPayload, FrameAAD(devID, "c2s"))
	if err != nil {
		t.Fatal(err)
	}
	reqGood := httptest.NewRequest(http.MethodPost, "/api/v1/e2ee/rpc", bytes.NewReader(validEnc))
	reqGood.RemoteAddr = "198.51.100.88:9000"
	reqGood.Header.Set(HeaderDeviceID, devID)
	rrGood := httptest.NewRecorder()
	h.HandleRPC(rrGood, reqGood)
	if rrGood.Code != http.StatusOK {
		t.Fatalf("different IP valid RPC: got %d, want 200", rrGood.Code)
	}

	// 2. Large-body inflight semaphore blocks concurrent >1 MiB RPC while allowing small RPCs.
	pr, pw := io.Pipe()
	firstStarted := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		req1 := httptest.NewRequest(http.MethodPost, "/api/v1/e2ee/rpc", pr)
		req1.ContentLength = 2 << 20 // 2 MiB > 1 MiB threshold
		req1.RemoteAddr = "198.51.100.88:9001"
		req1.Header.Set(HeaderDeviceID, devID)
		rr1 := httptest.NewRecorder()
		close(firstStarted)
		h.HandleRPC(rr1, req1)
	}()
	<-firstStarted
	// Wait briefly for goroutine 1 to acquire the single large-body slot and block on pr.Read.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		h.initBudgets()
		h.rpcLargeBudget.mu.Lock()
		inFlight := h.rpcLargeBudget.inflightCount
		h.rpcLargeBudget.mu.Unlock()
		if inFlight == 1 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	// Second concurrent >1 MiB RPC (known Content-Length) must immediately get 429 e2ee_rpc_busy.
	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/e2ee/rpc", bytes.NewReader(make([]byte, 2<<20)))
	req2.ContentLength = 2 << 20
	req2.RemoteAddr = "198.51.100.89:9002"
	req2.Header.Set(HeaderDeviceID, devID)
	rr2 := httptest.NewRecorder()
	h.HandleRPC(rr2, req2)
	if rr2.Code != http.StatusTooManyRequests {
		_ = pw.Close()
		wg.Wait()
		t.Fatalf("2nd concurrent large RPC: got %d, want 429 e2ee_rpc_busy", rr2.Code)
	}

	// Chunked >1 MiB RPC (Content-Length == -1) must also get 429 e2ee_rpc_busy once prefix > 1 MiB.
	reqChunked := httptest.NewRequest(http.MethodPost, "/api/v1/e2ee/rpc", bytes.NewReader(make([]byte, largeRPCBodyThreshold+128)))
	reqChunked.ContentLength = -1
	reqChunked.RemoteAddr = "198.51.100.90:9002"
	reqChunked.Header.Set(HeaderDeviceID, devID)
	rrChunked := httptest.NewRecorder()
	h.HandleRPC(rrChunked, reqChunked)
	if rrChunked.Code != http.StatusTooManyRequests {
		_ = pw.Close()
		wg.Wait()
		t.Fatalf("chunked concurrent large RPC: got %d, want 429 e2ee_rpc_busy", rrChunked.Code)
	}

	// Small RPC (<= 1 MiB) still succeeds while large-body slot is occupied!
	reqSmall := httptest.NewRequest(http.MethodPost, "/api/v1/e2ee/rpc", bytes.NewReader(validEnc))
	reqSmall.RemoteAddr = "198.51.100.89:9003"
	reqSmall.Header.Set(HeaderDeviceID, devID)
	rrSmall := httptest.NewRecorder()
	h.HandleRPC(rrSmall, reqSmall)
	if rrSmall.Code != http.StatusOK {
		_ = pw.Close()
		wg.Wait()
		t.Fatalf("small RPC while large slot full: got %d, want 200", rrSmall.Code)
	}

	_ = pw.Close()
	wg.Wait()
}

func TestHandleRPC_LookupAEADOutgoingLargeBudgetAndWSBufferPool(t *testing.T) {
	if e2eeWSUpgrader.WriteBufferPool == nil {
		t.Fatal("expected e2eeWSUpgrader.WriteBufferPool to be non-nil")
	}

	key := make([]byte, KeySize)
	for i := range key {
		key[i] = byte(i + 29)
	}
	aead, err := NewAEAD(key)
	if err != nil {
		t.Fatalf("NewAEAD: %v", err)
	}
	const devID = "dev-aead-out-budget"

	largeBody := bytes.Repeat([]byte("X"), int(largeRPCBodyThreshold)+64*1024) // > 1 MiB
	holdFirstResp := make(chan struct{})
	firstEntered := make(chan struct{})
	var firstOnce sync.Once

	h := &Handler{
		LookupAEAD: func(id string) (cipher.AEAD, bool) {
			if id == devID {
				return aead, true
			}
			return nil, false
		},
		InnerHandler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/octet-stream")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(largeBody)
			if r.URL.Path == "/hold" {
				firstOnce.Do(func() { close(firstEntered) })
				<-holdFirstResp
			}
		}),
		MaxConcurrentLargeRPCs:   1,
		MaxInflightLargeRPCBytes: 4 << 20,
	}

	makeEncReq := func(path string) []byte {
		raw, _ := json.Marshal(InnerHTTPRequest{Method: http.MethodGet, Path: path})
		ct, err := EncryptWithAEAD(aead, raw, FrameAAD(devID, "c2s"))
		if err != nil {
			t.Fatal(err)
		}
		return ct
	}

	// 1. Hold the single large-body slot with an in-flight >1 MiB outgoing response.
	var wg sync.WaitGroup
	wg.Add(1)
	var firstStatus int
	var firstBody []byte
	go func() {
		defer wg.Done()
		req := httptest.NewRequest(http.MethodPost, "/api/v1/e2ee/rpc", bytes.NewReader(makeEncReq("/hold")))
		req.Header.Set(HeaderDeviceID, devID)
		req.Header.Set(HeaderAcceptEnc, "bin2")
		rr := httptest.NewRecorder()
		h.HandleRPC(rr, req)
		firstStatus = rr.Code
		firstBody = rr.Body.Bytes()
	}()
	<-firstEntered

	// 2. Concurrent small request whose outgoing response exceeds 1 MiB MUST get 429 e2ee_rpc_busy.
	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/e2ee/rpc", bytes.NewReader(makeEncReq("/second")))
	req2.Header.Set(HeaderDeviceID, devID)
	req2.Header.Set(HeaderAcceptEnc, "bin2")
	rr2 := httptest.NewRecorder()
	h.HandleRPC(rr2, req2)
	if rr2.Code != http.StatusTooManyRequests {
		close(holdFirstResp)
		wg.Wait()
		t.Fatalf("expected 429 when outgoing >1 MiB response exceeds rpcLargeBudget, got %d body=%s", rr2.Code, rr2.Body.String())
	}
	if rr2.Header().Get("Retry-After") != "1" {
		close(holdFirstResp)
		wg.Wait()
		t.Fatalf("expected Retry-After: 1 header on 429, got %q", rr2.Header().Get("Retry-After"))
	}

	// 3. Release first request -> decrypt binary v2 response and verify exact payload integrity.
	close(holdFirstResp)
	wg.Wait()
	if firstStatus != http.StatusOK {
		t.Fatalf("first large response status = %d, want 200", firstStatus)
	}
	plainResp, err := DecryptWithAEAD(aead, firstBody, FrameAAD(devID, "s2c"))
	if err != nil {
		t.Fatalf("DecryptWithAEAD failed: %v", err)
	}
	if len(plainResp) < 5 || plainResp[0] != FrameTypeBinRaw {
		t.Fatalf("unexpected binary frame prefix: len=%d type=%v", len(plainResp), plainResp[:min(5, len(plainResp))])
	}
	metaLen := int(uint32(plainResp[1])<<24 | uint32(plainResp[2])<<16 | uint32(plainResp[3])<<8 | uint32(plainResp[4]))
	gotBody := plainResp[5+metaLen:]
	if !bytes.Equal(gotBody, largeBody) {
		t.Fatalf("decrypted binary response body mismatch: got %d bytes, want %d bytes", len(gotBody), len(largeBody))
	}
}

func TestHandleWS_BenignPreFrame0DisconnectDoesNotTripDecryptRateLimit(t *testing.T) {
	key := make([]byte, KeySize)
	for i := range key {
		key[i] = byte(i + 41)
	}
	const devID = "dev-ws-benign-close"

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
			if id == devID {
				return key, true
			}
			return nil, false
		},
		LocalWSAddr:            func() string { return strings.TrimPrefix(inner.URL, "http://") },
		DecryptFailLimitPerMin: 3,
	}

	outerSrv := httptest.NewServer(http.HandlerFunc(h.HandleWS))
	defer outerSrv.Close()
	wsURL := "ws" + strings.TrimPrefix(outerSrv.URL, "http") + "/api/v1/e2ee/ws?d=" + devID

	// 1. Repeat benign client disconnects (both clean close 1000 and abrupt TCP drop) before Frame 0
	// well past DecryptFailLimitPerMin (3). None of these carry bad ciphertext and must NOT lock out the device.
	for i := 0; i < 6; i++ {
		c, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
		if err != nil {
			t.Fatalf("benign dial %d failed unexpectedly: %v", i+1, err)
		}
		if i%2 == 0 {
			_ = c.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, "switching chat"), time.Now().Add(time.Second))
		}
		_ = c.Close()
	}
	// Give HandleWS goroutines a moment to finish observing EOF/close.
	time.Sleep(50 * time.Millisecond)

	// 2. Subsequent legitimate WS dial + Frame 0 MUST succeed (not HTTP 429 e2ee_decrypt_rate_limited).
	goodConn, resp, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		status := 0
		if resp != nil {
			status = resp.StatusCode
		}
		t.Fatalf("expected healthy dial after benign pre-Frame-0 disconnects, got status=%d err=%v", status, err)
	}
	defer goodConn.Close()
	openRaw, _ := json.Marshal(WSOpenFrame{Path: "/gateway/events"})
	frame0, err := Encrypt(key, openRaw, FrameAAD(devID, "ws-open"))
	if err != nil {
		t.Fatal(err)
	}
	if err := goodConn.WriteMessage(websocket.BinaryMessage, frame0); err != nil {
		t.Fatal(err)
	}
	plain := append([]byte{byte(websocket.TextMessage)}, []byte("alive")...)
	enc, err := Encrypt(key, plain, FrameAAD(devID, "ws-c2s"))
	if err != nil {
		t.Fatal(err)
	}
	if err := goodConn.WriteMessage(websocket.BinaryMessage, enc); err != nil {
		t.Fatal(err)
	}
	_ = goodConn.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, gotEnc, err := goodConn.ReadMessage()
	if err != nil {
		t.Fatalf("expected echo on healthy WS, got %v", err)
	}
	gotPlain, err := Decrypt(key, gotEnc, FrameAAD(devID, "ws-s2c"))
	if err != nil || string(gotPlain[1:]) != "alive" {
		t.Fatalf("unexpected echo: %q err=%v", string(gotPlain), err)
	}
}

func TestHandleRPC_DecryptRateLimitReturnsRemainingRetryAfter(t *testing.T) {
	key := make([]byte, KeySize)
	for i := range key {
		key[i] = byte(i + 53)
	}
	const devID = "dev-rpc-retry-after"

	h := &Handler{
		LookupKey: func(id string) ([]byte, bool) {
			if id == devID {
				return key, true
			}
			return nil, false
		},
		InnerHandler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		}),
		DecryptFailLimitPerMin: 2,
	}

	for i := 0; i < 2; i++ {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/e2ee/rpc", bytes.NewReader([]byte("bad-cipher-1234567890")))
		req.RemoteAddr = "203.0.113.77:9000"
		req.Header.Set(HeaderDeviceID, devID)
		rr := httptest.NewRecorder()
		h.HandleRPC(rr, req)
		if rr.Code != http.StatusUnauthorized {
			t.Fatalf("fail %d: got %d, want 401", i+1, rr.Code)
		}
	}

	// Simulate 35 seconds already elapsed inside the 60-second failure window.
	h.decryptFailLimiter.mu.Lock()
	for _, b := range h.decryptFailLimiter.buckets {
		b.windowStart = time.Now().Add(-35 * time.Second)
	}
	h.decryptFailLimiter.mu.Unlock()

	reqBlocked := httptest.NewRequest(http.MethodPost, "/api/v1/e2ee/rpc", bytes.NewReader([]byte("bad-cipher-1234567890")))
	reqBlocked.RemoteAddr = "203.0.113.77:9001"
	reqBlocked.Header.Set(HeaderDeviceID, devID)
	rrBlocked := httptest.NewRecorder()
	h.HandleRPC(rrBlocked, reqBlocked)
	if rrBlocked.Code != http.StatusTooManyRequests {
		t.Fatalf("got %d, want 429", rrBlocked.Code)
	}
	if gotErr := rrBlocked.Header().Get("X-Mgy-Error"); gotErr != "e2ee_decrypt_rate_limited" {
		t.Fatalf("X-Mgy-Error = %q, want e2ee_decrypt_rate_limited", gotErr)
	}
	retrySec, err := strconv.Atoi(rrBlocked.Header().Get("Retry-After"))
	if err != nil || retrySec < 20 || retrySec > 26 {
		t.Fatalf("Retry-After = %q (parsed=%d err=%v), want remaining ~25s (20..26)", rrBlocked.Header().Get("Retry-After"), retrySec, err)
	}
}
