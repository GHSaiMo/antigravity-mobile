package e2ee

import (
	"bytes"
	"compress/flate"
	"crypto/cipher"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestExtractClientIP_RejectsPrivatePeerAndBareCFHeader(t *testing.T) {
	// 1. Direct private LAN peer must NEVER be able to spoof CF-Connecting-IP or XFF.
	reqLAN := httptest.NewRequest(http.MethodPost, "/api/v1/e2ee/pair", nil)
	reqLAN.RemoteAddr = "192.168.1.50:41234"
	reqLAN.Header.Set("CF-Connecting-IP", "1.2.3.4")
	reqLAN.Header.Set("CF-Ray", "forged-ray")
	reqLAN.Header.Set("X-Forwarded-For", "5.6.7.8")
	if got := extractClientIP(reqLAN); got != "192.168.1.50" {
		t.Fatalf("private LAN peer spoofed IP: got %q, want 192.168.1.50", got)
	}

	// 2. Behind a non-CF local proxy (loopback + XFF, no CF-Ray), bare CF-Connecting-IP must be ignored.
	reqLocalProxy := httptest.NewRequest(http.MethodPost, "/api/v1/e2ee/pair", nil)
	reqLocalProxy.RemoteAddr = "127.0.0.1:5000"
	reqLocalProxy.Header.Set("CF-Connecting-IP", "9.9.9.9")
	reqLocalProxy.Header.Set("X-Forwarded-For", "1.1.1.1, 198.51.100.77")
	if got := extractClientIP(reqLocalProxy); got != "198.51.100.77" {
		t.Fatalf("local proxy XFF expected 198.51.100.77, got %q", got)
	}

	// 3. Direct VPS relay without CF-Ray ignores forged bare CF-Connecting-IP and takes rightmost XFF.
	reqRelay := httptest.NewRequest(http.MethodPost, "/api/v1/e2ee/rpc", nil)
	reqRelay.RemoteAddr = "198.51.100.20:443"
	reqRelay = reqRelay.WithContext(WithRelayTransport(reqRelay.Context()))
	reqRelay.Header.Set("CF-Connecting-IP", "9.9.9.9")
	reqRelay.Header.Set("X-Forwarded-For", "1.2.3.4, 203.0.113.77")
	if got := extractClientIP(reqRelay); got != "203.0.113.77" {
		t.Fatalf("relay without CF-Ray expected 203.0.113.77, got %q", got)
	}

	// 4. Relay with CF-Ray + valid CF-Connecting-IP honors CF-Connecting-IP.
	reqCFRelay := httptest.NewRequest(http.MethodPost, "/api/v1/e2ee/rpc", nil)
	reqCFRelay.RemoteAddr = "198.51.100.20:443"
	reqCFRelay = reqCFRelay.WithContext(WithRelayTransport(reqCFRelay.Context()))
	reqCFRelay.Header.Set("CF-Connecting-IP", "203.0.113.50")
	reqCFRelay.Header.Set("CF-Ray", "abc123")
	reqCFRelay.Header.Set("X-Forwarded-For", "1.2.3.4, 198.51.100.99")
	if got := extractClientIP(reqCFRelay); got != "203.0.113.50" {
		t.Fatalf("relay with CF-Ray expected 203.0.113.50, got %q", got)
	}
}

func TestHandleWS_DoesNotForwardSpoofedHeadersFromUntrustedPeer(t *testing.T) {
	key := make([]byte, KeySize)
	for i := range key {
		key[i] = byte(i + 41)
	}
	const devID = "dev-ws-hdr"

	gotHeaders := make(chan http.Header, 1)
	inner := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotHeaders <- r.Header.Clone()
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
			if id == devID {
				return key, true
			}
			return nil, false
		},
		LocalWSAddr: func() string { return strings.TrimPrefix(inner.URL, "http://") },
	}

	// Wrap HandleWS to simulate a non-loopback untrusted LAN peer (192.168.1.77).
	outerSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.RemoteAddr = "192.168.1.77:54321"
		h.HandleWS(w, r)
	}))
	defer outerSrv.Close()

	wsURL := "ws" + strings.TrimPrefix(outerSrv.URL, "http") + "/api/v1/e2ee/ws?d=" + devID
	hdr := http.Header{}
	hdr.Set("CF-Connecting-IP", "8.8.8.8")
	hdr.Set("CF-Ray", "forged-ray")
	hdr.Set("X-Forwarded-For", "9.9.9.9")
	c, _, err := websocket.DefaultDialer.Dial(wsURL, hdr)
	if err != nil {
		t.Fatalf("dial ws: %v", err)
	}
	defer c.Close()

	openRaw, _ := json.Marshal(WSOpenFrame{Path: "/gateway/events"})
	frame0, err := Encrypt(key, openRaw, FrameAAD(devID, "ws-open"))
	if err != nil {
		t.Fatal(err)
	}
	if err := c.WriteMessage(websocket.BinaryMessage, frame0); err != nil {
		t.Fatal(err)
	}

	select {
	case received := <-gotHeaders:
		if received.Get("CF-Connecting-IP") != "" || received.Get("CF-Ray") != "" {
			t.Fatalf("untrusted peer CF headers leaked to loopback WS: cf_ip=%q cf_ray=%q",
				received.Get("CF-Connecting-IP"), received.Get("CF-Ray"))
		}
		if received.Get("X-Forwarded-For") != "192.168.1.77" {
			t.Fatalf("expected X-Forwarded-For to be real outer peer 192.168.1.77, got %q", received.Get("X-Forwarded-For"))
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for inner WS headers")
	}
}

