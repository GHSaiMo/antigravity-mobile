package e2ee

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLargeBodyBudget_SlotTransferredFromRequestToResponse(t *testing.T) {
	key := make([]byte, KeySize)
	for i := range key {
		key[i] = byte(i + 7)
	}

	largeReqPayload := bytes.Repeat([]byte("R"), int(largeRPCBodyThreshold)+128*1024)
	largeRespPayload := bytes.Repeat([]byte("S"), int(largeRPCBodyThreshold)+128*1024)

	var innerSlotDuringHandler int
	var outerSlotDuringWrite int
	var h *Handler

	h = &Handler{
		LookupKey: func(deviceID string) ([]byte, bool) {
			if deviceID == "dev-budget" {
				return key, true
			}
			return nil, false
		},
		InnerHandler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/octet-stream")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(largeRespPayload)
			h.rpcLargeBudget.mu.Lock()
			innerSlotDuringHandler = h.rpcLargeBudget.inflightCount
			h.rpcLargeBudget.mu.Unlock()
		}),
	}
	h.initBudgets()
	h.rpcLargeBudget = newLargeBodyBudget(1, 32<<20) // strict 1-slot concurrency limit

	// Intercept outer WriteHeader/Write to observe inflightCount while the >1 MiB encrypted
	// response is being written to the client (after InnerHandler returned and request bytes freed).
	type observingRecorder struct {
		*httptest.ResponseRecorder
		onWrite func()
	}
	baseRec := httptest.NewRecorder()
	obs := &observingRecorder{
		ResponseRecorder: baseRec,
		onWrite: func() {
			h.rpcLargeBudget.mu.Lock()
			outerSlotDuringWrite = h.rpcLargeBudget.inflightCount
			h.rpcLargeBudget.mu.Unlock()
		},
	}
	origWrite := func(p []byte) (int, error) {
		obs.onWrite()
		return obs.ResponseRecorder.Write(p)
	}
	rw := &writeHookResponseWriter{ResponseWriter: obs.ResponseRecorder, writeFn: origWrite}

	plain, err := json.Marshal(InnerHTTPRequest{
		Method: http.MethodPost,
		Path:   "/gateway/test-large-roundtrip",
		Headers: map[string]string{
			"Content-Type": "application/octet-stream",
		},
		BodyB64: base64.StdEncoding.EncodeToString(largeReqPayload),
	})
	if err != nil {
		t.Fatalf("marshal inner request: %v", err)
	}
	ct, err := Encrypt(key, plain, FrameAAD("dev-budget", "c2s"))
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/v1/e2ee/rpc", bytes.NewReader(ct))
	req.Header.Set(HeaderDeviceID, "dev-budget")
	h.HandleRPC(rw, req)

	if baseRec.Code != http.StatusOK {
		t.Fatalf("HandleRPC status = %d, want 200", baseRec.Code)
	}
	if innerSlotDuringHandler != 1 {
		t.Fatalf("inflightCount during inner handler = %d, want 1", innerSlotDuringHandler)
	}
	if outerSlotDuringWrite != 1 {
		t.Fatalf("inflightCount during encrypted response write = %d, want 1 (slot released prematurely!)", outerSlotDuringWrite)
	}

	h.rpcLargeBudget.mu.Lock()
	finalSlots := h.rpcLargeBudget.inflightCount
	finalBytes := h.rpcLargeBudget.inflightBytes
	h.rpcLargeBudget.mu.Unlock()
	if finalSlots != 0 || finalBytes != 0 {
		t.Fatalf("budget leaked after HandleRPC completion: slots=%d bytes=%d", finalSlots, finalBytes)
	}
}

type writeHookResponseWriter struct {
	http.ResponseWriter
	writeFn func([]byte) (int, error)
}

func (w *writeHookResponseWriter) Write(p []byte) (int, error) {
	return w.writeFn(p)
}

func TestTrustedProxyChecker_HonorsConfiguredLANProxy(t *testing.T) {
	t.Cleanup(func() { SetTrustedProxyChecker(nil) })

	SetTrustedProxyChecker(func(remoteAddr string) bool {
		return outerPeerIP(remoteAddr) == "192.168.50.10"
	})

	reqTrusted := httptest.NewRequest(http.MethodPost, "/api/v1/e2ee/pair", nil)
	reqTrusted.RemoteAddr = "192.168.50.10:51234"
	reqTrusted.Header.Set("X-Forwarded-For", "203.0.113.44")
	if !isTrustedOuterProxyHop(reqTrusted) {
		t.Fatal("configured trusted proxy peer should be accepted by isTrustedOuterProxyHop")
	}
	if got := extractClientIP(reqTrusted); got != "203.0.113.44" {
		t.Fatalf("extractClientIP(configured proxy) = %q, want 203.0.113.44", got)
	}

	reqUntrusted := httptest.NewRequest(http.MethodPost, "/api/v1/e2ee/pair", nil)
	reqUntrusted.RemoteAddr = "192.168.50.99:51234"
	reqUntrusted.Header.Set("X-Forwarded-For", "203.0.113.99")
	if isTrustedOuterProxyHop(reqUntrusted) {
		t.Fatal("unconfigured LAN peer must remain untrusted")
	}
	if got := extractClientIP(reqUntrusted); got != "192.168.50.99" {
		t.Fatalf("extractClientIP(untrusted LAN peer) = %q, want 192.168.50.99", got)
	}
}

func TestRelayStaticWebPath_IncludesWorkersAndAudioAssets(t *testing.T) {
	for _, p := range []string{
		"/workers/editor.worker.js",
		"/antigravityCascadeDone.mp3",
		"/antigravityActionRequired.mp3",
	} {
		if !isRelayStaticWebPath(http.MethodGet, p) {
			t.Errorf("isRelayStaticWebPath(GET, %q) = false, want true", p)
		}
		if isRelayStaticWebPath(http.MethodPost, p) {
			t.Errorf("isRelayStaticWebPath(POST, %q) = true, want false", p)
		}
	}
}
