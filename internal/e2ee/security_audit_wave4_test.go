package e2ee

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestForceE2EEExternalTransport_IgnoresSpoofedForwardingHeaders(t *testing.T) {
	id, err := GenerateIdentity()
	if err != nil {
		t.Fatalf("GenerateIdentity: %v", err)
	}
	clientID, err := GenerateIdentity()
	if err != nil {
		t.Fatalf("GenerateIdentity(client): %v", err)
	}

	const externalPeer = "203.0.113.55:44321"

	// 1. Direct external peer wrapped by MGY_FORCE_E2EE=1 must NOT be treated as a trusted proxy hop.
	reqExt := httptest.NewRequest(http.MethodPost, "/api/v1/e2ee/pair", nil)
	reqExt.RemoteAddr = externalPeer
	reqExt.Header.Set("X-Forwarded-For", "198.51.100.1")
	reqExt.Header.Set("CF-Connecting-IP", "198.51.100.2")
	reqExt.Header.Set("CF-Ray", "8abc1234-SJC")
	reqExt.Header.Set("X-Real-IP", "198.51.100.3")
	ctxExt := WithForcedE2EEExternalTransport(WithRelayTransport(reqExt.Context()))
	reqExt = reqExt.WithContext(ctxExt)

	if isTrustedOuterProxyHop(reqExt) {
		t.Fatal("ForceE2EE external direct peer must NOT be treated as a trusted outer proxy hop")
	}
	if got := extractClientIP(reqExt); got != "203.0.113.55" {
		t.Fatalf("extractClientIP(ForceE2EE external) = %q, want 203.0.113.55", got)
	}

	// 2. Loopback reverse proxy under MGY_FORCE_E2EE=1 STILL counts as a trusted outer proxy hop.
	reqLoop := httptest.NewRequest(http.MethodPost, "/api/v1/e2ee/pair", nil)
	reqLoop.RemoteAddr = "127.0.0.1:44321"
	reqLoop.Header.Set("X-Forwarded-For", "198.51.100.77")
	reqLoop = reqLoop.WithContext(WithForcedE2EEExternalTransport(WithRelayTransport(reqLoop.Context())))
	if !isTrustedOuterProxyHop(reqLoop) {
		t.Fatal("ForceE2EE behind loopback reverse proxy must remain trusted outer proxy hop")
	}
	if got := extractClientIP(reqLoop); got != "198.51.100.77" {
		t.Fatalf("extractClientIP(ForceE2EE loopback proxy) = %q, want 198.51.100.77", got)
	}

	// 3. Genuine relay_v1 transport (without ForcedE2EEExternalTransport) remains trusted.
	reqRelay := httptest.NewRequest(http.MethodPost, "/api/v1/e2ee/pair", nil)
	reqRelay.RemoteAddr = "198.51.100.99:443"
	reqRelay.Header.Set("X-Forwarded-For", "203.0.113.88")
	reqRelay = reqRelay.WithContext(WithRelayTransport(reqRelay.Context()))
	if !isTrustedOuterProxyHop(reqRelay) {
		t.Fatal("genuine relay_v1 transport must remain trusted outer proxy hop")
	}
	if got := extractClientIP(reqRelay); got != "203.0.113.88" {
		t.Fatalf("extractClientIP(genuine relay) = %q, want 203.0.113.88", got)
	}

	// 4. Pair rate limit (12/min) MUST NOT be bypassed by rotating spoofed XFF/CF headers under ForceE2EE.
	h := &Handler{
		Identity: id,
		PairDispatcher: func(plain []byte, clientPub string, r *http.Request) ([]byte, string, int, error) {
			return []byte(`{"ok":true}`), "dev-1", http.StatusOK, nil
		},
	}
	shared, err := clientID.ECDH(id.PublicKeyB64())
	if err != nil {
		t.Fatalf("ECDH: %v", err)
	}
	pairKey := DerivePairKey(shared, clientID.PublicKeyB64(), id.PublicKeyB64())

	for i := 0; i < defaultPairRateLimitPerIP+1; i++ {
		ct, err := Encrypt(pairKey, []byte(`{"pairing_code":"123456"}`), PairFrameAAD(clientID.PublicKeyB64(), "c2s"))
		if err != nil {
			t.Fatalf("Encrypt: %v", err)
		}
		body, _ := json.Marshal(EncryptedPairEnvelope{
			ClientPub:  clientID.PublicKeyB64(),
			Ciphertext: base64.StdEncoding.EncodeToString(ct),
		})
		req := httptest.NewRequest(http.MethodPost, "/api/v1/e2ee/pair", bytes.NewReader(body))
		req.RemoteAddr = externalPeer
		// Rotate forged forwarding headers on every attempt.
		spoofIP := fmt.Sprintf("198.51.100.%d", i+1)
		req.Header.Set("X-Forwarded-For", spoofIP)
		req.Header.Set("CF-Connecting-IP", spoofIP)
		req.Header.Set("CF-Ray", fmt.Sprintf("8abc%04d-SJC", i))
		req = req.WithContext(WithForcedE2EEExternalTransport(WithRelayTransport(req.Context())))
		rr := httptest.NewRecorder()
		h.HandleEncryptedPair(rr, req)
		if i < defaultPairRateLimitPerIP && rr.Code != http.StatusOK {
			t.Fatalf("pair attempt %d status = %d, want 200", i+1, rr.Code)
		}
		if i == defaultPairRateLimitPerIP && rr.Code != http.StatusTooManyRequests {
			t.Fatalf("pair attempt %d bypassed rate limit via spoofed headers under ForceE2EE: status = %d, want 429", i+1, rr.Code)
		}
	}

	// 5. HandleRPC must NOT forward spoofed XFF/CF headers from ForceE2EE external peer,
	// and decrypt failure lockout (20/min) must NOT be bypassed by rotating spoofed headers.
	keyA := make([]byte, KeySize)
	for i := range keyA {
		keyA[i] = byte(i + 19)
	}
	var gotInnerXFF, gotInnerCF, gotInnerRay string
	rpcHandler := &Handler{
		LookupKey: func(devID string) ([]byte, bool) {
			if devID == "dev-a" {
				return keyA, true
			}
			return nil, false
		},
		InnerHandler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotInnerXFF = r.Header.Get("X-Forwarded-For")
			gotInnerCF = r.Header.Get("CF-Connecting-IP")
			gotInnerRay = r.Header.Get("CF-Ray")
			w.WriteHeader(http.StatusOK)
		}),
	}
	innerPlain, _ := json.Marshal(InnerHTTPRequest{
		Method: http.MethodGet,
		Path:   "/gateway/status",
	})
	rpcFrame, err := Encrypt(keyA, innerPlain, FrameAAD("dev-a", "c2s"))
	if err != nil {
		t.Fatalf("Encrypt RPC: %v", err)
	}
	reqRPC := httptest.NewRequest(http.MethodPost, "/api/v1/e2ee/rpc", bytes.NewReader(rpcFrame))
	reqRPC.RemoteAddr = externalPeer
	reqRPC.Header.Set(HeaderDeviceID, "dev-a")
	reqRPC.Header.Set("X-Forwarded-For", "198.51.100.200")
	reqRPC.Header.Set("CF-Connecting-IP", "198.51.100.201")
	reqRPC.Header.Set("CF-Ray", "8abc9999-SJC")
	reqRPC = reqRPC.WithContext(WithForcedE2EEExternalTransport(WithRelayTransport(reqRPC.Context())))
	rrRPC := httptest.NewRecorder()
	rpcHandler.HandleRPC(rrRPC, reqRPC)
	if rrRPC.Code != http.StatusOK {
		t.Fatalf("valid RPC status = %d, want 200", rrRPC.Code)
	}
	if gotInnerXFF != "" || gotInnerCF != "" || gotInnerRay != "" {
		t.Fatalf("HandleRPC forwarded spoofed headers under ForceE2EE: XFF=%q CF=%q Ray=%q", gotInnerXFF, gotInnerCF, gotInnerRay)
	}

	for i := 0; i < defaultDecryptFailLimitPerMin+1; i++ {
		badReq := httptest.NewRequest(http.MethodPost, "/api/v1/e2ee/rpc", bytes.NewReader([]byte("corrupt-ciphertext-payload-1234567890")))
		badReq.RemoteAddr = externalPeer
		badReq.Header.Set(HeaderDeviceID, "dev-a")
		spoofIP := fmt.Sprintf("198.51.100.%d", i+10)
		badReq.Header.Set("X-Forwarded-For", spoofIP)
		badReq.Header.Set("CF-Connecting-IP", spoofIP)
		badReq.Header.Set("CF-Ray", fmt.Sprintf("8def%04d-SJC", i))
		badReq = badReq.WithContext(WithForcedE2EEExternalTransport(WithRelayTransport(badReq.Context())))
		rr := httptest.NewRecorder()
		rpcHandler.HandleRPC(rr, badReq)
		if i == defaultDecryptFailLimitPerMin && rr.Code != http.StatusTooManyRequests {
			t.Fatalf("decrypt failure #%d bypassed rate limit under ForceE2EE: status = %d, want 429", i+1, rr.Code)
		}
	}

	// 6. HandleWS under ForceE2EE external peer must strip forged forwarding headers and stamp outerPeerIP.
	gotWSHeaders := make(chan http.Header, 1)
	innerWS := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotWSHeaders <- r.Header.Clone()
		up := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
		c, err := up.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer c.Close()
		_, _, _ = c.ReadMessage()
	}))
	defer innerWS.Close()

	wsHandler := &Handler{
		LookupKey: func(devID string) ([]byte, bool) {
			if devID == "dev-a" {
				return keyA, true
			}
			return nil, false
		},
		ValidateToken: func(tok string) (string, bool) {
			if tok == "tok-a" {
				return "dev-a", true
			}
			return "", false
		},
		LocalWSAddr: func() string { return strings.TrimPrefix(innerWS.URL, "http://") },
	}
	outerWS := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Simulate direct external peer hitting ForceE2EE wrapper.
		r.RemoteAddr = externalPeer
		ctx := WithForcedE2EEExternalTransport(WithRelayTransport(r.Context()))
		wsHandler.HandleWS(w, r.WithContext(ctx))
	}))
	defer outerWS.Close()

	dialHdr := http.Header{}
	dialHdr.Set("X-Forwarded-For", "198.51.100.250")
	dialHdr.Set("CF-Connecting-IP", "198.51.100.251")
	dialHdr.Set("CF-Ray", "8fff0001-SJC")
	wsURL := "ws" + strings.TrimPrefix(outerWS.URL, "http") + "/api/v1/e2ee/ws?d=dev-a"
	c, _, err := websocket.DefaultDialer.Dial(wsURL, dialHdr)
	if err != nil {
		t.Fatalf("dial outer WS: %v", err)
	}
	defer c.Close()

	openRaw, _ := json.Marshal(WSOpenFrame{
		Path:    "/gateway/events",
		Headers: map[string]string{"Authorization": "Bearer tok-a"},
	})
	encOpen, err := Encrypt(keyA, openRaw, FrameAAD("dev-a", "ws-open"))
	if err != nil {
		t.Fatalf("Encrypt open: %v", err)
	}
	if err := c.WriteMessage(websocket.BinaryMessage, encOpen); err != nil {
		t.Fatalf("write open frame: %v", err)
	}
	select {
	case hdr := <-gotWSHeaders:
		if got := hdr.Get("X-Forwarded-For"); got != "203.0.113.55" {
			t.Fatalf("inner WS X-Forwarded-For = %q, want real outerPeerIP 203.0.113.55", got)
		}
		if got := hdr.Get("CF-Connecting-IP"); got != "" {
			t.Fatalf("inner WS leaked forged CF-Connecting-IP: %q", got)
		}
		if got := hdr.Get("CF-Ray"); got != "" {
			t.Fatalf("inner WS leaked forged CF-Ray: %q", got)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for inner WS dial headers")
	}
}