func TestHandleRPC_DeflateBombRespectsLargeBudgetAndHoldsSlotAcrossInnerHandler(t *testing.T) {
	key := make([]byte, KeySize)
	for i := range key {
		key[i] = byte(i + 53)
	}
	aead, err := NewAEAD(key)
	if err != nil {
		t.Fatal(err)
	}
	const devID = "dev-deflate-budget"

	buildBinFlate := func(bodySize int) []byte {
		metaJSON, _ := json.Marshal(InnerHTTPReqMeta{Method: http.MethodPost, Path: "/upload"})
		raw := make([]byte, 4+len(metaJSON)+bodySize)
		binary.BigEndian.PutUint32(raw[:4], uint32(len(metaJSON)))
		copy(raw[4:4+len(metaJSON)], metaJSON)
		var comp bytes.Buffer
		comp.WriteByte(FrameTypeBinFlate)
		fw, _ := flate.NewWriter(&comp, flate.BestCompression)
		_, _ = fw.Write(raw)
		_ = fw.Close()
		ct, err := EncryptWithAEAD(aead, comp.Bytes(), FrameAAD(devID, "c2s"))
		if err != nil {
			t.Fatal(err)
		}
		return ct
	}

	entered := make(chan struct{})
	release := make(chan struct{})
	h := &Handler{
		LookupAEAD: func(id string) (cipher.AEAD, bool) {
			if id == devID {
				return aead, true
			}
			return nil, false
		},
		InnerHandler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			select {
			case entered <- struct{}{}:
			default:
			}
			<-release
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("ok"))
		}),
		MaxConcurrentLargeRPCs:   1,
		MaxInflightLargeRPCBytes: MaxEncryptedRPCBytes * 2,
	}

	// Compressed >1 MiB payload is tiny on the wire (<20 KiB), so previously it bypassed rpcLargeBudget completely.
	bombEnc := buildBinFlate(int(largeRPCBodyThreshold) + 128*1024)
	if int64(len(bombEnc)) >= largeRPCBodyThreshold {
		t.Fatalf("expected compressed ciphertext < 1 MiB, got %d", len(bombEnc))
	}

	var wg sync.WaitGroup
	wg.Add(1)
	var firstCode int
	go func() {
		defer wg.Done()
		req1 := httptest.NewRequest(http.MethodPost, "/api/v1/e2ee/rpc", bytes.NewReader(bombEnc))
		req1.Header.Set(HeaderDeviceID, devID)
		rr1 := httptest.NewRecorder()
		h.HandleRPC(rr1, req1)
		firstCode = rr1.Code
	}()

	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("first request did not reach InnerHandler")
	}

	// While request 1 is STILL inside InnerHandler, the budget slot MUST still be held:
	// a 2nd concurrent deflate-bomb request MUST be rejected with 429 e2ee_rpc_busy.
	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/e2ee/rpc", bytes.NewReader(bombEnc))
	req2.Header.Set(HeaderDeviceID, devID)
	rr2 := httptest.NewRecorder()
	h.HandleRPC(rr2, req2)
	if rr2.Code != http.StatusTooManyRequests {
		close(release)
		wg.Wait()
		t.Fatalf("expected 429 e2ee_rpc_busy for concurrent deflate bomb while first is in InnerHandler, got %d body=%s",
			rr2.Code, rr2.Body.String())
	}

	close(release)
	wg.Wait()
	if firstCode != http.StatusOK {
		t.Fatalf("first deflate request expected 200, got %d", firstCode)
	}
}

