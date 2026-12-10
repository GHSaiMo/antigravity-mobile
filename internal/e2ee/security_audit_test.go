package e2ee

import (
	"bytes"
	"compress/flate"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestHandleRPC_BlocksNestedAndEncodedE2EEPaths(t *testing.T) {
	key := make([]byte, KeySize)
	for i := range key {
		key[i] = byte(i + 7)
	}
	const devID = "dev-sec01-rpc"

	var innerHits atomic.Int32
	var lastInnerURL string
	h := &Handler{
		LookupKey: func(id string) ([]byte, bool) {
			if id == devID {
				return key, true
			}
			return nil, false
		},
		InnerHandler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			innerHits.Add(1)
			lastInnerURL = r.URL.RequestURI()
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"ok":true}`))
		}),
	}

	sendEncryptedRPC := func(innerPath string) *httptest.ResponseRecorder {
		t.Helper()
		payload, err := json.Marshal(InnerHTTPRequest{
			Method: http.MethodGet,
			Path:   innerPath,
		})
		if err != nil {
			t.Fatal(err)
		}
		cipherBody, err := Encrypt(key, payload, FrameAAD(devID, "c2s"))
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, "/api/v1/e2ee/rpc", bytes.NewReader(cipherBody))
		req.Header.Set(HeaderDeviceID, devID)
		rec := httptest.NewRecorder()
		h.HandleRPC(rec, req)
		return rec
	}

	blockedPaths := []string{
		"/api/v1/e2ee/rpc",
		"/api/v1/e2ee/ws",
		"/api/v1/e2ee/pair",
		"/api/v1/e2ee",
		"/%61pi/v1/e2ee/rpc",
		"/api/%761/e2ee/ws",
		"/x/../api/v1/e2ee/rpc",
		"/api/v1/./e2ee/rpc",
		"/API/v1/e2ee/rpc",
		"//evil.example/api/v1/e2ee/rpc",
		"http://127.0.0.1:58900/api/v1/e2ee/rpc",
		`/api/v1/e2ee\rpc`,
		"/js/../api/v1/cockpit/quotas",
		"/api/v1/files//raw",
	}
	for _, p := range blockedPaths {
		rec := sendEncryptedRPC(p)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("inner path %q: got status %d, want 400 (body=%s)", p, rec.Code, rec.Body.String())
		}
	}
	if innerHits.Load() != 0 {
		t.Fatalf("blocked inner paths reached InnerHandler %d times", innerHits.Load())
	}

	// Backslashes inside query parameters (e.g. Windows file paths) MUST remain allowed.
	winQueryPath := `/api/v1/files/raw?path=C:\Users\dev\notes.txt`
	rec := sendEncryptedRPC(winQueryPath)
	if rec.Code != http.StatusOK {
		t.Fatalf("Windows query path %q rejected: status=%d body=%s", winQueryPath, rec.Code, rec.Body.String())
	}
	if innerHits.Load() != 1 || lastInnerURL != winQueryPath {
		t.Fatalf("unexpected inner dispatch: hits=%d url=%q", innerHits.Load(), lastInnerURL)
	}

	// Malformed outer r.Host MUST NOT mutate innerReq.URL after validateInnerE2EEPath.
	payloadHost, err := json.Marshal(InnerHTTPRequest{Method: http.MethodGet, Path: "/gateway/status"})
	if err != nil {
		t.Fatal(err)
	}
	cipherHost, err := Encrypt(key, payloadHost, FrameAAD(devID, "c2s"))
	if err != nil {
		t.Fatal(err)
	}
	hostReq := httptest.NewRequest(http.MethodPost, "/api/v1/e2ee/rpc", bytes.NewReader(cipherHost))
	hostReq.Host = "evil.example/api/v1/e2ee/rpc#"
	hostReq.Header.Set(HeaderDeviceID, devID)
	hostRec := httptest.NewRecorder()
	h.HandleRPC(hostRec, hostReq)
	if hostRec.Code != http.StatusOK {
		t.Fatalf("malformed outer Host failed valid inner path: status=%d body=%s", hostRec.Code, hostRec.Body.String())
	}
	if lastInnerURL != "/gateway/status" {
		t.Fatalf("malformed outer Host mutated inner URL to %q, want /gateway/status", lastInnerURL)
	}

	// Defense-in-depth: requests already inside an E2EE-decrypted context cannot re-enter E2EE handlers.
	nestedRPCReq := httptest.NewRequest(http.MethodPost, "/api/v1/e2ee/rpc", bytes.NewReader([]byte("x")))
	nestedRPCReq = nestedRPCReq.WithContext(WithE2EEDecrypted(nestedRPCReq.Context(), devID))
	nestedRPCRec := httptest.NewRecorder()
	h.HandleRPC(nestedRPCRec, nestedRPCReq)
	if nestedRPCRec.Code != http.StatusBadRequest {
		t.Fatalf("nested HandleRPC: got %d, want 400", nestedRPCRec.Code)
	}

	nestedPairReq := httptest.NewRequest(http.MethodPost, "/api/v1/e2ee/pair", bytes.NewReader([]byte("x")))
	nestedPairReq = nestedPairReq.WithContext(WithE2EEDecrypted(nestedPairReq.Context(), devID))
	nestedPairRec := httptest.NewRecorder()
	h.HandleEncryptedPair(nestedPairRec, nestedPairReq)
	if nestedPairRec.Code != http.StatusBadRequest {
		t.Fatalf("nested HandleEncryptedPair: got %d, want 400", nestedPairRec.Code)
	}
}

func TestHandleWS_BlocksEncodedLoopbackAndCrossDeviceCookie(t *testing.T) {
	keyA := make([]byte, KeySize)
	for i := range keyA {
		keyA[i] = byte(i + 19)
	}
	const (
		devA = "dev-ws-owner-a"
		devB = "dev-ws-victim-b"
		tokA = "tok_device_a_secret"
		tokB = "tok_device_b_secret"
	)

	var innerDials atomic.Int32
	inner := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		innerDials.Add(1)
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
			if id == devA {
				return keyA, true
			}
			return nil, false
		},
		ValidateToken: func(tok string) (string, bool) {
			if tok == tokA {
				return devA, true
			}
			if tok == tokB {
				return devB, true
			}
			return "", false
		},
		LocalWSAddr: func() string { return strings.TrimPrefix(inner.URL, "http://") },
	}

	// Defense-in-depth: nested E2EE context on HandleWS must fail immediately with 400.
	nestedReq := httptest.NewRequest(http.MethodGet, "/api/v1/e2ee/ws?d="+devA, nil)
	nestedReq = nestedReq.WithContext(WithE2EEDecrypted(nestedReq.Context(), devA))
	nestedRec := httptest.NewRecorder()
	h.HandleWS(nestedRec, nestedReq)
	if nestedRec.Code != http.StatusBadRequest {
		t.Fatalf("nested HandleWS: got %d, want 400", nestedRec.Code)
	}

	outerSrv := httptest.NewServer(http.HandlerFunc(h.HandleWS))
	defer outerSrv.Close()
	wsURL := "ws" + strings.TrimPrefix(outerSrv.URL, "http") + "/api/v1/e2ee/ws?d=" + devA

	expectRejectedOpen := func(name string, frame WSOpenFrame, wantReason string) {
		t.Helper()
		c, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
		if err != nil {
			t.Fatalf("%s: dial outer ws: %v", name, err)
		}
		defer c.Close()

		openRaw, _ := json.Marshal(frame)
		enc0, err := Encrypt(keyA, openRaw, FrameAAD(devA, "ws-open"))
		if err != nil {
			t.Fatalf("%s: encrypt: %v", name, err)
		}
		if err := c.WriteMessage(websocket.BinaryMessage, enc0); err != nil {
			t.Fatalf("%s: write frame0: %v", name, err)
		}
		_ = c.SetReadDeadline(time.Now().Add(2 * time.Second))
		_, _, err = c.ReadMessage()
		ce, ok := err.(*websocket.CloseError)
		if !ok {
			t.Fatalf("%s: expected CloseError, got %T (%v)", name, err, err)
		}
		if ce.Code != websocket.ClosePolicyViolation || ce.Text != wantReason {
			t.Fatalf("%s: got close %d/%q, want %d/%q", name, ce.Code, ce.Text, websocket.ClosePolicyViolation, wantReason)
		}
	}

	// SEC-01: encoded & traversal E2EE loopback WS paths must be rejected.
	expectRejectedOpen("percent_encoded_e2ee_ws", WSOpenFrame{
		Path:    "/%61pi/v1/e2ee/ws?d=" + devA,
		Headers: map[string]string{"Authorization": "Bearer " + tokA},
	}, "invalid_open_path")
	expectRejectedOpen("dotdot_e2ee_ws", WSOpenFrame{
		Path:    "/x/../api/v1/e2ee/ws?d=" + devA,
		Headers: map[string]string{"Authorization": "Bearer " + tokA},
	}, "invalid_open_path")

	// SEC-02: cross-device Cookie smuggling alongside valid Bearer/query/ticket must be rejected.
	expectRejectedOpen("cookie_smuggling_with_bearer", WSOpenFrame{
		Path: "/gateway/events",
		Headers: map[string]string{
			"Authorization": "Bearer " + tokA,
			"Cookie":        "agy_dt=" + tokB,
		},
	}, "invalid_auth")
	expectRejectedOpen("cookie_smuggling_with_query", WSOpenFrame{
		Path: "/gateway/events?auth_token=" + tokA,
		Headers: map[string]string{
			"Cookie": "agy_dt=" + tokB,
		},
	}, "invalid_auth")
	expectRejectedOpen("cookie_smuggling_with_ticket", WSOpenFrame{
		Path: "/gateway/events?ticket=ws_ticket_123",
		Headers: map[string]string{
			"Cookie": "agy_dt=" + tokB,
		},
	}, "invalid_auth")

	if innerDials.Load() != 0 {
		t.Fatalf("rejected WS frames dialed inner server %d times", innerDials.Load())
	}

	// Positive control: same-device Cookie auth succeeds and dials inner server.
	c, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("positive dial: %v", err)
	}
	defer c.Close()
	openRaw, _ := json.Marshal(WSOpenFrame{
		Path:    "/gateway/events",
		Headers: map[string]string{"Cookie": "agy_dt=" + tokA},
	})
	enc0, err := Encrypt(keyA, openRaw, FrameAAD(devA, "ws-open"))
	if err != nil {
		t.Fatal(err)
	}
	if err := c.WriteMessage(websocket.BinaryMessage, enc0); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for innerDials.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(15 * time.Millisecond)
	}
	if innerDials.Load() != 1 {
		t.Fatalf("expected same-device Cookie WS open to dial inner server once, got %d", innerDials.Load())
	}
}

func TestRelayGuardMiddleware_RejectsPathTraversal(t *testing.T) {
	var nextHits atomic.Int32
	guarded := RelayGuardMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		nextHits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))

	traversals := []string{
		"/js/../api/v1/cockpit/quotas",
		"/icons/../gateway/status",
		"/symbols-icons/../gateway/status",
		"/js/./app.js",
		"/js//app.js",
		`/js/..\api/v1/cockpit/quotas`,
	}
	for _, p := range traversals {
		req := httptest.NewRequest(http.MethodGet, "http://relay.local/", nil)
		req.URL.Path = p
		req = req.WithContext(WithRelayTransport(req.Context()))
		rec := httptest.NewRecorder()
		guarded.ServeHTTP(rec, req)
		if rec.Code != http.StatusUpgradeRequired {
			t.Errorf("relay path %q: got status %d, want 426", p, rec.Code)
		}
	}
	if nextHits.Load() != 0 {
		t.Fatalf("relay traversal paths reached protected handler %d times", nextHits.Load())
	}

	// Legitimate static paths remain allowed.
	for _, p := range []string{"/", "/js/app.js", "/icons/icon-192.png", "/symbols-icons/go.svg"} {
		req := httptest.NewRequest(http.MethodGet, p, nil)
		req = req.WithContext(WithRelayTransport(req.Context()))
		rec := httptest.NewRecorder()
		guarded.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Errorf("valid relay static path %q: got %d, want 200", p, rec.Code)
		}
	}
}

func BenchmarkDecodeInnerHTTPRequestLargeFlate(b *testing.B) {
	// Build a 2 MiB binary HTTP request (exceeds 1 MiB initial deflate prefix) to exercise
	// the in-place bytes.Buffer extension path (PERF-02).
	metaBytes, err := json.Marshal(InnerHTTPReqMeta{
		Method:  http.MethodPost,
		Path:    "/api/v1/files/upload",
		Headers: map[string]string{"Content-Type": "application/octet-stream"},
	})
	if err != nil {
		b.Fatal(err)
	}
	body := bytes.Repeat([]byte("0123456789abcdef-multigravity-perf-payload-"), 48*1024) // ~2.0 MiB
	raw := make([]byte, 4+len(metaBytes)+len(body))
	binary.BigEndian.PutUint32(raw[:4], uint32(len(metaBytes)))
	copy(raw[4:], metaBytes)
	copy(raw[4+len(metaBytes):], body)

	var compressed bytes.Buffer
	compressed.WriteByte(FrameTypeBinFlate)
	fw, err := flate.NewWriter(&compressed, flate.BestSpeed)
	if err != nil {
		b.Fatal(err)
	}
	if _, err := fw.Write(raw); err != nil {
		b.Fatal(err)
	}
	if err := fw.Close(); err != nil {
		b.Fatal(err)
	}
	frame := compressed.Bytes()
	noopReserve := func(int64) bool { return true }

	b.ReportAllocs()
	b.SetBytes(int64(len(raw)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _, _, decodedBody, _, _, errStatus, errCode := decodeInnerHTTPRequestWithBudget(frame, noopReserve, nil)
		if errStatus != 0 {
			b.Fatalf("decode failed: %d %s", errStatus, errCode)
		}
		if len(decodedBody) != len(body) {
			b.Fatalf("body len = %d, want %d", len(decodedBody), len(body))
		}
	}
}
