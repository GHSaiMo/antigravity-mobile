package hub

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync/atomic"
	"testing"

	"antigravity-mobile/internal/auth"
)

func TestHubAggregatedArchived_LargeOffsetNoOverflowPanic(t *testing.T) {
	var seenLimit atomic.Int64
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/gateway/conversations/archived" {
			if n, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil {
				seenLimit.Store(int64(n))
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"items":[],"total":0,"hasMore":false}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer remote.Close()

	h, err := NewHub(Options{
		HubID:            "hub-archived-overflow",
		HubName:          "OverflowHub",
		Headless:         true,
		DataDir:          t.TempDir(),
		DisableDiscovery: true,
		StaticNodes:      []string{"Remote1=" + remote.URL + "|tok-r1"},
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()

	handler := h.WrapHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))

	req := httptest.NewRequest(
		http.MethodGet,
		"/gateway/conversations/archived?offset="+strconv.Itoa(math.MaxInt)+"&limit=50",
		nil,
	)
	ctx := context.WithValue(req.Context(), auth.DeviceContextKey, &auth.PairedDevice{DeviceID: "dev-1"})
	req = req.WithContext(ctx)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body=%s)", rr.Code, rr.Body.String())
	}
	var payload struct {
		Items []any `json:"items"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &payload); err != nil {
		t.Fatalf("unmarshal response: %v (body=%s)", err, rr.Body.String())
	}
	if got := seenLimit.Load(); got != 200 {
		t.Fatalf("remote node received page limit=%d, want 200 (must not overflow negative)", got)
	}
}

func TestHubIsWebSocketUpgrade_RequiresGET(t *testing.T) {
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
		req := httptest.NewRequest(method, "/gateway/events", nil)
		req.Header.Set("Upgrade", "websocket")
		if isWebSocketUpgrade(req) {
			t.Fatalf("isWebSocketUpgrade(%s + Upgrade: websocket) = true, want false", method)
		}
	}
	reqGet := httptest.NewRequest(http.MethodGet, "/gateway/events", nil)
	reqGet.Header.Set("Upgrade", "websocket")
	if !isWebSocketUpgrade(reqGet) {
		t.Fatal("isWebSocketUpgrade(GET + Upgrade: websocket) = false, want true")
	}
}