func TestHandleRPC_AllowlistsClientMgyHeadersAndEmitsClockSkewHeader(t *testing.T) {
	key := make([]byte, KeySize)
	for i := range key {
		key[i] = byte(i + 71)
	}
	aead, err := NewAEAD(key)
	if err != nil {
		t.Fatal(err)
	}
	const devID = "dev-hdr-allow"

	var gotQueueAware, gotDraftScope, gotLang, gotInteractionSource, gotDevPreviewMount, gotHubToken, gotRelay string
	var capabilities, spoof string
	h := &Handler{
		LookupAEAD: func(id string) (cipher.AEAD, bool) {
			if id == devID {
				return aead, true
			}
			return nil, false
		},
		InnerHandler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotQueueAware = r.Header.Get("X-Mgy-Queue-Aware")
			gotDraftScope = r.Header.Get("X-Mgy-Draft-Scope")
			gotLang = r.Header.Get("X-Mgy-Lang")
			gotInteractionSource = r.Header.Get("X-Mgy-Interaction-Source")
			gotDevPreviewMount = r.Header.Get("X-Mgy-Dev-Preview-Mount")
			capabilities = r.Header.Get("X-MGY-AI-Assist-Capabilities")
			spoof = r.Header.Get("X-MGY-AI-Assist-Capabilities-Internal")
			gotHubToken = r.Header.Get("X-Mgy-Hub-Token")
			gotRelay = r.Header.Get("X-Mgy-Relay")
			w.WriteHeader(http.StatusOK)
		}),
	}

	// 1. Safe client headers pass through; internal X-Mgy-* trust headers stay blocked.
	rawReq, _ := json.Marshal(InnerHTTPRequest{
		Method: http.MethodPost,
		Path:   "/gateway/cascade/send",
		Headers: map[string]string{
			"X-Mgy-Queue-Aware":                     "1",
			"x-mgy-ai-assist-capabilities":          "translation-providers-v1",
			"X-MGY-AI-Assist-Capabilities-Internal": "1",
			"X-Mgy-Draft-Scope":                     "mobile",
			"X-Mgy-Lang":                            "ja",
			"X-Mgy-Interaction-Source":              "android_card_submit",
			"X-Mgy-Dev-Preview-Mount":               "root",
			"X-Mgy-Hub-Token":                       "forged-hub-secret",
			"X-Mgy-Relay":                           "1",
		},
	})
	ct, _ := EncryptWithAEAD(aead, rawReq, FrameAAD(devID, "c2s"))
	req := httptest.NewRequest(http.MethodPost, "/api/v1/e2ee/rpc", bytes.NewReader(ct))
	req.Header.Set(HeaderDeviceID, devID)
	rr := httptest.NewRecorder()
	h.HandleRPC(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d body=%s", rr.Code, rr.Body.String())
	}
	if gotQueueAware != "1" || gotDraftScope != "mobile" || gotLang != "ja" || gotInteractionSource != "android_card_submit" || gotDevPreviewMount != "root" {
		t.Fatalf("allowlisted client headers stripped: queue=%q scope=%q lang=%q src=%q devPreviewMount=%q", gotQueueAware, gotDraftScope, gotLang, gotInteractionSource, gotDevPreviewMount)
	}
	if gotHubToken != "" || gotRelay != "" {
		t.Fatalf("restricted internal headers leaked: hubToken=%q relay=%q", gotHubToken, gotRelay)
	}
	if capabilities != "translation-providers-v1" || spoof != "" {
		t.Fatalf("capabilities=%q spoof=%q", capabilities, spoof)
	}

	// 2. Clock skew 401 must emit X-Mgy-Error: e2ee_replay_clock_skew header.
	skewRaw, _ := json.Marshal(InnerHTTPRequest{
		Method: http.MethodGet,
		Path:   "/ok",
		TSMs:   time.Now().Add(-30 * time.Minute).UnixMilli(),
		ReqID:  "req-clock-skew-12345",
	})
	skewCT, _ := EncryptWithAEAD(aead, skewRaw, FrameAAD(devID, "c2s"))
	skewReq := httptest.NewRequest(http.MethodPost, "/api/v1/e2ee/rpc", bytes.NewReader(skewCT))
	skewReq.Header.Set(HeaderDeviceID, devID)
	skewRR := httptest.NewRecorder()
	h.HandleRPC(skewRR, skewReq)
	if skewRR.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on clock skew, got %d", skewRR.Code)
	}
	if got := skewRR.Header().Get("X-Mgy-Error"); got != ErrReplayClockSkew {
		t.Fatalf("expected X-Mgy-Error=%q, got %q", ErrReplayClockSkew, got)
	}
}