func TestHandleEncryptedPair_Returns500OnInvalidDispatcherJSON(t *testing.T) {
	id, err := GenerateIdentity()
	if err != nil {
		t.Fatalf("GenerateIdentity: %v", err)
	}
	clientID, err := GenerateIdentity()
	if err != nil {
		t.Fatalf("GenerateIdentity(client): %v", err)
	}
	shared, err := clientID.ECDH(id.PublicKeyB64())
	if err != nil {
		t.Fatalf("ECDH: %v", err)
	}
	pairKey := DerivePairKey(shared, clientID.PublicKeyB64(), id.PublicKeyB64())
	ct, err := Encrypt(pairKey, []byte(`{"pairing_code":"123456"}`), PairFrameAAD(clientID.PublicKeyB64(), "c2s"))
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	body, _ := json.Marshal(EncryptedPairEnvelope{
		ClientPub:  clientID.PublicKeyB64(),
		Ciphertext: base64.StdEncoding.EncodeToString(ct),
	})

	h := &Handler{
		Identity: id,
		PairDispatcher: func(plain []byte, clientPub string, r *http.Request) ([]byte, string, int, error) {
			return []byte("not-valid-json"), "", http.StatusOK, nil
		},
	}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/e2ee/pair", bytes.NewReader(body))
	req.RemoteAddr = "127.0.0.1:44444"
	rr := httptest.NewRecorder()
	h.HandleEncryptedPair(rr, req)

	if rr.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500 (body=%s)", rr.Code, rr.Body.String())
	}
	if got := rr.Header().Get("X-Mgy-Error"); got != "pair_encode_failed" {
		t.Fatalf("X-Mgy-Error = %q, want pair_encode_failed", got)
	}
}
