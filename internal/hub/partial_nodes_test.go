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
	if testing.Short() {
		t.Skip("skipping real-time hub timeout test in short mode")
	}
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

	handler := withTestHubAuth(h.WrapHandler(localMux))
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

// Verifies Hub strips If-None-Match when querying local GetAllCascadeTrajectories during
// aggregated list fan-out, preventing a local 304 Not Modified from silently dropping local chats.
func TestHubAggregatedTrajectoriesStripsIfNoneMatchForLocal(t *testing.T) {
	remoteNode := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"trajectorySummaries":{"remote-1":{"summary":"Remote OK","status":"CASCADE_RUN_STATUS_IDLE"}}}`))
	}))
	defer remoteNode.Close()

	const localETag = `W/"mgy-local-etag"`
	localMux := http.NewServeMux()
	localMux.HandleFunc("/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("If-None-Match") == localETag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", localETag)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"trajectorySummaries":{"local-1":{"summary":"Local OK","status":"CASCADE_RUN_STATUS_IDLE"}}}`))
	})

	h, err := NewHub(Options{
		DataDir:          t.TempDir(),
		HubID:            "hub-etag",
		HubName:          "HubETag",
		StaticNodes:      []string{"remote-worker=" + remoteNode.URL},
		DisableDiscovery: true,
		ProbeTimeout:     200 * time.Millisecond,
		ListTimeout:      1 * time.Second,
		Inspector:        &stubInspector{healthy: true, port: 44444},
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()

	handler := withTestHubAuth(h.WrapHandler(localMux))
	req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader(`{}`))
	req.Header.Set("If-None-Match", localETag)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 aggregated response, got %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, `"local-1"`) || !strings.Contains(body, `"remote-1"`) {
		t.Fatalf("expected both local-1 and remote-1 in aggregated response, got %s", body)
	}
}
