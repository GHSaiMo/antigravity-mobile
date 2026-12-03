package hub

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// QA-3 (Hub): Verifies DefaultListTimeout >= 5s (matching standalone gateway budget) and that
// timed-out remote nodes are surfaced explicitly via X-Hub-Partial-Nodes instead of silently omitted.
func TestQA3_HubPartialNodesHeaderAndDefaultListTimeout(t *testing.T) {
	if DefaultListTimeout < 5*time.Second {
		t.Fatalf("expected DefaultListTimeout >= 5s, got %v", DefaultListTimeout)
	}

	slowNode := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(2 * time.Second):
		}
	}))
	defer slowNode.Close()

	localMux := http.NewServeMux()
	localMux.HandleFunc("/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"trajectorySummaries":{"local-1":{"summary":"Local OK","status":"CASCADE_RUN_STATUS_IDLE"}}}`))
	})

	h, err := NewHub(Options{
		DataDir:          t.TempDir(),
		HubID:            "hub-qa3",
		HubName:          "HubQA3",
		StaticNodes:      []string{"slow-worker=" + slowNode.URL},
		DisableDiscovery: true,
		ProbeTimeout:     150 * time.Millisecond,
		ListTimeout:      200 * time.Millisecond,
		Inspector:        &stubInspector{healthy: true, port: 44444},
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()

	handler := h.WrapHandler(localMux)
	req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader(`{}`))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 partial response, got %d", rec.Code)
	}
	partial := rec.Header().Get(HeaderHubPartialNodes)
	if !strings.Contains(partial, "slow-worker") {
		t.Fatalf("expected %s to include slow-worker, got %q", HeaderHubPartialNodes, partial)
	}
}
