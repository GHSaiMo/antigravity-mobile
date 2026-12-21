package hub

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/proxy"
)

func TestHubUpstreamStop_MultiNodeFailsClosedAndExplicitNodeForwards(t *testing.T) {
	remoteStopHits := 0
	remoteSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/gateway/status":
			writeJSON(w, http.StatusOK, proxy.GatewayStatus{
				Status:          "connected",
				CanStopUpstream: true,
				StopTarget:      "desktop",
			})
		case "/gateway/upstream/stop":
			remoteStopHits++
			writeJSON(w, http.StatusOK, proxy.UpstreamStopResponse{
				OK:     true,
				Status: "stopped",
				Target: "desktop",
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer remoteSrv.Close()

	h, err := NewHub(Options{
		HubID:            "hub-stop-test",
		HubName:          "HubStop",
		Headless:         false,
		DataDir:          t.TempDir(),
		Secret:           "stop-test-secret",
		StaticNodes:      []string{"node-remote=" + remoteSrv.URL + "|node-secret"},
		DisableDiscovery: true,
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()

	h.stateMu.Lock()
	h.nodeStates["node-remote"] = NodeStatus{ID: "node-remote", Name: "Remote Mac", Enabled: true, Online: true, LSHealthy: true}
	h.stateMu.Unlock()

	localHits := 0
	local := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/gateway/status":
			writeJSON(w, http.StatusOK, proxy.GatewayStatus{
				Status:          "connected",
				CanStopUpstream: true,
				StopTarget:      "desktop",
			})
		case "/gateway/upstream/stop":
			localHits++
			writeJSON(w, http.StatusOK, proxy.UpstreamStopResponse{OK: true, Status: "stopped", Target: "desktop"})
		default:
			http.NotFound(w, r)
		}
	})
	handler := h.WrapHandler(local)

	withAuth := func(req *http.Request) *http.Request {
		ctx := context.WithValue(req.Context(), auth.DeviceContextKey, &auth.PairedDevice{
			DeviceID: "paired-dev-1",
			Platform: "ios",
		})
		return req.WithContext(ctx)
	}

	// 1. Multi-node aggregated /gateway/status MUST clear CanStopUpstream.
	stRec := httptest.NewRecorder()
	handler.ServeHTTP(stRec, withAuth(httptest.NewRequest(http.MethodGet, "/gateway/status", nil)))
	if stRec.Code != http.StatusOK {
		t.Fatalf("GET /gateway/status = %d, want 200", stRec.Code)
	}
	var st proxy.GatewayStatus
	if err := json.Unmarshal(stRec.Body.Bytes(), &st); err != nil {
		t.Fatalf("decode status: %v", err)
	}
	if st.CanStopUpstream {
		t.Fatalf("expected multi-node aggregated CanStopUpstream=false, got true")
	}

	// 2. Unscoped POST /gateway/upstream/stop on multi-node Hub MUST fail closed (409 hub_node_required).
	unscopedRec := httptest.NewRecorder()
	handler.ServeHTTP(unscopedRec, withAuth(httptest.NewRequest(http.MethodPost, "/gateway/upstream/stop", nil)))
	if unscopedRec.Code != http.StatusConflict {
		t.Fatalf("unscoped stop code = %d, want 409 (body=%s)", unscopedRec.Code, unscopedRec.Body.String())
	}
	var unscopedResp proxy.UpstreamStopResponse
	_ = json.Unmarshal(unscopedRec.Body.Bytes(), &unscopedResp)
	if unscopedResp.Code != "hub_node_required" || localHits != 0 || remoteStopHits != 0 {
		t.Fatalf("unexpected unscoped response=%+v localHits=%d remoteHits=%d", unscopedResp, localHits, remoteStopHits)
	}

	// 3. Explicit ?node=node-remote forwards to that remote node only.
	remoteRec := httptest.NewRecorder()
	handler.ServeHTTP(remoteRec, withAuth(httptest.NewRequest(http.MethodPost, "/gateway/upstream/stop?node=node-remote", nil)))
	if remoteRec.Code != http.StatusOK || remoteStopHits != 1 || localHits != 0 {
		t.Fatalf("explicit remote stop: code=%d remoteHits=%d localHits=%d body=%s",
			remoteRec.Code, remoteStopHits, localHits, remoteRec.Body.String())
	}

	// 4. Explicit ?node=local targets local only.
	localRec := httptest.NewRecorder()
	handler.ServeHTTP(localRec, withAuth(httptest.NewRequest(http.MethodPost, "/gateway/upstream/stop?node=local", nil)))
	if localRec.Code != http.StatusOK || localHits != 1 {
		t.Fatalf("explicit local stop: code=%d localHits=%d body=%s", localRec.Code, localHits, localRec.Body.String())
	}
}
